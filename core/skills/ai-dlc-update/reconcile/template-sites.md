# Template reconcile manifest — SHARED, read-only data

The rulebook reconcile (setup-sites.md + preclassify's default mode) covers
`core/` only. But three generated files live OUTSIDE `core/` — they are
produced from `templates/*.template` at install time and then filled with
consumer-specific config by `ai-dlc-setup`. Upstream edits to the template
boilerplate (a removed section, a reworded rule, a new bullet) never reach a
consumer through the `core/` reconcile, because the consumer's live copy is
not a `core/` file. This manifest is what lets `ai-dlc-update` reconcile them
too — sync the upstream boilerplate delta while preserving the consumer's
filled-in config.

Self-contained like the rest of this skill: read only this file + git + the
consumer tree. Never read the pipeline rulebook.

## Two kinds of generated file

Templates split by how their consumer values are carried:

1. **Token-filled prose** — `CLAUDE.md`, `docs/coding-conventions.md`,
   `QUICKSTART.md`. The template ships `{token}` placeholders (e.g.
   `{deploy_command}`, `{project_operations_protocol}`), each preceded in the
   template by a self-describing HTML marker comment
   (`<!-- {token}: <instructions> -->`). `ai-dlc-setup` replaces each token
   (and usually drops the marker) with real consumer content. Reconciled via
   the **marker-anchored mask/reinject transform** below.

2. **Structured config** — `settings.json`. No tokens; assembled by a jq
   merge at install. Reconciled via the **jq strip/merge** path (not
   mask/reinject) — see "settings.json reconcile" below.

## Template manifest

```yaml
template_manifest:
  # token-filled prose (marker-anchored mask/reinject)
  - template: templates/CLAUDE.md.template
    consumer: CLAUDE.md
    kind: token-prose
  - template: templates/coding-conventions.md.template
    consumer: docs/coding-conventions.md
    kind: token-prose
  - template: templates/QUICKSTART.md.template
    consumer: QUICKSTART.md
    kind: token-prose
  # structured config (jq strip/merge)
  - template: templates/settings.json.template
    consumer: .claude/settings.json
    kind: json-merge
```

## Marker-anchored mask/reinject (token-prose files)

The template is self-documenting: every consumer-fill region is introduced by
a `<!-- {token}: … -->` marker in the template, and the token itself
(`{token}`) marks the exact substitution point. Use the TEMPLATE (base and
theirs) as the map of where consumer content lives; use the consumer file as
the source of the live values.

Per token-prose file, the reconcile is a three-way merge:

- **base-template** = `templates/<file>.template` at the stamp's rulebook
  `commit`.
- **theirs-template** = same path at the target ref.
- **ours** = the consumer's live generated file.

Procedure:

1. **Map the fill regions.** In base-template, each `{token}` (and its
   preceding `<!-- {token}: … -->` marker) delimits a consumer-fill region:
   the region is the token line itself for an inline token
   (`- Deploy command: \`{deploy_command}\``) or the span from the token to
   the next heading for a block token (`{project_operations_protocol}`). The
   fixed prose BETWEEN fill regions is upstream boilerplate.
2. **Extract ours.** For each fill region, capture the consumer's live content
   at the corresponding position in `ours` (the text that replaced the token /
   filled the block). This is the value to preserve.
3. **Compute the boilerplate delta.** Diff base-template → theirs-template
   restricted to the fixed (non-fill) prose. This is the upstream change the
   pull brings in — a removed section (e.g. the decommissioned Context-Mode
   Usage block), a reworded rule, a new boilerplate line.
4. **Rebuild.** Produce the new consumer file = theirs-template's boilerplate
   with each fill region reinjected from the values captured in step 2.
5. **Anchor-drift STOP.** If a token/marker present in base-template cannot be
   located in `ours` (the consumer restructured that region, or setup filled
   it in a shape the marker no longer describes), STOP and flag that file for
   operator adjudication. Never best-effort-place a preserved value — a
   misplaced deploy command or ownership path is worse than a stalled run.
   Same posture as setup-sites.md anchor-drift.

**Boilerplate-only shortcut.** If the base→theirs template delta touches ONLY
fixed prose (no fill region added, removed, or moved), the reconcile is a
clean boilerplate patch — apply the delta to `ours` between its existing fill
regions, no full rebuild needed. The decommission of the Context-Mode Usage
section is exactly this shape: a boilerplate block removed, every token
region untouched.

`apply.sh` and `--finish` verify that the transform was done from a record, not from the
file's content. The ordinary run hands each `TEMPLATE-PROSE-MERGE` file back as a
`WORKLIST template-prose-merge` row and records its blob and mode in `.claude/.ai-dlc-applying`
on a `template:` line; `--finish` withholds the stamp while the file still matches that record.
Nothing compares the file to the template, because a correctly merged file keeps consumer
edits. If leaving the file unchanged is the disposition, delete that file's own `template:` line
and re-run `--finish`.

## settings.json reconcile (json-merge)

`settings.json` has no tokens. **Do not hand-write the jq.** Run the script —
it is the contract, and prose that an agent retypes as jq drifts:

```bash
# full run, after the first pull.sh apply (dry-run invocation: report only): what would change, and must the operator be asked?
.claude/skills/ai-dlc-update/reconcile/settings-merge.sh \
  --consumer .claude/settings.json \
  --template <theirs>/templates/settings.json.template \
  --prior-template <base>/templates/settings.json.template \
  --check

# step 7 (apply): the same call without --check
.claude/skills/ai-dlc-update/reconcile/settings-merge.sh \
  --consumer .claude/settings.json \
  --template <theirs>/templates/settings.json.template \
  --prior-template <base>/templates/settings.json.template
```

`--check` prints `model_window_needed=yes|no` plus the exact `ask:` lines to put
in the report, and writes nothing. Apply takes no operator answer: the model
window declarations are the operator's own `env` entries, which the merge
preserves. The script refuses to write when the consumer's settings.json is
invalid JSON or when the merge would produce invalid JSON, leaving the file
untouched.

What the script guarantees (the same contract `scripts/install.sh` applies, so
a consumer that reconciles and a consumer that reinstalls converge):

- **hooks:** strip any block whose inner command matches
  `/\.claude/hooks/ai-dlc-[^/]+\.sh` (the `strip_ai_dlc` predicate), then
  append the template's hook blocks. Because the strip/re-append is
  wholesale over all `ai-dlc-*` hooks, the current template's hook set —
  including the `ai-dlc-protect.sh` PreToolUse matcher and the
  `PreCompact` / `PostCompact` / `SessionStart` compaction
  hooks — lands verbatim; a consumer that carried an older
  or absent block converges to the template's. The event-key set is a union of
  the consumer's and the template's, so a new event key needs no migration.
  **`strip_ai_dlc` is per-block, never per-event, and this now matters.**
  `SessionStart` is the first event key ai-dlc shares with tools outside it
  (context-mode, for one, registers its own `SessionStart` hooks). Stripping the
  whole event would silently delete a consumer's own hooks; stripping the
  matching blocks leaves them in place beside ai-dlc's.
- **enabledPlugins:** additive-only, with one retirement. install.sh's merge is
  `$t + $u` (user wins); the reconcile follows the same rule — overlay the
  template's plugin keys onto the consumer and never drop a plugin the template
  no longer carries. `enabledPlugins` is consumer-owned state. The template no
  longer carries `context-mode@context-mode`: context-mode is a user-level
  install and a project only enables or disables it. `settings-merge.sh`
  retires the consumer's `context-mode@context-mode` entry when its value is
  exactly `true`, because a project-level `true` makes Claude Code install the
  plugin once per project. A `false` is the consumer's deliberate opt-out and
  is never touched, nor is any other plugin entry; an `enabledPlugins` the
  retirement empties is dropped, and a consumer without the key gains none.
  The retirement runs only when the merge's template wires hooks, so
  uninstall itself never retires the enable (its merge uses an empty
  template). `--check` prints one `enabledPlugins:` line when it
  will fire; every user of the project then needs
  `claude plugin install context-mode@context-mode --scope user` once. Apart
  from that entry the consumer's `enabledPlugins` is preserved in full, like
  permissions/env/mcpServers, and disabling any other plugin is the consumer's
  decision, never the reconcile's. `apply.sh` asks for the merge on every pull
  where merging the template into a copy of the consumer file changes the copy,
  as a `WORKLIST template-json-merge` row, whether or not the pulled range
  changed the template; this retirement and every other fill reach the file
  that way.
- **permissions / env / mcpServers / other user keys:** preserved untouched.

### `env.AI_DLC_MODEL_<FAMILY>_WINDOW` — consumer-owned, surfaced by `--check`, never written

The `ai-dlc-context-sensor.sh` hook reads one window per model family —
`AI_DLC_MODEL_FABLE_WINDOW`, `AI_DLC_MODEL_OPUS_WINDOW`,
`AI_DLC_MODEL_SONNET_WINDOW`, `AI_DLC_MODEL_HAIKU_WINDOW`,
`AI_DLC_MODEL_OTHER_WINDOW` — from the settings `env` block, which Claude
Code propagates into hook subprocesses. It classifies the lead model by family
from the transcript's model id and takes that family's declared window as the
ceiling. The sensor cannot infer the window from the transcript: Claude Code
records `claude-opus-4-8` for both the 200K and the 1M variant, and no window
size appears anywhere in it. A family with no declaration is assumed at
200,000 tokens, the direction that fires early rather than the one that puts
red past compaction.

**The reconcile never writes these keys** — they are consumer-owned, like the
rest of `env`, and the values are the consumer's own facts about their models.
`settings-merge.sh --check` reports `model_window_needed=yes` when **no**
family is declared AND the template being applied wires
`ai-dlc-context-sensor.sh`, and prints an `ask:` block naming the vars.

When `--check` says yes, put the `ask:` lines in the step-7 decisions rows
verbatim; do not improvise them. The operator adds the declarations to `env`
themselves; there is nothing to pass at step 7. Leaving them unset is safe but
noisy on a large-window model, and the `imminent` band stays off until a
window is declared.

## Ownership

`ai-dlc-update` owns this file (lives under its own `reconcile/`). Keep the
`template_manifest` in sync with `scripts/install.sh` whenever a template is
added, renamed, or removed, and with `ai-dlc-setup`'s token set whenever a new
`{token}` is introduced.
