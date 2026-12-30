package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// PullApply is `pull apply [--carried-machinery-slice] <base> <theirs>`: the release is brought into the project on a branch of
// its own. What it finds that has a recommended option it settles by that, and records. It never stamps.
func PullApply(w base.World, args []string) base.Result { return pullApply(w, args, SelfupArtifacts) }

func pullApply(w base.World, args []string, artifacts pullArtifacts) base.Result {
	args, carried := pullCarried(args)
	if len(args) != 2 {
		return pullUsage(w, PullApplyVerb, "["+pullCarriedFlag+"] <base> <theirs>")
	}
	pair, word, err := pullCommits(w, args[0], args[1])
	if word != "" {
		return pullRefuse(w, "apply "+word, 2, err)
	}
	var flags []string
	if carried {
		flags = []string{pullCarriedFlag}
	}
	command := func(verb string) string { return applyRun(verb, append(flags, pair.from, pair.theirs)...) }
	fmt.Fprintf(w.Stdout, "APPLY-STARTED pid=%d\n", w.Pid)
	p, gitDir := pair.proj, pair.gitDir
	// What a stopped push left would pass for the project's own edits.
	if again, stopped, err := selfupPushUnfinished(w, p, p.Root()); err != nil {
		return pullRefuse(w, "apply self-update-push", 2, err)
	} else if stopped {
		return pullStop(w, "apply", pullNo("apply-self-update-unfinished", "a push of the update's own program was stopped before its end. Run `%s` and then %s. Nothing was written.", again, command(PullApplyVerb)))
	}
	d := pair.release(w)
	if err := pullStampGate(w, p, gitDir, d, pair, "apply", flags...); err != nil {
		return pullStop(w, "apply stamp", err)
	}
	// A checkout ends a merge without a word, and leaves a series half done.
	if err := pullMidway(w, pair, "apply", "an apply would end it or write into the middle of it", carried); err != nil {
		return pullStop(w, "apply", err)
	}
	r, err := pullBegin(w, pair, true)
	if err != nil {
		return pullStop(w, "apply begin", err)
	}
	marked, err := pullOtherInFlight(w, d, pair)
	if err != nil {
		return pullStop(w, "apply begin", err)
	}
	// Ahead of the first write of any kind: what is the operator's, and whose the open questions and decisions are.
	always, err := pullApplySnapshot(r, pair, marked, artifacts, command(PullApplyVerb))
	if err != nil {
		return pullStop(w, "dirty-snapshot", err)
	}
	fmt.Fprintln(w.Stdout, "TIMING "+r.Dir+"/timing.tsv")
	region, err := pullReport(r, d, pair, true)
	if err != nil {
		return pullStop(w, "report", err)
	}
	var made []ApplyDecision // the blocks of the report are the finish's to read
	if hard := pullHardPrint(w, region); len(hard) > 0 {
		pullApplyRemedies(r, pair.theirs, always, hard)
		return pullPending(w, "apply", "hard")
	}

	if err := pullApplyBranch(r.Proj, d, pair.theirs, w); err != nil {
		return pullRefuse(w, "branch", 2, err)
	}
	if err := pullArm(r, pair, "apply", artifacts); err != nil {
		return pullRefuse(w, "apply records", 2, err)
	}
	// From here an apply has run: the next one holds the pull's files against what this one leaves.
	if err := w.FS.WriteFile(r.Dir+"/"+pullApplyOut, nil, 0o644); err != nil {
		return pullRefuse(w, "apply records", 2, err)
	}
	done := pullPhase(r, "apply", "apply")
	ask := ApplyRequest{Dist: d, Base: pair.from, Theirs: pair.theirs, Carried: carried, proj: r.Proj}
	rep, err := ApplyRun(w, ask)
	done()
	_, keptErr := pullRowsKeep(r, pullApplyOut, rep.Rows)
	if err = errors.Join(err, keptErr); err == nil && rep.Outcome != ApplyApplied && rep.Outcome != ApplyWithheld {
		return pullApplyStopped(r, rep, made)
	}
	made = append(made, rep.Decisions...)
	if err != nil {
		// What was decided about files already written is not decided again by the next run.
		if rep.Wrote {
			err = errors.Join(err, pullDecide(r, made))
		}
		return pullRefuse(w, "apply", 2, pullSaidWrote(err, rep.Wrote))
	}
	kept, err := pullApplyRows(r, ask, rep)
	// What was decided is kept whatever became of the rows: no later run decides it again.
	if err = errors.Join(err, pullDecide(r, append(made, kept...))); err != nil {
		return pullRefuse(w, "apply-rows", 2, pullSaidWrote(err, true))
	}
	fmt.Fprintln(w.Stdout, "NEXT "+NextStep(PullFinishVerb, append(flags, pair.from, pair.theirs)...))
	return base.Result{Values: map[string]string{"outcome": rep.Outcome}}
}

// pullOtherInFlight stops an apply while the pull of another release stands unfinished, or anything else does that the write would
// stop on: the questions, the branch and the records are still that pull's. marked: an apply of this release has begun.
func pullOtherInFlight(w base.World, d *Dist, pair pullPair) (marked bool, err error) {
	a, err := applyOpen(w, ApplyRequest{Dist: d, Base: pair.from, Theirs: pair.theirs, proj: pair.proj})
	if err != nil {
		return false, err
	}
	f, stop := a.flight()
	marked, there, err := a.marked()
	if stop != nil && err == nil && there && (!marked || f.stopped) {
		return false, &pullRefused{What: "apply-pull-unfinished", Exit: 1, Told: stop.Error()}
	}
	return marked, errors.Join(stop, err)
}

// marked: the mark of an apply that stands is of this release.
func (a *applyPull) marked() (marked, there bool, err error) {
	m, there, err := applyMarkerRead(a.w)
	if err != nil || !there {
		return false, there, err
	}
	wrote, err := a.trees(m.Theirs)
	if err != nil {
		return false, true, err
	}
	theirs, err := a.trees(a.refs.Theirs)
	return err == nil && wrote == theirs, true, err
}

// pullBegun: an apply of this release has begun to write here. Until one has, what changed in the project is the operator's.
func pullBegun(r *pullRun, pair pullPair, snap pullSnapshot) (bool, error) {
	if snap.Theirs == pair.theirs {
		return pullApplyRan(r.W, r.GitDir, snap.Run)
	}
	// An earlier engine may have begun it and left no snapshot.
	if _, there, err := applyMarkerRead(r.W); err != nil || !there {
		return false, err
	}
	a, err := applyOpen(r.W, ApplyRequest{Dist: pair.release(r.W), Base: pair.from, Theirs: pair.theirs, proj: r.Proj})
	if err != nil {
		return false, err
	}
	marked, _, err := a.marked()
	return marked, err
}

// pullApplySnapshot records the project's own changes, and drops what an earlier pull left in the questions and the decisions.
// A second apply of one pull takes no snapshot, and stops when a file the first one wrote was edited since.
func pullApplySnapshot(r *pullRun, pair pullPair, marked bool, artifacts pullArtifacts, again string) (always []string, err error) {
	w := r.W
	kept, err := pullKeptRead(w, r.GitDir)
	if err != nil {
		return nil, err
	}
	added, err := artifacts(w, r.GitDir, pair.theirs)
	if err != nil {
		return nil, err
	}
	always = pullAlwaysOf(added)
	took, err := pullSnapshotTake(r, kept, pair.theirs, again, marked, always, func(rows []pullStatusRow) ([]pullStatusRow, []byte, error) {
		rows, side, err := pullOwn(r.Proj, rows)
		return rows, pullOverridesFormat(pullOverridesRecord{Theirs: pair.theirs, Run: r.Name, Rows: side}), err
	})
	if err != nil {
		return nil, err
	}
	for _, l := range took.Rows {
		fmt.Fprintln(w.Stdout, l)
	}
	for _, l := range took.Told {
		fmt.Fprintln(w.Stderr, "pull: "+l)
	}
	if took.Step == pullSnapRetry {
		ran, err := pullApplyRan(w, r.GitDir, kept.Snapshot.Run)
		if err != nil {
			return nil, err
		}
		if ran {
			g, err := pullGather(w, r.Proj, r.GitDir, kept.Snapshot, pair, always)
			if err != nil {
				return nil, err
			}
			if _, err := pullWritesCheck(r.Proj, g, kept, pair, "apply", again); err != nil { // the note is for pullArm
				return nil, err
			}
		}
	}
	if err := pullEpoch(r, kept, pair.theirs, took); err != nil {
		return nil, err
	}
	return always, pullDeliveredGone(r, took)
}

// pullEpoch starts the questions and the decisions of a new theirs. Those of an undelivered pull go on where that pull is what
// this one continues: on its branch, or with its remedies carried over. Until an apply has begun to write, each one also drops the rows
// about an override that is no open change any more; one that the project committed by hand keeps its rows while the pull goes on. Where the
// texts say whether this pull carries a merge, a clean merge goes by that, and a settled conflict that is carried keeps its row.
// A release that is applied again after its delivery starts anew.
func pullEpoch(r *pullRun, kept pullKept, theirs string, took pullSnapTaken) error {
	goesOn := took.Step != pullSnapAgain &&
		(took.Carried || kept.DecidedFor == theirs || took.OnBranch && kept.DecidedFor != "" && kept.DecidedFor != kept.Delivered)
	if !goesOn || took.Step == pullSnapFresh {
		open, live, err := pullOverridesOpen(r.Proj)
		if err != nil {
			return err
		}
		// An override that was there, never committed, before this pull is the operator's, and the update leaves it out.
		snap, _, err := pullRunsSnapshot(r.W, r.GitDir)
		if err != nil {
			return err
		}
		own := map[string]bool{}
		for _, row := range snap.Rows {
			if at, ok := open[row.Path]; ok && at.New {
				delete(open, row.Path)
				own[row.Path] = true
			}
		}
		if !goesOn && kept.Delivered != "" {
			if err := pullMergesForget(r.Proj, kept.Delivered); err != nil {
				fmt.Fprintf(r.W.Stderr, "pull: the merges of the delivered update were not forgotten, so a row of one may stay: %v\n", err)
			}
		}
		merges := pullMergesOf(r.Proj, theirs)
		carries := func(path, digest string) pullCarriage {
			if own[path] {
				return pullCarryUnknown
			}
			v, _ := merges.carries(path, digest)
			return v
		}
		if err := pullLedgerKeep(r.Proj, func(row KeyLedgerRow) (bool, error) {
			goes := goesOn || row.Theirs == theirs
			if row.Family != keyConflictHunk {
				return goes, nil
			}
			if _, ok := open[row.Path]; ok || carries(row.Path, row.Digest) == pullCarryYes {
				return true, nil
			}
			now, _, err := r.Proj.Read(row.Path)
			// With the last commit moved, the project committed it by hand; as that commit has it, it was put back.
			return len(applyMarkLines(now, nil)) > 0 || goes && took.Step != pullSnapAgain && !live[row.Path], err
		}); err != nil {
			return err
		}
		if err := pullDecisionsKeep(r.Proj, goesOn, func(d ApplyDecision) bool {
			if d.Kind == "override-drift" && d.Decider == "script" { // another is a word of the session's
				at := applyUnshown(d.Path)
				if v := carries(at, d.Digest); v != pullCarryUnknown {
					return v == pullCarryYes
				}
				_, there, err := r.Proj.Read(at)
				return open[at].There || goesOn && !live[at] && (there || err != nil)
			}
			return goesOn
		}); err != nil {
			return err
		}
	}
	if took.Carried || kept.DecidedFor == theirs {
		return nil
	}
	return r.W.FS.WriteFile(pullRunsFile(r.GitDir, "decisions-theirs"), []byte(theirs+"\n"), 0o644)
}

// pullDecisionsKeep drops the rows of the decisions that keep does not want. strict refuses a file with a line that is no decision.
func pullDecisionsKeep(p Proj, strict bool, keep func(ApplyDecision) bool) error {
	return pullDecisionsEach(p, strict, func(d ApplyDecision) (ApplyDecision, bool) { return d, keep(d) })
}

// pullDecisionsEach is that, with each row as each gives it.
func pullDecisionsEach(p Proj, strict bool, each func(ApplyDecision) (ApplyDecision, bool)) error {
	text, there, err := p.Read(KeyDecisionsRel)
	if err != nil || !there {
		return err
	}
	if _, err := pullDecisionPaths(text); err != nil && strict {
		return fmt.Errorf("%s: %w. Mend that line, then run this step again", KeyDecisionsRel, err)
	}
	out := ApplyDecisionHead + "\n"
	for _, l := range strings.Split(string(text), "\n") {
		d, ok := ApplyDecisionParse(l)
		if !ok || l == ApplyDecisionHead {
			continue
		}
		now, stays := each(d)
		if !stays {
			continue
		}
		if now != d {
			var err error
			if l, err = ApplyDecisionLine(now); err != nil {
				return err
			}
		}
		out += l + "\n"
	}
	if out == string(text) {
		return nil
	}
	return pullPut(p, KeyDecisionsRel, []byte(out))
}

// pullOpenOverride is an override with an open change. There: its file is there. New: the last commit does not have it.
type pullOpenOverride struct{ There, New bool }

// pullOverridesOpen is the overrides that a pull wrote and that differ from the last commit: what became of a merge in one is this pull's
// to record. live is every override that a pull changed and whose last commit has not moved since.
func pullOverridesOpen(p Proj) (open map[string]pullOpenOverride, live map[string]bool, err error) {
	rows, err := OvrLive(p)
	if err != nil {
		return nil, nil, err
	}
	open, live = map[string]pullOpenOverride{}, map[string]bool{}
	for _, r := range rows {
		live[r.Path] = live[r.Path] || r.Ours != r.Resolved // a stamp that changed nothing says nothing of the merge
		now, there, err := p.Read(r.Path)
		if err != nil {
			return nil, nil, err
		}
		if !there {
			if r.Head != "-" {
				open[r.Path] = pullOpenOverride{}
			}
			continue
		}
		blob, err := ovrStore(p, now)
		if err == nil {
			blob, err = ovrCommitted(p, r.Path, blob)
		}
		if err != nil {
			return nil, nil, err
		}
		if blob != r.Head {
			open[r.Path] = pullOpenOverride{There: true, New: r.Head == "-"}
		}
	}
	return open, live, nil
}

// pullLedgerKeep drops the rows of the ledger that keep does not want.
func pullLedgerKeep(p Proj, keep func(KeyLedgerRow) (bool, error)) error {
	unlock, err := keyHold(p, "asks")
	if err != nil {
		return err
	}
	defer unlock()
	rows, err := KeyLedgerRead(p)
	if err != nil {
		return err
	}
	var text strings.Builder
	cut := false
	for _, row := range rows {
		stays, err := keep(row)
		if err != nil {
			return err
		}
		if !stays {
			cut = true
			continue
		}
		line, err := keyLine(row.Family, row.Path, row.Digest, row.State, row.Theirs)
		if err != nil {
			return err
		}
		text.WriteString(line)
	}
	if !cut {
		return nil
	}
	dir, err := keyDir(p)
	if err != nil {
		return err
	}
	return p.w.FS.WriteFile(dir+"/"+keyLedger, []byte(text.String()), 0o644)
}

// pullApplyRemedies records the files that the remedies of the HARD rows write: they are the pull's.
func pullApplyRemedies(r *pullRun, theirs string, always []string, hard []ReportRow) {
	const lost = "pull: a remedy made before a theirs change may be left out of deliver's commit"
	var paths []string
	for _, row := range hard {
		if row.Path == "" {
			continue
		}
		paths = append(paths, row.Path)
		if at, ok := base.MapToInstalled("core/" + strings.TrimPrefix(row.Path, "core/")); ok {
			paths = append(paths, at)
		}
	}
	kept, err := pullKeptRead(r.W, r.GitDir)
	if err == nil {
		err = pullHardAdd(r.W, r.Proj, r.GitDir, kept, theirs, always, paths)
	}
	if err != nil {
		pullHardLost(r.W, err, lost)
	}
}

// pullApplyBranch puts the project on a branch for the pull. One that is on such a branch stays there.
func pullApplyBranch(p Proj, d *Dist, theirs string, w base.World) error {
	on, err := pullBranch(p)
	if err != nil || strings.HasPrefix(on, pullBranchPrefix) {
		return err
	}
	text, _, err := d.Show(theirs, "VERSION")
	if err != nil {
		return err
	}
	name := strings.Join(base.FieldsAwk(string(text)), "")
	if name == "" {
		name = theirs[:12]
	}
	out := p.Git(nil, "checkout", "-q", "-b", pullBranchPrefix+name+"-reconcile-"+w.Now().UTC().Format("20060102T150405Z"))
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("the pull's branch could not be made%s", distSaid(out))
	}
	return nil
}

// pullApplyStopped is an apply that stopped ahead of its end, and why.
func pullApplyStopped(r *pullRun, rep ApplyReport, made []ApplyDecision) base.Result {
	w := r.W
	if rep.Wrote {
		if err := pullDecide(r, append(made, rep.Decisions...)); err != nil {
			return pullRefuse(w, "apply", 2, pullSaidWrote(err, true))
		}
	}
	if rep.Cause != "" {
		fmt.Fprintln(w.Stderr, strings.TrimRight(rep.Cause, "\n"))
	}
	for _, row := range rep.Rows {
		if line, err := ApplyRowLine(row); err == nil {
			fmt.Fprintln(w.Stdout, line)
		}
	}
	switch rep.Outcome {
	case ApplyReportMismatch, ApplyAlreadyApplied, ApplyGoTreeConflict:
	default:
		return pullRefuse(w, "apply", 2, pullSaidWrote(fmt.Errorf("the apply answered %q", rep.Outcome), rep.Wrote))
	}
	said := "nothing of the release was written"
	if rep.Wrote {
		said = "files of the release were written before this stop, and the pull is not finished: settle the rows above, then run the same command again"
	}
	return pullRefuse(w, "apply-"+rep.Outcome, 1, errors.New(said))
}

// pullApplyRows prints what the session owes and what was decided, and gives the decision on each file that the release gives up and
// that stays.
func pullApplyRows(r *pullRun, req ApplyRequest, rep ApplyReport) (kept []ApplyDecision, err error) {
	w := r.W
	for _, row := range rep.Rows {
		if row.Kind == ApplyWorklist && row.Code == applyMergeCode {
			fmt.Fprintln(w.Stdout, pullWorkClassify(row.Subject))
		}
	}
	dropped, err := ApplyDroppedAsks(w, req)
	if err != nil {
		return nil, err
	}
	for _, f := range dropped {
		if err := pullAskKeep(r.Proj, f.Ask, f.Path, req.Theirs); err != nil {
			return nil, err
		}
	}
	if kept, err = ApplyKept(w, req); err != nil {
		return nil, err
	}
	for _, row := range rep.Rows {
		if (row.Kind == ApplyWorklist || row.Kind == ApplyDecide) && row.Code != applyMergeCode && row.Code != applyKeptCode && row.Code != "deletion" {
			fmt.Fprintln(w.Stdout, pullDecideLine(row.Code, row.Subject, "pending"))
		}
	}
	pullDecided(w, append(slices.Clone(rep.Decisions), kept...))
	return kept, nil
}

// pullDecided prints a line for each decision.
func pullDecided(w base.World, made []ApplyDecision) {
	for _, m := range made {
		fmt.Fprintln(w.Stdout, pullDecideLine(m.Kind, m.Path, m.Verdict))
	}
}

// pullMidway refuses a step in the middle of an operation of git. would is what the step would do there.
func pullMidway(w base.World, pair pullPair, step, would string, carried bool) error {
	what, err := pullOpen(w, pair.gitDir)
	if err != nil {
		return pullUnknown(step+"-midway", err)
	}
	if what == "" {
		return nil
	}
	state, way := "in progress", "Finish it or abort it first. "+pullAbort
	if what == pullSeries {
		state, way = "not ended", pullSeriesEnd()
	}
	args := []string{pair.from, pair.theirs}
	if carried {
		args = append([]string{pullCarriedFlag}, args...)
	}
	return pullNo(step+"-midway", "a %s is %s in the project, and %s. Nothing was written. %s Then run %s.", what, state, would, way, applyRun("pull "+step, args...))
}
