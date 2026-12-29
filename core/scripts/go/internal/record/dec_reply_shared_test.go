package record

import (
	"strings"
	"testing"
)

// A request that names none of the decisions open is each one's reply, and says which others it may answer instead.
func TestDecSharedReply(t *testing.T) {
	entry := func(at string, after ...string) string {
		return DecHistFormat(DecHistEntry{Heading: "2030-01-02T" + at + "Z -- (typed)", Before: []string{"- Session: s"}, After: after, Body: "wait"})
	}
	two := entry("02:30:00", DecSharedTag+"DP-7-1", DecSharedTag+"DP-7-3", DecSharedTag+"DP-7-4")
	for _, c := range []struct {
		name, hist, id string
		among          []string
		none           bool
	}{
		{"the first", two, "DP-7-1", []string{"DP-7-3", "DP-7-4"}, false},
		{"not the first", two, "DP-7-3", []string{"DP-7-1", "DP-7-4"}, false},
		{"a shorter id", two, "DP-7", nil, true},
		{"a longer id", two, "DP-7-12", nil, true},
		{"its own reply", entry("02:30:00", "- Pending decision: DP-7-1"), "DP-7-1", nil, false},
		{"both named", entry("02:30:00", "- Pending decision: DP-7-1", "- Pending decision: DP-7-3"), "DP-7-1", nil, false},
		{"a NUL before the id", entry("02:30:00", DecSharedTag+"\x00DP-7-1"), "DP-7-1", nil, false},
		{"a NUL after the id", entry("02:30:00", DecSharedTag+"DP-7-1\x00x"), "DP-7-1", nil, false},
	} {
		got := decHistory(decHistsOf([]byte(c.hist), nil), c.id, "", "", true)
		if (len(got) == 0) != c.none {
			t.Errorf("%s: %+v", c.name, got)
			continue
		}
		if c.none {
			continue
		}
		a := decAnsweredBy(got[0])
		shared := strings.Contains(c.hist, DecSharedTag)
		outcome, line, reply := DecAnswered, "TIMED-ANSWERED ", "wait"
		if shared {
			outcome, line, reply = DecRefused, "TIMED-UNNAMED-REPLY ", ""
		}
		if a.Exit != 1 || a.Outcome != outcome || !strings.HasPrefix(a.Line, line+"2030-01-02T02:30:00Z") || a.values()["reply"] != reply ||
			strings.Contains(a.Line, "Also open: "+strings.Join(c.among, " ")+". ") != shared || len(got[0].Body) > 0 && !strings.Contains(strings.Join(a.More, "\n"), "BODY wait") {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
	// The decision's own reply stands, whichever came later; among replies of one kind the later one does.
	own, own2 := entry("02:20:00", "- Pending decision: DP-7-1"), entry("02:40:00", "- Pending decision: DP-7-1")
	for name, c := range map[string]struct{ hist, want string }{
		"named, then unnamed": {own + two, "02:20:00"}, "unnamed, then named": {two + own2, "02:40:00"},
		"unnamed twice": {two + entry("02:50:00", DecSharedTag+"DP-7-1", DecSharedTag+"DP-7-3"), "02:50:00"}, "named twice": {own + two + own2, "02:40:00"},
	} {
		if got := decHistory(decHistsOf([]byte(c.hist), nil), "DP-7-1", "", "", true); len(got) != 1 || decFirstWord(got[0].Heading) != "2030-01-02T"+c.want+"Z" {
			t.Errorf("%s: %+v", name, got)
		}
	}
	// It may be about a decision that has proceeded, too: that one's check still shows it.
	if n := decAdvise(decHistsOf([]byte(two), nil), "2030-01-02T02:30:00Z"); n != "LATE-OPERATOR-RECORD 2030-01-02T02:30:00Z 2030-01-02T02:30:00Z -- (typed)" {
		t.Errorf("the note is %q", n)
	}
}
