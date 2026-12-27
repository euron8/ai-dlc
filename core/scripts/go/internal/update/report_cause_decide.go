package update

import (
	"fmt"
	"strings"
)

// The words a verification prints: what is wrong, which rows, and the whole remedy.

const (
	reportDryRun = "\x00" // where reportSay puts the command
	reportAgain  = "Run " + reportDryRun + " again and have the operator approve the report it writes."
)

var reportWhy = map[string]string{
	ReportMissing: "the report has no `reconcile-mechanical` region. Its rows are rendered, never composed. " + reportAgain,
	ReportHandEdited: "the report's region is neither the one first verified for this pull nor what renders now: it was edited by hand, so " +
		"what the operator approved cannot be told from it. Restore the approved report, or " + "run " + reportDryRun + " again and have the operator approve the report it writes.",
	ReportUpstreamMoved: "the region was rendered for another base, another release or another core/ tree, so no other row can be compared. " + reportAgain,
	ReportStampMoved: "the project's stamp changed since this report was rendered: an apply of this range already moved the tree, or the " +
		"stamp was edited by hand. Do not approve this report again. " + reportAgain,
	ReportBlockersResolved: "HARD rows of the approved region no longer render, none is new and the refs are the same: the blockers were " +
		"resolved after the report was rendered. Do NOT render the report again to clear this.",
	ReportRerendered: "the refs are the same and what renders now differs from the region first verified for this pull, with no new HARD row " +
		"and no new refusal.",
	ReportUndecided: "what renders now holds a HARD row or a refusal the approved region lacks, or differs outside the blocking rows. " +
		"Read the rows below, resolve what is new, then: " + reportAgain,
	ReportPreclassifyRefused: "the files were not classified on this run, so the buckets, the worklist and the deletions are unknown, not empty. ",
	ReportTextUnreadable:     "the approved text holds a byte that is not UTF-8 and what renders now differs, so the two cannot be compared for certain. " + reportAside,
	ReportRecordUnreadable:   reportAside,
}

var reportAside = "Move the record `" + reportRecordName + "` out of the project's git directory. " + reportAgain

// reportSay is a text of reportWhy with the dry run of this pull in it. The refs are full commit ids: a dry run takes
// no shorter one.
func reportSay(r ReportRefs, why string) string {
	return strings.ReplaceAll(why, reportDryRun, "`"+NextStep("pull dry-run", r.Base, r.Theirs)+"`")
}

func reportStopCause(r ReportRefs, outcome, what string) string {
	return "  cause: " + outcome + ": " + strings.TrimSuffix(what+". "+reportSay(r, reportWhy[outcome]), " ") + "\n"
}

// reportCause is ReportVerdict.Cause: "" for a report that is current.
func reportCause(a reportAsk, v ReportVerdict) string {
	if v.Outcome == ReportCurrent {
		return ""
	}
	var b strings.Builder
	why := reportWhy[v.Outcome]
	if v.Outcome == ReportPreclassifyRefused {
		why += "Run " + reportRun(a.Refs, ClassifyVerb, "--only", reportBuckets) + ", fix what it reports, then: " + reportAgain
	}
	fmt.Fprintf(&b, "  cause: %s: %s\n", v.Outcome, reportSay(a.Refs, why))
	for _, r := range v.ResolvedRows {
		fmt.Fprintf(&b, "    resolved: %s\n", reportFolded(r.Text))
	}
	if v.Digest != "" {
		for _, r := range v.UnseenRows {
			fmt.Fprintf(&b, "    unseen: %s\n", reportFolded(r.Text))
		}
		fmt.Fprintf(&b, "  re-approval: digest=%s unseen=%d label=\"%s\"\n", v.Digest, v.Unseen, v.Label)
	}
	if v.Outcome == ReportMissing || v.Outcome == ReportPreclassifyRefused {
		return b.String()
	}
	approved, name := a.Report, "the report"
	if a.Recorded != "" && v.Outcome != ReportHandEdited {
		approved, name = a.Recorded, "the region first verified"
	}
	came, went := reportLess(a.Fresh, approved), reportLess(approved, a.Fresh)
	if len(came)+len(went) == 0 {
		fmt.Fprintf(&b, "  %s holds the same rows in another order, spacing or number\n", name)
	}
	reportListed(&b, "only in what renders now", came)
	reportListed(&b, "only in "+name, went)
	return b.String()
}

func reportListed(b *strings.Builder, head string, rows []ReportRow) {
	if len(rows) > 0 {
		fmt.Fprintf(b, "  %s:\n", head)
	}
	for _, r := range rows {
		fmt.Fprintf(b, "    %s\n", r.Text)
	}
}

// reportRun is a printed next step about the pull that r names.
func reportRun(r ReportRefs, verb string, words ...string) string {
	if verb == LedgerReverifyVerb {
		words = append(words, r.Theirs, "--base", r.Base)
	} else {
		words = append(words, "--base", r.Base, "--theirs", r.Theirs)
	}
	return "`" + NextStep(verb, append(words, "--dist", r.Dist)...) + "`"
}
