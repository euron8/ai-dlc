package record

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
)

func TestEscLedgerHeadingIDs(t *testing.T) {
	text := "# Ledger\n" +
		"## PC-S12-FIRST-ONE a title\n" +
		"### PC-S12-THIRD-LEVEL\n" +
		"- **PC-S13-BULLET-ROW** text\n" +
		"## PC-S14-WITH-2-DIGITS: colon after\n" +
		"#### PC-S12-TOO-DEEP\n" +
		"# PC-S12-TOO-SHALLOW\n" +
		"text PC-S12-IN-PROSE\n" +
		" ## PC-S12-INDENTED\n" +
		"- PC-S12-PLAIN-BULLET\n" +
		"* **PC-S12-STAR-BULLET**\n" +
		"## pc-s12-small-letters\n" +
		"## PC-S-NO-NUMBER\n" +
		"##  PC-S12-TWO-SPACES\n" +
		"## PC-S15-LAST"
	got := EscLedgerHeadingIDs([]byte(text))
	want := []string{"PC-S12-FIRST-ONE", "PC-S12-THIRD-LEVEL", "PC-S13-BULLET-ROW", "PC-S14-WITH-2-DIGITS", "PC-S15-LAST"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v\nwant %v", got, want)
	}
	if got := EscLedgerHeadingIDs(nil); len(got) != 0 {
		t.Errorf("an empty file: %v", got)
	}
	if got := EscLedgerHeadingIDs([]byte("## PC-S12-CR-END\r\n")); !reflect.DeepEqual(got, []string{"PC-S12-CR-END"}) {
		t.Errorf("a carriage return at the line's end: %v", got)
	}
}

func TestEscLedgerIDs(t *testing.T) {
	w, _ := basetest.World(t)
	paths := EscLedgerPaths(w.Root)
	if len(paths) != 2 || filepath.Dir(paths[0]) != filepath.Dir(paths[1]) || !strings.HasPrefix(paths[0], w.Root+"/") ||
		!strings.HasSuffix(paths[1], ".archive.md") || strings.HasSuffix(paths[0], ".archive.md") {
		t.Fatalf("paths %v", paths)
	}
	keys := func(m map[string]bool) []string {
		var out []string
		for k := range m {
			out = append(out, k)
		}
		sort.Strings(out)
		return out
	}
	// Neither file: no ids, none found, no error.
	ids, found, err := EscLedgerIDs(w, w.Root)
	if err != nil || len(ids) != 0 || len(found) != 0 {
		t.Errorf("neither file: %v %v %v", ids, found, err)
	}
	if err := os.MkdirAll(filepath.Dir(paths[0]), 0o755); err != nil {
		t.Fatal(err)
	}
	// The archive alone.
	os.WriteFile(paths[1], []byte("### PC-S1-OLD\n"), 0o644)
	ids, found, err = EscLedgerIDs(w, w.Root)
	if err != nil || !reflect.DeepEqual(keys(ids), []string{"PC-S1-OLD"}) || !reflect.DeepEqual(found, paths[1:]) {
		t.Errorf("the archive alone: %v %v %v", ids, found, err)
	}
	// Both.
	os.WriteFile(paths[0], []byte("## PC-S2-LIVE\n- **PC-S1-OLD** again\n"), 0o644)
	ids, found, err = EscLedgerIDs(w, w.Root)
	if err != nil || !reflect.DeepEqual(keys(ids), []string{"PC-S1-OLD", "PC-S2-LIVE"}) || !reflect.DeepEqual(found, paths) {
		t.Errorf("both: %v %v %v", ids, found, err)
	}
	// Another root's ledger is not this root's.
	if ids, found, err := EscLedgerIDs(w, t.TempDir()); err != nil || len(ids) != 0 || len(found) != 0 {
		t.Errorf("another root: %v %v %v", ids, found, err)
	}
	// A file that is there and is not a plain readable file: an error, never an empty answer.
	os.Remove(paths[1])
	os.Mkdir(paths[1], 0o755)
	if ids, _, err := EscLedgerIDs(w, w.Root); err == nil || ids != nil {
		t.Errorf("a directory in the archive's place: %v %v", ids, err)
	}
	os.Remove(paths[1])
	os.Symlink(filepath.Join(w.Root, "nowhere"), paths[1])
	if ids, _, err := EscLedgerIDs(w, w.Root); err == nil || ids != nil {
		t.Errorf("a link that leads nowhere: %v %v", ids, err)
	}
	os.Remove(paths[1])
	if os.Getuid() != 0 {
		os.Chmod(paths[0], 0)
		if ids, _, err := EscLedgerIDs(w, w.Root); err == nil || ids != nil {
			t.Errorf("a file that cannot be read: %v %v", ids, err)
		}
		os.Chmod(paths[0], 0o644)
	}
}

// A named pipe in a ledger's place is refused before anything opens it: opening one would wait for a writer.
func TestEscLedgerIDsRefusesAPipe(t *testing.T) {
	w, _ := basetest.World(t)
	paths := EscLedgerPaths(w.Root)
	if err := os.MkdirAll(filepath.Dir(paths[0]), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(paths[0], 0o644); err != nil {
		t.Skipf("SKIP no-pipe: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := EscLedgerIDs(w, w.Root)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a pipe in the ledger's place read as a ledger")
		}
	case <-time.After(5 * time.Second):
		// Let the reader go, so the test ends.
		if f, err := os.OpenFile(paths[0], os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
		t.Error("the reader opened the pipe and waited on it")
	}
}
