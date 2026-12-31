package record

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"ai-dlc/internal/base"
)

// The harness reads .claude/agents once, when the session's process starts, so a definition rendered again
// later is not the one a spawn of that session gets. A copy of the definitions is taken at the start and kept
// per session; a definition is credited with what it says only from that copy.

// agentDefSnapRoot is the directory, in the state directory, that holds one directory per session.
const agentDefSnapRoot = ".agent-definitions"

// AgentDefSnapMaxAge is how long a session's copy is kept after its directory last changed.
const AgentDefSnapMaxAge = 7 * 24 * time.Hour

// AgentDefSnapDir is the directory of one session's copy. ok is false, and dir empty, for a session id that is
// empty or holds anything but ASCII letters, digits, "_" and "-".
func AgentDefSnapDir(root, sessionID string) (dir string, ok bool) {
	if !agentDefSnapName(sessionID) {
		return "", false
	}
	return filepath.Join(root, OutputName, agentDefSnapRoot, sessionID), true
}

// AgentDefSnapRead is one role's definition as this session's process loaded it. found is false with a nil
// error for a session id that cannot be a name there, a session with no copy, and a copy with no file for the role
// under exactly that name. err: something is there and cannot be read, or is no plain file; the
// caller then credits nothing.
func AgentDefSnapRead(w base.World, sessionID, role string) (body []byte, found bool, err error) {
	dir, ok := AgentDefSnapDir(w.Root, sessionID)
	if !ok {
		return nil, false, nil
	}
	// The names are looked up in the listings: on a disk that opens a file by a name in other letters, asking
	// for the path would answer with another session's copy or another role's definition.
	path := filepath.Dir(dir)
	for _, name := range []string{sessionID, role + agentDefSnapSuffix} {
		names, err := w.FS.ReadDir(path)
		if base.NothingThere(err) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if !slices.Contains(names, name) {
			return nil, false, nil
		}
		path = filepath.Join(path, name)
	}
	body, err = agentDefSnapFile(w, path)
	if base.NothingThere(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return body, true, nil
}

// agentDefSnapFile reads a plain file, links followed. Anything else is an error and is not opened: a pipe
// would be waited on for ever.
func agentDefSnapFile(w base.World, path string) ([]byte, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("%s is not a plain file", base.ShownName(path))
	}
	return w.FS.ReadFile(path)
}

// AgentDefSnapWrite takes the session's copy: each definition in .claude/agents, with its mode. It first
// removes every session's copy older than AgentDefSnapMaxAge; a copy that cannot be removed is left and is no
// error. Inside the session's own directory it only adds and replaces: a definition deleted from
// .claude/agents since an earlier copy stays. The time of a definition is not kept.
//
// copied is how many definitions were copied. It is 0 with a nil error for a session id that cannot be a
// directory's name and for a project with no .claude/agents. A definition that could not be copied is named in
// err, and the others are still copied.
//
// The caller decides when: at a session's start and resume only. After a compaction or a clear the process
// still holds the definitions it started with, and a copy taken then would say otherwise.
func AgentDefSnapWrite(w base.World, sessionID string) (copied int, err error) {
	dir, ok := AgentDefSnapDir(w.Root, sessionID)
	if !ok {
		return 0, nil
	}
	from := filepath.Join(w.Root, ".claude", "agents")
	names, err := w.FS.ReadDir(from)
	if base.NothingThere(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	agentDefSnapPrune(w, filepath.Dir(dir))
	if err := w.FS.Mkdir(dir, 0o755); err != nil {
		return 0, err
	}
	var failed []error
	for _, name := range names {
		if !agentDefSnapSource(name) {
			continue
		}
		if err := agentDefSnapCopy(w, filepath.Join(from, name), filepath.Join(dir, name)); err != nil {
			failed = append(failed, fmt.Errorf("definition %s was not copied: %w", base.ShownName(name), err))
			continue
		}
		copied++
	}
	return copied, errors.Join(failed...)
}

func agentDefSnapCopy(w base.World, from, to string) error {
	body, err := agentDefSnapFile(w, from)
	if err != nil {
		return err
	}
	st, err := w.FS.Stat(from)
	if err != nil {
		return err
	}
	return w.FS.WriteFile(to, body, st.Mode)
}

// agentDefSnapPrune removes the sessions' copies that are past their age. Only a directory that stands in the
// root itself is one: a link is never followed, neither the root nor anything under it.
func agentDefSnapPrune(w base.World, root string) {
	if st, err := w.FS.Lstat(root); err != nil || !st.IsDir {
		return
	}
	names, err := w.FS.ReadDir(root)
	if err != nil {
		return
	}
	now := w.Now()
	for _, name := range names {
		p := filepath.Join(root, name)
		if st, err := w.FS.Lstat(p); err == nil && st.IsDir && agentDefSnapOld(st.ModTime, now) {
			agentDefSnapRemove(w, p)
		}
	}
}

// agentDefSnapRemove removes a directory and all that is under it; a link in it is removed, not what it leads
// to. What cannot be removed stays.
func agentDefSnapRemove(w base.World, dir string) {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return
	}
	for _, name := range names {
		p := filepath.Join(dir, name)
		if st, err := w.FS.Lstat(p); err == nil && st.IsDir {
			agentDefSnapRemove(w, p)
			continue
		}
		_ = w.FS.Remove(p)
	}
	_ = w.FS.Remove(dir)
}
