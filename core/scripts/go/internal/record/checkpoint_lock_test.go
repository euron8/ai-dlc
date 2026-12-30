package record_test

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const checkpointContenders = 20

// checkpointPatient makes a World wait an hour for a lock instead of ten seconds, longer than Go lets the package run, so that how long the
// box takes to schedule twenty processes never decides a test.
func checkpointPatient(w base.World) base.World {
	take := w.Lock
	w.Lock = func(l base.LockSpec) (func(), error) {
		l.Wait = time.Hour
		return take(l)
	}
	return w
}

// checkpointContend starts this test binary twenty times, each running the named test as contender i on
// root, lets them all go at once when the last one is ready, and calls watch until all have ended.
func checkpointContend(t *testing.T, test, root string, watch func()) {
	t.Helper()
	pipe := func() (r, w *os.File) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		return r, w
	}
	goR, goW := pipe() // contenders wait for its end
	readyR, readyW := pipe()
	ended := make(chan error, checkpointContenders)
	for i := 0; i < checkpointContenders; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^"+test+"$")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "AI_DLC_CHECKPOINT_CONTENDER="+strconv.Itoa(i), "AI_DLC_PROJECT_ROOT="+root)
		cmd.Stdin, cmd.Stderr, cmd.ExtraFiles = goR, os.Stderr, []*os.File{readyW}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go func() { ended <- cmd.Wait() }()
	}
	goR.Close()
	readyW.Close()
	ready, err := io.ReadAll(readyR) // ends when every contender has closed its end
	if err != nil || len(ready) != checkpointContenders {
		t.Errorf("%d contenders of %d got ready (%v)", len(ready), checkpointContenders, err)
	}
	readyR.Close()
	goW.Close()
	for left := checkpointContenders; left > 0; {
		select {
		case err := <-ended:
			left--
			if err != nil {
				t.Errorf("a contender: %v", err)
			}
		default:
			watch()
		}
	}
}

// checkpointContender is this process's number, and its World, when it was started as a contender. It
// returns once every contender is ready.
func checkpointContender() (int, base.World, bool) {
	s := os.Getenv("AI_DLC_CHECKPOINT_CONTENDER")
	if s == "" {
		return 0, base.World{}, false
	}
	i, _ := strconv.Atoi(s)
	w := checkpointPatient(base.RealWorld())
	ready := os.NewFile(3, "ready")
	ready.Write([]byte("r"))
	ready.Close()
	io.Copy(io.Discard, os.Stdin)
	return i, w, true
}

// checkpointDeadPid is a pid that no process has: above the largest macOS and Linux give out, and the largest a lock's reader takes. The
// pid of a process that has ended can be given to a later one, and a lock planted with it would then be held.
const checkpointDeadPid = 1 << 30

func checkpointPlantLock(t *testing.T, dir string, pid int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pid"), []byte(strconv.Itoa(pid)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

var checkpointRowRE = regexp.MustCompile(`^c[0-9]+\tPASS\t[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\tby [0-9]+$`)

// Twenty processes each record another check at one nonce, behind a lock a dead process left. All twenty
// rows are there afterwards, and whoever read the ledger meanwhile saw whole rows, never fewer than before.
func TestCheckpointManyPuts(t *testing.T) {
	if i, w, ok := checkpointContender(); ok {
		_, _, err := record.CheckpointRecord(w, checkpointN, fmt.Sprintf("c%d", i), "PASS", fmt.Sprintf("by %d", i))
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	w, _ := basetest.World(t)
	checkpointPlantLock(t, record.CheckpointLedgerLock(w, checkpointN).Dir, checkpointDeadPid)
	seen, looks := 0, 0
	look := func() {
		b, err := os.ReadFile(record.CheckpointLedgerPath(w, checkpointN))
		if os.IsNotExist(err) && seen == 0 {
			return
		}
		looks++
		if err != nil {
			t.Fatalf("the ledger went away: %v", err)
		}
		if !strings.HasSuffix(string(b), "\n") {
			t.Fatalf("a half-written ledger: %q", b)
		}
		lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
		for _, l := range lines {
			if !checkpointRowRE.MatchString(l) {
				t.Fatalf("a half-written row: %q", l)
			}
		}
		if len(lines) < seen {
			t.Fatalf("%d rows after %d", len(lines), seen)
		}
		seen = len(lines)
	}
	checkpointContend(t, "TestCheckpointManyPuts", w.Root, look)
	look()
	rows, err := record.CheckpointRows(w, checkpointN)
	if err != nil || len(rows) != checkpointContenders || looks == 0 {
		t.Errorf("%d rows of %d after %d looks (%v)", len(rows), checkpointContenders, looks, err)
	}
	checkpointOnlyFiles(t, w, checkpointN+".tsv")
}

// checkpointOnlyFiles fails when the directory holds a lock or a temporary file. The lock breaker's own
// sibling file stays by design.
func checkpointOnlyFiles(t *testing.T, w base.World, want ...string) {
	t.Helper()
	ents, err := os.ReadDir(record.CheckpointDir(w))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".lock.break") {
			got = append(got, e.Name())
		}
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("the directory holds %v, want %v", got, want)
	}
}

// Ten processes open a fresh gate while ten record at the nonce that was left. Whatever the order, the
// fresh gate is the open one at the end.
func TestCheckpointOpenAgainstReopen(t *testing.T) {
	if i, w, ok := checkpointContender(); ok {
		var err error
		if i%2 == 0 {
			err = record.CheckpointOpenGate(w, checkpointM)
		} else {
			_, _, err = record.CheckpointRecord(w, checkpointN, fmt.Sprintf("c%d", i), "PASS", "")
		}
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	w, _ := basetest.World(t)
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	checkpointPlant(t, w, "STEP", "b\ts\n")
	checkpointPlantLock(t, record.CheckpointMarkersLock(w).Dir, checkpointDeadPid)
	checkpointContend(t, "TestCheckpointOpenAgainstReopen", w.Root, func() {
		if state, _, err := record.CheckpointBusy(w); state == record.CheckpointIdle || err != nil {
			t.Fatalf("a gate was under way throughout; busy said %q %v", state, err)
		}
	})
	checkpointWant(t, w, map[string]string{"OPEN": checkpointM + "\n", "LEFT": "<absent>"})
	if rows, err := record.CheckpointRows(w, checkpointN); len(rows) != checkpointContenders/2 || err != nil {
		t.Errorf("%d rows, %v", len(rows), err)
	}
	checkpointOnlyFiles(t, w, "OPEN", "STEP", checkpointN+".tsv")
}

// checkpointBefore is w, except that act runs once just before the named lock is taken.
func checkpointBefore(w base.World, dir string, act func()) base.World {
	take, done := w.Lock, false
	w.Lock = func(l base.LockSpec) (func(), error) {
		if l.Dir == dir && !done {
			done = true
			act()
		}
		return take(l)
	}
	return w
}

// The same meeting at the one point where it could go wrong: another process acts after a verb looked and
// before it got the lock.
func TestCheckpointLooksAgainUnderTheLock(t *testing.T) {
	w, _ := basetest.World(t)
	markers, ledger := record.CheckpointMarkersLock(w).Dir, record.CheckpointLedgerLock(w, checkpointN).Dir

	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	checkpointMust(t, checkpointBefore(w, markers, func() { checkpointMust(t, w, "", "open", "--nonce", checkpointM) }),
		"", "put", "--nonce", checkpointN, "1", "PASS")
	checkpointWant(t, w, map[string]string{"OPEN": checkpointM + "\n", "LEFT": "<absent>"})

	checkpointMust(t, checkpointBefore(w, ledger, func() { checkpointMust(t, w, "", "put", "--nonce", checkpointN, "2", "PASS") }),
		"", "put", "--nonce", checkpointN, "3", "PASS")
	checkpointMust(t, w, "1,2,3\n", "done", "--nonce", checkpointN)

	checkpointRefused(t, checkpointBefore(w, markers, func() { checkpointMust(t, w, "", "open", "--nonce", checkpointN) }),
		checkpointN, "close", "--nonce", checkpointM)
	checkpointMust(t, w, checkpointN+"\n", "current")

	left, err := record.CheckpointLeave(checkpointBefore(w, markers, func() { checkpointMust(t, w, "", "open", "--nonce", checkpointM) }),
		record.CheckpointLeaving{Nonce: checkpointN, LeftTo: "b", GateStep: "a", Session: "s"})
	if left || err != nil {
		t.Errorf("left a gate that was replaced meanwhile: %v %v", left, err)
	}
	checkpointWant(t, w, map[string]string{"OPEN": checkpointM + "\n", "LEFT": "<absent>", "STEP": "<absent>"})
}

// checkpointMeetFS runs act once, just before the marker LEFT is read by someone who does not hold the
// markers' lock.
type checkpointMeetFS struct {
	base.FS
	lock string
	act  *func()
}

func (f checkpointMeetFS) ReadFile(path string) ([]byte, error) {
	if _, err := os.Stat(f.lock); os.IsNotExist(err) && filepath.Base(path) == "LEFT" && *f.act != nil {
		act := *f.act
		*f.act = nil
		act()
	}
	return f.FS.ReadFile(path)
}

// A put opens a left gate again while its close is looking at the markers. Whichever is first, the gate is
// closed when the close answers.
func TestCheckpointCloseMeetsReopen(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	meet := w
	act := func() { checkpointMust(t, w, "", "put", "--nonce", checkpointN, "1", "PASS") }
	meet.FS = checkpointMeetFS{w.FS, record.CheckpointMarkersLock(w).Dir, &act}
	checkpointMust(t, meet, "", "close", "--nonce", checkpointN)
	checkpointWant(t, w, map[string]string{"OPEN": "<absent>", "LEFT": "<absent>"})
}

// checkpointWatchFS notes which locks are held at each write.
type checkpointWatchFS struct {
	base.FS
	held map[string]bool
	log  *[]string
}

func (f checkpointWatchFS) note(path string) {
	var held []string
	for d := range f.held {
		held = append(held, filepath.Base(d))
	}
	*f.log = append(*f.log, filepath.Base(path)+" under "+strings.Join(held, "+"))
}

func (f checkpointWatchFS) WriteFile(path string, data []byte, mode uint32) error {
	f.note(path)
	return f.FS.WriteFile(path, data, mode)
}

func (f checkpointWatchFS) Remove(path string) error {
	f.note(path)
	return f.FS.Remove(path)
}

// Every write is made under its own lock and never under both.
func TestCheckpointWritesUnderOneLock(t *testing.T) {
	w, _ := basetest.World(t)
	var log []string
	held := map[string]bool{}
	w.FS = checkpointWatchFS{w.FS, held, &log}
	take := w.Lock
	w.Lock = func(l base.LockSpec) (func(), error) {
		unlock, err := take(l)
		if err != nil {
			return nil, err
		}
		held[l.Dir] = true
		return func() { delete(held, l.Dir); unlock() }, nil
	}
	checkpointMust(t, w, "", "open", "--nonce", checkpointN)
	if left, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: checkpointN, LeftTo: "b", GateStep: "a", Session: "s"}); !left || err != nil {
		t.Fatal(left, err)
	}
	checkpointMust(t, w, "", "put", "--nonce", checkpointN, "1", "PASS")
	checkpointMust(t, w, "", "close", "--nonce", checkpointN)
	m, tsv := " under markers.lock", checkpointN+".tsv"
	want := []string{"OPEN" + m, "LEFT" + m, // open
		"LEFT" + m, "OPEN" + m, "STEP" + m, // leave
		tsv + " under " + tsv + ".lock", "STEP" + m, "OPEN" + m, "LEFT" + m, // put and re-open
		"OPEN" + m} // close
	if strings.Join(log, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(log, "\n"), strings.Join(want, "\n"))
	}
}

// A dead holder's lock does not stop a put; a live one's is kept, and the put refuses and writes nothing.
func TestCheckpointLeftBehindLock(t *testing.T) {
	w, c := basetest.World(t)
	take := w.Lock
	w.Lock = func(l base.LockSpec) (func(), error) {
		if l.Wait != 10*time.Second {
			t.Errorf("%s waits %s", l.Dir, l.Wait)
		}
		l.Wait = 0
		return take(l)
	}
	dir := record.CheckpointLedgerLock(w, checkpointN).Dir
	const pid = 424242
	c.SetAlive(pid, basetest.Start)
	checkpointPlantLock(t, dir, pid)
	checkpointRefused(t, w, dir, "put", "--nonce", checkpointN, "1", "PASS")
	checkpointWant(t, w, map[string]string{checkpointN + ".tsv": "<absent>"})
	checkpointMust(t, w, "", "put", "--nonce", checkpointM, "1", "PASS")
	c.SetDead(pid)
	checkpointMust(t, w, "", "put", "--nonce", checkpointN, "1", "PASS")
	checkpointMust(t, w, "1\n", "done", "--nonce", checkpointN)
}

// A put opens a left gate again after a step entry looked and before it writes: STEP stays on the gate's step.
func TestCheckpointStepWriteLooksUnderTheLock(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	checkpointPlant(t, w, "STEP", "b\ts\n")
	meet := checkpointBefore(w, record.CheckpointMarkersLock(w).Dir, func() { checkpointMust(t, w, "", "put", "--nonce", checkpointN, "1", "PASS") })
	if err := record.CheckpointStepWrite(meet, "c", "s"); err != nil {
		t.Fatal(err)
	}
	checkpointWant(t, w, map[string]string{"OPEN": checkpointN + "\n", "STEP": "a\ts\n"})
}

// The same for the note: a LEFT that a re-open took away does not come back.
func TestCheckpointLeftNoteLooksUnderTheLock(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	meet := checkpointBefore(w, record.CheckpointMarkersLock(w).Dir, func() { checkpointMust(t, w, "", "put", "--nonce", checkpointN, "1", "PASS") })
	if noted, err := record.CheckpointLeftNote(meet, checkpointN); noted || err != nil {
		t.Errorf("noted %v, %v", noted, err)
	}
	checkpointWant(t, w, map[string]string{"OPEN": checkpointN + "\n", "LEFT": "<absent>"})
}

// Another gate is left after the caller read LEFT: the lead was not told of that one, so it is not marked.
func TestCheckpointLeftNoteKeepsANewerLeave(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	meet := checkpointBefore(w, record.CheckpointMarkersLock(w).Dir, func() {
		checkpointMust(t, w, "", "open", "--nonce", checkpointM)
		if left, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: checkpointM, LeftTo: "d", GateStep: "c"}); !left || err != nil {
			t.Fatal(left, err)
		}
	})
	if noted, err := record.CheckpointLeftNote(meet, checkpointN); noted || err != nil {
		t.Errorf("noted %v, %v", noted, err)
	}
	checkpointWant(t, w, map[string]string{"LEFT": checkpointM + "\td\tc\n"})
	if noted, err := record.CheckpointLeftNote(w, checkpointM); !noted || err != nil {
		t.Errorf("its own nonce: noted %v, %v", noted, err)
	}
	checkpointWant(t, w, map[string]string{"LEFT": checkpointM + "\td\tc\tnoted\n"})
}
