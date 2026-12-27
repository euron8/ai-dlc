package gate

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// strangers are values of GIT_DIR that do not name w's repository: another repository's, and one of none. A plain
// git is asked first, so a value that never reached git fails the test.
func strangers(t *testing.T, w base.World) (other string, dirs []string) {
	t.Helper()
	other = t.TempDir()
	git(t, w, other, "init", "-q")
	git(t, w, other, "commit", "-q", "--allow-empty", "-m", "other")
	dirs = []string{other + "/.git", "/nowhere"}
	for i, want := range []string{"other\n", ""} {
		if out := base.Git(basetest.Inherit(w, "GIT_DIR", dirs[i]), w.Root, "log", "-1", "--format=%s"); string(out.Stdout) != want || (out.Exit == 0) != (want != "") {
			t.Fatalf("a plain git does not follow GIT_DIR=%s: %+v", dirs[i], out)
		}
	}
	return other, dirs
}

// A caller whose GIT_DIR names no repository, or another than the project's, is refused, and nothing is written.
// The project's own passes. No other variable of git's moves the commit these verbs
// read themselves.

func TestTransitionInheritsGitDir(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	args := b.args("3", "1", "--transcript-dir", b.w.Root)
	w := b.w
	arms := transitionArms
	transitionArms = func(at base.World, ask armsAsk) armsOutcome {
		if _, err := base.OwnGitDir(at, at.Root); err != nil {
			t.Errorf("a row that asks about the project is refused: %v", err)
		}
		return arms(at, ask)
	}
	other, dirs := strangers(t, w)
	// The main checkout's directory is a stranger to a linked worktree: HEAD there is another commit.
	for _, dir := range append(dirs, w.Root+"/.git") {
		b.w = basetest.Inherit(w, "GIT_DIR", dir)
		b.stops("GIT_DIR="+dir, 2, []string{"GIT_DIR"}, args...)
	}
	for name, value := range map[string]string{"GIT_DIR": git(t, w, b.tree, "rev-parse", "--absolute-git-dir"), "GIT_REFERENCE_BACKEND": "files://" + other + "/.git"} {
		b.w = basetest.Inherit(w, name, value)
		// A row asks about the project, whose GIT_DIR is another one than the story's, and passes.
		if p := b.pass(args...); p.Sha != b.sha {
			t.Errorf("%s=%s: the plan is for %s, not %s", name, value, p.Sha, b.sha)
		}
	}
}

// TestTransitionNextStoryUnderGitDir: the gate 3 a close starts is another story's, and is not refused for the GIT_DIR
// of the story that closed.
func TestTransitionNextStoryUnderGitDir(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	asked := false
	transitionNextGate3 = func(w base.World, _ []string) base.Result {
		asked = true
		if _, err := base.OwnGitDir(w, w.Root); err != nil {
			t.Errorf("the next gate 3 is refused: %v", err)
		}
		return base.Result{}
	}
	dir := git(t, b.w, b.tree, "rev-parse", "--absolute-git-dir")
	transitionAfterClose(basetest.Inherit(b.w, "GIT_DIR", dir), transitionAsk{Sprint: "7"})
	if !asked {
		t.Error("no gate 3 was looked for")
	}
}

func TestArmsInheritsGitDir(t *testing.T) {
	everyRulePasses(t)
	w, c := armsProject(t)
	other, dirs := strangers(t, w)
	args := []string{"--gate", "bug-investigation", "--sprint", "7", "--step", "b.md", "--transcript", "t.jsonl", "--transcript-dir", "."}
	put(t, w, "t.jsonl", "")
	before := armsTree(t, w)
	for _, dir := range dirs {
		earlier := len(c.Stderr())
		if res := Arms(basetest.Inherit(w, "GIT_DIR", dir), args); res.Exit != 2 || !strings.Contains(c.Stderr()[earlier:], "GIT_DIR") || armsTree(t, w) != before {
			t.Errorf("GIT_DIR=%s: %+v %q", dir, res, c.Stderr()[earlier:])
		}
	}
	for name, value := range map[string]string{"GIT_DIR": w.Root + "/.git", "GIT_WORK_TREE": other} {
		if res := Arms(basetest.Inherit(w, name, value), args); res.Exit != 1 {
			t.Errorf("%s=%s: the rows did not run: %+v %q", name, value, res, c.Stderr())
		}
	}
	// --root names the project: its own repository is asked about, not the one the caller stands in.
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "-m", "all")
	tree := t.TempDir() + "/tree"
	git(t, w, w.Root, "worktree", "add", "-q", "--detach", tree)
	for dir, want := range map[string]int{w.Root + "/.git": 2, git(t, w, tree, "rev-parse", "--absolute-git-dir"): 1} {
		earlier := len(c.Stderr())
		if res := Arms(basetest.Inherit(w, "GIT_DIR", dir), append([]string{"--root", tree}, args...)); res.Exit != want || strings.Contains(c.Stderr()[earlier:], "GIT_DIR") != (want == 2) {
			t.Errorf("--root, GIT_DIR=%s: %+v %q", dir, res, c.Stderr()[earlier:])
		}
	}
}

// TestArmsRowsAnswerForWhatTheyName: a row asks about the project or about the story's worktree, and only one of the two
// can have the caller's GIT_DIR. Neither is refused for it: the gate has judged it before.
func TestArmsRowsAnswerForWhatTheyName(t *testing.T) {
	for _, story := range []bool{false, true} {
		w, _ := armsProject(t)
		w = atRoot(w, w.Root)
		git(t, w, w.Root, "add", "-A")
		git(t, w, w.Root, "commit", "-q", "-m", "theirs")
		tree := t.TempDir() + "/tree"
		git(t, w, w.Root, "worktree", "add", "-q", "--detach", tree)
		known := map[string]ruleFunc{"asks": func(w base.World, _ []string) base.Result {
			for _, at := range []string{w.Root, tree} {
				if _, err := base.OwnGitDir(w, at); err != nil {
					t.Errorf("refused: %v", err)
				}
				if _, err := base.OwnGitWorld(w, at); err != nil {
					t.Errorf("no World: %v", err)
				}
			}
			return armsPass("PASS")(w, nil)
		}}
		dir := git(t, w, map[bool]string{true: tree, false: w.Root}[story], "rev-parse", "--absolute-git-dir")
		o := armsWith(basetest.Inherit(w, "GIT_DIR", dir), armsToyAsk, armsToy(Row{ID: "x1", Kind: KindScript, Rule: "asks"}), known)
		if x, _ := o.row("x1"); x.Result != resPass {
			t.Errorf("GIT_DIR=%s: %+v %s", dir, x, o.Why)
		}
	}
}

// TestArmsProjectCheckReadsTheProject: the git of a project's own check answers for the project, whatever GIT_DIR the
// caller has: a transition takes the one of the story's worktree.
func TestArmsProjectCheckReadsTheProject(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	armsPutOurs(t, w, armsExtFile, armsEntry("EXT-1|<!-- GATE_ARM: a.sh | native -->"))
	put(t, w, armsTestHome+"a.sh", "echo GATE-ARM EXT-1 PASS examined=1 at:$(git log -1 --format=%s)\n")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "-m", "theirs")
	tree := t.TempDir() + "/tree"
	git(t, w, w.Root, "worktree", "add", "-q", "--detach", tree)
	git(t, w, tree, "commit", "-q", "--allow-empty", "-m", "story")
	dir := git(t, w, tree, "rev-parse", "--absolute-git-dir")
	if out := base.Git(basetest.Inherit(w, "GIT_DIR", dir), w.Root, "log", "-1", "--format=%s"); string(out.Stdout) != "story\n" {
		t.Fatalf("a plain git does not follow GIT_DIR: %+v", out)
	}
	o := armsWith(basetest.Inherit(w, "GIT_DIR", dir), armsToyAsk, armsToy(), nil)
	if x, _ := o.row("EXT-1"); x.Result != resPass || x.Evidence != "at:theirs" {
		t.Errorf("%+v", x)
	}
}

func TestCloseInheritsGitDir(t *testing.T) {
	f := closeWorld(t, "planning")
	w := f.w
	other, dirs := strangers(t, w)
	for _, dir := range dirs {
		f.w = basetest.Inherit(w, "GIT_DIR", dir)
		f.wantNothing(2, "GIT_DIR")
	}
	for name, value := range map[string]string{"GIT_DIR": w.Root + "/.git", "GIT_REFERENCE_BACKEND": "files://" + other + "/.git"} {
		f = closeWorld(t, "planning")
		f.w = basetest.Inherit(f.w, name, strings.Replace(value, w.Root, f.w.Root, 1))
		f.want(0, "GATE-RUN")
		if rows := get(t, f.w, f.at(record.GatelogMetricsPath(f.w))); !strings.Contains(rows, f.sha) {
			t.Errorf("%s: the metrics do not hold the project's commit:\n%s", name, rows)
		}
	}
}

func TestRotateInheritsGitDir(t *testing.T) {
	w, c := rotateWorld(t)
	other, dirs := strangers(t, w)
	before := rotateState(t, w)
	for _, dir := range dirs {
		earlier := len(c.Stderr())
		if exit := rotateRun(basetest.Inherit(w, "GIT_DIR", dir), "--sprint", "s3", "--apply"); exit != 2 || !strings.Contains(c.Stderr()[earlier:], "GIT_DIR") || rotateState(t, w) != before {
			t.Errorf("GIT_DIR=%s: %d %q\n%s", dir, exit, c.Stderr(), rotateState(t, w))
		}
	}
	for name, value := range map[string]string{"GIT_DIR": "/.git", "GIT_WORK_TREE": other} {
		w, c := rotateWorld(t)
		if name == "GIT_DIR" {
			value = w.Root + value
		}
		if exit := rotateRun(basetest.Inherit(w, name, value), "--sprint", "s3", "--apply"); exit != 0 || !strings.Contains(c.Stdout(), "moved 2 verdict(s), 1 sidecar(s)") {
			t.Errorf("%s=%s: %d %q", name, value, exit, c.Stderr())
		}
	}
	// A project in no repository has none that GIT_DIR could be mistaken for: its files move, the other repository stays.
	w, c = rotateWorld(t)
	other, dirs = strangers(t, w)
	if err := os.RemoveAll(w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	theirs := git(t, w, other, "status", "--porcelain", "-uall") + git(t, w, other, "ls-files", "-s")
	if exit := rotateRun(basetest.Inherit(w, "GIT_DIR", dirs[0]), "--sprint", "s3", "--apply"); exit != 0 || !strings.Contains(c.Stdout(), "moved 2 verdict(s), 1 sidecar(s)") {
		t.Errorf("in no repository: %d %q", exit, c.Stderr())
	}
	if now := git(t, w, other, "status", "--porcelain", "-uall") + git(t, w, other, "ls-files", "-s"); now != theirs {
		t.Errorf("the other repository changed: %q, before %q", now, theirs)
	}
}
