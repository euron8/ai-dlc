package record_test

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const gatelogSh = ".sh"

// gatelogEntry is one entry as today's gate runner composes it, copied by hand from its format strings
// (compose_entry and mkrow in gate_run.py); no test runs that program. The snapshot check's row stands after a
// blank line of its own.
const gatelogEntry = "## Gate Log: Sprint 7 — story gate (story-creation)\n" +
	"\n" +
	"Timestamp: 2030-01-02T03:04:05Z\n" +
	"Gate: story | nonce: story-20300102T030405Z\n" +
	"validation_intensity: standard\n" +
	"steering_violations: 2\n" +
	"hard_block_fail: false\n" +
	"open_waivers[]: W-1, W-2\n" +
	"story_status:\n" +
	"  7-1-a: ready-for-dev\n" +
	"  7-2-b: absent\n" +
	"\n" +
	"| Check | Result | Evidence |\n" +
	"|---|---|---|\n" +
	"| [core] 5 — Story lifecycle | PASSED | _bmad-output/gate-run/r/5.out ok examined=3 |\n" +
	"| [core] 22 — Escalations / waivers | WAIVED | recorded by the lead at this nonce: a/b |\n" +
	"| [core] H1 — H1 | SKIPPED (empty) | reason=empty nothing to examine |\n" +
	"| [ext:local-ui] 9-ui | PASSED | recorded by the lead at this nonce |\n" +
	"\n" +
	"| [core] 14 — Update pipeline snapshot | PASSED | snapshot updated through snapshot-update" + gatelogSh +
	"; verdict" + gatelogSh + " validate-artifact-budget --only pipeline-snapshot.md: PASS 1200 tok |\n"

func TestGatelogSectionsOfTodaysEntry(t *testing.T) {
	all := record.GatelogSections([]byte("# Gate Log\n\n" + gatelogEntry))
	if len(all) != 2 {
		t.Fatalf("%d sections, want the title's and the entry's", len(all))
	}
	if p := all[0]; p.Line != 1 || p.Heading != "" || p.Entry || !reflect.DeepEqual(p.Lines, []string{"# Gate Log", ""}) {
		t.Errorf("before the first heading: %+v", p)
	}
	s := all[1]
	if s.Line != 3 || !s.Entry || s.Sprint != 7 || s.Title != "story gate (story-creation)" || s.Gate != "story" || s.Nonce != "story-20300102T030405Z" {
		t.Errorf("heading: %+v", s)
	}
	if strings.Join(s.Lines, "\n")+"\n" != gatelogEntry {
		t.Error("the lines are not the entry's")
	}
	if !reflect.DeepEqual(s.Times, []string{"2030-01-02T03:04:05"}) {
		t.Errorf("times %v", s.Times)
	}
	for k, want := range map[string]string{"Timestamp": "2030-01-02T03:04:05Z", "Gate": "story", "steering_violations": "2", "hard_block_fail": "false", "open_waivers[]": "W-1, W-2", "story_status": ""} {
		if v, ok := s.Field(k); !ok || v != want {
			t.Errorf("%s: %q %v", k, v, ok)
		}
	}
	if _, ok := s.Field("nonce"); ok {
		t.Error("a field nobody wrote was found")
	}
	if !reflect.DeepEqual(s.Stories, []record.GatelogStory{{"7-1-a", "ready-for-dev"}, {"7-2-b", "absent"}}) {
		t.Errorf("stories %v", s.Stories)
	}
	type row struct {
		line                                  int
		catalog, check, title, result, reason string
		headed                                bool
	}
	var got []row
	for _, r := range s.Rows {
		got = append(got, row{r.Line, r.Catalog, r.Check, r.Title, r.Result, r.Reason, r.Header != nil})
	}
	want := []row{
		{17, "core", "5", "Story lifecycle", "PASSED", "", true},
		{18, "core", "22", "Escalations / waivers", "WAIVED", "", true},
		{19, "core", "H1", "H1", "SKIPPED", "empty", true},
		{20, "ext:local-ui", "9-ui", "", "PASSED", "", true},
		{22, "core", "14", "Update pipeline snapshot", "PASSED", "", false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows\n%v\nwant\n%v", got, want)
	}
	if n := len(s.Rows); n > 0 && !strings.HasSuffix(s.Rows[n-1].Evidence, "PASS 1200 tok") {
		t.Errorf("evidence %q", s.Rows[n-1].Evidence)
	}
}

// Rows and headings a hand wrote: nothing is dropped, and what is not said is empty.
func TestGatelogSectionsByHand(t *testing.T) {
	text := "| 14 | lead | before any heading |\n" +
		"## Gate: architecture 2030-01-02T03:04Z, again 2030-01-03T00:00:09Z\r\n" +
		"story_status: none\r\n" +
		"| 14 | PASS (lead) | e |\r\n" +
		"Timestamp: 2031-01-01T00:00:00Z\n" +
		"discharge: 7-1-a AC1 x MET\n" +
		"|14- Update|PASS|\n" +
		"| some words | — | a \\| b | 4 |\n" +
		"## Gate Log: Sprint 7b\n" +
		"## Gate Log: Sprint 12\n" +
		"## Gate Log: Sprint x\n"
	s := record.GatelogSections([]byte(text))
	if len(s) != 5 {
		t.Fatalf("%d sections", len(s))
	}
	if len(s[0].Rows) != 1 || s[0].Rows[0].Check != "14" || s[0].Heading != "" {
		t.Errorf("%+v", s[0])
	}
	h := s[1]
	if h.Entry || h.Line != 2 || !reflect.DeepEqual(h.Times, []string{"2030-01-02T03:04:00", "2030-01-03T00:00:09"}) || len(h.Stories) != 0 {
		t.Errorf("a time after the first table line is not the heading's: %+v", h)
	}
	if v, ok := h.Field("story_status"); !ok || v != "none" {
		t.Errorf("story_status %q %v", v, ok)
	}
	if len(h.Rows) != 3 || h.Rows[0].Result != "PASS" || h.Rows[0].Reason != "lead" || h.Rows[1].Check != "14" || h.Rows[1].Line != 7 ||
		h.Rows[2].Check != "" || h.Rows[2].Evidence != `a \| b` || len(h.Rows[2].Cells) != 4 {
		t.Errorf("rows %+v", h.Rows)
	}
	if s[2].Entry || !s[3].Entry || s[3].Sprint != 12 || s[4].Entry {
		t.Errorf("entries: %v %v %v", s[2].Entry, s[3].Entry, s[4].Entry)
	}
	if got := record.GatelogSections(nil); got != nil {
		t.Errorf("an empty log: %v", got)
	}
}

func TestGatelogSprintLines(t *testing.T) {
	log := "# Gate Log\n## Gate Log: Sprint 7 — a\n1\n## Deploy notes\n2\n## Gate Log: Sprint 7\n3\n## Gate Log: Sprint 70\n4\n## Gate Log: Sprint 7\t\n5\n## Gate Log: Sprint 7b\n6\n"
	want := []string{"## Gate Log: Sprint 7 — a", "1", "## Deploy notes", "2", "## Gate Log: Sprint 7", "3", "## Gate Log: Sprint 7\t", "5"}
	if got := record.GatelogSprintLines([]byte(log), 7); !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
	if got := record.GatelogSprintLines([]byte(log), 8); got != nil {
		t.Errorf("a sprint with no entry: %q", got)
	}
}

func TestGatelogJoin(t *testing.T) {
	for _, c := range []struct{ label, have, want string }{
		{"no log", "", "# Gate Log\n\n"},
		{"only the title", "# Gate Log\n", "\n"},
		{"no newline at the end", "x", "\n\n"},
		{"a blank line at the end", "x\n\n", ""},
	} {
		if got, err := record.GatelogJoin([]byte(c.have), []byte(gatelogEntry)); err != nil || string(got) != c.want+gatelogEntry {
			t.Errorf("%s: %q %v", c.label, got, err)
		}
	}
	if got, err := record.GatelogJoin([]byte("x\n"), []byte("## Gate Log: Sprint 7")); err != nil || string(got) != "\n## Gate Log: Sprint 7\n" {
		t.Errorf("a bare heading with no newline: %q %v", got, err)
	}
	for _, bad := range []string{"", "\n" + gatelogEntry, "# Gate Log: Sprint 7\n", "## Gate: story\n", "## Gate Log: Sprint 7b\n", "## Gate Log: Sprint \n"} {
		if got, err := record.GatelogJoin(nil, []byte(bad)); err == nil {
			t.Errorf("%q was joined as %q", bad, got)
		}
	}
}

func TestGatelogAppend(t *testing.T) {
	statefileBoth(t, func(t *testing.T, w base.World) {
		p := record.GatelogPath(w)
		if p != filepath.Join(w.Root, "_bmad-output", "implementation-artifacts", "gate-log.md") {
			t.Fatal(p)
		}
		if _, ok, err := record.GatelogRead(w); ok || err != nil {
			t.Errorf("no log: %v %v", ok, err)
		}
		if err := record.GatelogAppend(w, []byte("prose\n")); err == nil || statefileThere(p) {
			t.Errorf("an entry no reader finds: %v", err)
		}
		again := strings.ReplaceAll(gatelogEntry, "T030405Z", "T040405Z")
		for _, e := range []string{gatelogEntry, again} {
			if err := record.GatelogAppend(w, []byte(e)); err != nil {
				t.Fatal(err)
			}
		}
		// What today's writer leaves: the log without its trailing newlines, a blank line, the entry.
		want := "# Gate Log\n\n" + gatelogEntry + "\n" + again
		data, ok, err := record.GatelogRead(w)
		if !ok || err != nil || string(data) != want {
			t.Errorf("%v %v\n%s", ok, err, data)
		}
		if !record.GatelogHasNonce(data, "story-20300102T040405Z") || record.GatelogHasNonce(data, "story-20300102T050405Z") || record.GatelogHasNonce(data, "") {
			t.Error("the nonce question")
		}
		statefileUnreadable(t, p, func() {
			if _, _, err := record.GatelogRead(w); err == nil {
				t.Error("unreadable was answered as a log")
			}
			if err := record.GatelogAppend(w, []byte(gatelogEntry)); err == nil {
				t.Error("an entry went into a log that could not be read")
			}
		})
		if statefileGet(t, p) != want {
			t.Error("a refused append moved the log")
		}
		statefilePut(t, p, "")
		if data, ok, err := record.GatelogRead(w); !ok || err != nil || len(record.GatelogSections(data)) != 0 {
			t.Errorf("an empty log: %v %v", ok, err)
		}
	})
}

// Expected bytes written by hand from the rules of Python's json.dumps with separators (",", ":").
func TestGatelogMetricsLines(t *testing.T) {
	class, waiver, none := "cé", "W <&> 1", ""
	full := record.GatelogMetric{V: 1, Sprint: 7, Gate: "story", Phase: "story-creation", TS: "2030-01-02T03:04:05Z", SHA: "abc", Catalog: "core",
		Check: "5", Title: "T", Verdict: "PASS", Evidence: record.GatelogEvidence("e"), TokSlice: 12}
	with := func(f func(*record.GatelogMetric)) record.GatelogMetric { r := full; f(&r); return r }
	line := func(title, class, evidence, tail string) string {
		return `{"v":1,"sprint":7,"gate":"story","phase":"story-creation","ts":"2030-01-02T03:04:05Z","sha":"abc","catalog":"core","check":"5","title":` + title +
			`,"verdict":"PASS","defect_class":` + class + `,"evidence":` + evidence + `,"tok_slice":12` + tail + "}\n"
	}
	for _, c := range []struct {
		label string
		row   record.GatelogMetric
		want  string
	}{
		{"plain", full, line(`"T"`, `null`, `"e"`, ``)},
		{"a dash and an emoji", with(func(r *record.GatelogMetric) { r.Title = "a — \U0001F600" }), line(`"a \u2014 \ud83d\ude00"`, `null`, `"e"`, ``)},
		{"quotes and backslashes", with(func(r *record.GatelogMetric) { r.Title = `"\/` }), line(`"\"\\/"`, `null`, `"e"`, ``)},
		{"control characters", with(func(r *record.GatelogMetric) { r.Title = "\b\t\n\f\r\x00\x1f\x7f" }), line(`"\b\t\n\f\r\u0000\u001f\u007f"`, `null`, `"e"`, ``)},
		{"a class and a waiver", with(func(r *record.GatelogMetric) { r.DefectClass, r.WaiverID = &class, &waiver }), line(`"T"`, `"c\u00e9"`, `"e"`, `,"waiver_id":"W <&> 1"`)},
		{"an empty waiver is still written", with(func(r *record.GatelogMetric) { r.WaiverID = &none }), line(`"T"`, `null`, `"e"`, `,"waiver_id":""`)},
		{"evidence as another program quotes it", with(func(r *record.GatelogMetric) { r.Evidence = json.RawMessage(`[ "a \u003c\\ é", 1 ,{"k\"" : null}]`) }), line(`"T"`, `null`, `["a <\\ \u00e9",1,{"k\"":null}]`, ``)},
	} {
		got, err := record.GatelogMetricsLines([]record.GatelogMetric{c.row})
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %v\n%s%s", c.label, err, got, c.want)
		}
		if back, skipped := record.GatelogMetricsParse(got); skipped != 0 || len(back) != 1 || back[0].Title != c.row.Title || (back[0].WaiverID == nil) != (c.row.WaiverID == nil) {
			t.Errorf("%s: does not read back: %+v", c.label, back)
		}
	}
	for _, bad := range []string{"", "plain", `"a" "b"`} {
		if got, err := record.GatelogMetricsLines([]record.GatelogMetric{full, with(func(r *record.GatelogMetric) { r.Evidence = json.RawMessage(bad) })}); err == nil || got != nil {
			t.Errorf("evidence %q was written: %s", bad, got)
		}
	}
}

func TestGatelogMetricsAppend(t *testing.T) {
	w, _ := basetest.World(t)
	p := record.GatelogMetricsPath(w)
	if err := record.GatelogMetricsAppend(w, nil); err != nil || statefileThere(p) {
		t.Errorf("no rows: %v", err)
	}
	row := record.GatelogMetric{V: 1, Gate: "story", TS: "T1", Check: "5", Evidence: record.GatelogEvidence("a\nb")}
	if err := record.GatelogMetricsAppend(w, []record.GatelogMetric{row, {Check: "6"}}); err == nil || statefileThere(p) {
		t.Errorf("a run with a bad row was written in part: %v", err)
	}
	later := row
	later.TS = "T0"
	for _, rows := range [][]record.GatelogMetric{{row, row}, {later}} {
		if err := record.GatelogMetricsAppend(w, rows); err != nil {
			t.Fatal(err)
		}
	}
	rows, skipped, err := record.GatelogMetricsRead(w)
	if err != nil || skipped != 0 || !reflect.DeepEqual(rows, []record.GatelogMetric{row, row, later}) {
		t.Errorf("%+v %d %v", rows, skipped, err)
	}
	if ts, _ := record.GatelogMetricsLastTime(w); ts != "T0" {
		t.Errorf("last time %q", ts)
	}
}
