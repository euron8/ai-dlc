package round

import (
	"fmt"
	"sort"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: JoinWritesVerb, Usage: "<agent-id> [--since YYYY-MM-DDTHH:MM:SSZ]", Run: JoinWrites})
}

// joinWritesNotCovered is the line that closes every answer: what the write ledger cannot see.
const joinWritesNotCovered = "not covered: Bash writes, and writes outside planning-artifacts/, specs/s<N>/, gate-adjudication part files and sections-split documents"

// JoinWrites prints every path the write ledger records for one agent, each once, in byte order, then the
// line saying what the ledger cannot see. An id that no write row carries is said on a line of its own: the
// ledger cannot tell an agent that wrote nothing from an id that is no agent's. A ledger that cannot be
// read, or that holds a line which is no JSON object, is Exit 2: it is never read as "no writes".
// Values["paths"] is how many paths were printed.
func JoinWrites(w base.World, args []string) base.Result {
	id, since, ok := joinWritesArgs(args)
	if !ok {
		return base.Usage(w, JoinWritesVerb)
	}
	if !joinWritesID(id) {
		return joinRefuse(w, "REFUSED: %s needs an agent id of letters, digits, _ and - (got '%s')", JoinWritesVerb, id)
	}
	if since != "" && !joinISO(since) {
		return joinRefuse(w, "REFUSED: --since must be YYYY-MM-DDTHH:MM:SSZ (got '%s')", since)
	}
	led := record.ArtifactWrites(w)
	switch led.Answer {
	case record.ArtifactAbsent:
	case record.ArtifactOK:
	case record.ArtifactUnparseable:
		return joinRefuse(w, "REFUSED: the write ledger %s does not parse as JSON lines", record.ArtifactLedgerPath(w))
	default:
		return joinRefuse(w, "REFUSED: the write ledger %s is not readable", record.ArtifactLedgerPath(w))
	}
	rows := joinWritesRows(led.Rows)
	paths := joinWritesOf(rows, id, since)
	for _, p := range paths {
		fmt.Fprintln(w.Stdout, base.ShownName(p))
	}
	if !joinWritesKnown(rows, id) {
		fmt.Fprintf(w.Stdout, "no write row for agent %s: it made no write these rows cover, or this is not the id its Agent result returned\n", id)
	}
	fmt.Fprintln(w.Stdout, joinWritesNotCovered)
	return base.Result{Values: map[string]string{"paths": fmt.Sprint(len(paths))}}
}

// joinWritesRows takes from the ledger what the decision reads.
func joinWritesRows(rows []record.ArtifactRow) []joinWritesRow {
	out := make([]joinWritesRow, 0, len(rows))
	for _, r := range rows {
		if r.Kind != "artifact-write" {
			continue
		}
		out = append(out, joinWritesRow{
			Agent: string(r.Fields["agent_id"]), Path: string(r.Fields["path"]), TS: string(r.Fields["ts"]),
		})
	}
	return out
}

// joinWritesRow is one write row: each field as the ledger's JSON spells it, "" for a key that is absent.
type joinWritesRow struct{ Agent, Path, TS string }

// joinWritesOf is the paths of one agent's rows at or after since ("" for every row), each once, in byte order.
func joinWritesOf(rows []joinWritesRow, id, since string) []string {
	seen := map[string]bool{}
	var out []string
	for _, r := range rows {
		agent, isText := joinJSONText(r.Agent)
		if !isText || agent != id {
			continue
		}
		path, isText := joinJSONText(r.Path)
		if !isText {
			continue
		}
		if since != "" && !joinWritesAtOrAfter(r.TS, since) {
			continue
		}
		if !seen[path] {
			seen[path] = true
			out = append(out, path)
		}
	}
	sort.Strings(out)
	return out
}

// joinWritesKnown: some write row carries the id, whatever its path and time.
func joinWritesKnown(rows []joinWritesRow, id string) bool {
	for _, r := range rows {
		if agent, isText := joinJSONText(r.Agent); isText && agent == id {
			return true
		}
	}
	return false
}

// joinWritesAtOrAfter: the row's time, as JSON, is not before since. A time that is text is compared as
// text. A list or an object is kept: a row is dropped only on a time that reads as earlier.
func joinWritesAtOrAfter(ts, since string) bool {
	if t, isText := joinJSONText(ts); isText {
		return t >= since
	}
	return len(ts) > 0 && (ts[0] == '[' || ts[0] == '{')
}

// joinWritesID: at least one byte, every byte a letter, a digit, _ or -.
func joinWritesID(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !(base.IsAlnumC(s[i]) || s[i] == '_' || s[i] == '-') {
			return false
		}
	}
	return true
}

// joinWritesArgs reads `<agent-id> [--since ISO]`, the two in either order.
func joinWritesArgs(args []string) (id, since string, ok bool) {
	haveID := false
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--since":
			if i+1 >= len(args) || since != "" {
				return "", "", false
			}
			since = args[i+1]
			if since == "" {
				return "", "", false
			}
			i++
		case haveID:
			return "", "", false
		default:
			id, haveID = args[i], true
		}
	}
	return id, since, haveID
}
