package record_test

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func windowPrinted(a record.WindowAnswer) string {
	window, max := "", ""
	if a.Known {
		window = strconv.FormatInt(a.Window, 10)
	}
	if a.ModelMax > 0 {
		max = strconv.FormatInt(a.ModelMax, 10)
	}
	return window + "|" + a.Source + "|" + max
}

func TestWindowResolveAgainstTheShell(t *testing.T) {
	const (
		env     = "CLAUDE_CODE_AUTO_COMPACT_WINDOW"
		now     = 1893553445 // the test clock's start
		runtime = `{"session_id":"s","ts":%d,"target":262144,"window":300000}`
	)
	fresh, stale := fmt.Sprintf(runtime, now-60), fmt.Sprintf(runtime, now-61)
	for _, c := range []struct {
		label, session, runtime string
		env                     map[string]string
		local, project, user    string
		want                    string
	}{
		{"nothing", "s", "", nil, "", "", "", "|unset (model default)|"},
		{"runtime wins", "s", fresh, map[string]string{env: "400k"}, "", "", "", "262144|window.json (runtime)|300000"},
		{"no session id", "", fresh, map[string]string{env: "400k"}, "", "", "", "400000|env " + env + "|"},
		{"another session's", "z", fresh, nil, `{"autoCompactWindow":500}`, "", "", "500000|settings.local.json|"},
		{"stale", "s", stale, nil, "", `{"autoCompactWindow":"1m"}`, "", "1000000|settings.json|"},
		{"stale but allowed", "s", stale, map[string]string{"AI_DLC_WINDOW_MAX_AGE": "61"}, "", "", "", "262144|window.json (runtime)|300000"},
		{"an age that is no number", "s", stale, map[string]string{"AI_DLC_WINDOW_MAX_AGE": "1h"}, "", "", "", "|unset (model default)|"},
		{"null target", "s", `{"session_id":"s","ts":1893553445,"target":null}`, nil, "", "", `{"autoCompactWindow":400000}`, "400000|user settings|"},
		{"unparseable environment wins", "s", "", map[string]string{env: "auto"}, `{"autoCompactWindow":500}`, "", "", "|env " + env + "|"},
		{"unparseable setting wins", "s", "", nil, `{"autoCompactWindow":"auto"}`, `{"autoCompactWindow":500}`, "", "|settings.local.json|"},
		{"a true setting wins", "s", "", nil, `{"autoCompactWindow":true}`, `{"autoCompactWindow":500}`, "", "|settings.local.json|"},
		{"null, false and empty do not set it", "s", "", nil, `{"autoCompactWindow":null}`, `{"autoCompactWindow":false}`, `{"autoCompactWindow":""}`, "|unset (model default)|"},
		{"a broken file is passed over", "s", "", nil, `{"autoCompactWindow":`, `{"autoCompactWindow":400000}`, "", "400000|settings.json|"},
		{"a number in another form wins", "s", "", nil, "", `{"autoCompactWindow":4e5}`, `{"autoCompactWindow":500}`, "|settings.json|"},
		{"the order of the files", "s", "", nil, "", `{"autoCompactWindow":300}`, `{"autoCompactWindow":600}`, "300000|settings.json|"},
	} {
		t.Run(c.label, func(t *testing.T) {
			w, ctl := basetest.World(t)
			ctl.SetEnv("HOME", w.Root)
			shellEnv := []string{}
			for k, v := range c.env {
				ctl.SetEnv(k, v)
				shellEnv = append(shellEnv, k+"="+v)
			}
			if c.runtime != "" {
				protectedPut(t, filepath.Join(w.Root, ".ai-dlc", "window.json"), c.runtime)
			}
			var files [3]string
			for i, text := range []string{c.local, c.project, c.user} {
				files[i] = filepath.Join(w.Root, "settings", strconv.Itoa(i))
				if text != "" {
					protectedPut(t, files[i], text)
				}
			}
			got := windowPrinted(record.WindowResolve(w, c.session, record.WindowSettings{Local: files[0], Project: files[1], User: files[2]}))
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			// The shell's clock is the test's.
			shell := protectedBash(t, w, "ai-dlc-window", fmt.Sprintf(`date() { echo %d; }; ai_dlc_resolve_window "$@"`, now),
				shellEnv, c.session, files[0], files[1], files[2])
			if shell != got {
				t.Errorf("the shell answers %q, Go %q", shell, got)
			}
		})
	}
	w, _ := basetest.World(t)
	if n := w.Now().Unix(); n != now {
		t.Fatalf("the test clock starts at %d", n)
	}
}

func TestWindowFile(t *testing.T) {
	w, c := basetest.World(t)
	if got := record.WindowFile(w); got != "" {
		t.Errorf("no home: %q", got)
	}
	c.SetEnv("HOME", "/h")
	if got := record.WindowFile(w); got != "/h/.ai-dlc/window.json" {
		t.Error(got)
	}
	c.SetEnv("AI_DLC_WINDOW_FILE", "/x/w")
	if got := record.WindowFile(w); got != "/x/w" {
		t.Error(got)
	}
}

func TestWindowModelAgainstTheShell(t *testing.T) {
	w, c := basetest.World(t)
	local, project := filepath.Join(w.Root, "local.json"), filepath.Join(w.Root, "project.json")
	protectedPut(t, local, `{"env":{"AI_DLC_MODEL_SONNET_WINDOW":"300k","AI_DLC_MODEL_HAIKU_WINDOW":"lots"}}`)
	protectedPut(t, project, `{"env":{"AI_DLC_MODEL_HAIKU_WINDOW":250000,"AI_DLC_MODEL_SONNET_WINDOW":"400k"}}`)
	env := []string{"AI_DLC_MODEL_OPUS_WINDOW=600k", "AI_DLC_MODEL_FABLE_WINDOW=3"}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		c.SetEnv(k, v)
	}
	bad := " (not in 50000..2000000)"
	cases := []struct{ id, want string }{
		{"claude-opus-4-8", "600000|1|env AI_DLC_MODEL_OPUS_WINDOW"},
		{"SONNET", "300000|1|local.json env AI_DLC_MODEL_SONNET_WINDOW"},
		{"haiku", "250000|1|project.json env AI_DLC_MODEL_HAIKU_WINDOW; rejected local.json env AI_DLC_MODEL_HAIKU_WINDOW=lots" + bad},
		{"fable", "1000000|0|bare alias fable default; rejected env AI_DLC_MODEL_FABLE_WINDOW=3" + bad},
		{"claude-mythos-5[1m]", "1000000|1|[1m] suffix; rejected env AI_DLC_MODEL_FABLE_WINDOW=3" + bad},
		{"something-else", "200000|0|not a bare alias: 200000 default"},
		{"something[1M]", "1000000|1|[1m] suffix"},
		{"", "200000|0|not a bare alias: 200000 default"},
	}
	var ids []string
	var got strings.Builder
	for _, m := range cases {
		a := record.WindowModelWindow(w, m.id, local, "", project)
		declared := 0
		if a.Declared {
			declared = 1
		}
		line := fmt.Sprintf("%d|%d|%s", a.Window, declared, a.Source)
		if line != m.want {
			t.Errorf("%s: got %q, want %q", m.id, line, m.want)
		}
		ids = append(ids, m.id)
		got.WriteString(line + "\n")
	}
	shell := protectedBash(t, w, "ai-dlc-window", `l="$1"; p="$2"; shift 2
for id; do ai_dlc_model_window "$id" "$l" "" "$p"; echo; done`, env, append([]string{local, project}, ids...)...)
	if shell != got.String() {
		t.Errorf("the shell answers\n%s\nGo\n%s", shell, got.String())
	}
	for id, want := range map[string]int64{"fable": 1000000, "opus[1m]": 1000000, "Sonnet": 1000000, "haiku": 200000, "claude-sonnet-4-5": 200000} {
		if n, _ := record.WindowAliasDefault(id); n != want {
			t.Errorf("%s: %d", id, n)
		}
	}
	if n, source, ok := record.WindowFamilyWindow(w, "UNKNOWN"); ok || n != 0 || source != "" {
		t.Errorf("a family nothing declares: %d %q %v", n, source, ok)
	}
}
