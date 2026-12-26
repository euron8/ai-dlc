package state

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The judgments of a deploy that need nothing but their arguments or a story file's text.

// deployLater says whether one count of seconds is greater than another. Both are digits, of any length.
func deployLater(a, b string) bool {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a > b
}

// deployEpoch: the digits are a count of seconds a clock can give.
func deployEpoch(s string) bool {
	_, err := strconv.ParseInt(s, 10, 64)
	return err == nil
}

// deployFreshness judges whether the running build is the built one and was rolled out after the merge. bad
// is why the arguments are no reading at all.
func deployFreshness(unit, built, running, rollout, merge string) (line string, fresh bool, bad string) {
	switch {
	case !retroDigits(rollout) || !retroDigits(merge):
		return "", false, "epochs must be integers"
	case !deployEpoch(rollout) || !deployEpoch(merge):
		return "", false, "an epoch is a count of seconds of at most 63 bits"
	case base.TrimSpaceC(built) == "" || base.TrimSpaceC(running) == "":
		return "", false, "an empty digest is not a freshness reading"
	case base.TrimSpaceC(unit) == "" || !retroOneLine(unit, built, running):
		return "", false, "a unit and its digests are each one line of text"
	}
	if built == running && deployLater(rollout, merge) {
		return fmt.Sprintf("PASS freshness %s: running digest equals built digest, rollout %s after merge %s", unit, rollout, merge), true, ""
	}
	return fmt.Sprintf("FAIL freshness %s: built=%s running=%s rollout=%s merge=%s (smoke MUST NOT run; return to deploy)",
		unit, built, running, rollout, merge), false, ""
}

// The outcomes of a function-verification window.
const (
	deployQuietPass    = "pass"
	deployQuietNotEval = "not-evaluated"
	deployQuietNoEvent = "no-event"
)

// deployQuiet judges an observation window: only a controlled event passes it.
func deployQuiet(attempts, event string) (line, outcome, bad string) {
	if !retroDigits(attempts) {
		return "", "", "attempts is a count"
	}
	if !retroOneLine(event) {
		return "", "", "an event id is one line of text"
	}
	if e := base.TrimSpaceC(event); e == "" || base.EqualFoldASCII(e, "none") {
		if strings.Trim(attempts, "0") == "" {
			return "NOT_EVALUATED function-verification: no controlled or injected event; a zero-activity window is NOT_EVALUATED, never PASS",
				deployQuietNotEval, ""
		}
		return "FAIL function-verification: " + attempts + " attempt(s) and no controlled or injected event observed; attempts present with zero successes is FAIL (HARD_BLOCK)",
			deployQuietNoEvent, ""
	}
	return "PASS function-verification: controlled event " + event + " observed (" + attempts + " attempts in window)", deployQuietPass, ""
}

// deployLiteralBad is why a text cannot be looked for: git takes each line of a pattern as one of several, so
// a literal of two lines would be found where only one of them stands, and an empty one everywhere.
func deployLiteralBad(lit string) string {
	switch {
	case base.TrimSpaceC(lit) == "":
		return "an empty literal is in every tree"
	case !retroOneLine(lit):
		return "a literal is one line of text"
	}
	return ""
}

// The end of the line that says a literal is not in the deployed tree. The discharge check reads the literal
// back from that line.
const deployLiteralTail = " (correct the predicate old -> new, or re-defer)"

func deployLiteralLine(lit string, found bool) string {
	if found {
		return "PASS literal: " + lit
	}
	return "FAIL literal: " + lit + deployLiteralTail
}

// deployPreRollArms lists the skeleton lines of one story: one for each `pre-roll:` mark inside an entry of
// its deferred-criteria section.
func deployPreRollArms(story, text string) []string {
	const mark = "pre-roll:"
	var out []string
	in, id, open := false, "", false
	for _, l := range retroLines(text) {
		l = strings.TrimSuffix(l, "\r")
		if strings.HasPrefix(l, "## ") {
			in, open = strings.TrimRight(l, base.Blanks) == "## Deferred ACs", false
			continue
		}
		if !in {
			continue
		}
		if rest, ok := strings.CutPrefix(l, "- **"); ok {
			if i := strings.IndexAny(rest, " (.,*"); i >= 0 {
				rest = rest[:i]
			}
			// An entry whose first word is no id still has its mark listed.
			if id, open = rest, true; id == "" {
				id = "(no-id)"
			}
		} else if l != "" && !base.IsBlank(l[0]) {
			open = false
		}
		if !open {
			continue
		}
		for rest := l; ; {
			i := strings.Index(rest, mark)
			if i < 0 {
				break
			}
			before, after := rest[:i], rest[i+len(mark):]
			rest = after
			if deployPreRollNone(after) || deployPreRollDenied(before) {
				continue
			}
			b := deployBlank
			out = append(out, fmt.Sprintf("pre_roll: %s %s unit=%s at=%s epoch=%s %s -> %s", story, id, b, b, b, b, b))
		}
	}
	return out
}

func deployNameByte(c byte) bool { return base.IsAlnumC(c) || c == '_' || c == '-' }

// deployPreRollNone: what follows the mark is the word none.
func deployPreRollNone(after string) bool {
	rest, ok := strings.CutPrefix(strings.TrimLeft(after, " \t`"), "none")
	return ok && (rest == "" || !deployNameByte(rest[0]))
}

// deployPreRollDenied: the mark stands right after the word no.
func deployPreRollDenied(before string) bool {
	s := strings.TrimSuffix(before, "`")
	t := strings.TrimRight(s, base.Blanks)
	if t == s || !(strings.HasSuffix(t, "no") || strings.HasSuffix(t, "No")) {
		return false
	}
	t = t[:len(t)-2]
	return t == "" || !base.IsAlphaC(t[len(t)-1])
}
