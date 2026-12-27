package steer

import (
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// The accepted-capture route takes an answer only when the history read by its counts and read by its headings alone
// each hold one that it accepts. An entry whose count is too large by the length of the next one would hide that one
// from the first reading, and it can be the one that refuses.
func TestCiteCapturedReadsByHeadings(t *testing.T) {
	stamp := func(s int) string { return strings.Replace(at(s), ".000Z", "Z", 1) + " -- AskUserQuestion" }
	here := entry(stamp(10), "5e55-here", true, quote)
	gone := entry(stamp(11), "5e55-gone", true, quote)
	// large is an entry whose count is too large by n.
	large := func(second, n int) string {
		long := strings.Repeat("0", n)
		return strings.Replace(entry(stamp(second), "5e55-gone", true, "x"+long+"\nother words"), "\nx"+long+"\n", "\nx\n", 1)
	}
	late := entry(stamp(12), "5e55-gone", true, "other words")
	inBody := func(body string) string { return entry(stamp(11), "5e55-gone", true, body) }
	dated := func(was, is, e string) string { return strings.Replace(e, was, is, 1) }
	later, between := entry(stamp(50), "5e55-gone", true, "other words"), entry(stamp(5), "5e55-gone", true, "other words")
	said := quote + "\n- Session: 5e55-here"
	for _, c := range []struct {
		name, quote, history string
		exit                 int
	}{
		{"no entry before it", quote, gone, 0},
		{"the refusing entry seen", quote, here + gone, 1},
		{"the refusing entry behind a right count", quote, large(8, 0) + here + gone, 1},
		{"behind a count larger by its length", quote, large(8, len(here)) + here + gone, 1},
		{"behind a count larger by one more", quote, large(8, len(here)+1) + here + gone, 1},
		{"a large count, and no refusing entry", quote, large(8, len(gone)+1) + gone, 0},
		{"a count that takes the answer in", quote, large(8, len(gone)) + gone, 1},
		{"a later entry behind a large count", quote, large(8, len(late)) + late + gone, 1},
		{"an earlier entry behind a large count", quote, large(8, len(large(9, 0))) + large(9, 0) + gone, 0},
		{"a line in the body that opens as a heading", quote + "\n## more", inBody(quote + "\n## more"), 1},
		{"a line in the body that nearly does", quote + "\n##more", inBody(quote + "\n##more"), 0},
		{"a fence line in the body", quote + "\n```\nmore", inBody(quote + "\n```\nmore"), 1},
		{"a line in the body that is nearly a fence", quote + "\n```x\nmore", inBody(quote + "\n```x\nmore"), 0},
		{"a heading after a carriage return in the body", quote + "\r## more", inBody(quote + "\r## more"), 1},
		{"a heading after U+2028 in the body", quote + "\u2028## more", inBody(quote + "\u2028## more"), 1},
		{"a byte that is not valid UTF-8", quote + "\xff", inBody(quote + "\xff"), 1},
		{"a letter that is not ASCII", quote + "\u00e9", inBody(quote + "\u00e9"), 0},
		{"a refusing entry at 24:00:00", quote, dated("2030-01-02T01:00:10Z", "2030-01-01T24:00:00Z", here) + gone, 1},
		{"other words at 24:00:00, later than the answer", quote, dated("2030-01-02T01:00:12Z", "2030-01-02T24:00:00Z", late) + gone, 1},
		{"other words at 23:59:59", quote, dated("2030-01-02T01:00:12Z", "2030-01-01T23:59:59Z", late) + gone, 0},
		{"an order hidden by a count, and a heading that ends in a carriage return", quote, large(1, len(later)) + later + strings.Replace(between, "Question\n", "Question\r\n", 1) + gone, 1},
		{"the same and a heading that ends in a newline", quote, large(1, len(later)) + later + between + gone, 0},
		{"a refusing entry with no heading mark, before the first heading", quote, strings.TrimPrefix(here, "## ") + gone, 0},
		{"U+FFFD in the quote", quote + "\uFFFD", inBody(quote + "\uFFFD"), 1},
		{"U+FFFD in the quote, and a cut sequence in the refusing entry", quote + "\uFFFD", entry(stamp(10), "5e55-here", true, quote+"\xe2\x80") + inBody(quote+"\uFFFD"), 1},
		{"U+FFFC in the quote", quote + "\uFFFC", inBody(quote + "\uFFFC"), 0},
		{"two answers, each accepted by one reading", quote + " ``` more", entry(stamp(10), "5e55-gone", true, quote+"\n```\nmore") + strings.Replace(inBody(quote+" ``` more"), "- Bytes: ", "- Bytes: 9", 1), 0},
		{"two answers, one accepted by both", quote + " ``` more", entry(stamp(10), "5e55-gone", true, quote+"\n```\nmore") + inBody(quote+" ``` more"), 0},
		{"one answer accepted by both", quote + " ``` more", inBody(quote + " ``` more"), 0},
		{"a session line in a body, none above it", said, strings.Replace(entry(stamp(10), "5e55-here", true, said), "- Session: 5e55-here\n", "", 1) + inBody(said), 0},
		{"a session line in a body, the same above it", said, entry(stamp(10), "5e55-here", true, said) + inBody(said), 1},
	} {
		w, _ := world(t)
		dir := oneFile(t, userText(5, "good morning to you all"))
		put(t, filepath.Join(dir, "5e55-here.jsonl"), jsonl(t, userText(5, "nothing of note here")))
		history(t, w, c.history)
		a := Cite(w, CiteQuery{Corpus: Corpus{Dir: dir}, Quote: c.quote, AuthorizedAt: at(10), AcceptCaptured: true})
		if a.Exit != c.exit || a.Exit == 0 && a.MatchedAt+" -- AskUserQuestion" != stamp(11) {
			t.Errorf("%s: %+v, want exit %d", c.name, a, c.exit)
		}
	}
}

// The session of an entry that names the decision is found though the entry before it counts it in, or its own count
// is wrong: the answer is that the transcript is gone, never that no block was put up.
func TestTimedPrunedReadsByHeadings(t *testing.T) {
	stamp := func(s int) string { return strings.Replace(at(s), ".000Z", "Z", 1) + " -- /status" }
	next := entry(stamp(10), "5e55-gone", false, "take B for "+dp)
	large := func(n int) string {
		long := strings.Repeat("0", n)
		return strings.Replace(entry(stamp(8), "5e55-here", false, "x"+long+"\nother words"), "\nx"+long+"\n", "\nx\n", 1)
	}
	for _, c := range []struct{ name, history, want string }{
		{"behind a right count", large(0) + next, TimedPruned},
		{"behind a count larger by its length", large(len(next)) + next, TimedPruned},
		{"its own count wrong", strings.Replace(next, "- Bytes: ", "- Bytes: 9", 1), TimedPruned},
		{"a session line before the first heading", "- Session: 5e55-gone\n" + dp + "\n" + large(0), TimedPruned},
		{"no entry that names it", large(len(next)), TimedNoHeading},
		{"an entry that names a longer id", large(0) + strings.Replace(next, dp, dp+"1", 1), TimedNoHeading},
	} {
		w, _ := world(t)
		dir := oneFile(t, userText(5, "good morning to you all"))
		put(t, filepath.Join(dir, "5e55-here.jsonl"), jsonl(t, userText(5, "nothing of note here")))
		put(t, record.HistoryRequestsPath(w), []byte(c.history))
		if a := Timed(w, TimedQuery{Corpus: Corpus{Dir: dir}, ID: dp}); a.Answer != c.want {
			t.Errorf("%s: %q, want %q: %v", c.name, a.Answer, c.want, a.Notes)
		}
	}
}
