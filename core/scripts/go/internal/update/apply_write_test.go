package update

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// applyFailFS refuses the writes to one path.
type applyFailFS struct {
	base.FS
	at string
}

func (f applyFailFS) WriteFile(at string, data []byte, mode uint32) error {
	if strings.HasSuffix(at, f.at) {
		return errors.New("no room")
	}
	return f.FS.WriteFile(at, data, mode)
}

func TestApplyWrite(t *testing.T) {
	basetest.Beside(t)
	w, _, r := classifyPairToChange(t, basetest.OnlyThisTest, classifyFiles{"core/a": "a1\n", "core/old": "old\n"}, classifyFiles{"core/a": "a2\n", "core/t": "made\n"},
		classifyFiles{"d/a": "a1\n", "d/old": "old\n", "d/kept": "kept\n", "d/new": "new\n"})
	git(t, w, w.Root, "add", "d/old", "d/kept")
	git(t, w, w.Root, "commit", "-q", "-m", "project")
	outside := t.TempDir()
	must(t, os.Symlink(outside, filepath.Join(w.Root, "out")))
	must(t, os.Symlink("d", filepath.Join(w.Root, "in")))
	must(t, os.Symlink("nowhere", filepath.Join(w.Root, "lost")))
	must(t, os.Symlink("a", filepath.Join(w.Root, "d/link")))

	is := func(when, name, want string) {
		t.Helper()
		got, err := os.ReadFile(filepath.Join(w.Root, name))
		if err != nil {
			got = []byte("-")
		}
		if string(got) != want {
			t.Errorf("%s: %s holds %q, want %q", when, name, got, want)
		}
	}
	side := func(name string) applySide {
		t.Helper()
		s, err := applyProjectSide(r.Proj, name)
		must(t, err)
		return s
	}
	at := func(w base.World) *applyPull { return &applyPull{w: w, refs: r} }
	row := ApplyRow{Kind: ApplyResolved, Code: "done", Subject: "x"}
	place := func(name string, was applySide) applyStep {
		return applyStep{Kind: applyStepPlace, Core: "core/a", Project: name, Was: was, Mode: "755", Row: row}
	}

	// What is refused before the first write, and again at the write itself.
	for _, c := range []struct {
		name, at string
		was      applySide
	}{
		{"it changed since", "d/a", applySide{Blob: strings.Repeat("1", 40), Mode: "644"}},
		{"it came since", "d/a", applySide{}},
		{"it went since", "d/none", side("d/a")},
		{"its mode changed since", "d/a", applySide{Blob: side("d/a").Blob, Mode: "755"}},
		{"a link that came since", "d/link", applySide{}},
		{"below a link that leads out", "out/x", applySide{}},
		{"below that and one more", "out/y/x", applySide{}},
		{"below a link to nothing", "lost/x", applySide{}},
		{"below a file", "d/a/x", applySide{}},
	} {
		a := at(w)
		if err := a.ready([]applyStep{place("d/fresh", applySide{}), place(c.at, c.was)}); err == nil {
			t.Errorf("%s: the look before the first write passes it", c.name)
		}
		if err := a.write([]applyStep{place(c.at, c.was)}); err == nil || a.rep.Wrote || len(a.rep.Rows) > 0 {
			t.Errorf("%s: %v, wrote %v, rows %v", c.name, err, a.rep.Wrote, a.rep.Rows)
		}
	}
	is("after the refusals", "d/a", "a1\n")
	if left, err := os.ReadDir(outside); err != nil || len(left) > 0 {
		t.Errorf("outside the project: %v, %v", left, err)
	}

	// The plain way, in one run; the second step stands below a link that stays in the project.
	a := at(w)
	steps := []applyStep{place("d/a", side("d/a")), place("in/deep/er/a", applySide{}),
		{Kind: applyStepScaffold, Core: "core/t", Project: "docs/t", Mode: "644", Row: row},
		{Kind: applyStepText, Core: "core/a", Project: "d/kept", Was: side("d/kept"), Data: []byte("merged\n"), Mode: "644", Row: row},
		{Kind: applyStepDelete, Core: "core/old", Project: "d/old", Was: side("d/old"), Row: row, Decision: &ApplyDecision{Kind: "pristine-delete"}}}
	must(t, a.ready(steps))
	if a.rep.Wrote {
		t.Error("the look before the first write says it wrote")
	}
	must(t, a.write(steps))
	is("placed", "d/a", "a2\n")
	is("placed below a link", "d/deep/er/a", "a2\n")
	is("scaffold", "docs/t", "made\n")
	is("merged", "d/kept", "merged\n")
	is("deleted", "d/old", "-")
	if side("d/a").Mode != "755" || side("docs/t").Mode != "644" || !a.rep.Wrote || len(a.rep.Rows) != 5 || len(a.rep.Decisions) != 1 {
		t.Errorf("modes %v %v, wrote %v, %d rows, %d decisions", side("d/a"), side("docs/t"), a.rep.Wrote, len(a.rep.Rows), len(a.rep.Decisions))
	}

	// A mode alone, and one that is right already.
	a = at(w)
	must(t, a.write([]applyStep{{Kind: applyStepMode, Core: "core/a", Project: "docs/t", Was: side("docs/t"), Mode: "755", Row: row}}))
	is("a mode", "docs/t", "made\n")
	if side("docs/t").Mode != "755" {
		t.Error("the mode did not change")
	}
	a = at(applyBrokenWorld(w, "docs/t"))
	must(t, a.write([]applyStep{{Kind: applyStepMode, Core: "core/a", Project: "docs/t", Was: side("docs/t"), Mode: "755", Row: row}}))
	if a.rep.Wrote {
		t.Error("a mode that is right already was written")
	}

	// git will not remove what it does not track: the file stays and the operator is asked.
	a = at(w)
	must(t, a.write([]applyStep{{Kind: applyStepDelete, Core: "core/new", Project: "d/new", Was: side("d/new"), Row: row, Decision: &ApplyDecision{Kind: "pristine-delete"}}}))
	is("not git's", "d/new", "new\n")
	if len(a.rep.Rows) != 1 || a.rep.Rows[0].Kind != ApplyDecide || len(a.rep.Decisions) != 0 {
		t.Errorf("a file git will not remove: %+v", a.rep)
	}

	// A write that fails ends the run there; one that says it wrote and did not is seen.
	a = at(applyBrokenWorld(w, "d/new"))
	if err := a.write([]applyStep{place("d/one", applySide{}), place("d/new", side("d/new")), place("d/two", applySide{})}); err == nil || !a.rep.Wrote || len(a.rep.Rows) != 1 {
		t.Errorf("a write that fails: %v, %+v", err, a.rep)
	}
	is("before the failure", "d/one", "a2\n")
	is("after the failure", "d/two", "-")
	lost := w
	lost.FS = applyLostWrites{w.FS}
	a = at(lost)
	if err := a.write([]applyStep{place("d/two", applySide{})}); err == nil || !a.rep.Wrote || len(a.rep.Rows) != 0 {
		t.Errorf("a write that was lost: %v, %+v", err, a.rep)
	}

	// The project's skills go to its list first. Cut short there, a second run ends the same.
	refile := func() applyStep {
		return applyStep{Kind: applyStepRefile, List: side(applySkillsRel), Core: "core/a", Project: "d/new", Was: side("d/new"), Data: []byte("{}\n"), Mode: "644", Row: row}
	}
	a = at(applyBrokenWorld(w, "d/new"))
	if err := a.write([]applyStep{refile()}); err == nil {
		t.Error("a refile whose second write fails is taken for done")
	}
	is("cut short", applySkillsRel, "{}\n")
	is("cut short", "d/new", "new\n")
	a = at(w)
	must(t, a.write([]applyStep{refile()}))
	is("run again", applySkillsRel, "{}\n")
	is("run again", "d/new", "a2\n")
}

func applyBrokenWorld(w base.World, at string) base.World {
	w.FS = applyFailFS{w.FS, at}
	return w
}
