package record

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// transcriptShell is a shell file of this repo that the Go here is compared with; the test is skipped where
// the file or jq is not there. dir is "hooks" or "scripts".
func transcriptShell(t *testing.T, w base.World, dir, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "..", dir, name+"."+"sh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		transcriptOldGone(t, "the shell file "+p)
	}
	if out := w.Run(base.Cmd{Argv: []string{"jq", "--version"}}); out.Err != nil || out.Exit != 0 {
		t.Skip("jq is not on the path")
	}
	return p
}

// transcriptBash runs a bash program and returns what it printed; anything but a clean run fails the test.
func transcriptBash(t *testing.T, w base.World, program string, env []string, args ...string) string {
	t.Helper()
	out := w.Run(base.Cmd{Argv: append([]string{"bash", "-c", program, "bash"}, args...), Env: env})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("bash: exit %d, %v: %s", out.Exit, out.Err, out.Stderr)
	}
	return string(out.Stdout)
}

// transcriptUnreadable takes every permission off a file for the length of the test.
func transcriptUnreadable(t *testing.T, path string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root reads every file")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(path, 0o755) })
}

func transcriptWrite(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func transcriptAgent(id string) string {
	return `{"type":"assistant","message":{"id":"m-` + id + `","content":[{"type":"tool_use","name":"Agent","id":"` + id + `","input":{}}]}}`
}

const (
	transcriptBlob  = `{"type":"api-request-blob","hash":"h","message":{"role":"assistant","content":[{"type":"tool_use","name":"Agent","id":"t1"}]}}`
	transcriptShape = `{"hash":"h","type":"api-request-shape","shape":[{"type":"tool_use","id":"t1","name":"Agent"}]}`
	transcriptSend  = `{"type":"api-request","id":"r1","timestamp":"2030-01-02T03:04:05.200Z"}`
	transcriptSide  = `{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"tool_use","name":"Task","id":"t9"}]}}`
)

func TestTranscriptParse(t *testing.T) {
	data := strings.Join([]string{transcriptAgent("t1"), "", "{torn", transcriptBlob, transcriptShape, transcriptSend,
		transcriptSide, "null", "[1]", `{"type":5,"message":"text"}`, transcriptAgent("t2")}, "\n")
	cases := []struct {
		label string
		opt   TranscriptOptions
		n     []int
	}{
		{"every line", TranscriptOptions{}, []int{1, 4, 5, 6, 7, 10, 11}},
		{"no blobs", TranscriptOptions{DropBlobs: true}, []int{1, 6, 7, 10, 11}},
		{"no sidechain", TranscriptOptions{DropSidechain: true}, []int{1, 4, 5, 6, 10, 11}},
		{"neither", TranscriptOptions{DropBlobs: true, DropSidechain: true}, []int{1, 6, 10, 11}},
	}
	for _, c := range cases {
		lines, skipped := TranscriptParse([]byte(data), c.opt)
		var n []int
		for _, l := range lines {
			n = append(n, l.N)
		}
		if !reflect.DeepEqual(n, c.n) || skipped != 3 {
			t.Errorf("%s: lines %v, %d skipped; want %v, 3", c.label, n, skipped, c.n)
		}
	}
	if lines, skipped := TranscriptParse(nil, TranscriptOptions{}); lines != nil || skipped != 0 {
		t.Errorf("no bytes: %v, %d", lines, skipped)
	}
}

func TestTranscriptDispatches(t *testing.T) {
	data := []byte(strings.Join([]string{transcriptAgent("t1"), transcriptBlob, transcriptSide, transcriptAgent("t2"),
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","id":"t3"},{"type":"text","name":"Agent","id":"t4"},{"type":"tool_use","name":"Agent"},7]}}`,
		`{"type":"user","message":{"content":"Agent t5"}}`}, "\n"))
	ids := func(opt TranscriptOptions) string {
		lines, _ := TranscriptParse(data, opt)
		var out []string
		for _, d := range TranscriptDispatches(lines) {
			out = append(out, d.Tool+":"+d.ID)
		}
		return strings.Join(out, " ")
	}
	if got := ids(TranscriptOptions{}); got != "Agent:t1 Task:t9 Agent:t2" {
		t.Errorf("every line, the blob copy counted once: %q", got)
	}
	if got := ids(TranscriptOptions{DropSidechain: true}); got != "Agent:t1 Agent:t2" {
		t.Errorf("no sidechain: %q", got)
	}
	lines, _ := TranscriptParse(data, TranscriptOptions{})
	if d := TranscriptDispatches(lines)[0]; d.Line != 1 || d.MessageID != "m-t1" {
		t.Errorf("the dispatch is credited to its own line, not the copy's: %+v", d)
	}
}

func TestTranscriptRead(t *testing.T) {
	w, _ := basetest.World(t)
	path := filepath.Join(w.Root, "s.jsonl")
	if _, _, err := TranscriptRead(w, path, TranscriptOptions{}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing transcript: %v", err)
	}
	transcriptWrite(t, path, "")
	if lines, skipped, err := TranscriptRead(w, path, TranscriptOptions{}); err != nil || len(lines) != 0 || skipped != 0 {
		t.Errorf("an empty transcript: %v, %d, %v", lines, skipped, err)
	}
	last := transcriptAgent("t2") + "\n"
	transcriptWrite(t, path, transcriptAgent("t1")+"\n{bad\n"+last)
	if lines, skipped, err := TranscriptRead(w, path, TranscriptOptions{}); err != nil || len(lines) != 2 || skipped != 1 {
		t.Errorf("the whole file: %d lines, %d skipped, %v", len(lines), skipped, err)
	}
	// A cut inside the bad line leaves the last line alone, and the part line is not a malformed one.
	lines, skipped, err := TranscriptRead(w, path, TranscriptOptions{Tail: int64(len(last)) + 2})
	if err != nil || len(lines) != 1 || skipped != 0 || lines[0].MessageID() != "m-t2" || lines[0].N != 1 {
		t.Errorf("a tail: %+v, %d, %v", lines, skipped, err)
	}
	if lines, _, err := TranscriptRead(w, path, TranscriptOptions{Tail: 10}); err != nil || len(lines) != 0 {
		t.Errorf("a tail inside the last line: %v, %v", lines, err)
	}
	transcriptUnreadable(t, path)
	for _, tail := range []int64{0, 10} {
		if _, _, err := TranscriptRead(w, path, TranscriptOptions{Tail: tail}); err == nil || errors.Is(err, fs.ErrNotExist) {
			t.Errorf("an unreadable transcript, tail %d: %v", tail, err)
		}
	}
}
