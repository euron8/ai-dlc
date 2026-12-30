package checks

import (
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// The decisions of `check request-coverage`: every identifier the operator named in the sprint's request
// reaches the sprint's declared scope, or is dispositioned by name.
//
// The identifiers: `CO-S<n>-<DESCRIPTOR>`, `LR-S<n>-<m>` and `CAP-<m>` or `CAP-<m><letter>` (any letter but `s`, the plural; `LR-` and a bare `CAP-` may be a range,
// `<m>..<k>`, which any member of its series satisfies), and `Epic-<CAPITALS>`. An identifier begins where
// no word character stands before it. Digits are 0 to 9. A character outside ASCII that is no listed blank
// (anchorIsBlank) and no listed mark (anchorIsMark), standing where it would decide whether an identifier
// begins, goes on or ends, is not judged: the line is reported as in doubt.
//
// Declared scope: inside the LOCKED blocks, a bullet headed by an `LR-S<sprint>-<m>` of this sprint, up to
// the next LR bullet of any sprint; of each such bullet, the text up to its first `:**`, or its first line.
// A disposition is `<!-- NOT-IN-SCOPE: <identifier>` anywhere in the blocks.

// CoverageVerb is the verb's name after the program.
const CoverageVerb = "check request-coverage"

// coverageCiteLabel is the label a cite copied off the capture line can carry.
const coverageCiteLabel = "SHA256:"

// CoverageCite is a cite without one leading `SHA256:` label: one, never two, and no other label. ok is
// false when nothing follows the label.
func CoverageCite(cite string) (bare string, ok bool) {
	rest, had := strings.CutPrefix(cite, coverageCiteLabel)
	if !had {
		return cite, true
	}
	return rest, rest != ""
}

// CoverageEntry is one captured request as this check reads it.
type CoverageEntry struct {
	Time, Command, Heading string
	Sha                    string   // the entry's first non-empty hash line
	Body                   []string // the operator's own lines
	Quotes                 bool     // the message repeats an earlier entry
	Malformed              bool
	Session                string // the entry's first session line, "" for none
	HasSession             bool
}

// CoverageEntryOf reads one entry of the history.
func CoverageEntryOf(e record.DecHistEntry) CoverageEntry {
	const hash, session = "- SHA256: ", "- Session: "
	out := CoverageEntry{Heading: e.Heading, Malformed: e.Malformed}
	out.Time, out.Command, _ = strings.Cut(e.Heading, " -- ")
	for _, l := range e.Lines {
		if l.Quoted {
			out.Quotes = true
		} else {
			out.Body = append(out.Body, l.Text)
		}
	}
	for _, f := range e.Fields {
		if rest, ok := strings.CutPrefix(f, hash); ok && out.Sha == "" {
			out.Sha = specShapeStrip(rest)
		}
		if rest, ok := strings.CutPrefix(f, session); ok && !out.HasSession {
			out.Session, out.HasSession = rest, true
		}
	}
	return out
}

// CoverageSessions counts the entries that carry a session line, and those whose session opens with the
// one asked for.
func CoverageSessions(entries []CoverageEntry, session string) (mine, all int) {
	for _, e := range entries {
		if e.HasSession {
			all++
			if strings.HasPrefix(e.Session, session) {
				mine++
			}
		}
	}
	return mine, all
}

// CoverageHarnessRaised says whether an entry's body, after its leading blanks, opens with a prefix the
// harness raises its own prompts with.
func CoverageHarnessRaised(e CoverageEntry, prefixes []string) bool {
	body := strings.TrimLeftFunc(strings.Join(e.Body, "\n"), anchorIsBlank)
	for _, p := range prefixes {
		if strings.HasPrefix(body, p) {
			return true
		}
	}
	return false
}

// CoverageQuoteOnly says whether an entry repeats an earlier one and adds no words of its own.
func CoverageQuoteOnly(e CoverageEntry) bool {
	if !e.Quotes {
		return false
	}
	for _, l := range e.Body {
		if specShapeStrip(l) != "" {
			return false
		}
	}
	return true
}

// Why no entry is picked.
const (
	CoverageNoCite      = "no-cite"      // no entry carries the cited hash
	CoverageHarnessCite = "harness-cite" // the cited entry was raised by the harness
	CoverageQuoteCite   = "quote-cite"   // the cited entry only quotes an earlier one
	CoverageNoOperator  = "no-operator"  // no entry holds an operator's own request
	CoverageMalformed   = "malformed"    // a malformed entry leaves the request's words in doubt
	CoverageNoEntries   = "no-entries"   // the history holds no entry
)

// CoveragePick selects the request: the last entry carrying the cited hash, or with no cite the last entry
// an operator typed. refusal is "" for a pick; with CoverageMalformed, at is the malformed entry.
func CoveragePick(entries []CoverageEntry, cite string, prefixes []string) (picked CoverageEntry, refusal string, at CoverageEntry) {
	if len(entries) == 0 {
		return picked, CoverageNoEntries, at
	}
	pool := entries
	if cite != "" {
		found := false
		for _, e := range entries {
			if e.Sha == cite {
				picked, found = e, true
			}
		}
		switch {
		case !found:
			return picked, CoverageNoCite, at
		case CoverageHarnessRaised(picked, prefixes):
			return picked, CoverageHarnessCite, at
		case CoverageQuoteOnly(picked):
			return picked, CoverageQuoteCite, at
		}
		pool = []CoverageEntry{picked}
	} else {
		found := false
		for _, e := range entries {
			if !CoverageHarnessRaised(e, prefixes) && !CoverageQuoteOnly(e) {
				picked, found = e, true
			}
		}
		if !found {
			return picked, CoverageNoOperator, at
		}
	}
	// A malformed entry no older than the pick can hide words of the request.
	unsure := false
	for _, e := range pool {
		if e.Malformed && e.Time >= picked.Time {
			at, unsure = e, true
		}
	}
	if unsure {
		return picked, CoverageMalformed, at
	}
	return picked, "", at
}

// CoverageWanted is one identifier the request names: as written, and the text that satisfies it (the
// series prefix for a range, else the identifier itself).
type CoverageWanted struct{ Raw, Needle string }

// coverageDoubt says whether the character at s[i:] is one outside ASCII that is no listed blank and no
// listed mark.
func coverageDoubt(s string, i int) bool {
	if i >= len(s) || s[i] < 0x80 {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return !anchorIsBlank(r) && !anchorIsMark(r)
}

func coverageDigits(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] >= '0' && s[i+n] <= '9' {
		n++
	}
	return n
}

func coverageUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// coverageNumber reads `<digits>` and an optional `..<digits>` at s[i:]. end is where it stops, 0 when no
// number stands there; ranged says a range was read; doubt that a character outside ASCII stands where a
// digit would.
func coverageNumber(s string, i int) (end int, ranged, doubt bool) {
	d := coverageDigits(s, i)
	if d == 0 {
		return 0, false, coverageDoubt(s, i)
	}
	i += d
	if coverageDoubt(s, i) {
		return 0, false, true
	}
	if strings.HasPrefix(s[i:], "..") {
		d2 := coverageDigits(s, i+2)
		if d2 == 0 {
			return i, false, coverageDoubt(s, i+2)
		}
		i += 2 + d2
		return i, true, coverageDoubt(s, i)
	}
	return i, false, false
}

// coverageSuffix says whether one lowercase letter that ends its word stands at s[i:]: CAP-1a is a capability of its
// own (gate-validation.md). An `s` there is the plural of the number.
func coverageSuffix(s string, i int) bool {
	return i < len(s) && s[i] >= 'a' && s[i] <= 'z' && s[i] != 's' && anchorEdge(s[i+1:]) == anchorYes
}

// coverageAt tries one kind of identifier at s[p:]. end is 0 for none.
func coverageAt(kind int, s string, p int) (end int, needle string, doubt bool) {
	switch kind {
	case 0: // CO-S<n>-<DESCRIPTOR>
		i := p + len("CO-S")
		d := coverageDigits(s, i)
		if d == 0 || coverageDoubt(s, i+d) {
			return 0, "", coverageDoubt(s, i+d)
		}
		i += d
		if i+1 >= len(s) || s[i] != '-' || !(coverageUpper(s[i+1]) || s[i+1] >= '0' && s[i+1] <= '9') {
			return 0, "", false
		}
		i++
		for i < len(s) && (coverageUpper(s[i]) || s[i] >= '0' && s[i] <= '9' || s[i] == '-') {
			i++
		}
		return i, "", false
	case 1: // LR-S<n>-<m>, LR-S<n>-<m>..<k>
		i := p + len("LR-S")
		d := coverageDigits(s, i)
		if d == 0 || coverageDoubt(s, i+d) {
			return 0, "", coverageDoubt(s, i+d)
		}
		i += d
		if i >= len(s) || s[i] != '-' {
			return 0, "", false
		}
		end, ranged, doubt := coverageNumber(s, i+1)
		if end == 0 || doubt {
			return 0, "", doubt
		}
		if ranged {
			return end, s[p : i+1], false
		}
		return end, "", false
	case 2: // CAP-<m>, CAP-<m><letter>, CAP-<m>..<k>
		i := p + len("CAP-")
		end, ranged, doubt := coverageNumber(s, i)
		if end == 0 || doubt {
			return 0, "", doubt
		}
		if ranged {
			return end, s[p:i], false
		}
		if coverageSuffix(s, end) {
			end++
		}
		return end, "", false
	}
	// Epic-<CAPITALS>, two or more, ending where a word ends.
	i := p + len("Epic-")
	n := 0
	for i+n < len(s) && coverageUpper(s[i+n]) {
		n++
	}
	if n < 2 {
		return 0, "", false
	}
	switch anchorEdge(s[i+n:]) {
	case anchorYes:
		return i + n, "", false
	case anchorDoubt:
		return 0, "", true
	}
	return 0, "", false
}

// CoverageIdentifiers lists the identifiers a request names, each once, kind by kind in the order written. One
// in markdown emphasis is read without it.
// doubt lists the lines of the request, from 1, that could not be judged.
func CoverageIdentifiers(ask string) (wanted []CoverageWanted, doubt []int) {
	ask = coverageUnwrap(ask)
	seen := map[string]bool{}
	lineOf := func(p int) int { return strings.Count(ask[:p], "\n") + 1 }
	for kind, prefix := range []string{"CO-S", "LR-S", "CAP-", "Epic-"} {
		for p := 0; p < len(ask); {
			i := strings.Index(ask[p:], prefix)
			if i < 0 {
				break
			}
			p += i
			before := specShapeBefore(ask[:p])
			if before == anchorNo {
				p++
				continue
			}
			end, needle, unsure := coverageAt(kind, ask, p)
			if unsure || end != 0 && before == anchorDoubt {
				if n := lineOf(p); len(doubt) == 0 || doubt[len(doubt)-1] != n {
					doubt = append(doubt, n)
				}
			}
			if end == 0 || before != anchorYes {
				p++
				continue
			}
			raw := ask[p:end]
			if !seen[raw] {
				seen[raw] = true
				if needle == "" {
					needle = raw
				}
				wanted = append(wanted, CoverageWanted{raw, needle})
			}
			p = end
		}
	}
	return wanted, doubt
}

// coverageBullet reads a line as the head of an LR bullet: blanks, `-` or `*`, blanks, any `*`, blanks,
// `LR-S<sprint>-<digit>`. doubt: a character outside ASCII stands where a digit would.
func coverageBullet(line string) (sprint string, ok, doubt bool) {
	rest := strings.TrimLeftFunc(line, anchorIsBlank)
	if rest == "" || rest[0] != '-' && rest[0] != '*' {
		return "", false, false
	}
	after := strings.TrimLeftFunc(rest[1:], anchorIsBlank)
	if len(after) == len(rest)-1 {
		return "", false, false
	}
	after = strings.TrimLeftFunc(strings.TrimLeft(after, "*"), anchorIsBlank)
	after, ok = strings.CutPrefix(after, "LR-S")
	if !ok {
		return "", false, false
	}
	d := coverageDigits(after, 0)
	if d == 0 || coverageDoubt(after, d) {
		return "", false, coverageDoubt(after, d)
	}
	if d >= len(after) || after[d] != '-' {
		return "", false, false
	}
	if coverageDigits(after, d+1) == 0 {
		return "", false, coverageDoubt(after, d+1)
	}
	return after[:d], true, false
}

// coverageHeader is the declaring part of a bullet: up to and including its first `:**`, or its first line.
func coverageHeader(lines []string) string {
	text := strings.Join(lines, "\n")
	if i := strings.Index(text, ":**"); i >= 0 {
		return text[:i+3]
	}
	return lines[0]
}

// CoverageScope gives the declaring parts of this sprint's bullets in the LOCKED blocks. doubt is true
// when a line could not be told from the head of a bullet.
func CoverageScope(blocks []string, sprint string) (own []string, doubt bool) {
	for _, b := range blocks {
		cur, in := "", false
		var buf []string
		shut := func() {
			if in && cur == sprint && buf != nil {
				own = append(own, coverageHeader(buf))
			}
		}
		for _, line := range AnchorLines(b) {
			s, ok, unsure := coverageBullet(line)
			doubt = doubt || unsure
			if ok {
				shut()
				cur, in, buf = s, true, []string{line}
				continue
			}
			if in {
				buf = append(buf, line)
			}
		}
		shut()
	}
	return own, doubt
}

// CoverageBlocks drops the blocks that hold nothing but blanks.
func CoverageBlocks(bodies []string) []string {
	var out []string
	for _, b := range bodies {
		if specShapeStrip(b) != "" {
			out = append(out, b)
		}
	}
	return out
}

// CoverageDispositions lists the identifiers the blocks disposition by name.
func CoverageDispositions(text string) map[string]bool {
	const open, mark = "<!--", "NOT-IN-SCOPE:"
	out := map[string]bool{}
	for p := 0; ; {
		i := strings.Index(text[p:], open)
		if i < 0 {
			return out
		}
		p += i + len(open)
		rest, ok := strings.CutPrefix(strings.TrimLeftFunc(text[p:], anchorIsBlank), mark)
		if !ok {
			continue
		}
		rest = strings.TrimLeftFunc(rest, anchorIsBlank)
		end := strings.IndexFunc(rest, anchorIsBlank)
		if end < 0 {
			end = len(rest)
		}
		if end > 0 {
			out[rest[:end]] = true
		}
		p = len(text) - len(rest) + end
	}
}

// coverageUnwrap blanks the underscores of markdown emphasis: a run of them where a word may begin after what stands
// before the run, or may end at what stands after it. A run between two word characters stays.
func coverageUnwrap(s string) string {
	b := []byte(s)
	for i := 0; i < len(s); {
		if s[i] != '_' {
			i++
			continue
		}
		end := i
		for end < len(s) && s[end] == '_' {
			end++
		}
		if specShapeBefore(s[:i]) == anchorYes || anchorEdge(s[end:]) == anchorYes {
			for ; i < end; i++ {
				b[i] = ' '
			}
		}
		i = end
	}
	return string(b)
}

// coverageDashed says whether the dash that ends id is the text's and not the identifier's: two or more of them, or one
// before a lowercase letter. At a line's end, or before a blank or a sign, a longer identifier may go on.
func coverageDashed(text, id string) bool {
	if strings.HasSuffix(id, "--") {
		return true
	}
	for p := 0; ; {
		i := strings.Index(text[p:], id)
		if i < 0 {
			return false
		}
		at, end := p+i, p+i+len(id)
		if end < len(text) && text[end] >= 'a' && text[end] <= 'z' && specShapeBefore(text[:at]) == anchorYes {
			return true
		}
		p = end
	}
}

// coverageHeld lists the identifiers the scope holds, read as the request's are, the one a range opens with, and a
// CO- one without a dash that is not its own.
func coverageHeld(scope string) map[string]bool {
	out := map[string]bool{}
	held, _ := CoverageIdentifiers(scope)
	for _, h := range held {
		first, _, _ := strings.Cut(h.Raw, "..")
		out[h.Raw], out[first] = true, true
		if bare := strings.TrimRight(h.Raw, "-"); bare != h.Raw && coverageDashed(coverageUnwrap(scope), h.Raw) {
			out[bare] = true
		}
	}
	return out
}

// CoverageJudge splits the identifiers into covered and uncovered. A single identifier is covered by the same one in
// the scope, never by a longer one that opens with it; a range by any text with its series prefix.
func CoverageJudge(wanted []CoverageWanted, own []string, blocks []string) (covered, uncovered []string) {
	scope := strings.Join(own, "\n")
	held := coverageHeld(scope)
	dispositioned := CoverageDispositions(strings.Join(blocks, "\n"))
	for _, w := range wanted {
		if held[w.Raw] || w.Needle != w.Raw && strings.Contains(scope, w.Needle) || dispositioned[w.Raw] {
			covered = append(covered, w.Raw)
		} else {
			uncovered = append(uncovered, w.Raw)
		}
	}
	return covered, uncovered
}
