package record

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func gatesliceMark(id string) string { return "<!-- CHECK_LOADED: " + id + " -->" }

// gatesliceGate is a gate file: the table's rows, then one check of four lines for each id.
func gatesliceGate(rows string, ids ...string) string {
	s := "# Gate\n\n<!-- " + gatesliceBegin + " -->\n| Gate type | Required checks |\n|---|---|\n" + rows +
		"<!-- " + gatesliceEnd + " -->\nInline " + gatesliceMark("99") + " is prose.\n"
	for _, id := range ids {
		s += "### " + id + ". Title\n" + gatesliceMark(id) + "\nbody\n\n"
	}
	return s
}

const gatesliceTestRows = "| universal | 1, 2 |\n| planning | 7 |\n| story | 2, 9 |\n"

func gatesliceTestPlan(t *testing.T, text, gateType string, done []string, ext, ovr []gatesliceLayer) GateslicePlanResult {
	t.Helper()
	p, err := gateslicePlan("s/steps/g.md", text, gateType, done, ext, ovr)
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	return p
}

func TestGatesliceWindows(t *testing.T) {
	// The preamble is lines 1-10 for three rows; each check is four lines from there.
	text := gatesliceGate(gatesliceTestRows, "1", "2", "7", "9")
	for _, c := range []struct {
		name, gateType string
		done           []string
		want           []GatesliceRead
		planned        []string
		warnings       int
	}{
		{"planning", "planning", nil, []GatesliceRead{{1, 22, []string{"1", "2", "7"}}}, []string{"1", "2", "7"}, 0},
		{"last window ends one past the file", "story", nil, []GatesliceRead{{1, 18, []string{"1", "2"}}, {23, 5, []string{"9"}}}, []string{"1", "2", "9"}, 0},
		{"one done", "planning", []string{"1"}, []GatesliceRead{{1, 10, nil}, {15, 8, []string{"2", "7"}}}, []string{"2", "7"}, 0},
		{"another type's id", "planning", []string{"9"}, []GatesliceRead{{1, 22, []string{"1", "2", "7"}}}, []string{"1", "2", "7"}, 1},
		{"blank done", "planning", []string{"", " "}, []GatesliceRead{{1, 22, []string{"1", "2", "7"}}}, []string{"1", "2", "7"}, 0},
		{"everything done", "planning", []string{"7,2", " 1 "}, []GatesliceRead{{1, 10, nil}}, nil, 0},
	} {
		p := gatesliceTestPlan(t, text, c.gateType, c.done, nil, nil)
		if !reflect.DeepEqual(p.Reads, c.want) || !reflect.DeepEqual(p.Planned, c.planned) || len(p.Warnings) != c.warnings {
			t.Errorf("%s: reads %v, planned %v, warnings %q", c.name, p.Reads, p.Planned, p.Warnings)
		}
	}
}

func TestGatesliceRefusals(t *testing.T) {
	good := gatesliceGate(gatesliceTestRows, "1", "2", "7", "9")
	bearing := func(n string) gatesliceLayer {
		return gatesliceLayer{Path: "s/overrides/" + n, Entry: "overrides/" + n, Text: "shadows: steps/g.md#x\n" +
			gatesliceGate("| universal | 9 |\n| planning | 1 |\n")}
	}
	plain := gatesliceLayer{Path: "s/overrides/p.md", Entry: "overrides/p.md", Text: "shadows: steps/g.md\nno table\n"}
	other := bearing("o.md")
	other.Text = strings.Replace(other.Text, "steps/g.md", "steps/other.md", 1)
	for _, c := range []struct {
		name, text, gateType string
		ovr                  []gatesliceLayer
		want                 string // "" for a plan
	}{
		{"known type", good, "planning", nil, ""},
		{"unknown type", good, "plannin", nil, "unknown gate type 'plannin'"},
		{"universal", good, "universal", nil, "unknown gate type 'universal'"},
		{"anchor missing", gatesliceGate(gatesliceTestRows, "1", "2", "9"), "planning", nil, "1 required check(s) for gate type 'planning'"},
		{"anchor missing for another type", gatesliceGate(gatesliceTestRows, "1", "2", "9"), "story", nil, ""},
		{"anchor indented", strings.Replace(good, gatesliceMark("7"), " "+gatesliceMark("7"), 1), "planning", nil, "in s/steps/g.md: 7\n"},
		{"no anchor", gatesliceGate(gatesliceTestRows), "planning", nil, "no standalone"},
		{"no table", strings.Replace(good, gatesliceEnd, "x", 1), "planning", nil, "region in s/steps/g.md"},
		{"no rows", gatesliceGate("", "1"), "planning", nil, "parsed zero rows from core"},
		{"no universal row", gatesliceGate("| planning | 1 |\n", "1"), "planning", nil, "no 'universal' row"},
		{"one override with a table", good, "planning", []gatesliceLayer{bearing("a.md"), plain, other}, ""},
		{"two overrides with a table", good, "planning", []gatesliceLayer{bearing("a.md"), bearing("b.md")}, "    s/overrides/a.md\n    s/overrides/b.md\n"},
	} {
		p, err := gateslicePlan("s/steps/g.md", c.text, c.gateType, nil, nil, c.ovr)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: refused: %v", c.name, err)
		case c.want == "" && (len(p.Reads) == 0 || p.Reads[0].Offset != 1):
			t.Errorf("%s: the preamble is not the first window: %v", c.name, p.Reads)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want a refusal holding %q", c.name, err, c.want)
		case c.want != "" && len(p.Reads) != 0:
			t.Errorf("%s: a refusal carries windows: %v", c.name, p.Reads)
		}
	}
	p := gatesliceTestPlan(t, good, "planning", nil, nil, []gatesliceLayer{bearing("a.md")})
	if p.ManifestSource != "s/overrides/a.md" || !reflect.DeepEqual(p.Required, []string{"9", "1"}) {
		t.Errorf("an override's table: source %s, required %v", p.ManifestSource, p.Required)
	}
}

func TestGatesliceArmLines(t *testing.T) {
	const types = "<!-- GATE_TYPES: planning -->\n"
	for _, c := range []struct {
		name, after string // what follows the anchor on its line 4
		want        GatesliceExtCheck
	}{
		{"none", "body\n", GatesliceExtCheck{}},
		{"arm", "<!-- GATE_ARM: run x | native -->\n", GatesliceExtCheck{Arm: "run x", ArmLine: 5}},
		{"arm with skips, after types and a blank", types + "\n<!-- GATE_ARM: run x | native | skip=a,b-c -->\nbody\n",
			GatesliceExtCheck{Arm: "run x", Skip: []string{"a", "b-c"}, ArmLine: 7}},
		{"third line is prose about it", "one\n<!-- GATE_ARM: x | native -->\n", GatesliceExtCheck{}},
		{"indented", " <!-- GATE_ARM: x | native -->\n", GatesliceExtCheck{ArmError: "indented", ArmLine: 5}},
		{"no bar", "<!-- GATE_ARM: x native -->\n", GatesliceExtCheck{ArmError: "no-match", ArmLine: 5}},
		{"no arm", "<!-- GATE_ARM: | native -->\n", GatesliceExtCheck{ArmError: "no-match", ArmLine: 5}},
		{"count", "<!-- GATE_ARM: x | 3 -->\n", GatesliceExtCheck{ArmError: "count", ArmLine: 5}},
		{"types after", "<!-- GATE_ARM: x | native -->\n" + types, GatesliceExtCheck{ArmError: "order", ArmLine: 5}},
		{"types indented", " " + types + "<!-- GATE_ARM: x | native -->\n", GatesliceExtCheck{ArmError: "types-indented", ArmLine: 5}},
	} {
		text := "hooks: steps/g.md\ngate_types: [planning, story]\n### t\n" + gatesliceMark("X1") + "\n" + c.after
		ext := []gatesliceLayer{{Path: "s/extensions/e.md", Entry: "extensions/e.md", Text: text}}
		p := gatesliceTestPlan(t, gatesliceGate(gatesliceTestRows, "1", "2", "7", "9"), "planning", []string{"X1"}, ext, nil)
		c.want.ID, c.want.Entry = "X1", "extensions/e.md"
		if len(p.ExtensionChecks) != 1 || !reflect.DeepEqual(p.ExtensionChecks[0], c.want) {
			t.Errorf("%s: got %+v, want %+v", c.name, p.ExtensionChecks, c.want)
		}
		if !reflect.DeepEqual(p.ExtensionLoads, []GatesliceExtLoad{{"extensions/e.md", []string{"X1"}}}) {
			t.Errorf("%s: loads %v", c.name, p.ExtensionLoads)
		}
	}
}

func TestGatesliceExtensionTypes(t *testing.T) {
	for _, c := range []struct {
		hooks, entry, line string
		want               bool
	}{
		{"steps/g.md", "planning", "", true},
		{"steps/g.md#sec, other", `"[story, planning]"`, "", true},
		{"steps/g.md", "universal", "", true},
		{"steps/g.md", "story", "", false},
		{"steps/g.md", "", "", false},
		{"steps/other.md", "planning", "", false},
		{"steps/g.md", "story", "<!-- GATE_TYPES: planning -->\n", true},
		{"steps/g.md", "planning", "<!-- GATE_TYPES: story -->\n", false},
	} {
		text := "hooks: " + c.hooks + "\ngate_types: " + c.entry + "\n" + gatesliceMark("X1") + "\n" + c.line
		p := gatesliceTestPlan(t, gatesliceGate(gatesliceTestRows, "1", "2", "7", "9"), "planning", nil,
			[]gatesliceLayer{{Path: "s/extensions/e.md", Entry: "extensions/e.md", Text: text}}, nil)
		if got := len(p.ExtensionChecks) == 1; got != c.want {
			t.Errorf("%+v: selected %v", c, got)
		}
	}
}

func TestGatesliceArgs(t *testing.T) {
	req, format, err := gatesliceArgs([]string{"--format", "json", "--done", "1, 2,,", "--type", "x", "--file", "f", "--root", "r", "--type", "y"})
	if err != nil || format != "json" || !reflect.DeepEqual(req, GatesliceRequest{Type: "y", Root: "r", File: "f", Done: []string{"1", "2"}}) {
		t.Errorf("got %+v, %q, %v", req, format, err)
	}
	if req, format, err := gatesliceArgs([]string{"--done", ""}); err != nil || req.Done != nil || format != "plan" {
		t.Errorf("an empty done list: %+v, %q, %v", req, format, err)
	}
	for _, bad := range [][]string{{"--done"}, {"--type", "x", "--file"}, {"--type=x"}, {"x"}, {"--self-probe"}} {
		if _, _, err := gatesliceArgs(bad); err == nil || errors.Is(err, errGatesliceHelp) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, _, err := gatesliceArgs([]string{"--help"}); !errors.Is(err, errGatesliceHelp) {
		t.Errorf("--help: %v", err)
	}
	if gatesliceTypeGiven("") == nil || gatesliceTypeGiven("x") != nil {
		t.Error("the type is required, and any word is one")
	}
	if gatesliceFormatKnown("") == nil || gatesliceFormatKnown("JSON") == nil || gatesliceFormatKnown("json") != nil || gatesliceFormatKnown("plan") != nil {
		t.Error("the formats are plan and json")
	}
}

func TestGatesliceDirname(t *testing.T) {
	for in, want := range map[string]string{"a/steps/g.md": "a/steps", "./s/g.md": "./s", "g.md": ".", ".": ".", "": ".",
		"/g.md": "/", "/": "/", "a//b/": "a", "../x/y": "../x"} {
		if got := gatesliceDirname(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestGatesliceQuote(t *testing.T) {
	for in, want := range map[string]string{"x": "'x'", "it's": `"it's"`, `a'b"c`: `'a\'b"c'`, "a\nb\\": `'a\nb\\'`} {
		if got := gatesliceQuote(in); got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}

func TestGatesliceText(t *testing.T) {
	if got := fmt.Sprintf("%q", gatesliceText([]byte("a\r\nb\rc\nd\xff"))); got != `"a\nb\nc\nd`+"\ufffd"+`"` {
		t.Error(got)
	}
}
