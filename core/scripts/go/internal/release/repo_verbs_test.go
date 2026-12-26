package release

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

var repoVerbNames = []string{RenderVerbInvariants, RenderVerbVocabulary, RenderVerbPaths, RenderVerbDigest,
	RepoVerbInvariants, RepoVerbVocabulary, RepoVerbPaths, RepoVerbDigest, RepoVerbDocRefs, RepoVerbRulebook, RepoVerbMap}

func repoVerb(t *testing.T, name string) base.Verb {
	t.Helper()
	for _, v := range base.Verbs() {
		if v.Name == name {
			return v
		}
	}
	t.Fatalf("%s is not registered", name)
	return base.Verb{}
}

// repoFolder is made on an empty folder of its own, where nothing may be started: a row whose rule starts no git
// needs no repository of its own.
func repoFolder(t *testing.T, made base.World) base.World {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	made.Root, made.Cwd, made.FS = root, root, base.OSFS(root)
	made.Run = func(c base.Cmd) base.Out {
		t.Errorf("a rule on a plain folder starts %v", c)
		return base.Out{Err: os.ErrInvalid}
	}
	return made
}

// repoWorld is a small tree of this repository's form that all four documents can be rendered in.
func repoWorld(t *testing.T, made base.World, c *basetest.Control) base.World {
	t.Helper()
	w := repoFolder(t, made)
	put(t, w, "VERSION", "1.0.0\n")
	put(t, w, repoDocs+"x", "")
	put(t, w, repoSkillFile, "# s\n\n## Rule\n\n| Intensity | Trigger |\n|---|---|\n| `full` | x |\n\n"+
		strings.Repeat("## s\nbody\n\n", renderDigestFloor))
	put(t, w, renderDigestFile, "# d\n\n"+renderDigestHeading+"\n"+renderDigestEnd+"\n")
	put(t, w, renderPathFile, "# u\n\n"+renderPathHeading+"\nold\n\n## Next\n")
	put(t, w, "core/schemas/s.json", `{"f": {"enum": ["a"]}}`)
	c.SetEnv(renderDigestCutEnv, "20")
	for _, v := range repoVocabularies() {
		for _, p := range append([]string{v.Owner}, v.Readers...) {
			if _, err := os.Stat(filepath.Join(w.Root, p)); err != nil {
				put(t, w, p, "## Verdict\n\nA | B\n\nClass: C | D\n")
			}
		}
	}
	return w
}

func TestRepoVerbsGuard(t *testing.T) {
	right, c := basetest.World(t)
	put(t, right, "VERSION", "1\n")
	installed, ci := basetest.World(t, basetest.Installed())
	put(t, installed, "VERSION", "1\n")
	directory := repoFolder(t, right)
	put(t, directory, "VERSION/x", "")
	wrong := map[string]struct {
		w base.World
		c *basetest.Control
	}{"installed": {installed, ci}, "no version": {repoFolder(t, right), c}, "version is a directory": {directory, c}}
	for _, name := range repoVerbNames {
		v := repoVerb(t, name)
		if want := map[bool]string{true: "", false: base.GroupReleasePush}[strings.HasPrefix(name, "render ")]; v.Group != want {
			t.Errorf("%s: group %q", name, v.Group)
		}
		if r := v.Run(right, []string{"--write"}); r.Exit != 2 {
			t.Errorf("%s takes an argument: %d", name, r.Exit)
		}
		for what, m := range wrong {
			before := len(m.c.Stderr())
			if r := v.Run(m.w, nil); r.Exit != 2 || !strings.Contains(m.c.Stderr()[before:], "this repository only") {
				t.Errorf("%s, %s: %d %q", name, what, r.Exit, m.c.Stderr()[before:])
			}
		}
	}
}

func TestRenderVerbs(t *testing.T) {
	made, c := basetest.World(t)
	for i, name := range repoVerbNames[:4] {
		w := repoWorld(t, made, c)
		check, render := repoVerb(t, repoVerbNames[4+i]), repoVerb(t, name)
		if r := check.Run(w, nil); r.Exit != 1 || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Text, name) {
			t.Errorf("%s before a render: %+v %s", check.Name, r, c.Stderr())
		}
		if r := render.Run(w, nil); r.Exit != 0 {
			t.Fatalf("%s: %+v %s", name, r, c.Stderr())
		}
		if r := check.Run(w, nil); r.Exit != 0 || len(r.Findings) != 0 {
			t.Errorf("%s after a render: %+v", check.Name, r)
		}
		path := map[string]string{RenderVerbInvariants: renderInvariantPath, RenderVerbVocabulary: renderVocabularyPath,
			RenderVerbPaths: renderPathFile, RenderVerbDigest: renderDigestFile}[name]
		first, _ := os.ReadFile(filepath.Join(w.Root, path))
		render.Run(w, nil)
		if again, _ := os.ReadFile(filepath.Join(w.Root, path)); string(again) != string(first) || len(first) == 0 {
			t.Errorf("%s: a second render changed the file", name)
		}
		put(t, w, path, string(first)+"x\n")
		if r := check.Run(w, nil); r.Exit != map[bool]int{true: 1, false: 0}[i < 2] {
			t.Errorf("%s with a line after the end: %d", check.Name, r.Exit)
		}
		if err := os.Rename(filepath.Join(w.Root, path), filepath.Join(w.Root, "moved")); err != nil {
			t.Fatal(err)
		}
		if r := check.Run(w, nil); r.Exit != 1 || len(r.Findings) != 1 {
			t.Errorf("%s with its file gone: %+v", check.Name, r)
		}
		if err := os.Symlink(filepath.Join(w.Root, "moved"), filepath.Join(w.Root, path)); err != nil {
			t.Fatal(err)
		}
		if r := render.Run(w, nil); r.Exit != 2 {
			t.Errorf("%s through a link: %d", name, r.Exit)
		}
		if err := os.Remove(filepath.Join(w.Root, path)); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(w.Root, path), 0o755); err != nil {
			t.Fatal(err)
		}
		if r, s := render.Run(w, nil), check.Run(w, nil); r.Exit != 2 || s.Exit != 2 {
			t.Errorf("%s over a directory: %d, check %d", name, r.Exit, s.Exit)
		}
	}
}

func TestRenderSources(t *testing.T) {
	made, ctl := basetest.World(t)
	for _, c := range []struct {
		name, verb, path, text string
		exit                   int
		says                   string
	}{
		{"skill is no text", RepoVerbDigest, repoSkillFile, "## a\xff\n", 2, "not UTF-8"},
		{"skill holds a NUL", RepoVerbDigest, repoSkillFile, "## a\x00\n", 2, "NUL on line 1"},
		{"skill too short", RenderVerbDigest, repoSkillFile, "## a\nb\n", 1, "headings stand past"},
		{"a directory with no row", RenderVerbPaths, "core/nowhere/x", "", 1, "no row in the install table"},
		{"schema does not parse", RenderVerbVocabulary, "core/schemas/s.json", "{", 1, "cannot be rendered"},
		{"schema repeats a key", RenderVerbVocabulary, "core/schemas/t.json", `{"a":1,"a":1}`, 1, "stands twice"},
		{"owner lost its set", RenderVerbVocabulary, repoRolesDir + "/qa" + repoMD, "none\n", 1, "has no member"},
		{"digest lost its marker", RenderVerbDigest, renderDigestFile, renderDigestHeading + "\n", 1, "no end marker"},
	} {
		w, before := repoWorld(t, made, ctl), len(ctl.Stderr())
		put(t, w, c.path, c.text)
		r := repoVerb(t, c.verb).Run(w, nil)
		said := ctl.Stderr()[before:]
		for _, f := range r.Findings {
			said += f.Rule + " " + f.Text + "\n"
		}
		if r.Exit != c.exit || !strings.Contains(said, c.says) {
			t.Errorf("%s: %d %q", c.name, r.Exit, said)
		}
	}
}

func TestRenderDocWithFindings(t *testing.T) {
	made, c := basetest.World(t)
	w := repoWorld(t, made, c)
	put(t, w, "core/nowhere/x", "")
	if d, err := RenderPathMapping(w); err != nil || d.Text != "" || len(d.Findings) != 1 {
		t.Errorf("a document with a finding has a text: %+v %v", d, err)
	}
	w = repoWorld(t, made, c)
	put(t, w, "core/loose", "")
	if d, err := RenderPathMapping(w); err != nil || len(d.Findings) != 0 {
		t.Errorf("a file under core was taken for a directory: %+v %v", d, err)
	}
	put(t, w, "core/schemas/a\x1b.json", "{")
	d, err := renderVocabularyFrom(w, []repoVocabulary{{Name: "n", ID: "I1", Owner: "core/none", Set: func() []string { return []string{"a"} }}})
	if s := fmt.Sprint(d.Findings); err != nil || !strings.Contains(s, "names core/none, which is not there") || !strings.Contains(s, `a\x1b.json cannot`) {
		t.Errorf("%q %v", s, err)
	}
}

func TestRepoText(t *testing.T) {
	for in, want := range map[string]string{"\x00a": "p holds a NUL on line 1", "a\nb\x00": "p holds a NUL on line 2", "a\xff": "p is not UTF-8 text", "é\n": "<nil>"} {
		if _, err := repoTextOf("p", []byte(in)); fmt.Sprint(err) != want {
			t.Errorf("%q: %v", in, err)
		}
	}
	for in, want := range map[string]int{"# a": 1, "###### a": 6, "####### a": 0, "#a": 0, "#\ta": 0, "#": 0, "a": 0, " # a": 0} {
		if n, _ := repoHeading(in); n != want {
			t.Errorf("%q: %d", in, n)
		}
	}
}

func TestRepoTree(t *testing.T) {
	w, _ := basetest.World(t)
	put(t, w, "core/b"+repoMD, "b")
	put(t, w, "core/a/c"+repoMD, "c")
	put(t, w, "core/a/d.txt", "\xff")
	tr := newRepoTree(w)
	files, err := tr.texts(repoMD, "core", "templates")
	if err != nil || len(files) != 2 || files[0].Path != "core/a/c"+repoMD || files[1].Text != "b" {
		t.Errorf("%v %v", files, err)
	}
	if _, err := tr.texts(".txt", "core"); err == nil {
		t.Error("bytes that are no text were read as text")
	}
	if _, err := tr.texts(".none", "core"); err == nil {
		t.Error("reading nothing is no answer")
	}
	if ok, err := tr.has("core/b" + repoMD + "/x"); ok || err != nil {
		t.Errorf("below a file: %v %v", ok, err)
	}
	if err := os.Symlink("b"+repoMD, filepath.Join(w.Root, "core/l"+repoMD)); err != nil {
		t.Fatal(err)
	}
	if _, err := newRepoTree(w).under("core"); err == nil {
		t.Error("a link was walked")
	}
	if s, err := newRepoTree(w).text("core/l" + repoMD); s != "b" || err != nil {
		t.Errorf("a file behind a link: %q %v", s, err)
	}
	if err := os.Symlink("/dev/null", filepath.Join(w.Root, "core/n"+repoMD)); err != nil {
		t.Fatal(err)
	}
	if _, err := newRepoTree(w).text("core/n" + repoMD); err == nil {
		t.Error("a device was read as an empty file")
	}
}

// The table and the rules are joined both ways. I12 is the path mapping's, and I16 the doc references' too.
func TestRepoRulesTable(t *testing.T) {
	want := map[string]bool{repoRulePlaced: true}
	for _, r := range repoMapRules() {
		for _, id := range r.IDs {
			want[id] = true
		}
	}
	have := map[string]bool{}
	for _, r := range RepoRules() {
		have[r.ID] = true
		if !want[r.ID] {
			t.Errorf("%s stands in the table and no rule reports under it", r.ID)
		}
	}
	for id := range want {
		if !have[id] {
			t.Errorf("a rule reports under %s, which is not in the table", id)
		}
	}
}

func TestRepoMapRun(t *testing.T) {
	w, c := basetest.World(t)
	rule := func(id string, err error, found ...string) repoMapRule {
		return repoMapRule{IDs: []string{id}, Judge: func(*repoTree) (out []base.Finding, _ error) {
			for _, f := range found {
				out = append(out, repoFind(f, "p", 1, "t"))
			}
			return out, err
		}}
	}
	if r := repoMapRun(w, []repoMapRule{rule("I1", nil), rule("I2", nil)}); r.Exit != 0 {
		t.Errorf("%+v", r)
	}
	if r := repoMapRun(w, []repoMapRule{rule("I1", nil, "I1"), rule("I2", nil, "I2")}); r.Exit != 1 || len(r.Findings) != 2 {
		t.Errorf("%+v", r)
	}
	r := repoMapRun(w, []repoMapRule{rule("I1", errors.New("no such part"), "I1"), rule("I2", errors.New("unreadable")), rule("I3", nil, "I3")})
	if r.Exit != 2 || len(r.Findings) != 2 || !strings.Contains(c.Stderr(), "no such part") || !strings.Contains(c.Stderr(), "unreadable") {
		t.Errorf("a rule that could not judge hid something: %+v %q", r, c.Stderr())
	}
	if r := repoMapRun(w, []repoMapRule{rule("I1", nil, "I9")}); r.Exit != 2 {
		t.Errorf("a finding under another rule's id passed: %+v", r)
	}
}
