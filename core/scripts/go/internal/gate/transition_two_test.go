package gate

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestTransitionTwoFirst(t *testing.T) {
	b := newTransitionBed(t)
	open := record.CheckpointDir(b.w) + "/OPEN"
	b.put(open, "planning-20300101T000000Z\n")
	b.commit(transitionWide()...)
	p := b.pass(b.args("2", "1")...)
	if got, _ := os.ReadFile(open); string(got) != "planning-20300101T000000Z\n" {
		t.Errorf("OPEN is %q", got)
	}
	if p.Gate != "2" || p.Route != "partitioned" || len(p.Map) < 2 || len(p.All("rule-a-base")) > 0 {
		t.Errorf("%+v", p)
	}
	// What QA's merge holds its shards to, written before any of them.
	name, _ := record.MergeLeadName("7", "1-1")
	lead, err := record.MergeLeadPath(b.w, b.tree, name)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(lead); err != nil || !strings.Contains(string(data), p.Sha) {
		t.Errorf("the lead record: %q %v", data, err)
	}
	fs := b.w.FS
	b.w.FS = transitionFS{FS: fs, write: transitionNo(name)}
	b.stops("a lead record that cannot be written", 2, []string{"COULD NOT RUN record-partition", "permission denied"}, b.args("2", "1")...)
	b.w.FS = fs
	at := b.w.Root + "/" + transitionStory
	copied := func(name, text, says string) {
		t.Helper()
		b.put(at, text)
		b.stops(name, 1, []string{"REFUSED dar-fold", says}, b.args("2", "1")...)
	}
	copied("another record", transitionStatus+"## Dev Agent Record\nBuilt it \n", "is not the story branch's")
	copied("an empty record", transitionStatus+"## Dev Agent Record\n \n", "or an empty one")
	copied("more under a heading with a wide space", transitionStatus+"## Dev Agent Record\nBuilt it.\n##\u00a0x\nmore\n", "is not the story branch's")
	copied("a NUL in it", transitionStatus+"## Dev Agent Record\nBuilt\x00 it.\n", "holds a NUL")
	// Bytes before the record can hide another record from one reader and not from the next.
	for _, before := range []string{"## Dev Agent Record\x00\nold\n", "## Dev Agent Record\xa0\nold\n", "\xff\n"} {
		copied("no text before it", transitionStatus+before+transitionDone, "remedy: take those bytes out of "+at+", then copy ")
	}
	os.Remove(at)
	b.stops("no copy", 1, []string{"REFUSED dar-fold", "is not there"}, b.args("2", "1")...)
	b.put(at+"/x", "")
	b.stops("a copy that is no file", 2, []string{"COULD NOT RUN dar-fold"}, b.args("2", "1")...)
	os.RemoveAll(at)
	b.put(at, "---\nstatus: dev\n---\n"+strings.ReplaceAll(transitionDone, "\n", "\r\n"))
	b.pass(b.args("2", "1")...)
	mend := b.gitFails("cat-file blob")
	b.stops("a story git cannot read", 2, []string{"COULD NOT RUN dar-fold", "seeded"}, b.args("2", "1")...)
	mend()
	b.commit(transitionStory, "\xff\n"+transitionStatus+transitionDone)
	b.stops("no text on the story branch", 1, []string{"REFUSED dar-fold", "remedy: take those bytes out"}, b.args("2", "1")...)
}

// Must-not 27, 31: which review the rework is measured from, and the gate 1 that runs with this gate 2.
func TestTransitionTwoRuleA(t *testing.T) {
	b := newTransitionBed(t)
	go1 := b.commit(transitionWide()...)
	qa := b.review("1-1-qa-validation", go1, "NEEDS_REWORK", "### Important\n#### One\nClass: EVIDENCE\n")
	rest := func(p record.GatePlan) string { return strings.Join(p.All("rule-a-base"), "|") }
	records := b.commit(transitionReviewDir("7")+"/x.md", "x\n")
	p := b.pass(b.args("2", "2")...)
	if rest(p) != "qa "+go1+" "+qa || len(p.All("gate1-plan")) > 0 || !strings.HasPrefix(p.Route, "record-only ") {
		t.Errorf("records alone, no gate-1 review: %+v", p)
	}
	transitionHas(t, "no gate-1 review", p.All("gate-log"), "no gate-1 review")
	transitionHas(t, "records alone", p.All("gate-log"), "GATE1-SKIP")

	code := b.commit("src/a.go", "package a\n\nvar A = 2\n")
	p = b.pass(b.args("2", "2")...)
	if one := b.path("1-1-g1-p1"); len(p.All("gate1-plan")) != 1 || p.All("gate1-plan")[0] != one || p.Gate != "2" {
		t.Errorf("code since: %+v", p)
	} else if q, _, err := record.GatePlanRead(b.w, one); err != nil || q.Sha != code || q.Gate != "1" {
		t.Errorf("the gate 1 with it: %+v %v", q, err)
	}
	if len(p.All("carried")) != 1 {
		t.Errorf("carried %q", p.All("carried"))
	}

	// Two reviews of gate 1 stand; the newest is read, by number.
	b.review("1-1-code-review-p9", go1, "NEEDS_REWORK", "")
	one := b.review("1-1-code-review-p10", code, "APPROVED", "")
	b.commit(transitionReviewDir("7")+"/y.md", "y\n")
	os.Remove(b.path("1-1-g1-p1"))
	p = b.pass(b.args("2", "2")...)
	if rest(p) != "gate1 "+code+" "+one || len(p.All("gate1-plan")) > 0 {
		t.Errorf("a re-review that approved the rework: %+v", p)
	}
	b.review("1-1-code-review-p10", code, "NEEDS_REWORK", "")
	p = b.pass(b.args("2", "2")...)
	if rest(p) != "qa "+go1+" "+qa || len(p.All("gate1-plan")) != 1 || p.All("gate1-plan")[0] != b.path("1-1-g1-p11") {
		t.Errorf("a re-review that did not approve: %+v", p)
	}
	b.review("1-1-code-review-p10", go1, "APPROVED", "")
	p = b.pass(b.args("2", "2")...)
	if rest(p) != "qa "+go1+" "+qa {
		t.Errorf("a review as old as QA's: %+v", p)
	}
	transitionHas(t, "older", p.All("gate-log"), "older than the rework")

	head := git(t, b.w, b.tree, "rev-parse", "HEAD")
	git(t, b.w, b.tree, "checkout", "-q", "-f", records)
	aside := b.commit("src/b.go", "package a\n")
	git(t, b.w, b.tree, "checkout", "-q", "-f", b.sha)
	apart := b.commit("src/c.go", "package a\n")
	git(t, b.w, b.tree, "checkout", "-q", "-f", head)
	stops := func(name string, exit int, words ...string) {
		t.Helper()
		b.stops(name, exit, append([]string{"gate1-review"}, words...), b.args("2", "2")...)
	}
	b.review("1-1-code-review-p10", aside, "APPROVED", "")
	stops("past QA's, not in the frozen history", 1, "not in the history of the frozen sha")
	b.review("1-1-code-review-p10", apart, "APPROVED", "")
	stops("beside QA's", 1, "neither before nor after")
	b.review("1-1-code-review-p10", strings.Repeat("3", 40), "APPROVED", "")
	stops("no commit here", 1, "names no commit")
	b.review("1-1-code-review-p10", code, "", "")
	stops("no verdict", 1, "cannot be read")
	b.review("1-1-code-review-p10", code, "APPROVED", "")
	mend := b.gitFails("--is-ancestor " + go1 + " " + code)
	stops("git that cannot say", 2, "no yes or no")
	mend()
	dotted := b.review("1.1-code-review", code, "APPROVED", "")
	stops("two forms of the index", 1, "2 forms of its index (1-1 1.1)")
	os.Remove(dotted)
	fs := b.w.FS
	b.w.FS = transitionFS{FS: fs, list: transitionNo("/" + transitionReviewDir("7"))}
	stops("reviews that cannot be listed", 2, "cannot be listed")
	b.w.FS = fs

	b.review("1-1-code-review-p10", "x", "APPROVED", "")
	stops("a review of no sha", 1, "not a hex")
	// The gate 1 that runs with it fails.
	b.review("1-1-code-review-p10", code, "NEEDS_REWORK", "")
	b.w.FS = transitionFS{FS: fs, write: transitionNo("-g1-p11.plan")}
	b.stops("a gate 1 that cannot run", 2, []string{"gate1-together", "the plan cannot be written"}, b.args("2", "2")...)
	b.w.FS = fs
	b.commit(transitionStory, strings.Replace(transitionStatus, "review", "dev", 1)+transitionDone, "src/a.go", "package a\n\nvar A = 3\n")
	b.stops("a gate 1 that refuses", 1, []string{"REFUSED gate1-together", "handoff-evidence"}, b.args("2", "2")...)
}

func TestTransitionTwoAfterThree(t *testing.T) {
	b := newTransitionBed(t)
	go1 := b.commit(transitionWide()...)
	ran := b.commit(transitionReviewDir("7")+"/x.md", "x\n")
	b.commit(transitionReviewDir("7")+"/y.md", "y\n")
	finding := "### Important\n#### One\nClass: EVIDENCE\n"
	b.review("1-1-qa-validation", go1, "PASS", finding)
	if p := b.pass(b.args("2", "2")...); p.Gate != "2" {
		t.Errorf("no gate 3 ran: %+v", p)
	}
	b.three("1-1-g3-p1", ran, transitionNonce)
	p := b.pass(b.args("2", "2")...)
	line := Command(TransitionVerb) + " 1-1 3 --pass 2 -C " + b.tree + " --base " + b.base + " --sprint 7 --story-file " + transitionStory + " --transcript-dir <transcript dir>"
	if p.Gate != "skip" || !strings.HasPrefix(p.Route, "skip GATE2-SKIP: ") || p.All("next")[0] != line || p.All("g3-base")[0] != "gate2 go="+go1+" g3="+ran+" p1" {
		t.Errorf("records alone since: %+v", p)
	}
	b.review("1-1-qa-validation", go1, "NEEDS_REWORK", finding)
	p = b.pass(b.args("2", "2")...)
	transitionHas(t, "a QA that did not pass", p.All("gate-log"), "not read as PASS")
	if p.Gate != "2" {
		t.Errorf("a QA that did not pass: %+v", p)
	}
	b.review("1-1-qa-validation", go1, "PASS", finding)
	b.commit("src/a.go", "package a\n\nvar A = 2\n")
	p = b.pass(b.args("2", "2")...)
	transitionHas(t, "code since", p.All("gate-log"), "the pass is a full validation")
	if p.Gate != "2" || len(p.All("gate1-plan")) != 1 {
		t.Errorf("code since: %+v", p)
	}
}
