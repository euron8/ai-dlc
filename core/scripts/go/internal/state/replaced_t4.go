package state

import "ai-dlc/internal/base"

// The rows of unit T4: the nine programs whose work is the retro, architecture and deploy verbs, one row for
// each way a program was run.
func init() {
	const scripts, prog = "core/scripts/", "ai-dlc "
	for _, r := range []struct{ old, form, verb, note string }{
		{"retro-open", "", RetroOpenVerb, ""},
		{"retro-gate", "", RetroGateVerb, ""},
		{"retro-gate", "--nonce", "", "the gate records each arm"},
		{"retro-close", "merge", RetroMergeVerb, ""},
		{"retro-close", "land", RetroLandVerb, ""},
		{"retro-close", "archive-backlog", RetroArchiveBacklogVerb, ""},
		{"retro-close", "archive-escalations", RetroArchiveEscalationsVerb, ""},
		{"retro-close", "sprint-close", RetroSprintCloseVerb, ""},
		{"retro-close", "falsifiers", RetroFalsifiersVerb, ""},
		{"retro-close", "anchor", RetroAnchorVerb, ""},
		{"retro-close", "commit", RetroCommitVerb, ""},
		{"retro-close", "finish", RetroFinishVerb, ""},
		{"retro-close", "blocked", RetroBlockedVerb, ""},
		{"deploy-validate-run", "enter", DeployEnterVerb, ""},
		{"deploy-validate-run", "record-merge", DeployRecordMergeVerb, ""},
		{"deploy-validate-run", "freshness", DeployFreshnessVerb, ""},
		{"deploy-validate-run", "smoke", DeploySmokeVerb, ""},
		{"deploy-validate-run", "quiet", DeployQuietVerb, ""},
		{"deploy-validate-run", "literals", DeployLiteralsVerb, ""},
		{"deploy-validate-run", "pre-roll", DeployPreRollVerb, ""},
		{"deploy-validate-run", "pvc", DeployPvcVerb, ""},
		{"deploy-validate-run", "route", DeployRouteVerb, ""},
		// One mode word stood for two verbs, and a reader of these rows does not see the option behind the number: it is
		// given no verb rather than the weaker one.
		{"deploy-validate-run", "discharge", "", "run " + base.Command(DeployDischargeVerb, "<N>") + "; with --checkpoint, run " + base.Command(DeployDischargeCheckpointVerb, "<N>")},
		{"deploy-validate-run", "--checkpoint", DeployDischargeCheckpointVerb, ""},
		{"deploy-validate-run", "routed", "", "a function retro merge calls"},
		{"deploy-validate-run", "cluster", "", "a part of deploy pvc"},
		{"deploy-validate-run", "escalations", "", "a part of deploy pvc"},
		{"deploy-validate-run", "coverage", "", "a part of deploy pvc"},
		{"architecture-close", "", ArchCloseVerb, ""},
		{"gen-architecture-index", "", ArchIndexVerb, ""},
		{"gen-architecture-index", "--h3", "", "not built"},
		{"gen-architecture-index", "--stdout", "", "not built"},
		{"architecture-prenonce", "", ArchPrenonceVerb, ""},
		{"report-propagation-fanout", "", ArchFanoutVerb, ""},
		{"label-source-check", "", RetroLabelSourcesVerb, ""},
		{"label-source-check", "--entries", "", "a function retro falsifiers calls"},
		{"label-source-check", "--all", "", "not built"},
		{"label-source-check", "--backlog", "", "not built"},
		{"label-source-check", "--history-dir", "", "not built"},
		{"label-source-check", "--snapshot", "", "not built"},
		{"label-source-check", "-v", "", "not built"},
	} {
		verb := ""
		if r.verb != "" {
			verb = prog + r.verb
		}
		ending := ".sh"
		if r.old == "gen-architecture-index" {
			ending = ".js"
		}
		base.AddReplaced(base.Replacement{Old: scripts + r.old + ending, Form: r.form, Verb: verb, Note: r.note})
	}
}
