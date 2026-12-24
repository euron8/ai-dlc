---
name: deploy-validate
description: Deploy to production, run smoke tests, present production validation checkpoint to human
nextStepFile: STOP or next sprint
---
<!-- STEP_LOADED_TOKEN: deploy-validate -->

# Deploy and Validate (Phase 4+)

**Purpose:** Deploy all sprint changes to production, validate the
deployment, and present the Production Validation Checkpoint to the human.
Each remedial dispatch is one repair between two smoke or validation runs: Rule 28
"Split dispatch" serial exception 2.

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step deploy-validate.md#<value> 'Pipeline Position'` to the `bash scripts/ai-dlc/snapshot-update.sh` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `2` | 2. Deploy | check the deploy state with the section's own evidence command before deploying again, and check that the `pre_roll:` lines (or `pre_roll: none`) were written before any deploy command ran |
| `3` | 3. Smoke Tests | re-run the smoke tests |
| `4` | 4. Visual Verification | read the evidence directory and capture only the missing screens |
| `4b` | 4b. Deferred-AC discharge verification | read the discharge rows written so far and verify every owed AC whose latest row is not GREEN or WAIVED-BY-RULING; join the layer-entry audit, if one was dispatched after smoke (its teammate row, record `layer-entry-audit.txt`), before §5 |
| `5` | 5. Production Validation Checkpoint | if the layer-entry audit's record `layer-entry-audit.txt` is absent, join the audit, or on a consumer with no `extensions/` or `overrides/` directories write `n/a (unlayered)` to the record; then read the checkpoint document written so far in `offset`/`limit` chunks of at most 16 KB and finish it |
| `6` | 6. Wait for Human | re-read the checkpoint's Decisions for You block and wait; do not route |
| `7` | 7. Post-Validation Routing | route from the operator's recorded decision |

## EXECUTION SEQUENCE

**Step entry.** The first action of this step, before any other write, is `bash scripts/ai-dlc/snapshot-update.sh --set current_step_file deploy-validate.md 'Pipeline Position'` (the same write `bash scripts/ai-dlc/deploy-validate-run.sh enter` makes). The `scripts/ai-dlc/deploy-validate-run.sh` subcommands named below carry the mechanical parts of this step; the lead's own work is four judgments: red-smoke triage and fix dispatch, the post-activation reads after any live mutation, §4b predicate discharge or re-deferral, and the checkpoint's `### What Was Built` and `### Decisions for You`.

### 1. Pre-Deployment Check

Verify all sprint stories have passed all three gates (code review, QA,
story validation). If any story has not passed, do not deploy — go back
to implementation.

Then run `scripts/ai-dlc/sprint-status.sh check-stories --require-done` and
read its exit. `0` — every story is `done`; proceed. `1` — one or more
findings, each printed; a `NOT DONE` finding on a `review` story is a story
past gate 3 whose closing writer never ran, so do not deploy: dispatch its
closing writer (`implementation.md` section 3, item 4; READ AND FOLLOW (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
`_gate-procedures.md`, "Bounded-join beat" for its brief and join) and re-run. A `NOT DONE`
finding on any other status: do not deploy; follow that finding's own text.
`3` or `4` — read them as
Check 5 of `gate-validation.md` does; neither is a pass. The flag keys on
`status` only; a `done` story with no `deferred_acs` field is printed as a
REPORT, and writing that field remains the closing writer's duty.

### 2. Deploy

SKILL.md Rule 32 touchpoint I applies before the deploy.

**Read the project's operations protocol before deploying.** Read
`docs/operator-runbooks/deploy-protocol.md` (in `offset`/`limit` chunks of at most 16 KB) when it exists; otherwise read the
`## Project Operations Protocol` and `## Deployment Commands` sections of `CLAUDE.md`. Its
pre-deployment checks, rollback procedure and approval-required operations bind this step
and every ops dispatch it makes. An operation that text says the operator performs, or calls not
an agent action, is the operator's act: it is asked for and never put on the timed route. One it
says needs approval is put there as an act that cannot be undone (`escalations.md`, "Timed
decisions"). The `ops` seat prepares it; the lead runs its one command itself, through
`timed-decision.sh pre-act`.

**Every decided value that ships was released first.** Before the first deploy command run
`bash scripts/ai-dlc/timed-decision.sh arm --before-deploy --sprint S<N>`, exit 0 required. An
address, a wallet or a secret with no operator source is the operator's to supply.

**Pre-roll reads run before the first deploy command.** Before
`{deploy_command}` runs, the lead reads every owed predicate as §4b does
(the story's `## Deferred ACs` entry, or the QA verdict for a pre-migration
story). For each arm whose stated result needs a read or record that
PRECEDES a roll — an arm marked `pre-roll:`, or any unmarked clause that
compares a time against a roll, a task `startedAt` or a deploy start, or
requires a record to exist before the roll — the `ops` seat runs that read
now. It records one line per arm in this sprint's `## Gate Log: Sprint <N>`
section, in a `deferred_ac_discharge` block that §4b later appends to:
`pre_roll: <story> <AC id> unit=<deployable unit> at=<UTC ISO-8601 the read itself captured> epoch=<epoch> <command> -> <verbatim output, or path:line of the seat record holding it>`,
or `pre_roll: none` when no owed arm needs one. When an arm's read does not
meet its stated result, that unit's roll waits until a new read meets it,
or the lead re-defers the arm by §4b item 2 before the roll; the arm's
`pre_roll:` line ends `held` or `re-deferred <CO id>`. A `pre_roll:` arm
never ends `NOT-YET-DUE`: an arm whose precondition is unmet ends `held`
(the roll waits) or `re-deferred <CO id>`. Other units' rolls are
not held. Before any later roll of a unit in this step (fix-forward,
redeploy), the arms whose predicate binds that roll are read again the same
way.

**The marked arms come from a script.** `bash scripts/ai-dlc/deploy-validate-run.sh pre-roll <N>`
prints one skeleton `pre_roll:` line per `pre-roll:` arm in each sprint
story's `## Deferred ACs` section, every field `<<PRE-ROLL READ>>`; the
lead pastes them into the `deferred_ac_discharge` block, the `ops` seat
replaces every placeholder with its read, and the lead adds a line for each
unmarked arm the script does not list. `bash scripts/ai-dlc/deploy-validate-run.sh discharge <N>`
prints any `FAIL discharge pre-roll-skeleton` line; the lead runs it before `{deploy_command}`,
and no unit rolls while one prints.

<!-- {deploy_command}: Your project's deployment command.
     Examples:
     - docker compose build <service> && docker compose up -d <service>
     - kubectl apply -f k8s/
     - vercel deploy --prod
     - ./scripts/deploy.sh production
     Adapt the deployment steps below to match your infrastructure. -->

Run the project's deployment command:
```
{deploy_command}
```

If your project requires pre-deployment configuration checks (e.g.,
environment selection, resource scaling, migration status), run those
before deploying.

**The `{deploy_command}` that merges the sprint PR writes the sprint-merge record.**
Right after the merge, on the sprint branch and before any other deploy-validate
commit, it runs this block with `<N>` the sprint number, `<pr-number>` the sprint
PR, `<pr-head>` the PR's head commit as merged and `<squash>` the squash commit on
the trunk, each sha in full:

```bash
# deploy-validate Step 2: record the sprint-PR merge
bash scripts/ai-dlc/deploy-validate-run.sh record-merge <N> <pr-number> <pr-head> <squash>
```

A `RECORD: HARD_BLOCK` line STOPs deploy-validate: correct the values and re-run the
block. Retro Step 1 reads this record to carry the post-squash commits.

A correction to a committed record is a re-run of the block with the corrected values; commit
explanatory prose as
`_bmad-output/implementation-artifacts/s<N>/sprint-pr-merge-correction.md`,
never in the record.

### 2a. Destructive one-time operation (Hard Gate — only when the sprint fires one)

**Placement: BEFORE the operation is fired.** Skip when the sprint fires
none. A destructive one-time operation is any single mutating action whose
blast radius is stored state rather than the deployed artifact — a bulk
DELETE or prune, a TRUNCATE, a backfill, a mass-update, or a config lever
that triggers one.

The agent STAGES it and the operator FIRES it, per Rule 13's carve-out.
Each firing needs explicit in-session operator authorization recorded per
action, or a timed decision naming that one action with
`**Act performer:** operator`; a standing "proceed" or a resume prompt is not
authorization, and one acknowledgement never covers a batch. A MATCH
authorizes staging; it never authorizes firing.

Before soliciting that authorization, the lead MUST verify the go/no-go
probe exercises the operation's own blast radius, not a steady-state proxy:

- **Scope, not rate.** The probe MUST estimate the work this one operation
  performs — the row or byte count it will touch, and the single-operation
  duration that implies — and gate on whether that exceeds the loop,
  interval, or timeout budget it runs inside. A steady-state lag or rate
  reading is NOT a valid probe for a one-time bulk operation.
- **Liveness must be absolute, not differential.** A health signal used to
  clear the operation MUST be an absolute progress reading against an
  INDEPENDENT source, wall-clock-anchored. A delta between two
  internally-sourced values reads healthy when both freeze together, and
  cannot distinguish "caught up" from "both stopped."
- **Wrong-tool refusal.** If the only safe way to run the operation is
  offline or bounded, the in-line lever MUST NOT be flipped to do it.
  Route to the offline tool.
- **Falsify the probe: can it read GREEN while the operation is actively
  failing?** If yes, the probe is invalid and this gate is not met.

Record the probe-scope validation, or the offline-route decision, in the
gate log. The operator-approval row MUST cite which operation the probe
exercised. A probe-scope-invalid operator approval is a gate defect, not an
operator error.

**Minimum mechanism (Rule 26(c)).** Failure caught: an operator authorizing
a destructive operation on a probe that cannot observe it, which is how a
green go/no-go precedes a freeze. False-positive cost: none — the step
self-skips when no destructive operation is fired, and when one is fired the
probe statement is work the authorization already required. Removal
condition: retire when the deploy path can only stage destructive operations
through a bounded tool that cannot be run in-line.

### 2b. Deploy-freshness gate (Hard Gate — where deploy exposes a running-artifact digest)

**Placement: AFTER deploy, BEFORE smoke tests.** For EVERY deployable
unit with changed paths in the sprint diff, the lead MUST prove the
just-built artifact is the one actually running before smoke tests run.

<!-- {running_digest_command}: read the CONTENT DIGEST of the artifact
     currently running in the target environment (e.g. the image digest
     of a running container/task, a build hash from a version endpoint).
     If your deploy model has NO queryable running artifact (static site,
     serverless function, published library), you have no digest to read:
     skip the digest equality check and assert freshness via the
     fallback below (rollout/publish timestamp > merge timestamp). -->

1. Read the CONTENT DIGEST of the artifact currently running in the
   target environment ({running_digest_command}).
2. It MUST equal the content digest of the artifact just built and
   pushed for this sprint; also confirm the rollout/start timestamp is
   newer than the merge.
3. If the running digest does NOT match the built digest for any changed
   unit, the deploy did NOT happen: the gate FAILS, smoke tests MUST NOT
   run, and the lead returns to the deploy step.

**Where the deploy model exposes no running-artifact digest**, this gate
does not vacuously pass: assert freshness on the rollout/publish
timestamp instead — it MUST be newer than the sprint merge — and record
in the gate log that no digest was available.

For each changed unit run `bash scripts/ai-dlc/deploy-validate-run.sh freshness <unit> <built-digest> <running-digest> <rollout-epoch> <merge-epoch>` with the digest read by `{running_digest_command}`; its `FAIL freshness` line is the gate's FAIL.

**Freshness MUST be asserted on the running-artifact CONTENT DIGEST (or,
in the fallback, the rollout timestamp), never on a re-pointable
pointer** (image tag, deployment/task revision id, release id or
handle). A force-redeploy re-pulls the SAME revision, so such a pointer
is EXPECTED to stay UNCHANGED after a successful redeploy — asserting
freshness on an unchanged pointer is a FALSE-FAIL that masks a real
deploy.

**Minimum mechanism (Rule 26(c)).** Failure caught: merge succeeded but
the new build never became the running artifact (stale deploy), so smoke
would green-light the previous sprint's code. False-positive cost: a
legitimate no-op redeploy where the built digest genuinely equals the
prior running digest — resolve by confirming the rollout timestamp is
post-merge, not by digest alone. Removal condition: retire only if
deploy tooling is made to fail closed on a non-fresh rollout.

### 3. Smoke Tests (Hard Gate — Non-Skippable)

**Hard smoke enforcement.** The smoke test full profile MUST run at
every deploy-validate regardless of which paths changed. "No service
deploy" does NOT exempt the sprint from smoke verification — scripts
modifying smoke-test infrastructure, thresholds, or operational
behavior MUST be verified against live infrastructure. A deploy-validate
gate log entry without `smoke_run_evidence` (the tee'd output path or
CI run ID) FAILS the gate unconditionally. The same entry without the
four fields below FAILS the gate the same way.

If live infrastructure is unreachable (VPN down, SSM broken, cloud
outage), file HARD_BLOCK — do NOT present PVC without smoke evidence.
Restoring access is the operator's act: that entry never goes on the timed route.

**§3b's and §4b's read-only work is dispatched beside smoke, not after it.**
When §2b's freshness gate passes, the lead dispatches §3b's telemetry and
config-value reads and §4b's predicate reads and `literals` check to the
`ops` seat, to run while §3's smoke run runs; every verdict stays the
lead's. Each read records its own capture time. A §3b
verdict and a §4b row are written only once what they need holds: §3b's
`PASS` and a §4b `GREEN` row only after §3's smoke run is green, and a read
taken against a build that a later roll replaced is taken again against the
new roll before any verdict cites it.

<!-- {smoke_test_command}: Your project's live smoke test command.
     Examples:
     - python3 -m pytest tests/test_smoke.py -v
     - npm run test:smoke
     - ./scripts/smoke-test.sh
     The command should test the live deployed instance, not a dev server. -->

Run live smoke tests and **capture output**:
```bash
{smoke_test_command} 2>&1 | tee test-results/smoke-test-output.txt
```

**Classify every first-run failure before reading the verdict.** The
`smoke_run_evidence` record carries four fields beside the output path,
and each is written even when its value is zero or `none`:

- `first_run_failures` — the count of tests that failed on the first run.
- `transient_failures_cleared_on_retry` — the count, the test ids (or
  the path of a file listing them), and WHERE the clearing retry is
  recorded: the tee'd output path of the re-run, or the value
  `in-run retry, same output` when the smoke harness retries inside the
  run and the retry is in the same captured output.
- `persistent_failures` — the ids of every test still red, verbatim as
  the runner printed them.
- `per_action_attribution` — one row per live mutation made between two
  smoke runs: the action, the tee'd output paths of the run before it and
  the run after it, and the test ids whose pass-or-fail state changed
  across that pair. The value `none` when no live mutation was made.

**A failure is transient ONLY when a retry cleared it with NO ACTION BY
THE LEAD between the runs** — no redeploy, no code change, no config or
infrastructure change, no dispatch of a teammate. Environment settling
on its own (a rollout finishing, a service restart completing) counts
as transient. Every other failure is persistent, including one that
went green only after the lead acted: that is a fix, and the test is
recorded under `persistent_failures` with the fix that cleared it.
**One live mutation per smoke run.** A live mutation is any action that
changes what the smoke reads — a redeploy, a config, flag or
infrastructure change, a data write, a teammate's fix reaching the
environment. Re-run the smoke after every live mutation, before the next
one is made, and record the pair in `per_action_attribution`; two
mutations between one pair of runs leave the clearing unattributable,
and the record MUST say so rather than credit either action. A §2a
destructive one-time operation fired by the operator is a live mutation
under this rule, the same as one the lead makes.
`first_run_failures` equals the transient count plus the persistent
count; a record where it does not is incomplete. Every test in
`persistent_failures` makes the smoke run red and enters the loop below;
the verdict turns PASSED only on the re-run that follows the loop's fix,
and when the loop is exhausted its HARD_BLOCK path applies. Transient
failures do not enter the loop, and they are never folded into a pass
count.

**Minimum mechanism (Rule 26(c)).** Failure caught: a flat verdict that
reports a run whose first-run failures were all transient and a run
with one real failure in the same words, so the reader of the gate log
cannot tell which classes were in the run, and a failure the lead
cleared by acting is presented as one that cleared by itself; and
several live mutations between two runs, after which no record can say
which action cleared which failure. False-positive cost: four lines in
one gate log entry per smoke run, one smoke run per live mutation, and
a harness that prints no per-test ids forces the lead to capture them. Removal condition: retire once the smoke harness emits the
first-run / retry split as structured output that a script reads into
the gate log.

**The four fields are written from the run's junit XML.** `bash scripts/ai-dlc/deploy-validate-run.sh smoke <N> <first-run-junit.xml> [<retry-junit.xml> | --in-run-retry <ids-file>] [--no-action] [--attribution <text>]` writes `smoke_run_evidence`'s `first_run_failures`, `transient_failures_cleared_on_retry`, `persistent_failures` and `per_action_attribution` to `_bmad-output/implementation-artifacts/s<N>/smoke-record.txt` and prints them. A first-run failure is transient only when the retry junit shows it passing and `--no-action` is passed, which asserts that the lead acted in no way between the runs; every other failure is written as persistent. When the harness retries failing tests inside its own run and writes no second junit, put the ids it reported passing on that retry, one per line (pytest nodeids or junit ids), in `<ids-file>` and pass `--in-run-retry <ids-file>`: each listed first-run failure is written transient with WHERE `in-run retry, same output`. Copy the printed fields into the gate-log entry.

**Smoke tests MUST pass.** If any smoke test fails:
1. Do NOT proceed to the Production Validation Checkpoint.
2. Diagnose the failure — is it a deployment issue or a code issue?
   Before routing, search `docs/escalations/pending.md`,
   `docs/escalations/pending-archive.md` and `docs/retro/s*/retro.md`
   for the failing test's id (`steps/retro.md` owns the retro path and
   the archive move, `escalations.md` "Terminal-entry archival" the
   escalation archive). The only thing that releases item 6 is a prior
   escalation entry in one of the two escalation
   files, that has a terminal status and an `Operator authorization:`
   line (`escalations.md` owns both) and names the failing test id
   verbatim, the id the smoke output reports; or names exactly the
   final `::` segment of that pytest node id as a whole token, where
   that segment is the final segment of exactly one failing id in this
   run's smoke output. Two failing ids that share a final segment do not
   match, and a prior name that is only a prefix or substring of a longer
   token does not match. The final-segment branch applies only when the
   prior entry's name carries no `::`; a qualified prior name
   (`Class::test_x`, `path.py::test_x`) must equal the reported id
   verbatim, else the fallback below applies. Each failing id is matched
   on its own: a release covers only the id it matched, and every
   unmatched failing id goes to item 6 as written. Terminal means the
   entry's `**Status:**` field carries one of the terminal statuses
   `escalations.md` lists, not a status word in prose elsewhere in the
   entry. A matching entry releases the id only when it is the newest
   terminal entry, in either escalation file, that names the id under
   this match rule, and it lists that id in its
   `**Deferred through:** S<n> | <id>[, <id>...]` field (item 6 writes
   it), with the current sprint at most n and n at most the sprint its
   header names plus 3. An older entry naming the same id is superseded
   and releases nothing. A newer terminal entry that names the id
   without listing it in a `**Deferred through:**` field (a `do-now`, a
   `descope`, or an entry that only cites a release) supersedes the
   same way and releases nothing itself: an entry that only cites a
   release under `### For Your Information` or in the gate log defers
   nothing. The newest entry is the one with the latest
   `YYYY-MM-DD[THH:MM[:SS]]` prefix among its `Operator authorization:`
   lines, compared by date and then by time; two entries on the same
   date where either stamp lacks `THH:MM`, or a stamp with no such
   prefix, leave the newest undecided. On a release the lead authors
   nothing terminal and files no item-6 entry: it cites the prior entry under
   `### For Your Information` and in the gate log, by file:line, with
   that entry's `Operator authorization:` line verbatim, quoting both
   the failing id as the smoke output reports it and the id as the prior
   entry names it. Any other disposition falls back to item 6 unchanged,
   with the prior ruling shown beside the Decision: an entry with no
   `Operator authorization:` line, a disposition found only in a retro
   doc, a different test id, the same test id failing a different
   assertion than the one the entry names, or an entry whose own words
   scope it to another sprint or condition. The same fallback applies
   to a superseded entry, an entry that does not list the id in a
   `**Deferred through:**` field, an entry whose `**Deferred through:**`
   sprint is earlier than the current sprint or later than the sprint
   its header names plus 3, an entry whose header names no sprint, and
   an undecided newest entry. An entry whose
   `**Status:**` field is not terminal, even if prose later in it says
   RESOLVED, falls back the same way. Nothing other than
   such a prior entry releases the checkpoint, and the smoke verdict
   stays FAILED either way.
3. If code issue: dispatch `dev` to fix the code and its tests (READ AND
   FOLLOW `_gate-procedures.md`, "Bounded-join beat" for its brief and
   join); the lead then re-deploys and re-runs smoke tests. Only the code edit is
   delegated. The lead's own work in this loop is the dispatch, the
   commit, the re-deploy and the smoke re-run, under Rule 28 (a)
   Orchestration; a lead that edits product code here is applying a
   fix inline, which Rule 28 makes a lead-conduct finding.
4. If deployment issue: dispatch the `ops` teammate to fix the
   deployment (READ AND FOLLOW `_gate-procedures.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`), "Bounded-join beat"
   for its brief and join), re-deploy, and re-run smoke tests. The `ops`
   brief tells it to Read `docs/operator-runbooks/deploy-protocol.md` first
   when it exists, otherwise the project's `CLAUDE.md` "Project Operations
   Protocol" and "Deployment Commands" sections (native Read, never
   `ctx_*`): its agent definition does not load `CLAUDE.md`.
5. Repeat until all smoke tests pass.
6. When the loop is exhausted — every diagnosis run, both routes taken,
   the test still red — the smoke verdict stays FAILED and the loop stops
   being the answer. File a Tier 1 `HARD_BLOCK` in
   `docs/escalations/pending.md` carrying the tee'd smoke output path and
   the failing assertions verbatim, and STOP. The operator records an
   explicit disposition on that entry — `approved-deferral` / `do-now` /
   `descope` — per Rule 13 + Rule 12 Tier 1. That
   recorded operator disposition, never the lead's own reading of the
   failure, is the only thing that releases the checkpoint, and it
   releases the checkpoint without changing the verdict: the smoke
   result is FAILED under every one of the three. The disposition
   question marks one of `approved-deferral`, `do-now` and `descope`
   `(Recommended)` and cites the `HARD_BLOCK` entry by `path:line`.
   The lead puts the
   disposition as ONE timed decision (`escalations.md`, "Timed decisions") that also names
   the last sprint a deferral covers, whose options are exactly
   `Deferred through S<N>` to `Deferred through S<N+3>`, N the current
   sprint, which the entry's header names as `S<N>`, one of them marked
   `(Recommended)`, and whose question text cites the `HARD_BLOCK` entry by
   `path:line`; the deferral's lifetime is the operator's to set. That sprint is used only when the disposition is `approved-deferral`. On
   an `approved-deferral` the lead writes
   `**Deferred through:** S<n> | <id>[, <id>...]` on the entry, in the
   same edit as its status, with n from that sprint and each failing
   test id the deferral covers as the smoke output reports it. When the operator answered, the
   entry's first `Operator authorization:` line quotes both answers
   whole, a ` (Recommended)` suffix included, in question order, as its one quoted text,
   `"<disposition answer> Deferred through S<n>"` (for example
   `"approved-deferral Deferred through S<n>"`). No other disposition writes the
   field.
   The decision's `(Recommended)` line carries `RESOLVE <the entry's header>` and both values (for
   example `approved-deferral, Deferred through S<n>`). When it was released unanswered, the entry
   carries `**Timed decision:**` in place of the quote and the field takes its value from that line. A
   `do-now` that redeploys names its command there as an act that cannot be undone.
A deployment with failing smoke tests is a broken deployment. Do not
present it to the human for validation.

**The checkpoint carries the failing smoke evidence, not a summary of
it.** Where a recorded `approved-deferral` disposition releases the
checkpoint over a red smoke run, the `Deployment` block reports
`Smoke tests: FAILED` and the `Escalation Log` block names the
HARD_BLOCK id, the recorded disposition, the tee'd output path, and the
failing assertions as captured. A checkpoint that reports a smoke pass,
omits the smoke line, or narrates the failure in place of the captured
output is a forged checkpoint, and the deferral it rests on is void.

**Minimum mechanism (Rule 26(c)).** Failure caught: a red smoke run with
no reachable repair, which the loop above alone answers only with an
unbounded stall — and the stall's practical exit, a lead who clears the
gate on its own authority and presents a checkpoint with the failure
summarized away. False-positive cost: one HARD_BLOCK entry and one
recorded disposition line per smoke run the fix loop cannot clear.
Removal condition: retire once a checkpoint cannot be presented over a
red smoke verdict without a structurally-enforced operator gate.

Verify the deployed build contains expected changes:
```bash
# Adapt verification to your deployment type:
# - Web app: grep deployed JS/CSS bundle for expected component/function names
# - API: curl health endpoint and verify response
# - Service: check version endpoint or deployment metadata
```

**Log all command outputs.** Gate validation check #8 requires this
evidence. Do not summarize — capture the actual output.

**Layer-entry audit (Rule 27, layered consumers only).** When §3's smoke run is
green, dispatch an `analyst` to run beside the read-only §3b, §4 and §4b work:
it runs `scripts/ai-dlc/validate-layer-entries.sh` and writes its exit code, its summary line
and every ERROR and WARN line to
`_bmad-output/implementation-artifacts/s<N>/layer-entry-audit.txt`. It reads and
reports only; the lead repairs any ERROR it returns. On a consumer with no
`extensions/` or `overrides/` directories, dispatch nobody: the lead writes
`n/a (unlayered)` to that file.

### 3b. Function Verification (Hard Gate — Non-Skippable)

Smoke tests verify availability; this gate verifies FUNCTION. A
dead-but-warm service passes health checks and smoke tests while
doing no work. Before presenting the PVC, probe the production
work-execution telemetry (execution log, processed-work counters,
job/queue completion records — whatever records the system doing
its job) and verify the deployed feature has actually executed its
function.

<!-- {function_verification_command}: A read-only probe of your
     production work-execution telemetry. Examples:
     - count rows in an execution/audit log table since deploy
     - query a processed-work or completion-event metric
     - grep production logs for completion events on the changed path -->

- Expected work appears in the telemetry → PASS.
- Attempts present with zero successes, or expected activity
  absent → FAIL. HARD_BLOCK: do NOT present the PVC; root-cause
  first.
- Zero expected activity in the window → NOT_EVALUATED, never PASS.
  Inject or trigger a controlled event on the changed path and read its
  record; PASS needs that event. `bash scripts/ai-dlc/deploy-validate-run.sh quiet <attempts> <event-id|none>`
  prints the verdict and exits 1 on `none`.

**A NOT_EVALUATED verdict has an owning story.** NOT_EVALUATED here means
`quiet 0 none`: a window with zero attempts and no event, whose `quiet` line
reads NOT_EVALUATED; it is not the FAIL bullet above. Attempts with zero
successes stay under that FAIL bullet and its HARD_BLOCK, whatever label
the script prints. Each NOT_EVALUATED a function-verification read records,
in §3b or in a function-verification read repeated after a checkpoint
decision, goes on one line under
`function_verification_evidence` (not `deferred_ac_discharge`) naming the
owning story (the story whose diff changed the path, or the escalation id
when no story owns it), the AC or `AC: none`, the predicate, and a CO id
appended to the carry-over backlog as §4b item 2 appends one
(`CO-S<N>-<descriptor>`, `**Status:** OPEN`); there is no `deferred_acs`
id to remove. The checkpoint's Function verification line reads
`NOT_EVALUATED — <CO id>`. NOT_EVALUATED alone is never a HARD_BLOCK. An
owed deferred-AC arm read in §4b follows §4b's verdict set and clearing
list, never this paragraph.

**Config-gated feature activation check.** For every requirement
whose behavior depends on a configuration or feature-flag value, the
pipeline MUST trace that flag to its actual PRODUCTION value and
confirm it holds the state the requirement needs before reporting the
requirement verified. "The feature exists in the code" is NOT evidence
it is active in production — a config-gated requirement is unverified
until its live value is read. Read the value from the running
production system (the config, environment, or parameter store the
deployed code actually consumes), never from a repo default or the
intended value. Catches: a requirement that passed code review, QA,
and smoke while its gating flag stays off, or set wrong, in
production — the feature ships dark and its regression or absence
passes every green gate undetected. False-positive cost: one
read-only lookup of each gating flag's live value; no write, no deploy
risk. Remove when: no deployed requirement's behavior depends on a
configuration or feature-flag value.

**Post-activation live-log check (gated features).** When a feature
is activated during deploy-validate by writing a config flag, env
var, or runtime parameter, read PRODUCTION logs after activation and
confirm the newly-reachable code path actually fired. Silence is not
proof of success, and test output is NOT evidence of production
firing; the evidence MUST be production log lines anchored to a real
post-activation event. Catches: an activation that silently no-ops —
the deploy reports success while the newly-reachable path never runs.
False-positive cost: one read-only production log or telemetry read
after activation. Remove when: deploys no longer activate features by
changing configuration at deploy time.

Capture probe output verbatim in the gate log under
`function_verification_evidence`. A deploy-validate gate log entry
without it FAILS the gate.

### 4. Visual Verification (UI Sprints — Evidence Required)

Visual confirmation runs inside the §3 browser smoke: the `playwright` run with `--trace on` covers every new or modified UI surface, and its `.zip` trace path is the evidence this section's last item names. The operator is asked to confirm visually only when the sprint has no automated browser surface, and that confirmation is recorded as `USER-CONFIRMED`.

If `is_ui_epic == true`:
- Fetch deployed application endpoints
- Verify every new/modified UI surface renders correctly with production data
- Compare against documented mockups (from ui-direction step)
- For any drift: dispatch a `dev` teammate (role-bound per Rule 19) to correct
  the UI source (READ AND FOLLOW `_gate-procedures.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`), "Bounded-join beat"
  for its brief and join); the lead then redeploys and re-verifies. Redeploy and
  re-verification are deploy-gate orchestration (Rule 28a) and stay on the lead.
  The fix-forward `dev` brief names the browser spec files covering the drifted
  surface, and the dev's deliverable file records either their run (invocation,
  pass/fail counts) or why they could not run. When they could not run, the lead
  runs them against the redeployed instance before re-verifying, and records that
  run's invocation, counts and `.zip` trace path in the Deploy Status Report row
  as the `playwright` evidence this section already names. A could-not-run
  record is not a pass. Pass `--trace on` to `npx playwright test`; a config with
  no `trace` setting records none by default, and the flag overrides it.
  That run is part of the lead's re-verification, deploy-gate orchestration under Rule 28a as the redeploy is.
- **Document results:** List each surface verified, whether it matched
  the mockup, and any drift found/fixed. Gate validation check #9
  requires this evidence.
- **Name the evidence kind with the token Check 5 reads.** In the Deploy
  Status Report row of this sprint's `## Gate Log: Sprint <N>` section,
  write `USER-CONFIRMED` for a visual check the operator confirmed, and
  `playwright` with the trace path for an automated one — both when both
  ran. Check 5 of `scripts/ai-dlc/validate-mandatory-rules.sh` accepts
  `USER-CONFIRMED`, or `playwright` only on a line that also carries the
  run's `.zip` trace path, and FAILs a `web/**` sprint whose section carries
  neither; a could-not-run row does not count.

### 4b. Deferred-AC discharge verification (Hard Gate — Non-Skippable)

Every AC deferred at an earlier gate with a `deploy-pending` discharge
predicate (see `qa.md` "Deferred-AC discharge predicate") comes due here.
For EACH such AC, its named discharge predicate MUST run against
production (the `ops` seat runs it beside smoke, §3) and the lead MUST
confirm the stated result — GREEN — before the sprint is done. Capture each predicate's command/query and its live output in the
gate log under `deferred_ac_discharge`. A deferred AC whose predicate is
not run, or runs non-green, BLOCKS done: it is either a HARD_BLOCK (the
promised behavior is absent in production) or a re-deferral with a fresh
recorded predicate — never a silent pass.

The owed ACs are listed per story in `sprint-status.yaml` as
`deferred_acs: [AC5, AC6]`, in both canonical views (written by the
closing writer, a code-reviewer dispatched after gate 3, at `done`). Clear
each id, in BOTH views, only by one of:

1. **Discharged GREEN** — its predicate ran against production and returned
   the stated result, recorded under `deferred_ac_discharge`. Remove the id.
2. **Re-deferred** — first append it to
   `_bmad-output/planning-artifacts/carry-over-backlog.md` as an OPEN item
   `CO-S<N>-<descriptor>` (ID grammar and `**Status:** OPEN` floor owned by
   `carry-over-evaluation.md`) carrying the AC and its fresh predicate, then
   record that CO id against the AC under `deferred_ac_discharge`, THEN
   remove the id.
3. **Waived by operator ruling** — a `WAIVED-BY-RULING` row is recorded
   under `deferred_ac_discharge`. Remove the id. A `FAIL` left under the
   waiver owes §5's Red-gate dispositions slot with token `descope`. The
   `HARD_BLOCK` id a waived AC owes is the waiver entry's own when that entry
   is a Tier 1 `HARD_BLOCK`; otherwise the lead files a `HARD_BLOCK` that
   cites the waiver's `**Operator authorization:**` or `**Timed decision:**` line, disposition
   `descope`. The Red-gate dispositions line and the Locked-requirement
   coverage line quote the `WAIVED-BY-RULING` entry id beside that
   `HARD_BLOCK` id.

When a story has no id left, write `deferred_acs: []`. Never delete an id
on any ground other than item 1, 2 or 3. `sprint-status.sh close` (retro Close-Out Sweep) exits
3 and writes neither view while any story still carries an id, or carries
the field in any shape other than one single-line `[..]` list.

**A scope ruling never clears an owed AC.** A lead ruling that narrows or
interprets an owed AC is not a clearing ground; the id clears only through
item 1, item 2, item 3, or a combination of them. The ruling either quotes the AC's own words that
leave the part out (an interpretation), or is a narrowing whose excluded
part goes through item 2 with its own CO id and predicate (the split form).
The lead adds a dated line under the AC's `## Deferred ACs` entry,
`scope_ruling <YYYY-MM-DD>: <retained scope> / excluded: <part> -> <quoted AC words | CO id>`,
never opening with `- **<id>**` (an AC-form line mints a strategy id); the
same line under `deferred_ac_discharge`; and one line in the checkpoint's
`### For Your Information`. An AC that maps to a locked requirement is also
marked under **Locked-requirement coverage** below, as its struck-or-reworded
`(lead interpretation)` bullet rule states.

**Each discharge row ends in one verdict from a closed set.** A row under `deferred_ac_discharge` reads
`discharge: <story> <AC id> unit=<deployable unit> at=<UTC ISO-8601 the read captured> epoch=<epoch> <command> -> <verbatim output, or path:line holding it> <VERDICT>`.
Rows are appended, never edited; while the id is still owed, the latest row for a story's AC governs. The verdicts:
- `GREEN` — every conjunct of the predicate as written ran against production and met its stated result.
- `FAIL` — the predicate ran with its precondition met and did not meet its result: a `HARD_BLOCK`, item 2, or item 3.
- `NOT-YET-DUE` — the precondition the predicate itself names (an operator action, an event, a time) has not happened at the read. The row quotes the predicate's words naming the precondition and carries a read of the precondition's state taken at the same `at=`. A predicate run before its precondition is recorded NOT-YET-DUE, never FAIL. NOT-YET-DUE never clears an id: before §5 presents, a later row for that AC is `GREEN`, `FAIL` or `WAIVED-BY-RULING`, or the AC goes through item 2. A precondition that cannot happen before §5 goes through item 2.
- `WAIVED-BY-RULING <escalation entry id>` — an operator ruling cleared the AC, or cleared or rewrote any conjunct of its predicate. The entry is RESOLVED or OVERRIDDEN and carries `**Operator authorization:**` naming the AC. A rewritten conjunct is also recorded `old -> new` under the literal-correction rule below. A waived AC is never written as GREEN: a row is `GREEN` only when every conjunct of the ORIGINAL predicate ran and met its result. A lead ruling is never a waiver; the scope-ruling paragraph above binds it. A WAIVED-BY-RULING AC is never evidence for `delivered`: its locked requirement takes the `descoped` or `partial` path of **Locked-requirement coverage** in §5, with the `HARD_BLOCK` id item 3 names and its `descope` token.
- A later `GREEN` row that supersedes a `FAIL` names what changed between the two reads (the precondition event, a later roll, an `old -> new` correction, or the `WAIVED-BY-RULING` entry); one that names no change does not supersede it. Re-running the same predicate on the same deployed sha is not a change.
- A row written after the AC went through item 2 discharges the CO's predicate and is recorded against the CO id.

**Read each owed predicate from the story file.** The lead reads each owed
AC's predicate from the story file's `## Deferred ACs` section, which the
closing writer writes at `done` (`.claude/team-roles/appendix/code-reviewer-closing-writer.md`): each entry
opens with `- **<id>**` and cites the QA verdict it was copied from.

**An entry matches its id with qualifiers after it.** An entry whose bold
opens with the owed id followed by a qualifier inside the bold, such as
`- **AC21 (EXISTENTIAL).**`, is that id's entry. The id ends at a space,
`(`, `.`, `,` or the closing `**`, never at another id character, so an
owed `AC2` does not match `- **AC21 (EXISTENTIAL).**`.

**A story file with no `## Deferred ACs` section is a pre-migration story.**
Fall back to the QA verdict for its predicate and record the fallback under `deferred_ac_discharge`.

**A missing entry is a closing-writer defect.** When the section is present
and an owed id has no entry opening with that exact id, or the body is `None.` beside a non-empty `deferred_acs`,
report it in the gate log as a closing-writer defect, then run the predicate from the QA verdict.

**Check every literal against the deployed sha before running the predicate.**
The deployed sha is the commit the production deploy was built from. Record it as `deployed_sha: <sha>` under `deferred_ac_discharge` before checking any literal.
Check each literal the predicate names against the DEPLOYED sha; a pinned fence whose sha is not the deployed sha is re-run at the deployed sha first.
A literal the deployed sha does not carry: correct the predicate against it
and record the correction under `deferred_ac_discharge` as `old -> new`, or
re-defer the AC by item 2 above. Never a silent substitution.

Run `bash scripts/ai-dlc/deploy-validate-run.sh literals <deployed_sha> <literal>...`. The predicate runs and the discharge or re-deferral stay the lead's.

**A pre-roll arm is GREEN only on a read taken before the roll.** Its
`pre_roll:` epoch is earlier than the rollout epoch on that unit's
`PASS freshness <unit>` line (§2b), and its output meets the stated result.
For a unit with no running-artifact digest, §2b's fallback writes no
`PASS freshness` line; the comparison point is the rollout/publish timestamp
that fallback asserted newer than the merge, recorded in the gate log beside
its record that no digest was available, and a fallback record carrying no
such timestamp leaves the arm not GREEN. When a unit rolled more than once in
this step, the comparison is against the roll the predicate binds, which is
the unit's first roll in this step unless the predicate names another; a read
taken between rolls never discharges an arm bound to an earlier roll.
A read taken after the roll never discharges it; an arm with no `pre_roll:`
line takes the HARD_BLOCK-or-re-deferral path above. The comparison time is
the time the read itself captured, never the gate-log write time. Where the
predicate names a different comparison time, record the change as
`old -> new` under the literal-correction rule above ("Never a silent
substitution").

Append each `FAIL literal:` line that `literals` prints under `deferred_ac_discharge`; a GREEN row carrying `old -> new` quotes one of those literals.

`bash scripts/ai-dlc/deploy-validate-run.sh discharge <N>` runs after the last discharge row is appended; a non-zero exit blocks §5.

**Minimum mechanism (Rule 26(c)).** Failure caught: an AC deferred to
"verify after deploy" that no step ever re-checks, so the sprint closes
with an unverified acceptance criterion. False-positive cost: one
predicate run per deferred AC — the predicate the AC already named — plus
one `git grep` per literal that predicate names, run against the deployed sha.
Removal condition: retire once deferred-AC predicates are collected and
run automatically at deploy time.

If a layer-entry audit was dispatched at §3's green smoke exit, join it (`_gate-procedures.md`, "Bounded-join beat") before §5 presents the
checkpoint; retro's close-out gather reads the record and does not run the audit again.

### 5. Production Validation Checkpoint

Present to the human:

```
## Production Validation Checkpoint

**Sprint:** [sprint ID/name]
**Status:** Deployed and smoke-tested

### What Was Built
[Bullet list of features/fixes delivered]

### Deployment
- Services deployed: [list]
- Smoke tests: PASSED / FAILED
  - First-run failures: [first_run_failures]
  - Transient, cleared on retry: [count; test ids or path; where the
    clearing retry is recorded]
  - Persistent: [persistent_failures, ids verbatim, or none]
- Function verification: PASSED / FAILED / NOT_EVALUATED — <CO id>
- Visual verification: PASSED / N/A
- Layer-entry audit: [the layer-entry-audit.txt lines, joined by " | ", exactly as `deploy-validate-run.sh pvc` prints them; "not run" when the record is absent]

### Gate Log
See: _bmad-output/implementation-artifacts/gate-log.md

### Fix-Forward Cluster
- Cluster members: [enumerated PR subjects]
- Cluster count: [count] against the project's declared threshold
- Excluded: [PR, which exclusion, rationale]

### Escalation Log
See: docs/escalations/pending.md
- DECIDED_AUTONOMOUSLY entries: [count] — review recommended
- DEFERRAL_REQUEST entries: [count] — approval needed
- HARD_BLOCK entries: [count, should be 0 or resolved]
- Red-gate dispositions: [for each gate verdict left FAILED under a
  recorded operator disposition — the HARD_BLOCK id, the disposition
  token (approved-deferral / do-now / descope), the captured evidence
  path, and the failing output verbatim]

### Locked-Requirement Coverage
See: _bmad-output/planning-artifacts/s<N>/locked-requirements.md
- [one line per bullet of this sprint's LOCKED_REQUIREMENTS block,
  verbatim]: <kind>: delivered — <evidence> / deferred / descoped /
  phased — <the story or stories that deliver it>
  / partial — <each clause: delivered — <evidence>, phased — <story>,
  operator-owned — <LR id>, or undelivered>
  - [<kind> is operation / artifact / constraint / decision; an operation's
    evidence is the gate-log file:line of this deploy's §3, §3b, §4 or §4b
    record and the id of its row showing the action succeed on each target,
    with <the writing service's deployed sha> beside that row id]
  - [for each deferred or descoped bullet, each undelivered clause of a
    partial bullet, and each bullet deferred and
    then delivered — the HARD_BLOCK id, with a plain-language clause
    saying what it is, and its disposition token
    (approved-deferral / do-now / descope)]
- [carried from an earlier checkpoint of this plan: one line per bullet it marked phased, and each phased clause of a line it marked partial]
- [no locked-requirements.md for this sprint: none recorded]

### Decisions for You
[One item per decision owed at this checkpoint, or "none":]
- [The decision asked, one sentence; the escalation entry id it comes from, with a plain-language clause saying what it is, if any]
  - [Option] (Recommended): [its effect and the value it leaves in force] — [the consequence of choosing it]
  - [Option]: [its effect and the value it leaves in force] — [the consequence of choosing it]

### For Your Information
[One line per DECIDED_AUTONOMOUSLY entry, citing its id and stating what an override would undo; one line per standing-ruling release §3 item 2 cites, never omitted; then any other item that asks nothing of you, or omit those other items]

### Next Steps
[If multi-sprint: "Sprint 1 of N complete. Awaiting your validation
before proceeding to Sprint 2."]
[If single sprint: "Sprint complete. Retro will run next."]
Operator action: [the exact reply that validates the sprint, or the fixes to name first, and an answer to each item under Decisions for You; then the time this sprint is routed on without a reply]
```

**The checkpoint is rendered from records.** `bash scripts/ai-dlc/deploy-validate-run.sh pvc <N>` prints the checkpoint skeleton. The lead writes `### What Was Built` and `### Decisions for You`, marks each coverage line by the rules below, records the cluster exclusions, and presents the result.

The checkpoint is written to `_bmad-output/implementation-artifacts/s<N>/production-validation-checkpoint.md`, and `bash scripts/ai-dlc/deploy-validate-run.sh discharge <N> --checkpoint` exits 0 before it is presented.

**Plain language in the checkpoint.** `SKILL.md` Rule 11(a)'s
plain-language duty binds every line of this checkpoint: every id and
check number carries a plain-language clause saying what it is, and a
label the lead coined is replaced by the plain phrase it stands for. A
slot that requires the id or text verbatim -- a Locked-Requirement
Coverage bullet, a persistent-failure id, failing output -- keeps it
unchanged, with the clause beside it or after the quotation, never
inside it.

**Fix-forward cluster accounting.** The checkpoint MUST report the
post-deploy fix-forward PR cluster: the PRs merged to the trunk after
this sprint's main merge commit and up to its retro merge. The members and the
count before exclusions are the ones `pvc` prints. Compare the count after exclusions
against the cascade-depth threshold the project declares; over it, the lead MUST treat the sprint boundary
as breached — stop the fix-forward loop, close this sprint by running
its retro against the cluster-start state, and re-plan the remaining fix
work as its own sprint. THREE classes are excluded from the count, and
each exclusion MUST be recorded at the checkpoint with the PR and its
rationale: pre-merge iterations on the sprint branch before the main PR
merged (including a force-push rebuild, which counts as one PR);
pipeline-infrastructure PRs that touch no service path and trigger no
deployment; and operator-directed reverts of a DECLINED deliverable,
where the whole revert-plus-cleanup event counts as zero. A revert of a
deliverable that passed every gate and then regressed in production is a
cluster member regardless of who approved the revert.

**A fix-forward PR's push and merge are not operator asks.** It is pushed
from a clean worktree at its own tip,
merged when its checks are green, and reported under `### For Your
Information` in this section. An approval the operator already gave for a
fix is not asked again. This does not touch the sprint PR's merge approval
or the destructive-operation authorization, and a consumer rule that names
a fix PR's merge as an approval seam still binds.

**Minimum mechanism (Rule 26(c)).** Failure caught: a cascade of
fix-forward PRs after deploy, each individually small and green, which
no step ever counts — the sprint boundary dissolves and the instability
the cluster is evidence of reaches the retro as a handful of unrelated
fixes. False-positive cost: one `git log` enumeration at the checkpoint,
plus one recorded line per excluded PR. Remove when: the trunk audit
derives the cluster and its exclusions mechanically, so the checkpoint
reads a computed count rather than an enumerated one.

**Locked-requirement coverage.** The checkpoint's Locked-Requirement
Coverage block carries one line per bullet of this sprint's
LOCKED_REQUIREMENTS block (`_bmad-output/planning-artifacts/s<N>/locked-requirements.md`),
each marked delivered, deferred, descoped, phased or partial. The locked-requirement rule
in `steps/retro.md` §4a binds here, at the checkpoint: every deferred or
descoped bullet, and every bullet deferred and then delivered in this
sprint, needs a Tier 1 `HARD_BLOCK` carrying the operator's recorded
disposition, and the block quotes that entry's id and disposition token.
An operator's acceptance of a degraded branch on a Tier 1 `requirement divergence` `HARD_BLOCK` (`qa.md` Validation Checklist) is a `descope` of the omitted action alone, never `delivered`: the bullet is marked `descoped`, and its line names that action and quotes the `HARD_BLOCK`'s id and its `descope` token.
Every line names its bullet's kind before its mark: `operation` (the bullet requires the deployed system to do, or be able to do, something while running; a bullet saying "able to", "support", "working", "creates" or "sends" is an `operation` bullet), `artifact` (a repository file, setting or document), `constraint` (something must not happen or must stay unchanged) or `decision` (the operator chose not to build, or to accept, something).
An `operation` bullet is `delivered` only on the gate-log `file:line` of a §3, §3b, §4 or §4b record from this deploy together with the id of the row in that record that shows the bullet's action succeeding: a work-execution record id, a transaction id, or the id of a smoke or browser test that performs that action.
That row names the bullet's target, and a bullet naming several targets cites one such row for each of them.
"This deploy" is any deploy made under this sprint's deploy-validate, each later roll included, never a prior sprint's; the line names, beside each cited row, the deployed sha of the service that wrote the row, so the operator can see a stale row, and no rule reads that sha as a verdict.
Not admissible for an `operation` bullet: a unit, integration or test-double result; a health-only or availability-only record; a record none of whose rows names the bullet's target; a §3b zero-expected-activity PASS; a `NOT_EVALUATED` record.
An `artifact` bullet's evidence is the trunk merge sha and the `file:line`, or a verification command's output, at the deployed sha; a `constraint` bullet's evidence is `honoured —` and a read showing the forbidden event absent, beside its control; a `decision` bullet's evidence is the captured operator answer's `file:line`. A `decision` bullet a timed decision released cites `timed DP-<s>-<n>` instead.
A bullet some of whose clauses are delivered and some not is `partial`, never `delivered`, unless its one undelivered action is a degraded branch the operator accepted, which is `descoped` as above; a `partial` line names each delivered clause with its evidence and each other clause as `phased — <story>`, `operator-owned — <LR id>` or undelivered.
A `phased —` clause is one a later phase of the same Rule 14 plan delivers: it owes nothing until the plan's final checkpoint, every `phased` rule below applies to it as to a `phased` bullet, and at that final checkpoint one not delivered is an undelivered clause.
An `operator-owned —` clause is one that the operator's own locked text, a bullet carrying no `(lead interpretation)` label, assigns to the operator or excludes; it owes no disposition. A `(lead interpretation, timed DP-<s>-<n>)` label counts as that label.
Every undelivered clause of a `partial` bullet owes the Tier 1 `HARD_BLOCK` with a recorded disposition that a deferred bullet owes, and the checkpoint is withheld for it as for a deferred bullet.
A bullet a later phase of the same Rule 14 plan delivers is marked
`phased — <the story or stories that deliver it>`.
Each cited story carries the requirement's LR id in its own
LOCKED_REQUIREMENTS block, verbatim or in any form
`steps/stories-test-strategy.md` §2a permits (`requires_context:`
included), and its status in `sprint-status.yaml` is not `done`.
A bullet split across phases cites every story that carries a part of it.
A `phased` bullet owes no disposition until the plan's final checkpoint
— the one after which no story of the plan remains not `done` in
`sprint-status.yaml` — where any bullet not delivered counts as deferred
and owes its `HARD_BLOCK`.
At a later checkpoint of a Rule 14 plan the block also carries every
bullet an earlier checkpoint of that plan marked `phased`, read from that
earlier sprint's `locked-requirements.md`.
It carries every `phased —` clause of a line an earlier checkpoint of that plan marked `partial` the same way.
A `phased` line citing no story counts as deferred at any checkpoint.
A `phased` line citing a story that is `done`, or one that does not carry
the LR id, is not `phased` and counts as deferred.
A bullet that slips its planned phase becomes deferred the moment it
slips.
A sprint that ships no `locked-requirements.md` reports `none recorded`
in the block.
**The checkpoint is not presented while any locked requirement that
needs one lacks a recorded disposition.**
The channel is the one a red gate already uses: the lead files the Tier 1
`HARD_BLOCK` in `docs/escalations/pending.md`, puts it to the operator on the
timed route with no pause flag, holds the checkpoint until it is settled, and
records the disposition — `approved-deferral` / `do-now` /
`descope` — on that entry with its `Operator authorization:` or `Timed decision:` citation.
An operator reply to the checkpoint does not stand in for a recorded
disposition.
A `(lead interpretation)` bullet the operator confirmed, or a timed decision released (named `timed DP-<s>-<n>` and never as the operator's words) (`requirements.md` §3), is marked by its kind like any other, one struck or reworded is marked `descoped` quoting its `HARD_BLOCK` id and `descope` token, and one still unanswered at the checkpoint is a requirements-gate defect: report it and treat the bullet as deferred, owing its `HARD_BLOCK`.

**Minimum mechanism (Rule 26(c)).** Failure caught: a generic checkpoint
reply accepted as the operator's word on a locked requirement left
undelivered, so the sprint enters retro without the lock-slip ever being
put to the operator as a decision; and an `operation` bullet marked
`delivered` on unit tests, a health-only smoke run or a function check
whose rows never name the bullet's target, while the deployed system has
never performed the action there, or a bullet only some of whose clauses
shipped marked `delivered` whole. False-positive cost: one coverage line
per locked requirement naming its kind, one cited record row per target
of each delivered `operation` bullet, plus the `HARD_BLOCK` each
non-delivered bullet or undelivered clause already owes under Rule 13.
Removal condition: retire once the coverage
block is derived from the locked-requirements file and the escalation
log, and presentation is refused mechanically while a non-delivered
bullet has no matching disposition.

**A locked-requirement `approved-deferral` names what it parks and until when.**
The lead names the last sprint the deferral covers in the same timed decision
as the disposition, as section 3 item 6 puts it, and, when the operator answered, the entry's first
`Operator authorization:` line quotes both answers as item 6 states. On an
`approved-deferral` the lead writes `**Deferred through:** S<n> | <CO-id>[, <CO-id>...]`
on the entry, in the same edit as its status, naming every `CO-` item of the
carry-over backlog the deferral parks. A deferral that parks no `CO-` item
is scoped to the sprint its header names, `S<N>`, and writes
`**Deferred through:** S<N>` with no ids. `steps/carry-over-evaluation.md`
§4 asks the operator again about each parked item once its sprint has passed.

**Dispositions known at the same point are put together, each under its own heading in the message that ends the turn.** Before the first disposition of section 3 item 6 or §4b, run `bash scripts/ai-dlc/deploy-validate-run.sh pvc <N>` and mark its Locked-Requirement Coverage lines by the rules above, so every locked requirement that owes a `HARD_BLOCK` disposition is known together with the smoke and deferred-AC dispositions. Put every disposition known at that point, and any live-mutation authorization known at the same point, together. One known earlier is never held back to batch it (`rule-bodies/rule-11.md`, dispatch, then ask).

**A question whose options do not change what happens next is not asked.** "No action needed — proceed?" is such a question: report the item under `### For Your Information` and proceed.

**Decisions for the operator.** The checkpoint asks the operator for the
validation in `### Next Steps`, which stays its closing ask, and for the
items in `### Decisions for You`; it presents anything else it shows
under `### For Your Information`. Every item you would put in front of the
operator, whatever its source -- an escalation entry, a carry-over, a
baseline test failure, an open issue -- goes under exactly one of those
two blocks or is left out, and no other list of open items is presented;
the `### Escalation Log` counts are not such a list. Each item under
`### Decisions for You` takes the shape `SKILL.md` Rule 11(a) gives every
decision put to the operator. Every open `DEFERRAL_REQUEST` and every
open `HARD_BLOCK` -- one whose `**Status:**` is not terminal and that
carries no recorded `**Operator authorization:**` -- is a decision, built
from its entry's `Decision/Question`, `Options` and `Impact if skipped`
fields and citing its id; a locked requirement's `HARD_BLOCK` is not,
since it is resolved before the checkpoint is presented. Every
`DECIDED_AUTONOMOUSLY` entry is one line under `### For Your
Information` citing its id, never left out, so the operator can
override it. That line states what the override would undo. An item that asks nothing of the operator -- a status, a
fact already acted on -- goes under `### For Your Information` or is left
out, never under `### Decisions for You`; with no decision owed that
block reads `none`. Each is its own timed decision in the message section 6 ends the turn on
(Rule 3 pause (b)), never an `AskUserQuestion`. An item the
operator answers by reporting an act follows Rule 11(a)'s attested-act
paragraph.

**Decisions that sprint review deferred.** Every operator decision `sprint-review.md` defers to this step, except a scope decision, is an item under `### Decisions for You`, in the shape above. The source is the open `OPERATOR_DECISION` entries (`**Status:** OPERATOR_DECISION`) in `docs/escalations/pending.md`, which `sprint-review.md` writes; each open entry becomes one item.

**Minimum mechanism (Rule 26(c)).** Failure caught: a checkpoint section
listing open items in place of decisions, so the operator has to ask what
each one wants of them and the validation costs a round trip.
False-positive cost: one block per checkpoint, `none` when nothing is
owed. Removal condition: none while the checkpoint asks the operator
anything besides validation.

### 6. Wait for Human

**End the turn on the checkpoint, on the timed route.** Set no pause flag. The message holds, in this
order: the checkpoint body, whose `Operator action:` line asks for a review of the deployed
instance; one timed decision per item under §5's `### Decisions for You`; and last the one that
routes the sprint, whose `(Recommended)` line carries `ROUTE retro S<N>`, or `ROUTE next S<N>` when
more sprints remain (`escalations.md`, "Timed decisions"). The routing entry repeats that literal on
its `**Decision/Question:**` line and carries `**Reversible:** <the snapshot-update.sh command that
sets this step again>`.

Until the stated time the human may:
1. Review the deployed production instance
2. Answer each item under §5's `### Decisions for You`, open `HARD_BLOCK` and `DEFERRAL_REQUEST` entries included
3. Override any `DECIDED_AUTONOMOUSLY` entry listed under §5's `### For Your Information`, or a standing-ruling release cited there
4. Confirm validation or request fixes

A generic validation reply is not a disposition: each locked
requirement that needs one under §5's locked-requirement coverage rule
keeps its own recorded `HARD_BLOCK` disposition.

### 7. Post-Validation Routing

After the human validates, or the routing decision's time has passed with no reply:

The route is written only by `bash scripts/ai-dlc/deploy-validate-run.sh route retro|next <N> DP-<s>-<n>`,
after `bash scripts/ai-dlc/timed-decision.sh proceed DP-<s>-<n> --release ROUTE retro|next S<N>` exits 0, or, when the operator
replied, by `route retro|next <N> --operator-reply '<that message's heading in operator-requests-history.md>'`.
It prints that reply: one that asks for fixes, or answers only some of the items, is not a
validation. On exit 1 nothing was written; act on the `ROUTE: HARD_BLOCK` line.

- If **human requests fixes:** dispatch `dev` for the fixes, `code-reviewer`
  to re-review the changed files, and `qa` to re-validate affected stories
  (READ AND FOLLOW `_gate-procedures.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`), "Bounded-join beat" for each brief
  and join); the lead then redeploys, re-validates the deploy gate, and presents the
  checkpoint again. Only the code edit is delegated — the redeploy and the
  checkpoint re-presentation stay on the lead.

- If **multi-sprint and more sprints remain:** Update sprint-status.yaml,
  then run the `route next` form above, and then **READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/implementation.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)

- If **single sprint or final sprint:** Proceed to retro, once every
  locked requirement that needs a disposition under §5's
  locked-requirement coverage rule carries its recorded `HARD_BLOCK`
  disposition — the operator's validation reply is not one.

  1. Refresh `## Pipeline Position` in `_bmad-output/pipeline-snapshot.md`
     FIRST, with the `route retro` form above and never by hand. It writes
     `current_step_file: retro.md`,
     `last_completed_step_file: deploy-validate.md` (production validation
     checkpoint confirmed). Leave `last_gate_passed` as it stands — this step
     runs no `gate-validation.md` gate, so there is no new gate to record, and
     overwriting it would claim one. Without this write the last field on disk
     still names this step, and a later session reads a shipped sprint as
     pending deploy work.
  2. **READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/retro.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
