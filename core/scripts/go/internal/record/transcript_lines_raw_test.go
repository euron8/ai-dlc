package record_test

import (
	"testing"

	"ai-dlc/internal/record"
)

// Each parsed line carries its own bytes as written, a teammate's line is kept and marked, and a line that
// records a send is marked as one: what a reader that decides the session's kind needs.
func TestTranscriptLinesRaw(t *testing.T) {
	lines := []string{
		`{"type":"user",  "message":{"content":"a b"}}`,
		`{"type":"assistant","isSidechain":true,"message":{"content":[]}}`,
		`{"type":"api-request","n":1}`,
		`{"type":"api-request-blob","messages":[]}`,
	}
	data := lines[0] + "\r\n" + lines[1] + "\nnot json\n\n" + lines[2] + "\n" + lines[3]
	got, skipped := record.TranscriptParse([]byte(data), record.TranscriptOptions{})
	if len(got) != 4 || skipped != 1 {
		t.Fatalf("%d lines, %d skipped", len(got), skipped)
	}
	wantRaw := []string{lines[0] + "\r", lines[1], lines[2], lines[3]}
	wantN := []int{1, 2, 5, 6}
	for i, l := range got {
		if string(l.Raw) != wantRaw[i] || l.N != wantN[i] {
			t.Errorf("line %d: N %d raw %q", i, l.N, l.Raw)
		}
		if l.APIRequest() != (i >= 2) || l.Sidechain != (i == 1) {
			t.Errorf("line %d: send %v, teammate %v", i, l.APIRequest(), l.Sidechain)
		}
	}
	// the bytes are the line's own: changing them does not change the input, and the reverse
	buf := []byte(data)
	got, _ = record.TranscriptParse(buf, record.TranscriptOptions{DropBlobs: true})
	if len(got) != 3 || !got[2].APIRequest() {
		t.Fatalf("with blobs dropped: %d lines; the plain send line stays", len(got))
	}
	buf[2] = 'X'
	if string(got[0].Raw) != wantRaw[0] {
		t.Errorf("the raw bytes follow the caller's buffer: %q", got[0].Raw)
	}
}
