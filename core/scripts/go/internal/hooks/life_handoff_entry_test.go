package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// tPart is a Read's response that delivered these lines.
func tPart(start, lines, total any) tObj {
	return tObj{"type": "text", "file": tObj{"filePath": "f", "startLine": start, "numLines": lines, "totalLines": total}}
}

func (x *tGate) after(input tObj, response any) Payload {
	p := x.payload(evPost, "Read", input)
	p.ToolResponse = json.RawMessage(tJSON(response))
	return p
}

func (x *tGate) steps(name string) string { return filepath.Dir(x.step) + "/" + name + ".md" }

// got is the finished Read of a step file, whole.
func (x *tGate) got(step string) Answer {
	return lifeEntry(x.w, x.after(tObj{"file_path": x.steps(step), "offset": 1}, tPart(1, 9, 9)))
}

func (x *tGate) gate(nonce, step, session string) {
	x.t.Helper()
	if err := record.CheckpointOpenGate(x.w, nonce); err != nil {
		x.t.Fatal(err)
	}
	if step != "" {
		x.put(record.CheckpointDir(x.w)+"/STEP", step+"\t"+session+"\n")
	}
}

const tNonceA = "story-20300102T030405Z"

func (x *tGate) at() (open, step, left string) {
	x.t.Helper()
	o, err := record.CheckpointOpenNonce(x.w)
	s, err2 := record.CheckpointStep(x.w)
	l, err3 := record.CheckpointLeft(x.w)
	if err != nil || err2 != nil || err3 != nil {
		x.t.Fatal(err, err2, err3)
	}
	return o.Nonce, s.Step + "/" + s.Session, l.Nonce
}

func (x *tGate) entered() bool {
	x.t.Helper()
	in, err := record.HandoffEntered(x.w)
	if err != nil {
		x.t.Fatal(err)
	}
	return in
}

// Which read of the handoff step marks that the lead is in the procedure (48, 49).
func TestLifeEntryHandoff(t *testing.T) {
	mark := func(name, step string) func(x *tGate, p *Payload) {
		return func(x *tGate, p *Payload) { x.put(x.state(name), "step_file="+step+"\n") }
	}
	live := func(edit func(m *lifeMarker)) func(x *tGate, p *Payload) {
		return func(x *tGate, p *Payload) {
			x.fire(func(m *lifeMarker) {
				m.StepFile = x.steps("handoff")
				if edit != nil {
					edit(m)
				}
			})
		}
	}
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}} {
		for _, c := range []struct {
			name string
			edit func(x *tGate, p *Payload)
			want bool
		}{
			{"a voluntary read", nil, true},
			{"a chunk of it", func(x *tGate, p *Payload) {
				p.ToolInput = json.RawMessage(tJSON(tObj{"file_path": x.steps("handoff"), "offset": 5, "limit": 2}))
			}, true},
			{"with an unreadable response", func(x *tGate, p *Payload) { p.ToolResponse = nil }, true},
			{"a teammate", func(x *tGate, p *Payload) { p.AgentID = "a" }, false},
			{"this call's mark", mark(lifeSatisfiedName+".tu-1", "a/steps/handoff.md"), false},
			{"another call's mark", mark(lifeSatisfiedName+".tu-2", "a/steps/handoff.md"), true},
			{"the shared mark", mark(lifeSatisfiedName, "steps/handoff.md"), false},
			{"the shared mark of another step", mark(lifeSatisfiedName, "a/steps/other.md"), true},
			{"the shared mark with a NUL in it", mark(lifeSatisfiedName, "steps/hand\x00off.md"), false},
			{"an empty mark", mark(lifeSatisfiedName, ""), true},
			{"a live marker of it", live(nil), false},
			{"a live marker in an update session", func(x *tGate, p *Payload) {
				live(nil)(x, p)
				x.put(x.tr, tUpdater)
			}, true},
			{"another session's marker", live(func(m *lifeMarker) { m.SessionID = "s2" }), true},
			{"a marker that holds nobody", live(func(m *lifeMarker) { m.StepResolved = "0" }), true},
			{"a marker of another step", live(func(m *lifeMarker) { m.StepFile = "a/steps/other.md" }), true},
			{"another file", func(x *tGate, p *Payload) {
				p.ToolInput = json.RawMessage(tJSON(tObj{"file_path": "docs/handoff.md", "offset": 1}))
			}, false},
			{"a name with a line end", func(x *tGate, p *Payload) {
				p.ToolInput = json.RawMessage(tJSON(tObj{"file_path": x.steps("handoff") + "\n", "offset": 1}))
			}, false},
			{"a name with a NUL", func(x *tGate, p *Payload) {
				p.ToolInput = json.RawMessage(tJSON(tObj{"file_path": x.steps("handoff") + "\x00", "offset": 1}))
			}, false},
			{"another tool", func(x *tGate, p *Payload) { p.ToolName = "Write" }, false},
		} {
			x := tGateNew(t, layout...)
			x.put(x.steps("handoff"), tLines(9, 9))
			p := x.after(tObj{"file_path": x.steps("handoff"), "offset": 1}, tPart(1, 9, 9))
			if c.edit != nil {
				c.edit(x, &p)
			}
			if a := lifeEntry(x.w, p); a.Deny != "" || len(a.Rewrite) > 0 || a.Feedback != "" {
				t.Errorf("%s: %+v", c.name, a)
			}
			if x.entered() != c.want {
				t.Errorf("%s: marked %v", c.name, x.entered())
			}
		}
	}
	// A mark answers for one read, and only a lead's takes it.
	x := tGateNew(t)
	x.put(x.steps("handoff"), "a\n")
	x.put(x.state(lifeSatisfiedName), "step_file="+x.steps("handoff")+"\n")
	p := x.after(tObj{"file_path": x.steps("handoff"), "offset": 1}, tPart(1, 1, 1))
	p.AgentID = "a"
	lifeEntry(x.w, p)
	x.want("a teammate leaves the mark", x.has(lifeSatisfiedName))
	p.AgentID = ""
	lifeEntry(x.w, p)
	x.want("the lead takes it", !x.has(lifeSatisfiedName) && !x.entered())
	lifeEntry(x.w, p)
	x.want("the next read is voluntary", x.entered())
	// Where no pipeline ran, reading the file makes no state.
	x = tGateNew(t)
	os.RemoveAll(record.OutputDir(x.w))
	x.put(x.steps("handoff"), "a\n")
	x.got("handoff")
	x.want("no state directory", !lifeIsDir(x.w, record.OutputDir(x.w)))
}

// The two checks together: a recovery that sends the lead to the handoff step does not mark it, chunk for chunk.
func TestLifeEntryAfterRecovery(t *testing.T) {
	x := tGateNew(t)
	x.step = x.steps("handoff")
	x.put(x.step, tLines(700, 60))
	x.fire(nil)
	for i := 0; x.has(".recover-fired"); i++ {
		if i > 20 {
			t.Fatal("no end")
		}
		path, offset, limit := tNamed(t, x.ls().Deny)
		in := tObj{"file_path": path, "offset": offset, "limit": limit}
		p := x.payload(evPre, "Read", in)
		p.ToolUseID = fmt.Sprint("tu-", i)
		lifeGateFirst(x.w, p)
		q := x.after(in, tPart(offset, limit, 700))
		q.ToolUseID = p.ToolUseID
		lifeEntry(x.w, q)
		x.want("not marked", !x.entered())
	}
	x.got("handoff")
	x.want("a read after the recovery is marked", x.entered())
}

// What leaves a gate (50), and what moves the lead's step (49).
func TestLifeEntryGate(t *testing.T) {
	type in struct{ offset, limit, response any }
	part := in{1, nil, tPart(1, 9, 9)}
	for _, c := range []struct {
		name          string
		step          string
		in            in
		edit          func(x *tGate, p *Payload)
		open, at      string
		left, noGated bool
	}{
		{name: "a whole read of another step", step: "review", in: part, at: "review/s1", left: true},
		{name: "all but an empty last line", step: "review", in: in{1, nil, tPart(1, 8, 9)}, at: "review/s1", left: true},
		{name: "a response with no lines given", step: "review", in: in{1, nil, tObj{"type": "x"}}, at: "review/s1", left: true},
		{name: "the gate's own step", step: "story-dev", in: part, open: tNonceA, at: "story-dev/s1"},
		{name: "a part, by the response", step: "review", in: in{1, nil, tPart(1, 7, 9)}, open: tNonceA, at: "story-dev/s1"},
		{name: "with a limit that took all", step: "review", in: in{1, 99, tPart(1, 9, 9)}, at: "review/s1", left: true},
		{name: "with a limit", step: "review", in: in{1, 99, tObj{"type": "x"}}, open: tNonceA, at: "story-dev/s1"},
		{name: "from line 2", step: "review", in: in{2, nil, tPart(2, 8, 9)}, open: tNonceA, at: "story-dev/s1"},
		{name: "an offset that is text", step: "review", in: in{"1", nil, tObj{"type": "x"}}, open: tNonceA, at: "story-dev/s1"},
		{name: "a refused read", step: "review", in: in{1, nil, "Error: denied"}, open: tNonceA, at: "story-dev/s1"},
		{name: "no response", step: "review", in: in{1, nil, nil}, open: tNonceA, at: "story-dev/s1"},
		{name: "the gate file", step: "gate-validation", in: part, open: tNonceA, at: "story-dev/s1"},
		{name: "a shared file", step: "_gate-procedures", in: part, open: tNonceA, at: "story-dev/s1"},
		{name: "the route", step: "route", in: part, open: tNonceA, at: "story-dev/s1"},
		{name: "the handoff", step: "handoff", in: part, open: tNonceA, at: "story-dev/s1"},
		{name: "another session", step: "review", in: part, edit: func(x *tGate, p *Payload) { p.SessionID = "s2" }, open: tNonceA, at: "story-dev/s1"},
		{name: "another session in the gate's step", step: "story-dev", in: part, edit: func(x *tGate, p *Payload) { p.SessionID = "s2" }, open: tNonceA, at: "story-dev/s2"},
		{name: "no session", step: "review", in: part, edit: func(x *tGate, p *Payload) { p.SessionID = "" }, open: tNonceA, at: "story-dev/s1"},
		{name: "a teammate", step: "review", in: part, edit: func(x *tGate, p *Payload) { p.AgentID = "a" }, open: tNonceA, at: "story-dev/s1"},
		{name: "a read the recovery asked for", step: "review", in: part, edit: func(x *tGate, p *Payload) {
			p.SessionID = "s2"
			x.put(x.state(lifeSatisfiedName), "step_file="+x.steps("review")+"\n")
		}, open: tNonceA, at: "story-dev/s2"},
		{name: "a mark with a NUL in it", step: "review", in: part, edit: func(x *tGate, p *Payload) {
			x.put(x.state(lifeSatisfiedName), "step_file=a/steps/rev\x00iew.md\n")
		}, open: tNonceA, at: "story-dev/s1"},
		{name: "a NUL in the gate's step", step: "story-dev", in: part, edit: func(x *tGate, p *Payload) {
			x.put(record.CheckpointDir(x.w)+"/STEP", "story\x00-dev\ts1\n")
		}, open: tNonceA, at: "story\x00-dev/s1"},
		{name: "no gate open", step: "review", in: in{4, 2, nil}, noGated: true, at: "review/s1"},
		{name: "no gate open, an aside", step: "route", in: part, noGated: true, at: "story-dev/s1"},
		{name: "no gate open, one the recovery asked for", step: "review", in: part, noGated: true, edit: func(x *tGate, p *Payload) {
			x.put(x.state(lifeSatisfiedName+".tu-1"), "step_file="+x.steps("review")+"\n")
		}, at: "review/s1"},
	} {
		x := tGateNew(t)
		x.put(x.steps(c.step), tLines(9, 9))
		x.gate(tNonceA, "story-dev", "s1")
		if c.noGated {
			os.Remove(record.CheckpointDir(x.w) + "/OPEN")
		}
		input := tObj{"file_path": x.steps(c.step), "offset": c.in.offset}
		if c.in.limit != nil {
			input["limit"] = c.in.limit
		}
		p := x.after(input, c.in.response)
		if c.edit != nil {
			c.edit(x, &p)
		}
		a := lifeEntry(x.w, p)
		open, at, left := x.at()
		if open != c.open || at != c.at || (left == tNonceA) != c.left {
			t.Errorf("%s: open %q, step %q, left %q", c.name, open, at, left)
		}
		if (a.Context != "") != c.left || c.left && (!strings.HasPrefix(a.Context, record.ProvenanceMarker(lifeEntryName, evPost, tNonce(x.w))+"\n") || !strings.Contains(a.Context, tNonceA)) {
			t.Errorf("%s: context %q", c.name, a.Context)
		}
		x.want(c.name+": the mark is taken", !x.has(lifeSatisfiedName) && !x.has(lifeSatisfiedName+".tu-1"))
	}
	// The record of the gate says that no recovery told the lead of it yet, and the note names the command as it runs.
	for program, opts := range map[string][]basetest.Option{"core/scripts/go/": nil, "scripts/ai-dlc/go/": {basetest.Installed()}} {
		x := tGateNew(t, opts...)
		x.gate(tNonceA, "story-dev", "s1")
		a := x.got("review")
		data, _ := os.ReadFile(record.CheckpointDir(x.w) + "/LEFT")
		if string(data) != tNonceA+"\treview\tstory-dev\n" {
			t.Errorf("the record of the gate that was left: %q", data)
		}
		want := "`" + program + shcmdEntry + " " + record.CheckpointDoneVerb + " --nonce " + tNonceA + "`"
		x.want("the note says "+want, strings.Contains(a.Context, want))
	}
	// A bare Read of a file that is always rewritten was not, so its result may be a stub.
	x := tGateNew(t, basetest.Installed())
	x.gate(tNonceA, "story-dev", "s1")
	a := lifeEntry(x.w, x.after(tObj{"file_path": x.steps("review")}, tPart(1, 9, 9)))
	open, _, _ := x.at()
	x.want("a bare read leaves no gate and says so", open == tNonceA && strings.Contains(a.Context, "carried no offset"))
	// Where the file may be read bare, a bare read is whole.
	x = tGateNew(t)
	x.gate(tNonceA, "story-dev", "s1")
	lifeEntry(x.w, x.after(tObj{"file_path": x.steps("review")}, tPart(1, 9, 9)))
	open, _, _ = x.at()
	x.want("a bare read of any other file is whole", open == "")
	// A gate record that cannot be read stays as it is.
	x = tGateNew(t)
	x.gate(tNonceA, "story-dev", "s1")
	os.Chmod(record.CheckpointDir(x.w)+"/OPEN", 0)
	x.got("review")
	os.Chmod(record.CheckpointDir(x.w)+"/OPEN", 0o644)
	open, _, _ = x.at()
	x.want("the gate is open and the check says why", open == tNonceA && strings.Contains(x.c.Stderr(), "cannot be read"))
	// No gate was ever opened: no record is made.
	x = tGateNew(t)
	x.put(x.steps("review"), "a\n")
	x.got("review")
	x.want("no gate directory", !lifeIsDir(x.w, record.CheckpointDir(x.w)))
}

// A step read in chunks leaves the gate once its last lines are in (50, 51).
func TestLifeEntryChunksLeave(t *testing.T) {
	x := tGateNew(t)
	x.put(x.steps("review"), tLines(9, 9))
	x.gate(tNonceA, "story-dev", "s1")
	chunk := func(step string, from, lines int) Answer {
		return lifeEntry(x.w, x.after(tObj{"file_path": x.steps(step), "offset": from, "limit": lines}, tPart(from, lines, 9)))
	}
	open := func() bool { o, _, _ := x.at(); return o != "" }
	x.want("the first chunk gives no hint and leaves nothing", chunk("review", 1, 3).Context == "" && open())
	x.want("nor does a hole", chunk("review", 7, 3).Context == "" && open())
	x.want("the last missing lines leave the gate", chunk("review", 4, 3).Context != "" && !open())
	// Chunks from the middle alone make no record.
	x = tGateNew(t)
	x.gate(tNonceA, "story-dev", "s1")
	chunk("review", 4, 6)
	names, _ := x.w.FS.ReadDir(x.state(lifeIntentDir))
	x.want("no record", len(names) == 0)
	// The lead's return to the gate's own step drops the other steps' records.
	chunk("review", 1, 3)
	x.got("story-dev")
	names, _ = x.w.FS.ReadDir(x.state(lifeIntentDir))
	x.want("the other step's record is dropped", len(names) == 0)
	chunk("review", 4, 6)
	x.want("and its last chunk leaves nothing", open())
	// A read the recovery asked for drops the record of its own step.
	chunk("review", 1, 3)
	x.put(x.state(lifeSatisfiedName), "step_file="+x.steps("review")+"\n")
	chunk("review", 4, 2)
	chunk("review", 6, 4)
	x.want("the rest of a mandated step leaves nothing", open())
	// A recovery's own step file makes no record.
	x = tGateNew(t)
	x.fire(func(m *lifeMarker) { m.StepFile = x.steps("review") })
	chunk("review", 1, 3)
	names, _ = x.w.FS.ReadDir(x.state(lifeIntentDir))
	x.want("no record during the recovery", len(names) == 0)
}

// The hint: what a bare Read that was refused still misses (51).
func TestLifeEntryHint(t *testing.T) {
	x := tGateNew(t, basetest.Installed())
	step := x.steps("review")
	x.put(step, tLines(1000, 60))
	bare := func(agent string) {
		p := x.payload(evPre, "Read", tObj{"file_path": step})
		p.AgentID = agent
		lifeGateFirst(x.w, p)
	}
	chunk := func(agent string, from, lines, total any) string {
		p := x.after(tObj{"file_path": step, "offset": from, "limit": lines}, tPart(from, lines, total))
		p.AgentID = agent
		return lifeEntry(x.w, p).Context
	}
	bare("")
	bare("a1")
	x.want("the first missing line and a chunk that fits", strings.Contains(chunk("", 1, 200, 1000), "is 1000 lines; read so far 1-200. ") &&
		strings.Contains(chunk("", 1, 200, 1000), "offset=201 limit="))
	hint := chunk("", 401, 100, 1000)
	var offset, limit int
	fmt.Sscanf(hint[strings.Index(hint, "offset="):], "offset=%d limit=%d", &offset, &limit)
	sizes := lifeLineSizes([]byte(tLines(1000, 60)))
	if offset != 201 || limit < 200 || lifeSpanBytes(sizes, lifeSpan{offset, offset + limit - 1}) > lifeReadChunk {
		t.Errorf("the hint: %s", hint)
	}
	x.want("a teammate's record is its own", strings.Contains(chunk("a1", 1, 10, 1000), "read so far 1-10. "))
	x.want("a refused read adds nothing", chunk("", "x", 100, 1000) == "" && strings.Contains(chunk("", 1, 1, 1000), "offset=201"))
	x.want("a range of another state of the file is no cover", strings.Contains(chunk("", 1, 5, 1001), "read so far 1-5. "))
	chunk("", 201, 200, 1000)
	x.want("the last one ends it", chunk("", 501, 500, 1000) == "" && chunk("", 1, 2, 1000) == "")
	x.want("the teammate's stands", chunk("a1", 11, 10, 1000) != "")
	// With no file to measure, the lines that are left bound the hint.
	bare("a2")
	os.Remove(x.path(step))
	x.want("no file", strings.Contains(chunk("a2", 1, 10, 100), "offset=11 limit=90"))
	// A context that does not fit is left out whole.
	p := x.after(tObj{"file_path": step, "offset": 11, "limit": 2}, tPart(11, 2, 100))
	p.AgentID = "a2"
	p.ContextLeft = 50
	x.want("no room", lifeEntry(x.w, p).Context == "")
}

func TestLifeEntryAnswerFits(t *testing.T) {
	x := tGateNew(t)
	note, hint := strings.Repeat("n", 300), strings.Repeat("h", 300)
	head := len(lifeEntryAnswer(x.w, Payload{ContextLeft: 9999}, "", "h").Context) - 1
	for _, c := range []struct {
		room, context int
		message       bool
	}{{head + 601, head + 601, false}, {head + 600, head + 300, false}, {head + 299, 0, true}} {
		a := lifeEntryAnswer(x.w, Payload{ContextLeft: c.room}, note, hint)
		if len(a.Context) != c.context || (a.Message == note) != c.message || c.context > 0 && !strings.Contains(a.Context, note) {
			t.Errorf("room %d: %d characters, message %v", c.room, len(a.Context), a.Message != "")
		}
	}
	if a := lifeEntryAnswer(x.w, Payload{ContextLeft: head + 5}, note, "hint"); !strings.Contains(a.Context, "hint") || a.Message != note {
		t.Errorf("the hint alone fits: %+v", a)
	}
	if a := lifeEntryAnswer(x.w, Payload{ContextLeft: 9999}, "", ""); a.Context != "" || a.Message != "" {
		t.Errorf("nothing to say: %+v", a)
	}
}

// Ranges that parallel reads add stay, and one left behind by a completed record counts for nothing (51).
func TestLifeIntentRecord(t *testing.T) {
	for _, c := range []struct {
		name, text string
		total      int
		next       int
		open, all  bool
	}{
		{"in any order", "path=a\n5 9 9\n1 4 9\n", 9, 10, true, true},
		{"a hole", "path=a\n6 9 9\n1 4 9\n", 9, 5, true, false},
		{"an empty last line missing", "path=a\n1 8 9\n", 9, 9, true, true},
		{"two lines missing", "path=a\n1 7 9\n", 9, 8, true, false},
		{"opened twice", "path=a\n1 4 9\npath=a\n5 9 9\n", 9, 10, true, true},
		{"in front of the opening line", "1 9 9\npath=a\n", 9, 1, true, false},
		{"never opened", "1 9 9\n", 9, 1, false, false},
		{"another count of lines", "path=a\n1 9 8\n", 9, 1, true, false},
		{"damaged ranges", "path=a\n1\u00a09 9\n1 9\n9 1 9\n1 9 9\x00\n\xff 9 9\n0 9 9\n", 9, 1, true, false},
		{"a tab between", "path=a\n1\t9\t9\n", 9, 10, true, true},
	} {
		r := lifeIntentRead([]byte(c.text))
		_, next, all := lifeIntentCover(r, c.total)
		if r.Open != c.open || next != c.next || all != c.all {
			t.Errorf("%s: open %v, next %d, whole %v", c.name, r.Open, next, all)
		}
	}
	x := tGateNew(t)
	name := lifeIntentName("s1", "", "f")
	lifeIntentArm(x.w, name, "f", false)
	x.w.FS.Append(x.state(lifeIntentDir)+"/"+name, []byte("1 5 9\n"), 0o644)
	lifeIntentArm(x.w, name, "f", true)
	data, _ := os.ReadFile(x.state(lifeIntentDir) + "/" + name)
	if string(data) != "path=f\n1 5 9\n" {
		t.Errorf("an open record was opened again: %q", data)
	}
}

// The log of a step the snapshot was not moved to (52).
func TestLifeEntryLog(t *testing.T) {
	position := func(v string) string {
		return "## Pipeline Position\n\n- **current_step_file:** `" + v + "`\n\n## Next\n"
	}
	for _, c := range []struct {
		name     string
		snapshot string
		declares bool
		edit     func(x *tGate, p *Payload) // of the second read
		want     string                     // what the row says of the snapshot; "" for no row
	}{
		{"moved", position("steps/story-dev.md"), true, nil, ""},
		{"not moved", position("plan.md"), true, nil, "current_step_file=plan.md"},
		{"no snapshot position", "text\n", true, nil, "current_step_file=<none>"},
		{"a snapshot that may not be read", "-", true, nil, "current_step_file=<unreadable>"},
		{"a step that does not declare itself", position("plan.md"), false, nil, ""},
		{"a teammate's read", position("plan.md"), true, func(x *tGate, p *Payload) { p.AgentID = "a" }, ""},
		{"another session's read", position("plan.md"), true, func(x *tGate, p *Payload) { p.SessionID = "s2" }, ""},
		{"a partial read", position("plan.md"), true, func(x *tGate, p *Payload) { p.ToolResponse = json.RawMessage(tJSON(tPart(1, 2, 9))) }, ""},
	} {
		x := tGateNew(t)
		text := tLines(5, 5)
		if c.declares {
			text += "run --set " + lifeEntryStepKey + " story-dev.md\n"
		}
		x.put(x.step, text)
		x.put(x.steps("review"), "a\n")
		x.put(x.snap, c.snapshot)
		if c.snapshot == "-" {
			os.Chmod(x.path(x.snap), 0)
		}
		x.got("story-dev")
		x.want(c.name+": remembered", x.has(lifeEntryPendingName) == c.declares)
		x.c.Advance(time.Minute)
		p := x.after(tObj{"file_path": x.steps("review"), "offset": 1}, tPart(1, 9, 9))
		if c.edit != nil {
			c.edit(x, &p)
		}
		lifeEntry(x.w, p)
		row, _ := os.ReadFile(x.state(lifeEntryLogName))
		want := ""
		if c.want != "" {
			want = "2030-01-02T03:05:05Z\ts1\tentered=story-dev.md\t" + c.want + "\tnext_read=review.md\n"
		}
		if string(row) != want {
			t.Errorf("%s: %q", c.name, row)
		}
	}
}

func TestLifeEntryStep(t *testing.T) {
	for path, want := range map[string]string{
		".claude/skills/ai-dlc/steps/a.md": "a", "/p/core/skills/ai-dlc-update/steps/b-1.md": "b-1", "skills/ai-dlc/steps/a/b.md": "",
		"skills/ai-dlc-x/steps/a.md": "", "skills/ai-dlc/steps/a.md\n": "", "skills/ai-dlc/steps/a.mdx": "", "skills/ai-dlc/steps/a\x00.md": "",
		"skills/ai-dlc/steps/\u00a0.md": "", "skills/ai-dlc/steps/a\t.md": "", "steps/a.md": "", "skills/ai-dlc/steps/\xff.md": "",
	} {
		if got := lifeEntryStep(path); got != want {
			t.Errorf("%q: %q", path, got)
		}
	}
	for step, want := range map[string]bool{"route": true, "ROUTE": true, "Gate-Validation": true, "handoff": true, "_x": true, "router": false, "x_": false} {
		if got := lifeEntryAside(step); got != want {
			t.Errorf("aside %s: %v", step, got)
		}
	}
}

// A Read the recovery asked for is one whichever name it was asked by: it leaves no gate and no handoff mark.
func TestLifeEntryMandatedByAnotherName(t *testing.T) {
	run := func(x *tGate, name, disk string) {
		x.put(x.steps(disk), tLines(9, 9))
		x.gate(tNonceA, "story-dev", "s1")
		x.fire(func(m *lifeMarker) { m.StepFile = x.steps(name) })
		x.read(x.snap, 1, 12)
		in := tObj{"file_path": x.steps(name), "offset": 1}
		x.call("Read", in)
		x.want("the Read ends the recovery", !x.has(".recover-fired") && x.has(lifeSatisfiedName))
		lifeEntry(x.w, x.after(in, tPart(1, 9, 9)))
		open, at, left := x.at()
		if open != tNonceA || at != "story-dev/s1" || left != "" || x.has(lifeSatisfiedName) {
			x.t.Errorf("%s: open %q, step %q, left %q, mark there %v", name, open, at, left, x.has(lifeSatisfiedName))
		}
		x.want("no handoff", !x.entered())
	}
	for _, disk := range []string{"review", "handoff"} {
		x := tGateNew(t)
		x.put(x.steps(disk), "")
		if err := os.Symlink(disk+".md", x.path(x.steps("link"))); err != nil {
			t.Fatal(err)
		}
		run(x, "link", disk)
	}
	// A mark whose path is gone still names the Read by the name both were asked for.
	gone := tGateNew(t)
	gone.put(gone.steps("review"), tLines(9, 9))
	if err := os.Symlink("review.md", gone.path(gone.steps("link"))); err != nil {
		t.Fatal(err)
	}
	gone.gate(tNonceA, "story-dev", "s1")
	gone.put(gone.state(lifeSatisfiedName), "step_file=gone/steps/link.md\n")
	lifeEntry(gone.w, gone.after(tObj{"file_path": gone.steps("link"), "offset": 1}, tPart(1, 9, 9)))
	stays, _, _ := gone.at()
	gone.want("a mark whose path is gone", stays == tNonceA && !gone.has(lifeSatisfiedName))
	x := tGateNew(t)
	x.put(x.steps("review"), "")
	if _, err := os.Stat(x.path(x.steps("Review"))); err != nil {
		t.Skip("this disk opens a name by its stored spelling alone")
	}
	run(x, "Review", "review")
	// The mark may hold the stored name and the Read another.
	x = tGateNew(t)
	x.put(x.steps("review"), tLines(9, 9))
	x.gate(tNonceA, "story-dev", "s1")
	x.put(x.state(lifeSatisfiedName), "step_file="+x.steps("review")+"\n")
	x.got("Review")
	open, _, _ := x.at()
	x.want("the gate stays", open == tNonceA)
}

// The step file asked for by another spelling of its name is the same step.
func TestLifeEntrySpelling(t *testing.T) {
	x := tGateNew(t)
	x.put(x.steps("handoff"), "a\n")
	other := strings.Replace(x.steps("handoff"), "handoff", "HANDOFF", 1)
	if _, err := os.Stat(x.path(other)); err != nil {
		t.Skip("this disk opens a name by its stored spelling alone")
	}
	lifeEntry(x.w, x.after(tObj{"file_path": other, "offset": 1}, tPart(1, 1, 1)))
	x.want("marked", x.entered())
}
