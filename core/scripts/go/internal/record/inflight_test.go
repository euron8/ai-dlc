package record_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// inflightOldHook finds one of today's hook files, in the distribution or installed, by walking up from the
// test's directory. The comparison tests that drive the old shell are skipped where it is gone.
func inflightOldHook(t *testing.T, name string) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		for _, rel := range []string{"core/hooks/", ".claude/hooks/"} {
			p := filepath.Join(d, rel, name)
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
		if filepath.Dir(d) == d {
			replacedOldGone(t, "the old hook "+name)
		}
		d = filepath.Dir(d)
	}
}

func inflightSnap(section ...string) string {
	return "# Snapshot\n\n## Open Items\n- x | y\n\n## In-Flight Teammates\n" + strings.Join(section, "\n") + "\n\n## Context Reminders\n- a | in-flight\n"
}

var inflightShapes = map[string]string{
	"no section":              "# Snapshot\n\n## Open Items\n- none\n",
	"header only":             inflightSnap(record.InflightHeader),
	"header and separator":    inflightSnap("| agent | role | deliverable | dispatched-at | status |", "|---|---|---|---|---|"),
	"bare rows":               inflightSnap(record.InflightHeader, "a1 dev | dev | out/a.md | 2030-01-01T00:00:00Z | in-flight", "a2 | qa | out/b.md | 2030-01-01T00:00:00Z | done"),
	"piped rows":              inflightSnap("| agent | role | deliverable | dispatched-at | status |", "|---|---|---|---|---|", "| a1 | dev | out/a.md | t | in-flight, since t |", "| a2 | qa | out/b.md | t | ~~in-flight~~ returned |"),
	"token forms":             inflightSnap(record.InflightHeader, "a1 | dev | x | t | In-Flight (VERIFY pass)", "a2 | dev | x | t | in-flight; retrying", "a3 | dev | x | t | in-flightish", "a4 | dev | x | t | not in-flight"),
	"prose with a bar":        inflightSnap(record.InflightHeader, "the note says the state is | in-flight", "a1 | dev | x | t | done"),
	"piped row, stray bar":    inflightSnap(record.InflightHeader, "| a1 | dev | x|y | t | in-flight |"),
	"status not last":         inflightSnap("agent | status | deliverable | dispatched-at | note", "a1 | in-flight | x | t | fine"),
	"empty last cell":         inflightSnap("| agent | role | deliverable | dispatched-at | status |", "| a1 | dev | x | t | in-flight | |"),
	"row before the header":   inflightSnap("| a0 | dev | x | t | in-flight |", record.InflightHeader, "a1 | dev | x | t | done"),
	"no header at all":        inflightSnap("| a1 | dev | x | t | in-flight |", "a2 | dev | x | t | in-flight"),
	"heading with a suffix":   "## In-Flight Teammates (2)\n" + record.InflightHeader + "\na1 | dev | x | t | in-flight\n### Sub\na2 | dev | x | t | in-flight\n## Next\n",
	"heading with two blanks": "##  In-Flight Teammates\n" + record.InflightHeader + "\na1 | dev | x | t | in-flight\n",
	"a lone bar":              inflightSnap(record.InflightHeader, "|"),
	"the section twice":       "## In-Flight Teammates\n" + record.InflightHeader + "\na1 | dev | x | t | done\n## Open Items\n- a | in-flight\n## In-Flight Teammates\n" + record.InflightHeader + "\na2 | dev | y | t | in-flight\n",
	"twice, the second bare":  "## In-Flight Teammates\n" + record.InflightHeader + "\n## Other\n## In-Flight Teammates\na2 | dev | y | t | in-flight\n| a3 | dev | y | t | in-flight |\n",
	"header in capitals":      inflightSnap("Agent | Role | Deliverable | Dispatched-At | STATUS", "a1 | dev | x | t | in-flight"),
}

// The table reader against today's stop-guard reader, on every row shape: the same verdict, the same count of
// data rows and the same in-flight rows. One shape differs on purpose and is pinned here: a header that names
// dispatched-at with the status NOT last is a header for us and a data row for the old reader.
func TestInflightParseAsTheOldReader(t *testing.T) {
	lib := inflightOldHook(t, "ai-dlc-handoff-pending"+".sh")
	w, _ := basetest.World(t)
	for name, snap := range inflightShapes {
		p := filepath.Join(w.Root, "snap.md")
		if err := os.WriteFile(p, []byte(snap), 0o644); err != nil {
			t.Fatal(err)
		}
		out := w.Run(base.Cmd{Argv: []string{"bash", "-c", `. "$1"; ai_dlc_inflight_table "$2" list`, "x", lib, p}})
		if out.Err != nil || out.Exit != 0 {
			t.Fatalf("%s: the old reader: %+v", name, out)
		}
		tab := record.InflightParse([]byte(snap))
		verdict := "1"
		if tab.AnyInFlight() {
			verdict = "0"
		}
		got := []string{verdict, strconv.Itoa(tab.DataRows())}
		for _, r := range tab.InFlightRows() {
			// the old list prints every cell before the last one of the split, the status included when an
			// empty cell follows it
			n := len(r.Cells) - 1
			got = append(got, "R\t"+strings.Join(r.Cells[:n], "\t"))
		}
		want := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
		if name == "status not last" {
			// The old reader knows no header here, so it drops the bare row with it and counts nothing; ours
			// takes the header, so the row is a data row. Neither reads it as in flight: the last cell is
			// not the status.
			if !reflect.DeepEqual(want, []string{"1", "0"}) || !reflect.DeepEqual(got, []string{"1", "1"}) {
				t.Errorf("%s: got %q, the old reader %q", name, got, want)
			}
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, the old reader %q", name, got, want)
		}
	}
}

func TestInflightPositions(t *testing.T) {
	snap := "# S\n## In-Flight Teammates\n\n| agent | role | deliverable | dispatched-at | status |\n|---|---|---|---|---|\n| a1 x | dev | out/a.md | t1 | in-flight |\nprose | here\n| a2 | qa | out/b.md | t2 | done |\n## Context Reminders\n| a3 | qa | o | t | in-flight |\n"
	tab := record.InflightParse([]byte(snap))
	if !tab.Found || tab.SectionLine != 1 || tab.SectionEnd != 8 {
		t.Fatalf("section: %+v", tab)
	}
	if tab.HeaderLine != 3 || !tab.HeaderPiped || tab.Columns != 5 || tab.StatusColumn != 4 {
		t.Fatalf("header: %+v", tab)
	}
	var lines []int
	for _, r := range tab.Rows {
		lines = append(lines, r.Line)
	}
	if !reflect.DeepEqual(lines, []int{4, 5, 7}) {
		t.Fatalf("row lines %v: the prose line and the row of the next section are not rows", lines)
	}
	if !tab.Rows[0].Separator || tab.DataRows() != 2 {
		t.Errorf("the separator is a row with no teammate: %+v", tab.Rows[0])
	}
	if !reflect.DeepEqual(tab.Rows[1].Cells, []string{"a1 x", "dev", "out/a.md", "t1", "in-flight"}) {
		t.Errorf("cells: %q", tab.Rows[1].Cells)
	}
	// by header name, as the dispatch hooks read a row
	if _, st, del, ok := tab.RowOf("a1"); !ok || st != "in-flight" || del != "out/a.md" {
		t.Errorf("RowOf(a1) = %q %q %v", st, del, ok)
	}
	if _, _, _, ok := tab.RowOf("a"); ok {
		t.Error("RowOf matched a prefix of an agent id")
	}
	if _, _, _, ok := tab.RowOf("a3"); ok {
		t.Error("RowOf found a row of another section")
	}
	if v, ok := tab.Cell(tab.Rows[2], record.InflightDispatchedCell); !ok || v != "t2" {
		t.Errorf("Cell = %q %v", v, ok)
	}
	// the two readings of one row agree when the status is the last cell
	for _, r := range tab.Rows[1:] {
		if byName, _ := tab.Cell(r, record.InflightStatusCell); byName != r.Status {
			t.Errorf("row %d: by name %q, last cell %q", r.Line, byName, r.Status)
		}
	}
	// a bare header, and none
	bare := record.InflightParse([]byte("## In-Flight Teammates\n" + record.InflightHeader + "\n"))
	if bare.HeaderLine != 1 || bare.HeaderPiped || bare.Columns != 5 || bare.StatusColumn != 4 || len(bare.Rows) != 0 {
		t.Errorf("bare header: %+v", bare)
	}
	none := record.InflightParse([]byte("## In-Flight Teammates\n| a1 | dev | x | t | in-flight |\n"))
	if none.HeaderLine != -1 || none.StatusColumn != -1 || len(none.Rows) != 1 || !none.AnyInFlight() {
		t.Errorf("no header: %+v", none)
	}
	if _, _, _, ok := none.RowOf("a1"); ok {
		t.Error("RowOf answered with no header to name the cells")
	}
	if gone := record.InflightParse([]byte("# S\n")); gone.Found || gone.SectionLine != -1 || gone.HeaderLine != -1 {
		t.Errorf("no section: %+v", gone)
	}
	// a header that names dispatched-at wins over an earlier line that only ends in status
	two := record.InflightParse([]byte("## In-Flight Teammates\nold | status\nagent | role | deliverable | dispatched-at | status\na1 | r | d | t | done\n"))
	if two.HeaderLine != 2 || two.Columns != 5 {
		t.Errorf("two headers: %+v", two)
	}
}

func TestInflightRead(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		if _, found, err := record.InflightRead(w); err != nil || found {
			t.Fatalf("no snapshot: found %v, err %v", found, err)
		}
		p := record.InflightSnapshotPath(w)
		if want := filepath.Join(w.Root, "_bmad-output", "pipeline-snapshot.md"); p != want {
			t.Fatalf("path %s, want %s", p, want)
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(inflightShapes["bare rows"]), 0o644)
		tab, found, err := record.InflightRead(w)
		if err != nil || !found || !tab.AnyInFlight() || tab.DataRows() != 2 {
			t.Fatalf("read: %+v %v %v", tab, found, err)
		}
		if os.Getuid() != 0 {
			os.Chmod(p, 0)
			if _, _, err := record.InflightRead(w); err == nil {
				t.Error("a snapshot that cannot be read was answered as no table")
			}
			os.Chmod(p, 0o644)
		}
	}
}
