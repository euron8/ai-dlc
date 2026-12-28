---
name: codebase-inventory
description: Brownfield A — inventory existing codebase to identify what exists and what planning artifacts are missing
nextStepFile: ./discovery.md
---
<!-- STEP_LOADED_TOKEN: codebase-inventory -->

# Codebase Inventory (Brownfield A)

**Purpose:** You inherited a project mid-flight. Some code exists. Some
planning artifacts are missing. Inventory what exists before backfilling.

## EXECUTION SEQUENCE

**Step entry.** Before anything else in this step, run `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file codebase-inventory.md 'Pipeline Position'`, so a resume or a compaction names this step.

### 0. Exploration dispatch (Rule 24)

If `planning_offload: on` (default), do NOT run sections 1–3 inline.
Spawn an `analyst` subagent (Agent tool, bound to the analyst role file `.claude/team-roles/analyst.md` per SKILL.md Rule 19 — both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition) scoped to
sections 1–3 — it performs the codebase scan, artifact audit, and gap
analysis and writes the inventory + gap report to
`_bmad-output/planning-artifacts/brownfield-inventory.md`, returning
only `{artifact_path, summary, gaps}` (gaps travel in the `## Gaps` section of the artifact; the return may still carry them). Then resume at section 4 (Gate
Validation). If `planning_offload: off`, run all sections inline. Per
SKILL.md Rule 24 (Rule 28, "Split dispatch": surfaces axis; a single-surface scope stays one
analyst).

### 1. Codebase Scan

Walk through every directory and file in the project:
- Document the technology stack, frameworks, dependencies, project structure
- Identify all implemented features and their state (complete, partial,
  broken, stubbed)
- Map the existing architecture: components, services, data models, API
  contracts, integrations, configuration
- Identify all existing tests and their coverage scope

### 2. Artifact Audit

Check for existing planning artifacts:
- Product brief: `_bmad-output/planning-artifacts/product-brief.md`
- PRD: `_bmad-output/planning-artifacts/prd.md`
- Architecture: `docs/architecture.md` or `_bmad-output/planning-artifacts/architecture.md`
- Stories: `_bmad-output/planning-artifacts/s*/stories/`
- Test strategy: `_bmad-output/planning-artifacts/s*/test-strategy.md` — per
  sprint, like the stories above it. This audit asks *what exists*, so the
  cross-sprint `s*` is the right read here; a step needing THE CURRENT one
  composes `s<N>/` from `sprint_id` instead of searching.

For each existing artifact, note whether it appears current or stale
relative to the codebase.

### 3. Gap Analysis

Produce a gap report listing every BMAD artifact that is missing or
incomplete. Write the full inventory and gap report to:
`_bmad-output/planning-artifacts/brownfield-inventory.md`

### 4. Gate Validation

Run gate validation [planning] (`gate-validation.md`). Check 1 (validation cycle complete) is waived for this analysis step — there is no planning artifact to validate. All other applicable checks run normally, including Check 14 (snapshot update) and Check 15 (snapshot verification).

### 5. Proceed

**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/discovery.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)

The discovery step will use the inventory to ground brainstorming and
brief creation in what actually exists.
