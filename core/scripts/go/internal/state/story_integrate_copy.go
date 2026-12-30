package state

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"ai-dlc/internal/base"
)

// storyIntegrateTakeOut opens the message of the commit takeOut makes; the branch's name ends it.
const storyIntegrateTakeOut = "Take out the sprint branch's copy of the Dev Agent Record before the merge of "

// storyIntegrateCopyOut is what stands while the sprint branch's copies of a record are out of the tree for one merge.
type storyIntegrateCopyOut struct {
	head  string // HEAD before
	made  string // the commit that took them out, "" while it is not made
	files []string
	says  string // that commit's whole message
}

// copies is the story files of which the sprint branch changed nothing but a copy of the branch's own record
// (storyIntegrateCopied), and the merge base they are read from. git would merge such a copy beside the record it
// is a copy of, or stop on it.
func (r *storyIntegrateRun) copies(sha string) (from string, files []string, err error) {
	if len(r.a.Stories) == 0 {
		return "", nil, nil
	}
	bases, exit, err := storyIntegrateGit(r.w, r.top, "merge-base", "--all", r.head, sha)
	if err != nil || exit != 0 || !storyIntegrateSha(bases) { // none, or several: left to the merge
		return "", nil, err
	}
	changed := func(to string) (map[string]bool, error) {
		out, err := r.must("diff-tree", "-r", "-z", "--name-only", "--no-renames", "--diff-filter=M", "--ignore-submodules=all", bases, to, "--")
		got := map[string]bool{}
		for _, p := range strings.Split(out, "\x00") {
			got[p] = true
		}
		return got, err
	}
	ours, err := changed(r.head)
	if err != nil {
		return "", nil, err
	}
	theirs, err := changed(sha)
	if err != nil {
		return "", nil, err
	}
	for _, f := range r.a.Stories {
		p := strings.TrimPrefix(strings.TrimPrefix(f, r.top+"/"), "./")
		if !ours[p] || !theirs[p] || slices.Contains(files, p) {
			continue
		}
		var text [3]string
		for i, commit := range []string{bases, r.head, sha} {
			if text[i], _, err = r.blob(commit, p); err != nil {
				return "", nil, err
			}
		}
		if text[1] == text[2] {
			continue
		}
		commits, err := r.must("--literal-pathspecs", "log", "--format=%H", "--full-history", bases+".."+sha, "--", p)
		if err != nil {
			return "", nil, err
		}
		var held []string
		for _, c := range storyIntegrateLines(commits) {
			had, there, err := r.blob(c, p)
			if err != nil {
				return "", nil, err
			}
			if there {
				held = append(held, had)
			}
		}
		if storyIntegrateCopied(text[0], text[1], text[2], held) {
			files = append(files, p)
		}
	}
	return bases, files, nil
}

// takeOut puts those files back to the merge base's version in a commit of its own, so that the merge takes the
// story branch's file whole. giveBack takes the commit away again when the branch's merge is not made. A commit git
// refuses leaves the files as they were, and the merge as it would have been.
func (r *storyIntegrateRun) takeOut(branch, sha string, moved []string, taken *atomic.Pointer[storyIntegrateCopyOut]) error {
	from, files, err := r.copies(sha)
	if err != nil || len(files) == 0 {
		return err
	}
	if left := storyIntegrateSettled(r.w, r.top, moved); left != nil {
		return fmt.Errorf("before the merge of %s, %w", branch, left)
	}
	if err := r.still(); err != nil {
		return fmt.Errorf("before the merge of %s, %w", branch, err)
	}
	t := storyIntegrateCopyOut{head: r.head, files: files, says: storyIntegrateTakeOut + branch}
	taken.Store(&t)
	if _, err := r.must(append([]string{"--literal-pathspecs", "checkout", "-q", from, "--"}, files...)...); err != nil {
		return err
	}
	out := base.Git(r.w, r.top, "commit", "-q", "-m", t.says)
	if out.Err != nil || out.Exit != 0 {
		fmt.Fprintf(r.w.Stderr, "%s: the copy of the record was not taken out before the merge of %s (git commit: exit %d: %v %s)\n",
			StoryIntegrateVerb, branch, out.Exit, out.Err, base.ShownName(strings.TrimRight(string(out.Stderr), "\n")))
		return r.giveBack(r.w, taken)
	}
	made, err := r.commit("HEAD")
	if err != nil {
		return err
	}
	done := t // the stored one is the exit function's to read
	done.made = made
	taken.Store(&done)
	r.head = made
	return nil
}

// giveBack undoes takeOut, from what HEAD is now. It moves HEAD back only from the commit takeOut made, also when
// the run was stopped before that commit was recorded, known then by its parent and message. A merge git committed on top of it stands, with nothing
// taken back.
func (r *storyIntegrateRun) giveBack(w base.World, taken *atomic.Pointer[storyIntegrateCopyOut]) error {
	t := taken.Load()
	if t == nil {
		return nil
	}
	line, exit, err := storyIntegrateGit(w, r.top, "rev-list", "--parents", "-n", "1", "HEAD")
	fields := base.FieldsAwk(line)
	if err == nil && (exit != 0 || len(fields) == 0) {
		err = fmt.Errorf("git cannot tell what HEAD is (exit %d)", exit)
	}
	if err != nil {
		fields = []string{""}
	}
	now, parents := fields[0], fields[1:]
	says := "" // HEAD's message, asked for where the commit takeOut made was not recorded
	if err == nil && t.made == "" && now != t.head {
		says, exit, err = storyIntegrateGit(w, r.top, "log", "-1", "--format=%B", "HEAD")
		if err == nil && exit != 0 {
			err = fmt.Errorf("git cannot read HEAD's message (exit %d)", exit)
		}
	}
	reset := []string{"reset", "-q", "--keep", t.head}
	var undo []string // git's words that put the branch back, none when there is nothing to put back
	switch {
	case err != nil:
	case t.made == "" && now == t.head:
		undo = append([]string{"--literal-pathspecs", "checkout", "-q", t.head, "--"}, t.files...)
	case t.made == "" && len(parents) == 1 && parents[0] == t.head && strings.TrimRight(says, "\n") == t.says:
		undo = reset
	case t.made != "" && now == t.made:
		undo = reset
	case t.made != "" && len(parents) > 1 && parents[0] == t.made:
		// the merge stands
	default:
		err = errors.New("HEAD moved")
	}
	if err == nil && undo != nil {
		_, err = storyIntegrateMust(w, r.top, undo...)
	}
	if err != nil {
		return fmt.Errorf("the commit that took the record's copy out was not taken back, put HEAD at %s by hand: %w", t.head, err)
	}
	taken.Store(nil)
	return nil
}
