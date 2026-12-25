package shard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// partDiffRun runs the verb from the worktree's root on a range of the seeded repository.
func (r *partDiffRepo) partDiffRun(w base.World, from, to string, more ...string) base.Result {
	r.t.Helper()
	return base.Call(w, PartDiffMapVerb, append([]string{r.w.Root, r.refs[from], r.refs[to]}, more...)...)
}

func (r *partDiffRepo) exists(rel string) bool {
	_, err := os.Lstat(filepath.Join(r.w.Root, rel))
	return err == nil
}

func TestPartDiffShardDirectory(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	first := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/sd/new/one")
	path := filepath.Join(r.w.Root, "run/sd/new/one/.manifest")
	have, err := os.ReadFile(path)
	if first.Exit != 0 || err != nil {
		t.Fatalf("exit %d, %v: %s", first.Exit, err, first.PrintedErr)
	}
	text, err := record.PartDiffManifestRead(r.w, "run/sd/new/one")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(text.PartLines(), "\n") + "\n"; got != string(first.Printed) {
		t.Errorf("the manifest's parts\n%s\nare not the printed map\n%s", got, first.Printed)
	}
	m, err := text.Manifest()
	if err != nil || m.Worktree != r.w.Root || m.Base != r.refs["c0"] || m.Sha != r.refs["big"] || m.MinFiles != 8 || m.MaxParts != 4 || len(m.Parts) != 4 {
		t.Errorf("%+v, %v", m, err)
	}

	// Must-not 21: the same partition leaves the file alone, another one refuses, and the file stays.
	was, _ := os.Stat(path)
	if again := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/sd/new/one", "--exclude-captures", "run/cap2"); again.Exit != 0 || string(again.Printed) != string(first.Printed) {
		t.Errorf("the same partition: exit %d, %s", again.Exit, again.PrintedErr)
	}
	if now, err := os.Stat(path); err != nil || !os.SameFile(was, now) || !now.ModTime().Equal(was.ModTime()) {
		t.Error("the same partition wrote the manifest again")
	}
	other := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/sd/new/one", "--min-files", "2")
	if other.Exit != 1 || len(other.Printed) != 0 || !strings.Contains(string(other.PrintedErr), "never overwritten") {
		t.Errorf("another partition: exit %d, %q, %q", other.Exit, other.Printed, other.PrintedErr)
	}
	if now, _ := os.ReadFile(path); string(now) != string(have) {
		t.Error("another partition changed the manifest")
	}

	// A SERIAL answer and a refusal make nothing at all, not even the directory.
	for name, args := range map[string][]string{
		"serial":  {"--min-files", "99"},
		"off":     {"--min-files", "0"},
		"refused": {"--min-files", "x"},
		"narrow":  {"--min-files", "1", "--narrow-from", "run/code.md"},
	} {
		r.partDiffRun(r.w, "c0", "big", append(args, "--shard-dir", "run/none/"+name)...)
		r.partDiffRun(r.w, "c0", "quoted", append(args, "--shard-dir", "run/none/"+name)...)
	}
	if r.exists("run/none") {
		t.Error("a SERIAL or refused run made a shard directory")
	}

	// A manifest that is there and cannot be read is not absent.
	if err := os.MkdirAll(filepath.Join(r.w.Root, "run/sd/dir/.manifest"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/sd/dir"); got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "REFUSED") {
		t.Errorf("an unreadable manifest: exit %d, %s", got.Exit, got.PrintedErr)
	}
	// A shard directory whose parent is a file.
	if got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "base.txt/sd"); got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "cannot create") {
		t.Errorf("no directory can be made: exit %d, %s", got.Exit, got.PrintedErr)
	}
}

// Must-not 18: a scan-root list that cannot be read is never an empty one.
func TestPartDiffScanRoots(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	grammar := filepath.Join(r.w.Root, "core/skills/ai-dlc/artifact-path-grammar.md")
	for name, text := range map[string]string{"no block": "# g\n\nareas:\n  out\n", "an empty block": "```scan-roots\n```\n\nareas:\n  out\n", "gone": ""} {
		if err := os.Remove(grammar); err != nil && name != "gone" {
			t.Fatal(err)
		}
		if name != "gone" {
			r.put("core/skills/ai-dlc/artifact-path-grammar.md", text)
		} else {
			os.Remove(grammar)
			defer r.put("core/skills/ai-dlc/artifact-path-grammar.md", partDiffGrammar)
		}
		if got := r.partDiffRun(r.w, "c0", "big", "--shard-dir", "run/sd/roots"); got.Exit != 2 || len(got.Printed) != 0 {
			t.Errorf("%s: exit %d, %q", name, got.Exit, got.Printed)
		}
		if a := PartRoute(r.w, r.w.Root, "run/evidence.md", r.refs["records"], ""); a.Word != PartRouteFull {
			t.Errorf("%s: route %s", name, a.Line)
		}
		if a := PartGate1Rerun(r.w, r.w.Root, r.refs["big"], r.refs["comments"], ""); a.Word != PartRouteRefused {
			t.Errorf("%s: gate 1 %s", name, a.Line)
		}
		if a := PartRouteG3(r.w, r.w.Root, r.refs["big"], r.refs["big"], r.refs["record"], "plan/story.md", ""); a.Word != PartRouteRefused {
			t.Errorf("%s: gate 2 %s", name, a.Line)
		}
		r.put("core/skills/ai-dlc/artifact-path-grammar.md", partDiffGrammar)
	}
	if r.exists("run/sd/roots") {
		t.Error("a refused run made a shard directory")
	}
	if got := r.partDiffRun(r.w, "c0", "big"); got.Exit != 0 {
		t.Errorf("with the list back: exit %d, %s", got.Exit, got.PrintedErr)
	}
}

func TestPartDiffNoRepository(t *testing.T) {
	w, c := basetest.World(t)
	outside := t.TempDir()
	sha := strings.Repeat("a", 40)
	got := base.Call(w, PartDiffMapVerb, outside, sha, sha)
	if got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "is not inside a git repository") {
		t.Errorf("exit %d, %s", got.Exit, got.PrintedErr)
	}
	// git itself cannot be started.
	run := w.Run
	w.Run = func(x base.Cmd) base.Out { x.Argv[0] = "/absent/git"; return run(x) }
	if got = base.Call(w, PartDiffMapVerb, w.Root, sha, sha); got.Exit != 2 {
		t.Errorf("no git: exit %d", got.Exit)
	}
	if c.Stdout() != "" {
		t.Errorf("printed %q", c.Stdout())
	}
}

// An inherited GIT_DIR is obeyed, as it is by the git the callers run beside this one.
func TestPartDiffInheritedGitDir(t *testing.T) {
	r := partDiffSeed(t)
	with := func(dir string) base.World {
		w := r.w
		w.Run = func(x base.Cmd) base.Out {
			x.Env = append(x.Env, "GIT_DIR="+dir)
			return r.w.Run(x)
		}
		return w
	}
	want := r.partDiffRun(r.w, "c0", "big")
	if got := r.partDiffRun(with(r.w.Root+"/.git"), "c0", "big"); got.Exit != 0 || string(got.Printed) != string(want.Printed) {
		t.Errorf("its own repository: exit %d, %s", got.Exit, got.PrintedErr)
	}
	if got := r.partDiffRun(with(r.w.Root+"/other.git"), "c0", "big"); got.Exit != 2 || !strings.Contains(string(got.PrintedErr), "names no commit") {
		t.Errorf("another repository: exit %d, %s", got.Exit, got.PrintedErr)
	}
}

// An empty threshold in the environment is an unset one.
func TestPartDiffEmptyEnvironment(t *testing.T) {
	r := partDiffSeed(t)
	r.c.SetEnv(partDiffMinFilesEnv, "")
	if got := r.partDiffRun(r.w, "c0", "even"); got.Exit != 0 || !strings.Contains(got.Values["serial"], "below the threshold of 8 (the built-in default;") {
		t.Errorf("exit %d, %q", got.Exit, got.Values["serial"])
	}
}

// Must-not 23: every way the findings question can end but a list of record-only classes is FULL.
func TestPartRouteFindingsAnswers(t *testing.T) {
	r := partDiffSeed(t)
	answer := base.Result{}
	say, warn := "", ""
	asked := ""
	basetest.Stub(t, partRouteFindingsVerb, func(w base.World, args []string) base.Result {
		asked = strings.Join(args, " ")
		w.Stdout.Write([]byte(say))
		w.Stderr.Write([]byte(warn))
		return answer
	})
	rows := func(s string) base.Result { return base.Result{Values: map[string]string{"classes": s}} }
	for _, c := range []struct {
		name          string
		answer        base.Result
		out, err      string
		route, narrow string // what the FULL line holds; "" for a routed answer
	}{
		{"record-only rows", rows("EVIDENCE\tC1. x\t-"), "", "", "", "no code path of the delta"},
		{"no rows", rows(""), "", "", "no Critical or Important finding", "no Critical or Important finding"},
		{"no values", base.Result{}, "", "", "no Critical or Important finding", "no Critical or Important finding"},
		{"exit 1", base.Result{Exit: 1, Values: map[string]string{"classes": "EVIDENCE\tC1\t-"}}, "why, on standard output\nmore\n", "", "exited non-zero: why, on standard output", "exited non-zero: why, on standard output"},
		{"exit 2", base.Result{Exit: 2}, "a row\n", "why, on standard error\nmore\n", "exited non-zero: why, on standard error", "exited non-zero: why, on standard error"},
		{"a class given twice", rows("EVIDENCE\tC1\t-\n?\tC2\t-"), "", "", "class of the prior finding 'C2' could not be decided", "class of the prior finding 'C2' could not be decided"},
		{"files given twice", rows("CODE\tC1\t?"), "", "", "files of the prior finding 'C1' could not be decided", "files of the prior finding 'C1' could not be decided"},
		{"files of a record finding given twice", rows("EVIDENCE\tC1\t?"), "", "", "files of the prior finding 'C1' could not be decided", "files of the prior finding 'C1' could not be decided"},
	} {
		answer, say, warn = c.answer, c.out, c.err
		if a := PartRoute(r.w, r.w.Root, "run/evidence.md", r.refs["records"], ""); (a.Word == PartRouteRoute) != (c.route == "") || a.Word != PartRouteRoute && a.Word != PartRouteFull || !strings.Contains(a.Line, c.route) {
			t.Errorf("%s: route %q", c.name, a.Line)
		}
		if asked != "--classes "+r.w.Root+"/run/evidence.md" {
			t.Errorf("%s: asked %q", c.name, asked)
		}
		if a := PartNarrow(r.w, r.w.Root, "run/evidence.md", r.refs["records"], ""); a.Word != PartRouteFull || !strings.Contains(a.Line, c.narrow) {
			t.Errorf("%s: narrow %q", c.name, a.Line)
		}
		got := r.partDiffRun(r.w, "big", "rework", "--min-files", "1", "--narrow-from", "run/evidence.md", "--shard-dir", "run/sd/f")
		if got.Exit != 1 || len(got.Printed) != 0 || r.exists("run/sd/f") {
			t.Errorf("%s: a narrowed map: exit %d, %q", c.name, got.Exit, got.Printed)
		}
	}
}

// Must-not 23: a submodule's change is never read, so gate 1 runs again, whatever the project's settings hide.
func TestPartGate1RerunSubmodule(t *testing.T) {
	r := partDiffSeed(t)
	ask := func(from, to string) PartRouteAnswer {
		return PartGate1Rerun(r.w, r.w.Root, r.refs[from], r.refs[to], "")
	}
	for _, ignore := range []string{"none", "all"} {
		r.put(".gitmodules", "[submodule \"sub\"]\n\tpath = lib/sub\n\turl = ./sub\n\tignore = "+ignore+"\n")
		for _, p := range [][2]string{{"c0", "sub1"}, {"sub1", "sub2"}, {"sub1", "subgone"}} {
			if a := ask(p[0], p[1]); a.Word != PartRouteRerun || !strings.Contains(a.Line, " changes the submodule lib/sub, whose content is not in this repository") {
				t.Errorf("ignore %s, %v: %q", ignore, p, a.Line)
			}
		}
		// The nearest miss: a submodule that stays where it is beside a comment that changes.
		if a := ask("sub1", "subkept"); a.Word != PartRouteSkip {
			t.Errorf("ignore %s, a comment: %q", ignore, a.Line)
		}
	}
}

// Must-not 23: a path is that file and never a pattern, so a change in a file with an odd name is read, and a
// change in another file its name would match is not.
func TestPartGate1RerunOddNames(t *testing.T) {
	r := partDiffSeed(t)
	literal := r.w
	literal.Run = func(x base.Cmd) base.Out {
		if len(x.Unset) == 0 { // what a caller exports reaches every git that does not drop it
			x.Env = append(x.Env, "GIT_LITERAL_PATHSPECS=1")
		}
		return r.w.Run(x)
	}
	for to, want := range map[string]string{
		"oddcolon":     "changes 2 non-blank, non-comment, non-docstring line(s) in code or test paths, first :b.py",
		"oddcolonnote": "",
		"oddclass":     "line(s) in code or test paths, first a[1].py",
		"oddstar":      "changes 2 non-blank, non-comment, non-docstring line(s) in code or test paths, first *.py",
		"oddstarnote":  "", // out/z.py, a pipeline artifact, changes on a code line and matches `*.py`
	} {
		for _, w := range []base.World{r.w, literal} {
			a := PartGate1Rerun(w, w.Root, r.refs["odd"], r.refs[to], "")
			if word := map[bool]PartRouteWord{true: PartRouteSkip, false: PartRouteRerun}[want == ""]; a.Word != word || !strings.Contains(a.Line, want) {
				t.Errorf("%s: %q, want %s %q", to, a.Line, word, want)
			}
		}
	}
}

func TestPartRouteFindingsNotBuilt(t *testing.T) {
	r := partDiffSeed(t)
	for _, n := range base.Names() {
		if n == partRouteFindingsVerb {
			t.Skip("the verb is linked into this test")
		}
	}
	if a := PartRoute(r.w, r.w.Root, "run/evidence.md", r.refs["records"], ""); a.Word != PartRouteFull || !strings.Contains(a.Line, "not built") {
		t.Errorf("%q", a.Line)
	}
}

func TestPartNarrowLists(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	n := PartNarrow(r.w, r.w.Root, "run/code.md", r.refs["rework"], "")
	if n.Word != PartRouteNarrow || n.Base != r.refs["big"] ||
		strings.Join(n.Named, " ") != "api/new.py tests/golden/g.txt web/app/a.js" || strings.Join(n.Residue, " ") != "api/x.py conf/k.yaml web/lib/b.ts" {
		t.Errorf("%+v", n)
	}
}

// The questions answer REFUSED or FULL, never a pass, when an argument is missing.
func TestPartRouteMissingArguments(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	big, root := r.refs["big"], r.w.Root
	for i, a := range []PartRouteAnswer{
		PartGate1Rerun(r.w, "", big, big, ""), PartGate1Rerun(r.w, root, "", big, ""), PartGate1Rerun(r.w, root, big, "", ""),
		PartRouteG3(r.w, root, big, big, big, "", ""), PartRouteG3(r.w, root, "", big, big, "s", ""),
	} {
		if a.Word != PartRouteRefused || !strings.Contains(a.Line, "usage: ") {
			t.Errorf("%d: %+v", i, a)
		}
	}
	for i, a := range []PartRouteAnswer{
		PartRoute(r.w, "", "run/evidence.md", big, ""), PartRoute(r.w, root, "", big, ""), PartRoute(r.w, root, "run/evidence.md", "", ""),
	} {
		if a.Word != PartRouteFull {
			t.Errorf("%d: %+v", i, a)
		}
	}
}
