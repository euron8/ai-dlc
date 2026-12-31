package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// storyDispatchFx is a lead checkout with two commits.
type storyDispatchFx struct {
	*storyTransitionFx
	wt, rec, deliverable string // of story s3-1-1
	one, two             string
	probed               int
}

const storyDispatchTestBranch = "dev/sprint-3/story-1-1"

// The states of a lead checkout: a snapshot, and the file a in two commits.
var (
	storyDispatchTwo          = basetest.Prepare(storyDispatchFirst)
	storyDispatchTwoInstalled = basetest.Prepare(storyDispatchFirst, basetest.Installed())
	// storyDispatchOddTrees has linked worktrees too, each in the place of its name.
	storyDispatchOddTrees = basetest.Prepare(func(m *basetest.Making) error {
		err := storyDispatchFirst(m)
		for _, name := range storyDispatchOddNames {
			err = errors.Join(err, sessionTestGits(m.World, []string{"worktree", "add", "-q", "--detach", m.Place(name)}))
		}
		return err
	})
	storyDispatchOddNames = []string{"a\nb", "a\x1bb"} // neither can be printed as it is
)

func storyDispatchFirst(m *basetest.Making) error {
	for _, text := range []string{"one", "two"} {
		if err := errors.Join(os.WriteFile(m.World.Root+"/a", []byte(text+"\n"), 0o644),
			sessionTestGits(m.World, []string{"add", "a"}, []string{"commit", "-q", "-m", text})); err != nil {
			return err
		}
	}
	return storyTransitionSnapshot(m.World) // never committed
}

func storyDispatchOdd(t *testing.T) (*storyDispatchFx, basetest.Places) {
	t.Helper()
	f := storyTransitionAlone(t)
	w, c, places := storyDispatchOddTrees.Copy(t)
	f.over(w, c)
	return f.lead(), places
}

func newStoryDispatchFx(t *testing.T, opts ...basetest.Option) *storyDispatchFx {
	t.Helper()
	return storyDispatchCopy(t, storyDispatchTwo, opts...)
}

func storyDispatchCopy(t *testing.T, made *basetest.Prepared, opts ...basetest.Option) *storyDispatchFx {
	t.Helper()
	f := storyTransitionAlone(t)
	w, c, _ := made.Copy(t, opts...)
	f.over(w, c)
	return f.lead()
}

// storyDispatchToChange is storyDispatchCopy for a test that changes the repository with git, and says why.
func storyDispatchToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange, opts ...basetest.Option) *storyDispatchFx {
	t.Helper()
	f := storyTransitionAlone(t)
	w, c, _ := made.CopyToChange(t, why, opts...)
	f.over(w, c)
	return f.lead()
}

func (own *storyTransitionFx) lead() *storyDispatchFx {
	own.t.Helper()
	f := &storyDispatchFx{storyTransitionFx: own}
	f.one, f.two, _ = strings.Cut(f.git(f.w.Root, "rev-parse", "HEAD~", "HEAD"), "\n")
	f.wt = f.w.Root + "-s3-story-1-1"
	f.rec = filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s3-1-1")
	f.deliverable = f.wt + "/" + record.OutputName + "/implementation-artifacts/s3/dev-1-1.md"
	return f
}

func (f *storyDispatchFx) probe(res base.Result) {
	was := storyDispatchProbe
	storyDispatchProbe = func(w base.World) base.Result {
		f.probed++
		w.Stdout.Write([]byte("the probe speaks\n"))
		return res
	}
	f.t.Cleanup(func() { storyDispatchProbe = was })
}

func (f *storyDispatchFx) text() string {
	b, _ := os.ReadFile(f.rec)
	return string(b)
}

func (f *storyDispatchFx) branches() string {
	return f.git(f.w.Root, "for-each-ref", "--format=%(refname:short)", "refs/heads/dev")
}

// untouched runs a dispatch that must refuse with nothing created: no worktree, branch, record or row.
func (f *storyDispatchFx) untouched(name string, exit int, want string, args ...string) base.Result {
	f.t.Helper()
	snap, rec, wts, brs := f.snap(), f.text(), f.git(f.w.Root, "worktree", "list"), f.branches()
	res, out, errOut := f.run(StoryDispatch, args...)
	if res.Exit != exit || !strings.Contains(errOut, want) || strings.Contains(out, StoryDispatchBrief) {
		f.t.Errorf("%s: %+v %q %q, want %d and %q", name, res, out, errOut, exit, want)
	}
	if f.snap() != snap || f.text() != rec || f.git(f.w.Root, "worktree", "list") != wts || f.branches() != brs {
		f.t.Errorf("%s: something was created", name)
	}
	return res
}

// Must-not 3, 4, 5, 7
func TestStoryDispatch(t *testing.T) {
	for _, from := range []struct {
		made *basetest.Prepared
		opts []basetest.Option
	}{{storyDispatchTwo, nil}, {storyDispatchTwoInstalled, nil}, {storyDispatchTwo, []basetest.Option{basetest.In("sub")}}} {
		f := storyDispatchToChange(t, from.made, basetest.BetweenRuns, from.opts...)
		f.settings(storyTransitionFires)
		f.git(f.w.Root, "branch", "pred", f.one)
		// A replaced commit never stands in for the one <base> names.
		f.git(f.w.Root, "replace", f.one, f.two)
		res, out, errOut := f.run(StoryDispatch, "s3-1-1", "pred", "--teammate", "dev-2")
		if res.Exit != 0 {
			t.Fatalf("%+v\n%s%s", res, out, errOut)
		}
		if f.git(f.wt, "rev-parse", "HEAD") != f.one || f.git(f.wt, "branch", "--show-current") != storyDispatchTestBranch || f.get(f.wt+"/a") != "one\n" {
			t.Errorf("the worktree is not the commit named: %s %q", f.git(f.wt, "rev-parse", "HEAD"), f.get(f.wt+"/a"))
		}
		want := "dispatch: " + f.one + "\nworktree: " + f.wt + "\ndeliverable: " + f.deliverable + "\n"
		if f.text() != want {
			t.Errorf("the record %q, want %q", f.text(), want)
		}
		_, brief, found := strings.Cut(out, StoryDispatchBrief+"\n")
		engine := f.w.Root + "/core/scripts"
		if from.made == storyDispatchTwoInstalled {
			engine = f.w.Root + "/scripts/ai-dlc"
		}
		head := "Deliverable: " + f.deliverable + "\nWorktree: " + f.wt + " (branch " + storyDispatchTestBranch + ", cut from " + f.one +
			"). Every absolute path in this brief is that worktree or inside it, except the `<lead engine>` line's.\n<lead engine>: " + engine + "\n"
		if !found || !strings.HasPrefix(brief, head) || strings.Count(brief, "\n") != 8-1 {
			t.Errorf("the brief %q", brief)
		}
		if strings.Contains(out+errOut, "SEAM-C") {
			t.Error("a seam line was printed")
		}
		if strings.Count(f.snap(), "Z story s3-1-1 ready-for-dev->in-progress (dev-2)\n") != 1 {
			t.Errorf("the snapshot:\n%s", f.snap())
		}
		f.git(f.w.Root, "replace", "-d", f.one)

		// The worktree and the branch taken away and the story dispatched again: every first value stays, once.
		f.git(f.w.Root, "worktree", "remove", "--force", f.wt)
		f.git(f.w.Root, "branch", "-q", "-D", storyDispatchTestBranch)
		if res, out, errOut = f.run(StoryDispatch, "s3-1-1", f.two); res.Exit != 0 || f.text() != want || f.git(f.wt, "rev-parse", "HEAD") != f.two {
			t.Errorf("again: %+v %q %q\n%s", res, out, errOut, f.text())
		}
	}
}

// Must-not 3: a tag names its own commit, not the one of a tag that replaces it.
func TestStoryDispatchReplacedTag(t *testing.T) {
	f := storyDispatchToChange(t, storyDispatchTwo, basetest.OnlyThisTest)
	f.git(f.w.Root, "tag", "-a", "-m", "t1", "t1", f.one)
	f.git(f.w.Root, "tag", "-a", "-m", "t2", "t2", f.two)
	f.git(f.w.Root, "replace", f.git(f.w.Root, "rev-parse", "t1"), f.git(f.w.Root, "rev-parse", "t2"))
	if got := f.git(f.w.Root, "rev-parse", "t1^{commit}"); got != f.two {
		t.Fatalf("the replacement changes nothing: %s", got)
	}
	res, _, errOut := f.run(StoryDispatch, "s3-1-1", "t1")
	if res.Exit != 0 || f.git(f.wt, "rev-parse", "HEAD") != f.one || !strings.HasPrefix(f.text(), "dispatch: "+f.one+"\n") {
		t.Errorf("%+v %q\n%s", res, errOut, f.text())
	}
}

// A caller whose GIT_DIR names another repository, or none, is refused with nothing created in either. The
// repository's own, as a git hook exports it, changes nothing. Must-not 3
func TestStoryDispatchInheritedGit(t *testing.T) {
	f := newStoryDispatchFx(t)
	snap := f.snap()
	res, out, errOut := f.under(StoryDispatch, "s3-1-1", "HEAD")
	if res.Exit != 2 || out != "" || !strings.Contains(errOut, "GIT_DIR names") || !strings.Contains(errOut, "nothing created") {
		t.Errorf("another repository: %+v %q %q", res, out, errOut)
	}
	if f.branches() != "" || f.text() != "" || f.snap() != snap || strings.Contains(f.git(f.w.Root, "worktree", "list"), f.wt) {
		t.Errorf("another repository: something was created: %q %q", f.branches(), f.text())
	}
	f.inherit = []string{"GIT_DIR=" + f.w.Root + "/nowhere"}
	if out := f.w.Run(base.Cmd{Dir: f.w.Root, Argv: []string{"git", "rev-parse", "HEAD"}}); out.Exit == 0 {
		t.Fatal("the control: a plain git does not get GIT_DIR")
	}
	res, out, errOut = f.run(StoryDispatch, "s3-1-1", "HEAD")
	f.inherit = nil
	if res.Exit != 2 || out != "" || !strings.Contains(errOut, "names no git repository") || f.branches() != "" || f.text() != "" || f.snap() != snap {
		t.Errorf("no repository: %+v %q %q %q", res, out, errOut, f.branches())
	}
	// With its own, no ref is read from elsewhere.
	f.inherit = []string{"GIT_DIR=" + f.w.Root + "/.git", "GIT_REFERENCE_BACKEND=" + basetest.Refs(t, f.w, f.w.Root+"/.git", f.one)}
	n := len(f.cmds)
	res, out, errOut = f.run(StoryDispatch, "s3-1-1", "HEAD")
	f.inherit = nil
	f.dropped(f.cmds[n:])
	if res.Exit != 0 || !strings.Contains(out, StoryDispatchBrief) || f.git(f.wt, "rev-parse", "HEAD") != f.two ||
		f.branches() != storyDispatchTestBranch || !strings.HasPrefix(f.text(), "dispatch: "+f.two+"\n") {
		t.Errorf("its own: %+v %q %q %q", res, errOut, f.branches(), f.text())
	}
}

// Must-not 1, 34
func TestStoryDispatchRefusesBeforeCreating(t *testing.T) {
	f := storyDispatchToChange(t, storyDispatchTwo, basetest.BetweenRuns)
	f.gh = 1
	f.untouched("not authenticated", 2, "HARD_BLOCK: gh auth status failed", "s3-1-1", "HEAD")
	f.gh = 0
	f.untouched("no such base", 2, "'nowhere' is not a commit in "+f.w.Root, "s3-1-1", "nowhere")
	f.git(f.w.Root, "tag", "tree", "HEAD^{tree}")
	f.untouched("a base that is a tree", 2, "is not a commit", "s3-1-1", "tree")
	n := len(f.runs)
	f.untouched("a teammate the row could not carry", 2, "is not a plain token", "s3-1-1", "HEAD", "--teammate", "a b")
	f.untouched("a dot in the index", 2, "is not s<N>-<story-index>", "s3-1.1", "HEAD")
	f.untouched("too few", 2, "usage: story dispatch ", "s3-1-1")
	for _, r := range f.runs[n:] {
		if strings.HasPrefix(r, "gh ") {
			t.Errorf("a call that cannot be read did work: %q", r)
		}
	}
	snap := record.SnapshotPath(f.w)
	aside := snap + ".aside"
	if err := os.Rename(snap, aside); err != nil {
		t.Fatal(err)
	}
	if res, _, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD"); res.Exit != 2 || !strings.Contains(errOut, "no snapshot at ") || f.branches() != "" || f.text() != "" {
		t.Errorf("no snapshot: %+v %q", res, errOut)
	}
	if err := os.Rename(aside, snap); err != nil {
		t.Fatal(err)
	}
	f.git(f.w.Root, "branch", storyDispatchTestBranch)
	f.untouched("the branch is there", 2, "the branch "+storyDispatchTestBranch+" exists", "s3-1-1", "HEAD")
	f.git(f.w.Root, "branch", "-D", storyDispatchTestBranch)
	f.put(f.rec, "deliverable: /elsewhere\n") // must-not 4, 5
	f.untouched("the record names another path", 2, "the record names `deliverable: /elsewhere`", "s3-1-1", "HEAD")
	if err := os.Remove(f.rec); err != nil {
		t.Fatal(err)
	}
	seen := f.w.FS
	f.w.FS = storyTransitionBrokenFS{FS: seen, look: f.wt}
	f.untouched("the worktree's place cannot be looked at", 2, "cannot look at "+f.wt+": made to fail; nothing created", "s3-1-1", "HEAD")
	f.w.FS = seen
	was := f
	f, places := storyDispatchOdd(t)
	f.w.Cwd = places[storyDispatchOddNames[0]]
	f.untouched("a checkout whose path holds a line break", 2, "holds a character that cannot be printed as it is; nothing created", "s3-1-1", "HEAD")
	f = was
	f.w.Cwd = t.TempDir()
	if res, _, _ := f.run(StoryDispatch, "s3-1-1", f.two); res.Exit != 2 {
		t.Errorf("outside a repository: %+v", res)
	}
}

// Must-not 1, 2, 34
func TestStoryDispatchProbe(t *testing.T) {
	f := newStoryDispatchFx(t)
	f.c.SetEnv(storyDispatchProbeEnv, "some command")
	f.probe(base.Result{Exit: 1})
	if res := f.untouched("refused", 1, "REFUSED: the declared admission probe refuses a suite run now", "s3-1-1", "HEAD"); res.Values["outcome"] != "capacity-refused" {
		t.Errorf("refused: %+v", res)
	}
	if strings.Contains(f.c.Stdout(), "the probe speaks") || !strings.Contains(f.c.Stderr(), "the probe speaks\n") {
		t.Error("the probe's output is not on standard error alone")
	}
	f.probe(base.Result{Exit: 2, Values: map[string]string{"probe_exit": "7"}})
	if res := f.untouched("error", 2, "PROBE-ERROR rc=7 ", "s3-1-1", "HEAD"); res.Values["probe_exit"] != "7" {
		t.Errorf("error: %+v", res)
	}
	// A worktree already there does not lead past the probe.
	f.probe(base.Result{Exit: 1})
	f.put(f.wt+"/x", "")
	f.untouched("refused, with a stale worktree", 1, "REFUSED: ", "s3-1-1", "HEAD")
	if err := os.RemoveAll(f.wt); err != nil {
		t.Fatal(err)
	}
	// A record of the sprint that cannot be read is no answer.
	if err := os.MkdirAll(filepath.Dir(f.rec), 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Dir(f.rec) + "/s3-9"
	f.put(other, "dispatch: x\n")
	if err := os.Chmod(other, 0); err != nil {
		t.Fatal(err)
	}
	if os.Getuid() != 0 {
		f.probed = 0
		f.untouched("no answer about the sprint", 2, "cannot tell whether sprint 3 has a dispatch", "s3-1-1", "HEAD")
	}
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	// Admitted once; the sprint's second dispatch does not ask.
	f.probed = 0
	f.probe(base.Result{})
	for i, name := range []string{"s3-1-1", "s3-1-2"} {
		if res, _, errOut := f.run(StoryDispatch, name, "HEAD"); res.Exit != 0 || f.probed != 1 {
			t.Fatalf("dispatch %d: %+v, asked %d times\n%s", i+1, res, f.probed, errOut)
		}
	}
	// Another sprint asks again; with none declared nothing is asked.
	if res, _, _ := f.run(StoryDispatch, "s4-1-1", "HEAD"); res.Exit != 0 || f.probed != 2 {
		t.Errorf("another sprint: %+v, asked %d times", res, f.probed)
	}
	f.c.SetEnv(storyDispatchProbeEnv, "")
	if res, _, _ := f.run(StoryDispatch, "s5-1-1", "HEAD"); res.Exit != 0 || f.probed != 2 {
		t.Errorf("none declared: %+v, asked %d times", res, f.probed)
	}
}

// Must-not 6, 8
func TestStoryDispatchExistingWorktree(t *testing.T) {
	f := newStoryDispatchFx(t)
	f.put(f.wt+"/mine", "kept\n")
	owed := []string{"owed: the dispatch commit: ", "owed: the line `worktree: ", "owed: the line `deliverable: ", "owed: the snapshot row: scripts/ai-dlc/go/ai-dlc story transition s3-1-1 ", "owed: the brief to the teammate"}
	check := func(name string, want ...string) {
		t.Helper()
		e := len(f.c.Stderr())
		f.untouched(name, 2, f.wt+" exists and is left as it is; nothing created", "s3-1-1", "HEAD")
		got := f.c.Stderr()[e:]
		for _, o := range owed {
			has := false
			for _, w := range want {
				has = has || w == o
			}
			if strings.Contains(got, o) != has {
				t.Errorf("%s: %q named: %v\n%s", name, o, !has, got)
			}
		}
	}
	check("nothing but the worktree", owed...)
	f.put(f.rec, "dispatch: x\nworktree: "+f.wt+"\n")
	check("half the record", owed[2:]...)
	if f.get(f.wt+"/mine") != "kept\n" {
		t.Error("the worktree was touched")
	}
	if err := os.RemoveAll(f.wt); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nowhere/at/all", f.wt); err != nil {
		t.Fatal(err)
	}
	check("a link that leads nowhere", owed[2:]...)
	if err := os.Remove(f.wt); err != nil {
		t.Fatal(err)
	}
	if res, _, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD"); res.Exit != 0 {
		t.Fatalf("%+v %s", res, errOut)
	}
	check("a whole dispatch", owed[4])
}

// Must-not 6
func TestStoryDispatchHalfDone(t *testing.T) {
	half := func(name string, arrange func(f *storyDispatchFx), stands string, owed ...string) base.Result {
		t.Helper()
		f := newStoryDispatchFx(t)
		arrange(f)
		res, out, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD")
		if res.Exit != 2 || strings.Contains(out, StoryDispatchBrief) || !strings.Contains(errOut, "stands: "+strings.NewReplacer("WT", f.wt, "REC", f.rec).Replace(stands)+"\n") {
			t.Errorf("%s: %+v %q %q", name, res, out, errOut)
		}
		if strings.Count(errOut, "owed: ") != len(owed) {
			t.Errorf("%s: %d steps, want %d\n%s", name, strings.Count(errOut, "owed: "), len(owed), errOut)
		}
		for _, o := range owed {
			if !strings.Contains(errOut, "owed: "+o) {
				t.Errorf("%s lacks %q\n%s", name, o, errOut)
			}
		}
		return res
	}
	half("the worktree cannot be made", func(f *storyDispatchFx) {
		f.fail = func(argv []string) bool { return strings.Contains(strings.Join(argv, " "), " worktree add ") }
	}, "nothing", "the whole dispatch: ")
	half("a hook fails once the worktree is made", func(f *storyDispatchFx) {
		hook := f.w.Root + "/.git/hooks/post-checkout"
		f.put(hook, "#!/bin/sh\nexit 1\n")
		if err := os.Chmod(hook, 0o755); err != nil {
			t.Fatal(err)
		}
	}, "the worktree WT, the branch "+storyDispatchTestBranch, "the dispatch commit: ", "the line `worktree: ", "the line `deliverable: ", "the snapshot row: ", "the brief ")
	half("the record cannot be written", func(f *storyDispatchFx) {
		f.put(filepath.Join(f.w.Root, ".git", "ai-dlc"), "a file where the directory goes\n")
		// Reading below a file is an error of its own, so the look before the worktree is told "not there".
		f.w.FS = storyDispatchNoRecord{f.w.FS, f.rec}
	}, "the worktree WT, the branch "+storyDispatchTestBranch, "the dispatch commit: ", "the line `worktree: ", "the line `deliverable: ", "the snapshot row: ", "the brief ")
	// after runs do once the worktree is made, before the record is written.
	after := func(f *storyDispatchFx, do func()) {
		run := f.w.Run
		f.w.Run = func(cmd base.Cmd) base.Out {
			out := run(cmd)
			if strings.Contains(strings.Join(cmd.Argv, " "), " worktree add ") {
				do()
			}
			return out
		}
	}
	half("the record is given another worktree meanwhile", func(f *storyDispatchFx) {
		after(f, func() { f.put(f.rec, "worktree: /elsewhere\n") })
	}, "the worktree WT, the branch "+storyDispatchTestBranch+", the record REC", "the line `deliverable: ", "the snapshot row: ", "the brief ")
	half("the record is given another deliverable meanwhile", func(f *storyDispatchFx) {
		after(f, func() { f.put(f.rec, "deliverable: /elsewhere\n") })
	}, "the worktree WT, the branch "+storyDispatchTestBranch+", the record REC", "the snapshot row: ", "the brief ")
	half("the repository's directory moves meanwhile", func(f *storyDispatchFx) {
		after(f, func() {
			if err := os.Rename(f.w.Root+"/.git", f.w.Root+"/moved"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("moved", f.w.Root+"/.git"); err != nil {
				t.Fatal(err)
			}
		})
	}, "the worktree WT, the branch "+storyDispatchTestBranch+", the record REC", "the line `worktree: ", "the line `deliverable: ", "the snapshot row: ", "the brief ")
	res := half("the row is refused", func(f *storyDispatchFx) { f.stamp = 1 },
		"the worktree WT, the branch "+storyDispatchTestBranch+", the record REC", "the snapshot row: ", "the brief ")
	if res.Values[record.SnapshotRefusedKey] != record.SnapshotRefusedStamp {
		t.Errorf("the refusal's word is lost: %+v", res)
	}
}

// storyDispatchNoRecord answers that the record is not there.
type storyDispatchNoRecord struct {
	base.FS
	path string
}

func (n storyDispatchNoRecord) ReadFile(p string) ([]byte, error) {
	if p == n.path {
		return nil, os.ErrNotExist
	}
	return n.FS.ReadFile(p)
}

// Must-not 6: what cannot be read is said to be unchecked, with the reason, and is not called owed.
func TestStoryDispatchUnread(t *testing.T) {
	f := newStoryDispatchFx(t)
	made := false
	run := f.w.Run
	f.w.Run = func(cmd base.Cmd) base.Out {
		out := run(cmd)
		if strings.Contains(strings.Join(cmd.Argv, " "), " worktree add ") {
			f.put(f.rec, "dispatch: x\n")
			made = true
		}
		return out
	}
	real := f.w.FS
	f.w.FS = storyDispatchUnreadable{real, f.rec, &made}
	check := func(name, unread string, res base.Result, out, errOut string, owed ...string) {
		t.Helper()
		if res.Exit != 2 || strings.Contains(out, StoryDispatchBrief) || !strings.Contains(errOut, "not checked: "+unread) || strings.Count(errOut, "owed: ") != len(owed) || strings.Count(errOut, "not checked: ") != 1 {
			t.Errorf("%s: %+v %q\n%s", name, res, out, errOut)
		}
		for _, o := range owed {
			if !strings.Contains(errOut, "owed: "+o) {
				t.Errorf("%s lacks %q\n%s", name, o, errOut)
			}
		}
	}
	res, out, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD")
	check("the record", "whether "+f.rec+" holds the dispatch commit", res, out, errOut, "the snapshot row: ", "the brief ")
	f.w.FS = storyDispatchUnreadable{real, record.SnapshotHistoryPath(f.w), &made}
	res, out, errOut = f.run(StoryDispatch, "s3-1-1", "HEAD")
	check("the snapshot's history", "whether the snapshot holds the row of this dispatch: ", res, out, errOut, "the line `worktree: ", "the line `deliverable: ", "the brief ")
	f.w.FS = real
	if _, _, errOut = f.run(StoryDispatch, "s3-1-1", "HEAD"); strings.Contains(errOut, "not checked: ") || !strings.Contains(errOut, "owed: the snapshot row: ") {
		t.Errorf("all of it read:\n%s", errOut)
	}
}

// storyDispatchUnreadable gives no permission to read one file, once on is set.
type storyDispatchUnreadable struct {
	base.FS
	path string
	on   *bool
}

func (n storyDispatchUnreadable) ReadFile(p string) ([]byte, error) {
	if p == n.path && *n.on {
		return nil, os.ErrPermission
	}
	return n.FS.ReadFile(p)
}

// The admission probe is the project's own command. When it leaves the caller in another repository, everything is made
// for that one: no worktree or branch in the one that was there before it ran.
func TestStoryDispatchProbeMovesTheRepository(t *testing.T) {
	f := newStoryDispatchFx(t, basetest.In("sub"))
	f.c.SetEnv(storyDispatchProbeEnv, "some command")
	was := storyDispatchProbe
	t.Cleanup(func() { storyDispatchProbe = was })
	storyDispatchProbe = func(base.World) base.Result {
		if err := os.CopyFS(f.w.Root+"/sub/.git", os.DirFS(f.w.Root+"/.git")); err != nil {
			t.Fatal(err)
		}
		return base.Result{}
	}
	res, _, errOut := f.run(StoryDispatch, "s3-1-1", f.two)
	if res.Exit != 0 {
		t.Fatalf("%+v %q", res, errOut)
	}
	if f.branches() != "" || strings.Count(f.git(f.w.Root, "worktree", "list", "--porcelain"), "worktree ") != 1 {
		t.Errorf("the first repository has the story's worktree or branch: %q", f.branches())
	}
	if got := f.git(f.w.Root+"/sub-s3-story-1-1", "branch", "--show-current"); got != storyDispatchTestBranch {
		t.Errorf("the worktree of the one the caller stands in: %q", got)
	}
}

// The id is asked of the implementation view before the worktree is made, so a refused one leaves nothing
// standing, and the same call goes through once the view is mended.
func TestStoryDispatchUnknownID(t *testing.T) {
	f := newStoryDispatchFx(t)
	view, text := f.view(3, "one", "story-1-1-a.md")
	f.untouched("an id of no story", 2, "story 's3-9-9' matches no entry", "s3-9-9", "HEAD")
	f.put(view, "sprint: 3\nstories:\n  - one\n")
	f.untouched("a view that cannot be read", 2, "the implementation view "+view+" cannot be read", "s3-1-1", "HEAD")
	f.put(view, text)
	if res, out, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD"); res.Exit != 0 || !strings.Contains(f.snap(), "Z story s3-1-1 ready-for-dev->in-progress (dev)\n") {
		t.Errorf("mended: %+v %q %q", res, out, errOut)
	}
}

// A dispatch name that is an entry's key is in the view though its story file is nowhere.
func TestStoryDispatchKeyWithNoFile(t *testing.T) {
	f := newStoryDispatchFx(t)
	view, _ := f.view(3, "one", "story-1-1-a.md")
	f.put(view, "sprint: 3\nstories:\n  s3-1-1:\n    file: story-9-gone.md\n")
	if res, out, errOut := f.run(StoryDispatch, "s3-1-1", "HEAD"); res.Exit != 0 || !strings.Contains(f.snap(), "Z story s3-1-1 ready-for-dev->in-progress (dev)\n") {
		t.Errorf("%+v %q %q", res, out, errOut)
	}
}
