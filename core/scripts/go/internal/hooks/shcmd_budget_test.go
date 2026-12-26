package hooks

import (
	"encoding/json"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// shcmdAsk runs the check on one Bash call: the payload is built from its fields and read as the frame does.
func shcmdAsk(t *testing.T, w base.World, input map[string]any, more ...string) Answer {
	t.Helper()
	m := map[string]any{"hook_event_name": evPre, "tool_name": "Bash", "tool_input": input}
	for i := 0; i+1 < len(more); i += 2 {
		m[more[i]] = more[i+1]
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		t.Fatal(err)
	}
	a := shcmdBudgetRow(w, p)
	if a.Allow != "" || a.Rewrite != nil || a.Feedback != "" || a.Terminal != "" || a.Context != "" {
		t.Errorf("the answer carries more than a reason or a message: %+v", a)
	}
	return a
}

func shcmdWants(t *testing.T, what, got string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(got, p) {
			t.Errorf("%s: %q is not in %q", what, p, got)
		}
	}
}

func TestShcmdBudgetRowIsAttached(t *testing.T) {
	for _, r := range FrameUnattached() {
		if strings.HasPrefix(r, "foreground-budget ") {
			t.Errorf("the row has no function: %s", r)
		}
	}
}

func TestShcmdBudgetTimeouts(t *testing.T) {
	w, c := basetest.World(t)
	for _, k := range []struct {
		timeout any
		env     string
		denied  bool
	}{
		{600000, "", true}, {120001, "", true}, {120000.2, "", true}, {120000, "", false}, {-5, "", false}, {"600000", "", false}, {nil, "", false},
		{300000, "600", false}, {90000, "60", true}, {90000, "0060", true}, {90000, "", false}, {json.Number("1e400"), "", true},
		{json.Number("1e12"), "", true}, {600000, "9000000000000000000", false},
	} {
		c.SetEnv(steer.BudgetEnv, k.env)
		a := shcmdAsk(t, w, map[string]any{"command": "make test", "timeout": k.timeout})
		if (a.Deny != "") != k.denied || a.Message != "" {
			t.Errorf("timeout %v with budget %q: %+v", k.timeout, k.env, a)
		}
	}
	c.SetEnv(steer.BudgetEnv, "")
	for name, in := range map[string]map[string]any{
		"no command": {"timeout": 600000}, "a command that is no string": {"command": 5, "timeout": 600000},
	} {
		if shcmdAsk(t, w, in).Deny == "" {
			t.Errorf("%s: a call over the budget goes through", name)
		}
	}
	if a := shcmdBudgetRow(w, Payload{ToolName: "Bash", ToolInput: json.RawMessage(`[1]`)}); a.Deny != "" {
		t.Errorf("an input that is no object: %+v", a)
	}
	if a := shcmdAsk(t, w, map[string]any{"command": shcmdTestWait + " &", "timeout": 600000}, "tool_name", "Read"); a.Deny != "" {
		t.Errorf("another tool: %+v", a)
	}
}

// A budget that cannot be read drops the budget's own refusals and no other.
func TestShcmdBudgetUnreadable(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	shapes := map[string]string{
		"waiter": shcmdTestWait + " x &", "repair beat": shcmdTestWait + " " + round.WaitCompleteRepairFlag + " x", "snapshot write": "echo x > " + shcmdTestSnap,
	}
	for _, bad := range []string{"2m", "-1", " 120", "99999999999999999999"} {
		c.SetEnv(steer.BudgetEnv, bad)
		for name, command := range shapes {
			if a := shcmdAsk(t, w, map[string]any{"command": command, "timeout": 600000}); a.Deny == "" || strings.Contains(a.Deny, "steering budget") {
				t.Errorf("budget %q, %s: %+v", bad, name, a)
			}
		}
		for _, who := range []string{"", "a1"} {
			a := shcmdAsk(t, w, map[string]any{"command": "sleep 90", "timeout": 600000}, "agent_id", who)
			if a.Deny != "" {
				t.Errorf("budget %q: refused: %s", bad, a.Deny)
			}
			shcmdWants(t, "message", a.Message, steer.BudgetEnv, bad)
		}
		if a := shcmdAsk(t, w, map[string]any{"command": "ls"}); a.Deny != "" || a.Message != "" {
			t.Errorf("budget %q: a call no budget holds gets a message: %s", bad, a.Message)
		}
	}
}

func TestShcmdBudgetIgnoresTheAuditsOtherLimits(t *testing.T) {
	w, c := basetest.World(t)
	c.SetEnv(steer.GraceEnv, "soon")
	c.SetEnv(steer.MaxBeatsEnv, "many")
	if a := shcmdAsk(t, w, map[string]any{"command": "make", "timeout": 600000}); a.Deny == "" || a.Message != "" {
		t.Errorf("over the budget: %+v", a)
	}
	if a := shcmdAsk(t, w, map[string]any{"command": "make", "timeout": 1000}); a.Deny != "" || a.Message != "" {
		t.Errorf("under the budget: %+v", a)
	}
}

// The three shapes are refused whatever the timeout, the caller and the background flag.
func TestShcmdBudgetShapesInEveryScope(t *testing.T) {
	w, _ := basetest.World(t)
	for _, command := range []string{shcmdTestWait + " x &", "echo x > " + shcmdTestSnap} {
		for _, in := range []map[string]any{
			{"command": command}, {"command": command, "timeout": 5000}, {"command": command, "timeout": 600000, "run_in_background": true},
		} {
			for _, who := range []string{"", "a1"} {
				if shcmdAsk(t, w, in, "agent_id", who).Deny == "" {
					t.Errorf("caller %q, %v goes through", who, in)
				}
			}
		}
	}
	repair := shcmdTestWait + " " + round.WaitCompleteRepairFlag + " x"
	for _, who := range []string{"", "a1"} {
		if shcmdAsk(t, w, map[string]any{"command": repair}, "agent_id", who).Deny == "" {
			t.Errorf("caller %q: a foreground repair beat goes through", who)
		}
		if a := shcmdAsk(t, w, map[string]any{"command": repair, "run_in_background": true}, "agent_id", who); a.Deny != "" {
			t.Errorf("caller %q: a background repair beat is refused: %s", who, a.Deny)
		}
	}
}

// A lone surrogate escape hides no refusal: the command is read with a replacement character there and refused for
// what it does. A call that nothing else refuses is refused for the escape itself; a whole pair, an escaped
// backslash before the same letters and a call of another tool are not.
func TestShcmdBudgetLoneSurrogate(t *testing.T) {
	w, _ := basetest.World(t)
	for _, k := range []struct {
		command, reason string
	}{
		{shcmdTestWait + " x & ", "backgrounds"}, {"echo x > " + shcmdTestSnap + " ", "writes"},
		{shcmdTestWait + " " + round.WaitCompleteRepairFlag + " ", "FOREGROUND"}, {"sleep 9 ", "steering budget"}, {"", "steering budget"},
	} {
		for _, esc := range []string{`\ud800`, `\uD800`, `\udc00`} {
			raw := `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"` + k.command + esc + `","timeout":600000}}`
			p, err := frameParse([]byte(raw))
			if err != nil {
				t.Fatalf("%s: %v", raw, err)
			}
			if text, _ := shcmdCommand(p); text != k.command+"\ufffd" {
				t.Errorf("the command reads %q", text)
			}
			shcmdWants(t, k.command, shcmdBudgetRow(w, p).Deny, k.reason)
		}
	}
}

func TestShcmdBudgetReasons(t *testing.T) {
	w, c := basetest.World(t)
	ask := func(command, who string) string {
		return shcmdAsk(t, w, map[string]any{"command": command, "timeout": 600000}, "agent_id", who).Deny
	}
	general, first, moved, poll := ask("make", ""), ask(shcmdBarePushText+"; echo", ""), ask("cd x; git push", ""), ask("sleep 90", "a1")
	shcmdWants(t, "general", general, "600000 ms", "120s", "the default", steer.VerbAudit, shcmdBackground, "at most 120000 ms")
	shcmdWants(t, "push", first, "starts with a git push", "`"+shcmdBarePushText+"`", "exit code")
	shcmdWants(t, "push behind a cd", moved, "`cd <path> && "+shcmdBarePushText+"`")
	shcmdWants(t, "poll", poll, "ITSELF in the foreground", round.WaitVerb+" "+round.WaitOwnJobFlag, round.WaitVerb+" "+round.WaitCompleteFlag, "SendMessage BLOCKED")
	for name, r := range map[string]string{"push": first, "push behind a cd": moved, "a subagent's chained push that polls": ask(shcmdBarePushText+"; sleep 90", "a1")} {
		if strings.Contains(r, "run_in_background") || strings.Contains(r, "at most") || r == "" {
			t.Errorf("%s: a remedy that breaks the push: %s", name, r)
		}
	}
	if strings.Contains(poll, "at most") || strings.Contains(general, "ITSELF") {
		t.Error("the lead's remedy and the subagent's are exchanged")
	}
	shcmdWants(t, "waiter", ask(shcmdTestWait+" &", ""), round.WaitVerb, "WITHOUT the `&`", shcmdBackground)
	shcmdWants(t, "repair", ask(shcmdTestWait+" "+round.WaitCompleteRepairFlag, ""), round.WaitCompleteRepairFlag, shcmdBackground, round.WaitStatusVerb)
	shcmdWants(t, "snapshot", ask("echo > "+shcmdTestSnap, ""), shcmdProgram+" "+record.SnapshotUpdateVerb, "Reading the snapshot by shell is not refused")
	c.SetEnv(steer.BudgetEnv, "60")
	shcmdWants(t, "a set budget", ask("make", ""), "60s", "("+steer.BudgetEnv+")", "at most 60000 ms")
}

// Every command a reason tells the caller to type is a verb the program has, with its registered form, or one
// of the words borrowed from a unit that is not built.
func TestShcmdBudgetReasonsNameLiveCommands(t *testing.T) {
	known := map[string]bool{}
	for _, v := range base.Verbs() {
		known[v.Name] = true
		if v.Name == record.SnapshotUpdateVerb && !strings.Contains(shcmdShapeReason(shcmdSnapshot), v.Name+" "+v.Usage) {
			t.Error("the snapshot reason does not carry the verb's registered form")
		}
	}
	if !known[steer.VerbAudit] || !known[record.SnapshotUpdateVerb] {
		t.Fatal("a verb the reasons name is not registered")
	}
	for _, words := range shcmdBorrowed {
		for _, v := range words {
			known[v] = true
		}
	}
	call := shcmdCall{Timeout: 600000, HasTimeout: true}
	all := []string{shcmdBudgetReason(call, shcmdNoPush, false, 120, false), shcmdBudgetReason(call, shcmdNoPush, true, 120, false),
		shcmdBudgetReason(call, shcmdPushFirst, false, 120, false), shcmdBudgetReason(call, shcmdPushMoved, false, 120, false)}
	for v := shcmdWaiter; v < shcmdBudgeted; v++ {
		all = append(all, shcmdShapeReason(v))
	}
	seen := 0
	for _, r := range all {
		if r == "" || strings.Contains(r, shcmdExt) {
			t.Errorf("an empty reason, or one naming a shell script: %q", r)
		}
		for _, after := range strings.Split(r, shcmdProgram+" ")[1:] {
			seen++
			w := base.FieldsBlank(strings.TrimRight(after, "`"))
			if len(w) < 2 || !known[strings.Trim(w[0]+" "+w[1], "`,;")] {
				t.Errorf("no such command: %.60q", after)
			}
		}
	}
	if seen < 4 {
		t.Errorf("only %d commands found in the reasons", seen)
	}
}

func TestShcmdBudgetLoneSurrogateAlone(t *testing.T) {
	w, _ := basetest.World(t)
	for _, k := range []struct {
		tool, command string
		deny          bool
	}{
		{"Bash", `ls \ud800`, true}, {"Bash", `ls \uDBFF`, true}, {"Bash", `ls \udc00`, true}, {"Bash", `ls \uDFFF x`, true},
		{"Bash", `ls \ud800\u0041`, true}, {"Bash", `ls \ud800\ud800\udc00`, true}, {"Bash", `ls \udc00\ud800`, true},
		{"Bash", `ls \ud83d\ude00`, false}, {"Bash", `ls \uD800\uDC00 \udbff\udfff`, false}, {"Bash", `ls \\ud800`, false},
		{"Bash", `ls \\\\udc00 \u00e9 \ud7ff \ue000`, false}, {"Bash", `ls`, false}, {"Bash", `ls \\\ud800`, true},
		{"Write", `ls \ud800`, false},
	} {
		raw := `{"hook_event_name":"PreToolUse","tool_name":"` + k.tool + `","tool_input":{"command":"` + k.command + `"}}`
		p, err := frameParse([]byte(raw))
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		ans := shcmdBudgetRow(w, p)
		if got := ans.Deny != ""; got != k.deny || k.deny && ans.Deny != shcmdSurrogateReason || ans.Allow != "" {
			t.Errorf("%s %s: refused %v (%q), want %v", k.tool, k.command, got, ans.Deny, k.deny)
		}
	}
	// The escape anywhere in the payload counts, as the whole payload is what could not be read as written.
	p, err := frameParse([]byte(`{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"ls","description":"\ud800"}}`))
	if err != nil || shcmdBudgetRow(w, p).Deny != shcmdSurrogateReason {
		t.Errorf("an escape outside the command: %v %+v", err, shcmdBudgetRow(w, p))
	}
}
