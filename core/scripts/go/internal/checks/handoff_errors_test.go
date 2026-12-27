package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A capture cited by a path from the root is followed on the disk: a directory on the way that is not there is part
// of the name, and one that cannot be looked at stops the verb.
func TestHandoffErrorsPlace(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t)
	cite := b.w.Root + "/ev/deep/a.txt"
	away := t.TempDir()
	at := b.commit(handoffAt, handoffStatus+"see "+cite+"\n"+handoffDone)
	out := b.commit(handoffAt, handoffStatus+"see "+away+"/ev/deep/a.txt\n"+handoffDone)
	open := b.w.FS
	b.evidence("not there", 0, []string{"WARN capture-unresolved " + cite}, at)
	b.w.FS = errorsFS{FS: open, shut: []string{b.w.Root + "/ev"}}
	b.evidence("cannot be looked at", 2, []string{"where " + cite + " leads cannot be told"}, at)
	b.want("the captures", 2, []string{"cannot be told"}, HandoffCapturesVerb, handoffAt, at)
	b.write(b.w.Root, "ev/deep/x.md", "x")
	b.w.FS = errorsFS{FS: open, lstat: []string{b.w.Root + "/ev/deep"}}
	b.evidence("cannot be followed", 2, []string{"where " + cite + " leads cannot be told"}, at)
	b.w.FS = open
	b.evidence("there", 0, []string{"WARN capture-unresolved " + cite}, at)

	// Outside the repository nothing rests on what is there, whether it can be looked at or not.
	outside := []string{"WARN capture-unresolved " + away + "/ev/deep/a.txt", "!cannot be told"}
	b.evidence("outside", 0, outside, out)
	b.write(away, "ev/deep/a.txt", "x")
	b.w.FS = errorsFS{FS: open, shut: []string{away + "/ev"}}
	b.evidence("outside, cannot be looked at", 0, outside, out)
	b.w.FS = errorsFS{FS: open, lstat: []string{away + "/ev/deep"}}
	b.evidence("outside, cannot be followed", 0, outside, out)
}

// Whether a story owes the block is read from the history. A git that fails there lets no story off.
func TestHandoffErrorsBlockDue(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t)
	story := handoffStatus + "see ev/a.txt\n" + handoffDone
	at := b.grow(handoffStep{from: b.base, files: []string{handoffOldPaths[0], "--render-dar\n"}},
		handoffStep{from: b.base, files: []string{handoffAt, story, "ev/a.txt", "$ x\nhead: " + b.base + "\n"}},
		handoffStep{from: ":2", files: []string{handoffOldPaths[0], "--render-dar\n"}})
	rule, young := at[2], at[2]
	w := b.w
	b.evidence("from before the block", 0, []string{"not refused (legacy: "}, young)
	b.evidence("with no block to date", 0, []string{"not refused (undecidable: no commit"}, at[1])
	for name, words := range map[string]string{
		"the block's commit": "-S--render-dar",
		"the story's commit": ":(literal)" + handoffAt,
		"the older of two":   "--is-ancestor " + rule,
	} {
		b.w = errorsGit(w, words)
		b.evidence(name, 2, []string{"UNEVALUABLE"}, young)
	}
	b.w = errorsGit(w, "--diff-filter=A "+at[1]+" -- "+handoffGoPaths[0])
	b.evidence("the module's commit", 2, []string{"UNEVALUABLE"}, at[1])
}

// A question that only a warning rests on is named when git does not answer it, and changes no exit.
func TestHandoffErrorsWarned(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t, ".gitignore", "*.log\n")
	text := "RED: none\nev/a.txt\nev/b.log\n" + handoffRows + "| S | c | test | `" + b.w.Root + "/t/lost.py` |\n"
	good := b.hand(handoffHanded{b.base, text, []string{"ev/a.txt", "$ x\nhead: " + b.base + "\n"}})[0]
	w := b.w
	for _, x := range []base.World{w, basetest.Inherit(w, "GIT_REFERENCE_BACKEND", "none://nowhere")} { // one git cannot open
		b.w = x
		b.evidence("git answers", 0, []string{"lost.py is not tracked", "!range-base", "!head-unresolved", "!gitignore-unreadable", "!ev/b.log"}, good)
	}
	for words, want := range map[string][]string{
		"--is-ancestor " + b.base + " " + good: {"WARN range-base: git does not say", "!is not an ancestor"},
		"worktree list":                        {"git does not list the repository's worktrees", "!lost.py is not tracked"},
		"check-ignore --no-index -q":           {"WARN gitignore-unreadable ", "WARN capture-unresolved ev/b.log"},
	} {
		b.w = errorsGit(w, words)
		b.evidence(words, 0, want, good)
	}
	// The capture's head names the base too: only its own look-up fails.
	calls := 0
	b.w = w
	b.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[len(c.Argv)-1] == b.base+"^{commit}" {
			if calls++; calls == 2 {
				return base.Out{Exit: 128}
			}
		}
		return w.Run(c)
	}
	b.evidence("the head", 0, []string{"WARN head-unresolved ev/a.txt: git does not say", "!does not resolve in"}, good)
}

// The story's status is held to its entry's at the commit: a git that fails on the way to the entry never passes.
func TestHandoffErrorsStatus(t *testing.T) {
	basetest.Beside(t)
	b := handoffSeed(t)
	view := strings.TrimPrefix(record.SprintViewPath(b.w.Root, record.SprintImplementation), b.w.Root+"/")
	entry := func(status string) string {
		return "sprint: 1\nstatus: in-progress\nstories:\n  1-1-a:\n    status: " + status + "\n    file: " + handoffAt + "\n"
	}
	at := b.grow(handoffStep{from: b.base, files: []string{handoffAt, handoffStatus + handoffDone, view, entry("draft")}},
		handoffStep{from: b.base, files: []string{handoffAt, handoffStatus + handoffDone, view, entry("review")}},
		handoffStep{from: b.base, files: []string{handoffAt, handoffStatus + handoffDone}})
	b.evidence("they differ", 1, []string{"REFUSED status-yaml-mismatch"}, at[0])
	b.evidence("they agree", 0, []string{"!SKIP STATUS"}, at[1])
	b.evidence("no view", 0, []string{"SKIP STATUS"}, at[2])
	w, total := b.w, 0
	ask := func(fail int) base.Result {
		b, calls := b, 0
		b.w.Run = func(c base.Cmd) base.Out {
			if len(c.Argv) > 2 && c.Argv[2] == "core.quotePath=off" {
				if calls++; calls == fail {
					return base.Out{Exit: 128}
				}
			}
			return w.Run(c)
		}
		res := base.Call(b.w, HandoffEvidenceVerb, handoffAt, b.base, at[0])
		total = calls
		return res
	}
	ask(0)
	if total < 4 {
		t.Fatalf("%d git calls seen", total)
	}
	for i, n := 1, total; i <= n; i++ {
		if res := ask(i); res.Exit != 2 {
			t.Errorf("call %d of %d fails: exit %d\n%s%s", i, n, res.Exit, res.Printed, res.PrintedErr)
		}
	}
}
