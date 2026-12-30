package record

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The confirmation of a scope that is typed without its decision's id while other decisions are open.

var decScopeWordsRe = regexp.MustCompile(`^(Confirm scope S[0-9]+)( \(Recommended\))?$`)

// DecScopeWords is the confirmation, "Confirm scope S<N>", where the message is that and nothing else but the badge of the
// recommended option and white space at its end; "" for any other message.
func DecScopeWords(body string) string {
	if m := decScopeWordsRe.FindStringSubmatch(base.TrimRightSpaceC(body)); m != nil {
		return m[1]
	}
	return ""
}

// decEntryKey tells one entry from another: answers taken in one prompt share a heading.
func decEntryKey(e DecHistEntry) string { return e.Heading + "\n" + strings.Join(e.Fields, "\n") }

// decConfirms: the entry is a scope's confirmation for this decision as the hook wrote it: its words are nothing else, its
// lines are the hook's own and whole, with one DecScopeTag line, for this decision, and DecSharedTag lines for the others.
func decConfirms(e DecHistEntry, id string) bool {
	if e.Malformed || e.nulless || DecScopeWords(e.Body) == "" ||
		len(e.Before) != 1 || !strings.HasPrefix(e.Before[0], "- Session: ") || len(e.After) < 2 || e.After[0] != DecScopeTag+id {
		return false
	}
	for _, l := range e.After[1:] {
		if other := strings.TrimPrefix(l, DecSharedTag); other == l || other == id || !decIDWholeRe.MatchString(other) {
			return false
		}
	}
	again := DecHistParse([]byte(DecHistFormat(e)), nil, false).Entries
	return len(again) == 1 && decEntryKey(again[0]) == decEntryKey(e)
}

// decConfirmation is the newest confirmation of the decision's scope, by decEntryKey, and its time. "" when there is none,
// and when the operator typed something in the same second or later that has a line for this decision too: that is
// what stands. loose is the messages and captured answers since then, oldest first, that are not recorded for this decision
// and name none of known, the ids that decisions have: each may take the confirmation back, one with a mistyped id too.
func decConfirmation(h decHists, id string, known []string) (key, at string, loose []DecHistEntry) {
	when := func(e DecHistEntry) string { return decCut(decFirstWord(e.Heading), 19) }
	for _, e := range h.Requests {
		if decConfirms(e, id) && when(e) >= at {
			key, at = decEntryKey(e), when(e)
		}
	}
	if key == "" {
		return "", "", nil
	}
	var seen [4]int
	for i, l := range [][]DecHistEntry{h.Requests, h.RequestsByBytes, h.Answers, h.AnswersByBytes} {
		for _, e := range l {
			t := when(e)
			if _, ok := decEpoch(t + "Z"); ok && t < at {
				continue
			}
			if decEntryKey(e) == key {
				if !e.recovered {
					seen[i]++
				}
				continue
			}
			// An entry recovered from a damaged body can take the confirmation back by its tag, and does nothing else.
			if e.recovered {
				if decAnswers(e, id, i > 1) {
					return "", "", nil
				}
				continue
			}
			switch {
			case decElsewhere(e, id, known):
			case decAnswers(e, id, i > 1):
				return "", "", nil
			case !slices.ContainsFunc(loose, func(o DecHistEntry) bool { return decEntryKey(o) == decEntryKey(e) }):
				loose = append(loose, e)
			}
		}
	}
	if seen[0] != 1 || seen[1] == 0 { // the confirmation stands twice, or one of the two readings does not find it
		return "", "", nil
	}
	slices.SortStableFunc(loose, func(a, b DecHistEntry) int { return strings.Compare(when(a), when(b)) })
	return key, at, loose
}

// decElsewhere: the message is not about this decision: it names one of known and not this one, or it is the bare command
// that resumes or hands off a session. The question of a captured answer does not count: its words are the lead's.
func decElsewhere(e DecHistEntry, id string, known []string) bool {
	text := strings.Join(decOwn(e), "\n")
	up := base.UpperASCII(text)
	if decNamesID(up, id) {
		return false
	}
	if slices.ContainsFunc(known, func(other string) bool { return decNamesID(up, other) }) {
		return true
	}
	if _, command, _ := strings.Cut(e.Heading, " -- "); !strings.HasPrefix(command, "/") {
		return false
	}
	word := base.LowerASCII(base.TrimSpaceC(text))
	return word == "resume" || word == "handoff"
}

// decLoose splits the loose messages at the first check of the confirmation: doubt says that one came no later than the
// check, or that there was no check yet, and after tells of those that came later: how many, the first, and the last that
// names this decision.
func decLoose(loose []DecHistEntry, id, checked string) (doubt bool, after string) {
	if len(loose) == 0 {
		return false, ""
	}
	first := loose[0]
	t := decFirstWord(first.Heading)
	if _, ok := decEpoch(t); !ok || checked == "" || decCut(t, 19) <= decCut(checked, 19) {
		return true, ""
	}
	shown := func(e DecHistEntry) string {
		said := strings.ToValidUTF8(decCut(OperOneLine(strings.Join(decOwn(e), " ")), 120), "")
		return base.ShownName(decFirstWord(e.Heading)) + ": " + base.ShownName(said)
	}
	after = fmt.Sprintf("%d, the first at %s", len(loose), shown(first))
	for _, e := range slices.Backward(loose[1:]) {
		if decNamesID(base.UpperASCII(strings.Join(decOwn(e), "\n")), id) {
			return false, after + "; the last that names " + id + " at " + shown(e)
		}
	}
	return false, after
}

// decFirstCheck is the first of the calls that is later than the confirmation, "" for none. blocks and failed are the
// steering check's: the first act after each showing of the block, and every act that failed. A check that finds an answer fails.
func decFirstCheck(at string, blocks, failed []string) string {
	first := ""
	see := func(t string) {
		if _, ok := decEpoch(t); ok && decCut(t, 19) > at && (first == "" || t < first) {
			first = t
		}
	}
	for _, b := range blocks {
		_, act, _ := strings.Cut(b, " ")
		see(act)
	}
	for _, f := range failed {
		see(decToSpace(f))
	}
	return first
}
