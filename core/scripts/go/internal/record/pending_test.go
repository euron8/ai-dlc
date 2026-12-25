package record_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestPendingOverlap(t *testing.T) {
	w, c := basetest.World(t)
	dir := filepath.Join(w.Root, "_bmad-output", ".gate-pending")
	h, err := record.PendingMark(w, "recover", "s", "mine")
	if err == nil || h.File != "" || !record.PendingOverlap(w, h) {
		t.Errorf("no state directory: %+v %v; a hold with no marker keeps the long wait", h, err)
	}
	if _, err := os.Stat(filepath.Dir(dir)); err == nil {
		t.Error("the state directory was created")
	}
	os.Mkdir(filepath.Dir(dir), 0o755)
	if h, err := record.PendingMark(w, "recover", "s/x", "mine"); err == nil || h.File != "" {
		t.Errorf("a session id that is no word: %+v", h)
	}
	if h, err = record.PendingMark(w, "recover", "s", "mine"); err != nil {
		t.Fatal(err)
	}
	now := w.Now().Unix()
	if b, _ := os.ReadFile(filepath.Join(dir, "s.mine.recover")); string(b) != fmt.Sprintf("%d %d\n", w.Pid, now) {
		t.Errorf("the marker holds %q", b)
	}
	if record.PendingOverlap(w, h) {
		t.Error("this call's own marker counts")
	}
	c.SetAlive(501, w.Now().Add(-time.Hour))
	c.SetAlive(502, w.Now().Add(time.Hour)) // a later process that was given a dead hook's pid
	for _, m := range []struct {
		name, text string
		want       bool
	}{
		{"s.mine.advisor", fmt.Sprintf("501 %d\n", now), false},
		{"other.b.recover", fmt.Sprintf("501 %d\n", now), false},
		{"s.b.recover", fmt.Sprintf("500 %d\n", now), false},
		{"s.b.recover", fmt.Sprintf("502 %d\n", now), false},
		{"s.b.recover", fmt.Sprintf("501 %d\n", now-305), false},
		{"s.b.recover", "501\n", false},
		{"s.b.recover", fmt.Sprintf("501 %d\n", now-304), true},
		{"s.b.advisor", fmt.Sprintf("501 %d\n", now), true}, // another gate, another call: held all the same
	} {
		file := filepath.Join(dir, m.name)
		protectedPut(t, file, m.text)
		if got := record.PendingOverlap(w, h); got != m.want {
			t.Errorf("%s %q: %v", m.name, m.text, got)
		}
		os.Remove(file)
	}
	protectedPut(t, filepath.Join(dir, "s.b.recover"), fmt.Sprintf("501 %d\n", now))
	if !record.PendingOverlap(w, h) {
		t.Error("a live marker is missed")
	}
	c.SetDead(501)
	if record.PendingOverlap(w, h) {
		t.Error("the marker counts after its process died")
	}
	if err := record.PendingClear(w, h); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(h.File); err == nil {
		t.Error("the marker is still there")
	}
	if err := record.PendingClear(w, h); err != nil {
		t.Errorf("a second clear: %v", err)
	}
	os.RemoveAll(dir)
	if !record.PendingOverlap(w, h) {
		t.Error("a marker directory that cannot be read keeps the long wait")
	}
}

// pendingMarked makes the state directory and marks one call.
func pendingMarked(t *testing.T, w base.World) record.PendingHold {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(w.Root, "_bmad-output"), 0o755); err != nil {
		t.Fatal(err)
	}
	h, err := record.PendingMark(w, "recover", "s", "mine")
	if err != nil || h.File == "" {
		t.Fatalf("mark: %+v %v", h, err)
	}
	if _, err := os.Stat(h.File); err != nil {
		t.Fatalf("control, the marker is there after the mark: %v", err)
	}
	return h
}

// A hook that a signal ends while it holds a call leaves no marker: the others would wait on it.
func TestPendingMarkerGoesWhenASignalEndsTheHook(t *testing.T) {
	w, c := basetest.World(t)
	// The verb's World gets an FS of its own, whose removals are refused: the exit function has to work
	// through the World it is handed.
	refused := 1 << 30
	w.FS = pendingFailingFS{FS: w.FS, fail: &refused}
	h := pendingMarked(t, w)
	if exit := base.EndOnSignal(w, "ai-dlc-hook", 15); exit != 143 {
		t.Errorf("exit %d, want 143", exit)
	}
	if _, err := os.Stat(h.File); err == nil {
		t.Error("the marker is still there after the signal")
	}
	if refused != 1<<30 {
		t.Errorf("the exit function removed through the verb's World (%d times)", 1<<30-refused)
	}
	if c.Stderr() != "" {
		t.Errorf("the undoing wrote %q", c.Stderr())
	}
}

// A verb that returns, or panics, without clearing its marker leaves none either.
func TestPendingMarkerGoesWhenTheVerbReturns(t *testing.T) {
	for _, panics := range []bool{false, true} {
		w, _ := basetest.World(t)
		var file string
		basetest.Stub(t, "pending probe", func(w base.World, _ []string) base.Result {
			file = pendingMarked(t, w).File
			if panics {
				panic("the hook crashed")
			}
			return base.Result{}
		})
		exit := base.RunProgram(w, "ai-dlc", []string{"pending", "probe"})
		if want := map[bool]int{false: 0, true: 2}[panics]; exit != want {
			t.Errorf("panics %v: exit %d, want %d", panics, exit, want)
		}
		if _, err := os.Stat(file); file == "" || err == nil {
			t.Errorf("panics %v: the marker %q is still there after the verb", panics, file)
		}
	}
}

// pendingEndingFS ends the process, as a signal does, at the moment the marker's directory is made: after
// the removal was registered and before the marker is written.
type pendingEndingFS struct {
	base.FS
	dir string
	end func()
}

func (f pendingEndingFS) Mkdir(p string, mode uint32) error {
	err := f.FS.Mkdir(p, mode)
	if p == f.dir {
		f.end()
	}
	return err
}

// A signal that comes before the marker is written leaves no marker: the write does not happen once the
// removal has run.
func TestPendingMarkNotWrittenOnceTheProcessEnds(t *testing.T) {
	w, _ := basetest.World(t)
	if err := os.MkdirAll(filepath.Join(w.Root, "_bmad-output"), 0o755); err != nil {
		t.Fatal(err)
	}
	ended := 0
	real := w.FS
	w.FS = pendingEndingFS{FS: real, dir: record.PendingDir(w), end: func() {
		ended++
		base.EndOnSignal(w, "ai-dlc-hook", 15)
	}}
	h, err := record.PendingMark(w, "recover", "s", "mine")
	if ended != 1 {
		t.Fatalf("control: the process was ended %d times during the mark", ended)
	}
	if err == nil || h.File != "" {
		t.Errorf("a mark after the end: %+v %v", h, err)
	}
	if names, _ := os.ReadDir(record.PendingDir(w)); len(names) != 0 {
		t.Errorf("markers left: %v", names)
	}
	if !record.PendingOverlap(w, h) {
		t.Error("a hold with no marker keeps the long wait")
	}
}

// A mark that starts after the exit functions have run (a signal came first) would register a removal that
// never runs. It stops at the verb's Sleep, which does not return after a signal, before anything is made.
func TestPendingMarkStopsWhereASignalWouldHoldIt(t *testing.T) {
	w, _ := basetest.World(t)
	if err := os.MkdirAll(filepath.Join(w.Root, "_bmad-output"), 0o755); err != nil {
		t.Fatal(err)
	}
	registered := 0
	atExit := w.AtExit
	w.AtExit = func(f func(base.World)) { registered++; atExit(f) }
	w.Sleep = func(time.Duration) {
		if registered != 1 {
			t.Errorf("the mark reached its Sleep with %d removals registered, want 1", registered)
		}
		panic("held")
	}
	held := func() (p any) {
		defer func() { p = recover() }()
		record.PendingMark(w, "recover", "s", "mine")
		return nil
	}()
	if held != "held" {
		t.Errorf("the mark did not stop at the verb's Sleep: %v", held)
	}
	if _, err := os.Stat(record.PendingDir(w)); err == nil {
		t.Error("the marker directory was made before the Sleep")
	}
}

// pendingFailingFS refuses the first removals.
type pendingFailingFS struct {
	base.FS
	fail *int
}

func (f pendingFailingFS) Remove(p string) error {
	if *f.fail > 0 {
		*f.fail--
		return errors.New("remove refused")
	}
	return f.FS.Remove(p)
}

// A removal that failed is tried again: by the next clear, and by the exit function.
func TestPendingClearTriesAFailedRemovalAgain(t *testing.T) {
	for _, by := range []string{"clear", "exit"} {
		w, _ := basetest.World(t)
		h := pendingMarked(t, w)
		fail := 1
		failing := w
		failing.FS = pendingFailingFS{FS: w.FS, fail: &fail}
		if err := record.PendingClear(failing, h); err == nil {
			t.Fatalf("%s: control, the refused removal gave no error", by)
		}
		if _, err := os.Stat(h.File); err != nil {
			t.Fatalf("%s: control, the marker is gone after a refused removal", by)
		}
		if by == "clear" {
			if err := record.PendingClear(w, h); err != nil {
				t.Errorf("clear: %v", err)
			}
		} else {
			base.EndOnSignal(w, "ai-dlc-hook", 15)
		}
		if _, err := os.Stat(h.File); err == nil {
			t.Errorf("%s: the marker is still there after the second removal", by)
		}
	}
}

// A clear takes the marker away once: a marker a later call wrote under the same name is not this hold's,
// and neither a second clear nor the exit function removes it.
func TestPendingClearRemovesOnlyItsOwnMarker(t *testing.T) {
	w, _ := basetest.World(t)
	first := pendingMarked(t, w)
	if err := record.PendingClear(w, first); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first.File); err == nil {
		t.Fatal("the marker is still there after its clear")
	}
	second := pendingMarked(t, w)
	if second.File != first.File {
		t.Fatalf("control: the two marks are %q and %q", first.File, second.File)
	}
	if err := record.PendingClear(w, first); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(second.File); err != nil {
		t.Error("the first hold's second clear removed the second hold's marker")
	}
	if err := record.PendingClear(w, second); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(second.File); err == nil {
		t.Error("the second marker is still there after its own clear")
	}
}
