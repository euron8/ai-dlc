package gate

import (
	"errors"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// The rules of gate 3 that a test puts something else in place of.
var (
	transitionArms   = armsGate
	transitionFreeze = round.MergeFreezeStory
	transitionRules  = map[string]ruleFunc{
		checks.SuppressVerb:     checks.Suppress,
		record.SprintCheckVerb:  record.SprintCheck,
		record.SprintDeriveVerb: record.SprintDerive,
		checks.SpawnFoldVerb:    checks.SpawnFold,
		prov.CheckVerb:          func(w base.World, args []string) base.Result { return prov.Check(w, args) },
	}
)

const transitionStep = "implementation" + ".md"

// three is gate 3, the implementation gate: everything a script can say before the adjudicator is dispatched. It
// runs under the lock that starts a gate 3: it takes no locks but the two of the gate's own checkpoint, its ledger's
// and its markers', one after the other; it never waits for a clock, and never starts a gate 3.
func (t *transitionRun) three() {
	if t.named(); t.stopped() {
		return
	}
	// First, so that a repair that cannot be taken is exit 2 and nothing else has been asked or written.
	if t.repaired(); t.stopped() {
		return
	}
	if t.frozen(); t.stopped() {
		return
	}
	t.rules()
	row := t.ledger()
	if t.stopped() {
		return
	}
	t.arms(row)
}

// frozen asks, before the first check, whether the worktree still holds what gate 2 pinned.
func (t *transitionRun) frozen() {
	r := runRule(t.w, func(w base.World, _ []string) base.Result {
		return transitionFreeze(w, t.ask.Sprint, t.ask.Index, t.tree)
	}, nil)
	v, exit := r.Result.Values, transitionExit(r)
	switch word := v["freeze"]; {
	case exit == 0 && word == "held":
		if v["note"] != "" {
			t.log("%s", v["note"])
		}
	case exit == 0 && word == "unpinned":
		t.log("%s: the gate-2 freeze was not checked", transitionFirst(r))
	case exit == 1 && (word == "void" || word == "deferred"):
		t.refuse("freeze", strings.TrimPrefix(v["remedy"], "remedy: "), "%s", transitionFirst(r))
	default:
		t.cannotRun("freeze", "mend what it names, then "+t.again(), "%s of story %s in %s gave no answer:\n%s", round.MergeFreezeCheckVerb, t.ask.Index, base.ShownName(t.tree), transitionSaid(r))
	}
}

// named refuses a story file whose name gives an index when the index asked for is neither reading of it: its
// all-digit components, or those with a letter behind the digits. A name that gives none is taken.
func (t *transitionRun) named() {
	name := t.ask.Story[strings.LastIndexByte(t.ask.Story, '/')+1:]
	digits, lettered := record.StoryIndex(name), record.StoryIndexLettered(name)
	if (digits != "" || lettered != "") && record.StoryKey(t.ask.Index) != digits && record.StoryKey(t.ask.Index) != lettered {
		t.cannotRun("story-file", "pass the story file of story "+base.ShownName(t.ask.Index)+"; nothing was written",
			"--story-file %s is of story %s, and the gate is asked for story %s", base.ShownName(t.ask.Story), lettered, base.ShownName(t.ask.Index))
	}
}

// repaired has the suppression rule judge with the expired suppressions of the named checks set aside, and keeps
// that run as check 2's. A named check must be a core row the adjudicator judges here, with an expired
// suppression that this story holds: a story that is not red never clears another's failure.
func (t *transitionRun) repaired() {
	if len(t.ask.Repaired) == 0 {
		return
	}
	stop := func(format string, a ...any) {
		t.cannotRun("check-2", "mend what it names, then "+t.again()+"; without "+armsRepairedFlag+" the check says what holds", format, a...)
	}
	g, _ := Table(GateImplementation3)
	if why := armsRepairedRows(g, t.ask.Repaired); why != "" {
		stop("%s; nothing was written", why)
		return
	}
	story := t.ask.Index
	sprint, _ := strconv.Atoi(t.ask.Sprint) // transitionNameFault refuses one that is no number
	var aside []checks.SuppressAside
	r := runRule(t.w, func(w base.World, args []string) (res base.Result) {
		res, aside = checks.SuppressRepairedStory(w, args, t.ask.Repaired, sprint, story)
		return res
	}, []string{"--escalations", pendingFile})
	if r.Panic != "" || r.Result.Exit == 2 {
		stop("%s could not run, so whether a suppression has expired is not known and nothing was written:\n%s", checks.SuppressVerb, transitionSaid(r))
		return
	}
	if not := armsStoryless(t.ask.Repaired, aside); not != nil {
		stop("%s %s: its newest failing row names no story, and a story's PASS would clear that row too; nothing was written\n%s",
			armsRepairedFlag, base.ShownName(strings.Join(not, " ")), transitionSaid(r))
		return
	}
	if not := armsNotHeld(t.ask.Repaired, aside, sprint, story); not != nil {
		stop("%s %s: no expired suppression of it is held by story %s of sprint %s, and a repair is recorded of the story that failed alone; nothing was written\n%s",
			armsRepairedFlag, base.ShownName(strings.Join(not, " ")), base.ShownName(story), t.ask.Sprint, transitionSaid(r))
		return
	}
	t.suppressions = &r
	t.said = append(t.said, armsRepairedNotes(aside, []string{t.ask.Story}, t.w.Root)...)
}

// arm runs one rule from the project's root as one check, and records what does not pass. skips are the reasons it
// may skip for; it gives back the one it took.
func (t *transitionRun) arm(id, remedy, verb string, skips []string, args ...string) (skipped string) {
	return t.armed(runRule(t.w, transitionRules[verb], args), id, remedy, verb, skips, args...)
}

// armed is arm on a rule that has run.
func (t *transitionRun) armed(r ruleRun, id, remedy, verb string, skips []string, args ...string) (skipped string) {
	res := r.Result
	switch {
	case r.Panic == "" && res.Exit == 0 && res.Status == "":
	case r.Panic == "" && res.Exit == 0 && res.Status == resSkip && contains(skips, res.Reason):
		return res.Reason
	default:
		t.fail(transitionExit(r), "check-"+id, remedy, "%s %s did not pass:\n%s", verb, strings.Join(args, " "), transitionSaid(r))
	}
	return ""
}

func (t *transitionRun) failure(id string) string {
	return "take Check " + id + " through Gate Failure in the gate-validation step now, while no adjudicator runs; then " + t.again()
}

// statusRemedy mends the story's entry in the views of its worktree. Each command stands on a line of its own.
func (t *transitionRun) statusRemedy() string {
	on := []string{"--root", ShellWord(t.tree), "--sprint", t.ask.Sprint, "--story", ShellWord(t.ask.Story)}
	return "in " + base.ShownName(t.tree) + ", in this order:\n" +
		"  1. If the `status:` of the story file " + base.ShownName(t.ask.Story) + " is wrong, correct it there.\n" +
		"  2. If either sprint-status view has no entry for the story, or one with no `status:`, write it:\n" +
		"    " + Command(record.SprintSetVerb, append(on, "--add")...) + "\n" +
		"  3. Write the story file's status over a wrong one in either view:\n" +
		"    " + Command(record.SprintDeriveVerb, on...) + "\n" +
		"  4. Commit the story file and both views there, then " + t.again() + " at the new sha"
}

// rules runs the checks that are no row of the gate's table: the suppression entries, every story's status on the
// lead checkout, this story's on the frozen worktree, and the fold of each one-shot fix.
func (t *transitionRun) rules() {
	if args := []string{"--escalations", pendingFile}; t.suppressions == nil {
		t.arm("2", t.failure("2"), checks.SuppressVerb, []string{"empty"}, args...)
	} else {
		t.armed(*t.suppressions, "2", t.failure("2"), checks.SuppressVerb, []string{"empty"}, args...)
	}
	t.arm("5", t.failure("5"), record.SprintCheckVerb, nil)
	t.arm("5", t.failure("5"), record.SprintDeriveVerb, nil, "--check")
	absent := t.arm("5", t.statusRemedy(),
		record.SprintDeriveVerb, []string{record.SprintOutcomeStoryAbsent},
		"--check", "--root", t.tree, "--sprint", t.ask.Sprint, "--story", t.ask.Story, "--lead-root", t.w.Root)
	if absent != "" {
		t.log("Check 5 %s --check --story %s: SKIP reason=%s (entry absent from the story worktree %s)", record.SprintDeriveVerb, base.ShownName(t.ask.Story), absent, base.ShownName(t.tree))
	}
	t.folds()
}

// folds holds each one-shot fix of the sprint to its architecture pass, and this story, when a fix names it, to
// its review.
func (t *transitionRun) folds() {
	const opens = "bug-fix-oneshot"
	slot := record.OutputPath(t.w, "planning-artifacts/s"+t.ask.Sprint)
	names, err := t.w.FS.ReadDir(slot)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.cannotRun("check-17", "mend what it names, then "+t.again(), "the one-shot fixes in %s cannot be listed: %v", base.ShownName(slot), err)
		return
	}
	for _, n := range names {
		slug, ok := strings.CutSuffix(n, ".md")
		if slug, ok = strings.CutPrefix(slug, opens); !ok || !strings.HasSuffix(n, ".md") || slug != "" && slug[0] != '-' {
			continue
		}
		t.arm("17", t.failure("17"), checks.SpawnFoldVerb, []string{checks.SpawnOutcomePreAdoption},
			slot+"/fold-architecture"+slug+".md", slot+"/"+n, "--ledger", record.SpawnLedgerPath(t.w))
		if slug == "" {
			continue
		}
		text, err := base.ReadPlain(t.w.FS, slot+"/"+n)
		if err != nil {
			t.cannotRun("check-17", "mend what it names, then "+t.again(), "%s cannot be read: %v", base.ShownName(slot+"/"+n), err)
		} else if transitionNamesStory(text, t.ask.Story) {
			t.arm("17", t.failure("17"), prov.CheckVerb, nil, t.ask.Story, "--require-skill", "bmad-review")
		}
	}
}

// arms runs the rows of the gate's table, which mints the nonce and opens the gate, then records row 22 at that
// nonce and fills the plan.
func (t *transitionRun) arms(row transitionRow) {
	g, review, err := t.gate1Reviews()
	switch {
	case err != nil:
		t.cannotRun("gate-run", "mend what it names, then "+t.again(), "%v", err)
		return
	case len(g.Forms) > 1:
		review = "multi-index"
	case g.Pass == 0:
		review = record.GatePlanNone
	}
	o := transitionArms(t.w, armsAsk{Gate: GateImplementation3, Sprint: t.ask.Sprint, Step: transitionStep, Base: t.ask.Base, Sha: t.sha,
		TranscriptDir: t.ask.Transcripts, Worktree: t.tree, Review: review, Stories: []string{t.ask.Story}, Story: t.ask.Index,
		Repaired: t.ask.Repaired, ByTransition: len(t.ask.Repaired) > 0})
	t.said = append(t.said, armsReused(o)...)
	if o.Exit != 0 {
		t.armsFailed(o)
		return
	}
	// Asked again: the rows ran the project's own commands, and the plan is about the commit they judged.
	now, there, err := t.commit("HEAD")
	if err == nil && !there {
		err = errors.New("it names no commit")
	}
	if err != nil {
		t.cannotRun("freeze", "mend what it names, then "+t.again(), "HEAD of %s cannot be asked after the gate's rows: %v", base.ShownName(t.tree), err)
		return
	}
	if now != t.sha {
		t.refuse("freeze", t.again()+", which judges the commit that is there now", "HEAD of %s moved from %s to %s while the gate's rows ran, so the plan would name a commit they did not judge; no plan is written, and gate 3 stays open until it is run again",
			base.ShownName(t.tree), transitionShort(t.sha), transitionShort(now))
		return
	}
	owed := strings.Join(o.LeadRows, " ")
	if owed == "" {
		owed = record.GatePlanNone
	}
	if !record.GatePlanAsideNonce(o.Nonce) {
		t.cannotRun("gate-run", t.again(), "%s ended with exit 0 and the nonce '%s'", ArmsVerb, oneLine(o.Nonce))
		return
	}
	if _, _, err := record.CheckpointRecord(t.w, o.Nonce, checkSpawnLedger, row.Verdict, oneLine(row.Note)); err != nil {
		t.cannotRun("check-22", "repair the ledger directory, then "+t.again(), "row 22 %s cannot be recorded at nonce %s: %v", row.Verdict, o.Nonce, err)
		return
	}
	t.plan.Nonce, t.plan.LeadRows, t.plan.Route = o.Nonce, owed, "gate3 adjudicator"
	if o.Worklist != "" {
		t.plan.Add(record.GatePlanWorklist, o.Worklist)
	}
	for _, r := range o.Rows {
		switch {
		case r.ID == "25" && r.Result == resPass:
			t.plan.Add(record.GatePlanSteering, r.Message)
		case r.ID == "25" && r.Result == resSkip:
			t.log("Check 25 SKIP: no transcript")
		case r.ID == "16" && r.Result == resSkip:
			t.log("Check 16 audited nothing: no in-scope hot-path file in %s..%s", t.ask.Base, transitionShort(t.sha))
		case (r.ID == "8" || r.ID == "10") && r.Result == resSkip:
			t.log("Check %s SKIP: %s", r.ID, r.Message)
		case r.ID == "H2" && r.Result == resPass:
			t.plan.Add(record.GatePlanH2, r.Message)
		}
	}
}

// armsFailed names each row that failed, with what mends it. No nonce was minted.
func (t *transitionRun) armsFailed(o armsOutcome) {
	failed := false
	for _, r := range o.Rows {
		if o.Exit != 1 || r.Result != resFail {
			continue
		}
		failed = true
		remedy := t.failure(r.ID)
		if r.ID == "16" {
			remedy = "take Check 16 through Gate Failure in the gate-validation step now, while no adjudicator runs; commit its repair in " + base.ShownName(t.tree) +
				", then " + t.again() + ": the freeze decides whether the gate-2 pin still holds, and when it refuses pin gate 2 again as it says"
		}
		t.refuse("check-"+r.ID, remedy, "%s: row %s failed (%s): %s", ArmsVerb, r.ID, r.Evidence, r.Message)
	}
	if !failed {
		t.cannotRun("gate-run", "mend what it names, then "+t.again(), "%s ended with exit %d and no failed row: %s", ArmsVerb, o.Exit, oneLine(o.Why))
	}
}
