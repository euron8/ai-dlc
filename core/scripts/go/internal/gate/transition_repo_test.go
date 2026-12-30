package gate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// elsewhere is another repository, at root and tree: the project's directory and the story's worktree as they stand
// now, copied and tied to each other. It differs from the bed in its place alone, so only a question about the
// repository can tell the two worktrees apart.
//
// Standard 5.10, degree 3: git makes none of it. Not degree 2, for a gate writes into the worktree it is given, and
// the project's own worktree, which is run beside this one, has to be the same state.
func (b *transitionBed) elsewhere(root, tree string) *transitionBed {
	b.t.Helper()
	tmp, err := filepath.EvalSymlinks(b.t.TempDir())
	if err != nil {
		b.t.Fatal(err)
	}
	o := *b
	o.w.Root, o.tree = filepath.Join(tmp, root), filepath.Join(tmp, tree)
	copyTree(b.t, b.w.Root, o.w.Root)
	copyTree(b.t, b.tree, o.tree)
	o.joinTrees()
	return &o
}

// transitionAt is a command line with another -C.
func transitionAt(tree string, args []string) []string {
	args = slices.Clone(args)
	args[slices.Index(args, "-C")+1] = tree
	return args
}

// common is the directory the worktrees of the bed's repository share, as git says it.
func (b *transitionBed) common() string {
	b.t.Helper()
	at, err := filepath.EvalSymlinks(b.w.Root + "/.git")
	if err != nil {
		b.t.Fatal(err)
	}
	return at
}

// foreign holds that the gate stops at tree, a directory of o's repository, and names both repositories.
func (b *transitionBed) foreign(name string, o *transitionBed, tree string, args []string) {
	b.t.Helper()
	b.calls = nil
	b.stops(name, 2, []string{"-C " + tree + " is of another repository", o.common(), b.common(), "pass the story's worktree of this project"}, transitionAt(tree, args)...)
	if len(b.calls) > 0 {
		b.t.Errorf("%s: asked for %q", name, b.calls)
	}
}

// At gates 2, 3 and close the project's own linked worktree passes, and the same worktree of another repository does
// not. TestTransitionRepositoryPlaces holds gate 1.
func TestTransitionRepository(t *testing.T) {
	for name, c := range map[string]struct {
		gate  string
		ready func(b *transitionBed) (args []string)
	}{
		"2": {"2", func(b *transitionBed) []string { return b.args("2", "1") }},
		"2, partitioned": {"2", func(b *transitionBed) []string {
			b.sha = b.commit(transitionWide()...)
			return b.args("2", "1")
		}},
		"3": {"3", func(b *transitionBed) []string {
			b.ready()
			b.arms = armsOutcome{LeadRows: []string{"12"}, Worklist: "/w"}
			return b.threeArgs("1")
		}},
		"close": {"close", func(b *transitionBed) []string {
			b.ready()
			b.put(record.AdjudVerdictPath(b.w, transitionNonce), `{"gate_series_id":"implementation-story1x1-s7-x","verdicts":[]}`)
			b.records(transitionNonce, "26", record.CheckpointPass)
			return b.args("close", "1")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newTransitionBed(t)
			args := c.ready(b)
			o := b.elsewhere("other", "dev")
			if p := b.pass(args...); p.Gate != c.gate || p.Sha != b.sha || p.Worktree != b.tree {
				t.Errorf("its own worktree: %+v", p)
			}
			b.foreign("gate "+name+": a worktree of another repository", o, o.tree, args)
		})
	}
}

// Gate 1: another repository's worktree, the main checkouts, and a caller whose GIT_DIR is the one of the worktree it
// names. That the project's linked worktree passes with no GIT_DIR is TestTransitionOneFirst's.
func TestTransitionRepositoryPlaces(t *testing.T) {
	b := newTransitionBed(t)
	git(t, b.w, b.w.Root, "reset", "-q", "--hard", b.sha)
	o := b.elsewhere("other", "dev")
	args := b.args("1", "1")
	if p := b.pass(transitionAt(b.w.Root, args)...); p.Sha != b.sha || p.Worktree != b.w.Root {
		t.Errorf("the project's main checkout: %+v", p)
	}
	b.foreign("a worktree of another repository", o, o.tree, args)
	b.foreign("the main checkout of another repository", o, o.w.Root, args)

	// The bed remembers git's answer about GIT_DIR by the directory it was asked in: one value for each worktree.
	b.c.SetEnv("GIT_DIR", o.common()+"/worktrees/dev")
	b.foreign("with that repository's GIT_DIR", o, o.tree, args)
	b.c.SetEnv("GIT_DIR", b.common()+"/worktrees/dev")
	if p := b.pass(args...); p.Sha != b.sha || p.Worktree != b.tree {
		t.Errorf("with its own GIT_DIR: %+v", p)
	}
}

// Two names of one repository are one repository.
func TestTransitionRepositoryNames(t *testing.T) {
	b := newTransitionBed(t)
	if _, err := os.Stat(b.w.Root + "/.GIT"); err != nil {
		t.Skip("on this disk a name opens by its stored name alone, so no other name can be asked for: .git")
	}
	b.put(b.tree+"/.git", "gitdir: "+b.w.Root+"/.GIT/worktrees/dev\n")
	ask := func(dir string) string {
		return git(t, b.w, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	}
	tree, root := ask(b.tree), ask(b.w.Root)
	t.Logf("the worktree's %s, the project's %s", tree, root)
	if tree == root || !strings.EqualFold(tree, root) {
		t.Fatalf("the worktree's %q and the project's %q are not two names of one directory", tree, root)
	}
	if p := b.pass(b.args("1", "1")...); p.Sha != b.sha {
		t.Errorf("%+v", p)
	}
}

// transitionNoSame cannot compare a name with the directory at.
type transitionNoSame struct {
	base.FS
	at string
}

func (f transitionNoSame) SameFile(a, b string) (bool, error) {
	if b == f.at {
		return false, os.ErrPermission
	}
	return f.FS.SameFile(a, b)
}

// What cannot be compared is not taken for the same.
func TestTransitionRepositoryUnread(t *testing.T) {
	b := newTransitionBed(t)
	args := b.args("1", "1")
	mend := b.gitFails("--path-format=absolute --git-common-dir")
	b.stops("git that fails at the project's root", 2, []string{"the project " + b.w.Root, "seeded"}, args...)
	mend()

	fs := b.w.FS
	b.w.FS = transitionNoSame{fs, b.common()}
	b.stops("repositories that cannot be compared", 2, []string{"-C " + b.tree, "cannot be compared with the project's, " + b.common(), "permission denied"}, args...)
	b.w.FS = fs

	bare := b.elsewhere("bare", "dev")
	if err := os.RemoveAll(bare.w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	bare.stops("a project in no repository", 2, []string{"the project " + bare.w.Root, "not a git repository"}, args...)

	// A line end in -C itself is refused with the arguments; one behind a link is git's to answer.
	broken, link := filepath.Dir(b.tree)+"/de\nv", filepath.Dir(b.tree)+"/link"
	copyTree(t, b.tree, broken)
	if err := os.Symlink(broken, link); err != nil {
		t.Fatal(err)
	}
	b.stops("a worktree with a line end in its name", 2, []string{"-C holds a line end"}, transitionAt(broken, args)...)
	b.stops("a link to it", 2, []string{"a path with a line end"}, transitionAt(link, args)...)
	o := b.elsewhere("oth\ner", "dev")
	o.stops("a repository with a line end in its path", 2, []string{"a path with a line end"}, o.args("1", "1")...)
}
