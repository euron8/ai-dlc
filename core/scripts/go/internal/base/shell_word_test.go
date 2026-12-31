package base_test

import (
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// bash 3.2 hands over the very bytes of the name, and the word stands on one line.
func TestShellControlWord(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	for _, name := range []string{
		"a\nZZ", "a\rb", "a\x7fb", "a\x01b", "a\tb", "a\u0085b", "a\u2028b\u2029c", "a\xffb", "\xc3", "a'\\\nb", "a\n1", "\n\u00e9\ufffd $x `y`",
	} {
		word := base.ShellControlWord(name)
		if base.ShownName(word) != word {
			t.Errorf("%q: the word %q does not stand as it is", name, word)
		}
		out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/bash", "-c", `printf '%s\0' ` + word}})
		if got := string(out.Stdout); out.Err != nil || out.Exit != 0 || got != name+"\x00" {
			t.Errorf("%q: bash is given %q by %s (exit %d, %v, %s)", name, got, word, out.Exit, out.Err, out.Stderr)
		}
	}
	if got := base.ShellControlWord("a\nb'\\c"); got != `$'a\012b\047\\c'` {
		t.Errorf("the word is %s", got)
	}
}
