package record

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const (
	advisorOn      = `{"type":"attachment","attachment":{"type":"advisor_tool"}}`
	advisorAdd     = `{"type":"attachment","attachment":{"type":"deferred_tools_delta","addedNames":["x","mcp__advisor__consult"]}}`
	advisorRemove  = `{"type":"attachment","attachment":{"type":"deferred_tools_delta","removedNames":["mcp__advisor__consult"]}}`
	advisorCall    = `{"type":"server_tool_use","name":"advisor"}`
	advisorAsk     = `{"type":"tool_use","name":"mcp__advisor__consult","id":"c1"}`
	advisorUnavail = `{"type":"advisor_tool_result","content":{"error_code":"unavailable"}}`
)

func advisorLine(kind, model string, blocks ...string) string {
	return `{"type":"` + kind + `","message":{"model":"` + model + `","content":[` + strings.Join(blocks, ",") + `]}}`
}

// One case per rule and its nearest opposite. want is "grant attempt result consult roster held", as the jq
// program in advisorProgram prints it.
var advisorCases = []struct {
	label string
	lines []string
	want  string
}{
	{"nothing", []string{`{"type":"user","message":{"content":"hi"}}`}, "none 0 - 0 none 0"},
	{"granted", []string{advisorOn}, "on 0 - 0 none 0"},
	{"granted, available true, added", []string{`{"type":"attachment","attachment":{"type":"advisor_tool","available":true,"toolChange":"add"}}`}, "on 0 - 0 none 0"},
	{"available null is granted", []string{`{"type":"attachment","attachment":{"type":"advisor_tool","available":null}}`}, "on 0 - 0 none 0"},
	{"available false", []string{advisorOn, `{"type":"attachment","attachment":{"type":"advisor_tool","available":false}}`}, "off 0 - 0 none 0"},
	{"removed", []string{advisorOn, `{"type":"attachment","attachment":{"type":"advisor_tool","toolChange":"remove"}}`}, "off 0 - 0 none 0"},
	{"granted again", []string{`{"type":"attachment","attachment":{"type":"advisor_tool","available":false}}`, advisorOn}, "on 0 - 0 none 0"},
	{"an attachment on another line type", []string{`{"type":"user","attachment":{"type":"advisor_tool"}}`}, "none 0 - 0 none 0"},
	{"an attachment of another type", []string{`{"type":"attachment","attachment":{"type":"file"}}`, `{"type":"attachment","attachment":"advisor_tool"}`}, "none 0 - 0 none 0"},
	{"a foreign model voids it", []string{advisorOn, advisorLine("assistant", "gpt-9")}, "off 0 - 0 none 0"},
	{"a foreign model before the grant does not", []string{advisorLine("assistant", "gpt-9"), advisorOn}, "on 0 - 0 none 0"},
	{"a voided grant is not restored by our model", []string{advisorOn, advisorLine("assistant", "gpt-9"), advisorLine("assistant", "claude-x")}, "off 0 - 0 none 0"},
	{"a voided grant is restored by a grant", []string{advisorOn, advisorLine("assistant", "gpt-9"), advisorOn}, "on 0 - 0 none 0"},
	{"our models leave it", []string{advisorOn, advisorLine("assistant", "claude-x"), advisorLine("assistant", "us.OPUS-9"), advisorLine("assistant", "Sonnet"), advisorLine("assistant", "haiku"), advisorLine("assistant", "Fable-5")}, "on 0 - 0 none 0"},
	{"no model, or the synthetic one, leaves it", []string{advisorOn, advisorLine("assistant", ""), advisorLine("assistant", "<synthetic>"), `{"type":"assistant","message":{"model":7}}`, `{"type":"assistant","message":"x"}`}, "on 0 - 0 none 0"},
	{"a foreign model on a user line leaves it", []string{advisorOn, advisorLine("user", "gpt-9")}, "on 0 - 0 none 0"},
	{"a foreign model with no grant", []string{advisorLine("assistant", "gpt-9")}, "none 0 - 0 none 0"},
	{"the roster lists the consult", []string{advisorAdd}, "none 0 - 0 listed 1"},
	{"the roster removed it", []string{advisorAdd, advisorRemove, advisorLine("assistant", "claude", advisorAsk)}, "none 0 - 3 removed 0"},
	{"one line removes and adds it", []string{`{"type":"attachment","attachment":{"type":"deferred_tools_delta","addedNames":["mcp__advisor__consult"],"removedNames":["mcp__advisor__consult"]}}`}, "none 0 - 0 listed 1"},
	{"a roster naming others", []string{`{"type":"attachment","attachment":{"type":"deferred_tools_delta","addedNames":["mcp__advisor__consult2"],"removedNames":null}}`, `{"type":"attachment","attachment":{"type":"deferred_tools_delta","addedNames":"mcp__advisor__consult"}}`}, "none 0 - 0 none 0"},
	{"a consult with no roster line holds it", []string{advisorLine("assistant", "claude", advisorAsk)}, "none 0 - 1 none 1"},
	{"attempt, answer", []string{advisorLine("assistant", "claude", advisorCall, `{"type":"advisor_tool_result","content":{"text":"x"}}`)}, "none 1 R 0 none 0"},
	{"unavailable", []string{advisorLine("assistant", "claude", advisorCall, advisorUnavail)}, "none 1 U 0 none 0"},
	{"unavailable, then an answer", []string{advisorLine("assistant", "claude", advisorUnavail), advisorLine("assistant", "claude", `{"type":"advisor_tool_result","content":[1]}`)}, "none 0 R 0 none 0"},
	{"another error is an answer", []string{advisorLine("assistant", "claude", `{"type":"advisor_tool_result","content":{"error_code":"overloaded"}}`)}, "none 0 R 0 none 0"},
	{"the last attempt and consult", []string{advisorLine("assistant", "claude", advisorCall, advisorAsk), advisorLine("assistant", "claude", advisorAsk), advisorLine("assistant", "claude", advisorCall)}, "none 3 - 2 none 1"},
	{"other tools of the same names", []string{advisorLine("assistant", "claude", `{"type":"tool_use","name":"advisor"}`, `{"type":"server_tool_use","name":"mcp__advisor__consult"}`, `7`)}, "none 0 - 0 none 0"},
	{"a user line credits no attempt", []string{advisorLine("user", "", advisorCall, advisorAsk, advisorUnavail)}, "none 0 - 0 none 0"},
	{"a blob copy credits nothing", []string{advisorLine("assistant", "claude", advisorCall), advisorLine("api-request-blob", "gpt-9", advisorCall, advisorAsk, advisorUnavail)}, "none 1 - 0 none 0"},
	{"a sidechain line counts", []string{strings.Replace(advisorLine("assistant", "claude", advisorCall), `{`, `{"isSidechain":true,`, 1)}, "none 1 - 0 none 0"},
	{"a bad line is passed over", []string{advisorOn, `{"type":"attachment","atta`, `[]`, advisorLine("assistant", "claude", advisorCall)}, "on 4 - 0 none 0"},
}

func advisorSpell(s AdvisorState) string {
	held := 0
	if s.Held() {
		held = 1
	}
	return fmt.Sprintf("%s %d %s %d %s %d", [...]string{"none", "on", "off"}[s.Grant], s.Attempt,
		[...]string{"-", "R", "U"}[s.Result], s.Consult, [...]string{"none", "listed", "removed"}[s.Roster], held)
}

func TestAdvisorFold(t *testing.T) {
	for _, c := range advisorCases {
		for _, opt := range []TranscriptOptions{{}, {DropBlobs: true}} {
			lines, _ := TranscriptParse([]byte(strings.Join(c.lines, "\n")+"\n"), opt)
			if got := advisorSpell(AdvisorFold(lines)); got != c.want {
				t.Errorf("%s (%+v): %q, want %q", c.label, opt, got, c.want)
			}
		}
	}
}

func TestAdvisorBlocks(t *testing.T) {
	kinds := func(kind string) string {
		lines, _ := TranscriptParse([]byte(advisorLine(kind, "", advisorCall, `{"type":"tool_result","tool_use_id":"x"}`, `{"type":"text"}`)), TranscriptOptions{})
		var out []string
		for _, b := range AdvisorBlocks(lines[0]) {
			out = append(out, b.Type)
		}
		return strings.Join(out, " ")
	}
	for kind, want := range map[string]string{"assistant": "server_tool_use text", "user": "tool_result", "system": "", "api-request-blob": ""} {
		if got := kinds(kind); got != want {
			t.Errorf("%s: %q", kind, got)
		}
	}
}

// advisorProgram folds as the two gates do, with the shell library's own definitions.
const advisorProgram = `. "$1"; [ -n "$ADV_DETECT_JQ" ] || exit 9
jq -n -R -r "$ADV_DETECT_JQ"'
  reduce (inputs | (fromjson? // empty) as $l | select(($l | type) == "object") | [input_line_number, $l]) as [$n, $l]
    ({grant: null, adv: 0, res: "-", roster: null, mcp: 0};
     (if $l.type == "assistant" then adv_model($l) else . end)
     | if adv_attach($l) then adv_fold($l)
       else reduce adv_blocks($l) as $b (.;
         if ($b | adv_attempt) then .adv = $n
         elif ($b | adv_res) != null then .res = ($b | adv_res)
         elif ($b | adv_consult) then .mcp = $n else . end) end)
  | "\(if .grant == null then "none" elif .grant then "on" else "off" end) \(.adv) \(.res) \(.mcp) \(if .roster == null then "none" elif .roster then "listed" else "removed" end) \(if adv_held then 1 else 0 end)"' "$2"`

func TestAdvisorAgainstShell(t *testing.T) {
	w, _ := basetest.World(t)
	lib := transcriptShell(t, w, "hooks", "ai-dlc-advisor-detect")
	for i, c := range advisorCases {
		p := transcriptWrite(t, fmt.Sprintf("%s/case%d.jsonl", w.Root, i), strings.Join(c.lines, "\n")+"\n")
		if got := strings.TrimSpace(transcriptBash(t, w, advisorProgram, nil, lib, p)); got != c.want {
			t.Errorf("%s: the shell answers %q, Go %q", c.label, got, c.want)
		}
	}
}
