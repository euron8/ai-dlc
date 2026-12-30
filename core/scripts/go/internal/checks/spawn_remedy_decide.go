package checks

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The classes of violation a row of the spawn ledger can carry.
const (
	SpawnClassUnread = "unread" // the role's file was not readable
	SpawnClassCite   = "cite"   // no role contract reached the teammate
	SpawnClassTier   = "tier"   // it ran on another model than its role's pin
	SpawnClassEffort = "effort" // it ran at another effort than the one bound
	SpawnClassShard  = "shard"  // an invented serial exception
	SpawnClassCover  = "cover"  // the one cross reviewer's brief leaves out a part
)

// spawnRemediable are the classes a later dispatch of the same role can clear.
var spawnRemediable = []string{SpawnClassCite, SpawnClassShard, SpawnClassCover}

// spawnInvalidShard is the shard value of a brief that named an exception outside the four.
const spawnInvalidShard = "invalid-exception"

// SpawnShardRoles are the roles whose dispatch owes a shard line, party seats aside.
func SpawnShardRoles() []string {
	return []string{"adversary", "remediator", "gate-adjudicator", "analyst", "code-reviewer", "code-reviewer-escalated", "qa"}
}

// spawnSeatLine opens, at the start of a line, the role file of a party seat.
const spawnSeatLine = "The lead spawns you as a party-mode persona"

// spawnIsSeat says whether a role file's text declares a party seat.
func spawnIsSeat(text string) bool {
	return strings.HasPrefix(text, spawnSeatLine) || strings.Contains(text, "\n"+spawnSeatLine)
}

var (
	spawnOneCross  = regexp.MustCompile(`^cross/([0-9]+) g1/1 `)
	spawnShardPart = regexp.MustCompile(`^([0-9]+/[0-9]+|cross/[0-9]+) `)
)

// spawnCoverMost is how many missing parts are written out before the list ends in "...".
const spawnCoverMost = 1000

// SpawnCoverMissing is the parts of 1..K that a one-cross shard value, `cross/<K> g1/1 <ordinals>`, does not
// name, joined by commas; "" when it names them all, and for any other shard value. The ordinals are the
// longest run of digits, commas, blanks and tabs after `g1/1 `; one bad item in it and every part is missing.
// A K of 0 names no partition, and its answer is "0".
func SpawnCoverMissing(shard string) string {
	m := spawnOneCross.FindStringSubmatch(shard)
	if m == nil {
		return ""
	}
	k, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		k = 1<<63 - 1 // more digits than a number holds
	}
	if k == 0 {
		return "0"
	}
	list := shard[len(m[0]):]
	end := 0
	for end < len(list) && (list[end] >= '0' && list[end] <= '9' || list[end] == ',' || list[end] == ' ' || list[end] == '\t') {
		end++
	}
	named := map[string]bool{}
	for _, item := range strings.Split(list[:end], ",") {
		item = strings.TrimLeft(strings.Trim(item, " \t"), "0")
		if item == "" || strings.ContainsAny(item, " \t") {
			named = nil
			break
		}
		named[item] = true
	}
	var missing []string
	for i := int64(1); ; i++ {
		if n := strconv.FormatInt(i, 10); !named[n] {
			missing = append(missing, n)
		}
		if i == k {
			break
		}
		if len(missing) == spawnCoverMost {
			missing = append(missing, "...")
			break
		}
	}
	return strings.Join(missing, ",")
}

// spawnGuard says whether the dispatch guard wrote the row: only its rows carry a number under v.
func spawnGuard(r record.SpawnRow) bool { return spawnIsNumber(r.Fields["v"]) }

func spawnIsNumber(raw json.RawMessage) bool {
	return len(raw) > 0 && (raw[0] == '-' || raw[0] >= '0' && raw[0] <= '9')
}

// spawnOfSprint says whether a row's sprint field is the integer n, written as one.
func spawnOfSprint(fields map[string]json.RawMessage, n int64) bool {
	return string(fields["sprint"]) == strconv.FormatInt(n, 10)
}

// spawnSprintNear is an error when a row's sprint field is a number that comes to n and is not written as the
// integer: whether the row is of the sprint cannot be told.
func spawnSprintNear(rows []record.SpawnRow, n int64) error {
	for _, r := range rows {
		raw := r.Fields["sprint"]
		if !spawnIsNumber(raw) || spawnOfSprint(r.Fields, n) {
			continue
		}
		if f, err := strconv.ParseFloat(string(raw), 64); err == nil && f == float64(n) {
			return checksErrorf("line %d cannot be judged: sprint %s is not the integer %d", r.Line, raw, n)
		}
	}
	return nil
}

var (
	spawnNumberText = regexp.MustCompile("^[ \t\n\v\f\r]*([-+]?(?:[0-9]+\\.?[0-9]*|\\.[0-9]+)(?:[eE][-+]?[0-9]+)?)[ \t\n\v\f\r]*$")
	spawnHexText    = regexp.MustCompile("^[ \t\n\v\f\r]*([-+]?0[xX](?:[0-9a-fA-F]+\\.?[0-9a-fA-F]*|\\.[0-9a-fA-F]+))([pP][-+]?[0-9]+)?[ \t\n\v\f\r]*$")
	spawnWordNumber = regexp.MustCompile("^[ \t\n\v\f\r]*(?:([-+])[iI][nN][fF](?:[iI][nN][iI][tT][yY])?|[-+]?[nN][aA][nN](?:\\([0-9A-Za-z_]*\\))?)[ \t\n\v\f\r]*$")
)

// spawnNumber is the number a text spells, a NaN or an infinity with its sign included; ok is false for one that
// spells none.
func spawnNumber(s string) (n float64, ok bool) {
	if m := spawnNumberText.FindStringSubmatch(s); m != nil {
		n, _ = strconv.ParseFloat(m[1], 64) // out of range is an infinity, and equals the next one
		return n, true
	}
	if m := spawnHexText.FindStringSubmatch(s); m != nil {
		if m[2] == "" {
			m[2] = "p0"
		}
		n, _ = strconv.ParseFloat(m[1]+m[2], 64)
		return n, true
	}
	if m := spawnWordNumber.FindStringSubmatch(s); m != nil {
		switch m[1] {
		case "+":
			return math.Inf(1), true
		case "-":
			return math.Inf(-1), true
		}
		return math.NaN(), true
	}
	return 0, false
}

// spawnSameWord says whether two names cannot be told apart: they are one text, or one number however it is
// written, or two numbers of which one is a NaN, or differ only in bytes outside ASCII.
func spawnSameWord(a, b string) bool {
	if spawnPlain(a) == spawnPlain(b) {
		return true
	}
	x, xok := spawnNumber(a)
	y, yok := spawnNumber(b)
	return xok && yok && !(x < y || x > y)
}

// spawnRowBad says why a row the guard wrote cannot be judged: a field a rule compares holds something other
// than its kind of value. "" when it can. The remediates field is not looked at: a bad one clears nothing.
func spawnRowBad(r record.SpawnRow) string {
	for _, k := range []string{"name", "role", "model_bound", "model_requested", "model_pinned", "tier_pinned", "effort_bound", "tool_use_id", "shard"} {
		if _, err := spawnJSONText(r.Fields[k]); err != nil {
			return k + " " + err.Error()
		}
	}
	if strings.Contains(r.Role, " ") {
		return "role holds a blank"
	}
	if strings.Contains(r.ToolUseID, `\`) {
		return "tool_use_id holds a backslash"
	}
	if r.Shard != spawnInvalidShard && strings.HasPrefix(spawnPlain(r.Shard), spawnInvalidShard) {
		return "shard " + strconv.Quote(r.Shard) + " is neither a shard nor " + spawnInvalidShard
	}
	for _, k := range []string{"role_contract_cited", "role_file_readable", "definition_bound"} {
		switch string(r.Fields[k]) {
		case "", "null", "true", "false":
		default:
			return k + " is neither true nor false"
		}
	}
	return ""
}

// spawnCheckRows refuses a ledger that holds a row of the sprint nothing can judge.
func spawnCheckRows(rows []record.SpawnRow, sprint int64) error {
	if err := spawnSprintNear(rows, sprint); err != nil {
		return err
	}
	for _, r := range rows {
		if !spawnGuard(r) || !spawnOfSprint(r.Fields, sprint) {
			continue
		}
		if why := spawnRowBad(r); why != "" {
			return checksErrorf("line %d cannot be judged: %s", r.Line, why)
		}
	}
	return nil
}

// spawnRemedy is one violating row and class that a later row cleared. V and R are places in the rows given.
type spawnRemedy struct {
	Class string
	V, R  int
	Key   string // how V is named: its tool use id, or its name
}

// spawnRemedyRefused is a row that names a remedy target and clears nothing.
type spawnRemedyRefused struct {
	R      int
	Reason string
}

// spawnRemedies is what the rows of one sprint say about remedies.
type spawnRemedies struct {
	Done    []spawnRemedy
	Pending []spawnRemedy // R has not been shown to have run; no Class
	Refused []spawnRemedyRefused
}

// cleared says whether one class of one row was cleared.
func (s spawnRemedies) cleared(class string, v int) bool {
	for _, d := range s.Done {
		if d.V == v && d.Class == class {
			return true
		}
	}
	return false
}

// spawnOwes says whether a row violates one of the classes that can be cleared.
func spawnOwes(class string, r record.SpawnRow, declared, shardable []string) bool {
	switch class {
	case SpawnClassCite:
		return !r.RoleContractCited && SpawnRowInScope(declared, r.Role, false)
	case SpawnClassShard:
		return r.Role != "" && spawnHas(shardable, r.Role) && r.Shard == spawnInvalidShard
	case SpawnClassCover:
		return r.Role != "" && spawnHas(shardable, r.Role) && SpawnCoverMissing(r.Shard) != ""
	}
	return false
}

// spawnCleanOn says whether a row is itself clean on a class it is meant to clear.
func spawnCleanOn(class string, r record.SpawnRow) bool {
	switch class {
	case SpawnClassCite:
		return r.RoleContractCited && string(r.Fields["role_file_readable"]) != "false"
	case SpawnClassShard:
		return spawnShardPart.MatchString(r.Shard) && SpawnCoverMissing(r.Shard) == ""
	case SpawnClassCover:
		return spawnOneCross.MatchString(r.Shard) && SpawnCoverMissing(r.Shard) == ""
	}
	return false
}

// spawnRemedyTarget reads a row's remediates field. named is false for a row that names no target.
func spawnRemedyTarget(r record.SpawnRow) (target string, named bool, bad string) {
	if r.Has("remediates_invalid") {
		if r.RemediatesInvalid != "" {
			return "", true, "invalid: " + strconv.Quote(r.RemediatesInvalid)
		}
		return "", true, "invalid"
	}
	if !r.Has("remediates") {
		return "", false, ""
	}
	target, err := spawnJSONText(r.Fields["remediates"])
	if err != nil {
		return "", true, "invalid: it " + err.Error()
	}
	if string(r.Fields["remediates"]) == "null" {
		return "", true, "invalid: it is not text"
	}
	return target, target != "", ""
}

// spawnRemedyJoin decides which violations of a sprint a later dispatch cleared. A dispatch clears a class of
// the one earlier row it names (by tool use id, or by a name only one violating row has) when it is of the
// same sprint and role, is clean on that class itself, and its teammate is among ran, the tool use ids of
// teammates that ended.
func spawnRemedyJoin(rows []record.SpawnRow, sprint int64, declared, shardable []string, ran map[string]bool) spawnRemedies {
	var out spawnRemedies
	ours := make([]bool, len(rows))
	byID := map[string]int{}
	for i, r := range rows {
		if !spawnGuard(r) {
			continue
		}
		ours[i] = spawnOfSprint(r.Fields, sprint)
		if r.ToolUseID != "" {
			byID[r.ToolUseID] = i
		}
	}
	owes := func(i int) bool {
		for _, c := range spawnRemediable {
			if spawnOwes(c, rows[i], declared, shardable) {
				return true
			}
		}
		return false
	}
	for j, r := range rows {
		if !ours[j] {
			continue
		}
		target, named, bad := spawnRemedyTarget(r)
		if !named {
			continue
		}
		refuse := func(why string) { out.Refused = append(out.Refused, spawnRemedyRefused{R: j, Reason: why}) }
		if bad != "" {
			refuse(bad)
			continue
		}
		if r.ToolUseID == "" {
			refuse("it records no tool_use_id, so it cannot be shown to have run")
			continue
		}
		if !spawnPrintable(target) {
			refuse("it names its target in text that is not plain ASCII; name the tool_use_id")
			continue
		}
		v, hits := -1, 0
		if i, ok := byID[target]; ok && ours[i] {
			v, hits = i, 1
		} else {
			for i := range rows {
				if ours[i] && spawnSameWord(rows[i].Name, target) && owes(i) {
					hits++
					if rows[i].Name == target {
						v = i
					}
				}
			}
		}
		switch {
		case hits > 1:
			refuse("the name is that of more than one violating row, or cannot be told from another's; name the tool_use_id")
			continue
		case v < 0 || !owes(v):
			refuse("it names no violation of this sprint that a dispatch can clear")
			continue
		case rows[v].Role != r.Role:
			refuse("the row it names is of another role")
			continue
		case v >= j:
			refuse("the row it names is not an earlier one")
			continue
		}
		key := rows[v].ToolUseID
		if key == "" {
			key = rows[v].Name
		}
		var classes []string
		for _, c := range spawnRemediable {
			if spawnOwes(c, rows[v], declared, shardable) && spawnCleanOn(c, r) {
				classes = append(classes, c)
			}
		}
		if len(classes) == 0 {
			refuse("it is itself not clean on that row's class")
			continue
		}
		if !ran[r.ToolUseID] {
			out.Pending = append(out.Pending, spawnRemedy{V: v, R: j, Key: key})
			continue
		}
		for _, c := range classes {
			out.Done = append(out.Done, spawnRemedy{Class: c, V: v, R: j, Key: key})
		}
	}
	return out
}
