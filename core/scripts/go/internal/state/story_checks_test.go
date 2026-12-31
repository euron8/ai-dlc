package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// newStoryChecksFx is a project of sprint 3 with one story and a snapshot, where the snapshot writer asks the three
// real rules: nothing stands in for them.
func newStoryChecksFx(t *testing.T) *storyDispatchFx {
	t.Helper()
	w, c, _ := storyChecksMade.Copy(t)
	return storyChecksOver(t, w, c)
}

func storyChecksOver(t *testing.T, w base.World, c *basetest.Control) *storyDispatchFx {
	t.Helper()
	c.SetEnv("HOME", t.TempDir())
	w.Run = storyChecksNamed(w.Run)
	f := &storyDispatchFx{storyTransitionFx: &storyTransitionFx{t: t, c: c, w: w}}
	f.two = f.git(w.Root, "rev-parse", "HEAD")
	f.wt = w.Root + "-s3-story-1-1"
	f.rec = filepath.Join(w.Root, ".git", "ai-dlc", "stories", "s3-1-1")
	return f
}

func storyChecksNamed(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	return func(cmd base.Cmd) base.Out {
		if cmd.Argv[0] == "gh" {
			return base.Out{}
		}
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		return run(cmd)
	}
}

var storyChecksMade = basetest.Prepare(func(m *basetest.Making) error {
	w := m.World
	w.Run = storyChecksNamed(w.Run)
	schema, text, err := retroShipped(w.Layout, "core/schemas/sprint-status.json")
	if err != nil {
		return err
	}
	story := record.OutputName + "/planning-artifacts/s3/stories/story-1-1-x.md"
	for rel, text := range map[string]string{schema: text, story: "---\nstatus: ready-for-dev\n---\n\n# Story\n",
		record.OutputName + "/implementation-artifacts/sprint-status.yaml": "sprint: 3\nstatus: in_progress\nstories:\n  one:\n    status: ready-for-dev\n    file: " + story + "\n"} {
		at := filepath.Join(w.Root, rel)
		if err := errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, []byte(text), 0o644)); err != nil {
			return err
		}
	}
	if res := record.SnapshotUpdate(w, []string{"--init", "implementation" + ".md", "3"}); res.Exit != 0 {
		return fmt.Errorf("no snapshot: exit %d\n%s", res.Exit, m.Control.Stderr())
	}
	return sessionTestCommit(w, "one", nil)
})

// The held-stories rule prints the command that dispatches a story; the command it prints is the verb here.
func TestStoryDispatchIsTheVerbTheHeldRulePrints(t *testing.T) {
	if checks.HeldDispatchVerb != StoryDispatchVerb {
		t.Errorf("the rule prints %q, the verb is %q", checks.HeldDispatchVerb, StoryDispatchVerb)
	}
}

// The four rules, in three verbs, are asked by a story's transition. Conservation and the stamp rule give a refusal
// here, and the held-stories rule reports without one. The last call sees all four: it is accepted by conservation and
// the stamp rule, the budget moves an entry out of it, and the held-stories rule names an aged hold.
func TestStoryTransitionThroughTheChecks(t *testing.T) {
	w, c, _ := storyChecksMade.CopyToChange(t, basetest.BetweenRuns)
	f := storyChecksOver(t, w, c)
	section := record.SnapshotSectionOpenItems
	kept, gone := "- an item that is kept in the history", "- an item that is kept nowhere at all"
	// older is the oldest Recent Activity entry: long, so that the window of the last call's ceiling is wide.
	older := "- 2000-01-01T00:00Z older " + strings.Repeat("x", 4000)
	step := func(exit int, ops []string, texts ...string) string {
		t.Helper()
		before := f.snap()
		res, out, errOut := f.run(StoryTransition, append([]string{"s3-1-1", "ready-for-dev", "in-progress", "dev-1", "--"}, ops...)...)
		all := out + errOut
		for _, x := range texts {
			if !strings.Contains(all, x) {
				t.Errorf("%q: does not say %q:\n%s", ops, x, all)
			}
		}
		if res.Exit != exit || (f.snap() == before) != (exit != 0) {
			t.Errorf("%q: exit %d, want %d; written %v\n%s", ops, res.Exit, exit, f.snap() != before, all)
		}
		return all
	}
	step(0, []string{"--line-add", record.SnapshotSectionActivity, older, "--open-item", strings.TrimPrefix(kept, "- "), "--open-item", strings.TrimPrefix(gone, "- ")}, "held-stories: FAIL", "UNACCOUNTED one (1.1)")
	f.git(f.w.Root, "commit", "-q", "-am", "gate")
	f.put(record.GatelogMetricsPath(f.w), `{"v":1,"sprint":3,"gate":"planning","sha":"`+f.git(f.w.Root, "rev-parse", "HEAD")+`","check":"1"}`+"\n")
	f.git(f.w.Root, "add", "-A")
	f.c.SetEnv("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR", "1")
	// The last call's operations, first while no tracked file holds the line they delete: conservation refuses them.
	last := []string{"--line-delete", section, kept, "--open-item", "held: 1.1 until the operator answers since " + f.w.Now().UTC().Format("20060102")}
	step(1, last, "in no tracked markdown file", "no row written")
	f.put(record.SnapshotHistoryPath(f.w), kept+"\n")
	f.git(f.w.Root, "add", "-A")

	step(1, []string{"--line-delete", section, gone}, "in no tracked markdown file", "no row written")
	step(1, []string{"--line-add", record.SnapshotSectionActivity, "- 2031-01-01T00:00Z ahead"}, "carries a stamp the snapshot must not hold", "no row written")
	// All four rules are asked of this one call. The budget is set from the snapshot's size, less half of the older
	// entry: the candidate is some 2000 bytes past it, more than the grace of a tenth, and fits once that entry moves.
	f.c.SetEnv("AI_DLC_BUDGET_PIPELINE_SNAPSHOT_MD", strconv.Itoa((len(f.snap())-len(older)/2)/4))
	all := step(0, last, "stamp check passed on 2 added line(s)", "1 entr(ies) moved to history by the budget", "AGED-HOLD one (1.1)")
	// A check that could not judge stops no write, so the acceptance is told from that by its words.
	if strings.Contains(all, "NOT JUDGED by the conservation check") {
		t.Errorf("conservation did not judge the accepted call:\n%s", all)
	}
	if snap, history := f.snap(), f.get(record.SnapshotHistoryPath(f.w)); strings.Contains(snap, older) || strings.Contains(snap, kept) || !strings.Contains(history, older+"\n") {
		t.Errorf("the older entry did not move to the history, or the deleted line stayed:\n%s", snap)
	}
}

func TestStoryDispatchThroughTheChecks(t *testing.T) {
	f := newStoryChecksFx(t)
	res, out, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD")
	if res.Exit != 0 || !strings.Contains(out, StoryDispatchBrief) || !strings.Contains(out, "held-stories: ") {
		t.Fatalf("%+v\n%s%s", res, out, errOut)
	}
	if f.git(f.wt, "rev-parse", "HEAD") != f.two || !strings.HasPrefix(f.text(), "dispatch: "+f.two+"\n") {
		t.Errorf("the worktree or the record is not the base's: %q", f.text())
	}
	if strings.Count(f.snap(), "Z story s3-1-1 ready-for-dev->in-progress") != 1 {
		t.Errorf("the row is not in the snapshot:\n%s", f.snap())
	}
}
