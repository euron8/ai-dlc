package record

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
)

// SuppressGrouping names one way the escalation files are cut into entries and one way an entry's status is
// chosen. Each rule that reads the files names the grouping it judges by.
type SuppressGrouping int

const (
	// SuppressGroupLineStart: every `## ` and `### ` record; the status is the last line-opening status
	// field that carries a token. A status written mid-line is not read.
	SuppressGroupLineStart SuppressGrouping = iota + 1
	// SuppressGroupEvery: every `## ` and `### ` record; the status is the last line-opening field when the
	// record has one, otherwise the last one written anywhere.
	SuppressGroupEvery
	// SuppressGroupDated: only a `## ` heading that carries a date is an entry; it runs to the next `## `
	// heading, the `### ` records under it folded in. The status is chosen as in SuppressGroupEvery, first
	// inside each record and then across the entry.
	SuppressGroupDated
	// SuppressGroupInline: each inline id is an entry; the last line written for an id wins.
	SuppressGroupInline
	// SuppressGroupField: as SuppressGroupEvery, except that a status field written on an inline entry's
	// own opening line is not read.
	SuppressGroupField
)

// SuppressStatus is one status field found in a record: a line that carries the bold status label and a
// token of capitals and underscores after its last label.
type SuppressStatus struct {
	Line      int    // counted from 1
	Value     string // the token
	LineStart bool   // the label opens the line
	Opener    bool   // the line is an inline entry's opening line
}

// SuppressEntry is one entry of an escalation file.
type SuppressEntry struct {
	Header string   // the heading line as written; for an inline entry `**[<id>]**`
	Level  int      // 2 or 3; 0 for an inline entry
	Line   int      // the heading's line, or the inline entry's opening line; counted from 1
	End    int      // the entry's last line
	Body   []string // the lines after Line, through End
	Key    string   // the heading without its marker and trailing blanks; "" for an inline entry
	Dated  bool     // the heading carries a YYYY-MM-DD date

	Statuses []SuppressStatus // every status field of the entry, in file order

	// Set by Group, for the grouping asked.
	Status   string // "" when the entry has none under that grouping
	StatusAt int    // the line of the field that won; 0 with no Status

	// Fields, each read from the lines that belong to the record itself: a line inside an inline entry's
	// span belongs to the inline entry.
	Suppresses      string // the value of the first Suppresses field that names something, without its catalog
	SuppressCatalog string // the catalog written in square brackets before it
	HasSuppresses   bool   // a Suppresses field is there, with or without a value; inline spans included
	Expires         string // the first run of digits of the Expires-after field
	TimedID         string // the decision id of the first line-opening timed-decision field
	AuthLine        string // the text after the first operator-authorization label that has any
	AuthLineNo      int    // the line of the first such label, with or without text; 0 when the entry has none
	AuthTime        string // the first timestamp such a field carries
	Named           []string

	// An inline entry only.
	ID        string
	Malformed []string // suppression fields found in its span, which an inline entry may not carry
}

// SuppressInline is one line that opens an inline entry, with the span it owns: up to a blank line, a `## `
// or `### ` heading, or the next such line. An empty id owns its opening line alone.
type SuppressInline struct {
	ID, Status       string // Status is the word after the label, `(none)` when there is none
	Line, Start, End int    // Start is Line
	Named            []string
	Malformed        []string
}

// SuppressTimed is the time a timed decision proceeds at, read from the entry that names the decision in
// its veto-window field.
type SuppressTimed struct {
	ID, At string // At as YYYY-MM-DDTHH:MM:00
}

// SuppressEntryDoc is one escalation file, read once.
type SuppressEntryDoc struct {
	Path    string
	Lines   []string        // every line, without its newline
	Records []SuppressEntry // every `## ` and `### ` record, in file order
	Inline  []SuppressInline
	Timed   []SuppressTimed
	span    []byte // per line: 0 outside an inline span, 1 an opening line, 2 a line inside a span
}

// suppressRule is one way of telling a blank: with the no-break space among the blanks, or as a letter.
type suppressRule struct {
	blanks        string
	dash, checkRE *regexp.Regexp
}

func suppressRuleOf(blanks, class string) suppressRule {
	return suppressRule{
		blanks:  blanks,
		dash:    regexp.MustCompile(`[` + class + `]*(?:—|–|-)[` + class + `].*$`),
		checkRE: regexp.MustCompile(`[Cc]heck[` + class + `]+(H?[0-9]+[a-z]?|GM[0-9]+)`),
	}
}

const suppressBlanks = " \t\n\v\f\r"

var (
	suppressNarrow = suppressRuleOf(suppressBlanks, ` \t\n\v\f\r`)
	suppressBroad  = suppressRuleOf(suppressBlanks+"\u00a0", ` \t\n\v\f\r\x{a0}`)
)

var (
	suppressDateRE    = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	suppressTokenRE   = regexp.MustCompile(`[A-Z_]+`)
	suppressInlineTok = regexp.MustCompile("^[`*]*[A-Za-z_]+")
	suppressCatRE     = regexp.MustCompile(`^\[[^\]]*\]`)
	suppressDigitsRE  = regexp.MustCompile(`[0-9]+`)
	suppressDecision  = regexp.MustCompile(`DP-[0-9]+-[0-9]+`)
	suppressStampRE   = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2})?`)
	suppressProceedRE = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9]{2}:[0-9]{2}`)
)

// The bold labels. The status label is spelled from two parts in both cases it is written in.
var (
	suppressStatusLabels = []string{"**S" + "tatus:**", "**s" + "tatus:**"}
	suppressInlineWords  = []string{"S" + "tatus:", "s" + "tatus:"}
)

const (
	suppressLabelSuppresses = "**Suppresses:**"
	suppressLabelExpires    = "**Expires after:**"
	suppressLabelTimed      = "**Timed decision:**"
	suppressLabelAuth       = "**Operator authorization:**"
	suppressLabelVeto       = "**Veto window:**"
	suppressLabelProceeds   = "**Proceeds at:**"
)

func suppressLines(text []byte) []string {
	if len(text) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(text), "\n"), "\n")
}

// suppressHeading says whether a line opens a record, and at which level.
func suppressHeading(line string) int {
	switch {
	case strings.HasPrefix(line, "## "):
		return 2
	case strings.HasPrefix(line, "### "):
		return 3
	}
	return 0
}

// lastLabel is the text after the last status label on the line and whether the line holds one.
func (r suppressRule) lastLabel(line string) (after string, lineStart, ok bool) {
	at := -1
	for _, lab := range suppressStatusLabels {
		if i := strings.LastIndex(line, lab); i > at {
			at = i
		}
		if strings.HasPrefix(line, lab) {
			lineStart = true
		}
	}
	if at < 0 {
		return "", false, false
	}
	return strings.TrimLeft(line[at+len(suppressStatusLabels[0]):], r.blanks), lineStart, true
}

// opener reads a line that opens an inline entry: `**[<id>]**`, blanks, the status word and a colon.
func (r suppressRule) opener(line string) (id, rest string, ok bool) {
	body, is := strings.CutPrefix(line, "**[")
	if !is {
		return "", "", false
	}
	end := strings.IndexByte(body, ']')
	if end < 0 {
		return "", "", false
	}
	id = body[:end]
	tail, is := strings.CutPrefix(body[end:], "]**")
	if !is {
		return "", "", false
	}
	word := strings.TrimLeft(tail, r.blanks)
	if len(word) == len(tail) {
		return "", "", false
	}
	for _, w := range suppressInlineWords {
		if after, has := strings.CutPrefix(word, w); has {
			return id, strings.TrimLeft(after, r.blanks), true
		}
	}
	return "", "", false
}

func suppressAdd(list []string, v string) []string {
	for _, have := range list {
		if have == v {
			return list
		}
	}
	return append(list, v)
}

func (r suppressRule) named(list []string, line string) []string {
	for _, m := range r.checkRE.FindAllStringSubmatch(line, -1) {
		list = suppressAdd(list, m[1])
	}
	return list
}

// SuppressEntriesParse reads an escalation file's text. A file with no heading has no records. A document
// whose lines cannot be told apart is refused, naming the line: one holding a line that is not valid UTF-8
// or that holds a control byte other than a blank, or one that reads as different entries with the no-break space taken as a blank and as a letter.
func SuppressEntriesParse(text []byte) (SuppressEntryDoc, error) {
	d := suppressNarrow.parse(text)
	for i, line := range d.Lines {
		if !utf8.ValidString(line) {
			return SuppressEntryDoc{}, fmt.Errorf("line %d is not valid UTF-8: its entries cannot be told apart", i+1)
		}
		if c, ok := suppressControl(line); ok {
			return SuppressEntryDoc{}, fmt.Errorf("line %d holds the control byte 0x%02x: its entries cannot be told apart", i+1, c)
		}
	}
	if !bytes.Contains(text, []byte("\u00a0")) {
		return d, nil
	}
	if at := suppressDiffer(d, suppressBroad.parse(text)); at > 0 {
		return SuppressEntryDoc{}, fmt.Errorf("line %d: a no-break space decides how the entries read; they cannot be told apart", at)
	}
	return d, nil
}

// suppressControl is the first control byte of a line that is none of the blanks.
func suppressControl(line string) (byte, bool) {
	for i := 0; i < len(line); i++ {
		if line[i] < ' ' && strings.IndexByte(suppressBlanks, line[i]) < 0 {
			return line[i], true
		}
	}
	return 0, false
}

// suppressDiffer compares two readings of one text. It answers 0 when they give the same records and the
// same inline entries, otherwise the first line holding a no-break space at or after the first record they
// read differently, or the first such line of the file. The decision times are read without blanks.
func suppressDiffer(a, b SuppressEntryDoc) int {
	if reflect.DeepEqual(a.Records, b.Records) && reflect.DeepEqual(a.Inline, b.Inline) {
		return 0
	}
	from := 1
	for i := range a.Records {
		if i >= len(b.Records) || !reflect.DeepEqual(a.Records[i], b.Records[i]) {
			from = a.Records[i].Line
			break
		}
	}
	first := 0
	for i, line := range a.Lines {
		if !strings.Contains(line, "\u00a0") {
			continue
		}
		if first == 0 {
			first = i + 1
		}
		if i+1 >= from {
			return i + 1
		}
	}
	return first
}

// parse reads an escalation file's text under one blank rule.
func (r suppressRule) parse(text []byte) SuppressEntryDoc {
	d := SuppressEntryDoc{Lines: suppressLines(text)}
	d.span = make([]byte, len(d.Lines)+1)
	cur := -1    // the open record
	inline := -1 // the open inline span
	authDone := false
	var timedID, timedAt string
	seenTimed := map[string]bool{}
	timedOut := func() {
		if timedID != "" && timedAt != "" && !seenTimed[timedID] {
			seenTimed[timedID] = true
			d.Timed = append(d.Timed, SuppressTimed{ID: timedID, At: timedAt})
		}
	}
	inlineField := func(o *SuppressInline, line string) {
		if strings.Contains(line, suppressLabelSuppresses) {
			o.Malformed = suppressAdd(o.Malformed, suppressLabelSuppresses)
		}
		if strings.Contains(line, suppressLabelExpires) {
			o.Malformed = suppressAdd(o.Malformed, suppressLabelExpires)
		}
		o.Named = r.named(o.Named, line)
	}
	for i, line := range d.Lines {
		n := i + 1
		level := suppressHeading(line)
		id, rest, opens := r.opener(line)

		// The decision times: read from every line, whatever span it is in.
		switch {
		case level != 0:
			timedOut()
			timedID, timedAt = "", ""
		case strings.HasPrefix(line, suppressLabelVeto):
			if m := suppressDecision.FindString(line); m != "" {
				timedID = m
			}
		case strings.HasPrefix(line, suppressLabelProceeds):
			if m := suppressProceedRE.FindString(line); m != "" {
				timedAt = strings.Replace(m, " ", "T", 1) + ":00"
			}
		}

		if inline >= 0 && (strings.Trim(line, r.blanks) == "" || level != 0 || opens) {
			d.Inline[inline].End = n - 1
			inline = -1
		}
		if cur >= 0 && level == 0 {
			d.Records[cur].End = n
			if strings.Contains(line, suppressLabelSuppresses) {
				d.Records[cur].HasSuppresses = true
			}
		}
		if level != 0 {
			key := strings.TrimRight(line[level+1:], r.blanks)
			d.Records = append(d.Records, SuppressEntry{
				Header: line, Level: level, Line: n, End: n, Key: key,
				Dated: suppressDateRE.MatchString(line),
			})
			cur, authDone = len(d.Records)-1, false
			continue
		}
		if opens {
			o := SuppressInline{ID: id, Status: "(none)", Line: n, Start: n, End: n}
			if m := suppressInlineTok.FindString(rest); m != "" {
				o.Status = strings.NewReplacer("`", "", "*", "").Replace(m)
			}
			if o.Status == "SUPPRESSED" {
				o.Malformed = append(o.Malformed, "SUPPRESSED")
			}
			inlineField(&o, line)
			d.Inline = append(d.Inline, o)
			if id != "" { // an empty id owns its opening line and no span
				inline = len(d.Inline) - 1
			}
			d.span[n] = 1
		} else if inline >= 0 {
			inlineField(&d.Inline[inline], line)
			d.Inline[inline].End = n
			d.span[n] = 2
		}
		if cur < 0 {
			continue
		}
		e := &d.Records[cur]
		after, lineStart, has := r.lastLabel(line)
		if has {
			if tok := suppressTokenRE.FindString(after); tok != "" {
				e.Statuses = append(e.Statuses, SuppressStatus{Line: n, Value: tok, LineStart: lineStart, Opener: opens})
			}
		}
		if d.span[n] != 0 || has {
			continue
		}
		switch {
		case strings.Contains(line, suppressLabelSuppresses):
			if e.Suppresses == "" {
				s := line[strings.LastIndex(line, suppressLabelSuppresses)+len(suppressLabelSuppresses):]
				s = strings.ReplaceAll(strings.TrimLeft(s, r.blanks), "`", "")
				if m := suppressCatRE.FindString(s); m != "" {
					e.SuppressCatalog = m[1 : len(m)-1]
				}
				s = suppressCatRE.ReplaceAllString(s, "")
				s = r.dash.ReplaceAllString(s, "")
				e.Suppresses = strings.Trim(s, r.blanks)
			}
		case strings.Contains(line, suppressLabelExpires):
			if e.Expires == "" {
				s := line[strings.LastIndex(line, suppressLabelExpires)+len(suppressLabelExpires):]
				e.Expires = suppressDigitsRE.FindString(s)
			}
		case strings.HasPrefix(line, suppressLabelTimed):
			if e.TimedID == "" {
				e.TimedID = suppressDecision.FindString(line)
			}
		case strings.Contains(line, suppressLabelAuth):
			if !authDone {
				s := line[strings.LastIndex(line, suppressLabelAuth)+len(suppressLabelAuth):]
				s = strings.TrimLeft(s, r.blanks)
				if e.AuthLineNo == 0 {
					e.AuthLineNo = n
				}
				if e.AuthLine == "" {
					e.AuthLine = s
				}
				if m := suppressStampRE.FindString(s); m != "" {
					e.AuthTime, authDone = m, true
				}
			}
		default:
			e.Named = r.named(e.Named, line)
		}
	}
	timedOut()
	if inline >= 0 {
		d.Inline[inline].End = len(d.Lines)
	}
	for i := range d.Records {
		e := &d.Records[i]
		e.Body = d.Lines[e.Line:e.End]
	}
	return d
}

// InInline says whether a line, counted from 1, opens an inline entry or stands inside one's span.
func (d SuppressEntryDoc) InInline(line int) (opener, inside bool) {
	if line < 1 || line >= len(d.span) {
		return false, false
	}
	return d.span[line] == 1, d.span[line] == 2
}

// TimedAt is the time a timed decision proceeds at, when an entry of this file dates it.
func (d SuppressEntryDoc) TimedAt(id string) (at string, ok bool) {
	for _, t := range d.Timed {
		if t.ID == id {
			return t.At, true
		}
	}
	return "", false
}

// TimedPreamble is the first line above every heading that opens with a decision-time field, which belongs to
// no entry; 0 when there is none.
func (d SuppressEntryDoc) TimedPreamble() int {
	for i, line := range d.Lines {
		if suppressHeading(line) != 0 {
			break
		}
		if strings.HasPrefix(line, suppressLabelVeto) || strings.HasPrefix(line, suppressLabelProceeds) {
			return i + 1
		}
	}
	return 0
}

// suppressPick chooses among status fields. With canon false only line-opening fields count and the last
// wins. With canon true every field counts until a line-opening one has been seen, and after it only
// line-opening ones; the last counted wins.
func suppressPick(all []SuppressStatus, canon, openers bool) (SuppressStatus, bool) {
	var got SuppressStatus
	found, seen := false, false
	for _, s := range all {
		if s.Opener && !openers {
			continue
		}
		if !s.LineStart && (!canon || seen) {
			continue
		}
		got, found = s, true
		if s.LineStart {
			seen = true
		}
	}
	return got, found
}

// suppressCounted is the fields of one record that SuppressGroupEvery counts, in order.
func suppressCounted(all []SuppressStatus) []SuppressStatus {
	var out []SuppressStatus
	seen := false
	for _, s := range all {
		if !s.LineStart && seen {
			continue
		}
		out = append(out, s)
		if s.LineStart {
			seen = true
		}
	}
	return out
}

// StatusLine is the entry's status under a grouping, with the line of the field that won.
func (e SuppressEntry) StatusLine(g SuppressGrouping) (line int, value string, ok bool) {
	var s SuppressStatus
	switch g {
	case SuppressGroupLineStart:
		s, ok = suppressPick(e.Statuses, false, true)
	case SuppressGroupEvery, SuppressGroupDated:
		s, ok = suppressPick(e.Statuses, true, true)
	case SuppressGroupField:
		s, ok = suppressPick(e.Statuses, true, false)
	case SuppressGroupInline:
		return e.StatusAt, e.Status, e.Level == 0 && e.Status != ""
	}
	return s.Line, s.Value, ok
}

// Group is the file's entries under one grouping, each with Status and StatusAt set for it.
func (d SuppressEntryDoc) Group(g SuppressGrouping) []SuppressEntry {
	var out []SuppressEntry
	switch g {
	case SuppressGroupLineStart, SuppressGroupEvery, SuppressGroupField:
		for _, e := range d.Records {
			e.StatusAt, e.Status, _ = e.StatusLine(g)
			out = append(out, e)
		}
	case SuppressGroupDated:
		for i := 0; i < len(d.Records); i++ {
			head := d.Records[i]
			if head.Level != 2 || !head.Dated {
				continue
			}
			e := head
			e.Statuses = suppressCounted(head.Statuses)
			for j := i + 1; j < len(d.Records) && d.Records[j].Level == 3; j++ {
				e.End = d.Records[j].End
				e.Statuses = append(e.Statuses, suppressCounted(d.Records[j].Statuses)...)
			}
			e.Body = d.Lines[e.Line:e.End]
			e.StatusAt, e.Status, _ = e.StatusLine(g)
			out = append(out, e)
		}
	case SuppressGroupInline:
		at := map[string]int{}
		for _, o := range d.Inline {
			e := SuppressEntry{
				Header: "**[" + o.ID + "]**", ID: o.ID, Line: o.Line, End: o.End,
				Body: d.Lines[o.Line:o.End], Status: o.Status, StatusAt: o.Line,
				Named: o.Named, Malformed: o.Malformed,
			}
			if i, seen := at[o.ID]; seen {
				out[i] = e
				continue
			}
			at[o.ID] = len(out)
			out = append(out, e)
		}
	}
	return out
}
