package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func joinPartMoreLink(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

// joinPartMoreRuled is a part whose one entry applies an operator ruling.
func joinPartMoreRuled(cite string) string {
	return "### F-1 — x\n- disposition: operator-ruling\n- ruling: " + cite + "\n- edit: n/a (no edit)\n- derivation: none\n\n- artifact: a\n- advisor: called\n- derivations: replayed 1\n"
}

const joinPartMoreRel = "planning-artifacts/s7/shards/stories-repair-p1/1.md"

// An operator's words are looked up in the state directory the part lies in, never in another one.
func TestJoinPartRuling(t *testing.T) {
	const iso = "2030-01-01T00:00:00Z"
	history := "# H\n\n" + record.DecHistFormat(record.DecHistEntry{Heading: iso + " -- (typed)", Body: "words"})
	w, _ := basetest.World(t)
	other := w
	other.Root = w.Root + "/other"
	body := joinPartMoreRuled(iso)
	own, far := record.OutputPath(w, joinPartMoreRel), record.OutputPath(other, joinPartMoreRel)
	joinPartTestPut(t, w, own, body)
	joinPartTestPut(t, w, far, body)
	joinPartTestPut(t, w, record.HistoryRequestsPath(w), history)
	if a := JoinCheckPart(w, own, []byte(body)); a.Fault != "" || len(a.Refusals) != 0 {
		t.Errorf("the project's own: %+v", a)
	}
	a := JoinCheckPart(w, far, []byte(body))
	if a.Fault != "" || len(a.Refusals) != 1 || !strings.Contains(a.Refusals[0], "resolves to nothing in "+record.HistoryRequestsPath(other)) {
		t.Errorf("another tree with no history: %+v", a)
	}
	joinPartTestPut(t, w, record.HistoryRequestsPath(other), history)
	if a := JoinCheckPart(w, far, []byte(body)); a.Fault != "" || len(a.Refusals) != 0 {
		t.Errorf("another tree with the words: %+v", a)
	}
}

// A timed decision is asked about by the directory and the name the part is filed under.
func TestJoinPartRulingTimed(t *testing.T) {
	s := joinRulingTestTimed(t, "")
	path := record.OutputPath(s.w, "planning-artifacts/s7/shards/prd-repair-p1/5.md")
	body := joinPartMoreRuled("DP-7-1")
	joinPartTestPut(t, s.w, path, body)
	a := JoinCheckPart(s.w, path, []byte(body))
	if a.Fault != "" || len(a.Refusals) != 0 || len(s.asked) != 1 || !strings.Contains(strings.Join(s.asked[0], "|"), "|RULING F-1 in prd-repair-p1/5.md|") {
		t.Errorf("released: %+v, asked %q", a, s.asked)
	}
	next := record.OutputPath(s.w, "planning-artifacts/s8/shards/prd-repair-p1/5.md")
	joinPartTestPut(t, s.w, next, body)
	if a := JoinCheckPart(s.w, next, []byte(body)); len(a.Refusals) != 1 || !strings.Contains(a.Refusals[0], "is a decision of sprint 7, and this record is sprint 8's") {
		t.Errorf("another sprint's part: %+v", a)
	}
}

func TestJoinPartGapFill(t *testing.T) {
	w, c := basetest.World(t)
	path := record.OutputPath(w, joinPartMoreRel)
	body := strings.Replace(joinPartTestGood, "- derivation:", "- claim now asserted: a gap fill\n- derivation:", 1)
	joinPartTestPut(t, w, path, body)
	joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
	res := JoinPart(w, []string{path})
	gap, last := strings.Index(c.Stdout(), "GAPFILL: 1.md F-1 MAJOR the heading -- repaired while"), strings.Index(c.Stdout(), "CHECK-PART: ")
	if res.Exit != 0 || gap < 0 || last < gap || res.Values["warnings"] != "0" {
		t.Errorf("exit %d %v\n%s%s", res.Exit, res.Values, c.Stdout(), c.Stderr())
	}
	// The line stands beside a refusal too.
	a := JoinCheckPart(w, path, []byte(strings.Replace(body, "- advisor: called\n", "", 1)))
	if len(a.Refusals) != 1 || !joinPartTestHas(a.Lines, "GAPFILL: ") || joinPartTestHas(a.Lines, "CHECK-PART: ") {
		t.Errorf("refused: %+v", a)
	}
}

// A seat that had not finished is a warning to the part, and only to a part nothing else refuses.
func TestJoinPartSeatsWarn(t *testing.T) {
	w, c := basetest.World(t)
	path := record.OutputPath(w, "planning-artifacts/s7/shards/stories-party-repair-p1/1.md")
	body := strings.Replace(joinPartTestGood, "- disposition:", "- source: p-tea.md#F-1\n- disposition:", 1)
	joinPartTestPut(t, w, path, body)
	joinPartTestWrote(t, w, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
	seats := record.OutputPath(w, joinSeatParty+"/s7")
	joinPartTestPut(t, w, seats+"/p-tea.md", "### F-1 a finding\n")
	joinPartTestPut(t, w, seats+"/p-dev.md", "seat-complete: p dev 1 findings=0\n")
	joinPartTestPut(t, w, seats+"/.p-hid.md", "### F-1 a finding\n")
	res := JoinPart(w, []string{path})
	if res.Exit != 0 || res.Values["warnings"] != "1" || c.Stderr() != "" || !strings.Contains(c.Stdout(), "WARN: the join will refuse: seat file p-tea.md does not end in") ||
		!strings.Contains(c.Stdout(), "CHECK-PART: ") {
		t.Errorf("exit %d %v out %q err %q", res.Exit, res.Values, c.Stdout(), c.Stderr())
	}
	a := JoinCheckPart(w, path, []byte(strings.Replace(body, "- advisor: called\n", "", 1)))
	if len(a.Refusals) != 1 || a.Warnings != 0 || joinPartTestHas(a.Lines, "WARN: ") {
		t.Errorf("a refused part: %+v", a)
	}
	a = JoinCheckPart(w, path, []byte(strings.Replace(body, "p-tea.md", ".p-hid.md", 1)))
	if len(a.Refusals) != 1 || !strings.Contains(a.Refusals[0], "source .p-hid.md#F-1 names no seat file") {
		t.Errorf("a file whose name opens with a dot: %+v", a)
	}
}

func TestJoinPartStateName(t *testing.T) {
	w, c := basetest.World(t)
	path := w.Root + "/state/" + joinPartMoreRel
	joinPartTestPut(t, w, path, joinPartTestGood)
	if res := JoinPart(w, []string{path}); res.Exit != 2 || c.Stdout() != "" || !strings.Contains(c.Stderr(), "lies under a state directory that is not named "+record.OutputName) {
		t.Errorf("exit %d out %q err %q", res.Exit, c.Stdout(), c.Stderr())
	}
}

// Where the path given spells the layout, a link in it changes nothing of where the part is filed.
func TestJoinPartThroughLinks(t *testing.T) {
	unwritten := func(label string, w base.World, path string) {
		t.Helper()
		a := JoinCheckPart(w, path, []byte(joinPartTestGood))
		if a.Fault != "" || len(a.Refusals) != 1 || !strings.HasPrefix(a.Refusals[0], "1.md cites tree/a.md on an edit: line") {
			t.Errorf("%s: %+v", label, a)
		}
	}
	other := record.OutputName + "/planning-artifacts/s7/tree/b.md"

	w, _ := basetest.World(t)
	joinPartTestPut(t, w, w.Root+"/store/x/shards/stories-repair-p1/1.md", joinPartTestGood)
	joinPartTestWrote(t, w, "a1", other)
	joinPartMoreLink(t, w.Root+"/store/x", record.OutputPath(w, "planning-artifacts/s7"))
	unwritten("the sprint directory", w, record.OutputPath(w, joinPartMoreRel))
	unwritten("the sprint directory, from the root", w, record.OutputName+"/"+joinPartMoreRel)

	w, _ = basetest.World(t)
	joinPartTestPut(t, w, w.Root+"/store/"+joinPartMoreRel, joinPartTestGood)
	joinPartMoreLink(t, w.Root+"/store", record.OutputDir(w))
	joinPartTestWrote(t, w, "a1", other)
	unwritten("the state directory", w, record.OutputPath(w, joinPartMoreRel))

	// The repair directory: a party round's by the name in the path, whatever the name it leads to.
	w, _ = basetest.World(t)
	joinPartTestPut(t, w, record.OutputPath(w, "planning-artifacts/s7/shards/plain/1.md"), joinPartTestGood)
	joinPartMoreLink(t, "plain", record.OutputPath(w, "planning-artifacts/s7/shards/x-party-repair-p1"))
	a := JoinCheckPart(w, record.OutputPath(w, "planning-artifacts/s7/shards/x-party-repair-p1/1.md"), []byte(joinPartTestGood))
	if !joinPartTestHas(a.Lines, "NOTE: 1.md is a party repair part but ") {
		t.Errorf("a party round's directory: %+v", a)
	}

	// A path that does not spell the layout is followed to where it leads.
	w, _ = basetest.World(t, basetest.In("sub"))
	joinPartTestPut(t, w, record.OutputPath(w, joinPartMoreRel), joinPartTestGood)
	joinPartTestWrote(t, w, "a1", other)
	joinPartMoreLink(t, record.OutputPath(w, "planning-artifacts/s7/shards/stories-repair-p1"), w.Cwd+"/here")
	unwritten("a link to the repair directory", w, "here/1.md")
	unwritten("a path that climbs", w, "../"+record.OutputName+"/"+joinPartMoreRel)
}

// A lane's part with no entry owes no field only when the path given files it as a lane's.
func TestJoinPartLaneWithNoEntry(t *testing.T) {
	const note = "# lane 1\n\nnothing to do here\n"
	w, _ := basetest.World(t)
	path := record.OutputPath(w, "planning-artifacts/s7/shards/stories-serial-repair-p1/lane-1.md")
	joinPartTestPut(t, w, path, note)
	if a := JoinCheckPart(w, path, []byte(note)); a.Fault != "" || len(a.Refusals) != 0 {
		t.Errorf("a lane's: %+v", a)
	}
	w.Cwd = path[:strings.LastIndexByte(path, '/')]
	w.FS = base.OSFS(w.Cwd)
	if a := JoinCheckPart(w, "lane-1.md", []byte(note)); a.Fault != "" || len(a.Refusals) != 3 {
		t.Errorf("by its bare name: %+v", a)
	}
	plain := record.OutputPath(w, "planning-artifacts/s7/shards/stories-repair-p1/lane-1.md")
	joinPartTestPut(t, w, plain, note)
	if a := JoinCheckPart(w, plain, []byte(note)); a.Fault != "" || len(a.Refusals) != 3 {
		t.Errorf("in round one's directory: %+v", a)
	}
}
