package record

import (
	"strings"
	"testing"
	"time"
)

const (
	decTestFence = "```"
	decTestOpen  = decTestFence + "text"
)

func decReqEntry(at, cmd, body string, after ...string) DecHistEntry {
	return DecHistEntry{Heading: at + " -- " + cmd, Before: []string{"- Session: s-1"}, After: after, Body: body}
}

func decAnsEntry(at, question, body string) DecHistEntry {
	return DecHistEntry{Heading: at + " -- AskUserQuestion", Body: body,
		Before: []string{"- Session: s-1", "- Tool-use: tu-1", "- Question (lead-authored, NOT covered by the hash): " + question}}
}

func decLinesOf(e DecHistEntry) (own, quoted []string) {
	for _, l := range e.Lines {
		if l.Quoted {
			quoted = append(quoted, l.Text)
		} else {
			own = append(own, l.Text)
		}
	}
	return own, quoted
}

func TestDecHistFormatReadsBackWhole(t *testing.T) {
	for _, c := range []struct {
		label string
		e     DecHistEntry
		ans   bool
	}{
		{"a request", decReqEntry("2030-01-02T03:04:05Z", "/go", "do the thing"), false},
		{"a request tagged to a decision", decReqEntry("2030-01-02T03:04:06Z", "(none)", "yes\nplease", "- Pending decision: DP-7-1"), false},
		{"an answer", decAnsEntry("2030-01-02T03:04:07Z", "which? DP-7-2", "Option A"), true},
		{"an empty body", decReqEntry("2030-01-02T03:04:08Z", "/x", ""), false},
		{"a body ending in a newline", decReqEntry("2030-01-02T03:04:09Z", "/x", "one\n"), false},
		{"a body holding a fence, a count line and a dated heading", decReqEntry("2030-01-02T03:04:10Z", "/x",
			"before\n"+decTestFence+"\n## 2031-01-01T00:00:00Z -- /fake\n- Bytes: 3\n"+decTestOpen+"\nabc\n"+decTestFence+"\nafter"), false},
	} {
		text := DecHistFormat(c.e)
		got := DecHistParse([]byte("# header\n\n"+text), nil, c.ans)
		if !got.Whole || len(got.Entries) != 1 {
			t.Fatalf("%s: %d entries, whole %v", c.label, len(got.Entries), got.Whole)
		}
		e := got.Entries[0]
		if e.Malformed || e.Heading != c.e.Heading || e.Body != c.e.Body ||
			strings.Join(e.Before, "|") != strings.Join(c.e.Before, "|") || strings.Join(e.After, "|") != strings.Join(c.e.After, "|") {
			t.Errorf("%s: read back %+v", c.label, e)
		}
		if _, q := decLinesOf(e); len(q) != 0 {
			t.Errorf("%s: a line was marked quoted: %v", c.label, q)
		}
	}
	// The bytes are the capture hooks': heading, session, count, hash, tag, blank, fence, body, fence, blank.
	want := "## T -- /c\n- Session: s-1\n- Bytes: 2\n- SHA256: 8f434346648f6b96df89dda901c5176b10a6d83961dd3c1ac88b59b2dc327aa4\n- Pending decision: DP-1-1\n\n" +
		decTestOpen + "\nhi\n" + decTestFence + "\n\n"
	if got := DecHistFormat(decReqEntry("T", "/c", "hi", "- Pending decision: DP-1-1")); got != want {
		t.Errorf("format:\n%q\nwant\n%q", got, want)
	}
}

func TestDecHistBodyEndsAtItsCount(t *testing.T) {
	good := DecHistFormat(decReqEntry("2030-01-02T03:04:05Z", "/go", "abc"))
	for _, c := range []struct {
		label     string
		text      string
		entries   int
		malformed bool
	}{
		{"the count as written", good, 1, false},
		{"a count one short", strings.Replace(good, "- Bytes: 3", "- Bytes: 2", 1), 1, true},
		{"a count one long", strings.Replace(good, "- Bytes: 3", "- Bytes: 4", 1), 1, true},
		{"no count line", strings.Replace(good, "- Bytes: 3\n", "", 1), 1, true},
		{"cut off before its closing fence", strings.TrimSuffix(good, decTestFence+"\n\n"), 1, true},
		{"no body at all", "## 2030-01-02T03:04:05Z -- /go\n- Session: s\n", 1, true},
		{"a heading that is not dated opens nothing", "## notes -- /go\n- Bytes: 3\n", 0, false},
	} {
		got := DecHistParse([]byte(c.text), nil, false)
		if len(got.Entries) != c.entries {
			t.Errorf("%s: %d entries, want %d", c.label, len(got.Entries), c.entries)
			continue
		}
		if c.entries == 1 && got.Entries[0].Malformed != c.malformed {
			t.Errorf("%s: malformed %v, want %v", c.label, got.Entries[0].Malformed, c.malformed)
		}
	}
	// The entry after one cut off before its closing fence is that one's body and is not listed.
	cut := strings.TrimSuffix(good, decTestFence+"\n\n") + DecHistFormat(decReqEntry("2030-01-02T03:05:00Z", "/next", "later"))
	if got := DecHistParse([]byte(cut), nil, false); len(got.Entries) != 1 || !got.Entries[0].Malformed {
		t.Errorf("after a cut-off entry: %+v", got.Entries)
	}
}

func TestDecHistQuotedEntries(t *testing.T) {
	first := DecHistFormat(decReqEntry("2030-01-02T03:04:05Z", "/go", "the first words"))
	answer := DecHistFormat(decAnsEntry("2030-01-02T03:04:30Z", "q?", "an answer"))
	quote := strings.TrimSuffix(first, "\n") // heading through closing fence, with its line end
	reply := func(body string) string {
		return first + DecHistFormat(decReqEntry("2030-01-02T03:05:00Z", "(none)", body))
	}
	for _, c := range []struct {
		label  string
		text   string
		other  string
		own    string
		quoted int
	}{
		{"an exact quote inside a body", reply("mine\n" + quote + "more of mine"), "", "mine|more of mine", 8},
		{"an altered quote is the operator's words", reply("mine\n" + strings.Replace(quote, "first words", "first word", 1) + "x"), "", "", 0},
		{"an indented quote", reply("mine\n " + strings.ReplaceAll(quote, "\n", "\n ")), "", "", 0},
		{"a quote with carriage returns", reply("mine\n" + strings.ReplaceAll(quote, "\n", "\r\n")), "", "", 0},
		{"a quote of an entry of the other history", reply("mine\n" + strings.TrimSuffix(answer, "\n") + "end"), answer, "mine|end", 10},
		{"the same text with no other history is no quote", reply("mine\n" + strings.TrimSuffix(answer, "\n") + "end"), "", "", 0},
	} {
		var other []byte
		if c.other != "" {
			other = []byte(c.other)
		}
		got := DecHistParse([]byte(c.text), other, false)
		if len(got.Entries) != 2 {
			t.Errorf("%s: %d entries", c.label, len(got.Entries))
			continue
		}
		own, quoted := decLinesOf(got.Entries[1])
		if len(quoted) != c.quoted {
			t.Errorf("%s: %d quoted lines, want %d: %q", c.label, len(quoted), c.quoted, quoted)
		}
		if c.quoted > 0 && strings.Join(own, "|") != c.own {
			t.Errorf("%s: own lines %q, want %q", c.label, own, c.own)
		}
	}
	// A quote standing where an entry would is no entry; the blank line after it goes with it.
	got := DecHistParse([]byte(first+first+DecHistFormat(decReqEntry("2030-01-02T03:06:00Z", "/z", "z"))), nil, false)
	if len(got.Entries) != 2 || got.Entries[1].Heading != "2030-01-02T03:06:00Z -- /z" || len(got.Entries[0].Lines) != 1 {
		t.Errorf("a top-level quote: %+v", got.Entries)
	}
	lines := DecHistLines([]byte(first+first), nil, false)
	if n := len(lines); n != 15 || lines[n-1] != "Z" || lines[5] != "Q ## 2030-01-02T03:04:05Z -- /go" {
		t.Errorf("the line form: %q", lines)
	}
}

func TestDecOwnWords(t *testing.T) {
	req := DecHistFormat(decReqEntry("2030-01-02T03:04:05Z", "/go", "typed before"))
	ans := DecHistFormat(decAnsEntry("2030-01-02T03:04:30Z", "q?", "answered before"))
	msg := "my words\n" + strings.TrimSuffix(req, "\n") + "between\n" + strings.TrimSuffix(ans, "\n") + "## 2030-01-02T09:00:00Z -- /made-up\nlast"
	var own []string
	quoted := 0
	for _, l := range DecOwnWords([]byte(msg), []byte(req), []byte(ans)) {
		if l.Quoted {
			quoted++
		} else {
			own = append(own, l.Text)
		}
	}
	if strings.Join(own, "|") != "my words|between|## 2030-01-02T09:00:00Z -- /made-up|last" || quoted != 8+10 {
		t.Errorf("own %q, %d quoted", own, quoted)
	}
	// With neither history nothing is quoted.
	for _, l := range DecOwnWords([]byte(msg), nil, nil) {
		if l.Quoted {
			t.Fatalf("quoted with no history: %q", l.Text)
		}
	}
}

const decTestDash = "\u2014"

func decEntryText(header string, lines ...string) string {
	return header + "\n" + strings.Join(lines, "\n") + "\n\n"
}

func decTimed(id string, extra ...string) []string {
	return append([]string{
		"**Status:** DECIDED_AUTONOMOUSLY",
		"**Decision/Question:** source: recommendation; which way",
		"**Veto window:** open " + decTestDash + " " + id,
		"**Filed at step:** requirements.md",
		"**Proceeds at:** 2030-01-02T03:00:00Z",
	}, extra...)
}

// A proceed that was run again adds a line, below the first: the newest is the one that is read.
func TestDecEntryNewestProceeded(t *testing.T) {
	text := decEntryText("## E", decTimed("DP-7-1")...)
	for _, at := range []string{"2030-01-02T03:01:00Z", "2030-01-02T03:09:00Z"} {
		out, ok := DecEntryInsert([]byte(text), "DP-7-1", "**Proceeded:** "+at)
		if !ok {
			t.Fatal("not inserted")
		}
		text = string(out)
		if e := DecEntriesParse("f", out); len(e) != 1 || e[0].Proceeded != at {
			t.Errorf("after the line of %s the entry reads %q", at, e[0].Proceeded)
		}
	}
	if e := DecEntriesParse("f", []byte(strings.Replace(text, "**Proceeded:** 2030-01-02T03:09:00Z", "**Proceeded:**", 1))); e[0].Proceeded != "-" {
		t.Errorf("a newest line with nothing on it reads %q", e[0].Proceeded)
	}
}

func TestDecEntriesParse(t *testing.T) {
	text := "# Pending\n**Veto window:** open " + decTestDash + " DP-9-9\n\n" +
		decEntryText("## E-1 2030-01-02T02:00:00Z two hashes  ", decTimed("DP-7-1", "**Irreversible act:** `gh pr merge 5`", "**Act performer:** lead",
			"**Act check:** 2030-01-02T03:01:00Z MATCH gh pr merge 5", "**Act result:** 2030-01-02T03:01:09Z rc=1", "**Late answer:** ## h1", "**Late answer:** h2")...) +
		decEntryText("### E-2 three hashes", "**Status:** SUPPRESSED by the lead", "**Timed decision:** DP-7-1 (released)",
			"- **Suppresses:** [stories] `check-9` "+decTestDash+" because", "**Not taken:**", "**Reversible:**")
	es := DecEntriesParse("f", []byte(text))
	if len(es) != 2 {
		t.Fatalf("%d entries", len(es))
	}
	a, b := es[0], es[1]
	if a.Key != "E-1 2030-01-02T02:00:00Z two hashes" || a.Line != 4 || a.ID != "DP-7-1" || !a.WindowOpen || !a.Decided || !a.Recommended ||
		a.Status != "DECIDED_AUTONOMOUSLY" || a.Act != "`gh pr merge 5`" || a.Performer != "lead" || a.ActResult != "2030-01-02T03:01:09Z rc=1" ||
		len(a.LateAnswers) != 2 || DecEntryFiledAt(a) != "2030-01-02T02:00:00Z" || !DecEntryCannotUndo(a) {
		t.Errorf("first entry: %+v", a)
	}
	if b.Key != "E-2 three hashes" || b.Names != "DP-7-1" || b.ID != "" || b.Status != "SUPPRESSED" || b.Catalog != "stories" || b.Check != "check-9" ||
		!b.NotTakenSet || b.NotTaken != "" || b.Reversible != "" {
		t.Errorf("second entry: %+v", b)
	}
	if es := DecEntriesParse("f", []byte("**Veto window:** open "+decTestDash+" DP-1-1\n")); len(es) != 0 {
		t.Errorf("lines under no header made an entry: %+v", es)
	}
}

func TestDecEntryOpenDueRoute(t *testing.T) {
	now := time.Date(2030, 1, 2, 3, 0, 30, 0, time.UTC)
	one := func(lines ...string) DecEntry {
		return DecEntriesParse("f", []byte(decEntryText("## E", lines...)))[0]
	}
	with := func(extra ...string) DecEntry { return one(decTimed("DP-7-1", extra...)...) }
	swap := func(old, new string) DecEntry {
		return one(strings.Split(strings.Replace(strings.Join(decTimed("DP-7-1"), "\n"), old, new, 1), "\n")...)
	}
	for _, c := range []struct {
		label     string
		e         DecEntry
		open, due bool
	}{
		{"a waiting decision whose minute has come", with(), true, true},
		{"proceeded", with("**Proceeded:** 2030-01-02T03:00:10Z"), false, false},
		{"its act checked", with("**Act check:** x MATCH"), false, false},
		{"not taken, with no reason", with("**Not taken:**"), false, false},
		{"reversed", with("**Reversed:** by the operator"), false, false},
		{"a window line that is not exactly open", swap("open "+decTestDash+" DP-7-1", "open "+decTestDash+" DP-7-1 (shown twice)"), false, false},
		{"a status with more on the line", swap("DECIDED_AUTONOMOUSLY", "DECIDED_AUTONOMOUSLY (timed)"), false, false},
		{"not the recommendation's", swap("source: recommendation", "source: operator"), false, false},
		{"due the next minute", swap("03:00:00Z", "03:01:00Z"), true, false},
		{"a time with no Z", swap("03:00:00Z", "03:00:00"), true, false},
		{"a time with a space for T", swap("2030-01-02T03:00:00Z", "2030-01-02 03:00:00Z"), true, false},
		{"words where the time belongs", swap("2030-01-02T03:00:00Z", "soon"), true, false},
		{"a time to the minute", swap("03:00:00Z", "03:00Z"), true, true},
		{"a time with a fraction", swap("03:00:00Z", "03:00:00.250Z"), true, true},
	} {
		if got := DecEntryOpen(c.e); got != c.open {
			t.Errorf("%s: open %v", c.label, got)
		}
		if got := DecEntryDue(c.e, now); got != c.due {
			t.Errorf("%s: due %v", c.label, got)
		}
	}
	if at, ok := DecEntryDueAt(with()); !ok || !at.Equal(time.Date(2030, 1, 2, 3, 0, 0, 0, time.UTC)) {
		t.Errorf("due at %v %v", at, ok)
	}
	es := DecEntriesParse("f", []byte(
		decEntryText("## A", decTimed("DP-7-1", "route: ROUTE retro S7 is the way")...)+
			decEntryText("## B", decTimed("DP-7-2", "ROUTE retro S71")...)+
			decEntryText("## C", decTimed("DP-7-3", "ROUTE retro S7", "**Reversed:** no")...)+
			decEntryText("## D", "ROUTE retro S7 with no decision")+
			decEntryText("### E", decTimed("DP-7-5", "x ROUTE retro S70 then ROUTE retro S7.", "**Operator reply:** go")...)))
	if e, ok := DecEntryRoute(es, "retro", "S7"); !ok || e.ID != "DP-7-5" || e.Reply != "go" {
		t.Errorf("route: %+v %v", e, ok)
	}
	if e, ok := DecEntryRoute(es[:4], "retro", "7"); !ok || e.ID != "DP-7-1" {
		t.Errorf("route among the first four: %+v %v", e, ok)
	}
	if _, ok := DecEntryRoute(es, "next", "S7"); ok {
		t.Error("a route nobody quoted was found")
	}
}

func TestDecEntryInsert(t *testing.T) {
	head := "# Pending\n\n"
	a := decEntryText("## A mentions DP-7-2 in its header", decTimed("DP-7-1")...)
	b := decEntryText("### B", decTimed("DP-7-2", "**Proceeded:** p", "**Act check:** c", "prose after", "**Act result:** stray, below prose")...)
	text := head + a + b
	out, ok := DecEntryInsert([]byte(text), "DP-7-1", "**Proceeded:** NOW")
	want := head + strings.Replace(a, "**Proceeds at:** 2030-01-02T03:00:00Z\n", "**Proceeds at:** 2030-01-02T03:00:00Z\n**Proceeded:** NOW\n", 1) + b
	if !ok || string(out) != want {
		t.Errorf("into the first entry:\n%s", out)
	}
	out, ok = DecEntryInsert([]byte(text), "DP-7-2", "**Act result:** R")
	want = head + a + strings.Replace(b, "below prose\n", "below prose\n**Act result:** R\n", 1)
	if !ok || string(out) != want {
		t.Errorf("below every act line of the second entry:\n%s", out)
	}
	if _, ok := DecEntryInsert([]byte(text), "DP-7-3", "x"); ok {
		t.Error("inserted into no entry")
	}
	// An id that only starts the same is another decision; a file with no closing line end gets one.
	if _, ok := DecEntryInsert([]byte(text), "DP-7-22", "x"); ok {
		t.Error("DP-7-2's entry took a line for DP-7-22")
	}
	bare := "## A\n**Veto window:** open " + decTestDash + " DP-1-1"
	if out, ok := DecEntryInsert([]byte(bare), "DP-1-1", "L1", "L2"); !ok || string(out) != bare+"\nL1\nL2\n" {
		t.Errorf("no closing line end: %q", out)
	}
}

func TestDecBind(t *testing.T) {
	long := strings.Repeat("h", 85)
	entries := DecEntriesParse("f", []byte(
		decEntryText("## Story 4 resolved", "**Status:** RESOLVED", "**Timed decision:** DP-7-1")+
			decEntryText("### "+long, "**Status:** OVERRIDDEN", "**Timed decision:** DP-7-1")+
			decEntryText("## sweep of S12 checks", "**Status:** SUPPRESSED", "**Timed decision:** DP-7-1", "**Suppresses:** check-a")+
			decEntryText("## for story-3.2-1 only", "**Status:** SUPPRESSED", "**Timed decision:** DP-7-1", "**Suppresses:** [cat] check-b - why")+
			decEntryText("## whole header", "**Status:** SUPPRESSED", "**Timed decision:** DP-7-1", "**Suppresses:** check-c")+
			decEntryText("## no check", "**Status:** SUPPRESSED", "**Timed decision:** DP-7-1")+
			decEntryText("## still open", "**Status:** OPEN", "**Timed decision:** DP-7-1")+
			decEntryText("## relabelled", "**Status:** DECIDED_AUTONOMOUSLY", "**Timed decision:** DP-7-1")+
			decEntryText("## another decision's", "**Status:** RESOLVED", "**Timed decision:** DP-7-2")))
	sha := strings.Repeat("a", 40)
	for _, c := range []struct {
		label   string
		kind    string
		targets []string
		literal bool
		want    string // the literals joined with "|"; "R:" a refusal's first word; "U" usage
	}{
		{"an entry, by status resolved", "ENTRY", []string{"Story 4 resolved"}, false, "RESOLVE Story 4 resolved"},
		{"the header given with its hashes", "ENTRY", []string{"## Story 4 resolved"}, false, "RESOLVE Story 4 resolved"},
		{"a header cut at 80 characters", "ENTRY", []string{long[:80]}, false, "WAIVE " + long},
		{"a header cut at 79", "ENTRY", []string{long[:79]}, false, "R:TIMED-UNBOUND"},
		{"a suppression names the sprint", "ENTRY", []string{"sweep of S12 checks"}, false, "SUPPRESS core check-a S12"},
		{"a suppression names the story", "ENTRY", []string{"for story-3.2-1 only"}, false, "SUPPRESS cat check-b story-3.2-1"},
		{"a suppression names the whole header", "ENTRY", []string{"whole header"}, false, "SUPPRESS core check-c whole header"},
		{"a suppression with no check", "ENTRY", []string{"no check"}, false, "R:TIMED-UNBOUND"},
		{"an entry not terminal", "ENTRY", []string{"still open"}, false, "R:TIMED-UNBOUND"},
		{"a hard block relabelled", "ENTRY", []string{"relabelled"}, false, "RESOLVE relabelled"},
		{"an entry released by another decision", "ENTRY", []string{"another decision's"}, false, "R:TIMED-UNBOUND"},
		{"ENTRY at proceed", "ENTRY", []string{"Story 4 resolved"}, true, "U"},
		{"RESOLVE at proceed, the header there", "RESOLVE", []string{"Story 4 resolved"}, true, "RESOLVE Story 4 resolved"},
		{"RESOLVE at proceed, no such header", "RESOLVE", []string{"Story 4"}, true, "R:TIMED-UNBOUND"},
		{"SUPPRESS at proceed", "SUPPRESS", []string{"core", "check-a", "S12"}, true, "SUPPRESS core check-a S12"},
		{"WAIVE a story's criterion", "WAIVE", []string{"story-1", "AC-2"}, false, "WAIVE story-1 AC-2"},
		{"AUTHORIZE", "AUTHORIZE", []string{"n0nce"}, false, "AUTHORIZE n0nce"},
		{"HOLD", "HOLD", []string{"key"}, false, "HOLD key"},
		{"HOLD with two targets", "HOLD", []string{"a", "b"}, false, "U"},
		{"AUDIT-PAST", "AUDIT-PAST", []string{sha}, false, "AUDIT-PAST " + sha},
		{"DECLARE", "DECLARE", []string{"label", "digest"}, false, "DECLARE label digest"},
		{"CORE-EDIT, one literal per path", "CORE-EDIT", []string{"a/b", "c"}, false, "CORE-EDIT a/b|CORE-EDIT c"},
		{"CORE-EDIT with no path", "CORE-EDIT", nil, false, "R:TIMED-UNBOUND"},
		{"RULING", "RULING", []string{"F-1", "in", "rec/part"}, false, "RULING F-1 in rec/part"},
		{"RULING with no record", "RULING", []string{"F-1", "in"}, false, "U"},
		{"ROUTE", "ROUTE", []string{"retro", "S7"}, false, "ROUTE retro S7"},
		{"ROUTE to somewhere else", "ROUTE", []string{"back", "S7"}, false, "U"},
		{"ROUTE with no sprint", "ROUTE", []string{"next", "7"}, false, "U"},
		{"PULL, which an update files no more", "PULL", []string{"Theirs", strings.Repeat("0", 64)}, false, "U"},
		{"MERGE", "MERGE", []string{"#12", sha}, false, "MERGE #12 " + sha},
		{"MERGE with no hash sign", "MERGE", []string{"12", sha}, false, "MERGE #12 " + sha},
		{"MERGE with a short sha", "MERGE", []string{"12", sha[:39]}, false, "U"},
		{"Confirm a lesson", "Confirm", []string{"LR-S7-3"}, false, "Confirm LR-S7-3"},
		{"Strike", "Strike", []string{"LR-S7-3"}, false, "Strike LR-S7-3"},
		{"Reword something else", "Reword", []string{"LR-7"}, false, "U"},
		{"Confirm scope", "Confirm", []string{"scope", "S7", "abc"}, false, "Confirm scope S7 abc"},
		{"Confirm three words, not scope", "Confirm", []string{"range", "S7", "abc"}, false, "U"},
		{"NONE at verify", "NONE", nil, false, "U"},
		{"a review's resolution record", "RESOLUTION", []string{"CHANGE_APPROACH", "x-adversarial-p2.md"}, false, "CHANGE_APPROACH|plain x-adversarial-p2.md"},
		{"the same at proceed, the pass by its path", "RESOLUTION", []string{"CUT_SCOPE", "s 7/x-adversarial-p12.md"}, true, "CUT_SCOPE|plain x-adversarial-p12.md"},
		{"a resolution with no pass", "RESOLUTION", []string{"CHANGE_APPROACH"}, false, "U"},
		{"a resolution with a word too many", "RESOLUTION", []string{"CHANGE_APPROACH", "x-adversarial-p2.md", "y"}, false, "U"},
		{"a kind in small letters", "RESOLUTION", []string{"change_approach", "x-adversarial-p2.md"}, false, "U"},
		{"a kind of one word", "RESOLUTION", []string{"CHANGE", "x-adversarial-p2.md"}, false, "U"},
		{"the record in place of its pass", "RESOLUTION", []string{"CHANGE_APPROACH", "x-resolution-p2.md"}, false, "U"},
		{"the pass before the kind", "RESOLUTION", []string{"x-adversarial-p2.md", "CHANGE_APPROACH"}, false, "U"},
		{"a pass on two lines", "RESOLUTION", []string{"CHANGE_APPROACH", "x\ny-adversarial-p2.md"}, false, "U"},
		{"an empty target", "HOLD", []string{""}, false, "R:TIMED-UNBOUND"},
		{"an unknown kind", "GRANT", []string{"x"}, false, "U"},
	} {
		b := decBind(c.kind, c.targets, c.literal, "DP-7-1", entries)
		got := strings.Join(b.Lits, "|")
		if b.Plain != "" {
			got += "|plain " + b.Plain
		}
		switch {
		case b.Usage != "":
			got = "U"
		case b.Refusal != "":
			got = "R:" + decFirstWord(b.Refusal)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.label, got, c.want)
		}
	}
}

func TestDecReplies(t *testing.T) {
	parse := func(isAnswers bool, es ...DecHistEntry) []DecHistEntry {
		text := ""
		for _, e := range es {
			text += DecHistFormat(e)
		}
		return DecHistParse([]byte(text), nil, isAnswers).Entries
	}
	old := DecHistFormat(decReqEntry("2030-01-02T01:00:00Z", "(none)", "earlier DP-7-1 talk"))
	h := decHists{Any: true,
		Requests: DecHistParse([]byte(old+
			DecHistFormat(decReqEntry("2030-01-02T02:10:00Z", "(none)", "tagged reply", "- Pending decision: DP-7-1"))+
			DecHistFormat(decReqEntry("2030-01-02T02:20:00Z", "(none)", "names DP-7-1 untagged"))+
			DecHistFormat(decReqEntry("2030-01-02T02:30:00Z", "(none)", "for the other", "- Pending decision: DP-7-11"))+
			DecHistFormat(decReqEntry("2030-01-02T02:40:00Z", "(none)", strings.TrimSuffix(old, "\n")+"mine", "- Pending decision: DP-7-1"))), nil, false).Entries,
		Answers: parse(true,
			decAnsEntry("2030-01-02T02:15:00Z", "about DP-7-1?", "yes"),
			decAnsEntry("2030-01-02T02:50:00Z", "something else", "I mean DP-7-1: go"),
			decAnsEntry("2030-01-02T02:55:00Z", "about xDP-7-1 and DP-7-10", "no")),
	}
	heads := func(rs []decReply) string {
		var out []string
		for _, r := range rs {
			out = append(out, r.Heading[11:16])
		}
		return strings.Join(out, " ")
	}
	if got := heads(decHistory(h, "DP-7-1", "", "", false)); got != "02:10 02:40 02:15 02:50" {
		t.Errorf("every reply: %s", got)
	}
	if got := decHistory(h, "DP-7-1", "", "", true); heads(got) != "02:50" || strings.Join(got[0].Body, "|") != "I mean DP-7-1: go" {
		t.Errorf("the newest: %+v", got)
	}
	if got := heads(decHistory(h, "DP-7-1", "2030-01-02T02:15:00Z", "2030-01-02T02:50:00Z", false)); got != "02:40 02:15" {
		t.Errorf("from a time up to, not at, another: %s", got)
	}
	// A quoted earlier entry is not the operator's words in the reply that quotes it.
	if got := decHistory(h, "DP-7-1", "2030-01-02T02:40:00Z", "2030-01-02T02:41:00Z", false); len(got) != 1 || strings.Join(got[0].Body, "|") != "mine" {
		t.Errorf("a reply that quotes: %+v", got)
	}
	if got := decHistory(h, "DP-7-2", "", "", false); len(got) != 0 {
		t.Errorf("replies to a decision nobody answered: %+v", got)
	}

	lits := []string{"HOLD key", "cannot be undone"}
	for _, c := range []struct {
		body string
		want bool
	}{
		{"HOLD key", true}, {"  HOLD key (Recommended)\n\n", true}, {"DP-7-1:  HOLD key", true},
		{"HOLD key please", false}, {"HOLD key\nand more", false}, {"", false}, {"DP-7-2: HOLD key", false},
	} {
		if got := decAgrees(strings.Split(c.body, "\n"), "DP-7-1", lits); got != c.want {
			t.Errorf("agrees(%q) = %v", c.body, got)
		}
	}
	replies := []decReply{{Heading: "h1", Body: []string{"HOLD key"}}, {Heading: "h2", Body: []string{"no, stop"}}}
	e := DecEntry{LateAnswers: []string{"## h1", "h2"}}
	if r, open := decLateOpen(replies, e, "DP-7-1", lits); !open || r.Heading != "h2" {
		t.Errorf("a late reply that disagrees is open even when named: %+v %v", r, open)
	}
	if _, open := decLateOpen(replies[:1], e, "DP-7-1", lits); open {
		t.Error("a named late reply that is the literal was left open")
	}
	if r, open := decLateOpen(replies[:1], DecEntry{}, "DP-7-1", lits); !open || r.Heading != "h1" {
		t.Error("an agreeing late reply the entry does not name was passed")
	}

	adv := decHists{Requests: parse(false,
		decReqEntry("2030-01-02T04:00:00Z", "(none)", "about a decision", "- Pending decision: DP-7-9"),
		decReqEntry("2030-01-02T04:03:00Z", "(none)", "free words"),
		decReqEntry("2030-01-02T05:00:00Z", "(none)", "later free words"))}
	if got := decAdvise(adv, "2030-01-02T04:02:00Z"); got != "LATE-OPERATOR-RECORD 2030-01-02T04:02:00Z 2030-01-02T04:03:00Z -- (none)" {
		t.Errorf("an untagged message near the time: %q", got)
	}
	if got := decAdvise(decHists{Requests: adv.Requests[:1]}, "2030-01-02T04:00:00Z"); got != "" {
		t.Errorf("only a tagged message, none after: %q", got)
	}
	if got := decAdvise(decHists{Requests: []DecHistEntry{adv.Requests[0], adv.Requests[2]}}, "2030-01-02T04:00:00Z"); got != "LATE-OPERATOR-RECORD 2030-01-02T05:00:00Z 2030-01-02T05:00:00Z -- (none)" {
		t.Errorf("the next untagged message: %q", got)
	}
	if got := decAdvise(adv, "2030-01-02T08:00:00Z"); got != "LATE-OPERATOR-RECORD 2030-01-02T08:00:00Z" {
		t.Errorf("a time no entry is near: %q", got)
	}
	if got := decAdvise(adv, ""); got != "" {
		t.Errorf("no time: %q", got)
	}
}

func TestDecActRules(t *testing.T) {
	for _, c := range []struct {
		act, started string
		want         bool
	}{
		{"2030-01-02T03:04:04Z", "20300102030405", true},
		{"2030-01-02T03:04:05Z", "20300102030405", false},
		{"2030-01-02T03:04:06Z", "20300102030405", false},
		{"2030-01-02T03:04:04.999Z", "20300102030405", true},
		{"-", "20300102030405", false},
	} {
		if got := decActBefore(c.act, c.started); got != c.want {
			t.Errorf("act %s before %s = %v", c.act, c.started, got)
		}
	}
	merge := "gh pr merge 5 --squash"
	for _, c := range []struct {
		label         string
		cmd           string
		check, result string
		rerun, failed bool
	}{
		{"a merge that failed, checked for this command", merge, "T MATCH " + merge, "T rc=1", true, true},
		{"a merge that succeeded", merge, "T MATCH " + merge, "T rc=0", false, false},
		{"a merge with no result on record", merge, "T MATCH " + merge, "", false, false},
		{"a failed merge checked for another command", merge, "T MATCH gh pr merge 6", "T rc=1", false, true},
		{"another act that failed", "git rm -- x", "T MATCH git rm -- x", "T rc=1", false, true},
		{"no command given", "", "T MATCH", "T rc=1", false, true},
	} {
		e := DecEntry{ActCheck: c.check, ActResult: c.result}
		if got := decMayRerun(c.cmd, e); got != c.rerun {
			t.Errorf("%s: may rerun %v", c.label, got)
		}
		if got := decActFailed(e); got != c.failed {
			t.Errorf("%s: act failed %v", c.label, got)
		}
	}
	if decActFailed(DecEntry{}) {
		t.Error("an entry with no check reads as a failed act")
	}
}

func TestDecEpoch(t *testing.T) {
	for _, v := range []string{"2030-01-02T03:04:05Z", "2024-02-29T23:59:59Z", "2000-03-01T00:00:00Z", "1999-12-31 12:30", "2030-01-02T03:04Z", "2030-01-02T03:04:05.5Z"} {
		layout := "2006-01-02T15:04:05"
		s := strings.Replace(v[:16], " ", "T", 1) + ":00"
		if len(v) >= 19 && v[16] == ':' {
			s = strings.Replace(v[:19], " ", "T", 1)
		}
		want, err := time.Parse(layout, s)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := decEpoch(v)
		if !ok || got != want.Unix() {
			t.Errorf("%s: %d %v, want %d", v, got, ok, want.Unix())
		}
		if back := decISO(want.Unix()); back != s+"Z" {
			t.Errorf("%s back as %s", v, back)
		}
	}
	for _, v := range []string{"", "soon", "2030-01-02", "2030/01/02T03:04", "2030-01-02X03:04:05Z"} {
		if _, ok := decEpoch(v); ok {
			t.Errorf("%q read as a time", v)
		}
	}
}

func TestDecScopeCites(t *testing.T) {
	for _, c := range []struct {
		line string
		want bool
	}{
		{"- scope_confirmed_cite: DP-7-1", true},
		{"**scope_confirmed_cite**: `DP-7-1`", true},
		{"scope_confirmed_cite:DP-7-1 (timed)", true},
		{"- scope_confirmed_cite: DP-7-11", false},
		{"- scope_confirmed_cite: DP-7-2, later scope_confirmed_cite: DP-7-1", true},
		{"- scope_confirmed: DP-7-1", false},
		{"- scope_confirmed_cite: the operator, not DP-7-1", false},
	} {
		if got := DecScopeCites([]string{"other", c.line}, "DP-7-1"); got != c.want {
			t.Errorf("%q: %v", c.line, got)
		}
	}
}
