package hooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// writeSeal records the hash of the bytes a Write, Edit or MultiEdit left on disk, when the file is under
// seal. It prints nothing and never fails the call (a panic on the way is a write not recorded): a recorder that could
// stop a tool call would make writing a file depend on the recorder. It answers only when the write could not be
// recorded: then the feedback says so, with why, each time. It runs only in a project AI/DLC is installed into.
func writeSeal(w base.World, p Payload) (a Answer) {
	t := writeSealOf(p)
	defer func() {
		if r := recover(); r != nil {
			a = Answer{Feedback: writeSealUnrecorded(t.FilePath, fmt.Sprint(r))}
		}
	}()
	if !writeInstalled(w) {
		return Answer{}
	}
	w.Stdout, w.Stderr = io.Discard, io.Discard
	rec, err := seal.RecordTool(w, record.OutputDir(w), t)
	if err != nil || rec.Status == seal.RecordNotRecorded {
		err = writeSealMissed(w, t, rec, err)
	}
	if err != nil {
		return Answer{Feedback: writeSealUnrecorded(t.FilePath, err.Error())}
	}
	return Answer{}
}

// writeSealMissed is why a write that left no row should have left one; nil when there was nothing to record. The
// recorder gives one status for both, so the file decides, and never whether a second try goes well: a file that
// can be under seal and is there was missed. A file whose place cannot be told may be one.
func writeSealMissed(w base.World, t seal.ToolWrite, rec seal.Recorded, failed error) error {
	switch t.Tool {
	case "Write", "Edit", "MultiEdit":
	default:
		return nil
	}
	if t.FilePath == "" {
		return nil
	}
	at, asked, err := writeFileNamed(w, t.FilePath)
	if err != nil {
		return writeUnless(err)
	}
	state, review := writeSealShape(w, at)
	if asked != at { // under seal by either of its names
		s, r := writeSealShape(w, asked)
		state, review = state || s, review || r
	}
	if !state && !review {
		return nil
	}
	if st, err := w.FS.Stat(at); err != nil && base.NothingThere(err) || err == nil && !st.IsRegular {
		return nil // it is gone, or no tool wrote it
	}
	if failed != nil {
		return failed
	}
	if review && !state { // git says of which checkout it is a file, and there it is a shard or is not
		file := t.FilePath // as it was asked for: ReviewLocate reads the stored names beside those
		if !strings.HasPrefix(file, "/") {
			file = w.Root + "/" + file
		}
		// The recorder's answer from git is used when it is about this file in this spelling. git is asked again only
		// when the recorder did not ask it, or asked about another spelling: a relative path where the root is reached
		// through a link, and the feedback prints the spelling made here. An error handed on is no failure that is kept
		// (docs/go-unit-standards.md 3.6). Either git named no worktree and no .git stands above the file, whatever exit
		// git ended with, or what git named, or the path itself, does not place the file; the recorder has already
		// answered by that. A git that did not start or did not end, and one that failed where a .git stands above the
		// file, is RecordTool's own error, returned above.
		placed := rec.Placed
		if placed == nil || placed.File != file {
			loc, err := seal.ReviewLocate(w, file)
			placed = &seal.RecordedPlace{File: file, Place: loc, Err: err}
		}
		if placed.Err != nil {
			return placed.Err
		}
		if !seal.SealedReview(placed.Place.Rel) {
			return nil
		}
	}
	return errors.New(rec.Reason)
}

// writeSealShape says whether a resolved path has the form of a file under seal, by seal's own two sets: below a
// state directory, or in a checkout's review tree.
func writeSealShape(w base.World, at string) (state, review bool) {
	stored, asked, err := base.PhysicalPathAsked(w.FS, w.Root, record.OutputDir(w))
	rel, in := strings.CutPrefix(at, stored+"/")
	if !in {
		rel, in = strings.CutPrefix(at, asked+"/")
	}
	if err != nil || !in { // another tree's state directory: the first of that name
		_, rel, in = strings.Cut(at, "/"+record.OutputName+"/")
	}
	for i := range len(at) {
		review = review || at[i] == '/' && seal.SealedReview(at[i+1:])
	}
	return in && seal.Sealed(rel), review
}

// writeSealUnrecorded is the feedback for a write that could not be recorded, and why.
func writeSealUnrecorded(file, why string) string {
	return "AI/DLC content seal: this write of " + base.ShownName(file) + " was NOT recorded (" + writeWhy(why) + "). " +
		"A later check of a file under seal finds no row for the bytes that are on disk now. " +
		"The write itself stands. Report this to the lead; do not add a row by hand.\n"
}

// writeSealOf is the write as the payload gives it. Each field is read as text, so that an agent id of any
// kind still marks the row as an agent's.
func writeSealOf(p Payload) seal.ToolWrite {
	var top map[string]json.RawMessage
	_ = json.Unmarshal(p.Raw, &top)
	agent := writeText(top["agent_id"])
	if clean := writeShellValue(agent); clean != "" {
		agent = clean
	}
	return seal.ToolWrite{
		Tool:           writeText(top["tool_name"]),
		FilePath:       writeShellValue(writeString(p, "file_path")),
		AgentID:        agent,
		Session:        writeShellValue(writeText(top["session_id"])),
		ToolUseID:      writeShellValue(writeText(top["tool_use_id"])),
		TranscriptPath: writeShellValue(writeText(top["transcript_path"])),
	}
}
