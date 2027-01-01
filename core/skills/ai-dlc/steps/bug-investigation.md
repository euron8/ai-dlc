---
name: bug-investigation
description: Bug path — investigate root cause, create fix story, route to implementation
nextStepFile: conditional (see Step 6)
---
<!-- STEP_LOADED_TOKEN: bug-investigation -->

# Bug Investigation (Phase 1D-bug)

**Purpose:** Investigate a bug, determine root cause, create a targeted
fix story, then route to implementation.

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step bug-investigation.md#<value> 'Pipeline Position'` to the `scripts/ai-dlc/go/ai-dlc snapshot update` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `0` | 0. Exploration dispatch (Rule 24) | take `<bug-slug>` from the `bug investigation <bug-slug>:` line of Open Items; with `planning_offload: on`, join the analysis `bug-analysis-<bug-slug>.md`, dispatching an `analyst` only when that file is absent and no teammate row lists one, then go on to section 2b; with `planning_offload: off`, go on to section 1 |
| `1` | 1. Context Loading | inline only with `planning_offload: off`: read the artifacts the section lists, then go on to section 2 |
| `2` | 2. Investigation | inline only with `planning_offload: off`: take `<bug-slug>` from the `bug investigation <bug-slug>:` line of Open Items; read `bug-analysis-<bug-slug>.md` as written so far and finish what the section asks for that it lacks, then go on to section 2b |
| `2b` | 2b. Operator Relief | when `docs/escalations/pending.md` carries the relief's `OPERATOR_DECISION` entry, or the analysis records `operator relief: none found`, go on to section 2c; otherwise put the relief to the operator first |
| `2c` | 2c. Adversarial verification of the root-cause claim | take `<bug-slug>` from the `bug investigation <bug-slug>:` line of Open Items; join the findings file `bug-analysis-oneshot-<bug-slug>.md`, dispatching the `adversary` only when that file is absent and no teammate row lists one; then dispose of each CRITICAL and MAJOR that has no disposition yet |
| `3` | 3. Create Fix Story | read section 0's "Close the line when the analysis is cited." paragraph too; take `<bug-slug>` from the `bug investigation <bug-slug>:` line of Open Items; list the fix stories already under `s<N>/stories/` and write only the missing ones |
| `4` | 4. Validation | for each fix story, continue at the first of these not done: the one-shot `s<N>/bug-fix-oneshot-<slug>.md`, its repair, the architect residue `s<N>/fold-architecture-<slug>.md` for a folded story, the provenance stamp, the direct fold's gate arms |
| `5` | 5. Sprint Setup | run the readiness check when no verdict of it is recorded, route each finding not routed yet, then make section 5's `sprint set` calls, which leave an entry that is already there |
| `6` | 6. Gate Validation and Proceed | read section 0's "Close the line when the analysis is cited." paragraph too; continue at the first of the section's numbered gate items not done, then route to `discovery.md` on a design flaw or `implementation.md` on an implementation error |

## EXECUTION SEQUENCE

**Step entry.** Before anything else in this step, run `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file bug-investigation.md 'Pipeline Position'`, so a resume or a compaction names this step.

### 0. Exploration dispatch (Rule 24)

**Name the investigation first.** Do this whether `planning_offload` is `on` or `off`.
`<bug-slug>` names one bug investigation, and every path below that carries it uses the
same value.

1. Read `Open Items` in `_bmad-output/pipeline-snapshot.md`, if that file exists. If a
   `bug investigation <bug-slug>:` line is there for this bug, reuse its `<bug-slug>`, also when
   you re-dispatch the analyst, and skip items 2 and 3.
2. Otherwise choose a new `<bug-slug>`. It must meet every one of these:
   - it matches `[a-z0-9]+(-[a-z0-9]+)*`;
   - it carries no sprint token (`s<digits>` or `sprint-<digits>`);
   - it does not start with `oneshot-`;
   - it does not contain `adversarial`, `repair`, `archive` or `history`;
   - `_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md` does not exist, and no other
     investigation you have begun uses the slug.
3. Record it:
   `scripts/ai-dlc/go/ai-dlc snapshot update --open-item 'bug investigation <bug-slug>: _bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md'`.
   When `route-fresh-start.md` Step 4 sent you here, do not run this command. The snapshot is
   not initialized yet, and Step 6 of that file writes the line. Do not run the close command
   below before that line exists.

A second analysis inside one investigation takes its own `<bug-slug>` and its own `Open Items`
line, through items 2 and 3.

**Close the line when the analysis is cited.** Run
`scripts/ai-dlc/go/ai-dlc snapshot update --close-item 'bug investigation <bug-slug>:'` at one of
these two points, and not at section 2c:
- Implementation error: every fix story of the investigation is written, and each cites
  `_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md`.
- Design flaw: the discovery artifact, `_bmad-output/planning-artifacts/s<N>/discovery-context.md`,
  cites that path. Name the path in the discovery analyst's brief.

If `planning_offload: on` (default), do NOT run sections 1–2 inline.
Spawn an `analyst` subagent (Agent tool, bound to the analyst role file `.claude/team-roles/analyst.md` per SKILL.md Rule 19 — both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition) scoped to
sections 1–2 — it loads context, investigates, reproduces, and traces
root cause, then writes its findings (root cause, repro, affected
files/call-sites, and any relief the operator can apply without a
deploy — or `operator relief: none found`) to
`_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md`,
returning only `{artifact_path, summary, gaps}` (gaps travel in the `## Gaps` section of the artifact; the return may still carry them). Then resume at section
2b (Operator Relief) using the analysis — NOT at section 3. The lead authors the fix
story, validates, and owns it. If `planning_offload: off`, run all
sections inline. Per SKILL.md Rule 24.

With `planning_offload: off`, write the findings of sections 1–2 to the same
`_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md`.

**When you shard the analysis by surface (Rule 24)**, each analyst writes its part to
`_bmad-output/planning-artifacts/bug-analysis-<bug-slug>-parts/<surface>.md`. Join the parts into
`_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md`. Put neither under `s<N>/`.

### 1. Context Loading

Read planning artifacts:
- `_bmad-output/planning-artifacts/prd.md`
- `docs/architecture.md` or `_bmad-output/planning-artifacts/architecture.md`
- `_bmad-output/planning-artifacts/s<N>/test-strategy.md` (if exists), where
  `<N>` is `sprint_id` from the pipeline snapshot's Sprint Context. A bug route
  may run in a sprint that authored no test strategy of its own; when that slot
  is empty, read the most recent `s*/test-strategy.md` and **say which sprint it
  came from** in the analysis. Do not read
  `_bmad-output/planning-artifacts/test-strategy.md` — any file at that path is
  one sprint's strategy stranded at the durable root.

### 2. Investigation

Read the relevant source code, tests, and configuration. Trace the bug
to its root cause. Document:
- **Root cause:** what is wrong and where
- **Root-cause input, not just location:** trace whether the inputs FEEDING
  the root cause were themselves computed correctly. "A distinct root cause"
  names WHERE the defect is, not whether the values it acts on are right — a
  fix that corrects the site while leaving a wrong input upstream still ships
  the defect (e.g. a safeguard that fires correctly on a mis-computed input).
- **Impact scope:** what else is affected
- **Classification:** design flaw vs. implementation error

If the bug reveals a **DESIGN FLAW** that requires architecture changes:
- Document the finding
- The pipeline will automatically run through the full planning cycle
  (discovery → architecture → stories) to plan the fix properly
- Route to `discovery.md` instead of creating a fix story here

If the bug is an **IMPLEMENTATION ERROR**: proceed with fix planning.

**Falsification ladder.** For each architectural layer that the bug
could plausibly originate from, the investigation MUST document why
that layer IS or IS NOT the root cause, with evidence (query result,
code trace, or test output). "Likely cause at layer X" without
evidence ruling out other layers is insufficient. Violation: gate
fails on incomplete falsification.

**Revert-control completeness.** "Root cause identified" is a
classification, not a proof the fix is complete. The null hypothesis the
fix must rule out is: what degenerate or incomplete fix would still earn
the root-cause label while leaving part of the original defect live?
Prove it with a control — revert the fix, confirm the ORIGINAL symptom
returns UNCHANGED IN SHAPE, then re-apply. The revert result is required
evidence in the fix story (`reverted at <sha>, original symptom <X>
reproduced in shape, re-applied`); its absence fails the gate exactly as
an incomplete falsification ladder does. Ties to the falsification ladder
above: that proves the cause is correctly LOCATED, this proves the fix is
COMPLETE.

### 2b. Operator Relief

**When the investigation found relief the operator can apply WITHOUT a
deploy — a config value, a restart, an existing endpoint or admin action, a
feature flag — put it to the operator BEFORE section 3**:
**apply now** / **wait for the fix**, each stating its effect and the value it
leaves in force. Mark the option the lead recommends `(Recommended)` and put it
first, **apply now** unless the lead recommends waiting; when the relief sets
or relaxes a config value or any other operator-owned value in SKILL.md Rule
11(a)'s list, the operator still decides it. Cite the investigation finding
the relief rests on by `path:line`.
State the relief's limit in the question; a stopgap that only buys time is
still asked. Ask it now: if another question is due in the same turn, send
both together, and never hold this
one back for another. Ask once per relief, and set NO pause flag (SKILL.md
Rule 3(a)).

**The question does not hold the pipeline.** File it as an open `OPERATOR_DECISION` entry, end the
reply on a final line opening `Operator action:` that names the act, and go on with section 3. The
operator performs the act, so it never goes on the timed route.

If none exists, record `operator relief: none found` in the analysis and
continue.

**The lead cannot apply the relief, so nothing substitutes for asking.** It is
never written into a story as a substitute for the question, and never recorded
in the analysis as an autonomous Rule 12 Tier 2 decision. The question is not
held back behind any review between section 2 and section 3, §2c included.

### 2c. Adversarial verification of the root-cause claim

**The root-cause claim gets an adversarial pass before section 3.** Dispatch ONE
`adversary` (Agent tool, bound to `.claude/team-roles/adversary.md` per SKILL.md
Rule 19) to run `/bmad-review lenses=adversarial` on
`_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md`, one-shot and `mode: subagent`, with the lens
run inline in the adversary's own context and no per-lens subagent; the review's plan is
auto-approved, never an operator question. It targets the SOUNDNESS of the root cause:
- For each falsification-ladder rung, does the evidence rule the layer out?
- Is a layer missing from the ladder?
- Does the evidence fit another cause equally well, and what observation would
  discriminate between them?
- Is the defect placed where it is observed rather than where the wrong value is
  produced?

It writes findings to `_bmad-output/planning-artifacts/bug-analysis-oneshot-<bug-slug>.md`.
The file carries a `SKILL_INVOCATION_PROVENANCE v1` block with
`skill: bmad-review` plus `lens: adversarial`, `mode: subagent`, `artifact:` naming
`_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md`, and the three `findings_*` counts
— and **no `verdict`**, which a one-shot never stamps.

**Dispose of every CRITICAL and MAJOR before section 3**, by amending
`bug-analysis-<bug-slug>.md` or by recording the counter-evidence in the fix story. An
assertion without evidence is not a disposition.

**A one-shot finding that yields relief the operator can apply** — an existing
endpoint or admin action that turns the fix into an operator action — goes to the
operator through section 2b's question WHEN IT IS FOUND, not after the disposition.

### 3. Create Fix Story

Create a bug-fix story in `_bmad-output/planning-artifacts/s<N>/stories/`:
- Source Requirements section quoting the bug report verbatim
- Root cause description, in a root-cause section that cites
  `_bmad-output/planning-artifacts/bug-analysis-<bug-slug>.md` by that full path
- Fix approach
- Acceptance criteria (what "fixed" looks like)
- Regression scope (existing tests, new tests needed)
- `id: S<N>-<epic>.<story>` in its frontmatter and a `## Strategy Test IDs` heading, both before the
  story's first stamp, when the fix is folded into a sprint
- its acceptance criteria as `- **AC<n>` lines under one `## Acceptance Criteria` heading, when the fix is
  folded into a sprint
- `capabilities:` naming the capability the fix changes, when the fix is folded
  into a sprint whose `pipeline_variant` runs an architecture step (section 4
  dispatches that capability's architect)

**If the user specified a particular fix approach or scope, preserve it
(Rule 13). Do not substitute a different approach.**

One investigation can produce several fix stories. Each one cites the same
`bug-analysis-<bug-slug>.md`. When the last one is written, close the `Open Items` line as
section 0 spells it.

### 4. Validation

Dispatch ONE `adversary` (Agent tool, bound to `.claude/team-roles/adversary.md`
per SKILL.md Rule 19) to run `/bmad-review lenses=adversarial` on the fix story, which is
one document. A bmad one-shot stamps no `sections:` lines, so no section join exists for it
and it is one agent. The lens runs inline in the adversary's own context, with no per-lens
subagent, and the review's plan is auto-approved, never an operator question.
**ONE-SHOT — the bmad skill is correct here and stays** (no loop, no verdict, no
counted exit condition; the skill's ≥10 floor buys a cynical sweep and costs
nothing). The native `adversary` review is for CONVERGENCE cycles only.
- Is it the right fix or just a patch?
- Will it introduce regressions?
- Is test coverage sufficient?
- **Source fidelity pass:** Does the story address the specific issue
  described? Does the fix approach match what was requested?
- **Architecture fidelity:** does the story's `capabilities:` name the
  capability that the files it changes implement?

It writes findings to `_bmad-output/planning-artifacts/s<N>/bug-fix-oneshot-<slug>.md`,
where `<slug>` is the fix story's own slug, so each bug in a sprint has its own
one-shot. The file carries a `SKILL_INVOCATION_PROVENANCE v1` block with
`skill: bmad-review` plus `lens: adversarial`, `mode: subagent`, `artifact:` naming
the fix story, and the three `findings_*` counts — and **no `verdict`**, which a
one-shot never stamps. That `artifact:` line is what routes the story to Check
17's bug-fix arm. The path must not carry an `-adversarial-p<M>` suffix: Check 24
globs that prefix and a verdict-less pass swept into a series fails rung A.

`<slug>` names the fix story. It is never the investigation's `<bug-slug>`.

Apply all improvements through the **Adversarial repair dispatch** sub-routine
(`_gate-procedures.md`), which sets the remediator count and any section sharding (Rule 28,
"Split dispatch": sections axis, or serial exception 4 when `part map`
reports the fix story SERIAL). The remediators apply the edits and append the changelog to
the story. The lead owns the disposition, not
the edit.

**A one-shot finding that yields relief the operator can apply** — an existing
endpoint or admin action that turns the fix into an operator action — goes to the
operator through section 2b's question WHEN IT IS FOUND, not after the disposition.

**Fold architecture dispatch.** When the fix story is FOLDED into a sprint (by
`stories-test-strategy.md` §3a or `route-fresh-start.md` Step 4) and that sprint's
`pipeline_variant` runs an architecture step in `route.md`'s variant table, the
sprint's architecture assessment predates the fold and says nothing about it.
After the remediation above lands (serial exception 3: it reads the repaired story), dispatch ONE `architect` (Agent tool, bound to
`.claude/team-roles/architect.md` per SKILL.md Rule 19) over the fix story and
the files it changes. The architect:
1. Runs `/bmad-review lenses=adversarial` on the fix story, scoped to
   architecture fidelity: does the change stay inside the sprint's existing ADs
   and component boundaries, and does the story's `capabilities:` name the
   capability the changed files implement. The lens runs inline in the architect's
   own context, with no per-lens subagent, and the review's plan is auto-approved.
2. Dispositions that capability from what the review found: an AD extension
   binding it, or a `- **No-AD:** CAP-<n> — REASON: …` line.
3. Writes the residue
   `_bmad-output/planning-artifacts/s<N>/fold-architecture-<slug>.md` (the same
   `<slug>` as the one-shot), carrying its review's findings and one
   `SKILL_INVOCATION_PROVENANCE v1` block with these fields:
   - `skill: bmad-review` plus `lens: adversarial`, the skill and lens step 1 ran;
   - `invoked_at:` when it ran, ISO 8601 UTC;
   - `tool_use_id:` the id of the Agent dispatch that spawned the architect, never
     the Skill call's id, because the gate joins it to that dispatch's spawn-ledger
     row;
   - `mode: subagent`;
   - `lead_role: bug-investigation.md`;
   - `artifact:` the fix story's path, exactly as the one-shot's `artifact:` spells it;
   - `findings_critical:`, `findings_major:`, `findings_minor:`, the review's counts;
   - no `verdict`, because this is a one-shot.

Check 17's fold architecture gate reads the residue. The lead does not author the
disposition for a folded capability. The gate proves that an architect was
dispatched in this sprint after the one-shot and that no other fold residue
cites the same dispatch. It does not prove the disposition text came from that
architect, and an unrelated architect dispatch later in the sprint also
satisfies it.

**A folded capability that needs a new architecture decision gets it from this dispatch.** The
architect's step 2 writes the `AD-<n>` that binds it, or the `No-AD` line, into
`ARCHITECTURE-SPINE.md`. Check 17's fold architecture gate reads the residue, and Check 30's
`Binds`/`No-AD` join reads the spine.

**Then stamp the story — MECHANICALLY, never by hand.** Check 17's bug-fix
story-readiness gate requires a `SKILL_INVOCATION_PROVENANCE` block on the story
itself, and nothing else writes one. Run:

`scripts/ai-dlc/go/ai-dlc provenance stamp --terminal _bmad-output/planning-artifacts/s<N>/bug-fix-oneshot-<slug>.md --profile bug-story-provenance --tool-use-id <toolu_...> <story-file>`

`<toolu_...>` is the `tool_use_id` of the one-shot adversary's row in `_bmad-output/spawn-ledger.jsonl`, the row whose
`tool_use_id` is the `toolUseId` in `agent-<agentId>.meta.json` (`_gate-procedures.md`, "Bounded-join beat"). The
adversary wrote `NOT_ACCESSIBLE`, which the stamp refuses; the stamp writes the id into the one-shot too, where Check
17's fold architecture gate joins it to that row.

`--profile bug-story-provenance` is load-bearing: the default profile pins the
convergence skill and demands `verdict: EXIT_CONDITION_MET`, so it refuses every
bug story by construction. You author nothing; the gate's `--check` re-derives
the same block and fails on any drift.

**Direct fold: run the gate arms now, before any dev dispatch.** When this
section runs for `route-fresh-start.md` Step 4's direct fold, sections 5 and 6 are skipped,
so no gate follows before the dev writes into the story. Right after the stamp
above, run Check 17's "Bug-fix story readiness gate (bug-investigation)" bullet
on the story, both halves including the CROSS-CHECK, and Check 17's "Fold
architecture gate (bug-investigation)" bullet, each exactly as that bullet
spells its commands. Type none of them here and run nothing else on the
residue. Every command must exit 0 before a dev is dispatched on the story.
This is the last point at which the story's bytes are the ones the stamp
hashed; the later implementation gates run only Check 17's "Implementation
gate, declared folded bug-fix stories (implementation)" bullet, which omits
the cross-check.

### 5. Sprint Setup

Run `/bmad-sprint-planning intent=readiness` and do not create or modify sprint-status.yaml.
It is the readiness gate for the single-story sprint. State both at the call: the skill's full
flow generates the tracking file after a PASS, and only the `readiness` intent stops at the
verdict. A CONCERNS or FAIL verdict is a finding, never an operator question: route each finding to
the `pm` or the `architect`, role-bound per Rule 19, then re-invoke ONCE after they land; a second CONCERNS or FAIL verdict is a HARD_BLOCK the lead routes.

The lead, not `/bmad-sprint-planning`, writes the sprint into the sprint-status yaml, by these calls
and never by hand. Each call writes every canonical copy:

1. Once: `scripts/ai-dlc/go/ai-dlc sprint set --planned-close <YYYY-MM-DDTHH:MM:SSZ>`, the time in UTC.
2. Once for each story file of the sprint: `scripts/ai-dlc/go/ai-dlc sprint set --story <story file> --add`.

When a call is refused, run the command it prints, or fix what it names and run the call again.

### 6. Gate Validation and Proceed

Run gate validation [implementation] (`gate-validation.md`) through the gate program, in this order:

1. Run the script arms that the call of item 2 does not run, each exactly as
   `gate-validation.md` spells it: Check 4's placeholder scan, Check 7's artifact consistency,
   Check 16's stub audit, Check 5's
   `sprint check` and `sprint derive --check`, Check 17's "Bug-fix story
   readiness gate (bug-investigation)" and "Fold architecture gate (bug-investigation)" bullets,
   and Check 22's `check spawn-ledger` run. A result that check's text calls a FAIL is a
   **Gate Failure** now, before any nonce exists.
2. Run `scripts/ai-dlc/go/ai-dlc gate arms --gate bug-investigation --sprint <N> --step bug-investigation.md --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`,
   where `<N>` is the `sprint_id` line of `_bmad-output/pipeline-snapshot.md`. It runs the
   gate's script rows, mints `gate_nonce`, opens the checkpoint and writes
   the adjudicator worklist its `ADJUDICATE <worklist> nonce=<n>` line names. Exit 1 is a
   **Gate Failure**.
3. Dispatch the `gate-adjudicator` against that worklist through `_gate-procedures.md`
   "Gate-adjudication dispatch", with a brief that carries no `story:` line, and join its verdict.
4. Record the lead rows `gate arms` printed on its `LEAD-ROWS:` line with
   `scripts/ai-dlc/go/ai-dlc record checkpoint put --nonce <gate_nonce> <check-id> <PASS|FAIL|SKIP>`.
5. Run `scripts/ai-dlc/go/ai-dlc gate close --gate bug-investigation --nonce <gate_nonce> --sprint <N> --step bug-investigation.md --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`.
   It does Checks 26, 14, 12 and 15 and the checkpoint close.

**A FAIL on a check the next step does not consume routes now and repairs
in parallel.** On any FAIL, before routing:

1. For each FAILing check, name the artifacts its remediation writes.
2. Dispatch the repair for every FAILing check through the **Adversarial
   repair dispatch** sub-routine (`_gate-procedures.md`), backgrounded.
3. Route below in the SAME message as that dispatch when no FAILing
   check's remediation writes an artifact the next step reads. A check
   whose remediation writes only the gate log, the snapshot, the spawn
   ledger, or a role contract writes nothing a story dev reads. A FAIL on
   story content or on acceptance criteria writes what the dev reads, and
   holds the routing until it PASSes.
4. Re-run gate validation when the repair lands. No story lands and the
   sprint does not complete until the entering gate PASSes.

Then:

If design flaw detected, keep the `Open Items` line open. Name the analysis path in the discovery
analyst's brief, and close the line once the discovery artifact cites that path (section 0):
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/discovery.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)

If implementation error:
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/implementation.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
