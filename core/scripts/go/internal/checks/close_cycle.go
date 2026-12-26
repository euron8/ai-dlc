package checks

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// CloseCycleCommits is `check cycle-commits [<branch>]`: each planning artifact the validation cycle log
// names has its review cycles, as rows of the log and as commits of the branch that the trunk does not have.
// Exit 1 with Values outcome=nothing-measured is a run that reached no verdict about the sprint under
// validation; cause says why. It is never a pass.
func CloseCycleCommits(w base.World, args []string) base.Result {
	branch, ok := closeCycleBranchArg(args)
	if !ok {
		return base.Usage(w, CloseCycleCommitsVerb)
	}
	logPath := record.OutputName + "/" + record.CloseCycleLogName
	log, found, err := record.CloseCycleLogRead(w)
	if err != nil {
		return base.Refuse(w, "%s: cannot read the validation cycle log: %v", CloseCycleCommitsVerb, err)
	}
	if !found {
		return closeCycleEnd(w, closeCycleNoLog(logPath))
	}
	if o := closeGit(w, w.Root, "rev-parse", "--git-dir"); o.Err != nil || o.Exit != 0 {
		return closeCycleGitBroken(w, "find a repository at "+base.ShownName(w.Root), o)
	}
	if branch == "" {
		// A branch with no commit yet still answers with its name for HEAD, and a non-zero exit.
		o := closeGit(w, w.Root, "rev-parse", "--abbrev-ref", "HEAD")
		branch = strings.TrimRight(string(o.Stdout), "\n")
		if o.Err != nil || branch == "" {
			return closeCycleGitBroken(w, "name the branch checked out", o)
		}
	}
	trunk := closeTrunk(w)
	o := closeGit(w, w.Root, "log", "--format=%H %s", "--end-of-options", trunk+".."+branch, "--")
	if o.Err != nil {
		return closeCycleGitBroken(w, "list the commits of "+trunk+".."+branch, o)
	}
	rng, text := closeCycleReadRange(o.Stdout)
	if !text {
		return base.Refuse(w, "%s: the commit subjects of %s..%s are not UTF-8 text", CloseCycleCommitsVerb, trunk, branch)
	}
	if o.Exit != 0 || len(rng.Commits) == 0 || closeCycleNoName(trunk) {
		total, err := closeCycleCount(w, branch)
		ofTrunk, errTrunk := closeCycleCount(w, trunk)
		if err != nil || errTrunk != nil {
			return base.Refuse(w, "%s: git could not count the commits of %s and %s: %v", CloseCycleCommitsVerb, branch, trunk, errors.Join(err, errTrunk))
		}
		noTrunk := closeCycleNoName(trunk) || ofTrunk == ""
		if o.Exit != 0 && total != "" && !noTrunk {
			return closeCycleGitBroken(w, "list the commits of "+trunk+".."+branch, o)
		}
		return closeCycleEnd(w, closeCycleEmptyRange(branch, trunk, total, noTrunk))
	}
	if len(log.Sections) == 0 {
		return closeCycleEnd(w, closeCycleNoSections(logPath, log.Lines))
	}
	sprint, err := closeCycleUnder(w, branch, log)
	if err != nil {
		return base.Refuse(w, "%s: cannot tell which sprint is under validation: %v", CloseCycleCommitsVerb, err)
	}
	f := closeCycleFacts{Branch: branch, Trunk: trunk, Log: log, LogPath: logPath, Range: rng, Sprint: sprint}
	exists := map[string]bool{}
	for _, group := range closeCycleToLook(f) {
		for _, sha := range group {
			if _, known := exists[sha]; !known {
				o := closeGit(w, w.Root, "cat-file", "-e", sha)
				if o.Err != nil {
					return closeCycleGitBroken(w, "look for commit "+sha, o)
				}
				exists[sha] = o.Exit == 0
			}
			if !exists[sha] {
				break
			}
		}
	}
	return closeCycleEnd(w, closeCycleJudge(f, exists))
}

// closeCycleUnder is the sprint under validation: the branch's name, then the implementation copy of the
// sprint status, then the planning copy, then the log's own newest section.
func closeCycleUnder(w base.World, branch string, log record.CloseCycleLog) (closeCycleSprint, error) {
	if s, ok := closeCycleBranchSprint(branch); ok {
		return s, nil
	}
	tree, err := record.SprintTree(w, w.Root)
	if err != nil {
		return closeCycleSprint{}, err
	}
	for _, view := range record.SprintViews {
		f, there, err := record.SprintRead(w, tree, view)
		if err != nil {
			return closeCycleSprint{}, err
		}
		s, found, bad := closeCycleStatusSprint(f, there, strings.TrimPrefix(record.SprintViewPath(tree, view), tree+"/"))
		if bad != "" {
			return s, fmt.Errorf("%s", bad)
		}
		if found {
			return s, nil
		}
	}
	newest, ok := closeCycleNewest(log)
	if !ok {
		return closeCycleSprint{}, fmt.Errorf("a section of the log names a sprint of more than %d digits", closeCycleDigitsMax)
	}
	return closeCycleSprint{newest, "the log's own newest section -- no branch name or sprint status file said"}, nil
}

// closeCycleCount is how many commits a name leads to, "" when it leads to none. An error is a git that did
// not run.
func closeCycleCount(w base.World, name string) (string, error) {
	o := closeGit(w, w.Root, "rev-list", "--count", "--end-of-options", name, "--")
	if o.Err != nil || o.Exit != 0 {
		return "", o.Err
	}
	return strings.TrimRight(string(o.Stdout), "\n"), nil
}

func closeCycleGitBroken(w base.World, what string, o base.Out) base.Result {
	why := strings.TrimRight(string(o.Stderr), "\n")
	if o.Err != nil {
		why = o.Err.Error()
	}
	return base.Refuse(w, "%s: git could not %s: %s", CloseCycleCommitsVerb, what, why)
}

func closeCycleEnd(w base.World, a closeCycleAnswer) base.Result {
	for _, ln := range a.Out {
		fmt.Fprintln(w.Stdout, ln)
	}
	for _, ln := range a.Err {
		fmt.Fprintln(w.Stderr, ln)
	}
	res := base.Result{Exit: a.Exit, Findings: a.Findings}
	if a.Cause != "" {
		res.Values = map[string]string{"outcome": closeCycleNothing, "cause": a.Cause}
	}
	return res
}
