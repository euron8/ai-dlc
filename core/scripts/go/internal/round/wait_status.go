package round

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// WaitStatusOptions is how a status is asked: the options of a wait that change what counts as delivered.
type WaitStatusOptions struct {
	Complete       bool     // a file is delivered only when it closes with a seat's marker
	CompleteRepair bool     // ... only when it closes with a serial repair's marker
	ShardHeader    string   // "", WaitHeaderConvergence or WaitHeaderElicitation
	Since          string   // "" or an instant as a caller writes it: seconds, or 2006-01-02T15:04:05Z
	Dispatch       []string // dispatch ids, as WaitDispatchFlag takes them
}

// The classes a path's status has. They are the names of the Values a wait answers with.
const (
	WaitClassDelivered  = WaitValueDelivered
	WaitClassWaiting    = WaitValueWaiting
	WaitClassUnfinished = WaitValueUnfinished
	WaitClassUnsettled  = WaitValueUnsettled
)

// WaitPathStatus is one path's status.
type WaitPathStatus struct {
	Path  string
	Class string   // one of the WaitClass names
	Lines []string // the lines the status verb prints for the path, the one that opens with its class first
}

// WaitStatus is the status of every path asked for.
type WaitStatus struct {
	Paths []WaitPathStatus // in the order asked
	Lines []string         // every line the status verb prints on its standard output, in order
}

// The one word a refused status carries in Values[WaitValueRefused].
const (
	waitStatusRefusedUsage    = "usage"    // the options or the paths cannot be asked
	waitStatusRefusedDispatch = "dispatch" // a dispatch id names no single dispatch
	waitStatusRefusedSince    = "since"    // the instant given is after the earliest dispatch
	waitStatusRefusedPlace    = "place"    // the root or the working directory cannot be placed
	waitStatusRefusedState    = "state"    // a record of a path's join cannot be read
)

// waitStatusRefusal is a question that has no answer.
type waitStatusRefusal struct {
	Word string // one of the waitStatusRefused words
	Text string
}

func (r waitStatusRefusal) Error() string { return r.Text }

// WaitStatusOf says, for each path, what a wait armed with the same options would decide now. It sleeps for
// nothing, charges no beat, creates no directory and writes no file. A non-nil error is a refusal: the
// question as asked has no answer (a blank path, a pair of options that cannot go together, a dispatch id
// that names no single dispatch) or a record it rests on cannot be read, and nothing in the answer is to be used.
func WaitStatusOf(w base.World, o WaitStatusOptions, paths []string) (WaitStatus, error) {
	all := waitOptions{Paths: paths, Since: o.Since, Dispatch: o.Dispatch, Complete: o.Complete,
		CompleteRepair: o.CompleteRepair, ShardHeader: o.ShardHeader}
	common := new(string)
	ask, rows, err := waitDeliverAskOf(w, all, common)
	if err != nil {
		return WaitStatus{}, err
	}
	var s WaitStatus
	var out []string // the paths that are not delivered
	for _, p := range paths {
		if why := waitJoinedUnread(w, waitJoinedBase(ask, p), p, waitJoinedSinceExt, waitJoinedSettleExt, waitJoinedRevisedExt, waitJoinedDeliveredExt); why != "" {
			return WaitStatus{}, waitStatusRefusal{Word: waitStatusRefusedState, Text: why}
		}
		j := waitJoinedOpen(w, ask, p)
		d := waitDeliverLook(w, ask, j)
		one := WaitPathStatus{Path: p, Class: d.Class, Lines: []string{waitDeliverLine(ask, p, d)}}
		if line := waitDeliverRevisedLine(w, ask, j); line != "" {
			one.Lines = append(one.Lines, line)
		}
		if d.Class != WaitClassDelivered {
			out = append(out, p)
		}
		s.Paths = append(s.Paths, one)
		s.Lines = append(s.Lines, one.Lines...)
	}
	if len(out) > 0 {
		all.Paths = out
		s.Lines = append(s.Lines, waitStatusDispatchLines(w, all, rows, common)...)
	}
	s.Lines = append(s.Lines, fmt.Sprintf("%s -- %d delivered, %d not. Nothing slept, nothing was written, no beat was charged.",
		WaitWordStatus, len(paths)-len(out), len(out)))
	return s, nil
}

// waitStatusDispatchLines is what a status says about who writes the paths that are not delivered; o.Paths is
// those paths alone, and there is at least one. It names the dispatches that finished with their record still
// open, then the ones that failed, and, with o.Complete, how long the agent of each review shard has been silent, or
// that this cannot be read: outside a session, or with no transcripts of the session's agents.
func waitStatusDispatchLines(w base.World, o waitOptions, rows []waitDispatchRow, common *string) []string {
	if len(rows) == 0 && !o.Complete {
		return nil
	}
	e := waitBeatEyesOf(w, o, rows, common)
	now := w.Now().Unix()
	lines := e.agentLines(e.look(now, true), o.Paths, nil)
	if o.Complete {
		lines = append(lines, e.seatLines(o.Paths, now)...)
	}
	return lines
}

func waitStatusRun(w base.World, args []string) base.Result {
	refuse := func(word, text string) base.Result {
		fmt.Fprintf(w.Stderr, "REFUSED: %s: %s\n", WaitStatusVerb, base.ShownName(text))
		return base.Result{Exit: 2, Values: map[string]string{WaitValueRefused: word}}
	}
	o, refusal := waitArgs(WaitStatusVerb, args)
	if refusal != "" {
		return refuse(waitStatusRefusedUsage, refusal)
	}
	s, err := WaitStatusOf(w, WaitStatusOptions{Complete: o.Complete, CompleteRepair: o.CompleteRepair,
		ShardHeader: o.ShardHeader, Since: o.Since, Dispatch: o.Dispatch}, o.Paths)
	if err != nil {
		word := waitStatusRefusedUsage
		var r waitStatusRefusal
		if errors.As(err, &r) {
			word = r.Word
		}
		return refuse(word, err.Error())
	}
	for _, line := range s.Lines {
		fmt.Fprintln(w.Stdout, line)
	}
	by := map[string][]string{WaitClassDelivered: nil, WaitClassWaiting: nil, WaitClassUnfinished: nil, WaitClassUnsettled: nil}
	for _, p := range s.Paths {
		by[p.Class] = append(by[p.Class], p.Path)
	}
	values := map[string]string{}
	for class, paths := range by {
		values[class] = strings.Join(paths, "\n")
	}
	return base.Result{Values: values}
}
