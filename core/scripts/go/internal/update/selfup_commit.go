package update

import (
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The self-update's commit is made from git's objects, through an index of its own, and only then does the
// project's tree move, by one checkout. Until that checkout nothing in the tree or in the project's own index
// has changed, so a stop at any point before it leaves the project as it was.

// selfupRun starts a command in the project's root with the variables of DistGitVars dropped (Proj.Run).
type selfupRun func(base.Cmd) base.Out

// selfupEntry is one file of the commit. An empty Blob takes the path out.
type selfupEntry struct{ Path, Mode, Blob string }

// selfupCommit is a commit to make: Parent with Entries put over it. Index is a file name of its own, in a
// directory that exists.
type selfupCommit struct {
	Parent  string
	Entries []selfupEntry
	Message string
	Index   string
}

// selfupSignWait bounds a signing program that waits for a passphrase nobody can type.
const selfupSignWait = 2 * time.Minute

// selfupGit runs git and answers its output, or an error that carries git's own words.
func selfupGit(run selfupRun, c base.Cmd, args ...string) (string, error) {
	c.Argv = append([]string{"git"}, args...)
	out := run(c)
	if out.Err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], shownErr(out.Err))
	}
	if out.Exit != 0 {
		return "", fmt.Errorf("git %s: exit %d: %s", args[0], out.Exit, base.ShownName(base.TrimSpaceC(string(out.Stderr))))
	}
	return string(out.Stdout), nil
}

// selfupTree writes the tree of the commit and answers its id. It is the same id for the same commit, however
// often it is asked.
func selfupTree(run selfupRun, fsys base.FS, c selfupCommit) (tree string, err error) {
	env := base.Cmd{Env: []string{"GIT_INDEX_FILE=" + c.Index}}
	defer func() {
		if rerr := fsys.Remove(c.Index); err == nil && rerr != nil {
			err = rerr
		}
	}()
	// git's own lock on that index outlives a git that was killed, and nobody else uses the index.
	for _, left := range []string{c.Index, c.Index + ".lock"} {
		if err := fsys.Remove(left); err != nil {
			return "", err
		}
	}
	if _, err := selfupGit(run, env, "read-tree", c.Parent); err != nil {
		return "", err
	}
	info, asked, err := selfupIndexInfo(c)
	if err != nil {
		return "", err
	}
	feed := env
	feed.Stdin = info
	if _, err := selfupGit(run, feed, "update-index", "-z", "--index-info"); err != nil {
		return "", err
	}
	got, err := selfupGit(run, env, "write-tree")
	if err != nil {
		return "", err
	}
	tree = strings.TrimSuffix(got, "\n")
	// What the tree changes must be what was asked and no more: a path that is a file on one side and a
	// directory on the other takes its neighbours out with it.
	changed, err := selfupGit(run, base.Cmd{}, "diff-tree", "-r", "-z", "--no-renames", "--name-only", c.Parent, tree)
	if err != nil {
		return "", err
	}
	for _, p := range strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00") {
		if p != "" && !asked[p] {
			return "", fmt.Errorf("the self-update's commit would change %s, which is not in it", base.ShownName(p))
		}
	}
	return tree, nil
}

// selfupCommitMake makes the commit. It is signed when the project's settings ask for signed commits, and a
// signer that fails, or answers nothing for selfupSignWait, is an error.
func selfupCommitMake(run selfupRun, fsys base.FS, c selfupCommit) (commit string, err error) {
	tree, err := selfupTree(run, fsys, c)
	if err != nil {
		return "", err
	}
	sign, err := selfupSigned(run)
	if err != nil {
		return "", err
	}
	args := []string{"commit-tree", "-p", c.Parent, "-F", "-"}
	cmd := base.Cmd{Stdin: []byte(c.Message)}
	if sign {
		args = append(args, "-S")
		cmd.Timeout = selfupSignWait
	}
	got, err := selfupGit(run, cmd, append(args, tree)...)
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(got, "\n"), nil
}

// selfupSigned: whether `git commit` would sign here.
func selfupSigned(run selfupRun) (bool, error) {
	out := run(base.Cmd{Argv: []string{"git", "config", "--type=bool", "--get", "commit.gpgSign"}})
	switch got := strings.TrimSuffix(string(out.Stdout), "\n"); {
	case out.Err != nil:
		return false, fmt.Errorf("git config: %w", shownErr(out.Err))
	case out.Exit == 1 && got == "":
		return false, nil
	case out.Exit == 0 && (got == "true" || got == "false"):
		return got == "true", nil
	}
	return false, fmt.Errorf("git config: exit %d: commit.gpgSign cannot be read: %s", out.Exit, base.ShownName(base.TrimSpaceC(string(out.Stderr))))
}

// selfupHead is the branch the project is on; an error on a detached head.
func selfupHead(run selfupRun) (string, error) {
	out := run(base.Cmd{Argv: []string{"git", "symbolic-ref", "-q", "HEAD"}})
	if out.Err != nil || out.Exit > 1 {
		return "", fmt.Errorf("where HEAD stands could not be read%s", distSaid(out))
	}
	branch, ok := strings.CutPrefix(strings.TrimSuffix(string(out.Stdout), "\n"), "refs/heads/")
	if out.Exit == 1 || !ok {
		return "", fmt.Errorf("the project is on no branch")
	}
	return branch, nil
}

// selfupSwitch moves the project's tree to branch. git refuses the whole move, ignored files included, when a
// file with work in it stands in the way; moved is then false. Nothing has moved then either, unless git got as far as
// HEAD and could not write that: every file is written by then, and staged. words are git's: it can also move the
// project, answer 0 and have failed to write a file. The exit of a project's own post-checkout hook is git's exit too,
// so where HEAD stands decides, not the exit.
func selfupSwitch(run selfupRun, branch string) (moved bool, words string, err error) {
	out := run(base.Cmd{Argv: []string{"git", "checkout", "-q", "--no-overwrite-ignore", branch, "--"}})
	if out.Err != nil {
		return false, "", fmt.Errorf("git checkout: %w", shownErr(out.Err))
	}
	now, err := selfupHead(run)
	if err != nil {
		return false, "", err
	}
	if now == branch {
		return true, base.TrimSpaceC(string(out.Stderr)), nil
	}
	if out.Exit == 0 {
		return false, "", fmt.Errorf("git checkout answered 0 and the project is on %s", base.ShownName(now))
	}
	return false, base.TrimSpaceC(string(out.Stderr)), nil
}

// selfupBranchMake makes the branch at commit; one that exists already is an error.
func selfupBranchMake(run selfupRun, branch, commit string) error {
	_, err := selfupGit(run, base.Cmd{}, "update-ref", "refs/heads/"+branch, commit, strings.Repeat("0", len(commit)))
	return err
}

// selfupBranchDrop deletes the branch if it is still at commit, and is an error, deleting nothing, if not.
func selfupBranchDrop(run selfupRun, branch, commit string) error {
	_, err := selfupGit(run, base.Cmd{}, "update-ref", "-d", "refs/heads/"+branch, commit)
	return err
}
