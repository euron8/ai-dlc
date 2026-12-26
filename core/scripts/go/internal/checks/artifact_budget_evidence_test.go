package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func (f *artifactBudgetFx) evidence(exit int, log string, texts ...string) {
	f.t.Helper()
	o, e := len(f.c.Stdout()), len(f.c.Stderr())
	res := ArtifactBudgetEvidence(f.w, log)
	errText := f.c.Stderr()[e:]
	artifactBudgetHold(f.t, "evidence", res, exit, f.c.Stdout()[o:]+errText, texts)
	if (exit != 0) != strings.HasPrefix(errText, "FAIL: ") {
		f.t.Errorf("exit %d: stderr %q", exit, errText)
	}
}

func artifactBudgetGateEntry(at, cell string) string {
	s := "## Gate Log: Sprint 7\n"
	if at != "" {
		s += "Timestamp: " + at + "\n"
	}
	if cell == "" {
		return s + "\n| 13 | lead | x |\n"
	}
	return s + "\n| [core] 14 - Update pipeline snapshot | PASS (lead) | " + cell + " |\n"
}

func TestArtifactBudgetEvidenceCell(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	live := record.GatelogPath(f.w)
	rel := strings.TrimPrefix(live, f.w.Root+"/")
	for _, c := range []struct {
		row  string
		exit int
		says string
	}{
		{"| [core] 14 - Update | PASS (lead) | ok pipeline 5076 tok (budget 6000) |", 0, "cites 5076 tok"},
		{"| 14 | lead | PASS 5,076 tok |", 0, "cites 5076 tok"},
		{"|14\u2014x| PASS | 6600 tok |", 0, "cites 6600"},
		{"| 14 | PASS | 6601 tok |", 1, "past the 6600 ceiling"},
		{"| 14 | FAIL | 9000 tok |", 0, "cites 9000"},
		{"| 14 | PASS | 99999999999999999999999 tok |", 1, "past the"},
		{"| 14 | PASS | 9000 tok, then 5000 tok |", 0, "cites 5000"},
		{"| 14 | PASS | 5000 tok, then 9000 tok |", 1, "past the"},
		{"| 14 | PASS | - |", 1, "no budget measurement"},
		{"| 14 | PASS | PASS (exit 0) |", 1, "no budget measurement"},
		{"| 14 | PASS | 5000\u00a0tok |", 1, "no budget measurement"},
		{"| 14 | PASS | \u0665\u0660 tok |", 1, "no budget measurement"},
		{"| 14 | PASS | 5000\ttok |", 0, "cites 5000"},
		{"| 14 | PASS | \xff 5000 tok |", 1, "no text"},
		{"| 14 | PASS | \u00e9 5000 tok |\r", 0, "cites 5000"},
		{"| 14 | PASS | 50\x0000 tok |", 2, "NUL"},
		{"| 140 | PASS | 5000 tok |", 1, "no Check 14 row"},
		{"| [ext:a] 14 | PASS | 5000 tok |", 1, "no Check 14 row"},
		{"|\u00a014 | PASS | 5000 tok |", 1, "turns on the locale"},
	} {
		f.put(rel, "## Gate Log: Sprint 7\n\n"+c.row+"\n")
		f.evidence(c.exit, "", c.says)
	}
	f.c.SetEnv("AI_DLC_BUDGET_PIPELINE_SNAPSHOT_MD", "5000")
	f.put(rel, "| 14 | PASS | 5501 tok |\n")
	f.evidence(1, "", "past the 5500 ceiling")
	f.evidence(2, filepath.Join(f.w.Root, "gone"))
}

func TestArtifactBudgetEvidenceSection(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	rel := strings.TrimPrefix(record.GatelogPath(f.w), f.w.Root+"/")
	const day = "2030-01-01T"
	older, newer := artifactBudgetGateEntry(day+"01:00:00Z", "- none"), artifactBudgetGateEntry(day+"02:00Z", "5000 tok")
	key := func(v string) {
		f.snap("## Pipeline Position\n- " + artifactBudgetGateWord + ": gate-2\n  at " + v + "\n- next: 2031-01-01\n")
	}

	f.put(rel, newer+older)
	f.evidence(0, "", "line 1 (newest", "snapshot key absent")
	f.put(rel, older+newer)
	f.evidence(0, "", "cites 5000")
	f.put(rel, artifactBudgetGateEntry(day+"01:00Z", "5000 tok")+artifactBudgetGateEntry(day+"02:00Z", "-"))
	f.evidence(1, "", "no budget measurement")
	f.put(rel, older+artifactBudgetGateEntry("", "5000 tok"))
	f.evidence(1, "", "carries no ISO timestamp")
	f.put(rel, newer+artifactBudgetGateEntry(day+"02:00:00Z", "5000 tok"))
	f.evidence(1, "", "tie on the newest")

	// The snapshot's own last gate, against the newest entry of the live log.
	f.put(rel, older+newer+artifactBudgetGateEntry(day+"03:00Z", ""))
	for v, exit := range map[string]int{day + "02:00Z": 0, day + "02:00:00Z": 0, "2030-01-01": 0, "2030-01-01 (prior) 2029-01-01": 0, day + "01:00Z": 1, "2029-12-31": 1, day + "03:00Z": 1, "never": 0, "(prior) 2029-01-01": 0} {
		key(v)
		f.evidence(exit, "")
	}
	key(day + "03:00Z")
	f.evidence(1, "", "logged no Check 14 row", "heads line")
	key(day + "01:00Z")
	f.evidence(1, "", "is not a heading timestamp of the newest gate section")
	key("2029-12-31")
	f.put(rel, artifactBudgetGateEntry("2029-12-31T02:00Z", "")+artifactBudgetGateEntry("2029-12-31T01:00Z", "5000 tok")+newer)
	f.evidence(1, "", "logged no Check 14 row", "heads line 1:")
	key(day + "01:00Z")
	other := f.put(f.out("implementation-artifacts/other.md"), older+newer)
	f.evidence(0, other, "not checked: not the live gate log")
	link := filepath.Join(f.w.Root, "log")
	if err := os.Symlink(record.GatelogPath(f.w), link); err != nil {
		t.Fatal(err)
	}
	f.evidence(1, link, "is not a heading timestamp")
	f.evidence(1, f.w.Root+"/./"+rel, "is not a heading timestamp")
	f.put(rel, newer)
	f.evidence(0, "", "!selected section")
}

func TestArtifactBudgetEvidenceWhichLog(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	good, bad := artifactBudgetGateEntry("", "5000 tok"), artifactBudgetGateEntry("", "-")
	f.evidence(1, "", "no gate-log.md found")
	f.put(f.out("a/s6/gate-log.md"), good)
	f.evidence(2, "", "which gate log belongs to the current sprint")
	f.sprint("sprint: 7\nstatus: in-progress\n")
	f.evidence(1, "", "no gate-log.md found")
	f.put(f.out("b/s7/gate-log.md"), bad)
	f.evidence(1, "", "no budget measurement")
	f.put(f.out("b/s7/gate-log.md"), good)
	f.evidence(0, "", "b/s7/gate-log.md")
	f.put(strings.TrimPrefix(record.GatelogPath(f.w), f.w.Root+"/"), bad)
	f.evidence(1, "", "no budget measurement")
	// A log beside the live one takes nothing from it, before it in name order or after.
	f.put(f.out("a/s7/gate-log.md"), bad)
	f.put(f.out("b/s7/gate-log.md"), bad)
	f.put(strings.TrimPrefix(record.GatelogPath(f.w), f.w.Root+"/"), good)
	f.evidence(0, "", "cites 5000")
}

func TestArtifactBudgetEvidenceOlderRow(t *testing.T) {
	basetest.Beside(t)
	f := artifactBudgetWorld(t)
	rel := strings.TrimPrefix(record.GatelogPath(f.w), f.w.Root+"/")
	older, newer := artifactBudgetGateEntry("2030-01-01T01:00Z", "- \u00e9"), artifactBudgetGateEntry("2030-01-01T02:00Z", "5000 tok")
	f.put(rel, older+newer)
	f.evidence(0, "", "cites 5000")
	f.put(rel, strings.Replace(older, "\u00e9", "\xe9", 1)+newer)
	f.evidence(1, "", "line 4 holds bytes that are no text")
	f.put(rel, strings.Replace(older, "Sprint 7", "\xe9", 1)+newer)
	f.evidence(0, "", "cites 5000")
}
