package gate

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// ruleFunc is a rule's function: a verb's own signature.
type ruleFunc func(w base.World, args []string) base.Result

// ruleFuncs is every rule in this tree that a row of the gate table names or that a gate's close calls, by its
// verb or its name. A test puts something else in place of one.
var ruleFuncs = map[string]ruleFunc{
	checks.SuppressVerb:     checks.Suppress,
	checks.AttestVerifyVerb: checks.AttestVerify,
	checks.TablesVerb:       checks.Tables,
	checks.StubAuditVerb:    checks.StubAudit,
	steer.VerbAudit:         steer.AuditVerb,
	prov.StraysVerb:         func(w base.World, args []string) base.Result { return prov.Strays(w, args) },
	derive.OwedVerb:         derive.Owed,
	record.SprintCheckVerb:  record.SprintCheck,
	ruleEscalations:         checks.EscResolution,
	ruleEscalationSet:       checks.EscStatus,
	ruleConverge:            round.Converge,
	ruleDraftStamps:         checks.Drafts,
	ruleSpecAdoption:        checks.AdoptVerdictRun,
	ruleSpecShape:           checks.SpecShapeSprint,
	ruleRequests:            checks.Coverage,
	ruleScope:               checks.Scope,
	ruleLockedAnchor:        checks.Anchor,
	ruleSpecJoin:            checks.SpecJoin,
	ruleFalsifiable:         checks.Falsify,
	ruleInvocations:         checks.CloseBmadInvocations,
	ruleTrunkAudit:          checks.CloseTrunkAudit,
	ruleRetroEvidence:       checks.CloseRetroEvidence,
	ruleAuditEntries:        checks.CloseAuditEntries,
	ruleConservation:        checks.Conserve,
	ruleBudget:              checks.ArtifactBudget,
	ruleLogEvidence:         func(w base.World, args []string) base.Result { return checks.ArtifactBudgetEvidence(w, args[0]) },
	ruleRetroGate:           state.RetroGate,
	ruleSeatsOwed:           round.SeatsOwed,
}
