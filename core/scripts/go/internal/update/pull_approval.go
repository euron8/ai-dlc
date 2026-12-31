package update

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// PullMergeApproval is `pull merge-approval`. Its theirs is the one the dirty snapshot of the pull names.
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
	return pullApprovalDecide(pullApprovalScan(list.Entries, session), session, theirs, func(heading string) (string, error) {
		path := dir + "/ai-dlc-pull/merge-approvals"
		text, _, err := pullReadThere(w, path)
		if err != nil {
			return "", err
		}
		bound, err := pullApprovalBound(text, heading)
		if err != nil {
			return "", fmt.Errorf("%s does not parse: %w", base.ShownName(path), err)
		}
		return bound, nil
	})
}
