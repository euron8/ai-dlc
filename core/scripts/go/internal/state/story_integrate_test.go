package state

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// storySideBySide lets a test that shares nothing run beside others, at most eight at once: each starts git many times,
// and the package's cost is not to grow with the machine's cores.
func storySideBySide(t *testing.T) {
	t.Parallel()
	storySideBySideSlots <- struct{}{}
	t.Cleanup(func() { <-storySideBySideSlots }) // given back last, after the test's own cleanups
}

var storySideBySideSlots = make(chan struct{}, 8)

// storyIntegrateWorldT is a sprint tree: branch main holds the base, branch sprint is checked out one commit on.
type storyIntegrateWorldT struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	seen int // how much of standard output earlier runs wrote
	errs int
}

func storyIntegrateWorld(t *testing.T, opts ...basetest.Option) *storyIntegrateWorldT {
	t.Helper()
	return storyIntegrateCopy(t, storyIntegrateMade, opts...)
}

func storyIntegrateCopy(t *testing.T, made *basetest.Prepared, opts ...basetest.Option) *storyIntegrateWorldT {
	t.Helper()
	w, c, _ := made.Copy(t, opts...)
	w.Run = storyIntegrateNamed(w.Run)
	return &storyIntegrateWorldT{t: t, w: w, c: c}
}

// storyIntegrateToChange is storyIntegrateCopy for a test that changes the repository with git, and says why.
func storyIntegrateToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange, opts ...basetest.Option) *storyIntegrateWorldT {
	t.Helper()
	w, c, _ := made.CopyToChange(t, why, opts...)
	w.Run = storyIntegrateNamed(w.Run)
	return &storyIntegrateWorldT{t: t, w: w, c: c}
}

// storyIntegrateMade is the sprint tree that every test starts from.
var (
	storyIntegrateMade          = basetest.Prepare(storyIntegrateFirst)
	storyIntegrateMadeInstalled = basetest.Prepare(storyIntegrateFirst, basetest.Installed())

	// storyIntegrateOneStory has the branch s1 too, one commit on main with a file that nobody else has.
	storyIntegrateOneStory = basetest.Prepare(func(m *basetest.Making) error {
		return errors.Join(storyIntegrateFirst(m), storyIntegrateBranch(m.World, "s1", "one.txt", "1\n"))
	})
	// storyIntegrateRecordCopied has a branch dev with a record that the sprint branch, checked out, holds a copy of.
	storyIntegrateRecordCopied = basetest.Prepare(func(m *basetest.Making) error {
		return errors.Join(storyIntegrateFirst(m),
			sessionTestCommit(m.World, "story", map[string]string{"s.md": "# Story\n\n| c | d |\n\n" + storyIntegrateCopiedStamp}),
			sessionTestGits(m.World, []string{"checkout", "-q", "-b", "dev"}),
			sessionTestCommit(m.World, "dev", map[string]string{"s.md": "# Story\n\n| c | e |\n\n## Smoke\n\nNone.\n\n" + storyIntegrateCopiedRecord + "\n" + storyIntegrateCopiedStamp}),
			sessionTestGits(m.World, []string{"checkout", "-q", "sprint"}),
			sessionTestCommit(m.World, "copy", map[string]string{"s.md": storyIntegrateCopiedFile}))
	})
	// storyIntegrateTwoStories has s2 beside it, with a file of its own too.
	storyIntegrateTwoStories = basetest.Prepare(func(m *basetest.Making) error {
		return errors.Join(storyIntegrateFirst(m), storyIntegrateBranch(m.World, "s1", "one.txt", "1\n"), storyIntegrateBranch(m.World, "s2", "two.txt", "2\n"))
	})
	// storyIntegrateWays has old/a on sprint, and from there a branch for each kind of name a story can bring: file, dir and
	// name add ig1, d/f and d, gone has a file old in place of the directory. s2 is a story that nothing keeps out.
	storyIntegrateWays = basetest.Prepare(func(m *basetest.Making) error {
		err := errors.Join(storyIntegrateFirst(m), sessionTestCommit(m.World, "old", map[string]string{"old/a": "a\n"}))
		for _, b := range [][2]string{{"file", "ig1"}, {"dir", "d/f"}, {"name", "d"}, {"gone", "old"}} {
			err = errors.Join(err, sessionTestGits(m.World, []string{"checkout", "-q", "-b", b[0], "sprint"}))
			if b[0] == "gone" {
				err = errors.Join(err, sessionTestGits(m.World, []string{"rm", "-q", "-r", "old"}))
			}
			err = errors.Join(err, sessionTestCommit(m.World, b[0], map[string]string{b[1]: "story\n"}))
		}
		return errors.Join(err, storyIntegrateBranch(m.World, "s2", "two.txt", "2\n"))
	})
	// storyIntegrateSubmodule has main and sprint hold another repository at the first of its three commits, under sub.
	// That repository is the place "src".
	storyIntegrateSubmodule = basetest.Prepare(func(m *basetest.Making) error {
		src := m.World
		src.Root = m.Place("src")
		err := errors.Join(storyIntegrateFirst(m), sessionTestGits(m.World, []string{"init", "-q", "-b", "main", src.Root}))
		for _, text := range []string{"1\n", "2\n", "3\n"} {
			err = errors.Join(err, sessionTestCommit(src, text, map[string]string{"t": text}))
		}
		return errors.Join(err, sessionTestGits(m.World, []string{"checkout", "-q", "main"},
			[]string{"-c", "protocol.file.allow=always", "submodule", "add", "-q", "../src", "sub"}, []string{"-C", "sub", "checkout", "-q", "HEAD~2"},
			[]string{"add", "-A"}, []string{"commit", "-q", "-m", "sub"}, []string{"checkout", "-q", "-B", "sprint"}))
	})
)

// The story file of storyIntegrateRecordCopied: the record, and the file on the sprint branch, which holds a copy of it.
const (
	storyIntegrateCopiedRecord = storyIntegrateRecordHeading + "\n\n- Summary: s.\n"
	storyIntegrateCopiedStamp  = storyIntegrateStamp + "\n-->\n" // the block that ends a record
	storyIntegrateCopiedFile   = "# Story\n\n| c | d |\n\n" + storyIntegrateCopiedRecord + storyIntegrateCopiedStamp
)

// storyIntegrateBranch makes name off main with one commit, and goes back to sprint.
func storyIntegrateBranch(w base.World, name, file, text string) error {
	return errors.Join(sessionTestGits(w, []string{"checkout", "-q", "-b", name, "main"}),
		sessionTestCommit(w, name, map[string]string{file: text}), sessionTestGits(w, []string{"checkout", "-q", "sprint"}))
}

func storyIntegrateFirst(m *basetest.Making) error {
	return errors.Join(
		sessionTestCommit(m.World, "base", map[string]string{"log.txt": "one\ntwo\n", "shared.txt": "base\n",
			"story.md": "# s\n" + storyIntegrateRecordHeading + "\n", "ci-local": "run a_test.go\n"}),
		sessionTestGits(m.World, []string{"checkout", "-q", "-b", "sprint"}),
		sessionTestCommit(m.World, "sprint", map[string]string{"log.txt": "one\ntwo\nthree\n"}))
}

// storyIntegrateNamed gives git a name to commit under.
func storyIntegrateNamed(run func(base.Cmd) base.Out) func(base.Cmd) base.Out {
	return func(k base.Cmd) base.Out {
		k.Env = append(k.Env, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		return run(k)
	}
}

func (f *storyIntegrateWorldT) path(p string) string { return filepath.Join(f.w.Root, p) }

func (f *storyIntegrateWorldT) put(p, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(f.path(p)), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(f.path(p), []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *storyIntegrateWorldT) get(p string) string {
	b, err := os.ReadFile(f.path(p))
	if err != nil {
		return "<absent>"
	}
	return string(b)
}

// git runs a git of the test's own, which need not wait for the disk nor tidy the repository. The verb's are as they are.
func (f *storyIntegrateWorldT) git(args ...string) string {
	f.t.Helper()
	out := base.Git(f.w, f.w.Root, append([]string{"-c", "core.fsync=none", "-c", "maintenance.auto=false"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		f.t.Fatalf("git %q: %v %d %s", args, out.Err, out.Exit, out.Stderr)
	}
	return strings.Trim(string(out.Stdout), "\n ")
}

func (f *storyIntegrateWorldT) commit(msg string) {
	f.t.Helper()
	f.git("add", "-A")
	f.git("commit", "-q", "-m", msg)
}

// branch makes a story branch from a commit, with one file written on it, and goes back to sprint.
func (f *storyIntegrateWorldT) branch(name, from, file, text string) {
	f.t.Helper()
	f.git("checkout", "-q", "-b", name, from)
	f.put(file, text)
	f.commit(name)
	f.git("checkout", "-q", "sprint")
}

// run runs the verb and returns what it printed this time.
func (f *storyIntegrateWorldT) run(exit int, args ...string) (stdout, stderr string) {
	f.t.Helper()
	res := StoryIntegrate(f.w, args)
	stdout, stderr = f.c.Stdout()[f.seen:], f.c.Stderr()[f.errs:]
	f.seen, f.errs = len(f.c.Stdout()), len(f.c.Stderr())
	if res.Exit != exit {
		f.t.Errorf("%q: exit %d, want %d\n%s%s", args, res.Exit, exit, stdout, stderr)
	}
	if exit == 2 && (strings.Contains(stdout, "RESULT") || res.Values != nil || stderr == "") {
		f.t.Errorf("%q: a refusal answered %q %v %q", args, stdout, res.Values, stderr)
	}
	if exit != 2 && !strings.HasSuffix(stdout, " examined "+res.Values[StoryIntegrateExaminedKey]+"\n") {
		f.t.Errorf("%q: the last line and the value differ: %q %v", args, stdout, res.Values)
	}
	return stdout, stderr
}

// merge runs the verb from its merges on, for a test whose subject is a merge or its undo, and returns what it printed. What
// comes before them (ready, strategy, unfinished), what comes after them and the RESULT line are left out: the tests that
// call run or the program hold those. The tree is on sprint, and fit for the verb.
func (f *storyIntegrateWorldT) merge(exit int, branches ...string) (stdout, stderr string) {
	f.t.Helper()
	got := storyIntegrateMerges(f.w, branches)
	stdout, stderr = f.c.Stdout()[f.seen:], f.c.Stderr()[f.errs:]
	f.seen, f.errs = len(f.c.Stdout()), len(f.c.Stderr())
	if got != exit {
		f.t.Errorf("%q: exit %d, want %d\n%s%s", branches, got, exit, stdout, stderr)
	}
	if exit == 2 && stderr == "" {
		f.t.Errorf("%q: a refusal said nothing", branches)
	}
	return stdout, stderr
}

// storyIntegrateMerges is the step merges of the verb, with what ready finds out for it, and the exit the verb gives its end.
func storyIntegrateMerges(w base.World, branches []string) int {
	w = base.GitWorld(w)
	r := &storyIntegrateRun{w: w, a: storyIntegrateArgs{Branches: branches, Onto: "sprint"}, top: w.Root, onRef: "refs/heads/sprint"}
	head, err := r.commit("HEAD")
	if r.head = head; err == nil {
		err = r.merges()
	}
	if err != nil {
		return storyRefuse(w, "%s: %v", StoryIntegrateVerb, err).Exit
	}
	return min(r.findings, 1)
}

// asked is a run of the verb whose questions a test puts one at a time.
func (f *storyIntegrateWorldT) asked() *storyIntegrateRun {
	return &storyIntegrateRun{w: base.GitWorld(f.w), top: f.w.Root}
}

// untouched runs args, which must be refused with words, and asserts that HEAD and the tree are as before.
func (f *storyIntegrateWorldT) untouched(words string, args ...string) {
	f.t.Helper()
	f.refused(words, args, f.run)
}

// unmerged is untouched for a run that begins at the merges.
func (f *storyIntegrateWorldT) unmerged(words string, branches ...string) {
	f.t.Helper()
	f.refused(words, branches, f.merge)
}

func (f *storyIntegrateWorldT) refused(words string, args []string, run func(int, ...string) (string, string)) {
	f.t.Helper()
	look := func() string { return f.git("rev-parse", "HEAD") + f.git("status", "--porcelain") }
	before := look()
	if stdout, stderr := run(2, args...); !strings.Contains(stderr, words) || stdout != "" {
		f.t.Errorf("%q: %q %q, want %q", args, stdout, stderr, words)
	}
	if after := look(); after != before {
		f.t.Errorf("%q changed the tree: %s, was %s", args, after, before)
	}
}

func (f *storyIntegrateWorldT) logs() []string {
	got, err := filepath.Glob(f.path(".git/ai-dlc/*"))
	if err != nil {
		f.t.Fatal(err)
	}
	return got
}

func (f *storyIntegrateWorldT) merging() bool {
	_, err := os.Stat(f.path(".git/MERGE_HEAD"))
	return err == nil
}

// A story file or a summary whose name starts with a hyphen is refused before any work; led by a directory it is taken.
func TestStoryIntegrateHyphen(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.put("-s", "# s\n"+storyIntegrateRecordHeading+"\n")
	f.commit("hyphen")
	f.untouched("--story-file starts with a hyphen; give a file of that name as ./-s", "--story-file", "-s")
	f.run(0, "--story-file", "./-s")
	suite := []string{"--story-file", "story.md", "--suite", "echo ok 1", "--suite-summary"}
	for _, sum := range []string{"-sum", "--", "-d/sum"} {
		f.untouched("--suite-summary starts with a hyphen; give a file of that name as ./"+sum, append(suite, sum)...)
		if f.get(sum) != "<absent>" {
			t.Errorf("%s was written", sum)
		}
	}
	f.run(0, append(suite, "./-sum")...)
	f.run(0, append(suite, "d/-sum")...)
	if want := "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n"; f.get("-sum") != want || f.get("d/-sum") != want {
		t.Errorf("%q %q", f.get("-sum"), f.get("d/-sum"))
	}
}

// Must-not 15, 16 and 34: every refusal comes before the first merge and leaves the tree alone.
func TestStoryIntegrateRefusals(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateOneStory, basetest.BetweenRuns)
	f.git("branch", "twin", "sprint")
	merge := []string{"--onto", "sprint", "s1"}
	f.untouched(StoryIntegrateExaminedNone)
	f.untouched("unknown option", "--onto", "sprint", "--nope", "s1")
	f.untouched("is not --onto", "--onto", "main", "s1")
	f.untouched("is not --onto", "--onto", "twin", "s1")
	f.untouched("is not --onto", "--onto", "nowhere", "s1")
	f.untouched("is not --onto", "--onto", "main", "--story-file", "story.md")
	f.untouched("names no commit", append([]string{"--base", "nowhere", "--append-only", "log.txt"}, merge...)...)
	f.untouched("not a plain file", append([]string{"--suite", "echo ok 1", "--suite-summary", ".git"}, merge...)...)
	f.untouched("not a plain file", append([]string{"--suite", "echo ok 1", "--suite-summary", "none/"}, merge...)...)
	f.put("shared.txt", "changed\n")
	f.untouched("uncommitted changes", merge...)
	f.git("add", "shared.txt")
	f.put("shared.txt", "base\n")
	f.untouched("uncommitted changes", merge...) // only the index differs
	f.git("reset", "-q")
	f.put("intended.txt", "x\n")
	f.git("add", "-N", "intended.txt")
	f.untouched("uncommitted changes", merge...)
	f.git("reset", "-q")
	// A merge someone else has under way, though no file differs.
	f.git("merge", "-q", "--no-commit", "--no-ff", "-s", "ours", "s1")
	f.untouched("a merge is under way", merge...)
	if !f.merging() {
		t.Error("the merge that was under way was ended")
	}
	f.git("merge", "--abort")
	// The nearest miss: a file git does not track is no change.
	f.put("loose.txt", "x\n")
	if out, _ := f.run(0, merge...); !strings.HasPrefix(out, "MERGED s1\nRESULT PASS examined branches=1 ") {
		t.Error(out)
	}

	away, c := basetest.World(t)
	away.Cwd = t.TempDir()
	if res := StoryIntegrate(away, []string{"--story-file", "story.md"}); res.Exit != 2 || !strings.Contains(c.Stderr(), "not a git tree") {
		t.Errorf("outside a tree: %+v %q", res, c.Stderr())
	}
}

// Must-not 16 and 20: a merge, an ancestor, a conflict put back, and a name that is no commit.
func TestStoryIntegrateMerges(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateOneStory, basetest.BetweenRuns)
	f.branch("s2", "main", "shared.txt", "two\n")
	f.branch("s3", "main", "shared.txt", "three\n")
	f.branch("s4", "main", "four.txt", "4\n")
	out, _ := f.run(1, "--onto", "sprint", "main", "s1", "s2", "s3", "nowhere", "s4", "--", "^main", "-x")
	want := "ANCESTOR main\nMERGED s1\nMERGED s2\nCONFLICT s3 shared.txt\nNO-REF nowhere\nMERGED s4\nNO-REF ^main\nNO-REF -x\n" +
		"RESULT FAIL 4 examined branches=8 story-files=0 logs=0 test-files=0 suites=0\n"
	if out != want {
		t.Errorf("%q\nwant %q", out, want)
	}
	if f.merging() || f.git("status", "--porcelain") != "" || f.get("shared.txt") != "two\n" || f.get("four.txt") != "4\n" {
		t.Error("the conflict was not put back")
	}
	if got := f.git("log", "-1", "--format=%s %P"); got != "Merge s4 into sprint branch "+f.git("rev-parse", "HEAD^1")+" "+f.git("rev-parse", "s4") {
		t.Error(got)
	}
	if got := f.git("symbolic-ref", "--short", "HEAD"); got != "sprint" {
		t.Error(got)
	}
	// A detached HEAD at the commit --onto names.
	f.git("checkout", "-q", "--detach", "sprint")
	if out, _ := f.run(0, "--onto", f.git("rev-parse", "HEAD"), "s1"); !strings.HasPrefix(out, "ANCESTOR s1\nRESULT PASS") {
		t.Error(out)
	}
}

// Must-not 16: a merge git refuses with no file in conflict is a finding, with git's own words beside it.
func TestStoryIntegrateMergeRefused(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateCopy(t, storyIntegrateOneStory)
	f.put("one.txt", "mine\n")
	head := f.git("rev-parse", "HEAD")
	out, stderr := f.merge(1, "s1")
	if out != "CONFLICT s1\n" || !strings.Contains(stderr, "one.txt") {
		t.Errorf("%q %q", out, stderr)
	}
	if f.get("one.txt") != "mine\n" || f.git("rev-parse", "HEAD") != head {
		t.Error("the tree was changed")
	}
}

// Must-not 16: git cannot follow a branch's history, so whether HEAD holds it is not known.
func TestStoryIntegrateBrokenHistory(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateOneStory, basetest.OnlyThisTest)
	f.branch("gone", "s1", "gone.txt", "1\n") // written here, so that it is a file of its own and in no pack
	f.branch("s2", "gone", "two.txt", "2\n")
	sha := f.git("rev-parse", "gone")
	f.git("branch", "-q", "-D", "gone")
	if err := os.Remove(f.path(".git/objects/" + sha[:2] + "/" + sha[2:])); err != nil {
		t.Fatal(err)
	}
	f.unmerged("cannot tell whether s2 is in HEAD", "s2")
}

// Must-not 16: MERGED means a merge commit in HEAD. A configuration that asks for merges without one does not
// change that, and a merge git reports as done that is not in HEAD is no answer.
func TestStoryIntegrateMergedIsCommitted(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateCopy(t, storyIntegrateOneStory)
	f.put(".git/config", f.get(".git/config")+"[branch \"sprint\"]\n\tmergeOptions = --no-commit\n")
	head := f.git("rev-parse", "HEAD")
	if out, _ := f.run(0, "--onto", "sprint", "s1"); !strings.HasPrefix(out, "MERGED s1\nRESULT PASS ") {
		t.Error(out)
	}
	if f.merging() || f.git("rev-parse", "HEAD^1") != head || f.git("rev-parse", "HEAD^2") != f.git("rev-parse", "s1") {
		t.Error("the merge was not committed")
	}
	f = storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.branch("s1", "main", "new/one.txt", "1\n")
	f.put(".git/hooks/post-merge", "#!/bin/sh\ngit update-ref HEAD HEAD^1\n") // the commit is taken back
	if err := os.Chmod(f.path(".git/hooks/post-merge"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, stderr := f.merge(2, "s1")
	if out != "" || !strings.Contains(stderr, "did not end in a commit") || strings.Contains(stderr, "not undone") {
		t.Errorf("%q %q", out, stderr)
	}
	if f.merging() || f.git("status", "--porcelain") != "" || f.get("new/one.txt") != "<absent>" {
		t.Errorf("merging %v, status %q", f.merging(), f.git("status", "--porcelain"))
	}
}

// Must-not 17: a registry that is not text names nothing. It is refused before the merges, and after them when
// they brought it.
func TestStoryIntegrateRegistryNotText(t *testing.T) {
	storySideBySide(t)
	for _, text := range []string{"\xff a_test.go\n", "\xe2\x80 a_test.go\n", "a_test.go test_é.py\n\x00"} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.BetweenRuns)
		f.put("a_test.go", "x\n")
		f.put("test_é.py", "x\n")
		f.commit("tests")
		f.branch("s1", "sprint", "ci-local", text)
		args := []string{"--onto", "sprint", "--base", "main", "--registry", "ci-local", "s1"}
		out, stderr := f.run(2, args...)
		if out != "MERGED s1\n" || !strings.Contains(stderr, "--registry ci-local is not text") {
			t.Errorf("%q: %q %q", text, out, stderr)
		}
		f.branch("s2", "sprint", "two.txt", "2\n")
		args[len(args)-1] = "s2"
		f.untouched("--registry ci-local is not text", args...)
	}
}

// Must-not 17, 20 and 33: the checks after the merges, in both layouts, the caller at the top and below it.
func TestStoryIntegrateChecks(t *testing.T) {
	storySideBySide(t)
	for _, from := range []struct {
		made *basetest.Prepared
		opts []basetest.Option
	}{{storyIntegrateMade, nil}, {storyIntegrateMadeInstalled, nil}, {storyIntegrateMade, []basetest.Option{basetest.In("deep/er")}},
		{storyIntegrateMadeInstalled, []basetest.Option{basetest.In("deep/er")}}} {
		f := storyIntegrateToChange(t, from.made, basetest.OnlyThisTest, from.opts...)
		f.put("two.md", storyIntegrateRecordHeading+"\n"+storyIntegrateRecordHeading+"\n")
		f.put("none.md", "x\n")
		f.put("new.txt", "x\n")
		f.put("a_test.go", "x\n")
		f.put("deep/er/story.md", "a file of the same name where the caller stands\n")
		f.commit("more")
		clean := []string{"--base", "main", "--append-only", "log.txt", "--append-only", "new.txt", "--story-file", "story.md", "--registry", "ci-local"}
		want := "ABSENT-AT-BASE new.txt\nRESULT PASS examined branches=0 story-files=1 logs=2 test-files=1 suites=0\n"
		if out, _ := f.run(0, clean...); out != want {
			t.Errorf("%q", out)
		}
		if out, _ := f.run(0, "--story-file", f.path("story.md")); !strings.HasPrefix(out, "RESULT PASS") {
			t.Error(out)
		}
		f.git("mv", "a_test.go", "t_test.go")
		f.put("log.txt", "two\nthree\n")
		f.commit("lost")
		out, _ := f.run(1, append(clean, "--story-file", "two.md", "--story-file", "none.md", "--story-file", "gone.md", "--story-file", "deep")...)
		want = "LOST-LINE log.txt one\nABSENT-AT-BASE new.txt\nDUP-RECORD two.md 2\nNO-RECORD none.md\nNO-RECORD gone.md\nNO-RECORD deep\nUNREGISTERED t_test.go\n" +
			"RESULT FAIL 6 examined branches=0 story-files=5 logs=2 test-files=1 suites=0\n"
		if out != want {
			t.Errorf("%q\nwant %q", out, want)
		}
		if out, _ := f.run(1, "--base", "main", "--registry", "no-such"); !strings.HasPrefix(out, "NO-REGISTRY no-such\nRESULT FAIL 1 ") {
			t.Error(out)
		}
	}
}

// Must-not 17: a test file that came as a rename, one whose name git prints in quotes, and a log that is gone.
func TestStoryIntegrateNewNames(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.git("checkout", "-q", "main")
	f.put("a_test.go", strings.Repeat("line\n", 50))
	f.commit("old test")
	f.git("checkout", "-q", "-B", "sprint")
	f.git("mv", "a_test.go", "b_test.go")
	f.put("test_é.py", "x\n")
	f.git("rm", "-q", "log.txt")
	f.commit("moved")
	out, _ := f.run(1, "--base", "main", "--append-only", "log.txt", "--registry", "ci-local")
	want := "LOST-LINE log.txt one\nLOST-LINE log.txt two\nUNREGISTERED b_test.go\nUNREGISTERED " + `"test_\303\251.py"` + "\nRESULT FAIL 4 examined branches=0 story-files=0 logs=1 test-files=2 suites=0\n"
	if out != want {
		t.Errorf("%q", out)
	}
}

// A log that cannot be read as one, and a base that the merges move: could not run.
func TestStoryIntegrateCannotRun(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.BetweenRuns)
	f.put("dir/x", "x\n")
	f.commit("dir")
	f.untouched("dir in", "--base", "HEAD", "--append-only", "dir")
	f.untouched("cannot look up", "--base", "HEAD", "--append-only", "../log.txt")
	f.branch("s1", "main", "one.txt", "1\n")
	if _, stderr := f.run(2, "--onto", "sprint", "--base", "HEAD", "--append-only", "log.txt", "s1"); !strings.Contains(stderr, "names another commit now") {
		t.Error(stderr)
	}
}

// Must-not 18, 19 and 33: the summary, the finding and the log for a clean, a failed and a vacuous suite.
func TestStoryIntegrateSuite(t *testing.T) {
	storySideBySide(t)
	const sum = "out/sum.txt"
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.BetweenRuns, basetest.In("deep"))
	run := f.w.Run
	var suite base.Cmd
	f.w.Run = func(k base.Cmd) base.Out {
		if k.Argv[0] == "bash" {
			suite = k
		}
		return run(k)
	}
	with := func(cmd string, more ...string) []string {
		return append([]string{"--story-file", "story.md", "--suite", cmd, "--suite-summary", sum}, more...)
	}
	// The suite runs at the top of the tree, both its streams in one log, and a clean one leaves no log.
	out, _ := f.run(0, with("test -f story.md && echo chatter && printf 'ok 1\\n' >&2")...)
	if out != "SUITE-SUMMARY out/sum.txt\nRESULT PASS examined branches=0 story-files=1 logs=0 test-files=0 suites=1\n" {
		t.Error(out)
	}
	if suite.Group != base.GroupShared {
		t.Errorf("the suite shares its group's signals as %d", suite.Group)
	}
	if !suite.OwnGroup {
		t.Error("on a terminal the suite is in the program's own group: a signal would leave what it started")
	}
	if got := f.get(sum); got != "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n" || len(f.logs()) != 0 {
		t.Errorf("%q %v", got, f.logs())
	}
	if suite.Dir != f.w.Root || suite.Timeout != 0 || suite.Idle != 1800*time.Second || !strings.HasPrefix(suite.OutputFile, f.path(".git/ai-dlc/integrate-suite-")) {
		t.Errorf("the suite was started as %+v", suite)
	}
	// A failed one that says what failed.
	out, _ = f.run(1, with("echo chatter; echo FAIL a; exit 3")...)
	if !strings.Contains(out, "SUITE-SUMMARY out/sum.txt\nSUITE-FAIL 3\nRESULT FAIL 1 ") || f.get(sum) != "suite_exit: 3\npass_lines: 0\nfail_lines: 1\nfailing: FAIL a\n" || len(f.logs()) != 0 {
		t.Errorf("%q %q %v", out, f.get(sum), f.logs())
	}
	// One that failed in other words, then a vacuous one in the same second: each has a log of its own, outside
	// the tree, that the summary names and does not hold.
	first := f.path(".git/ai-dlc/integrate-suite-20300102T030405Z.log")
	second := f.path(".git/ai-dlc/integrate-suite-20300102T030405Z-2.log")
	out, _ = f.run(1, with("echo boom; exit 1")...)
	if got := f.get(sum); !strings.Contains(out, "SUITE-FAIL 1\n") || !strings.Contains(got, "unmatched: ") || !strings.Contains(got, first) || strings.Contains(got, "boom") {
		t.Errorf("%q %q", out, got)
	}
	out, _ = f.run(1, with("echo 0 passed")...)
	if got := f.get(sum); !strings.Contains(out, "SUITE-VACUOUS\nRESULT FAIL 1 ") || !strings.Contains(got, "vacuous: ") || !strings.Contains(got, second) {
		t.Errorf("%q %q", out, got)
	}
	a, _ := os.ReadFile(first)
	b, _ := os.ReadFile(second)
	if string(a) != "boom\n" || string(b) != "0 passed\n" || len(f.logs()) != 2 {
		t.Errorf("%q %q %v", a, b, f.logs())
	}
	if got := f.git("status", "--porcelain"); got != "?? out/" {
		t.Errorf("in the tree: %q", got)
	}
	// The registry's runner, and a command that is not it.
	f.put("ci-local", "echo ok 1\n")
	f.git("add", "ci-local")
	f.git("commit", "-q", "-m", "runner")
	if out, _ := f.run(0, with("bash ./ci-local", "--base", "main", "--registry", "ci-local")...); strings.Contains(out, "SUITE-NOT") {
		t.Error(out)
	}
	if out, _ := f.run(1, with("echo ok 1", "--base", "main", "--registry", "ci-local")...); !strings.HasPrefix(out, "SUITE-NOT-REGISTRY ci-local\nSUITE-SUMMARY ") {
		t.Error(out)
	}
	// A summary named through a link is written where the link leads; one that cannot be written is no answer.
	if err := os.Symlink("real.txt", f.path("link.txt")); err != nil {
		t.Fatal(err)
	}
	f.run(0, "--story-file", "story.md", "--suite", "echo ok 1", "--suite-summary", "link.txt")
	if st, err := os.Lstat(f.path("link.txt")); err != nil || st.Mode()&os.ModeSymlink == 0 || !strings.HasPrefix(f.get("real.txt"), "suite_exit: 0") {
		t.Error("the link was written over")
	}
	f.run(2, "--story-file", "story.md", "--suite", "echo ok 1", "--suite-summary", "story.md/sum")
	// A summary that is there keeps its mode; one the suite made something else than a plain file is left alone.
	if err := os.Chmod(f.path("real.txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.run(0, "--story-file", "story.md", "--suite", "echo ok 1; echo ok 2", "--suite-summary", "real.txt")
	if st, err := os.Stat(f.path("real.txt")); err != nil || st.Mode().Perm() != 0o600 || !strings.Contains(f.get("real.txt"), "pass_lines: 2\n") {
		t.Errorf("%v %v %q", st, err, f.get("real.txt"))
	}
	if _, stderr := f.run(2, "--story-file", "story.md", "--suite", "rm pipe && mkfifo pipe && echo ok 1", "--suite-summary", "pipe"); !strings.Contains(stderr, "pipe is not a plain file") {
		t.Error(stderr)
	}
	if st, err := os.Lstat(f.path("pipe")); err != nil || st.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("the pipe was written over: %v %v", st, err)
	}
}

// storyIntegrateNoLogFS cannot make a suite's log, or cannot read it.
type storyIntegrateNoLogFS struct {
	base.FS
	write bool
}

func (s storyIntegrateNoLogFS) is(p string) bool { return strings.Contains(p, "/integrate-suite-") }

func (s storyIntegrateNoLogFS) WriteFile(p string, data []byte, mode uint32) error {
	if s.write && s.is(p) {
		return errors.New("no space left")
	}
	return s.FS.WriteFile(p, data, mode)
}

func (s storyIntegrateNoLogFS) ReadFile(p string) ([]byte, error) {
	if !s.write && s.is(p) {
		return nil, errors.New("input/output error")
	}
	return s.FS.ReadFile(p)
}

// Must-not 18: a suite that did not start, and one whose log cannot be made or read, are not judged: the summary
// says that the suite has not finished, and there is no RESULT.
func TestStoryIntegrateSuiteNotJudged(t *testing.T) {
	storySideBySide(t)
	args := []string{"--story-file", "story.md", "--suite", "echo ok 1", "--suite-summary", "sum"}
	f := storyIntegrateWorld(t)
	run := f.w.Run
	f.w.Run = func(k base.Cmd) base.Out {
		if k.Argv[0] == "bash" {
			if err := os.WriteFile(k.OutputFile, []byte("ok 1\n"), 0o644); err != nil {
				t.Error(err)
			}
			return base.Out{Err: errors.New("no such program")}
		}
		return run(k)
	}
	if out, stderr := f.run(2, args...); out != "" || !strings.Contains(stderr, "the suite did not run: no such program") || f.get("sum") != storyIntegrateSuiteOpen {
		t.Errorf("%q %q %q", out, stderr, f.get("sum"))
	}
	f.w.Run = run
	real := f.w.FS
	for write, why := range map[bool]string{true: "log cannot be written: no space left", false: "log cannot be read: input/output error"} {
		f.put("sum", "an earlier answer\n")
		f.w.FS = storyIntegrateNoLogFS{real, write}
		if out, stderr := f.run(2, args...); out != "" || !strings.Contains(stderr, why) || f.get("sum") != storyIntegrateSuiteOpen {
			t.Errorf("%q %q %q", out, stderr, f.get("sum"))
		}
	}
}

// Must-not 19: the suite still runs after a conflict, on the tree the conflict was taken out of.
func TestStoryIntegrateSuiteAfterConflict(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.branch("s2", "main", "shared.txt", "two\n")
	f.branch("s3", "main", "shared.txt", "three\n")
	out, _ := f.run(1, "--onto", "sprint", "--suite", "grep -q two shared.txt && echo ok 1", "--suite-summary", "sum", "s2", "s3")
	if out != "MERGED s2\nCONFLICT s3 shared.txt\nSUITE-SUMMARY sum\nRESULT FAIL 1 examined branches=2 story-files=0 logs=0 test-files=0 suites=1\n" {
		t.Error(out)
	}
}

// signalled starts a merge of s1 and ends the run with a signal where git merge would have run; at does what git
// had done by then. The run begins at the merges.
func (f *storyIntegrateWorldT) signalled(at func(git func(base.Cmd) base.Out, merge base.Cmd)) {
	f.t.Helper()
	f.signalledAt("merge", at)
}

// signalledAt ends the run where the git command of that name would have run.
func (f *storyIntegrateWorldT) signalledAt(word string, at func(git func(base.Cmd) base.Out, k base.Cmd)) {
	f.t.Helper()
	f.signalledIn(func(w base.World) { storyIntegrateMerges(w, []string{"s1"}) }, word, at)
}

// signalledWhole is signalled for the whole verb. more is arguments beside the merge's.
func (f *storyIntegrateWorldT) signalledWhole(at func(git func(base.Cmd) base.Out, merge base.Cmd), more ...string) {
	f.t.Helper()
	f.signalledIn(func(w base.World) { StoryIntegrate(w, append(more, "--onto", "sprint", "s1")) }, "merge", at)
}

func (f *storyIntegrateWorldT) signalledIn(verb func(base.World), word string, at func(git func(base.Cmd) base.Out, k base.Cmd)) {
	f.t.Helper()
	run := f.w.Run
	w := f.w
	ended := make(chan int)
	w.Run = func(k base.Cmd) base.Out {
		if !slices.Contains(k.Argv, word) {
			return run(k)
		}
		at(run, k)
		ended <- base.EndOnSignal(w, "ai-dlc", 15)
		select {} // the verb hears no more
	}
	go func() {
		defer func() { ended <- -1 }() // the verb ended, or a test helper did, before the signal
		verb(w)
	}()
	if exit := <-ended; exit != 143 {
		f.t.Errorf("exit %d", exit)
	}
	f.w.Run = storyIntegrateNamed(base.OSRunEnv(f.w.Root, basetest.CleanEnv)) // the signal stopped the World's own
	if f.c.Stdout() != "" {
		f.t.Errorf("printed %q", f.c.Stdout())
	}
}

// Must-not 21: a signal during a merge. The exit function puts the tree back through the World it is handed,
// when git had said it was merging and when it was stopped before that, and the next run merges.
func TestStoryIntegrateSignalMidMerge(t *testing.T) {
	storySideBySide(t)
	const conflict, files, index = "a conflict", "files only", "files and index"
	for _, c := range []string{conflict, files, index} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.branch("s1", "main", "shared.txt", "story\n")
		f.git("checkout", "-q", "s1")
		f.put("a_new", "story\n")
		f.put("empty/a_new", "story\n")
		f.put("new/deep/a_new", "story\n")
		f.commit("new")
		f.git("checkout", "-q", "sprint")
		if c == conflict {
			f.put("shared.txt", "sprint\n")
			f.commit("mine")
		}
		if err := os.Mkdir(f.path("empty"), 0o755); err != nil {
			t.Fatal(err)
		}
		head, shared := f.git("rev-parse", "HEAD"), f.get("shared.txt")
		signalled := f.signalled
		if c == conflict {
			signalled = func(at func(func(base.Cmd) base.Out, base.Cmd)) { f.signalledWhole(at) }
		}
		signalled(func(git func(base.Cmd) base.Out, merge base.Cmd) {
			switch c {
			case conflict:
				if out := git(merge); out.Exit != 1 || !f.merging() {
					t.Errorf("no conflict to stop in: %+v", out)
				}
			case files:
				for _, p := range []string{"shared.txt", "a_new", "empty/a_new", "new/deep/a_new"} {
					f.put(p, "story\n")
				}
			case index:
				f.git("merge", "-q", "--squash", "s1")
				if f.merging() || f.git("diff", "--cached", "--name-only") == "" {
					t.Error("the index is not the merge's")
				}
			}
		})
		if f.merging() || f.git("status", "--porcelain") != "" || f.get("shared.txt") != shared || f.git("rev-parse", "HEAD") != head || f.c.Stderr() != "" {
			t.Errorf("%s: merging %v, status %q, file %q, said %q", c, f.merging(), f.git("status", "--porcelain"), f.get("shared.txt"), f.c.Stderr())
		}
		if _, err := os.Stat(f.path("new")); err == nil {
			t.Errorf("%s: a directory of the merge's is left", c)
		}
		if _, err := os.Stat(f.path("empty")); err != nil && c == files {
			t.Errorf("%s: a directory that was there is gone", c)
		}
		switch c {
		case files:
			if out, _ := f.merge(0, "s1"); out != "MERGED s1\n" || f.get("new/deep/a_new") != "story\n" {
				t.Errorf("%s: %q", c, out)
			}
		case index: // and by the whole verb
			if out, _ := f.run(0, "--onto", "sprint", "s1"); !strings.HasPrefix(out, "MERGED s1\nRESULT PASS ") || f.get("new/deep/a_new") != "story\n" {
				t.Errorf("%s: %q", c, out)
			}
		}
	}
}

// Must-not 21: what a signal's undo leaves alone: a file that is not the merge's in a directory that is, and every
// file of a merge that was committed.
func TestStoryIntegrateSignalKeeps(t *testing.T) {
	storySideBySide(t)
	world := func() *storyIntegrateWorldT {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.branch("s1", "main", "new/a_new", "story\n")
		return f
	}
	f := world()
	f.signalled(func(func(base.Cmd) base.Out, base.Cmd) {
		f.put("new/a_new", "story\n")
		f.put("new/other", "other\n")
	})
	if f.get("new/other") != "other\n" || f.get("new/a_new") != "<absent>" || f.c.Stderr() != "" {
		t.Errorf("%q %q %q", f.get("new/other"), f.get("new/a_new"), f.c.Stderr())
	}
	f = world()
	f.signalled(func(git func(base.Cmd) base.Out, merge base.Cmd) {
		if out := git(merge); out.Exit != 0 {
			t.Errorf("%+v", out)
		}
	})
	if f.git("rev-parse", "HEAD^2") != f.git("rev-parse", "s1") || f.git("status", "--porcelain") != "" || f.get("new/a_new") != "story\n" || f.c.Stderr() != "" {
		t.Errorf("status %q, said %q", f.git("status", "--porcelain"), f.c.Stderr())
	}
}

// written has git merge itself write the merge's files and stop before the commit; with index false the index and
// the word that a merge is under way are not written yet.
func (f *storyIntegrateWorldT) written(git func(base.Cmd) base.Out, merge base.Cmd, index bool) {
	f.t.Helper()
	merge.Argv = append([]string{}, merge.Argv...)
	merge.Argv[slices.Index(merge.Argv, "--commit")] = "--no-commit"
	if out := git(merge); out.Err != nil || out.Exit > 1 || !f.merging() {
		f.t.Errorf("no merge to stop in: %d %v %s", out.Exit, out.Err, out.Stderr)
	}
	if !index {
		f.git("reset", "-q", "HEAD")
	}
}

// Must-not 21: the undo reads every name as it is written, whatever it holds. A tracked file that differs from HEAD
// and is not the merge's stays as it is, and is said, whether git had written its index or not.
func TestStoryIntegrateSignalOtherChange(t *testing.T) {
	storySideBySide(t)
	for _, name := range []string{"shared.txt", "[ls]*.txt", ":(top)x"} {
		for _, index := range []bool{false, true} {
			f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
			f.git("checkout", "-q", "main")
			f.put(name, "base\n")
			f.put("story.md", "more\n")
			f.commit("named")
			f.git("checkout", "-q", "-B", "sprint")
			f.branch("s1", "sprint", name, "story\n")
			head := f.git("rev-parse", "HEAD")
			signalled := f.signalled
			if name == "shared.txt" && index {
				signalled = func(at func(func(base.Cmd) base.Out, base.Cmd)) { f.signalledWhole(at) }
			}
			signalled(func(git func(base.Cmd) base.Out, merge base.Cmd) {
				f.written(git, merge, index)
				if f.get(name) != "story\n" {
					t.Error("git merge wrote nothing")
				}
				f.put("log.txt", "someone's\n")
			})
			if f.get(name) != "base\n" || f.get("log.txt") != "someone's\n" || f.git("status", "--porcelain") != "M log.txt" || f.merging() || f.git("rev-parse", "HEAD") != head {
				t.Errorf("%s, index %v: %q %q %q", name, index, f.get(name), f.get("log.txt"), f.git("status", "--porcelain"))
			}
			if want := "story integrate: after the merge under way was undone, the sprint tree has uncommitted changes: [\"log.txt\"]\n"; f.c.Stderr() != want {
				t.Errorf("%s, index %v: said %q", name, index, f.c.Stderr())
			}
		}
	}
}

// Must-not 20: a tracked file changes while a merge runs that ends in a conflict, or in no commit at all. The merge's
// files are put back, that one stays as it is and ends the run by its name; no later branch is merged and nothing is
// kept in a commit.
func TestStoryIntegrateOtherChange(t *testing.T) {
	storySideBySide(t)
	for _, conflict := range []bool{true, false} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.branch("s1", "main", "shared.txt", "story\n")
		f.branch("s2", "main", "two.txt", "two\n")
		if conflict {
			f.put("shared.txt", "sprint\n")
			f.commit("mine")
		}
		commits := func() int {
			return strings.Count(f.git("cat-file", "--batch-all-objects", "--batch-check=%(objecttype)"), "commit")
		}
		head, shared, refs, had := f.git("rev-parse", "HEAD"), f.get("shared.txt"), f.git("for-each-ref"), commits()
		w := f.w
		w.Run = func(k base.Cmd) base.Out {
			if len(k.Argv) < 2 || k.Argv[1] != "merge" {
				return f.w.Run(k)
			}
			if conflict {
				out := f.w.Run(k)
				if out.Exit != 1 || !f.merging() {
					t.Errorf("no conflict: %+v", out)
				}
				f.put("log.txt", "someone's\n")
				return out
			}
			f.written(f.w.Run, k, true)
			f.put("log.txt", "someone's\n")
			return base.Out{}
		}
		if exit := base.RunProgram(w, "ai-dlc", []string{"story", "integrate", "--onto", "sprint", "s1", "s2"}); exit != 2 || f.c.Stdout() != "" {
			t.Errorf("conflict %v: exit %d, printed %q", conflict, exit, f.c.Stdout())
		}
		want := "story integrate: git merge s1 reported no failure and did not end in a commit of the merge; after it was undone, the sprint tree has uncommitted changes: [\"log.txt\"]\n"
		if conflict {
			want = "story integrate: after the merge of s1 failed and was undone, the sprint tree has uncommitted changes: [\"log.txt\"]\n"
		}
		if f.c.Stderr() != want {
			t.Errorf("conflict %v: said %q", conflict, f.c.Stderr())
		}
		if f.get("log.txt") != "someone's\n" || f.get("shared.txt") != shared || f.git("status", "--porcelain") != "M log.txt" || f.merging() {
			t.Errorf("conflict %v: %q %q, status %q", conflict, f.get("log.txt"), f.get("shared.txt"), f.git("status", "--porcelain"))
		}
		if f.git("rev-parse", "HEAD") != head || f.git("for-each-ref") != refs || commits() != had {
			t.Errorf("conflict %v: HEAD, a ref or the commits changed", conflict)
		}
	}
}

// Must-not 18: what a run that came to its end wrote of its suite is what is there when the program has ended.
func TestStoryIntegrateSummaryStands(t *testing.T) {
	storySideBySide(t)
	for cmd, want := range map[string]string{
		"echo ok 1":           "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n",
		"echo FAIL a; exit 3": "suite_exit: 3\npass_lines: 0\nfail_lines: 1\nfailing: FAIL a\n",
	} {
		f := storyIntegrateWorld(t)
		exit := base.RunProgram(f.w, "ai-dlc", []string{"story", "integrate", "--story-file", "story.md", "--suite", cmd, "--suite-summary", "sum"})
		if got := f.get("sum"); got != want || (exit == 0) != (cmd == "echo ok 1") {
			t.Errorf("%q: exit %d, summary %q", cmd, exit, got)
		}
	}
}

// Must-not 20: a file named as git names the checked-out commit, HEAD's own or the story's.
func TestStoryIntegrateNamedHEAD(t *testing.T) {
	storySideBySide(t)
	for _, story := range []bool{false, true} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		if !story {
			f.put("HEAD", "mine\n")
		}
		f.put("shared.txt", "sprint\n")
		f.commit("mine")
		f.git("checkout", "-q", "-b", "s1", "main", "--")
		f.put("shared.txt", "story\n")
		if story {
			f.put("HEAD", "story\n")
		}
		f.commit("s1")
		f.git("checkout", "-q", "sprint", "--")
		before := f.tree()
		if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 shared.txt\n") || stderr != "" {
			t.Errorf("story %v: %q %q", story, out, stderr)
		}
		if f.tree() != before || f.merging() || f.git("status", "--porcelain") != "" {
			t.Errorf("story %v: status %q", story, f.git("status", "--porcelain"))
		}
	}
}

// Must-not 20: text that comes into a tracked file once the first merge is done stays, whether the next merge has not
// started yet or git itself will not start it. The merges done before are kept.
func TestStoryIntegrateBetweenMerges(t *testing.T) {
	storySideBySide(t)
	for _, late := range []bool{false, true} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.branch("s0", "main", "zero.txt", "0\n")
		f.branch("s1", "main", "shared.txt", "story\n")
		w := f.w
		merges := 0
		w.Run = func(k base.Cmd) base.Out {
			if len(k.Argv) < 2 || k.Argv[1] != "merge" {
				return f.w.Run(k)
			}
			if merges++; late && merges == 2 {
				f.put("shared.txt", "someone's\n")
			}
			out := f.w.Run(k)
			if !late {
				f.put("shared.txt", "someone's\n")
			}
			return out
		}
		exit := base.RunProgram(w, "ai-dlc", []string{"story", "integrate", "--onto", "sprint", "s0", "s1"})
		want, started := "before the merge of s1, ", 1
		if late {
			want, started = "after the merge of s1 failed and was undone, ", 2
		}
		want = "story integrate: " + want + "the sprint tree has uncommitted changes: [\"shared.txt\"]\n"
		if exit != 2 || f.c.Stdout() != "MERGED s0\n" || f.c.Stderr() != want || merges != started {
			t.Errorf("late %v: exit %d, printed %q, said %q, merges %d", late, exit, f.c.Stdout(), f.c.Stderr(), merges)
		}
		if f.get("shared.txt") != "someone's\n" || f.get("zero.txt") != "0\n" || f.git("status", "--porcelain") != "M shared.txt" || f.git("rev-parse", "HEAD^2") != f.git("rev-parse", "s0") {
			t.Errorf("late %v: %q, status %q", late, f.get("shared.txt"), f.git("status", "--porcelain"))
		}
	}
}

// Must-not 20: a git merge that ends before it wrote its index. What holds just what the merge writes is taken out
// again; anything else stays.
func TestStoryIntegrateStoppedMerge(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.git("checkout", "-q", "-b", "s1")
	for _, p := range []string{"shared.txt", "story.md", "new/a", "new/b", "c"} {
		f.put(p, "story\n")
	}
	f.git("rm", "-q", "ci-local")
	f.commit("s1")
	f.git("checkout", "-q", "sprint")
	gone := f.get("ci-local")
	w := f.w
	w.Run = func(k base.Cmd) base.Out {
		if len(k.Argv) < 2 || k.Argv[1] != "merge" {
			return f.w.Run(k)
		}
		for _, p := range []string{"shared.txt", "new/a"} {
			f.put(p, "story\n")
		}
		if err := os.Remove(f.path("ci-local")); err != nil {
			t.Error(err)
		}
		f.put("story.md", "someone's\n")
		f.put("new/b", "someone's\n")
		f.put("log.txt", "someone's\n")
		f.git("add", "log.txt")
		return base.Out{Exit: 2}
	}
	exit := base.RunProgram(w, "ai-dlc", []string{"story", "integrate", "--onto", "sprint", "s1"})
	if exit != 2 || f.c.Stderr() != "story integrate: new/b is left as it is: it is not what the merge of s1 would write there\nstory integrate: after the merge of s1 failed and was undone, the sprint tree has uncommitted changes: [\"log.txt\" \"story.md\"]\n" {
		t.Errorf("exit %d, said %q", exit, f.c.Stderr())
	}
	for p, want := range map[string]string{"shared.txt": "base\n", "new/a": "<absent>", "c": "<absent>", "ci-local": gone, "story.md": "someone's\n", "new/b": "someone's\n", "log.txt": "someone's\n"} {
		if f.get(p) != want {
			t.Errorf("%s holds %q, want %q", p, f.get(p), want)
		}
	}
}

// Must-not 20: the story changes a file git reads to compare any other: the submodules' list, which a conflict leaves
// unreadable, and the attributes, by which a file nobody touched differs and one the merge wrote does not.
func TestStoryIntegrateGitsOwnFiles(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	list := func(name string) {
		f.module(name)
		f.put(".gitmodules", "[submodule \""+name+"\"]\n\tpath = "+name+"\n\turl = ./"+name+"\n")
		f.git("add", ".gitmodules")
		f.git("commit", "-q", "-m", name)
	}
	f.git("checkout", "-q", "-b", "s1")
	list("sa")
	f.git("checkout", "-q", "sprint")
	if err := os.RemoveAll(f.path("sa")); err != nil {
		t.Fatal(err)
	}
	list("sb")
	before := f.tree()
	if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 .gitmodules\n") || stderr != "" {
		t.Errorf("%q %q", out, stderr)
	}
	if f.tree() != before || f.merging() || f.git("status", "--porcelain") != "" {
		t.Errorf("status %q, the tree is\n%swas\n%s", f.git("status", "--porcelain"), f.tree(), before)
	}

	f = storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.git("checkout", "-q", "main")
	f.put(".gitattributes", "log.txt text eol=lf\n")
	f.commit("attributes")
	f.git("checkout", "-q", "-B", "sprint")
	f.git("checkout", "-q", "-b", "s1")
	f.put(".gitattributes", "# none\n")
	f.put("shared.txt", "story\n")
	f.commit("s1")
	f.git("checkout", "-q", "sprint")
	f.put("shared.txt", "sprint\n")
	f.commit("mine")
	f.put("log.txt", "one\r\ntwo\r\n")
	f.git("add", "log.txt")
	if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 shared.txt\n") || stderr != "" || f.get("log.txt") != "one\r\ntwo\r\n" || f.git("status", "--porcelain") != "" {
		t.Errorf("%q %q %q, status %q", out, stderr, f.get("log.txt"), f.git("status", "--porcelain"))
	}
}

// Must-not 20: by the story's attributes the text it gave a file reads as HEAD's; it is put back all the same.
func TestStoryIntegrateAttributesHide(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.git("checkout", "-q", "-b", "s1")
	f.put("log.txt", "one\r\ntwo\r\nthree\r\n")
	f.put("shared.txt", "story\n")
	f.commit("s1")
	f.put(".gitattributes", "log.txt text\n")
	f.git("add", ".gitattributes")
	f.git("commit", "-q", "-m", "attributes")
	f.git("checkout", "-q", "-f", "sprint")
	f.put(".gitattributes", "# none\n")
	f.put("shared.txt", "sprint\n")
	f.commit("mine")
	before := f.tree()
	run := f.w.Run
	f.w.Run = func(k base.Cmd) base.Out { // the file is older than git's index: git then trusts what it noted of it
		if slices.Contains(k.Argv, "reset") {
			old := time.Now().Add(-time.Hour)
			if err := os.Chtimes(f.path("log.txt"), old, old); err != nil {
				t.Error(err)
			}
		}
		return run(k)
	}
	if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 ") || stderr != "" {
		t.Errorf("%q %q", out, stderr)
	}
	if f.tree() != before || f.git("status", "--porcelain") != "" {
		t.Errorf("log.txt holds %q, status %q", f.get("log.txt"), f.git("status", "--porcelain"))
	}
}

// storyIntegrateWithSubmodule is a copy of storyIntegrateSubmodule, and the three commits of the repository it holds.
func storyIntegrateWithSubmodule(t *testing.T) (f *storyIntegrateWorldT, commits []string) {
	t.Helper()
	f = storyIntegrateToChange(t, storyIntegrateSubmodule, basetest.OnlyThisTest)
	return f, strings.Fields(f.git("-C", "sub", "rev-list", "--reverse", "origin/main"))
}

// Must-not 20 and 21: git leaves a submodule's checkout where it was when a merge records another commit of it. That
// is no change of someone's for the merges after it, and nothing in the submodule is written, whatever the settings.
func TestStoryIntegrateSubmoduleMoved(t *testing.T) {
	storySideBySide(t)
	for _, dirty := range []bool{false, true} {
		f, at := storyIntegrateWithSubmodule(t)
		f.git("checkout", "-q", "-b", "s0")
		f.git("-C", "sub", "checkout", "-q", at[1])
		f.commit("s0")
		f.git("checkout", "-q", "-b", "s1")
		f.git("-C", "sub", "checkout", "-q", at[2])
		f.put("shared.txt", "story\n")
		f.commit("s1")
		f.git("-C", "sub", "checkout", "-q", at[0])
		f.git("checkout", "-q", "sprint")
		f.branch("s2", "main", "two.txt", "2\n")
		f.put("shared.txt", "sprint\n")
		f.commit("mine")
		text := "1\n"
		if dirty {
			f.put(".git/config", f.get(".git/config")+"[submodule]\n\trecurse = true\n[submodule \"sub\"]\n\tignore = dirty\n")
			text = "1\nmine\n"
			f.put("sub/t", text)
		}
		out, stderr := f.merge(1, "s0", "s1", "s2")
		if out != "MERGED s0\nCONFLICT s1 shared.txt\nMERGED s2\n" || stderr != "" {
			t.Errorf("dirty %v: %q %q", dirty, out, stderr)
		}
		if f.get("sub/t") != text || f.git("-C", "sub", "rev-parse", "HEAD") != at[0] || f.get("shared.txt") != "sprint\n" {
			t.Errorf("dirty %v: sub/t holds %q", dirty, f.get("sub/t"))
		}
		f.untouched("uncommitted changes: [\"sub\"]", "--onto", "sprint", "s1") // no merge of this run moved it
	}

	// A signal after the commit: the merge stands, and there is nothing to say of the submodule.
	f, at := storyIntegrateWithSubmodule(t)
	f.git("checkout", "-q", "-b", "s1")
	f.git("-C", "sub", "checkout", "-q", at[1])
	f.commit("s1")
	f.git("-C", "sub", "checkout", "-q", at[0])
	f.git("checkout", "-q", "sprint")
	f.signalled(func(git func(base.Cmd) base.Out, merge base.Cmd) {
		if out := git(merge); out.Exit != 0 {
			t.Errorf("%+v", out)
		}
		f.put("log.txt", "someone's\n")
	})
	if f.c.Stderr() != "" || f.git("rev-parse", "HEAD^2") != f.git("rev-parse", "s1") || f.get("log.txt") != "someone's\n" {
		t.Errorf("said %q, log %q", f.c.Stderr(), f.get("log.txt"))
	}
}

// Must-not 20: a submodule's directory that cannot be read does not keep the undo from the merge's files.
func TestStoryIntegrateSubmoduleUnreadable(t *testing.T) {
	storySideBySide(t)
	if os.Getuid() == 0 {
		t.Skip("the superuser reads it all the same")
	}
	f, at := storyIntegrateWithSubmodule(t)
	f.git("checkout", "-q", "-b", "s1")
	f.git("-C", "sub", "checkout", "-q", at[1])
	f.put("shared.txt", "story\n")
	f.commit("s1")
	f.git("-C", "sub", "checkout", "-q", at[0])
	f.git("checkout", "-q", "sprint")
	f.branch("s2", "main", "two.txt", "2\n")
	f.put("shared.txt", "sprint\n")
	f.commit("mine")
	if err := os.Chmod(f.path("sub"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(f.path("sub"), 0o755) })
	out, stderr := f.merge(1, "s1", "s2")
	if !strings.HasPrefix(out, "CONFLICT s1 shared.txt\nMERGED s2\n") || stderr != "" || f.get("shared.txt") != "sprint\n" {
		t.Errorf("%q %q, shared.txt holds %q", out, stderr, f.get("shared.txt"))
	}
}

// Must-not 20: git's index alone tells what the merge wrote, a renamed file's old name and a submodule that is set
// to be passed over included.
func TestStoryIntegrateIndexTells(t *testing.T) {
	storySideBySide(t)
	f, _ := storyIntegrateWithSubmodule(t)
	f.put("old.txt", strings.Repeat("a line of text\n", 20))
	f.commit("old")
	f.git("checkout", "-q", "-b", "s1")
	f.git("mv", "old.txt", "renamed.txt")
	f.git("rm", "-q", "-f", "--cached", "sub")
	f.put("shared.txt", "story\n")
	if err := os.RemoveAll(f.path("sub")); err != nil {
		t.Fatal(err)
	}
	f.commit("s1")
	f.git("checkout", "-q", "sprint")
	f.put("shared.txt", "sprint\n")
	f.commit("mine")
	f.put(".git/config", f.get(".git/config")+"[submodule \"sub\"]\n\tignore = all\n[diff]\n\trenames = true\n")
	if st, err := os.Stat(f.path("sub")); err != nil || !st.IsDir() {
		t.Fatal("the submodule has no directory")
	}
	run, head := f.w.Run, f.git("rev-parse", "HEAD^{tree}")
	f.w.Run = func(k base.Cmd) base.Out {
		if len(k.Argv) > 1 && k.Argv[1] == "merge-tree" { // it tells of nothing
			return base.Out{Exit: 1, Stdout: []byte(head + "\n")}
		}
		return run(k)
	}
	out, stderr := f.merge(1, "s1")
	if !strings.HasPrefix(out, "CONFLICT s1 shared.txt\n") || stderr != "" || f.get("old.txt") == "<absent>" || f.get("shared.txt") != "sprint\n" {
		t.Errorf("%q %q, status %q", out, stderr, f.git("status", "--porcelain"))
	}
	if st, err := os.Stat(f.path("sub")); err != nil || !st.IsDir() {
		t.Error("the submodule's directory is not back")
	}
}

// Must-not 21: a signal while the suite runs. No process of its group is left, the part of a log it wrote is
// taken away, and the summary, an earlier run's pass before, says that the suite has not finished.
func TestStoryIntegrateSignalInSuite(t *testing.T) {
	storySideBySide(t)
	for _, old := range []string{"", "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n"} {
		storyIntegrateSignalInSuite(t, old)
	}
}

func storyIntegrateSignalInSuite(t *testing.T, old string) {
	t.Helper()
	f := storyIntegrateWorld(t)
	if old != "" {
		f.put("sum", old)
	}
	pipe := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	ends, err := os.OpenFile(pipe, os.O_RDWR, 0) // both ends, so that no open waits for the other side
	if err != nil {
		t.Fatal(err)
	}
	defer ends.Close()
	pgid := 0
	run := f.w.Run
	w := f.w
	w.Run = func(k base.Cmd) base.Out {
		if k.Argv[0] == "bash" {
			k.Env = append(k.Env, "PIPE="+pipe)
		}
		return run(k)
	}
	go func() {
		StoryIntegrate(w, []string{"--story-file", "story.md", "--suite", `echo part; sleep 600 & echo $(ps -o pgid= -p $$) >"$PIPE"; wait`, "--suite-summary", "sum"})
		ends.WriteString("0\n") // where it ended before its suite wrote, the test says so and does not wait
	}()
	line, err := bufio.NewReader(ends).ReadString('\n') // answers when the suite has written its number
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range strings.Trim(line, "\n ") {
		pgid = pgid*10 + int(d-'0')
	}
	if pgid < 2 || syscall.Kill(-pgid, 0) != nil || len(f.logs()) != 1 {
		t.Fatalf("the suite does not run: group %d, logs %v", pgid, f.logs())
	}
	if exit := base.EndOnSignal(w, "ai-dlc", 2); exit != 130 {
		t.Errorf("exit %d", exit)
	}
	if syscall.Kill(-pgid, 0) == nil {
		t.Error("the suite's processes are still running")
	}
	if f.get("sum") != storyIntegrateSuiteOpen || len(f.logs()) != 0 || strings.Contains(f.c.Stdout(), "RESULT") {
		t.Errorf("summary %q, logs %v, printed %q", f.get("sum"), f.logs(), f.c.Stdout())
	}
}

// storyIntegrateStopped is a merge stopped by a signal after git had written files and before it wrote its index.
type storyIntegrateStopped struct {
	name        string
	sprint, one func(f *storyIntegrateWorldT) // what each side does to the common base
	config      string
	here        func(f *storyIntegrateWorldT) // what the caller has in the tree beside HEAD
	wrote       func(f *storyIntegrateWorldT) // what git had written by the signal
	rerun       int                           // the exit of the next run
}

// Must-not 21: the names the merge writes are those of the merged tree. Either side's rename moves them to names
// that neither commit's own changes hold; a conflict's files have names of their own.
func TestStoryIntegrateSignalNames(t *testing.T) {
	storySideBySide(t)
	long := strings.Repeat("line\n", 30)
	mv := func(from, to string) func(*storyIntegrateWorldT) {
		return func(f *storyIntegrateWorldT) { f.git("mv", from, to) }
	}
	put := func(p, text string) func(*storyIntegrateWorldT) {
		return func(f *storyIntegrateWorldT) { f.put(p, text) }
	}
	remove := func(f *storyIntegrateWorldT, p string) {
		if err := os.Remove(f.path(p)); err != nil {
			t.Fatal(err)
		}
	}
	const follow = "[merge]\n\tdirectoryRenames = true\n"
	const exact = "[merge]\n\tdirectoryRenames = false\n"
	for _, c := range []storyIntegrateStopped{
		{name: "HEAD renamed a file", sprint: mv("a.txt", "b.txt"), one: put("a.txt", long+"more\n"), wrote: put("b.txt", long+"more\n")},
		{name: "HEAD renamed a directory", config: follow, sprint: mv("old", "new"), one: put("old/x", "x\n"), wrote: put("new/x", "x\n")},
		{name: "HEAD renamed a directory, not followed", config: exact, sprint: mv("old", "new"), one: put("old/x", "x\n"), wrote: put("old/x", "x\n")},
		{name: "the story renamed a directory", config: follow, sprint: put("old/h", "h\n"), one: mv("old", "new"), wrote: func(f *storyIntegrateWorldT) {
			remove(f, "old/h")
			f.put("new/h", "h\n")
			f.put("new/a", long)
		}},
		{name: "a file against a directory", rerun: 1, sprint: put("d", "file\n"), one: put("d/f", "story\n"), wrote: func(f *storyIntegrateWorldT) {
			remove(f, "d")
			f.put("d/f", "story\n")
			f.put("d~HEAD", "file\n")
		}},
		{name: "an empty directory of the caller's", sprint: put("log.txt", "one\n"), one: put("d", "story\n"),
			here: func(f *storyIntegrateWorldT) {
				if err := os.MkdirAll(f.path("d/in"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
			wrote: func(f *storyIntegrateWorldT) {
				remove(f, "d/in")
				remove(f, "d")
				f.put("d", "story\n")
			}},
	} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.git("checkout", "-q", "main")
		f.put("a.txt", long)
		f.put("old/a", long)
		f.commit("more")
		f.git("checkout", "-q", "-b", "s1")
		c.one(f)
		f.commit("s1")
		f.git("checkout", "-q", "-B", "sprint", "main")
		c.sprint(f)
		f.commit("mine")
		f.put(".git/config", f.get(".git/config")+c.config)
		if c.here != nil {
			c.here(f)
		}
		before := f.tree()
		f.signalled(func(func(base.Cmd) base.Out, base.Cmd) { c.wrote(f) })
		if after := f.tree(); after != before || f.git("status", "--porcelain") != "" || f.c.Stderr() != "" {
			t.Errorf("%s: status %q, said %q, the tree is\n%swas\n%s", c.name, f.git("status", "--porcelain"), f.c.Stderr(), after, before)
		}
		if out, _ := f.merge(c.rerun, "s1"); c.rerun == 0 && out != "MERGED s1\n" {
			t.Errorf("%s: %q", c.name, out)
		}
	}
}

// tree is every name of the working tree, with a file's text and a link's target.
func (f *storyIntegrateWorldT) tree() string {
	f.t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(f.w.Root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case d.IsDir() && d.Name() == ".git":
			return filepath.SkipDir
		case d.Type()&os.ModeSymlink != 0:
			to, err := os.Readlink(p)
			b.WriteString(p + " -> " + to + "\n")
			return err
		case d.IsDir():
			b.WriteString(p + "/\n")
			return nil
		}
		text, err := os.ReadFile(p)
		b.WriteString(p + " " + string(text) + "\n")
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return b.String()
}

// Must-not 16 and 21: a file or a link of the caller's in the merge's way that git does not track, ignored or not,
// has the branch reported and not merged. The merge is not started, so no signal can come to it, and the run goes on:
// one row runs the verb for that, and every row asks look, which the verb asks before each merge, in one tree.
func TestStoryIntegrateInTheWay(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateCopy(t, storyIntegrateWays)
	f.put(".git/info/exclude", "ig1\n")
	f.put("ig1", "mine\n")
	before, merges := f.tree(), 0
	run := f.w.Run
	f.w.Run = func(k base.Cmd) base.Out {
		if len(k.Argv) > 1 && k.Argv[1] == "merge" {
			merges++
		}
		return run(k)
	}
	out, stderr := f.run(1, "--onto", "sprint", "file")
	if !strings.HasPrefix(out, "CONFLICT file\nRESULT FAIL 1 ") || !strings.Contains(stderr, ": ig1 is in the merge's way") {
		t.Errorf("%q %q", out, stderr)
	}
	if after := f.tree(); after != before || merges != 0 {
		t.Errorf("%d merges, the tree is\n%swas\n%s", merges, after, before)
	}
	f.put(".git/info/exclude", "") // a file that git does not ignore does not stop the run either
	if out, _ := f.run(1, "--onto", "sprint", "file", "s2"); !strings.HasPrefix(out, "CONFLICT file\nMERGED s2\n") {
		t.Errorf("%q", out)
	}

	outside := t.TempDir()
	if err := os.WriteFile(outside+"/f", []byte("outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f = storyIntegrateCopy(t, storyIntegrateWays)
	r := f.asked()
	at := map[string]string{}
	for _, name := range []string{"HEAD", "file", "dir", "name", "gone"} {
		sha, err := r.commit(name)
		if err != nil || sha == "" {
			t.Fatalf("%s: %q %v", name, sha, err)
		}
		at[name] = sha
	}
	for name, c := range map[string]struct{ branch, way, put string }{ // put is the file of the caller's, "" for a link under d
		"a file":                                {"file", "ig1", "ig1"},
		"a file for a directory":                {"dir", "d", "d"},
		"a link for a directory":                {"dir", "d", ""},
		"a link for a file":                     {"name", "d", ""},
		"a file in a directory for a file":      {"name", "d/in/mine", "d/in/mine"},
		"a file in HEAD's directory for a file": {"gone", "old/mine", "old/mine"},
	} {
		for ignore, text := range map[string]string{"ignored": "ig1\n/d\nmine\n", "not ignored": ""} {
			for _, p := range []string{"ig1", "d", "old/mine"} { // each row's, whatever row came before
				if err := os.RemoveAll(f.path(p)); err != nil {
					t.Fatal(err)
				}
			}
			f.put(".git/info/exclude", text)
			if c.put != "" {
				f.put(c.put, "mine\n")
			} else if err := os.Symlink(outside, f.path("d")); err != nil {
				t.Fatal(err)
			}
			before := f.tree()
			if _, way, err := r.look(c.branch, at["HEAD"], at[c.branch]); err != nil || way != c.way {
				t.Errorf("%s, %s: %q %v", name, ignore, way, err)
			}
			if after := f.tree(); after != before {
				t.Errorf("%s, %s: the tree is\n%swas\n%s", name, ignore, after, before)
			}
		}
	}
	// The nearest miss: with nothing of the caller's there, no branch has anything in its way.
	for _, p := range []string{"ig1", "d", "old/mine"} {
		if err := os.RemoveAll(f.path(p)); err != nil {
			t.Fatal(err)
		}
	}
	for _, b := range []string{"file", "dir", "name", "gone"} {
		if _, way, err := r.look(b, at["HEAD"], at[b]); err != nil || way != "" {
			t.Errorf("%s, nothing there: %q %v", b, way, err)
		}
	}
	if b, err := os.ReadFile(outside + "/f"); err != nil || string(b) != "outside\n" {
		t.Errorf("outside the tree: %v %q", err, b)
	}
}

// The nearest misses: what HEAD holds under the name in another spelling, or where the story has a directory, is
// no file of the caller's.
func TestStoryIntegrateNotInTheWay(t *testing.T) {
	storySideBySide(t)
	for _, c := range [][2]string{{"readme.txt", "README.txt"}, {"readme.txt", "readme.txt/in"}, {"old/a", "old"}, {"old/a", "Old/a"}} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.put(c[0], "a\n")
		f.commit("a")
		f.git("checkout", "-q", "-b", "s1")
		f.git("rm", "-q", c[0])
		f.put(c[1], "a\n")
		f.commit("s1")
		f.git("checkout", "-q", "sprint")
		if out, stderr := f.merge(0, "s1"); !strings.HasPrefix(out, "MERGED s1\n") || f.get(c[1]) != "a\n" {
			t.Errorf("%v: %q %q", c, out, stderr)
		}
	}
}

// Must-not 21: nothing is taken away through a link. HEAD's link leads outside the tree, the story has a directory
// in its place, and the signal comes before git writes anything.
func TestStoryIntegrateSignalLink(t *testing.T) {
	storySideBySide(t)
	for _, late := range []bool{false, true} { // whether the file outside was there before the merge
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		out := t.TempDir()
		put := func() {
			if err := os.WriteFile(out+"/f", []byte("outside\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		f.git("checkout", "-q", "main")
		if err := os.Symlink(out, f.path("lk")); err != nil {
			t.Fatal(err)
		}
		f.commit("link")
		f.git("checkout", "-q", "-B", "sprint")
		f.git("checkout", "-q", "-b", "s1")
		f.git("rm", "-q", "lk")
		f.put("lk/f", "story\n")
		f.commit("dir")
		f.git("checkout", "-q", "sprint")
		if !late {
			put()
		}
		f.signalled(func(func(base.Cmd) base.Out, base.Cmd) {
			if late {
				put()
			}
		})
		if b, err := os.ReadFile(out + "/f"); err != nil || string(b) != "outside\n" {
			t.Errorf("late %v: outside the tree: %v %q", late, err, b)
		}
	}
}

// Must-not 16 and 21: a merge whose files cannot be told before it is not started.
func TestStoryIntegrateCannotLook(t *testing.T) {
	storySideBySide(t)
	for _, set := range []string{"[branch \"sprint\"]\n\tmergeOptions = -X subtree=sub\n", "[pull]\n\ttwohead = resolve\n"} {
		f := storyIntegrateToChange(t, storyIntegrateOneStory, basetest.BetweenRuns)
		f.put(".git/config", f.get(".git/config")+set)
		f.untouched("sets a merge strategy", "--onto", "sprint", "s1")
		f.run(0, "--story-file", "story.md") // nothing to merge
		// Must-not 18: it is no run, so an earlier run's summary stands, and the next run is told the same.
		f.put("sum", "an earlier answer\n")
		f.git("add", "sum")
		f.git("commit", "-q", "-m", "sum")
		said := ""
		for range 2 {
			f.errs = len(f.c.Stderr())
			exit := base.RunProgram(f.w, "ai-dlc", []string{"story", "integrate", "--onto", "sprint", "--suite", "echo ok 1", "--suite-summary", "sum", "s1"})
			now := f.c.Stderr()[f.errs:]
			if exit != 2 || f.get("sum") != "an earlier answer\n" || !strings.Contains(now, "sets a merge strategy") || said != "" && now != said {
				t.Errorf("%q: exit %d, summary %q, said %q", set, exit, f.get("sum"), now)
			}
			said = now
		}
	}
	tree := []byte(strings.Repeat("4b825dc642", 4) + "\n")
	for _, answer := range []base.Out{{Exit: 128, Stdout: tree}, {Exit: 0}, {Exit: 1}, {Err: errors.New("no git")}} {
		words := "cannot tell what the merge of s1 would write"
		if answer.Err != nil {
			words = "git did not run"
		}
		f := storyIntegrateCopy(t, storyIntegrateOneStory)
		run := f.w.Run
		f.w.Run = func(k base.Cmd) base.Out {
			if len(k.Argv) > 1 && k.Argv[1] == "merge-tree" {
				return answer
			}
			return run(k)
		}
		f.unmerged(words, "s1")
	}
}

// storyIntegrateBlindFS cannot look at one path once it is set.
type storyIntegrateBlindFS struct {
	base.FS
	path string
	on   *bool
}

func (s storyIntegrateBlindFS) blind(p string) error {
	if *s.on && strings.HasSuffix(p, s.path) {
		return errors.New("cannot look at " + s.path)
	}
	return nil
}

func (s storyIntegrateBlindFS) Stat(p string) (base.Info, error) {
	if err := s.blind(p); err != nil {
		return base.Info{}, err
	}
	return s.FS.Stat(p)
}

func (s storyIntegrateBlindFS) Lstat(p string) (base.Info, error) {
	if err := s.blind(p); err != nil {
		return base.Info{}, err
	}
	return s.FS.Lstat(p)
}

func (s storyIntegrateBlindFS) SameFile(a, b string) (bool, error) {
	if err := s.blind(a); err != nil {
		return false, err
	}
	return s.FS.SameFile(a, b)
}

// A look that fails is no answer that nothing is there: the run is refused. A path that goes through a plain file
// has nothing there.
func TestStoryIntegrateBlind(t *testing.T) {
	storySideBySide(t)
	merge := []string{"--onto", "sprint", "s1"}
	for _, c := range []struct {
		name, path string
		late       bool // blind from the merge on
		exit       int  // git merge's own, when it is not run
		args       []string
	}{
		{"a story file", "/story.md", false, 0, []string{"--story-file", "story.md"}},
		{"the registry", "/ci-local", false, 0, []string{"--base", "main", "--registry", "ci-local"}},
		{"the summary", "/sum", false, 0, append([]string{"--suite", "true", "--suite-summary", "sum"}, merge...)},
		{"a file in the way", "/ci-local", false, 0, nil}, // these three begin at the merges
		{"a new file", "/one.txt", true, 1, nil},
		{"a file of a merge that stopped", "/shared.txt", true, 2, nil},
	} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.git("checkout", "-q", "-b", "s1")
		f.git("rm", "-q", "ci-local")
		f.put("one.txt", "1\n")
		f.put("shared.txt", "story\n")
		f.commit("s1")
		f.git("checkout", "-q", "sprint")
		if c.name == "a file in the way" {
			f.put("one.txt", "mine\n")
		}
		head, on := f.git("rev-parse", "HEAD"), !c.late
		w := f.w
		w.FS = storyIntegrateBlindFS{w.FS, c.path, &on}
		w.Run = func(k base.Cmd) base.Out {
			if c.exit == 0 || len(k.Argv) < 2 || k.Argv[1] != "merge" {
				return f.w.Run(k)
			}
			on = true
			f.put("one.txt", "1\n")
			f.put("shared.txt", "story\n")
			return base.Out{Exit: c.exit}
		}
		var exit int
		if c.args == nil {
			exit = storyIntegrateMerges(w, []string{"s1"})
		} else {
			exit = StoryIntegrate(w, c.args).Exit
		}
		if exit != 2 || !strings.Contains(f.c.Stderr(), "cannot look at "+c.path) || f.c.Stdout() != "" || f.git("rev-parse", "HEAD") != head {
			t.Errorf("%s: exit %d, %q %q", c.name, exit, f.c.Stdout(), f.c.Stderr())
		}
	}
	f := storyIntegrateWorld(t)
	if out, _ := f.run(1, "--story-file", "story.md/x"); !strings.HasPrefix(out, "NO-RECORD story.md/x\n") {
		t.Error(out)
	}
	f.run(2, "--story-file", "story.md", "--suite", "true", "--suite-summary", "story.md/sum")

	// At the end of a run that did not come to its suite, the earlier summary that cannot be looked at is named.
	f = storyIntegrateCopy(t, storyIntegrateOneStory)
	f.put("sum", "an earlier answer\n")
	on := false
	w := f.w
	w.FS = storyIntegrateBlindFS{w.FS, "/sum", &on}
	w.Run = func(k base.Cmd) base.Out {
		if len(k.Argv) > 1 && k.Argv[1] == "merge-tree" {
			on = true
			return base.Out{Exit: 128}
		}
		return f.w.Run(k)
	}
	var ends []func(base.World)
	w.AtExit = func(end func(base.World)) { ends = append(ends, end) }
	exit := StoryIntegrate(w, append([]string{"--suite", "true", "--suite-summary", "sum"}, merge...)).Exit
	for _, end := range slices.Backward(ends) {
		end(w)
	}
	if exit != 2 || !strings.Contains(f.c.Stderr(), "--suite-summary sum holds an earlier run's answer: cannot look at /sum") {
		t.Errorf("exit %d, said %q", exit, f.c.Stderr())
	}
}

// A git that fails has not said no.
func TestStoryIntegrateGitFails(t *testing.T) {
	storySideBySide(t)
	for _, word := range []string{"s1^{commit}", "--symbolic-full-name", "--short", "MERGE_HEAD"} {
		f := storyIntegrateCopy(t, storyIntegrateOneStory)
		run := f.w.Run
		f.w.Run = func(k base.Cmd) base.Out {
			if slices.Contains(k.Argv, word) {
				return base.Out{Exit: 128, Stderr: []byte("fatal: broken\n")}
			}
			return run(k)
		}
		if word == "s1^{commit}" { // the merges ask it, the steps before them the others
			f.unmerged("exit 128: fatal: broken", "s1")
			continue
		}
		f.untouched("exit 128: fatal: broken", "--onto", "sprint", "s1")
	}
}

// Must-not 16 and 21: a list of changes, a name or a setting that cannot be read, and a branch git refuses to merge.
func TestStoryIntegrateCannotLookOn(t *testing.T) {
	storySideBySide(t)
	for _, c := range []struct {
		command, words string
		answer         base.Out
	}{
		{"diff-tree", "list of what the merge of s1 would write cannot be read", base.Out{Stdout: []byte("one.txt\x00")}},
		{"config", "cannot read the repository's settings (exit 3)", base.Out{Exit: 3}},
	} {
		f := storyIntegrateCopy(t, storyIntegrateOneStory)
		run := f.w.Run
		f.w.Run = func(k base.Cmd) base.Out {
			if len(k.Argv) > 1 && k.Argv[1] == c.command {
				return c.answer
			}
			return run(k)
		}
		f.untouched(c.words, "--onto", "sprint", "s1")
	}
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.git("checkout", "-q", "--orphan", "s1")
	f.git("rm", "-r", "-q", "-f", ".")
	f.put("one.txt", "1\n")
	f.commit("s1")
	f.git("checkout", "-q", "sprint")
	f.unmerged("refusing to merge unrelated histories", "s1")

	if os.Getuid() == 0 {
		t.Skip("every directory can be read")
	}
	f = storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.branch("s1", "main", "shut/one.txt", "1\n")
	if err := os.Mkdir(f.path("shut"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(f.path("shut"), 0o755)
	f.unmerged("shut/one.txt: permission denied", "s1")
}

// Must-not 16 and 21: HEAD has a file or a link where the story edits a file in a directory. The conflict is put
// back and the next branch is merged.
func TestStoryIntegrateDirectoryTurned(t *testing.T) {
	storySideBySide(t)
	for _, link := range []bool{false, true} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.git("checkout", "-q", "main")
		f.put("old/a", strings.Repeat("line\n", 30))
		f.commit("old")
		f.git("checkout", "-q", "-B", "sprint")
		f.branch("s1", "main", "old/a", strings.Repeat("line\n", 30)+"more\n")
		f.branch("s2", "main", "two.txt", "2\n")
		f.git("rm", "-q", "-r", "old")
		if !link {
			f.put("old", "file\n")
		} else if err := os.Symlink("log.txt", f.path("old")); err != nil {
			t.Fatal(err)
		}
		f.commit("turned")
		before := f.tree()
		if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 ") {
			t.Errorf("link %v: %q %q", link, out, stderr)
		}
		if after := f.tree(); after != before || f.merging() || f.git("status", "--porcelain") != "" {
			t.Errorf("link %v: status %q, the tree is\n%swas\n%s", link, f.git("status", "--porcelain"), after, before)
		}
		if out, _ := f.merge(1, "s1", "s2"); !strings.HasPrefix(out, "CONFLICT s1 ") || !strings.Contains(out, "\nMERGED s2\n") {
			t.Errorf("link %v: %q", link, out)
		}
	}
}

// Must-not 21: git merge writes a file that the merged tree told before it does not have as changed: a setting only
// git merge obeys, which has it stop in a conflict, and a merge driver that answers otherwise the second time. Once
// git has written its index the file is put back, by an undo that is itself cut short after the reset too. Before
// that nothing says that the file is the merge's: it stays as it is, is said, and the next run is refused for it.
func TestStoryIntegrateSignalUntold(t *testing.T) {
	storySideBySide(t)
	const noIndex, index, inUndo = "files only", "files and index", "in the undo"
	lines := func(s string) string { return strings.Join(strings.Split(s, ""), "\n") + "\n" }
	for _, c := range []struct {
		name, config, attributes, base, sprint, story string
		answer                                        string // the next run's
		exit                                          int
	}{
		{"a setting", "[diff]\n\talgorithm = myers\n", "", lines("ddadadd"), lines("dddacdadb"), lines("ddadadb"), "CONFLICT s1 f\n", 1},
		{"a driver", "[merge \"dr\"]\n\tdriver = \"if env | grep -q ^GITHEAD_; then echo by-merge >%A; fi\"\n", "f merge=dr\n", "base\n", "sprint\n", "story\n", "MERGED s1\n", 0},
	} {
		for _, stop := range []string{noIndex, index, inUndo} {
			f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
			f.git("checkout", "-q", "main")
			f.put("f", c.base)
			f.commit("f")
			f.git("checkout", "-q", "-B", "sprint")
			f.branch("s1", "main", "f", c.story)
			f.put("f", c.sprint)
			f.commit("mine")
			f.put(".git/config", f.get(".git/config")+c.config)
			f.put(".git/info/attributes", c.attributes)
			if told := f.git("diff-tree", "-r", "--name-only", "HEAD", f.git("merge-tree", "--write-tree", "--no-messages", "HEAD", "s1")); told != "" {
				t.Fatalf("%s: the merged tree tells of %q", c.name, told)
			}
			before, wrote := f.tree(), ""
			if stop == inUndo {
				run := f.w.Run
				f.w.Run = func(k base.Cmd) base.Out {
					if len(k.Argv) > 1 && k.Argv[1] == "merge" {
						f.written(run, k, true)
						return base.Out{Exit: 1}
					}
					return run(k)
				}
				f.signalledAt("checkout", func(func(base.Cmd) base.Out, base.Cmd) {
					if f.git("diff", "--cached", "--name-only") != "" {
						t.Error("the index is not put back yet")
					}
					wrote = f.get("f")
				})
			} else {
				f.signalled(func(git func(base.Cmd) base.Out, merge base.Cmd) {
					f.written(git, merge, stop == index)
					wrote = f.get("f")
				})
			}
			if wrote == c.sprint {
				t.Fatalf("%s: git merge wrote nothing", c.name)
			}
			said := f.c.Stderr()
			if stop == noIndex {
				if f.get("f") != wrote || f.merging() || f.git("status", "--porcelain") != "M f" || !strings.HasSuffix(said, " was undone, the sprint tree has uncommitted changes: [\"f\"]\n") {
					t.Errorf("%s, %s: status %q, said %q, holds %q", c.name, stop, f.git("status", "--porcelain"), said, f.get("f"))
				}
				f.untouched("uncommitted changes: [\"f\"]", "--onto", "sprint", "s1")
				continue
			}
			if after := f.tree(); after != before || f.merging() || f.git("status", "--porcelain") != "" || said != "" {
				t.Errorf("%s, %s: status %q, said %q, the tree is\n%swas\n%s", c.name, stop, f.git("status", "--porcelain"), said, after, before)
			}
			out, _ := f.merge(c.exit, "s1")
			if !strings.HasPrefix(out, c.answer) || f.merging() || f.git("status", "--porcelain") != "" || (f.get("f") == wrote) != (c.exit == 0) {
				t.Errorf("%s, %s: %q", c.name, stop, out)
			}
		}
	}
}

// Must-not 20: such a file that git's index flags as left out of the tree, absent or standing: the conflict git writes in
// it is taken out, and git tells of changes to it again. So it is when a signal stops the undo after git took the file away.
func TestStoryIntegrateLeftOutUntold(t *testing.T) {
	storySideBySide(t)
	lines := func(s string) string { return strings.Join(strings.Split(s, ""), "\n") + "\n" }
	for _, c := range []struct{ stands, cut bool }{{false, false}, {true, false}, {true, true}} {
		stands := c.stands
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.git("checkout", "-q", "main")
		f.put("f", lines("ddadadd"))
		f.commit("f")
		f.git("checkout", "-q", "-B", "sprint")
		f.branch("s1", "main", "f", lines("ddadadb"))
		f.put("f", lines("dddacdadb"))
		f.commit("mine")
		f.config("[diff]\n\talgorithm = myers\n")
		f.git("update-index", "--skip-worktree", "f")
		if !stands {
			if err := os.Remove(f.path("f")); err != nil {
				t.Fatal(err)
			}
		}
		if c.cut {
			f.signalledAt("checkout", func(func(base.Cmd) base.Out, base.Cmd) {
				if err := os.Remove(f.path("f")); err != nil {
					t.Error(err)
				}
			})
		} else if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 f\n") || stderr != "" {
			t.Errorf("%+v: %q %q", c, out, stderr)
		}
		if _, err := os.Stat(f.path("f")); err != nil {
			t.Errorf("%+v: %s, the file is gone", c, f.git("ls-files", "-t", "f"))
		} else if f.get("f") != lines("dddacdadb") || f.git("ls-files", "-t", "f") != "H f" || f.git("status", "--porcelain") != "" {
			t.Errorf("%+v: %s, holds %q", c, f.git("ls-files", "-t", "f"), f.get("f"))
		}
	}
}

// Must-not 20: the story breaks a program git needs to write a file. The program is put back, and then the file.
func TestStoryIntegrateBrokenProgram(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.config("[filter \"up\"]\n\tclean = cat\n\tsmudge = sh z.sh\n\trequired = true\n")
	f.put(".gitattributes", "x.txt filter=up\n")
	f.put("z.sh", "cat\n")
	f.put("x.txt", "abc\n")
	f.commit("files")
	f.git("checkout", "-q", "-b", "s1")
	f.put("x.txt", "abd\n")
	f.put("z.sh", "exit 1\n")
	f.put("shared.txt", "story\n")
	f.commit("s1")
	f.put("z.sh", "cat\n")
	f.git("checkout", "-q", "-f", "sprint")
	f.put("shared.txt", "sprint\n")
	f.commit("mine")
	before := f.tree()
	if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 shared.txt\n") || stderr != "" {
		t.Errorf("%q %q", out, stderr)
	}
	if f.tree() != before || f.git("status", "--porcelain") != "" {
		t.Errorf("x.txt holds %q, status %q", f.get("x.txt"), f.git("status", "--porcelain"))
	}
}

// Must-not 21: the story only spells a name another way, on a file system that takes both for one. What a signal
// leaves on disk is no file of the caller's, and the next run merges.
func TestStoryIntegrateSignalSpelling(t *testing.T) {
	storySideBySide(t)
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/a", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir + "/A"); err != nil {
		t.Skip("this file system keeps the two spellings apart")
	}
	for _, c := range [][2]string{{"a.txt", "A.txt"}, {"old", "Old"}} {
		for _, index := range []bool{false, true} {
			f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
			f.git("checkout", "-q", "main")
			f.put("a.txt", "a\n")
			f.put("old/a", "a\n")
			f.commit("more")
			f.git("checkout", "-q", "-B", "sprint")
			f.git("checkout", "-q", "-b", "s1")
			f.git("mv", c[0], "between")
			f.git("mv", "between", c[1])
			f.commit("s1")
			f.git("checkout", "-q", "sprint")
			f.signalled(func(git func(base.Cmd) base.Out, merge base.Cmd) { f.written(git, merge, index) })
			if f.merging() || f.git("status", "--porcelain") != "" || f.c.Stderr() != "" || f.get("a.txt") != "a\n" || f.get("old/a") != "a\n" {
				t.Errorf("%v, index %v: status %q, said %q", c, index, f.git("status", "--porcelain"), f.c.Stderr())
			}
			if out, stderr := f.merge(0, "s1"); !strings.HasPrefix(out, "MERGED s1\n") {
				t.Errorf("%v, index %v: %q %q", c, index, out, stderr)
			}
		}
	}
}

// Must-not 16: a name of the caller's for the very file the story renames is a file of the caller's.
func TestStoryIntegrateSecondName(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.git("checkout", "-q", "-b", "s1")
	f.git("mv", "shared.txt", "b.txt")
	f.commit("s1")
	f.git("checkout", "-q", "sprint")
	if err := os.Link(f.path("shared.txt"), f.path("b.txt")); err != nil {
		t.Fatal(err)
	}
	before := f.tree()
	if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1\n") || !strings.Contains(stderr, ": b.txt is in the merge's way") || f.tree() != before {
		t.Errorf("%q %q", out, stderr)
	}
}

// module commits another repository's commit under a name, and makes its directory.
func (f *storyIntegrateWorldT) module(name string) {
	f.t.Helper()
	f.git("update-index", "--add", "--cacheinfo", "160000,"+f.git("rev-parse", "main")+","+name)
	f.git("commit", "-q", "-m", "module")
	if err := os.MkdirAll(f.path(name), 0o755); err != nil {
		f.t.Fatal(err)
	}
}

// Must-not 16 and 21: the story has a file or a link where HEAD has another repository. What the caller has in its
// directory is in the merge's way; an empty directory is not, and a signal's undo makes it again.
func TestStoryIntegrateModuleReplaced(t *testing.T) {
	storySideBySide(t)
	for _, link := range []bool{false, true} {
		world := func() *storyIntegrateWorldT {
			f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
			f.module("sub")
			f.git("checkout", "-q", "-b", "s1")
			f.git("rm", "-q", "--cached", "sub")
			if err := os.Remove(f.path("sub")); err != nil {
				t.Fatal(err)
			}
			if !link {
				f.put("sub", "story\n")
			} else if err := os.Symlink("log.txt", f.path("sub")); err != nil {
				t.Fatal(err)
			}
			f.commit("s1")
			f.git("checkout", "-q", "sprint")
			return f
		}
		f := world()
		f.put("sub/in/mine", "mine\n")
		before := f.tree()
		if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1\n") || !strings.Contains(stderr, ": sub/in/mine is in the merge's way") || f.tree() != before {
			t.Errorf("link %v: %q %q", link, out, stderr)
		}
		f = world()
		before = f.tree()
		f.signalled(func(func(base.Cmd) base.Out, base.Cmd) { // git is between the directory and the file
			if err := os.Remove(f.path("sub")); err != nil {
				t.Error(err)
			}
		})
		if after := f.tree(); after != before || f.c.Stderr() != "" {
			t.Errorf("link %v: said %q, the tree is\n%swas\n%s", link, f.c.Stderr(), after, before)
		}
		if out, stderr := f.merge(0, "s1"); !strings.HasPrefix(out, "MERGED s1\n") {
			t.Errorf("link %v: %q %q", link, out, stderr)
		}
	}
}

// Must-not 21: the story takes another repository away, and the signal comes when git has removed its directory.
func TestStoryIntegrateSignalModuleGone(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.module("sub")
	f.git("checkout", "-q", "-b", "s1")
	f.git("rm", "-q", "--cached", "sub")
	f.git("commit", "-q", "-m", "s1")
	f.git("checkout", "-q", "sprint")
	before := f.tree()
	f.signalled(func(func(base.Cmd) base.Out, base.Cmd) {
		if err := os.Remove(f.path("sub")); err != nil {
			t.Error(err)
		}
	})
	if after := f.tree(); after != before || f.git("status", "--porcelain") != "" || f.c.Stderr() != "" {
		t.Errorf("status %q, said %q, the tree is\n%swas\n%s", f.git("status", "--porcelain"), f.c.Stderr(), after, before)
	}
}

// The nearest miss: git merges another repository's commit into a directory that holds something, and leaves that.
func TestStoryIntegrateModuleAdded(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.git("checkout", "-q", "-b", "s1")
	f.module("sub")
	f.git("checkout", "-q", "sprint")
	f.put("sub/mine", "mine\n")
	if out, stderr := f.merge(0, "s1"); !strings.HasPrefix(out, "MERGED s1\n") || f.get("sub/mine") != "mine\n" {
		t.Errorf("%q %q", out, stderr)
	}
}

// Must-not 21: the story only changes a file's mode, in a repository that is set not to look at modes. The mode is
// put back; one the caller gave another file stays.
func TestStoryIntegrateSignalMode(t *testing.T) {
	storySideBySide(t)
	for _, index := range []bool{false, true} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.git("checkout", "-q", "-b", "s1")
		f.git("update-index", "--chmod=+x", "shared.txt")
		f.git("commit", "-q", "-m", "s1")
		f.git("checkout", "-q", "-f", "sprint")
		f.put(".git/config", f.get(".git/config")+"[core]\n\tfileMode = false\n")
		if err := os.Chmod(f.path("log.txt"), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := func(p string) os.FileMode {
			st, err := os.Stat(f.path(p))
			if err != nil {
				t.Fatal(err)
			}
			return st.Mode().Perm() & 0o111
		}
		f.signalled(func(git func(base.Cmd) base.Out, merge base.Cmd) {
			f.written(git, merge, index)
			if mode("shared.txt") == 0 {
				t.Error("git merge did not change the mode")
			}
		})
		if mode("shared.txt") != 0 || mode("log.txt") == 0 || f.git("status", "--porcelain") != "" || f.c.Stderr() != "" {
			t.Errorf("index %v: modes %v %v, status %q, said %q", index, mode("shared.txt"), mode("log.txt"), f.git("status", "--porcelain"), f.c.Stderr())
		}
	}
}

// Must-not 18: a run that ends during the merges, by a signal or by an answer that git could not give, leaves no
// earlier run's pass to be read, whether HEAD holds the summary or not. A run that comes to its end merges a story
// that changes or adds that file.
func TestStoryIntegrateSummaryBeforeSuite(t *testing.T) {
	storySideBySide(t)
	const pass = "suite_exit: 0\npass_lines: 1\nfail_lines: 0\n"
	suite := []string{"--suite", "echo ok 1; echo ok 2", "--suite-summary", "sum"}
	for _, c := range []struct {
		name            string
		tracked, edited bool // HEAD holds the file; the story changes it, or adds it when HEAD does not
		old, status     string
	}{
		{"not tracked", false, false, pass, "?? sum"},
		{"tracked", true, false, pass, "M sum"},
		{"tracked, the story's too", true, true, pass, "M sum"},
		{"none", false, false, "", ""},
		{"none, the story's", false, true, "", ""},
	} {
		world := func() *storyIntegrateWorldT {
			f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
			if c.tracked {
				f.put("sum", c.old)
				f.commit("sum")
			}
			f.git("checkout", "-q", "-b", "s1")
			if c.edited {
				f.put("sum", "suite_exit: 0\npass_lines: 9\nfail_lines: 0\n")
			}
			f.put("one.txt", "1\n")
			f.commit("s1")
			f.git("checkout", "-q", "sprint")
			if !c.tracked && c.old != "" {
				f.put("sum", c.old)
			}
			return f
		}
		want := storyIntegrateSuiteOpen
		if c.old == "" {
			want = "<absent>"
		}
		check := func(how string, f *storyIntegrateWorldT, status string) {
			t.Helper()
			if f.get("sum") != want || f.merging() || f.git("status", "--porcelain") != status || f.get("one.txt") != "<absent>" {
				t.Errorf("%s, %s: summary %q, status %q, said %q", c.name, how, f.get("sum"), f.git("status", "--porcelain"), f.c.Stderr())
			}
		}
		f := world()
		f.signalledWhole(func(git func(base.Cmd) base.Out, merge base.Cmd) { f.written(git, merge, true) }, suite...)
		if f.c.Stderr() != "" {
			t.Errorf("%s: said %q", c.name, f.c.Stderr())
		}
		check("a signal", f, c.status)

		f = world()
		run := f.w.Run
		broken := f.w
		broken.Run = func(k base.Cmd) base.Out {
			if len(k.Argv) > 1 && k.Argv[1] == "merge-tree" {
				return base.Out{Exit: 128}
			}
			return run(k)
		}
		args := append([]string{"story", "integrate"}, append(suite, "--onto", "sprint", "s1")...)
		if exit := base.RunProgram(broken, "ai-dlc", args); exit != 2 {
			t.Errorf("%s: exit %d", c.name, exit)
		}
		check("no answer", f, c.status)

		f = world()
		if out, stderr := f.run(0, append(suite, "--onto", "sprint", "s1")...); !strings.HasPrefix(out, "MERGED s1\n") || !strings.Contains(f.get("sum"), "pass_lines: 2\n") {
			t.Errorf("%s: %q %q %q", c.name, out, stderr, f.get("sum"))
		}
	}
	// A refusal before the merges is no run: the earlier answer stands.
	f := storyIntegrateCopy(t, storyIntegrateOneStory)
	f.put("sum", pass)
	if exit := base.RunProgram(f.w, "ai-dlc", append([]string{"story", "integrate"}, append(suite, "--onto", "main", "s1")...)); exit != 2 || f.get("sum") != pass {
		t.Errorf("exit %d, summary %q", exit, f.get("sum"))
	}
}

func TestStoryIntegrateRegistered(t *testing.T) {
	storySideBySide(t)
	for _, v := range base.Verbs() {
		if v.Name == StoryIntegrateVerb && v.Usage != "" {
			return
		}
	}
	t.Error("the verb is not registered")
}

// A merge that git dies in is no conflict: it is undone, and the run ends there. The nearest miss: a hook that says no
// is a finding, and the next branch is merged.
func TestStoryIntegrateMergeDies(t *testing.T) {
	storySideBySide(t)
	world := func() *storyIntegrateWorldT { return storyIntegrateCopy(t, storyIntegrateTwoStories) }
	f := world()
	f.put(".git/config", f.get(".git/config")+"[commit]\n\tgpgSign = true\n[gpg]\n\tprogram = /usr/bin/false\n")
	f.unmerged("git merge s1 ended with exit 128 and was undone: ", "s1", "s2")
	if f.merging() || f.get("one.txt") != "<absent>" {
		t.Error("the merge was not undone")
	}
	f = world()
	f.put(".git/hooks/pre-merge-commit", "#!/bin/sh\ntest -f two.txt\n")
	if err := os.Chmod(f.path(".git/hooks/pre-merge-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, stderr := f.run(1, "--onto", "sprint", "s1", "s2"); !strings.HasPrefix(out, "CONFLICT s1\nMERGED s2\n") || f.merging() || f.get("one.txt") != "<absent>" {
		t.Errorf("%q %q", out, stderr)
	}
}

// config adds to the repository's settings.
func (f *storyIntegrateWorldT) config(text string) {
	f.t.Helper()
	f.put(".git/config", f.get(".git/config")+text)
}

// aged makes a file older than git's index whenever git starts: git then trusts what it noted of the file.
func (f *storyIntegrateWorldT) aged(p string) {
	run := f.w.Run
	f.w.Run = func(k base.Cmd) base.Out {
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(f.path(p), old, old); err != nil && !errors.Is(err, os.ErrNotExist) {
			f.t.Error(err)
		}
		return run(k)
	}
}

// Must-not 20: the story changes something else git reads or runs as it compares and writes files. The merge's text is
// taken out all the same, and what is put back is what HEAD's own files make of it.
func TestStoryIntegrateHidden(t *testing.T) {
	storySideBySide(t)
	filter := "[filter \"up\"]\n\tclean = sh clean.sh\n\tsmudge = sh z.sh\n"
	folds := "[filter \"up\"]\n\tclean = tr A-Z a-z\n\tsmudge = sh z.sh\n"
	rows := []struct{ config, file, was, is, text, story string }{
		{filter, "clean.sh", "cat\n", "tr A-Z a-z\n", "abc\n", "ABC\n"},
		{filter, "z.sh", "cat\n", "tr a-z A-Z\n", "abc\n", "abd\n"}, // git writes x.txt before z.sh
		{folds, "z.sh", "cat\n", "tr a-z A-Z\n", "abc\n", "abd\n"},
		{"", ".GitAttributes", "# none\n", "x.txt text\n", "a\nb\n", "a\r\nb\r\n"},
		{"[core]\n\tattributesFile = conf/attrs\n", "conf/attrs", "# none\n", "x.txt text\n", "a\nb\n", "a\r\nb\r\n"},
	}
	for i := range 2 * len(rows) { // each with the file as git leaves it, and older
		c := rows[i/2]
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.put("clean.sh", "cat\n")
		f.put("z.sh", "cat\n")
		if c.config == filter || c.config == folds {
			f.put(".gitattributes", "x.txt filter=up\n")
		}
		f.config(c.config)
		f.put(c.file, c.was)
		f.put("x.txt", c.text)
		f.commit("files")
		f.git("checkout", "-q", "-b", "s1")
		f.put("x.txt", c.story)
		f.commit("x")
		f.put(c.file, c.is)
		f.put("shared.txt", "story\n")
		f.git("add", c.file, "shared.txt")
		f.git("commit", "-q", "-m", "s1")
		f.git("checkout", "-q", "-f", "sprint")
		f.put("shared.txt", "sprint\n")
		f.put("x.txt", c.text)
		f.commit("mine")
		before := f.tree()
		if i%2 == 1 {
			f.aged("x.txt")
		}
		if out, stderr := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1 shared.txt\n") || stderr != "" {
			t.Errorf("%s %q: %q %q", c.file, c.is, out, stderr)
		}
		if f.tree() != before || f.get("x.txt") != c.text || f.git("status", "--porcelain") != "" {
			t.Errorf("%s %q: x.txt holds %q, status %q", c.file, c.is, f.get("x.txt"), f.git("status", "--porcelain"))
		}
	}
}

// Must-not 20: a hook changes a file that is not the merge's; by the story's attributes it reads as HEAD's. It is named.
func TestStoryIntegrateHookHides(t *testing.T) {
	storySideBySide(t)
	for _, attributes := range []string{"x.txt filter=up\n", "# other\n"} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.config("[filter \"up\"]\n\tclean = tr A-Z a-z\n\tsmudge = cat\n")
		f.put(".gitattributes", "# none\n")
		f.put("x.txt", "abc\n")
		f.commit("files")
		f.branch("s1", "sprint", ".gitattributes", attributes)
		f.put(".git/hooks/pre-merge-commit", "#!/bin/sh\nprintf 'ABC\\n' > x.txt\ntouch -t 202001010000 x.txt\nexit 1\n")
		if err := os.Chmod(f.path(".git/hooks/pre-merge-commit"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, stderr := f.merge(2, "s1"); !strings.HasSuffix(stderr, "the sprint tree has uncommitted changes: [\"x.txt\"]\n") {
			t.Errorf("%q: %q", attributes, stderr)
		}
		if f.get("x.txt") != "ABC\n" || f.get(".gitattributes") != "# none\n" || f.merging() {
			t.Errorf("%q: x.txt holds %q", attributes, f.get("x.txt"))
		}
	}
}

// Must-not 20: git ends a merge before its index, and a file that is not what the merge writes stands where HEAD has a
// directory. It stays and the run ends; the nearest miss, the merge's own file, is taken out.
func TestStoryIntegrateStoppedDirectory(t *testing.T) {
	storySideBySide(t)
	for _, holds := range []string{"story\n", "someone's only copy\n"} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.put("d/x", "x\n")
		f.commit("d")
		f.git("checkout", "-q", "-b", "s1")
		f.git("rm", "-q", "-r", "d")
		f.put("d", "story\n")
		f.commit("s1")
		f.git("checkout", "-q", "sprint")
		run := f.w.Run
		f.w.Run = func(k base.Cmd) base.Out {
			if len(k.Argv) < 2 || k.Argv[1] != "merge" {
				return run(k)
			}
			if err := os.RemoveAll(f.path("d")); err != nil {
				t.Error(err)
			}
			f.put("d", holds)
			return base.Out{Exit: 2}
		}
		if holds == "story\n" {
			if out, _ := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1\n") || f.get("d/x") != "x\n" {
				t.Errorf("%q, d/x holds %q", out, f.get("d/x"))
			}
			continue
		}
		if _, stderr := f.merge(2, "s1"); !strings.HasSuffix(stderr, "the sprint tree has uncommitted changes: [\"d/x\"]\n") || f.get("d") != holds {
			t.Errorf("%q, d holds %q", stderr, f.get("d"))
		}
	}
}

// Must-not 20: the merge makes a directory of a file, and a hook puts a file of its own in it. That file stays and the
// run ends; the nearest miss, a directory that holds the merge's files only, is taken out.
func TestStoryIntegrateHookDirectory(t *testing.T) {
	storySideBySide(t)
	for _, adds := range []string{"", "echo mine > shared.txt/theirs\n"} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.git("checkout", "-q", "-b", "s1")
		f.git("rm", "-q", "shared.txt")
		f.put("shared.txt/new", "story\n")
		f.commit("s1")
		f.git("checkout", "-q", "sprint")
		f.put(".git/hooks/pre-merge-commit", "#!/bin/sh\n"+adds+"exit 1\n")
		if err := os.Chmod(f.path(".git/hooks/pre-merge-commit"), 0o755); err != nil {
			t.Fatal(err)
		}
		if adds == "" {
			if out, _ := f.merge(1, "s1"); !strings.HasPrefix(out, "CONFLICT s1\n") || f.get("shared.txt") != "base\n" || f.git("status", "--porcelain") != "" {
				t.Errorf("%q, status %q", out, f.git("status", "--porcelain"))
			}
			continue
		}
		if _, stderr := f.merge(2, "s1"); !strings.HasSuffix(stderr, "the sprint tree has uncommitted changes: [\"shared.txt\"]\n") || f.get("shared.txt/theirs") != "mine\n" || f.get("shared.txt/new") != "<absent>" {
			t.Errorf("%q, theirs holds %q", stderr, f.get("shared.txt/theirs"))
		}
	}
}

// Must-not 20: git cannot write one file and ends the merge before its index. The links it made and the files whose
// names a list of lines cannot hold are taken out with the rest; a link that is not the merge's stays and is told of.
func TestStoryIntegrateStoppedLinks(t *testing.T) {
	storySideBySide(t)
	for _, target := range []string{"story", "someone's"} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.put("z/f", "z\n")
		f.commit("z")
		f.branch("s2", "main", "two.txt", "2\n")
		f.git("checkout", "-q", "-b", "s1")
		if err := os.Symlink("story", f.path("alink")); err != nil {
			t.Fatal(err)
		}
		f.put("anew", "1\n")
		f.put("\"q", "2\n")
		f.put("a\nb", "3\n")
		f.put("z/f", "story\n")
		f.commit("s1")
		f.git("checkout", "-q", "sprint")
		if err := os.Chmod(f.path("z"), 0o555); err != nil {
			t.Fatal(err)
		}
		run := f.w.Run
		f.w.Run = func(k base.Cmd) base.Out {
			out := run(k)
			if len(k.Argv) > 1 && k.Argv[1] == "merge" && out.Exit == 2 {
				if to, err := os.Readlink(f.path("alink")); err != nil || to != "story" || f.get("anew") != "1\n" {
					t.Errorf("git wrote nothing before it ended: %q %v", to, err)
				}
				if err := errors.Join(os.Remove(f.path("alink")), os.Symlink(target, f.path("alink"))); err != nil {
					t.Error(err)
				}
			}
			return out
		}
		out, stderr := f.merge(1, "s1", "s2")
		if err := os.Chmod(f.path("z"), 0o755); err != nil {
			t.Fatal(err)
		}
		left, told := "", strings.Contains(stderr, "story integrate: alink is left as it is: it is not what the merge of s1 would write there\n")
		if target != "story" {
			left = "?? alink"
		}
		if !strings.HasPrefix(out, "CONFLICT s1\nMERGED s2\n") || told != (left != "") || f.git("status", "--porcelain") != left || f.get("z/f") != "z\n" {
			t.Errorf("%s: %q %q, status %q", target, out, stderr, f.git("status", "--porcelain"))
		}
	}
}

// Must-not 20: a file git's index flags as left out of the tree. Git tells of no change to it: where one stands, the merge
// is not started; where none does, one that a conflict made is taken away. A merge that does not touch it is made.
func TestStoryIntegrateLeftOutFiles(t *testing.T) {
	storySideBySide(t)
	for i, holds := range []string{"<absent>", "base\n", "mine\n", "<absent>", "base\n", "mine\n"} {
		removes := i > 2 // the story takes the file away
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.put("in/cfg", "base\n")
		f.commit("cfg")
		f.git("checkout", "-q", "-b", "s1")
		f.put("in/cfg", "story\n")
		if removes {
			f.git("rm", "-q", "-f", "in/cfg")
		}
		f.put("shared.txt", "story\n")
		f.commit("s1")
		f.git("checkout", "-q", "sprint")
		f.branch("s2", "main", "two.txt", "2\n")
		f.put("shared.txt", "sprint\n")
		if !removes {
			f.put("in/cfg", "sprint\n")
		}
		f.commit("mine")
		f.git("update-index", "--skip-worktree", "in/cfg")
		if holds == "<absent>" {
			if err := os.RemoveAll(f.path("in")); err != nil {
				t.Fatal(err)
			}
		} else {
			f.put("in/cfg", holds)
		}
		out, stderr := f.merge(1, "s1", "s2")
		told := strings.Contains(stderr, ": in/cfg is in the merge's way and git's index flags it as left out of the tree\n")
		if !strings.HasPrefix(out, "CONFLICT s1") || !strings.Contains(out, "\nMERGED s2\n") || told != (holds != "<absent>") {
			t.Errorf("%q, removed %v: %q %q", holds, removes, out, stderr)
		}
		if f.get("in/cfg") != holds || f.get("shared.txt") != "sprint\n" || f.git("ls-files", "-t", "in/cfg") != "S in/cfg" || f.git("status", "--porcelain") != "" {
			t.Errorf("%q, removed %v: holds %q, %s, status %q", holds, removes, f.get("in/cfg"), f.git("ls-files", "-t", "in/cfg"), f.git("status", "--porcelain"))
		}
	}
}

// Must-not 17 and 33: git answers no both for what is not there and for what it cannot read. Only the first is an answer.
func TestStoryIntegrateUnreadable(t *testing.T) {
	storySideBySide(t)
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	f.put("sub/log", "a\nb\n")
	f.commit("sub")
	was := f.git("rev-parse", "HEAD")
	f.put("sub/log", "b\n")
	f.commit("lost")
	if out, _ := f.run(0, "--base", was, "--append-only", "sub/none"); !strings.HasPrefix(out, "ABSENT-AT-BASE sub/none\n") {
		t.Errorf("%q", out)
	}
	for _, p := range []string{"none/x", "log.txt/x", "./none", "sub//none"} {
		if _, there, err := f.asked().blob(was, p); err != nil || there {
			t.Errorf("%s: %v %v", p, there, err)
		}
	}
	if out, _ := f.run(1, "--base", was, "--append-only", "sub/log"); !strings.HasPrefix(out, "LOST-LINE sub/log a\n") {
		t.Errorf("%q", out)
	}
	lose := func(name string) {
		t.Helper()
		if err := os.Remove(f.path(".git/objects/" + name[:2] + "/" + name[2:])); err != nil {
			t.Fatal(err)
		}
	}
	lose(f.git("rev-parse", was+":sub"))
	f.untouched("git cannot look up sub/log in "+was, "--base", was, "--append-only", "sub/log")

	f = storyIntegrateToChange(t, storyIntegrateMade, basetest.BetweenRuns)
	if out, _ := f.run(1, "--onto", "sprint", "none"); !strings.HasPrefix(out, "NO-REF none\n") {
		t.Errorf("%q", out)
	}
	for _, name := range []string{"none/x", "sprint/x", "none~2", "none@{1}", "main:log.txt", ":/no such words"} {
		if sha, err := f.asked().commit(name); err != nil || sha != "" {
			t.Errorf("%s: %q %v", name, sha, err)
		}
	}
	for _, name := range []string{"s1", "s2", "s3"} {
		f.branch(name, "main", name, name+"\n")
	}
	f.git("tag", "-a", "-m", "t", "tag", "s3")
	f.put(".git/refs/remotes/o/HEAD", "ref: refs/remotes/o/gone\n")
	lose(f.git("rev-parse", "s1"))
	lose(f.git("rev-parse", "s3"))
	if err := os.Chmod(f.path(".git/refs/heads/s2"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(f.path(".git/refs/heads/s2"), 0o644)
	if out, stderr := f.run(2, "--onto", "sprint", "s1"); out != "" || stderr != "story integrate: git cannot read what s1 names\n" {
		t.Errorf("%q %q", out, stderr)
	}
	for _, name := range []string{"s1~1", "s2", "s2^", "refs/heads/s2", "tag", "o", strings.Repeat("ab", 20)} {
		if sha, err := f.asked().commit(name); sha != "" || err == nil || err.Error() != "git cannot read what "+name+" names" {
			t.Errorf("%s: %q %v", name, sha, err)
		}
	}
}

// Git ends a merge with 1 for a conflict or a hook and 2 for a file it could not write. Any other exit ends the run.
func TestStoryIntegrateMergeExits(t *testing.T) {
	storySideBySide(t)
	for ended, exit := range map[int]int{1: 1, 2: 1, 3: 2, 128: 2, 143: 2} {
		f := storyIntegrateCopy(t, storyIntegrateOneStory)
		run := f.w.Run
		f.w.Run = func(k base.Cmd) base.Out {
			if len(k.Argv) > 1 && k.Argv[1] == "merge" {
				return base.Out{Exit: ended}
			}
			return run(k)
		}
		out, stderr := f.merge(exit, "s1")
		if strings.HasPrefix(out, "CONFLICT s1\n") != (exit == 1) || strings.Contains(stderr, "and was undone") != (exit == 2) {
			t.Errorf("%d: %q %q", ended, out, stderr)
		}
	}
}

// The lead puts a copy of the story branch's record into the sprint branch's story file, and the branch edited a
// line above it: git merges the two cleanly and holds the record twice.
func TestStoryIntegrateRecordCopy(t *testing.T) {
	t.Parallel()
	const stamp = "<!-- SKILL_INVOCATION_PROVENANCE v1\n-->\n"
	const record = storyIntegrateRecordHeading + "\n\n- Summary: s.\n"
	file := func(title, row, more, rec string) string {
		return title + "\n\n| c | " + row + " |\n\n" + more + rec + stamp
	}
	was := file("# Story", "d", "", "")
	dev := file("# Story", "e", "## Smoke\n\nNone.\n\n", record+"\n")
	for name, c := range map[string]struct {
		sprint, out, holds string
		exit, records      int
	}{
		"only the copy":          {file("# Story", "d", "", record), "MERGED dev\nRESULT PASS ", "- Summary: s.", 0, 1},
		"one more line":          {file("# Story one", "d", "", record), "MERGED dev\nDUP-RECORD s.md 2\n", "# Story one", 1, 2},
		"a record never held":    {file("# Story", "d", "", strings.Replace(record, "s.", "t.", 1)), "MERGED dev\nDUP-RECORD s.md 2\n", "- Summary: t.", 1, 2},
		"copy, the branch moved": {file("# Story", "d", "", record), "MERGED dev\nRESULT PASS ", "- Summary: later.", 0, 1},
	} {
		f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
		f.put("s.md", was)
		f.commit("story")
		f.branch("dev", "sprint", "s.md", dev)
		if name == "copy, the branch moved" { // the sprint's copy is of an earlier commit of the branch
			f.git("checkout", "-q", "dev")
			f.put("s.md", strings.Replace(dev, "s.", "later.", 1))
			f.commit("rework")
			f.git("checkout", "-q", "sprint")
		}
		f.put("s.md", c.sprint)
		f.commit("copy")
		out, errOut := f.run(c.exit, "--onto", "sprint", "--story-file", "s.md", "dev")
		if got := f.get("s.md"); !strings.HasPrefix(out, c.out) || strings.Count(got, storyIntegrateRecordHeading) != c.records || !strings.Contains(got, c.holds) || !strings.Contains(got, "| c | e |") {
			t.Errorf("%s: %q %q\n%s", name, out, errOut, got)
		}
		if got := f.git("status", "--porcelain"); got != "" {
			t.Errorf("%s: the tree is left with %q", name, got)
		}
	}
}

// A branch whose merge is not made leaves HEAD where it was, the sprint branch's copy in it.
func TestStoryIntegrateRecordCopyNotMerged(t *testing.T) {
	t.Parallel()
	f := storyIntegrateToChange(t, storyIntegrateMade, basetest.OnlyThisTest)
	const record = storyIntegrateRecordHeading + "\n\n- Summary: s.\n"
	f.put("s.md", "# Story\n")
	f.commit("story")
	f.git("checkout", "-q", "-b", "dev")
	f.put("s.md", "# Story\n\n"+record)
	f.put("shared.txt", "theirs\n")
	f.commit("dev")
	f.git("checkout", "-q", "sprint")
	f.put("s.md", "# Story\n"+record)
	f.put("shared.txt", "ours\n")
	f.commit("copy")
	head := f.git("rev-parse", "HEAD")
	out, errOut := f.run(1, "--onto", "sprint", "--story-file", "s.md", "dev")
	if !strings.HasPrefix(out, "CONFLICT dev shared.txt\n") || f.git("rev-parse", "HEAD") != head || f.git("status", "--porcelain") != "" || f.get("s.md") != "# Story\n"+record {
		t.Errorf("%q %q %q %q", out, errOut, f.git("log", "--format=%s", "-3"), f.get("s.md"))
	}
}

// A run stopped or refused between taking the copy out and the merge puts the sprint branch back; a merge git
// committed stands; a HEAD that is neither is left and reported.
func TestStoryIntegrateRecordCopyUndone(t *testing.T) {
	storySideBySide(t)
	verb := func(w base.World) { StoryIntegrate(w, []string{"--story-file", "s.md", "--onto", "sprint", "dev"}) }
	for _, c := range []struct{ name, at string }{
		{"after the merge commit", "merge"}, {"during the commit", "commit"}, {"during the checkout", "checkout"}, {"HEAD moved", "commit"}, {"another commit", "commit"},
	} {
		var f *storyIntegrateWorldT
		if c.name == "HEAD moved" || c.name == "another commit" {
			f = storyIntegrateToChange(t, storyIntegrateRecordCopied, basetest.OtherChange("the test commits while the run is under way"))
		} else {
			f = storyIntegrateCopy(t, storyIntegrateRecordCopied)
		}
		head := f.git("rev-parse", "HEAD")
		f.signalledIn(verb, c.at, func(git func(base.Cmd) base.Out, k base.Cmd) {
			if c.name == "another commit" { // somebody else commits what is staged, and the run's own never does
				f.git("commit", "-q", "-m", "another")
				return
			}
			if out := git(k); out.Exit != 0 {
				t.Errorf("%s: %+v", c.name, out)
			}
			if c.name == "HEAD moved" {
				f.git("commit", "-q", "--allow-empty", "-m", "another")
			}
		})
		switch c.name {
		case "after the merge commit":
			if f.git("rev-parse", "HEAD^2") != f.git("rev-parse", "dev") || f.git("rev-parse", "HEAD~2") != head ||
				strings.Count(f.get("s.md"), storyIntegrateRecordHeading) != 1 || f.c.Stderr() != "" {
				t.Errorf("%s: %q %q %q", c.name, f.git("log", "--format=%s", "-3"), f.get("s.md"), f.c.Stderr())
			}
		case "HEAD moved", "another commit":
			if f.git("log", "--format=%s", "-1") != "another" || !strings.Contains(f.c.Stderr(), "put HEAD at "+head+" by hand: HEAD moved") {
				t.Errorf("%s: %q %q", c.name, f.git("log", "--format=%s", "-3"), f.c.Stderr())
			}
		default:
			if f.git("rev-parse", "HEAD") != head || f.get("s.md") != storyIntegrateCopiedFile || f.c.Stderr() != "" {
				t.Errorf("%s: %q %q %q", c.name, f.git("log", "--format=%s", "-3"), f.get("s.md"), f.c.Stderr())
			}
		}
		if got := f.git("status", "--porcelain"); got != "" {
			t.Errorf("%s: the tree is left with %q", c.name, got)
		}
	}
}

// A hook that refuses the commit leaves the copy in, and the merge is the one git makes with it.
func TestStoryIntegrateRecordCopyHookRefuses(t *testing.T) {
	t.Parallel()
	f := storyIntegrateCopy(t, storyIntegrateRecordCopied)
	head := f.git("rev-parse", "HEAD")
	f.put(".git/hooks/pre-commit", "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(f.path(".git/hooks/pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, errOut := f.run(1, "--onto", "sprint", "--story-file", "s.md", "dev")
	if !strings.HasPrefix(out, "MERGED dev\nDUP-RECORD s.md 2\n") || !strings.Contains(errOut, "was not taken out") ||
		f.git("rev-parse", "HEAD^1") != head || f.git("status", "--porcelain") != "" {
		t.Errorf("%q %q %q", out, errOut, f.git("log", "--format=%s", "-3"))
	}
}
