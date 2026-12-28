package update

import "ai-dlc/internal/base"

// The rows of unit X1: what no other unit's card replaces. Most of it ran or served the old shell tests, which are
// deleted; the Python programs' own library and tests stay with the shell engine for as long as that stays.

func init() {
	const (
		scripts, core, py = "scripts/", "core/scripts/", "core/scripts/ai_dlc/"
		sh, js, txt       = ".sh", ".js", ".txt"
	)
	note := func(text, dir, end string, names ...string) {
		for _, n := range names {
			base.AddReplaced(base.Replacement{Old: dir + n + end, Note: text})
		}
	}

	const oldTests = "not built: it served the old shell tests, which are deleted; the tests are Go tests"
	note(oldTests, core, sh, "derive-fixture-readsets", "hermetic-run", "pool-run", "slot-pool")
	note(oldTests, scripts, sh, "census-consumer-layout", "census-hermetic-coverage", "check-no-provisional-invocations",
		"check-sp-o-here-string-reader", "collect-counted-stores", "deny-direct-fixture-run", "invalidation-guard", "predict-push-set",
		"pregate-self-check", "seed-triage", "seed-verdict-store", "suite-content-key", "validate-fixture-git-env",
		"validate-fixture-hygiene", "validate-fixture-inprocess", "validate-fixture-invocations", "validate-verdict-identity")
	note(oldTests, scripts, txt, "bl868-wait-allowlist", "env-scrub-allowlist", "fixture-copystart-allowlist",
		"fixture-inprocess-allowlist", "inert-receipt-allowlist", "pool-span-allowlist", "presuite-metadata-allowlist")
	note(oldTests, "", "", ".ai-dlc-fixture-readsets.tsv", "docs/inputs-decl-whole-rows.tsv", "fixture-contract-allowlist"+txt,
		"fork-budget"+txt, "world-adoption-allowlist"+txt)

	note("not built: it held shell files to what this machine's tools can do; the programs are Go", scripts, sh, "validate-shell-portability")
	note("not built: it checked one closed entry of this repository's backlog", scripts, ".py", "verify-backlog-bl056")
	note("not built: it counted what a shell script starts", scripts, sh, "fork-profile")
	note("not built: a tool of this repository's own maintainers", scripts, js, "ab-lead-model", "audit-machinery-efficacy")

	note("not built: it said what one check of a push reads, so that the check could be left out", scripts+"presuite/", "/inputs.decl",
		"backlog-depth-docs-backlog-md-stays-a-queue-not-a-log",
		"invariant-index-derived-from-the-map-s-arm-headers",
		"no-dead-doc-refs-core-cites-no-unshipped-dev-repo-doc",
		"path-mapping-derived-from-map-consumer",
		"plan-shape-docs-plans-is-resumable-by-a-session-that-never-saw-this-one",
		"post-compact-digest-derived-from-skill-md-past-the-re-attach-cut",
		"re-attach-budget-skill-md-resident-region",
		"rule-file-audit-origin-tags-dates-dangling-pointers",
		"shell-syntax-every-shipped-script-and-hook",
		"taught-schema-read-schema-provenance-examples-derive-from-schemas",
		"verdict-store-identity-a-code-change-in-the-readset-spans-needs-a-vs-identity-pi",
		"vocabulary-index-derived-from-the-markers-and-the-schemas",
		"write-format-steering-every-shared-append-only-artifact-declares-its-entry-forma")

	note("data; no command: inside ai-dlc gate, which holds the checks of each gate", "core/skills/ai-dlc/gates/", ".arms",
		"bug-investigation", "implementation-g3", "planning", "retro", "sprint-review", "story")

	base.AddReplaced(base.Replacement{Old: py + "audit_layer_debt.py", Verb: "ai-dlc check layer-debt"})
	note("library; no command: nothing starts Python", core, sh, "py-exec")
	note("library; no command: it served the Python programs", py, ".py", "__init__", "__main__", "deps", "finding", "history", "root", "runner", "tree")
	note("not built: now Go tests", py+"tests/", ".py", "__init__", "contracts", "repo", "test_audit_layer_debt", "test_deps",
		"test_history", "test_main", "test_root", "test_runner", "test_tree")
}
