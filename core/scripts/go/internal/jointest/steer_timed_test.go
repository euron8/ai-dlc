package jointest

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// timedWorld runs the decision verbs over the real steering check, on a transcript and an escalation entry that grow as
// the case goes. Times are HH:MM or HH:MM:SS of one day.
type timedWorld struct {
	t     *testing.T
	w     base.World
	ctl   *basetest.Control
	dir   string
	lines []map[string]any
	hist  string
	spoil func(at string) string // damages the time of the Proceeded line, once every time has been moved
	opt   string                 // the option that is recommended
	more  string                 // lines of the entry that belong to an act that cannot be undone
}

const timedID = "DP-7-1"

func timedAt(s string) string {
	if len(s) == 5 {
		s += ":00"
	}
	return "2030-01-02T" + s + "Z"
}

func newTimed(t *testing.T) *timedWorld {
	t.Helper()
	w, ctl := basetest.World(t)
	ctl.SetEnv("TZ", "UTC")
	p, err := record.StatefileOriginPath(w)
	if err != nil {
		t.Fatal(err)
	}
	steerPut(t, p, steerDeclaration(t), basetest.Start)
	x := &timedWorld{t: t, w: w, ctl: ctl, dir: filepath.Join(t.TempDir(), record.TranscriptSlug(w.Root)), opt: "HOLD key"}
	x.words("01:00", "good morning to you all")
	x.block("02:00", "03:00")
	return x
}

func (x *timedWorld) pending() string { return record.DecPendingPaths(x.w)[0] }

func (x *timedWorld) entry() string {
	b, err := x.w.FS.ReadFile(x.pending())
	if err != nil {
		x.t.Fatal(err)
	}
	return string(b)
}

func (x *timedWorld) assistant(at, stop string, block map[string]any) {
	x.lines = append(x.lines, map[string]any{"type": "assistant", "timestamp": timedAt(at), "entrypoint": "cli",
		"message": map[string]any{"id": "m" + at, "role": "assistant", "stop_reason": stop, "content": []map[string]any{block}}})
}

// block puts the decision up at a time, and gives its entry the time it states.
func (x *timedWorld) block(at, stated string) {
	x.assistant(at, "end_turn", map[string]any{"type": "text", "text": "DECISION PENDING \u2014 " + timedID + " \u2014 proceeding on (Recommended) at " + stated +
		"Z unless you answer\n- A: " + x.opt + " " + steer.DecisionRecommended + "\n- B: wait for the operator"})
	steerPut(x.t, x.pending(), []byte("# Pending\n\n## E-1 "+timedAt("02:00")+" which way\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation; which way\n"+
		"**Veto window:** open \u2014 "+timedID+"\n**Filed at step:** requirements.md\n**Proceeds at:** "+timedAt(stated)+"\n"+x.more+"\n"), basetest.Start)
}

func (x *timedWorld) call(at, id, command string) {
	x.assistant(at, "tool_use", map[string]any{"type": "tool_use", "id": id, "name": "Bash", "input": map[string]any{"command": command}})
}

func (x *timedWorld) result(at, id string, failed bool) {
	x.lines = append(x.lines, map[string]any{"type": "user", "timestamp": timedAt(at), "message": map[string]any{"role": "user",
		"content": []map[string]any{{"type": "tool_result", "tool_use_id": id, "is_error": failed, "content": "x"}}}})
}

func (x *timedWorld) words(at, text string) {
	x.lines = append(x.lines, map[string]any{"type": "user", "timestamp": timedAt(at), "message": map[string]any{"role": "user", "content": text}})
}

// reply is words the capture hook tagged to a decision.
func (x *timedWorld) reply(at, id, text string) {
	x.words(at, id+": "+text)
	x.hist += record.DecHistFormat(record.DecHistEntry{Heading: timedAt(at) + " -- (none)", Before: []string{"- Session: s-1"}, After: []string{"- Pending decision: " + id}, Body: text})
	steerPut(x.t, record.HistoryRequestsPath(x.w), []byte(x.hist), basetest.Start)
}

// recorded is a reply that the history holds and the transcript does not.
func (x *timedWorld) recorded(at, id, text string) {
	x.reply(at, id, text)
	x.lines = x.lines[:len(x.lines)-1]
}

// beside is a proceed that went well at 03:01 with a refused one beside it, and then the block put up again.
func (x *timedWorld) beside(sibling bool) {
	x.call("03:01", "p1", timedProceed)
	x.call("03:01:01", "p1b", timedProceed)
	x.want("the first proceed", x.ask("03:01:02", record.DecProceedVerb), 0, timedMatch)
	x.result("03:01:03", "p1", !sibling)
	x.result("03:01:04", "p1b", true)
	entry := x.entry()
	x.block("03:10", "03:40")
	steerPut(x.t, x.pending(), []byte(strings.Replace(entry, "**Proceeds at:** "+timedAt("03:00"), "**Proceeds at:** "+timedAt("03:40"), 1)), basetest.Start)
}

// spoiled is a text with the time of its Proceeded line damaged.
func (x *timedWorld) spoiled(b []byte) []byte {
	const line = "**Proceeded:** "
	i := bytes.Index(b, []byte(line))
	if x.spoil == nil || i < 0 {
		return b
	}
	from := i + len(line)
	to := from + len("2030-01-02T03:01:02Z")
	return slices.Concat(b[:from], []byte(x.spoil(string(b[from:to]))), b[to:])
}

// ask runs a verb at a time.
func (x *timedWorld) ask(at, verb string, rel ...string) base.Result {
	x.t.Helper()
	now, err := time.Parse(time.RFC3339, timedAt(at))
	if err != nil {
		x.t.Fatal(err)
	}
	x.ctl.SetNow(now)
	steerPut(x.t, filepath.Join(x.dir, "s.jsonl"), steerLines(x.t, x.lines...), basetest.Start)
	if rel == nil {
		rel = []string{"--release", "HOLD", "key"}
	}
	return base.Call(x.w, verb, append([]string{timedID, "--dir", x.dir}, rel...)...)
}

func (x *timedWorld) want(label string, r base.Result, exit int, line string) {
	x.t.Helper()
	if r.Exit != exit || !strings.HasPrefix(r.Values["line"], line) {
		x.t.Errorf("%s: exit %d %q, want %d %q\n%s", label, r.Exit, r.Values["line"], exit, line, r.PrintedErr)
	}
}

const (
	timedProceed = "scripts/ai-dlc/go/ai-dlc decision proceed " + timedID + " --release HOLD key"
	timedMatch   = "MATCH 2030-01-02T02:00:00Z 2030-01-02T03:00:00Z "
	// The line after a reply that came later than an act of the decision.
	timedActFirst = "ACT-BEFORE-REPLY 2030-01-02T02:20:00Z a call that proceeds on " + timedID + " came before this reply: where something was done on it that the reply does not want, undo it\n"
)

// A reply typed to the decision releases it at once, before the stated time too. An act of the lead's that came before
// the reply is not hidden by it.
func TestTimedReplyInsideTheWindow(t *testing.T) {
	const early, acted = steer.TimedEarly + " 2030-01-02T02:00:00Z", steer.TimedActedEarly + " 2030-01-02T02:20:00Z"
	for _, c := range []struct {
		label          string
		seed           func(x *timedWorld)
		inside, passed string // what the first line opens with, at 02:40 and at 03:05
		reply          string
		after          string // what follows the reply
	}{
		{"the reply alone", func(x *timedWorld) { x.reply("02:30", timedID, "HOLD key") }, "TIMED-ANSWERED 2030-01-02T02:30:00Z", "TIMED-ANSWERED 2030-01-02T02:30:00Z", "HOLD key", ""},
		{"no reply", func(x *timedWorld) {}, early, timedMatch, "", ""},
		{"a message tagged to nothing", func(x *timedWorld) { x.words("02:30", "hmm, wait a moment") }, early, steer.TimedOperatorSpoke, "", ""},
		{"a reply to another decision", func(x *timedWorld) { x.reply("02:30", "DP-7-12", "HOLD key") }, early, timedMatch, "", ""},
		{"an act alone", func(x *timedWorld) { x.call("02:20", "a1", timedProceed+"; true") }, early, acted, "", ""},
		{"the reply, then the act", func(x *timedWorld) { x.reply("02:10", timedID, "wait"); x.call("02:20", "a1", timedProceed+"; true") },
			"TIMED-ANSWERED 2030-01-02T02:10:00Z", "TIMED-ANSWERED 2030-01-02T02:10:00Z", "wait", ""},
		{"the act, then the reply", func(x *timedWorld) { x.call("02:20", "a1", timedProceed+"; true"); x.reply("02:30", timedID, "wait") },
			early + " -- an act of this decision at 2030-01-02T02:20:00Z came before the operator's reply (2030-01-02T02:30:00Z -- (none))",
			acted + " -- an act of this decision at 2030-01-02T02:20:00Z came before the operator's reply (2030-01-02T02:30:00Z -- (none))", "", ""},
		{"a reply on each side of the act", func(x *timedWorld) {
			x.reply("02:10", timedID, "wait")
			x.call("02:20", "a1", timedProceed+"; true")
			x.reply("02:30", timedID, "stop")
		}, "TIMED-ANSWERED 2030-01-02T02:30:00Z", "TIMED-ANSWERED 2030-01-02T02:30:00Z", "stop", timedActFirst},
		{"an act that failed, then the reply", func(x *timedWorld) {
			x.call("02:20", "a1", timedProceed)
			x.result("02:21", "a1", true)
			x.reply("02:30", timedID, "wait")
		}, "TIMED-ANSWERED 2030-01-02T02:30:00Z", "TIMED-ANSWERED 2030-01-02T02:30:00Z", "wait", ""},
	} {
		x := newTimed(t)
		c.seed(x)
		before := x.entry()
		for _, at := range []struct{ now, want string }{{"02:40", c.inside}, {"03:05", c.passed}} {
			for _, verb := range []string{record.DecVerifyVerb, record.DecProceedVerb} {
				want, exit := at.want, 1
				if want == timedMatch {
					if verb == record.DecProceedVerb {
						continue // it releases: TestTimedProceedAgain
					}
					want = "TIMED-NOT-PROCEEDED"
				}
				r := x.ask(at.now, verb)
				x.want(c.label+", "+verb+" at "+at.now, r, exit, want)
				if c.reply != "" && !strings.HasSuffix(string(r.Printed), "\nBODY "+c.reply+"\n"+c.after) {
					t.Errorf("%s, %s at %s: printed\n%s", c.label, verb, at.now, r.Printed)
				}
				if got := r.Values["before"]; (got == "2030-01-02T02:20:00Z") != (c.after != "") || got != "" && c.after == "" {
					t.Errorf("%s, %s at %s: the act before the reply is %q", c.label, verb, at.now, got)
				}
				if r.Values["reply"] != c.reply || (c.reply != "") != (r.Values["outcome"] == record.DecAnswered) {
					t.Errorf("%s, %s at %s: outcome %q reply %q", c.label, verb, at.now, r.Values["outcome"], r.Values["reply"])
				}
			}
		}
		if x.entry() != before {
			t.Errorf("%s: the entry was written to", c.label)
		}
	}
}

// Whichever question finds the reply, the newest is given and the line names the call before it.
func TestTimedNewestReplyEverywhere(t *testing.T) {
	line := strings.Replace(timedActFirst, "02:20:00", "03:01:00", 1)
	for _, c := range []struct {
		label, verb string
		seed        func(x *timedWorld)
	}{
		{"a first reply that only the history holds", record.DecVerifyVerb, func(x *timedWorld) {
			x.recorded("02:30", timedID, "wait")
			x.call("03:01", "p1", timedProceed)
			x.recorded("03:04", timedID, "stop")
		}},
		{"a reply after a call that wrote nothing", record.DecProceedVerb, func(x *timedWorld) {
			x.call("03:01", "p1", timedProceed+"; true")
			x.reply("03:04", timedID, "stop")
		}},
		{"the same reply, only in the history", record.DecProceedVerb, func(x *timedWorld) {
			x.call("03:01", "p1", timedProceed+"; true")
			x.recorded("03:04", timedID, "stop")
		}},
	} {
		x := newTimed(t)
		c.seed(x)
		want := "TIMED-ANSWERED 2030-01-02T03:04:00Z -- (none)\nBODY stop\n" + line
		if got := string(x.ask("03:06", c.verb).Printed); got != want {
			t.Errorf("%s: %q, want %q", c.label, got, want)
		}
		if got := x.shell(strings.TrimPrefix(c.verb, "decision "), "20:00").out; got != want {
			t.Errorf("%s, shell: %q, want %q", c.label, got, want)
		}
	}
}

// Verify with no --release hears a reply before any record names the decision, and never releases.
func TestTimedVerifyWithNoRelease(t *testing.T) {
	none := []string{}
	x := newTimed(t)
	x.want("open, no reply", x.ask("02:40", record.DecVerifyVerb, none...), 1, steer.TimedEarly)
	x.reply("02:30", timedID, "yes, waive it")
	r := x.ask("02:40", record.DecVerifyVerb, none...)
	x.want("open, a reply", r, 1, "TIMED-ANSWERED 2030-01-02T02:30:00Z")
	if r.Values["reply"] != "yes, waive it" {
		t.Errorf("the reply reads %q", r.Values["reply"])
	}
	x = newTimed(t)
	x.call("03:01", "p1", timedProceed)
	x.want("the proceed", x.ask("03:01:02", record.DecProceedVerb), 0, timedMatch)
	x.result("03:01:05", "p1", false)
	if r := x.ask("03:05", record.DecVerifyVerb, none...); r.Exit != 2 || r.Values["outcome"] == record.DecReleased || !strings.Contains(string(r.PrintedErr), "no reply tagged to "+timedID+" is recorded") || len(r.Printed) != 0 {
		t.Errorf("released, no reply: exit %d %v\n%s%s", r.Exit, r.Values, r.Printed, r.PrintedErr)
	}
	x.want("released, with its --release", x.ask("03:05", record.DecVerifyVerb), 0, timedMatch)
	x.words("03:10", "hmm, no, stop that")
	if r := x.ask("03:20", record.DecVerifyVerb, none...); r.Exit != 2 || string(r.Printed) != "LATE-OPERATOR-RECORD 2030-01-02T03:10:00Z\n" {
		t.Errorf("released, then words that name no decision: exit %d %q", r.Exit, r.Printed)
	}

	// The record that the decision is for: not marked yet, when its --release form binds nothing, and marked each way.
	for _, c := range []struct{ status, literal, line string }{
		{"HARD_BLOCK", "WAIVE E-2 blocked", ""},
		{"RESOLVED", "RESOLVE E-2 blocked", "**Timed decision:** " + timedID + "\n"},
		{"OVERRIDDEN", "WAIVE E-2 blocked", "**Timed decision:** " + timedID + "\n"},
		{"SUPPRESSED", "SUPPRESS core check-9 S7", "**Suppresses:** check-9\n**Timed decision:** " + timedID + "\n"},
	} {
		x := newTimed(t)
		x.lines, x.opt, x.more = x.lines[:1], c.literal, "\n## E-2 blocked\n**Status:** "+c.status+"\n"+c.line
		x.block("02:00", "03:00")
		x.want(c.status+", no reply", x.ask("02:40", record.DecVerifyVerb, none...), 1, steer.TimedEarly)
		x.reply("02:30", timedID, "yes, waive it")
		x.want(c.status+", a reply", x.ask("02:40", record.DecVerifyVerb, none...), 1, "TIMED-ANSWERED 2030-01-02T02:30:00Z")
		if c.line == "" {
			x.want(c.status+", with its --release", x.ask("02:40", record.DecVerifyVerb, "--release", "ENTRY", "E-2 blocked"), 1, "TIMED-UNBOUND")
		}
	}
	for _, id := range []string{"DP-7", "DP-7-1x", "dp-7-1", ""} {
		if r := base.Call(x.w, record.DecVerifyVerb, id, "--dir", x.dir); r.Exit != 2 || len(r.Printed) != 0 || !strings.Contains(string(r.PrintedErr), "DP-<") {
			t.Errorf("the id %q: exit %d %q\n%s", id, r.Exit, r.Printed, r.PrintedErr)
		}
	}
}

// Proceed writes nothing where verify would refuse, so the same id takes a fresh window, and is released or answered in it.
func TestTimedProceedAsksWhatVerifyAsks(t *testing.T) {
	x := newTimed(t)
	x.call("02:20", "a1", "mytool note '"+timedProceed+"'")
	before := x.entry()
	for _, verb := range []string{record.DecProceedVerb, record.DecVerifyVerb} {
		x.want(verb, x.ask("03:05", verb), 1, steer.TimedActedEarly+" 2030-01-02T02:20:00Z")
	}
	if x.entry() != before {
		t.Fatalf("proceed wrote to the entry:\n%s", x.entry())
	}
	x.block("03:10", "03:40")
	x.want("the fresh window, still open", x.ask("03:30", record.DecProceedVerb), 1, steer.TimedEarly)
	x.call("03:41", "p1", timedProceed)
	x.want("proceed after the fresh window", x.ask("03:41:01", record.DecProceedVerb), 0, "MATCH 2030-01-02T03:10:00Z 2030-01-02T03:40:00Z ")
	x.result("03:41:02", "p1", false)
	x.want("verify after it", x.ask("03:42", record.DecVerifyVerb), 0, "MATCH 2030-01-02T03:10:00Z 2030-01-02T03:40:00Z 2030-01-02T03:41:00Z")

	// A reply in the fresh window is the answer: the early act belongs to the block before.
	x = newTimed(t)
	x.call("02:20", "a1", "mytool note '"+timedProceed+"'")
	x.block("03:10", "03:40")
	x.reply("03:20", timedID, "wait")
	x.want("a reply in the fresh window", x.ask("03:30", record.DecVerifyVerb), 1, "TIMED-ANSWERED 2030-01-02T03:20:00Z")

	// A call that was started inside the window and waited in the shell is dated by its start.
	x = newTimed(t)
	x.call("02:50", "p1", "sleep 660; "+timedProceed)
	before = x.entry()
	x.want("a call that waited", x.ask("03:01", record.DecProceedVerb), 1, steer.TimedActedEarly+" 2030-01-02T02:50:00Z")
	if x.entry() != before {
		t.Error("a call that waited wrote to the entry")
	}
}

// A proceed whose call is known to have failed is run again; any other second one is spent.
func TestTimedProceedAgain(t *testing.T) {
	first := func(x *timedWorld) {
		x.want("the first proceed", x.ask("03:01:02", record.DecProceedVerb), 0, timedMatch)
	}
	wrote := func(x *timedWorld) (string, int) {
		e, err := record.DecEntriesRead(x.w, []string{x.pending()})
		if err != nil || len(e) != 1 {
			t.Fatalf("%v %d", err, len(e))
		}
		return e[0].Proceeded, strings.Count(x.entry(), "**Proceeded:**")
	}

	x := newTimed(t)
	x.call("03:01", "p1", timedProceed+"; false")
	first(x)
	x.result("03:01:05", "p1", true)
	x.want("verify after the failed call", x.ask("03:02", record.DecVerifyVerb), 1, "TIMED-NOT-PROCEEDED")
	x.call("03:03", "p2", timedProceed)
	x.want("proceed again", x.ask("03:03:01", record.DecProceedVerb), 0, timedMatch)
	if at, n := wrote(x); at != timedAt("03:03:01") || n != 2 {
		t.Errorf("the entry reads %q of %d lines", at, n)
	}
	x.result("03:03:02", "p2", false)
	x.want("verify after the good call", x.ask("03:04", record.DecVerifyVerb), 0, timedMatch+timedAt("03:03"))
	x.call("03:05", "p3", timedProceed)
	x.want("a third proceed", x.ask("03:05:01", record.DecProceedVerb), 1, "TIMED-SPENT "+timedID+" already proceeded at "+timedAt("03:03:01"))

	for _, c := range []struct {
		label string
		seed  func(x *timedWorld)
		exit  int
		line  string
	}{
		{"the first call succeeded", func(x *timedWorld) { x.call("03:01", "p1", timedProceed); x.result("03:01:05", "p1", false) }, 1, "TIMED-SPENT"},
		{"the first call has no result", func(x *timedWorld) { x.call("03:01", "p1", timedProceed) }, 1, "TIMED-SPENT"},
		{"the first call is in no transcript", func(x *timedWorld) {}, 1, "TIMED-SPENT"},
		{"another call failed, before the line was written", func(x *timedWorld) { x.call("03:00:10", "p0", timedProceed); x.result("03:00:20", "p0", true) }, 1, "TIMED-SPENT"},
		{"the operator typed before the second proceed", func(x *timedWorld) {
			x.call("03:01", "p1", timedProceed)
			x.result("03:01:05", "p1", true)
			x.words("03:02", "hmm, wait a moment")
		}, 1, steer.TimedOperatorSpoke},
		{"the operator answered before the second proceed", func(x *timedWorld) {
			x.call("03:01", "p1", timedProceed)
			x.result("03:01:05", "p1", true)
			x.reply("03:02", timedID, "wait")
		}, 1, "TIMED-ANSWERED"},
		{"the transcript holds no record", func(x *timedWorld) { x.lines = nil }, 2, "TIMED-UNVERIFIABLE"},
	} {
		x := newTimed(t)
		first(x)
		before := x.entry()
		c.seed(x)
		if x.lines != nil {
			x.call("03:03", "p2", timedProceed)
		}
		x.want(c.label, x.ask("03:03:01", record.DecProceedVerb), c.exit, c.line)
		if x.entry() != before {
			t.Errorf("%s: the entry was written to", c.label)
		}
	}
}

// A call that went well is not hidden by a refused one beside it, nor by the block put up again.
func TestTimedProceedAgainBeside(t *testing.T) {
	for _, c := range []struct {
		good bool
		exit int
		line string
	}{{true, 1, "TIMED-SPENT"}, {false, 0, "MATCH 2030-01-02T03:10:00Z"}} {
		x := newTimed(t)
		x.beside(c.good)
		x.call("03:41", "p2", timedProceed)
		if got := x.shell("proceed", "20:00").out; !strings.HasPrefix(got, c.line) {
			t.Errorf("the first call went well %v, shell: %q, want %q", c.good, got, c.line)
		}
		x.want("after a refused call beside it", x.ask("03:41:01", record.DecProceedVerb), c.exit, c.line)
	}
}

// A Proceeded line whose time is not as proceed writes it dates no call, so the decision stays spent.
func TestTimedProceedAgainDamagedTime(t *testing.T) {
	for _, c := range []struct {
		label string
		spoil func(at string) string
		line  string
	}{
		{"as written", func(at string) string { return at }, timedMatch},
		{"a wide digit", func(at string) string { return at[:18] + "\uff12Z" }, "TIMED-SPENT"},
		{"a byte after it", func(at string) string { return at + "\xff" }, "TIMED-SPENT"},
		{"no seconds", func(at string) string { return at[:16] + "Z" }, "TIMED-SPENT"},
	} {
		x := newTimed(t)
		x.spoil = c.spoil
		x.call("03:01", "p1", timedProceed)
		x.want("the first proceed", x.ask("03:01:02", record.DecProceedVerb), 0, timedMatch)
		x.result("03:01:05", "p1", true)
		x.call("03:03", "p2", timedProceed)
		if got := x.shell("proceed", "20:00").out; !strings.HasPrefix(got, c.line) {
			t.Errorf("%s, shell: %q, want %q", c.label, got, c.line)
		}
		steerPut(t, x.pending(), x.spoiled([]byte(x.entry())), basetest.Start)
		if got := x.ask("03:03:01", record.DecProceedVerb).Values["line"]; !strings.HasPrefix(got, c.line) {
			t.Errorf("%s: %q, want %q", c.label, got, c.line)
		}
	}
}

// timedStamp is a time as the files and the answers write it; in a block's heading only the minute is there.
var timedStamp = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d|(Recommended\) at )(\d\d:\d\d)Z`)

// timedShift moves every time in a text.
func timedShift(b []byte, by time.Duration) []byte {
	return timedStamp.ReplaceAllFunc(b, func(m []byte) []byte {
		if s := timedStamp.FindSubmatch(m); len(s[2]) > 0 {
			at, _ := time.Parse("15:04", string(s[2]))
			return []byte(string(s[1]) + at.Add(by).Format("15:04") + "Z")
		}
		at, _ := time.Parse("2006-01-02T15:04:05", string(m))
		return []byte(at.Add(by).Format("2006-01-02T15:04:05"))
	})
}

type timedShell struct {
	out, entry string // what the script printed, and the entry as it left it, in the test's own times
	acted      bool   // the act was run
}

const timedAct = "touch acted-mark"

// timedScript runs the script in args[0] with bash and gives what it printed.
func timedScript(t *testing.T, root, home string, args ...string) (string, string, error) {
	t.Helper()
	cmd := exec.Command("bash", args...)
	cmd.Dir = root
	cmd.Env = append(basetest.CleanEnv(), "AI_DLC_PROJECT_ROOT="+root, "HOME="+home, "CLAUDE_CODE_SESSION_ID=s")
	out, errs := newCapture(t), newCapture(t)
	cmd.Stdout, cmd.Stderr = out.File, errs.File
	err := cmd.Run()
	return out.String(), errs.String(), err
}

// shell asks the kept shell script the same question on the same files. The script reads the machine's own clock, so
// every time in the files is moved: now is the time that the clock then stands at.
func (x *timedWorld) shell(verb, now string) timedShell {
	x.t.Helper()
	at, err := time.Parse(time.RFC3339, timedAt(now))
	if err != nil {
		x.t.Fatal(err)
	}
	by := time.Now().UTC().Truncate(time.Minute).Sub(at)
	script := decShellReader(x.t)
	x.ask("03:05", record.DecVerifyVerb) // puts the transcript on disk
	root, home := x.t.TempDir(), x.t.TempDir()
	corpus := filepath.Join(home, ".claude", "projects", record.TranscriptSlug(root))
	moved := func(from, to string) {
		b, err := os.ReadFile(from)
		if err != nil {
			if os.IsNotExist(err) {
				return
			}
			x.t.Fatal(err)
		}
		steerPut(x.t, to, x.spoiled(timedShift(b, by)), basetest.Start)
	}
	entry, err := filepath.Rel(x.w.Root, x.pending())
	if err != nil {
		x.t.Fatal(err)
	}
	for _, p := range []string{x.pending(), record.HistoryRequestsPath(x.w)} {
		rel, err := filepath.Rel(x.w.Root, p)
		if err != nil {
			x.t.Fatal(err)
		}
		moved(p, filepath.Join(root, rel))
	}
	moved(filepath.Join(x.dir, "s.jsonl"), filepath.Join(corpus, "s.jsonl"))
	args := []string{script, verb, timedID, "--dir", corpus, "--release", "HOLD", "key"}
	if verb == "pre-act" {
		args = []string{script, verb, timedID, "--", timedAct}
	}
	out, errs, err := timedScript(x.t, root, home, args...)
	if err != nil && out == "" {
		x.t.Fatalf("%s: %v\n%s", verb, err, errs)
	}
	left, err := os.ReadFile(filepath.Join(root, entry))
	if err != nil {
		x.t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(root, "acted-mark"))
	return timedShell{out: string(timedShift([]byte(out), -by)), entry: string(timedShift(left, -by)), acted: err == nil}
}

// During the transition a decision that one program's proceed released is read by the other: both know both spellings,
// and both read the newest of two Proceeded lines.
func TestTimedShellReadsTheSame(t *testing.T) {
	const old = "scripts/ai-dlc/timed-decision.sh proceed " + timedID + " --release HOLD key"
	for _, c := range []struct {
		label string
		seed  func(x *timedWorld)
		line  string
	}{
		{"the Go proceed", func(x *timedWorld) { x.call("03:01", "p1", timedProceed); x.result("03:01:05", "p1", false) }, timedMatch + timedAt("03:01")},
		{"the shell proceed", func(x *timedWorld) { x.call("03:01", "p1", old); x.result("03:01:05", "p1", false) }, timedMatch + timedAt("03:01")},
		{"the proceed of another decision", func(x *timedWorld) {
			x.call("03:01", "p1", strings.ReplaceAll(timedProceed, timedID, "DP-7-12"))
			x.result("03:01:05", "p1", false)
		}, "TIMED-NOT-PROCEEDED"},
		{"an early Go proceed", func(x *timedWorld) { x.call("02:20", "a1", timedProceed) }, steer.TimedActedEarly + " " + timedAt("02:20")},
		{"the act, then the reply", func(x *timedWorld) { x.call("02:20", "a1", timedProceed+"; true"); x.reply("02:30", timedID, "wait") },
			steer.TimedActedEarly + " " + timedAt("02:20") + " -- an act of this decision at " + timedAt("02:20") + " came before the operator's reply (" + timedAt("02:30") + " -- (none))"},
		{"the reply, then the act", func(x *timedWorld) { x.reply("02:10", timedID, "wait"); x.call("02:20", "a1", timedProceed+"; true") }, "TIMED-ANSWERED " + timedAt("02:10")},
	} {
		x := newTimed(t)
		c.seed(x)
		if got := x.ask("03:05", record.DecVerifyVerb).Values["line"]; !strings.HasPrefix(got, c.line) {
			t.Errorf("%s: the Go program says %q, want %q", c.label, got, c.line)
		}
		if got := x.shell("verify", "20:00").out; !strings.HasPrefix(got, c.line) {
			t.Errorf("%s: the shell script says %q, want %q", c.label, got, c.line)
		}
	}

	x := newTimed(t)
	text := x.entry()
	for _, at := range []string{"03:01:02", "03:03:01"} {
		out, ok := record.DecEntryInsert([]byte(text), timedID, "**Proceeded:** "+timedAt(at))
		if !ok {
			t.Fatal("not inserted")
		}
		text = string(out)
	}
	steerPut(t, x.pending(), []byte(text), basetest.Start)
	spent := "TIMED-SPENT " + timedID + " already proceeded at " + timedAt("03:03:01")
	if got := x.ask("03:05", record.DecProceedVerb).Values["line"]; got != spent {
		t.Errorf("two lines, Go: %q, want %q", got, spent)
	}
	if got := x.shell("proceed", "20:00").out; strings.TrimSpace(got) != spent {
		t.Errorf("two lines, shell: %q, want %q", got, spent)
	}
}

// The kept shell script answers a reply inside the window, and its proceed writes only where the Go program's does. An
// open window runs from 02:00 to 03:00 with the clock at 02:32, and a passed one ended at 03:00 with the clock at 20:00:
// a test binary is stopped long before 27 minutes are over, so how long a run takes decides nothing.
func TestTimedShellProceeds(t *testing.T) {
	first := func(x *timedWorld, failed bool) {
		x.call("03:01", "p1", timedProceed)
		x.want("the first proceed", x.ask("03:01:02", record.DecProceedVerb), 0, timedMatch)
		x.result("03:01:05", "p1", failed)
	}
	for _, c := range []struct {
		label string
		open  bool // the window is open
		seed  func(x *timedWorld)
		line  string // what the output opens with; all of it where it ends in a line end
		more  int    // the Proceeded lines that the shell's proceed adds
	}{
		{"a reply inside the window", true, func(x *timedWorld) { x.reply("02:30", timedID, "HOLD key") }, "TIMED-ANSWERED 2030-01-02T02:30:00Z -- (none)\nBODY HOLD key\n", 0},
		{"no reply inside the window", true, func(x *timedWorld) {}, steer.TimedEarly, 0},
		{"a reply to another decision", true, func(x *timedWorld) { x.reply("02:30", "DP-7-12", "HOLD key") }, steer.TimedEarly, 0},
		{"the act, then the reply", true, func(x *timedWorld) {
			x.call("02:20", "a1", timedProceed+"; true")
			x.reply("02:30", timedID, "stop")
		}, steer.TimedEarly + " 2030-01-02T02:00:00Z -- an act of this decision at 2030-01-02T02:20:00Z came before the operator's reply (2030-01-02T02:30:00Z -- (none))", 0},
		{"the reply, then the act", true, func(x *timedWorld) {
			x.reply("02:10", timedID, "wait")
			x.call("02:20", "a1", timedProceed+"; true")
		}, "TIMED-ANSWERED 2030-01-02T02:10:00Z -- (none)\nBODY wait\n", 0},
		{"a reply on each side of the act", true, func(x *timedWorld) {
			x.reply("02:10", timedID, "wait")
			x.call("02:20", "a1", timedProceed+"; true")
			x.reply("02:30", timedID, "stop")
		}, "TIMED-ANSWERED 2030-01-02T02:30:00Z -- (none)\nBODY stop\n" + timedActFirst, 0},
		{"a reply in the first of two windows", true, func(x *timedWorld) {
			x.reply("02:30", timedID, "wait")
			x.block("02:31", "03:01")
		}, "TIMED-ANSWERED 2030-01-02T02:30:00Z -- (none)\nBODY wait\n", 0},
		{"an early act", false, func(x *timedWorld) { x.call("02:20", "a1", "mytool note '"+timedProceed+"'") }, steer.TimedActedEarly + " 2030-01-02T02:20:00Z", 0},
		{"no early act", false, func(x *timedWorld) {}, timedMatch, 1},
		{"again after a call that failed", false, func(x *timedWorld) { first(x, true) }, timedMatch, 1},
		{"again after a call that did not", false, func(x *timedWorld) { first(x, false) }, "TIMED-SPENT", 0},
	} {
		x, now := newTimed(t), "20:00"
		if c.open {
			now = "02:32"
		}
		c.seed(x)
		r := x.shell("proceed", now)
		got, left := r.out, r.entry
		if !strings.HasPrefix(got, c.line) || strings.HasSuffix(c.line, "\n") && got != c.line {
			t.Errorf("%s: %q, want %q", c.label, got, c.line)
		}
		if n := strings.Count(left, "**Proceeded:**") - strings.Count(x.entry(), "**Proceeded:**"); n != c.more {
			t.Errorf("%s: %d Proceeded lines were added, want %d", c.label, n, c.more)
		}
	}

	// An act that cannot be undone is not run where verify would refuse it for an act dated too early.
	for _, early := range []bool{false, true} {
		x := newTimed(t)
		x.lines, x.opt, x.more = x.lines[:1], timedAct+", cannot be undone", "**Irreversible act:** "+timedAct+"\n**Act performer:** lead\n"
		x.block("02:00", "03:00")
		line := timedMatch
		if early {
			x.call("02:20", "a1", "mytool note 'scripts/ai-dlc/go/ai-dlc decision pre-act "+timedID+"'")
			line = steer.TimedActedEarly + " 2030-01-02T02:20:00Z"
		}
		if r := x.shell("pre-act", "20:00"); !strings.HasPrefix(r.out, line) || r.acted == early || strings.Contains(r.entry, "**Act check:**") == early {
			t.Errorf("pre-act, early act %v: %q, acted %v, the entry:\n%s", early, r.out, r.acted, r.entry)
		}
	}
}
