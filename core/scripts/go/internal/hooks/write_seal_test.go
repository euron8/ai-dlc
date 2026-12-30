package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

const writeSealAgent = "a0123456789abcdef"

// writeTestWorld is a test's World. A program it starts gets a home and a temporary directory of the test's own.
func writeTestWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	writeTestHome(t)
	return basetest.World(t, opts...)
}

// writeTestWorldToChange is writeTestWorld for a test that then changes the repository with git itself.
func writeTestWorldToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	writeTestHome(t)
	return basetest.WorldToChange(t, why, opts...)
}

func writeTestHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
}

// writeWorld is a project AI/DLC is installed into.
func writeWorld(t *testing.T) (base.World, *basetest.Control) {
	t.Helper()
	w, c := writeTestWorld(t, basetest.Installed())
	writeSkillDir(t, w)
	return w, c
}

func writeSkillDir(t *testing.T, w base.World) {
	t.Helper()
	if err := os.MkdirAll(w.Root+"/.claude/skills/ai-dlc", 0o755); err != nil {
		t.Fatal(err)
	}
}

// writeSealShard is a file under seal in the World's state directory, written with the text.
func writeSealShard(t *testing.T, w base.World, name, text string) string {
	t.Helper()
	file := filepath.Join(record.OutputDir(w), "planning-artifacts", "s3", "shards", "arch-p1", name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func writeSealPayload(t *testing.T, fields map[string]any) Payload {
	t.Helper()
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	p, err := frameParse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func writeSealLast(t *testing.T, w base.World, file string) (seal.ToolRow, bool) {
	t.Helper()
	got, err := seal.LastToolRow(w, record.OutputDir(w), []string{file})
	if err != nil || len(got) != 1 {
		t.Fatalf("the last tool row: %v %v", got, err)
	}
	return got[0], got[0].Has
}

// A write of a sealed file leaves one row carrying what the payload said, and the check answers nothing and
// prints nothing.
func TestWriteSealRow(t *testing.T) {
	w, ctl := writeWorld(t)
	file := writeSealShard(t, w, "a.md", "a\n")
	quiet := func(why string, got Answer) {
		t.Helper()
		if got.Deny != "" || got.Allow != "" || got.Context != "" || got.Message != "" || got.Terminal != "" || got.Feedback != "" || len(got.Rewrite) > 0 {
			t.Errorf("%s: the check answered: %+v", why, got)
		}
		if ctl.Stdout() != "" || ctl.Stderr() != "" {
			t.Errorf("%s: the check printed: %q %q", why, ctl.Stdout(), ctl.Stderr())
		}
	}

	quiet("an agent's write", writeSeal(w, writeSealPayload(t, map[string]any{
		"hook_event_name": evPost, "tool_name": "Write", "agent_id": writeSealAgent, "session_id": "s1",
		"tool_use_id": "toolu_1", "transcript_path": "/t.jsonl", "tool_input": map[string]any{"file_path": file},
	})))
	row, has := writeSealLast(t, w, file)
	if !has || row.Row.Actor != seal.ActorAgent || row.Row.AgentID != writeSealAgent || row.Row.Session != "s1" ||
		row.Row.Tool != "Write" || row.Row.ToolUseID != "toolu_1" || row.Row.TranscriptPath != "/t.jsonl" ||
		row.Row.SHA256 != seal.Sha([]byte("a\n")) {
		t.Fatalf("the agent's row: %+v", row)
	}

	// The session's own edit: no agent id, the path given from the project's root.
	if err := os.WriteFile(file, []byte("edited\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(w.Root, file)
	if err != nil {
		t.Fatal(err)
	}
	quiet("the session's edit", writeSeal(w, writeSealPayload(t, map[string]any{
		"hook_event_name": evPost, "tool_name": "Edit", "session_id": "s1", "tool_use_id": "toolu_2",
		"tool_input": map[string]any{"file_path": rel},
	})))
	row, has = writeSealLast(t, w, file)
	if !has || row.Row.Actor != seal.ActorSession || row.Row.AgentID != "" || row.Row.Tool != "Edit" ||
		row.Row.ToolUseID != "toolu_2" || row.Row.SHA256 != seal.Sha([]byte("edited\n")) {
		t.Fatalf("the session's row: %+v", row)
	}
	if got, err := seal.Check(w, record.OutputDir(w), []string{file}); err != nil || got[0].Status != seal.StatusMatch {
		t.Errorf("the row read back: %+v %v", got, err)
	}
}

// writeSealRows counts the ledger's lines.
func writeSealRows(t *testing.T, w base.World) int {
	t.Helper()
	data, err := os.ReadFile(record.ArtifactLedgerPath(w))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range data {
		if b == '\n' {
			n++
		}
	}
	return n
}

// No row: outside an installed project, another tool, no path, a file not under seal, a path of another kind.
func TestWriteSealNoRow(t *testing.T) {
	dist, dctl := writeTestWorld(t)
	dfile := writeSealShard(t, dist, "a.md", "a\n")
	if got := writeSeal(dist, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write",
		"tool_input": map[string]any{"file_path": dfile}})); got.Feedback != "" || got.Context != "" {
		t.Errorf("answered in the distribution: %+v", got)
	}
	if n := writeSealRows(t, dist); n != 0 || dctl.Stdout() != "" || dctl.Stderr() != "" {
		t.Errorf("the distribution: %d rows, printed %q %q", n, dctl.Stdout(), dctl.Stderr())
	}

	w, ctl := writeWorld(t)
	file := writeSealShard(t, w, "a.md", "a\n")
	plain := filepath.Join(w.Root, "notes.md")
	if err := os.WriteFile(plain, []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for why, fields := range map[string]map[string]any{
		"a Bash call":              {"tool_name": "Bash", "tool_input": map[string]any{"file_path": file}},
		"a notebook edit":          {"tool_name": "NotebookEdit", "tool_input": map[string]any{"file_path": file, "notebook_path": file}},
		"no path":                  {"tool_name": "Write", "tool_input": map[string]any{}},
		"an empty path":            {"tool_name": "Write", "tool_input": map[string]any{"file_path": ""}},
		"a file not under seal":    {"tool_name": "Write", "tool_input": map[string]any{"file_path": plain}},
		"a file that is not there": {"tool_name": "Write", "tool_input": map[string]any{"file_path": file + ".gone"}},
		"a path that is a list":    {"tool_name": "Write", "tool_input": map[string]any{"file_path": []string{file}}},
		"a tool input of no kind":  {"tool_name": "Write", "tool_input": "x"},
		"no tool input":            {"tool_name": "Write"},
	} {
		fields["hook_event_name"] = evPost
		if got := writeSeal(w, writeSealPayload(t, fields)); got.Feedback != "" || got.Context != "" || got.Message != "" {
			t.Errorf("%s: answered %+v", why, got)
		}
		if n := writeSealRows(t, w); n != 0 {
			t.Fatalf("%s: %d rows", why, n)
		}
	}
	if ctl.Stdout() != "" || ctl.Stderr() != "" {
		t.Errorf("printed %q %q", ctl.Stdout(), ctl.Stderr())
	}
	// The control: the same World does record the sealed file.
	writeSeal(w, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "MultiEdit",
		"tool_input": map[string]any{"file_path": file}}))
	if n := writeSealRows(t, w); n != 1 {
		t.Fatalf("the sealed file left %d rows", n)
	}
}

// An agent id of any kind marks the row as an agent's: a write is never recorded as the session's because
// the id came as a number.
func TestWriteSealOf(t *testing.T) {
	p := writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Edit", "agent_id": 7, "session_id": "s",
		"tool_use_id": "u", "transcript_path": "/t", "tool_input": map[string]any{"file_path": "f"}})
	got := writeSealOf(p)
	want := seal.ToolWrite{Tool: "Edit", FilePath: "f", AgentID: "7", Session: "s", ToolUseID: "u", TranscriptPath: "/t"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// Each value is taken without NUL bytes and without the line ends after it.
	p = writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Edit", "agent_id": "a\x00b\n", "session_id": "s\x00",
		"tool_use_id": "u\n", "transcript_path": "/t\n\n", "tool_input": map[string]any{"file_path": "f"}})
	if got := writeSealOf(p); got != (seal.ToolWrite{Tool: "Edit", FilePath: "f", AgentID: "ab", Session: "s", ToolUseID: "u", TranscriptPath: "/t"}) {
		t.Errorf("stray bytes: %+v", got)
	}
	p = writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Edit", "agent_id": "\x00\n", "tool_input": map[string]any{"file_path": "f"}})
	if writeSealOf(p).AgentID == "" {
		t.Error("an agent id of stray bytes alone reads as the session")
	}
	if got := writeSealOf(Payload{}); got != (seal.ToolWrite{}) {
		t.Errorf("an empty payload: %+v", got)
	}
}

// A World that fails under the recorder does not fail the call, and the missing row is said.
func TestWriteSealNeverPanics(t *testing.T) {
	w, _ := writeWorld(t)
	file := writeSealShard(t, w, "a.md", "a\n")
	w.FS = nil
	w.Run = nil
	got := writeSeal(w, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write",
		"tool_input": map[string]any{"file_path": file}}))
	if got.Deny != "" || !strings.Contains(got.Feedback, "NOT recorded") || got.Context != "" {
		t.Errorf("answered %+v", got)
	}
}

// The row runs before the derivation check on the same event, so that a slow derivation cannot cost the row.
func TestWriteSealRunsFirst(t *testing.T) {
	p := writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write", "tool_input": map[string]any{"file_path": "x.md"}})
	var order []string
	for _, sel := range frameSelect(frameTable, evPost, p.MatchField, 1) {
		if sel.Row.Check == "content-seal" || sel.Row.Check == "derivation-capture" {
			order = append(order, sel.Row.Check)
		}
	}
	if len(order) != 2 || order[0] != "content-seal" || order[1] != "derivation-capture" {
		t.Fatalf("the order on a Write: %v", order)
	}
	for _, tool := range []string{"Write", "Edit", "MultiEdit"} {
		p := writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": tool, "tool_input": map[string]any{"file_path": "x.md"}})
		found := false
		for _, sel := range frameSelect(frameTable, evPost, p.MatchField, 1) {
			if sel.Row.Check == "content-seal" && frameFuncOf(sel.Row) != nil {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: the seal row is not chosen or has no function", tool)
		}
	}
}

// A path is recorded without NUL bytes and without the line ends after it.
func TestWriteSealStrayBytes(t *testing.T) {
	for _, tail := range []string{"\n", "\n\n", "\x00", "\n\x00"} {
		w, _ := writeWorld(t)
		file := writeSealShard(t, w, "a.md", "a\n")
		writeSeal(w, writeSealPayload(t, map[string]any{"hook_event_name": evPost, "tool_name": "Write",
			"tool_input": map[string]any{"file_path": file + tail}}))
		if _, has := writeSealLast(t, w, file); !has {
			t.Errorf("a path ending in %q left no row", tail)
		}
	}
}
