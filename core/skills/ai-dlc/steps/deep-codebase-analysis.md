---
name: deep-codebase-analysis
description: Brownfield B / Analysis-only — comprehensive reverse-engineering of entire codebase
nextStepFile_build: ./discovery.md
nextStepFile_analysis_only: STOP
---
<!-- STEP_LOADED_TOKEN: deep-codebase-analysis -->

# Deep Codebase Analysis (Brownfield B / Analysis-Only)

**Purpose:** The codebase exists with little or no documentation. Produce
a comprehensive reverse-engineering analysis before planning new work.

## EXECUTION SEQUENCE

**Step entry.** Before anything else in this step, run `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file deep-codebase-analysis.md 'Pipeline Position'`, so a resume or a compaction names this step.

### 0. Exploration dispatch (Rule 24)

If `planning_offload: on` (default), do NOT run sections 1–5 inline.
Spawn an `analyst` subagent (Agent tool, bound to the analyst role file `.claude/team-roles/analyst.md` per SKILL.md Rule 19 — both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition) scoped to
sections 1–5 — it performs the full codebase exploration and writes
the complete analysis to
`_bmad-output/planning-artifacts/codebase-analysis.md`, returning only
`{artifact_path, summary, gaps}` (gaps travel in the `## Gaps` section of the artifact; the return may still carry them). Then resume at section 6 (Route). If
`planning_offload: off`, run all sections inline. Per SKILL.md Rule 24 (Rule 28, "Split
dispatch": surfaces axis; a single-surface scope stays one analyst).

### 1. Structure and Stack

Walk every directory and file in the project:
- Document the full project structure, technology stack, frameworks, build
  system, dependencies, and configuration
- Document all environment variables, feature flags, and configuration
  that affects runtime behavior

### 2. Architecture (AS-IS)

- Map every component, service, module, and their boundaries
- Document all data models, database schemas, and data flows
- Document all API contracts (internal and external), integration points,
  and third-party dependencies
- Document all authentication, authorization, and security mechanisms
- Identify architectural patterns in use and any deviations

### 3. Feature Inventory

- Enumerate every user-facing feature and its implementation status
  (complete, partial, broken, stubbed, dead code)
- For each feature, trace the full request path from entry point to data
  store and back

### 4. Quality and Debt

- Catalog all tests. Map coverage by component and feature
- Identify tech debt: deprecated patterns, TODO/FIXME/HACK comments,
  known issues, inconsistent patterns, dead code
- Identify performance concerns: N+1 queries, missing indexes, unbounded
  loops, missing caching, large payloads
- Identify security concerns: hardcoded secrets, missing input validation,
  exposed endpoints, dependency vulnerabilities

### 5. Write Analysis

Write the complete analysis to:
`_bmad-output/planning-artifacts/codebase-analysis.md`

The file MUST be a standalone reference — readable in full without
looking at the code.

### 6. Route

Check `pipeline_variant` from the router:

- If `analysis-only`: Present the analysis to the user. Announce
  "Analysis complete. No implementation pipeline was requested."
  `touch _bmad-output/pipeline-paused.flag` (Rule 3 -- the snapshot
  outlives the run, so without the flag the Stop hook blocks this
  terminal turn). **STOP.**
- If `brownfield-b`: Run gate validation [planning] (`gate-validation.md`), then
  **READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/discovery.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
