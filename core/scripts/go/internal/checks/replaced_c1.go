package checks

import "ai-dlc/internal/base"

// The rows of unit C1: nine check scripts and the adjudication library, one row per form.

// replacedOld is an old file's path from the distribution's root, built from its short name.
func replacedOld(name string) string {
	if name == "gate_adjudication" {
		return "core/scripts/" + name + ".py"
	}
	return "core/scripts/validate-" + name + ".sh"
}

// replacedVerbs is every form with a command: the old file's short name, the form, the command after the
// program.
func replacedVerbs() [][3]string {
	const ga, he = "gate-adjudication", "handoff-evidence"
	return [][3]string{
		{"gate-manifest", "", ManifestVerb},
		{"gate3-tables", "", TablesVerb},
		{he, "", HandoffEvidenceVerb},
		{he, "--gate2", HandoffEvidenceVerb + " --gate2"},
		{he, "--strategy", HandoffStrategyVerb},
		{he, "--smoke", HandoffSmokeVerb},
		{he, "--list-captures", HandoffCapturesVerb},
		{he, "--render-dar", HandoffDarVerb},
		{"carried-findings", "", CarriedVerb},
		{"spawn-ledger", "", SpawnVerb},
		{"spawn-ledger", "--fold-architect", SpawnFoldVerb},
		{"suppression-lifetime", "", SuppressVerb},
		{"stub-audit", "", StubAuditVerb},
		{"h2-attestation", "--attest", AttestVerb},
		{"h2-attestation", "--verify", AttestVerifyVerb},
		{ga, "", AdjudVerb + " verdict"},
		{ga, "--expected", AdjudVerb + " expected"},
		{ga, "--subjects", AdjudVerb + " subjects"},
		{ga, "--carry-plan", AdjudVerb + " carry-plan"},
		{ga, "--read-roots", AdjudVerb + " read-roots"},
		{ga, "--merge", AdjudVerb + " merge"},
		{ga, "--check-part", AdjudVerb + " check-part"},
		{ga, "--coverage", AdjudVerb + " coverage"},
		{ga, "--series", AdjudVerb + " series"},
	}
}

// replacedNoCommand is every form with no command: the old file's short name, the form, the note.
func replacedNoCommand() [][3]string {
	const he = "handoff-evidence"
	return [][3]string{
		{"h2-attestation", "--digest", "no command; " + AttestVerb + " prints the digest in its line"},
		{he, "--render-dar --check", "no command; " + HandoffEvidenceVerb + " judges the block"},
		{"spawn-ledger", "--remediated-keys", "Go function SpawnRemediated; no command"},
		{"suppression-lifetime", "--in-force", "Go function SuppressInForce; no command"},
		{"suppression-lifetime", "--waivers", "Go function SuppressWaivers; no command"},
		{"suppression-lifetime", "--baseline", "not built; nothing called it"},
		{"gate_adjudication", "", "library; no command"},
	}
}

func init() {
	for _, r := range replacedVerbs() {
		base.AddReplaced(base.Replacement{Old: replacedOld(r[0]), Form: r[1], Verb: "ai-dlc " + r[2]})
	}
	for _, r := range replacedNoCommand() {
		base.AddReplaced(base.Replacement{Old: replacedOld(r[0]), Form: r[1], Note: r[2]})
	}
}
