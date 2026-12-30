package gate

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

func TestCloseEntryReadsBack(t *testing.T) {
	f := closeWorld(t, "planning")
	snap := f.at(record.SnapshotPath(f.w))
	put(t, f.w, snap, strings.Replace(get(t, f.w, snap), "validation_intensity: none", "validation_intensity: full", 1)+"\n- own_field: a, b\n- Gate: no\n")
	put(t, f.w, f.at(record.GatelogPath(f.w)), "# Gate Log\n\n## Gate Log: Sprint 3 — story gate (old)\n\nGate: story | nonce: story-1\n\n| Check | Result | Evidence |\n|---|---|---|\n| [core] 1 — x | PASSED | y |")
	f.want(0, "close PASS")
	s := f.entry()
	if !s.Entry || s.Sprint != 4 || s.Title != "planning gate (discovery)" || s.Gate != "planning" || !slices.Equal(s.Times, []string{"2030-01-02T03:00:00"}) {
		t.Errorf("the heading: %+v", s)
	}
	for key, want := range map[string]string{"validation_intensity": "full", "steering_violations": "3", "hard_block_fail": "false", "own_field": "a, b", "Timestamp": closeTS} {
		if got, _ := s.Field(key); got != want {
			t.Errorf("%s is %q", key, got)
		}
	}
	if !slices.Equal(s.Stories, []record.GatelogStory{{Story: "4-1-first", State: "review"}}) {
		t.Errorf("the stories: %+v", s.Stories)
	}
	var want, got []string
	for _, r := range f.run.Rows {
		if r.ID != "14" {
			want = append(want, r.ID)
		}
	}
	for _, r := range s.Rows {
		got = append(got, r.Check)
		if len(r.Cells) != 3 || r.Catalog != "core" || r.Title == "" || r.Evidence == "" {
			t.Errorf("row %+v", r)
		}
	}
	if !slices.Equal(got, append(want, "14")) {
		t.Errorf("the rows: %v", got)
	}
	last := s.Rows[len(s.Rows)-1]
	if last.Header != nil || s.Lines[last.Line-s.Line-1] != "" || !strings.HasSuffix(last.Evidence, closeTokens) {
		t.Errorf("the snapshot's row: %+v", last)
	}
	for id, want := range map[string][3]string{
		"2a":      {"SKIPPED", "empty", "reason=empty no / escalation examined=0"},
		"25":      {"PASSED", "", "out/25.out:1 3 things looked at examined=3"},
		"1":       {"PASSED", "", "verdict.json PASS: seen 1 / at line 2"},
		"13":      {"PASSED", "", "recorded by the lead at this nonce"},
		"H1":      {"SKIPPED", "", "recorded by the lead at this nonce: no strategy / here"},
		"failure": {"SKIPPED", "", "no Gate Failure was recorded at this nonce"},
		"12":      {"PASSED", "", "this entry, nonce " + f.nonce},
	} {
		if r := f.logRow(id); r.Result != want[0] || r.Reason != want[1] || r.Evidence != want[2] {
			t.Errorf("row %s: %q %q %q", id, r.Result, r.Reason, r.Evidence)
		}
	}
	if text := get(t, f.w, f.at(record.GatelogPath(f.w))); strings.Count(text, "# Gate Log\n") != 1 || !strings.Contains(text, "| y |\n\n## Gate Log: Sprint 4 ") {
		t.Errorf("the join:\n%s", text[:200])
	}
}

func TestCloseMetricsRows(t *testing.T) {
	f := closeWorld(t, "planning")
	f.want(0, "close PASS")
	var ids []string
	for _, m := range f.metrics() {
		ids = append(ids, m.Check)
		if m.V != 1 || m.Sprint != 4 || m.Gate != "planning" || m.Phase != "discovery" || m.TS != closeTS || m.SHA != f.sha || m.Catalog != "core" || m.WaiverID != nil || m.TokSlice < 1 {
			t.Errorf("row %+v", m)
		}
	}
	for _, id := range []string{"12", "13", "14", "15", "failure"} {
		if slices.Contains(ids, id) {
			t.Errorf("%s has a row", id)
		}
	}
	if len(ids) != len(f.run.Rows)-5 {
		t.Errorf("%d rows", len(ids))
	}
	for id, want := range map[string][2]string{"1": {"PASS", `"verdict.json"`}, "2a": {"NA", `"reason=empty"`}, "26": {"PASS", `"-"`}, "H1": {"NA", `"-"`}, "25": {"PASS", `"out/25.out:1"`}} {
		if m := f.metric(id); m.Verdict != want[0] || string(m.Evidence) != want[1] {
			t.Errorf("%s: %s %s", id, m.Verdict, m.Evidence)
		}
	}
	if got := f.metric("1").TokSlice; got != (len("<!-- CHECK_LOADED: 1 -->")+1+100)/4 {
		t.Errorf("tok_slice %d", got)
	}
	line, _, _ := strings.Cut(get(t, f.w, f.at(record.GatelogMetricsPath(f.w))), "\n")
	if want := `{"v":1,"sprint":4,"gate":"planning","phase":"discovery","ts":"` + closeTS + `","sha":"` + f.sha + `","catalog":"core","check":"1","title":"`; !strings.HasPrefix(line, want) {
		t.Errorf("the first row: %s", line)
	}
}

// Row 22 comes from the ledger alone. Waived, there or by the adjudicator, is no pass in the lines, the log or the
// metrics. The ledger holds the judged one as PASS, with the waiver in its note.
func TestCloseWaived(t *testing.T) {
	f := closeWorld(t, GateImplementation3)
	f.lead("22", resWaived, "S4 first ; S4 second")
	f.verdict(map[string]string{"1": resFailWaived + " S4 wé"})
	more := f.covered("S4 wé", "OVERRIDDEN", "1")
	text := f.want(0, " fail=0 skip=2 pending=0 waived=2", more...)
	at22, at22r := strings.Index(text, "GATE-RESULT 22 WAIVED "), strings.Index(text, "GATE-RESULT 22r PASS ")
	if at22 < 0 || at22r < at22 || strings.Count(text[at22:at22r], "\n") != 1 || !strings.Contains(text, "GATE-RESULT 1 FAIL_WAIVED ") {
		t.Errorf("the lines:\n%s", text)
	}
	if n := strings.Count(text, " PASS examined="); !strings.Contains(text, " pass="+itoa(n)+" ") {
		t.Errorf("the count is not the %d lines that pass:\n%s", n, text)
	}
	if f.logRow("22").Result != resWaived || f.logRow("1").Result != resFailWaived || f.ledger("1") != resPass || f.ledgerNote("1") != "FAIL_WAIVED S4 wé" || f.ledger("22") != resWaived {
		t.Error("the log or the ledger has a waived row as something else")
	}
	for id, waiver := range map[string]string{"22": "S4 first", "1": "S4 wé"} {
		if m := f.metric(id); m.Verdict != resFailWaived || m.WaiverID == nil || *m.WaiverID != waiver {
			t.Errorf("metrics %s: %+v", id, m)
		}
	}
	if !strings.Contains(get(t, f.w, f.at(record.GatelogMetricsPath(f.w))), `"waiver_id":"S4 w`+`\u00e9"`) {
		t.Error("the waiver is not escaped")
	}

	f = closeWorld(t, GateImplementation3)
	f.lead("22", resWaived, "")
	f.wantNothing(1, "names no waiver")
	f.lead("22", resWaived, "\u00a0 \u2003")
	f.wantNothing(1, "names no waiver")
	f.lead("22", resPending, "")
	f.wantNothing(1, "GATE-RESULT 22 FAIL")
	f.lead("22", resSkip, "reason=pre-ledger")
	f.want(0, "GATE-RESULT 22 SKIP examined=- evidence=ledger reason=pre-ledger")
}

// A failed check that a suppression covers stays a FAIL in everything written.
func TestCloseSuppressed(t *testing.T) {
	f := closeWorld(t, "planning")
	f.verdict(map[string]string{"4": resFail})
	f.want(0, " fail=1 ", f.covered("S4 four", "SUPPRESSED (operator)", "4")...)
	hard, _ := f.entry().Field("hard_block_fail")
	if m := f.metric("4"); m.Verdict != resFail || string(m.Evidence) != `"verdict.json"` || f.logRow("4").Result != "FAILED" || f.ledger("4") != resFail || hard != "true" {
		t.Errorf("%+v %s %s", m, f.ledger("4"), hard)
	}
	if text := get(t, f.w, f.at(record.GatelogMetricsPath(f.w))); strings.Count(text, "suppressed_by") != 1 || !strings.Contains(text, `,"suppressed_by":[["S4 four","3","2030-01-02T02:00:00"]]}`+"\n") {
		t.Errorf("the entry is not on the row, or on another one:\n%s", text)
	}
	f.wantNothing(0, " fail=1 ", "--transcript-dir", "sessions")
}

// The row a close wrote is read by the suppression check: the entry as it was passes, and one given more gates or a
// later time does not, for a plain failure and for a waived one.
func TestCloseSuppressedThenEdited(t *testing.T) {
	for _, verdict := range []string{resFail, resFailWaived + " S4 four"} {
		f := closeWorld(t, "planning")
		f.verdict(map[string]string{"4": verdict})
		more := f.covered("S4 four", "SUPPRESSED (operator)", "4")
		entry := get(t, f.w, pendingFile)
		put(t, f.w, pendingFile, strings.Replace(entry, "after:** 3", "after:** 2", 1))
		f.want(0, "close PASS", more...)
		for _, c := range []struct{ text, says string }{
			{strings.Replace(entry, "after:** 3", "after:** 2", 1), ""},
			{entry, "its lifetime was 2 gates and reads 3"},
			{strings.NewReplacer("after:** 3", "after:** 2", "T02:00:00Z", "T02:00:01Z").Replace(entry), "its authorization time was 2030-01-02T02:00:00 and reads 2030-01-02T02:00:01"},
		} {
			put(t, f.w, pendingFile, c.text)
			r := base.Call(f.w, checks.SuppressVerb, "--escalations", pendingFile)
			said := ""
			for _, g := range r.Findings {
				said += g.Rule + " " + g.Text
			}
			if c.says == "" && (r.Exit != 0 || said != "") || c.says != "" && (r.Exit != 1 || !strings.HasPrefix(said, checks.SuppressRuleEdited) || !strings.Contains(said, c.says)) {
				t.Errorf("%s, %q: exit %d, %q %s", verdict, c.says, r.Exit, said, r.PrintedErr)
			}
		}
	}
}

func TestCloseExtensions(t *testing.T) {
	f := closeWorld(t, "planning")
	f.core("skills/ai-dlc/extensions/own-check.md", strings.Repeat("é", 100))
	for id, row := range map[string]record.GateRunRow{
		"own-a": {Kind: KindScript, Result: resPass, Examined: "2", Evidence: "o:1", Message: "two"},
		"own-b": {Kind: KindLead, Result: resPending, Examined: "-", Evidence: "-", Message: "waits"}} {
		row.ID = id
		f.run.Rows = append(f.run.Rows, row)
		f.run.Ext = append(f.run.Ext, record.GateRunExt{ID: id, Entry: "extensions/own-check.md"})
	}
	f.record()
	text := f.wantNothing(1, "GATE-RESULT own-b FAIL")
	if strings.Contains(text, "GATE-RESULT own-a") {
		t.Error("an armed check is owed")
	}
	f.lead("own-b", resSkip, "not | here")
	f.want(0, "GATE-RESULT own-b SKIP examined=- evidence=ledger recorded by the lead: not | here")
	if r := f.logRow("own-b"); r.Catalog != "ext:own-check" || r.Evidence != "recorded by the lead at this nonce: not / here" {
		t.Errorf("%+v", r)
	}
	if m := f.metric("own-a"); m.Catalog != "extension:own-check" || m.TokSlice != 50 || m.Verdict != resPass {
		t.Errorf("%+v", m)
	}
}

func TestCloseSensorInTheSnapshot(t *testing.T) {
	f := closeWorld(t, "planning")
	if err := record.StatefileSensorWrite(f.w, record.StatefileSensor{LastLevel: "imminent", LastFireTokens: record.StatefileKnown(1200), LastFireTurn: record.StatefileKnown(7)}); err != nil {
		t.Fatal(err)
	}
	f.want(0, "close PASS")
	snap := record.SnapshotParse([]byte(get(t, f.w, f.at(record.SnapshotPath(f.w)))))
	for key, want := range map[string]string{"context_reminders_sent": "red", "last_red_fire_tokens": "1200", "last_red_fire_turns": "7", "last_yellow_fire_tokens": "null"} {
		if got, _ := record.SnapshotKey(snap, record.SnapshotSectionReminders, key); got != want {
			t.Errorf("%s: %q", key, got)
		}
	}
}

// TestCloseLogCutShort: a log entry that lacks its end is not taken for a written one.
func TestCloseLogCutShort(t *testing.T) {
	f := closeWorld(t, "planning")
	f.want(0, "close PASS")
	path := f.at(record.GatelogPath(f.w))
	whole := get(t, f.w, path)
	f.wantNothing(0, "close PASS")
	last := strings.LastIndex(whole, "\n| ")
	for name, text := range map[string]string{"before its last row": whole[:last+1], "in its last row": whole[:len(whole)-3],
		"in that row, another entry after it":         whole[:len(whole)-3] + "\n\n## Gate Log: Sprint 9\n\nnonce: x\n",
		"another check in place of it, one after it":  strings.Replace(whole, "| [core] 14 ", "| [core] 14a ", 1) + "\n## Gate Log: Sprint 9\n\nnonce: x\n",
		"in its label, another after it":              whole[:last+9] + "\n\n## Gate Log: Sprint 9\n\nnonce: x\n",
		"before its last row, another entry after it": whole[:last+1] + "\n## Gate Log: Sprint 9\n\nnonce: x\n\n| [core] 14 — x | PASSED | y |\n"} {
		put(t, f.w, path, text)
		f.wantNothing(2, "was cut short")
		if t.Failed() {
			t.Fatal(name)
		}
	}
	put(t, f.w, path, whole+"\n## Gate Log: Sprint 9\n\nnonce: x\n")
	f.wantNothing(0, "close PASS")
	// An entry that is whole but for the end of its last line is written: the next entry begins on a line of its own.
	put(t, f.w, path, strings.TrimSuffix(whole, "\n"))
	f.wantNothing(0, "close PASS")
}

// TestCloseLogNamesTheNonceElsewhere: the words an entry is known by, in another gate's entry, are no entry.
func TestCloseLogNamesTheNonceElsewhere(t *testing.T) {
	f := closeWorld(t, "planning")
	path := f.at(record.GatelogPath(f.w))
	put(t, f.w, path, "# Gate Log\n\n## Gate Log: Sprint 9\n\nGate: story | nonce: x\n\n| Check | Result | Evidence |\n|---|---|---|\n| [core] 14 — x | PASSED | nonce: "+f.nonce+" |\n")
	f.wantNothing(2, "line 9 holds the words")
	put(t, f.w, path, "# Gate Log\n\n## Notes of a hand\n\nGate: planning | nonce: "+f.nonce+"\n")
	f.wantNothing(2, "line 5 holds the words")
	put(t, f.w, path, "# Gate Log\n\n## Gate Log: Sprint 9\n\nGate: story | nonce: x\n\n| [core] 14 — x | PASSED | y |\n")
	f.want(0, "close PASS")
	if !strings.Contains(get(t, f.w, path), "nonce: "+f.nonce) {
		t.Error("no entry")
	}
}

type closeHeldFS struct {
	base.FS
	append func(path string)
}

func (f closeHeldFS) Append(p string, b []byte, m uint32) error {
	f.append(p)
	return f.FS.Append(p, b, m)
}

// TestCloseMetricsUnderTheLock: the metrics are added while the log's lock is held.
func TestCloseMetricsUnderTheLock(t *testing.T) {
	f := closeWorld(t, "planning")
	held, seen := false, 0
	lock := f.w.Lock
	f.w.Lock = func(l base.LockSpec) (func(), error) {
		unlock, err := lock(l)
		if err != nil || l.Dir != record.GatelogLock(f.w).Dir {
			return unlock, err
		}
		held = true
		return func() { held = false; unlock() }, nil
	}
	f.w.FS = closeHeldFS{f.w.FS, func(p string) {
		if p == record.GatelogMetricsPath(f.w) {
			seen++
			if !held {
				t.Error("the metrics are written with no lock")
			}
		}
	}}
	f.want(0, "close PASS")
	if seen != 1 || held {
		t.Errorf("written %d times; held after it: %v", seen, held)
	}
}
