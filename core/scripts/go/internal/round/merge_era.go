package round

import (
	"fmt"

	"ai-dlc/internal/base"
)

const mergeEraQA = "qa.md"

// mergeEraTracked reads a role file as it stands at a commit, the installed place first. path is "" when neither
// place is tracked there. The error: git did not answer.
func mergeEraTracked(w base.World, repo, commit, role string) (text []byte, path string, err error) {
	for _, p := range mergeEraRolePaths(role) {
		entry, err := mergeGitEntry(w, repo, commit, p)
		if err != nil {
			return nil, "", err
		}
		if entry == "" {
			continue
		}
		out := mergeGit(w, repo, "show", commit+":"+p)
		if out.Err != nil || out.Exit != 0 {
			return nil, "", mergeGitFailed(repo, out)
		}
		return out.Stdout, p, nil
	}
	return nil, "", nil
}

// mergeEraDisk reads a role file on disk under a directory, the installed place first. at is "" when neither is
// there, and dir is true when what is there is a directory. The error: one that is there could not be read.
func mergeEraDisk(w base.World, under, role string) (text []byte, at string, dir bool, err error) {
	for _, p := range mergeEraRolePaths(role) {
		at := under + "/" + p
		st, there, err := mergeStat(w, at)
		if there && !st.IsDir {
			text, err = w.FS.ReadFile(at)
		}
		if err != nil {
			return nil, "", false, fmt.Errorf("cannot read %s: %v", at, err)
		}
		if there {
			return text, at, st.IsDir, nil
		}
	}
	return nil, "", false, nil
}

// mergeEraAt says whether the QA role file at a commit prescribes a line by one of the sentinels: held or legacy.
// A role file not tracked there is read on disk in the worktree; none when there is neither. Each caller decides
// what none means. The error: git did not answer, or a role file that is there could not be read.
func mergeEraAt(w base.World, worktree, commit string, sentinels ...string) (string, error) {
	eras, err := mergeErasAt(w, worktree, commit, sentinels)
	return eras[0], err
}

// mergeErasAt is mergeEraAt for several sets of sentinels, one answer for each, from one reading of the role file.
func mergeErasAt(w base.World, worktree, commit string, sets ...[]string) ([]string, error) {
	eras := make([]string, len(sets))
	text, path, err := mergeEraTracked(w, worktree, commit, mergeEraQA)
	if err == nil && path == "" {
		text, path, _, err = mergeEraDisk(w, worktree, mergeEraQA) // a directory there holds no text
	}
	for i, sentinels := range sets {
		eras[i] = mergeEraNone
		if err == nil && path != "" {
			eras[i] = mergeEraOf(text, sentinels...)
		}
	}
	return eras, err
}

// mergeEraQAAt reads a review repository's role file at a commit, else on disk there. commit "" reads the disk
// alone; repo "" finds nothing. The error is mergeEraAt's.
func mergeEraQAAt(w base.World, repo, commit, role string) (mergeEraRole, error) {
	if repo == "" {
		return mergeEraRole{}, nil
	}
	note := ""
	if commit != "" {
		text, path, err := mergeEraTracked(w, repo, commit, role)
		if err != nil {
			return mergeEraRole{}, err
		}
		if path != "" {
			return mergeEraRole{Found: true, Text: text, At: path + " at " + commit, Tracked: true}, nil
		}
		note = " (on disk, untracked at " + commit + ")"
	}
	text, at, dir, err := mergeEraDisk(w, repo, role)
	if err != nil || at == "" || dir {
		return mergeEraRole{}, err
	}
	return mergeEraRole{Found: true, Text: text, At: at + note}, nil
}
