package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func agentTestLines(t *testing.T, lines ...string) []record.TranscriptLine {
	t.Helper()
	out, skipped := record.TranscriptParse([]byte(strings.Join(lines, "\n")), record.TranscriptOptions{DropBlobs: true})
	if skipped != 0 {
		t.Fatalf("%d test lines are not JSON", skipped)
	}
	return out
}

func agentTestTurn(tokens int, more string) string {
	return fmt.Sprintf(`{"type":"assistant"%s,"message":{"model":"m1","usage":{"input_tokens":%d}}}`, more, tokens)
}

const agentTestCompact = `{"type":"system","subtype":"compact_boundary"}`

func TestAgentProbeRead(t *testing.T) {
	big := []int{1 << 20}
	for _, k := range []struct {
		name  string
		tails []int
		lines []string
		want  agentProbeReading
		ok    bool
	}{
		{"the peak, not the last", big, []string{agentTestTurn(5, ""), agentTestTurn(90, ""), agentTestCompact, `{"type":"system","subtype":"other"}`, agentTestTurn(7, "")},
			agentProbeReading{Turns: 3, Peak: 90, Compactions: 1, Model: "m1"}, true},
		{"all three figures", big, []string{`{"type":"assistant","message":{"usage":{"input_tokens":1,"cache_creation_input_tokens":20,"cache_read_input_tokens":300}}}`},
			agentProbeReading{Turns: 1, Peak: 321}, true},
		{"an advisor turn", big, []string{agentTestTurn(120, ""), `{"type":"assistant","message":{"usage":{"input_tokens":240,"iterations":[{"type":"message","input_tokens":100},{"type":"message","input_tokens":140}]}}}`},
			agentProbeReading{Turns: 2, Peak: 140, Model: "m1"}, true},
		{"the last model, effort, version and time", big, []string{
			`{"type":"assistant","version":"1","timestamp":"T1","effort":"low","message":{"model":"a","usage":{"input_tokens":3}}}`,
			`{"type":"assistant","version":"2","timestamp":"T2","effort":"high","message":{"model":"b"}}`, `{"type":"user","effort":"x","timestamp":"T3"}`},
			agentProbeReading{Turns: 2, Peak: 3, Model: "b", Effort: "high", Version: "2", End: "T3"}, true},
		{"no usage", big, []string{`{"type":"assistant","message":{"model":"a"}}`}, agentProbeReading{Turns: 1, Model: "a"}, false},
		{"usage that cannot be read", big, []string{agentTestTurn(5, ""), `{"type":"assistant","message":{"usage":{"input_tokens":"many"}}}`}, agentProbeReading{}, false},
		{"no turns", big, []string{`{"type":"user"}`}, agentProbeReading{}, false},
		{"no lines", big, nil, agentProbeReading{}, false},
		{"a longer end only when the first holds no turn", []int{40, 400}, []string{agentTestTurn(9, ""), `{"type":"user","version":"3"}`},
			agentProbeReading{Turns: 1, Peak: 9, Model: "m1", Version: "3"}, true},
		{"the first end that holds a turn stands", []int{90, 4000}, []string{agentTestTurn(99, ""), agentTestTurn(9, "")},
			agentProbeReading{Turns: 1, Peak: 9, Model: "m1"}, true},
	} {
		got, ok := agentProbeRead(agentTestLines(t, k.lines...), k.tails)
		if ok != k.ok || ok && got != k.want {
			t.Errorf("%s: %+v %v, want %+v %v", k.name, got, ok, k.want, k.ok)
		}
	}
	// Request copies take no room in the window.
	blob := `{"type":"api-request-blob","x":"` + strings.Repeat("y", 300) + `"}`
	shape := `{"type":"api-request-shape","x":"` + strings.Repeat("y", 300) + `"}`
	got, ok := agentProbeRead(agentTestLines(t, agentTestTurn(80, ""), blob, shape, agentTestTurn(5, ""), blob), []int{200})
	if !ok || got.Turns != 2 || got.Peak != 80 {
		t.Errorf("with request copies: %+v %v", got, ok)
	}
	// A line fits by its bytes and its line end.
	two := agentTestLines(t, `{"a":1}`, `{"a":2}`)
	for size, want := range map[int]int{0: 0, 7: 0, 8: 1, 15: 1, 16: 2, 99: 2} {
		if n := len(agentProbeEnd(two, size)); n != want {
			t.Errorf("%d lines fit in %d bytes, want %d", n, size, want)
		}
	}
}

func TestAgentProbeOpen(t *testing.T) {
	user := func(text string) string {
		return fmt.Sprintf(`{"type":"user","timestamp":"T1","message":{"content":%s}}`, text)
	}
	dir := "x/team-" + "roles/"
	for _, k := range []struct {
		name, start, role string
		size              int
		lines             []string
	}{
		{"the first role the prompt names", "T1", "dev-2", 9999, []string{user(`"read ` + dir + `dev-2.md then ` + dir + `qa.md"`)}},
		{"not a line before the prompt", "T0", "qa", 9999, []string{`{"type":"attachment","timestamp":"T0","content":"` + dir + `adversary.md"}`, user(`"` + dir + `qa.md"`)}},
		{"not a later user record", "T1", "", 9999, []string{user(`"go"`), user(`"` + dir + `qa.md"`)}},
		{"text blocks", "T1", "pm", 9999, []string{user(`["` + dir + `dev.md",{"type":"text","text":"a"},{"type":"text","text":"` + dir + `pm.md"}]`)}},
		{"a record with no content is no prompt", "", "sm", 9999, []string{`{"type":"user","message":{}}`, `{"type":"user","content":"` + dir + `sm.md"}`}},
		{"text blocks at the record's top level", "", "pm", 9999, []string{`{"type":"user","content":[{"type":"text","text":"` + dir + `pm.md"}]}`}},
		{"a list in the message goes before one at the top level", "", "qa", 9999, []string{`{"type":"user","message":{"content":[{"text":"` + dir + `qa.md"}]},"content":[{"text":"` + dir + `pm.md"}]}`}},
		{"the first line's end takes the place of the prompt's last byte", "", "", 7 + len(user(`"`+dir+`qa.md"`)), []string{`{"a":1}`, user(`"` + dir + `qa.md"`)}},
		{"one byte more holds both lines", "T1", "qa", 8 + len(user(`"`+dir+`qa.md"`)), []string{`{"a":1}`, user(`"` + dir + `qa.md"`)}},
		{"capitals are no role file", "T1", "", 9999, []string{user(`"` + dir + `QA.md"`)}},
		{"past the start", "", "", 20, []string{user(`"` + dir + `qa.md"`)}},
	} {
		if start, role := agentProbeOpen(agentTestLines(t, k.lines...), k.size); start != k.start || role != k.role {
			t.Errorf("%s: %q %q, want %q %q", k.name, start, role, k.start, k.role)
		}
	}
}

func TestAgentProbeLedgerRole(t *testing.T) {
	rows, _ := record.SpawnParse([]byte(strings.Join([]string{
		`{"name":"dev","role":"dev","tool_use_id":"t1"}`, `{"name":"dev-escalated","role":"dev-escalated","tool_use_id":"t2"}`,
		`{"name":"x","role":"qa","tool_use_id":"t1"}`, `{"name":"adev-escalated","role":null}`, `{"name":"","role":"pm"}`,
		`{"name":"know","role":"z"}`, `{"name":"seat","role":""}`, `{"name":"sea","role":"sm"}`, `{"name":"twin","role":"a"}`, `{"name":"twin","role":"b"}`, `{"role":"","tool_use_id":"t9"}`,
		// The longest name by its letters, not by its bytes.
		`{"name":"\u00e9\u00e9\u00e9","role":"short"}`, `{"name":"wxyz","role":"long"}`}, "\n")))
	for _, k := range []struct{ id, agent, want string }{
		{"t2", "adev-1", "dev-escalated"}, {"t1", "none", "qa"}, {"", "adev-escalated-s1-ff", "dev-escalated"}, {"t7", "adev-s1", "dev"},
		{"", "aqa", ""}, {"", "unknown", ""}, {"", "aseat-1", ""}, {"", "atwin", "b"}, {"t9", "adev-1", ""}, {"", "a\u00e9\u00e9\u00e9-wxyz", "long"},
	} {
		if got := agentProbeLedgerRole(rows, k.id, k.agent); got != k.want {
			t.Errorf("id %q agent %q: %q, want %q", k.id, k.agent, got, k.want)
		}
	}
}

func TestAgentProbeNumbers(t *testing.T) {
	for _, k := range []struct {
		a, b string
		want int64 // -1: none
	}{
		{"2030-01-01T00:00:00Z", "2030-01-01T02:00:00Z", 7200}, {"2030-01-01T00:00:00.900Z", "2030-01-01T00:00:01.100Z", 1},
		{"2030-01-01T00:00:00Z", "2030-01-01T00:00:00Z", 0}, {"2030-01-01T00:00:01Z", "2030-01-01T00:00:00Z", -1},
		{"", "2030-01-01T00:00:00Z", -1}, {"2030-01-01T00:00:00Z", "", -1}, {"2030-01-01T00:00:00+01:00", "2030-01-01T00:00:00Z", -1},
	} {
		got := agentProbeSeconds(k.a, k.b)
		if k.want < 0 && got != nil || k.want >= 0 && (got == nil || *got != k.want) {
			t.Errorf("%s to %s: %v", k.a, k.b, got)
		}
	}
	if n := agentProbeSprint("0291", true); n == nil || *n != 291 {
		t.Error("a sprint id is not read")
	}
	if agentProbeSprint("", false) != nil || agentProbeSprint("99999999999999999999", true) != nil {
		t.Error("no sprint id gives a number")
	}
}

func TestAgentProbeFinal(t *testing.T) {
	const euro = "\u20ac"
	msg := "aa" + euro + euro + euro + "bb"
	cut := "\n" + agentProbeCut + "\n"
	for size, want := range map[int]string{13: msg, 14: msg, 12: "aa" + euro + euro + euro + "b" + cut, 7: "aa" + euro + cut, 8: "aa" + euro + euro + cut, 2: "aa" + cut} {
		if got := agentProbeFinal(msg, size); got != want {
			t.Errorf("%d: %q, want %q", size, got, want)
		}
	}
	for id, want := range map[string]bool{"a1": true, "A_b.c-9": true, "": false, ".a": false, "../a": false, "a/b": false, "a b": false, "a\n": false, "\u00e9": false, "a\x00": false} {
		if agentProbeFileID(id) != want {
			t.Errorf("%q as a file name: %v", id, !want)
		}
	}
}

// agentProbeSeed makes a project with a snapshot, a lead transcript of figures no teammate has, and one teammate.
func agentProbeSeed(t *testing.T, w base.World, agent string, lines ...string) (lead string) {
	t.Helper()
	agentTestFile(t, record.InflightSnapshotPath(w), "# S", "- **sprint_id:** 291")
	lead = filepath.Join(w.Root, "session.jsonl")
	agentTestFile(t, lead, `{"type":"assistant","timestamp":"2020-01-01T00:00:00Z","message":{"model":"LEAD","usage":{"input_tokens":999000}}}`)
	agentTestFile(t, record.TranscriptSubagentPath(lead, agent), lines...)
	return lead
}

func agentProbeAsk(t *testing.T, w base.World, lead, agent, message string) {
	t.Helper()
	p := agentTestPayload(t, map[string]any{"hook_event_name": evSub, "transcript_path": lead, "agent_id": agent, "last_assistant_message": message})
	if a := agentProbeRow(w, p); a.Deny != "" || a.Message != "" || a.Context != "" || a.Feedback != "" || a.Allow != "" || a.Terminal != "" || a.Rewrite != nil {
		t.Errorf("the row answers: %+v", a)
	}
}

// Request copies in the file itself take no room from the turns before them.
func TestAgentProbeRowPastRequestCopies(t *testing.T) {
	w, _ := basetest.World(t)
	lead := agentProbeSeed(t, w, "a1", agentTestTurn(90, ""), `{"type":"api-request-blob","x":"`+strings.Repeat("y", agentProbeTails[0])+`"}`, agentTestTurn(60, ""))
	agentProbeAsk(t, w, lead, "a1", "")
	if got := agentTestRead(record.SpawnStoppedPath(w)); !strings.Contains(got, `"turns":2,"peak_tokens":90`) {
		t.Errorf("the line: %s", got)
	}
}

func agentTestRead(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return "<none>"
	}
	return string(b)
}

func TestAgentProbeRow(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		lead := agentProbeSeed(t, w, "adev-1", `{"type":"user","timestamp":"2030-01-01T00:00:00.5Z","message":{"content":"team-`+`roles/qa.md"}}`,
			`{"type":"assistant","version":"9","timestamp":"2030-01-01T00:01:00Z","effort":"high","message":{"model":"m","usage":{"input_tokens":60}}}`)
		out := record.SpawnStoppedPath(w)
		agentProbeAsk(t, w, lead, "adev-1", "")
		bare := `{"v":3,"ts":"2030-01-02T03:04:05Z","sprint":291,"agent_id":"adev-1","model":"m","role":"qa","turns":1,"peak_tokens":60,"compactions":0,"duration_s":60,"effort":"high","definition":null,"tool_use_id":null,"transcript_version":"9"}` + "\n"
		if got := agentTestRead(out); got != bare {
			t.Fatalf("the line:\n%s", got)
		}
		// With the meta file and the ledger: the definition, the id and the role the guard bound.
		agentTestFile(t, record.TranscriptSubagentMetaPath(lead, "adev-1"), `{"agentType":"dev","toolUseId":"t1"}`)
		agentTestFile(t, record.SpawnLedgerPath(w), `{"name":"adev-1","role":"wrong"}`, `{"role":"dev","tool_use_id":"t1"}`)
		agentProbeAsk(t, w, lead, "adev-1", "")
		full := strings.NewReplacer(`"role":"qa"`, `"role":"dev"`, `"definition":null,"tool_use_id":null`, `"definition":"dev","tool_use_id":"t1"`).Replace(bare)
		if got := agentTestRead(out); got != bare+full {
			t.Fatalf("the second line:\n%s", got)
		}
		agentTestFile(t, record.TranscriptSubagentMetaPath(lead, "adev-1"), `{"agentType":"adev-1","customAgentType":"dev"}`)
		agentProbeAsk(t, w, lead, "adev-1", "")
		if got := agentTestRead(out); !strings.HasSuffix(got, strings.NewReplacer(`"role":"qa"`, `"role":"wrong"`, `"definition":null`, `"definition":"dev"`).Replace(bare)) {
			t.Fatalf("the third line:\n%s", got)
		}
	}
}

// What cannot be read: no line where the figures are gone, never the lead's; a null where one field is.
func TestAgentProbeUnreadable(t *testing.T) {
	turn := agentTestTurn(60, "")
	for name, k := range map[string]struct {
		change func(w base.World, lead string) string // gives the path to replace by a directory, "" for none
		want   string                                 // part of the line; "" for no line
	}{
		"nothing wrong":                {func(w base.World, lead string) string { return "" }, `"peak_tokens":60`},
		"the teammate's transcript":    {func(w base.World, lead string) string { return record.TranscriptSubagentPath(lead, "a1") }, ""},
		"the snapshot":                 {func(w base.World, lead string) string { return record.InflightSnapshotPath(w) }, ""},
		"the lead's transcript":        {func(w base.World, lead string) string { return lead }, `"peak_tokens":60`},
		"the meta file":                {func(w base.World, lead string) string { return record.TranscriptSubagentMetaPath(lead, "a1") }, `"definition":null`},
		"the ledger":                   {func(w base.World, lead string) string { return record.SpawnLedgerPath(w) }, `"role":null`},
		"the file it would be kept in": {func(w base.World, lead string) string { return record.SpawnStoppedPath(w) }, ""},
	} {
		w, _ := basetest.World(t)
		lead := agentProbeSeed(t, w, "a1", turn)
		if p := k.change(w, lead); p != "" {
			if err := os.RemoveAll(p); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(p, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		agentProbeAsk(t, w, lead, "a1", "bye")
		got := agentTestRead(record.SpawnStoppedPath(w))
		if (got != "<none>") != (k.want != "") || !strings.Contains(got, k.want) {
			t.Errorf("%s: %s", name, got)
		}
		if final := agentTestRead(record.OutputPath(w, agentProbeFinalDir+"/a1.txt")); final != "bye" {
			t.Errorf("%s: the last message is %q", name, final)
		}
	}
	w, _ := basetest.World(t)
	lead := agentProbeSeed(t, w, "a1", turn)
	if err := os.Remove(record.TranscriptSubagentPath(lead, "a1")); err != nil {
		t.Fatal(err)
	}
	agentProbeAsk(t, w, lead, "a1", "")
	if got := agentTestRead(record.SpawnStoppedPath(w)); got != "<none>" {
		t.Errorf("no transcript of the teammate: %s", got)
	}
}

func TestAgentProbeKeepsTheLastMessage(t *testing.T) {
	w, _ := basetest.World(t)
	// No state directory: none is made.
	agentProbeAsk(t, w, "", "a1", "x")
	if _, err := os.Stat(record.OutputPath(w, "")); err == nil {
		t.Fatal("the state directory is made")
	}
	if err := os.MkdirAll(record.OutputPath(w, ""), 0o755); err != nil {
		t.Fatal(err)
	}
	dir := record.OutputPath(w, agentProbeFinalDir)
	agentProbeAsk(t, w, "", "a1", "h\u00e9 \U0001f600")
	agentProbeAsk(t, w, "", "a2", strings.Repeat("x", agentProbeCap)+"y")
	if got := agentTestRead(filepath.Join(dir, "a1.txt")); got != "h\u00e9 \U0001f600" {
		t.Errorf("kept %q", got)
	}
	if got := agentTestRead(filepath.Join(dir, "a2.txt")); got != strings.Repeat("x", 65536)+"\n"+agentProbeCut+"\n" {
		t.Errorf("a long message is kept as %d bytes", len(got))
	}
	p, err := frameParse([]byte(`{"hook_event_name":"SubagentStop","agent_id":"a2","last_assistant_message":"x\ud800y"}`))
	if err != nil {
		t.Fatal(err)
	}
	if agentProbeRow(w, p); agentTestRead(filepath.Join(dir, "a2.txt")) != "x\ufffdy" {
		t.Error("a message with half a character pair is lost")
	}
	agentProbeAsk(t, w, "", "a1", "second")
	if got := agentTestRead(filepath.Join(dir, "a1.txt")); got != "second" {
		t.Errorf("a second stop keeps %q", got)
	}
	for _, id := range []string{"", ".b", "../b", "a/b"} {
		agentProbeAsk(t, w, "", id, "x")
	}
	agentProbeAsk(t, w, "", "b1", "")
	agentProbeKeep(w, Payload{Event: "SubagentStart", AgentID: "b2", LastAssistantMessage: "x"})
	names, err := os.ReadDir(dir)
	if err != nil || len(names) != 2 {
		t.Errorf("%d files, %v", len(names), err)
	}
	if _, err := os.Stat(record.OutputPath(w, "b.txt")); err == nil {
		t.Error("a message is written outside its directory")
	}
	// A directory that cannot be written: nothing is left, and the line is still written.
	lead := agentProbeSeed(t, w, "a3", agentTestTurn(60, ""))
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	agentProbeAsk(t, w, lead, "a3", "lost")
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if names, _ := os.ReadDir(dir); len(names) != 2 || !strings.Contains(agentTestRead(record.SpawnStoppedPath(w)), `"agent_id":"a3"`) {
		t.Errorf("%d files, ledger %s", len(names), agentTestRead(record.SpawnStoppedPath(w)))
	}
}

// A line is one JSON object whatever a transcript holds.
func TestAgentProbeLineIsOneObject(t *testing.T) {
	w, _ := basetest.World(t)
	lead := agentProbeSeed(t, w, "a1", `{"type":"assistant","version":"a\nb","message":{"model":"\"\u0000<&>\ud800","usage":{"input_tokens":6}}}`)
	agentProbeAsk(t, w, lead, "a1", "")
	got := agentTestRead(record.SpawnStoppedPath(w))
	var o map[string]any
	if strings.Count(got, "\n") != 1 || json.Unmarshal([]byte(got), &o) != nil || o["transcript_version"] != "a\nb" || !strings.Contains(got, "<&>") {
		t.Errorf("%q", got)
	}
}
