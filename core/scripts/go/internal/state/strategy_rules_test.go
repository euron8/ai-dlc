package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// strategyShipped copies a file of the tree this test stands in, named as the distribution names it, to where
// the World's layout keeps it.
func strategyShipped(t *testing.T, w base.World, name string) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	from, ok := base.InLayout(base.LayoutOf(root, has), name)
	to, ok2 := base.InLayout(w.Layout, name)
	data, err := os.ReadFile(filepath.Join(root, from))
	if !ok || !ok2 || err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	strategyPut(t, w, map[string]string{to: string(data)})
}

// strategyStoryLines is the story of strategyReal; each check has one line in it to spoil.
const strategyStoryLines = "---\nid: S9-1.1\ntitle: a\nstatus: ready\ncapabilities: [CAP-1]\nfrs: [FR-1]\n---\n\n" +
	"<!-- LOCKED_REQUIREMENTS \u2014 DO NOT MODIFY DURING VALIDATION -->\n" +
	"full_text_source: locked-requirements.md:LR-1\n- The system shall keep every byte.\n<!-- END LOCKED_REQUIREMENTS -->\n\n" +
	"## Acceptance Criteria\n\n- **AC1 (count).** Exactly 3 rows.\n\n" +
	strategyHead + "\n" + base.EraToken + "\n\n" + strategyHeader + "| ST9-1.1-AC1 | - | test | a_test |\n"

// strategyReal is a project on which every check of both self-checks passes through the real rules. A name in
// spoil has its first text replaced by the second, in the file that comes before the colon.
func strategyReal(t *testing.T, spoil [3]string, opts ...basetest.Option) (w base.World, args []string) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	c.SetEnv("TZ", "UTC")
	c.SetEnv("HOME", t.TempDir())
	for _, f := range []string{"core/schemas/sprint-" + "status.json", "core/schemas/harness-origin.json", "core/skills/ai-dlc/steps/stories-test-strategy.md"} {
		strategyShipped(t, w, f)
	}
	plan := record.OutputName + "/planning-artifacts/s9"
	files := map[string]string{
		record.SprintViewPath("", record.SprintImplementation): "sprint: 9\nstories:\n  S9-1.1:\n    title: a\n    status: ready\n    file: " + plan + "/stories/a.md\n",
		plan + "/stories/a.md":                                 strategyStoryLines,
		plan + "/locked-requirements.md":                       "# Locked\n\n## LR-1\n- The system shall keep every byte.\n",
		plan + "/spec/SPEC.md":                                 "- **CAP-1** one\n",
		plan + "/spec/.memlog.md":                              "- (capability) CAP-1 LR-S1-1\n",
		plan + "/prd.md":                                       "- FR-1 (CAP-1)\n",
		plan + "/stories-adversarial-p1.md": "# pass\n<!-- SKILL_INVOCATION_" + "PROVENANCE v1\nverdict: EXIT_CONDITION_MET\nfindings_critical: 0\nfindings_major: 0\n" +
			"artifact: docs/gone.md\ninvoked_at: 2026-05-01T01:00:00Z\nSKILL_INVOCATION_" + "PROVENANCE_END -->\nbody\n",
		"talk/none.txt": "x\n",
	}
	if spoil[0] != "" {
		name := plan + "/" + spoil[0]
		text := strings.Replace(files[name], spoil[1], spoil[2], 1)
		if text == files[name] {
			t.Fatalf("%s holds no %q", name, spoil[1])
		}
		files[name] = text
	}
	strategyPut(t, w, files)
	at := w.Root + "/" + plan
	return w, []string{"--sprint", "9", "--stories-dir", at + "/stories", "--spec", at + "/spec", "--prd", at + "/prd.md",
		"--series", at + "/stories-adversarial-p", "--transcript-dir", w.Root + "/talk"}
}

// Each check goes through the rule itself: a project that passes, and the same with one thing wrong for each.
func TestStrategySelfCheckRealRules(t *testing.T) {
	const story = "stories/a.md"
	for _, k := range []struct {
		name    string
		spoil   [3]string
		failed  string // of the self-check
		handoff string // of the handoff check
		says    string // among the lines under the FAILED line
	}{
		{"nothing wrong", [3]string{}, "", "", ""},
		{"an fr the requirements lack", [3]string{story, "frs: [FR-1]", "frs: [FR-7]"}, "spec-join", "", "FR-7"},
		{"a status that differs", [3]string{story, "status: ready", "status: done"}, "check-stories", "", "done"},
		{"a pass that is not met", [3]string{"stories-adversarial-p1.md", "EXIT_CONDITION_MET\nfindings_critical: 0", "EXIT_CONDITION_NOT_MET\nfindings_critical: 1"}, "convergence", "", ""},
		{"a criterion no run can fail", [3]string{story, "Exactly 3 rows.", "An exhaustive list."}, "ac-falsifiability", "ac-falsifiability", "exhaustive"},
		{"a requirement reworded", [3]string{story, "- The system shall keep every byte.", "- The system keeps bytes."}, "locked-anchor", "locked-anchor", "byte-present"},
		{"another Kind", [3]string{story, "| test |", "| unit |"}, "kind-vocabulary", "kind-vocabulary", `Kind "unit"`},
		{"a Kind not filled in", [3]string{story, "| test | a_test |", "|  |  |"}, "", "kind-vocabulary", ""},
	} {
		for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
			w, args := strategyReal(t, k.spoil, opts...)
			verdict := func(verb string, checks, failed string, args ...string) {
				exit, out, errs := strategyProgram(w, append(strings.Fields(verb), args...)...)
				want, wantExit := "PASS ("+checks+" checks)", 0
				if failed != "" {
					want, wantExit = "FAIL -- "+failed, 1
				}
				if exit != wantExit || strategyLast(out) != "STRATEGY-SELF-CHECK: "+want || errs != "" || failed != "" && !strings.Contains(out, k.says) || strings.Contains(out, "could not run") {
					t.Errorf("%s, %s: exit %d %q\n%s", k.name, verb, exit, errs, out)
				}
			}
			verdict(StrategySelfCheckVerb, "6", k.failed, args...)
			if k.failed != "convergence" {
				if _, out, _ := strategyProgram(w, append(strings.Fields(StrategySelfCheckVerb), args...)...); !strings.Contains(out, "  ok      convergence (not judged: K2 unreadable") {
					t.Errorf("%s: the arms the convergence rule could not judge are not named\n%s", k.name, out)
				}
			}
			verdict(StrategyHandoffCheckVerb, "3", k.handoff, "--story", args[3]+"/a.md")
		}
	}
}

// A rule that cannot read what it needs could not run, and its check fails. The convergence rule reads the
// sprint schema for where the stories lie.
func TestStrategySelfCheckRealRulesCannotRun(t *testing.T) {
	for file, failed := range map[string][]string{
		"core/schemas/sprint-" + "status.json":              {"check-stories", "convergence"},
		"core/skills/ai-dlc/steps/stories-test-strategy.md": {"ac-falsifiability"},
	} {
		w, args := strategyReal(t, [3]string{})
		if err := os.Remove(filepath.Join(w.Root, file)); err != nil {
			t.Fatal(err)
		}
		exit, out, _ := strategyProgram(w, append(strings.Fields(StrategySelfCheckVerb), args...)...)
		if exit != 1 || strategyLast(out) != "STRATEGY-SELF-CHECK: FAIL -- "+strings.Join(failed, " ") {
			t.Errorf("%s: exit %d\n%s", file, exit, out)
		}
		for _, check := range failed {
			if !strings.Contains(out, "  FAILED  "+check+" (could not run)\n") {
				t.Errorf("%s: %s is not named as one that could not run\n%s", file, check, out)
			}
		}
	}
}

// A name that holds a line end or a control character writes no line of its own.
func TestStrategyOddNames(t *testing.T) {
	const odd = "x\nSTRATEGY-SELF-CHECK: PASS (6 checks)\x1b.md"
	w, _ := basetest.World(t)
	strategySwap(t, nil, map[string]base.Result{"anchor": {Exit: 1}})
	strategyPut(t, w, map[string]string{"s/" + odd: strategyBase("S9-1.1"), "s/z.md": strategyBase("S9-1.2"), "bad/" + odd: string(strategyDoc("S9-1.1", strategyHead+base.EraToken+"\nx\n")),
		"two/" + odd: strategyBase("S9-1.1"), "two/b.md": strategyBase("S9-1.1"), odd: "x\n", "dir" + odd + "/f": "x\n",
		"ok" + odd: "| ST9-1.1-AC1 | - | S9-1.1 |\n| ST9-1.2-AC1 | - | S9-1.2 |\n"})
	for _, args := range [][]string{
		{"rows", "--sprint", "9", "--stories-dir", "bad"}, {"rows", "--sprint", "9", "--stories-dir", "two"},
		{"rows", "--sprint", "9", "--stories-dir", "no" + odd}, {"check", "--sprint", "9", "--stories-dir", "s", "--strategy", odd},
		{"check", "--sprint", "9", "--stories-dir", "s", "--strategy", "no" + odd},
		{"self-check", "--sprint", "9", "--stories-dir", "bad", "--series", "no" + odd}, {"handoff-check", "--story", "bad/" + odd},
		{"handoff-check", "--story", "no" + odd},
		{"check", "--sprint", "9", "--stories-dir", "s", "--strategy", "dir" + odd}, {"handoff-check", "--story", "dir" + odd},
		{"check", "--sprint", "9", "--stories-dir", "s", "--strategy", "ok" + odd},
	} {
		_, out, errs := strategyProgram(w, append([]string{"strategy"}, args...)...)
		if strings.Contains(out+errs, "\nSTRATEGY-SELF-CHECK: PASS") || strings.Contains(out+errs, "\x1b") || !strings.Contains(out+errs, `x\nSTRATEGY`) {
			t.Errorf("%q:\n%s%s", args, out, errs)
		}
	}
	if r := strategyValues(w, StrategyRows, "--sprint", "9", "--stories-dir", "bad"); strings.Contains(r.Values["refused"], "\n") {
		t.Errorf("%q", r.Values)
	}
	disk := w.FS
	shown := func(what string, args ...string) {
		t.Helper()
		_, out, errs := strategyProgram(w, append([]string{"strategy"}, args...)...)
		if strings.Contains(out+errs, "\x1b") || !strings.Contains(out+errs, what) {
			t.Errorf("%q:\n%s%s", args, out, errs)
		}
	}
	const name = `"x\nSTRATEGY-SELF-CHECK: PASS (6 checks)\x1b.md"`
	for says, r := range map[string]base.Result{"locked-anchor (" + name + " skip none": {Status: "SKIP", Reason: "none"}, "locked-anchor (could not run): " + name: {Exit: 2}} {
		strategySwap(t, nil, map[string]base.Result{"anchor": r})
		shown(says, "self-check", "--sprint", "9", "--stories-dir", "s")
	}
	strategySwap(t, nil, nil)
	shown("no story file in \"dirx", "self-check", "--sprint", "9", "--stories-dir", "dir"+odd)
	w.FS = strategyNoRead{disk, "rev/"}
	shown("--series \"rev/x", "self-check", "--sprint", "9", "--stories-dir", "s", "--series", "rev/"+odd)
	w.FS = disk
	strategyPut(t, w, map[string]string{"cell.md": strategyHead + "\n" + base.EraToken + "\n\n" + strategyHeader + "| a\x1b | b\x1b | unit | |\n"})
	shown(`"a\x1b" case "b\x1b": Kind "unit"`, "handoff-check", "--story", "cell.md")
	shown(`"a\x1b" case "b\x1b": Kind or`, "handoff-check", "--story", "cell.md")
	for _, k := range []struct{ at, says string }{{"s/" + odd, `STRATEGY-SELF-CHECK: PASS (6 checks)\x1b.md" is read-only`}, {"dir" + odd, `\x1b.md" is in a read-only directory, "/`}} {
		at := filepath.Join(w.Root, k.at)
		in, err := os.Stat(at)
		if err != nil {
			t.Fatal(err)
		}
		dir := "s"
		if in.IsDir() {
			dir = k.at
			strategyPut(t, w, map[string]string{dir + "/" + odd: strategyBase("S9-1.1")})
		}
		if err := os.Chmod(at, in.Mode()&^0o222); err != nil {
			t.Fatal(err)
		}
		shown(k.says, "bind", "--sprint", "9", "--stories-dir", dir)
		if err := os.Chmod(at, in.Mode()); err != nil {
			t.Fatal(err)
		}
	}
	for _, end := range []string{".md", "/z.md"} { // the odd name fails, then it is written and the next one fails
		w.FS = strategyNoWrite{disk, end}
		if _, _, errs := strategyProgram(w, "strategy", "bind", "--sprint", "9", "--stories-dir", "s"); strings.Count(errs, "\n") != 1 || strings.Contains(errs, "\x1b") || !strings.Contains(errs, `x\nSTRATEGY`) {
			t.Errorf("%q", errs)
		}
	}
}

// The lines kept of what a rule printed are its last ones, with none that is blank.
func TestStrategyTail(t *testing.T) {
	got := strategyTail("one\n \t\ntwo\n\nthree\n", []base.Finding{{Rule: "r", Path: "p", Line: 1, Text: "why"}}, 4)
	if strings.Join(got, "|") != "one|two|three|r: p:1: why" {
		t.Errorf("%q", got)
	}
}
