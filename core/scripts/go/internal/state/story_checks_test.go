package state

import (
	"os"
	"path/filepath"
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
	w, c := basetest.World(t)
	c.SetEnv("HOME", t.TempDir())
	f := &storyDispatchFx{storyTransitionFx: &storyTransitionFx{t: t, c: c, w: w}}
	run := w.Run
	f.w.Run = func(cmd base.Cmd) base.Out {
		if cmd.Argv[0] == "gh" {
			return base.Out{}
		}
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		return run(cmd)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	const schema = "core/schemas/sprint-status.json"
	from, _ := base.InLayout(base.LayoutOf(root, has), schema)
	to, _ := base.InLayout(w.Layout, schema)
	f.put(filepath.Join(w.Root, to), f.get(filepath.Join(root, from)))
	story := record.OutputName + "/planning-artifacts/s3/stories/story-1-1-x.md"
	f.put(filepath.Join(w.Root, story), "---\nstatus: ready-for-dev\n---\n\n# Story\n")
	f.put(filepath.Join(record.OutputDir(w), "implementation-artifacts/sprint-status.yaml"),
		"sprint: 3\nstatus: in_progress\nstories:\n  one:\n    status: ready-for-dev\n    file: "+story+"\n")
	if res, out, errOut := f.run(record.SnapshotUpdate, "--init", "implementation"+".md", "3"); res.Exit != 0 {
		t.Fatalf("no snapshot: %+v\n%s%s", res, out, errOut)
	}
	f.git(w.Root, "add", "-A")
	f.git(w.Root, "commit", "-q", "-m", "one")
	f.two = f.git(w.Root, "rev-parse", "HEAD")
	f.wt = w.Root + "-s3-story-1-1"
	f.rec = filepath.Join(w.Root, ".git", "ai-dlc", "stories", "s3-1-1")
	return f
}

// The held-stories rule prints the command that dispatches a story; the command it prints is the verb here.
func TestStoryDispatchIsTheVerbTheHeldRulePrints(t *testing.T) {
	if checks.HeldDispatchVerb != StoryDispatchVerb {
		t.Errorf("the rule prints %q, the verb is %q", checks.HeldDispatchVerb, StoryDispatchVerb)
	}
}

// Each of the three rules is seen to answer: one refusal of each that only it gives, and one write they all pass.
func TestStoryTransitionThroughTheChecks(t *testing.T) {
	f := newStoryChecksFx(t)
	section := record.SnapshotSectionOpenItems
	kept, gone := "- an item that is kept in the history", "- an item that is kept nowhere at all"
	step := func(exit int, ops []string, texts ...string) {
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
	}
	step(0, []string{"--open-item", strings.TrimPrefix(kept, "- "), "--open-item", strings.TrimPrefix(gone, "- ")}, "held-stories: FAIL", "UNACCOUNTED one (1.1)")
	f.git(f.w.Root, "commit", "-q", "-am", "gate")
	f.put(record.GatelogMetricsPath(f.w), `{"v":1,"sprint":3,"gate":"planning","sha":"`+f.git(f.w.Root, "rev-parse", "HEAD")+`","check":"1"}`+"\n")
	f.put(record.SnapshotHistoryPath(f.w), kept+"\n")
	f.git(f.w.Root, "add", "-A")
	f.c.SetEnv("AI_DLC_SNAPSHOT_CONSERVATION_FLOOR", "1")

	step(1, []string{"--line-delete", section, gone}, "in no tracked markdown file", "no row written")
	step(1, []string{"--line-add", record.SnapshotSectionActivity, "- 2031-01-01T00:00Z ahead"}, "carries a stamp the snapshot must not hold", "no row written")
	step(0, []string{"--line-delete", section, kept, "--open-item", "held: 1.1 until the operator answers since " + f.w.Now().UTC().Format("20060102")}, "AGED-HOLD one (1.1)")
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
