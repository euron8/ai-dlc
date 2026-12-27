package record_test

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A caller that looks again asks git once for the shared directory, after an answer and never after a failure, and
// finds a transcript that came between two looks. The transcript here is the main checkout's: only git's answer
// leads from the linked worktree to it.
func TestTranscriptLocateAgain(t *testing.T) {
	const id = "0a1b2c3d-aaaa-bbbb-cccc-000000000002"
	w, c := basetest.World(t)
	home, main, tree := t.TempDir(), w.Root, filepath.Join(t.TempDir(), "tree")
	c.SetEnv("HOME", home)
	for _, args := range [][]string{{"commit", "-q", "--allow-empty", "-m", "one"}, {"worktree", "add", "-q", "--detach", tree}} {
		if out := w.Run(base.Cmd{Dir: main, Argv: append([]string{"git"}, args...)}); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %q: %v %s", args, out.Err, out.Stderr)
		}
	}
	w.Root, w.Cwd = tree, tree
	run, asked, broken := w.Run, 0, true
	w.Run = func(cmd base.Cmd) base.Out {
		if slices.Contains(cmd.Argv, "--git-common-dir") {
			if asked++; broken {
				return base.Out{Err: errors.New("no git now")}
			}
		}
		return run(cmd)
	}
	common := new(string)
	look := func(name, want string, asks int) {
		t.Helper()
		got, err := record.TranscriptLocateAgain(w, id, common)
		if got != want || (err == nil) != (want != "") || asked != asks {
			t.Errorf("%s: %q %v after %d asks, want %q after %d", name, got, err, asked, want, asks)
		}
	}
	look("no transcript, git fails", "", 1)
	at := transcriptPut(t, home, record.TranscriptSlug(main), id)
	look("git fails again", "", 2)
	broken = false
	look("git answers", at, 3)
	look("kept", at, 3)
	if !strings.HasSuffix(*common, "/.git") {
		t.Errorf("held %q", *common)
	}
	if got, err := record.TranscriptLocate(w, id); got != at || err != nil || asked != 4 {
		t.Errorf("a look of its own: %q %v after %d asks", got, err, asked)
	}
}
