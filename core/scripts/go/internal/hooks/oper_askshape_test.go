package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Tool inputs with no questions that can be read. Neither check objects to one.
var operAskUnreadable = []string{
	"", "{", "null", "[]", `"text"`, "7", "{}", `{"questions":null}`, `{"questions":"x"}`, `{"questions":{"a":{}}}`,
	`{"questions":[]}`, `{"questions":["Deploy window"]}`, `{"questions":[{"header":"Deploy window"},7]}`, `{"Questions":[{"header":"Deploy window"}]}`,
}

func operAskCall(t *testing.T, text string, descriptions []string, labels ...string) Answer {
	t.Helper()
	var options []map[string]string
	for i, l := range labels {
		o := map[string]string{"label": l}
		if i < len(descriptions) {
			o["description"] = descriptions[i]
		}
		options = append(options, o)
	}
	b, err := json.Marshal(map[string]any{"questions": []any{map[string]any{"header": "H", "question": text, "options": options}}})
	if err != nil {
		t.Fatal(err)
	}
	ans := OperAskShape(base.World{}, Payload{Event: evPre, ToolName: operAskTool, ToolInput: b})
	if ans.Allow != "" || ans.Message != "" || ans.Context != "" {
		t.Errorf("%q says more than a reason: %+v", text, ans)
	}
	return ans
}

func TestOperAskBadge(t *testing.T) {
	const r = "Yes (Recommended)"
	for _, tc := range []struct {
		name   string
		labels []string
		want   string // part of the reason; "" for none
	}{
		{"one", []string{r, "No"}, ""},
		{"one, alone in its label", []string{"(Recommended)", "No"}, ""},
		{"none", []string{"Yes", "No"}, "no option label ends"},
		{"no options", nil, "no option label ends"},
		{"two", []string{r, "No (Recommended)"}, "2 option labels"},
		{"small letters", []string{"Yes (recommended)", "No"}, "no option label ends"},
		{"in the middle", []string{"Yes (Recommended) now", "No"}, "no option label ends"},
		{"a space after", []string{r + " ", "No"}, "no option label ends"},
		{"a non-ASCII space after", []string{r + "\u00a0", "No"}, "no option label ends"},
		{"a tab after", []string{r + "\t", "No"}, "no option label ends"},
		{"a NUL after", []string{r + "\x00", "No"}, "no option label ends"},
		{"a line end after", []string{r + "\n", "No"}, "no option label ends"},
		{"one, and one with a line end after", []string{r, "No (Recommended)\n"}, "2 option labels"},
		{"a non-ASCII letter in it", []string{"Yes (R\u00e9commended)", "No"}, "no option label ends"},
		{"a line end before", []string{"Yes\n(Recommended)", "No"}, ""},
	} {
		deny := operAskCall(t, "a.md:1", nil, tc.labels...).Deny
		if (deny == "") != (tc.want == "") || !strings.Contains(deny, tc.want) || strings.Contains(deny, "no premise locator") {
			t.Errorf("%s: %q, want %q", tc.name, deny, tc.want)
		}
	}
	if d := operAskCall(t, "No premise: x", nil, "Yes", "No").Deny; !strings.Contains(d, "no option label ends") {
		t.Errorf("the closing line cleared the badge: %q", d)
	}
}

func TestOperAskLocator(t *testing.T) {
	far := strings.Repeat("\u00e9", 158)
	for _, tc := range []struct {
		text string
		ok   bool
	}{
		{"see src/a:12", true}, {"/:1", true}, {"see a.md:12", true}, {"see a.c:3", true}, {"see a-b_c.md:12", true},
		{"no file here", false}, {"at 12:30", false}, {"a.md", false}, {"a.md :12", false}, {"a.5:12", false}, {"src/a: 12", false},
		{"src/a\u00a0:12", false}, {"a.md\x00:12", false}, {"src/a\n:12", false}, {"src/\u00e9:12", false},
		{"a.md ~231", true}, {"a.md~231", true}, {"a.md ~231.", true}, {"a.md ~231, then", true}, {"a.md ~231,22", true},
		{"~231", false}, {"a.c ~231", false}, {"a.md 231", false}, {"a.md ~x", false}, {".md ~231", false},
		{"~231 a.md", false}, {"a.md\n~231", false}, {"a.md\r~231", true}, {"a.md\t~231", true}, {"a.md\x00~231", true},
		{"a.md ~12:30", false}, {"a.md ~231,224", false}, {"a.md ~231 KB", false}, {"a.md ~231KB", false}, {"a.md ~4k", false},
		{"a.md ~5 mins", false}, {"a.md ~5min", false}, {"a.md ~40%", false}, {"a.md ~40 %", false}, {"a.md ~900 bytes", false},
		{"a.md ~2 GiB", false}, {"a.md ~2 h.", false}, {"a.md ~3s", false}, {"a.md ~3 days", false}, {"a.md ~5\u00a0mins", false},
		{"a.md ~5\nmins", false}, {"a.md ~5\tms", false}, {"a.md ~5\u0085ms", false}, {"a.md ~5 m\u00e9", false},
		{"a.md ~5  mins", true}, {"a.md ~5 minsk", true}, {"a.md ~5 to 9", true}, {"a.md ~5 m_x", true}, {"a.md ~5 then ~4k", true}, {"a.md ~4k then ~5", true},
		{"a.md line 5", true}, {"a.md lines 5-9", true}, {"a.md, (line 5)", true}, {"a.md \u2014line 5", true}, {"a.md ~line 5", true},
		{"a.md line five", false}, {"a.md line  5", false}, {"a.md line\u00a05", false}, {"a.md Line 5", false}, {"a.md outline 5", false},
		{"a.md \u00e9line 5", false}, {"a.md e\u0301line 5", false}, {"a.md _line 5", false}, {"a.line 5", false}, {"line 5", false}, {"line 5 of a.md", false},
		{"a.md " + far + " ~5", true}, {"a.md " + far + "x ~5", false}, {"a.md " + far + " line 5", true}, {"a.md " + far + "x line 5", false},
		{"a.md " + far + "x b.md ~5", true},
		{"a.md\xff~5", true}, {"a\xff.md ~5", false},
	} {
		if got := operAskLocated(tc.text); got != tc.ok {
			t.Errorf("%q: %v, want %v", tc.text, got, tc.ok)
		}
	}
	// Each text stands alone: a name in one and a line in another are no locator.
	for _, tc := range []struct {
		text         string
		descriptions []string
		ok           bool
	}{
		{"Which?", []string{"x", "see a.md:3"}, true},
		{"In a.md?", []string{"at ~231"}, false},
		{"In a.md?", []string{"b.md ~231"}, true},
		{"At ~231?", []string{"in", "a.md"}, false},
	} {
		if d := operAskCall(t, tc.text, tc.descriptions, "Yes (Recommended)", "No").Deny; strings.Contains(d, "no premise locator") == tc.ok || strings.Contains(d, "no option label") {
			t.Errorf("%q %q: %q, want ok %v", tc.text, tc.descriptions, d, tc.ok)
		}
	}
}

func TestOperAskNoPremise(t *testing.T) {
	for _, tc := range []struct {
		text string
		ok   bool
	}{
		{"Which? No premise: a preference", true}, {"Which?\nNo premise: a preference\n\n", true}, {"No premise:x", true}, {"No premise: \u00e9t\u00e9", true},
		{"No premise: x\r\n", true}, {"No premise: No premise: ", true},
		{"No premise: a preference\nWhich?", false}, {"Which?", false}, {"no premise: x", false}, {"No premise x", false},
		{"No premise:", false}, {"No premise:  \n", false}, {"No premise:\nx", false}, {"No premise: \t", false}, {"No premise: \r", false},
		{"No premise: \u00a0", false}, {"No premise: \x00", false}, {"No premise: x\n\u00a0", false}, {"No\u00a0premise: x", false},
	} {
		if got := operAskNoPremise(tc.text); got != tc.ok {
			t.Errorf("%q: %v, want %v", tc.text, got, tc.ok)
		}
	}
}

func TestOperAskReason(t *testing.T) {
	in := `{"questions":[
	 {"header":"One","question":"a.md:1","options":[{"label":"Yes (Recommended)"},{"label":"No"}]},
	 {"header":"Two\n## x","question":"?","options":[{"label":"Yes"},null]},
	 {"header":false,"question":5},
	 {"header":"Four","question":"a.md:1","options":{"a":{"label":"x (Recommended)"},"b":{"label":"y (Recommended)"}}},
	 null]}`
	lines := strings.Split(OperAskShape(base.World{}, Payload{ToolName: operAskTool, ToolInput: json.RawMessage(in)}).Deny, "\n")
	want := []string{
		`ask-shape: question 2 "Two ## x": no option label`, `ask-shape: question 2 "Two ## x": no premise`,
		`ask-shape: question 3 "": no option label`, `ask-shape: question 3 "": no premise`,
		`ask-shape: question 4 "Four": 2 option labels`,
		`ask-shape: question 5 "": no option label`, `ask-shape: question 5 "": no premise`,
		"Nothing was asked:", "Both combine with",
	}
	if len(lines) != len(want) {
		t.Fatalf("%d lines, want %d: %q", len(lines), len(want), lines)
	}
	for i, l := range lines {
		if !strings.HasPrefix(l, want[i]) {
			t.Errorf("line %d: %q, want %q", i, l, want[i])
		}
	}
}

func TestOperAskNoObjection(t *testing.T) {
	for _, in := range append([]string{`{"questions":[{"options":"x"}]}`, `{"questions":[{"options":["x"]}]}`, `{"questions":[{"options":7}]}`}, operAskUnreadable...) {
		if ans := OperAskShape(base.World{}, Payload{ToolName: operAskTool, ToolInput: json.RawMessage(in)}); !reflect.DeepEqual(ans, Answer{}) {
			t.Errorf("%q: %+v", in, ans)
		}
	}
	bare := json.RawMessage(`{"questions":[{}]}`)
	if ans := OperAskShape(base.World{}, Payload{ToolName: "Bash", ToolInput: bare}); !reflect.DeepEqual(ans, Answer{}) {
		t.Errorf("another tool: %+v", ans)
	}
	if OperAskShape(base.World{}, Payload{ToolName: operAskTool, ToolInput: bare}).Deny == "" {
		t.Error("the control was not refused")
	}
}

// The questions the programs and skills of the distribution have the lead ask, as the skills and the table of families
// write them.
func TestOperAskShippedQuestions(t *testing.T) {
	read := func(elem ...string) string {
		b, err := os.ReadFile(filepath.Join(append([]string{"..", "..", "..", "..", "skills"}, elem...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	one := func(text, pattern string) string {
		m := regexp.MustCompile(pattern).FindStringSubmatch(text)
		if m == nil {
			t.Fatalf("no text matches %s", pattern)
		}
		return m[1]
	}
	passes := func(text string, labels ...string) {
		t.Helper()
		if d := operAskCall(t, text, nil, labels...).Deny; d != "" {
			t.Errorf("%q %q: %s", text, labels, d)
		}
	}

	// The pull: each family's question with the locator the pull prints after it, in the form it printed when the shell did.
	const format = "%s (premise: %s)"
	skill := read("ai-dlc-update", "SKILL.md")
	report := one(skill, "row's line in\n`([^`]+)`")
	badge := one(skill, "Mark exactly one option\n`([^`]+)` at the end of its label")
	families := 0
	for _, l := range strings.Split(read("ai-dlc-update", "reconcile", "ask-families.tsv"), "\n") {
		if f := strings.Split(l, "\t"); !strings.HasPrefix(l, "#") && len(f) == 4 {
			families++
			q := strings.Replace(strings.Replace(format, "%s", f[3], 1), "%s", report+":1", 1)
			passes(q, "Keep "+badge, "Take")
			if operAskCall(t, f[3], nil, "Keep "+badge, "Take").Deny == "" {
				t.Errorf("%s passes with no locator", f[0])
			}
		}
	}
	if families < 4 {
		t.Errorf("read %d families", families)
	}
	// The update skill's own rule: a label the engine prints, with the badge after it, and path:line.
	passes("Re-approve? ("+report+":7)", "Re-approve 0123456789ab, run apply"+one(skill, "is offered with `([^`]+)` appended"), "Stop")

	// The setup skill's question as written, with its first two options.
	setup := read("ai-dlc-setup", "SKILL.md")
	block := one(setup, `(?s)(> \*\*Which API provider.*?\n)\n`)
	var bold []string
	for _, m := range regexp.MustCompile(`\*\*(.+?)\*\*`).FindAllStringSubmatch(block, -1) {
		bold = append(bold, m[1])
	}
	if len(bold) < 3 {
		t.Fatalf("the setup question reads %q", bold)
	}
	passes(bold[0], bold[1:]...)
}

func TestOperAskFrame(t *testing.T) {
	for name, want := range map[string]string{"PreToolUse-AskUserQuestion": "", "PreToolUse-AskUserQuestion-no-badge": "deny"} {
		w, c, _ := frameWorld(t)
		frameSet(t, "ask-shape", evPre, 1, OperAskShape)
		c.SetStdin(frameBytes(t, "built", name))
		if exit := frameMain(w, []string{evPre}); exit != 0 {
			t.Errorf("%s: exit %d", name, exit)
		}
		if got := frameStr(frameSpecOf(frameOne(t, c.Stdout())), "permissionDecision"); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
