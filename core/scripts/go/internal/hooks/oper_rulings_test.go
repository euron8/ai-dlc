package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The distribution's root, from this package's directory.
var operRulingsDist = filepath.Join("..", "..", "..", "..", "..")

func operRulingsPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func operRulingsFile(t *testing.T, elem ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(append([]string{operRulingsDist}, elem...)...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// operRulingsRig is a project in sprint 7 whose record holds SR-1 for "Deploy window" and SR-12 for "Retry
// count", each sourced to an answer. edit changes the record's text.
func operRulingsRig(t *testing.T, edit func(string) string) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t)
	schema := operRulingsFile(t, "core", "schemas", "operator-standing-rulings.json")
	operRulingsPut(t, filepath.Join(w.Root, "core", "schemas", "operator-standing-rulings.json"), schema)
	operRulingsPut(t, filepath.Join(w.Root, "core", "schemas", "sprint-status.json"), operRulingsFile(t, "core", "schemas", "sprint-status.json"))
	operRulingsPut(t, record.SprintViewPath(w.Root, record.SprintImplementation), "sprint: 7\nstatus: in_progress\n")
	var g struct {
		Record  string `json:"record_path"`
		Answers string `json:"answers_history_path"`
		Marker  struct {
			Prefix string   `json:"prefix"`
			Class  string   `json:"class_prefix"`
			Names  []string `json:"classes"`
		} `json:"proposal_marker"`
	}
	if err := json.Unmarshal([]byte(schema), &g); err != nil {
		t.Fatal(err)
	}
	rows := "# Rulings\n"
	for _, r := range []struct{ id, match, ruling string }{{"SR-1", "Deploy window", "Use the short one.\nAlways."}, {"SR-12", "Retry count", "Three."}} {
		if err := record.HistoryAnswersAppend(w, record.DecHistFormat(record.DecHistEntry{
			Heading: "2030-01-02T03:04:05Z -- AskUserQuestion",
			Before:  []string{"- Question (lead-authored, NOT covered by the hash): " + g.Marker.Prefix + r.match + g.Marker.Class + g.Marker.Names[0]},
			Body:    r.ruling})); err != nil {
			t.Fatal(err)
		}
		b, err := w.FS.ReadFile(record.HistoryAnswersPath(w))
		if err != nil {
			t.Fatal(err)
		}
		line := strings.Count(string(b[:strings.LastIndex(string(b), "## 2030")]), "\n") + 1
		rows += "\n### " + r.id + "\n- match: " + r.match + "\n- ruling: " + strings.ReplaceAll(r.ruling, "\n", "\n  ") +
			"\n- source: " + g.Answers + ":" + strconv.Itoa(line) + "\n- scope: both\n- status: active\n- expires: S7\n"
	}
	if edit != nil {
		was := rows
		if rows = edit(rows); rows == was {
			t.Fatal("the edit changed nothing")
		}
	}
	operRulingsPut(t, filepath.Join(w.Root, filepath.FromSlash(g.Record)), rows)
	return w, c
}

// operRulingsAskFor is a call with one question per pair of header and text.
func operRulingsAskFor(t *testing.T, pairs ...string) Payload {
	t.Helper()
	var qs []map[string]any
	for i := 0; i < len(pairs); i += 2 {
		qs = append(qs, map[string]any{"header": pairs[i], "question": pairs[i+1]})
	}
	b, err := json.Marshal(map[string]any{"questions": qs})
	if err != nil {
		t.Fatal(err)
	}
	return Payload{Event: evPre, ToolName: operAskTool, ToolInput: b}
}

func TestOperRulingsHeld(t *testing.T) {
	w, c := operRulingsRig(t, nil)
	for _, tc := range []struct {
		name, header, text string
		held               bool
	}{
		{"the header itself", "Deploy window", "Which?", true},
		{"a prefix of it", "Deploy", "Which?", false},
		{"it and more", "Deploy window 2", "Which?", false},
		{"the other case", "deploy window", "Which?", false},
		{"a space after it", "Deploy window ", "Which?", false},
		{"a non-ASCII space in it", "Deploy\u00a0window", "Which?", false},
		{"a non-ASCII letter in it", "D\u00e9ploy window", "Which?", false},
		{"a tab for its space", "Deploy\twindow", "Which?", true},
		{"a line end for its space", "Deploy\nwindow", "Which?", true},
		{"a NUL in it", "Deploy\x00 window", "Which?", true},
		{"no header", "", "Which?", false},
		{"a header of a NUL alone", "\x00", "Which?", false},
		{"the row's escape", "Deploy window", "Which? not SR-1: another service", false},
		{"the escape with no space", "Deploy window", "Which? not SR-1:another", false},
		{"the escape on a middle line", "Deploy window", "Which?\nnot SR-1: another\nNow?", false},
		{"another row's escape", "Deploy window", "Which? not SR-12: another", true},
		{"the longer number's row and the shorter escape", "Retry count", "Which? not SR-1: another", true},
		{"the longer number's own escape", "Retry count", "Which? not SR-12: another", false},
		{"the number with a zero before it", "Deploy window", "Which? not SR-01: another", true},
		{"two escapes, the second the row's", "Deploy window", "not SR-12: x. not SR-1: y", false},
		{"an escape that is the reason of another", "Deploy window", "not SR-12:not SR-1: y", true},
		{"a blank reason", "Deploy window", "Which? not SR-1:   ", true},
		{"a tab as the reason", "Deploy window", "Which? not SR-1: \tx", true},
		{"a reason on the next line", "Deploy window", "Which? not SR-1: \nanother", true},
		{"a carriage return as the reason", "Deploy window", "Which? not SR-1: \r", true},
		{"a non-ASCII space as the reason", "Deploy window", "Which? not SR-1: \u00a0", true},
		{"a NUL as the reason", "Deploy window", "Which? not SR-1: \x00", true},
		{"a reason of a non-ASCII letter", "Deploy window", "Which? not SR-1: \u00e9t\u00e9", false},
		{"other letters in the escape", "Deploy window", "Which? Not sr-1: another", true},
		{"the escape in the header only", "Deploy window", "", true},
	} {
		ans := OperRulings(w, operRulingsAskFor(t, tc.header, tc.text))
		if (ans.Deny != "") != tc.held || ans.Message != "" || ans.Context != "" || ans.Allow != "" {
			t.Errorf("%s: %+v; want held %v", tc.name, ans, tc.held)
		}
	}
	if c.Stdout() != "" || c.Stderr() != "" {
		t.Errorf("the lookup wrote out: %q %q", c.Stdout(), c.Stderr())
	}
}

func TestOperRulingsReason(t *testing.T) {
	w, _ := operRulingsRig(t, nil)
	deny := OperRulings(w, operRulingsAskFor(t, "Other", "a?", "Deploy window", "b?", "Retry count", "not SR-12: c", "Third", "d?")).Deny
	for _, want := range []string{
		"1 question(s)", `header "Deploy window" matches SR-1.`, "verbatim): Use the short one. Always..", ".md:29. Escape: ",
		"`not SR-1: <one-line reason>`", `held by no row ("Other", "Retry count", "Third")`,
	} {
		if !strings.Contains(deny, want) {
			t.Errorf("the reason does not hold %q:\n%s", want, deny)
		}
	}
	if deny = OperRulings(w, operRulingsAskFor(t, "Deploy window", "b?", "Retry count", "c?")).Deny; !strings.Contains(deny, "2 question(s)") || !strings.Contains(deny, "held by no row (none)") || !strings.Contains(deny, "matches SR-12.") {
		t.Errorf("two held: %s", deny)
	}
}

// Exit 2 lets the call through and says why; one held question still refuses it.
func TestOperRulingsUnjudged(t *testing.T) {
	bad := func(s string) string { return strings.Replace(s, "scope: both", "scope: none", 1) }
	w, _ := operRulingsRig(t, bad)
	ans := OperRulings(w, operRulingsAskFor(t, "Deploy window", "b?", "Other", "c?"))
	if ans.Deny != "" || !strings.Contains(ans.Message, `("Deploy window", "Other")`) || strings.Count(ans.Message, "scope") != 1 || !strings.Contains(ans.Message, "SR-1") {
		t.Errorf("a malformed record: %+v", ans)
	}
	// A record that cannot be read has no findings: the reason is what the lookup said.
	w, _ = basetest.World(t)
	if ans = OperRulings(w, operRulingsAskFor(t, "Deploy window", "b?")); ans.Deny != "" || !strings.Contains(ans.Message, "cannot read the schema") || strings.Contains(ans.Message, "\n") {
		t.Errorf("no schema: %+v", ans)
	}
	// The sprint cannot be read, so the row that matched cannot be judged; a header with no row needs none.
	w, _ = operRulingsRig(t, nil)
	operRulingsPut(t, record.SprintViewPath(w.Root, record.SprintImplementation), "status: in_progress\n")
	if ans = OperRulings(w, operRulingsAskFor(t, "Other", "a?")); !reflect.DeepEqual(ans, Answer{}) {
		t.Errorf("no row, no sprint: %+v", ans)
	}
	if ans = OperRulings(w, operRulingsAskFor(t, "Deploy window", "b?")); ans.Deny != "" || !strings.Contains(ans.Message, "sprint") {
		t.Errorf("a row, no sprint: %+v", ans)
	}
	// A question with no header is looked up nowhere, so nothing is said of it.
	w, _ = operRulingsRig(t, bad)
	if ans = OperRulings(w, operRulingsAskFor(t, "", "b?")); !reflect.DeepEqual(ans, Answer{}) {
		t.Errorf("no header: %+v", ans)
	}
	deny, message := operRulingsJudge([]operRulingsAsked{{Header: "a", ID: "SR-3", Ruling: "r\n## x", Source: "s"}, {Header: "b", Exit: 2, Why: "w\nv"}, {Header: "c", Exit: 2, Why: "w\nv"}})
	if !strings.Contains(deny, "verbatim): r ## x. Source: s.") || !strings.Contains(deny, `("b", "c")`) || !strings.Contains(deny, "held by no row (none)") || strings.Count(message, "w v") != 1 {
		t.Errorf("held beside unjudged: %s\n%s", deny, message)
	}
}

func TestOperRulingsNoObjection(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"revoked":              func(s string) string { return strings.Replace(s, "status: active", "status: revoked", 1) },
		"past its last sprint": func(s string) string { return strings.Replace(s, "expires: S7", "expires: S6", 1) },
		"an empty record":      func(string) string { return "" },
	} {
		w, _ := operRulingsRig(t, edit)
		if ans := OperRulings(w, operRulingsAskFor(t, "Deploy window", "b?")); !reflect.DeepEqual(ans, Answer{}) {
			t.Errorf("%s: %+v", name, ans)
		}
	}
	w, _ := operRulingsRig(t, nil)
	held := operRulingsAskFor(t, "Deploy window", "b?")
	for _, in := range operAskUnreadable {
		if ans := OperRulings(w, Payload{Event: evPre, ToolName: operAskTool, ToolInput: json.RawMessage(in)}); !reflect.DeepEqual(ans, Answer{}) {
			t.Errorf("%q: %+v", in, ans)
		}
	}
	held.ToolName = "Bash"
	if ans := OperRulings(w, held); !reflect.DeepEqual(ans, Answer{}) {
		t.Errorf("another tool: %+v", ans)
	}
	held.ToolName = operAskTool
	if OperRulings(w, held).Deny == "" {
		t.Error("the control was not held")
	}
	// A lookup that panics refuses nothing.
	basetest.Stub(t, record.DecRulingLookupVerb, func(base.World, []string) base.Result { panic("seeded") })
	if ans := OperRulings(w, held); ans.Deny != "" || !strings.Contains(ans.Message, "seeded") {
		t.Errorf("a panic: %+v", ans)
	}
}

// The built payload, and the same with a held header, through the frame.
func TestOperRulingsFrame(t *testing.T) {
	raw := frameBytes(t, "built", "PreToolUse-AskUserQuestion")
	for _, tc := range []struct{ header, decision string }{{"text", ""}, {"Deploy window", "deny"}} {
		w, _ := operRulingsRig(t, nil)
		fw, fc, _ := frameWorld(t)
		fw.Root, fw.Cwd, fw.FS = w.Root, w.Cwd, w.FS
		frameSet(t, "standing-rulings", evPre, 1, OperRulings)
		fc.SetStdin([]byte(strings.Replace(string(raw), `"header": "text"`, `"header": "`+tc.header+`"`, 1)))
		if exit := frameMain(fw, []string{evPre}); exit != 0 {
			t.Errorf("%s: exit %d", tc.header, exit)
		}
		if got := frameStr(frameSpecOf(frameOne(t, fc.Stdout())), "permissionDecision"); got != tc.decision {
			t.Errorf("%s: %q, want %q: %s", tc.header, got, tc.decision, fc.Stdout())
		}
	}
}
