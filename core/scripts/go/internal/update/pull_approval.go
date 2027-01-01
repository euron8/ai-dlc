package update

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// pullApprovalsName is the file of the bindings.
const pullApprovalsName = "merge-approvals"

// PullMergeApproval is `pull merge-approval`. Its theirs is the one the dirty snapshot of the pull names. An approval that it
// answers yes by is bound to that theirs.
func PullMergeApproval(w base.World, args []string) base.Result {
	if len(args) != 0 {
		fmt.Fprintf(w.Stderr, "usage: %s\n", NextStep(PullMergeApprovalVerb))
		return base.Result{Exit: 2}
	}
	var a pullApprovalAnswer
	if p, dir, err := pullProject(w); err != nil {
		a = pullApprovalUnknown(err.Error())
	} else if theirs, err := pullApprovalTheirs(w, dir); err != nil {
		a = pullApprovalUnknown(err.Error())
	} else {
		a = pullApproval(w, p, dir, theirs)
		if a.Unbound && theirs != "" {
			if err := pullApprovalBind(w, p, a, theirs); err != nil {
				a = pullApprovalUnknown(err.Error())
			} else {
				a = pullApproval(w, p, dir, theirs) // asked again: another worktree may have bound it first
			}
		}
	}
	fmt.Fprintln(w.Stdout, a.line())
	outcome := "undecided"
	switch a.Exit {
	case 0:
		outcome = "preapproved"
	case 1:
		outcome = "not-preapproved"
	}
	return base.Result{Exit: a.Exit, Values: map[string]string{"outcome": outcome}}
}

// pullApprovalTheirs is the theirs of the pull under way, "" with no dirty snapshot.
func pullApprovalTheirs(w base.World, dir string) (string, error) {
	path := dir + "/ai-dlc-pull/dirty-snapshot"
	text, there, err := pullReadThere(w, path)
	if err != nil || !there {
		return "", err
	}
	s, err := pullSnapshotParse(text)
	if err != nil {
		return "", fmt.Errorf("%s does not parse: %w", base.ShownName(path), err)
	}
	return s.Theirs, nil
}

// pullReadThere reads a file that may be absent. A link to nothing, and anything that is no plain file, is an
// error: it is there and cannot be read.
func pullReadThere(w base.World, path string) (text []byte, there bool, err error) {
	if _, err := w.FS.Lstat(path); err != nil {
		if base.NothingThere(err) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("%s cannot be read: %w", base.ShownName(path), err)
	}
	st, err := w.FS.Stat(path)
	if err == nil && !st.IsRegular {
		err = errors.New("it is not a plain file")
	}
	if err == nil {
		text, err = w.FS.ReadFile(path)
	}
	if err != nil {
		// Not wrapped with %w: a link to nothing must not read as an absent file further up.
		return nil, true, fmt.Errorf("%s cannot be read: %v", base.ShownName(path), err)
	}
	return text, true, nil
}

// pullApproval answers for a theirs, "" for none known. Only a whole, readable, well-formed history can say yes.
// dir is the git directory of p.
func pullApproval(w base.World, p Proj, dir, theirs string) pullApprovalAnswer {
	// The full name: the short one of a branch that shares its name with a tag starts with "heads/".
	out := p.Git(nil, "symbolic-ref", "-q", "HEAD")
	switch {
	case out.Err == nil && out.Exit == 1:
		return pullApprovalNo("the checkout is on no branch")
	case out.Err != nil || out.Exit != 0:
		return pullApprovalUnknown(pullGitFailed("symbolic-ref", out).Error())
	}
	if strings.HasPrefix(strings.TrimSuffix(string(out.Stdout), "\n"), "refs/heads/ai-dlc-update/untangle-") {
		return pullApprovalNo("an untangle branch is never covered")
	}

	return pullApprovalOf(w, p, dir, theirs)
}

// pullApprovalOf is pullApproval without the question of the branch: what the records say of a theirs.
func pullApprovalOf(w base.World, p Proj, dir, theirs string) pullApprovalAnswer {
	// The requests history must be there; the answers history beside it may be absent.
	for _, rel := range []string{pullRequestsRel, pullAnswersRel} {
		text, there, err := pullReadThere(w, w.Root+"/"+rel)
		switch {
		case err != nil:
			return pullApprovalUnknown(err.Error())
		case !there && rel == pullRequestsRel:
			return pullApprovalNo(rel + " cannot be read")
		case bytes.IndexByte(text, 0) >= 0:
			return pullApprovalUnknown(rel + " holds a NUL byte")
		}
	}
	list, err := record.DecHistRead(w, w.Root+"/"+pullRequestsRel)
	if err != nil {
		return pullApprovalUnknown(err.Error())
	}
	if !list.Whole {
		return pullApprovalUnknown(pullRequestsRel + " was not read whole")
	}
	session := w.Env("CLAUDE_CODE_SESSION_ID")
	return pullApprovalDecide(pullApprovalScan(list.Entries, session), session, theirs, func(heading string) (pullApprovalRows, error) {
		return pullApprovalLook(w, p, dir, session, heading)
	})
}

// pullApprovalLook reads the rows that bear on the entry. Earlier engines wrote the bindings in the worktree's own git
// directory, and a row there counts as one in the directory that the worktrees share.
func pullApprovalLook(w base.World, p Proj, dir, session, heading string) (rows pullApprovalRows, err error) {
	common, err := p.CommonDir()
	if err != nil {
		return rows, err
	}
	read := func(path string, take func(text []byte) (string, error)) (string, error) {
		text, _, err := pullReadThere(w, path)
		if err != nil {
			return "", err
		}
		got, err := take(text)
		if err != nil {
			return "", fmt.Errorf("%s does not parse: %w", base.ShownName(path), err)
		}
		return got, nil
	}
	bound := func(text []byte) (string, error) { return pullApprovalBound(text, heading) }
	if rows.Common, err = read(pullRunsFile(common, pullApprovalsName), bound); err != nil {
		return rows, err
	}
	if dir != common {
		if rows.Own, err = read(pullRunsFile(dir, pullApprovalsName), bound); err != nil {
			return rows, err
		}
	}
	if rows.Common == "" && rows.Own == "" {
		rows.Bare, err = read(record.UpdateBarePath(common), func(text []byte) (string, error) {
			return record.UpdateBareSince(text, session, base.FieldsAwk(heading)[0])
		})
	}
	return rows, err
}

// pullApprovalBind binds the approval that a rests on to theirs, when no row in the shared file does. The row goes in with
// one append, so that none of another worktree's is lost.
func pullApprovalBind(w base.World, p Proj, a pullApprovalAnswer, theirs string) error {
	if !a.Unbound {
		return nil
	}
	common, err := p.CommonDir()
	if err == nil {
		err = w.FS.Mkdir(pullRunsFile(common, ""), 0o755)
	}
	if err == nil {
		err = w.FS.Append(pullRunsFile(common, pullApprovalsName), []byte(a.Source+"\t"+theirs+"\n"), 0o644)
	}
	if err != nil {
		return fmt.Errorf("the operator's approval could not be bound to this pull: %w", err)
	}
	return nil
}

// pullApprovalResolved binds the approval of the update that looked theirs up, whatever the look-up then answers, and on
// any branch. Only a binding that could not be written is an error: an approval left unbound would cover a later update.
func pullApprovalResolved(w base.World, p Proj, dir, theirs string) error {
	a := pullApprovalOf(w, p, dir, theirs)
	if a.Exit == 2 {
		fmt.Fprintf(w.Stderr, "%s: whether an approval of the merge belongs to this update could not be told, so none is bound to it: %s\n", PullResolveVerb, base.ShownName(a.Reason))
	}
	return pullApprovalBind(w, p, a, theirs)
}
