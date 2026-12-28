package gate

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const tableOverride = "core/skills/ai-dlc/overrides/ours.md"

func TestCheckTable(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		w, c := armsProject(t, opts...)
		if res := CheckTable(w, nil); res.Exit != 0 || res.Values["examined"] != "156" || !strings.Contains(c.Stdout(), "PASS 156 row(s) of 6 gate(s)") {
			t.Errorf("%s: %+v %s", name, res, c.Stderr())
		}
	}
	// The project's override takes one check out of the retro gate and gives it one no gate has.
	w, _ := armsProject(t)
	data, err := os.ReadFile(w.Root + "/core/skills/ai-dlc/steps/gate-validation" + ".md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(data), "GATE_MANIFEST v1")
	block, _, _ := strings.Cut(rest, "GATE_MANIFEST_END")
	changed := strings.Replace(block, "core-layer-immutability", "1c", 1)
	if changed == block {
		t.Fatal("the manifest has no such check")
	}
	armsPutOurs(t, w, tableOverride, "---\nshadows: steps/gate-validation.md\n---\n<!-- GATE_MANIFEST v1"+changed+"GATE_MANIFEST_END -->\n")
	res := CheckTable(w, nil)
	var got []string
	for _, f := range res.Findings {
		if got = append(got, f.Text); f.Rule != CheckTableRule {
			t.Errorf("the rule %q: %+v", f.Rule, f)
		}
	}
	if res.Exit != 1 || !strings.Contains(strings.Join(got, "\n"), "gate retro: check 1c of the manifest has no row") ||
		!strings.Contains(strings.Join(got, "\n"), "gate retro: row core-layer-immutability is no check the manifest names at retro") {
		t.Errorf("%+v", res)
	}
	for _, args := range [][]string{{"--x"}, {"a", "b"}, {""}, {"no/such/steps/gate-validation" + ".md"}} {
		if res := CheckTable(w, args); res.Exit != 2 {
			t.Errorf("%q: %+v", args, res)
		}
	}
}

func TestCheckTableFindings(t *testing.T) {
	m := trackedMap(t)
	find := func(g GateRows, required ...string) (out []string) {
		for _, f := range tableFindings(g, required, m) {
			out = append(out, strings.TrimPrefix(f.Text, "gate g: "))
		}
		return out
	}
	for name, c := range map[string]struct {
		row  Row
		want string
	}{
		"agrees":             {Row{ID: "1", Kind: KindJudgment}, ""},
		"the wrong kind":     {Row{ID: "1", Kind: KindLead}, `row 1 is of kind lead and its class at story is "llm", which takes judgment`},
		"not in the map":     {Row{ID: "zz", Kind: KindLead}, "row zz is not in the enforcement map"},
		"a class of its own": {Row{ID: "4", Kind: KindJudgment}, ""},
	} {
		if got := strings.Join(find(GateRows{ID: "g", Type: "story", Rows: []Row{c.row}}, c.row.ID), "|"); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := strings.Join(find(GateRows{ID: "g", Type: "implementation", Rows: []Row{{ID: "4", Kind: KindJudgment}}}, "4"), "|"); !strings.Contains(got, "row 4 is of kind judgment") {
		t.Errorf("a class that is another at implementation: %q", got)
	}
	if got := strings.Join(find(GateRows{ID: "g", Type: "story", Rows: []Row{{ID: "1", Kind: KindJudgment}}}, "2"), "|"); got != "row 1 is no check the manifest names at story" {
		t.Errorf("%q", got)
	}
}

// TestCheckTableCarry: a finding on what a check may carry is this verb's finding too.
func TestCheckTableCarry(t *testing.T) {
	for text, want := range map[string]int{`{"story":["docs"]}`: 0, `{"retro":["docs"]}`: 1} {
		w, _ := armsProject(t)
		armsPutOurs(t, w, "core/skills/ai-dlc/extensions/gate-read-roots.json", text)
		if res := CheckTable(w, nil); res.Exit != want || len(res.Findings) != want {
			t.Errorf("%s: %+v", text, res)
		}
	}
}
