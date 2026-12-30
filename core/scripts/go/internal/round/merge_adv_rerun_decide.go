package round

import (
	"fmt"
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// The re-run of one shard: `<shard>.md@<ISO>` says a new adversary was dispatched for it at that time, and the
// writes before it are set aside.

// mergeAdvRerunSpec is one re-run: the shard's file name, its key and the start.
type mergeAdvRerunSpec struct{ Name, Key, Start string }

var mergeAdvRerunISO = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)

// mergeAdvRerunSpecs reads the starts against the shard set.
func mergeAdvRerunSpecs(args []string, shards []mergeAdvSetShard, dir string) (specs []mergeAdvRerunSpec, refusal string) {
	for _, arg := range args {
		at := strings.LastIndex(arg, "@")
		if at < 0 {
			return nil, "--rerun " + arg + " is not <shard>.md@<ISO>"
		}
		s := mergeAdvRerunSpec{Name: arg[:at], Start: arg[at+1:]}
		if !mergeAdvRerunISO.MatchString(s.Start) {
			return nil, fmt.Sprintf("--rerun %s: the re-run start must be YYYY-MM-DDTHH:MM:SSZ (got '%s')", arg, s.Start)
		}
		for _, one := range shards {
			if _, name := mergeAdvPlaceSplit(one.Path); name == s.Name {
				s.Key = one.Key
			}
		}
		if s.Key == "" {
			return nil, fmt.Sprintf("--rerun %s: %s is not a shard under %s", arg, s.Name, dir)
		}
		if slices.ContainsFunc(specs, func(o mergeAdvRerunSpec) bool { return o.Name == s.Name }) {
			return nil, "--rerun names " + s.Name + " twice; one shard has one re-run start"
		}
		specs = append(specs, s)
	}
	return specs, ""
}

// mergeAdvRerunCut is what the starts leave.
type mergeAdvRerunCut struct {
	Rows       []mergeAdvJoinRow
	Lines      []string // the `rerun:` lines of the pass file
	Superseded int      // the rows set aside
}

type mergeAdvRerunSpan struct {
	agents      []string // in the order of their rows
	rows        int
	first, last string
}

// mergeAdvRerunNarrow sets aside the rows before each start. The writer of such a row must be that shard's
// alone and must not write again after the start. A shard for which no start at all could pass is left as it
// was, and has no line: the join refuses it by naming every writer.
func mergeAdvRerunNarrow(specs []mergeAdvRerunSpec, in []mergeAdvLedgerWrite, prefix string) (cut mergeAdvRerunCut, refusal *mergeAdvMainRefusal) {
	start := map[string]string{}
	for _, s := range specs {
		start[s.Name] = s.Start
	}
	aside := make([]bool, len(in))
	spans := map[string]*mergeAdvRerunSpan{}
	for i, r := range in {
		from, named := start[r.Path]
		if !named || r.TS >= from {
			continue
		}
		aside[i] = true
		s := spans[r.Path]
		if s == nil {
			s = &mergeAdvRerunSpan{first: r.TS, last: r.TS}
			spans[r.Path] = s
		}
		s.agents = mergeAdvJoinAdd(s.agents, r.Agent)
		s.rows++
		s.first, s.last = min(s.first, r.TS), max(s.last, r.TS)
	}
	none := map[string]bool{}
	for _, r := range in {
		for _, s := range specs {
			if spans[s.Name] == nil || !slices.Contains(spans[s.Name].agents, r.Agent) {
				continue
			}
			if r.Path != s.Name && r.Path != s.Name+".draft" {
				return cut, &mergeAdvMainRefusal{s.Key, fmt.Sprintf("--rerun %[1]s: %[2]s is a superseded writer of %[1]s and also wrote %[3]s at %[4]s, another file in the shard dir; it was not only %[1]s's writer, so its earlier writes cannot be set aside", s.Name, r.Agent, prefix+r.Path, r.TS)}
			}
			if r.TS < s.Start || none[s.Name] {
				continue
			}
			if _, no := mergeAdvRerunNoStart(in, s.Name); no {
				none[s.Name] = true
				continue
			}
			return cut, &mergeAdvMainRefusal{s.Key, fmt.Sprintf("--rerun %s: %s wrote %s both before the re-run start and at %s, after it; the re-run is a NEW dispatch, and its writer must not be one of the writers it supersedes", s.Name, r.Agent, prefix+r.Path, r.TS)}
		}
	}
	for _, s := range specs {
		if none[s.Name] {
			continue
		}
		line := "rerun: " + s.Name + " since " + s.Start + "; superseded: "
		if span := spans[s.Name]; span != nil {
			line += fmt.Sprintf("%s (%d rows, %s..%s)", strings.Join(span.agents, " "), span.rows, span.first, span.last)
			cut.Superseded += span.rows
		} else {
			line += "none"
		}
		cut.Lines = append(cut.Lines, line)
	}
	for i, r := range in {
		cut.Rows = append(cut.Rows, mergeAdvJoinRow{r.Path, r.Agent, r.Meta, aside[i] && !none[r.Path]})
	}
	cut.Rows = mergeAdvJoinRows(cut.Rows)
	return cut, nil
}

// mergeAdvRerunNoStart says whether no re-run start can pass for a shard: two or more agents wrote it, and
// none of them began after every other had stopped. A writer's first row is taken on the shard alone, its
// last on the shard and its draft. spans lists the writers by their first row, each with the two times.
func mergeAdvRerunNoStart(in []mergeAdvLedgerWrite, name string) (spans string, none bool) {
	type writer struct{ agent, first, last string }
	var ws []*writer
	find := func(agent string) *writer {
		for _, w := range ws {
			if w.agent == agent {
				return w
			}
		}
		return nil
	}
	for _, r := range in {
		if r.Path != name {
			continue
		}
		if w := find(r.Agent); w == nil {
			ws = append(ws, &writer{r.Agent, r.TS, r.TS})
		} else {
			w.first = min(w.first, r.TS)
		}
	}
	for _, r := range in {
		if w := find(r.Agent); w != nil && (r.Path == name || r.Path == name+".draft") {
			w.last = max(w.last, r.TS)
		}
	}
	slices.SortFunc(ws, func(a, b *writer) int {
		return strings.Compare(a.first+"\x00"+a.agent, b.first+"\x00"+b.agent)
	})
	none = len(ws) > 1
	var out []string
	for _, w := range ws {
		out = append(out, w.agent+" ("+w.first+".."+w.last+")")
		after := true
		for _, o := range ws {
			after = after && (o == w || w.first > o.last)
		}
		none = none && !after
	}
	return strings.Join(out, ", "), none
}

// mergeAdvRerunBind holds a start against the recorded time of the dispatch the shard is credited to.
func mergeAdvRerunBind(s mergeAdvRerunSpec, id string, spawns []mergeAdvLedgerSpawn, ledger string) string {
	head := "--rerun " + s.Name + "@" + s.Start + ": "
	start, ok := mergeAdvBoundSeconds(s.Start, false)
	if !ok {
		return head + "the start is not a calendar time"
	}
	var times []string
	readable, far := true, int64(0)
	for _, r := range spawns {
		if r.ID != id {
			continue
		}
		times = append(times, r.TS)
		at, ok := mergeAdvBoundSeconds(r.TS, false)
		readable = readable && ok
		far = max(far, at-start, start-at)
	}
	all := strings.Join(times, " ")
	switch {
	case len(times) == 0:
		return head + "the start binding over " + ledger + " did not run"
	case !readable:
		return head + "dispatch " + id + "'s spawn-ledger ts is not ISO 8601 (" + all + "); the start cannot be bound to it"
	case far > MergeBackdateTolerance:
		return fmt.Sprintf("%sthe start is %d s from dispatch %s's recorded dispatch time (%s) in %s, past BACKDATE_TOL_S=%d; the re-run start is that dispatch's dispatched-at, never a typed time", head, far, id, all, ledger, MergeBackdateTolerance)
	}
	return ""
}
