package round

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// joinRulingCite is the `- ruling:` cite of one operator-ruling entry.
type joinRulingCite struct {
	File, Part string // the file read; the shard marker above the entry, or File above the first
	Entry      string // the entry's heading
	Cite       string
	ID         string // the entry's finding id
	Other      string // another entry of the same part with that id; "" for none
	Record     bool   // read from a joined record, not from a part
}

type joinRulingForm int

const (
	joinRulingNone    joinRulingForm = iota // no cite
	joinRulingBad                           // none of the three forms
	joinRulingRequest                       // the time of an operator request
	joinRulingAnswer                        // the hash of an operator answer
	joinRulingTimed                         // a timed decision's id
)

var (
	joinRulingTimedRe = regexp.MustCompile(`^DP-([0-9]+)-[0-9]+$`)
	joinRulingISORe   = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	joinRulingHexRe   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	joinRulingSlotRe  = regexp.MustCompile(`/planning-artifacts/s([0-9]+)/shards/[^/]+$`)
)

const joinRulingWords = "the operator's words ('- ruling: <ISO>' or '- ruling: <sha256>')"

// joinRulingRead says what a cite names, and the cite without its `SHA256:` label. A timed decision's id
// takes no label.
func joinRulingRead(cite string) (joinRulingForm, string) {
	c, labelled := strings.CutPrefix(cite, "SHA256:")
	c = strings.TrimLeft(c, base.Blanks)
	switch {
	case c == "":
		return joinRulingNone, ""
	case joinRulingTimedRe.MatchString(c):
		if labelled {
			return joinRulingBad, cite
		}
		return joinRulingTimed, c
	case joinRulingISORe.MatchString(c):
		return joinRulingRequest, c
	case joinRulingHexRe.MatchString(c):
		return joinRulingAnswer, c
	}
	return joinRulingBad, c
}

// joinRulingHolds says whether a history's entries have what a cite names, whole: a time is the heading of a
// typed request, a hash is a field line of an entry. A malformed entry holds nothing; damaged says that only such
// an entry has what the cite names.
func joinRulingHolds(entries []record.DecHistEntry, form joinRulingForm, cite string) (held, damaged bool) {
	for _, e := range entries {
		named := form == joinRulingRequest && e.Heading == cite+" -- (typed)" ||
			form == joinRulingAnswer && slices.Contains(e.Fields, "- SHA256: "+cite)
		switch {
		case named && !e.Malformed:
			return true, false
		case named:
			damaged = true
		}
	}
	return false, damaged
}

// joinRulingWhere names the record a timed decision must be bound to: `<record>/<part>`, or `<record>.md` for
// an entry of a record under no shard marker. dir is the directory a part lies in, sprint the round's ("" when
// the caller named none). A part under a sprint's shard directory takes its sprint from there. refusal is why the
// decision cannot be asked about.
func joinRulingWhere(c joinRulingCite, dir, sprint string) (record, refusal string) {
	head := fmt.Sprintf("%s: the %s entry's ruling cite '%s'", c.File, c.Entry, c.Cite)
	if c.Other != "" {
		return "", fmt.Sprintf("%s cannot name it alone: '%s' in the same part has the finding id %s too. Give the entries distinct ids, or cite %s", head, c.Other, c.ID, joinRulingWords)
	}
	unknown := sprint == "" || sprint == "0"
	stem := strings.TrimSuffix(c.File, ".md")
	switch {
	case !c.Record:
		if m := joinRulingSlotRe.FindStringSubmatch(dir); unknown && m != nil {
			sprint = m[1]
			unknown = sprint == "0"
		}
		record = joinBase(dir) + "/" + c.File
	case c.Part == c.File:
		record = stem + ".md"
	default:
		record = stem + "/" + c.Part
	}
	of := joinRulingTimedRe.FindStringSubmatch(c.Cite)[1]
	if unknown {
		how := "pass --sprint <N>"
		if !c.Record {
			how = "the part lies under no planning-artifacts/s<N>/shards/ directory; move it there"
		}
		return "", fmt.Sprintf("%s is a decision of sprint %s, and this record's sprint is unknown: %s", head, of, how)
	}
	if sprint != of {
		return "", fmt.Sprintf("%s is a decision of sprint %s, and this record is sprint %s's; cite %s or a decision of sprint %s", head, of, sprint, joinRulingWords, sprint)
	}
	return record, ""
}

// joinRulingUnreleased is the refusal for a timed decision that does not release the entry. line is what the
// check of the decision said first.
func joinRulingUnreleased(c joinRulingCite, record, line string) string {
	tail := "cite " + joinRulingWords + " or a decision released for this entry"
	if strings.HasPrefix(line, "NOMATCH-UNBOUND") {
		tail = "its (Recommended) line must carry 'RULING " + c.ID + " in " + record + "'. Cite " + joinRulingWords + " or a decision released for this entry"
	}
	return fmt.Sprintf("%s: the %s entry's ruling cite '%s' does not release it (%s); %s", c.File, c.Entry, c.Cite, line, tail)
}

// joinRulingLate is the note for a decision that releases while an operator message came after its act; ""
// when none did. Each line of the record that would not print as one is quoted.
func joinRulingLate(c joinRulingCite, late string) string {
	if !strings.HasPrefix(late, "LATE-OPERATOR-RECORD ") && !strings.Contains(late, "\nLATE-OPERATOR-RECORD ") {
		return ""
	}
	lines := strings.Split(late, "\n")
	for i, l := range lines {
		lines[i] = base.ShownName(l)
	}
	return "NOTE: " + base.ShownName(c.File) + ": " + base.ShownName(c.Cite) + ": " + strings.Join(lines, "\n") + " -- read that message; when it answers this decision write **Reversed:** in its entry"
}
