package checks

import (
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A reply that holds a byte which is not valid UTF-8, on whatever line or in its heading, confirms no scope: under a UTF-8 locale the
// shell's program ends at that byte and refuses. A reply of valid characters does, the ones no font holds included.
func TestScopeTimedConfirmedInValidText(t *testing.T) {
	const confirm, at = "Confirm scope S7", "2026-12-01T10:20:00Z"
	x := scopeNew(t)
	home := t.TempDir()
	x.ctl.SetEnv("HOME", home)
	x.ctl.SetEnv("CLAUDE_CODE_SESSION_ID", "s-1")
	x.put(filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root), "s-1.jsonl"), "{}\n")
	basetest.Stub(t, record.DecSteeringVerb, func(base.World, []string) base.Result {
		return base.Result{Exit: 1, Values: map[string]string{"answer": "NOMATCH-OPERATOR-SPOKE " + at}}
	})
	x.record("scope_confirmed: timed", "scope_confirmed_cite: DP-7-1", "scope_deferred_items: none")
	x.put(record.DecPendingPaths(x.w)[0], "## [note DP-7-1] [lead] - 2026-12-01T10:00:00Z\n"+scopeStatus+"DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, a decision\n"+
		"**Filed at step:** implementation\n\n**Veto window:** open \u2014 DP-7-1\n**Proceeds at:** 2026-12-01T10:35Z\n\n")
	for _, c := range []struct {
		name, reply string
		exit        int
		mark        string // stands in the heading, behind the time
	}{
		{"the words alone", confirm, 0, ""},
		{"a letter that is not ASCII", confirm + " \u00e9", 0, ""},
		{"a byte that is no character, on the line", confirm + " \xff", 1, ""},
		{"a letter that is not ASCII, a line before", "\u00e9\n" + confirm, 0, ""},
		{"a byte that is no character, a line before", "\xff\n" + confirm, 1, ""},
		{"a letter that is not ASCII, a line after", confirm + "\nabc\u00e9", 0, ""},
		{"a byte that is no character, a line after", confirm + "\nabc\xff", 1, ""},
		{"a whole sequence", confirm + " \u2028", 0, ""},
		{"a cut sequence", confirm + " \xe2\x80", 1, ""},
		{"the last character there is", confirm + " \U0010ffff", 0, ""},
		{"one past it", confirm + " \xf4\x90\x80\x80", 1, ""},
		{"U+D7FF", confirm + " \ud7ff", 0, ""},
		{"a surrogate", confirm + " \xed\xa0\x80", 1, ""},
		{"U+FFFD itself", confirm + " \ufffd", 0, ""},
		{"a letter that is not ASCII, in the heading", confirm, 0, " \u00e9"},
		{"a byte that is no character, in the heading", confirm, 1, " \xff"},
	} {
		x.put(record.OutputPath(x.w, record.HistoryAnswersName), record.DecHistFormat(record.DecHistEntry{Heading: at + c.mark + " -- AskUserQuestion",
			Before: []string{"- Session: s-1", "- Question: DP-7-1: which?"}, Body: c.reply}))
		x.want(c.name, c.exit, map[int]string{0: ScopeConfirmed, 1: ScopeRefused}[c.exit], "", "")
	}
}
