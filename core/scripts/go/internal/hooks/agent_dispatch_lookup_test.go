package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

// agentTestDispatcher is the round-dispatcher's brief as the step file of this tree gives it, its stable block word for
// word and its tail filled in.
func agentTestDispatcher(t *testing.T) string {
	t.Helper()
	const step = "skills/ai-dlc/steps/" + "_dispatch-protocol" + ".md"
	var data []byte
	for _, p := range []string{"../../../../" + step, "../../../../../" + "." + "claude/" + step} {
		if b, err := os.ReadFile(p); err == nil {
			data = b
			break
		}
	}
	const open = "    You are a round-dispatcher."
	_, rest, found := strings.Cut(string(data), "\n"+open)
	var lines []string
	for _, l := range strings.Split(open+rest, "\n") {
		body, in := strings.CutPrefix(l, "    ")
		if !in && l != "" {
			break
		}
		lines = append(lines, body)
	}
	block := strings.TrimRight(strings.Join(lines, "\n"), "\n")
	stable, tail, cut := strings.Cut(block, "\n---\n")
	if !found || !cut || !strings.Contains(stable, "round wait --complete") || !strings.Contains(tail, "Return file:") {
		t.Fatalf("no whole round-dispatcher brief in %s: %q", step, block)
	}
	return stable + "\n---\n" + strings.NewReplacer("<round>", "stories-p1", "<epoch>", "1893553445", "<axis>", "convergence",
		"<count>", "1", "<N>", "7", "<role>", "qa", "<brief path>", "rounds/stories-p1/1.brief", "<deliverable path>", "out/1.md").Replace(tail)
}

// The guard writes no row for a dispatch it finds no role in, and a wait then takes the dispatch from the lead's
// transcript; a dispatch the guard does bind is refused there when its row is missing. Both read one rule, and the
// round-dispatcher's brief, copied as the step file gives it, is a dispatch without a role to both.
func TestAgentDispatchLookupAgrees(t *testing.T) {
	const session, agent, since = "0a1b2c3d-aaaa-bbbb-cccc-000000000001", "abc123", 60
	w, c := basetest.World(t, basetest.Installed())
	agentTestPlant(t, w.Root, agentTestTree())
	home := t.TempDir()
	c.SetEnv("HOME", home)
	c.SetEnv(steer.SessionEnv, session)
	lead := filepath.Join(home, ".claude", "projects", record.TranscriptSlug(w.Root), session+".jsonl")
	const file = "out/r.return"
	agentTestFile(t, record.TranscriptSubagentMetaPath(lead, agent), `{"toolUseId":"toolu_new"}`)
	agentTestFile(t, filepath.Join(w.Root, file), "DELIVERED")
	if err := os.Chtimes(filepath.Join(w.Root, file), basetest.Start, basetest.Start); err != nil {
		t.Fatal(err)
	}
	stamp := basetest.Start.UTC().Add(-since * 1e9).Format("2006-01-02T15:04:05.000Z")

	for _, k := range []struct {
		name     string
		in       map[string]any
		row, own bool // the guard binds it and writes a row; a wait takes it without one
	}{
		{"the round-dispatcher's brief", map[string]any{"prompt": agentTestDispatcher(t)}, false, true},
		{"the sentence on the directory of the role files", map[string]any{"prompt": "a brief of at most 16384 bytes that names no `team-roles/` path"}, false, true},
		{"a name in that directory that is no role file", map[string]any{"prompt": "see team-roles/qa"}, false, true},
		{"a role line in a fence", map[string]any{"prompt": "```\nrole: qa\n```"}, false, true},
		{"a role file", map[string]any{"prompt": "Read .claude/team-roles/qa.md whole." + agentTestDL}, true, false},
		{"a role line", map[string]any{"prompt": "Go.\nrole: dev" + agentTestDL}, true, false},
		{"a role's type", map[string]any{"prompt": "Go." + agentTestDL, "subagent_type": "dev"}, true, false},
		{"a type that is no role's", map[string]any{"prompt": "Go.", "subagent_type": "Explore"}, false, false},
	} {
		if first, _ := agentTestRun(w, agentTestCase{in: k.in}.payload(t, w.Root)); first.Deny != "" {
			t.Errorf("%s: refused: %s", k.name, first.Deny)
			continue
		}
		if got := agentTestNewRow(w.Root); (got != "") != k.row {
			t.Errorf("%s: the guard's row is %q, want one: %v", k.name, got, k.row)
		}
		if err := os.WriteFile(record.SpawnLedgerPath(w), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		line, err := json.Marshal(map[string]any{"type": "assistant", "timestamp": stamp, "message": map[string]any{"id": "m", "role": "assistant",
			"content": []any{map[string]any{"type": "tool_use", "id": "toolu_new", "name": "Agent", "input": k.in}}}})
		if err != nil {
			t.Fatal(err)
		}
		agentTestFile(t, lead, string(line))
		if at := round.WaitDispatchTime(w, agent, ""); at.Found != k.own {
			t.Errorf("%s: its time without a row: %+v, want one: %v", k.name, at, k.own)
		}
		res := base.Call(w, round.WaitVerb, round.WaitSinceFlag, strconv.FormatInt(basetest.Start.Unix()-since, 10), round.WaitDispatchFlag, agent, file)
		if want := "DELIVERED " + file; k.own && (res.Exit != 0 || !strings.Contains(string(res.Printed), want)) {
			t.Errorf("%s: the wait: exit %d %q %q, want %q", k.name, res.Exit, string(res.Printed), string(res.PrintedErr), want)
		} else if !k.own && (res.Exit != 2 || !strings.Contains(string(res.PrintedErr), "holds no row for the tool-use id")) {
			t.Errorf("%s: the wait: exit %d %q %q, want a refusal", k.name, res.Exit, string(res.Printed), string(res.PrintedErr))
		}
	}
}
