package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// What releases a record: the operator's own words, or a decision that proceeded on its timer.

// convReleased is the answer for one record.
type convReleased struct {
	Why       string // why it is not released; "" when it is
	Open      bool   // released unverified: nothing could check it, and the verb is not the gate
	Unbounded bool   // the words were verified with no time of their own
	Odd       bool   // with Why: a looser reading releases it, as convRecordAnswer.Odd
}

// convCiteHow is what an answer about a citation or a timer means.
type convCiteHow int

const (
	convCiteYes     convCiteHow = iota // verified
	convCiteNo                         // the corpus answers no
	convCiteBadTime                    // the citation's own time cannot be read
	convCiteBlind                      // nothing could check it: no record in the corpus, or the question could not be put
)

// convCiteMeans reads a citation's answer. exit 0 is a match, 1 a refusal, 2 a question that could not be put.
func convCiteMeans(exit int, answer string) convCiteHow {
	switch {
	case exit == 0 && strings.HasPrefix(answer, steer.CiteMatch):
		return convCiteYes
	case exit == 1 && answer == steer.CiteNoRecords, exit != 0 && exit != 1:
		return convCiteBlind
	case answer == steer.CiteUnparseableAt:
		return convCiteBadTime
	}
	return convCiteNo
}

// convTimedMeans reads a timed decision's answer the same way.
func convTimedMeans(exit int, answer string) convCiteHow {
	switch {
	case exit == 0 && strings.HasPrefix(answer, steer.TimedMatch):
		return convCiteYes
	case exit == 1 && answer == steer.TimedNoRecords, exit != 0 && exit != 1:
		return convCiteBlind
	}
	return convCiteNo
}

var convDecisionID = regexp.MustCompile(`^DP-[0-9]+-[0-9]+$`)

// convTimedSound says why a timed decision cannot release a record for pass idx, before any transcript is read;
// "" when it can.
func convTimedSound(f convRecordFacts, p convPass) string {
	div := convBase(p.File)
	switch {
	case !convDecisionID.MatchString(f.Timed):
		return fmt.Sprintf("its timed_decision '%s' is no decision id. Fix: write DP-<sprint>-<n>, the id on the DECISION PENDING block.", f.Timed)
	case p.At == "":
		return fmt.Sprintf("it cites %s, and %s carries no `invoked_at:`, so nothing shows the block was put up after that pass. Fix: quote the operator in `operator_authorization:`.", f.Timed, div)
	case f.Kind == "REOPEN_AFTER_MET" && p.Verdict != convVerdictMet:
		return fmt.Sprintf("it declares REOPEN_AFTER_MET on a timed decision, and %s stamps %s, not %s. Fix: resolve the pass as the stop it is.", div, convOr(p.Verdict, "<none>"), convVerdictMet)
	}
	return ""
}

// convRecordBefore says whether record a stands before record b among those that cite one decision: by the pass
// number after `-resolution-p` in its name, then by name.
func convRecordBefore(a, b string) bool {
	rank := func(name string) string {
		const mark = "-resolution-p"
		if i := strings.LastIndex(name, mark); i >= 0 {
			name = name[i+len(mark):]
		}
		n := 0
		for n < len(name) && base.IsDigitC(name[n]) {
			n++
		}
		return name[:n]
	}
	a, b = convBase(a), convBase(b)
	ra, rb := rank(a), rank(b)
	if convNumLess(ra, rb) || convNumLess(rb, ra) {
		return convNumLess(ra, rb)
	}
	return a < b
}

// convTimedRefused is the reason for a timer's no, ending in its fix.
func convTimedRefused(id, answer, div, kind, corpus string) string {
	token, val, _ := strings.Cut(answer, " ")
	why := "the timer was not shown. Fix: end a turn on a new DECISION PENDING block and wait its window."
	switch token {
	case steer.TimedNoHeading:
		why = "no turn after " + div + " ended on a DECISION PENDING block for it. Fix: end a turn on the block and wait its window."
	case steer.TimedNoRecommendation:
		why = "the block is not followed by option lines alone with exactly one " + steer.DecisionRecommended + ". Fix: end a turn on a corrected block and wait its window."
	case steer.TimedUnbound:
		why = "the block does not carry " + val + "; its message names " + div + " and its " + steer.DecisionRecommended + " line names the kind, " + kind + ". Fix: declare the kind that was recommended, or put up a new block."
	case steer.TimedEarly:
		why = "its stated time has not passed, or is not 29 to 60 minutes after the block. Fix: wait until the stated time, or put up a new block with a correct one."
	case steer.TimedActedEarly:
		why = "the record or the next pass was written at " + val + ", before the stated time. Fix: put up a new block and write nothing under it until its time."
	case steer.TimedOperatorSpoke:
		why = "the operator wrote at " + val + ", after the decision was first put up. Fix: quote that message in `operator_authorization:` when it answers this decision; otherwise end a turn on a new DECISION PENDING block, under a new id, and wait its window."
	case steer.TimedEntry:
		why = "the escalation files do not hold exactly one entry for it that is DECIDED_AUTONOMOUSLY on the recommendation, states the block's minute in `**Proceeds at:**` and carries no `**Reversed:**`. Fix: correct the entry, or quote the operator in `operator_authorization:`."
	case steer.TimedPruned:
		why = "the session that would show the block has no transcript on disk any more. Fix: quote the operator in `operator_authorization:`, or put up a new block."
	}
	return fmt.Sprintf("it cites %s, which does not release it (%s, searched in %s): %s", id, convOr(answer, "no answer"), corpus, why)
}

// convAnsweredAfter is the time of the first operator request tagged to a decision and written after the act; ""
// when there is none.
func convAnsweredAfter(entries []record.DecHistEntry, id, act string) string {
	sec := func(s string) string {
		if len(s) > 19 {
			return s[:19]
		}
		return s
	}
	for _, e := range entries {
		for _, l := range e.Fields {
			if l == "- Pending decision: "+id && sec(e.Heading) > sec(act) {
				return sec(e.Heading) + "Z"
			}
		}
	}
	return ""
}

// convAddLine adds a line to a list that holds each line once.
func convAddLine(list []string, line string) []string {
	for _, l := range list {
		if l == line {
			return list
		}
	}
	return append(list, line)
}

// convAnsweredLine is convAnsweredAfter read off the lines alone: a line that is exactly the tag counts wherever
// it stands below a `## ` heading that opens with a digit, inside a message too, until a line opens with a fence. The
// tag counts up to a NUL, and with its NULs dropped.
func convAnsweredLine(data []byte, id, act string) string {
	sec := func(s string) string {
		if len(s) > 19 {
			return s[:19]
		}
		return s
	}
	tag := "- Pending decision: " + id
	at, open := "", false
	for _, whole := range strings.Split(string(data), "\n") {
		l, _, _ := strings.Cut(whole, "\x00")
		switch {
		case len(l) > 3 && l[:3] == "## " && base.IsDigitC(l[3]):
			at, open = sec(convFirstWord(l[3:])), true
		case strings.HasPrefix(l, "```"):
			open = false
		case open && (l == tag || strings.ReplaceAll(whole, "\x00", "") == tag) && at > sec(act):
			return at + "Z"
		}
	}
	return ""
}
