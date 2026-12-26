package checks

import "ai-dlc/internal/base"

// The programs this unit replaces, by file name without the ending.
const (
	closeOldAnchors   = "validate-audit-anchors"
	closeOldBmad      = "validate-bmad-invocations"
	closeOldCIGates   = "validate-ci-gates"
	closeOldCycle     = "validate-cycle-commits"
	closeOldMandatory = "validate-mandatory-rules"
	closeOldRetro     = "validate-retro-evidence"
	closeOldTrunkGate = "validate-trunk-audit-gate"
	closeOldLayerDebt = "audit-layer-debt"
	closeOldRouting   = "audit-upstream-routing"
)

// closeOld is an old program's path from the distribution's root.
func closeOld(name string) string { return "core/scripts/" + name + closeShell }

// closeReplaced lists what replaces each use of the old programs.
func closeReplaced() []base.Replacement {
	const program = "ai-dlc "
	return []base.Replacement{
		{Old: closeOld(closeOldAnchors), Form: "", Verb: program + CloseAuditAnchorsVerb},
		{Old: closeOld(closeOldAnchors), Form: "--check", Verb: program + CloseAuditAnchorsVerb},
		{Old: closeOld(closeOldAnchors), Form: "--entries", Verb: program + CloseAuditEntriesVerb},
		{Old: closeOld(closeOldAnchors), Form: "--prior-sprint-sha", Verb: program + ClosePriorAnchorVerb},
		{Old: closeOld(closeOldAnchors), Form: "--close-record", Verb: program + CloseAuditCloseVerb},
		{Old: closeOld(closeOldAnchors), Form: "--render", Verb: program + CloseAuditRenderVerb},
		{Old: closeOld(closeOldAnchors), Form: "--trunk-push", Verb: program + CloseAuditBackfillVerb},
		{Old: closeOld(closeOldBmad), Form: "", Verb: program + CloseBmadInvocationsVerb},
		{Old: closeOld(closeOldCIGates), Form: "", Verb: program + CloseCIGatesVerb},
		{Old: closeOld(closeOldCycle), Form: "", Verb: program + CloseCycleCommitsVerb},
		{Old: closeOld(closeOldCycle), Form: "--audit-trunk", Verb: program + CloseTrunkCommitsVerb},
		{Old: closeOld(closeOldMandatory), Form: "", Verb: program + CloseMandatoryRulesVerb},
		{Old: closeOld(closeOldRetro), Form: "", Verb: program + CloseRetroEvidenceVerb},
		{Old: closeOld(closeOldTrunkGate), Form: "", Verb: program + CloseTrunkAuditVerb},
		{Old: closeOld(closeOldLayerDebt), Form: "", Verb: program + CloseLayerDebtVerb},
		{Old: closeOld(closeOldRouting), Form: "", Verb: program + CloseUpstreamRoutingVerb},
	}
}

func init() {
	for _, r := range closeReplaced() {
		base.AddReplaced(r)
	}
}
