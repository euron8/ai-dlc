package round

import (
	"fmt"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
)

// The window of a shard's invoked_at: not before the dispatch that wrote it, nor after its last write.

// mergeAdvBoundShard is one shard whose dispatch is known.
type mergeAdvBoundShard struct{ Key, Path, InvokedAt, ID string }

// mergeAdvBoundLine is one breach. Refused is false where the dispatch was recorded by a guard that asked for
// no stamped start: it is printed and the merge goes on.
type mergeAdvBoundLine struct {
	Refused bool
	mergeAdvMainRefusal
}

var mergeAdvBoundFraction = regexp.MustCompile(`\.[0-9]+Z$`)

// mergeAdvBoundSeconds reads a UTC time to the second. fraction lets one stand before the Z and drops it. A
// time before 1900 and the last two seconds of 1969, -1 and -2 as counted from 1970, are no time.
func mergeAdvBoundSeconds(ts string, fraction bool) (sec int64, ok bool) {
	if fraction {
		ts = mergeAdvBoundFraction.ReplaceAllString(ts, "Z")
	}
	if !mergeAdvRerunISO.MatchString(ts) {
		return 0, false
	}
	t, err := time.Parse("2006-01-02T15:04:05Z", ts)
	sec = t.Unix()
	return sec, err == nil && t.Year() >= 1900 && sec != -1 && sec != -2
}

// mergeAdvBoundEdge is the first of the earliest times, or the last of the latest; ok is false when one of
// them cannot be read.
func mergeAdvBoundEdge(times []string, latest bool) (text string, sec int64, ok bool) {
	for i, ts := range times {
		at, ok := mergeAdvBoundSeconds(ts, true)
		if !ok {
			return "", 0, false
		}
		if i == 0 || latest && at >= sec || !latest && at < sec {
			text, sec = ts, at
		}
	}
	return text, sec, true
}

// mergeAdvBoundCheck holds each shard to its window, in the order the shards come. rows is the join's, writes
// every write in the shard directory.
func mergeAdvBoundCheck(shards []mergeAdvBoundShard, rows []mergeAdvJoinRow, writes []mergeAdvLedgerWrite, spawns []mergeAdvLedgerSpawn, rec mergeAdvPlaceRecords) (out []mergeAdvBoundLine) {
	const tol = MergeBackdateTolerance
	for _, s := range shards {
		_, name := mergeAdvPlaceSplit(s.Path)
		var dispatched, wrote []string
		bound := false
		for _, r := range spawns {
			if r.ID == s.ID {
				dispatched, bound = append(dispatched, r.TS), bound || r.Bound
			}
		}
		credited := map[string]bool{}
		for _, r := range rows {
			if r.File == name && !r.Superseded {
				credited[r.Agent] = true
			}
		}
		for _, r := range writes {
			if r.Path == name && credited[r.Agent] {
				wrote = append(wrote, r.TS)
			}
		}
		add := func(format string, a ...any) {
			out = append(out, mergeAdvBoundLine{bound, mergeAdvMainRefusal{s.Key, fmt.Sprintf(format, a...)}})
		}
		tail := " -- re-dispatch the adversary for " + name + ", which stamps invoked_at from date -u at its own start, and merge with --rerun " + name + "@<the re-dispatch dispatched-at>"
		if !bound {
			tail += "; LEGACY: dispatch recorded with no invoked_bound key, by a guard older than this bound, so it merges unrefused"
		}
		at, ok := mergeAdvBoundSeconds(s.InvokedAt, true)
		if !ok {
			add("%s invoked_at %s is not a calendar time, so it cannot be bounded by its dispatch %s%s", s.Path, s.InvokedAt, s.ID, tail)
			continue
		}
		if text, sec, ok := mergeAdvBoundEdge(dispatched, false); ok && len(dispatched) > 0 && sec-at > tol {
			add("%s claims invoked_at %s, %d s before its dispatch %s was recorded at %s in %s (past BACKDATE_TOL_S=%d); a shard is stamped when its adversary starts, never with a typed time or an earlier dispatch stamp%s",
				s.Path, s.InvokedAt, sec-at, s.ID, text, rec.Spawns, tol, tail)
		} else if !ok && bound {
			add("%s: dispatch %s carries a spawn-ledger ts that is not ISO 8601 (%s) in %s; its invoked_at cannot be bounded", s.Path, s.ID, strings.Join(dispatched, " "), rec.Spawns)
		}
		if text, sec, ok := mergeAdvBoundEdge(wrote, true); ok && len(wrote) > 0 && at-sec > tol {
			add("%s claims invoked_at %s, %d s after its dispatch %s last wrote it at %s in %s (past BACKDATE_TOL_S=%d); a shard is stamped when its adversary starts, never after its own last write%s",
				s.Path, s.InvokedAt, at-sec, s.ID, text, rec.Writes, tol, tail)
		} else if !ok && bound {
			add("%s: a write-ledger row of dispatch %s on it carries a ts that is not ISO 8601 in %s; its invoked_at cannot be bounded", s.Path, s.ID, rec.Writes)
		}
	}
	return out
}
