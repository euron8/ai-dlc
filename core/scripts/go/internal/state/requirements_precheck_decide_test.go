package state

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

func requirementsPrecheckDocOf(rel, text string) requirementsPrecheckDoc {
	return requirementsPrecheckDoc{Path: "/x/" + rel, Rel: rel, Text: text, Lines: requirementsPrecheckLines(text)}
}

func requirementsPrecheckText(fs []requirementsPrecheckFinding) string {
	var b strings.Builder
	for _, f := range fs {
		b.WriteString(f.String() + "\n")
	}
	return b.String()
}

// Must-not 33, 34: one argument, digits alone.
func TestRequirementsPrecheckSprint(t *testing.T) {
	for _, bad := range [][]string{nil, {""}, {"9", "9"}, {"s9"}, {"-9"}, {"9 "}, {"9/../8"}, {"٩"}, {"--help"}, {"9\n"}} {
		if n, ok := requirementsPrecheckSprint(bad); ok {
			t.Errorf("%q taken as sprint %q", bad, n)
		}
	}
	for _, good := range []string{"9", "321", "09"} {
		if n, ok := requirementsPrecheckSprint([]string{good}); !ok || n != good {
			t.Errorf("%q: %q %v", good, n, ok)
		}
	}
}

// The words prose and programs act on, letter for letter.
func TestRequirementsPrecheckWords(t *testing.T) {
	for got, want := range map[string]string{
		requirementsPrecheckClean:    "PRECHECK clean",
		requirementsPrecheckSkip:     "PRECHECK SKIP MIRROR",
		requirementsPrecheckFence:    "FENCE",
		requirementsPrecheckMirror:   "MIRROR",
		requirementsPrecheckCap:      "CAP",
		requirementsPrecheckLocator:  "LOCATOR",
		requirementsPrecheckQuote:    "QUOTE",
		requirementsPrecheckAttrib:   "ATTRIB",
		requirementsPrecheckAnswered: "ANSWERED",
		requirementsMirrorDone:       "MIRRORED",
		requirementsMirrorSame:       "UNCHANGED",
		RequirementsPrecheckVerb:     "requirements precheck",
		RequirementsMirrorLRVerb:     "requirements mirror-lr",
		requirementsPrecheckFinding{"CAP", "a.md", 7, "text"}.String(): "PRECHECK CAP a.md:7 text",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// Must-not 28, 29. FENCE: a stale derivation is a finding, a reproduced or superseded one is not, and one
// without a verdict leaves the document without one, whatever else is stale.
func TestRequirementsPrecheckFences(t *testing.T) {
	stale := derive.Derivation{Line: 4, Kind: derive.KindStale}
	quiet := []derive.Derivation{{Line: 1, Kind: derive.KindReproduced}, {Line: 2, Kind: derive.KindSuperseded, By: 9}, {Line: 3, Kind: derive.KindLineShift}}
	got, unrun := requirementsPrecheckFences("p.md", derive.Report{Derivations: append(quiet, stale), Outcome: derive.OutcomeStale})
	if unrun != "" || requirementsPrecheckText(got) != "PRECHECK FENCE p.md:4 derived fence records an output its command no longer produces\n" {
		t.Errorf("%v %q", got, unrun)
	}
	if got, unrun = requirementsPrecheckFences("p.md", derive.Report{Derivations: quiet, Outcome: derive.OutcomeReproduce}); len(got) != 0 || unrun != "" {
		t.Errorf("%v %q", got, unrun)
	}
	for _, rep := range []derive.Report{
		{Derivations: []derive.Derivation{stale, {Line: 8, Kind: derive.KindUnrun, Why: "late"}}, Outcome: derive.OutcomeUnrun},
		{Refused: "no file", Outcome: derive.OutcomeUnrun},
		{Outcome: derive.OutcomeUnrun},
	} {
		if got, unrun = requirementsPrecheckFences("p.md", rep); len(got) != 0 || unrun == "" {
			t.Errorf("%v: findings %v, unrun %q", rep, got, unrun)
		}
	}
	if _, unrun = requirementsPrecheckFences("p.md", derive.Report{Derivations: []derive.Derivation{{Line: 8, Kind: derive.KindUnrun, Why: "late"}}}); unrun != "line 8 did not run to completion (late)" {
		t.Errorf("the line that did not run is not named: %q", unrun)
	}
}

// Must-not 28, 29. MIRROR.
func TestRequirementsPrecheckMirrors(t *testing.T) {
	slot := requirementsPrecheckDocOf("slot.md", "# s\n- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z")
	for _, c := range []struct {
		prd, want string
		skip      bool
	}{
		{"- LR-S9-1 x\n- LR-S9-2 y\n- LR-S9-3 z\n", "", false},
		{"a\n- LR-S9-1 X\n- LR-S9-12 y\n- LR-S9-3 z\n", "PRECHECK MIRROR prd.md:2 LR-S9-1 differs from the slot's bullet\nPRECHECK MIRROR slot.md:3 LR-S9-2 is absent from the PRD block\n", false},
		{"- LR-S9-1 x\n- LR-S9-2 y\n", "PRECHECK MIRROR slot.md:4 LR-S9-3 is absent from the PRD block\n", false},
		{"- LR-S8-1 x\n  - LR-S9-1 x\n", "", true},
	} {
		got, skip := requirementsPrecheckMirrors("9", slot, requirementsPrecheckDocOf("prd.md", c.prd))
		if requirementsPrecheckText(got) != c.want || skip != c.skip {
			t.Errorf("%q: skip %v\n%s", c.prd, skip, requirementsPrecheckText(got))
		}
	}
	const suffix = " have one number; an id is a whole number with no suffix: write one requirement with the same number in the slot and the PRD, and give a second requirement the next unused one" + "\n"
	for _, c := range []struct{ slot, prd, want string }{
		{"- LR-S9-9 a\n- LR-S9-9a z\n", "- LR-S9-9 a\n- LR-S9-9a z\n", "PRECHECK MIRROR slot.md:2 LR-S9-9 and LR-S9-9a" + suffix},
		{"- LR-S9-9a z\n- LR-S9-9 a\n", "- LR-S9-9a z\n- LR-S9-9 a\n", "PRECHECK MIRROR slot.md:2 LR-S9-9a and LR-S9-9" + suffix},
		{"- LR-S9-9 a\n", "- LR-S9-9 a\nb\n- LR-S9-9abc z\n", "PRECHECK MIRROR prd.md:3 LR-S9-9 and LR-S9-9abc" + suffix},
		{"- LR-S9-9a a\n- LR-S9-91 b\n", "- LR-S9-9a a\n- LR-S9-91 b\n- LR-S9-7 c\n- LR-S9-7a d\n", ""},
	} {
		got, _ := requirementsPrecheckMirrors("9", requirementsPrecheckDocOf("slot.md", c.slot), requirementsPrecheckDocOf("prd.md", c.prd))
		if requirementsPrecheckText(got) != c.want {
			t.Errorf("%q beside %q: %s", c.slot, c.prd, requirementsPrecheckText(got))
		}
	}
	twice := requirementsPrecheckDocOf("slot.md", "- LR-S9-1 x\n- LR-S9-1 y\n")
	got, _ := requirementsPrecheckMirrors("9", twice, requirementsPrecheckDocOf("prd.md", "- LR-S9-1 x\n"))
	if requirementsPrecheckText(got) != "PRECHECK MIRROR slot.md:2 LR-S9-1 is written again with other text than line 1\n" {
		t.Errorf("an id with two texts: %v", got)
	}
	got, _ = requirementsPrecheckMirrors("9", requirementsPrecheckDocOf("slot.md", "- LR-S9-1 x\n"), requirementsPrecheckDocOf("prd.md", "- LR-S9-1 old\nb\n- LR-S9-1 x\n"))
	if requirementsPrecheckText(got) != "PRECHECK MIRROR prd.md:3 LR-S9-1 is written again with other text than line 1\n" {
		t.Errorf("an id the PRD writes with two texts: %v", got)
	}
}

// Must-not 28, 29. CAP.
func TestRequirementsPrecheckCaps(t *testing.T) {
	spec := requirementsPrecheckDocOf("SPEC.md", "<!-- CAP-2 went -->\n- **CAP-1** \u2014 one, not CAP-4\n- **CAP-1a** \u2014 a\n```\n- **CAP-5** x\n```\n- **CAP-3** \u2014 c\n- **CAP-12** \u2014 l\n")
	const none = "FR carries no (CAP-m) citation\n"
	for line, want := range map[string]string{
		"- **FR-S9-1** a (CAP-1)":                 "",
		"- **FR-S9-1** a (CAP-3) and (CAP-12)":    "",
		"- **FR-S9-1** a (CAP-2)":                 "cites CAP-2, which the SPEC does not declare\n",
		"- **FR-S9-1** a (CAP-1) for CAP-4":       "cites CAP-4, which the SPEC does not declare\n",
		"- **FR-S9-1** a (CAP-1a)":                "",
		"- **FR-S9-1** a (CAP-1b)":                "cites CAP-1b, which the SPEC does not declare\n",
		"- **FR-S9-1** a (CAP-1abc)":              "cites CAP-1abc, which the SPEC does not declare\n",
		"- **FR-S9-1** a (CAP-5)":                 "cites CAP-5, which the SPEC does not declare\n",
		"- **FR-S9-1** a (CAP-1), CAP-1-based":    "",
		"- **FR-S9-1** a":                         none,
		"- **FR-S9-1** a CAP-1":                   none,
		"- **FR-S9-1** a (cap-1)":                 none,
		"- **FR-S9-1** a (CAP-1, CAP-3)":          none,
		"- **FR-S8-1** a":                         "",
		"- **FR-S91-1** a":                        "",
		"- FR-S9-1 a":                             "",
		"  - **FR-S9-1** a":                       "",
		"the text - **FR-S9-1** a names no (CAP)": "",
	} {
		if want != "" {
			want = "PRECHECK CAP prd.md:2 " + want
		}
		got := requirementsPrecheckText(requirementsPrecheckCaps("9", requirementsPrecheckDocOf("prd.md", "x\n"+line+"\n"), spec))
		if got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}

// A SPEC whose capabilities cannot be told is one finding, and only where a requirement of the sprint cites them.
func TestRequirementsPrecheckCapsUntold(t *testing.T) {
	prd := requirementsPrecheckDocOf("prd.md", "- **FR-S9-1** a (CAP-1)\n- **FR-S9-2** b (CAP-1)\n")
	for text, want := range map[string]string{"CAP-1\n": "DEFINES none", "no id\n": "defines ZERO capabilities", "- **CAP-1** \u2014 a\n- **CAP-1 and CAP-2** \u2014 b\n": "drop these capability ids: CAP-2"} {
		spec := requirementsPrecheckDocOf("SPEC.md", text)
		got := requirementsPrecheckText(requirementsPrecheckCaps("9", prd, spec))
		if !strings.HasPrefix(got, "PRECHECK CAP SPEC.md:1 DISARMED") || !strings.Contains(got, want) || strings.Count(got, "\n") != 1 {
			t.Errorf("%q: %q", text, got)
		}
		if got := requirementsPrecheckCaps("8", prd, spec); len(got) != 0 {
			t.Errorf("%q: another sprint's requirements: %v", text, got)
		}
	}
}

// Must-not 28, 29. LOCATOR.
func TestRequirementsPrecheckLocators(t *testing.T) {
	lengths := map[string]int{"a/b.md": 10, "empty.md": 0, "c.md": 5}
	for text, want := range map[string]string{
		"see a/b.md:10":                         "",
		"see a/b.md:11":                         "a/b.md:11 exceeds the file (10 lines)\n",
		"see a/b.md:9":                          "",
		"see a/b.md:0010":                       "",
		"see a/b.md:0":                          "",
		"see a/b.md:99999999999999999999999999": "a/b.md:99999999999999999999999999 exceeds the file (10 lines)\n",
		"see empty.md:1":                        "empty.md:1 exceeds the file (0 lines)\n",
		"see gone.md:99":                        "",
		"see a/b.md line 99":                    "",
		"see a/b.mdx:99":                        "",
		"(`a/b.md:99`), éc.md:6":                "a/b.md:99 exceeds the file (10 lines)\nc.md:6 exceeds the file (5 lines)\n",
	} {
		if want != "" {
			want = strings.TrimPrefix(strings.ReplaceAll("\n"+strings.TrimSuffix(want, "\n"), "\n", "\nPRECHECK LOCATOR prd.md:2 "), "\n") + "\n"
		}
		doc := requirementsPrecheckDocOf("prd.md", "x\n"+text+"\n")
		if got := requirementsPrecheckText(requirementsPrecheckLocators("prd.md", requirementsPrecheckCites(doc.Lines), lengths)); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
}

func requirementsPrecheckHistory(lines ...string) record.RequirementsHistoryLines {
	return record.RequirementsHistoryOf(strings.Join(lines, "\n"))
}

// Must-not 28, 29. QUOTE and ATTRIB. In a row, A stands for the answers file's name.
func TestRequirementsPrecheckQuotes(t *testing.T) {
	answers := requirementsPrecheckHistory("# Answers", "head words", "## one", "ship  it\tnow", "and rest", "## two", "keep \"both\" halves", "last\r")
	requests := requirementsPrecheckHistory("## r", "please build the thing")
	notIn := func(q, at string) string {
		return "PRECHECK QUOTE slot.md:1 \"" + q + "\" is not in the A entry holding :" + at + "\n"
	}
	notSaid := func(q string) string {
		return "PRECHECK ATTRIB slot.md:1 \"" + q + "\" is attributed to the operator and is in neither A nor " + record.HistoryRequestsName + "\n"
	}
	for _, c := range []struct{ line, want string }{
		// the two attached forms
		{"`A:4` — \"ship it now\"", ""},
		{"`A:4` — \"ship that\"", notIn("ship that", "4")},
		{"A:4 - \"ship that\"", notIn("ship that", "4")},
		{"A:4 – “ship that”", notIn("ship that", "4")},
		{"\"ship that\" (`x/y/A:4`)", notIn("ship that", "4")},
		{"\"ship that\", A:4", notIn("ship that", "4")},
		// the nearest unattached ones
		{"A:4 \"ship that\"", ""},
		{"A:4 — see \"ship that\"", ""},
		{"\"ship that\" see A:4", ""},
		{"\"ship that\" at (A)", ""},
		{"B-A.x:4 — \"ship that\"", ""},
		// which block
		{"A:4 — \"keep\"", notIn("keep", "4")},
		{"A:6 — \"keep\"", ""},
		{"A:4-6 — \"keep\"", ""},
		{"A:3-5 — \"keep\"", notIn("keep", "3")},
		{"A:8-99 — \"ship it\"", notIn("ship it", "8")},
		{"A:9 — \"ship that\"", ""},
		{"A:2 — \"ship that\"", ""},
		{"A:99999999999999999999 — \"ship that\"", ""},
		// pieces and blanks
		{"A:4 — \"ship... rest\"", ""},
		{"A:4 — \"ship … rest\"", ""},
		{"A:4 — \"rest … gone\"", notIn("rest … gone", "4")},
		{"A:4 — \" now and   rest \"", ""},
		{"A:4 — \"ship\u00a0it\"", notIn("ship\u00a0it", "4")},
		{"A:4 — \"Ship it\"", notIn("Ship it", "4")},
		// given to the operator
		{"operator typed \"ship it now\"", ""},
		{"operator said \"please build\"", ""},
		{"operator said \"ship it … the thing\"", ""},
		{"operator typed \"ship that\"", notSaid("ship that")},
		{"Operator answer 2030-01-02: \"ship that\"", notSaid("ship that")},
		{"operator answers `AskUserQuestion` — “ship that”", notSaid("ship that")},
		{"operator answer \"ship that\"", notSaid("ship that")},
		{"OPERATOR typed \"ship that\"", ""},
		{"operator answer was \"ship that\"", ""},
		{"the lead wrote \"ship that\"", ""},
		{"operator typed \"ship it\" and the lead \"ship that\"", ""},
		// a cite that covers a quote is judged once; one of no block covers nothing
		{"operator typed \"ship that\" (A:4)", notIn("ship that", "4")},
		{"operator typed \"ship that\" (A:9)", notSaid("ship that")},
		{"operator typed \"ship that\" (A:2)", notSaid("ship that")},
		// a mark that is never closed hides nothing
		{"a 5\" pipe, operator typed “ship that”", notSaid("ship that")},
		{"“open, operator typed \"ship that\"", notSaid("ship that")},
		{"operator typed \"ship that", ""},
	} {
		line := strings.ReplaceAll(c.line, "A:", record.HistoryAnswersName+":")
		want := strings.NewReplacer("the A entry", "the "+record.HistoryAnswersName+" entry", "neither A nor", "neither "+record.HistoryAnswersName+" nor").Replace(c.want)
		slot := requirementsPrecheckDocOf("slot.md", line+"\n")
		if got := requirementsPrecheckText(requirementsPrecheckWords([]requirementsPrecheckDoc{slot}, "slot.md", answers, requests)); got != want {
			t.Errorf("%s\n got %q\nwant %q", line, got, want)
		}
	}

	line := "operator typed \"ship that\"; " + record.HistoryAnswersName + ":4 — \"ship that\"\n"
	prd := requirementsPrecheckDocOf("prd.md", line)
	got := requirementsPrecheckText(requirementsPrecheckWords([]requirementsPrecheckDoc{prd}, "slot.md", answers, requests))
	if strings.Contains(got, "ATTRIB") || !strings.Contains(got, "PRECHECK QUOTE prd.md:1 ") {
		t.Errorf("outside the slot only a cited quote is judged: %q", got)
	}

	// Without an answers file a cite says nothing and an attributed quote is held to what there is.
	slot := []requirementsPrecheckDoc{requirementsPrecheckDocOf("slot.md", line+"operator said \"please build\"\n")}
	none := record.RequirementsHistoryLines{}
	if got = requirementsPrecheckText(requirementsPrecheckWords(slot, "slot.md", none, requests)); strings.Count(got, "\n") != 1 || !strings.Contains(got, "ATTRIB slot.md:1 ") {
		t.Errorf("requests alone: %q", got)
	}
	if got = requirementsPrecheckText(requirementsPrecheckWords(slot, "slot.md", none, none)); strings.Count(got, "ATTRIB") != 2 || strings.Contains(got, "QUOTE") {
		t.Errorf("no history: %q", got)
	}
}

// The entry that a cite leads to goes on past a heading typed in its text, and ends where the next entry begins.
func TestRequirementsPrecheckQuotesText(t *testing.T) {
	entry := func(body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-01 -- AskUserQuestion", Body: body})
	}
	answers := record.RequirementsHistoryOf(entry("b") + entry("go\n## 2031-01-01 -- x\nship it") + entry("keep it"))
	for line, want := range map[string]string{
		":9 - \"ship it\"":  "",
		":14 - \"ship it\"": "",
		":16 - \"go\"":      "",
		":14 - \"keep it\"": "PRECHECK QUOTE slot.md:1 \"keep it\" is not in the " + record.HistoryAnswersName + " entry holding :14\n",
	} {
		slot := requirementsPrecheckDocOf("slot.md", record.HistoryAnswersName+line+"\n")
		if got := requirementsPrecheckText(requirementsPrecheckWords([]requirementsPrecheckDoc{slot}, "slot.md", answers, record.RequirementsHistoryLines{})); got != want {
			t.Errorf("%s: got %q, want %q", line, got, want)
		}
	}
}

// Must-not 28, 29. ANSWERED.
func TestRequirementsPrecheckAnswers(t *testing.T) {
	for _, c := range []struct{ prd, slot, want string }{
		{"- **D-1 pick**", "- LR-S9-2 D-1: yes", "prd.md:1 D-1 is named by LR-S9-2 (slot.md:1)"},
		{"### D-1 pick\n- LR-S9-3 (D-1)", "- LR-S9-2 D-1", "prd.md:1 D-1 is named by LR-S9-3 (prd.md:2)"},
		{"**D-S9-1 pick**", "- LR-S9-2: D-S9-1", "prd.md:1 D-S9-1 is named by LR-S9-2 (slot.md:1)"},
		{"- **D-1 pick** UNANSWERED", "- LR-S9-2 D-1", "prd.md:1 D-1 is named by LR-S9-2 (slot.md:1)"},
		{"- **D-1 pick** ANSWERED: yes", "- LR-S9-2 D-1", ""},
		{"- **D-1 pick**", "- LR-S9-2 D-12", ""},
		{"- **D-12 pick**", "- LR-S9-2 D-1", ""},
		{"- **D-S9-1 pick**", "- LR-S9-2 D-S9-12", ""},
		{"- **D-1 pick**", "- LR-S9-2 AD-1 and x_D-1", ""},
		{"- **D-1 pick**", "- LR-S8-2 D-1", ""},
		{"- **D-1 pick**", "text D-1", ""},
		{"- D-1 pick", "- LR-S9-2 D-1", ""},
		{"see **D-1 pick**", "- LR-S9-2 D-1", ""},
	} {
		if c.want != "" {
			c.want = "PRECHECK ANSWERED " + c.want + " and its heading carries no ANSWERED\n"
		}
		got := requirementsPrecheckText(requirementsPrecheckAnswers("9", requirementsPrecheckDocOf("prd.md", c.prd), requirementsPrecheckDocOf("slot.md", c.slot)))
		if got != c.want {
			t.Errorf("%q, %q: %q, want %q", c.prd, c.slot, got, c.want)
		}
	}
}

// Several SPECs have a last one only when every directory name is of digits, lower-case letters, hyphen and dot.
func TestRequirementsPrecheckUnordered(t *testing.T) {
	if requirementsPrecheckOrdered != "0123456789abcdefghijklmnopqrstuvwxyz-." {
		t.Errorf("the ordered bytes are %q", requirementsPrecheckOrdered)
	}
	at := func(names ...string) (out []string) {
		for _, n := range names {
			out = append(out, "specs/s9/"+n+"/SPEC.md")
		}
		return out
	}
	for _, c := range []struct {
		names []string
		odd   string
	}{
		{nil, ""},
		{[]string{"B"}, ""},
		{[]string{"a", "b"}, ""},
		{[]string{"1-1.a", "1-10.z", "09"}, ""},
		{[]string{"a", "B"}, "B"},
		{[]string{"a_b", "c"}, "a_b"},
		{[]string{"a", "b c"}, "b c"},
		{[]string{"a", "\xc3\xa9"}, "\xc3\xa9"},
		{[]string{"a", "b\x00"}, "b\x00"},
	} {
		want := ""
		if c.odd != "" {
			want = "specs/s9/" + c.odd + "/SPEC.md"
		}
		if got := requirementsPrecheckUnordered(at(c.names...)); got != want {
			t.Errorf("%q: %q, want %q", c.names, got, want)
		}
	}
}

// Must-not 33: the SPEC read is the last by the whole path, not by the directory's name alone.
func TestRequirementsPrecheckLast(t *testing.T) {
	for _, c := range []struct {
		names []string
		want  string
	}{
		{nil, ""},
		{[]string{"a"}, "a"},
		{[]string{"a", "b"}, "b"},
		{[]string{"b", "a"}, "b"},
		{[]string{"spec", "spec-v2"}, "spec"},
		{[]string{"spec-v2", "spec"}, "spec"},
		{[]string{"spec", "spec.v2"}, "spec"},
		{[]string{"spec", "spec0"}, "spec0"},
		{[]string{"a-b", "ab"}, "ab"},
		{[]string{"1-10", "1-2"}, "1-2"},
	} {
		var paths []string
		for _, n := range c.names {
			paths = append(paths, "specs/s9/"+n+"/SPEC.md")
		}
		want := c.want
		if want != "" {
			want = "specs/s9/" + want + "/SPEC.md"
		}
		if got := requirementsPrecheckLast(paths); got != want {
			t.Errorf("%q: last is %q, want %q", c.names, got, want)
		}
	}
}

// A cite under a `## ` line with no date in a damaged entry is a QUOTE finding and covers its quote; the sound entry
// behind the damaged one is judged as ever.
func TestRequirementsPrecheckQuotesStray(t *testing.T) {
	entry := func(body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-01 -- AskUserQuestion", Body: body})
	}
	damaged, _, _ := strings.Cut(entry("x\n```\n## pasted\n- SHA256: z\nship it\nafter"), "after")
	answers := record.RequirementsHistoryOf(damaged + entry("keep it") + "## later\nalso fine\n")
	at := func(l string) int { return slices.Index(answers.Lines(), l) + 1 }
	stray, sound, later := at("ship it"), at("keep it"), at("also fine")
	for _, c := range []struct {
		line int
		text string // what follows the cite
		want string
	}{
		{stray, "operator typed \"ship it\"", "PRECHECK QUOTE slot.md:1 \"ship it\" cites :" + strconv.Itoa(stray) +
			", which stands under a ## line inside a damaged entry and is no record; cite the heading of a sound entry, or have the operator give the words again\n"},
		{sound, "\"keep it\"", ""},
		{sound, "\"gone\"", "PRECHECK QUOTE slot.md:1 \"gone\" is not in the " + record.HistoryAnswersName + " entry holding :" + strconv.Itoa(sound) + "\n"},
		{later, "\"also fine\"", ""},
		{later, "\"gone\"", "PRECHECK QUOTE slot.md:1 \"gone\" is not in the " + record.HistoryAnswersName + " entry holding :" + strconv.Itoa(later) + "\n"},
	} {
		line := record.HistoryAnswersName + ":" + strconv.Itoa(c.line) + " — " + c.text
		if c.line == stray {
			line = c.text + " (" + record.HistoryAnswersName + ":" + strconv.Itoa(c.line) + ")"
		}
		slot := requirementsPrecheckDocOf("slot.md", line+"\n")
		if got := requirementsPrecheckText(requirementsPrecheckWords([]requirementsPrecheckDoc{slot}, "slot.md", answers, record.RequirementsHistoryLines{})); got != c.want {
			t.Errorf("%s: got %q, want %q", line, got, c.want)
		}
	}
}
