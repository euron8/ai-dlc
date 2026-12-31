package update

import (
	"slices"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestClassifyMatch(t *testing.T) {
	for _, c := range []struct {
		spec, path string
		want       bool
	}{
		{"core/scripts/*", "core/scripts/go/internal/base/fs.go", true},
		{"core/scripts/*", "core/scripts.md", false},
		{"core/hooks/ai-dlc-*.sh", "core/hooks/ai-dlc-x.sh", true},
		{"core/hooks/ai-dlc-*.sh", "core/hooks/ai-dlc-.sh", true},
		{"core/hooks/ai-dlc-*.sh", "core/hooks/other.sh", false},
		{"a*a", "a", false},
		{"core/skills/x/**", "core/skills/x/deep/f", true},
		{"core/git-hooks/pre-push", "core/git-hooks/pre-push", true},
		{"core/git-hooks/pre-push", "core/git-hooks/pre-push2", false},
		{"core/dir", "core/dir/f", true},
		{"a*b*c", "a/b/x/c", true},
		{"a*b*c", "a/c/b", false},
	} {
		if got := classifyMatch(c.spec, c.path); got != c.want {
			t.Errorf("%s on %s: %v", c.spec, c.path, got)
		}
	}
}

// The set at both commits, against git's own reading of the same list; a listing that fails is no answer.
func TestClassifyMachinery(t *testing.T) {
	basetest.Beside(t)
	w, _, r := classifyPair(t, classifyFiles{
		"core/scripts/old.sh": "1", "core/scripts/go/a.go": "1", "core/hooks/ai-dlc-x.sh": "1", "core/hooks/mine.sh": "1",
		"core/rules/sub/é.md": "1", "core/skills/ai-dlc/SKILL.md": "1", "docs/x.md": "1",
	}, classifyFiles{
		"core/scripts/old.sh": "-", "core/scripts/go/a.go": "2", "core/scripts/go/b.go": "1", "core/skills/ai-dlc/SKILL.md": "2",
	}, nil)
	got, err := ClassifyMachinery(r.Dist, r.Base, r.Theirs)
	want := []string{"core/hooks/ai-dlc-x.sh", "core/rules/sub/é.md", "core/scripts/go/a.go", "core/scripts/go/b.go", "core/scripts/old.sh"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("set: %q, %v", got, err)
	}
	got, err = ClassifyMachineryChanged(r.Dist, r.Base, r.Theirs)
	want = []string{"core/scripts/go/a.go", "core/scripts/go/b.go", "core/scripts/old.sh"}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("changed: %q, %v", got, err)
	}
	for _, refs := range [][2]string{{r.Base, "no-such-ref"}, {"no-such-ref", r.Theirs}} {
		if got, err := ClassifyMachinery(r.Dist, refs[0], refs[1]); err == nil {
			t.Errorf("%v: %q and no error", refs, got)
		}
		if got, err := ClassifyMachineryChanged(r.Dist, refs[0], refs[1]); err == nil {
			t.Errorf("%v changed: %q and no error", refs, got)
		}
	}
	for _, args := range [][3]string{{"none", "HEAD", r.Proj.Root()}, {"HEAD", "none", r.Proj.Root()}, {"HEAD", "HEAD", r.Proj.Root() + "/none"}} {
		if _, err := ClassifyOpen(w, r.Dist.Dir(), args[0], args[1], args[2]); err == nil {
			t.Errorf("opened with %v", args)
		}
	}
}

// The list equals the kept one while that file exists.
func TestClassifyMachineryIsTheKeptList(t *testing.T) {
	kept := classifyKeptList(t, "machinery:")
	for i, s := range kept {
		if s == "core/scripts/ai-dlc/*" {
			kept[i] = "core/scripts/*"
		}
	}
	if len(kept) == 0 || !slices.Equal(kept, classifyMachinery) {
		t.Errorf("setup-sites.md has %q", kept)
	}
}

// A verb started in one project and asked about another works in the other.
func TestClassifyWorldIsTheProjects(t *testing.T) {
	basetest.Beside(t)
	project, _ := basetest.World(t, basetest.Installed())
	put(t, project.Root, "x", "1")
	p, err := ProjOpen(project, project.Root)
	must(t, err)
	r := ClassifyRefs{Proj: p}
	other, _ := basetest.World(t)
	w := classifyWorld(other, r)
	out := w.Run(base.Cmd{Argv: []string{"git", "rev-parse", "--show-toplevel"}, Env: nil})
	if string(out.Stdout) != r.Proj.Root()+"\n" || w.Root != r.Proj.Root() || w.Layout != base.Installed {
		t.Errorf("%q %s %v", out.Stdout, w.Root, w.Layout)
	}
}
