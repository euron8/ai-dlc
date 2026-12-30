package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// heldTree is a project with one commit, a sprint of two stories and, for the first, a branch in a worktree of its
// own with a lead record. story-1-1 is the predecessor (2 of 2 rows); story-1-2 waits on it.
type heldTree struct {
	*heldWorld
	branch, tree, record, dispatch string
}

const (
	heldBranch11 = "dev/sprint-7/story-1-1"
	heldReport   = "out/report" + ".md"
)

const heldBranch21 = "dev/sprint-7/story-2-1"

var (
	heldTwoStories = []heldTestStory{{key: "one", status: heldReady, index: "1-1"}, {key: "two", status: heldReady, index: "1-2"}}
	heldOne        = heldPrepared(false, heldBranch11, "s7-1-1")
	heldReported   = heldPrepared(true, heldBranch11, "s7-1-1")
	heldTwo        = heldPrepared(false, heldBranch11, "s7-1-1", heldBranch21, "s7-2-1")
	heldTwoReports = heldPrepared(true, heldBranch11, "s7-1-1", heldBranch21, "s7-2-1")
)

// heldPrepared is the project of a heldTree with a worktree for each branch, given with its name; reported says that each branch
// has its report committed. The records and the snapshot, which name the project's place, are the copy's.
func heldPrepared(reported bool, branches ...string) *basetest.Prepared {
	return basetest.Prepare(func(k *basetest.Making) error {
		m := making{w: k.World}
		schema, err := heldSchema()
		if err != nil {
			return err
		}
		to, _ := base.InLayout(m.w.Layout, heldSchemaPath)
		m.files(m.w.Root, to, string(schema))
		m.commit(heldSprint(heldTwoStories...)...)
		for i := 0; i < len(branches); i += 2 {
			dir := heldWorktreeAt(m.w.Root, branches[i+1])
			m.git(m.w.Root, "worktree", "add", "-q", "-b", branches[i], dir)
			if reported {
				m.files(dir, heldReport, "done\n")
				m.git(dir, "add", "-A")
				m.git(dir, "commit", "-q", "-m", "work")
			}
		}
		return m.err
	})
}

func heldWorktreeAt(root, name string) string { return filepath.Join(root, ".git", "wt-"+name) }

func heldCopy(t *testing.T, made *basetest.Prepared) *heldTree {
	t.Helper()
	w, c, _ := made.Copy(t)
	return heldOver(t, w, c)
}

func heldToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange) *heldTree {
	t.Helper()
	w, c, _ := made.CopyToChange(t, why)
	return heldOver(t, w, c)
}

// heldOver is the bed over a copy of a project that heldPrepared made.
func heldOver(t *testing.T, w base.World, c *basetest.Control) *heldTree {
	t.Helper()
	c.SetNow(heldTime())
	x := &heldTree{heldWorld: &heldWorld{t: t, w: w, c: c}, branch: heldBranch11, dispatch: testTip(t, w.Root, "")}
	x.tree, x.record = x.recorded("s7-1-1"), ".git/ai-dlc/stories/s7-1-1"
	x.hold(heldBranch11)
	return x
}

func heldTreeIn(h *heldWorld) *heldTree {
	x := &heldTree{heldWorld: h, branch: heldBranch11}
	x.sprint(heldTwoStories...)
	x.git("", "add", "-A")
	x.git("", "commit", "-q", "-m", "base")
	x.dispatch = testTip(x.t, x.w.Root, "")
	x.tree = x.predecessor(x.branch, "s7-1-1")
	x.record = ".git/ai-dlc/stories/s7-1-1"
	x.hold(heldBranch11)
	return x
}

// predecessor makes a branch in a worktree of its own and its lead record.
func (x *heldTree) predecessor(branch, name string) string {
	x.t.Helper()
	x.git("", "worktree", "add", "-q", "-b", branch, heldWorktreeAt(x.w.Root, name), x.dispatch)
	return x.recorded(name)
}

// recorded writes the lead record of a branch's worktree.
func (x *heldTree) recorded(name string) string {
	x.t.Helper()
	dir := heldWorktreeAt(x.w.Root, name)
	x.put(".git/ai-dlc/stories/"+name, "dispatch: "+x.dispatch+"\nworktree: "+dir+"\ndeliverable: "+dir+"/"+heldReport+"\n")
	return dir
}

// hold writes the snapshot: story-1-1 in flight, story-1-2 held until action.
func (x *heldTree) hold(action string) {
	x.snapshot(heldText(heldImplStep, []string{fmt.Sprintf("- held: 1.2 until %s since %d", action, heldNow)}, "dev story 1.1 | -"))
}

func (x *heldTree) commit(dir, file, text string) {
	x.t.Helper()
	x.put(dir+"/"+file, text)
	x.git(dir, "add", "-A")
	x.git(dir, "commit", "-q", "-m", "work")
}

func heldRuns(base string, action string) []string {
	return []string{"  run: " + HeldProgram + " " + HeldDispatchVerb + " s7-1-2 " + base,
		"  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + " --close-item 'held: 1.2 until " + action + " since '"}
}

func (x *heldTree) unblocked(base string) {
	x.t.Helper()
	x.want(1, append(append([]string{"UNBLOCKED two (1.2) " + heldBranch11}, heldRuns(base, heldBranch11)...), heldPendingEdges)...)
}

func TestHeldStoriesAccount(t *testing.T) {
	basetest.Beside(t)
	since := fmt.Sprint(heldNow)
	x := newHeld(t)
	x.sprint(heldTestStory{key: "a", status: heldReady, index: "1-1"}, heldTestStory{key: "b", status: "done", index: "1-2"},
		heldTestStory{key: "c", status: "draft", index: "1-3"}, heldTestStory{key: "d", status: heldReady, file: "elsewhere/d" + ".md"})
	x.snapshot(heldText(heldImplStep, nil))
	x.want(1, "UNACCOUNTED d (-)", "UNACCOUNTED a (1.1)", "UNACCOUNTED c (1.3)", heldPendingEdges)

	// Each of the three ways a story is accounted for, and the same ones just missed.
	x.put(".git/ai-dlc/stories/s7-1-1", "dispatch: x\n")
	x.snapshot(heldText(heldImplStep, []string{"- held: c until the probe since " + since}, "qa | out/d/r"))
	x.want(0, heldPendingEdges)
	x.put(".git/ai-dlc/stories/s7-1-10", "dispatch: x\n")
	if err := os.Remove(x.abs(".git/ai-dlc/stories/s7-1-1")); err != nil {
		t.Fatal(err)
	}
	x.snapshot(heldText(heldImplStep, []string{"- held: s6-1-3 until the probe since " + since}, "qa | dd"))
	x.want(1, "MALFORMED-HOLD - held: s6-1-3 until the probe since "+since, "UNACCOUNTED d (-)", "UNACCOUNTED a (1.1)", "UNACCOUNTED c (1.3)", heldPendingEdges)

	// Another step owes no account, and a draft story is not before dispatch there; the other findings stand.
	x.snapshot(heldText("retro"+".md", []string{"- held: c until x since " + since, "- held: b until x since " + since, "- held: a until x since " + fmt.Sprint(heldNow-4*3600-1), "- held: a"}))
	stale := func(id string) string {
		return "  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + " --close-item 'held: " + id + " until x since '"
	}
	x.want(1, "MALFORMED-HOLD - held: a", "STALE-HOLD c (1.3)", stale("c"), "STALE-HOLD b (1.2)", stale("b"), "AGED-HOLD a (1.1) 4h", heldPendingEdges)
	x.snapshot(heldText("retro"+".md", []string{"- held: a until x since " + fmt.Sprint(heldNow-4*3600)}))
	x.want(0, heldPendingEdges)
	x.c.SetEnv("AI_DLC_HOLD_MAX_HOURS", "3")
	x.want(1, "AGED-HOLD a (1.1) 4h", heldPendingEdges)

	x.sprint()
	x.snapshot(heldText(heldImplStep, nil))
	x.want(0, heldPendingEdges)

	x.sprint(heldTestStory{key: "a", status: `"` + heldReady + "\u00a0\"", index: "1-1"})
	if exit, out, said := x.run(HeldStoriesVerb); exit != 2 || out != "" || !strings.Contains(said, "outside ASCII") {
		t.Errorf("a status beside a no-break space: exit %d %q %q", exit, out, said)
	}
	x.sprint(heldTestStory{key: "a", status: `"` + heldDraft + "\u200b\"", index: "1-1"})
	if exit, out, said := x.run(HeldStoriesVerb); exit != 2 || out != "" || !strings.Contains(said, "outside ASCII") {
		t.Errorf("a draft beside a character of no width: exit %d %q %q", exit, out, said)
	}
	x.sprint()
	x.snapshot(heldText(heldImplStep+"\u00a0", nil))
	if exit, out, said := x.run(HeldStoriesVerb); exit != 2 || out != "" || !strings.Contains(said, "a step file line") {
		t.Errorf("a step beside a no-break space: exit %d %q %q", exit, out, said)
	}
}

func TestHeldStoriesNotEvaluated(t *testing.T) {
	basetest.Beside(t)
	x := newHeld(t, basetest.In("sub"))
	x.sprint(heldTestStory{key: "a", status: "done", index: "1-1"})
	for _, verb := range []string{HeldStoriesVerb, HeldPopulationVerb} {
		x.refused(verb, "no snapshot at")
	}
	x.snapshot(heldText(heldImplStep, nil))
	x.want(0, heldPendingEdges)
	pending := record.DecPendingPaths(x.w)
	x.refused(HeldPopulationVerb, "no escalations file at "+pending[0])
	x.put(pending[0], "# Pending\n")
	if exit, out, _ := x.run(HeldPopulationVerb); exit != 0 || out != "RESULT held=0 unruled=0 malformed=0\n" {
		t.Fatalf("exit %d %q", exit, out)
	}
	for _, verb := range []string{HeldStoriesVerb, HeldPopulationVerb} {
		for _, args := range [][]string{{"x"}, {"--snapshot"}, {"--snapshot", ""}, {"--snapshot", "a", "b"}, {"--root", x.w.Root}, {"--snapshot=x"}, {"--gate-population"}} {
			x.refused(verb, "usage: "+verb+" [--snapshot <path>]", args...)
		}
		// A relative path is taken from where the caller stands.
		x.put("other", "## Open Items\n")
		x.refused(verb, "no snapshot at other", "--snapshot", "other")
		if exit, _, errOut := x.run(verb, "--snapshot", "../other"); exit != 0 {
			t.Fatalf("%s ../other: exit %d %s", verb, exit, errOut)
		}
		x.refused(verb, "no snapshot at ..", "--snapshot", "..")
		for text, part := range map[string]string{"# x\n": "no '## Open Items' section in", "## Open Items\n```\n": "an unclosed code fence in", "## Open Items\n\x00\n": "bytes that are not text", "## Open Items\n\xff\n": "bytes that are not text"} {
			x.put("sub/bad", text)
			x.refused(verb, part, "--snapshot", "bad")
		}
	}
	x.c.SetEnv("AI_DLC_HOLD_MAX_HOURS", "4h")
	x.refused(HeldStoriesVerb, "AI_DLC_HOLD_MAX_HOURS '4h' is not a whole number of hours")
	x.c.SetEnv("AI_DLC_HOLD_MAX_HOURS", "")
	x.put(pending[1]+"/x", "")
	x.refused(HeldPopulationVerb, "no escalations file at "+pending[1])
	if err := os.Remove(x.abs(heldViewPath)); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{HeldStoriesVerb, HeldPopulationVerb} {
		x.refused(verb, "the stories of the sprint cannot be listed")
	}
}

// heldNoRead answers one path with an error that is not "not there".
type heldNoRead struct {
	base.FS
	path string
	seen bool // it can be looked at, not read
}

func (f heldNoRead) ReadFile(p string) ([]byte, error) {
	if strings.HasSuffix(p, f.path) {
		return nil, os.ErrPermission
	}
	return f.FS.ReadFile(p)
}

func (f heldNoRead) Stat(p string) (base.Info, error) {
	if !f.seen && strings.HasSuffix(p, f.path) {
		return base.Info{}, os.ErrPermission
	}
	return f.FS.Stat(p)
}

func TestHeldUnreadableIsNotAbsent(t *testing.T) {
	basetest.Beside(t)
	x := heldCopy(t, heldReported)
	pending := record.DecPendingPaths(x.w)
	x.put(pending[0], "# Pending\n")
	x.put(pending[1], "# Archive\n")
	disk := x.w.FS
	for _, c := range []struct{ verb, path string }{
		{HeldStoriesVerb, record.SnapshotPath(x.w)}, {HeldStoriesVerb, "story-1-1-x" + ".md"}, {HeldStoriesVerb, "/s7-1-1"}, {HeldStoriesVerb, x.w.Root + "/.git"}, {HeldStoriesVerb, "/wt-s7-1-1"},
		{HeldPopulationVerb, record.SnapshotPath(x.w)}, {HeldPopulationVerb, pending[0]}, {HeldPopulationVerb, pending[1]},
	} {
		x.w.FS = heldNoRead{FS: disk, path: c.path}
		x.refused(c.verb, "permission denied")
	}
	for verb, path := range map[string]string{HeldStoriesVerb: "story-1-1-x" + ".md", HeldPopulationVerb: pending[1]} {
		x.w.FS = heldNoRead{FS: disk, path: path, seen: true}
		x.refused(verb, "permission denied")
	}
	x.w.FS = disk
	if exit, _, errOut := x.run(HeldPopulationVerb); exit != 0 {
		t.Fatalf("the same tree, all of it readable: exit %d %s", exit, errOut)
	}
}

func TestHeldStoriesMet(t *testing.T) {
	basetest.Beside(t)
	x := heldToChange(t, heldOne, basetest.BetweenRuns)
	// No commit past the dispatch: the predecessor is at work, and nothing is said.
	x.want(0, heldPendingEdges)
	// Work, and a report that is only on disk.
	x.commit(x.tree, "code", "x")
	x.put(x.tree+"/"+heldReport, "done\n")
	x.want(0, "PENDING two (1.2) "+heldBranch11+" "+heldNotCommitted(heldReport, true), heldPendingEdges)
	// An empty report at the tip is none.
	x.commit(x.tree, heldReport, "")
	x.want(0, "PENDING two (1.2) "+heldBranch11+" "+heldNotCommitted(heldReport, true), heldPendingEdges)
	x.commit(x.tree, heldReport, "done\n")
	x.unblocked(heldBranch11)
	// An untracked file changes nothing; a tracked change does.
	x.put(x.tree+"/untracked", "x")
	x.unblocked(heldBranch11)
	x.put(x.tree+"/code", "y")
	x.want(0, heldPendingEdges)
	x.git(x.tree, "checkout", "-q", "--", "code")
	x.unblocked(heldBranch11)
	// A free text hold beside it keeps the story held.
	since := fmt.Sprint(heldNow)
	x.snapshot(heldText(heldImplStep, []string{"- held: 1.2 until " + heldBranch11 + " since " + since, "- held: two until the probe since " + since}, "dev story 1.1 | -"))
	x.want(0, heldPendingEdges)
	x.hold(heldBranch11)
	// The worktree is gone, the branch is not.
	x.git("", "worktree", "remove", "--force", x.tree)
	x.unblocked(heldBranch11)
	// The branch is gone: only a report merged into the project's own checkout counts.
	tip := testTip(t, x.w.Root, heldBranch11)
	x.git("", "branch", "-q", "-D", heldBranch11)
	x.want(1, "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" the branch is gone and "+heldReport+" is not in the lead checkout HEAD", heldPendingEdges)
	x.git("", "merge", "-q", "--ff-only", tip)
	x.unblocked("main")
	x.git("", "checkout", "-q", "-b", "it's;here")
	x.unblocked(`'it'\''s;here'`)
	x.git("", "checkout", "-q", "--detach")
	x.unblocked(tip)
}

func TestHeldStoriesTipHasNoWorktreeAndNoReport(t *testing.T) {
	basetest.Beside(t)
	x := heldToChange(t, heldOne, basetest.OnlyThisTest)
	x.commit(x.tree, "code", "x")
	x.git("", "worktree", "remove", x.tree)
	x.want(0, "PENDING two (1.2) "+heldBranch11+" "+heldNotCommitted(heldReport, false), heldPendingEdges)
}

// A deliverable that is a directory at the tip is no report.
func TestHeldStoriesReportIsAFile(t *testing.T) {
	basetest.Beside(t)
	x := heldToChange(t, heldOne, basetest.BetweenRuns)
	x.commit(x.tree, heldReport+"/inner", "x")
	x.want(1, "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" "+heldReport+" is no file at the branch tip, so it is no report", heldPendingEdges)
	// Nor is one in the project's own checkout, once the branch is gone.
	tip := testTip(t, x.w.Root, heldBranch11)
	x.git("", "worktree", "remove", "--force", x.tree)
	x.git("", "branch", "-q", "-D", heldBranch11)
	x.git("", "merge", "-q", "--ff-only", tip)
	x.want(1, "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" the branch is gone and "+heldReport+" is no file in the lead checkout HEAD, so it is no report", heldPendingEdges)
}

func TestHeldStoriesRecordDoesNotSay(t *testing.T) {
	basetest.Beside(t)
	x := heldCopy(t, heldReported)
	path := x.w.Root + "/" + x.record
	good := "dispatch: " + x.dispatch + "\nworktree: " + x.tree + "\ndeliverable: " + x.tree + "/" + heldReport + "\n"
	for _, c := range []struct{ text, why string }{
		{"dispatch: " + x.dispatch + "\nworktree: " + x.tree + "\n", "the dispatch record " + path + " carries no deliverable: line; " + HeldRemedy},
		{"dispatch: " + x.dispatch + "\ndeliverable: /a/b\n", "the dispatch record " + path + " deliverable: line (/a/b) is not below its worktree: line (none); " + HeldRemedy},
		{strings.Replace(good, "dispatch: ", "was: ", 1), "the dispatch record " + path + " carries no dispatch: line"},
		{strings.Replace(good, x.dispatch, "HEAD~0", 1), "the dispatch record " + path + " dispatch: line (HEAD~0) names no commit here"},
		{strings.Replace(good, x.dispatch, "--all", 1), "the dispatch record " + path + " dispatch: line (--all) names no commit here"},
		{strings.Replace(good, x.dispatch, strings.Repeat("ab", 20), 1), "the dispatch record " + path + " dispatch: line (" + strings.Repeat("ab", 20) + ") names no commit here"},
	} {
		x.put(x.record, c.text)
		x.want(1, "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" "+c.why, heldPendingEdges)
	}
	x.put(x.record, good+"worktree: /elsewhere\n")
	x.unblocked(heldBranch11)
	x.put(x.record, good+"\x00\n")
	x.refused(HeldStoriesVerb, "the lead record "+path+": ")
	x.put(x.record, good)
	// A predecessor a row names was dispatched, so its missing record is said; one no row names is only not met.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	x.want(1, "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" no dispatch record at "+path, heldPendingEdges)
	x.snapshot(heldText("retro"+".md", []string{"- held: 1.2 until " + heldBranch11 + " since " + fmt.Sprint(heldNow)}))
	x.want(0, heldPendingEdges)
}

func TestHeldStoriesBranchStoredInOtherLetters(t *testing.T) {
	basetest.Beside(t)
	x := heldToChange(t, heldReported, basetest.OnlyThisTest)
	x.git("", "worktree", "remove", x.tree)
	x.git("", "branch", "-q", "-m", heldBranch11, "aside")
	x.git("", "branch", "-q", "-m", "aside", "dev/sprint-7/Story-1-1")
	out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"git", "rev-parse", "-q", "--verify", "refs/heads/" + heldBranch11}})
	if out.Exit != 0 {
		t.Skip("on this disk a name opens by its stored name alone")
	}
	x.want(1, "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" the branch is stored under a name of other letter case", heldPendingEdges)
}

func TestHeldStoriesTwoBranches(t *testing.T) {
	basetest.Beside(t)
	x, second := heldToChange(t, heldTwo, basetest.BetweenRuns), heldBranch21
	tree2 := x.recorded("s7-2-1")
	x.commit(x.tree, heldReport, "one\n")
	x.hold(heldBranch11 + ", " + second)
	// One of the two is not met.
	x.want(0, heldPendingEdges)
	x.commit(tree2, heldReport, "two\n")
	x.want(1, "NEEDS-MERGE two (1.2) "+heldBranch11+","+second, heldPendingEdges)
	x.git(tree2, "merge", "-q", "-X", "ours", "--no-edit", heldBranch11)
	x.want(1, append(append([]string{"UNBLOCKED two (1.2) " + heldBranch11 + "," + second}, heldRuns(second, heldBranch11+", "+second)...), heldPendingEdges)...)
	// Two content holds of one story: two close commands, in order.
	since := fmt.Sprint(heldNow)
	x.snapshot(heldText(heldImplStep, []string{"- held: 1.2 until " + second + "  since " + since, "- held: two until " + heldBranch11 + " since " + since}, "dev story 1.1 | -"))
	runs := append(heldRuns(second, second+" "), strings.Replace(heldRuns("", heldBranch11)[1], "1.2", "two", 1))
	x.want(1, append(append([]string{"UNBLOCKED two (1.2) " + second + "," + heldBranch11}, runs...), heldPendingEdges)...)
}

func TestHeldStoriesNoGit(t *testing.T) {
	basetest.Beside(t)
	x := newHeld(t)
	x.sprint(heldTestStory{key: "one", status: heldReady, index: "1-1"}, heldTestStory{key: "two", status: heldReady, index: "1-2"})
	x.snapshot(heldText(heldImplStep, []string{"- held: 1.2 until " + heldBranch11 + " since " + fmt.Sprint(heldNow)}))
	if err := os.RemoveAll(x.abs(".git")); err != nil {
		t.Fatal(err)
	}
	x.want(1, "UNACCOUNTED one (1.1)", "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" "+x.w.Root+" is not a git checkout", heldPendingEdges)
}

// A story whose file is outside any sprint directory has no dispatch name of its own; one whose file gives no
// index has none at all, and then no command is printed.
func TestHeldStoriesDispatchName(t *testing.T) {
	basetest.Beside(t)
	x := heldCopy(t, heldReported)
	x.sprint(heldTestStory{key: "one", status: heldReady, index: "1-1"}, heldTestStory{key: "two", status: heldReady, file: "elsewhere/story-1-2-x" + ".md"})
	x.unblocked(heldBranch11)
	x.sprint(heldTestStory{key: "one", status: heldReady, index: "1-1"}, heldTestStory{key: "two", status: heldReady, file: "elsewhere/x" + ".md"})
	x.snapshot(heldText(heldImplStep, []string{"- held: two until " + heldBranch11 + " since " + fmt.Sprint(heldNow)}, "dev story 1.1 | -"))
	x.want(1, "UNBLOCKED two (-) "+heldBranch11, heldPendingEdges)
}

func TestHeldStoriesEdges(t *testing.T) {
	basetest.Beside(t)
	x := newHeld(t)
	since := fmt.Sprint(heldNow)
	x.sprint(heldTestStory{key: "one", status: "done", index: "1-1"}, heldTestStory{key: "two", status: "done", index: "1-2"},
		heldTestStory{key: "three", status: heldReady, index: "1-3", tip: "1.1, two"}, heldTestStory{key: "four", status: heldReady, index: "1-4"})
	held := func(action string) string { return "- held: three until " + action + " since " + since }
	b1, b2 := heldBranch11, "dev/sprint-7/story-1-2"
	open := func(b string) string {
		return "  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + " --open-item 'held: three until " + b + " since " + since + "'"
	}
	x.put("other"+".md", heldText(heldImplStep, []string{held("the probe")}, "dev four | -"))
	if _, out, _ := x.run(HeldStoriesVerb, "--snapshot", x.abs("other"+".md")); !strings.Contains(out, record.SnapshotUpdateVerb+" --snapshot "+heldWord(x.abs("other"+".md"))+" --open-item 'held: three until "+b1) {
		t.Errorf("the open command does not name the judged file:\n%s", out)
	}
	x.snapshot(heldText(heldImplStep, []string{held("the probe")}, "dev four | -"))
	x.want(1, "MISSING-HOLD three one", open(b1), "MISSING-HOLD three two", open(b2))
	// The command of the second edge is the second edge's.
	x.snapshot(heldText(heldImplStep, []string{held("the probe"), held(b1)}, "dev four | -"))
	x.want(1, "MISSING-HOLD three two", open(b2))
	x.snapshot(heldText(heldImplStep, []string{held("the probe"), held(b1), held(b2)}, "dev four | -"))
	x.want(0)
	x.snapshot(heldText(heldImplStep, []string{held("the probe")}, "dev four | -", "dev | story-1-3-x"))
	x.want(0)
	x.put(".git/ai-dlc/stories/s7-1-3", "dispatch: x\n")
	x.snapshot(heldText(heldImplStep, []string{held("the probe")}, "dev four | -"))
	x.want(0)
	if err := os.Remove(x.abs(".git/ai-dlc/stories/s7-1-3")); err != nil {
		t.Fatal(err)
	}
	// A branch no edge gives: another sprint's, and a story that declares none.
	other := "dev/sprint-6/story-1-1"
	closes := func(id, b string) string {
		return "  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + " --close-item 'held: " + id + " until " + b + " since '"
	}
	x.snapshot(heldText("retro"+".md", []string{held("the probe"), held(other), "- held: 1.4 until " + b1 + " since " + since, "- held: four until x since " + since}))
	x.want(1, "UNDECLARED-HOLD three "+other, closes("three", other), "UNDECLARED-HOLD four "+b1, closes("1.4", b1))

	x.sprint(heldTestStory{key: "one", status: "done", index: "1-1"}, heldTestStory{key: "three", status: heldReady, index: "1-3", tip: "nobody"})
	x.snapshot(heldText(heldImplStep, []string{held("the probe")}))
	x.want(1, "EDGE-INVALID three: needs_tip names 'nobody', which resolves to no story of the sprint")
}

// The printed close command, run as a shell reads it, closes the hold it stands under and no other.
func TestHeldCloseCommandWorks(t *testing.T) {
	for _, verb := range []string{"snapshot-conservation", "artifact-budget"} {
		basetest.Stub(t, "check "+verb, func(base.World, []string) base.Result {
			return base.Result{Values: map[string]string{"tokens": "1", "budget": "2", "ceiling": "3", "bytes_per_token": "4"}}
		})
	}
	x := heldCopy(t, heldReported)
	since := fmt.Sprint(heldNow)
	keep := "- held: 1.1 until " + heldBranch11 + " lands since " + since
	hold := "- held: 1.2 until " + heldBranch11 + "  since "
	for _, c := range []struct {
		name  string
		items []string
		runs  int
		none  bool // the hold stays and a line says that no command closes it
	}{
		{"one hold", []string{hold + since, keep}, 1, false},
		{"two that differ in the epoch", []string{hold + since, hold + fmt.Sprint(heldNow-1), keep}, 2, false},
		{"a note that quotes the hold with another epoch", []string{hold + since, "- note: was `" + hold[2:] + "5`", keep}, 1, false},
		{"a note that quotes the whole hold", []string{"- note: was `" + hold[2:] + since + "`", hold + since, keep}, 1, false},
		{"a note that quotes the whole line, one hold", []string{"- note: the line `" + hold + since + "` waits", hold + since}, 1, false},
		{"a heading in a code fence with a byte that no argument may carry, before the hold", []string{"```", "## Ex\x1fy", "```", hold + since, keep}, 0, true},
		{"the same hold twice", []string{hold + since, keep, hold + since}, 0, true},
		{"the same line in a code fence", []string{hold + since, keep, "```", hold + since, "```"}, 0, true},
		{"a note, then a heading in a code fence, before the hold", []string{"- note: was " + hold[2:] + "5", "```", "## Example", "```", hold + since, keep}, 1, false},
		{"that, and the hold twice", []string{"```", "## Example", "```", hold + since, keep, hold + since}, 0, true},
	} {
		x.snapshot(heldText(heldImplStep, c.items))
		_, out, _ := x.run(HeldStoriesVerb)
		n := 0
		for _, l := range strings.Split(out, "\n") {
			rest, is := strings.CutPrefix(l, "  run: "+HeldProgram+" "+record.SnapshotUpdateVerb+" ")
			if !is {
				continue
			}
			n++
			sh := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"sh", "-c", `printf '%s\n' ` + rest}})
			args := strings.Split(strings.TrimSuffix(string(sh.Stdout), "\n"), "\n")
			if exit, _, errOut := x.run(record.SnapshotUpdateVerb, args...); exit != 0 {
				t.Fatalf("%s: %q: exit %d %s", c.name, args, exit, errOut)
			}
		}
		got, err := os.ReadFile(record.SnapshotPath(x.w))
		if err != nil || n != c.runs || strings.Contains(string(got), "\n"+hold) != c.none || strings.Contains(string(got), keep) != strings.Contains(strings.Join(c.items, "\n"), keep) ||
			strings.Contains(out, "no command closes this hold") != c.none {
			t.Fatalf("%s: %d close commands; the snapshot after them (%v):\n%s\nprinted:\n%s", c.name, n, err, got, out)
		}
	}
	// The commands act on the file that was judged.
	x.snapshot(heldText(heldImplStep, []string{hold + since, keep}))
	x.put("a dir/other"+".md", heldText(heldImplStep, []string{hold + since, keep}))
	_, out, _ := x.run(HeldStoriesVerb, "--snapshot", "a dir/other"+".md")
	want := "  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + " --snapshot '" + x.w.Cwd + "/a dir/other" + ".md' --close-item 'held: "
	if !strings.Contains(out, want) {
		t.Errorf("no %q in\n%s", want, out)
	}
	// Through a link they name the file it leads to, and nothing when that is the project's own snapshot.
	for _, link := range []string{"l1", "l2"} {
		to := map[string]string{"l1": "a dir/other" + ".md", "l2": record.SnapshotPath(x.w)}[link]
		if err := os.Symlink(to, x.abs(link)); err != nil {
			t.Fatal(err)
		}
		if link == "l2" {
			want = "  run: " + HeldProgram + " " + record.SnapshotUpdateVerb + " --close-item 'held: "
		}
		if _, out, _ := x.run(HeldStoriesVerb, "--snapshot", link); !strings.Contains(out, want) || strings.Contains(out, "/"+link) {
			t.Errorf("%s: no %q in\n%s", link, want, out)
		}
	}
}

// A hold is passed over while its predecessor waits for dispatch. A predecessor that some reading of the table
// names is not waiting: with no dispatch record the hold is reported. A row for a story whose longer name holds the
// predecessor's does not name it: the hold is judged once the predecessor has a row of its own. This is ruled.
func TestHeldStoriesPredecessorInSomeReading(t *testing.T) {
	basetest.Beside(t)
	x := newHeld(t)
	x.sprint(heldTestStory{key: "st-a", status: heldReady, index: "1-1"}, heldTestStory{key: "zz-b", status: heldReady, index: "1-2"}, heldTestStory{key: "st-a-x", status: "done", index: "1-3"})
	hold := []string{"- held: zz-b until " + heldBranch11 + " since " + fmt.Sprint(heldNow)}
	for _, c := range []struct {
		row   string
		waits bool
	}{
		{"dev other | -", true}, {"dev st-ab | -", true}, {"dev st-a-x | -", true}, {"story 1.1a | -", true}, {"dev st-a | -", false}, {"dev \u201cst-a\u201d | -", false}, {"\u00e9st-a | -", false}, {"dev | \u00a0st-a", false},
	} {
		x.snapshot(heldText("retro"+".md", hold, c.row))
		exit, out, said := x.run(HeldStoriesVerb)
		if told := strings.Contains(out, "HOLD-UNEVALUABLE zz-b (1.2) "+heldBranch11); told == c.waits || (exit == 0) != c.waits {
			t.Errorf("%q: exit %d %q %q", c.row, exit, out, said)
		}
	}
	// So does a row under a heading that is the section's but for a character outside ASCII; it accounts for nothing.
	for _, head := range []string{"In-Flight Teammates\u200b", "In-Flight Teammates\u00a0", "In-Flight\u2014 Teammates"} {
		text := strings.Replace(heldText("retro"+".md", hold, "dev st-a | -"), "In-Flight Teammates", head, 1)
		x.snapshot(text)
		if exit, out, _ := x.run(HeldStoriesVerb); exit != 1 || !strings.Contains(out, "HOLD-UNEVALUABLE zz-b") {
			t.Errorf("%q: exit %d %q", head, exit, out)
		}
		x.snapshot(strings.Replace(text, "retro"+".md", heldImplStep, 1))
		if _, out, _ := x.run(HeldStoriesVerb); !strings.Contains(out, "UNACCOUNTED st-a") {
			t.Errorf("%q: the row accounts for its story: %q", head, out)
		}
	}
	// A header that two readings place differently: no row accounts for a story, and none waits by it.
	x.snapshot("- " + "current_step" + "_file: retro" + ".md\n## In-Flight Teammates\n| agent | deliverable | x\u00a0 | role\u00a0 |\n|---|---|---|---|\n| a | - | - | dev st-a |\n## Open Items\n" + hold[0] + "\n")
	if exit, out, _ := x.run(HeldStoriesVerb); exit != 1 || !strings.Contains(out, "HOLD-UNEVALUABLE zz-b") {
		t.Errorf("a column behind a no-break space: exit %d %q", exit, out)
	}
}

// Every git answers for the project, whatever repository the caller's environment names, and one that fails is
// Exit 2.
func TestHeldGitEnvironmentAndFailure(t *testing.T) {
	basetest.Beside(t)
	x := heldToChange(t, heldTwoReports, basetest.BetweenRuns)
	guarded := x.w.Run
	other, _ := basetest.World(t)
	exits := base.NewExits()
	run := base.OSRunExits(x.w.Cwd, func() []string {
		return append(basetest.CleanEnv(), "GIT_DIR="+other.Root+"/.git", "GIT_WORK_TREE="+other.Root, "GIT_INDEX_FILE="+other.Root+"/none", "GIT_COMMON_DIR="+other.Root+"/.git", "GIT_REFERENCE_BACKEND=files://"+other.Root+"/.git")
	}, exits)
	var asked []string
	fail := ""
	x.w.Run = func(c base.Cmd) base.Out {
		line := strings.Join(c.Argv, " ")
		asked = append(asked, line)
		if fail != "" && strings.Contains(line, fail) {
			return base.Out{Exit: 128, Stderr: []byte("fatal: made to fail\n")}
		}
		return run(c)
	}
	x.unblocked(heldBranch11)
	for _, part := range []string{"worktree list", "for-each-ref", "cat-file", "rev-list", "status"} {
		if !strings.Contains(strings.Join(asked, "\n"), part) {
			t.Fatalf("no git %s was asked: %q", part, asked)
		}
		fail = part
		x.refused(HeldStoriesVerb, "made to fail")
	}
	fail = ""
	x.w.Run = guarded
	x.recorded("s7-2-1")
	x.git("", "worktree", "remove", x.tree)
	x.git("", "branch", "-q", "-D", heldBranch11)
	real := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if fail != "" && strings.Contains(strings.Join(c.Argv, " "), fail) {
			return base.Out{Exit: 128, Stderr: []byte("fatal: made to fail\n")}
		}
		return real(c)
	}
	x.want(1, "HOLD-UNEVALUABLE two (1.2) "+heldBranch11+" the branch is gone and "+heldReport+" is not in the lead checkout HEAD", heldPendingEdges)
	fail = "rev-parse"
	x.refused(HeldStoriesVerb, "is not in a git repository")
}

func (x *heldWorld) population(want ...string) base.Result {
	x.t.Helper()
	r := base.Call(x.w, HeldPopulationVerb)
	if r.Exit != 0 || string(r.Printed) != strings.Join(append(want, ""), "\n") {
		x.t.Fatalf("exit %d\nprinted:\n%s\nwant:\n%s\nstderr: %s", r.Exit, r.Printed, strings.Join(want, "\n"), r.PrintedErr)
	}
	return r
}

func newHeldPopulation(t *testing.T) (*heldWorld, []string) {
	t.Helper()
	x := newHeld(t)
	x.sprint(heldTestStory{key: "login", status: heldReady, index: "1-3"}, heldTestStory{key: "login-two", status: "done", index: "1-30"},
		heldTestStory{key: "third", status: heldReady, index: "2-1", sprint: 6}, heldTestStory{key: "loose", status: heldReady, file: "elsewhere/story-3-1-x" + ".md"})
	return x, record.DecPendingPaths(x.w)
}

func TestHeldPopulation(t *testing.T) {
	basetest.Beside(t)
	x, pending := newHeldPopulation(t)
	hold := func(id string) string { return "- held: " + id + " until x since 1" }
	x.snapshot(heldText("retro"+".md", []string{hold("s7-1-3"), "* held: x", hold("login"), "held: 1.30 until y since 2", hold("2.1"), hold("gone"), hold("3.1"), hold("gone"), "- held: 1.3 until a since b since 3", "- held: z\t"}))
	bad := []string{"MALFORMED-HOLD * held: x", "MALFORMED-HOLD - held: 1.3 until a since b since 3", "MALFORMED-HOLD - held: z"}
	all := func(login, two, third string) []string {
		return append([]string{login + " login (1.3)", two + " login-two (1.30)", third + " third (2.1)", "HELD-UNRULED gone (-)", "HELD-UNRULED loose (3.1)"}, bad...)
	}
	const no, yes = "HELD-UNRULED", "HELD"
	auth := "**Operator authorization:** "
	for _, c := range []struct {
		label, text, archive string
		login, two, third    string
	}{
		{"no entry", "# Pending\n", "", no, no, no},
		{"by index", "## S7 hold\n" + auth + "\"1.3 waits\"\n", "", yes, no, no},
		{"by the id of the hold", "### x s7: hold\n" + auth + "s7-1-3 waits\n", "", yes, no, no},
		{"a longer index and a longer key", "## S7 hold\n" + auth + "login-two, 1.30\n", "", no, yes, no},
		{"inside longer ids", "## S7 hold\n" + auth + "2.1.3 and 1.3.1 and story-1-301\n", "", no, no, no},
		{"another sprint's entry", "## S6 hold\n" + auth + "1.3\n", "", no, no, no},
		{"a sprint with a further digit", "## S70 hold\n" + auth + "1.3\n", "", no, no, no},
		{"each story by its own sprint", "## S7 hold\n" + auth + "2.1\n## S6 hold\n" + auth + "2.1\n", "", no, no, yes},
		{"a line ahead of any entry", auth + "S7 1.3\n## S7 hold\n", "", no, no, no},
		{"a line under a first-level heading", "## S7 hold\n# Notes\n" + auth + "1.3\n", "", no, no, no},
		{"a mention inside a line", "## S7 hold\nthe " + auth + "1.3\n", "", no, no, no},
		{"in the archive", "# Pending\n", "## S7 hold\n" + auth + "1.3\n", yes, no, no},
		{"a story file outside any sprint", "## S7 holds\n" + auth + "3.1 loose\n", "", no, no, no},
	} {
		x.put(pending[0], c.text)
		if c.archive != "" {
			x.put(pending[1], c.archive)
		} else if err := os.RemoveAll(pending[1]); err != nil {
			t.Fatal(err)
		}
		held, keys := 0, []string{}
		for i, w := range []string{c.login, c.two, c.third} {
			if w == yes {
				held++
				keys = append(keys, []string{"login", "login-two", "third"}[i])
			}
		}
		lines := append(all(c.login, c.two, c.third), fmt.Sprintf("RESULT held=%d unruled=%d malformed=3", held, 5-held))
		t.Log(c.label)
		r := x.population(lines...)
		if r.Values["held"] != strings.Join(keys, "\n") || r.Values["unruled"] != fmt.Sprint(5-held) || r.Values["malformed"] != "3" {
			t.Errorf("%s: values %q", c.label, r.Values)
		}
	}
	x.put(pending[0], "## S7 hold\n"+auth+"1.3 \x00\n")
	x.refused(HeldPopulationVerb, "holds the control byte 0x00")
	x.put(pending[0], "## S7 hold\n"+auth+"1.3 and 1.30\n")
	if r := x.population(append(all(yes, yes, no), "RESULT held=2 unruled=3 malformed=3")...); r.Values["held"] != "login\nlogin-two" {
		t.Errorf("values %q", r.Values)
	}
}

func TestHeldPopulationTimedDecision(t *testing.T) {
	answer := base.Result{Values: map[string]string{"answer": "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z 2030-01-02T03:01:00Z"}}
	var asked []string
	basetest.Stub(t, record.DecSteeringVerb, func(w base.World, args []string) base.Result {
		asked = append(asked, strings.Join(args, " "))
		return answer
	})
	x, pending := newHeldPopulation(t)
	x.c.SetNow(basetest.Start)
	home := t.TempDir()
	x.c.SetEnv("HOME", home)
	x.c.SetEnv("CLAUDE_CODE_SESSION_ID", "session-1")
	x.put(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root), "session-1.jsonl"), "{}\n")
	x.snapshot(heldText("retro"+".md", []string{"- held: 1.3 until x since 1"}))
	decision := "## E-1 2030-01-02T02:00:00Z S7 which way\n**Decision/Question:** source: recommendation; which way\n**Veto window:** open \u2014 DP-7-1\n**Filed at step:** requirements" + ".md\n" +
		"**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** 2030-01-02T03:01:00Z\n\n"
	x.put(pending[0], decision+"## S7 hold\n**Timed decision:** DP-7-1\n")
	x.population("HELD login (1.3)", "RESULT held=1 unruled=0 malformed=0")
	if len(asked) == 0 || !strings.Contains(asked[0], "HOLD login") {
		t.Fatalf("the decision was asked about %q", asked)
	}
	// An entry with an authorization line is judged on it alone.
	x.put(pending[0], decision+"## S7 hold\n**Timed decision:** DP-7-1\nOperator authorization: 1.30\n")
	x.population("HELD-UNRULED login (1.3)", "RESULT held=0 unruled=1 malformed=0")
	// A decision that releases something else.
	x.put(pending[0], decision+"## S7 hold\n**Timed decision:** DP-7-1\n")
	answer = base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-UNBOUND x"}}
	r := x.population("HELD-UNRULED login (1.3)", "RESULT held=0 unruled=1 malformed=0")
	if !strings.Contains(string(r.PrintedErr), "timed decision DP-7-1 does not release HOLD login: NOMATCH-UNBOUND") {
		t.Errorf("the refusal is not named: %q", r.PrintedErr)
	}
	answer = base.Result{Exit: 2, Values: map[string]string{"answer": "x"}}
	// One that cannot be verified leaves its own story unruled, says so, and takes no other story with it.
	x.snapshot(heldText("retro"+".md", []string{"- held: 1.3 until x since 1", "- held: 1.30 until x since 1"}))
	x.put(pending[0], decision+"## S7 hold\n**Timed decision:** DP-7-1\n\n## S7 other hold\nOperator authorization: 1.30\n")
	r = x.population("HELD-UNRULED login (1.3)", "HELD login-two (1.30)", "RESULT held=1 unruled=1 malformed=0")
	if !strings.Contains(string(r.PrintedErr), "timed decision DP-7-1 could not be verified for HOLD login") {
		t.Errorf("the reason is not named: %q", r.PrintedErr)
	}
}

// The snapshot verb runs the rule on what it has just written: the lines and the findings come through it, the write
// stands, and a rule that could not judge is said to be that.
func TestHeldStoriesThroughTheSnapshotVerb(t *testing.T) {
	for _, verb := range []string{"snapshot-conservation", "artifact-budget"} {
		basetest.Stub(t, "check "+verb, func(base.World, []string) base.Result {
			return base.Result{Values: map[string]string{"tokens": "1", "budget": "2", "ceiling": "3", "bytes_per_token": "4"}}
		})
	}
	x := newHeld(t)
	x.sprint(heldTestStory{key: "a", status: heldReady, index: "1-1"})
	x.snapshot(heldText(heldImplStep, nil, "dev story 1.1 | -") + "\n## Recent Activity\n\n")
	step := func(want, not string) {
		t.Helper()
		exit, out, errOut := x.run(record.SnapshotUpdateVerb, "--activity", "a step")
		if exit != 0 || !strings.Contains(out, want) || strings.Contains(out, not) {
			t.Fatalf("exit %d, want %q and no %q:\n%s%s", exit, want, not, out, errOut)
		}
	}
	step("held-stories: OK -- 1 stories", "WAS written")
	x.snapshot(heldText(heldImplStep, nil) + "\n## Recent Activity\n\n")
	step("UNACCOUNTED a (1.1)\n", "NOT EVALUATED")
	step("the snapshot WAS written", "NOT EVALUATED")
	x.c.SetEnv("AI_DLC_HOLD_MAX_HOURS", "x")
	step("held-stories NOT EVALUATED (exit 2)", "UNACCOUNTED")
}
