package jointest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// shcmdJoinPayload is the recorded Bash payload with this command, this declared timeout (0 for none), the
// project as its directory and this session transcript.
func shcmdJoinPayload(t *testing.T, recorded []byte, command string, timeout int, cwd, transcript string) []byte {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal(recorded, &p); err != nil {
		t.Fatal(err)
	}
	in := map[string]any{"command": command}
	if timeout > 0 {
		in["timeout"] = timeout
	}
	p["tool_input"], p["cwd"], p["transcript_path"] = in, cwd, transcript
	delete(p, "agent_id")
	delete(p, "agent_type")
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The three checks on shell commands, through the hook entry file and the built program with the rows the
// units attached: for each check one call that is refused, with that check's own reason, and its nearest
// call that passes with nothing said.
func TestShcmdJoinBuiltProgram(t *testing.T) {
	basetest.Beside(t)
	fp := newFrameProject(t, false, false)
	// The frame's own join empties the attached rows of the copy it builds; this one builds the rows as
	// they are attached.
	if err := os.Remove(filepath.Join(fp.tr.src, "internal", "hooks", "zz_join_attach.go")); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(fp.dir)
	if err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "init.defaultBranch=main"}, args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + fp.home, "GIT_CONFIG_GLOBAL=" + basetest.GitConfig(), "GIT_CONFIG_NOSYSTEM=1"}
		if refusal := basetest.MakeRefusal(cmd.Args); refusal != "" {
			t.Fatal(refusal)
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	w, _ := basetest.World(t)
	basetest.EmptyAtToChange(t, w, dir, basetest.OtherChange("the project of the built hook program, which this test builds and commits in"))
	git("commit", "-q", "--allow-empty", "-m", "base")

	put := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	home, err := filepath.EvalSymlinks(fp.home)
	if err != nil {
		t.Fatal(err)
	}
	transcript := filepath.Join(home, ".claude", "projects", "p", "s1.jsonl")
	put(transcript, `{"type":"user","message":{"role":"user","content":"hello"}}`+"\n")
	snapshot := record.InflightSnapshotPath(base.World{Root: dir})
	table := func(rows string) {
		put(snapshot, "# Snapshot\n\n## "+record.InflightSection+"\n\n"+record.InflightHeader+"\n"+rows)
	}

	recorded := frameRecorded(t)
	if first := fp.hookRun(recorded["payloads/SessionStart-startup"], nil, "SessionStart"); first.exit != 0 || fp.tr.builds() != 1 {
		t.Fatalf("the first SessionStart: %+v (builds %d)", first, fp.tr.builds())
	}

	for _, c := range []struct {
		name, command string
		timeout       int
		rows          string
		deny          string // a text only this check's reason carries; "" for a call that passes
	}{
		{"budget, over", "sleep 5", 600000, "", "AI_DLC_STEERING_BUDGET"},
		{"budget, none declared", "sleep 5", 0, "", ""},
		{"commit, a teammate live", "git commit --allow-empty -m x", 0, "dev-1 | dev | a.md | t | in-flight\n", "dev-1"},
		{"commit, nobody live", "git commit --allow-empty -m x", 0, "", ""},
		{"advisor, a transcript removed", "rm " + transcript, 0, "", "harness transcript"},
		{"advisor, a transcript read", "cat " + transcript, 0, "", ""},
	} {
		table(c.rows)
		r := fp.hookRun(shcmdJoinPayload(t, recorded["payloads/PreToolUse-Bash"], c.command, c.timeout, dir, transcript), nil, "PreToolUse")
		if r.exit != 0 {
			t.Errorf("%s: exit %d, stderr %q", c.name, r.exit, r.stderr)
			continue
		}
		if c.deny == "" {
			if r.stdout != "{}\n" || r.stderr != "" {
				t.Errorf("%s: a call that passes printed %q, and %q on standard error", c.name, r.stdout, r.stderr)
			}
			continue
		}
		var o struct {
			H struct {
				Event    string `json:"hookEventName"`
				Decision string `json:"permissionDecision"`
				Reason   string `json:"permissionDecisionReason"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &o); err != nil || o.H.Event != "PreToolUse" || o.H.Decision != "deny" || !strings.Contains(o.H.Reason, c.deny) {
			t.Errorf("%s: no refusal naming %q: %q (%v), standard error %q", c.name, c.deny, r.stdout, err, r.stderr)
		}
	}
	if fp.tr.builds() != 1 {
		t.Errorf("the program was built %d times for one source", fp.tr.builds())
	}
}
