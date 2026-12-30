package checks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Whether the rule sits in the checkout decides whether a pass is from before it, so a place that cannot be looked
// at is no answer.
func TestCarriedErrorsLoose(t *testing.T) {
	basetest.Beside(t)
	for _, rule := range append(append([]string{}, carriedOldPaths...), carriedGoPaths...) {
		b := carriedSeed(t)
		b.commit(carriedP1, carriedOne, carriedP2, "x\n")
		b.write(b.w.Root, rule[:strings.LastIndex(rule, "/")]+"/beside.txt", "x\n")
		open := b.w.FS
		b.want(rule+" is not there", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
		b.w.FS = errorsFS{FS: open, shut: []string{b.w.Root + "/" + rule}}
		b.want(rule+" cannot be looked at", 2, "", "sits in the checkout cannot be told", carriedP1, carriedP2)
		b.want(rule+" cannot be looked at, the list", 2, "", "sits in the checkout cannot be told", "--list", carriedP1)
		b.w.FS = open
		b.write(b.w.Root, rule, "x\n")
		b.want(rule+" is there", 1, "", "has no carried: line", carriedP1, carriedP2)
	}
	b := carriedSeed(t)
	b.commit(carriedP1, carriedOne, carriedP2, "x\n", "scripts", "a plain file\n")
	b.want("a plain file above the place", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)

	// A committed module gives an epoch; the older program may still sit there uncommitted.
	b.commit(carriedGoPaths[1], "x\n")
	b.want("the module's epoch", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
	b.w.FS = errorsFS{FS: b.w.FS, shut: []string{b.w.Root + "/" + carriedOldPaths[1]}}
	b.want("and the older program not known", 2, "", "sits in the checkout cannot be told", carriedP1, carriedP2)
}

// A git that fails says nothing of the role file at the reviewed sha, and the one in the checkout is not asked.
func TestCarriedErrorsLegacy(t *testing.T) {
	const without = "# QA\n"
	b := carriedSeed(t)
	none := b.commit(carriedGoPaths[1], "x\n")
	b.write(b.w.Root, carriedRolePaths[0], without, carriedQ1, carriedOne, carriedQ2, "reviewed-sha: "+none+"\n")
	b.want("no role file at the sha", 0, "pre-adoption", "(on disk: qa.md is tracked", carriedQ1, carriedQ2)
	w := b.w
	b.w = errorsGit(w, "rev-parse -q --verify")
	b.want("the commit is not looked up", 2, "", "names a commit", carriedQ1, carriedQ2)
	b.w = errorsGit(w, "ls-tree")
	b.want("the tree is not read", 2, "", "is tracked at", carriedQ1, carriedQ2)
	run := w.Run
	b.w = w
	b.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > 2 && c.Argv[2] == "-q" {
			return base.Out{Err: base.ErrTimeout}
		}
		return run(c)
	}
	b.want("git does not end", 2, "", "names a commit", carriedQ1, carriedQ2)
	b.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) > 2 && c.Argv[2] == "-q" { // what it says of a short sha
			return base.Out{Exit: 1, Stderr: []byte("error: unable to open .git/objects/3b: Permission denied\n")}
		}
		return run(c)
	}
	b.want("git cannot look among its objects", 2, "", "names a commit: error: unable to open", carriedQ1, carriedQ2)
	b.w = w
	b.write(b.w.Root, carriedQ2, "reviewed-sha: 1111111111111111\n")
	b.want("a sha that names no commit", 0, "pre-adoption", "names no commit", carriedQ1, carriedQ2)
}

// A git that fails says neither that the review is in no repository nor that no commit brought the rule.
func TestCarriedErrorsLocate(t *testing.T) {
	b := carriedSeed(t)
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.want("git answers", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
	w := b.w
	b.w = errorsGit(w, "--show-toplevel")
	b.want("the repository", 2, "", "does not say which repository", carriedP1, carriedP2)
	b.want("the repository, the list", 2, "", "does not say which repository", "--list", carriedP1)
	b.w = errorsGit(w, "--diff-filter=A --reverse")
	b.want("the history", 2, "", "does not read the history", carriedP1, carriedP2)
	b.w = errorsGit(w, carriedGoPaths[0])
	b.want("the history of the module", 2, "", "does not read the history", carriedP1, carriedP2)
	// The rule is there: when the review was added, and whether that is before it.
	b.w = w
	b.commit(carriedOldPaths[0], "x\n")
	b.want("git answers", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
	for _, words := range []string{"--format=%H -1", "--is-ancestor"} {
		b.w = errorsGit(w, words)
		b.want(words, 2, "", "does not say whether", carriedP1, carriedP2)
		b.want(words+", the list", 2, "", "does not say whether", "--list", carriedP1)
	}
}

// A branch whose file git cannot read is no branch without a commit.
func TestCarriedErrorsBranchUnread(t *testing.T) {
	b := carriedSeed(t)
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	file := b.w.Root + "/.git/" + strings.TrimSpace(b.git(b.w.Root, "symbolic-ref", "HEAD"))
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	b.want("the branch", 2, "", "does not read the history", carriedP1, carriedP2)
}

// In a repository with no commit yet, and in none at all, the rule binds.
func TestCarriedErrorsLocateNone(t *testing.T) {
	b := carriedSeed(t)
	b.write(b.w.Root, carriedP1, carriedOne, carriedP2, "x\n")
	b.want("no commit yet", 1, "", "has no carried: line", carriedP1, carriedP2)
	w := b.w
	b.w = errorsGit(w, "rev-parse --verify --quiet HEAD")
	b.want("no commit yet, and git fails", 2, "", "does not read the history", carriedP1, carriedP2)
	b.w = w
	if err := os.RemoveAll(b.w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	b.want("no repository", 1, "", "has no carried: line", carriedP1, carriedP2)
}
