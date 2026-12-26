package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/round"
)

// The answers of `strategy self-check` and `strategy handoff-check` in Values["outcome"]; the first also
// answers StrategyOutcomeNoStory, the second never StrategyOutcomeIncomplete.
const (
	StrategyOutcomePass       = "pass"
	StrategyOutcomeFail       = "fail"
	StrategyOutcomeIncomplete = "incomplete"
)

// strategyKinds are the words a Kind cell may hold.
var strategyKinds = map[string]bool{"test": true, "predicate": true, "deploy-time": true}

// strategyKindStory judges the Kind cells of one story, named name in its lines. Only a story whose table
// carries the era line is judged, but a file that cannot be read to its end refuses either way. At handoff no
// Kind or Resolves to cell may be empty; before it an empty one is work still to do.
func strategyKindStory(name string, data []byte, handoff bool) (judged bool, bad []string) {
	say := func(format string, a ...any) { bad = append(bad, base.ShownName(name)+": "+fmt.Sprintf(format, a...)) }
	text, line, why := strategyRead(data)
	switch {
	case why != "":
		say("line %d: %s", line, why)
		return true, bad
	case text.Open > 0:
		say("%s", strategyOpenText(text.Open))
		return true, bad
	}
	tab := strategyReadTable(text)
	if !tab.Stamped {
		return false, nil
	}
	if len(tab.Heads) > 1 {
		say("%d `## Strategy Test IDs` headings; a story carries exactly one", len(tab.Heads))
	}
	ids := 0
	for _, r := range tab.Rows {
		if !r.NoID {
			ids++
		}
	}
	if ids == 0 {
		say("its strategy table has no row")
	}
	for _, r := range tab.Rows {
		if r.Kind != "" && !strategyKinds[r.Kind] {
			say("%s case %s: Kind %q is not one of test, predicate, deploy-time", base.ShownName(r.ID), base.ShownName(r.Case), r.Kind)
		}
		if handoff && (strategyEmpty(r.Kind) || strategyEmpty(r.Resolves)) {
			say("%s case %s: Kind or Resolves to is empty", base.ShownName(r.ID), base.ShownName(r.Case))
		}
	}
	return true, bad
}

// strategyTally is what the checks of one run came to.
type strategyTally struct {
	Ran    int
	Failed []string // labels
	NotRun []string // labels
}

// verdict is the last line of the run, its outcome and its exit. It passes only when every check ran and none
// failed.
func (t strategyTally) verdict() (line, outcome string, exit int) {
	const head = "STRATEGY-SELF-CHECK: "
	switch {
	case len(t.Failed) > 0:
		return head + "FAIL -- " + strings.Join(t.Failed, " "), StrategyOutcomeFail, 1
	case len(t.NotRun) > 0:
		return head + "INCOMPLETE -- not run: " + strings.Join(t.NotRun, " "), StrategyOutcomeIncomplete, 1
	case t.Ran == 0:
		return head + "FAIL -- no check ran", StrategyOutcomeFail, 1
	}
	return fmt.Sprintf("%sPASS (%d checks)", head, t.Ran), StrategyOutcomePass, 0
}

// strategyCalled is what a called rule came to.
type strategyCalled int

const (
	strategyCalledOK strategyCalled = iota
	strategyCalledFailed
	strategyCalledNotRun // it could not run
)

// strategyJudge reads a called rule's result. Exit 0 passes with no Status, or as a SKIP that gives its
// reason; every result the contract does not allow is a rule that could not run.
func strategyJudge(r base.Result) strategyCalled {
	switch {
	case r.Exit == 0 && (r.Status == "" || r.Status == "SKIP" && r.Reason != ""):
		return strategyCalledOK
	case r.Exit == 1 && r.Status == "":
		return strategyCalledFailed
	}
	return strategyCalledNotRun
}

// strategyPassNote is what stands after the label of a rule that passed: why it skipped, or the arms it says it could
// not judge, which its exit does not tell.
func strategyPassNote(r base.Result) string {
	if r.Status != "" {
		return " (skip " + r.Reason + ")"
	}
	arms := r.Values[round.ConvValueUnjudged]
	if arms == "" {
		return ""
	}
	return " (not judged: " + base.ShownName(strings.NewReplacer("\t", " ", "\n", ", ").Replace(arms)) + ")"
}

// strategyTail is the last n lines of what a rule printed and found, blank lines left out.
func strategyTail(printed string, found []base.Finding, n int) []string {
	var out []string
	for _, l := range strings.Split(printed, "\n") {
		if base.TrimBlank(l) != "" {
			out = append(out, l)
		}
	}
	for _, f := range found {
		out = append(out, base.FindingLine(f))
	}
	return out[max(0, len(out)-n):]
}

// strategySeriesPass says whether one of a directory's names is a pass of a series: it begins with the
// prefix, and it is no dot file unless the prefix begins with the dot.
func strategySeriesPass(names []string, prefix string) bool {
	for _, n := range names {
		if strings.HasPrefix(n, prefix) && (prefix != "" || !strings.HasPrefix(n, ".")) {
			return true
		}
	}
	return false
}
