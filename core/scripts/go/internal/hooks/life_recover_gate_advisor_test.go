package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Transcript lines.

func tJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func tTurn(message string, blocks ...tObj) string {
	return tJSON(tObj{"type": "assistant", "message": tObj{"id": message, "role": "assistant", "model": "claude-opus-5", "content": blocks}})
}

func tUse(id, name string, input tObj) tObj {
	return tObj{"type": "tool_use", "id": id, "name": name, "input": input}
}

func tDigestResult(id string, start, lines, total any) string {
	return tJSON(tObj{"type": "user", "message": tObj{"role": "user", "content": []tObj{{"type": "tool_result", "tool_use_id": id}}},
		"toolUseResult": tObj{"type": "text", "file": tObj{"filePath": tDigest, "startLine": start, "numLines": lines, "totalLines": total}}})
}

const tDigest = "/p/.claude/skills/ai-dlc/" + lifeDigestName

var (
	tBoundary  = `{"type":"system","subtype":"compact_boundary"}`
	tGrant     = `{"type":"attachment","attachment":{"type":"advisor_tool"}}`
	tWithdraw  = `{"type":"attachment","attachment":{"type":"advisor_tool","toolChange":"remove"}}`
	tListed    = `{"type":"attachment","attachment":{"type":"deferred_tools_delta","addedNames":["` + record.AdvisorConsultTool + `"]}}`
	tDigestAsk = tTurn("m0", tUse("d1", "Read", tObj{"file_path": tDigest, "offset": 1}))
	tDigestGot = tDigestResult("d1", 1, 6, 6)
	tAttempt   = tTurn("m1", tObj{"type": "server_tool_use", "id": "v1", "name": "advisor"})
	tConsult   = tTurn("m1", tUse("c1", record.AdvisorConsultTool, tObj{}))
	tGone      = `{"type":"assistant","message":{"content":[{"type":"advisor_tool_result","content":{"error_code":"unavailable"}}]}}`
	tOwn       = tTurn("m9", tUse("tu-1", "Agent", tObj{}))
)

// tStage is a project in the advisor stage, with these transcript lines.
func tStage(t *testing.T, lines ...string) *tGate {
	t.Helper()
	x := tGateNew(t)
	x.put(x.tr, strings.Join(lines, "\n")+"\n")
	x.owe(lifeOwed{Session: "s1"})
	return x
}

func (x *tGate) owe(o lifeOwed) {
	x.t.Helper()
	x.put(x.state(lifeOwedName), string(lifeOwedRender(o)))
}

func (x *tGate) owed() lifeOwed {
	data, _ := os.ReadFile(x.state(lifeOwedName))
	return lifeOwedParse(data)
}

func (x *tGate) second(tool string, input any) Answer {
	x.t.Helper()
	return lifeGateSecond(x.w, x.payload(evPre, tool, input))
}

// What the transcript says is owed (38).
func TestLifeGateDuty(t *testing.T) {
	refused := strings.Replace(tDigestGot, `"tool_use_id":"d1"`, `"is_error":true,"tool_use_id":"d1"`, 1)
	for _, c := range []struct {
		name  string
		lines []string
		want  lifeGateDuty
	}{
		{"nothing read", []string{tGrant}, lifeDutyNone},
		{"no advisor", []string{tDigestAsk, tDigestGot}, lifeDutyNoTool},
		{"the digest and no call", []string{tGrant, tBoundary, tDigestAsk, tDigestGot}, lifeDutyAdvisor},
		{"the call after it", []string{tGrant, tBoundary, tDigestAsk, tDigestGot, tAttempt}, lifeDutyDone},
		{"the call before it", []string{tGrant, tAttempt, tBoundary, tDigestAsk, tDigestGot}, lifeDutyAdvisor},
		{"a consult by a granted lead", []string{tGrant, tDigestAsk, tDigestGot, tConsult}, lifeDutyAdvisor},
		{"a consult by a lead that holds it", []string{tListed, tDigestAsk, tDigestGot, tConsult}, lifeDutyDone},
		{"a consult owed", []string{tListed, tDigestAsk, tDigestGot}, lifeDutyAdvisor},
		{"withdrawn", []string{tGrant, tDigestAsk, tDigestGot, tWithdraw}, lifeDutyNoTool},
		{"unavailable", []string{tGrant, tGone, tDigestAsk, tDigestGot}, lifeDutyNone},
		{"the digest before the compaction", []string{tGrant, tDigestAsk, tDigestGot, tBoundary}, lifeDutyNone},
		{"the result of a read before the compaction", []string{tGrant, tDigestAsk, tBoundary, tDigestGot}, lifeDutyNone},
		{"asked and refused", []string{tGrant, tDigestAsk, refused}, lifeDutyDigest},
		{"asked and refused, and the call", []string{tGrant, tDigestAsk, refused, tAttempt}, lifeDutyDigest},
		{"a part", []string{tGrant, tDigestAsk, tDigestResult("d1", 1, 4, 6)}, lifeDutyDigest},
		{"all but an empty last line", []string{tGrant, tDigestAsk, tDigestResult("d1", 1, 5, 6)}, lifeDutyAdvisor},
		{"not from the start", []string{tGrant, tDigestAsk, tDigestResult("d1", 2, 5, 6)}, lifeDutyDigest},
		{"a digest path with a line end", []string{tGrant, strings.Replace(tDigestAsk, lifeDigestName, lifeDigestName+`\n`, 1)}, lifeDutyDigest},
		{"a count that is no number", []string{tGrant, tDigestAsk, tDigestResult("d1", "1", 6, 6)}, lifeDutyDigest},
		{"a result of no read", []string{tGrant, tDigestAsk, tDigestResult("", 1, 6, 6)}, lifeDutyDigest},
		{"another file's result", []string{tGrant, tDigestAsk, strings.Replace(tDigestGot, lifeDigestName, "x.md", 1)}, lifeDutyDigest},
		{"a damaged line between", []string{tGrant, tDigestAsk, tDigestGot, `{"type":"assist`, "\xff\x00", tAttempt}, lifeDutyDone},
		{"a repeated earlier call", []string{tGrant, tAttempt, tDigestAsk, tDigestGot, strings.Replace(tAttempt, `"type":"assistant"`, `"type":"api-request-blob"`, 1)}, lifeDutyAdvisor},
	} {
		lines, _ := record.TranscriptParse([]byte(strings.Join(c.lines, "\n")), record.TranscriptOptions{})
		if got := lifeGateScanOf(lines, "tu-1").duty(); got != c.want {
			t.Errorf("%s: %d", c.name, got)
		}
	}
	// Two parts that came the wrong way round cover the digest; the call must follow the read that completed it.
	lines, _ := record.TranscriptParse([]byte(strings.Join([]string{tGrant, tTurn("m", tUse("a", "Read", tObj{"file_path": tDigest})),
		tTurn("m", tUse("b", "Read", tObj{"file_path": tDigest})), tDigestResult("b", 4, 3, 6), tDigestResult("a", 1, 3, 6), tTurn("a b\n", tUse("tu-1", "Bash", tObj{}))}, "\n")), record.TranscriptOptions{})
	s := lifeGateScanOf(lines, "tu-1")
	if s.Digest != 2 || s.Tried != 3 || !s.Seen || s.Message != "ab" || s.Total != 6 {
		t.Errorf("two parts: %+v", s)
	}
	if lifeGateScanOf(lines, "").Seen {
		t.Error("a call with no id was seen")
	}
}

// Which calls are held (38). The command lines are text and are not run.
func TestLifeGateHolds(t *testing.T) {
	gate, snap, entry := "scripts/"+shcmdOldGateRun, shcmdOldSnapUpdate, "scripts/"+shcmdEntry
	for _, c := range []struct {
		command string
		want    bool
	}{
		{gate + " close", true}, {gate + " --nonce x arms", true}, {gate + " status", false}, {gate, false},
		{"bash " + gate + " close", true}, {"X=1 env " + gate + " close", true}, {"timeout 60 " + gate + " close", true},
		{"time " + gate + " close", true}, {"nohup " + gate + " close &", true},
		{entry + " " + shcmdGateClose, true}, {entry + " " + shcmdGateArms + " --x", true}, {entry + " gate list", false},
		{entry + " " + record.SnapshotUpdateVerb + " --set a b", true}, {entry + " " + record.SnapshotUpdateVerb + " --help", false},
		{snap + " --set a b", true}, {snap, true}, {snap + " -h", false}, {snap + " --set a -h", true},
		{"ls; " + gate + " close", true}, {"ls && x=$(" + gate + " close)", true}, {"`" + gate + " close`", true},
		{"bash -c '" + gate + " close'", true}, {`bash -lc "cd x; ` + gate + ` close"`, true}, {"flock f -c '" + gate + " close'", true},
		{"eval '" + gate + " close'", true}, {"eval " + gate + " close", true}, {"trap '" + gate + " close' EXIT", true},
		{"bash <<< '" + gate + " close'", true}, {"cat <<< '" + gate + " close'", false},
		{"bash <<'E'\nx=1; " + gate + " close\nE", true}, {"bash <<E\neval '" + gate + " close'\nE", true},
		{"echo '" + gate + " close' | bash", true}, {"echo '" + gate + " close' | cat", false},
		{"xargs -n 1 " + gate + " close", true}, {"find . -name x -exec " + gate + " close \\;", true}, {"watch -n 5 '" + gate + " close'", true},
		{"ssh -p 22 host " + gate + " close", true},
		{"timeout 60 xargs " + gate + " close", true}, {"timeout 60 eval '" + gate + " close'", true}, {"nohup ssh host " + gate + " close", true},
		{"echo " + gate + " close", false}, {"grep " + snap + " f", false}, {"find . -name " + snap, false}, {"xargs grep " + snap, false},
		{"git commit -m 'run " + gate + " close'", false}, {"scripts/x" + shcmdOldGateRun + " close", false},
		{gate + "\u00a0close", false}, {gate + "\tclose", true}, {gate + "\nclose", false}, {gate + " clo\u017fe", false}, {gate + " clo\x00se", true}, {"\u00e9=1 " + gate + " close", true},
		{"\xff; " + gate + " close", true}, {"", false}, {"''", false}, {`echo "`, false},
	} {
		if got := lifeGateHolds("Bash", c.command); got != c.want {
			t.Errorf("%q: %v", c.command, got)
		}
	}
	for tool, want := range map[string]bool{"Agent": true, "Task": true, "TaskCreate": true, "Write": true, "Edit": true, "MultiEdit": true,
		"NotebookEdit": true, "Read": false, "SendMessage": false, "agent": false, record.AdvisorConsultTool: false} {
		if got := lifeGateHolds(tool, ""); got != want {
			t.Errorf("%s: %v", tool, got)
		}
	}
	// Nested past what is read: a text that names a held command is held.
	deep := gate + " close"
	for range 12 {
		deep = "eval " + strings.ReplaceAll(tJSON(deep), "$", "")
	}
	if !lifeGateHolds("Bash", deep) || lifeGateHolds("Bash", strings.ReplaceAll(deep, "gate", "date")) {
		t.Error("texts nested past the bound")
	}
}

// A verb is held when, and only when, a script it replaces is held, whatever its arguments are.
func TestLifeGateHoldsVerbsAsTheirScripts(t *testing.T) {
	seen := map[bool]int{}
	for _, tail := range []string{" 7.1 close", " 7.1 arms", " x"} {
		scripts := map[string]bool{} // by verb: one of its scripts is held
		for _, r := range base.ReplacedAll() {
			if strings.HasPrefix(r.Verb, shcmdEntry+" ") {
				scripts[r.Verb] = scripts[r.Verb] || lifeGateHolds("Bash", "bash "+r.Old+" "+r.Form+tail)
			}
		}
		for verb, script := range scripts {
			got := lifeGateHolds("Bash", "x/"+verb+tail)
			if seen[script]++; got != script {
				t.Errorf("%s%s is held: %v; a script it replaces: %v", verb, tail, got, script)
			}
		}
	}
	if seen[true] < 3 || seen[false] < 10 {
		t.Errorf("verbs held and not held: %v", seen)
	}
}

// The first phase refuses what it can see, counts a message once and stands down after three (38).
func TestLifeGateAdvisorCounts(t *testing.T) {
	x := tStage(t, tGrant, tBoundary, tDigestAsk, tDigestGot, tOwn)
	agent := func() Answer { return x.call("Agent", tObj{"prompt": "x"}) }
	x.want("no other tool is held", x.ls().Deny == "" && x.call("Read", tObj{"file_path": "a"}).Deny == "" && x.owed().Denies == 0)
	a := agent()
	if !strings.Contains(a.Deny, "message 1 of 3") || !strings.Contains(a.Deny, "You hold the built-in") {
		t.Fatalf("the first refusal: %q", a.Deny)
	}
	x.want("the same message counts once", strings.Contains(agent().Deny, "message 1 of 3") && x.owed().Denies == 1)
	for i, m := range []string{"mb", "mc", "md"} {
		x.put(x.tr, strings.Join([]string{tGrant, tDigestAsk, tDigestGot, tTurn(m, tUse("tu-1", "Agent", tObj{}))}, "\n"))
		a := agent()
		if want := fmt.Sprintf("message %d of 3", i+2); i < 2 && !strings.Contains(a.Deny, want) || i == 2 && a.Deny != "" {
			t.Errorf("message %s: %q", m, a.Deny)
		}
	}
	x.want("the stage is over", !x.has(lifeOwedName))
	// A message with no id counts each time.
	x = tStage(t, tListed, tDigestAsk, tDigestGot, tTurn("", tUse("tu-1", "Agent", tObj{})))
	x.want("a lead that consults is told so", strings.Contains(agent().Deny, "call "+record.AdvisorConsultTool+" in a message"))
	x.want("and counted twice", strings.Contains(agent().Deny, "message 2 of 3"))
}

func TestLifeGateAdvisorStandsDown(t *testing.T) {
	due := []string{tGrant, tDigestAsk, tDigestGot, tOwn}
	for _, c := range []struct {
		name  string
		lines []string
		edit  func(x *tGate, p *Payload)
		held  bool
		stays bool
		tells string
	}{
		{"due", due, nil, true, true, ""},
		{"a teammate", due, func(x *tGate, p *Payload) { p.AgentID = "a" }, false, true, ""},
		{"another session", due, func(x *tGate, p *Payload) { p.SessionID = "s2" }, false, false, ""},
		{"called", append(due[:3:3], tAttempt, tOwn), nil, false, false, ""},
		{"no advisor", due[1:], nil, false, false, ""},
		{"unavailable", append([]string{tGone}, due...), nil, false, true, ""},
		{"no digest read", []string{tGrant, tOwn}, nil, false, true, ""},
		{"no transcript named", due, func(x *tGate, p *Payload) { p.TranscriptPath = "" }, false, true, ""},
		{"no transcript there", due, func(x *tGate, p *Payload) { os.Remove(x.tr) }, false, true, "the transcript cannot be read"},
		{"a transcript that may not be read", due, func(x *tGate, p *Payload) { os.Chmod(x.tr, 0) }, false, true, "the transcript cannot be read"},
		{"a state file that may not be read", due, func(x *tGate, p *Payload) { os.Chmod(x.state(lifeOwedName), 0) }, true, true, ""},
		{"a count that cannot be kept", due, func(x *tGate, p *Payload) { x.w.FS = tFailFS{x.w.FS, lifeOwedName} }, true, true, "could not be written"},
		{"the session with a NUL in its id", due, func(x *tGate, p *Payload) { p.SessionID = "s1\x00" }, true, true, ""},
		{"a state file with a NUL in the id", due, func(x *tGate, p *Payload) { x.put(x.state(lifeOwedName), "session_id=s\x001\n") }, true, true, ""},
		{"its line not there yet", due[:3], nil, false, true, ""},
		{"no id", due[:3], func(x *tGate, p *Payload) { p.ToolUseID = "" }, false, true, ""},
	} {
		x := tStage(t, c.lines...)
		p := x.payload(evPre, "Agent", tObj{})
		if c.edit != nil {
			c.edit(x, &p)
		}
		a := lifeGateFirst(x.w, p)
		if (a.Deny != "") != c.held || x.has(lifeOwedName) != c.stays {
			t.Errorf("%s: deny %q, state there %v", c.name, a.Deny, x.has(lifeOwedName))
		}
		if got := x.c.Stderr(); (got == "") != (c.tells == "") || !strings.Contains(got, c.tells) {
			t.Errorf("%s: said %q", c.name, got)
		}
		x.want(c.name+": no wait mark in the first phase", !x.has(".gate-pending"))
	}
}

// A count that cannot be kept refuses at the count it would have been, and the advisor call ends it.
func TestLifeGateAdvisorCountNotKept(t *testing.T) {
	x := tStage(t, tGrant, tDigestAsk, tDigestGot, tOwn)
	x.owe(lifeOwed{Session: "s1", Denies: 1, Message: "m5"})
	x.w.FS = tFailFS{x.w.FS, lifeOwedName}
	for range 2 {
		a := x.call("Agent", tObj{})
		x.want("refused at the second count", strings.Contains(a.Deny, "message 2 of 3") && x.owed().Denies == 1)
	}
	x.want("with a warning that says only that", strings.Contains(x.c.Stderr(), "could not be written") && !strings.Contains(x.c.Stderr(), "not enforced"))
	x.put(x.tr, strings.Join([]string{tGrant, tDigestAsk, tDigestGot, tAttempt, tOwn}, "\n"))
	x.want("the advisor call clears it", x.call("Agent", tObj{}).Deny == "" && !x.has(lifeOwedName))
}

// The refusal over a digest that is not covered names its next chunk.
func TestLifeGateDigestRefusal(t *testing.T) {
	x := tStage(t)
	digest := "core/skills/ai-dlc/" + lifeDigestName
	lines := func(got ...string) {
		x.put(x.tr, strings.Join(append(append([]string{tGrant, tTurn("m0", tUse("d1", "Read", tObj{"file_path": x.path(digest)}))}, got...), tOwn), "\n"))
	}
	lines()
	if path, offset, limit := tNamed(t, x.call("Write", tObj{}).Deny); path != x.path(digest) || offset != 1 || limit != 6 {
		t.Errorf("nothing delivered: %s %d %d", path, offset, limit)
	}
	x.put(digest, tLines(600, 60))
	lines(tDigestResult("d1", 1, 100, 601))
	deny := x.call("Write", tObj{}).Deny
	if _, offset, limit := tNamed(t, deny); offset != 101 || limit < 200 || limit > 290 || !strings.Contains(deny, "cover lines 1-100 of 601") {
		t.Errorf("a part delivered: %s", deny)
	}
	os.Remove(x.path(digest))
	if _, offset, limit := tNamed(t, x.call("Write", tObj{}).Deny); offset != 101 || limit != 501 {
		t.Errorf("a digest that is gone: %d %d", offset, limit)
	}
}

// The wait (38, 39).
func TestLifeGateWait(t *testing.T) {
	due := []string{tGrant, tDigestAsk, tDigestGot}
	type sight struct{ slept time.Duration }
	run := func(x *tGate, deadline time.Duration, tick func(gone time.Duration)) (Answer, *sight) {
		s, sleep := &sight{}, x.w.Sleep
		x.w.Sleep = func(d time.Duration) {
			sleep(d)
			if d > 0 {
				s.slept += d
				if tick != nil {
					tick(s.slept)
				}
			}
		}
		defer func() { x.w.Sleep = sleep }()
		p := x.payload(evPre, "Agent", tObj{})
		p.Deadline = x.w.Now().Add(deadline)
		return lifeGateSecond(x.w, p), s
	}
	marks := func(x *tGate) int { n, _ := x.w.FS.ReadDir(record.PendingDir(x.w)); return len(n) }
	other := func(x *tGate, gate, id string) {
		if _, err := record.PendingMark(x.w, gate, "s1", id); err != nil {
			x.t.Fatal(err)
		}
	}

	x := tStage(t, due...)
	a, s := run(x, time.Hour, func(time.Duration) { x.want("the mark stands while it waits", marks(x) == 1) })
	x.want("alone it ends at 15 s and lets the call through", a.Deny == "" && s.slept == 15*time.Second && marks(x) == 0)
	x.want("and says which bound", strings.Contains(x.c.Stderr(), "did not land within the 15s safety net (no other gate call"))
	x.want("one expiry is on record", x.owed() == lifeOwed{Session: "s1", Expired: 1})
	run(x, time.Hour, nil)
	x.want("the second ends the stage", !x.has(lifeOwedName) && strings.Contains(x.c.Stderr(), "for the second time"))

	x = tStage(t, due...)
	other(x, "recover", "tu-2")
	a, s = run(x, time.Hour, nil)
	x.want("beside another call it is 300 s", a.Deny == "" && s.slept == 300*time.Second && strings.Contains(x.c.Stderr(), "the 300s safety net ("+x.tr))
	x.want("the other mark is not taken away", marks(x) == 1)

	x = tStage(t, due...)
	other(x, "advisor", "tu-1")
	_, s = run(x, time.Hour, nil)
	x.want("the same call's mark in another gate is no other call", s.slept == 15*time.Second)

	x = tStage(t, due...)
	other(x, "recover", "tu-2")
	_, s = run(x, 100*time.Second, nil)
	x.want("it ends before the deadline", s.slept == 85*time.Second && strings.Contains(x.c.Stderr(), "the 85s safety net"))
	_, s = run(tStage(t, due...), 5*time.Second, nil)
	x.want("no time left is no wait", s.slept == 0)

	for net, want := range map[string]time.Duration{"7": 7 * time.Second, "0": 15 * time.Second, "-1": 15 * time.Second, "400": 15 * time.Second, "7s": 15 * time.Second, "7\u00a0": 15 * time.Second} {
		x = tStage(t, due...)
		x.c.SetEnv(lifeGateNetEnv, net)
		if _, s = run(x, time.Hour, nil); s.slept != want {
			t.Errorf("bound %q: %v", net, s.slept)
		}
	}

	land := func(lines ...string) func(time.Duration) {
		return func(gone time.Duration) {
			if gone == 3*time.Second {
				x.w.FS.Append(x.tr, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
			}
		}
	}
	x = tStage(t, due...)
	a, s = run(x, time.Hour, land(tOwn))
	x.want("the line lands and the call is refused", strings.Contains(a.Deny, "message 1 of 3") && s.slept == 3*time.Second && marks(x) == 0 && x.c.Stderr() == "")
	x = tStage(t, due...)
	a, _ = run(x, time.Hour, land(tAttempt, tOwn))
	x.want("an advisor call in the same message clears it", a.Deny == "" && !x.has(lifeOwedName))
	x = tStage(t, due...)
	a, _ = run(x, time.Hour, land(tWithdraw, tOwn))
	x.want("so does a withdrawn grant", a.Deny == "" && !x.has(lifeOwedName))
	x = tStage(t, due...)
	a, _ = run(x, time.Hour, func(gone time.Duration) {
		if gone == 3*time.Second {
			x.owe(lifeOwed{Session: "s1", Denies: 3, Message: "m9"})
			land(tOwn)(gone)
		}
	})
	x.want("another call of the message counted it", strings.Contains(a.Deny, "message 3 of 3") && x.owed().Denies == 3)
	x = tStage(t, due...)
	a, _ = run(x, time.Hour, func(gone time.Duration) {
		if gone == 3*time.Second {
			os.Remove(x.state(lifeOwedName))
			land(tOwn)(gone)
		}
	})
	x.want("a stage that ended meanwhile refuses nothing", a.Deny == "" && !x.has(lifeOwedName))

	// A recovery whose reads are owed is the first phase's.
	x = tStage(t, due...)
	x.fire(nil)
	_, s = run(x, time.Hour, nil)
	x.want("no wait while the reads are owed", s.slept == 0)
}

func TestLifeOwedParse(t *testing.T) {
	whole := lifeOwed{Session: "s", Denies: 2, Message: "m", Expired: 1}
	if got := lifeOwedParse(lifeOwedRender(whole)); got != whole {
		t.Errorf("read back as %+v", got)
	}
	for text, want := range map[string]lifeOwed{
		"":                         {},
		"denies=1\ndenies=3":       {Denies: 1},
		"denies=2\u00a0\nexpired=": {},
		"session_id=a\xff\x00b\ndenies=\t1\ndenied_msg=x y": {Session: "a\xff\x00b", Message: "x y"},
	} {
		if got := lifeOwedParse([]byte(text)); got != want {
			t.Errorf("%q: %+v", text, got)
		}
	}
	if got := lifeOwedParse(lifeOwedRender(lifeOwed{Session: "a\ndenies=9"})); got.Denies != 0 {
		t.Errorf("a line end in a value adds a key: %+v", got)
	}
}
