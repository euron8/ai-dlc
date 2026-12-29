package update

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

func selfupGateRun(w base.World, args []string) base.Result {
	return selfupGateWith(w, selfupReal, args)
}

func selfupGateWith(w base.World, ask selfupAsk, args []string) base.Result {
	dist, rest, ok := selfupArgs(args, 3)
	if !ok {
		return base.Usage(w, SelfupGateVerb)
	}
	a, err := selfupGate(w, ask, SelfupRange{Dist: dist, Base: rest[0], Theirs: rest[1], Consumer: rest[2]})
	if err != nil {
		return base.Refuse(w, "%s: %v", SelfupGateVerb, err)
	}
	for _, r := range a.Rows {
		fmt.Fprintln(w.Stdout, selfupRowLine(r))
	}
	return base.Result{Exit: selfupExit(a.Outcome), Values: map[string]string{
		"outcome": a.Outcome, "record": a.Record, "safe_stop": a.SafeStop, "carried": strings.Join(a.Carried, "\n"),
	}}
}
