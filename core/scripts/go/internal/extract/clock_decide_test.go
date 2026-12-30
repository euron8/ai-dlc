package extract

import (
	"fmt"
	"testing"
)

func walkOf(t *testing.T, p *tape, agents ...span) *leadWalk {
	t.Helper()
	return walkRaised(t, p, nil, agents...)
}

func walkRaised(t *testing.T, p *tape, raised []int64, agents ...span) *leadWalk {
	t.Helper()
	l := p.lead("s")
	no := func(string) bool { return false }
	w := walkLead(l, buildTimeline(l.Facts, nil), []sprint{{N: 12, From: t0 - 1, To: at(100000)}}, agents, raised, no, no)
	if gone := w.lost(l); gone != 0 {
		t.Errorf("%d ms are in no class", gone)
	}
	return w
}

// told is a walk's pieces: seconds, class and step.
func told(w *leadWalk) (out []string) {
	for _, p := range w.Pieces {
		out = append(out, fmt.Sprintf("%d %s %s", p.MS/1000, classNames[p.Class], p.Step))
	}
	for _, why := range []string{freeCopy, freeTail, freeEdge, freeHandoff} {
		if ms := w.Free[12][why]; ms > 0 {
			out = append(out, fmt.Sprintf("%d free %s", ms/1000, why))
		}
	}
	return out
}

// tail is a last call, so that a long stretch before it is not the end of the session.
func tail(p *tape, sec int) *tape { return p.use(sec, "last", "Read", obj{"file_path": "/x"}) }

func TestTheSixClasses(t *testing.T) {
	for _, c := range []struct {
		name   string
		tape   *tape
		agents []span
		want   []string
	}{
		{"model, tool, model", tail((&tape{}).human(0, "go").use(10, "b", "Bash", obj{"command": "ls"}).result(30, "b", "", false), 35), nil,
			[]string{"10 lead model pre-step", "20 lead tool pre-step", "5 lead model pre-step"}},
		{"a tool at five minutes", tail((&tape{}).use(0, "b", "Bash", obj{"command": "ls"}).result(300, "b", "", false), 301), nil,
			[]string{"300 lead tool pre-step", "1 lead model pre-step"}},
		{"a tool over five minutes", tail((&tape{}).use(0, "b", "Bash", obj{"command": "ls"}).result(301, "b", "", false), 302), nil,
			[]string{"301 long wait pre-step", "1 lead model pre-step"}},
		{"idle", tail((&tape{}).human(0, "go").over(5).human(105, "on"), 106), nil,
			[]string{"5 lead model pre-step", "100 idle under 5 min pre-step", "1 lead model pre-step"}},
		{"idle with an agent at work", tail((&tape{}).human(0, "go").over(5).human(105, "on"), 106), []span{{at(1), at(50)}},
			[]string{"5 lead model pre-step", "100 agents under 5 min pre-step", "1 lead model pre-step"}},
		{"an operator who comes late", tail((&tape{}).human(0, "go").over(5).human(1005, "on"), 1006), nil,
			[]string{"5 lead model pre-step", "1000 operator wait pre-step", "1 lead model pre-step"}},
		{"an operator who comes late while an agent works", tail((&tape{}).human(0, "go").over(5).human(1005, "on"), 1006), []span{{at(1), at(900)}},
			[]string{"5 lead model pre-step", "1000 long wait pre-step", "1 lead model pre-step"}},
		{"an agent that had ended", tail((&tape{}).human(0, "go").over(5).human(1005, "on"), 1006), []span{{at(1), at(5)}},
			[]string{"5 lead model pre-step", "1000 operator wait pre-step", "1 lead model pre-step"}},
		{"a background command", tail((&tape{}).background(0, "b", "make", "bg1", "started").over(5).notice(1005, "bg1", "completed", "(exit code 0)", "/o"), 1006), nil,
			[]string{"1 lead tool pre-step", "4 lead model pre-step", "1000 long wait pre-step", "1 lead model pre-step"}},
		{"a question", tail((&tape{}).use(0, "q", "AskUserQuestion", obj{}).result(1000, "q", "yes", false), 1001), nil,
			[]string{"1000 operator wait pre-step", "1 lead model pre-step"}},
		{"after the last call", (&tape{}).use(0, "b", "Bash", obj{"command": "ls"}).result(1, "b", "", false).over(2).human(1002, "bye"), nil,
			[]string{"1 lead tool pre-step", "1 lead model pre-step", "1000 free " + freeTail}},
		{"an operator who comes before the turn was over", tail((&tape{}).human(0, "go").human(1000, "are you there"), 1001), nil,
			[]string{"1000 operator wait pre-step", "1 lead model pre-step"}},
		{"a slow model", tail((&tape{}).human(0, "go").say(1000, "m", "claude-opus-5-6", nil), 1001), nil,
			[]string{"1000 long wait pre-step", "1 lead model pre-step"}},
		{"another session's message ends the wait", tail((&tape{}).human(0, "go").over(5).human(1005, "<cross-session-message from=x>"), 1006), nil,
			[]string{"5 lead model pre-step", "1000 long wait pre-step", "1 lead model pre-step"}},
		{"a background command, five minutes", tail((&tape{}).background(0, "b", "make", "bg1", "started").over(5).notice(105, "bg1", "completed", "(exit code 0)", "/o"), 106), nil,
			[]string{"1 lead tool pre-step", "4 lead model pre-step", "100 agents under 5 min pre-step", "1 lead model pre-step"}},
		{"a background command that was stopped", tail((&tape{}).background(0, "b", "make", "bg1", "started").run(3, "kill", "Successfully stopped task: bg1", false).over(5).human(1005, "on"), 1006), nil,
			[]string{"1 lead tool pre-step", "2 lead model pre-step", "1 lead tool pre-step", "1 lead model pre-step", "1000 operator wait pre-step", "1 lead model pre-step"}},
		{"an agent the lead waits for", tail((&tape{}).use(0, "a", "Agent", obj{}).result(100, "a", "done", false), 101), nil,
			[]string{"100 agents under 5 min pre-step", "1 lead model pre-step"}},
		{"a record while a tool runs", tail((&tape{}).use(0, "b", "Bash", obj{"command": "ls"}).row(50, "system", obj{"subtype": "x"}).result(60, "b", "", false), 61), nil,
			[]string{"60 lead tool pre-step", "1 lead model pre-step"}},
		{"a message queued while a tool runs", tail((&tape{}).use(0, "b", "Bash", obj{"command": "make"}).
			row(50, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "hurry", "origin": obj{"kind": "human"}}}).result(1000, "b", "", false), 1001), nil,
			[]string{"50 lead tool pre-step", "950 long wait pre-step", "1 lead model pre-step"}},
		{"a late message while a tool runs", tail((&tape{}).use(0, "b", "Bash", obj{"command": "make"}).
			row(1000, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "hurry", "origin": obj{"kind": "human"}}}).result(1001, "b", "", false), 1002), nil,
			[]string{"1000 long wait pre-step", "1 lead tool pre-step", "1 lead model pre-step"}},
		{"a message queued while an agent is waited for", tail((&tape{}).use(0, "a", "Agent", obj{}).
			row(50, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "hurry", "origin": obj{"kind": "human"}}}).result(100, "a", "", false), 101), nil,
			[]string{"50 lead tool pre-step", "50 agents under 5 min pre-step", "1 lead model pre-step"}},
		{"a question answered after the last call", (&tape{}).use(0, "q", "AskUserQuestion", obj{}).result(1000, "q", "yes", false), nil,
			[]string{"1000 operator wait pre-step"}},
		{"a compaction's summary is no prompt", tail((&tape{}).human(0, "go").row(1000, "user", obj{"isCompactSummary": true, "message": obj{"content": "so far"}}), 1001), nil,
			[]string{"1000 long wait pre-step", "1 lead model pre-step"}},
		{"records out of order", tail((&tape{}).human(0, "go").human(20, "a").human(10, "b"), 30), nil,
			[]string{"30 lead model pre-step"}},
	} {
		same(t, c.name, told(walkOf(t, c.tape, c.agents...)), c.want)
	}
}

func TestAPauseAndAHandoff(t *testing.T) {
	const resume = "<command-message>ai-dlc</command-message>\n<command-name>/ai-dlc</command-name>\n<command-args>resume</command-args>"
	pause := func() *tape {
		return (&tape{}).run(0, engine+" session handoff-finish", "pause flag set", false).over(2)
	}
	step := " pre-step"
	same(t, "the wait after a pause", told(walkOf(t, tail(pause().human(1002, "go on"), 1003)))[1:], []string{"1 lead model" + step, "1000 operator wait" + step, "1 lead model" + step})
	same(t, "a bare resume", told(walkOf(t, tail(pause().human(1002, resume), 1003))), []string{"1 lead tool" + step, "1 lead model" + step, "1 lead model" + step, "1000 free " + freeHandoff})
	notified := pause().human(1002, "<cross-session-message from=x>")
	same(t, "a pause that a message ends", told(walkOf(t, tail(notified, 1003)))[2:3], []string{"1000 operator wait" + step})
	flagged := (&tape{}).background(0, "b", "make", "bg1", "started").run(2, engine+" session handoff-finish", "pause flag set", false).over(4).
		notice(1004, "bg1", "completed", "(exit code 0)", "/o").over(1005).human(2005, resume)
	same(t, "a command that ends in a pause", told(walkOf(t, tail(flagged, 2006)))[2:], []string{"1 lead tool" + step, "1 lead model" + step, "1000 long wait" + step, "1 lead model" + step, "1 lead model" + step, "1000 free " + freeHandoff})
	same(t, "an agent still at work when the session is resumed", told(walkOf(t, tail(pause().human(1002, resume), 1003), span{at(1), at(800)}))[3:], []string{"1000 free " + freeHandoff})
	went := pause().human(12, "go on").over(14).human(1014, resume)
	same(t, "a pause that a prompt ended", told(walkOf(t, tail(went, 1015)))[4:5], []string{"1000 operator wait" + step})
	model := pause().human(1002, "<command-name>/model</command-name>\n<command-args>x</command-args>").human(1004, resume)
	same(t, "a command of the client's before the resume", told(walkOf(t, tail(model, 1005)))[2:], []string{"2 idle under 5 min" + step, "1 lead model" + step, "1000 free " + freeHandoff})
	after := pause().human(12, "<command-name>/model</command-name>").human(13, spoken.command+"-stdout>set").human(1013, resume)
	same(t, "a command of the client's right after the pause", told(walkOf(t, tail(after, 1014))), []string{"1 lead tool" + step, "1 lead model" + step, "11 idle under 5 min" + step, "1 lead model" + step, "1000 free " + freeHandoff})
	ended := func(p *tape) *tape {
		return p.run(0, engine+" snapshot update --set current_step_file retro.md", "1 op(s) written to x", false)
	}
	restart := func(p *tape, sec int) *tape {
		return p.row(sec, "system", obj{"subtype": "local_command", "content": "<command-name>/restart</command-name>"})
	}
	same(t, "a restart after a handoff", told(walkOf(t, tail(restart(ended(&tape{}).read(2, "handoff").over(4), 1004), 1005)))[4:], []string{"1 idle under 5 min handoff", "1000 free " + freeHandoff})
	same(t, "a restart in a step", told(walkOf(t, tail(restart(ended(&tape{}).over(4), 1004), 1005)))[2:3], []string{"1000 operator wait retro"})
	same(t, "a restart while an agent works", told(walkOf(t, tail(restart(ended(&tape{}).read(2, "handoff").over(4), 1004), 1005), span{at(1), at(800)}))[4:5], []string{"1000 long wait handoff"})
	far := walkRaised(t, tail((&tape{}).human(0, "stop").over(5).human(1005, resume), 1006), []int64{at(11)})
	same(t, "a pause that another message raised", told(far)[1:2], []string{"1000 operator wait" + step})
	early := walkRaised(t, tail((&tape{}).human(30, "go").over(35).human(1035, resume), 1036), []int64{at(1)})
	same(t, "a pause raised long before the message", told(early)[1:2], []string{"1000 operator wait" + step})
	cleared := (&tape{}).run(0, engine+" session handoff-finish", "pause flag set", false).run(3, engine+" session clear-pause", "", false).over(5)
	same(t, "a pause that the operator's message raised", told(walkRaised(t, tail((&tape{}).human(0, "stop").over(5).human(1005, resume), 1006), []int64{at(1)})), []string{"5 lead model" + step, "1 lead model" + step, "1000 free " + freeHandoff})
	under := (&tape{}).run(0, "touch _bmad-output/pipeline-paused.flag", "", false).use(3, "b", "Bash", obj{"command": "make"}).result(603, "b", "", false).over(604).human(1604, resume)
	same(t, "work under the flag, then a resume", told(walkOf(t, tail(under, 1605)))[2:], []string{"600 long wait" + step, "1 lead model" + step, "1 lead model" + step, "1000 free " + freeHandoff})
	same(t, "a resume with no pause", told(walkOf(t, tail(cleared.human(1005, resume), 1006)))[4:], []string{"1000 operator wait" + step, "1 lead model" + step})
	same(t, "an agent at work in a pause", told(walkOf(t, tail(pause().human(1002, "go on"), 1003), span{at(1), at(800)}))[2:3], []string{"1000 long wait" + step})
	working := (&tape{}).run(0, "touch _bmad-output/pipeline-paused.flag", "", false).use(3, "b", "Bash", obj{"command": "make"}).result(203, "b", "", false)
	same(t, "work under the flag is no wait", told(walkOf(t, tail(working, 204)))[2:3], []string{"200 lead tool" + step})
}

func TestAStretchAcrossASprintsEnd(t *testing.T) {
	l := tail((&tape{}).human(0, "go").over(5).human(1005, "on"), 1006).lead("s")
	no := func(string) bool { return false }
	w := walkLead(l, buildTimeline(nil, nil), []sprint{{N: 11, From: t0 - 1, To: at(500)}, {N: 12, From: at(500), To: at(9000)}}, nil, nil, no, no)
	same(t, "over five minutes", told(w), []string{"5 lead model pre-step", "1 lead model pre-step", "1000 free " + freeEdge})
}

// An update session reads step files of both skills; it is the pipeline's only when it goes in by the route step.
func TestAnUpdateSession(t *testing.T) {
	update := func(step string) *leadWalk {
		return walkOf(t, tail((&tape{}).row(0, "assistant", obj{"attributionSkill": "ai-dlc-update", "message": obj{"id": "m", "content": []any{}}}).read(10, step), 20))
	}
	same(t, "buckets", []string{update("architecture").Bucket, update("route").Bucket, walkOf(t, tail((&tape{}).human(0, "hi"), 1)).Bucket}, []string{"update", "pipeline", "other"})
}

func TestTheAgentsOfAFork(t *testing.T) {
	first := (&tape{}).human(0, "go").use(1, "a1", "Agent", obj{})
	original := reduce("s1", "", append(first.bytes(), (&tape{}).human(400, "more").bytes()...), always, spoken)
	fork := reduce("s0", "", append(first.bytes(), (&tape{}).human(5000, "again").bytes()...), always, spoken)
	leads := ordered([]*transcript{fork, original})
	same(t, "the original is first", leads[0].Session, "s1")
	writer := map[string]int{}
	for i, l := range leads {
		for _, e := range l.Events {
			if _, ok := writer[e.UUID]; !ok {
				writer[e.UUID] = i
			}
		}
	}
	nested := &agentWork{Agent: "n", Session: "s1", By: "n1", Spans: []span{{at(20), at(8000)}}}
	spans := agentsOf(leads, []*agentWork{{Agent: "a", Session: "s1", By: "a1", Spans: []span{{at(2), at(9000)}}, Spawns: map[string]bool{"n1": true}}, nested}, writer)
	same(t, "when they ran", spans, [][]span{{{at(2), at(9000)}, {at(20), at(8000)}}, {{at(2), at(5000)}, {at(20), at(5000)}}})
	same(t, "a nested agent's root", nested.Root, "a1")
	again := agentsOf(leads, []*agentWork{{Agent: "a", Session: "s1", By: "a1", Spans: []span{{at(2), at(9)}, {at(6000), at(9000)}}}}, writer)
	same(t, "used again after the fork", again, [][]span{{{at(2), at(9)}, {at(6000), at(9000)}}, {{at(2), at(9)}}})
}

// An agent rests between the end of its turn and the next message to it, and not while a command of its own runs.
func TestWhenAnAgentRan(t *testing.T) {
	no := func(string) bool { return false }
	ran := func(p *tape) []span { return workOf(p.lead("s"), nil, no, no).Spans }
	turn := func() *tape { return (&tape{}).human(0, "look").say(10, "m", "claude-opus-5-6", nil) }
	same(t, "used again", ran(turn().human(5000, "and this").say(5010, "n", "claude-opus-5-6", nil)), []span{{at(0), at(10)}, {at(5000), at(5010)}})
	same(t, "a long call", ran((&tape{}).human(0, "look").use(10, "b", "Bash", obj{"command": "make"}).result(5000, "b", "", false).say(5010, "n", "claude-opus-5-6", nil)), []span{{at(0), at(5010)}})
	same(t, "a message during a long call", ran((&tape{}).human(0, "look").use(10, "b", "Bash", obj{"command": "make"}).human(5000, "hurry").result(5001, "b", "", false)), []span{{at(0), at(5001)}})
	same(t, "used again by a queued message", ran(turn().row(5000, "attachment", obj{"attachment": obj{"type": "queued_command", "prompt": "and this", "origin": obj{"kind": "human"}}}).say(5010, "n", "claude-opus-5-6", nil)),
		[]span{{at(0), at(10)}, {at(5000), at(5010)}})
	queued := func(prompt string) obj {
		return obj{"attachment": obj{"type": "queued_command", "prompt": prompt, "origin": obj{"kind": "human"}}}
	}
	same(t, "a queue's record before the message", ran(turn().row(5000, "queue-operation", obj{"operation": "enqueue", "content": "and this"}).row(5000, "attachment", queued("and this")).say(5010, "n", "claude-opus-5-6", nil)),
		[]span{{at(0), at(10)}, {at(5000), at(5010)}})
	same(t, "a message that quotes a command's end", ran(turn().human(5000, "why <task-id>bg1</task-id>?").say(5010, "n", "claude-opus-5-6", nil)), []span{{at(0), at(10)}, {at(5000), at(5010)}})
	same(t, "a command of its own ends, told in an attachment", ran(turn().row(5000, "attachment", queued(spoken.task+">\n<task-id>bg1</task-id>")).say(5010, "n", "claude-opus-5-6", nil)), []span{{at(0), at(5010)}})
	ends := obj{"operation": "enqueue", "content": spoken.task + ">\n<task-id>bg1</task-id>"}
	taken := obj{"operation": "remove", "content": spoken.task + ">\n<task-id>bg1</task-id>"}
	same(t, "a command of its own ends, told in the queue", ran(turn().row(600, "queue-operation", ends).row(601, "queue-operation", taken).say(605, "n", "claude-opus-5-6", nil)), []span{{at(0), at(605)}})
	same(t, "a command of its own ends", ran(turn().notice(5000, "bg1", "completed", "(exit code 0)", "/o").say(5010, "n", "claude-opus-5-6", nil)), []span{{at(0), at(5010)}})
}

// A step file that a context tool read is as good as one that Read did.
func TestAStepFileReadByAnotherTool(t *testing.T) {
	const file = "/x/.claude/skills/ai-dlc/steps/handoff.md"
	for tool, input := range map[string]obj{"ctx_execute_file": {"path": file, "language": "shell", "code": "cat"}, "ctx_execute": {"file": file, "language": "shell", "code": "cat"}, "ctx_index": {"path": file}} {
		label := "handoff"
		if tool == "ctx_index" {
			label = beforeSteps
		}
		p := (&tape{}).use(0, "c", "mcp__context-mode__"+tool, input).result(1, "c", "x", false)
		same(t, tool, told(walkOf(t, tail(p, 2)))[1:], []string{"1 lead model " + label})
	}
}

func TestAClockThatGoesBack(t *testing.T) {
	ahead := func(sec int) int {
		return walkOf(t, tail((&tape{}).human(0, "go").row(sec, "attachment", obj{"attachment": obj{"type": "x"}}).human(20, "on"), 30)).Back
	}
	same(t, "records behind", []int{ahead(320), ahead(3700)}, []int{0, 2})
}

// An agent whose starting call is in no lead's file ran for the session that its own file is in.
func TestAnAgentThatNoCallStarted(t *testing.T) {
	leads := []*transcript{(&tape{}).human(0, "go").lead("s1"), (&tape{}).human(1, "go").lead("s2")}
	same(t, "when it ran", agentsOf(leads, []*agentWork{{Agent: "a", Session: "s2", By: "gone", Spans: []span{{at(2), at(9)}}}}, map[string]int{}), [][]span{nil, {{at(2), at(9)}}})
}

// Of files with the same first records, the one that wrote on first is the original, in whatever order they come.
func TestTheOrderOfForks(t *testing.T) {
	first := string((&tape{}).human(0, "go").human(50, "on").bytes())
	second := string((&tape{}).human(5000, "again").bytes())
	file := func(name, text string) *transcript { return reduce(name, "", []byte(text), always, spoken) }
	for _, c := range []struct {
		name  string
		files []*transcript
		want  string
	}{
		{"both went on", []*transcript{file("fork", first+second), file("original", first+string((&tape{}).human(400, "more").bytes()))}, "[original fork]"},
		{"the original did not", []*transcript{file("fork", first+second), file("original", first)}, "[original fork]"},
		{"a fork of a fork", []*transcript{file("third", first+second+string((&tape{}).human(7000, "x").human(7001, "y").human(7002, "z").bytes())), file("fork", first+second), file("original", first)}, "[original fork third]"},
		{"another session", []*transcript{file("late", second), file("early", first)}, "[early late]"},
	} {
		n := len(c.files)
		for turn := 0; turn < 2*n; turn++ { // each rotation, and each backwards
			var in []*transcript
			for i := range c.files {
				if turn < n {
					in = append(in, c.files[(turn+i)%n])
				} else {
					in = append(in, c.files[(turn-i+n)%n])
				}
			}
			var got []string
			for _, l := range ordered(in) {
				got = append(got, l.Session)
			}
			same(t, c.name, got, c.want)
		}
	}
}

// A call that never gets a result, and a background command that never ends, are waited for no longer than their turn.
func TestWhatNeverEnds(t *testing.T) {
	ask := (&tape{}).use(0, "q", "AskUserQuestion", obj{}).human(10, "never mind").over(20).human(1020, "on")
	same(t, "a question", told(walkOf(t, tail(ask, 1021))), []string{"10 operator wait pre-step", "10 lead model pre-step", "1000 operator wait pre-step", "1 lead model pre-step"})
	call := (&tape{}).use(0, "b", "Bash", obj{"command": "make"}).over(20).human(1020, "on")
	same(t, "a call", told(walkOf(t, tail(call, 1021)))[1:], []string{"1000 operator wait pre-step", "1 lead model pre-step"})
	server := (&tape{}).background(0, "b", "serve", "bg1", "started").over(5).human(1005, "on")
	same(t, "a background command", told(walkOf(t, tail(server, 1006)))[2:], []string{"1000 operator wait pre-step", "1 lead model pre-step"})
}

func TestTheStepOfALeadsTime(t *testing.T) {
	p := (&tape{}).human(0, "go").read(10, "route").
		run(20, engine+" snapshot update --set current_step_file architecture.md", "1 op(s) written to x", false).
		read(30, "test-strategy").
		read(40, "_gate-procedures").
		read(50, "handoff").
		read(60, "architecture")
	same(t, "steps", told(walkOf(t, tail(p, 70))), []string{"10 lead model pre-step", "1 lead tool route", "9 lead model route", "1 lead tool route",
		"9 lead model architecture", "1 lead tool architecture", "9 lead model architecture", "1 lead tool architecture", "9 lead model architecture",
		"1 lead tool handoff", "9 lead model handoff", "1 lead tool architecture", "9 lead model architecture"})
	refused := (&tape{}).read(0, "requirements").use(10, "r", "Read", obj{"file_path": "/p/.claude/skills/ai-dlc/steps/handoff.md"}).result(11, "r", "no", true)
	walk := walkOf(t, tail(refused, 20))
	same(t, "a read that was refused", told(walk), []string{"1 lead tool requirements", "9 lead model requirements", "1 lead tool requirements", "9 lead model requirements"})
	same(t, "and it is no read", walk.Reads[12], 1)
	inGate := (&tape{}).run(0, engine+" gate arms --gate requirements --step requirements.md", "GATE-RUN requirements arms PASS nonce=requirements-20300102T000000Z", false).
		read(10, "route").read(20, "gate-validation")
	same(t, "a resume into an open gate", told(walkOf(t, tail(inGate, 30)))[1:], []string{"9 lead model gate-validation[requirements]", "1 lead tool route",
		"9 lead model route", "1 lead tool gate-validation[requirements]", "9 lead model gate-validation[requirements]"})
	w := walkOf(t, tail((&tape{}).human(0, "go").read(10, "architecture"), 20))
	same(t, "a read while no step is known", told(w), []string{"10 lead model pre-step", "1 lead tool architecture", "9 lead model architecture"})
	same(t, "and that is said", w.Inferred[12], 10000)
}

func TestACopiedRecordCountsOnce(t *testing.T) {
	p := (&tape{}).human(0, "go").say(10, "m1", "claude-opus-5-6", obj{"output_tokens": 5}).say(20, "m2", "claude-opus-5-6", obj{"output_tokens": 7})
	l := p.lead("s")
	copied := l.Events[1].UUID
	w := walkLead(l, buildTimeline(nil, nil), []sprint{{N: 12, From: t0 - 1, To: at(100)}}, nil, nil,
		func(id string) bool { return id == copied }, func(msg string) bool { return msg == "m1" })
	same(t, "time", told(w), []string{"20 free " + freeCopy})
	same(t, "messages", len(w.Calls), 1)
	same(t, "tokens", w.Calls[0].Usage.Out, 7)
}

func TestAMessageOfSeveralLines(t *testing.T) {
	p := (&tape{}).say(0, "m1", "claude-opus-5-6", obj{"output_tokens": 1}).say(1, "m1", "claude-opus-5-6", obj{"output_tokens": 9}).say(2, "m2", "claude-opus-5-6", obj{"output_tokens": 2})
	var got []int64
	for _, c := range walkOf(t, p).Calls {
		got = append(got, c.Usage.Out)
	}
	same(t, "the last line of each", got, []int64{9, 2})
}

// The client compacts a session that nobody works in: the turn that was over still is.
func TestACompactionWhileNobodyWorks(t *testing.T) {
	const resume = "<command-message>ai-dlc</command-message>\n<command-name>/ai-dlc</command-name>\n<command-args>resume</command-args>"
	const step = " pre-step"
	pause := func() *tape {
		return (&tape{}).run(0, engine+" session handoff-finish", "pause flag set", false).over(2)
	}
	restart := func(p *tape, sec int) *tape {
		return p.row(sec, "system", obj{"subtype": "local_command", "content": "<command-name>/restart</command-name>"})
	}
	handoff := func() *tape {
		return (&tape{}).run(0, engine+" snapshot update --set current_step_file retro.md", "1 op(s) written to x", false).read(2, "handoff").over(4)
	}
	text := spoken.task + ">\n<task-id>x</task-id>\n<status>completed</status>\n</" + spoken.task[1:] + ">"
	queued := func(operation string) obj { return obj{"operation": operation, "content": text} }
	inTurn := obj{"attachment": obj{"type": "queued_command", "prompt": text}}
	hook := obj{"attachment": obj{"type": "hook_success", "hookName": "x", "hookEvent": "SessionStart"}}
	for _, c := range []struct {
		name   string
		tape   *tape
		agents []span
		from   int // the first piece shown
		want   []string
	}{
		{"none", pause().human(9002, resume), nil, 2, []string{"1 lead model" + step, "9000 free " + freeHandoff}},
		{"a boundary alone", pause().boundary(1002).human(9002, resume), nil, 2, []string{"1 lead model" + step, "9000 free " + freeHandoff}},
		{"before a bare resume", pause().boundary(1002).summary(1003).human(9002, resume), nil, 2, []string{"1 idle under 5 min" + step, "1 lead model" + step, "8999 free " + freeHandoff}},
		{"before another prompt", pause().boundary(1002).summary(1003).human(9002, "go on"), nil, 2, []string{"1000 operator wait" + step, "1 idle under 5 min" + step, "7999 operator wait" + step, "1 lead model" + step}},
		{"a prompt between it and the resume", pause().boundary(1002).summary(1003).human(2003, "go on").over(2004).human(9002, resume), nil, 2,
			[]string{"1000 operator wait" + step, "1 idle under 5 min" + step, "1000 operator wait" + step, "1 lead model" + step, "6998 operator wait" + step, "1 lead model" + step}},
		{"before a restart", restart(handoff().boundary(1004).summary(1005).row(1006, "attachment", hook), 9002), nil, 4,
			[]string{"2 idle under 5 min handoff", "1 idle under 5 min handoff", "8996 free " + freeHandoff}},
		{"before a prompt, then a restart", restart(handoff().boundary(1004).summary(1005).human(2005, "on").over(2006), 9002), nil, 4,
			[]string{"1000 operator wait handoff", "1 idle under 5 min handoff", "1000 operator wait handoff", "1 lead model handoff", "1 idle under 5 min handoff", "6996 free " + freeHandoff}},
		{"before a restart, an agent at work", restart(handoff().boundary(1004).summary(1005), 9002), []span{{at(1), at(8000)}}, 4,
			[]string{"1000 long wait handoff", "1 agents under 5 min handoff", "7997 long wait handoff", "1 idle under 5 min handoff"}},
		{"in a turn", (&tape{}).human(0, "go").boundary(100).summary(101).human(1101, "on"), nil, 0, []string{"101 lead model" + step, "1000 operator wait" + step, "1 lead model" + step}},
		{"in a turn, a slow model", (&tape{}).human(0, "go").boundary(100).summary(101).say(1101, "m", "claude-opus-5-6", nil), nil, 0, []string{"101 lead model" + step, "1000 long wait" + step, "1 lead model" + step}},
		{"the model goes on, a notice is in the queue", (&tape{}).human(0, "go").over(5).boundary(100).summary(101).row(103, "queue-operation", queued("enqueue")).say(115, "m", "claude-opus-5-6", nil).row(103, "attachment", inTurn), nil, 0,
			[]string{"5 lead model" + step, "96 idle under 5 min" + step, "15 lead model" + step}},
		{"the model goes on, the notice stands before it", (&tape{}).human(0, "go").over(5).boundary(100).summary(101).row(103, "attachment", inTurn).say(115, "m", "claude-opus-5-6", nil), nil, 0,
			[]string{"5 lead model" + step, "96 idle under 5 min" + step, "15 lead model" + step}},
		{"a person comes, a notice is in the queue", (&tape{}).human(0, "go").over(5).boundary(100).summary(101).row(103, "attachment", inTurn).human(115, "on"), nil, 0,
			[]string{"5 lead model" + step, "110 idle under 5 min" + step, "1 lead model" + step}},
		{"a notice begins the next turn", (&tape{}).human(0, "go").over(5).boundary(100).summary(101).row(103, "queue-operation", queued("enqueue")).notice(104, "x", "completed", "done", "/o/x").say(115, "m", "claude-opus-5-6", nil), nil, 0,
			[]string{"5 lead model" + step, "99 idle under 5 min" + step, "12 lead model" + step}},
		{"after a turn, and the model goes on by itself", (&tape{}).human(0, "go").over(5).boundary(100).summary(101).say(201, "m", "claude-opus-5-6", nil), nil, 0,
			[]string{"5 lead model" + step, "96 idle under 5 min" + step, "101 lead model" + step}},
	} {
		sec := int((c.tape.lead("s").last()-t0)/1000) + 1
		same(t, c.name, told(walkOf(t, tail(c.tape, sec), c.agents...))[c.from:], c.want)
	}
}

// A lead reads a long step file in pieces. A later piece of route or handoff is a look at it and no entry.
func TestAPieceOfAStepFile(t *testing.T) {
	piece := func(p *tape, sec int, step string, more obj) *tape {
		in := obj{"file_path": "/p/.claude/skills/ai-dlc/steps/" + step + ".md"}
		for k, v := range more {
			in[k] = v
		}
		return p.use(sec, "piece", "Read", in).result(sec+1, "piece", "text", false)
	}
	later := obj{"offset": 70, "limit": 30}
	set := func() *tape {
		return (&tape{}).run(0, engine+" snapshot update --set current_step_file stories-test-strategy.md", "1 op(s) written to x", false)
	}
	for _, c := range []struct {
		name string
		tape *tape
		want string
	}{
		{"a later piece of route", piece(set(), 10, "route-fresh-start", later), "stories-test-strategy"},
		{"a later piece of handoff", piece(set(), 10, "handoff", later), "stories-test-strategy"},
		{"a later piece, no limit", piece(set(), 10, "handoff", obj{"offset": 2}), "stories-test-strategy"},
		{"a later piece, the number in quotes", piece(set(), 10, "handoff", obj{"offset": "70"}), "stories-test-strategy"},
		{"the first piece of route", piece(set(), 10, "route-fresh-start", obj{"offset": 1, "limit": 30}), "route"},
		{"the first piece, no offset", piece(set(), 10, "handoff", obj{"limit": 30}), "handoff"},
		{"offset 0", piece(set(), 10, "handoff", obj{"offset": 0}), "handoff"},
		{"a later piece after the first", piece(set().read(5, "handoff"), 10, "handoff", later), "handoff"},
		{"a later piece of the step in force ends the handoff", piece(set().read(5, "handoff"), 10, "stories-test-strategy", later), "stories-test-strategy"},
		{"no step known", piece((&tape{}).human(0, "go"), 10, "architecture", later), "architecture"},
		{"no step known, route read before", piece((&tape{}).human(0, "go").read(5, "route"), 10, "handoff", later), "route"},
		{"no step known, handoff read before", piece((&tape{}).human(0, "go").read(5, "handoff"), 10, "route", later), "handoff"},
		{"no step known, route", piece((&tape{}).human(0, "go"), 10, "route", later), "route"},
	} {
		w := walkOf(t, tail(c.tape, 20))
		same(t, c.name, w.Pieces[len(w.Pieces)-1].Step, c.want)
	}
	first := walkOf(t, tail(piece((&tape{}).human(0, "go").read(5, "route"), 10, "route", later), 20))
	same(t, "a later piece makes no guess of an entry", first.Inferred[12], 0)
	update := piece((&tape{}).row(0, "assistant", obj{"attributionSkill": "ai-dlc-update", "message": obj{"id": "m", "content": []any{}}}), 10, "route", later)
	same(t, "an update session that looks at route", walkOf(t, tail(update, 20)).Bucket, "update")
}

func TestTheCallThatStartedAnAgent(t *testing.T) {
	names := func(session string, calls ...string) *transcript {
		l := &transcript{Session: session}
		for _, c := range calls {
			l.Events = append(l.Events, event{Results: []result{{ID: c, Agent: "helper@team"}}})
		}
		return l
	}
	show := func(all ...*transcript) string {
		by, several := startersOf(all).of("helper@team", "s1")
		if several {
			return by + "several"
		}
		return by
	}
	same(t, "a copy in a forked session's file", show(names("s1", "t1"), names("s2", "t1")), "t1")
	same(t, "named in another session alone", show(names("s1"), names("s2", "t9")), "")
	same(t, "the same name in another session", show(names("s2", "t2"), names("s1", "t1")), "t1")
	same(t, "a copy of the record in an agent's file", show(names("s1", "t1"), names("s1", "t1")), "t1")
	same(t, "two calls", show(names("s1", "t2", "t3")), "several")
	same(t, "none", show(names("s1")), "")
}
