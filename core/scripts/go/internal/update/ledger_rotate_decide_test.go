package update

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// ledgerTestArchives stands in for the close grammar: CLOSED closes, **CLOSED also lets the entry leave.
func ledgerTestArchives(doc string) []ledgerArchives {
	lines := record.LedgerSplit([]byte(doc))
	out := make([]ledgerArchives, len(lines))
	for i, l := range lines {
		c, leaves := strings.Contains(l, "CLOSED"), strings.Contains(l, "**CLOSED")
		out[i] = ledgerArchives{ledgerCloses: ledgerCloses{Entry: c, Body: c}, EntryBare: strings.Contains(ledgerBare(l), "CLOSED"),
			EntryLeaves: leaves, BodyLeaves: leaves, WrappedTitleEnd: strings.Contains(l, "WRAPPED")}
	}
	return out
}

func TestLedgerRotate(t *testing.T) {
	basetest.Beside(t)
	const b = "## PC-S1-B\nopen\n"
	for _, c := range []struct {
		name, doc, leave string
		stuck, refused   int
	}{
		{"nothing closed", "# head\n" + b, "", 0, 0},
		{"empty", "", "", 0, 0},
		{"closed below", "# head\n## PC-S1-A\n**CLOSED**\n" + b, "## PC-S1-A\n**CLOSED**\n", 0, 0},
		{"closed in the title", "## PC-S1-A **CLOSED**\nx\n" + b, "## PC-S1-A **CLOSED**\nx\n", 0, 0},
		{"closed at the end of a wrapped title", "- **PC-S1-A x\nWRAPPED**\n" + b, "- **PC-S1-A x\nWRAPPED**\n", 0, 0},
		{"the last entry", b + "## PC-S1-A\n**CLOSED**\n", "## PC-S1-A\n**CLOSED**\n", 0, 0},
		{"carriage returns stay", "## PC-S1-A\r\n**CLOSED**\r\n" + b, "## PC-S1-A\r\n**CLOSED**\r\n", 0, 0},
		{"a close with no bold is stuck", "## PC-S1-A\nCLOSED\n" + b, "", 1, 0},
		{"a kept copy is stuck", "## PC-S1-A\nx " + ledgerRetained + "\n" + b, "", 1, 0},
		{"no line end at the end", "## PC-S1-A\n**CLOSED**\n## PC-S1-B\nopen", "", 0, 1},
		{"a note with a colon in a closed entry", "## PC-S1-A\n**CLOSED**\n- **Note:** x\n" + b, "", 0, 1},
		{"the same, indented", "## PC-S1-A\n**CLOSED**\n  - **Note:** x\n" + b, "## PC-S1-A\n**CLOSED**\n  - **Note:** x\n", 0, 0},
		{"a note that takes the receipt", "## PC-S1-A\n**CLOSED**\n- **Note** x\nverify: sh a\n", "", 0, 1},
		{"the same, closed in the title", "## PC-S1-A **CLOSED**\n- **Note** x\nverify: sh a\n", "", 0, 1},
		{"the receipt stands above the note", "## PC-S1-A\nverify: sh a\n**CLOSED**\n- **Note** x\nverify: sh b\n", "## PC-S1-A\nverify: sh a\n**CLOSED**\n", 0, 0},
		{"the note is closed itself", "## PC-S1-A\n**CLOSED**\n- **Old** CLOSED\nverify: sh a\n", "## PC-S1-A\n**CLOSED**\n", 1, 0},
		{"the note only quotes a close", "## PC-S1-A\n**CLOSED**\n- **Old** `CLOSED`\nverify: sh a\n", "", 0, 1},
		{"a note in an open entry", "## PC-S1-A\n- **Note:** x\nverify: sh a\n", "", 0, 0},
		{"a receipt below a subheading", "## PC-S1-A\n**CLOSED**\n### Part\nverify: sh a\n" + b, "", 0, 1},
		{"a receipt above the subheading", "## PC-S1-A\nverify: sh a\n**CLOSED**\n### Part\nx\n" + b, "## PC-S1-A\nverify: sh a\n**CLOSED**\n### Part\nx\n", 0, 0},
		{"the same subheading in an open entry", "## PC-S1-A\n### Part\nverify: sh a\n" + b, "", 0, 0},
	} {
		r := ledgerRotate([]byte(c.doc), ledgerTestArchives(c.doc))
		if string(r.Leave) != c.leave || len(r.Move.Stuck) != c.stuck || len(r.Refused) != c.refused {
			t.Errorf("%s: leave %q, stuck %v, refused %v", c.name, r.Leave, r.Move.Stuck, r.Refused)
		}
		if c.refused == 0 && (len(r.Keep)+len(r.Leave) != len(c.doc) || r.Move.KeptLines+r.Move.MoveLines != strings.Count(c.doc, "\n")) {
			t.Errorf("%s: %d bytes stay and %d leave, of %d", c.name, len(r.Keep), len(r.Leave), len(c.doc))
		}
		if (r.Move.Outcome == LedgerWouldMove) != (c.leave != "") {
			t.Errorf("%s: outcome %q", c.name, r.Move.Outcome)
		}
	}
}

func TestLedgerSwallows(t *testing.T) {
	basetest.Beside(t)
	const fence = "```"
	for _, c := range []struct{ name, doc, want string }{
		{"a note with a colon", "## PC-S1-A\n- **Note:** x\nverify: sh a\n", "Note:<PC-S1-A 0 true"},
		{"a note with a colon and no receipt", "## PC-S1-A\nverify: sh a\n- **Note:** x\n", "Note:<PC-S1-A 0 false"},
		{"a note that takes the only receipt", "## PC-S1-A\n- **Note** x\nverify: sh a\n", "Note<PC-S1-A 1 true"},
		{"the entry above has its own", "## PC-S1-A\nverify: sh a\n- **Note** x\nverify: sh b\n", ""},
		{"the entry above is closed", "## PC-S1-A\nCLOSED\n- **Note** x\nverify: sh b\n", ""},
		{"a bullet with an id", "## PC-S1-A\n- **PC-S1-B (x)** y\nverify: sh a\n", ""},
		{"an id line inside a fence", "## PC-S1-A\n" + fence + "\n## PC-S1-B\n", "PC-S1-B<PC-S1-A 2 false"},
		{"a fence open at the end", "## PC-S1-A\n" + fence + "\nx\n", "PC-S1-A< 3 false"},
		{"the same fence, closed", "## PC-S1-A\n" + fence + "\nx\n" + fence + "\n", ""},
	} {
		var got []string
		for _, s := range ledgerSwallows([]byte(c.doc), ledgerTestCloses(c.doc)) {
			got = append(got, fmt.Sprintf("%s<%s %d %v", s.Entry, s.Above, s.Kind, s.Captured))
		}
		if g := strings.Join(got, "|"); g != c.want {
			t.Errorf("%s: %q, want %q", c.name, g, c.want)
		}
	}
}

func TestLedgerMidLines(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, doc, want string }{
		{"in the middle of a line", "## PC-S1-A\nx\nsee verify: sh a\n", "PC-S1-A 3 sh"},
		{"behind a no-break space", "## PC-S1-A\n\u00a0verify: manual\n", "PC-S1-A 2 manual"},
		{"beside one on its own line", "## PC-S1-A\nsee verify: sh a\nverify: sh b\n", ""},
		{"in backticks", "## PC-S1-A\nsee `verify: sh a`\n", ""},
		{"in a comment", "## PC-S1-A\nsee <!-- verify: sh a -->\n", ""},
		{"in a quotation", "## PC-S1-A\n > see verify: sh a\n", ""},
		{"in a fence", "## PC-S1-A\n```\nsee verify: sh a\n```\n", ""},
		{"no verb of a receipt", "## PC-S1-A\nsee verify: shell\n", ""},
		{"in a closed entry", "## PC-S1-A\nsee verify: sh a\nCLOSED\n", ""},
	} {
		var got []string
		for _, m := range ledgerMidLines([]byte(c.doc), ledgerTestCloses(c.doc)) {
			got = append(got, fmt.Sprintf("%s %d %s", m.Entry, m.Line, m.Verb))
		}
		if g := strings.Join(got, "|"); g != c.want {
			t.Errorf("%s: %q, want %q", c.name, g, c.want)
		}
	}
}

// A prose bullet below a closed entry's own receipt may be a filing of its own: the entry leaves, the bullet stays.
func TestLedgerRotateProseBullet(t *testing.T) {
	basetest.Beside(t)
	const entry, bullet = "## PC-S1-A\nverify: manual\n**ADOPTED UPSTREAM (v1)**\n", "- **Evidence.** seen in run 4\n  and again\n"
	doc := []byte(entry + bullet)
	r := ledgerRotate(doc, ledgerGrammarSays(doc))
	if len(r.Refused) > 0 || len(r.Move.Moved) != 1 || string(r.Keep) != bullet {
		t.Errorf("refused %q, moved %v, kept %q", r.Refused, r.Move.Moved, r.Keep)
	}
}

// A closed entry that leaves must not change how what stays is read.
func TestLedgerRotateMerged(t *testing.T) {
	basetest.Beside(t)
	const closed = " **WITHDRAWN (x)**\n"
	for _, c := range []struct {
		name, doc string
		refused   bool
	}{
		{"a heading that set a deeper one apart leaves", "## PC-S1-A\nopen\n- **Old bullet.**" + closed + "### A separate filing\nverify: manual\n", true},
		{"a fence left open leaves", "## PC-S1-A" + closed + "```\ntext\n## PC-S1-B\n```\nopen\n\n## Prose entry\nverify: manual\n", true},
		{"a title that wraps, its close at the end, cut by a note", "- **PC-S1-A a title that\n  wraps**" + closed + "- **Note:** more\n", true},
		{"nothing is set apart", "## PC-S1-A" + closed + "## PC-S1-B\nopen\n", false},
	} {
		doc := []byte(c.doc)
		r := ledgerRotate(doc, ledgerGrammarSays(doc))
		if (len(r.Refused) > 0) != c.refused {
			t.Errorf("%s: refused %q, moved %v", c.name, r.Refused, r.Move.Moved)
		}
	}
}

// The refusal names the entry that would be lost in another, and its remedy lets the rotation go.
func TestLedgerRotateMergedRemedy(t *testing.T) {
	basetest.Beside(t)
	const head, title = "## PC-S1-A\nopen\n- **Old bullet.** **WITHDRAWN (x)**\n", "### A separate filing\nverify: manual\n"
	r := ledgerRotate([]byte(head+title), ledgerGrammarSays([]byte(head+title)))
	if len(r.Refused) != 1 || !strings.HasPrefix(r.Refused[0], "line 4: ") || !strings.Contains(r.Refused[0], `"A separate filing" would read as part of the entry "PC-S1-A" of line 1`) {
		t.Errorf("%q", r.Refused)
	}
	mended := []byte(head + strings.Replace(title, "A separate", "PC-S1-B a separate", 1))
	if r := ledgerRotate(mended, ledgerGrammarSays(mended)); len(r.Refused) > 0 || len(r.Move.Moved) != 1 {
		t.Errorf("mended: %q, moved %v", r.Refused, r.Move.Moved)
	}
}

// A second run after a stop between the two writes finds its block, also where the archive reads it as no entry.
func TestLedgerArchiveTwice(t *testing.T) {
	basetest.Beside(t)
	entry := "### Old prose filing **WITHDRAWN (x)**\ntext\n\n"
	once, n := ledgerArchiveAfter([]byte("# a\n\n## PC-S0-Z\n**WITHDRAWN**\n\n"), true, []string{entry})
	if n != 1 || strings.Count(string(once), entry) != 1 {
		t.Fatalf("%d %q", n, once)
	}
	const late, last = "## PC-S1-L\n**WITHDRAWN**\n", "## PC-S1-B\n**WITHDRAWN**\n"
	const older, crlf = "### Older prose filing **WITHDRAWN (x)**\ntext\n", "## PC-S1-L\r\n**WITHDRAWN**\r\n"
	const p, q = "### P filing **WITHDRAWN (x)**\ntext\n", "### Q filing **WITHDRAWN (x)**\ntext\n"
	const m, unheld = "### M filing **WITHDRAWN (x)**\ntext\n", "### N filing **WITHDRAWN (x)**\ntext\n"
	const tail = "## PC-S0-Z\n**WITHDRAWN**\n" + p + q + m
	both, _ := ledgerArchiveAfter([]byte("## PC-S0-Z\n**WITHDRAWN**\n"), true, []string{entry, last})
	for _, c := range []struct {
		name, archive string
		entries       []string
		add           string
	}{
		{"alone", string(once), []string{entry}, ""},
		{"before one that reads as an entry", string(both), []string{entry, last}, ""},
		{"with one closed since", string(both), []string{entry, late, last}, late},
		{"only as the end of a line", "## PC-S0-Z\nsee " + entry, []string{entry}, entry},
		// The copies differ by the empty lines at their ends alone.
		{"longer by an empty line, with one behind it", "## PC-S0-Z\n**WITHDRAWN**\n\n" + late + "\n" + last, []string{late + "\n\n"}, ""},
		{"shorter by an empty line, with one behind it", "## PC-S0-Z\n**WITHDRAWN**\n\n" + late + "\n\n" + last, []string{late + "\n"}, ""},
		{"longer by an empty line, at the end and read as no entry", string(once), []string{entry + "\n"}, ""},
		{"the last of two longer by an empty line, neither read as an entry", "## PC-S0-Z\n**WITHDRAWN**\n\n" + entry + older, []string{entry, older + "\n"}, ""},
		{"CRLF, with an empty line of LF behind it", "## PC-S0-Z\n**WITHDRAWN**\n" + crlf, []string{crlf + "\n"}, ""},
		{"CRLF, with an empty line of CRLF behind it", "## PC-S0-Z\n**WITHDRAWN**\n" + crlf, []string{crlf + "\r\n"}, ""},
		{"CRLF, at the end and read as no entry", "## PC-S0-Z\n**WITHDRAWN**\n\n### Old\r\ntext\r\n", []string{"### Old\r\ntext\r\n\r\n"}, ""},
		// The archive holds them in another order than the ledger, as after two writes of the ledger that failed.
		{"in another order, neither read as an entry", tail, []string{p, m, q}, ""},
		{"in another order, with one the archive does not hold", tail, []string{p, m, unheld, q}, unheld},
		// Near misses.
		{"one more line of text at the end", "## PC-S0-Z\n**WITHDRAWN**\n" + late, []string{late + "more\n"}, late + "more\n"},
		{"an empty line in the middle", "## PC-S0-Z\n**WITHDRAWN**\n## PC-S1-L\n\n**WITHDRAWN**\n", []string{late}, late},
		{"CRLF in one copy and LF in the other", "## PC-S0-Z\n**WITHDRAWN**\n" + crlf, []string{late}, late},
	} {
		if got, n := ledgerArchiveAfter([]byte(c.archive), true, c.entries); string(got) != c.archive+c.add || (n == 0) != (c.add == "") {
			t.Errorf("%s: %d %q", c.name, n, got)
		}
	}
}
