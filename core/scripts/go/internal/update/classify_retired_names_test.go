package update

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Two programs of the table: one no other old file shares its name with, one the release still holds.
const (
	retiredProgram = "core-paths" + ".sh"
	retiredLive    = "file-mtime" + ".sh"
)

func TestClassifyNames(t *testing.T) {
	rows := []base.Replacement{
		{Old: "core/scripts/a.sh", Verb: "ai-dlc paths core"}, {Old: "core/scripts/a.sh", Form: "--b", Note: "nothing"},
		{Old: "core/hooks/same.sh", Verb: "ai-dlc h"}, {Old: "core/scripts/same.sh", Verb: "ai-dlc s"},
		{Old: "core/scripts/live.sh", Verb: "ai-dlc l"}, {Old: "core/skills/ai-dlc-update/reconcile/lib.sh", Note: "inside"},
	}
	// The bare name rule is base.Replaced's own; here it is given for these rows.
	named := func(name string) (out []base.Replacement) {
		for _, r := range rows {
			if name != "same.sh" && strings.HasSuffix(r.Old, "/"+name) {
				out = append(out, r)
			}
		}
		return out
	}
	n := classifyRetiredTableOf(rows, func(old string) bool { return old != "core/scripts/live.sh" }, named)
	a, lib := "core/scripts/a.sh", "core/skills/ai-dlc-update/reconcile/lib.sh"
	for line, want := range map[string][]string{
		"run a.sh": {a}, "`a.sh`, then": {a}, "a.sh.": {a}, "(a.sh)": {a}, "x\u00a0a.sh\u3000y": {a}, "\u2014a.sh\u2014": {a}, "\ta.sh\r": {a}, "\ufeffa.sh": {a},
		"\x01a.sh\x00": {a}, "\xffa.sh\xff": {a}, "a.sh a.sh": {a},
		"core/scripts/a.sh": {a}, "scripts/ai-dlc/a." + "sh": {a}, "./scripts//ai-dlc/./a.sh": {a}, "scripts/x/../ai-dlc/a.sh": {a}, "/abs/scripts/ai-dlc/a." + "sh:12": {a},
		"$ROOT/scripts/ai-dlc/a." + "sh": {a}, "${ROOT}/scripts/ai-dlc/a." + "sh": {a}, "\"$S/a.sh\"": {a}, "${S}/a.sh": {a}, "../ai-dlc/a.sh": {a}, "$S/ai-dlc/a.sh": {a},
		"reconcile/lib.sh": {lib}, ".claude/skills/ai-dlc-update/reconcile/lib.sh": {lib},
		"scripts/ai-dlc/same." + "sh": {"core/scripts/same.sh"}, "hooks/same.sh": {"core/hooks/same.sh"},
		"same.sh": nil, "$S/same.sh": nil, "live.sh scripts/ai-dlc/live." + "sh": nil, "tools/a.sh": nil, "my-a.sh": nil, "a.sh.bak": nil, "a.shx": nil, "A.SH": nil, "a_sh": nil,
		"scripts/ai-dlc/a." + "sh/x": nil, "$a.sh": nil, "..": nil, "/": nil, "": nil, "scripts/ai-dlc/": nil,
	} {
		var got []string
		for _, r := range n.uses(classifyRetiredText{"f", line}, true) {
			for old := range n.rows {
				if r.Detail == n.say(old) {
					got = append(got, old)
				}
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q names %q, want %q", line, got, want)
		}
	}
	if got := n.say(a); got != "scripts/ai-dlc/a."+"sh is gone from the release; its place is taken by `scripts/ai-dlc/go/ai-dlc paths core`; it may take other words than the old program did; for --b: nothing" {
		t.Error(got)
	}
	if rows := n.uses(classifyRetiredText{"f", "  # a.sh\nx a.sh # a.sh\n"}, false); len(rows) != 1 || rows[0].Line != 2 {
		t.Errorf("a comment: %+v", rows)
	}
}

func TestClassifyRetiredNames(t *testing.T) {
	hook, prose, same := "core/hooks/ai-dlc-x.sh", retiredSkill+"steps/a.md", "core/hooks/ai-dlc-same.sh"
	use := "scripts/ai-dlc/" + retiredProgram
	w, _, r := classifyPair(t, classifyFiles{
		classifyRulebookManifest: retiredManifest(t), "core/scripts/" + retiredProgram: "1", "core/scripts/" + retiredLive: "1",
		hook: "x=$ROOT/.old/channel\nbash $ROOT/" + use + "\nend\n", prose: "The state is CLOSED-VOID here.\n", same: "bash " + use + "\n",
	}, classifyFiles{
		"core/scripts/" + retiredProgram: "-", hook: "x=$NEW/channel\nend\n", prose: "The state is SPENT-OUT here.\n", same: "other\n",
	}, classifyFiles{
		".claude/hooks/ai-dlc-x.sh":          "# " + use + "\nx=$ROOT/.old/channel\nbash $ROOT/" + use + "\nend mine\n",
		".claude/hooks/ai-dlc-same.sh":       "bash " + use + "\n",
		".claude/skills/ai-dlc/steps/a.md":   "# " + use + "\nmine\n",
		retiredExt + "x.md":                  "it reads CLOSED-VOID\n\n# `" + use + "`\n" + retiredLive + "\n",
		retiredExt + "y.json":                "{\"run\": \"" + retiredProgram + "\"}\n",
		retiredExt + "z.txt":                 use + "\n",
		classifyOut + "sprint-1/record.md":   use + "\n",
		"docs/ai-dlc/gate-log-s1.md":         use + "\n",
		"scripts/ai-dlc-local/own.sh":        "bash " + use + "\n",
		".claude/skills/ai-dlc/steps/own.md": use + "\n",
	})
	got := ClassifyRetiredNames(w, r)
	must(t, got.Err())
	retiredPlain(t, r, got)
	var places, gone []string
	var mine []ClassifyFinding
	for _, row := range got.Rows {
		if row.Path == hook || row.Path == ".claude/hooks/ai-dlc-x.sh" {
			mine = append(mine, row)
		}
		if row.Status != ClassifyRetiredName {
			gone = append(gone, retiredRows(ClassifyAnswer[ClassifyFinding]{Rows: []ClassifyFinding{row}})...)
			continue
		}
		if !strings.HasPrefix(row.Detail, use+" is gone from the release; ") || !strings.Contains(row.Detail, "its place is taken by `scripts/ai-dlc/go/ai-dlc paths core`; it may") {
			t.Errorf("row %+v", row)
		}
		places = append(places, row.Path+":"+string(rune('0'+row.Line)))
	}
	if want := []string{".claude/hooks/ai-dlc-x.sh:3", retiredExt + "x.md:3", retiredExt + "y.json:1", ".claude/skills/ai-dlc/steps/a.md:1"}; !slices.Equal(places, want) {
		t.Errorf("uses at %q, want %q", places, want)
	}
	in := ClassifyRetiredNamesIn(w, r, hook)
	if in.Err() != nil || len(mine) != 3 || !slices.Equal(in.Rows, mine) {
		t.Errorf("one file: %+v", in)
	}
	if in := ClassifyRetiredNamesIn(w, r, "core/hooks/none.sh"); !in.Clean() {
		t.Errorf("a file the project does not have: %+v", in)
	}
	for _, core := range []string{"docs/ai-dlc/gate-log-s1.md", "core/nowhere/x", "core/hooks/../x", ""} {
		if in := ClassifyRetiredNamesIn(w, r, core); in.Err() == nil {
			t.Errorf("%q was answered: %+v", core, in)
		}
	}

	// What the shell's two detectors say of the same project is what the Go says of it beside its program rows.
	answers := classifyRecorded(t, 4)
	classifyBoth(t, func(t *testing.T, env []string) {
		old := answers.of(t, r.Dist.Dir(), w.Root)
		// The release's manifest is this repository's own, so its commits get new names whenever that is edited.
		old.token("{BASE}", r.Base)
		old.token("{THEIRS}", r.Theirs)
		shell, said, exit := retiredShell(t, old, env[0], "retired-layer-token.sh", r.Dist.Dir(), r.Base, r.Theirs, w.Root)
		// The renamed status word: retired-layer-token.sh:13-20 was written for it.
		if want := []string{"RETIRED-LAYER-TOKEN\t" + retiredExt + "x.md:1\tCLOSED-VOID"}; exit != 0 || !slices.Equal(shell, want) {
			t.Errorf("the layer detector: %d %q %s", exit, shell, said)
		}
		// The places the hook stopped naming, in a core file the project edited.
		words := shell
		shell, said, exit = retiredShell(t, old, env[0], "retired-tokens.sh", r.Dist.Dir(), r.Base, r.Theirs, w.Root)
		if want := []string{"RETIRED-CONTRACT-TOKEN\t" + hook + "\t$ROOT/.old/channel", "RETIRED-CONTRACT-TOKEN\t" + hook + "\t$ROOT/" + use}; exit != 0 || !slices.Equal(shell, want) {
			t.Errorf("the core detector: %d %q %s", exit, shell, said)
		}
		slices.Sort(gone)
		retiredSame(t, gone, append(words, shell...), nil, nil)
	})
}

// What a pull leaves behind that no table names, each thing that is reported beside its nearest one that is not.
func TestClassifyRetiredGoneNames(t *testing.T) {
	basetest.Beside(t)
	hook, rules, kept := "core/hooks/t.sh", retiredSkill+"steps/a.md", retiredSkill+"steps/b.md"
	renamed := "one\ntwo\nthree\nfour\nfive\nsix\necho HELD\n"
	replaced := "core/scripts/" + retiredProgram // a row of the table names it, and none names gone.sh
	w, _, r := classifyPair(t, classifyFiles{
		classifyRulebookManifest: retiredManifest(t),
		rules:                    "BASE COLLISION ABSENT CURRENT S290 CLOSED-VOID MOVED-WORD\nHELD LOST VACUOUS UNSEATED GONEWORD SWAPPED\n", kept: "none\n",
		replaced:            "echo SWAPPED\n",
		"core/hooks/e.sh":   "p=$ROOT/emptied/path\n", // theirs holds it, empty
		hook:                "a=$ROOT/kept/path\nb=$ROOT/gone/path\nc=$ROOT/only/comment\nd=$ROOT/nobody/holds\n",
		"core/hooks/a.sh":   "# BASE COLLISION S290\necho VACUOUS\n",
		"core/scripts/b.sh": "echo CURRENT\n1\n", "core/scripts/gone.sh": "echo GONEWORD\n", "core/scripts/old.sh": renamed + "echo LOST\n",
		"core/scripts/go/internal/x/x.go": "package x\n\t// ABSENT\nvar s = \"UNSEATED\"\n",
	}, classifyFiles{
		rules: "plain\n", kept: "MOVED-WORD\n",
		hook:                "a=$ROOT/kept/path\n",
		"core/hooks/a.sh":   "echo\n",
		"core/scripts/b.sh": "echo CURRENT\n2\n", "core/scripts/gone.sh": "-", "core/scripts/old.sh": "-", "core/scripts/new.sh": renamed,
		"core/scripts/go/internal/x/x.go": "package x\n",
		replaced:                          "-",
		"core/hooks/e.sh":                 "",
	}, classifyFiles{
		".claude/hooks/e.sh": "p=$ROOT/emptied/path\nmine\n",
		".claude/hooks/t.sh": "# $ROOT/only/comment\na=$ROOT/kept/path\n \t# $ROOT/only/comment\nb=\xff$ROOT/gone\x00/path\nmine\n",
		retiredExt + "x.md": "BASE COLLISION ABSENT CURRENT S290\nfooCLOSED-VOID x-VACUOUS VACUOUS_X MOVED-WORD HELD\n" +
			"VACUOUS and CLOSED-VOID, CLOSED-VOID\n\xffUNSEATED\x00GONEWORD\u00a0LOST\nSWAPPED\n",
		retiredExt + "y.json": "{\"state\": \"CLOSED-VOID\"}\n",
	})
	got := ClassifyRetiredNames(w, r)
	must(t, got.Err())
	x := "RETIRED-LAYER-TOKEN\t" + retiredExt + "x.md:"
	want := []string{"RETIRED-CONTRACT-TOKEN\t" + hook + "\t$ROOT/gone/path", x + "3\tCLOSED-VOID", x + "3\tVACUOUS", x + "4\tLOST",
		x + "4\tUNSEATED", "RETIRED-LAYER-TOKEN\t" + retiredExt + "y.json:1\tCLOSED-VOID",
		"RETIRED-CONTRACT-TOKEN\tcore/hooks/e.sh\t$ROOT/emptied/path"}
	let := []string{"ABSENT", "BASE", "COLLISION", "CURRENT", "HELD", "S290", "SWAPPED"}
	want = append(want, x+"4\tGONEWORD")
	slices.Sort(want)
	slices.Sort(let)
	if rows := retiredRows(got); !slices.Equal(rows, want) {
		t.Errorf("rows:\n%q\nwant\n%q", rows, want)
	}
	// The words let go are named although there are rows, and what is not covered is said beside them.
	if said := strings.Join(got.Notes, "\n"); !strings.Contains(said, ": "+strings.Join(let, " ")+"\n"+classifyRetiredWordLimit) {
		t.Errorf("notes: %q", got.Notes)
	}
	if in := ClassifyRetiredNamesIn(w, r, hook); in.Err() != nil || len(in.Rows) != 1 || in.Rows[0].Status != ClassifyRetiredContractToken {
		t.Errorf("one file: %+v", in)
	}
}

// A release whose words or programs cannot be read is refused, never answered as retiring nothing.
func TestClassifyRetiredWordsRefuse(t *testing.T) {
	basetest.Beside(t)
	rules := retiredSkill + "steps/a.md"
	for name, c := range map[string]struct{ was, is, says string }{
		"no word at base":   {"none\n", "KEPT-STATE\n", "no status word was read"},
		"no word at theirs": {"KEPT-STATE\n", "none\n", "no status word was read"},
		"no program":        {"KEPT-STATE VACUOUS\n", "KEPT-STATE\n", "holds no program"},
	} {
		// The manifest names itself in no rulebook pattern, so the one rule file holds every word.
		w, _, r := classifyPair(t, classifyFiles{classifyRulebookManifest: "rulebook:\n  - steps/*.md\n", rules: c.was},
			classifyFiles{rules: c.is}, classifyFiles{retiredExt + "x.md": "VACUOUS\n"})
		if got := ClassifyRetiredNames(w, r); got.Err() == nil || !strings.Contains(got.Err().Error(), c.says) || len(got.Rows) > 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A rename lookup that fails is a refusal: read as "nothing was renamed", a moved program would witness its words.
func TestClassifyRetiredRenamesRefuse(t *testing.T) {
	basetest.Beside(t)
	rules, gone := retiredSkill+"steps/a.md", "core/scripts/gone.sh"
	w, _, r := classifyPair(t, classifyFiles{classifyRulebookManifest: "rulebook:\n  - steps/*.md\n", rules: "KEPT-STATE VACUOUS\n", gone: "echo VACUOUS\n"},
		classifyFiles{rules: "KEPT-STATE\n", gone: "-"}, classifyFiles{retiredExt + "x.md": "VACUOUS\n"})
	if got := ClassifyRetiredNames(w, r); got.Err() != nil {
		t.Fatalf("with the lookup answered: %+v", got)
	}
	bw := w
	bw.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--diff-filter=R") {
			return base.Out{Exit: 1}
		}
		return w.Run(c)
	}
	r.Dist = DistOpen(bw, r.Dist.Dir())
	if got := ClassifyRetiredNames(bw, r); got.Err() == nil || !strings.Contains(got.Err().Error(), "which programs were renamed could not be told") {
		t.Errorf("with the lookup failed: %+v", got)
	}
	// A git that could not be started is refused too, and what its error says stays on the one line.
	const said = "a\nZZ b"
	bw.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--diff-filter=R") {
			return base.Out{Err: errors.New(said)}
		}
		return w.Run(c)
	}
	r.Dist = DistOpen(bw, r.Dist.Dir())
	want := "which programs were renamed could not be told: " + base.ShownName(said)
	if got := ClassifyRetiredNames(bw, r); !slices.ContainsFunc(got.Refusals, func(f ClassifyRefusal) bool { return f.Text == want }) {
		t.Errorf("a git that did not start: %q, want %q", got.Refusals, want)
	}
}

// A project can hold two copies of one core file, at an old place and at the place the release ships. Each is read,
// and the row, which names the core file, is said once.
func TestClassifyRetiredTwoCopies(t *testing.T) {
	basetest.Beside(t)
	hook, held := "core/git-hooks/pre-push", "p=$ROOT/gone/path\n"
	want := []string{"RETIRED-CONTRACT-TOKEN\t" + hook + "\t$ROOT/gone/path"}
	// The copy at the place the release ships is compared first, so the old one is the one a comparison can lose.
	for name, shipped := range map[string]string{"both hold it": held + "mine\n", "the old one alone holds it": "mine\n"} {
		w, _, r := classifyPair(t, classifyFiles{classifyRulebookManifest: retiredManifest(t), hook: held + "one\n", retiredSkill + "steps/a.md": "KEPT-STATE\n"},
			classifyFiles{hook: "two\n"}, classifyFiles{".githooks/pre-push": shipped, ".claude/git-hooks/pre-push": held + "old\n"})
		got := ClassifyRetiredNames(w, r)
		if rows := retiredRows(got); got.Err() != nil || !slices.Equal(rows, want) {
			t.Errorf("%s: %q %v, want %q", name, rows, got.Err(), want)
		}
	}
}

func TestClassifyRetiredGoneReadings(t *testing.T) {
	for text, want := range map[string][]string{
		"x=$A/b y=$_1/c.d-e": {"$A/b", "$_1/c.d-e"}, "${A}/b $1/b $A b": nil, "  #$A/b\n\t# $A/b": nil, "x # $A/b": {"$A/b"},
		"$A/b\xffc": {"$A/b"}, "$A/b\u00e9": {"$A/b"}, "$A\x00/b": {"$A/b"}, "\x00# $A/b": nil, "\u00a0# $A/b": {"$A/b"}, "$A/\tb": nil,
	} {
		if got := classifyRetiredVarPaths(text).list(); !slices.Equal(got, want) {
			t.Errorf("paths of %q: %q, want %q", text, got, want)
		}
	}
	for text, want := range map[string][]string{
		"ABCD ABC abcd Abcd 1ABC": {"ABCD"}, "AB_1-C_ ABCD-": {"AB_1-C_"}, "xABCD ABCDx ABCD--E": nil, "ABCD\u00a0EFGH\xffIJKL\tMNOP": {"ABCD", "EFGH", "IJKL", "MNOP"},
		"  # ABCD\n\t// EFGH\nx // IJKL": {"IJKL"}, "AB\x00CD": {"ABCD"}, "\x00# ABCD": nil,
	} {
		if got := classifyRetiredCodeWords(text).list(); !slices.Equal(got, want) {
			t.Errorf("program words of %q: %q, want %q", text, got, want)
		}
	}
	set := classifyRetiredSet{}
	classifyRetiredWords(set, "# ABCD EF\x00GH\n// IJKL\n")
	if got := set.list(); !slices.Equal(got, []string{"ABCD", "IJKL"}) {
		t.Errorf("rulebook words: %q", got)
	}
}

func TestClassifyRetiredNamesRefuse(t *testing.T) {
	basetest.Beside(t)
	hook := "core/hooks/ai-dlc-x.sh"
	at := ".claude/hooks/ai-dlc-x.sh"
	rules := retiredSkill + "steps/a.md"
	w, _, r := classifyPair(t, classifyFiles{classifyRulebookManifest: retiredManifest(t), rules: "KEPT-STATE\n", hook: "1\n"}, classifyFiles{hook: "2\n"},
		classifyFiles{at: "mine " + retiredProgram + "\n", retiredExt + "x.md": retiredProgram + "\n", retiredExt + "y.md": "\n"})
	if got := ClassifyRetiredNames(w, r); got.Err() != nil || len(got.Rows) != 2 {
		t.Fatalf("%+v", got)
	}
	for _, shut := range []string{at, retiredExt + "y.md"} {
		must(t, os.Chmod(filepath.Join(w.Root, shut), 0))
		got := ClassifyRetiredNames(w, r)
		must(t, os.Chmod(filepath.Join(w.Root, shut), 0o644))
		if got.State != ClassifyPartial || got.Err() == nil || len(got.Rows) == 0 {
			t.Errorf("%s shut: %+v", shut, got)
		}
	}
	bw := w
	bw.Run = func(base.Cmd) base.Out { return base.Out{Exit: 1} }
	r.Dist = DistOpen(bw, r.Dist.Dir())
	if got := ClassifyRetiredNames(bw, r); got.Err() == nil || len(got.Rows) > 0 {
		t.Errorf("no release: %+v", got)
	}
}

// Every detector here, asked with git's variables pointing at another repository, and from another directory.
func TestClassifyRetiredIgnoresTheCallersGit(t *testing.T) {
	basetest.Beside(t)
	w, _, r := retiredPair(t)
	decoy, _ := basetest.World(t)
	hostile := w
	hostile.Cwd = decoy.Root
	hostile.Run = func(c base.Cmd) base.Out {
		env := []string{}
		for _, v := range []string{"GIT_DIR=" + decoy.Root + "/.git", "GIT_OBJECT_DIRECTORY=" + decoy.Root + "/.git/objects", "GIT_ICASE_PATHSPECS=1", "GIT_LITERAL_PATHSPECS=1"} {
			if name, _, _ := strings.Cut(v, "="); !slices.Contains(c.Unset, name) {
				env = append(env, v)
			}
		}
		c.Env = append(env, c.Env...)
		return w.Run(c)
	}
	hr, err := ClassifyOpen(hostile, r.Dist.Dir(), r.Base, r.Theirs, w.Root)
	must(t, err)
	put(t, w.Root, "tests/fixtures/x/run.sh", "1")
	for name, f := range map[string]func(base.World, ClassifyRefs) ClassifyAnswer[ClassifyFinding]{"contract": ClassifyRetiredContract, "passage": ClassifyRetiredPassage,
		"tests": ClassifyRetiredTests, "names": ClassifyRetiredNames} {
		want, got := f(w, r), f(hostile, hr)
		if want.Err() != nil || got.Err() != nil || !slices.Equal(want.Rows, got.Rows) || !slices.Equal(want.Notes, got.Notes) {
			t.Errorf("%s: %+v\nwithout the variables: %+v", name, got, want)
		}
		if !slices.IsSortedFunc(got.Rows, func(a, b ClassifyFinding) int { return strings.Compare(a.Path, b.Path) }) {
			t.Errorf("%s: the rows are not in the order of their paths' bytes", name)
		}
	}
}
