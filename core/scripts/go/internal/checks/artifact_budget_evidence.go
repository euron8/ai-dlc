package checks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// ArtifactBudgetEvidence judges the evidence cell of the newest gate's Check 14 row: it cites a measurement of
// the snapshot, and a row that claims PASS cites one inside the ceiling. gateLog names the log; "" is the live
// one, or, when that is not there, the first gate log of the sprint in progress. Exit 1 names what the log lacks,
// exit 2 what could not be read; either opens its first line on Stderr with FAIL.
func ArtifactBudgetEvidence(w base.World, gateLog string) base.Result {
	refuse := func(lines []string) base.Result {
		fmt.Fprintf(w.Stderr, "FAIL: %s\n", strings.Join(lines, "\n"))
		return base.Result{Exit: 1}
	}
	if err := artifactBudgetRoot(w); err != nil {
		return artifactBudgetBroken(w, err)
	}
	set, err := artifactBudgetSettingsOf(w.Env)
	if err != nil {
		return artifactBudgetBroken(w, err)
	}
	if gateLog == "" {
		if gateLog, err = artifactBudgetGateLog(w); err != nil {
			return artifactBudgetBroken(w, err)
		}
		if gateLog == "" {
			return refuse([]string{"no gate-log.md found under " + base.ShownName(record.OutputDir(w)) + " for the current sprint"})
		}
	}
	data, err := artifactBudgetReadText(w, gateLog)
	if err != nil {
		return artifactBudgetBroken(w, fmt.Errorf("the gate log cannot be read: %w", err))
	}
	name := base.ShownName(strings.TrimPrefix(gateLog, w.Root+"/"))
	sections := record.GatelogSections(data)
	row, why := artifactBudgetPickRow(name, sections)
	if why != nil {
		return refuse(why)
	}
	picked := ""
	if row.Newest != "" {
		key, note, err := artifactBudgetKeyFor(w, gateLog)
		if err != nil {
			return artifactBudgetBroken(w, err)
		}
		if key != "" {
			if why := artifactBudgetCrossCheck(sections, row, key); why != nil {
				return refuse(why)
			}
		}
		picked = fmt.Sprintf("selected section    : line %d (newest heading timestamp %s; snapshot key %s)\n", row.Section.Line, row.Newest, note)
	}
	fmt.Fprintf(w.Stdout, "gate log            : %s\n%slast Check 14 row   : line %d\n\n", name, picked, row.Line)

	ceiling := artifactBudgetCeiling(set.Snapshot, set.Grace)
	cited, past, ok := artifactBudgetCited(row.Text, ceiling)
	if !ok {
		return refuse([]string{"the last Check 14 row cites no budget measurement.",
			"      " + artifactBudgetCut(strconv.Itoa(row.Line)+":"+row.Text, 160), strings.TrimSuffix(artifactBudgetNoCellRemedy, "\n")})
	}
	if past && strings.Contains(row.Text, "PASS") {
		return refuse([]string{fmt.Sprintf("the last Check 14 row claims PASS while citing %s tok, past the %d ceiling (budget %d + %d%% grace).", cited, ceiling, set.Snapshot, set.Grace),
			"      A row cannot cite a breaching measurement and call itself passing."})
	}
	fmt.Fprintf(w.Stdout, "PASS  Check 14 evidence cell cites %s tok (budget %d, ceiling %d).\n", cited, set.Snapshot, ceiling)
	return base.Result{}
}

// artifactBudgetGateLog finds the gate log when the caller names none. The live log is taken when it is there.
// Otherwise a log counts only when the scope rule gives it to the sprint in progress or to no sprint: a closed
// sprint's copy is evidence of nothing. "" is none.
func artifactBudgetGateLog(w base.World) (string, error) {
	live := record.GatelogPath(w)
	st, err := w.FS.Stat(live)
	if err == nil && st.IsRegular {
		return live, nil
	}
	if err != nil && !base.NothingThere(err) {
		return "", err
	}
	files, err := artifactBudgetWalk(w)
	if err != nil {
		return "", err
	}
	var logs []string
	for _, f := range files {
		if !f.Link && artifactBudgetBase(f.Rel) == artifactBudgetBase(live) && strings.HasPrefix(f.Rel, record.OutputName+"/") {
			logs = append(logs, f.Rel)
		}
	}
	scopes, err := derive.Scope(w, w.Root, logs)
	if err != nil {
		return "", fmt.Errorf("which gate log belongs to the current sprint cannot be told: %w", err)
	}
	pick := ""
	for i, s := range scopes {
		if (s == derive.ScopeCurrent || s == derive.ScopeLiving) && (pick == "" || logs[i] < pick) {
			pick = logs[i]
		}
	}
	if pick == "" {
		return "", nil
	}
	return w.Root + "/" + pick, nil
}

// artifactBudgetKeyFor is the snapshot's key for its last gate, asked only of the project's live log, whatever
// name the caller reached it by. Any other log has no snapshot of its own gate. note says what became of it.
func artifactBudgetKeyFor(w base.World, gateLog string) (key, note string, err error) {
	live := record.GatelogPath(w)
	if gateLog != live {
		same, err := w.FS.SameFile(gateLog, live)
		if err != nil && !base.NothingThere(err) {
			return "", "", err
		}
		if !same {
			return "", "not checked: not the live gate log", nil
		}
	}
	data, err := artifactBudgetReadText(w, record.SnapshotPath(w))
	if base.NothingThere(err) {
		return "", "absent", nil
	}
	if err != nil {
		return "", "", err
	}
	if key = artifactBudgetGateKey(record.SnapshotParse(data).Lines); key == "" {
		return "", "absent", nil
	}
	return key, key, nil
}
