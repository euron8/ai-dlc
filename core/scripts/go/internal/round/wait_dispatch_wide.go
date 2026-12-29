package round

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// waitDispatchDirEnv is the variable that names the directory of the session's teammates outright.
const waitDispatchDirEnv = "AI_DLC_TEAMMATE_DIR"

// waitDispatchThere is what stands at a path. An error is a path that could not be looked at.
func waitDispatchThere(w base.World, path string) (info base.Info, there bool, err error) {
	info, err = w.FS.Stat(path)
	if err != nil && base.NothingThere(err) {
		return info, false, nil
	}
	return info, err == nil, err
}

// waitDispatchListed says whether a directory lists something at a path, a link to nothing too: the shell takes such a
// link for a session's directory of teammates, though not for its transcript. An error is a path that could not be looked at.
func waitDispatchListed(w base.World, path string) (bool, error) {
	_, there, err := waitDispatchThere(w, path)
	if there || err != nil {
		return there, err
	}
	_, err = w.FS.Lstat(path)
	if err != nil && base.NothingThere(err) {
		return false, nil
	}
	return err == nil, err
}

// places are the directories that may hold the session's teammates: the one the variable names, or else one for each
// directory of transcripts, whatever project it is named for, that holds something of this session. A directory that
// cannot be looked into is passed over, and named in r.passed, only beside exactly one place that is found, and never
// when the session's transcript or its own directory is seen in it.
func (r *waitDispatchReader) places() ([]string, error) {
	if dir := r.w.Env(waitDispatchDirEnv); dir != "" {
		return []string{dir}, nil
	}
	session := r.w.Env(waitDispatchSessionEnv)
	if session == "" {
		return nil, nil
	}
	if !waitDispatchSpellable(session) || session[0] == '.' {
		return nil, errors.New("nothing is looked up for the session id " + strconv.Quote(session))
	}
	top := record.TranscriptProjectsDir(r.w)
	names, err := r.w.FS.ReadDir(top)
	if err != nil {
		if base.NothingThere(err) {
			return nil, nil
		}
		return nil, err
	}
	var dirs, shut []string
	var shutErr error
	for _, n := range names {
		if n[0] == '.' {
			continue
		}
		own := top + "/" + n + "/" + session
		dir := own + "/subagents"
		held, err := waitDispatchListed(r.w, dir)
		if err == nil && !held {
			held, err = waitDispatchListed(r.w, waitDispatchTeammateDirLead(dir))
		}
		if err != nil {
			for _, sign := range []string{own, own + ".jsonl"} {
				if seen, _ := waitDispatchListed(r.w, sign); seen {
					return nil, err
				}
			}
			shut, shutErr = append(shut, base.ShownName(top+"/"+n)), err
		} else if held {
			dirs = append(dirs, dir)
		}
	}
	if shutErr != nil {
		if len(dirs) != 1 {
			return nil, shutErr
		}
		r.passed = "could not be looked into for this session: " + strings.Join(shut, ", ")
	}
	return dirs, nil
}

// wideLedger reads an id that the ledger's bytes answer alone, wherever the session's teammates are. ok is false for
// an agent id and for a dispatch without a row.
func (r *waitDispatchReader) wideLedger(id string) (a waitDispatchWide, ok bool) {
	use, bad := id, ""
	if kind, _ := waitDispatchClassify(id); kind != waitDispatchToolUse {
		if strings.IndexByte(id, '@') < 0 {
			return a, false
		}
		if use, bad = waitDispatchWideName(r.ledger, id); use == "" {
			return a, true
		}
	}
	ts, odd, n := waitDispatchWideRow(r.ledger, use)
	if bad == "" {
		bad = odd
	}
	return waitDispatchWide{TS: ts, Bad: bad}, n > 0
}

// wide reads an id by the bytes of the records, with the session's teammates in dir. An error is a record that could
// not be read; nothing is then known.
func (r *waitDispatchReader) wide(dir, id string) (waitDispatchWide, error) {
	stop := func(s *waitDispatchStop) (waitDispatchWide, error) { return waitDispatchWide{Stop: s}, nil }
	kind, _ := waitDispatchClassify(id)
	use, bad := id, ""
	switch {
	case kind == waitDispatchToolUse:
	case strings.IndexByte(id, '@') >= 0:
		use, bad = waitDispatchWideName(r.ledger, id)
	default:
		path := dir + "/" + waitDispatchMetaHead + id + waitDispatchMetaTail
		info, there, err := waitDispatchThere(r.w, path)
		if err != nil {
			return waitDispatchWide{}, err
		}
		if !there || !info.IsRegular {
			return stop(waitDispatchNoAgent())
		}
		data, err := waitDispatchRead(r.w, path)
		if err != nil {
			return waitDispatchWide{}, err
		}
		if use = waitDispatchMetaValue(data); use == "" {
			return stop(waitDispatchNoUse(data))
		}
		if waitDispatchMetaToolUse(data) != use {
			bad = "its meta file"
		}
	}
	ts, odd, n := waitDispatchWideRow(r.ledger, use)
	if n == 0 {
		var err error
		if ts, odd, err = r.wideRoleless(dir, use); err != nil {
			return waitDispatchWide{}, err
		}
	}
	if ts == "" {
		return stop(waitDispatchCount(nil, n, "the tool-use id "+strconv.Quote(use)))
	}
	if bad == "" {
		bad = odd
	}
	return waitDispatchWide{TS: ts, Bad: bad}, nil
}

// wideRoleless is the time of a dispatch without a row that started a teammate in dir; "" when nothing tells it. Beside
// a meta file that is no text, nothing is known of a dispatch that the lead's transcript names, that the damaged file
// itself names, or whose transcript cannot be read; one that a readable transcript does not name was not made here.
func (r *waitDispatchReader) wideRoleless(dir, use string) (ts, bad string, err error) {
	names, err := r.w.FS.ReadDir(dir)
	if err != nil {
		if base.NothingThere(err) {
			return "", "", nil
		}
		return "", "", err
	}
	started, whole := false, false
	var damaged error
	for _, name := range names {
		if !waitHasPrefix(name, waitDispatchMetaHead) || !waitHasSuffix(name, waitDispatchMetaTail) {
			continue
		}
		meta, err := waitBeatBytesOf(r.w, dir+"/"+name)
		if err != nil {
			return "", "", err
		}
		if bytes.IndexByte(meta.data, 0) >= 0 {
			damaged = fmt.Errorf("%s holds %w", base.ShownName(name), errWaitDispatchNUL)
			if waitDispatchNames(meta.data, use) {
				return "", "", damaged
			}
			continue
		}
		if bytes.Contains(meta.data, waitDispatchPair("toolUseId", use)) {
			started, whole = true, whole || waitDispatchIsMeta(name) && waitDispatchMetaToolUse(meta.data) == use
		}
	}
	path := waitDispatchTeammateDirLead(dir)
	if damaged != nil {
		if lead, err := waitDispatchRead(r.w, path); err != nil || waitDispatchNames(lead, use) {
			return "", "", damaged
		}
		return "", "", nil
	}
	info, there, err := waitDispatchThere(r.w, path)
	if err != nil || !started || !there || !info.IsRegular {
		return "", "", err
	}
	_, _, n := waitDispatchLedgerRow(r.ledger, "tool_use_id", use)
	alone := whole && n == 0 // the lead's transcript is the only record of the dispatch that can be damaged
	lead, err := waitDispatchRead(r.w, path)
	if err != nil {
		if alone && errors.Is(err, errWaitDispatchNUL) {
			if raw, rawErr := r.w.FS.ReadFile(path); rawErr == nil {
				r.damaged = waitDispatchDamagedLead(raw, use)
			}
		}
		return "", "", errors.New(err.Error()) // a NUL byte in it is no damage to a meta file
	}
	ts, bad = waitDispatchWideLead(lead, use)
	if alone && bad == waitDispatchBadLead {
		r.damaged = waitDispatchDamagedLead(lead, use)
	}
	if ts != "" && bad == "" && n > 0 {
		bad = "a ledger line that names it"
	}
	if ts != "" && bad == "" && !whole {
		bad = "its teammate's meta file"
	}
	return ts, bad, nil
}

// ask resolves one id for a caller that wants its time and nothing more: the reading a wait goes by first, then the
// one by the records' bytes. A time that rests on the session's teammates is given only where the one place they are
// looked for in gives the same.
func (r *waitDispatchReader) ask(id string) (ts string, epoch int64, stop *waitDispatchStop) {
	row, stop := r.time(id)
	if stop == nil && row.Agent == "" && row.Row != nil {
		return row.TS, row.Epoch, nil // the ledger alone told it
	}
	if !waitDispatchSpellable(id) || !r.ledgerDone && r.readLedger() != nil {
		return "", 0, stop
	}
	var dirs []string
	var wide []waitDispatchWide
	var err error
	if a, ok := r.wideLedger(id); ok {
		wide = append(wide, a)
	} else {
		dirs, err = r.places()
	}
	for _, dir := range dirs {
		a, wrong := r.wide(dir, id)
		if wrong != nil {
			err = wrong
			continue
		}
		wide = append(wide, a)
	}
	if stop == nil || len(dirs) != 1 {
		r.damaged = waitDispatchDamaged{}
	}
	if stop == nil {
		for _, a := range wide {
			if a.TS != "" && a.TS != row.TS {
				return "", 0, waitDispatchStopAt(WaitDispatchCauseManyTimes, false,
					"two directories of teammates give it two times, "+row.TS+" and "+base.ShownName(a.TS),
					"Pass the tool-use id of the dispatch.")
			}
		}
		if err == nil && len(wide) == 1 && wide[0].TS != "" {
			return row.TS, row.Epoch, nil
		}
		why := "the one directory of teammates that is asked does not give it"
		if err != nil {
			why = "this session's teammates cannot be read: " + err.Error()
		} else if len(wide) != 1 {
			why = waitDispatchManyPlaces(len(wide))
		}
		return "", 0, waitDispatchStopAt(WaitDispatchCauseTranscript, true, why, "Pass the tool-use id of the dispatch.")
	}
	if err != nil {
		if waitDispatchIsAbsent(stop.Cause) || stop.Cause == WaitDispatchCauseTranscript {
			cause := WaitDispatchCauseTranscript
			if errors.Is(err, errWaitDispatchNUL) {
				cause = WaitDispatchCauseMetaFile
			}
			stop = waitDispatchStopAt(cause, true, "this session's teammates cannot be read: "+err.Error(), stop.Remedy)
		}
		return "", 0, stop
	}
	if ts, stop = waitDispatchSettle(stop, wide); stop != nil {
		return "", 0, stop
	}
	epoch, _ = waitDispatchStamp(ts)
	return ts, epoch, nil
}
