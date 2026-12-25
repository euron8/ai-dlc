package record_test

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Raising a flag that is up keeps the line the stop guard wrote into it.
func TestHandoffPauseKeepsItsText(t *testing.T) {
	w, _ := basetest.World(t)
	if _, up, err := record.HandoffPauseText(w); err != nil || up {
		t.Fatalf("down: %v %v", up, err)
	}
	if err := record.HandoffPauseRaiseWith(w, "cycle: pass-2\n"); err != nil {
		t.Fatal(err)
	}
	if err := record.HandoffPauseRaise(w); err != nil {
		t.Fatal(err)
	}
	if text, up, err := record.HandoffPauseText(w); err != nil || !up || text != "cycle: pass-2\n" {
		t.Errorf("after a second raise: %q %v %v", text, up, err)
	}
	record.HandoffPauseClear(w)
	record.HandoffPauseRaise(w)
	if text, up, _ := record.HandoffPauseText(w); !up || text != "" {
		t.Errorf("a plain raise: %q %v", text, up)
	}
}

// A snapshot that is there and cannot be read writes no stamp: a stamp without its record lines would leave
// the finished handoff pending.
func TestHandoffStampNeedsTheSnapshot(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	w, _ := basetest.World(t)
	snap := record.InflightSnapshotPath(w)
	os.MkdirAll(filepath.Dir(snap), 0o755)
	os.WriteFile(snap, []byte("## "+handoffHP()+"\n"), 0o644)
	os.Chmod(snap, 0)
	if err := record.HandoffStampWrite(w, "2030-01-02T03:04:05Z", "s1"); err == nil {
		t.Error("a stamp was written over a snapshot that could not be read")
	}
	if _, err := os.Stat(record.HandoffStampPath(w)); err == nil {
		t.Error("the stamp's file is there")
	}
	os.Chmod(snap, 0o644)
	if err := record.HandoffStampWrite(w, "2030-01-02T03:04:05Z", "s1"); err != nil {
		t.Fatal(err)
	}
}

// The directory git shares between worktrees is the same asked through a link to a subdirectory.
func TestHandoffGitCommonDirThroughALink(t *testing.T) {
	w, _ := basetest.World(t)
	sub := filepath.Join(w.Root, "a", "b")
	os.MkdirAll(sub, 0o755)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(sub, link); err != nil {
		t.Fatal(err)
	}
	want, err := record.GitCommonDir(w, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	real, _ := base.PhysicalPath(w.FS, w.Cwd, filepath.Join(w.Root, ".git"))
	if want != real {
		t.Fatalf("from the root: %s, the real place is %s", want, real)
	}
	for _, from := range []string{sub, link} {
		if got, err := record.GitCommonDir(w, from); err != nil || got != want {
			t.Errorf("from %s: %s %v, want %s", from, got, err, want)
		}
	}
}

// A file that exists has its header: a second writer that looks while the first is creating finds either no
// file or the whole header, never an empty file to put its entry into.
func TestHandoffHistoryNeverEmpty(t *testing.T) {
	w, _ := basetest.World(t)
	p := record.HistoryRequestsPath(w)
	inner := w.FS
	seen, appends := "", 0
	w.FS = handoffSpyFS{FS: inner, path: p, onAppend: func() {
		appends++
		if b, err := os.ReadFile(p); err == nil {
			seen = string(b)
		}
	}}
	defer func() {
		// the header goes in whole, by a write that renames into place; the one append is the entry's
		if appends != 1 {
			t.Errorf("%d appends to the history, want the entry's alone", appends)
		}
	}()
	if err := record.HistoryRequestsAppend(w, "## first\n"); err != nil {
		t.Fatal(err)
	}
	if seen != record.HistoryRequestsHeader {
		t.Errorf("at the first append the file held %q, want the whole header", seen)
	}
}

type handoffSpyFS struct {
	base.FS
	path     string
	onAppend func()
}

func (f handoffSpyFS) Append(p string, data []byte, mode uint32) error {
	if p == f.path {
		f.onAppend()
	}
	return f.FS.Append(p, data, mode)
}
