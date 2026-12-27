package state

import (
	"slices"
	"strings"
	"testing"
)

// Must-not 17: a span ends at the next heading of its level or a higher one, and a fenced line is no heading.
func TestLookSections(t *testing.T) {
	text := "top\n# A\na\n## B\nb\n### C\nc\n## D\n```x\n# not\n~~~\n```\n### E\n# F"
	want := []LookSection{{2, 13, 1, "# A"}, {4, 7, 2, "## B"}, {6, 7, 3, "### C"}, {8, 13, 2, "## D"}, {13, 13, 3, "### E"}, {14, 14, 1, "# F"}}
	lines := strings.Split(text, "\n")
	got := LookSections(lines)
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
	for line, at := range map[int]int{1: 1, 2: 2, 3: 2, 5: 4, 6: 6, 7: 6, 10: 8, 13: 13, 14: 14} {
		s := lookEnclosing(got, line, len(lines))
		if s.Line != at || s.Line > line || s.End < line {
			t.Errorf("line %d: %v, want the one at %d", line, s, at)
		}
	}
	if s := lookEnclosing(got, 1, len(lines)); s.End != 1 || s.Level != 0 {
		t.Errorf("above the first heading: %v", s)
	}
	if s := lookEnclosing(nil, 2, 3); s != (LookSection{Line: 1, End: 3}) {
		t.Errorf("no heading: %v", s)
	}
}

func TestLookSectionsWhatIsAHeading(t *testing.T) {
	for line, want := range map[string]bool{"# a": true, "###### a": true, "#\ta": true, "# ": true, "####### a": false, "#a": false, "#": false,
		" # a": false, "#\u00a0a": false, "\\# a": false, "": false} {
		if got := len(LookSections([]string{line})) == 1; got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
	for text, want := range map[string]int{
		"```\n# a\n```\n# b":       1,
		"````\n# a\n```\n# b":      0, // a shorter run does not close it
		"~~~\n# a\n```\n~~~\n# b":  1,
		"``` a`b\n# a":             1, // no fence: a backtick follows the run
		"~~~ a`b\n# a":             0,
		"  ```\n# a\n  ```  \n# b": 1,
		"```\n# a\n``` x\n# b":     0,
		"``\n# a":                  1,
	} {
		if got := len(LookSections(strings.Split(text, "\n"))); got != want {
			t.Errorf("%q: %d headings, want %d", text, got, want)
		}
	}
}
