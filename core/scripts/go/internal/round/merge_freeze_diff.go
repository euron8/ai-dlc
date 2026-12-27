package round

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// mergeFreezeTree is a worktree as a plan or a caller names it, and its physical path: "" when it cannot be
// entered, and then nothing is asked there. Err is set when that is for another reason than that none is there.
type mergeFreezeTree struct {
	Given, At string
	Err       error
}

// mergeFreezeTreeAt resolves a worktree's path, a relative one from cwd.
func mergeFreezeTreeAt(w base.World, cwd, given string) mergeFreezeTree {
	t := mergeFreezeTree{Given: given}
	if given == "" {
		return t
	}
	w.Cwd = cwd
	at, err := mergePathDir(w, given)
	if t.At = at; mergePathExitOf(err) != 1 {
		t.Err = fmt.Errorf("the worktree %s cannot be read: %w", given, err)
	}
	return t
}

// mergeFreezeTreeHeld is the directory a worktree's path leads to, every name as its directory holds it: ""
// when there is none. Two paths that lead to one worktree give one answer here, however each names it. The
// error: the path could not be resolved for a reason other than a missing name.
func mergeFreezeTreeHeld(w base.World, cwd, given string) (string, error) {
	if given == "" {
		return "", nil
	}
	w.Cwd = cwd
	at, err := base.PhysicalPath(w.FS, cwd, given)
	if mergePathGone(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	is, err := mergeAdvPlaceIsDir(w, at)
	if err != nil || !is {
		return "", err
	}
	return at, nil
}

// git asks git in the worktree. Exit 128 when the worktree cannot be entered, as git answers.
func (t mergeFreezeTree) git(w base.World, args ...string) base.Out {
	if t.At == "" {
		return base.Out{Exit: 128}
	}
	return mergeGit(w, t.At, args...)
}

// has says whether the worktree holds a plain file at a path below it, links followed.
func (t mergeFreezeTree) has(w base.World, rel string) (bool, error) {
	if t.At == "" {
		return false, nil
	}
	return mergeAdvPlaceIsFile(w, t.At+"/"+rel)
}

// mergeFreezePast is "" when pin is an ancestor of head, else why that does not hold. The error: git did not
// answer.
func mergeFreezePast(w base.World, t mergeFreezeTree, head, pin string) (string, error) {
	if t.At != "" {
		is, known, err := mergeGitPast(w, t.At, pin, head)
		switch {
		case err != nil:
			return "", err
		case is:
			return "", nil
		case known:
			return mergeFreezeNotPastText(head, pin), nil
		}
	}
	out := t.git(w, "merge-base", "--is-ancestor", pin, head) // for the exit code the reason names
	if out.Err != nil {
		out.Exit = 127
	}
	return mergeFreezeCannotSayText(head, pin, out.Exit), nil
}

// mergeFreezeShow is a file's bytes at a commit; ok is false when no file is there. The error: git did not answer.
func mergeFreezeShow(w base.World, t mergeFreezeTree, sha, path string) (data []byte, ok bool, err error) {
	out := t.git(w, "show", sha+":"+path)
	if out.Err == nil && out.Exit == 0 {
		return out.Stdout, true, nil
	}
	entry, err := mergeGitEntry(w, t.At, sha, path)
	if kind := mergeReviewKindOf(entry); err != nil || kind == mergeReviewKindNone || kind == mergeReviewKindModule {
		return nil, false, err
	}
	return nil, false, mergeGitFailed(t.Given, out)
}

// mergeFreezeReads is the paths gate 3's Check 7 reads in the worktree at head, or why they are not known.
func mergeFreezeReads(w base.World, t mergeFreezeTree, head, pin, storyFile string) (reads map[string]bool, unknown string) {
	// The caller's GIT_DIR may rightly be the project's, and the check refuses it for a worktree beside the project.
	res := base.Call(base.GitWorld(w), MergeGate3ReadsVerb, MergeGate3ReadsTable, "--root", t.At, "--story-file", storyFile, "--base", pin, "--sha", head)
	list, given := res.Values["reads"]
	if res.Exit != 0 || !given {
		return nil, mergeFreezeReadsRefusal(string(res.Printed) + string(res.PrintedErr))
	}
	reads = map[string]bool{}
	for _, p := range strings.Split(list, "\n") {
		reads[p] = p != ""
	}
	return reads, ""
}

// mergeFreezeDiff is "" when the one diff pin..head, whatever the number of commits, changes only paths the
// freeze admits, else why not, naming the first other path. With a story file, that file may change outside
// what QA judged, and so may the paths Check 7 reads. idx is the story, "" when it is not known. The error: git
// did not answer.
func mergeFreezeDiff(w base.World, t mergeFreezeTree, head, pin, sprint, storyFile, idx string) (string, error) {
	out := t.git(w, "-c", "core.quotePath=false", "diff", "--raw", "--no-renames", pin, head)
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("git diff %s %s failed in %s", pin, head, t.Given)
	}
	var (
		asked   bool
		reads   map[string]bool
		unknown string
	)
	for _, c := range mergeFreezeChanges(string(out.Stdout)) {
		if storyFile != "" && c.Path == storyFile {
			if c.Mode == "100644" || c.Mode == "100755" {
				before, ok1, err1 := mergeFreezeShow(w, t, pin, storyFile)
				after, ok2, err2 := mergeFreezeShow(w, t, head, storyFile)
				if err := errors.Join(err1, err2); err != nil {
					return "", err
				}
				if ok1 && ok2 && mergeFreezeStorySame(before, after) {
					continue
				}
			}
			return mergeFreezeStoryText(head, pin, c), nil
		}
		if mergeFreezeAccepted(sprint, c.Mode, c.Path, idx) {
			continue
		}
		if storyFile != "" && !asked {
			asked = true
			reads, unknown = mergeFreezeReads(w, t, head, pin, storyFile)
		}
		if mergeFreezeReadable(c, reads) {
			continue
		}
		return mergeFreezePathText(head, pin, sprint, c, unknown), nil
	}
	return "", nil
}
