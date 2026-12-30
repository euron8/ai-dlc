package state

import (
	"reflect"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// reviewSeatsMark is a marker line as the record package writes one.
var reviewSeatsMark = record.MergeMarkerFormat(record.MergeMarker{Step: "sprint-review", Seat: "reviewer", Shard: "01", HasFindings: true})

// Must-not 34: a call that is wrong is told apart from every call that is not.
func TestReviewSeatsArgs(t *testing.T) {
	for _, c := range []struct {
		args []string
		ok   bool
	}{
		{nil, false}, {[]string{""}, false}, {[]string{"d"}, false}, {[]string{"", "a"}, false},
		{[]string{"d", "a", ""}, false}, {[]string{"d", "a\nb"}, false}, {[]string{"d", "a\rb"}, false},
		{[]string{"-d", "a"}, false}, {[]string{"d", "a", "-b"}, false}, {[]string{"./-d", "./-b", "x/-c", "e-f"}, true},
		{[]string{"d", "a"}, true}, {[]string{"d", "a b", "x/c.md"}, true},
	} {
		dir, seats, problem := reviewSeatsArgs(c.args)
		if (problem == "") != c.ok {
			t.Errorf("%q: %q", c.args, problem)
		}
		if c.ok && (dir != c.args[0] || !reflect.DeepEqual(seats, c.args[1:])) {
			t.Errorf("%q: %q %q", c.args, dir, seats)
		}
	}
}

// Must-not 22, 23
func TestReviewSeatsJoined(t *testing.T) {
	m := reviewSeatsMark
	sealed := "text\n" + record.MergeMarkerFormat(record.MergeMarker{Step: "sprint-review", Seat: "reviewer", Shard: "01",
		HasFindings: true, HasSha: true, Sha: seal.BodyHash([]byte("text\n"+m+"\n"), false)}) + "\n"
	for _, c := range []struct {
		text string
		want bool
	}{
		{m, true}, {"# Review\n\ntext\n" + m + "\n", true}, {m + "\n\n \t\n", true}, {m + "\nmore\n" + m + "\n", true},
		{"", false}, {"\n\n", false}, {"text\n", false},
		{m + "\nmore\n", false}, {"text\n" + m + "\nmore\n\n", false},
		{" " + m + "\n", false}, {"- " + m + "\n", false}, {"S" + m[1:] + "\n", false}, {"seat-complete\n", false},
		{"seat-complete:x\n", false}, {"\u017f" + m[1:] + "\n", false}, {"seat-complete:\u00a0a b c\n", false},
		{m + "\n\u00a0\n", false}, {m + "\n\r\n", false}, {m + "\r\n", false},
		{"```\n" + m + "\n", false}, {"```\nx\n```\n" + m + "\n", true},
		{"x\x00\n" + m + "\n", false},
		{"x\xff\n" + m + "\n", false}, {"\u00e9\n" + m + "\n", true},
		{sealed, true}, {"more " + sealed, false}, {"text\n" + m + " sha=\n", false},
	} {
		if got := reviewSeatsJoined([]byte(c.text)); got != c.want {
			t.Errorf("%q: %v", c.text, got)
		}
	}
}

// Must-not 22, 23, and the words a caller reads.
func TestReviewSeatsReport(t *testing.T) {
	lines, redispatch := reviewSeatsReport([]string{"a", "b", "c"}, []bool{true, false, false})
	if want := []string{"JOINED a", "REDISPATCH b", "REDISPATCH c", "SEATS examined=3 joined=1 redispatch=2"}; !reflect.DeepEqual(lines, want) {
		t.Errorf("%q", lines)
	}
	if !reflect.DeepEqual(redispatch, []string{"b", "c"}) {
		t.Errorf("%q", redispatch)
	}
	lines, redispatch = reviewSeatsReport([]string{"a"}, []bool{true})
	if want := []string{"JOINED a", "SEATS examined=1 joined=1 redispatch=0"}; !reflect.DeepEqual(lines, want) || redispatch != nil {
		t.Errorf("%q %q", lines, redispatch)
	}
}
