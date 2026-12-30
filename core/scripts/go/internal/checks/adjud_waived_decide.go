package checks

import (
	"slices"

	"ai-dlc/internal/record"
)

// AdjudWaivedChecks is the ids of the checks whose failure a waiver lifts, each once, in the verdict's order. An
// id is lifted only when every FAIL_WAIVED row that carries it resolves to a waiver that covers it; of two
// waivers with one key the first counts. An id that is not text, is empty or holds a blank or a control byte is
// never lifted, and neither is one whose word is written with an escape. Only FAIL_WAIVED rows are read: an id that
// also stands on a plain FAIL row is given here for its waived rows alone, and the plain row still fails. Whether
// each waiver's operator citation is genuine is the caller's to settle before it passes the waivers.
func AdjudWaivedChecks(v record.AdjudVerdict, waivers []SuppressWaiverRow) []string {
	sprint, sprintOK := AdjudVerdictSprint(v.GateSeriesID.Text)
	var ids []string
	refused := map[string]bool{}
	for _, r := range v.Verdicts {
		if !r.Verdict.Is(record.AdjudWaived) || !adjudIDWhole(r.CheckID) {
			continue
		}
		id := r.CheckID.Text
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
		if !adjudWordPlain(r.Verdict) || !adjudRowWaived(r, waivers, sprint, sprintOK, v.Catalog.Text) {
			refused[id] = true
		}
	}
	return slices.DeleteFunc(ids, func(id string) bool { return refused[id] })
}

// AdjudWaivedByHeadings is AdjudWaivedChecks where all that is known of the waivers is the headings of OVERRIDDEN entries,
// as `check spawn-ledger` names them.
func AdjudWaivedByHeadings(v record.AdjudVerdict, headings []string) []string {
	waivers := make([]SuppressWaiverRow, 0, len(headings))
	for _, h := range headings {
		waivers = append(waivers, SuppressWaiverRow{Status: suppressOverridden, Key: h})
	}
	return AdjudWaivedChecks(v, waivers)
}

// adjudRowWaived says whether one FAIL_WAIVED row names a waiver that covers it.
func adjudRowWaived(r record.AdjudVerdictRow, waivers []SuppressWaiverRow, sprint string, sprintOK bool, catalog string) bool {
	w, found := AdjudWaiverFind(waivers, r.WaiverID.Text)
	return AdjudWaiverCovers(w, found, AdjudWaiverKey(r.WaiverID.Text), sprint, sprintOK, catalog, r.CheckID.Text)
}

// adjudIDWhole says whether a check id is text that is one word: not empty, with no byte at or under the blank.
func adjudIDWhole(id record.AdjudValue) bool {
	if id.Kind != record.AdjudText || id.Text == "" {
		return false
	}
	for i := 0; i < len(id.Text); i++ {
		if id.Text[i] <= 0x20 {
			return false
		}
	}
	return true
}
