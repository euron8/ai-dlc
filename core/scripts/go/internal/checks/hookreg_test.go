package checks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// hookregText is a settings file that registers, per event, the commands given.
func hookregText(t *testing.T, events map[string][]string) string {
	t.Helper()
	hooks := map[string]any{}
	for e, commands := range events {
		var blocks []any
		for _, c := range commands {
			blocks = append(blocks, map[string]any{"hooks": []any{map[string]any{"type": "command", "command": c}}})
		}
		hooks[e] = blocks
	}
	data, err := json.Marshal(map[string]any{"env": map[string]any{"command": "x"}, "hooks": hooks})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// hookregAll registers every event but those named.
func hookregAll(less ...string) map[string][]string {
	out := map[string][]string{}
	for _, e := range base.FrameEvents {
		out[e] = []string{base.FrameHookCommand(e)}
	}
	for _, e := range less {
		delete(out, e)
	}
	return out
}

func hookregMust(t *testing.T, text string) hookregSettings {
	t.Helper()
	s, err := hookregRead([]byte(text))
	if err != nil {
		t.Fatalf("%v: %s", err, text)
	}
	return s
}

const (
	hookregOld   = "$CLAUDE_PROJECT_DIR/.claude/hooks/ai-dlc-old" + ".sh"
	hookregThird = "$CLAUDE_PROJECT_DIR/.claude/hooks/some-other-tool" + ".sh"
)

func TestHookregDecide(t *testing.T) {
	entry := base.FrameHookFile
	first, last := base.FrameEvents[0], base.FrameEvents[len(base.FrameEvents)-1]
	whole := hookregMust(t, hookregText(t, hookregAll()))
	under := map[string][]string{first: nil}
	for _, e := range base.FrameEvents {
		under[first] = append(under[first], base.FrameHookCommand(e))
	}
	with := func(command string) hookregSettings {
		all := hookregAll()
		all[last] = append(all[last], command)
		return hookregMust(t, hookregText(t, all))
	}
	narrowed := strings.Replace(hookregText(t, hookregAll()), `{"hooks":[{"command":"`+base.FrameHookCommand(last), `{"matcher":"Write","hooks":[{"command":"`+base.FrameHookCommand(last), 1)
	prompt := strings.Replace(hookregText(t, hookregAll()), base.FrameHookCommand(last)+`","type":"command"`, base.FrameHookCommand(last)+`","type":"prompt"`, 1)
	if narrowed == prompt || !strings.Contains(prompt, `"prompt"`) {
		t.Fatal("the seeds were not changed")
	}
	cond := func(value string) hookregSettings {
		return hookregMust(t, strings.Replace(hookregText(t, hookregAll()), base.FrameHookCommand(last)+`"`, base.FrameHookCommand(last)+`","if":`+value, 1))
	}
	good := []string{entry}
	for _, c := range []struct {
		name                                 string
		in                                   hookregInput
		unregistered, dangling, local, stale string
	}{
		{"whole", hookregInput{Main: whole, Files: good, Entry: true, Runs: true}, "", "", "", ""},
		{"one event missing", hookregInput{Main: hookregMust(t, hookregText(t, hookregAll(last))), Files: good, Entry: true, Runs: true}, last, "", "", ""},
		{"one event narrowed to some calls", hookregInput{Main: hookregMust(t, narrowed), Files: good, Entry: true, Runs: true}, last, "", "", ""},
		{"one event under a condition", hookregInput{Main: cond(`"Bash(git *)"`), Files: good, Entry: true, Runs: true}, last, "", "", ""},
		{"one event under an empty condition", hookregInput{Main: cond(`""`), Files: good, Entry: true, Runs: true}, "", "", "", ""},
		{"one event with another tool's hook alone", hookregInput{Main: hookregMust(t, hookregText(t, func() map[string][]string {
			all := hookregAll()
			all[last] = []string{hookregThird}
			return all
		}())), Files: good, Entry: true, Runs: true}, last, "", "", ""},
		{"one event under another type", hookregInput{Main: hookregMust(t, prompt), Files: good, Entry: true, Runs: true}, last, "", "", ""},
		{"an old registration and its file", hookregInput{Main: with(hookregOld), Files: append([]string{"ai-dlc-old" + ".sh"}, good...), Entry: true, Runs: true}, "", "", "", "ai-dlc-old" + ".sh"},
		{"every command under one event", hookregInput{Main: hookregMust(t, hookregText(t, under)), Files: good, Entry: true, Runs: true},
			strings.Join(base.FrameEvents[1:], " "), "", "", "wrong"},
		{"no event, the file there", hookregInput{Main: hookregMust(t, `{"hooks":null}`), Files: good, Entry: true, Runs: true}, strings.Join(base.FrameEvents, " "), "", "", ""},
		{"the file gone", hookregInput{Main: whole}, "", entry, "", ""},
		{"the file not executable", hookregInput{Main: whole, Files: good, Entry: true}, "", entry, "", ""},
		{"one event in the local file", hookregInput{Main: hookregMust(t, hookregText(t, hookregAll(last))), Local: whole, Files: good, Entry: true, Runs: true}, "", "", last, ""},
		{"an old registration", hookregInput{Main: with(hookregOld), Files: good, Entry: true, Runs: true}, "", "", "", "ai-dlc-old" + ".sh"},
		{"an old file", hookregInput{Main: whole, Files: append([]string{"ai-dlc-old" + ".sh"}, good...), Entry: true, Runs: true}, "", "", "", "ai-dlc-old" + ".sh"},
		{"another tool's registration", hookregInput{Main: with(hookregThird), Files: good, Entry: true, Runs: true}, "", "", "", ""},
	} {
		a := hookregDecide(c.in)
		stale := strings.Join(a.Stale, " ")
		if c.stale == "wrong" && len(a.Stale) == len(base.FrameEvents)-1 {
			stale = c.stale
		}
		if a.Empty || strings.Join(a.Unregistered, " ") != c.unregistered || strings.Join(a.Dangling, " ") != c.dangling ||
			strings.Join(a.LocalOnly, " ") != c.local || stale != c.stale {
			t.Errorf("%s: %+v", c.name, a)
		}
		if (len(a.Findings) > 0) != (c.unregistered+c.dangling+c.stale != "") {
			t.Errorf("%s: findings %v", c.name, a.Findings)
		}
	}
	off := func(value string) hookregSettings {
		return hookregMust(t, `{"disableAllHooks":`+value+`,`+hookregText(t, hookregAll())[1:])
	}
	for _, c := range []struct {
		in   hookregInput
		want string // rule and path of each finding
	}{
		{hookregInput{Main: off("false")}, ""},
		{hookregInput{Main: off("true")}, "hook-disabled .claude/settings.json"},
		{hookregInput{Main: whole, Local: off("true")}, "hook-disabled .claude/settings.local.json"},
		{hookregInput{Main: with(hookregOld)}, "hook-stale .claude/settings.json"},
		{hookregInput{Main: whole, Local: with(hookregOld)}, "hook-stale .claude/settings.local.json"},
		{hookregInput{Main: with(hookregOld), Local: with(hookregOld)}, "hook-stale .claude/settings.json; hook-stale .claude/settings.local.json"},
	} {
		c.in.Files, c.in.Entry, c.in.Runs = good, true, true
		a := hookregDecide(c.in)
		var got []string
		for _, f := range a.Findings {
			got = append(got, f.Rule+" "+f.Path)
		}
		if strings.Join(got, "; ") != c.want || len(a.Stale) > 1 {
			t.Errorf("findings %q, want %q; stale %q", got, c.want, a.Stale)
		}
	}
	if !hookregDecide(hookregInput{Main: hookregMust(t, hookregText(t, map[string][]string{first: {hookregThird}}))}).Empty {
		t.Error("a tree with another tool's hook alone is judged")
	}
}

// A text that does not say what is registered is an error, never a file that registers nothing.
func TestHookregReadRefuses(t *testing.T) {
	for _, text := range []string{"", "{", "null", "[]", "1", `{"hooks":[]}`, `{"hooks":"x"}`, `{} x`, "{\"a\":\"\xff\"}"} {
		if s, err := hookregRead([]byte(text)); err == nil {
			t.Errorf("%q: %+v", text, s)
		}
	}
	for _, text := range []string{"{}", `{"hooks":null}`, `{"hooks":{}}`, `{"hooks":{"x":1}}`} {
		if s, err := hookregRead([]byte(text)); err != nil || s.Owned+len(s.Events) > 0 {
			t.Errorf("%q: %+v, %v", text, s, err)
		}
	}
}

// The settings file this release is to install registers every event.
func TestHookregReadsTheTemplate(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(replacedRoot(t), "core", "scripts", "go", "cutover", "templates", "settings.json.template.txt"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := hookregRead(data)
	if err != nil {
		t.Fatal(err)
	}
	if a := hookregDecide(hookregInput{Main: s, Files: []string{base.FrameHookFile}, Entry: true, Runs: true}); len(a.Findings) > 0 || s.Owned != len(base.FrameEvents) {
		t.Errorf("%d commands of ours, findings %v", s.Owned, a.Findings)
	}
}

func TestHookRegistrationVerb(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed(), basetest.In("sub"))
	run := func(want int, args ...string) base.Result {
		t.Helper()
		r := base.Call(w, HookregVerb, args...)
		if r.Exit != want || (r.Status == "SKIP") != strings.Contains(string(r.Printed), "EXAMINED NOTHING") {
			t.Errorf("%q: exit %d, status %q, want %d\n%s%s", args, r.Exit, r.Status, want, r.Printed, r.PrintedErr)
		}
		return r
	}
	const settings, local = ".claude/settings.json", ".claude/settings.local.json"
	entry := ".claude/hooks/" + base.FrameHookFile
	if r := run(0); r.Status != "SKIP" || r.Reason != "empty" {
		t.Errorf("no settings file: %+v", r)
	}
	artpathPut(t, w.Root, settings, `{"env":{}}`)
	if r := run(0); r.Status != "SKIP" {
		t.Errorf("no hook on either side: %+v", r)
	}
	artpathPut(t, w.Root, settings, hookregText(t, hookregAll()))
	if r := run(1); r.Values["dangling"] != base.FrameHookFile || r.Values["unregistered"] != "" || !strings.Contains(r.Findings[0].Text, "not there") ||
		!strings.Contains(string(r.Printed), "settings merge") || strings.Contains(string(r.Printed), "older hooks") || strings.Contains(string(r.Printed), "NOTE") {
		t.Errorf("no entry file: %v", r.Values)
	}
	artpathPut(t, w.Root, entry, "x\n")
	if r := run(1); r.Values["dangling"] != base.FrameHookFile || !strings.Contains(r.Findings[0].Text, "not executable") {
		t.Errorf("an entry file that does not run: %v", r.Values)
	}
	if err := os.Chmod(filepath.Join(w.Root, entry), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := run(0); r.Status != "" {
		t.Errorf("whole: %+v", r)
	}
	artpathPut(t, w.Root, ".claude/hooks/some-other-tool"+".sh", "x\n")
	artpathPut(t, w.Root, ".claude/hooks/ai-dlc-notes.md", "x\n")
	artpathPut(t, w.Root, ".claude/hooks/ai-dlc-dir"+".sh/x", "x\n")
	run(0)
	artpathShut(t, w.Root, ".claude/hooks", func() { run(2) })
	artpathShut(t, w.Root, settings, func() { run(2) })
	last := base.FrameEvents[len(base.FrameEvents)-1]
	artpathPut(t, w.Root, settings, hookregText(t, hookregAll(last)))
	if r := run(1); r.Values["unregistered"] != last || artpathPaths(r) != settings || strings.Contains(string(r.Printed), "disableAllHooks") {
		t.Errorf("one event missing: %v, %v", r.Values, r.Findings)
	}
	artpathPut(t, w.Root, local, hookregText(t, hookregAll()))
	if r := run(0); r.Values["local_only"] != last || !strings.Contains(string(r.Printed), last) {
		t.Errorf("one event in the local file alone: %v\n%s", r.Values, r.Printed)
	}
	artpathPut(t, w.Root, local, `{"disableAllHooks":true}`)
	artpathPut(t, w.Root, settings, hookregText(t, hookregAll()))
	if r := run(1); r.Values["disabled"] != local || !strings.Contains(string(r.Printed), "Take disableAllHooks out") || strings.Contains(string(r.Printed), "older hooks") {
		t.Errorf("hooks turned off in the local file: %v\n%s", r.Values, r.Printed)
	}
	artpathPut(t, w.Root, local, hookregText(t, hookregAll()))
	if err := os.Remove(filepath.Join(w.Root, settings)); err != nil {
		t.Fatal(err)
	}
	if r := run(0); r.Status != "SKIP" {
		t.Errorf("hook files and no settings file: %+v", r)
	}
	artpathPut(t, w.Root, settings, hookregText(t, hookregAll(last)))
	artpathPut(t, w.Root, ".claude/hooks/ai-dlc-old"+".sh", "x\n")
	if r := run(1); r.Values["stale"] != "ai-dlc-old"+".sh" || !strings.Contains(string(r.Printed), "older hooks") || strings.Contains(string(r.Printed), "Run the update") {
		t.Errorf("an old hook file: %v", r.Values)
	}
	artpathPlain(t, w.Root, ".claude/hooks")
	if r := run(1); r.Values["dangling"] != base.FrameHookFile {
		t.Errorf("a plain file named hooks: %v", r.Values)
	}
	run(1, "--root", "..")
	run(2, "--root", "nowhere")
	run(2, "--root")
	run(2, "--quiet")
	for _, f := range []string{local, settings} {
		artpathPut(t, w.Root, f, "{")
		run(2)
	}
	artpathPlain(t, w.Root, ".claude")
	if r := run(0); r.Status != "SKIP" {
		t.Errorf("a plain file named .claude: %+v", r)
	}
}
