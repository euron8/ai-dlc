package state

import (
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
)

// StrategyCheck is the verb: it compares the mapping rows of a strategy document with those the stories give.
// A story whose table somebody has filled in is past authoring, and the answer is pending before any story's
// criteria are judged or the document is opened.
func StrategyCheck(w base.World, args []string) base.Result {
	s, end := strategyOpen(w, StrategyCheckVerb, args, "--strategy")
	if end != nil {
		return *end
	}
	if strategyPastAuthoring(s.Stories) {
		fmt.Fprintln(w.Stdout, "PENDING -- a story's strategy table has a filled Kind or Resolves to cell: the stories are past authoring, and only tables at authoring are compared")
		return base.Result{Values: map[string]string{"outcome": StrategyOutcomePending}}
	}
	if end := s.underived(); end != nil {
		return *end
	}
	path := s.Vals["--strategy"]
	in, err := w.FS.Stat(path)
	if err == nil && !in.IsRegular {
		err = fmt.Errorf("%s is not a file", base.ShownName(path))
	}
	var data []byte
	if err == nil {
		data, err = w.FS.ReadFile(path)
	}
	if err != nil {
		return base.Refuse(w, "%s: %v", StrategyCheckVerb, base.ShownName(err.Error()))
	}
	want := strategyMapping(s.Sprint, s.Stories, s.Counts)
	lines, outcome, bad := strategyCompare(s.Sprint, strategyFile{Path: path, Data: data}, want)
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	if len(bad) > 0 {
		return *strategyRefused(outcome, bad)
	}
	res := base.Result{Values: map[string]string{"outcome": outcome}}
	if outcome == StrategyOutcomeMatch {
		res.Values["rows"] = strconv.Itoa(len(want))
	}
	return res
}
