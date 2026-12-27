package base_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestLowerText(t *testing.T) {
	for in, want := range map[string]string{"": "", "ABC é É Σ Ж": "abc é é σ ж", "\u0130\u212a": "ik", "A\xffB\xc3": "a\xffb\xc3",
		"A\x00\tB": "a\x00\tb", "\ufffdX": "\ufffdx", "ＡＢ": "ａｂ"} {
		if got := base.LowerText(in); got != want {
			t.Errorf("LowerText(%q) = %q, want %q", in, got, want)
		}
	}
}

// slips is the three characters macOS lowers to another letter than their own, one place off in its table. Their
// lines are the only ones the shell takes as equal and LowerText does not.
var slips = map[string]string{"\u038d": "ύ", "Ύ": "ώ", "Ώ": "\u03cf"}

// Every character there is goes through the shell's own lowering. What that makes of a character and the
// character itself are one text to LowerText, so lines the shell takes as equal are equal here.
func TestLowerTextMatchesWhatTheShellMatches(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	var in strings.Builder
	var chars []string
	for r := rune(1); r <= utf8.MaxRune; r++ {
		if r != '\n' && utf8.ValidRune(r) {
			chars = append(chars, string(r))
			in.WriteString(string(r) + "\n")
		}
	}
	for _, locale := range []string{"C", "en_US.UTF-8"} {
		for name, argv := range map[string][]string{"tr": {"tr", "[:upper:]", "[:lower:]"}, "awk": {"awk", "{ print tolower($0) }"}} {
			env := []string{"LC_ALL=" + locale}
			control := w.Run(base.Cmd{Argv: argv, Env: env, Stdin: []byte("É\n")})
			if locale != "C" && string(control.Stdout) != "é\n" {
				t.Logf("%s under %s lowers no letter outside ASCII on this machine: not compared", name, locale)
				continue
			}
			out := w.Run(base.Cmd{Argv: argv, Env: env, Stdin: []byte(in.String())})
			got := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
			if out.Exit != 0 || len(got) != len(chars) {
				t.Fatalf("%s under %s: exit %d, %d lines for %d", name, locale, out.Exit, len(got), len(chars))
			}
			moved, missed := 0, 0
			for i, c := range chars {
				if got[i] != c {
					moved++
				}
				if base.LowerText(got[i]) != base.LowerText(c) && slips[c] != got[i] {
					if missed++; missed <= 20 {
						t.Errorf("%s under %s makes %q of %q, which LowerText keeps apart", name, locale, got[i], c)
					}
				}
			}
			if locale == "C" && moved != 26 || locale != "C" && moved < 1000 {
				t.Errorf("%s under %s lowered %d characters", name, locale, moved)
			}
		}
	}
}
