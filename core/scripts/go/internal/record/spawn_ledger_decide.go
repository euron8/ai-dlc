package record

import (
	"encoding/json"

	regexp "ai-dlc/internal/base/lazyre"
)

// SpawnRow is one row of the spawn ledger: a dispatch the dispatch guard let through. A text field is "" where
// the row holds null or lacks the key; Has tells the two apart.
type SpawnRow struct {
	V      int64
	TS     string // when it was dispatched, UTC
	Sprint *int64 // nil: no sprint
	Name   string
	Role   string

	ModelPinned    string
	TierPinned     string
	ModelRequested string
	ModelBound     string
	EffortBound    string

	RoleContractCited bool
	ContractVia       string // "prompt" or "definition"
	RoleFileReadable  bool
	DefinitionBound   bool
	DefinitionStale   bool

	NameStripped  string
	ToolUseID     string
	ParentAgentID string // the agent that dispatched; "" is the lead. A row without the key does not say
	Shard         string // a row without the key was written by an older guard
	InvokedBound  bool

	ShardRaw          string // written only beside the shard "invalid-exception"
	Mark              string
	MarkFile          string
	Remediates        string
	RemediatesInvalid string

	Line   int                        // of a row that was read: its line, from 1
	Fields map[string]json.RawMessage // of a row that was read: every key, as written
}

// spawnShardInvalid is the one shard value that carries the brief's own text beside it.
const spawnShardInvalid = "invalid-exception"

// Has: the row that was read carried the key, whatever its value.
func (r SpawnRow) Has(key string) bool { _, ok := r.Fields[key]; return ok }

// SpawnEncode is the row's line in the ledger, newline included. V is always 1 and InvokedBound always true:
// they say which writer wrote the row, so what r holds for them is not used.
func SpawnEncode(r SpawnRow) []byte {
	var o spawnObject
	o.number("v", 1)
	o.text("ts", r.TS)
	o.numberOrNull("sprint", r.Sprint)
	o.textOrNull("name", r.Name)
	o.text("role", r.Role)
	o.textOrNull("model_pinned", r.ModelPinned)
	o.textOrNull("tier_pinned", r.TierPinned)
	o.textOrNull("model_requested", r.ModelRequested)
	o.text("model_bound", r.ModelBound)
	o.textOrNull("effort_bound", r.EffortBound)
	o.flag("role_contract_cited", r.RoleContractCited)
	o.textOrNull("contract_via", r.ContractVia)
	o.flag("role_file_readable", r.RoleFileReadable)
	o.flag("definition_bound", r.DefinitionBound)
	o.flag("definition_stale", r.DefinitionStale)
	o.textOrNull("name_stripped", r.NameStripped)
	o.textOrNull("tool_use_id", r.ToolUseID)
	o.text("parent_agent_id", r.ParentAgentID)
	o.textOrNull("shard", r.Shard)
	o.flag("invoked_bound", true)
	if r.Shard == spawnShardInvalid {
		o.text("shard_raw", r.ShardRaw)
	}
	for _, kv := range [][2]string{{"mark", r.Mark}, {"mark_file", r.MarkFile}, {"remediates", r.Remediates},
		{"remediates_invalid", r.RemediatesInvalid}} {
		if kv[1] != "" {
			o.text(kv[0], kv[1])
		}
	}
	return o.line()
}

// SpawnParse reads the ledger's bytes: its rows in file order and how many lines were not a JSON object.
func SpawnParse(data []byte) (rows []SpawnRow, skipped int) {
	transcriptEachLine(data, func(n int, raw []byte) {
		f, ok := transcriptObject(raw)
		if !ok {
			skipped++
			return
		}
		str := func(k string) string { return transcriptString(f[k]) }
		v, _ := transcriptInt(f["v"])
		rows = append(rows, SpawnRow{V: v, TS: str("ts"), Sprint: spawnInt(f["sprint"]), Name: str("name"),
			Role: str("role"), ModelPinned: str("model_pinned"), TierPinned: str("tier_pinned"),
			ModelRequested: str("model_requested"), ModelBound: str("model_bound"), EffortBound: str("effort_bound"),
			RoleContractCited: transcriptTrue(f["role_contract_cited"]), ContractVia: str("contract_via"),
			RoleFileReadable: transcriptTrue(f["role_file_readable"]),
			DefinitionBound:  transcriptTrue(f["definition_bound"]),
			DefinitionStale:  transcriptTrue(f["definition_stale"]), NameStripped: str("name_stripped"),
			ToolUseID: str("tool_use_id"), ParentAgentID: str("parent_agent_id"), Shard: str("shard"),
			InvokedBound: transcriptTrue(f["invoked_bound"]), ShardRaw: str("shard_raw"), Mark: str("mark"),
			MarkFile: str("mark_file"), Remediates: str("remediates"), RemediatesInvalid: str("remediates_invalid"),
			Line: n, Fields: f})
	})
	return rows, skipped
}

func spawnInt(raw json.RawMessage) *int64 {
	if n, ok := transcriptInt(raw); ok {
		return &n
	}
	return nil
}

// SpawnStoppedRow is one row of the stopped-teammate ledger: a teammate that ended, and what it used.
type SpawnStoppedRow struct {
	V                 int64
	TS                string
	Sprint            *int64
	AgentID           string
	Model             string
	Role              string
	Turns             int64
	PeakTokens        int64
	Compactions       int64
	DurationS         *int64 // seconds; nil: not known
	Effort            string
	Definition        string
	ToolUseID         string // "" for a teammate started by name
	TranscriptVersion string

	Line   int
	Fields map[string]json.RawMessage
}

// Has: the row that was read carried the key, whatever its value.
func (r SpawnStoppedRow) Has(key string) bool { _, ok := r.Fields[key]; return ok }

// SpawnStoppedEncode is the row's line in the ledger, newline included. V is always 3.
func SpawnStoppedEncode(r SpawnStoppedRow) []byte {
	var o spawnObject
	o.number("v", 3)
	o.text("ts", r.TS)
	o.numberOrNull("sprint", r.Sprint)
	o.text("agent_id", r.AgentID)
	o.textOrNull("model", r.Model)
	o.textOrNull("role", r.Role)
	o.number("turns", r.Turns)
	o.number("peak_tokens", r.PeakTokens)
	o.number("compactions", r.Compactions)
	o.numberOrNull("duration_s", r.DurationS)
	o.textOrNull("effort", r.Effort)
	o.textOrNull("definition", r.Definition)
	o.textOrNull("tool_use_id", r.ToolUseID)
	o.textOrNull("transcript_version", r.TranscriptVersion)
	return o.line()
}

var spawnToolUseID = regexp.MustCompile(`"tool_use_id"[ \t]*:[ \t]*"([^"\\]+)"`)

// SpawnStoppedParse reads the ledger's bytes: its rows in file order, how many lines were not a JSON object,
// and the tool use ids such lines still name. A line is written here only when a teammate has ended, so an id
// on a damaged line is a teammate that ended; the line is never given as a row.
func SpawnStoppedParse(data []byte) (rows []SpawnStoppedRow, skipped int, damagedIDs []string) {
	transcriptEachLine(data, func(n int, raw []byte) {
		f, ok := transcriptObject(raw)
		if !ok {
			skipped++
			for _, m := range spawnToolUseID.FindAllSubmatch(raw, -1) {
				damagedIDs = append(damagedIDs, string(m[1]))
			}
			return
		}
		str := func(k string) string { return transcriptString(f[k]) }
		num := func(k string) int64 { v, _ := transcriptInt(f[k]); return v }
		rows = append(rows, SpawnStoppedRow{V: num("v"), TS: str("ts"), Sprint: spawnInt(f["sprint"]),
			AgentID: str("agent_id"), Model: str("model"), Role: str("role"), Turns: num("turns"),
			PeakTokens: num("peak_tokens"), Compactions: num("compactions"), DurationS: spawnInt(f["duration_s"]),
			Effort: str("effort"), Definition: str("definition"), ToolUseID: str("tool_use_id"),
			TranscriptVersion: str("transcript_version"), Line: n, Fields: f})
	})
	return rows, skipped, damagedIDs
}
