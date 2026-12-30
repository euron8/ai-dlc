package gate

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeStop is one reason a close goes no further. ID is the row it stands under, "" for one that is no row's.
// Fix says what to do; Exit is 1 for something to fix, 2 for something that could not be read, run or written.
type closeStop struct {
	ID, Why, Fix string
	Exit         int
	// Own says that Fix is the whole remedy: running the same close again cannot help.
	Own bool
}

// closeOwedRows is the rows the lead must have recorded PASS or SKIP before the gate closes, in the order they
// ran: the lead's rows but for those close answers itself and the failure row, then every check of the project's
// own that no script answered.
func closeOwedRows(rows []record.GateRunRow, ext []record.GateRunExt) []string {
	var owed []string
	kinds := map[string]string{}
	for _, r := range rows {
		kinds[r.ID] = r.Kind
		if r.Kind == KindLead && !closeAnswers(r.ID) && r.ID != "failure" {
			owed = append(owed, r.ID)
		}
	}
	for _, e := range ext {
		if kinds[e.ID] != KindScript && !contains(owed, e.ID) {
			owed = append(owed, e.ID)
		}
	}
	return owed
}

// closeAnswers says whether close itself answers a row.
func closeAnswers(id string) bool { return id == "12" || id == "14" || id == "15" || id == "26" }

// closeLedgerStops is what the ledger still holds the gate for: a row the lead owes and has not recorded PASS or
// SKIP, any other row that stands at FAIL or is not judged, and a waived row that names no waiver. The rows the
// adjudicator and close itself answer are judged elsewhere.
func closeLedgerStops(run record.GateRun, ledger []record.CheckpointRow) (stops []closeStop) {
	owed := closeOwedRows(run.Rows, run.Ext)
	verdicts := map[string]string{}
	for _, l := range ledger {
		verdicts[l.ID] = l.Verdict
	}
	for _, id := range owed {
		if v := verdicts[id]; v != resPass && v != resSkip {
			stops = append(stops, closeStop{ID: id, Exit: 1, Why: fmt.Sprintf("the lead has not recorded %s PASS or SKIP at this nonce", id)})
		}
	}
	known := map[string]bool{}
	for _, r := range run.Rows {
		known[r.ID] = true
	}
	for _, l := range ledger {
		switch {
		case contains(owed, l.ID) || contains(run.Judgment, l.ID) || closeAnswers(l.ID):
		case !record.CheckpointSettles(l.Verdict):
			stops = append(stops, closeStop{ID: l.ID, Exit: 1, Why: fmt.Sprintf("the ledger holds %s at %q, which settles nothing", l.ID, l.Verdict)})
		case !known[l.ID] && l.Verdict == resWaived && closeWaiverOf(l.Note) == "":
			stops = append(stops, closeStop{ID: l.ID, Exit: 1, Why: fmt.Sprintf("the ledger holds %s as WAIVED and names no waiver", l.ID)})
		}
	}
	return stops
}

// closeWaiverOf is the waiver a WAIVED ledger row stands on: the first of the headers its note names. Spaces alone,
// of any kind, name none.
func closeWaiverOf(note string) string {
	first, _, _ := strings.Cut(note, " ; ")
	if strings.TrimFunc(first, base.IsSpaceEither) == "" {
		return ""
	}
	return trimBlanks(first)
}

// closeWorklistWrong says how a worklist differs from the checks an adjudicator judges at this gate, "" when it
// does not. whole: the gate holds every check of its type; another holds some of them.
func closeWorklistWrong(list []record.LookWorklistRow, judged, escalated []string, whole bool) string {
	var have []string
	for _, r := range list {
		have = append(have, r.Check)
	}
	if missing, extra := closeDiffer(judged, have); len(missing)+len(extra) > 0 {
		return "the worklist differs from the judgment rows of the gate's record in " + strings.Join(append(missing, extra...), ", ")
	}
	missing, extra := closeDiffer(escalated, have)
	if whole {
		extra = append(missing, extra...)
	}
	if len(extra) > 0 {
		return "the worklist differs from the derived escalated set in " + strings.Join(extra, ", ")
	}
	return ""
}

// closeDiffer is what each list holds that the other does not.
func closeDiffer(want, got []string) (missing, extra []string) {
	less := func(a, b []string) (out []string) {
		for _, x := range a {
			if !contains(b, x) {
				out = append(out, x)
			}
		}
		return out
	}
	return less(want, got), less(got, want)
}

// closeRunWrong is why a run of a rule is no pass, with its exit; exit 0 is a pass. A rule that panicked could
// not run, and one that skipped or examined nothing judged nothing.
func closeRunWrong(r ruleRun) (why string, exit int) {
	_, text := r.says()
	n := r.Result.Values["examined"]
	switch {
	case r.Panic != "":
		return "it panicked: " + r.Panic, 2
	case r.Result.Exit == 1:
		return "exit 1: " + text, 1
	case r.Result.Exit != 0:
		return fmt.Sprintf("exit %d: %s", r.Result.Exit, text), 2
	case r.Result.Status != "" || isDigits(n) && allZero(n):
		return "it judged nothing: " + trimBlanks(r.Result.Reason+" "+text), 1
	}
	return "", 0
}

// closeAdjudicated is why the adjudication rule's answer does not let the verdict of this nonce be adopted, with
// its exit; exit 0 lets it.
func closeAdjudicated(r ruleRun, nonce string) (why string, exit int) {
	if why, exit = closeRunWrong(r); exit != 0 {
		return "the adjudication rule did not pass the verdict: " + why, exit
	}
	v := r.Result.Values
	if o := v["outcome"]; o != "pass" && o != "pass-waived" && o != "pass-suppressed" {
		return fmt.Sprintf("the adjudication rule answered %q, which is no pass", o), 2
	}
	if v["nonce"] != nonce {
		return fmt.Sprintf("the verdict judged is of the pass %q, not of %s", v["nonce"], nonce), 1
	}
	return "", 0
}

// closeJudged is what the adjudicator said of one check.
type closeJudged struct {
	Verdict, Evidence, Waiver string
	Covers                    []record.GatelogCover // the SUPPRESSED entries a failure is let through under
}

// closeVerdictRows is the adopted verdict's answer to every judgment row. wrong is why it cannot be adopted:
// outcome is the word the adjudication rule passed it with, covers the SUPPRESSED entries it named by check. A plain FAIL with
// none is not adopted.
func closeVerdictRows(v record.AdjudVerdict, nonce string, judged []string, outcome string, covers map[string][]record.GatelogCover) (rows map[string]closeJudged, wrong string) {
	if !v.GateNonce.Is(nonce) {
		return nil, fmt.Sprintf("the verdict carries the nonce %q, not %s", v.GateNonce.Text, nonce)
	}
	rows = map[string]closeJudged{}
	for _, r := range v.Verdicts {
		j := closeJudged{Verdict: r.Verdict.Text, Evidence: r.Evidence.Text, Waiver: trimBlanks(r.WaiverID.Text), Covers: covers[r.CheckID.Text]}
		switch {
		case r.Verdict.Is(resPass):
		case r.Verdict.Is(resFail) && outcome != "pass" && len(j.Covers) == 0:
			return nil, fmt.Sprintf("the adjudication rule let %s through and names no suppression it stands on", r.CheckID.Text)
		case r.Verdict.Is(resFail) && outcome != "pass":
		case r.Verdict.Is(resFailWaived) && outcome != "pass" && j.Waiver != "":
		default:
			return nil, fmt.Sprintf("the verdict's row %s reads %q under the outcome %s", r.CheckID.Text, r.Verdict.Text, outcome)
		}
		rows[r.CheckID.Text] = j
	}
	for _, id := range judged {
		if _, ok := rows[id]; !ok {
			return nil, "the verdict has no row for " + id
		}
	}
	return rows, ""
}

// closeSoleFail is the checks the adjudicator failed, when that is all that holds the gate: close's one refusal
// is row 26's, the rule blocks this nonce and gives no further reason, every check it names is exactly FAIL in the
// verdict, and the open gate is this one. Otherwise it is nil.
func closeSoleFail(stops []closeStop, r ruleRun, v record.AdjudVerdict, nonce string, open record.CheckpointOpenMark) []string {
	values := r.Result.Values
	if len(stops) != 1 || stops[0].ID != "26" || r.Panic != "" || r.Result.Exit != 1 || values["outcome"] != "blocked" ||
		values["blocking_reason"] != "" || values["nonce"] != nonce || !v.GateNonce.Is(nonce) || open.Nonce != nonce {
		return nil
	}
	failed := map[string]bool{}
	for _, row := range v.Verdicts {
		failed[row.CheckID.Text] = row.Verdict.Is(resFail)
	}
	ids := linesOf(values["blocking"])
	if slices.ContainsFunc(ids, func(id string) bool { return !failed[id] }) {
		return nil
	}
	return ids
}

// closeStopLines is what a close that goes no further prints: every reason and its remedy, a line of its own when
// there is one, and the run's last line.
func closeStopLines(gate, nonce string, stops []closeStop, note string) string {
	var b strings.Builder
	for _, s := range stops {
		why := clip(oneLine(s.Why), 400)
		fmt.Fprintf(&b, "%s%s FAIL examined=- evidence=- %s\n", record.LookGateResult, s.ID, why)
		fmt.Fprintf(&b, "%s%s %s: %s\n", record.LookGateRemedy, s.ID, why, oneLine(s.Fix))
	}
	if note != "" {
		b.WriteString(oneLine(note) + "\n")
	}
	fmt.Fprintf(&b, "%s%s close FAIL nonce=%s pass=0 fail=%d skip=0 pending=0\n", record.LookGateRun, gate, nonce, len(stops))
	return b.String()
}
