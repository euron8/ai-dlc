package record

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestCloseBacklogHead(t *testing.T) {
	for _, c := range []struct {
		line, id string
		level    int
		ok       bool
	}{
		{"### CO-S1-A", "CO-S1-A", 3, true},
		{"## [CO-S12-FOO.BAR] title", "CO-S12-FOO.BAR", 2, true},
		{"#### CO-9: more", "CO-9", 4, true},
		{"### CO-S1-Atail", "CO-S1-A", 3, true}, // the id ends at the first byte outside its set
		{"###\tCO-S1-A", "CO-S1-A", 3, true},
		{"###\u00a0CO-S1-A", "CO-S1-A", 3, true},  // a no-break space is a separator of the wide set
		{"###\u3000 CO-S1-A", "CO-S1-A", 3, true}, // so is an ideographic space
		{"### CO-S1-A\r", "CO-S1-A", 3, true},     // a carriage return stays in the line and ends the id
		{"# CO-S1-A", "", 0, false},               // one #
		{"##### CO-S1-A", "", 0, false},           // five
		{"###CO-S1-A", "", 0, false},              // no separator
		{"###\u200bCO-S1-A", "", 0, false},        // a zero-width space is no separator
		{" ### CO-S1-A", "", 0, false},            // not at the start of the line
		{"### [[CO-S1-A]", "", 0, false},          // two brackets
		{"### CO-", "", 0, false},
		{"### CO-s1", "", 0, false}, // a lower-case letter cannot open the id
		{"### CO-.A", "", 0, false},
		{"### co-S1-A", "", 0, false},
		{"### \uff23O-S1-A", "", 0, false}, // a full-width C is not C
		{"### XCO-S1-A", "", 0, false},
	} {
		id, level, ok := closeBacklogHead(c.line)
		if id != c.id || level != c.level || ok != c.ok {
			t.Errorf("%q: got %q %d %v, want %q %d %v", c.line, id, level, ok, c.id, c.level, c.ok)
		}
	}
}

func TestCloseBacklogParse(t *testing.T) {
	text := "# Carry-over\n\nintro\n### CO-S1-A: first\nbody a1\n\r\n   ### CO-S9-INDENT\n## [CO-S2-B] second\nbody b\xff1\n#### CO-S3-C\n"
	b := CloseBacklogParse([]byte(text))
	wantLines := []string{"# Carry-over", "", "intro", "### CO-S1-A: first", "body a1", "\r", "   ### CO-S9-INDENT", "## [CO-S2-B] second", "body b\xff1", "#### CO-S3-C"}
	if !reflect.DeepEqual(b.Lines, wantLines) {
		t.Fatalf("lines %q", b.Lines)
	}
	want := []CloseBacklogEntry{
		{ID: "CO-S1-A", Line: 4, Level: 3, Token: "CO-S1-A:", Heading: "### CO-S1-A: first", Body: "body a1\n\r\n   ### CO-S9-INDENT"},
		{ID: "CO-S2-B", Line: 8, Level: 2, Token: "[CO-S2-B]", Heading: "## [CO-S2-B] second", Body: "body b\xff1"},
		{ID: "CO-S3-C", Line: 10, Level: 4, Token: "CO-S3-C", Heading: "#### CO-S3-C", Body: ""},
	}
	if !reflect.DeepEqual(b.Entries, want) {
		t.Fatalf("entries %+v", b.Entries)
	}
	for _, e := range b.Entries {
		if b.Lines[e.Line-1] != e.Heading {
			t.Errorf("entry %s: Lines[Line-1] is not its heading", e.ID)
		}
	}
	// A final line with no terminator is a line; an empty file has none.
	if got := CloseBacklogParse([]byte("### CO-1")); len(got.Lines) != 1 || len(got.Entries) != 1 || got.Entries[0].Token != "CO-1" {
		t.Errorf("no final newline: %+v", got)
	}
	if got := CloseBacklogParse(nil); got.Lines != nil || got.Entries != nil {
		t.Errorf("empty: %+v", got)
	}
	// A heading with one field has no token.
	if got := CloseBacklogParse([]byte("###\u00a0CO-1\n")); len(got.Entries) != 1 || got.Entries[0].Token != "" {
		t.Errorf("one field: %+v", got.Entries)
	}
}

func TestCloseBacklogRead(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	if b, err := CloseBacklogRead(w, "none.md"); err != nil || b.Lines != nil || b.Entries != nil {
		t.Fatalf("a missing file: %+v %v", b, err)
	}
	// A relative path is read where the caller stands, not at the root.
	if err := os.WriteFile(filepath.Join(w.Cwd, "b.md"), []byte("### CO-S1-HERE\nx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Root, "b.md"), []byte("### CO-S1-ROOT\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, err := CloseBacklogRead(w, "b.md")
	if err != nil || len(b.Entries) != 1 || b.Entries[0].ID != "CO-S1-HERE" {
		t.Fatalf("relative: %+v %v", b, err)
	}
	// What is there and cannot be read is an error, never an empty backlog.
	if err := os.Mkdir(filepath.Join(w.Cwd, "dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := CloseBacklogRead(w, "dir.md"); err == nil {
		t.Fatal("a directory read as a backlog")
	}
	locked := filepath.Join(w.Cwd, "locked.md")
	if err := os.WriteFile(locked, []byte("### CO-1\n"), 0o000); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		if _, err := CloseBacklogRead(w, "locked.md"); err == nil {
			t.Fatal("an unreadable file read as a backlog")
		}
	}
	if got := CloseBacklogPath(w); got != OutputPath(w, CloseBacklogName) || filepath.Base(got) != "carry-over-backlog.md" {
		t.Errorf("path %q", got)
	}
}
