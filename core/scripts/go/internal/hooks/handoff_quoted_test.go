package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

const lifeUnreadSaid = "a quoted entry counts as the operator's own words"

// typedIn is what the pause hook does with a message, in the session named. It writes the history and the flow log.
func (r *lifeRig) typedIn(session, text string) {
	r.t.Helper()
	p := r.p
	p.Event, p.SessionID, p.Prompt = evPrompt, session, text
	if a := OperPause(r.w, p); a.Message != "" {
		r.t.Fatalf("the seed %q: %s", text, a.Message)
	}
}

// quote is the entry the pause hook records of a message typed in an earlier session, as it stands in the history.
func (r *lifeRig) quote(text string) string {
	r.t.Helper()
	r.typedIn("s-0", text)
	return r.entryIn(record.HistoryRequestsPath(r.w), record.HistoryRequestsHeader)
}

// picked is the entry the answer hook records of an answer given in an earlier session.
func (r *lifeRig) picked(text string) string {
	r.t.Helper()
	p := operAnswersCall(`{"q":"` + text + `"}`)
	p.SessionID = "s-0"
	if a := OperAnswers(r.w, p); a.Message != "" {
		r.t.Fatalf("the seed %q: %s", text, a.Message)
	}
	return r.entryIn(record.HistoryAnswersPath(r.w), record.HistoryAnswersHeader)
}

func (r *lifeRig) entryIn(path, header string) string {
	r.t.Helper()
	entry, ok := strings.CutPrefix(r.read(path), header)
	if entry = strings.TrimRight(entry, "\n"); !ok || !strings.HasPrefix(entry, "## ") || strings.Count(entry, "\n## ") != 0 {
		r.t.Fatalf("the seed is not one entry: %q", entry)
	}
	return entry
}

// Words that stand on the two sides of a quote. The half and the other ask for a handoff only when they are joined.
const (
	lifeQuoteBelow = "\n\nthe lead did this yesterday"
	lifeQuoteHalf  = "This is not what I want\n"
	lifeQuoteOther = "\n\na handoff was never the point"
)

// lifeBeside is a tool's result with these text blocks beside it.
func lifeBeside(sec int, texts ...string) lifeM {
	l := lifeRes(sec, "t1", nil)
	m := l["message"].(lifeM)
	for _, text := range texts {
		m["content"] = append(m["content"].([]any), lifeM{"type": "text", "text": text})
	}
	return l
}

// Which handoff is asked for when a message quotes an entry of the operator's history: the one the operator's own lines ask for. The
// steps of a handoff are owed in every row, and a held row is held for the words in the transcript, not for a record on disk.
func TestLifeAskQuoted(t *testing.T) {
	const why, ask = "why did you stop here?\n\n", "please do a handoff"
	use := lifeUse(-6, "t1", "Bash", lifeM{"command": "ls"})
	r := newLifeHandoff(t).still()
	whole := r.w.FS
	unread := func() {
		r.w.FS = lifeFaultFS{FS: whole, at: record.HistoryRequestsPath(r.w), get: true}
	}
	newest := func(text string) []lifeM {
		r.typedIn("s-1", text)
		return []lifeM{lifeUser(-9, text)}
	}
	for _, c := range []struct {
		name  string
		lines func() []lifeM
		held  bool
		notes int
	}{
		{"a quote asks", func() []lifeM { return newest(why + r.quote(ask)) }, false, 0},
		{"a request over a quoted command", func() []lifeM { return newest(ask + "\n\n" + r.quote("/ai-dlc go on")) }, true, 0},
		{"a bare request over a quote", func() []lifeM { return newest("handoff\n\n" + r.quote("go on")) }, true, 0},
		{"an entry that is not on record", func() []lifeM {
			return newest(why + strings.Replace(r.quote(ask), "## 2030-01-02", "## 2030-01-01", 1))
		}, true, 0},
		// Own lines on two sides of a quote are two texts, each judged by itself.
		{"a bare request above a quote, words below", func() []lifeM {
			return newest("handoff\n\n" + r.quote("go on") + lifeQuoteBelow)
		}, true, 0},
		{"two texts that ask only when joined", func() []lifeM {
			return newest(lifeQuoteHalf + r.quote("go on") + lifeQuoteOther)
		}, false, 0},
		{"a bare request below a quote", func() []lifeM { return newest(r.quote("go on") + "\n\nhandoff") }, true, 0},
		{"a bare request below a quote, words above", func() []lifeM {
			return newest("thanks\n" + r.quote("go on") + "\n\nhandoff")
		}, true, 0},
		{"beside a tool's result, a bare request above a quote, words below", func() []lifeM {
			return []lifeM{use, lifeBeside(-5, "handoff\n\n"+r.quote("go on")+lifeQuoteBelow)}
		}, true, 0},
		{"beside a tool's result, two texts that ask only when joined", func() []lifeM {
			return []lifeM{use, lifeBeside(-5, lifeQuoteHalf+r.quote("go on")+lifeQuoteOther)}
		}, false, 0},
		// The older words did not go through the pause hook: its row would hold the stop from disk.
		{"only a quote, after a request", func() []lifeM {
			return append([]lifeM{lifeUser(-60, "handoff")}, newest(r.quote("go on"))...)
		}, true, 0},
		{"only a quote that asks, after other words", func() []lifeM {
			return append([]lifeM{lifeUser(-60, "go on")}, newest(r.quote(ask))...)
		}, false, 0},
		{"beside a tool's result", func() []lifeM { return []lifeM{use, lifeBeside(-5, why+r.quote(ask))} }, false, 0},
		{"beside a tool's result, the quote in a block of its own", func() []lifeM {
			return []lifeM{use, lifeBeside(-5, "why did you stop here?", r.quote(ask))}
		}, false, 0},
		{"beside a tool's result, a request on two lines", func() []lifeM {
			return []lifeM{use, lifeBeside(-5, "please do a\nhandoff")}
		}, true, 0},
		// A line end of either kind is a space to the patterns. This one did not go through the pause hook either.
		{"a request cut by a carriage return", func() []lifeM { return []lifeM{lifeUser(-9, "please do a\rhandoff")} }, true, 0},
		{"a picked answer quoted", func() []lifeM { return newest(why + r.picked(ask)) }, false, 0},
		{"a history cannot be read", func() []lifeM {
			defer unread()
			return newest(why + r.quote(ask))
		}, true, 1},
		{"a history cannot be read, no line like a heading", func() []lifeM {
			defer unread()
			r.quote(ask)
			return newest("go on")
		}, false, 0},
		{"a history cannot be read, two texts that may quote", func() []lifeM {
			defer unread()
			quoted := r.quote("go on")
			return append(newest(why+quoted), use, lifeBeside(-5, "thanks\n"+quoted))
		}, false, 1},
	} {
		r.row0()
		r.lead(append(c.lines(), lifeSay(-1, "Operator action: x"))...)
		a := r.stop()
		event := map[bool]string{true: "HANDOFF_GUARD_BLOCK (1/3)", false: "ALLOWED_BY_PAUSE"}[c.held]
		r.want(c.name, a, c.held, event, "")
		if n := strings.Count(a.Message, lifeUnreadSaid); n != c.notes || strings.Count(a.Message, record.HistoryRequestsName+" cannot be read") != c.notes {
			t.Errorf("%s: %d notes, want %d: %s", c.name, n, c.notes, a.Message)
		}
		if row := r.log()[strings.LastIndex(r.log(), "\n## "):]; strings.Contains(row, "seen on disk") || strings.Contains(row, "armed by") {
			t.Errorf("%s: held for a record, not for the words:\n%s", c.name, row)
		}
	}
}

// Which handoff an answer to a question asks for when it quotes an entry of a history: the one its own lines ask for. The history
// keeps the whole answer, and the flow log's row shows the lines that asked.
func TestOperAnswersQuoted(t *testing.T) {
	const why, ask = "why did you stop here?\n\n", "please do a handoff"
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	for _, c := range []struct {
		name, seed, over string
		under            string // below the quote
		made, unread     bool
		row              string // the row's text, "" for no pause
	}{
		{name: "a quote asks", seed: ask, over: why},
		{name: "only a quote that asks", seed: ask},
		{name: "a request over a quoted command", seed: "/ai-dlc go on", over: ask + "\n\n", row: ask},
		{name: "a bare request above a quote, words below", seed: "go on", over: "handoff\n\n", under: lifeQuoteBelow, row: "handoff"},
		{name: "two texts that ask only when joined", seed: "go on", over: lifeQuoteHalf, under: lifeQuoteOther},
		{name: "a bare request below a quote", seed: "go on", under: "\n\nhandoff", row: "handoff"},
		{name: "a bare request below a quote, words above", seed: "go on", over: "thanks\n", under: "\n\nhandoff", row: "handoff"},
		{name: "an entry that is not on record", seed: ask, over: why, made: true, row: "why did you stop here?  ## 2030-01-01"},
		{name: "a history cannot be read", seed: ask, over: why, unread: true, row: "why did you stop here?  ## 2030-01-02"},
	} {
		r.again()
		quoted := r.quote(c.seed)
		r.gone(record.HandoffPauseFlagPath(r.w), record.HandoffLogPath(r.w))
		if c.made {
			quoted = strings.Replace(quoted, "## 2030-01-02", "## 2030-01-01", 1)
		}
		if c.unread {
			r.w.FS = lifeFaultFS{FS: r.disk, at: record.HistoryRequestsPath(r.w), get: true}
		}
		text := c.over + quoted + c.under
		// The first answer has a line like a heading too: the histories are read once for the call, and one note is given.
		a := OperAnswers(r.w, operAnswersCall(`{"p":`+tJSON("thanks\n## and then")+`,"q":`+tJSON(text)+`}`))
		operPauseQuiet(t, a)
		paused := c.row != ""
		if operPauseUp(t, r.w) != paused || (a.Context != "") != paused {
			t.Errorf("%s: paused %v, context %q; want paused %v", c.name, operPauseUp(t, r.w), a.Context, paused)
		}
		if got := operAnswersList(t, r.w); len(got) != 2 || got[1].Body != text {
			t.Errorf("%s: the history does not hold the whole answer: %+v", c.name, got)
		}
		notes := 0
		if c.unread {
			notes = 1
		}
		if strings.Count(a.Message, lifeUnreadSaid) != notes || strings.Count(a.Message, record.HistoryRequestsName+" cannot be read") != notes || notes == 0 && a.Message != "" {
			t.Errorf("%s: want %d notes: %s", c.name, notes, a.Message)
		}
		if !paused {
			continue
		}
		whole := !c.made && !c.unread
		shown := record.HandoffLogPauseProse([]byte(r.log()), "s-1", "")
		if len(shown) != 1 || !strings.HasPrefix(shown[0], c.row) || whole && shown[0] != c.row {
			t.Errorf("%s: the row shows %q, want %q", c.name, shown, c.row)
		}
		if !whole {
			continue
		}
		// The Stop hook reads the request back from that row.
		r.lead(lifeSay(-1, "x"))
		r.want(c.name+", then a stop", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "")
		if row := r.row("HANDOFF_GUARD_BLOCK (1/3)"); !strings.Contains(row, record.HandoffKeyLogRequest) {
			t.Errorf("%s: not held for the row:\n%s", c.name, row)
		}
	}
}

// The pause hook's note on a history that cannot be read: it names each one, and stands only for a message that may quote.
func TestOperPauseHistoryUnread(t *testing.T) {
	quoted := record.DecHistFormat(record.DecHistEntry{Heading: "2029-01-01T00:00:00Z -- (typed)", Before: []string{"- Session: s"}, Body: "about DP-1-1"})
	shut := func(t *testing.T, r *operPauseRig, paths ...string) {
		operPausePut(t, record.DecPendingPaths(r.w)[0], operPausePending("DP-1-1")+operPausePending("DP-1-2"))
		for _, p := range paths {
			operPausePut(t, p+"/x", "")
		}
	}
	const said = "read as the operator's own words: "
	r := newOperPauseRig(t)
	shut(t, r, record.HistoryRequestsPath(r.w), record.HistoryAnswersPath(r.w))
	a := r.say(quoted + "yes")
	_, note, ok := strings.Cut(a.Message, said)
	note, _, _ = strings.Cut(note, "; ")
	if !ok || !strings.Contains(note, record.HistoryRequestsName) || !strings.Contains(note, record.HistoryAnswersName) {
		t.Errorf("both are unreadable: %s", a.Message)
	}

	r = newOperPauseRig(t)
	shut(t, r, record.HistoryAnswersPath(r.w))
	a = r.say("DP-1-1 yes")
	want := record.HistoryRequestsHeader + record.DecHistFormat(record.DecHistEntry{Heading: operAnswersAt + " -- (typed)", Before: []string{"- Session: s-1"},
		After: []string{"- Pending decision: DP-1-1"}, Body: "DP-1-1 yes"})
	if got := operPauseGet(t, record.HistoryRequestsPath(r.w)); got != want {
		t.Errorf("the entry is %q\nwant %q", got, want)
	}
	if a.Message != "" {
		t.Errorf("no line can quote: %s", a.Message)
	}
}
