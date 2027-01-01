package record

import (
	"path/filepath"
	"strconv"
	"time"

	"ai-dlc/internal/base"
)

// The two verbs of the pipeline snapshot. Hooks recognise a snapshot command by these names.
const (
	SnapshotUpdateVerb = "snapshot update"
	SnapshotRotateVerb = "snapshot rotate"
)

// The snapshot's seven sections, by heading text.
const (
	SnapshotSectionPosition  = "Pipeline Position"
	SnapshotSectionSprint    = "Sprint Context"
	SnapshotSectionActivity  = "Recent Activity"
	SnapshotSectionOpenItems = "Open Items"
	SnapshotSectionLocked    = "Locked Decisions"
	SnapshotSectionInflight  = InflightSection
	SnapshotSectionReminders = "Context Reminders"
)

// SnapshotSections returns the seven section names in the order a new snapshot carries them.
func SnapshotSections() []string {
	return []string{
		SnapshotSectionPosition, SnapshotSectionSprint, SnapshotSectionActivity, SnapshotSectionOpenItems,
		SnapshotSectionLocked, SnapshotSectionInflight, SnapshotSectionReminders,
	}
}

// The three words an In-Flight row's status cell may hold.
const (
	SnapshotStatusInFlight  = InflightToken
	SnapshotStatusDelivered = "delivered-reachable"
	SnapshotStatusStopped   = "stopped"
)

// SnapshotStatusOK says whether a word is one of the three status words.
func SnapshotStatusOK(word string) bool {
	return word == SnapshotStatusInFlight || word == SnapshotStatusDelivered || word == SnapshotStatusStopped
}

// The one word a refusal carries in Result.Values under SnapshotRefusedKey. Callers decide on the word.
const (
	SnapshotRefusedKey          = "refused"
	SnapshotRefusedRowExists    = "row-exists"
	SnapshotRefusedBudget       = "budget"
	SnapshotRefusedStamp        = "stamp"
	SnapshotRefusedConservation = "conservation"
	SnapshotRefusedLock         = "lock"
)

// SnapshotUnrecordedKey is in Result.Values, with exit 0, when the snapshot was written and something beside it was not
// done: the lines that say what the write did not do (a step change that got no row, a conservation check that could not
// judge, with that check's own reason). A caller that drops what the call printed prints this.
const SnapshotUnrecordedKey = "unrecorded"

// SnapshotConservationMinBytes is the length, in bytes after trimming space, tab and carriage return, from
// which a line counts for the conservation rule. The rule's own unit reads it from here.
const SnapshotConservationMinBytes = 20

// The state files, by name inside the state directory.
const (
	SnapshotName        = inflightSnapshotName
	SnapshotHistoryName = "pipeline-snapshot-history.md"
	SnapshotArchiveRel  = "pipeline-history/pipeline-snapshot-archive.md"
	snapshotLockName    = "." + SnapshotName + ".lock"
	// SnapshotLockTenthsEnv names the variable that sets how long a writer waits for the lock, in tenths of
	// a second.
	SnapshotLockTenthsEnv = "AI_DLC_SNAPSHOT_LOCK_TENTHS"
	snapshotLockTenths    = 100
)

// SnapshotPath is the project's snapshot.
func SnapshotPath(w base.World) string { return OutputPath(w, SnapshotName) }

// SnapshotHistoryPath is the history the snapshot's writer moves old entries to.
func SnapshotHistoryPath(w base.World) string { return OutputPath(w, SnapshotHistoryName) }

// SnapshotArchivePath is the archive the rotation moves old history to.
func SnapshotArchivePath(w base.World) string { return OutputPath(w, SnapshotArchiveRel) }

// snapshotLockWait is how long a writer waits for the lock: the variable's tenths of a second when it is
// digits only, else the default.
func snapshotLockWait(env string) time.Duration {
	tenths := snapshotLockTenths
	if env != "" {
		digits := true
		for _, c := range env {
			if c < '0' || c > '9' {
				digits = false
			}
		}
		if n, err := strconv.Atoi(env); digits && err == nil {
			tenths = n
		}
	}
	return time.Duration(tenths) * 100 * time.Millisecond
}

// SnapshotLock is the lock of the project's snapshot. Every writer of the snapshot, its history or its
// archive holds it around its read, decision and write.
func SnapshotLock(w base.World) base.LockSpec { return SnapshotLockAt(w, SnapshotPath(w)) }

// SnapshotLockAt is the lock of a snapshot named by path: the lock directory beside that file. The path is
// one already resolved (base.PhysicalPath), or the project's own.
func SnapshotLockAt(w base.World, snapshotPath string) base.LockSpec {
	if !filepath.IsAbs(snapshotPath) {
		snapshotPath = w.Cwd + "/" + snapshotPath
	}
	dir := filepath.Dir(snapshotPath)
	return base.LockSpec{Dir: filepath.Join(dir, snapshotLockName), Wait: snapshotLockWait(w.Env(SnapshotLockTenthsEnv))}
}
