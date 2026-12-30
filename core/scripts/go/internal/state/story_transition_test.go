package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// storyTransitionFx is a project with a snapshot, and stand-ins for the rules the snapshot writer asks.
type storyTransitionFx struct {
	t     *testing.T
	w     base.World
	c     *basetest.Control
	stamp int      // what the stamp rule answers
	held  string   // what the held-stories rule prints
	runs  []string // every command started, joined
	cmds  []base.Cmd
	fail  func(argv []string) bool
	gh    int // what gh answers

	inherit []string // added to the environment every command starts from
}

func newStoryTransitionFx(t *testing.T, opts ...basetest.Option) *storyTransitionFx {
	t.Helper()
	f := storyTransitionAlone(t)
	f.over(basetest.World(t, opts...))
	if err := storyTransitionSnapshot(f.w); err != nil {
		t.Fatal(err)
	}
	return f
}

// over puts the project under the test: every command it starts is written down, and gh is answered here.
func (f *storyTransitionFx) over(w base.World, c *basetest.Control) {
	f.c = c
	run := w.Run
	w.Run = func(cmd base.Cmd) base.Out {
		f.runs = append(f.runs, strings.Join(cmd.Argv, " "))
		f.cmds = append(f.cmds, cmd)
		if cmd.Argv[0] == "gh" {
			return base.Out{Exit: f.gh}
		}
		if f.fail != nil && f.fail(cmd.Argv) {
			return base.Out{Exit: 128, Stderr: []byte("made to fail\n")}
		}
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
		if len(f.inherit) > 0 {
			return base.OSRunEnv(w.Cwd, func() []string { return append(basetest.CleanEnv(), f.inherit...) })(cmd)
		}
		return run(cmd)
	}
	f.w = w
}

// storyTransitionAlone registers the stand-ins. The preparations below need them too: they are built while a test holds them.
func storyTransitionAlone(t *testing.T) *storyTransitionFx {
	t.Helper()
	f := &storyTransitionFx{t: t}
	basetest.Stub(t, "check snapshot-conservation", func(base.World, []string) base.Result { return base.Result{} })
	basetest.Stub(t, "check held-stories", func(w base.World, _ []string) base.Result {
		w.Stdout.Write([]byte(f.held))
		return base.Result{}
	})
	basetest.Stub(t, "check artifact-budget", func(_ base.World, args []string) base.Result {
		if args[0] == "--stamps" {
			return base.Result{Exit: f.stamp}
		}
		return base.Result{Values: map[string]string{"tokens": "1", "budget": "100000", "ceiling": "200000", "bytes_per_token": "4"}}
	})
	return f
}

func storyTransitionSnapshot(w base.World) error {
	if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
		return err
	}
	if res := record.SnapshotUpdate(w, []string{"--init", "step-01.md", "3"}); res.Exit != 0 {
		return fmt.Errorf("no snapshot: exit %d %v", res.Exit, res.Findings)
	}
	return nil
}

func (f *storyTransitionFx) put(path, text string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *storyTransitionFx) get(path string) string {
	f.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(b)
}

func (f *storyTransitionFx) git(dir string, args ...string) string {
	f.t.Helper()
	out := f.w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "core.fsync=none", "-c", "maintenance.auto=false"}, args...)})
	if out.Err != nil || out.Exit != 0 {
		f.t.Fatalf("git %v in %s: exit %d %v %s", args, dir, out.Exit, out.Err, out.Stderr)
	}
	return strings.Trim(string(out.Stdout), "\n")
}

func (f *storyTransitionFx) snap() string { return f.get(record.SnapshotPath(f.w)) }

// run calls a verb and answers what it printed.
func (f *storyTransitionFx) run(verb func(base.World, []string) base.Result, args ...string) (res base.Result, stdout, stderr string) {
	o, e := len(f.c.Stdout()), len(f.c.Stderr())
	res = verb(f.w, args)
	return res, f.c.Stdout()[o:], f.c.Stderr()[e:]
}

// storyTransitionElsewhere is another repository, with one commit and a branch of its own checked out.
var storyTransitionElsewhere = basetest.Prepare(func(m *basetest.Making) error {
	return errors.Join(sessionTestCommit(m.World, "other", map[string]string{"b": "other\n"}), sessionTestGits(m.World, []string{"checkout", "-q", "-b", "elsewhere"}))
})

// under calls a verb with the variables a git hook of another repository exports, and checks that repository after,
// and that every git the verb started drops each variable that names a repository or a part of one.
func (f *storyTransitionFx) under(verb func(base.World, []string) base.Result, args ...string) (res base.Result, stdout, stderr string) {
	f.t.Helper()
	o, _, _ := storyTransitionElsewhere.Copy(f.t)
	look := func() string {
		return f.git(o.Root, "for-each-ref") + f.git(o.Root, "rev-parse", "HEAD") + f.git(o.Root, "worktree", "list") + f.git(o.Root, "status", "--porcelain", "--ignored")
	}
	had := look()
	f.inherit = []string{"GIT_DIR=" + o.Root + "/.git", "GIT_WORK_TREE=" + o.Root}
	for _, kv := range f.inherit {
		name, value, _ := strings.Cut(kv, "=")
		f.c.SetEnv(name, value)
	}
	n := len(f.cmds)
	res, stdout, stderr = f.run(verb, args...)
	f.inherit = nil
	f.dropped(f.cmds[n:])
	if got := look(); got != had {
		f.t.Errorf("the other repository moved: %q, had %q", got, had)
	}
	if _, err := os.Lstat(o.Root + "/.git/ai-dlc"); err == nil {
		f.t.Error("a record was written in the other repository")
	}
	return res, stdout, stderr
}

func (f *storyTransitionFx) settings(text string) { f.put(f.w.Root+"/.claude/settings.json", text) }

const storyTransitionFires = `{"env":{"AI_DLC_AUTO_HANDOFF_MODE":"safe-seam"}}`

func storyTransitionLastLine(s string) string {
	s = strings.TrimSuffix(s, "\n")
	return s[strings.LastIndex(s, "\n")+1:]
}

// Must-not 9, 10, 14, 34
func TestStoryTransition(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("sub")}} {
		f := newStoryTransitionFx(t, opts...)
		f.settings(storyTransitionFires)
		f.held = "UNBLOCKED s3-1-2\n"
		res, out, errOut := f.run(StoryTransition, "s3-1-1", "odd.word", "Other_word", "dev-1", "--", "--open-item", "ask the operator", "--set", "note", "x", "Sprint Context")
		if res.Exit == 0 {
			t.Fatalf("a key the snapshot refuses was taken")
		}
		res, out, errOut = f.run(StoryTransition, "s3-1-1", "odd.word", "Other_word", "dev-1", "--", "--open-item", "ask the operator", "--open-item", "second")
		if res.Exit != 0 || storyTransitionLastLine(out) != StoryTransitionFire || res.Values["seam"] != "fire" || len(res.Findings) != 0 {
			t.Fatalf("%+v\n%s%s", res, out, errOut)
		}
		if !strings.Contains(out, "UNBLOCKED s3-1-2\n") || strings.Count(out, "3 op(s) written to ") != 1 {
			t.Errorf("the writer's own output did not come through, or not one update: %q", out)
		}
		snap := f.snap()
		if strings.Count(snap, "- 2030-01-02T03:04Z story s3-1-1 odd.word->Other_word (dev-1)\n") != 1 || !strings.Contains(snap, "- ask the operator\n") || !strings.Contains(snap, "- second\n") {
			t.Errorf("the snapshot:\n%s", snap)
		}
	}
}

// Must-not 9, 10
func TestStoryTransitionRefusedWrite(t *testing.T) {
	f := newStoryTransitionFx(t)
	f.settings(storyTransitionFires)
	had := f.snap()
	f.stamp = 1
	res, out, errOut := f.run(StoryTransition, "s3-1-1", "a", "b", "dev")
	if res.Exit != 1 || res.Values[record.SnapshotRefusedKey] != record.SnapshotRefusedStamp || strings.Contains(out, "SEAM-C") || !strings.Contains(errOut, "answered exit 1; no row written") {
		t.Errorf("a rule refused: %+v %q %q", res, out, errOut)
	}
	f.stamp = 0
	for name, args := range map[string][]string{
		"an op the writer cannot read": {"s3-1-1", "a", "b", "dev", "--", "--nonsense"},
		"the writer's help":            {"s3-1-1", "a", "b", "dev", "--", "--help"},
		"a token with a space":         {"s3-1-1", "a b", "b", "dev"},
		"too few":                      {"s3-1-1", "a", "b"},
	} {
		if res, out, _ := f.run(StoryTransition, args...); res.Exit != 2 || strings.Contains(out, "SEAM-C") {
			t.Errorf("%s: %+v %q", name, res, out)
		}
	}
	if f.snap() != had {
		t.Error("a refused call changed the snapshot")
	}
	if err := os.Remove(record.SnapshotPath(f.w)); err != nil {
		t.Fatal(err)
	}
	if res, _, errOut := f.run(StoryTransition, "s3-1-1", "a", "b", "dev"); res.Exit != 2 || !strings.Contains(errOut, "no snapshot at ") {
		t.Errorf("no snapshot: %+v %q", res, errOut)
	}
}

// Must-not 10
func TestStoryTransitionSeamAnswer(t *testing.T) {
	f := newStoryTransitionFx(t)
	ask := func(name, want string, more ...string) {
		t.Helper()
		res, out, errOut := f.run(StoryTransition, append([]string{"s3-1-1", "a", "b", "dev"}, more...)...)
		if res.Exit != 0 || want != "" && storyTransitionLastLine(out) != want || want == "" && (strings.Contains(out, "SEAM-C") || res.Values["seam"] != "") {
			t.Errorf("%s: %+v %q %q, want %q", name, res, out, errOut, want)
		}
	}
	off := "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='')"
	unread := "SEAM-C: CONTINUE settings file unreadable"
	f.c.SetEnv("AI_DLC_AUTO_HANDOFF_MODE", "safe-seam") // the process environment is not where the mode is read
	ask("no settings file", off)
	f.settings(storyTransitionFires)
	ask("fires", StoryTransitionFire)
	ask("not asked", "", "--no-seam")
	f.settings(`{"env":{"` + storyTransitionModeKey + `":"safe-seam","` + storyTransitionExcludedKey + `":"A,C"}}`)
	ask("C excluded", "SEAM-C: CONTINUE Seam C is in AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED")
	f.settings(storyTransitionFires + "}")
	ask("malformed", unread)
	f.settings(`{"z":"` + "\xff" + `",` + storyTransitionFires[1:])
	ask("not UTF-8", unread)
	f.settings(`{"z":"` + "\u00e9" + `",` + storyTransitionFires[1:])
	ask("outside ASCII", StoryTransitionFire)
	deep := func(n int) string {
		return `{"z":` + strings.Repeat(`{"a":`, n) + `1` + strings.Repeat(`}`, n) + `,` + storyTransitionFires[1:]
	}
	f.settings(deep(127))
	ask("128 levels", StoryTransitionFire)
	f.settings(deep(128))
	ask("129 levels", unread)
	p := f.w.Root + "/.claude/settings.json"
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
	ask("a directory", unread)
}

// dropped holds every git among cmds to dropping each name of base.GitVars. One whose arguments hold a word of others
// is a helper's of another package, with a list of its own: it must drop GIT_DIR.
func (f *storyTransitionFx) dropped(cmds []base.Cmd, others ...string) {
	f.t.Helper()
	gits := 0
	for _, cmd := range cmds {
		if cmd.Argv[0] != "git" || slices.Contains(cmd.Argv, "--absolute-git-dir") { // base.OwnGitDir asks what GIT_DIR names
			continue
		}
		gits++
		names := base.GitVars()
		if slices.ContainsFunc(others, func(word string) bool { return slices.Contains(cmd.Argv, word) }) {
			names = []string{"GIT_DIR"}
		}
		for _, name := range names {
			if !slices.Contains(cmd.Unset, name) {
				f.t.Errorf("%q keeps the caller's %s", cmd.Argv, name)
			}
		}
	}
	if gits == 0 {
		f.t.Error("the verb started no git")
	}
}

// The branch in the snapshot is the project's, whatever repository the caller's variables name.
func TestStoryTransitionInheritedGit(t *testing.T) {
	f := newStoryTransitionFx(t)
	res, _, errOut := f.under(StoryTransition, "1.1", "in-progress", "review", "dev", "--", "--gate-passed", "g1", "n1", "2026-12-25T00:00:00Z", "step-01.md")
	if res.Exit != 0 || !strings.Contains(f.snap(), "- branch: main\n") || strings.Contains(f.snap(), "elsewhere") {
		t.Errorf("%+v %q\n%s", res, errOut, f.snap())
	}
}

// storyTransitionStatus opens a status line of a view or a story file.
const storyTransitionStatus = "status" + ": "

// storyTransitionTree is a story worktree beside the project, its views behind its story file 1-1.
type storyTransitionTree struct {
	*storyTransitionFx
	wt, impl, plan, story string // absolute
	head                  string
}

// The states of a story to move: its project's own checkout is the story's worktree, or a linked one is.
var (
	storyTransitionOne               = basetest.Prepare(storyTransitionFirst)
	storyTransitionTwoTrees          = basetest.Prepare(storyTransitionBeside)
	storyTransitionTwoTreesInstalled = basetest.Prepare(storyTransitionBeside, basetest.Installed())
)

func storyTransitionBeside(m *basetest.Making) error {
	return errors.Join(storyTransitionFirst(m), sessionTestGits(m.World, []string{"worktree", "add", "-q", "--detach", m.Place("wt")}))
}

func storyTransitionFirst(m *basetest.Making) error {
	w := m.World
	if err := storyTransitionSnapshot(w); err != nil {
		return err
	}
	if err := storyTransitionSchema(w); err != nil {
		return err
	}
	dir, err := record.SprintStoriesDir(w, 3)
	if err != nil {
		return err
	}
	head := "---\n" + storyTransitionStatus + "review\n---\n\n# Story\n"
	files := map[string]string{"other": "x\n", dir + "/story-1-1-a.md": head, dir + "/story-1-10-b.md": head}
	for _, v := range record.SprintViews {
		files[strings.TrimPrefix(record.SprintViewPath(w.Root, v), w.Root+"/")] = "sprint: 3\n" + storyTransitionStatus + "in_progress\nstories:\n" +
			"  one:\n    " + storyTransitionStatus + "in-progress\n    file: story-1-1-a.md\n" +
			"  ten:\n    " + storyTransitionStatus + "in-progress\n    file: story-1-10-b.md\n"
	}
	return sessionTestCommit(w, "one", files)
}

// storyTransitionSchema writes the shipped schema of the sprint views into the project.
func storyTransitionSchema(w base.World) error {
	text, err := os.ReadFile("../../../../schemas/sprint-status.json")
	if err != nil {
		return err
	}
	at, _ := record.OursPath(w, "core/schemas/sprint-status.json") // the next question reads it
	return errors.Join(os.MkdirAll(filepath.Dir(at), 0o755), os.WriteFile(at, text, 0o644))
}

// newStoryTransitionTree is a project whose story has a linked worktree of its own.
func newStoryTransitionTree(t *testing.T, opts ...basetest.Option) *storyTransitionTree {
	t.Helper()
	return storyTransitionCopy(t, storyTransitionTwoTrees, opts...)
}

func storyTransitionCopy(t *testing.T, made *basetest.Prepared, opts ...basetest.Option) *storyTransitionTree {
	t.Helper()
	f := storyTransitionAlone(t)
	w, c, places := made.Copy(t, opts...)
	f.over(w, c)
	return f.tree(places)
}

// storyTransitionToChange is storyTransitionCopy for a test that changes the repository with git, and says why.
func storyTransitionToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange, opts ...basetest.Option) *storyTransitionTree {
	t.Helper()
	f := storyTransitionAlone(t)
	w, c, places := made.CopyToChange(t, why, opts...)
	f.over(w, c)
	return f.tree(places)
}

func (f *storyTransitionFx) tree(places basetest.Places) *storyTransitionTree {
	f.t.Helper()
	dir, err := record.SprintStoriesDir(f.w, 3)
	if err != nil {
		f.t.Fatal(err)
	}
	wt := f.w.Root
	if linked, there := places["wt"]; there {
		wt = linked
	}
	return &storyTransitionTree{storyTransitionFx: f, wt: wt,
		impl: record.SprintViewPath(wt, record.SprintImplementation), plan: record.SprintViewPath(wt, record.SprintPlanning),
		story: wt + "/" + dir + "/story-1-1-a.md", head: f.git(wt, "rev-parse", "HEAD")}
}

// in is the project with dir as the story's worktree.
func (f *storyTransitionTree) in(dir string) *storyTransitionTree {
	at := func(p string) string { return dir + strings.TrimPrefix(p, f.wt) }
	return &storyTransitionTree{storyTransitionFx: f.storyTransitionFx, wt: dir, impl: at(f.impl), plan: at(f.plan), story: at(f.story), head: f.head}
}

func (f *storyTransitionTree) sync(id string) (base.Result, string, string) {
	return f.run(StoryTransition, id, "in-progress", "review", "dev", "--worktree", f.wt)
}

// Must-not 11, 14
func TestStoryTransitionWorktree(t *testing.T) {
	for _, made := range []*basetest.Prepared{storyTransitionTwoTrees, storyTransitionTwoTreesInstalled} {
		f := storyTransitionToChange(t, made, basetest.OnlyThisTest)
		f.settings(storyTransitionFires)
		f.put(f.wt+"/other", "staged\n")
		f.git(f.wt, "add", "other")
		res, out, errOut := f.sync("s3-1-1")
		if res.Exit != 0 || storyTransitionLastLine(out) != StoryTransitionFire {
			t.Fatalf("%+v\n%s%s", res, out, errOut)
		}
		rel := func(p string) string { return strings.TrimPrefix(p, f.wt+"/") }
		if got := f.git(f.wt, "show", "--name-only", "--format=%s", "HEAD"); got != storyTransitionSyncSubject+"s3-1-1\n\n"+rel(f.impl)+"\n"+rel(f.plan) {
			t.Errorf("the commit: %q", got)
		}
		if f.git(f.wt, "rev-parse", "HEAD~1") != f.head || f.git(f.wt, "status", "--porcelain") != "M  other" {
			t.Errorf("more than one commit, or the staged file moved: %q", f.git(f.wt, "status", "--porcelain"))
		}
		for _, p := range []string{f.impl, f.plan} {
			if got := f.get(p); strings.Count(got, storyTransitionStatus+"review") != 1 || !strings.Contains(got, "one:\n    "+storyTransitionStatus+"review") {
				t.Errorf("%s moved another entry, or not this one:\n%s", p, got)
			}
		}
		// Nothing left to sync: no commit, and the row is written.
		head := f.git(f.wt, "rev-parse", "HEAD")
		if res, _, errOut := f.sync("1.1"); res.Exit != 0 || f.git(f.wt, "rev-parse", "HEAD") != head || !strings.Contains(f.snap(), "story 1.1 in-progress->review (dev)") {
			t.Errorf("no change: %+v %q", res, errOut)
		}
	}
}

// A caller whose GIT_DIR names another repository, or none, is refused with nothing written: no view, commit or
// snapshot row. The git directory of the worktree named, as a hook run in it exports it, changes nothing. Must-not 11
func TestStoryTransitionWorktreeInheritedGit(t *testing.T) {
	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.BetweenRuns)
	snap := f.snap()
	untouched := func(name, want string, res base.Result, errOut string) {
		t.Helper()
		if res.Exit != 2 || !strings.Contains(errOut, want) || !strings.Contains(errOut, "nothing written") {
			t.Errorf("%s: %+v %q", name, res, errOut)
		}
		if f.git(f.wt, "rev-parse", "HEAD") != f.head || f.git(f.wt, "status", "--porcelain") != "" || f.snap() != snap {
			t.Errorf("%s: something was written", name)
		}
	}
	res, _, errOut := f.under(StoryTransition, "1.1", "in-progress", "review", "dev", "--worktree", f.wt)
	untouched("another repository", "GIT_DIR names", res, errOut)
	f.inherit = []string{"GIT_DIR=" + f.w.Root + "/nowhere"}
	res, _, errOut = f.sync("1.1")
	f.inherit = nil
	untouched("no repository", "names no git repository", res, errOut)

	// With its own, no ref is read from elsewhere.
	stray := f.git(f.wt, "commit-tree", "-m", "stray", "HEAD^{tree}")
	f.inherit = []string{"GIT_DIR=" + f.git(f.wt, "rev-parse", "--absolute-git-dir"), "GIT_REFERENCE_BACKEND=" + basetest.Refs(t, f.w, f.w.Root+"/.git", stray)}
	n := len(f.cmds)
	res, _, errOut = f.sync("1.1")
	f.inherit = nil
	f.dropped(f.cmds[n:])
	if res.Exit != 0 || f.git(f.wt, "rev-parse", "HEAD~1") != f.head || f.git(f.wt, "status", "--porcelain") != "" {
		t.Errorf("its own: %+v %q", res, errOut)
	}
	if !strings.Contains(f.git(f.wt, "show", "HEAD:"+strings.TrimPrefix(f.impl, f.wt+"/")), storyTransitionStatus+"review") {
		t.Error("the view was not committed in the worktree named")
	}
}

// A relative --worktree is read from where the caller stands.
func TestStoryTransitionWorktreeRelative(t *testing.T) {
	f := newStoryTransitionTree(t, basetest.In("sub"))
	if err := os.Symlink(f.wt, f.w.Cwd+"/near"); err != nil {
		t.Fatal(err)
	}
	res, _, errOut := f.run(StoryTransition, "1.1", "in-progress", "review", "dev", "--worktree", "near")
	if res.Exit != 0 || f.git(f.wt, "rev-parse", "HEAD~1") != f.head {
		t.Errorf("%+v %q", res, errOut)
	}
}

// A story file whose name git could read as a pattern is refused, with a neighbour the pattern matches and without.
func TestStoryTransitionWorktreeStoryNameIsAPattern(t *testing.T) {
	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.OnlyThisTest)
	name := strings.TrimSuffix(f.story, "-a.md") + "-[x].md"
	f.git(f.wt, "mv", f.story, name)
	for _, p := range []string{f.impl, f.plan} {
		f.put(p, strings.Replace(f.get(p), "story-1-1-a.md", "\"story-1-1-[x].md\"", 1))
	}
	f.git(f.wt, "commit", "-q", "-am", "renamed")
	head, snap, impl, plan := f.git(f.wt, "rev-parse", "HEAD"), f.snap(), f.get(f.impl), f.get(f.plan)
	for i := 0; i < 2; i++ {
		res, _, errOut := f.sync("one")
		if res.Exit != 2 || !strings.Contains(errOut, "story-1-1-[x].md") || !strings.Contains(errOut, "nothing written") {
			t.Errorf("%+v %q", res, errOut)
		}
		if f.snap() != snap || f.get(f.impl) != impl || f.get(f.plan) != plan || f.git(f.wt, "rev-parse", "HEAD") != head {
			t.Error("something was written")
		}
		f.put(strings.TrimSuffix(f.story, "-a.md")+"-x.md", "a neighbour\n")
	}
	if res, _, errOut := f.sync("ten"); res.Exit != 0 {
		t.Errorf("the story beside it: %+v %q", res, errOut)
	}
}

// Must-not 11, 12
func TestStoryTransitionWorktreeLinks(t *testing.T) {
	link := func(f *storyTransitionTree, p, to string) {
		t.Helper()
		if err := os.Rename(p, to); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, p); err != nil {
			t.Fatal(err)
		}
		f.git(f.wt, "add", "-A")
		f.git(f.wt, "commit", "-q", "-m", "a link")
		f.head = f.git(f.wt, "rev-parse", "HEAD")
	}
	refused := func(name string, f *storyTransitionTree, at string) {
		t.Helper()
		snap, impl, plan, status := f.snap(), f.get(f.impl), f.get(f.plan), f.git(f.wt, "status", "--porcelain")
		res, out, errOut := f.sync("1.1")
		if res.Exit != 2 || !strings.Contains(errOut, at+" is a link or no regular file") || strings.Contains(out, "SEAM-C") {
			t.Errorf("%s: %+v %q %q", name, res, out, errOut)
		}
		if f.snap() != snap || f.get(f.impl) != impl || f.get(f.plan) != plan || f.git(f.wt, "status", "--porcelain") != status || f.git(f.wt, "rev-parse", "HEAD") != f.head {
			t.Errorf("%s: something was written", name)
		}
	}
	dir := func(p string) string { return p[:strings.LastIndex(p, "/")] }

	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.OnlyThisTest)
	link(f, f.story, dir(f.story)+"/real.md")
	refused("the story file", f, f.story)
	f.put(dir(f.story)+"/real.md", f.get(f.story)+"an edit\n")
	refused("the story file, its target edited", f, f.story)

	f = storyTransitionToChange(t, storyTransitionTwoTrees, basetest.OnlyThisTest)
	link(f, dir(f.story), f.wt+"/real")
	f.put(f.story, f.get(f.story)+"an edit\n")
	refused("the story file's directory", f, dir(f.story))

	for _, view := range record.SprintViews {
		f = storyTransitionToChange(t, storyTransitionTwoTrees, basetest.OnlyThisTest)
		p := record.SprintViewPath(f.wt, view)
		link(f, p, f.wt+"/real")
		refused("the "+view+" view", f, p)
	}
}

// storyTransitionBrokenFS fails one look and one write.
type storyTransitionBrokenFS struct {
	base.FS
	look, write string
}

func (b storyTransitionBrokenFS) Lstat(p string) (base.Info, error) {
	if p == b.look {
		return base.Info{}, errors.New("made to fail")
	}
	return b.FS.Lstat(p)
}

func (b storyTransitionBrokenFS) WriteFile(p string, data []byte, mode uint32) error {
	if p == b.write {
		return errors.New("made to fail")
	}
	return b.FS.WriteFile(p, data, mode)
}

// Must-not 11, 12
func TestStoryTransitionWorktreeNoRegularFile(t *testing.T) {
	refused := func(name string, f *storyTransitionTree, at string) {
		t.Helper()
		snap, impl, head := f.snap(), f.get(f.impl), f.git(f.wt, "rev-parse", "HEAD")
		res, out, errOut := f.sync("1.1")
		if res.Exit != 2 || !strings.Contains(errOut, ": "+at+" is a link or no regular file") || strings.Contains(out, "SEAM-C") {
			t.Errorf("%s: %+v %q %q", name, res, out, errOut)
		}
		if f.snap() != snap || f.get(f.impl) != impl || f.git(f.wt, "rev-parse", "HEAD") != head {
			t.Errorf("%s: something was written", name)
		}
	}
	// A directory where the planning view goes, committed, so git reports no change in it.
	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.OnlyThisTest)
	if err := os.Remove(f.plan); err != nil {
		t.Fatal(err)
	}
	f.put(f.plan+"/x", "x\n")
	f.git(f.wt, "add", "-A")
	f.git(f.wt, "commit", "-q", "-m", "a directory")
	refused("a view that is a directory", f, f.plan)

	// A directory on the way that cannot be looked at.
	f = newStoryTransitionTree(t)
	dir := filepath.Dir(f.plan)
	f.w.FS = storyTransitionBrokenFS{FS: f.w.FS, look: dir}
	refused("a part that cannot be looked at", f, dir)
}

// Must-not 11: a view that cannot be looked at is refused and named, with an edit in it or not; one that is not
// there, or that a plain file on the way rules out, is no view to sync.
func TestStoryTransitionWorktreeViewUnseen(t *testing.T) {
	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.BetweenRuns)
	f.put(f.plan, f.get(f.plan)+"# hand\n")
	snap, impl, had := f.snap(), f.get(f.impl), f.w.FS
	f.w.FS = storyTransitionBrokenFS{FS: had, look: f.plan}
	res, _, errOut := f.sync("1.1")
	if res.Exit != 2 || !strings.Contains(errOut, "the view "+f.plan+" cannot be looked at: made to fail; nothing written") {
		t.Errorf("%+v %q", res, errOut)
	}
	f.w.FS = had
	// The same with its directory closed, unless this user can look into it all the same.
	dir := filepath.Dir(f.plan)
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(f.plan); err != nil {
		if res, _, errOut := f.sync("1.1"); res.Exit != 2 || !strings.Contains(errOut, "the view "+f.plan+" cannot be looked at: ") {
			t.Errorf("a closed directory: %+v %q", res, errOut)
		}
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if f.snap() != snap || f.get(f.impl) != impl || f.git(f.wt, "rev-parse", "HEAD") != f.head {
		t.Error("something was written")
	}
	f.git(f.wt, "rm", "-q", "-f", f.plan)
	f.git(f.wt, "commit", "-q", "-m", "no planning view")
	if res, _, errOut := f.sync("1.1"); res.Exit != 0 {
		t.Errorf("a view that is not there: %+v %q", res, errOut)
	}
}

// Must-not 9, 11, 12
func TestStoryTransitionWorktreeRefusals(t *testing.T) {
	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.BetweenRuns)
	snap, impl, plan, story := f.snap(), f.get(f.impl), f.get(f.plan), f.get(f.story)
	refused := func(name, id, dir, want string) {
		t.Helper()
		res, out, errOut := f.run(StoryTransition, id, "in-progress", "review", "dev", "--worktree", dir)
		if res.Exit != 2 || !strings.Contains(errOut, want) || strings.Contains(out, "SEAM-C") {
			t.Errorf("%s: %+v %q %q, want %q", name, res, out, errOut, want)
		}
		if f.snap() != snap || f.git(f.wt, "rev-parse", "HEAD") != f.head {
			t.Errorf("%s: the snapshot or the worktree's commit moved", name)
		}
		if g := f.get(f.impl); g != impl && !strings.HasSuffix(g, "# hand\n") {
			t.Errorf("%s: the view was written: %q", name, g)
		}
	}
	refused("no such directory", "1.1", f.wt+"x", "not a directory")
	refused("no repository", "1.1", t.TempDir(), "is not a git worktree")
	refused("the git directory", "1.1", f.w.Root+"/.git", "is not a git worktree")
	refused("no such story", "1.2", f.wt, "matches no entry")
	refused("another sprint's story", "s4-1-1", f.wt, "is of sprint 4")

	lock := f.w.Root + "/.git/worktrees/wt/index.lock"
	f.put(lock, "")
	refused("the index lock", "1.1", f.wt, lock+" exists")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nowhere/at/all", lock); err != nil {
		t.Fatal(err)
	}
	refused("an index lock that is a link to nothing", "1.1", f.wt, lock+" exists")
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]string{"a changed view": f.impl, "a changed planning view": f.plan, "a changed story file": f.story} {
		had := f.get(p)
		f.put(p, had+"# hand\n")
		refused(name, "1.1", f.wt, "uncommitted or untracked change")
		f.git(f.wt, "add", "-A")
		refused(name+", staged", "1.1", f.wt, "uncommitted or untracked change")
		f.git(f.wt, "reset", "-q", "--hard")
	}
	// An untracked view, then one that git is told to ignore.
	f.git(f.wt, "rm", "-q", "--cached", strings.TrimPrefix(f.plan, f.wt+"/"))
	f.git(f.wt, "commit", "-q", "-m", "untracked")
	f.head = f.git(f.wt, "rev-parse", "HEAD")
	refused("an untracked view", "1.1", f.wt, "uncommitted or untracked change")
	f.put(f.w.Root+"/.git/info/exclude", record.OutputName+"/\n")
	refused("an ignored view", "1.1", f.wt, "uncommitted or untracked change")
	if f.get(f.plan) != plan || f.get(f.story) != story {
		t.Error("a file was written")
	}
	// The nearest case: tracked files under an ignored directory are taken.
	f.git(f.wt, "add", "-f", strings.TrimPrefix(f.plan, f.wt+"/"))
	f.git(f.wt, "commit", "-q", "-m", "tracked")
	if res, _, errOut := f.sync("1.1"); res.Exit != 0 || !strings.Contains(f.get(f.plan), storyTransitionStatus+"review") {
		t.Errorf("tracked under an ignored directory: %+v %q", res, errOut)
	}
}

// Must-not 11, 13
func TestStoryTransitionWorktreeFailures(t *testing.T) {
	failed := func(name, step, want string, f *storyTransitionTree) {
		t.Helper()
		snap := f.snap()
		res, out, errOut := f.sync("1.1")
		if res.Exit != 1 || res.Values["failed"] != step || !strings.Contains(errOut, want) || strings.Contains(out, "SEAM-C") {
			t.Errorf("%s: %+v %q %q", name, res, out, errOut)
		}
		view := strings.TrimPrefix(f.impl, f.wt+"/")
		if !strings.Contains(errOut, "git -C '"+f.wt+"' checkout -- "+view+" ") || f.snap() != snap || f.git(f.wt, "rev-parse", "HEAD") != f.head {
			t.Errorf("%s: a row or a commit was made, or the views are not named: %q", name, errOut)
		}
	}
	f := storyTransitionToChange(t, storyTransitionTwoTrees, basetest.OnlyThisTest)
	f.put(f.story, "# no status\n")
	f.git(f.wt, "commit", "-q", "-am", "no status")
	f.head = f.git(f.wt, "rev-parse", "HEAD")
	why := record.SprintDerive(f.w, []string{"--story", "one", "--root", f.wt}).Findings
	if len(why) == 0 {
		t.Fatal("the derive has no finding to print")
	}
	for _, finding := range why {
		failed("the derive's finding", "derive", base.FindingLine(finding)+"\n", f)
	}
	failed("the story file has no status", "derive", "no snapshot row written; it may have changed the views", f)

	// A derive that fails with no finding: what it printed is the cause.
	f = newStoryTransitionTree(t)
	f.w.FS = storyTransitionBrokenFS{FS: f.w.FS, write: f.impl}
	if got := record.SprintDerive(f.w, []string{"--story", "one", "--root", f.wt}); got.Exit == 0 || len(got.Findings) != 0 {
		t.Fatalf("the derive did not fail without a finding: %+v", got)
	}
	failed("the derive cannot write", "derive", "cannot write "+f.impl+": made to fail\n", f)

	f = newStoryTransitionTree(t)
	f.fail = func(argv []string) bool { return strings.Contains(strings.Join(argv, " "), " commit --only ") }
	failed("the commit", "commit", "the views are changed", f)
	f = newStoryTransitionTree(t)
	run := f.w.Run
	f.w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), " commit --only ") {
			return base.Out{Exit: -1, Err: errors.New("git was not started: no room")}
		}
		return run(c)
	}
	failed("the commit was not started", "commit", " was not run: git was not started: no room; no snapshot row written; the views are changed", f)

	// The snapshot refuses after the views were committed: the answer says the commit stands.
	f = newStoryTransitionTree(t)
	f.stamp = 1
	if res, _, errOut := f.sync("1.1"); res.Exit != 1 || !strings.Contains(errOut, "are synced and committed, and that stands") {
		t.Errorf("the snapshot refused: %+v %q", res, errOut)
	}
}

// storyTransitionBesideFS runs beside once, right after the write of one path.
type storyTransitionBesideFS struct {
	base.FS
	after  string
	beside func()
}

func (b storyTransitionBesideFS) WriteFile(p string, data []byte, mode uint32) error {
	err := b.FS.WriteFile(p, data, mode)
	if p == b.after {
		b.beside()
	}
	return err
}

// Another process writes while the verb runs. What it writes in a view is in no commit, stays on disk, and no command that
// would throw it away is printed. What it writes in another file changes nothing.
func TestStoryTransitionWorktreeWrittenBeside(t *testing.T) {
	const edit = "# another process\n"
	add := func(f *storyTransitionTree, p string) func() {
		return func() { f.put(p, f.get(p)+edit) }
	}
	afterStatus := func(f *storyTransitionTree, beside func()) {
		run, done := f.w.Run, false
		f.w.Run = func(c base.Cmd) base.Out {
			out := run(c)
			if !done && strings.Contains(strings.Join(c.Argv, " "), " status --porcelain ") && c.Dir == f.wt {
				done = true
				beside()
			}
			return out
		}
	}
	afterWrite := func(f *storyTransitionTree, p string, beside func()) {
		f.w.FS = storyTransitionBesideFS{FS: f.w.FS, after: p, beside: beside}
	}
	for _, c := range []struct {
		name, step string // step: the one that failed; "" when the call passes
		view       func(f *storyTransitionTree) string
		set        func(f *storyTransitionTree)
	}{
		{"a view, before the derive reads it", StoryTransitionFailedCommit, func(f *storyTransitionTree) string { return f.plan },
			func(f *storyTransitionTree) { afterStatus(f, add(f, f.plan)) }},
		{"a view, after the derive wrote it", StoryTransitionFailedCommit, func(f *storyTransitionTree) string { return f.impl },
			func(f *storyTransitionTree) { afterWrite(f, f.plan, add(f, f.impl)) }},
		{"a view the derive has nothing to write in", StoryTransitionFailedCommit, func(f *storyTransitionTree) string { return f.plan },
			func(f *storyTransitionTree) {
				if res, _, errOut := f.sync("1.1"); res.Exit != 0 {
					t.Fatalf("the first sync: %+v %q", res, errOut)
				}
				f.head = f.git(f.wt, "rev-parse", "HEAD")
				afterStatus(f, add(f, f.plan))
			}},
		{"a view the derive then does not write", StoryTransitionFailedDerive, func(f *storyTransitionTree) string { return f.plan },
			func(f *storyTransitionTree) { afterWrite(f, f.impl, add(f, f.plan)) }},
		{"a view, while a commit hook that then refuses runs", StoryTransitionFailedCommit, func(f *storyTransitionTree) string { return f.plan },
			func(f *storyTransitionTree) {
				run := f.w.Run
				f.w.Run = func(c base.Cmd) base.Out {
					if strings.Contains(strings.Join(c.Argv, " "), " commit --only ") {
						add(f, f.plan)()
						return base.Out{Exit: 1}
					}
					return run(c)
				}
			}},
		{"another file", "", func(f *storyTransitionTree) string { return f.wt + "/other" },
			func(f *storyTransitionTree) { afterStatus(f, add(f, f.wt+"/other")) }},
	} {
		f := storyTransitionCopy(t, storyTransitionOne)
		c.set(f)
		snap := f.snap()
		res, _, errOut := f.sync("1.1")
		p := c.view(f)
		rel := strings.TrimPrefix(p, f.wt+"/")
		if !strings.HasSuffix(f.get(p), edit) || strings.Contains(f.git(f.wt, "show", "HEAD:"+rel), edit) {
			t.Errorf("%s: the other process's text is not on disk, or is in the commit: %q", c.name, errOut)
		}
		if c.step == "" {
			if res.Exit != 0 || f.snap() == snap || f.git(f.wt, "rev-parse", "HEAD~1") != f.head {
				t.Errorf("%s: %+v %q", c.name, res, errOut)
			}
			continue
		}
		if res.Exit != 1 || res.Values["failed"] != c.step || f.snap() != snap || f.git(f.wt, "rev-parse", "HEAD") != f.head {
			t.Errorf("%s: %+v, or a row or a commit was made: %q", c.name, res, errOut)
		}
		if !strings.Contains(errOut, "something else wrote "+rel+" while this ran") || strings.Contains(errOut, "checkout") {
			t.Errorf("%s: the view is not named, or a command that undoes it is: %q", c.name, errOut)
		}
	}
}

// What the views hold, as they stand: one that is not there has no entry, and one that cannot be read is named.
func TestStoryTransitionHeld(t *testing.T) {
	for name, c := range map[string]struct {
		make func(p string) error
		has  bool
		want string // the entry, or what the error says after the view's path
	}{
		"no text":                   {func(p string) error { return os.WriteFile(p, []byte("a\x00\xff\n"), 0o644) }, true, "a\x00\xff\n"},
		"absent":                    {func(string) error { return nil }, false, ""},
		"a link that leads nowhere": {func(p string) error { return os.Symlink("nowhere", p) }, false, ""},
		"a directory":               {func(p string) error { return os.Mkdir(p, 0o755) }, false, "is a directory"},
		"unreadable": {func(p string) error {
			return errors.Join(os.WriteFile(p, nil, 0o644), os.Chmod(p, 0))
		}, false, "permission denied"},
	} {
		w, _ := basetest.World(t)
		var views []string
		for _, v := range record.SprintViews {
			p := record.SprintViewPath(w.Root, v)
			views = append(views, strings.TrimPrefix(p, w.Root+"/"))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		last := w.Root + "/" + views[1]
		if err := errors.Join(os.WriteFile(w.Root+"/"+views[0], []byte("first\n"), 0o644), c.make(last)); err != nil {
			t.Fatal(err)
		}
		held, err := storyTransitionHeld(w, w.Root, views)
		if !c.has && c.want != "" {
			if err == nil || !strings.HasPrefix(err.Error(), "the view "+last+" cannot be read: ") || !strings.HasSuffix(err.Error(), c.want) {
				t.Errorf("%s: %q %v", name, held, err)
			}
		} else if got, has := held[views[1]]; err != nil || has != c.has || got != c.want || held[views[0]] != "first\n" {
			t.Errorf("%s: %q %v", name, held, err)
		}
		// Only what was asked for is read.
		if held, err = storyTransitionHeld(w, w.Root, views[:1]); err != nil || len(held) != 1 || held[views[0]] != "first\n" {
			t.Errorf("%s, the first alone: %q %v", name, held, err)
		}
	}
}

// view puts the schema, one story file and an implementation view of one entry into the project itself.
func (f *storyTransitionFx) view(sprint int, key, file string) (view, text string) {
	f.t.Helper()
	if err := storyTransitionSchema(f.w); err != nil {
		f.t.Fatal(err)
	}
	dir, err := record.SprintStoriesDir(f.w, sprint)
	if err != nil {
		f.t.Fatal(err)
	}
	f.put(f.w.Root+"/"+dir+"/"+file, "# Story\n")
	view = record.SprintViewPath(f.w.Root, record.SprintImplementation)
	text = fmt.Sprintf("sprint: %d\nstories:\n  %s:\n    file: %s\n", sprint, key, file)
	f.put(view, text)
	return view, text
}

// Without --worktree an id is still one the project's implementation view holds, and a view that cannot be read
// answers for none until it is mended.
func TestStoryTransitionUnknownID(t *testing.T) {
	f := newStoryTransitionFx(t)
	view, text := f.view(8, "story-8-1", "story-1-greet.md")
	had := f.snap()
	refused := func(id, want string) {
		t.Helper()
		res, out, errOut := f.run(StoryTransition, id, "a", "b", "dev")
		if res.Exit != 2 || !strings.Contains(errOut, want) || !strings.Contains(errOut, view) || !strings.Contains(errOut, "nothing written") || strings.Contains(out, "SEAM-C") || f.snap() != had {
			t.Errorf("%s: %+v %q %q, want %q", id, res, out, errOut, want)
		}
	}
	refused("8-1", "story '8-1' matches no entry")
	refused("s7-1", "is of sprint 7")
	f.put(view, "sprint: 8\nstories:\n  - story-8-1\n")
	refused("s8-1", "cannot be read")
	refused("story-8-1", "Mend that file")
	// A key whose story file is nowhere is in the view; an id its file's name would give is not.
	f.put(view, text+"  story-8-9:\n    file: story-9-gone.md\n")
	refused("s8-9", "matches no entry")
	if res, out, errOut := f.run(StoryTransition, "story-8-9", "a", "b", "dev"); res.Exit != 0 || !strings.Contains(f.snap(), "Z story story-8-9 a->b (dev)\n") {
		t.Errorf("a key with no file: %+v %q %q", res, out, errOut)
	}
	had = f.snap()
	f.put(view, text)
	for _, id := range []string{"s8-1", "story-8-1"} {
		if res, out, errOut := f.run(StoryTransition, id, "a", "b", "dev"); res.Exit != 0 || !strings.Contains(f.snap(), "Z story "+id+" a->b (dev)\n") {
			t.Errorf("%s: %+v %q %q", id, res, out, errOut)
		}
	}
}
