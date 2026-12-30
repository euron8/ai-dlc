package gate

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Another process adds the second file to the index while the first one is on its way: git moves it then, so that the
// index follows it.
func TestRotateAsksTrackedBeforeEachMove(t *testing.T) {
	w, c, _ := rotateMade.CopyToChange(t, basetest.OtherChange("another process writes the index while the subject runs"))
	rotatePut(t, w, "b", rotateT2, "p-s3-x", "PASS")
	x := w
	rotateAt(&x, 1, func(cmd base.Cmd, run func(base.Cmd) base.Out) base.Out {
		git(t, w, w.Root, "add", "-A")
		return run(cmd)
	})
	if exit := rotateRun(x, "--sprint", "s3", "--apply"); exit != 0 {
		t.Fatalf("%d %q", exit, c.Stderr())
	}
	name := "b-" + rotateT2 + ".verdict.json"
	if got := git(t, w, w.Root, "ls-files"); !strings.Contains(got, rotateArchive("s3")+name) || strings.Count(got, name) != 1 {
		t.Errorf("the index names\n%s", got)
	}
}

// A row that commits moves the story's HEAD: no plan is written for a commit that no row judged.
func TestTransitionThreeHeadMovedByARow(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	arms := transitionArms
	transitionArms = func(w base.World, ask armsAsk) armsOutcome {
		git(t, b.w, b.tree, "commit", "-q", "--allow-empty", "-m", "by a row")
		return arms(w, ask)
	}
	res, _, stderr := b.run(b.threeArgs("1")...)
	if _, there, err := record.GatePlanRead(b.w, b.path("1-1-g3-p1")); res.Exit != 1 || there || err != nil || !strings.Contains(stderr, "while the gate's rows ran") {
		t.Errorf("exit %d, a plan %v %v\n%s", res.Exit, there, err, stderr)
	}
}

// Git that cannot say whether the second file is tracked is no verdict on it: the first move is undone, exit 2.
func TestRotateTrackedUnreadAfterAMove(t *testing.T) {
	w, c := rotateWorld(t)
	before, x := rotateState(t, w), w
	moved, failed, run := false, false, x.Run
	x.Run = func(cmd base.Cmd) base.Out {
		if moved && !failed && strings.Contains(strings.Join(cmd.Argv, " "), "ls-files") {
			failed = true
			return base.Out{Exit: 128, Stderr: []byte("fatal: git failed\n")}
		}
		return run(cmd)
	}
	rotateAt(&x, 1, func(cmd base.Cmd, run func(base.Cmd) base.Out) base.Out { moved = true; return run(cmd) })
	if exit := rotateRun(x, "--sprint", "s3", "--apply"); exit != 2 || !failed || !strings.Contains(c.Stderr(), "git failed") {
		t.Errorf("exit %d, failed %v\n%s", exit, failed, c.Stderr())
	}
	if after := rotateState(t, w); after != before {
		t.Errorf("not as it was:\n%s\nwas\n%s", after, before)
	}
}
