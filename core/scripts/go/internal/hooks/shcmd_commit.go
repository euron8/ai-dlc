package hooks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

func init() { Attach("commit-inflight-guard", evPre, 1, shcmdCommitRow) }

// shcmdCommitGit bounds each question put to git, and shcmdCommitAsks how many places are asked about: a command
// line with more than that is judged as one into the lead tree.
const (
	shcmdCommitGit  = 10 * time.Second
	shcmdCommitAsks = 64
)

// shcmdCommitRow refuses a git commit into the lead tree while a teammate other than the caller is live. With no
// snapshot no pipeline is running, and an updater's session commits no wave's work: neither is judged.
func shcmdCommitRow(w base.World, p Payload) Answer {
	command, ok := shcmdCommand(p)
	if !ok {
		return Answer{}
	}
	calls := shcmdCommitCalls(command, func(name string) string {
		if name == "PWD" {
			return p.Cwd
		}
		return w.Env(name)
	})
	calls = append(calls, shcmdCommitPlain(command, w.Env("HOME"))...)
	if len(calls) > 0 && strings.ContainsAny(p.Cwd, "\n\x1f") {
		calls = append(calls, shcmdCommitCall{Places: []shcmdCommitPlace{{shcmdCommitLost}}}) // the script cuts such a directory in two
	}
	if len(calls) == 0 {
		return Answer{}
	}
	table, found, err := record.InflightRead(w)
	if err == nil && !found {
		return Answer{}
	}
	live := shcmdCommitLive{Table: table, Caller: p.AgentID}
	if err != nil {
		live.Unknown = fmt.Sprintf("the snapshot cannot be read (%v)", err)
	}
	if p.TranscriptPath != "" {
		// A transcript that cannot be read marks no session as the updater's.
		if facts, err := steer.SessionKind(w, p.TranscriptPath); err == nil && facts.Marker == steer.MarkerUpdater {
			return Answer{}
		}
	}
	hit, unread := shcmdCommitHits(w, p.Cwd, calls)
	if !hit {
		return Answer{}
	}
	live.Unread = unread
	note := shcmdCommitReadLive(w, p, &live)
	if rows, _ := shcmdCommitOthers(live); len(rows) == 0 && table.AnyInFlight() {
		// The caller's own row may be all there is: the table is read once more without it.
		text, err := w.FS.ReadFile(record.InflightSnapshotPath(w))
		if err != nil || record.InflightParse(shcmdCommitNotOwn(text, live)).AnyInFlight() {
			live.Unknown = strings.TrimPrefix(live.Unknown+"; a row of the In-Flight table reads as in flight in some locales and not in others", "; ")
		}
	}
	reason := shcmdCommitReason(live)
	if reason == "" && note != "" {
		fmt.Fprintf(w.Stderr, "%s: %s; judged from the In-Flight table and the dispatches that were read\n", shcmdCommitName, base.ShownName(note))
	}
	return Answer{Deny: reason}
}

// shcmdCommitReadLive fills in who is live and who is calling. note names what was not there to read.
func shcmdCommitReadLive(w base.World, p Payload, live *shcmdCommitLive) (note string) {
	if p.AgentID != "" && p.TranscriptPath != "" {
		if meta, err := record.TranscriptSubagentMeta(w, p.TranscriptPath, p.AgentID); err == nil {
			live.CallerID = meta.ToolUseID
		}
	}
	set, err := record.InflightLive(w, p.TranscriptPath)
	live.Open = set.IDs
	unknown := func(why string) {
		live.Unknown = strings.TrimPrefix(live.Unknown+"; "+why, "; ")
	}
	switch {
	case err != nil:
		unknown(err.Error())
	case set.Answer != record.InflightLiveUnknown:
	case shcmdCommitNoFile(w, p.TranscriptPath):
		note = "there is no session transcript to read"
	case set.SkippedSpawn+set.SkippedMeta > 0:
		unknown(fmt.Sprintf("%d damaged line(s) in %s and %d damaged meta file(s) in %s", set.SkippedSpawn, base.ShownName(record.SpawnLedgerPath(w)),
			set.SkippedMeta, base.ShownName(record.TranscriptSubagentDir(p.TranscriptPath))))
	default:
		note = "not there: " + strings.Join(set.Missing, ", ")
	}
	if len(live.Open) > 0 {
		// Both only name a teammate that is already counted: one that cannot be read leaves its id alone.
		if spawns, err := record.SpawnRead(w); err == nil {
			live.Spawns = spawns.Rows
		}
		live.Metas, _, _ = record.TranscriptSubagents(w, p.TranscriptPath)
	}
	return note
}

func shcmdCommitNoFile(w base.World, path string) bool {
	if path == "" {
		return true
	}
	_, err := w.FS.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// shcmdNotAbsent is err, or nil when it says that nothing is there: no such name, one longer
// than any name can be, or a plain file on the way to it.
func shcmdNotAbsent(err error) error {
	if err == nil || errors.Is(err, fs.ErrNotExist) ||
		strings.HasSuffix(err.Error(), "not a directory") || strings.HasSuffix(err.Error(), "file name too long") {
		return nil
	}
	return err
}

// shcmdCommitHits says whether any of the commits may write into the lead tree: the working tree the project's
// root stands in. unread says that the first one found so is text that was not read.
func shcmdCommitHits(w base.World, cwd string, calls []shcmdCommitCall) (hit, unread bool) {
	asks := 0                   // places asked about: one that git answered before counts too
	tops := map[string]string{} // the working tree of a directory, by the name git was given; nothing here writes
	top := func(dir string) (tree string, known bool, err error) {
		asks++
		if tree, known = tops[dir]; known {
			return tree, true, nil
		}
		out := w.Run(base.Cmd{Dir: dir, Argv: []string{"git", "rev-parse", "--show-toplevel"}, Env: []string{"LC_ALL=C"}, Unset: shcmdGitUnset, Timeout: shcmdCommitGit})
		if out.Err != nil {
			return "", false, out.Err
		}
		if said := string(out.Stderr); out.Exit != 0 && !strings.Contains(said, "not a git repository (or any") && !strings.Contains(said, "must be run in a work tree") {
			return "", false, fmt.Errorf("git in %s: exit %d", dir, out.Exit)
		}
		tree = strings.TrimRight(string(out.Stdout), "\n")
		if known = out.Exit == 0 && tree != ""; known {
			tops[dir] = tree
		}
		return tree, known, nil
	}
	lead, known, err := top(w.Root)
	if err == nil && !known {
		return false, false // the project stands in no working tree
	}
	if err != nil {
		return true, calls[0].Unread
	}
	// place is the tree of a directory named from the caller's: known is false when it is not there or stands in no tree.
	// An error is a name the system will not resolve, or git giving no answer.
	place := func(p shcmdCommitPlace) (tree string, known bool, err error) {
		at := ""
		if strings.HasPrefix(cwd, "/") {
			at = cwd
		}
		for _, d := range p {
			if at == "" && !strings.HasPrefix(d, "/") {
				return "", false, nil
			}
			if d == "" {
				continue
			}
			if at, err = base.PhysicalPath(w.FS, at, d); err != nil {
				return "", false, shcmdNotAbsent(err)
			}
		}
		if at == "" {
			return "", false, nil
		}
		if st, err := w.FS.Stat(at); err != nil || !st.IsDir {
			return "", false, shcmdNotAbsent(err)
		}
		return top(at)
	}
	isLead := func(tree string) bool {
		same, err := w.FS.SameFile(tree, lead)
		return err != nil || same
	}
	judged := map[string]bool{}
	judge := func(p shcmdCommitPlace) bool {
		key := p.key()
		if v, done := judged[key]; done {
			return v
		}
		v := asks > shcmdCommitAsks
		if !v {
			tree, known, err := place(p)
			if !known && err == nil {
				tree, known, err = place(nil) // a place that does not resolve is judged as the caller's tree, else as the lead's
			}
			v = err != nil || !known || isLead(tree)
		}
		judged[key] = v
		return v
	}
	// A commit in text that was not read, or with a place a bound left out, stands nowhere the guard knows: it
	// may write into the lead tree.
	for _, c := range calls {
		if c.Unread {
			return true, true
		}
		for _, p := range c.Places {
			for _, d := range p {
				if d == shcmdCommitLost {
					return true, false
				}
			}
		}
	}
	for _, c := range calls {
		for _, p := range c.Places {
			if judge(p) {
				return true, c.Unread
			}
		}
	}
	return false, false
}
