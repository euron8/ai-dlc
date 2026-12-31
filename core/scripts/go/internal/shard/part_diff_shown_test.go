package shard

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A worktree whose name ends a line is quoted in the refusals of its scan roots.
func TestPartDiffMapShownWorktree(t *testing.T) {
	r := partDiffSeed(t)
	to := r.w.Root + "\u2028x"
	if err := os.Rename(r.w.Root, to); err != nil {
		t.Fatal(err)
	}
	w := r.w
	w.Root, w.Cwd, w.FS = to, to, base.OSFS(to)
	w.Run = func(x base.Cmd) base.Out { // the World starts its programs in the directory that was renamed
		if x.Dir == "" {
			x.Dir = to
		}
		return r.w.Run(x)
	}
	ask := func() string {
		return PartDiffMap(w, PartDiffOptions{Worktree: to, Base: r.refs["c0"], Sha: r.refs["big"]}).Refused
	}
	grammar := filepath.Join(to, "core/skills/ai-dlc/artifact-path-grammar.md")
	if err := os.WriteFile(grammar, []byte("```scan-roots\n```\n\nareas:\n  out\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prefix := "the scan roots of " + strconv.Quote(to) + " could not be read: "
	if got, want := ask(), prefix+"core/skills/ai-dlc/artifact-path-grammar.md declares no scan roots; an empty set would make every tree conforming"; got != want {
		t.Errorf("no scan root:\n got %q\nwant %q", got, want)
	}
	if err := os.Chmod(grammar, 0); err != nil {
		t.Fatal(err)
	}
	if got := ask(); !strings.HasPrefix(got, prefix) || strings.Contains(got, "\u2028") {
		t.Errorf("unread scan roots: %q", got)
	}
}

// Every refusal of a partition and of a routing question that names a file quotes it, asked from a worktree whose
// own name ends a line.
func TestPartShownRefusals(t *testing.T) {
	r := partDiffSeed(t)
	to := r.w.Root + "\u2028x"
	if err := os.Rename(r.w.Root, to); err != nil {
		t.Fatal(err)
	}
	w := r.w
	w.Root, w.Cwd, w.FS = to, to, base.OSFS(to)
	w.Run = func(x base.Cmd) base.Out { // the World starts its programs in the directory that was renamed
		if x.Dir == "" {
			x.Dir = to
		}
		return r.w.Run(x)
	}
	basetest.Stub(t, partRouteFindingsVerb, func(_ base.World, args []string) base.Result {
		switch name := strings.TrimSuffix(filepath.Base(args[1]), ".md"); name {
		case "fail":
			return base.Result{Exit: 2}
		case "none":
			return base.Result{Values: map[string]string{"classes": ""}}
		default:
			data, err := os.ReadFile(filepath.Join("testdata", "part_diff", "classes", name+".txt"))
			if err != nil {
				t.Error(err)
			}
			return base.Result{Values: map[string]string{"classes": strings.TrimSuffix(string(data), "\n")}}
		}
	})
	put := func(at, text string) {
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const odd, none = "p\u2028", "1234567890123456789012345678901234567890"
	evidence := strings.ReplaceAll(partDiffPriors["evidence"], "@big@", r.refs["big"])
	for _, n := range []string{"evidence", "fail", "none"} {
		put(to+"/"+odd+"/"+n+".md", evidence)
	}
	put(to+"/"+odd+"/blanksha.md", strings.ReplaceAll(partDiffPriors["blanksha"], "@big@", r.refs["big"]))
	put(to+"/"+odd+"/gone/evidence.md", strings.ReplaceAll(partDiffPriors["evidence"], "@big@", none))
	outside, plain := filepath.Dir(to)+"/n\u2028.md", filepath.Dir(to)+"/d\u2028"
	put(outside, evidence)
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	c0, big, rework := r.refs["c0"], r.refs["big"], r.refs["rework"]
	failing := func(part string) base.World {
		f, _ := failAt(w, func(q string) bool { return strings.Contains(q, part) }, 1, false)
		return f
	}
	diff := func(at base.World, o PartDiffOptions) string {
		if o.Worktree == "" {
			o.Worktree = to
		}
		if o.Base == "" {
			o.Base = c0
		}
		if o.Sha == "" {
			o.Sha = big
		}
		return PartDiffMap(at, o).Refused
	}
	route := func(at base.World, prior, sha, captures string) string {
		return PartRoute(at, to, to+"/"+odd+"/"+prior, sha, captures).Line
	}
	gate1 := func(at base.World, from, sha, captures string) string {
		return PartGate1Rerun(at, to, from, sha, captures).Line
	}
	g3 := func(at base.World, passed, judged, sha string) string {
		return PartRouteG3(at, to, passed, judged, sha, "plan/story.md", "").Line
	}
	wt, missing := strconv.Quote(to), odd+"/absent"
	for _, c := range []struct{ label, got, want string }{
		{"captures of a map", diff(w, PartDiffOptions{Captures: missing, CapturesSet: true}), strconv.Quote(missing)},
		{"no such frozen sha", diff(w, PartDiffOptions{Sha: none}), "names no commit in " + wt},
		{"no such base", diff(w, PartDiffOptions{Base: none}), "names no commit in " + wt},
		{"a shard directory", diff(w, PartDiffOptions{ShardDir: "base.txt/" + odd}), "cannot create " + strconv.Quote("base.txt/"+odd)},
		{"no prior to narrow from", diff(w, PartDiffOptions{NarrowFrom: missing}), strconv.Quote(missing)},
		{"a prior in no known tree", diff(failing("--show-toplevel"), PartDiffOptions{NarrowFrom: odd + "/evidence.md"}), "that holds --narrow-from " + strconv.Quote(to+"/"+odd+"/evidence.md")},
		{"a prior outside git", diff(w, PartDiffOptions{NarrowFrom: outside}), "file " + strconv.Quote(outside) + " is not inside"},
		{"a prior that does not narrow", diff(w, PartDiffOptions{NarrowFrom: odd + "/evidence.md"}), "--narrow-from " + strconv.Quote(odd+"/evidence.md") + " does not narrow"},
		{"a prior whose reviewed-sha holds a line feed", diff(w, PartDiffOptions{NarrowFrom: odd + "/blanksha.md"}),
			"does not narrow (--narrow answered 'FULL: the prior reviewed-sha '" + strconv.Quote("\n"+big) + "' is not a hex object name'); run the full re-review partition"},
		{"no worktree", diff(w, PartDiffOptions{Worktree: missing}), "no worktree directory at " + strconv.Quote(missing)},
		{"a worktree that is a file", diff(w, PartDiffOptions{Worktree: to + "/base.txt"}), "no worktree directory at " + strconv.Quote(to+"/base.txt")},
		{"a worktree outside git", diff(w, PartDiffOptions{Worktree: plain}), strconv.Quote(plain) + " is not inside a git repository"},
		{"captures of a route", route(w, "evidence.md", rework, missing), strconv.Quote(missing)},
		{"no prior", route(w, "absent.md", rework, ""), "prior review " + strconv.Quote(to+"/"+odd+"/absent.md")},
		{"a route of no frozen sha", route(w, "evidence.md", none, ""), "names no commit in " + wt},
		{"findings not read", route(w, "fail.md", rework, ""), " --classes " + strconv.Quote(to+"/"+odd+"/fail.md") + " exited"},
		{"no finding", route(w, "none.md", rework, ""), strconv.Quote(to+"/"+odd+"/none.md") + " carries no"},
		{"a reviewed sha of no commit", route(w, "gone/evidence.md", rework, ""), "names no commit in " + wt},
		{"a delta git does not list", route(failing("--name-status"), "evidence.md", rework, ""), "failed in " + wt},
		{"captures of gate 1", gate1(w, big, rework, missing), strconv.Quote(missing)},
		{"gate 1 of no frozen sha", gate1(w, big, none, ""), "names no commit in " + wt},
		{"gate 1 of no base", gate1(w, none, rework, ""), "names no commit in " + wt},
		{"gate 1, names not listed", gate1(failing("--name-status"), big, rework, ""), "failed in " + wt},
		{"gate 1, modes not listed", gate1(failing("diff --raw"), big, r.refs["comments"], ""), "failed in " + wt},
		{"gate 2 of no frozen sha", g3(w, big, big, none), "names no commit in " + wt},
		{"gate 2 of no passed sha", g3(w, none, big, rework), "names no commit in " + wt},
		{"gate 2 of no judged sha", g3(w, big, none, rework), "names no commit in " + wt},
		{"gate 2, names not listed", g3(failing("--name-status"), big, big, rework), "failed in " + wt},
		{"gate 2, the story not read where QA passed", g3(failAtBoth(w, big, "plan/story.md"), big, big, r.refs["record"]), " at " + big + " in " + wt},
		{"gate 2, the story not read where frozen", g3(failAtBoth(w, r.refs["record"], "plan/story.md"), big, big, r.refs["record"]), " at " + r.refs["record"] + " in " + wt},
	} {
		if !strings.Contains(c.got, c.want) || strings.Contains(c.got, "\u2028") {
			t.Errorf("%s:\n got %q\nwant %q", c.label, c.got, c.want)
		}
	}
	if err := os.Remove(to + "/core/skills/ai-dlc/artifact-path-grammar.md"); err != nil {
		t.Fatal(err)
	}
	if got, want := route(w, "evidence.md", rework, ""), "FULL: the scan roots of "+wt+" could not be read, or there is none"; got != want {
		t.Errorf("no scan roots:\n got %q\nwant %q", got, want)
	}
}

// The lists of a narrowed re-review quote each path that would end the line, and no other.
func TestPartRouteListLineShown(t *testing.T) {
	if got, want := partRouteListLine("NARROW:", []string{"c.py", "b\u2028.py", "a.py"}), "NARROW:\ta.py\t"+`"b\u2028.py"`+"\tc.py"; got != want {
		t.Errorf("%q", got)
	}
	got := partRouteDoubt([]string{":160000 160000 a b M\tlib/s\u2028b"})
	if want := `the submodule "lib/s\u2028b", whose content is not in this repository`; got != want {
		t.Errorf("%q", got)
	}
	held := "\"q\u2028\""
	if got, want := partRouteDoubt([]string{":100644 100644 a b M\t" + held}), strconv.Quote(held)+", a path git had to quote, which is never parsed"; got != want {
		t.Errorf("%q", got)
	}
}

// The lines of the routing questions quote each changed file and story file they name.
func TestPartGate1RerunShown(t *testing.T) {
	r := partDiffSeedToChange(t, basetest.OnlyThisTest)
	partDiffStub(t)
	test, code, story := "tests/test_a\u2028.py", "b\u2028.py", "plan/s\u2028.md"
	var more partDiffStream
	more.commit("added", "c0", map[string]string{test: "x = 1\n"})
	more.commit("before", "c0", map[string]string{code: "x = 1\n"})
	more.commit("after", "before", map[string]string{code: "x = 2\n"})
	more.commit("told", "c0", map[string]string{story: "one\n"})
	more.commit("retold", "told", map[string]string{story: "two\n"})
	r.git(strings.ReplaceAll(more.String(), "from refs/heads/c0\n", "from "+r.refs["c0"]+"\n"), "fast-import", "--quiet")
	r.refs = branches(t, r.w)
	at := r.refs
	gate1 := func(w base.World, from, to string) PartRouteAnswer {
		return PartGate1Rerun(w, r.w.Root, at[from], at[to], "")
	}
	g3 := func(w base.World, passed, to string) string {
		return PartRouteG3(w, r.w.Root, at[passed], at[passed], at[to], story, "").Line
	}
	for _, c := range []struct{ from, to, tail string }{
		{"c0", "added", " adds the test file " + strconv.Quote(test)},
		{"before", "after", " line(s) in code or test paths, first " + strconv.Quote(code)},
	} {
		if a := gate1(r.w, c.from, c.to); a.Word != PartRouteRerun || !strings.HasSuffix(a.Line, c.tail) {
			t.Errorf("%s: %q", c.to, a.Line)
		}
	}
	hunks, _ := failAt(r.w, func(q string) bool { return strings.Contains(q, "-U0") }, 1, false)
	second, _ := failAt(r.w, func(q string) bool { return strings.Contains(q, at["retold"]) && strings.Contains(q, story) }, 1, false)
	first, _ := failAt(r.w, func(q string) bool { return strings.Contains(q, at["told"]) && strings.Contains(q, story) }, 1, false)
	r.put("run/s/evidence.md", strings.ReplaceAll(partDiffPriors["evidence"], "@big@", at["before"]))
	for _, c := range []struct{ label, got, want string }{
		{"a diff of lines git does not give", gate1(hunks, "before", "after").Line, "git diff -U0 of " + strconv.Quote(code) + " failed"},
		{"a route over changed code", PartRoute(r.w, r.w.Root, "run/s/evidence.md", at["after"], "").Line, "first " + strconv.Quote(code) + "; "},
		{"gate 2 over changed code", g3(r.w, "before", "after"), "first " + strconv.Quote(code) + "; "},
		{"a story not read at the passed sha", g3(first, "told", "retold"), "story file " + strconv.Quote(story) + " at "},
		{"a story not read at the frozen sha", g3(second, "told", "retold"), "story file " + strconv.Quote(story) + " at "},
		{"a story that moved", g3(r.w, "told", "retold"), "story file " + strconv.Quote(story) + " changes"},
	} {
		if !strings.Contains(c.got, c.want) || strings.Contains(c.got, "\u2028") {
			t.Errorf("%s:\n got %q\nwant %q", c.label, c.got, c.want)
		}
	}
}

// The texts the partition hands on from its deciders quote the file names they hold.
func TestPartDiffDecidedTextsShown(t *testing.T) {
	_, stop, _ := partDiffFiles([]byte("1\t1\t\"q\u2028\"\n"), nil, partDiffLimits{}, nil, false)
	if want := "(" + strconv.Quote("\"q\u2028\"") + "); a quoted path"; !strings.Contains(stop.Refused, want) {
		t.Errorf("a quoted path: %q", stop.Refused)
	}
	if got, want := partDiffNarrowTooWide("p\u2028.md", 3, 2, false), `--narrow-from "p\u2028.md": `; !strings.HasPrefix(got, want) {
		t.Errorf("too wide: %q", got)
	}
	_, serial := partDiffSet([]partDiffFile{{Path: "a\u2028/x", Weight: 1}}, nil, 4)
	if want := `one group ("a\u2028/*"); `; !strings.HasPrefix(serial, want) {
		t.Errorf("one group: %q", serial)
	}
	got := partDiffKeyFault([]record.PartDiffRow{{Ordinal: "1", Groups: "a\u2028  b/*", Files: []string{"a\u2028  b/x"}}})
	if want := `part 1 groups column '"a\u2028  b/*"' carries a run of two blanks, from the file '"a\u2028  b/x"', `; !strings.HasPrefix(got, want) {
		t.Errorf("a key: %q", got)
	}
}

// An error of git or of the system that a partition or a route hands on writes no line of its own.
func TestPartShownPassedErrors(t *testing.T) {
	r := partDiffSeed(t)
	to := r.w.Root + "\u2028x"
	if err := os.Rename(r.w.Root, to); err != nil {
		t.Fatal(err)
	}
	w := r.w
	w.Root, w.Cwd, w.FS = to, to, base.OSFS(to)
	w.Run = func(x base.Cmd) base.Out {
		if x.Dir == "" {
			x.Dir = to
		}
		return r.w.Run(x)
	}
	c0, big, rework := r.refs["c0"], r.refs["big"], r.refs["rework"]
	diff := func(at base.World, shards string) string {
		return PartDiffMap(at, PartDiffOptions{Worktree: to, Base: c0, Sha: big, ShardDir: shards}).Refused
	}
	check := func(label, got, has string) {
		t.Helper()
		if !strings.Contains(got, has) || strings.Contains(got, "\u2028") {
			t.Errorf("%s:\n got %q\nwant %q", label, got, has)
		}
	}
	numstat := w
	numstat.Run = func(x base.Cmd) base.Out {
		if strings.Contains(strings.Join(x.Argv, " "), "--numstat") {
			return base.Out{Exit: 128, Stderr: []byte("fatal: s\u2028t\n")}
		}
		return w.Run(x)
	}
	check("a numstat that fails", diff(numstat, ""), "failed in "+strconv.Quote(to)+`: "fatal: s\u2028t"`)
	if err := os.MkdirAll(filepath.Join(to, "s\u2028/.manifest"), 0o755); err != nil {
		t.Fatal(err)
	}
	check("control, a manifest that cannot be read: the file system quotes its path", diff(w, "s\u2028"), "is there and cannot be read")
	basetest.Stub(t, partRouteFindingsVerb, func(w base.World, _ []string) base.Result {
		fmt.Fprint(w.Stderr, "no\u2028pe\n")
		return base.Result{Exit: 2}
	})
	if err := os.WriteFile(filepath.Join(to, "p\u2028.md"), []byte(strings.ReplaceAll(partDiffPriors["evidence"], "@big@", big)), 0o644); err != nil {
		t.Fatal(err)
	}
	check("findings that say why", PartRoute(w, to, to+"/p\u2028.md", rework, "").Line, `exited non-zero: `)
	basetest.Stub(t, partRouteFindingsVerb, func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"classes": "EVIDENCE\tC1\t-"}}
	})
	if err := os.WriteFile(filepath.Join(to, "p\u2028.md"), []byte("no sha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	check("a prior with no reviewed sha", PartRoute(w, to, to+"/p\u2028.md", rework, "").Line, strconv.Quote(to+"/p\u2028.md")+" carries 0 distinct")
}

// failAtBoth is w with every question that holds both texts failing.
func failAtBoth(w base.World, a, b string) base.World {
	f, _ := failAt(w, func(q string) bool { return strings.Contains(q, a) && strings.Contains(q, b) }, 1, false)
	return f
}

// A finding's text, a replay line, a reviewed-sha value and a section's heading are quoted when they would end the line.
func TestPartDocumentTextShown(t *testing.T) {
	route := func(class, carry, files string) string {
		return partRouteClassFault([]partRouteFinding{{class, carry, files}})
	}
	narrow := func(class, carry, files string) string {
		return partRouteNarrowFault([]partRouteFinding{{class, carry, files}})
	}
	prior := func(text string) string { _, why := partRoutePriorText("p", []byte(text)); return why }
	serial := func(heading string) string {
		return partSubjNumber([]record.PartSubjectRow{{Stem: "prd", Heading: heading, First: 1, Last: 2}})
	}
	const odd, held = "F\u2028", `'"F\u2028"'`
	for _, c := range []struct{ name, said, want string }{
		{"in doubt", route("?", odd, "a"), "the class of the prior finding " + held + " could not be decided"},
		{"in doubt, plain", route("?", "F-1", "a"), "the class of the prior finding 'F-1' could not be decided"},
		{"no class", route("-", odd, "a"), "the prior finding " + held + " carries no Class line"},
		{"no class, plain", route("-", "F-1", "a"), "the prior finding 'F-1' carries no Class line"},
		{"another class", route("X\x1b", odd, "a"), "the prior finding " + held + ` is Class "X\x1b", not one of ` + PartRouteClasses},
		{"another class, plain", route("X", "F-1", "a"), "the prior finding 'F-1' is Class X, not one of " + PartRouteClasses},
		{"no files", narrow("CODE", odd, "-"), "the prior CODE finding " + held + " carries no Files: line"},
		{"no files, plain", narrow("CODE", "F-1", "-"), "the prior CODE finding 'F-1' carries no Files: line"},
		{"unclassed", narrow("-", odd, "a"), "the prior finding " + held + " is unclassed"},
		{"unclassed, plain", narrow("-", "F-1", "a"), "the prior finding 'F-1' is unclassed"},
		{"no class to narrow by", narrow("X\x1b", odd, "a"), "the prior finding " + held + ` is Class "X\x1b", not one of CODE TEST`},
		{"no class to narrow by, plain", narrow("X", "F-1", "a"), "the prior finding 'F-1' is Class X, not one of CODE TEST"},
		{"a replay", prior("handover-run: a\u2028b c GREEN\n"), `p carries '"handover-run: a\u2028b c GREEN"', a hand-over replay`},
		{"a replay with a tab", prior("handover-run: a\tb GREEN\n"), "p carries 'handover-run: a\tb GREEN', a hand-over replay"},
		{"a sha beside an empty one", prior("reviewed-sha:\nreviewed-sha: abcdef0\n"), `the prior reviewed-sha '"\nabcdef0"' is not a hex object name`},
		{"a sha, plain", prior("reviewed-sha: zz\n"), "the prior reviewed-sha 'zz' is not a hex object name"},
		{"one part", serial("## A\u2028b"), `the subject maps to one part (prd "## A\u2028b", lines 1-2)`},
		{"one part, a tab", serial("## A\tb"), "the subject maps to one part (prd ## A\tb, lines 1-2)"},
	} {
		if !strings.HasPrefix(c.said, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, c.said, c.want)
		}
	}
}
