package steer

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	dp       = "DP-7-2"
	dash     = "\u2014"
	actedLit = "notes/plan-7.txt"
	optA     = "- A: ship it " + DecisionRecommended
	optB     = "- B: hold it back"
	// The sound release: the block at second 0 states 01:30, the lead writes at 01:31.
	released = TimedMatch + " 2030-01-02T01:00:00Z 2030-01-02T01:30:00Z 2030-01-02T01:31:00Z"
)

// posted is a decision block: the heading for id stating hhmm, then the lines under it.
func posted(id, hhmm string, under ...string) string {
	return "DECISION PENDING " + dash + " " + id + " " + dash + " proceeding on (Recommended) at " + hhmm + "Z unless you answer\n" + strings.Join(under, "\n")
}

// pendingEntry is the escalation entry of a timed decision that proceeded on the recommendation.
func pendingEntry(id, proceeds string, more ...string) string {
	return "## ESC for " + id + "\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, option A\n" +
		"**Veto window:** " + id + " posted to the operator\n**Proceeds at:** " + proceeds + "\n" + strings.Join(more, "\n") + "\n\n"
}

func write(s int, id, path string) obj {
	return assistant(s, "m-"+id, toolUse(id, "Write", obj{"file_path": "/w/" + path, "content": "x"}))
}

var (
	theBlock = said(0, "m1", posted(dp, "01:30", optA, optB))
	theAct   = write(1860, "w1", actedLit)
	thePend  = pendingEntry(dp, "2030-01-02T01:30Z")
	// pendBody is that entry less its heading line.
	pendBody = strings.TrimPrefix(thePend, "## ESC for "+dp+"\n")
)

type timedCase struct {
	name    string
	lines   []any
	pending string
	mod     func(q *TimedQuery)
	now     int // seconds after t0 the clock stands at; 0 leaves the test clock
	want    string
	late    string
	others  map[string][]any     // more transcripts beside the first, s.jsonl; the directory is read when there are any
	cut     string               // written after the last line of s.jsonl, with no line end
	last    map[string]time.Time // when a transcript was last written, for one not written at the test clock's start
	lost    string               // with want unchecked: "<line> <file>", the damaged line the note names
	left    string               // of a refusal: "<count> <line>", what the notes say was left out; "" for nothing
}

// unchecked is the want of a match that a damaged line stands against: no answer, exit 2.
const unchecked = "could not be checked"

func runTimed(t *testing.T, c timedCase, opts ...basetest.Option) TimedAnswer {
	t.Helper()
	w, ctl := world(t, opts...)
	return timedIn(t, w, ctl, c)
}

// timedIn runs one case in a World, which it does not write.
func timedIn(t *testing.T, w base.World, ctl *basetest.Control, c timedCase) TimedAnswer {
	t.Helper()
	ctl.SetNow(basetest.Start)
	if c.now != 0 {
		ctl.SetNow(t0.Add(time.Duration(c.now) * time.Second))
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "s.jsonl")
	put(t, file, append(jsonl(t, c.lines...), c.cut...))
	pend := filepath.Join(dir, "pending.txt")
	put(t, pend, []byte(c.pending))
	q := TimedQuery{Corpus: Corpus{Transcript: file}, ID: dp, ActedPath: []string{actedLit}, Pending: []string{pend}}
	for name, lines := range c.others {
		put(t, filepath.Join(dir, name), jsonl(t, lines...))
		q.Corpus = Corpus{Dir: dir}
	}
	for name, when := range c.last {
		written(t, filepath.Join(dir, name), when)
	}
	if c.mod != nil {
		c.mod(&q)
	}
	return Timed(w, q)
}

func checkTimed(t *testing.T, cases []timedCase) {
	t.Helper()
	w, ctl := world(t)
	for _, c := range cases {
		if c.pending == "" {
			c.pending = thePend
		}
		a := timedIn(t, w, ctl, c)
		notes := strings.Join(a.Notes, "\n")
		if c.want == unchecked {
			line, name, _ := strings.Cut(c.lost, " ")
			if a.Exit != 2 || !a.Damaged || a.Answer+a.Late+a.Heading+a.Stated+a.Act != "" || len(a.Blocks) == 0 {
				t.Errorf("%s: want no answer and exit 2, got %+v", c.name, a)
			} else if len(a.Notes) != 1 || !strings.Contains(notes, "line "+line+" of /") || !strings.Contains(notes, "/"+name+" ") {
				t.Errorf("%s: the note does not name line %s of %s: %q", c.name, line, name, a.Notes)
			}
			continue
		}
		if a.Damaged {
			t.Errorf("%s: an answer of a damaged line: %+v", c.name, a)
		}
		count, line, _ := strings.Cut(c.left, " ")
		if says := strings.Contains(notes, count+" damaged line(s) left out, the first is line "+line+" of /"); says != (c.left != "") || c.left == "" && strings.Contains(notes, "damaged") {
			t.Errorf("%s: the notes, want %q left out: %q", c.name, c.left, notes)
		}
		wantExit := 1
		if strings.HasPrefix(c.want, TimedMatch+" ") {
			wantExit = 0
		}
		if a.Answer != c.want || a.Exit != wantExit || a.Late != c.late {
			t.Errorf("%s: %q exit %d late %q, want %q late %q", c.name, a.Answer, a.Exit, a.Late, c.want, c.late)
		}
		if (wantExit == 0) != (a.Heading != "" && a.Stated != "" && a.Act != "") {
			t.Errorf("%s: the match fields: %+v", c.name, a)
		}
	}
}

func TestTimedHeading(t *testing.T) {
	other := userText(-50, "good morning to you all")
	checkTimed(t, []timedCase{
		{name: "a sound release", lines: []any{theBlock, theAct}, want: released},
		{name: "no act seen: the act is now", lines: []any{theBlock}, want: TimedMatch + " 2030-01-02T01:00:00Z 2030-01-02T01:30:00Z 2030-01-02T03:04:05Z"},
		{name: "a block for another decision", lines: []any{said(0, "m1", posted("DP-7-3", "01:30", optA, optB)), theAct}, want: TimedNoHeading},
		{name: "a block for a longer id", lines: []any{said(0, "m1", posted(dp+"1", "01:30", optA, optB)), theAct}, want: TimedNoHeading},
		{name: "the block in a code fence", lines: []any{said(0, "m1", "```\n"+posted(dp, "01:30", optA, optB)+"\n```"), theAct}, want: TimedNoHeading},
		{name: "the block after a closed fence", lines: []any{said(0, "m1", "```\nx\n```\n"+posted(dp, "01:30", optA, optB)), theAct}, want: released},
		{name: "a subagent's block", lines: []any{other, theBlock.with("isSidechain", true), theAct}, want: TimedNoHeading},
		{name: "a block in an SDK session", lines: []any{theBlock.with("entrypoint", "sdk-cli"), theAct}, want: TimedNoHeading},
		{name: "a block in a record of no entrypoint", lines: []any{theBlock.with("entrypoint", nil), theAct}, want: TimedNoHeading},
		{name: "a block in a turn that did not end", lines: []any{assistant(0, "m1", textBlock(posted(dp, "01:30", optA, optB))), theAct}, want: TimedNoHeading},
		{name: "the block as the operator's own words", lines: []any{userText(0, posted(dp, "01:30", optA, optB)), theAct}, want: TimedNoHeading},
		{name: "a heading with words after it", lines: []any{said(0, "m1", strings.Replace(posted(dp, "01:30", optA, optB), "unless you answer", "unless you answer me", 1)), theAct}, want: TimedNoHeading},
		{name: "a heading with a plain hyphen", lines: []any{said(0, "m1", strings.ReplaceAll(posted(dp, "01:30", optA, optB), dash, "-")), theAct}, want: TimedNoHeading},
		{name: "prose under the heading", lines: []any{said(0, "m1", posted(dp, "01:30", optA, "I would take A.", optB)), theAct}, want: TimedNoRecommendation},
		{name: "two recommended options", lines: []any{said(0, "m1", posted(dp, "01:30", optA, optB+" "+DecisionRecommended)), theAct}, want: TimedNoRecommendation},
		{name: "no recommended option", lines: []any{said(0, "m1", posted(dp, "01:30", "- A: ship it", optB)), theAct}, want: TimedNoRecommendation},
		{name: "nothing under the heading", lines: []any{said(0, "m1", posted(dp, "01:30")), theAct}, want: TimedNoRecommendation},
		{name: "numbered and lettered options", lines: []any{said(0, "m1", posted(dp, "01:30", "1. ship it "+DecisionRecommended, "b) hold it back", "", "* wait")), theAct}, want: released},
		{name: "a lower bound after the block", lines: []any{theBlock, theAct}, mod: func(q *TimedQuery) { q.Since = at(1) }, want: TimedNoHeading},
		{name: "a lower bound at the block", lines: []any{theBlock, theAct}, mod: func(q *TimedQuery) { q.Since = at(0) }, want: released},
		{name: "a lower bound that cannot be read", lines: []any{theBlock, theAct}, mod: func(q *TimedQuery) { q.Since = "last week" }, want: TimedNoHeading},
	})
}

func TestTimedClockAndAct(t *testing.T) {
	early := write(600, "w0", actedLit)
	checkTimed(t, []timedCase{
		{name: "the clock one second before the stated minute", lines: []any{theBlock}, now: 1799, want: TimedEarly + " 2030-01-02T01:00:00Z"},
		{name: "the clock at the stated minute", lines: []any{theBlock}, now: 1800, want: TimedMatch + " 2030-01-02T01:00:00Z 2030-01-02T01:30:00Z 2030-01-02T01:30:00Z"},
		{name: "stated 28 minutes on", lines: []any{said(0, "m1", posted(dp, "01:28", optA, optB)), theAct}, pending: pendingEntry(dp, "2030-01-02T01:28Z"), want: TimedEarly + " 2030-01-02T01:00:00Z"},
		{name: "stated 29 minutes on", lines: []any{said(0, "m1", posted(dp, "01:29", optA, optB)), theAct}, pending: pendingEntry(dp, "2030-01-02T01:29Z"),
			want: TimedMatch + " 2030-01-02T01:00:00Z 2030-01-02T01:29:00Z 2030-01-02T01:31:00Z"},
		{name: "stated 60 minutes on", lines: []any{said(0, "m1", posted(dp, "02:00", optA, optB)), write(3700, "w1", actedLit)}, pending: pendingEntry(dp, "2030-01-02T02:00Z"),
			want: TimedMatch + " 2030-01-02T01:00:00Z 2030-01-02T02:00:00Z 2030-01-02T02:01:40Z"},
		{name: "stated 61 minutes on", lines: []any{said(0, "m1", posted(dp, "02:01", optA, optB)), write(3700, "w1", actedLit)}, pending: pendingEntry(dp, "2030-01-02T02:01Z"), want: TimedEarly + " 2030-01-02T01:00:00Z"},
		{name: "stated a minute that is no time", lines: []any{said(0, "m1", posted(dp, "01:75", optA, optB)), theAct}, want: TimedEarly + " 2030-01-02T01:00:00Z"},
		{name: "a block seconds before midnight", lines: []any{said(82790, "m1", posted(dp, "00:30", optA, optB)), write(84700, "w1", actedLit)}, pending: pendingEntry(dp, "2030-01-03T00:30Z"), now: 90000,
			want: TimedMatch + " 2030-01-02T23:59:50Z 2030-01-03T00:30:00Z 2030-01-03T00:31:40Z"},
		{name: "the act before the stated minute", lines: []any{theBlock, early, theAct}, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "the act one second before", lines: []any{theBlock, write(1799, "w0", actedLit)}, want: TimedActedEarly + " 2030-01-02T01:29:59Z"},
		{name: "the act at the stated minute", lines: []any{theBlock, write(1800, "w0", actedLit)}, want: TimedMatch + " 2030-01-02T01:00:00Z 2030-01-02T01:30:00Z 2030-01-02T01:30:00Z"},
		{name: "a write before the block", lines: []any{write(-60, "w0", actedLit), theBlock, theAct}, want: released},
		{name: "a given act time before the stated minute", lines: []any{theBlock, theAct}, mod: func(q *TimedQuery) { q.ActedAt = at(600) }, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "a given act time that cannot be read", lines: []any{theBlock, theAct}, mod: func(q *TimedQuery) { q.ActedAt = "soon" }, want: TimedActedEarly + " soon"},
		{name: "a given act time after the seen act", lines: []any{theBlock, theAct}, mod: func(q *TimedQuery) { q.ActedAt = at(5000) }, want: released},
		{name: "a given act time and no act seen", lines: []any{theBlock}, mod: func(q *TimedQuery) { q.ActedAt = strings.TrimSuffix(at(2400), ".000Z") },
			want: TimedMatch + " 2030-01-02T01:00:00Z 2030-01-02T01:30:00Z 2030-01-02T01:40:00Z"},

		// What counts as the act.
		{name: "a read of the path is no act", lines: []any{theBlock, assistant(600, "m0", bash("r0", "cat "+actedLit+" | head -5")), theAct}, want: released},
		{name: "a write by a command the reader list does not know", lines: []any{theBlock, assistant(600, "m0", bash("r0", "mytool "+actedLit)), theAct}, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "a redirect into the path", lines: []any{theBlock, assistant(600, "m0", bash("r0", "echo x > "+actedLit)), theAct}, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "a write that failed", lines: []any{theBlock, early, userBlocks(601, toolError("w0", "refused")), theAct}, want: released},
		{name: "a write that succeeded", lines: []any{theBlock, early, userBlocks(601, toolResult("w0", "ok")), theAct}, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "a subagent's write", lines: []any{theBlock, early.with("isSidechain", true), theAct}, want: released},
		{name: "a write of a longer path", lines: []any{theBlock, write(600, "w0", actedLit+"-old"), theAct}, want: released},
		{name: "a read tool on the path", lines: []any{theBlock, assistant(600, "m0", toolUse("r0", "Read", obj{"file_path": "/w/" + actedLit})), theAct}, want: released},
		{name: "an edit of the path", lines: []any{theBlock, assistant(600, "m0", toolUse("r0", "Edit", obj{"file_path": "/w/" + actedLit})), theAct}, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "a notebook edit of the path", lines: []any{theBlock, assistant(600, "m0", toolUse("r0", "NotebookEdit", obj{"notebook_path": "/w/" + actedLit})), theAct}, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "two act literals, the other written early", lines: []any{theBlock, write(600, "w0", "notes/other.txt"), theAct},
			mod: func(q *TimedQuery) { q.ActedPath = []string{actedLit, "notes/other.txt"} }, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "two act literals, given in the other order", lines: []any{theBlock, write(600, "w0", "notes/other.txt"), theAct},
			mod: func(q *TimedQuery) { q.ActedPath = []string{"notes/other.txt", actedLit} }, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "one act literal, the other path written early", lines: []any{theBlock, write(600, "w0", "notes/other.txt"), theAct}, want: released},
	})
}

// A bound with no zone is the runner's local time, for the lower bound and for the given act time.
func TestTimedLocalZone(t *testing.T) {
	w, ctl := world(t)
	ctl.SetEnv("TZ", "America/New_York")
	dir := t.TempDir()
	file := filepath.Join(dir, "s.jsonl")
	put(t, file, jsonl(t, theBlock))
	pend := filepath.Join(dir, "pending.txt")
	put(t, pend, []byte(thePend))
	q := TimedQuery{Corpus: Corpus{Transcript: file}, ID: dp, Pending: []string{pend}}
	// 20:40 in New York on the 1st is 01:40Z on the 2nd, after the stated 01:30Z; read as UTC it is before.
	q.ActedAt = "2030-01-01T20:40:00"
	if a := Timed(w, q); a.Answer != TimedMatch+" 2030-01-02T01:00:00Z 2030-01-02T01:30:00Z 2030-01-02T01:40:00Z" {
		t.Errorf("a given act time with no zone: %+v", a)
	}
	q.ActedAt = "2030-01-01T20:40:00Z"
	if a := Timed(w, q); !strings.HasPrefix(a.Answer, TimedActedEarly+" ") {
		t.Errorf("the same digits in UTC: %+v", a)
	}
	// The block stands at 01:00Z. 20:30 in New York is 01:30Z, after it; 19:30 is 00:30Z, before it.
	q.ActedAt = at(1860)
	q.Since = "2030-01-01T20:30:00"
	if a := Timed(w, q); a.Exit != 1 {
		t.Errorf("a lower bound with no zone, after the block: %+v", a)
	}
	q.Since = "2030-01-01T19:30:00"
	if a := Timed(w, q); a.Exit != 0 {
		t.Errorf("a lower bound with no zone, before the block: %+v", a)
	}
}

// What the scan saw beside its answer: each block with the first act that did not fail before the next one, and each
// failed act with the time of its result.
func TestTimedFacts(t *testing.T) {
	again := said(600, "m2", posted(dp, "01:40", optA, optB))
	for _, c := range []struct {
		name           string
		lines          []any
		blocks, failed string
	}{
		{"no act", []any{theBlock}, at(0) + " -", ""},
		{"an act", []any{theBlock, write(300, "w0", actedLit), write(400, "w1", actedLit)}, at(0) + " " + at(300), ""},
		{"an act before the block put up again", []any{theBlock, write(300, "w0", actedLit), again}, at(600) + " -|" + at(0) + " " + at(300), ""},
		{"an act after it", []any{theBlock, again, write(700, "w0", actedLit)}, at(600) + " " + at(700) + "|" + at(0) + " -", ""},
		{"a failed act, then a good one", []any{theBlock, write(300, "w0", actedLit), userBlocks(310, toolError("w0", "refused")), write(400, "w1", actedLit), userBlocks(410, toolResult("w1", "ok"))},
			at(0) + " " + at(400), at(300) + " " + at(310)},
		{"a failed act whose result has no time", []any{theBlock, write(300, "w0", actedLit), userBlocks(310, toolError("w0", "refused")).with("timestamp", "soon")}, at(0) + " -", ""},
	} {
		a := runTimed(t, timedCase{lines: c.lines, pending: thePend})
		short := strings.NewReplacer(".000Z", "Z")
		if got := strings.Join(a.Blocks, "|"); got != short.Replace(c.blocks) {
			t.Errorf("%s: blocks %q, want %q", c.name, got, short.Replace(c.blocks))
		}
		if got := strings.Join(a.Failed, "|"); got != short.Replace(c.failed) {
			t.Errorf("%s: failed %q, want %q", c.name, got, short.Replace(c.failed))
		}
	}
}

// A failed result belongs to the call of its own id, compared byte for byte: an id that differs from the act's by one
// odd character marks nothing, and the same odd id marks its act.
func TestTimedFactsID(t *testing.T) {
	for name, odd := range map[string]string{"a NUL": "w0\x00", "a tab": "w0\t", "a line end": "w0\n", "a space": "w0 ", "a space that is not ASCII": "w0\u00a0",
		"a letter that is not ASCII": "ẃ0", "the mark for a byte that is no text": "w0\ufffd", "another case": "W0"} {
		for id, want := range map[string]string{"w0": at(300), odd: "-"} {
			a := runTimed(t, timedCase{lines: []any{theBlock, write(300, id, actedLit), userBlocks(310, toolError(odd, "refused"))}, pending: thePend})
			short := strings.NewReplacer(".000Z", "Z")
			if got := strings.Join(a.Blocks, "|"); got != short.Replace(at(0)+" "+want) {
				t.Errorf("%s, the act's id %q: blocks %q", name, id, got)
			}
			if got := len(a.Failed); got != map[string]int{"-": 1}[want] {
				t.Errorf("%s, the act's id %q: failed %q", name, id, a.Failed)
			}
		}
	}
}

// A block put up before second 600, a second one there that states 01:40, and the act at 01:41.
var (
	blockAgain    = said(600, "m2", posted(dp, "01:40", optA, optB))
	actAgain      = write(2460, "w2", actedLit)
	pendAgain     = pendingEntry(dp, "2030-01-02T01:40Z")
	releasedAgain = TimedMatch + " 2030-01-02T01:10:00Z 2030-01-02T01:40:00Z 2030-01-02T01:41:00Z"
)

// passing is a sound record that answers nothing.
func passing(s int) obj { return attachment(s, obj{"type": "hook_success"}) }

// cutLine is a record's line cut short after the first place it holds upTo.
func cutLine(t *testing.T, o obj, upTo string) string {
	t.Helper()
	line := string(jsonl(t, o))
	i := strings.Index(line, upTo)
	if i < 0 {
		t.Fatalf("the line does not hold %q", upTo)
	}
	return line[:i+len(upTo)]
}

const (
	cutReply  = `{"type":"user","message":{"role":"user","content":"no, take B`
	cutAsk    = `{"type":"assistant","message":{"id":"m8","content":[{"type":"tool_use","id":"q1","name":"AskUserQuestion","inp`
	cutResult = `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"w1","is_err`
)

// A match does not stand when a damaged line can have held what refuses it. Each row is a match when the line is not
// looked at, and TestTimedDamagedElsewhere holds its nearest neighbours.
func TestTimedDamagedInTheWindow(t *testing.T) {
	lostBlock := cutLine(t, said(100, "m1", posted(dp, "01:30", optA, optB)), "unless you answer")
	reply, answer := userText(300, "no, take B"), answered(900, "q1", `"Which one?"="the second"`)
	since := func(s int) func(q *TimedQuery) { return func(q *TimedQuery) { q.Since = at(s) } }
	checkTimed(t, []timedCase{
		// The line can stand in the window.
		{name: "the reply", lines: []any{theBlock, cutReply, theAct}, want: unchecked, lost: "2 s.jsonl"},
		{name: "a question, with its answer whole", lines: []any{theBlock, cutAsk, answer, theAct}, want: unchecked, lost: "2 s.jsonl"},
		{name: "an early write", lines: []any{theBlock, cutLine(t, write(600, "w0", actedLit), actedLit), theAct}, want: unchecked, lost: "2 s.jsonl"},
		{name: "an early write, and no act seen", lines: []any{theBlock, cutLine(t, write(600, "w0", actedLit), actedLit)}, want: unchecked, lost: "2 s.jsonl"},
		{name: "the reply, and the act's time given", lines: []any{theBlock, cutReply, passing(2400)}, mod: func(q *TimedQuery) { q.ActedAt = at(2400) }, want: unchecked, lost: "2 s.jsonl"},
		{name: "the last line, and no act seen", lines: []any{theBlock, passing(60), cutReply}, want: unchecked, lost: "3 s.jsonl"},
		{name: "the first line of another file", lines: []any{theBlock, theAct}, others: map[string][]any{"b.jsonl": {cutReply, passing(900)}}, want: unchecked, lost: "1 b.jsonl"},
		{name: "the only line of another file", lines: []any{theBlock, theAct}, others: map[string][]any{"b.jsonl": {cutReply}}, want: unchecked, lost: "1 b.jsonl"},
		{name: "a reply at the act's own second", lines: []any{theBlock, theAct, cutReply, userBlocks(1861, toolResult("w1", "ok"))}, want: unchecked, lost: "3 s.jsonl"},
		{name: "between two records out of order", lines: []any{theBlock, passing(2000), cutReply, passing(1010), theAct}, want: unchecked, lost: "3 s.jsonl"},
		{name: "a last line with no line end, and no act seen", lines: []any{theBlock}, cut: cutReply, want: unchecked, lost: "2 s.jsonl"},

		// The question of an answer in the window.
		{name: "a question before the block, its answer in the window", lines: []any{theBlock, theAct},
			others: map[string][]any{"b.jsonl": {cutAsk, passing(-4), answer}}, want: unchecked, lost: "1 b.jsonl"},

		// The first block, with a reply before the next one.
		{name: "the first block, and a reply", lines: []any{passing(-50), lostBlock, reply, blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block cut before its opening words, and a reply", lines: []any{passing(-50), `{"text":"` + dp + " " + dash + " proceeding on (Recommended) at 01:30Z", reply, blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the same, after an escaped line end", lines: []any{passing(-50), `{"text":"x\n` + dp + " " + dash + " proceeding on (Recommended) at 01:30Z", reply, blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block with its dashes escaped, and a reply", lines: []any{passing(-50), strings.ReplaceAll(lostBlock, dash, `\u2014`), reply, blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block below one of a longer id, and a reply", lines: []any{passing(-50), cutLine(t, said(100, "m1", posted(dp+"1", "01:30", optA, optB)+"\n"+posted(dp, "01:30", optA, optB)), "unless you answer\\n- A: ship it (Recommended)\\n- B: hold it back\\nDECISION PENDING "+dash+" "+dp+" "),
			reply, blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block with the reply written onto its line", lines: []any{passing(-50), lostBlock + strings.TrimSpace(string(jsonl(t, reply))), blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block with a queued message written onto its line",
			lines:   []any{passing(-50), lostBlock + strings.TrimSpace(string(jsonl(t, attachment(300, obj{"type": "queued_command", "prompt": "take B", "origin": obj{"kind": "human"}})))), blockAgain, actAgain},
			pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block with a reply on its line that quotes the heading", lines: []any{passing(-50), lostBlock + `{"type":"user","message":{"content":"for DECISION PENDING ` + dash + " " + dp + `: take B"}}`, blockAgain, actAgain},
			pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block, and a second damaged line", lines: []any{passing(-50), lostBlock, cutReply, blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block, and a damaged line in another file", lines: []any{passing(-50), lostBlock, blockAgain, actAgain},
			others: map[string][]any{"t.jsonl": {passing(100), cutReply, passing(200)}}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block, and an answer to no question held", lines: []any{passing(-50), lostBlock, answered(300, "q1", `"Which one?"="the second"`), blockAgain, actAgain}, pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},
		{name: "the first block at the lower bound, and a reply after it", lines: []any{passing(-50), lostBlock, passing(300), userText(400, "no, take B"), blockAgain, actAgain}, mod: since(300), pending: pendAgain, want: unchecked, lost: "2 s.jsonl"},

		// The error result of the act that ended the window.
		{name: "the act's result, then a reply and a second act", lines: []any{theBlock, theAct, passing(1870), cutResult, userText(1880, "no, take B"), write(1900, "w2", actedLit)}, want: unchecked, lost: "4 s.jsonl"},
		{name: "the act's result after a record of the act's own message", lines: []any{theBlock, theAct, assistant(1870, "m-w1", bash("b9", "ls")), cutResult, write(1900, "w2", actedLit)}, want: unchecked, lost: "4 s.jsonl"},
		{name: "the act's result, and a later message in another file", lines: []any{theBlock, theAct, passing(1870), passing(1871), cutResult, write(1900, "w2", actedLit)},
			others: map[string][]any{"b.jsonl": {passing(1880), passing(1881), assistant(1882, "m9", bash("b9", "ls"))}}, want: unchecked, lost: "5 s.jsonl"},
		{name: "the act's result after a subagent's record", lines: []any{theBlock, theAct, assistant(1870, "m9", bash("b9", "ls")).with("isSidechain", true), cutResult, write(1900, "w2", actedLit)}, want: unchecked, lost: "4 s.jsonl"},
		{name: "the act's result after a record that names no message", lines: []any{theBlock, theAct, assistant(1870, "", bash("b9", "ls")), cutResult, write(1900, "w2", actedLit)}, want: unchecked, lost: "4 s.jsonl"},
	})
}

// A damaged line that can have held nothing of the decision leaves the match as it is.
func TestTimedDamagedElsewhere(t *testing.T) {
	lostBlock := cutLine(t, said(100, "m1", posted(dp, "01:30", optA, optB)), "unless you answer")
	otherBlock := func(id string) string {
		return cutLine(t, said(100, "m1", posted(id, "01:30", optA, optB)), "unless you answer")
	}
	reply, answer := userText(300, "no, take B"), answered(900, "q1", `"Which one?"="the second"`)
	ok := func(id string) obj { return userBlocks(1870, toolResult(id, "ok")) }
	since := func(s int) func(q *TimedQuery) { return func(q *TimedQuery) { q.Since = at(s) } }
	untimed := passing(0).with("timestamp", nil)
	shell := []any{assistant(100, "m7", bash("b1", "set")), userBlocks(101, toolResult("b1", `"$x" = "y"`))}
	sdk := []any{cutReply, passing(-4)}
	for _, l := range shell {
		sdk = append(sdk, l.(obj).with("entrypoint", "sdk-cli"))
	}
	beside := func(lines ...any) map[string][]any { return map[string][]any{"b.jsonl": lines} }
	checkTimed(t, []timedCase{
		{name: "the first line, a record before the block after it", lines: []any{cutReply, passing(-5), theBlock, theAct}, want: released},
		{name: "directly above the block", lines: []any{passing(-5), cutReply, theBlock, theAct}, want: released},
		{name: "between records with no time, above the block", lines: []any{passing(-20), untimed, cutReply, untimed, passing(-10), theBlock, theAct}, want: released},
		{name: "in another file, before the block", lines: []any{theBlock, theAct}, others: beside(passing(-20), cutReply, passing(-10)), want: released},
		{name: "the last line of a file last written before the block", lines: []any{theBlock, theAct}, others: beside(passing(-10), cutReply), last: map[string]time.Time{"b.jsonl": t0.Add(-5 * time.Second)}, want: released},
		{name: "after the act, its result and a later record", lines: []any{theBlock, theAct, ok("w1"), passing(1900), cutReply}, want: released},
		{name: "a last line with no line end, after the act's result", lines: []any{theBlock, theAct, ok("w1")}, cut: cutReply, want: released},
		{name: "no damaged line, a subagent's record in the window", lines: []any{theBlock, passing(900).with("isSidechain", true), theAct}, want: released},
		{name: "in a file of a subagent's records alone", lines: []any{theBlock, theAct},
			others: beside(passing(100).with("isSidechain", true), cutReply, passing(200).with("isSidechain", true)), want: released},

		{name: "a block of a longer id, and a reply", lines: []any{passing(-50), otherBlock(dp + "1"), reply, blockAgain, actAgain}, pending: pendAgain, want: releasedAgain},
		{name: "a block of another decision, and a reply", lines: []any{passing(-50), otherBlock("DP-7-3"), reply, blockAgain, actAgain}, pending: pendAgain, want: releasedAgain},
		{name: "the write of the escalation entry, and a reply", lines: []any{passing(-50), cutLine(t, assistant(100, "m0", toolUse("e1", "Write", obj{"content": thePend, "file_path": "/w/x"})), "**Proceeds at:**"), reply, blockAgain, actAgain}, pending: pendAgain, want: releasedAgain},
		{name: "the first block, and no reply", lines: []any{passing(-50), lostBlock, blockAgain, actAgain}, pending: pendAgain, want: releasedAgain},
		{name: "the first block, and a damaged line above it", lines: []any{passing(-50), cutReply, lostBlock, blockAgain, actAgain}, pending: pendAgain, want: releasedAgain},
		{name: "the first block, and a damaged line after the act", lines: []any{passing(-50), lostBlock, blockAgain, actAgain, userBlocks(2461, toolResult("w2", "ok")), passing(2470), cutReply}, pending: pendAgain, want: releasedAgain},
		{name: "the first block, and a damaged line of another file before it", lines: []any{passing(-50), lostBlock, blockAgain, actAgain}, others: beside(passing(-100), cutReply, passing(-60)), pending: pendAgain, want: releasedAgain},
		{name: "the first block directly after a message", lines: []any{userText(-50, "go on, please"), lostBlock, blockAgain, actAgain}, pending: pendAgain, want: releasedAgain},
		{name: "the first block, and a message after the act", lines: []any{passing(-50), lostBlock, blockAgain, actAgain, userText(2500, "fine by me")}, pending: pendAgain, want: releasedAgain, late: at(2500)},
		{name: "a block put up again after the act, with a reply on its line", lines: []any{theBlock, theAct, ok("w1"), passing(1900), lostBlock + strings.TrimSpace(string(jsonl(t, reply)))}, want: released},
		{name: "the first block before the lower bound, and a reply after it", lines: []any{passing(-50), lostBlock, passing(300), userText(400, "no, take B"), blockAgain, actAgain}, mod: since(350), pending: pendAgain, want: releasedAgain},
		{name: "the first block, and a message before the lower bound", lines: []any{lostBlock, blockAgain, actAgain}, others: beside(userText(100, "go on, please")), mod: since(200), pending: pendAgain, want: releasedAgain},

		{name: "no damaged line, an answer to no question held", lines: []any{theBlock, theAct}, others: beside(passing(-4), answer), want: released},
		{name: "a shell call's result in the shape of an answer", lines: append(append([]any{passing(-10), cutReply, passing(-5), theBlock}, shell...), theAct), want: released},
		{name: "such a result in an SDK session", lines: []any{theBlock, theAct}, others: beside(sdk...), want: released},
		{name: "such a result of a call in a record with no time", lines: []any{theBlock, theAct},
			others: beside(cutReply, passing(-4), shell[0].(obj).with("timestamp", nil), shell[1]), want: released},
		{name: "an answer that names only another decision", lines: []any{theBlock, theAct}, others: beside(cutAsk, passing(-4), answered(900, "q1", `"Which one?"="for DP-7-9: take B"`)), want: released},
		{name: "an answer with no words", lines: []any{theBlock, theAct}, others: beside(cutAsk, passing(-4), answered(900, "q1", `"Which one?"=""`)), want: released},
		{name: "a damaged line below the answer", lines: []any{theBlock, theAct}, others: beside(passing(-4), answer, passing(1900), cutAsk), want: released},
		{name: "a damaged line in a third file", lines: []any{theBlock, theAct}, others: map[string][]any{"b.jsonl": {passing(-4), answer}, "a.jsonl": {cutAsk, passing(-4)}}, want: released},
		{name: "an answer after the act", lines: []any{theBlock, theAct}, others: beside(cutAsk, passing(-4), answered(2000, "q1", `"Which one?"="the second"`)), want: released},
		{name: "an answer before the block", lines: []any{theBlock, theAct}, others: beside(cutAsk, passing(-4), answered(-2, "q1", `"Which one?"="the second"`)), want: released},

		{name: "a failed act with its result, the next act with its own", lines: []any{theBlock, theAct, userBlocks(1861, toolError("w1", "refused")), write(1865, "w2", actedLit), ok("w2"), passing(1900), cutReply},
			want: strings.Replace(released, "01:31:00Z", "01:31:05Z", 1)},
		{name: "an act with no result, a later line of another file", lines: []any{theBlock, theAct}, others: beside(passing(1900), passing(1901), cutReply), want: released},
		{name: "an act with no result, a line after the next message", lines: []any{theBlock, theAct, assistant(1870, "m9", bash("b9", "ls")), cutReply}, want: released},
	})
}

// A refusal stays the refusal it is, and its notes say how many damaged lines it was taken without.
func TestTimedDamagedBesideARefusal(t *testing.T) {
	lostBlock := cutLine(t, theBlock, "unless you answer")
	checkTimed(t, []timedCase{
		{name: "the only block", lines: []any{passing(-5), lostBlock, theAct}, want: TimedNoHeading, left: "1 2"},
		{name: "every line", lines: []any{lostBlock, cutReply}, want: TimedNoRecords, left: "2 1"},
		{name: "a block with no options", lines: []any{said(0, "m1", posted(dp, "01:30")), cutReply, theAct}, want: TimedNoRecommendation, left: "1 2"},
		{name: "the error result of an early act", lines: []any{theBlock, write(600, "w1", actedLit), cutResult, theAct}, want: TimedActedEarly + " 2030-01-02T01:10:00Z", left: "1 3"},
		{name: "a reply that is whole", lines: []any{theBlock, cutReply, userText(900, "no, take B"), theAct}, want: TimedOperatorSpoke + " " + at(900), left: "1 2"},
		{name: "no escalation entry", lines: []any{theBlock, cutReply, theAct}, pending: "\n", want: TimedEntry, left: "1 2"},
	})
}

// The note of a match that could not be checked says what to do, and the verb gives no answer; the facts beside it are
// what they are with no damaged line.
func TestTimedDamagedNote(t *testing.T) {
	lines := []any{theBlock, write(300, "w0", actedLit), userBlocks(310, toolError("w0", "refused"))}
	sound := runTimed(t, timedCase{lines: append(append([]any{}, lines...), theAct), pending: thePend})
	lost := runTimed(t, timedCase{lines: append(append([]any{}, lines...), cutReply, theAct), pending: thePend})
	if sound.Exit != 0 || lost.Exit != 2 || len(lost.Failed) != 1 || !reflect.DeepEqual(sound.Blocks, lost.Blocks) || !reflect.DeepEqual(sound.Failed, lost.Failed) {
		t.Errorf("the facts: %+v, with no damaged line %+v", lost, sound)
	}
	const fix = "quote the operator; or, where the decision is still open, its act is not done and no later pass has run, put it up again under a new id."
	if n := lost.Notes[0]; !strings.HasPrefix(n, "line 4 of ") || !strings.HasSuffix(n, "/s.jsonl is damaged, and it can have held what refuses "+dp+". Fix: "+fix) {
		t.Errorf("the note: %q", n)
	}
	writing := runTimed(t, timedCase{lines: []any{theBlock}, cut: cutReply, pending: thePend})
	if n := writing.Notes[0]; !strings.HasPrefix(n, "run the command again: line 2 of ") || !strings.HasSuffix(n, fix) {
		t.Errorf("the note for a line still being written: %q", n)
	}
	// A caller of the verb gets both facts beside the exit.
	w, _ := world(t)
	dir := oneFile(t, append(append([]any{}, lines...), cutReply, theAct)...)
	pend := filepath.Join(dir, "pending.txt")
	put(t, pend, []byte(thePend))
	res := base.Call(w, VerbTimed, "--dir", dir, dp, "--acted-path", actedLit, "--pending", pend)
	if res.Exit != 2 || len(res.Printed) != 0 || !strings.HasPrefix(string(res.PrintedErr), "line 4 of "+dir+"/s.jsonl is damaged") || strings.Count(string(res.PrintedErr), "\n") != 1 {
		t.Errorf("the verb: exit %d printed %q, %q", res.Exit, res.Printed, res.PrintedErr)
	}
	for k, want := range map[string]string{"answer": "", "late": "", "heading": "", "stated": "", "act": "",
		"blocks": "2030-01-02T01:00:00Z 2030-01-02T01:31:00Z", "failed": "2030-01-02T01:05:00Z 2030-01-02T01:05:10Z"} {
		if res.Values[k] != want {
			t.Errorf("the verb: Values[%q] = %q, want %q", k, res.Values[k], want)
		}
	}
}

func TestTimedOperatorRecords(t *testing.T) {
	spoke := func(s int) string { return TimedOperatorSpoke + " " + at(s) }
	again := said(600, "m2", posted(dp, "01:40", optA, optB))
	againPend := pendingEntry(dp, "2030-01-02T01:40Z")
	lateAct := write(2460, "w1", actedLit)
	checkTimed(t, []timedCase{
		{name: "the operator typed inside the window", lines: []any{theBlock, userText(900, "hmm, wait a moment"), theAct}, want: spoke(900)},
		{name: "the operator typed before the block", lines: []any{userText(-5, "hmm, wait a moment"), theBlock, theAct}, want: released},
		{name: "the operator typed at the block's own second", lines: []any{theBlock, userText(0, "hmm, wait a moment"), theAct}, want: released},
		{name: "the operator typed at the act's own second", lines: []any{theBlock, userText(1860, "hmm, wait a moment"), theAct}, want: spoke(1860)},
		{name: "the operator typed after the act", lines: []any{theBlock, theAct, userText(2000, "fine by me, thanks")}, want: released, late: at(2000)},
		{name: "two late records: the first is named", lines: []any{theBlock, theAct, userText(2000, "fine by me, thanks"), userText(2100, "and the next?")}, want: released, late: at(2000)},
		{name: "an answer naming this decision", lines: []any{theBlock, userText(900, "for "+strings.ToLower(dp)+": take B"), theAct}, want: spoke(900)},
		{name: "a record naming only another decision", lines: []any{theBlock, userText(900, "for DP-7-9: take B"), theAct}, want: released},
		{name: "a record naming this and another", lines: []any{theBlock, userText(900, "DP-7-9 and "+dp+": take B"), theAct}, want: spoke(900)},
		{name: "a record naming a longer id only", lines: []any{theBlock, userText(900, "for "+dp+"5: take B"), theAct}, want: released},
		{name: "a bare resume command", lines: []any{theBlock, typedCommand(900, SkillPipeline, "resume"), theAct}, want: released},
		{name: "a bare handoff command", lines: []any{theBlock, typedCommand(900, SkillPipeline, "handoff"), theAct}, want: released},
		{name: "a resume command that says more", lines: []any{theBlock, typedCommand(900, SkillPipeline, "resume but take B"), theAct}, want: spoke(900)},
		{name: "a resume command queued mid-turn", lines: []any{theBlock, attachment(900, obj{"type": "queued_command", "prompt": "/" + SkillPipeline + " resume", "origin": obj{"kind": "human"}}), theAct}, want: released},
		{name: "words queued mid-turn", lines: []any{theBlock, attachment(900, obj{"type": "queued_command", "prompt": "take B instead", "origin": obj{"kind": "human"}}), theAct}, want: spoke(900)},
		{name: "an answer to a question", lines: []any{theBlock, question(800, "q1"), answered(900, "q1", `"Which one?"="the second"`), theAct}, want: spoke(900)},
		{name: "a teammate's message", lines: []any{theBlock, userText(900, "x "+realOrigin(t).TeammateTag+">take B"), theAct}, want: released},
		{name: "a subagent's record", lines: []any{theBlock, userText(900, "take B").with("isSidechain", true), theAct}, want: released},

		// The block put up again after a reply: the window still opens at the FIRST block.
		{name: "a reply between two blocks", lines: []any{theBlock, userText(300, "hmm, wait a moment"), again, lateAct}, pending: againPend, want: spoke(300)},
		{name: "no reply between two blocks", lines: []any{theBlock, again, lateAct}, pending: againPend,
			want: TimedMatch + " 2030-01-02T01:10:00Z 2030-01-02T01:40:00Z 2030-01-02T01:41:00Z"},
		{name: "a reply before the first of two blocks", lines: []any{userText(-5, "hmm, wait a moment"), theBlock, again, lateAct}, pending: againPend,
			want: TimedMatch + " 2030-01-02T01:10:00Z 2030-01-02T01:40:00Z 2030-01-02T01:41:00Z"},
		{name: "a reply after a first block that had no options", lines: []any{said(0, "m1", posted(dp, "01:30")), userText(300, "hmm, wait a moment"), again, lateAct}, pending: againPend, want: spoke(300)},

		// The failure given is the first in the fixed order, whatever the transcript's order.
		{name: "acted early and the operator spoke", lines: []any{theBlock, userText(300, "hmm, wait a moment"), write(600, "w0", actedLit)}, want: TimedActedEarly + " 2030-01-02T01:10:00Z"},
		{name: "the operator spoke and no entry", lines: []any{theBlock, userText(300, "hmm, wait a moment"), theAct}, pending: "\n", want: spoke(300)},
		{name: "an unbound block beside an early one", lines: []any{said(0, "m1", posted(dp, "01:10", optA, optB)), said(60, "m2", posted(dp, "01:20", optA, optB+" for pass-3")), theAct},
			mod: func(q *TimedQuery) { q.Binds = []string{"pass-3"} }, pending: pendingEntry(dp, "2030-01-02T01:31Z"), want: TimedUnbound + " pass-3"},
	})
}

// A history entry quoted in a message names no decision for it: the ids counted are those of the operator's own lines.
func TestTimedQuotedHistory(t *testing.T) {
	const id = "DP-9-1"
	entry := func(at, tag string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: at + " -- (typed)", Before: []string{"- Session: s", "- Pending decision: " + tag}, Body: "keep it"})
	}
	other := entry("2030-01-01T00:00:00Z", "DP-9-2")
	mine := entry("2030-01-01T00:00:01Z", id)
	unrecorded := entry("2030-01-01T00:00:02Z", "DP-9-2")
	stop := "no, stop that\n" + other
	// An entry on record in the answers history alone.
	answer := record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-01T00:00:03Z -- AskUserQuestion", Before: []string{"- Session: s"},
		After: []string{"- Question (lead-authored, NOT covered by the hash): DP-9-2: which way?"}, Body: "keep it"})
	msg := func(text string) []any {
		return []any{said(0, "m1", posted(id, "01:30", optA, optB)), userText(900, text), theAct}
	}
	queued := []any{said(0, "m1", posted(id, "01:30", optA, optB)),
		attachment(900, obj{"type": "queued_command", "prompt": stop, "origin": obj{"kind": "human"}}), theAct}
	command := []any{said(0, "m1", posted(id, "01:30", optA, optB)), typedCommand(900, SkillPipeline, strings.ReplaceAll(stop, "\n", `\n`)), theAct}
	spoke := TimedOperatorSpoke + " " + at(900)
	pend := pendingEntry(id, "2030-01-02T01:30Z")

	w, ctl := world(t)
	log := record.HistoryRequestsPath(w)
	put(t, log, []byte(other+mine))
	put(t, record.HistoryAnswersPath(w), []byte(answer))
	for _, c := range []struct {
		name  string
		lines []any
		want  string
	}{
		{"own words over an entry of another decision", msg(stop), spoke},
		{"own words over a picked answer", msg("no, stop that\n" + answer), spoke},
		{"own words that name another decision", msg("for DP-9-2: no, stop that\n" + other), released},
		{"own words that name another decision over an entry of this one", msg("for DP-9-2: no, stop that\n" + mine), released},
		{"the entry alone", msg(other), released},
		{"own words over an entry that is not on record", msg("no, stop that\n" + unrecorded), released},
		{"a command's arguments", command, spoke},
		{"queued mid-turn", queued, spoke},
	} {
		a := timedIn(t, w, ctl, timedCase{lines: c.lines, pending: pend, mod: func(q *TimedQuery) { q.ID = id }})
		exit := 1
		if c.want == released {
			exit = 0
		}
		if a.Answer != c.want || a.Exit != exit || a.Late != "" || a.Damaged {
			t.Errorf("%s: %+v, want %q", c.name, a, c.want)
		}
	}

	w, ctl = world(t)
	log = record.HistoryRequestsPath(w)
	if err := os.MkdirAll(log, 0o755); err != nil {
		t.Fatal(err)
	}
	mod := func(q *TimedQuery) { q.ID = id }
	a := timedIn(t, w, ctl, timedCase{lines: msg(stop), pending: pend, mod: mod})
	note := log + " cannot be read, and a message at " + at(900) + " may answer " + id + ". Fix: make that file readable, then run the command again."
	if a.Exit != 2 || !a.Damaged || a.Answer != "" || len(a.Notes) != 1 || !strings.Contains(a.Notes[0], note) {
		t.Errorf("a history that cannot be read: %+v", a)
	}
	a = timedIn(t, w, ctl, timedCase{lines: msg("for DP-9-2: go ahead"), pending: pend, mod: mod})
	if a.Exit != 0 || a.Damaged || a.Answer != released {
		t.Errorf("a history that cannot be read, a message that can hold no quote: %+v", a)
	}
	a = timedIn(t, w, ctl, timedCase{lines: msg("no, stop that"), pending: pend, mod: mod})
	if a.Exit != 1 || a.Damaged || a.Answer != spoke {
		t.Errorf("a history that cannot be read, a message with no id: %+v", a)
	}
}

func TestTimedBinds(t *testing.T) {
	bind := func(plain, badged []string) func(q *TimedQuery) {
		return func(q *TimedQuery) { q.Binds, q.BindsBadged = plain, badged }
	}
	withText := func(under ...string) []any {
		return []any{said(0, "m1", "About pass-3 and KIND-A.\n"+posted(dp, "01:30", under...)), theAct}
	}
	two := "Two decisions.\n" + posted("DP-7-1", "01:30", "- A: take alpha "+DecisionRecommended, "- B: drop alpha") + "\n\n" +
		posted(dp, "01:30", "- A: take beta "+DecisionRecommended, "- B: drop beta")
	both := pendingEntry("DP-7-1", "2030-01-02T01:30Z") + thePend
	first := func(plain []string) func(q *TimedQuery) {
		return func(q *TimedQuery) { q.ID, q.Binds = "DP-7-1", plain }
	}
	checkTimed(t, []timedCase{
		{name: "a bind in the text before the heading", lines: withText(optA, optB), mod: bind([]string{"pass-3"}, nil), want: released},
		{name: "a bind found only inside a longer token", lines: []any{said(0, "m1", "About pass-31.\n"+posted(dp, "01:30", optA, optB)), theAct}, mod: bind([]string{"pass-3"}, nil), want: TimedUnbound + " pass-3"},
		{name: "the id inside a longer id", lines: withText(optA, optB), mod: bind([]string{"DP-7"}, nil), want: TimedUnbound + " DP-7"},
		{name: "two binds, the second missing", lines: withText(optA, optB), mod: bind([]string{"pass-3", "pass-4"}, nil), want: TimedUnbound + " pass-4"},
		{name: "a badged bind on the recommended line", lines: withText(optA+" KIND-A", optB), mod: bind(nil, []string{"KIND-A"}), want: released},
		{name: "a badged bind on another line", lines: withText(optA, optB+" KIND-A"), mod: bind(nil, []string{"KIND-A"}), want: TimedUnbound + " KIND-A"},
		{name: "a badged bind only before the heading", lines: withText(optA, optB), mod: bind(nil, []string{"KIND-A"}), want: TimedUnbound + " KIND-A"},
		{name: "a badged bind inside a longer token", lines: withText(optA+" KIND-AB", optB), mod: bind(nil, []string{"KIND-A"}), want: TimedUnbound + " KIND-A"},

		// One block, two decisions: each is judged on its own part.
		{name: "the second decision, its own text", lines: []any{said(0, "m1", two), theAct}, pending: both, mod: bind([]string{"beta"}, []string{"beta"}), want: released},
		{name: "the second decision, the first one's text", lines: []any{said(0, "m1", two), theAct}, pending: both, mod: bind([]string{"alpha"}, nil), want: TimedUnbound + " alpha"},
		{name: "the second decision, the text before the first", lines: []any{said(0, "m1", two), theAct}, pending: both, mod: bind([]string{"Two"}, nil), want: TimedUnbound + " Two"},
		{name: "the first decision, its own text", lines: []any{said(0, "m1", two), theAct}, pending: both, mod: first([]string{"alpha", "Two"}), want: released},
		{name: "the first decision, the second one's text", lines: []any{said(0, "m1", two), theAct}, pending: both, mod: first([]string{"beta"}), want: TimedUnbound + " beta"},
		{name: "the first decision, the text after the second", lines: []any{said(0, "m1", two+"\nThat is all, gamma."), theAct}, pending: both, mod: first([]string{"gamma"}), want: TimedUnbound + " gamma"},
	})
}

func TestBounded(t *testing.T) {
	for _, c := range []struct {
		text, lit string
		want      bool
	}{
		{"for DP-1-1 now", "DP-1-1", true},
		{"DP-1-1", "DP-1-1", true},
		{"DP-1-12", "DP-1-1", false},
		{"DP-1-12 and DP-1-1", "DP-1-1", true},
		{"XDP-1-1", "DP-1-1", false},
		{"x_DP-1-1", "DP-1-1", false},
		{"a.DP-1-1", "DP-1-1", false},
		{"a-DP-1-1", "DP-1-1", false},
		{"(DP-1-1)", "DP-1-1", true},
		{"DP-1-1.", "DP-1-1", true},
		{"DP-1-1. Next", "DP-1-1", true},
		{"DP-1-1.5", "DP-1-1", false},
		{"DP-1-1.md", "DP-1-1", false},
		{"DP-1-1_x", "DP-1-1", false},
		{"DP-1-1-x", "DP-1-1", false},
		{"DP-1-1", "", false},
		{"", "DP-1-1", false},
	} {
		if bounded(c.text, c.lit) != c.want {
			t.Errorf("bounded(%q, %q) = %v", c.text, c.lit, !c.want)
		}
	}
}

func TestTimedPendingEntry(t *testing.T) {
	lines := []any{theBlock, theAct}
	checkTimed(t, []timedCase{
		{name: "no entry", lines: lines, pending: "\n", want: TimedEntry},
		{name: "an entry for another decision", lines: lines, pending: pendingEntry("DP-7-3", "2030-01-02T01:30Z"), want: TimedEntry},
		{name: "an entry for a longer id", lines: lines, pending: pendingEntry(dp+"1", "2030-01-02T01:30Z"), want: TimedEntry},
		{name: "two entries", lines: lines, pending: thePend + thePend, want: TimedEntry},
		{name: "two entries, the second unsound", lines: lines, pending: thePend + pendingEntry(dp, "2030-01-02T01:45Z"), want: TimedEntry},
		{name: "two entries, the second still open", lines: lines, pending: thePend + strings.Replace(thePend, "DECIDED_AUTONOMOUSLY", "OPEN", 1), want: TimedEntry},
		{name: "two entries, the first reversed", lines: lines, pending: pendingEntry(dp, "2030-01-02T01:30Z", "**Reversed:** by the operator") + thePend, want: TimedEntry},
		{name: "one entry beside another decision's", lines: lines, pending: pendingEntry("DP-7-3", "2030-01-02T01:45Z") + thePend, want: released},
		{name: "a reversed entry", lines: lines, pending: pendingEntry(dp, "2030-01-02T01:30Z", "**Reversed:** by the operator"), want: TimedEntry},
		{name: "an entry the operator decided", lines: lines, pending: strings.Replace(thePend, "source: recommendation", "source: operator", 1), want: TimedEntry},
		{name: "an entry still open", lines: lines, pending: strings.Replace(thePend, "DECIDED_AUTONOMOUSLY", "OPEN", 1), want: TimedEntry},
		{name: "an entry whose status says more", lines: lines, pending: strings.Replace(thePend, "DECIDED_AUTONOMOUSLY", "DECIDED_AUTONOMOUSLY (late)", 1), want: TimedEntry},
		{name: "an entry that proceeds a minute later", lines: lines, pending: pendingEntry(dp, "2030-01-02T01:31Z"), want: TimedEntry},
		{name: "an entry that proceeds a day later", lines: lines, pending: pendingEntry(dp, "2030-01-03T01:30Z"), want: TimedEntry},
		{name: "an entry with no time", lines: lines, pending: strings.Replace(thePend, "**Proceeds at:**", "**Proceeds:**", 1), want: TimedEntry},
		{name: "an entry with a time that cannot be read", lines: lines, pending: pendingEntry(dp, "half past one"), want: TimedEntry},
		{name: "an entry with seconds and no zone", lines: lines, pending: pendingEntry(dp, "2030-01-02T01:30:45"), want: released},
		{name: "an entry with another zone", lines: lines, pending: pendingEntry(dp, "2030-01-01T20:30-05:00"), want: released},
		{name: "an entry under a third-level heading", lines: lines, pending: "#" + thePend, want: released},
		{name: "a reversal under a subheading of the entry", lines: lines, pending: thePend + "### Follow-up\n**Reversed:** 2030-01-02T02:00:00Z by the operator\n", want: TimedEntry},
		{name: "a subheading that reverses nothing", lines: lines, pending: thePend + "### Follow-up\nThe operator read it.\n", want: released},
		{name: "a reversal under the next entry's subheading", lines: lines, pending: thePend + pendingEntry("DP-7-3", "2030-01-02T01:45Z") + "### Follow-up\n**Reversed:** by the operator\n", want: released},
		{name: "a subheading that is a second entry for the decision", lines: lines, pending: thePend + "#" + thePend, want: TimedEntry},
		{name: "two third-level entries for the decision under one heading", lines: lines, pending: "## Sprint 7\n\n#" + thePend + "#" + pendingEntry(dp, "2030-01-02T01:45Z"), want: TimedEntry},
		{name: "an entry not decided, above another decision's sound one", lines: lines,
			pending: "## ESC for " + dp + "\n**Status:** HARD_BLOCK\n**Veto window:** " + dp + " posted to the operator\n\n#" + pendingEntry("DP-7-3", "2030-01-02T01:30Z"), want: TimedEntry},
		{name: "a reversal under a subheading whose window line names no decision", lines: lines,
			pending: thePend + "### Follow-up\n**Veto window:** closed by the operator's reply\n**Reversed:** 2030-01-02T02:00:00Z\n", want: TimedEntry},
		{name: "a subheading whose window line names no decision and reverses nothing", lines: lines,
			pending: thePend + "### Follow-up\n**Veto window:** closed by the operator's reply\n", want: released},
		{name: "an entry not decided, above a subheading that is", lines: lines,
			pending: strings.Replace(thePend, "DECIDED_AUTONOMOUSLY", "HARD_BLOCK", 1) + "### Another call\n**Status:** DECIDED_AUTONOMOUSLY\n**Context:** a lint rule\n", want: TimedEntry},
		{name: "an entry whose minute stands only under a subheading", lines: lines,
			pending: strings.Replace(thePend, "**Proceeds at:** 2030-01-02T01:30Z\n", "", 1) + "### Timing\n**Proceeds at:** 2030-01-02T01:30Z\n", want: TimedEntry},
		{name: "a reversal under a subheading below another decision's entry", lines: lines,
			pending: thePend + "#" + pendingEntry("DP-7-3", "2030-01-02T01:45Z") + "### Follow-up on " + dp + "\n**Reversed:** by the operator\n", want: TimedEntry},
		{name: "a reversal on the heading line's own section, above the entry", lines: lines,
			pending: "## Sprint 7\n**Reversed:** all of these\n\n#" + thePend, want: TimedEntry},
		// A reversal anywhere between one second-level heading and the next refuses, whoever it names.
		{name: "another decision's reversed entry at the third level below", lines: lines, pending: thePend + "#" + pendingEntry("DP-7-3", "2030-01-02T01:45Z", "**Reversed:** by the operator"), want: TimedEntry},
		{name: "another decision's reversed entry under its own second-level heading", lines: lines, pending: thePend + pendingEntry("DP-7-3", "2030-01-02T01:45Z", "**Reversed:** by the operator"), want: released},
		{name: "a reversal under a subheading whose window line names another decision", lines: lines,
			pending: thePend + "### Follow-up\n**Veto window:** closed with DP-7-9\n**Reversed:** 2030-01-02T02:00:00Z\n", want: TimedEntry},
		{name: "a reversal under a subheading whose window line names a file of the decision", lines: lines,
			pending: thePend + "### Follow-up\n**Veto window:** closed, see " + dp + ".md\n**Reversed:** 2030-01-02T02:00:00Z\n", want: TimedEntry},
		{name: "a reversal before the first heading, above a third-level entry", lines: lines, pending: "# Pending\n**Reversed:** all of these\n\n#" + thePend, want: TimedEntry},
		{name: "a reversal before the first heading, above a second-level entry", lines: lines, pending: "# Pending\n**Reversed:** all of these\n\n" + thePend, want: released},
		// The shell read a second-level heading's own text as the entry's first line.
		{name: "a reversal written on the entry's heading line", lines: lines, pending: "## **Reversed:** by the operator\n" + pendBody, want: TimedEntry},
		{name: "a minute written on the entry's heading line", lines: lines, pending: "## **Proceeds at:** 2030-01-02T01:45Z\n" + pendBody, want: TimedEntry},
		{name: "the decision's window written on the next heading line", lines: lines, pending: thePend + "## **Veto window:** " + dp + "\n", want: TimedEntry},
		{name: "another decision's window written on the next heading line", lines: lines, pending: thePend + "## **Veto window:** DP-7-3\n", want: released},
		// The shell cut an entry at a second-level heading after a carriage return or a line separator too.
		{name: "a heading after a carriage return inside the entry", lines: lines, pending: strings.Replace(thePend, "\n**Veto window:**", "\r## cut\n**Veto window:**", 1), want: TimedEntry},
		{name: "a heading after a line separator inside the entry", lines: lines, pending: strings.Replace(thePend, "\n**Veto window:**", "\u2028## cut\n**Veto window:**", 1), want: TimedEntry},
		{name: "a heading after a paragraph separator inside the entry", lines: lines, pending: strings.Replace(thePend, "\n**Veto window:**", "\u2029## cut\n**Veto window:**", 1), want: TimedEntry},
		{name: "a carriage return inside the entry and no heading after it", lines: lines, pending: strings.Replace(thePend, "\n**Veto window:**", "\r# cut\n**Veto window:**", 1), want: released},
		{name: "a file with carriage returns before its line ends", lines: lines, pending: strings.ReplaceAll(thePend, "\n", "\r\n"), want: released},
		{name: "the stated minute is another decision's, the entry's own is later", lines: lines, pending: "## Sprint 7\n\n#" + pendingEntry("DP-7-3", "2030-01-02T01:30Z") + "#" + pendingEntry(dp, "2030-01-02T01:45Z"), want: TimedEntry},
		{name: "an entry with no heading above it", lines: lines, pending: pendBody, want: TimedEntry},
		{name: "an entry with no heading above it, and a second under a heading", lines: lines, pending: pendBody + thePend, want: TimedEntry},
		{name: "a title before the first heading", lines: lines, pending: "# Pending\n\nNotes.\n\n#" + thePend, want: released},
		// The first minute stated between two second-level headings is the group's, as the shell took it.
		{name: "below another decision's third-level entry with another minute", lines: lines, pending: "## Sprint 7\n\n#" + pendingEntry("DP-7-3", "2030-01-02T01:45Z") + "#" + thePend, want: TimedEntry},
		{name: "above another decision's third-level entry with another minute", lines: lines, pending: "## Sprint 7\n\n#" + thePend + "#" + pendingEntry("DP-7-3", "2030-01-02T01:45Z"), want: released},
		{name: "below another decision's third-level entry with the same minute", lines: lines, pending: "## Sprint 7\n\n#" + pendingEntry("DP-7-3", "2030-01-02T01:30Z") + "#" + thePend, want: released},
		{name: "a reversal under a subheading that opens the next file", lines: lines, mod: func(q *TimedQuery) {
			second := filepath.Join(filepath.Dir(q.Transcript), "archive.txt")
			put(t, second, []byte("### Follow-up\n**Reversed:** by the operator\n"))
			q.Pending = append(q.Pending, second)
		}, want: released},
		{name: "an entry with a space for the T", lines: lines, pending: pendingEntry(dp, "2030-01-02 01:30Z"), want: released},
		{name: "the id named outside the window line", lines: lines, pending: strings.Replace(thePend, "**Veto window:** "+dp, "**Veto window:** none; see "+dp+"9 and\n**Note:** "+dp, 1), want: TimedEntry},
		{name: "no pending file", lines: lines, mod: func(q *TimedQuery) { q.Pending = []string{filepath.Join(filepath.Dir(q.Transcript), "none.txt")} }, want: TimedEntry},
	})
	// With no file named, the project's two escalation files are read.
	w, _ := world(t)
	file := filepath.Join(t.TempDir(), "s.jsonl")
	put(t, file, jsonl(t, lines...))
	q := TimedQuery{Corpus: Corpus{Transcript: file}, ID: dp, ActedPath: []string{actedLit}}
	if a := Timed(w, q); a.Answer != TimedEntry {
		t.Errorf("no escalation file: %+v", a)
	}
	put(t, record.DecPendingPaths(w)[1], []byte(thePend))
	if a := Timed(w, q); a.Answer != released {
		t.Errorf("the archive file: %+v", a)
	}
	put(t, record.DecPendingPaths(w)[0], []byte(thePend))
	if a := Timed(w, q); a.Answer != TimedEntry {
		t.Errorf("the entry in both files: %+v", a)
	}
}

func TestTimedCouldNotAsk(t *testing.T) {
	const gone = "5e55-gone"
	other := userText(5, "good morning to you all")
	stamp := strings.Replace(at(10), ".000Z", "Z", 1)
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		for name, c := range map[string]struct {
			lines   []any
			history func(w base.World) string
			entry   string
			onDisk  bool
			want    string
		}{
			"no records":                      {nil, nil, "", false, TimedNoRecords},
			"a subagent's records only":       {[]any{theBlock.with("isSidechain", true)}, nil, "", false, TimedNoRecords},
			"records and no block":            {[]any{other}, nil, "", false, TimedNoHeading},
			"pruned, by the answers history":  {[]any{other}, record.HistoryAnswersPath, entry(stamp+" -- AskUserQuestion", gone, true, "take B for "+dp), false, TimedPruned},
			"pruned, by the requests history": {[]any{other}, record.HistoryRequestsPath, entry(stamp+" -- /status", gone, false, dp+": take B"), false, TimedPruned},
			"a history naming a longer id":    {[]any{other}, record.HistoryRequestsPath, entry(stamp+" -- /status", gone, false, dp+"7: take B"), false, TimedNoHeading},
			"its transcript on disk":          {[]any{other}, record.HistoryRequestsPath, entry(stamp+" -- /status", gone, false, dp+": take B"), true, TimedNoHeading},
			"a block and a pruned session":    {[]any{theBlock, theAct}, record.HistoryRequestsPath, entry(stamp+" -- /status", gone, false, dp+": take B"), false, TimedEntry},
		} {
			w, _ := world(t, opt...)
			dir := t.TempDir()
			file := filepath.Join(dir, "s.jsonl")
			put(t, file, jsonl(t, c.lines...))
			if c.history != nil {
				put(t, c.history(w), []byte(c.entry))
			}
			if c.onDisk {
				put(t, filepath.Join(dir, gone+".jsonl"), jsonl(t, other))
			}
			a := Timed(w, TimedQuery{Corpus: Corpus{Transcript: file}, ID: dp, Pending: []string{filepath.Join(dir, "none.txt")}})
			if a.Answer != c.want || a.Exit != 1 {
				t.Errorf("%s: %q exit %d, want %q: %v", name, a.Answer, a.Exit, c.want, a.Notes)
			}
		}
		// Over a directory: a lower bound that leaves no member is a plain no; an empty member is not.
		w, _ := world(t, opt...)
		dir := oneFile(t)
		if a := Timed(w, TimedQuery{Corpus: Corpus{Dir: dir}, ID: dp}); a.Answer != TimedNoRecords {
			t.Errorf("a directory of one empty member: %+v", a)
		}
		if a := Timed(w, TimedQuery{Corpus: Corpus{Dir: dir}, ID: dp, Since: "2031-01-01T00:00:00Z"}); a.Answer != TimedNoHeading {
			t.Errorf("a lower bound after every member: %+v", a)
		}
		if a := Timed(w, TimedQuery{Corpus: Corpus{Dir: corpus(t, nil)}, ID: dp}); a.Answer != TimedNoHeading {
			t.Errorf("an empty directory: %+v", a)
		}
		// A corpus that cannot be read is "could not ask" whatever the bound says; a readable one with the
		// same bound is a plain no.
		if a := Timed(w, TimedQuery{Corpus: Corpus{Dir: filepath.Join(dir, "none")}, ID: dp, Since: "bad"}); a.Exit != 2 {
			t.Errorf("no such directory, a bound that cannot be read: %+v", a)
		}
		if a := Timed(w, TimedQuery{Corpus: Corpus{Dir: dir}, ID: dp, Since: "bad"}); a.Exit != 1 || a.Answer != TimedNoHeading {
			t.Errorf("a bound that cannot be read: %+v", a)
		}
	}
}

func TestTimedVerb(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, c := world(t, opt...)
		dir := t.TempDir()
		file := filepath.Join(dir, "s.jsonl")
		put(t, file, jsonl(t, said(0, "m1", "For pass-3.\n"+posted(dp, "01:30", optA+" KIND-A", optB)), theAct, userText(2000, "fine by me, thanks")))
		pend := filepath.Join(dir, "pending.txt")
		put(t, pend, []byte(thePend))
		args := []string{"--transcript", file, dp, "--binds", "pass-3", "--binds", dp, "--binds-badged", "KIND-A",
			"--acted-path", "notes/other.txt", "--acted-path", actedLit, "--pending", filepath.Join(dir, "none.txt"), "--pending", pend}
		res := TimedVerb(w, args)
		if res.Exit != 0 || c.Stdout() != released+"\n"+TimedLateRecord+" "+at(2000)+"\n" || c.Stderr() != "timed: scanned 1 transcript(s) from "+file+"\n" {
			t.Fatalf("a release: exit %d stdout %q stderr %q", res.Exit, c.Stdout(), c.Stderr())
		}
		for k, want := range map[string]string{"answer": released, "late": at(2000), "heading": "2030-01-02T01:00:00Z", "stated": "2030-01-02T01:30:00Z", "act": "2030-01-02T01:31:00Z"} {
			if res.Values[k] != want {
				t.Errorf("Values[%q] = %q, want %q", k, res.Values[k], want)
			}
		}
		// The clock is the World's: moving it moves the answer, and nothing else does.
		c.SetNow(t0.Add(20 * time.Minute))
		c.SetEnv("AI_DLC_NOW", "2031-01-01T00:00:00Z")
		c.SetEnv("AI_DLC_TIMED_NOW", "2031-01-01T00:00:00Z")
		if res := TimedVerb(w, args); res.Exit != 1 || res.Values["answer"] != TimedEarly+" 2030-01-02T01:00:00Z" || res.Values["heading"] != "" {
			t.Errorf("the clock before the stated minute: exit %d %v", res.Exit, res.Values)
		}
		// The same over the directory, with a lower bound, as the caller of a closed decision sends it.
		w, c = world(t, opt...)
		res = TimedVerb(w, []string{"--dir", dir, dp, "--since", "2029-12-26T00:00:00Z", "--acted-path", actedLit, "--pending", pend})
		if res.Exit != 0 || res.Values["answer"] != released || c.Stderr() != "timed: scanned 1 transcript(s) from "+dir+"\n" {
			t.Errorf("over the directory: exit %d %v %q", res.Exit, res.Values, c.Stderr())
		}
		for name, bad := range map[string][]string{
			"no corpus flag":        {dp},
			"both corpus flags":     {"--transcript", file, "--dir", dir, dp},
			"no id":                 {"--transcript", file},
			"two ids":               {"--transcript", file, dp, "DP-7-3"},
			"an id of another form": {"--transcript", file, "DP-7"},
			"a clock flag":          {"--transcript", file, dp, "--now", "2031-01-01T00:00:00Z"},
			"an empty bind":         {"--transcript", file, dp, "--binds", ""},
			"an empty pending file": {"--transcript", file, dp, "--pending", ""},
			"a flag with no value":  {"--transcript", file, dp, "--acted-at"},
			"two act times":         {"--transcript", file, dp, "--acted-at", at(1), "--acted-at", at(2)},
			"a missing transcript":  {"--transcript", filepath.Join(dir, "none.jsonl"), dp},
			"a missing directory":   {"--dir", filepath.Join(dir, "none"), dp},
		} {
			w, c = world(t, opt...)
			if res := TimedVerb(w, bad); res.Exit != 2 || c.Stdout() != "" || c.Stderr() == "" || res.Values["answer"] != "" {
				t.Errorf("%s: exit %d stdout %q stderr %q", name, res.Exit, c.Stdout(), c.Stderr())
			}
		}
		bare, bc := basetest.World(t, opt...)
		if res := TimedVerb(bare, args); res.Exit != 2 || bc.Stdout() != "" {
			t.Errorf("no declaration: exit %d stdout %q", res.Exit, bc.Stdout())
		}
	}
}

func TestOnlyReads(t *testing.T) {
	oldConverge := "bash " + oldScriptsDir + oldConvergeName + " " + statePath("round-3.md")
	oldSteering := "bash core/scripts/" + oldSteeringName + " --" + "count"
	entryFile := oldScriptsDir + entryTail
	reads := []string{
		"cat a.txt", "ls -la notes", "head -3 a", "tail -n 5 a", "wc -l a", "grep -n x a", "egrep x a", "fgrep x a", "stat a", "cmp a b",
		"diff a b", "cut -f1 a", "tr a b", "jq . a", "basename a", "dirname a", "realpath a", "readlink a", "pwd", "cd notes", "echo hello",
		"printf '%s' x", "test -f a", "[ -f a ]", "[[ -f a ]]", "true", "false", "shasum a", "sha256sum a", "md5 a", "date",
		"git log --oneline -- a", "git diff HEAD -- a", "git show HEAD", "git status", "git ls-files a", "git grep x", "git blame a",
		"grep -n x " + actedLit + " | head -3", "cat a; ls b", "cat a && ls b || true", "cd notes && cat a",
		"cat a 2>/dev/null", "cat a > /dev/null", "cat a >/dev/null 2>&1", "cat a &> /dev/null", "cat a 2>&1 | head",
		"if [ -f a ]; then cat a; else echo none; fi", "while true; do date; done", "! test -f a",
		"echo 'a > b'", `echo "a > b"`, `echo "$(cat a)"`, "echo '$(rm a)'", "ls $(dirname a)", "cat a # > b", "echo a\\>b",
		"sed -n '3,9p' a", `sed -n "1,$p" a`, "sed -n 4p a", "X=1", "X=$(cat a)", "cat a \\\n  b",
		oldConverge, oldSteering, "/w/" + oldScriptsDir + oldSteeringName + " x",
		entryFile + " " + VerbRoundConverge + " x", "bash " + entryFile + " " + VerbRoundConvergeState + " x", "/w/" + entryFile + " " + VerbRoundConvergeKinds, `"$ROOT"/` + entryFile + " " + VerbAudit,
		entryFile + " " + VerbAudit + " --" + "count", entryFile + " " + VerbCite + " 'some words'", entryFile + " " + VerbTimed + " " + dp,
	}
	writes := []string{
		"echo x > a", "echo x >> a", "cat a > b 2>/dev/null", "cat a 2> err.log", "cat a > /dev/nullx", "cat a >/dev/null/x", "tee a", "cat a | tee b",
		"cp a b", "mv a b", "rm a", "touch a", "mkdir d", "sed -i '' s/a/b/ a", "sed -n '3,9p;w out' a", "sed -n '3,9p'x a", "sed s/a/b/ a",
		"awk '{print}' a", "node x.js", "make", "mytool a", "X=1 cat a", "git commit -m x", "git checkout a", "git add a", "git push", "git diff --output=x",
		"git showx", "cat a; rm b", "cat a && touch b", "cat a | sh", "ls $(touch a)", "echo `rm a`", `echo "$(rm a)"`, `echo "it's $(cat a)"`,
		`echo "$(cat "a b")"`, "cat <<EOF\nx\nEOF", "cat <<'EOF' > a\nx\nEOF", "catx a", "bash x", "bash -c 'cat a'", "eval cat a", "xargs cat",
		"cat a\nrm b", "(rm a)", "{ rm a; }", "then rm a", "exec cat a",
		entryFile + " " + VerbSessionClearPause, entryFile + " " + VerbRoundConverge + "d x", entryFile + " round", entryFile, "other/" + "go/" + "ai-dlcx " + VerbAudit,
		"bash " + oldScriptsDir + oldClearScript + " " + oldClearWord, "bash " + oldScriptsDir + "x-" + oldConvergeName,
	}
	for _, c := range reads {
		if !OnlyReads(c) {
			t.Errorf("a read taken as a write: %q", c)
		}
	}
	for _, c := range writes {
		if OnlyReads(c) {
			t.Errorf("a write taken as a read: %q", c)
		}
	}
}

// A program named wholly inside quotes is unknown to the reader list, in the old spelling and the new.
func TestOnlyReadsQuotedProgram(t *testing.T) {
	entryFile := oldScriptsDir + entryTail
	for _, c := range []string{`"/w/` + entryFile + `" ` + VerbRoundConvergeKinds, `bash "/w/` + oldScriptsDir + oldConvergeName + `" x`} {
		if OnlyReads(c) {
			t.Errorf("a quoted program taken as a reader: %q", c)
		}
	}
}
