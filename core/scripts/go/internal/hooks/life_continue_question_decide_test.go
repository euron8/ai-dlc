package hooks

import (
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

func lifeParsed(t *testing.T, lines ...lifeM) []lifeRec {
	t.Helper()
	recs := lifeRecs([]byte(lifeLines(t, lines...)))
	return recs
}

func lifeRefused(sec int, id, text string) lifeM {
	return lifeM{"type": "user", "timestamp": lifeAt(sec), "message": lifeM{"role": "user", "content": []any{lifeM{"type": "tool_result", "tool_use_id": id, "is_error": true, "content": text}}}}
}

func TestLifeQuestionInProse(t *testing.T) {
	open := record.DecEntriesParse("a", []byte(lifeEntryText("##", "DP-1-1", "2030-01-02T04:00Z")))
	noTime := record.DecEntriesParse("a", []byte(lifeEntryText("##", "DP-1-1", "")))
	closed := record.DecEntriesParse("a", []byte(lifeEntryText("##", "DP-1-1", "2030-01-02T04:00Z", "**Proceeded:** x")))
	const veto = "Text\nDECISION PENDING \u2014 DP-1-1 \u2014 proceeding on (Recommended) unless you veto\n- A (Recommended)\n- B, or not?"
	const timed = "DECISION PENDING \u2014 DP-1-1 \u2014 proceeding on (Recommended) at 04:00Z unless you answer\n1. A (Recommended)\n2. B?\n"
	ask := lifeUse(-5, "q1", lifeAskTool, lifeM{})
	side := lifeSay(-1, "Shall I?")
	side["isSidechain"] = true
	for _, c := range []struct {
		name    string
		lines   []lifeM
		pending []record.DecEntry
		waiting bool
		want    bool
	}{
		{"question", []lifeM{lifeUser(-9, "go"), lifeSay(-1, "Done.\nShall I go on?\n \n")}, nil, false, true},
		{"no question", []lifeM{lifeUser(-9, "go"), lifeSay(-1, "Shall I?\nDone.")}, nil, false, false},
		{"no text", []lifeM{lifeUser(-9, "go?")}, nil, false, false},
		{"put with the tool", []lifeM{lifeUser(-9, "go"), ask, lifeSay(-1, "Which?")}, nil, false, false},
		{"tool in the turn before", []lifeM{ask, lifeUser(-4, "go"), lifeSay(-1, "Which?")}, nil, false, true},
		{"tool before a message typed meanwhile", []lifeM{ask, lifeQueuedWords(-4, "human", "go"), lifeSay(-1, "Which?")}, nil, false, true},
		{"tool before another session's message", []lifeM{ask, lifeQueuedWords(-4, "peer", "go"), lifeSay(-1, "Which?")}, nil, false, false},
		{"an answer opens no turn", []lifeM{lifeUser(-9, "go"), ask, lifeRes(-4, "q1", nil), lifeSay(-1, "Which?")}, nil, false, false},
		{"tool refused", []lifeM{lifeUser(-9, "go"), ask, lifeRefused(-4, "q1", "denied"), lifeSay(-1, "Which?")}, nil, false, true},
		{"turned down by the operator", []lifeM{lifeUser(-9, "go"), ask, lifeRefused(-4, "q1", "The user doesn't want to proceed with this tool use. x"), lifeSay(-1, "Which?")}, nil, false, false},
		{"a subagent's question", []lifeM{lifeUser(-9, "go"), lifeSay(-2, "Done."), side}, nil, false, false},
		{"text of spaces only is not the last", []lifeM{lifeUser(-9, "go"), lifeSay(-2, "Which?"), lifeSay(-1, " \u00a0\t")}, nil, false, true},

		{"open veto block", []lifeM{lifeSay(-1, veto)}, open, false, false},
		{"veto block, no entry", []lifeM{lifeSay(-1, veto)}, nil, false, true},
		{"veto block, closed entry", []lifeM{lifeSay(-1, veto)}, closed, false, true},
		{"veto block, two entries", []lifeM{lifeSay(-1, veto)}, append(append([]record.DecEntry{}, open...), open...), false, true},
		{"a question after the block", []lifeM{lifeSay(-1, veto+"\nOr what?")}, open, false, true},
		{"another decision's block", []lifeM{lifeSay(-1, strings.ReplaceAll(veto, "DP-1-1", "DP-1-12"))}, open, false, true},
		{"timed block, waiting", []lifeM{lifeSay(-1, timed)}, open, true, false},
		{"timed block, nothing waits", []lifeM{lifeSay(-1, timed)}, open, false, true},
		{"timed block, no time in the entry", []lifeM{lifeSay(-1, timed)}, noTime, true, true},
		{"veto block needs no time", []lifeM{lifeSay(-1, veto)}, noTime, false, false},
	} {
		if got := lifeQuestionInProse(lifeLastTurn(lifeParsed(t, c.lines...)), c.pending, c.waiting); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestLifeNamesAction(t *testing.T) {
	for text, want := range map[string]bool{
		"": false, "Paused.": false, "Operator action: run x": true, " \tOperator action: x\n\n": true, "Operator action: x\nPaused.": false,
		"The Operator action: x": false, "x\n/ai-dlc resume": true, "x\n----": true, "x\n---": false, "x\n```": true,
		"Which?\nPaused.": true, "Which?\n\nPaused.": false, "DECISION PENDING \u2014 DP-1-1 x\n- a": true, "DECISION PENDING - DP-1-1": false,
		"\xff\x00": false, "\u00a0Operator action: x": true,
	} {
		if got := lifeNamesAction(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestLifeRaisedPause(t *testing.T) {
	const name = "the.flag"
	touch := func(sec int, command string) []lifeM {
		return []lifeM{lifeUse(sec, "t1", "Bash", lifeM{"command": command}), lifeRes(sec+1, "t1", nil)}
	}
	paused := append(touch(-20, "touch out/"+name), lifeSay(-1, "Paused."))
	base := func(t *testing.T, lines []lifeM) lifeRaisedFacts {
		recs := lifeParsed(t, lines...)
		return lifeRaisedFacts{Kind: lifeKindLead, Turn: recs, Work: recs, PauseName: name, LatestPause: time.Unix(lifeT0-19, 0), LatestKnown: true}
	}
	untimed := func(which ...int) []lifeM {
		lines := append(touch(-20, "touch "+name), lifeSay(-1, "Paused."))
		for _, i := range which {
			delete(lines[i], "timestamp")
		}
		return lines
	}
	at := func(sec int64) func(f *lifeRaisedFacts) {
		return func(f *lifeRaisedFacts) { f.LatestPause = time.Unix(lifeT0+sec, 0) }
	}
	bg := lifeUse(-15, "w1", "Bash", lifeM{"command": "x", "run_in_background": true})
	for _, c := range []struct {
		name  string
		lines []lifeM
		set   func(f *lifeRaisedFacts)
		want  bool
	}{
		{"raised and silent", paused, nil, true},
		{"the result has no time, paused as the call began", untimed(1), at(-20), true},
		{"the result has no time, paused a second after the call", untimed(1), at(-19), true},
		{"the result has no time, paused later", untimed(1), at(-10), true},
		{"the result has a time, paused before it", paused, at(-20), true},
		{"the result has a time, paused as it came", paused, at(-19), true},
		{"the result has a time, paused after it", paused, at(-18), false},
		{"the call has no time", untimed(0), nil, true},
		{"the call has no time, operator paused later", untimed(0), at(-10), false},
		{"neither has a time", untimed(0, 1), nil, true},
		{"neither has a time, latest pause not known", untimed(0, 1), func(f *lifeRaisedFacts) { f.LatestKnown = false }, true},
		{"forced turn", paused, func(f *lifeRaisedFacts) { f.HeldOnce = true }, false},
		{"session unknown", paused, func(f *lifeRaisedFacts) { f.Kind = lifeKindUnknown }, false},
		{"waiting", paused, func(f *lifeRaisedFacts) { f.Waiting = true }, false},
		{"job", paused, func(f *lifeRaisedFacts) { f.JobLive = true }, false},
		{"handoff with its resume block", paused, func(f *lifeRaisedFacts) { f.ResumeRead = true }, false},
		{"latest pause not known, no time", paused, func(f *lifeRaisedFacts) { f.LatestKnown, f.LatestPause = false, time.Time{} }, true},
		{"latest pause not known, a time after the lead's", paused, func(f *lifeRaisedFacts) { f.LatestKnown, f.LatestPause = false, time.Unix(lifeT0, 0) }, true},
		{"latest pause not known, a time before the lead's", paused, func(f *lifeRaisedFacts) { f.LatestKnown, f.LatestPause = false, time.Unix(1, 0) }, true},
		{"operator paused later", paused, func(f *lifeRaisedFacts) { f.LatestPause = time.Unix(lifeT0-18, 0) }, false},
		{"operator paused in the same second", paused, func(f *lifeRaisedFacts) { f.LatestPause = time.Unix(lifeT0-19, 999) }, true},
		{"operator paused in the turn, before the lead", append([]lifeM{lifeSay(-60, "x")}, paused...), func(f *lifeRaisedFacts) { f.LatestPause = time.Unix(lifeT0-30, 0) }, true},
		{"operator paused before the turn", append([]lifeM{lifeSay(-60, "x")}, paused...), func(f *lifeRaisedFacts) { f.LatestPause = time.Unix(lifeT0-90, 0) }, true},
		{"action named", append(touch(-20, "touch "+name), lifeSay(-1, "Operator action: x")), nil, false},
		{"asked", append(touch(-20, "touch "+name), lifeUse(-2, "q", lifeAskTool, nil), lifeSay(-1, "Paused.")), nil, false},
		{"flag only read", append(touch(-20, "ls "+name+"; cat "+name+"; [ -f "+name+" ]"), lifeSay(-1, "Paused.")), nil, false},
		{"removed", append(touch(-20, "rm -f '"+name+"'"), lifeSay(-1, "x")), nil, true},
		{"written to", append(touch(-20, "echo x >> a/"+name), lifeSay(-1, "x")), nil, true},
		{"another file", append(touch(-20, "touch x; echo > y; cat "+name), lifeSay(-1, "x")), nil, false},
		{"by the handoff's blocked verb", append(touch(-20, shcmdProgram+" "+state.SessionHandoffBlockedVerb), lifeSay(-1, "x")), nil, true},
		{"by the handoff's finish verb", append(touch(-20, shcmdProgram+" "+state.SessionHandoffFinishVerb+" --unpublished offline"), lifeSay(-1, "x")), nil, true},
		{"by its old name", append(touch(-20, "bash s/"+shcmdOldHandoffRun+" finish"), lifeSay(-1, "x")), nil, true},
		{"another of its steps", append(touch(-20, "bash s/"+shcmdOldHandoffRun+" commit"), lifeSay(-1, "x")), nil, false},
		{"with the Write tool", []lifeM{lifeUse(-9, "t1", "Write", lifeM{"file_path": "/a/" + name}), lifeRes(-8, "t1", nil), lifeSay(-1, "x")}, nil, true},
		{"the call failed", []lifeM{lifeUse(-9, "t1", "Write", lifeM{"file_path": "/a/" + name}), lifeRefused(-8, "t1", "no"), lifeSay(-1, "x")}, nil, true},
		{"the line failed after the touch", []lifeM{lifeUse(-9, "t1", "Bash", lifeM{"command": "touch a/" + name + " && git push"}), lifeRefused(-8, "t1", "no"), lifeSay(-1, "Paused.")}, at(-20), true},
		{"it failed, the operator paused later", []lifeM{lifeUse(-9, "t1", "Bash", lifeM{"command": "touch a/" + name + " && git push"}), lifeRefused(-8, "t1", "no"), lifeSay(-1, "Paused.")}, at(-7), false},
		{"no result yet", []lifeM{lifeUse(-9, "t1", "Bash", lifeM{"command": "touch a/" + name}), lifeSay(-1, "Paused.")}, at(-5), true},
		{"it went on in the background, the operator paused later", []lifeM{lifeUse(-20, "t1", "Bash", lifeM{"command": "touch a/" + name}), lifeRes(-19, "t1", lifeM{"backgroundTaskId": "b1"}), lifeSay(-1, "Paused.")}, at(-5), true},
		{"one ended, one has no result yet", append(touch(-20, "touch a/"+name), lifeUse(-9, "t2", "Bash", lifeM{"command": "touch a/" + name}), lifeSay(-1, "Paused.")), at(-5), true},
		{"both outputs written to it", append(touch(-20, "x &> a/"+name), lifeSay(-1, "x")), nil, true},
		{"both outputs added to it", append(touch(-20, "x &>> a/"+name), lifeSay(-1, "x")), nil, true},
		{"its errors written to it", append(touch(-20, "x 2> 'a/"+name+"'"), lifeSay(-1, "x")), nil, true},
		{"through another program", append(touch(-20, "sudo nice touch a/"+name), lifeSay(-1, "x")), nil, true},
		{"by a list handed on", append(touch(-20, "echo a | xargs rm a/"+name), lifeSay(-1, "x")), nil, true},
		{"a program whose name ends so", append(touch(-20, "retouch a/"+name), lifeSay(-1, "x")), nil, false},
		{"background command runs", append([]lifeM{bg}, paused...), nil, false},
		{"it reported", append([]lifeM{bg}, paused...), func(f *lifeRaisedFacts) { f.Notified = map[string]bool{"w1": true} }, true},
		{"it never started", append([]lifeM{bg, lifeRefused(-14, "w1", "no")}, paused...), nil, true},
		{"monitor runs", append([]lifeM{lifeUse(-15, "w1", "Monitor", nil)}, paused...), nil, false},
	} {
		f := base(t, c.lines)
		if c.set != nil {
			c.set(&f)
		}
		if got := lifeRaisedStep(f); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
