package checks

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A file name may hold a line end; printed raw it would write a line of its own, which a reader takes for a finding.
func TestBudgetAndHeldRulesQuoteAnOddName(t *testing.T) {
	basetest.Beside(t)
	const line = "PASS  planted"
	odd := "a\n" + line
	hold := func(t *testing.T, c *basetest.Control, res base.Result, exit int, quoted string) {
		t.Helper()
		all := c.Stdout() + c.Stderr()
		if res.Exit != exit || !strings.Contains(all, quoted) || strings.Contains(all, "\n"+line) {
			t.Errorf("exit %d, want %d and %s:\n%s", res.Exit, exit, quoted, all)
		}
	}
	inner := strings.Trim(strconv.Quote(odd), `"`)
	t.Run("budget", func(t *testing.T) {
		f := artifactBudgetWorld(t)
		steps, _ := base.InLayout(f.w.Layout, "core/skills/ai-dlc/steps")
		f.put(steps+"/a.md", "read "+f.out("a/notes.md"))
		f.put(f.out(odd+"/notes.md"), strings.Repeat("x", 8000))
		f.put(f.out(odd+"/"+record.SnapshotName), "## Nowhere\n"+strings.Repeat("x", 800000))
		hold(t, f.c, ArtifactBudget(f.w, nil), 1, `"`+record.OutputName+"/"+inner+`/notes.md"`)
		if !strings.Contains(f.c.Stderr(), `OVER  "`+record.OutputName+"/"+inner+"/"+record.SnapshotName+`"`) {
			t.Errorf("no finding under the quoted name:\n%s", f.c.Stderr())
		}
	})
	t.Run("stamps", func(t *testing.T) {
		f := artifactBudgetWorld(t)
		text := "- 2030-01-02T05:00Z ahead\n"
		cand := f.put(f.out(odd), "## Recent Activity\n"+text)
		hold(t, f.c, ArtifactBudget(f.w, []string{"--stamps", cand, "--payload", f.put(f.out("pay"), text)}), 1, `"`+inner+`"`)
	})
	t.Run("evidence", func(t *testing.T) {
		f := artifactBudgetWorld(t)
		log := f.put(f.out(odd), "## Gate 2030-01-02T03:00:00Z\n\n| 14 | PASS | 10 tok |\n")
		hold(t, f.c, ArtifactBudgetEvidence(f.w, log), 0, inner)
	})
	t.Run("conservation", func(t *testing.T) {
		f := conserveWorld(t, 3)
		conservePut(t, f.path("d/"+odd), "x\n")
		if err := os.Remove(f.path("d/" + odd)); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(f.path("d/"+odd), 0o755); err != nil {
			t.Fatal(err)
		}
		hold(t, f.c, Conserve(f.w, []string{"--snapshot", "d/" + odd}), 2, inner)
	})
	t.Run("reattach", func(t *testing.T) {
		w, c := basetest.World(t)
		hold(t, c, Reattach(w, []string{"--skill", odd}), 1, `"`+inner+`"`)
	})
	t.Run("window", func(t *testing.T) {
		w, c := basetest.World(t)
		c.SetEnv("CLAUDE_CONFIG_DIR", filepath.Join(w.Root, "u"))
		conservePut(t, filepath.Join(w.Root, odd), "[]")
		hold(t, c, Window(w, []string{"--settings", odd}), 2, inner)
	})
	t.Run("held", func(t *testing.T) {
		x := newHeld(t)
		x.sprint(heldTestStory{key: "a", status: heldReady, index: "1-1"})
		hold(t, x.c, HeldStories(x.w, []string{"--snapshot", odd}), 2, inner)
	})
}

// oddName holds a line end and an escape character.
const oddName = "a\nPASS  planted\x1b[2J"

// oddRoot moves a project to a directory whose name holds a line end and an escape character, and
// gives the World that stands in it.
func oddRoot(t *testing.T, w base.World) base.World {
	t.Helper()
	to := filepath.Join(filepath.Dir(w.Root), oddName)
	if err := os.Rename(w.Root, to); err != nil {
		t.Fatal(err)
	}
	w.Root, w.Cwd = to, to
	w.Run = base.OSRunExits(to, basetest.CleanEnv, base.NewExits())
	return w
}

// Everything a rule says of a project whose own path holds a line end or an escape character stays on the lines it wrote.
func TestBudgetAndHeldRulesUnderAnOddRoot(t *testing.T) {
	basetest.Beside(t)
	hold := func(t *testing.T, c *basetest.Control, exit int, says string, call func() base.Result) {
		t.Helper()
		o, e := len(c.Stdout()), len(c.Stderr())
		res := call()
		all := c.Stdout()[o:] + "\n" + c.Stderr()[e:]
		if res.Exit != exit || !strings.Contains(all, says) || strings.Contains(all, "\nPASS  planted") || strings.Contains(all, "\x1b") {
			t.Errorf("exit %d, want %d and %q:\n%q", res.Exit, exit, says, all)
		}
	}
	t.Run("budget", func(t *testing.T) {
		f := artifactBudgetWorld(t)
		f.w = oddRoot(t, f.w)
		sweep := func() base.Result { return ArtifactBudget(f.w, nil) }
		f.snap(artifactBudgetGood)
		hold(t, f.c, 0, `project root        : "`, sweep)
		f.snap(artifactBudgetHead + artifactBudgetFlight("a1", "dev", artifactBudgetAgo(60), "in-flight"))
		hold(t, f.c, 0, "no spawn ledger at \"", sweep)
		if err := os.MkdirAll(f.w.Root+"/"+f.out(filepath.Base(record.SpawnLedgerPath(f.w))), 0o755); err != nil {
			t.Fatal(err)
		}
		hold(t, f.c, 2, "spawn ledger cannot be read", sweep)
	})
	t.Run("budget names", func(t *testing.T) {
		f := artifactBudgetWorld(t)
		dir := f.out("a\nPASS  planted/")
		f.put(dir+record.SnapshotName, "## Recent Activity\n- 2030-01-02T05:00Z ahead\n")
		f.put(dir+"architecture.md", "x")
		hold(t, f.c, 1, "FUTURE  \"", func() base.Result { return ArtifactBudget(f.w, nil) })
	})
	t.Run("conservation", func(t *testing.T) {
		w, c := basetest.World(t)
		f := &conserveFx{t: t, w: oddRoot(t, w), c: c}
		dir := "d\nPASS  planted"
		for i := 0; i < 60; i++ {
			f.recs = append(f.recs, "- record of the closed work "+strconv.Itoa(i))
		}
		snap := dir + "/" + record.SnapshotName
		conservePut(t, f.path(snap), strings.Join(f.recs, "\n")+"\n")
		f.git("add", "-A")
		f.git("commit", "-qm", "gate")
		f.sha = f.git("rev-parse", "HEAD")
		f.metrics(f.sha)
		ask := func() base.Result { return Conserve(f.w, []string{"--snapshot", snap}) }
		hold(t, c, 0, `snapshot            : "`, ask)
		conservePut(t, f.path(snap), "nothing\n")
		hold(t, c, 1, "git show $'"+f.sha[:9]+`:./d\012PASS  planted/`+record.SnapshotName+"'", ask)
		conservePut(t, f.path(snap+".md/x"), "")
		conservePut(t, f.path(dir+"/b.md"), "x\n")
		f.git("add", "-A")
		if err := os.Chmod(f.path(dir+"/b.md"), 0); err != nil {
			t.Fatal(err)
		}
		hold(t, c, 2, `b.md" cannot be read`, ask)
	})
	t.Run("reattach", func(t *testing.T) {
		w, c := basetest.World(t)
		w = oddRoot(t, w)
		hold(t, c, 1, "cannot read SKILL.md", func() base.Result { return Reattach(w, nil) })
		rel, _ := base.InLayout(w.Layout, "core/skills/ai-dlc/SKILL.md")
		conservePut(t, filepath.Join(w.Root, rel), "# x\n")
		hold(t, c, 1, "Re-measure before shipping", func() base.Result { return Reattach(w, nil) })
	})
	t.Run("window", func(t *testing.T) {
		w, c := basetest.World(t)
		w = oddRoot(t, w)
		c.SetEnv("CLAUDE_CONFIG_DIR", filepath.Join(w.Root, "u"))
		file := filepath.Join(w.Root, ".claude", "settings.json")
		ask := func() base.Result { return Window(w, nil) }
		conservePut(t, file, `{"autoCompactWindow":4e5}`)
		hold(t, c, 2, "cannot be read as a number of tokens", ask)
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		conservePut(t, file+"/x", "")
		hold(t, c, 2, "is not a plain file", ask)
	})
	t.Run("held", func(t *testing.T) {
		at, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		// The odd name is the copy's own: a rename would break the worktree's links.
		x := heldToChange(t, heldOne, basetest.OtherChange("the held story's branch, which this test then commits in"),
			basetest.At(basetest.Project, filepath.Join(at, oddName)))
		x.commit(x.tree, "code", "x")
		ask := func() base.Result { return HeldStories(x.w, nil) }
		lead := func(dispatch, rel string) string {
			return "dispatch: " + dispatch + "\nworktree: /w\ndeliverable: /w/" + rel + "\n"
		}
		x.put(x.record, lead(x.dispatch, "out/a\x1b[2J"+".md"))
		hold(t, x.c, 0, `PENDING two (1.2) `+heldBranch11+` the predecessor's report "`, ask)
		x.put(x.record, lead(x.dispatch, "\x1b"+".md")+"x\n")
		x.commit(x.tree, "\x1b"+".md/x", "x")
		hold(t, x.c, 1, `.md" is no file at the branch tip`, ask)
		x.put(x.record, "worktree: /w\ndeliverable: /w/out/a"+".md\n")
		hold(t, x.c, 1, `" carries no dispatch: line`, ask)
		x.put(x.record, "dispatch: "+x.dispatch+"\nworktree: /w\ndeliverable: /v/\x1b\n")
		hold(t, x.c, 1, `deliverable: line ("/v/\x1b") is not below its worktree: line`, ask)
		x.put(x.record, lead("\x1b", "out/a"+".md"))
		hold(t, x.c, 1, "names no commit here", ask)
		x.put(x.record, "dispatch: "+x.dispatch+"\n")
		hold(t, x.c, 1, "carries no deliverable: line", ask)
		x.put(x.record, "\x00")
		hold(t, x.c, 2, `the lead record "`, ask)
		if err := os.Remove(x.abs(x.record)); err != nil {
			t.Fatal(err)
		}
		hold(t, x.c, 1, "no dispatch record at \"", ask)
		x.put(x.record, lead(x.dispatch, "\x1b/a"+".md"))
		x.git("", "worktree", "remove", "--force", x.tree)
		x.git("", "branch", "-q", "-D", x.branch)
		hold(t, x.c, 1, `the branch is gone and "\x1b/a`, ask)
		if err := os.Rename(x.abs(".git"), x.abs("was.git")); err != nil {
			t.Fatal(err)
		}
		hold(t, x.c, 1, `PASS  planted\x1b[2J" is not a git checkout`, ask)
		x.put(".git", "gitdir: nowhere\n")
		hold(t, x.c, 2, "UNEVALUABLE", ask)
		hold(t, x.c, 2, `no snapshot at "`, func() base.Result { return HeldStories(x.w, []string{"--snapshot", x.w.Root + "/none"}) })
	})
	t.Run("held edges", func(t *testing.T) {
		x := newHeld(t)
		x.w = oddRoot(t, x.w)
		x.sprint(heldTestStory{key: "one", status: heldReady, index: "1-1", tip: "no\x1b[2J"})
		x.snapshot(heldText(heldImplStep, nil, "dev story 1.1 | -"))
		ask := func() base.Result { return HeldStories(x.w, nil) }
		hold(t, x.c, 1, `EDGE-INVALID "`, ask)
		x.snapshot(heldText(heldImplStep, nil))
		if err := os.Rename(x.abs(".git"), x.abs("was.git")); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(x.abs(".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		hold(t, x.c, 2, `/a\nPASS  planted\x1b[2J" is not in a git repository`, ask)
	})
}
