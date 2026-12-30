package hooks

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// operRulingsAsked is one question and what the lookup of its header said.
type operRulingsAsked struct {
	Header, Text       string
	Exit               int    // the lookup's: 0 a row, 1 none, 2 it could not be judged
	ID, Ruling, Source string // of the row
	Why                string // with exit 2: what stood in the way
}

// operRulingsHeader is the header as it is looked up: a tab or a line end reads as a space, and a NUL is not
// there. A row's match can hold none of them, so such a header is held as the plain one is.
func operRulingsHeader(s string) string {
	return strings.NewReplacer("\t", " ", "\n", " ", "\r", " ", "\x00", "").Replace(s)
}

var operRulingsEscapeRe = regexp.MustCompile(`not SR-([0-9]+): *([^ \t\n])`)

// operRulingsEscaped says whether a question's text carries the escape of one row: that row's own number, as
// written in the row, and a reason that opens on the same line with a character that can be seen.
func operRulingsEscaped(text, id string) bool {
	for _, m := range operRulingsEscapeRe.FindAllStringSubmatch(text, -1) {
		if "SR-"+m[1] == id && operAskVisible(m[2]) {
			return true
		}
	}
	return false
}

// operAskVisible says whether text holds a character that is no space and no control character.
func operAskVisible(s string) bool {
	for _, r := range s {
		if r >= utf8.RuneSelf && !base.IsSpaceEither(r) && r > 0x9F || r < utf8.RuneSelf && base.IsGraphC(byte(r)) {
			return true
		}
	}
	return false
}

// operRulingsJudge refuses the whole call when a row holds one of its questions, naming the row, the ruling,
// its source and the headers that no row holds. message names the headers that could not be judged.
func operRulingsJudge(asked []operRulingsAsked) (deny, message string) {
	var held, free, unjudged, whys []string
	for _, a := range asked {
		header := `"` + record.OperOneLine(a.Header) + `"`
		switch {
		case a.Exit > 1:
			unjudged = append(unjudged, header)
			if why := record.OperOneLine(a.Why); !slices.Contains(whys, why) {
				whys = append(whys, why)
			}
		case a.Exit == 1 || operRulingsEscaped(a.Text, a.ID):
			free = append(free, header)
		default:
			held = append(held, fmt.Sprintf("  - header %s matches %s. Ruling (the operator's answer, verbatim): %s. Source: %s. Escape: re-ask with the question text carrying `not %s: <one-line reason>`.\n",
				header, a.ID, record.OperOneLine(a.Ruling), record.OperOneLine(a.Source), a.ID))
		}
	}
	if len(unjudged) > 0 {
		message = "AI/DLC standing rulings: the record could not be judged, so these questions were not held against it (" +
			strings.Join(unjudged, ", ") + "): " + strings.Join(whys, "; ")
	}
	if len(held) == 0 {
		return "", message
	}
	others := "none"
	if len(free) > 0 {
		others = strings.Join(free, ", ")
	}
	deny = fmt.Sprintf("AI/DLC standing ruling: %d question(s) in this AskUserQuestion call match an active, sourced operator standing ruling, so the whole call is held and nothing was asked.\n", len(held)) +
		strings.Join(held, "") +
		"If the ruling decides the question: do not ask it. Record a Rule 12 Tier 2 DECIDED_AUTONOMOUSLY entry naming the row (SR-id and its source) as the entry's source, and proceed on the ruling.\n" +
		"If the ruling does NOT decide a question: re-ask it with its question text carrying the escape line above, `not SR-<n>: <one-line reason>` with the row's own number; this check then allows it. The re-ask must ALSO badge the option you recommend `(Recommended)` and cite each premise it states as fact by path:line (or end with `No premise: <reason>`), or the ask-shape check denies it.\n" +
		"A ruling never decides a question on the Rule 11(a) sort's Outside list (scope confirmation, gate STOP adjudication or waiver, operator relief, Rule 12 Tier 1, a locked-requirement boundary, a step-reserved decision): ask that question with the escape.\n" +
		"Other questions in this call, held by no row (" + others + "): re-ask those ALONE in a fresh AskUserQuestion call; they are not withheld."
	if len(unjudged) > 0 {
		deny += "\nNot judged, because the record could not be read as sound (" + strings.Join(unjudged, ", ") + "): re-ask those with them."
	}
	return deny, message
}
