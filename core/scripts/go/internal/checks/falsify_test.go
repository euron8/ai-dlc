package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

const falsifyList = "intro\n\n" + falsifyTermsOpen + "\nexhaustive, comprehensive,\n  as needed , exhaustive\n" + falsifyTermsEnd + "\n\nafter\n"

func TestFalsifyTerms(t *testing.T) {
	terms, problem := FalsifyTerms(falsifyList)
	if problem != "" || strings.Join(terms, "|") != "as needed|comprehensive|exhaustive" {
		t.Errorf("terms %q problem %q", terms, problem)
	}
	if terms, _ := FalsifyTerms(strings.ReplaceAll(falsifyList, "\n", "\r\n")); strings.Join(terms, "|") != "as needed|comprehensive|exhaustive" {
		t.Errorf("with carriage returns: %q", terms)
	}
	for name, text := range map[string]string{
		"no sentinel":              "exhaustive\n",
		"no closing sentinel":      falsifyTermsOpen + "\nexhaustive\n",
		"no opening sentinel":      "exhaustive\n" + falsifyTermsEnd + "\n",
		"the sentinels swapped":    falsifyTermsEnd + "\nexhaustive\n" + falsifyTermsOpen + "\n",
		"two opening sentinels":    falsifyTermsOpen + "\n" + falsifyList,
		"two closing sentinels":    falsifyList + falsifyTermsEnd + "\n",
		"both on one line":         falsifyTermsOpen + " exhaustive " + falsifyTermsEnd + "\n",
		"an empty list":            falsifyTermsOpen + "\n" + falsifyTermsEnd + "\n",
		"a list of commas":         falsifyTermsOpen + "\n , ,\u00a0,\n" + falsifyTermsEnd + "\n",
		"a term that is a pattern": falsifyTermsOpen + "\nexhaustive, any.*thing\n" + falsifyTermsEnd + "\n",
		"a term outside ASCII":     falsifyTermsOpen + "\nexhaustive, compl\u00e8te\n" + falsifyTermsEnd + "\n",
		"another version":          strings.Replace(falsifyList, " v1 -->", " v2 -->", 1),
		"the sentinel in capitals": strings.Replace(falsifyList, "<!-- AC_UNBOUNDED_TERMS_END -->", "<!-- ac_unbounded_terms_end -->", 1),
	} {
		if terms, problem := FalsifyTerms(text); terms != nil || problem == "" {
			t.Errorf("%s: %q %q", name, terms, problem)
		}
	}
}

func TestFalsifyTermLine(t *testing.T) {
	cases := []struct {
		line string
		want bool
	}{
		{"an exhaustive search", true},
		{"exhaustive", true},
		{"An EXHAUSTIVE search", true},
		{"(exhaustive)", true},
		{"`exhaustive`.", true},
		{"non-exhaustive", true},
		{"\u00e9exhaustive\u00e9", true},
		{"\u2014exhaustive\u2014", true},
		{"EXHAU\u017fTIVE", true},
		{"exhaustive\u212a", true},
		{"exhaustively", false},
		{"inexhaustive", false},
		{"exhaustive_search", false},
		{"_exhaustive", false},
		{"exhaustive2", false},
		{"9exhaustive", false},
		{"exhaust ive", false},
		{"exhaustiveness and exhaustive", true},
		{"", false},
	}
	for _, c := range cases {
		if line, got := FalsifyTermLine([]string{"clean line", c.line, "exhaustive again"}[:2], "exhaustive"); got != c.want || got && line != c.line {
			t.Errorf("%q: %v %q", c.line, got, line)
		}
	}
	for line, want := range map[string]bool{"used as needed.": true, "As  Needed": false, "as\tneeded": false, "as\u00a0needed": false, "has needed": false, "as needed2": false} {
		if _, got := FalsifyTermLine([]string{line}, "as needed"); got != want {
			t.Errorf("%q: %v", line, got)
		}
	}
	if _, got := FalsifyTermLine([]string{"an exhaustive search"}, "Exhaustive"); !got {
		t.Error("a term listed with a capital is not found")
	}
	if s := falsifyExcerpt(strings.Repeat("\u00e9", 101)); s != strings.Repeat("\u00e9", 100) {
		t.Errorf("an excerpt of %d bytes", len(s))
	}
}

func TestFalsifySegment(t *testing.T) {
	seg := func(text string) ([]FalsifyBlock, bool, []int, int) {
		fenced, open := round.MergeReviewFenceLines([]byte(text))
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		b, trig, doubt := FalsifySegment(lines, fenced)
		return b, trig, doubt, open
	}
	show := func(bs []FalsifyBlock) string {
		var out []string
		for _, b := range bs {
			var f []int
			for n := b.Start; n <= b.End; n++ {
				if b.Fenced[n] {
					f = append(f, n)
				}
			}
			out = append(out, b.ID+" "+anchorNumbers([]int{b.Start, b.End})+" ["+anchorNumbers(f)+"]")
		}
		return strings.Join(out, "; ")
	}
	cases := []struct {
		name, text, blocks string
		trig               bool
		doubt              string
		open               int
	}{
		{"two blocks and a heading", "# S\n## Acceptance Criteria\n- **AC1 (UNIVERSAL).** a\n  more\n- **AC2 — title.** b\n## Notes\ntail\n", "AC1 3, 4 []; AC2 5, 5 []", true, "", 0},
		{"the last block runs to the end", "- **AC1 (x).** a\nb\nc\n", "AC1 1, 3 []", false, "", 0},
		{"header forms", "* **AC1: a**\n+ **AC2a - b**\n\t-\t**AC3\t(c)**\n-**AC10(d)**\n", "AC1 1, 1 []; AC2a 2, 2 []; AC3 3, 3 []; AC10 4, 4 []", false, "", 0},
		{"lines that are no header", "- **AC (x)**\n- **AC1ab (x)**\n- **AC1 x**\n- **ac1 (x)**\n- AC1 (x)\n- **AC1A (x)**\n- **AC1.** x\n", "", false, "", 0},
		{"a fenced header is body", "- **AC1 (x).** a\n```\n- **AC2 (x).** b\n## Heading\n```\nrest\n", "AC1 1, 6 [2, 3, 4, 5]", false, "", 0},
		{"a fence never closed", "- **AC1 (x).** a\n~~~\n- **AC2 (x).** b\n", "AC1 1, 3 [2, 3]", false, "", 2},
		{"a heading of seven signs closes nothing", "- **AC1 (x).** a\n####### deep\n#nospace\n###### six\nb\n", "AC1 1, 3 []", false, "", 0},
		{"a label and no block", "**Acceptance Criteria:**\n\n**Given** a\n**When** b\n", "", true, "", 0},
		{"a label in other letters", "## ACCEPTANCE  CRITERIA\n", "", true, "", 0},
		{"a label with a dotless letter", "## acceptance cr\u0131ter\u0131a\n", "", true, "", 0},
		{"a field with a count", "acceptance_criteria: 3\n", "", true, "", 0},
		{"a field with a zero", "acceptance_criteria: 0\n indented acceptance criteria\nthe acceptance criteria are below\n**Givens**\n", "", false, "", 0},
		{"a label inside a fence", "```\n## Acceptance Criteria\n```\n", "", false, "", 0},
		{"a wide blank before a header", "\u00a0- **AC1 (x).** a\n", "", false, "1", 0},
		{"a wide blank inside a header", "- **AC1\u2003(x).** a\n", "", false, "1", 0},
		{"a wide blank after a heading's signs", "- **AC1 (x).** a\n##\u00a0Notes\n", "AC1 1, 2 []", false, "2", 0},
		{"a wide blank that decides nothing", "- **AC1 (x).**\u00a0a\n## Notes\u00a0\n", "AC1 1, 1 []", false, "", 0},
	}
	for _, c := range cases {
		b, trig, doubt, open := seg(c.text)
		if show(b) != c.blocks || trig != c.trig || anchorNumbers(doubt) != c.doubt || open != c.open {
			t.Errorf("%s: %q trigger %v doubt %v open %d", c.name, show(b), trig, doubt, open)
		}
	}
}

func TestFalsifyKeysAndValues(t *testing.T) {
	keys := []struct {
		line, value string
		has, doubt  bool
	}{
		{"defers_to: CO-S1-X", "CO-S1-X", true, false},
		{"  \tdefers_to:CO-S1-X  ", "CO-S1-X  ", true, false},
		{"defers_to:", "", true, false},
		{"defers_to :x", "", false, false},
		{"- defers_to: x", "", false, false},
		{"Defers_to: x", "", false, false},
		{"defers_to_other: x", "", false, false},
		{"\u00a0defers_to: x", "", false, true},
		{"defers_to:\u00a0x", "\u00a0x", true, true},
		{"defers_to: x\u00a0", "x\u00a0", true, false},
		{"\u200bdefers_to: x", "", false, false},
	}
	for _, c := range keys {
		v, has, doubt := FalsifyKey(c.line, "defers_to")
		if v != c.value || has != c.has || doubt != c.doubt {
			t.Errorf("%q: %q %v %v", c.line, v, has, doubt)
		}
	}
	for in, want := range map[string]string{
		"2026-01-02T03:04:05Z # the close": "2026-01-02T03:04:05Z",
		"  x  ":                            "x",
		"\"x y\"":                          "x y",
		"'x'":                              "x",
		"`x`":                              "x",
		"\"x'":                             "\"x'",
		"\"":                               "\"",
		"\"\"x\"\"":                        "\"x\"",
		"x#y":                              "x#y",
		"x\t#y # z":                        "x",
		"# only":                           "# only",
		" # only":                          "",
		"'x' # c":                          "x",
		"x\u00a0# y":                       "x\u00a0# y",
		"":                                 "",
	} {
		if got := FalsifyClean(in); got != want {
			t.Errorf("clean %q: %q, want %q", in, got, want)
		}
	}
	for s, want := range map[string]bool{
		"CO-S1-X": true, "CO-S320-run-window.v2_x": true, "CO-S12--x": true, "CO-S12-.-x": true, "CO-S012-9": true,
		"CO-S12-": false, "CO-S12": false, "CO-S-x": false, "CO-Sx-y": false, "CO-S12-.x": false, "CO-S12-_": false,
		"CO-S12-x y": false, "CO-S12-x/y": false, "co-s12-x": false, "CO-12-x": false, "CO-S1a-x": false, "CO-S12-\u00e9": false,
		"CO-S\u0661-x": false, "later": false, "": false, "9-LATE": false,
	} {
		if FalsifyCarryOverOK(s) != want {
			t.Errorf("carry-over id %q", s)
		}
	}
	for _, c := range []struct {
		raw, sprint string // the bytes, and the sprint record read in them
		doubt       bool
	}{
		{"name: x\n sprint: 1\nsprint: x\nsprint:  12 \t# c\nsprint: 13\nsprint:\u00a014\n", "12", false},
		{"sprint: 012\r\n", "12", false}, {"", "", false}, {"sprint: 12a\nSprint: 12\n", "", false},
		{"sprint:\u00a0300\nsprint: 2\n", "2", true}, {"sprint: 300\u3000\nsprint: 2\n", "2", true},
		{"sprint: \u00a0300 # c\nsprint: 2\n", "2", true}, {"sprint:\u00a012\n", "", true}, {"name: x\rsprint: 12\n", "12", true},
		{"sprint:\u00a00\n", "", true}, {"sprint: 0000000000000000012\n", "12", true}, {"sprint: 1234567890123456789\n", "1234567890123456789", false},
		{"sprint:\u00a007\nsprint: 7\n", "7", true}, {"sprint:\u00a07\nsprint: 07\n", "7", true}, {"sprint:\u00a07\nname: x\rsprint: 7\n", "7", true},
		{"sprint:\u00a07\nsprint: 7\n", "7", false}, {"sprint:\f7\n", "", true}, {"sprint: 7\nsprint:\u00a08\n", "7", false},
	} {
		if got := FalsifySprintDoubt(c.raw, c.sprint); got != c.doubt {
			t.Errorf("%q read as sprint %q: doubt %v", c.raw, c.sprint, got)
		}
	}
	const at = "2026-01-02T03:04:05Z"
	for _, c := range []struct{ raw, value, want string }{ // value is what record reads, "two ways" for a refusal
		{"planned_close: " + at + " # x\n", at, at}, {"planned_close: \"" + at + "\" # x\n", at, at}, {"planned_close: '" + at + "'\r\n", at, at},
		{"a: b\nplanned_close: \"x\"\nplanned_close: later\n", "x", "x"},
		{"planned_close: \"" + at + "\n", at, `"` + at}, {"planned_close: '" + at + "\n", at, "'" + at},
		{"planned_close: \"" + at + "\" x\n", at, `"` + at + `" x`}, {"planned_close: \"" + at + "\"# x\n", at, `"` + at + `"# x`},
		{"planned_close: " + at + "\u00a0\n", at, at + "\u00a0"}, {"planned_close: \"\n", "", `"`},
		{"planned_close:\nplanned_close: " + at + "\n", at, "two ways"}, {"a: b\rplanned_close: " + at + "\n", at, "two ways"},
		{"planned_close: " + at + "\nplanned_close: x\n", at, at}, {"x: y\rplanned_close: \"\"\nplanned_close: " + at + "\n", "", "two ways"},
		{"planned_close: \r" + at + "\n", "", "two ways"}, {"planned_close:\nplanned_close: \"\"\n", "", ""},
		{"x: y\rplanned_close:\v\nplanned_close: " + at + "\n", "", "two ways"}, {"x: y\rplanned_close:\f\nplanned_close: " + at + "\n", "", "two ways"},
		{"planned_close:\v\nplanned_close: " + at + "\n", "", ""}, {"x: y\rplanned_close: \"\"\nplanned_close: soon\n", "", "two ways"},
		{"planned_close: " + at + "\rplanned_close: x\n", at, "two ways"},
		{" planned_close: x\n", "", ""}, {"planned_close: \"\"\n", "", ""}, {"", "", ""},
	} {
		got, two := FalsifyPlannedClose(c.raw, strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(c.raw), c.value)
		if two {
			got += "two ways"
		}
		if got != c.want {
			t.Errorf("%q read as %q: planned close %q, want %q", c.raw, c.value, got, c.want)
		}
	}
	ws := []FalsifyWindow{{NotBefore: "2026-01-02T00:00:00Z"}, {NotBefore: "2026-03-01T00:00:00Z", Deferred: true}, {NotBefore: "2026-02-01T00:00:00Z"}}
	if got := FalsifyEarliest(ws); got != "2026-02-01T00:00:00Z" {
		t.Errorf("earliest %q", got)
	}
	if got := FalsifyEarliest(ws[1:2]); got != "none" {
		t.Errorf("earliest of deferred windows %q", got)
	}
}

// falsifyWorld makes a tree with the term list and the sprint-status schema where its layout keeps them.
func falsifyWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, ctl := basetest.World(t, opts...)
	rel, ok := base.InLayout(w.Layout, falsifyLexiconDist)
	if !ok {
		t.Fatal("no place for the step file")
	}
	mutatePut(t, filepath.Join(w.Root, filepath.FromSlash(rel)), falsifyList, 0o644)
	falsifySchema(t, w)
	return w, ctl
}

func falsifyStory(lines ...string) string {
	return "# Story\n\n## Acceptance Criteria\n\n" + strings.Join(lines, "\n") + "\n\n## Notes\n\nan exhaustive note outside every block\n"
}

// falsifyRunOnce runs the verb on its own output buffers.
func falsifyRunOnce(w base.World, args ...string) (base.Result, string, string) {
	var out, errOut strings.Builder
	w.Stdout, w.Stderr = &out, &errOut
	res := Falsify(w, args)
	return res, out.String(), errOut.String()
}

func TestFalsifyVerb(t *testing.T) {
	const fence = "```"
	cases := []struct {
		name  string
		story string
		exit  int
		says  string // on standard output for exit 0, on standard error otherwise
	}{
		{"clean", falsifyStory("- **AC1 (UNIVERSAL).** The list EQUALS the three members a, b, c.", "- **AC2 — count.** Exactly 3 rows."), 0, "PASS (1 story file(s), 2 AC block(s), 3 term(s) loaded, 0 waiver(s))"},
		{"a term on the header line", falsifyStory("- **AC1 (x).** An exhaustive search."), 1, "FAIL: s.md AC1 states its predicate with 'exhaustive'"},
		{"a term on a later line", falsifyStory("- **AC1 (x).** A search", "  that is Comprehensive."), 1, "s.md AC1 states its predicate with 'comprehensive', which names no bounded set"},
		{"a term of two words", falsifyStory("- **AC1 (x).** ok", "- **AC2 (x).** retried as needed."), 1, "s.md AC2 states its predicate with 'as needed'"},
		{"a term inside a fence", falsifyStory("- **AC1 (x).** see", fence, "exhaustive", fence), 1, "s.md AC1 states its predicate with 'exhaustive'"},
		{"the excerpt is the line", falsifyStory("- **AC1 (x).** see", "  the exhaustive one"), 1, "Line:   the exhaustive one\n"},
		{"a waived term", falsifyStory("- **AC1 (x).** An exhaustive search.", "  falsifiability_waiver: the set is the vendor's"), 0, "  waiver  s.md AC1 'exhaustive' — the set is the vendor's\n"},
		{"a waiver counts", falsifyStory("- **AC1 (x).** An exhaustive search.", "  falsifiability_waiver: w"), 0, "1 waiver(s))"},
		{"a waiver with no value", falsifyStory("- **AC1 (x).** An exhaustive search.", "  falsifiability_waiver:  "), 1, "AC1 states its predicate"},
		{"a waiver inside a fence", falsifyStory("- **AC1 (x).** An exhaustive search.", fence, "falsifiability_waiver: w", fence), 1, "AC1 states its predicate"},
		{"a waiver in another block", falsifyStory("- **AC1 (x).** An exhaustive search.", "- **AC2 (x).** ok", "  falsifiability_waiver: w"), 1, "AC1 states its predicate"},
		{"a waiver under the next heading", "- **AC1 (x).** An exhaustive search.\n## Notes\nfalsifiability_waiver: w\n", 1, "AC1 states its predicate"},
		{"a waiver in a list item", falsifyStory("- **AC1 (x).** An exhaustive search.", "  - falsifiability_waiver: w"), 1, "AC1 states its predicate"},

		{"evidence that is there", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: `ev/run.log`"), 0, "PASS"},
		{"evidence with a text that is there", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/run.log:p99 = 12ms"), 0, "PASS"},
		{"evidence that is not there", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/none.log"), 1, "FAIL: s.md AC1 cites 'prior_evidence: ev/none.log' and that path is not on disk"},
		{"evidence below a file", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/run.log/x"), 1, "that path is not on disk"},
		{"evidence that names nothing", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ``"), 0, "PASS"},
		{"evidence with a text on a line that is not text", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/odd.log:p99 = 12ms"), 1, "is absent from"},
		{"evidence with a text on a line beside one that is not text", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/odd.log:p98 = 9ms"), 0, "PASS"},
		{"evidence that is a directory", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev"), 1, "that path is not on disk"},
		{"evidence with a text that is not there", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/run.log:p99 = 13ms"), 1, "but 'p99 = 13ms' is absent from"},
		{"evidence with a text in other letters", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/run.log:P99 = 12ms"), 1, "is absent from"},
		{"evidence cut at its last colon", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/run.log:a:b"), 1, "'prior_evidence: ev/run.log:a:b' and that path is not on disk"},
		{"two citations, the second not there", falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev/run.log", "  prior_evidence: ev/none.log"), 1, "ev/none.log"},
		{"evidence inside a fence is not read", falsifyStory("- **AC1 (x).** ok", fence, "prior_evidence: ev/none.log", fence), 0, "PASS"},

		{"a deferral that is no id", falsifyStory("- **AC1 (x).** ok", "  defers_to: next sprint"), 1, "REFUSED defers-to-malformed s.md AC1 — 'defers_to: next sprint'"},
		{"a deferral with no value", falsifyStory("- **AC1 (x).** ok", "  defers_to:"), 1, "REFUSED defers-to-malformed"},
		{"a deferral that is an id", falsifyStory("- **AC1 (x).** ok", "  defers_to: `CO-S9-LATE` # planned"), 0, "PASS"},
		{"a window that is no time", falsifyStory("- **AC1 (x).** ok", "  run_not_before: tomorrow"), 1, "REFUSED run-window-malformed s.md AC1 — 'run_not_before: tomorrow'"},
		{"a window with a month 13", falsifyStory("- **AC1 (x).** ok", "  run_not_before: 2026-13-01T00:00:00Z"), 1, "REFUSED run-window-malformed"},

		{"a fence never closed", falsifyStory("- **AC1 (x).** ok") + fence + "\n- **AC2 (x).** exhaustive\n", 1, "FAIL: s.md: a fence opened at line 10 is never closed"},
		{"criteria in another form", "## Acceptance Criteria\n\n**Given** a\n**When** b\n**Then** an exhaustive c\n", 2, "DISARMED — s.md presents acceptance criteria that are not in the mandated form"},
		{"a header that cannot be told", falsifyStory("\u00a0- **AC1 (x).** exhaustive"), 2, "DISARMED — s.md line(s) 5 cannot be told from an AC header or a heading"},
		{"a key that cannot be told", falsifyStory("- **AC1 (x).** exhaustive", "\u00a0falsifiability_waiver: w"), 2, "DISARMED — s.md line 6 cannot be told from a `falsifiability_waiver:` line"},
		{"a NUL byte", falsifyStory("- **AC1 (x).** ok\x00"), 2, "holds a NUL byte at line 5"},
		{"a byte that is not text", falsifyStory("- **AC1 (x).** ok \xff"), 2, "s.md is not UTF-8 text"},
		{"no criteria at all", "# Story\n\ntext with an exhaustive word\n", 0, "PASS (1 story file(s), 0 AC block(s), 3 term(s) loaded, 0 waiver(s))"},
	}
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := falsifyWorld(t, layout...) // one tree a layout: each row writes the whole of its files
		for _, c := range cases {
			mutatePut(t, filepath.Join(w.Root, "s.md"), c.story, 0o644)
			mutatePut(t, filepath.Join(w.Root, "ev", "run.log"), "warm\np99 = 12ms\n", 0o644)
			mutatePut(t, filepath.Join(w.Root, "ev", "odd.log"), "\xff p99 = 12ms\np98 = 9ms\n", 0o644)
			res, out, errOut := falsifyRunOnce(w, "s.md")
			text := out
			if c.exit != 0 {
				text = errOut
				if strings.Contains(out, "PASS") {
					t.Errorf("%s: a PASS line beside exit %d", c.name, res.Exit)
				}
			}
			if res.Exit != c.exit || res.Status != "" || !strings.Contains(text, c.says) {
				t.Errorf("%s: exit %d, want %d and %q in:\n%s\n%s", c.name, res.Exit, c.exit, c.says, out, errOut)
			}
		}
	}
}

func TestFalsifyWhereEvidenceIsLookedFor(t *testing.T) {
	// Where the caller stands first, then beside the story.
	w, _ := falsifyWorld(t, basetest.In("work"))
	story := filepath.Join(w.Root, "stories", "s.md")
	mutatePut(t, story, falsifyStory("- **AC1 (x).** ok", "  prior_evidence: run.log:here"), 0o644)
	mutatePut(t, filepath.Join(w.Root, "stories", "run.log"), "here\n", 0o644)
	if res, _, errOut := falsifyRunOnce(w, story); res.Exit != 0 {
		t.Errorf("beside the story: exit %d %q", res.Exit, errOut)
	}
	mutatePut(t, filepath.Join(w.Cwd, "run.log"), "other\n", 0o644)
	if res, _, errOut := falsifyRunOnce(w, story); res.Exit != 1 || !strings.Contains(errOut, "'here' is absent from "+w.Cwd+"/run.log") {
		t.Errorf("where the caller stands wins: exit %d %q", res.Exit, errOut)
	}
	// A story named from where the caller stands; the root is not where it is looked for.
	mutatePut(t, filepath.Join(w.Cwd, "mine.md"), falsifyStory("- **AC1 (x).** ok"), 0o644)
	if res, out, _ := falsifyRunOnce(w, "mine.md"); res.Exit != 0 || !strings.Contains(out, "  story files: mine.md\n") {
		t.Errorf("a story named from a subdirectory: exit %d %q", res.Exit, out)
	}
	if res, _, _ := falsifyRunOnce(w, "s.md"); res.Exit != 2 {
		t.Errorf("a story that is not where the caller stands: exit %d", res.Exit)
	}
}

func TestFalsifyCouldNotRun(t *testing.T) {
	good := falsifyStory("- **AC1 (x).** ok")
	for _, c := range []struct {
		name string
		args []string
		says string
	}{
		{"no argument", nil, "usage: check ac-falsifiability"},
		{"help", []string{"--help"}, "usage: check ac-falsifiability"},
		{"an unknown option", []string{"--lexicon-from", "x", "s.md"}, "unknown option --lexicon-from"},
		{"an empty story name", []string{""}, "usage: check ac-falsifiability"},
		{"a story that is not there", []string{"s.md", "none.md"}, "DISARMED — no such story file: none.md"},
		{"a story that is a directory", []string{"dir"}, "DISARMED — no such story file: dir"},
		{"--stories-dir with no value", []string{"--stories-dir"}, "--stories-dir needs a directory"},
		{"--stories-dir with an empty value", []string{"--stories-dir", "", "s.md"}, "--stories-dir needs a directory"},
		{"--stories-dir on a file", []string{"--stories-dir", "s.md"}, "is not a directory"},
		{"--stories-dir on nothing", []string{"--stories-dir", "none"}, "is not a directory"},
		{"--stories-dir with no story", []string{"--stories-dir", "dir", "s.md"}, "holds no *.md story file"},
		{"only --list-defers", []string{"--list-defers"}, "usage: check ac-falsifiability"},
	} {
		w, _ := falsifyWorld(t)
		mutatePut(t, filepath.Join(w.Root, "s.md"), good, 0o644)
		mutatePut(t, filepath.Join(w.Root, "dir", "notes.txt"), "x\n", 0o644)
		mutatePut(t, filepath.Join(w.Root, "dir", ".hidden.md"), good, 0o644)
		if err := os.MkdirAll(filepath.Join(w.Root, "dir", "sub.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		if res, out, errOut := falsifyRunOnce(w, c.args...); res.Exit != 2 || !strings.Contains(errOut, c.says) || strings.Contains(out, "PASS") || strings.Contains(out, "EARLIEST-CLOSE") {
			t.Errorf("%s: exit %d %q %q", c.name, res.Exit, errOut, out)
		}
	}
	// The term list: not there, empty, unreadable.
	for name, change := range map[string]func(p string){
		"not there":  func(p string) { os.Remove(p) },
		"empty":      func(p string) { os.WriteFile(p, nil, 0o644) },
		"no terms":   func(p string) { os.WriteFile(p, []byte(falsifyTermsOpen+"\n\n"+falsifyTermsEnd+"\n"), 0o644) },
		"unreadable": func(p string) { os.Chmod(p, 0o000) },
		"a directory": func(p string) {
			os.Remove(p)
			os.MkdirAll(p, 0o755)
		},
	} {
		if name == "unreadable" && os.Getuid() == 0 {
			continue
		}
		w, _ := falsifyWorld(t)
		rel, _ := base.InLayout(w.Layout, falsifyLexiconDist)
		change(filepath.Join(w.Root, filepath.FromSlash(rel)))
		mutatePut(t, filepath.Join(w.Root, "s.md"), falsifyStory("- **AC1 (x).** An exhaustive search."), 0o644)
		if res, out, errOut := falsifyRunOnce(w, "s.md"); res.Exit != 2 || !strings.Contains(errOut, "DISARMED") || out != "" {
			t.Errorf("the term list %s: exit %d %q %q", name, res.Exit, errOut, out)
		}
		// The listing reads no term list.
		if res, _, errOut := falsifyRunOnce(w, "--list-defers", "s.md"); res.Exit != 0 {
			t.Errorf("the listing with the term list %s: exit %d %q", name, res.Exit, errOut)
		}
	}
	if os.Getuid() != 0 {
		w, _ := falsifyWorld(t)
		mutatePut(t, filepath.Join(w.Root, "s.md"), good, 0o644)
		os.Chmod(filepath.Join(w.Root, "s.md"), 0o000)
		if res, _, _ := falsifyRunOnce(w, "s.md"); res.Exit != 2 {
			t.Errorf("an unreadable story: exit %d", res.Exit)
		}
		w, _ = falsifyWorld(t)
		mutatePut(t, filepath.Join(w.Root, "s.md"), falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev.log:text"), 0o644)
		mutatePut(t, filepath.Join(w.Root, "ev.log"), "text\n", 0o644)
		os.Chmod(filepath.Join(w.Root, "ev.log"), 0o000)
		if res, _, _ := falsifyRunOnce(w, "s.md"); res.Exit != 2 {
			t.Errorf("unreadable evidence: exit %d", res.Exit)
		}
		// Cited with no text to look for, it only has to be there.
		mutatePut(t, filepath.Join(w.Root, "s.md"), falsifyStory("- **AC1 (x).** ok", "  prior_evidence: ev.log"), 0o644)
		if res, _, errOut := falsifyRunOnce(w, "s.md"); res.Exit != 0 {
			t.Errorf("evidence that is there and is not read: exit %d\n%s", res.Exit, errOut)
		}
	}
}

func TestFalsifyListDefers(t *testing.T) {
	w, _ := basetest.World(t) // no term list in this tree
	story := filepath.Join(w.Root, "stories", "s.md")
	mutatePut(t, story, falsifyStory(
		"- **AC1 (x).** An exhaustive search.", "  defers_to: CO-S9-LATE # planned",
		"- **AC2 (x).** ok",
		"- **AC3 (x).** ok", "  defers_to: not an id", "  defers_to: CO-S9-SECOND",
		"- **AC4 (x).** ok", "```", "defers_to: CO-S9-FENCED", "```",
		"- **AC5 (x).** ok", "  defers_to:",
		"- **AC1 (x).** the id again", "  defers_to: \"CO-S9-AGAIN\"",
	), 0o644)
	res, out, errOut := falsifyRunOnce(w, "--list-defers", story)
	want := story + "\tAC1\tCO-S9-LATE\n" + story + "\tAC3\tnot an id\n" + story + "\tAC5\t\n" + story + "\tAC1\tCO-S9-AGAIN\n"
	if res.Exit != 0 || out != want || errOut != "" || res.Values["defer_ids"] != "AC1\nAC3\nAC5" {
		t.Errorf("exit %d values %q\n%s\n%s", res.Exit, res.Values, out, errOut)
	}
	// A value that would end the line is quoted, and a tab in one stays: the ids are asked for in Values.
	mutatePut(t, story, falsifyStory("- **AC1 (x).** ok", "  defers_to: la\x1bter", "- **AC2 (x).** ok", "  defers_to: la\tter"), 0o644)
	res, out, _ = falsifyRunOnce(w, "--list-defers", story)
	if want := story + "\tAC1\t\"la\\x1bter\"\n" + story + "\tAC2\tla\tter\n"; res.Exit != 0 || out != want || res.Values["defer_ids"] != "AC1\nAC2" {
		t.Errorf("an odd value: exit %d %q %q", res.Exit, out, res.Values)
	}
	// No criterion carries the key: an empty value that is there.
	mutatePut(t, story, falsifyStory("- **AC1 (x).** ok"), 0o644)
	res, out, _ = falsifyRunOnce(w, story, "--list-defers")
	if v, has := res.Values["defer_ids"]; res.Exit != 0 || out != "" || !has || v != "" {
		t.Errorf("no deferral: exit %d %q %q", res.Exit, out, res.Values)
	}
	// A fence never closed: Exit 1, what stands above it is listed.
	mutatePut(t, story, "- **AC1 (x).** ok\n  defers_to: CO-S9-A\n```\n- **AC2 (x).** ok\n  defers_to: CO-S9-B\n", 0o644)
	res, out, errOut = falsifyRunOnce(w, "--list-defers", story)
	if res.Exit != 1 || out != story+"\tAC1\tCO-S9-A\n" || !strings.Contains(errOut, "never closed") || res.Values["defer_ids"] != "AC1" {
		t.Errorf("a fence never closed: exit %d %q %q", res.Exit, out, errOut)
	}
	// Could not run.
	mutatePut(t, story, "**Acceptance Criteria:**\n**Given** x\n", 0o644)
	if res, _, _ := falsifyRunOnce(w, "--list-defers", story); res.Exit != 2 || res.Values != nil {
		t.Errorf("criteria in another form: exit %d %q", res.Exit, res.Values)
	}
	if res, _, _ := falsifyRunOnce(w, "--list-defers", story+".none"); res.Exit != 2 {
		t.Errorf("a story that is not there: exit %d", res.Exit)
	}
}

// falsifyStatus writes a sprint-status view.
func falsifyStatus(t *testing.T, w base.World, view, text string) {
	t.Helper()
	mutatePut(t, record.SprintViewPath(w.Root, view), text, 0o644)
}

func falsifyFloor(t *testing.T, w base.World, floor string) {
	t.Helper()
	if err := record.AdoptFileWrite(w, record.AdoptFile{Floor: floor, Sha: "abc1234", Rationale: "test"}); err != nil {
		t.Fatal(err)
	}
}

// falsifyGone is a disk on which one file goes between the first look at it and the next.
type falsifyGone struct {
	base.FS
	path string
}

func (f falsifyGone) Lstat(p string) (base.Info, error) {
	if p == f.path {
		return base.Info{}, os.ErrNotExist
	}
	return f.FS.Lstat(p)
}

func TestFalsifyRunWindow(t *testing.T) {
	const early, close, late = "2026-10-01T00:00:00Z", "2026-10-15T00:00:00Z", "2026-10-29T09:36:22Z"
	window := func(when string, more ...string) string {
		return falsifyStory(append([]string{"- **AC1 (x).** ok", "  run_not_before: " + when}, more...)...)
	}
	cases := []struct {
		name   string
		story  string
		floor  string // "" for no declaration, "bad" for a malformed one, or how one is odd
		status string // the implementation view; "" for none
		plan   string // the planning view; "" for none
		exit   int
		says   string
	}{
		{"inside the window", window(early), "5", "sprint: 7\nplanned_close: " + close + "\n", "", 0, "PASS"},
		{"equal to the close", window(close), "5", "sprint: 7\nplanned_close: " + close + "\n", "", 0, "PASS"},
		{"after the close", window(late), "5", "sprint: 7\nplanned_close: " + close + "\n", "", 1, "REFUSED run-window-after-close s.md AC1 — run_not_before " + late + " is later than planned_close " + close},
		{"after the close, deferred", window(late, "  defers_to: CO-S8-LATE"), "5", "sprint: 7\nplanned_close: " + close + "\n", "", 0, "PASS"},
		{"after the close, deferred to no id", window(late, "  defers_to: later"), "5", "sprint: 7\nplanned_close: " + close + "\n", "", 1, "REFUSED run-window-after-close"},
		{"at the floor", window(late), "7", "sprint: 7\nplanned_close: " + close + "\n", "", 1, "REFUSED run-window-after-close"},
		{"below the floor", window(late), "8", "sprint: 7\nplanned_close: " + close + "\n", "", 0, "SKIP RUN-WINDOW (below floor) s7 — clause (c) not judged\n"},
		{"no floor declared", window(late), "", "sprint: 7\nplanned_close: " + close + "\n", "", 0, "SKIP RUN-WINDOW (floor undeclared) s7"},
		{"a malformed floor", window(late), "bad", "sprint: 7\nplanned_close: " + close + "\n", "", 0, "SKIP RUN-WINDOW (floor malformed) s7"},
		{"a floor with a wide blank after it", window(late), "wide", "sprint: 7\nplanned_close: " + close + "\n", "", 2, "whether the floor is in force for sprint 7 cannot be told"},
		{"a declaration that is not text", window(late), "no text", "sprint: 7\nplanned_close: " + close + "\n", "", 2, "whether the floor is in force for sprint 7 cannot be told"},
		{"a declaration with a NUL byte", window(late), "nul", "sprint: 7\nplanned_close: " + close + "\n", "", 2, "whether the floor is in force for sprint 7 cannot be told"},
		{"no planned close", window(early), "5", "sprint: 7\n", "", 1, "REFUSED planned-close-missing s.md — AC1 carries run_not_before: " + early + " and no sprint-status file carries planned_close for s7"},
		{"an empty planned close", window(early), "5", "sprint: 7\nplanned_close: \"\"\n", "", 1, "REFUSED planned-close-missing"},
		{"no planned close below the floor", window(early), "8", "sprint: 7\n", "", 0, "SKIP RUN-WINDOW (below floor)"},
		{"a planned close that is no time", window(early), "5", "sprint: 7\nplanned_close: mid October\n", "", 1, "REFUSED planned-close-malformed — 'planned_close: mid October'"},
		{"the planned close in the planning view", window(late), "5", "sprint: 7\n", "sprint: 9\nplanned_close: " + close + "\n", 1, "REFUSED run-window-after-close"},
		{"the sprint from the first view that is there", window(late), "8", "", "sprint: 7\nplanned_close: " + close + "\n", 0, "SKIP RUN-WINDOW (below floor) s7"},
		{"no sprint-status file", window(early), "5", "", "", 2, "DISARMED — an AC carries run_not_before and no sprint-status file exists"},
		{"no sprint line", window(early), "5", "name: x\nplanned_close: " + close + "\n", "sprint: 7\n", 2, "has no top-level integer 'sprint:' line"},
		{"a sprint of too many digits", window(early), "5", "sprint: 1234567890123456789\n", "", 2, "is no sprint number"},
		{"a sprint line with a wide blank above another", window(late), "300", "sprint:\u00a0300\nsprint: 2\nplanned_close: " + close + "\n", "", 2, "which sprint this is cannot be told"},
		{"a planned close in quotes, a comment after it", window(early), "5", "sprint: 7\nplanned_close: \"" + close + "\" # c\n", "", 0, "PASS"},
		{"a planned close with a tab before its comment", window(early), "5", "sprint: 7\nplanned_close: " + close + "\t# c\n", "", 0, "PASS"},
		{"a planned close with a quote nothing closes", window(early), "5", "sprint: 7\nplanned_close: \"" + close + "\n", "", 1, "REFUSED planned-close-malformed"},
		{"a planned close with text after its quote", window(early), "5", "sprint: 7\nplanned_close: \"" + close + "\" x\n", "", 1, "REFUSED planned-close-malformed"},
		{"record's close above another, a lone carriage return before it", window(close), "5", "sprint: 7\nname: x\rplanned_close: " + early + "\nplanned_close: " + late + "\n", "", 1, "REFUSED planned-close-two-ways"},
		{"an empty planned close above record's, another in the planning view", window(close), "5", "sprint: 7\nplanned_close:\nplanned_close: " + early + "\n", "sprint: 7\nplanned_close: " + late + "\n", 1, "REFUSED planned-close-two-ways"},
		{"a close record does not read, above an empty one", window(close), "5", "sprint: 7\nx: y\rplanned_close: \"\"\nplanned_close: " + late + "\n", "", 1, "REFUSED planned-close-two-ways"},
		{"a close record does not read, behind a lone carriage return", window(close), "5", "sprint: 7\nplanned_close: \r" + late + "\n", "", 1, "REFUSED planned-close-two-ways"},
		{"two ways in the planning view, the first one silent", window(close), "5", "sprint: 7\n", "sprint: 7\nplanned_close:\nplanned_close: " + late + "\n", 1, "REFUSED planned-close-two-ways"},
		{"an empty planned close above another", window(early), "5", "sprint: 7\nplanned_close:\nplanned_close: " + close + "\n", "", 1, "REFUSED planned-close-two-ways"},
		{"a vertical tab behind a lone carriage return, above the filled line", window(close), "5", "sprint: 7\nx: y\rplanned_close:\v\nplanned_close: " + late + "\n", "", 1, "REFUSED planned-close-two-ways"},
		{"a first line of a vertical tab alone, the next view's close", window(close), "5", "sprint: 7\nplanned_close:\v\nplanned_close: " + early + "\n", "sprint: 7\nplanned_close: " + late + "\n", 0, "PASS"},
		{"a view with line ends of two bytes", window(early), "5", "sprint: 7\r\nplanned_close: " + close + "\r\n", "", 0, "PASS"},
		{"a sprint behind a lone carriage return", window(early), "5", "name: x\rsprint: 7\nplanned_close: " + close + "\n", "", 2, "which sprint this is cannot be told"},
		{"a sprint line with a wide blank above the same number", window(early), "5", "sprint:\u00a007\nsprint: 7\nplanned_close: " + close + "\n", "", 2, "which sprint this is cannot be told"},
		{"a sprint with a wide blank, the same one behind a lone carriage return", window(early), "5", "sprint:\u00a07\nname: x\rsprint: 7\nplanned_close: " + close + "\n", "", 2, "which sprint this is cannot be told"},
		{"a second view whose sprint is too large to hold", window(early), "5", "sprint: 7\nplanned_close: " + close + "\n", "sprint: 99999999999999999999\n", 2, "too large to read"},
		{"a view that is not text", window(early), "5", "sprint: 7\nplanned_close: " + close + "\nx: \xff\n", "", 2, "it is not UTF-8 text"},
		{"a view with a NUL byte", window(early), "5", "sprint: 7\nplanned_close: " + close + "\nx: \x00\n", "", 2, "DISARMED — VIEW could not be read: it holds a NUL byte at line 3\n"},
		{"a second view that is not text", window(early), "5", "sprint: 7\nplanned_close: " + close + "\n", "\xff", 2, "it is not UTF-8 text"},
		{"no window, no status file", falsifyStory("- **AC1 (x).** ok"), "5", "", "", 0, "PASS"},
		{"a malformed window is not compared", window("soon"), "5", "", "", 1, "REFUSED run-window-malformed"},
	}
	for _, c := range cases {
		w, _ := falsifyWorld(t)
		mutatePut(t, filepath.Join(w.Root, "s.md"), c.story, 0o644)
		switch c.floor {
		case "":
		case "bad":
			falsifyFloor(t, w, "5")
			mutatePut(t, record.AdoptFilePath(w), "not a declaration\n", 0o644)
		case "wide", "no text", "nul":
			falsifyFloor(t, w, "5")
			p := record.AdoptFilePath(w)
			mutatePut(t, p, strings.Replace(mutateRead(t, p), "sprint: 5\n", "sprint: 5"+map[string]string{"wide": "\u00a0", "no text": "\nx: \xff", "nul": "\nx: \x00"}[c.floor]+"\n", 1), 0o644)
		default:
			falsifyFloor(t, w, c.floor)
		}
		if c.status != "" {
			falsifyStatus(t, w, record.SprintImplementation, c.status)
		}
		if c.plan != "" {
			falsifyStatus(t, w, record.SprintPlanning, c.plan)
		}
		res, out, errOut := falsifyRunOnce(w, "s.md")
		text := out
		if c.exit != 0 {
			text = errOut
		}
		says := strings.ReplaceAll(c.says, "VIEW", record.SprintViewPath(w.Root, record.SprintImplementation))
		if res.Exit != c.exit || !strings.Contains(text, says) || (c.exit != 0) == strings.Contains(out, "PASS") {
			t.Errorf("%s: exit %d, want %d and %q in:\n%s\n%s", c.name, res.Exit, c.exit, c.says, out, errOut)
		}
	}

	// The grammar of the views is the schema's alone: without it no window is judged, and a story with none passes.
	bare, _ := falsifyWorld(t)
	if err := os.Remove(falsifySchema(t, bare)); err != nil {
		t.Fatal(err)
	}
	falsifyFloor(t, bare, "5")
	falsifyStatus(t, bare, record.SprintImplementation, "sprint: 7\nplanned_close: "+close+"\n")
	mutatePut(t, filepath.Join(bare.Root, "s.md"), window(early), 0o644)
	mutatePut(t, filepath.Join(bare.Root, "none.md"), falsifyStory("- **AC1 (x).** ok"), 0o644)
	if res, _, errOut := falsifyRunOnce(bare, "s.md"); res.Exit != 2 || !strings.Contains(errOut, "cannot read the schema") {
		t.Errorf("no schema: exit %d %q", res.Exit, errOut)
	}
	if res, _, errOut := falsifyRunOnce(bare, "none.md"); res.Exit != 0 {
		t.Errorf("no schema and no window: exit %d %q", res.Exit, errOut)
	}

	// A view that goes while the check runs is not taken for one that was never there.
	gone, _ := falsifyWorld(t)
	falsifyFloor(t, gone, "5")
	falsifyStatus(t, gone, record.SprintImplementation, "sprint: 7\nplanned_close: "+close+"\n")
	falsifyStatus(t, gone, record.SprintPlanning, "sprint: 7\nplanned_close: "+close+"\n")
	mutatePut(t, filepath.Join(gone.Root, "s.md"), window(early), 0o644)
	if res, _, errOut := falsifyRunOnce(gone, "s.md"); res.Exit != 0 {
		t.Errorf("both views there: exit %d %q", res.Exit, errOut)
	}
	gone.FS = falsifyGone{gone.FS, record.SprintViewPath(gone.Root, record.SprintImplementation)}
	if res, _, errOut := falsifyRunOnce(gone, "s.md"); res.Exit != 2 || !strings.Contains(errOut, "it was there and is gone") {
		t.Errorf("a view that goes: exit %d %q", res.Exit, errOut)
	}

	// The missing planned close is said once a story, not once a criterion.
	w, _ := falsifyWorld(t)
	two := falsifyStory("- **AC1 (x).** ok", "  run_not_before: "+early, "- **AC2 (x).** ok", "  run_not_before: "+late)
	mutatePut(t, filepath.Join(w.Root, "a.md"), two, 0o644)
	mutatePut(t, filepath.Join(w.Root, "b.md"), two, 0o644)
	falsifyFloor(t, w, "5")
	falsifyStatus(t, w, record.SprintImplementation, "sprint: 7\n")
	res, _, errOut := falsifyRunOnce(w, "a.md", "b.md")
	if res.Exit != 1 || strings.Count(errOut, "REFUSED planned-close-missing") != 2 || !strings.Contains(errOut, "planned-close-missing b.md — AC1") {
		t.Errorf("two stories: exit %d %q", res.Exit, errOut)
	}
}

func TestFalsifyEarliestClose(t *testing.T) {
	const early, late = "2026-10-01T00:00:00Z", "2026-10-29T09:36:22Z"
	put := func(w base.World, name string, lines ...string) {
		mutatePut(t, filepath.Join(w.Root, "stories", name), falsifyStory(lines...), 0o644)
	}
	// The latest window that is not deferred; printed above the PASS line.
	w, _ := falsifyWorld(t)
	falsifyStatus(t, w, record.SprintImplementation, "sprint: 7\n")
	put(w, "b.md", "- **AC1 (x).** ok", "  run_not_before: "+early)
	put(w, "a.md", "- **AC1 (x).** ok", "  run_not_before: "+late, "  defers_to: CO-S8-LATE", "- **AC2 (x).** ok", "  run_not_before: 2026-09-01T00:00:00Z")
	mutatePut(t, filepath.Join(w.Root, "stories", "notes.txt"), "- **AC1 (x).** exhaustive\n", 0o644)
	res, out, errOut := falsifyRunOnce(w, "--stories-dir", "stories")
	if res.Exit != 0 || !strings.HasPrefix(out, "SKIP RUN-WINDOW (floor undeclared)") || !strings.Contains(out, "\nEARLIEST-CLOSE "+early+"\n"+FalsifyVerb+": PASS (2 story file(s), 3 AC block(s)") ||
		!strings.Contains(out, "  story files: stories/a.md stories/b.md\n") {
		t.Errorf("exit %d\n%s\n%s", res.Exit, out, errOut)
	}
	// A story named beside the directory is read first.
	mutatePut(t, filepath.Join(w.Root, "extra.md"), falsifyStory("- **AC1 (x).** ok", "  run_not_before: 2026-11-01T00:00:00Z"), 0o644)
	if _, out, _ := falsifyRunOnce(w, "--stories-dir", "stories", "extra.md"); !strings.Contains(out, "EARLIEST-CLOSE 2026-11-01T00:00:00Z\n") || !strings.Contains(out, "  story files: extra.md stories/a.md stories/b.md\n") {
		t.Errorf("a story beside the directory: %q", out)
	}
	// Without the directory the line is not printed.
	if _, out, _ := falsifyRunOnce(w, "stories/a.md", "stories/b.md"); strings.Contains(out, "EARLIEST-CLOSE") {
		t.Errorf("the line without --stories-dir: %q", out)
	}

	// No window, only deferred windows, a malformed window: none.
	w, _ = falsifyWorld(t)
	falsifyStatus(t, w, record.SprintImplementation, "sprint: 7\n")
	put(w, "a.md", "- **AC1 (x).** ok")
	if res, out, _ := falsifyRunOnce(w, "--stories-dir", "stories"); res.Exit != 0 || !strings.Contains(out, "EARLIEST-CLOSE none\n") {
		t.Errorf("no window: exit %d %q", res.Exit, out)
	}
	put(w, "a.md", "- **AC1 (x).** ok", "  run_not_before: "+late, "  defers_to: CO-S8-LATE", "- **AC2 (x).** ok", "  run_not_before: soon")
	if res, out, _ := falsifyRunOnce(w, "--stories-dir", "stories"); res.Exit != 1 || !strings.Contains(out, "EARLIEST-CLOSE none\n") {
		t.Errorf("deferred and malformed windows: exit %d %q", res.Exit, out)
	}
	// A refusal still prints the line; a fence never closed makes it unknown.
	put(w, "a.md", "- **AC1 (x).** An exhaustive search.", "  run_not_before: "+early)
	if res, out, _ := falsifyRunOnce(w, "--stories-dir", "stories"); res.Exit != 1 || !strings.Contains(out, "EARLIEST-CLOSE "+early+"\n") || strings.Contains(out, "PASS") {
		t.Errorf("a refusal: exit %d %q", res.Exit, out)
	}
	mutatePut(t, filepath.Join(w.Root, "stories", "z.md"), "- **AC1 (x).** ok\n```\n  run_not_before: "+late+"\n", 0o644)
	if res, out, _ := falsifyRunOnce(w, "--stories-dir", "stories"); res.Exit != 1 || !strings.Contains(out, "EARLIEST-CLOSE unknown\n") {
		t.Errorf("a fence never closed: exit %d %q", res.Exit, out)
	}
	// A run that could not go on prints no line.
	mutatePut(t, filepath.Join(w.Root, "stories", "z.md"), "**Acceptance Criteria:**\n**Given** x\n", 0o644)
	if res, out, _ := falsifyRunOnce(w, "--stories-dir", "stories"); res.Exit != 2 || strings.Contains(out, "EARLIEST-CLOSE") {
		t.Errorf("a run that could not go on: exit %d %q", res.Exit, out)
	}
	falsifyFloor(t, w, "5")
	put(w, "z.md", "- **AC1 (x).** ok")
	os.Remove(record.SprintViewPath(w.Root, record.SprintImplementation))
	if res, out, _ := falsifyRunOnce(w, "--stories-dir", "stories"); res.Exit != 2 || strings.Contains(out, "EARLIEST-CLOSE") {
		t.Errorf("a window with no sprint-status file: exit %d %q", res.Exit, out)
	}
}

// TestFalsifyReadsTheSetClose runs the check over a planned close that `sprint set` wrote: the time is the one the
// windows are compared with, whatever stood on the line before.
func TestFalsifyReadsTheSetClose(t *testing.T) {
	const early, close, late = "2026-10-01T00:00:00Z", "2026-10-15T00:00:00Z", "2026-10-29T09:36:22Z"
	for name, was := range map[string]string{
		"no line": "", "a tab before a comment": "planned_close: " + late + "\t# the end\n", "a quote never closed": "planned_close: \"soon\n", "no value": "planned_close:\n",
		"quoted": "planned_close: '" + late + "'   # the end\n", "text after the time": "planned_close: " + close + " or so\n",
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := falsifyWorld(t)
			falsifyFloor(t, w, "5")
			for _, v := range record.SprintViews {
				falsifyStatus(t, w, v, "sprint: 7\r\nstatus: active\r\n"+was)
			}
			if r := record.SprintSet(w, []string{"--planned-close", close}, nil); r.Exit != 0 {
				t.Fatalf("exit %d", r.Exit)
			}
			for _, v := range record.SprintViews {
				f, _, err := record.SprintRead(w, w.Root, v)
				if got, two := FalsifyPlannedClose(string(f.Raw), f.Text, f.PlannedClose); two || err != nil || got != close || f.PlannedClose != close {
					t.Fatalf("%s: %q, record reads %q, %v", v, got, f.PlannedClose, err)
				}
			}
			for when, exit := range map[string]int{early: 0, close: 0, late: 1} {
				mutatePut(t, filepath.Join(w.Root, "s.md"), falsifyStory("- **AC1 (x).** ok", "  run_not_before: "+when), 0o644)
				res, out, errOut := falsifyRunOnce(w, "s.md")
				if res.Exit != exit || exit == 0 && !strings.Contains(out, "PASS") || exit == 1 && !strings.Contains(errOut, "is later than planned_close "+close) {
					t.Fatalf("a window at %s: exit %d\n%s\n%s", when, res.Exit, out, errOut)
				}
			}
		})
	}
}
