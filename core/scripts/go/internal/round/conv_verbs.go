package round

import "ai-dlc/internal/base"

func init() {
	base.Register(base.Verb{Name: ConvergeVerb, Usage: convergeUsage, Run: Converge})
	base.Register(base.Verb{Name: ConvergeStateVerb, Usage: convergeUsage, Run: ConvergeState})
	base.Register(base.Verb{Name: ConvergeKindsVerb, Usage: convergeUsage, Run: ConvergeKinds})
}

// Converge is the gate's full verdict on a series: Exit 0 when it converged, Exit 1 with findings when it did
// not or when no series was found, Exit 2 when the rule could not run.
func Converge(w base.World, args []string) base.Result {
	r, res := convOpen(w, ConvergeVerb, convModeFull, args)
	if res != nil {
		return *res
	}
	if res = r.convJudgeSeries(); res != nil {
		return *res
	}
	return r.convGate()
}

// ConvergeState answers whether another pass of a series is permitted: Exit 0 with Values[state] CONTINUE,
// CONVERGED or RESOLVED; Exit 1 with Values[state] naming a stop, or with Values[outcome] unadjudicable and no
// state (a pass refused that a looser reading could still count is both: the outcome and the state UNFILLED); Exit 0 with Status SKIP and Reason empty when there is no series; Exit 2 when the rule could not run
// and no stop stands without what could not be read (convStateBlind).
func ConvergeState(w base.World, args []string) base.Result {
	res, _ := convStateRead(w, args, convReadOne)
	return res
}

// convStateRead is the state answer under one reading; two reports that the readings name two
// directories. When the rule could not run for another reason, a stop that stands all the same is the answer.
func convStateRead(w base.World, args []string, reading convReading) (base.Result, bool) {
	res, two := convStateOnce(w, args, reading)
	if res.Values[ConvValueOutcome] == ConvOutcomeCouldNotRun && !(two && reading == convReadOne) {
		return convStateBlind(w, args, reading, res)
	}
	return res, two
}

func convStateOnce(w base.World, args []string, reading convReading) (base.Result, bool) {
	r, res, two := convOpenRead(w, ConvergeStateVerb, convModeState, args, reading)
	if res != nil {
		return *res, two
	}
	if res = r.convJudgeSeries(); res != nil {
		return *res, r.two
	}
	return r.convStateAnswer(), r.two
}

// ConvHookState is the state answer for a hook that must stop a dispatch. It is ConvergeState, except where a
// series or record is named through `..` after a link and the path read as text and the directory opened are
// two directories: there the series is judged under each reading, and a stop under either is the answer;
// another pass is permitted only when both readings permit it. A caller reads the Result it returns, never what
// is printed: on such a path each reading prints its own lines.
func ConvHookState(w base.World, args []string) base.Result {
	res, two := convStateRead(w, args, convReadOne)
	if !two {
		return res
	}
	text, _ := convStateRead(w, args, convReadText)
	opened, _ := convStateRead(w, args, convReadOpened)
	return convHookEither(text, opened)
}

// ConvergeKinds answers, for a series, which resolution kinds a record could use, in Values[kinds]: Exit 0
// once the arguments are read and the series is listed, Exit 2 before that.
func ConvergeKinds(w base.World, args []string) base.Result {
	r, res := convOpen(w, ConvergeKindsVerb, convModeKinds, args)
	if res != nil {
		return *res
	}
	if res = r.convJudgeSeries(); res != nil {
		return *res
	}
	return r.convKindsAnswer()
}
