package seal

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// reviewPick finds a review shard's rows: the newest row for its path at its own worktree's root, and the
// last of those that a tool left. The root is matched exactly: a row that names no root is not this
// shard's, and neither is a row for the same path in another worktree.
func reviewPick(rows []record.ArtifactRow, rel, top string) (newest, tool record.ArtifactSeal, has, hasTool bool) {
	for _, r := range rows {
		if r.Seal.Path != rel || r.Seal.Root != top {
			continue
		}
		newest, has = r.Seal, true
		if toolActor(r.Seal.Actor) {
			tool, hasTool = r.Seal, true
		}
	}
	return newest, tool, has, hasTool
}

// reviewFacts is what the judgment of one review shard is made from.
type reviewFacts struct {
	File, Rel, Top, Ledger string
	Data                   []byte // the shard's bytes
	Have                   string // their sha256; "" when they could not be read
	Newest, Tool           record.ArtifactSeal
	Has, HasTool           bool
	Legacy                 bool
}

// reviewJudge decides a review shard. Outside legacy a shard with no row is refused: its marker promises a
// row, so a ledger that holds none (or does not exist) refuses and never acquits. Under legacy the whole
// file may match, or the row's body hash may match the file with its closing seat marker dropped; no other
// last line is ever dropped. In both, a shard whose last tool write was the top-level session's is refused.
func reviewJudge(engine string, f reviewFacts) (status, text string) {
	file := base.ShownName(f.File) // as printed; a remedy's command is given f.File
	if !f.Has {
		if f.Legacy {
			return ReviewNoRow, fmt.Sprintf("%s carries no content-seal row in %s (legacy marker: accepted without a seal comparison)", file, base.ShownName(f.Ledger))
		}
		return ReviewRefused, fmt.Sprintf("%s carries no content-seal row in %s (path %s, root %s). Either the shard was not written with Write or Edit by its seat: re-dispatch the reviewer for that shard. Or the content-seal recorder is not registered, or produced no row: check the PostToolUse registration for Write, Edit and MultiEdit, then re-dispatch the reviewer", file, base.ShownName(f.Ledger), base.ShownName(f.Rel), base.ShownName(f.Top))
	}
	match := f.Have != "" && f.Have == f.Newest.SHA256
	// A file that holds a NUL has no one last line (readMarker), so none of it is dropped.
	if !match && f.Legacy && f.Newest.BodySHA != "" && !holdsNUL(f.Data) && strings.HasPrefix(LastLine(f.Data), seatMarker) {
		match = BodyHash(f.Data, false) == f.Newest.BodySHA
	}
	if !match {
		return ReviewRefused, file + " " + changedText(f.Newest, f.Have) + "; " + remedy(engine, f.Newest.Actor, f.Rel, f.File)
	}
	if f.HasTool && f.Tool.Actor == ActorSession {
		return ReviewRefused, fmt.Sprintf("%s was last written by %s at %s, not by its reviewer; a lead Write or Edit re-seals the bytes but a review shard is the reviewer's own; %s",
			file, writer(f.Tool.Actor, f.Tool.AgentID, f.Tool.Tool), orWord(f.Tool.TS, "<no ts>"), remedy(engine, f.Tool.Actor, f.Rel, f.File))
	}
	return ReviewSound, fmt.Sprintf("%s matches its newest content-seal row (%s at %s)", file, writer(f.Newest.Actor, f.Newest.AgentID, f.Newest.Tool), orWord(f.Newest.TS, "<no ts>"))
}
