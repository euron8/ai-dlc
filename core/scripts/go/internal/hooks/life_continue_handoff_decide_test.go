package hooks

import (
	"strings"
	"testing"
)

func TestLifeHandoffAsk(t *testing.T) {
	words := func(r lifeRec) string { // any user text, or a message a person typed meanwhile
		if r.Line.Type != "assistant" {
			return r.Text + r.Queued
		}
		return ""
	}
	for _, c := range []struct {
		name, text, want string
	}{
		{"typed", lifeLines(t, lifeUser(-9, "one"), lifeSay(-1, "x")), "one"},
		{"typed while the lead worked", lifeLines(t, lifeUser(-9, "one"), lifeQueuedWords(-5, "human", "two"), lifeSay(-1, "x")), "two"},
		{"another session's message", lifeLines(t, lifeUser(-9, "one"), lifeQueuedWords(-5, "peer", "two")), "one"},
		{"last line half written", lifeLines(t, lifeUser(-9, "one")) + `{"type":"user","mes`, "one"},
		{"damaged line between", lifeLines(t, lifeUser(-9, "one")) + "\xff\x00\n" + lifeLines(t, lifeSay(-1, "x")), "one"},
		{"lines joined", lifeLines(t, lifeUser(-9, "a\nb")), "a b"},
		{"nobody spoke", lifeLines(t, lifeSay(-1, "x")), ""},
	} {
		recs := lifeRecs([]byte(c.text))
		if got, _ := lifeHandoffAsk(recs, words); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	const done = "2030-01-02T03:04:05Z"
	for stamp, want := range map[string]bool{"2030-01-02T03:04:04.999Z": true, "2030-01-02T03:04:05.000Z": false, "2030-01-02T03:04:06Z": false, "": false, "yesterday": false} {
		if got := lifeHandoffAnswered(stamp, done); got != want {
			t.Errorf("said at %q: answered %v", stamp, got)
		}
	}
	if lifeHandoffAnswered("2030-01-02T03:04:04Z", "") {
		t.Error("answered by a stamp with no time")
	}
}

func TestLifeHandoffArms(t *testing.T) {
	const d, o, u = lifeStageDone, lifeStageOwed, lifeStageUnread
	all := lifeHandoffFacts{Transcript: true, Teammates: d, Table: d, Commit: d, Push: d, Resume: d, Driver: d, Marker: d, Most: 3, Run: lifeStopRun{lifeStopCount: lifeStopCount{Count: 1}}}
	for _, c := range []struct {
		name  string
		set   func(f *lifeHandoffFacts)
		want  lifeHandoffAnswer
		first string // how the first reason opens
		owed  int
	}{
		{"every step done", func(f *lifeHandoffFacts) {}, lifeHandoffDone, "", 0},
		{"teammate", func(f *lifeHandoffFacts) { f.Teammates, f.Marker = o, o }, lifeHandoffHold, "step 1: a teammate", 2},
		{"empty table", func(f *lifeHandoffFacts) { f.Table, f.Commit = o, o }, lifeHandoffHold, "step 1: the teammates table", 2},
		{"commit", func(f *lifeHandoffFacts) { f.Commit, f.Push = o, o }, lifeHandoffHold, "step 2", 2},
		{"push", func(f *lifeHandoffFacts) { f.Push, f.Resume = o, o }, lifeHandoffHold, "step 3", 2},
		{"resume", func(f *lifeHandoffFacts) { f.Resume, f.Driver = o, o }, lifeHandoffHold, "step 4: no delimited", 2},
		{"driver", func(f *lifeHandoffFacts) { f.Driver, f.Marker = o, o }, lifeHandoffHold, "step 4: the driver", 2},
		{"marker", func(f *lifeHandoffFacts) { f.Marker = o }, lifeHandoffHold, "step 5", 1},
		{"commit not read", func(f *lifeHandoffFacts) { f.Commit = u }, lifeHandoffUnjudged, "", 0},
		{"no transcript", func(f *lifeHandoffFacts) { f.Transcript, f.Resume = false, u }, lifeHandoffUnjudged, "", 0},
		{"transcript shut", func(f *lifeHandoffFacts) { f.Transcript, f.Shut, f.Resume, f.Table = false, true, o, u }, lifeHandoffHold, "step 4: the transcript is there", 1},
		{"transcript shut, push refused", func(f *lifeHandoffFacts) {
			f.Transcript, f.Shut, f.Resume, f.Table, f.Refused, f.Push = false, true, o, u, true, o
		}, lifeHandoffBlocked, "", 0},
		{"one unread, one owed", func(f *lifeHandoffFacts) { f.Commit, f.Marker = u, o }, lifeHandoffHold, "step 5", 1},

		{"push refused", func(f *lifeHandoffFacts) { f.Refused, f.Push, f.Resume, f.Driver, f.Marker = true, o, o, o, o }, lifeHandoffBlocked, "", 0},
		{"push refused, tree not committed", func(f *lifeHandoffFacts) { f.Refused, f.Push, f.Commit = true, o, o }, lifeHandoffHold, "step 2", 1},
		{"refusal on record, push landed", func(f *lifeHandoffFacts) { f.Refused, f.Resume = true, o }, lifeHandoffHold, "step 4", 1},

		{"waiting", func(f *lifeHandoffFacts) { f.Waiting, f.Teammates, f.Run.Count = true, o, 9 }, lifeHandoffDeferred, "step 1", 1},
		{"waiting, all done", func(f *lifeHandoffFacts) { f.Waiting = true }, lifeHandoffDone, "", 0},
		{"pushing", func(f *lifeHandoffFacts) { f.Pushing, f.Push = true, o }, lifeHandoffDeferred, "step 3", 1},
		{"pushing, not committed", func(f *lifeHandoffFacts) { f.Pushing, f.Push, f.Commit = true, o, o }, lifeHandoffHold, "step 2", 2},
		{"pushing, teammate", func(f *lifeHandoffFacts) { f.Pushing, f.Push, f.Teammates = true, o, o }, lifeHandoffHold, "step 1", 2},
		{"pushing, empty table", func(f *lifeHandoffFacts) { f.Pushing, f.Push, f.Table = true, o, o }, lifeHandoffHold, "step 1", 2},
		{"pushing, marker owed", func(f *lifeHandoffFacts) { f.Pushing, f.Marker = true, o }, lifeHandoffHold, "step 5", 1},
		{"at the bound", func(f *lifeHandoffFacts) { f.Marker, f.Run.Count = o, 3 }, lifeHandoffHold, "step 5", 1},
		{"past the bound", func(f *lifeHandoffFacts) { f.Marker, f.Run.Count = o, 4 }, lifeHandoffRelease, "step 5", 1},
	} {
		f := all
		c.set(&f)
		got, owed := lifeHandoffStep(f)
		first := ""
		if len(owed) > 0 {
			first = owed[0]
		}
		if got != c.want || len(owed) != c.owed || !strings.HasPrefix(first, c.first) {
			t.Errorf("%s: %d %q, want %d", c.name, got, owed, c.want)
		}
	}
	for a, want := range map[lifeHandoffAnswer][3]bool{ // stamp, disarm, clear
		lifeHandoffHold: {}, lifeHandoffDeferred: {}, lifeHandoffDone: {true, true, true}, lifeHandoffRelease: {false, true, true},
		lifeHandoffBlocked: {false, false, true}, lifeHandoffUnjudged: {false, false, true},
	} {
		if s, d, c := lifeHandoffAfter(a); [3]bool{s, d, c} != want {
			t.Errorf("answer %d: stamp %v, disarm %v, clear %v", a, s, d, c)
		}
	}
}

func TestLifeHandoffRecords(t *testing.T) {
	for _, c := range []struct {
		armed, session string
		paused, want   bool
	}{{"s\n", "s", true, true}, {"s", "s", true, true}, {"s\n", "s", false, false}, {"z\ns\n", "s", true, false}, {"", "", true, false}, {"s\xff\n", "s", true, false}, {"s \n", "s", true, false}} {
		if got := lifeHandoffArmed([]byte(c.armed), c.session, c.paused); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
	for reply, want := range map[string]bool{
		"----\n/ai-dlc resume\n----": true, "x\n \t-----\r\n/ai-dlc  resume \r\n----": true, "----\nx\n----\n/ai-dlc resume\n----": true,
		"/ai-dlc resume\n----\n----": false, "----\n/ai-dlc resume": false, "---\n/ai-dlc resume\n---": false, "> /ai-dlc resume": false,
		"----\nrun /ai-dlc resume\n----": false, "----\n/ai-dlc resume now\n----": false, "----\n/ai-dlc\x00resume\n----": false,
		"----\n/ai-dlc\u00a0resume\n----": false, "": false,
	} {
		if got := lifeResumeBlock(reply); got != want {
			t.Errorf("%q: %v", reply, got)
		}
	}
}
