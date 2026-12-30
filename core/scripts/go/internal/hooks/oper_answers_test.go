package hooks

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const operAnswersAt = "2030-01-02T03:04:05Z"

// operPauseSchemas puts the shipped declarations where the World's layout keeps them.
func operPauseSchemas(t *testing.T, w base.World, names ...string) {
	t.Helper()
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "schemas", n+".json"))
		if err != nil {
			t.Fatal(err)
		}
		operPausePut(t, filepath.Join(w.Root, "core", "schemas", n+".json"), string(b))
	}
}

const (
	operPauseOrigin  = "harness-origin"
	operPauseRouting = "pause-routing"
)

func operPausePut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// operPauseGet is a file's text, "" when it is not there.
func operPauseGet(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return string(b)
}

func operPauseUp(t *testing.T, w base.World) bool {
	t.Helper()
	up, err := record.HandoffPaused(w)
	if err != nil {
		t.Fatal(err)
	}
	return up
}

// operPauseRows is the flow log less its legend.
func operPauseRows(t *testing.T, w base.World) string {
	t.Helper()
	return strings.TrimPrefix(operPauseGet(t, record.HandoffLogPath(w)), record.HandoffLogHeader)
}

func operPauseQuiet(t *testing.T, a Answer) {
	t.Helper()
	if a.Deny != "" || a.Feedback != "" || a.Allow != "" || a.Rewrite != nil || a.Terminal != "" {
		t.Errorf("the check answered more than context and a message: %+v", a)
	}
}

func operAnswersWorld(t *testing.T, live bool) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t)
	operPauseSchemas(t, w, operPauseRouting)
	if live {
		operPausePut(t, record.SnapshotPath(w), "# Snapshot\n")
	}
	return w, c
}

func operAnswersCall(answers string) Payload {
	return Payload{Event: evPost, ToolName: operAnswersTool, SessionID: "s-1", ToolUseID: "toolu_0",
		ToolResponse: json.RawMessage(`{"questions":[{"answers":{"no":"no"}}],"answers":` + answers + `}`)}
}

func operAnswersList(t *testing.T, w base.World) []record.DecHistEntry {
	t.Helper()
	return record.DecHistParse([]byte(operPauseGet(t, record.HistoryAnswersPath(w))), nil, true).Entries
}

// Every answer of a call is one entry, in the order the harness gave them, and reads back as it was given.
func TestOperAnswersEntries(t *testing.T) {
	const q = "- Question (lead-authored, NOT covered by the hash): "
	type want struct{ question, body string }
	for name, c := range map[string]struct {
		answers string
		want    []want
		message string
	}{
		"one":                       {`{"Q?":"A"}`, []want{{"Q?", "A"}}, ""},
		"two, not in letter order":  {`{"z?":"1","a?":"2"}`, []want{{"z?", "1"}, {"a?", "2"}}, ""},
		"four":                      {`{"d":"1","b":"2","c":"3","a":"4"}`, []want{{"d", "1"}, {"b", "2"}, {"c", "3"}, {"a", "4"}}, ""},
		"the same answer twice":     {`{"b":"x","a":"x"}`, []want{{"b", "x"}, {"a", "x"}}, ""},
		"several lines":             {`{"q":"one\n\n## 2030-01-01T00:00:00Z -- AskUserQuestion\n- Bytes: 3\n` + "```" + `\nend"}`, []want{{"q", "one\n\n## 2030-01-01T00:00:00Z -- AskUserQuestion\n- Bytes: 3\n```\nend"}}, ""},
		"line ends at the end":      {`{"q":"a \n\n"}`, []want{{"q", "a "}}, ""},
		"a carriage return stays":   {`{"q":"a\r\nb"}`, []want{{"q", "a\r\nb"}}, ""},
		"a NUL is dropped":          {`{"q":"a\u0000b"}`, []want{{"q", "ab"}}, ""},
		"only white space":          {`{"q":" \t\r\n","r":"B"}`, []want{{"r", "B"}}, ""},
		"a wide space is an answer": {`{"q":"\u00a0"}`, []want{{"q", "\u00a0"}}, ""},
		"other letters and a tab":   {`{"é\tq":"é\tλ"}`, []want{{"é\tq", "é\tλ"}}, ""},
		"not valid UTF-8":           {"{\"q\":\"a\xffb\"}", []want{{"q", "a\uFFFDb"}}, ""},
		"a question of two lines":   {`{"q\n- Bytes: 9":"A"}`, []want{{"q - Bytes: 9", "A"}}, ""},
		"no question":               {`{"":"A"}`, []want{{"", "A"}}, ""},
		"a list as an answer":       {`{"q":[ "x", {"b":1,"a":2} ],"r":"B"}`, []want{{"q", `["x",{"b":1,"a":2}]`}, {"r", "B"}}, `the answer to "q" is not text`},
		"a number and a bool":       {`{"q":1.50,"r":false}`, []want{{"q", "1.50"}, {"r", "false"}}, `the answer to "r" is not text`},
		"null is no answer":         {`{"q":null,"r":"B"}`, []want{{"r", "B"}}, `no answer (null) to "q"`},
		"a list of answers":         {`["x","y"]`, []want{{"0", "x"}, {"1", "y"}}, ""},
		"no answers":                {`{}`, nil, ""},
		"answers null":              {`null`, nil, ""},
		"answers a string":          {`"x"`, nil, "neither an object nor a list"},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := operAnswersWorld(t, false)
			a := OperAnswers(w, operAnswersCall(c.answers))
			operPauseQuiet(t, a)
			if a.Context != "" || (a.Message == "") != (c.message == "") || !strings.Contains(a.Message, c.message) {
				t.Errorf("answer %+v, want a message with %q", a, c.message)
			}
			got := operAnswersList(t, w)
			if len(got) != len(c.want) {
				t.Fatalf("%d entries, want %d: %+v", len(got), len(c.want), got)
			}
			for i, e := range got {
				before := []string{"- Session: s-1", "- Tool-use: toolu_0", q + c.want[i].question}
				if e.Malformed || e.Heading != operAnswersAt+" -- AskUserQuestion" || e.Body != c.want[i].body || !slices.Equal(e.Before, before) || len(e.After) != 0 {
					t.Errorf("entry %d reads %+v, want %+v", i, e, c.want[i])
				}
			}
		})
	}
}

// A response the answers cannot be read from is told; one with no answers is not.
func TestOperAnswersResponse(t *testing.T) {
	for resp, told := range map[string]bool{
		``: false, `null`: false, `{}`: false, `{"answers":false}`: false,
		`"text"`: true, `[]`: true, `7`: true, `{"answers":3}`: true, `{"answers":{"q":"a"`: true, `{"answers":{"q":"a"}`: true,
	} {
		w, _ := operAnswersWorld(t, true)
		p := operAnswersCall(`{}`)
		p.ToolResponse = json.RawMessage(resp)
		a := OperAnswers(w, p)
		operPauseQuiet(t, a)
		if (a.Message != "") != told || operPauseGet(t, record.HistoryAnswersPath(w)) != "" {
			t.Errorf("%s: %+v", resp, a)
		}
	}
	w, _ := operAnswersWorld(t, true)
	p := operAnswersCall(`{"q":"handoff"}`)
	p.ToolName = "Read"
	if a := OperAnswers(w, p); a.Message != "" || a.Context != "" || operPauseGet(t, record.HistoryAnswersPath(w)) != "" {
		t.Errorf("another tool's response was read: %+v", a)
	}
}

// The file's bytes after one call and after two: the header once, and what was there never moves.
func TestOperAnswersFile(t *testing.T) {
	w, _ := operAnswersWorld(t, false)
	OperAnswers(w, operAnswersCall(`{"q":"A"}`))
	one := operPauseGet(t, record.HistoryAnswersPath(w))
	entry := "## " + operAnswersAt + " -- AskUserQuestion\n- Session: s-1\n- Tool-use: toolu_0\n- Question (lead-authored, NOT covered by the hash): q\n" +
		"- Bytes: 1\n- SHA256: 559aead08264d5795d3909718cdd05abd49572e84fe55590eef31a88a08fdffd\n\n```text\nA\n```\n\n"
	if one != record.HistoryAnswersHeader+entry {
		t.Errorf("after one call the file is %q", one)
	}
	OperAnswers(w, operAnswersCall(`{"q":"A"}`))
	if two := operPauseGet(t, record.HistoryAnswersPath(w)); two != one+entry {
		t.Errorf("after two calls the file is %q", two)
	}
}

// Only an answer that asks for a handoff, as a whole, pauses; the question never does.
func TestOperAnswersHandoff(t *testing.T) {
	for name, c := range map[string]struct {
		answers string
		paused  bool
	}{
		"asked":                    {`{"q":"handoff"}`, true},
		"asked in capitals":        {`{"q":"HANDOFF."}`, true},
		"asked over two lines":     {`{"q":"please continue in a\nnew session"}`, true},
		"the second answer asks":   {`{"q":"Go on","r":"do a handoff"}`, true},
		"only the question":        {`{"do a handoff":"Go on"}`, false},
		"a line in the middle":     {`{"q":"keep\nhandoff\ngoing"}`, false},
		"about the mechanism":      {`{"q":"prepare a handoff prompt"}`, false},
		"a list, recorded as JSON": {`{"q":["handoff"]}`, false},
		"another answer":           {`{"q":"Go on"}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, _ := operAnswersWorld(t, true)
			a := OperAnswers(w, operAnswersCall(c.answers))
			operPauseQuiet(t, a)
			if operPauseUp(t, w) != c.paused || (a.Context != "") != c.paused || (operPauseRows(t, w) != "") != c.paused {
				t.Errorf("paused %v, context %q, rows %q; want paused %v", operPauseUp(t, w), a.Context, operPauseRows(t, w), c.paused)
			}
			if len(operAnswersList(t, w)) == 0 {
				t.Error("no entry")
			}
		})
	}
}

func TestOperAnswersHandoffRow(t *testing.T) {
	w, _ := operAnswersWorld(t, true)
	a := OperAnswers(w, operAnswersCall(`{"first?":"No","next\nstep?":"please handoff this\n`+strings.Repeat("é", 80)+`","last?":"handoff"}`))
	r, err := record.HandoffRoutingRead(w)
	if err != nil {
		t.Fatal(err)
	}
	marker, body, _ := strings.Cut(a.Context, "\n")
	if body != r.AnswerPreamble+r.BranchText || !strings.Contains(marker, "ai-dlc-answer-capture") || !strings.Contains(marker, evPost) {
		t.Errorf("context %q", a.Context)
	}
	want := "## " + operAnswersAt + " -- USER_PAUSE\n- Session: s-1\n- Channel: AskUserQuestion answer (handoff intent)\n- Tool-use: toolu_0\n" +
		"- Question (lead-authored, NOT the intent signal): next step?\n- Answer (first 120 chars): please handoff this " + strings.Repeat("é", 50) + "\n\n"
	if got := operPauseRows(t, w); got != want {
		t.Errorf("rows %q\nwant %q", got, want)
	}
	if n := len(operAnswersList(t, w)); n != 3 || a.Message != "" {
		t.Errorf("%d entries, message %q", n, a.Message)
	}
	prose := record.HandoffLogPauseProse([]byte(operPauseRows(t, w)), "s-1", "")
	if len(prose) != 1 || !strings.HasPrefix(prose[0], "please handoff this") {
		t.Errorf("the pending-handoff reader finds %q", prose)
	}
}

// With no snapshot the answer is recorded and nothing is paused; with no declaration it is recorded and the
// operator is told that nothing could be known.
func TestOperAnswersNoPause(t *testing.T) {
	w, _ := operAnswersWorld(t, false)
	a := OperAnswers(w, operAnswersCall(`{"q":"handoff"}`))
	if operPauseUp(t, w) || a.Context != "" || a.Message != "" || operPauseRows(t, w) != "" || len(operAnswersList(t, w)) != 1 {
		t.Errorf("no snapshot: %+v", a)
	}
	w, _ = operAnswersWorld(t, true)
	operPausePut(t, filepath.Join(w.Root, "core", "schemas", operPauseRouting+".json"), "{}")
	a = OperAnswers(w, operAnswersCall(`{"q":"handoff"}`))
	if operPauseUp(t, w) || a.Context != "" || !strings.Contains(a.Message, "not known whether an answer asks") || len(operAnswersList(t, w)) != 1 {
		t.Errorf("no declaration: %+v", a)
	}
	// An answer that is only an entry on record asks for nothing under any declaration, so nothing is left unknown.
	w, _ = operAnswersWorld(t, true)
	OperAnswers(w, operAnswersCall(`{"q":"go on"}`))
	entry := strings.TrimPrefix(operPauseGet(t, record.HistoryAnswersPath(w)), record.HistoryAnswersHeader)
	operPausePut(t, filepath.Join(w.Root, "core", "schemas", operPauseRouting+".json"), "{}")
	a = OperAnswers(w, operAnswersCall(`{"q":`+tJSON(entry)+`}`))
	if operPauseUp(t, w) || a.Context != "" || a.Message != "" || len(operAnswersList(t, w)) != 2 {
		t.Errorf("no declaration, only a quote: %+v", a)
	}
}

// A place that cannot be written is told and changes nothing else in the answer.
func TestOperAnswersUnwritable(t *testing.T) {
	w, _ := operAnswersWorld(t, false)
	operPausePut(t, record.OutputDir(w), "a file where the directory belongs")
	a := OperAnswers(w, operAnswersCall(`{"q":"A","r":"handoff"}`))
	operPauseQuiet(t, a)
	if a.Context != "" || !strings.Contains(a.Message, `the answer to "q" could not be recorded`) || !strings.Contains(a.Message, `the answer to "r" could not be recorded`) {
		t.Errorf("%+v", a)
	}
	// The history alone cannot be written: the handoff still pauses.
	w, _ = operAnswersWorld(t, true)
	if err := os.MkdirAll(record.HistoryAnswersPath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	a = OperAnswers(w, operAnswersCall(`{"r":"handoff"}`))
	operPauseQuiet(t, a)
	if !operPauseUp(t, w) || a.Context == "" || !strings.Contains(a.Message, "could not be recorded") {
		t.Errorf("%+v", a)
	}
	// The flag cannot be written: the row and the routing text still go out.
	w, _ = operAnswersWorld(t, true)
	if err := os.MkdirAll(record.HandoffPauseFlagPath(w), 0o755); err != nil {
		t.Fatal(err)
	}
	a = OperAnswers(w, operAnswersCall(`{"r":"handoff"}`))
	operPauseQuiet(t, a)
	if a.Context == "" || !strings.Contains(operPauseRows(t, w), "USER_PAUSE") || !strings.Contains(a.Message, "flag could not be raised") {
		t.Errorf("%+v", a)
	}
}

// The built payload goes through the frame's reader to two entries.
func TestOperAnswersPayload(t *testing.T) {
	p, err := frameParse(frameBytes(t, "built", "PostToolUse-AskUserQuestion"))
	if err != nil {
		t.Fatal(err)
	}
	w, _ := operAnswersWorld(t, true)
	a := OperAnswers(w, p)
	if got := operAnswersList(t, w); len(got) != 2 || got[0].Body != "Second (Recommended)" || got[1].Body != "Go on (Recommended)" || a.Message != "" || a.Context != "" {
		t.Errorf("%+v %+v", got, a)
	}
}
