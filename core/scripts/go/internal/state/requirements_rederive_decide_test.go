package state

import (
	"reflect"
	"testing"

	"ai-dlc/internal/derive"
)

const requirementsRederiveTicks = "```"

// Must-not 30: only the recorded output of the one stale block changes; every other line keeps its bytes.
func TestRequirementsRederiveRewrite(t *testing.T) {
	const tk = requirementsRederiveTicks
	open := tk + "derived\n"
	for _, c := range []struct {
		name, text string
		fence      requirementsRederiveFence
		output     string
		want       string // "" when the rewrite is refused
	}{
		{"longer output, trailing blanks and a last line with no newline kept",
			"a  \n" + open + "$ one\nold\n" + tk + "\n\tb\r\nlast", requirementsRederiveFence{3, "one"}, "x\ny\n",
			"a  \n" + open + "$ one\nx\ny\n" + tk + "\n\tb\r\nlast"},
		{"only the named command of a block with two",
			open + "$ one\nold1\nold2\n$ two\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "x\n",
			open + "$ one\nx\n$ two\nold\n" + tk + "\n"},
		{"the second command of a block",
			open + "$ one\nold\n$ two\nold\n" + tk + "\n", requirementsRederiveFence{4, "two"}, "x\n",
			open + "$ one\nold\n$ two\nx\n" + tk + "\n"},
		{"the indent on each line, an empty line empty",
			"- i\n  " + open + "  $ one\n  old\n  " + tk + "\n", requirementsRederiveFence{3, "one"}, " x\n\ny\n",
			"- i\n  " + open + "  $ one\n   x\n\n  y\n  " + tk + "\n"},
		{"nothing recorded before",
			open + "$ one\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "x\n", open + "$ one\nx\n" + tk + "\n"},
		{"no output now", open + "$ one\nold\n" + tk + "\nz\n", requirementsRederiveFence{2, "one"}, "",
			open + "$ one\n" + tk + "\nz\n"},
		{"output with no last newline", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "x",
			open + "$ one\nx\n" + tk + "\n"},
		{"output outside ASCII", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "a\u00e9b \u2014\n",
			open + "$ one\na\u00e9b \u2014\n" + tk + "\n"},
		{"output with a NUL byte", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "a\x00b\n", ""},
		{"output that is not UTF-8", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "a\xc3b\n", ""},
		{"another command at the line", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "two"}, "x\n", ""},
		{"no command at the line", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{3, "one"}, "x\n", ""},
		{"output that would end the block", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "x\n" + tk + "\n", ""},
		{"output that would open a command", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, "$ rm\n", ""},
		{"output with the same signs further in", open + "$ one\nold\n" + tk + "\n", requirementsRederiveFence{2, "one"}, " $ rm\nx" + tk + "\n",
			open + "$ one\n $ rm\nx" + tk + "\n" + tk + "\n"},
	} {
		got, why := requirementsRederiveRewrite([]byte(c.text), c.fence, []byte(c.output))
		if (why != "") != (c.want == "") || string(got) != c.want {
			t.Errorf("%s: got %q (%s), want %q", c.name, got, why, c.want)
		}
	}
}

// Must-not 30: a failed command's output is not a derivation. No match and a difference are answers from a
// command of one stage; in a pipeline every status but 0 is a failure, whichever stage gave it.
func TestRequirementsRederiveFailed(t *testing.T) {
	op := derive.Word{Class: "operand", Word: "w"}
	seg := func(cmd string, words ...derive.Word) derive.Segment { return derive.Segment{Cmd: cmd, Words: words} }
	grep, cat, wc := seg("grep", op, op), seg("cat", op), seg("wc")
	for _, c := range []struct {
		name   string
		stages []derive.Segment
		status int
		failed bool
	}{
		{"0", []derive.Segment{cat}, 0, false},
		{"no match", []derive.Segment{grep}, 1, false},
		{"git grep, whose status 1 is also a file it could not read", []derive.Segment{{Cmd: "git", Sub: "grep"}}, 1, true},
		{"git diff, whose status 1 is also a file it could not open", []derive.Segment{{Cmd: "git", Sub: "diff"}}, 1, true},
		{"another git command", []derive.Segment{{Cmd: "git", Sub: "log"}}, 1, true},
		{"a missing file", []derive.Segment{grep}, 2, true},
		{"cat of a missing file", []derive.Segment{cat}, 1, true},
		{"no match, counted", []derive.Segment{grep, wc}, 1, true},
		{"no match, counted in a file", []derive.Segment{grep, seg("wc", op)}, 1, true},
		{"no match, through a program", []derive.Segment{grep, seg("sed", op)}, 1, true},
		{"no match, a program over a file", []derive.Segment{grep, seg("sed", op, op)}, 1, true},
		{"a program option over a file", []derive.Segment{grep, seg("sed", derive.Word{Class: "val", Token: "-e"}, op)}, 1, true},
		{"cat of a missing file, matched", []derive.Segment{cat, grep}, 1, true},
		{"stopped by the next stage", []derive.Segment{cat, seg("head")}, 141, true},
		{"a missing file, then no match", []derive.Segment{grep, grep}, 1, true},
		{"a difference, then no match", []derive.Segment{seg("diff", op, op), grep}, 1, true},
		{"a difference", []derive.Segment{seg("diff", op, op)}, 1, false},
		{"stopped with no next stage", []derive.Segment{cat}, 141, true},
		{"nothing known of it", nil, 1, true},
	} {
		if got := requirementsRederiveFailed(c.stages, c.status); (got != "") != c.failed {
			t.Errorf("%s: %q, want failed %v", c.name, got, c.failed)
		}
	}
}

func TestRequirementsRederiveFences(t *testing.T) {
	got := requirementsRederiveFences([]derive.Derivation{
		{Line: 2, Command: "a", Kind: derive.KindStale}, {Line: 4, Kind: derive.KindReproduced},
		{Line: 6, Command: "b", Kind: derive.KindRefused}, {Line: 8, Kind: derive.KindSuperseded},
		{Line: 10, Command: "c", Kind: derive.KindReadsStdin}, {Line: 12, Kind: derive.KindLineShift},
	})
	if want := []requirementsRederiveFence{{10, "c"}, {6, "b"}, {2, "a"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// A check with no verdict is never read as stale.
func TestRequirementsRederiveUnrun(t *testing.T) {
	for _, c := range []struct {
		name  string
		rep   derive.Report
		unrun bool
	}{
		{"reproduces", derive.Report{Outcome: derive.OutcomeReproduce}, false},
		{"stale", derive.Report{Outcome: derive.OutcomeStale, Failed: 1}, false},
		{"unrun", derive.Report{Outcome: derive.OutcomeUnrun, Unrun: 1}, true},
		{"unrun, named", derive.Report{Outcome: derive.OutcomeUnrun, Unrun: 1, Derivations: []derive.Derivation{{Line: 3, Kind: derive.KindUnrun}}}, true},
		{"the file could not be read", derive.Report{Outcome: derive.OutcomeUnrun, Refused: "x"}, true},
	} {
		if got := requirementsRederiveUnrun(c.rep); (got != "") != c.unrun {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
