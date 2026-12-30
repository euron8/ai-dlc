package checks

import (
	"math"
	"strconv"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The decisions of `check scope-confirmation`: the operator confirmed the sprint's scope, every part of the
// ask the scope deferred is a filed carry-over item, and no live deferral request names a confirmed item.

// ScopeVerb is the verb's name after the program.
const ScopeVerb = "check scope-confirmation"

// The answers of the check, in Values["outcome"].
const (
	ScopeConfirmed = "confirmed"
	ScopePending   = "pending"
	ScopeRefused   = "refused"
)

// Why an answer is pending, in Values["cause"].
const (
	ScopeNoRecord     = "no-routing-record"
	ScopeUnverifiable = "unverifiable"
	ScopeNoAnswers    = "no-answers-file"
	ScopeLegacy       = "legacy-record"
)

// ScopeRelease is the first release whose routing record owes the deferred items.
const ScopeRelease = "0.659.0"

// The routing record's fields.
const (
	scopeValueField    = "scope_confirmed"
	scopeCiteField     = "scope_confirmed_cite"
	scopeSprintField   = "sprint_id"
	scopeDeferredField = "scope_deferred_items"
	scopeRequestField  = "user_request_verbatim"
	scopeDeferral      = "DEFERRAL_REQUEST"
)

var (
	scopeShaRe      = regexp.MustCompile(`^- SHA256: ([0-9a-f]+)$`)
	scopeHexRe      = regexp.MustCompile(`^[0-9a-f]+$`)
	scopeDigitsRe   = regexp.MustCompile(`^[0-9]+$`)
	scopeDecisionRe = regexp.MustCompile(`^DP-[0-9]+-[0-9]+$`)
	scopeStampRe    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	scopeStampInRe  = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z`)
	scopeFractionRe = regexp.MustCompile(`(\.[0-9]+)?Z?$`)
	scopeAlsoRe     = regexp.MustCompile(`CO-S[0-9]*-[A-Z0-9-]*`)
	scopeItemRe     = regexp.MustCompile(`^CO-S[0-9]+-[A-Z0-9-]+$`)
	scopeNamedRe    = regexp.MustCompile(`CO-S[0-9]+-[A-Z0-9-]*[A-Z0-9]`)
	scopeCommitRe   = regexp.MustCompile(`^C [0-9]+$`)
	scopeTokenRe    = regexp.MustCompile(`[A-Z_]+`)
)

// scopeStatusLabel is the bold status label an entry's own status line opens with, in both its spellings.
var scopeStatusLabel = regexp.MustCompile(`^\*\*[S` + `s]tatus` + `:\*\*`)

// ScopeEntry is one entry of an operator history: its time as written, the hash of its own field line, and
// the operator's own lines.
type ScopeEntry struct {
	Time, Sha string
	Body      []string
	Malformed bool
}

// ScopeEntriesOf reads a history's entries. The hash is the first field line that is a hash line of
// lower-case hex to its end.
func ScopeEntriesOf(l record.DecHistList) []ScopeEntry {
	out := make([]ScopeEntry, 0, len(l.Entries))
	for _, e := range l.Entries {
		s := ScopeEntry{Malformed: e.Malformed}
		s.Time, _, _ = strings.Cut(e.Heading, " ")
		for _, f := range e.Fields {
			if m := scopeShaRe.FindStringSubmatch(f); m != nil {
				s.Sha = m[1]
				break
			}
		}
		for _, b := range e.Lines {
			if !b.Quoted {
				s.Body = append(s.Body, b.Text)
			}
		}
		out = append(out, s)
	}
	return out
}

// ScopeCited finds the newest well-formed entry carrying the hash. malformed is true when only malformed
// entries carry it.
func ScopeCited(entries []ScopeEntry, sha string) (e ScopeEntry, found, malformed bool) {
	for _, x := range entries {
		switch {
		case sha == "" || x.Sha != sha:
		case x.Malformed:
			malformed = true
		default:
			e, found = x, true
		}
	}
	return e, found, malformed && !found
}

// ScopeAlso lists the carry-over ids written on any of the record's deferred-items lines: each is bound
// into the check of a timed decision.
func ScopeAlso(snapshot string) []string {
	var out []string
	for _, line := range strings.Split(snapshot, "\n") {
		if v, ok := scopeAfterField(scopeUnstarred(line), false); ok {
			out = append(out, scopeAlsoRe.FindAllString(v, -1)...)
		}
	}
	return out
}

// scopeAfterField is what follows the first `scope_deferred_items`, blanks and a colon on a line. wide counts
// the blanks outside ASCII too.
func scopeAfterField(line string, wide bool) (string, bool) {
	for {
		_, rest, ok := strings.Cut(line, scopeDeferredField)
		if !ok {
			return "", false
		}
		if v, ok := strings.CutPrefix(falsifyTrimLeft(rest, wide), ":"); ok {
			return v, true
		}
		line = rest
	}
}

const scopeBlanks = " \t\n\v\f\r"

// ScopeDeferredDoubt says whether some line would hold the deferred items, or hold others, if the blanks
// outside ASCII counted as blanks before the colon: such a record is not read.
func ScopeDeferredDoubt(snapshot string) bool {
	for _, line := range strings.Split(snapshot, "\n") {
		for _, l := range []string{scopeUnmarked(line), scopeUnstarred(line)} {
			plain, a := scopeAfterField(l, false)
			if wide, b := scopeAfterField(l, true); a != b || plain != wide {
				return true
			}
		}
	}
	return false
}

// scopeUnstarred is a line without its asterisks and backticks, two underscores read as a blank.
func scopeUnstarred(line string) string {
	return strings.NewReplacer("*", "", "`", "", "__", " ").Replace(line)
}

// scopeUnmarked is a line without its `**`, `__` and backticks.
func scopeUnmarked(line string) string {
	// One after the other: dropping `**` can bring two underscores together.
	for _, mark := range []string{"**", "__", "`"} {
		line = strings.ReplaceAll(line, mark, "")
	}
	return line
}

// ScopeDeferred is the record's deferred items as written: the rest of the first line that holds the field,
// with every `**`, `__` and backtick dropped and the blanks around it cut. has is false for no such line.
func ScopeDeferred(snapshot string) (value string, has bool) {
	for _, line := range strings.Split(snapshot, "\n") {
		if v, ok := scopeAfterField(scopeUnmarked(line), false); ok {
			return strings.Trim(v, scopeBlanks), true
		}
	}
	return "", false
}

// ScopeDeferredList reads the value: none, or the text inside a bracketed list. ok is false for anything
// else.
func ScopeDeferredList(value string) (list string, none, ok bool) {
	if rest, is := strings.CutPrefix(value, "none"); is && (rest == "" || strings.IndexByte(scopeBlanks+".,;", rest[0]) >= 0) {
		return "", true, true
	}
	if rest, is := strings.CutPrefix(value, "["); is {
		if list, _, is = strings.Cut(rest, "]"); is {
			return list, false, true
		}
	}
	return "", false, false
}

// ScopeListed cuts a list into its words, at commas, spaces and tabs.
func ScopeListed(list string) []string {
	return strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
}

// ScopeRatified is the ids a list lets the scope defer: its words, cut at commas and spaces alone.
func ScopeRatified(list string) map[string]bool {
	out := map[string]bool{}
	for _, id := range strings.Split(strings.ReplaceAll(list, ",", " "), " ") {
		out[id] = true
	}
	return out
}

// ScopeItemOK says whether a word is a carry-over id: `CO-S<n>-<DESCRIPTOR>`.
func ScopeItemOK(id string) bool { return scopeItemRe.MatchString(id) }

// ScopeBacklogStatus reads an item's status out of the backlog's lines. The item is the first heading of
// three marks whose next word is the id, up to the next line opening `# `, `## ` or `### `; its status is
// what follows the status label on the first of its lines that carries one. filed is false for no such
// heading, stated false for no such line.
func ScopeBacklogStatus(lines []string, id string) (status string, filed, stated bool) {
	const closed, open = "**S" + "tatus:**", "**S" + "tatus: "
	for _, line := range lines {
		if !filed {
			w := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' })
			filed = len(w) > 1 && w[0] == "###" && w[1] == id
			continue
		}
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "### ") {
			return "", true, false
		}
		for _, label := range []string{closed, open} {
			if _, after, ok := strings.Cut(line, label); ok {
				return strings.TrimLeftFunc(after, anchorIsBlank), true, true
			}
		}
	}
	return "", filed, false
}

// ScopeStampedAt reads a history of the version stamp, newest commit first or not: a line `C <seconds>` for
// each commit, then its patch. It is the earliest commit that stamped the release or a later one.
func ScopeStampedAt(log string) (at int64, ok bool) {
	var t int64
	for _, line := range strings.Split(log, "\n") {
		if scopeCommitRe.MatchString(line) {
			// A time past any integer is taken for the earliest one: the field is then owed.
			if t, _ = strconv.ParseInt(line[2:], 10, 64); t == math.MaxInt64 {
				t = 0
			}
			continue
		}
		v, is := strings.CutPrefix(line, "+version:")
		if !is {
			continue
		}
		v = strings.TrimLeft(v, scopeBlanks)
		if v != "" && scopeAtLeast(v, ScopeRelease) && (!ok || t < at) {
			at, ok = t, true
		}
	}
	return at, ok
}

// ScopeGitSays says whether a line of git's messages is a fatal one that opens with the first text and holds the
// others after it. A path that git quotes in another message is not taken for it.
func ScopeGitSays(stderr []byte, first string, more ...string) bool {
	for _, line := range strings.Split(string(stderr), "\n") {
		rest, is := strings.CutPrefix(line, "fatal: "+first)
		for _, m := range more {
			is = is && strings.Contains(rest, m)
		}
		if is {
			return true
		}
	}
	return false
}

// scopeAtLeast compares two versions by the numbers of their first three parts.
func scopeAtLeast(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	part := func(p []string, i int) int {
		if i >= len(p) {
			return 0
		}
		n, _ := strconv.Atoi(p[i][:coverageDigits(p[i], 0)])
		return n
	}
	for i := 0; i < 3; i++ {
		if m, n := part(x, i), part(y, i); m != n {
			return m > n
		}
	}
	return true
}

// ScopeAnswerTime reads an entry's time, whole seconds in UTC. ok is false for anything else.
func ScopeAnswerTime(s string) (int64, bool) {
	if !scopeStampRe.MatchString(s) {
		return 0, false
	}
	t, err := time.Parse(time.RFC3339, s)
	return t.Unix(), err == nil
}

// ScopeTimedStamp is the time a timed decision's answer opens with, in whole seconds.
func ScopeTimedStamp(s string) string { return scopeFractionRe.ReplaceAllString(s, "") + "Z" }

// ScopeReplyConfirms says whether one of the reply's lines is the confirmation itself, alone or followed
// by a blank and more, with a closing `(Recommended)` cut.
func ScopeReplyConfirms(reply, confirmation string) bool {
	for _, l := range strings.Split(reply, "\n") {
		l = strings.TrimSuffix(l, " (Recommended)")
		if l == confirmation || strings.HasPrefix(l, confirmation+" ") {
			return true
		}
	}
	return false
}

// ScopeNamed lists the carry-over ids a text names, each once.
func ScopeNamed(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, id := range scopeNamedRe.FindAllString(text, -1) {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// ScopeLocked is what a deferral is held against.
type ScopeLocked struct {
	Sprint   string          // the sprint's number: its own items are confirmed; "" when not known
	Asked    map[string]bool // the ids the operator's ask names
	Deferred map[string]bool // the ids the operator let the scope defer
	From     string          // the time of the scope answer; "" judges every deferral
}

// ScopeHit is a live deferral of a confirmed item.
type ScopeHit struct {
	Entry string
	IDs   []string
}

// ScopeDeferrals judges every live deferral request of an escalation file. An entry is live when its status
// is DEFERRAL_REQUEST, read either as the first word of capitals after the label its last status line opens
// with, or as the entry reader reads it. One filed before the scope answer is passed over; one that names
// an id the operator let the scope defer is ratified. scanned counts the live ones judged.
func ScopeDeferrals(d record.SuppressEntryDoc, l ScopeLocked) (hits []ScopeHit, scanned int) {
	judge := func(entry, at, text string) {
		if at != "" && l.From != "" && at < l.From {
			return
		}
		scanned++
		var ids []string
		for _, id := range ScopeNamed(text) {
			if l.Deferred[id] {
				return
			}
			if l.Asked[id] || l.Sprint != "" && strings.HasPrefix(id, "CO-S"+l.Sprint+"-") {
				ids = append(ids, id)
			}
		}
		if ids != nil {
			hits = append(hits, ScopeHit{entry, ids})
		}
	}
	for _, e := range d.Group(record.SuppressGroupLineStart) {
		first := ""
		for _, line := range e.Body {
			if m := scopeStatusLabel.FindString(line); m != "" {
				if tok := scopeTokenRe.FindString(line[len(m):]); tok != "" {
					first = tok
				}
			}
		}
		if e.Status == scopeDeferral || first == scopeDeferral {
			judge(e.Header, scopeStampInRe.FindString(e.Header), e.Header+"\n"+strings.Join(e.Body, "\n"))
		}
	}
	// An inline entry: the last line written for an id wins, and its time is that of the `## ` heading above.
	last := map[string]record.SuppressInline{}
	var order []string
	for _, o := range d.Inline {
		if _, ok := last[o.ID]; !ok {
			order = append(order, o.ID)
		}
		last[o.ID] = o
	}
	for _, id := range order {
		o := last[id]
		if o.Status != scopeDeferral {
			continue
		}
		at := ""
		for _, e := range d.Records {
			if e.Level == 2 && e.Line < o.Line {
				at = scopeStampInRe.FindString(e.Header)
			}
		}
		judge("line "+strconv.Itoa(o.Line)+" **["+id+"]**", at, strings.Join(d.Lines[o.Start-1:o.End], "\n"))
	}
	return hits, scanned
}
