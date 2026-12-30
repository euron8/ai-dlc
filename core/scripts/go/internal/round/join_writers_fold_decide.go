package round

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// A teammate a remediator started writes under its own id. Its rows are its dispatcher's when the ledger of
// stopped teammates names its dispatch and the ledger of dispatches names that dispatch's parent.

// joinWrFold is one writer whose rows are counted as its dispatcher's.
type joinWrFold struct{ Child, Parent, Spawn string }

// joinWrWhy is why a writer stays its own.
type joinWrWhy struct{ Agent, Why string }

// joinWrLinks is the two ledgers a fold is read from, and where each is.
type joinWrLinks struct {
	Stopped              record.SpawnStoppedLedger
	Spawned              record.SpawnLedger
	StoppedAt, SpawnedAt string
}

// joinWrFalsy is a value of a ledger row as text, "" when it is absent, null, false or the empty text. A lone
// hyphen is an id like any other.
func joinWrFalsy(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "false" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return string(raw)
	}
	return joinWrEscape(s)
}

// joinWrNumberRE is a text that may read as a number: blanks around it, a sign, then a decimal or a
// hexadecimal spelling, or one that opens with inf or nan.
var joinWrNumberRE = regexp.MustCompile(`^[ \x0b\x0c]*[+-]?([0-9]+\.?[0-9]*([eE][+-]?[0-9]+)?|\.[0-9]+([eE][+-]?[0-9]+)?|0[xX][0-9a-fA-F]*\.?[0-9a-fA-F]*([pP][+-]?[0-9]+)?|[iI][nN][fF].*|[nN][aA][nN].*)[ \x0b\x0c]*$`)

// joinWrNumbers names a writer and a parent of some dispatch whose ids are two texts that may both read as
// numbers, "" when there is no such pair: whether the two are one agent cannot be told from the texts.
func joinWrNumbers(writers []string, l joinWrLinks) string {
	for _, r := range l.Spawned.Rows {
		p := joinWrFalsy(r.Fields["parent_agent_id"])
		if !joinWrNumberRE.MatchString(p) {
			continue
		}
		for _, a := range writers {
			if a != p && joinWrNumberRE.MatchString(a) {
				return fmt.Sprintf("%s names the parent %s and the window holds the writer %s: two ids that may both read as numbers, so whether they are one agent cannot be told", l.SpawnedAt, p, a)
			}
		}
	}
	return ""
}

// joinWrOddID names the first id of the two ledgers that is no text, "" when every one is text, null, false or
// absent. From such a ledger no writer's dispatcher can be told.
func joinWrOddID(l joinWrLinks) string {
	odd := func(raw json.RawMessage) bool {
		if len(raw) == 0 || string(raw) == "null" || string(raw) == "false" {
			return false
		}
		var s string
		return json.Unmarshal(raw, &s) != nil
	}
	for _, r := range l.Stopped.Rows {
		for _, k := range []string{"agent_id", "tool_use_id"} {
			if odd(r.Fields[k]) {
				return fmt.Sprintf("%s holds a %s that is not a text (%s), so no writer's dispatcher can be told from it", l.StoppedAt, k, r.Fields[k])
			}
		}
	}
	for _, r := range l.Spawned.Rows {
		for _, k := range []string{"tool_use_id", "parent_agent_id"} {
			if odd(r.Fields[k]) {
				return fmt.Sprintf("%s holds a %s that is not a text (%s), so no writer's dispatcher can be told from it", l.SpawnedAt, k, r.Fields[k])
			}
		}
	}
	return ""
}

// joinWrFoldResolve finds the dispatcher of each writer, one level up. A parent's own dispatcher is not asked
// for. Every row of the writer must name one and the same dispatch.
func joinWrFoldResolve(writers []string, l joinWrLinks) (folds []joinWrFold, why []joinWrWhy) {
	for _, a := range writers {
		no := func(format string, v ...any) { why = append(why, joinWrWhy{a, fmt.Sprintf(format, v...)}) }
		rows := 0
		var ids []string
		for _, r := range l.Stopped.Rows {
			if joinWrFalsy(r.Fields["agent_id"]) != a {
				continue
			}
			rows++
			// A row that names no dispatch says nothing beside one that does.
			if id := joinWrFalsy(r.Fields["tool_use_id"]); id != "" {
				ids = joinWrAdd(ids, id)
			}
		}
		switch {
		case l.Stopped.Absent:
			no("%s is absent", l.StoppedAt)
			continue
		case rows == 0:
			no("no row for %s in %s", a, l.StoppedAt)
			continue
		case len(ids) > 1:
			no("its rows in %s carry %d different tool_use_ids", l.StoppedAt, len(ids))
			continue
		case len(ids) == 0:
			no("its row in %s carries no tool_use_id", l.StoppedAt)
			continue
		}
		id := ids[0]
		rows = 0
		var parents []string
		for _, r := range l.Spawned.Rows {
			if joinWrFalsy(r.Fields["tool_use_id"]) != id {
				continue
			}
			rows++
			if raw, ok := r.Fields["parent_agent_id"]; ok {
				p := joinWrFalsy(raw)
				parents = joinWrAdd(parents, p)
			}
		}
		switch {
		case l.Spawned.Absent:
			no("%s is absent", l.SpawnedAt)
		case rows == 0:
			no("no row for its spawn %s in %s", id, l.SpawnedAt)
		case len(parents) == 0:
			no("its spawn %s in %s carries no parent_agent_id key (an older guard)", id, l.SpawnedAt)
		case len(parents) > 1:
			no("its spawn %s in %s carries %d different parent_agent_id values", id, l.SpawnedAt, len(parents))
		case parents[0] == "":
			no("its spawn %s in %s is the lead's own dispatch (parent_agent_id \"\")", id, l.SpawnedAt)
		case parents[0] == a:
			no("its spawn %s in %s names %s as its own parent", id, l.SpawnedAt, a)
		default:
			folds = append(folds, joinWrFold{a, parents[0], id})
		}
	}
	return folds, why
}

// joinWrFoldDamaged says why no fold can be made from these ledgers, "" when every line of both was read: a
// line nobody can read may name another dispatch or another parent.
func joinWrFoldDamaged(l joinWrLinks) string {
	for _, one := range []struct {
		at string
		n  int
	}{{l.StoppedAt, l.Stopped.Skipped}, {l.SpawnedAt, l.Spawned.Skipped}} {
		if one.n > 0 {
			return fmt.Sprintf("%s holds %d line(s) that are not a JSON object, so no writer's dispatcher can be told from it", one.at, one.n)
		}
	}
	return ""
}

// joinWrMeta is the dispatch one meta file names for a parent; "" when it names none.
type joinWrMeta struct{ At, Spawn string }

// joinWrFoldMembers undoes the folds into a round-dispatcher: a parent whose own dispatch, as its meta file
// names it beside the child's session, is in no row of the ledger of dispatches. metas holds them by child.
func joinWrFoldMembers(folds []joinWrFold, metas map[string][]joinWrMeta, l joinWrLinks) (kept []joinWrFold, why []joinWrWhy) {
	known := map[string]bool{}
	for _, r := range l.Spawned.Rows {
		known[joinWrFalsy(r.Fields["tool_use_id"])] = true
	}
next:
	for _, f := range folds {
		for _, m := range metas[f.Child] {
			if m.Spawn != "" && !known[m.Spawn] {
				why = append(why, joinWrWhy{f.Child, fmt.Sprintf("its parent %s is a round-dispatcher (its spawn %s, from %s, has no row in %s), so %s is a round member and its own writer",
					f.Parent, m.Spawn, m.At, l.SpawnedAt, f.Child)})
				continue next
			}
		}
		kept = append(kept, f)
	}
	return kept, why
}

// joinWrFoldApply counts each folded writer's rows as its dispatcher's, once and never on, and names each fold.
func joinWrFoldApply(rows []joinWrRow, folds []joinWrFold) (out []joinWrRow, lines []string) {
	type tally struct {
		rows  int
		files []string
	}
	seen := map[string]*tally{}
	var order []joinWrFold
	for _, r := range rows {
		if i := slices.IndexFunc(folds, func(f joinWrFold) bool { return f.Child == r.Agent }); i >= 0 {
			n := seen[r.Agent]
			if n == nil {
				n = &tally{}
				seen[r.Agent] = n
				order = append(order, folds[i])
			}
			n.rows++
			n.files = joinWrAdd(n.files, r.Path)
			r.Agent = folds[i].Parent
		}
		out = append(out, r)
	}
	for _, f := range order {
		n := seen[f.Child]
		lines = append(lines, fmt.Sprintf("nested: %s is %s's subagent (spawn %s); its %d rows on %s are counted as %s",
			f.Child, f.Parent, f.Spawn, n.rows, strings.Join(n.files, ", "), f.Parent))
	}
	return out, lines
}
