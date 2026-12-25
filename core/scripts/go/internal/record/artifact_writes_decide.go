package record

import "encoding/json"

// The two kinds of row in the write ledger.
const (
	ArtifactKindSeal  = "content-seal"
	ArtifactKindWrite = "artifact-write"
)

// ArtifactSeal is a row that records the hash of what a write left.
type ArtifactSeal struct {
	TS             string
	Path           string // from the state directory's name on; a review shard's from its worktree's root
	Actor          string // "agent", "session" (the top-level session), or "program:<name>"
	AgentID        string // "" for the top-level session and for a program
	Session        string
	Tool           string
	ToolUseID      string
	TranscriptPath string
	Root           string // the physical tree the file is in
	SHA256         string
	BodySHA        string // a review shard's only: the hash of the text its marker binds; "" is written as no key
}

// ArtifactWrite is a row that records that an agent's own tool wrote a file.
type ArtifactWrite struct {
	TS              string
	Path            string
	AgentID         string
	Session         string
	Tool            string
	ToolUseID       string
	TranscriptPath  string // the session's, never by itself who wrote
	AgentTranscript bool
	Root            string
}

// ArtifactRow is one row that was read. Kind says which of Seal and Write holds it; a row of any other kind
// fills neither. Path, Root and the rest of what both kinds carry are methods.
type ArtifactRow struct {
	Line   int // from 1
	Kind   string
	Seal   ArtifactSeal
	Write  ArtifactWrite
	Fields map[string]json.RawMessage // every key, as written
}

// Path is the file the row is about.
func (r ArtifactRow) Path() string { return transcriptString(r.Fields["path"]) }

// Root is the tree that file is in; "" on a row written before rows carried it.
func (r ArtifactRow) Root() string { return transcriptString(r.Fields["root"]) }

// TS is when the row was written.
func (r ArtifactRow) TS() string { return transcriptString(r.Fields["ts"]) }

// AgentID is the agent that wrote; "" for the top-level session or a program.
func (r ArtifactRow) AgentID() string { return transcriptString(r.Fields["agent_id"]) }

// ArtifactAnswer is what reading the write ledger came to.
type ArtifactAnswer int

const (
	ArtifactUnreadable  ArtifactAnswer = iota // the file is there and could not be read
	ArtifactAbsent                            // there is no such file
	ArtifactUnparseable                       // at least one line is not a JSON object; the others are given
	ArtifactOK
)

func (a ArtifactAnswer) String() string {
	return [...]string{"unreadable", "absent", "unparseable", "ok"}[a]
}

// ArtifactParse reads the ledger's bytes: every row in file order, how many lines were not a JSON object, and
// ArtifactUnparseable when there was one.
func ArtifactParse(data []byte) (rows []ArtifactRow, skipped int, answer ArtifactAnswer) {
	transcriptEachLine(data, func(n int, raw []byte) {
		f, ok := transcriptObject(raw)
		if !ok {
			skipped++
			return
		}
		str := func(k string) string { return transcriptString(f[k]) }
		r := ArtifactRow{Line: n, Kind: str("kind"), Fields: f}
		switch r.Kind {
		case ArtifactKindSeal:
			r.Seal = ArtifactSeal{TS: str("ts"), Path: str("path"), Actor: str("actor"), AgentID: str("agent_id"),
				Session: str("session"), Tool: str("tool"), ToolUseID: str("tool_use_id"),
				TranscriptPath: str("transcript_path"), Root: str("root"), SHA256: str("sha256"),
				BodySHA: str("body_sha")}
		case ArtifactKindWrite:
			r.Write = ArtifactWrite{TS: str("ts"), Path: str("path"), AgentID: str("agent_id"),
				Session: str("session"), Tool: str("tool"), ToolUseID: str("tool_use_id"),
				TranscriptPath: str("transcript_path"), AgentTranscript: transcriptTrue(f["agent_transcript"]),
				Root: str("root")}
		}
		rows = append(rows, r)
	})
	if skipped > 0 {
		return rows, skipped, ArtifactUnparseable
	}
	return rows, 0, ArtifactOK
}

// ArtifactLatest is, for each path, the last row in file order of one kind. The kind is asked for because one
// write leaves a row of each. With a root, only rows of that tree and rows that name none count, so another
// worktree's file of the same path does not answer; root "" takes every tree.
func ArtifactLatest(rows []ArtifactRow, kind, root string) map[string]ArtifactRow {
	out := map[string]ArtifactRow{}
	for _, r := range rows {
		if p := r.Path(); r.Kind == kind && p != "" && (root == "" || r.Root() == "" || r.Root() == root) {
			out[p] = r
		}
	}
	return out
}

// ArtifactSealEncode is a seal row's line in the ledger, newline included.
func ArtifactSealEncode(s ArtifactSeal) []byte {
	var o spawnObject
	o.number("v", 1)
	o.text("kind", ArtifactKindSeal)
	o.text("ts", s.TS)
	o.text("path", s.Path)
	o.text("actor", s.Actor)
	o.text("agent_id", s.AgentID)
	o.text("session", s.Session)
	o.text("tool", s.Tool)
	o.text("tool_use_id", s.ToolUseID)
	o.text("transcript_path", s.TranscriptPath)
	o.text("root", s.Root)
	o.text("sha256", s.SHA256)
	if s.BodySHA != "" {
		o.text("body_sha", s.BodySHA)
	}
	return o.line()
}

// ArtifactWriteEncode is a write row's line in the ledger, newline included.
func ArtifactWriteEncode(r ArtifactWrite) []byte {
	var o spawnObject
	o.number("v", 1)
	o.text("kind", ArtifactKindWrite)
	o.text("ts", r.TS)
	o.text("path", r.Path)
	o.text("agent_id", r.AgentID)
	o.text("session", r.Session)
	o.text("tool", r.Tool)
	o.text("tool_use_id", r.ToolUseID)
	o.text("transcript_path", r.TranscriptPath)
	o.flag("agent_transcript", r.AgentTranscript)
	o.text("root", r.Root)
	return o.line()
}
