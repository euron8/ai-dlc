package hooks

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

var remedAgentIDRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_@.:-]*$`)

// remedAgentID says whether a word has the shape of an agent's id: at least 8 characters, one of them a digit.
func remedAgentID(id string) bool {
	return len(id) >= 8 && strings.ContainsAny(id, "0123456789") && remedAgentIDRE.MatchString(id)
}

// remedRepairClaim reads one repair record for one pass. A record that does not hold the pass's nonce is not
// about it: ok is false and why is "". Otherwise why says what is missing. The agent id is still to be found in
// the transcript.
func remedRepairClaim(file string, text []byte, owed remedOwed) (id, why string, ok bool) {
	if !bytes.Contains(text, []byte(owed.Stem)) {
		return "", "", false
	}
	file = base.ShownName(file)
	if bad := remedRecordOdd(text); bad != "" {
		return "", file + ": " + bad, false
	}
	id = round.ConvRepairValue("remediator_agent_id", text)
	if id == "" {
		return "", file + ": no remediator_agent_id", false
	}
	if !remedAgentID(id) {
		return "", file + ": remediator_agent_id '" + base.ShownName(id) + "' is not an agent id; a passing id is one token of at least 8 characters carrying a digit, letters/digits/_@.:- only, first character a letter or digit: the teammate name the remediator was dispatched under (e.g. remediator-s322-gate3) or the agentId the spawn returned; the bare role name remediator does not pass (.claude/team-roles/remediator.md)", false
	}
	named := map[string]bool{}
	for _, c := range round.ConvRepairList("repaired_checks", text) {
		named[c] = true
	}
	for _, c := range owed.Checks {
		if named[c] {
			return id, "", true
		}
	}
	return "", file + ": repaired_checks names none of the live FAILs (" + strings.Join(owed.Checks, " ") + ")", false
}

// remedRecordOdd says why readers disagree on a record's fields, "" when they do not: a byte that is no UTF-8 or a
// NUL ends the text for some, and a label after a space only some take for one opens its line for those alone.
func remedRecordOdd(text []byte) string {
	if !utf8.Valid(text) {
		return "the record is not UTF-8 text"
	}
	if bytes.IndexByte(text, 0) >= 0 {
		return "the record holds a NUL"
	}
	for _, l := range bytes.Split(text, []byte("\n")) {
		if m := remedLabelRE.FindSubmatch(l); m != nil && bytes.ContainsFunc(m[1], func(r rune) bool { return r >= 0x80 }) {
			return "the label " + string(m[2]) + " stands after a space that is not a plain one"
		}
	}
	return ""
}

// remedLabelRE is a line that opens with a label of a repair record, after any space at all.
var remedLabelRE = regexp.MustCompile("^([\\s\\v\\x{85}\\x{feff}\\p{Z}*_`-]*)(remediator_agent_id|repaired_checks)[*_`]*:")

// remedShows says whether a transcript holds an agent's id on a line that is UTF-8 text. On a line that is not, some
// readers do not find the id.
func remedShows(transcript []byte, id string) bool {
	for {
		at := bytes.Index(transcript, []byte(id))
		if at < 0 {
			return false
		}
		line, rest, _ := bytes.Cut(transcript[at:], []byte("\n"))
		if utf8.Valid(transcript[bytes.LastIndexByte(transcript[:at], '\n')+1 : at+len(line)]) {
			return true
		}
		transcript = rest
	}
}

// remedOlderSprint says whether a directory s<digits> is of a sprint before the pass's own. A name of another
// shape, and a pass whose sprint is not known, are not older.
func remedOlderSprint(dir, sprint string) bool {
	d, ok := strings.CutPrefix(dir, "s")
	if !ok || !remedDigits(d) || !remedDigits(sprint) {
		return false
	}
	d, sprint = strings.TrimLeft(d, "0"), strings.TrimLeft(sprint, "0")
	return len(d) < len(sprint) || len(d) == len(sprint) && d < sprint
}

func remedDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsDigitC(s[i]) {
			return false
		}
	}
	return s != ""
}

// remedRepairName says whether a file name is a repair record's: gate-*repair*.md.
func remedRepairName(n string) bool {
	rest, ok := strings.CutPrefix(n, "gate-")
	if !ok {
		return false
	}
	rest, ok = strings.CutSuffix(rest, ".md")
	return ok && strings.Contains(rest, "repair")
}

// remedOlderNote says how many sprint directories were left out of the search.
func remedOlderNote(dirs int, stem, sprint string) string {
	stem = base.ShownName(stem)
	return fmt.Sprintf("older sprint directories not searched: %d, because gate pass %s belongs to sprint %s; a repair record for it counts under planning-artifacts/s%s/ or a later sprint's directory, or at gate-adjudication/%s.repair.md", dirs, stem, sprint, sprint, stem)
}

// remedAuthRead is what an authorization file claims: the operator's words with their time, or the id of a
// timed decision; both "" when it claims nothing.
type remedAuthRead struct{ Words, Timed string }

var (
	remedAuthRE  = regexp.MustCompile(`^[ \t\v\f\r]*operator_authorization:[ \t\v\f\r]*(.*)$`)
	remedAuthOdd = regexp.MustCompile(`^[\s\v\x{85}\p{Z}]*operator_authorization:`)
	remedTimedRE = regexp.MustCompile(`^[ \t\v\f\r]*timed_decision:[ \t\v\f\r]*(DP-[0-9]+-[0-9]+)[ \t\v\f\r]*$`)
)

// remedAuthOf reads an authorization file. The first operator_authorization line decides, and only one with
// nothing after it gives way to a timed_decision line. A file that is not text claims nothing, and neither does
// one whose operator_authorization line opens with a space that only some readers take for one.
func remedAuthOf(data []byte) remedAuthRead {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return remedAuthRead{}
	}
	lines := strings.Split(string(data), "\n")
	for _, l := range lines {
		if m := remedAuthRE.FindStringSubmatch(l); m != nil {
			if m[1] != "" {
				return remedAuthRead{Words: m[1]}
			}
			break
		}
		if remedAuthOdd.MatchString(l) {
			return remedAuthRead{}
		}
	}
	for _, l := range lines {
		if m := remedTimedRE.FindStringSubmatch(l); m != nil {
			return remedAuthRead{Timed: m[1]}
		}
	}
	return remedAuthRead{}
}

// remedLift is what a search for lifts found: every owed pass lifted, or the first that was not and why.
type remedLift struct {
	How  []string // "<pass> (<checks>): <record>", for each pass lifted
	Why  string   // for the first pass not lifted
	Miss bool
	Late bool
}

func (l *remedLift) lifted(o remedOwed, by string) {
	l.How = append(l.How, base.ShownName(o.Stem)+" ("+strings.Join(o.Checks, " ")+"): "+base.ShownName(by))
}

func (l *remedLift) missed(why string) {
	if !l.Miss {
		l.Miss, l.Why = true, why
	}
}

// remedGateFile is a record beside the verdicts, named for a pass.
func remedGateFile(stem, kind string) string {
	return record.OutputName + "/" + remedGateDir + stem + "." + kind + ".md"
}
