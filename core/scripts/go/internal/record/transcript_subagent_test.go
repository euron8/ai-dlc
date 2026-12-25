package record

import (
	"errors"
	"io/fs"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestTranscriptSubagentPaths(t *testing.T) {
	if got := TranscriptSubagentPath("/x/s1.jsonl", "a1"); got != "/x/s1/subagents/agent-a1.jsonl" {
		t.Error(got)
	}
	if got := TranscriptSubagentMetaPath("/x/s1.jsonl", "a1"); got != "/x/s1/subagents/agent-a1.meta.json" {
		t.Error(got)
	}
	for name, want := range map[string]string{"agent-a1.meta.json": "a1", "agent-a1.jsonl": "", "x-a1.meta.json": "", "agent-.meta.json": ""} {
		if id, _ := transcriptMetaAgentID(name); id != want {
			t.Errorf("%s: %q", name, id)
		}
	}
	if _, ok := transcriptMetaAgentID("agent.meta.json"); ok {
		t.Error("a name shorter than its two ends was taken")
	}
}

func TestTranscriptSubagents(t *testing.T) {
	w, _ := basetest.World(t)
	tr := w.Root + "/s1.jsonl"
	if _, _, err := TranscriptSubagents(w, tr); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no directory: %v", err)
	}
	if _, err := TranscriptSubagentMeta(w, tr, "a1"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("no meta file: %v", err)
	}
	transcriptWrite(t, TranscriptSubagentMetaPath(tr, "a1"), `{"toolUseId":"t1","customAgentType":"dev","agentType":"custom","description":"d"}`)
	transcriptWrite(t, TranscriptSubagentMetaPath(tr, "a2"), `{"agentType":"x","toolUseId":null}`)
	bad := transcriptWrite(t, TranscriptSubagentMetaPath(tr, "a3"), `{"toolUseId":`)
	transcriptWrite(t, TranscriptSubagentPath(tr, "a1"), "{}\n")
	all, malformed, err := TranscriptSubagents(w, tr)
	if err != nil || len(all) != 2 || len(malformed) != 1 || malformed[0] != bad {
		t.Fatalf("%+v, %v, %v", all, malformed, err)
	}
	if a := all[0]; a.AgentID != "a1" || a.ToolUseID != "t1" || a.CustomAgentType != "dev" || a.AgentType != "custom" || a.Description != "d" {
		t.Errorf("the four keys: %+v", a)
	}
	if all[1].ToolUseID != "" {
		t.Errorf("a null key: %+v", all[1])
	}
	if s, err := TranscriptSubagentMeta(w, tr, "a1"); err != nil || s.ToolUseID != "t1" {
		t.Errorf("one meta: %+v, %v", s, err)
	}
	if _, err := TranscriptSubagentMeta(w, tr, "a3"); err == nil {
		t.Error("a malformed meta file was read as one")
	}
	transcriptUnreadable(t, TranscriptSubagentMetaPath(tr, "a1"))
	if _, _, err := TranscriptSubagents(w, tr); err == nil {
		t.Error("an unreadable meta file was passed over")
	}
}
