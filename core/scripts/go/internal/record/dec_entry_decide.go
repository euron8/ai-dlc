package record

import (
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// DecEntry is one entry of an escalation file as a timed decision reads it. A text field is "" when the
// entry has no such line and "-" when the line is there with nothing after it, unless said.
type DecEntry struct {
	File string // the file it was read from, as given to the reader
	Key  string // the header line less its "## " or "### " and closing blanks
	Line int    // the header's line in the file, from 1
	Head string // the header line whole, what follows a NUL too: at proceed a header is named whole

	ID     string // the decision this entry IS: the DP id on its first Veto window line that holds one; "" when it is none
	OpenID string // the id on its last Veto window line that is open; "" when none is. What a due entry is named by
	Names  string // the decision this entry was RELEASED by: the DP id on its Timed decision line
	Status string // the first run of capitals on the Status line; "" for none

	FiledStep  string
	ProceedsAt string   // the first Proceeds at line
	DueLines   []string // every Proceeds at line, in order
	Reversed   string   // the first Reversed line, one that a NUL stands before or in its label too
	Proceeded  string   // the newest Proceeded line: a proceed that was run again adds one
	Act        string   // the act that cannot be undone, as the line states it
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

	WindowOpen  bool // a Veto window line, any of them, is exactly "open", a dash and an id
	Decided     bool // the Status line is exactly DECIDED_AUTONOMOUSLY
	Recommended bool // the Decision/Question line opens "source: recommendation"
	NotTakenSet bool // a Not taken line is there, with or without text

	Text []string // every line of the entry, the header first, each up to its first NUL

	// blockOpen is set on the entry that holds the last open window line under one "## " header, when that header's
	// "### " entries together are an open decision with a readable time. What the entry says itself is not
	// overruled by a closed neighbour: see decBlockRead. blockDue is the times it takes from the others.
	// blockDone: a part of the decision with no window line of its own closed it.
	blockOpen, blockDone bool

	reversedPastNUL bool // no Reversed line but one with a NUL there says that it was reversed

	blockDue []string
}

var (
	decIDRe       = regexp.MustCompile(`DP-[0-9]+-[0-9]+`)
	decIDWholeRe  = regexp.MustCompile(`^DP-[0-9]+-[0-9]+$`)
	decBoldRe     = regexp.MustCompile(`^\*\*[^*]*\*\*[ \t]*`)
	decCapsRe     = regexp.MustCompile(`[A-Z_]+`)
	decCatalogRe  = regexp.MustCompile(`^\[[^\]]*\]`)
	decDashTailRe = regexp.MustCompile(`[ \t]*(\x{2014}|\x{2013}|-)[ \t].*$`)
	decDueRe      = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?Z$`)
	decWindowRe   = regexp.MustCompile(`^\*\*Veto window:\*\*[^A-Za-z]*([A-Za-z_]*)`)
	decDueLineRe  = regexp.MustCompile(`^\*\*Proceeds at:\*\* [0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2}(\.[0-9]+)?)?Z[ \t\r]*$`)
	decStatusRe   = regexp.MustCompile(`^\*\*[Ss]tatus:\*\*[^A-Za-z]*([A-Za-z_]+)`)
	decSourceRe   = regexp.MustCompile(`^\*\*Decision/Question:\*\*[^A-Za-z]*source:[^A-Za-z]*([A-Za-z_]+)`)
	decHeadTimeRe = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}[0-9:.]*Z`)
)

const (
	decWindowLine  = "**Veto window:**"
	decWindowOpen  = "**Veto window:** open \u2014 "
	decDecidedLine = "**Status:** DECIDED_AUTONOMOUSLY"
	decSourceLine  = "**Decision/Question:** source: recommendation"
	decSuppresses  = "**Suppresses:**"
	decReversed    = "**Reversed:**"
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
	out := decEntriesCut(file, text)
	for from := 0; from < len(out); {
		to := from + 1
		for to < len(out) && strings.HasPrefix(out[to].Text[0], "### ") {
			to++
		}
		decBlockRead(out[from:to])
		from = to
	}
	return out
}

// decBlockRead reads the entries under one "## " header together, as the stop hook does, which cuts at that header
// alone. Only what a closed neighbour says is left out, and only where the entry with the window says another
// thing itself.
func decBlockRead(block []DecEntry) {
	last, over := -1, false
	for i, e := range block {
		if e.Proceeded != "" || e.ActCheck != "" || e.NotTakenSet {
			over = true
			if !decHasLine(e, decWindowRe) {
				for j := range block {
					block[j].blockDone = true
				}
			}
		}
		if e.WindowOpen {
			last = i
		}
	}
	if over || last < 0 || block[last].Reversed != "" {
		return
	}
	e := &block[last]
	status, source := decSaysOther(e.Text, decStatusRe, "DECIDED_AUTONOMOUSLY"), decSaysOther(e.Text, decSourceRe, "recommendation")
	own := decReadable(e.DueLines)
	hookReads := decHasLine(*e, decDueLineRe) // the hook reads a time after one space alone
	var decided, recommended bool
	var at []string
	for _, n := range block {
		closed := decAllClosed(n)
		decided = decided || n.Decided && !(closed && status)
		recommended = recommended || n.Recommended && !(closed && source)
		if !closed && !n.WindowOpen || closed && len(own) == 0 || n.WindowOpen && !hookReads {
			at = append(at, decReadable(n.DueLines)...)
		}
	}
	if e.blockOpen = decided && recommended && len(own)+len(at) > 0; e.blockOpen {
		e.blockDue = at
	}
}

// decAllClosed: the entry has a window line, and each says a word other than open.
func decAllClosed(e DecEntry) bool {
	some := false
	for _, l := range e.Text {
		if m := decWindowRe.FindStringSubmatch(l); m != nil {
			if some = true; m[1] == "" || base.EqualFoldASCII(m[1], "open") {
				return false
			}
		}
	}
	return some
}

// decSaysOther: a line that re matches holds a word where re has its group, and the word is not the one named.
func decSaysOther(lines []string, re *regexp.Regexp, word string) bool {
	for _, l := range lines {
		if m := re.FindStringSubmatch(l); m != nil && !base.EqualFoldASCII(m[1], word) {
			return true
		}
	}
	return false
}

// decReadable is the values that are a UTC time.
func decReadable(lines []string) []string {
	var out []string
	for _, l := range lines {
		if decDueRe.MatchString(l) {
			out = append(out, l)
		}
	}
	return out
}

// decHasLine: re matches a line of the entry.
func decHasLine(e DecEntry, re *regexp.Regexp) bool {
	for _, l := range e.Text {
		if re.MatchString(l) {
			return true
		}
	}
	return false
}

// decSeen is what the shell programs read of a line: the system's awk, and read in bash 3.2, end it at a NUL.
func decSeen(l string) string {
	seen, _, _ := strings.Cut(l, "\x00")
	return seen
}

// decReversedPlainly: a line read as the shell program reads it says that the entry was reversed. A check that passes over a
// reversed entry asks this: one reversed past a NUL alone is judged, and refused, like any other.
func decReversedPlainly(e DecEntry) bool { return e.Reversed != "" && !e.reversedPastNUL }

// decNulless is a line with its NULs dropped. What only this reading finds holds a decision and never releases one.
func decNulless(l string) string { return strings.ReplaceAll(l, "\x00", "") }

func decEntriesCut(file string, text []byte) []DecEntry {
	var out []DecEntry
	var e *DecEntry
	for i, l := range splitLines(text) {
		whole := l
		l = decSeen(l)
		if decIsHeader(l) {
			out = append(out, DecEntry{File: file, Key: decHeaderKey(l), Line: i + 1, Head: whole, Text: []string{l}})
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
		// A NUL before or in the label must not hide that the decision was reversed.
		if v := decNulless(whole); !strings.HasPrefix(l, decReversed) && strings.HasPrefix(v, decReversed) {
			e.reversedPastNUL = e.reversedPastNUL || e.Reversed == ""
			decKeep(&e.Reversed, decVal(v))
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
			}
			if id, ok := strings.CutPrefix(trimmed, decWindowOpen); ok && decIDWholeRe.MatchString(id) {
				e.OpenID, e.WindowOpen = id, true
			}
		case label("Timed decision"):
			if e.Names == "" {
				e.Names = decIDRe.FindString(l)
			}
		case label("Filed at step"):
			decKeep(&e.FiledStep, decVal(l))
		case label("Proceeds at"):
			decKeep(&e.ProceedsAt, decVal(l))
			e.DueLines = append(e.DueLines, decVal(trimmed))
		case label("Reversed"):
			e.reversedPastNUL = false
			decKeep(&e.Reversed, decVal(l))
		case label("Proceeded"):
			if e.Proceeded = decVal(l); e.Proceeded == "" {
				e.Proceeded = "-"
			}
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

// DecEntryOpen: the entry is a timed decision still waiting. One of its window lines reads open, it was decided on
// the recommendation, and nothing closed it: not proceeded, not checked for its act, not reversed, not
// marked not taken. It is open too when lines it lacks stand in other entries under its "## " header. It is not
// open when a part with no window line under that header holds a Proceeded, Act check or Not taken line.
func DecEntryOpen(e DecEntry) bool {
	return !e.blockDone && (e.blockOpen || e.WindowOpen && e.Decided && e.Recommended &&
		e.Proceeded == "" && e.ActCheck == "" && e.Reversed == "" && !e.NotTakenSet)
}

// decDueTimes is every time an entry may be due at: its own lines and those it takes from its block.
func decDueTimes(e DecEntry) []string {
	return append(append([]string(nil), e.DueLines...), e.blockDue...)
}

// DecEntryDueAt is the time an entry proceeds at: the earliest of its Proceeds at lines that hold a UTC time
// written with a closing Z.
func DecEntryDueAt(e DecEntry) (at time.Time, ok bool) {
	for _, l := range decDueTimes(e) {
		if !decDueRe.MatchString(l) {
			continue
		}
		if sec, good := decEpoch(l); good && (!ok || sec < at.Unix()) {
			at, ok = time.Unix(sec, 0).UTC(), true
		}
	}
	return at, ok
}

// DecEntryDue: the entry is open and the time of one of its Proceeds at lines, to the minute, is not after
// now.
func DecEntryDue(e DecEntry, now time.Time) bool {
	if !DecEntryOpen(e) {
		return false
	}
	for _, l := range decDueTimes(e) {
		if decDueRe.MatchString(l) && l[:16] <= now.UTC().Format("2006-01-02T15:04") {
			return true
		}
	}
	return false
}

// DecEntryRoute picks, from entries in file order, the newest that quotes the route literal for a sprint
// ("retro" or "next"), is a timed decision and was not reversed. The later entry wins.
func DecEntryRoute(entries []DecEntry, to string, sprint string) (DecEntry, bool) {
	want := "ROUTE " + to + " S" + strings.TrimLeft(sprint, "Ss")
	var hit DecEntry
	found := false
	for _, e := range entries {
		if e.ID == "" || decReversedPlainly(e) {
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

// decWroteAt is the time of a Proceeded line in the one form that proceed writes. Any other text dates no call: read
// loosely, a damaged second would count as none.
func decWroteAt(v string) (int64, bool) {
	sec, ok := decEpoch(v)
	return sec, ok && decISO(sec) == v
}

// decCallFailed: the call that wrote the Proceeded line at wrote is known to have failed. failed holds the times of each
// failed call and of its result; the line was written between the two. Nothing else counts as knowing it: a call that
// is in no transcript, or whose end is not, may have done its work.
func decCallFailed(failed []string, wrote string) bool {
	at, ok := decWroteAt(wrote)
	if !ok {
		return false
	}
	for _, l := range failed {
		from, to, _ := strings.Cut(l, " ")
		a, okFrom := decEpoch(from)
		b, okTo := decEpoch(to)
		if okFrom && okTo && a <= at && at <= b {
			return true
		}
	}
	return false
}

// decActsAfter: every act that did not fail is later than wrote, whichever time the block was put up. blocks holds the
// first such act after each. An earlier one may have written the line, or done what it released. A time that cannot be
// read is not later.
func decActsAfter(blocks []string, wrote string) bool {
	at, ok := decWroteAt(wrote)
	for _, b := range blocks {
		_, first, _ := strings.Cut(b, " ")
		if first == "-" {
			continue
		}
		if act, okAct := decEpoch(first); !okAct || act <= at {
			return false
		}
	}
	return ok && len(blocks) > 0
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
			if entID = decIDRe.FindString(decSeen(l)); entID == id {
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
