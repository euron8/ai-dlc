package checks

import "ai-dlc/internal/base"

// The rules at close, as verbs of the program ai-dlc. Each has an exported function of the verb signature.
const (
	CloseAuditAnchorsVerb    = "check audit-anchors"
	CloseAuditEntriesVerb    = "check audit-entries"
	ClosePriorAnchorVerb     = "check prior-anchor"
	CloseAuditCloseVerb      = "check audit-close"
	CloseAuditRenderVerb     = "check audit-render"
	CloseAuditBackfillVerb   = "check audit-backfill"
	CloseBmadInvocationsVerb = "check bmad-invocations"
	CloseCIGatesVerb         = "check ci-gates"
	CloseCycleCommitsVerb    = "check cycle-commits"
	CloseTrunkCommitsVerb    = "check trunk-commits"
	CloseTrunkAuditVerb      = "check trunk-audit"
	CloseMandatoryRulesVerb  = "check mandatory-rules"
	CloseRetroEvidenceVerb   = "check retro-evidence"
	CloseLayerDebtVerb       = "check layer-debt"
	CloseUpstreamRoutingVerb = "check upstream-routing"
)

// closeVerbs is every verb of this unit with its usage line, in the card's order.
func closeVerbs() []base.Verb {
	return []base.Verb{
		{Name: CloseAuditAnchorsVerb, Usage: "<file>", Run: CloseAuditAnchors},
		{Name: CloseAuditEntriesVerb, Usage: "<file>", Run: CloseAuditEntries},
		{Name: ClosePriorAnchorVerb, Usage: "<file> <sprint>", Run: ClosePriorAnchor},
		{Name: CloseAuditCloseVerb, Usage: "<file> <sprint> <reason> <sha>", Run: CloseAuditClose},
		{Name: CloseAuditRenderVerb, Usage: "", Run: CloseAuditRender},
		{Name: CloseAuditBackfillVerb, Usage: "", Run: CloseAuditBackfill},
		{Name: CloseBmadInvocationsVerb, Usage: "[--skills-root D] [--rules-root D]", Run: CloseBmadInvocations},
		{Name: CloseCIGatesVerb, Usage: "", Run: CloseCIGates},
		{Name: CloseCycleCommitsVerb, Usage: "[<branch>]", Run: CloseCycleCommits},
		{Name: CloseTrunkCommitsVerb, Usage: "[<genesis>]", Run: CloseTrunkCommits},
		{Name: CloseTrunkAuditVerb, Usage: "[--sprint <N>] [--snapshot P]", Run: CloseTrunkAudit},
		{Name: CloseMandatoryRulesVerb, Usage: "<sprint>", Run: CloseMandatoryRules},
		{Name: CloseRetroEvidenceVerb, Usage: "<branch> <sprint>", Run: CloseRetroEvidence},
		{Name: CloseLayerDebtVerb, Usage: "[--register F] [--json]", Run: CloseLayerDebt},
		{Name: CloseUpstreamRoutingVerb, Usage: "[--backlog P] [--json]", Run: CloseUpstreamRouting},
	}
}

func init() {
	for _, v := range closeVerbs() {
		base.Register(v)
	}
}
