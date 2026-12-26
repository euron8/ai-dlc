package hooks

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// agentProbeFinalDir holds one file per teammate: its last message, the one copy that outlives the notification.
const agentProbeFinalDir = ".subagent-final"

// agentProbeRow records a teammate that ended: its last message in a file of its own, and one line on its run in
// the stopped-teammate ledger. It never answers, whatever fails: an answer here could hold the teammate's stop.
func agentProbeRow(w base.World, p Payload) Answer {
	agentProbeKeep(w, p)
	agentProbeRecord(w, p)
	return Answer{}
}

// agentProbeKeep writes the last message. It needs neither a snapshot nor a transcript, so it runs first; it never
// makes the state directory.
func agentProbeKeep(w base.World, p Payload) {
	if p.Event != evSub || p.LastAssistantMessage == "" || !agentProbeFileID(p.AgentID) {
		return
	}
	if st, err := w.FS.Stat(record.OutputPath(w, "")); err != nil || !st.IsDir {
		return
	}
	if w.FS.Mkdir(record.OutputPath(w, agentProbeFinalDir), 0o755) != nil {
		return
	}
	_ = w.FS.WriteFile(record.OutputPath(w, agentProbeFinalDir+"/"+p.AgentID+".txt"),
		[]byte(agentProbeFinal(p.LastAssistantMessage, agentProbeCap)), 0o600)
}

// agentProbeRecord writes the line. The payload's transcript is the LEAD's; the teammate's own stands beside it, by
// agent id. When that one cannot be read there is no line: the lead's figures never stand in for a teammate's.
func agentProbeRecord(w base.World, p Payload) {
	snap := record.InflightSnapshotPath(w)
	if st, err := w.FS.Stat(snap); err != nil || st.IsDir || p.TranscriptPath == "" {
		return
	}
	agent := p.AgentID
	if agent == "" {
		agent = agentProbeUnknown
	}
	lines, _, err := record.TranscriptRead(w, record.TranscriptSubagentPath(p.TranscriptPath, agent), record.TranscriptOptions{DropBlobs: true})
	if err != nil {
		return
	}
	run, ok := agentProbeRead(lines, agentProbeTails)
	if !ok {
		return
	}
	row := record.SpawnStoppedRow{AgentID: agent, Model: run.Model, Turns: run.Turns, PeakTokens: run.Peak,
		Compactions: run.Compactions, Effort: run.Effort, TranscriptVersion: run.Version}
	start, role := agentProbeOpen(lines, agentProbeHead)
	row.Role, row.DurationS = role, agentProbeSeconds(start, run.End)
	// Each of the three below fills a field that is null when it was not seen; none of them stops the line.
	if meta, err := record.TranscriptSubagentMeta(w, p.TranscriptPath, agent); err == nil {
		row.Definition, row.ToolUseID = meta.CustomAgentType, meta.ToolUseID
		if row.Definition == "" {
			row.Definition = meta.AgentType
		}
	}
	if ledger, err := record.SpawnRead(w); err == nil {
		if bound := agentProbeLedgerRole(ledger.Rows, row.ToolUseID, agent); bound != "" {
			row.Role = bound
		}
	}
	if data, err := w.FS.ReadFile(snap); err == nil {
		row.Sprint = agentProbeSprint(record.SnapshotSprintID(record.SnapshotParse(data)))
	}
	_ = record.SpawnStoppedAppend(w, row)
}
