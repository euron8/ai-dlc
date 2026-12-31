package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A word with a line end in it is read back by bash as it is, on one line; every other word is quoted as before.
func TestLeadQuoteOneLine(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	for _, name := range []string{"a\nZZ", "it's\r\u2028x", "plain it's $x"} {
		word := leadQuote(name)
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/bash", "-c", `printf '%s\0' ` + word}})
		if got := string(out.Stdout); out.Err != nil || out.Exit != 0 || got != name+"\x00" || base.ShownName(word) != word {
			t.Errorf("%q: bash is given %q by %q (exit %d, %v, %s)", name, got, word, out.Exit, out.Err, out.Stderr)
		}
	}
	if got := leadQuote("plain it's"); got != `'plain it'\''s'` {
		t.Errorf("a word on one line is quoted %s", got)
	}
	line := leadPushLine("/a\nZZ", "s", "h", "b", "/a\nZZ/log", "/a\nZZ/rc")
	if strings.ContainsAny(line, "\n\r") || !strings.Contains(line, `git -C $'/a\012ZZ' push origin 's:refs/heads/b'`) {
		t.Errorf("the push line: %q", line)
	}
}
