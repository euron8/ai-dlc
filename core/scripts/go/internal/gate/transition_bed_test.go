package gate

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	transitionStory  = "stories/1-1-a.md"
	transitionStatus = "---\nstatus: review\n---\n# A\n"
	transitionDone   = "## Dev Agent Record\nBuilt it.\n"
	transitionNonce  = "implementation-20300102T030405Z"
	transitionLater  = "implementation-20300102T040405Z"
)

// transitionBed is a project, and beside it one story's worktree, where a developer has committed code and the
// story with its record. The project's own copy of the story holds the same record. The rules asked are the real
// ones, from files of this repository.
type transitionBed struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	asks func(base.Cmd) base.Out // the World's own, which remembers no answer
	tree string
	base string
	sha  string // the first commit past base

	// Set by ready, for gate 3 and close.
	nonce string      // the one the table's stand-in mints
	arms  armsOutcome // what it answers
	asked []armsAsk
	says  map[string]base.Result // what the other rules answer
	calls []string               // and how they were asked
}

// transitionMade is the bed as git made it for the first test that asked: its two directories and its two commits. Every test
// gets a copy, the first one too.
var transitionMade struct{ root, tree, base, sha string }

func newTransitionBed(t *testing.T) *transitionBed {
	t.Helper()
	basetest.Alone(t) // the made bed is every test's
	w, c := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	c.SetEnv("TMPDIR", t.TempDir())
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &transitionBed{t: t, w: w, c: c, asks: w.Run, tree: filepath.Join(tmp, "dev")}
	b.w.Run = rememberFixed(w.Run)
	if m := transitionMade; m.root != "" {
		copyTree(t, m.root, w.Root)
		copyTree(t, m.tree, b.tree)
		b.base, b.sha = m.base, m.sha
		b.joinTrees()
		return b
	}
	for _, f := range []string{"schemas/sprint-status.json", "skills/ai-dlc/artifact-path-grammar" + ".md", "skills/ai-dlc/steps/gate-validation" + ".md", "team-roles/code-reviewer.md", "team-roles/qa.md"} {
		at, ok := base.InLayout(w.Layout, "core/"+f)
		if !ok {
			t.Fatalf("no place for %s", f)
		}
		put(t, w, at, transitionShipped(t, f))
	}
	put(t, w, "src/a.go", "package a\n")
	put(t, w, transitionStory, "---\nstatus: dev\n---\n# A\n")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "-m", "base")
	b.base = git(t, w, w.Root, "rev-parse", "HEAD")
	basetest.MadeByGit(t, w, w.Root, basetest.OtherMake("made once for the process and copied without starting git, where a copy of a preparation refreshes the index of each tree"),
		"worktree", "add", "-q", "--detach", b.tree)
	b.sha = b.commit("src/a.go", "package a\n\nvar A = 1\n", transitionStory, transitionStatus+transitionDone)
	put(t, w, transitionStory, transitionStatus+transitionDone)
	transitionMade.root, transitionMade.tree, transitionMade.base, transitionMade.sha = keepTree(t, w.Root), keepTree(t, b.tree), b.base, b.sha
	return newTransitionBed(t)
}

// joinTrees writes the two files by which git ties a worktree to its repository, for where the copies stand.
func (b *transitionBed) joinTrees() {
	b.t.Helper()
	at := b.w.Root + "/.git/worktrees/dev"
	for path, text := range map[string]string{at + "/gitdir": b.tree + "/.git\n", b.tree + "/.git": "gitdir: " + at + "\n"} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			b.t.Fatal(err)
		}
	}
}

// transitionShipped is a file of this repository under core/, in either layout.
func transitionShipped(t *testing.T, rel string) string {
	t.Helper()
	text, err := shipped("core/" + rel)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

// write puts files into the story's worktree; commit commits them too.
func (b *transitionBed) write(files ...string) {
	b.t.Helper()
	w := b.w
	w.Root = b.tree
	for i := 0; i < len(files); i += 2 {
		put(b.t, w, files[i], files[i+1])
	}
}

func (b *transitionBed) commit(files ...string) string {
	b.t.Helper()
	b.write(files...)
	git(b.t, b.w, b.tree, "add", "-A")
	git(b.t, b.w, b.tree, "commit", "-q", "--allow-empty", "-m", "c")
	return git(b.t, b.w, b.tree, "rev-parse", "HEAD")
}

// review writes a review file of sprint 7 beside the story's worktree files, uncommitted.
func (b *transitionBed) review(name, sha, verdict, findings string) string {
	b.t.Helper()
	rel := transitionReviewDir("7") + "/" + name + ".md"
	b.write(rel, "reviewed-sha: "+sha+"\n\n## Verdict\n"+verdict+"\n\n## Findings\n"+findings)
	return b.tree + "/" + rel
}

func (b *transitionBed) args(gate, pass string, more ...string) []string {
	return append([]string{"1-1", gate, "--pass", pass, "-C", b.tree, "--base", b.base, "--sprint", "7", "--story-file", transitionStory}, more...)
}

// run runs the verb and gives back what it printed.
func (b *transitionBed) run(args ...string) (res base.Result, stdout, stderr string) {
	b.t.Helper()
	var out, errs bytes.Buffer
	w := b.w
	w.Stdout, w.Stderr = &out, &errs
	res = Transition(w, args)
	return res, out.String(), errs.String()
}

func (b *transitionBed) path(name string) string {
	return record.MergePlanDir(b.w, "7") + "/" + name + ".plan"
}

// pass runs a gate that has to write its plan, and reads the plan.
func (b *transitionBed) pass(args ...string) record.GatePlan {
	b.t.Helper()
	res, stdout, stderr := b.run(args...)
	path, _, _ := strings.Cut(stdout, "\n")
	if res.Exit != 0 || path != b.path(args[0]+"-g"+args[1]+"-p"+args[3]) || res.Values["plan"] != path {
		b.t.Fatalf("%v: exit %d, plan %q\n%s", args, res.Exit, path, stderr)
	}
	p, there, err := record.GatePlanRead(b.w, path)
	if err != nil || !there {
		b.t.Fatalf("%v: %v %v", args, there, err)
	}
	return p
}

// stops runs a gate that has to end with exit, name words on its error output, print nothing and leave no plan at
// its path, one that stood there before included.
func (b *transitionBed) stops(name string, exit int, words []string, args ...string) {
	b.t.Helper()
	path := b.path(args[0] + "-g" + args[1] + "-p" + args[3])
	b.put(path, "story: 1-1\nsha: old\n")
	res, stdout, stderr := b.run(args...)
	if res.Exit != exit || stdout != "" || res.Values["plan"] != "" {
		b.t.Errorf("%s: exit %d, printed %q\n%s", name, res.Exit, stdout, stderr)
	}
	for _, word := range words {
		if !strings.Contains(stderr, word) {
			b.t.Errorf("%s: no %q in\n%s", name, word, stderr)
		}
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		b.t.Errorf("%s: a plan stands after it: %v", name, err)
	}
}

func (b *transitionBed) put(path, text string) {
	b.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		b.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		b.t.Fatal(err)
	}
}

// three puts a gate-3 plan on disk as a gate 3 that ran would have left it.
func (b *transitionBed) three(name, sha, nonce string, more ...string) string {
	b.t.Helper()
	path := b.path(name)
	b.put(path, "story: 1-1\ngate: 3\npass: 1\nsha: "+sha+"\nworktree: "+b.tree+"\nmanifest: none\nroute: gate3 adjudicator\nnonce: "+nonce+"\nlead-rows: none\n"+strings.Join(more, ""))
	return path
}

func transitionHas(t *testing.T, name string, lines []string, want string) {
	t.Helper()
	for _, l := range lines {
		if strings.Contains(l, want) {
			return
		}
	}
	t.Errorf("%s: no %q in %q", name, want, lines)
}
