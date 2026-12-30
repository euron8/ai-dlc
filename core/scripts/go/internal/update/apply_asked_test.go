package update

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// applyCommitted is applyReleased with the project laid at base and committed, for the report and the apply compare it with its last commit.
var applyCommitted = basetest.Prepare(func(m *basetest.Making) error {
	t := preparing{}
	applyCommittedIDs = applyReleaseBeside(m)
	from, _ := applyKitFiles(t)
	(&applyKit{w: m.World, r: ClassifyRefs{Base: applyCommittedIDs[0]}}).lay(t, from)
	gitMade(m.World, m.World.Root, "add", "-A", "-f")
	gitMade(m.World, m.World.Root, "commit", "-q", "--allow-empty", "-m", "as it stands")
	return nil
}, basetest.Installed())

var applyCommittedIDs []string

func applyCommittedKit(t *testing.T, w base.World, places basetest.Places) applyOpenKit {
	t.Helper()
	return applyOpenKitOver(t, applyKitCopied(t, w, places, applyCommittedIDs), applyCommittedIDs[2])
}

// report renders the report of a pull; with verified it is then the one the operator approved first.
func (k applyOpenKit) report(r ApplyRequest, verified bool) {
	k.t.Helper()
	refs := ReportRefs{Dist: r.Dist.Dir(), Base: r.Base, Theirs: r.Theirs}
	region, err := ReportRender(k.w, refs)
	must(k.t, err)
	put(k.t, k.w.Root, ReportRel, "# Report\n\n"+region.Text)
	if verified {
		_, err := ReportVerify(k.w, refs, ReportVerifyOptions{Report: k.at(ReportRel), Fresh: &region})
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

// A question that an earlier engine put into the pull's ledger, and that nobody answered, holds neither the apply nor the finish.
func TestApplyTakesAnOpenLedgerRow(t *testing.T) {
	basetest.Beside(t)
	w, _, places := applyCommitted.Copy(t)
	k := applyCommittedKit(t, w, places)
	k.report(k.first, true)
	_, err := KeyLedgerAdd(k.r.Proj, KeyLedgerRow{Family: "conflict-hunk", Path: "x.md", Digest: answersDigest, State: "markers", Theirs: k.first.Theirs})
	must(t, err)
	k.ran("not answered", k.first, ApplyApplied)
	if rep, err := ApplyFinish(k.w, k.first); err != nil || !rep.Wrote {
		t.Errorf("the finish: %q %v", rep.Outcome, err)
	}
}

// A file of the project's own that the release gives up stays, with a row that says so; one that is gone has none.
func TestApplyKeepsAFileOfItsOwn(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKitToChange(t, basetest.OnlyThisTest)
	const mine = "plain 1\nmine\n"
	put(t, k.w.Root, applyOpenGone, mine)
	k.commit()
	k.report(k.next, true)

	stamp := k.held(t)[StampRel]
	put(t, k.w.Root, StampRel, strings.Replace(stamp, "\ncommit: "+k.r.Base, "\ncommit: "+k.next.Theirs, 1))
	k.ran("the stamp names this release", k.next, ApplyAlreadyApplied)
	gone := strings.Repeat("1", 40)
	put(t, k.w.Root, StampRel, strings.Replace(stamp, "\ncommit: "+k.r.Base, "\ncommit: "+gone, 1))
	if rep, err := ApplyRun(k.w, k.next); err == nil || rep.Exit != 2 || !strings.Contains(err.Error(), "fetch it into") {
		t.Errorf("the stamp names a commit the clone has not: %q %v", rep.Outcome, err)
	}
	put(t, k.w.Root, StampRel, stamp)

	k.ran("it stands", k.next, ApplyWithheld)
	of := func() (n int) {
		t.Helper()
		kept, err := ApplyKept(k.w, k.next)
		must(t, err)
		for _, d := range kept {
			if d.Path == applyOpenGone && d.Kind == applyDropFamily && d.Verdict == applyKeptWord {
				n++
			}
		}
		return n
	}
	if got := k.held(t)[applyOpenGone]; got != mine || of() != 1 {
		t.Errorf("it holds %q, with %d row(s)", got, of())
	}
	must(t, os.Remove(k.at(applyOpenGone)))
	if of() != 0 {
		t.Error("a file that is gone is said to be kept")
	}
}

// A finding that the approval did not show stops nothing. It is a row of the decisions.
func TestApplyTakesANewFinding(t *testing.T) {
	basetest.Beside(t)
	w, _, places := applyCommitted.CopyToChange(t, basetest.BetweenRuns)
	k := applyCommittedKit(t, w, places)
	k.report(k.next, true)
	const odd = ".claude/fixtures/odd/run.sh" // at a place of an older layout
	put(t, k.w.Root, odd, "no release had it\n")
	k.commit()
	k.report(k.next, false)
	rep, err := ApplyRun(k.w, k.next)
	if err != nil || !rep.Wrote {
		t.Fatalf("%q (%s) %v", rep.Outcome, rep.Cause, err)
	}
	if !slices.ContainsFunc(rep.Decisions, func(d ApplyDecision) bool { return d.Kind == "unseen-row" && strings.Contains(d.Path, "odd/run.sh") }) {
		t.Errorf("no row says it: %+v", rep.Decisions)
	}
	if k.held(t)[odd] == "" {
		t.Error("the file is gone")
	}
}
