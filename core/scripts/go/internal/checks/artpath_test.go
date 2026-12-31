package checks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// One row for each class of path, and the nearest path that is not in it. `box` holds areas, `box/one` is a
// declared one; `log/rec` is a scan root of two names.
func TestArtpathClassify(t *testing.T) {
	in := ArtpathInput{
		Areas:        []string{"box/one", "box/one/deep"},
		ScanRoots:    []string{"box", "log/rec"},
		NotSprintIDs: []string{"s93-2", "adr-s162"},
	}
	for _, c := range []struct{ path, class, area, numbers string }{
		{"box/one/prd.md", ArtpathConforming, "box/one", ""},
		{"box/one/s7/kind.md", ArtpathConforming, "box/one", "7"},
		{"box/one/s7/a/kind.md", ArtpathConforming, "box/one", "7"},
		{"box/one/s7-kind.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/kind-s7.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/sprint-7-kind.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/S7/kind.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/sprint-7/kind.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/s7/s7-kind.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/s0-kind.md", ArtpathNonconforming, "box/one", "0"},
		{"box/one/s7/s007-kind.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/a/s7/kind.md", ArtpathNonconforming, "box/one", "7"},
		{"box/one/sprint-status.md", ArtpathConforming, "box/one", ""},
		{"box/one/plans7-kind.md", ArtpathConforming, "box/one", ""},
		{"box/one/s7kind.md", ArtpathConforming, "box/one", ""},
		{"box/one/s7/kind-s8.md", ArtpathAmbiguous, "box/one", "7 8"},
		{"box/one/s7-s8.md", ArtpathAmbiguous, "box/one", "7 8"},
		// the longest declared area holds the slot
		{"box/one/deep/s7/kind.md", ArtpathConforming, "box/one/deep", "7"},
		// an area nobody declared: the directory below a root of one name, or a root of two names
		{"box/two/s7/kind.md", ArtpathConforming, "box/two", "7"},
		{"box/two/x/s7/kind.md", ArtpathNonconforming, "box/two", "7"},
		{"log/rec/s7/kind.md", ArtpathConforming, "log/rec", "7"},
		{"log/rec/x/s7/kind.md", ArtpathNonconforming, "log/rec", "7"},
		{"box/s7-kind.md", ArtpathNonconforming, "box", "7"},
		{"box/s7/kind.md", ArtpathNoArea, "", "7"},
		{"box/sprint-7/kind.md", ArtpathNoArea, "", "7"},
		{"box/s7/kind-s8.md", ArtpathAmbiguous, "", "7 8"},
		// under no scan root there is no area, so no place for a sprint
		{"other/s7/kind.md", ArtpathNonconforming, "", "7"},
		{"other/kind.md", ArtpathConforming, "", ""},
		// a declared id that is no sprint, and the same id inside a longer name
		{"box/one/s93-2-plan.md", ArtpathConforming, "box/one", ""},
		{"box/one/S93-2-plan.md", ArtpathConforming, "box/one", ""},
		{"box/one/s93-21-plan.md", ArtpathNonconforming, "box/one", "93"},
		{"box/one/s7/adr-s162.md", ArtpathConforming, "box/one", "7"},
		{"box/one/s93-2-s8.md", ArtpathNonconforming, "box/one", "8"},
		// stories under no sprint directory
		{"box/one/stories/story-297-1-slug.md", ArtpathNonconforming, "box/one", "297"},
		{"box/one/stories/story-s297-1-slug.md", ArtpathNonconforming, "box/one", "297"},
		{"box/one/stories/story-168-process.md", ArtpathStoryNoSprint, "box/one", ""},
		{"box/one/stories/notes.md", ArtpathStoryNoSprint, "box/one", ""},
		{"box/one/stories/story-7-8-s9.md", ArtpathAmbiguous, "box/one", "7 9"},
		{"box/one/s7/stories/story-168-1-slug.md", ArtpathConforming, "box/one", "7"},
		{"box/one/s7/stories/notes.md", ArtpathConforming, "box/one", "7"},
		{"box/one/histories/story-297-1-slug.md", ArtpathConforming, "box/one", ""},
		// numbers too long to be told apart are one number
		{"box/one/s1234567890123456/kind-s1234567890123457.md", ArtpathNonconforming, "box/one", "(more than 15 digits)"},
		// a token whose number cannot be read
		{"box/one/sprint-s7.md", ArtpathSelfCheck, "box/one", ""},
	} {
		got := ArtpathClassify(func() ArtpathInput { in.Paths = []string{c.path}; return in }())
		if len(got) != 1 {
			t.Fatalf("%s: %d rows", c.path, len(got))
		}
		r := got[0]
		if r.Class != c.class || r.Area != c.area || strings.Join(r.Numbers, " ") != c.numbers || r.Path != c.path {
			t.Errorf("%s: %s, area %q, numbers %q; want %s, %q, %q", r.Path, r.Class, r.Area, r.Numbers, c.class, c.area, c.numbers)
		}
		if (r.Detail == "") != (r.Class == ArtpathConforming) {
			t.Errorf("%s: %s with detail %q", c.path, r.Class, r.Detail)
		}
	}
}

// The name shown as at fault is the one on disk, not the form it is read in.
func TestArtpathDetailNamesTheFile(t *testing.T) {
	in := ArtpathInput{Areas: []string{"box/one"}, ScanRoots: []string{"box"}, Paths: []string{"box/one/stories/story-297-1-slug.md"}}
	if d := ArtpathClassify(in)[0].Detail; !strings.Contains(d, "`story-297-1-slug.md`") {
		t.Errorf("detail %q does not name the file", d)
	}
	in.Paths = []string{"box/one/s7-a/s7-b.md"}
	if d := ArtpathClassify(in)[0].Detail; !strings.Contains(d, "`s7-a`") {
		t.Errorf("detail %q does not name the first place at fault", d)
	}
}

const artpathSkill = "core/skills/ai-dlc"

const (
	artpathGrammarText  = "# g\n\n```scan-roots\nbox\nlog/rec\n```\n\nareas:\n  box/one\n"
	artpathContractText = "x: y\nconsumer_artifact_paths_file: declared/paths.txt\n"
)

// artpathWorld is a World whose tree has a grammar, with the named files tracked.
func artpathWorld(t *testing.T, tracked []string, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	artpathPut(t, w.Root, artpathSkill+"/artifact-path-grammar.md", artpathGrammarText)
	artpathPut(t, w.Root, artpathSkill+"/layer-contract.yaml", artpathContractText)
	artpathTrack(t, w.Root, tracked...)
	return w, c
}

func artpathPut(t *testing.T, root, rel, text string) {
	t.Helper()
	at := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func artpathTrack(t *testing.T, root string, files ...string) {
	t.Helper()
	for _, f := range files {
		artpathPut(t, root, f, "x\n")
	}
	artpathRunGit(t, root, append([]string{"add", "-f", "--"}, append(files, ".")...)...)
}

func artpathRunGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	if refusal := basetest.MakeRefusal(cmd.Args); refusal != "" {
		t.Fatal(refusal)
	}
	home := t.TempDir()
	cmd.Dir, cmd.Env = dir, append(basetest.CleanEnv(), "HOME="+home, "TMPDIR="+home)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v: %s", args, err, out)
	}
	return string(out)
}

// artpathPlain puts a plain file where a directory was, or would be.
func artpathPlain(t *testing.T, root, path string) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(root, path)); err != nil {
		t.Fatal(err)
	}
	artpathPut(t, root, path, "x\n")
}

// artpathShut runs do while nobody may read a file or a directory of the tree.
func artpathShut(t *testing.T, root, rel string, do func()) {
	t.Helper()
	at := filepath.Join(root, rel)
	st, err := os.Stat(at)
	if err == nil {
		err = os.Chmod(at, 0)
	}
	if err != nil {
		t.Fatal(err)
	}
	do()
	if err := os.Chmod(at, st.Mode().Perm()); err != nil {
		t.Fatal(err)
	}
}

func artpathPaths(r base.Result) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Path)
	}
	return strings.Join(out, " ")
}

func artpathWant(t *testing.T, r base.Result, exit int, status, findings string, values ...string) {
	t.Helper()
	if r.Exit != exit || r.Status != status || artpathPaths(r) != findings {
		t.Errorf("exit %d, status %q, findings %q; want %d, %q, %q\n%s%s", r.Exit, r.Status, artpathPaths(r), exit, status, findings, r.Printed, r.PrintedErr)
	}
	for i := 0; i+1 < len(values); i += 2 {
		if r.Values[values[i]] != values[i+1] {
			t.Errorf("value %s is %q, want %q", values[i], r.Values[values[i]], values[i+1])
		}
	}
}

func TestArtifactPathsVerb(t *testing.T) {
	files := []string{
		"box/one/s7/kind.md", "box/one/s7-kind.md", "box/one/s7/kind-s8.md", "box/s7/kind.md",
		"box/one/stories/notes.md", "src/s7-kind.go", "log/rec/s9-a.md",
	}
	w, _ := artpathWorld(t, files)
	r := base.Call(w, ArtpathVerb)
	artpathWant(t, r, 1, "", "box/one/s7-kind.md log/rec/s9-a.md",
		"examined", "6", "blocking", "2", "ambiguous", "1", "no_area", "1", "story_no_sprint", "1", "unsafe", "0")
	const move = "run `scripts/ai-dlc/go/ai-dlc sync artifact-paths` to print the plan, read the plan, then run `scripts/ai-dlc/go/ai-dlc sync artifact-paths --apply` to apply it.\n"
	if said := string(r.Printed) + string(r.PrintedErr); !strings.Contains(said, "The artifact-path migration moves the paths refused here, and names any it cannot move with the reason: "+move) {
		t.Errorf("the migration is not named:\n%s", said)
	}
	for _, name := range []string{"box/one/s7/kind-s8.md", "box/s7/kind.md", "box/one/stories/notes.md"} {
		if !strings.Contains(string(r.Printed), name) {
			t.Errorf("%s is not refused and not named either:\n%s", name, r.Printed)
		}
	}
	report := base.Call(w, ArtpathVerb, "--report")
	artpathWant(t, report, 1, "", artpathPaths(r), "examined", "6", "blocking", "2")
	if strings.Contains(string(r.Printed), "REPORT") || strings.Contains(string(r.Printed), "UNSAFE-NAME") {
		t.Errorf("the counts by directory belong to --report alone, and a class with no name is not printed:\n%s", r.Printed)
	}
	census := func(r base.Result) string {
		var out []string
		for _, l := range strings.Split(string(r.Printed), "\n") {
			if rest, ok := strings.CutPrefix(l, "REPORT "); ok {
				out = append(out, strings.TrimLeft(rest, " "))
			}
		}
		return strings.Join(out, "; ")
	}
	const one = "1 AMBIGUOUS box/one/s7; 1 NO-AREA box/s7; 1 NONCONFORMING box/one; 1 NONCONFORMING log/rec; 1 STORY-NO-SPRINT box/one/stories"
	if got := census(report); got != one {
		t.Errorf("the counts by directory: %s", got)
	}
	// Only what is tracked is judged.
	artpathRunGit(t, w.Root, "rm", "-q", "--cached", "box/one/s7-kind.md", "log/rec/s9-a.md")
	artpathWant(t, base.Call(w, ArtpathVerb), 0, "", "", "examined", "4", "blocking", "0")

	var more []string
	for i := range artpathShown + 1 {
		more = append(more, fmt.Sprintf("log/rec/s7/s8-%02d.md", i))
	}
	artpathTrack(t, w.Root, more...)
	if got := census(base.Call(w, ArtpathVerb, "--report")); !strings.HasPrefix(got, "31 AMBIGUOUS log/rec/s7; 1 AMBIGUOUS ") {
		t.Errorf("the largest count is not first: %s", got)
	}
	last := more[len(more)-1]
	if r := base.Call(w, ArtpathVerb); strings.Contains(string(r.Printed), last) || !strings.Contains(string(r.Printed), "and 2 more") {
		t.Errorf("a long list is not cut:\n%s", r.Printed)
	}
	if r := base.Call(w, ArtpathVerb, "--report"); !strings.Contains(string(r.Printed), last) {
		t.Errorf("--report does not print every name:\n%s", r.Printed)
	}
}

func TestArtifactPathsNothingToJudge(t *testing.T) {
	w, _ := artpathWorld(t, []string{"src/s7-kind.go"})
	r := base.Call(w, ArtpathVerb)
	artpathWant(t, r, 0, "SKIP", "", "examined", "0")
	if r.Reason != "empty" || !strings.Contains(string(r.Printed), "EXAMINED NOTHING") {
		t.Errorf("reason %q, printed %s", r.Reason, r.Printed)
	}
}

func TestArtifactPathsCannotRun(t *testing.T) {
	w, _ := artpathWorld(t, []string{"box/one/s7/kind.md"})
	artpathWant(t, base.Call(w, ArtpathVerb), 0, "", "")
	for _, args := range [][]string{
		{"--root"}, {"--root", ""}, {"--grammar"}, {"--root", "nowhere"}, {"--grammar", "nowhere.md"}, {"--reports"}, {"box"},
	} {
		artpathWant(t, base.Call(w, ArtpathVerb, args...), 2, "", "")
	}
	for name, text := range map[string]string{
		"no scan root":              "areas:\n  box/one\n",
		"no area":                   "```scan-roots\nbox\n```\n",
		"an area that is not UTF-8": "```scan-roots\nbox\n```\n\nareas:\n  box/one\n  box/t\xff\n",
		// nothing can be judged under an area that is itself a sprint token
		"a sprint for an area": "```scan-roots\nbox\n```\n\nareas:\n  box/s7\n",
		"one after a capital":  "```scan-roots\nbox\n```\n\nareas:\n  box/Zed\n  box/s8\n",
	} {
		artpathPut(t, w.Root, artpathSkill+"/artifact-path-grammar.md", text)
		if r := base.Call(w, ArtpathVerb); r.Exit != 2 {
			t.Errorf("%s: exit %d", name, r.Exit)
		}
	}
	artpathPut(t, w.Root, artpathSkill+"/artifact-path-grammar.md", artpathGrammarText)
	artpathWant(t, base.Call(w, ArtpathVerb), 0, "", "")
	for _, call := range []string{"rev-parse", "ls-files"} {
		w := w
		run := w.Run
		w.Run = func(c base.Cmd) base.Out {
			if strings.Contains(strings.Join(c.Argv, " "), call) {
				return base.Out{Err: base.ErrTimeout, Stdout: []byte("true\n")}
			}
			return run(c)
		}
		artpathWant(t, base.Call(w, ArtpathVerb), 2, "", "")
	}
	artpathTrack(t, w.Root, "box/one/sprint-s7.md")
	artpathWant(t, base.Call(w, ArtpathVerb), 2, "", "")
	artpathRunGit(t, w.Root, "rm", "-q", "-f", "box/one/sprint-s7.md")
	artpathWant(t, base.Call(w, ArtpathVerb), 0, "", "")
	artpathPut(t, w.Root, ".git/index", "zebra\n")
	artpathWant(t, base.Call(w, ArtpathVerb), 2, "", "")
	if err := os.RemoveAll(filepath.Join(w.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	artpathWant(t, base.Call(w, ArtpathVerb), 2, "", "")
}

// A name is judged as its bytes, never as git would quote it; one that holds a tab or a line end is named and
// not judged.
func TestArtifactPathsRawNames(t *testing.T) {
	w, _ := artpathWorld(t, []string{"box/one/s7/caf\u00e9.md", "box/one/s7/a\"b.md", "box/one/s7/a\\b.md", "box/one/s7-a\tb.md", "box/one/s7-a\nb.md"})
	r := base.Call(w, ArtpathVerb)
	artpathWant(t, r, 0, "", "", "examined", "5", "unsafe", "2", "blocking", "0")
	if !strings.Contains(string(r.Printed), `box/one/s7-a\tb.md`) {
		t.Errorf("the name with a tab is not shown:\n%s", r.Printed)
	}
}

// What the project declares is read from its own file, and a line of it that is not read is named.
func TestArtifactPathsDeclared(t *testing.T) {
	w, _ := artpathWorld(t, []string{"box/one/s93-2.md", "box/new/x/s7/kind.md"})
	artpathWant(t, base.Call(w, ArtpathVerb), 1, "", "box/new/x/s7/kind.md box/one/s93-2.md")
	artpathPut(t, w.Root, "declared/paths.txt", "areas:\n  box/new/x\n\nnot-sprint-ids:\n  s93-2\n  no token here\n")
	r := base.Call(w, ArtpathVerb)
	artpathWant(t, r, 0, "", "", "examined", "2")
	if !strings.Contains(string(r.Printed), "NOT READ in declared/paths.txt") {
		t.Errorf("a declaration that is not read is not named:\n%s", r.Printed)
	}
}

// A path the caller gives is read from where the caller stands, and git answers about the tree judged.
func TestArtifactPathsWhere(t *testing.T) {
	other, _ := artpathWorld(t, []string{"box/one/s7-kind.md"})
	w, _ := artpathWorld(t, []string{"box/one/s7/kind.md"}, basetest.In("sub/dir"))
	artpathWant(t, base.Call(w, ArtpathVerb), 0, "", "")
	artpathWant(t, base.Call(w, ArtpathVerb, "--root", "../.."), 0, "", "")
	artpathWant(t, base.Call(w, ArtpathVerb, "--root", other.Root), 1, "", "box/one/s7-kind.md")
	artpathPut(t, w.Root, "sub/dir/g.md", strings.Replace(artpathGrammarText, "box/one", "box/two", 1))
	artpathWant(t, base.Call(w, ArtpathVerb, "--grammar", "g.md"), 0, "", "")
	if r := base.Call(w, ArtpathVerb, "--grammar", "sub/dir/g.md"); r.Exit != 2 {
		t.Errorf("a grammar named from the root is read from a subdirectory: exit %d", r.Exit)
	}
	w = basetest.Inherit(w, "GIT_DIR", other.Root+"/.git")
	if r := base.Call(w, ArtpathVerb); r.Exit != 2 || !strings.Contains(string(r.Printed)+string(r.PrintedErr), "GIT_DIR names "+other.Root) {
		t.Errorf("under another repository's GIT_DIR: exit %d %s%s", r.Exit, r.Printed, r.PrintedErr)
	}
}

// The sprints a path names, in a directory or in the name, behind a dash or a dot, less the declared ids.
func TestArtpathSprints(t *testing.T) {
	for p, want := range map[string]int{
		"a/x.S311/s312-x.md": 2, "a/x.S312/s312-x.md": 1, "a/s7/x.md": 1, "a/s7/s007-x.md": 1, "a/sprint-7/x-s8.md": 2,
		"a/s7-s8-s9.md": 3, "a/xs7/x.md": 0, "a/s93-2/s93-2-s8.md": 1, "": 0,
		"a/s1234567890123456/x-s1234567890123457.md": 1, "a/s123456789012345/x-s123456789012346.md": 2,
	} {
		if got := ArtpathSprints([]string{"s93-2"}, p); got != want {
			t.Errorf("%q names %d sprints, want %d", p, got, want)
		}
	}
}
