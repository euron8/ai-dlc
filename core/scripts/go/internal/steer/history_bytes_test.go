package steer

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// The accepted-capture route is refused by an equal entry whose transcript was read. An entry repeated with a number
// written another way is such an entry, as in the shell, which reads this history with no reader of quotes.
func TestCiteCapturedReadsEveryEntry(t *testing.T) {
	stamp, next := strings.Replace(at(10), ".000Z", "Z", 1), strings.Replace(at(11), ".000Z", "Z", 1)
	for _, c := range []struct {
		name, copy string
		exit       int
	}{{"no copy", "", 0}, {"a copy with the number the citation has", "5e0", 1}, {"a copy with another number", "6", 0}} {
		w, _ := world(t)
		dir := oneFile(t, userText(5, "good morning to you all"))
		put(t, filepath.Join(dir, "5e55-here.jsonl"), jsonl(t, userText(5, "nothing of note here")))
		first := entry(stamp+" -- AskUserQuestion", "5e55-here", true, "5.0\n"+quote)
		text := first
		if c.copy != "" {
			text += strings.Replace(first, "\n5.0\n", "\n"+c.copy+"\n", 1)
		}
		history(t, w, text, entry(next+" -- AskUserQuestion", "5e55-gone", true, "5e0\n"+quote))
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: "5e0\n" + quote, AuthorizedAt: at(10), AcceptCaptured: true})
		if a.Exit != c.exit {
			t.Errorf("%s: %+v, want exit %d", c.name, a, c.exit)
		}
	}
}

// A session is named by an entry whose body holds a NUL too: its count is that of the whole body.
func TestTimedPrunedReadsWholeLines(t *testing.T) {
	for body, want := range map[string]string{"a\x00b\ntake B for " + dp: TimedPruned, "a\x00b\ntake B": TimedNoHeading} {
		w, _ := world(t)
		file := filepath.Join(t.TempDir(), "s.jsonl")
		put(t, file, jsonl(t, userText(5, "good morning to you all")))
		put(t, record.HistoryRequestsPath(w), []byte(entry(strings.Replace(at(10), ".000Z", "Z", 1)+" -- /status", "5e55-gone", false, body)))
		if a := Timed(w, TimedQuery{Corpus: Corpus{Transcript: file}, ID: dp}); a.Answer != want {
			t.Errorf("%q: %q, want %q: %v", body, a.Answer, want, a.Notes)
		}
	}
}
