package jointest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The gate repair check in the built program, started by the entry file as the harness starts it.
func remedJoin(t *testing.T, installed bool) {
	fp := newFrameProject(t, installed, false)
	// The frame's own join empties every row; this one runs the checks that ship.
	if err := os.Remove(filepath.Join(fp.tr.src, "internal", "hooks", "zz_join_attach.go")); err != nil {
		t.Fatal(err)
	}
	put := func(rel, text string) string {
		p := filepath.Join(fp.dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	state := record.OutputName + "/"
	put(state+record.SnapshotName, "# snapshot\n")
	stem := "planning-20300102T020000Z"
	put(state+"gate-adjudication/"+stem+record.AdjudVerdictSuffix, `{"catalog":"core","verdicts":[{"check_id":"3a","verdict":"FAIL"}]}`)
	transcript := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(transcript, []byte(`{"type":"user","message":{"role":"user","content":"dispatched remediator-s7-gate3"}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Only a Write is on record; an Edit is that recording with the tool's name and input changed.
	recorded := frameRecorded(t)["built/PreToolUse-Write"]
	payload := func(tool, file, agent string) []byte {
		var m map[string]any
		if err := json.Unmarshal(recorded, &m); err != nil {
			t.Fatal(err)
		}
		m["tool_name"], m["transcript_path"], m["cwd"] = tool, transcript, fp.dir
		m["tool_input"] = map[string]string{"file_path": file, "content": "x\n"}
		if tool == "Edit" {
			m["tool_input"] = map[string]string{"file_path": file, "old_string": "a", "new_string": "b"}
		}
		delete(m, "agent_id")
		if agent != "" {
			m["agent_id"] = agent
		}
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// The first SessionStart builds the program.
	if r := fp.hookRun(frameRecorded(t)["payloads/SessionStart-startup"], nil, "SessionStart"); r.exit != 0 {
		t.Fatalf("the first SessionStart: %+v", r)
	}
	guarded := filepath.Join(fp.dir, "docs", "architecture"+".md")
	for _, c := range []struct {
		tool, file, agent string
		deny              bool
	}{
		{"Write", guarded, "", true},
		{"Edit", guarded, "", true},
		{"Edit", "docs/new" + ".md", "", true},
		{"Edit", guarded, "a1b2c3d4e", false},
		{"Edit", filepath.Join(fp.dir, "notes.txt"), "", false},
	} {
		r := fp.hookRun(payload(c.tool, c.file, c.agent), nil, "PreToolUse")
		var o struct {
			H struct {
				Decision string `json:"permissionDecision"`
				Reason   string `json:"permissionDecisionReason"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || r.exit != 0 {
			t.Errorf("%s %s: %+v", c.tool, c.file, r)
			continue
		}
		if got := o.H.Decision == "deny" && strings.Contains(o.H.Reason, "Gate pass `"+stem+"` recorded FAIL on check(s) `3a`"); got != c.deny {
			t.Errorf("%s %s by %q: refused %v, want %v: %q", c.tool, c.file, c.agent, got, c.deny, r.stdout)
		}
	}
	put(state+"gate-adjudication/"+stem+".repair.md", "- gate_nonce: "+stem+"\n- remediator_agent_id: remediator-s7-gate3\n- repaired_checks: [3a]\n")
	if r := fp.hookRun(payload("Edit", guarded, ""), nil, "PreToolUse"); r.exit != 0 || strings.Contains(r.stdout, "deny") {
		t.Errorf("a pass with its repair record: %+v", r)
	}
	if err := os.Remove(filepath.Join(fp.dir, filepath.FromSlash(state+record.SnapshotName))); err != nil {
		t.Fatal(err)
	}
	if r := fp.hookRun(payload("Edit", guarded, ""), nil, "PreToolUse"); r.exit != 0 || r.stdout != "{}\n" {
		t.Errorf("a project with no snapshot: %+v", r)
	}
	flow, err := os.ReadFile(filepath.Join(fp.dir, filepath.FromSlash(state), "pipeline-continuation-log"+".md"))
	if err != nil || strings.Count(string(flow), "-- GATE_REMEDIATION_DENIED\n") != 3 {
		t.Errorf("the flow log (%v): %s", err, flow)
	}
}

func TestRemedJoinDistribution(t *testing.T) {
	basetest.Beside(t)
	remedJoin(t, false)
}

func TestRemedJoinInstalled(t *testing.T) {
	basetest.Beside(t)
	remedJoin(t, true)
}
