package gate

import (
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// transitionSeries is the gate-3 series ids of one story: the opening every one of them has, and "" when the
// index holds no letter or digit to name it by.
func transitionSeries(index, sprint string) string {
	slug := []byte(strings.TrimRight(index, "._-"))
	if len(slug) == 0 {
		return ""
	}
	for i, c := range slug {
		switch {
		case c >= 'A' && c <= 'Z':
			slug[i] = c + 'a' - 'A'
		case c == '.' || c == '-':
			slug[i] = 'x'
		}
	}
	return "implementation-story" + string(slug) + "-s" + sprint + "-"
}

var transitionStoryless = regexp.MustCompile(`\Aimplementation-s([0-9]+)-[0-9]{8}T[0-9]{6}Z\z`)

// transitionLiveVerdict is the nonce of the newest verdict of the story's gate 3, else of the newest gate 3 of
// the sprint that names no story: storyless then. "" with neither.
func transitionLiveVerdict(files []record.AdjudVerdict, index, sprint string) (nonce string, storyless bool) {
	own, open := "", ""
	series := transitionSeries(index, sprint)
	for _, v := range files {
		if v.GateSeriesID.Kind != record.AdjudText {
			continue
		}
		id := v.GateSeriesID.Text
		if series != "" && strings.HasPrefix(id, series) {
			own = max(own, v.Stem)
		}
		if m := transitionStoryless.FindStringSubmatch(id); m != nil && m[1] == sprint {
			open = max(open, v.Stem)
		}
	}
	if own != "" {
		return own, false
	}
	return open, open != ""
}

// transitionVerdictOf is a ledger's verdict of one check, "" when it holds none.
func transitionVerdictOf(rows []record.CheckpointRow, id string) string {
	for _, r := range rows {
		if r.ID == id {
			return r.Verdict
		}
	}
	return ""
}

// transitionRecorded opens the gate-log line a gate 3 writes when escalation entries name every violation of
// check 22, and close reads it in the plan. transitionRecordedOld opens the same line in a plan that the shell
// program wrote: a story that is between its gate 3 and its close carries one.
const (
	transitionRecorded    = "Check 22 RECORDED"
	transitionRecordedOld = "Check 22 exit 4"
)

// transitionWaivers says whether a gate-3 plan recorded violations that entries name, and which headings.
func transitionWaivers(p record.GatePlan) (recorded bool, headings []string) {
	for _, l := range p.All(record.LookPlanGateLog) {
		recorded = recorded || strings.HasPrefix(l, transitionRecorded) || strings.HasPrefix(l, transitionRecordedOld)
	}
	for _, l := range p.All(record.GatePlanWaiver) {
		recorded = true
		l = strings.TrimRight(l, transitionSpaces)
		if i := strings.LastIndex(l, transitionDigest); i >= 0 && transitionHex.MatchString(l[i+len(transitionDigest):]) {
			l = l[:i]
		}
		headings = append(headings, l)
	}
	return recorded, headings
}

// transitionWaived is "" when a verdict waives check 22 by a heading gate 3 recorded: its one row for 22r, or for
// 22 in a verdict that has no 22r. Otherwise it is why not. What waives a row is the adjudication's rule; close adds that
// there is one row and that its waiver_id is, letter for letter, a heading of this gate 3.
func transitionWaived(v record.AdjudVerdict, headings []string) string {
	var rows []record.AdjudVerdictRow
	for _, id := range []string{"22r", checkSpawnLedger} {
		for _, r := range v.Verdicts {
			if r.CheckID.Is(id) {
				rows = append(rows, r)
			}
		}
		if len(rows) > 0 {
			break
		}
	}
	if len(rows) != 1 {
		return "it does not hold one row for check 22r"
	}
	heading := strings.TrimRight(rows[0].WaiverID.Text, transitionSpaces)
	switch {
	case !rows[0].Verdict.Is(record.AdjudWaived):
		return "its check 22r reads '" + oneLine(rows[0].Verdict.Text) + "', not " + record.AdjudWaived
	case rows[0].WaiverID.Kind != record.AdjudText || heading == "":
		return "its check 22r names no waiver_id"
	case !slices.Contains(headings, heading):
		return "the waiver_id of its check 22r, '" + oneLine(heading) + "', is no heading gate 3 recorded as naming the violations"
	case !slices.Contains(checks.AdjudWaivedByHeadings(v, headings), rows[0].CheckID.Text):
		return "its check 22r is not waived by the adjudication's own rule: " + record.AdjudWaived + " must stand there without an escape, and the waiver_id must name the sprint of the verdict's gate_series_id, '" + oneLine(v.GateSeriesID.Text) + "'"
	}
	return ""
}
