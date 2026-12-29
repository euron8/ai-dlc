package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// PullMerge is `pull merge <base> <theirs> <override>`: what theirs changed in the core text an override replaces is
// merged into the override. A conflict stays in the file as marks, for the session to settle.
func PullMerge(w base.World, args []string) base.Result {
	return pullMergeStep(w, args, SelfupArtifacts)
}

func pullMergeStep(w base.World, args []string, artifacts pullArtifacts) base.Result {
	if len(args) != 3 || args[2] == "" {
		return pullUsage(w, PullMergeVerb, "<base> <theirs> <override>")
	}
	pair, word, err := pullCommits(w, args[0], args[1])
	if word != "" {
		return pullRefuse(w, "merge "+word, 2, err)
	}
	r, err := pullBegin(w, pair, true)
	if err != nil {
		return pullStop(w, "merge begin", err)
	}
	rel, err := applyReadoptFile(r.Proj, args[2])
	if err != nil {
		return pullRefuse(w, "readopt-override", 2, err)
	}
	open, _, err := pullOverridesOpen(r.Proj)
	anew := false
	if err == nil { // the record of the writes takes the mark of a delivery away
		anew, err = pullDeliveredBefore(r, pair.theirs)
	}
	if err == nil {
		err = pullArm(r, pair, "merge", artifacts)
	}
	if err != nil {
		return pullRefuse(w, "merge records", 2, err)
	}
	// Judged before this merge changes the text.
	merges := pullMergesOf(r.Proj, pair.theirs)
	stays := func(digest string) bool { v, _ := merges.carries(rel, digest); return v == pullCarryYes }
	kept := map[string]bool{}
	for _, row := range merges.rows {
		kept[row.Digest] = row.Path == rel && stays(row.Digest) || kept[row.Digest]
	}
	before, err := OvrBefore(r.Proj, rel)
	if err != nil {
		return pullRefuse(w, "merge records", 2, err)
	}
	m, err := ApplyReadoptMerge(w, ApplyRequest{Dist: pair.release(w), Base: pair.from, Theirs: pair.theirs}, rel)
	for _, row := range m.Rows {
		line, lineErr := ApplyRowLine(row)
		if lineErr != nil {
			return pullRefuse(w, "merge-relay", 2, errors.Join(err, lineErr))
		}
		fmt.Fprintln(w.Stdout, line)
	}
	if err != nil {
		if m.Wrote {
			err = fmt.Errorf("%w. %s was changed before this", err, base.ShownName(rel))
		}
		return pullRefuse(w, "readopt-override", 2, err)
	}
	if m.Outcome == ApplyMerged || m.Outcome == ApplyConflict {
		if anew {
			if err := pullDeliveredDrop(r.Proj, w, pair.theirs, m.Digest, open); err != nil {
				return pullRefuse(w, "decisions-write", 2, fmt.Errorf("the override was merged, and the rows of the delivered update were not dropped: %w", err))
			}
		}
		row := pullMergeRow{Path: rel, Digest: m.Digest, Before: before, After: "-", Theirs: pair.theirs, Head: "-"}
		if head, err := pullHeadID(r.Proj); err == nil && head != "" {
			row.Head = head
		}
		if m.Outcome == ApplyMerged {
			row.Digest, row.After = m.Blob, m.Blob
		}
		if err := pullMergeRecordEdit(r.Proj, func(rows []pullMergeRow) []pullMergeRow { return pullMergeRowsAdd(rows, row) }); err != nil {
			fmt.Fprintf(w.Stderr, "pull: the merge was not noted, so the decisions may keep its row after it is put back, or lose it when it is committed by hand. A damaged record can be deleted: %v\n", err)
		}
	}
	if _, on := open[rel]; !on && (m.Outcome == ApplyMerged || m.Outcome == ApplyConflict) {
		if err := pullMergedBefore(r.Proj, rel, m.Digest, kept); err != nil {
			return pullRefuse(w, "decisions-write", 2, fmt.Errorf("the override was merged, and the rows of an earlier merge were not dropped: %w", err))
		}
	}
	switch m.Outcome {
	case ApplyMerged:
		fmt.Fprintf(w.Stdout, "DECIDE override-drift %s merged\n", base.ShownName(rel))
		if err := pullDecide(r, []ApplyDecision{{Kind: "override-drift", Path: rel, Digest: m.Blob, Decider: "script", Verdict: "merged", Evidence: "pull merge: clean 3-way merge"}}); err != nil {
			return pullRefuse(w, "decisions-write", 2, fmt.Errorf("the override was merged, and the decision was not written: %w", err))
		}
		return base.Result{Values: map[string]string{"outcome": "merged"}}
	case ApplyConflict:
		fmt.Fprintln(w.Stdout, pullDecideLine(keyConflictHunk, base.ShownName(rel), "pending"))
		fmt.Fprintln(w.Stderr, "pull: "+pullConflictWords(rel, m.Line))
		return pullPending(w, "merge", "conflict")
	case ApplyStub:
		return pullPending(w, "merge", "pointer-stub")
	case ApplyRefused:
		return pullRefuse(w, "readopt-override", 1, errors.New("the override cannot be merged as it stands; the row above says what to do. Nothing was written."))
	}
	return pullRefuse(w, "readopt-override", 2, fmt.Errorf("the merge answered %q", m.Outcome))
}

// pullMergedBefore drops the rows about an override that had no open change when this merge began: they are of an
// update that was committed, or of a merge that was taken back. digest is this merge's own conflict, "" for none. kept is the merges that this update
// carries though the project committed them.
func pullMergedBefore(p Proj, rel, digest string, kept map[string]bool) error {
	if err := pullLedgerKeep(p, func(row KeyLedgerRow) (bool, error) {
		return row.Family != keyConflictHunk || row.Path != rel || row.Digest == digest || kept[row.Digest], nil
	}); err != nil {
		return err
	}
	return pullDecisionsKeep(p, true, func(d ApplyDecision) bool {
		made := d.Kind == "override-drift" && d.Decider == "script" || d.Kind == keyConflictHunk
		return !made || applyUnshown(d.Path) != rel || kept[d.Digest]
	})
}

// pullDeliveredBefore says that a merge for theirs belongs to a new pull: the one before it was delivered, and the project is on another
// branch than that one's.
func pullDeliveredBefore(r *pullRun, theirs string) (bool, error) {
	kept, err := pullKeptRead(r.W, r.GitDir)
	if err != nil || kept.Delivered != theirs {
		return false, err
	}
	on, err := pullBranch(r.Proj)
	return err == nil && !strings.HasPrefix(on, pullBranchPrefix), err
}

// pullDeliveredDrop drops the rows about overrides that the delivered pull left. digest is the conflict of the merge just made.
func pullDeliveredDrop(p Proj, w base.World, theirs, digest string, open map[string]pullOpenOverride) error {
	if err := pullLedgerKeep(p, func(row KeyLedgerRow) (bool, error) {
		_, on := open[row.Path]
		return on || row.Family != keyConflictHunk || row.Theirs != theirs || row.Digest == digest, nil
	}); err != nil {
		return err
	}
	if err := pullDecisionsKeep(p, true, func(d ApplyDecision) bool {
		_, on := open[applyUnshown(d.Path)]
		return on || d.Kind != keyConflictHunk && (d.Kind != "override-drift" || d.Decider != "script")
	}); err != nil {
		return err
	}
	if err := pullMergesForget(p, theirs); err != nil {
		fmt.Fprintf(w.Stderr, "pull: the merges of the delivered update were not forgotten, so a row of one may stay: %v\n", err)
	}
	return nil
}
