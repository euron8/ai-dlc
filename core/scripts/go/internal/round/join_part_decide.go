package round

import (
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What the join decides about ONE part from its bytes and the path it is filed at. The join's own loop over
// the parts and the part check both ask here, so a part is held to one reading.

// joinPartLabels are the three field labels a part must carry, in the order they are asked.
var joinPartLabels = [3]string{"disposition", "edit", "derivation"}

// joinPartLaneFiled: the path is `<x>-serial-repair-p<M>/lane-<n>.md`: a lane round's directory, as joinNameLaneOf reads
// its name, and a lane number of digits that does not open with 0.
func joinPartLaneFiled(filed string) bool {
	slash := joinLastIndex(filed, "/")
	if slash < 0 {
		return false
	}
	if _, _, ok := joinNameLaneOf(joinBase(filed[:slash])); !ok {
		return false
	}
	name := filed[slash+1:]
	const head, tail = "lane-", ".md"
	if !joinHasPrefix(name, head) || !joinHasSuffix(name, tail) || len(name) <= len(head)+len(tail) {
		return false
	}
	n := name[len(head) : len(name)-len(tail)]
	return joinDigits(n) && n[0] != '0'
}

// joinPartFields is the refusals of one part's fields: a code fence that nothing closes, then the three labels
// the convergence rule reads, then the check fields. name is the part's file name, filed the path it is filed
// at, has the label test. A lane part that carries none of the three labels and holds no entry in any spelling
// is not refused for them; it is refused for an open fence like any other part.
func joinPartFields(name, filed string, data []byte, deferOK bool, has func(label string, text []byte) bool) []string {
	var missing []string
	for _, l := range joinPartLabels {
		if !has(l, data) {
			missing = append(missing, l)
		}
	}
	if len(missing) == len(joinPartLabels) && joinPartLaneFiled(filed) && joinFieldEntryless(data) {
		missing = nil
	}
	var out []string
	if _, open := record.FenceLines(data); open > 0 {
		out = append(out, name+": line "+strconv.Itoa(open)+" opens a code fence that nothing closes, so every line below it is read as quoted text; close the fence")
	}
	for _, l := range missing {
		out = append(out, name+" has no '"+l+":' field as arm H reads it; the joined record would read structured on another part's labels")
	}
	return append(out, JoinChecksField(data, false, deferOK).Refusals(name)...)
}

// joinPartPlace is where a part lies, read from its path alone.
type joinPartPlace struct {
	InTree   bool   // the path is <state>/planning-artifacts/s<N>/shards/<dir>/<part>
	State    string // <state> as the path spells it; "." when the path opens at planning-artifacts
	Sprint   string // N, digits as written
	Dir      string // <dir>'s name
	Artifact string // <dir> names a repair round `<artifact>-repair-p<M>`: the artifact; else ""
	Party    bool   // the part is a party round's repair
}

// joinPartPlaceOf reads the place.
func joinPartPlaceOf(path string) joinPartPlace {
	dir := joinPathDir(path)
	shards := joinPathDir(dir)
	sprintDir := joinPathDir(shards)
	planning := joinPathDir(sprintDir)
	sprint := joinPathBase(sprintDir)
	if joinPathBase(shards) != "shards" || joinPathBase(planning) != "planning-artifacts" ||
		!joinHasPrefix(sprint, "s") || !joinDigits(sprint[1:]) {
		return joinPartPlace{}
	}
	p := joinPartPlace{InTree: true, State: joinPathDir(planning), Sprint: sprint[1:], Dir: joinPathBase(dir)}
	const mid = "-repair-p"
	if at := joinIndex(p.Dir, mid); at >= 0 && joinPartRoundNamed(p.Dir) {
		p.Artifact = p.Dir[:joinLastIndex(p.Dir, mid)]
		p.Party = p.Artifact != "" && JoinPartyName(p.Artifact)
	} else {
		p.Party = JoinPartyName(p.Dir)
	}
	return p
}

// joinPartRoundNamed: the name holds `-repair-p` with a digit straight after it.
func joinPartRoundNamed(name string) bool {
	const mid = "-repair-p"
	for i := 0; i+len(mid) < len(name); i++ {
		if name[i:i+len(mid)] == mid && base.IsDigitC(name[i+len(mid)]) {
			return true
		}
	}
	return false
}

// joinPartUnwritten is the cited tokens no written path answers to: a token and a path answer to each other
// when they are equal or when either one is the other's ending after a slash. Each token is given once, in
// the order cited.
func joinPartUnwritten(written, cited []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range cited {
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		found := false
		for _, p := range written {
			if p != "" && (p == t || joinHasSuffix(p, "/"+t) || joinHasSuffix(t, "/"+p)) {
				found = true
				break
			}
		}
		if !found {
			out = append(out, t)
		}
	}
	return out
}

// joinPartUnwrittenText is the refusal for one such token.
func joinPartUnwrittenText(name, token, ledger string) string {
	return name + " cites " + token + " on an edit: line, and no row of the write ledger " + ledger +
		" names that file, by any agent at any time; the join refuses the same token as UNWRITTEN. Every <name>.md/.json/.jsonl/.yaml/.yml/.txt/.csv token on an edit: line is read as a file this part edited, a note's prose included: cite only files written with Edit, Write or MultiEdit, and move any other file name off the edit: line. Where a session of another checkout wrote the file, its row is in that checkout's ledger, which is not read here: an agent dispatched by a session that works in the checkout of the ledger named above writes the file's present bytes again with Write, then this check is run again. That write is recorded only for an agent, not for a top-level session, and only where that checkout's state directory holds pipeline-snapshot.md"
}
