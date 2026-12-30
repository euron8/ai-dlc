package state

import (
	"fmt"
	"sort"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The answers of the row verbs in Values["outcome"]: the first two of all three, `listed` of `strategy rows`,
// `bound` of `strategy bind`, the others of `strategy check`.
const (
	StrategyOutcomeRefused   = "refused"
	StrategyOutcomeNoStory   = "no-story"
	StrategyOutcomeListed    = "listed"
	StrategyOutcomeBound     = "bound"
	StrategyOutcomeMatch     = "match"
	StrategyOutcomePending   = "pending"
	StrategyOutcomeDifferent = "different"
)

// strategyPastAuthoring says whether any story's table has a filled cell. A rule with colons, a cell holding
// nothing but space, a row with no strategy id and one that does not begin its line do not count: a pending answer passes, so it is
// given on a plain filled cell only.
func strategyPastAuthoring(stories []strategyStory) bool {
	for _, s := range stories {
		for _, r := range s.Table.Rows {
			if !r.Aligned && !r.Indented && !r.NoID && (!strategyEmpty(r.Kind) || !strategyEmpty(r.Resolves)) {
				return true
			}
		}
	}
	return false
}

// strategyDocRows is the mapping rows of a strategy document: its unfenced lines of the exact row form.
func strategyDocRows(sprint string, t strategyText) (rows []string) {
	form := regexp.MustCompile(`^\| ST` + sprint + `-[0-9]+\.[0-9]+-AC[0-9]+[a-z]? \| (?:[a-z]|-) \| S` + sprint + `-[0-9]+\.[0-9]+ \|$`)
	for i, l := range t.Lines {
		if t.live(i) && form.MatchString(l) {
			rows = append(rows, l)
		}
	}
	return rows
}

// strategyDiffer compares two lists of rows whatever their order, a row standing twice counting twice. It
// lists the rows only want has, each after `< `, and the rows only have has, each after `> `.
func strategyDiffer(want, have []string) (diff []string) {
	left := map[string]int{}
	for _, r := range have {
		left[r]++
	}
	var missing, extra []string
	for _, r := range want {
		if left[r] > 0 {
			left[r]--
			continue
		}
		missing = append(missing, "< "+r)
	}
	for r, n := range left {
		for ; n > 0; n-- {
			extra = append(extra, "> "+r)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return append(missing, extra...)
}

// strategyCompare answers for a strategy document and the rows derived from the stories. lines are printed as they
// are; bad is the finding, on one line.
func strategyCompare(sprint string, doc strategyFile, want []string) (lines []string, outcome string, bad []base.Finding) {
	text, at, why := strategyRead(doc.Data)
	if why == "" && text.Open > 0 {
		at, why = text.Open, strategyOpenText(text.Open)
	}
	if why != "" {
		return nil, StrategyOutcomeRefused, []base.Finding{strategyRefusal(doc.Path, at, "%s", why)}
	}
	have := strategyDocRows(sprint, text)
	if len(have) == 0 {
		return []string{fmt.Sprintf("PENDING -- %s carries no mapping row of the form `| ST%s-<epic>.<story>-AC<label> | <case> | <story id> |`", base.ShownName(doc.Path), sprint)}, StrategyOutcomePending, nil
	}
	if diff := strategyDiffer(want, have); len(diff) > 0 {
		return diff, StrategyOutcomeDifferent, []base.Finding{{Rule: StrategyRule, Path: doc.Path,
			Text: fmt.Sprintf("DIFFERENT -- %d row(s) printed above: `<` a row the stories give and this file lacks, `>` a row only this file has", len(diff))}}
	}
	return []string{fmt.Sprintf("ok -- %d mapping row(s) in %s equal the derived rows", len(want), base.ShownName(doc.Path))}, StrategyOutcomeMatch, nil
}
