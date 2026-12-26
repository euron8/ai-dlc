package checks

import (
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
	b.w = w
	b.write(b.w.Root, carriedQ2, "reviewed-sha: 1111111111111111\n")
	b.want("a sha that names no commit", 0, "pre-adoption", "names no commit", carriedQ1, carriedQ2)
}
