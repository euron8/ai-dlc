package round

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The readers of teammates' transcripts. transcript is always the lead's own transcript file, as
// record.TranscriptLocate answers it, and "" when it could not be found; no reader looks for it itself. None of
// them takes a lock, sleeps, writes a file, starts a command or prints.

// waitLiveJoin is what a wait knows about the dispatches it was told to follow.
type waitLiveJoin struct {
	Agents []string // every agent id a dispatch id gave
	Whole  bool     // every dispatch id gave one. Without it no agent is called finished, and none is live
	Repair bool     // the wait is for a serial repair record
	Paths  int      // how many paths the wait is for
}

// waitUnread is a file that is only watched and cannot be read. Nothing is said, ended or extended on what it
// might hold.
type waitUnread struct {
	Path string
	Err  error
}

// waitWatched reads a file that is only watched: its bytes and its last write in seconds. there is false for one
// that is not there; one that is there and cannot be read, or is no plain file, is an error.
func waitWatched(w base.World, path string) (data []byte, mtime int64, there bool, err error) {
	st, err := w.FS.Stat(path)
	if err == nil && !st.IsRegular {
		err = errors.New("it is no plain file")
	}
	if err == nil {
		data, err = w.FS.ReadFile(path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	return data, st.ModTime.Unix(), true, nil
}

// waitLiveScan is one look at every dispatched agent.
type waitLiveScan struct {
	Unread         []waitUnread
	Agents         []waitLiveAgent // in the order given, each id once
	SiblingRunning bool            // what waitLiveFinished takes: no agent of this join is to be called finished
}

// waitLiveScanRead reads each dispatched agent's transcript and the harness's notices in the lead's, and judges
// how each agent ended. An id that is not letters, digits, underscores and hyphens is left out. Where the lead's
// transcript cannot be read no agent's end is known.
func waitLiveScanRead(w base.World, transcript string, j waitLiveJoin, now int64, b waitLiveBounds) waitLiveScan {
	s := waitLiveScan{SiblingRunning: true}
	if transcript == "" {
		return s
	}
	var ids []string
	seen := map[string]bool{}
	for _, id := range j.Agents {
		if waitLiveIDOK(id) && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return s
	}
	var notices map[string]waitLiveNotice
	lead, _, _, leadErr := waitWatched(w, transcript)
	if leadErr != nil {
		s.Unread = append(s.Unread, waitUnread{transcript, leadErr})
	} else {
		notices = waitLiveNotices(lead, ids)
	}
	for _, id := range ids {
		a := waitLiveAgent{ID: id, Path: record.TranscriptSubagentPath(transcript, id), Notice: notices[id]}
		data, mtime, there, err := waitWatched(w, a.Path)
		if err != nil {
			s.Unread = append(s.Unread, waitUnread{a.Path, err})
		}
		if a.HasFile, a.Mtime = there, mtime; there {
			a.Text = waitLiveRead(data, b.StallGap)
		}
		a = waitLiveJudge(a, now, b)
		if err != nil || leadErr != nil {
			a.End = waitLiveEndUnread
		} else if a.End != waitLiveEndNone {
			if meta, err := record.TranscriptSubagentMeta(w, transcript, id); err == nil {
				a.Description = meta.Description
			}
		}
		s.Agents = append(s.Agents, a)
	}
	if j.Repair && j.Whole {
		s.SiblingRunning = waitLiveSiblingRunning(s.Agents, j.Agents)
	}
	return s
}

// waitLiveDispatchIn is the reading of the joined agent from a scan. It answers waitLiveNone unless the wait is
// for one path and every dispatch id it was given is one agent.
func waitLiveDispatchIn(s waitLiveScan, j waitLiveJoin, now int64, b waitLiveBounds) waitLiveDispatch {
	if !j.Whole || j.Paths != 1 || len(j.Agents) != 1 || len(s.Agents) != 1 {
		return waitLiveDispatch{Class: waitLiveNone}
	}
	return waitLiveDispatchOf(s.Agents[0], waitLiveFinished(s.Agents[0], false, s.SiblingRunning), now, b)
}

// waitLiveFiles reads every transcript a session's teammates left, in name order. ok is false when the session
// has no such directory. unread is the ones that cannot be read, or the directory itself.
func waitLiveFiles(w base.World, transcript string, b waitLiveBounds) (files []waitLiveFile, unread []waitUnread, ok bool) {
	if transcript == "" {
		return nil, nil, false
	}
	dir := record.TranscriptSubagentDir(transcript)
	names, err := w.FS.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, false
	}
	if err != nil {
		return nil, []waitUnread{{dir, err}}, false
	}
	for _, name := range names {
		if name[0] == '.' || !waitHasSuffix(name, ".jsonl") {
			continue
		}
		path := dir + "/" + name
		data, mtime, there, err := waitWatched(w, path)
		if err != nil {
			unread = append(unread, waitUnread{path, err})
		}
		if !there {
			continue
		}
		files = append(files, waitLiveFile{Name: name, First: waitLiveFirst(data), Text: waitLiveRead(data, b.StallGap), Mtime: mtime})
	}
	return files, unread, true
}

// waitLiveSessionRead is how long the session's teammates have been silent and which of them the model is not
// answering. scope is the joined agents when every dispatch id gave one, and empty for the whole session.
func waitLiveSessionRead(w base.World, transcript string, scope, hushed []string, now int64, b waitLiveBounds) waitLiveSession {
	files, unread, _ := waitLiveFiles(w, transcript, b)
	s := waitLiveSessionOf(files, scope, hushed, now, b)
	for _, u := range unread {
		in := len(scope) == 0 || u.Path == record.TranscriptSubagentDir(transcript)
		for _, id := range scope {
			in = in || u.Path == record.TranscriptSubagentPath(transcript, id)
		}
		if in {
			s.Unread = append(s.Unread, u)
		}
	}
	return s
}

// waitLiveSeatsRead is the seat of each target, which are review shards not delivered yet. ok is false when the
// session has no teammate transcripts: say waitLiveSeatsUnavailable. With one that cannot be read no seat is judged:
// it may be the seat's own.
func waitLiveSeatsRead(w base.World, transcript string, targets []string, now int64, b waitLiveBounds) (seats []waitLiveSeat, unread []waitUnread, ok bool) {
	files, unread, ok := waitLiveFiles(w, transcript, b)
	if !ok && len(unread) == 0 {
		return nil, nil, false
	}
	for _, t := range targets {
		if t == "" {
			continue
		}
		if len(unread) > 0 {
			seats = append(seats, waitLiveSeat{Target: t, Unread: true})
			continue
		}
		rel, abs := t, t
		if t[0] == '/' {
			if waitHasPrefix(t, w.Root+"/") {
				rel = t[len(w.Root)+1:]
			}
		} else {
			if waitHasPrefix(t, "./") {
				rel = t[2:]
			}
			abs = w.Root + "/" + rel
		}
		seats = append(seats, waitLiveSeatOf(files, t, rel, abs, now, b))
	}
	return seats, unread, true
}
