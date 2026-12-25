package record_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	checkpointN = "story-20260715T140322Z"
	checkpointM = "sprint-review-20260715T150000Z"
)

// checkpointRun runs one verb through the program's own runner and gives what it printed.
func checkpointRun(w base.World, words ...string) (out, errOut string, exit int) {
	var o, e strings.Builder
	w.Stdout, w.Stderr = &o, &e
	exit = base.RunProgram(w, "ai-dlc", append([]string{"record", "checkpoint"}, words...))
	return o.String(), e.String(), exit
}

func checkpointMust(t *testing.T, w base.World, want string, words ...string) {
	t.Helper()
	out, errOut, exit := checkpointRun(w, words...)
	if exit != 0 || out != want {
		t.Fatalf("%v: exit %d, printed %q, want %q; %s", words, exit, out, want, errOut)
	}
}

func checkpointRefused(t *testing.T, w base.World, says string, words ...string) {
	t.Helper()
	out, errOut, exit := checkpointRun(w, words...)
	if exit != 2 || out != "" || !strings.Contains(errOut, says) {
		t.Errorf("%v: exit %d, printed %q, said %q; want exit 2 naming %q", words, exit, out, errOut, says)
	}
}

func checkpointFile(w base.World, name string) string {
	return filepath.Join(w.Root, "_bmad-output", ".gate-checkpoint", name)
}

func checkpointPlant(t *testing.T, w base.World, name, text string) {
	t.Helper()
	p := checkpointFile(w, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// checkpointGot is a file's text, or "<absent>".
func checkpointGot(t *testing.T, w base.World, name string) string {
	t.Helper()
	b, err := os.ReadFile(checkpointFile(w, name))
	if os.IsNotExist(err) {
		return "<absent>"
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func checkpointWant(t *testing.T, w base.World, files map[string]string) {
	t.Helper()
	for name, want := range files {
		if got := checkpointGot(t, w, name); got != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
}

func checkpointLayouts(t *testing.T, f func(t *testing.T, opts ...basetest.Option)) {
	t.Run("distribution", func(t *testing.T) { f(t) })
	t.Run("installed", func(t *testing.T) { f(t, basetest.Installed()) })
}

func TestCheckpointPlainGate(t *testing.T) {
	checkpointLayouts(t, func(t *testing.T, opts ...basetest.Option) {
		w, c := basetest.World(t, append(opts, basetest.In("docs"))...)
		checkpointMust(t, w, "", "current")
		checkpointMust(t, w, "", "list", "--nonce", checkpointN)
		checkpointMust(t, w, "", "done", "--nonce", checkpointN)
		checkpointMust(t, w, "", "close", "--nonce", checkpointN)
		if _, err := os.Stat(record.CheckpointDir(w)); !os.IsNotExist(err) {
			t.Errorf("reading and closing nothing made the directory: %v", err)
		}
		checkpointMust(t, w, "", "open", "--nonce", checkpointN)
		checkpointMust(t, w, checkpointN+"\n", "current")
		checkpointMust(t, w, "", "put", "--nonce", checkpointN, "7", "PASS", "two", "words")
		c.Advance(time.Second)
		checkpointMust(t, w, "", "put", "12", "FAIL", "--nonce", checkpointN)
		checkpointMust(t, w, "", "put", "--nonce", checkpointN, "22", "WAIVED")
		checkpointMust(t, w, "", "put", "--nonce", checkpointN, "14", "PENDING")
		checkpointMust(t, w, "", "put", "--nonce", checkpointN, "9", "SKIP")
		checkpointMust(t, w, "7,22,9\n", "done", "--nonce", checkpointN)
		rows := "7\tPASS\t2030-01-02T03:04:05Z\ttwo words\n12\tFAIL\t2030-01-02T03:04:06Z\t\n22\tWAIVED\t2030-01-02T03:04:06Z\t\n14\tPENDING\t2030-01-02T03:04:06Z\t\n9\tSKIP\t2030-01-02T03:04:06Z\t\n"
		checkpointMust(t, w, rows, "list", "--nonce", checkpointN)
		checkpointWant(t, w, map[string]string{checkpointN + ".tsv": rows, "OPEN": checkpointN + "\n", "LEFT": "<absent>", "STEP": "<absent>"})

		// A fresh nonce reads nothing, and a check failed later is no longer done.
		checkpointMust(t, w, "", "done", "--nonce", checkpointM)
		checkpointMust(t, w, "", "put", "--nonce", checkpointN, "7", "FAIL")
		checkpointMust(t, w, "22,9\n", "done", "--nonce", checkpointN)

		// Another nonce does not close it; its own does, and the rows stay.
		checkpointRefused(t, w, checkpointN, "close", "--nonce", checkpointM)
		checkpointMust(t, w, checkpointN+"\n", "current")
		checkpointMust(t, w, "", "close", "--nonce", checkpointN)
		checkpointMust(t, w, "", "current")
		if !strings.Contains(checkpointGot(t, w, checkpointN+".tsv"), "7\tFAIL\t") {
			t.Error("close touched the ledger")
		}
		left, err := os.ReadDir(record.CheckpointDir(w))
		if err != nil || len(left) != 1 {
			t.Errorf("only the ledger may be left behind: %v %v", left, err)
		}
	})
}

func TestCheckpointRefusalsWriteNothing(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointRefused(t, w, "implementation-2026-10-11T083048Z", "open", "--nonce", "implementation-2026-10-11T083048Z")
	checkpointRefused(t, w, "PROBABLY", "put", "--nonce", checkpointN, "3", "PROBABLY")
	checkpointRefused(t, w, "verdict", "put", "--nonce", checkpointN, "3")
	checkpointRefused(t, w, "check id", "put", "--nonce", checkpointN)
	checkpointRefused(t, w, "usage:", "put", "3", "PASS")
	checkpointRefused(t, w, "usage:", "current", "--nonce", checkpointN)
	if _, err := os.Stat(filepath.Join(w.Root, "_bmad-output")); !os.IsNotExist(err) {
		t.Errorf("a refusal wrote something: %v", err)
	}
	// Only an open asks for the full nonce: a ledger opened under another one is still reached.
	checkpointMust(t, w, "", "put", "--nonce", "free-form", "3", "PASS")
	checkpointMust(t, w, "3\n", "done", "--nonce", "free-form")
}

// A ledger that holds one id twice answers with the last row, on every reader.
func TestCheckpointDoubledRowsOnDisk(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointPlant(t, w, checkpointN+".tsv", "26\tPASS\tT1\t\n26\tFAIL\tT2\t\n1\tPASS\tT1\t")
	checkpointMust(t, w, "26\tFAIL\tT2\t\n1\tPASS\tT1\t\n", "list", "--nonce", checkpointN)
	checkpointMust(t, w, "1\n", "done", "--nonce", checkpointN)
	checkpointMust(t, w, "", "put", "--nonce", checkpointN, "1.0", "PASS")
	checkpointWant(t, w, map[string]string{checkpointN + ".tsv": "26\tFAIL\tT2\t\n1\tPASS\tT1\t\n1.0\tPASS\t2030-01-02T03:04:05Z\t\n"})
}

func TestCheckpointRootOption(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	other, _ := basetest.World(t)
	checkpointMust(t, w, "", "put", "--root", other.Root, "--nonce", checkpointN, "1", "PASS")
	checkpointMust(t, w, "", "open", "--nonce", checkpointN, "--root", other.Root)
	checkpointMust(t, w, checkpointN+"\n", "current", "--root", other.Root)
	checkpointMust(t, w, "", "current")
	checkpointMust(t, w, "", "list", "--nonce", checkpointN)
	checkpointMust(t, other, "1\n", "done", "--nonce", checkpointN)
	// A relative root is taken where the caller stands.
	checkpointMust(t, w, "", "open", "--nonce", checkpointM, "--root", "..")
	checkpointMust(t, w, checkpointM+"\n", "current")
	// A root with ".." after a link is the directory the system resolves, where the link leads; the one
	// beside the link is not touched. A root that does not resolve is refused, and nothing is opened.
	far, _ := basetest.World(t)
	if err := os.MkdirAll(far.Root+"/deep", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(far.Root+"/deep", w.Root+"/lnk"); err != nil {
		t.Fatal(err)
	}
	checkpointMust(t, w, "", "open", "--nonce", checkpointN, "--root", "../lnk/..")
	checkpointMust(t, far, checkpointN+"\n", "current")
	checkpointMust(t, w, checkpointM+"\n", "current")
	checkpointRefused(t, w, "does not resolve", "open", "--nonce", checkpointN, "--root", "../nope/../x")
	// A root not there yet is made, where the system resolves it, a trailing slash or not.
	checkpointMust(t, w, "", "open", "--nonce", checkpointN, "--root", "../lnk/../fresh/deeper/")
	checkpointMust(t, w, checkpointN+"\n", "current", "--root", far.Root+"/fresh/deeper")
	checkpointMust(t, w, checkpointM+"\n", "current")
}

func checkpointLock(t *testing.T, path string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, st.Mode().Perm()) })
}

func TestCheckpointUnreadable(t *testing.T) {
	checkpointLayouts(t, func(t *testing.T, opts ...basetest.Option) {
		at := func(verb string) []string { return []string{verb, "--nonce", checkpointN} }
		put := append(at("put"), "2", "PASS")
		world := func(t *testing.T) base.World {
			w, _ := basetest.World(t, opts...)
			checkpointPlant(t, w, checkpointN+".tsv", "1\tPASS\tT1\t\n")
			return w
		}
		t.Run("ledger", func(t *testing.T) {
			w := world(t)
			path := checkpointFile(w, checkpointN+".tsv")
			checkpointLock(t, path)
			for _, words := range [][]string{at("list"), at("done"), put} {
				checkpointRefused(t, w, path, words...)
			}
			os.Chmod(path, 0o644)
			checkpointWant(t, w, map[string]string{checkpointN + ".tsv": "1\tPASS\tT1\t\n"})
		})
		t.Run("OPEN", func(t *testing.T) {
			w := world(t)
			checkpointPlant(t, w, "OPEN", checkpointN+"\n")
			path := checkpointFile(w, "OPEN")
			checkpointLock(t, path)
			for _, words := range [][]string{{"current"}, at("close"), at("done"), put} {
				checkpointRefused(t, w, path, words...)
			}
			if state, _, err := record.CheckpointBusy(w); err == nil {
				t.Errorf("busy answered %q", state)
			}
			if _, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: checkpointN, LeftTo: "x"}); err == nil {
				t.Error("leave went on without reading OPEN")
			}
			// The refused put says that its row is written, and it is.
			checkpointMust(t, w, "1\tPASS\tT1\t\n2\tPASS\t2030-01-02T03:04:05Z\t\n", at("list")...)
		})
		t.Run("LEFT", func(t *testing.T) {
			w := world(t)
			checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
			path := checkpointFile(w, "LEFT")
			checkpointLock(t, path)
			for _, words := range [][]string{at("close"), at("done"), put} {
				checkpointRefused(t, w, path, words...)
			}
			if state, _, err := record.CheckpointBusy(w); err == nil {
				t.Errorf("busy answered %q", state)
			}
			checkpointMust(t, w, "", "current")
		})
		t.Run("STEP", func(t *testing.T) {
			w := world(t)
			checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
			checkpointPlant(t, w, "STEP", "b\ts\n")
			checkpointLock(t, checkpointFile(w, "STEP"))
			checkpointRefused(t, w, checkpointFile(w, "STEP"), at("done")...)
			checkpointWant(t, w, map[string]string{"OPEN": "<absent>", "LEFT": checkpointN + "\tb\ta\n"})
		})
		t.Run("directory", func(t *testing.T) {
			w := world(t)
			dir := record.CheckpointDir(w)
			checkpointLock(t, dir)
			for _, words := range [][]string{{"current"}, at("open"), at("close"), at("done"), at("list"), put} {
				checkpointRefused(t, w, dir, words...)
			}
			if state, _, err := record.CheckpointBusy(w); err == nil {
				t.Errorf("busy answered %q", state)
			}
		})
	})
}

func TestCheckpointEmptyFiles(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointPlant(t, w, checkpointN+".tsv", "")
	checkpointPlant(t, w, "OPEN", "")
	checkpointPlant(t, w, "LEFT", "")
	checkpointMust(t, w, "", "list", "--nonce", checkpointN)
	checkpointMust(t, w, "", "done", "--nonce", checkpointN)
	if _, errOut, _ := checkpointRun(w, "current"); !strings.Contains(errOut, "names no gate") {
		t.Errorf("an empty OPEN: said %q", errOut)
	}
	checkpointMust(t, w, "", "current")
	checkpointRefused(t, w, "unknown", "close", "--nonce", checkpointN)
	if state, nonce, err := record.CheckpointBusy(w); state != record.CheckpointIsOpen || nonce != "" || err != nil {
		t.Errorf("busy: %q %q %v", state, nonce, err)
	}
	checkpointMust(t, w, "", "open", "--nonce", checkpointN)
	checkpointMust(t, w, checkpointN+"\n", "current")
}

func TestCheckpointBusy(t *testing.T) {
	w, _ := basetest.World(t)
	want := func(label string, state record.CheckpointFlight, nonce string) {
		t.Helper()
		s, n, err := record.CheckpointBusy(w)
		if s != state || n != nonce || err != nil {
			t.Errorf("%s: %q %q %v", label, s, n, err)
		}
	}
	want("no directory", record.CheckpointIdle, "")
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	want("left", record.CheckpointWasLeft, checkpointN)
	checkpointWant(t, w, map[string]string{"OPEN": "<absent>", "LEFT": checkpointN + "\tb\ta\n"})
	checkpointPlant(t, w, "OPEN", checkpointM+"\n")
	want("open beside left", record.CheckpointIsOpen, checkpointM)
}

// The whole leave and return, with the step marker: the step-entry hook's leave, the reads that must not
// re-open, then the return by a put and, on a second world, by a done.
func TestCheckpointLeaveAndReturn(t *testing.T) {
	checkpointLayouts(t, func(t *testing.T, opts ...basetest.Option) {
		for _, back := range [][]string{{"put", "--nonce", checkpointN, "2", "PASS"}, {"done", "--nonce", checkpointN}} {
			w, _ := basetest.World(t, opts...)
			checkpointMust(t, w, "", "open", "--nonce", checkpointN)
			checkpointMust(t, w, "", "put", "--nonce", checkpointN, "1", "PASS")
			checkpointPlant(t, w, "STEP", "create-story\ts0\n")
			leaving := record.CheckpointLeaving{Nonce: checkpointN, LeftTo: "dev-story", GateStep: "create-story", Session: "s1"}
			if left, err := record.CheckpointLeave(w, leaving); !left || err != nil {
				t.Fatalf("leave: %v %v", left, err)
			}
			gone := map[string]string{"OPEN": "<absent>", "LEFT": checkpointN + "\tdev-story\tcreate-story\n", "STEP": "dev-story\ts1\n"}
			checkpointWant(t, w, gone)

			checkpointMust(t, w, "", "current")
			checkpointMust(t, w, "1\tPASS\t2030-01-02T03:04:05Z\t\n", "list", "--nonce", checkpointN)
			checkpointMust(t, w, "", "done", "--nonce", checkpointM)
			checkpointMust(t, w, "", "put", "--nonce", checkpointM, "1", "PASS")
			checkpointMust(t, w, "", "close", "--nonce", checkpointM)
			if left, err := record.CheckpointLeave(w, leaving); left || err != nil {
				t.Errorf("a second leave of a closed gate: %v %v", left, err)
			}
			checkpointWant(t, w, gone)

			if _, errOut, exit := checkpointRun(w, back...); exit != 0 || !strings.Contains(errOut, "re-opened "+checkpointN) {
				t.Fatalf("%v: exit %d, said %q", back, exit, errOut)
			}
			checkpointWant(t, w, map[string]string{"OPEN": checkpointN + "\n", "LEFT": "<absent>", "STEP": "create-story\ts1\n"})
		}
	})
}

func TestCheckpointLeaveByRecovery(t *testing.T) {
	w, _ := basetest.World(t)
	checkpointMust(t, w, "", "open", "--nonce", checkpointN)
	if left, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: checkpointM, LeftTo: "x", Noted: true}); left || err != nil {
		t.Errorf("left a gate that is not the open one: %v %v", left, err)
	}
	checkpointWant(t, w, map[string]string{"OPEN": checkpointN + "\n", "LEFT": "<absent>"})
	if left, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: checkpointN, LeftTo: "retro", Noted: true}); !left || err != nil {
		t.Fatalf("leave: %v %v", left, err)
	}
	checkpointWant(t, w, map[string]string{"OPEN": "<absent>", "LEFT": checkpointN + "\tretro\t-\tnoted\n", "STEP": "<absent>"})
	checkpointMust(t, w, "", "done", "--nonce", checkpointN)
	checkpointWant(t, w, map[string]string{"OPEN": checkpointN + "\n", "LEFT": "<absent>", "STEP": "<absent>"})

	// Leaving again, then a fresh gate or a close at the nonce forgets it.
	for _, words := range [][]string{{"open", "--nonce", checkpointM}, {"close", "--nonce", checkpointN}} {
		checkpointMust(t, w, "", "open", "--nonce", checkpointN)
		if left, err := record.CheckpointLeave(w, record.CheckpointLeaving{Nonce: checkpointN, LeftTo: "retro"}); !left || err != nil {
			t.Fatalf("leave: %v %v", left, err)
		}
		checkpointMust(t, w, "", words...)
		checkpointWant(t, w, map[string]string{"LEFT": "<absent>"})
	}
}

func TestCheckpointStepWrite(t *testing.T) {
	w, _ := basetest.World(t)
	write := func(step, session, want string) {
		t.Helper()
		if err := record.CheckpointStepWrite(w, step, session); err != nil {
			t.Errorf("%q %q: %v", step, session, err)
		}
		checkpointWant(t, w, map[string]string{"STEP": want})
	}
	write("a", "s1", "<absent>")
	if _, err := os.Stat(record.CheckpointDir(w)); !os.IsNotExist(err) {
		t.Errorf("a step entry made the directory: %v", err)
	}
	checkpointMust(t, w, "", "open", "--nonce", checkpointN)
	write("a", "s1", "<absent>") // a gate opened with no STEP: none is made up
	checkpointMust(t, w, "", "close", "--nonce", checkpointN)
	write("a", "s1", "a\ts1\n")
	write("", "s1", "a\ts1\n")
	write("b", "", "a\ts1\n")
	write("b", "s1", "b\ts1\n")
	checkpointMust(t, w, "", "open", "--nonce", checkpointN)
	write("b", "s2", "b\ts2\n") // a rebind takes the session
	write("c", "s2", "b\ts2\n") // the gate's step is kept
	for _, bad := range [][2]string{{"b\tc", "s"}, {"b", "s\n"}} {
		if err := record.CheckpointStepWrite(w, bad[0], bad[1]); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	checkpointPlant(t, w, "OPEN", "") // names no gate: a plain entry
	write("c", "s3", "c\ts3\n")
	checkpointLock(t, checkpointFile(w, "OPEN"))
	if err := record.CheckpointStepWrite(w, "d", "s3"); err == nil || !strings.Contains(err.Error(), checkpointFile(w, "OPEN")) {
		t.Errorf("an unreadable OPEN: %v", err)
	}
	checkpointWant(t, w, map[string]string{"STEP": "c\ts3\n"})
}

func TestCheckpointLeftNote(t *testing.T) {
	w, _ := basetest.World(t)
	note := func(label string, want bool, left string) {
		t.Helper()
		if noted, err := record.CheckpointLeftNote(w, checkpointN); noted != want || err != nil {
			t.Errorf("%s: noted %v, %v", label, noted, err)
		}
		checkpointWant(t, w, map[string]string{"LEFT": left})
	}
	note("nothing left", false, "<absent>")
	if _, err := os.Stat(record.CheckpointDir(w)); !os.IsNotExist(err) {
		t.Errorf("a note of nothing made the directory: %v", err)
	}
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	for _, other := range []string{"", checkpointM, checkpointN[:len(checkpointN)-1]} {
		if noted, err := record.CheckpointLeftNote(w, other); noted || err != nil {
			t.Errorf("LEFT names another gate than %q: noted %v, %v", other, noted, err)
		}
	}
	note("left", true, checkpointN+"\tb\ta\tnoted\n")
	note("noted already", false, checkpointN+"\tb\ta\tnoted\n")
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\n")
	note("the gate's step is not known", true, checkpointN+"\tb\t-\tnoted\n")
	checkpointPlant(t, w, "LEFT", checkpointN+"\n")
	note("no step left to", false, checkpointN+"\n")
	checkpointPlant(t, w, "LEFT", checkpointN+"\tb\ta\n")
	checkpointPlant(t, w, "OPEN", checkpointM+"\n")
	note("a gate is open", false, checkpointN+"\tb\ta\n")
	os.Remove(checkpointFile(w, "OPEN"))
	checkpointLock(t, checkpointFile(w, "LEFT"))
	if noted, err := record.CheckpointLeftNote(w, checkpointN); noted || err == nil || !strings.Contains(err.Error(), checkpointFile(w, "LEFT")) {
		t.Errorf("an unreadable LEFT: %v %v", noted, err)
	}
}

// A ledger belongs to the checkout the caller stands in: the root is resolved as the program resolves it,
// from a directory inside a second worktree.
func TestCheckpointSecondWorktree(t *testing.T) {
	w, _ := basetest.World(t)
	git := func(args ...string) {
		t.Helper()
		if out := base.Git(w, "", args...); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
		}
	}
	git("-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "one")
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	second := filepath.Join(parent, "second")
	git("worktree", "add", "-q", "--detach", second)

	in := w
	in.Cwd = filepath.Join(second, "a", "b")
	if err := os.MkdirAll(in.Cwd, 0o755); err != nil {
		t.Fatal(err)
	}
	in.FS = base.OSFS(in.Cwd)
	in.Root = base.ResolveRoot(base.RootInputs{Cwd: in.Cwd, Has: func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}})
	if in.Root != second {
		t.Fatalf("the root resolved to %q, want %q", in.Root, second)
	}
	checkpointMust(t, w, "", "open", "--nonce", checkpointN)
	checkpointMust(t, w, "", "put", "--nonce", checkpointN, "26", "PASS")
	checkpointMust(t, in, "", "list", "--nonce", checkpointN)
	checkpointMust(t, in, "", "current")
	checkpointMust(t, in, "", "put", "--nonce", checkpointN, "1", "PASS")
	checkpointMust(t, in, "1\n", "done", "--nonce", checkpointN)
	checkpointMust(t, w, "26\n", "done", "--nonce", checkpointN)
	checkpointMust(t, in, "26\n", "done", "--nonce", checkpointN, "--root", w.Root)
}

// ---- against the shell ------------------------------------------------------------------------------

var checkpointStampRE = regexp.MustCompile(`\t[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\t`)

// checkpointShell finds the shell script by walking up from the test's directory.
func checkpointShell(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; d != filepath.Dir(d); d = filepath.Dir(d) {
		p := filepath.Join(d, "gate-checkpoint"+".sh")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	replacedOldGone(t, "the shell checkpoint")
	return ""
}

// One sequence run by both, each on its own World: after every step the exit, the printed answer and every
// file of the directory are the same, the time column aside.
func TestCheckpointAgreesWithShell(t *testing.T) {
	script := checkpointShell(t)
	shellW, _ := basetest.World(t)
	goW, _ := basetest.World(t)
	files := []string{checkpointN + ".tsv", checkpointM + ".tsv", "OPEN", "LEFT", "STEP"}
	steps := []struct {
		plant       map[string]string
		shell, goes []string
	}{
		{shell: []string{"current"}, goes: []string{"current"}},
		{shell: []string{"--nonce", checkpointN, "open"}, goes: []string{"open", "--nonce", checkpointN}},
		{shell: []string{"--nonce", checkpointN, "record", "7", "PASS", "a note", "with\ttab"}, goes: []string{"put", "--nonce", checkpointN, "7", "PASS", "a note", "with\ttab"}},
		{shell: []string{"--nonce", checkpointN, "record", "2a", "FAIL"}, goes: []string{"put", "--nonce", checkpointN, "2a", "FAIL"}},
		{shell: []string{"--nonce", checkpointN, "record", "14", "PENDING"}, goes: []string{"put", "--nonce", checkpointN, "14", "PENDING"}},
		{shell: []string{"--nonce", checkpointN, "record", "22", "WAIVED", "w"}, goes: []string{"put", "--nonce", checkpointN, "22", "WAIVED", "w"}},
		{shell: []string{"--nonce", checkpointN, "record", "7", "SKIP"}, goes: []string{"put", "--nonce", checkpointN, "7", "SKIP"}},
		{shell: []string{"--nonce", checkpointN, "record", "8", "MAYBE"}, goes: []string{"put", "--nonce", checkpointN, "8", "MAYBE"}},
		{shell: []string{"--nonce", checkpointN, "done"}, goes: []string{"done", "--nonce", checkpointN}},
		{shell: []string{"--nonce", checkpointN, "list"}, goes: []string{"list", "--nonce", checkpointN}},
		{shell: []string{"current"}, goes: []string{"current"}},
		{shell: []string{"--nonce", checkpointM, "close"}, goes: []string{"close", "--nonce", checkpointM}},
		{shell: []string{"--nonce", checkpointN, "close"}, goes: []string{"close", "--nonce", checkpointN}},
		{shell: []string{"current"}, goes: []string{"current"}},
		{plant: map[string]string{"LEFT": checkpointN + "\tdev-story\tcreate-story\tnoted\n", "STEP": "dev-story\ts1\n"},
			shell: []string{"--nonce", checkpointN, "list"}, goes: []string{"list", "--nonce", checkpointN}},
		{shell: []string{"--nonce", checkpointM, "record", "1", "PASS"}, goes: []string{"put", "--nonce", checkpointM, "1", "PASS"}},
		{shell: []string{"--nonce", checkpointN, "done"}, goes: []string{"done", "--nonce", checkpointN}},
		{shell: []string{"--nonce", checkpointM, "open"}, goes: []string{"open", "--nonce", checkpointM}},
		{shell: []string{"--nonce", "story-2026", "open"}, goes: []string{"open", "--nonce", "story-2026"}},
	}
	stampless := func(s string) string { return checkpointStampRE.ReplaceAllString(s, "\t<utc>\t") }
	rows := 0
	for i, s := range steps {
		for name, text := range s.plant {
			checkpointPlant(t, shellW, name, text)
			checkpointPlant(t, goW, name, text)
		}
		sh := shellW.Run(base.Cmd{Argv: append([]string{"bash", script, "--root", shellW.Root}, s.shell...)})
		if sh.Err != nil {
			t.Fatal(sh.Err)
		}
		out, _, exit := checkpointRun(goW, s.goes...)
		if exit != sh.Exit || stampless(out) != stampless(string(sh.Stdout)) {
			t.Errorf("step %d %v:\nshell exit %d %q\n   go exit %d %q", i, s.goes, sh.Exit, sh.Stdout, exit, out)
		}
		for _, f := range files {
			a, b := stampless(checkpointGot(t, shellW, f)), stampless(checkpointGot(t, goW, f))
			if a != b {
				t.Errorf("step %d %v: %s\nshell %q\n   go %q", i, s.goes, f, a, b)
			}
			rows += strings.Count(a, "<utc>")
		}
	}
	if rows == 0 {
		t.Fatal("no row was ever compared")
	}
}
