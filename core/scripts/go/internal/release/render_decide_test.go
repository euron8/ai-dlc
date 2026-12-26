package release

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestRenderInto(t *testing.T) {
	const h, e, region = "## H", "<!-- END -->", "## H\nnew\n<!-- END -->\n"
	for _, c := range []struct {
		name, in, want, problem string
		legacy                  bool
	}{
		{"replaced", "a\n## H\nold\n<!-- END -->\n\nb\n", "a\n" + region + "\nb\n", "", false},
		{"no empty line after", "## H\nold\n<!-- END -->\nb\n", region + "\nb\n", "", false},
		{"last in the file", "a\n## H\n<!-- END -->\n", "a\n" + region + "\n", "", false},
		{"legacy ends at the next section", "## H\nold\n### x\n## Next\n", region + "\n## Next\n", "", true},
		{"no marker", "## H\nold\n## Next\n", "", "no end marker", false},
		{"no heading", "a\n", "", "there is no heading", true},
		{"heading twice", "## H\n<!-- END -->\n## H\n", "", "stands twice", true},
		{"marker twice", "## H\n<!-- END -->\n<!-- END -->\n", "", "stands twice", false},
		{"marker first", "<!-- END -->\n## H\n", "", "before its heading", true},
	} {
		got, problem := renderInto(c.in, h, e, region, c.legacy)
		if got != c.want || (c.problem == "") != (problem == "") || !strings.Contains(problem, c.problem) {
			t.Errorf("%s: %q, %q", c.name, got, problem)
		}
		if problem == "" {
			if again, _ := renderInto(got, h, e, region, c.legacy); again != got {
				t.Errorf("%s: a second render changed the text: %q", c.name, again)
			}
		}
	}
}

func TestRenderDiffers(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"", "", 0}, {"a\nb\n", "a\nb\n", 0}, {"a\nb\n", "a\nc\n", 2}, {"a\n", "a\nb\n", 2}, {"a\r\n", "a\n", 1}} {
		if got := renderDiffers(c.a, c.b); got != c.want {
			t.Errorf("%q %q: %d", c.a, c.b, got)
		}
	}
}

func TestRepoRuleOrder(t *testing.T) {
	for id, want := range map[string]string{"I1": "1", "I82b": "82b", "I136": "136", "I": "-1", "I01": "-1", "I8d": "-1", "i8": "-1",
		"I8\u0661": "-1", "I8 ": "-1", "Ib": "-1", "I1234567": "-1"} {
		if n, s := repoRuleOrder(id); fmt.Sprintf("%d%s", n, s) != want {
			t.Errorf("%q: %d%s", id, n, s)
		}
	}
}

func TestRenderInvariantText(t *testing.T) {
	text, problems := renderInvariantText([]RepoRule{{"I82b", "c"}, {"I100", "d"}, {"I9", "a"}, {"I82", "b"}})
	if problems != nil || !strings.HasSuffix(text, "| I9 | a |\n| I82 | b |\n| I82b | c |\n| I100 | d |\n") {
		t.Errorf("%q %v", text, problems)
	}
	for _, bad := range [][]RepoRule{nil, {{"I1", "a"}, {"I1", "b"}}, {{"X1", "a"}}, {{"I1", " \t"}}, {{"I1", "a|b"}}, {{"I1", "a\nb"}}} {
		if text, problems := renderInvariantText(bad); text != "" || len(problems) == 0 {
			t.Errorf("%v: %q %v", bad, text, problems)
		}
	}
	if _, problems := renderInvariantText(RepoRules()); problems != nil {
		t.Error(problems)
	}
}

func TestRenderPathRegion(t *testing.T) {
	r, un := renderPathRegion([]string{"hooks", "scripts"})
	if un != nil || strings.Count(r, "| `core/") != 2 || !strings.Contains(r, "| `core/scripts/<x>` | `scripts/ai-dlc/<x>` |\n") {
		t.Errorf("%q %v", r, un)
	}
	if r, un := renderPathRegion([]string{"hooks", "nowhere"}); r != "" || !reflect.DeepEqual(un, []string{"nowhere"}) {
		t.Errorf("%q %v", r, un)
	}
	if r, _ := renderPathRegion(nil); r != "" {
		t.Errorf("%q", r)
	}
}

func TestRenderCutOf(t *testing.T) {
	for in, want := range map[string]int{"": renderDigestCut, "1": 1, "00020": 20} {
		if n, err := renderCutOf(in); n != want || err != nil {
			t.Errorf("%q: %d %v", in, n, err)
		}
	}
	for _, in := range []string{"0", "-1", " 5", "5 ", "5x", "\u0665", "99999999999999999999"} {
		if n, err := renderCutOf(in); err == nil {
			t.Errorf("%q: %d", in, n)
		}
	}
}

func TestRenderDigestStart(t *testing.T) {
	lines := []string{"## a", "xx", "## b", "yy"} // ends at bytes 5, 8, 13, 16
	for cut, want := range map[int]int{4: -1, 5: 0, 12: 0, 13: 2, 99: 2} {
		if got := renderDigestStart(lines, cut); got != want {
			t.Errorf("%d: %d", cut, got)
		}
	}
	if got := renderDigestStart([]string{"é", "## b"}, 7); got != -1 {
		t.Errorf("the cut counts bytes, not letters: %d", got)
	}
}

func TestRenderSelect(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"first paragraph only", "## a\n\none\ntwo\n\nthree", "## a|one|two"},
		{"announced list", "## a\nsee:\n\n- x\n  more\n\n- y\n\nplain", "## a|see:|- x|  more|- y"},
		{"numbered", "## a\nsee:\n\n1. x\n\n12. y\n\n12 z", "## a|see:|1. x|12. y"},
		{"indented goes on", "## a\nsee:\n\n- x\n\n  more\n\nno", "## a|see:|- x|  more"},
		{"space after the colon", "## a\nsee: \u00a0\n\n- x", "## a|see: \u00a0|- x"},
		{"heading ends an entry", "### a\n#### b\ntext\n##### deep\n# top", "### a / #### b|text|##### deep|# top"},
		{"a tab after the marks is no heading", "## a\nx\n\n##\tb\ny", "## a|x"},
		{"before the first heading", "x\n## a", "## a"},
	} {
		var got []string
		for _, e := range renderSelect(strings.Split(c.in, "\n")) {
			got = append(got, strings.Join(e, "|"))
		}
		if s := strings.Join(got, " / "); s != c.want {
			t.Errorf("%s: %q", c.name, s)
		}
	}
}

func TestRenderDigestRegion(t *testing.T) {
	skill := "# t\n\n## first\nbefore\n" + strings.Repeat("## s\nbody\n\n", renderDigestFloor-1)
	if r, p := renderDigestRegion(skill, 14); p != "" || strings.Count(r, "\n## ") != renderDigestFloor || !strings.HasSuffix(r, "body\n"+renderDigestEnd+"\n") {
		t.Errorf("%q %q", r, p)
	}
	for name, c := range map[string]struct {
		text string
		cut  int
	}{"too few": {strings.Repeat("## s\nbody\n\n", renderDigestFloor-1), 9}, "no section": {skill, 3},
		"dangling": {skill + "## s\nsee:\n", 14}, "empty": {"", 9}} {
		if r, p := renderDigestRegion(c.text, c.cut); r != "" || p == "" {
			t.Errorf("%s: %q %q", name, r, p)
		}
	}
}

func TestRenderExtractors(t *testing.T) {
	table := "| `early` | x |\n| Intensity | Trigger |\n|---|---|\n| `full` | a |\n| `carry-over` | b |\n| `Bad` | c |\n| `open | d |\n \t\n| `late` | e |\n"
	if got := renderIntensities(table); !reflect.DeepEqual(got, []string{"full", "carry-over"}) {
		t.Error(got)
	}
	verdicts := "A | B\n## Verdict\nsay (A | B)\n- C | D\nPASS_IT | FAIL\nX | Y\n"
	if got := repoVerdicts(verdicts); !reflect.DeepEqual(got, []string{"PASS_IT", "FAIL"}) {
		t.Error(got)
	}
	if got := repoVerdicts("## Verdict\nA | B | A\n"); !reflect.DeepEqual(got, []string{"A", "B"}) {
		t.Errorf("a word twice: %q", got)
	}
	if got := repoVerdicts("## Verdict\nPASS | PASS\nA | B\n"); got != nil {
		t.Errorf("one word alone: %q", got)
	}
	if got := repoClasses("Class: A | A\nClass: A | B\n"); got != nil {
		t.Errorf("one word alone: %q", got)
	}
	if got := repoVerdicts("PASS | FAIL\n"); got != nil {
		t.Error(got)
	}
	classes := "Class: ONE\n Class: A | B\nClass: a | b\nClass: E_X | F\n"
	if got := repoClasses(classes); !reflect.DeepEqual(got, []string{"E_X", "F"}) {
		t.Error(got)
	}
}

func TestRenderEnums(t *testing.T) {
	n, err := renderJSON(`{"z": {"enum": ["b", "a"]}, "f": [{"name": "n", "enum": [1, true]}, {"enum": ["q"]}], "enum": ["top"],
		"p": {"enum": {"type": "string"}, "7": {"enum": ["r"]}}}`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := renderEnums("s.json", n)
	want := []renderEnum{{"s.json", "?", []string{"top"}}, {"s.json", "z", []string{"b", "a"}},
		{"s.json", "n", []string{"1", "true"}}, {"s.json", "f", []string{"q"}}, {"s.json", "p", []string{"r"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v %v", got, err)
	}
	for _, bad := range []string{``, `{`, `{"a": 1, "a": 2}`, `{} {}`, `{"a": }`, `[1`} {
		if _, err := renderJSON(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	if _, err := renderJSON(`[{"a": 1}, {"a": 2}]`); err != nil {
		t.Errorf("a key in two objects is no repeat: %v", err)
	}
	for _, bad := range []string{`{"enum": [["x"]]}`, `{"name": 1, "enum": ["x"]}`} {
		n, _ := renderJSON(bad)
		if _, err := renderEnums("s", n); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
}

func TestRenderVocabularyText(t *testing.T) {
	rules := []RepoRule{{"I1", "x"}}
	enums := []renderEnum{{"s.json", "f", []string{"b", "a"}}}
	row := func(name, id string, m ...string) renderVocabRow {
		return renderVocabRow{V: repoVocabulary{Name: name, ID: id, Owner: "o"}, Members: m}
	}
	text, problems := renderVocabularyText([]renderVocabRow{row("v", "I1", "b", "a", "b")}, enums, rules)
	if problems != nil || !strings.Contains(text, "| v | `a` `b` | `o` | I1 | — |\n") || !strings.Contains(text, "| `s.json` | `f` | `b` `a` |\n") {
		t.Errorf("%q %v", text, problems)
	}
	for name, c := range map[string]struct {
		rows  []renderVocabRow
		enums []renderEnum
	}{
		"no row":       {nil, enums},
		"no enum":      {[]renderVocabRow{row("v", "I1", "a")}, nil},
		"no member":    {[]renderVocabRow{row("v", "I1")}, enums},
		"dead rule":    {[]renderVocabRow{row("v", "I2", "a")}, enums},
		"twice":        {[]renderVocabRow{row("v", "I1", "a"), row("v", "I1", "a")}, enums},
		"empty enum":   {[]renderVocabRow{row("v", "I1", "a")}, []renderEnum{{"s", "f", nil}}},
		"bar":          {[]renderVocabRow{row("v", "I1", "a|b")}, enums},
		"empty member": {[]renderVocabRow{row("v", "I1", "a")}, []renderEnum{{"s", "f", []string{""}}}},
	} {
		if text, problems := renderVocabularyText(c.rows, c.enums, rules); text != "" || len(problems) == 0 {
			t.Errorf("%s: %q %v", name, text, problems)
		}
	}
}
