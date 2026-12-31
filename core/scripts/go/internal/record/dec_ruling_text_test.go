package record

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// decRulingFindings judges one row that cites source, its ruling being text, against one history of either kind.
func decRulingFindings(t *testing.T, g *decRulingGrammar, source, text, requests, answers string) []string {
	t.Helper()
	rec := decRulingParse(g, []byte("# Rulings\n\n"+decRulingRowOf(source, text)))
	if len(rec.Rows) != 1 || rec.Rows[0].Value[decRulingRuling] != text {
		t.Fatalf("the row does not hold the ruling %q: %+v", text, rec.Rows)
	}
	src := decRulingSources{
		Requests: decRulingHistory{Present: true, DecHistPlaces: DecHistPlacesOf([]byte(requests))},
		Answers:  decRulingHistory{Present: true, DecHistPlaces: DecHistPlacesOf([]byte(answers))},
	}
	for _, d := range decRulingRequestSeed(g).decisions {
		src.Decisions = append(src.Decisions, decRulingFile{Present: true, Lines: decRulingLines([]byte(d))})
	}
	return decRulingTexts(decRulingJudge(g, rec, src))
}

// decHistLineOf is the number of the last line of a history that is l.
func decHistLineOf(t *testing.T, hist, l string) string {
	t.Helper()
	for i, lines := len(splitLines([]byte(hist))), splitLines([]byte(hist)); i > 0; i-- {
		if lines[i-1] == l {
			return strconv.Itoa(i)
		}
	}
	t.Fatalf("the history holds no line %q", l)
	return ""
}

// decRulingTyped is a message that holds every line the judge looks for, then a whole entry pasted, then a heading.
func decRulingTyped(g *decRulingGrammar, pasted string) string {
	return strings.Join([]string{
		"Use the short one.", "",
		decRulingSHALine + decRulingSHA("other"),
		decRulingQuestionLine + g.needle(decRulingTestHeader) + "gate-stop",
		"- Pending decision: DP-9-9",
		"```",
		pasted + "## Heading",
		"last words", "",
	}, "\n")
}

// What stands in the text of a message is no field of its entry and no entry. Each row stands beside the nearest one
// that is answered the other way.
func TestDecRulingAnswerText(t *testing.T) {
	g := decRulingReal(t)
	question := decRulingQuestionLine + g.needle(decRulingTestHeader) + "pipeline-family; expires=S7"
	entry := func(second, body string) string {
		return DecHistFormat(DecHistEntry{Heading: "2030-01-02T03:04:" + second + "Z -- AskUserQuestion",
			Before: []string{"- Session: s", question}, Body: body})
	}
	own := func(second string) string { return "## 2030-01-02T03:04:" + second + "Z -- AskUserQuestion" }
	first := HistoryAnswersHeader + entry("01", "a\n\nb\n")
	pasted := entry("07", decRulingTestText)
	typed := decRulingTyped(g, pasted)
	odd := "a\r\nb\x00c\n" + decRulingSHALine + "\xff\n"
	count := func(n int) string { return decHistCount + strconv.Itoa(n) + "\n" }
	size := len(decRulingTestText)
	cutOff := decHistCut(t, entry("04", "one\ntwo"), "two")
	insert := func(line, before string) string {
		s := entry("05", decRulingTestText)
		if strings.Count(s, before) != 1 {
			t.Fatalf("%q does not stand once in %q", before, s)
		}
		return strings.Replace(s, before, line+before, 1)
	}

	const (
		mismatch = "unsourced: sha256(ruling) does not equal the entry's SHA256 (line L)"
		notHead  = "unsourced: line L of A is not an AskUserQuestion entry heading"
		damaged  = "unsourced: the entry at line L " + decRulingDamaged
		noHash   = "unsourced: the entry at line L carries no SHA256 line"
	)
	noQuestion := "unsourced: the question at line L does not carry '" + g.Marker.Prefix + "<match>" + g.Marker.ClassPrefix +
		"<class>' for the row's match (the answer is not to a standing-ruling proposal)"
	for _, c := range []struct {
		name, hist, cited string // cited is a line that the history holds, cited where it stands last
		text, want        string // in want L is the cited line's number, C the damaged entry's and A the file; "" is sourced
	}{
		{"its own lines decide", first + entry("05", typed) + entry("06", "x"), own("05"), typed, ""},
		{"a plain text", first + entry("05", decRulingTestText) + entry("06", "x"), own("05"), decRulingTestText, ""},
		{"a ruling whose hash is typed in the text", first + entry("05", typed), own("05"), "other", mismatch},
		{"words that only their typed hash backs", first + entry("05", "go\n"+decRulingSHALine+decRulingSHA("other")), own("05"), "other", mismatch},
		{"an entry pasted in a sound text", first + entry("05", typed), own("07"), decRulingTestText, notHead},
		{"that entry on its own", first + entry("05", "x") + pasted, own("07"), decRulingTestText, ""},
		{"a text of a CR, a NUL and bytes that are none", first + entry("05", odd) + entry("06", "x"), own("05"), odd, ""},
		{"the same less its last newline", first + entry("05", odd) + entry("06", "x"), own("05"), strings.TrimSuffix(odd, "\n"), mismatch},
		{"an entry taken in by one cut off", first + cutOff + entry("05", decRulingTestText), own("05"), decRulingTestText,
			"unsourced: line L stands in the text of the damaged entry '" + own("04") + "' at line C of A"},
		{"an entry behind a whole one", first + entry("04", "one\ntwo") + entry("05", decRulingTestText), own("05"), decRulingTestText, ""},
		{"an entry with a count one too large", first + strings.Replace(entry("05", decRulingTestText), count(size), count(size+1), 1), own("05"), decRulingTestText, damaged},
		{"an entry with no count", first + strings.Replace(entry("05", decRulingTestText), count(size), "", 1) + entry("06", "x"), own("05"), decRulingTestText, damaged},
		{"an entry with no text", first + decHistCut(t, entry("05", decRulingTestText), "\n"+decHistFenceOpen) + entry("06", "x"), own("05"), decRulingTestText, damaged},
		{"an entry whose text was edited", first + strings.Replace(entry("05", decRulingTestText), "\nAlways.\n", "\nAlways!\n", 1), own("05"), decRulingTestText, damaged},
		{"its hash behind its text", first + decHistLineMoved(t, entry("05", decRulingTestText), decRulingSHALine+decRulingSHA(decRulingTestText)) + entry("06", "x"), own("05"), decRulingTestText, noHash},
		{"its question behind its text", first + decHistLineMoved(t, entry("05", decRulingTestText), question) + entry("06", "x"), own("05"), decRulingTestText, noQuestion},
		{"a heading with no date above its hash", first + insert("## x\n", decRulingSHALine), own("05"), decRulingTestText, noHash},
		{"another line above its hash", first + insert("### x\n", decRulingSHALine), own("05"), decRulingTestText, ""},
		{"two hash lines, the first the text's", first + insert(decRulingSHALine+decRulingSHA("other")+"\n", "\n"+decHistFenceOpen), own("05"), decRulingTestText, ""},
		{"two hash lines, the second the text's", first + insert(decRulingSHALine+decRulingSHA("other")+"\n", "\n"+decHistFenceOpen), own("05"), "other", mismatch},
		{"an empty hash line", first + strings.Replace(entry("05", decRulingTestText), decRulingSHA(decRulingTestText), "", 1), own("05"), decRulingTestText, noHash},
		{"no hash and a count one too large", first + strings.Replace(strings.Replace(entry("05", decRulingTestText), count(size), count(size+1), 1), decRulingSHALine+decRulingSHA(decRulingTestText)+"\n", "", 1), own("05"), decRulingTestText, damaged},
	} {
		line := decHistLineOf(t, c.hist, c.cited)
		got := decRulingFindings(t, g, g.Answers+":"+line, c.text, "", c.hist)
		var want []string
		if c.want != "" {
			w := strings.Replace(c.want, "line L", "line "+line, 1)
			if strings.Contains(w, "line C") {
				w = strings.Replace(w, "line C", "line "+decHistLineOf(t, c.hist, own("04")), 1)
			}
			want = []string{"SR-1: " + strings.Replace(w, " of A", " of "+g.Answers, 1)}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, want)
		}
	}
}

func TestDecRulingRequestText(t *testing.T) {
	g := decRulingReal(t)
	const pending = "- Pending decision: DP-7-1"
	head := func(second string) string { return "2030-01-02T03:04:" + second + "Z -- UserPromptSubmit" }
	entry := func(second, body string, after ...string) string {
		return DecHistFormat(DecHistEntry{Heading: head(second), Before: []string{"- Session: s"}, After: after, Body: body})
	}
	first := HistoryRequestsHeader + entry("01", "a\n\nb\n", pending)
	typed := decRulingTyped(g, entry("07", "x", pending))
	real := entry("05", decRulingTestText, pending)
	other := entry("05", "other", pending)
	cutOff := decHistCut(t, entry("04", "one\ntwo", pending), "two")
	insert := func(line, before string) string {
		if strings.Count(real, before) != 1 {
			t.Fatalf("%q does not stand once in %q", before, real)
		}
		return strings.Replace(real, before, line+before, 1)
	}
	if "## "+head("05") != decRulingTestHead {
		t.Fatalf("the entry is headed %q, the row cites %q", head("05"), decRulingTestHead)
	}

	const (
		mismatch = "unsourced: sha256(ruling) does not equal the entry's SHA256 ('H')"
		noEntry  = "unsourced: no entry headed 'H' in Q"
		damaged  = "unsourced: the entry 'H' " + decRulingDamaged
		noHash   = "unsourced: the entry 'H' carries no SHA256 line"
		noDec    = "unsourced: the entry 'H' carries no '- Pending decision:' line (the reply answered no decision block)"
	)
	taken := "unsourced: 'H' stands in the text of the damaged entry '## " + head("04") + "' at line C of Q"
	for _, c := range []struct{ name, hist, text, want string }{ // in want H is the cited heading, C the damaged entry's line and Q the file
		{"its own lines decide", first + entry("05", typed, pending) + entry("06", "x"), typed, ""},
		{"a plain text", first + real + entry("06", "x"), decRulingTestText, ""},
		{"the heading pasted in a message above", first + entry("04", decRulingTyped(g, other)) + real, decRulingTestText, ""},
		{"the heading pasted and no entry", first + entry("04", decRulingTyped(g, real)) + entry("06", "x"), decRulingTestText, noEntry},
		{"a decision typed in the text", first + entry("05", "yes\n"+pending), "yes\n" + pending, noDec},
		{"a decision of its own", first + entry("05", "yes\n"+pending, pending), "yes\n" + pending, ""},
		{"a hash typed in the text", first + strings.Replace(entry("05", typed, pending), decRulingSHALine+decRulingSHA(typed)+"\n", "", 1), "other", noHash},
		{"two entries with one heading, the first cited", first + real + other, decRulingTestText, ""},
		{"two entries with one heading, the second meant", first + other + real, decRulingTestText, mismatch},
		{"an entry taken in by one cut off", first + cutOff + real, decRulingTestText, taken},
		{"an entry behind a whole one", first + entry("04", "one\ntwo", pending) + real, decRulingTestText, ""},
		{"the first of two taken in", first + cutOff + other + real, decRulingTestText, taken},
		{"an entry with no count", first + strings.Replace(real, decHistCount+strconv.Itoa(len(decRulingTestText))+"\n", "", 1) + entry("06", "x"), decRulingTestText, damaged},
		{"the lines of a second entry inside its text", first + decHistMixed(t, real, "Always.", entry("06", "x", pending)), decRulingTestText, damaged},
		{"an entry whose text was edited", first + strings.Replace(real, "\nAlways.\n", "\nAlways!\n", 1), decRulingTestText, damaged},
		{"that second entry behind it", first + real + entry("06", "x", pending), decRulingTestText, ""},
		{"its hash behind its text", first + decHistLineMoved(t, real, decRulingSHALine+decRulingSHA(decRulingTestText)) + entry("06", "x"), decRulingTestText, noHash},
		{"its decision behind its text", first + decHistLineMoved(t, real, pending) + entry("06", "x"), decRulingTestText, noDec},
		{"a heading with no date above its hash", first + insert("## x\n", decRulingSHALine), decRulingTestText, noHash},
		{"a heading with no date above its decision", first + insert("## x\n", pending), decRulingTestText, noDec},
		{"another line above its decision", first + insert("### x\n", pending), decRulingTestText, ""},
		{"two hash lines, the first the text's", first + insert(decRulingSHALine+decRulingSHA("other")+"\n", "\n"+decHistFenceOpen), decRulingTestText, ""},
		{"two hash lines, the second the text's", first + insert(decRulingSHALine+decRulingSHA("other")+"\n", "\n"+decHistFenceOpen), "other", mismatch},
		{"an empty hash line", first + strings.Replace(real, decRulingSHA(decRulingTestText), "", 1), decRulingTestText, noHash},
		{"no hash and a count one too large", first + strings.Replace(strings.Replace(real, decHistCount+strconv.Itoa(len(decRulingTestText)), decHistCount+strconv.Itoa(len(decRulingTestText)+1), 1), decRulingSHALine+decRulingSHA(decRulingTestText)+"\n", "", 1), decRulingTestText, damaged},
	} {
		got := decRulingFindings(t, g, g.Requests+":"+decRulingTestHead, c.text, c.hist, "")
		var want []string
		if c.want != "" {
			w := c.want
			if strings.Contains(w, "line C") {
				w = strings.Replace(w, "line C", "line "+decHistLineOf(t, c.hist, "## "+head("04")), 1)
			}
			w = strings.Replace(w, "'H'", "'"+decRulingTestHead+"'", 1)
			if strings.HasSuffix(w, " Q") {
				w = strings.TrimSuffix(w, "Q") + g.Requests
			}
			want = []string{"SR-1: " + w}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, want)
		}
	}
}

// decHistMixed is what two hooks leave that write first and second line by line at one moment: the heading and the
// field lines of second stand inside the body of first, above its line at, and the rest of second behind first.
func decHistMixed(t *testing.T, first, at, second string) string {
	t.Helper()
	fields := decHistCut(t, second, "\n"+decHistFenceOpen)
	if strings.Count(first, "\n"+at+"\n") != 1 {
		t.Fatalf("the entry does not hold the line %q once: %q", at, first)
	}
	return strings.Replace(first, "\n"+at+"\n", "\n"+fields+at+"\n", 1) + strings.TrimPrefix(second, fields)
}

// decHistLineMoved is an entry whose line l stands behind its closing fence instead of above its body.
func decHistLineMoved(t *testing.T, entry, l string) string {
	t.Helper()
	if strings.Count(entry, l+"\n") != 1 {
		t.Fatalf("the entry does not hold %q once: %q", l, entry)
	}
	return strings.TrimSuffix(strings.Replace(entry, l+"\n", "", 1), "\n") + l + "\n\n"
}

// A heading that is not a dated one opens no entry, whatever stands below it. Each pair differs in the heading alone.
func TestDecRulingUndatedHeading(t *testing.T) {
	g := decRulingReal(t)
	for _, c := range []struct {
		name, stamp string
		sourced     bool
	}{
		{"a dated heading", "2030-01-02T03:04:05Z", true},
		{"an undated heading", "x", false},
	} {
		answer := c.stamp + " -- AskUserQuestion"
		answers := HistoryAnswersHeader + DecHistFormat(DecHistEntry{Heading: answer,
			Before: []string{decRulingQuestionLine + g.needle(decRulingTestHeader) + "pipeline-family"}, Body: decRulingTestText})
		line := decHistLineOf(t, answers, "## "+answer)
		request := c.stamp + " -- UserPromptSubmit"
		requests := HistoryRequestsHeader + DecHistFormat(DecHistEntry{Heading: request, After: []string{"- Pending decision: DP-7-1"}, Body: decRulingTestText})
		var wantAnswer, wantRequest []string
		if !c.sourced {
			wantAnswer = []string{"SR-1: unsourced: line " + line + " of " + g.Answers + " is not an AskUserQuestion entry heading"}
			wantRequest = []string{"SR-1: unsourced: no entry headed '## " + request + "' in " + g.Requests}
		}
		if got := decRulingFindings(t, g, g.Answers+":"+line, decRulingTestText, "", answers); !reflect.DeepEqual(got, wantAnswer) {
			t.Errorf("%s, an answer:\n got %q\nwant %q", c.name, got, wantAnswer)
		}
		if got := decRulingFindings(t, g, g.Requests+":## "+request, decRulingTestText, requests, ""); !reflect.DeepEqual(got, wantRequest) {
			t.Errorf("%s, a request:\n got %q\nwant %q", c.name, got, wantRequest)
		}
	}
}

// decRulingAt judges a row that cites source against one history of each kind and wants the one finding, "" for none.
func decRulingAt(t *testing.T, g *decRulingGrammar, name, source, text, requests, answers, want string) {
	t.Helper()
	var wanted []string
	if want != "" {
		wanted = []string{"SR-1: " + want}
	}
	if got := decRulingFindings(t, g, source, text, requests, answers); !reflect.DeepEqual(got, wanted) {
		t.Errorf("%s:\n got %q\nwant %q", name, got, wanted)
	}
}

// What stands behind a fence in the text of a damaged entry is refused; the sound entry behind that one is read.
func TestDecRulingBehindADamagedFence(t *testing.T) {
	g := decRulingReal(t)
	question := decRulingQuestionLine + g.needle(decRulingTestHeader) + "pipeline-family"
	const pasted = "## x -- AskUserQuestion"
	body := "x\n```\n" + pasted + "\n" + decRulingSHALine + decRulingSHA(decRulingTestText) + "\nafter"
	answer := func(second, body string) string {
		return DecHistFormat(DecHistEntry{Heading: "2030-01-02T03:04:" + second + "Z -- AskUserQuestion", Before: []string{question}, Body: body})
	}
	answers := HistoryAnswersHeader + decHistCut(t, answer("04", body), "after") + answer("05", decRulingTestText)
	damagedAt := decHistLineOf(t, answers, "## 2030-01-02T03:04:04Z -- AskUserQuestion")
	for _, l := range []string{pasted, decRulingSHALine + decRulingSHA(decRulingTestText)} {
		hist := HistoryAnswersHeader + decHistCut(t, answer("04", body), "after")
		line := decHistLineOf(t, hist, l)
		decRulingAt(t, g, l, g.Answers+":"+line, decRulingTestText, "", answers,
			"unsourced: line "+line+" stands in the text of the damaged entry '## 2030-01-02T03:04:04Z -- AskUserQuestion' at line "+damagedAt+" of "+g.Answers)
	}
	sound := decHistLineOf(t, answers, "## 2030-01-02T03:04:05Z -- AskUserQuestion")
	decRulingAt(t, g, "the sound answer", g.Answers+":"+sound, decRulingTestText, "", answers, "")

	request := func(second, body string) string {
		return DecHistFormat(DecHistEntry{Heading: "2030-01-02T03:04:" + second + "Z -- UserPromptSubmit", After: []string{"- Pending decision: DP-7-1"}, Body: body})
	}
	requests := HistoryRequestsHeader + decHistCut(t, request("04", body), "after") + request("05", decRulingTestText)
	at := decHistLineOf(t, requests, "## 2030-01-02T03:04:04Z -- UserPromptSubmit")
	decRulingAt(t, g, "a pasted heading", g.Requests+":"+pasted, decRulingTestText, requests, "",
		"unsourced: '"+pasted+"' stands in the text of the damaged entry '## 2030-01-02T03:04:04Z -- UserPromptSubmit' at line "+at+" of "+g.Requests)
	decRulingAt(t, g, "the sound request", g.Requests+":"+decRulingTestHead, decRulingTestText, requests, "", "")
}

func TestDecRulingOldPauseHookFenceAboveTheCount(t *testing.T) {
	g := decRulingReal(t)
	const head = "## 2030-01-02T03:04:05Z -- /a-command"
	text := "see this\n```text\n" + decRulingTestText + "\n```"
	heading := strings.TrimPrefix(head, "## ")
	for _, l := range strings.Split(text, "\n")[1:] {
		first, _, _ := strings.Cut(l, " ")
		heading += "\n" + first
	}
	old := DecHistFormat(DecHistEntry{Heading: heading,
		Before: []string{"- Session: s"}, After: []string{"- Pending decision: DP-7-1"}, Body: text})
	swap := func(s, old, with string) string {
		t.Helper()
		if strings.Count(s, old) != 1 {
			t.Fatalf("%q does not stand once in %q", old, s)
		}
		return strings.Replace(s, old, with, 1)
	}
	sha := decRulingSHALine + decRulingSHA(text) + "\n"
	const pending = "- Pending decision: DP-7-1\n"
	for _, c := range []struct{ name, hist, want string }{
		{"the hook's shape", old, ""},
		{"a decision above the count alone", swap(swap(old, pending, ""), "- Session: s\n", pending+"- Session: s\n"),
			"unsourced: the entry '" + head + "' carries no '- Pending decision:' line (the reply answered no decision block)"},
		{"a hash above the count alone", swap(swap(old, sha, ""), "- Session: s\n", sha+"- Session: s\n"),
			"unsourced: the entry '" + head + "' carries no SHA256 line"},
		{"an empty hash line", swap(old, sha, decRulingSHALine+"\n"), "unsourced: the entry '" + head + "' carries no SHA256 line"},
	} {
		decRulingAt(t, g, c.name, g.Requests+":"+head, text, HistoryRequestsHeader+c.hist, "", c.want)
	}
}
