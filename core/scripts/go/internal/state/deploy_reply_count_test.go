package state

import (
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A byte count that the entry's hash proves wrong makes the message malformed and ends it where the hash shows; a
// count no hash can judge is read as it stands.
func TestDeployReplyCountAgainstHash(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	const body = "go\n```\nbut not yet"
	whole := record.DecHistFormat(record.DecHistEntry{Heading: routeReply, Body: body})
	recount := func(text string, was, is int) string {
		return strings.Replace(text, "- Bytes: "+strconv.Itoa(was)+"\n", "- Bytes: "+strconv.Itoa(is)+"\n", 1)
	}
	short := recount(whole, len(body), len("go"))
	at := strings.Index(short, "- SHA256: ") + len("- SHA256: ")
	unmatched := short[:at] + strings.Repeat("0", 64) + short[at+64:]

	// The first entry's count ends on the closing fence of the one after it.
	const firstHead = "2030-01-02T00:30:00Z -- text"
	first := record.DecHistFormat(record.DecHistEntry{Heading: firstHead, Body: "a"})
	two := first + whole
	long := recount(two, 1, strings.LastIndex(two, "\n```")-strings.Index(two, "```text\n")-len("```text\n"))

	for _, c := range []struct {
		name, requests, heading string
		want                    deployReplyState
		lines                   string
	}{
		{"short, on a fence inside the message", short, routeReply, deployReplyMalformed, ""},
		{"long, the entry it took in", long, routeReply, deployReplyOwn, body},
		{"long, the entry with the count", long, firstHead, deployReplyMalformed, ""},
		{"short, and a hash that matches no fence", unmatched, routeReply, deployReplyOwn, "go"},
		{"the count and the hash as written", whole, routeReply, deployReplyOwn, body},
		{"two entries as written", two, firstHead, deployReplyOwn, "a"},
	} {
		k.put(retroStateRel(record.HistoryRequestsName), c.requests)
		lines, state, err := deployReply(retroWorld(k.w), c.heading)
		if state != c.want || strings.Join(lines, "\n") != c.lines || err != nil {
			t.Errorf("%s: %v %q %v", c.name, state, lines, err)
		}
	}
}

// A paste of an entry whose count is proven wrong stays a quote, however far it was taken: to the proven end, to the
// counted one, or an entry standing between the two.
func TestDeployReplyPasteOfProvenEntry(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	entry := func(at, body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: "2030-01-02T" + at + ":00Z -- text", Body: body})
	}
	recount := func(text string, was, is int) string {
		return strings.Replace(text, "- Bytes: "+strconv.Itoa(was)+"\n", "- Bytes: "+strconv.Itoa(is)+"\n", 1)
	}
	paste := func(text string) string { return strings.TrimSuffix(text, "\n\n") }
	const body = "go\n```\nbut not yet"
	short := recount(entry("01:00", body), len(body), len("go"))
	counted := "```text\ngo\n```"
	prefix := short[:strings.Index(short, counted)+len(counted)]

	inner := entry("00:10", "inner")
	outer := "go\n```\n\n" + inner + "end"
	holding := recount(entry("01:00", outer), len(outer), len("go"))

	// The first entry's count ends on the closing fence of the one after it, which is sound or has no count.
	long := func(second string) string {
		two := entry("00:30", "a") + second
		return recount(two, 1, strings.LastIndex(two, "\n```")-strings.Index(two, "```text\n")-len("```text\n"))
	}
	sound := long(entry("00:40", "b"))
	uncounted := long(strings.Replace(entry("00:40", "b"), "- Bytes: 1\n", "", 1))

	for _, c := range []struct {
		name, history, message string
		want                   deployReplyState
		lines                  string
	}{
		{"the whole entry", short, paste(short), deployReplyQuotes, ""},
		{"to the counted fence", short, prefix, deployReplyQuotes, ""},
		{"typed words above the paste", short, "agreed\n" + paste(short), deployReplyOwn, "agreed"},
		{"an entry after the counted fence", holding, paste(inner), deployReplyQuotes, ""},
		{"both entries of a long count", sound, paste(sound), deployReplyQuotes, ""},
		{"both where the second is not on record", uncounted, paste(uncounted), deployReplyQuotes, ""},
	} {
		message := record.DecHistFormat(record.DecHistEntry{Heading: routeReply, Body: c.message})
		k.put(retroStateRel(record.HistoryRequestsName), c.history+message)
		lines, state, err := deployReply(retroWorld(k.w), routeReply)
		if state != c.want || strings.Join(lines, "\n") != c.lines || err != nil {
			t.Errorf("%s: %v %q %v", c.name, state, lines, err)
		}
	}
}
