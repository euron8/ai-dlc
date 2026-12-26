package round

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/record"
)

// One agent can reach the write ledger under a second id. A row of A on a file B also wrote is B's only when
// the row names a tool use, all of B's rows there are of the row's session, A has no transcript of its own,
// B's transcript holds exactly one use with that id and it is an edit of that file, and A wrote nothing else.

// joinWrAliasUse asks what the transcript at Path holds of the tool use ID.
type joinWrAliasUse struct{ Path, ID string }

// joinWrAliasFound is what it holds: the uses, and how many lines or uses naming the id could not be read.
type joinWrAliasFound struct {
	Uses   []record.JoinTranscriptUse
	Unread int
}

// joinWrAliasSeen is what the transcripts say: Own by transcript path, whether the file is there; Uses by
// question. A transcript that is not there holds nothing.
type joinWrAliasSeen struct {
	Own  map[string]bool
	Uses map[joinWrAliasUse]joinWrAliasFound
}

// joinWrBeside is a teammate's file beside the session at transcript.
func joinWrBeside(transcript, agent, suffix string) string {
	return strings.TrimSuffix(transcript, ".jsonl") + "/subagents/agent-" + agent + suffix
}

// joinWrAliasRow is the first row of an agent on a file; named takes the first that names a tool use.
func joinWrAliasRow(rows []joinWrRow, path, agent string, named bool) (joinWrRow, bool) {
	for _, r := range rows {
		if r.Path == path && r.Agent == agent && (!named || r.ToolID != "") {
			return r, true
		}
	}
	return joinWrRow{}, false
}

func joinWrAliasCount(rows []joinWrRow, agent string) (n int) {
	for _, r := range rows {
		if r.Agent == agent {
			n++
		}
	}
	return n
}

// joinWrAliasAsks lists what must be read before the rule can be judged: only for files with two or more
// writers, and only for rows that name a tool use and a transcript.
func joinWrAliasAsks(rows []joinWrRow) (own []string, uses []joinWrAliasUse) {
	owns := joinWrOwns(rows)
	for _, f := range joinWrShared(owns) {
		ws := joinWrWriters(owns, f)
		for _, a := range ws {
			for _, named := range []bool{false, true} {
				r, ok := joinWrAliasRow(rows, f, a, named)
				if !ok || r.ToolID == "" || r.Transcript == "" {
					continue
				}
				own = joinWrAdd(own, joinWrBeside(r.Transcript, a, ".jsonl"))
				for _, b := range ws {
					if q := (joinWrAliasUse{joinWrBeside(r.Transcript, b, ".jsonl"), r.ToolID}); !slices.Contains(uses, q) {
						uses = append(uses, q)
					}
				}
			}
		}
	}
	return own, uses
}

// joinWrAliasOf is the writer whose write the row is, "" for none.
func joinWrAliasOf(rows []joinWrRow, r joinWrRow, writers []string, seen joinWrAliasSeen, spell joinWrSpell) string {
	if r.ToolID == "" || r.Session == "" || r.Transcript == "" || r.OwnTranscript != "false" ||
		joinWrAliasCount(rows, r.Agent) != 1 || seen.Own[joinWrBeside(r.Transcript, r.Agent, ".jsonl")] {
		return ""
	}
	for _, b := range writers {
		if b == r.Agent || slices.ContainsFunc(rows, func(o joinWrRow) bool {
			return o.Path == r.Path && o.Agent == b && o.Session != r.Session
		}) {
			continue
		}
		got := seen.Uses[joinWrAliasUse{joinWrBeside(r.Transcript, b, ".jsonl"), r.ToolID}]
		if len(got.Uses) != 1 || got.Unread > 0 {
			continue
		}
		use := got.Uses[0]
		if (use.Name == "Edit" || use.Name == "Write" || use.Name == "MultiEdit") && spell.Tool(joinWrEscape(use.FilePath)) == r.Path {
			return b
		}
	}
	return ""
}

// joinWrAlias takes out each row that is another writer's write under a second id, one such writer a file, and
// names it. A file that still has two or more writers is refused with the evidence of every row that carries any.
func joinWrAlias(rows []joinWrRow, seen joinWrAliasSeen, spell joinWrSpell) (kept []joinWrRow, lines, refusals []string) {
	owns := joinWrOwns(rows)
	drop := map[joinWrOwn]bool{}
	for _, f := range joinWrShared(owns) {
		ws := joinWrWriters(owns, f)
		for _, a := range ws {
			r, _ := joinWrAliasRow(rows, f, a, false)
			b := joinWrAliasOf(rows, r, ws, seen, spell)
			if b == "" {
				continue
			}
			drop[joinWrOwn{f, a}] = true
			lines = append(lines, fmt.Sprintf("alias: %[1]s's row on %[2]s (%[3]s, tool_use_id %[4]s) is %[5]s's write; its one tool_use with that id is in %[6]s and %[1]s has no transcript",
				a, f, r.TS, r.ToolID, b, joinWrBeside(r.Transcript, b, ".jsonl")))
			break
		}
	}
	for _, r := range rows {
		if !drop[joinWrOwn{r.Path, r.Agent}] {
			kept = append(kept, r)
		}
	}
	owns = joinWrOwns(kept)
	for _, f := range joinWrShared(owns) {
		ws := joinWrWriters(owns, f)
		for _, a := range ws {
			if r, ok := joinWrAliasRow(kept, f, a, true); ok {
				refusals = append(refusals, joinWrAliasNot(r, joinWrAliasCount(kept, a), ws, seen))
			}
		}
	}
	return kept, lines, refusals
}

// joinWrAliasNot states the evidence of a row that is no alias.
func joinWrAliasNot(r joinWrRow, count int, writers []string, seen joinWrAliasSeen) string {
	own, held := "no transcript_path recorded", "none"
	if r.Transcript != "" {
		at := joinWrBeside(r.Transcript, r.Agent, ".jsonl")
		if own = "absent (agent_transcript " + r.OwnTranscript + " at write time)"; seen.Own[at] {
			own = "exists (" + at + ")"
		}
		var by []string
		for _, b := range writers {
			at := joinWrBeside(r.Transcript, b, ".jsonl")
			if n := len(seen.Uses[joinWrAliasUse{at, r.ToolID}].Uses); n > 0 {
				by = append(by, fmt.Sprintf("%s (%d block(s))", at, n))
			}
		}
		if held = strings.Join(by, ", "); held == "" {
			held = "no writer's transcript"
		}
	}
	return fmt.Sprintf("%[1]s: %[2]s's row at %[3]s is not an alias of another writer (tool_use_id %[4]s; %[2]s's transcript %[5]s; %[2]s has %[6]d row(s) in the file set; the id is held by %[7]s)",
		r.Path, r.Agent, r.TS, r.ToolID, own, count, held)
}
