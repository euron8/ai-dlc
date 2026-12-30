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
// directory and header are there before the call is judged. A log that cannot be written changes nothing of what
// is allowed or refused; an entry that was not written whole is told to the operator.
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
			return Answer{Message: writeProtectLog(w, writeProtectAllowed(at, p.ToolName, p.SessionID, c))}
		}
		return Answer{}
	}
	lost := writeProtectLog(w, writeProtectDenied(at, p.ToolName, p.SessionID, c, set.BadFile))
	reason, context := writeProtectWords(c, set.BadFile)
	return Answer{Deny: reason, Context: writeContext(w, "ai-dlc-protect", evPre, context), Message: lost}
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
// is written without it when the lock cannot be had: the entry is the record. It returns "" when the entry is
// empty or was written, else the sentence that tells the operator the entry was not written whole and why. A
// header that is not written is not told of by itself.
func writeProtectLog(w base.World, entry string) string {
	lost := func(err error) string {
		if entry == "" || err == nil {
			return ""
		}
		return "ai-dlc-protect: this call's entry was not written whole to the context-mode protection log: " + err.Error()
	}
	if err := w.FS.Mkdir(record.OutputDir(w), 0o755); err != nil {
		return lost(err)
	}
	path := record.OutputPath(w, writeProtectLogName)
	empty, err := writeProtectLogState(w, path)
	if err != nil {
		return lost(err)
	}
	if empty {
		if unlock, err := w.Lock(base.LockSpec{Dir: path + ".lock", Wait: writeProtectLockWait}); err == nil {
			if empty, err = writeProtectLogState(w, path); empty && err == nil {
				// One try. A log that takes nothing is told of when the entry is appended.
				_ = w.FS.Append(path, []byte(writeProtectHeader), 0o644)
			}
			unlock()
		}
	}
	if entry == "" {
		return ""
	}
	return lost(w.FS.Append(path, []byte(entry), 0o644))
}

// writeProtectLogState says whether the log is absent or empty, and gives the reason when it cannot be written at
// all: opening something that is not a plain file could wait for ever, and this check's overrun is a refusal.
func writeProtectLogState(w base.World, path string) (empty bool, err error) {
	info, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err == nil && !info.IsRegular {
		err = errors.New("the log is not a plain file")
	}
	return info.Size == 0, err
}
