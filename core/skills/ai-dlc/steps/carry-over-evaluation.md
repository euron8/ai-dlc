---
name: carry-over-evaluation
description: Evaluate carry-over backlog, scope items, handle deferrals, then feed into full planning pipeline
nextStepFile: ./requirements.md
---
<!-- STEP_LOADED_TOKEN: carry-over-evaluation -->

# Carry-Over Evaluation

**Purpose:** Evaluate carry-over backlog items, close invalid ones,
handle deferrals, then feed valid items into the full planning pipeline
(requirements → architecture → stories). Carry-over
items get the same planning rigor as new features.

**Sections 3 onward stay inline in the lead** — section 3 is party mode
(Rule 20, never offloaded) and sections 4–6 mutate escalations and the
backlog. If `planning_offload: off`, run all sections inline. Per
SKILL.md Rule 24.

Every new item filed MUST include `**Status:** OPEN` at minimum.
Item IDs MUST use `CO-S<sprint>-<descriptor>` format.

A deferred item MAY carry one optional `Falsifier:` line after its Status line,
spelled as `retro.md` 4a "Falsifier line (optional)" states.

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step carry-over-evaluation.md#<value> 'Pipeline Position'` to the `scripts/ai-dlc/go/ai-dlc snapshot update` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `0` | 0. Exploration dispatch (Rule 24) | with `planning_offload: on`, re-arm the section's join on the analyst's draft `s<N>/carry-over-evaluation.md`, dispatching an `analyst` only when that file is absent and no teammate row lists one, then go on to section 3; with `planning_offload: off`, go on to section 1 |
| `1` | 1. Context Loading | inline only with `planning_offload: off`: read the files the section lists, then go on to section 1a |
| `1a` | 1a. Read Audit Anchor | inline only with `planning_offload: off`: read the prior sprint's entry, file the HARD_BLOCK when there is none and `docs/escalations/pending.md` does not carry it yet, then go on to section 1b |
| `1b` | 1b. Post-Merge Trunk Audit | inline only with `planning_offload: off`: re-run the audit and file the HARD_BLOCK for each reported SHA that `docs/escalations/pending.md` does not carry yet, then run the backlog health check and go on to section 2 |
| `2` | 2. Item Evaluation | inline only with `planning_offload: off`: read `s<N>/carry-over-evaluation.md` as written so far in `offset`/`limit` chunks of at most 16 KB and continue at the first in-scope item it does not evaluate |
| `3` | 3. Party Mode Evaluation | read section 0's "Join the analyst on its COMPLETION" paragraph too; decide each seat from its seat file's `seat-complete:` line and the teammate rows before any dispatch, and re-arm the join on the live ones; file each operator decision the draft raises that `docs/escalations/pending.md` does not carry yet; when every seat is complete, go on to section 3a |
| `3a` | 3a. Validation cycle (Rule 8) | when no pass file exists yet, continue at the first of these not done, in this order: the party repair, sections 4, 5 and 6, the elicitation round, pass 1; otherwise read the newest `s<N>/coe-adversarial-p<M>.md` in `offset`/`limit` chunks of at most 16 KB and continue at its repair when `s<N>/coe-repair-p<M>.md` is owed and missing, at the next pass when it is written, or at section 7 when the cycle has converged |
| `4` | 4. Deferral Handling | read `docs/escalations/pending.md` for the deferral entries filed so far and file the rest, then go on to section 4a |
| `4a` | 4a. Recurrence-Promotes-Priority | cross-check the OPEN items that carry no recurrence evidence yet, then go on to section 5 |
| `5` | 5. Close Invalid Items | write the closure reason onto each item agreed to close that has none, then go on to section 6 |
| `6` | 6. Update Backlog | set the status of each item not marked yet, then go back to section 3a, or on to section 7 when the cycle has converged |
| `7` | 7. Proceed to Full Planning Pipeline | run the escalation vocabulary check, repairing what it names, then the `Seam B` auto-handoff evaluation; on CONTINUE run gate validation [planning], then read `requirements.md` |

## EXECUTION SEQUENCE

Before anything else in this step, run `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file carry-over-evaluation.md 'Pipeline Position'`.

### 0. Exploration dispatch (Rule 24)

If `planning_offload: on` (default), do NOT run sections 1–2 (and 1a)
inline. Spawn an `analyst` subagent (Agent tool, bound to the analyst role file `.claude/team-roles/analyst.md` per SKILL.md Rule 19 — both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition)
scoped to those reading sections — it loads the backlog/brief/PRD and
audit anchor, evaluates each item, and writes a draft evaluation to
`_bmad-output/planning-artifacts/s<N>/carry-over-evaluation.md` (Rule 24
sprint stamp: `<N>` is `sprint_id` from the pipeline snapshot's Sprint
Context, resolved at `route-fresh-start.md` Step 6 — never the unstamped path, which
would destroy the prior sprint's evaluation), returning
only `{artifact_path, summary, gaps}` (gaps travel in the `## Gaps` section of the artifact; the return may still carry them). Then resume at section 3.
**Join the analyst on its COMPLETION, and section 3's party seats on their DELIVERABLES** — the analyst's artifact
with one `scripts/ai-dlc/go/ai-dlc round wait <path>` call, which reports only that the file exists, so no seat is dispatched
until the analyst's Agent completion notification has also arrived (the artifact carries no `seat-complete:` line, and its first write is a half-written draft); each wave of seat files
with one `scripts/ai-dlc/go/ai-dlc round wait --complete <path> [<path> ...]` call, because a
seat writes early and is finished only at its `seat-complete:` line (appended by `round mark`), all `run_in_background: true` (`_gate-procedures.md`, "Bounded-join beat"). A hand-rolled
`until`/`sleep` wait is a Rule 29 Check A violation; gate Check 25 counts it.
The analyst evaluates ONLY the items in the operator-confirmed scope (`scope_confirmed` and
`scope_confirmed_cite` in the snapshot). Every other OPEN item stays in `carry-over-backlog.md` untouched; the
evaluation states their count in one line and carries no per-item text for them.

### 1. Context Loading

Read in full (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`; the live current-state files only — this evaluation is
cross-cutting, so per Rule 25(b) it reads whole and relies on those
files staying bounded; do NOT read the `*-history.md` / `*-archive.md`
files):
- `_bmad-output/planning-artifacts/carry-over-backlog.md`
- `docs/architecture.md`
- `_bmad-output/planning-artifacts/product-brief.md`
- `_bmad-output/planning-artifacts/prd.md`
- Project memory files for user preferences and prior decisions

### 1a. Read Audit Anchor

Read `_bmad-output/audit-anchors.md`. Locate the entry for the prior
sprint (current sprint number minus one). Resolve the `sha` field as
`<prior_sprint_sha>` for downstream per-class test-debt audit
(`gate-validation.md` Check 18). If no entry exists for prior sprint,
file HARD_BLOCK at carry-over-evaluation gate — silent skip is
forbidden.

### 1b. Post-Merge Trunk Audit

Run `scripts/ai-dlc/go/ai-dlc check trunk-commits`. It walks
every commit that reached the trunk since the watermark, resolves each
to a class declared in the file `layer-contract.yaml` declares as
`consumer_pr_class_file:`, and re-runs that class's validators against
that commit's own checked-out tree.

Exit 0 with a `WORKLIST` line means this project has not declared its
PR classes yet and nothing was audited — that is a backlog item, not a
clean trunk. Exit 1 is one or more findings: file HARD_BLOCK at the
carry-over-evaluation gate naming each reported SHA; silent skip is
forbidden. Exit 2 is a setup error (no genesis, unreadable contract) —
fix the invocation and re-run; it is NOT a clean result.
Gate Check 36 re-runs this audit at the planning gate and reads only that re-run.

When `AI_DLC_SUITE_ADMISSION_PROBE` is declared, run this audit in the
background: each validator line of the project's own waits its turn in the
box's suite queue. A line the queue did not admit is also exit 2. Nothing is
recorded for it and it is no finding about a commit: run the audit again,
after fixing the named cause when one is named.

**Backlog health check.** Before per-item evaluation, count OPEN
items and flag any older than 10 sprints. When OPEN count exceeds 15,
prioritize triage as a sprint deliverable.

### 2. Item Evaluation

For each OPEN item in the operator-confirmed scope, evaluate:
1. **Still valid?** Has it been superseded? Has affected code changed?
2. **Effort and complexity?** Single story or multiple?
3. **Dependencies?** On other backlog items?
4. **Option check (Rule 13):** Does this item list multiple implementation
   options or scope levels? If YES:
   - Evaluate options using project context and user preferences
   - Select the best option
   - Document as `DECIDED_AUTONOMOUSLY` with rationale
5. **Defect check (routing backstop).** Is this item a production defect —
   the system behaving contrary to intent (a failure, a misreport,
   wrong/stale values, a regression), whatever words the entry uses and
   however the operator dispositioned it? A defect folded into uniform
   feature-planning skips the repro-first triage the `bug` pipeline exists to
   give it. If YES:
   - Before a fix story is shaped, the evaluation MUST reproduce the defect
     and run the **Falsification ladder** (`bug-investigation.md` §2): for
     each layer the defect could originate from, document with live evidence
     why it IS or IS NOT the root cause. A "likely cause" that rules out no
     other layer is insufficient — a self-consistent plan on an unverified
     premise passes every downstream gate.
   - If the defect is the sprint's dominant work rather than one item among
     features, STOP and put the re-route on the timed route (Rule 11): the
     pipeline MUST run the `bug` variant, not carry-over. Do not
     plan a fix on an unverified hypothesis.
   - **Record the re-route.** Once the re-route to `bug` is decided, run both
     `scripts/ai-dlc/go/ai-dlc snapshot update --set pipeline_variant bug 'Pipeline Position'`
     and `scripts/ai-dlc/go/ai-dlc sprint set --variant bug`.
   - **Sprint boundary on bug-variant completion.** When the bug variant
     reaches an operator-approved Production Validation Checkpoint, the
     interrupted sprint closes at that point — run `retro.md` before resuming
     anything else. The pre-empted carry-over evaluation MUST NOT resume under
     the same `sprint_id`; it is evaluated fresh as the next sprint's own
     Section 1 input. Any pipeline-machinery work unrelated to the bug fix
     (rule-file edits, gate-declaration changes, artifact-consolidation passes)
     that would otherwise ride the interrupted sprint MUST be logged as a
     separate work item, never executed inside it. Catches: an interrupt that
     reaches PVC clean but goes on absorbing unrelated same-session work under
     a `sprint_id` that has already shipped its coherent unit of value — the
     re-route above says which pipeline to run and says nothing about what
     happens to the pre-empted one afterwards, so "reprioritized within the
     sprint" was a reading the text permitted. False-positive cost: one retro
     cycle per bug interrupt instead of a deferred one, and retro runs at every
     sprint close anyway, so this reclassifies WHEN, not whether.

**Process-exercise scoping.** For any item classified as a
process exercise, the evaluation MUST define a fail-condition trigger:
the specific observable event that constitutes exercise failure. Items
with no distinct fail condition MUST be reclassified as monitoring
notes embedded in the sprint retro rather than carried as standalone
exercise stories.

**Operator source of a held, deferred or operator-labelled item.** For every item taken into the confirmed scope,
whatever sprint wrote its label, run `scripts/ai-dlc/go/ai-dlc retro label-sources --items <the in-scope item ids, comma-separated> --sprint <N>`.
It exits 0 whatever it finds and nothing waits on it. When it prints a `DECISION to surface` block, put the listed items as ONE
pending decision with the recommendation "keep it as labelled" (SKILL.md Rule 11(a)), proceed on that recommendation, and when
the operator answers write the `operator source:` record the block names onto each listed item. Touch no item the sprint did
not take into scope.

### 3. Party Mode Evaluation

PM, Architect, Dev, TEA evaluate every item (seat word `coe`). The evaluation is one document, so the
round is sharded per `_gate-procedures.md`, "Validation cycle" item 1 (Rule 28, "Split dispatch":
seats x sections axis, serial exception 4 when `part map` reports it SERIAL).
A sharded round is that item's per-seat role-bound `Agent` spawns, never the Skill; a SERIAL
answer is an unsharded round, run as `/bmad-party-mode --mode subagent --non-interactive`
with the seats bound via the **Rule 20 role-manifest preamble** to their `.claude/team-roles/<role>.md`.
Its round record is `_bmad-output/party-mode/s<N>/coe-round.md` (`_gate-procedures.md`, "Validation cycle" item 1).
- Valid or close? If valid, rough story shape?
- Surface any items that have become higher/lower priority
- Surface any that are clearly no longer worth doing

Dispatch the live reads the evaluation names (the `ops` and `web-fetch` spawns that settle a mechanism or a
blocking Day-0 gate) in the same message as the party round's seats, never after the party repair. The lead
spawns the seats itself; this party round is never run by a round-dispatcher.

File each operator decision the draft evaluation raises as a timed pending decision (`rule-bodies/rule-11.md`, section
proceed after a 30-minute veto window) in the same message as the party round's seats, and end that turn on its block.

### 3a. Validation cycle (Rule 8)

**This step produces a planning artifact, so Rule 8 binds it like any other.** Run the
minimum cycle that SKILL.md Rule 8's intensity table names for the declared
`validation_intensity` — read the row there; a copy of it here is a copy that drifts.
Whatever the row names, the **Adversarial Review must CONVERGE**: its pass count is a
floor, not a target, and Party Mode dispatches per §3.

- **Review passes:** `_gate-procedures.md`, "Adversarial review dispatch" — ai-dlc-native,
  no Skill. The evaluation is one document. Pass 1 is sharded by section, or is one adversary
  when `part map` reports the evaluation SERIAL (Rule 28, "Split dispatch":
  sections axis, serial exception 4); that procedure's "Shard a single document" owns the split.
  Passes 2 and 3 are each one adversary with no shard split and no cross agent ("Pass 2 is ONE
  final adversary pass", below).
- **Repair passes:** `_gate-procedures.md`, "Adversarial repair dispatch" — pass 1's repair is
  section shards joined and assembled per its "Shard by section", or one remediator when the map
  reports the document SERIAL (exception 4); a pass 2 or pass 3 repair is one remediator. **The
  lead does not repair the artifact itself.**
- **Dispatch:** the lead spawns the members of every round in this cycle itself, elicitation,
  review, repair and adjudication included, as Rule 28 "Requirements and carry-over rounds are
  lead-dispatched." says.

- The series is `_bmad-output/planning-artifacts/s<N>/coe-adversarial-p<M>.md`, so in this
  step `<artifact>` in `_gate-procedures.md`'s review and repair dispatch paths is `coe`, never
  `carry-over-evaluation` and never `coe-adversarial`: the review shard dir is
  `s<N>/shards/coe-p<M>/` and the repair record `s<N>/coe-repair-p<M>.md`. The terminating pass
  stamps `verdict: EXIT_CONDITION_MET`. **Gate Check 24 reads it** with
  `--series _bmad-output/planning-artifacts/s<N>/coe-adversarial-p`.

*Catches:* Rule 8 has always bound this step — it says "per planning artifact," and the
carry-over evaluation is one — but this file never said so, no step here referenced the
repair dispatch, and Check 24's scope list omitted the step. So the cycle ran with the LEAD
repairing its own artifact (the most context-saturated agent, which is the exact failure the
remediator role was created to end), and no gate ever read the verdict. An unbounded
convergence loop adjudicated by nobody reads exactly like a loop that converged. The scope
list is DERIVED, never hand-maintained.
*Removed when:* Rule 8 stops binding this step.

**Minimum mechanism (Rule 26(c)).** Each round is kept on a catch no other round raised and whose
fix shipped:
- Party (§3, part and cross): Failure caught: an operator-owned choice the evaluation decided itself, a new code path not bound to the existing mechanism it must share (a claim function bypassing the nonce manager), and a funds-destination edit with no typed confirmation.
- Elicitation (§3a, part and cross): Failure caught: a defect the party repair wrote, which no earlier round read, such as an operator-ruled threshold re-pinned to another value.
- Adversarial pass 1: Failure caught: an operator's decision recorded as the lead's call.
- Adversarial passes 2 and later: Failure caught: a defect the previous adversarial repair wrote, which no earlier pass could read, such as a candidate cause with the wrong sign or a false claim about a field; the terminal pass is the convergence exit Check 24 reads.

Width, measured on the s319 and s320 carry-over evaluations, per shard: the
high-consequence catches named above for party, elicitation and pass 1 were each made by a per-part shard (the
claim-signing one by two cross shards as well), and none was made by a cross shard alone. The only high-consequence catches a cross group made alone are pass 2's half-fixed
`Dependencies` field and its wrong claim about an IL field, and both were made by a cross agent that read every
section. So the per-part shards stay in party, elicitation and adversarial pass 1, and the cross width narrows to the
BL-811 ruling: party dispatches ONE cross agent per seat (not per cross group), and elicitation and adversarial pass 1
each dispatch ONE cross agent briefed with every section. Adversarial passes 2 and 3 are each one adversary, with no
shard split and no cross agent. Cross spend removed per sprint (sum of the cross shards minus the costliest one, as BL-811
counts it; party keeps one per seat, so its saving is below the figure): s319 $13.5 party, $7.5 elicitation, $6.0
pass 1; s320 $16.3 party, $4.5 elicitation, $31.2 passes 1 to 3.

False-positive cost: one agent per (seat, part), one cross agent per seat in the party round and one each in
elicitation and adversarial pass 1, one adversary in each of passes 2 and 3, and each round's repair. Removal condition: measured sprints in which a round carries no unique MAJOR or
CRITICAL catch that survives to the shipped evaluation; the loop's terminal pass goes only when
Rule 8 stops binding this step.

**Order within the cycle.** Do sections 4, 5 and 6 (the deferral, closure and backlog edits to `docs/escalations/pending.md`
and `carry-over-backlog.md`) as soon as the party repair's escalations are adjudicated, BEFORE the elicitation round or any
repair records a derivation fence, so no fence is recorded over a file the lead then edits. An operator-stood decision
(one the operator answered at an `AskUserQuestion`; one a timed decision released is not operator-stood and may be reopened) is never re-decided by a repair or an adjudication: every adjudication
and repair brief states this, and a repair that would change one files an escalation instead.

**An operator answer is in the evaluation before the next round dispatches.** Every operator answer recorded before a
round of this cycle opens, elicitation included, is written into the evaluation before that round dispatches: into the
section 2 entry of the item it decides (the entry where section 2 item 4 records the item's decision), citing the
operator's reply. A remediator writes it, never the lead: the answers ride in the brief of the repair that precedes that
round (the party repair's before elicitation, the previous pass's repair before a review pass). An operator-owned question is asked in the turn it is recorded, in the
form Rule 11(a) gives it, after the dispatch that
`rule-bodies/rule-11.md` "Operator decisions: dispatch, then ask (Rule 11(a))" names; it is never held for the gate. An
answer to a question asked mid-series is folded by this paragraph before the next round. An answer recorded after the
repair that precedes a round was dispatched goes into that round's focus file (`--focus`, which `round brief adversary` and `round brief party`
copy verbatim into every brief) as an answered-decision list, one line per decision with its id, the answer and the
cite of the operator's reply, so that round does not report it open; the repair that follows that round writes it into
the section 2 entry.

**Pass 2 is ONE final adversary pass, no shards.** Pass 1 is the sharded pass of `_gate-procedures.md`, "Adversarial review
dispatch". Commit the analyst draft the moment its join completes and keep that sha as `<draft_sha>`. After pass 1's repair
is written and Check 24's `P1J` arm (`round converge`) holds, dispatch one adversary, with no shard
split and no cross agent, that writes `s<N>/coe-adversarial-p2.md` itself. Its reading list is
`scripts/ai-dlc/go/ai-dlc part map --scope-ref <draft_sha> _bmad-output/planning-artifacts/s<N>/carry-over-evaluation.md`:
the parts holding lines the document changed since the draft, which the adversary reads first and in full; it may read
anything else it needs. A pass 2 that is not `EXIT_CONDITION_MET` is repaired by the remediator and judged by the same
series rule as any pass. Commit the document pass 2 reviews before its repair is written and keep that sha as
`<p2_sha>`. Pass 3 (capped, arm M) is, like pass 2, one adversary with no shard split and no cross agent, that writes
`s<N>/coe-adversarial-p3.md` itself. Its reading list is
`scripts/ai-dlc/go/ai-dlc part map --scope-ref <p2_sha> _bmad-output/planning-artifacts/s<N>/carry-over-evaluation.md`:
the parts holding lines pass 2's repair changed, which the adversary reads first and in full; it may read anything else
it needs. Every pass-1 CRITICAL and MAJOR must be named by a `source:` token of
pass 1's repair record (`coe-repair-p1.md`); arm `P1J` refuses an unnamed one.

A pass that stamps `EXIT_CONDITION_MET` with a MAJOR still open is not closed by the stamp: that MAJOR is closed on a
record before Check 24 (`_gate-procedures.md`, "Every MAJOR the terminal MET pass leaves is closed on a record"; arm J3),
by a repair, a deferral to requirements, or another pass.

Before you stamp pass 2 or pass 3, or any pass one adversary wrote itself because the map reports the document SERIAL, run
`scripts/ai-dlc/go/ai-dlc round merge check-keys <pass file>`: stamp it on `KEYS-OK` or `KEYS-SKIP`; on `REFUSED`, have the
adversary apply the remedy the refusal prints and run the check again.

### 4. Deferral Handling

If the agent determines any item should be DEFERRED (not implemented
this sprint, not closed):
- Write a `DEFERRAL_REQUEST` entry to `docs/escalations/pending.md`
- Include: which item, why deferral is recommended, impact of deferral
- **Proceed with all non-deferred items** — do not block the pipeline
- The human will review deferrals at the production validation checkpoint

**An item in the confirmed scope is never deferred by the lead.** When the item is one
the operator confirmed at `route-fresh-start.md` Step 6 — named in the scope that `scope_confirmed`
and `scope_confirmed_cite` record, and not listed in `scope_deferred_items` — the deferral
is a Rule 12 HARD_BLOCK, not a `DEFERRAL_REQUEST`. File it with `**Status:** HARD_BLOCK`,
put it to the operator on the timed route (`escalations.md`, "Timed decisions") before this step
proceeds, and record the answer on the entry with its `Operator authorization:` line, or the released
decision with its `Timed decision:` line. The item stays in the sprint until one of them exists.
That decision marks one option `(Recommended)` and cites the `HARD_BLOCK` entry by `path:line`.
*Catches:* a confirmed item deferred mid-sprint and surfaced only after deploy — a scope
cut the operator learns of after the sprint shipped without it.
*Removed when:* a gate can key every deferral on an item id — Check 34's locked-scope arm
refuses only a deferral naming a `CO-` id, so a confirmed item deferred with no `CO-` id, or
named beside an approved deferred id, still passes. Closing that needs a structured
scope-items line in the snapshot and an `**Item:**` field on a deferral entry.

**A rare-and-maybe-never monitor carries `rare_event: true`.** When the
healthy expected state of a carry-over's monitored event is non-firing,
the item MUST carry that field, MUST name a staleness ceiling, and MUST
state that non-firing is healthy. At the ceiling the lead re-decides
the item's DISPOSITION — renew the monitor, downgrade the un-validated
path to a documented operator-accepted risk, or investigate only if the
event became expected and still did not fire — and MUST NOT raise it as
a health escalation, which on a healthy system is a guaranteed false
alarm. Catches: a probabilistic passive monitor left OPEN indefinitely
because nothing bounds it, and the inverse — a bounded one reporting a
defect every cycle while the system behaves correctly. False-positive
cost: one disposition decision per `rare_event` item when its ceiling
is reached. Remove when: carry-over items carry a machine-adjudicated
expiry and the lead no longer dispositions staleness by hand.

**A locked-requirement deferral is asked again when it expires.** Every OPEN
`CO-` item named in a `**Deferred through:**` field, or parked by an earlier
locked-requirement `approved-deferral` that carries no such field, is re-asked
when the newest terminal entry naming it (chosen by `steps/deploy-validate.md`
section 3 item 2's newest-entry rule) carries no `**Deferred through:**` field
or one whose sprint n is below the current sprint. Each such item owes a fresh
Tier 1 `HARD_BLOCK` in `docs/escalations/pending.md` and a timed decision
put as `steps/deploy-validate.md` section 3 item 6 puts it; the lead never
re-decides it. On an `approved-deferral` the lead writes
`**Deferred through:** S<n> | <CO-id>[, <CO-id>...]` on that entry, in the
same edit as its status, as `steps/deploy-validate.md` §5 writes it.

### 4a. Recurrence-Promotes-Priority

Any OPEN carry-over item whose underlying defect has **reproduced in a
later sprint** MUST be auto-promoted: it MUST be scheduled into the NEXT
sprint's plan and MUST NOT be silently re-deferred. Re-deferral of a
recurring item is permitted only with an explicit operator override
recorded in that sprint's retro. The trigger is **recurrence, not age** —
each OPEN carry-over item MUST be cross-checked against the current
sprint's incident/defect log, and any match (a prior incident's signature
reproducing) promotes the item, flagged with the recurrence evidence
(both occurrence dates and the shared signature). Catches: a known defect
carried indefinitely because each sprint judged it in isolation and never
noticed it had already recurred. False-positive cost: one cross-check of
the OPEN items against the current sprint's incident/defect log, plus one
override line at retro when promotion is genuinely not warranted. Remove
when: the carry-over backlog and incident/defect log are unified so
recurrence auto-links without a manual cross-check.

### 5. Close Invalid Items

For items the team agrees to close:
- Document closure reason in `carry-over-backlog.md`
  (append status: CLOSED - [reason])

### 6. Update Backlog

Update `carry-over-backlog.md`:
- Mark items proceeding to planning as IN SPRINT
- Mark closed items as CLOSED with reason
- Mark deferred items as DEFERRAL_REQUESTED

### 7. Proceed to Full Planning Pipeline

Valid carry-over items now enter the same planning pipeline as new
features. Do NOT create stories here — that happens in
stories-test-strategy after the full planning cycle.

The requirements step will:
- Dispatch the `pm` to update the product brief with carry-over scope
- Extract LOCKED_REQUIREMENTS from carry-over items
- Dispatch the `pm` to update the PRD with carry-over requirements (reads the extracted
  LOCKED_REQUIREMENTS, so it follows them: serial exception 3)

The architecture step will:
- Assess architecture impact of carry-over items

The stories-test-strategy step will:
- Create stories from the updated planning artifacts
- Run the full validation cycle on stories

**Escalation vocabulary check, the step's last action before the gate.** Run
`scripts/ai-dlc/go/ai-dlc gate verdict check escalation-status docs/escalations/pending.md`; the required result is exit 0 with the line
`PASS  check escalation-status`, or `SKIP  check escalation-status  reason=empty`, which it prints when the file is absent or blank. A `FAIL` names every escalation header whose status is outside the derived vocabulary, and a dated
entry with no status line is one of them: repair each named entry (`escalations.md`) and re-run before the
gate.

Run auto-handoff evaluation at `Seam B` with the label `carry-over-evaluation end-of-step pre-gate`
(see `_gate-procedures.md` "Auto-handoff evaluation"). If evaluation returns CONTINUE, run
gate validation [planning] (`gate-validation.md`), then:
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/requirements.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
