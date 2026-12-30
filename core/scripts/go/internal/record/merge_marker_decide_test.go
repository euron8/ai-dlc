package record

import (
	"reflect"
	"strings"
	"testing"
)

// Must-not 3, 19
func TestMergeMarkerParse(t *testing.T) {
	for line, want := range map[string]MergeMarker{
		"seat-complete: review reviewer 03 key=03 sha=ab findings=2": {Step: "review", Seat: "reviewer", Shard: "03", Keys: []string{"03"}, Sha: "ab", HasSha: true, Findings: 2, FindingsText: "2", HasFindings: true},
		"seat-complete: review reviewer cross":                       {Step: "review", Seat: "reviewer", Shard: "cross"},
		"seat-complete: a  b\tc key=1 key=2 sha=x sha=":              {Step: "a", Seat: "b", Shard: "c", Keys: []string{"1", "2"}, HasSha: true},
		"seat-complete: a b c findings=03 \t":                        {Step: "a", Seat: "b", Shard: "c", Findings: 3, FindingsText: "03", HasFindings: true},
		"seat-complete: a b c findings=3 more":                       {Step: "a", Seat: "b", Shard: "c"},
		"seat-complete: ":                                            {},
	} {
		if got, ok := MergeMarkerParse(line); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v %v", line, got, ok)
		}
	}
	for _, line := range []string{"", "seat-complete:", " seat-complete: a b c", "Seat-complete: a b c"} {
		if _, ok := MergeMarkerParse(line); ok {
			t.Errorf("%q reads as a marker", line)
		}
	}
	for _, line := range []string{
		"seat-complete: review reviewer 03 key=03 sha=ab findings=2",
		"seat-complete: review reviewer 03 findings=0",
		"seat-complete: review reviewer cross-1",
	} {
		m, _ := MergeMarkerParse(line)
		if got := MergeMarkerFormat(m); got != line {
			t.Errorf("%q came back as %q", line, got)
		}
	}
}

// Must-not 3, 19
func TestMergeMarkerLast(t *testing.T) {
	const m = "seat-complete: a b 1 findings=0"
	for _, c := range []struct {
		text string
		want bool
	}{
		{m, true}, {"x\n" + m + "\n", true}, {m + "\n\n \t\n", true},
		{"", false}, {m + "\nx\n", false}, {m + "\r\n", false}, {m + "\n\r\n", false}, {" " + m, false},
		{"```\n" + m, false}, {"```\nx\n```\n" + m, true},
		{"~~~\n```\n" + m, false}, {"~~~\n~~~~ \r\n" + m, true}, {"~~~\n~~~~\r\r\n" + m, false},
		{"````\n```\n" + m, false}, {"````\n````\n" + m, true},
		{"```\n``` x\n" + m, false}, {"``` a`b\n" + m, true}, {"~~~ a`b\n" + m, false},
		{"\t  ```go\n" + m, false}, {"``\n" + m, true},
		{"```\x00`\n" + m, false}, {"```\n```\x00x\n" + m, true},
	} {
		line, ok := MergeMarkerLast([]byte(c.text))
		if ok != c.want || ok && line != m {
			t.Errorf("%q: %q %v", c.text, line, ok)
		}
	}
	if line, _ := MergeMarkerLast([]byte(m + "\nlast\n\n")); line != "last" || strings.Contains(line, "\n") {
		t.Errorf("the last line: %q", line)
	}
}
