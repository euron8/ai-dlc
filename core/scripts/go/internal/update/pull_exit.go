package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// pullArm comes before a step's first write in the project. Files that changed since the pull's last step are told of:
// the step takes them as the pull's. From here on every way out of the program, a signal included, leaves a record of
// what the pull wrote. An error is of the records or the tree, and then nothing is armed.
// The record is there before the step's first write, so that a run that is killed leaves one: without it the next step could not tell the
// edits made since. A finish or a merge before an apply has begun to write arms nothing: a record would name the operator's changed files,
// and an apply of a newer theirs would take it for an unfinished pull. Nor does it where the
// record is closed to it, whatever mark stands.
func pullArm(r *pullRun, pair pullPair, step string, artifacts pullArtifacts) error {
	theirs := pair.theirs
	kept, err := pullKeptRead(r.W, r.GitDir)
	if err != nil {
		return err
	}
	g, err := pullGatherNow(r.W, r.Proj, r.GitDir, kept.Snapshot, pair, artifacts)
	if err != nil {
		return err
	}
	if step != "apply" && kept.closed(theirs) {
		return nil
	}
	if step == "finish" && kept.Writes.Theirs == theirs && kept.Delivered == theirs {
		// With no mark there is nothing left to finish: what changed since the delivery is not the update's.
		if flying, err := record.StatefileApplying(r.W); err != nil || !flying {
			return err
		}
	}
	if kept.Writes.Theirs != theirs {
		begun, err := pullBegun(r, pair, kept.Snapshot)
		if err != nil || !begun && step != "apply" {
			return err
		}
		if begun { // by an earlier engine, or the record is gone
			fmt.Fprintln(r.W.Stdout, pullUnrecordedNote)
		}
	}
	if kept.Writes.Theirs == theirs {
		moved, err := pullMoved(r.Proj, g, kept.Snapshot, kept.Writes.Rows, pullEditsFor{Late: true, Added: true, Told: true})
		if err == nil && step == "apply" {
			var back []string
			if moved, back, err = pullNotShipped(r.Proj, pair, g.Now, moved); len(back) > 0 {
				var list strings.Builder
				for _, path := range back {
					list.WriteString(pullPathOut(path) + "\n")
				}
				if err := r.W.FS.WriteFile(r.Dir+"/put-back", []byte(list.String()), 0o644); err != nil {
					return err
				}
				fmt.Fprintln(r.W.Stdout, pullBackNote(back, "ai-dlc-pull/"+r.Name+"/put-back under the git dir"))
			}
		}
		if err != nil {
			return err
		}
		for _, m := range moved {
			fmt.Fprintln(r.W.Stdout, pullAbsorbedNote(m, step))
		}
		if err := pullRetake(r.W, r.GitDir, kept, theirs, step, moved); err != nil {
			return err
		}
	} else {
		if _, err := pullWritesSave(r.W, r.Proj, r.GitDir, g, kept.Snapshot, nil); err != nil {
			return err
		}
	}
	r.W.AtExit(func(w base.World) {
		if err := pullLeave(w, pair, artifacts); err != nil {
			fmt.Fprintf(w.Stderr, "pull: what this step wrote could not be recorded (%v). While this pull has not finished, %s takes the files as they are; after the finish, %s names those that changed and prints the command that takes them.\n", err, applyRun(PullFinishVerb, pair.from, pair.theirs)+applyCarriedHint, applyRun(PullRecordVerb, pair.from, pair.theirs))
		}
	})
	return nil
}

// pullLeave writes the record from what is on disk at that moment. It opens the project anew: at a signal the step's own
// World is spent. The snapshot is read again too, because the step may have taken it.
func pullLeave(w base.World, pair pullPair, artifacts pullArtifacts) error {
	pair.rel = nil // the step's reader asks through the step's World
	p, gitDir, err := pullProject(w)
	if err != nil {
		return err
	}
	snap, _, err := pullRunsSnapshot(w, gitDir)
	if err != nil {
		return err
	}
	g, err := pullGatherNow(w, p, gitDir, snap, pair, artifacts)
	if err == nil {
		_, err = pullWritesSave(w, p, gitDir, g, snap, nil)
	}
	return err
}

func pullGatherNow(w base.World, p Proj, gitDir string, snap pullSnapshot, pair pullPair, artifacts pullArtifacts) (pullGathered, error) {
	listed, err := artifacts(w, gitDir, pair.theirs)
	if err != nil {
		return pullGathered{}, err
	}
	return pullGather(w, p, gitDir, snap, pair, pullAlwaysOf(listed))
}
