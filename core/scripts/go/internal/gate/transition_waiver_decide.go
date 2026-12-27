package gate

import (
	"slices"
	"strings"

	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

const transitionDigest = " digest="

// transitionEntry is the text an escalation entry's digest is made of: from the `## ` or `### ` line that is its
// heading to the line before the next one, each line without the space at its end, and without the empty lines at
// the entry's end. "" when no entry has the heading, or more than one.
func transitionEntry(pending []byte, heading string) string {
	var lines []string
	entries, on := 0, false
	for _, l := range linesOf(string(pending)) {
		if text, ok := transitionHeading(l); ok {
			if on = text == heading; on {
				entries++
			}
		}
		if on {
			lines = append(lines, strings.TrimRight(l, transitionSpaces))
		}
	}
	if entries != 1 || strings.Contains(strings.Join(lines, "\n"), "\x00") {
		return ""
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// transitionHeading is a heading's text without the space at its end. A line of two or three marks and a space is a
// heading of no text.
func transitionHeading(l string) (string, bool) {
	text, ok := strings.CutPrefix(l, "### ")
	if !ok {
		text, ok = strings.CutPrefix(l, "## ")
	}
	return strings.TrimRight(text, transitionSpaces), ok
}

// transitionViolations reads the rows of a spawn-ledger check: the headings of the entries that name violations,
// each once and in order, and the keys of the violations no entry names.
func transitionViolations(rows string) (headings, loose []string) {
	for _, l := range linesOf(rows) {
		f := strings.SplitN(l, "\t", 3)
		switch {
		case len(f) < 3 || f[2] == "-" || f[2] == "":
			loose = append(loose, oneLine(f[0]))
		case !slices.Contains(headings, f[2]):
			headings = append(headings, f[2])
		}
	}
	return headings, loose
}

// transitionStanding is what the closed gates 3 of a sprint recorded: each waiver line, with its digest, of a plan
// at whose nonce a close stands.
type transitionStanding map[string]bool

// transitionStandingOf takes the sprint's gate-3 plans, asides included, and its close plans. An aside counts only
// at the nonce its name gives.
func transitionStandingOf(threes, closes []record.GatePlan) transitionStanding {
	closed := map[string]bool{}
	for _, c := range closes {
		closed[c.Nonce] = c.Nonce != ""
	}
	out := transitionStanding{}
	for _, p := range threes {
		if !closed[p.Nonce] {
			continue
		}
		for _, l := range p.All(record.GatePlanWaiver) {
			out[strings.TrimRight(l, transitionSpaces)] = true
		}
	}
	return out
}

// has says whether a waiver stands. One with no digest never does.
func (s transitionStanding) has(heading, digest string) bool {
	return digest != "" && s[heading+transitionDigest+digest]
}

// transitionLedger is what check 22's script half found.
type transitionLedger int

const (
	ledgerCannot   transitionLedger = iota // no answer
	ledgerPass                             // every row passes
	ledgerNothing                          // nothing was compared
	ledgerRecorded                         // every violation is named by an entry
	ledgerFindings                         // a violation no entry names
)

func transitionLedgerOf(r ruleRun) transitionLedger {
	outcome := r.Result.Values["outcome"]
	switch exit, skip := r.Result.Exit, r.Result.Status == resSkip; {
	case r.Panic != "":
	case exit == 0 && !skip && (outcome == checks.SpawnOutcomePass || outcome == checks.SpawnOutcomeNoPin):
		return ledgerPass
	case exit == 0 && skip && (outcome == checks.SpawnOutcomePreLedger || outcome == checks.SpawnOutcomeNoRole):
		return ledgerNothing
	case exit == 1 && outcome == checks.SpawnOutcomeRecorded:
		return ledgerRecorded
	case exit == 1:
		return ledgerFindings
	}
	return ledgerCannot
}

// transitionLine is the first line of a run that opens with a word, "" when none does.
func transitionLine(r ruleRun, word string) string {
	for _, l := range r.Lines {
		if strings.HasPrefix(l, word) {
			return l
		}
	}
	return ""
}
