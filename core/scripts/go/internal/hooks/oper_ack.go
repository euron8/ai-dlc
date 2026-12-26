package hooks

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

const operAckCheck = "acknowledge"

func init() { Attach(operAckCheck, evPre, 1, OperAcknowledge) }

// operAckLockWait is the least time left for a step that may wait ten seconds for another writer.
const operAckLockWait = 12 * time.Second

// OperAcknowledge judges a call that moves the pipeline on: a dispatch, a skill, a task or a write. It refuses a
// write by a pipeline session that never read the router, a dispatch past a stopped adversarial series, and, while
// the pipeline is paused, everything that would advance it. It answers on every path; only the decision's own
// refusals refuse.
func OperAcknowledge(w base.World, p Payload) Answer {
	f := operAckFactsOf(p)
	f.Planning = operConvergePlanning(w)
	v := operAckDecide(f)
	for v.Need != 0 {
		operAckGather(w, p, &f, v.Need)
		f.Known |= v.Need
		v = operAckDecide(f)
	}
	ans := Answer{Deny: v.Deny}
	if v.Context != "" {
		ans.Context = operAckWrap(w, p, v.Context)
	}
	operAckLogs(w, p, v.Logs)
	return ans
}

// operAckGather reads the one fact the decision asked for.
func operAckGather(w base.World, p Payload, f *operAckFacts, need operAckNeed) {
	switch need {
	case operAckNeedSnapshot:
		// Only a snapshot that is known not to be there says that no pipeline runs.
		st, err := w.FS.Stat(record.SnapshotPath(w))
		f.Snapshot = err == nil && st.IsRegular || err != nil && !base.NothingThere(err)
	case operAckNeedSession:
		f.Session = operSessionRead(w, p.TranscriptPath)
	case operAckNeedConverge:
		f.Converge = operConvergeRun(w, p, f.Session)
	case operAckNeedPause:
		at, paused, err := record.OperPauseLatest(w)
		f.Paused, f.PausedAt, f.PauseTimed = paused || err != nil, at, err == nil
	case operAckNeedPaths:
		for _, path := range f.Input.Paths {
			f.Paths = append(f.Paths, operAckResolve(w, p, path))
		}
	case operAckNeedStart:
		f.Started, f.StartKnown = operAckStart(w, p)
	case operAckNeedShadow:
		f.Shadowed = operAckShadowed(w)
	}
}

// operAckResolve says where a write would land. A relative path starts where the call was made.
func operAckResolve(w base.World, p Payload, path string) operAckPath {
	out := operAckPath{Text: path}
	cwd := w.Cwd
	if strings.HasPrefix(p.Cwd, "/") {
		cwd = p.Cwd
	}
	home, homeAsked, err := base.PhysicalPathAsked(w.FS, w.Cwd, record.OutputDir(w))
	if err != nil {
		return out
	}
	head, last := "", path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		head, last = path[:i+1], path[i+1:]
	}
	if last == "." || last == ".." {
		return out
	}
	held, asked, ok := operAckDir(w, cwd, head)
	if !ok {
		return out
	}
	held, asked = held+"/"+last, asked+"/"+last
	switch whole, err := base.PhysicalPath(w.FS, cwd, path); {
	case err == nil:
		held = whole
	case !base.NothingThere(err):
		return out
	default:
		// a link to a file that is not there yet: the write would make the file it leads to
		full := path
		if !strings.HasPrefix(full, "/") {
			full = cwd + "/" + full
		}
		if st, err := w.FS.Lstat(full); err == nil && st.IsLink {
			return out
		}
	}
	out.Resolved = true
	out.Held, out.Asked = operAckUnder(home, held), operAckUnder(homeAsked, asked)
	return out
}

// operAckDir resolves the directory of a write, with the directories that are not there yet kept as named.
func operAckDir(w base.World, cwd, dir string) (held, asked string, ok bool) {
	if dir == "" {
		dir = "."
	}
	kept := ""
	for {
		h, a, err := base.PhysicalPathAsked(w.FS, cwd, dir)
		if err == nil {
			return strings.TrimSuffix(h, "/") + kept, strings.TrimSuffix(a, "/") + kept, true
		}
		if !base.NothingThere(err) {
			return "", "", false
		}
		dir = strings.TrimRight(dir, "/")
		at := strings.LastIndexByte(dir, '/')
		name := dir[at+1:]
		if name == "" || name == "." || name == ".." {
			return "", "", false
		}
		kept = "/" + name + kept
		if dir = dir[:at+1]; dir == "" {
			dir = "."
		}
	}
}

// operAckStart is when the teammate that makes the call was started: the time on its transcript's first line.
func operAckStart(w base.World, p Payload) (time.Time, bool) {
	if p.TranscriptPath == "" || strings.ContainsAny(p.AgentID, "/\x00") {
		return time.Time{}, false
	}
	path := record.TranscriptSubagentPath(p.TranscriptPath, p.AgentID)
	if st, err := w.FS.Stat(path); err != nil || !st.IsRegular {
		return time.Time{}, false
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return time.Time{}, false
	}
	return operAckStartOf(data)
}

// operAckShadowed says whether an agent definition in the project or in the home directory may stand in the
// built-in's place. A directory or a definition that cannot be read may.
func operAckShadowed(w base.World) bool {
	homes := []string{w.Root}
	if h := w.Env("HOME"); h != "" {
		homes = append(homes, h)
	}
	for _, h := range homes {
		dir := h + "/.claude/agents"
		names, err := w.FS.ReadDir(dir)
		if base.NothingThere(err) {
			continue
		}
		if err != nil {
			return true
		}
		for _, n := range names {
			if !strings.HasSuffix(base.LowerASCII(n), ".md") {
				continue
			}
			st, err := w.FS.Stat(dir + "/" + n)
			if base.NothingThere(err) || err == nil && st.IsDir {
				continue
			}
			if err != nil || !st.IsRegular {
				return true
			}
			data, err := w.FS.ReadFile(dir + "/" + n)
			if err != nil || operAckNamesExplore(string(data)) {
				return true
			}
		}
	}
	return false
}

// operAckMayWait: enough time is left for a step that may wait for another writer.
func operAckMayWait(w base.World, p Payload) bool {
	return p.Deadline.IsZero() || p.Deadline.Sub(w.Now()) >= operAckLockWait
}

// operAckWrap puts the provenance marker on the context. With little time left it waits for no other writer; the
// marker is whole either way.
func operAckWrap(w base.World, p Payload, body string) string {
	if !operAckMayWait(w, p) {
		w.Lock = func(base.LockSpec) (func(), error) { return nil, errors.New("no time left to wait") }
	}
	text, _ := record.ProvenanceWrap(w, "ai-dlc-"+operAckCheck, evPre, body)
	return text
}

// operAckLogs writes the rows of an answer that is already decided. A row that cannot be written, or that there is
// no time for, changes nothing in it; standard error says so.
func operAckLogs(w base.World, p Payload, logs []operAckLog) {
	for _, l := range logs {
		if !operAckMayWait(w, p) {
			if _, err := w.FS.Stat(record.HandoffLogPath(w)); err != nil {
				fmt.Fprintf(w.Stderr, "%s: no time left to start the flow log; its %s row is not written\n", operAckCheck, l.Kind)
				continue
			}
		}
		var err error
		if l.Once != "" {
			_, err = record.OperUnadjAppend(w, p.SessionID, l.Once, l.Body)
		} else {
			entry := "## " + w.Now().UTC().Format("2006-01-02T15:04:05Z") + " -- " + l.Kind + "\n- Session: " + record.OperOneLine(p.SessionID) + "\n"
			for _, b := range l.Body {
				entry += record.OperOneLine(b) + "\n"
			}
			err = record.HandoffLogAppend(w, entry+"\n")
		}
		if err != nil {
			fmt.Fprintf(w.Stderr, "%s: the flow log's %s row is not written: %v\n", operAckCheck, l.Kind, err)
		}
	}
}
