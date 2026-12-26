package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A snapshot whose place under the project root cannot be resolved is not taken for one outside the root: a
// call the conservation rule would judge is refused, and nothing is written.
func TestSnapshotUpdateUnresolved(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no listing can be closed to this test")
	}
	// The project's root is named by a link that lies below shut/in, and the snapshot by its own path, so the
	// two are compared as resolved.
	f := snapshotUpdateWorld(t)
	f.put(f.snap, snapshotTestDoc)
	f.conservation = snapshotStubSays(1, "ERROR 1 line destroyed")
	root := f.w.Root
	shut := filepath.Join(root, "shut")
	if err := os.MkdirAll(filepath.Join(shut, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(shut, "in", "back")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	f.w.Root = link
	chmod := func(mode os.FileMode) {
		t.Helper()
		if err := os.Chmod(shut, mode); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	losing := []string{"--snapshot", f.snap, "--close-item", "alpha"}

	// Listable: the rule runs and refuses.
	f.refused(1, SnapshotRefusedConservation, "REFUSED by the conservation check", losing...)
	if c := f.calls[0]; c.verb != snapshotConservationVerb || c.args[1] != OutputName+"/"+SnapshotName {
		t.Errorf("the conservation call: %+v", c)
	}
	f.calls = nil

	// Not listable: the root's path cannot be resolved, and the call is refused before any rule is asked.
	chmod(0o111)
	got := f.refused(2, "", "cannot be resolved", losing...)
	if !strings.Contains(got, "REFUSED: "+f.snap+": ") || !strings.Contains(got, "nothing written.") || strings.Count(got, "\n") != 2 {
		t.Errorf("the refusal: %q", got)
	}
	if v := f.calledVerbs(); v != "" {
		t.Errorf("asked before the refusal: %s", v)
	}
	// A call that loses nothing has no question for the rule, and is written as before.
	f.run(0, "--snapshot", f.snap, "--open-item", "one more")
	if !strings.Contains(f.get(f.snap), "- one more\n") {
		t.Error("a call that loses nothing was not written")
	}
	chmod(0o755)
	f.calls = nil

	// A snapshot outside the root is written without the rule.
	far := filepath.Join(t.TempDir(), "s.md")
	f.put(far, snapshotTestDoc)
	f.run(0, "--snapshot", far, "--close-item", "alpha")
	if v := f.calledVerbs(); strings.Contains(v, snapshotConservationVerb) || strings.Contains(f.get(far), "alpha") {
		t.Errorf("a snapshot outside the root: asked %s, file %q", v, f.get(far))
	}
	// So is one when the root itself is not there: nothing is under it.
	f.w.Root = filepath.Join(root, "gone", "root")
	f.run(0, losing...)
	if v := f.calledVerbs(); strings.Contains(v, snapshotConservationVerb) || strings.Contains(f.get(f.snap), "alpha") {
		t.Errorf("a root that is not there: asked %s", v)
	}
}

// A snapshot of the project is judged by the conservation rule under its stored name, whichever of the two,
// the root or the snapshot, is asked for by another.
func TestSnapshotUpdateAnotherName(t *testing.T) {
	for _, c := range []struct {
		label string
		snap  func(f *snapshotUpdateFx) string
	}{
		{"the root", func(f *snapshotUpdateFx) string {
			standAt(&f.w, otherRootOf(t, f.w.Root))
			return f.snap
		}},
		{"the root above the snapshot", func(f *snapshotUpdateFx) string {
			return otherRootOf(t, f.w.Root) + "/" + OutputName + "/" + SnapshotName
		}},
		{"the snapshot", func(f *snapshotUpdateFx) string { return otherNameOf(t, f.snap) }},
	} {
		f := snapshotUpdateWorld(t)
		f.put(f.snap, snapshotTestDoc)
		f.conservation = snapshotStubSays(1, "ERROR 1 line destroyed")
		f.refused(1, SnapshotRefusedConservation, "REFUSED by the conservation check", "--snapshot", c.snap(f), "--close-item", "alpha")
		if got := f.calls[0].args[1]; got != OutputName+"/"+SnapshotName {
			t.Errorf("another name for %s: the rule was asked about %s", c.label, got)
		}
	}
}

// A path under a file is one where nothing is there: rotate keeps it as given, and update takes it as outside
// the root.
func TestSnapshotPathsUnderAFile(t *testing.T) {
	w, _ := basetest.World(t)
	os.WriteFile(w.Root+"/Finch.Txt", []byte("x"), 0o644)
	away := w
	away.Root = w.Root + "/Gone"
	for _, p := range []string{w.Root + "/Missing/in/a.md", w.Root + "/Finch.Txt/in/a.md"} {
		if got, asked, err := (snapshotRotation{w: w}).physical(p); got != p || asked != p || err != nil {
			t.Errorf("rotate, %s: %q %q %v", p, got, asked, err)
		}
		if _, under, err := snapshotRootRel(away, p); under || err != nil {
			t.Errorf("update, snapshot %s: %v %v", p, under, err)
		}
		at := w
		at.Root = p
		if _, under, err := snapshotRootRel(at, w.Root+"/a.md"); under || err != nil {
			t.Errorf("update, root %s: %v %v", p, under, err)
		}
	}
}
