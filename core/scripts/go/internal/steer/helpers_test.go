package steer

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// realDeclaration reads the harness-origin declaration this tree ships, from above the test. No test file
// spells one of its values: a test that needs a harness prompt builds it from what this returns.
func realDeclaration(t *testing.T) []byte {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const name = "harness-origin.json"
	for {
		for _, rel := range []string{"core/schemas/", ".claude/schemas/"} {
			if data, err := os.ReadFile(filepath.Join(d, rel, name)); err == nil {
				return data
			}
		}
		if filepath.Dir(d) == d {
			t.Fatal(name + " is in neither layout above the test")
		}
		d = filepath.Dir(d)
	}
}

// declared is the real declaration, parsed.
func declared(t *testing.T) record.StatefileOrigin {
	t.Helper()
	o, err := record.StatefileOriginParse(realDeclaration(t))
	if err != nil {
		t.Fatalf("the real declaration: %v", err)
	}
	return o
}

// realOrigin is the Origin the predicates take, from the real declaration.
func realOrigin(t *testing.T) Origin {
	t.Helper()
	o, err := OriginOf(declared(t))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// world is a test World that holds the real declaration in its layout's place, reads zone-less times as
// UTC (TZ is set), and has a home directory of its own.
func world(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	p, err := record.StatefileOriginPath(w)
	if err != nil {
		t.Fatal(err)
	}
	put(t, p, realDeclaration(t))
	c.SetEnv("TZ", "UTC")
	c.SetEnv("HOME", t.TempDir())
	return w, c
}

// put writes a file, its directories included, last written at the test clock's start.
func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	written(t, path, basetest.Start)
}

// written sets when a file was last written.
func written(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

// statePath is a path under the state directory, built from its parts: no test spells one whole.
func statePath(parts ...string) string {
	return record.OutputName + "/" + strings.Join(parts, "/")
}

// sessionDir makes the directory the harness keeps this project's transcripts in, under the World's home.
func sessionDir(t *testing.T, w base.World) string {
	t.Helper()
	dir := filepath.Join(record.TranscriptProjectsDir(w), record.TranscriptSlug(w.Root))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// t0 is the time every written transcript starts at; at(n) is n seconds after it, as the harness writes it.
var t0 = time.Date(2030, 1, 2, 1, 0, 0, 0, time.UTC)

func at(seconds int) string {
	return t0.Add(time.Duration(seconds) * time.Second).Format("2006-01-02T15:04:05.000Z")
}

// obj is one JSON object of a transcript: a line, a block, an input.
type obj map[string]any

// with returns a copy of the object with one more key.
func (o obj) with(key string, v any) obj {
	out := obj{}
	for k, x := range o {
		out[k] = x
	}
	out[key] = v
	return out
}

// userText is a message a person typed, at second s.
func userText(s int, text string) obj {
	return obj{"type": "user", "timestamp": at(s), "message": obj{"role": "user", "content": text}}
}

// userBlocks is a user record whose content is a list: tool results, text blocks.
func userBlocks(s int, blocks ...obj) obj {
	return obj{"type": "user", "timestamp": at(s), "message": obj{"role": "user", "content": blocks}}
}

// assistant is one record of the lead's turn in an interactive session. The harness writes one record per
// content block; records of one turn share msg.
func assistant(s int, msg string, blocks ...obj) obj {
	return obj{"type": "assistant", "timestamp": at(s), "entrypoint": "cli",
		"message": obj{"id": msg, "role": "assistant", "stop_reason": "tool_use", "content": blocks}}
}

// said is the lead's closing text of a turn: a text block in a record that ended the turn.
func said(s int, msg, text string) obj {
	return obj{"type": "assistant", "timestamp": at(s), "entrypoint": "cli",
		"message": obj{"id": msg, "role": "assistant", "stop_reason": "end_turn", "content": []obj{textBlock(text)}}}
}

func textBlock(text string) obj { return obj{"type": "text", "text": text} }

func toolUse(id, name string, input obj) obj {
	if input == nil {
		input = obj{}
	}
	return obj{"type": "tool_use", "id": id, "name": name, "input": input}
}

func bash(id, command string) obj { return toolUse(id, "Bash", obj{"command": command}) }

func toolResult(id string, content any) obj {
	return obj{"type": "tool_result", "tool_use_id": id, "content": content}
}

func toolError(id string, content any) obj {
	return obj{"type": "tool_result", "tool_use_id": id, "content": content, "is_error": true}
}

// attachment is an attachment record at second s.
func attachment(s int, a obj) obj {
	return obj{"type": "attachment", "timestamp": at(s), "attachment": a}
}

// jsonl writes transcript bytes. An obj is written as one JSON line with `<`, `>` and `&` as themselves; a
// string is written as it is, for a line that is damaged or whose bytes matter.
func jsonl(t *testing.T, lines ...any) []byte {
	t.Helper()
	var b bytes.Buffer
	for _, l := range lines {
		switch x := l.(type) {
		case string:
			b.WriteString(x + "\n")
		case obj:
			enc := json.NewEncoder(&b)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(x); err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("jsonl: a line is an obj or a string, got %T", l)
		}
	}
	return b.Bytes()
}

// records parses written transcript bytes as the audit reads them: the lead's records, each with the
// session marker in force before its line.
func records(t *testing.T, data []byte) []rec {
	t.Helper()
	before := map[int]Marker{}
	mark := MarkerNone
	record.TranscriptEachLine(data, func(n int, line []byte) {
		before[n] = mark
		if m := SessionLineMarker(line); m != MarkerNone {
			mark = m
		}
	})
	lines, _ := record.TranscriptParse(data, record.TranscriptOptions{})
	var out []rec
	for _, l := range lines {
		if sidechain(l) {
			continue
		}
		r := newRec(l, time.UTC)
		r.before = before[l.N]
		out = append(out, r)
	}
	return out
}

// typedCommand is the raw line of a skill typed as a slash command, as the harness writes it; args may be "".
func typedCommand(s int, skill, args string) string {
	content := "<command-message>" + skill + "</command-message>\\n<command-name>/" + skill + "</command-name>\\n<command-args>" + args + "</command-args>"
	return `{"type":"user","timestamp":"` + at(s) + `","message":{"role":"user","content":"` + content + `"}}`
}

// skillCall is the raw line of a Skill call, as the harness writes it.
func skillCall(s int, id, skill string) string {
	return `{"type":"assistant","timestamp":"` + at(s) + `","entrypoint":"cli","message":{"id":"m-` + id + `","role":"assistant","stop_reason":"tool_use","content":[{"type":"tool_use","id":"` + id + `","name":"Skill","input":{"skill":"` + skill + `"}}]}}`
}
