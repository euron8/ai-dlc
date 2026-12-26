package prov

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// shutTree adds shut/mid/ln, a link to target, to a root and returns the function that closes the listing of
// shut. While it is closed, a path through shut/mid cannot be resolved and still opens.
func shutTree(t *testing.T, root, target string) (closeIt func()) {
	t.Helper()
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no listing can be closed to this test")
	}
	put(t, root, "shut/mid/keep.md", "x\n")
	if err := os.Symlink(target, filepath.Join(root, "shut", "mid", "ln")); err != nil {
		t.Fatal(err)
	}
	return func() { shutDir(t, filepath.Join(root, "shut")) }
}

func shutDir(t *testing.T, dir string) {
	t.Helper()
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	if err := os.Chmod(dir, 0o111); err != nil {
		t.Fatal(err)
	}
}

func wantRefusal(t *testing.T, name string, r base.Result, c *basetest.Control, verb string) {
	t.Helper()
	wantExit(t, name, r, 2)
	if !strings.Contains(c.Stderr(), verb+": ") || !strings.Contains(c.Stderr(), "its stored name is not known") {
		t.Errorf("%s: the refusal does not say why: %q", name, c.Stderr())
	}
}

// The story a one-shot names, when that name cannot be resolved, is not taken for another story.
func TestOneShotStoryThatCannotBeResolved(t *testing.T) {
	run := func(t *testing.T, ref string, closed bool) (base.Result, *basetest.Control, string) {
		t.Helper()
		w, c := distWorld(t)
		put(t, w.Root, "work/one.md", tBody)
		closeIt := shutTree(t, w.Root, filepath.Join(w.Root, "work"))
		put(t, w.Root, "work/shot.md", passOf(oneShot().with("artifact", ref).block()))
		if closed {
			closeIt()
		}
		r := Stamp(w, []string{"--profile", "bug-story-provenance", "--terminal", "work/shot.md", "work/one.md"})
		return r, c, slurp(t, w.Root+"/work/one.md")
	}
	t.Run("cannot be resolved", func(t *testing.T) {
		r, c, story := run(t, "shut/mid/ln/one.md", true)
		wantRefusal(t, "stamp", r, c, StampVerb)
		if story != tBody {
			t.Errorf("a refused stamp wrote the story:\n%s", story)
		}
	})
	t.Run("the directory can be listed", func(t *testing.T) {
		r, _, _ := run(t, "shut/mid/ln/one.md", false)
		wantExit(t, "stamp", r, 0)
	})
	t.Run("no such name", func(t *testing.T) {
		r, _, _ := run(t, "shut/none/one.md", true)
		wantExit(t, "stamp", r, 1)
	})
	t.Run("cannot be resolved from where the caller stands, and is the story from the root", func(t *testing.T) {
		w, _ := basetest.World(t, basetest.In("sub"))
		putSchema(t, w.Root, distSchemas, nil)
		put(t, w.Root, "work/x/one.md", tBody)
		put(t, w.Root, "sub/work/x/one.md", "# Another\n")
		put(t, w.Root, "sub/shot.md", passOf(oneShot().with("artifact", "work/x/one.md").block()))
		if os.Getuid() == 0 {
			t.Skip("no listing can be closed to the superuser")
		}
		shutDir(t, w.Root+"/sub/work")
		wantExit(t, "stamp", Stamp(w, []string{"--profile", "bug-story-provenance", "--terminal", "shot.md", "../work/x/one.md"}), 0)
	})
}

// The name a story's own block gives it is not replaced because it cannot be resolved.
func TestStoryOwnNameThatCannotBeResolved(t *testing.T) {
	const stamped = "\nartifact: work/one.md\n"
	run := func(t *testing.T, ref string, closed bool) (r base.Result, c *basetest.Control, before, after string) {
		t.Helper()
		w, c := distWorld(t)
		put(t, w.Root, "work/one.md", tBody)
		put(t, w.Root, "work/pass.md", passOf(native().block()))
		closeIt := shutTree(t, w.Root, filepath.Join(w.Root, "work"))
		args := []string{"--terminal", "work/pass.md", "work/one.md"}
		wantExit(t, "the first stamp", Stamp(w, args), 0)
		text := slurp(t, w.Root+"/work/one.md")
		before = strings.Replace(text, stamped, "\nartifact: "+ref+"\n", 1)
		if before == text {
			t.Fatalf("the first stamp named the story another way:\n%s", text)
		}
		put(t, w.Root, "work/one.md", before)
		if closed {
			closeIt()
		}
		r = Stamp(w, args)
		return r, c, before, slurp(t, w.Root+"/work/one.md")
	}
	t.Run("cannot be resolved", func(t *testing.T) {
		r, c, before, after := run(t, "shut/mid/ln/one.md", true)
		wantRefusal(t, "stamp", r, c, StampVerb)
		if after != before {
			t.Errorf("the story was written:\n%s", after)
		}
	})
	t.Run("the directory can be listed: the name is kept", func(t *testing.T) {
		r, _, before, after := run(t, "shut/mid/ln/one.md", false)
		wantExit(t, "stamp", r, 0)
		if after != before {
			t.Errorf("the story was written:\n%s", after)
		}
	})
	t.Run("no such name: the story is named anew", func(t *testing.T) {
		r, _, _, after := run(t, "shut/none/one.md", true)
		wantExit(t, "stamp", r, 0)
		if !strings.Contains(after, stamped) {
			t.Errorf("the story was not named anew:\n%s", after)
		}
	})
}

// A project root that cannot be resolved does not say that a file lies outside it.
func TestRootThatCannotBeResolved(t *testing.T) {
	// at is the root the World is given, as a path in the real one.
	world := func(t *testing.T, at string, closed bool) (w base.World, c *basetest.Control, real string) {
		t.Helper()
		w, c = distWorld(t)
		real = w.Root
		c.SetEnv(entryEnv, elsewhere(t, nil)) // the schema when the root given is not there
		put(t, real, "work/one.md", tBody)
		put(t, real, "work/pass.md", passOf(native().block()))
		retro := "do" + "cs/retro/s3/retro.md"
		put(t, real, retro, "# Retro\n")
		if err := os.Symlink(filepath.Join(real, retro), filepath.Join(real, "alias.md")); err != nil {
			t.Fatal(err)
		}
		closeIt := shutTree(t, real, real)
		if closed {
			closeIt()
		}
		w.Root = real + "/" + at
		return w, c, real
	}
	stamp := func(w base.World, real string) base.Result {
		return Stamp(w, []string{"--terminal", "work/pass.md", real + "/work/one.md"})
	}
	check := func(w base.World) base.Result { return Check(w, []string{"alias.md", "--allow-missing"}) }

	t.Run("stamp: cannot be resolved", func(t *testing.T) {
		w, c, real := world(t, "shut/mid/ln", true)
		wantRefusal(t, "stamp", stamp(w, real), c, StampVerb)
		if got := slurp(t, real+"/work/one.md"); got != tBody {
			t.Errorf("a refused stamp wrote the story:\n%s", got)
		}
	})
	t.Run("check: cannot be resolved", func(t *testing.T) {
		w, c, _ := world(t, "shut/mid/ln", true)
		wantRefusal(t, "check", check(w), c, CheckVerb)
	})
	t.Run("the directory can be listed", func(t *testing.T) {
		w, _, real := world(t, "shut/mid/ln", false)
		if r := check(w); r.Exit != 1 || rule(r) != RuleRetro {
			t.Errorf("check: want the retro rule: %+v", r)
		}
		wantExit(t, "stamp", stamp(w, real), 0)
		if got := slurp(t, real+"/work/one.md"); !strings.Contains(got, "\nartifact: work/one.md\n") {
			t.Errorf("the story is not named from the root:\n%s", got)
		}
	})
	t.Run("no such root: the caller's own path is kept", func(t *testing.T) {
		w, _, real := world(t, "shut/none/x", true)
		wantExit(t, "check", check(w), 0)
		wantExit(t, "stamp", stamp(w, real), 0)
		if got := slurp(t, real+"/work/one.md"); !strings.Contains(got, "\nartifact: "+real+"/work/one.md\n") {
			t.Errorf("the story does not keep the path given:\n%s", got)
		}
	})
}

// A name that steps back out of a link that cannot be resolved is refused where the artifact itself is
// resolved, before the rules that go by the typed name are asked.
func TestTypedNameThatCannotBeResolvedIsRefusedFirst(t *testing.T) {
	w, c := distWorld(t)
	put(t, w.Root, "far/deep/keep.md", "x\n")
	put(t, w.Root, "far/x.md", "# No block here\n")
	closeIt := shutTree(t, w.Root, filepath.Join(w.Root, "far", "deep"))
	args := []string{"shut/mid/ln/../x.md", "--allow-missing"}
	wantExit(t, "the directory can be listed", Check(w, args), 0)
	closeIt()
	if got := asTyped(w, args[0]); got != "" {
		t.Fatalf("the typed name was resolved to %q: this test has no subject", got)
	}
	wantRefusal(t, "check", Check(w, args), c, CheckVerb)
}

// nameOff is a name that is not the stored name and opens, in dir, what the stored name opens there: the
// first such among the candidates tried. "" when this disk has none of them.
func nameOff(t *testing.T, dir, stored string) string {
	t.Helper()
	want, err := os.Lstat(dir + "/" + stored)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(stored); i++ {
		for bit := 0; bit < 8; bit++ {
			b := []byte(stored)
			if b[i] ^= 1 << bit; b[i] == '/' || b[i] == 0 {
				continue
			}
			if st, err := os.Lstat(dir + "/" + string(b)); err == nil && os.SameFile(want, st) {
				return string(b)
			}
		}
	}
	return ""
}

// pathOff is a path of stored names under root with every name replaced by another name of it.
func pathOff(t *testing.T, root, rel string) string {
	t.Helper()
	at, other := root, ""
	for _, name := range strings.Split(strings.Trim(rel, "/"), "/") {
		o := nameOff(t, at, name)
		if o == "" {
			t.Skip("on this disk a name opens by its stored name alone, so no other name can be asked for: " + name)
		}
		other += "/" + o
		at += "/" + name
	}
	return other
}

// restore makes another name of an entry its stored name, so the first name is now another name of it.
func restore(t *testing.T, dir, name string) {
	t.Helper()
	o := strings.TrimPrefix(pathOff(t, dir, name), "/")
	if err := os.Rename(dir+"/"+name, dir+"/"+o); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == o {
			return
		}
	}
	t.Fatalf("the disk did not take %q as the stored name", o)
}

// offTree is a project for the rows below: root by its stored names, off the same root by other names.
type offTree struct {
	w         base.World
	c         *basetest.Control
	root, off string
}

func (e offTree) link(t *testing.T, to, rel string) {
	t.Helper()
	if err := os.Symlink(to, e.root+"/"+rel); err != nil {
		t.Fatal(err)
	}
}

func (e *offTree) at(root, cwd string) {
	e.w.Root, e.w.Cwd, e.w.FS = root, cwd, base.OSFS(cwd)
}

// said is a row's answer: the exit, the rules, which of the two pin findings, and the artifact line of the
// story when the row is about one.
func (e offTree) said(t *testing.T, r base.Result, story string) string {
	t.Helper()
	out := []string{"exit " + string(rune('0'+r.Exit))}
	if len(r.Findings) > 0 {
		out = append(out, rule(r))
	}
	for _, f := range r.Findings {
		if strings.Contains(f.Text, "RESIDUE is wrong") {
			out = append(out, "residue")
		}
		if strings.Contains(f.Text, "RETIRED PIN") {
			out = append(out, "pin")
		}
	}
	if story != "" {
		for _, line := range strings.Split(slurp(t, e.root+"/"+story), "\n") {
			if strings.HasPrefix(line, "artifact: ") {
				line = strings.Replace(line, e.root, "<root>", 1)
				line = strings.Replace(line, e.off, "<root by another name>", 1)
				line = strings.Replace(line, pathOff(t, e.root, "work")+"/", "/<work by another name>/", 1)
				line = strings.Replace(line, strings.TrimPrefix(pathOff(t, e.root, "work"), "/")+"/", "<work by another name>/", 1)
				out = append(out, line)
			}
		}
	}
	return strings.Join(out, "; ")
}

// What each verb answers when a path is asked for by another name than the stored one. An answer that was a
// refusal while names were kept as asked for stays one.
func TestAnswersUnderAnotherName(t *testing.T) {
	const (
		d       = "do" + "cs"
		retro   = d + "/retro/s3/retro.md"
		inD     = "retro/s3/retro.md" // the retro, when the root itself is the directory d
		residue = residuePrefix + "x.md"
		pin     = "bmad-review"
	)
	allow := func(e offTree, p string) base.Result { return Check(e.w, []string{p, "--allow-missing"}) }
	pass := func(e offTree, args ...string) base.Result {
		return Stamp(e.w, append([]string{"--terminal", "work/pass.md"}, args...))
	}
	shot := func(t *testing.T, e offTree, names, story string) base.Result {
		put(t, e.root, "work/shot.md", passOf(oneShot().with("artifact", names).block()))
		return Stamp(e.w, []string{"--profile", "bug-story-provenance", "--terminal", "work/shot.md", story})
	}
	own := func(t *testing.T, e offTree, ref string) { // a stamped story whose own line names it by ref
		wantExit(t, "the first stamp", pass(e, "work/one.md"), 0)
		text := slurp(t, e.root+"/work/one.md")
		put(t, e.root, "work/one.md", strings.Replace(text, "\nartifact: work/one.md\n", "\nartifact: "+ref+"\n", 1))
	}
	w, c := basetest.World(t)
	for _, r := range []struct {
		name, root string // root: the last name of the project root, "Proj" when empty
		want       string
		run        func(t *testing.T, e *offTree) (base.Result, string)
	}{
		{"check: a plain file, root and cwd by another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			e.at(e.off, e.off)
			return allow(*e, "work/plain.md"), ""
		}},
		{"check: a plain file, its directory and last name by another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			return allow(*e, pathOff(t, e.root, "work/plain.md")[1:]), ""
		}},
		{"check: a retro, root and cwd by another name", "", "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			e.at(e.off, e.off)
			return allow(*e, retro), ""
		}},
		{"check: a retro, every name another name", "", "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			return allow(*e, pathOff(t, e.root, retro)[1:]), ""
		}},
		{"check: a retro, through a link whose text holds other names", "", "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, pathOff(t, e.root, retro)[1:], "alias.md")
			return allow(*e, "alias.md"), ""
		}},
		{"check: stored by another name, asked for as a retro", "", "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			restore(t, e.root+"/"+d, "retro")
			return allow(*e, retro), ""
		}},
		{"check: stored by another name, a link's text names a retro", "", "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			restore(t, e.root+"/"+d, "retro")
			e.link(t, retro, "alias.md")
			return allow(*e, "alias.md"), ""
		}},
		{"check: stored by another name, a step back out of a link names a retro", "", "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			restore(t, e.root+"/"+d, "retro")
			e.link(t, d+"/retro/s3/deep", "ln")
			return allow(*e, "ln/../retro.md"), ""
		}},
		{"check: stored by another name, a step back out of a link names a retro that is a link", "", "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			if err := os.Remove(e.root + "/" + retro); err != nil {
				t.Fatal(err)
			}
			e.link(t, e.root+"/work/plain.md", retro)
			restore(t, e.root+"/"+d, "retro")
			e.link(t, d+"/retro/s3/deep", "ln")
			return allow(*e, "ln/../retro.md"), ""
		}},
		{"check: root is that directory, a link's text holds the root by another name", d, "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, filepath.Dir(e.off)+"/"+d+"/"+inD, "alias.md")
			return allow(*e, "alias.md"), ""
		}},
		{"check: root is that directory, a step back out of such a link", d, "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, filepath.Dir(e.off)+"/"+d+"/work", "ln")
			return allow(*e, "ln/../"+inD), ""
		}},
		{"check: root is that directory, only the root by another name", d, "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, inD, "alias.md")
			e.at(e.off, e.root)
			return allow(*e, "alias.md"), ""
		}},
		{"check: root is that directory, root and cwd by another name", d, "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, inD, "alias.md")
			e.at(e.off, e.off)
			return allow(*e, "alias.md"), ""
		}},
		{"check: root is that directory, root and cwd by another name, a step back out of a link", d, "exit 1; provenance-retro", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, "work", "ln")
			e.at(e.off, e.off)
			return allow(*e, "ln/../"+inD), ""
		}},
		{"check: root is that directory, all by stored names", d, "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, inD, "alias.md")
			return allow(*e, "alias.md"), ""
		}},
		{"check: a residue by another name", "", "exit 1; provenance-pin,provenance-retired-pin; residue", func(t *testing.T, e *offTree) (base.Result, string) {
			return Check(e.w, []string{pathOff(t, e.root, residue)[1:], "--require-skill", pin}), ""
		}},
		{"check: stored by another name, a link's text names a residue", "", "exit 1; provenance-pin,provenance-retired-pin; pin", func(t *testing.T, e *offTree) (base.Result, string) {
			restore(t, e.root, residue)
			e.link(t, residue, "alias.md")
			return Check(e.w, []string{"alias.md", "--require-skill", pin}), ""
		}},
		{"check: no such file under a directory by another name", "", "exit 1; provenance-absent", func(t *testing.T, e *offTree) (base.Result, string) {
			return allow(*e, pathOff(t, e.root, "work")[1:]+"/none.md"), ""
		}},
		{"extension: named by another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			put(t, e.root, "given/ext.json", `["house-review"]`)
			e.c.SetEnv(extEnv, pathOff(t, e.root, "given/ext.json")[1:])
			return Check(e.w, []string{"house.md"}), ""
		}},
		{"extension: through a link whose text holds other names", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			put(t, e.root, "given/ext.json", `["house-review"]`)
			e.link(t, pathOff(t, e.root, "given/ext.json")[1:], "ext")
			e.c.SetEnv(extEnv, "ext")
			return Check(e.w, []string{"house.md"}), ""
		}},
		{"extension: found by the search, root by another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			put(t, e.root, ".claude/"+extTail, `["house-review"]`)
			e.at(e.off, e.off)
			return Check(e.w, []string{"house.md"}), ""
		}},
		{"extension: none there under another name", "", "exit 1; provenance-field", func(t *testing.T, e *offTree) (base.Result, string) {
			e.c.SetEnv(extEnv, pathOff(t, e.root, "work")[1:]+"/none.json")
			return Check(e.w, []string{"house.md"}), ""
		}},
		{"stamp: root and cwd by another name", "", "exit 0; artifact: work/one.md", func(t *testing.T, e *offTree) (base.Result, string) {
			e.at(e.off, e.off)
			return pass(*e, "work/one.md"), "work/one.md"
		}},
		{"stamp: a new story, absolute, its root by another name", "", "exit 0; artifact: work/one.md", func(t *testing.T, e *offTree) (base.Result, string) {
			return pass(*e, e.off+"/work/one.md"), "work/one.md"
		}},
		{"stamp: a new story, absolute, only the World's root by another name", "", "exit 0; artifact: work/one.md", func(t *testing.T, e *offTree) (base.Result, string) {
			e.at(e.off, e.root)
			return pass(*e, e.root+"/work/one.md"), "work/one.md"
		}},
		{"stamp: a new story, its directory by another name", "", "exit 0; artifact: work/one.md", func(t *testing.T, e *offTree) (base.Result, string) {
			return pass(*e, pathOff(t, e.root, "work")[1:]+"/one.md"), "work/one.md"
		}},
		{"stamp --check: a story with no block, its root by another name", "", "exit 1; provenance-drift", func(t *testing.T, e *offTree) (base.Result, string) {
			return pass(*e, "--check", e.off+"/work/one.md"), ""
		}},
		{"stamp --check: a current story asked for by another name", "", "exit 0; artifact: work/one.md", func(t *testing.T, e *offTree) (base.Result, string) {
			own(t, *e, "work/one.md")
			return pass(*e, "--check", e.off+pathOff(t, e.root, "work/one.md")), "work/one.md"
		}},
		{"stamp --check: the story's own line holds another name", "", "exit 0; artifact: <work by another name>/one.md", func(t *testing.T, e *offTree) (base.Result, string) {
			own(t, *e, pathOff(t, e.root, "work")[1:]+"/one.md")
			return pass(*e, "--check", "work/one.md"), "work/one.md"
		}},
		{"stamp --check: the story's own line names another story by another name", "", "exit 1; provenance-drift", func(t *testing.T, e *offTree) (base.Result, string) {
			own(t, *e, pathOff(t, e.root, "work/two.md")[1:])
			return pass(*e, "--check", "work/one.md"), ""
		}},
		{"stamp --check: the story's own line names no file under another name, only the World's root by another name", "", "exit 1; provenance-drift", func(t *testing.T, e *offTree) (base.Result, string) {
			own(t, *e, pathOff(t, e.root, "work")[1:]+"/none.md")
			e.at(e.off, e.root)
			return pass(*e, "--check", e.root+"/work/one.md"), ""
		}},
		{"stamp: a one-shot names its story by another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			return shot(t, *e, pathOff(t, e.root, "work/one.md")[1:], "work/one.md"), ""
		}},
		{"stamp: a one-shot's story through a link whose text holds another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			e.link(t, pathOff(t, e.root, "work")[1:], "ln")
			return shot(t, *e, "ln/one.md", "work/one.md"), ""
		}},
		{"stamp: a one-shot names another story by another name", "", "exit 1; provenance-stamp", func(t *testing.T, e *offTree) (base.Result, string) {
			return shot(t, *e, pathOff(t, e.root, "work/two.md")[1:], "work/one.md"), ""
		}},
		{"stamp: the pass by another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			return Stamp(e.w, []string{"--terminal", pathOff(t, e.root, "work/pass.md")[1:], "work/one.md"}), ""
		}},
		{"stamp: a series whose directory is by another name", "", "exit 0", func(t *testing.T, e *offTree) (base.Result, string) {
			return Stamp(e.w, []string{"--series", pathOff(t, e.root, "work")[1:] + "/s1-adv", "work/one.md"}), ""
		}},
		{"stamp: a series whose last part is another name", "", "exit 1; provenance-stamp", func(t *testing.T, e *offTree) (base.Result, string) {
			off := strings.TrimSuffix(pathOff(t, e.root+"/work", "s1-adv-p2.md")[1:], "-p2.md")
			return Stamp(e.w, []string{"--series", "work/" + off, "work/one.md"}), ""
		}},
	} {
		t.Run(r.name, func(t *testing.T) {
			top, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			c.SetEnv(extEnv, "")
			last := r.root
			if last == "" {
				last = "Proj"
			}
			e := offTree{w: w, c: c, root: top + "/Quarry/" + last}
			putSchema(t, e.root, distSchemas, nil)
			put(t, e.root, "work/plain.md", "# No block here\n")
			put(t, e.root, "work/one.md", tBody)
			put(t, e.root, "work/two.md", tBody)
			put(t, e.root, "work/pass.md", passOf(native().block()))
			put(t, e.root, "work/s1-adv-p2.md", passOf(native().block()))
			put(t, e.root, "house.md", doc(skillBlock("house-review").block()))
			put(t, e.root, residue, doc(native().block()))
			put(t, e.root, retro, "# Retro\n")
			put(t, e.root, d+"/retro/s3/deep/keep.md", "x\n")
			put(t, e.root, inD, "# Retro\n")
			e.off = top + pathOff(t, top, "Quarry/"+last)
			e.at(e.root, e.root)
			res, story := r.run(t, &e)
			got := e.said(t, res, story)
			t.Logf("ROW\t%s\t%s", r.name, got)
			if got != r.want {
				t.Errorf("answered %q, want %q", got, r.want)
			}
		})
	}
}

// Under a file there is nothing: no extension, no other story, and no root for a story to be inside.
func TestNamesUnderAFile(t *testing.T) {
	w, _ := distWorld(t)
	story := put(t, w.Root, "a.md", "x")
	for _, p := range []string{"gone/x", "a.md/x"} {
		if _, _, found, err := extension(w, options{extPath: p, extGiven: true}); found || err != nil {
			t.Errorf("%s as the extension: found %v, %v", p, found, err)
		}
		if same, err := names(w, p, story); same || err != nil {
			t.Errorf("%s as a story: %v, %v", p, same, err)
		}
		in := w
		in.Root = w.Root + "/" + p
		if got, err := artifactName(in, story, "as given"); got != "as given" || err != nil {
			t.Errorf("%s as the root: %q, %v", p, got, err)
		}
	}
}
