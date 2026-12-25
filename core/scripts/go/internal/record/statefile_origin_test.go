package record

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// statefileOriginReal is the real declaration, found by walking up from the test's directory. The tests take
// every value from it at run time and hold none.
func statefileOriginReal(t *testing.T, name string) []byte {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		for _, rel := range []string{"core/schemas/", ".claude/schemas/"} {
			if data, err := os.ReadFile(filepath.Join(d, rel, name)); err == nil {
				return data
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal(name + " is in neither layout above the test")
		}
		d = filepath.Dir(d)
	}
}

func statefileOriginPut(t *testing.T, w base.World, dist string, data []byte) string {
	t.Helper()
	p, ok := OursPath(w, dist)
	if !ok {
		t.Fatal("no place for " + dist)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStatefileOriginRead(t *testing.T) {
	real := statefileOriginReal(t, "harness-origin.json")
	var second struct {
		Prefixes []string `json:"prefixes"`
		Handback struct {
			Frame string `json:"frame"`
			From  string `json:"agent_message_from"`
		} `json:"handback"`
	}
	if err := json.Unmarshal(real, &second); err != nil || len(second.Prefixes) == 0 {
		t.Fatalf("the real declaration: %v", err)
	}
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		if _, err := StatefileOriginRead(w); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("no declaration: %v", err)
		}
		p := statefileOriginPut(t, w, statefileOriginDist, real)
		o, err := StatefileOriginRead(w)
		if err != nil || len(o.Prefixes) != len(second.Prefixes) || o.Frame != second.Handback.Frame || o.Frame == "" || o.AgentMessageFrom != second.Handback.From || o.AgentMessageFrom == "" || o.Frame == o.AgentMessageFrom || len(o.CopyScanExempt) == 0 {
			t.Fatalf("read: %+v %v", o, err)
		}
		tag, ok := o.NotificationTag()
		if !ok || !strings.HasPrefix(tag, "<") || strings.TrimPrefix(tag, "<") != statefileNotificationName {
			t.Fatalf("the notification's tag: %q %v", tag, ok)
		}
		for _, bad := range []string{"", "[]", "{", `{"prefixes":[]}`, `{"prefixes":[1,null]}`} {
			os.WriteFile(p, []byte(bad), 0o644)
			if _, err := StatefileOriginRead(w); !errors.Is(err, StatefileMalformed) {
				t.Errorf("declaration %q: %v", bad, err)
			}
		}
		os.WriteFile(p, []byte(`{"prefixes":["Other"]}`), 0o644)
		if o, err := StatefileOriginRead(w); err != nil {
			t.Errorf("a declaration with no notification prefix: %v", err)
		} else if _, ok := o.NotificationTag(); ok {
			t.Error("a tag was found in a declaration that names none")
		}
	}
}

func statefileNote(tag, id, state string) string {
	name := strings.TrimPrefix(tag, "<")
	return tag + ">\n<task-id>x</task-id>\n<tool-use-id>" + id + "</tool-use-id>\n<status>" + state + "</status>\n</" + name + ">"
}

func statefileUserLine(t *testing.T, content any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": content}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestStatefileCompletedNotifications(t *testing.T) {
	o, err := StatefileOriginParse(statefileOriginReal(t, "harness-origin.json"))
	if err != nil {
		t.Fatal(err)
	}
	tag, _ := o.NotificationTag()
	text := func(s string) []map[string]any { return []map[string]any{{"type": "text", "text": s}} }
	name := strings.TrimPrefix(tag, "<")
	shut := "</" + name + ">"
	statefileReminderOpen, statefileReminderShut := "<system"+"-reminder>", "</system"+"-reminder>"
	result := func(note, quoted string) string {
		return strings.Replace(note, shut, "<result>"+quoted+"</result>\n"+shut, 1)
	}
	other := func(typ string, side bool, content any) string {
		b, _ := json.Marshal(map[string]any{"type": typ, "isSidechain": side, "message": map[string]any{"content": content}})
		return string(b)
	}
	noID := strings.Replace(statefileNote(tag, "x", "completed"), "<tool-use-id>x</tool-use-id>\n", "", 1)
	data := strings.Join([]string{
		statefileUserLine(t, statefileNote(tag, "d1", "completed")),
		statefileUserLine(t, text(statefileNote(tag, "d2", "completed")+"\n"+statefileNote(tag, "d3", "failed")+statefileNote(tag, "no16", "completed")+" and then prose")), // the first element only
		statefileUserLine(t, result(statefileNote(tag, "d5", "completed"), "said <status>failed</status> of <tool-use-id>no0</tool-use-id>")),
		// each of these names a teammate that no notification of the harness reported completed
		statefileUserLine(t, []map[string]any{{"type": "tool_result", "content": statefileNote(tag, "no1", "completed")}}),
		statefileUserLine(t, "the operator wrote about <status>completed</status> and <tool-use-id>no2</tool-use-id>"),
		statefileUserLine(t, tag+">\n<tool-use-id>no3</tool-use-id>\n<status>completed</status>"), // never closed
		statefileUserLine(t, "the operator quotes "+statefileNote(tag, "no4", "completed")),
		other("assistant", false, text(statefileNote(tag, "no5", "completed"))),
		other("user", true, statefileNote(tag, "no6", "completed")),
		statefileUserLine(t, result(noID, "<tool-use-id>no7</tool-use-id>")),
		statefileUserLine(t, result(statefileNote(tag, "no8", "running"), "<status>completed</status>")),
		statefileUserLine(t, tag+">\n<tool-use-id>no9</tool-use-id>\n<status>failed</status>\n"+statefileNote(tag, "no10", "completed")),
		statefileUserLine(t, strings.Replace(statefileNote(tag, "no11", "completed"), "<status>", "<status>failed</status><summary><status>", 1)),
		statefileUserLine(t, statefileNote(tag, "", "completed")),
		`{"type":"user","content":"` + "top-level, not a message" + `"}`,
		// white space ahead of the tag is passed over; a reminder block ahead of it is not
		statefileUserLine(t, "\n  "+statefileNote(tag, "d6", "completed")),
		statefileUserLine(t, " "+statefileReminderOpen+"a note"+statefileReminderShut+"\n"+statefileReminderOpen+statefileReminderShut+"\n"+statefileNote(tag, "no17", "completed")),
		// its own id counts; the two notifications its result quotes one after the other do not
		statefileUserLine(t, result(statefileNote(tag, "d8", "completed"), statefileNote(tag, "no12", "completed")+"\n"+statefileNote(tag, "no13", "completed"))),
		statefileUserLine(t, strings.Replace(noID, shut, "<summary>did <tool-use-id>no14</tool-use-id></summary>\n"+shut, 1)),
		statefileUserLine(t, statefileReminderOpen+"never closed "+statefileNote(tag, "no15", "completed")),
		// a result that quotes a closing tag and then a whole notification: only the first element is read
		statefileUserLine(t, result(statefileNote(tag, "d9", "completed"), "saw "+shut+"\n"+statefileNote(tag, "no18", "completed"))),
		statefileUserLine(t, result(statefileNote(tag, "d10", "completed"), "tail</result>\n"+shut+"\n"+statefileNote(tag, "no19", "completed"))),
		// a notification inside a reminder block, behind a quoted closing reminder tag
		statefileUserLine(t, statefileReminderOpen+"example: "+statefileReminderOpen+"x"+statefileReminderShut+"\n"+statefileNote(tag, "no20", "completed")+"\n"+statefileReminderShut+"\nhi"),
		statefileUserLine(t, statefileReminderOpen+"ends with "+statefileReminderShut+"\n"+statefileNote(tag, "no21", "completed")+"\n"+statefileReminderShut+"\nhi"),
		// a first notification never closed, with an id and no status, then another's completed status
		statefileUserLine(t, tag+">\n<tool-use-id>no22</tool-use-id>\n"+statefileNote(tag, "no23", "completed")),
	}, "\n") + "\n"
	lines, skipped := TranscriptParse([]byte(data), TranscriptOptions{})
	if skipped != 0 || len(lines) != 25 {
		t.Fatalf("%d lines, %d skipped", len(lines), skipped)
	}
	if got := strings.Join(StatefileCompletedNotifications(lines, tag), " "); got != "d1 d2 d5 d6 d8 d9 d10" {
		t.Errorf("completed: %q, want d1 d2 d5 d6 d8 d9 d10", got)
	}
	if got := StatefileCompletedNotifications(lines, ""); got != nil {
		t.Errorf("with no tag: %q", got)
	}
}

// The live set leaves out a dispatch a completed notification closed, and only when the declaration can be
// read: with none, nothing is subtracted.
func TestStatefileLiveSubtractsCompleted(t *testing.T) {
	real := statefileOriginReal(t, "harness-origin.json")
	o, _ := StatefileOriginParse(real)
	tag, _ := o.NotificationTag()
	w, _ := basetest.World(t)
	transcript := w.Root + "/s1.jsonl"
	transcriptWrite(t, transcript, transcriptAgent("d1")+"\n"+transcriptAgent("d2")+"\n"+statefileUserLine(t, statefileNote(tag, "d1", "completed"))+"\n")
	for agent, id := range map[string]string{"A1": "d1", "A2": "d2"} {
		transcriptWrite(t, TranscriptSubagentMetaPath(transcript, agent), `{"toolUseId":"`+id+`"}`)
	}
	for _, id := range []string{"d1", "d2"} {
		if err := SpawnAppend(w, SpawnRow{ToolUseID: id, Role: "dev"}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := InflightLive(w, transcript)
	if err != nil || got.Answer != InflightLiveKnown || strings.Join(got.IDs, " ") != "d1 d2" || got.Completed != nil {
		t.Fatalf("no declaration, nothing subtracted: %+v %v", got, err)
	}
	p := statefileOriginPut(t, w, statefileOriginDist, real)
	got, err = InflightLive(w, transcript)
	if err != nil || got.Answer != InflightLiveKnown || strings.Join(got.IDs, " ") != "d2" || strings.Join(got.Completed, " ") != "d1" {
		t.Fatalf("with the declaration: %+v %v", got, err)
	}
	os.WriteFile(p, []byte("{"), 0o644)
	if got, _ := InflightLive(w, transcript); strings.Join(got.IDs, " ") != "d1 d2" {
		t.Errorf("a declaration that cannot be read: %+v", got)
	}
}

func TestStatefileRoutingRead(t *testing.T) {
	real := statefileOriginReal(t, "pause-routing.json")
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opt...)
		if _, err := HandoffRoutingRead(w); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("no declaration: %v", err)
		}
		if _, ok := HandoffRequest(w, "anything"); ok {
			t.Error("a request was judged with no declaration")
		}
		p := statefileOriginPut(t, w, handoffRoutingDist, real)
		r, err := HandoffRoutingRead(w)
		var second map[string]json.RawMessage
		json.Unmarshal(real, &second)
		var branch string
		json.Unmarshal(second["pause_branch_text"], &branch)
		if err != nil || r.BranchText != branch || branch == "" {
			t.Fatalf("read: %v", err)
		}
		// every field against the real file's own key, and no two alike, so a swapped pair cannot pass
		seen := map[string]string{}
		for key, got := range map[string]string{
			"pause_branch_text": r.BranchText, "prompt_pause_preamble": r.PromptPreamble, "answer_pause_preamble": r.AnswerPreamble,
			"handoff_intent_pattern": r.IntentPattern, "handoff_mention_exclusion_pattern": r.MentionPattern,
		} {
			var want string
			json.Unmarshal(second[key], &want)
			if want == "" || got != want {
				t.Errorf("%s: read %q, the file holds %q", key, got, want)
			}
			if other, dup := seen[want]; dup {
				t.Fatalf("%s and %s hold one value: the comparison cannot tell them apart", key, other)
			}
			seen[want] = key
		}
		if req, ok := HandoffRequest(w, "please do a hand-off"); !ok || !req {
			t.Errorf("a plain request: %v %v", req, ok)
		}
		if req, ok := HandoffRequest(w, "what is for lunch"); !ok || req {
			t.Errorf("no request: %v %v", req, ok)
		}
		var cut map[string]json.RawMessage
		json.Unmarshal(real, &cut)
		delete(cut, "answer_pause_preamble")
		short, _ := json.Marshal(cut)
		for _, bad := range [][]byte{[]byte("{"), short} {
			os.WriteFile(p, bad, 0o644)
			if _, err := HandoffRoutingRead(w); err == nil || errors.Is(err, fs.ErrNotExist) {
				t.Errorf("a declaration that is damaged or lacks a value was read: %v", err)
			}
		}
	}
}
