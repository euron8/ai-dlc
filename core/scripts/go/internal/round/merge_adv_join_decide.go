package round

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// Which dispatch wrote each shard, joined from the records the harness keeps: the write ledger names the
// agent, the agent's own meta file and the probe ledger name its dispatch, and the spawn ledger its role.

// mergeAdvLedgerWrite is one write row of the write ledger. Meta is the meta file of the agent that wrote, ""
// on a row that names no transcript.
type mergeAdvLedgerWrite struct{ Path, Agent, TS, Root, Meta string }

// mergeAdvLedgerSpawn is one row of the spawn ledger. Bound: the guard that recorded it asked for a stamped
// start time. Odd: a value of it that is read here is not plain text, so it may not decide a merge.
type mergeAdvLedgerSpawn struct {
	ID, Role, TS string
	Bound, Odd   bool
}

// mergeAdvLedgerProbe is an agent that stopped and the dispatch the probe recorded for it. Odd is as above.
type mergeAdvLedgerProbe struct {
	Agent, ID string
	Odd       bool
}

// mergeAdvLedgerRows is the three ledgers of a sprint, in file order.
type mergeAdvLedgerRows struct {
	Writes []mergeAdvLedgerWrite
	Spawns []mergeAdvLedgerSpawn
	Probes []mergeAdvLedgerProbe
}

// mergeAdvLedgerObjects reads a ledger as the JSON values it holds, one after another, and gives those that
// are objects. ok is false for bytes that are not JSON values.
func mergeAdvLedgerObjects(data []byte) (out []map[string]json.RawMessage, ok bool) {
	const opens = `{["`
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return out, err == io.EOF && mergeAdvLedgerPairs(data)
		}
		if end := dec.InputOffset(); !strings.Contains(opens, string(raw[:1])) && end < int64(len(data)) && !strings.ContainsRune(opens+" \t\r\n", rune(data[end])) {
			return nil, false // a number or a word that runs on into another
		}
		if raw[0] != '{' {
			continue
		}
		var row map[string]json.RawMessage
		if json.Unmarshal(raw, &row) != nil {
			return nil, false
		}
		out = append(out, row)
	}
}

// mergeAdvLedgerPairs is false for JSON with an escape that opens a surrogate pair and nothing that closes it.
func mergeAdvLedgerPairs(data []byte) bool {
	return !mergeAdvLedgerHalf.Match(mergeAdvLedgerWhole.ReplaceAll(data, nil))
}

// mergeAdvLedgerWhole is an escape that stands whole, a pair before anything shorter; what opens a pair and
// is not closed is left, and is mergeAdvLedgerHalf.
var (
	mergeAdvLedgerWhole = regexp.MustCompile(`\\[uU](?:[dD][89abAB][0-9a-fA-F]{2}\\[uU][dD][c-fC-F][0-9a-fA-F]{2}|(?:[0-9a-ce-fA-CE-F][0-9a-fA-F]|[dD][0-7c-fC-F])[0-9a-fA-F]{2})|\\[^uU]`)
	mergeAdvLedgerHalf  = regexp.MustCompile(`\\u`)
)

// mergeAdvLedgerText reads one value of a row, "" when it is absent or null. plain is false for a value of
// another kind, given as it is written, and for a text with a control character or a backslash. A row may
// hold either: a ledger takes a path as its writer spelled it.
func mergeAdvLedgerText(row map[string]json.RawMessage, key string) (s string, plain bool) {
	raw := row[key]
	if len(raw) == 0 || string(raw) == "null" {
		return "", true
	}
	if raw[0] != '"' || json.Unmarshal(raw, &s) != nil {
		return string(raw), false
	}
	return s, !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f || r == '\\' })
}

// mergeAdvLedgerTexts reads several, and says whether every one is plain.
func mergeAdvLedgerTexts(row map[string]json.RawMessage, keys ...string) (out []string, plain bool) {
	plain = true
	for _, k := range keys {
		s, one := mergeAdvLedgerText(row, k)
		out, plain = append(out, s), plain && one
	}
	return out, plain
}

// mergeAdvLedgerWrites reads the write rows that concern one merge: those on a path under prefix or on the
// pass file, and those of an agent that wrote under prefix. Any other row is passed over, whatever it holds.
// why says what of the ledger could not be read, "" when all of it was.
func mergeAdvLedgerWrites(data []byte, prefix, pass string) (out []mergeAdvLedgerWrite, why string) {
	rows, ok := mergeAdvLedgerObjects(data)
	if !ok {
		return nil, mergeAdvLedgerNoJSON
	}
	text := func(row map[string]json.RawMessage, key string) string {
		var s string
		if json.Unmarshal(row[key], &s) != nil {
			return ""
		}
		return s
	}
	rows = slices.DeleteFunc(rows, func(row map[string]json.RawMessage) bool {
		return text(row, "kind") != record.ArtifactKindWrite
	})
	agents := map[string]bool{}
	for _, row := range rows {
		if strings.HasPrefix(text(row, "path"), prefix) {
			agents[text(row, "agent_id")] = true
		}
	}
	delete(agents, "")
	for _, row := range rows {
		path := text(row, "path")
		if !strings.HasPrefix(path, prefix) && path != pass && !agents[text(row, "agent_id")] {
			continue
		}
		t, plain := mergeAdvLedgerTexts(row, "path", "agent_id", "ts", "root", "transcript_path")
		if !plain || strings.Contains(t[1], " ") {
			return nil, fmt.Sprintf(" holds a write to %q by agent %q that this merge reads, and its path, agent_id, ts, root or transcript_path is not plain text (another kind of value, a control character, a backslash, or a blank in agent_id)", t[0], t[1])
		}
		one := mergeAdvLedgerWrite{Path: t[0], Agent: t[1], TS: t[2], Root: t[3]}
		if t[4] != "" {
			one.Meta = strings.TrimSuffix(t[4], ".jsonl") + "/subagents/agent-" + one.Agent + ".meta.json"
		}
		out = append(out, one)
	}
	return out, ""
}

// mergeAdvLedgerSpawns reads the rows of dispatches. A row whose id is no text names none.
func mergeAdvLedgerSpawns(data []byte) (out []mergeAdvLedgerSpawn, why string) {
	rows, ok := mergeAdvLedgerObjects(data)
	if !ok {
		return nil, mergeAdvLedgerNoJSON
	}
	for _, row := range rows {
		t, plain := mergeAdvLedgerTexts(row, "tool_use_id", "role", "ts")
		if raw := row["tool_use_id"]; t[0] != "" && raw[0] == '"' {
			out = append(out, mergeAdvLedgerSpawn{ID: t[0], Role: t[1], TS: t[2], Bound: string(row["invoked_bound"]) == "true", Odd: !plain})
		}
	}
	return out, ""
}

// mergeAdvLedgerProbes reads the rows that name an agent and a dispatch. One whose agent or dispatch is a
// list or an object is refused, whoever it is for.
func mergeAdvLedgerProbes(data []byte) (out []mergeAdvLedgerProbe, why string) {
	rows, ok := mergeAdvLedgerObjects(data)
	if !ok {
		return nil, mergeAdvLedgerNoJSON
	}
	for _, row := range rows {
		t, plain := mergeAdvLedgerTexts(row, "agent_id", "tool_use_id")
		if t[0] == "" || t[1] == "" || string(row["agent_id"]) == "false" || string(row["tool_use_id"]) == "false" {
			continue
		}
		for _, key := range []string{"agent_id", "tool_use_id"} {
			if c := row[key][0]; c == '[' || c == '{' {
				return nil, " holds a row whose " + key + " is a list or an object"
			}
		}
		out = append(out, mergeAdvLedgerProbe{t[0], t[1], !plain})
	}
	return out, ""
}

const mergeAdvLedgerNoJSON = " does not parse as JSON lines"

// mergeAdvLedgerBad says why a ledger could not be read.
func mergeAdvLedgerBad(which, path, why string) *mergeAdvMainStop {
	return mergeAdvMainCannot("the %s ledger %s%s", which, path, why)
}

// mergeAdvJoinTree refuses a write to one of this directory's shards that was made in another tree.
func mergeAdvJoinTree(rows []mergeAdvLedgerWrite, prefix, root string) string {
	for _, r := range rows {
		if strings.HasPrefix(r.Path, prefix) && r.Root != "" && r.Root != root {
			return fmt.Sprintf("%s carries a write-ledger row by agent %s at %s written under %s, not this tree (%s); a worktree's or a clone's write is not this tree's shard -- write the shard in this tree",
				r.Path, r.Agent, r.TS, r.Root, root)
		}
	}
	return ""
}

// mergeAdvJoinRow is one agent's write to one file of the shard directory. Superseded: a re-run start sets it
// aside, once its writer has been found to be an adversary.
type mergeAdvJoinRow struct {
	File, Agent, Meta string
	Superseded        bool
}

// mergeAdvJoinRows sorts rows and drops the repeats.
func mergeAdvJoinRows(rows []mergeAdvJoinRow) []mergeAdvJoinRow {
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b mergeAdvJoinRow) int {
		c := cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Meta, b.Meta))
		if c == 0 && a.Superseded != b.Superseded {
			if a.Superseded {
				return 1
			}
			return -1
		}
		return c
	})
	return slices.Compact(rows)
}

// mergeAdvJoinAll is the rows of the shard directory as they stand with no re-run.
func mergeAdvJoinAll(writes []mergeAdvLedgerWrite, prefix string) []mergeAdvJoinRow {
	var out []mergeAdvJoinRow
	for _, r := range mergeAdvJoinIn(writes, prefix) {
		out = append(out, mergeAdvJoinRow{File: r.Path, Agent: r.Agent, Meta: r.Meta})
	}
	return mergeAdvJoinRows(out)
}

// mergeAdvJoinIn is the write rows an agent made in the shard directory, Path cut to the file's name in it.
func mergeAdvJoinIn(writes []mergeAdvLedgerWrite, prefix string) []mergeAdvLedgerWrite {
	var out []mergeAdvLedgerWrite
	for _, r := range writes {
		if file, ok := strings.CutPrefix(r.Path, prefix); ok && r.Agent != "" {
			r.Path = file
			out = append(out, r)
		}
	}
	return out
}

// mergeAdvJoinTwo is a shard credited to two dispatches.
type mergeAdvJoinTwo struct {
	Shard         mergeAdvSetShard
	Name          string
	First, Second string
}

// mergeAdvJoinAdd appends s to a list that does not hold it.
func mergeAdvJoinAdd(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

// mergeAdvJoinDispatches gives the dispatch that wrote each shard, by key. A shard no row names has none; the
// loop refuses it. metas holds the dispatch each meta file names, "" for one that names none; a file that is
// absent has no entry. It stops at the first shard it refuses, or that two dispatches wrote. A row of a
// writer or of its dispatch that is not plain text stops the merge.
func mergeAdvJoinDispatches(shards []mergeAdvSetShard, rows []mergeAdvJoinRow, metas map[string]string, led mergeAdvLedgerRows, rec mergeAdvPlaceRecords) (ids map[string]string, two *mergeAdvJoinTwo, stop *mergeAdvMainStop) {
	probes, roles := map[string][]string{}, map[string][]string{}
	oddAgent, oddID := map[string]bool{}, map[string]bool{}
	for _, p := range led.Probes {
		probes[p.Agent] = mergeAdvJoinAdd(probes[p.Agent], p.ID)
		oddAgent[p.Agent] = oddAgent[p.Agent] || p.Odd
	}
	for _, s := range led.Spawns {
		roles[s.ID] = mergeAdvJoinAdd(roles[s.ID], s.Role)
		oddID[s.ID] = oddID[s.ID] || s.Odd
	}
	for _, by := range []map[string][]string{probes, roles} {
		for _, list := range by {
			slices.Sort(list)
		}
	}
	credited, aside, files := map[string][]string{}, map[string][]string{}, map[string][]string{}
	for _, r := range rows {
		if r.Superseded {
			aside[r.File] = mergeAdvJoinAdd(aside[r.File], r.Agent)
		} else {
			credited[r.File] = mergeAdvJoinAdd(credited[r.File], r.Agent)
		}
		if r.Meta != "" {
			files[r.Agent] = mergeAdvJoinAdd(files[r.Agent], r.Meta)
		}
	}
	ids = map[string]string{}
	used := map[string]string{}
	for _, s := range shards {
		_, name := mergeAdvPlaceSplit(s.Path)
		writers := slices.Concat(credited[name], aside[name])
		var found []string
		for i, agent := range writers {
			old := i >= len(credited[name])
			if oddAgent[agent] {
				return ids, nil, mergeAdvLedgerBad("probe", rec.Probes, " holds a row of agent "+agent+" whose tool_use_id is not plain text (another kind of value, a control character or a backslash)")
			}
			id, why := mergeAdvJoinAgent(agent, name, old, files[agent], metas, probes, rec)
			if why == "" {
				if oddID[id] {
					return ids, nil, mergeAdvLedgerBad("spawn", rec.Spawns, fmt.Sprintf(" holds a row of dispatch %q whose tool_use_id, role or ts is not plain text (another kind of value, a control character or a backslash)", id))
				}
				why = mergeAdvJoinRole(agent, id, old, roles, rec)
			}
			if why != "" {
				return ids, nil, mergeAdvMainRefused([]mergeAdvMainRefusal{{s.Key, s.Path + why}})
			}
			if !old {
				found = append(found, id)
			}
		}
		if len(found) > 1 {
			return ids, &mergeAdvJoinTwo{s, name, found[0], found[1]}, nil
		}
		if len(found) == 0 {
			continue
		}
		if other, dup := used[found[0]]; dup {
			return ids, nil, mergeAdvMainRefused([]mergeAdvMainRefusal{{s.Key, fmt.Sprintf("%s derives dispatch %s, which also wrote shard %s; one dispatch delivered two shards", s.Path, found[0], other)}})
		}
		used[found[0]], ids[s.Key] = s.Key, found[0]
	}
	return ids, nil, nil
}

// mergeAdvJoinAgent is the dispatch of one writer. The lead can write a meta file but not the probe ledger,
// so the two must agree. Of a writer set aside (old) the probe row may be missing, never of another dispatch.
func mergeAdvJoinAgent(agent, name string, old bool, files []string, metas map[string]string, probes map[string][]string, rec mergeAdvPlaceRecords) (id, why string) {
	by := " was written by agent " + agent
	known := probes[agent]
	if len(files) == 0 {
		if len(known) == 0 {
			return "", by + " in a row that predates transcript_path, and " + rec.Probes + " has no tool_use_id row for that agent; its dispatch id cannot be derived"
		}
		return known[0], ""
	}
	for _, f := range files {
		got, there := metas[f]
		switch {
		case !there:
			return "", by + ", whose meta file " + f + " is absent; its dispatch id cannot be derived"
		case got == "":
			return "", by + ", whose meta file " + f + " carries no toolUseId; its dispatch id cannot be derived"
		case id != "" && id != got:
			return "", by + ", whose meta files name two dispatch ids (" + id + ", " + got + ")"
		}
		id = got
	}
	if len(known) == 0 {
		if old {
			return id, ""
		}
		return "", by + ", whose meta file names dispatch " + id + " but " + rec.Probes + " has no row for that agent; an adversary that has not stopped has not delivered -- if it has stopped, the probe hook recorded nothing for it: re-run the merge once the SubagentStop row for that agent lands, seconds after its seal; if the row stays absent, re-dispatch the shard and merge with --rerun " + name + "@<the re-dispatch dispatched-at>"
	}
	if len(known) != 1 || known[0] != id {
		return "", by + ", whose meta file names dispatch " + id + " but " + rec.Probes + " records " + strings.Join(known, " ") + " for that agent; the meta file was rewritten after the agent stopped"
	}
	return id, ""
}

// mergeAdvJoinRole refuses a writer that was not dispatched as an adversary, in every row of its dispatch.
func mergeAdvJoinRole(agent, id string, old bool, roles map[string][]string, rec mergeAdvPlaceRecords) string {
	known := roles[id]
	if len(known) == 0 {
		return " was written by agent " + agent + ", dispatch " + id + ", which has no row in " + rec.Spawns + "; a dispatch the guard never recorded is not an adversary"
	}
	for _, role := range known {
		if role == "adversary" {
			continue
		}
		role = mergeAdvHdrOr(role, "<none>")
		if old {
			return " carries rows --rerun would supersede from agent " + agent + ", dispatch " + id + ", dispatched as role " + role + "; a non-adversary write on a shard is a role violation, not a stale dispatch, and --rerun never sets it aside"
		}
		return " was written by agent " + agent + ", dispatch " + id + ", dispatched as role " + role + "; only an adversary writes an adversary shard"
	}
	return ""
}

// mergeAdvJoinTwice refuses a shard two dispatches wrote. in is every agent's write in the directory. sealed
// is the agent whose tool sealed the shard last, "" for none.
func mergeAdvJoinTwice(two mergeAdvJoinTwo, in []mergeAdvLedgerWrite, sealed string) mergeAdvMainRefusal {
	b := two.Name
	spans, none := mergeAdvRerunNoStart(in, b)
	if !none {
		return mergeAdvMainRefusal{two.Shard.Key, fmt.Sprintf("%s was written by more than one adversary dispatch (%s, %s); one shard is one adversary -- after a re-dispatch, merge with --rerun <shard>.md@<the re-dispatch dispatched-at>", two.Shard.Path, two.First, two.Second)}
	}
	last := "no agent seal row exists for " + b + ", so no seal row says whose bytes are on disk"
	if sealed != "" {
		last = "its bytes on disk were last sealed by agent " + sealed
	}
	return mergeAdvMainRefusal{two.Shard.Key, fmt.Sprintf("DOUBLE-WRITE %[1]s: %[2]s was written by %[3]s; no --rerun %[1]s@<ISO> start can pass, because a writer kept writing after another writer's first row (a stop directive not honored); %[4]s -- preserve %[1]s's current bytes, confirm every writer of %[1]s has stopped, re-dispatch a NEW adversary for %[1]s, and merge with --rerun %[1]s@<that dispatch's dispatched-at>; if the new seat read the preserved bytes, the merged shard is not independent and that must be disclosed",
		b, two.Shard.Path, spans, last)}
}

var (
	mergeAdvJoinRounds = regexp.MustCompile(`(?m)^[^/]+/planning-artifacts/s[0-9]+/rounds/`)
	mergeAdvJoinSeries = regexp.MustCompile(`(?m)^[^/]+/planning-artifacts/s[0-9]+/shards/[^/]+-adversarial-p[0-9]+/[^/]+$`)
	mergeAdvJoinShards = regexp.MustCompile(`(?m)^(.*/shards/[^/]+-p[0-9]+/)`)
)

// mergeAdvJoinElsewhere refuses a writer of this directory, one set aside included, that also wrote in the
// shard directory of another merge. A round's directory, and a file directly in a directory named for the
// series, are no merge's.
func mergeAdvJoinElsewhere(writes []mergeAdvLedgerWrite, prefix string, elicitation bool) string {
	agents := map[string]bool{}
	for _, r := range mergeAdvJoinIn(writes, prefix) {
		agents[r.Agent] = true
	}
	for _, r := range writes {
		if !agents[r.Agent] || mergeAdvJoinRounds.MatchString(r.Path) || mergeAdvJoinSeries.MatchString(r.Path) {
			continue
		}
		if dir := mergeAdvJoinShards.FindString(r.Path); dir == "" || dir == prefix {
			continue
		}
		way := " -- no --rerun and no file deletion clears a ledger row: re-dispatch every shard of this pass to NEW adversaries under the next unused pass number, in the dir " + mergeCommand(shard.PartDirVerb) + " prints for it, and merge that dir"
		if elicitation {
			way = "" // such a round has no pass number to move to
		}
		return fmt.Sprintf("agent %s wrote in %s and also wrote %s at %s, under another shard dir; one dispatch delivers one shard of one pass, never shards for two merges%s", r.Agent, prefix, r.Path, r.TS, way)
	}
	return ""
}
