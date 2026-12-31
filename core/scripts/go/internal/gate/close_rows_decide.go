package gate

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/record"
)

// closeKindLedger is the kind of a row that only the ledger holds: the gate transition wrote it.
const closeKindLedger = "ledger"

// closeEvidenceVerdict is the evidence of a judged row, as the metrics' reader knows it.
const closeEvidenceVerdict = "verdict.json"

// closeRow is one row as the gate ends with it.
type closeRow struct {
	ID, Kind string
	Entry    string // the project's own entry that defines it; "" for a core check
	answer
	Note     string                // what the lead or the transition recorded beside the ledger's word
	Waiver   string                // of a waived row: the waiver it stands on
	Covers   []record.GatelogCover // of a judged failure let through: the SUPPRESSED entries it stands on
	Repaired bool                  // of row 2t: close answered it, its repaired checks having passed
}

// closeRows is every row of the gate as it ends: the record's rows in their order with the adjudicator's, the
// lead's and close's own answers in place, and each row only the ledger holds, just before the row of its own
// judgment half (its id and an r) or at the end. A lead row nobody recorded stays pending.
func closeRows(run record.GateRun, judged map[string]closeJudged, ledger []record.CheckpointRow) []closeRow {
	entries, said := map[string]string{}, map[string]record.CheckpointRow{}
	for _, e := range run.Ext {
		entries[e.ID] = e.Entry
	}
	for _, l := range ledger {
		said[l.ID] = l
	}
	var rows []closeRow
	for _, r := range run.Rows {
		row := closeRow{ID: r.ID, Kind: r.Kind, Entry: entries[r.ID],
			answer: answer{Result: r.Result, Examined: r.Examined, Evidence: r.Evidence, Message: r.Message}}
		l, recorded := said[r.ID]
		delete(said, r.ID)
		switch {
		case r.ID == checkSuppressions && len(run.Repaired) > 0:
			// The metrics keep the evidence and nothing else of a row, so the checks stand there.
			named := "repaired=" + strings.Join(run.Repaired, ",")
			row.answer, row.Repaired = answer{resPass, "-", named, "answered by this close: every named check passed"}, true
			row.Note = named
		case r.Kind == KindJudgment:
			j := judged[r.ID]
			row.answer = answer{j.Verdict, "-", closeEvidenceVerdict, j.Verdict + ": " + clip(j.Evidence, 300)}
			row.Waiver, row.Covers = j.Waiver, j.Covers
		case closeAnswers(r.ID):
			row.answer = answer{resPass, "-", "-", "answered by this close"}
		case r.Kind == KindLead && recorded:
			row.answer, row.Note = answer{l.Verdict, "-", "-", closeNoted("recorded by the lead", l.Note)}, l.Note
			if row.Entry != "" {
				row.Evidence = "ledger"
			}
		}
		rows = append(rows, row)
	}
	var more []string
	for id := range said {
		more = append(more, id)
	}
	slices.Sort(more)
	for _, id := range more {
		l := said[id]
		row := closeRow{ID: id, Kind: closeKindLedger, answer: answer{l.Verdict, "-", "ledger", l.Note}, Note: l.Note}
		if l.Verdict == resWaived {
			row.Waiver = closeWaiverOf(l.Note)
		}
		at := slices.IndexFunc(rows, func(r closeRow) bool { return r.ID == id+"r" })
		if at < 0 {
			at = len(rows)
		}
		rows = slices.Insert(rows, at, row)
	}
	return rows
}

func closeNoted(text, note string) string {
	if note == "" {
		return text
	}
	return text + ": " + note
}

// closePassLines is what a close that is done prints: every row that was answered, then the count. A waived row
// is counted as waived and never as a pass, and a failed check a suppression covers is counted as the FAIL it is.
func closePassLines(gate, nonce string, rows []closeRow) string {
	var b strings.Builder
	n := map[string]int{}
	for _, r := range rows {
		if r.Result == resPending {
			continue
		}
		n[r.Result]++
		fmt.Fprintf(&b, "%s%s %s examined=%s evidence=%s %s\n", record.LookGateResult, r.ID, r.Result, oneLine(r.Examined), oneLine(r.Evidence), oneLine(r.Message))
	}
	fmt.Fprintf(&b, "%s%s close PASS nonce=%s pass=%d fail=%d skip=%d pending=0 waived=%d\n", record.LookGateRun, gate, nonce,
		n[resPass], n[resFail], n[resSkip], n[resWaived]+n[resFailWaived])
	return b.String()
}

// closeLedgerRow is one ledger row close writes.
type closeLedgerRow struct{ ID, Verdict, Note string }

// closeLedgerWants is the ledger rows close owes and the ledger does not hold yet: its own as PASS, each judged
// row as the adjudicator left it. A judged check that failed and is waived stands as PASS, which every reader of a
// ledger takes as settled, and its note says that it was waived and by what.
func closeLedgerWants(rows []closeRow, ledger []record.CheckpointRow) (want []closeLedgerRow) {
	have := map[string]record.CheckpointRow{}
	for _, l := range ledger {
		have[l.ID] = l
	}
	for _, own := range []bool{true, false} {
		for _, r := range rows {
			if own != (closeAnswers(r.ID) || r.Repaired) || !own && r.Kind != KindJudgment {
				continue
			}
			row := closeLedgerRow{ID: r.ID, Verdict: r.Result}
			if r.Repaired {
				row.Note = r.Note
			}
			if r.Result == resFailWaived {
				row.Verdict, row.Note = resPass, resFailWaived+" "+r.Waiver
			}
			if h := have[r.ID]; h.Verdict != row.Verdict || row.Note != "" && h.Note != row.Note {
				want = append(want, row)
			}
		}
	}
	return want
}
