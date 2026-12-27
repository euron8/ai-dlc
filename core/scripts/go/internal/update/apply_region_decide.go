package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

const applyByHistory = "the recorded answer quotes the digest"

// applyAnsweredDecision is the row of an answered ask in the pull's decisions.
func applyAnsweredDecision(a ApplyAsk, by string) ApplyDecision {
	d := ApplyDecision{Kind: a.Family, Path: base.ShownName(a.Path), Digest: a.Digest, Decider: "operator", Verdict: "answered", Evidence: base.ShownName(by)}
	if strings.HasPrefix(by, "timed decision ") {
		d.Decider, d.Verdict = "timed", "released"
	}
	return d
}

// applyRegionGone is the asks of the approved region that the region as it renders now does not hold any more.
// Each was decided since, so each needs an answer.
func applyRegionGone(approved, now []KeyAsk) (gone []ApplyAsk) {
	here := map[string]bool{}
	for _, a := range now {
		here[a.Digest] = true
	}
	for _, a := range approved {
		if !here[a.Digest] {
			gone = append(gone, ApplyAsk{Family: a.Family, Path: a.Path, Digest: a.Digest})
		}
	}
	return gone
}

// applyRegionIn is what the approval of the report is judged from.
type applyRegionIn struct {
	Verdict  ReportVerdict
	Asking   int    // how many of the unseen rows ask the operator something
	Answered string // what re-approved the region; "" when nothing did
}

// applyRegionOut: Outcome "" lets the pull go on. Question is set with ApplyReapprovalOwed.
type applyRegionOut struct {
	Outcome   string
	Rows      []ApplyRow
	Decisions []ApplyDecision
	Question  string
}

// applyRegion decides whether the operator's approval covers what the detectors find now.
func applyRegion(in applyRegionIn) (applyRegionOut, error) {
	v, bound := in.Verdict, ""
	if v.ApprovedFirst == "" {
		bound = ". There is no record of what was first approved for this pull, so whether this is that report was not told"
	}
	note := func(code, detail string) applyRegionOut {
		return applyRegionOut{Rows: []ApplyRow{{Kind: ApplyNote, Code: code, Subject: ReportRel, Detail: detail + bound}}}
	}
	if v.Outcome == ReportCurrent {
		return note("report-verified", "the approved report holds what the detectors find now"), nil
	}
	if v.Outcome != ReportBlockersResolved && v.Outcome != ReportRerendered {
		return applyRegionOut{Outcome: ApplyReportMismatch}, nil
	}
	if v.Unseen != len(v.UnseenRows) {
		return applyRegionOut{}, fmt.Errorf("the report's check counts %d finding(s) the approval did not show and names %d", v.Unseen, len(v.UnseenRows))
	}
	if v.Unseen == 0 {
		return note("blockers-resolved", "the region changed since the approval ("+v.Outcome+") and shows no finding the approval did not show, so the approval covers it"), nil
	}
	if !applyDigest(v.Digest) || v.Label == "" {
		return applyRegionOut{}, errors.New("the report's check gave no digest or no label, so no answer could be tied to this region")
	}
	if in.Answered != "" {
		return note("blockers-resolved", fmt.Sprintf("%d finding(s) the approval did not show were approved again: %s", v.Unseen, base.ShownName(in.Answered))), nil
	}
	if in.Asking > 0 {
		return applyRegionOut{Outcome: ApplyReapprovalOwed, Question: fmt.Sprintf(
			"Re-approve the reconcile report for this pull (%s:1)? Its region changed after approval (blockers resolved, or re-rendered), and it now renders %d finding row(s) the approval did not show. Region digest %s.",
			ReportRel, v.Unseen, v.Digest)}, nil
	}
	out := note("reapproval-narrowed", fmt.Sprintf("%d finding(s) the approval did not show ask the operator nothing; each is in the pull's decisions", v.Unseen))
	for _, r := range v.UnseenRows {
		out.Decisions = append(out.Decisions, ApplyDecision{Kind: "unseen-row", Path: base.ShownName(strings.ReplaceAll(r.Text, "\t", " ")), Digest: v.Digest,
			Decider: "script", Verdict: "proceed", Evidence: "rendered after the first-verified region; it asks nothing"})
	}
	return out, nil
}
