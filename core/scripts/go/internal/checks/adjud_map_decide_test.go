package checks_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/checks"
)

// The real map, counted a second way: by the lines that open a row under each section.
func TestAdjudParseMapRealFile(t *testing.T) {
	text, err := os.ReadFile(filepath.Join(adjudRepo(t), adjudMapFile))
	if err != nil {
		t.Fatal(err)
	}
	section, rows, lines, keys := "", map[string]int{}, map[string]int{}, 0
	for i, l := range strings.Split(string(text), "\n") {
		if l != "" && l[0] != ' ' && l[0] != '#' {
			section, _, _ = strings.Cut(l, ":")
		}
		if id, ok := strings.CutPrefix(l, "  - id: "); ok {
			rows[section]++
			lines[strings.Trim(id, `"`)] = i + 1
		}
		if (section == "checks" || section == "non_catalog_units") && len(l) > 4 && strings.HasPrefix(l, "    ") &&
			l[4] >= 'a' && l[4] <= 'z' {
			keys++
		}
	}
	m, err := checks.AdjudParseMap(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Checks) != rows["checks"] || len(m.NonCatalogUnits) != rows["non_catalog_units"] || rows["checks"] < 10 || rows["non_catalog_units"] < 5 {
		t.Errorf("%d checks and %d units; the lines say %v", len(m.Checks), len(m.NonCatalogUnits), rows)
	}
	got, sites := 0, 0
	seen := func(id, title string, line int, f map[string]checks.AdjudMapNode) {
		if title == "" || lines[id] != line {
			t.Errorf("row %q, title %q, line %d; the file has it on line %d", id, title, line, lines[id])
		}
		got += len(f) - 1 // the id is on the row's own line
	}
	for _, c := range m.Checks {
		seen(c.ID, c.Title, c.Line, c.Fields)
		if len(c.GateTypes) == 0 || c.Adjudication == "" {
			t.Errorf("check %s: gate types %q, adjudication %q", c.ID, c.GateTypes, c.Adjudication)
		}
		sites += len(c.CallSites)
	}
	for _, u := range m.NonCatalogUnits {
		seen(u.ID, u.Title, u.Line, u.Fields)
		sites += len(u.CallSites)
	}
	if got != keys {
		t.Errorf("%d keys read, %d lines open one", got, keys)
	}
	if n := strings.Count(string(text), "\n      - site: "); sites != n || n == 0 {
		t.Errorf("%d call sites read, %d lines open one", sites, n)
	}
	if m.Catalog != "core" || m.EmptySubjectVerdict.Token == "" || len(m.EmptySubjectVerdict.Emitters) == 0 ||
		len(m.EmptySubjectVerdict.Readers) == 0 || len(m.EmptySubjectVerdict.Retired) == 0 || len(m.CarryExclude) == 0 {
		t.Errorf("the top of the file: %q %+v, %d exclusions", m.Catalog, m.EmptySubjectVerdict, len(m.CarryExclude))
	}
}

const adjudMapHead = "checks:\n  - id: \"1\"\n"

func adjudMapField(t *testing.T, value string) (checks.AdjudMapNode, error) {
	t.Helper()
	m, err := checks.AdjudParseMap([]byte(adjudMapHead + "    k:" + value + "\n    after: x\n"))
	if err != nil {
		return checks.AdjudMapNode{}, err
	}
	if m.Checks[0].Fields["after"].Scalar != "x" {
		t.Errorf("%q swallowed the key after it", value)
	}
	return m.Checks[0].Fields["k"], nil
}

func TestAdjudParseMapForms(t *testing.T) {
	text := func(s string) checks.AdjudMapNode {
		return checks.AdjudMapNode{Kind: checks.AdjudMapScalar, Line: 3, Scalar: s}
	}
	list := func(n ...checks.AdjudMapNode) checks.AdjudMapNode {
		return checks.AdjudMapNode{Kind: checks.AdjudMapList, Line: 3, List: n}
	}
	at := func(n checks.AdjudMapNode, line int) checks.AdjudMapNode { n.Line = line; return n }
	for _, c := range []struct {
		label, value string
		want         checks.AdjudMapNode
	}{
		{"plain", " a b", text("a b")},
		{"plain with a comment", " a b   # why: this", text("a b")},
		{"a hash inside a word", " a#b", text("a#b")},
		{"a colon inside a word", " a:b", text("a:b")},
		{"two dashes", " --check", text("--check")},
		{"plain continued", " a\n      b `c`\n        \"d\"", text("a b `c` \"d\"")},
		{"plain, then a deep comment", " a  # x\n                # y", text("a")},
		{"true", " true", text("true")},
		{"null", " ~", checks.AdjudMapNode{Kind: checks.AdjudMapNull, Line: 3}},
		{"quoted", ` "a: \"b\" # c"  # d`, text(`a: "b" # c`)},
		{"quoted, empty", ` ""`, text("")},
		{"quoted, a tilde", ` "~"`, text("~")},
		{"quoted, continued", " \"a  \n      # b\n      - c\"", text("a # b - c")},
		{"folded", " >-\n      a: b\n      # c\n      - d", text("a: b # c - d")},
		{"folded, then a comment and a blank", " >-\n      a\n\n    # c", text("a")},
		{"flow list", ` [a, "b, c",d/**, --e ]  # f`, list(text("a"), text("b, c"), text("d/**"), text("--e"))},
		{"empty flow list", " []", list()},
		{"flow map", ` {a: b, c-d: "e"}`, checks.AdjudMapNode{Kind: checks.AdjudMapMap, Line: 3,
			Map: map[string]checks.AdjudMapNode{"a": text("b"), "c-d": text("e")}, Keys: []string{"a", "c-d"}}},
		{"list", "\n      - a\n        b\n\n      # c\n      - \"d\"  # e", list(at(text("a b"), 4), at(text("d"), 8))},
		{"map", "  # c\n      z: a\n      b: ~", checks.AdjudMapNode{Kind: checks.AdjudMapMap, Line: 3,
			Map:  map[string]checks.AdjudMapNode{"z": at(text("a"), 4), "b": {Kind: checks.AdjudMapNull, Line: 5}},
			Keys: []string{"z", "b"}}},
		{"list of maps", "\n      - a: b\n        c: d", list(checks.AdjudMapNode{Kind: checks.AdjudMapMap, Line: 4,
			Map: map[string]checks.AdjudMapNode{"a": at(text("b"), 4), "c": at(text("d"), 5)}, Keys: []string{"a", "c"}})},
	} {
		if got, err := adjudMapField(t, c.value); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, %v; want %+v", c.label, got, err, c.want)
		}
	}
}

func TestAdjudParseMapRefusedForms(t *testing.T) {
	for _, c := range []struct{ label, value, line string }{
		{"a tab", " a\tb", "3"},
		{"a carriage return", " a\r", "3"},
		{"a next-line character", " a\u0085b", "3"},
		{"an anchor", " &a b", "3"},
		{"an alias", " *a", "3"},
		{"a tag", " !a b", "3"},
		{"single quotes", " 'a'", "3"},
		{"a backtick", " `a`", "3"},
		{"literal text", " |\n      a", "3"},
		{"folded, not stripped", " >\n      a", "3"},
		{"folded with nothing", " >-", "3"},
		{"folded, a deeper line", " >-\n      a\n        b", "5"},
		{"folded, a shallower line", " >-\n        a\n      b", "5"},
		{"folded, text after a blank", " >-\n      a\n\n      b", "6"},
		{"plain, text after a blank", " a\n\n      b", "5"},
		{"plain, text after a comment", " a # b\n      c", "4"},
		{"plain, a key in it", " a: b", "3"},
		{"plain, a key below it", " a\n      b: c", "4"},
		{"plain, a list below it", " a\n      - b", "4"},
		{"no value", "", "3"},
		{"no value, a comment", " # a", "3"},
		{"null spelled out", " null", "3"},
		{"a word that is a truth to some", " yes", "3"},
		{"quoted, never closed", ` "a`, "3"},
		{"quoted, a blank in it", " \"a\n\n      b\"", "3"},
		{"quoted, text after", ` "a" b`, "3"},
		{"quoted, a hash against the quote", ` "a"#b`, "3"},
		{"quoted, another escape", ` "a\n"`, "3"},
		{"a flow list over two lines", " [a,\n      b]", "3"},
		{"a flow list, an empty item", " [a,,b]", "3"},
		{"a flow list, a last comma", " [a, ]", "3"},
		{"a flow list in a flow list", " [a, [b]]", "3"},
		{"a flow list, a map in it", " [a: b]", "3"},
		{"a flow list, a comment in it", " [a #, b]", "3"},
		{"a flow list, an alias", " [*a]", "3"},
		{"a flow list, text after", " [a] b", "3"},
		{"a flow map, a key repeated", " {a: b, a: c}", "3"},
		{"a flow map, no value", " {a}", "3"},
		{"a map, a key repeated", "\n      a: b\n      a: c", "5"},
		{"a map, a deeper key", "\n      a: b\n        c: d", "5"},
		{"a map, a deeper key after a comment", "\n      a: b # x\n        c: d", "5"},
		{"a map, a list item in it", "\n      a: b\n      - c", "5"},
		{"a quoted key", "\n      \"a\": b", "4"},
		{"a list, a key in it", "\n      - a\n      b: c", "5"},
		{"a list, a bare dash", "\n      -\n        a", "4"},
		{"a list in a list", "\n      - - a", "4"},
		{"a list, a key at the wrong depth", "\n      - a: b\n       c: d", "5"},
	} {
		_, err := adjudMapField(t, c.value)
		if err == nil {
			t.Errorf("%s: accepted", c.label)
		} else if !strings.HasPrefix(err.Error(), "line "+c.line+": ") {
			t.Errorf("%s: %v; want line %s", c.label, err, c.line)
		}
	}
}

func TestAdjudParseMapRows(t *testing.T) {
	good := "catalog: core\nempty_subject_verdict:\n  token: NOTHING\n  retired:\n    - \"OLD:\"\ncarry_exclude: [a/**, b.md]\n" +
		"checks:\n  - id: \"1\"\n    title: One\n    gate_types: [universal]\n    adjudication: llm\n    adjudication_by_gate: {story: script}\n" +
		"    carry_by_gate: [planning]\n    hard_block: true\n    ci_workflow: ~\n    site: kept\n" +
		"  - id: 2a\n    gate_types: [story]\n    carry: never\n    fixtures: []\n  - id: \"3\"\n    gate_types: [retro]\n" +
		"non_catalog_units:\n  - id: u\n    gate_types: [story]\n    enforcer:\n      - x\n    checks:\n      - id: c1\n        asserts: a\n      - id: c2\n"
	m, err := checks.AdjudParseMap([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	one := m.Checks[0]
	if m.Catalog != "core" || m.EmptySubjectVerdict.Token != "NOTHING" || m.EmptySubjectVerdict.Retired[0] != "OLD:" || m.EmptySubjectVerdict.Line != 2 ||
		!reflect.DeepEqual(m.CarryExclude, []string{"a/**", "b.md"}) || m.Top["catalog"].Scalar != "core" {
		t.Errorf("the top: %+v", m)
	}
	if one.ID != "1" || one.Title != "One" || one.Line != 8 || one.Adjudication != "llm" || one.AdjudicationByGate["story"] != "script" ||
		one.CarryByGate[0] != "planning" || !one.HardBlock || one.CIWorkflow != "" || one.Fields["ci_workflow"].Kind != checks.AdjudMapNull ||
		one.Fields["site"].Scalar != "kept" {
		t.Errorf("check 1: %+v", one)
	}
	two := m.Checks[1]
	if _, has := two.Fields["ci_workflow"]; has || two.Carry != "never" || two.HardBlock || two.Fields["fixtures"].Kind != checks.AdjudMapList {
		t.Errorf("check 2a: %+v", two)
	}
	u := m.NonCatalogUnits[0]
	if u.ID != "u" || !reflect.DeepEqual(u.Checks, []string{"c1", "c2"}) || u.Enforcer[0] != "x" || u.GateTypes[0] != "story" {
		t.Errorf("unit: %+v", u)
	}
	for gateType, want := range map[string]string{"story": "1 2a", "retro": "1 3", "planning": "1", "universal": "1"} {
		var ids []string
		for _, c := range m.ForGate(gateType) {
			ids = append(ids, c.ID)
		}
		if got := strings.Join(ids, " "); got != want {
			t.Errorf("%s: %q, want %q", gateType, got, want)
		}
	}
}

func TestAdjudParseMapRefusedRows(t *testing.T) {
	for label, text := range map[string]string{
		"nothing":                      "",
		"comments only":                "# a\n\n",
		"not UTF-8":                    "checks:\n  - id: \"\xff\"\n",
		"a list at the top":            "- a\n",
		"a document marker":            "---\nchecks:\n  - id: a\n",
		"no checks":                    "catalog: core\n",
		"an empty check list":          "checks: []\n",
		"checks that are text":         "checks: a\n",
		"a row with no id":             "checks:\n  - title: a\n",
		"a row that is text":           "checks:\n  - a\n",
		"a null id":                    "checks:\n  - id: ~\n",
		"an id twice":                  "checks:\n  - id: a\n  - id: a\n",
		"an id in both sections":       "checks:\n  - id: a\nnon_catalog_units:\n  - id: a\n",
		"a section twice":              "checks:\n  - id: a\nchecks:\n  - id: b\n",
		"gate types that are text":     adjudMapHead + "    gate_types: story\n",
		"a null gate type":             adjudMapHead + "    gate_types: [~]\n",
		"a list for the class":         adjudMapHead + "    adjudication: [llm]\n",
		"a list for the class by gate": adjudMapHead + "    adjudication_by_gate: [story]\n",
		"a hard block that is a word":  adjudMapHead + "    hard_block: maybe\n",
		"an unclosed row key":          adjudMapHead + "    title\n",
		"an id and a comment":          "checks:\n  - id: 5 # note\n",
		"a quoted id and a comment":    "checks:\n  - id: \"5\" # note\n",
		"a unit id and a comment":      adjudMapHead + "non_catalog_units:\n  - id: u  # note\n",
		"an id over two lines":         "checks:\n  - id: a\n      b\n",
		"an id that is not first":      "checks:\n  - title: a\n    id: b\n",
		"a row at another depth":       "checks:\n    - id: a\n",
		"a unit's check with no id":    adjudMapHead + "non_catalog_units:\n  - id: u\n    checks:\n      - asserts: a\n",
		"a unit's hard block":          adjudMapHead + "non_catalog_units:\n  - id: u\n    hard_block: ~\n",
		"a verdict that is text":       adjudMapHead + "empty_subject_verdict: a\n",
	} {
		if m, err := checks.AdjudParseMap([]byte(text)); err == nil {
			t.Errorf("%s: accepted as %+v", label, m)
		} else if m.Checks != nil {
			t.Errorf("%s: an error and a map with rows", label)
		}
	}
}

// The error of a row's opening line names that line; a hash inside an id is part of the id.
func TestAdjudParseMapRowLine(t *testing.T) {
	for id, want := range map[string]string{`5`: "5", `"5"`: "5", ` "5"  `: "5", `"5 # x"`: "5 # x", `"#5"`: "#5", `5#x`: "5#x"} {
		m, err := checks.AdjudParseMap([]byte(adjudMapHead + "  - id: " + strings.Replace(id, "5", "6", 1) + "\n    title: a # b\n"))
		if want = strings.Replace(want, "5", "6", 1); err != nil || len(m.Checks) != 2 || m.Checks[1].ID != want {
			t.Errorf("%s: %+v, %v; want %q", id, m.Checks, err, want)
		}
	}
	for _, id := range []string{`6 # note`, `"6" # note`, `"6 # x" # note`} {
		if _, err := checks.AdjudParseMap([]byte(adjudMapHead + "  - id: " + id + "\n")); err == nil || !strings.HasPrefix(err.Error(), "line 3: ") {
			t.Errorf("%s: %v; want an error on line 3", id, err)
		}
	}
}
