package checks

import (
	"fmt"
	"reflect"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// The statuses the resolution rule branches on.
const (
	escResolved   = "RESOLVED"
	escOverridden = "OVERRIDDEN"
	escSuppressed = "SUPPRESSED"
	escAutonomous = "DECIDED_AUTONOMOUSLY"
	escHardBlock  = "HARD_BLOCK"
)

var (
	escCapsRE     = regexp.MustCompile(`[A-Z_]+`)
	escDecisionRE = regexp.MustCompile(`DP-[0-9]+-[0-9]+`)
)

// The status label that opens a field line, in both cases it is written in, spelled from two parts.
var escStatusLabels = []string{"**S" + "tatus:**", "**s" + "tatus:**"}

const escTimedLabel = "**Timed decision:**"

// escEntry is one `## ` or `### ` record as the resolution rule reads it.
type escEntry struct {
	Header   string // the heading line as written
	Key      string // the heading without its marker and closing blanks
	Line     int    // the heading's line, from 1
	Status   string // the token of the last status field that opens a line and carries one
	Auth     string // the text of the first operator-authorization field that has any
	Timed    string // the decision id of the first timed-decision field that names one
	Question string // the value of the first decision/question field
	Holds    bool   // the record holds a suppression field
	Archived bool
}

// escStatusField is the token of a line that opens with the status label; ok is false for any other line.
func escStatusField(line string) (token string, ok bool) {
	for _, lab := range escStatusLabels {
		if rest, is := strings.CutPrefix(line, lab); is {
			return escCapsRE.FindString(rest), true
		}
	}
	return "", false
}

// entry reads one record's own lines under the rule.
func (r escRule) entry(e record.SuppressEntry, archived bool) escEntry {
	out := escEntry{Header: e.Header, Key: e.Key, Line: e.Line, Holds: e.HasSuppresses, Archived: archived}
	asked := false
	for _, line := range e.Body {
		if tok, is := escStatusField(line); is {
			if tok != "" {
				out.Status = tok
			}
			continue
		}
		// A field is the thing that opens its line: quote, list and emphasis marks before it are not text.
		label := r.lead(line, ">*_-")
		low := r.lower(label)
		switch {
		case strings.HasPrefix(low, "operator authorization:") || strings.HasPrefix(low, "operator_authorization:"):
			if out.Auth == "" {
				out.Auth = r.lead(line[strings.IndexByte(line, ':')+1:], "")
			}
		case strings.HasPrefix(line, escTimedLabel):
			if out.Timed == "" {
				out.Timed = escDecisionRE.FindString(line)
			}
		case strings.HasPrefix(low, "decision/question:"):
			if !asked {
				asked = true
				v := r.lead(label[strings.IndexByte(label, ':')+1:], "*_")
				out.Question = strings.ReplaceAll(v, "\t", " ")
			}
		}
	}
	return out
}

// escEntries reads a file's records for the resolution rule. A file the plain and the wide rule read
// differently is refused, naming the first record they differ on; so is one with a heading that ends in a blank only
// the wide rule knows, since whether a suppression or a waiver names that heading cannot be told.
func escEntries(d record.SuppressEntryDoc, archived bool) ([]escEntry, error) {
	var out []escEntry
	for _, e := range d.Records {
		if strings.TrimRight(e.Key, escBlanksWide) != e.Key {
			return nil, fmt.Errorf("line %d: the heading ends in a blank outside the plain set, so what names this entry cannot be told", e.Line)
		}
		plain, wide := escPlain.entry(e, archived), escWide.entry(e, archived)
		if !reflect.DeepEqual(plain, wide) {
			return nil, fmt.Errorf("line %d: a blank or a letter outside the plain set decides how this entry's fields read; they cannot be told apart", e.Line)
		}
		out = append(out, plain)
	}
	return out, nil
}

// escNamesSprint says whether a heading names the sprint: S or s, the number, and no further digit.
func escNamesSprint(header, sprint string) bool {
	for i := 0; i+1+len(sprint) <= len(header); i++ {
		if header[i] != 'S' && header[i] != 's' {
			continue
		}
		if !strings.HasPrefix(header[i+1:], sprint) {
			continue
		}
		end := i + 1 + len(sprint)
		if end == len(header) || !base.IsDigitC(header[end]) {
			return true
		}
	}
	return false
}

// escSprintNumber is the digits of a sprint argument: "290" and "S290" both name 290.
func escSprintNumber(arg string) string {
	var b strings.Builder
	for i := 0; i < len(arg); i++ {
		if base.IsDigitC(arg[i]) {
			b.WriteByte(arg[i])
		}
	}
	return b.String()
}

// escRecord is one entry the resolution rule must see answered.
type escRecord struct {
	Header   string // the heading, a tab written as a space
	Line     int
	Status   string // SUPPRESSED for an entry in force, whatever its own field says
	Question string
	Timed    string // "" when the entry carries an authorization text: the citation alone judges it then
	Auth     string
	Archived bool
}

// escScope is the entries in scope, in file order, the escalation file's before the archive's.
//
// Asked for the file (any true): every RESOLVED and OVERRIDDEN entry of the file, whatever sprint. Asked at a
// gate: the entries whose heading names the sprint and whose status is RESOLVED, OVERRIDDEN or SUPPRESSED,
// the archive giving its SUPPRESSED ones only; and every entry whose key is in force on its side, as
// SUPPRESSED, whatever its heading names and whatever status its own field carries.
func escScope(entries []escEntry, sprint string, any bool, inForce, inForceArchive map[string]bool) []escRecord {
	var out []escRecord
	for _, e := range entries {
		forced := !any && (!e.Archived && inForce[e.Key] || e.Archived && inForceArchive[e.Key])
		status := e.Status
		if forced {
			status = escSuppressed
		} else {
			switch {
			case status != escResolved && status != escOverridden && !(status == escSuppressed && !any):
				continue
			case e.Archived && status != escSuppressed:
				continue
			case !any && !escNamesSprint(e.Header, sprint):
				continue
			}
		}
		rec := escRecord{Header: strings.ReplaceAll(e.Header, "\t", " "), Line: e.Line, Status: status,
			Question: e.Question, Timed: e.Timed, Auth: e.Auth, Archived: e.Archived}
		if rec.Auth != "" {
			rec.Timed = ""
		}
		out = append(out, rec)
	}
	return out
}

// escOwed says whether a side holds an entry with a suppression field: only then is the in-force set asked.
func escOwed(entries []escEntry) bool {
	for _, e := range entries {
		if e.Holds {
			return true
		}
	}
	return false
}

// escAutonomousRow is one entry of the sprint the lead marked as its own call.
type escAutonomousRow struct {
	Header string
	Line   int
	Timed  string
}

// escAutonomousOf is the escalation file's entries of the sprint whose status is the lead's own call.
func escAutonomousOf(entries []escEntry, sprint string) []escAutonomousRow {
	var out []escAutonomousRow
	for _, e := range entries {
		if !e.Archived && e.Status == escAutonomous && escNamesSprint(e.Header, sprint) {
			out = append(out, escAutonomousRow{Header: e.Header, Line: e.Line, Timed: e.Timed})
		}
	}
	return out
}

// escQuote is the quote an authorization text cites and its length as the floor counts it.
func escQuote(auth string) (quote string, length int) {
	quote = steer.AuthRowQuote(auth)
	// The dotted capital I is one character here; the form quotes are compared in makes two of it.
	return quote, steer.QuoteLength(steer.QuoteNormal(strings.ReplaceAll(quote, "\u0130", "I")))
}

// escShaped says whether an authorization text has the shape of a citation: a quote at or over the floor.
// It says nothing about whether the operator said the words.
func escShaped(auth string) bool {
	if auth == "" {
		return false
	}
	_, n := escQuote(auth)
	return n >= steer.CiteFloor
}

// escInterpretation reads a decision/question value that opens a lead-interpretation entry: the id
// `LR-S<digits>-<digits>` directly before the label, and what follows the first " -- " after the label.
// A colon, and every byte past plain ASCII, stands for a digit here: such an entry is held to its exact option and
// never read as one of another kind. Any other value gives an empty id.
func escInterpretation(question string) (id, disposition string) {
	const label = " (lead interpretation)"
	at := strings.Index(question, label)
	if at < 0 || !strings.HasPrefix(question, "LR-S") {
		return "", ""
	}
	cand := question[:at]
	num := cand[len("LR-S"):]
	dash := strings.IndexByte(num, '-')
	if dash <= 0 || dash == len(num)-1 {
		return "", ""
	}
	for i := 0; i < len(num); i++ {
		if c := num[i]; i != dash && !base.IsDigitC(c) && c != ':' && c < 0x7f {
			return "", ""
		}
	}
	rest := question[at+len(label):]
	if i := strings.Index(rest, " -- "); i >= 0 {
		disposition = rest[i+len(" -- "):]
	}
	return cand, disposition
}

// escDispositionWords are the option words a disposition allows: nil when it is neither.
func escDispositionWords(disposition string) []string {
	switch {
	case strings.HasPrefix(disposition, "confirm"):
		return []string{"Confirm"}
	case strings.HasPrefix(disposition, "descope"):
		return []string{"Strike", "Reword"}
	}
	return nil
}

const escRecommended = " (Recommended)"

// escMarks is the visible plain characters of a text, in order: everything from '!' to '~'.
func escMarks(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if base.IsGraphC(s[i]) {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// escOptionBody says whether a quote is exactly one of the option bodies `<word> <id>`, with or without the
// recommended mark, once its white space is collapsed: the same words in the same case, and nothing else.
func escOptionBody(quote, id string, words []string) bool {
	normal := steer.QuoteNormal(quote)
	for _, word := range words {
		for _, tail := range []string{"", escRecommended} {
			want := word + " " + id + tail
			// The collapsed quote is compared without case by the citation rule; the visible characters, in
			// their own case, must then be the option's and no others.
			if normal == base.LowerASCII(want) && escMarks(quote) == escMarks(want) {
				return true
			}
		}
	}
	return false
}

// escReplyChooses says whether one line of an operator's reply is exactly an option body.
func escReplyChooses(reply []string, id string, words []string) bool {
	for _, line := range reply {
		line = strings.TrimSuffix(line, escRecommended)
		for _, word := range words {
			if line == word+" "+id {
				return true
			}
		}
	}
	return false
}

// escWant names the option bodies a disposition allows, for a message.
func escWant(id string, words []string) string {
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = w + " " + id
	}
	return strings.Join(parts, " or ")
}
