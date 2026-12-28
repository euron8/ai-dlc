package update

import (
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
	var places []string
	for _, row := range got.Rows {
		if row.Status != ClassifyRetiredName || !strings.HasPrefix(row.Detail, use+" is gone from the release; ") || !strings.Contains(row.Detail, "its place is taken by `scripts/ai-dlc/go/ai-dlc paths core`; it may") {
			t.Errorf("row %+v", row)
		}
		places = append(places, row.Path+":"+string(rune('0'+row.Line)))
	}
	if want := []string{".claude/hooks/ai-dlc-x.sh:3", retiredExt + "x.md:3", retiredExt + "y.json:1", ".claude/skills/ai-dlc/steps/a.md:1"}; !slices.Equal(places, want) {
		t.Errorf("uses at %q, want %q", places, want)
	}
	in := ClassifyRetiredNamesIn(w, r, hook)
	if in.Err() != nil || len(in.Rows) != 1 || in.Rows[0] != got.Rows[0] {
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

	// What the shell's two detectors say of the same project, and the Go does not. A program's path that core's own
	// copy used is a row of both.
	answers := classifyRecorded(t, 4)
	classifyBoth(t, func(t *testing.T, env []string) {
		old := answers.of(t, r.Dist.Dir(), w.Root)
		// The release's manifest is this repository's own, so its commits get new names whenever that is edited.
		old.token("{BASE}", r.Base)
		old.token("{THEIRS}", r.Theirs)
		shell, said, exit := retiredShell(t, old, env[0], "retired-layer-token.sh", r.Dist.Dir(), r.Base, r.Theirs, w.Root)
		// The renamed status word: retired-layer-token.sh:13-20 was written for it. It is ruled that it is no longer reported.
		if want := []string{"RETIRED-LAYER-TOKEN\t" + retiredExt + "x.md:1\tCLOSED-VOID"}; exit != 0 || !slices.Equal(shell, want) {
			t.Errorf("the layer detector: %d %q %s", exit, shell, said)
		}
		// The retired path that is no program, in a core file the project edited: ruled the same way.
		shell, said, exit = retiredShell(t, old, env[0], "retired-tokens.sh", r.Dist.Dir(), r.Base, r.Theirs, w.Root)
		if want := []string{"RETIRED-CONTRACT-TOKEN\t" + hook + "\t$ROOT/.old/channel", "RETIRED-CONTRACT-TOKEN\t" + hook + "\t$ROOT/" + use}; exit != 0 || !slices.Equal(shell, want) {
			t.Errorf("the core detector: %d %q %s", exit, shell, said)
		}
	})
}

func TestClassifyRetiredNamesRefuse(t *testing.T) {
	basetest.Beside(t)
	hook := "core/hooks/ai-dlc-x.sh"
	at := ".claude/hooks/ai-dlc-x.sh"
	w, _, r := classifyPair(t, classifyFiles{hook: "1\n"}, classifyFiles{hook: "2\n"},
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
