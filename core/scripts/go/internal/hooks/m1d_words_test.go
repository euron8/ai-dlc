package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Characters that look like white space and separate no words for bash.
var m1dNoBlanks = []string{"\r", "\v", "\f", "\u0085", "\u00a0", "\u2003"}

var m1dLocales = []string{"C", "en_US.UTF-8"}

func m1dBash(t *testing.T, w base.World, locale, text string) int {
	t.Helper()
	out := w.Run(base.Cmd{Argv: []string{"bash", "-c", text}, Env: []string{"LC_ALL=" + locale}})
	if out.Err != nil {
		t.Fatalf("bash: %v", out.Err)
	}
	return out.Exit
}

// Words are split where bash splits them: each text is run by bash, whose exit is the count of words.
func TestShellWordsBesideBash(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	want := map[string]int{" ": 2, "\t": 2, " \t ": 2}
	for _, b := range m1dNoBlanks {
		want[b] = 1
	}
	for b, n := range want {
		text := "set -- a" + b + "c; exit $#"
		for _, l := range m1dLocales {
			if got := m1dBash(t, w, l, text); got != n {
				t.Errorf("bash under %s reads %d words in %q, the table says %d", l, got, text, n)
			}
		}
		if got := len(FrameShell(text).Segs[0].Words) - 2; got != n {
			t.Errorf("%d words in %q, want %d", got, text, n)
		}
	}
	// Before a command and after it: the character is part of the program's name, which then is another one.
	for _, b := range m1dNoBlanks {
		for _, text := range []string{b + "true", "true" + b, "true" + b + "\ntrue" + b} {
			for _, l := range m1dLocales {
				if got := m1dBash(t, w, l, text+" 2>/dev/null"); got != 127 {
					t.Errorf("bash under %s ran %q: exit %d", l, text, got)
				}
			}
			if c := FrameShell(text); c.Segs[0].Prog() == "true" {
				t.Errorf("%q reads as the program true", text)
			}
		}
	}
	if FrameShell(" \ttrue\t ").Segs[0].Prog() != "true" {
		t.Error("blanks round a program are not taken off")
	}
}

// A segment's source text loses the separators round it and no character of a word.
func TestShellRawKeepsTheWord(t *testing.T) {
	for _, b := range m1dNoBlanks {
		if got := FrameShell("true x" + b + " \t; true").Segs[0].Raw; got != "true x"+b {
			t.Errorf("Raw = %q, want the word with %q", got, b)
		}
	}
	if got := FrameShell("true x \t; true").Segs[0].Raw; got != "true x" {
		t.Errorf("Raw = %q", got)
	}
}

// Where a heredoc ends when its lines end in a carriage return: the last command of each text is exit 7, and
// bash's exit says whether that line was a command or text of the body.
func TestShellHeredocBesideBash(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	for _, c := range []struct {
		name, text string
		runs       bool
	}{
		{"plain", ": <<EOF\nbody\nEOF\nexit 7\n", true},
		{"both ends", ": <<EOF\r\nbody\r\nEOF\r\nexit 7\n", true},
		{"the tag's end only", ": <<EOF\r\nbody\nEOF\nexit 7\n", false},
		{"the body's end only", ": <<EOF\nbody\nEOF\r\nexit 7\n", false},
		{"a quoted tag, both ends", ": <<'EOF'\r\nbody\nEOF\r\nexit 7\n", true},
		{"tabs stripped, both ends", ": <<-EOF\r\n\tbody\n\tEOF\r\nexit 7\n", true},
		{"a no-break space, both ends", ": <<EOF\u00a0\nbody\nEOF\u00a0\nexit 7\n", true},
		{"a no-break space, the body's end only", ": <<EOF\nbody\nEOF\u00a0\nexit 7\n", false},
		{"tabs stripped, a tag led by a tab", ": <<-'\tEOF'\n\tbody\n\tEOF\nexit 7\n", true},
		{"tabs kept, a tag led by a tab", ": <<'\tEOF'\n\tbody\n\tEOF\nexit 7\n", true},
		{"tabs kept, a tag led by a tab and a bare end", ": <<'\tEOF'\n\tbody\nEOF\nexit 7\n", false},
		{"tabs stripped, a tag led by a tab and a bare end", ": <<-'\tEOF'\n\tbody\nEOF\nexit 7\n", false},
	} {
		for _, l := range m1dLocales {
			if got := m1dBash(t, w, l, c.text) == 7; got != c.runs {
				t.Errorf("%s: bash under %s runs the last line: %v, the table says %v", c.name, l, got, c.runs)
			}
		}
		r := FrameShell(c.text)
		runs := false
		for _, s := range r.Segs {
			runs = runs || s.Prog() == "exit"
		}
		if runs != c.runs || r.Open == c.runs || len(r.Heredocs) != 1 || !strings.Contains(r.Heredocs[0], "body") {
			t.Errorf("%s: the last line is a command: %v, want %v (open %v, bodies %q)", c.name, runs, c.runs, r.Open, r.Heredocs)
		}
	}
}
