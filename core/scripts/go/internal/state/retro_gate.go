package state

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// RetroGateVerb runs the retro gate's scripted arms.
const RetroGateVerb = "retro gate"

func init() {
	base.Register(base.Verb{Name: RetroGateVerb, Usage: "--sprint <N>", Run: RetroGate})
}

// RetroGate asks the five rules and records nothing: the gate records each arm. Values["arms"] holds one line
// for each arm, in this order always: id, verdict, examined, evidence and message, apart by tabs.
func RetroGate(w base.World, args []string) base.Result {
	if len(args) != 2 || args[0] != "--sprint" || !retroSprintOK(args[1]) {
		return base.Usage(w, RetroGateVerb)
	}
	w, no := retroOwn(w, RetroGateVerb)
	if no != nil {
		return *no
	}
	w.Cwd = w.Root // the rules name a file as it is given to them: from the root
	n := args[1]
	doc, found, err := retroRead(w, retroAt(w, retroDocRel(n)))
	if err == nil && !found {
		err = errors.New(retroDocRel(n) + " is absent; the retro document is written before the gate")
	}
	if err != nil {
		return retroCannot(w, RetroGateVerb, err)
	}
	schema, err := prov.LoadSchema(w)
	if err != nil {
		return retroCannot(w, RetroGateVerb, err)
	}
	text, _ := prov.Text(doc)
	block := retroCall(w, func(w base.World, args []string) base.Result { return prov.Check(w, args) },
		retroAt(w, retroDocRel(n)), "--require-skill", "bmad-party-mode")
	arms := []retroGateArm{retroGateJudge("retro-2", prov.CheckVerb, block, strconv.Itoa(len(prov.Blocks(schema, text))))}
	for _, x := range []struct {
		id, verb string
		rule     func(base.World, []string) base.Result
		args     []string
	}{
		{"retro-3", checks.CloseMandatoryRulesVerb, checks.CloseMandatoryRules, []string{n}},
		{"retro-4", checks.CloseAuditAnchorsVerb, checks.CloseAuditAnchors, []string{retroStateRel(record.CloseAnchorsName)}},
		{"retro-5", checks.ArtifactBudgetVerb, checks.ArtifactBudget, []string{"--warn-only", "--fail-on", record.SnapshotName, "--fail-on", "whole-read-pool"}},
		{"retro-artifact-paths", checks.ArtpathVerb, checks.ArtifactPaths, nil},
	} {
		r := retroCall(w, x.rule, x.args...)
		arms = append(arms, retroGateJudge(x.id, x.verb, r, r.Values["examined"]))
	}
	for _, a := range arms {
		f := strings.SplitN(a.row(), "\t", 5)
		fmt.Fprintf(w.Stdout, "GATE-ARM %s %s examined=%s %s %s\n", f[0], f[1], f[2], f[3], f[4])
	}
	return retroGateTotal(arms)
}
