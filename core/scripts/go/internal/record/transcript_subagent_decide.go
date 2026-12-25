package record

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

const (
	transcriptAgentPrefix = "agent-"
	transcriptMetaSuffix  = ".meta.json"
)

// TranscriptSubagentDir is the directory that holds the transcripts of the teammates a session started.
func TranscriptSubagentDir(transcript string) string {
	return filepath.Join(strings.TrimSuffix(transcript, ".jsonl"), "subagents")
}

// TranscriptSubagentPath is the transcript of the teammate agentID of the session at transcript.
func TranscriptSubagentPath(transcript, agentID string) string {
	return filepath.Join(TranscriptSubagentDir(transcript), transcriptAgentPrefix+agentID+".jsonl")
}

// TranscriptSubagentMetaPath is the file that says who that teammate is.
func TranscriptSubagentMetaPath(transcript, agentID string) string {
	return filepath.Join(TranscriptSubagentDir(transcript), transcriptAgentPrefix+agentID+transcriptMetaSuffix)
}

// TranscriptSubagent is one teammate's meta file. A key the file lacks reads "".
type TranscriptSubagent struct {
	AgentID         string // from the file's name
	ToolUseID       string // the dispatch that started it; "" for a teammate started by name
	CustomAgentType string
	AgentType       string
	Description     string
	Fields          map[string]json.RawMessage
}

// transcriptMetaAgentID is the agent id in a meta file's name; ok is false for any other file.
func transcriptMetaAgentID(name string) (id string, ok bool) {
	if !strings.HasPrefix(name, transcriptAgentPrefix) || !strings.HasSuffix(name, transcriptMetaSuffix) ||
		len(name) < len(transcriptAgentPrefix)+len(transcriptMetaSuffix) {
		return "", false
	}
	return name[len(transcriptAgentPrefix) : len(name)-len(transcriptMetaSuffix)], true
}

// TranscriptSubagentParse reads a meta file's bytes; ok is false when they are not one JSON object.
func TranscriptSubagentParse(agentID string, data []byte) (s TranscriptSubagent, ok bool) {
	f, ok := transcriptObject(data)
	if !ok {
		return TranscriptSubagent{AgentID: agentID}, false
	}
	return TranscriptSubagent{AgentID: agentID, ToolUseID: transcriptString(f["toolUseId"]),
		CustomAgentType: transcriptString(f["customAgentType"]), AgentType: transcriptString(f["agentType"]),
		Description: transcriptString(f["description"]), Fields: f}, true
}
