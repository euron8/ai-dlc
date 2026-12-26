package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A word that voids or fails refuses or withdraws in either reading, and the cell under a column that is a
// result column in either reading is judged.
func TestAttestationRefusesLookAlikeLetters(t *testing.T) {
	const digest = "0123456789abcdef"
	span := "H2_ATTESTED v1 sprint=7 digest=" + digest
	table := func(head, cell string) string {
		return "| Check | " + head + " | E |\n|---|---|---|\n| H2 | " + cell + " | @S |\n"
	}
	two := func(head, a, b string) string {
		return "| Check | " + head + " | E |\n|---|---|---|---|\n| H2 | " + a + " | " + b + " | @S |\n"
	}
	for _, c := range []struct {
		log   string
		state GatelogAttestState
		line  int
	}{
		{table("Result", "PASS"), GatelogAttested, 3},
		{table("Result", "PASS (void)"), GatelogAttestLocated, 3},
		{table("Result", "PASS (vo\u0131d)"), GatelogAttestLocated, 3},
		{table("Result", "PASS (fa\u0131l)"), GatelogAttestLocated, 3},
		{table("Re\u017fult", "PASS"), GatelogAttestLocated, 3},
		{two("Result | Status", "PASS", "PASS"), GatelogAttested, 3},
		{two("Result | Statu\u017f", "PASS", "PASS"), GatelogAttested, 3},
		{two("Result | Statu\u017f", "PASS", "FAIL"), GatelogAttestLocated, 3},
		{"@S\nsuperseded: @S\n", GatelogAttestRevoked, 2},
		{"@S\n\u017fuper\u017feded: @S\n", GatelogAttestRevoked, 2},
		{"@S\ninval\u0131d: @S\n", GatelogAttestRevoked, 2},
		{"@S\nThe attestation above is void.\n", GatelogAttestRevoked, 2},
		{"@S\nThe attestation above \u0131s void.\n", GatelogAttestRevoked, 2},
		{"@S\nrevo\u212aed: @S\n", GatelogAttestRevoked, 2},
		{two("Result | \u212a", "PASS", "FAIL"), GatelogAttested, 3},
		{"@S\nThe attestation above is fine.\n", GatelogAttested, 1},
	} {
		got := GatelogAttest([]byte(strings.ReplaceAll(c.log, "@S", span)), 7, digest)
		if got.State != c.state || got.Line != c.line {
			t.Errorf("%q: %+v, want %s at %d", c.log, got, c.state, c.line)
		}
	}
}

// A request for a handoff holds in either reading.
func TestHandoffHoldsOnLookAlikeLetters(t *testing.T) {
	w, _ := basetest.World(t)
	schema, _ := OursPath(w, "core/schemas/pause-routing.json")
	transcriptWrite(t, schema, `{"handoff_intent_pattern":"hand ?off|pick this up","handoff_mention_exclusion_pattern":"resume prompt"}`)
	transcriptWrite(t, HandoffPauseFlagPath(w), "")
	for _, c := range []struct {
		words string
		want  bool
	}{
		{"hand off this", true},
		{"HAND OFF THIS", true},
		{"hand off thi\u017f", true},
		{"hand o\u017f this", false},
		{"Pic\u212a this up in a new session", true},
		{"do a handoff, see the RESUME prompt", false},
		{"do a handoff, see the re\u017fume prompt", true},
		{"carry on", false},
	} {
		transcriptWrite(t, HandoffLogPath(w), "## 2030-01-02T03:00:01Z -- USER_PAUSE\n- Session: s1\n- Prompt (first 120 chars): "+c.words+"\n")
		if got, _, _ := HandoffPending(w, "s1"); got != c.want {
			t.Errorf("%q: pending %v, want %v", c.words, got, c.want)
		}
	}
}

// The snapshot writer and the In-Flight table: an operation that either reading refuses is refused.
func TestInflightWriterRefuses(t *testing.T) {
	const sec, head, row, other = "## In-Flight Teammates", "| agent | role | deliverable | dispatched-at | status |", "| a1 | dev | o | t | in-flight |", "| a2 | dev | p | t | stopped |"
	doc := func(lines ...string) []string { return lines }
	set := snapshotOp{Name: "row-set", A: "a1", B: "deliverable", C: "q"}
	add := snapshotOp{Name: "row-add", A: "| a3 | dev | r | t | in-flight |"}
	bad := snapshotOp{Name: "row-add", A: "| a3 | dev | r | t | gone |"}
	caps := strings.Replace(head, "status", "Status", 1)
	for _, c := range []struct {
		name string
		text []string
		op   snapshotOp
		done bool
	}{
		{"control, a cell set", doc(sec, head, row, other), set, true},
		{"control, a row added", doc(sec, head, row, other), add, true},
		{"a carriage return after a row", doc(sec, head, row+"\r", other), set, false},
		{"a carriage return before a row", doc(sec, head, "\r"+row, other), set, false},
		{"a carriage return after the header", doc(sec, head+"\r", row, other), set, false},
		{"a carriage return after the header, a row added", doc(sec, head+"\r", row, other), add, false},
		{"a carriage return after the rule", doc(sec, head, "|---|---|---|---|---|\r", other), add, false},
		{"a carriage return in another section", doc("## Notes", "| x |\r", sec, head, row, other), set, true},
		{"the row with the carriage return written over", doc(sec, head, row+"\r", other), snapshotOp{Name: "line-replace", A: "In-Flight Teammates", B: "| a1 | dev | o | t | in-flight |", C: row}, true},
		{"another row written over", doc(sec, head, row+"\r", other), snapshotOp{Name: "line-replace", A: "In-Flight Teammates", B: "| a2 | dev | p | t |", C: "| a2 | dev | p | t | in-flight |"}, false},
		{"a status word that is none", doc(sec, head, row), bad, false},
		{"a status word that is none under Status", doc(sec, caps, row), bad, false},
		{"a status word that is none, a line added under Status", doc(sec, caps), snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: bad.A, C: "0"}, false},
		{"a good row under Status", doc(sec, caps, row), add, true},
		{"a status written under Status", doc(sec, caps, row), snapshotOp{Name: "row-status", A: "a1", B: "stopped"}, false},
		{"a status written under status", doc(sec, head, row), snapshotOp{Name: "row-status", A: "a1", B: "stopped"}, true},
	} {
		_, refused := snapshotApply(c.text, c.op, "n", nil)
		if (refused == nil) != c.done {
			t.Errorf("%s: done %v, want %v (%+v)", c.name, refused == nil, c.done, refused)
		}
	}
}

// The table is read with the spaces and letters of either locale: work in flight in either reading is
// reported, and the table has no more rows than either counts.
func TestInflightHeaderOfEitherLocale(t *testing.T) {
	head := "## " + InflightSection + "\n"
	for _, c := range []struct {
		name, body string
		flight     bool
		rows       int
	}{
		{"plain", "agent | status\na1 | in-flight\n", true, 1},
		{"plain, done", "agent | status\na1 | done\n", false, 1},
		{"a no-break space after the word", "agent | status\u00a0\na1 | in-flight\n", true, 0},
		{"an em space inside the word", "agent | sta\u2003tus\na1 | in-flight\n", true, 0},
		{"a no-break space, piped, no row", "| agent | status\u00a0 |\n|---|---|\n", false, 0},
		{"another last word beside the time column", "agent | dispatched-at | statu\u017f\na1 | t | in-flight\n", true, 0},
		{"a misspelt last word beside the time column", "agent | dispatched-at | sttatus\na1 | t | in-flight\n", true, 0},
		{"no header, a bare row", "a1 | in-flight\n", false, 0},
		{"a no-break space after the word, beside the time column", "agent | dispatched-at | status\u00a0\na1 | t | done\n", false, 0},
		{"a zero-width space after the word", "agent | dispatched-at | status\u200b\na1 | t | done\n", false, 0},
		{"an accented letter inside the word", "agent | dispatched-at | sta\u00e9tus\na1 | t | done\n", false, 0},
		{"a second header row that only one reading takes", "agent | status\nx | dispatched-at | status\u00a0\na1 | in-flight\n", true, 0},
		{"a letter of another script before the word", "agent | \u0436status\na1 | in-flight\n", true, 0},
		{"a letter of another script after the word", "agent | status\u4e2d\na1 | in-flight\n", true, 0},
		{"a letter of another script after the word, done", "agent | status\u4e2d\na1 | done\n", false, 0},
		{"a no-break space after the closing bar", "| status\nx |\u00a0\n", false, 0},
		{"a heading that only one reading takes as the next section", "##\u00a0x\n| a1 | in-flight |\n", true, 0},
		{"such a heading, then a row that names the time column", "agent | status\n##\u00a0x\nx | dispatched-at | y\na1 | in-flight\n", true, 0},
		{"a wider row that names the time column, then a row only one reading takes as piped", "a | status\nx | dispatched-at | y | z\n\u00a0| p | q | r\n", false, 0},
		{"six doubtful header rows are read each way", strings.Repeat("agent | status\u00a0\n", 6) + "a1 | done\n", false, 0},
		{"more doubtful header rows than are read each way", strings.Repeat("agent | status\u00a0\n", 7) + "a1 | done\n", true, 0},
		{"a wide space ends the section in one reading only", "##\u2003Next\n| b | in-flight\u00a0x |\n", true, 0},
		{"a wide space inside the status word", "a | status\n| b | in-\u2003flight\u00a0x |\n", true, 1},
		{"a wide space before the opening bar", "\u2003| a | status\nx | y | in-flight\u00a0z\n", true, 0},
		{"a wide space before the bar of a doubtful row", "a | status\n\u2003| b | status\u200b\nc | done\n", false, 0},
		{"a cell that is not text", "a | status\n| b | done\xff |\n", false, 0},
		{"a later line that is not text", "a | status\n| b | done |\nprose \xff\n", false, 0},
		{"a row in flight in a snapshot that is not text", "a | status\n| b | in-flight |\nprose \xff\n", true, 0},
		{"a NUL after the status word", "a | status\n| b | in-flight\x00x |\n", true, 0},
		{"a NUL in a later line", "a | status\n| b | done |\nprose \x00 x\n", true, 0},
	} {
		tab := InflightParse([]byte(head + c.body))
		if tab.AnyInFlight() != c.flight || tab.DataRows() != c.rows {
			t.Errorf("%s: in flight %v, rows %d, want %v and %d", c.name, tab.AnyInFlight(), tab.DataRows(), c.flight, c.rows)
		}
	}
}

// A second bullet that names another file in either reading makes the position or the step file ambiguous.
func TestPositionValueOfEitherLocale(t *testing.T) {
	key := "current_" + "step_file"
	head := "## " + SnapshotSectionPosition + "\n- " + key + ": route.md\n"
	for _, c := range []struct {
		name, second   string
		position, step bool
	}{
		{"the same file again", "- " + key + ": route.md", false, false},
		{"another file", "- " + key + ": plan.md", true, true},
		{"a no-break space before a quoted name", "- " + key + ":\u00a0`a.md`/route.md", true, true},
		{"an em space before the long dash", "- " + key + ": a.md\u2003\u2014/route.md", true, false},
		{"a colon between the key's words", "- current:step:file: plan.md", false, true},
		{"a colon between the key's words, labelled", "- prior current:step:file: plan.md", false, false},
		{"no bullet", "current:step:file: plan.md", false, false},
	} {
		d := SnapshotParse([]byte(head + c.second + "\n"))
		if got := SnapshotPosition(d).Ambiguous; got != c.position {
			t.Errorf("%s: the position is ambiguous: %v, want %v", c.name, got, c.position)
		}
		if got := SnapshotStepFile(d).Ambiguous; got != c.step {
			t.Errorf("%s: the step file is ambiguous: %v, want %v", c.name, got, c.step)
		}
	}
}
