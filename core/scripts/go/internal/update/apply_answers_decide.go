package update

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ApplyAnyAnswer as a label takes any answer: the ask is a row, and what the operator chose is for the reader
// of the answer.
const ApplyAnyAnswer = "*"

const (
	applyAnswerHead     = " -- AskUserQuestion"
	applyAnswerQuestion = "- Question"
	applyAnswerBadge    = " (Recommended)"
	applyDigestLen      = 64
	applyShortLen       = 8 // fewer digits than this are not taken for a digest
)

var errApplyHistory = errors.New("the answers history was not read whole, so whether the operator answered cannot be told")

// ApplyAnswered says whether an entry of the answers history holds the ask's whole digest and the label. The
// digest stands alone in the entry's question; the label, with or without its badge, is the whole first line of
// the answer, in the operator's own words. A digest that is not 64 lower-case hex digits is answered by nothing.
func ApplyAnswered(h record.DecHistList, digest, label string) (bool, error) {
	if !h.Whole {
		return false, errApplyHistory
	}
	if !applyDigest(digest) || label == "" {
		return false, nil
	}
	for _, e := range h.Entries {
		first, ok := applyAnswerFirst(e, func(q string) bool { return applyAlone(q, digest) })
		if !ok {
			continue
		}
		if first == label || first == label+applyAnswerBadge || label == ApplyAnyAnswer && base.TrimSpaceC(first) != "" {
			return true, nil
		}
	}
	return false, nil
}

// ApplyShortCited says whether an entry cites the digest cut short. Such an answer does not count; the operator
// is told why the question comes again.
func ApplyShortCited(h record.DecHistList, digest string) (bool, error) {
	if !h.Whole {
		return false, errApplyHistory
	}
	if !applyDigest(digest) {
		return false, nil
	}
	for _, e := range h.Entries {
		if first, ok := applyAnswerFirst(e, func(q string) bool { return applyShort(q, digest) }); ok && first != "" {
			return true, nil
		}
	}
	return false, nil
}

// applyAnswerFirst is the first line of the answer an entry records, when the entry is whole, is an answer to a
// question, and cites accepts its question line. A first line quoted from another entry is no answer.
func applyAnswerFirst(e record.DecHistEntry, cites func(question string) bool) (first string, ok bool) {
	when, isAnswer := strings.CutSuffix(e.Heading, applyAnswerHead)
	if !isAnswer || when == "" || strings.Contains(when, " ") || e.Malformed ||
		len(e.Lines) == 0 || e.Lines[0].Quoted || strings.Contains(e.Lines[0].Text, "\x00") {
		return "", false
	}
	for _, f := range e.Fields {
		if strings.HasPrefix(f, "## ") { // another heading inside it: whose question and whose answer is not known
			return "", false
		}
	}
	for _, f := range append(append([]string{}, e.Before...), e.After...) {
		if strings.HasPrefix(f, applyAnswerQuestion) && !strings.Contains(f, "\x00") && cites(f) {
			return e.Lines[0].Text, true
		}
	}
	return "", false
}

func applyDigest(d string) bool { return len(d) == applyDigestLen && applyHex(d) }

// applyHexRuns is every run of hex digits in s, either case, as long as it goes.
func applyHexRuns(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r > 0x7F || !base.IsXDigitC(byte(r)) })
}

func applyAlone(line, digest string) bool {
	for _, r := range applyHexRuns(line) {
		if r == digest {
			return true
		}
	}
	return false
}

func applyShort(line, digest string) bool {
	for _, r := range applyHexRuns(line) {
		if len(r) >= applyShortLen && len(r) < applyDigestLen && strings.HasPrefix(digest, base.LowerASCII(r)) {
			return true
		}
	}
	return false
}

// applyTimed is the timed decision an ask was put to.
type applyTimed struct {
	ID     string
	Verb   string // the word before the digest in "PULL <verb> <digest>"; "" when the entry has none
	NoUndo bool   // the entry names an act that cannot be undone
}

var applyTimedID = regexp.MustCompile(`DP-[0-9]+-[0-9]+`)

// applyTimedFind finds the newest timed decision whose entry quotes the digest. An entry runs from one "## "
// heading to the next, so what a "### " part of it says counts. When the newest was reversed there is none: an
// older one does not come back.
func applyTimedFind(entries []record.DecEntry, digest string) (hit applyTimed, ok bool) {
	for from := 0; from < len(entries); {
		to := from + 1
		for to < len(entries) && strings.HasPrefix(entries[to].Text[0], "### ") {
			to++
		}
		if t, quoted, reversed := applyTimedEntry(entries[from:to], digest); quoted && t.ID != "" {
			hit, ok = t, !reversed
		}
		from = to
	}
	return hit, ok
}

func applyTimedEntry(parts []record.DecEntry, digest string) (t applyTimed, quoted, reversed bool) {
	for _, e := range parts {
		for _, l := range e.Text {
			if strings.HasPrefix(l, "## ") {
				continue
			}
			reversed = reversed || strings.HasPrefix(l, "**Reversed:**")
			if strings.HasPrefix(l, "**Veto window:**") {
				if id := applyTimedID.FindString(l); id != "" {
					t.ID = id
				}
			}
			words := strings.FieldsFunc(l, func(r rune) bool { return r > 0x7F || !base.IsAlnumC(byte(r)) })
			for i, word := range words {
				if word != digest {
					continue
				}
				quoted = true
				if i >= 2 && words[i-2] == "PULL" {
					t.Verb = words[i-1]
				}
			}
		}
	}
	for _, e := range parts {
		if e.ID == t.ID && e.Act != "" {
			t.NoUndo = true
		}
	}
	return t, quoted, reversed
}

// applyPullVerb says whether v is one of the words a pull's question offers.
func applyPullVerb(v string) bool {
	switch v {
	case applyPullKeep, applyPullDelete, "Theirs", "Ours", "Blend":
		return true
	}
	return false
}

const (
	applyPullKeep   = "Keep"
	applyPullDelete = "Delete"
)

// applyTimedReply is the verb a typed reply opens with: the reply has one line, and "PULL " before the verb is
// dropped. A reply with a NUL, or with a byte that is not UTF-8, has none.
func applyTimedReply(reply string) (verb string, ok bool) {
	if !utf8.ValidString(reply) || strings.Contains(reply, "\x00") {
		return "", false
	}
	one := ""
	for _, l := range strings.Split(reply, "\n") {
		if l == "" {
			continue
		}
		if one != "" {
			return "", false
		}
		one = l
	}
	verb, _, _ = strings.Cut(strings.TrimPrefix(one, "PULL "), " ")
	return verb, applyPullVerb(verb)
}

// applyDropFamily is the question whether a file the release dropped goes.
const applyDropFamily = "delete-consumer-modified"

// applyUnknownFamily is the question whether a file goes that stands where a layout before kept core's and that no release shipped.
const applyUnknownFamily = "orphaned-unknown"

// applyDropCore is the core file that an install puts at rel. Any other place, one of an older layout too, is its own
// name: two copies of one core file are two questions.
func applyDropCore(rel string, cores []string) string {
	for _, core := range cores {
		if at, placed := base.MapToInstalled(core); placed && at == rel && strings.HasPrefix(core, "core/") {
			return core
		}
	}
	return rel
}

// applyAnswerVerb is the first word of the newest answer to the ask, "PULL " before it dropped; ok is false when there
// is no answer. A newer answer that is blank or damaged is one
// with no word: the order decides, and what it said is not known.
func applyAnswerVerb(h record.DecHistList, digest string) (verb string, ok bool, err error) {
	if !h.Whole {
		return "", false, errApplyHistory
	}
	if !applyDigest(digest) {
		return "", false, nil
	}
	for _, e := range h.Entries {
		if first, cited := applyAnswerFirst(e, func(q string) bool { return applyAlone(q, digest) }); cited && base.TrimSpaceC(first) != "" {
			verb, _, _ = strings.Cut(strings.TrimPrefix(first, "PULL "), " ")
			ok = true
		} else if strings.HasSuffix(e.Heading, applyAnswerHead) && slices.ContainsFunc(e.Fields, func(l string) bool { return applyAlone(l, digest) }) {
			verb, ok = "", true
		}
	}
	return verb, ok, nil
}
