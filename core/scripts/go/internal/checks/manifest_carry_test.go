package checks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// manifestTableRows is a gate table's rows, written here: one gate that holds a type's whole set.
var manifestTableRows = []checks.ManifestRow{{Gate: "story", GateType: "story", ID: "1", Kind: "judgment", Line: 4}}

const manifestState = "_bmad-" + "output/"

const manifestCarryRows = "| universal | 1, 2 |\n| planning | 5 |\n| story | 5, 7 |\n| implementation | 6 |\n| sprint-review | 7 |\n"

func manifestCarryWorld(t *testing.T, gate, mapText, roots string, opts ...basetest.Option) (base.World, string) {
	t.Helper()
	w, _ := basetest.World(t, opts...)
	dir := w.Root + "/core/"
	if w.Layout == base.Installed {
		dir = w.Root + "/.claude/"
	}
	schema, err := os.ReadFile(filepath.Join(adjudRepo(t), "core/schemas/pipeline-state-paths.json"))
	if err != nil {
		t.Fatal(err)
	}
	checksPut(t, dir+"schemas/pipeline-state-paths.json", string(schema))
	skill := dir + "skills/ai-dlc/"
	checksPut(t, skill+manifestStep, gate)
	checksPut(t, skill+"enforcement-map.yaml", mapText)
	if roots != "" {
		checksPut(t, skill+"extensions/gate-read-roots.json", roots)
	}
	return w, skill
}

// gm4 is the texts of the carry declaration's findings, one a line.
func manifestGM4(found []base.Finding) string {
	var out []string
	for _, f := range found {
		if f.Rule == checks.ManifestRuleGM4 {
			out = append(out, f.Text)
		}
	}
	return strings.Join(out, "\n")
}

func TestManifestCarryDeclarations(t *testing.T) {
	basetest.Beside(t)
	gate := manifestGate(manifestCarryRows, "1", "2", "5", "6", "7")
	row := func(id, keys string) string { return "checks:\n  - id: \"" + id + "\"\n    adjudication: llm\n" + keys }
	carry := "    carry_by_gate: [story]\n"
	excluded := "carry_exclude: [" + manifestState + "gate-log.md, " + manifestState + ".beats/**]\n"
	names := func(id, words string) string {
		return strings.Replace(gate, "text of "+id+"\n", "reads "+words+"\n", 1)
	}
	for _, c := range []struct{ label, gate, m, roots, says string }{
		{"a check that carries", gate, row("5", "    carry_by_gate: [planning, story]\n"), "", ""},
		{"no declaration", gate, row("5", "    carry: never\n"), "", ""},
		{"roots", gate, row("5", carry), `{"story": ["a/{sprint}/**", "b/*"]}`, ""},
		{"class script", gate, "checks:\n  - id: \"5\"\n    adjudication: script\n" + carry, "", "its class is \"script\", not llm"},
		{"class script at the gate", gate, row("5", carry+"    adjudication_by_gate: {story: script}\n"), "", "its class is \"script\", not llm"},
		{"class script at another gate", gate, row("5", carry+"    adjudication_by_gate: {implementation: script}\n"), "", ""},
		{"class llm at the gate alone", gate, "checks:\n  - id: \"5\"\n    adjudication: script\n    adjudication_by_gate: {story: llm}\n" + carry, "", ""},
		{"another gate type", gate, row("6", "    carry_by_gate: [implementation]\n"), "", "only planning, story and sprint-review carry"},
		{"no gate type", gate, row("5", "    carry_by_gate: []\n"), "", "names no gate type"},
		{"never, and a declaration", gate, row("5", carry+"    carry: never\n"), "", "marked `carry: never`"},
		{"a unit's declaration", gate, row("5", "") + "non_catalog_units:\n  - id: \"7\"\n    adjudication: script\n" + carry, "", "check 7: carry_by_gate names story, where its class"},
		{"a check the gate does not load", gate, row("6", carry), "", "cannot be located at story"},
		{"a check no gate loads", gate, row("99", carry), "", "cannot be located at story"},
		{"text that names an excluded file", names("5", "the gate-log file"), row("5", carry) + excluded, "", "its text names gate-log (carry_exclude"},
		{"text that names an excluded directory", names("5", ".beats/x"), row("5", carry) + excluded, "", "its text names .beats/ (carry_exclude"},
		{"text that names the directory's word", names("5", ".beats"), row("5", carry) + excluded, "", ""},
		{"another check's text", names("2", "the gate-log file"), row("5", carry) + excluded, "", ""},
		{"the next check's text", names("7", "the gate-log file"), row("5", carry) + excluded, "", ""},
		{"the text before the checks", strings.Replace(gate, "# Gate Validation\n", "# Gate Validation\ngate-log\n", 1), row("1", carry) + excluded, "", ""},
		{"a member that is all pattern", gate, row("5", carry) + "carry_exclude: [a/**, \"*.md\"]\n", "", "has no literal name"},
		{"roots of another gate type", gate, row("5", carry), `{"retro": ["a"]}`, "read_roots names retro"},
		{"roots that are none", gate, row("5", carry), `{"story": []}`, "lists no root for story"},
		{"roots in the map", gate, row("5", carry) + "read_roots:\n  retro: [a]\n", "", "read_roots names retro"},
		{"roots in the map, replaced", gate, row("5", carry) + "read_roots:\n  story: [/a]\n", `{"story": ["a"]}`, ""},
		{"an absolute root", gate, row("5", carry), `{"story": ["/a"]}`, `root "/a" for story is not a path from the project root`},
		{"a root that climbs", gate, row("5", carry), `{"story": ["a/../b"]}`, "is not a path from the project root"},
		{"a name with two dots", gate, row("5", carry), `{"story": ["a/..b"]}`, ""},
		{"another token", gate, row("5", carry), `{"story": ["a/{epic}"]}`, "only {sprint} as a token"},
		{"a brace left open", gate, row("5", carry), `{"story": ["a/{sprint}}"]}`, "only {sprint} as a token"},
		{"a tree inside a root", gate, row("5", carry), `{"story": ["a/**/b"]}`, "uses ** other than as a last /**"},
		{"roots that are a list", gate, row("5", carry), `["a"]`, "not an object of string lists"},
		{"roots that hold no text", gate, row("5", carry), `{"story": [""]}`, "not an object of string lists"},
		{"roots that are null", gate, row("5", carry), `{"story": null}`, "not an object of string lists"},
		{"roots that are cut off", gate, row("5", carry), `{"story": ["a"]`, "not an object of string lists"},
	} {
		w, _ := manifestCarryWorld(t, c.gate, c.m, c.roots)
		found, err := checks.ManifestCarry(w, "", manifestTableRows)
		if err != nil {
			t.Errorf("%s: %v", c.label, err)
			continue
		}
		if got := manifestGM4(found); strings.Contains(got, "\n") || (c.says == "") != (got == "") || !strings.Contains(got, c.says) {
			t.Errorf("%s: %q, want %q", c.label, got, c.says)
		}
	}
	for _, id := range []string{"3", "3a"} {
		w, _ := manifestCarryWorld(t, manifestGate("| universal | "+id+" |\n| story | 5 |\n", id, "5"), row(id, carry), "")
		if found, err := checks.ManifestCarry(w, "", manifestTableRows); err != nil || manifestGM4(found) != "check "+id+" declares carry_by_gate; it is never carried" {
			t.Errorf("check %s: %q, %v", id, manifestGM4(found), err)
		}
	}
}

// The files of the tree this is built in pass both decisions, in both layouts.
func TestManifestCarryRealFiles(t *testing.T) {
	read := func(name string) string {
		text, err := os.ReadFile(filepath.Join(adjudRepo(t), "core/skills/ai-dlc", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	gate, mapText := read(manifestStep), read("enforcement-map.yaml")
	for name, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		w, skill := manifestCarryWorld(t, gate, mapText, "", opts...)
		if found, err := checks.ManifestCarry(w, "", manifestTableRows); err != nil || len(found) != 0 {
			t.Errorf("%s: %+v, %v", name, found, err)
		}
		// A real check that carries and is made to name the gate log is found.
		checksPut(t, skill+manifestStep, strings.Replace(gate, manifestAnchorLine("1"), manifestAnchorLine("1")+"see gate-log\n", 1))
		if found, err := checks.ManifestCarry(w, "", manifestTableRows); err != nil || len(found) != 1 || !strings.Contains(manifestGM4(found), "check 1 ") {
			t.Errorf("%s, check 1 names the gate log: %+v, %v", name, found, err)
		}
	}
}

func TestManifestCarryNoVerdict(t *testing.T) {
	gate, m := manifestGate(manifestCarryRows, "1", "2", "5", "6", "7"), "checks:\n  - id: \"5\"\n"
	for label, spoil := range map[string]func(w base.World, skill string) (string, []checks.ManifestRow){
		"no table row": func(base.World, string) (string, []checks.ManifestRow) { return "", nil },
		"a file elsewhere": func(w base.World, _ string) (string, []checks.ManifestRow) {
			return w.Root + "/x.md", manifestTableRows
		},
		"no map": func(_ base.World, s string) (string, []checks.ManifestRow) {
			os.Remove(s + "enforcement-map.yaml")
			return "", manifestTableRows
		},
		"no gate file": func(_ base.World, s string) (string, []checks.ManifestRow) {
			os.Remove(s + manifestStep)
			return "", manifestTableRows
		},
		"no schema": func(w base.World, _ string) (string, []checks.ManifestRow) {
			os.RemoveAll(w.Root + "/core/schemas")
			return "", manifestTableRows
		},
		"roots a directory": func(_ base.World, s string) (string, []checks.ManifestRow) {
			os.MkdirAll(s+"extensions/gate-read-roots.json", 0o755)
			return "", manifestTableRows
		},
	} {
		w, skill := manifestCarryWorld(t, gate, m, "")
		if _, err := checks.ManifestCarry(w, "", manifestTableRows); err != nil {
			t.Fatalf("%s: before: %v", label, err)
		}
		file, rows := spoil(w, skill)
		if found, err := checks.ManifestCarry(w, file, rows); err == nil {
			t.Errorf("%s: an answer: %+v", label, found)
		}
	}
	plan := func(string, []string) (record.GateslicePlanResult, error) { return record.GateslicePlanResult{}, nil }
	for label, in := range map[string]checks.ManifestCarryInput{
		"no row":  {Map: checks.AdjudMap{Checks: make([]checks.AdjudMapCheck, 1)}, Plan: plan},
		"no map":  {Rows: manifestTableRows, Plan: plan},
		"no plan": {Rows: manifestTableRows, Map: checks.AdjudMap{Checks: make([]checks.AdjudMapCheck, 1)}},
	} {
		if found, err := checks.ManifestCarryFindings(in); err == nil {
			t.Errorf("%s: an answer: %+v", label, found)
		}
	}
}

func TestManifestCarryBind(t *testing.T) {
	schema, err := os.ReadFile(filepath.Join(adjudRepo(t), "core/schemas/pipeline-state-paths.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := checks.AdjudReadMap(base.World{FS: base.OSFS("/")}, filepath.Join(adjudRepo(t), adjudMapFile))
	if err != nil {
		t.Fatal(err)
	}
	real := string(schema)
	without := func(member string) []string {
		var out []string
		for _, e := range m.CarryExclude {
			if e != member {
				out = append(out, e)
			}
		}
		if len(out) == len(m.CarryExclude) {
			t.Fatalf("%s is no member", member)
		}
		return out
	}
	add := func(entry string) string { return strings.Replace(real, `"paths": [`, `"paths": [`+entry+`,`, 1) }
	for _, c := range []struct {
		label  string
		member []string
		schema string
		says   string
	}{
		{"the real files", m.CarryExclude, real, ""},
		{"a transient path left out", without(manifestState + "gate-run/**"), real, "gate-run/** is not a carry_exclude member"},
		{"a member of no transient path", append(without(manifestState+"gate-run/**"), manifestState+"gate-run/**", "x.md"), real, "member x.md is no transient path"},
		{"a new transient path", m.CarryExclude, add(`{"name": "x", "transient": true, "ignore": "x/"}`), "path x/** is not a carry_exclude member"},
		{"a new durable path", m.CarryExclude, add(`{"name": "x", "transient": false, "ignore": "x/"}`), ""},
		{"a transient path with no pattern", m.CarryExclude, add(`{"name": "x", "transient": true}`), "path x declares no ignore pattern"},
		{"an exception that names no member", without(manifestState + "spawn-ledger.jsonl"), real, "(a member, not transient) names no difference"},
		{"an exception that is a member", append(without(manifestState+"gate-run/**"), manifestState+"gate-run/**", manifestState+"retro-artifacts/**"), real, "(transient, not a member) names no difference"},
		{"no transient entry", m.CarryExclude, `{"paths": [{"name": "x", "transient": false}]}`, "does not parse"},
		{"an entry that is null", m.CarryExclude, add("null"), "does not parse"},
		{"no paths", m.CarryExclude, `{}`, "does not parse"},
		{"a schema cut off", m.CarryExclude, real[:len(real)/2], "does not parse"},
	} {
		found, err := checks.ManifestCarryBind(manifestTableRows, c.member, "schema.json", []byte(c.schema))
		if err != nil {
			t.Errorf("%s: %v", c.label, err)
			continue
		}
		if c.says == "" && len(found) == 0 {
			continue
		}
		if c.says == "" || len(found) != 1 || !strings.Contains(found[0].Text, c.says) || found[0].Rule != checks.ManifestRuleCarryBind {
			t.Errorf("%s: %+v, want %q", c.label, found, c.says)
		}
	}
	if _, err := checks.ManifestCarryBind(nil, m.CarryExclude, "schema.json", schema); err == nil {
		t.Error("an empty gate table was judged")
	}
}
