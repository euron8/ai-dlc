package derive

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const m1dBad = "ab\x80"

func TestReadable(t *testing.T) {
	for _, c := range []struct {
		line  string
		chars bool
		want  bool
	}{
		{"plain", true, true}, {"caf\u00e9\u00a0", true, true}, {m1dBad, true, false}, {m1dBad, false, true}, {"", true, true},
	} {
		if got := readable([]string{"first", c.line}, c.chars); got != c.want {
			t.Errorf("readable(%q, %v) = %v", c.line, c.chars, got)
		}
	}
}

// The same bytes on both sides are a verdict where the run reads bytes, and none where it reads UTF-8.
func TestCheckTextThatIsNotUTF8(t *testing.T) {
	for _, c := range []struct{ name, locale, recorded, data, outcome string }{
		{"control", "en_US.UTF-8", "caf\u00e9", "caf\u00e9", OutcomeReproduce},
		{"both sides", "en_US.UTF-8", m1dBad, m1dBad, OutcomeUnrun},
		{"the printed side", "en_US.UTF-8", "ab", m1dBad, OutcomeUnrun},
		{"the recorded side", "en_US.UTF-8", m1dBad, "ab", OutcomeUnrun},
		{"bytes", "C", m1dBad, m1dBad, OutcomeReproduce},
	} {
		x := newWorld(t)
		x.spy("LC_ALL="+c.locale, "LANG="+c.locale)
		x.put("odd.txt", c.data+"\n")
		f := x.put("d.md", doc("cat odd.txt", c.recorded))
		rep := Run(x.w, Options{Targets: []string{f}})
		if rep.Outcome != c.outcome || rep.Checked != 1 {
			t.Errorf("%s: %s, want %s: %+v", c.name, rep.Outcome, c.outcome, rep.Derivations)
		}
	}
}

// The trim the shell program compared by, its function norm, refused the lines readable refuses, under each locale.
func TestReadableBesideTheShell(t *testing.T) {
	calls := basetest.Kept(t, 18).Calls(t)
	for _, chars := range []bool{false, true} {
		locale := map[bool]string{false: "C", true: "en_US.UTF-8"}[chars]
		for _, l := range []string{"a \t", "a\r", "a\v", "a\f", "a\u0085", "a\u00a0", "a\u2003", m1dBad, ""} {
			sh := calls.Answer(locale, l)
			ok := sh.Exit == 0
			if ok != readable([]string{l}, chars) {
				t.Errorf("%q under %s: the shell reads it: %v", l, locale, ok)
			}
			if ok && strings.TrimSuffix(sh.Out, "\n") != strings.Join(normLines([]string{l}, chars), "") {
				t.Errorf("%q under %s: the shell gives %q, the Go %q", l, locale, sh.Out, normLines([]string{l}, chars))
			}
		}
	}
}

// A line range is carried only over text the run can read: where the run reads UTF-8, a file or an output
// holding a line that is not UTF-8 carries nothing.
func TestShiftTextThatIsNotUTF8(t *testing.T) {
	for _, c := range []struct {
		name, locale, data, command string
		want                        bool
	}{
		{"control", "en_US.UTF-8", "caf\u00e9\nbeta\nalpha\n", "sed -n '1,2p' data.txt", true},
		{"the printed lines", "en_US.UTF-8", m1dBad + "\nbeta\nalpha\n", "sed -n '1,2p' data.txt", false},
		{"a line of the file that is not printed", "en_US.UTF-8", "caf\u00e9\nbeta\n" + m1dBad + "\n", "sed -n '1,2p' data.txt", false},
		{"bytes, the printed lines", "C", m1dBad + "\nbeta\nalpha\n", "sed -n '1,2p' data.txt", true},
		{"bytes, a line not printed", "C", "caf\u00e9\nbeta\n" + m1dBad + "\n", "sed -n '1,2p' data.txt", true},
		{"a numbered line", "en_US.UTF-8", "alpha\nbeta" + m1dBad + "\n", "grep -n beta data.txt", false},
		{"a numbered line, control", "en_US.UTF-8", "alpha\nbeta caf\u00e9\n", "grep -n beta data.txt", true},
		{"bytes, a numbered line", "C", "alpha\nbeta" + m1dBad + "\n", "grep -n beta data.txt", true},
	} {
		x := newWorld(t)
		x.spy("LC_ALL="+c.locale, "LANG="+c.locale)
		x.put("data.txt", c.data)
		if got := ShiftText(x.w, ShiftOptions{}, []string{c.command}); got[0].Eligible != c.want {
			t.Errorf("%s: %+v, want eligible %v", c.name, got[0], c.want)
		}
	}
}
