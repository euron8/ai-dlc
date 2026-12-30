package checks

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// A hold is one line under the snapshot's Open Items heading:
//
//	- held: <story-id> until <unblock action> since <epoch>
//
// <story-id> is one word: the story's key, `<epic>.<index>`, `story-<epic>-<index>` or `s<N>-<epic>-<index>`, the
// last three from the name of the story's file. <unblock action> is free text with no ` since ` in it. <epoch> is
// the second the hold was written or last confirmed.
//
// A CONTENT hold is one whose action is only predecessor branches, `dev/sprint-<N>/story-<index>`, set apart by
// commas. Any other prerequisite is a hold line of its own, in free text, closed by hand.

// HeldGrammar is the shape of a hold line, for messages and for the prose that teaches it.
const HeldGrammar = "- held: <story-id> until <unblock action> since <epoch>"

// HeldRemedy is what makes a lead record answer for a content hold whose branch cannot be judged.
const HeldRemedy = "the record needs both worktree: <path> (the predecessor worktree) and deliverable: <path> " +
	"(copied from the predecessor brief Deliverable: line), the second below the first: append each missing line, " +
	"correct a wrong one in place, or decide MET by hand"

// HeldHold is one hold line, read.
type HeldHold struct {
	ID     string
	Action string // as written, blanks at its end included
	Since  int64
}

// CloseText is the text that names this hold line to the snapshot verb's close form, apart from every hold but one
// of the same story and action.
func (h HeldHold) CloseText() string { return "held: " + h.ID + " until " + h.Action + " since " }

var (
	heldLineRE   = regexp.MustCompile(`^- held: ([^ \t]+) until ([^ \t].*) since ([0-9]+)$`)
	heldBulletRE = regexp.MustCompile(`^-[ \t]*held:`)
	heldCommaRE  = regexp.MustCompile(`[ \t]*,[ \t]*`)
	heldBranchRE = regexp.MustCompile(`^dev/sprint-([0-9]+)/story-([A-Za-z0-9_][A-Za-z0-9_-]*)$`)
)

// HeldParse reads a hold line. ok is false for a line outside the grammar, and for an epoch too large to be a time.
func HeldParse(line string) (h HeldHold, ok bool) {
	m := heldLineRE.FindStringSubmatch(line)
	if m == nil || strings.Contains(m[2], " since ") || strings.IndexFunc(m[1], base.IsSpaceEither) >= 0 {
		return HeldHold{}, false
	}
	since, err := strconv.ParseInt(m[3], 10, 64)
	if err != nil {
		return HeldHold{}, false
	}
	return HeldHold{ID: m[1], Action: m[2], Since: since}, true
}

// HeldContent is the branches a content hold names, in order. ok is false for a hold in free text.
func HeldContent(action string) (branches []string, ok bool) {
	for _, b := range strings.Split(heldCommaRE.ReplaceAllString(base.TrimBlank(action), ","), ",") {
		if !heldBranchRE.MatchString(b) {
			return nil, false
		}
		branches = append(branches, b)
	}
	return branches, true
}

// heldBranchParts is the sprint and the story index of a content hold's branch, both "" for any other text.
func heldBranchParts(branch string) (sprint, index string) {
	if m := heldBranchRE.FindStringSubmatch(branch); m != nil {
		return m[1], m[2]
	}
	return "", ""
}

// heldBranchRecord is the name of the lead record of a content hold's branch.
func heldBranchRecord(branch string) string {
	sprint, index := heldBranchParts(branch)
	return "s" + sprint + "-" + index
}

// heldItem is one line of Open Items that opens as a hold.
type heldItem struct {
	Line     int    // its place in the file, from 0
	Text     string // the line, blanks at its end gone when it opens at the margin
	Bulleted bool   // it opens with the bullet at the margin
	Hold     HeldHold
	OK       bool // Hold was read; also for a line at the margin with no bullet
}

// heldItemOf reads one line of Open Items. is is false for a line that is no hold. A line that opens as one
// behind an indent, another bullet mark or a space that is not a blank is a hold outside the grammar.
func heldItemOf(line string) (it heldItem, is bool) {
	text := strings.TrimRight(line, base.Blanks)
	switch {
	case heldBulletRE.MatchString(line):
		it = heldItem{Text: text, Bulleted: true}
		it.Hold, it.OK = HeldParse(text)
		return it, true
	case strings.HasPrefix(line, "held:"):
		it = heldItem{Text: text}
		it.Hold, it.OK = HeldParse("- " + text)
		return it, true
	}
	rest := strings.TrimLeftFunc(line, base.IsSpaceEither)
	if rest != "" && strings.IndexByte("-*+", rest[0]) >= 0 {
		rest = strings.TrimLeftFunc(rest[1:], base.IsSpaceEither)
	}
	return heldItem{Text: line}, strings.HasPrefix(rest, "held:")
}

// HeldNames says whether text names a story by token, as a whole token: `1.3` is not in `1.30`, `2.1.3` or
// `1.3.1`, and not beside a character outside ASCII, which may be a letter. longer
// holds the keys of the other stories: a token that only stands inside one of those is not a name.
func HeldNames(text, token string, longer []string) bool {
	return heldFind(text, token, longer, func(before, after string) bool {
		if before != "" {
			c := before[len(before)-1]
			if c >= 0x80 || base.IsAlnumC(c) || strings.IndexByte("_.-", c) >= 0 {
				return false
			}
		}
		if after == "" {
			return true
		}
		return after[0] < 0x80 && !base.IsAlnumC(after[0]) && !(after[0] == '.' && len(after) > 1 && base.IsDigitC(after[1]))
	})
}

// heldCellNames says whether a table cell in small letters names a story by token: `story-320-1` is not in
// `story-320-10`. It is looser than HeldNames, a cell being a path or a role name: only a small letter, a
// digit or a character outside ASCII beside the token makes it part of a longer one, the last not with wide.
func heldCellNames(cell, token string, longer []string, wide bool) bool {
	part := func(c byte) bool { return c >= 0x80 && !wide || base.IsLowerC(c) || base.IsDigitC(c) }
	return heldFind(cell, token, longer, func(before, after string) bool {
		return (before == "" || !part(before[len(before)-1])) && (after == "" || !part(after[0]))
	})
}

// A stem of one number with `-` and another number right behind it is a part of another story's index
// (record.StoryIndex), whether the sprint holds that story or not.
var (
	heldSoleStemRE = regexp.MustCompile(`^story-[0-9]+$`)
	heldGoesOnRE   = regexp.MustCompile(`^-[0-9]+(?:[^0-9A-Za-z]|$)`)
)

func heldFind(text, token string, longer []string, bounded func(before, after string) bool) bool {
	if token == "" {
		return false
	}
	sole := heldSoleStemRE.MatchString(token)
	for at := 0; at+len(token) <= len(text); at++ {
		if !strings.HasPrefix(text[at:], token) || !bounded(text[:at], text[at+len(token):]) {
			continue
		}
		if sole && heldGoesOnRE.MatchString(text[at+len(token):]) {
			continue
		}
		if !heldInside(text, at, token, longer) {
			return true
		}
	}
	return false
}

// heldInside says whether the token at a place of text is part of a longer name that stands there.
func heldInside(text string, at int, token string, longer []string) bool {
	for _, name := range longer {
		if len(name) <= len(token) {
			continue
		}
		for d := 0; d+len(token) <= len(name); d++ {
			if d <= at && strings.HasPrefix(name[d:], token) && strings.HasPrefix(text[at-d:], name) {
				return true
			}
		}
	}
	return false
}
