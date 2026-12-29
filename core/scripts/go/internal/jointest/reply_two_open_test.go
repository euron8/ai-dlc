package jointest

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/hooks"
	"ai-dlc/internal/record"
)

const timedOther = "DP-7-3"

// openBeside puts a second decision up, open beside the first.
func (x *timedWorld) openBeside(at, stated string) {
	x.assistant(at, "end_turn", map[string]any{"type": "text", "text": "DECISION PENDING \u2014 " + timedOther + " \u2014 proceeding on (Recommended) at " + stated +
		"Z unless you answer\n- A: " + x.opt + " (Recommended)\n- B: wait for the operator"})
	steerPut(x.t, x.pending(), []byte(x.entry()+"## E-2 "+timedAt(at)+" which way, again\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation; which way\n"+
		"**Veto window:** open \u2014 "+timedOther+"\n**Filed at step:** requirements.md\n**Proceeds at:** "+timedAt(stated)+"\n\n"), basetest.Start)
}

// typed is a message the operator types: the transcript holds it and the real hook records it.
func (x *timedWorld) typed(at, text string) {
	x.t.Helper()
	now, err := time.Parse(time.RFC3339, timedAt(at))
	if err != nil {
		x.t.Fatal(err)
	}
	x.ctl.SetNow(now)
	x.words(at, text)
	hooks.OperPause(x.w, hooks.Payload{Prompt: text, SessionID: "s-1"})
}

func (x *timedWorld) askOf(id, at, verb string) base.Result {
	x.t.Helper()
	x.ask(at, record.DecVerifyVerb) // writes the transcript and sets the time
	return base.Call(x.w, verb, id, "--dir", x.dir, "--release", "HOLD", "key")
}

// A reply that names no decision while two are open is found by the check of each of them, which prints its words and
// names the other. It releases neither, whatever its words, and no caller is given them as this decision's answer. One that names a decision is that one's alone, and the other's timer runs on.
func TestReplyWithTwoDecisionsOpen(t *testing.T) {
	const answered, unnamed, match = "TIMED-ANSWERED 2030-01-02T02:30:00Z", "TIMED-UNNAMED-REPLY 2030-01-02T02:30:00Z", "MATCH 2030-01-02T02:0"
	for _, c := range []struct {
		name, typed string
		two         bool
		line        map[string]string
	}{
		{"one open", "HOLD key", false, map[string]string{timedID: answered}},
		{"two open", "HOLD key", true, map[string]string{timedID: unnamed, timedOther: unnamed}},
		{"two open, a bare verb", "Delete", true, map[string]string{timedID: unnamed, timedOther: unnamed}},
		{"two open, the second named", timedOther + ": HOLD key", true, map[string]string{timedID: match, timedOther: answered}},
		{"two open, a third named", "DP-7-12 is fine", true, map[string]string{timedID: match, timedOther: match}},
	} {
		for _, verb := range []string{record.DecProceedVerb, record.DecVerifyVerb} {
			for id, line := range c.line {
				if verb == record.DecVerifyVerb && line == match {
					continue // verify needs the act, and proceed is it
				}
				x := newTimed(t)
				if c.two {
					x.openBeside("02:05", "02:40")
				}
				x.typed("02:30", c.typed)
				r := x.askOf(id, "03:05", verb)
				released := r.Exit == 0
				if !strings.HasPrefix(r.Values["line"], line) || released != (line == match) || (r.Values["outcome"] == record.DecAnswered) != (line == answered) {
					t.Errorf("%s, %s %s: exit %d %q %s", c.name, verb, id, r.Exit, r.Values["line"], r.PrintedErr)
				}
				if want := map[string]string{answered: c.typed}[line]; r.Values["reply"] != want {
					t.Errorf("%s, %s %s: the reply is %q", c.name, verb, id, r.Values["reply"])
				}
				if other := map[string]string{timedID: timedOther, timedOther: timedID}[id]; line == unnamed && (!strings.Contains(r.Values["line"], "Also open: "+other+". ") || !strings.Contains(string(r.Printed), "\nBODY "+c.typed+"\n")) {
					t.Errorf("%s, %s %s: it prints %s", c.name, verb, id, r.Printed)
				}
			}
		}
	}
}

// Words that name no decision never hide the reply that named this one, or that was typed while it was open alone. They
// are printed after it.
func TestReplyNamedStandsBesideUnnamed(t *testing.T) {
	for _, c := range []struct{ name, first, at, second, line, reply, later string }{
		{"named, then unnamed", timedID + ": do not", "02:30", "yes go ahead", "TIMED-ANSWERED 2030-01-02T02:20:00Z", timedID + ": do not", "yes go ahead"},
		{"unnamed, then named", "yes go ahead", "02:30", timedID + ": do not", "TIMED-ANSWERED 2030-01-02T02:30:00Z", timedID + ": do not", ""},
		{"alone, then unnamed", "do not", "02:03", "yes go ahead", "TIMED-ANSWERED 2030-01-02T02:03:00Z", "do not", "yes go ahead"},
	} {
		x := newTimed(t)
		if c.at == "02:03" {
			x.typed("02:03", c.first)
			x.openBeside("02:05", "02:40")
			x.typed("02:30", c.second)
		} else {
			x.openBeside("02:05", "02:40")
			x.typed("02:20", c.first)
			x.typed(c.at, c.second)
		}
		for _, verb := range []string{record.DecProceedVerb, record.DecVerifyVerb} {
			r := x.askOf(timedID, "03:05", verb)
			later := strings.Contains(string(r.Printed), "LATER-UNNAMED-REPLY 2030-01-02T02:30:00Z") && strings.Contains(string(r.Printed), "\nSAID "+c.later+"\n")
			if r.Exit != 1 || !strings.HasPrefix(r.Values["line"], c.line) || r.Values["reply"] != c.reply || later != (c.later != "") || c.later == "" && strings.Contains(string(r.Printed), "LATER-UNNAMED-REPLY") {
				t.Errorf("%s, %s: exit %d, reply %q\n%s", c.name, verb, r.Exit, r.Values["reply"], r.Printed)
			}
		}
	}
}

// The confirmation of a scope with more words, and without its decision's id, is such a reply too, for the scope decision and the
// other. With the id after it, it is the scope decision's answer, in the form that the scope check takes.
func TestReplyConfirmsScopeBesideAnother(t *testing.T) {
	x := newTimed(t)
	x.openBeside("02:05", "02:40")
	steerPut(t, x.pending(), []byte(strings.Replace(x.entry(), "**Filed at step:**", "- A: Confirm scope S7 cite-1 (Recommended)\n**Filed at step:**", 1)), basetest.Start)
	x.typed("02:30", "Confirm scope S7 without BL-5")
	for id, other := range map[string]string{timedID: timedOther, timedOther: timedID} {
		if r := x.askOf(id, "03:05", record.DecVerifyVerb); r.Values["outcome"] != record.DecRefused || r.Values["reply"] != "" || !strings.HasPrefix(r.Values["line"], "TIMED-UNNAMED-REPLY ") ||
			!strings.Contains(r.Values["line"], "Also open: "+other+".") || !strings.Contains(string(r.Printed), "\nBODY Confirm scope S7 without BL-5\n") {
			t.Errorf("%s: exit %d %s\n%s", id, r.Exit, r.Values["outcome"], r.Printed)
		}
	}
	x.typed("02:35", "Confirm scope S7 "+timedID)
	if r := x.askOf(timedID, "03:05", record.DecVerifyVerb); r.Values["outcome"] != record.DecAnswered || !checks.ScopeReplyConfirms(r.Values["reply"], "Confirm scope S7") {
		t.Errorf("with the id: exit %d %s\n%s", r.Exit, r.Values["outcome"], r.Printed)
	}
}

// A message that names no decision lends a later reply of the decision's own no reach back over an act that came too
// early, and hides none that came before the block was shown.
func TestReplyUnnamedBesideAnAct(t *testing.T) {
	const acted = "NOMATCH-ACTED-EARLY 2030-01-02T02:20:00Z"
	for _, c := range []struct {
		name       string
		seed       func(x *timedWorld)
		line, says string
	}{
		{"unnamed, act, own", func(x *timedWorld) {
			x.openBeside("02:05", "02:40")
			x.typed("02:10", "what is this about?")
			x.call("02:20", "a1", timedProceed+"; true")
			x.typed("02:30", timedID+"\nHOLD key")
		}, "TIMED-UNNAMED-REPLY 2030-01-02T02:10:00Z", "\nOWN-REPLY 2030-01-02T02:30:00Z -- (typed)\nSAID " + timedID + "\nSAID HOLD key\nACT-BEFORE-REPLY 2030-01-02T02:20:00Z a call that proceeds on " + timedID + " came before the reply of 2030-01-02T02:30:00Z:"},
		{"unnamed, act", func(x *timedWorld) {
			x.openBeside("02:05", "02:40")
			x.typed("02:10", "what is this about?")
			x.call("02:20", "a1", timedProceed+"; true")
		}, "TIMED-UNNAMED-REPLY 2030-01-02T02:10:00Z", "\nACT-AFTER-REPLY 2030-01-02T02:20:00Z a call"},
		{"unnamed, act, unnamed", func(x *timedWorld) {
			x.openBeside("02:05", "02:40")
			x.typed("02:10", "what is this about?")
			x.call("02:20", "a1", timedProceed+"; true")
			x.typed("02:30", "stop, undo it")
		}, "TIMED-UNNAMED-REPLY 2030-01-02T02:10:00Z", "\nOTHER-UNNAMED-REPLY 2030-01-02T02:30:00Z -- (typed)\nSAID stop, undo it\nACT-BEFORE-REPLY 2030-01-02T02:20:00Z a call that proceeds on " + timedID + " came before the reply of 2030-01-02T02:30:00Z:"},
		{"act, shown again, unnamed, an act in time", func(x *timedWorld) {
			x.call("02:05", "a1", timedProceed+"; true")
			x.block("02:15", "02:50")
			x.openBeside("02:20", "02:55")
			x.typed("02:30", "what is this about?")
			x.call("02:55", "a2", timedProceed)
		}, "TIMED-UNNAMED-REPLY 2030-01-02T02:30:00Z", "\nBODY what is this about?\nACT-BEFORE-REPLY 2030-01-02T02:05:00Z a call"},
		{"unnamed twice", func(x *timedWorld) {
			x.openBeside("02:05", "02:40")
			x.typed("02:10", "HOLD key")
			x.typed("02:20", "and the other one?")
		}, "TIMED-UNNAMED-REPLY 2030-01-02T02:20:00Z", "\nBODY and the other one?\nOTHER-UNNAMED-REPLY 2030-01-02T02:10:00Z -- (typed)\nSAID HOLD key\n"},
		{"act, unnamed", func(x *timedWorld) {
			x.openBeside("02:05", "02:40")
			x.call("02:20", "a1", timedProceed+"; true")
			x.typed("02:30", "yes")
		}, acted + " -- an act of this decision at 2030-01-02T02:20:00Z came before a message", "\nTIMED-UNNAMED-REPLY 2030-01-02T02:30:00Z"},
		{"own before the block, act, unnamed", func(x *timedWorld) {
			x.typed("01:50", "do not")
			x.openBeside("02:05", "02:40")
			x.call("02:20", "a1", timedProceed+"; true")
			x.typed("02:30", "yes")
		}, acted + " -- an act of this decision at 2030-01-02T02:20:00Z came before a message", "\nOWN-REPLY 2030-01-02T01:50:00Z -- (typed)\nSAID do not\n"},
		{"act, own, shown again, act, unnamed", func(x *timedWorld) {
			x.call("02:05", "a1", timedProceed+"; true")
			x.typed("02:10", "stop")
			x.block("02:15", "02:50")
			x.call("02:20", "a2", timedProceed+"; true")
			x.openBeside("02:25", "03:00")
			x.typed("02:30", "yes")
		}, "NOMATCH-ACTED-EARLY ", "\nOWN-REPLY 2030-01-02T02:10:00Z -- (typed)\nSAID stop\n"},
		{"act, own", func(x *timedWorld) {
			x.openBeside("02:05", "02:40")
			x.call("02:20", "a1", timedProceed+"; true")
			x.typed("02:30", timedID+": yes")
		}, acted + " -- an act of this decision at 2030-01-02T02:20:00Z came before the operator's reply", ""},
		{"own before the block, then unnamed", func(x *timedWorld) {
			x.typed("01:50", "do not")
			x.openBeside("02:05", "02:40")
			x.typed("02:30", "yes go ahead")
		}, "TIMED-UNNAMED-REPLY 2030-01-02T02:30:00Z", "\nOWN-REPLY 2030-01-02T01:50:00Z -- (typed)\nSAID do not\n"},
	} {
		x := newTimed(t)
		c.seed(x)
		r := x.askOf(timedID, "03:05", record.DecVerifyVerb)
		if r.Exit != 1 || r.Values["outcome"] != record.DecRefused || !strings.HasPrefix(r.Values["line"], c.line) || !strings.Contains(string(r.Printed), c.says) ||
			strings.Contains(string(r.Printed), strings.Replace(c.line, "TIMED-UNNAMED", "OTHER-UNNAMED", 1)) == strings.HasPrefix(c.line, "TIMED-UNNAMED") {
			t.Errorf("%s: exit %d %s\n%s", c.name, r.Exit, r.Values["outcome"], r.Printed)
		}
	}
}

// A reply of the decision's own to an earlier showing of its block is the answer before the stated time too, whatever was
// typed since that names no decision.
func TestReplyOwnToAnEarlierShowing(t *testing.T) {
	for _, own := range []bool{false, true} {
		x := newTimed(t)
		if own {
			x.typed("02:10", timedID+": stop")
		}
		x.block("02:15", "02:50")
		x.openBeside("02:20", "02:55")
		x.typed("02:22", "what is this?")
		line, reply := "TIMED-UNNAMED-REPLY 2030-01-02T02:22:00Z", ""
		if own {
			line, reply = "TIMED-ANSWERED 2030-01-02T02:10:00Z", timedID+": stop"
		}
		for _, at := range []string{"02:25", "03:05"} {
			r := x.askOf(timedID, at, record.DecVerifyVerb)
			if r.Exit != 1 || !strings.HasPrefix(r.Values["line"], line) || r.Values["reply"] != reply || strings.Contains(string(r.Printed), "LATER-UNNAMED-REPLY 2030-01-02T02:22:00Z") != own {
				t.Errorf("own %v, at %s: exit %d\n%s", own, at, r.Exit, r.Printed)
			}
		}
	}
}

// A message that names no decision and comes after the act refuses nothing and hides no reply of the decision's own. The
// check before an act that cannot be undone refuses on one, and does not call it the operator's answer.
func TestReplyUnnamedLateAndPreAct(t *testing.T) {
	x := newTimed(t)
	x.openBeside("02:05", "02:40")
	x.call("03:01", "p1", timedProceed)
	x.result("03:01:03", "p1", false)
	x.typed("03:04", "what is this?")
	if r := x.askOf(timedID, "03:10", record.DecVerifyVerb); r.Exit != 0 || !strings.Contains(string(r.Printed), "\nLATE-OPERATOR-RECORD 2030-01-02T03:04:00Z") {
		t.Errorf("after the act: exit %d\n%s", r.Exit, r.Printed)
	}
	x.typed("03:06", timedID+": stop, undo it")
	if r := x.askOf(timedID, "03:10", record.DecVerifyVerb); r.Exit != 1 || !strings.HasPrefix(r.Values["line"], "TIMED-LATE-ANSWER 2030-01-02T03:06:00Z") ||
		!strings.Contains(string(r.Printed), "\nBODY "+timedID+": stop, undo it\n") {
		t.Errorf("a reply of its own after that: exit %d\n%s", r.Exit, r.Printed)
	}

	for _, two := range []bool{false, true} {
		x = newTimed(t)
		x.lines, x.opt, x.more = x.lines[:1], timedAct+", cannot be undone", "**Irreversible act:** "+timedAct+"\n**Act performer:** lead\n"
		// pre-act reads this session's own transcript.
		home := t.TempDir()
		x.dir = filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root))
		x.ctl.SetEnv("HOME", home)
		x.ctl.SetEnv("CLAUDE_CODE_SESSION_ID", "s")
		x.block("02:00", "03:00")
		if two {
			x.openBeside("02:05", "02:40")
		}
		x.typed("01:50", "yes")
		x.ask("03:05", record.DecVerifyVerb)
		r := base.Call(x.w, record.DecPreActVerb, timedID, "--", timedAct)
		line, hint := "TIMED-ANSWERED 2030-01-02T01:50:00Z", strings.Contains(string(r.Printed), "act on those words, not on this decision")
		if two {
			line = "TIMED-UNNAMED-REPLY 2030-01-02T01:50:00Z"
		}
		if r.Exit != 1 || !strings.HasPrefix(r.Values["line"], line) || hint == two || strings.Contains(x.entry(), "**Act check:**") {
			t.Errorf("before the act, two open %v: exit %d\n%s%s", two, r.Exit, r.Printed, r.PrintedErr)
		}
	}
}

// A damaged entry whose fence the operator's own words closed can carry the line of a shared reply under what makes it the
// decision's own: its line, that line with a NUL in it, or the question of a captured answer. It stays the decision's own,
// before the act and after it, as it is without the pasted line.
func TestReplyOwnLineBesideAPastedOne(t *testing.T) {
	said := "\nBODY stop, undo it\n"
	for name, c := range map[string]struct {
		answer    bool
		own, says string
	}{
		"its line":     {false, "- Pending decision: " + timedID, said},
		"a NUL in it":  {false, "- Pending decision: \x00" + timedID, ""},
		"its question": {true, "- Question (lead-authored, NOT covered by the hash): " + timedID + " which way", said},
	} {
		for _, pasted := range []string{"", record.DecSharedTag + timedID + "\n```\n"} {
			for at, line := range map[string]string{"02:30": "TIMED-ANSWERED", "03:04": "TIMED-LATE-ANSWER"} {
				x := newTimed(t)
				if line == "TIMED-LATE-ANSWER" {
					x.call("03:01", "p1", timedProceed)
					x.result("03:01:03", "p1", false)
				}
				x.words(at, "stop, undo it")
				path := record.HistoryRequestsPath(x.w)
				if c.answer {
					path = record.HistoryAnswersPath(x.w)
				}
				steerPut(t, path, []byte("## "+timedAt(at)+" -- (typed)\n- Session: s-1\n"+c.own+"\n- Bytes: 9999\n- SHA256: x\n\n```text\nstop, undo it\n```\n"+pasted+"\n"), basetest.Start)
				r := x.askOf(timedID, "03:10", record.DecVerifyVerb)
				if r.Exit != 1 || !strings.HasPrefix(r.Values["line"], line+" "+timedAt(at)) || !strings.Contains(string(r.Printed), c.says) || strings.Contains(string(r.Printed), said) != (c.says != "") {
					t.Errorf("%s, %s, pasted %q: exit %d\n%s", name, at, pasted, r.Exit, r.Printed)
				}
			}
		}
	}
}
