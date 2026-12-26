package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const escTestQuote = `2026-11-02T10:00:00Z | "go ahead and start the audit from that commit"`

func escTestEntry(header, status string, fields ...string) string {
	return header + "\n**S" + "tatus:** " + status + "\n" + strings.Join(fields, "\n") + "\n\n"
}

// escTestRecs parses a written selection as the file-wide question reads it.
func escTestRecs(t *testing.T, text string) []escRecord {
	t.Helper()
	_, entries, err := escParse("selection", []byte(text), false)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return escScope(entries, "", true, nil, nil)
}

func TestEscAuditPastQuotedCitation(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	cases := []struct {
		name, text string
		accepted   bool
		exit       int
		first      string
	}{
		{"resolved with a citation", escTestEntry("## S50 audit base abc1234", "RESOLVED", "**Operator authorization:** "+escTestQuote), true, 0, "S50 audit base abc1234"},
		{"overridden with a citation", escTestEntry("### S50 audit base", "OVERRIDDEN", "Operator authorization: "+escTestQuote), true, 0, "S50 audit base"},
		{"the lead's own call", escTestEntry("## S50 audit base", "DECIDED_AUTONOMOUSLY", "**Operator authorization:** "+escTestQuote), false, 1, ""},
		{"a suppression", escTestEntry("## S50 audit base", "SUPPRESSED", "**Operator authorization:** "+escTestQuote), false, 1, ""},
		{"resolved with no citation", escTestEntry("## S50 audit base", "RESOLVED", "**Context:** nothing"), false, 1, ""},
		{"a quote under the floor", escTestEntry("## S50 audit base", "RESOLVED", `**Operator authorization:** 2026-11-02T10:00:00Z | "yes"`), false, 1, ""},
		{"the label in prose", escTestEntry("## S50 audit base", "RESOLVED", "No `Operator authorization:` line is needed here, said \"the lead of this sprint\"."), false, 1, ""},
		{"a status that opens no line", "## S50 audit base\n- **S" + "tatus:** RESOLVED\n**Operator authorization:** " + escTestQuote + "\n", false, 1, ""},
		{"nothing selected", "", false, 1, ""},
		{"the second entry accepts", escTestEntry("## S50 first", "RESOLVED") + escTestEntry("## S50 second", "RESOLVED", "**Operator authorization:** "+escTestQuote), true, 0, "S50 second"},
	}
	for _, c := range cases {
		got := EscAuditPast(w, []byte(c.text), nil, "abc1234")
		if got.Accepted != c.accepted || got.Exit != c.exit || got.First != c.first {
			t.Errorf("%s: got accepted=%v exit=%d first=%q, want %v %d %q (lines %q)", c.name, got.Accepted, got.Exit, got.First, c.accepted, c.exit, c.first, got.Lines)
		}
		if len(got.Lines) == 0 {
			t.Errorf("%s: no answer line", c.name)
		}
	}
}

func TestEscAuditPastRefusedDocument(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	for name, text := range map[string]string{
		"a line that is not UTF-8":           escTestEntry("## S50 audit \xff base", "RESOLVED", "**Operator authorization:** "+escTestQuote),
		"a wide blank that decides a field":  "## S50 audit base\n**S" + "tatus:** RESOLVED\n\u2003**Operator authorization:** " + escTestQuote + "\n",
		"a dotted capital that spells label": "## S50 audit base\n**S" + "tatus:** RESOLVED\nOperator author\u0130zation: " + escTestQuote + "\n",
	} {
		got := EscAuditPast(w, []byte(text), nil, "abc1234")
		if got.Accepted || got.Exit != 2 {
			t.Errorf("%s: got accepted=%v exit=%d, want refused with exit 2", name, got.Accepted, got.Exit)
		}
	}
	// The nearest quiet case: the same wide blank inside the quote decides nothing.
	quiet := escTestEntry("## S50 audit base", "RESOLVED", "**Operator authorization:** 2026-11-02T10:00:00Z | \"go ahead\u2003and start the audit\"")
	if got := EscAuditPast(w, []byte(quiet), nil, "abc1234"); !got.Accepted || got.Exit != 0 {
		t.Errorf("a wide blank inside the quote: got accepted=%v exit=%d, want yes", got.Accepted, got.Exit)
	}
}

func TestEscAuditPastTimedNeedsAFile(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	text := escTestEntry("## S50 audit base", "RESOLVED", escTimedLabel+" DP-50-1")
	got := EscAuditPast(w, []byte(text), nil, "abc1234")
	if got.Accepted || got.Exit != 2 {
		t.Fatalf("a timed decision with no escalation file named: got accepted=%v exit=%d, want exit 2", got.Accepted, got.Exit)
	}
	if len(got.Lines) < 2 || !strings.HasPrefix(got.Lines[1], "  DP-50-1: ") {
		t.Errorf("want one refusal line for the decision, got %q", got.Lines)
	}
}

func TestEscAuthorizedTimed(t *testing.T) {
	released := escTimed{Outcome: record.DecReleased, Line: "TIMED-RELEASED shown stated"}
	refused := escTimed{Outcome: record.DecRefused, Exit: 1, Line: "TIMED-UNBOUND names another target"}
	cannot := escTimed{Outcome: record.DecUnverifiable, Exit: 2, Line: "TIMED-UNVERIFIABLE no history"}
	text := escTestEntry("## S50 first", "RESOLVED", escTimedLabel+" DP-50-1") +
		escTestEntry("## S50 second", "RESOLVED", escTimedLabel+" DP-50-2") +
		escTestEntry("## S50 third", "RESOLVED", "**Operator authorization:** "+escTestQuote)
	type call struct{ id, kind, target string }
	run := func(quoted bool, by map[string]escTimed) (EscAnswer, string, []call) {
		var calls []call
		ask := func(id, kind string, targets ...string) escTimed {
			calls = append(calls, call{id, kind, strings.Join(targets, ",")})
			return by[id]
		}
		ans, _, _, decision, _ := escAuthorized(escTestRecs(t, text), "the file", quoted, "AUDIT-PAST", []string{"abc1234"}, ask)
		return ans, decision, calls
	}

	// The first candidate refuses and the second releases: the answer is the second, at once.
	ans, decision, calls := run(true, map[string]escTimed{"DP-50-1": refused, "DP-50-2": released})
	if !ans.Accepted || ans.First != "S50 second" || decision != "DP-50-2" || len(calls) != 2 {
		t.Errorf("first release wins: got %+v decision %q calls %v", ans, decision, calls)
	}
	for _, c := range calls {
		if c.kind != "AUDIT-PAST" || c.target != "abc1234" {
			t.Errorf("the release asked is not the one named: %+v", c)
		}
	}
	// No release, and a quoted citation counts: the third entry accepts, its heading first.
	ans, _, _ = run(true, map[string]escTimed{"DP-50-1": refused, "DP-50-2": refused})
	if !ans.Accepted || ans.First != "S50 third" {
		t.Errorf("quoted citation after refusals: got %+v", ans)
	}
	// The same, asked for a timed release only: no.
	ans, _, _ = run(false, map[string]escTimed{"DP-50-1": refused, "DP-50-2": refused})
	if ans.Accepted || ans.Exit != 1 || len(ans.Lines) != 3 {
		t.Errorf("timed only, both refused: got %+v", ans)
	}
	// Every candidate could not be put: the question could not be answered.
	ans, _, _ = run(false, map[string]escTimed{"DP-50-1": cannot, "DP-50-2": cannot})
	if ans.Accepted || ans.Exit != 2 {
		t.Errorf("timed only, none could be put: got %+v", ans)
	}
	// One refused and one could not be put: no.
	ans, _, _ = run(false, map[string]escTimed{"DP-50-1": cannot, "DP-50-2": refused})
	if ans.Accepted || ans.Exit != 1 {
		t.Errorf("timed only, one refused: got %+v", ans)
	}
}

func TestEscAuthorizedBothFormsOnOneEntry(t *testing.T) {
	// An entry with an authorization text is judged by its citation alone: its timed decision is not asked.
	text := escTestEntry("## S50 both", "RESOLVED", escTimedLabel+" DP-50-1", `**Operator authorization:** "yes"`)
	asked := 0
	ask := func(id, kind string, targets ...string) escTimed {
		asked++
		return escTimed{Outcome: record.DecReleased}
	}
	ans, _, _, _, _ := escAuthorized(escTestRecs(t, text), "the file", true, "AUDIT-PAST", []string{"abc"}, ask)
	if ans.Accepted || asked != 0 {
		t.Errorf("a short quote beside a timed decision: got accepted=%v asked=%d, want no and 0", ans.Accepted, asked)
	}
}
