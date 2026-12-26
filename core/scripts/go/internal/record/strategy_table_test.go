package record

import "testing"

// What is written is read back by the reader of the same package, and the bytes are fixed: the handoff check,
// the convergence rules and people read the same table.
func TestStrategyTableText(t *testing.T) {
	rows := []StrategyRow{{ID: "ST9-1.1-AC1", Case: "-"}, {ID: "ST9-1.1-AC2a", Case: "b", Kind: "test", ResolvesTo: "a_test.go::T"}}
	want := "| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n" +
		"| ST9-1.1-AC1 | - |  |  |\n| ST9-1.1-AC2a | b | test | a_test.go::T |\n"
	got := StrategyTableText(rows)
	if got != want {
		t.Fatalf("got\n%swant\n%s", got, want)
	}
	back := StrategyParse([]byte("## " + StrategyHeading + "\n\n" + got))
	if len(back.Rows) != len(rows) || back.Unclosed != 0 {
		t.Fatalf("read back as %+v", back)
	}
	for i, r := range back.Rows {
		r.Line = 0
		if r != rows[i] {
			t.Errorf("row %d reads back as %+v, was %+v", i, r, rows[i])
		}
	}
}
