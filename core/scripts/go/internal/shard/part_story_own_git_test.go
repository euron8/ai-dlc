package shard

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The map of a story's difference is drawn from the repository its worktree is in. A twin holds the same commits, so
// that repository answered as the project does; GIT_DIR of it is refused.
func TestPartDiffInheritedGitDir(t *testing.T) {
	r := partDiffSeed(t)
	want := r.partDiffRun(r.w, "c0", "big")
	twin := basetest.Twin(t, r.w)
	for _, c := range []struct {
		name, value string
		exit        int
	}{{"GIT_DIR", r.w.Root + "/.git", 0}, {"GIT_OBJECT_DIRECTORY", t.TempDir(), 0}, {"GIT_DIR", twin, 2}, {"GIT_DIR", twin + "/nowhere", 2}} {
		got := r.partDiffRun(basetest.Inherit(r.w, c.name, c.value), "c0", "big")
		if got.Exit != c.exit || c.exit == 0 && string(got.Printed) != string(want.Printed) ||
			c.exit == 2 && (len(got.Printed) != 0 || !strings.Contains(string(got.PrintedErr), "environment's GIT_DIR")) {
			t.Errorf("%s=%s: exit %d %s", c.name, c.value, got.Exit, got.PrintedErr)
		}
	}
	// The count of lines a fix moved, which starts git by itself.
	from, to := partRoRun(t, r.w, "rev-parse", "big"), partRoRun(t, r.w, "rev-parse", "value")
	route := func(w base.World) string { return fmt.Sprintf("%+v", PartGate1Rerun(w, r.w.Root, from, to, "")) }
	if own, got := route(r.w), route(basetest.Inherit(r.w, "GIT_OBJECT_DIRECTORY", t.TempDir())); got != own || !strings.Contains(own, "non-blank") {
		t.Errorf("a route under another object directory: %q, want %q", got, own)
	}
}

// Every question about a story's record is asked of the repository it names.
func TestPartRoInheritedGitDir(t *testing.T) {
	w, _ := basetest.World(t)
	partRoSeed(t, w)
	twin := basetest.Twin(t, w)
	for fn, args := range map[string][]string{
		"paths": {".", partRoStoryPath, "ready", "records"}, "waiver": {".", partRoStoryPath, "ready", "none, AC-1 waives it"},
		"story-base": {".", partRoStoryPath, "deleted", ""},
	} {
		want := partRoGitAsk(w, fn, args)
		for name, value := range map[string]string{"GIT_DIR": w.Root + "/.git", "GIT_OBJECT_DIRECTORY": t.TempDir()} {
			if got := partRoGitAsk(basetest.Inherit(w, name, value), fn, args); got != want || want.Answer == PartRoUnevaluable {
				t.Errorf("%s, %s=%s: %+v, want %+v", fn, name, value, got, want)
			}
		}
		if got := partRoGitAsk(basetest.Inherit(w, "GIT_DIR", twin), fn, args); got.Answer != PartRoUnevaluable || !strings.Contains(got.Text, "environment's GIT_DIR") {
			t.Errorf("%s, another repository: %+v", fn, got)
		}
	}
}
