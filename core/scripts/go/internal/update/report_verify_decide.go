package update

import (
	"sort"
	"strings"
	"unicode/utf8"
)

// reportAsk is what a verification is decided from. Regions are normalised (reportNormal), "" for none.
type reportAsk struct {
	Refs               ReportRefs // for the commands the cause names
	Report             string
	Recorded           string // apply mode only: the recorded region for these refs
	Fresh              string
	PreclassifyRefused bool
}

// reportDecide says how the report stands to the fresh region, and why. The order is the rule: a moved ref makes
// every other row incomparable, and a moved stamp every row but the refs.
func reportDecide(a reportAsk) (v ReportVerdict) {
	approved := a.Report
	if a.Recorded != "" {
		approved = a.Recorded
		v.ApprovedFirst = reportDigest(a.Recorded)
	}
	switch {
	case a.Report == "":
		v.Outcome = ReportMissing
	case a.PreclassifyRefused:
		v.Outcome = ReportPreclassifyRefused
	case a.Report != approved && a.Report != a.Fresh:
		v.Outcome = ReportHandEdited
	case approved == a.Fresh:
		v.Outcome = ReportCurrent
	case reportNoted(approved, "_base_ ", "_theirs_ ") != reportNoted(a.Fresh, "_base_ ", "_theirs_ "):
		v.Outcome = ReportUpstreamMoved
	case reportNoted(approved, "_stamp_ ") != reportNoted(a.Fresh, "_stamp_ "):
		v.Outcome = ReportStampMoved
	}
	if v.Outcome != "" {
		return v
	}
	came, went := reportLess(a.Fresh, approved), reportLess(approved, a.Fresh)
	gone := reportHardOnly(went)
	refused := false
	for _, r := range came {
		refused = refused || strings.HasPrefix(r.Text, reportRefusal)
	}
	switch {
	case refused || len(reportHardOnly(came)) > 0:
		v.Outcome = ReportUndecided
		return v
	case len(gone) > 0:
		v.Outcome = ReportBlockersResolved
	case a.Recorded != "":
		v.Outcome = ReportRerendered
	default:
		v.Outcome = ReportUndecided
		return v
	}
	if a.Recorded != "" && !utf8.ValidString(a.Recorded) {
		v.Outcome = ReportTextUnreadable
		return v
	}
	v.ResolvedRows = gone
	for _, r := range came {
		if !reportPlain(reportFolded(r.Text)) {
			v.UnseenRows = append(v.UnseenRows, r)
		}
	}
	v.Unseen = len(v.UnseenRows)
	v.Digest = reportDigest(a.Fresh)
	v.Label = reportLabel(v.Digest)
	return v
}

const reportRefusal = "DETECTOR-REFUSED"

// reportNoted are the lines of a region that open with one of heads.
func reportNoted(region string, heads ...string) string {
	var out []string
	for _, l := range reportLines(region) {
		for _, h := range heads {
			if strings.HasPrefix(l, h) {
				out = append(out, l)
			}
		}
	}
	return strings.Join(out, "\n")
}

// reportLess are the rows of a that b lacks, compared folded, one of each, in byte order of the folded row.
func reportLess(a, b string) []ReportRow {
	have := map[string]bool{}
	for _, l := range reportLines(b) {
		have[reportFolded(l)] = true
	}
	var keys []string
	raw := map[string]string{}
	for _, l := range reportLines(a) {
		if k := reportFolded(l); !have[k] {
			have[k] = true
			keys = append(keys, k)
			raw[k] = l
		}
	}
	sort.Strings(keys)
	var out []ReportRow
	for _, k := range keys {
		out = append(out, reportRowOf(raw[k]))
	}
	return out
}

func reportHardOnly(rows []ReportRow) (out []ReportRow) {
	for _, r := range rows {
		if strings.HasPrefix(r.Text, reportHard) {
			out = append(out, r)
		}
	}
	return out
}

// reportPlain: a folded line that is no finding, so its coming needs no one's approval. Anything not known here is
// a finding.
func reportPlain(l string) bool {
	for _, h := range []string{reportHard, reportRefusal, "**", "<!--", "_base_ ", "_theirs_ ", "_stamp_ "} {
		if strings.HasPrefix(l, h) {
			return true
		}
	}
	if l == "" || l == "none" || l == "0 HARD blockers." || strings.HasSuffix(l, ": none") {
		return true
	}
	status, _, _ := strings.Cut(l, " ")
	name, ok := strings.CutSuffix(status, "-OK")
	return ok && name != "" && name[0] != '-' && strings.Trim(name, "ABCDEFGHIJKLMNOPQRSTUVWXYZ-") == ""
}
