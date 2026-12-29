package update

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const (
	pullTestTop  = "### Decisions this pull took without asking\n\nEach row is a decision of the MODEL or of a SCRIPT. The update took the recommended option at once; a row says how to see or take the other one. Merging this PR approves them.\n\n"
	pullTestHead = "| kind | path | decider | verdict | evidence |\n|---|---|---|---|---|\n"
	pullTestNone = "\n### Reconcile region\n\nnone (no report at `_bmad-output/ai-dlc-update/reconcile-report.md`)\n"
)

func pullTestRender(t *testing.T, in pullBodyIn) string {
	t.Helper()
	got, err := pullBodyRender(in)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func pullTestDecisions(rows ...string) []byte {
	return []byte(ApplyDecisionHead + "\n" + strings.Join(rows, "\n") + "\n")
}

// pullTestRowOf is a decision whose table row is n bytes, and that row.
func pullTestRowOf(path string, n int) (line, row string) {
	// "| k | `path` | d | v | EEE |" with the evidence in up to three cells.
	cells := [3]string{}
	rest := n - len(fmt.Sprintf("|  | `%s` |  |  |  |", path))
	for i := range cells {
		cells[i] = strings.Repeat("e", min(rest, 400))
		rest -= len(cells[i])
	}
	if rest != 0 {
		panic("too long a row")
	}
	line = strings.Join([]string{cells[0], path, "g", "", cells[1], cells[2]}, "\t")
	if cells[0] == "" {
		panic("no kind")
	}
	return line, fmt.Sprintf("| %s | `%s` |  | %s | %s |", cells[0], path, cells[1], cells[2])
}

func TestPullBodyWithNothing(t *testing.T) {
	basetest.Beside(t)
	want := pullTestTop + "none\n" + pullTestNone
	for name, decisions := range map[string][]byte{"no file": nil, "empty file": {}, "the header alone": pullTestDecisions()} {
		if got := pullTestRender(t, pullBodyIn{Decisions: decisions}); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPullBodySections(t *testing.T) {
	basetest.Beside(t)
	got := pullTestRender(t, pullBodyIn{
		Decisions: pullTestDecisions("k|x\tp ç\tdg\tsc\tv\xff\te", "", "k|x\tp ç\tdg\tsc\tv\xff\te", "k\tq\tdg\tsc\tv\t"),
		Notes: []string{
			"NOTE\tderivation-info-a\tx", "NOTE\tderivation-info-a\ty", "NOTE\tderivation-info-b\tx",
			"NOTE\textension-retire\tp\tç | d", "NOTE\tfinish-unverified\t",
			"NOTE\tplain\ta", "NOTE\tplain\ta\tagain", "NOTE\tplain\tb", "NOTE\tretire\ta", "NOTE\tz\t", "NOTE\tz\tq",
		},
		DeliverNotes: []string{"NOTE deliver-staged-kept x", "second"},
	})
	want := pullTestTop + pullTestHead +
		"| k\\|x | `p ç` | sc | v\xff | e |\n" +
		"| k | `q` | sc | v |  |\n" +
		"\n### NOTE kinds of this pull's apply runs\n\nEach kind once, with its row count and paths; the rows themselves are in the pull's `apply.out` files under the consumer's git dir.\n\n" +
		"- `derivation-info-*`: 3 row(s) in 2 scopes: derivation-info-a (2), derivation-info-b (1)\n" +
		"- `plain`: 3 row(s); paths: a, b\n- `retire`: 1 row(s); paths: a\n- `z`: 2 row(s); paths: q\n" +
		"\n### NOTE rows relayed whole\n\nEach row below is one the update skill has the model act on or adjudicate by hand (for example a `derivation-unassessable` row, a derivation the validator refused); none is cut.\n\n" +
		"- NOTE extension-retire p ç | d\n- NOTE finish-unverified \n" +
		"\n### Deliver notes\n\n- NOTE deliver-staged-kept x\n- second\n" + pullTestNone
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}
}

func TestPullBodyDecisionsRefused(t *testing.T) {
	basetest.Beside(t)
	for name, text := range map[string]string{
		"no header": "k\tp\td\ts\tv\te\n", "a blank line alone": "\n", "five fields": ApplyDecisionHead + "\nk\tp\td\ts\tv\n",
		"a tab in a field": ApplyDecisionHead + "\nk\tp\td\ts\tv\te\tf\n", "NUL": ApplyDecisionHead + "\nk\tp\td\ts\tv\te\x00\n",
		"carriage returns": ApplyDecisionHead + "\r\nk\tp\td\ts\tv\te\r\n", "a second header": ApplyDecisionHead + "\n" + ApplyDecisionHead + "\n",
	} {
		if got, err := pullBodyRender(pullBodyIn{Decisions: []byte(text)}); err == nil || !strings.Contains(err.Error(), KeyDecisionsRel) {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
}

func TestPullCell(t *testing.T) {
	basetest.Beside(t)
	a := func(n int) string { return strings.Repeat("a", n) }
	for in, want := range map[string]string{
		a(400): a(400), a(401): a(400) + "…",
		a(398) + "é" + "b":          a(398) + "…", // a whole character that ends at the cut goes too
		a(399) + "é":                a(399) + "…",
		a(397) + "é" + "bb":         a(397) + "éb…",
		a(396) + "\U0001F600x":      a(396) + "…",
		a(400) + "é":                a(400) + "…",
		strings.Repeat("\x80", 401): "…",
	} {
		if got := pullCell(in); got != want {
			t.Errorf("%d bytes ending %q: %d bytes ending %q", len(in), in[len(in)-4:], len(got), got[max(0, len(got)-8):])
		}
	}
}

func TestPullTableBudget(t *testing.T) {
	basetest.Beside(t)
	l1, r1 := pullTestRowOf("a", 100)
	l2, r2 := pullTestRowOf("b", 100)
	l3, r3 := pullTestRowOf("c", 30)
	text := pullTestDecisions(l1, l2, l3)
	left := func(n int) string {
		return fmt.Sprintf("… %d more decision rows omitted — see `%s` in this PR's diff\n", n, KeyDecisionsRel)
	}
	for budget, want := range map[int]string{
		233: r1 + "\n" + r2 + "\n" + r3 + "\n",
		232: r1 + "\n" + r2 + "\n" + left(1),
		202: r1 + "\n" + r2 + "\n" + left(1),
		201: r1 + "\n" + left(2), // the third row would fit, and stays out
		101: r1 + "\n" + left(2),
		100: left(3),
		0:   left(3),
	} {
		if got, err := pullTable(text, budget); err != nil || got != want {
			t.Errorf("budget %d: %q %v", budget, got, err)
		}
	}
}

// What fills the table never pushes out what outranks it, wherever it stands in the file.
func TestPullTableOrder(t *testing.T) {
	basetest.Beside(t)
	row := func(kind, path, decider, verdict string) string {
		l, err := ApplyDecisionLine(ApplyDecision{Kind: kind, Path: path, Digest: "-", Decider: decider, Verdict: verdict, Evidence: "x"})
		must(t, err)
		return l
	}
	const many = 1400
	ranks := []func(path string) string{
		func(p string) string { return row(keyBlend, p, "model", "blend") },
		func(p string) string { return row(applyDropFamily, p, "script", applyKeptWord) },
		func(p string) string { return row("unseen-row", p, "script", "proceed") },
		func(p string) string { return row("pristine-delete", p, "script", "deleted") },
	}
	for fills := 1; fills < len(ranks); fills++ {
		var lines []string
		for i := range many {
			lines = append(lines, ranks[fills](fmt.Sprintf("f%04d", i)))
		}
		var want []string
		for i := range fills {
			lines = append(lines, ranks[fills-1-i](fmt.Sprintf("r%d", fills-1-i))) // the first of them last
			want = append(want, fmt.Sprintf("`r%d`", i))
		}
		lines = append(lines, row("pre-gate-repair", "owed", "script", "worklist"))
		lines = append(lines, row("override-drift", "own", "model", "kept as ours"))
		got, err := pullTable(pullTestDecisions(lines...), pullTableMax)
		must(t, err)
		for i, r := range append(append(want[:1:1], "`owed`", "`own`"), append(want[1:], "`f0000`")...) {
			if rows := strings.Split(got, "\n"); !strings.Contains(rows[i], r) {
				t.Errorf("rank %d fills it: row %d is %q, want %s", fills, i, rows[i], r)
			}
		}
		if left := fmt.Sprintf("… %d more decision rows omitted — see `%s`", many-strings.Count(got, "| `f"), KeyDecisionsRel); !strings.Contains(got, left) {
			t.Errorf("rank %d fills it: no line says %q: %q", fills, left, got[max(0, len(got)-200):])
		}
	}
}

// A kind relayed whole whose rows add n bytes, prefixes counted.
func pullTestWhole(n int) []string {
	const head = "NOTE\textension-retire\t"
	return []string{head + strings.Repeat("p", n-len(head)-3)}
}

func TestPullBodyTableBudget(t *testing.T) {
	basetest.Beside(t)
	// The table takes what the rows relayed whole leave of 56000 less 1500, and 30000 at most.
	for _, c := range []struct{ whole, budget int }{{0, 30000}, {24500, 30000}, {24501, 29999}, {38500, 16000}} {
		var lines []string
		var rows string
		used := 0
		for i := 0; used+1200 <= c.budget; i++ {
			l, r := pullTestRowOf(fmt.Sprintf("%03d", i), 999)
			lines, rows, used = append(lines, l), rows+r+"\n", used+1000
		}
		last := c.budget - used - 1 // between 199 and 1198
		fit, fitRow := pullTestRowOf("fit", last)
		for extra, want := range map[int]string{0: rows + fitRow + "\n", 1: rows + "… 1 more decision rows omitted"} {
			l, _ := pullTestRowOf("fit", last+extra)
			if extra == 0 {
				l = fit
			}
			in := pullBodyIn{Decisions: pullTestDecisions(append(append([]string{}, lines...), l)...)}
			if c.whole > 0 {
				in.Notes = pullTestWhole(c.whole)
			}
			if got := pullTestRender(t, in); !strings.Contains(got, pullTestHead+want) {
				t.Errorf("whole %d, extra %d: the table is not the one wanted", c.whole, extra)
			}
		}
	}
}

func TestPullBodyFull(t *testing.T) {
	basetest.Beside(t)
	if _, err := pullBodyRender(pullBodyIn{Notes: pullTestWhole(38500)}); err != nil {
		t.Errorf("38500: %v", err)
	}
	// The deliver notes count with the rows, each line's prefix with it.
	if _, err := pullBodyRender(pullBodyIn{Notes: pullTestWhole(38490), DeliverNotes: []string{"1234567"}}); err != nil {
		t.Errorf("38490 and 10: %v", err)
	}
	for name, in := range map[string]pullBodyIn{
		"rows":  {Notes: pullTestWhole(38501)},
		"notes": {Notes: pullTestWhole(38490), DeliverNotes: []string{"12345678"}},
	} {
		_, err := pullBodyRender(in)
		var full *pullBodyFull
		if !errors.As(err, &full) || full.Bytes != 38501 {
			t.Errorf("%s: %v", name, err)
			continue
		}
		want := "the NOTE rows this pull must relay whole (" + pullNoteFull + ") and the deliver notes are 38501 bytes with their list prefixes, over the 38500 the body can carry; nothing was dropped"
		if !strings.HasPrefix(full.Error(), want) {
			t.Errorf("%s", full.Error())
		}
	}
}

func TestPullNoteSplitBounds(t *testing.T) {
	basetest.Beside(t)
	p := func(c string, n int) string { return strings.Repeat(c, n) }
	// A kind's paths, two more for each: a path that does not fit is passed over, and a later one still goes in.
	for n, want := range map[int]string{
		198: p("a", 198) + ", " + p("b", 198),
		199: p("a", 199) + ", c +1 more",
	} {
		b := p("b", 198)
		lines := []string{"NOTE\tk\t" + p("a", n), "NOTE\tk\t" + b}
		if n == 199 {
			lines = append(lines, "NOTE\tk\tc")
		}
		_, got := pullNoteSplit(lines)
		if want := fmt.Sprintf("- `k`: %d row(s); paths: %s\n", len(lines), want); got != want {
			t.Errorf("paths %d: %q", n, got)
		}
	}
	// The scoped kinds' line stops at the first scope that does not fit in 400 bytes, prefix included.
	prefix := len("- `derivation-info-*`: 3 row(s) in 3 scopes: ")
	a := "derivation-info-a"
	for n, more := range map[int]string{400: " +1 more scopes", 401: " +2 more scopes"} {
		second := "derivation-info-b" + p("x", n-prefix-len(a+" (1), ")-len("derivation-info-b (1)"))
		_, got := pullNoteSplit([]string{"NOTE\t" + a + "\tp", "NOTE\t" + second + "\tp", "NOTE\tderivation-info-c\tp"})
		want := "- `derivation-info-*`: 3 row(s) in 3 scopes: " + a + " (1)"
		if n == 400 {
			want += ", " + second + " (1)"
		}
		if got != want+more+"\n" {
			t.Errorf("scopes %d: %q", n, got)
		}
	}
	// The kinds' section: 8000 bytes, then one line that counts the kinds and rows left, sticky.
	kindOf := func(name string, n int) string { // a kind whose line is n bytes
		return "NOTE\t" + name + p("k", n-len(name)-len("- ``: 1 row(s); paths: p")) + "\tp"
	}
	var lines []string
	for i := range 7 {
		lines = append(lines, kindOf(fmt.Sprintf("a%d", i), 999))
	}
	for n, want := range map[int]int{999: 8, 1000: 7} {
		all := append(append([]string{}, lines...), kindOf("b", n))
		if n == 1000 {
			all = append(all, "NOTE\tderivation-info-s\tp", "NOTE\tderivation-info-s\tq", "NOTE\tz\tp")
		}
		_, got := pullNoteSplit(all)
		tail := "… 3 more NOTE kinds (4 rows) — see the commit message and the apply.out files under the consumer git dir\n"
		if strings.Count(got, "- `") != want || strings.HasSuffix(got, tail) != (n == 1000) || (n == 999 && len(got) != 8000) {
			t.Errorf("kinds %d: %d lines, %d bytes, ending %q", n, strings.Count(got, "- `"), len(got), got[len(got)-120:])
		}
	}
}

func TestPullBodyRegions(t *testing.T) {
	basetest.Beside(t)
	region := func(body string) string {
		return "<!-- BEGIN GENERATED: reconcile-mechanical -->\n" + body + "\n<!-- END GENERATED: reconcile-mechanical -->\n"
	}
	now, first := region("now\ttab ç \xff|\r"), region("first")
	report := "# head\n" + now + "tail\n"
	at := func(in pullBodyIn) string {
		t.Helper()
		got := pullTestRender(t, in)
		return got[strings.Index(got, "\n### Reconcile region"):]
	}
	open := "\n### Reconcile region\n\n"
	dry := "\n### Dry-run region (first verified for this pull)\n\n"
	none := "none (no report at `" + ReportRel + "`)\n"
	for name, c := range map[string]struct {
		in   pullBodyIn
		want string
	}{
		"no report":             {pullBodyIn{}, open + none},
		"no report, a record":   {pullBodyIn{Approved: strings.TrimRight(first, "\n")}, open + none + dry + first},
		"no region":             {pullBodyIn{ReportFound: true, Report: []byte("prose\n")}, open + "none (the report carries no region)\n"},
		"no region, a record":   {pullBodyIn{ReportFound: true, Approved: "first"}, open + "none (the report carries no region)\n" + dry + "first\n"},
		"the region":            {pullBodyIn{ReportFound: true, Report: []byte(report)}, open + now},
		"the same record":       {pullBodyIn{ReportFound: true, Report: []byte(report), Approved: strings.TrimRight(now, "\n")}, open + now},
		"another record":        {pullBodyIn{ReportFound: true, Report: []byte(report), Approved: strings.TrimRight(first, "\n")}, open + now + dry + first},
		"no line end at report": {pullBodyIn{ReportFound: true, Report: []byte(strings.TrimSuffix(now, "\n"))}, open + now},
	} {
		if got := at(c.in); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	for name, in := range map[string]pullBodyIn{
		"report": {ReportFound: true, Report: []byte(region("a\x00"))},
		"record": {Approved: "a\x00"},
	} {
		if got, err := pullBodyRender(in); err == nil {
			t.Errorf("NUL in the %s: %q", name, got)
		}
	}
	// 59000 bytes of the part above and both regions; one more, and each region is one line.
	above := len(pullTestTop) + len("none\n")
	base := region("first")
	for n, omitted := range map[int]bool{59000: false, 59001: true} {
		big := region(strings.Repeat("r", n-above-len(base)-len(region(""))))
		got := at(pullBodyIn{ReportFound: true, Report: []byte(big), Approved: strings.TrimRight(base, "\n")})
		want := open + big + dry + base
		if omitted {
			want = fmt.Sprintf("%somitted (%d bytes): see `%s` in this PR's diff\n%somitted (%d bytes): see `%s` in this PR's diff\n",
				open, len(big), ReportRel, dry, len(base), ReportRel)
		}
		if got != want {
			t.Errorf("%d: omitted wanted %v, got %d bytes", n, omitted, len(got))
		}
	}
}

// A command the program prints is whole and runs from the project's root. The body itself names none.
func TestPullPRBodyNamesWholeCommands(t *testing.T) {
	basetest.Beside(t)
	const prefix = "scripts/ai-dlc/go/" + "ai-dlc-update pull " // in two pieces: the join test reads a command with half a verb here
	body := pullTestRender(t, pullBodyIn{
		Decisions: pullTestDecisions("k\tp\td\ts\tv\te"), Notes: []string{"NOTE\textension-retire\tp", "NOTE\tplain\tq"},
		DeliverNotes: []string{"x"}, ReportFound: true, Approved: "r",
	})
	if strings.Contains(body, "pull.sh") || strings.Count(body, "ai-dlc-update") != strings.Count(body, prefix) {
		t.Errorf("a command that does not run from the root: %q", body)
	}
}
