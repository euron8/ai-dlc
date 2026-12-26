package checks

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The kinds of finding the status rule gives.
const (
	EscKindStatusless    = "statusless"
	EscKindOutOfVocab    = "out-of-vocab"
	EscKindCoreAmbiguity = "core-ambiguity"
)

var escFindingRule = map[string]string{
	EscKindStatusless:    "esc-statusless",
	EscKindOutOfVocab:    "esc-out-of-vocab",
	EscKindCoreAmbiguity: "esc-core-ambiguity",
}

// The classes of an entry row.
const (
	EscClassOpen         = "open"
	EscClassClosed       = "closed"
	EscClassUnclassified = "unclassified"
)

// EscFinding is one thing the status rule found, with the line a person must edit.
type EscFinding struct {
	Kind   string // EscKindStatusless, EscKindOutOfVocab or EscKindCoreAmbiguity
	Path   string
	Line   int
	Token  string // out-of-vocab: the status written; core-ambiguity: the id no ledger carries, "" when none is cited
	Header string // the entry's heading; `**[<id>]**` for an inline entry; "" for a core-ambiguity line
}

// EscRow is one entry of an escalation file: a dated `## ` entry with what stands under it, or one line of
// an inline id with the lines it owns.
type EscRow struct {
	First, Last int    // the entry's own lines, counted from 1
	Status      string // "" when the entry carries none; an inline id's winning status on each of its rows
	Class       string // EscClassOpen, EscClassClosed or EscClassUnclassified
	Header      string
	Inline      bool
}

// EscCount is how many open entries carry one status.
type EscCount struct {
	Status string
	N      int
}

// EscCounts is the open report's counts. An inline id counts once, by its last line.
type EscCounts struct {
	Open, Total int
	Unacted     []EscCount // open entries whose status is not one a reader acts on, by status, first seen first
	Statusless  []EscRow   // open entries with no status
}

// escVocab is the closed set of statuses, read from the two lines that publish it.
type escVocab struct {
	All      map[string]bool
	Terminal map[string]bool
	Sorted   []string
}

// The two lines that publish the set, as they open.
var escVocabLabels = []string{"**S" + "tatus:**", "**Terminal statuses**"}

// escVocabTokens is the tokens a publishing line carries: what follows its first colon, cut at each `|`,
// every character that is no capital or underscore dropped.
func escVocabTokens(line string) []string {
	if i := strings.IndexByte(line, ':'); i >= 0 {
		line = line[i+1:]
	}
	var out []string
	for _, part := range strings.Split(line, "|") {
		var b strings.Builder
		for i := 0; i < len(part); i++ {
			if c := part[i]; base.IsUpperC(c) || c == '_' {
				b.WriteByte(c)
			}
		}
		if b.Len() > 0 {
			out = append(out, b.String())
		}
	}
	return out
}

// escVocabOf derives the set. ok is false when the text gives fewer than two tokens: the set was not read.
func escVocabOf(lines []string) (v escVocab, ok bool) {
	v = escVocab{All: map[string]bool{}, Terminal: map[string]bool{}}
	for _, line := range lines {
		for i, lab := range escVocabLabels {
			if !strings.HasPrefix(line, lab) {
				continue
			}
			for _, tok := range escVocabTokens(line) {
				v.All[tok] = true
				if i == 1 {
					v.Terminal[tok] = true
				}
			}
		}
	}
	for tok := range v.All {
		v.Sorted = append(v.Sorted, tok)
	}
	sort.Strings(v.Sorted)
	return v, len(v.Sorted) >= 2
}

func (v escVocab) class(status string) string {
	switch {
	case status == "" || !v.All[status]:
		return EscClassUnclassified
	case v.Terminal[status]:
		return EscClassClosed
	}
	return EscClassOpen
}

var escCandidateRE = regexp.MustCompile(`PC-S[0-9]+-[A-Z0-9-]+`)

const escCoreWords = "core ambiguity"

// escOpens says whether a text opens with the words given.
func escOpens(t []rune, words string) bool {
	i := 0
	for _, c := range words {
		if i >= len(t) || t[i] != c {
			return false
		}
		i++
	}
	return true
}

// escCoreLabel is the length of the label at the start of a text: the words, in bold or not, and their
// close (`:**`, `**:` or `:`); 0 when the text opens with no label.
func escCoreLabel(t []rune) int {
	n := 0
	if escOpens(t, "**") {
		n = 2
	}
	if !escOpens(t[n:], escCoreWords) {
		return 0
	}
	n += len(escCoreWords)
	for _, c := range []string{":**", "**:", ":"} {
		if escOpens(t[n:], c) {
			return n + len(c)
		}
	}
	return 0
}

// core reads one line for a core-ambiguity field. The field opens the line, after blanks and a list dash;
// or it follows an inline entry's status clause on that entry's opening line, outside any backtick span. A
// field whose whole value is `none` is no field; label says a label was read all the same. ids are the
// push-candidate ids the value cites.
func (r escRule) core(line string, opener bool) (ids []string, field, label bool) {
	orig := []rune(line)
	low := []rune(r.lower(line))
	value := ""
	at := 0
	for at < len(low) && strings.ContainsRune(r.blanks, low[at]) {
		at++
	}
	if escOpens(low[at:], "- ") {
		at += 2
	}
	if n := escCoreLabel(low[at:]); n > 0 {
		value, field = string(orig[at+n:]), true
	} else if opener && strings.Contains(string(low), escCoreWords) {
		// A mention inside backticks is not the field: its colon is taken away before the label is sought.
		inside := false
		for i, c := range low {
			switch {
			case c == '`':
				inside = !inside
			case inside && c == ':':
				low[i] = ';'
			}
		}
		for i := range low {
			if n := escCoreLabel(low[i:]); n > 0 {
				value, field = string(orig[i+n:]), true
				break
			}
		}
	}
	if !field {
		return nil, false, false
	}
	if whole := strings.Trim(r.lower(value), r.blanks); whole == "none" || whole == "none." {
		return nil, false, true
	}
	return escCandidateRE.FindAllString(value, -1), true, true
}

// escCoreLine is one core-ambiguity field line and the ids it cites.
type escCoreLine struct {
	Line int
	IDs  []string
}

// escWideOnly is the blanks of the wide rule that the plain rule takes for letters.
var escWideOnly = strings.TrimPrefix(escBlanksWide, escBlanksPlain)

// escDoubtful names the first line on which a blank outside the plain set would decide what the inline
// entries of a file are: a line of such blanks alone, or one standing where an inline entry's opening line
// needs a blank, or between its status word and the token. 0 when no line does. A line of such blanks alone
// matters only to a file that holds an inline entry, whose lines it would end.
func escDoubtful(lines []string, inline bool) int {
	for i, line := range lines {
		if inline && !escPlain.blank(line) && escWide.blank(line) {
			return i + 1
		}
		rest, is := strings.CutPrefix(line, "**[")
		if !is {
			continue
		}
		end := strings.Index(rest, "]**")
		if end < 0 {
			continue
		}
		rest = rest[end+len("]**"):]
		word := strings.TrimLeft(rest, escBlanksWide)
		gap := rest[:len(rest)-len(word)]
		for _, w := range []string{"S" + "tatus:", "s" + "tatus:"} {
			tail, has := strings.CutPrefix(word, w)
			if !has || gap == "" {
				continue
			}
			if strings.ContainsAny(gap, escWideOnly) || strings.ContainsAny(firstRune(strings.TrimLeft(tail, escBlanksPlain)), escWideOnly) {
				return i + 1
			}
		}
	}
	return 0
}

func firstRune(s string) string {
	for _, c := range s {
		return string(c)
	}
	return ""
}

// escStatusRead is an escalation file as the status rule reads it.
type escStatusRead struct {
	Judged   int          // the status tokens compared with the set
	Findings []EscFinding // statusless and out-of-vocab, by line
	Core     []escCoreLine
	Entries  []EscRow // one row per dated entry, then one per inline line
	Open     []EscRow // one row per dated entry, then one per inline id
}

// escStatusOf reads a parsed escalation file against the set.
//
// Three groupings are judged, each as its readers need it. Every `## ` and `### ` record that carries a
// status is compared with the set. A dated `## ` heading is an entry, the `### ` records under it folded in:
// with no status it is statusless, and it gives one row. Every line that opens an inline entry is compared
// with the set and gives one row; an id's last line carries its status.
func escStatusOf(path string, d record.SuppressEntryDoc, v escVocab) (escStatusRead, error) {
	var out escStatusRead
	inline := len(d.Inline) > 0
	for _, line := range d.Lines {
		inline = inline || strings.HasPrefix(line, "**[")
	}
	if n := escDoubtful(d.Lines, inline); n > 0 {
		return out, fmt.Errorf("line %d: a blank outside the plain set decides how the inline entries read; they cannot be told apart", n)
	}
	for _, e := range d.Group(record.SuppressGroupEvery) {
		if e.Status == "" {
			continue
		}
		if strings.Contains(e.Header, "\t") {
			return out, fmt.Errorf("line %d: the heading holds a tab, so its status cannot be told from its text", e.Line)
		}
		out.Judged++
		if !v.All[e.Status] {
			out.Findings = append(out.Findings, EscFinding{Kind: EscKindOutOfVocab, Path: path, Line: e.StatusAt, Token: e.Status, Header: e.Header})
		}
	}
	for _, e := range d.Group(record.SuppressGroupDated) {
		if e.Status == "" {
			out.Findings = append(out.Findings, EscFinding{Kind: EscKindStatusless, Path: path, Line: e.Line, Header: e.Header})
		}
		row := EscRow{First: e.Line, Last: e.End, Status: e.Status, Class: v.class(e.Status), Header: e.Header}
		out.Entries, out.Open = append(out.Entries, row), append(out.Open, row)
	}
	last := map[string]string{}
	for _, e := range d.Group(record.SuppressGroupInline) {
		last[e.ID] = e.Status
		out.Open = append(out.Open, EscRow{First: e.Line, Last: e.End, Status: e.Status, Class: v.class(e.Status), Header: e.Header, Inline: true})
	}
	for _, o := range d.Inline {
		if strings.Contains(o.ID, "\t") {
			return out, fmt.Errorf("line %d: the inline id holds a tab, so its status cannot be told from its text", o.Line)
		}
		out.Judged++
		header := "**[" + o.ID + "]**"
		if !v.All[o.Status] {
			out.Findings = append(out.Findings, EscFinding{Kind: EscKindOutOfVocab, Path: path, Line: o.Line, Token: o.Status, Header: header})
		}
		out.Entries = append(out.Entries, EscRow{First: o.Line, Last: o.End, Status: last[o.ID], Class: v.class(last[o.ID]), Header: header, Inline: true})
	}
	sort.SliceStable(out.Findings, func(i, j int) bool { return out.Findings[i].Line < out.Findings[j].Line })

	for i, line := range d.Lines {
		if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			continue
		}
		opener, _ := d.InInline(i + 1)
		if opener && strings.ContainsAny(line, escResized) && strings.Contains(escWide.lower(line), escCoreWords) {
			return out, fmt.Errorf("line %d: the inline entry's line holds a capital whose small form has another length, so where a core-ambiguity field on it starts cannot be told", i+1)
		}
		ids, field, label := escPlain.core(line, opener)
		wideIDs, wideField, wideLabel := escWide.core(line, opener)
		if field != wideField || label != wideLabel || !reflect.DeepEqual(ids, wideIDs) {
			return out, fmt.Errorf("line %d: a blank or a letter outside the plain set decides whether the line is a core-ambiguity field; it cannot be told", i+1)
		}
		if field {
			out.Core = append(out.Core, escCoreLine{Line: i + 1, IDs: ids})
		}
	}
	return out, nil
}

// escCoreFindings scores the core-ambiguity lines against the ledgers' ids. With no ledger file every line
// fails; a line citing no id fails; each cited id no ledger heading carries fails.
func escCoreFindings(path string, core []escCoreLine, ids map[string]bool, ledgers int) []EscFinding {
	var out []EscFinding
	for _, c := range core {
		switch {
		case ledgers == 0, len(c.IDs) == 0:
			out = append(out, EscFinding{Kind: EscKindCoreAmbiguity, Path: path, Line: c.Line})
		default:
			for _, id := range c.IDs {
				if !ids[id] {
					out = append(out, EscFinding{Kind: EscKindCoreAmbiguity, Path: path, Line: c.Line, Token: id})
				}
			}
		}
	}
	return out
}

// escCoreText is a core-ambiguity finding's words.
func escCoreText(f EscFinding, ledgers int) string {
	const remedy = "; file the push candidate and cite it on this line: deleting the field is not the remedy"
	switch {
	case ledgers == 0:
		return "no push-candidate ledger is there to resolve its id" + remedy
	case f.Token == "":
		return "cites no PC-S<N>-<SLUG> id" + remedy
	}
	return "cites " + f.Token + ", which no ledger heading carries" + remedy
}

// The statuses whose entry bodies a reader acts on, in the order the open report prints them.
var escActedOn = []string{escHardBlock, "DEFERRAL_REQUEST"}

const escOpenBudget = 12000 // bytes of entry body the open report prints

// escRowLabel is a row as the open report names it.
func escRowLabel(r EscRow) string { return fmt.Sprintf("L%d-%d %s", r.First, r.Last, r.Header) }

// escOpenReport is the open report: each acted-on entry's heading and body, hard blocks first, a body left
// out once the budget is spent named by its line range; the open entries with no status; the count of open
// entries per status nobody acts on; and the count of open entries of all.
func escOpenReport(rows []EscRow, lines []string, v escVocab, budget int) (out []string, counts EscCounts, truncated int) {
	var cut []string
	for _, want := range escActedOn {
		for _, r := range rows {
			if r.Status != want || v.Terminal[r.Status] {
				continue
			}
			out = append(out, escRowLabel(r))
			body := ""
			if r.First < r.Last && r.Last <= len(lines) {
				body = strings.TrimRight(strings.Join(lines[r.First:r.Last], "\n"), "\n")
			}
			if len(body) > budget {
				truncated++
				cut = append(cut, fmt.Sprintf("TRUNCATED read lines %d-%d", r.First, r.Last))
				continue
			}
			budget -= len(body)
			if body != "" {
				out = append(out, body)
			}
		}
	}
	at := map[string]int{}
	for _, r := range rows {
		counts.Total++
		if v.Terminal[r.Status] {
			continue
		}
		counts.Open++
		switch {
		case r.Status == escActedOn[0] || r.Status == escActedOn[1]:
		case r.Status == "":
			counts.Statusless = append(counts.Statusless, r)
		default:
			i, seen := at[r.Status]
			if !seen {
				i = len(counts.Unacted)
				at[r.Status] = i
				counts.Unacted = append(counts.Unacted, EscCount{Status: r.Status})
			}
			counts.Unacted[i].N++
		}
	}
	if len(counts.Statusless) > 0 {
		out = append(out, "STATUSLESS-OPEN:")
		for _, r := range counts.Statusless {
			out = append(out, escRowLabel(r))
		}
	}
	for _, c := range counts.Unacted {
		out = append(out, fmt.Sprintf("OPEN-UNACTED %s %d", c.Status, c.N))
	}
	if truncated > 0 {
		out = append(out, fmt.Sprintf("TRUNCATED %d body(ies); each range below is one entry:", truncated))
		out = append(out, cut...)
	}
	out = append(out, fmt.Sprintf("OPEN %d of %d", counts.Open, counts.Total))
	return out, counts, truncated
}

// escEntryLine is one row as the entries verb prints it.
func escEntryLine(r EscRow) string {
	status := r.Status
	if status == "" {
		status = "-"
	}
	return fmt.Sprintf("ENTRY\t%d-%d\t%s\t%s\t%s", r.First, r.Last, status, r.Class, r.Header)
}

// escStatusExit is the status rule's exit: a statusless or out-of-vocab finding is 1; then a ledger that
// could not be read is 2; then a core-ambiguity finding is 1.
func escStatusExit(status, core int, ledgerFailed bool) int {
	switch {
	case status > 0:
		return 1
	case ledgerFailed:
		return 2
	case core > 0:
		return 1
	}
	return 0
}
