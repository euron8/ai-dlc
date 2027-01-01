---
name: retro
description: Sprint retrospective — agent runs autonomously, human comments before close
nextStepFile: STOP
---
<!-- STEP_LOADED_TOKEN: retro -->

# Retrospective (Phase 5)

**Purpose:** Review the sprint, extract lessons, apply process
improvements. The agent runs the retro autonomously. The human gets
a chance to comment or ask questions before it closes.

**Step entry.** The first action of this step, before any other read or command, is:
`scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file retro.md 'Pipeline Position'`.

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step retro.md#<value> 'Pipeline Position'` to the `scripts/ai-dlc/go/ai-dlc snapshot update` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `2` | 2. Party Mode Retro | join the party-mode deliverable named in the snapshot's teammate rows; the close-out gather (§4a) is dispatched beside the party seats, after the last PVC disposition, and reads the layer-entry audit from deploy-validate's record |
| `3` | 3. Write Retro Document | open the retro document written so far in `offset`/`limit` chunks of at most 16 KB and finish its missing sections |
| `4` | 4. Apply Process Improvements | read Open Items for the improvements applied so far and apply the rest |
| `4a` | 4a. Close-Out Sweep | read the sweep rows written so far and continue at the first unswept item |
| `4b` | 4b. Operator-steerability audit, then flow-log rotation (Rule 29 / Rule 25(c)) | read the audit results the retro document carries and run the parts not recorded there, then the rotations not done yet; then enter `5b` |
| `5b` | 5b. Append Audit-Anchor SHA | append the audit anchor when `_bmad-output/audit-anchors.md` has no entry for this sprint; then enter `5c` |
| `5c` | 5c. Pre-Commit Validation Gate | re-run the pre-commit validators named in that section before any commit |
| `6` | 6. Commit, Push, and PR | check `git status` and `git log` for the commit and push, then resume at the first part not done; section 5, Human Commentary, comes next: enter `5` |
| `5` | 5. Human Commentary | announce the PR with that section's words if that is not done, keep any reply for `retro finish` as the section says, and enter `7` without waiting |
| `7` | 7. Merge and Next-Sprint Handoff | check the PR state with `gh pr view` before merging |

## EXECUTION SEQUENCE

### 1. Context Loading

Substitute `<sprint-branch>` with the sprint's own branch (the one deploy-validate
committed to) and `<N>` with the sprint number, and run, from the repository root:

```bash
scripts/ai-dlc/go/ai-dlc retro open <sprint-branch> <N>
```

`retro open` cuts `ai-dlc/retro/sprint-<N>` from `origin/main`
(the name MUST contain `sprint-<N>`; `check mandatory-rules` expects it) and
carries onto it every sprint commit made after the sprint PR's head; it never moves local `main`. The PR head comes from the
sprint-merge record `_bmad-output/implementation-artifacts/s<N>/sprint-pr-merge.txt`
that deploy-validate Step 2 commits (`<PR number> <PR head sha> <squash sha>`); a sprint with no record
derives it by tree match, then by one `gh pr list`. The command owns every refusal and prints one
`CARRY:` line, except when it could not finish (exit 2). It writes no snapshot and files no escalation (the Tier 1 filing on a
`HARD_BLOCK` line is the lead's). It writes state-dir files only through the bookkeeping commit, which
commits every tracked change under the state dir, a gate-log change included. The carry moves sprint
commits as they are, whatever files they touch.

**Both landing commands refuse before the checkout when a file sits on disk at a path the trunk
would write.** `git checkout main && git merge --ff-only origin/main` overwrites an IGNORED file
at a path that `main` or `origin/main` tracks and `HEAD` does not, and exits 0. `retro open` and
`retro land` therefore print an `ON-DISK <path>` line for each such path under a
`HARD_BLOCK on-disk` line and move nothing.

**Tracked dirt under the state dir is committed on the sprint branch, and other tracked dirt that
the trunk changes is refused.** First, any tracked change (working tree or index) at a path `origin/main`
changes prints a `DIRTY <path>` line under a `HARD_BLOCK dirty` line, and nothing moves; a path under
`_bmad-output/` is exempt only when HEAD is the sprint branch. Then, with HEAD
on the sprint branch, `retro open` commits every tracked change under the state dir as one commit
`chore(s<N>): bookkeeping before retro carry`, prints `BOOKKEEPING <sha> <k> path(s)`, and the carry
takes that commit onto the retro branch.

**Every `CARRY:` line is one of seven outcomes, and six of them STOP.** Exit 0 (a count or `none`)
continues to the next paragraph. Otherwise act on the word after `HARD_BLOCK`. `on-disk`, `dirty` and `landing` STOP and file nothing: on `HARD_BLOCK on-disk` or
`HARD_BLOCK dirty` nothing moved; move each `ON-DISK` path aside, commit each `DIRTY` path on the
sprint branch (never stash), and re-run the command; on `HARD_BLOCK landing` the bookkeeping commit or
the retro branch cut failed and no pick ran, and a bookkeeping commit already made stays on the
sprint branch, named in the line; resolve the git error the line names and re-run the
command. An exit 2 with no `CARRY:` line STOPs too and files nothing: resolve the error it names; when it says the
retro branch is cut, check out the sprint branch and delete that retro branch; then re-run the command. On
`HARD_BLOCK unresolved`, `HARD_BLOCK underivable` or `HARD_BLOCK conflict`, file a Tier 1
`HARD_BLOCK` in `docs/escalations/pending.md` carrying the line verbatim, and the retro STOPS. On
`underivable` the operator supplies the sprint PR's head and merge commit
(`gh pr view <sprint-PR> --json headRefOid,mergeCommit`); the lead accepts it when the PR head is an
ancestor of the sprint tip, OR when the merge commit equals the newest first-parent ancestor of the
sprint tip that is on `origin/main` (the re-pointed state; the two shas are the operator's to supply and never go on the timed route), and then runs
`git cherry-pick --no-merges <sprint-tip> --not <pr-head> origin/main` on the retro branch. Never
continue past a HARD_BLOCK line on a branch that holds only the trunk.

Step 1 leaves local `main` where it was; `retro land` fast-forwards it in 7a-post.

**Analyst dispatch binding — read once, applies to every dispatch in this
file.** Where a step below says "dispatch an `analyst`", it means: the Agent
tool, bound to the analyst role file `.claude/team-roles/analyst.md` per
SKILL.md Rule 19 — both bindings, `model`, and the standing role-contract Read
line only when the dispatch does not select the role's rendered definition. The subagent writes its artifact and returns only
`{artifact_path, summary, gaps}`, and its gaps are also in the `## Gaps` section of the artifact, except where a dispatch names a carrier: there the gaps go in the carrier and not in the artifact; an absent artifact at the brief's path is
non-delivery → the lead re-dispatches. Every dispatch is conditional on
`planning_offload: on` (the default); with it `off`, the lead does that read
inline. Per SKILL.md Rule 24.

Run auto-handoff evaluation at `Seam E` with the label
`retro Step 1 pre-flight` (see `_gate-procedures.md` \"Auto-handoff
evaluation\"). If evaluation returns FIRE, the session ends;
otherwise continue to Step 2.

### 2. Party Mode Retro

Execute all sub-skills back-to-back without pausing for human input
between them.

**Start the Step 4a close-out gather in this step.** Dispatch the 4a gather (Dispatch B) in the
background in the same turn that spawns the party seats; it needs no transcript, and Step 3 reads its
tables.

**Invoke `/bmad-party-mode --mode subagent --non-interactive` via the Skill tool.**
The Skill invocation
IS the satisfier for this step — role-playing the test architect/QA/dev
perspectives inline in the retro doc without invoking the
Skill is a Rule 20 violation per SKILL.md, regardless of how
well-formed the output appears. This is non-negotiable.
Each agent MUST be spawned as a real subagent for independent perspective. Solo mode (roleplaying agents inline) is forbidden.
**The flags are what make that true — the sub-skill's own default is solo.**
SKILL.md Rule 20 (i) owns why; pass both, every time.

**Three seats only: test architect, QA, dev.** Pass the Rule 20 role-manifest preamble so each
seat Reads and debates from its `.claude/team-roles/<role>.md` (test architect→`tea.md`,
QA→`qa.md`, dev→`dev.md`). PM, Architect and SM are not seated. Brief every seat with the lead's
facts sheet: every changed item of the sprint (stories, review findings, gate results,
escalations), drawn from the sprint artifacts. Label each seat's lines with both its emoji icon and
its `Name (Role):` prefix from `PERSONA_MARKERS`.

The seats cover:
- Walk through every story's journey from plan to merge
- What worked well in the pipeline
- What caused friction or rework
- Where requirements drifted (check LOCKED_REQUIREMENTS fidelity)
- Where evidence requirements caught issues vs where they were missed
- Process improvements to propose

**Mandatory artifacts from this step (all three):**

1. **Skill invocation evidence.** The `/bmad-party-mode` Skill tool
   call must occur in the lead's own conversation. A `SKILL_INVOCATION_PROVENANCE v1`
   block (schema in `.claude/schemas/provenance-block.json`) is written to the retro doc
   citing the invocation's `tool_use_id`, `invoked_at` timestamp,
   `mode` (always `subagent` — solo is rejected by
   `provenance check`), and `transcript_path`.

2. **Transcript file commit.** The party-mode transcript (all agent
   responses in full, not summarized) is committed to
   `_bmad-output/party-mode-transcripts/s<N>/retro.md`. This
   file is the byte-for-byte authoritative record; the retro doc's
   "Agent findings" section in Step 3 summarizes but does not
   replace it.

3. **Provenance block cites transcript@sha.** The provenance block's
   `transcript_path` field uses the `path@<sha>` format where
   `<sha>` is the **commit** SHA of the commit that added the transcript
   — NOT the blob SHA. `check retro-evidence` resolves the
   citation with `git cat-file -p "${sha}:<path>"`, and that syntax takes a
   tree-ish: handed a blob it exits `fatal: path '<path>' exists on disk,
   but not in '<sha>'`. It then enforces byte-match between the cited
   SHA's content and the file on HEAD. The block and the document's text cite
   the same transcript: a block that cites another is `BLOCK_CITATION`.

**Author the transcript to pass on the first commit — do not backfill.**
`check retro-evidence` enforces a shape floor and
`provenance check` a provenance format, both at the Step-5c gate.
Discovering those there and patching the transcript afterward re-invalidates
the cited commit SHA (forcing a re-cite) and often triggers a provenance
reformat — a multi-commit loop repeated every sprint. Prevent it by satisfying
both at authoring time and committing in this order:

1. **Shape the transcript to the floor before committing it.** It MUST clear
   `check retro-evidence`'s floor — that check is the single source of
   the thresholds (do NOT restate the numbers here, where they can drift):
   at least its required count of distinct persona markers, at least its
   required count of distinct canonical `Phase N` labels (from its
   phase-label allow-list), and its minimum character count. Committing the
   full agent responses verbatim (not summaries) clears all three.

   **BOTH COUNTS ARE OVER FIXED VOCABULARIES, NOT OVER "how many personas spoke".**
   A transcript with every persona present and every phase covered scores ZERO on
   both floors if it labels them in its own words — `## PM`, `## Dev`, `## TEA` and
   ungrouped sections are the shape that fails. The markers are literal strings:
   emoji persona icons or `Name (Role):` prefixes, and `Phase N` headings.

   **Read the two lists before authoring, from the one file that owns them** —
   the persona markers and phase labels in `scripts/ai-dlc/go/internal/checks/close_retro_decide.go`. They are
   not restated here for the same reason the numbers are not: a second copy drifts.
   The validator's own FLOOR_PERSONAS and FLOOR_PHASES failures print the accepted
   set in full, so a run that fails tells you exactly what would have counted —
   but running it to discover the vocabulary costs a commit, which is what reading
   the lists first avoids.
2. **Commit the transcript as its own commit first**, then read back that
   COMMIT's SHA: `git rev-parse HEAD`. Not `git rev-parse HEAD:<path>` — that
   returns the BLOB sha, which is exactly the citation the validator rejects.
   Committing the transcript alone
   is what makes `HEAD` name it unambiguously.
3. **Write the `SKILL_INVOCATION_PROVENANCE v1` block once**, citing that SHA. Copy the
   envelope below exactly — the delimiters are what the parser reads, and a block in a ```
   fence is scored as no block at all. Get it right the first time; a reformat pass is the
   same wasted loop as a re-cite.

<!-- BEGIN GENERATED: provenance-block/retro-party-mode — source: .claude/schemas/provenance-block.json; do not edit by hand -->
```
<!-- SKILL_INVOCATION_PROVENANCE v1
skill: bmad-party-mode                      # the evaluation that ACTUALLY RAN. Naming one you did not invoke is a forged block.
invoked_at: <ISO 8601 UTC, to the second>   # Check 24 orders the pass series on this. Ambiguity here reorders the cycle.
tool_use_id: <NOT_ACCESSIBLE as a dispatched adversary, sharded or not; a lead that made the call itself, that call's toolu_... id> # a dispatched ADVERSARY, sharded or not, writes the literal NOT_ACCESSIBLE, never an id it was told or guessed: it cannot know its own dispatch id. The merge derives each shard's id from the harness records and refuses a real-shaped id that differs. A LEAD that made the Skill/Agent call itself writes that call's id. CHECKED FOR SHAPE ONLY — nothing verifies it against a transcript, so it is not proof the evaluation ran.
mode: subagent                              # never solo.
lead_role: <the step file that invoked or dispatched the evaluation> # which step owns this pass.
transcript_path: <_bmad-output/party-mode-transcripts/s<N>/retro.md@<sha>> # required for retro party-mode; byte-matched by ai-dlc check retro-evidence.
findings_critical: <int>                    # the residue the verdict is adjudicated against. Required of EVERY known evaluation, not only verdict-bearing ones — see rules.counts_always.
findings_major: <int>                       # omit it and the stall rung goes silent for the ENTIRE series.
findings_minor: <int>                       # the nitpick bucket. Does not block the exit condition.
SKILL_INVOCATION_PROVENANCE_END -->
```
<!-- END GENERATED: provenance-block -->

4. **Never edit the transcript after citing its SHA.** Any byte change makes the
   cited SHA stale and forces steps 2–3 again. If the transcript is wrong, fix
   it before step 2, not after step 3.

Local enforcement runs in Step 5c (pre-commit validation gate) and is
authoritative. CI enforcement is conditional: a consumer that ships
`.github/workflows/validate-retro-compliance.yml` re-runs the same checks
on the retro PR; a consumer with no `.github/workflows/`
directory runs them locally only.

### 3. Write Retro Document

**The lead writes the retro document inline from the sprint corpus**: sprint stories in
`_bmad-output/planning-artifacts/s<N>/stories/`, code reviews in `docs/reviews/`, the gate log
`_bmad-output/implementation-artifacts/gate-log.md`, the escalation log `docs/escalations/pending.md`,
`sprint-status.yaml`, the context-mode protection log `_bmad-output/context-mode-protection-log.md`
(if it exists), the Step 4a gather tables, and the facts sheet from Step 2.

Read also what route-fresh-start.md Step 1a rotated out of a live log since the sprint `s<N-1>`,
the one that closed before this one:
- `_bmad-output/implementation-artifacts/s<N-1>/context-mode-protection-log-archive-*.md`, whole.
- `_bmad-output/implementation-artifacts/s<N-1>/compaction-log-archive-*.md`: the number of entries,
  and each entry that says `recovery_injected: no`.
- `_bmad-output/implementation-artifacts/s<N-1>/gate-log-archive-*.md`: each section headed
  `## Gate Log: Sprint <N>`, this sprint's own.

Read each archive's span from its first line; Step 4b's rule for a first line that is no span line
holds here too.

When that sprint had no retro, read in the slots Step 4b names for the flow log, and take
`<log>-archive.md` beside the numbered files in each slot of a sprint with no retro. In the gate logs
there read also, for every sprint since the last one that had a retro, the `## Gate Log:` headings and
each section that holds a FAIL or FAIL_WAIVED row.

Read this sprint's own gate entries that were archived before its close:
`_bmad-output/implementation-artifacts/s<N>/gate-log-archive.md` and
`_bmad-output/implementation-artifacts/s<N>/gate-log-archive-*.md`.

**One analyst shard stays: the party-mode transcript.** Dispatch one `analyst` (Rule 24) to read the
committed party-mode transcript from Step 2 and draft the Agent-findings summary with a finding-class
per pass (`templates/retro-finding-class-tracking.md`), written to
`_bmad-output/retro-artifacts/s<N>/retro-draft.md`. Its gaps go in the carrier
`_bmad-output/retro-artifacts/s<N>/retro-gaps.md`, never in the draft: the carrier holds a `## Gaps`
section (`none` when there are none), the lead reads it, and no retro doc carries a `## Gaps`
section. The brief names both paths, and both go into the `scripts/ai-dlc/go/ai-dlc round wait`
call; a missing carrier is non-delivery exactly as a missing draft is. Two hard constraints:
- The Agent-findings summary MUST cite the existing `transcript_path:
  path@<sha>` verbatim and summarize that already-byte-cited transcript.
  It NEVER re-derives party-mode findings from scratch (that path is
  solo-mode-by-proxy, a Rule 20 violation).
- The analyst NEVER writes a `SKILL_INVOCATION_PROVENANCE` block (Rule
  24: the analyst produces inputs, not validated outputs; the provenance
  block stays the lead's, written in Step 2 / verified in Step 5c).

Every other section, the descriptive ones included, is lead-authored inline: the sprint summary,
`hard_block_count` + `hard_block_class[]`, "specific, actionable improvements," "improvement
routing," and the Step-4 5-layer enforcement decisions. The lead assembles the analyst's summary and
its own sections into the final retro doc.


Write the retro to `docs/retro/s<N>/retro.md` with:
- Sprint summary (planned vs delivered, rework cycles, autonomous decisions)
- `hard_block_count` (integer): total HARD_BLOCKs encountered this sprint
- `hard_block_class[]`: list of HARD_BLOCK classifications (e.g., requirement-divergence, scope-conflict, infra-outage)
- Agent findings (from party mode)
  with finding-class per pass (see templates/retro-finding-class-tracking.md)
- Specific, actionable improvements
- Improvement routing: which improvements update CLAUDE.md, team roles, or pipeline steps

Retro findings asserting infrastructure topology MUST cite the
IaC source file and line (Terraform, CDK, CloudFormation, Docker
Compose, or equivalent). Agent consensus is not evidence of
topology shape. Any analyst-drafted finding asserting topology MUST
carry the IaC `file:line` citation in the draft; the lead validates the
citation before the finding lands. The analyst surfaces the citation —
it never substitutes agent consensus for it.

### 4. Apply Process Improvements

**FIRST, ROUTE THE FINDING. Team role files and pipeline step files are
AI/DLC's own machinery, not yours.** Editing them here is erased by the
next `/ai-dlc-update` and reaches no upstream reader, so for every
improvement below, run:

```
scripts/ai-dlc/go/ai-dlc paths core <path>   # 0 = AI/DLC's, 1 = yours
```

It answers about the PATH and does not require a file to be there — the
manifest claims whole namespaces, so a name nobody has created yet still
answers 0. A proposal, a renamed path and a prose wildcard all answer 0 and
route differently. `.claude/rules/upstream-routing.md` carries the branches.

Exit 0: file a push candidate in
`_bmad-output/ai-dlc-update/push-candidate-ledger.md` as
`PC-S<N>-<SLUG>`, naming the installed path and the derivation that shows
the defect. If you must also unblock this sprint, add an `overrides/` or
`extensions/` entry AND a carry-over item to remove it — never edit the
AI/DLC file, and never file the defect as a carry-over item alone.

Exit 1: it is yours; apply it as below.

`.claude/rules/upstream-routing.md` carries the full test, the both-sides
case, and what a push candidate must contain.

For the improvements that came back exit 1 — CLAUDE.md, coding
conventions, and your own `overrides/` and `extensions/` entries, which
are how a role file's or step file's behaviour is changed here:

**For new hard requirements (non-deferrable rules, hard gates):**
Adding rule text to one file is not sufficient. Every new hard
requirement must be enforced at ALL applicable layers:
1. **Rule definition** — coding-conventions.md or CLAUDE.md (the rule itself)
2. **Gate validation** — gate-validation.md (structural check that fails
   the gate if the rule is violated)
3. **Dev checklist** — dev.md pre-submission checklist (evidence requirement)
4. **Code review severity** — code-reviewer.md mandatory severity
   classification (missing = Critical)
5. **QA validation** — qa.md validation checklist (reject if missing)

If a retro action item says "hard gate" or "non-deferrable," it MUST
be applied at all 5 layers. Applying it to only 1-2 layers makes it
advisory, not structural.

**For advisory improvements (best practices, conventions):**
- Apply the change to the relevant file(s)

**For all improvements:**
- Document what was changed and why in the retro doc
- List which files were modified and which enforcement layers were added

**Rule text authoring:**
Follow SKILL.md Rule 18. Rules must be imperative or MUST/MUST NOT/SHALL,
state the enforcement consequence inline, and contain no origin narrative.
The WHY of each improvement goes in the commit message below, not in the
rule file.

#### Rule file audit (every retro)

**Ordering is load-bearing.** This audit MUST see post-improvement file
state, so it runs only after the "apply process improvements" edits
above land (§2 blocker 1) and before the Step-5c audit commit.

Detection is mechanical and is not dispatched. Run:

    scripts/ai-dlc/go/ai-dlc check rule-files --fail-on local

The check owns the scan corpus and the detection regexes — neither is
restated here, where they would drift from the thing that runs. It reports
six scans: narrative drift (Class 1), an incomplete Rule 26(c) triple
(Class 1b), rule weakness (Class 2), complexity accretion (Class 3),
relocation-pointer resolution, and path-filter dormancy. Exit 0 = every
mechanized scan clean; exit 1 = findings; exit 2 = the scan could not be
performed, which is never a pass.

**`--fail-on local`, and the reason is Rule 27.** Every finding prints with
its owner — `[core]` or `[local]` — and the exit code counts only the local
half. A finding in a core-manifest-owned file is NOT yours to disposition:
the decision tree below ends in editing a rule file, and on a core path the
next `apply` restores it, so that work is destroyed by design. Route those
upstream (§ below) instead of rewriting them. **An UNRESOLVED owner counts
as local and fails**, because a resolver that cannot answer must never be
able to acquit a whole tree.

**This is not a quieter audit.** The core half still prints, enumerated, at
the same volume; only what sets the exit code changed. If you find yourself
re-running to see whether a core finding "cleared", it did not — nothing you
do here can clear it.

**A `[core]` finding is a push candidate, and that is its disposition.** The
owner tag comes from the same `paths core` call
`.claude/rules/upstream-routing.md` already prescribes as the routing test, so
the audit has done that lookup for you: file the finding in
`_bmad-output/ai-dlc-update/push-candidate-ledger.md` per that rule. Do not
open a carry-over item for it, and do not rewrite the file.

**Class 3 always reports `DID-NOT-RUN`, and that is correct.** Complexity
accretion needs each gate's catch/false-positive history since introduction,
which no static scan holds. It is the lead's, every retro: for each gate,
check, hook, guard, or rule added in a prior sprint, confirm it carries the
Rule 26(c) contract (concrete failure caught, false-positive cost, removal
condition) and that its false positives since introduction do not exceed its
true catches. Record the tally per finding and propose removal or narrowing
as a process improvement — machinery is removed through the same Step 4
mechanism that added it.

**Presence is not exercise, and no scan above separates them.** In the same
pass, for each of those items, decide whether THIS sprint produced evidence it
fired: a gate log line naming it, a review finding citing it, a refused action,
or a change made to satisfy it. Derive that from the artifacts the sprint
already committed — gate logs, review findings, validator output — never from
recall. An item with no such evidence is UNEXERCISED, which is two states: its
subject did not arise this sprint, or nothing in the pipeline can reach it. Say
which. An unreachable item is a Step 4 improvement — wire it to a layer that
runs, narrow it to a subject that does arise, or remove it. Record the per-item
verdict under `## Rule File Audit` beside the accretion tally.

**The lead dispositions every LOCAL finding and authors every rewrite inline.**
Rule rewriting is a governance judgment expressed as text, tightly coupled
to disposition; routing the decided text-insertion to a dev is pure overhead
(Rule 26: no dispatch hop for a decision the lead already made). A `[core]`
finding is dispositioned by the routing above and never by the tree below —
its remedy is a file you may not edit. Per LOCAL finding:

- Is the text part of a rule statement (prescriptive/directive), or prose
  explaining how something works (descriptive)? Descriptive prose is exempt.
- For narrative drift: does the bare rule still make sense when the
  narrative is removed?
  - **Yes** → strip the narrative; the WHY goes to the audit commit message.
  - **No** → the rule is leaning on the story. Rewrite it hard (see
    Rule 18 style), or mark for removal and raise during Step 5 human
    commentary.
- For rule weakness: rewrite the rule using imperative or MUST/MUST NOT/SHALL.
  If the soft language was intentional (genuine advisory preference), the
  rule does not belong in rule files — move it to the retro doc as a lesson
  or remove it.
- A dangling pointer is a HARD_BLOCK: restore the target or correct the
  pointer before the Step 5c audit commit.
- A dormant CI job MUST get a remediation path, not a report: either cite an
  existing `schedule:` cron trigger that exercises it independent of path
  filters, or file a Sprint N+1 task to add a weekly one. A dormancy finding
  without remediation is narrative drift.

Record the verdicts in the `## Machine Audits` table (below), and the
dispositions — rules rewritten, rules marked for removal, accretion tallies —
under `## Rule File Audit`.

If the audit produced file changes, do NOT commit them yet — Step 5c
handles the audit commit as a separate commit before the main retro
commit in Step 6.

#### Resident-ordering scan (every retro)

Resident-context slimming relocates rule bodies out of `SKILL.md` into JIT
files. Pointer resolution is covered by `check rule-files` above. Two
further invariants MUST hold each retro; both are HARD_BLOCK on failure and
MUST be fixed before the Step 5c audit commit.

**1. The POST-COMPACT RECOVERY PROTOCOL fits inside the re-attach window.**
Claude Code re-attaches only the first ~5,000 tokens of `SKILL.md` after
compact, and a protocol truncated by the event it handles is worthless. Run:

    scripts/ai-dlc/go/ai-dlc check reattach-budget

It FAILS if the protocol's END offset exceeds the ceiling; a non-zero exit is
a hard audit failure. Its slack figure is measured against that ceiling, so it
is the headroom the next addition to `SKILL.md` actually has. Rules 21–26, INITIALIZATION, and
`## HANDOFF PROTOCOL -- TRIGGERS AND CONTEXT THRESHOLDS` are second-tier by
the file's own design ("may sit past the 5K boundary") and are NOT required
within the window.

**2. Every `GATE_MANIFEST` check ID resolves to a live check anchor, and
every check anchor is claimed by the manifest.** Gate-type slicing loads
checks by gate type; a manifest ID with no matching check, or a check with no
manifest claim, silently mis-slices a gate — it runs, reports PASS, and the
missing check never fires. Run:

    scripts/ai-dlc/go/ai-dlc check gate-manifest
    scripts/ai-dlc/go/ai-dlc gate check-table

`check gate-manifest` derives both directions from the manifest and hard-codes no check ID. It
resolves the RENDERED manifest, not core's: an `overrides/` entry shadowing the
manifest section supplies the table, and `extensions/` entries hooking this file
supply anchors. MISSING and ORPHAN must both be empty, and the `manifest source:`
line must name the layer the table actually came from. Exit 2 means the resolve
could not be performed (no anchors, no rows, no `universal` row, two overrides
each carrying a table, or an override that shadows the section away) and is never
a pass. `gate check-table` compares the gate table's rows with `gate-validation.md` and the enforcement map; each
disagreement is a finding and exits 1. Its exit 2 means it could not judge and is never a pass.

### Empirical gate validation

Every gate added via retro MUST be exercised on a green run within the next
PR that naturally touches the gate's enforcement domain. Absence of exercise
within that window fails the next retro. Shipping a gate wired to no workflow
trigger, or wired only to a workflow that does not run on any PR in the
exercise window, is the dormant-gate anti-pattern.

Enforcement: `scripts/ai-dlc/go/ai-dlc check ci-gates` scans `docs/retro/**/*.md`
for declared gate names and matches each against an enforcement surface; any
declared gate with no match is flagged as DORMANT and the run exits non-zero.
Retro authors MUST ship the gate's wiring in the same PR as the retro's gate
declaration, or cite the wiring PR that did.

**A consumer with no `.github/workflows/` MUST declare its surface, and doing
nothing is not the local option.** The check has two ways to adjudicate a gate
and a project needs at least one of them:

- `AI_DLC_CI_SURFACE` — the directory that actually holds the gates, when CI
  lives somewhere other than `.github/workflows/`.
- `AI_DLC_CI_ALIAS_TABLE` — a file of `gate|enforcer_id|enforcing_file|anchor`
  rows, for a project whose gates are enforced LOCALLY (a pre-push hook, a
  script). This path consults only the files the rows name, so it adjudicates
  in full with no CI directory present at all.

With neither, the run reports EXAMINED NOTHING (exit 1) and **prints
every declared gate name it could not check** — that inventory is the
deliverable in that case, and §4's unexercised-gate audit reads it.
Measured on the reference consumer before this was so: six unique gate
names declared across 14 retro files, none of them ever
enforcement-checked, because the validator returned before reading a
single retro and named nothing.

Declaration convention: when a retro adds a new CI gate, name it using the
canonical form `` CI gate `<gate-name>` `` (the gate name enclosed in
backticks, preceded by the literal phrase "CI gate"). This is the only form
the shallow detector harvests; gate names mentioned in free-form prose are
intentionally out of scope.

### 4a. Close-Out Sweep

Implementation is supposed to close upstream items inline as stories
transition to `done` (see `implementation.md` step 5). This sweep is
the backstop: it catches items that slipped past inline closure and
ensures no sprint ends with stale OPEN/IN_SPRINT state.

**Close-Out gather (Dispatch B).** Dispatch an `analyst` to RUN and MATCH —
never to dispose. Each table below is one surface (Rule 28, "Split dispatch": surfaces axis,
joined per Rule 24's Dispatch contract into the one tables file). It writes its tables to
`_bmad-output/retro-artifacts/s<N>/closeout-tables.md`:
- **Deferral reconciliation.** For each deferral / re-affirmed deferral /
  passive monitor, the analyst RUNS the live condition (the cited test,
  query, or observable) and returns the reconciliation table: item,
  TRIGGER `file:line`, EFFORT-BLOCKER + estimate, CONDITION + its LIVE
  result, recommended reclassification. Conditions are run LIVE against
  real source — a table that ASSERTS a condition's state without running
  it is non-delivery. TRIGGER `file:line` citations MUST
  survive the hop for the lead to validate.
- **Sweep match table.** Reads carry-over-backlog, escalations, and
  sprint-status and returns item → satisfying story → recommended status.
- **Artifact-size audit.** Measures the live artifacts and returns
  sizes-vs-thresholds.

**Falsifier line (optional).** A deferral entry in
`_bmad-output/planning-artifacts/carry-over-backlog.md` or
`docs/escalations/pending.md` MAY name, on one line after its Status line, the
single command whose output would falsify its justification:
``Falsifier: `<command>` `` (also `**Falsifier:**` or `**Falsifier**:`, an
optional leading `- `), the value one backtick span (a double-backtick span
when the command holds a backtick), at most one per entry. It fills that
item's CONDITION slot in the deferral-justification triple below. An entry
without one keeps its prose CONDITION.

**Falsifier run.** The gather analyst runs
`scripts/ai-dlc/go/ai-dlc retro falsifiers <N>` FIRST. It runs each OPEN
entry's Falsifier through the read-only derivation allowlist and writes
`_bmad-output/retro-artifacts/s<N>/falsifiers.md`, one section per entry
carrying the field, and prints one `FALSIFIER`, `NOT-RUN`, `MALFORMED`,
`UNCLASSIFIED` or `SKIPPED-CLOSED` line per entry carrying the field and a
`RESULT` line. The analyst copies each `FALSIFIER` section's command, exit and
literal output into the reconciliation table as that item's LIVE result; the
lead's triple record in the retro `## Close-Out Sweep` section carries it from
there. For an entry with no Falsifier, and for every `NOT-RUN`,
`UNCLASSIFIED` or `MALFORMED` row, the analyst RUNS the live condition as the
reconciliation bullet states. On a `MALFORMED` line the
lead rewrites each named line to the grammar above, or deletes it, in the
sweep's mutations, then re-runs the command. When neither file
exists, or the command could not run (exit 2),
the analyst runs every deferral's live condition itself.

The layer-entry audit (Rule 27) is not a surface of this gather: deploy-validate ran it
before the PVC and recorded its result at
`_bmad-output/implementation-artifacts/s<N>/layer-entry-audit.txt`. Read that record and
carry its errors and warnings into the sweep. When that record is missing, run
`scripts/ai-dlc/go/ai-dlc check layer-entries` in the gather and never read the absence as clean:
a missing lead-held value degrades to the prior behaviour and never refuses.

The lead **dispositions** every row after the last PVC disposition — "the lead is the
detector" is satisfied when the lead decides the
reclassification from the analyst's live evidence, not
lead-hands-on-keyboard. **Locked-requirement deferral disposition is
NEVER delegated** — it is a Rule 13 / Rule 12 Tier-1 HARD_BLOCK
governance decision, lead-only (see below). The **mutations** (mark
`CLOSED`, verbatim archive cut-paste per Rule 25(a), status-yaml drift
correction) encode the lead's just-made decision — keep them inline with
the disposition; dispatch the mechanical archive-moves to `dev` only if a
batch is large.

**Deferral-justification triple (MANDATORY).** Every carry-over deferral,
re-affirmed deferral, passive monitor, and sprint-cut deferral surfaced at
close-out MUST fill all three slots. Any unfillable slot reclassifies the item
at close-out, after the last production validation checkpoint (PVC) disposition —
close it, or do it now.
The lead is the detector, not the operator:

- **TRIGGER** — the specific in-sprint diff or path that creates the need,
  cited `file:line`. No citable trigger → the item is INVALID; delete it, do
  not carry it.
- **EFFORT-BLOCKER** — what concretely prevents in-sprint delivery, with an
  estimate. If the work is below an OBJECTIVE bright-line — a ≤~10-line config
  edit, or the deletion of a single artifact — it is IN-SCOPE NOW, not a
  deferral. The bright-line MUST be objective, never "lead judgment".
- **CONDITION** — the runnable test, anchor, query, or observable, re-verified
  LIVE at close-out. Run the cited test, query the cited source, read the
  monitored signal. If it is now satisfied (test green where it was held red,
  event observed, value in-band), the item is reclassified
  `CLOSED - delivered in sprint <N>` / `CLOSED - satisfied` with the
  verification evidence cited — NOT carried, NOT re-deferred.

A deferral whose target is already delivered, or whose premise was never
triggered, or that conceals trivially-doable work, is a vacuous deferral.
Surfacing one to the operator, rather than the lead catching it at close-out,
is a close-out failure. A deferral surviving all three slots is presented
with its triple as evidence — a stress-tested deferral the operator
reviews, not one the operator must detect.

**The operator's answer at the checkpoint stands.** An item the operator
answered under `steps/deploy-validate.md` §5 ("A deferral put to the operator
carries its triple") is not reclassified for an unfilled slot, only when its
CONDITION has since been met.

Record each item's triple (item, trigger, effort-blocker, condition + LIVE
result) in the retro `## Close-Out Sweep` section.

**Minimum mechanism (Rule 26(c)).** Failure caught: an untriggered,
trivially-doable, or already-satisfied deferral reaching the operator at the
PVC. False-positive cost: filling three short slots per surviving deferral,
one of which re-runs an already-runnable check (a still-unmet condition simply
confirms the carry). Removal condition: retire when successive retros record
zero unfillable slots and zero reclassifications. Violation: any deferral or
carry-over surfaced at the PVC without its triple, or the operator (not the
lead) catching a vacuous deferral → retro finding.
**Locked-requirement deferral needs recorded operator disposition.** The
freshness rule above lets an ordinary deferral whose target was already
delivered close as `CLOSED - delivered` — delivery cleanses it. This does
NOT hold for a Rule 13 LOCKED_REQUIREMENT. Deferring a locked requirement
is a requirement divergence: it requires a HARD_BLOCK with an explicit
operator disposition on record (approved-deferral / do-now / descope),
or a timed decision that released it (`escalations.md`, "Timed decisions"),
per Rule 13 + Rule 12 Tier 1. Same-sprint delivery does NOT retroactively
cleanse that need — a locked requirement that was deferred and then
delivered still surfaces at the PVC with its recorded disposition, so the
governance fact that a locked requirement slipped its lock is visible and
signed off, not erased by the eventual delivery. A locked-requirement
deferral reaching close-out with no recorded operator disposition is a
retro finding, whether or not the requirement ultimately shipped.
The undelivered clauses of a bullet the checkpoint marked `partial` are read here as deferred bullets are, each owing its own recorded disposition.

**Minimum mechanism (Rule 26(c)).** Failure caught: a locked requirement
quietly deferred without operator sign-off, with the deferral later
laundered clean by same-sprint delivery so the lock-slip never reaches
the operator. False-positive cost: one recorded disposition line per
deferred locked requirement. Removal condition: retire once locked
requirements cannot be deferred without a structurally-enforced operator
gate.

**A locked-requirement `approved-deferral` recorded here carries its expiry.**
The lead asks its last sprint and writes `**Deferred through:** S<n> | <CO-id>[, <CO-id>...]`
on the entry, naming every `CO-` item the deferral parks, exactly as
`steps/deploy-validate.md` §5 does for a locked-requirement `approved-deferral`
(its ask is `steps/deploy-validate.md` section 3 item 6's).

**Sweep targets (run all three):**

1. **`_bmad-output/planning-artifacts/carry-over-backlog.md`.** For
   every item still marked `IN SPRINT` or `OPEN`, check whether any
   story in this sprint satisfies it. Match on story `Source:`,
   LOCKED_REQUIREMENTS references, or epic linkage. If satisfied and
   the story is `done`, or in a closing status that `.claude/skills/ai-dlc/extensions/closing-statuses.json` declares: mark the item `CLOSED - delivered in sprint
   <N> via <story-id>` with `closed_at: <ISO date>`, then **move** the
   closed item out of the live backlog into
   `carry-over-backlog-archive.md` (cut-and-paste, verbatim — Rule
   25(a)). The live backlog holds only OPEN / IN-SPRINT / PARTIAL /
   DEFERRED items. If the story shipped but only partially satisfied
   the item: mark `PARTIAL - sprint <N>` and keep the remainder open in
   the live backlog with a note on what remains. If no story touched
   it: leave as-is (it's legitimate carry-over).

   When a carry-over item is partially satisfied, record status as
   `PARTIAL - sprint <N>` with explicit description of what was
   completed and what remains. Keep the remainder open as a new
   carry-over item.

2. **`docs/escalations/pending.md`.** For every entry without a
   RESOLVED or DECIDED_AUTONOMOUSLY terminal marker, check whether
   the sprint addressed it. If yes: append `RESOLVED - sprint <N> -
   <one-line outcome>`. DEFERRAL_REQUEST entries that the human
   accepted at the production validation checkpoint get `DEFERRED -
   sprint <N>` and are moved to the next sprint's carry-over
   backlog (append to `carry-over-backlog.md` as a new OPEN item
   citing the original escalation) — **unless the deferred subject is
   AI/DLC's own machinery, which `paths core <path>`
   answers with exit 0. That one is a push candidate in
   `push-candidate-ledger.md`, not a carry-over item; see
   `.claude/rules/upstream-routing.md`.** Run `scripts/ai-dlc/go/ai-dlc derivation owed` here too (its `INFO past-sprint` and `INFO history` lines are not carried: each is unrepaired debt that is no longer enforced, NOT closed; an `UNMEASURED:` line is not carried either, and it is not debt: it says no reconcile recorded anything owed, so there is nothing to carry), beside the
   `push-candidate-ledger.md` reads: every `OPEN` line it prints is carried to `carry-over-backlog.md` as ONE
   OPEN item per key naming its reconcile log (when an item for that key is already OPEN there, leave it; do not
   add a second), never archived unread; exit 2 is surfaced, not skipped. A row whose 6th column is
   `living-sweep` has no reconcile log, which is what that cell means: its key is its file plus its
   command, not its file:line, and its item names the file and the command instead of a log. "Already
   OPEN for that key, leave it" applies on file plus command.
   Then **archive terminal entries
   (Rule 25(a)/(c)):** move every RESOLVED and OVERRIDDEN entry
   (cut-and-paste, verbatim) out of `pending.md` into
   `docs/escalations/pending-archive.md`, leaving only OPEN escalations
   in the live log so the next sprint's gate-read stays bounded — see
   `escalations.md` "Terminal-entry archival". Nothing is dropped; the
   union of live + archive preserves every entry.

3. **`_bmad-output/implementation-artifacts/sprint-status.yaml`.**
   Final consistency pass: every story's status in its
   file MUST equal its status in sprint-status.yaml. Gate validation check #5 enforced this per-commit; this
   sweep is the last guard against drift. Run `scripts/ai-dlc/go/ai-dlc sprint derive --check`, and read the
   same count of entries on its `implementation:` and `planning:` lines: it exits 0 when only one copy has an
   entry. Any mismatch
   found here is a retro finding: record it, correct the story file's `status:` when that is the wrong one,
   then run `scripts/ai-dlc/go/ai-dlc sprint derive`, which writes both canonical copies, and `--check` again.
   A story whose entry is missing from a copy, or has no `status:`, gets it by
   `scripts/ai-dlc/go/ai-dlc sprint set --story <story file> --add`.

   Then **close the envelope mechanically** — do NOT hand-edit `status:`:

       scripts/ai-dlc/go/ai-dlc retro sprint-close <N> "<what proves the sprint closed: PR/merge, deploy, smoke>"

   It does what `sprint close --evidence "<evidence>" --retro-doc docs/retro/s<N>/retro.md` does,
   which flips `status: done` and writes the `sprint_<N>_housekeeping:` block (`envelope_status: done` +
   non-empty `closure_evidence`) that Step 5c's `check mandatory-rules` Check 3 reads — the ONLY
   writer of that block (`.claude/schemas/sprint-status.json`), write-verified and idempotent. On a non-zero
   exit the envelope is not closed, with or without a `SPRINT-CLOSE: HARD_BLOCK` line: mend what it names and
   re-run. The next sprint's `roll` (route-fresh-start.md Step 6) freezes this closed
   envelope.


**The archive moves are commands that take the lead's decision list.** After dispositioning the sweep, write
the ids to move into a file, one id per line, and run:

    scripts/ai-dlc/go/ai-dlc retro archive-backlog <ids-file>
    scripts/ai-dlc/go/ai-dlc retro archive-escalations <ids-file>

An entry moves when its heading line carries the id as a whole token; whole entries move verbatim to
`carry-over-backlog-archive.md` and `docs/escalations/pending-archive.md`, and an entry the archive already holds with
the same text is only taken out of the live file. The command refuses with `ARCHIVE: HARD_BLOCK` and writes nothing when the ids file is
absent, when a listed id heads no entry in either file, or when a listed id's entry stands in both files with
different text. On the last, settle which text stands, make the entry read so in both files, and re-run. An exit 2 leaves the live file as it was,
and the archive may already hold the entries: mend what it names and re-run.
Marking an entry `CLOSED` or `RESOLVED` stays the lead's inline edit, made before the move.

Every listed id must be accounted for. A carry-over entry is a `##` or `###` heading and an escalation a `##`
heading; an id already a heading in the archive prints `already archived` and passes, so a re-run is safe. An id
found in neither file is refused with `ARCHIVE: HARD_BLOCK` naming it and writes nothing: correct the id list and
re-run.

A listed escalation that is `SUPPRESSED`, or that holds a `SUPPRESSED` record, is refused with `ARCHIVE: HARD_BLOCK` naming
its id and line, and nothing is written: take the id off the list, leave the entry in `pending.md` as it is, and re-run.
A listed escalation with a status line below a `# ` heading is refused the same way: move every such line up above the
entry's first `# ` heading, below its other status lines and in the order they stand, and re-run.

**Record results in the retro doc** under a `## Close-Out Sweep`
section: carry-over items closed/partial, escalations resolved or
deferred, any status-yaml drift caught and corrected. If everything
was already closed inline, note "Sweep: clean (all items closed
inline during implementation)".

**Artifact-size audit (Rule 25(d), warn-only here).** Run:

    scripts/ai-dlc/go/ai-dlc check artifact-budget --warn-only --fail-on pipeline-snapshot.md --fail-on whole-read-pool

The check owns the canonical budgets and the per-artifact remedy — the numbers
are NOT restated here. A project overrides a budget with `AI_DLC_BUDGET_<NAME>`
(the file's basename in upper case, `.` and `-` as `_`: `AI_DLC_BUDGET_PRD_MD` for `prd.md`), not by editing this paragraph.

`--warn-only` is deliberate for the PLANNING artifacts. Retro reports on a sprint
that has already paid for every oversized read; blocking it now helps nobody.
**The blocking copy of this check runs at sprint start** (`route-fresh-start.md` Step 1a),
which is the last moment an oversized artifact is still cheap to fix, plus at
gate Check 14 for `pipeline-snapshot.md` — the one artifact that grows within a
sprint. Retro NEVER runs the consolidation itself: it is a fidelity-critical
rewrite and is operator-invoked.

**`pipeline-snapshot.md` is the one exception, and `--fail-on` is how retro says
so.** The warn-only reasoning is about artifacts whose growth is monotonic by
construction — nothing retires a locked requirement, so blocking on them at retro
offers no action. It does not transfer to the snapshot, which is trimmable BY
DESIGN: its remedy is to move superseded entries to the write-only history file,
and retro is the passage where that happens. A ceiling nobody is ever blocked by
is a number, not a ceiling. So the snapshot takes a hard verdict while every
other artifact in the same run stays a warning.

**The WHOLE-READ POOL takes a hard verdict too, and it is not "consolidate now".**
`--fail-on whole-read-pool` blocks only when the pool is OVER **and** no OPEN item in
`carry-over-backlog.md` cites it. Consolidation stays operator-supervised and is never
run here. On that FAIL, file ONE item in
`_bmad-output/planning-artifacts/carry-over-backlog.md` (sweep target 1's file):
heading `### CO-S<N>-WHOLE-READ-POOL-OVER — <pool figure>`, a `**Status:** OPEN`
line, and a body that quotes the run's `OVER  WHOLE-READ POOL` line and names
`artifact-consolidation.md` as the operator-supervised action owed before the next
sprint's route. **The token `WHOLE-READ-POOL` in its heading or body is what the
validator reads.** Route Step 1 item 5 reads the OPEN item before Step 1a runs, so the
next sprint starts from a recorded breach instead of a HARD_BLOCK nobody saw coming.
Re-run the command; recording the item satisfies the verdict. Never file it in Open
Items or `docs/escalations/pending.md`.

That snapshot verdict covers three kinds of finding, and each carries its own
remedy rather than being folded into a size number: over budget, a stamp
that is in the future, back-dated or late, and
**superseded content marked in place rather than moved**, outside the In-Flight Teammates section. The last is the one nothing else catches — struck, bracketed, or
all-caps-stamped content sits under a canonical heading at any size, so the byte
budget passes it in silence, and the size remedy then says
"trim" when the correct action is "relocate". A section outside the seven-section schema, a struck
In-Flight Teammates row and an unrecognised status there are reported and do not
change this run's exit.

Two breaches deserve a finding in their own right, not just a size warning:
- A **`compaction-log.md`** over budget means the sprint compacted repeatedly, and
  every entry with `recovery_injected: no` is a turn the lead resumed from the
  summary alone.
- A **`pipeline-snapshot.md`** over budget means the schema stopped being enforced
  at gate passages. The gates that let it grow are the finding — not the file.

**Layer-entry audit (Rule 27, warn-only).** On a layered consumer, run
`scripts/ai-dlc/go/ai-dlc check layer-entries`. Findings (exit 1) are mechanized invariants — a poisoned
`base_sha` (Rule 27(a)) silently disables override-drift detection for that entry,
so the next pull cannot tell whether upstream changed the rule it shadows. WARNs
are smells needing judgement: an extension restating a core section, a restriction
filed in the additive layer, a dangling `Step <n>` pointer. Fix findings before the
next `/ai-dlc-update`; triage WARNs into the backlog. Warn-only — never blocks the
pipeline. With no layer directories, the checks that need no layer entry still run; handle a finding there like any other.
<!-- inline-ok: a layer-entry ERROR is repaired by the lead inline, not dispatched. The subject is a `.claude/ai-dlc-layer/` registry entry — the project's own record of which core rules it shadows — not a planning artifact, and the disposition and the edit are one act: deciding that a `base_sha` is poisoned IS deciding what to write in its place. Routing the decided value to a dev is the dispatch hop Rule 26 names, the same posture as the rule-rewriting carve-out earlier in this step. -->

### `## Machine Audits` — one table, not five transcriptions

Every scan above reports into ONE `## Machine Audits` table in the retro doc.
Do NOT paste a clean run's output: a PASS's detail is reproducible by
re-running the check, and five verbatim blocks per retro is the sprint's
largest single writing cost for its least-read content.

| check | verdict | evidence |
|-------|---------|----------|
| `check rule-files` | PASS / FINDINGS | exit code + each class's verdict line |
| `check reattach-budget` | PASS / FAIL | exit code + the slack figure, read against the guard's ceiling, and the whole-file byte figure beside it — the second is an OBSERVATION and bounds nothing |
| `check gate-manifest` | PASS / FAIL | exit code + the `manifest source:` and `anchor sources:` lines + the MISSING/ORPHAN/UNLOADABLE lines |
| `gate check-table` | PASS / FAIL | exit code + its finding lines |
| `check artifact-budget --warn-only --fail-on pipeline-snapshot.md --fail-on whole-read-pool` | CLEAN / BREACH | exit code + each breached artifact, and verbatim the run's final summary line, or on exit 1 its `FAIL` lines; exit 1 here is the snapshot's hard verdict (budget, a future, back-dated or late stamp, or an in-place supersession marker outside In-Flight Teammates) or an over-budget WHOLE-READ POOL with no OPEN carry-over item citing `WHOLE-READ-POOL` (cite the item's heading when the run prints `pool breach recorded`). **Exit 0 is not by itself CLEAN under `--warn-only`** — the summary line says which, and it is `WARN  this run reported …` when anything was reported. A `SKIP  nothing was measured` line and exit 2 (it could not judge) are neither CLEAN nor BREACH |
| `check layer-entries` | CLEAN / N ERR, M WARN | exit code + the summary line, or "n/a (unlayered)" |

**The evidence cell is mandatory and is never `—`.** An empty evidence cell is
not a passing record — it is indistinguishable from a check that never ran, and
that is the failure this table exists to make impossible. A row whose verdict is
anything but clean expands to its full output immediately below the table; a
clean row does not.

A scan that could not run (`gh` absent, exit 2, N/A) records that verdict
verbatim with its reason. SKIPPED and N/A are NOT clean.

### 4b. Operator-steerability audit, then flow-log rotation (Rule 29 / Rule 25(c))

The operator must be able to reach the lead mid-section. Two failures make that
impossible, and both are mechanically detectable. **Audit first, rotate second** —
rotating before the audit destroys the evidence the audit reads.

**Audit.** Run the audit across every transcript in the SPRINT window, not this
session's. With `--since` and no path it scans this session's project directory, which it
resolves itself and names on its `corpus :` line:

    scripts/ai-dlc/go/ai-dlc steering audit \
      --since <ISO-8601 UTC of the sprint's first commit>

Record the reported `transcripts scanned : N` in the retro. **N must be greater than 1 on
any sprint that HANDED OFF**, and a scan of 1 on such a sprint is a mis-scoped audit, not a
clean one. A handoff starts a new transcript file — a fresh CLI invocation, or a `/resume`,
opens a new session — so a sprint that changed sessions has its conduct split across files.

When the audit prints a `damaged lines` line, record its count and the first place it names in
the retro. A violation on such a line is not counted, so zero findings of any check beside
that line is not a clean result. A finding named beside it can come of what such a line
held: confirm it in the transcript before recording it.

**An auto-compact is not a handoff, and whether it starts a new file is a property of the
HARNESS, not of compaction.** On Claude Code it does not: the compaction boundary record
sits MID-FILE, with conversation on both sides of it and one unchanging `sessionId`
spanning both, so a compacted session is still one transcript. `N = 1` on a sprint that
auto-compacted but never handed off is therefore a COMPLETE scan, and scoring it as
mis-scoped is a false finding. Where a scan of 1 needs confirming, enumerate the window's
transcripts directly rather than inferring the count from what the sprint did:

    find <the directory the audit's corpus line named> -maxdepth 1 -name '*.jsonl' \
      -newermt '<sprint start as YYYY-MM-DD HH:MM:SS +0000>'

One file means `N = 1` covered the whole sprint window. More files than the audit
scanned means the scan was narrow, whatever produced them.

**Restate the timestamp; do not paste the `--since` value.** BSD `find` REJECTS the
`Z`-suffixed ISO-8601 form `--since` takes — `find: Can't parse date/time`, exit 1, and
nothing on stdout, which is byte-identical to a window holding no transcript and reads as
confirmation of exactly the narrow scan you were checking for. The space-and-offset form
above parses and honours the offset; the same instant written as local time selects a
different set. Read the command's exit status, not just its output.

The findings here are sprint-level lead-conduct findings, and a sprint that handed off does
not run in one transcript, so a single-transcript scan of such a sprint cannot fail for
anything in the sessions it never opened — which in a long sprint is most of it. That is
the vacuous-pass shape, and it is worse than an unrun check because it produces a PASS the
retro then cites.

- **Check A (starvation)** — any foreground tool call that outlasted the steering
  budget, other than the calls `steering audit` names on its `exempt from check A`
  line. While it was in flight there was no tool boundary, so a queued operator
  message could not be delivered. The near-universal cause is a dev or analyst
  dispatched blocking instead of bounded-join (Rule 29). Each is a **lead-conduct
  finding**.
- **Check B (steamroll)** — any operator message followed by a pipeline-advancing
  call before the pause flag was released. The lead received a steer and executed
  through it. Each is a **lead-conduct finding**.

**A recurring FAIL goes to the engine, not into the retro narrative.** When Check A or Check B names the
same lead-conduct finding that the previous sprint's retro already recorded, do not re-narrate it:
file a push candidate in `_bmad-output/ai-dlc-update/push-candidate-ledger.md` as
`PC-S<N>-STEERING-<check>` through the routing at the head of Step 4 (`paths core`), citing
the previous retro's finding and this sprint's transcript evidence, and list the id in the retro doc.
A finding new this sprint is recorded as a lead-conduct finding as above.

Then read the flow log, `_bmad-output/pipeline-continuation-log.md`. **Count entries with
`grep -c '^## .*-- <EVENT>'`, never a bare `grep -c <EVENT>`** — the log's own header
legend names every event type, so the bare form counts documentation as data and inflates
the tally by the number of times the header mentions the token. The inflated figure is
plausible (a bare `grep -c BACKOFF` returns 3 on a log holding zero BACKOFF events), so
nothing about the result signals that it measured the wrong thing:

- `ACK_DENIED` — the `PreToolUse` hook had to physically block the lead from
  advancing past a waiting operator. A nonzero count means the lead tried; the
  hook, not the lead's judgment, is what protected the human. Investigate why.
- `USER_PAUSE` vs `BLOCKED` — pause frequency against Rule 3 enforcement volume.
- `BACKOFF` — the Stop hook exhausted its retry budget; the pipeline genuinely
  stuck. The budget counts consecutive blocks with no tool call between them, at
  any spacing, or within 30s of each other. The entry's detail line names which
  test closed the run. Find the upstream cause in the transcript.

A retro that reports zero steerability findings on a sprint in which the operator
visibly repeated themselves has run the audit wrong.

**READ THE ORDINAL SIBLINGS BESIDE THE PREVIOUS SPRINT'S ARCHIVE, NOT ONLY THE LIVE LOG.**
`_bmad-output/implementation-artifacts/s<N-1>/pipeline-continuation-log-archive-*.md`, where
`s<N-1>` is the sprint that closed before this one, holds any epoch route-fresh-start.md Step 1a
rotated out since that sprint closed — the INTER-SPRINT window
between the previous retro's rotation and the last Step 1a rotation. Nothing else opens
it: the previous sprint's audit had already run when those events were written,
and they left the live log before this one began. Skipping them is not a smaller
audit, it is a clean report over a window nobody read, which is the failure the
paragraph above names. The archive's span is its first line only when that line is a
span line, `<!-- covers s<first>..s<last> -->`, which the rotating session writes by hand. Any
other first line, the `# Pipeline Flow Log` header or a log entry, means the span was never
written and the rotating session owes it; a first line that names the span in other words is
rewritten in this form.

When the sprint that closed before this one had no retro of its own, read the same siblings in the slot of every
sprint back to the last one that had a retro, that slot included. In the slot of a sprint with no retro read
`pipeline-continuation-log-archive.md` too. A sprint whose record in `_bmad-output/audit-anchors.md` or in
`_bmad-output/audit-anchors-archive.md` carries a `close_reason` had none.

**Rotation.** The flow log is append-only and is a Rule 25(c) log: a live log must
hold only the current epoch, or the audit above reads all of history instead of
this sprint.

After the audit is recorded, rotate — the last write to the log before sprint
close:

    mkdir -p _bmad-output/implementation-artifacts/s<N>
    mv _bmad-output/pipeline-continuation-log.md \
       _bmad-output/implementation-artifacts/s<N>/pipeline-continuation-log-archive.md

**Every rotation archive lands at `implementation-artifacts/s<N>/<log>-archive.md`,
including the logs whose live copy sits at `_bmad-output/` root.** The directory is
the only sprint slot (`artifact-path-grammar.md`), so the archive's basename carries
no sprint token and there is one destination rule rather than one per log.

The live log is NOT recreated by hand. The pause, continue
and acknowledge checks of `ai-dlc-hook` re-seed the header on their next
write when the file is absent, so the next sprint's first event opens a
clean log. The archive is write-only and never re-read in the hot path.

Rotation is unconditional and per-sprint — not threshold-triggered. A threshold
would let the log carry several sprints of unrelated events into an audit that is
scoped to one.

**Rotate the context-mode protection log the same way.**
`_bmad-output/context-mode-protection-log.md` (written by the protect check of `ai-dlc-hook`, read
at §3 of this step) is append-only and hook-written; Rule 25(d)'s budget check covers
the class, and this rotates the instance:

    mkdir -p _bmad-output/implementation-artifacts/s<N>
    mv _bmad-output/context-mode-protection-log.md \
       _bmad-output/implementation-artifacts/s<N>/context-mode-protection-log-archive.md

Same contract: the hook re-seeds the header on its next write, the archive is
write-only, rotation is unconditional and per-sprint.

**The retro scratch directory is removed once, after its last reader.** `_bmad-output/retro-artifacts/`
holds this step's dispatch inputs (the analyst draft and gaps carrier, the close-out tables); the
Step 4a tables and the analyst draft are read through Step 6. `retro finish` (Step 7a-post)
removes `_bmad-output/retro-artifacts`; nothing deletes it earlier, and no
other step writes there.

**Two more logs rotate at Step 7a-post, not here.** `gate-log.md` and
`compaction-log.md` must wait until the retro PR has merged — see 7a-post for
why. This section is not the whole rotation set.

### 5b. Append Audit-Anchor SHA

Before the Step 6a commit, append this sprint's entry to `_bmad-output/audit-anchors.md`:

    scripts/ai-dlc/go/ai-dlc retro anchor <N>

The entry carries `sha: PENDING`: the retro PR's merge SHA is unknown until it merges, and
`retro finish` (7a-post) backfills it in the follow-on commit on `main` after the merge.

That follow-on commit is the one THIS step licenses to reach `main` outside a
PR — not a count of the pipeline's out-of-PR commits. §7a-post commits the log
rotation direct to `main` too, for the reason stated there, and a consumer may
license more; each such commit is licensed by the step that states why a PR
cannot carry it. This one edits `_bmad-output/audit-anchors.md` and nothing
else, and its subject MUST be:

`chore(s<N>): backfill audit-anchor SHA after retro PR #<PR> merge`

`check audit-backfill` runs in the
pre-push hook and rejects the push if that commit carries any other path,
or if a commit rewrites `audit-anchors.md` alone under any other subject.
It bounds this commit only and states no branch policy — so put nothing else
in it: other retro changes go in the retro PR, and a commit another step
licenses stays with that step.

The schema is canonical in `.claude/schemas/audit-anchors.json`, not the live header or the template.
`retro anchor` replaces the file's `BEGIN GENERATED: audit-anchors-schema … END GENERATED`
region with the output of `check audit-render` (a new file gets that
whole block), appends the entry below `## Entries`, keeps the **3 most recent** entries and moves
every older one, verbatim, to `_bmad-output/audit-anchors-archive.md` (created with the single header
line `# Audit Anchors — Archive` if absent), refuses with `ANCHOR: HARD_BLOCK` when the
generated header or an entry cannot be read (nothing is written), and runs `check audit-anchors` on the
result, whose refusal prints the same line after the file is written. On an exit 2, mend what it names and re-run. Never hand-write the header. No SHA for the prior sprint = audit-gate fails closed at the next
sprint's per-class test-debt audit (`gate-validation.md` Check 18).

**A sprint that ends WITHOUT a retro-PR merge still owes an anchor.** A sprint
reset or abandoned after its number was consumed reaches neither this step nor a
merge SHA, so it leaves a hole — and a hole and a missing anchor are the
same observation, which is why Check 18 fails closed on both and why clearing one
took an operator override. Write the close record instead:

`scripts/ai-dlc/go/ai-dlc check audit-close _bmad-output/audit-anchors.md <N> <reset|abandoned> <sha>`

A sprint that shipped as one phase of a multi-sprint plan has no retro either. Its record carries the reason `phased` and
is written by `scripts/ai-dlc/go/ai-dlc deploy route next` (`deploy-validate.md` section 7), not here.

When a `phased` record is missing after that step, and the route was not taken back with
`scripts/ai-dlc/go/ai-dlc deploy unroute <N>`, write it with the `check audit-close` command above, the
reason `phased`, and as `<sha>` the squash commit, the third value in
`_bmad-output/implementation-artifacts/s<N>/sprint-pr-merge.txt`.

`<sha>` is the commit the sprint actually STOPPED at, and it must resolve — the
next sprint's audit window opens there. It refuses a reason outside the
schema's closed set, an unresolvable or PENDING sha, and a second entry for a
sprint that already has one. It fills the hole; it does not waive the anchor, and
Check 18 still fails closed when no entry exists at all.

### 5c. Pre-Commit Validation Gate

Before committing retro artifacts, run all six checks in order.
Failure on any check blocks the Step 6 commit. **This gate is the only
completeness check retro performs** — the checks below read the gate log,
the housekeeping envelope, the transcript shape and the provenance block, so
a second hand-run checklist at Step 6a would restate what already blocks the
commit.

**Gate type for validation loading (Rule 21 / Lever 2).** This is the
`retro` gate. When running gate validation (`gate-validation.md`) at
sprint close, declare it `run gate validation [retro]` so the loader
loads the retro slice (the checks `gate-validation.md` lists for `retro`).

**Run the gate's arms as one call.** After item 1, run items 2-5 and the gate's other scripted checks together:

    scripts/ai-dlc/go/ai-dlc gate arms --gate retro --sprint <N> --step retro.md --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>

It prints one `GATE-RESULT <check-id> <PASS|FAIL|SKIP|PENDING> examined=<n> evidence=<path:line[,path:line]...|reason=<token>> <message>`
line per check; items 2-5 and `check artifact-paths` arrive as `retro-2`, `retro-3`,
`retro-4`, `retro-5` and `retro-artifact-paths` (these are not the catalog's Checks 2-5), all from one
`retro gate` run. A `SKIP` carries `reason=<word>` and is never a
pass: name each in the gate entry. A `FAIL` blocks the Step 6 commit: the run exits 1, prints a `REMEDY` line per
`FAIL` and mints no nonce. Exit 0 minted `gate_nonce`, opened it and recorded every arm, so no separate mint, `open`
or `record` call is made; item 6 dispatches against it. Exit 2: the gate could not run, which is never a pass.
Once the adjudicator has returned, `scripts/ai-dlc/go/ai-dlc gate close --gate retro --nonce <gate_nonce> --sprint <N> --step retro.md --transcript <this session's transcript_path>` adopts its verdict and writes the gate-log entry (Check 12).

1. **Rule file audit commit.** If the rule file audit (Step 4)
   produced file changes, commit them NOW as a separate commit:
   `docs(rules): rule file audit (retro) — strip narrative, harden weak rules`.
   If the audit was clean, skip.

2. **Provenance block verification** (`retro-2`).
   `scripts/ai-dlc/go/ai-dlc provenance check docs/retro/s<N>/retro.md --require-skill bmad-party-mode`
   MUST exit 0. **Never invent a `tool_use_id`:** if it is not accessible in the conversation (common
   after compact), write `tool_use_id: NOT_ACCESSIBLE`. A fabricated id is a forged block.

3. **Mandatory rules validation** (`retro-3`). `scripts/ai-dlc/go/ai-dlc check mandatory-rules <N>` runs
   `check retro-evidence` (Check 1), `check cycle-commits` (Check 2) and inline Checks 3/5/6/7/8.
   Check 2 SKIPs only when the output directory holds no `validation-cycle-log.md`. Check 4
   (`validate-retro-prereq.sh`) is consumer-provided, an executable file that opens with an interpreter line, and SKIPs when
   that file is absent. Check 3 reads the envelope closed in the Close-Out Sweep.
   Check 7 refreshes `origin/main` itself and fails a retro branch that is behind it; if its line says
   the ref was NOT refreshed, a PASS there has not established freshness — fetch by hand and re-run.
   MUST exit 0.

4. **Audit-anchor schema validation** (`retro-4`).
   `scripts/ai-dlc/go/ai-dlc check audit-anchors _bmad-output/audit-anchors.md` fails closed if the Step-5b
   header drifted from the canonical schema or the appended entry is malformed. MUST exit 0.

5. **Whole-read pool recorded** (`retro-5`).
   `scripts/ai-dlc/go/ai-dlc check artifact-budget --warn-only --fail-on pipeline-snapshot.md --fail-on whole-read-pool`
   MUST exit 0. A non-zero exit on the pool means the pool is over and §4a's OPEN carry-over item citing
   `WHOLE-READ-POOL` was not filed: file it as §4a says, then re-run the `gate arms` call above.

6. **Run gate validation [retro]** (`gate-validation.md`), declared as the paragraph above says, after checks 1-5 because they repair the artifacts the gate reads.
   Before the gate, every Step 4 core edit is committed: check 1 commits the rule file audit, and any other Step 4 edit to a core file is committed now as its own commit.
   The `<sprint-base>` the core-layer-immutability check diffs from is the prior sprint's audit-anchor SHA, as `scripts/ai-dlc/go/ai-dlc check prior-anchor _bmad-output/audit-anchors.md <N>` resolves it, the same base `check mandatory-rules` Check 5 uses.
   Dispatch ONE adjudicator, taking every id `scripts/ai-dlc/go/ai-dlc check adjudication expected retro` prints (the arms `retro gate` runs are its own, not the adjudicator's), at the nonce opened above, as every gate is dispatched: READ AND FOLLOW `_gate-procedures.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`) "Gate-adjudication dispatch". The retro gate is storyless, so its brief carries no `story:` line. Check 17 is a script check and runs through its verb as `gate-validation.md` Check 17 prescribes; it is not handed to the adjudicator.
   The lead adopts that adjudicator's verdict only through `gate-validation.md` Check 26, which MUST exit 0. A gate FAIL blocks the Step 6 commit, as a failing check 2-5 does.

**An unclearable check in this gate escalates; it never self-clears.** The
five absolute `MUST exit 0` mandates above (checks 2, 3, 4, 5 and 6) are
satisfied by fixing the issue, and that is the whole of the lead's
authority over them. When a check stays red after the repair the check's
own output names — a validator whose precondition no action in this sprint
can reach, a refusal the lead has no standing to resolve — the check's
verdict stays FAIL and the Step 6 commit stays blocked. File a Tier 1
`HARD_BLOCK` in `docs/escalations/pending.md` naming the check, its
command, and its output verbatim, and STOP. For checks 2-5 the operator records an
explicit disposition on that entry — `approved-deferral` / `do-now` /
`descope` — per Rule 13 + Rule 12 Tier 1, or a timed decision releases it with the same token
(`escalations.md`, "Timed decisions").
For check 6 the operator's disposition on a gate FAIL is recorded in the form `gate-validation.md` Check 26 reads: an in-force `SUPPRESSED` entry naming the failing check, or an `OVERRIDDEN` entry followed by a re-dispatch whose verdict records that check `FAIL_WAIVED` with the entry as its `waiver_id`.
A recorded operator disposition
is the only thing that unblocks the commit, it never converts the FAIL
into a PASS, and the gate log entry records the check as FAILED with the
disposition beside it. The verdict vocabulary is closed at PASS, FAIL and FAIL_WAIVED
in `.claude/schemas/gate-adjudication-verdict.json`, where FAIL_WAIVED is a FAIL the operator waived, carrying the waiver id, never a PASS; a check the lead
cannot evaluate is FAIL-with-reason, never a third state.

**A check 2-5 disposition expires with its sprint.** A recorded disposition
on a check 2-5 `HARD_BLOCK` unblocks only the Step 6 commit of the sprint
its entry's header names; its expiry is that sprint, and a red run of the
check in a later sprint files a fresh `HARD_BLOCK` and asks again.

**The disposition is recorded before the checkpoint and surfaces at it.**
Every retro check left FAILED under a recorded operator disposition is
carried into the production validation checkpoint with the HARD_BLOCK id,
the disposition token, and the check's failing output as captured. A
disposition recorded after the checkpoint, or one the checkpoint reports
as a summary rather than the captured output, launders the failure and is
void.

**Minimum mechanism (Rule 26(c)).** Failure caught: a check whose mandate
no action available to the lead can satisfy, which the absolute wording
alone answers only with an unbounded stall — and the stall's practical
exit, a lead who declares the gate clear on its own authority and commits
over a red check nobody signed off. False-positive cost: one HARD_BLOCK
entry and one recorded disposition line per check the named repair cannot
clear. Removal condition: retire once every check in this gate carries a
repair the lead can execute, or once the operator gate is structurally
enforced rather than written.

### 6. Commit, Push, and PR

SKILL.md Rule 32 touchpoint I applies before the push.

**6a. Commit all remaining artifacts.**

Completeness is already gated: Step 5c's six checks fail the commit on a
missing gate-log entry, a missing or malformed audit-anchor entry, a
missing or malformed provenance block, and a retro gate verdict that FAILs. Do not re-verify them by hand here.
(The next-sprint prompt cannot be checked at this point at all — Step 7d
emits it after this commit, after the merge gate.)

Run:

    scripts/ai-dlc/go/ai-dlc retro commit <N>

It stages every tracked change, every DURABLE path that `.claude/schemas/pipeline-state-paths.json`
declares under the pipeline output directory, and `docs/retro`, `docs/reviews`, `docs/escalations` and
`docs/ai-dlc-feedback.md`, and makes ONE commit
`docs(retro): sprint N retrospective, reviews, and process improvements`. TRANSIENT paths are neither
committed nor deleted. With nothing to commit it prints `COMMIT: none`. Before committing it runs
`check rule-files --fail-on local-deterministic` over the working tree. A tier-1 finding in a locally-owned or
unresolved rule file refuses the commit with `COMMIT: HARD_BLOCK rule-file audit` and the finding lines; fix each
finding and re-run `retro commit`. An audit that cannot evaluate refuses too. A
refusal prints `COMMIT: HARD_BLOCK` and commits nothing. On an exit 2 with no `COMMIT:` line, mend what it names and re-run. Do not hand-copy the declaration's lists into a command.

**6b. Push the branch.**

Push the current branch to origin, **in the foreground with
`timeout: 600000`, and the push is the whole command — nothing chained,
piped or redirected after it; its exit code is in the tool result** —
`_gate-procedures.md` ("Auto-handoff evaluation", step 3) owns why, and
the reason is not restated here:
```bash
git push -u origin HEAD
```
A directed handoff authorises this push; the lead does not ask the operator for a go-ahead again.
If the push exits non-zero, never retry with `--no-verify` and never read its output for the verdict:
run `scripts/ai-dlc/go/ai-dlc retro blocked`, which decides from the pre-push hook's refusal record
for HEAD, and act on the line it prints. On `PUSH: REPUSH` run the same push once more, as above, and
if it exits non-zero run `retro blocked` again. On a `REPORT` line, give that
line to the operator in ONE line, with the failing gate slot or the push's error, and stop. The `PUSH: HARD_BLOCK`
line after it says whether the pause flag is set; when the flag could not be touched, tell the operator that too.
On an exit 2 with no `REPORT` line, report what it printed to the operator and stop.
The next session puts the fix as a timed decision that recommends it; bypassing the hook is never an option on one.

**6c. Determine if a PR is warranted.**

Check the current branch:
- If on `main` or `master`: No PR needed — work was committed directly.
  Skip the 7a merge gate and proceed to 7a-post.
- If on any other branch: A PR is warranted. Proceed to 6d.

**6d. Create a pull request.**

Generate a PR using the sprint's artifacts as the source material:

- **Title:** Short description of the work (under 70 characters).
  Derive from the pipeline variant and user's original request.
  Examples: "Add user dashboard with real-time metrics",
  "Fix stale cache in search results"

- **Body:** Use the following structure, populated from sprint artifacts:

  ```
  ## Summary
  [2-5 bullet points describing what was built/fixed, derived from
  the sprint stories and retro summary]

  ## Pipeline
  - **Variant:** [pipeline variant]
  - **Stories:** [count] delivered
  - **Gate log:** see `_bmad-output/implementation-artifacts/gate-log.md`

  ## Autonomous Decisions
  [List any DECIDED_AUTONOMOUSLY entries from docs/escalations/pending.md,
  or "None" if clean]

  ## Test Evidence
  [Brief summary of test coverage — smoke tests, production integrity
  tests, QA validation results]

  ## Retro Highlights
  [1-3 key findings from the retrospective, if notable]
  ```

- Create the PR with `gh pr create` targeting the main branch.
- If `gh` is not available, provide the user with the branch name
  and suggest they create the PR manually.

**6e. Announce status — NOT completion.**

Present to the user:
- PR URL (if created)
- Sprint summary (stories delivered, gate results)
- Any open escalations that need human review

Then announce:
- **PR created:** "Sprint [N] artifacts committed. Proceeding to merge gate."
- **Direct-to-main:** "Sprint [N] artifacts committed."

The pipeline's only terminal announcement is Step 7d's handoff block.

### 5. Human Commentary

Runs after the retro PR is pushed (Step 6b); the commit, push and PR hooks have already run, so nothing
upstream waits on it. This is not a pause point: announce the PR with "Retro PR pushed. Any comments or
questions? Your reply is added to the retro." and proceed to the merge gate (7a) in the same response.

If the operator replies before `retro finish` runs, write the reply to a file and pass it as
`--commentary-file <file>`: `finish` appends it to `docs/retro/s<N>/retro.md` under
`## Operator Commentary` in its own commit, inside the post-merge push. Apply any process change the
operator requests as an ordinary commit on `main` before `finish`; it never delays the merge.

A reply that arrives after `finish` is committed by the next session's route (`route-fresh-start.md`, Step 2,
"Late retro commentary").

A reply that arrives in this same session, after `retro finish` or after Step 7d, is committed by the lead
at once the way that route paragraph says: skip on the existing `<!-- retro-commentary-amendment s<N> -->`
marker, else append the marker, `## Operator Commentary` and the reply, commit it as
`docs(retro): s<N> operator commentary` and push `main`.

### 7. Merge and Next-Sprint Handoff

SKILL.md Rule 32 touchpoint I applies before the merge.

This step closes the loop on the sprint and produces a copy-pasteable
`/ai-dlc` prompt for the next sprint. The prompt is authored here, not
in the next sprint's discovery step, so that retro findings, unfinished
epic scope, and residual risks are still in the lead's working context.

**7a. Merge gate.**

- **If a PR was created in 6d:** Merge it. Do NOT ask for approval. Substitute `<pr-number>` with
  the PR's number and run:

      scripts/ai-dlc/go/ai-dlc retro merge <pr-number>

  It merges with `gh pr merge <pr-number> --squash --delete-branch`, always as a squash, and then always reads the
  PR's state from GitHub; only an exact `MERGED` counts. The exit of `gh pr merge` does not decide it:
  it exits non-zero AFTER a successful remote merge whenever its local cleanup fails, and exits 0
  with the PR still open when a merge queue or auto-merge takes it.

  A project whose PRs merge another way (check recent merges with
  `gh pr list --state merged --limit 3 --json number,title,mergedAt` if unsure) merges by hand with its own command in place of
  `retro merge`, never with `--admin`. Before the merge, look in `docs/escalations/pending.md` and
  `docs/escalations/pending-archive.md` for the newest decision that quotes `ROUTE retro S<N>`. With none, merge. With one, merge only
  when its `**Operator reply:**` line names a message later than the checkpoint, or when
  `scripts/ai-dlc/go/ai-dlc decision verify DP-<s>-<n> --closed --release ROUTE retro S<N>` exits 0. Otherwise, or when one of the files
  is there and cannot be read, do not merge: act as on `HARD_BLOCK checkpoint` below. After the merge read
  `gh pr view <pr-number> --json state --jq .state`: on exactly `MERGED` proceed to **7a-post**; on anything else act as on
  `MERGE: HARD_BLOCK` below.

  On `MERGE: HARD_BLOCK` — branch protection, required review, failing
  checks, conflicts, a PR left open by a queue — surface the error verbatim and
  STOP: do not rotate (7a-post), do not emit the next-sprint prompt. Do NOT
  retry with `--admin`. A required review is the operator's to give; failing checks and conflicts are
  yours to clear, and then the same command runs again. `HARD_BLOCK checkpoint` means this sprint's
  routing decision at the checkpoint is neither released nor answered: settle it first, or, when the line says a file could not be
  read, mend that file; then run the same command again. On `HARD_BLOCK sprint`, mend the snapshot as it says and run the same command
  again. `HARD_BLOCK failed — state unreadable` leaves it unknown whether the PR merged: run the same command again. On an
  exit 2 with no `MERGE:` line nothing was merged: mend what it names and run the same command again. On either `MERGE: merged` line, proceed to
  **7a-post**, whose step 1 lands on the trunk or STOPs. On the
  cleanup-failed line gh has also skipped deleting the remote branch, so the
  remote `ai-dlc/retro/sprint-<N>` branch survives; it is harmless unless a
  retro is re-run for the same sprint, and then delete it by hand first.
- **If no PR was created (direct-to-main in 6c):** Skip the merge and
  proceed to **7a-post** — not straight to 7b. The artifacts are already on
  `main`, so the rotation's precondition is met and it still has to run.

**7a-post. Rotate the three merge-sensitive records (Rule 25(c)).**

`gate-log.md` and `compaction-log.md` are append-only per-sprint logs that
`check artifact-budget` marks `rotate`, whose breach message reads "a
rotation was MISSED". This is the rotation. The sprint's gate-adjudication
verdicts rotate here too (step 5b), for the guard's reason stated there. Without it that message accuses the
operator of skipping a step this file never defined.

**Runs only after the retro PR has merged** (or, on the direct-to-main path,
once the retro artifacts are on `main`). **If 7a stopped on a failed merge, do
NOT rotate** — the logs stay live until the PR is on `main`. The constraint is the
gate log: a consumer may ship a merge-time validator that reads the live
`## Gate Log: Sprint <N>` section with no archive fallback
(`validate-retro-prereq.sh` is the common one; it is consumer-provided
and absent from core). Emptying the live log before that runs turns the section
missing and the merge is denied. Rotating later is safe for every consumer;
rotating earlier is safe only for some.

The other two `rotate` artifacts — `pipeline-continuation-log.md` and
`context-mode-protection-log.md` — rotate in §4b instead, after the last step
that reads them: the §4b audit reads the flow log, and section 3 reads the
protection log. Two sites, because the two constraints differ: those must follow
their last reader, these must follow the merge.

1. Land on the merged state:

       scripts/ai-dlc/go/ai-dlc retro land

   Any non-zero exit STOPs, with or without a `LAND: HARD_BLOCK` line: no rotation and no 7b; surface what it printed
   verbatim. 7a never relies on `gh pr merge` switching the checkout to `main`;
   this is the only return to the trunk. It refuses a failed fetch, a `main` held by
   another worktree, a `main` that cannot fast-forward, and a `main` that resolved to a tag
   and detached `HEAD`. The on-disk check runs first, as in Step 1.

2. Confirm no further gate-log writes remain this sprint. Every gate-log write this sprint is
   committed before the Step 6b push, the retro gate's own entry included:
   `gate-validation.md` Check 12 is in the `GATE_MANIFEST` `universal` row, so Step 5c check 6
   appends it, one entry per dispatch. All of it is on `main` by now, through the retro PR or,
   on the direct-to-main path, through those commits. Step 3 archives it with the rest of the log.

3. Archive the WHOLE live log verbatim, rotate the other records and finish, in one call:

       scripts/ai-dlc/go/ai-dlc retro finish <N> <pr-number> [--commentary-file <file>]

   It runs, in order: the operator-commentary commit (when given); the retro scratch removal of 4b;
   the `gate-log.md` archive to `implementation-artifacts/s<N>/gate-log-archive.md` with a fresh
   `# Gate Log` header; the `compaction-log.md` archive to `s<N>/compaction-log-archive.md` IF the file
   exists (absence is a pass: "no compactions this sprint"), recreated empty; the gate-adjudication
   rotation of item 5b; the rotation commit
   `chore(s<N>): rotate gate-log, compaction-log and gate-adjudication post-retro-merge`, which touches
   only those files; the audit-anchor SHA backfill, in the follow-on commit that Step 5b licenses; the TERMINAL Pipeline
   Position write (`current_step_file retro.md`, `last_completed_step_file 'retro.md (sprint <N> closed —
   retro PR merged, records rotated)'`, `last_gate_passed` untouched, the routing-record keys dropped) with
   `snapshot update`, committed as `chore(s<N>): finalize snapshot — sprint <N> closed`; and ONE
   `git push origin main`. Issue it with `run_in_background: true`, then end the turn and wait for its
   notification, which carries the exit code. A log
   holding more than this sprint (a missed prior rotation) is archived whole under the sprint you
   are closing, and its span goes in the archive's first line (`<!-- covers s<first>..s<N> -->`), never
   in the filename; `finish` writes that line itself. Act on the `FINISH:`, `ROTATE:` or `REPORT` line it prints, never on the push output's
   last line, and never `--no-verify`. Exit 0: the sprint is closed and pushed. Look for a `REPORT` line first:
   with one, the push failed, so give that line to the operator in ONE line and stop,
   whatever `HARD_BLOCK` line follows it; when that line says the pause flag could not be touched, tell the operator that too. The next session puts the fix as a timed decision, as at the Step 6 push.
   With none, a `FINISH:` or `ROTATE:` line carrying `HARD_BLOCK`, or an
   exit 2, STOPs the close: do not commit by hand, read the refusal,
   repair, and re-run `finish`; a rotation already done is skipped. On `FINISH: REPUSH` the
   pre-push hook refused HEAD once, so re-run `finish` once, the same way; it commits nothing new and
   pushes the same HEAD.

5b. **Rotate this sprint's gate-adjudication verdicts.** `finish` runs

       scripts/ai-dlc/go/ai-dlc gate rotate-adjudication --sprint s<N> --apply

   It moves every `_bmad-output/gate-adjudication/*.verdict.json` whose
   `gate_series_id` names sprint `<N>`, with that verdict's `.repair*.md` and
   `.authorization.md` sidecars, to
   `_bmad-output/implementation-artifacts/s<N>/gate-adjudication/`, byte-verified,
   and refuses with a non-zero exit and nothing written on any integrity failure. Legacy
   verdicts carrying no `gate_series_id` stay. The gate-remediation-guard check of `ai-dlc-hook`
   picks its live pass by nonce across the whole directory, so a closed sprint's
   dispositioned FAIL stays live until the next sprint's first verdict lands and
   denies every lead edit in between; measured on the reference consumer as two
   `GATE_REMEDIATION_DENIED` events naming the prior sprint's `sprint-review`
   nonce and six clerical edits routed through remediators. Rotation removes the
   affordance. A non-zero exit here is a HARD_BLOCK: do not commit, read the
   refusal, and investigate before re-running. When the refusal says verdicts carry a
   `gate_series_id` no `--sprint` selector can match, the remedy is the escape it
   prints, one line per id, in the order printed:

       scripts/ai-dlc/go/ai-dlc gate rotate-adjudication --sprint s<M> --series '<exact-id>'

   Run each line as printed, which is a dry run. Confirm `s<M>`, which is a hint the
   rotator inferred and never applies itself. Then add `--apply`.

   **A `--series` run may itself exit 1 and print a `--legacy-through` remedy.** Apply that
   remedy the same way, as a dry run first and then with `--apply`, then re-run the
   `--series` line before re-running the close. When the refusal prints another remedy, a re-stamp of the verdict it names,
   follow that one.

   **After the last `--series` move, re-run `--sprint s<N> --apply` above; the close is done only when it exits 0.**
   A run that moved this sprint's verdicts and exits 0 with a WARN naming such verdicts
   is not a HARD_BLOCK; apply the same printed lines before the commit. The same run
   exits 1 when it would leave one of them as a FAILing live pass, and that refusal is
   a HARD_BLOCK like any other.

   **Confirm every hinted sprint against the sprint-close commits before adding `--apply`.**
   Read `TZ=UTC git log --date=format-local:%Y%m%dT%H%M%SZ --format='%ad %s'` for this repo's sprint-close commits and check that the
   id's oldest verdict nonce falls after the previous sprint's close and before `s<M>`'s close.
   A line printed `--sprint s<N>` with `NO HINT`, or a hint those commits do not confirm, is
   a timed decision (`escalations.md`, "Timed decisions") naming the id, its nonces and the candidate sprints;
   never pick the sprint before its time; that decision marks the candidate the lead recommends `(Recommended)` and cites the id's line in the sprint-close commit log it read, saved to a file, by `path:line`. A verdict minted before `gate-validation.md` "At gate entry"
   prescribed the series-id form can carry no `-s<N>-` field, and while one stays live a
   retro HARD_BLOCKS here whenever this sprint's selection is empty and an unmatchable
   series' newest member records a FAIL, re-runs included.
   A sprint's close commit is its `chore(s<N>): rotate ... post-retro-merge` commit from
   7a-post; where a sprint has none, it is the merge commit of that sprint's retro PR.

   After the last `--series` move, re-run `retro finish`; a rotation already done is skipped.

6. **Verify no-loss per file:** `finish` reads each archive back and compares it with the bytes it moved
   before it empties the live log. A mismatch prints `FINISH: HARD_BLOCK` and leaves the live log as it was:
   do not commit; investigate, then re-run `finish`. `ROTATE: HARD_BLOCK` means an archive already stands beside a
   live log: rotate that file by hand, never overwrite.

**7b. Read the next-sprint inputs.**

Issued AFTER the 7a merge. Read the six input classes below directly; there is no bundle file and no
dispatch. The lead derives the theme (7c) and authors the paste-able prompt (7d) from them **plus its own
retained retro findings** — the Step-3 improvements and Step-4 dispositions stay resident because the lead
decided them. Read, do not summarize prematurely:

1. **Current epic state.** Read the active epic file (in `offset`/`limit` chunks of at most 16 KB) under
   `_bmad-output/planning-artifacts/` (epic files are created by
   `/bmad-create-epics-and-stories` in `stories-test-strategy.md`).
   Determine:
   - Which stories in the epic are closed (`done`, or in a closing status that `.claude/skills/ai-dlc/extensions/closing-statuses.json` declares) vs remaining
   - Whether the epic is complete (all stories closed) or in-progress
   - Any epic-level acceptance criteria not yet satisfied
2. **Carry-over candidates.** From `_bmad-output/implementation-artifacts/sprint-status.yaml`,
   list any stories with status `blocked`, `deferred`, or `skipped` that
   have a rationale indicating they should return in a future sprint.
3. **Open escalations.** From `docs/escalations/pending.md`, list any
   entries not resolved during this sprint.
4. **Unexercised gates.** Any CI gate declared in `docs/retro/s<N>/retro.md`
   (this sprint's retro) that has not yet run green on a PR — these must
   be exercised in the exercise window or the next retro fails (see
   "Empirical gate validation" above).
5. **Retro improvements with sprint-N+1 follow-ups.** Any action items
   in `docs/retro/s<N>/retro.md` tagged for the next sprint (e.g.,
   "Sprint N+1 task to add weekly schedule cron" from the path-filter
   dormancy scan).
6. **Related-epic scope candidates.** From the broader epics list in
   `_bmad-output/planning-artifacts/`, identify epics that are directly
   related to the current epic (shared components, adjacent user flows,
   or explicit dependency links). These are potential scope for the
   next sprint IF the current epic is complete or nearly so.

**7c. Derive the next-sprint theme.**

Priority order when choosing the theme:

1. **Current epic not complete** → theme = continue/finish the current
   epic. Scope = remaining epic stories + any carry-over or retro
   follow-ups that block epic completion.
2. **Current epic just completed this sprint** → theme = consolidate +
   advance. Scope = retro follow-ups, unexercised gates, open
   escalations, and the most directly-related next epic as stretch
   scope.
3. **Current epic was already complete before this sprint** (sprint was
   pure carry-over or cross-cutting work) → theme = next epic in the
   prioritized list. Scope = that epic's first stories + open
   escalations.
4. **No known work remains** (no epic is unfinished or left to do in the
   prioritized list, inputs 2 to 5 of 7b are each empty, and every item in
   `_bmad-output/planning-artifacts/carry-over-backlog.md` is `CLOSED`)
   → theme = `No known work remains`. Scope = none. For input 3, only an
   unresolved `HARD_BLOCK`, `DEFERRAL_REQUEST` or `OPERATOR_DECISION`
   entry counts here.

Cases 2 and 3 apply only while a next epic exists. Where no epic is
unfinished or left to do and any other input case 4 names is not empty, the
theme is that remaining work, and no stretch scope is named.

The theme is one sentence, stated as the sprint's objective (not a
summary of inputs).

**7d. Emit the handoff block.**

Present the following verbatim to the user. The `----` lines are the
copy-paste boundaries the user requested; do not add any other content
between them.

```
Sprint [N] closed.

Next sprint theme: [one-sentence theme derived in 7c]

Scope outline (for context, not part of the prompt):
- Current epic: [epic name] — [complete | N of M stories remaining]
- Carry-over: [count] stories  ([list IDs or "none"])
- Open escalations: [count]   ([list IDs or "none"])
- Unexercised gates: [list or "none"]
- Retro follow-ups: [list or "none"]
- Related-epic stretch scope: [list or "none"]
- Pipeline carve-outs: [each tagged line the prompt carries, or "none"]
- Inputs checked: [only when no known work remains: each input 7c case 4 names, with the file read and what it showed; otherwise omit this line]

Copy the prompt below to start the next sprint.

----
/ai-dlc

[Draft prompt body — written in the same voice the user would use,
 except carve-outs (see the paragraph on carve-outs below).
 Lead with the theme. Then name the epic explicitly and say whether
 the goal is to continue it or close it out. Then enumerate the
 in-scope items from 7b in priority order: epic-remaining stories
 first, then carry-over, then retro follow-ups and gate exercises,
 then related-epic stretch scope last (marked "stretch"). Each item
 opens with its story, `CO-`, or escalation id, then its plain-language
 gloss. Keep it under ~15 lines. Do not restate already-done work.]
----
```

Replace the bracketed placeholders with actual content. The prompt body
between the `----` markers must be directly pasteable — no meta
commentary, no "here is your prompt", no surrounding quotes.

**When the theme is `No known work remains`, the block carries no
prompt.** It stops after the scope outline: omit the `Copy the prompt below`
line, both `----` lines and the prompt body, and name no scope that no
input holds. End the message, outside any fence, on the line
`Operator action: start the next sprint with your own /ai-dlc request`.

**Plain language in the handoff block.** `SKILL.md` Rule 11(a)'s
plain-language duty binds the whole block, the prompt body included: a
label the lead coined is replaced by the plain phrase it stands for,
and every id listed -- a story, escalation, gate or
requirement id -- carries a plain-language clause saying what it is.

**Each enumerated item in the prompt body carries its id.** Every story,
`CO-` carry-over and escalation item the body enumerates names its id,
with the plain-language gloss beside the id and never in its place.

**A carve-out is the close-out's proposal, never the operator's words.**
A prompt-body item that defers or excludes work from the next sprint, or
leaves an item with the operator ("X stays with me", "leave X to me",
"operator-owned, not dev work: X"), is a carve-out; marking an item
"stretch", as the placeholder requires, is not. Put each carve-out on its
own line, as an indented sub-line under the item it qualifies where it
qualifies one, and keep that item in the operator's voice without the
clause. Write the carve-out in the third
person, opening with the literal tag `[S<N> close-out proposes]`, `<N>`
being the sprint just closed:
`[S<N> close-out proposes] the <item> stays with the operator.` The tag is
the one bracketed text the pasteable body carries and is not meta
commentary: `route-fresh-start.md` Step 6 finds the line by it after the paste. List
every tagged line under `Pipeline carve-outs` in the scope outline.

Mark the pause before ending the turn (Rule 3 — the snapshot outlives
the sprint, so without the flag the Stop hook blocks this terminal
turn): `touch _bmad-output/pipeline-paused.flag`.

**STOP.**
