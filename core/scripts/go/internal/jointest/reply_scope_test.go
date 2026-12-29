package jointest

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

const (
	scopeSaid    = "Confirm scope S7"
	scopeProceed = "scripts/ai-dlc/go/ai-dlc decision proceed " + timedID
	scopeVerify  = "scripts/ai-dlc/go/ai-dlc decision verify " + timedID
)

// newScoped is a sprint whose scope is put as a timed decision, with a second decision open beside it, up to the first gate.
func newScoped(t *testing.T) *timedWorld {
	ask := strings.Repeat("a", 64)
	x := newTimed(t)
	home := t.TempDir()
	x.dir = filepath.Join(home, ".claude", "projects", record.TranscriptSlug(x.w.Root))
	x.ctl.SetEnv("HOME", home)
	x.ctl.SetEnv("CLAUDE_CODE_SESSION_ID", "s")
	x.lines, x.opt = x.lines[:1], scopeSaid+" "+ask
	x.block("02:00", "03:00")
	x.openBeside("02:05", "02:40")
	x.edit("**Filed at step:**", "- A: "+x.opt+" (Recommended)\n- B: correct it\n**Filed at step:**")
	steerPut(t, record.SnapshotPath(x.w), []byte("## Routing\n- user_request_verbatim: x\n- sprint_id: 7\n- user_request_cite: "+ask+
		"\n- scope_confirmed: timed\n- scope_confirmed_cite: "+timedID+"\n- scope_deferred_items: none\n"), basetest.Start)
	return x
}

// edit changes the first place of a text in the escalation file.
func (x *timedWorld) edit(from, to string) {
	x.t.Helper()
	if !strings.Contains(x.entry(), from) {
		x.t.Fatalf("the entry holds no %q", from)
	}
	steerPut(x.t, x.pending(), []byte(strings.Replace(x.entry(), from, to, 1)), basetest.Start)
}

func (x *timedWorld) close(id string) {
	x.edit("**Veto window:** open \u2014 "+id, "**Veto window:** closed \u2014 "+id)
}

// checks is a call of the lead's on the decision, which finds an answer and so fails.
func (x *timedWorld) checks(at, command string) {
	x.call(at, "c"+at, command+" --release "+x.opt)
	x.result(at, "c"+at, true)
}

// answered is an answer that the operator picked to a question, as the capture hook records it.
func (x *timedWorld) answered(at, question, answer string) {
	x.t.Helper()
	path := record.HistoryAnswersPath(x.w)
	b, _ := x.w.FS.ReadFile(path)
	steerPut(x.t, path, append(b, record.DecHistFormat(record.DecHistEntry{Heading: timedAt(at) + " -- AskUserQuestion",
		Before: []string{"- Session: s-1", "- Question (lead-authored, NOT covered by the hash): " + question}, Body: answer})...), basetest.Start)
}

// spoilHistory changes the history of requests.
func (x *timedWorld) spoilHistory(from, to string) {
	x.t.Helper()
	path := record.HistoryRequestsPath(x.w)
	b, err := x.w.FS.ReadFile(path)
	if err != nil || !strings.Contains(string(b), from) {
		x.t.Fatalf("%v, no %q in\n%s", err, from, b)
	}
	steerPut(x.t, path, []byte(strings.Replace(string(b), from, to, 1)), basetest.Start)
}

// The scope check at a gate, after the operator typed the confirmation without the decision's id while another decision was
// open. It is taken where nobody can have meant anything else, and nothing the operator typed up to the lead's first check
// of it may take it back.
func TestReplyScopeByItsWords(t *testing.T) {
	const taken, unnamed = "released this scope (TIMED-ANSWERED 2030-01-02T02:30:00Z", "does not release this sprint's scope: TIMED-UNNAMED-REPLY 2030-01-02T"
	said := func(x *timedWorld) { x.typed("02:30", scopeSaid) }
	for _, c := range []struct {
		name string
		seed func(x *timedWorld)
		exit int
		says string
	}{
		{"alone", said, 0, taken},
		{"with the badge", func(x *timedWorld) { x.typed("02:30", scopeSaid+" (Recommended)\n") }, 0, taken},
		{"after a question", func(x *timedWorld) { x.typed("02:20", "what is this?"); said(x) }, 0, taken},
		{"then a question", func(x *timedWorld) { said(x); x.typed("02:35", "no, wait") }, 1, unnamed + "02:35:00Z"},
		{"a question in the same second", func(x *timedWorld) { said(x); x.typed("02:30", "no, wait") }, 1, unnamed + "02:30:00Z"},
		{"a question in the same second, before it", func(x *timedWorld) { x.typed("02:30", "no, wait"); said(x) }, 1, unnamed + "02:30:00Z"},
		{"then the other decision named", func(x *timedWorld) { said(x); x.typed("02:35", timedOther+": no") }, 0, taken},
		{"then the other named, itself closed", func(x *timedWorld) { said(x); x.close(timedOther); x.typed("02:35", timedOther+": no") }, 0, taken},
		{"then taken back by its id", func(x *timedWorld) { said(x); x.typed("02:35", timedID+": no") }, 1, "something other than '" + scopeSaid + "'"},
		{"then a mistyped id", func(x *timedWorld) { said(x); x.typed("02:35", "no, stop DP-7-12") }, 1, unnamed + "02:30:00Z"},
		{"then a mistyped id, the other closed", func(x *timedWorld) { said(x); x.close(timedOther); x.typed("02:35", "no, stop DP-7-12") }, 1, unnamed + "02:35:00Z"},
		{"then a captured answer", func(x *timedWorld) { said(x); x.answered("02:35", "Is the scope of sprint 7 right?", "No, drop BL-5") }, 1, unnamed + "02:30:00Z"},
		{"a captured answer before it", func(x *timedWorld) {
			x.answered("02:20", "Is the scope of sprint 7 right?", "No, drop BL-5")
			said(x)
		}, 0, taken},
		{"then a captured answer, its question names the other", func(x *timedWorld) {
			said(x)
			x.answered("02:35", "Beside "+timedOther+", is the scope of sprint 7 right?", "No, drop BL-5")
		}, 1, unnamed + "02:30:00Z"},
		{"in its second, a captured answer to its own question that names the other", func(x *timedWorld) {
			said(x)
			x.answered("02:30", timedID+": is the scope right?", "No, do "+timedOther+" first")
		}, 1, ""},
		{"then a captured answer that names the other", func(x *timedWorld) { said(x); x.answered("02:35", "Which?", timedOther+": the first") }, 0, taken},
		{"checked, then a captured answer", func(x *timedWorld) {
			said(x)
			x.checks("02:31", scopeProceed)
			x.answered("02:35", "Is the scope of sprint 7 right?", "No, drop BL-5")
		}, 0, "not recorded for this decision: 1, the first at 2030-01-02T02:35:00Z: No, drop BL-5"},
		{"checked and closed, then its id named", func(x *timedWorld) {
			said(x)
			x.checks("02:31", scopeProceed)
			x.close(timedID)
			x.typed("02:35", "go on")
			x.typed("02:36", timedID+": no, drop BL-5")
			x.typed("02:37", "go on")
		}, 0, "not recorded for this decision: 3, the first at 2030-01-02T02:35:00Z: go on; the last that names " + timedID + " at 2030-01-02T02:36:00Z: " + timedID + ": no, drop BL-5"},
		{"then the session resumed", func(x *timedWorld) { said(x); x.typed("02:35", "/ai-dlc resume") }, 0, taken},
		{"checked and closed, then words", func(x *timedWorld) {
			said(x)
			x.checks("02:31", scopeProceed)
			x.close(timedID)
			x.typed("02:35", "no, wait")
			x.typed("02:36", "go on")
		}, 0, "Said after it was checked, and not recorded for this decision: 2, the first at 2030-01-02T02:35:00Z: no, wait"},
		{"checked by verify and closed, then words", func(x *timedWorld) {
			said(x)
			x.checks("02:31", scopeVerify)
			x.close(timedID)
			x.typed("02:35", "no, wait")
		}, 0, "not recorded for this decision: 1, the first at 2030-01-02T02:35:00Z: no, wait"},
		{"checked, still open, then words", func(x *timedWorld) {
			said(x)
			x.checks("02:31", scopeProceed)
			x.typed("02:35", "no, wait")
		}, 1, unnamed + "02:35:00Z"},
		{"closed, then words, then checked", func(x *timedWorld) {
			said(x)
			x.close(timedID)
			x.typed("02:35", "no, wait")
			x.checks("02:36", scopeProceed)
		}, 1, unnamed + "02:30:00Z"},
		{"closed, then words in the second of the check", func(x *timedWorld) {
			said(x)
			x.close(timedID)
			x.checks("02:35", scopeProceed)
			x.typed("02:35", "no, wait")
		}, 1, unnamed + "02:30:00Z"},
		{"closed, then words, never checked", func(x *timedWorld) {
			said(x)
			x.close(timedID)
			x.typed("02:35", "no, wait")
		}, 1, unnamed + "02:30:00Z"},
		{"only checked before it", func(x *timedWorld) {
			x.checks("02:25", scopeProceed)
			said(x)
			x.close(timedID)
			x.typed("02:35", "no, wait")
		}, 1, unnamed + "02:30:00Z"},
		{"a NUL in the other's line", func(x *timedWorld) { said(x); x.spoilHistory(record.DecSharedTag, record.DecSharedTag+"\x00") }, 1, unnamed + "02:30:00Z"},
		{"a NUL in the tag", func(x *timedWorld) { said(x); x.spoilHistory("its scope", "its\x00 scope") }, 1, unnamed + "02:30:00Z"},
		{"a NUL before the id", func(x *timedWorld) { said(x); x.spoilHistory(record.DecScopeTag, record.DecScopeTag+"\x00") }, 1, unnamed + "02:30:00Z"},
		{"a NUL in the line of a later question", func(x *timedWorld) {
			said(x)
			x.typed("02:35", "no, wait")
			x.spoilHistory("none named: "+timedID, "none named: \x00"+timedID)
		}, 1, unnamed},
		{"the others' lines gone", func(x *timedWorld) { said(x); x.spoilHistory(record.DecSharedTag+timedOther+"\n", "") }, 1, unnamed + "02:30:00Z"},
		{"a line pasted under its own", func(x *timedWorld) {
			said(x)
			x.spoilHistory(scopeSaid+"\n```\n", scopeSaid+"\n```\n"+record.DecSharedTag+timedID+"\n")
		}, 1, unnamed + "02:30:00Z"},
		{"other words under its lines", func(x *timedWorld) { said(x); x.spoilHistory(scopeSaid+"\n```", "Confirm scope S8\n```") }, 1, unnamed + "02:30:00Z"},
	} {
		x := newScoped(t)
		c.seed(x)
		x.ask("03:05", record.DecVerifyVerb) // writes the transcript and sets the time
		r := checks.Scope(x.w, nil)
		if r.Exit != c.exit || !strings.Contains(x.ctl.Stdout()+x.ctl.Stderr(), c.says) {
			t.Errorf("%s: exit %d, want %d and %q\n%s%s", c.name, r.Exit, c.exit, c.says, x.ctl.Stdout(), x.ctl.Stderr())
		}
	}
	// The other decision is told of the message as before, and it is not its answer.
	x := newScoped(t)
	said(x)
	if r := x.askOf(timedOther, "03:05", record.DecVerifyVerb); r.Values["outcome"] != record.DecRefused || !strings.HasPrefix(r.Values["line"], "TIMED-UNNAMED-REPLY ") ||
		!strings.Contains(r.Values["line"], "Also open: "+timedID+".") || !strings.Contains(string(r.Printed), "\nBODY "+scopeSaid+"\n") {
		t.Errorf("the other: exit %d\n%s", r.Exit, r.Printed)
	}
}

// Words that name only decisions other than the one open hold it and are not its answer, whether the one they name is
// closed or there is none. The timer does not release it on them, and a reply of its own is its answer beside them.
func TestReplyNamesAnotherThanTheOneOpen(t *testing.T) {
	const unnamed, answered = "TIMED-UNNAMED-REPLY 2030-01-02T02:30:00Z", "TIMED-ANSWERED 2030-01-02T02:"
	for _, c := range []struct{ name, first, second, line, reply, says string }{
		{"a closed one", "", "yes, DP-6-9", unnamed, "", "\nBODY yes, DP-6-9\n"},
		{"none there is, in small letters", "", "no, stop dp-7-12", unnamed, "", "\nBODY no, stop dp-7-12\n"},
		{"the open one", "", "yes, " + timedID, answered + "30", "yes, " + timedID, ""},
		{"both", "", "as DP-6-9, " + timedID + " too", answered + "30", "as DP-6-9, " + timedID + " too", ""},
		{"none", "", "yes", answered + "30", "yes", ""},
		{"a closed one, then the open one", "yes, DP-6-9", timedID + ": yes", answered + "30", timedID + ": yes", ""},
		{"a closed one, after its own", "HOLD key", "yes, DP-6-9", answered + "20", "HOLD key", "\nLATER-UNNAMED-REPLY 2030-01-02T02:30:00Z -- (typed)\nSAID yes, DP-6-9\n"},
	} {
		for _, at := range []string{"02:40", "03:05"} {
			for _, verb := range []string{record.DecProceedVerb, record.DecVerifyVerb} {
				x := newTimed(t)
				steerPut(t, x.pending(), []byte(x.entry()+"## E-0 "+timedAt("01:00")+" old\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation; old\n**Veto window:** closed \u2014 DP-6-9\n**Proceeded:** "+timedAt("01:30")+"\n\n"), basetest.Start)
				if c.first != "" {
					x.typed("02:20", c.first)
				}
				x.typed("02:30", c.second)
				if verb == record.DecVerifyVerb && at == "03:05" {
					x.call("03:01", "p1", timedProceed)
					x.result("03:01:03", "p1", false)
				}
				r := x.askOf(timedID, at, verb)
				if at == "02:40" && c.line == unnamed && strings.Contains(r.Values["line"], "several decisions") {
					t.Errorf("%s: it says that several were open: %s", c.name, r.Values["line"])
				}
				if r.Exit != 1 || !strings.HasPrefix(r.Values["line"], c.line) || r.Values["reply"] != c.reply || (r.Values["outcome"] == record.DecAnswered) != (c.reply != "") || !strings.Contains(string(r.Printed), c.says) ||
					strings.Contains(r.Values["line"], "A reply that names this one is taken as its answer.") != (c.line == unnamed) {
					t.Errorf("%s, %s at %s: exit %d %q, reply %q\n%s", c.name, verb, at, r.Exit, r.Values["outcome"], r.Values["reply"], r.Printed)
				}
			}
		}
	}
	// A reply that names it is taken after such words also where the lead's call came between the two.
	for _, act := range []string{"02:35", "03:01"} {
		for _, verb := range []string{record.DecProceedVerb, record.DecVerifyVerb} {
			x := newTimed(t)
			x.typed("02:30", "yes, DP-6-9")
			x.call(act, "a1", timedProceed+"; echo $?")
			x.result(act+":01", "a1", false)
			x.typed("03:02", timedID+": do not")
			if r := x.askOf(timedID, "03:05", verb); r.Values["outcome"] != record.DecAnswered || r.Values["reply"] != timedID+": do not" {
				t.Errorf("an act at %s between, %s: exit %d\n%s", act, verb, r.Exit, r.Printed)
			}
		}
	}
	// After an act whose entry does not say so, such words refuse, as before: no other line would show them.
	x := newTimed(t)
	x.call("03:01", "p1", timedProceed)
	x.result("03:01:03", "p1", false)
	x.typed("03:04", "no, undo DP-6-9")
	if r := x.askOf(timedID, "03:10", record.DecVerifyVerb); r.Exit != 1 || !strings.HasPrefix(r.Values["line"], "TIMED-LATE-ANSWER 2030-01-02T03:04:00Z") {
		t.Errorf("after the act: exit %d\n%s", r.Exit, r.Printed)
	}
}
