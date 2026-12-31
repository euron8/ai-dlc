package update

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

const pullCarriedFlag = "--carried-machinery-slice"

// PullFinish is `pull finish [--carried-machinery-slice] <base> <theirs>`: the applied tree is checked, and stamped when
// nothing is owed.
func PullFinish(w base.World, args []string) base.Result { return pullFinish(w, args, SelfupArtifacts) }

func pullFinish(w base.World, args []string, artifacts pullArtifacts) base.Result {
	args, carried := pullCarried(args)
	if len(args) != 2 {
		return pullUsage(w, PullFinishVerb, "["+pullCarriedFlag+"] <base> <theirs>")
	}
	pair, word, err := pullCommits(w, args[0], args[1])
	if word != "" {
		return pullRefuse(w, "finish "+word, 2, err)
	}
	if err := pullMidway(w, pair, "finish", "a finish would take what it has left in your files for the update's", carried); err != nil {
		return pullStop(w, "finish", err)
	}
	r, err := pullBegin(w, pair, true)
	if err != nil {
		return pullStop(w, "finish begin", err)
	}
	d := pair.release(w)
	// The session may have written blocks since the apply.
	taken, err := pullClassifyTaken(r, d, pair.theirs)
	if err == nil {
		err = pullArm(r, pair, "finish", artifacts)
	}
	if err != nil {
		return pullRefuse(w, "finish records", 2, err)
	}
	made := taken.Made
	pullDecided(w, made)
	if len(taken.Open) > 0 {
		var flags []string
		if carried {
			flags = []string{pullCarriedFlag}
		}
		return pullRefuse(w, "finish-side-unnamed", 1, pullUnnamed(taken.Open, applyRun(PullFinishVerb, append(flags, pair.from, pair.theirs)...)))
	}
	rep, err := ApplyFinish(w, ApplyRequest{Dist: d, Base: pair.from, Theirs: pair.theirs, Carried: carried, Reported: true, proj: pair.proj})
	out, keptErr := pullRowsKeep(r, "finish.out", rep.Rows)
	if err = errors.Join(err, keptErr); err != nil {
		if rep.Wrote {
			err = errors.Join(err, pullDecide(r, append(made, rep.Decisions...)))
		}
		return pullRefuse(w, "apply-finish", 2, pullSaidWrote(err, rep.Wrote))
	}
	outcome := rep.Outcome
	switch outcome {
	case ApplyMismatch:
		for _, row := range rep.Rows {
			fmt.Fprintln(w.Stdout, pullDecideLine(row.Code, row.Subject, "withheld"))
			fmt.Fprintln(w.Stderr, "pull: "+row.Detail)
		}
		return pullPending(w, "finish", ApplyWithheld)
	case ApplyWithheld, ApplyFinished:
	default:
		return pullRefuse(w, "apply-finish", 2, pullSaidWrote(fmt.Errorf("the finish answered %q", outcome), rep.Wrote))
	}
	lines, missing := pullFinishLines(rep.Rows)
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	pullDecided(w, rep.Decisions)
	made = append(made, rep.Decisions...)
	if outcome == ApplyFinished {
		made = append(made, pullEscalations(w)...)
	}
	// While the update is not finished, an override may be away for a moment, and nothing writes a row again that is dropped.
	if outcome == ApplyFinished || pullStampNames(r.Proj, pair.theirs) {
		err = pullDecisionsCarried(r.Proj, pair.theirs)
	}
	if err = errors.Join(err, pullDecide(r, made)); err != nil {
		if outcome == ApplyFinished {
			err = fmt.Errorf("the pull is finished and stamped, and its decisions were not all written: %w", err)
		}
		return pullRefuse(w, "decisions-write", 2, err)
	}
	if outcome == ApplyFinished {
		unlabelled := 0
		for _, row := range rep.Rows {
			switch row.Code {
			case applyToolUnmoved: // what the flag asked for was not done
				fmt.Fprintln(w.Stderr, "pull: "+row.Detail)
			case applyUnverified:
				if applySitedAt(row.Subject) == "" {
					continue
				}
				fmt.Fprintln(w.Stderr, "pull: "+base.ShownName(row.Subject)+": "+row.Detail)
			case "finish-label-owed": // it withholds nothing, and nothing else tells the way on
				if unlabelled++; unlabelled == 1 {
					fmt.Fprintln(w.Stderr, "pull: "+base.ShownName(row.Subject)+": "+row.Detail)
				}
			}
		}
		if unlabelled > 1 {
			fmt.Fprintf(w.Stderr, "pull: %d more heading(s) without a label, each with its way on, in %s\n", unlabelled-1, out)
		}
		return base.Result{Values: map[string]string{"outcome": outcome}}
	}
	count := ""
	if missing > 0 {
		count = fmt.Sprintf("%d declared core file(s) missing; ", missing)
	}
	fmt.Fprintf(w.Stderr, "pull: %sthe full text of each withheld row, with its remedy, is in %s\n", count, out)
	return pullPending(w, "finish", outcome)
}

// pullCarried takes the flag that a pull with the machinery slice gives in front.
func pullCarried(args []string) ([]string, bool) {
	if len(args) > 0 && args[0] == pullCarriedFlag {
		return args[1:], true
	}
	return args, false
}

func pullSaidWrote(err error, wrote bool) error {
	if wrote {
		return fmt.Errorf("%w. Files of the project were changed before this", err)
	}
	return err
}

// pullRowsKeep writes the rows of a run to its directory, where the later steps read what the pull did.
func pullRowsKeep(r *pullRun, name string, rows []ApplyRow) (at string, err error) {
	at = r.Dir + "/" + name
	text, err := pullRowsText(rows)
	if err != nil {
		return at, fmt.Errorf("%s was not written, for a row of it is refused: %w", base.ShownName(at), err)
	}
	if err := r.W.FS.WriteFile(at, []byte(text), 0o644); err != nil {
		return at, fmt.Errorf("%s could not be written: %w", base.ShownName(at), err)
	}
	return at, nil
}

// pullEscalations reports the escalation entries the next gate will fail. The words that may stand there are those of the
// release just written, which is why this comes after it. A file that cannot be judged is said, and stops nothing.
func pullEscalations(w base.World) []ApplyDecision {
	found, exit := checks.EscScan(w, w.Root, w.Root+"/"+pullEscPending)
	if exit != 0 && exit != 1 {
		fmt.Fprintln(w.Stdout, "SKIP pre-gate-repair the escalation file could not be judged")
		return nil
	}
	for i := range found {
		found[i].Path = pullEscPending
	}
	lines, made := pullEscRepairs(found)
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	return made
}
