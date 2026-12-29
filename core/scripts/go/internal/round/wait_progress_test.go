package round

import (
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestWaitProgressRefusal(t *testing.T) {
	basetest.Beside(t)
	for _, state := range []string{"", "elsewhere/state"} {
		w, c := basetest.World(t)
		c.SetEnv(waitStateName(), state)
		waitLeaseTestPut(t, w.Root+"/work/log.txt", "x")
		waitLeaseTestPut(t, w.Root+"/-x/log.txt", "x")
		waitLeaseTestPut(t, w.Root+"/work/.git/HEAD", "x")
		waitLeaseTestPut(t, record.OutputDir(w)+"/plans/a.md", "x")
		waitLeaseTestPut(t, waitLeaseDir(w)+"/log.txt", "x")
		waitLeaseTestPut(t, waitCounterDir(w)+"/sub/log.txt", "x")
		waitLeaseTestPut(t, record.LeasePath(w), "1")
		for link, to := range map[string]string{
			"to-output": record.OutputDir(w), "to-state": waitStateDir(w), "to-root": w.Root, "to-work": w.Root + "/work",
		} {
			if err := os.Symlink(to, w.Root+"/work/"+link); err != nil {
				t.Fatal(err)
			}
		}
		for _, tc := range []struct{ path, why string }{
			{"work", ""}, {w.Root + "/work", ""}, {"work/log.txt", ""}, {"work/to-work/log.txt", ""},
			{"work/../work/", ""}, {record.OutputName + "/plans", ""},
			{"-x", "opens with a dash"}, {"./-x", ""},
			{waitStateDir(w), "is the state directory"},
			{w.Root, "is the state directory"}, {".", "is the state directory"}, {"/", "is the state directory"},
			{record.OutputName, "is the state directory"}, {record.OutputName + "/", "is the state directory"},
			{"work/../" + record.OutputName, "is the state directory"},
			{record.OutputName + "/plans/..", "is the state directory"},
			{"work/to-output/", "is the state directory"}, {"work/to-state/", "is the state directory"},
			{"work/to-output/.", "is the state directory"}, {"work/to-output/../work/..", "is the state directory"},
			{"work/to-root/" + record.OutputName, "is the state directory"},
			{"work/to-output", "is a link"}, {"work/to-work", "is a link"},
			{waitLeaseDir(w), "nothing is ever counted"}, {"work/.git", "nothing is ever counted"},
			{"work/.git/.", "nothing is ever counted"}, {record.LeasePath(w), "nothing is ever counted"},
			{waitLeaseDir(w) + "/log.txt", "is inside the directory"},
			{waitCounterDir(w) + "/sub", "is inside the directory"},
			{"work/none", "does not exist"}, {"none/none", "does not exist"}, {"", "does not exist"},
			{"work/log.txt/x", "cannot be read"}, {"/dev/null", "neither"},
		} {
			got := waitProgressRefusal(w, []string{tc.path})
			if (got == "") != (tc.why == "") || !strings.Contains(got, tc.why) {
				t.Errorf("state %q, path %q: %q, want %q", state, tc.path, got, tc.why)
			}
			if got != "" && !waitHasPrefix(got, WaitProgressPathFlag+" '"+tc.path+"' ") {
				t.Errorf("state %q, path %q: the refusal does not open with it: %q", state, tc.path, got)
			}
		}
		if state != "" {
			if got := waitProgressRefusal(w, []string{"work", "elsewhere"}); !strings.Contains(got, "'elsewhere' is the state directory") {
				t.Errorf("above the state directory, second in the list: %q", got)
			}
		}
		if got := waitProgressRefusal(w, nil); got != "" {
			t.Errorf("no path: %q", got)
		}
		// on a disk that reads both spellings as one directory, the other spelling is refused too
		other := w.Root + "/_BMAD-OUTPUT"
		if same, err := w.FS.SameFile(other, record.OutputDir(w)); err == nil && same {
			if got := waitProgressRefusal(w, []string{other}); !strings.Contains(got, "is the state directory") {
				t.Errorf("other letters: %q", got)
			}
		}
	}
	// the counters, or the lease, kept through a link: the place they lie in is not watched, its neighbour is
	for _, of := range []func(base.World) string{waitCounterDir, waitLeaseDir} {
		w, _ := basetest.World(t)
		waitLeaseTestPut(t, w.Root+"/x/beats/1", "1")
		waitLeaseTestPut(t, w.Root+"/y/1", "1")
		waitLeaseTestPut(t, record.OutputDir(w)+"/a", "1")
		if err := os.Symlink(w.Root+"/x/beats", of(w)); err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]string{"x": "holds the directory a wait keeps", "x/beats": "holds the directory a wait keeps", "x/beats/1": "is inside the directory", "y": ""} {
			if got := waitProgressRefusal(w, []string{path}); (got == "") != (want == "") || !strings.Contains(got, want) {
				t.Errorf("%s through a link, %s: %q", of(w), path, got)
			}
		}
	}
	// a state directory that is not there yet
	w, c := basetest.World(t)
	c.SetEnv(waitStateName(), "new/state")
	if got := waitProgressRefusal(w, []string{w.Root}); !strings.Contains(got, "is the state directory") {
		t.Errorf("above a directory still to be made: %q", got)
	}
}

// waitProgressTestAt sets a file's time.
func waitProgressTestAt(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// waitProgressTestMark puts a join's mark in place, last stamped at a time.
func waitProgressTestMark(t *testing.T, w base.World, key string, at time.Time) string {
	t.Helper()
	path := waitProgressMarkPath(w, key)
	waitLeaseTestPut(t, path, "")
	waitProgressTestAt(t, path, at)
	return path
}

func waitProgressTestTime(t *testing.T, path string) time.Time {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st.ModTime()
}

func TestWaitProgressSample(t *testing.T) {
	before := time.Now().Add(-time.Hour)
	mark, after := before.Add(time.Minute), before.Add(2*time.Minute)
	for _, tc := range []struct {
		what  string
		file  string // the one file written after the mark
		watch []string
		hit   string
	}{
		{"nothing written", "", []string{"tree"}, ""},
		{"a file deep in the tree", "tree/a/b/c.txt", []string{"tree"}, "tree/a/b/c.txt"},
		{"the second path", "tree/a/b/c.txt", []string{"other", "tree/a"}, "tree/a/b/c.txt"},
		{"a file watched itself", "other/log.txt", []string{"other/log.txt"}, "other/log.txt"},
		{"another file than the one watched", "other/x.txt", []string{"other/log.txt"}, ""},
		{"git's files", "tree/.git/index", []string{"tree"}, ""},
		{"a worktree's own counters", "tree/out/.wait-beats/12", []string{"tree"}, ""},
		{"a worktree's own lease", "tree/out/.beat-inflight", []string{"tree"}, ""},
		{"a worktree's own lease being written", "tree/out/..beat-inflight.ai-dlc-tmp123", []string{"tree"}, ""},
		{"behind a link", "outside/new.txt", []string{"tree"}, ""},
		{"watched through a link", "outside/new.txt", []string{"tree/link"}, ""},
		{"nothing there", "", []string{"none"}, ""},
	} {
		w, _ := basetest.World(t)
		for _, f := range []string{"tree/a/b/c.txt", "other/log.txt", "other/x.txt", "tree/.git/index", "tree/out/.wait-beats/12", "tree/out/.beat-inflight", "tree/out/..beat-inflight.ai-dlc-tmp123", "outside/new.txt"} {
			waitLeaseTestPut(t, w.Root+"/"+f, "x")
			at := before
			if f == tc.file {
				at = after
			}
			waitProgressTestAt(t, w.Root+"/"+f, at)
		}
		if err := os.Symlink(w.Root+"/outside", w.Root+"/tree/link"); err != nil {
			t.Fatal(err)
		}
		path := waitProgressTestMark(t, w, "k", mark)
		if got := waitProgressSample(w, tc.watch, "k"); got.Path != tc.hit || got.Moved != (tc.hit != "") {
			t.Errorf("%s: %+v, want %q", tc.what, got, tc.hit)
		}
		if at := waitProgressTestTime(t, path); !at.Equal(mark) {
			t.Errorf("%s: a look with no sleep after it moved the mark to %s", tc.what, at)
		}
	}
}

func TestWaitProgressRestamp(t *testing.T) {
	w, c := basetest.World(t)
	waitLeaseTestPut(t, w.Root+"/tree/a.txt", "x")
	if err := os.MkdirAll(waitCounterDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := waitProgressSample(w, []string{"tree"}, "k"); got.Moved {
		t.Errorf("no mark yet: %+v", got)
	}
	if _, err := os.Stat(waitProgressMarkPath(w, "k")); err == nil {
		t.Error("a look with no sleep after it made a mark")
	}
	if got := waitProgressTestStamped(w, waitProgressSample(w, []string{"tree"}, "k"), "k"); got.Moved {
		t.Errorf("the first mark: %+v", got)
	}
	if got := waitLeaseTestGet(waitCounterDir(w) + "/k.progress"); got != "" {
		t.Errorf("the mark holds %q", got)
	}
	waitProgressTestAt(t, w.Root+"/tree/a.txt", time.Now().Add(-time.Minute))
	waitProgressTestMark(t, w, "k", time.Now().Add(-time.Hour))
	for i, want := range []bool{true, false} { // the look that sees the file also moves the mark past it
		if got := waitProgressTestStamped(w, waitProgressSample(w, []string{"tree"}, "k"), "k"); got.Moved != want {
			t.Errorf("look %d: %+v", i+1, got)
		}
	}
	w.FS = &waitLeaseTestFS{FS: w.FS, no: waitProgressMarkPath(w, "k")}
	waitProgressTestStamped(w, waitProgressSample(w, []string{"tree"}, "k"), "k")
	if !strings.Contains(c.Stderr(), "cannot be written") {
		t.Errorf("said %q", c.Stderr())
	}
}

func TestWaitProgressTarget(t *testing.T) {
	w, _ := basetest.World(t)
	mark := time.Now().Add(-time.Hour)
	for _, f := range []string{"a.md", "b.md", "dir/in.md"} {
		waitLeaseTestPut(t, w.Root+"/"+f, "x")
		waitProgressTestAt(t, w.Root+"/"+f, mark.Add(-time.Minute))
	}
	waitProgressTestAt(t, w.Root+"/dir", mark.Add(time.Minute))
	if err := os.Symlink("a.md", w.Root+"/link.md"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"a", "b", "d", "n"} {
		waitProgressTestMark(t, w, key, mark)
	}
	waitProgressTestAt(t, w.Root+"/a.md", mark.Add(time.Minute))
	waitProgressTestAt(t, w.Root+"/dir/in.md", mark.Add(time.Minute))
	for _, tc := range []struct {
		target, key string
		want        bool
	}{{"a.md", "a", true}, {"b.md", "b", false}, {"dir", "d", false}, {"none.md", "n", false}, {"a.md", "no-mark", false}} {
		if got := waitProgressTarget(w, tc.target, tc.key); got.Moved != tc.want {
			t.Errorf("%s: %+v", tc.target, got)
		}
	}
	if got := waitProgressTestStamped(w, waitProgressTarget(w, "a.md", "a"), "a"); !got.Moved {
		t.Error("a.md has not moved")
	}
	if got := waitProgressTestStamped(w, waitProgressTarget(w, "a.md", "a"), "a"); got.Moved {
		t.Error("a.md moved twice by one write")
	}
	if at := waitProgressTestTime(t, waitProgressMarkPath(w, "b")); !at.Equal(mark) {
		t.Error("a look at one target moved another's mark")
	}
	// a link's own time decides, not the time of the file it leads to
	waitProgressTestMark(t, w, "l", time.Now().Add(time.Minute))
	waitProgressTestAt(t, w.Root+"/a.md", time.Now().Add(time.Hour))
	if got := waitProgressTarget(w, "link.md", "l"); got.Moved {
		t.Error("a link moved because its file did")
	}
}

// waitProgressTestStamped is a look with a sleep after it: the mark is put to now once the look is done.
func waitProgressTestStamped(w base.World, seen waitProgressSeen, key string) waitProgressSeen {
	waitProgressStamp(w, key)
	return seen
}
