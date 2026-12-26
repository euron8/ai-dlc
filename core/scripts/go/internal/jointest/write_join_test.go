package jointest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/hooks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The write checks, run by the hook program itself on payloads built here (none of them recorded from a
// session): what the harness is handed is one JSON object, with the refusal and the context beside it.

const writeJoinProgram = "ai-dlc-hook"

// writeJoinWorld is a project with AI/DLC installed, whose clock does not run out.
func writeJoinWorld(t *testing.T) (base.World, *basetest.Control) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())
	w, c := basetest.World(t, basetest.Installed())
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	w.Sleep = func(time.Duration) { <-hold }
	c.SetEnv("TMPDIR", t.TempDir())
	return w, c
}

func writeJoinPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeJoinRun gives the program one payload and returns the one object it printed.
func writeJoinRun(t *testing.T, w base.World, c *basetest.Control, event string, payload map[string]any) map[string]any {
	t.Helper()
	payload["hook_event_name"] = event
	payload["cwd"] = w.Root
	payload["session_id"] = "s-join"
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	c.SetStdin(raw)
	before := len(c.Stdout())
	if exit := base.RunFunc(w, writeJoinProgram, []string{event}); exit != 0 {
		t.Fatalf("exit %d, stderr %q", exit, c.Stderr())
	}
	out := c.Stdout()[before:]
	if strings.Count(strings.TrimRight(out, "\n"), "\n") != 0 {
		t.Fatalf("more than one line printed: %q", out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not one JSON object: %v: %q", err, out)
	}
	return got
}

func writeJoinSpec(t *testing.T, got map[string]any) map[string]any {
	t.Helper()
	spec, _ := got["hookSpecificOutput"].(map[string]any)
	if spec == nil {
		t.Fatalf("no hook output: %v", got)
	}
	return spec
}

func writeJoinStr(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// A Write of a core file: refused, with the context of the core guard in the same object.
func TestWriteJoinCoreFile(t *testing.T) {
	w, c := writeJoinWorld(t)
	skill := w.Root + "/.claude/skills/ai-dlc"
	writeJoinPut(t, w.Root+"/.claude/.ai-dlc-version", "1\n")
	writeJoinPut(t, skill+"/overrides/o.md", "o\n")
	writeJoinPut(t, skill+"/extensions/e.md", "e\n")
	writeJoinPut(t, skill+"/core-manifest.md", "```yaml\ncore_manifest:\n  - SKILL.md\n  - team-roles/*.md\n```\n")
	writeJoinPut(t, skill+"-update/reconcile/setup-sites.md", "sites:\n")
	writeJoinPut(t, w.Root+"/.claude/team-roles/dev.md", "# Dev\nrule\n")
	writeJoinPut(t, w.Root+"/src/a.md", "a\n")

	call := func(path string) map[string]any {
		return writeJoinRun(t, w, c, "PreToolUse", map[string]any{"tool_name": "Write", "tool_use_id": "toolu_join",
			"tool_input": map[string]any{"file_path": path, "content": "x\n"}})
	}
	spec := writeJoinSpec(t, call(w.Root+"/.claude/team-roles/dev.md"))
	if writeJoinStr(spec, "permissionDecision") != "deny" ||
		!strings.Contains(writeJoinStr(spec, "permissionDecisionReason"), ".claude/team-roles/dev.md is an upstream-owned CORE file") {
		t.Errorf("the refusal: %v", spec)
	}
	ctx := writeJoinStr(spec, "additionalContext")
	if !strings.Contains(ctx, "hook=ai-dlc-core-guard event=PreToolUse") || !strings.Contains(ctx, "core files are upstream-owned") {
		t.Errorf("the context beside it: %q", ctx)
	}
	// The control: the same project lets a file of its own through.
	if got := call(w.Root + "/src/a.md"); got["hookSpecificOutput"] != nil && writeJoinStr(writeJoinSpec(t, got), "permissionDecision") == "deny" {
		t.Errorf("a file of the project's own is refused: %v", got)
	}
}

// A context-mode call on a file that must be loaded verbatim: refused, for each name the tool can have.
func TestWriteJoinProtect(t *testing.T) {
	w, c := writeJoinWorld(t)
	writeJoinPut(t, w.Root+"/CLAUDE.md", "rules\n")
	writeJoinPut(t, w.Root+"/src/a.go", "package a\n")
	for _, prefix := range hooks.WriteCtxPrefixes {
		tool := prefix + "ctx_execute_file"
		got := writeJoinRun(t, w, c, "PreToolUse", map[string]any{"tool_name": tool,
			"tool_input": map[string]any{"path": w.Root + "/CLAUDE.md", "language": "shell", "code": "wc -l"}})
		spec := writeJoinSpec(t, got)
		if writeJoinStr(spec, "permissionDecision") != "deny" || !strings.Contains(writeJoinStr(spec, "permissionDecisionReason"), "CLAUDE.md") ||
			!strings.Contains(writeJoinStr(spec, "additionalContext"), "hook=ai-dlc-protect event=PreToolUse") {
			t.Errorf("%s: %v", tool, spec)
		}
		got = writeJoinRun(t, w, c, "PreToolUse", map[string]any{"tool_name": tool,
			"tool_input": map[string]any{"path": w.Root + "/src/a.go", "language": "shell", "code": "wc -l"}})
		if got["hookSpecificOutput"] != nil && writeJoinStr(writeJoinSpec(t, got), "permissionDecision") == "deny" {
			t.Errorf("%s: a file of no protected kind is refused: %v", tool, got)
		}
	}
	if len(hooks.WriteCtxPrefixes) < 2 || len(hooks.WriteCtxTools) < 5 {
		t.Errorf("the tool names: %v %v", hooks.WriteCtxPrefixes, hooks.WriteCtxTools)
	}
}

// A Write that leaves a stale derivation in a sealed file: the call is blocked with the finding, and the seal
// row of that write is already in the ledger.
func TestWriteJoinStaleAfterSeal(t *testing.T) {
	w, c := writeJoinWorld(t)
	state := record.OutputDir(w)
	file := filepath.Join(state, "specs", "s3", "story", "SPEC.md")
	fence := "```"
	text := "# Spec\n\n" + fence + "derived\n$ grep -c . data.txt\n3\n" + fence + "\n"
	writeJoinPut(t, w.Root+"/.claude/.ai-dlc-version", "1\n") // AI/DLC is installed here
	writeJoinPut(t, w.Root+"/data.txt", "a\nb\n")
	writeJoinPut(t, file, text)
	got := writeJoinRun(t, w, c, "PostToolUse", map[string]any{"tool_name": "Write", "tool_use_id": "toolu_join",
		"tool_input": map[string]any{"file_path": file, "content": text}, "tool_response": map[string]any{"type": "create"}})
	if writeJoinStr(got, "decision") != "block" || !strings.Contains(writeJoinStr(got, "reason"), "derivation-stale: ") ||
		!strings.Contains(writeJoinStr(got, "reason"), "recorded: 3; actual: 2") {
		t.Errorf("the answer: %v", got)
	}
	rows, err := seal.LastToolRow(w, state, []string{file})
	if err != nil || len(rows) != 1 || !rows[0].Has || rows[0].Row.SHA256 != seal.Sha([]byte(text)) ||
		rows[0].Row.Tool != "Write" || rows[0].Row.ToolUseID != "toolu_join" || rows[0].Row.Session != "s-join" {
		t.Errorf("the seal row: %+v %v", rows, err)
	}
	if left, err := os.ReadDir(w.Env("TMPDIR")); err != nil || len(left) != 0 {
		t.Errorf("left in the temporary directory: %v %v", left, err)
	}
}
