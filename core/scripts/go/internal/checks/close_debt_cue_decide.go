package checks

import (
	"sort"
	"strings"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The prose half of the layer-debt report: which words of a reason read like owed work.

// closeDebtWordClass is the body of a regexp class holding a letter, a digit or an underscore of any script.
const closeDebtWordClass = record.CloseTextWordClass

// Around a word: nothing, or a character outside the class. Around a name a hyphen is inside it as well.
const (
	closeDebtWordOpen  = `(?:^|[^` + closeDebtWordClass + `])`
	closeDebtWordClose = `(?:$|[^` + closeDebtWordClass + `])`
	closeDebtNameOpen  = `(?:^|[^` + closeDebtWordClass + `-])`
	closeDebtNameClose = `(?:$|[^` + closeDebtWordClass + `-])`
)

var closeDebtNameRune = regexp.MustCompile(`^[` + closeDebtWordClass + `-]$`)

// closeDebtFree reports whether s[from:to] stands alone: no letter, digit, underscore or hyphen touches it.
func closeDebtFree(s string, from, to int) bool {
	if r, n := utf8.DecodeLastRuneInString(s[:from]); n > 0 && closeDebtNameRune.MatchString(string(r)) {
		return false
	}
	r, n := utf8.DecodeRuneInString(s[to:])
	return n == 0 || !closeDebtNameRune.MatchString(string(r))
}

// closeDebtFold turns lower-case ASCII words into a pattern that takes them in either case. The letters i and
// s have forms outside ASCII that count as the same letter. A | stands for itself in a pattern, and so does
// a ? after a character.
func closeDebtFold(words string) string {
	var b strings.Builder
	for _, r := range words {
		switch {
		case r == 'i':
			b.WriteString(`[iI\x{130}\x{131}]`)
		case r == 's':
			b.WriteString(`[sS\x{17f}]`)
		case r >= 'a' && r <= 'z':
			b.WriteString("[" + string(r) + string(r-'a'+'A') + "]")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	closeDebtCue        = regexp.MustCompile(closeDebtFold("owed|still owed|deferred|remediation|follow-?up|debt|todo"))
	closeDebtSelf       = regexp.MustCompile(`(?:` + closeDebtFold("cue '|cues: '") + `)$`)
	closeDebtDeferred   = regexp.MustCompile(`^` + closeDebtFold("deferred") + `$`)
	closeDebtRemedy     = regexp.MustCompile(`^` + closeDebtFold("remediation") + `$`)
	closeDebtScope      = regexp.MustCompile(`^` + closeDebtFold("scope") + closeDebtNameClose)
	closeDebtMechanism  = regexp.MustCompile(`^(?:` + closeDebtFold("protocol|edits?|guard|routing") + `)` + closeDebtNameClose)
	closeDebtNoCue      = regexp.MustCompile(closeDebtWordOpen + `(?:` + closeDebtFold("no|rather than|instead of") + `)` + closeDebtWordClose)
	closeDebtNoCitation = regexp.MustCompile(closeDebtWordOpen + `(?:` + closeDebtFold("no|not|rather than|instead of") + `)` + closeDebtWordClose)
)

// closeDebtIsCue reports whether the cue word at s[from:to] is one: it stands alone, it is not this report's
// own wording quoted back (cue 'debt', cues: 'debt'), and it is not the first half of a name: "deferred
// scope", or "remediation" before protocol, edit, edits, guard or routing.
func closeDebtIsCue(s string, from, to int) bool {
	if !closeDebtFree(s, from, to) || closeDebtSelf.MatchString(s[:from]) {
		return false
	}
	rest := s[to:]
	next := record.CloseTextLStrip(rest)
	if len(next) == len(rest) {
		return true
	}
	word := s[from:to]
	return !(closeDebtDeferred.MatchString(word) && closeDebtScope.MatchString(next) ||
		closeDebtRemedy.MatchString(word) && closeDebtMechanism.MatchString(next))
}

// closeDebtDenied reports whether what stands before the byte at, back to the nearest of the ends, holds a
// word of denial.
func closeDebtDenied(s string, at int, ends string, denial *regexp.Regexp) bool {
	return denial.MatchString(s[strings.LastIndexAny(s[:at], ends)+1 : at])
}

// closeDebtLower is a cue word in lower case.
func closeDebtLower(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r - 'A' + 'a')
		case r == 0x130:
			b.WriteString("i\u0307")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// closeDebtCues is the reason's cues in lower case, each once, sorted: every occurrence that stands and that
// its own clause, back to the nearest . ; : or comma, does not deny.
func closeDebtCues(reason string) []string {
	seen := map[string]bool{}
	var out []string
	for pos := 0; ; {
		loc := closeDebtCue.FindStringIndex(reason[pos:])
		if loc == nil {
			break
		}
		from, to := pos+loc[0], pos+loc[1]
		if !closeDebtIsCue(reason, from, to) {
			_, n := utf8.DecodeRuneInString(reason[from:])
			pos = from + n
			continue
		}
		pos = to
		if word := closeDebtLower(reason[from:to]); !seen[word] && !closeDebtDenied(reason, from, ".;:,", closeDebtNoCue) {
			seen[word] = true
			out = append(out, word)
		}
	}
	sort.Strings(out)
	return out
}

// closeDebtLongestFirst orders the declared ids for closeDebtCited.
func closeDebtLongestFirst(ids []string) []string {
	out := append([]string(nil), ids...)
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// closeDebtCited reports whether the reason names a declared id, standing alone, in a sentence that does not
// deny it before reaching it. A sentence starts after the nearest . ; or : and a comma does not end it. The
// ids are tried in the order given.
func closeDebtCited(reason string, ids []string) bool {
	at := func(i int) int { // where the id that starts at i ends, or 0
		for _, id := range ids {
			if id != "" && strings.HasPrefix(reason[i:], id) && closeDebtFree(reason, i, i+len(id)) {
				return i + len(id)
			}
		}
		return 0
	}
	for i := 0; i < len(reason); {
		if end := at(i); end > 0 {
			if !closeDebtDenied(reason, i, ".;:", closeDebtNoCitation) {
				return true
			}
			i = end
			continue
		}
		_, n := utf8.DecodeRuneInString(reason[i:])
		i += n
	}
	return false
}

// closeDebtNamesOwn reports whether a closing condition names the debt's own id, standing alone.
func closeDebtNamesOwn(id, condition string) bool {
	return regexp.MustCompile(closeDebtNameOpen + regexp.QuoteMeta(id) + closeDebtNameClose).MatchString(condition)
}
