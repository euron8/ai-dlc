<!-- unconditional: rulings on authority and cost bind from the first turn and must reach subagents. -->

# Operator standing rulings

Standing decisions; a repeated instruction is confirmation.

## Merges are preapproved

No plan and no task stops to ask for merge authorization. Cut the branch, run the gate, merge it.

## The build process is CLAUDE.md's "Build process", and nothing more

- No build or release step outside it is run; the triggers CLAUDE.md names still bind. Every run other than a
  merge goes in parallel; merges are ordered.
- Call the advisor once immediately before every push: a hook outside the repo denies the push otherwise. The roll-call advisor
  call is `docs/roll-call.md`'s; no pre-merge advisor call.

## A consumer pull is NOT preapproved

Measure the delivery gap, write the runbook, rehearse it, report the number — then STOP. A written, rehearsed,
green runbook is READY, never AUTHORIZED; neither a `PENDING` count nor an earlier answer about WHETHER a pull
should happen decides WHEN. Never dispatch one, never hand one to a peer session, and never restate this ruling
in a status or ETA report. Before sending any peer work, check what the peer is DOING and put that state in the
question to the operator; `busy` in `ListAgents` is a reason to look further, never a green light.

## Everything is sourced and validated with ground truth

- Every claim in a plan, brief, commit message or report is derived against the working tree, with the
  derivation named. Numbers from an earlier session, a subagent or a document are hypotheses until re-derived;
  where a claim cannot be checked, say so.
- Verify once. The lead verifies a landing by content; the owner sends the sha and does not re-verify.
- Controls stay mandatory for absence claims and close verdicts, not for status messages.

## Scope is the operator's to change, never yours

A measurement may choose the MECHANISM; only the operator chooses whether the GOAL survives. Never narrow a
goal, drop an item or scale work down on your own authority. Deliver the whole scope and say what was blocked
and why.

## The output of a flawed process is UNTRUSTED

When the process that produced an artifact is broken, archive the artifact and rerun. Do not disposition it
green because it looks fine.

## Optimize wall clock where something waits, dollars where nothing does

Spawn agents liberally and in parallel; background anything long. Hands run locally as background agents,
never in the cloud: writing hands pass `isolation: "worktree"`, read-only hands none (enforcer: P15,
`scripts/validate-plan-shape.sh`). Where nothing waits, cheaper tokens win even if slower. Profile the SCHEDULE per unit first:
measurement decides the ORDER, never the membership. A hand verifies ONLY its own change: `bash -n`, its
discriminating probe, and CLAUDE.md's builder steps; the gate runs everything else. Never message a
`graph-*` session, even read-only, without an explicit operator grant.

## The lead orchestrates the box's load

Load from ai-dlc sessions on the batch is the lead's to schedule.

- An aligned analysis action plan is scheduled as builds in the same batch, one fresh session per cluster; never only as backlog items.
- A release's pre-check and push go ahead of every session run, which is held or stopped to make room. The lead alone starts a pre-check with `AI_DLC_SLOT_CLASS=release`.
- `core/scripts/slot-pool.sh` serves `release` first once class minimums are met, and tunes its own total from box readings with no fixed upper limit; a running width follows it, never above its named cap (with none, the number of units the run was given), with no run stopped. Nobody hand-sets the total; policy and tuning change only on the operator's word.
- Grant and stop on box readings, never on a count of sessions, traces or ended runs or a fixed threshold. Hot is not saturated: hold or stop for load only on about five minutes of work slowing, the newest run first, re-granted first.
- A grant is sent when the run may start and names a cap or none (none: `env -u AI_DLC_FIXTURE_JOBS`, no `--jobs`); grant session runs after a release pre-check exits, never just before its fixture section. Before granting a pregate, check its files for overlap with the bundle about to stamp or land.
- No session blocks in the foreground on the box or a run: background it and use exit notices.
- Name another project as the load's source only after a per-process check (process group, cwd).
- List a run's descendants by parent pid, then stop it with TERM to the group recorded at launch, never KILL, never the pregate pid alone; then wait until `slot-pool.sh status` shows none of its slots live and every listed pid is gone.
- Derive an ETA from recorded unit costs, never a rate.

## No needless timing runs

Cost evidence for a routine change is the gate's recorded counts (invocations.decl, exec, fork, render). Where the stated goal IS wall clock or box load, the push gate that delivers the change is the
measurement. Take no hand timing run before it, and never re-measure a quantity already on record (a gate log, the
durations record, a verdict). Decide what to change from the code and that record. A brief, dispatch or instruction to another session carries no step this file forbids its executor: delegating a forbidden action is taking it. Never ask to reconfirm a stated goal.

## The burden of verifying a change is proportional to the change

Re-run only what a change can move; carry the rest by byte-identity with a control and prove coverage by name.
The push gate is the one full verification: no hand re-runs of carriers or validators, no seeds,
no repeat reading passes, and "two agreeing counted runs" is one counted run plus the gate's. A
test that cannot be trusted to catch what it claims gets a filing against the test, never a manual re-check
around it. A change never invalidates a verdict whose read inputs it did not change; no release forces a
whole-suite re-run. Enforcer: `scripts/invalidation-guard.sh` (pre-push).

Past sprint records are historical: no update step or check spends time re-judging a closed sprint's records.

## Zero tests depend on load (BL-868)

A test whose verdict or count moves with load is a defect, fixed in the test, never tolerated with a ± row, a
widened bound, a retry or fewer jobs.

## Valid measurements are never thrown away

Record every fixture, census or gate verdict in the shared content-keyed store (`<vs>`, `CLAUDE.md`), keyed on what the run read; a push reads only `counted-<vk>`, written by `scripts/seed-verdict-store.sh`. A stopped or red run keeps every pass it recorded. Never record a verdict where no later run reads it (per-clone, per-worktree, mktemp), and never build a measurement whose results are discarded. Enforcer: `scripts/validate-verdict-identity.sh` arm W1.

## A release never waits for another release's landing

It never waits to build, rebase, verify or push; only its merge is ordered behind earlier merges. Bundle READY releases into one gate only when that cuts overall wall clock.

## Read-set traces use the sandbox tracer, and the session runs them

Run every read-set trace as `bash core/scripts/derive-fixture-readsets.sh --list "<names>" --tracer sandbox`,
with no `sudo`, in the main checkout detached at the commit to trace. A session owing a
trace runs it and commits the map. `fs_usage` and `--tracer both` are for the operator alone.

## A command handed to the operator states its runtime and its odds

Before giving the operator any command, state in the same answer how long it takes and whether it is expected
to succeed, from evidence. If the plan's precondition for it is unmet, say that instead of giving the command.

## A wall clock is a defect until it is justified

A fixture or gate taking tens of minutes does more work than its checks need. Report a cost that grew
under your own change, before and after; never quote a long wall clock as normal.

## A step with no measured value goes

A pipeline step, round or sub-step is kept only on evidence: a named failure case it prevents, and findings no
other round catches that survive to the shipped artifact. Without that the batch removes or merges it; it is
never put to the operator as a choice. Judge a rare high-consequence catch on consequence, not frequency. Every
efficiency ranking states hours removed AND dollars; a finding with no dollar figure is still a filed row.

## One backlog entry per goal

One entry per improvement goal, with a numbered work list and one done condition; fold siblings, never file
one per finding. An efficiency goal carries a baseline, the measured waste per fix, and the
outcome against it; never a target number. Baseline and outcome:
`scripts/validate-backlog-receipts.sh` E1, E2, E3b.

## Handoff gaps are out of scope for efficiency analysis

The idle time between a handoff and the next `/ai-dlc resume` is never a finding, overhead row or opportunity.
Measure in-session time only, and state the exclusion once in the method.

## A local-model lead is a goal

A defect exposed under a local lead is a pipeline fix, never a finding against the model or a reason to
recommend a hosted lead.

## Lead compaction and resume are normal operation

Never design a mechanism that refuses, or forces a re-dispatch, because the lead compacted or resumed. A
missing lead-held value degrades to the prior behaviour; it never refuses.

## Reaching the operator

`AskUserQuestion` when a decision is genuinely theirs and the answer changes what happens next; a push
notification only after a long silence. An entry's own decision rule, once a reading meets it, is applied by
the lead, never re-put to the operator. Present an operator stall as CHOICES WITH A MARKED RECOMMENDATION, not
an open question. Report on any question, on any decision, and on completion including an early stop.

Reports say in plain words what each release delivers and for whom; versions, cluster labels and BL ids only
trail. Name a session by its name (ai-dlc-xx) plus the subject.
A clock time in any message or log entry is read from `date` in that same turn, never estimated.

## Tier findings on consequence

**BLOCKER**, **DEFECT**, **NOTE**. A NOTE gets no lineage sentence and no justification paragraph. Keep locked
decisions to BLOCKER and DEFECT. Never present a dozen findings in one register.

## A closable session is stated plainly

When a peer session holds no further work (releases merged and verified, branches and worktrees cleaned up, no
slot, filing, relay or close duty owed), the lead tells the operator and messages that session CLOSABLE.

## A tightly scoped defect is fast-tracked

Fold the contract adversary's BLOCKERs and every DEFECT inside the release's own files; one hand builds
it; one tip-adversary pass, same folds; the lead adds no conditions; it takes the next free push slot,
never waiting on another release's readiness.
