---
name: requirements
description: Product brief update + spec kernel + PRD + validation cycle, merged (carry-over/feature only)
nextStepFile: ./architecture.md
---
<!-- STEP_LOADED_TOKEN: requirements -->

# Requirements (Phase 1-2)

**Purpose:** This step replaces `discovery.md` plus `research-requirements.md` for the
`carry-over` and `feature` pipeline variants. Those two variants restate an already-named
scope — the operator's request, or the carry-over item — and the decision the two-step form
existed to reach is reached early, so running a brainstorm, a separate brief-only validation
cycle, and a separate PRD-only validation cycle over the same restated scope is three passes
over one decision. Every other variant (`greenfield`, `brownfield-a`, `brownfield-b`,
`brownfield-c`) keeps the `discovery` → `research-requirements` two-step form unchanged; this
step is never loaded for them.

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step requirements.md#<value> 'Pipeline Position'` to the `scripts/ai-dlc/go/ai-dlc snapshot update` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `3` | 3. Locked Requirements | re-read the locked-requirements block this step has written so far and finish it |
| `4` | 4. Authoring Dispatch | join the authoring deliverable named in the snapshot's teammate rows; dispatch only an author that has no row |
| `5` | 5. Validation Cycle | read the newest pass file of the cycle's adversarial series in `offset`/`limit` chunks of at most 16 KB and continue at the next pass |
| `6` | 6. Gate Validation and Proceed | run the `Seam B` auto-handoff evaluation; on CONTINUE, on `feature` run gate validation [planning], and on `carry-over` run no gate here and read `architecture.md`, whose gate validates this step |

## EXECUTION SEQUENCE

Your first action in this step is `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file requirements.md 'Pipeline Position'`.

### 0. Exploration Dispatch (Rule 24)

If `planning_offload: on` (default), do NOT run section 1 inline. Spawn an `analyst` subagent
(Agent tool, bound to the analyst role file `.claude/team-roles/analyst.md` per SKILL.md
Rule 19 — both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition) scoped to section 1
— it reads the input artifacts and any codebase context the brief needs and writes a context
digest to `_bmad-output/planning-artifacts/s<N>/requirements-context.md` (Rule 24 sprint
stamp: `<N>` is `sprint_id` from the pipeline snapshot's Sprint Context, resolved at
`route-fresh-start.md` Step 6), returning only `{artifact_path, summary, gaps}` (gaps travel in the `## Gaps` section of the artifact; the return may still carry them). Then resume at
section 1.
**Join it with the bounded-join beat** (`_gate-procedures.md`, "Bounded-join beat"):
`scripts/ai-dlc/go/ai-dlc round wait <artifact_path>`, `run_in_background: true`. A
hand-rolled `until`/`sleep` wait is a Rule 29 Check A violation and gate Check 25 counts it.
**Brief, spec, and PRD AUTHORING stay inline in the lead** — they need whole-document intent.
**The Rule 8 validation cycle is not one thing:** its REVIEW passes dispatch (adversary,
Rule 20) and its REPAIR passes dispatch (remediator, `_gate-procedures.md` "Adversarial
repair dispatch"). The lead keeps orchestration — dispatch, the join, and the Rule 11/13
scope calls. If `planning_offload: off`, run all sections inline. Per SKILL.md Rule 24.

**Deferred findings (Check 24 arm J3).** Before section 1, list
`_bmad-output/planning-artifacts/s<N>/*-deferral-p*.md`. Every `- source:` key paired with
`- deferred-to: requirements` is restated in `s<N>/requirements-context.md` exactly as the record
spells it, as a requirement input this step answers. The analyst's brief names those records and
the analyst writes the keys. Only where this step dispatches no analyst (`planning_offload: off`)
does the lead write `s<N>/requirements-context.md` carrying them. Grammar: `_gate-procedures.md`,
"Every MAJOR the terminal MET pass leaves is closed on a record".

### 1. Context Loading and Prior-Decision Search

Read existing artifacts if they exist:
- `_bmad-output/planning-artifacts/product-brief.md`
- `_bmad-output/planning-artifacts/prd.md`
- The prior sprint's `_bmad-output/planning-artifacts/s<N-1>/locked-requirements.md`, if that
  slot exists
- Project memory files in the user's memory directory

**Prior-decision search (settled-decision corpus).** For any sprint whose scope touches a
named subsystem or component, the lead MUST grep the SETTLED-decision corpus — resolved and
settled prior decisions, not only currently-open items — and cite the result as evidence:
- `docs/escalations/pending.md`, **including** entries carrying a `RESOLVED` or
  `DECIDED_AUTONOMOUSLY` terminal marker — a search filtered to only OPEN entries misses
  settled answers
- `docs/adr/` (Architecture Decision Records) and `docs/retro/s*/retro.md` for prior decisions
  on the same subsystem

If the project keeps no such files, the corpus is the archived-escalation / ADR / retro corpus
wherever it lives; the search is still required and a zero-hit pass still shows its command.

Cite the literal grep command(s) run, the hit count, and a one-line disposition per hit
(`superseded` / `still binding` / `not relevant` / `deferred-unfiled`). A subsystem-keyword grep
returning zero hits is a valid pass ONLY if the grep command itself is shown. **A step that does
not cite the prior-decision search → gate FAILS.** Any prior decision dispositioned `still binding`
MUST be carried into the requirements as an explicit constraint. A hit dispositioned
`deferred-unfiled` is a decision that names work it defers, where no carry-over backlog item
carries that work: it MUST be filed as a carry-over backlog item in `carry-over-backlog.md` before
the gate passes, and the item is cited beside the disposition. Rationale and the minimum-mechanism
accounting: `discovery.md` §1a.

### 2. Option Check (Rule 13)

Scan the user's feature description and any referenced carry-over items for multiple
implementation options or scope levels (e.g., "A: X, B: Y, C: Z"). If any item presents
options:
- Evaluate options using project context, user preference history, and technical feasibility
- Select the best option and document as `DECIDED_AUTONOMOUSLY` in `docs/escalations/pending.md`
- If options represent fundamentally different features (not just implementation approaches),
  seek clarity from the user per Rule 11

### 3. Locked Requirements (lead-inline, Rule 13)

Write this BEFORE section 4 — the authoring dispatch consumes it. Extract all
user-specified requirements into a `LOCKED_REQUIREMENTS` block and write it to this sprint's
slot, never into the brief:

```
_bmad-output/planning-artifacts/s<N>/locked-requirements.md
```

`<N>` is `sprint_id` (`scripts/ai-dlc/go/ai-dlc sprint id`). The file holds this
sprint's block and nothing else:

```markdown
<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->
<!-- Source: [user input | carry-over item #N | escalation spec path] -->
- [verbatim user-specified requirement 1]
- [verbatim user-specified requirement 2]
- LR-S<N>-<m> (lead interpretation, of LR-S<N>-<k>): [a clause the lead added that no source states]
<!-- END LOCKED_REQUIREMENTS -->
```

**Every block MUST be closed** — `scripts/ai-dlc/go/ai-dlc check locked-anchor` (Check 3b) parses blocks by
their sentinels and an unpaired opener extracts as nothing. Keep to the sentinel pair above.

**The brief keeps a POINTER, not a copy.** Leave any per-sprint block already in the
brief where it is — stories written before §4a wrote to the slot cite it as
`product-brief.md`, and `scripts/ai-dlc/go/ai-dlc check locked-anchor` still resolves those citations
against it. In the brief's locked-requirements section, above any such block, write:

```markdown
## Locked requirements

Each sprint's `LOCKED_REQUIREMENTS` block lives in that sprint's slot,
`_bmad-output/planning-artifacts/s<N>/locked-requirements.md`. The in-force set is
the union across slots; no new block is copied here.
```

Sources to extract from: the user's original input to `/ai-dlc`, any carry-over items
referenced by the user, any escalation specs or feature docs referenced by the user, and
project memory entries about user preferences that constrain this feature. Be exhaustive.
Every concrete detail the user specified (placement, scope, behavior, approach) is a locked
requirement. Do not paraphrase — quote verbatim or as close to verbatim as the source allows.
Full rationale for this file's shape and the accumulation defect it fixes: `discovery.md` §4a.

**A clause the lead adds is its own labelled bullet.** A clause no source above states — an
inferred scope boundary, an owner split, a default the operator never gave — is its OWN bullet,
with its own next unused whole-number id and the label right after the id:
`- LR-S<N>-<m> (lead interpretation, of LR-S<N>-<k>): <clause>`, where `LR-S<N>-<k>` is the bullet it interprets.
The id is a whole number, never a letter or dotted suffix: `scripts/ai-dlc/go/ai-dlc check request-coverage` reads `LR-S<N>-9a` and `LR-S<N>-9.1` both as `LR-S<N>-9`, so a suffixed child folds into its parent.
NOT labelled: operator text; a gloss restating an operator answer that it cites by `file:line`; a cross-reference to an item, carry-over or disposition.
The cited operator answer is the record's fenced answer body only: words that appear only on its `- Question` line are the lead's own, and a clause carrying them is labelled.

**The position is fixed by the parsers.** `scripts/ai-dlc/go/ai-dlc check request-coverage` and `scripts/ai-dlc/go/ai-dlc check spec-join` count a bullet only when its id opens it,
so a label before the id (`- (lead interpretation) LR-S<N>-<m> ...`) silently drops the bullet from both.
Check 3b (`scripts/ai-dlc/go/ai-dlc check locked-anchor`) byte-matches each `full_text_source:` bullet against this slot, so the label reaches every story citing the bullet,
and that is how dev and QA learn the clause is the lead's, not the operator's.

**Minimum mechanism (Rule 26(c)).** Failure caught: a clause the lead wrote into a locked bullet was built to and tested as the operator's, and the operator disowned it.
False-positive cost: one extra bullet and id per lead-added clause; operator text is never labelled, so a block the lead added nothing to is unchanged.
Removal condition: retire when each locked bullet's author is recorded by a mechanism rather than by its text.

**Every lead-interpretation bullet is put to the operator before the gate.** Once the block is written, and before section 4,
write the text of the one timed decision each `(lead interpretation)` bullet gets below, never an `AskUserQuestion`: it opens `LR-S<N>-<m> (lead interpretation): ` and then the clause, and it has the options `Confirm LR-S<N>-<m>`, `Strike LR-S<N>-<m>` and `Reword LR-S<N>-<m>`.
Per Rule 11(a) the lead badges `Confirm LR-S<N>-<m>` `(Recommended)` when it believes the clause is the operator's intent; otherwise it badges whichever of `Strike LR-S<N>-<m>` and `Reword LR-S<N>-<m>` it recommends, and the operator decides.
The question cites the bullet's line in the LOCKED block by `path:line`, written at the end of the question text after the clause; the `LR-S<N>-<m> (lead interpretation): ` opening stays first and no other LR id is named.
The `answer-capture` check of the hook program records each answer in `_bmad-output/operator-answers-history.md`, the question on its unhashed `- Question` line and the answer in the hashed body; the lead writes no history file.
The question names no other LR id: a question naming two ids answers neither, and a question naming only the parent `LR-S<N>-<k>` answers nothing labelled.
This derives each bullet's state from the newest record whose question opens with its exact id and names no other:

```bash
awk -v id='LR-S<N>-<m>' 'BEGIN { q = "- Question (lead-authored, NOT covered by the hash): " id " (lead interpretation): "; v = "UNANSWERED" } f == 2 && $0 == "```" { c = b; sub(/ [(]Recommended[)]$/, "", c); v = (c == "Confirm " id) ? "CONFIRMED" : (c == "Strike " id || c == "Reword " id) ? "DESCOPE" : "UNDECIDED"; f = 0; next } f == 2 { b = b s $0; s = "\n"; next } /^## / { f = 0 } index($0, q) == 1 { t = $0 " "; gsub(id "[^0-9]", " ", t); if (t !~ /LR-S[0-9]+-[0-9]+/) { f = 1; next } } f == 1 && $0 == "```text" { f = 2; b = ""; s = ""; next } END { print v }' _bmad-output/operator-answers-history.md
```

`UNANSWERED` is a Rule 12 `HARD_BLOCK` before the requirements gate, through section 4(b)'s open-question channel. On `carry-over`, where this step runs no gate (section 6), the stopper is Check 2 (unresolved `HARD_BLOCK`s) at the carry-over architecture planning gate (`gate-validation.md`).
Every lead-interpretation `HARD_BLOCK` entry, whether filed paused on `UNANSWERED` or `UNDECIDED`, filed `RESOLVED` at the first ask, or resolved later, writes on its `Decision/Question:` line the bullet's id and label in the exact form `LR-S<N>-<m> (lead interpretation)`, then ` -- ` and what the entry records.
While the entry is paused on `UNANSWERED` or `UNDECIDED`, that is the decision asked: `**Decision/Question:** LR-S<N>-<m> (lead interpretation) -- awaiting operator: Confirm, Strike or Reword "<the clause>"`.
Once it is resolved, that is the disposition, `confirm` or `descope`, and the captured answer's `file:line`: `**Decision/Question:** LR-S<N>-<m> (lead interpretation) -- confirm, <answer file:line>` or `**Decision/Question:** LR-S<N>-<m> (lead interpretation) -- descope, <answer file:line>`.
When a timed decision released it, the disposition is followed by that decision instead of an answer: `-- confirm, timed DP-<s>-<n>` or `-- descope, timed DP-<s>-<n>`.
On resolution the lead rewrites that line in place, in the same edit that flips `**Status:**` to `RESOLVED` and writes the `Operator authorization:` line (`escalations.md`, "The citation is written in the SAME edit that sets the status"); the file's "append, do not overwrite" rule governs entries, not a field of one.
An absent `_bmad-output/operator-answers-history.md` makes the program print nothing and exit 2, and the lead reads that as `UNANSWERED`.
Only `CONFIRMED`, which a whole answer body of exactly `Confirm LR-S<N>-<m>` prints, with or without its ` (Recommended)` badge, keeps the bullet in force; `DESCOPE`, which a whole body of exactly `Strike LR-S<N>-<m>` or `Reword LR-S<N>-<m>` prints, badged the same way, takes the `descope` path.
`UNDECIDED`, which any other body prints (free text, or an option followed by more text), is treated as `UNANSWERED`: a paused Rule 12 `HARD_BLOCK`, the lead puts it as a new timed decision (below), and the free text is never filed as a disposition.
A reply typed to the decision is an answer: `scripts/ai-dlc/go/ai-dlc decision proceed` prints it (below).

**An unanswered bullet goes on the timed route.** When the program prints `UNANSWERED`, or exits 2 on an absent history file, file one timed decision per bullet (`escalations.md`, "Timed decisions"), each under its own heading in the message that ends the turn, with the badged option written whole as `Confirm LR-S<N>-<m>`, `Strike LR-S<N>-<m>` or `Reword LR-S<N>-<m>`.
Only the work built on that bullet waits. After the decision's `**Proceeds at:**` time run `scripts/ai-dlc/go/ai-dlc decision proceed DP-<s>-<n> --release Confirm LR-S<N>-<m>` (`Strike` or `Reword` when that option carried the badge).
Exit 0 releases the badged option: record it on the bullet's `HARD_BLOCK` entry with `**Timed decision:** DP-<s>-<n>` in place of the `Operator authorization:` line, then run the same command with `verify` for `proceed`, exit 0 required. Exit 1 whose first line opens `TIMED-ANSWERED` prints the operator's typed reply on the `BODY` lines under it: apply it as an answer to these three options and quote it. On any other answer the bullet stays unanswered.
A released timed decision is never written as an operator quote, an `operator answer` label or an `ANSWERED:` value. A bullet minted from one is labelled `(lead interpretation, timed DP-<s>-<n>)`; one it struck takes `<!-- NOT-IN-SCOPE: <id> — struck by timed decision DP-<s>-<n> -->` in the next sprint's block.
`UNDECIDED` goes on this route as a NEW decision under a new `DP-` id, its text quoting the operator's reply: the operator has spoken, so the old one releases nothing.

A bullet that read `UNANSWERED` and is answered later already has its `HARD_BLOCK` filed: on `CONFIRMED` the lead marks that entry `RESOLVED`, its `Operator authorization:` line quoting the captured answer body under that record's `## ` timestamp (`escalations.md`) and its `Decision/Question:` line in the form above, and the bullet stays in force; on `DESCOPE` the lead records it by the `descope` path below; either way the work it blocks resumes.

**The `descope` path.** The lead records the answer as the operator's `descope` disposition on that bullet's `HARD_BLOCK` entry, status `RESOLVED`, its `Operator authorization:` line quoting the captured answer body under that record's `## ` timestamp (`escalations.md`), and its `Decision/Question:` line in the form above.
When the operator's captured answer at a bullet's first ask is an exact `Strike` or `Reword` option, the bullet never read `UNANSWERED` and has no `HARD_BLOCK` yet: the lead files its Tier 1 `HARD_BLOCK` in `docs/escalations/pending.md` already `RESOLVED` with that disposition, and sets no pause flag, because the operator has already decided.
No requirement, story or acceptance criterion is authored from a bullet on that path, and at the checkpoint it is marked `descoped` (`deploy-validate.md` §5).
In the next sprint's block a struck bullet takes `<!-- NOT-IN-SCOPE: <id> — struck by the operator, <answer file:line> -->`, the disposition `scripts/ai-dlc/go/ai-dlc check request-coverage` and Check 33 already read, and a reworded one becomes a new labelled bullet there, put to the operator the same way.
No slot is edited, and no bullet is copied into a later slot.

**Minimum mechanism (Rule 26(c)).** Failure caught: one question about one clause of a locked bullet was read as ratifying the whole bullet, so a lead-written clause in it was built and tested as the operator's, and the operator disowned it.
The work built on the bullet waits for the answer or for the released timed decision: a question asked while the build proceeds is answered after the clause is already built.
False-positive cost: one operator stop per sprint that has a lead clause, one question per labelled bullet, all of them put together; a sprint with no labelled bullet asks nothing.
Removal condition: retire when a mechanism records each bullet's author and the operator's confirmation and the gate reads it, so no question text has to carry the id.

**Locked-anchor check, the last action of this section.** For each story file already present under `_bmad-output/planning-artifacts/s<N>/stories/`, run `scripts/ai-dlc/go/ai-dlc gate verdict check locked-anchor <story-file>` (the argument is the story file's path); the required result is exit 0; a story with no resolvable citation exits 1 with `EXAMINED NOTHING`. With no story file yet present, make no run here: Check 3b runs the same command at the story gate.

### 4. Authoring Dispatch

Dispatch ONE `pm-escalated` subagent, bound per Rule 19 (model, and the role-contract line only when the dispatch does not select the role's rendered definition), that
runs the following in order (an ordered authoring chain, Rule 28 "Split dispatch" serial
exception 3):

**(a) Update the product brief.** Per Rule 25(a) — integrate the new scope into the
current-state sections and **move** superseded content and prior per-sprint narrative to
`product-brief-history.md` (cut-and-paste, verbatim). Never drop content: the union of live
and history must preserve everything prior. The brief is not part of the validation subject
(section 5): no review or repair round reads it, so write it once, from the PRD's scope, and
leave it.

**(b) Run `bmad-spec` headless** with the product brief and its `LOCKED_REQUIREMENTS` block
(section 3) as input, and slug `<sprint-slug>` — **no sprint token in the slug**, because
`bmad-spec` composes its output directory from it. File the package under
`_bmad-output/specs/s<N>/<slug>/` — relocate with a plain `mv` if the returned paths are not
already there, BEFORE section 4(c) or the validation cycle reads `SPEC.md`. Full contract for
this dispatch — the escalated-route reason, the dispatched-not-inline reason, the relocation
mechanics, the returns handling, and why the spec is never a full-text anchor target — is
`discovery.md` §4b; carry it unchanged. In particular:
- Every capability's `success` field MUST be in EARS form as gate-validation Check 29 clause 5
  states it, per bullet and per capability.
- On `{"status": "complete", ...}` proceed. On `{"status": "blocked", "error_code":
  "insufficient_intent" | "missing_slug"}` escalate as a Rule 12 HARD_BLOCK with the `reason`
  quoted verbatim. The missing intent is the operator's to supply, so `insufficient_intent` never goes on the timed route.
- Headless runs `express` mode: gaps land as `open_questions[]`. Any entry that bears on a
  `LOCKED_REQUIREMENTS` bullet is a Rule 11 ambiguity and MUST be escalated as a Rule 12
  HARD_BLOCK before the gate, not carried as a note — unless it is resolved by the research
  sub-skills below, in which case it is not escalated.
- A section 3 `(lead interpretation)` bullet that is unanswered is escalated the same way, as a Rule 12 `HARD_BLOCK` before the gate; no research sub-skill resolves it, only the operator's captured answer or a released timed decision. On `carry-over` every `HARD_BLOCK` "before the gate" in this section is stopped by Check 2 at the carry-over architecture planning gate instead (section 3).

**Settle every cheaply checkable premise in this dispatch.** Before the first operator ask, each SPEC
`open_questions[]` entry and each assumption the SPEC or PRD records as "unconfirmed" or as a later step's
confirmation is settled here when one fetch, grep or read can settle it: run it, write the result into the
SPEC and PRD with its derivation, and record the entry as closed. Only an entry that no fetch, grep or read
can settle goes to the operator, and every such entry goes in the one ask this step opens with.

**Option reach is a cheaply checkable premise.** For each option a D-n entry offers, what it reaches in the tree,
the config, a chain or an API is settled by a read before the first ask and written into the entry's
`Option reach, derived:` field. A derived reach that opens a further choice goes into the SAME ask as its parent D-n,
never a later one.
**The dispatch's last action on `SPEC.md` is the shape lint.** After every write to the filed `SPEC.md` in
this dispatch, the premise settling above included, run
`scripts/ai-dlc/go/ai-dlc check spec-shape file _bmad-output/specs/s<N>/<slug>/SPEC.md` and return only on exit 0. On
any other exit, re-run `bmad-spec` with each printed finding as input, recasting the bullet or moving it to
Constraints, then run the lint again on the re-derived file. Never hand-edit `SPEC.md`, and never replace a
bullet with a pointer to another bullet.

**(c) Update the PRD.** Per Rule 25(a) — integrate the new scope's requirements into the
current-state sections and **move** superseded requirement versions and prior per-sprint scope
narrative to `prd-history.md` (cut-and-paste, verbatim). Never drop a requirement. Rule 13
locked requirements stay in the live PRD. Reference existing components by name where the new
work touches them. For requirements from carry-over items or user instructions: quote the
source requirement verbatim; preserve specific details; do not generalize.
**The sprint's PRD content MUST carry `###` subheadings** — every `##` section this sprint
adds to `prd.md` is divided into `###` subsections.
Section 5 shards the validation cycle by the subject partition, which splits a changed section
at its `###` headings; a changed section with none maps as ONE serial part, and one agent then
reviews and repairs the whole section alone.
Every functional requirement MUST cite the capability it realizes, in its own entry, alongside
the existing locked-requirement arrow:

```
- **FR-S<N>-1 (CAP-1) (← LR-S<N>-1) — <title>.** <body>
```

`bmad-prd` cannot add this citation (its template numbers requirements globally and carries no
`CAP-`/`LR-`/`SPEC.md` token) — add it in a second pass, resolving `CAP-<m>` from the spec
kernel. Gate-validation Check 30 FAILS on a capability no FR cites. Full FR-grammar rationale:
`research-requirements.md` §2. Then propagate the `LOCKED_REQUIREMENTS` block from
`s<N>/locked-requirements.md` into the PRD (as `research-requirements.md` §2a): if the PRD
adds new requirements derived from research, add those to the block only if they originated
from the user's input, never from research findings or agent analysis.

**Every operator decision the PRD lists is written in this form, every field filled**, before
the lead puts any of them to the operator (SKILL.md Rule 11(a)):

```
- **D-<n> (<LR-id>) — <plain-language title>.** Question: <the question, every check number, band, gap or requirement id glossed in plain words where it appears>.
  Prior answer searched: <the LOCKED_REQUIREMENTS block, operator-requests-history.md and operator-answers-history.md — what each held for this item, or none>.
  Not derivable because: <why no read of the tree, the config, a chain or an API gives this value>.
  Option reach, derived: <per option, what it reaches in the tree, the config, a chain or an API, with the read that derived it (rule-bodies/rule-11.md, Rule 11(a))>.
```

**An answered decision is marked on its heading.** Once the operator answers a D-n, its heading line carries
`ANSWERED: <the answer>`. A locked bullet minted from that answer names the decision in its label, right after its id:
`- LR-S<N>-<m> (D-<n> <subject>): operator answer ...`.
A D-n that a timed decision released carries `ANSWERED BY TIMER (DP-<s>-<n>): <the value>` instead, and a bullet minted
from it is labelled `(lead interpretation, timed DP-<s>-<n>)`, never `operator answer`.

A search that finds the value closes the item: apply it with its citation and list it under
the answered decisions. A value the tree, the config, a chain or an API gives is derived in this
dispatch and written into the PRD with its derivation, and the entry asks the operator to veto
that derivation rather than to supply the value.

**Write `architecture-impact.md`** at `_bmad-output/planning-artifacts/s<N>/architecture-impact.md`
— one line per FR:
```
- FR-S<N>-<k>: architecture_impact: none
- FR-S<N>-<k>: architecture_impact: <one line naming the component and the change>
```
The file is not part of the validation subject (section 5). The Architect seat in section 5 challenges
every line reading `none` by reading the file beside the FR, records the finding against that FR's part
of `prd.md`, and the part's remediator edits the line in the file with the FR.

**Research runs.** `/bmad-deep-recon type=domain`, `/bmad-deep-recon type=market` and
`/bmad-deep-recon type=technical`, each with `intent=run subagents=none research_output_path={planning_artifacts}/s<N>/research`, run inside this same
dispatch, and ONLY when a SPEC
`open_questions[]` entry bears on a `LOCKED_REQUIREMENTS` bullet, scoped to that question. Each
run's plan gate is auto-approved, never an operator question. Leave each run folder
deep-recon writes under `{planning_artifacts}/s<N>/research` in place, uncopied, and cite
its `research.md` path in the PRD's `Research Findings` section. An
entry research does not resolve is a Rule 11 ambiguity escalated as a Rule 12 HARD_BLOCK
before the gate (as (b) above). Otherwise, write a skip record into the PRD's `Research
Findings` section naming the `open_questions[]` state that justified the skip, matching:
```
^(- )?\*{0,2}Research skipped\*{0,2}:[[:space:]]+\S
```
Gate-validation Check 1c arm (b) accepts that record.

Returns paths only. The lead reads paths, not content.

### 5. Validation Cycle (Rule 8)

Run the validation cycle (`_gate-procedures.md`, "Validation cycle") — its passes use the
**Adversarial review dispatch** and **Adversarial repair dispatch** sub-routines — over the
spec kernel and the PRD as ONE subject. The product brief and `architecture-impact.md` are
outside it: no part, shard or repair covers them.
**The subject is sharded (Rule 28, "Split dispatch": subject axis), and every sub-pass is
sharded** — the party round, its repair, elicitation, its repair, every adversarial pass and
every repair. `_gate-procedures.md` carries the subject case at each of those sites. The lead
spawns every one of those rounds' members itself, as Rule 28 "Requirements and carry-over rounds are lead-dispatched." says.
- **The two subject files:** the spec kernel `_bmad-output/specs/s<N>/*/SPEC.md` (exactly one
  match; `scripts/ai-dlc/go/ai-dlc part subject map` refuses zero or two) and `_bmad-output/planning-artifacts/prd.md`.
- **The base:** `git merge-base <trunk> HEAD`, trunk from `AI_DLC_TRUNK` (default `main`).
  The diff runs from that base tree to the working tree. The party round's first map resolves
  it ONCE and records it in the subject manifest. Every later invocation reads the base from the
  manifest, and the gate reads it there too; nothing re-derives it, because a trunk that moves
  mid-cycle would change the part set under a running series. The lead may pass `--base`, and
  it is checked against the manifest (at the first map, against the derived merge-base): a
  different sha refuses, so `--base` asserts the base and never chooses it.
- **The partition:** `scripts/ai-dlc/go/ai-dlc part subject map <N> --base <base sha>` prints
  `<ordinal>\t<file>\t<first-line>\t<last-line>\t<heading>` per part. A file unchanged since the
  base gets no part; a changed file is mapped over its changed sections; the SPEC is one
  whole-file part. A subject with every file unchanged is refused, not mapped. A part key is
  `<file-stem> <heading>`, as in `shard: 4/7 prd ### Functional requirements`. A subject that
  maps to one part is `shard: none (serial-document)` (Rule 28 exception 4).
- **The SPEC is repaired through its own render path, never by a direct edit; whoever appends a
  decision renders it.** A finding whose fix lies in `SPEC.md` goes to that part's one remediator, which
  appends a `(decision)` entry to the spec's `.memlog.md`. Whoever appends a `(decision)` to the
  spec's `.memlog.md` re-derives `SPEC.md` and appends its Render line before its own `round mark` or
  `round mark --repair`: the SPEC part's shard, and any serial, lane, fan-in or single remediator whose
  block appended one. No render agent is dispatched; a lead that Writes `SPEC.md` whole itself and appends its own Render line has rendered. A serial, unsharded or single-remediator repair (including a repair after the MET stamp) has one remediator; the lead writes its brief with
  `scripts/ai-dlc/go/ai-dlc round brief single --sprint <N> --artifact <name> --pass <M>
  --deliverable <record> --findings <file> --subject <path>... --out-dir <dir>`, naming the `SPEC.md` among the
  subjects, and dispatches the prompt it prints (its `Brief: <path>` line and the lines above and below it); it never writes that brief by hand. The render is the amendment procedure's item 2
  path in `_gate-procedures.md`, "Divergence resolution dispatch". Invoking the `bmad-spec` Skill,
  or a Read of `.claude/skills/bmad-spec/SKILL.md`, loads its instructions and renders nothing, and no render script exists, so the render IS that
  dispatch re-deriving `SPEC.md` WHOLE from `.memlog.md` under those instructions, never by Edits
  to the affected lines; no bookkeeping script renders it. It then appends one
  `- (event) Render <pass>: re-derived from memlog through <last decision>` line to `.memlog.md`;
  a change applied with Edit is recorded as `- (event) Hand-edit <pass>`, never as Render. A
  `(decision)` entry after the last such Render line is a stale SPEC; a subject join prints
  `SPEC-RENDER: DEFERRED` for it, and `round join-sources` and `round join-escalations` refuse it. A `SPEC-RENDER: DEFERRED` that names "uncorrected Render line(s)" goes to the `repair-single` Correction path, never to a re-dispatch of the SPEC part.
  A Render is one whole-file write of `SPEC.md` with the Write tool, by the writer that appends the Render line, made after walking every `(decision)` since the last true Render against the whole file; reading `SPEC.md` is allowed, a Render line whose writer made no Write of `SPEC.md` is a Hand-edit, and a Bash write onto `SPEC.md` (redirect, `cp`, a script) is a Hand-edit.
  When a finding, or a `SPEC-RENDER: DEFERRED` line, names a Render line, whether or not a `(decision)` follows it, the remediator it reaches appends `- (event) Correction <pass>: line <n> "<false Render line>" was a Hand-edit` to `.memlog.md` (`<n>` is the memlog's whole-file line number, frontmatter included), walks every `(decision)` since the last true Render, Writes `SPEC.md` whole, and appends `- (event) Render <pass>-render: re-derived from memlog through <last decision>`, a pass label not already in `.memlog.md`.
  With no repair round open, the lead briefs that remediator as one `repair-single` with its own `--artifact` (as `requirements-render`), naming the `SPEC.md` among its subjects: no new round and no new dispatch kind. After it marks and before the next commit that takes the memlog, the lead runs `scripts/ai-dlc/go/ai-dlc round join-escalations --sprint <N> <its record>`; a refusal re-dispatches it once, as a NEW agent under its own `--artifact` (as `requirements-render-2`, never one ending in `-serial`), briefed with the refusal's text, after which the lead re-runs `scripts/ai-dlc/go/ai-dlc round join-escalations --sprint <N>` on the refused record and, in a call of its own, on the new one, and both must exit 0; a second refusal is a HARD_BLOCK naming the memlog line the refusal names.
- **Bookkeeping is a command, never a remediator pass.** After the section 4 dispatch returns and
  before the party seats, before the first adversarial pass, and after each serial tail, run
  `scripts/ai-dlc/go/ai-dlc requirements precheck <N>`: it lists stale `derived` fences,
  slot bullets missing or different in the PRD's `LOCKED_REQUIREMENTS` block, FRs with no or an
  unknown `(CAP-m)`, cites past a file's end, and quotes attached to an
  `operator-answers-history.md:<line>` cite that the entry holding that line does not carry, and quotes the slot attributes to an operator answer that neither hook-written history carries, and D-n headings with no `ANSWERED:` whose `D-<n>` an `- LR-S<N>-<m>` bullet's label names. Two
  commands close two classes: `scripts/ai-dlc/go/ai-dlc requirements rederive <file>...` rewrites stale fence outputs (`PRECHECK FENCE`)
  and `scripts/ai-dlc/go/ai-dlc requirements mirror-lr <N>` copies the slot's bullets into the PRD block (`PRECHECK MIRROR`), then
  `scripts/ai-dlc/go/ai-dlc requirements seal <file>...` runs on every file they rewrote and the `requirements precheck` call re-runs until it
  prints no `PRECHECK FENCE` or `PRECHECK MIRROR` line. A `PRECHECK QUOTE` line on the slot, or
  on an `- LR-S<N>-` bullet of the PRD's block, is the lead's: the lead corrects the slot bullet
  and runs `scripts/ai-dlc/go/ai-dlc requirements mirror-lr <N>`. Every other `PRECHECK CAP`, `PRECHECK LOCATOR`, `PRECHECK QUOTE` and `PRECHECK ATTRIB`
  line goes to one `remediator`; a SPEC line is fixed through its `.memlog.md` and the one render.
  A `PRECHECK ANSWERED` line is the lead's, and no command rewrites it: the lead marks the heading
  `ANSWERED:` with the answer, or applies the answer to the entry.
  `scripts/ai-dlc/go/ai-dlc requirements precheck <N>` runs again after that, and the loop ends at `PRECHECK clean`. The adversary reviews
  substance, not these.
- **An operator answer is in the text before elicitation dispatches.** An answer recorded after the preceding repair
  was dispatched is written in by ONE `repair-single` remediator, once per elicitation round, after that repair's join
  is accepted and committed and before the elicitation map is generated. Its `--findings` file carries one line per
  answer: the decision id and the cite of the operator's reply. It runs under its own `--artifact`
  `requirements-answers`, with `--deliverable _bmad-output/planning-artifacts/s<N>/requirements-answers-repair-p<M>.md`
  and the changed subject files as its `--subject` paths; when `SPEC.md` is one of them, or its record carries an
  `escalated` entry, the lead owes the `round join-escalations` run stated above for a `requirements-render` repair. When you cannot tell whether an answer is already in the text,
  include it, and the remediator records `already present`. An answer that arrives while it runs goes in the elicitation
  round's `--focus` file. An answer that changes a `LOCKED_REQUIREMENTS` bullet goes through the lead's slot and
  `scripts/ai-dlc/go/ai-dlc requirements mirror-lr <N>`, never through this remediator.
- **The adversarial series is named `s<N>/requirements-adversarial-p<M>`.** A sharded pass is
  written by `scripts/ai-dlc/go/ai-dlc round merge adversarial --subject <N>`, never by its `--document` form; a one-part subject's
  single adversary writes it directly, notarizing the subject manifest. Check 24 arm K3 holds
  the series to the subject shape. No `--document` merge of a subject file (SPEC, `prd.md`) runs while `s<N>/requirements-subject.md` exists — no
  `prd-adversarial-p*` series — and `scripts/ai-dlc/go/ai-dlc round merge adversarial` refuses one.
- **party-mode seats / subject:** Architect, Dev, PM, TEA (seat word `requirements`) — walk every part of the subject. The Architect
  seat challenges every `architecture_impact: none` line in `architecture-impact.md` (section 4). The round
  is seats x subject-parts (Rule 28, "Split dispatch"), and its seats record findings without
  editing; the party repair applies them (`_gate-procedures.md`, "Validation cycle" item 1).
  The lead spawns the seats itself; this party round is never run by a round-dispatcher.
- **source-fidelity check:** where features originate from carry-over items or user
  instructions with specific details, verify those details are preserved and flag any
  generalization (`discovery.md` §5's brief bullet); verify each requirement implements what
  was requested, not a generalized or lower-effort alternative (`research-requirements.md` §4's
  PRD bullet).
- **adversarial focus:** grade the SPEC part against `.claude/skills/ai-dlc/steps/gate-validation.md` "### 29." clauses 2, 5
  and 8, each unmet site a MAJOR finding with its line, because Check 29 fails the gate on it; it
  is repaired through the SPEC's `.memlog.md` and its Render like any SPEC finding.
- **intensity:** on `validation_intensity == lightweight`, skip party-mode and
  advanced-elicitation. That skip is the whole of `lightweight`; it is NOT a cap on passes —
  the cycle still converges (Check 24's scope includes `requirements`), so each pass stamps a
  `verdict:` and the series ends when one stamps `EXIT_CONDITION_MET`. One validation cycle
  over the four subject files as one subject satisfies the per-artifact minimum (Check 20).
- **`Seam D` label:** `requirements adversarial pass <N>`.
- **after convergence:** a MINOR the terminal MET pass leaves is recorded in the changelog and
  not repaired; no repair dispatch runs for a MINOR after the series ends. A MAJOR the terminal
  MET pass leaves is closed on a record (`_gate-procedures.md`, "Every MAJOR the terminal MET
  pass leaves is closed on a record").
- **on convergence:** append a changelog to
  `_bmad-output/planning-artifacts/s<N>/changelog-requirements.md` (`_gate-procedures.md` —
  "Where a changelog is written"; NOT the artifacts themselves), then proceed to section 6.

**Escalation vocabulary check, the step's last action before section 6.** Run `scripts/ai-dlc/go/ai-dlc gate verdict check escalation-status docs/escalations/pending.md`; the required result is exit 0 with the line `PASS  check escalation-status`, or `SKIP  check escalation-status  reason=empty`, which it prints when the file is absent or blank. A `FAIL` names every escalation header whose status is outside the derived vocabulary, and a dated entry with no status line is one of them: repair each named entry (`escalations.md`) and re-run before leaving this step, because Check 2's script arm refuses the same file at the next planning gate (this step's on `feature`, the architecture gate on `carry-over`) and that gate then fails with no adjudicator running.

### 6. Gate Validation and Proceed

Run auto-handoff evaluation at `Seam B` with the label `requirements end-of-step pre-gate`
(see `_gate-procedures.md` "Auto-handoff evaluation"). If evaluation returns CONTINUE: on
`feature`, run gate validation [planning] (`gate-validation.md`); on `carry-over`, run no gate
here, because the architecture gate validates this step's work (`architecture.md` §5). Then:
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/architecture.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
