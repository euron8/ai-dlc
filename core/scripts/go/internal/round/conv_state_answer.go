package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// convStateAnswer is the state verb's answer once the series is judged: one line, `<STATE>` and the last pass
// between a tab, and with UNFILLED the instruction that lifts it as a third field.
func (r *convRun) convStateAnswer() base.Result {
	c, last := &r.core, r.passes[r.convLast()]
	state, exit := convStateDecide(convStateFlags{
		AfterWalked:   c.AfterWalked != "",
		Reopened:      c.ReopenLive,
		Ceiling:       c.CeilingLive,
		AfterTerminal: c.AfterTerminal != "",
		Resolved:      c.Resolved,
		CapUnresolved: c.CapUnresolved,
		Divergent:     last.Verdict == convVerdictDivergent || c.DivergedLive || c.HardUnresolved,
		Stalled:       c.StallLive,
		Capped:        c.CapLive,
		Met:           last.Verdict == convVerdictMet,
	})
	return r.convStateSay(state, convOr(c.AfterWalked, c.AfterTerminal), exit)
}

// convHeldAnswer is the state verb's answer when a pass is refused that a looser reading could still count, so that
// the series may stand at a stop nobody can name: UNFILLED, whose fix names the pass and its line, beside the
// outcome unadjudicable.
func (r *convRun) convHeldAnswer() base.Result {
	r.set(ConvValueOutcome, ConvOutcomeUnadjudicable)
	return r.convStateSay(ConvStateUnfilled, r.held, 1)
}

// convStateSay prints and closes the answer; why is what UNFILLED says.
func (r *convRun) convStateSay(state, why string, exit int) base.Result {
	last := r.passes[r.convLast()]
	line := state + "\t" + base.ShownName(last.File)
	r.set(ConvValueState, state)
	r.set(ConvValuePass, last.File)
	if state == ConvStateUnfilled {
		fix := convOneLine(why)
		line += "\t" + base.ShownName(fix)
		r.set(ConvValueFix, fix)
	}
	r.convSetLists()
	fmt.Fprintln(r.w.Stdout, line)
	return r.result(exit)
}

// convSetLists puts what no verb could check, and what came late, among the answer's values.
func (r *convRun) convSetLists() {
	if len(r.core.Unverifiable) > 0 {
		r.set(ConvValueUnverifiable, strings.Join(r.core.Unverifiable, "\n"))
	}
	if len(r.core.Late) > 0 {
		r.set(ConvValueLate, strings.Join(r.core.Late, "\n"))
	}
}
