package round

import (
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// A tag below a heading that a cut left in mid-line is an answer after the act, in the damaged entry's body or in its
// field lines.
func TestConvAnsweredMidLine(t *testing.T) {
	cutOff := func(body, at string) string {
		text := record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T01:00:00Z -- (typed)", Before: []string{"- Session: s"}, Body: body})
		return text[:strings.LastIndex(text, at)]
	}
	next := record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T02:30:00Z -- (typed)",
		After: []string{"- Pending decision: DP-7-1"}, Body: "stop"})
	for name, cut := range map[string]string{
		"in its body":                cutOff("one two", "two"),
		"behind a fence typed in it": cutOff("look\n```\ncode two", "two"),
		"cut before its body":        cutOff("x", "s\n"),
		"cut inside its heading":     "## 2030-01-02T01:00:00Z -- (ty",
	} {
		entries := record.DecHistParse([]byte(cut+next), nil, false).Entries
		for _, c := range []struct{ name, id, act, want string }{
			{"the decision, after the act", "DP-7-1", "2030-01-02T02:00:00", "2030-01-02T02:30:00Z"},
			{"another decision", "DP-7-2", "2030-01-02T02:00:00", ""},
			{"not after the act", "DP-7-1", "2030-01-02T02:30:00", ""},
		} {
			if got := convAnsweredAfter(entries, c.id, c.act); got != c.want {
				t.Errorf("%s, %s: %q", name, c.name, got)
			}
		}
	}
}

// An entry that stands in a body whose count is proven wrong, past the fence the count gives, is not read as a quote of
// itself there: its tag still ends the release.
func TestConvAnsweredInProvenBody(t *testing.T) {
	entry := func(at, body string, after ...string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T" + at + ":00Z -- (typed)", After: after, Body: body})
	}
	body := "go\n```\n\n" + entry("02:30", "stop", "- Pending decision: DP-7-1") + "end"
	short := strings.Replace(entry("01:00", body), "- Bytes: "+strconv.Itoa(len(body))+"\n", "- Bytes: 2\n", 1)
	entries := record.DecHistParse([]byte(short), nil, false).Entries
	for _, c := range []struct{ id, want string }{{"DP-7-1", "2030-01-02T02:30:00Z"}, {"DP-7-2", ""}} {
		if got := convAnsweredAfter(entries, c.id, "2030-01-02T02:00:00"); got != c.want {
			t.Errorf("%s: %q", c.id, got)
		}
	}
}
