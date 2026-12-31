---
name: discovery
description: Brainstorm + product brief + validation cycle
nextStepFile: ./research-requirements.md
---
<!-- STEP_LOADED_TOKEN: discovery -->

# Discovery (Phase 1)

**Purpose:** CIS ideation and product brief creation with full validation
cycle. For feature/brownfield variants, this updates existing artifacts
rather than creating from scratch.

## EXECUTION SEQUENCE

**Step entry.** The first action of this step, before anything else: `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file discovery.md 'Pipeline Position'`, so a resume after a compaction names this step.

### 0. Exploration dispatch (Rule 24)

If `planning_offload: on` (default), do NOT run section 1 inline. Spawn
an `analyst` subagent (Agent tool, bound to the analyst role file `.claude/team-roles/analyst.md` per SKILL.md Rule 19 — both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition) scoped to section 1
— it reads the input artifacts and any codebase context the brief
needs and writes a context digest to
`_bmad-output/planning-artifacts/s<N>/discovery-context.md` (Rule 24
sprint stamp: `<N>` is `sprint_id` from the pipeline snapshot's Sprint
Context, resolved at `route-fresh-start.md` Step 6), returning only
`{artifact_path, summary, gaps}` (gaps travel in the `## Gaps` section of the artifact; the return may still carry them). Then resume at section 2.
**Join it with the bounded-join beat** (`_gate-procedures.md`, "Bounded-join beat"):
`scripts/ai-dlc/go/ai-dlc round wait <artifact_path>`, `run_in_background: true`. A
hand-rolled `until`/`sleep` wait is a Rule 29 Check A violation and gate Check 25 counts it.
**Brainstorm and brief AUTHORING stay inline in the lead** — they need
whole-document intent. **The Rule 8 validation cycle is not one thing:**
its REVIEW passes dispatch (adversary, Rule 20) and its REPAIR passes
dispatch (remediator, `_gate-procedures.md` "Adversarial repair
dispatch"). The lead keeps orchestration — dispatch, the join, and the
Rule 11/13 scope calls. If `planning_offload: off`, run all sections
inline. Per SKILL.md Rule 24.

### 1. Context Loading

Read existing artifacts if they exist:
- `_bmad-output/planning-artifacts/product-brief.md`
- `_bmad-output/planning-artifacts/codebase-analysis.md` (brownfield)
- `_bmad-output/planning-artifacts/brownfield-inventory.md` (brownfield-a)
- `_bmad-output/planning-artifacts/doc-reconciliation.md` (brownfield-c)
- Project memory files in user's memory directory

### 1a. Prior-Decision Search (settled-decision corpus)

For any sprint whose scope touches a named subsystem or component, the
lead MUST grep the SETTLED-decision corpus — resolved and settled prior
decisions, not only currently-open items — and cite the result as
discovery evidence:
- `docs/escalations/pending.md`, **including** entries carrying a
  `RESOLVED` or `DECIDED_AUTONOMOUSLY` terminal marker — a search
  filtered to only OPEN entries misses settled answers
- `docs/adr/` (Architecture Decision Records) and
  `docs/retro/s*/retro.md` for prior decisions on the same subsystem

If the project keeps no such files, the corpus is the
archived-escalation / ADR / retro corpus wherever it lives; the search
is still required and a zero-hit pass still shows its command.

The discovery output MUST cite the literal grep command(s) run, the hit
count, and a one-line disposition per hit (`superseded` /
`still binding` / `not relevant` / `deferred-unfiled`). A
subsystem-keyword grep returning zero hits is a valid pass ONLY if the
grep command itself is shown. A discovery that does not cite the
prior-decision search → discovery gate FAILS. Any prior decision
dispositioned `still binding` — a premise already refuted, a code path
already specified — MUST be carried into the requirements as an explicit
constraint. A hit dispositioned `deferred-unfiled` is a decision that
names work it defers, where no carry-over backlog item carries that
work: it MUST be filed as a carry-over backlog item in
`carry-over-backlog.md` before the gate passes, and the item is cited
beside the disposition.

**Minimum mechanism (Rule 26(c)).** Failure caught: a sprint silently
re-derives or overturns a settled decision because discovery searched
only open items and never checked the resolved/settled corpus. False-
positive cost: a keyword hit that turns out `superseded` or
`not relevant` costs one disposition line — cheap. Removal condition:
drop this gate once binding prior decisions are surfaced to discovery
automatically (e.g. an index that injects them into the brief), making
the manual grep redundant.

### 2. Option Check (Rule 13)

Scan the user's feature description and any referenced carry-over items
for multiple implementation options or scope levels (e.g., "A: X, B: Y,
C: Z"). If any item presents options:
- Evaluate options using project context, user preference history, and
  technical feasibility
- Select the best option and document as `DECIDED_AUTONOMOUSLY` in
  `docs/escalations/pending.md`
- If options represent fundamentally different features (not just
  implementation approaches), seek clarity from the user per Rule 11

### 3. Brainstorm

**Intensity gate.** If `validation_intensity == carry-over-single`:
skip this step. Carry-over items are already scoped. Proceed to
Step 4.

Invoke `/bmad-brainstorming` — structured CIS ideation:
- For **greenfield**: open ideation for the user's idea
- For **feature**: scoped ideation constrained by existing architecture
- For **brownfield**: ideation grounded in codebase analysis
- Every idea must be feasible within the existing system or explicitly
  flag what would need to change

### 4. Product Brief

- For **greenfield/brownfield-b**: invoke `/bmad-product-brief`
- For **feature/brownfield-a/c**: UPDATE the existing brief per Rule
  25(a) — integrate the new scope into the current-state sections and
  **move** superseded content and prior per-sprint narrative to
  `product-brief-history.md` (cut-and-paste, verbatim). Never drop
  content: the union of live and history must preserve everything prior.

### 4a. Extract Locked Requirements (Rule 13)

After the brief is created/updated, extract all user-specified requirements into a
`LOCKED_REQUIREMENTS` block and write it to **this sprint's slot**, never into the
brief:

```
_bmad-output/planning-artifacts/s<N>/locked-requirements.md
```

`<N>` is `sprint_id` (`scripts/ai-dlc/go/ai-dlc sprint id`). The file holds
this sprint's block and nothing else:

```markdown
<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->
<!-- Source: [user input | carry-over item #N | escalation spec path] -->
- [verbatim user-specified requirement 1]
- [verbatim user-specified requirement 2]
<!-- END LOCKED_REQUIREMENTS -->
```

**A BRIEF THAT ACCUMULATES ONE BLOCK PER SPRINT IS A DEFECT, NOT A
CONVENTION.** A durable artifact carries no sprint token by rule 3 of the artifact
path grammar, and that is what makes it durable — so a per-sprint block appended to
it is sprint-scoped content at a sprint-independent path. Measured on the reference
consumer: its live brief was 1030 lines, of which **564 (54%) were the in-force
LOCKED section** and only **182 (17%) were durable current-state**. Rule 13 makes
locked requirements cumulative and nothing retires them, so the accumulation could
only grow.

**The in-force set is the UNION over the sprint slots**, one file each, which is
what makes a single sprint's block readable on its own without a discriminator. A
block that carries one anyway is still parsed (`<!-- END S<N> LOCKED_REQUIREMENTS -->`),
because six sentinel spellings exist in the field.

**The brief keeps a POINTER, not a copy.** Leave any per-sprint block already in the
brief where it is — stories written before §4a wrote to the slot cite it as
`product-brief.md`, and `check locked-anchor` still resolves those citations
against it. In the brief's locked-requirements section, above any such block, write:

```markdown
## Locked requirements

Each sprint's `LOCKED_REQUIREMENTS` block lives in that sprint's slot,
`_bmad-output/planning-artifacts/s<N>/locked-requirements.md`. The in-force set is
the union across slots; no new block is copied here.
```

**Every block MUST be closed.** `check locked-anchor` (Check 3b) parses
blocks by their sentinels, and an opener it cannot pair extracts as nothing —
which, without the unpaired-opener guard, would reach the PASS line reporting `0 block(s), 0 claim(s) verified`,
so a fabricated requirement would pass a `hard_block` check on one word's difference
in a comment. Measured across one consumer: SEVEN sentinel spellings, three
story files with an opener and no closer at all. The parser now accepts every
spelling found in the field and FAILS on an unpaired opener; keep to one of the
two forms above so a reader does not have to.

Sources to extract from:
- The user's original input to `/ai-dlc`
- Any carry-over items referenced by the user
- Any escalation specs or feature docs referenced by the user
- Project memory entries about user preferences that constrain this feature

**Every operator attribution carries a quote and a locator** (`rule-bodies/rule-13.md`).
For a project-memory entry, its path is the locator. An attribution with no citable
message is struck here and never enters `LOCKED_REQUIREMENTS`.

Be exhaustive. Every concrete detail the user specified (placement, scope,
behavior, approach) is a locked requirement. Do not paraphrase — quote
verbatim or as close to verbatim as the source allows.

**Locked-anchor check, the last action of this section.** For each story file already present under `_bmad-output/planning-artifacts/s<N>/stories/`, run `scripts/ai-dlc/go/ai-dlc gate verdict check locked-anchor <story-file>` (the argument is the story file's path); the required result is exit 0; a story with no resolvable citation exits 1 with `EXAMINED NOTHING`. With no story file yet present, make no run here: Check 3b runs the same command at the story gate.

### 4b. Derive the Spec Kernel (dispatched)

Dispatch ONE `pm-escalated` subagent (an ordered authoring chain, Rule 28
"Split dispatch" serial exception 3), bound per Rule 19 (model, and the
role-contract line only when the dispatch does not select the role's rendered definition), to invoke `bmad-spec` **headless** with the product brief
and its `LOCKED_REQUIREMENTS` block as input and slug `<sprint-slug>` —
**no sprint token in the slug**, because `bmad-spec` composes its output
directory from it and the sprint belongs in the directory this step then
files it under, not in the name.

**The escalated route, not standard `pm`.** The kernel is the one artifact every
later step reads — the PRD cites its capabilities, the architecture spine takes
it as input, stories carry its IDs, and Checks 29/30/31 join against them — so a
defect authored here is ratified downstream, not caught. The EARS restatement is
the specific judgment at stake: converting a stated mechanism into the behavior
it was meant to produce requires knowing what the mechanism was supposed to
cause, and getting it wrong yields a requirement that passes every gate while
the code does nothing. Cost is one dispatch per sprint. Per Rule 19 the model
comes from the role's `aiDlcRoles` entry, so this is a route to `pm-escalated`,
never a call-site model override — the dispatch guard rebinds an override back
to the configured value.

**Dispatched, not inline.** Rule 28: spec production is not orchestration,
routing, or a gate decision, so the lead MUST NOT run it in its own
conversation. Rule 24's discovery row reads "authoring + validation stay
inline"; that clause bounds the ANALYST dispatch (the analyst reads, it does
not author) and does not exempt authoring from Rule 28 — which reassigned
work the lead formerly executed itself. The distinguishing fact here is that
`bmad-spec` is a self-contained transform whose result the lead consumes by
PATH: headless it returns file paths, so none of the kernel, the template,
the memlog exchanges, or the source material it distills enters lead
context. `pm` owns the write (`pm.md`: "Produce and maintain the product
brief and PRD via BMAD workflows"). `analyst` MUST NOT be used — it is
read-only and cannot write `SPEC.md` or `.memlog.md`.

**Output.** `_bmad-output/specs/s<N>/<slug>/` holding `SPEC.md`, an
append-only `.memlog.md`, and any companions. The lead reads the returned
paths, not the content.

**File the package under the sprint directory before anything downstream
cites it.** `bmad-spec` owns where it writes; this pipeline owns where the
artifact LIVES (Rule 30, and `artifact-path-grammar.md`). If the returned
paths are not already under `_bmad-output/specs/s<N>/<slug>/`, relocate the
whole package there in one move and cite the new paths from here on:

    mkdir -p _bmad-output/specs/s<N>
    mv <returned-package-dir> _bmad-output/specs/s<N>/<slug>

Relocate BEFORE the PRD step reads `SPEC.md` (`research-requirements.md`
§2) — a citation written against the pre-move path is a citation that stops
resolving the moment the package is filed.

**Every capability's `success` field MUST be in EARS form** as gate-validation
Check 29 clause 5 states it, per bullet and per capability; Check 29 re-grades
it in a fresh adjudicator. `intent` stays free prose.

**The author's last action is the shape lint.** After the package is filed
under `_bmad-output/specs/s<N>/<slug>/`, run
`scripts/ai-dlc/go/ai-dlc check spec-shape file _bmad-output/specs/s<N>/<slug>/SPEC.md`
and return only on exit 0. On any other exit, re-run `bmad-spec` with each
printed finding as input, recasting the bullet or moving it to Constraints,
then run the lint again on the re-derived file. Never hand-edit `SPEC.md`, and
never replace a bullet with a pointer to another bullet.

**The spec does not become an anchor target.** Story `full_text_source:`
citations point at `s<N>/locked-requirements.md`, which §4a made the byte-verbatim
source of record; the spec is derived from it, so citing the spec for full text
is the same category error as citing `prd.md`. `SPEC.md` in particular is never
a legal anchor — `bmad-spec` re-renders it from the memlog on every run, so an
anchor there passes against reworded text or reports a drift that never
happened. `check locked-anchor` already refuses a non-SoR target.

**Returns.** On `{"status": "complete", ...}` proceed. On
`{"status": "blocked", "error_code": "insufficient_intent" | "missing_slug"}`
escalate as a Rule 12 HARD_BLOCK with the `reason` quoted verbatim. The missing intent is the
operator's to supply, so `insufficient_intent` never goes on the timed route.

**Headless runs `express` mode, so gaps land as `open_questions[]` rather
than being walked with the operator.** That is the correct behavior — a
recorded gap beats an invented answer. But any `open_questions[]` entry that
bears on a `LOCKED_REQUIREMENTS` bullet is a Rule 11 ambiguity and MUST be
escalated as a Rule 12 HARD_BLOCK before the gate, not carried as a note.

### 5. Validation Cycle (Rule 8)

Run the validation cycle (`_gate-procedures.md`, "Validation cycle") on the
product brief — its passes use the **Adversarial review dispatch** and
**Adversarial repair dispatch** sub-routines. Parameters:
- **party-mode seats / subject:** PM, Architect, UX, CIS (seat word `discovery`) — walk every element of
  the brief.
- **source-fidelity check:** where features originate from carry-over items or
  user instructions with specific details, verify those details are preserved and
  flag any generalization.
- **adversarial focus:** none beyond the adversary's default contract.
- **`Seam D` label:** `discovery adversarial pass <N>`.
- **on convergence:** append a changelog summarizing improvements to
  `_bmad-output/planning-artifacts/s<N>/changelog-product-brief.md`
  (`_gate-procedures.md` — "Where a changelog is written"; NOT the brief itself),
  then proceed to gate validation.

### 6. Gate Validation and Proceed

Run auto-handoff evaluation at `Seam B` with the label
`discovery end-of-step pre-gate` (see `_gate-procedures.md`
\"Auto-handoff evaluation\"). If evaluation returns CONTINUE, run
gate validation [planning] (`gate-validation.md`), then:
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/research-requirements.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
