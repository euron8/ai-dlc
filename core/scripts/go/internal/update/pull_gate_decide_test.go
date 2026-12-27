package update

import (
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullGateVerdict(t *testing.T) {
	basetest.Beside(t)
	rows := func(words ...string) []SelfupRow {
		var out []SelfupRow
		for _, w := range words {
			out = append(out, SelfupRow{Word: "SELF-UPDATE-" + w})
		}
		return out
	}
	for _, c := range []struct {
		outcome string
		rows    []SelfupRow
		word    string
		exit    int
	}{
		{SelfupOK, rows("OK"), "OK", 0},
		{SelfupOK, rows("OK", "CARRY", "SAFE-STOP"), "OK", 0},
		{SelfupOK, nil, "UNDECIDED", 2},
		{SelfupOK, rows("CARRY"), "UNDECIDED", 2},
		{SelfupOK, rows("OK", "DEFER"), "DEFER", 1},
		{SelfupOK, rows("OK", "UNDECIDED"), "UNDECIDED", 2},
		{SelfupDefer, nil, "DEFER", 1},
		{SelfupUndecided, rows("UNDECIDED", "DEFER"), "DEFER", 1},
		{SelfupUndecided, rows("OK"), "UNDECIDED", 2},
		{"", rows("OK"), "UNDECIDED", 2},
		{"something", rows("OK"), "UNDECIDED", 2},
	} {
		got := pullGateVerdict(SelfupAnswer{Outcome: c.outcome, Rows: c.rows})
		if got.Word != c.word || got.Exit != c.exit {
			t.Errorf("%q %v: %+v", c.outcome, c.rows, got)
		}
	}
}

func TestPullGateRows(t *testing.T) {
	basetest.Beside(t)
	got := pullGateRows([]SelfupRow{
		{"SELF-UPDATE-OK", "a", "b"}, {"SELF-UPDATE-CARRY", "p", "kept"}, {"SELF-UPDATE-SAFE-STOP", "s", "t"},
		{"SELF-UPDATE-UNDECIDED", "u", "two\nlines"}, {"SELF-UPDATE-DEFER", "d\te", "f"}, {"OTHER", "o", "o"},
	})
	want := []string{"SELF-UPDATE-CARRY\tp\tkept", "SELF-UPDATE-SAFE-STOP\ts\tt",
		"SELF-UPDATE-UNDECIDED\tu\t\"two\\nlines\"", "SELF-UPDATE-DEFER\t\"d\\te\"\tf"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}
