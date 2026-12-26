package checks

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Each table here holds the inputs that are refused, and beside them the ordinary ones that are not.

// adjudMapWith is the tests' map with one text replaced, everywhere it stands.
func adjudMapWith(t *testing.T, old, new string) string {
	t.Helper()
	text := strings.ReplaceAll(adjudMapTxt, old, new)
	if text == adjudMapTxt && old != new {
		t.Fatalf("%q changes nothing", old)
	}
	return text
}

func TestAdjudMapOneForm(t *testing.T) {
	const (
		types   = "gate_types: [planning, story]"
		carry   = "carry_by_gate: [planning]"
		byGate  = "adjudication_by_gate: {planning: llm}"
		exclude = "carry_exclude: [\"notes/run-{sprint}.md\"]"
		class   = "adjudication: script"
	)
	after := func(more string) string { return adjudMapTxt + more }
	for _, k := range []struct{ name, text, says string }{ // says "": it is read
		{"the map", adjudMapTxt, ""},
		{"blanks at the ends of lines", adjudMapWith(t, "]\n", "]  \n"), ""},
		{"blanks in a list", adjudMapWith(t, types, "gate_types:  [ planning ,story ]"), ""},
		{"a comment after a list", adjudMapWith(t, types, types+" # why"), "line 10: gate_types"},
		{"a comment that ends as a list does", adjudMapWith(t, types, types+" # [x]"), "line 10: gate_types"},
		{"a list down the page", adjudMapWith(t, types, "gate_types:\n      - planning"), "line 10: gate_types"},
		{"a quoted gate type", adjudMapWith(t, types, `gate_types: ["planning", story]`), "line 10: gate_types"},
		{"no gate type", adjudMapWith(t, types, "gate_types: ~"), ""},
		{"a carry list and a comment", adjudMapWith(t, carry, carry+" # why"), "line 16: carry_by_gate"},
		{"a carry list down the page", adjudMapWith(t, carry, "carry_by_gate:\n      - planning"), "line 16: carry_by_gate"},
		{"a carry list, quoted", adjudMapWith(t, carry, `carry_by_gate: ["planning"]`), "line 16: carry_by_gate"},
		{"a class by gate, quoted", adjudMapWith(t, byGate, `adjudication_by_gate: {planning: "llm"}`), ""},
		{"a class by gate and a comment", adjudMapWith(t, byGate, byGate+" # why"), "line 26: adjudication_by_gate"},
		{"a class by gate down the page", adjudMapWith(t, byGate, "adjudication_by_gate:\n      planning: llm"), "line 26: adjudication_by_gate"},
		{"a class by gate, a comma quoted", adjudMapWith(t, byGate, `adjudication_by_gate: {planning: "a,b"}`), "line 26: adjudication_by_gate"},
		{"a class and a comment", adjudMapWith(t, class, class+"   # why"), ""},
		{"a class, quoted", adjudMapWith(t, class, `adjudication: "script"`), "line 7: adjudication"},
		{"a class, folded", adjudMapWith(t, class, "adjudication: >-\n      script"), "line 7: adjudication"},
		{"exclusions, one bare", adjudMapWith(t, exclude, `carry_exclude: [a/**, "b.md"]`), ""},
		{"exclusions and a comment", adjudMapWith(t, exclude, exclude+" # why"), "line 2: carry_exclude"},
		{"exclusions down the page", adjudMapWith(t, exclude, "carry_exclude:\n  - a"), "line 2: carry_exclude"},
		{"an exclusion with a comma", adjudMapWith(t, exclude, `carry_exclude: ["a,b"]`), "line 2: carry_exclude"},
		{"the checks and a comment", adjudMapWith(t, "checks:", "checks: # why"), "line 3: checks opens"},

		{"roots", after("read_roots:\n  planning: [a, \"b\"]\n\n# why\n  story: [c]\n  # last\n"), ""},
		{"roots and a comment", after("read_roots: # why\n  planning: [a]\n"), "line 35: read_roots opens"},
		{"a root list and a comment", after("read_roots:\n  planning: [a] # why\n"), "line 36: planning"},
		{"a root list down the page", after("read_roots:\n  planning:\n    - a\n"), "line 36: planning"},
		{"a gate with no roots", after("read_roots:\n  retro: ~\n  planning: [a]\n"), "line 36: read_roots.retro"},
		{"roots further in", after("read_roots:\n    planning: [a]\n"), "line 36: planning"},
		{"an indented comment among the roots", after("read_roots:\n  story: [a]\n  # why\n  planning: [a]\n"), "line 37: a comment"},

		{"units", after("non_catalog_units:\n  - id: u\n    gate_types:\n      - story\n"), ""},
		{"no units, and a comment", after("non_catalog_units: [] # none\n"), ""},
		{"the units and a comment", after("non_catalog_units: # why\n  - id: u\n"), "line 35: non_catalog_units opens"},
		{"another key after the checks", after("extra:\n  - name: x\n"), ""},
		{"a second list of rows", after("extra:\n  - id: \"12\"\n    gate_types: [planning]\n    adjudication: llm\n"), "line 36: a line that reads as a check's"},
		{"a class under another key", after("extra:\n  a:\n    adjudication: script\n"), "line 37: a line that reads as a check's"},
		{"rows in another key's text", after("extra: >-\n  - id: 12\n"), "line 36: a line that reads as a check's"},
		{"a second list after the units", after("non_catalog_units:\n  - id: u\nextra:\n  - id: v\n"), ""},
		{"roots after the units", after("non_catalog_units:\n  - id: u\nread_roots:\n  planning: [a]\n"), "line 37: read_roots stands after"},
		{"exclusions after the units", strings.Replace(adjudMapTxt, exclude+"\n", "", 1) + "non_catalog_units:\n  - id: u\n" + exclude + "\n", "line 36: carry_exclude stands after"},
		{"the checks after the units", "non_catalog_units:\n  - id: u\n" + adjudMapTxt, "line 4: carry_exclude stands after"},
	} {
		m, err := AdjudParseMap([]byte(k.text))
		switch {
		case k.says == "" && (err != nil || len(m.Checks) != 7):
			t.Errorf("%s: %d checks, %v", k.name, len(m.Checks), err)
		case k.says != "" && (err == nil || !strings.HasPrefix(err.Error(), k.says)):
			t.Errorf("%s: %v; want %q", k.name, err, k.says)
		}
	}
}

// The catalog the suppressions are checked against is every row the real map's lines open, and no other.
func TestAdjudMapRealCatalog(t *testing.T) {
	const at = "../../../../skills/ai-dlc/enforcement-map.yaml"
	text, err := os.ReadFile(at)
	if err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, l := range strings.Split(string(text), "\n") {
		if id, ok := strings.CutPrefix(l, "  - id: "); ok {
			want = append(want, strings.Trim(id, `"`))
		}
	}
	a := newAdjudTree(t)
	a.put(adjudMapAt, string(text))
	ids, _, err := suppressReadCatalog(a.w, "")
	if err != nil {
		t.Fatal(err)
	}
	for id := range ids {
		got = append(got, id)
	}
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) || len(want) < 15 {
		t.Errorf("%d ids, %d lines open a row", len(got), len(want))
	}
}

func TestAdjudSeriesRefuses(t *testing.T) {
	basetest.Beside(t)
	const s1, s2, s3 = "planning-s4-A", "planning-s4-B", "planning-s4-C"
	noID := `"gate_series_id":"` + s1 + `",`
	arabic := strings.Replace(adjudHour(1), "T010000Z", "T01000\u0660Z", 1)
	// first writes the pass of hour 1 with another nonce in it, and hour 2's with no series id and an old date.
	first := func(nonce string) func(a adjudTree, dir string) {
		return func(a adjudTree, dir string) {
			a.verdict(adjudHour(1), strings.Replace(adjudVerdictText(adjudHour(1), s1, nil), `"gate_nonce":"`+adjudHour(1), `"gate_nonce":"`+nonce, 1))
		}
	}
	lost := func(nonce string) func(a adjudTree, dir string) {
		return func(a adjudTree, dir string) {
			a.verdict(adjudHour(2), strings.NewReplacer(noID, "", `"gate_nonce":"`+adjudHour(2), `"gate_nonce":"`+nonce, "2030-01-02T03:03:00Z", "2029-01-02T03:03:00Z").
				Replace(adjudVerdictText(adjudHour(2), s1, nil)))
		}
	}
	also := func(h int, series, name, fails string) func(a adjudTree, dir string) {
		return func(a adjudTree, dir string) {
			a.putAbs(dir+"/"+name, adjudVerdictText(adjudHour(h), series, adjudFailed(strings.FieldsFunc(fails, adjudBlank)...)))
		}
	}
	same := func(dir string) []string { return []string{dir} }
	sprint := func(n string) func(string) []string {
		return func(dir string) []string { return []string{"--sprint", n, dir} }
	}
	for _, k := range []struct {
		name   string
		passes []adjudSeriesPass
		do     func(a adjudTree, dir string)
		args   func(dir string) []string
		says   string // "" for an exit of 0
	}{
		{"five rows that fail, then the same that pass", []adjudSeriesPass{{1, s1, "3 5 6 7"}}, func(a adjudTree, dir string) {
			text := adjudVerdictText(adjudHour(2), s1, nil)
			rows := text[strings.Index(text, `"verdicts":[`)+len(`"verdicts":[`) : strings.LastIndex(text, "]")]
			a.verdict(adjudHour(2), strings.Replace(text, rows, strings.ReplaceAll(rows, `"PASS"`, `"FAIL"`)+","+rows, 1))
		}, same, "check 5 has two rows"},
		{"each check once", []adjudSeriesPass{{1, s1, "3 5"}, {2, s1, "5 6"}}, nil, same, ""},

		{"a split behind a series that starts with it", []adjudSeriesPass{{1, s1, ""}, {2, s1, "5"}, {3, s1, "5"}, {4, s3, "5"}}, also(1, s2, "b.json", ""), same, "SPLIT SERIES: check 5"},
		{"a split behind one that also ends later", []adjudSeriesPass{{1, s2, "5"}, {2, s2, "5"}, {3, s1, ""}, {4, s3, "5"}}, also(1, s1, "a.json", ""), same, "SPLIT SERIES: check 5"},
		{"the same start, and no split", []adjudSeriesPass{{1, s1, ""}, {2, s1, "5"}, {4, s3, "5"}}, also(1, s2, "b.json", ""), same, ""},
		{"a series between the two halves", []adjudSeriesPass{{1, s1, "5"}, {2, s1, "5"}, {3, s2, "6"}, {4, s3, "5"}}, nil, same, ""},

		{"another sprint's nonce with a line end", nil, first(adjudHour(1) + `\n`), sprint("5"), "one of planning but for"},
		{"another sprint's nonce with another digit", nil, first(arabic), sprint("5"), "one of planning but for"},
		{"another sprint's nonce", nil, first(adjudHour(1)), sprint("5"), ""},
		{"another sprint's nonce of no form", nil, first("planning-x"), sprint("5"), ""},
		{"another sprint's nonce and a word after it", nil, first(adjudHour(1) + "-arch"), sprint("5"), ""},
		{"no id, an old date and a line end", []adjudSeriesPass{{1, s1, ""}}, lost(adjudHour(2) + `\n`), sprint("4"), "in order"},
		{"no id, an old date and no nonce", []adjudSeriesPass{{1, s1, ""}}, lost("planning-x"), sprint("4"), ""},

		{"a directory by two spellings", []adjudSeriesPass{{1, s1, ""}}, nil, func(dir string) []string { return []string{dir, dir + "/."} }, "two spellings"},
		{"a file by two spellings", []adjudSeriesPass{{1, s1, ""}}, nil, func(dir string) []string {
			return []string{dir, dir + "/./" + adjudHour(1) + ".verdict.json"}
		}, "two spellings"},
		{"a directory twice", []adjudSeriesPass{{1, s1, ""}}, nil, func(dir string) []string { return []string{dir, dir, dir + "/"} }, ""},
	} {
		a := newAdjudTree(t)
		dir := record.AdjudDir(a.w)
		a.passes(k.passes...)
		if k.do != nil {
			k.do(a, dir)
		}
		r := a.run("series", k.args(dir)...)
		exit := 0
		if k.says != "" {
			exit = 1
		}
		text := ""
		for _, f := range r.Findings {
			text += f.Text + "\n"
		}
		if r.Exit != exit || !strings.Contains(text, k.says) || strings.Count(text, "SPLIT") > 1 {
			t.Errorf("%s: exit %d %q %s", k.name, r.Exit, text, r.PrintedErr)
		}
	}
}

// adds puts a line at the end of a ledger.
func (a adjudTree) adds(path, line string) {
	a.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		a.t.Fatal(err)
	}
	a.putAbs(path, string(b)+line+"\n")
}

func TestAdjudCarryLedgerRows(t *testing.T) {
	basetest.Beside(t)
	carries := "ADJUDICATE 3 CARRY-REFUSED-CHECK\nCARRY 5 " + adjudPrior + "\nCARRY 6 " + adjudPrior + "\nADJUDICATE 7 NOT-DECLARED\nUNCARRIED-COUNT 2\n"
	spawn := func(ts, role string) func(a adjudTree) {
		return func(a adjudTree) {
			a.adds(record.SpawnLedgerPath(a.w), `{"ts":"`+ts+`","role":"`+role+`"}`)
		}
	}
	wrote := func(agent string) func(a adjudTree) {
		return func(a adjudTree) {
			a.adds(record.ArtifactLedgerPath(a.w), `{"kind":"artifact-write","ts":"2030-01-02T01:05:00Z","path":"notes/plan-4/a.md","agent_id":`+agent+`}`)
		}
	}
	const late, inside, undated = "CARRY-SUBJECTS-LATE", "CARRY-WRITTEN-IN-WINDOW", "CARRY-NO-DISPATCH-WINDOW"
	for _, k := range []struct {
		name string
		do   func(a adjudTree)
		why  string // "" carries
	}{
		{"an adjudicator after the record", spawn("2030-01-02T01:02:00Z", "gate-adjudicator"), ""},
		{"before it, a one-digit hour", spawn("2030-01-02T1:00:05Z", "gate-adjudicator"), late},
		{"before it, small letters", spawn("2030-01-02t01:00:05z", "gate-adjudicator"), late},
		{"at no time", spawn("soon", "gate-adjudicator"), undated},
		{"in another script's digits", spawn("2030-01-02T01:00:0\u0665Z", "gate-adjudicator"), undated},
		{"a developer at no time", spawn("soon", "dev"), ""},
		{"the only one, a one-digit hour", func(a adjudTree) { adjudOnlySpawn(a, "2030-01-02T1:02:00Z") }, undated},
		{"written by an agent", wrote(`"a1"`), inside},
		{"written by a number", wrote(`5`), inside},
		{"written by a list", wrote(`["a"]`), inside},
		{"written by a true", wrote(`true`), inside},
		{"written by a blank", wrote(`" "`), inside},
		{"written by the text 0", wrote(`"0"`), inside},
		{"written by the session", wrote(`""`), ""},
		{"written by a null", wrote(`null`), ""},
		{"written by a zero", wrote(`0`), ""},
	} {
		a := newAdjudTree(t)
		a.judged()
		k.do(a)
		want := carries
		if k.why != "" {
			want = adjudAllJudged(k.why)
		}
		if r := a.run("carry-plan", "planning", adjudNow); r.Exit != 0 || string(r.Printed) != want {
			t.Errorf("%s: %d %q %q", k.name, r.Exit, r.Printed, r.PrintedErr)
		}
	}
	for name, path := range map[string]func(a adjudTree) string{
		"dispatches": func(a adjudTree) string { return record.SpawnLedgerPath(a.w) },
		"writes":     func(a adjudTree) string { return record.ArtifactLedgerPath(a.w) },
	} {
		for line, exit := range map[string]int{`{"x":"vu é"}`: 0, "{\"x\":\"\xff\"}": 2} {
			a := newAdjudTree(t)
			a.judged()
			a.adds(path(a), line)
			if r := a.run("carry-plan", "planning", adjudNow); r.Exit != exit || (exit == 2) != strings.Contains(string(r.PrintedErr), "not UTF-8") {
				t.Errorf("%s, %q: %d %q %q", name, line, r.Exit, r.Printed, r.PrintedErr)
			}
		}
	}
}

func TestAdjudMergeLedgerRows(t *testing.T) {
	basetest.Beside(t)
	const other = "affffffffffffffff"
	for _, k := range []struct {
		name, self string // self: the adjudicator the part's lines name, as JSON holds it
		spawn      string // a line more in the ledger of dispatches
		write      string // and in that of writes
		says       string // "" for a merge that is made
	}{
		{"its own id", adjudAgent, "", "", ""},
		{"a label", "gate-adjudicator", "", "", ""},
		{"a label with a line end", `gate-adjudicator\n`, "", "", ""},
		{"another id", other, "", "", "the part's seal says"},
		{"another id with a line end", other + `\n`, "", "", "the part's seal says"},
		{"its own id with a line end", adjudAgent + `\n`, "", "", "the part's seal says"},
		{"another id with two line ends", other + `\n\n`, "", "", ""},

		{"a developer of another dispatch", "x", `{"tool_use_id":"z9","role":"dev"}`, "", ""},
		{"a developer of the dispatch", "x", `{"tool_use_id":"u1","role":"dev"}`, "", `started as "dev"`},
		{"one on a line that cannot be read", "x", `{"tool_use_id":"u1","role":"dev","x":NaN}`, "", "cannot be read"},
		{"one whose id is escaped there", "x", `{"tool_use_id":"\u00751","role":"dev","x":NaN}`, "", "cannot be read"},
		{"another dispatch on such a line", "x", `{"tool_use_id":"z9","role":"dev","x":NaN}`, "", ""},
		{"an escape that is cut there", "x", `{"tool_use_id":"z9\u00`, "", "cannot be read"},
		{"another dispatch, escaped there", "x", `{"tool_use_id":"z\u0039","role":"dev","x":NaN}`, "", ""},
		{"one behind a bare carriage return", "x", `{"tool_use_id":"z9","role":"dev"}` + "\r" + `{"tool_use_id":"u1","role":"dev"}`, "", "cannot be read"},
		{"a bare carriage return in a row of it", "x", `{"tool_use_id":"u1",` + "\r" + `"role":"gate-adjudicator"}`, "", "cannot be read"},
		{"a carriage return at a line's end", "x", `{"tool_use_id":"u1","role":"gate-adjudicator"}` + "\r", "", ""},

		{"a dispatch that is no text", "x", "\xff", "", "not UTF-8"},
		{"a write that is no text", "x", "", "{\"x\":\"\xff\"}", "not UTF-8"},
		{"letters outside ASCII", "x", `{"name":"vu é"}`, `{"path":"vu é"}`, ""},
	} {
		a := newAdjudTree(t)
		line := func(id string) string { return adjudPartLine(id, "PASS", "gate-adjudicator", k.self) }
		p := a.part(adjudNow, 1, 1, line("3"), line("5"), line("6"), line("7"))
		a.sealed(p, adjudAgent, "u1", "gate-adjudicator", "2030-01-02T03:01:00Z")
		if k.spawn != "" {
			a.adds(record.SpawnLedgerPath(a.w), k.spawn)
		}
		if k.write != "" {
			a.adds(record.ArtifactLedgerPath(a.w), k.write)
		}
		r := a.run("merge", a.mergeArgs(adjudNow, p)...)
		if k.says == "" && r.Exit != 0 || k.says != "" && (r.Exit != 2 || !strings.Contains(string(r.PrintedErr), k.says)) {
			t.Errorf("%s: %d %s", k.name, r.Exit, r.PrintedErr)
		}
	}
}

func TestAdjudVerdictLedgers(t *testing.T) {
	write := `{"ts":"2030-01-02T03:01:00Z","stem":"` + adjudNow + `","agent_id":"a1"}`
	for _, k := range []struct {
		name, writes, spawns string
		exit                 int
		says                 string
	}{
		{"a write", write, "", 0, "PASS"},
		{"a write, and letters outside ASCII", write + "\n" + `{"x":"vu é"}`, `{"name":"vu é"}`, 0, "PASS"},
		{"a write, and a line that is no text", write + "\n\xff", "", 2, "not UTF-8"},
		{"a write, and text that is none", write + "\n{\"x\":\"\xff\"}", "", 2, "not UTF-8"},
		{"a write, and a dispatch that is no text", write, "{\"x\":\"\xff\"}", 2, "not UTF-8"},
		{"a write with a bare carriage return in it", strings.Replace(write, ",", ",\r", 1), `{"ts":"2030-01-01T00:00:00Z","role":"dev"}`, 1, adjudRuleBinding},
	} {
		a := newAdjudTree(t)
		path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, nil))
		a.adds(record.StatefileVerdictPath(a.w), k.writes)
		if k.spawns != "" {
			a.adds(record.SpawnLedgerPath(a.w), k.spawns)
		}
		r := a.run("verdict", "planning", path)
		if a.want(r, k.exit, k.says); t.Failed() {
			t.Fatalf("at: %s", k.name)
		}
	}
}

// Judging a verdict leaves no seal row for it: only the merge writes one.
func TestAdjudVerdictSealsNothing(t *testing.T) {
	a := newAdjudTree(t)
	a.sealed(a.part(adjudNow, 1, 1, adjudPartLine("3", "PASS")), adjudAgent, "u1", "gate-adjudicator", "2030-01-02T03:01:00Z")
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, nil))
	before, err := os.ReadFile(record.ArtifactLedgerPath(a.w))
	if err != nil || len(before) == 0 {
		t.Fatalf("no seal ledger: %v", err)
	}
	a.want(a.run("verdict", "planning", path), 0, "PASS")
	if after, _ := os.ReadFile(record.ArtifactLedgerPath(a.w)); string(after) != string(before) {
		t.Errorf("a row more: %q", after)
	}
	c := &adjudCase{w: a.w, state: a.w}
	if ok, _, err := c.attested(adjudSealVerdict, path); ok || err != nil {
		t.Errorf("a verdict no merge wrote is attested (%v)", err)
	}
}
