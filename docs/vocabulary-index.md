# Vocabulary index

GENERATED FILE — do not edit by hand. Rendered by `ai-dlc-release render vocabulary-index` and
byte-compared at pre-push, so a controlled vocabulary cannot gain or lose a member without
this file moving with it.

Every row's members are read from the OWNER at render time. This is a derived view, not a second
declaration: to change a vocabulary, change its owner and render this file again. The invariant
named in each row is what holds the owner and its readers to one set.

## Cross-file vocabularies

Each of these is one set spread across an owner and one or more readers.

| Vocabulary | Members | Owner | Bound by | Readers |
|---|---|---|---|---|
| validation intensities | `carry-over-single` `full` `lightweight` `standard` | `core/skills/ai-dlc/SKILL.md` | I80 | `core/skills/ai-dlc/steps/route-fresh-start.md`, `core/skills/ai-dlc/steps/gate-validation.md`, `core/skills/ai-dlc/steps/stories-test-strategy.md`, `core/skills/ai-dlc/rule-bodies/rule-8.md` |
| In-Flight Teammates row statuses | `delivered-reachable` `in-flight` `stopped` | `core/scripts/go/internal/record/snapshot_names.go` | I110 | `core/skills/ai-dlc/steps/route.md`, `core/skills/ai-dlc/steps/route-fresh-start.md`, `core/skills/ai-dlc/steps/gate-validation.md`, `core/skills/ai-dlc/steps/_gate-procedures.md`, `core/skills/ai-dlc/steps/implementation.md`, `core/skills/ai-dlc/steps/handoff.md`, `core/skills/ai-dlc/SKILL.md` |
| layer extension kinds | `check` `qualifier` `role` `step-domain` | `core/scripts/go/internal/checks/layer_text_decide.go` | I46 | `core/skills/ai-dlc/extensions/README.md` |
| PR-class taxonomy grammar keys | `added` `capture` `class` `paths` `validator` | `core/scripts/go/internal/checks/close_trunk_taxonomy_decide.go` | I72 | `core/skills/ai-dlc/templates/pr-classes.md` |
| reasoning effort levels | `high` `low` `max` `medium` `xhigh` | `core/scripts/go/internal/record/effort_levels.go` | I22 | `templates/settings.json.template` |
| code-review verdicts | `APPROVED` `BLOCKED` `NEEDS_REWORK` | `core/team-roles/code-reviewer.md` | I112 | `core/skills/ai-dlc/steps/gate-validation.md` |
| QA verdicts | `NEEDS_REWORK` `PASS` | `core/team-roles/qa.md` | I112 | `core/skills/ai-dlc/steps/gate-validation.md` |
| finding classes | `BOOKKEEPING` `CODE` `EVIDENCE` `TEST` | `core/team-roles/code-reviewer.md` | I129 | `core/team-roles/qa.md`, `core/scripts/go/internal/shard/part_diff_route_decide.go` |

## Schema enums

Every `enum` declared in `core/schemas/*.json`. Each document is walked whole, so a schema cannot
gain a vocabulary this table does not show.

| Schema | Field | Members |
|---|---|---|
| `audit-anchors.json` | `close_reason` | `reset` `abandoned` |
| `gate-adjudication-verdict.json` | `verdict` | `PASS` `FAIL` `FAIL_WAIVED` |
| `layer-adjudication-register.json` | `verdict` | `still-additive` `contradicts-core` `retire` |
| `provenance-block.json` | `mode` | `solo` `subagent` |
| `provenance-block.json` | `verdict` | `EXIT_CONDITION_MET` `EXIT_CONDITION_NOT_MET` `DIVERGENT_HARD_BLOCK` |
| `write-format-steering.json` | `kind` | `schema` `generated-region` `prose` `code` |
