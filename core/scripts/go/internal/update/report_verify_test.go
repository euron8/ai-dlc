package update

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// reportMade is an installed project with two commits and a linked worktree at the second (tree).
var reportMade = basetest.Prepare(func(m *basetest.Making) error {
	w := m.World
	for _, msg := range []string{"one", "two"} {
		gitMade(w, w.Root, "commit", "-q", "--allow-empty", "-m", msg)
	}
	gitMade(w, w.Root, "worktree", "add", "-q", "--detach", m.Place("tree"))
	return nil
}, basetest.Installed())

// reportWorld is a project whose repository is also the release's, with two commits; tree is its linked worktree.
func reportWorld(t *testing.T) (w base.World, r ReportRefs, dir, tree string) {
	t.Helper()
	w, _, places := reportMade.Copy(t)
	id := func(rev string) string { return git(t, w, w.Root, "rev-parse", rev) }
	r = ReportRefs{Dist: w.Root, Base: id("HEAD~1"), Theirs: id("HEAD")}
	return w, r, filepath.Join(w.Root, ".git"), places["tree"]
}

// The life of a record, one state after the other in one project.
func TestReportVerifyRecord(t *testing.T) {
	basetest.Beside(t)
	w, r, dir, _ := reportWorld(t)
	report := filepath.Join(w.Root, "report.md")
	at, mark := filepath.Join(dir, reportRecordName), filepath.Join(dir, reportMarkName)
	one, two, blocked := reportTestRegion("A  a"), reportTestRegion("B  b"), reportTestRegion("HARD-A  a")
	verify := func(step, inReport, fresh string, driver bool, want, wantRecord string) ReportVerdict {
		t.Helper()
		must(t, os.WriteFile(report, []byte("# r\n"+inReport), 0o644))
		v, err := ReportVerify(w, r, ReportVerifyOptions{Report: report, PullRecord: driver, Fresh: &ReportRegion{Text: fresh}})
		if v.Outcome != want || v.Record != wantRecord || err != nil {
			t.Errorf("%s: %s, record %q, %v; want %s, %q", step, v.Outcome, v.Record, err, want, wantRecord)
		}
		return v
	}
	holds := func(step, region string, driver bool) {
		t.Helper()
		rec, found, err := ReportRecordRead(w)
		if err != nil || !found || !ReportSame(rec.Region, region) || rec.BaseCommit != r.Base || rec.TheirsCommit != r.Theirs || rec.ByDriver != driver {
			t.Errorf("%s: record %+v found %v, %v", step, rec, found, err)
		}
	}
	if _, found, err := ReportRecordRead(w); found || err != nil {
		t.Errorf("no record yet: %v %v", found, err)
	}
	verify("a report that differs leaves no record", one, two, false, ReportUndecided, "")
	if _, found, _ := ReportRecordRead(w); found {
		t.Error("a report that is not current was recorded")
	}
	verify("the first one is kept", one, one, false, ReportCurrent, ReportRecordWritten)
	holds("the first one", one, false)
	verify("a second does not replace it", two, two, false, ReportCurrent, ReportRecordKept)
	holds("after the second", one, false)
	verify("the driver replaces one it did not write", two, two, true, ReportCurrent, ReportRecordWritten)
	holds("the driver's", two, true)
	verify("the driver keeps its own", one, one, true, ReportCurrent, ReportRecordKept)
	holds("the driver's own", two, true)

	text, err := os.ReadFile(at)
	must(t, err)
	must(t, os.WriteFile(at, []byte(strings.Replace(string(text), "B  b", "C  c", 1)), 0o600))
	holds("a record changed after the driver wrote it", reportTestRegion("C  c"), false)

	other := r
	other.Base = r.Theirs
	must(t, os.WriteFile(report, []byte(one), 0o644))
	if v, err := ReportVerify(w, other, ReportVerifyOptions{Report: report, Fresh: &ReportRegion{Text: one}}); err != nil || v.Record != ReportRecordWritten {
		t.Errorf("another base: %+v %v", v, err)
	}
	must(t, os.Remove(at))
	must(t, os.Remove(mark))
	verify("again", blocked, blocked, false, ReportCurrent, ReportRecordWritten)

	// Another run recorded its region while this one rendered: the first record stands.
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	first, _, err := ReportRecordRead(w)
	must(t, err)
	late := first
	late.Region = blocked + "later\n"
	if got, err := reportRecordKeep(w, p, filepath.Dir(at), late, false); got != ReportRecordKept || err != nil {
		t.Errorf("a late record: %s %v", got, err)
	}
	if now, _, err := ReportRecordRead(w); err != nil || now != first {
		t.Errorf("the first record is gone: %+v %v", now, err)
	}

	// An unreadable record is never "none", in any mode.
	dryRun := regexp.MustCompile("ai-dlc-update pull dry-run [0-9a-f]{40} [0-9a-f]{40}`")
	must(t, os.WriteFile(at, []byte("ai-dlc-approved-region 2\n"), 0o600))
	for _, o := range []ReportVerifyOptions{{Report: report, Fresh: &ReportRegion{Text: one}}, {Report: report, PullRecord: true, Fresh: &ReportRegion{Text: one}}, {Report: report, ForApply: true}} {
		v, err := ReportVerify(w, r, o)
		if err == nil || v.Outcome != ReportRecordUnreadable || !strings.Contains(v.Cause, at) || !dryRun.MatchString(v.Cause) {
			t.Errorf("%+v: %+v %v", o, v, err)
		}
	}
	if got, err := reportRecordKeep(w, p, filepath.Dir(at), late, true); got != "" || err == nil {
		t.Errorf("a record damaged during the render: %q %v", got, err)
	}
	if b, _ := os.ReadFile(at); string(b) != "ai-dlc-approved-region 2\n" {
		t.Errorf("an unreadable record was written over: %q", b)
	}
	must(t, os.Remove(at))
	must(t, os.Mkdir(at, 0o755))
	if _, _, err := ReportRecordRead(w); err == nil {
		t.Error("a directory in the record's place read as no record")
	}
}

func TestReportRecordOnlyAtTheTop(t *testing.T) {
	basetest.Beside(t)
	w, r, dir, tree := reportWorld(t)
	sub := filepath.Join(w.Root, "sub")
	must(t, os.Mkdir(sub, 0o755))
	report := filepath.Join(w.Root, "report.md")
	one := reportTestRegion("A  a")
	must(t, os.WriteFile(report, []byte(one), 0o644))
	ask := func(root string) (ReportVerdict, error) {
		in := w
		in.Root = root
		return ReportVerify(in, r, ReportVerifyOptions{Report: report, Fresh: &ReportRegion{Text: one}})
	}
	if v, err := ask(sub); err != nil || v.Outcome != ReportCurrent || v.Record != ReportRecordNotTopLevel {
		t.Errorf("a project below the top: %+v %v", v, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, reportRecordName)); err == nil {
		t.Error("a project below the top wrote into the repository above it")
	}
	// A linked worktree has a record of its own.
	if v, err := ask(tree); err != nil || v.Record != ReportRecordWritten {
		t.Errorf("a linked worktree: %+v %v", v, err)
	}
	if _, found, err := ReportRecordRead(w); found || err != nil {
		t.Errorf("a worktree's record is seen from the main tree: %v %v", found, err)
	}
	must(t, os.Chmod(dir, 0o555))
	v, err := ask(w.Root)
	must(t, os.Chmod(dir, 0o755))
	if err != nil || v.Outcome != ReportCurrent || v.Record != ReportRecordWriteFailed || v.Cause == "" {
		t.Errorf("a git directory that cannot be written: %+v %v", v, err)
	}
	// A repository git does not read is no answer.
	must(t, os.Rename(filepath.Join(dir, "HEAD"), filepath.Join(dir, "HEAD.x")))
	if _, _, err := ReportRecordRead(w); err == nil {
		t.Error("a repository git cannot read gave no record")
	}
}

func TestReportVerifyRefuses(t *testing.T) {
	basetest.Beside(t)
	w, r, _, _ := reportWorld(t)
	report := filepath.Join(w.Root, "report.md")
	one := reportTestRegion("A  a")
	must(t, os.WriteFile(report, []byte(one), 0o644))
	fresh := &ReportRegion{Text: one}
	bad := r
	bad.Theirs = "nosuch"
	for _, c := range []struct {
		name string
		r    ReportRefs
		o    ReportVerifyOptions
		want string
	}{
		{"for the apply, with a region already rendered", r, ReportVerifyOptions{Report: report, ForApply: true, Fresh: fresh}, ""},
		{"for the apply, writing the record", r, ReportVerifyOptions{Report: report, ForApply: true, PullRecord: true}, ""},
		{"no report", r, ReportVerifyOptions{Report: report + "x", Fresh: fresh}, ReportUnreadable},
		{"a release that does not resolve", bad, ReportVerifyOptions{Report: report, Fresh: fresh}, ""},
		{"not classified", r, ReportVerifyOptions{Report: report, Fresh: &ReportRegion{Text: one, Refused: []string{"drift", reportBuckets}}}, ReportPreclassifyRefused},
	} {
		if v, err := ReportVerify(w, c.r, c.o); err == nil || v.Outcome != c.want {
			t.Errorf("%s: %+v %v", c.name, v, err)
		}
	}
	v, err := ReportVerify(w, r, ReportVerifyOptions{Report: report, Fresh: &ReportRegion{Text: one, Refused: []string{"drift"}}})
	if err != nil || v.Outcome != ReportCurrent || len(v.Refused) != 1 {
		t.Errorf("another detector's refusal on both sides: %+v %v", v, err)
	}
}

func TestReportCause(t *testing.T) {
	a := reportAsk{Report: reportTestRegion("HARD-A    a"), Fresh: reportTestRegion("NEW  b")}
	v := reportDecide(a)
	want := "    resolved: HARD-A a\n    unseen: NEW b\n  re-approval: digest=" + v.Digest + " unseen=1\n" +
		"  only in what renders now:\n    NEW  b\n  only in the report:\n    HARD-A    a\n"
	if got := reportCause(a, v); !strings.HasPrefix(got, "  cause: blockers-resolved: ") || !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("cause %q", got)
	}
	for _, o := range []string{ReportMissing, ReportHandEdited, ReportUpstreamMoved, ReportStampMoved, ReportBlockersResolved, ReportRerendered,
		ReportUndecided, ReportPreclassifyRefused, ReportTextUnreadable, ReportRecordUnreadable} {
		if reportWhy[o] == "" {
			t.Errorf("%s has no words", o)
		}
	}
}
