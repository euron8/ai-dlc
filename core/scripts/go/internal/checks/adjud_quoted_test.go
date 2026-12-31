package checks

import (
	"strconv"
	"testing"
)

// A template that would not print on one line, before or after the sprint is put in, is refused; an ordinary one
// is read. The first line git says is quoted when it would not print.
func TestChecksOddTextQuoted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		template, sprint string
		ok               bool
	}{{"d/s{sprint}", "4", true}, {"d/\x01", "4", false}, {"d/a\u2028b", "4", false}, {"d/s{sprint}", "4\x01", false}} {
		if _, err := adjudFill(c.template, c.sprint); (err == nil) != c.ok {
			t.Errorf("%q with %q: %v", c.template, c.sprint, err)
		}
	}
	for said, want := range map[string]string{"\nfatal: x\n": "fatal: x", "a\x01b\nc": strconv.Quote("a\x01b")} {
		if got := closeTrunkFirstLine("", said); got != want {
			t.Errorf("%q: %q", said, got)
		}
	}
}
