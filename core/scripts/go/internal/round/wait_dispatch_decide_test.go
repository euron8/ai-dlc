package round

import (
	"strings"
	"testing"
)

const waitDispatchUse = "toolu_01AbCdEfGhIjKlMnOpQrStUv"

func TestWaitDispatchClassify(t *testing.T) {
	for _, c := range []struct {
		id   string
		kind waitDispatchKind
		name string
	}{
		{waitDispatchUse, waitDispatchToolUse, ""},
		{"call_0", waitDispatchToolUse, ""},
		{"toolu_x@team", waitDispatchToolUse, ""}, // the prefix is asked for first
		{"toolu_", waitDispatchAgent, ""},         // a prefix and nothing more
		{"TOOLU_01Ab", waitDispatchAgent, ""},
		{"Call_0", waitDispatchAgent, ""},
		{"xtoolu_01", waitDispatchAgent, ""},
		{"a0ab7d8d38fbe5b88", waitDispatchAgent, ""},
		{"a.b-c_d", waitDispatchAgent, ""},
		{"dev-1@team.x", waitDispatchNamed, "dev-1"},
		{"dev-1@", waitDispatchBad, ""},
		{"@team", waitDispatchBad, ""},
		{"@", waitDispatchBad, ""},
		{"a@b@c", waitDispatchBad, ""},
		{"", waitDispatchBad, ""},
		{"a b", waitDispatchBad, ""},
		{"a\tb", waitDispatchBad, ""},
		{"a\u00a0b", waitDispatchBad, ""},
		{waitDispatchUse + "\n", waitDispatchBad, ""},
		{"toolu_\u00e9", waitDispatchBad, ""},
		{"\uff41bc", waitDispatchBad, ""},
		{"a\xffb", waitDispatchBad, ""},
		{"../x", waitDispatchBad, ""},
		{"a*", waitDispatchBad, ""},
		{"a[b", waitDispatchBad, ""},
		{"a`b", waitDispatchBad, ""},
		{"a{b", waitDispatchBad, ""},
		{"a:b", waitDispatchBad, ""},
	} {
		if kind, name := waitDispatchClassify(c.id); kind != c.kind || name != c.name {
			t.Errorf("%q: %d %q, want %d %q", c.id, kind, name, c.kind, c.name)
		}
	}
}

func TestWaitDispatchLedgerRow(t *testing.T) {
	const good = `{"ts":"2030-01-01T00:00:00Z","name":"dev","tool_use_id":"toolu_a"}`
	for _, c := range []struct {
		what, data, key, value string
		n                      int
		row                    bool
	}{
		{"the row", good + "\n", "tool_use_id", "toolu_a", 1, true},
		{"no line end", good, "name", "dev", 1, true},
		{"a longer value", good, "tool_use_id", "toolu_", 0, false},
		{"another case", good, "name", "Dev", 0, false},
		{"another key", good, "name", "toolu_a", 0, false},
		{"no value", `{"name":""}`, "name", "", 0, false},
		{"two rows", good + "\n" + good + "\n", "name", "dev", 2, false},
		{"a damaged second", good + "\n" + `{"tool_use_id":"toolu_a","ts`, "tool_use_id", "toolu_a", 2, false},
		{"a damaged first", `{"tool_use_id":"toolu_a","ts` + "\n" + good, "tool_use_id", "toolu_a", 2, false},
		{"a damaged only", `{"tool_use_id":"toolu_a","ts`, "tool_use_id", "toolu_a", 1, false},
		{"a damaged other", `{"tool_use_id":"toolu_b","ts` + "\n" + good, "tool_use_id", "toolu_a", 1, true},
		{"a blank after the colon", `{"tool_use_id": "toolu_a"}`, "tool_use_id", "toolu_a", 1, false},
		{"that and the row", `{"tool_use_id": "toolu_a"}` + "\n" + good, "tool_use_id", "toolu_a", 2, false},
		{"an escape", `{"tool_use_id":"toolu\u005fa"}`, "tool_use_id", "toolu_a", 1, false},
		{"inside another key", `{"x":{"tool_use_id":"toolu_a"},"tool_use_id":"toolu_b"}`, "tool_use_id", "toolu_a", 1, false},
		{"text that quotes it", `{"x":"\"tool_use_id\":\"toolu_a\""}`, "tool_use_id", "toolu_a", 0, false},
		{"bytes that are no text", `{"tool_use_id":"toolu_a","x":"` + "\xff" + `"}`, "tool_use_id", "toolu_a", 1, false},
		{"nothing", "", "tool_use_id", "toolu_a", 0, false},
	} {
		row, line, n := waitDispatchLedgerRow([]byte(c.data), c.key, c.value)
		if n != c.n || (row != nil) != c.row || (line != nil) != c.row {
			t.Errorf("%s: row %v, %d line(s), want %v, %d", c.what, row != nil, n, c.row, c.n)
		}
	}
	row, _, _ := waitDispatchLedgerRow([]byte("{}\n\n"+good), "name", "dev")
	if row == nil || row.Line != 3 {
		t.Errorf("the row's line: %+v", row)
	}
}

func TestWaitDispatchStamp(t *testing.T) {
	if e, ok := waitDispatchStamp("2030-01-02T03:04:05Z"); !ok || e != 1893553445 {
		t.Errorf("a stamp: %d %v", e, ok)
	}
	for _, bad := range []string{"", "1893553445", "2030-01-02T03:04:05", "2030-01-02T03:04:05.1Z", "2030-01-02 03:04:05Z",
		"2030-02-30T00:00:00Z", "0000-01-01T00:00:00Z", "1970-01-01T00:00:00Z", "2030-01-02t03:04:05z"} {
		if _, ok := waitDispatchStamp(bad); ok {
			t.Errorf("%q read as a stamp", bad)
		}
	}
	for in, want := range map[string]string{
		"2030-01-02T03:04:05.123Z": "2030-01-02T03:04:05Z",
		"2030-01-02T03:04:05Z":     "2030-01-02T03:04:05Z",
		"2030-01-02T03:04:05.Z":    "",
		"2030-01-02T03:04:05,1Z":   "",
		"2030-01-02T03:04:05+0Z":   "",
		"2030-01-02T03:04:05.1":    "",
		"2030-01-02T03:04Z":        "",
		"":                         "",
	} {
		if got, ok := waitDispatchCutSecond(in); got != want || ok != (want != "") {
			t.Errorf("%q cut to %q %v, want %q", in, got, ok, want)
		}
	}
}

func TestWaitDispatchMetaToolUse(t *testing.T) {
	for in, want := range map[string]string{
		`{"agentType":"x","toolUseId":"toolu_a"}`:         "toolu_a",
		"{\n  \"toolUseId\":\"toolu_a\"\n}\n":             "toolu_a",
		`{"toolUseId": "toolu_a"}`:                        "",
		`{"toolUseId":"toolu\u005fa"}`:                    "",
		`{"toolUseId":"toolu_a"`:                          "",
		`{"toolUseId":"toolu_a","x":{"toolUseId":"b"}}`:   "",
		`{"toolUseId":"toolu_a","x":"` + "\xff" + `"}`:    "",
		`{"toolUseId":""}`:                                "",
		`{"agentType":"x"}`:                               "",
		`{"tooluseid":"toolu_a"}`:                         "",
		`[{"toolUseId":"toolu_a"}]`:                       "",
		`{"x":{"toolUseId":"toolu_a"},"agentType":"dev"}`: "",
	} {
		if got := waitDispatchMetaToolUse([]byte(in)); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// waitDispatchLine is a transcript line that starts a teammate: tool, its input, and keys put before the rest.
func waitDispatchLine(id, tool, input, head string) string {
	return `{` + head + `"type":"assistant","message":{"id":"msg_1","content":[{"type":"tool_use","id":"` + id +
		`","name":"` + tool + `","input":` + input + `}]},"timestamp":"2030-01-02T03:04:05.678Z"}`
}

func TestWaitDispatchLeadTime(t *testing.T) {
	const use = waitDispatchUse
	plain := waitDispatchLine(use, "Agent", `{"prompt":"go"}`, "")
	for _, c := range []struct {
		what, data string
		ok         bool
	}{
		{"one line", plain + "\n", true},
		{"a Task", waitDispatchLine(use, "Task", `{"prompt":"go"}`, ""), true},
		{"beside others", `{"type":"user"}` + "\n" + plain + "\n" + waitDispatchLine("toolu_other", "Agent", `{}`, ""), true},
		{"its result", plain + "\n" + `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"` + use + `"}]}}`, true},
		{"none", waitDispatchLine("toolu_other", "Agent", `{}`, ""), false},
		{"two", plain + "\n" + plain, false},
		{"a damaged second", plain + "\n" + `{"x":{"id":"` + use + `"`, false},
		{"a second with a blank after the colon", plain + "\n" + strings.Replace(plain, `"id":"toolu`, `"id": "toolu`, 1), false},
		{"only that", strings.Replace(plain, `"id":"toolu`, `"id": "toolu`, 1), false},
		{"an echo", `{"type":"api-request-blob","x":[{"id":"` + use + `"}]}` + "\n" + plain, true},
		{"an echo of the short kind", `{"type":"api-request","x":[{"id":"` + use + `"}]}` + "\n" + plain, true},
		{"an echo alone", `{"type":"api-request-blob","x":[{"id":"` + use + `"}]}`, false},
		{"an echo that opens with another key", `{"n":1,"type":"api-request-blob","x":[{"id":"` + use + `"}]}` + "\n" + plain, false},
		{"a role", waitDispatchLine(use, "Agent", `{"subagent_type":"dev"}`, ""), false},
		{"a role by escape", waitDispatchLine(use, "Agent", `{"subagent\u005ftype":"dev"}`, ""), false},
		{"a role file", waitDispatchLine(use, "Agent", `{"prompt":"read team-roles/dev.md"}`, ""), false},
		{"a role file by escape", waitDispatchLine(use, "Agent", `{"prompt":"read team-roles\/dev.md"}`, ""), false},
		{"a name beside the role files", waitDispatchLine(use, "Agent", `{"prompt":"read team-roles/dev"}`, ""), true},
		{"the directory of the role files", waitDispatchLine(use, "Agent", `{"prompt":"a brief that names no team-roles/ path"}`, ""), true},
		{"a role line", waitDispatchLine(use, "Agent", `{"prompt":"go\nrole: dev"}`, ""), false},
		{"a role line in a fence", waitDispatchLine(use, "Agent", `{"prompt":"~~~\nrole: dev\n~~~"}`, ""), true},
		{"a role line with a NUL", waitDispatchLine(use, "Agent", `{"prompt":"ro\u0000le: dev"}`, ""), false},
		{"a type that is no role", waitDispatchLine(use, "Agent", `{"subagent_type":"Explore"}`, ""), false},
		{"a prompt that is no text", waitDispatchLine(use, "Agent", `{"prompt":["go"]}`, ""), false},
		{"beside another dispatch that names a role file", strings.Replace(plain, `"content":[`, `"content":[{"type":"tool_use","id":"toolu_other","name":"Agent","input":{"prompt":"read team-roles/dev.md"}},`, 1), true},
		{"a role file outside the prompt", waitDispatchLine(use, "Agent", `{"description":"team-roles/dev.md","prompt":"go"}`, ""), true},
		{"near a role file", waitDispatchLine(use, "Agent", `{"prompt":"read Team-Roles/dev.md"}`, ""), true},
		{"another tool", waitDispatchLine(use, "Bash", `{}`, ""), false},
		{"a teammate's own line", waitDispatchLine(use, "Agent", `{}`, `"isSidechain":true,`), false},
		{"two times", waitDispatchLine(use, "Agent", `{"timestamp":"2030-01-01T00:00:00Z"}`, ""), false},
		{"no time", strings.Replace(plain, `"timestamp"`, `"time"`, 1), false},
		{"no stamp", strings.Replace(plain, "T03:04:05.678Z", "", 1), false},
		{"no day", strings.Replace(plain, "2030-01-02", "2030-02-30", 1), false},
		{"bytes that are no text", waitDispatchLine(use, "Agent", `{"prompt":"`+"\xff"+`"}`, ""), false},
	} {
		ts, epoch, ok := waitDispatchLeadTime([]byte(c.data), use)
		if ok != c.ok || ok && (ts != "2030-01-02T03:04:05Z" || epoch != 1893553445) || !ok && ts != "" {
			t.Errorf("%s: %q %d %v, want %v", c.what, ts, epoch, ok, c.ok)
		}
	}
	if _, _, ok := waitDispatchLeadTime([]byte(plain), ""); ok {
		t.Error("no id read a time")
	}
}
