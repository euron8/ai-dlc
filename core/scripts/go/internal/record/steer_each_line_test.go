package record

import (
	"reflect"
	"testing"
)

// TestSteerEachLineHandsOverEveryLine: the exported splitter numbers blank lines, hands over none of them,
// hands over a last line with no line end and a line that is not JSON with its bytes unchanged.
func TestSteerEachLineHandsOverEveryLine(t *testing.T) {
	type got struct {
		N    int
		Line string
	}
	data := "{\"a\":1}\n\n  \t\n{\"cut\":\"off mid-wr\r\nnot json at all\nlast, no line end"
	var out []got
	TranscriptEachLine([]byte(data), func(n int, line []byte) { out = append(out, got{n, string(line)}) })
	want := []got{
		{1, "{\"a\":1}"},
		{4, "{\"cut\":\"off mid-wr\r"},
		{5, "not json at all"},
		{6, "last, no line end"},
	}
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("lines handed over:\n got %+v\nwant %+v", out, want)
	}
	// The parsed reader leaves the two damaged lines out: the splitter is what a marker scan needs.
	lines, skipped := TranscriptParse([]byte(data), TranscriptOptions{})
	if len(lines) != 1 || skipped != 3 {
		t.Fatalf("TranscriptParse gave %d lines and %d skipped, want 1 and 3", len(lines), skipped)
	}
	TranscriptEachLine(nil, func(int, []byte) { t.Fatal("no bytes hand over no line") })
}
