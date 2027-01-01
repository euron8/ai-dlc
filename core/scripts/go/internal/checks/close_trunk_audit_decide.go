package checks

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeTrunkNotApplicable is the trunk audit's outcome for a project that is not a carry-over one.
const closeTrunkNotApplicable = "not-applicable"

const closeTrunkCarryOver = "carry-over"

// closeTrunkNotAdmitted is the outcome of an audit that the box's suite queue did not let run one of the
// project's own lines. With it go why, and what gets the line run.
const (
	closeTrunkNotAdmitted  = "not-admitted"
	closeTrunkRefusalValue = "refusal"
	closeTrunkRemedyValue  = "remedy"
)

// closeTrunkRounds is how many times one audit goes on past an authorized commit.
const closeTrunkRounds = 200

type closeTrunkAuditArgs struct{ Sprint, Snapshot string }

func closeTrunkAuditParse(args []string) (a closeTrunkAuditArgs, ok bool) {
	for ; len(args) > 0; args = args[2:] {
		if len(args) < 2 || args[1] == "" {
			return a, false
		}
		var to *string
		switch args[0] {
		case "--sprint":
			to = &a.Sprint
		case "--snapshot":
			to = &a.Snapshot
		default:
			return a, false
		}
		if *to != "" {
			return a, false
		}
		*to = args[1]
	}
	return a, a.Sprint == "" || record.CloseTextAllDigits(a.Sprint)
}

// closeTrunkVariant is the project variant a snapshot records, "" for none: the word its one
// pipeline_variant key opens with.
func closeTrunkVariant(snapshot []byte) string {
	v, ok := record.SnapshotKey(record.SnapshotParse(snapshot), record.SnapshotSectionPosition, "pipeline_variant")
	if !ok {
		return ""
	}
	n := 0
	for n < len(v) && (base.IsAlnumC(v[n]) || v[n] == '-') {
		n++
	}
	return v[:n]
}

// closeTrunkVariantAgreed says whether the snapshot's first pipeline_variant line, whatever its section, gives
// this one too. What separates is a matter of locale, and a locale's set may lie between ASCII's and the wide
// one: so every line the wide set takes is held to it, through the first that ASCII's takes. Its word is read
// past ASCII blanks alone, where every set gives the same word.
func closeTrunkVariantAgreed(snapshot, variant string) bool {
	ascii := func(r rune) bool { return r < utf8.RuneSelf && base.IsSpaceC(byte(r)) }
	value := func(l string, space func(rune) bool) (string, bool) {
		l = strings.TrimLeftFunc(l, func(r rune) bool { return r == '-' || r == '*' || space(r) })
		return strings.CutPrefix(l, "pipeline_variant:")
	}
	gives := func(v string) bool {
		v = strings.TrimLeftFunc(v, ascii)
		n := 0
		for n < len(v) && (base.IsAlnumC(v[n]) || v[n] == '-') {
			n++
		}
		return v[:n] == variant
	}
	for _, l := range record.CloseTextLines(snapshot) {
		v, found := value(l, record.CloseTextIsSpace)
		if !found {
			continue
		}
		if !gives(v) {
			return false
		}
		if _, plain := value(l, ascii); plain {
			return true
		}
	}
	return false
}

// closeTrunkSelect is the escalation entries of one file that name sha: a second- or third-level heading and
// all under it up to the next, where some run of seven or more of the hex digits is how sha begins.
func closeTrunkSelect(text, sha string) string {
	out, entry, in, hit := "", "", false, false
	flush := func() {
		if in && hit {
			out += entry
		}
		entry, hit = "", false
	}
	for _, l := range record.CloseTextLines(text) {
		if strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "### ") {
			flush()
			in = true
		}
		entry += l + "\n"
		hit = hit || closeTrunkNames(l, sha)
	}
	flush()
	return out
}

func closeTrunkNames(line, sha string) bool {
	hex := func(b byte) bool { return b >= '0' && b <= '9' || b >= 'a' && b <= 'f' }
	for i := 0; i < len(line); i++ {
		j := i
		for j < len(line) && hex(line[j]) {
			j++
		}
		if j-i >= 7 && strings.HasPrefix(sha, line[i:j]) {
			return true
		}
		i = j
	}
	return false
}

// closeTrunkRun is what one audit of the trunk's commits answered.
type closeTrunkRun struct {
	Exit            int
	Outcome, Failed string
}

// What the trunk audit does next.
const (
	closeTrunkEnd   = iota // answer
	closeTrunkAsk          // look for an escalation that authorizes passing over the failing commit
	closeTrunkAgain        // audit again from the failing commit
)

// closeTrunkCounts is what every audit of one run found together.
type closeTrunkCounts struct {
	Judged, Unjudged, Both, Shell, Neither int
	Kept                                   string
}

func (c *closeTrunkCounts) add(v map[string]string) {
	n := func(k string) int {
		i, err := strconv.Atoi(v[k])
		if err != nil {
			return 0
		}
		return i
	}
	c.Judged += n("judged")
	c.Unjudged += n("unjudged")
	c.Both += n("unjudged_both")
	c.Shell += n("unjudged_shell")
	c.Neither += n("unjudged_neither")
	if v["kept_file"] != "" {
		c.Kept = v["kept_file"]
	}
}

func (c closeTrunkCounts) values(outcome, failed, by string) map[string]string {
	v := map[string]string{
		"unjudged":         strconv.Itoa(c.Unjudged),
		"unjudged_both":    strconv.Itoa(c.Both),
		"unjudged_shell":   strconv.Itoa(c.Shell),
		"unjudged_neither": strconv.Itoa(c.Neither),
	}
	for k, s := range map[string]string{"outcome": outcome, "kept_file": c.Kept, "failed_sha": failed, "authorized_by": by} {
		if s != "" {
			v[k] = s
		}
	}
	return v
}

// closeTrunkNext decides after one audit, before any escalation is looked at. round counts from 1. With
// closeTrunkEnd, exit and outcome are the answer; an empty outcome goes with exit 2.
func closeTrunkNext(r closeTrunkRun, round int, c closeTrunkCounts) (next, exit int, outcome string) {
	switch {
	case r.Exit == 1 && r.Outcome == closeTrunkFindings && closeTrunkIsSha(r.Failed) && round <= closeTrunkRounds:
		return closeTrunkAsk, 1, closeTrunkFindings
	case r.Exit == 1:
		return closeTrunkEnd, 1, closeTrunkFindings
	case r.Exit != 0:
		return closeTrunkEnd, 2, ""
	}
	switch r.Outcome {
	case closeTrunkWorklist:
		return closeTrunkEnd, 0, closeTrunkWorklist
	case closeTrunkPass, closeTrunkEmptyRange, closeTrunkNotJudged:
		if c.Judged == 0 && (c.Unjudged > 0 || r.Outcome == closeTrunkNotJudged) {
			return closeTrunkEnd, 0, closeTrunkNotJudged
		}
		return closeTrunkEnd, 0, closeTrunkPass
	}
	return closeTrunkEnd, 2, ""
}

// closeTrunkAnswered decides after the escalation rule answered about the failing commit. Yes takes both the
// rule's word and its exit.
func closeTrunkAnswered(a closeEscAnswer) (next, exit int) {
	switch {
	case a.Exit == 0 && a.Accepted:
		return closeTrunkAgain, 0
	case a.Exit == 0 || a.Exit == 1:
		return closeTrunkEnd, 1
	}
	return closeTrunkEnd, 2
}

// closeTrunkStatus is the skip an outcome is reported as; both empty for an outcome that is a verdict.
func closeTrunkStatus(outcome string) (status, reason string) {
	switch outcome {
	case closeTrunkWorklist, closeTrunkNotApplicable:
		return "SKIP", "empty"
	case closeTrunkNotJudged:
		return "SKIP", "not-judged"
	}
	return "", ""
}

// closeTrunkShow is the lines of text that open with one of the prefixes, at most max.
func closeTrunkShow(text string, max int, prefixes ...string) []string {
	var out []string
	for _, l := range record.CloseTextLines(text) {
		for _, p := range prefixes {
			if strings.HasPrefix(l, p) && len(out) < max {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

// closeTrunkUnqueued is text without the lines the suite queue wrote of itself, and text whole when it has no other.
func closeTrunkUnqueued(text string) string {
	var own []string
	for _, l := range record.CloseTextLines(text) {
		if !strings.HasPrefix(l, record.SuiteLineTag) {
			own = append(own, l)
		}
	}
	if len(own) == 0 {
		return text
	}
	return strings.Join(own, "\n") + "\n"
}
