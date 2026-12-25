package record

import (
	"strings"
	"testing"
)

const ledgerDash = "\u2014"

// ledgerRow is one line of a written ledger with what the grammar must say about it.
type ledgerRow struct {
	line string
	want LedgerLine
}

func checkLedger(t *testing.T, label string, rows []ledgerRow) {
	t.Helper()
	var doc []string
	for _, r := range rows {
		doc = append(doc, r.line)
	}
	got := LedgerLines([]byte(strings.Join(doc, "\n") + "\n"))
	if len(got) != len(rows) {
		t.Fatalf("%s: %d lines read, %d written", label, len(got), len(rows))
	}
	for i, r := range rows {
		if got[i] != r.want {
			t.Errorf("%s: line %d %q:\n got %+v\nwant %+v", label, i+1, r.line, got[i], r.want)
		}
	}
}

func TestLedgerLinesShapes(t *testing.T) {
	h := func(id string, lv int) LedgerLine { return LedgerLine{Shape: "heading", ID: id, Level: lv} }
	b := func(id string) LedgerLine { return LedgerLine{Shape: "bullet", ID: id} }
	none := LedgerLine{}
	checkLedger(t, "headings and bullets", []ledgerRow{
		{"# Title", none},
		{"## BL-12 " + ledgerDash + " a title", h("BL-12", 2)},
		{"body text", none},
		{"- **BL-13 " + ledgerDash + " bullet entry**", b("BL-13")},
		{"- **a note with no id**", b("")},
		{"**PC-S1-A_B.C** " + ledgerDash + " bare bold", b("PC-S1-A_B.C")},
		{"**`PC-S1-X`**", b("`PC-S1-X")},
		{"**PC-S1-X** and more", none}, // near miss: bold id followed by neither a dash nor the end
		{"**XX-1**", none},             // near miss: not PC or BL
		{" - **indented**", none},      // near miss: not at column 0
		{"-**no space**", none},
		{"###### BL-14 deep", h("BL-14", 6)},
		{"####### seven marks", none}, // near miss: seven '#'
		{"##no space", none},
		{"##\ttab after marks", LedgerLine{Shape: "heading", Level: 2}},
	})
}

func TestLedgerLinesLevels(t *testing.T) {
	h := func(id string, lv int) LedgerLine { return LedgerLine{Shape: "heading", ID: id, Level: lv} }
	sub := func(lv int) LedgerLine { return LedgerLine{Subsection: true, Level: lv} }
	checkLedger(t, "the level rule", []ledgerRow{
		{"## PC-S1-A", h("PC-S1-A", 2)},
		{"### What runs", sub(3)}, // deeper and id-less: the entry above keeps it
		{"#### deeper still", sub(4)},
		{"### PC-S1-B nested", h("PC-S1-B", 3)}, // an id opens an entry at any level
		{"#### under B", sub(4)},
		{"### same level, no id", h("", 3)}, // same level: its own entry, and the tracked level clears
		{"#### under an id-less heading", h("", 4)},
		{"## PC-S1-C", h("PC-S1-C", 2)},
		{"## Section", h("", 2)}, // same level as the id-keyed entry: a section of its own
		{"### under the section", h("", 3)},
		{"## PC-S1-D", h("PC-S1-D", 2)},
		{"- **bullet clears the level**", LedgerLine{Shape: "bullet"}},
		{"### after a bullet", h("", 3)},
		{"## PC-S1-E", h("PC-S1-E", 2)},
		{"# A title ends the scope", LedgerLine{}},
		{"### after a title", h("", 3)},
	})
	checkLedger(t, "the relabel line", []ledgerRow{
		{"## A prose title", h("", 2)},
		{"`PC-S1-R` " + ledgerDash, LedgerLine{RelabelID: "PC-S1-R"}},
		{"### kept by the relabelled entry", sub(3)},
		{"`PC-S1-R` " + ledgerDash + " trailing words", LedgerLine{}}, // near miss: text after the dash
		{"`BL-7` " + ledgerDash, LedgerLine{}},                        // near miss: the relabel line is PC only
		{" `PC-S1-R` " + ledgerDash, LedgerLine{}},                    // near miss: not at column 0
	})
}

func TestLedgerLinesFences(t *testing.T) {
	in := LedgerLine{InFence: true}
	checkLedger(t, "a fence hides id-less entry lines and keeps body lines inside", []ledgerRow{
		{"## BL-1", LedgerLine{Shape: "heading", ID: "BL-1", Level: 2}},
		{"```sh", in},
		{"## not an entry", in},
		{"- **nor this**", in},
		{"verify: sh true", in},
		{"```", in},
		{"after", LedgerLine{}},
	})
	checkLedger(t, "a fenced id-keyed line breaks out, and the closer below it is consumed", []ledgerRow{
		{"```", in},
		{"## BL-2 quoted", LedgerLine{Shape: "heading", ID: "BL-2", Level: 2, FenceReset: true}},
		{"body", LedgerLine{}},
		{"```", LedgerLine{}}, // the stray closer: not an opener
		{"## Section", LedgerLine{Shape: "heading", Level: 2}},
		{"```", in}, // after an entry-shaped line the next delimiter opens
		{"- **BL-3 " + ledgerDash + " x**", LedgerLine{Shape: "bullet", ID: "BL-3", FenceReset: true}},
	})
	checkLedger(t, "which delimiter closes", []ledgerRow{
		{"````", in},
		{"```", in}, // shorter than the opener: still inside
		{"~~~~", in},
		{"````", in}, // closes
		{"~~~ info `tick`", in},
		{"```", in}, // the other character: still inside
		{"~~~ x", in},
		{"~~~", in},
		{"``` a `b`", LedgerLine{}}, // a backtick fence whose info holds a backtick is no fence
		{"  ```", in},               // indented opener
		{"\t```  ", in},             // indented closer with trailing blanks
		{"``", LedgerLine{}},        // two marks: no fence
	})
}

func TestLedgerSplit(t *testing.T) {
	for _, c := range []struct {
		doc  string
		want int
	}{{"", 0}, {"a", 1}, {"a\n", 1}, {"a\n\n", 2}, {"\n", 1}, {"a\r\nb", 2}} {
		if got := LedgerSplit([]byte(c.doc)); len(got) != c.want {
			t.Errorf("%q: %d lines, want %d", c.doc, len(got), c.want)
		}
	}
	if got := LedgerSplit([]byte("a\r\n")); got[0] != "a\r" {
		t.Errorf("a carriage return left its line: %q", got[0])
	}
}

func TestLedgerEntryID(t *testing.T) {
	for _, c := range []struct{ label, want string }{
		{"BL-12 " + ledgerDash + " t", "BL-12"},
		{"PC-S330-LEAKS-GIT_DIR-X rest", "PC-S330-LEAKS-GIT_DIR-X"},
		{"PC-S300-AT-0.242.0", "PC-S300-AT-0.242.0"},
		{"PC-S300-ENDS-WITH-DOT. more", "PC-S300-ENDS-WITH-DOT"},
		{"`PC-S1-A` x", "`PC-S1-A"},
		{"PC-", ""},
		{"PC-.", ""},
		{"see PC-S1-A", ""},     // anchored at the start
		{"pc-s1-a", ""},         // case is exact
		{"BL\u201312", ""},      // an en dash is not a hyphen
		{"BL-\u0661\u0662", ""}, // digits outside ASCII are not digits
		{"``PC-S1", ""},
	} {
		if got := LedgerEntryID(c.label); got != c.want {
			t.Errorf("%q: %q, want %q", c.label, got, c.want)
		}
	}
}

func TestLedgerBacklogLabel(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"## BL-12 " + ledgerDash + " t", "BL-12"},
		{"## BL-12abc", "BL-12"},
		{"## `BL-12`", ""}, // the backlog label takes no backtick
		{"## PC-S1-A", ""},
		{"## BL-x", ""},
		{"- **BL-902 " + ledgerDash + " title**", "BL-902"},
		{"- **BL-902** " + ledgerDash + " title", "BL-902"},
		{"- **BL-902**", "BL-902"},
		{"**BL-902**\t" + ledgerDash, "BL-902"},
		{"- **BL-632 is LANDED** and more", ""}, // a prose lead-in
		{"- **BL-632** - a hyphen", ""},         // near miss: a hyphen is not the dash
		{"- **BL-632**\u00a0" + ledgerDash, ""}, // near miss: a no-break space is not a blank
		{"- **`BL-081`'s receipt**", ""},
	} {
		if got := LedgerBacklogLabel(c.line); got != c.want {
			t.Errorf("%q: %q, want %q", c.line, got, c.want)
		}
	}
}

func TestLedgerEfficiencyTag(t *testing.T) {
	for _, c := range []struct {
		line string
		want bool
	}{
		{"**DEFECT (efficiency).** text", true},
		{"lead **DEFECT, efficiency.** text", true},
		{"**NOTE (efficiency).**", true},
		{"**DEFECT. [efficiency rank 12] more**", true},
		{"**DEFECT. [efficiency rank ] more**", false},
		{"**Lead hours and every efficiency outcome.**", false},
		{"**defect (efficiency).**", false},
		{"DEFECT (efficiency).", false},
		{"**DEFECT (efficiency)**", false},
		{"**DEFECT\u00a0(efficiency).**", false},
	} {
		if got := LedgerEfficiencyTag(c.line); got != c.want {
			t.Errorf("%q: %v, want %v", c.line, got, c.want)
		}
	}
}

func TestLedgerPathByte(t *testing.T) {
	const in = "AZaz09_./$-"
	for i := 0; i < 256; i++ {
		want := strings.IndexByte(in, byte(i)) >= 0 || (i >= 'A' && i <= 'Z') || (i >= 'a' && i <= 'z') || (i >= '0' && i <= '9')
		if got := LedgerPathByte(byte(i)); got != want {
			t.Errorf("byte %d: %v, want %v", i, got, want)
		}
	}
	if LedgerPathClass != "A-Za-z0-9_./$-" {
		t.Errorf("the class moved: %q", LedgerPathClass)
	}
}
