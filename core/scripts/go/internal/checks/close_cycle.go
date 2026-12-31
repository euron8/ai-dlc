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
	if _, err := base.OwnGitDir(w, w.Root); err != nil {
		return base.Refuse(w, "%s: %v", CloseCycleCommitsVerb, err)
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
		return closeCycleGitBroken(w, "list the commits of "+base.ShownName(trunk)+".."+base.ShownName(branch), o)
	}
	rng, text := closeCycleReadRange(o.Stdout)
	if !text {
		return base.Refuse(w, "%s: the commit subjects of %s..%s are not UTF-8 text", CloseCycleCommitsVerb, base.ShownName(trunk), base.ShownName(branch))
	}
	if o.Exit != 0 || len(rng.Commits) == 0 || closeCycleNoName(trunk) {
		total, err := closeCycleCount(w, branch)
		ofTrunk, errTrunk := closeCycleCount(w, trunk)
		if err != nil || errTrunk != nil {
			return base.Refuse(w, "%s: git could not count the commits of %s and %s: %s", CloseCycleCommitsVerb, base.ShownName(branch), base.ShownName(trunk), base.ShownName(errors.Join(err, errTrunk).Error()))
		}
		noTrunk := closeCycleNoName(trunk) || ofTrunk == ""
		if o.Exit != 0 && total != "" && !noTrunk {
			return closeCycleGitBroken(w, "list the commits of "+base.ShownName(trunk)+".."+base.ShownName(branch), o)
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
	var shas []string
	for _, group := range closeCycleToLook(f) {
		shas = append(shas, group...)
	}
	exists, o, ok := closeCycleThere(w, shas)
	if !ok {
		return closeCycleGitBroken(w, "look for the commits that the log cites", o)
	}
	return closeCycleEnd(w, closeCycleJudge(f, exists))
}

// closeCycleThere says which of the ids name a commit of the repository. ok is false when git did not say it of each:
// it ends with 0 also for an id that names none, or several.
func closeCycleThere(w base.World, shas []string) (exists map[string]bool, o base.Out, ok bool) {
	exists = map[string]bool{}
	if len(shas) == 0 {
		return exists, o, true
	}
	// With "^{commit}", for without it git calls a commit whose file it cannot read missing.
	o = w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "cat-file", "--batch-check"}, Env: []string{"LC_ALL=C"}, Unset: closeGitUnset,
		Stdin: []byte(strings.Join(shas, "^{commit}\n") + "^{commit}\n")})
	lines := strings.Split(strings.TrimSuffix(string(o.Stdout), "\n"), "\n")
	if o.Err != nil || o.Exit != 0 || len(lines) != len(shas) {
		return nil, o, false
	}
	all := true
	for i, sha := range shas {
		exists[sha] = strings.Contains(lines[i], " commit ")
		all = all && exists[sha]
	}
	return exists, o, all || !record.ObjectUnread(o)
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
// not say.
func closeCycleCount(w base.World, name string) (string, error) {
	o := closeGit(w, w.Root, "rev-list", "--count", "--end-of-options", name, "--")
	if o.Err == nil && o.Exit == 0 {
		return strings.TrimRight(string(o.Stdout), "\n"), nil
	}
	// It ends alike for a name that leads to none and for a git that failed.
	if none := closeGit(w, w.Root, "rev-parse", "--verify", "--quiet", "--end-of-options", name+"^{commit}"); o.Err == nil && none.Err == nil && none.Exit == 1 && !record.ObjectUnread(none) {
		if o, unread := record.RefUnread(func(args ...string) base.Out { return closeGit(w, w.Root, args...) }, name); unread {
			return "", fmt.Errorf("git could not read %s%s", name, base.GitSaid(o))
		}
		return "", nil
	}
	return "", fmt.Errorf("git could not count the commits of %s%s", name, base.GitSaid(o))
}

func closeCycleGitBroken(w base.World, what string, o base.Out) base.Result {
	why := strings.TrimRight(string(o.Stderr), "\n")
	if o.Err != nil {
		why = o.Err.Error()
	}
	return base.Refuse(w, "%s: git could not %s: %s", CloseCycleCommitsVerb, what, base.ShownName(why))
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
