package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// The record of the files that the remedies of the HARD rows wrote: does it stand, what joins it, what is told when it is dropped.

// pullHardStands says whether the record that was read still stands for the project as it is, and why not.
func pullHardStands(w base.World, p Proj, gitDir string, k pullKept, always []string) (ok bool, why string, err error) {
	if !k.HasHard {
		return false, "", nil
	}
	facts, err := pullHardFactsRead(w, p, gitDir, k, always)
	if err != nil {
		return false, "", err
	}
	ok, why = pullHardJudge(k.Hard, facts)
	return ok, why, nil
}

// pullHardAdd joins paths to the record, or starts one when the one that was read no longer stands. Without a snapshot there is no run
// to key a record on, and that is an error.
func pullHardAdd(w base.World, p Proj, gitDir string, k pullKept, theirs string, always, paths []string) error {
	if k.Snapshot.Run == "" {
		return errors.New("no snapshot names a run of this pull")
	}
	ok, why, err := pullHardStands(w, p, gitDir, k, always)
	if err != nil {
		return err
	}
	next := k.Hard
	if !ok {
		if why != "" {
			if err := pullHardDrop(w, p, gitDir, k, theirs, why); err != nil {
				return err
			}
		}
		head, err := pullHeadID(p)
		if err != nil {
			return err
		}
		next = pullHard{Known: true, Run: k.Snapshot.Run, Head: head}
	}
	next.Paths = append(append([]string(nil), next.Paths...), paths...)
	return w.FS.WriteFile(pullRunsFile(gitDir, "hard-remedies"), pullHardFormat(next), 0o644)
}

// pullHardLost says that the paths did not join the record.
func pullHardLost(w base.World, cause error, message string) {
	fmt.Fprintf(w.Stderr, "pull: %v\n%s\n", cause, message)
}

func pullHardFactsRead(w base.World, p Proj, gitDir string, k pullKept, always []string) (f pullHardFacts, err error) {
	f.Run = k.Snapshot.Run
	if f.Run == "" || !k.Hard.Known || k.Hard.Run != f.Run {
		return f, nil // it is decided; the rest is not asked
	}
	if f.Applied, err = pullApplyRan(w, gitDir, f.Run); err != nil {
		return f, err
	}
	if f.Head, err = pullHeadID(p); err != nil || f.Applied || f.Head == "" || k.Hard.Head == "" || f.Head == k.Hard.Head {
		return f, err
	}
	out := p.Git(nil, "merge-base", "--is-ancestor", k.Hard.Head, f.Head)
	if out.Err != nil {
		return f, out.Err
	}
	if f.Follows = out.Exit == 0; !f.Follows {
		return f, nil
	}
	out = p.Git(nil, "diff", "--name-only", "--no-renames", "-z", k.Hard.Head, f.Head)
	if out.Err != nil || out.Exit != 0 {
		return f, fmt.Errorf("the project's changes since the remedies were written could not be listed%s", distSaid(out))
	}
	if f.Changed, err = pullZeroSplit(out.Stdout); err != nil {
		return f, err
	}
	is := pullSet(always)
	globs, _, globErr := base.CoreGlobs(w)
	f.Upstream = func(p string) (core, told bool) {
		if name, here := strings.CutPrefix(p, "_bmad-output/ai-dlc-update/"); is[p] || (here && SelfupIsGateRecord(name)) {
			return true, true
		}
		if globErr != nil {
			return false, false
		}
		_, core = base.IsCore(globs, p)
		return core, true
	}
	return f, nil
}

// pullHardDrop records the remedies that are not carried over, for deliver to name. Of a path and its twin under core/ only the one
// that is there is a row.
func pullHardDrop(w base.World, p Proj, gitDir string, k pullKept, theirs, why string) error {
	var rows []pullDropped
	if k.DroppedFor == theirs {
		rows = k.Dropped
	}
	for _, rel := range k.Hard.Paths {
		_, there, err := p.Stat(rel)
		if err != nil {
			return err
		}
		if there {
			rows = append(rows, pullDropped{Path: rel, Why: why})
		}
	}
	path := pullRunsFile(gitDir, "hard-remedies.dropped")
	if err := w.FS.WriteFile(path, pullDroppedFormat(theirs, rows), 0o644); err != nil {
		return fmt.Errorf("%s could not be written: %w", base.ShownName(path), err)
	}
	return nil
}
