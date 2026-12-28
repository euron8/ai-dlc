package update

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
)

// PullMerge is `pull merge <base> <theirs> <override>`: what theirs changed in the core text an override replaces is
// merged into the override. A conflict stays in the file as marks and becomes a question.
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
	r, err := pullBegin(w, true)
	if err != nil {
		return pullStop(w, "merge begin", err)
	}
	rel, err := applyReadoptFile(r.Proj, args[2])
	if err != nil {
		return pullRefuse(w, "readopt-override", 2, err)
	}
	if err := pullArm(r, pair, "merge", artifacts); err != nil {
		return pullRefuse(w, "merge records", 2, err)
	}
	m, err := ApplyReadoptMerge(w, ApplyRequest{Dist: DistOpen(w, pair.dist), Base: pair.from, Theirs: pair.theirs}, rel)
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
	switch m.Outcome {
	case ApplyMerged:
		fmt.Fprintf(w.Stdout, "DECIDE override-drift %s merged\n", base.ShownName(rel))
		if err := pullDecide(r, []ApplyDecision{{Kind: "override-drift", Path: rel, Digest: m.Blob, Decider: "script", Verdict: "merged", Evidence: "pull merge: clean 3-way merge"}}); err != nil {
			return pullRefuse(w, "decisions-write", 2, fmt.Errorf("the override was merged, and the decision was not written: %w", err))
		}
		return base.Result{Values: map[string]string{"outcome": "merged"}}
	case ApplyConflict:
		if err := pullAskPrint(w, r.Proj, []ApplyAsk{{Family: keyConflictHunk, Path: rel, Digest: m.Digest}}, nil, nil); err != nil {
			return pullRefuse(w, "merge-ledger", 2, err)
		}
		return pullPending(w, "merge", "conflict")
	case ApplyStub:
		return pullPending(w, "merge", "pointer-stub")
	case ApplyRefused:
		return pullRefuse(w, "readopt-override", 1, errors.New("the override cannot be merged as it stands; the row above says what to do. Nothing was written."))
	}
	return pullRefuse(w, "readopt-override", 2, fmt.Errorf("the merge answered %q", m.Outcome))
}
