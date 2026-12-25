package seal

import (
	"fmt"
	"strings"

	"ai-dlc/internal/record"
)

// Recorded is what a record call did.
type Recorded struct {
	Status string // RecordAppended, RecordMoved or RecordNotRecorded
	Reason string // why no row was written; "" when one was
	Have   string // with RecordMoved: the sha256 on disk
}

func notRecorded(format string, a ...any) Recorded {
	return Recorded{Status: RecordNotRecorded, Reason: fmt.Sprintf(format, a...)}
}

// ToolWrite is a write a tool made, as the hook payload gives it.
type ToolWrite struct {
	Tool           string // Write, Edit or MultiEdit
	FilePath       string // as the payload spells it
	AgentID        string // "" for the top-level session
	Session        string
	ToolUseID      string
	TranscriptPath string
}

// recordArgs judges the program name and the hash a program row is asked for.
func recordArgs(program, sha string) error {
	if !programName.MatchString(program) {
		return fault(CauseUsage, "a program row takes the program's bare name (lower-case letters, digits, hyphens), not %q", program)
	}
	if !hexDigits.MatchString(sha) {
		return fault(CauseUsage, "a program row takes the sha256 of the bytes the program wrote, not %q", sha)
	}
	return nil
}

// programSeal is the row a program leaves for its own output.
func programSeal(path, root, program, sha, body string) record.ArtifactSeal {
	return record.ArtifactSeal{Path: path, Root: root, Actor: ProgramActor + program, SHA256: sha, BodySHA: body}
}

// toolSeal is the row a tool's write leaves.
func toolSeal(path, root string, t ToolWrite, sha, body string) record.ArtifactSeal {
	actor := ActorSession
	if t.AgentID != "" {
		actor = ActorAgent
	}
	return record.ArtifactSeal{Path: path, Root: root, Actor: actor, AgentID: t.AgentID, Session: t.Session, Tool: t.Tool,
		ToolUseID: t.ToolUseID, TranscriptPath: t.TranscriptPath, SHA256: sha, BodySHA: body}
}

func sealingTool(tool string) bool { return tool == "Write" || tool == "Edit" || tool == "MultiEdit" }

// toolRoot is the tree normPath gave, as a path to resolve. An empty one is the file system's root (the
// state directory stands directly under it), never the project; a relative one is taken against the
// project, as the tool's relative path is.
func toolRoot(rawRoot, project string) string {
	switch {
	case rawRoot == "":
		return "/"
	case strings.HasPrefix(rawRoot, "/"):
		return rawRoot
	}
	return project + "/" + rawRoot
}

// normPath places a tool's file path under a state directory, in the three spellings a payload uses, in
// this order: under the session's own state directory as the session spells it (so a directory below it
// that shares the name cannot move the cut); under any directory of that name, which is another tree's
// state directory and gives that tree as the root; or relative, starting at the name. rel starts at the
// name; rawRoot is the tree, not yet resolved.
func normPath(filePath, name, state string) (rel, rawRoot string, ok bool) {
	rawRoot = state
	if i := strings.LastIndex(state, "/"); i >= 0 {
		rawRoot = state[:i]
	}
	if rest, in := strings.CutPrefix(filePath, state+"/"); in {
		return name + "/" + rest, rawRoot, true
	}
	if i := strings.Index(filePath, "/"+name+"/"); i >= 0 {
		return name + "/" + filePath[i+len(name)+2:], filePath[:i], true
	}
	if strings.HasPrefix(filePath, name+"/") {
		return filePath, rawRoot, true
	}
	return "", "", false
}
