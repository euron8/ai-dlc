package state

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// answerEndAfter calls do once, after the first git command with that word has ended.
func answerEndAfter(w *base.World, word string, do func()) {
	run, done := w.Run, false
	w.Run = func(c base.Cmd) base.Out {
		out := run(c)
		if !done && len(c.Argv) > 1 && c.Argv[0] == "git" {
			for _, a := range c.Argv[1:] {
				if a == word {
					done = true
					do()
					break
				}
			}
		}
		return out
	}
}

// A hook of the project, or another process, switches the branch after finish's first commit: no later commit lands on
// that branch, nothing is pushed, and finish does not say that the sprint is closed.
func TestRetroFinishBranchSwitched(t *testing.T) {
	basetest.Beside(t)
	k, _ := finishNew(t, basetest.OtherChange("another process switches the branch while the verb runs"))
	args, pushed := []string{"3", "7", "--commentary-file", "words.txt"}, k.git("rev-parse", "origin/main")
	answerEndAfter(&k.w, "commit", func() { k.git("checkout", "-q", "-b", "elsewhere") })
	out := k.want("switched", 1, "not-on-main", RetroFinish, args, "left main while finish ran")
	if k.git("rev-parse", "elsewhere") != k.git("rev-parse", "main") || k.git("ls-remote", "origin", "refs/heads/main") != pushed+"\trefs/heads/main" || strings.Contains(out, "closed and pushed") {
		t.Errorf("elsewhere holds %s", k.git("log", "--format=%s", "main..elsewhere"))
	}
	k.git("checkout", "-q", "main")
	k.want("again", 0, "closed", RetroFinish, args, "closed and pushed")
}

// What the push hook runs commits: the decision is about the commit that was pushed.
func TestRetroFinishAsksAboutThePushedCommit(t *testing.T) {
	basetest.Beside(t)
	k, _ := finishNew(t, basetest.OtherChange("the push hook makes a commit while the verb runs"))
	run := k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) < 2 || c.Argv[1] != "push" {
			return run(c)
		}
		line := strconv.FormatInt(basetest.Start.Unix(), 10) + " BLOCKED " + k.git("rev-parse", "HEAD") + "\n"
		if err := os.WriteFile(record.PrepushStateFor(k.w, k.w.Root, "").Record, []byte(line), 0o644); err != nil {
			t.Error(err)
		}
		k.git("commit", "-q", "--allow-empty", "-m", "by a test")
		return base.Out{Exit: 1, Stderr: []byte("error: failed to push\n")}
	}
	k.want("blocked", 1, retroPushRefused, RetroFinish, []string{"3", "7"}, "reads BLOCKED")
}

// Another process switches the branch while the bookkeeping is staged: it is not committed there.
func TestRetroOpenBranchSwitched(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.OtherChange("another process switches the branch while the verb runs"))
	x.put(retroStateRel("log"), "two\n")
	answerEndAfter(&x.w, "add", func() { x.git("checkout", "-q", "-b", "elsewhere") })
	out := x.open("switched", 1, "landing", "no retro branch was cut", "the checkout left sprint while")
	if got := x.git("log", "--format=%s", "sprint..elsewhere"); got != "" || strings.Contains(out, "BOOKKEEPING") || x.get(retroStateRel("log")) != "two\n" {
		t.Errorf("elsewhere holds %q\n%s", got, out)
	}
	x.git("checkout", "-q", "sprint")
	x.open("again", 0, "carried", "BOOKKEEPING ")
}

// Another process fetches while the pick runs, so that origin/main names a later commit: the retro branch is still back
// at the commit it was cut at.
func TestRetroOpenTrunkMoves(t *testing.T) {
	basetest.Beside(t)
	x := openNew(t, false, basetest.OnlyThisTest)
	x.put("work", "2\n")
	x.commit("late")
	x.git("checkout", "-q", "-b", "theirs", "origin/main")
	x.put("work", "3\n")
	x.commit("the trunk goes on")
	x.git("push", "-q", "origin", "theirs:main")
	x.put("later", "1\n")
	later := x.commit("and on")
	x.git("checkout", "-q", "sprint")
	answerEndAfter(&x.w, "cherry-pick", func() { x.git("update-ref", retroTrunk, later) })
	x.open("a conflict", 1, "conflict", "the retro branch is back at the commit it was cut at")
}

// The branch is switched, or a commit made, after the first of two merges: the second story is not merged there, though
// --onto named the tree the run began in.
func TestStoryIntegrateHeadMoved(t *testing.T) {
	storySideBySide(t)
	for _, c := range []struct {
		name string
		move func(f *storyIntegrateWorldT)
	}{
		{"another branch", func(f *storyIntegrateWorldT) { f.git("checkout", "-q", "-b", "elsewhere") }},
		{"another commit", func(f *storyIntegrateWorldT) { f.git("commit", "-q", "--allow-empty", "-m", "theirs") }},
	} {
		f := storyIntegrateToChange(t, storyIntegrateTwoStories, basetest.OtherChange("another process moves HEAD between two merges of one run"))
		moved := ""
		// Git is asked for the second story once the first is merged.
		answerEndAfter(&f.w, "s2^{commit}", func() { c.move(f); moved = f.git("rev-parse", "HEAD") })
		stdout, stderr := f.run(2, "--onto", "sprint", "s1", "s2")
		if moved == "" || f.git("rev-parse", "HEAD") != moved || !strings.Contains(stdout, StoryIntegrateMerged+" s1\n") || strings.Contains(stdout, StoryIntegrateMerged+" s2") || !strings.Contains(stderr, "before the merge of s2, HEAD moved") {
			t.Errorf("%s: %q %q", c.name, stdout, stderr)
		}
	}
}

// Another process stages a file at a destination, or where a directory above it has to be, once the plan is made, and the
// file is not on disk: the move is not staged over that entry, and the file stays.
func TestSyncPathsDestinationStagedMeanwhile(t *testing.T) {
	basetest.Beside(t)
	src := syncPathsTestPlan + "/s7-notes.md"
	for _, above := range []bool{false, true} {
		x := syncPathsNew(t, map[string]string{src: "mine\n"})
		plan := SyncArtifactPaths(x.w, nil)
		x.want(plan, 0, "planned")
		dest := plan.Values["destinations"]
		dir := dest[:strings.LastIndexByte(dest, '/')]
		at := dest
		if above {
			at = dir
		}
		run, theirs := x.w.Run, ""
		x.w.Run = func(c base.Cmd) base.Out {
			out := run(c)
			if theirs == "" && strings.Join(c.Argv, " ") == "git ls-files -z" { // the plan's look at the index
				x.put(at, "theirs\n")
				theirs = strings.TrimSpace(x.git("hash-object", "-w", "--", at))
				x.git("update-index", "--add", "--cacheinfo", "100644,"+theirs+","+at)
				if err := os.RemoveAll(x.w.Root + "/" + dir); err != nil {
					t.Error(err)
				}
			}
			return out
		}
		r := SyncArtifactPaths(x.w, []string{"--apply"})
		if theirs == "" {
			t.Fatal("the plan did not look at the index: the case tests nothing")
		}
		x.want(r, 1, "failed")
		if got := x.git("ls-files", "-s", "--", at); !strings.Contains(got, theirs) || x.text(src) != "mine\n" || x.has(dest) || !strings.Contains(syncPathsRulesOf(r), src) {
			t.Errorf("above %v: the index holds %q, the source %q\n%s", above, got, x.text(src), syncPathsRulesOf(r))
		}
	}
}

// A git that fails has not said that there is no repository: the block is written, and the verb does not end as if
// nothing under it were tracked.
func TestSyncIgnoreGitFails(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	syncTestStateSchema(t, w, syncTestStatePaths)
	if err := os.Remove(w.Root + "/.git/HEAD"); err != nil {
		t.Fatal(err)
	}
	syncTestWant(t, "a damaged repository", SyncIgnore(w, nil), 2, "", "")
	if got := syncTestMust(t, w, ".gitignore"); got != syncTestBlock || !strings.Contains(c.Stderr(), "the block is in place, but git could not say") {
		t.Errorf("%q\n%s", got, c.Stderr())
	}
}

// Finish says why git names no upstream, and does not take a git that failed for a branch never pushed.
func TestSessionHandoffFinishUpstreamUnread(t *testing.T) {
	w, c := sessionTestWorldToChange(t, sessionTestOne, basetest.OnlyThisTest)
	sessionTestGit(t, w, "remote", "add", "origin", t.TempDir())
	run := w.Run
	w.Run = func(k base.Cmd) base.Out {
		if k.Argv[len(k.Argv)-1] == "@{u}" {
			return base.Out{Exit: 128, Stderr: []byte("fatal: git failed\n")}
		}
		return run(k)
	}
	sessionTestWant(t, "upstream unread", SessionHandoffFinish(w, nil), 1, sessionUnpushed)
	sessionTestHas(t, "git's words", c.Stderr(), "git failed")
}
