package update

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/state"
)

const applyRefsUsage = "[--dist <dir>] --base <ref> --theirs <ref>"

func init() {
	base.Register(base.Verb{Name: ApplyGatesVerb, Usage: applyRefsUsage, Run: applyGates})
}

// applyGates runs the five checks of a tree that a pull has written, each whatever the others answered, and prints a
// verdict on each. It writes nothing. Exit 0: all pass; 1: one found something; 2: one could not tell, or the
// arguments are wrong. Values: outcome, and the verdict of each check under its name.
func applyGates(w base.World, args []string) base.Result {
	a, bad := applyRefsOf(args)
	if bad != "" {
		base.Refuse(w, "%s: %s", ApplyGatesVerb, bad)
		return base.Usage(w, ApplyGatesVerb)
	}
	answers := []applyGateCheck{
		applyGateOf(applyGateTokens, base.Call(w, ApplyTokensVerb)),
		applyGateOf(applyGateHooks, base.Call(w, checks.HookregVerb, "--root", w.Root)),
		applyGateOf(applyGateTaught, base.Call(w, state.SyncTaughtSchemaVerb, "--check")),
	}
	refs, err := applyRefsOpen(w, a)
	answers = append(answers,
		applyGateAsk(applyGateSites, err, func() applyGateCheck { return applyGateSitesOf(ClassifySites(w, refs)) }),
		applyGateAsk(applyGateBlockers, err, func() applyGateCheck {
			return applyGateBlockersOf(ClassifyBlockers(w, refs, ClassifyBlockersInput{AfterWrite: true}))
		}))
	text, words, exit := applyGateVerdict(answers)
	if _, err := fmt.Fprint(w.Stdout, text); err != nil {
		return base.Refuse(w, "%s: the answer could not be printed: %v", ApplyGatesVerb, err)
	}
	return base.Result{Exit: exit, Values: words}
}

// applyRefsOpen opens the release and the project, and resolves both refs.
func applyRefsOpen(w base.World, a applyRefs) (ClassifyRefs, error) {
	var had Proj // the project as the clone is found in it, for the opening below
	if a.Dist == "" {
		had, _ = ProjOpen(w, w.Root) // one that does not open: applyDistOf says why
	}
	d, err := applyDistOf(w, had, a.Dist)
	if err != nil {
		return ClassifyRefs{}, err
	}
	r, err := classifyOpen(w, d, had, d.Dir(), a.Base, a.Theirs, w.Root)
	if err == nil {
		_, err = r.Proj.OwnGit()
	}
	return r, err
}

// applyGateAsk asks a check that reads the release. One that panics, or whose release did not open, did not run.
func applyGateAsk(name string, open error, ask func() applyGateCheck) (c applyGateCheck) {
	if open != nil {
		return applyGateCheck{Name: name, Why: open.Error()}
	}
	defer func() {
		if p := recover(); p != nil {
			c = applyGateCheck{Name: name, Why: fmt.Sprint("panic: ", p)}
		}
	}()
	return ask()
}
