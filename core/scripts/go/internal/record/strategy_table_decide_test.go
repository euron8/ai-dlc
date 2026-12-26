package record

import (
	"reflect"
	"strings"
	"testing"
)

func strategyStory(lines ...string) []byte { return []byte(strings.Join(lines, "\n") + "\n") }

// Must-not 19: a well-formed row is read cell by cell; an empty Case cell stays an empty cell.
func TestStrategyParseRows(t *testing.T) {
	got := StrategyParse(strategyStory(
		"# Story",
		"## Strategy Test IDs",
		"",
		"| Strategy id | Case | Kind | Resolves to |",
		"|---|:--|--:|:-:|",
		"| S-1 | happy | test | `tests/a_test.py::test_a` |",
		"| S-2 |  | manual | a | b |",
		"  | `S-3` | c | test | x.py::t |  ",
		"| S-4 | only | three |",
		"|",
		"not a row | S-9 | a | b | c |",
		"## Next",
		"| S-5 | after | test | y |",
	))
	want := []StrategyRow{
		{ID: "S-1", Case: "happy", Kind: "test", ResolvesTo: "tests/a_test.py::test_a", Line: 6},
		{ID: "S-2", Case: "", Kind: "manual", ResolvesTo: "a|b", Line: 7},
		{ID: "S-3", Case: "c", Kind: "test", ResolvesTo: "x.py::t", Line: 8},
		{ID: "S-4", Line: 9, Short: true},
		{ID: "", Line: 10, Short: true},
	}
	if !reflect.DeepEqual(got.Rows, want) || got.Unclosed != 0 {
		t.Errorf("rows:\n%+v\nwant\n%+v (unclosed %d)", got.Rows, want, got.Unclosed)
	}
	// A short row under a header with no `Resolves to` is not kept.
	short := StrategyParse(strategyStory("## Strategy Test IDs", "| Strategy id | Case |", "| S-1 | c |"))
	if len(short.Rows) != 0 {
		t.Errorf("short row kept: %+v", short.Rows)
	}
	if len(StrategyParse(nil).Rows) != 0 {
		t.Error("rows out of no text")
	}
}

// A zero byte is dropped before the table is read.
func TestStrategyParseZeroByte(t *testing.T) {
	got := StrategyParse(strategyStory("## Strategy Test IDs", "\x00| S-1 | c | test | r\x00s |"))
	if len(got.Rows) != 1 || got.Rows[0].ResolvesTo != "rs" {
		t.Errorf("%+v", got.Rows)
	}
}

// The heading: level 2, the exact text, alone or followed by a blank.
func TestStrategyLevel(t *testing.T) {
	for line, want := range map[string]int{
		"## Strategy Test IDs":        2,
		"##\tStrategy Test IDs (dev)": 2,
		"## Strategy Test IDs\r":      2,
		"### Strategy Test IDs":       3,
		"## Strategy Test IDsX":       0,
		"## Strategy Test IDs:":       0,
		"##Strategy Test IDs":         0,
		" ## Strategy Test IDs":       0,
		"## strategy test ids":        0,
		"## Strategy Test IDs\u00a0x": 0,
		"Strategy Test IDs":           0,
	} {
		if got := StrategyLevel(line, StrategyHeading); got != want {
			t.Errorf("%q: level %d, want %d", line, got, want)
		}
	}
	for _, head := range []string{"### Strategy Test IDs", "## Strategy Test IDsX", "# Strategy Test IDs"} {
		if rows := StrategyParse(strategyStory(head, "| S-1 | c | test | r |")).Rows; len(rows) != 0 {
			t.Errorf("%q opens the table: %+v", head, rows)
		}
	}
}

// Fences: a fenced heading, boundary or row is none; an unclosed fence is named by its opening line.
func TestStrategyParseFences(t *testing.T) {
	row := "| S-1 | c | test | r |"
	for _, c := range []struct {
		name     string
		lines    []string
		rows     int
		unclosed int
	}{
		{"fenced row", []string{"## Strategy Test IDs", "```", row, "```", row}, 1, 0},
		{"fenced heading", []string{"```", "## Strategy Test IDs", "```", row}, 0, 0},
		{"fenced boundary", []string{"## Strategy Test IDs", "~~~", "## Other", "~~~", row}, 1, 0},
		{"unclosed", []string{"## Strategy Test IDs", row, "text", "```go", row}, 1, 4},
		{"shorter closer does not close", []string{"## Strategy Test IDs", "````", "```", row}, 0, 2},
		{"longer closer closes", []string{"## Strategy Test IDs", "```", "`````", row}, 1, 0},
		{"other character does not close", []string{"## Strategy Test IDs", "```", "~~~", row}, 0, 2},
		{"closer with text does not close", []string{"## Strategy Test IDs", "```", "``` x", row}, 0, 2},
		{"closer with a carriage return does not close", []string{"## Strategy Test IDs", "```", "```\r", row}, 0, 2},
		{"indented fence", []string{"## Strategy Test IDs", " \t```", row, "  ```  ", row}, 1, 0},
		{"backtick info string holding a backtick is no fence", []string{"## Strategy Test IDs", "``` a`b", row}, 1, 0},
		{"tilde info string may hold anything", []string{"## Strategy Test IDs", "~~~ a`b", row, "~~~", row}, 1, 0},
		{"two backticks are no fence", []string{"## Strategy Test IDs", "``", row}, 1, 0},
	} {
		got := StrategyParse(strategyStory(c.lines...))
		if len(got.Rows) != c.rows || got.Unclosed != c.unclosed {
			t.Errorf("%s: %d rows, unclosed %d; want %d, %d", c.name, len(got.Rows), got.Unclosed, c.rows, c.unclosed)
		}
	}
}
