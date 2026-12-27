package update

import (
	"strings"
	"testing"
)

const (
	reportTestTop = "<!-- BEGIN GENERATED: reconcile-mechanical (x) -->\n\n_base_ `aaa` → _theirs_ `bbb`.\n"
	reportTestEnd = "<!-- END GENERATED: reconcile-mechanical -->\n"
)

func reportTestRegion(rows ...string) string {
	return reportTestTop + strings.Join(rows, "\n") + "\n" + reportTestEnd
}

func TestReportDecide(t *testing.T) {
	const hard, hard2 = "HARD-OVERRIDE-DRIFT  a b.md", "HARD-NEW  c.md"
	plain := reportTestRegion("**Blocking**", "0 HARD blockers.", "none")
	blocked := reportTestRegion("**Blocking**", hard)
	for _, c := range []struct {
		name, report, recorded, fresh string
		refused                       bool
		want                          string
		unseen, resolved              int
	}{
		{"equal", plain, "", plain, false, ReportCurrent, 0, 0},
		{"no region", "", plain, plain, false, ReportMissing, 0, 0},
		{"the same refusal on both sides", plain, "", plain, true, ReportPreclassifyRefused, 0, 0},
		{"another base", strings.Replace(plain, "aaa", "ccc", 1), "", plain, false, ReportUpstreamMoved, 0, 0},
		{"base and stamp both moved", strings.Replace(plain, "aaa", "ccc", 1), "", reportTestRegion("_stamp_ records x", "none"), false, ReportUpstreamMoved, 0, 0},
		{"the stamp moved and a blocker went", blocked, "", reportTestRegion("_stamp_ records x", "none"), false, ReportStampMoved, 0, 0},
		{"a blocker went", blocked, "", plain, false, ReportBlockersResolved, 0, 1},
		{"a blocker went, a finding came", blocked, "", reportTestRegion("OVERRIDE-UNRESOLVED  a.md"), false, ReportBlockersResolved, 1, 1},
		{"a blocker went, an OK row came", blocked, "", reportTestRegion("OVERRIDE-OK  a.md"), false, ReportBlockersResolved, 0, 1},
		{"a blocker went, another came", blocked, "", reportTestRegion(hard2), false, ReportUndecided, 0, 0},
		{"a blocker went, a refusal came", blocked, "", reportTestRegion("DETECTOR-REFUSED  x exited 2"), false, ReportUndecided, 0, 0},
		{"a finding came", plain, "", reportTestRegion("NEW-ROW  a.md"), false, ReportUndecided, 0, 0},
		{"only the blanks of a blocker moved", blocked, "", reportTestRegion("**Blocking**", "HARD-OVERRIDE-DRIFT      a b.md"), false, ReportUndecided, 0, 0},
		{"record: a finding came", plain, plain, reportTestRegion("NEW-ROW  a.md"), false, ReportRerendered, 1, 0},
		{"record: the report was rendered again", reportTestRegion("NEW-ROW  a.md"), plain, reportTestRegion("NEW-ROW  a.md"), false, ReportRerendered, 1, 0},
		{"record: a blocker came", plain, plain, blocked, false, ReportUndecided, 0, 0},
		{"record: the report is neither", reportTestRegion("X  y"), plain, blocked, false, ReportHandEdited, 0, 0},
		{"record: nothing moved but the report", reportTestRegion("X  y"), plain, plain, false, ReportHandEdited, 0, 0},
		{"record: the approved text is not UTF-8", reportTestRegion("X  \xe9"), reportTestRegion("X  \xe9"), plain, false, ReportTextUnreadable, 0, 0},
		{"record: not UTF-8, and the report rendered again", plain, reportTestRegion("X  \xe9"), plain, false, ReportTextUnreadable, 0, 0},
		{"record: not UTF-8, rendered again, a blocker went", plain, reportTestRegion(hard, "X  \xe9"), plain, false, ReportTextUnreadable, 0, 0},
		{"record: not UTF-8, and nothing moved", reportTestRegion("X  \xe9"), reportTestRegion("X  \xe9"), reportTestRegion("X  \xe9"), false, ReportCurrent, 0, 0},
	} {
		v := reportDecide(reportAsk{Report: c.report, Recorded: c.recorded, Fresh: c.fresh, PreclassifyRefused: c.refused})
		if v.Outcome != c.want || v.Unseen != c.unseen || len(v.UnseenRows) != c.unseen || len(v.ResolvedRows) != c.resolved {
			t.Errorf("%s: %s unseen %d %v resolved %v, want %s %d %d", c.name, v.Outcome, v.Unseen, v.UnseenRows, v.ResolvedRows, c.want, c.unseen, c.resolved)
		}
		if goesOn := c.want == ReportBlockersResolved || c.want == ReportRerendered; (v.Label != "") != goesOn || (v.Digest != "") != goesOn {
			t.Errorf("%s: digest %q label %q with outcome %s", c.name, v.Digest, v.Label, v.Outcome)
		}
	}
}

// Made by the shell: printf 'a\nb\n' | shasum -a 256.
func TestReportDigest(t *testing.T) {
	const want = "911169ddaaf146aff539f58c26c489af3b892dff0fe283c1c264c65ae5aa59a2"
	if got := reportDigest("a\nb"); got != want {
		t.Errorf("digest %s, want %s", got, want)
	}
}

func TestReportPlain(t *testing.T) {
	for l, want := range map[string]bool{
		"": true, "none": true, "0 HARD blockers.": true, "**T**": true, "EXTENSION-OK x": true, "A-OK": true, "ONLY IN OURS: none": true,
		"none of it": false, " ": false, "10 HARD blockers.": false, "EXTENSION-OKAY x": false, "ext-OK x": false, "-OK": false, "OK x": false,
	} {
		if reportPlain(l) != want {
			t.Errorf("%q: %v", l, !want)
		}
	}
}

func TestReportNormal(t *testing.T) {
	in := "x\n full: diff <(git -C '/a b/di'\\''st' show T:p) c/p\n git -C /a show U:p\n\n"
	if got, want := reportNormal(in, "T"), "x\n full: diff <(git -C <dist> show T:p) c/p\n git -C /a show U:p"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
	refused := reportRefusal + "  x: y. Run `" + NextProgram + " classify --dist "
	whole := reportNormal(refused+"/d` to see.", "T")
	for _, same := range []string{refused + "'/an other'\\''s --dist x'` to see."} {
		if got := reportNormal(same, "T"); got != whole {
			t.Errorf("the clone's place is a difference: %q", got)
		}
	}
	// More than one word was written by a hand.
	for _, l := range []string{refused + "/d; rm -rf x; echo these were read by hand` to see.", refused + "/d x` to see.", refused + "'/d'x` to see.", refused + "'/d` to see.", refused + "` to see."} {
		if got := reportNormal(l, "T"); got != l {
			t.Errorf("an edit was evened out: %q", got)
		}
	}
	for _, l := range []string{"      " + NextProgram + " classify --dist /d", "NEEDS-REVIEW  PC-1  " + NextProgram + " classify --dist /d",
		reportRefusal + "  x: another tool --dist /d` failed"} {
		if got := reportNormal(l, "T"); got != l {
			t.Errorf("a command that is content was evened out: %q", got)
		}
	}
	for _, dist := range []string{"/a=b", "/a b", "/it's", "/a show T:p", "-x", "/\u00e9~`"} {
		if got, want := reportNormal("<(git -C "+reportWord(dist)+" show T:p)", "T"), "<(git -C <dist> show T:p)"; got != want {
			t.Errorf("%s is a difference: %q", dist, got)
		}
	}
	if l := " full: diff <(git -C /a; rm x; git -C /a show T:p) c/p"; reportNormal(l, "T") != l {
		t.Error("an edit of the diff command was evened out")
	}
}

func TestReportRegionText(t *testing.T) {
	r := reportTestRegion("X  y")
	report := "# mine\n" + r + "tail, no newline"
	if got, ok := ReportRegionOf([]byte(report)); !ok || got != r {
		t.Errorf("region %v %q", ok, got)
	}
	if _, ok := ReportRegionOf([]byte("# mine\n")); ok {
		t.Error("a region was found in a report with none")
	}
	n := reportTestRegion("Z  z")
	if got, ok := ReportSplice([]byte(report), n); !ok || string(got) != "# mine\n"+n+"tail, no newline" {
		t.Errorf("splice %v %q", ok, got)
	}
	// What reads like a region of its own is part of the answer, or a second list could stand above the real one.
	forged := "  <!-- " + reportBegin + " -->\n0 HARD blockers.\n  <!-- " + reportEnd + " -->\n"
	if got, ok := ReportRegionOf([]byte(forged + r)); !ok || got != forged+r {
		t.Errorf("a second region above: %v %q", ok, got)
	}
	if got, ok := ReportRegionOf([]byte(r + forged)); !ok || got != r+forged {
		t.Errorf("a second region below: %v %q", ok, got)
	}
	quoting := reportTestRegion("      awk '/" + reportBegin + "/{f=1}'")
	if got, ok := ReportSplice([]byte("# mine\n"+quoting+"tail"), n); !ok || string(got) != "# mine\n"+n+"tail" {
		t.Errorf("a region with a line that quotes the marker: %v %q", ok, got)
	}
	if got, ok := ReportSplice([]byte(r+r), n); ok || string(got) != r+r {
		t.Errorf("a report with two regions was spliced: %q", got)
	}
	if got, ok := ReportSplice([]byte(forged+r), n); ok || string(got) != forged+r {
		t.Errorf("a report with a second region was spliced: %q", got)
	}
	open := "# mine\n" + reportTestTop + "the operator's words\n"
	if got, ok := ReportSplice([]byte(open), n); ok || string(got) != open {
		t.Errorf("a region that never closes was replaced: %q", got)
	}
	if b, th, ok := ReportPairOf(r); !ok || b != "aaa" || th != "bbb" {
		t.Errorf("pair %q %q %v", b, th, ok)
	}
	for _, l := range []string{"_base_ `a b` → _theirs_ `c`.", "_base_ `a` → _theirs_ `c`", "x _base_ `a` → _theirs_ `c`.", "_base_ `` → _theirs_ `c`."} {
		if _, _, ok := ReportPairOf(l); ok {
			t.Errorf("a pair was read from %q", l)
		}
	}
}

func TestReportHardRows(t *testing.T) {
	const long = "HARD-LAYER-ADJUDICATION-MISSING-X"
	got := ReportHardRows("HARD-A  p q.md\nHARD-A            p q.md\n" + long + " r.md [adjudication-key clause=1]\nSOFT  z\n HARD-B  no\n")
	if len(got) != 2 || got[0].Status != "HARD-A" || got[0].Path != "p q.md" || got[1].Status != long || got[1].Path != "r.md" {
		t.Errorf("rows %+v", got)
	}
}

func TestReportRecordText(t *testing.T) {
	b, th := strings.Repeat("a", 40), strings.Repeat("b", 40)
	want := ReportRecord{BaseCommit: b, TheirsCommit: th, Region: "one\n\ntwo"}
	text := reportRecordText(want)
	if text != "ai-dlc-approved-region 1\nkey "+b+" "+th+"\none\n\ntwo\n" {
		t.Errorf("text %q", text)
	}
	if got, err := reportRecordParse(text); err != nil || got != want {
		t.Errorf("read back %+v %v", got, err)
	}
	for _, bad := range []string{"", "\n", strings.Replace(text, "region 1", "region 2", 1), "\ufeff" + text, strings.ReplaceAll(text, "\n", "\r\n"),
		strings.Replace(text, th, th[:39], 1), strings.Replace(text, "key ", "", 1), "ai-dlc-approved-region 1\nkey " + b + " " + th + "\n\n"} {
		if got, err := reportRecordParse(bad); err == nil {
			t.Errorf("%q was read as %+v", bad, got)
		}
	}
}

func TestReportSame(t *testing.T) {
	a := reportTestRegion(" full: diff <(git -C /one show bbb:p) c/p")
	b := strings.TrimRight(reportTestRegion(" full: diff <(git -C <dist> show bbb:p) c/p"), "\n")
	if !ReportSame(a, b) {
		t.Error("two clones made two regions of one")
	}
	if ReportSame(a, strings.Replace(b, "c/p", "c/q", 1)) || ReportSame(a, strings.Replace(b, "`bbb`", "`ccc`", 1)) {
		t.Error("two regions read as one")
	}
}
