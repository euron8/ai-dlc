package gate

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

// tableFaults is what is wrong with a gate table by itself: a rule nobody has, a kind that does not exist, a
// multi row with no script row to answer it, a row twice, or a reason given twice.
func tableFaults(gates []GateRows, known map[string]ruleFunc) (faults []string) {
	for _, g := range gates {
		script, seen := map[string]bool{}, map[string]bool{}
		for _, r := range g.Rows {
			script[r.ID] = r.Kind == KindScript && !r.atClose()
		}
		for _, r := range g.Rows {
			at := g.ID + " " + r.ID
			if seen[r.ID] {
				faults = append(faults, at+": twice")
			}
			seen[r.ID] = true
			switch r.Kind {
			case KindScript:
				if _, ok := known[r.Rule]; !ok && !r.atClose() {
					faults = append(faults, at+": no rule "+r.Rule)
				}
				if r.atClose() && r.ID != "26" {
					faults = append(faults, at+": no rule at all")
				}
			case KindMulti:
				if !script[r.From] {
					faults = append(faults, at+": no script row "+r.From)
				}
			case KindJudgment, KindLead:
				if r.Rule != "" || len(r.Skips) > 0 {
					faults = append(faults, at+": a rule or a skip on a row no rule answers")
				}
			default:
				faults = append(faults, at+": kind "+r.Kind)
			}
		}
	}
	return faults
}

func TestTheTableNamesRulesThatExist(t *testing.T) {
	if f := tableFaults(GateTable(), ruleFuncs); len(f) > 0 {
		t.Errorf("%s", strings.Join(f, "\n"))
	}
	for _, c := range []struct {
		row  Row
		want string
	}{
		{Row{ID: "x", Kind: KindScript, Rule: checks.SuppressVerb}, ""},
		{Row{ID: "x", Kind: KindScript, Rule: checks.SuppressVerb + "s"}, "g x: no rule check suppressionss"},
		{Row{ID: "x", Kind: KindScript}, "g x: no rule at all"},
		{Row{ID: "x", Kind: KindMulti, From: "y"}, "g x: no script row y"},
		{Row{ID: "x", Kind: "rule"}, "g x: kind rule"},
	} {
		if got := strings.Join(tableFaults([]GateRows{{ID: "g", Rows: []Row{c.row}}}, ruleFuncs), ";"); got != c.want {
			t.Errorf("%+v: %q, want %q", c.row, got, c.want)
		}
	}
}

// mapFaults is where the gate table and the enforcement map disagree: a row the map does not know or does not
// give to the gate's type, and, for a gate that holds its type's whole set, a check of the type with no row.
func mapFaults(gates []GateRows, m checks.AdjudMap) (faults []string) {
	types := map[string][]string{}
	for _, c := range m.Checks {
		types[c.ID] = c.GateTypes
	}
	for _, u := range m.NonCatalogUnits {
		types[u.ID] = u.GateTypes
	}
	for _, g := range gates {
		have := map[string]bool{}
		for _, r := range g.Rows {
			have[r.ID] = true
			if ts, ok := types[r.ID]; !ok {
				faults = append(faults, g.ID+": the map has no check "+r.ID)
			} else if !contains(ts, g.Type) && !contains(ts, "universal") {
				faults = append(faults, g.ID+": the map does not give "+r.ID+" to "+g.Type)
			}
		}
		for id, ts := range types {
			if g.ID == g.Type && !have[id] && (contains(ts, g.Type) || contains(ts, "universal")) {
				faults = append(faults, g.ID+": no row for "+id)
			}
		}
	}
	sort.Strings(faults)
	return faults
}

// trackedMap is this repository's own enforcement map.
func trackedMap(t *testing.T) checks.AdjudMap {
	t.Helper()
	top, err := filepath.Abs("../../../../..")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(top, "core/skills/ai-dlc/enforcement-map"+".yaml")
	if _, err := os.Stat(path); err != nil {
		t.Skipf("not in the distribution: %v", err)
	}
	w, _ := basetest.World(t)
	m, err := checks.AdjudReadMap(w, path)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTheTableAgreesWithTheEnforcementMap(t *testing.T) {
	m := trackedMap(t)
	if f := mapFaults(GateTable(), m); len(f) > 0 {
		t.Errorf("%d:\n%s", len(f), strings.Join(f, "\n"))
	}
	extra := GateTable()
	extra[0].Rows = append(extra[0].Rows, Row{ID: "no-such-check", Kind: KindLead})
	if got := strings.Join(mapFaults(extra, m), ";"); got != "planning: the map has no check no-such-check" {
		t.Errorf("a row the map does not know: %q", got)
	}
	short := GateTable()
	short[0].Rows = short[0].Rows[1:]
	if got := strings.Join(mapFaults(short, m), ";"); got != "planning: no row for 1" {
		t.Errorf("a check with no row: %q", got)
	}
	other := GateTable()
	other[1].Rows = append(other[1].Rows, Row{ID: "18", Kind: KindScript})
	if got := strings.Join(mapFaults(other, m), ";"); got != "story: the map does not give 18 to story" {
		t.Errorf("a row of another gate type: %q", got)
	}
}

func TestReplacedRowsNameVerbs(t *testing.T) {
	verbs := map[string]bool{}
	for _, v := range verbTable() {
		verbs["ai-dlc "+v.Name] = true
	}
	faults := func(rows []base.Replacement) (out []string) {
		for _, r := range rows {
			if r.Verb == "" && r.Note == "" || r.Verb != "" && !verbs[r.Verb] {
				out = append(out, r.Old+" "+r.Form)
			}
		}
		return out
	}
	if f := faults(replacedRows()); len(f) > 0 {
		t.Errorf("rows that name no verb of this package: %v", f)
	}
	if len(faults([]base.Replacement{{Old: "o", Verb: "ai-dlc gate arm"}})) != 1 || len(faults([]base.Replacement{{Old: "o", Verb: "ai-dlc " + ArmsVerb}})) != 0 {
		t.Error("the test does not tell a verb from a word that is none")
	}
}

// TestTableRows holds every row a rule answers to its rule, its arguments and its SKIP words, as testdata/table.tsv
// spells them: gate, row, rule, the row whose rule answers it, arguments, words.
func TestTableRows(t *testing.T) {
	data, err := os.ReadFile("testdata/table.tsv")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSuffix(strings.NewReplacer("{OUT}", outDir, "{PENDING}", pendingFile).Replace(string(data)), "\n"), "\n")
	n := 0
	for _, g := range GateTable() {
		for _, r := range g.Rows {
			if r.Kind != KindScript && r.Kind != KindMulti {
				continue
			}
			got := strings.Join([]string{g.ID, r.ID, r.Rule, r.From, strings.Join(r.Args, " "), strings.Join(r.Skips, ",")}, "\t")
			if n >= len(want) || got != want[n] {
				t.Fatalf("row %d is\n%s", n+1, got)
			}
			n++
		}
	}
	if n != len(want) || n < 50 {
		t.Errorf("%d rows, want %d", n, len(want))
	}
}
