package round

import (
	"strings"

	"ai-dlc/internal/base"
)

// mergeReviewCommitThere says whether the frozen sha is a commit of the worktree's repository. The error: git did
// not answer.
func mergeReviewCommitThere(w base.World, at mergeReviewFrozen) (there bool, err error) {
	sha, err := mergeGitCommit(w, at.Worktree, at.Sha)
	return sha != "", err
}

// mergeReviewObjectAt reads a file of ours at the frozen sha: the first of its two places the commit holds.
func mergeReviewObjectAt(w base.World, at mergeReviewFrozen, distPath string) mergeReviewObject {
	for _, p := range mergeReviewPlaces(distPath) {
		out := mergeGit(w, at.Worktree, "--literal-pathspecs", "ls-tree", "--full-tree", at.Sha, "--", p)
		if out.Err != nil || out.Exit != 0 {
			return mergeReviewObject{Path: p, Kind: mergeReviewKindUnknown, Err: mergeGitFailed(at.Worktree, out)}
		}
		o := mergeReviewObject{Path: p, Kind: mergeReviewKindOf(mergeGitLine(out))}
		if o.Kind == mergeReviewKindNone {
			continue
		}
		if o.Kind == mergeReviewKindFile {
			show := mergeGit(w, at.Worktree, "show", at.Sha+":"+p)
			if o.Text, o.Read = show.Stdout, show.Err == nil && show.Exit == 0; !o.Read {
				o.Err = mergeGitFailed(at.Worktree, show)
			}
		}
		return o
	}
	return mergeReviewObject{}
}

// mergeReviewFirstAt is mergeReviewObjectAt for a reader that asks only for text. found is false when the
// commit holds neither place; read is false when what it holds is no regular file or could not be printed.
func mergeReviewFirstAt(w base.World, at mergeReviewFrozen, distPath string) (path string, text []byte, found, read bool) {
	o := mergeReviewObjectAt(w, at, distPath)
	return o.Path, o.Text, o.Kind != mergeReviewKindNone, o.Read
}

// mergeReviewEngineAt answers whether the program at the frozen sha wrote `key=` into its markers. A sha that
// holds the Go tree did; else the shell writer's text says.
func mergeReviewEngineAt(w base.World, at mergeReviewFrozen) mergeReviewEngine {
	unreadable := mergeReviewEngine{State: mergeReviewEngineUnreadable}
	there, err := mergeReviewCommitThere(w, at)
	if !there || err != nil {
		unreadable.Err = err
		return unreadable
	}
	for _, p := range mergeReviewPlaces(mergeReviewGoTree) {
		entry, err := mergeGitEntry(w, at.Worktree, at.Sha, p)
		if err != nil {
			unreadable.Err = err
			return unreadable
		}
		if strings.HasPrefix(entry, "040000 tree ") {
			return mergeReviewEngine{State: mergeReviewEnginePresent, At: p}
		}
	}
	o := mergeReviewObjectAt(w, at, mergeReviewWaitFile)
	if o.Irregular() {
		return mergeReviewEngine{State: mergeReviewEraIrregular, At: o.Path, Why: mergeReviewIrregularWhy(at, o)}
	}
	if !o.Read {
		unreadable.Err = o.Err
		return unreadable
	}
	return mergeReviewEngine{State: mergeReviewEngineOf(o.Text), At: o.Path}
}

// mergeReviewSeverityAt answers whether the qa role file at the frozen sha declares severity containers.
func mergeReviewSeverityAt(w base.World, at mergeReviewFrozen) mergeReviewSeverityEra {
	unreadable := mergeReviewSeverityEra{State: mergeReviewEraUnreadable}
	there, err := mergeReviewCommitThere(w, at)
	if !there || err != nil {
		unreadable.Err = err
		return unreadable
	}
	o := mergeReviewObjectAt(w, at, mergeReviewRoleDir+"qa.md")
	if o.Irregular() {
		return mergeReviewSeverityEra{State: mergeReviewEraIrregular, Path: o.Path, Why: mergeReviewIrregularWhy(at, o)}
	}
	if !o.Read {
		unreadable.Err = o.Err
		return unreadable
	}
	return mergeReviewSeverityEra{State: mergeReviewSeverityOf(o.Text), Path: o.Path}
}

// mergeReviewAdvisorAt answers whether the role file the shards were briefed with prescribes the advisor line:
// the one tracked at the frozen sha, else the worktree's own copy. role is the gate's role file name.
func mergeReviewAdvisorAt(w base.World, at mergeReviewFrozen, role string) mergeReviewAdvisorEra {
	unread := mergeReviewAdvisorUnread(at, role)
	there, err := mergeReviewCommitThere(w, at)
	if err != nil {
		unread.Err = err
		return unread
	}
	if there {
		o := mergeReviewObjectAt(w, at, mergeReviewRoleDir+role)
		if o.Irregular() {
			return mergeReviewAdvisorEra{State: mergeReviewEraIrregular, Path: o.Path + " at " + at.Sha, Why: mergeReviewIrregularWhy(at, o)}
		}
		if o.Read {
			return mergeReviewAdvisorTracked(at, o.Path, o.Text)
		}
		if o.Kind != mergeReviewKindNone {
			unread.Err = o.Err
			return unread
		}
	}
	for _, p := range mergeReviewPlaces(mergeReviewRoleDir + role) {
		path := at.Worktree + "/" + p
		info, there, err := mergeStat(w, path)
		if err != nil {
			unread.Err = err
			return unread
		}
		if !there {
			continue
		}
		if !info.IsRegular {
			return mergeReviewAdvisorNoFile(at, path)
		}
		text, err := w.FS.ReadFile(path)
		if err != nil {
			unread.Err = err
			return unread
		}
		return mergeReviewAdvisorOnDisk(at, role, path, text)
	}
	return unread
}
