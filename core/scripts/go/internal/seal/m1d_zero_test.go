package seal

import (
	"path/filepath"
	"testing"

	"ai-dlc/internal/basetest"
)

// Only a space and a tab are blank in a line: every other byte is text. The shell program's own function
// hashes the same bodies, under both locales.
func TestBlankIsSpaceAndTab(t *testing.T) {
	basetest.Beside(t)
	const marker = seatMarker + "x sha=1"
	cases := []struct{ name, text, last, body string }{
		{"control", "a\n" + marker + "\n", marker, "a\n"},
		{"a carriage return is text", "a\n\r\n", "\r", "a\n"},
		{"a vertical tab is text", "a\n\v\n", "\v", "a\n"},
		{"a form feed is text", "a\n\f\n", "\f", "a\n"},
		{"a no-break space is text", "a\n\u00a0\n", "\u00a0", "a\n"},
		{"U+0085 is text", "a\n\u0085\n", "\u0085", "a\n"},
		{"U+2003 is text", "a\n\u2003\n", "\u2003", "a\n"},
		{"space and tab are blank", "a\nb\n \t\n", "b", "a\n"},
	}
	for _, c := range cases {
		if got := LastLine([]byte(c.text)); got != c.last {
			t.Errorf("%s: the last line is %q, want %q", c.name, got, c.last)
		}
		if got := string(Body([]byte(c.text), false)); got != c.body {
			t.Errorf("%s: the body is %q, want %q", c.name, got, c.body)
		}
	}
	w, _ := basetest.World(t)
	lib := tShell(t, w, "scripts", "content-seal")
	for i, c := range cases {
		f := tPut(t, filepath.Join(w.Root, "zero", string(rune('a'+i))), c.text)
		for _, l := range []string{"C", "en_US.UTF-8"} {
			out, _ := tBash(t, w, []string{"LC_ALL=" + l}, "", "-c", `. "$1"; seal_body_sha "$2" 0; seal_body_sha "$2" 1`, "bash", lib, f)
			if got := tLines(out); len(got) != 2 || got[0] != BodyHash([]byte(c.text), false) || got[1] != BodyHash([]byte(c.text), true) {
				t.Errorf("%s under %s: the shell hashes %v", c.name, l, got)
			}
		}
	}
}

// A zero byte is text like any other: a line holding one is not blank, it is part of the last line, and the
// body hash covers every byte of the body's lines.
func TestAZeroByteIsText(t *testing.T) {
	const marker = seatMarker + "x sha=1"
	for _, c := range []struct{ name, text, last, body string }{
		{"control", "ab\n" + marker + "\n", marker, "ab\n"},
		{"a zero line after the marker", "ab\n" + marker + "\n\x00\n", "\x00", "ab\n" + marker + "\n"},
		{"blanks then a zero byte", "ab\n" + marker + "\n \t\x00z\n", " \t\x00z", "ab\n" + marker + "\n"},
		{"a zero byte in the marker's line", "ab\n" + marker + "\x00z\n", marker + "\x00z", "ab\n"},
		{"a zero byte in the body", "a\x00b\n" + marker + "\n", marker, "a\x00b\n"},
	} {
		if got := LastLine([]byte(c.text)); got != c.last {
			t.Errorf("%s: the last line is %q, want %q", c.name, got, c.last)
		}
		if got := string(Body([]byte(c.text), false)); got != c.body {
			t.Errorf("%s: the body is %q, want %q", c.name, got, c.body)
		}
	}
	if BodyHash([]byte("a\x00b\nm\n"), false) == BodyHash([]byte("a\x00c\nm\n"), false) {
		t.Error("two bodies that differ after a zero byte hash alike")
	}
}
