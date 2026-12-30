package state

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestDeployLogParse(t *testing.T) {
	basetest.Beside(t)
	d := deployLogParse(strings.Join([]string{
		"discharge: st AC1 read NOT-YET-DUE", "discharge: st AC1 read GREEN\r", " - discharge: st AC2 x GREEN", "deferred_ac_discharge: 3",
		"discharge: st AC3 by WAIVED-BY-RULING E-1  ", "discharge: st AC4 old -> new `x` GREEN", "- FAIL literal: x (correct the predicate old -> new, or re-defer)",
		"pre_roll: st AC5 unit=" + deployBlank, "pre_roll: st AC5 unit=u", "discharge: st AC6\tCO-S3-1\tNOT-YET-DUE", "discharge: st AC6 again NOT-YET-DUE", "FAIL literal: ", "discharge: st WAIVED-BY-RULING GREEN",
	}, "\n"), "3")
	if len(d.rows) != 7 || !reflect.DeepEqual(d.loose, []int{3}) || !reflect.DeepEqual(d.skeleton, []int{8}) || !reflect.DeepEqual(d.literals, []string{"x"}) {
		t.Errorf("%+v", d)
	}
	rows := d.latest()
	if len(rows) != 5 || rows[4].verdict != "GREEN" || rows[4].bys != "" || rows[0].verdict != "GREEN" || rows[0].line != 2 || rows[1].bys != "E-1" || !rows[3].carried || rows[3].line != 11 {
		t.Errorf("%+v", rows)
	}
	if g, f, n, w := deployTally(rows); g != 3 || f != 0 || n != 1 || w != 1 {
		t.Error(g, f, n, w)
	}
}

func TestDeployNames(t *testing.T) {
	basetest.Beside(t)
	for l, want := range map[string]bool{"naming AC1": true, "AC10": false, "AC10, AC1.": true, "XAC1": false, "S-AC1": false, "AC1`s": true, "AC1-b": true, "": false, "AC1é": false, "éAC1": false, "\u00a0AC1": false, "AC1\u212a": false, "é AC1 é": true} {
		if deployNames(l, "AC1") != want {
			t.Errorf("%q", l)
		}
	}
}

func TestDeployCovered(t *testing.T) {
	basetest.Beside(t)
	rows := deployLogParse("discharge: st AC1 by WAIVED-BY-RULING E-1\ndischarge: st AC2 x GREEN\ndischarge: st AC1 y GREEN\n", "3").rows
	head := "### Locked-Requirement Coverage\n"
	for text, want := range map[string]int{
		head + "- a: delivered - gate-log:1":                               1,
		head + "- a: delivered - gate-log:2 , 1 and gate-log:01":           2,
		head + "- a: delivered - gate-log:2":                               0,
		head + "- a: undelivered - gate-log:1":                             0,
		head + "- a: delivered x; b deferred gate-log:1":                   0,
		head + "- a: delivered x; b deferred y, delivered gate-log:1":      1,
		"### Deployment\n- delivered gate-log:1":                           0,
		head + "- a\n### Next\n- delivered gate-log:1":                     0,
		head + "- a: delivered gate-log:11":                                0,
		"### Locked-Requirement Coverage \t\r\n- delivered gate-log:1\r\n": 1,
	} {
		if got := deployCovered(text, rows); len(got) != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

// A waiver row that names no entry is a waiver row.
func TestDeployCoveredUnnamed(t *testing.T) {
	basetest.Beside(t)
	for row, want := range map[string]int{"x WAIVED-BY-RULING": 1, "x WAIVED-BY-RULINGx": 1, "WAIVED-BY-RULING E-1": 1, "x GREEN": 0} {
		rows := deployLogParse("discharge: s1 AC1 "+row+"\ndischarge: s1 AC1 x GREEN\n", "3").rows
		if got := deployCovered("### Locked-Requirement Coverage\n- r: delivered gate-log:1\n", rows); len(got) != want {
			t.Errorf("%s: %q", row, got)
		}
	}
}

func TestDeployDischarge(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	log, three := retroStateRel(retroImpl, "gate-log"+".md"), []string{"3"}
	k.want("no gate log", 2, "", DeployDischarge, three, "absent")
	k.put(log, "# Gate Log\n - discharge: st AC1 x\n")
	for _, run := range []func(base.World, []string) base.Result{DeployDischarge, DeployDischargeCheckpoint} {
		if r, out := k.run(run, "3"); r.Exit != 0 || r.Status != "SKIP" || r.Reason != "empty" || out != "SKIP discharge: 0 rows in grammar, 1 unparsed\n" {
			t.Errorf("no row: %+v %s", r, out)
		}
	}
	k.put(log, "pre_roll: st AC1 unit="+deployBlank+"\n")
	k.want("a skeleton and no row", 1, "failed", DeployDischarge, three, "FAIL discharge pre-roll-skeleton - - line=1: ")
	k.put(log, "discharge: st AC1 x FAIL\ndischarge: st AC1 x GREEN\ndischarge: st AC2 x NOT-YET-DUE\n")
	k.want("being worked off", 0, "passed", DeployDischarge, three, "rows=3 distinct=2\nKEY st AC1 GREEN line=2\nKEY st AC2 NOT-YET-DUE line=3\nGREEN=1 FAIL=0 NOT-YET-DUE=1 WAIVED-BY-RULING=0\n")
	k.want("no checkpoint", 1, "failed", DeployDischargeCheckpoint, three, "FAIL discharge checkpoint - - line=0: ", "FAIL discharge not-yet-due st AC2 line=3: ")
	k.put(deployCheckpointRel("3"), "### Locked-Requirement Coverage\n- a: delivered - gate-log:1\n")
	k.put(log, "discharge: st AC1 x WAIVED-BY-RULING E-1\ndischarge: st AC1 x GREEN\ndischarge: st AC2 CO-S3-9 NOT-YET-DUE\ndischarge: st CO-S3-8 x NOT-YET-DUE\n")
	k.want("a delivered clause on a waiver", 1, "failed", DeployDischargeCheckpoint, three, "FAIL discharge delivered-cites-waiver st AC1 line=1: checkpoint line 2 ")
	k.put(deployCheckpointRel("3"), "### Locked-Requirement Coverage\n- a: delivered - gate-log:2\n")
	k.want("carried over", 0, "passed", DeployDischargeCheckpoint, three)

	k.put(log, "discharge: st AC1 x MAYBE\ndischarge: st AC2 a old -> new b GREEN\n- discharge: later\n")
	k.want("bad rows", 1, "failed", DeployDischarge, three, `FAIL discharge verdict st AC1 line=1: verdict "MAYBE"`, "FAIL discharge correction st AC2 line=2: ", "FAIL discharge unparsed - - line=3: ")
	k.put(log, "FAIL literal: a old\ndischarge: st AC2 a old -> new b GREEN\n")
	k.want("a correction of a failed literal", 0, "passed", DeployDischarge, three)

	waive := "discharge: st AC1 x WAIVED-BY-RULING E-1\n"
	k.put(log, waive)
	pending := "docs/escalations/pending" + ".md"
	archive := "docs/escalations/pending-archive" + ".md"
	for _, c := range []struct {
		name, file, text string
		exit             int
		print            string
	}{
		{"no entry", pending, "## [E-10] x\n**Operator authorization:** AC1\n", 1, "FAIL discharge waiver st AC1 line=1: no ## or ### escalation entry headed [E-1]"},
		{"another criterion", pending, "## [E-1] x\n**Operator authorization:** AC10\n", 1, "carries no Operator authorization: line naming AC1\n"},
		{"a heading of another level", pending, "#### [E-1] x\nOperator authorization: AC1\n", 1, "no ## or ### escalation entry headed [E-1]"},
		{"prose", pending, "## [E-1] x\nno Operator authorization: AC1\n", 1, "line naming AC1\n"},
		{"after the entry", pending, "## [E-1] x\n## [E-2]\nOperator authorization: AC1\n", 1, "line naming AC1\n"},
		{"authorized", pending, "## [E-1] x\n**Status:** RESOLVED\n- **Operator authorization:** AC1, AC2\n", 0, "WAIVED-BY-RULING=1"},
		{"authorized below", pending, "## [E-1] x\n**Status:** OVERRIDDEN (Dec 1)\n### words\n> Operator authorization: AC1\n", 0, "WAIVED-BY-RULING=1"},
		{"in the archive", archive, "### [E-1] x\n**Status:** RESOLVED\nOperator authorization: AC1\n", 0, "WAIVED-BY-RULING=1"},
		{"still open", pending, "## [E-1] x\n**Status:** DEFERRAL_REQUEST\n**Operator authorization:** AC1\n", 1, "line naming AC1, and its status is not RESOLVED or OVERRIDDEN"},
		{"still open, another criterion", pending, "## [E-1] x\n**Status:** DEFERRAL_REQUEST\n**Operator authorization:** AC2\n", 1, "carries no Operator authorization: line naming AC1\n"},
	} {
		x := retroNew(t)
		x.put(log, waive)
		x.put(c.file, c.text)
		x.want(c.name, c.exit, map[int]string{0: "passed", 1: "failed"}[c.exit], DeployDischarge, three, c.print)
	}
	k.put(pending, "## [E-1] x\n**Timed decision:** DP-3-1\n")
	k.want("a timed decision that is no decision", 1, "failed", DeployDischarge, three, "no released timed decision; DP-3-1 does not release it", "  timed decision DP-3-1 does not release WAIVE st AC1: ")
	k.put(pending, "## [E-1] x\n\xff\n")
	k.want("a file that is no text", 2, "", DeployDischarge, three, "line 2 holds a NUL or bytes that are not UTF-8 text")
	k.put(pending, "## [E-1] x\n**Status:** RESOLVED\n\u00a0Operator authorization: AC1\n")
	k.want("a line that cannot be told", 2, "", DeployDischarge, three, "line 3 of ", "a blank or a letter outside the plain set")
}

// A released timed decision stands in for the operator's line, and only where there is none.
func TestDeployDischargeReleased(t *testing.T) {
	basetest.Beside(t)
	rows := deployLogParse("discharge: st AC1 x WAIVED-BY-RULING E-1\n", "3").latest()
	for _, c := range []struct {
		text  string
		asks  int
		fails int
	}{
		{"## [E-1]\n**Timed decision:** DP-3-1\n", 1, 0},
		{"## [E-1]\nOperator authorization: AC2\n**Timed decision:** DP-3-1\n", 0, 1},
		{"## [E-1]\nTimed decision: DP-3-1\n", 0, 1},
		{"## [E-1]\n**Status:** HARD_BLOCK\nOperator authorization: AC1\n**Timed decision:** DP-3-1\n", 0, 1},
		{"## [E-1]\n**Status:** DECIDED_AUTONOMOUSLY\n**Timed decision:** DP-3-1\n", 1, 0},
		{"## [E-1]\n**Timed decision:** DP-3-1\n**Timed decision:** DP-3-2\n", 0, 1},
	} {
		v, _, _ := deployWaivers([]string{c.text}, rows)
		asks, released := deployAsks(rows, v), map[deployAsk]bool{}
		for _, a := range asks {
			released[a] = true
		}
		if fails := deployDischargeFails(deployLog{rows: rows}, "3", v, released, false); len(asks) != c.asks || len(fails) != c.fails {
			t.Errorf("%q: %v %q", c.text, asks, fails)
		}
		if fails := deployDischargeFails(deployLog{rows: rows}, "3", v, nil, false); len(fails) != 1 {
			t.Errorf("not released: %q", fails)
		}
	}
	// Only a heading of level 2 or 3 carries a waiver.
	for header, want := range map[string]int{"## [E-1]": 0, "### [E-1]": 0, "#### [E-1]": 1, "# [E-1]": 1} {
		text := header + "\n**Status:** RESOLVED\nOperator authorization: AC1\n"
		v, _, _ := deployWaivers([]string{text}, rows)
		if fails := deployDischargeFails(deployLog{rows: rows}, "3", v, nil, false); len(fails) != want {
			t.Errorf("%s: %q", header, fails)
		}
	}
}

func TestDeployPvc(t *testing.T) {
	basetest.Beside(t)
	k := retroNewToChange(t, basetest.BetweenRuns)
	k.put("a", "1")
	squash := k.commit("sprint")
	k.remote()
	if _, out := k.run(DeployPvc, "3"); strings.Contains(out, "###") {
		t.Errorf("a part of it is printed: %s", out)
	}
	k.want("no merge record", 2, "", DeployPvc, []string{"3"}, deployMergeRel("3")+" is absent; run `scripts/ai-dlc/go/ai-dlc deploy record-merge 3 <pr-number> <pr-head> <squash>` first")
	k.put(deployMergeRel("3"), "7 "+squash+" "+squash+"\n")
	k.want("no other record", 0, "printed", DeployPvc, []string{"3"}, "- smoke record absent", "- Layer-entry audit: not run", "gate log absent", "\nCluster count: 0 (", "all counts 0", "none recorded")
	k.put("b", "1")
	k.commit("fix: b")
	k.git("checkout", "-q", "-b", "side", "HEAD^")
	k.put("c", "1")
	k.commit("fix: c")
	k.git("checkout", "-q", "main")
	k.git("merge", "-q", "--no-ff", "-m", "merged", "side")
	k.git("push", "-q", "origin", "main")
	k.put(deployMergeRel("3"), "7 "+squash+" "+squash+"\n")
	k.put(deploySmokeRel("3"), "one\ntwo\n")
	k.put(retroStateRel(retroImpl, "s3", "layer-entry-audit"+".txt"), "l1\nl2\n")
	k.put(retroStateRel(retroImpl, "gate-log"+".md"), "discharge: st AC1 x GREEN\n")
	k.put(retroStateRel(retroPlanning, "s3", "locked-requirements"+".md"), "- outside\n<!-- LOCKED_REQUIREMENTS -->\ntext\n- LR-1 one\n<!-- END LOCKED_REQUIREMENTS -->\n")
	k.put("docs/escalations/pending"+".md", "**Status:** DEFERRAL_REQUEST\n**Status:** DEFERRAL_REQUESTED\n**Status:** DEFERRAL_REQUEST_2\n**Status:** DEFERRAL_REQUEST (x)\n")
	before := k.git("status", "--porcelain", "--ignored")
	out := k.want("every record", 0, "printed", DeployPvc, []string{"3"}, "### Deployment\n- one\n- two\n- Layer-entry audit: l1 | l2\n- Deferred-AC discharge: rows=1 distinct=1; GREEN 1 / FAIL 0 ",
		" fix: b\n", " fix: c\n", "\nCluster count: 2 (", "DEFERRAL_REQUEST entries: 2\n", "- LR-1 one: <kind>: <delivered|")
	if got := k.git("status", "--porcelain", "--ignored"); got != before {
		t.Errorf("it wrote: %s", got)
	}
	if strings.Count(out, "<<LEAD WRITES") != 4 || strings.Contains(out, "- text") || strings.Contains(out, "- outside") {
		t.Error(out)
	}
	k.put(deployMergeRel("3"), "7 x\n")
	if r, out := k.run(DeployPvc, "3"); r.Exit != 2 || len(r.Printed) != 0 {
		t.Errorf("a broken record: %d %s", r.Exit, out)
	}
	if ok, err := record.HandoffPaused(k.w); ok || err != nil {
		t.Error(ok, err)
	}
}

// A file a verdict rests on that is no text is refused, whatever its lines say.
func TestDeployNoText(t *testing.T) {
	basetest.Beside(t)
	for text, want := range map[string]int{"": 0, "a\u00a0é\n": 0, "a\nb\xff\n": 2, "\x00": 1, "a\n\xe2\x80\nx": 2, "a\xe2\n\x80": 1} {
		if got := retroNoText([]byte(text)); got != want {
			t.Errorf("%q: line %d, want %d", text, got, want)
		}
	}
	log, pending := retroStateRel(retroImpl, "gate-log"+".md"), "docs/escalations/pending"+".md"
	k := retroNew(t)
	k.schema("sprint-status.json")
	dir, err := record.SprintStoriesDir(k.w, 3)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"\xff", "\x00", "é"} {
		exit, outcome := 2, ""
		if bad == "é" {
			exit, outcome = 0, "passed"
		}
		k.put(log, "discharge: st AC1 x GREEN\nnote "+bad+"\n")
		k.want("the gate log", exit, outcome, DeployDischarge, []string{"3"})
		k.put(log, "discharge: st AC1 x WAIVED-BY-RULING E-1\n")
		k.put(pending, "## [E-1] "+bad+"\n**Status:** RESOLVED\nOperator authorization: AC1\n")
		k.want("the escalations", exit, outcome, DeployDischarge, []string{"3"})
		k.put(pending, "## [E-1] x\n**Status:** RESOLVED\nOperator authorization: AC1\n")
		k.put(deployCheckpointRel("3"), "words "+bad+"\n")
		k.want("the checkpoint", exit, outcome, DeployDischargeCheckpoint, []string{"3"})
		k.put(dir+"/story-1.md", "## Deferred ACs\n- **AC1** "+bad+" pre-roll: a\n")
		if outcome != "" {
			outcome = "listed"
		}
		k.want("a story", exit, outcome, DeployPreRoll, []string{"3"})
	}
}

func TestDeployWaivers(t *testing.T) {
	basetest.Beside(t)
	rows := []deployRow{{bys: "E-1"}, {}}
	const line = "**Operator authorization:** AC1"
	const by, dp, done, still = line + "\n", "**Timed decision:** DP-3-", "**Status:** RESOLVED\n", "**Status:** HARD_BLOCK\n"
	counts, open := deployWaiver{found: true, authorized: true, names: []string{line}}, deployWaiver{found: true, authorized: true, open: []string{line}}
	for _, c := range []struct {
		name  string
		texts []string
		want  deployWaiver
	}{
		{"none", []string{"x [E-1]\n" + done + by + "## [E-10]\n" + done + by}, deployWaiver{}},
		{"resolved", []string{"## [E-1]\n" + done + by}, counts},
		{"overridden, the status last", []string{"## [E-1]\n" + still + by + "**Status:** OVERRIDDEN\n"}, counts},
		{"still open", []string{"## [E-1]\n" + still + by}, open},
		{"opened again", []string{"## [E-1]\n" + done + by + still}, open},
		{"suppressed", []string{"## [E-1]\n**Status:** SUPPRESSED\n" + by}, open},
		{"no status", []string{"## [E-1]\n" + by}, open},
		{"two statuses on a line", []string{"## [E-1]\n**Status:** RESOLVED **Status:** HARD_BLOCK\n" + by}, open},
		{"the status in the middle of a line", []string{"## [E-1]\n- **Status:** RESOLVED\n" + by}, open},
		{"resolved in the other file alone", []string{"## [E-1]\n" + still + by, "## [E-1]\n" + done}, open},
		{"resolved in an entry of the same id after it", []string{"## [E-1]\n" + still + by + "## [E-1]\n" + done}, open},
		{"under a smaller heading", []string{"## [E-1] a\n" + done + "### other notes\n" + by}, counts},
		{"under a smaller entry still open", []string{"## [E-1] a\n" + done + "### other\n" + still + by}, open},
		{"under a smaller entry resolved for itself", []string{"## [E-1] a\n" + still + "### other\n" + done + "x\n### notes\n" + by}, open},
		{"under a heading that is no entry", []string{"## [E-1] a\n" + done + "#### other\n" + by}, counts},
		{"another spelling of the label", []string{"## [E-1]\n" + done + "operator_authorization: AC1\n*** Operator Authorization: AC1\n- - Operator authorization: AC1\n"}, deployWaiver{found: true}},
		{"after a smaller heading that took the id over", []string{"## [E-1] outer\n### [E-1] inner\n### other notes\n" + by}, deployWaiver{found: true}},
		{"under it", []string{"## [E-1] outer\n### [E-1] inner\n#### other notes\r\n" + dp + "1\n### x\n" + dp + "2\n"}, deployWaiver{found: true, timed: "DP-3-1"}},
		{"after a greater heading", []string{"### [E-1]\n## x\n" + done + by}, deployWaiver{found: true}},
		{"after an equal heading", []string{"## [E-1]\n## x\n" + done + by}, deployWaiver{found: true}},
		{"a file ends it", []string{"## [E-1]\n", done + by}, deployWaiver{found: true}},
		{"one timed decision, twice", []string{"## [E-1]\n" + dp + "1\n", "## [E-1]\r\n" + dp + "1\r\n"}, deployWaiver{found: true, timed: "DP-3-1"}},
		{"two timed decisions", []string{"## [E-1]\n" + dp + "1\n", "## [E-1]\n" + dp + "2\n"}, deployWaiver{found: true, timed: "DP-3-1", twoTimed: true}},
	} {
		if got, badText, _ := deployWaivers(c.texts, rows); badText != 0 || len(got) != 1 || !reflect.DeepEqual(got["E-1"], c.want) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	const odd = "\u00a0" + by
	if _, badText, badLine := deployWaivers([]string{odd + "## [E-1]\n", "\n## [E-1]\nx\n" + odd + odd}, rows); badText != 2 || badLine != 4 {
		t.Errorf("a blank outside the plain set: text %d line %d", badText, badLine)
	}
}
