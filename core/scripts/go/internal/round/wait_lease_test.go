package round

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/basetest/routine"
	"ai-dlc/internal/record"
)

const waitLeaseTestPid = 900001 // another wait's process

// waitLeaseTestWorld is a World whose clock starts at the real time, as the files' times do.
func waitLeaseTestWorld(t *testing.T) (base.World, *basetest.Control) {
	w, c := basetest.World(t)
	c.SetNow(time.Now())
	return w, c
}

func waitLeaseTestPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// waitLeaseTestGet is a file's text; "<none>" when it is not there.
func waitLeaseTestGet(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "<none>"
	}
	return string(data)
}

func waitLeaseTestReg(w base.World, pid int) string {
	return waitLeaseDir(w) + "/" + waitLeaseRegName(pid)
}

func waitLeaseTestText(until int64, pid int) string {
	return strconv.FormatInt(until, 10) + " " + strconv.Itoa(pid)
}

// waitLeaseTestSibling puts another running wait beside this one and gives the second its registration runs out.
func waitLeaseTestSibling(t *testing.T, w base.World, c *basetest.Control, pid int) int64 {
	t.Helper()
	until := w.Now().Unix() + 25
	path := waitLeaseTestReg(w, pid)
	waitLeaseTestPut(t, path, strconv.FormatInt(until, 10))
	if err := os.Chtimes(path, w.Now(), w.Now()); err != nil { // written now by the test's clock, however late it is
		t.Fatal(err)
	}
	c.SetAlive(pid, w.Now().Add(-time.Minute))
	return until
}

func TestWaitLeaseOpenWritesBothFilesAtTheRoot(t *testing.T) {
	for _, state := range []string{"", "elsewhere", "/"} {
		w, c := waitLeaseTestWorld(t)
		if state == "/" {
			state = t.TempDir()
		}
		c.SetEnv(waitStateName(), state)
		now := w.Now().Unix()
		l := waitLeaseOpen(w, 10)
		if got := waitLeaseTestGet(record.LeasePath(w)); got != waitLeaseTestText(now+30, w.Pid) {
			t.Errorf("state %q: the lease is %q", state, got)
		}
		if got := waitLeaseTestGet(waitLeaseTestReg(w, w.Pid)); got != strconv.FormatInt(now+30, 10) {
			t.Errorf("state %q: the registration is %q", state, got)
		}
		if waitLeaseDir(w) != w.Root+"/"+record.OutputName+"/"+waitBeatsName {
			t.Errorf("state %q: registrations in %s", state, waitLeaseDir(w))
		}
		if state != "" {
			if _, err := os.Stat(waitStateDir(w)); state == "elsewhere" && err == nil {
				t.Errorf("state %q: the hold wrote there", state)
			}
		}
		c.Advance(10 * time.Second)
		l.Stamp()
		if got := waitLeaseTestGet(record.LeasePath(w)); got != waitLeaseTestText(now+40, w.Pid) {
			t.Errorf("state %q: after a poll the lease is %q", state, got)
		}
		l.Close()
		if a, b := waitLeaseTestGet(record.LeasePath(w)), waitLeaseTestGet(waitLeaseTestReg(w, w.Pid)); a != "<none>" || b != "<none>" {
			t.Errorf("state %q: after the end: lease %q, registration %q", state, a, b)
		}
		if c.Stderr() != "" {
			t.Errorf("state %q: said %q", state, c.Stderr())
		}
	}
}

func TestWaitLeaseEndsThroughAtExit(t *testing.T) {
	w, _ := waitLeaseTestWorld(t)
	var exit func(base.World)
	held := w
	held.AtExit = func(f func(base.World)) {
		exit = f
		if got := waitLeaseTestGet(record.LeasePath(w)); got != "<none>" {
			t.Errorf("the lease was written before the function that ends it was given: %q", got)
		}
	}
	waitLeaseOpen(held, 10)
	if got := waitLeaseTestGet(record.LeasePath(w)); got == "<none>" {
		t.Fatal("no lease")
	}
	exit(w)
	if a, b := waitLeaseTestGet(record.LeasePath(w)), waitLeaseTestGet(waitLeaseTestReg(w, w.Pid)); a != "<none>" || b != "<none>" {
		t.Errorf("after the exit function: lease %q, registration %q", a, b)
	}

	// told to stop before the first stamp: nothing is written
	w, _ = waitLeaseTestWorld(t)
	stopped := w
	stopped.AtExit = func(f func(base.World)) { f(w) }
	waitLeaseOpen(stopped, 10)
	if a, b := waitLeaseTestGet(record.LeasePath(w)), waitLeaseTestGet(waitLeaseTestReg(w, w.Pid)); a != "<none>" || b != "<none>" {
		t.Errorf("stopped before the stamp: lease %q, registration %q", a, b)
	}
}

func TestWaitLeaseFoundOnStamp(t *testing.T) {
	basetest.Beside(t)
	for _, tc := range []struct {
		what string
		pid  string // what follows the second in the lease found; "" for a lease of one field
		left int64  // how long it still runs
		set  func(t *testing.T, w base.World, c *basetest.Control)
		take bool
	}{
		{"live and names no process", "", 20, nil, false},
		{"run out and names no process", "", 0, nil, true},
		{"live and its process cannot be read", " x", 20, nil, true},
		{"held by a running wait", " 900001", 20, func(t *testing.T, w base.World, c *basetest.Control) {
			waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
		}, false},
		{"held by a process that is gone", " 900001", 20, func(t *testing.T, w base.World, c *basetest.Control) {
			waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
			c.SetDead(waitLeaseTestPid)
		}, true},
		{"held by a process with no registration", " 900001", 20, func(t *testing.T, w base.World, c *basetest.Control) {
			c.SetAlive(waitLeaseTestPid, w.Now().Add(-time.Minute))
		}, true},
		{"held by a process whose registration ran out", " 900001", 20, func(t *testing.T, w base.World, c *basetest.Control) {
			waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
			waitLeaseTestPut(t, waitLeaseTestReg(w, waitLeaseTestPid), strconv.FormatInt(w.Now().Unix(), 10))
		}, true},
		{"its process id was given to a later process", " 900001", 20, func(t *testing.T, w base.World, c *basetest.Control) {
			waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
			c.SetAlive(waitLeaseTestPid, w.Now().Add(5*time.Second))
		}, true},
		{"run out, its holder running", " 900001", 0, func(t *testing.T, w base.World, c *basetest.Control) {
			waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
		}, true},
	} {
		w, c := waitLeaseTestWorld(t)
		found := strconv.FormatInt(w.Now().Unix()+tc.left, 10) + tc.pid
		waitLeaseTestPut(t, record.LeasePath(w), found)
		if tc.set != nil {
			tc.set(t, w, c)
		}
		want := found
		if tc.take {
			want = waitLeaseTestText(w.Now().Unix()+30, w.Pid)
		}
		l := waitLeaseOpen(w, 10)
		if got := waitLeaseTestGet(record.LeasePath(w)); got != want {
			t.Errorf("%s: the lease is %q, want %q", tc.what, got, want)
		}
		l.Close()
		if tc.take {
			continue
		}
		if got := waitLeaseTestGet(record.LeasePath(w)); got != found {
			t.Errorf("%s: after the end the lease is %q, want %q", tc.what, got, found)
		}
	}
}

func TestWaitLeaseIsHandedToARunningWait(t *testing.T) {
	w, c := waitLeaseTestWorld(t)
	l := waitLeaseOpen(w, 10)
	// in the order of the names: a name that gives no process, one that is gone, one that ran out, a later
	// process under the id, and the one that is running
	waitLeaseTestPut(t, waitLeaseDir(w)+"/.lease-0x", strconv.FormatInt(w.Now().Unix()+99, 10))
	waitLeaseTestSibling(t, w, c, 100001)
	c.SetDead(100001)
	waitLeaseTestSibling(t, w, c, 100002)
	waitLeaseTestPut(t, waitLeaseTestReg(w, 100002), strconv.FormatInt(w.Now().Unix(), 10))
	waitLeaseTestSibling(t, w, c, 100003)
	c.SetAlive(100003, w.Now().Add(5*time.Second))
	until := waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
	l.Close()
	if got := waitLeaseTestGet(record.LeasePath(w)); got != waitLeaseTestText(until, waitLeaseTestPid) {
		t.Errorf("the lease is %q", got)
	}
	names, _ := w.FS.ReadDir(waitLeaseDir(w))
	if len(names) != 1 || names[0] != waitLeaseRegName(waitLeaseTestPid) {
		t.Errorf("registrations left: %q", names)
	}
}

func TestWaitLeaseThatCannotBeHandedOverGoes(t *testing.T) {
	w, c := waitLeaseTestWorld(t)
	fail := &waitLeaseTestFS{FS: w.FS}
	w.FS = fail
	l := waitLeaseOpen(w, 10)
	waitLeaseTestSibling(t, w, c, waitLeaseTestPid)
	fail.no = record.LeasePath(w)
	l.Close()
	if got := waitLeaseTestGet(record.LeasePath(w)); got != "<none>" {
		t.Errorf("the lease is %q", got)
	}
	if !strings.Contains(c.Stderr(), "cannot hand the lease") {
		t.Errorf("said %q", c.Stderr())
	}
}

func (f *waitLeaseTestFS) Remove(path string) error {
	if f.before != nil {
		f.before()
	}
	return f.FS.Remove(path)
}

// waitLeaseTestFS refuses to write one path, counts the writes, and calls a function before each and before each removal.
type waitLeaseTestFS struct {
	base.FS
	no     string
	before func()
	mu     sync.Mutex
	writes int
}

func (f *waitLeaseTestFS) WriteFile(path string, data []byte, mode uint32) error {
	f.mu.Lock()
	f.writes++
	f.mu.Unlock()
	if f.before != nil {
		f.before()
	}
	if path == f.no {
		return os.ErrPermission
	}
	return f.FS.WriteFile(path, data, mode)
}

func TestWaitLeaseNothingIsWrittenAfterTheEnd(t *testing.T) {
	w, _ := waitLeaseTestWorld(t)
	spy := &waitLeaseTestFS{FS: w.FS}
	w.FS = spy
	l := waitLeaseOpen(w, 10)
	l.Close()
	n := spy.writes
	l.Stamp()
	if spy.writes != n {
		t.Error("a stamp after the end wrote")
	}
	// the second end leaves alone a lease this process id holds by then
	later := waitLeaseTestText(w.Now().Unix()+30, w.Pid)
	waitLeaseTestPut(t, record.LeasePath(w), later)
	l.Close()
	if got := waitLeaseTestGet(record.LeasePath(w)); got != later {
		t.Errorf("the second end did something: %q", got)
	}
}

// A stamp and the end change files only with the hold's lock taken, and an end that comes during a stamp waits until the stamp is over.
func TestWaitLeaseEndWaitsForAStampUnderWay(t *testing.T) {
	w, _ := waitLeaseTestWorld(t)
	spy := &waitLeaseTestFS{FS: w.FS}
	w.FS = spy
	l := waitLeaseOpen(w, 10)
	end, ended := make(chan routine.ID, 1), make(chan struct{})
	changes, started := 0, false
	spy.before = func() {
		changes++
		if l.mu.TryLock() {
			l.mu.Unlock()
			t.Errorf("change %d of a file is made without the lock", changes)
		}
		if changes > 1 {
			return
		}
		started = true
		go func() {
			defer close(ended)
			end <- routine.Self()
			l.Close()
		}()
		if !(<-end).WaitsBefore(routine.Mutex, ended) {
			t.Error("the end did not wait for the stamp")
		}
	}
	l.Stamp()
	if !started {
		t.Fatal("the stamp changed no file")
	}
	<-ended
	if a, b := waitLeaseTestGet(record.LeasePath(w)), waitLeaseTestGet(waitLeaseTestReg(w, w.Pid)); a != "<none>" || b != "<none>" {
		t.Errorf("lease %q, registration %q", a, b)
	}
}

func TestWaitLeaseThatIsNoPlainFileIsNotOpened(t *testing.T) {
	w, c := waitLeaseTestWorld(t)
	if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(record.LeasePath(w), 0o644); err != nil {
		t.Skip(err)
	}
	basetest.NoPipe(t, &w)
	waitLeaseOpen(w, 10)
	if st, err := os.Lstat(record.LeasePath(w)); err != nil || st.Mode()&os.ModeNamedPipe == 0 || !strings.Contains(c.Stderr(), "so it is left as it is") {
		t.Errorf("it does not stay: %v %v, said %q", st, err, c.Stderr())
	}
}
