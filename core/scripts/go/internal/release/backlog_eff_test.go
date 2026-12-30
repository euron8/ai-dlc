package release

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

const (
	effScript = "tools/measure" + ".s" + "h"
	effTable  = backlogDocs + "/analysis/steps" + backlogMD
	effStep   = "core/skills/ai-dlc/steps/requirements" + backlogMD
	effTag    = "**DEFECT (efficiency).** It costs."
	effRuling = "\"A step with no measured value goes\" (." + "claude/rules/operator-rulings" + backlogMD + ")."
	effFiling = effTag + " " + effRuling + "\nBaseline: s317 lead 3 h\nStep: requirements\nExpected movement: fewer reads\nverify: manual"
	effWhere  = "token-equivalent $ with API $ beside, gap-inclusive; lead 1.2 h, subagents $3.40; 2.1M tokens; "
	effFell   = "Outcome measured: on s319, " + effWhere + "before 10 after 5; " + effScript + "."
	effDnf    = "Outcome measured: on s319, " + effWhere + "before 10 after 12; " + effScript + "; it did not fall, " + effTable + ":5 \"round two\"."
	effLanded = "**LANDED (v1.5.0).**"
	effDrop   = "Dropped, not met: operator 2026-12-29, \"yes, close it\""

	effFellClose = effFiling + "\nVerdict: requirements fell\n" + effFell + "\n\n" + effLanded
	effDnfClose  = effFiling + "\nVerdict: requirements did not fall\n" + effDnf + "\n\n" + effLanded
	effGoneClose = effFiling + "\nVerdict: requirements did not fall\nOutcome measured: on s319, " + effWhere + "before 10 after 12; " + effScript + ".\n\n" +
		"Removal catch search: " + effTable + ":13 \"BL-7 step\"\nRemoval absent: core/gone.txt \"the old step text\"\n" + effLanded

	effTableText = "# Steps\n\n| Step | Failure caught |\n|---|---|\n| round two | F-3, a double payout |\n| round one | none |\n| BL-7 caught row | F-4 |\n\n" +
		"Source: 0123abcd lines 10-20\n\n| Step | Unique catch |\n|---|---|\n| BL-7 step | none |\n| other | no catch |\n"
)

// effFiles puts what the closes cite into the tree.
func effFiles(t *testing.T, w base.World) {
	t.Helper()
	put(t, w, effScript, "x\n")
	put(t, w, effTable, effTableText)
	put(t, w, effStep, "# Requirements\n\nFailure caught: a lost story in s318\nFailure caught: none\n")
	put(t, w, "core/skills/ai-dlc/steps/architecture"+backlogMD, "# A\n")
	put(t, w, "core/skills/ai-dlc/steps/gate-validation"+backlogMD, "# G\n")
	put(t, w, "core/skills/ai-dlc/steps/_gate-procedures"+backlogMD, "# P\n")
	put(t, w, "core/skills/ai-dlc-update/steps/pull"+backlogMD, "# U\n")
}

func effCommit(t *testing.T, w base.World, msg string) {
	t.Helper()
	git(t, w, "add", "-A")
	git(t, w, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", msg)
}

// effRun is a run over the tree's live ledger, judged against the commit origin/main names.
func effRun(t *testing.T, w base.World) *backlogRun {
	t.Helper()
	l, err := backlogLedgerOpen(w, "")
	if err != nil {
		t.Fatal(err)
	}
	return &backlogRun{W: w, L: l, Base: backlogPushBase, Head: strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n"), MergeBase: strings.TrimRight(git(t, w, "merge-base", backlogPushBase, "HEAD"), "\n")}
}

// effCodes are a verdict's findings as `<rule> <label> <code>`.
func effCodes(v backlogVerdict) string {
	var out []string
	for _, f := range v.Findings {
		p := strings.SplitN(f.Text, " ", 3)
		out = append(out, f.Rule+" "+p[0]+" "+strings.TrimSuffix(p[1], ":"))
	}
	return strings.Join(out, ", ")
}

// effWorld is a tree whose live ledger holds one entry for each case: case i is the entry BL-<100+i>, which
// stands for BL-7 in the case's text. The merge-base holds each case's older text.
func effWorld(t *testing.T, cases []effCase) base.World {
	t.Helper()
	w, _, _ := rotWorldToChange(t)
	effFiles(t, w)
	put(t, w, "core/gone.txt", "the old step text\n")
	rows, was, now := "", pre, pre
	for i, c := range cases {
		n := strconv.Itoa(100 + i)
		rows += "| BL-" + n + " step | none |\n"
		if c.was != "" {
			was += entry(n, strings.ReplaceAll(c.was, "BL-7", "BL-"+n))
		}
		now += entry(n, strings.ReplaceAll(c.now, "BL-7", "BL-"+n))
	}
	caught := strings.ReplaceAll(rows, "step | none", "caught row | none")
	put(t, w, effTable, effTableText+rows+"\n| Step | Unique catch |\n|---|---|\n| first | F-9 |\n"+caught)
	put(t, w, ledgerRel, was+entry("1", "open\nverify: manual"))
	effCommit(t, w, "base")
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, "HEAD")
	put(t, w, "core/gone.txt", "new text\n")
	put(t, w, ledgerRel, now)
	effCommit(t, w, "now")
	return w
}

type effCase struct{ name, was, now, want string }

func effSwap(s, old, new string) string {
	if !strings.Contains(s, old) {
		panic("the case changes nothing: " + old)
	}
	return strings.ReplaceAll(s, old, new)
}

// effCases are written entries, each with the one finding it gives ("" for none): beside each refusal stands
// the nearest entry that holds.
func effCases() []effCase {
	fell := func(old, new string) string { return effSwap(effFellClose, old, new) }
	dnf := func(old, new string) string { return effSwap(effDnfClose, old, new) }
	gone := func(old, new string) string { return effSwap(effGoneClose, old, new) }
	drop := effFiling + "\n" + effDrop + "\n\n" + effLanded
	dropped := func(old, new string) string { return effSwap(drop, old, new) }
	filed := func(old, new string) string { return effSwap(effFiling, old, new) }
	noStep := effTag + " " + effRuling + " There is no graph pipeline step.\nverify: manual\n"
	return []effCase{
		// Filing.
		{"a sound filing", "", effFiling, ""},
		{"no baseline", "", filed("Baseline: s317 lead 3 h\n", ""), "E3b F-BASELINE"},
		{"a baseline of sprint 399", "", filed("s317", "s399"), ""},
		{"a baseline of sprint 400", "", filed("s317", "s400"), "E3b F-BASELINE"},
		{"a baseline with four digits", "", filed("s317", "s3170"), "E3b F-BASELINE"},
		{"a baseline with no sprint", "", filed("s317 lead", "lead"), "E3b F-BASELINE"},
		{"no step", "", filed("Step: requirements\n", ""), "E3b F-STEP"},
		{"an unknown step", "", filed("Step: requirements", "Step: requirement"), "E3b F-STEP"},
		{"a step with a capital", "", filed("Step: requirements", "Step: Requirements"), "E3b F-STEP"},
		{"a procedures file is no step", "", filed("Step: requirements", "Step: _gate-procedures"), "E3b F-STEP"},
		{"gate-validation alone is no step", "", filed("Step: requirements", "Step: gate-validation"), "E3b F-STEP"},
		{"gate-validation of a step", "", filed("Step: requirements", "- **Step:** `gate-validation[architecture]`."), ""},
		{"gate-validation of itself", "", filed("Step: requirements", "Step: gate-validation[gate-validation]"), "E3b F-STEP"},
		{"the pre-step", "", filed("Step: requirements", "Step: pre-step"), ""},
		{"a bucket", "", filed("Step: requirements", "Step: pipeline"), ""},
		{"an update step", "", filed("Step: requirements", "Step: pull"), ""},
		{"a step, a no-break space", "", filed("Step: requirements", "Step:\u00a0requirements"), "E3b F-STEP"},
		{"a step, a tab", "", filed("Step: requirements", "Step:\trequirements\tthe step"), ""},
		{"a step in a fence", "", filed("Step: requirements", "```\nStep: requirements\n```"), "E3b F-STEP"},
		{"no expected movement", "", filed("Expected movement: fewer reads\n", ""), "E3b F-MOVEMENT"},
		{"an empty expected movement", "", filed("fewer reads", "\u2014"), "E3b F-MOVEMENT"},
		{"an old filing with no baseline", filed("Baseline: s317 lead 3 h\n", ""), filed("Baseline: s317 lead 3 h\n", ""), ""},
		{"a filing with no pipeline step", "", noStep, ""},
		{"a target in the movement", "", filed("fewer reads", "hours at or below 15 h"), "E3c F-TARGET"},
		{"a target after a tab", "", filed("fewer reads", "hours below\t$15"), "E3c F-TARGET"},
		{"a target in a second movement", "", filed("fewer reads", "fewer reads\nExpected movement: under 3 h"), "E3c F-TARGET"},
		{"a target in the text", "", filed("It costs.", "It costs; target of 30 h."), "E3c F-TARGET"},
		{"no target number", "", filed("It costs.", "No target number: 26 to 29 questions."), ""},
		{"a comparison with no number", "", filed("fewer reads", "below the old hours"), ""},
		{"an old target", filed("fewer reads", "at most 3"), filed("fewer reads", "at most 3"), ""},
		{"a target moved", filed("fewer reads", "at most 3"), filed("fewer reads", "at most 4"), "E3c F-TARGET"},
		{"no ruling", "", filed(effRuling, ""), "E3 F-RULING"},
		{"a ruling, a no-break space", "", filed("no measured", "no\u00a0measured"), "E3 F-RULING"},
		{"a ruling over two lines", "", filed("no measured", "no\n  measured"), ""},
		{"an untagged citer", "", "**DEFECT.** See " + effTable + ".\nverify: manual", "E3 F-UNTAGGED"},
		{"an untagged citer with a reason", "", "**DEFECT.** See " + effTable + ".\nNot an efficiency filing: a wrong count\nverify: manual", ""},
		{"an untagged citer, an empty reason", "", "**DEFECT.** See " + effTable + ".\nNot an efficiency filing: \r\nverify: manual", "E3 F-UNTAGGED"},
		{"a citation in the receipt only", "", "**DEFECT.** Wrong.\nverify: sh test -f " + effTable, ""},
		// The four tags; the same words in bold prose are none.
		{"tag two", "", "**DEFECT, efficiency.** x\nverify: manual", "E3 F-RULING, E3b F-BASELINE, E3b F-STEP, E3b F-MOVEMENT"},
		{"tag three", "", "**NOTE (efficiency).** x\nverify: manual", "E3 F-RULING, E3b F-BASELINE, E3b F-STEP, E3b F-MOVEMENT"},
		{"tag four", "", "**DEFECT. [efficiency rank 3] x** y\nverify: manual", "E3 F-RULING, E3b F-BASELINE, E3b F-STEP, E3b F-MOVEMENT"},
		{"no tag", "", "**Every efficiency (efficiency).** x\nverify: manual", ""},
		{"a tag with capitals", "", "**DEFECT (Efficiency).** x\nverify: manual", ""},
		// Closing.
		{"a sound close", effFiling, effFellClose, ""},
		{"no outcome", effFiling, fell(effFell, "It fell."), "E1 NO-OUTCOME"},
		{"an outcome in a fence", effFiling, fell(effFell, "```\n"+effFell+"\n```"), "E1 NO-OUTCOME"},
		{"dropped by the operator", effFiling, drop, ""},
		{"dropped, br and bold", effFiling, dropped(effDrop, "<br>**Dropped, not met:** operator 2026-12-29, \"yes, close it\"."), ""},
		{"dropped, no words", effFiling, dropped(", \"yes, close it\"", ""), "E1 NO-OUTCOME"},
		{"dropped, empty words", effFiling, dropped("yes, close it", " "), "E1 NO-OUTCOME"},
		{"dropped, words with no closing quote", effFiling, dropped("close it\"", "close it"), "E1 NO-OUTCOME"},
		{"dropped, text after the words", effFiling, dropped("close it\"", "close it\" and it fell"), "E1 NO-OUTCOME"},
		{"dropped, a second quotation", effFiling, dropped("close it\"", "close it\", it fell by \"half\""), "E1 NO-OUTCOME"},
		{"dropped, the template with only the date filled in", effFiling, dropped("yes, close it", "<the operator's words>"), "E1 NO-OUTCOME"},
		{"dropped, a tab", effFiling, dropped("met: operator", "met:\toperator"), "E1 NO-OUTCOME"},
		{"dropped, a carriage return", effFiling, dropped("close it\"", "close it\"\r"), "E1 NO-OUTCOME"},
		{"dropped, no date", effFiling, dropped(" 2026-12-29", ""), "E1 NO-OUTCOME"},
		{"dropped, month 13", effFiling, dropped("2026-12-29", "2026-13-29"), "E1 NO-OUTCOME"},
		{"dropped, day 32", effFiling, dropped("2026-12-29", "2026-12-32"), "E1 NO-OUTCOME"},
		{"dropped by another", effFiling, dropped("met: operator", "met: lead"), "E1 NO-OUTCOME"},
		{"dropped, mid-line", effFiling, dropped("Dropped, not met", "It is Dropped, not met"), "E1 NO-OUTCOME"},
		{"dropped, a no-break space", effFiling, dropped("met: operator", "met:\u00a0operator"), "E1 NO-OUTCOME"},
		{"dropped, in a fence", effFiling, dropped(effDrop, "```\n"+effDrop+"\n```"), "E1 NO-OUTCOME"},
		{"dropped, only in a section after the entry", effFiling, dropped(effDrop+"\n\n"+effLanded, effLanded+"\n## Notes\n"+effDrop), "E1 NO-OUTCOME"},
		{"dropped, beside an outcome that does not hold", effFiling, dropped(effDrop, effDrop+"\n\nOutcome measured: later"), "E1 NO-SPRINT"},
		{"dropped, beside a verdict", effFiling, dropped(effDrop, "Verdict: requirements fell\n"+effDrop), "E1 DROPPED-CLAIMS"},
		{"dropped, beside a removal", effFiling, dropped(effDrop, "Removal absent: core/gone.txt \"the old step text\"\n"+effDrop), "E1 DROPPED-CLAIMS"},
		{"the last outcome counts", effFiling, fell(effFell, effFell+"\n\nOutcome measured: later"), "E1 NO-SPRINT"},
		{"no sprint", effFiling, fell("on s319", "on it"), "E1 NO-SPRINT"},
		{"sprint 400", effFiling, fell("on s319", "on s400"), ""},
		{"sprint in words", effFiling, fell("on s319", "on sprint 399"), ""},
		{"four digits are no sprint", effFiling, fell("on s319", "on s3190"), "E1 NO-SPRINT"},
		{"a sprint in backticks", effFiling, fell("on s319", "on `s319`"), "E1 NO-SPRINT"},
		{"a sprint in a path", effFiling, fell("on s319", "in runs/s319 x"), "E1 NO-SPRINT"},
		{"a sprint beside a path, a no-break space", effFiling, fell("on s319", "in runs/x\u00a0s319"), "E1 NO-SPRINT"},
		{"no step, and where the cost lives", effFiling, fell(effFell, "Outcome measured: no graph pipeline step; the cost lives in the push gate."), ""},
		{"no step, and a sprint after a no-break space", effFiling, fell(effFell, "Outcome measured: no graph pipeline step; the cost lives in runs/x\u00a0s319."), "E1 NO-SPRINT"},
		{"no step, and not where", effFiling, fell(effFell, "Outcome measured: no graph pipeline step; the cost lives in ."), "E1 NO-SPRINT"},
		{"no token basis", effFiling, fell("token-equivalent", "token\u2013equivalent"), "E2 SHAPE"},
		{"no lead figure", effFiling, fell("lead 1.2 h", "lead 12%"), "E2 SHAPE"},
		{"one figure for two seats", effFiling, fell("lead 1.2 h, subagents $3.40", "lead and subagents $3.40"), "E2 SHAPE"},
		{"a seat inside a word", effFiling, fell("lead 1.2 h", "leading 1.2 h"), "E2 SHAPE"},
		{"a seat with a capital", effFiling, fell("lead 1.2 h", "Lead-seat (s319) 1.2 h"), ""},
		{"a figure after a no-break space", effFiling, fell("lead 1.2 h", "lead 1.2\u00a0h"), "E2 SHAPE"},
		{"a letter outside ASCII", effFiling, fell("before 10", "\u0130before 10"), "E2 SHAPE"},
		{"a script that is not there", effFiling, fell(effScript, "tools/gone"+".s"+"h"), "E2 NO-SCRIPT"},
		{"a directory and a name", effFiling, fell(effScript, "`tools/` measure"+".s"+"h"), ""},
		{"a script with a line number", effFiling, fell(effScript, effScript+":1"), "E2 NO-SCRIPT"},
		{"no before and after", effFiling, fell("before 10 after 5", "10, then 5"), "E2 NO-FIGURES"},
		{"two sprints are no pair", effFiling, fell("before 10 after 5", "s319 to s320"), "E2 NO-FIGURES"},
		{"no tokens", effFiling, fell("2.1M tokens", "many tokens"), "E1 NO-TOKENS"},
		{"no step line", effFiling, fell("Step: requirements\n", ""), "E1 NO-STEP-BOUND"},
		{"no verdict", effFiling, fell("Verdict: requirements fell\n", ""), "E1 NO-DIRECTION"},
		{"a verdict with more words", effFiling, fell("requirements fell", "requirements fell a lot"), "E1 NO-DIRECTION"},
		{"a verdict, a carriage return", effFiling, fell("requirements fell", "requirements fell\r"), "E1 NO-DIRECTION"},
		{"a verdict of two steps", effFiling, fell("requirements fell", "`requirements` plus architecture fell."), ""},
		{"a verdict of another step", effFiling, fell("requirements fell", "architecture fell"), "E1 OFF-STEP"},
		{"a verdict with a bucket", effFiling, fell("requirements fell", "requirements plus pipeline fell"), "E1 OFF-STEP"},
		{"a step declared at the close", effSwap(effFiling, "Step: requirements\n", ""), effFellClose, "E1 STEP-AT-CLOSE"},
		{"a step changed at the close", effSwap(effFiling, "Step: requirements\n", "Step: architecture\n"), effFellClose, "E1 STEP-AT-CLOSE"},
		{"fell, and did not fall", effFiling, fell("before 10", "it did not fall; before 10"), "E1 VERDICT-CONFLICT"},
		{"fell, and the figures rose", effFiling, fell("before 10 after 5", "before 5 after 10"), "E1 FELL-ROSE"},
		{"fell, and the figures are equal", effFiling, fell("before 10 after 5", "before 10 after 10.0"), "E1 FELL-ROSE"},
		{"fell, thousands", effFiling, fell("before 10 after 5", "before 1,000 after 999"), ""},
		{"fell, a digit against the word", effFiling, fell("before 10 after 5", "2before 10 after 5"), ""},
		{"fell, one pair of two rose", effFiling, fell("before 10 after 5", "10 h to 5 h, 3 to 4"), "E1 FELL-ROSE"},
		{"fell, every pair falls", effFiling, fell("before 10 after 5", "10 h to 5 h, $4 to $3"), ""},
		{"fell, dates are no pair", effFiling, fell("before 10 after 5", "before it, after it, 2026-01-02 to 2026-01-01"), "E1 NO-VALUE-CITATION"},
		{"fell, no figures and a citation", effFiling, fell("before 10 after 5", "before it, after it, "+effTable+":5 \"round two\""), ""},
		{"did not fall, a citation", effFiling, effDnfClose, ""},
		{"did not fall, no citation", effFiling, dnf(" \"round two\"", ""), "E1 NO-VALUE-CITATION"},
		{"did not fall, a file that is not there", effFiling, dnf(effTable, "docs/analysis/none"+backlogMD), "E1 NO-VALUE-CITATION"},
		{"did not fall, a null row", effFiling, dnf("round two", "round one"), "E1 VALUE-NULL"},
		{"did not fall, a header", effFiling, dnf("round two", "Unique catch"), "E1 VALUE-NULL"},
		{"did not fall, two lines", effFiling, dnf("round two", "round"), "E1 VALUE-NULL"},
		{"did not fall, the rule under a header", effFiling, dnf("\"round two\"", "\"|---|---|\""), "E1 VALUE-NULL"},
		{"did not fall, a step's failure line", effFiling, dnf(effTable+":5 \"round two\"", effStep+":3 \"lost story\""), ""},
		{"did not fall, a step's empty failure line", effFiling, dnf(effTable+":5 \"round two\"", effStep+":4 \"caught: none\""), "E1 VALUE-NULL"},
		// Removal closes.
		{"a removal", effFiling, effGoneClose, ""},
		{"a removal, the text still there", effFiling, gone("the old step text", "new text"), "E1 REMOVAL-PRESENT"},
		{"an old removal whose text came back", gone("the old step text", "new text"), gone("the old step text", "new text"), ""},
		{"a removal line changed, the text still there", effGoneClose, gone("the old step text", "new text"), "E1 REMOVAL-PRESENT"},
		{"a removal of text never there", effFiling, gone("the old step text", "a text nobody wrote"), "E1 REMOVAL-NOT-SEEN"},
		{"a removal in another path", effFiling, gone("core/gone.txt", "core/other.txt"), "E1 REMOVAL-NOT-SEEN"},
		{"a removal with no closing quote", effFiling, gone("step text\"", "step text"), "E1 REMOVAL-NOT-SEEN"},
		{"a removal with no absent line", effFiling, gone("Removal absent: core/gone.txt \"the old step text\"\n", ""), "E1 REMOVAL-NOT-SEEN"},
		{"a removal with no search", effFiling, gone("Removal catch search: "+effTable+":13 \"BL-7 step\"\n", ""), "E1 REMOVAL-TABLE"},
		{"a removal, a table with a catch", effFiling, gone("BL-7 step", "BL-7 caught row"), "E1 REMOVAL-TABLE"},
		{"a removal, a row of another entry", effFiling, gone("BL-7 step", "| other |"), "E1 REMOVAL-TABLE"},
		{"a removal, two citations", effFiling, gone("\"BL-7 step\"", "\"BL-7 step\" "+effTable+":14 \"other\""), "E1 REMOVAL-TABLE"},
		{"a removal, and a catch cited", effFiling, gone("before 10 after 12", "before 10 after 12, "+effTable+":5 \"round two\""), "E1 REMOVED-CAUGHT"},
	}
}

func TestBacklogEffRules(t *testing.T) {
	cases := effCases()
	v := backlogEffRules(effRun(t, effWorld(t, cases)))
	if v.Err != nil {
		t.Fatal(v.Err)
	}
	got := map[string][]string{}
	for _, f := range v.Findings {
		p := strings.SplitN(f.Text, " ", 3)
		got[p[0]] = append(got[p[0]], f.Rule+" "+strings.TrimSuffix(p[1], ":"))
	}
	for i, c := range cases {
		if g := strings.Join(got["BL-"+strconv.Itoa(100+i)], ", "); g != c.want {
			t.Errorf("%s: found %q, want %q", c.name, g, c.want)
		}
	}
}

func TestBacklogEffNullCell(t *testing.T) {
	for cell, want := range map[string]bool{
		"": true, " `none`. ": true, "None": true, "n/a": true, "-": true, "\u2014": true, "0": true, "nothing": true,
		"no catch": true, "0 in s318": true, "none found (three rounds)": true, "none; context": true, "none survived": true,
		"none stopped or prevented": true, "no catch; property: a loss is caught": true, "nothing \u2014 not caught": true,
		"F-3": false, "none but F-3": false, "none at round 1; F-3 at round 2": false, "nonesuch": false,
		"no catch at round 1; round 2 caught a loss": false, "no catch at round 1; round 2 caught nothing": true,
		"none unique; one critical catch": false, "none; no critical or major one": true,
		"\u00a0": false, "n\u00f6ne": false, "none\u2013one blocker": false,
	} {
		if got := backlogEffNullCell(cell); got != want {
			t.Errorf("%q: null %v, want %v", cell, got, want)
		}
	}
}

func TestBacklogEffStepTable(t *testing.T) {
	r, err := backlogEffStepTable(backlogEffStepRows)
	if err != nil || len(r.bucket) != 2 || len(r.notStep) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, bad := range []string{"", "step\ta(b)\n", "bucket\tx\n", "step\ta(b\nbucket\tx\n", "step\ta(b)\nbucket\n", "step\ta(b)\nother\tx\nbucket\ty\n"} {
		if _, err := backlogEffStepTable(bad); err == nil {
			t.Errorf("a table that cannot be used was read: %q", bad)
		}
	}
	if _, err := backlogEffVocabulary(r, []string{"core/skills/ai-dlc/steps/_x" + backlogMD, "core/skills/other/steps/y" + backlogMD}); err == nil {
		t.Error("a vocabulary with no step was accepted")
	}
}

func TestBacklogEffAdded(t *testing.T) {
	es := func(s ...string) (out []backlogEffEntry) {
		for _, x := range s {
			out = append(out, backlogEffEntry{Label: x[:1], Lines: []string{x}})
		}
		return out
	}
	for _, c := range []struct {
		now, was []backlogEffEntry
		want     string
	}{
		{es("a1", "b1"), es("a1"), "[false true]"},
		{es("a2"), es("a1"), "[false]"},
		{es("a2", "a1"), es("a1"), "[true false]"},
		{es("a1", "a1"), es("a1"), "[true true]"},
		{es("a1"), nil, "[true]"},
	} {
		if got := fmt.Sprint(backlogEffAdded(c.now, c.was)); got != c.want {
			t.Errorf("%v over %v: %s, want %s", c.now, c.was, got, c.want)
		}
	}
}

// The live rules where they cannot judge, and over a ledger with nothing to judge.
func TestBacklogEffRulesCannotJudge(t *testing.T) {
	w, _, _ := rotWorldToChange(t)
	effFiles(t, w)
	put(t, w, ledgerRel, pre+entry("1", "open\nverify: manual"))
	effCommit(t, w, "base")
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, "HEAD")
	r := effRun(t, w)
	if v := backlogEffRules(r); v.Err != nil || len(v.Findings) != 0 || len(v.Notes) != 1 {
		t.Fatalf("nothing to refuse: %+v", v)
	}
	r.Reentered = true
	if v := backlogEffRules(r); v.Err != nil || len(v.Notes) != 1 {
		t.Errorf("a run inside a receipt judges too: %+v", v)
	}
	noBase := *r
	noBase.MergeBase = ""
	if v := backlogEffRules(&noBase); v.Err != errBacklogEffNoBase {
		t.Error("no merge-base passed")
	}
	if v, n := backlogEffCloses(&noBase, filepath.Join(w.Root, archiveRel)); v.Err != errBacklogEffNoBase || n != 0 {
		t.Error("no merge-base passed for the archive")
	}
	badBase := *r
	badBase.MergeBase = strings.Repeat("0", 40)
	if v := backlogEffRules(&badBase); v.Err == nil {
		t.Error("a merge-base that cannot be read passed")
	}
	put(t, w, ledgerRel, "# Backlog\n\nprose\n")
	if v := backlogEffRules(effRun(t, w)); v.Err == nil {
		t.Error("a ledger with no entry and no marker passed")
	}
	put(t, w, ledgerRel, "# Backlog\n\n"+BacklogEmptyMarker+"\n")
	if v := backlogEffRules(effRun(t, w)); v.Err != nil || len(v.Findings) != 0 {
		t.Errorf("a ledger declared empty: %+v", v)
	}
	if err := os.RemoveAll(filepath.Join(w.Root, "core/skills")); err != nil {
		t.Fatal(err)
	}
	if v := backlogEffRules(effRun(t, w)); v.Err == nil {
		t.Error("a tree with no step file passed")
	}
}

// An old close naming a script that is gone.
const effOldClose = effTag + "\nOutcome measured: on s311, tools/gone.s" + "h fell\n**LANDED (v1.4.0).**\nverify: manual"

// effArchive judges the archive: was and now are its entries, live the live ledger's at the merge-base.
func effArchive(t *testing.T, live, was, now string) (backlogVerdict, int) {
	t.Helper()
	w, _, _ := rotWorldToChange(t)
	effFiles(t, w)
	open := entry("1", "open\nverify: manual")
	put(t, w, ledgerRel, pre+open+live)
	if was != "" {
		put(t, w, archiveRel, "# Archive\n\n"+was)
	}
	effCommit(t, w, "base")
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, "HEAD")
	put(t, w, ledgerRel, pre+open)
	if now != "" {
		put(t, w, archiveRel, "# Archive\n\n"+now)
	}
	effCommit(t, w, "now")
	return backlogEffCloses(effRun(t, w), filepath.Join(w.Root, archiveRel))
}

func TestBacklogEffCloses(t *testing.T) {
	old, sound := entry("3", effOldClose), entry("7", effFellClose)
	bad := entry("7", effSwap(effFellClose, "before 10 after 5", "before 5 after 10"))
	filed := entry("7", effFiling)
	for _, c := range []struct {
		name, live, was, now string
		judged               int
		want                 string
	}{
		{"no archive", "", "", "", 0, ""},
		{"nothing added; an old close names a script that is gone", "", old, old, 0, ""},
		{"an old close reworded", "", old, strings.Replace(old, "on s311", "on s312", 1), 0, ""},
		{"an untagged entry added", "", old, old + entry("8", "x\nverify: manual\n"+effLanded), 0, ""},
		{"a sound close added", filed, old, old + sound, 1, ""},
		{"a sound close, the first of the archive", filed, "", sound, 1, ""},
		{"an unsound close added", filed, old, old + bad, 1, "E1 BL-7 FELL-ROSE"},
		{"a close whose step was never declared", "", old, old + sound, 1, "E1 BL-7 STEP-AT-CLOSE"},
		{"the old close added now", "", sound, sound + old, 1, "E2 BL-3 SHAPE"},
		{"a second entry of an archived id", filed, sound, sound + bad, 1, "E1 BL-7 FELL-ROSE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v, judged := effArchive(t, c.live, c.was, c.now)
			if v.Err != nil || judged != c.judged || effCodes(v) != c.want {
				t.Errorf("judged %d, found %q, err %v; want %d, %q", judged, effCodes(v), v.Err, c.judged, c.want)
			}
		})
	}
	for name, now := range map[string]string{"emptied": "none left\n", "not text": sound + "\xff\n"} {
		if v, _ := effArchive(t, "", old, now); v.Err == nil {
			t.Errorf("an archive %s was judged", name)
		}
	}
}

func TestBacklogEffArchiveGone(t *testing.T) {
	w, _, _ := rotWorldToChange(t)
	effFiles(t, w)
	put(t, w, ledgerRel, pre+entry("1", "open\nverify: manual"))
	put(t, w, archiveRel, "# Archive\n\n"+entry("3", effOldClose))
	effCommit(t, w, "base")
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, "HEAD")
	if err := os.Remove(filepath.Join(w.Root, archiveRel)); err != nil {
		t.Fatal(err)
	}
	if v, _ := backlogEffCloses(effRun(t, w), filepath.Join(w.Root, archiveRel)); v.Err == nil {
		t.Error("an archive that is gone passed")
	}
}

// A file git does not track is no evidence.
func TestBacklogEffUntracked(t *testing.T) {
	w, _, _ := rotWorldToChange(t)
	effFiles(t, w)
	put(t, w, ledgerRel, pre+entry("7", effFiling))
	effCommit(t, w, "base")
	git(t, w, "update-ref", "refs/remotes/"+backlogPushBase, "HEAD")
	put(t, w, ledgerRel, pre+entry("7", effSwap(effFellClose, "tools/measure", "tools/loose")))
	put(t, w, "tools/loose"+".s"+"h", "x\n")
	if got := effCodes(backlogEffRules(effRun(t, w))); got != "E2 BL-7 NO-SCRIPT" {
		t.Errorf("found %q", got)
	}
}
