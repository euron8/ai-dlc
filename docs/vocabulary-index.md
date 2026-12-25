# Vocabulary index

GENERATED FILE — do not edit by hand. Rendered by `scripts/render-vocabulary-index.sh` and
byte-compared at pre-push, so a controlled vocabulary cannot gain or lose a member without
this file moving with it.

Every row's members are read from the file that OWNS them at render time. This is a derived
view, not a second declaration: to change a vocabulary, change its owner and re-run the
renderer. The invariant named in each row is what holds the owner and its readers to one
set — this file reads the owner only, and where the two ever disagree the invariant is
right.

## Cross-file vocabularies

Each of these is one set spread across an owner and one or more readers, and each has an
invariant because the set kept getting restated from memory somewhere else.

| Vocabulary | Members | Owner | Bound by | Emitters | Readers |
|---|---|---|---|---|---|
| ADJUDICATED clause codes | `EXTENSION-ANCHOR-DRIFT` `EXTENSION-HOOK-DRIFT` `EXTENSION-RETIRE-CANDIDATE` `OVERRIDE-SUPERSEDED` | `core/skills/ai-dlc/layer-contract.yaml` | I58 | — | `core/skills/ai-dlc-update/reconcile/layer-drift.sh` |
| push-candidate ledger statuses | `CLOSE-CANDIDATE` `ENTRY-SWALLOWED` `HAND-REVIEW` `INPUT-UNRESOLVED` `NAMED-UPSTREAM` `NAMED-UPSTREAM-AMBIGUOUS` `NAMED-UPSTREAM-CITED-ONLY` `NAMED-UPSTREAM-DOCS-ONLY` `NAMED-UPSTREAM-OFF-SUBJECT` `NAMED-UPSTREAM-SIBLING-ATTRIBUTED` `NEEDS-REVIEW` `RECEIPTS-UNDECIDED` `STILL-LIVE` | `core/skills/ai-dlc-update/reconcile/ledger-reverify.sh` | I39 | — | `core/skills/ai-dlc-update/SKILL.md`, `core/skills/ai-dlc-update/reconcile/ledger-statuses.md`, `core/skills/ai-dlc-update/reconcile/ledger-close.md`, `core/skills/ai-dlc-update/reconcile/emit-report.sh` |
| layer extension kinds | `check` `qualifier` `role` `step-domain` | `core/scripts/validate-layer-entries.sh` | I46 | — | `core/skills/ai-dlc/extensions/README.md` |
| pre-push shell-syntax globs | `.githooks/*` `core/hooks/*.sh` `core/scripts/*.sh` `core/skills/ai-dlc-update/reconcile/*.sh` `scripts/*.sh` | `.githooks/pre-push` | I30 | — | `core/git-hooks/pre-push` |
| PR classes | — consumer-owned | (consumer-owned) the taxonomy lives in THEIRS's own contract, which ai-dlc-update reads through git show rather than carrying a copy; no member of it exists in this tree to render | I70 | — | — |
| PR-class taxonomy grammar keys | `added` `capture` `class` `paths` `validator` | `core/scripts/validate-cycle-commits.sh` | I72 | — | `core/skills/ai-dlc/templates/pr-classes.md` |
| validation intensities | `carry-over-single` `full` `lightweight` `standard` | `core/skills/ai-dlc/SKILL.md` | I80 | — | `core/skills/ai-dlc/steps/route-fresh-start.md`, `core/skills/ai-dlc/steps/gate-validation.md`, `core/skills/ai-dlc/steps/stories-test-strategy.md`, `core/skills/ai-dlc/rule-bodies/rule-8.md` |
| empty-subject verdict token | `EXAMINED NOTHING` | `core/skills/ai-dlc/enforcement-map.yaml` | I93 | `core/scripts/validate-stub-audit.sh`, `core/scripts/sprint-integration-check.sh`, `core/scripts/validate-locked-anchor.sh`, `core/scripts/validate-ci-gates.sh`, `core/scripts/validate-artifact-paths.sh`, `core/scripts/validate-escalation-resolution.sh`, `core/scripts/validate-escalation-status-vocabulary.sh`, `core/scripts/validate-suppression-lifetime.sh`, `core/scripts/gate_adjudication.py`, `core/scripts/gate_run.py`, `core/scripts/validate-request-coverage.sh`, `core/scripts/audit-upstream-routing.sh`, `core/scripts/ai_dlc/audit_layer_debt.py`, `core/scripts/validate-ac-falsifiability.sh`, `core/scripts/validate-bmad-invocations.sh`, `core/scripts/validate-spec-join.sh`, `core/scripts/validate-snapshot-conservation.sh`, `core/scripts/validate-trunk-audit-gate.sh`, `core/scripts/core-paths.sh`, `core/scripts/sprint-status.sh`, `core/scripts/validate-audit-anchors.sh`, `core/scripts/validate-cycle-commits.sh`, `core/scripts/validate-fixture-drivability.sh`, `core/scripts/validate-hook-registration.sh`, `core/scripts/validate-scope-confirmation.sh`, `core/scripts/validate-spawn-ledger.sh`, `core/scripts/validate-write-format-steering.sh`, `core/scripts/timed-decision.sh`, `core/scripts/derive-fixture-readsets.sh`, `scripts/validate-backlog-receipts.sh` | `core/skills/ai-dlc/steps/gate-validation.md`, `core/skills/ai-dlc/steps/retro.md` |
| In-Flight Teammates row statuses | `delivered-reachable` `in-flight` `stopped` | `core/scripts/validate-artifact-budget.sh` | I110 | — | `core/skills/ai-dlc/steps/route.md`, `core/skills/ai-dlc/steps/route-fresh-start.md`, `core/skills/ai-dlc/steps/gate-validation.md`, `core/skills/ai-dlc/steps/_gate-procedures.md`, `core/skills/ai-dlc/steps/implementation.md`, `core/skills/ai-dlc/steps/handoff.md`, `core/skills/ai-dlc/SKILL.md`, `core/hooks/ai-dlc-continue.sh`, `core/hooks/ai-dlc-recover.sh`, `core/scripts/snapshot-update.sh` |
| reasoning effort levels | `high` `low` `max` `medium` `xhigh` | `core/hooks/ai-dlc-dispatch-guard.sh` | I111 | — | `scripts/validate-enforcement-map.sh`, `core/scripts/render-agent-definitions.sh` |
| code-review verdicts | `APPROVED` `BLOCKED` `NEEDS_REWORK` | `core/team-roles/code-reviewer.md` | I112 | — | `core/skills/ai-dlc/steps/gate-validation.md` |
| QA verdicts | `NEEDS_REWORK` `PASS` | `core/team-roles/qa.md` | I112 | — | `core/skills/ai-dlc/steps/gate-validation.md` |
| steering-budget --cite verdicts | `MATCH` `NOMATCH` `NOMATCH-ACTED-EARLY` `NOMATCH-EARLY` `NOMATCH-ENTRY` `NOMATCH-NO-HEADING` `NOMATCH-NO-RECOMMENDATION` `NOMATCH-NO-RECORDS` `NOMATCH-OPERATOR-SPOKE` `NOMATCH-SHORT` `NOMATCH-TRANSCRIPT-PRUNED` `NOMATCH-UNBOUND` `NOMATCH-UNPARSEABLE-AT` | `core/scripts/validate-steering-budget.sh` | I117 | — | `core/scripts/validate-adversarial-convergence.sh` |
| shardable roles | `adversary` `analyst` `code-reviewer` `code-reviewer-escalated` `gate-adjudicator` `qa` `remediator` | `core/scripts/validate-spawn-ledger.sh` | I125 | — | `core/hooks/ai-dlc-dispatch-guard.sh` |
| finding classes | `BOOKKEEPING` `CODE` `EVIDENCE` `TEST` | `core/team-roles/code-reviewer.md` | I129 | — | `core/scripts/merge-review-shards.sh`, `core/scripts/partition-review-diff.sh`, `core/team-roles/qa.md` |

## Schema enums

Every `enum` declared in `core/schemas/*.json`. Total by construction — the walker descends
each whole document, so a schema cannot gain a vocabulary this table does not show.

| Schema | Field | Members |
|---|---|---|
| `audit-anchors.json` | `close_reason` | `reset` `abandoned` |
| `gate-adjudication-verdict.json` | `verdict` | `PASS` `FAIL` `FAIL_WAIVED` |
| `layer-adjudication-register.json` | `verdict` | `still-additive` `contradicts-core` `retire` |
| `provenance-block.json` | `mode` | `solo` `subagent` |
| `provenance-block.json` | `verdict` | `EXIT_CONDITION_MET` `EXIT_CONDITION_NOT_MET` `DIVERGENT_HARD_BLOCK` |
| `write-format-steering.json` | `kind` | `schema` `generated-region` `prose` `code` |
