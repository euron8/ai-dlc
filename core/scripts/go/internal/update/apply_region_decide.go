package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

const applyKeptWord = "kept"

// applyKeptDecision is the row of a file that the release gives up and that stays. Nothing of the project is lost by that, and
// the row says how to give the file up after all.
func applyKeptDecision(family, at, digest string, unsaved bool) ApplyDecision {
	why := "the release has no such file any more, and this one is not the engine's own copy or git would not remove it"
	if family == applyUnknownFamily {
		why = "it stands where an earlier layout kept core's files, and no release shipped it"
	}
	away := applyAway(at, unsaved)
	if !unsaved && base.ShownName(at) != at { // no row can hold the command
		away = "delete it by hand, by the name shown"
	}
	return ApplyDecision{Kind: family, Path: base.ShownName(at), Digest: digest, Decider: "script", Verdict: applyKeptWord,
		Evidence: "kept, and unused by the release: " + why + ". If it is to go after all: " + away}
}

// applyKeptDigests is the digest of each such row in the decisions file.
func applyKeptDigests(record []byte) map[string]bool {
	out := map[string]bool{}
	for _, l := range strings.Split(string(record), "\n") {
		if d, ok := ApplyDecisionParse(l); ok && d.Verdict == applyKeptWord {
			out[d.Digest] = true
		}
	}
	return out
}

// applyRegionOut: Outcome "" lets the pull go on.
type applyRegionOut struct {
	Outcome   string
	Rows      []ApplyRow
	Decisions []ApplyDecision
}

// applyRegion decides whether what the detectors find now is of the report that was approved. A finding that came since stops nothing: it is a decision.
func applyRegion(v ReportVerdict) (applyRegionOut, error) {
	bound := ""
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
	if !applyDigest(v.Digest) {
		return applyRegionOut{}, errors.New("the report's check gave no digest, so no decision could be tied to this region")
	}
	out := note("reapproval-narrowed", fmt.Sprintf("%d finding(s) that the approval did not show; each is in the pull's decisions", v.Unseen))
	for _, r := range v.UnseenRows {
		out.Decisions = append(out.Decisions, ApplyDecision{Kind: "unseen-row", Path: base.ShownName(strings.ReplaceAll(r.Text, "\t", " ")), Digest: v.Digest,
			Decider: "script", Verdict: "proceed", Evidence: "rendered after the first-verified region; the pull took it without asking"})
	}
	return out, nil
}
