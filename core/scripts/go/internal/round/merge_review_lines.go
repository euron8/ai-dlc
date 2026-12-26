package round

import (
	"ai-dlc/internal/base"
)

// mergeReviewTracked is the paths a `Files:` line may name in one run: those tracked at the frozen sha and
// those the partition's range changes. git is asked once, by the first shard that names a file.
type mergeReviewTracked struct{ known map[string]bool }

// Check holds the entries of one file to the set. With no entry, or no frozen sha, there is nothing to ask.
func (t *mergeReviewTracked) Check(w base.World, at mergeReviewFrozen, entries []mergeReviewFileEntry, path, owner string) *mergeReviewRefusal {
	if len(entries) == 0 || at.Sha == "" {
		return nil
	}
	if t.known == nil {
		tree := mergeGit(w, at.Worktree, "-c", "core.quotePath=false", "ls-tree", "-r", "--name-only", at.Sha)
		diff := base.Out{Exit: 1}
		if tree.Err == nil && tree.Exit == 0 {
			diff = mergeGit(w, at.Worktree, "-c", "core.quotePath=false", "diff", "--name-only", "--no-renames", at.Base+".."+at.Sha)
		}
		if diff.Err != nil || diff.Exit != 0 {
			return mergeReviewFilesUnknown(at)
		}
		t.known = mergeReviewKnownPaths(tree.Stdout, diff.Stdout)
	}
	return mergeReviewFilesKnown(entries, t.known, path, owner, at)
}
