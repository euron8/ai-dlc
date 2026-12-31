package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// pullRunsFile is a file of the pull's own directory in the git directory.
func pullRunsFile(gitDir, name string) string { return gitDir + "/ai-dlc-pull/" + name }

// pullRunsSnapshot reads the dirty snapshot. found is false when there is none.
func pullRunsSnapshot(w base.World, gitDir string) (s pullSnapshot, found bool, err error) {
	path := pullRunsFile(gitDir, "dirty-snapshot")
	text, found, err := pullReadThere(w, path)
	if err != nil || !found {
		return pullSnapshot{}, false, err
	}
	if s, err = pullSnapshotParse(text); err != nil {
		return pullSnapshot{}, false, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	return s, true, nil
}

// pullRunLines are the row lines of apply.out and then finish.out of every run of this pull. from is the run
// the dirty snapshot names, "" with no snapshot or none named.
func pullRunLines(w base.World, gitDir, from string) ([]string, error) {
	dir := pullRunsFile(gitDir, "")
	names, err := w.FS.ReadDir(dir)
	if err != nil && !base.NothingThere(err) {
		return nil, fmt.Errorf("%s could not be listed: %w", base.ShownName(dir), err)
	}
	var out []string
	for _, n := range pullRunNames(names, from) {
		// A name that is a plain file holds neither: a file read under it is not there.
		run := pullRunsFile(gitDir, n)
		for _, f := range []string{"/apply.out", "/finish.out"} {
			text, _, err := pullReadThere(w, run+f)
			if err != nil {
				return nil, err
			}
			lines, err := pullRowLines(text)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", base.ShownName(run+f), err)
			}
			out = append(out, lines...)
		}
	}
	return out, nil
}

// pullRunRows are the rows of this pull's apply and finish runs, in the runs' order, a repeated row repeated.
func pullRunRows(w base.World, gitDir string) ([]ApplyRow, error) {
	s, _, err := pullRunsSnapshot(w, gitDir)
	if err != nil {
		return nil, err
	}
	lines, err := pullRunLines(w, gitDir, s.Run)
	if err != nil {
		return nil, err
	}
	return pullRowsOf(lines), nil
}

// pullNoteLines are this pull's NOTE rows as lines, each once, in byte order: those of the runs, and those of
// the restarted report's record when it names the dirty snapshot's theirs.
func pullNoteLines(w base.World, gitDir string) ([]string, error) {
	s, snap, err := pullRunsSnapshot(w, gitDir)
	if err != nil {
		return nil, err
	}
	runs, err := pullRunLines(w, gitDir, s.Run)
	if err != nil {
		return nil, err
	}
	path := pullRunsFile(gitDir, "report-restarted")
	text, found, err := pullReadThere(w, path)
	if err != nil {
		return nil, err
	}
	var restarted []string
	if found {
		r, err := pullRestartedParse(text)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", base.ShownName(path), err)
		}
		if snap && r.Theirs == s.Theirs {
			if restarted, err = pullRestartedLines(r); err != nil {
				return nil, fmt.Errorf("%s: %w", base.ShownName(path), err)
			}
		}
	}
	return pullNoteSet(runs, restarted), nil
}

// pullNoteRows are pullNoteLines as rows.
func pullNoteRows(w base.World, gitDir string) ([]ApplyRow, error) {
	lines, err := pullNoteLines(w, gitDir)
	if err != nil {
		return nil, err
	}
	return pullRowsOf(lines), nil
}

const pullApplyOut = "apply.out"

// pullApplyRan says whether an apply has started since the run that took the snapshot.
func pullApplyRan(w base.World, gitDir, from string) (bool, error) {
	names, err := w.FS.ReadDir(pullRunsFile(gitDir, ""))
	if err != nil {
		return false, err
	}
	for _, n := range pullRunNames(names, from) {
		if _, err := w.FS.Lstat(pullRunsFile(gitDir, n) + "/" + pullApplyOut); err == nil {
			return true, nil
		} else if !base.NothingThere(err) {
			return false, err
		}
	}
	return false, nil
}
