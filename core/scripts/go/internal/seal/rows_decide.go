package seal

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// "Newest" is file order everywhere below: the ledger is append-only and a row's time has one-second
// resolution, so the last matching line is the newest write.

// sealRows keeps the seal rows of a ledger, in file order.
func sealRows(rows []record.ArtifactRow) []record.ArtifactRow {
	var out []record.ArtifactRow
	for _, r := range rows {
		if r.Kind == record.ArtifactKindSeal {
			out = append(out, r)
		}
	}
	return out
}

// rowFault says what keeps a seal row from being read, "" when nothing does. A row says which file it is about
// (path), in which tree (root), who wrote it (actor) and when (ts). Passed over for a field that cannot be read, a
// row that refuses a file would clear it; so such a row is a Fault for the whole ledger. A root that is absent,
// empty, null or false names no tree, and can be read. A key that cannot be read may be any of the four. No
// program that writes seal rows has written one without an actor or a ts, or an actor of another form.
func rowFault(r record.ArtifactRow) string {
	bad := ""
	for key := range r.Fields {
		if oddPath(key) != "" && (bad == "" || key < bad) {
			bad = key
		}
	}
	if bad != "" {
		return fmt.Sprintf("has a key %q that holds %s, so what it says cannot be told", bad, oddPath(bad))
	}
	for _, f := range []struct{ key, text, tells string }{
		{"path", r.Seal.Path, "the file it seals"},
		{"root", r.Seal.Root, "the tree of the file it seals"},
		{"actor", r.Seal.Actor, "who wrote the file it seals"},
		{"ts", r.Seal.TS, "when the file it seals was written"},
	} {
		raw := strings.TrimSpace(string(r.Fields[f.key]))
		if f.key == "root" && (raw == "" || raw == "null" || raw == "false") {
			continue
		}
		why := oddPath(f.text)
		switch {
		case raw == "":
			return fmt.Sprintf("has no %s, so %s cannot be told", f.key, f.tells)
		case raw[0] != '"':
			return fmt.Sprintf("has a %s that is no text, so %s cannot be told", f.key, f.tells)
		case why != "":
			return fmt.Sprintf("has a %s %q that holds %s, so %s cannot be told", f.key, f.text, why, f.tells)
		case f.key == "path" && f.text == "":
			return "has an empty path, so the file it seals cannot be told"
		case f.key == "actor" && !toolActor(f.text) && (!strings.HasPrefix(f.text, ProgramActor) || f.text == ProgramActor):
			return fmt.Sprintf("has the actor %q, which is no agent, session or program, so %s cannot be told", f.text, f.tells)
		}
	}
	return ""
}

// thisTree is the root filter of the state-directory reads: a row of this tree, or one that names no tree
// (rowFault). A row another worktree or clone left in this ledger is not this tree's seal.
func thisTree(r record.ArtifactRow, root string) bool {
	return r.Seal.Root == "" || r.Seal.Root == root
}

func toolActor(actor string) bool { return actor == ActorAgent || actor == ActorSession }

// isNamed says whether a row is one of this tree's for a path.
func isNamed(r record.ArtifactRow, path, root string) bool {
	return r.Seal.Path == path && path != "" && thisTree(r, root)
}

// newestOf is the newest of one file's rows, whoever wrote it.
func newestOf(own []record.ArtifactRow) (row record.ArtifactSeal, ok bool) {
	if len(own) == 0 {
		return row, false
	}
	return own[len(own)-1].Seal, true
}

// lastToolOf is the last of one file's rows that an agent's or the session's tool left. Program rows are
// passed over, so a mark's row cannot hide the tool write before it.
func lastToolOf(own []record.ArtifactRow) (row record.ArtifactSeal, ok bool) {
	for _, r := range own {
		if toolActor(r.Seal.Actor) {
			row, ok = r.Seal, true
		}
	}
	return row, ok
}

// eachPath parts rows by the path they carry, each part in ledger order. The newest row speaks for its own path
// alone: a later one under another path does not take its place.
func eachPath(rows []record.ArtifactRow) (parts [][]record.ArtifactRow) {
	at := map[string]int{}
	for _, r := range rows {
		i, seen := at[r.Seal.Path]
		if !seen {
			i = len(parts)
			at[r.Seal.Path], parts = i, append(parts, nil)
		}
		parts[i] = append(parts[i], r)
	}
	return parts
}

// firstToolTime is the earliest time a tool row of this tree carries: when the recorder first ran here.
// Program rows, review-shard rows (the ones that carry a body hash) and another tree's rows do not count.
func firstToolTime(rows []record.ArtifactRow, root string) (ts string, ok bool) {
	for _, r := range rows {
		if !toolActor(r.Seal.Actor) || !thisTree(r, root) {
			continue
		}
		if _, review := r.Fields["body_sha"]; review {
			continue
		}
		if !ok || r.Seal.TS < ts {
			ts, ok = r.Seal.TS, true
		}
	}
	return ts, ok
}

// programNewest is, per path, the newest row one program left, at any root: a row the same program wrote
// in another clone attests the same tracked bytes.
func programNewest(rows []record.ArtifactRow, program string) map[string]record.ArtifactSeal {
	out := map[string]record.ArtifactSeal{}
	for _, r := range rows {
		if r.Seal.Actor == ProgramActor+program && r.Seal.Path != "" {
			out[r.Seal.Path] = r.Seal
		}
	}
	return out
}

// programLast is the last row one program left under either of two paths, at any root.
func programLast(rows []record.ArtifactRow, program, one, other string) (last record.ArtifactSeal) {
	for _, r := range rows {
		if r.Seal.Actor == ProgramActor+program && (r.Seal.Path == one || r.Seal.Path == other) {
			last = r.Seal
		}
	}
	return last
}

// attest compares a file's hash with its program row. have is "" for bytes that could not be read.
func attest(row record.ArtifactSeal, hasRow bool, have string) string {
	switch {
	case !hasRow:
		return AttestNone
	case have != "" && row.SHA256 == have:
		return AttestAttested
	}
	return AttestDiffers
}

// compare is the comparison of one sealed file with its newest row. have is "" for bytes that could not
// be read, which never match.
func compare(row record.ArtifactSeal, hasRow bool, have string) string {
	switch {
	case !hasRow:
		return StatusNone
	case have != "" && row.SHA256 == have:
		return StatusMatch
	}
	return StatusMismatch
}

// Holds says whether bytes a caller has read are the ones a file's row records, and gives their hash. A row that
// records no hash holds none.
func Holds(row record.ArtifactSeal, data []byte) (have string, same bool) {
	have = Sha(data)
	return have, compare(row, true, have) == StatusMatch
}

// writer names who left a row.
func writer(actor, agentID, tool string) string {
	if name, ok := strings.CutPrefix(actor, ProgramActor); ok {
		return "program " + name
	}
	if tool == "" {
		tool = "tool"
	}
	if agentID != "" {
		return fmt.Sprintf("agent %s (%s)", agentID, tool)
	}
	return fmt.Sprintf("the top-level session, which carries no agent_id (%s)", tool)
}

var (
	remedyReview = regexp.MustCompile(`(?s)^` + reviewTree + `.*/.*\.md$`)
	remedyRepair = regexp.MustCompile(`(?s)^` + planningName + `/s[0-9].*/shards/.*-repair-p.*/.*\.md$`)
	remedyShard  = sealedSet[0]
	remedyPart   = sealedSet[2]
	// A remediator's part: a file in a repair round's shard directory.
	remedyRepairPart = regexp.MustCompile(`(?s)^` + planningName + `/s[0-9].*/shards/[^/]*-repair(-p[0-9]*)?/[^/]*\.md$`)
)

// remedy says what clears a refusal. rel is the path from the state directory, or a review shard's from its
// worktree's root. shown is the path a command is given: a state comparison passes the path it read, which starts
// at the state directory, and a review comparison the path as its caller gave it. review.go passes "", for its rel
// is always a review shard's, whose branch prints no path.
func remedy(engine, actor, rel, shown string) string {
	if remedyReview.MatchString(rel) {
		return "re-dispatch the reviewer for that shard, which rewrites it with Write and marks it (a lead Write or Edit re-seals the bytes but leaves a shard last written by the top-level session, which is refused), and never amend a review shard through Bash"
	}
	if !remedyRepair.MatchString(rel) && remedyShard.MatchString(rel) && actor != ProgramActor+ProgramWait {
		return "re-dispatch the adversary for that shard, then merge again with `" + base.Command(MergeAdversarialVerb, "<the arguments of this round's merge>", "--rerun", "<shard>.md@<ISO>") + "` (a lead Write or Edit re-seals the bytes but leaves a shard last written by the top-level session, which the merge refuses), and never amend a join input through Bash"
	}
	if remedyPart.MatchString(rel) {
		return "re-dispatch the gate-adjudicator for that slice, which writes the file with Write and seals it again (a lead Edit re-seals the bytes but leaves a part the top-level session wrote, which the merge of the parts refuses), and never amend a gate file through Bash"
	}
	if name, ok := strings.CutPrefix(actor, ProgramActor); ok {
		if name == ProgramWait {
			// A remediator's part closes with a seat's mark, and a repair record, which is under no shards/,
			// with --repair.
			m := marker{Kind: markerSeat}
			switch {
			case remedyRepairPart.MatchString(rel):
				m.Seat = repairSeat
			case !remedyShard.MatchString(rel):
				m.Kind = markerRepair
			}
			return "restore the bytes with Edit, then run `" + markAgain(engine, shown, m) + "`, which re-seals it"
		}
		// The name in a row is no command. Nor is there one to give: the requirements verbs do not write a file anew,
		// and a join does not run again once the document it assembled has moved.
		return "restore its bytes with Edit, which seals them again"
	}
	return "restore the file with Write or Edit (which seals it again) or re-dispatch its writer, and never amend a join input through Bash"
}

func orWord(s, word string) string {
	if s == "" {
		return word
	}
	return s
}

// changedText is the sentence for a file whose bytes are not its newest row's. It does not name the file.
func changedText(row record.ArtifactSeal, have string) string {
	return fmt.Sprintf("changed after its last sealed write: the content seal %s wrote at %s records sha256 %s and the file is %s on disk, so its bytes came through a channel that records no seal (a Bash redirect, sed -i, perl -pi, a script's open for writing, git checkout)",
		writer(row.Actor, row.AgentID, row.Tool), orWord(row.TS, "<no ts>"), orWord(row.SHA256, "<none>"), orWord(have, "<unreadable>"))
}

// mismatchText is what a state-directory comparison says about a file that differs.
func mismatchText(engine string, row record.ArtifactSeal, have, rel, shown string) string {
	return changedText(row, have) + ", or a Write/Edit whose seal has not landed yet; re-run; " + remedy(engine, row.Actor, rel, shown)
}

// nearText is what the comparison says about a file that a row under a near path refuses. Writing the file again
// with other bytes than the row's does not clear it: that row stays the newest under its path.
func nearText(row record.ArtifactSeal, have string) string {
	return fmt.Sprintf("refused by the content seal %s wrote at %s for %q, a path that differs from this file's only in characters outside ASCII and where no other file stands, "+
		"so the row may be this file's: it records sha256 %s and the file is %s on disk; writing this file again does not clear it, unless with the bytes the row records: "+
		"have its writer write it under a path that differs in ASCII characters too, or put the other file back at its own path",
		writer(row.Actor, row.AgentID, row.Tool), orWord(row.TS, "<no ts>"), row.Path, orWord(row.SHA256, "<none>"), orWord(have, "<unreadable>"))
}

// worst is the answer for several files at once: a mismatch before a file with no row, before a match.
// Files outside the sealed set do not count; "" when no file was under seal.
func worst(statuses []string) string {
	rank := map[string]int{StatusMatch: 1, StatusNone: 2, StatusMismatch: 3}
	out := ""
	for _, s := range statuses {
		if rank[s] > rank[out] {
			out = s
		}
	}
	return out
}
