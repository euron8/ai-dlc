package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	reattachPaths = "`" + reattachDigest + "` `" + reattachSkill + "`\n`" + reattachRouter + "`\n"
	reattachNext  = "## NEXT\n"
)

// reattachDoc is a skill file whose protocol ends after exactly size bytes.
func reattachDoc(size int) string {
	head := "# skill\n"
	body := reattachHeading + "\n" + reattachPaths
	return head + strings.Repeat("x", size-len(head)-len(body)-1) + "\n" + body + reattachNext + "tail\n"
}

func TestReattach(t *testing.T) {
	good := "# skill\n" + reattachHeading + "\n" + reattachPaths + reattachNext
	in := func(body string) string { return "# skill\n" + reattachHeading + "\n" + body + reattachNext }
	for _, r := range []struct {
		label, text string
		env         [2]string
		exit        int
		says        string
	}{
		{"good", good, [2]string{}, 0, "PASS  protocol ends"},
		{"at the ceiling", reattachDoc(4750*4 + 3), [2]string{}, 0, "0 tokens of slack"},
		{"one token past", reattachDoc(4751 * 4), [2]string{}, 1, "past the"},
		{"a long tail never counts", good + strings.Repeat("y\n", 90000), [2]string{}, 0, "PASS"},
		{"smaller window", good, [2]string{"AI_DLC_REATTACH_BUDGET", "260"}, 1, "past the"},
		{"margin above the window", good, [2]string{"AI_DLC_REATTACH_MARGIN", "5001"}, 1, "past the"},
		{"window no number", good, [2]string{"AI_DLC_REATTACH_BUDGET", "5k"}, 2, "whole number"},
		{"margin below zero", good, [2]string{"AI_DLC_REATTACH_MARGIN", "-1"}, 2, "at least 0"},
		{"divisor zero", good, [2]string{"AI_DLC_BYTES_PER_TOKEN", "0"}, 2, "at least 1"},
		{"no protocol heading", strings.Replace(good, "## POST", "### POST", 1), [2]string{}, 1, "has no '## POST-COMPACT"},
		{"heading after a no-break space", strings.Replace(good, "## POST", "##\u00a0POST", 1), [2]string{}, 1, "has no '## POST-COMPACT"},
		{"nothing after the protocol", strings.Replace(good, "## NEXT", "### NEXT", 1), [2]string{}, 1, "has no end"},
		{"no digest", in("`" + reattachSkill + "` " + reattachRouter + "\n"), [2]string{}, 1, "digest=0 skill=1"},
		{"no skill file", in("`" + reattachDigest + "` " + reattachRouter + "\n"), [2]string{}, 1, "digest=1 skill=0"},
		{"digest named after the protocol", in("`"+reattachSkill+"` "+reattachRouter+"\n") + reattachDigest, [2]string{}, 1, "digest=0"},
		{"digest in a comment", in("<!-- " + reattachDigest + " -->" + reattachSkill + reattachRouter + "\n"), [2]string{}, 1, "digest=0"},
		{"no router", in(reattachDigest + reattachSkill + "\n"), [2]string{}, 1, "un-routed session"},
		{"bare route.md", in(reattachDigest + reattachSkill + " steps/route.md\n"), [2]string{}, 1, "un-routed session"},
		{"router split by a comment", in(reattachDigest + reattachSkill + "\n" + strings.Replace(reattachRouter, "route", "<!-- x -->route", 1) + "\n"), [2]string{}, 1, "un-routed session"},
		{"router in a comment of three lines", in(reattachDigest + reattachSkill + "\n<!--\n" + reattachRouter + "\n-->\n"), [2]string{}, 1, "un-routed session"},
		{"router between two comments", in(reattachDigest + reattachSkill + "\n<!-- a -->" + reattachRouter + "<!-- b -->\n"), [2]string{}, 0, "PASS"},
		{"router after an overlapped comment mark", in(reattachDigest + reattachSkill + "\n<!--> " + reattachRouter + "\n"), [2]string{}, 1, "un-routed session"},
		{"protocol inside a comment opened above it", "<!--\n" + good, [2]string{}, 1, "digest=0 skill=0"},
		{"a mark that closes the comment above and opens one here", "<!--\n" + in("<!-->\n"+reattachPaths), [2]string{}, 1, "digest=0 skill=0"},
		{"bytes that are not UTF-8", good + "\xff\n", [2]string{}, 1, "not UTF-8"},
		{"a NUL", good + "\x00\n", [2]string{}, 1, "holds a NUL"},
	} {
		t.Run(r.label, func(t *testing.T) {
			basetest.Beside(t)
			w, c := basetest.World(t)
			if r.env[0] != "" {
				c.SetEnv(r.env[0], r.env[1])
			}
			conservePut(t, filepath.Join(w.Root, "s.md"), r.text)
			got := Reattach(w, []string{"--skill", "s.md"})
			if got.Exit != r.exit || !strings.Contains(c.Stdout()+c.Stderr(), r.says) {
				t.Errorf("exit %d, want %d; no %q in\n%.900s\n%s", got.Exit, r.exit, r.says, c.Stdout(), c.Stderr())
			}
		})
	}
}

// Without --skill the rule reads the file its layout has: here each layout finds its own and never the other's.
func TestReattachDefaultPlace(t *testing.T) {
	basetest.Beside(t)
	good := reattachDoc(400)
	for _, r := range []struct {
		label  string
		opts   []basetest.Option
		layout base.Layout
		rel    string
		exit   int
	}{
		{"distribution", nil, base.Distribution, "core/skills/ai-dlc/SKILL.md", 0},
		{"installed", []basetest.Option{basetest.Installed()}, base.Installed, reattachSkill, 0},
		{"installed, only the distribution's file", []basetest.Option{basetest.Installed()}, base.Installed, "core/skills/ai-dlc/SKILL.md", 1},
		{"neither marker", nil, base.Installed, "", 1},
	} {
		w, c := basetest.World(t, r.opts...)
		w.Layout = r.layout
		if r.rel != "" {
			conservePut(t, filepath.Join(w.Root, r.rel), good)
		}
		got := Reattach(w, nil)
		if got.Exit != r.exit {
			t.Errorf("%s: exit %d, want %d: %s", r.label, got.Exit, r.exit, c.Stderr())
		}
		if r.exit == 0 && (got.Values["slack_tokens"] != "4650" || got.Values["whole_bytes"] != "413") {
			t.Errorf("%s: values %v", r.label, got.Values)
		}
	}
}

func TestReattachUnreadable(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	conservePut(t, filepath.Join(w.Root, "s.md"), reattachDoc(400))
	if err := os.Chmod(filepath.Join(w.Root, "s.md"), 0); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	if got := Reattach(w, []string{"--skill", "s.md"}); got.Exit != 2 || !strings.Contains(c.Stderr(), "cannot be read") {
		t.Errorf("exit %d: %s", got.Exit, c.Stderr())
	}
	for _, args := range [][]string{{"--skill"}, {"--quiet"}, {"--skill", ""}, {"--skill", "s.md", "x"}} {
		if got := Reattach(w, args); got.Exit != 2 {
			t.Errorf("%q: exit %d", args, got.Exit)
		}
	}
}
