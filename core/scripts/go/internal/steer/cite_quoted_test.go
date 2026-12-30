package steer

import (
	"errors"
	"fmt"
	"io/fs"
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
	pasteAt    = 20000 // when a message quotes an entry, more than the window after the entry's own time
	pasteOwner = "5e55-orig"
)

// typedEntry is a typed request on record: said at second 10 unless a test gives another second.
func typedEntry(s int, body string) string {
	return record.DecHistFormat(record.DecHistEntry{Heading: strings.Replace(at(s), ".000Z", "Z", 1) + " -- (typed)", Before: []string{"- Session: " + pasteOwner}, Body: body})
}

func pickedEntry(s int, session, body string) string {
	return entry(strings.Replace(at(s), ".000Z", "Z", 1)+" -- AskUserQuestion", session, true, body)
}

// pasteCorpus is a corpus of one member with the lines, last written when the last of them can have been, beside the
// transcript of the session whose entries are quoted.
func pasteCorpus(t *testing.T, lines ...any) string {
	t.Helper()
	dir := corpus(t, map[string][]byte{"s.jsonl": jsonl(t, lines...), pasteOwner + ".jsonl": jsonl(t, userText(9, "good morning to you all"))})
	written(t, filepath.Join(dir, "s.jsonl"), t0.Add(2*pasteAt*time.Second))
	return dir
}

// Words that stand only in a recorded entry quoted in a message are not the operator's at the message's time.
func TestCiteQuotedHistory(t *testing.T) {
	typed := typedEntry(10, quote)
	picked := pickedEntry(20, pasteOwner, quote)
	pruned := pickedEntry(30, "5e55-gone", "paint the fence green today")
	hollow := typedEntry(40, "nothing\x00 "+quote)
	bad := typedEntry(50, "caf\xe9 "+quote)
	// Entries that are damaged: one with no byte count, one with a wrong one.
	count := fmt.Sprintf("- Bytes: %d\n", len(quote))
	uncounted := strings.Replace(typedEntry(60, quote), count, "", 1)
	miscounted := strings.Replace(typedEntry(70, quote), count, fmt.Sprintf("- Bytes: %d\n", len(quote)+1), 1)
	// A wrong count that no hash can place: the hash is changed too.
	unplaced := wrongHash(t, strings.Replace(typedEntry(75, quote), count, fmt.Sprintf("- Bytes: %d\n", len(quote)+1), 1))
	reminded := pickedEntry(80, pasteOwner, "noted "+reminderOpen+"x"+reminderClose+" "+quote)
	marked := pickedEntry(90, pasteOwner, quote+` is "the one"`)
	w, _ := world(t)
	put(t, record.HistoryRequestsPath(w), []byte(typed+hollow+bad+uncounted+miscounted+unplaced))
	history(t, w, picked, pruned, reminded, marked)
	msg := func(text string) []any { return []any{userText(pasteAt, text)} }
	said := CiteMatch + " " + at(pasteAt)
	for _, c := range []struct {
		name  string
		quote string
		at    string
		lines []any
		want  string
	}{
		{"only a paste of a typed request", quote, at(pasteAt), msg(typed), CiteNoMatch},
		{"only a paste of a picked answer", quote, at(pasteAt), msg(picked), CiteNoMatch},
		{"a paste between other words", quote, at(pasteAt), msg("see what I said:\n" + typed + "thank you"), CiteNoMatch},
		{"a paste of an answer between other words", quote, at(pasteAt), msg("see what I said:\n" + picked + "thank you"), CiteNoMatch},
		{"two pastes", quote, at(pasteAt), msg(typed + picked), CiteNoMatch},
		{"a paste, no stated time", quote, "", msg(typed), CiteNoMatch},
		{"a paste in a picked answer", quote, at(pasteAt), []any{question(pasteAt-1, "q1"), answered(pasteAt, "q1", `"Which one?"="`+typed+`"`)}, CiteNoMatch},
		{"a paste in a command's arguments", quote, at(pasteAt), []any{typedCommand(pasteAt, "status", strings.ReplaceAll(typed, "\n", `\n`))}, CiteNoMatch},
		{"a paste queued mid-turn", quote, at(pasteAt), []any{attachment(pasteAt, obj{"type": "queued_command", "prompt": typed, "origin": obj{"kind": "human"}})}, CiteNoMatch},
		// The answer's own session has no transcript beside the corpus: the refusal says so.
		{"a paste of an answer whose transcript is gone", "paint the fence green today", at(pasteAt), msg(pruned), CitePruned},

		{"own words above the paste", quote, at(pasteAt), msg("yes, " + quote + "\n" + typed), said},
		{"own words below the paste", quote, at(pasteAt), msg(typed + quote), said},
		{"own words below two pastes", quote, at(pasteAt), msg(typed + picked + quote), said},
		{"own words over two lines", quote, at(pasteAt), msg(typed + "ship the blue\nwidget now"), said},
		{"own words under a heading of the operator's", quote, at(pasteAt), msg("## My plan\n" + quote), said},
		{"the same shape in no history", quote, at(pasteAt), msg(typedEntry(11, quote)), said},
		{"the original at its own time", quote, at(10), append([]any{userText(10, quote)}, msg(typed)...), CiteMatch + " " + at(10)},
		{"the original, no stated time", quote, "", append([]any{userText(10, quote)}, msg(typed)...), CiteMatch + " " + at(10)},

		// The words stand whole in the paste, so the text holds them; the own lines would hold them only when joined.
		{"own lines on two sides of the paste", quote, at(pasteAt), msg("ship the blue\n" + typed + "widget now"), CiteNoMatch},
		// The hash shows where this entry's body ends, so it is on record and its paste is a quote.
		{"a paste of an entry with a wrong byte count", quote, at(pasteAt), msg(miscounted), CiteNoMatch},

		// The stated limits: each of these is read as the operator's own text.
		{"a paste with a sign before each line", quote, at(pasteAt), msg("> " + strings.ReplaceAll(typed, "\n", "\n> ")), said},
		{"a paste with CRLF line ends", quote, at(pasteAt), msg(strings.ReplaceAll(typed, "\n", "\r\n")), said},
		{"a paste of an entry whose words hold a NUL", quote, at(pasteAt), msg(hollow), said},
		{"a paste of an entry whose words are not UTF-8", quote, at(pasteAt), msg(strings.ReplaceAll(bad, "\xe9", "\uFFFD")), said},
		{"a paste that opens a second text block", quote, at(pasteAt), []any{userBlocks(pasteAt, textBlock("see this"), textBlock(typed))}, said},
		{"a paste of an entry with no byte count", quote, at(pasteAt), msg(uncounted), said},
		{"a paste of an entry whose byte count and hash are both wrong", quote, at(pasteAt), msg(unplaced), said},
		{"a paste of an entry whose words hold a reminder block", quote, at(pasteAt), msg(reminded), said},
		{"a paste of an entry whose words hold a double quote mark", quote, at(pasteAt), msg(marked), CiteNoMatch},
		{"the same paste in a picked answer", quote, at(pasteAt), []any{question(pasteAt-1, "q1"), answered(pasteAt, "q1", `"Which one?"="`+marked+`"`)}, said},
	} {
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: pasteCorpus(t, c.lines...)}, Quote: c.quote, AuthorizedAt: c.at})
		exit := 1
		if strings.HasPrefix(c.want, CiteMatch) {
			exit = 0
		}
		if a.Answer != c.want || a.Exit != exit || a.Unread {
			t.Errorf("%s: %+v, want %q", c.name, a, c.want)
		}
	}

	// A paste outside the window was not said there either; the operator's own words were.
	for text, want := range map[string]string{
		typed: ", no genuine operator message carried it within +/-7200s of the cited authorization time ",
		quote: "1 operator turn(s) carried it outside the +/-7200s window",
	} {
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: pasteCorpus(t, userText(pasteAt, text))}, Quote: quote, AuthorizedAt: at(2 * pasteAt)})
		if a.Exit != 1 || a.Answer != CiteNoMatch || !strings.Contains(a.Report, want) {
			t.Errorf("outside the window, %q: %+v", text, a)
		}
	}

	// The histories a caller names stand in for the World's, each for its own.
	other := t.TempDir()
	requests, answers := filepath.Join(other, record.HistoryRequestsName), filepath.Join(other, record.HistoryAnswersName)
	theirs := typedEntry(12, quote)
	put(t, requests, []byte(theirs))
	for _, c := range []struct {
		name, text        string
		requests, answers string
		match             bool
	}{
		{"known in the named history", theirs, requests, answers, false},
		{"known in the World's only, which is not asked", typed, requests, answers, true},
		{"known in the named history, which is not named", theirs, "", "", true},
		{"the answers history alone is named", typed, "", answers, false},
	} {
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: pasteCorpus(t, userText(pasteAt, c.text))}, Quote: quote, AuthorizedAt: at(pasteAt), Requests: c.requests, Answers: c.answers})
		if (a.Exit == 0) != c.match || (a.Answer == said) != c.match || a.Exit > 1 {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
}

// A history that is there and cannot be read ends the question only when the answer depends on it.
func TestCiteUnreadHistory(t *testing.T) {
	typed := typedEntry(10, quote)
	paste := userText(pasteAt, "see what I said:\n"+typed)
	for _, path := range []func(base.World) string{record.HistoryRequestsPath, record.HistoryAnswersPath} {
		w, _ := world(t)
		log := path(w)
		if err := os.MkdirAll(log, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct {
			name      string
			lines     []any
			since, at string
			want      string // "" for a question that cannot be answered
		}{
			{"the paste alone, a stated time", []any{paste}, "", at(pasteAt), ""},
			{"the paste alone, no stated time", []any{paste}, "", "", ""},
			{"the paste alone, at the lower bound", []any{paste}, at(pasteAt), "", ""},
			{"a plain message after it", []any{paste, userText(pasteAt+1, quote)}, "", at(pasteAt), CiteMatch + " " + at(pasteAt+1)},
			{"a plain message before it", []any{userText(pasteAt-1, quote), paste}, "", at(pasteAt), CiteMatch + " " + at(pasteAt-1)},
			{"the paste outside the window", []any{paste}, "", at(2 * pasteAt), CiteNoMatch},
			{"the paste before the lower bound", []any{paste}, at(pasteAt + 1), "", CiteNoMatch},
			{"the paste with no time", []any{userText(pasteAt, typed).with("timestamp", nil)}, "", "", CiteNoMatch},
			{"a heading over other words", []any{userText(pasteAt, "## My plan\npaint the fence")}, "", at(pasteAt), CiteNoMatch},
		} {
			a := Cite(w, CiteQuery{Corpus: Corpus{Dir: pasteCorpus(t, c.lines...)}, Quote: quote, Since: c.since, AuthorizedAt: c.at})
			exit := 1
			switch {
			case c.want == "":
				exit = 2
			case strings.HasPrefix(c.want, CiteMatch):
				exit = 0
			}
			if a.Answer != c.want || a.Exit != exit || a.Unread != (exit == 2) {
				t.Errorf("%s, %s: %+v, want %q", filepath.Base(log), c.name, a, c.want)
			}
			if note := strings.Join(a.Notes, "\n"); exit == 2 && (len(a.Notes) != 1 || !strings.Contains(note, "the operator history "+log+" cannot be read: ") || !strings.Contains(note, at(pasteAt))) {
				t.Errorf("%s, %s: the note is %q", filepath.Base(log), c.name, note)
			}
		}

		// The members that can hold the cited moment hold the paste only; the plain message stands in an older one.
		dir := pasteCorpus(t, paste)
		early := filepath.Join(dir, "early.jsonl")
		put(t, early, jsonl(t, userText(pasteAt-1, quote)))
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, AuthorizedAt: at(pasteAt)})
		if a.Exit != 0 || a.Answer != CiteMatch+" "+at(pasteAt-1) || a.Report != "cite: scanned 3 transcript(s) from "+dir {
			t.Errorf("%s, a plain message in an older member: %+v", filepath.Base(log), a)
		}
	}

	// A history that is not there, or a link to nothing, is no history: the paste is the operator's text.
	w, _ := world(t)
	ask := func(w base.World) CiteAnswer {
		return Cite(w, CiteQuery{Corpus: Corpus{Dir: pasteCorpus(t, paste)}, Quote: quote, AuthorizedAt: at(pasteAt)})
	}
	if a := ask(w); a.Exit != 0 || a.Answer != CiteMatch+" "+at(pasteAt) {
		t.Errorf("no history: %+v", a)
	}
	log := record.HistoryRequestsPath(w)
	if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(filepath.Dir(log), "gone"), log); err != nil {
		t.Fatal(err)
	}
	if a := ask(w); a.Exit != 0 || a.Answer != CiteMatch+" "+at(pasteAt) {
		t.Errorf("a link to nothing: %+v", a)
	}

	// A pipe with the history's name is one that cannot be read, and is never opened.
	w, _ = world(t)
	log = record.HistoryRequestsPath(w)
	basetest.Pipe(t, log)
	w, opened := basetest.PlainOnly(w)
	if a := ask(w); a.Exit != 2 || !a.Unread || !strings.Contains(strings.Join(a.Notes, "\n"), log) {
		t.Errorf("a pipe: %+v", a)
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}

// readCounts counts the reads of each file.
type readCounts struct {
	base.FS
	n map[string]int
}

func (f readCounts) ReadFile(p string) ([]byte, error) {
	f.n[p]++
	return f.FS.ReadFile(p)
}

// The histories are read when an answer depends on them, and then once.
func TestCiteHistoryReads(t *testing.T) {
	typed := typedEntry(10, quote)
	const second = "paint the fence green today"
	plain := userText(pasteAt, quote)
	for _, c := range []struct {
		name  string
		lines []any
		pairs []CitePair
		want  int
	}{
		{"no heading line", []any{plain}, []CitePair{{quote, at(pasteAt)}}, 0},
		{"a heading over other words", []any{userText(pasteAt-1, "## My plan\npaint the fence"), plain}, []CitePair{{quote, at(pasteAt)}}, 0},
		{"two pairs that depend on them", []any{userText(pasteAt, quote+"\n"+typed), userText(pasteAt+1, second+"\n"+typed)}, []CitePair{{quote, at(pasteAt)}, {second, ""}}, 1},
	} {
		w, _ := world(t)
		put(t, record.HistoryRequestsPath(w), []byte(typed))
		history(t, w, pickedEntry(20, pasteOwner, "something else entirely"))
		n := map[string]int{}
		w.FS = base.FSOver(readCounts{w.FS, n}, w.FS)
		got, err := CiteBatch(w, Corpus{Dir: pasteCorpus(t, c.lines...)}, "", c.pairs)
		if err != nil || len(got) != len(c.pairs) {
			t.Fatalf("%s: %v, %d answers", c.name, err, len(got))
		}
		for i, a := range got {
			if a.Exit != 0 {
				t.Errorf("%s, pair %d: %+v", c.name, i, a)
			}
		}
		if r, a := n[record.HistoryRequestsPath(w)], n[record.HistoryAnswersPath(w)]; r != c.want || a != c.want || len(n) == 0 {
			t.Errorf("%s: the requests history was read %d times, the answers history %d, want %d", c.name, r, a, c.want)
		}
	}
}

// The accepted-capture route takes no answer that quotes an entry on record. The reading by counts takes such an answer
// whole; the reading by headings cuts it at the quoted heading, and both must take it.
func TestCiteCapturedQuote(t *testing.T) {
	const gone = "5e55-gone"
	first := pickedEntry(10, gone, "keep it as it is")
	pasted := strings.TrimRight(first, "\n")
	stamp := strings.Replace(at(pasteAt), ".000Z", "Z", 1)
	at0, ok := ParseTime(at(pasteAt), nil)
	if !ok {
		t.Fatal("the time of the answer cannot be read")
	}
	for _, c := range []struct {
		name, body string
		byHeadings bool
		want       string
	}{
		{"a quoted entry", "yes, do it\n" + pasted, false, CitePruned},
		{"only a quoted entry", pasted, false, CitePruned},
		{"the same lines, each with a sign before it", "yes, do it\n> " + strings.ReplaceAll(pasted, "\n", "\n> "), true, CiteMatch + " " + stamp},
	} {
		w, _ := world(t)
		// An answer from outside the window that holds the words on one line, with no heading at a line start: the check for a
		// pruned transcript finds them there, so the route is asked. It is no answer to accept.
		outside := pickedEntry(20, gone, "as I said: "+strings.ReplaceAll(c.body, "\n", " "))
		history(t, w, first, outside, pickedEntry(pasteAt, gone, c.body))
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: oneFile(t, userText(5, "good morning to you all"))}, Quote: c.body, AuthorizedAt: at(pasteAt), AcceptCaptured: true})
		if a.Answer != c.want || (a.Exit == 0) != c.byHeadings || (a.Route == RouteCaptured) != c.byHeadings {
			t.Errorf("%s: %+v, want %q", c.name, a, c.want)
		}

		log := record.HistoryAnswersPath(w)
		text, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		hist, err := record.DecHistReadBytes(w, log)
		if err != nil {
			t.Fatal(err)
		}
		var cut []record.DecHistEntry
		for _, p := range headingPieces(string(text))[1:] {
			cut = append(cut, headingEntry(p))
		}
		none := func(string) bool { return false }
		if got, _, ok := captured(hist.Entries, QuoteNormal(c.body), at0, none); !ok || got != stamp {
			t.Errorf("%s, by counts: %q %v", c.name, got, ok)
		}
		if got, _, ok := captured(cut, QuoteNormal(c.body), at0, none); ok != c.byHeadings || ok && got != stamp {
			t.Errorf("%s, by headings: %q %v, want %v", c.name, got, ok, c.byHeadings)
		}
	}
}

func TestOwnRuns(t *testing.T) {
	line := func(text string, quoted bool) record.DecHistLine {
		return record.DecHistLine{Text: text, Quoted: quoted}
	}
	for _, c := range []struct {
		name string
		in   []record.DecHistLine
		want []string
	}{
		{"none", nil, nil},
		{"only quoted", []record.DecHistLine{line("q", true)}, nil},
		{"one run", []record.DecHistLine{line("a", false), line("", false), line("b", false)}, []string{"a\n\nb"}},
		{"a quote between", []record.DecHistLine{line("a", false), line("b", false), line("q", true), line("q", true), line("c", false)}, []string{"a\nb", "c"}},
		{"a quote at each end", []record.DecHistLine{line("q", true), line("a", false), line("q", true)}, []string{"a"}},
	} {
		if got := OwnRuns(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestOwnLines(t *testing.T) {
	w, _ := world(t)
	typed := typedEntry(10, quote)
	put(t, record.HistoryRequestsPath(w), []byte(typed))
	lines, err := OwnLines(w, "", "")("yes\n" + typed + "thanks")
	if err != nil || !reflect.DeepEqual(OwnRuns(lines), []string{"yes", "thanks"}) {
		t.Errorf("a quoted entry: %q %v", OwnRuns(lines), err)
	}
	// The error names the history and is the read's own: a caller can print the reason and ask what it was.
	shut := w
	log := record.HistoryAnswersPath(w)
	shut.FS = base.FSOver(shutFile{w.FS, log}, w.FS)
	split := OwnLines(shut, "", "")
	for i := 0; i < 2; i++ {
		if lines, err := split("yes\n" + typed); lines != nil || !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), log) || !strings.Contains(err.Error(), fs.ErrPermission.Error()) {
			t.Errorf("a history that cannot be read, call %d: %v %v", i, lines, err)
		}
	}
	// With neither history to be read the error names both, each with its own reason; a citation's one note does too.
	both, _ := world(t)
	logs := []string{record.HistoryRequestsPath(both), record.HistoryAnswersPath(both)}
	put(t, logs[0], []byte(typed))
	put(t, logs[1], nil)
	for _, log := range logs {
		both.FS = base.FSOver(shutFile{both.FS, log}, both.FS)
	}
	dir := pasteCorpus(t, userText(pasteAt, typed))
	_, err = OwnLines(both, "", "")("yes\n" + typed)
	if err == nil {
		t.Fatal("two histories that cannot be read: no error")
	}
	a := Cite(both, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: quote, AuthorizedAt: at(pasteAt)})
	if a.Exit != 2 || !a.Unread || len(a.Notes) != 1 || strings.Contains(a.Notes[0], "\n") {
		t.Fatalf("two histories that cannot be read, a citation: %+v", a)
	}
	for _, log := range logs {
		want := "the operator history " + log + " cannot be read: stat " + log + ": " + fs.ErrPermission.Error()
		if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), want) || !strings.Contains(a.Notes[0], want) {
			t.Errorf("two histories that cannot be read: %q is not in %v, or not in %q", want, err, a.Notes[0])
		}
	}
	lines, err = split("yes\nthanks")
	if err != nil || !reflect.DeepEqual(OwnRuns(lines), []string{"yes\nthanks"}) {
		t.Errorf("a history that cannot be read, a message with no heading line: %v %v", lines, err)
	}
}

// shutFile is a file layer in which one file may not be looked at.
type shutFile struct {
	base.FS
	path string
}

func (f shutFile) Stat(p string) (base.Info, error) {
	if p == f.path {
		return base.Info{}, &fs.PathError{Op: "stat", Path: p, Err: fs.ErrPermission}
	}
	return f.FS.Stat(p)
}
