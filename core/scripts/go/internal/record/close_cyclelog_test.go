package record

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode"

	"ai-dlc/internal/basetest"
)

func TestCloseCycleLogParseHeadings(t *testing.T) {
	for _, c := range []struct{ line, sprint, label string }{
		{"## Sprint 3 -- Brief (v1)", "3", "brief"},
		{"## Sprint 3 \u2014 Brief: Payments (draft) (v2)", "3", "brief: Payments"},
		{"## Sprint 3 - PRD Core", "3", "PRD Core"},
		{"## Sprint 12 -- Architecture Decision", "12", "architecture"},
		{"## Sprint 3 -- STORIES 1-4", "3", "stories"},
		{"## Sprint 3 -- Test Strategy", "3", "test-strategy"},
		{"## Sprint 3 -- test-strategy x", "3", "test-strategy"},
		{"## Sprint 3 -- Test\u00a0Strategy", "3", "Test\u00a0Strategy"},
		{"## Sprint 3 -- Retrospective", "3", "retro"},
		{"## Sprint 3 -- \u3000Retro\u00a0(x)\u3000", "3", "retro"},
		{"## Sprint 3 -- \u00c9tude", "3", "\u00c9tude"},
		{"## Sprint 3 -- (only a note)", "3", ""},
		{"## Sprint \u0663 -- Brief", "\u0663", "brief"},
		{"## Sprint 3 -- Brief\r", "3", "brief"},
	} {
		log := CloseCycleLogParse(c.line + "\n")
		if len(log.Sections) != 1 || log.Sections[0].Sprint != c.sprint || log.Sections[0].Label != c.label || log.Sections[0].Line != 1 {
			t.Errorf("%q: %+v", c.line, log.Sections)
		}
	}
	for _, line := range []string{
		"# Sprint 3 -- Brief", "### Sprint 3 -- Brief", " ## Sprint 3 -- Brief", "## Sprint 3 Brief",
		"## sprint 3 -- Brief", "## Sprint 3\t-- Brief", "## Sprint\u00a03 -- Brief", "## Sprint 3 \u2013 Brief",
		"## Sprint x -- Brief", "## Sprint 3 -- ", "## Sprint 3 --\u00a0Brief",
	} {
		if log := CloseCycleLogParse(line + "\n"); len(log.Sections) != 0 || log.Lines != 1 {
			t.Errorf("%q: %+v", line, log)
		}
	}
}

func TestCloseCycleLogParseRows(t *testing.T) {
	const sha = "0123abc"
	for _, c := range []struct {
		line string
		rows int
		shas []string
	}{
		{"| 1 | x | " + sha + " |", 1, []string{sha}},
		{"| 1 | x | `" + sha + "` |", 1, []string{sha}},
		{"|\u00a01\u3000| x |\t" + sha, 1, []string{sha}},
		{"| \u0661 | x | " + sha + " |\r", 1, []string{sha}},
		{"| 1 | x | TBD |", 1, nil},
		{"| 1 | x | 0123A |", 1, nil},
		{"| 1 | x | 0123a |", 1, nil},
		{"| 1 | " + sha + " | x |", 1, nil},
		{"| 1 | x | " + strings.Repeat("a", 40) + " |", 1, []string{strings.Repeat("a", 40)}},
		{"| 1 | x | " + strings.Repeat("a", 41) + " |", 1, nil},
		{"| 1 | \u00e9 |", 1, nil},
		{"| 1a | x | " + sha + " |", 0, nil},
		{"| # | x | " + sha + " |", 0, nil},
		{" | 1 | x | " + sha + " |", 0, nil},
		{"| 1", 0, nil},
	} {
		log := CloseCycleLogParse("## Sprint 3 -- Brief\n" + c.line + "\n")
		if s := log.Sections[0]; s.Rows != c.rows || !reflect.DeepEqual(s.SHAs, c.shas) {
			t.Errorf("%q: %+v", c.line, s)
		}
	}
}

func TestCloseCycleLogParseSections(t *testing.T) {
	log := CloseCycleLogParse("| 1 | above any section | abcdef1 |\n" +
		"## Sprint 3 -- Brief\n| 1 | a | abcdef1 |\n| 2 | b | abcdef2 |\n" +
		"## Sprint 3 -- PRD\r\n| 1 | a | abcdef3 |\r\n### Notes\r\n| 2 | b | TBD |\r\n" +
		"## Sprint 3 -- brief (again)\n| 1 | a | abcdef4 |")
	want := []CloseCycleSection{
		{Sprint: "3", Label: "brief", Line: 9, Rows: 1, SHAs: []string{"abcdef4"}},
		{Sprint: "3", Label: "PRD", Line: 5, Rows: 2, SHAs: []string{"abcdef3"}},
	}
	if !reflect.DeepEqual(log.Sections, want) || log.Lines != 10 {
		t.Fatalf("%+v", log)
	}
	if log := CloseCycleLogParse(""); log.Lines != 0 || log.Sections != nil {
		t.Fatalf("an empty text: %+v", log)
	}
}

func TestCloseCycleNumber(t *testing.T) {
	for in, want := range map[string]string{
		"3": "3", "003": "3", "0": "0", "00": "0", "\u0663": "3", "\u0660\u0661": "1", "\U0001d7d1": "3", "\U0001d7ff": "9",
		"99999999999999999999999": "99999999999999999999999",
	} {
		if got, ok := CloseCycleNumber(in); !ok || got != want {
			t.Errorf("%q: %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "3a", "-3", " 3", "\u00b2", "\u2163"} {
		if got, ok := CloseCycleNumber(in); ok {
			t.Errorf("%q: %q", in, got)
		}
	}
	for _, g := range unicode.Nd.R16 {
		if g.Stride != 1 || (g.Hi-g.Lo+1)%10 != 0 {
			t.Errorf("a range of digits that is not whole runs of ten: %+v", g)
		}
	}
	for _, g := range unicode.Nd.R32 {
		if g.Stride != 1 || (g.Hi-g.Lo+1)%10 != 0 {
			t.Errorf("a range of digits that is not whole runs of ten: %+v", g)
		}
	}
	if !CloseCycleNumberLess("9", "10") || CloseCycleNumberLess("10", "9") || CloseCycleNumberLess("7", "7") {
		t.Error("the order is not the order of the numbers")
	}
}

func TestCloseCycleLogRead(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	p := CloseCycleLogPath(w)
	if p != filepath.Join(w.Root, OutputName, CloseCycleLogName) {
		t.Fatal(p)
	}
	if _, found, err := CloseCycleLogRead(w); found || err != nil {
		t.Fatalf("no file: %v %v", found, err)
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, found, err := CloseCycleLogRead(w); found || err != nil {
		t.Fatalf("a directory: %v %v", found, err)
	}
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	put := func(s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("")
	if log, found, err := CloseCycleLogRead(w); !found || err != nil || log.Lines != 0 {
		t.Fatalf("an empty file: %+v %v %v", log, found, err)
	}
	put("## Sprint 3 -- Brief \xff\n")
	if _, _, err := CloseCycleLogRead(w); err == nil {
		t.Fatal("bytes that are not text gave no error")
	}
	put("## Sprint 3 -- Brief\n")
	if log, found, err := CloseCycleLogRead(w); !found || err != nil || len(log.Sections) != 1 {
		t.Fatalf("a log: %+v %v %v", log, found, err)
	}
	if os.Getuid() == 0 {
		return
	}
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CloseCycleLogRead(w); err == nil {
		t.Fatal("a file that cannot be read gave no error")
	}
}
