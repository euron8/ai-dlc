package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// goRelease commits the next release with this whole Go tree.
func (x *selfupWorld) goRelease(version string, tree map[string]string) string {
	x.t.Helper()
	x.dist.goLay(incomingGo, tree)
	return x.release(version, map[string]string{selfupTool: version + "\n"})
}

// goLay puts a whole Go tree at a place, whatever was there.
func (r *selfupRepo) goLay(at string, tree map[string]string) {
	r.t.Helper()
	if err := os.RemoveAll(filepath.Join(r.w.Root, at)); err != nil {
		r.t.Fatal(err)
	}
	for name, text := range tree {
		r.put(at+"/"+name, text)
		if name == "launch" {
			if err := os.Chmod(filepath.Join(r.w.Root, at, name), 0o755); err != nil {
				r.t.Fatal(err)
			}
		}
	}
}

// A self-update that landed moves only the tool's commit. When the apply is then given up and a newer release
// comes, the project's Go tree is neither the rulebook's release nor the incoming one, and nobody edited it.
func TestSelfupGateAfterAnAbandonedApply(t *testing.T) {
	basetest.Beside(t)
	x := selfupWorldToChange(t, selfupFirstMade, &selfupFirstHeld, basetest.OnlyThisTest)
	x.ask.safe = IncomingSafe
	trees := []map[string]string{goTree(), goTree("a/f.go", "package a // 1\n"), goTree("a/f.go", "package a // 2\n", "b/new.go", "package b\n")}
	var v, ids []string
	for i, tree := range trees {
		v = append(v, x.goRelease("1."+string(rune('1'+i))+".0", tree))
		ids = append(ids, x.dist.git("rev-parse", "HEAD:"+incomingGo))
	}
	if ids[0] == ids[1] || ids[1] == ids[2] || ids[0] == ids[2] {
		t.Fatal("the three releases do not have three Go trees")
	}
	place := x.place(incomingGo)
	stamp := func(rulebook, tool string) {
		x.put(StampRel, "version: 1.1.0\ncommit: "+rulebook+"\nskill_version: 1.2.0\nskill_commit: "+tool+"\ninstalled_at: 2026-01-01T00:00:00Z\nupstream: here\n")
	}
	ask := func() SelfupAnswer {
		a, err := selfupGate(x.w, x.ask, SelfupRange{Base: v[0], Theirs: v[2], Consumer: x.w.Root})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	x.put(x.place(selfupTool), "1.1.0\n")
	stamp(v[0], v[1])
	for i, tree := range trees {
		x.goLay(place, tree)
		if a := ask(); a.Outcome != SelfupOK {
			t.Errorf("the whole tree of release %d: %s\n%s", i, a.Outcome, selfupShown(a))
		}
	}
	// Each file of a mixed tree is some release's; the tree is none's.
	mixed := goTree("a/f.go", "package a // 1\n", "b/new.go", "package b\n")
	x.goLay(place, mixed)
	if a := ask(); a.Outcome != SelfupDefer || !strings.Contains(selfupShown(a), IncomingEdited) {
		t.Errorf("a mixed tree: %s\n%s", a.Outcome, selfupShown(a))
	}
	// Without the tool's own commit in the stamp the middle tree is an unknown one: the third release is what
	// the first case rests on.
	x.goLay(place, trees[1])
	stamp(v[0], v[0])
	if a := ask(); a.Outcome != SelfupDefer {
		t.Errorf("a tree no stamped release has: %s", a.Outcome)
	}
}
