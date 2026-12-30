package extract

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

func TestWhoSpoke(t *testing.T) {
	for _, c := range []struct {
		name   string
		tape   *tape
		human  bool
		notice bool
	}{
		{"the operator", (&tape{}).human(0, "go on"), true, false},
		{"a task's end", (&tape{}).notice(0, "b", "completed", "x", "/o"), false, true},
		{"another session", (&tape{}).human(0, "<cross-session-message from=x>"), false, true},
		{"the client", (&tape{}).human(0, "<system-reminder>x</system-reminder>"), false, false},
		{"words typed behind a reminder block", (&tape{}).human(0, "<system-reminder>x</system-reminder>go on"), true, false},
		{"another session behind a reminder block", (&tape{}).human(0, "<system-reminder>x</system-reminder><cross-session-message from=x>"), false, false},
		{"a stopped turn behind a reminder block", (&tape{}).human(0, "<system-reminder>x</system-reminder>["+interruptName+" by user]"), true, false},
		{"a command with the teammate tag in its arguments", (&tape{}).human(0, "<command-name>/x</command-name><command-args>"+spoken.notices[1]+"</command-args>"), true, false},
		{"another session's idle notice", (&tape{}).human(0, "[Cross-session idle notice] x"), false, true},
		{"another session named without the declared ending", (&tape{}).human(0, "Another Claude session asked x"), false, true},
		{"a reminder opening that is never closed", (&tape{}).human(0, "<system-reminder>x"), true, false},
		{"the teammate tag in the middle of a text", (&tape{}).human(0, "see "+spoken.notices[1]+" x"), false, false},
		{"the compaction prompt without its flag", (&tape{}).human(0, steer.CompactResumeOpening+" x"), false, false},
		{"a queued message of the operator's behind a reminder block", (&tape{}).row(0, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "<system-reminder>x</system-reminder>go", "origin": obj{"kind": "human"}}}), true, false},
		{"a skill's text", (&tape{}).row(0, "user", obj{"isMeta": true, "message": obj{"content": "x"}}), false, false},
		{"a queued message of the operator", (&tape{}).row(0, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "go", "origin": obj{"kind": "human"}}}), true, false},
		{"a queued message of the client's", (&tape{}).row(0, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "go", "origin": obj{"kind": "task"}}}), false, false},
		{"a queued message that no one typed", (&tape{}).row(0, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "<system-reminder>x</system-reminder>", "origin": obj{"kind": "human"}}}), false, false},
		{"a tool's side of a result", (&tape{}).row(0, "user", obj{"message": obj{"content": "x"}, "toolUseResult": obj{"x": 1}}), false, false},
		{"a result with text beside it", (&tape{}).row(0, "user", obj{"message": obj{"content": []any{obj{"type": "tool_result", "tool_use_id": "b"}, obj{"type": "text", "text": "x"}}}}), false, false},
		{"a queued message of a task", (&tape{}).row(0, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": spoken.task + ">", "origin": obj{"kind": "task"}}}), false, true},
	} {
		e := c.tape.lead("s").Events[0]
		same(t, c.name, []bool{e.Human, e.Notice}, []bool{c.human, c.notice})
	}
}

func TestACommandBehindAReminderBlock(t *testing.T) {
	e := (&tape{}).human(0, "<system-reminder>x</system-reminder><command-name>/ai-dlc</command-name>\n<command-args>resume</command-args>").lead("s").Events[0]
	same(t, "a resume behind a reminder block: the operator's, and a resume", []bool{e.Human, e.Resume}, []bool{true, true})
}

func TestLinesThatCannotBeRead(t *testing.T) {
	good := string((&tape{}).human(5, "go").bytes())
	l := reduce("s", "", []byte("{\"type\":\"user\"\n"+good+`{"type":"user","timestamp":"soon"}`+"\n"+`{"type":"summary"}`+"\n"+`{"type":"api-request-x","timestamp":"2030-01-02T00:00:01Z"}`+"\n"), always, spoken)
	same(t, "events, no records, no times", []int{len(l.Events), l.Skipped, l.NoTime}, []int{1, 1, 1})
	same(t, "its line", l.Events[0].Line, 2)
	l = reduce("s", "", []byte(good+`{"type":"user"}`+"\n"+`{"type":"assistant","timestamp":5}`+"\n"+`{"type":"assistant"}`+"\n"+`{"type":"mode"}`+"\n"), always, spoken)
	same(t, "records without a time", []int{len(l.Events), l.Skipped, l.NoTime}, []int{1, 0, 3})
	l = reduce("s", "", (&tape{}).human(0, "a").human(10, "b").human(20, "c").bytes(), window{at(5), at(10)}, spoken)
	same(t, "outside the window", len(l.Events), 1)
}

func TestConsults(t *testing.T) {
	ask := func(p *tape, sec int, id string) *tape {
		return p.say(sec, "m"+id, "claude-opus-5-6", nil, obj{"type": "server_tool_use", "id": id, "name": "advisor"})
	}
	answer := func(p *tape, sec int, id string, content obj) *tape {
		return p.say(sec, "a"+id, "claude-opus-5-6", nil, obj{"type": "advisor_tool_result", "tool_use_id": id, "content": content})
	}
	word := func(p *tape, sec int, text string) *tape {
		return p.say(sec, "w", "claude-opus-5-6", nil, obj{"type": "text", "text": text})
	}
	p := &tape{}
	word(answer(ask(p, 0, "1"), 5, "1", obj{"type": "advisor_result"}), 6, "well\nconsult-outcome: caught a hole")
	word(answer(ask(p, 10, "2"), 15, "2", obj{"type": "advisor_tool_result_error", "error_code": "overloaded"}), 16, "consult-outcome: ignored it")
	ask(p, 20, "3")
	word(answer(ask(p, 30, "4"), 35, "4", nil), 36, "consult-outcome: caught y")
	answer(ask(p, 40, "5"), 45, "5", obj{"type": 7})
	answer(ask(p, 50, "6"), 55, "6", obj{"error_code": "overloaded"})
	var got []string
	l := p.lead("s")
	for _, c := range l.Consults {
		got = append(got, c.ID+strings.Join([]string{"", c.Answer, c.Outcome}, "/"))
	}
	same(t, "consults", got, []string{"1/success/caught", "2/error/", "3//", "4/unread/caught", "5/unread/", "6/error/"})
	same(t, "answers that cannot be read", l.BadAnswer, 2)
}

// The outcome line belongs to the answered consult before it, once.
func TestWhichConsultALineBelongsTo(t *testing.T) {
	ask := func(p *tape, sec int, id, kind, tool string) *tape {
		return p.say(sec, "q"+id, "claude-opus-5-6", nil, obj{"type": kind, "id": id, "name": tool})
	}
	word := func(p *tape, sec int, msg, text string) *tape {
		return p.say(sec, msg, "claude-opus-5-6", nil, obj{"type": "text", "text": "consult-outcome: " + text})
	}
	const service, client, mcp = "server_tool_use", "tool_use", "mcp__advisor__consult"
	for _, c := range []struct {
		name string
		tape *tape
		want []string
	}{
		{"a client's tool of the same name", ask(&tape{}, 0, "1", client, "advisor"), nil},
		{"a line before the answer", word(ask(&tape{}, 0, "1", service, "advisor"), 1, "m", "caught x"), []string{"1//"}},
		{"a line said again", word(word(ask(word(ask(&tape{}, 0, "1", client, mcp).result(1, "1", "ok", false), 2, "m", "caught x"), 3, "2", client, mcp).result(4, "2", "ok", false), 5, "m", "caught x"), 6, "n", "ignored it"),
			[]string{"1/success/caught", "2/success/ignored"}},
		{"a second line", word(word(ask(&tape{}, 0, "1", client, mcp).result(1, "1", "ok", false), 2, "m", "caught x"), 3, "n", "ignored it"), []string{"1/success/caught"}},
		{"an answer that comes twice", ask(&tape{}, 0, "1", client, mcp).result(1, "1", "no", true).result(2, "1", "ok", false), []string{"1/error/"}},
		{"a call that is written twice", ask(ask(&tape{}, 0, "1", client, mcp), 0, "1", client, mcp).result(1, "1", "ok", false), []string{"1/success/"}},
		{"a line after the next question", word(ask(ask(&tape{}, 0, "1", client, mcp).result(1, "1", "ok", false), 2, "2", client, mcp), 3, "m", "caught x"), []string{"1/success/", "2//"}},
	} {
		var got []string
		for _, one := range c.tape.lead("s").Consults {
			got = append(got, one.ID+"/"+one.Answer+"/"+one.Outcome)
		}
		same(t, c.name, got, c.want)
	}
}

func TestHowABackgroundCommandEnds(t *testing.T) {
	finish := engine + " retro finish 12 40"
	call := func() *tape {
		return (&tape{}).background(0, "b", finish, "bg1", "Command running in background with ID: bg1. Output is being written to: /tmp/bg1.output")
	}
	look := func(p *tape, sec int, text string, bad bool) *tape {
		return p.use(sec, "look", "Read", obj{"file_path": "/tmp/bg1.output"}).result(sec+1, "look", text, bad)
	}
	ended := string((&tape{}).notice(0, "bg1", "completed", "it ended", "/tmp/bg1.output").lines[0])
	var note struct{ Message struct{ Content string } }
	if err := json.Unmarshal([]byte(ended), &note); err != nil {
		t.Fatal(err)
	}
	queued := func(p *tape, operation string) *tape {
		return p.row(60, "queue-operation", obj{"operation": operation, "content": note.Message.Content})
	}
	did := []string{"60:end:12", "60:step:retro"}
	same(t, "no exit code, but completed", deeds(call().notice(60, "bg1", "completed", "it ended", "/tmp/bg1.output").lead("s").Facts), did)
	same(t, "no exit code, and stopped", deeds(call().notice(60, "bg1", "killed", "it ended", "/tmp/bg1.output").lead("s").Facts), []string(nil))
	same(t, "the notice is put in the queue", deeds(queued(call(), "enqueue").lead("s").Facts), did)
	same(t, "the notice is taken out", deeds(queued(call(), "remove").lead("s").Facts), []string(nil))
	same(t, "a second notice", deeds(queued(call(), "enqueue").notice(90, "bg1", "failed", "(exit code 1)", "/tmp/bg1.output").lead("s").Facts), did)
	same(t, "its output read, its end not seen", deeds(look(call(), 50, "FINISH: sprint 12 closed and pushed", false).lead("s").Facts), []string{"0:end:12", "0:step:retro"})
	same(t, "a look that failed", deeds(look(call(), 50, "FINISH: sprint 12 closed and pushed", true).lead("s").Facts), []string(nil))
}

// A record or a block with one field of another kind than expected is read for the rest, and what is left out is counted.
func TestARecordWithAnOddField(t *testing.T) {
	odd := (&tape{}).row(0, "user", obj{"operation": 7, "message": obj{"content": "go"}}).lead("s")
	same(t, "a line", []any{len(odd.Events), odd.Skipped, odd.Events[0].Human}, []any{1, 0, true})
	block := (&tape{}).say(0, "m", "claude-opus-5-6", nil, obj{"type": "tool_use", "id": "a", "name": "Read", "input": obj{"file_path": "/x"}, "text": 7}).lead("s")
	same(t, "a block", len(block.Events[0].Uses), 1)
	same(t, "a count", (&tape{}).say(0, "m", "claude-opus-5-6", obj{"input_tokens": "x"}).lead("s").BadUsage, 1)
	nameless := (&tape{}).say(0, "", "claude-opus-5-6", obj{"input_tokens": 1}).lead("s")
	same(t, "counts with no message", []any{nameless.Events[0].Usage == nil, nameless.BadUsage}, []any{true, 1})
	same(t, "a command line too deep to read", (&tape{}).run(0, "echo "+strings.Repeat("$(", 70)+strings.Repeat(")", 70), "", false).lead("s").Partial, 1)
	server := (&tape{}).say(0, "m", "claude-opus-5-6", nil, obj{"type": "web_search_tool_result", "tool_use_id": "w", "content": []any{}}).lead("s")
	same(t, "a tool the service runs", len(server.Events[0].Results), 1)
}

func TestAHookRun(t *testing.T) {
	p := (&tape{}).row(0, "attachment", obj{"attachment": obj{"type": "hook_success", "hookName": "PreToolUse:Bash", "hookEvent": "PreToolUse", "command": `"$D"/.claude/hooks/ai-dlc-hook "write"`, "durationMs": 12, "content": "four"}})
	h := p.lead("s").Events[0].Hook
	same(t, "hook", *h, hookRun{"write", "PreToolUse", "hook_success", 12, 4})
}

func TestTheDeclarationSaysWhatTheOperatorDidNotType(t *testing.T) {
	data, err := os.ReadFile("../../../../../" + originSchema)
	if err != nil {
		t.Fatal(err)
	}
	o, err := record.StatefileOriginParse(data)
	if err != nil {
		t.Fatal(err)
	}
	typed := 0
	for _, p := range o.Prefixes {
		human := (&tape{}).human(0, p+" x").lead("s").Events[0].Human
		if own := slices.Contains(o.CopyScanExempt, p) || strings.Contains(p, "interrupted"); human != own {
			t.Errorf("%s: the operator's is %v, want %v", p, human, own)
		}
		if human {
			typed++
		}
	}
	same(t, "openings that are the operator's own", typed, 2)
	for _, gone := range []string{spoken.task, spoken.command, spoken.notices[1]} {
		less := o
		less.Prefixes = slices.DeleteFunc(slices.Clone(o.Prefixes), func(p string) bool { return p == gone })
		if _, err := headsOf(less); err == nil {
			t.Errorf("a declaration without %s is taken", gone)
		}
	}
}
