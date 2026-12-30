package hooks

import (
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() { Attach("postcompact", evPostC, 1, lifePostRow) }

// lifePostRow logs a compaction of the lead and tells the operator whether the recovery block reached the
// session. It reads the recovery's marker and never removes it: the recover gate arms on it next.
func lifePostRow(w base.World, p Payload) Answer {
	if p.AgentID != "" {
		return Answer{}
	}
	snapshot := record.SnapshotPath(w)
	if st, err := w.FS.Stat(snapshot); base.NothingThere(err) || err == nil && st.IsDir {
		return Answer{}
	}
	if lifeUpdater(w, p.TranscriptPath) {
		return Answer{}
	}
	trigger := p.Trigger
	if trigger == "" {
		trigger = "unknown"
	}
	recovery, size, trouble := lifePostNo, "", ""
	if data, err := w.FS.ReadFile(lifeMarkerPath(w)); err == nil {
		recovery, size = lifePostRecovery(lifeMarkerParse(data), p.SessionID)
	} else if !base.NothingThere(err) {
		trouble = "\nAI/DLC: the recovery's marker could not be read: " + err.Error()
	}
	if err := record.StatefileCompactionAppend(w, record.StatefileCompaction{
		At: record.StatefileStampTime(w.Now()), Trigger: trigger, Recovery: recovery, InjectedBytes: size,
		SummaryBytes: strconv.Itoa(len(p.CompactSummary)), Branch: lifePostBranch(w),
	}); err != nil {
		trouble += "\nAI/DLC: this compaction could not be logged: " + err.Error()
	}
	return Answer{Message: lifePostText(trigger, recovery, size, lifeRecoverFromRoot(w, snapshot)) + trouble}
}

func lifePostBranch(w base.World) string {
	out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "branch", "--show-current"}, Unset: shcmdGitUnset, Timeout: 10 * time.Second})
	if out.Err != nil || out.Exit != 0 {
		// True of a git that failed and of a project in no repository alike: the field holds a branch's name, and nothing
		// here is decided on it.
		return "(unknown)"
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}
