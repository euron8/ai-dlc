package record

import (
	"strings"
	"testing"
	"time"
)

var decDueNow = time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)

const decDueHead = "## x\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation\n"

type decAnyLineCase struct {
	label, text string
	due         bool
	id, open    string
}

// decAnyLineCases are entries with more than one window line or proceed time.
func decAnyLineCases() []decAnyLineCase {
	const past, later = "**Proceeds at:** 2030-01-02T02:00Z\n", "**Proceeds at:** 2030-01-02T04:00Z\n"
	open := func(id string) string { return "**Veto window:** open " + decTestDash + " " + id + "\n" }
	closed := func(id string) string { return "**Veto window:** closed " + decTestDash + " " + id + "\n" }
	return []decAnyLineCase{
		{"one window, past", open("DP-1-1") + past, true, "DP-1-1", "DP-1-1"},
		{"one window, later", open("DP-1-1") + later, false, "DP-1-1", "DP-1-1"},
		{"closed", closed("DP-1-1") + past, false, "DP-1-1", ""},
		{"closed, then another open", closed("DP-1-0") + open("DP-1-1") + past, true, "DP-1-0", "DP-1-1"},
		{"open, then closed", open("DP-1-1") + closed("DP-1-1") + past, true, "DP-1-1", "DP-1-1"},
		{"closed with no id, then open", "**Veto window:** closed\n" + open("DP-1-1") + past, true, "DP-1-1", "DP-1-1"},
		{"two open", open("DP-1-1") + open("DP-1-2") + past, true, "DP-1-1", "DP-1-2"},
		{"later, then past", open("DP-1-1") + later + past, true, "DP-1-1", "DP-1-1"},
		{"past, then later", open("DP-1-1") + past + later, true, "DP-1-1", "DP-1-1"},
		{"words, then past", open("DP-1-1") + "**Proceeds at:** soon\n" + past, true, "DP-1-1", "DP-1-1"},
		{"words alone", open("DP-1-1") + "**Proceeds at:** soon\n", false, "DP-1-1", "DP-1-1"},
		{"no time", open("DP-1-1"), false, "DP-1-1", "DP-1-1"},
		{"a NUL after the window", "**Veto window:** open " + decTestDash + " DP-1-1\x00y\n" + past, true, "DP-1-1", "DP-1-1"},
		{"a NUL after the time", open("DP-1-1") + "**Proceeds at:** 2030-01-02T02:00Z\x00\n", true, "DP-1-1", "DP-1-1"},
		{"past, and proceeded", open("DP-1-1") + later + past + "**Proceeded:** x\n", false, "DP-1-1", "DP-1-1"},
	}
}

// Whatever the stop hook holds as due, the Go holds, under the id the hook names.
func TestDecEntryDueByAnyLine(t *testing.T) {
	for _, c := range decAnyLineCases() {
		e := DecEntriesParse("f", []byte(decDueHead+c.text))[0]
		if got := DecEntryDue(e, decDueNow); got != c.due || e.ID != c.id || e.OpenID != c.open || e.WindowOpen != (c.open != "") {
			t.Errorf("%s: due %v, id %q, open id %q %v", c.label, got, e.ID, e.OpenID, e.WindowOpen)
		}
		if at, ok := DecEntryDueAt(e); c.due && (!ok || at.After(decDueNow)) {
			t.Errorf("%s: due, and at %v %v", c.label, at, ok)
		}
	}
}

// The hook on the same entries. An argument holds no NUL, so a row is handed to the shell with \001 in its place.
func TestDecEntryDueByAnyLineAgainstShell(t *testing.T) {
	cases := decAnyLineCases()
	var rows []string
	for _, c := range cases {
		rows = append(rows, strings.ReplaceAll(decDueHead+c.text, "\x00", "\x01"))
	}
	held := 0
	m1bBoth(t, decDueScript(t), rows, func(t *testing.T, i int, got string) {
		if got == "" {
			return
		}
		held++
		if c := cases[i]; !c.due || c.open != got {
			t.Errorf("%s: the hook holds %s, want due %v %q", c.label, got, c.due, c.open)
		}
	})
	if held < 18 {
		t.Errorf("the hook held %d times: the rows do not tell", held)
	}
}

// decDueScript runs the stop hook's own command on each row and prints what it holds.
func decDueScript(t *testing.T) string {
	t.Helper()
	due := m1bPart(t, m1bShellPath(t, "hooks", "ai-dlc-continue"), `DP_DUE="$(LC_ALL=C awk`, `|| DP_DUE=""`)
	return `PROJECT_DIR="$(mktemp -d)"; TIMESTAMP=2030-01-02T03:00:00Z; mkdir -p "$PROJECT_DIR/docs/escalations"
for l; do printf '%s' "$l" | LC_ALL=C tr '\001' '\000' > "$PROJECT_DIR/docs/escalations/pending.md"; ` + due + `
echo "$DP_DUE"; done; rm -f "$PROJECT_DIR/docs/escalations/pending.md"`
}

type decAcrossCase struct{ label, text, due string }

// The hook cuts at "## " alone, so a decision whose lines stand under several "### " headers of one entry is held.
// The Go holds it too, on the entry with the window line: its lines are read with those of the others. Only
// where it says a later time, another status or another source itself is a closed neighbour's not taken.
// The cases from own on are held by the hook, under the first entry's id, and not by the Go.
func decAcrossCases() (cases []decAcrossCase, own int) {
	const past, later = "**Proceeds at:** 2030-01-02T02:00Z\n", "**Proceeds at:** 2030-01-02T04:00Z\n"
	const decided = "**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation\n"
	open := func(id string) string { return "**Veto window:** open " + decTestDash + " " + id + "\n" }
	closed := func(id string) string { return "**Veto window:** closed " + decTestDash + " " + id + "\n" }
	cases = []decAcrossCase{
		{"the window under a sub-heading", "## x\n" + decided + "### Window\n" + open("DP-1-1") + past, "DP-1-1"},
		{"the time alone under one", "## x\n" + decided + open("DP-1-1") + "### Time\n" + past, "DP-1-1"},
		{"each line under its own", "## x\n### a\n" + decided + "### b\n" + open("DP-1-1") + "### c\n" + past, "DP-1-1"},
		{"not yet due", "## x\n" + decided + "### Window\n" + open("DP-1-1") + later, ""},
		{"proceeded elsewhere in the entry", "## x\n" + decided + "### Window\n" + open("DP-1-1") + past + "### c\n**Proceeded:** x\n", ""},
		{"a neighbour due, this one not", "## x\n### a\n" + decided + open("DP-1-1") + later + "### b\n" + decided + open("DP-1-2") + past, "DP-1-2"},
		{"the first due, the last not", "## x\n### a\n" + decided + open("DP-1-1") + past + "### b\n" + decided + open("DP-1-2") + later, "DP-1-1"},
		{"due beside one that proceeded", "## x\n### a\n" + decided + open("DP-1-1") + past + "**Proceeded:** x\n### b\n" + decided + open("DP-1-2") + past, "DP-1-2"},
		{"two entries are not one", "## x\n" + decided + "## y\n" + open("DP-1-1") + past, ""},
		{"no time of its own", "## x\n### a\n" + decided + open("DP-1-1") + "### b\n" + decided + closed("DP-1-2") + past, "DP-1-1"},
		{"its own time is no time", "## x\n### a\n" + decided + open("DP-1-1") + "**Proceeds at:** soon\n### b\n" + past, "DP-1-1"},
	}
	const source = "**Decision/Question:** source: recommendation\n"
	beside := "### b\n" + decided + closed("DP-1-2")
	for _, l := range []string{"**Status:**\n", "**Status:** \u00a0DECIDED_AUTONOMOUSLY\n", "**Status:**  DECIDED_AUTONOMOUSLY\n",
		"**status:** DECIDED_AUTONOMOUSLY\n", "**Status:** \xff\n", "**Status:** \x00OPEN\n"} {
		cases = append(cases, decAcrossCase{"no other status: " + l, "## x\n### a\n" + l + source + open("DP-1-1") + past + beside, "DP-1-1"})
	}
	for _, l := range []string{"**Decision/Question:**\n", "**Decision/Question:** which store?\n", "**Decision/Question:** source:\n", "**Decision/Question:** source:\x00 operator\n",
		"**Decision/Question:** which resource: disk or memory?\n", "**Decision/Question:**  source: recommendation. Data source: x\n"} {
		cases = append(cases, decAcrossCase{"no other source: " + l, "## x\n### a\n**Status:** DECIDED_AUTONOMOUSLY\n" + l + open("DP-1-1") + past + beside, "DP-1-1"})
	}
	cases = append(cases, []decAcrossCase{
		{"proceeded in a part with no window", "## x\n### a\n" + decided + open("DP-1-1") + past + "### b\n**Proceeded:** x\n", ""},
		{"a NUL after the status", "## x\n**Status:** DECIDED_AUTONOMOUSLY\x00y\n" + source + open("DP-1-1") + past, "DP-1-1"},
		{"a time in a part with no window", "## x\n### a\n" + decided + open("DP-1-1") + later + "### Time\n" + past, "DP-1-1"},
		{"a status in a part with no window", "## x\n### a\n**Status:** OPEN\n" + source + open("DP-1-1") + past + "### b\n" + decided, "DP-1-1"},
		{"two open, the last with a tab before its time", "## x\n### a\n" + source + open("DP-1-2") + past + "### b\n" + decided + open("DP-1-1") + "**Proceeds at:**\t2030-01-02T04:00Z\n", "DP-1-1"},
		{"two open, the last later", "## x\n### a\n" + source + open("DP-1-2") + past + "### b\n" + decided + open("DP-1-1") + later, ""},
		{"two open, the last later with a NUL after it", "## x\n### a\n" + source + open("DP-1-2") + past + "### b\n" + decided + open("DP-1-1") + "**Proceeds at:** 2030-01-02T04:00Z\x00\n", ""},
		{"proceeded in a neighbour with a window", "## x\n### a\n" + decided + "### b\n" + open("DP-1-1") + past + "### c\n" + closed("DP-1-2") + "**Proceeded:** x\n", ""},
		{"a neighbour with two times", "## x\n### a\n" + decided + open("DP-1-1") + "### b\n" + closed("DP-1-2") + past + "**Proceeds at:**\t2030-01-02T04:00Z\n", "DP-1-1"},
	}...)
	for _, l := range []string{" open - DP-1-2", "  open " + decTestDash + " DP-1-2", " Open " + decTestDash + " DP-1-2", "", " \x00closed", "\x00closed", " open " + decTestDash + " DP-1-2 until noon"} {
		cases = append(cases, decAcrossCase{"a neighbour not closed:" + l, "## x\n### a\n" + decided + open("DP-1-1") + later + "### b\n**Veto window:**" + l + "\n" + past, "DP-1-1"})
	}
	own = len(cases)
	cases = append(cases, []decAcrossCase{
		{"its own time later", "## x\n### a\n" + decided + open("DP-1-1") + later + "### b\n" + decided + closed("DP-1-2") + past, ""},
		{"its own status another", "## x\n### a\n**Status:** OPEN\n" + source + open("DP-1-1") + past + "### b\n" + decided + closed("DP-1-2"), ""},
		{"its own status in no capitals", "## x\n### a\n**status:** open\n" + source + open("DP-1-1") + past + "### b\n" + decided + closed("DP-1-2"), ""},
		{"its own source another", "## x\n### a\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: operator\n" + open("DP-1-1") + past + "### b\n" + decided + closed("DP-1-2"), ""},
	}...)
	return cases, own
}

func TestDecEntryDueAcrossSubheadings(t *testing.T) {
	cases, own := decAcrossCases()
	if at, ok := DecEntryDueAt(DecEntriesParse("f", []byte(cases[own].text))[1]); !ok || at.Hour() != 4 {
		t.Errorf("an entry with a time of its own proceeds at %v %v", at, ok)
	}
	if e := DecEntriesParse("f", []byte(decDueHead+"### a\n**Veto window:** open "+decTestDash+" DP-1-1\n"))[1]; DecEntryOpen(e) {
		t.Error("a decision in parts with no time anywhere is open")
	}
	dueOf := func(text string) string {
		var ids []string
		for _, e := range DecEntriesParse("f", []byte(text)) {
			if DecEntryDue(e, decDueNow) {
				ids = append(ids, e.OpenID)
				if at, ok := DecEntryDueAt(e); !DecEntryOpen(e) || !ok || at.After(decDueNow) {
					t.Errorf("%q is due, and open %v at %v %v", text, DecEntryOpen(e), at, ok)
				}
			}
		}
		return strings.Join(ids, ", ")
	}
	for _, c := range cases {
		if got := dueOf(c.text); got != c.due {
			t.Errorf("%s: due %q, want %q", c.label, got, c.due)
		}
	}
}

// The hook on the same entries.
func TestDecEntryDueAcrossSubheadingsAgainstShell(t *testing.T) {
	cases, own := decAcrossCases()
	var rows []string
	for _, c := range cases {
		rows = append(rows, strings.ReplaceAll(c.text, "\x00", "\x01"))
	}
	held := 0
	m1bBoth(t, decDueScript(t), rows, func(t *testing.T, i int, got string) {
		if got == "" {
			return
		}
		held++
		if c := cases[i]; i < own && c.due != got || i >= own && got != "DP-1-1" {
			t.Errorf("%s: the hook holds %q, want %q", c.label, got, c.due)
		}
	})
	if held < 68 {
		t.Errorf("the hook held %d times: the rows do not tell", held)
	}
}

// A window line changed while a decision was checked is a change of the entry, whichever line it was.
func TestDecMovedSeesEveryWindowLine(t *testing.T) {
	text := "## x\n**Veto window:** open " + decTestDash + " DP-1-1\n**Veto window:** open " + decTestDash + " DP-1-2\n"
	was := DecEntriesParse("f", []byte(text))[0]
	now := DecEntriesParse("f", []byte(strings.Replace(text, "open", "closed", 1)))[0]
	if err := decMoved(was, was); err != nil {
		t.Errorf("the same entry: %v", err)
	}
	if err := decMoved(was, now); err == nil {
		t.Error("the first window line was closed, and the entry reads as unchanged")
	}
}
