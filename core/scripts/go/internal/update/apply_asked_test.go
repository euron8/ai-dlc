package update

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// report renders the report of a pull; with verified it is then the one the operator approved first.
func (k applyOpenKit) report(r ApplyRequest, verified bool) {
	k.t.Helper()
	refs := ReportRefs{Dist: r.Dist.Dir(), Base: r.Base, Theirs: r.Theirs}
	region, err := ReportRender(k.w, refs)
	must(k.t, err)
	put(k.t, k.w.Root, ReportRel, "# Report\n\n"+region.Text)
	if verified {
		_, err := ReportVerify(k.w, refs, ReportVerifyOptions{Report: k.at(ReportRel)})
		must(k.t, err)
	}
}

// ran wants this outcome of the whole apply, and one that stops it to have written nothing.
func (k applyOpenKit) ran(when string, r ApplyRequest, want string) ApplyReport {
	k.t.Helper()
	rep, err := ApplyRun(k.w, r)
	if err != nil || rep.Outcome != want || rep.Wrote != (want == ApplyApplied || want == ApplyWithheld) {
		k.t.Errorf("%s: %q (%s), wrote %v, %v; want %q", when, rep.Outcome, rep.Cause, rep.Wrote, err, want)
	}
	return rep
}

func (k applyOpenKit) commit() {
	k.t.Helper()
	git(k.t, k.w, k.w.Root, "add", "-A", "-f")
	git(k.t, k.w, k.w.Root, "commit", "-q", "--allow-empty", "-m", "as it stands")
}

func (k applyOpenKit) answer(digest, answer string) {
	k.t.Helper()
	put(k.t, k.w.Root, strings.TrimPrefix(record.HistoryAnswersPath(k.w), k.w.Root+"/"),
		answersEntry(answersWhen+applyAnswerHead, "- Question 1: "+digest, answer))
}

// A question of the pull's ledger that nobody answered stops the apply and the finish.
func TestApplyAskedLedger(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	k.commit()
	k.report(k.first, true)
	_, err := KeyLedgerAdd(k.r.Proj, KeyLedgerRow{Family: "conflict-hunk", Path: "x.md", Digest: answersDigest, State: "markers", Theirs: k.first.Theirs})
	must(t, err)
	if rep := k.ran("not answered", k.first, ApplyAskOpen); len(rep.Asks) != 1 || rep.Asks[0].Digest != answersDigest {
		t.Errorf("open: %+v", rep.Asks)
	}
	if rep, err := ApplyFinish(k.w, k.first); err != nil || rep.Outcome != ApplyAskOpen {
		t.Errorf("the finish: %q %v", rep.Outcome, err)
	}
	k.answer(answersDigest, "Ours")
	k.ran("answered", k.first, ApplyApplied)
}

// A question the approved report showed does not go away when what it asked about does.
func TestApplyAskedRegion(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	const mine = "plain 1\nmine\n"
	put(t, k.w.Root, applyOpenGone, mine)
	k.commit()
	k.report(k.next, true)
	must(t, os.Remove(k.at(applyOpenGone)))
	rep := k.ran("deleted by hand", k.next, ApplyAskOpen)
	k.report(k.next, false)
	k.ran("and the report made again", k.next, ApplyAskOpen)

	stamp := k.held(t)[StampRel]
	put(t, k.w.Root, StampRel, strings.Replace(stamp, "\ncommit: "+k.r.Base, "\ncommit: "+k.next.Theirs, 1))
	k.ran("the stamp names this release", k.next, ApplyAlreadyApplied)
	gone := strings.Repeat("1", 40)
	put(t, k.w.Root, StampRel, strings.Replace(stamp, "\ncommit: "+k.r.Base, "\ncommit: "+gone, 1))
	if rep, err := ApplyRun(k.w, k.next); err == nil || rep.Exit != 2 || !strings.Contains(err.Error(), "fetch it into") {
		t.Errorf("the stamp names a commit the clone has not: %q %v", rep.Outcome, err)
	}
	put(t, k.w.Root, StampRel, stamp)

	if len(rep.Asks) != 1 {
		t.Fatalf("open: %+v", rep.Asks)
	}
	k.answer(rep.Asks[0].Digest, "Delete")
	k.ran("answered", k.next, ApplyApplied)
}

// A finding that asks and that the approval did not show needs a new approval, of this very region.
func TestApplyAskedAgain(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	k.commit()
	k.report(k.next, true)
	put(t, k.w.Root, ".claude/fixtures/odd/run.sh", "no release had it\n") // at a place of an older layout
	k.commit()
	k.report(k.next, false)
	rep := k.ran("a new question", k.next, ApplyReapprovalOwed)
	if len(rep.Asks) != 1 || rep.Label == "" || !strings.Contains(rep.Question, rep.Asks[0].Digest) {
		t.Fatalf("asked %q, label %q, %+v", rep.Question, rep.Label, rep.Asks)
	}
	k.answer(rep.Asks[0].Digest, "No")
	k.ran("refused", k.next, ApplyReapprovalOwed)
	k.answer(rep.Asks[0].Digest, rep.Label)
	k.ran("approved", k.next, ApplyWithheld)
}
