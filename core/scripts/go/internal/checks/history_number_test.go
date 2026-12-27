package checks

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// historyCopy is an entry whose body is the line was and then rest, and that entry repeated whole with the line is.
func historyCopy(heading, was, is, rest string) (first, copied string) {
	first = record.DecHistFormat(record.DecHistEntry{Heading: heading, Before: []string{"- Session: s-1"}, Body: was + "\n" + rest})
	return first, strings.Replace(strings.TrimSuffix(first, "\n\n"), was+"\n"+rest, is+"\n"+rest, 1)
}

// A confirmation that stands only in a copy of an earlier entry, or beside one that alone names the decision, confirms
// no scope, whichever way a number in the copy is written.
func TestScopeTimedConfirmedInACopy(t *testing.T) {
	const confirm, at = "Confirm scope S7", "2026-12-01T10:20:00Z -- AskUserQuestion"
	for _, c := range []struct {
		name, was, is, question, rest, own, before string
		exit                                       int
	}{
		{"in a copy byte for byte", "5.0", "5.0", "DP-7-1: which?", confirm, "", "", 1},
		{"in a copy with the number written another way", "5.0", "5.", "DP-7-1: which?", confirm, "", "", 1},
		{"in the operator's own words, another number", "5", "6", "DP-7-1: which?", confirm, "", "", 0},
		{"beside a copy that alone names the decision", "5.0", "5.", "which?", "about DP-7-1", confirm + "\n", "", 1},
		{"beside words that name the decision", "5", "6", "which?", "about DP-7-1", confirm + "\n", "", 0},
		{"beside a copy, where the question names the decision", "5.0", "5.", "DP-7-1: which?", "about it", confirm + "\n", "", 0},
		{"an earlier confirmation, a later refusal beside a copy", "5.0", "5.", "else?", "about DP-7-1", "No, stop.\n", confirm, 1},
		{"an earlier confirmation, a later refusal beside a copy byte for byte", "5.0", "5.0", "else?", "about DP-7-1", "No, stop.\n", confirm, 0},
	} {
		x := scopeNew(t)
		home := t.TempDir()
		x.ctl.SetEnv("HOME", home)
		x.ctl.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
		x.put(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root), "s-1.jsonl"), "{}\n")
		spoke := "2026-12-01T10:20:00Z"
		if c.before != "" {
			spoke = "2026-12-01T10:10:00Z"
		}
		basetest.Stub(t, record.DecSteeringVerb, func(base.World, []string) base.Result {
			return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-OPERATOR-SPOKE " + spoke}}
		})
		x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", "scope_deferred_items: none")
		x.put(record.DecPendingPaths(x.w)[0], "## [note DP-7-1] [lead] - 2026-12-01T10:00:00Z\n"+scopeStatus+"DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, a decision\n"+
			"**Filed at step:** implementation\n\n**Veto window:** open \u2014 DP-7-1\n**Proceeds at:** 2026-12-01T10:35Z\n\n")
		first, copied := historyCopy("2026-11-30T10:00:00Z -- (typed)", c.was, c.is, c.rest)
		x.put(record.OutputPath(x.w, record.HistoryRequestsName), first)
		answers := ""
		if c.before != "" {
			answers = record.DecHistFormat(record.DecHistEntry{Heading: spoke + " -- AskUserQuestion", Before: []string{"- Session: s-1", "- Question: DP-7-1: which?"}, Body: c.before})
		}
		x.put(record.OutputPath(x.w, record.HistoryAnswersName), answers+record.DecHistFormat(record.DecHistEntry{Heading: at, Before: []string{"- Session: s-1", "- Question: " + c.question}, Body: c.own + copied}))
		x.want(c.name, c.exit, map[int]string{0: ScopeConfirmed, 1: ScopeRefused}[c.exit], "", "")
	}
}

// What a request asks for is in its own words: an id that stands only in a copy of an earlier entry is not asked for,
// and one in lines that are no copy is.
func TestCoverageAsksOutsideACopy(t *testing.T) {
	const rest = "also do CO-S6-OTHER"
	for _, c := range []struct {
		name, was, is, history string
		exit                   int
	}{
		{"a copy byte for byte", "5.0", "5.0", record.HistoryRequestsName, 0},
		{"the number written another way", "5.0", "5.", record.HistoryRequestsName, 0},
		{"another number", "5", "6", record.HistoryRequestsName, 1},
		{"a hexadecimal awk reads as text", "0", "0x1p-1075", record.HistoryRequestsName, 1},
		{"of an answer", "5.0", "5.", record.HistoryAnswersName, 0},
		{"of an answer that holds a NUL", "abc\x00x", "abc", record.HistoryAnswersName, 1},
	} {
		heading := map[string]string{record.HistoryRequestsName: " -- (typed)", record.HistoryAnswersName: " -- AskUserQuestion"}[c.history]
		first, copied := historyCopy("2026-01-01T00:00:00Z"+heading, c.was, c.is, rest)
		ask := coverageAsk("2026-01-02T00:00:00Z", "do CO-S6-ROUNDING\n"+copied)
		x := coverageNew(t, ask)
		if c.history == record.HistoryRequestsName {
			first += record.DecHistFormat(ask)
		}
		mutatePut(t, filepath.Join(filepath.Dir(x.requests), c.history), first, 0o644)
		if res := x.run(); res.Exit != c.exit {
			t.Errorf("%s: %+v, want exit %d", c.name, res, c.exit)
		}
	}
}

// numberCopies are the ways a copy of an earlier entry can carry its number: only the last is no copy.
var numberCopies = []struct {
	is     string
	copied bool
}{{"5.0", true}, {"5.", true}, {"6", false}}

// The option that resolves an interpretation is the operator's only outside a copy of an earlier entry.
func TestEscOptionInACopy(t *testing.T) {
	for _, c := range numberCopies {
		w, ctl, _ := escTestWorld(t)
		escUpSession(t, w, ctl)
		basetest.Stub(t, record.DecSteeringVerb, func(base.World, []string) base.Result {
			return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-OPERATOR-SPOKE 2030-01-02T02:30:00Z"}}
		})
		decision := strings.Replace(escUpDecision("DP-7-1"), escTestEntry("## S50 the edit", "RESOLVED", escTimedLabel+" DP-7-1"), "", 1)
		escTestPut(t, escTestPending(w.Root), decision+escTestEntry("## S50 a", "RESOLVED", "**Decision/Question:** LR-S50-3 (lead interpretation) -- confirm", escTimedLabel+" DP-7-1"))
		first, copied := historyCopy("2030-01-01T10:00:00Z -- (typed)", "5.0", c.is, "Confirm LR-S50-3")
		escTestPut(t, record.OutputPath(w, record.HistoryRequestsName), first)
		escTestPut(t, record.OutputPath(w, record.HistoryAnswersName), record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T02:30:00Z -- AskUserQuestion", Before: []string{"- Session: s-1", "- Question: DP-7-1: which?"}, Body: copied}))
		if res := EscResolution(w, []string{"sprint", "50"}); (res.Exit == 1) != c.copied || res.Exit > 1 {
			t.Errorf("a copy with %q: exit %d findings %+v", c.is, res.Exit, res.Findings)
		}
	}
}

// A hold is not ruled by a decision the operator answered, in a copy or in own words.
func TestHeldPopulationAnsweredInACopy(t *testing.T) {
	for _, c := range numberCopies {
		basetest.Stub(t, record.DecSteeringVerb, func(base.World, []string) base.Result {
			return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-OPERATOR-SPOKE 2030-01-02T02:30:00Z"}}
		})
		x, pending := newHeldPopulation(t)
		x.c.SetNow(basetest.Start)
		home := t.TempDir()
		x.c.SetEnv("HOME", home)
		x.c.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
		x.put(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root), "s-1.jsonl"), "{}\n")
		x.snapshot(heldText("retro"+".md", []string{"- held: 1.3 until x since 1"}))
		x.put(pending[0], strings.Replace(escUpDecision("DP-7-1"), "## S50 the edit", "## S7 hold", 1))
		first, copied := historyCopy("2030-01-01T10:00:00Z -- (typed)", "5.0", c.is, "HOLD login")
		x.put(record.OutputPath(x.w, record.HistoryRequestsName), first)
		x.put(record.OutputPath(x.w, record.HistoryAnswersName), record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T02:30:00Z -- AskUserQuestion", Before: []string{"- Session: s-1", "- Question: DP-7-1: which?"}, Body: copied}))
		x.population("HELD-UNRULED login (1.3)", "RESULT held=0 unruled=1 malformed=0")
	}
}
