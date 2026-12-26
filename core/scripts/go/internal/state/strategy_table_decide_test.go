package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const (
	strategyHead   = "## Strategy Test IDs\n"
	strategyHeader = "| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n"
)

// What bind writes, against the bytes recorded once from the script it replaces: each `.in` is a story, its
// `.out` what the script left of it.
func TestStrategyBoundRecorded(t *testing.T) {
	ins, err := filepath.Glob(filepath.Join("testdata", "strategy_bind", "*.in"))
	if err != nil || len(ins) < 10 {
		t.Fatalf("%d recorded storie(s): %v", len(ins), err)
	}
	for _, in := range ins {
		data, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(strings.TrimSuffix(in, ".in") + ".out")
		if err != nil {
			t.Fatal(err)
		}
		got := strategyBind1(t, in, data)
		if string(got) != string(want) {
			t.Errorf("%s: got\n%s\nwant\n%s", in, got, want)
		}
		if again := strategyBind1(t, in, got); string(again) != string(got) {
			t.Errorf("%s: a second pass gives\n%s", in, again)
		}
	}
}

// strategyBind1 is a story after bind, sprint 9.
func strategyBind1(t *testing.T, path string, data []byte) []byte {
	t.Helper()
	stories, bad := strategyStories([]strategyFile{{path, data}})
	if len(stories) != 1 || len(bad) > 0 {
		t.Fatalf("%s: %d storie(s), %s", path, len(stories), strategyTexts(bad))
	}
	s := stories[0]
	if bad := append(strategyUnderived(s), strategyUnbound(path, s.Table)...); len(bad) > 0 {
		t.Fatal(strategyTexts(bad))
	}
	return strategyBound(data, s.Text, record.StrategyTableText(strategyDerive("9", s, nil)))
}

// A last line outside the section that has no line end does not get one.
func TestStrategyBoundKeepsAMissingLineEnd(t *testing.T) {
	data := strategyDoc("S9-1.1", strategyHead+strategyOneAC+"\nlast")
	got := string(strategyBind1(t, "s", data))
	if !strings.HasSuffix(got, "\nlast") {
		t.Errorf("got %q", got)
	}
	data = strategyDoc("S9-1.1", strategyOneAC+strings.TrimSuffix(strategyHead, "\n"))
	if got := string(strategyBind1(t, "s", data)); !strings.HasSuffix(got, "| - |  |  |\n") {
		t.Errorf("got %q", got)
	}
}

func TestStrategyUnbound(t *testing.T) {
	for _, k := range []struct{ name, body, want string }{
		{"empty section", strategyHead, ""},
		{"ids only", strategyHead + strategyHeader + "| ST9-1.1-AC1 | - |  |  |\n", ""},
		{"a short header and rule", strategyHead + "| Strategy id | Case |\n|---|---|\n| - | x |\n", ""},
		{"a filled row with dashes for its id", strategyHead + strategyHeader + "| - | - | test | y |\n", "the table has a filled Kind"},
		{"a resolution there", strategyHead + strategyHeader + "| --- | - | --- | y |\n", "the table has a filled Kind"},
		{"a filled row named as the header", strategyHead + strategyHeader + "| Strategy id | - | test |  |\n", "the table has a filled Kind"},
		{"a header with dashes under Kind", strategyHead + "| Strategy id | Case | --- | Resolves to |\n", "the table has a filled Kind"},
		{"a rule with the column's name", strategyHead + strategyHeader + "|---|---|Kind|---|\n", "the table has a filled Kind"},
		{"ids only, short rows", strategyHead + strategyHeader + "| ST9-1.1-AC1 | - |\n", ""},
		{"a filled Kind", strategyHead + strategyHeader + "| ST9-1.1-AC1 | - | test |  |\n", "s:4: REFUSED -- the table has a filled"},
		{"a filled Resolves to", strategyHead + strategyHeader + "| ST9-1.1-AC1 | - |  | x |\n", "s:4: REFUSED -- the table has a filled"},
		{"a cell holding a no-break space", strategyHead + strategyHeader + "| ST9-1.1-AC1 | - | \u00a0 |  |\n", "filled"},
		{"a fenced filled row", strategyHead + "```\n| x | - | test | y |\n```\n", ""},
		{"a filled row after the section", strategyHead + "## B\n| x | - | test | y |\n", ""},
		{"a rule with colons", strategyHead + "| Strategy id | Case | Kind | Resolves to |\n|:---|---|---|---|\n", "s:3: REFUSED -- the rule under"},
		{"an indented row", strategyHead + strategyHeader + "  | x | - |  |  |\n", "s:4: REFUSED -- a table row that does not begin"},
		{"no heading", "", "s:0: REFUSED -- no `## Strategy Test IDs` heading"},
		{"words after the heading", "## Strategy Test IDs (draft)\n", "no `## Strategy Test IDs` heading"},
		{"a level 3 heading", "#" + strategyHead, "no `## Strategy Test IDs` heading"},
		{"a carriage return", "## Strategy Test IDs\r\n", "no `## Strategy Test IDs` heading"},
		{"a fenced heading", "```\n" + strategyHead + "```\n", "no `## Strategy Test IDs` heading"},
		{"blanks after the heading", "## Strategy Test IDs \t\n", ""},
		{"two headings", strategyHead + "## B\n" + strategyHead, "s:3: REFUSED -- 2 `## Strategy Test IDs` headings"},
	} {
		text, _, why := strategyRead([]byte(k.body))
		if why != "" {
			t.Fatal(why)
		}
		got := strategyTexts(strategyUnbound("s", strategyReadTable(text)))
		if (k.want == "") != (got == "") || !strings.Contains(got, k.want) {
			t.Errorf("%s: got %q, want %q", k.name, got, k.want)
		}
	}
}

func TestStrategyPastAuthoring(t *testing.T) {
	row := func(cells string) string { return strategyHead + strategyHeader + cells + "\n" }
	for _, k := range []struct {
		name, body string
		want       bool
	}{
		{"filled", row("| x | - | test |  |"), true},
		{"filled, Resolves to alone", row("| x | - |  | y |"), true},
		{"empty", row("| x | - |  |  |"), false},
		{"fenced", strategyHead + "```\n| x | - | test | y |\n```\n", false},
		{"a rule with colons", row("|:---|:---|:---|:---|"), false},
		{"space alone", row("| x | - | \u00a0 | \u3000 |"), false},
		{"a carriage return alone", row("| x | - |  |\r"), false},
		{"indented", row(" | x | - | test | y |"), false},
		{"outside the section", "| x | - | test | y |\n", false},
	} {
		stories, bad := strategyStories([]strategyFile{{"a", strategyDoc("S9-1.1", k.body)}, {"b", strategyDoc("S9-1.2", "")}})
		if len(bad) > 0 {
			t.Fatal(strategyTexts(bad))
		}
		if got := strategyPastAuthoring(stories); got != k.want {
			t.Errorf("%s: %v, want %v", k.name, got, k.want)
		}
	}
}

func TestStrategyCompare(t *testing.T) {
	const a, b = "| ST9-1.1-AC1 | a | S9-1.1 |", "| ST9-1.1-AC1 | b | S9-1.1 |"
	want := []string{a, b}
	for _, k := range []struct{ name, doc, outcome, has string }{
		{"equal", a + "\n" + b + "\n", "match", "ok -- 2 mapping row(s) in d"},
		{"another order, among prose", "x\n" + b + "\ny\n" + a, "match", ""},
		{"one missing", a + "\n", "different", "\n< " + b},
		{"one more", a + "\n" + b + "\n| ST9-1.2-AC1 | - | S9-1.2 |\n", "different", "\n> | ST9-1.2-AC1"},
		{"one twice, apart", a + "\n" + b + "\n" + a + "\n", "different", "\n> " + a},
		{"another letter", a + "\n| ST9-1.1-AC1 | c | S9-1.1 |\n", "different", "\n< " + b + "\n> | ST9-1.1-AC1 | c"},
		{"another story", a + "\n| ST9-1.1-AC1 | b | S9-1.2 |\n", "different", "\n< " + b},
		{"a fenced example", a + "\n" + b + "\n```\n| ST9-9.9-AC1 | - | S9-9.9 |\n```\n", "match", ""},
		{"only fenced rows", "```\n" + a + "\n" + b + "\n```\n", "pending", "carries no mapping row"},
		{"none", "x\n", "pending", "PENDING -- d carries no mapping row"},
		{"empty", "", "pending", ""},
		{"another sprint's", "| ST8-1.1-AC1 | a | S8-1.1 |\n", "pending", ""},
		{"a row with a no-break space", a + "\n| ST9-1.1-AC1 |\u00a0b | S9-1.1 |\n", "different", "\n< " + b},
		{"a fence never closed", a + "\n" + b + "\n~~~\n", "refused", "d:3: REFUSED -- a fence opened at line 3"},
		{"a NUL", a + "\n" + b + "\x00\n", "refused", "d:2: REFUSED -- the line holds a NUL"},
	} {
		lines, outcome, bad := strategyCompare("9", strategyFile{"d", []byte(k.doc)}, want)
		if text := "\n" + strings.Join(append(lines, strategyTexts(bad)), "\n"); outcome != k.outcome || !strings.Contains(text, k.has) || (len(bad) > 0) != (outcome == "different" || outcome == "refused") {
			t.Errorf("%s: %s %q, want %s with %q", k.name, outcome, text, k.outcome, k.has)
		}
	}
}

func TestStrategyKindStory(t *testing.T) {
	era := base.EraToken + "\n"
	row := func(kind, res string) string {
		return strategyHead + era + strategyHeader + "| ST9-1.1-AC1 | a | " + kind + " | " + res + " |\n"
	}
	for _, k := range []struct {
		name, body      string
		author, handoff string // what is wrong at authoring and at handoff; "" passes, "-" is not judged
	}{
		{"test", row("test", "x"), "", ""},
		{"predicate", row("predicate", "x"), "", ""},
		{"deploy-time", row("deploy-time", "x"), "", ""},
		{"another word", row("unit", "x"), `Kind "unit" is not one of`, `Kind "unit" is not one of`},
		{"a capital", row("Test", "x"), "is not one of", "is not one of"},
		{"in backticks", row("`test`", "x"), "is not one of", "is not one of"},
		{"a no-break space beside it", row("\u00a0test", "x"), "is not one of", "is not one of"},
		{"an empty Kind", row("", "x"), "", "Kind or Resolves to is empty"},
		{"an empty Resolves to", row("test", ""), "", "Kind or Resolves to is empty"},
		{"a Resolves to of space alone", row("test", "\u00a0\u3000"), "", "Kind or Resolves to is empty"},
		{"cells that are not there", strategyHead + era + strategyHeader + "| ST9-1.1-AC1 | a |\n", "", "Kind or Resolves to is empty"},
		{"an indented row", strategyHead + era + strategyHeader + " | x | a | unit | y |\n", "is not one of", "is not one of"},
		{"a rule with colons", strategyHead + era + "|:---|:---|:---|:---|\n| x | a | test | y |\n", "is not one of", "is not one of"},
		{"no row", strategyHead + era + strategyHeader, "has no row", "has no row"},
		{"no era line", strategyHead + strategyHeader + "| x | a | unit |  |\n", "-", "-"},
		{"the era line inside a longer one", strategyHead + "<!-- " + base.EraToken + " -->\n| x | a | unit |  |\n", "-", "-"},
		{"the era line fenced", strategyHead + "```\n" + era + "```\n| x | a | unit |  |\n", "-", "-"},
		{"the era line outside the section", era + strategyHead + "| x | a | unit |  |\n", "-", "-"},
		{"a fenced row", row("test", "x") + "```\n| x | a | unit |  |\n```\n", "", ""},
		{"a fenced heading does not end it", row("test", "x") + "```\n## B\n```\n| x | a | unit | y |\n", "is not one of", "is not one of"},
		{"a row after the section", row("test", "x") + "## B\n| x | a | unit |  |\n", "", ""},
		{"two headings", row("test", "x") + "## B\n" + strategyHead, "2 `## Strategy Test IDs` headings", "2 `## Strategy Test IDs` headings"},
		{"two headings, no era line", strategyHead + strategyHead, "-", "-"},
		{"a fence never closed", row("test", "x") + "```\n", "a fence opened at line 6 is never closed", "a fence opened at line 6 is never closed"},
		{"the same with no era line", "x\n~~~\n", "a fence opened at line 2", "a fence opened at line 2"},
		{"a NUL", "x\x00\n", "line 1: the line holds a NUL", "line 1: the line holds a NUL"},
	} {
		for _, handoff := range []bool{false, true} {
			want := map[bool]string{false: k.author, true: k.handoff}[handoff]
			judged, bad := strategyKindStory("s.md", []byte(k.body), handoff)
			got := strings.Join(bad, "\n")
			switch {
			case want == "-":
				if judged || got != "" {
					t.Errorf("%s, handoff %v: judged %v, %q, want not judged", k.name, handoff, judged, got)
				}
			case !judged || (want == "") != (got == "") || !strings.Contains(got, want) || got != "" && !strings.HasPrefix(got, "s.md: "):
				t.Errorf("%s, handoff %v: judged %v, %q, want %q", k.name, handoff, judged, got, want)
			}
		}
	}
}

func TestStrategyVerdict(t *testing.T) {
	for _, k := range []struct {
		tally strategyTally
		want  string
	}{
		{strategyTally{Ran: 6}, "STRATEGY-SELF-CHECK: PASS (6 checks) pass 0"},
		{strategyTally{Ran: 5, NotRun: []string{"a"}}, "STRATEGY-SELF-CHECK: INCOMPLETE -- not run: a incomplete 1"},
		{strategyTally{Ran: 5, NotRun: []string{"a"}, Failed: []string{"b", "c"}}, "STRATEGY-SELF-CHECK: FAIL -- b c fail 1"},
		{strategyTally{}, "STRATEGY-SELF-CHECK: FAIL -- no check ran fail 1"},
	} {
		line, outcome, exit := k.tally.verdict()
		if got := fmt.Sprint(line, " ", outcome, " ", exit); got != k.want {
			t.Errorf("%+v: %q, want %q", k.tally, got, k.want)
		}
	}
}

func TestStrategyJudge(t *testing.T) {
	for _, k := range []struct {
		r    base.Result
		want strategyCalled
	}{
		{base.Result{}, strategyCalledOK},
		{base.Result{Status: "SKIP", Reason: "empty"}, strategyCalledOK},
		{base.Result{Status: "SKIP"}, strategyCalledNotRun},
		{base.Result{Status: "PASS", Reason: "x"}, strategyCalledNotRun},
		{base.Result{Exit: 1}, strategyCalledFailed},
		{base.Result{Exit: 1, Status: "SKIP", Reason: "x"}, strategyCalledNotRun},
		{base.Result{Exit: 2}, strategyCalledNotRun},
		{base.Result{Exit: 4}, strategyCalledNotRun},
		{base.Result{Exit: -1}, strategyCalledNotRun},
	} {
		if got := strategyJudge(k.r); got != k.want {
			t.Errorf("%+v: %v, want %v", k.r, got, k.want)
		}
	}
}

func TestStrategySeriesPass(t *testing.T) {
	for _, k := range []struct {
		names, prefix string
		want          bool
	}{
		{"a-p1.md b", "a-p", true}, {"b ba-p1", "a-p", false}, {"A-p1", "a-p", false},
		{".x", "", false}, {".x", ".", true}, {"x", "", true},
	} {
		if got := strategySeriesPass(strings.Split(k.names, " "), k.prefix); got != k.want {
			t.Errorf("%+v: %v", k, got)
		}
	}
	if strategySeriesPass(nil, "") {
		t.Error("an empty directory holds a pass")
	}
}

// A row is compared as often as it stands.
func TestStrategyDiffer(t *testing.T) {
	for _, k := range []struct{ want, have, diff string }{
		{"a b", "b a", ""}, {"a a", "a", "< a"}, {"a", "a a a", "> a,> a"}, {"a c", "b d", "< a,< c,> b,> d"}, {"a", "", "< a"},
	} {
		if got := strings.Join(strategyDiffer(strings.Fields(k.want), strings.Fields(k.have)), ","); got != k.diff {
			t.Errorf("%q against %q: %q, want %q", k.want, k.have, got, k.diff)
		}
	}
}
