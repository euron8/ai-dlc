package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// heldGitUnset is dropped from the environment of every command started here: a git hook exports these, and an
// inherited one would answer for another repository.
var heldGitUnset = []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"}

// heldWorldOf is the World both verbs work in: w, with those names dropped for the commands of the readers they
// call too.
func heldWorldOf(w base.World) base.World {
	run := w.Run
	w.Run = func(c base.Cmd) base.Out {
		c.Unset = append(append([]string(nil), c.Unset...), heldGitUnset...)
		return run(c)
	}
	return w
}

// heldGit runs git in dir. An exit not in may is an error, and so is a git that did not run.
func heldGit(w base.World, dir, stdin string, may []int, args ...string) (string, int, error) {
	out := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Stdin: []byte(stdin)})
	if out.Err != nil {
		return "", 0, fmt.Errorf("git %s in %s: %v", args[0], base.ShownName(dir), out.Err)
	}
	for _, e := range append([]int{0}, may...) {
		if out.Exit == e {
			return string(out.Stdout), out.Exit, nil
		}
	}
	first, _, _ := strings.Cut(string(out.Stderr), "\n")
	return "", out.Exit, fmt.Errorf("git %s in %s: exit %d: %s", args[0], base.ShownName(dir), out.Exit, first)
}

// heldLook asks git what a name is. A name that is not there is an answer; a git that fails is an error.
func heldLook(w base.World, name string) (heldObject, error) {
	out, _, err := heldGit(w, w.Root, name+"\n", nil, "cat-file", "--batch-check")
	if err != nil {
		return heldObject{}, err
	}
	return heldObjectOf(name, out)
}

// heldBranchTip is the commit at the tip of a branch, "" when there is no such branch. other is true when git
// opens the name although no branch is stored under it: the disk took it for another branch's.
func heldBranchTip(w base.World, branch string) (tip string, other bool, err error) {
	ref := "refs/heads/" + branch
	out, _, err := heldGit(w, w.Root, "", nil, "for-each-ref", "--format=%(refname) %(objectname)", ref)
	if err != nil {
		return "", false, err
	}
	for _, l := range strings.Split(out, "\n") {
		if id, is := strings.CutPrefix(l, ref+" "); is {
			tip = id
		}
	}
	if tip != "" {
		return tip, false, nil
	}
	_, exit, err := heldGit(w, w.Root, "", []int{1}, "rev-parse", "-q", "--verify", ref+"^{commit}")
	return "", err == nil && exit == 0, err
}

// heldHere is the branch the project's own checkout stands on, or its commit when it stands on none.
func heldHere(w base.World) (string, error) {
	out, exit, err := heldGit(w, w.Root, "", []int{1}, "symbolic-ref", "-q", "--short", "HEAD")
	if err == nil && exit == 1 {
		out, _, err = heldGit(w, w.Root, "", nil, "rev-parse", "HEAD")
	}
	if err == nil && strings.TrimSuffix(out, "\n") == "" {
		err = fmt.Errorf("git names no branch and no commit for %s", base.ShownName(w.Root))
	}
	return strings.TrimSuffix(out, "\n"), err
}
