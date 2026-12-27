package hooks

import (
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const lifeT0 = 1893553445 // 2030-01-02T03:04:05Z

func TestLifeStopKind(t *testing.T) {
	for _, c := range []struct {
		f    steer.SessionFacts
		want lifeStopKind
	}{
		{steer.SessionFacts{Marker: steer.MarkerPipeline}, lifeKindLead},
		{steer.SessionFacts{AttachPipeline: true}, lifeKindLead},
		{steer.SessionFacts{Marker: steer.MarkerUpdater, AttachPipeline: true}, lifeKindUpdater},
		{steer.SessionFacts{Marker: steer.MarkerPipeline, AttachUpdater: true}, lifeKindLead},
		{steer.SessionFacts{AttachUpdater: true}, lifeKindPlain},
		{steer.SessionFacts{}, lifeKindPlain},
	} {
		if got := lifeStopKindOf(c.f); got != c.want {
			t.Errorf("%+v: %v, want %v", c.f, got, c.want)
		}
	}
	if lifeKindUnknown.other() || lifeKindLead.other() || !lifeKindUpdater.other() || !lifeKindPlain.other() {
		t.Error("a session of unknown kind must be held as a lead's is")
	}
}

// Every rung beside the state one fact away in which it does not answer.
func TestLifeStopLadder(t *testing.T) {
	lead := lifeStopFacts{Kind: lifeKindLead, Snapshot: true, Most: 3, Run: lifeStopRun{lifeStopCount: lifeStopCount{Count: 1}}}
	stop := lifeSeries{State: "S", Exit: 1}
	for _, c := range []struct {
		name string
		set  func(f *lifeStopFacts)
		want lifeStopArm
	}{
		{"nothing excuses it", func(f *lifeStopFacts) {}, lifeArmDefault},
		{"a forced turn is held again", func(f *lifeStopFacts) { f.HeldOnce = true }, lifeArmDefault},
		{"unknown session", func(f *lifeStopFacts) { f.Kind = lifeKindUnknown }, lifeArmDefault},
		{"plain session", func(f *lifeStopFacts) { f.Kind = lifeKindPlain }, lifeArmOther},
		{"update session", func(f *lifeStopFacts) { f.Kind = lifeKindUpdater }, lifeArmOther},
		{"plain session, no snapshot", func(f *lifeStopFacts) { f.Kind, f.Snapshot = lifeKindPlain, false }, lifeArmNoPipeline},
		{"plain session, flag unreadable", func(f *lifeStopFacts) { f.Kind, f.Unread = lifeKindPlain, "x" }, lifeArmOther},

		{"plain session, snapshot unreadable", func(f *lifeStopFacts) { f.Kind, f.Unread, f.Snapshot = lifeKindPlain, "x", false }, lifeArmNoPipeline},

		{"series stop", func(f *lifeStopFacts) { f.Series = stop }, lifeArmSeries},
		{"series stop, forced turn, paused, waiting", func(f *lifeStopFacts) { f.Series, f.HeldOnce, f.Paused, f.Beat = stop, true, true, true }, lifeArmSeries},
		{"series stop told before", func(f *lifeStopFacts) { f.Series, f.SeriesRaised = stop, true }, lifeArmDefault},
		{"series state that is no stop", func(f *lifeStopFacts) { f.Series = lifeSeries{State: "S", GoOn: true, Exit: 1} }, lifeArmDefault},
		{"a stop with exit 0", func(f *lifeStopFacts) { f.Series = lifeSeries{State: "S"} }, lifeArmSeries},
		{"a stop with exit 2", func(f *lifeStopFacts) { f.Series = lifeSeries{State: "S", Exit: 2} }, lifeArmSeries},
		{"series exit 1 and no state", func(f *lifeStopFacts) { f.Series = lifeSeries{Exit: 1} }, lifeArmDefault},
		{"series could not run", func(f *lifeStopFacts) { f.Series = lifeSeries{Exit: 2} }, lifeArmDefault},
		{"series before a due decision", func(f *lifeStopFacts) { f.Series, f.Due = stop, []string{"D"} }, lifeArmSeries},

		{"due", func(f *lifeStopFacts) { f.Due = []string{"D"} }, lifeArmDue},
		{"due while waiting", func(f *lifeStopFacts) { f.Due, f.Beat = []string{"D"}, true }, lifeArmDue},
		{"due, forced turn", func(f *lifeStopFacts) { f.Due, f.HeldOnce = []string{"D"}, true }, lifeArmDefault},
		{"due, unknown session", func(f *lifeStopFacts) { f.Due, f.Kind = []string{"D"}, lifeKindUnknown }, lifeArmDefault},
		{"due, operator's pause", func(f *lifeStopFacts) { f.Due, f.Paused = []string{"D"}, true }, lifeArmPaused},
		{"due, series pause", func(f *lifeStopFacts) { f.Due, f.Paused, f.SeriesPause = []string{"D"}, true, true }, lifeArmDue},
		{"due, flag unreadable", func(f *lifeStopFacts) { f.Due, f.Unread = []string{"D"}, "x" }, lifeArmUnread},

		{"a handoff's step owed, before a series stop", func(f *lifeStopFacts) { f.Handoff, f.Series, f.Paused, f.Beat = lifeHandoffHold, stop, true, true }, lifeArmHandoff},
		{"a handoff's step owed, plain session, no snapshot, forced turn", func(f *lifeStopFacts) {
			f.Handoff, f.Kind, f.Snapshot, f.HeldOnce = lifeHandoffHold, lifeKindPlain, false, true
		}, lifeArmHandoff},
		{"a handoff whose push was refused", func(f *lifeStopFacts) { f.Handoff, f.Series = lifeHandoffBlocked, stop }, lifeArmHandoffBlocked},
		{"a handoff held as often as it may be", func(f *lifeStopFacts) { f.Handoff, f.Series = lifeHandoffRelease, stop }, lifeArmHandoffReleased},
		{"a finished handoff", func(f *lifeStopFacts) { f.Handoff, f.Paused = lifeHandoffDone, true }, lifeArmPaused},
		{"a handoff that waits", func(f *lifeStopFacts) { f.Handoff, f.Beat = lifeHandoffDeferred, true }, lifeArmBeat},
		{"a handoff not judged", func(f *lifeStopFacts) { f.Handoff = lifeHandoffUnjudged }, lifeArmDefault},
		{"the lead's own silent pause", func(f *lifeStopFacts) { f.Paused, f.Raised = true, true }, lifeArmRaised},

		{"paused", func(f *lifeStopFacts) { f.Paused = true }, lifeArmPaused},
		{"paused, no snapshot, past the bound", func(f *lifeStopFacts) { f.Paused, f.Snapshot, f.Run.Count = true, false, 9 }, lifeArmPaused},
		{"flag unreadable", func(f *lifeStopFacts) { f.Unread = "x" }, lifeArmUnread},
		{"flag unreadable, forced turn", func(f *lifeStopFacts) { f.Unread, f.HeldOnce = "x", true }, lifeArmDefault},
		{"flag unreadable, forced turn, waiting", func(f *lifeStopFacts) { f.Unread, f.HeldOnce, f.Beat = "x", true, true }, lifeArmBeat},
		{"flag unreadable, forced turn, job", func(f *lifeStopFacts) { f.Unread, f.HeldOnce, f.JobLive = "x", true, true }, lifeArmJob},
		{"flag unreadable, forced turn, past the bound", func(f *lifeStopFacts) { f.Unread, f.HeldOnce, f.Run.Count = "x", true, 4 }, lifeArmStalled},
		{"flag unreadable, waiting", func(f *lifeStopFacts) { f.Unread, f.Beat = "x", true }, lifeArmUnread},
		{"snapshot unreadable, forced turn", func(f *lifeStopFacts) { f.Unread, f.HeldOnce, f.Snapshot = "x", true, false }, lifeArmUnreadPassed},
		{"snapshot unreadable", func(f *lifeStopFacts) { f.Unread, f.Snapshot = "x", false }, lifeArmUnread},
		{"no snapshot", func(f *lifeStopFacts) { f.Snapshot = false }, lifeArmNoPipeline},
		{"waiting", func(f *lifeStopFacts) { f.Beat, f.JobLive, f.Run.Count = true, true, 9 }, lifeArmBeat},
		{"job", func(f *lifeStopFacts) { f.JobLive, f.Run.Count = true, 9 }, lifeArmJob},
		{"at the bound", func(f *lifeStopFacts) { f.Run.Count = 3 }, lifeArmDefault},
		{"past the bound", func(f *lifeStopFacts) { f.Run.Count = 4 }, lifeArmStalled},
	} {
		f := lead
		c.set(&f)
		if got := lifeStopStep(f); got != c.want {
			t.Errorf("%s: rung %d, want %d", c.name, got, c.want)
		}
	}
	for a := lifeArmDefault; a <= lifeArmStalled; a++ {
		if want := a == lifeArmDefault || a == lifeArmHandoff || a == lifeArmRaised || a == lifeArmSeries || a == lifeArmDue || a == lifeArmUnread; a.holds() != want {
			t.Errorf("rung %d holds: %v", a, a.holds())
		}
	}
}

func TestLifeStopMost(t *testing.T) {
	for raw, want := range map[string]int{"": 3, "1": 1, "2": 2, "3": 3, "8": 3, "0": 3, "-1": 3, "+1": 3, "1x": 3, " 1": 3, "0000000001": 3, "000000001": 1, "\xff": 3} {
		if got := lifeStopMostOf(raw); got != want {
			t.Errorf("%q: %d, want %d", raw, got, want)
		}
	}
}

// The run as a list of stops: when, with which tool mark and session, and the count each gives.
func TestLifeStopRuns(t *testing.T) {
	type at struct {
		sec           int64
		mark, session string
		count         int64
		signal        string
	}
	for name, stops := range map[string][]at{
		"no tool call, any spacing": {{100, "m", "s", 1, "reset"}, {900, "m", "s", 2, "tool"}, {5000, "m", "s", 3, "tool"}, {9000, "m", "s", 4, "tool"}},
		"a tool call and a gap":     {{100, "m", "s", 1, "reset"}, {130, "n", "s", 1, "reset"}, {159, "o", "s", 2, "time"}},
		"no mark, one session":      {{100, "", "s", 1, "reset"}, {9000, "", "s", 2, "session"}, {9001, "", "z", 1, "reset"}},
		"no mark, no session":       {{100, "", "", 1, "reset"}, {129, "", "", 2, "time"}, {159, "", "", 1, "reset"}},
		"mark appears":              {{100, "", "s", 1, "reset"}, {9000, "m", "s", 2, "session"}},
		"mark with odd bytes":       {{100, "a\nb\x00\xff", "s", 1, "reset"}, {900, "a\nb\x00\xff", "s", 2, "tool"}},
	} {
		var c lifeStopCount
		for i, s := range stops {
			r := lifeStopRunNext(c, s.sec, s.mark, s.session)
			if r.Count != s.count || r.Signal != s.signal {
				t.Errorf("%s, stop %d: %d by %s, want %d by %s", name, i, r.Count, r.Signal, s.count, s.signal)
			}
			if r.First != (i == 0) {
				t.Errorf("%s, stop %d: first %v", name, i, r.First)
			}
			c = lifeStopCountParse(lifeStopCountRender(r.lifeStopCount))
			if c != r.lifeStopCount {
				t.Errorf("%s, stop %d: %+v read back as %+v", name, i, r.lifeStopCount, c)
			}
		}
	}
	for text, want := range map[string]lifeStopCount{
		"":                         {},
		"5\n2\n":                   {Last: 5, Count: 2},
		"5\n2\nm\n":                {Last: 5, Count: 2, Mark: "m"},
		"-5\n2x\nm\ns\n":           {Mark: "m", Session: "s"},
		"5\n\xff\n":                {Last: 5},
		"5 \n99999999999999999999": {},
	} {
		if got := lifeStopCountParse([]byte(text)); got != want {
			t.Errorf("%q: %+v, want %+v", text, got, want)
		}
	}
	for signal, want := range map[string]string{"tool": "no tool call across 4", "session": "4 consecutive blocks in one session", "time": "3 consecutive rapid-fire"} {
		if got := (lifeStopRun{lifeStopCount: lifeStopCount{Count: 4}, Signal: signal}).why(3); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q", signal, got)
		}
	}
}

func TestLifeStopLease(t *testing.T) {
	now := time.Unix(lifeT0, 0)
	for until, want := range map[int64]bool{0: false, lifeT0 - 1: false, lifeT0: false, lifeT0 + 1: true, lifeT0 + 3600: true, lifeT0 + 3601: false} {
		if got := lifeStopLease(record.Lease{Until: until, Pid: 1}, now); got != want {
			t.Errorf("until %+d: %v", until-lifeT0, got)
		}
	}
}

func lifeEntryText(head, id, at string, more ...string) string {
	return head + " x\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation\n**Veto window:** open \u2014 " + id +
		"\n**Proceeds at:** " + at + "\n" + strings.Join(more, "\n") + "\n"
}

func TestLifeStopDue(t *testing.T) {
	now := time.Unix(lifeT0, 0)
	parse := func(file string, texts ...string) []record.DecEntry {
		return record.DecEntriesParse(file, []byte(strings.Join(texts, "\n")))
	}
	ids := func(due []record.DecEntry) string {
		var out []string
		for _, e := range due {
			out = append(out, e.ID)
		}
		return strings.Join(out, " ")
	}
	past, future := "2030-01-02T03:04Z", "2030-01-02T03:05Z"
	for _, c := range []struct {
		name string
		text string
		want string
	}{
		{"past", lifeEntryText("##", "DP-1-1", past), "DP-1-1"},
		{"ahead", lifeEntryText("##", "DP-1-1", future), ""},
		{"with seconds", lifeEntryText("##", "DP-1-1", "2030-01-02T03:04:59Z"), "DP-1-1"},
		{"with a fraction", lifeEntryText("##", "DP-1-1", "2030-01-02T03:04:59.123Z"), "DP-1-1"},
		{"no zone", lifeEntryText("##", "DP-1-1", "2030-01-02T03:04"), ""},
		{"smaller heading", lifeEntryText("##", "DP-1-1", future) + lifeEntryText("###", "DP-1-2", past), "DP-1-2"},
		{"proceeded", lifeEntryText("##", "DP-1-1", past, "**Proceeded:** x"), ""},
		{"proceeded, nothing after it", lifeEntryText("##", "DP-1-1", past, "**Proceeded:**"), ""},
		{"act checked", lifeEntryText("##", "DP-1-1", past, "**Act check:** x"), ""},
		{"not taken", lifeEntryText("##", "DP-1-1", past, "**Not taken:** x"), ""},
		{"reversed", lifeEntryText("##", "DP-1-1", past, "**Reversed:** x"), ""},
		{"twice", lifeEntryText("##", "DP-1-1", past) + lifeEntryText("##", "DP-1-1", past), "DP-1-1"},
		{"two", lifeEntryText("##", "DP-1-1", past) + lifeEntryText("##", "DP-1-2", past), "DP-1-1 DP-1-2"},
		{"odd bytes in the time", lifeEntryText("##", "DP-1-1", past+"\u00a0"), ""},
		{"no time", lifeEntryText("##", "DP-1-1", ""), ""},
	} {
		if got := ids(lifeStopDue(parse("a", c.text), now)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// The live file speaks for an id that also stands in the archive.
	both := append(parse("a", lifeEntryText("##", "DP-1-1", past, "**Proceeded:** x")), parse("b", lifeEntryText("##", "DP-1-1", past), lifeEntryText("##", "DP-1-3", past))...)
	if got := ids(lifeStopDue(both, now)); got != "DP-1-3" {
		t.Errorf("live and archive: %q", got)
	}
}

func TestLifeSeriesAnswers(t *testing.T) {
	for _, c := range []struct {
		name             string
		s                lifeSeries
		clears, unjudged bool
	}{
		{"goes on", lifeSeries{Exit: 0, State: "A", GoOn: true}, true, false},
		{"a state that asks for work and is no stop", lifeSeries{Exit: 1, State: "A", GoOn: true}, true, false},
		{"stop", lifeSeries{Exit: 1, State: "B"}, false, false},
		{"no series", lifeSeries{Exit: 0}, false, false},
		{"exit 1, no state", lifeSeries{Exit: 1}, false, true},
		{"could not run", lifeSeries{Exit: 2}, false, true},
		{"could not run, a state beside it", lifeSeries{Exit: 2, State: "A", GoOn: true}, false, true},
	} {
		if got := lifeSeriesClears(c.s); got != c.clears {
			t.Errorf("%s: the mark goes: %v", c.name, got)
		}
		if got := lifeSeriesUnjudged(c.s); got != c.unjudged {
			t.Errorf("%s: unjudged: %v", c.name, got)
		}
	}
	one := lifeSeriesMark(lifeSeries{State: "A", Pass: "p\n1\x00\xff"})
	if one != "A\tp 1 ?" {
		t.Errorf("mark %q", one)
	}
}

func TestLifeStopTimeAndBlank(t *testing.T) {
	for s, want := range map[string]int64{"2030-01-02T03:04:05Z": lifeT0, "2030-01-02T03:04:05.999Z": lifeT0, "2030-01-02T03:04:05": -1, "2030-01-02 03:04:05Z": -1,
		"2030-13-02T03:04:05Z": -1, "": -1, "2030-01-02T03:04:05+00:00": -1, "2030-01-02T03:04:05\u00a0Z": -1, "2030-01-02T03:04Z": -1, "2030-01-02T03:04:05Z\n": -1} {
		if got, ok := lifeStopTime(s); ok != (want >= 0) || ok && got != want {
			t.Errorf("%q: %d %v", s, got, ok)
		}
	}
	for s, want := range map[string]bool{"": true, " \t\r\n\v\f\u00a0\u3000": true, " x": false, "\x00": false, "\xff": false, "\u00e9": false} {
		if got := lifeStopBlank(s); got != want {
			t.Errorf("%q blank: %v", s, got)
		}
	}
}
