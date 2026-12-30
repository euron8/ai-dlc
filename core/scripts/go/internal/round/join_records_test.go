package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// joinRecTestTail is the two check fields a joined part closes with.
const joinRecTestTail = "\n- artifact: tree/a.md\n- advisor: called\n- derivations: replayed 1\n"

// joinRecTestEntry is one entry: its heading, its disposition and any lines more.
func joinRecTestEntry(heading, disposition, more string) string {
	return "### " + heading + "\n" + more + "- disposition: " + disposition + "\n- edit: n/a (no edit)\n- derivation: none\n"
}

// joinRecTestRun runs a record verb and gives what this run alone printed.
func joinRecTestRun(w base.World, c *basetest.Control, run func(base.World, []string) base.Result, args ...string) (base.Result, string, string) {
	out, errs := len(c.Stdout()), len(c.Stderr())
	res := run(w, args)
	return res, c.Stdout()[out:], c.Stderr()[errs:]
}

func joinRecTestHas(t *testing.T, label, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s: no %q in\n%s", label, want, text)
		}
	}
}

func TestJoinRecordsArgs(t *testing.T) {
	w, c := basetest.World(t)
	rec := record.OutputPath(w, "planning-artifacts/s7/x-repair-p1.md")
	joinPartTestPut(t, w, rec, joinRecTestEntry("F-1", "repaired", ""))
	for _, row := range []struct {
		label string
		run   func(base.World, []string) base.Result
		args  []string
		exit  int
		says  string
	}{
		{"no record", JoinRecordEscalations, []string{"--sprint", "7"}, 2, ""},
		{"no sprint, escalations", JoinRecordEscalations, []string{rec}, 0, ""},
		{"no sprint, sources", JoinRecordSources, []string{rec}, 2, "REFUSED: --sprint must be a sprint number (got '')"},
		{"a sprint with its letter", JoinRecordEscalations, []string{"--sprint", "s7", rec}, 0, ""},
		{"a sprint with two letters", JoinRecordEscalations, []string{"--sprint", "ss7", rec}, 2, "(got 's7')"},
		{"a sprint of another form", JoinRecordEscalations, []string{"--sprint", "7a", rec}, 2, "(got '7a')"},
		{"an empty sprint", JoinRecordEscalations, []string{"--sprint", "", rec}, 2, "(got '')"},
		{"a sprint with no value", JoinRecordEscalations, []string{rec, "--sprint"}, 2, ""},
		{"two sprints", JoinRecordEscalations, []string{"--sprint", "7", "--sprint", "7", rec}, 2, ""},
		{"another flag", JoinRecordEscalations, []string{"--pass", rec}, 2, ""},
		{"an empty record name", JoinRecordEscalations, []string{rec, ""}, 2, ""},
		{"a record that is not there", JoinRecordEscalations, []string{rec + "x"}, 2, "needs an existing record (got '" + rec + "x')"},
		{"a second record that is not there", JoinRecordEscalations, []string{rec, rec + "x"}, 2, "needs an existing record (got '" + rec + "x')"},
		{"a directory", JoinRecordEscalations, []string{w.Root}, 2, "needs an existing record"},
	} {
		res, out, errs := joinRecTestRun(w, c, row.run, row.args...)
		if res.Exit != row.exit || !strings.Contains(errs, row.says) || (row.exit != 0) != (out == "") {
			t.Errorf("%s: exit %d out %q err %q", row.label, res.Exit, out, errs)
		}
	}
}

func TestJoinRecordsOrder(t *testing.T) {
	const after = "; pass it after this one"
	for _, row := range []struct {
		label, first, beside string
		more                 []string
		want                 string // how the refusal opens; "" for none
	}{
		{"alone", "d/x-repair-p2.md", "", nil, ""},
		{"a lane round's first", "d/x-serial-repair-p2.md", "", nil, "d/x-serial-repair-p2.md is a lane round's record"},
		{"the lane round's left out", "d/x-repair-p2.md", "x-serial-repair-p2.md", nil, "d/x-serial-repair-p2.md is the lane round's record for d/x-repair-p2.md"},
		{"another round's given", "d/x-repair-p2.md", "x-serial-repair-p2.md", []string{"d/x-serial-repair-p3.md"}, "d/x-serial-repair-p2.md is the lane round's"},
		{"the lane round's given", "d/x-repair-p2.md", "x-serial-repair-p2.md", []string{"d/x-serial-repair-p2.md"}, ""},
		{"a bare name", "x-repair-p2.md", "x-serial-repair-p2.md", nil, "./x-serial-repair-p2.md is the lane round's"},
		{"a record with no pass", "d/requirements-party-repair.md", "requirements-party-serial-repair-p1.md", nil, "d/requirements-party-serial-repair-p1.md is the lane round's"},
		{"a pass that is no number", "d/x-repair-p2b.md", "x-serial-repair-p2b.md", nil, "d/x-serial-repair-p2b.md is the lane round's"},
		{"the last pass of the name", "d/x-repair-p1-repair-p2.md", "x-repair-p1-serial-repair-p2.md", nil, "d/x-repair-p1-serial-repair-p2.md is the lane round's"},
		{"a name of no round", "d/notes.md", "notes-serial-repair-p1.md", nil, ""},
	} {
		got := joinRecordsOrder(append([]string{row.first}, row.more...), func(n string) bool { return n == row.beside })
		if row.want == "" && got != "" || !strings.HasPrefix(got, row.want) || strings.Contains(row.want, "round's record for") && !strings.HasSuffix(got, after) {
			t.Errorf("%s: %q", row.label, got)
		}
	}
}

// A record the join wrote, then its lane round's: the escalation is open in the first and closed by the second.
func TestJoinRecordEscalationsOfAJoin(t *testing.T) {
	s := joinTestNew(t)
	part := strings.Replace(joinPartTestGood, "\n- artifact:", "\n"+joinRecTestEntry("F-2 MAJOR another", "escalated", "")+"\n- artifact:", 1)
	joinPartTestPut(t, s.w, s.dir+"/1.md", part)
	if res, out, errs := s.join(); res.Exit != 0 {
		t.Fatalf("join: exit %d out %s err %s", res.Exit, out, errs)
	}
	rec, lane := s.slot+"/stories-repair-p1.md", s.slot+"/stories-serial-repair-p1.md"
	res, out, errs := joinRecTestRun(s.w, s.c, JoinRecordEscalations, "--sprint", "7", rec)
	joinRecTestHas(t, "open", out, "ESCALATIONS: "+rec+" -- every escalated entry", "ESCALATED: 1.md F-2 MAJOR another\n", "ESCALATED-COUNT: 1 (0 closed by a later repaired entry's closes: line)\n")
	if _, there := res.Values["cross_open"]; res.Exit != 0 || errs != "" || res.Values["escalated"] != "1" || res.Values["closed"] != "0" || there || strings.Contains(out, "CROSS-OPEN") {
		t.Errorf("open: %+v err %q\n%s", res, errs, out)
	}

	joinPartTestPut(t, s.w, s.dir+"/"+record.JoinPartitionName, record.JoinPartitionHeader+"\nserial\t01.md#F-8\t-\nserial\t01.md#F-9\t-\n")
	joinPartTestPut(t, s.w, lane, joinRecTestEntry("L-1 closes it", "repaired", "- source: 1.md#F-9\n- closes: 1.md F-2 MAJOR another\n"))
	res, out, errs = joinRecTestRun(s.w, s.c, JoinRecordEscalations, "--sprint", "7", rec)
	if res.Exit != 1 || out != "" || !strings.HasPrefix(errs, "REFUSED: "+lane+" is the lane round's record for "+rec) {
		t.Errorf("without its lane record: %+v out %q err %q", res, out, errs)
	}
	res, out, errs = joinRecTestRun(s.w, s.c, JoinRecordEscalations, "--sprint", "7", lane, rec)
	if res.Exit != 1 || out != "" || !strings.HasPrefix(errs, "REFUSED: "+lane+" is a lane round's record; pass") {
		t.Errorf("the lane record first: %+v out %q err %q", res, out, errs)
	}
	res, out, errs = joinRecTestRun(s.w, s.c, JoinRecordEscalations, "--sprint", "7", rec, lane)
	joinRecTestHas(t, "closed", out, "ESCALATED-CLOSED: 1.md F-2 MAJOR another\n", "ESCALATED-COUNT: 0 (1 closed by", "CROSS-OPEN: 01.md#F-8\nCROSS-OPEN-COUNT: 1\n")
	if res.Exit != 0 || errs != "" || res.Values["escalated"] != "0" || res.Values["closed"] != "1" || res.Values["cross_open"] != "1" || strings.Contains(out, "CROSS-OPEN: 01.md#F-9") {
		t.Errorf("closed: %+v err %q\n%s", res, errs, out)
	}

	// Bytes that are not those of the newest seal row are refused before anything reads them, in either place.
	if err := s.w.FS.Append(rec, []byte("more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, out, errs = joinRecTestRun(s.w, s.c, JoinRecordEscalations, "--sprint", "7", rec, lane)
	if res.Exit != 1 || out != "" || !strings.HasPrefix(errs, "REFUSED: "+rec+" ") {
		t.Errorf("changed: %+v out %q err %q", res, out, errs)
	}
}

// A refused record still reports what is open in it, and says neither that it checked out.
func TestJoinRecordEscalationsRefusedStillReports(t *testing.T) {
	w, c := basetest.World(t)
	rec := record.OutputPath(w, "planning-artifacts/s7/x-repair-p1.md")
	joinPartTestPut(t, w, rec, joinRecTestEntry("F-1", "escalated", "")+"\n"+joinRecTestEntry("F-2", "escalated", "- supersedes: x-repair-p1.md F-1\n")+"\n"+joinRecTestEntry("F-3", "done", ""))
	res, out, errs := joinRecTestRun(w, c, JoinRecordEscalations, "--sprint", "7", rec)
	joinRecTestHas(t, "refused", out, "ESCALATED: x-repair-p1.md F-2\n", "ESCALATED-SUPERSEDED: x-repair-p1.md F-1\n", "ESCALATED-COUNT: 1 (0 closed", "CHAIN: x-repair-p1.md F-2 supersedes x-repair-p1.md F-1\n")
	joinRecTestHas(t, "refused", errs, "REFUSED: x-repair-p1.md: the F-3 entry is dispositioned 'done'")
	if res.Exit != 1 || strings.Contains(out, "ESCALATIONS: ") || strings.Contains(out, "SPEC-RENDER: ") || res.Values["escalated"] != "1" {
		t.Errorf("%+v\n%s", res, out)
	}
	joinPartTestPut(t, w, rec, "# a record\n\n### F-1\ntext\n")
	res, out, errs = joinRecTestRun(w, c, JoinRecordEscalations, rec)
	if res.Exit != 1 || out != "" || !strings.Contains(errs, "carries no entry with a 'disposition:' line; no escalation can be read") {
		t.Errorf("no entry: %+v out %q err %q", res, out, errs)
	}
}

// In the first record a source covers a routed finding only below the last part the join put in it.
func TestJoinRecordEscalationsCrossOpen(t *testing.T) {
	w, c := basetest.World(t)
	slot := record.OutputPath(w, "planning-artifacts/s7")
	rec, dir := slot+"/x-repair-p1.md", slot+"/shards/x-repair-p1"
	in := joinRecTestEntry("F-1", "repaired", "- source: 2.md#F-9\n") + joinRecTestTail
	joinPartTestPut(t, w, dir+"/1.md", in)
	route := dir + "/" + record.JoinPartitionName
	joinPartTestPut(t, w, route, record.JoinPartitionHeader+"\nserial\t2.md#F-9\t-\n")
	joined := "# x\n\n<!-- shard: 1.md -->\n" + in + "\n"
	appended := joinRecTestEntry("S-1", "repaired", "- source: 02.md#F-9\n")
	ask := func(label, body, open string) {
		t.Helper()
		joinPartTestPut(t, w, rec, body)
		res, out, errs := joinRecTestRun(w, c, JoinRecordEscalations, "--sprint", "7", rec)
		if res.Exit != 0 || res.Values["cross_open"] != open || (open == "") != !strings.Contains(out, "CROSS-OPEN-COUNT: "+open) {
			t.Errorf("%s: %+v err %q\n%s", label, res, errs, out)
		}
	}
	ask("inside the joined part", joined, "1")
	ask("below it", joined+appended, "0")
	if err := w.FS.Remove(dir + "/1.md"); err != nil {
		t.Fatal(err)
	}
	ask("below it, the part gone", joined+appended, "1")
	joinPartTestPut(t, w, route, "# another file\nserial\t2.md#F-9\t-\n")
	joinPartTestPut(t, w, rec, joined)
	if res, _, errs := joinRecTestRun(w, c, JoinRecordEscalations, "--sprint", "7", rec); res.Exit != 2 || !strings.Contains(errs, "the route file is damaged") {
		t.Errorf("a file with another header: exit %d %s", res.Exit, errs)
	}
}

func TestJoinRecordSources(t *testing.T) {
	basetest.Beside(t)
	const name = "x-party-repair-p1.md"
	type world struct {
		w     base.World
		c     *basetest.Control
		seats string
		rec   string
	}
	at := func(t *testing.T, body string) world {
		w, c := basetest.World(t)
		s := world{w, c, record.OutputPath(w, joinSeatParty+"/s7"), record.OutputPath(w, "planning-artifacts/s7/"+name)}
		joinPartTestPut(t, w, s.seats+"/p-tea.md", "### F-1 a finding\n")
		joinPartTestPut(t, w, s.seats+"/.p-hid.md", "### F-1 a finding\n")
		joinPartTestPut(t, w, s.rec, body)
		return s
	}
	for _, row := range []struct {
		label, body, says string // says: what the refusal holds, "" for a pass
	}{
		{"resolved", joinRecTestEntry("F-1", "repaired", "- source: p-tea.md#F-1\n"), ""},
		{"resolved, and an open escalation", joinRecTestEntry("F-1", "escalated", "- source: s7/p-tea.md#F-1\n"), ""},
		{"an id the seat does not carry", joinRecTestEntry("F-1", "repaired", "- source: p-tea.md#F-2\n"), name + ": source p-tea.md#F-2 is UNRESOLVED -- p-tea.md carries no finding F-2"},
		{"no such seat", joinRecTestEntry("F-1", "repaired", "- source: p-dev.md#F-1\n"), "source p-dev.md#F-1 names no seat file"},
		{"a file whose name opens with a dot", joinRecTestEntry("F-1", "repaired", "- source: .p-hid.md#F-1\n"), "source .p-hid.md#F-1 names no seat file"},
		{"another sprint's", joinRecTestEntry("F-1", "repaired", "- source: s6/p-tea.md#F-1\n"), "source s6/p-tea.md#F-1 names a file outside "},
		{"no source", joinRecTestEntry("F-1", "repaired", ""), "the entry 'F-1' carries a disposition and no 'source:' line"},
		{"parts for sources", joinRecTestEntry("F-1", "repaired", "- source: 1.md#F-1\n"), "names only part tokens"},
		{"no entry", "### F-1\ntext\n", "carries no entry with a 'disposition:' line; nothing is attributed"},
		{"a seat and a part", joinRecTestEntry("F-1", "repaired", "- source: p-tea.md#F-1, 1.md#F-1\n"), "source 1.md#F-1 names no seat file"},
		{"a finished record with a fence nothing closes", joinRecTestEntry("F-1", "repaired", "- source: p-tea.md#F-1\n") + "```\n", ""},
	} {
		s := at(t, row.body)
		res, out, errs := joinRecTestRun(s.w, s.c, JoinRecordSources, "--sprint", "7", s.rec)
		passed := strings.Contains(out, "SOURCES: "+s.rec+" -- 1 entries, 1 sources, every one resolved in "+s.seats+"\n")
		if row.says == "" {
			if res.Exit != 0 || errs != "" || !passed || !strings.Contains(out, "ESCALATED-COUNT: ") {
				t.Errorf("%s: exit %d out %q err %q", row.label, res.Exit, out, errs)
			}
		} else if res.Exit != 1 || passed || !strings.Contains(errs, row.says) {
			t.Errorf("%s: exit %d out %q err %q", row.label, res.Exit, out, errs)
		}
	}

	s := at(t, joinRecTestEntry("F-1", "repaired", "- source: p-tea.md#F-1\n"))
	joinPartTestPut(t, s.w, s.seats+"/p-dev.md", "seat-complete: p dev 1 findings=0\n")
	res, out, errs := joinRecTestRun(s.w, s.c, JoinRecordSources, "--sprint", "7", s.rec)
	if res.Exit != 1 || !strings.Contains(errs, "REFUSED: seat file p-tea.md does not end in its 'seat-complete:' line") || !strings.Contains(out, "ESCALATED-COUNT: 0 ") {
		t.Errorf("a seat not finished: exit %d out %q err %q", res.Exit, out, errs)
	}
	res, out, errs = joinRecTestRun(s.w, s.c, JoinRecordSources, "--sprint", "8", s.rec)
	if res.Exit != 1 || out != "" || !strings.HasPrefix(errs, "REFUSED: no seat files at ") {
		t.Errorf("a sprint with no seats: exit %d out %q err %q", res.Exit, out, errs)
	}
	s = at(t, joinRecTestEntry("F-1", "repaired", "- source: p-tea.md#F-1\n"))
	if err := s.w.FS.Mkdir(s.seats+"/a.md", 0o755); err != nil {
		t.Fatal(err)
	}
	res, _, errs = joinRecTestRun(s.w, s.c, JoinRecordSources, "--sprint", "7", s.rec)
	if res.Exit != 1 || !strings.Contains(errs, "source p-tea.md#F-1 names no seat file") {
		t.Errorf("a directory named as a seat file: exit %d err %q", res.Exit, errs)
	}
}
