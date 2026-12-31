---
name: sprint-review
description: Sprint-level adversarial review + party mode on complete sprint output
nextStepFile: ./deploy-validate.md
---
<!-- STEP_LOADED_TOKEN: sprint-review -->

# Sprint Review (Phase 4)

**Purpose:** Final sprint-level review across all stories before
deployment. Adversarial review + party mode on the complete sprint.

Execute all sub-skills back-to-back without pausing for human input
between them. An operator decision this step raises, scope excepted, is filed as
an open `OPERATOR_DECISION` entry (`**Status:** OPERATOR_DECISION`) in `docs/escalations/pending.md` for
`deploy-validate.md` §5's `### Decisions for You` and the step continues; a
scope decision goes on the timed route (`escalations.md`, "Timed decisions"), and this step
issues no `AskUserQuestion`:

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step sprint-review.md#<value> 'Pipeline Position'` to the `scripts/ai-dlc/go/ai-dlc snapshot update` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `0` | 0. Local-tree freshness precondition | re-run the freshness count; when it is not 0 and a member of this review was already dispatched, read section 1's "A Step 0 restart on a changed tree is a new round" before the tree moves; then re-run `story integrate` unless its refreshed summary is already committed for this tree; a summary that opens with `SUITE-NOT-FINISHED` or `SUITE-NOT-ADMITTED` is re-run also when committed |
| `1` | 1. Sprint-Level Adversarial Review | decide the adversary and every seat from the section's "After a compaction or a resume" list before any dispatch, and read section 2 of this file too, because the party round and the disposition that list leads to are there |
| `2` | 2. Sprint-Level Party Mode | read section 1 of this file too and decide the adversary and every seat from its "After a compaction or a resume" list before any dispatch; when this pass's `sprint-review-resolution-p<P>.md` exists, do not disposition again, and run the `Seam D` evaluation if it has not returned CONTINUE for this pass |
| `3` | 3. Fix and Re-Validate | read this pass's `sprint-review-resolution-p<P>.md` and send out only the findings it routes to a repair or a fix that have no repair record, no fix commit and no live dispatch; then the code reviewer's re-review, and QA on the tip it approved; then re-run `story integrate`, and run a further adversary pass, alone, only when a fix batch added story code to the sprint tree (section 1, last paragraph) |
| `4` | 4. Gate Validation and Proceed | re-run `check handoff strategy` until it exits 0, then run the `Seam B` auto-handoff evaluation; on CONTINUE run the section's `gate arms` and `gate close` calls, then read `deploy-validate.md` |

## EXECUTION SEQUENCE

FIRST ACTION, before anything else in this step: run
`scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file sprint-review.md 'Pipeline Position'`.
It overwrites the existing `current_step_file` bullet in
`_bmad-output/pipeline-snapshot.md` rather than adding a second live one; leave
`last_gate_passed` and `last_completed_step_file` as they stand.

### 0. Local-tree freshness precondition

Before any sprint code is read for review, the reviewer MUST assert the
local checkout is not behind the integration branch. Run:

```bash
git fetch origin main
git rev-list --count HEAD..origin/main   # MUST be 0
```

A non-zero count means the local tree is STALE — it is missing commits
already merged to `origin/main` (e.g. a squash-merged sprint PR), so the
review (and any deploy built from this tree) would read code that does
NOT match the release-bound branch. STOP: when a member of this review was
already dispatched, first do (1) to (3) of "A Step 0 restart on a changed
tree is a new round" (Step 1); then fast-forward or rebase onto
`origin/main`, then restart the review on the fresh tree.

**Minimum mechanism (Rule 26(c)).** Failure caught: a review/deploy that
reads a local tree missing commits already merged upstream (stale-tree
drift-clobber). False-positive cost: effectively none — count 0 is the
steady state; cost is one `git fetch` per review. Removal condition:
retire only if read-time freshness becomes structurally guaranteed
(reviews always run on a freshly-checked-out `origin/main`-current tree).

Then re-run `scripts/ai-dlc/go/ai-dlc story integrate` with the same arguments `implementation.md` §7 gives it, including `--onto <sprint branch>` and
`--suite-summary _bmad-output/implementation-artifacts/s<N>/integration-suite-summary.txt` (commit the refreshed summary); its `--suite` is the
registry's runner. A `RESULT FAIL` goes to dev teammates, and Step 1 starts only on a `RESULT PASS` tree; `SUITE-NOT-FINISHED` in the summary is a run that was cut off and `SUITE-NOT-ADMITTED` one whose suite was not run; neither is ever a PASS. The re-run takes `--sprint <N>`, is called with the Bash tool's `run_in_background: true` and waited on for its completion notification, and a `SUITE-ADMISSION: ESCALATE` from it is handled as `implementation.md` section 7 says.

### 1. Sprint-Level Adversarial Review

**Join every spawn on its DELIVERABLE** — one
`scripts/ai-dlc/go/ai-dlc round wait --complete <path> [<path> ...]` call per wave of
seat, shard and cross files and the adversary file, and the same call without `--complete` for any
other spawn's deliverable, `run_in_background: true` (`_gate-procedures.md`, "Bounded-join beat"). A hand-rolled
`until`/`while`/`sleep` wait is a Rule 29 Check A violation; gate Check 25 counts it.

**One dispatch with the party round.** Unless Step 2's intensity gate skips the party round, read
Step 2 now and dispatch the adversary and that round together. The adversary is the first `Agent`
call of the message that launches the round's first wave, and it counts in that wave's width; when a
round-dispatcher runs the round, it goes in the same message as the dispatcher's spawn. The lead
dispatches the adversary itself; it is never a row of the dispatcher's members table. Dispatch only
when no dev or `remediator` is in flight: read the tip sha once and put that one sha in the
adversary's brief and in every seat's brief.

**Join both, then fix.** The adversary's brief carries the `round mark` line. In
a wave the lead launches, one `--complete` call covers the wave's seat files and the adversary file;
in a dispatcher-run round, `--complete` joins the adversary file and the plain call joins the return
file. The adversary file is never an argument of `review seats` and is not in the party's
expected set. No fix is dispatched or applied until the adversary and every seat have joined. The
adversary and the seats do not commit; the lead commits their files after the join.

**After a compaction or a resume**, decide each member, the adversary and every seat, from the records:
- its file is complete: it has joined;
- its In-Flight Teammates row reads `in-flight`, or its spawn-ledger dispatch is live: re-arm the
  beat, never re-dispatch;
- its file is present but unfinished, with no live dispatch: read the file first;
- it has no file and no live dispatch, an errored or stopped one included: dispatch it on the sha the
  briefs dispatched with it carry, or on the tip sha when it runs alone or none was dispatched;
- the adversary and every seat are complete, and this pass's disposition file (Step 2) does not exist:
  read the adversary's file and every seat's file from disk, go to "One disposition of both finding sets"
  in Step 2 and continue from there;
- that file exists: do not disposition again. Dispatch only the findings it routes to a repair or a fix
  that have no repair record, no fix commit and no live dispatch, then continue in Step 3.

The `fan-out round ... since` line does not prove a dispatch. For a dispatcher-run round the seats'
evidence is the dispatcher's row or its `.return` file. Where the records do not say whether a member
was dispatched, it has joined if its file is complete; dispatch it only when it has no file.

**A Step 0 restart on a changed tree is a new round.** It is one when Step 0 fast-forwards or rebases the
tree after a member of this review was dispatched; Step 0's commit of the integration summary is not. In
order, before the resume list above is applied: (1) record
`fan-out round sprint-review p<P> since <epoch>` in Open Items in place of the earlier round's line, `<P>`
being the new round's, even when the adversary runs alone; (2) `TaskStop` every member dispatched before
that epoch that is still live, a round-dispatcher included, and delete its In-Flight Teammates row, never
re-arming it; (3) commit the earlier round's seat files, its `sprint-review-round.md` and its `sprint-review-cover.md`, then delete every one of them and that round's
`.return` file in a second commit; (1) to (3) come before the tree moves and are never repeated after it;
(4) dispatch the adversary under that `<P>` and every seat again, a sharded round's briefs generated
again with `round brief party` before any seat is dispatched. An adversary or disposition file of a
lower `<P>` is never this pass's. No review or disposition file written before that epoch counts as joined
or as this pass's. A member whose only file is older than that epoch has no file.

`/bmad-review lenses=adversarial` — final adversarial pass on the
complete sprint output. The lens runs inline in the dispatched adversary's own context, with
no per-lens subagent, and the review's plan is auto-approved, never an operator question.
**ONE-SHOT — the bmad skill is correct here and stays** (no loop, no verdict, no
counted exit condition; Check 24 skips this gate). The native `adversary` review
is for CONVERGENCE cycles only. Review:
- Walk through every change across all stories
- Check for cross-cutting issues (inconsistent patterns, missing
  integration points, duplicated logic across stories)
- Re-read the sprint's verbatim operator request — the one the snapshot's
  Sprint Context quotes and that Check 33 reads from
  `_bmad-output/operator-requests-history.md` — against the COMPOSED diff of
  every story, not against each story's own ACs; a clause two
  individually-correct stories fail jointly is visible only here
- Record every finding; fixes follow the disposition in Step 2. **Code changes are applied by dev
  teammates and planning-artifact repairs by a dispatched `remediator` (`_gate-procedures.md`,
  "Adversarial repair dispatch"), not inline by the lead (Rule 28); the lead owns
  disposition, not the edit.**

One adversary pass runs per composed tree. After Step 3 applies the fixes, re-running
`scripts/ai-dlc/go/ai-dlc story integrate` verifies them, its verdict replacing a second adversary pass, together with Step 3's re-review; a further
adversary pass runs, alone, only when a fix batch added story code to the sprint tree.

### 2. Sprint-Level Party Mode

**Intensity gate for lightweight.** When `validation_intensity ==
lightweight`, skip this sprint-level party mode — the single Step 1
adversarial pass satisfies the lightweight minimum. The adversary runs alone.
Disposition its findings, write the disposition file, run the snapshot update
and the `Seam D` evaluation given below, and proceed to Step 3 (Fix and
Re-Validate) with them.

`lightweight` is the only intensity this gate exempts. At `carry-over-single`,
and at every other intensity, this sprint-level party mode is REQUIRED — it is
not skipped, and gate-validation Check 20 resolves the sprint-review minimum by
reading this gate.

PM, Architect, Dev, TEA and QA walk through the
entire sprint implementation (seat word `sprint-review`). With two or more story files the round is sharded per `_gate-procedures.md`, "Validation
cycle" item 1 (Rule 28, "Split dispatch": seats x parts axis), so it is that item's per-seat
role-bound `Agent` spawns, never the `/bmad-party-mode` Skill. That means one role-bound agent per
(seat, story ordinal) from `round merge map <shard-dir>` over the sprint's stories, plus
one cross-story agent per seat that reads every story, every seat writing early, closing with
one final `seat-complete: ... sha=<hex> findings=<n>` line appended by `round mark`, and its join beat passing `--complete`. The lead's join counts the per-seat files against that map before
dispositioning, and it counts only the files that item names. That item's seats x sections axis
is for a single-document subject, not this one.
The sharded round goes out in waves bounded by the waves sentence of `_gate-procedures.md`, "Validation cycle" item 1, and Rule 28's Waves paragraph, never as one unbounded fan-out.
The message that launches the round, sharded or not, also carries the Step 1 adversary.
- Does the implementation match the requirements?
- Are there cross-cutting concerns?
- Is the test coverage adequate across the sprint as a whole?
- Record every finding; the seats edit nothing (that item's write model). **Code changes are
  applied in Step 3 by dev teammates, not by a seat and not inline by the lead (Rule 28); the
  lead owns disposition, not the edit.**

**One story is not a sharded subject.** When the sprint's `stories/` holds one story file the
round is `_gate-procedures.md`, "Validation cycle" item 1's unsharded round, not its seats x
parts round, and `round merge map` is not run. It runs through `/bmad-party-mode` as that item states;
the per-seat `Agent` shape and the map count do not apply. The expected seat files are
`sprint-review-pm.md`, `sprint-review-architect.md`, `sprint-review-dev.md`, `sprint-review-tea.md`
and `sprint-review-qa.md`, and the round record is `sprint-review-round.md`.

The record of the stories the round starts over is `sprint-review-cover.md`, written by the first seat's `round mark`.

**Minimum mechanism (Rule 26(c)).** Failure caught: a defect only the whole sprint shows, such
as a capital path left without its halt after a burn or a funds destination reachable through a
path no single story owned, and per-story defects the one-shot pass in Step 1 does not raise.
False-positive cost: one agent per (seat, story) plus one cross agent per seat. Removal
condition: measured sprints in which this round carries no unique MAJOR or CRITICAL catch that
reaches the merged code.

**Seat dispatch.** After the join beat (in a sharded round, each wave's), run `scripts/ai-dlc/go/ai-dlc review seats <seat-dir> <each expected seat file>`.
It prints `REDISPATCH <seat>` for every expected seat whose file does not end in a `seat-complete:` line,
a seat whose spawn errored (rate limit, capacity, API failure) included, and exits 1 while any remain. The
lead re-dispatches each `REDISPATCH` seat with the same brief and deliverable path and runs the command
again; the join is that command's exit 0, and an errored spawn is never counted as joined. A seat that
appended its `seat-complete:` line before its spawn errored is `JOINED` and is not redone. Exit 2 is a
refusal (seat dir missing, no seat listed), never a join.

A seat whose file ends in that line is `REDISPATCH` too when the file is not UTF-8 text, or when the line's
`sha=` is not the hash of the text above it. Re-dispatch it like any other, also when it appended the line
before its spawn errored.

**One disposition of both finding sets.** After the adversary and every seat have joined, disposition
both sets once, then route them:
- code findings from both sets go to dev teammates together, in Step 3;
- party findings on planning artifacts go through the party repair (`_gate-procedures.md`,
  "Validation cycle" item 1);
- adversary findings on planning artifacts go to one `remediator` with its own record
  (`_gate-procedures.md`, "Adversarial repair dispatch"), dispatched after the party repair has
  joined, never as an entry of the party record;
- a defect both sets report is repaired once, from the party entry.

**Record it in one Write** to
`_bmad-output/implementation-artifacts/s<N>/sprint-review-resolution-p<P>.md`: one line per finding, its
file, its id and its route or the reason it needs none. `<P>` is 1 for the sprint's first adversary pass and
one more for each further pass or Step 0 restart; the adversary's deliverable file name ends in `-p<P>.md`. The file holds
only the dispositions, never a repair.

**Once the joint disposition is recorded, run the sub-step snapshot update once.**
**Then run auto-handoff evaluation once** (see `_gate-procedures.md`
\"Auto-handoff evaluation\") at `Seam D` with the label
`sprint-review adversarial pass <P>`. If evaluation returns FIRE,
the session ends; otherwise continue. Dispatch no repair or fix of this disposition before the
evaluation returns CONTINUE. A further adversary pass runs both again
after its own disposition.

### 3. Fix and Re-Validate

If the sprint review surfaced findings that required code changes:
- Dev teammates apply fixes
- Code reviewer re-reviews affected files
- QA re-validates affected stories
- Repeat until clean

Dispatch QA re-validation on the tip the code reviewer approved, after that approval, never in
parallel with a tree that can still change.

**Core-path seam non-deferral.** When any reviewer flags an untested
integration seam (a wiring point where one component's output must reach
another for the feature to function), the disposition MUST classify the
seam as either **wiring-reachable pre-merge** — whether the real
entrypoint actually invokes the seam is a pure-software fact knowable
in-process before merge — or **environmental** — the seam is reachable
only in the deployed environment. A wiring-reachable seam on the
sprint's PRIMARY deliverable path (the path that realizes the sprint's
headline deliverable) MUST NOT be deferred to deploy-validate;
deferring it is a HARD_BLOCK (Rule 12 Tier 1). Such a seam requires an
in-pipeline mutation-RED wiring test before merge — a test that drives
the real entrypoint and FAILS if the seam is unwired (external legs MAY
be mocked; the wiring itself MUST be exercised). Only a genuinely
environmental seam MAY defer, and the lead files each deferred seam as an
OPEN carry-over item in
`_bmad-output/planning-artifacts/carry-over-backlog.md` (ID grammar and
`**Status:** OPEN` floor owned by `carry-over-evaluation.md`) naming the
seam and the live observation that discharges it, before this step's gate.
Any override MUST name the risk verbatim:
"this could merge with every gate green and ship functionally inert."
On the timed route its `(Recommended)` line carries that sentence.
Catches: a feature that passes code review, QA, and smoke yet ships
functionally inert because its core wiring seam was never exercised and
was deferred to a live-only check. False-positive cost: one in-pipeline
wiring test per core-path seam, external legs mocked. Remove when: the
sprint's primary deliverable path contains no cross-component wiring
seam reachable in-process before merge.

**Un-exercised decision branch.** Mutation coverage of a branch SELECTION
is not evidence that the SELECTED branch executes correctly live. When a
decision feature ships with a branch that no live or validation event has
taken, the lead files a passive live-validation carry-over item for that
branch here, in `_bmad-output/planning-artifacts/carry-over-backlog.md`
under `carry-over-evaluation.md`'s ID grammar: read-only observation, no
synthetic trigger, reopened by the first organic event that takes the
branch.

### 4. Gate Validation and Proceed

Before Seam B, run
`scripts/ai-dlc/go/ai-dlc check handoff strategy HEAD <every story file of this sprint>`
on the sprint branch. A fix in Step 3 that renamed a test node leaves the
`## Strategy Test IDs` cells naming the old node, and Check 21 fails them at
the gate. On exit 1, re-bind every cell its `REFUSED` lines name (fill an
empty `Kind` or `Resolves to`; point a `test` row at the node as it now
exists), commit, and re-run until it exits 0. Exit 2 is recorded verbatim in
the gate log.

*Catches:* a story's locked-requirement anchor check that passed vacuously
at the story gate, examining nothing (Check 3); a strategy-named Test ID that no
Dev Agent Record cites (Check 21); an earlier sprint's suppression still in force
(Check 2).

Run auto-handoff evaluation at `Seam B` with the label
`sprint-review end-of-step pre-gate` (see `_gate-procedures.md`
\"Auto-handoff evaluation\"). If evaluation returns CONTINUE, run
`scripts/ai-dlc/go/ai-dlc gate arms --gate sprint-review --sprint <N> --step sprint-review.md --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`,
dispatch the adjudicator it names
(`gate-validation.md`), then run `scripts/ai-dlc/go/ai-dlc gate close --gate sprint-review --nonce <gate_nonce> --sprint <N> --step sprint-review.md --transcript <this session's transcript_path>`. Check 20 loads at this
gate and reads the minimum from Steps 1 and 2 above, so the gate log entry records
`validation_intensity:` and `minimum_met:` here as it does at every planning gate.
Then:
**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/deploy-validate.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
