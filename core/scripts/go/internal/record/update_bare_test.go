package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestUpdateBareSince(t *testing.T) {
	basetest.Beside(t)
	const since = "2026-12-26T10:02:00Z"
	line := func(minute, session string) string { return updateBareLine("2026-12-26T10:"+minute+":00Z", session) }
	for _, c := range []struct {
		name, text, want string
		ok               bool
	}{
		{"no record", "", "", true},
		{"before", line("01", "s1"), "", true},
		{"the same second", line("02", "s1"), "2026-12-26T10:02:00Z", true},
		{"after, not first and not last", line("01", "s1") + line("03", "s2") + line("04", "s1") + line("05", "s1"), "2026-12-26T10:04:00Z", true},
		{"another session", line("03", "s2"), "", true},
		{"a longer session", line("03", "s1x"), "", true},
		{"a letter outside ASCII", line("03", "s1é"), "", true},
		{"a byte that is not UTF-8", line("03", "s1\xff"), "", true},
		{"a wide space", line("03", "s1\u00a0"), "", true},
		{"cut short", strings.TrimSuffix(line("03", "s1"), "\n"), "", false},
		{"a NUL", "2026-12-26T10:03:00Z\ts1\x00\n", "", false},
		{"no tab", "2026-12-26T10:03:00Z s1\n", "", false},
		{"three fields", "2026-12-26T10:03:00Z\ts1\tx\n", "", false},
		{"no session", "2026-12-26T10:03:00Z\t\n", "", false},
		{"no time", "later\ts1\n", "", false},
		{"an empty line", line("03", "s1") + "\n", "", false},
	} {
		got, err := UpdateBareSince([]byte(c.text), "s1", since)
		if got != c.want || (err == nil) != c.ok {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	// A heading's time may hold more than the second, or less.
	if got, err := UpdateBareSince([]byte(line("02", "s1")), "s1", "2026-12-26T10:02:00.9Z"); err != nil || got == "" {
		t.Errorf("a part of a second: %q %v", got, err)
	}
	if got, err := UpdateBareSince([]byte(line("02", "s1")), "s1", "x"); err != nil || got != "" {
		t.Errorf("a heading with no time: %q %v", got, err)
	}
	for _, s := range []string{"", " ", "a b", "a\tb", "a\n", "a\x00"} {
		if got := updateBareLine(since, s); got != "" {
			t.Errorf("a line for the session %q: %q", s, got)
		}
	}
}
