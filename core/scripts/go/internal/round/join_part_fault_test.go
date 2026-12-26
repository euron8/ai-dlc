package round

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A file the check could not read does not take back what the check had already refused: the answer carries the
// fault and every refusal of the arms that ran, and the verb answers a refusal.
func TestJoinCheckPartFaultKeepsRefusals(t *testing.T) {
	basetest.Beside(t)
	const iso = "2030-01-01T00:00:00Z"
	// No advisor line and no derivations line: two refusals of the check fields in every row.
	bare := func(body string) string {
		return strings.Replace(strings.Replace(body, "- advisor: called\n", "", 1), "- derivations: replayed 1\n", "", 1)
	}
	for _, row := range []struct {
		label  string
		rel    string
		body   string
		unread func(w base.World) string // the file made unreadable
	}{
		{"a seat file", "planning-artifacts/s7/shards/stories-party-repair-p1/1.md",
			bare(strings.Replace(joinPartTestGood, "- disposition:", "- source: p-tea.md#F-1\n- disposition:", 1)),
			func(w base.World) string { return record.OutputPath(w, joinSeatParty+"/s7") + "/p-tea.md" }},
		{"the operator's history", joinPartMoreRel, bare(joinPartMoreRuled(iso)),
			func(w base.World) string { return record.HistoryRequestsPath(w) }},
		{"the write ledger", joinPartMoreRel, bare(joinPartTestGood),
			func(w base.World) string { return record.ArtifactLedgerPath(w) }},
	} {
		w, c := basetest.World(t)
		path, gone := record.OutputPath(w, row.rel), row.unread(w)
		joinPartTestPut(t, w, path, row.body)
		joinPartTestPut(t, w, gone, "### F-1 a finding\n")
		whole := JoinCheckPart(w, path, []byte(row.body))
		if whole.Fault != "" || len(whole.Refusals) < 2 {
			t.Fatalf("%s, every file readable: %+v", row.label, whole)
		}
		w.FS = &joinDocTestFS{FS: w.FS, read: func(p string) error {
			if p == gone {
				return errors.New("made to fail")
			}
			return nil
		}}
		a := JoinCheckPart(w, path, []byte(row.body))
		if a.Fault == "" || !strings.Contains(a.Fault, "made to fail") || joinPartTestHas(a.Lines, "CHECK-PART: ") {
			t.Errorf("%s: %+v", row.label, a)
		}
		fields := 0
		for _, r := range a.Refusals {
			if strings.Contains(r, "advisor:") || strings.Contains(r, "derivations:") {
				fields++
			}
		}
		if fields < 2 {
			t.Errorf("%s: the refusals of the check fields are gone: %+v", row.label, a)
		}
		res := JoinPart(w, []string{path})
		if res.Exit != 1 || strings.Count(c.Stderr(), "REFUSED: ") != len(a.Refusals) || !strings.Contains(c.Stderr(), "NOTE: the check did not finish: ") ||
			strings.Contains(c.Stdout(), "CHECK-PART: ") {
			t.Errorf("%s, the verb: exit %d out %q err %q", row.label, res.Exit, c.Stdout(), c.Stderr())
		}
	}

	// With nothing refused, the fault alone is exit 2.
	w, c := basetest.World(t)
	path := record.OutputPath(w, joinPartMoreRel)
	joinPartTestPut(t, w, path, joinPartTestGood)
	ledger := record.ArtifactLedgerPath(w)
	joinPartTestPut(t, w, ledger, "")
	w.FS = &joinDocTestFS{FS: w.FS, read: func(p string) error {
		if p == ledger {
			return errors.New("made to fail")
		}
		return nil
	}}
	if res := JoinPart(w, []string{path}); res.Exit != 2 || strings.Contains(c.Stdout(), "CHECK-PART: ") {
		t.Errorf("a fault and no refusal: exit %d out %q err %q", res.Exit, c.Stdout(), c.Stderr())
	}
}

// A seat file that cannot be read when the rounds are judged, on a part nothing refuses, is exit 2 and no pass.
func TestJoinPartSeatRoundsUnread(t *testing.T) {
	w, c := basetest.World(t)
	path := record.OutputPath(w, "planning-artifacts/s7/shards/stories-party-repair-p1/1.md")
	body := strings.Replace(joinPartTestGood, "- disposition:", "- source: p-tea.md#F-1\n- disposition:", 1)
	joinPartTestPut(t, w, path, body)
	joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
	seat := record.OutputPath(w, joinSeatParty+"/s7") + "/p-tea.md"
	joinPartTestPut(t, w, seat, "### F-1 a finding\n")
	if res := JoinPart(w, []string{path}); res.Exit != 0 || !strings.Contains(c.Stdout(), "CHECK-PART: ") {
		t.Fatalf("every file readable: exit %d out %q err %q", res.Exit, c.Stdout(), c.Stderr())
	}
	reads := 0
	w.FS = &joinDocTestFS{FS: w.FS, read: func(p string) error {
		if p == seat {
			if reads++; reads > 1 {
				return errors.New("made to fail")
			}
		}
		return nil
	}}
	a := JoinCheckPart(w, path, []byte(body))
	if !strings.Contains(a.Fault, "made to fail") || len(a.Refusals) != 0 || joinPartTestHas(a.Lines, "CHECK-PART: ") {
		t.Errorf("%+v (reads %d)", a, reads)
	}
}
