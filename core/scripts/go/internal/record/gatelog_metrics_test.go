package record_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const gatelogRowA = `{"v":1,"sprint":7,"gate":"story","phase":"gate-validation","ts":"2030-01-02T03:04:05Z","sha":"abc","catalog":"core","check":"5","title":"T","verdict":"PASS","defect_class":null,"evidence":"e","tok_slice":12}`
const gatelogRowB = `{"v":1,"sprint":7,"gate":"story","phase":"gate-validation","ts":"2029-12-31T00:00:00Z","sha":"abc","catalog":"core","check":"22","title":"T","verdict":"FAIL_WAIVED","defect_class":null,"evidence":["a","b"],"tok_slice":1,"waiver_id":"W-1"}`

func TestGatelogMetricsParse(t *testing.T) {
	data := []byte(gatelogRowA + "\n\nnot json\n[1,2]\n" + gatelogRowB + "\n{\"v\":1,\n" + gatelogRowA + " trailing\n" + gatelogRowA + gatelogRowB + "\n")
	rows, skipped := record.GatelogMetricsParse(data)
	if len(rows) != 2 || skipped != 5 {
		t.Fatalf("rows %d, skipped %d; want 2 rows in file order and 5 lines skipped (a blank line is neither; text after an object, or two objects, is a bad line)", len(rows), skipped)
	}
	if rows[0].Check != "5" || rows[0].Sprint != 7 || rows[0].TokSlice != 12 || rows[0].DefectClass != nil || rows[0].WaiverID != nil || string(rows[0].Evidence) != `"e"` {
		t.Errorf("first row: %+v", rows[0])
	}
	if rows[1].WaiverID == nil || *rows[1].WaiverID != "W-1" || rows[1].Verdict != "FAIL_WAIVED" {
		t.Errorf("second row: %+v", rows[1])
	}
}

// The last time is the last row's in FILE order, never the greatest; a damaged row that still carries its
// time answers; a row with no time does not move it.
func TestGatelogMetricsLastTS(t *testing.T) {
	for _, c := range []struct{ label, data, want string }{
		{"empty", "", ""},
		{"one row", gatelogRowA + "\n", "2030-01-02T03:04:05Z"},
		{"the later row holds the EARLIER time", gatelogRowA + "\n" + gatelogRowB + "\n", "2029-12-31T00:00:00Z"},
		{"a row with no time after it", gatelogRowA + "\n{\"v\":1}\n", "2030-01-02T03:04:05Z"},
		{"spaces round the colon, no final newline", gatelogRowA + "\n" + `{"ts" : "T2"`, "T2"},
		{"another key that ends in ts", `{"starts":"x","ts":"T3"}` + "\n", "T3"},
		{"a time that is not a string", `{"ts":5}` + "\n", ""},
		{"a NUL before the time", gatelogRowA + "\n{\"gate\":\"x\x00\",\"ts\":\"2031-01-01T00:00:00Z\"}\n", "2030-01-02T03:04:05Z"},
	} {
		if got := record.GatelogMetricsLastTS([]byte(c.data)); got != c.want {
			t.Errorf("%s: got %q, want %q", c.label, got, c.want)
		}
	}
}

func TestGatelogMetricsRead(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		p := record.GatelogMetricsPath(w)
		if want := filepath.Join(w.Root, "_bmad-output", "implementation-artifacts", "gate-metrics.jsonl"); p != want {
			t.Fatalf("path %s, want %s", p, want)
		}
		if rows, skipped, err := record.GatelogMetricsRead(w); err != nil || rows != nil || skipped != 0 {
			t.Errorf("no ledger: %v %d %v", rows, skipped, err)
		}
		if ts, err := record.GatelogMetricsLastTime(w); err != nil || ts != "" {
			t.Errorf("no ledger: %q %v", ts, err)
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, nil, 0o644)
		if rows, _, err := record.GatelogMetricsRead(w); err != nil || len(rows) != 0 {
			t.Errorf("an empty ledger: %v %v", rows, err)
		}
		os.WriteFile(p, []byte(gatelogRowA+"\nbad\n"+gatelogRowB+"\n"), 0o644)
		rows, skipped, err := record.GatelogMetricsRead(w)
		if err != nil || len(rows) != 2 || skipped != 1 {
			t.Errorf("read: %d rows, %d skipped, %v", len(rows), skipped, err)
		}
		if ts, err := record.GatelogMetricsLastTime(w); err != nil || ts != "2029-12-31T00:00:00Z" {
			t.Errorf("last time: %q %v", ts, err)
		}
		if os.Getuid() != 0 {
			os.Chmod(p, 0)
			if _, _, err := record.GatelogMetricsRead(w); err == nil {
				t.Error("a ledger that cannot be read was answered as no rows")
			}
			if _, err := record.GatelogMetricsLastTime(w); err == nil {
				t.Error("a ledger that cannot be read was answered as no time")
			}
			os.Chmod(p, 0o644)
		}
	}
}

// The entries a failure stood on are written as lists of three texts and read back the same; any other shape makes
// the line no metrics row.
func TestGatelogMetricsCovers(t *testing.T) {
	covers := []record.GatelogCover{{Heading: `S4 "wé" \`, Expires: "02", Authorized: "2030-01-02T02:00:00"}, {Heading: "b", Expires: "1"}}
	out, err := record.GatelogMetricsLines([]record.GatelogMetric{{Evidence: record.GatelogEvidence("e"), SuppressedBy: covers}, {Evidence: record.GatelogEvidence("e")}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `,"suppressed_by":[["S4 \"w\u00e9\" \\","02","2030-01-02T02:00:00"],["b","1",""]]}`+"\n") || strings.Count(string(out), "suppressed_by") != 1 {
		t.Errorf("written: %s", out)
	}
	rows, skipped := record.GatelogMetricsParse(out)
	if skipped != 0 || len(rows) != 2 || !slices.Equal(rows[0].SuppressedBy, covers) || rows[1].SuppressedBy != nil {
		t.Errorf("read back: %+v, %d skipped", rows, skipped)
	}
	for _, bad := range []string{`"a"`, `["a","1","t"]`, `[["a","1"]]`, `[["a","1","t","x"]]`, `[["a",1,"t"]]`, `[["a",null,"t"]]`, `[{"heading":"a"}]`} {
		if rows, skipped := record.GatelogMetricsParse([]byte(`{"suppressed_by":` + bad + "}\n")); skipped != 1 {
			t.Errorf("%s is read as %+v", bad, rows)
		}
	}
	text, err := record.GatelogCoversText(map[string][]record.GatelogCover{"5": covers})
	if err != nil {
		t.Fatal(err)
	}
	if back, err := record.GatelogCoversParse(text); err != nil || !slices.Equal(back["5"], covers) {
		t.Errorf("%s: %+v %v", text, back, err)
	}
	if back, err := record.GatelogCoversParse(""); err != nil || len(back) != 0 {
		t.Errorf("no entries: %+v %v", back, err)
	}
	if _, err := record.GatelogCoversParse(`{"5":[["a"]]}`); err == nil {
		t.Error("a short entry is read")
	}
}
