package record

import (
	"regexp"
	"strings"
	"time"
)

// DecEntry is one entry of an escalation file as a timed decision reads it. A text field is "" when the
// entry has no such line and "-" when the line is there with nothing after it, unless said.
type DecEntry struct {
	File string // the file it was read from, as given to the reader
	Key  string // the header line less its "## " or "### " and closing blanks
	Line int    // the header's line in the file, from 1

	ID     string // the decision this entry IS: the DP id on its Veto window line; "" when it is none
	Names  string // the decision this entry was RELEASED by: the DP id on its Timed decision line
	Status string // the first run of capitals on the Status line; "" for none

	FiledStep  string
	ProceedsAt string
	Reversed   string
	Proceeded  string
	Act        string // the act that cannot be undone, as the line states it
	Performer  string
	Reversible string // the undo command; "" also when the line is there with nothing after it
	ActCheck   string // the newest Act check line
	ActResult  string // the newest Act result line; "" also when it is there with nothing after it
	Ships      string
	NotTaken   string // "" also when the line is there with nothing after it
	Unbound    string
	Reply      string // the newest Operator reply line

	LateAnswers []string // every Late answer line, in order
	Catalog     string   // of the Suppresses line; "core" when it names none
	Check       string   // of the Suppresses line

	WindowOpen  bool // the Veto window line is exactly "open", a dash and the id
	Decided     bool // the Status line is exactly DECIDED_AUTONOMOUSLY
	Recommended bool // the Decision/Question line opens "source: recommendation"
	NotTakenSet bool // a Not taken line is there, with or without text

	Text []string // every line of the entry, the header first
}

var (
	decIDRe       = regexp.MustCompile(`DP-[0-9]+-[0-9]+`)
	decIDWholeRe  = regexp.MustCompile(`^DP-[0-9]+-[0-9]+$`)
	decBoldRe     = regexp.MustCompile(`^\*\*[^*]*\*\*[ \t]*`)
	decCapsRe     = regexp.MustCompile(`[A-Z_]+`)
	decCatalogRe  = regexp.MustCompile(`^\[[^\]]*\]`)
	decDashTailRe = regexp.MustCompile(`[ \t]*(\x{2014}|\x{2013}|-)[ \t].*$`)
	decDueRe      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?Z$`)
	decHeadTimeRe = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}[0-9:.]*Z`)
)

const (
	decWindowLine  = "**Veto window:**"
	decWindowOpen  = "**Veto window:** open \u2014 "
	decDecidedLine = "**Status:** DECIDED_AUTONOMOUSLY"
	decSourceLine  = "**Decision/Question:** source: recommendation"
	decSuppresses  = "**Suppresses:**"
)

func decIsHeader(l string) bool { return strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "### ") }

func decHeaderKey(l string) string {
	if rest, ok := strings.CutPrefix(l, "### "); ok {
		l = rest
	} else {
		l = strings.TrimPrefix(l, "## ")
	}
	return strings.TrimRight(l, " \t\r")
}

// decVal is what follows a line's bold label, closing blanks cut.
func decVal(l string) string {
	return strings.TrimRight(decBoldRe.ReplaceAllString(l, ""), " \t\r")
}

func decKeep(field *string, v string) {
	if *field == "" {
		if v == "" {
			v = "-"
		}
		*field = v
	}
}

// DecEntriesParse reads an escalation file as entries. An entry opens at a line starting "## " or "### ";
// lines before the first are no entry.
func DecEntriesParse(file string, text []byte) []DecEntry {
	var out []DecEntry
	var e *DecEntry
	for i, l := range splitLines(text) {
		if decIsHeader(l) {
			out = append(out, DecEntry{File: file, Key: decHeaderKey(l), Line: i + 1, Text: []string{l}})
			e = &out[len(out)-1]
			continue
		}
		if e == nil {
			continue
		}
		e.Text = append(e.Text, l)
		trimmed := strings.TrimRight(l, " \t\r")
		if trimmed == decDecidedLine {
			e.Decided = true
		}
		if strings.HasPrefix(trimmed, decSourceLine) {
			e.Recommended = true
		}
		label := func(name string) bool { return strings.HasPrefix(l, "**"+name+":**") }
		switch {
		case label("Status"), label("status"):
			if m := decCapsRe.FindString(decVal(l)); m != "" {
				e.Status = m
			}
		case label("Veto window"):
			if e.ID == "" {
				e.ID = decIDRe.FindString(l)
				e.WindowOpen = e.ID != "" && trimmed == decWindowOpen+e.ID
			}
		case label("Timed decision"):
			if e.Names == "" {
				e.Names = decIDRe.FindString(l)
			}
		case label("Filed at step"):
			decKeep(&e.FiledStep, decVal(l))
		case label("Proceeds at"):
			decKeep(&e.ProceedsAt, decVal(l))
		case label("Reversed"):
			decKeep(&e.Reversed, decVal(l))
		case label("Proceeded"):
			decKeep(&e.Proceeded, decVal(l))
		case label("Irreversible act"):
			decKeep(&e.Act, decVal(l))
		case label("Act performer"):
			decKeep(&e.Performer, decVal(l))
		case label("Reversible"):
			if v := decVal(l); v != "" {
				e.Reversible = v
			}
		case label("Act check"):
			// A result line belongs to the check above it: a new check has no result yet.
			e.ActResult = ""
			if e.ActCheck = decVal(l); e.ActCheck == "" {
				e.ActCheck = "-"
			}
		case label("Act result"):
			e.ActResult = decVal(l)
		case label("Ships value"):
			decKeep(&e.Ships, decVal(l))
		case label("Late answer"):
			e.LateAnswers = append(e.LateAnswers, decVal(l))
		case label("Unbound"):
			decKeep(&e.Unbound, decVal(l))
		case label("Not taken"):
			e.NotTakenSet = true
			if v := decVal(l); v != "" {
				e.NotTaken = v
			}
		case label("Operator reply"):
			e.Reply = decVal(l)
		default:
			if e.Check == "" {
				if i := strings.Index(l, decSuppresses); i >= 0 {
					e.Catalog, e.Check = decSuppressed(l[i+len(decSuppresses):])
				}
			}
		}
	}
	return out
}

// decSuppressed reads what follows a Suppresses label: an optional [catalog], the check, then a dash and prose.
func decSuppressed(x string) (catalog, check string) {
	x = strings.ReplaceAll(strings.TrimLeft(x, " \t"), "`", "")
	catalog = "core"
	if m := decCatalogRe.FindString(x); m != "" {
		catalog = m[1 : len(m)-1]
		x = x[len(m):]
	}
	x = strings.TrimLeft(x, " \t")
	x = decDashTailRe.ReplaceAllString(x, "")
	return catalog, strings.TrimRight(x, " \t\r")
}

// DecEntryCannotUndo: the entry names an act that cannot be undone, or was filed at deploy validation with
// no undo command. Such an entry is always read closed.
func DecEntryCannotUndo(e DecEntry) bool {
	if e.Act != "" {
		return true
	}
	return strings.Contains(e.FiledStep, "deploy-validate") && e.Reversible == ""
}

// DecEntryOpen: the entry is a timed decision still waiting. Its window line reads open, it was decided on
// the recommendation, and nothing closed it: not proceeded, not checked for its act, not reversed, not
// marked not taken.
func DecEntryOpen(e DecEntry) bool {
	return e.WindowOpen && e.Decided && e.Recommended &&
		e.Proceeded == "" && e.ActCheck == "" && e.Reversed == "" && !e.NotTakenSet
}

// DecEntryDueAt is the time an entry proceeds at, when the line holds a UTC time written with a closing Z.
func DecEntryDueAt(e DecEntry) (time.Time, bool) {
	if !decDueRe.MatchString(e.ProceedsAt) {
		return time.Time{}, false
	}
	sec, ok := decEpoch(e.ProceedsAt)
	if !ok {
		return time.Time{}, false
	}
	return time.Unix(sec, 0).UTC(), true
}

// DecEntryDue: the entry is open and its time, to the minute, is not after now.
func DecEntryDue(e DecEntry, now time.Time) bool {
	if !DecEntryOpen(e) || !decDueRe.MatchString(e.ProceedsAt) {
		return false
	}
	return e.ProceedsAt[:16] <= now.UTC().Format("2006-01-02T15:04")
}

// DecEntryRoute picks, from entries in file order, the newest that quotes the route literal for a sprint
// ("retro" or "next"), is a timed decision and was not reversed. The later entry wins.
func DecEntryRoute(entries []DecEntry, to string, sprint string) (DecEntry, bool) {
	want := "ROUTE " + to + " S" + strings.TrimLeft(sprint, "Ss")
	var hit DecEntry
	found := false
	for _, e := range entries {
		if e.ID == "" || e.Reversed != "" {
			continue
		}
		for _, l := range e.Text {
			if decQuotes(l, want) {
				hit, found = e, true
				break
			}
		}
	}
	return hit, found
}

// decQuotes: the line holds the literal followed by nothing that could continue it.
func decQuotes(l, want string) bool {
	for from := 0; ; {
		i := strings.Index(l[from:], want)
		if i < 0 {
			return false
		}
		end := from + i + len(want)
		if end == len(l) || !decNameByte(l[end]) {
			return true
		}
		from += i + 1
	}
}

func decNameByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '-'
}

// DecEntryFiledAt is the filing time written in the entry's header; "" when it holds none.
func DecEntryFiledAt(e DecEntry) string { return decHeadTimeRe.FindString(e.Key) }

// decEpoch reads a UTC time "YYYY-MM-DD", T or a space, "HH:MM" and optional ":SS" as seconds since 1970.
// What follows is not read.
func decEpoch(v string) (int64, bool) {
	if len(v) < 16 {
		return 0, false
	}
	const shape = "0000-00-00T00:00"
	for i := 0; i < len(shape); i++ {
		c := v[i]
		switch shape[i] {
		case '0':
			if c < '0' || c > '9' {
				return 0, false
			}
		case 'T':
			if c != 'T' && c != ' ' {
				return 0, false
			}
		default:
			if c != shape[i] {
				return 0, false
			}
		}
	}
	num := func(a, b int) int64 {
		var n int64
		for _, c := range []byte(v[a:b]) {
			n = n*10 + int64(c-'0')
		}
		return n
	}
	y, m, d, hh, mm := num(0, 4), num(5, 7), num(8, 10), num(11, 13), num(14, 16)
	var ss int64
	if len(v) >= 19 && v[16] == ':' && v[17] >= '0' && v[17] <= '9' && v[18] >= '0' && v[18] <= '9' {
		ss = num(17, 19)
	}
	if m <= 2 {
		y--
		m += 12
	}
	days := 365*y + y/4 - y/100 + y/400 + (153*(m-3)+2)/5 + d - 719469
	return days*86400 + hh*3600 + mm*60 + ss, true
}

func decISO(sec int64) string { return time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05Z") }

// DecEntryInsert returns the file's text with lines added to the entry that is decision id: below its Veto
// window line and every act line already there, so the newest line is the last. ok is false when no entry
// of the text is that decision, or more than one is. A window line above the first header, or a second one
// in an entry that is another decision, is not an entry's. No other byte changes.
func DecEntryInsert(text []byte, id string, lines ...string) (out []byte, ok bool) {
	s := string(text)
	at, on, pos := -1, false, 0          // at: the offset just past the line to insert after
	inEntry, entID, hits := false, "", 0 // the entry being read and the decision it is, as the reader has it
	for pos < len(s) {
		end := strings.IndexByte(s[pos:], '\n')
		next := len(s)
		l := s[pos:]
		if end >= 0 {
			l = s[pos : pos+end]
			next = pos + end + 1
		}
		if decIsHeader(l) {
			inEntry, entID, on = true, "", false
		} else if inEntry && entID == "" && strings.HasPrefix(l, decWindowLine) {
			if entID = decIDRe.FindString(l); entID == id {
				hits++
				on, at = hits == 1, next
			}
		} else if on && decActLine(l) {
			at = next
		}
		pos = next
	}
	if hits != 1 {
		return nil, false
	}
	add := strings.Join(lines, "\n") + "\n"
	if at == len(s) && !strings.HasSuffix(s, "\n") {
		return []byte(s + "\n" + add), true
	}
	return []byte(s[:at] + add + s[at:]), true
}

func decActLine(l string) bool {
	for _, name := range []string{"Proceeds at", "Unbound", "Proceeded", "Act check", "Act result"} {
		if strings.HasPrefix(l, "**"+name+":**") {
			return true
		}
	}
	return false
}

// decOne finds the one entry that is decision id; n is how many are.
func decOne(entries []DecEntry, id string) (e DecEntry, n int) {
	for _, x := range entries {
		if x.ID == id {
			e = x
			n++
		}
	}
	return e, n
}
