package update

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// Overrides the operator had edited before the pull. No row of the pull names the resolved one: its record alone takes it.
// A row names the other, whose resolution is not in the file, and it stays the operator's.
func TestPullGatherOverrides(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	at := func(name string) string { return ".claude/skills/k/overrides/" + name }
	names := []string{at("resolved"), at("undone")}
	for _, n := range names {
		g.lay(n, ovrText("H"))
	}
	g.commitAll()
	for _, n := range names {
		g.lay(n, ovrText("O"))
	}
	snap := *g.snapshot()
	u := newPullUp(t, g.w)
	snap.Run, snap.Theirs = "run-1-1", u.ships
	for _, n := range names {
		for _, step := range []struct {
			kind OvrKind
			now  string
		}{{OvrMerge, "MO"}, {OvrStamp, "SMO"}} {
			before, err := OvrBefore(g.p, n)
			must(t, err)
			g.lay(n, ovrText(step.now))
			must(t, OvrRecord(g.p, step.kind, filepath.Join(g.r, n), before))
		}
	}
	g.lay(at("undone"), ovrText("O"))
	put(t, g.r, ".git/ai-dlc-pull/"+snap.Run+"/apply.out", "WORKLIST\toverride-drift\t"+at("undone")+"\tdetail\n")
	got, err := pullGather(g.w, g.p, g.r+"/.git", snap, pullPair{dist: u.dir, theirs: u.ships}, nil)
	must(t, err)
	if paths := pullOwnPaths(got.own(snap, nil)); !reflect.DeepEqual(paths, []string{at("resolved")}) {
		t.Errorf("the pull's: %q", paths)
	}
	if !got.Named.Keep[at("undone")] || !got.Overrides.Hold[at("undone")] {
		t.Error("the row that names the held override did not reach the choice")
	}
	if got.State != nil || got.StateWhy == nil {
		t.Error("a project without the declaration of its state")
	}

	// Without a snapshot of this theirs every changed file is the pull's.
	other, err := pullGather(g.w, g.p, g.r+"/.git", snap, pullPair{theirs: strings.Repeat("e", 40)}, []string{at("undone")})
	must(t, err)
	paths := pullOwnPaths(other.own(snap, nil))
	slices.Sort(paths)
	if other.Begun || !reflect.DeepEqual(paths, []string{at("resolved")}) || len(other.Selected.Take) != 2 {
		t.Errorf("another theirs: %q, %d", paths, len(other.Selected.Take))
	}
}
