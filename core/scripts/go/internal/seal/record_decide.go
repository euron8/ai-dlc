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
	// Placed is the place of the file of a tool's write that left no row, for a caller that needs it too; nil when the
	// recorder did not look for one, or when the call answers an error.
	Placed *RecordedPlace
}

// RecordedPlace is ReviewLocate's answer about one file: its place, or in Err why it has none. A git that did not start or
// did not end, or that failed where a .git stands above the file, gives no such answer: that is RecordTool's own error.
type RecordedPlace struct {
	File  string // the file as it was asked about: another spelling is another question
	Place ReviewPlace
	Err   error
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

// toolRoot is the tree normPath gave. An empty one is the file system's root: the state directory stands
// directly under it.
func toolRoot(root string) string {
	if root == "" {
		return "/"
	}
	return root
}

// normPath places a file under a state directory, both given with no link in them, in this order: under
// the session's own state directory (so a directory below it that shares the name cannot move the cut);
// or under any directory of that name, which is another tree's state directory and gives that tree as
// the root. rel starts at the name; root is the tree.
func normPath(filePath, name, state string) (rel, root string, ok bool) {
	root = state
	if i := strings.LastIndex(state, "/"); i >= 0 {
		root = state[:i]
	}
	if rest, in := strings.CutPrefix(filePath, state+"/"); in {
		return name + "/" + rest, root, true
	}
	if i := strings.Index(filePath, "/"+name+"/"); i >= 0 {
		return name + "/" + filePath[i+len(name)+2:], filePath[:i], true
	}
	return "", "", false
}
