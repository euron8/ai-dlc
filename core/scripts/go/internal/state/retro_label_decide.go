package state

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// Does a held, deferred or operator-labelled item name words of the operator that can be found?

// RetroLabelEntry is one item of a backlog file, in file order. An item is a heading of level two or more; its
// id is the first CO- word of the heading, else its first word. It runs to the next heading at or above its own
// level, or to one that carries a CO- word of its own.
type RetroLabelEntry struct {
	Heading int    // the heading's line, from 1
	Status  int    // the line of its first Status, 0 for none
	Token   string // the Status text's first word in capitals, IN-SPRINT for two words; "" for none
	ID      string // "" when the heading has no word
	// For each of retroLocales, since the locale decides which lines name an operator label:
	Text     [2]string // the Status text, then each operator line, blanks collapsed
	Operator [2]bool   // a line of it names an operator hold, deferral, label or directive
}

const retroStatusLabel = "**Status:**"

var (
	retroCarryRe    = regexp.MustCompile(`CO-[A-Za-z0-9_.-]+`)
	retroOperatorRe = regexp.MustCompile(`operator[- ](held|hold|deferred|labelled|labeled|directive)|held by operator`)
	retroLabelRe    = regexp.MustCompile(`(^|[^0-9A-Za-z])(held|hold|deferred|operator directive|operator-labelled|operator-labeled)([^0-9A-Za-z]|$)`)
	retroLocatorRe  = regexp.MustCompile(`operator-(requests|answers)-history\.md(:[0-9]+| SHA256 [0-9a-f]{64})|DP-[0-9]+-[0-9]+`)
	retroHistLineRe = regexp.MustCompile(`operator-(requests|answers)-history\.md:[0-9]+`)
	retroBlanksRe   = regexp.MustCompile(`[ \t]+`)
)

// retroLocale is what differs between the C locale and a UTF-8 one for the shell's own check. Each row is judged
// once under either, and the worse answer counts.
type retroLocale struct {
	size  func(string) int
	fold  func(string) string
	space func(rune) bool
}

var retroLocales = [2]retroLocale{
	{func(s string) int { return len(s) }, base.LowerASCII, func(r rune) bool { return r < utf8.RuneSelf && base.IsSpaceC(byte(r)) }},
	{utf8.RuneCountInString, base.FoldEither, base.IsSpaceEither},
}

// quoted is each text of twelve characters or more that stands in quotes behind the word before.
func (c retroLocale) quoted(text, before string) []string {
	var out []string
	for {
		at := strings.Index(text, before+`"`)
		if at < 0 {
			return out
		}
		text = text[at+len(before)+1:]
		in, rest, closed := strings.Cut(text, `"`)
		if closed && c.size(in) >= 12 {
			out, text = append(out, in), rest
		}
	}
}

// retroOneBlank makes every run of blanks one space.
func retroOneBlank(s string) string { return retroBlanksRe.ReplaceAllString(s, " ") }

// operatorLine: the text names an operator label. A directive on the line that says who filed the item is
// no label.
func (c retroLocale) operatorLine(text, line string) bool {
	l := c.fold(text)
	if strings.HasPrefix(line, "**Filed:**") {
		l = strings.NewReplacer("operator-directive", "", "operator directive", "").Replace(l)
	}
	return retroOperatorRe.MatchString(l)
}

// RetroLabelEntries reads the items of a backlog file.
func RetroLabelEntries(data []byte) []RetroLabelEntry {
	var out []RetroLabelEntry
	var e *RetroLabelEntry
	level := 0
	for i, l := range retroLines(string(data)) {
		if n, _ := retroHeading(l); n >= 2 {
			head := strings.TrimLeft(l[n:], " ")
			id := retroCarryRe.FindString(head)
			if e != nil && e.ID != "" && n > level && id == "" {
				continue
			}
			if id == "" {
				if f := base.FieldsBlank(head); len(f) > 0 {
					id = f[0]
				}
			}
			out = append(out, RetroLabelEntry{Heading: i + 1, ID: id})
			e, level = &out[len(out)-1], n
			continue
		}
		if e == nil || e.ID == "" {
			continue
		}
		rest := l
		if at := strings.Index(l, retroStatusLabel); at >= 0 && e.Status == 0 {
			e.Status, e.Token = i+1, retroStatusToken(l[at+len(retroStatusLabel):])
			// The Status text comes first, whatever stood above it.
			for k := range e.Text {
				e.Text[k] = retroOneBlank(l[at:]) + e.Text[k]
			}
			rest = l[:at]
		}
		for k, c := range retroLocales {
			if c.operatorLine(rest, l) {
				e.Operator[k] = true
				e.Text[k] += " " + retroOneBlank(rest)
			}
		}
	}
	return out
}

func retroStatusToken(s string) string {
	word := func(w string) string {
		w = strings.NewReplacer("`", "", "*", "").Replace(w)
		w = strings.TrimFunc(w, func(r rune) bool { return r > 0x7f || !(base.IsAlnumC(byte(r)) || r == '_' || r == '-') })
		return base.UpperASCII(w)
	}
	f := base.FieldsAwk(s)
	if len(f) == 0 {
		return ""
	}
	t := word(f[0])
	if t == "IN" && len(f) > 1 && word(f[1]) == "SPRINT" {
		return "IN-SPRINT"
	}
	return t
}

// retroLabelFiles is what the label check reads. A history has no key when its file is not there.
type retroLabelFiles struct {
	backlog, snapshot []byte
	haveSnapshot      bool
	histories         map[string]record.DecHistPlaces // by file name
	escalations       [][]byte                        // each escalation file
}

const retroSnapshotItem = "pipeline-snapshot"

// retroLabelRow is one thing that may carry a label.
type retroLabelRow struct {
	key, id  string
	texts    [2]string // for each of retroLocales
	operator [2]bool
}

func retroLabelRows(f retroLabelFiles) []retroLabelRow {
	var out []retroLabelRow
	for _, e := range RetroLabelEntries(f.backlog) {
		if e.ID != "" && (e.Status > 0 || e.Operator[0] || e.Operator[1]) {
			row := retroLabelRow{e.ID, e.ID, e.Text, e.Operator}
			if strings.HasPrefix(e.ID, retroSnapshotItem+":") { // an item named so is taken for a line of the snapshot
				row.key = retroSnapshotItem
			}
			out = append(out, row)
		}
	}
	var records []string
	for i, l := range retroLines(string(f.snapshot)) {
		low, text := base.FoldEither(l), retroOneBlank(l)
		if strings.Contains(low, "operator source:") {
			records = append(records, text)
		} else if retroOperatorRe.MatchString(low) {
			out = append(out, retroLabelRow{retroSnapshotItem, retroSnapshotItem + ":" + strconv.Itoa(i+1), [2]string{text, text}, [2]bool{true, true}})
		}
	}
	// A line of the snapshot has no Status to write on: its source is a record of its own that quotes it. A record
	// can quote what an earlier one added.
	for n := range out {
		row := &out[n]
		if !strings.HasPrefix(row.id, retroSnapshotItem+":") {
			continue
		}
		for k, c := range retroLocales {
			for _, rec := range records {
				if q := c.quoted(rec, "for "); len(q) > 0 && strings.Contains(row.texts[k], q[0]) {
					row.texts[k] += " " + rec
				}
			}
		}
	}
	return out
}

// histText is the text a line locator points at: the line, or the whole entry when the line is its heading. A `## `
// line in the body of a sound entry is no heading (record.DecHistPlaces.Heads): it is one line of the operator's
// words, and the entry it stands in goes on past it. Each line ends at its first NUL, as in the shell, and the runs
// of space are collapsed. It is "" for no such line, for a stray heading (record.DecHistPlaces.Stray) and for text
// that is not UTF-8.
func (c retroLocale) histText(h record.DecHistPlaces, line string) string {
	lines := h.Lines()
	line = strings.TrimLeft(line, "0")
	if line == "" || len(line) > 9 || retroAtoi(line) > len(lines) {
		return ""
	}
	n := retroAtoi(line)
	if h.Stray(n) {
		return ""
	}
	cut := func(l string) string {
		l, _, _ = strings.Cut(l, "\x00")
		return l
	}
	raw, text := lines[n-1], cut(lines[n-1])
	if h.Heads(n) {
		for n++; n <= len(lines) && !h.Heads(n); n++ {
			raw, text = raw+"\n"+lines[n-1], text+" "+cut(lines[n-1])
		}
	}
	if !utf8.ValidString(raw) {
		return ""
	}
	return strings.Join(strings.FieldsFunc(text, c.space), " ")
}

// retroHistHash: the history holds the hash on a line of its own outside the text of a message, in an entry or in none.
func retroHistHash(h record.DecHistPlaces, sha string) bool {
	for i, l := range h.Lines() {
		if l == "- SHA256: "+sha && h.Place(i+1) == record.DecHistOutside {
			return true
		}
	}
	return false
}

// retroClosedLines are the lines that say when a decision was closed. The shell joins the files before it reads
// lines, in an order that depends on the locale: a file with no line end at its end runs into the next, whichever
// that is. When a file of one line does so any number of files can make up a line: then why says so and none counts.
func retroClosedLines(files [][]byte, loc string) (out []string, why string) {
	var all []string
	for i, f := range files {
		lines := retroLines(string(f))
		all = append(all, lines...)
		if len(files) == 1 || len(f) == 0 || f[len(f)-1] == '\n' {
			continue
		}
		if len(lines) == 1 {
			return nil, "(an escalation file of one line has no line end)"
		}
		for j, next := range files {
			if j != i && len(next) > 0 {
				all = append(all, lines[len(lines)-1]+retroLines(string(next))[0])
			}
		}
	}
	for _, l := range all {
		if strings.Contains(l, "**Veto window:**") && strings.Contains(l, "closed — "+loc+" — ") {
			out = append(out, l)
		}
	}
	return out, ""
}

// locatorHolds: the locator leads to words of the operator, and a line locator to one of the quotes. A decision
// that was closed more than once has to lead there each time.
func (c retroLocale) locatorHolds(f retroLabelFiles, loc string, quotes []string) (ok bool, why string) {
	if strings.HasPrefix(loc, "DP-") {
		closed, why := retroClosedLines(f.escalations, loc)
		ok := len(closed) > 0
		for _, l := range closed {
			name, line, found := strings.Cut(retroHistLineRe.FindString(l), ":")
			ok = ok && found && c.histText(f.histories[name], line) != ""
		}
		return ok, why
	}
	name := loc[:strings.Index(loc, ".md")+len(".md")]
	h, there := f.histories[name]
	if !there {
		return false, "(no such file)"
	}
	if sha, found := strings.CutPrefix(loc[len(name):], " SHA256 "); found {
		return retroHistHash(h, sha), ""
	}
	text := c.histText(h, loc[len(name)+1:])
	return slices.ContainsFunc(quotes, func(q string) bool { return strings.Contains(text, q) }), ""
}

// quotes are the quotes of a row that are long enough to tell one message from another.
func (c retroLocale) quotes(text string) []string {
	var out []string
	for _, q := range c.quoted(text, "") {
		q = strings.ReplaceAll(retroOneBlank(q), "\r", "")
		if q = strings.TrimSuffix(strings.TrimPrefix(q, " "), " "); c.size(q) >= 12 {
			out = append(out, q)
		}
	}
	return out
}

// The verdicts on a row, each worse than the one before.
const (
	retroUnlabelled = iota
	retroBacked
	retroUnbacked
	retroStale
)

// judge is the verdict on a row, and for a stale one the locators that do not resolve.
func (c retroLocale) judge(f retroLabelFiles, text string, operator bool) (verdict int, bad string) {
	if !operator && !retroLabelRe.MatchString(c.fold(text)) {
		return retroUnlabelled, ""
	}
	locs := retroLocatorRe.FindAllString(text, -1)
	if len(locs) == 0 {
		return retroUnbacked, ""
	}
	quotes := c.quotes(text)
	for _, loc := range locs {
		if ok, why := c.locatorHolds(f, loc, quotes); !ok {
			bad += " " + loc + why
		}
	}
	if bad != "" {
		return retroStale, bad
	}
	return retroBacked, ""
}

// retroLabelReport is what the check found.
type retroLabelReport struct {
	rows                                                   int
	checked, labelled, backed, stale, unbacked, unlabelled int
	notFound, lines                                        []string
}

// retroLabelItems are the ids of a list, each once. An id is taken as written, blanks and all.
func retroLabelItems(list string) []string {
	var out []string
	for _, it := range strings.Split(list, ",") {
		if base.TrimBlank(it) != "" && !retroHas(out, it) {
			out = append(out, it)
		}
	}
	return out
}

// retroLabelCheck judges the rows whose id stands in the list, ids with commas between them. An id that holds a comma
// itself is found in it too.
func retroLabelCheck(f retroLabelFiles, list string) retroLabelReport {
	var r retroLabelReport
	found := map[string]bool{retroSnapshotItem: f.haveSnapshot}
	rows := retroLabelRows(f)
	r.rows = len(rows)
	for _, row := range rows {
		if !strings.Contains(","+list+",", ","+row.key+",") {
			continue
		}
		found[row.key] = true
		r.checked++
		verdict, bad := retroLocales[0].judge(f, row.texts[0], row.operator[0])
		if v, b := retroLocales[1].judge(f, row.texts[1], row.operator[1]); v > verdict {
			verdict, bad = v, b
		}
		switch verdict {
		case retroUnlabelled:
			r.unlabelled++
			continue
		case retroBacked:
			r.backed++
		case retroUnbacked:
			r.unbacked++
			r.lines = append(r.lines, "  unbacked  "+row.id+"  (no operator locator on the Status line or an operator line)")
		case retroStale:
			r.stale++
			r.lines = append(r.lines, "  stale     "+row.id+"  (does not resolve:"+bad+")")
		}
		r.labelled++
	}
	for _, it := range retroLabelItems(list) {
		if !found[it] {
			r.notFound = append(r.notFound, it)
		}
	}
	return r
}

func (r retroLabelReport) summary() string {
	s := fmt.Sprintf("LABEL-SOURCE: checked=%d labelled=%d backed=%d stale=%d unbacked=%d unlabelled=%d", r.checked, r.labelled, r.backed, r.stale, r.unbacked, r.unlabelled)
	return s + r.missing()
}

func (r retroLabelReport) missing() string {
	s := fmt.Sprintf(" notfound=%d", len(r.notFound))
	if len(r.notFound) > 0 {
		s += " ( " + strings.Join(r.notFound, " ") + " )"
	}
	return s
}

// retroLabelDecision is the one decision put to the operator for every label with no source that resolves.
func (r retroLabelReport) decision(sprint string) string {
	dp := "DP-" + sprint + "-<n>"
	return fmt.Sprintf(`LABEL-SOURCE: DECISION to surface -- %d stale and %d unbacked label(s) listed above. This never blocks.
  1. Put them as ONE operator decision with the recommendation "keep it as labelled" (SKILL.md Rule 11(a): a
     %s pending decision, work dispatched under the recommendation; work under a kept hold is nothing).
     Header: "Operator source for held/deferred labels".
  2. When the operator answers and the window closes, write onto each listed backlog item (its Status line, or the line carrying its operator label when it has none) its
     %s id, or: operator source: <history file>:<line of the reply's entry> "<verbatim quote>"
     (or its SHA256 locator). A listed %s:<line> row has no Status line: write ONE record once,
     %s --activity 'operator source: for "<verbatim text of the row, 12+ chars>" <history file>:<line> "<verbatim quote>"'
     (or its %s id in place of the locator and quote); the row then reads backed. This program then
     reports the item backed, and it is never asked again.
  3. A label the operator corrects or drops is edited on the item before the work is planned.
`, r.stale, r.unbacked, dp, dp, retroSnapshotItem, base.Command(record.SnapshotUpdateVerb), dp)
}
