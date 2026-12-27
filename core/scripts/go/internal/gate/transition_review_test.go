package gate

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestTransitionScan(t *testing.T) {
	if got := transitionForms("2-1.b-c"); !reflect.DeepEqual(got, []string{"2-1.b-c", "2.1.b-c", "2-1-b-c"}) {
		t.Errorf("forms %q", got)
	}
	if got := transitionForms("7"); !reflect.DeepEqual(got, []string{"7"}) {
		t.Errorf("forms %q", got)
	}
	r := func(index, more string) string { return index + "-code-review" + more + ".md" }
	for name, c := range map[string]struct {
		names []string
		forms []string
		index string
		pass  int
	}{
		"none":              {nil, nil, "1-1", 0},
		"another story":     {[]string{r("1-10", ""), r("11-1", "")}, nil, "1-1", 0},
		"the first pass":    {[]string{r("1-1", "")}, []string{"1-1"}, "1-1", 1},
		"by number":         {[]string{r("1-1", "-p9"), r("1-1", "-p10"), r("1-1", "")}, []string{"1-1"}, "1-1", 10},
		"names of no pass":  {[]string{r("1-1", "-p1"), r("1-1", "-p02"), r("1-1", "-p"), r("1-1", "-p2x"), "1-1-code-review-p3.txt"}, nil, "1-1", 0},
		"the dotted form":   {[]string{r("1.1", "-p3")}, []string{"1.1"}, "1.1", 3},
		"two forms":         {[]string{r("1.1", "-p3"), r("1-1", "")}, []string{"1-1", "1.1"}, "1-1", 1},
		"the QA's are none": {[]string{"1-1-qa-validation.md"}, nil, "1-1", 0},
	} {
		g, err := transitionScan("1-1", c.names)
		if err != nil || !reflect.DeepEqual(g, transitionGate1{Forms: c.forms, Index: c.index, Pass: c.pass}) {
			t.Errorf("%s: %+v %v", name, g, err)
		}
	}
	if _, err := transitionScan("1-1", []string{r("1-1", "-p99999999999999999999")}); err == nil {
		t.Error("a pass too large to read reads as none")
	}
	if _, err := transitionScan("1-1", []string{r("1-1", "-p9223372036854775807")}); err == nil {
		t.Error("a pass that has no next one was taken")
	}
	if g, err := transitionScan("1-1", []string{r("1-1", "-p9223372036854775806")}); err != nil || g.Pass != 9223372036854775806 {
		t.Errorf("the pass before it: %+v %v", g, err)
	}
}

func TestTransitionReviewedSha(t *testing.T) {
	const a, b = "abcdef0123456789abcdef0123456789abcdef01", "1111111111111111111111111111111111111111"
	for name, c := range map[string]struct{ text, sha, fault string }{
		"plain":                     {"reviewed-sha: " + a + "\n", a, ""},
		"no line end":               {"x\nreviewed-sha: " + a, a, ""},
		"backticked, CR":            {"reviewed-sha:  `" + a + "` \r\n", a, ""},
		"the same twice":            {"reviewed-sha: " + a + "\nreviewed-sha: `" + a + "`\n", a, ""},
		"two values":                {"reviewed-sha: " + a + "\nreviewed-sha: " + b + "\n", "", "2 distinct"},
		"one of them empty":         {"reviewed-sha: " + a + "\nreviewed-sha:\n", "", "2 distinct"},
		"none":                      {"text\n", "", "no column-0"},
		"indented":                  {" reviewed-sha: " + a + "\n", "", "no column-0"},
		"in a fence":                {"```\nreviewed-sha: " + a + "\n```\n", "", "no column-0"},
		"another in a fence":        {"reviewed-sha: " + a + "\n  ~~~x\nreviewed-sha: " + b + "\n~~~\n", a, ""},
		"after a fence":             {"```sh\n```\t\nreviewed-sha: " + a + "\n", a, ""},
		"a fence not closed":        {"reviewed-sha: " + a + "\n```\nreviewed-sha: " + b + "\n", "", "never closed"},
		"a fence that hides none":   {"reviewed-sha: " + a + "\n```\ntext\n", a, ""},
		"a word":                    {"reviewed-sha: HEAD\n", "", "not a hex"},
		"upper case":                {"reviewed-sha: ABCDEF0123\n", "", "not a hex"},
		"a sha and words":           {"reviewed-sha: abcdef0123 (final)\n", "", "not a hex"},
		"a no-break space":          {"reviewed-sha:\u00a0" + a + "\n", "", "not a hex"},
		"a byte that is no text":    {"reviewed-sha: abcdef0123\xff\n", "", "not a hex"},
		"a NUL":                     {"reviewed-sha: " + a + "\n\x00", "", "NUL"},
		"a flag":                    {"reviewed-sha: --all\n", "", "not a hex"},
		"the label in another case": {"Reviewed-sha: " + a + "\n", "", "no column-0"},
	} {
		sha, fault := transitionReviewedSha([]byte(c.text))
		if sha != c.sha || (fault == "") != (c.fault == "") || !strings.Contains(fault, c.fault) {
			t.Errorf("%s: %q %q", name, sha, fault)
		}
	}
}

func TestTransitionRecord(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"to the end":           {"# A\n## Dev Agent Record\na\nb", "a\nb\n"},
		"to the next of two":   {"## Dev Agent Record \na\n## B\nc\n", "a\n"},
		"to the next of one":   {"## Dev Agent Record\na\n#\tB\nc\n", "a\n"},
		"over one of three":    {"## Dev Agent Record\n### B\nc\n", "### B\nc\n"},
		"carriage returns":     {"## Dev Agent Record\r\na\r\n", "a\n"},
		"its own heading over": {"## Dev Agent Record\na\n## Dev Agent Record\nb\n", "a\nb\n"},
		"a longer heading":     {"## Dev Agent Records\na\n", ""},
		"of level three":       {"### Dev Agent Record\na\n", ""},
		"none":                 {"", ""},
	} {
		if got := transitionRecord([]byte(c.text), false); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	for s, want := range map[string]bool{"": true, " \t\r\n": true, "\u00a0\u3000\n": true, ".\n": false} {
		if transitionEmpty(s) != want {
			t.Errorf("%q", s)
		}
	}
}

// TestTransitionNoRecord: a record that either reading finds empty is none, and a file with a NUL or bytes that
// are not UTF-8 is no text, wherever they stand.
func TestTransitionNoRecord(t *testing.T) {
	const h = "## Dev Agent Record"
	for text, want := range map[string]bool{
		h + "\na\n": false, h + "\n\u00e9\n##\u00a0x\nb\n": false, h + "\n": true,
		h + "\n##\u00a0x\nb\n": true, h + "\n#\u3000x\nb\n": true, h + "\u00a0\na\n": true, h + "\n\u00a0\n": true,
	} {
		if transitionNoRecord(transitionRecords([]byte(text))) != want {
			t.Errorf("%q: not %v", text, want)
		}
	}
	for text, want := range map[string]bool{"\u00e9\n" + h + "\na\n": false, "": false, h + "\na\x00\n": true, "\x00" + h: true, "\xa0\n" + h: true, h + "\n\u00e9\xc3": true} {
		if transitionNoText([]byte(text)) != want {
			t.Errorf("%q: not %v", text, want)
		}
	}
	// What stands past a heading that one reading ends at is compared all the same.
	if transitionRecords([]byte(h+"\na\n##\u00a0x\nb\n")) == transitionRecords([]byte(h+"\na\n##\u00a0x\nc\n")) {
		t.Error("two records are one")
	}
}

func TestTransitionNamesStory(t *testing.T) {
	for l, want := range map[string]bool{
		"artifact: stories/a.md": true, "  artifact: 'x/a.md' \r": true, `artifact: "a.md"`: true, "artifact:a.md": true,
		"artifact:\u3000a.md": true, "artifact: a.md\u00a0": true, "\u00a0artifact: a.md": true, "artifact: a.md\x00": true, "artifact: a.md\x00b": true,
		"artifact: x\x00/a.md": true, "arti\x00fact: a.md": true, "artifact: x/a-md": true, "artifact: x/a/md": true, "artifact: a\u00e9md": true,
		"artifact: \u00e9a.md": false, "artifact: a.md\u00e9": false,
		"artifact: stories/ba.md": false, "artifact: a.md and more": false, "the artifact: a.md": false, "artifact: a.mdx": false, "": false,
	} {
		if got := transitionNamesStory([]byte("x\n"+l+"\ny\n"), "stories/a.md"); got != want {
			t.Errorf("%q: %v", l, got)
		}
	}
}

// TestTransitionNamesStoryByPattern: a name of the story is a pattern, and always itself.
func TestTransitionNamesStoryByPattern(t *testing.T) {
	for _, c := range []struct {
		story, value string
		want         bool
	}{{"1.2-x.md", "s/1-2-x.md", true}, {"1.2-x.md", "s/1-22-x.md", false}, {"a+b.md", "aab.md", true}, {"a+b.md", "a+b.md", true},
		{"a(b.md", "x/a(b.md", true}, {"a(b.md", "x/ab.md", false}} {
		if got := transitionNamesStory([]byte("artifact: "+c.value), "stories/"+c.story); got != c.want {
			t.Errorf("%s of %s: %v", c.value, c.story, got)
		}
	}
}

func TestTransitionNewer(t *testing.T) {
	aside := func(pass int, nonce string) record.GatePlanAside {
		return record.GatePlanAside{MergePlan: record.MergePlan{Pass: pass}, Nonce: nonce}
	}
	for name, c := range map[string]struct {
		a    record.GatePlanAside
		than transitionJudged
		want bool
	}{
		"over nothing":                    {aside(1, "a"), transitionJudged{}, true},
		"of the pass a plan stands at":    {aside(2, "z"), transitionJudged{Pass: 2, Nonce: "a"}, false},
		"past the plan":                   {aside(3, "a"), transitionJudged{Pass: 2, Nonce: "z"}, true},
		"before the plan":                 {aside(1, "z"), transitionJudged{Pass: 2}, false},
		"a later one of the same pass":    {aside(2, "b"), transitionJudged{Pass: 2, Nonce: "a", Aside: true}, true},
		"an earlier one of the same pass": {aside(2, "a"), transitionJudged{Pass: 2, Nonce: "b", Aside: true}, false},
	} {
		if transitionNewer(c.a, c.than) != c.want {
			t.Error(name)
		}
	}
	for want, j := range map[string]transitionJudged{"": {}, "2": {Pass: 1}, "3": {Pass: 3, Aside: true}} {
		if j.next() != want {
			t.Errorf("%+v: %q", j, j.next())
		}
	}
	if j := (transitionJudged{Pass: 1, Aside: true}); j.next() != "" {
		t.Error("the first pass, armed again, is named")
	}
}
