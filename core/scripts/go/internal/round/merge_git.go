package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// mergeGitUnset is dropped from the environment of every git the merges start. A git hook exports these to
// what it starts, and an inherited value would point a question about one worktree at another repository.
var mergeGitUnset = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR",
	"GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
}

// mergeNoGraftEnv switches off replace refs and the graft file for one git, whatever its own options say.
var mergeNoGraftEnv = []string{"GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts"}

// mergeGitPlain starts git in dir with the inherited repository variables dropped and no input.
func mergeGitPlain(w base.World, dir string, args ...string) base.Out {
	return w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: mergeGitUnset})
}

// mergeGit is mergeGitPlain for a read: replace refs are not followed.
func mergeGit(w base.World, dir string, args ...string) base.Out {
	return mergeGitPlain(w, dir, append([]string{"--no-replace-objects"}, args...)...)
}

// mergeGitAncestor answers whether commit a is an ancestor of commit b in dir, with replace refs and grafts
// switched off: yes, no, or could not tell (ok false).
func mergeGitAncestor(w base.World, dir, a, b string) (is, ok bool) {
	out := w.Run(base.Cmd{
		Dir:   dir,
		Argv:  []string{"git", "merge-base", "--is-ancestor", a, b},
		Unset: mergeGitUnset,
		Env:   mergeNoGraftEnv,
	})
	if out.Err != nil {
		return false, false
	}
	switch out.Exit {
	case 0:
		return true, true
	case 1:
		return false, true
	}
	return false, false
}

// mergeGitFailed is the error of a git that did not answer.
func mergeGitFailed(dir string, out base.Out) error {
	if out.Err != nil {
		return fmt.Errorf("git did not start in %s: %v", dir, out.Err)
	}
	return fmt.Errorf("git did not answer in %s (exit %d)", dir, out.Exit)
}

// mergeGitCommit is the full name of the commit a ref names in dir, "" when it names none there or dir is in no
// repository. A ref or a directory with a zero byte in it names none. The error: git did not answer.
func mergeGitCommit(w base.World, dir, ref string) (string, error) {
	if strings.IndexByte(dir+ref, 0) >= 0 {
		return "", nil
	}
	out := mergeGit(w, dir, "rev-parse", "-q", "--verify", ref+"^{commit}")
	switch {
	case out.Err == nil && out.Exit == 0:
		return mergeGitLine(out), nil
	case out.Err == nil && (out.Exit == 1 || !convEraHasGit(w, dir)):
		return "", nil
	}
	return "", mergeGitFailed(dir, out)
}

// mergeGitPast is mergeGitAncestor for a caller an unknown answer lets pass. known is false when one of the two
// is no commit in dir; the error is a git that did not answer over two that are.
func mergeGitPast(w base.World, dir, a, b string) (is, known bool, err error) {
	if is, known = mergeGitAncestor(w, dir, a, b); known {
		return is, true, nil
	}
	for _, ref := range []string{a, b} {
		if sha, err := mergeGitCommit(w, dir, ref); sha == "" || err != nil {
			return false, false, err
		}
	}
	return false, false, fmt.Errorf("git cannot say in %s whether %s is an ancestor of %s", dir, a, b)
}

// mergeGitEntry is the line git lists for a path at a commit, "" when the commit holds none there, or is no
// commit in dir. The error: git did not answer.
func mergeGitEntry(w base.World, dir, commit, path string) (string, error) {
	out := mergeGit(w, dir, "--literal-pathspecs", "ls-tree", "--full-tree", commit, "--", path)
	if out.Err == nil && out.Exit == 0 {
		return mergeGitLine(out), nil
	}
	if sha, err := mergeGitCommit(w, dir, commit); sha == "" || err != nil {
		return "", err
	}
	return "", mergeGitFailed(dir, out)
}

// mergeGitLine is the first line of what a git printed, without its newline; "" when it failed or printed
// nothing.
func mergeGitLine(out base.Out) string {
	if out.Err != nil || out.Exit != 0 {
		return ""
	}
	s := string(out.Stdout)
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}
