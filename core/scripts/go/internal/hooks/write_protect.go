package hooks

import (
	"errors"
	"io/fs"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// writeProtectLogName is the log of this check in the state directory. This check is its one writer; the
// retrospective reads it and moves it away.
const writeProtectLogName = "context-mode-protection-log.md"

// writeProtectLockWait is how long a call waits for another that is writing the log's header.
const writeProtectLockWait = 2 * time.Second

// writeProtect refuses a context-mode call that would consolidate a file which must be loaded verbatim, and
// one that runs or names the look reader, which prints such files. It runs in every project. The log's
// directory and header are there before the call is judged. A log that cannot be written changes no answer.
func writeProtect(w base.World, p Payload) Answer {
	writeProtectLog(w, "")
	tool := writeProtectTool(p.ToolName)
	if tool == "" {
		return Answer{}
	}
	set := record.ProtectedLoad(w)
	var held map[string][]string
	if tool == "ctx_batch" || tool == "ctx_batch_execute" {
		held = writeProtectHeld(w, set.Patterns)
	}
	c := writeProtectJudge(set, held, tool, p)
	at := w.Now().UTC().Format("2006-01-02T15:04:05Z")
	if !c.refused() {
		if len(c.Paths) > 0 {
			writeProtectLog(w, writeProtectAllowed(at, p.ToolName, p.SessionID, c))
		}
		return Answer{}
	}
	writeProtectLog(w, writeProtectDenied(at, p.ToolName, p.SessionID, c, set.BadFile))
	reason, context := writeProtectWords(c, set.BadFile)
	return Answer{Deny: reason, Context: writeContext(w, "ai-dlc-protect", evPre, context)}
}

// writeProtectHeld gives, for each word of the patterns that is itself a pattern of file names, the names it matches
// where the call was made, by the protected set's own rule; a name with a dot first, "." and ".." too, only for a
// word with one. A name that holds a line end stands for each of its lines. It is nil when the names there cannot be
// listed.
func writeProtectHeld(w base.World, patterns []string) map[string][]string {
	here, err := w.FS.ReadDir(w.Cwd)
	if err != nil {
		return nil
	}
	here = append([]string{".", ".."}, here...)
	held := map[string][]string{}
	roots, names := writeProtectWordsOf(patterns)
	for _, word := range append(roots, names...) {
		if writeProtectIsPattern(word) {
			one := record.ProtectedSet{Patterns: []string{word}}
			held[word] = nil
			for _, name := range here {
				if (name[0] != '.' || word[0] == '.') && one.Protected(name) {
					held[word] = append(held[word], writeProtectLines(name)...)
				}
			}
		}
	}
	return held
}

// writeProtectLog adds one entry to the log in one write; an empty entry only sees to the header. The header
// is written when the file is absent or empty, under a lock, so that of several calls one writes it. An entry
// is written without it when the lock cannot be had: the entry is the record.
func writeProtectLog(w base.World, entry string) {
	if w.FS.Mkdir(record.OutputDir(w), 0o755) != nil {
		return
	}
	path := record.OutputPath(w, writeProtectLogName)
	empty, usable := writeProtectLogState(w, path)
	if !usable {
		return
	}
	if empty {
		if unlock, err := w.Lock(base.LockSpec{Dir: path + ".lock", Wait: writeProtectLockWait}); err == nil {
			if empty, usable = writeProtectLogState(w, path); empty && usable {
				// The writes are one-shot and best effort: there is nobody to tell.
				_ = w.FS.Append(path, []byte(writeProtectHeader), 0o644)
			}
			unlock()
		}
	}
	if entry != "" {
		_ = w.FS.Append(path, []byte(entry), 0o644)
	}
}

// writeProtectLogState says whether the log is absent or empty, and whether it can be written at all: opening
// something that is not a plain file could wait for ever, and this check's overrun is a refusal.
func writeProtectLogState(w base.World, path string) (empty, usable bool) {
	info, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, true
	}
	return info.Size == 0, err == nil && info.IsRegular
}
