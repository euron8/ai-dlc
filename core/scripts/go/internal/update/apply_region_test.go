package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyRegion(t *testing.T) {
	basetest.Beside(t)
	digest := strings.Repeat("a", 64)
	open := func(outcome string, unseen int, rows ...string) ReportVerdict {
		v := ReportVerdict{Outcome: outcome, Cause: "why", Digest: digest, Label: "Approve", Unseen: unseen}
		for _, r := range rows {
			v.UnseenRows = append(v.UnseenRows, ReportRow{Text: r})
		}
		return v
	}
	with := func(v ReportVerdict, change func(*ReportVerdict)) ReportVerdict { change(&v); return v }
	for _, c := range []struct {
		name      string
		in        applyRegionIn
		outcome   string // "error" for a refusal
		code      string // of the one row
		decisions int
	}{
		{"what was approved", applyRegionIn{Verdict: ReportVerdict{Outcome: ReportCurrent}}, "", "report-verified", 0},
		{"another report", applyRegionIn{Verdict: ReportVerdict{Outcome: ReportHandEdited, Cause: "why"}}, ApplyReportMismatch, "", 0},
		{"an outcome that is not known", applyRegionIn{Verdict: ReportVerdict{Outcome: "new"}}, ApplyReportMismatch, "", 0},
		{"blockers went and nothing came", applyRegionIn{Verdict: open(ReportBlockersResolved, 0)}, "", "blockers-resolved", 0},
		{"a new row that asks", applyRegionIn{Verdict: open(ReportRerendered, 2, "x", "y"), Asking: 1}, ApplyReapprovalOwed, "", 0},
		{"and it was approved again", applyRegionIn{Verdict: open(ReportRerendered, 2, "x", "y"), Asking: 1, Answered: "history"}, "", "blockers-resolved", 0},
		{"new rows that ask nothing", applyRegionIn{Verdict: open(ReportRerendered, 2, "x\ty", "z")}, "", "reapproval-narrowed", 2},
		{"the count is not that of the rows", applyRegionIn{Verdict: open(ReportRerendered, 2, "x")}, "error", "", 0},
		{"a count of nought beside a row", applyRegionIn{Verdict: open(ReportRerendered, 0, "x")}, "error", "", 0},
		{"no digest", applyRegionIn{Verdict: with(open(ReportRerendered, 1, "x"), func(v *ReportVerdict) { v.Digest = "" }), Answered: "history"}, "error", "", 0},
		{"no label", applyRegionIn{Verdict: with(open(ReportRerendered, 1, "x"), func(v *ReportVerdict) { v.Label = "" }), Answered: "history"}, "error", "", 0},
	} {
		out, err := applyRegion(c.in)
		c.in.Verdict.ApprovedFirst = digest
		if tied, _ := applyRegion(c.in); len(out.Rows) > 0 && (!strings.Contains(out.Rows[0].Detail, "no record of what was first approved") || strings.Contains(tied.Rows[0].Detail, "no record")) {
			t.Errorf("%s: %q, and with a record %q", c.name, out.Rows[0].Detail, tied.Rows[0].Detail)
		}
		got, code := out.Outcome, ""
		if err != nil {
			got = "error"
		}
		if len(out.Rows) > 0 {
			code = out.Rows[0].Code
		}
		if got != c.outcome || code != c.code || len(out.Decisions) != c.decisions || (out.Question != "") != (got == ApplyReapprovalOwed) {
			t.Errorf("%s: %q, a row %q, %d decision(s), asks %q; want %q, %q, %d", c.name, got, code, len(out.Decisions), out.Question, c.outcome, c.code, c.decisions)
		}
		if out.Question != "" && !strings.Contains(out.Question, digest) {
			t.Errorf("%s: the question does not quote the digest: %s", c.name, out.Question)
		}
		for _, d := range out.Decisions {
			if _, err := ApplyDecisionLine(d); err != nil {
				t.Errorf("%s: %+v: %v", c.name, d, err)
			}
		}
	}

	a, b := KeyAsk{Family: "f", Path: "p", Digest: "1"}, KeyAsk{Family: "f", Path: "p", Digest: "2"}
	if got := applyRegionGone([]KeyAsk{a, b}, []KeyAsk{b}); len(got) != 1 || got[0] != (ApplyAsk{Family: "f", Path: "p", Digest: "1"}) {
		t.Errorf("the asks that went: %+v", got)
	}
}

func TestApplyLayerRows(t *testing.T) {
	basetest.Beside(t)
	refs := applyForms{Base: "B", Theirs: "T"}
	rows := func(layers ...ClassifyLayer) string {
		var out []string
		for _, r := range applyLayerRows(layers, refs) {
			line, err := ApplyRowLine(r)
			must(t, err)
			out = append(out, line)
		}
		return strings.Join(out, "\n")
	}
	drift := ClassifyLayer{Status: applyLayerMoved, Entry: "overrides/a.md"}
	gone := ClassifyLayer{Status: applyLayerSuperseded, Entry: "overrides/a.md", Detail: "why"}
	with := func(l ClassifyLayer, change func(*ClassifyLayer)) ClassifyLayer { change(&l); return l }
	hook := func(verdict string) ClassifyLayer {
		return ClassifyLayer{Status: applyLayerHook, Entry: "extensions/h.md", Verdict: verdict}
	}
	for _, c := range []struct {
		name string
		got  string
		want []string // each in the text, in this order; "!" before one that must not be
	}{
		{"a section moved twice is one row", rows(drift, drift), []string{"WORKLIST\toverride-readopt\t", "pull merge B T overrides/a.md", "--theirs T overrides/a.md readopt", "retire", "!\n"}},
		{"superseded", rows(gone), []string{"WORKLIST\toverride-retire\t", "--theirs T overrides/a.md retire", "why", "!\n"}},
		{"moved and superseded", rows(drift, gone), []string{"override-readopt\t", "NOTE\toverride-readopt-subsumed\t", "WORKLIST\toverride-retire\t"}},
		{"kept on purpose", rows(with(gone, func(l *ClassifyLayer) { l.Verdict = ClassifyKeepVerdict; l.ReplacesWith = []string{"K"} })), []string{"NOTE\toverride-adjudicated\t", "!WORKLIST", "!apply readopt-stamp"}},
		{"one anchor of several", rows(with(gone, func(l *ClassifyLayer) { l.RetireAnchor = "x.md#a" })), []string{"remove `x.md#a`", "do not retire", "!readopt-stamp"}},
		{"two keys and then the entry", rows(with(gone, func(l *ClassifyLayer) { l.ReplacesWith = []string{"K1", "K2"} })), []string{"1/3 ATOMIC: write K1", "2/3 ATOMIC: write K2", "3/3 ATOMIC: ", "retire"}},
		{"no verdict yet", rows(hook("")), []string{"WORKLIST\textension-reread\t"}},
		{"still holds", rows(hook(ClassifyKeepVerdict)), []string{"NOTE\textension-adjudicated\t"}},
		{"to retire", rows(hook("retire")), []string{"NOTE\textension-retire\t"}},
		{"against core", rows(hook("contradicts-core")), []string{"NOTE\textension-contradicts-core\t"}},
		{"a verdict that is not known", rows(hook("other")), []string{"NOTE\textension-adjudicated-unrouted\t"}},
		{"a title of core's", rows(ClassifyLayer{Status: applyLayerTitle, Entry: "e.md", Detail: "a\nb"}), []string{"WORKLIST\textension-title-match\te.md\ta b"}},
		{"any other status", rows(ClassifyLayer{Status: "OK", Entry: "e.md"}), []string{"!e.md"}},
	} {
		at := 0
		for _, want := range c.want {
			if not, is := strings.CutPrefix(want, "!"); is {
				if strings.Contains(c.got, not) {
					t.Errorf("%s: holds %q:\n%s", c.name, not, c.got)
				}
				continue
			}
			i := strings.Index(c.got[at:], want)
			if i < 0 {
				t.Errorf("%s: no %q after byte %d:\n%s", c.name, want, at, c.got)
				break
			}
			at += i + len(want)
		}
	}
}
