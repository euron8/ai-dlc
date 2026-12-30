package shard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// partDiffConfig adds a git setting to the repository's own configuration and gives the way back to what was there.
func (r *partDiffRepo) partDiffConfig(setting string) (back func()) {
	r.t.Helper()
	name, value, _ := strings.Cut(setting, "=")
	section, key, _ := strings.Cut(name, ".")
	was := partDocText(r.t, r.w.Root+"/.git/config")
	r.put(".git/config", was+"["+section+"]\n\t"+key+" = "+value+"\n")
	return func() { r.put(".git/config", was) }
}

// partDiffSettings runs ask once under each git setting alone.
func (r *partDiffRepo) partDiffSettings(settings []string, ask func(setting string)) {
	r.t.Helper()
	for _, s := range settings {
		back := r.partDiffConfig(s)
		ask(s)
		back()
	}
}

// Must-not 23: no display setting of the repository hides a change. The shell answers GATE1-SKIP under the two
// colour settings: it does not know a coloured hunk header.
func TestPartGate1RerunGitSettings(t *testing.T) {
	r := partDiffSeed(t)
	settings := []string{"color.ui=always", "color.diff=always", "diff.noprefix=true", "diff.mnemonicPrefix=true",
		"diff.external=/usr/bin/true", "core.quotePath=true", "diff.renames=copies", "diff.relative=true"}
	r.partDiffSettings(settings, func(s string) {
		if a := PartGate1Rerun(r.w, r.w.Root, r.refs["big"], r.refs["value"], ""); a.Word != PartRouteRerun || !strings.Contains(a.Line, "changes 2 non-blank, non-comment, non-docstring line(s) in code or test paths, first api/x.py") {
			t.Errorf("%s, a code line: %q", s, a.Line)
		}
		// The nearest miss: a comment alone.
		if a := PartGate1Rerun(r.w, r.w.Root, r.refs["odd"], r.refs["oddcolonnote"], ""); a.Word != PartRouteSkip {
			t.Errorf("%s, a comment: %q", s, a.Line)
		}
	})
}

// Must-not 23: a worktree given as a directory below its top is asked about the whole range. The shell takes each
// changed path from that directory, finds no such file and answers GATE1-SKIP.
func TestPartGate1RerunSubdirectory(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	r.put("api/core/skills/ai-dlc/artifact-path-grammar.md", partDiffGrammar)
	r.put("api/core/skills/ai-dlc/layer-contract.yaml", "x: y\n")
	below := filepath.Join(r.w.Root, "api")
	r.partDiffSettings([]string{"diff.relative=false", "diff.relative=true"}, func(s string) {
		for to, first := range map[string]string{"value": "first api/x.py", "jscode": "first web/app/a.js"} {
			if a := PartGate1Rerun(r.w, below, r.refs["big"], r.refs[to], ""); a.Word != PartRouteRerun || !strings.Contains(a.Line, first) {
				t.Errorf("%s, %s: %q", s, to, a.Line)
			}
		}
		if a := PartGate1Rerun(r.w, below, r.refs["big"], r.refs["comments"], ""); a.Word != PartRouteSkip {
			t.Errorf("%s, comments: %q", s, a.Line)
		}
		if a := PartGate1Rerun(r.w, below, r.refs["sub1"], r.refs["sub2"], ""); a.Word != PartRouteRerun || !strings.Contains(a.Line, "changes the submodule lib/sub") {
			t.Errorf("%s, a submodule: %q", s, a.Line)
		}
		// The other questions see the changes outside the directory too.
		if a := PartRoute(r.w, below, "run/evidence.md", r.refs["jscode"], ""); a.Word != PartRouteFull || !strings.Contains(a.Line, "first web/app/a.js") {
			t.Errorf("%s: route %q", s, a.Line)
		}
		if a := PartRouteG3(r.w, below, r.refs["big"], r.refs["big"], r.refs["jscode"], "plan/story.md", ""); a.Word != PartRouteFull || !strings.Contains(a.Line, "first web/app/a.js") {
			t.Errorf("%s: gate 2 %q", s, a.Line)
		}
		want := r.partDiffRun(r.w, "c0", "big")
		w := r.w
		w.Root = below
		if got := (&partDiffRepo{t: t, w: w, refs: r.refs}).partDiffRun(w, "c0", "big"); got.Exit != 0 || string(got.Printed) != string(want.Printed) {
			t.Errorf("%s: map exit %d\n%s\nwant\n%s", s, got.Exit, got.Printed, want.Printed)
		}
	})
}

// Must-not 23: a file name in decomposed form, as another system commits it, is that file. Git on this system
// otherwise composes the name it is asked about and finds nothing, and the shell answers GATE1-SKIP.
func TestPartGate1RerunDecomposedName(t *testing.T) {
	r := partDiffSeedToChange(t, basetest.OnlyThisTest)
	r.partDiffConfig("core.precomposeUnicode=true")
	name := "cafe\u0301.py"
	var more partDiffStream
	more.commit("nfd", "c0", map[string]string{name: "# one\nx = 1\n"})
	more.commit("nfdcode", "nfd", map[string]string{name: "# one\nx = 2\n"})
	more.commit("nfdnote", "nfd", map[string]string{name: "# two\nx = 1\n"})
	r.git(strings.ReplaceAll(more.String(), "from refs/heads/c0\n", "from "+r.refs["c0"]+"\n"), "fast-import", "--quiet")
	r.refs = branches(t, r.w)
	if a := PartGate1Rerun(r.w, r.w.Root, r.refs["nfd"], r.refs["nfdcode"], ""); a.Word != PartRouteRerun || !strings.Contains(a.Line, "changes 2 non-blank") {
		t.Errorf("a code line: %q", a.Line)
	}
	if a := PartGate1Rerun(r.w, r.w.Root, r.refs["nfd"], r.refs["nfdnote"], ""); a.Word != PartRouteSkip {
		t.Errorf("a comment: %q", a.Line)
	}
}

// partDiffAsked answers the findings question with the rows of the code review and keeps the paths it was asked of.
func (r *partDiffRepo) partDiffAsked() *[]string {
	var asked []string
	data, err := os.ReadFile(filepath.Join("testdata", "part_diff", "classes", "code.txt"))
	if err != nil {
		r.t.Fatal(err)
	}
	basetest.Stub(r.t, partRouteFindingsVerb, func(w base.World, args []string) base.Result {
		asked = append(asked, args[len(args)-1])
		return base.Result{Values: map[string]string{"classes": strings.TrimSuffix(string(data), "\n")}}
	})
	return &asked
}

// partDiffLinked is a seeded repository where run/lnk leads to run/deep/er/sub, so run/lnk/../x is
// run/deep/er/x, and run/x only as text.
func partDiffLinked(t *testing.T) *partDiffRepo {
	t.Helper()
	r := partDiffSeed(t)
	partDiffStub(t)
	r.put("run/deep/er/sub/keep", "")
	if err := os.Symlink("deep/er/sub", filepath.Join(r.w.Root, "run", "lnk")); err != nil {
		t.Fatal(err)
	}
	return r
}

// Must-nots 20 and 21: the manifest goes to the directory the caller's words lead to.
func TestPartDiffShardDirThroughLink(t *testing.T) {
	r := partDiffLinked(t)
	got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/lnk/../sd")
	if got.Exit != 0 || !r.exists("run/deep/er/sd/.manifest") || r.exists("run/sd") {
		t.Errorf("exit %d, %s; linked %v, textual %v", got.Exit, got.PrintedErr, r.exists("run/deep/er/sd/.manifest"), r.exists("run/sd"))
	}
	// Another partition finds the first one there and says so in the caller's words.
	got = r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/lnk/../sd", "--max-parts", "2")
	if got.Exit != 1 || !strings.Contains(string(got.PrintedErr), "REFUSED — run/lnk/../sd/.manifest already exists") {
		t.Errorf("another partition: exit %d, %s", got.Exit, got.PrintedErr)
	}
	// Directories still to be made, before and after the link, and an absolute path.
	for dir, want := range map[string]string{
		"run/new/../lnk/../sd2":             "run/deep/er/sd2",
		"run/lnk/../a/b/sd":                 "run/deep/er/a/b/sd",
		r.w.Root + "/run/lnk/../../deeper/": "run/deep/deeper",
	} {
		if got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", dir); got.Exit != 0 || !r.exists(want+"/.manifest") {
			t.Errorf("%s: exit %d, %s, no manifest in %s", dir, got.Exit, got.PrintedErr, want)
		}
	}
	if r.exists("run/sd2") || r.exists("run/a") || r.exists("deeper") {
		t.Error("a directory the caller did not name was made")
	}
}

// Must-nots 18 and 19: the captures list, the prior review and the worktree are the ones the words lead to.
func TestPartDiffInputsThroughLink(t *testing.T) {
	r := partDiffLinked(t)
	r.put("run/cap", "")
	r.put("run/deep/er/cap", partDiffLists["cap2"])
	const list = "run/lnk/../cap"
	if got := r.partDiffRun(r.w, "c0", "big", "--min-files", "23", "--exclude-captures", list); !strings.Contains(got.Values["serial"], "2 cited capture(s) not counted") {
		t.Errorf("map: exit %d, %q", got.Exit, got.Values["serial"])
	}
	r.put("run/deep/er/cap", partDiffLists["capgold"])
	if a := PartRoute(r.w, r.w.Root, "run/evidence.md", r.refs["golden"], list); a.Word != PartRouteRoute {
		t.Errorf("route: %q", a.Line)
	}
	if a := PartGate1Rerun(r.w, r.w.Root, r.refs["big"], r.refs["golden"], list); a.Word != PartRouteSkip {
		t.Errorf("gate 1: %q", a.Line)
	}
	if a := PartRouteG3(r.w, r.w.Root, r.refs["big"], r.refs["big"], r.refs["golden"], "plan/story.md", list); a.Word != PartRouteRoute {
		t.Errorf("gate 2: %q", a.Line)
	}

	// A list no program can open by those words is not readable, though the text names a file that is there.
	for _, p := range []string{"run/absent/../cap2", "run/cap/../cap2", "run/cap2/"} {
		if got := r.partDiffRun(r.w, "c0", "big", "--exclude-captures", p); got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "file "+p+" is not a readable file") {
			t.Errorf("%s: exit %d, %s", p, got.Exit, got.PrintedErr)
		}
	}

	// The prior: the textual twin has no rows to route by, so reading either half of it answers otherwise.
	r.put("run/prior.md", r.fill(partDiffPriors["nosha"]))
	r.put("run/deep/er/prior.md", r.fill(partDiffPriors["code"]))
	asked := r.partDiffAsked()
	const prior = "run/lnk/../prior.md"
	if n := PartNarrow(r.w, r.w.Root, prior, r.refs["rework"], ""); n.Word != PartRouteNarrow {
		t.Errorf("narrow: %q", n.Line)
	}
	got := r.partDiffRun(r.w, "big", "rework", "--min-files", "1", "--narrow-from", prior, "--shard-dir", "run/nsd")
	data, _ := os.ReadFile(filepath.Join(r.w.Root, "run/nsd/.manifest"))
	if got.Exit != 0 || !strings.Contains(string(data), "\nnarrow-from\trun/deep/er/prior.md\n") {
		t.Errorf("narrow-from: exit %d, %s\n%s", got.Exit, got.PrintedErr, data)
	}
	if want := r.w.Root + "/run/deep/er/prior.md"; len(*asked) != 2 || (*asked)[0] != want || (*asked)[1] != want {
		t.Errorf("the findings were asked of %q", *asked)
	}

	// The worktree: only the linked one is a directory, then only the textual one.
	if err := os.Symlink(r.w.Root, filepath.Join(r.w.Root, "run/deep/er/wt")); err != nil {
		t.Fatal(err)
	}
	if a := PartGate1Rerun(r.w, "run/lnk/../wt", r.refs["big"], r.refs["value"], ""); a.Word != PartRouteRerun {
		t.Errorf("the linked worktree: %q", a.Line)
	}
	if err := os.Rename(filepath.Join(r.w.Root, "run/deep/er/wt"), filepath.Join(r.w.Root, "run/wt")); err != nil {
		t.Fatal(err)
	}
	if a := PartGate1Rerun(r.w, "run/lnk/../wt", r.refs["big"], r.refs["value"], ""); a.Word != PartRouteRefused || !strings.Contains(a.Line, "no worktree directory at run/lnk/../wt") {
		t.Errorf("the textual worktree: %q", a.Line)
	}
}

// Must-nots 18 to 21: a ".." is taken only where the system takes it. Not out of a directory that may not be
// searched, and not through a link that leads nowhere, which is a name already taken and not a directory
// still to be made.
func TestPartDiffDotDotWhereTheSystemRefuses(t *testing.T) {
	r := partDiffLinked(t)
	r.put("run/cap", partDiffLists["cap2"])
	r.put("run/prior.md", r.fill(partDiffPriors["code"]))
	r.partDiffAsked()
	if n := PartNarrow(r.w, r.w.Root, "run/prior.md", r.refs["rework"], ""); n.Word != PartRouteNarrow {
		t.Fatalf("the prior by its plain path does not narrow: %q", n.Line)
	}

	if err := os.Symlink("nowhere", filepath.Join(r.w.Root, "run", "dg")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"run/dg/../sdd", "run/dg/m/../../sdd"} {
		got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", dir)
		if got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "cannot create "+dir) || r.exists("run/sdd") {
			t.Errorf("through a link that leads nowhere, %s: exit %d, %s; made %v", dir, got.Exit, got.PrintedErr, r.exists("run/sdd"))
		}
	}

	np := filepath.Join(r.w.Root, "run", "np")
	if err := os.Mkdir(np, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(np, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(np, 0o755) })
	if _, err := os.Lstat(np + "/x"); !os.IsPermission(err) {
		t.Log("this user may search any directory: the no-search rows are not run")
		return
	}
	if a := PartGate1Rerun(r.w, "run/np/..", r.refs["big"], r.refs["value"], ""); a.Word != PartRouteRefused || !strings.Contains(a.Line, "no worktree directory at run/np/..") {
		t.Errorf("the worktree out of a directory with no search: %q", a.Line)
	}
	got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/np/../sdn")
	if got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "cannot create run/np/../sdn") || r.exists("run/sdn") {
		t.Errorf("the shard directory: exit %d, %s; made %v", got.Exit, got.PrintedErr, r.exists("run/sdn"))
	}
	const list = "run/np/../cap"
	if got := r.partDiffRun(r.w, "c0", "big", "--exclude-captures", list); got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "file "+list+" is not a readable file") {
		t.Errorf("the captures list: exit %d, %s", got.Exit, got.PrintedErr)
	}
	if n := PartNarrow(r.w, r.w.Root, "run/np/../prior.md", r.refs["rework"], ""); n.Word == PartRouteNarrow {
		t.Errorf("the prior review out of a directory with no search was read: %q", n.Line)
	}
}
