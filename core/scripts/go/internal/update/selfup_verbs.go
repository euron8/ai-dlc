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

func selfupSafeStopRun(w base.World, args []string) base.Result {
	return selfupSafeStopWith(w, selfupReal, args)
}

func selfupSafeStopWith(w base.World, ask selfupAsk, args []string) base.Result {
	dist, rest, ok := selfupArgs(args, 3)
	if !ok {
		return base.Usage(w, SelfupSafeStopVerb)
	}
	undecided := func(why string) base.Result {
		fmt.Fprintf(w.Stderr, "%s: %s\n", SelfupSafeStopVerb, why)
		return base.Result{Exit: 2, Values: map[string]string{"outcome": SelfupUndecided}}
	}
	d, stopped := selfupOpen(w, ask, SelfupRange{Dist: dist, Base: rest[0], Theirs: rest[1], Consumer: rest[2]}, (*selfupDesk).cutShort)
	if stopped != nil {
		var why []string
		for _, r := range stopped {
			why = append(why, r.Text)
		}
		return undecided(strings.Join(why, " "))
	}
	stop, err := d.safeStop()
	if err != nil {
		return undecided(err.Error())
	}
	if stop == "" {
		fmt.Fprintf(w.Stderr, "%s: no release between the two both self-updates cleanly and brings machinery.\n", SelfupSafeStopVerb)
		return base.Result{Values: map[string]string{"outcome": "none"}}
	}
	fmt.Fprintln(w.Stdout, stop)
	return base.Result{Exit: 1, Values: map[string]string{"outcome": "safe-stop", "ref": stop}}
}
