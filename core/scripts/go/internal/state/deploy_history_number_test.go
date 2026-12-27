package state

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A reply that only repeats an earlier message with a number written another way releases no route: the shell's reader
// takes it for a quote. Words of the operator's own beside it do.
func TestDeployReplyNumberCopy(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	entry := func(heading, body string) string {
		return record.DecHistFormat(record.DecHistEntry{Heading: heading, Body: body})
	}
	const at = "2030-01-02T01:00:00Z -- text"
	first := entry(at, "take\n5.0\ngo now")
	copied := func(number string) string {
		return strings.TrimSuffix(strings.Replace(first, "5.0", number, 1), "\n\n")
	}
	for _, c := range []struct {
		name, requests string
		want           deployReplyState
		lines          string
	}{
		{"a copy byte for byte", first + entry(routeReply, copied("5.0")), deployReplyQuotes, ""},
		{"the number written another way", first + entry(routeReply, copied("5.")), deployReplyQuotes, ""},
		{"another number", first + entry(routeReply, copied("6")), deployReplyOwn, copied("6")},
		{"own words below such a copy", first + entry(routeReply, copied("5.")+"\nagreed"), deployReplyOwn, "agreed"},
		{"such a copy beside a NUL", strings.Replace(first, "take", "take\x00x", 1) + entry(routeReply, copied("5.")), deployReplyQuotes, ""},
	} {
		k.put(retroStateRel(record.HistoryRequestsName), c.requests)
		lines, state, err := deployReply(retroWorld(k.w), routeReply)
		if state != c.want || strings.Join(lines, "\n") != c.lines || err != nil {
			t.Errorf("%s: %v %q %v", c.name, state, lines, err)
		}
	}
}
