package gate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// rotateWorld is a project with three files to move: a tracked verdict, one that is not, and a tracked
// sidecar, moved in that order.
func rotateWorld(t *testing.T) (base.World, *basetest.Control) {
	w, c := basetest.World(t)
	put(t, w, rotatePut(t, w, "a", rotateT1, "p-s3-x", "FAIL")+".repair.md", "r")
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "x")
	rotatePut(t, w, "b", rotateT2, "p-s3-x", "PASS")
	return w, c
}

func rotateState(t *testing.T, w base.World) string {
	return tree(t, w) + "\n" + git(t, w, w.Root, "status", "--porcelain", "-uall")
}

// rotateAt calls hook in place of the nth move of the verb. later counts the moves after it.
func rotateAt(w *base.World, nth int, hook func(c base.Cmd, run func(base.Cmd) base.Out) base.Out) (later *int) {
	n, run := 0, w.Run
	later = new(int)
	w.Run = func(c base.Cmd) base.Out {
		if k := len(c.Argv); k < 3 || c.Argv[k-3] != "--" {
			return run(c)
		}
		if n++; n == nth {
			return hook(c, run)
		}
		if n > nth {
			*later++
		}
		return run(c)
	}
	return later
}

// A signal at any place in the moves puts every file back, on disk and in the index, and starts no later one.
func TestRotateSignal(t *testing.T) {
	paths := func(c base.Cmd) (from, to string) { return c.Argv[len(c.Argv)-2], c.Argv[len(c.Argv)-1] }
	for _, c := range []struct {
		name string
		nth  int
		do   func(c base.Cmd, run func(base.Cmd) base.Out) // what the move did before the signal
	}{
		{"before the first move", 1, func(base.Cmd, func(base.Cmd) base.Out) {}},
		{"between two moves", 2, func(base.Cmd, func(base.Cmd) base.Out) {}},
		{"after git moved a file, its answer lost", 1, func(c base.Cmd, run func(base.Cmd) base.Out) { run(c) }},
		{"after a file git does not track moved", 2, func(c base.Cmd, run func(base.Cmd) base.Out) { run(c) }},
		{"git moved the file and not yet the index", 3, func(c base.Cmd, _ func(base.Cmd) base.Out) {
			from, to := paths(c)
			if err := os.Rename(from, to); err != nil {
				t.Error(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := rotateWorld(t)
			before, x := rotateState(t, w), w
			ended := make(chan int, 1)
			later := rotateAt(&x, c.nth, func(cmd base.Cmd, run func(base.Cmd) base.Out) base.Out {
				c.do(cmd, run)
				ended <- base.EndOnSignal(w, "ai-dlc", 15)
				select {} // the verb's own command never answers after a signal
			})
			go func() { ended <- rotateRun(x, "--sprint", "s3", "--apply") }()
			select {
			case exit := <-ended:
				if exit != 143 {
					t.Fatalf("exit %d: %s", exit, ctl.Stderr())
				}
			case <-time.After(time.Minute):
				t.Fatal("the exit functions did not end")
			}
			after, stop := basetest.World(t) // w's own commands have stopped for good
			_ = stop
			after.Root, after.Cwd = w.Root, w.Root
			if got := rotateState(t, after); got != before {
				t.Errorf("before:\n%s\nafter:\n%s", before, got)
			}
			if *later != 0 || strings.Contains(ctl.Stdout(), "moved") || !strings.Contains(ctl.Stderr(), "is back in") {
				t.Errorf("%d later moves; %q %q", *later, ctl.Stdout(), ctl.Stderr())
			}
		})
	}
}

// With no signal every file is moved and stays moved when the program ends.
func TestRotateNoSignal(t *testing.T) {
	w, c := rotateWorld(t)
	if exit := rotateRun(w, "--sprint", "s3", "--apply"); exit != 0 || c.Stderr() != "" {
		t.Fatalf("%d %q", exit, c.Stderr())
	}
	live, _ := os.ReadDir(w.Root + "/" + outDir + rotateLive1)
	done, _ := os.ReadDir(w.Root + "/" + rotateArchive("s3"))
	if len(live) != 0 || len(done) != 3 {
		t.Errorf("%d left, %d moved", len(live), len(done))
	}
}

// A move that fails with no signal puts the others back; git's failure is no reason to move the file without it.
func TestRotateMoveFails(t *testing.T) {
	refuse := func(base.Cmd, func(base.Cmd) base.Out) base.Out { return base.Out{Exit: 128, Stderr: []byte("no")} }
	for _, c := range []struct {
		name string
		nth  int
		hook func(c base.Cmd, run func(base.Cmd) base.Out) base.Out
	}{
		{"mv refuses", 2, refuse}, {"git mv refuses", 3, refuse}, {"the first is refused", 1, refuse},
		{"mv says it moved and did not", 2, func(base.Cmd, func(base.Cmd) base.Out) base.Out { return base.Out{} }},
	} {
		w, ctl := rotateWorld(t)
		before, x := rotateState(t, w), w
		rotateAt(&x, c.nth, c.hook)
		if exit := rotateRun(x, "--sprint", "s3", "--apply"); exit != 1 || !strings.Contains(ctl.Stderr(), "HARD_BLOCK") || !strings.Contains(ctl.Stderr(), "is back in") {
			t.Errorf("%s: %d %q", c.name, exit, ctl.Stderr())
		}
		if got := rotateState(t, w); got != before || strings.Count(ctl.Stderr(), "HARD_BLOCK") != 1 {
			t.Errorf("%s:\n%s\nafter:\n%s", c.name, before, got)
		}
	}
}

// A file that comes to stand at a destination while the run is on its way is neither overwritten nor moved back.
func TestRotateDestinationAppears(t *testing.T) {
	w, c := rotateWorld(t)
	x, theirs := w, w.Root+"/"+rotateArchive("s3")+"b-"+rotateT2+".verdict.json"
	rotateAt(&x, 1, func(cmd base.Cmd, run func(base.Cmd) base.Out) base.Out {
		os.WriteFile(theirs, []byte("theirs"), 0o644)
		return run(cmd)
	})
	if exit := rotateRun(x, "--sprint", "s3", "--apply"); exit != 1 || !strings.Contains(c.Stderr(), "is back in") {
		t.Errorf("%d %q", exit, c.Stderr())
	}
	if b, _ := os.ReadFile(theirs); string(b) != "theirs" || get(t, w, outDir+rotateLive1+"b-"+rotateT2+".verdict.json") == "theirs" {
		t.Errorf("their file reads %q", b)
	}
}

// A file that changed on its way is put back; one that cannot be put back is named with its place.
func TestRotateRestoreFails(t *testing.T) {
	w, c := rotateWorld(t)
	x := w
	rotateAt(&x, 2, func(cmd base.Cmd, run func(base.Cmd) base.Out) base.Out {
		out := run(cmd)
		os.WriteFile(cmd.Argv[len(cmd.Argv)-1], []byte("cut"), 0o644)
		os.WriteFile(w.Root+"/.git/index.lock", nil, 0o644) // git can move nothing back
		return out
	})
	exit := rotateRun(x, "--sprint", "s3", "--apply")
	name := "a-" + rotateT1 + ".verdict.json"
	if want := name + " stands at: " + w.Root + "/" + rotateArchive("s3") + name; exit != 1 || !strings.Contains(c.Stderr(), "is not the file that was moved there") || !strings.Contains(c.Stderr(), "1 file(s) could not be put back") || !strings.Contains(c.Stderr(), want) {
		t.Errorf("%d %q", exit, c.Stderr())
	}
	if get(t, w, outDir+rotateLive1+"b-"+rotateT2+".verdict.json") != "cut" || get(t, w, rotateArchive("s3")+name) == "" {
		t.Errorf("the files:\n%s", tree(t, w))
	}
}

// The restore goes by the disk and the index, and touches no file that is in both places or in neither.
func TestRotateRestore(t *testing.T) {
	w, _ := basetest.World(t)
	step := func(n string, tracked bool) rotateStep {
		return rotateStep{Name: n, From: w.Root + "/from/" + n, To: w.Root + "/to/" + n, Tracked: tracked}
	}
	for _, f := range []string{"from/index", "from/disk", "from/here", "from/both", "to/both", "to/plain"} {
		put(t, w, f, f)
	}
	git(t, w, w.Root, "add", "from/index", "from/disk", "from/here")
	git(t, w, w.Root, "commit", "-qm", "x")
	git(t, w, w.Root, "mv", "from/index", "to/index")
	if err := os.Rename(w.Root+"/from/disk", w.Root+"/to/disk"); err != nil {
		t.Fatal(err)
	}
	left := rotateRestore(w, w.Root, []rotateStep{step("index", true), step("disk", true), step("here", true), step("plain", false), step("both", false), step("gone", false)})
	if len(left) != 2 || !strings.Contains(left[0], "gone stands at: neither") || !strings.Contains(left[1], "/from/both and ") {
		t.Errorf("left %q", left)
	}
	for _, f := range []string{"index", "disk", "here", "plain", "both"} {
		if get(t, w, filepath.Join("from", f)) == "" {
			t.Errorf("%s is not back", f)
		}
	}
	if s := git(t, w, w.Root, "status", "--porcelain", "-uno"); s != "" || get(t, w, "to/both") == "" {
		t.Errorf("git sees %q", s)
	}
}

// Once the exit function has begun, no move is set out on and the run is not said to be done; once the run is
// done, nothing is undone.
func TestRotateJournal(t *testing.T) {
	j := &rotateJournal{}
	if !j.intend(rotateStep{Name: "a"}) || len(j.stop()) != 1 || j.intend(rotateStep{Name: "b"}) || j.end() || len(j.stop()) != 1 {
		t.Errorf("stopped: %+v", j.steps)
	}
	j = &rotateJournal{}
	if !j.intend(rotateStep{Name: "a"}) || !j.end() || len(j.stop()) != 0 {
		t.Errorf("done: %+v", j.steps)
	}
}
