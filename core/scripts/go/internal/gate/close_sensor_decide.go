package gate

import (
	"strconv"

	"ai-dlc/internal/record"
)

// closeReminders is the snapshot operations that copy the context sensor's last reading into the snapshot. No
// reading, a level that is not known, and a snapshot without exactly one section for it give none, so that what is
// recorded there is never reset. The band above red was reached through red and is recorded as red. A fire's
// number that was not read is left out.
func closeReminders(s record.StatefileSensor, there bool, snap record.SnapshotDoc) []string {
	level := map[string]string{"none": "none", "yellow": "yellow", "red": "red", "imminent": "red"}[s.LastLevel]
	if _, n := snap.Section(record.SnapshotSectionReminders); !there || level == "" || n != 1 {
		return nil
	}
	set := func(key, value string) []string {
		return []string{"--set", key, value, record.SnapshotSectionReminders}
	}
	ops := set("context_reminders_sent", level)
	if level == "none" {
		return ops
	}
	if s.LastFireTokens.Known {
		ops = append(ops, set("last_"+level+"_fire_tokens", strconv.FormatInt(s.LastFireTokens.N, 10))...)
	}
	if s.LastFireTurn.Known {
		ops = append(ops, set("last_"+level+"_fire_turns", strconv.FormatInt(s.LastFireTurn.N, 10))...)
	}
	return ops
}
