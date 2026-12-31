package gate

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// ready makes gate 3 able to pass: the rules that need a whole project and
// the rows of the gate's table are stood in for. A wait, a lock but the ledger's and the start of a gate 3 are
// seen.
func (b *transitionBed) ready() {
	t := b.t
	t.Helper()
	b.nonce = transitionNonce
	rules, arms, next := transitionRules, transitionArms, transitionNextGate3
	basetest.Alone(t)
	t.Cleanup(func() { transitionRules, transitionArms, transitionNextGate3 = rules, arms, next })
	transitionRules = map[string]ruleFunc{checks.SuppressVerb: checks.Suppress}
	for _, verb := range []string{record.SprintCheckVerb, record.SprintDeriveVerb, checks.SpawnFoldVerb, prov.CheckVerb} {
		transitionRules[verb] = func(w base.World, args []string) base.Result {
			b.calls = append(b.calls, strings.Join(append([]string{verb}, args...), " "))
			return b.says[verb]
		}
	}
	b.says = map[string]base.Result{}
	transitionArms = func(w base.World, ask armsAsk) armsOutcome {
		b.asked = append(b.asked, ask)
		o := b.arms
		if o.Exit == 0 {
			o.Nonce = b.nonce
		}
		return o
	}
	transitionNextGate3 = func(w base.World, args []string) base.Result {
		b.calls = append(b.calls, "next "+strings.Join(args, " "))
		_, _ = w.Stdout.Write([]byte("GATE3-STARTED: x\nnext: y\n"))
		_, _ = w.Stderr.Write([]byte("noise\n"))
		return base.Result{Exit: 2}
	}
	lock := b.w.Lock
	b.w.Lock = func(l base.LockSpec) (func(), error) {
		if l.Dir != record.CheckpointLedgerLock(b.w, b.nonce).Dir && l.Dir != record.CheckpointMarkersLock(b.w).Dir {
			t.Errorf("a lock is taken: %s", l.Dir)
		}
		return lock(l)
	}
	b.w.Sleep = func(time.Duration) { t.Error("it sleeps") }
	put(t, b.w, ".claude/settings.json", "{}\n")
	b.put(b.tree+"/../talk/a.jsonl", "")
}

func (b *transitionBed) threeArgs(pass string) []string {
	return b.args("3", pass, "--transcript-dir", b.tree+"/../talk")
}

// records puts a row into a nonce's ledger.
func (b *transitionBed) records(nonce, id, verdict string) {
	b.t.Helper()
	b.nonce = nonce
	if _, _, err := record.CheckpointRecord(b.w, nonce, id, verdict, ""); err != nil {
		b.t.Fatal(err)
	}
}

// Must-not 24, 25, 30: a gate 3 that passes, with the real spawn-ledger, suppression and freeze rules.
func TestTransitionThree(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	b.arms = armsOutcome{LeadRows: []string{"12", "13"}, Worklist: "/w l", Rows: []armsRow{
		{ID: "25", answer: answer{Result: resPass, Message: "4 steers"}}, {ID: "16", answer: answer{Result: resSkip}},
		{ID: "8", answer: answer{Result: resSkip, Message: "none here"}}, {ID: "9", answer: answer{Result: resSkip, Message: "not told"}},
		{ID: "10", answer: answer{Result: resSkip, Message: "nor here"}},
		{ID: "H2", answer: answer{Result: resPass, Message: "two hashes"}}}}
	res, stdout, stderr := b.run(b.threeArgs("1")...)
	path := b.path("1-1-g3-p1")
	last := "lead rows owed at " + transitionNonce + ": 12 13 -- record each: " + Command(record.CheckpointPutVerb) + " --nonce " + transitionNonce +
		" <id> <PASS|FAIL|SKIP> <note; a SKIP cites the path:line of its clause>\n"
	if res.Exit != 0 || stdout != path+"\n"+last {
		t.Fatalf("exit %d, %q\n%s", res.Exit, stdout, stderr)
	}
	p, _, err := record.GatePlanRead(b.w, path)
	if err != nil || p.Gate != "3" || p.Nonce != transitionNonce || p.LeadRows != "12 13" || p.Route != "gate3 adjudicator" || p.Manifest != "none" {
		t.Errorf("%+v %v", p, err)
	}
	for key, want := range map[string]string{"worklist": "/w l", "steering-count": "4 steers", "h2": "two hashes"} {
		if got := p.All(key); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %q", key, got)
		}
	}
	logs := p.All("gate-log")
	for _, want := range []string{"FREEZE-UNPINNED", "Check 16 audited nothing", "Check 8 SKIP: none here", "Check 10 SKIP: nor here", "Check 22 SKIP: PRE-LEDGER"} {
		transitionHas(t, "logs", logs, want)
	}
	if strings.Contains(strings.Join(logs, "\n"), "not told") {
		t.Errorf("logs %q", logs)
	}
	talk, _ := base.PhysicalPath(b.w.FS, "/", b.tree+"/../talk")
	want := armsAsk{Gate: "implementation-g3", Sprint: "7", Step: "implementation" + ".md", Base: b.base, Sha: b.sha, TranscriptDir: talk, Worktree: b.tree, Review: "none", Stories: []string{transitionStory}, Story: "1-1"}
	if len(b.asked) != 1 || !reflect.DeepEqual(b.asked[0], want) {
		t.Errorf("asked %+v", b.asked)
	}
	if got, want := b.calls, []string{record.SprintCheckVerb, record.SprintDeriveVerb + " --check",
		record.SprintDeriveVerb + " --check --root " + b.tree + " --sprint 7 --story " + transitionStory + " --lead-root " + b.w.Root}; !reflect.DeepEqual(got, want) {
		t.Errorf("rules %q", got)
	}
	// The same pass again, with nothing owed: the plan before is put aside.
	b.nonce, b.arms = transitionLater, armsOutcome{}
	if _, stdout, _ = b.run(b.threeArgs("1")...); !strings.HasSuffix(stdout, "\nlead rows owed at "+transitionLater+": none\n") {
		t.Errorf("printed %q", stdout)
	}
	if q, there, err := record.GatePlanRead(b.w, record.GatePlanAsidePath(path, transitionNonce)); !there || err != nil || q.Nonce != transitionNonce {
		t.Errorf("the plan before: %+v %v %v", q, there, err)
	}
	b.review("1-1-code-review-p2", b.sha, "APPROVED", "")
	b.run(b.threeArgs("1")...)
	b.review("1.1-code-review", b.sha, "APPROVED", "")
	b.run(b.threeArgs("1")...)
	if n := len(b.asked); n != 4 || !strings.HasSuffix(b.asked[2].Review, "/1-1-code-review-p2.md") || b.asked[3].Review != "multi-index" {
		t.Errorf("asked %+v", b.asked)
	}
}

// TestTransitionHandoffNotes: what a rule on the handoff could not judge, and its warnings, go into the plan.
func TestTransitionHandoffNotes(t *testing.T) {
	b := newTransitionBed(t)
	r := &transitionRun{w: b.w}
	r.handoff("c", "v", func(base.World, []string) base.Result {
		return base.Result{Values: map[string]string{"notes": "SKIP one\nSMOKE NO-SURFACE two\nthree", "warnings": "four"}}
	})
	if got := strings.Join(r.plan.All("gate-log"), "|"); got != "SKIP one|SMOKE NO-SURFACE two|WARN four" || r.stopped() {
		t.Errorf("%q", got)
	}
}

// TestTransitionReviewByAnotherCase: a first review that the disk opens under the story's name is one, however its
// name is spelled there.
func TestTransitionReviewByAnotherCase(t *testing.T) {
	b := newTransitionBed(t)
	path := b.review("1-1A-code-review", b.sha, "APPROVED", "")
	if _, err := os.Stat(strings.Replace(path, "1-1A-", "1-1a-", 1)); err != nil {
		t.Skip("this disk opens a file by its stored name alone")
	}
	r := &transitionRun{w: b.w, tree: b.tree, ask: transitionAsk{Index: "1-1a", Sprint: "7"}}
	if g, at, err := r.gate1Reviews(); err != nil || g.Pass != 1 || at == "" {
		t.Errorf("%+v %q %v", g, at, err)
	}
	r.ask.Index = "1-1b"
	if g, at, err := r.gate1Reviews(); err != nil || g.Pass != 0 || at != "" {
		t.Errorf("another story: %+v %q %v", g, at, err)
	}
}

// Must-not 22, 25: nothing is asked of the table before the freeze has answered, nor after a check refused.
func TestTransitionThreeRefuses(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	stops := func(name string, exit int, words ...string) {
		t.Helper()
		b.asked, b.calls = nil, nil
		b.stops(name, exit, words, b.threeArgs("1")...)
	}
	quiet := func(name string) {
		t.Helper()
		if len(b.asked) > 0 || len(b.calls) > 0 {
			t.Errorf("%s: rules %q, table %v", name, b.calls, b.asked)
		}
	}
	b.pass(b.args("2", "1")...)
	stops("QA has not answered", 1, "REFUSED freeze", "FREEZE-DEFERRED", "remedy: dispatch QA")
	quiet("QA has not answered")
	b.review("1-1-qa-validation", b.sha, "PASS", "")
	p := b.pass(b.threeArgs("1")...)
	if len(b.asked) != 1 || strings.Contains(strings.Join(p.All("gate-log"), "\n"), "FREEZE") {
		t.Errorf("held: %+v", p)
	}
	back := b.commit()
	b.commit("src/a.go", "package a\n\nvar A = 2\n")
	stops("code past the pin", 1, "REFUSED freeze", "FREEZE-VOID", "remedy: repin: ")
	quiet("code past the pin")
	git(t, b.w, b.tree, "reset", "-q", "--hard", back)
	fs := b.w.FS
	b.w.FS = transitionFS{FS: fs, read: transitionNo("-g2-p1.plan")}
	stops("a gate-2 plan that cannot be read", 2, "COULD NOT RUN freeze", "permission denied")
	quiet("a gate-2 plan that cannot be read")
	b.w.FS = fs

	for _, verb := range []string{record.SprintCheckVerb, record.SprintDeriveVerb} {
		b.says[verb] = base.Result{Exit: 1}
		stops(verb, 1, "REFUSED check-5", "take Check 5 through Gate Failure")
		b.says[verb] = base.Result{Exit: 2}
		stops(verb+", exit 2", 2, "COULD NOT RUN check-5")
		b.says[verb] = base.Result{Status: "SKIP", Reason: "another"}
		stops(verb+", a skip nobody declared", 2, "COULD NOT RUN check-5")
		b.says[verb] = base.Result{}
		if len(b.asked) > 0 {
			t.Errorf("%s: the table was asked", verb)
		}
	}
	rule := transitionRules[record.SprintDeriveVerb]
	transitionRules[record.SprintDeriveVerb] = func(w base.World, args []string) base.Result {
		if len(args) > 1 {
			return base.Result{Status: "SKIP", Reason: record.SprintOutcomeStoryAbsent}
		}
		return base.Result{}
	}
	transitionHas(t, "the story is not in the worktree's status", b.pass(b.threeArgs("1")...).All("gate-log"), "SKIP reason=story-absent")
	transitionRules[record.SprintDeriveVerb] = rule

	b.put(b.w.Root+"/"+pendingFile+"/x", "")
	stops("entries that are no file", 2, "COULD NOT RUN check-2:", "COULD NOT RUN check-22:")
	os.RemoveAll(b.w.Root + "/" + pendingFile)

	b.arms = armsOutcome{Exit: 1, Rows: []armsRow{{ID: "4", answer: answer{Result: resFail, Evidence: "f:3", Message: "four"}},
		{ID: "7", answer: answer{Result: resPass}}, {ID: "16", answer: answer{Result: resFail, Message: "stubs"}}}}
	stops("two rows fail", 1, "REFUSED check-4: ", "row 4 failed (f:3): four", "REFUSED check-16: ", "commit its repair in "+b.tree, "2 refusal(s)")
	b.arms = armsOutcome{Exit: 1, Why: "odd"}
	stops("exit 1 with no failed row", 2, "COULD NOT RUN gate-run", "odd")
	b.arms = armsOutcome{Exit: 2, Why: "no table", Rows: []armsRow{{ID: "4", answer: answer{Result: resFail}}}}
	stops("a table that cannot run", 2, "COULD NOT RUN gate-run", "no table")
	b.arms = armsOutcome{}
	b.nonce = ""
	stops("no nonce", 2, "COULD NOT RUN gate-run")
	b.nonce = "implementation-20300102T070405Z"
	b.put(record.CheckpointLedgerPath(b.w, b.nonce)+"/x", "")
	stops("a ledger that cannot be written", 2, "COULD NOT RUN check-22", "cannot be recorded")
	for _, c := range b.calls {
		if strings.HasPrefix(c, "next ") {
			t.Error("a gate 3 was started")
		}
	}
}

func TestTransitionFolds(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	slot := record.OutputPath(b.w, "planning-artifacts/s7") + "/"
	b.put(slot+"bug-fix-oneshot-a.md", "artifact: "+transitionStory+"\n")
	b.put(slot+"bug-fix-oneshot-b.md", "artifact: stories/other.md\n")
	b.put(slot+"bug-fix-oneshot.md", "artifact: "+transitionStory+"\n")
	b.put(slot+"bug-fix-oneshots.md", "")
	b.put(slot+"bug-fix-oneshot-c.txt", "")
	b.pass(b.threeArgs("1")...)
	fold := func(slug string) string {
		return checks.SpawnFoldVerb + " " + slot + "fold-architecture" + slug + ".md " + slot + "bug-fix-oneshot" + slug + ".md --ledger " + record.SpawnLedgerPath(b.w)
	}
	want := []string{fold("-a"), prov.CheckVerb + " " + transitionStory + " --require-skill bmad-review", fold("-b"), fold("")}
	if got := b.calls[3:]; !reflect.DeepEqual(got, want) {
		t.Errorf("asked\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	b.says[checks.SpawnFoldVerb] = base.Result{Status: "SKIP", Reason: checks.SpawnOutcomePreAdoption}
	b.pass(b.threeArgs("1")...)
	b.says[checks.SpawnFoldVerb] = base.Result{Exit: 1}
	b.stops("a fold with a finding", 1, []string{"REFUSED check-17"}, b.threeArgs("1")...)
	b.says[checks.SpawnFoldVerb] = base.Result{}
	b.says[prov.CheckVerb] = base.Result{Exit: 1}
	b.stops("a story with no review", 1, []string{"REFUSED check-17"}, b.threeArgs("1")...)
	b.says[prov.CheckVerb] = base.Result{}
	os.RemoveAll(slot)
	b.put(strings.TrimSuffix(slot, "/"), "")
	b.stops("a slot that cannot be listed", 2, []string{"COULD NOT RUN check-17"}, b.threeArgs("1")...)
}
