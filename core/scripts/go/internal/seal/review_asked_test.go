package seal

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// tSealed puts a review shard in a worktree with the row its reviewer's Write leaves.
func tSealed(t *testing.T, w base.World, top, rel string) string {
	t.Helper()
	tRow(t, w, record.ArtifactSeal{Path: rel, Root: top, Actor: ActorAgent, AgentID: tAgent, SHA256: Sha([]byte(rel))})
	return tPut(t, filepath.Join(top, rel), rel)
}

// One call of the verb places the shards of two worktrees, in turns, one of them with two directories of shards: git is asked
// once for each directory and once for each worktree, and each shard is compared under its own.
func TestCheckAsksOnceForEachDirectory(t *testing.T) {
	w, _ := basetest.World(t)
	wt := tWorktree(t, w)
	second := strings.Replace(tReviewRel("d.md"), "1-code-review", "2-code-review", 1)
	files := []string{tSealed(t, w, wt, tReviewRel("a.md")), tSealed(t, w, w.Root, tReviewRel("b.md")), tSealed(t, w, wt, tReviewRel("c.md")), tSealed(t, w, wt, second)}
	asked, run := map[string]int{}, w.Run
	w.Run = func(c base.Cmd) base.Out {
		asked[c.Argv[len(c.Argv)-1]]++
		return run(c)
	}
	res := base.Call(w, CheckVerb, files...)
	if res.Exit != 0 || res.Values["row"] != StatusMatch || strings.Count(string(res.Printed), "\t"+StatusMatch+"\n") != len(files) {
		t.Errorf("four sealed shards: %+v %q", res, res.PrintedErr)
	}
	if len(asked) != 2 || asked["--show-toplevel"] != 3 || asked["--git-common-dir"] != 2 {
		t.Errorf("git was asked %v, want the worktree of three directories and the shared directory of two worktrees", asked)
	}
	// With every directory below the worktree's root gone, both questions are asked in the root. The shard still has its row.
	if err := os.RemoveAll(filepath.Join(wt, "docs")); err != nil {
		t.Fatal(err)
	}
	if res := base.Call(w, CheckVerb, files[0]); res.Exit != 1 || res.Values["row"] != StatusMismatch {
		t.Errorf("a shard whose directories are gone: %+v %q", res, res.PrintedErr)
	}
}

// A question that git did not answer is asked again for the next shard of the same call, and the answer is kept then.
func TestAShardAfterAFailedGitAsksAgain(t *testing.T) {
	w, _ := basetest.World(t)
	f, run := tSealed(t, w, w.Root, tReviewRel("a.md")), w.Run
	for _, c := range []struct {
		name, question string
		out            base.Out
	}{
		{"the worktree, git does not start", "--show-toplevel", base.Out{Exit: -1, Err: os.ErrPermission}},
		{"the worktree, git fails", "--show-toplevel", base.Out{Exit: 128}},
		{"the worktree, git prints nothing", "--show-toplevel", base.Out{}},
		{"the shared directory, git does not start", "--git-common-dir", base.Out{Exit: -1, Err: os.ErrPermission}},
		{"the shared directory, git fails", "--git-common-dir", base.Out{Exit: 128}},
		{"the shared directory, no full path", "--git-common-dir", base.Out{Stdout: []byte(".git\n")}},
	} {
		n := 0
		w.Run = func(cmd base.Cmd) base.Out {
			if cmd.Argv[len(cmd.Argv)-1] == c.question {
				if n++; n == 1 {
					return c.out
				}
			}
			return run(cmd)
		}
		var places ReviewAsked
		_, err := places.Shard(w, f, false)
		tFault(t, c.name, err, CauseEnvironment)
		for range 2 {
			if ans, err := places.Shard(w, f, false); err != nil || ans.Status != ReviewSound {
				t.Errorf("%s, then it answers: %+v %v", c.name, ans, err)
			}
		}
		if n != 2 {
			t.Errorf("%s: asked %d times over three shards, want 2", c.name, n)
		}
	}
}

// Another program gives the directory its other spelling between two shards of one call. The second shard's row is under
// that spelling, with other bytes: it is found, and the shard is not passed as one with no row.
func TestARenameBetweenTwoShardsIsSeen(t *testing.T) {
	w, _ := basetest.World(t)
	a, b := tSealed(t, w, w.Root, tReviewRel("a.md")), tPut(t, tReviewShard(w.Root, "b.md"), "changed\n")
	dir := filepath.Dir(b)
	other := filepath.Join(filepath.Dir(dir), strings.Replace(filepath.Base(dir), "abc", "ABC", 1))
	if _, err := os.Lstat(other); err != nil {
		t.Skip("this disk opens a directory by its stored name alone: it has no other spelling")
	}
	rel := strings.Replace(tReviewRel("b.md"), filepath.Base(dir), filepath.Base(other), 1)
	tRow(t, w, record.ArtifactSeal{Path: rel, Root: w.Root, Actor: ActorAgent, AgentID: tAgent, SHA256: Sha([]byte("other\n"))})
	var places ReviewAsked
	if ans, err := places.Shard(w, a, true); err != nil || ans.Status != ReviewSound {
		t.Fatalf("the first shard: %+v %v", ans, err)
	}
	if ans, err := places.Shard(w, b, true); err != nil || ans.Status != ReviewNoRow {
		t.Fatalf("the second shard before the rename: %+v %v", ans, err)
	}
	if err := os.Rename(dir, other); err != nil {
		t.Fatal(err)
	}
	if ans, err := places.Shard(w, b, true); err != nil || ans.Status != ReviewRefused || !ans.HasRow {
		t.Errorf("the second shard after the rename: %+v %v", ans, err)
	}
}
