package jointest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/hooks"
	"ai-dlc/internal/record"
)

// The session-life checks through the hook entry file and the built program, one compaction and one stop: what
// each event may print is the harness's contract, so it is read as the harness reads it.
func TestLifeJoinBuiltProgram(t *testing.T) {
	basetest.Beside(t)
	for _, installed := range []bool{false, true} {
		lifeJoinLayout(t, installed)
	}
}

type lifeJoinOut struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
	H        struct {
		Event    string         `json:"hookEventName"`
		Decision string         `json:"permissionDecision"`
		Reason   string         `json:"permissionDecisionReason"`
		Context  string         `json:"additionalContext"`
		Input    map[string]any `json:"updatedInput"`
	} `json:"hookSpecificOutput"`
}

func lifeJoinLayout(t *testing.T, installed bool) {
	t.Helper()
	fp := newFrameProject(t, installed, false)
	// The rows are built as the units attached them, not with the frame's own two stand-ins.
	if err := os.Remove(filepath.Join(fp.tr.src, "internal", "hooks", "zz_join_attach.go")); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(fp.dir)
	if err != nil {
		t.Fatal(err)
	}
	put := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	layout := base.Distribution
	if installed {
		layout = base.Installed
	}
	at := func(dist string) string { p, _ := base.InLayout(layout, dist); return filepath.Join(dir, p) }
	w := base.World{Root: dir}
	skill := "core/skills/ai-" + "dlc/"
	step := at(skill + "steps/story-dev.md")
	snapshot := record.SnapshotPath(w)
	body := strings.Repeat(strings.Repeat("x", 60)+"\n", 600)
	put(step, body)
	put(at(skill+"postcompact-digest.md"), "a\n")
	put(filepath.Join(dir, ".claude", "rules", "ai-"+"dlc-rule-1.md"), "a\n")
	put(snapshot, "# S\n\n## Pipeline Position\n- current_step_file: story-dev.md\n\n## Recent Activity\n"+body)
	transcript := filepath.Join(dir, "t", "s1.jsonl")
	put(transcript, `{"type":"user","message":{"role":"user","content":"<command-message>ai-`+`dlc</command-message>\n<command-name>/ai-`+`dlc</command-name>"}}`+"\n")

	recorded := frameRecorded(t)
	run := func(name string, set map[string]any) (ran, lifeJoinOut) {
		t.Helper()
		var p map[string]any
		if err := json.Unmarshal(recorded["payloads/"+name], &p); err != nil {
			t.Fatal(err)
		}
		delete(p, "agent_id")
		delete(p, "agent_type")
		p["cwd"], p["transcript_path"], p["session_id"] = dir, transcript, "s-1"
		for k, v := range set {
			p[k] = v
		}
		in, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		// A harness version is given, so that no other program is asked for one.
		r := fp.hookRun(in, []string{"AI_AGENT=claude-code_2-1-0_agent"}, frameEventOf(t, in))
		if r.exit != 0 {
			t.Fatalf("installed %v, %s: exit %d, standard error %q", installed, name, r.exit, r.stderr)
		}
		var o lifeJoinOut
		if strings.HasPrefix(r.stdout, "{") {
			if err := json.Unmarshal([]byte(r.stdout), &o); err != nil {
				t.Fatalf("%s: not one object: %q (%v)", name, r.stdout, err)
			}
		}
		return r, o
	}
	bad := func(what string, r ran) {
		t.Helper()
		t.Errorf("installed %v: not so: %s\n%.700q\n%.300q", installed, what, r.stdout, r.stderr)
	}

	// The first start builds the program, and gives the contract alone.
	if r, o := run("SessionStart-startup", nil); strings.Count(o.H.Context, "PROVENANCE CONTRACT") != 1 || o.H.Event != "SessionStart" {
		bad("a start gives the contract", r)
	}
	// Before a compaction: the harness reads this output as instructions, so it is plain text.
	if r, _ := run("PreCompact-manual", nil); !strings.Contains(r.stdout, "LOCKED_REQUIREMENTS") || strings.HasPrefix(r.stdout, "{") {
		bad("instructions as plain text", r)
	}
	r, o := run("SessionStart-compact", nil)
	if n := utf8.RuneCountInString(o.H.Context); n > hooks.FrameContextCap || strings.Count(o.H.Context, "POST-COMPACT RECOVERY") != 1 || strings.Count(o.H.Context, "PROVENANCE CONTRACT") != 1 {
		bad("the recovery and the contract in one block that arrives whole", r)
	}
	if r, o := run("PostCompact-manual", nil); o.Decision != "" || o.H.Decision != "" {
		bad("a finished compaction decides nothing", r)
	}

	if r, o := run("PreToolUse-Bash", map[string]any{"tool_input": map[string]any{"command": "ls"}}); o.H.Decision != "deny" || !strings.Contains(o.H.Reason, "Read ") || !strings.Contains(o.H.Context, "ai-dlc-recover-gate") {
		bad("a call is refused with the read that is owed and its context", r)
	}
	read := func(input map[string]any) (ran, lifeJoinOut) {
		return run("PreToolUse-Read", map[string]any{"tool_input": input})
	}
	// A rewrite never goes out beside a refusal, and carries no decision when it goes out.
	if r, o := read(map[string]any{"file_path": snapshot}); o.H.Decision != "deny" || o.H.Input != nil {
		bad("a bare Read that is too large is refused and not rewritten", r)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(snapshot), ".recover-fired")); err != nil {
		t.Fatal(err)
	}
	if r, o := read(map[string]any{"file_path": snapshot}); o.H.Decision != "" || o.H.Input["offset"] != 1.0 || o.H.Input["file_path"] != snapshot {
		bad("a bare Read of a protected file gets its offset and no decision", r)
	}
	if r, _ := read(map[string]any{"file_path": snapshot, "offset": 1, "limit": 5}); r.stdout != "{}\n" {
		bad("a Read with a range is left alone", r)
	}
	if r, o := run("PostToolUse-Read", map[string]any{"tool_input": map[string]any{"file_path": step}}); o.Decision != "" || o.H.Decision != "" {
		bad("nothing after a Read decides", r)
	}

	// The end of a turn: one object that blocks, with exit 0; under a pause nothing holds and the signal is there.
	if r, o := run("Stop-first", nil); o.Decision != "block" || o.Reason == "" || o.H.Decision != "" {
		bad("the lead's stop is held", r)
	}
	if err := os.WriteFile(record.HandoffPauseFlagPath(w), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	idle, err := record.HandoffDriverPath(base.World{Root: dir, FS: base.RealWorld().FS, Env: func(string) string { return "" }}, record.HandoffDriverIdle)
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(idle)
	if r, o := run("Stop-first", nil); o.Decision != "" {
		bad("a paused stop goes through", r)
	}
	if _, err := os.Stat(idle); err != nil {
		t.Errorf("installed %v: a finished turn left no signal for the driver: %v", installed, err)
	}
	if fp.tr.builds() != 1 {
		t.Errorf("installed %v: the program was built %d times for one source", installed, fp.tr.builds())
	}
}
