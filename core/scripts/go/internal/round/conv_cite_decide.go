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
	Unread    bool   // with Why: an operator history that would tell whose words it quotes cannot be read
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

// convFixAnswer is the fix where a pass has already run after the one the record resolves: no new decision can have proceeded
// before that pass.
const convFixAnswer = "Fix: only the operator's answer releases this stop now, since a later pass has already run past it and no new decision can come before that pass. Quote the operator's message that answers it in `operator_authorization:`, or ask for a typed answer."

// convTimedRefused is the reason for a timer's no, ending in its fix. past says that a pass has run after the one the record resolves.
func convTimedRefused(id, answer, div, kind, corpus string, past bool) string {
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
	// A decision that proceeded in time and is wrong only in its entry or in the kind the record declares is still mended there.
	if cause, _, ok := strings.Cut(why, " Fix: "); ok && past && token != steer.TimedEntry {
		if token == steer.TimedUnbound {
			cause += " If the decision proceeded before that pass, declare the kind it recommended."
		}
		why = cause + " " + convFixAnswer
	}
	return fmt.Sprintf("it cites %s, which does not release it (%s, searched in %s): %s", id, convOr(answer, "no answer"), corpus, why)
}

// convAnsweredAfter is the time of the first operator request tagged to a decision and written after the act; ""
// when there is none. The time is the heading's first word. The tag line counts up to a NUL, and with its NULs
// dropped. A damaged entry can hold the entries after it, so their tags count: its own lines are read for a `## ` heading
// that opens with a digit, and for the tag below it until a line opens with a fence. A heading that a cut left in
// mid-line is found by record.DecHistRecover, whose entries' tags count too.
func convAnsweredAfter(entries []record.DecHistEntry, id, act string) string {
	sec := func(s string) string {
		if len(s) > 19 {
			return s[:19]
		}
		return s
	}
	tag := "- Pending decision: " + id
	answers := func(line, at string) bool {
		cut, _, _ := strings.Cut(line, "\x00")
		return (cut == tag || strings.ReplaceAll(line, "\x00", "") == tag) && at > sec(act)
	}
	for _, e := range entries {
		at := sec(convFirstWord(e.Heading))
		for _, l := range e.Fields {
			if answers(l, at) {
				return at + "Z"
			}
		}
		if !e.Malformed {
			continue
		}
		open := false
		for _, l := range e.Lines {
			if l.Quoted {
				continue
			}
			cut, _, _ := strings.Cut(l.Text, "\x00")
			switch {
			case len(cut) > 3 && cut[:3] == "## " && base.IsDigitC(cut[3]):
				at, open = sec(convFirstWord(cut[3:])), true
			case strings.HasPrefix(cut, "```"):
				open = false
			case open && answers(l.Text, at):
				return at + "Z"
			}
		}
	}
	for _, e := range record.DecHistRecover(entries) {
		at := sec(convFirstWord(e.Heading))
		for _, l := range e.Fields {
			if answers(l, at) {
				return at + "Z"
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
