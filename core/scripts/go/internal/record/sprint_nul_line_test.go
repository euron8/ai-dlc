package record

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// NulLine is set by a NUL byte that leaves the sprint unread: on a line ahead of the first line the schema reads that
// begins with `sprint:` once its NUL bytes are taken out, or anywhere in a file of which the schema reads no line.
func TestSprintNulLine(t *testing.T) {
	s := schemaOf(t)
	const rest = "status: in_progress\n"
	for _, c := range []struct {
		name, text string
		line       int
	}{
		{"on the sprint line", "sprint: 7\x00\n" + rest, 1},
		{"before the key word", "\x00sprint: 7\n" + rest, 1},
		{"a zeroed file", "\x00\x00\x00\x00", 1},
		{"above an intact line", "sprint: 8\x00\nsprint: 7\n" + rest, 1},
		{"before the key word, above an intact line", "\x00sprint: 8\nsprint: 7\n" + rest, 1},
		{"inside the key word, above an intact line", "spr\x00int: 8\nsprint: 7\n" + rest, 1},
		{"before the key word of a quoted sprint, above an intact line", "\x00sprint: \"8\"\nsprint: 7\n" + rest, 1},
		{"the line named is the damaged key's, not the first NUL's", "x: \x00\n\x00sprint: 8\nsprint: 7\n" + rest, 2},
		{"the sprint line after another NUL", "x: \x00\nsprint: 7\x00\n", 2},
		{"a lone carriage return ends a line", rest[:len(rest)-1] + "\rsprint: 7\x00\r", 2},
		{"no key, a NUL on another line", "status: done\nx: \x00\n", 2},
		{"no key, no NUL", "status: done\n", 0},
		{"below an intact line", "sprint: 7\n" + rest + "x: \x00\n", 0},
		{"above an intact line, on another key", "x: \x00\nsprint: 7\n" + rest, 0},
		{"a longer key that ends in sprint, above an intact line", "last_sprint: 6\x00\nsprint: 7\n" + rest, 0},
		{"in the comment of the sprint line", "sprint: 7 # \x00\n" + rest, 0},
		{"a line the schema does not read, with no NUL", "sprint: \"7\"\n" + rest, 0},
	} {
		if got := sprintParseBytes(s, []byte(c.text)).NulLine; got != c.line {
			t.Errorf("%s: NulLine %d, want %d", c.name, got, c.line)
		}
	}
}

// The lenient reading refuses a view whose sprint a NUL byte leaves unread, in a word of its own. A view with no
// `sprint:` key and no NUL byte keeps the word it had.
func TestSprintNextNulAtSprint(t *testing.T) {
	x := newWorld(t)
	for _, c := range []struct {
		name, text, outcome, says string
	}{
		{"on the sprint line", "sprint: 7\x00\nstatus: in_progress\n", SprintOutcomeNulAtSprint, implView + " at line 1"},
		{"above an intact line", "sprint: 8\x00\nsprint: 7\nstatus: in_progress\n", SprintOutcomeNulAtSprint, implView + " at line 1"},
		{"no key", "status: in_progress\n", SprintOutcomeNoSprintKey, "with no top-level `sprint:` key"},
	} {
		x.put(implView, c.text)
		_, err := SprintNextNulAsText(x.w, x.w.Root)
		var se *SprintError
		if !errors.As(err, &se) || se.Outcome != c.outcome || se.Exit != 1 || !strings.Contains(se.Msg, c.says) || strings.ContainsAny(se.Msg, "\n\x00") {
			t.Errorf("%s: %+v, want %s saying %q", c.name, err, c.outcome, c.says)
		}
	}
}

// A damaged view is refused ahead of every other answer, and every damaged view is named.
func TestSprintNextDecideNul(t *testing.T) {
	impl := sprintViewTop{View: SprintImplementation, Path: "i.yaml", HasSprint: true, Sprint: 7}
	plan := sprintViewTop{View: SprintPlanning, Path: "p.yaml", HasSprint: true, Sprint: 7}
	damaged := func(v sprintViewTop, line int) sprintViewTop { v.NulLine = line; return v }
	other := plan
	other.Sprint = 8
	for _, c := range []struct {
		name  string
		views []sprintViewTop
		says  []string
	}{
		{"the second view alone", []sprintViewTop{impl, damaged(plan, 3)}, []string{"p.yaml at line 3"}},
		{"both views", []sprintViewTop{damaged(impl, 1), damaged(plan, 2)}, []string{"i.yaml at line 1", "p.yaml at line 2"}},
		{"ahead of a disagreement", []sprintViewTop{damaged(impl, 1), other}, []string{"i.yaml at line 1"}},
		{"ahead of a view with no key", []sprintViewTop{{Path: "i.yaml", NulLine: 1}, {Path: "p.yaml"}}, []string{"i.yaml at line 1"}},
	} {
		_, outcome, refusal := sprintNextDecide(c.views)
		if outcome != SprintOutcomeNulAtSprint {
			t.Errorf("%s: %s %q", c.name, outcome, refusal)
		}
		for _, want := range c.says {
			if !strings.Contains(refusal, want) {
				t.Errorf("%s: %q does not name %q", c.name, refusal, want)
			}
		}
	}
	if _, outcome, _ := sprintNextDecide([]sprintViewTop{impl, other}); outcome != SprintOutcomeViewsDisagree {
		t.Errorf("two whole views that differ: %s", outcome)
	}
}

// The parent of the commit that created the stories directory is history nobody can mend: a NUL byte on its
// `sprint:` line leaves it with no number, and the history is read all the same.
func TestSprintNulSprintLineAtTheParent(t *testing.T) {
	x := newWorldToChange(t, basetest.OnlyThisTest)
	old, alpha := x.storyRel(2, "story-2-1-old.md"), x.storyRel(3, "story-3-1-alpha.md")
	x.commit("empty")
	x.put(implView, "sprint: 2\x00\nstatus: done\nstories:\n"+entry("story-2-1", "done", "story-2-1-old.md"))
	x.put(old, storyText("done"))
	x.commit("sprint 2, with a NUL on the sprint line")
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md")))
	x.put(alpha, storyText("review"))
	roll := x.commit("roll to 3")
	if h, err := SprintViewHistory(x.w, x.w.Root, roll, "", 3, alpha, false); err != nil || h.Since != roll {
		t.Errorf("history over an unreadable parent: %v %+v", err, h)
	}
}
