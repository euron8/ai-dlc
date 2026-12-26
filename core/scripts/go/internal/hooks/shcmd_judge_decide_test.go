package hooks

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// Written transcripts. Each helper gives one line.

type tAdvObj = map[string]any

func tAdvJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func tAdvTurn(message string, blocks ...any) string {
	return tAdvJSON(tAdvObj{"type": "assistant", "message": tAdvObj{"id": message, "role": "assistant", "model": "claude-x", "content": blocks}})
}

func tAdvUse(id, tool string, input tAdvObj) tAdvObj {
	return tAdvObj{"type": "tool_use", "id": id, "name": tool, "input": input}
}

func tAdvRun(id, command string) tAdvObj { return tAdvUse(id, "Bash", tAdvObj{"command": command}) }

func tAdvWrite(id, file, content string) tAdvObj {
	return tAdvUse(id, "Write", tAdvObj{"file_path": file, "content": content})
}

func tAdvResult(id string, failed bool, content any) string {
	return tAdvJSON(tAdvObj{"type": "user", "message": tAdvObj{"role": "user", "content": []any{
		tAdvObj{"type": "tool_result", "tool_use_id": id, "is_error": failed, "content": content}}}})
}

func tAdvSaid(text string) string {
	return tAdvJSON(tAdvObj{"type": "user", "message": tAdvObj{"role": "user", "content": text}})
}

func tAdvAttach(a tAdvObj) string { return tAdvJSON(tAdvObj{"type": "attachment", "attachment": a}) }

var (
	tAdvGrant    = tAdvAttach(tAdvObj{"type": "advisor_tool", "available": true, "toolChange": "add"})
	tAdvWithdraw = tAdvAttach(tAdvObj{"type": "advisor_tool", "available": false, "toolChange": "remove"})
	tAdvRoster   = tAdvAttach(tAdvObj{"type": "deferred_tools_delta", "addedNames": []string{record.AdvisorConsultTool}})
	tAdvAsked    = tAdvObj{"type": "server_tool_use", "id": "srv", "name": "advisor"}
	tAdvGone     = tAdvObj{"type": "advisor_tool_result", "content": tAdvObj{"error_code": "unavailable"}}
	tAdvReplied  = tAdvObj{"type": "advisor_tool_result", "content": tAdvObj{"text": "ok"}}
	tAdvConsult  = tAdvUse("mcp1", record.AdvisorConsultTool, tAdvObj{})
)

// tAdvTurns is n assistant turns with nothing in them.
func tAdvTurns(name string, n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, tAdvTurn(fmt.Sprintf("%s%d", name, i), tAdvObj{"type": "text", "text": "x"}))
	}
	return out
}

func tAdvLines(parts ...any) []string {
	var out []string
	for _, p := range parts {
		switch v := p.(type) {
		case string:
			out = append(out, v)
		case []string:
			out = append(out, v...)
		}
	}
	return out
}

func tAdvJudge(lines []string, q shcmdAdvAsk) shcmdAdvJudged {
	parsed, _ := record.TranscriptParse([]byte(strings.Join(lines, "\n")+"\n"), record.TranscriptOptions{DropBlobs: true})
	return shcmdAdvJudge(parsed, q)
}

func TestShcmdAdvJudgeTheLead(t *testing.T) {
	push := func(id string) string { return tAdvTurn("m-"+id, tAdvRun(id, "git push")) }
	merge := func(id string) string { return tAdvTurn("m-"+id, tAdvRun(id, "gh pr merge 5")) }
	advised := tAdvTurn("adv", tAdvAsked)
	consulted := tAdvTurn("con", tAdvConsult)
	far := func(n string) []string { return tAdvTurns("far"+n, 12) }
	me := tAdvTurn("me", tAdvRun("me", "git push"))
	blob := `{"type":"api-request-blob","message":{"content":[` + tAdvJSON(tAdvAsked) + `]}}`
	for _, c := range []struct {
		name  string
		lines []string
		kinds string
		want  shcmdAdvVerdict
	}{
		{"never asked", tAdvLines(tAdvGrant, me), "push", shcmdAdvOwed},
		{"asked, long ago, with no push since", tAdvLines(tAdvGrant, advised, far("a"), me), "push", shcmdAdvCleared},
		{"asked before the last push", tAdvLines(tAdvGrant, advised, push("p1"), far("a"), me), "push", shcmdAdvOwed},
		{"asked before a push, now a merge", tAdvLines(tAdvGrant, advised, push("p1"), far("a"), me), "merge", shcmdAdvCleared},
		{"one consult for a push and a merge", tAdvLines(tAdvGrant, advised, far("a"), merge("x"), far("b"), me), "push merge", shcmdAdvOwed},
		{"asked in the call's own message", tAdvLines(tAdvGrant, push("p1"), far("a"), tAdvTurn("me", tAdvAsked), me), "push", shcmdAdvCleared},
		{"asked within the window, a push since", tAdvLines(tAdvGrant, advised, push("p1"), me), "push", shcmdAdvCleared},
		{"an old mention of a push is no push", tAdvLines(tAdvGrant, advised, far("a"), tAdvTurn("q", tAdvRun("q1", "grep 'a|git push' f")), me), "push", shcmdAdvCleared},
		{"the same push by a wrapper", tAdvLines(tAdvGrant, advised, far("a"), tAdvTurn("q", tAdvRun("q1", "nohup git push")), far("b"), me), "push", shcmdAdvOwed},
		{"a refused push", tAdvLines(tAdvGrant, advised, far("a"), push("p1"), tAdvResult("p1", true, "PreToolUse:Bash hook error: no"), far("b"), me), "push", shcmdAdvCleared},
		{"an errored push that moved the ref", tAdvLines(tAdvGrant, advised, far("a"), push("p1"), tAdvResult("p1", true, " * [new branch]      a -> a"), far("b"), me), "push", shcmdAdvOwed},
		{"an errored push whose list of texts shows the ref", tAdvLines(tAdvGrant, advised, far("a"), push("p1"), tAdvResult("p1", true, []any{tAdvObj{"type": "text", "text": "To x\n   ab12..cd34  a -> a"}}), far("b"), me), "push", shcmdAdvOwed},
		{"an errored merge that merged", tAdvLines(tAdvGrant, advised, far("a"), merge("p1"), tAdvResult("p1", true, "Squashed and merged pull request"), far("b"), me), "merge", shcmdAdvOwed},
		{"an errored merge that did not", tAdvLines(tAdvGrant, advised, far("a"), merge("p1"), tAdvResult("p1", true, "404"), far("b"), me), "merge", shcmdAdvCleared},
		{"an errored gate close with a merge's words", tAdvLines(tAdvGrant, advised, far("a"), tAdvTurn("g", tAdvRun("g1", tAdvEntry+shcmdGateClose)), tAdvResult("g1", true, "Squashed and merged"), far("b"), me), "close", shcmdAdvCleared},
		{"a copy of an old message is no attempt", tAdvLines(tAdvGrant, push("p1"), far("a"), blob, me), "push", shcmdAdvOwed},
		{"an attempt on a user line is none", tAdvLines(tAdvGrant, push("p1"), far("a"), tAdvJSON(tAdvObj{"type": "user", "message": tAdvObj{"content": []any{tAdvAsked}}}), me), "push", shcmdAdvOwed},
		{"a consult by an agent with the grant", tAdvLines(tAdvGrant, tAdvRoster, consulted, me), "push", shcmdAdvOwed},

		{"no grant, no consult tool", tAdvLines(me), "push", shcmdAdvUnheld},
		{"no grant, the tool listed", tAdvLines(tAdvRoster, me), "push", shcmdAdvOwed},
		{"no grant, consulted", tAdvLines(tAdvRoster, consulted, far("a"), me), "push", shcmdAdvCleared},
		{"no grant, consulted before the last push", tAdvLines(tAdvRoster, consulted, push("p1"), far("a"), me), "push", shcmdAdvOwed},
		{"the grant withdrawn, the tool listed", tAdvLines(tAdvGrant, tAdvRoster, tAdvWithdraw, me), "push", shcmdAdvOwed},
		{"the grant withdrawn, no tool", tAdvLines(tAdvGrant, tAdvWithdraw, me), "push", shcmdAdvUnheld},
		{"a turn on a foreign model", tAdvLines(tAdvGrant, strings.Replace(me, "claude-x", "qwen", 1)), "push", shcmdAdvUnheld},

		{"the last answer was unavailable", tAdvLines(tAdvGrant, tAdvTurn("adv", tAdvAsked, tAdvGone), push("p1"), far("a"), me), "push", shcmdAdvWithdrawn},
		{"a later answer came", tAdvLines(tAdvGrant, tAdvTurn("adv", tAdvAsked, tAdvGone), tAdvTurn("adv2", tAdvAsked, tAdvReplied), push("p1"), far("a"), me), "push", shcmdAdvOwed},
	} {
		j := tAdvJudge(c.lines, shcmdAdvAsk{Lead: true, ID: "me", Kinds: strings.Split(c.kinds, " "), Window: 10})
		if j.verdict() != c.want || !j.Seen {
			t.Errorf("%s: verdict %d (owed %v, seen %v), want %d", c.name, j.verdict(), j.Owed, j.Seen, c.want)
		}
	}
	// The kinds are judged apart: only the one with an action since the consult is owed.
	j := tAdvJudge(tAdvLines(tAdvGrant, advised, merge("x"), far("b"), me), shcmdAdvAsk{Lead: true, ID: "me", Kinds: []string{"push", "merge"}, Window: 10})
	if strings.Join(j.Owed, " ") != "merge" {
		t.Errorf("owed %v, want the merge alone", j.Owed)
	}
}

// The incoming call is never its own last action, whether its line is there or not.
func TestShcmdAdvIncomingCallIsNoActionOfItsOwn(t *testing.T) {
	q := shcmdAdvAsk{Lead: true, ID: "me", Kinds: []string{"push"}}
	before := tAdvLines(tAdvGrant, tAdvTurn("adv", tAdvAsked))
	if j := tAdvJudge(before, q); j.Seen || len(j.Owed) > 0 {
		t.Errorf("with its line absent: %+v", j)
	}
	if j := tAdvJudge(tAdvLines(before, tAdvTurn("m", tAdvRun("me", "git push"))), q); !j.Seen || len(j.Owed) > 0 {
		t.Errorf("with its line there: %+v", j)
	}
	if j := tAdvJudge(tAdvLines(before, tAdvTurn("m", tAdvRun("other", "git push"))), q); j.Seen || len(j.Owed) == 0 {
		t.Errorf("another call's line is taken for it: %+v", j)
	}
	q.ID = ""
	if j := tAdvJudge(tAdvLines(before, tAdvTurn("m", tAdvRun("x", "git push"))), q); j.Seen || len(j.Owed) > 0 {
		t.Errorf("with no id the call on the last line is not taken for it: %+v", j)
	}
	// A line cut off in the middle is not there yet.
	q.ID = "me"
	if j := tAdvJudge(tAdvLines(before, tAdvTurn("m", tAdvRun("me", "git push"))[:60]), q); j.Seen {
		t.Error("a line cut off mid-write counts as seen")
	}
}

func TestShcmdAdvWindow(t *testing.T) {
	for value, want := range map[string]int{"": 10, "0": 0, "1": 1, "10": 10, "007": 7, "x": 10, "-1": 10, " 3": 10, "3 ": 10, "1.5": 10, "\u0663": 10} {
		if got := shcmdAdvWindow(value); got != want {
			t.Errorf("%q gives a window of %d, want %d", value, got, want)
		}
	}
	// The call's message is turn 1. The attempt is so many turns before it, with a push after the attempt.
	for _, c := range []struct {
		window, before int
		owed           bool
	}{{10, 9, false}, {10, 10, true}, {1, 0, false}, {1, 1, true}, {0, 0, true}, {0, 1, true}} {
		for _, seen := range []bool{true, false} {
			attempt := tAdvTurn("t0", tAdvAsked, tAdvRun("p1", "git push"))
			lines := tAdvLines(tAdvGrant, attempt)
			if c.before == 0 {
				if !seen {
					continue // its own message is not there: no turn 1 to hold the attempt
				}
				lines = tAdvLines(tAdvGrant, tAdvTurn("t0", tAdvAsked, tAdvRun("p1", "git push"), tAdvRun("me", "git push")))
			} else {
				lines = append(lines, tAdvTurns("t-", c.before-1)...)
				if seen {
					lines = append(lines, tAdvTurn("me", tAdvRun("me", "git push")))
				}
			}
			j := tAdvJudge(lines, shcmdAdvAsk{Lead: true, ID: "me", Kinds: []string{"push"}, Window: c.window})
			if (len(j.Owed) > 0) != c.owed || j.Seen != seen {
				t.Errorf("window %d, asked %d turns before, seen %v: owed %v, want %v", c.window, c.before, seen, j.Owed, c.owed)
			}
		}
	}
}

func TestShcmdAdvJudgeATeammate(t *testing.T) {
	once := "/r/" + record.OutputName + "/gate-adjudication/n1.verdict.json"
	grown := "/r/" + tAdvPlan + "prd-adversarial-p1.md"
	other := "/r/" + tAdvPlan + "prd-adversarial-p2.md"
	closing := "seat-complete: a\n"
	wrote := func(id, file, text string) string { return tAdvTurn("w-"+id, tAdvWrite(id, file, text)) }
	mark := func(id, file string) string {
		return tAdvTurn("w-"+id, tAdvRun(id, tAdvEntry+seal.MarkInstruction+file))
	}
	advised := tAdvTurn("adv", tAdvAsked)
	far := tAdvTurns("far", 12)
	event := tAdvJSON(tAdvObj{"type": "user", "origin": tAdvObj{"kind": "task-notification"}, "message": tAdvObj{"content": "done"}})
	for _, c := range []struct {
		name     string
		lines    []string
		paths    []string
		anchored bool
		owed     bool
	}{
		{"a write-once file, never asked", tAdvLines(tAdvGrant), []string{once}, false, true},
		{"a write-once file, asked first", tAdvLines(tAdvGrant, advised, far), []string{once}, false, false},
		{"it was written before", tAdvLines(tAdvGrant, advised, wrote("a", once, "x"), far), []string{once}, false, false},
		{"under a shorter spelling", tAdvLines(tAdvGrant, advised, wrote("a", once, "x"), far), []string{"gate-adjudication/n1.verdict.json"}, false, false},
		{"only the base name agrees", tAdvLines(tAdvGrant, advised, wrote("a", once, "x"), far), []string{"n1.verdict.json"}, false, true},
		{"the write before errored", tAdvLines(tAdvGrant, wrote("a", once, "x"), tAdvResult("a", true, "denied")), []string{once}, false, true},
		{"new work was given since", tAdvLines(tAdvGrant, advised, wrote("a", once, "x"), tAdvSaid("another pass"), far), []string{once}, false, true},
		{"a background task's event since", tAdvLines(tAdvGrant, advised, wrote("a", once, "x"), event, far), []string{once}, false, false},
		{"another file was written", tAdvLines(tAdvGrant, advised, wrote("a", other, closing), far), []string{once}, false, true},
		{"asked before the first edit", tAdvLines(tAdvGrant, advised, wrote("a", grown, "x"), far), []string{grown}, true, true},
		{"asked after it", tAdvLines(tAdvGrant, wrote("a", grown, "x"), advised, far), []string{grown}, true, false},
		{"the first edit errored", tAdvLines(tAdvGrant, advised, wrote("a", grown, "x"), tAdvResult("a", true, "no"), far), []string{grown}, true, false},
		{"marked before", tAdvLines(tAdvGrant, wrote("a", grown, "x"), advised, mark("b", grown), wrote("c", grown, "fix"), far), []string{grown}, true, false},
		{"marked before by a path that cannot be read", tAdvLines(tAdvGrant, wrote("a", grown, "x"), advised, mark("b", "$F"), wrote("c", grown, "fix"), far), []string{grown}, true, true},
		{"one of two paths was marked before", tAdvLines(tAdvGrant, advised, mark("b", grown), far), []string{grown, other}, true, true},
		{"a path that cannot be read", tAdvLines(tAdvGrant, advised, mark("b", grown), far), []string{""}, true, true},
	} {
		j := tAdvJudge(c.lines, shcmdAdvAsk{ID: "me", Kinds: []string{shcmdAdvRecord}, Paths: c.paths, Anchored: c.anchored, Window: 10})
		if (len(j.Owed) > 0) != c.owed {
			t.Errorf("%s: owed %v, want %v", c.name, j.Owed, c.owed)
		}
	}
}

func TestShcmdAdvStateOnly(t *testing.T) {
	in, out := record.OutputName+"/a.md", "core/a.md"
	for names, want := range map[string]bool{
		in: true, in + "\n\n" + in: true, "": false, "\n": false, out: false, in + "\n" + out: false,
		`"` + record.OutputName + `/caf\303\251.md"`: false, record.OutputName + "x/a": false,
	} {
		if got := shcmdAdvStateOnly(names); got != want {
			t.Errorf("%q is the state directory alone: %v, want %v", names, got, want)
		}
	}
}
