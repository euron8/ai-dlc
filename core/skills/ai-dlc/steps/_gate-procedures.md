---
name: _gate-procedures
description: Procedures invoked by reference from pipeline step files (sub-step snapshot update, bounded-join beat, auto-handoff evaluation) — extracted from gate-validation.md so their bodies stay out of the resident gate path and load only at their invocation seam
---
<!-- STEP_LOADED_TOKEN: gate-procedures -->

# Gate Procedures (invoked by reference)

These procedures are invoked **by name** from pipeline step files — they are
NOT gate checks and are NOT part of the `gate-validation.md` Check 1–H2
sequence. A step file loads this file `READ AND FOLLOW`-style when it says
"run sub-step snapshot update" or "run auto-handoff evaluation at Seam <X>".
`gate-validation.md` carries a one-line forwarding pointer at each procedure's
former location.

## Sub-step snapshot update (referenced by step files)

Step files invoke this lightweight update after each validation
sub-skill and after each story transition during implementation.
Gate passages still run the full Check 14 in `gate-validation.md`;
sub-step updates are narrower in scope.

**Write items 1–3 with ONE `scripts/ai-dlc/go/ai-dlc snapshot update` call**, never one Edit per row:
`--activity`, `--open-item`, `--close-item`, `--row-add`, `--row-status`, `--row-delete` and `--set`
each carry one change, the call applies them all, runs the write-time stamp check on the lines it
added, and writes nothing on a finding (exit 1, the stamp remedy is printed) or on a target matching
zero or several lines (exit 2). Fix what it names and re-run the whole call. A trim or a move to
`pipeline-snapshot-history.md` (step 5) is `--move-to-history <section> <match>`, which appends the
line to the history file first and removes it from the snapshot second. Every snapshot write in this
procedure is a `snapshot update` op, never an Edit or Write.

Consecutive snapshot writes made in the same turn with no other tool call and no notification between
them are ONE call, ops in order: `scripts/ai-dlc/go/ai-dlc snapshot update [--snapshot <path>] <op> [<op> ...]`, applied to one
candidate, all-or-nothing. The op grammar is what `scripts/ai-dlc/go/ai-dlc snapshot update --help [<op>]` prints; do not run `--help` after a call that
exited 0.

When a step file says "run sub-step snapshot update", execute:

1. Insert a one-line entry at the TOP of **Recent Activity** (newest first) naming the
   sub-skill completed or transition observed, with timestamp and
   artifact touched (e.g., `2026-04-17T15:22Z — /bmad-party-mode
   completed on PRD — _bmad-output/planning-artifacts/prd.md`).
2. Refresh **Open Items** from current state of
   `docs/escalations/pending.md` and any open triage items. Keep any
   `fan-out round <subject> since <epoch>` line until that round's join has
   completed (Rule 28, "Split dispatch"), and any `serial re-join <file> since <sent>` line until that file is joined
   (`implementation.md`, "The re-join of a serial seat sent back by message").

   A story the lead holds is one Open Items line per prerequisite, written with
   `scripts/ai-dlc/go/ai-dlc snapshot update --open-item` and removed on dispatch with
   `scripts/ai-dlc/go/ai-dlc snapshot update --close-item`, in the grammar and close form of
   `steps/_dispatch-protocol.md`, "Held stories: the hold line and its findings".

   Run `scripts/ai-dlc/go/ai-dlc check held-stories`. On exit 1, dispatch or hold
   each UNACCOUNTED story before the next wave, re-act on each AGED-HOLD, and
   close each STALE-HOLD.

   On an UNBLOCKED, run the commands printed under it, in order, in the same
   turn. Act on each HOLD-UNEVALUABLE as that section names and merge the
   branches of each NEEDS-MERGE before dispatching. Content holds, MET and these findings are
   defined in that section. Holds come only from the committed
   `held:` lines, never from story prose; dispatch each UNBLOCKED and run each
   `run:` line printed under a MISSING-HOLD or UNDECLARED-HOLD.
3. Reconcile **In-Flight Teammates** (`agent name | role | deliverable
   path | dispatched-at | status`).
   In-Flight Teammates rows are written by the ai-dlc-inflight-row hook; the lead never adds one by Edit or Write.
   The hook takes the deliverable path from the brief's `Deliverable: <path>`
   line and stamps `dispatched-at` from the dispatch's spawn-ledger row; `-` stands in `dispatched-at` only when no record tells the time.
   **Every dispatch brief that owns an In-Flight row carries one line,
   `Deliverable: <path>`, at line start, naming one path** (the path Rule 20
   requires the brief to name, never invented to fill the cell); each sharded
   dispatch's brief carries its own path. Add this line to the brief's ending
   described in the `round mark` paragraph of the bounded-join procedure below.
   The dispatch guard refuses a background dispatch whose brief carries
   neither this line nor a `round mark` line; nothing launches, so re-send it
   with the line added.
   When a brief lacks the line the hook writes no row and you receive its
   message naming the call. Make that call, with `<ts>` the output of
   `scripts/ai-dlc/go/ai-dlc round wait-dispatch-ts <agentId>`, never a
   clock reading (`-` only when no record tells the time), and the path the brief named:

       scripts/ai-dlc/go/ai-dlc snapshot update --row-add '<agentId> <toolu_id> | <role> | <path> | <ts> | in-flight'

   When a deliverable is consumed, set that row's status with
   `scripts/ai-dlc/go/ai-dlc snapshot update --row-status <agent> delivered-reachable` if the teammate is still alive and
   you may message it again, and `scripts/ai-dlc/go/ai-dlc snapshot update --row-delete <agent>` once you will not.
   The status cell is exactly `in-flight`, `delivered-reachable` or `stopped`;
   free text goes to `--activity` or `--open-item`, never into the cell.
   This step does not delete a story's last In-Flight row while that story is
   still `ready-for-dev`.
   The one exception is a teammate STOPPED before it delivered: `steps/handoff.md`
   step 1 sets its `status` to `stopped` and KEEPS the row, because a successor
   session cannot tell a deleted row from a teammate that never existed. Do not
   delete a `stopped` row at the gate that WRITES it. **Its reader is the
   successor session, and that session discharges it**: `route.md`'s resume
   sequence deletes `stopped` rows at its first snapshot write after the resume,
   once what they record has been carried into Recent Activity or Open Items.
   A `stopped` row surviving past the resume that read it is not history, it is
   an unbounded section — this one has overrun its byte budget before.
   Rows only — no prose, no struck-through history; `status` is how a row
   says it has delivered. The row exists **from dispatch**, not only from the
   transition that follows it — a teammate
   dispatched and compacted-over before its row is written is exactly the
   teammate the lead will re-dispatch blind.
4. Do NOT refresh other sections (Pipeline Position, Sprint Context,
   Locked Decisions remain gate-scope). Do NOT re-evaluate context
   reminder thresholds here — reminder evaluation stays at gate
   boundaries per `gate-validation.md` Check 14.
5. Run the snapshot budget check:

       scripts/ai-dlc/go/ai-dlc gate verdict check artifact-budget --only pipeline-snapshot.md

   The check reports an overage inside the grace band (a `warn` line,
   exit 0) and breaches only past it.

   - **Exit 1 naming a stamp later than the current UTC time → apply the
     stamp remedy the verdict line prints FIRST, before any TRIM NOW or
     MOVE IT NOW below**, without asking: rewrite each `FUTURE` stamp to
     `date -u` in place, keep line order, add the one `CLOCK CORRECTION`
     line it spells, and re-run. Never clear this verdict by moving the
     future lines to `pipeline-snapshot-history.md`; that hides the stamp
     instead of correcting it.
   - `warn` (over budget, within grace) → note it and continue.
   - **Do NOT add `--warn-only` to this invocation.** It is `retro.md`'s
     sprint-end posture, where blocking helps nobody because the sprint is
     over. Here the sprint is running and the snapshot is still growing,
     which is the only reason this check sits between gates at all. The flag
     turns the one mechanism that catches growth *while it happens* into a
     log line.
   - **Exit 1 (past the grace band) → TRIM NOW, before the next
     sub-step.** Move superseded narrative verbatim to
     `pipeline-snapshot-history.md` (write-only), then run
     `scripts/ai-dlc/go/ai-dlc snapshot rotate _bmad-output/pipeline-snapshot-history.md --apply`,
     re-run the budget check, then continue. On a non-zero exit from the
     rotator, read its stderr and fix what it names before re-running. The rotate is here and not at
     retro because this is the site that FEEDS the history: it fires
     between gates, all sprint, which is exactly the cadence nothing was
     bounding.
   - **Exit 1 naming a section outside the seven-section schema → MOVE IT
     NOW**, same destination, same "before the next sub-step." This is the
     verdict that matters here rather than at the gate: invented sections
     accumulate BETWEEN gates, which is the only place they can, and by the
     time bytes breach they are already load-bearing in the lead's head.

   Do NOT defer the trim to a later pause. The gate (Check 14) remains
   the blocking point.

   Call it through `gate verdict`, which prints a `PASS`, `SKIP` or `FAIL` line, under it at most six of the check's own lines (a `… <k> more` line names the command that prints all), and **exits with
   the check's own status**. Do NOT hand-roll
   `check … | grep -E 'OVER|PASS'`: a pipe hands the exit status to
   `grep`, so a validator that prints FAIL and exits 1 reads as a pass.

This keeps mid-step compaction survivable: the snapshot's Recent
Activity reflects the in-flight sub-step rather than only the last
gate, and In-Flight Teammates carries the deliverable paths that let
the lead re-join its teammates instead of re-dispatching them.

The budget is checked here, not only at gates. The full Check 14 still
runs at the next gate.

## Bounded-join beat (referenced by step files)

When a step file says "join the deliverable", execute this. It is Rule 29's bounded file-wait beat, and it is the ONLY sanctioned way to wait for a teammate.

**The handle.** An `Agent` spawn returns an `agent_id`. `TaskOutput` joins a `task_id`, which only `TaskCreate`
produces — **`TaskOutput` cannot join an `Agent`**, and a `Skill` spawn returns no handle at all. Every ai-dlc
teammate delivers by file (Rule 20): **the deliverable file IS the handle.**

**The call.** One `Bash` call, `run_in_background: true`, every path in the wave:

    scripts/ai-dlc/go/ai-dlc round wait [--since <epoch|ISO8601>] [--dispatch <agentId> ...] <path> [<path> ...]

**`run_in_background: true` is part of the call, not a preference.** A foreground
beat is a dead beat: its exit trap clears the in-flight marker before your turn ends, so the join you believe is armed is not, and the turn-end hook reports no
live wait over a teammate that has not delivered.

**A teammate's markdown result file is closed by `round mark` and joined `--complete`.** Every brief naming one as its deliverable ends with TWO lines, rendered here and copied, never retyped:
`Deliverable: <file>` at line start, then `<lead engine>/go/ai-dlc round mark <file> <step> <role> <shard> findings=<n>`. `<lead engine>` is the lead checkout's `scripts/ai-dlc` path the brief carries for a worktree-isolated
teammate. In a worktree `scripts/ai-dlc` is that worktree's engine, not the lead's: a teammate in a worktree whose brief gives no `<lead engine>` path stops and tells the lead to add the `<lead engine>:` line and nothing else. In the primary tree `scripts/ai-dlc` is the lead's engine. That brief also carries `<deliverable>`, the absolute path of the file inside the teammate's OWN worktree and never under its `_bmad-output/planning-artifacts/`;
`<file>` is that path, and the beat watches it. `<shard>` is the file's name without `.md` for a review shard, `none` when the dispatch was given no `--shard` or `none (<word>)`, and otherwise the `--shard` it was given. A non-review file passes `findings=0` with `<role>` its role (`dev`, `ops`, `qa`): only the shard merges
check `findings=` against parsed findings, and `round join` and `seal check` read term 3 as a role. Out of scope: JSON and JSONL (the adjudicator's `.verdict.json`,
`gate-adjudication/*.part-*.jsonl`), analyst artifacts, and repair records — the remediator's, which keep `--complete-repair`, and the ops repair record.

**The join keys on the dispatch, not on the brief you meant to send.** Read the dispatch's spawn-ledger row by the
Agent result's `agentId`: `jq -r --arg t "$(jq -r .toolUseId ~/.claude/projects/*/"$CLAUDE_CODE_SESSION_ID"/subagents/agent-<agentId>.meta.json)" 'select(.tool_use_id == $t) | .mark // "bare"' "_bmad-output/spawn-ledger.jsonl"`
(a named `<name>@<team>` teammate: select on `.name == "<name>"`). Any output but `rendered`, empty too, is `bare`. The
guard writes `"mark":"rendered"` only when every `round mark` line in the brief is well-formed. `rendered`: one call,
`scripts/ai-dlc/go/ai-dlc round wait --complete --dispatch <agentId> <path>`; `bare`: the plain call above. A serial reviewer or QA
sent back by message keeps the form its row gave and joins with `--reset --since <the second read just before the message>` and no
`--dispatch` (`implementation.md`, "The re-join of a serial seat sent back by message"). The row decides
only a non-shard teammate's result file: seat, shard, cross and repair-part files keep `--complete` (`--complete-repair` where that is their form), as do epic part files, regardless of the row.

- `exit 0` — beat complete. Read the output: consume the `DELIVERED <path>` lines, beat again over the `WAITING <path>`
  ones. Exit 0 alone does not mean all landed. **Delivered means non-empty AND written since the join armed**, not
  merely present: a path reused across sprints otherwise hands back the PREVIOUS sprint's file in under a second.
- `exit 1` — Rule 20 non-delivery. Re-dispatch, then HARD_BLOCK — for a path the beat reports `absent`, unless the beat
  prints `LIVE DISPATCH` or `STOPPED DISPATCH`, in which case read that agent's transcript first, as the block says, or `TEAMMATE STALLED` for that teammate, in which case tell the operator first and do not re-dispatch it.
  `DISPATCH FAILED agent-<id>` means that dispatched agent died before delivering (harness failed notice, or an api-request
  with no reply past the bound): resume THAT agent by its id (a harness failed notice also allows re-dispatching its deliverable).
  The In-Flight row's deliverable is your own claim: check it against the agent's description; never map seats to agents from memory.
  Under `--complete`, `UNFINISHED <path>` (present, last non-blank line is not `seat-complete:`, or its `sha=` no longer
  matches) and `UNSETTLED <path>` (marked with no `sha=`, still changing) are NOT absent, on a waiting beat or an
  exhausted one: read the file (in `offset`/`limit` chunks of at most 16 KB) before deciding, never re-dispatch over it unread — that discards the teammate's findings.
- **A waiting beat exits 0 on purpose.** A nonzero exit from a backgrounded command reaches you as `status: failed`,
  a false failure on every healthy join that buries the one exit code needing a decision. Nonzero means non-delivery
  (1) or a `REFUSED:` line (2): `this call armed no join` means no beat ran, so correct what the line names and arm again;
  `joins stay armed` means the beat count could not be kept, so do what the line says and wait again.

**A missing completion report is not non-delivery.** When a teammate's completion report is missing from your context, which happens when the opt-in wake hook suppressed its hand-back, read the deliverable and `_bmad-output/.subagent-final/<agent_id>.txt` before treating it as non-delivery or re-dispatching.

**`--since` is optional and only ever needed when the teammate may have delivered BEFORE you armed the join** —
normally when resuming a join after a compaction. Pass the row's `dispatched-at` value (defined above) with
`--dispatch <agentId>`, the `agentId` (or a named teammate's `agent_id`) the Agent result returned: the beat reads the
dispatch's time from the spawn ledger and refuses a `--since` later than it, which a hand-stamped row can be. It only
moves the threshold earlier; a stamp later than now is clamped, a stamp after the dispatch is not: pass `--dispatch`.
A serial seat sent back by message is the one exception: its `--since` is the second read just before the message, from its Open Items line, never the row's `dispatched-at`, and it takes no `--dispatch`.
**Pass the whole wave to ONE call.** Never chain beats in a single `Bash` call. **Never hand-roll the wait.**
`until [ -s <path> ]; do sleep 15; done`, `while [ ! -s <path> ]; ...`, and any bare `sleep` on a deliverable are
**Rule 29 Check A violations**; gate Check 25 counts them. Do not poll a subagent's raw output file under
`/private/tmp/.../tasks/<agent-id>` — the deliverable path in the snapshot's In-Flight Teammates row is the handle.

**Where an `in-flight` row's `dispatched-at` cell is `-`**, read the deliverable first. If it is there, finished and the
work of this dispatch, not an earlier file at the same path, consume it. Otherwise arm the wait for it without `--since`
and without `--dispatch`.

**A progress check between beats is `scripts/ai-dlc/go/ai-dlc round wait-status --complete <the wave's paths>`** (drop `--complete` only where the join itself is bare): it prints DELIVERED,
UNFINISHED, UNSETTLED or WAITING per path and returns at once, writing nothing. It is never a grep for `seat-complete:`, nor a listing or count of the shard directory, which cannot name a path that
was never created and answers a different question than the join does.

## Gate-adjudication dispatch (referenced by the gate)

**The `Deliverable:`, shard and `round mark` lines (`round mark --repair` for a serial repair record) are rendered by `scripts/ai-dlc/go/ai-dlc round brief dispatch`, never typed.** Run `scripts/ai-dlc/go/ai-dlc round brief dispatch --role <role> --step <step> [--shard <id>] --deliverable <path> --mark-step <step> [--field k=v ...] [--plan <join output>] --out <project>/_bmad-output/planning-artifacts/briefs`; it prints the brief file's path and refuses an empty deliverable or a brief over 16384 bytes. The dispatch prompt then carries the role binding as always plus one line at line start, `Brief: <printed path>`; the dispatch guard and the in-flight row hook read that file for the `Deliverable:`, shard and `round mark` lines, and a path outside `_bmad-output/planning-artifacts/` or a file without a `Deliverable:` line is refused like a brief with none. A `*.json` or `*.jsonl` deliverable's brief carries no `round mark` line.

When `gate-validation.md` says "dispatch the gate-adjudicator", execute this. It escalates
the read-and-compare (`adjudication: llm`) checks of ONE gate to a fresh, independent subagent
context, so no judgment is made in the lead's own context. The lead still owns PASS/FAIL: it
adopts the verdict only through Check 26.

**Script arms before the adjudicator.** Nothing is dispatched until the script checks pass.
At gate entry `gate arms` (at implementation gate 3, called by `gate transition <story> 3`)
first runs every `adjudication: script` check and the script arm of every `adjudication: llm`
check whose enforcement-map entry carries an `enforcer:` (`gate-validation.md` "Script arms
before the adjudicator"). A FAIL there is repaired through `gate-validation.md` **Gate Failure**
before any nonce exists, so no adjudicator is running while the repair happens. Only once
those pass does the program mint the nonce and the lead dispatch. A script FAIL discovered after a dispatch costs a second full
adjudication, because there is no partial re-adjudication to fall back on, except for the rows that
`check adjudication merge` carries over by record ("Carry at a non-implementation gate" below).

**The suppression lifetimes are Check 2t, a script check.** Row `2t` runs them inside `gate arms`; at
implementation gate 3 `gate transition <story> 3` runs them itself. No adjudicator runs them under Check 2.

At a gate opened with `gate arms --repaired <check id>`, row `2t` waits for `gate close`, which answers it `PASS` once each named check reads `PASS`.

**At gate entry `gate arms` mints the nonce** — `<gate_type>-<UTC>` as `YYYYMMDDTHHMMSSZ`, e.g.
`implementation-20260715T140322Z` — and the verdict path is:

    _bmad-output/gate-adjudication/<gate_nonce>.verdict.json

The nonce makes a stale verdict live at a different path: the bounded-join cannot find a prior
gate's verdict, and Check 26 refuses one whose `gate_nonce` field is not this path's stem. That
closes the "absent verdict reads as pass" hole.

**Dispatch** ONE `gate-adjudicator` (or N worklist shards, "Shard the worklist" below), `Agent` tool, `run_in_background: true` (Rule 29 — it must
not block the operator), bound to `.claude/team-roles/gate-adjudicator.md` per SKILL.md Rule 19
(both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition). Give it: the `gate_type`, the
`gate_nonce`, the `gate_series_id` decided by the same-series rule in `gate-validation.md` "At gate entry", the verdict output path, and the artifact roots it may read: at planning, story and sprint-review the output of `scripts/ai-dlc/go/ai-dlc check adjudication read-roots <gate_type> --sprint <N>`, pasted verbatim, or the lead's own choice when it prints NONE; at implementation and retro the lead's own choice. When the gate is dispatched for exactly one story, the brief also carries a `story: <story-index>` line naming it, the only source of the series id's slug; a gate dispatched over several stories, or over none, carries no `story:` line. At an implementation gate 3 the brief also carries `gate-plan: <the g3 plan path>`; the dispatch guard denies it without one. It derives its own
worklist with `scripts/ai-dlc/go/ai-dlc check adjudication expected <gate_type>` (the SAME derivation
Check 26 uses), reads each escalated check's body in `gate-validation.md` as the spec, and writes
one `GATE_ADJUDICATION_VERDICT v1` JSON to the verdict path. No Skill, no provenance block — it is
the native path with its own schema. Before returning that path it runs
`scripts/ai-dlc/go/ai-dlc check adjudication coverage <gate_type> <verdict_path>` on the file it
just wrote — its own role file governs what a non-zero exit obliges it to do, and that mode decides
nothing about the gate.

**Shard the worklist (Rule 28, "Split dispatch": worklist-items axis).** At an `implementation` gate the worklist
is one seat: dispatch ONE `gate-adjudicator` whose brief carries `shard: 1/1 implementation`, because the script arms and
rule tables decide every other check there (`adjudication_by_gate` in `enforcement-map.yaml`, read by
`check adjudication expected`). At every other gate type, when `check adjudication expected <gate_type>` prints more than one check, dispatch N
`gate-adjudicator` shards in waves (Rule 28, "Split dispatch") instead of one, with N no greater than that count
(`--shard` refuses a larger N). All N share this
ONE `gate_nonce`. Each shard derives its own slice with
`scripts/ai-dlc/go/ai-dlc check adjudication expected <gate_type> --shard <i>/<N>` and writes
`<gate_nonce>.part-<i>of<N>.jsonl` beside the verdict path, never a `.json` (`check adjudication series` walks
that directory and refuses any `.json` that is not a verdict). Its brief carries
`shard: <i>/<N> <gate_type>`, the gate's `story: <story-index>` line when it has one, and the one `gate_series_id` every shard of this dispatch stamps, since `check adjudication merge` refuses parts that disagree on it. At an implementation gate 3 the seat's brief also carries `gate-plan: <the g3 plan path>`, the same line the unsharded adjudicator's brief carries; the dispatch guard denies a seat without it, and no other gate has such a plan. Dispatch the shards right after minting the nonce: a merged verdict
is written by `check adjudication merge`, gets no verdict-write ledger row, and binds only through a
`gate-adjudicator` spawn-ledger row within 900s of the nonce. The join is the program: beat-join
every part path, then run
`scripts/ai-dlc/go/ai-dlc check adjudication merge <gate_type> <verdict_path> <part>...`,
which refuses (exit 2, `REFUSED:`, nothing written) unless the parts are exactly this nonce's
1..N, no check_id appears twice, and their union equals what `check adjudication expected` prints; it then writes the one v1
verdict and runs the coverage arms on it. Check 26 reads that file as it reads an unsharded one.

**The retro gate is not sharded.** At the retro gate one adjudicator takes the whole `check adjudication expected retro` set in one unsharded dispatch, whatever count it prints.

**A re-dispatch is a whole new dispatch.** The escalation preamble at the top of
`gate-validation.md` governs: a fresh `gate_nonce`, every escalated check re-derived from current
state, and no verdict cited or reconciled from a superseded dispatch. The one exception is the rows that
`check adjudication merge` itself carries over by record ("Carry at a non-implementation gate" below);
the lead and the adjudicators carry none by hand. The
`gate_series_id` is exempt: the same-series rule decides it at dispatch, never `close`. A verdict file
assembled by hand is not a dispatch's verdict. `scripts/ai-dlc/go/ai-dlc check adjudication verdict` makes that
binding: it refuses any verdict whose covered set differs from the escalated set (the schema's
`coverage_exact` rule), so a verdict covering only the checks that failed cannot be adopted.
Re-dispatching a single shard that did not deliver, under the same nonce, same `<i>/<N>` and same
slice, is non-delivery handling; the shards dispatched at minting already carry the binding.

**Carry at a non-implementation gate.** At every nonce run `scripts/ai-dlc/go/ai-dlc check adjudication subjects <gate_type> <gate_nonce>` right after `gate arms`. On a re-adjudication:

1. Run `scripts/ai-dlc/go/ai-dlc check adjudication carry-plan <gate_type> <gate_nonce>`; it prints a `CARRY` or `ADJUDICATE` line per check and `UNCARRIED-COUNT <n>`.
2. Size the shard count N from `UNCARRIED-COUNT`, no greater than it, and dispatch only the `ADJUDICATE` checks as `shard: <i>/<N> <gate_type>` parts, `1/1` included; never one unsharded adjudicator when a carry exists.
3. Each shard's command is `scripts/ai-dlc/go/ai-dlc check adjudication expected <gate_type> --shard <i>/<N> --nonce <gate_nonce>`.
4. `check adjudication merge` picks up the carry record for the nonce and writes the carried rows into the one verdict; the join and Check 26 are unchanged, and the close re-hashes each carried subject, so a remediation that edits a root file takes a fresh nonce (`gate arms`).

A refusal or a missing record means carry nothing and dispatch every check, its shard commands unchanged, `--nonce` included, as `gate-adjudicator.md` runs them; a CARRY-UNATTESTED refusal is acted on with that refusal's own remedy; parts that hold every check merge at that nonce and carry nothing. Check 3 is never carried. An implementation gate never carries.

The merge and the close of a carried verdict also re-run the derivations recorded in the gate's files, and refuse when one no longer reproduces. When they could not be run to an end (CARRY-DERIVATIONS-UNRUN), run the same command again.

**Join** with the bounded-join beat (above): `scripts/ai-dlc/go/ai-dlc round wait <verdict_path>`
(sharded: every `<part>` path, then `check adjudication merge`).

**While it runs, the lead evaluates ONLY the remaining `project` / `lead` checks** — the
`script` checks ran before the dispatch and are already decided.
Inline-evaluating an `adjudication: llm` check is a Rule 20 solo violation — that judgment is the
adjudicator's, adopted at Check 26.

## Validation cycle (referenced by step files)

When a step file says "run the validation cycle", execute this — the Rule 8
convergence loop a planning step runs over its artifact. The step supplies the
PARAMETERS (party-mode seats + subject, adversarial focus, the `Seam D` label,
the artifact to changelog, and any source-fidelity check); everything here is the
same for every step, so it lives here and not restated in each step file.

**What the adversary and remediator DO is not restated in step files.** The
severity ladder, the verdict envelope, `EXIT_CONDITION_MET` /
`EXIT_CONDITION_NOT_MET` / `DIVERGENT_HARD_BLOCK`, the prior-scope discipline, and
the underived-claim bar all live in `team-roles/adversary.md` and
`team-roles/remediator.md`, and the gate enforces them mechanically
(`round converge`, run by Check 24). A copy in a
step file is a copy that drifts.

**Convergence check, run when a series ends.** After the terminal pass stamps `EXIT_CONDITION_MET`, and before leaving the step, run `scripts/ai-dlc/go/ai-dlc gate verdict round converge --series <path-prefix-of-this-step's-pass-series> --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`; the required result is a `PASS` line and exit 0. A `FAIL` names the arm that refused: repair it on the series' own record before the gate, where Check 24 runs the same command.

**Join every spawn on its DELIVERABLE** — one `scripts/ai-dlc/go/ai-dlc round wait
<path> [<path> ...]` call per wave, `run_in_background: true` ("Bounded-join beat"
above). A hand-rolled `until`/`while`/`sleep` wait is a Rule 29 Check A violation that
gate Check 25 counts. SKILL.md Rule 32 touchpoint P applies on a pass's `beat 2/` WAITING
line, and touchpoint V2 wherever a pass verdict and a validator disagree.

**Intensity.** Run the minimum cycle SKILL.md Rule 8's intensity table names for
the declared `validation_intensity` — read that row; a copy here drifts. A
`lightweight` single pass is still a CONVERGENCE pass: it stamps a `verdict:` and
Check 24 reads it.

Execute the sub-skills back-to-back, with no pause for human input between them:

1. Party mode — the step's seats walk the step's subject and record findings; run the
   step's source-fidelity check if it names one. Its shape follows the subject. A sharded
   round (the seats x parts, seats x sections and seats x subject-parts cases below) is
   per-seat role-bound `Agent` spawns, one per (seat, ordinal) plus one cross agent per
   seat, each bound per Rule 19 (its role-contract line only when the dispatch does not select the role's rendered definition), spawned by the lead or by a
   round-dispatcher under Rule 28 ("A wide round is run by a round-dispatcher."), and never
   the `/bmad-party-mode` Skill. An unsharded round is
   `/bmad-party-mode --mode subagent --non-interactive` through the Skill tool, its seats
   bound via the Rule 20 role-manifest preamble to their `.claude/team-roles/<role>.md`.

   **Minimum mechanism (Rule 26(c)).** Failure caught: a capital-path or address defect in
   first-authored text that no later round raises, such as a partial request rebalancing a whole
   position, a sweep re-minting a withheld remainder, or a lowercase address that crash-loops a
   live process at load. False-positive cost: one seat agent per (seat, part) and the party
   repair. Removal condition: measured sprints in which this round carries no unique MAJOR or
   CRITICAL catch that survives to the shipped artifact.

   **The seats edit nothing, in every case below.** Several seats walking one subject would
   each write it in place at once, and nothing attributes or orders those writes, so a lost
   update between two seats is invisible. Each seat writes one findings file per (seat, shard)
   — its deliverable, named below — and every finding in it opens a `##` heading whose first
   token is the finding's id (`## F-1 (major) sections: 2`), carrying one `sections:` line
   citing the map ordinals it rests on. Ids collide across seats, so a finding is named by its
   file and its id together. That `##` form is the SEAT grammar only: an adversary or
   elicitation shard writes each finding as a `### ` heading inside `## Findings` with an
   UPPERCASE severity word (FINDING GRAMMAR in `scripts/ai-dlc/go/internal/round/merge_adv_grammar_decide.go`), and the
   merge refuses a shard whose finding opens with `## `. An adversary shard's CRITICAL and MAJOR
   headings also carry their id, `### F-<n> — MAJOR — <title>` (THE FINDING ID, same file).

   **Every seat writes its file early and closes it with a completion line.** Its brief tells
   it to Write the file's header first, without its verdict value or `advisor:` line, append each finding as soon as it is verified, and,
   when it has finished and only then, close it with ONE Bash call,
   `<lead engine>/go/ai-dlc round mark <file> <step> <seat> <shard> findings=<n>`,
   which appends `seat-complete: <step> <seat> <shard> key=<k> sha=<hex> findings=<n>` (`key=<k>` on a review shard only), where `<shard>`
   is the brief's `shard:` value, or for a seat of an unsharded party round the word the unsharded-round paragraph below states (for an adversary shard or a review shard, the shard file's own key, its basename
   without `.md`: `<ordinal>` or `cross`; for a repair part under `shards/<dir>-repair[-p<M>]/`, any words: `round mark` ignores `<step> <seat> <shard>` and writes `<dir>` without its `-repair[-p<M>]` suffix, `remediator` and the part's file name from the path), `<n>` the number of findings in the file, and `sha=` the digest
   of every line above the marker. A code-review or QA shard checks itself first with
   `scripts/ai-dlc/go/ai-dlc round merge check-shard <shard dir> --gate <gate> <shard file>`
   until SHARD-OK; `round mark` runs the same check and refuses a shard that fails it. After a
   refused merge the lead re-dispatches each seat that every REFUSED line's `[owner: <key>]` names with
   every line naming it verbatim, and never edits or re-marks a reviewer's shard. The marker is never written with the header, nor by hand. A seat dispatched worktree-isolated (a dev) carries `<lead engine>`, the absolute path of the LEAD checkout's `scripts/ai-dlc`, in its brief and runs `round mark` from it, never from its worktree, and its brief also carries `<deliverable>`, the seat file's absolute path inside its OWN worktree and never under its `_bmad-output/planning-artifacts/`, which is the `<file>` it marks and the path the beat watches; a seat that runs in the primary tree (the adversary never runs worktree-isolated) uses `scripts/ai-dlc` there, which is the lead's engine. A seat in a worktree whose brief gives no `<lead engine>` path stops and tells the lead to add the `<lead engine>:` line and nothing else.
   Every adversary shard brief — part or cross, in item 2 and in "Adversarial
   review dispatch" — carries the same instruction with the adversary in place of the seat.
   Every beat that joins such a file passes `--complete` (`round wait`):
   the file counts as DELIVERED only when that line is last — outside any fence, with
   no carriage return — and its `sha=` matches the content above it, with no window; a file
   edited after its marker reads UNFINISHED until the seat runs `round mark` again. A marker with no
   `sha=` (a seat briefed before this release) is judged as before, by the settle window
   (`AI_DLC_WAIT_SETTLE_SECS`, default 180s, measured from a cross seat's real edit gaps). So a file written
   early is never taken as finished, a seat editing above its marker is not either, and a seat
   still appending shows as progress on its own file rather than as silence. The beat reads the marker only; `round merge adversarial` and
   `round merge review` check `findings=<n>` against the findings they parse and refuse a
   shard that disagrees. A code review or QA over `part diff map ... --exclude-captures` dispatches
   its cross shards in the same wave as its parts, and its first cross shard arms its own
   `--complete --since <round epoch>` beat on the part files, under a state directory its brief
   names, before the hand-over replays (`implementation.md`, Gate-1 and Gate-2 dispatch). A party round's seat files are read by the lead and by
   `round join`, which refuses a repair citing an unmarked seat file beside a
   marked one but does not check the count, so on that axis the marker's count has no
   mechanical reader. `--complete` and `--progress-path` never go on the same beat.

   **Every seat brief carries the subject's cited paths, resolved.** Before the round's first wave the lead runs `scripts/ai-dlc/go/ai-dlc cite resolve <every subject file>` ONCE, from the project root, and pastes its whole output, which opens with its `cited-paths:` line, into every seat brief of the round, part and cross alike, and into an unsharded round's `/bmad-party-mode` call. It is never retyped and never run once per seat. A path the subject cites that has no line in that block resolves as cited. A `SUFFIX <cited> <path>` line names the path to read in its place. An `AMBIGUOUS` path is listed with `git ls-files` before it is read. An `ABSENT` path does not exist in the tree and is not read.

   **One repair writer applies them.** After the round's join the lead dispatches the seats'
   findings to remediators, never back to a seat, and every entry of the party repair record
   — a joined part, the serial remediator's appended entries, or a single writer's record —
   carries `source: <seat-file>#<finding-id>`, one token per seat finding the edit applies
   (`- source: architecture-dev-3.md#F-1 architecture-tea-3.md#F-1`). The join resolves each
   token against `_bmad-output/party-mode/s<N>/` on the (file, id) pair and refuses an entry
   with no `source:`, a token naming no seat file of the sprint, and a token whose file carries
   no finding of that id. Seats x parts is repaired as "Adversarial repair dispatch" "Shard by
   file" does, with `--artifact <artifact>-party --pass 1` (its seat check's fallback step is `<artifact>`), the shard dir
   `_bmad-output/planning-artifacts/s<N>/shards/<artifact>-party-repair-p1/` and the joined
   record `_bmad-output/planning-artifacts/s<N>/<artifact>-party-repair-p1.md`. Seats x
   sections is repaired as "Shard by section" does, split into that same shard dir with
   `--expect-sha` the sha256 the lead recorded for the document before wave 1, and joined with
   `scripts/ai-dlc/go/ai-dlc drive join -- --document <doc> <that dir> --since <ISO> --until <ISO>`. The requirements subject case is
   below. A finding citing two or more parts goes to the serial remediator after the join, whose
   brief carries `shard: none (authoring-chain)`, listed in `.findings-partition` ("Route file") before the seats' shards go out, and
   the lead then runs `scripts/ai-dlc/go/ai-dlc round join-sources --sprint <N> <the joined record>`
   over the record with its appended entries, adding `<its -serial-repair record>` after it
   when the serial work ran in lanes. The remediator brief also carries `revised-seats:`:
   after the round's join the lead runs `scripts/ai-dlc/go/ai-dlc round wait-status --complete
   --since <the round epoch> --dispatch <agentId>… <the seat paths>` (one `--dispatch` per agent the
   round joined) and copies the path of every `REVISED-AFTER-MARKER <n> <path> --` line it prints
   into the brief as `revised-seats: <path>…`; the remediator re-reads those seats' findings from
   disk, never from an earlier summary. The cross seats reviewed the bytes from before
   the part repairs, so before it applies any cross finding the serial remediator runs
   `scripts/ai-dlc/go/ai-dlc derivation check` on the cross files, from the project root
   against the assembled document, and re-derives every finding that reports STALE before
   applying it. Its limit: it re-runs only `derived`-fenced claims and proves each recorded
   output still reproduces; an unfenced `file:line` citation or quoted line is not checked, so
   the remediator re-reads every cross finding's cited text in the assembled document before
   editing on it.

   **The lead reads a finding's cited lines with `scripts/ai-dlc/go/ai-dlc look cites <findings-file> --finding F-<n> --root <project root> --subject-dir <the artifact's directory>`, never from the finding's own account of them.** It prints each `path:a-b` cite and each `quote: <stem>: <span>` line as `CITE <path>:<a-b>` followed by the numbered lines, and prints `UNRESOLVED <cite> <reason>` for a cite whose file is absent or ambiguous, whose span passes the file's last line, whose quote is not found exactly once, or whose file is protected (a `PLAN` line then gives the lines to read). The answer ends with `show-cites: <n> examined, <p> printed, <u> unresolved, <k> no-span not shown`, then `look: <n> rows, <u> unresolved`. A `TRUNCATED <k> more rows` line in place of the `show-cites:` line means the answer was cut: read the rest with `--cite <path>:<a>-<b>`. An `UNRESOLVED` cite is read by hand before the finding is applied or refuted. `look` runs under native Bash only, never through a `ctx_*` tool, and answers the lead's other look-ups the same way: `story <id>`, `round <step> [--pass N]`, `script <verb words>` (that verb's usage), `gate <story id|gate type> [--gate N]` (`--gate` with a story only), `task <id|newest>`, `cites <findings-file> ... | --cite path:a-b[,...]`, and `rule <step|check K|gate TYPE|"phrase">` (a Read plan, never the prose).

   **An unsharded round has the same write model.** One agent per seat over the whole subject
   (a `SERIAL:` map, a one-part subject, or a subject that meets none of the cases below), run
   through the `/bmad-party-mode` Skill with both flags and the Rule 20 preamble, the seats
   still edit nothing, and ONE remediator briefed `shard: none (serial-document)` (Rule 28
   exception 4) applies their findings and writes the party repair record itself, every entry
   carrying `source:`. No join runs, so the lead runs
   `scripts/ai-dlc/go/ai-dlc round join-sources --sprint <N> <that record>`; a refusal
   re-dispatches that remediator.

   **An unsharded round leaves a record of every seat.** The `/bmad-party-mode` call carries, for each seat, its
   deliverable path `_bmad-output/party-mode/s<N>/<step>-<seat>.md` and its whole line
   `<lead engine>/go/ai-dlc round mark <file> <step> <seat> <shard> findings=<n>`, `<step>` being the step's seat word and
   `<shard>`, quoted as one word, `'1/1 <story file name>'` on the files axis (`stories/` holding one file) and
   `'none (serial-document)'` on the document and subject axes. When the seats have returned, the lead writes the
   round's `SKILL_INVOCATION_PROVENANCE` block to `_bmad-output/party-mode/s<N>/<step>-round.md`, with
   `skill: bmad-party-mode`, `mode: subagent`, the three `findings_` counts and `lead_role:` set to the step file's name with `.md` and no directory
   (as `stories-test-strategy.md`).
   **The expected seat files of a party round are derived by gate row 20a**, from the step's seat word and seats.

   **The record of the stories an unsharded round starts over** is `_bmad-output/party-mode/s<N>/<step>-cover.md`.
   On the files axis the first seat's `round mark` writes it, and gate row 20a judges the round's coverage over it.

   **Every seat brief of a sharded round is generated, never written by hand.** The lead, or
   the lead-written Members table of a round-dispatcher, takes every part and cross seat brief
   from `scripts/ai-dlc/go/ai-dlc round brief party --axis files|sections|subject`, which
   writes `<seat>-<ordinal>.brief`, `<seat>-cross.brief`, `members.tsv` and `join.cmd`; the
   cited-paths block above is saved to a file and passed as `--cited-paths`. On every
   axis (seats x parts, seats x sections, seats x subject-parts) a per-ordinal seat brief carries
   the line `shard: <i>/<K> <part-key>` and a cross seat brief `shard: cross/<K> g1/1 <ordinals>`.
   Each seat is dispatched with the prompt the generator prints for it, whole: the role-contract line when the generator prints one, its `role: <seat>` line,
   then its `Brief: <brief path>` line. A seat dispatch whose prompt names its own seat file
   (`_bmad-output/party-mode/s<N>/<step>-<seat>-<ordinal|cross>.md`) while it yields neither a
   `round mark` file, through `Brief:`, nor a `<i>/<K>` or `cross/<K>` shard line is refused at
   dispatch. A prompt that names only the brief path is not refused there; the party join
   refuses that seat after the repair has run.

   **The record of the stories a sharded round starts over** is `_bmad-output/party-mode/s<N>/<step>-cover.md`.
   On the files axis `round brief party` writes it from `--subject-dir`, and gate row 20a judges every seat over it.

   **When the subject is two or more files** (`stories/`), the round is sharded (Rule 28,
   "Split dispatch": seats x parts axis). The lead or the round-dispatcher spawns one
   role-bound agent per (seat, story ordinal) plus ONE cross-story agent per seat that reads
   every story ("The cross agent" below). The
   ordinals are the ones `scripts/ai-dlc/go/ai-dlc round merge map <shards-dir>` prints
   (`<shards-dir>` is the path `scripts/ai-dlc/go/ai-dlc part dir <artifact path> <M> [--sprint <N>]` prints for the next review pass, the directory shaped `s<N>/shards/<artifact>-p<M>/`; the lead builds every brief output path, `round merge map` argument, beat-join path and merge argument from that printed path and never types a shard dir name; "Shard a multi-file artifact" below states the mode's rules),
   and each agent's brief carries its `shard:` line. A round spawns seats x (K + 1)
   agents, K being the story count.
   **When the subject is a single document** (one path), the round is sharded (Rule 28,
   "Split dispatch": seats x sections axis) over the parts
   `scripts/ai-dlc/go/ai-dlc part map <doc>` prints: the lead or the
   round-dispatcher spawns one role-bound agent per (seat, part ordinal) plus ONE cross-part
   agent per seat that reads the whole document. A `SERIAL:` answer keeps one agent per seat
   (Rule 28 serial exception 4) and has no cross agent. `part map` makes at most 8 parts, so a round
   spawns at most seats x (8 + 1) agents.
   **The cross agent, on every axis**, is ONE per dispatch, one per seat in a party round
   (Rule 28, "One cross-part agent, never one per group"). Its brief carries the line
   `shard: cross/<K> g1/1 <ordinals>`, K being the ordinal count the axis's own map verb printed
   and `<ordinals>` every ordinal 1..K comma-joined without zero padding (Check 22 arm S4 refuses
   a brief that omits one), plus the whole map. It reads the WHOLE subject, may cite any ordinal,
   and writes `cross.md` (a seat: `<step>-<seat>-cross.md`). A COMPLETE per-group set
   `cross-1..G` from `scripts/ai-dlc/go/ai-dlc part cross-groups <K>` written by a
   dispatch before this rule still merges, never beside `cross.md`.
   **When the subject is the requirements subject** (`steps/requirements.md` section 5: the
   brief, `SPEC.md`, `prd.md` and `architecture-impact.md` under one base), the round is
   sharded (Rule 28, "Split dispatch": seats x subject-parts axis) over the parts
   `scripts/ai-dlc/go/ai-dlc part subject map <N> --base <base sha>` prints: the lead spawns
   one role-bound agent per (seat, part ordinal) plus one cross-part agent per seat (Rule 28,
   "Requirements and carry-over rounds are lead-dispatched."). This is the subject's first
   map: the lead resolves `<base sha>` as `steps/requirements.md` section 5 states, the map
   records it in the subject manifest, and every later sub-pass passes the manifest's sha. The
   seats edit nothing, as above, and the party repair below applies their findings. Before wave 1 the lead writes the sha256 of every subject file, one `<stem>=<sha>`
   line each, to `_bmad-output/planning-artifacts/s<N>/shards/requirements-party-repair/anchor`
   — the bytes the seats review, and the split anchor of the party repair. Write the separator as
   `@`; `=` is accepted when read.
   **Party repair (requirements subject case).** After the round's join, the lead dispatches
   the seats' findings to remediators exactly as "Adversarial repair dispatch" below shards the
   requirements subject, with `--pass party`, the shard dir
   `_bmad-output/planning-artifacts/s<N>/shards/requirements-party-repair/`, and the anchor's
   shas as the expected bytes. The joined record is
   `_bmad-output/planning-artifacts/s<N>/requirements-party-repair.md`, and the join resolves
   every entry's `source:` as above. A finding citing two or more parts goes to the serial
   remediator after assembly, whose brief carries `shard: none (authoring-chain)`, listed in `.findings-partition` ("Route file"), and `round join-sources` then checks the record with its appended entries.
   A subject that maps to one part is not sharded: no seats x parts round and no party shard dir.
   It is the unsharded round above: the party repair is ONE remediator that writes
   `_bmad-output/planning-artifacts/s<N>/requirements-party-repair.md` itself, and `round join-sources`
   checks it.
   A subject that meets none of these cases keeps one agent per seat, as an unsharded round.
   The round goes out in waves (Rule 28, "Split dispatch"): seats x parts routinely exceeds
   the harness's concurrent-subagent cap, and a spawn past the cap is rejected, not queued.
   Rule 28's Waves paragraph sizes them; a seat is never a wave.
   The cross agents go out in the same waves as the parts, not after them, and the
   cross members are dispatched first in wave 1, ahead of the per-ordinal members: they are
   the round's longest seats, and the harness usually admits a message's earlier calls first,
   though not always.
   The lead's join, which runs after the round-return file when a round-dispatcher ran the
   round (Rule 28, "A wide round is run by a round-dispatcher."), before it proceeds derives
   the EXPECTED set — `<step>-<seat>-<ordinal>.md`
   for every seat on the step's seat list (never from directory entries) and every ordinal the
   axis's map verb prints, plus `<step>-<seat>-cross.md` per seat — and takes as delivered only the paths
   a beat armed with `--complete --since <round epoch>` reports as `DELIVERED` (Rule 28 owns the epoch and
   where it is recorded), never a count of files in the directory. It names
   expected minus delivered as the MISSING (seat, ordinal) and (seat, cross) members, which
   are re-dispatched after the join under the Rule 20 re-dispatch budget. A spawn the harness
   rejected is not MISSING: it is re-dispatched on the first agent exit since the rejection
   (Rule 28, "A rejected spawn"), never held for the join.
   **On the Skill shape both flags are load-bearing and neither is optional — SKILL.md
   Rule 20 (i) owns why.**
   **`round brief repair` for a party repair (`--artifact <artifact>-party`, or `--axis subject --pass party`) runs the join's seat-record check first, on the step word of the `seat-complete:` lines of the seat files its findings cite when a `<step>-*.md` seat file exists, else on the `--artifact` minus `-party` (both axes), and exits 1 with the join's `REFUSED` lines, writing no brief, when a sharded seat has no role-bound row; re-dispatch those seats before any remediator.**
   **The record of a sharded party round's seat is the dispatch guard's spawn-ledger row
   for its spawn, written by the hook, and the seat's `seat-complete:` line, written by
   `round mark`.** Its seats write no `SKILL_INVOCATION_PROVENANCE` block, and
   Check 17 runs no arm on a seat file. A block stamped onto a seat file after the fact is a
   forged record, never a remediation.
   **Every per-seat deliverable this round produces is written under
   `_bmad-output/party-mode/s<N>/`**, one file per seat, named
   `<step>-<seat>.md`, or when sharded one per (seat, ordinal), named `<step>-<seat>-<ordinal>.md`
   and one cross file per seat, named `<step>-<seat>-cross.md`. On every axis `<step>` here is the seat word the step
   file states (`seat word`), which is what `round brief party --step` takes. That directory is the declared area for it
   (`artifact-path-grammar.md`, "Areas"); anything written elsewhere blocks the
   consumer's push at `check artifact-paths`, because a sprint token in
   any other position is outside the reserved slot. The retro TRANSCRIPT is a
   different artifact in a different area and `steps/retro.md` owns its path —
   do not fold the two together.
   **Run sub-step snapshot update** ("Sub-step snapshot update" above), then
   proceed.
2. `/bmad-advanced-elicitation` — probe until zero ambiguity and update the
   artifact. **Run sub-step snapshot update**, then proceed.

   **Minimum mechanism (Rule 26(c)).** Failure caught: a defect in text the party round never
   read (a fold, the party repair), or in first-authored text it missed, such as a swap quoted
   against another chain's hard-coded quoter, a checksum-invalid address passing validation, an
   empty allowlist failing open, or a fee floor orders of magnitude above the threshold it
   replaced. False-positive cost: one sharded elicitation round and its repair. Removal
   condition: measured sprints in which elicitation carries no unique MAJOR or CRITICAL catch
   that survives to the shipped artifact.

   **Elicitation takes the axis and the shape of the step's adversarial pass, for every subject.**
   The subject is sharded for elicitation exactly as "Adversarial review dispatch" shards it for
   the step's convergence passes; a lighter shape is not the lead's to choose. Two or more files
   (`stories/`, the files axis): one `adversary` per story ordinal plus ONE cross-story
   `adversary` for stories elicitation, briefed with every ordinal and writing `cross.md`, never
   one per cross group and never one voice under `shard: none (serial-document)`, which Rule 28
   keeps for a single document. Measured, the
   per-story shards carried 26 unique surviving catches on s319 (32 with s320, provisional) against the cross groups' 2 (3), and every
   cross group already read every story.
   The cross shard's brief carries `shard: cross/<K> g1/1 <ordinals>`, K being the ordinal count and
   `<ordinals>` every ordinal 1..K comma-joined without padding, plus the whole map, and it closes with `round mark`
   under the shard word `cross`. The story ordinals are the ones
   `scripts/ai-dlc/go/ai-dlc round merge map <shards-dir>` prints, `<shards-dir>` being
   the path `scripts/ai-dlc/go/ai-dlc part dir <artifact path> <M> [--sprint <N>]` prints for the next review pass (shaped `s<N>/shards/<artifact>-p<M>/`), which the lead runs first and from which it builds every brief output path, `round merge map` argument, beat-join path and merge argument, never typing a shard dir name; `round merge map` refuses the `<artifact>-elicitation/` directory, whose name is
   not `<artifact>-p<M>`. A `stories/` holding ONE file is ONE `adversary` briefed
   `shard: 1/1 <story file name>` (Rule 28, files axis) with no cross shard, never `shard: none (…)`.
   One document that `part map` partitions
   (the sections axis): one `adversary` per part plus ONE cross-part `adversary` writing `cross.md`;
   a `SERIAL:` answer is ONE `adversary` under `shard: none (serial-document)` (Rule 28 exception
   4), which is how an architecture or carry-over evaluation that does not partition runs. The
   requirements subject: as below. On the files and sections axes each shard runs
   `/bmad-advanced-elicitation` in its own context scoped to its part, records findings and edits
   nothing, writes early and closes with its `seat-complete:` line as item 1 states, and writes
   `_bmad-output/planning-artifacts/s<N>/shards/<artifact>-elicitation/<ordinal>.md` (the
   cross shard, on either axis: `cross.md`) with
   `skill: bmad-advanced-elicitation`, the `artifact:` and `artifact_sha:` an adversarial shard on
   its axis notarizes, and no `verdict:` line. Each finding in it is a `### ` heading inside
   `## Findings` with an UPPERCASE severity word (FINDING GRAMMAR in
   `scripts/ai-dlc/go/internal/round/merge_adv_grammar_decide.go`), not item 1's `##` seat form. The brief carries the shard header as the generated
   `provenance-block/elicitation` region below: copy this region verbatim, never as a field
   list the lead retypes. The shard copies the region verbatim and then deletes each line's
   trailing ` #` comment (the space, the `#` and everything after it), because the merge reads
   every value literally. Beat-join every shard path with
   `--complete --shard-header elicitation`. No merge reads that directory (`round merge adversarial --elicitation` merges
   only the requirements subject), so the shard records ARE the elicitation record, and the
   elicitation repair reads them shard by shard, dispatched on the same axis by "Adversarial
   repair dispatch": files are repaired as "Shard by file" does, with
   `--artifact <artifact>-elicitation --pass 1`, the shard dir
   `_bmad-output/planning-artifacts/s<N>/shards/<artifact>-elicitation-repair-p1/` and the joined
   record `_bmad-output/planning-artifacts/s<N>/<artifact>-elicitation-repair-p1.md`; sections
   are repaired as "Shard by section" does, split into that same shard dir with `--expect-sha`
   the sha every elicitation shard notarized, and joined with
   `scripts/ai-dlc/go/ai-dlc drive join -- --document <doc> <that dir> --since <ISO> --until <ISO>`.

   **The delta clause — a story split or added after a correctly sharded stories elicitation.**
   When `shards/stories-elicitation/` is complete for the K it was elicited at, and `stories/`
   has since gained a story no ORDINAL shard in it names (a split, or an addition), elicit ONLY
   the delta, never the whole round again. The owed stories are those whose file no ordinal
   shard's `artifact:` names; a cross shard's `<name>=` entry never covers a story. When any
   story is owed, one cross-story shard is owed too. Dispatch one `adversary` per owed story,
   briefed at today's K (`shard: <i>/<K>`), and ONE cross-story `adversary` briefed
   `shard: cross/<K> g1/1 <ordinals>` with every ordinal of today's
   `round merge map`, writing
   `_bmad-output/planning-artifacts/s<N>/shards/stories-elicitation-delta-k<K>/<story-basename>.md`
   and one `cross.md` there, in the same shard-file shape as above. Write
   no root `stories-elicitation-delta*.md` record. Check 24 arm L names the owed stories and the
   cross shard in its remedy. A base that is not complete for its own K, or that is one voice at
   `shard: 1/1`, has nothing to top up: re-run the whole elicitation in the shape above.

<!-- BEGIN GENERATED: provenance-block/elicitation — source: .claude/schemas/provenance-block.json; do not edit by hand -->
```
<!-- SKILL_INVOCATION_PROVENANCE v1
skill: bmad-advanced-elicitation            # the evaluation that ACTUALLY RAN. Naming one you did not invoke is a forged block.
invoked_at: <ISO 8601 UTC, to the second>   # Check 24 orders the pass series on this. Ambiguity here reorders the cycle.
tool_use_id: <NOT_ACCESSIBLE as a dispatched adversary, sharded or not; a lead that made the call itself, that call's toolu_... id> # a dispatched ADVERSARY, sharded or not, writes the literal NOT_ACCESSIBLE, never an id it was told or guessed: it cannot know its own dispatch id. The merge derives each shard's id from the harness records and refuses a real-shaped id that differs. A LEAD that made the Skill/Agent call itself writes that call's id. CHECKED FOR SHAPE ONLY — nothing verifies it against a transcript, so it is not proof the evaluation ran.
mode: subagent                              # never solo.
lead_role: <the step file that invoked or dispatched the evaluation> # which step owns this pass.
artifact: <path of the artifact you reviewed> # what this pass reviewed.
artifact_sha: <sha256 of that file, as you read it> # `shasum -a 256 <artifact> | cut -d' ' -f1`. Makes the pass a notarization of the bytes it reviewed, which is what lets the gate later prove a claimed revert landed on a state some pass actually saw. Name it in every pass: a resolution record that rests on a pass without it stops the series. What a shard notarizes depends on its axis: a per-story shard on the files axis carries its one story's sha; a cross-story shard carries one `<stem><sep><sha>` per story it read; the merged files-axis pass, which the merge writes, carries one `<stem><sep><sha>` per story; a subject-axis shard, cross included, carries one `<stem><sep><sha>` per subject stem; and a sections-axis shard, cross included, carries the whole document's sha. Write `<sep>` as `@`; `=` is accepted too. The `artifact_sha` pattern accepts exactly those two shapes: one sha256, or two or more space-separated `<stem><sep><sha>` entries.
findings_critical: <int>                    # the residue the verdict is adjudicated against. Required of EVERY known evaluation, not only verdict-bearing ones — see rules.counts_always.
findings_critical_prior_scope: <int>        # of the CRITICALs above, those in text the PRIOR pass also reviewed. OPTIONAL BY DESIGN: absent means the validator assumes ALL of them (fail-closed). Requiring it would invert that default and reject the safe omission. This is what separates 'not converging' from 'the document is moving'.
findings_major: <int>                       # omit it and the stall rung goes silent for the ENTIRE series.
findings_major_underived: <int>             # of the MAJORs above, those whose ONLY defect is a MISSING DERIVATION -- a count, a universal, a call-site list or a negative asserted without one, which you have NOT shown to be false. These are RECORDED and do NOT block the exit condition; a MAJOR you have shown WRONG still does. OPTIONAL, and ABSENT MEANS ZERO -- the inverse of findings_critical_prior_scope's default, deliberately. There, absent means ALL, because assuming a cycle has not progressed is the safe assumption. Here, absent means NONE, because assuming a claim is merely unproven is not: an omission leaves every MAJOR blocking, exactly as before this field existed, so no pre-existing block changes verdict and a producer that never emits it can only be stricter, never laxer. It may never exceed findings_major -- that is arm B's business, not the reader's.
findings_minor: <int>                       # the nitpick bucket. Does not block the exit condition.
SKILL_INVOCATION_PROVENANCE_END -->
```
<!-- END GENERATED: provenance-block -->

   **When the subject is the requirements subject**, elicitation is sharded (Rule 28, "Split
   dispatch": subject axis): one `adversary` per part of the subject map, each running
   `/bmad-advanced-elicitation` in its own context scoped to its part, plus ONE cross-part
   `adversary` (item 1, "The cross agent") that reads the whole subject, all in the same waves. They record findings and edit nothing, and each
   writes early and closes with its `seat-complete:` line as item 1 states. Each writes to
   `_bmad-output/planning-artifacts/s<N>/shards/requirements-elicitation/<ordinal>.md` (the
   cross shard: `cross.md`) with `skill: bmad-advanced-elicitation` and no `verdict:` line,
   since elicitation is not a convergence pass; its brief carries the shard header exactly as
   the files and sections axes above state. Beat-join every shard path with
   `--complete --shard-header elicitation`, then run
   `scripts/ai-dlc/go/ai-dlc drive merge -- --subject <N> --base <base sha from the manifest> --elicitation <that dir>`.
   It refuses unless every ordinal and the cross shard delivered exactly once, every finding
   cites ordinals within the partition, and no cross finding outside its owner's shard repeats
   one the owner carries, and then writes
   `_bmad-output/planning-artifacts/s<N>/requirements-elicitation.md` with no verdict. The
   elicitation repair is dispatched as the party repair is, with `--pass elicitation`, the shard
   dir `s<N>/shards/requirements-elicitation-repair/`, and the merged record's per-stem
   `artifact_sha` values as the expected bytes; its brief carries `revised-seats:` as item 1's
   "One repair writer applies them" states, read from the same `round wait-status --complete` call over the
   shard paths; its joined record is
   `_bmad-output/planning-artifacts/s<N>/requirements-elicitation-repair.md`.
   Every elicitation shard notarizes exactly what an adversarial subject shard does ("Shard the
   requirements subject" below): `artifact:` = the subject manifest
   `_bmad-output/planning-artifacts/s<N>/requirements-subject.md`, `artifact_sha:` as one
   `<stem>=<sha>` token for every stem the manifest lists, each equal to that file's sha256 on
   disk, and one `sections:` line citing map ordinals on every finding (a part shard only its own,
   a cross shard two or more, any of them). The merge refuses a shard missing any of them.
   Write each token's separator as `@`; `=` is accepted when read.
   **A subject that maps to one part** (`part subject map` answers `SERIAL:`) is never merged:
   `round merge adversarial --subject` refuses it, and `--elicitation` has no single-adversary
   form. ONE adversary, briefed `shard: none (serial-document)` (Rule 28 exception 4), runs
   `/bmad-advanced-elicitation` over the whole subject and writes
   `_bmad-output/planning-artifacts/s<N>/requirements-elicitation.md` itself, with no `verdict:`
   line, `skill: bmad-advanced-elicitation`, `artifact:` = the subject manifest and `artifact_sha:`
   as above. No merge runs, and the elicitation repair is ONE remediator on the same footing.
3. **Adversarial convergence** — passes through the
   **Adversarial review dispatch** and **Adversarial repair dispatch**
   sub-routines (below), carrying the step's declared focus. **Run sub-step
   snapshot update after each pass**, then **run auto-handoff evaluation**
   ("Auto-handoff evaluation" below) at `Seam D` with the step's label — FIRE
   ends the session, otherwise continue until the terminal pass stamps
   `EXIT_CONDITION_MET`. A `DIVERGENT_HARD_BLOCK` or STALL does not end the loop:
   follow "Divergence resolution dispatch" below.

   **A round's merge or join runs through `drive`.** `scripts/ai-dlc/go/ai-dlc drive merge -- <arguments>`
   runs `round merge adversarial` and `scripts/ai-dlc/go/ai-dlc drive join -- <arguments>` runs `round join`,
   with the arguments after `--` unchanged. When the record is written it prints the round's digest
   (`look round --dir <that dir>`: counts, escalated entries, CRITICAL and MAJOR findings), writes the
   round's Recent Activity line and closes the round's `fan-out round <shard dir name> since <epoch>` open item.
   Read the digest before opening the record. `--series <prefix>` before the `--` also prints that
   series' cycle state. A mode that writes no record (`round merge adversarial --dry-run`, `round merge map`, `round join-part`, `round join-escalations`,
   `round join-sources`) is its own command and is run directly. Of the sub-step snapshot update this covers the Recent Activity
   line and that one open item. The rest stays yours: Open Items from `docs/escalations/pending.md`, the
   held-stories findings, the In-Flight Teammates rows, the budget check and the `Seam D` evaluation.

   **Minimum mechanism (Rule 26(c)).** Failure caught: a defect a repair or a fold wrote into
   the subject, such as a subscription broadcast from a burn hash, a destination rebind placed
   before the assignment that overwrites it, or a config key a repair left in place so the loader
   raises at start. This round's catches are all of that kind: no first-authored defect is unique
   to it. Most MAJORs at every adversarial pass sit in text the previous repair wrote, and
   the next pass is the only reader of that text; the terminal pass is also the counted exit
   Check 24 reads (Rule 8). False-positive cost: one pass and its repair per round until the
   exit. Removal condition: repairs that measurably stop writing defects, and a Rule 8 that no
   longer counts an exit.

   **A MAJOR whose every `quote:` span the previous repair wrote does not block
   `EXIT_CONDITION_MET`.** The merge classes it and writes `findings_major_repair_introduced:`,
   `findings_major_unjoined:` and `repair_introduced_keys:` into the pass header beside
   `findings_major_underived:`. The rule, the blocking count and its closure as `repaired`,
   never `DEFERRED`: `team-roles/adversary.md`, "The verdict". Check 24 believes a merged pass's
   `findings_major_underived:` and `findings_major_repair_introduced:` only while the merge's newest
   write-ledger row for that pass records its bytes; on a pass whose bytes differ from that row both
   read 0 and every MAJOR blocks, so never edit a merged pass file.

   **A pass that meets the ceiling only because its repair-introduced MAJORs were subtracted is
   PROVISIONAL: it does not end the series.** The merge stamps it `EXIT_CONDITION_NOT_MET` and prints
   a NOTE. Repair its MAJORs, then dispatch ONE full-width confirming pass as the next pass number, over
   the parts `round merge map --derived` prints. `round converge-state` answers `CONTINUE` at any pass number, so no
   resolution record is owed and the confirming pass declares no `resolves_divergence:`. The confirming
   pass may close on the same subtraction; numbered 3 or more and not met, it caps the series. A pass
   whose header carries no `repair_share_measure:` is never provisional.
4. Append the step's changelog ("Where a changelog is written" below), then proceed to
   the step's next action. A story file's changelog is written by each repair pass instead. Nothing is
   appended to a story file after the terminal pass except by a recorded repair.

**A script, gate or hook refusal the lead cannot clear, which no step routes elsewhere, is put to the operator under Rule 11's dispatch-then-ask (`rule-bodies/rule-11.md` "Operator decisions: dispatch, then ask"); a gate STOP keeps its adjudication route.**

## Where a changelog is written (referenced by step files)

**A changelog entry is a record of one sprint's passes over an artifact, so it is written
to that sprint's slot and never appended to the durable artifact itself:**

```
_bmad-output/planning-artifacts/s<N>/changelog-<artifact>.md
```

`<N>` is `sprint_id` (`scripts/ai-dlc/go/ai-dlc sprint id`); `<artifact>` is the
stem of the artifact the entry is about — `changelog-product-brief.md`, `changelog-prd.md`,
`changelog-architecture.md`. Append to the file if the sprint has already opened one. A
story file's changelog stays INLINE in the story: a story already lives in `s<N>/stories/`,
so it carries its own sprint and has no durable artifact to pollute.

**Why this is not a preference.** A durable artifact carries no sprint token by rule 3 of
the artifact path grammar, and that is what makes it durable. Appending per-sprint prose to
it puts sprint-scoped content at a sprint-independent path — the same defect
`artifact-consolidation.md` had for its four working files, which is why it now writes them
to `s<N>/` too. Measured on the reference consumer before this changed: the live product
brief was 1030 lines, of which **223 (21%) were four changelog entries carrying the same date
and all belonging to ONE sprint**, sitting inside an artifact the whole-read budget pools.

**NOTHING IN CORE READS ONE. HOME IT, NEVER DROP IT.**
The entries are evidence a human reads when asking
what a sprint did to an artifact, and a coverage report can cite one; deleting them breaks a
record the pass produced. **Existing entries already inside a durable artifact are MOVED into
the slot of the sprint they describe, never removed.**

**For architecture, run `scripts/ai-dlc/go/ai-dlc architecture close --sprint <N>`.** It writes the changelog's record-inventory section, regenerates the index and commits by explicit path; write the lead's prose beside the inventory.

## Adversarial review dispatch (referenced by step files)

When a step file says "run an adversarial review pass", execute this. It is the REVIEW half of
the Rule 8 cycle; the repair half is below.

**No Skill runs.** The convergence review is ai-dlc-native: the method is `team-roles/adversary.md`,
read with the native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`. The bmad skill `/bmad-review lenses=adversarial` is NOT invoked here — its contract
(*find at least ten issues; re-check rather than stop on zero findings; emit no severity, priority, or ranking*) has
no fixed point in a loop whose exit criteria are a bounded severity residue, and it forbids the
severity fields Check 24 reads. It remains correct for a ONE-SHOT cynical sweep, and the step
files that run one still invoke it.

**Dispatch** ONE `adversary` per pass, or one shard per story plus ONE cross-story shard
when the artifact is two or more files ("Shard a multi-file artifact" below), or one shard
per section plus ONE cross-section shard when the artifact is one document that
`part map` partitions ("Shard a single document" below), or one shard per
subject part plus ONE cross-part shard when the artifact is the requirements
subject ("Shard the requirements subject" below). A pass of two or more members (its shards
plus the cross shard) is dispatched as Rule 28 "A wide round is run by a round-dispatcher." says;
a one-member pass is dispatched by the lead. The cross shard is briefed
`shard: cross/<K> g1/1 <ordinals>` with every ordinal 1..K of the map's K ("Validation cycle" item 1,
"The cross agent"), writes `cross.md`, and goes out in the same waves as the parts.
Agent tool, bound to `.claude/team-roles/adversary.md` per
SKILL.md Rule 19 (both bindings: `model`, and the standing role-contract Read line only when the dispatch does not select the role's rendered definition). Give it: the
artifact path under review, the canonical output path, the pass number, and — on pass 2+ — the
PRIOR pass's findings and the repair record, because pass 2+ reviews the REPAIR, not the document
again. A sharded pass after the series' first dispatches only the parts
`scripts/ai-dlc/go/ai-dlc round merge map --derived [--document <artifact path> | --subject <N> --base <base sha>] <that dir>`
prints (the mode flags are the ones the mode's join takes; files mode prints the full map with a `full width:` reason,
document and subject modes narrow, and a set that falls to the full map carries the engine's `full width:` reason on
the header line), plus the cross shard
(which still reads the whole subject); the merge refuses a shard outside that set and the convergence
validator refuses a dispatched set that differs from it. Every adversary brief, sharded or not, also carries the early-write instruction of
"Validation cycle" item 1: header first without its verdict value, each finding appended as verified, and ONE final
act once it has finished, never with the header: the ONE Bash call
`scripts/ai-dlc/go/ai-dlc round mark <shard path> <step> adversary <shard> findings=<n>`,
which appends `seat-complete: <step> adversary <shard> sha=<hex> findings=<n>`. That call is the
one sanctioned Bash write to a shard; every other write is Write or Edit, never Bash (the merge
refuses a shard written or amended through Bash after its last Write or Edit, by its content
seal; `seal check` owns the check, and `round mark` re-seals what it writes). `<shard>` is
the shard file's own key, its basename without `.md` (`<ordinal>` or `cross`; `none` when the brief carries no `shard:` value) and
`<n>` its `### ` findings, each a `### ` heading inside `## Findings` with an UPPERCASE severity word (FINDING GRAMMAR in `scripts/ai-dlc/go/internal/round/merge_adv_grammar_decide.go`; item 1's `##` seat example does not apply to a shard), and on the convergence axis each CRITICAL or MAJOR one carrying its id (THE FINDING ID, same file). On every axis, once ANY shard in the directory carries a
`seat-complete:` line anywhere, the merge refuses every shard in it that does not end in
exactly one, or whose `findings=<n>` differs from the findings it parses there. Its limit: a directory where no shard carries the marker merges
unchecked, exactly as before. That is a directory written before this instruction, and also a
round where no shard has finished — which the join's `--complete` beat, not the merge, keeps
from reaching the merge. The merged record's `tool_use_id` is the derived id of `cross` (of `cross-1` in a per-group set).

It writes findings to `_bmad-output/planning-artifacts/s<N>/<artifact>-adversarial-p<M>.md`
carrying a `SKILL_INVOCATION_PROVENANCE v1` block. Every review brief, sharded or not, carries
that block as the generated `provenance-block/adversary-pass` region of `team-roles/adversary.md`
(an elicitation brief: the `provenance-block/elicitation` region above) copied verbatim (`sync taught-schema` renders it from `.claude/schemas/provenance-block.json`),
never as a field list the lead retypes. Every dispatched adversary, sharded or not, writes `tool_use_id: NOT_ACCESSIBLE`, because it
cannot know its own dispatch id. An unsharded pass's id is the `tool_use_id` of its dispatch's row in
`_bmad-output/spawn-ledger.jsonl`, which the lead hands to `provenance stamp`. The merge derives each shard's dispatch id
from the harness records: the write ledger names the agent that wrote the shard, its meta file names
the dispatch, and the spawn ledger must record that dispatch as an `adversary`. Write your shard
with Write or Edit, never Bash; a Bash-written shard has no harness record and the merge refuses it.
Filename numbering is load-bearing: Check 24 orders the series by the `p<M>` token.

In files (stories) mode, a part shard of a pass after the first whose story is unchanged since the previous pass
reviews the WHOLE story, not only the REPAIR: it compares its story's sha256 with the pair the prior pass record's
`artifact_sha:` line notarizes for its stem, and `round brief adversary` writes that procedure into every part brief of
such a pass. The cross shard, and every shard in document and subject modes, reviews the REPAIR.

**Join** with the bounded-join beat (above): `scripts/ai-dlc/go/ai-dlc round wait --complete <findings_path>`, which takes a file as delivered only once it ends in its `seat-complete:` line and that line's `sha=` matches.

**Stop a hung review seat the beat names.** Under `--complete`, every beat prints one `REVIEW SHARD` line per undelivered shard with its agent's silence age; the agent is the transcript whose brief names the shard's path. A `REVIEW SEAT HUNG` line names an agent whose newest record is a tool_use with no result older than 1200 s (`AI_DLC_HUNG_TOOL_SECS`); stop that agent with TaskStop and re-dispatch that shard. Use `--shard-header` for adversarial review shards only: a target under a `*-repair` or `*-repair-*` shard directory is refused at arming (exit 2); join repair parts without the flag.

**Check a single adversary's pass for finding keys before you stamp it.** Before the lead stamps a pass that one adversary wrote itself (an unsharded pass, or a SERIAL document's single review), run `scripts/ai-dlc/go/ai-dlc round merge check-keys <pass file>`; stamp it on `KEYS-OK` or `KEYS-SKIP`, and on `REFUSED`, have the adversary apply the remedy the refusal prints and run the check again.

**A re-dispatched shard is merged with `--rerun`.** Write-ledger rows never expire, so after a stalled adversary is re-dispatched the merge refuses its shard as written by two adversary dispatches. When it does, run the same merge with `--rerun <shard>.md@<the re-dispatch's dispatched-at>` (repeatable, one per re-dispatched shard). The re-dispatch is a NEW dispatch, and a refusal naming a writer of another shard is a finding, never a timestamp to move. A `REFUSED: DOUBLE-WRITE <shard>.md:` refusal means no start exists, because a writer kept writing after another writer's first row: follow its remedy, and never search for a start.

**The probe ledger is load-bearing until the consumer's hook writes `transcript_path`.** Do not rotate or truncate `subagent-context.jsonl` mid-round: a shard row without `transcript_path` takes its dispatch id from that ledger alone. A refusal naming a row that "predates transcript_path" is re-run after the next dispatch writes the new keys, never hand-filled.

**Shard a multi-file artifact (Rule 28, "Split dispatch": files axis).** When the artifact under
review is two or more files (`stories/`), dispatch one `adversary` shard per story plus ONE
cross-story shard, in waves (Rule 28, "Split dispatch"). The part set is derived: run
`scripts/ai-dlc/go/ai-dlc part dir <artifact path> <M> [--sprint <N>]`, which creates
the pass directory (shaped `_bmad-output/planning-artifacts/s<N>/shards/<artifact>-p<M>/`) and prints its
physical absolute path; that printed path is `<that dir>` everywhere below and the lead never types a shard
dir name. `--sprint` is required when the artifact is not under `planning-artifacts/s<N>/`, and then it is
the route snapshot's `sprint_id`. A refusal before any member of pass M is dispatched names the next pass;
take it. Once any member of pass M is dispatched, pass M is resumed with
`scripts/ai-dlc/go/ai-dlc part dir --existing <artifact path> <M> [--sprint <N>]`, which creates nothing and prints the same path, never
skipped: every beat-join, MISSING re-dispatch, `--rerun` merge and post-compaction recovery uses
`--existing`, and only the first creation of a pass uses the creating form. Then run
`scripts/ai-dlc/go/ai-dlc round merge map <that dir>` for the series' first pass, and
`scripts/ai-dlc/go/ai-dlc round merge map --derived <that dir>` for every pass after it, which prints
`<ordinal>\t<basename>` for every story under a `full width:` reason, and the merge still stamps
`shard_set_derived_from:`. Each per-story shard gets its ordinal and basename, the line
`shard: <ordinal>/<K> <basename>`, and the output path `<that dir>/<ordinal>.md`. The cross-story
shard gets `shard: cross/<K> g1/1 <ordinals>` (every ordinal 1..K), the whole map, every
story to read ("Validation cycle" item 1, "The cross agent"),
and `<that dir>/cross.md`. Every finding carries one `stories:` line in the grammar
`scripts/ai-dlc/go/internal/round/merge_adv_grammar_decide.go` defines. Beat-join every shard path with
`--complete --shard-header convergence`, then run the join
`scripts/ai-dlc/go/ai-dlc drive merge -- <that dir>`. It refuses (exit 1, `REFUSED:`, nothing
written) unless every ordinal and the cross shard delivered exactly once, every finding
respects the partition, and (in a per-group set) no cross finding outside its owner's shard repeats the owner's identical
cited set and every cross shard's `artifact:` equals `cross-1`'s. It then sums the counts, recomputes the verdict (a shard's own verdict is
advisory) and writes the one `<artifact>-adversarial-p<M>.md` above. Check 24 reads that file as
it reads an unsharded pass. A single-file artifact is sharded by section (below), and passes stay
serial (exception 2).

**Shard a single document (Rule 28, "Split dispatch": sections axis).** When the artifact under
review is one file, run `scripts/ai-dlc/go/ai-dlc part map <artifact path>`. A
`SERIAL:` line means the document does not partition: dispatch ONE adversary whose brief carries
`shard: none (serial-document)` (Rule 28 exception 4), after `scripts/ai-dlc/go/ai-dlc part dir <artifact path> <M> [--sprint <N>]` (`--sprint` whenever the document is outside `s<N>/`) has opened pass M: the printed directory carries only the era token and the map record `.map`, and the adversary writes the pass at the usual `s<N>/<artifact>-adversarial-p<M>.md`, never into that directory. Otherwise the map prints
`<ordinal>\t<first-line>\t<last-line>\t<heading>` per part (a pass after the series' first dispatches only the
rows `scripts/ai-dlc/go/ai-dlc round merge map --derived --document <artifact path> <that dir>` prints, plus the cross shard; document mode narrows by part content: the merge notarizes each part's `part_sha:` digest and the cut-table runs in `part_run:` (`-` when none), and a pass owes the parts whose digest is not uniquely unchanged since its predecessor, the parts its CRITICAL and MAJOR findings cite, and a cut table's whole run, with the full map and a `full width:` reason where a list is missing or unjoinable); run
`scripts/ai-dlc/go/ai-dlc part dir <artifact path> <M> [--sprint <N>]` (creating form for the
first creation of pass M, `part dir --existing` once any member of pass M is dispatched, as in "Shard a
multi-file artifact"), which creates the pass directory (shaped `_bmad-output/planning-artifacts/s<N>/shards/<artifact>-p<M>/`)
and prints its physical absolute path, that printed path being `<that dir>` below, and dispatch, in waves (Rule 28,
"Split dispatch"), one `adversary` per part plus ONE cross-section shard. Each part shard gets its ordinal, its line
range and heading, the line `shard: <ordinal>/<K> <heading>`, and the output path
`<that dir>/<ordinal>.md`; it reads its line range of the REAL document, read-only, never a copy.
The cross-section shard gets `shard: cross/<K> g1/1 <ordinals>` (every ordinal 1..K), the whole map,
the whole document to read,
and `<that dir>/cross.md`. Every finding carries one `sections:`
line citing map ordinals (a part shard only its own, a cross shard two or more, any of them), and every
shard notarizes the WHOLE document's `artifact_sha` with `artifact:` naming the document. Beat-join
every shard path with `--complete --shard-header convergence`, then run the join
`scripts/ai-dlc/go/ai-dlc drive merge -- --document <artifact path> <that dir>`. It re-derives
the ordinal set from `part map`, refuses (exit 1, `REFUSED:`, nothing written) unless every ordinal
and the cross shard delivered exactly once, every finding cites `sections:` within the partition,
no cross finding outside its owner's shard repeats the owner's identical cited set, and every shard notarized the document's current sha, then writes the one
`<artifact>-adversarial-p<M>.md` above.

**Shard the requirements subject (Rule 28, "Split dispatch": subject axis).** When the artifact
under review is the requirements subject (`steps/requirements.md` section 5), the series is
`s<N>/requirements-adversarial-p<M>` and every pass of it is sharded. Run
`scripts/ai-dlc/go/ai-dlc part dir <the subject manifest path> <M> [--sprint <N>]` (creating form for the first creation of pass M,
`part dir --existing` once any member of pass M is dispatched, as in "Shard a multi-file artifact"), which creates the
pass directory (shaped `_bmad-output/planning-artifacts/s<N>/shards/requirements-p<M>/`) and prints its physical absolute path,
that printed path being `<that dir>` below, and run
`scripts/ai-dlc/go/ai-dlc part subject map <N> --base <base sha>`, with the base read from the
subject manifest, never re-derived. The map prints
`<ordinal>\t<file>\t<first-line>\t<last-line>\t<heading>` per part (a pass after the series' first dispatches only the
rows `scripts/ai-dlc/go/ai-dlc round merge map --derived --subject <N> --base <base sha> <that dir>` prints, plus the cross shard; subject mode narrows by part content as document mode does, keyed on each part's file, `part_sha:` digest and the `part_run:` runs, with the full map and a `full width:` reason where a list is missing or unjoinable). A subject that maps to one
part gets ONE adversary whose brief carries `shard: none (serial-document)` (Rule 28 exception
4); it writes `requirements-adversarial-p<M>.md` itself, with `artifact:` = the subject manifest
and `artifact_sha:` as one `<stem>=<sha>` entry per subject file (write the separator as `@`;
`=` is accepted when read). Otherwise dispatch, in waves (Rule 28, "Split dispatch"), one `adversary` per part plus ONE
cross-part shard. Each part shard gets its ordinal, its file, its line range and heading, the
line `shard: <ordinal>/<K> <file-stem> <heading>`, and the output path `<that dir>/<ordinal>.md`;
it reads its line range of the REAL file, read-only. The cross-part shard gets
`shard: cross/<K> g1/1 <ordinals>` (every ordinal 1..K), the whole map, the whole subject
to read — across files as well as within one —
and `<that dir>/cross.md`. Every finding carries one
`sections:` line citing map ordinals (a part shard only its own, a cross shard two or more, any of them).
Every shard notarizes `artifact:` = the subject manifest and `artifact_sha:` as one
`<stem>=<sha>` entry per subject file, as the files are on disk. Write the separator as `@`;
`=` is accepted when read. Beat-join every shard path with
`--complete --shard-header convergence`, then run `scripts/ai-dlc/go/ai-dlc drive merge -- --subject <N> --base <base sha> <that dir>`.
It re-derives the ordinal set from `part subject map`, refuses (exit 1, `REFUSED:`,
nothing written) unless every ordinal and the cross shard delivered exactly once, every
finding cites ordinals within the partition, no cross finding outside its owner's shard repeats the owner's identical cited set, and every per-stem sha matches the disk, then
sums the counts, recomputes the verdict and writes
`_bmad-output/planning-artifacts/s<N>/requirements-adversarial-p<M>.md`. `--document` refuses a
shard dir named `requirements-p<M>`, so no sharded pass of this series is written in document
mode. Check 24 arm K3 (`gate-validation.md`) holds the series to the subject shape.

**Zero findings on a later pass is the EXPECTED outcome, not a suspicious one.** The cycle exists
to reach it. An adversary that manufactures a finding to justify its pass sends the remediator to
edit a correct artifact, and the edit is where new defects come from.

## Divergence resolution dispatch (referenced by step files)

When the cycle **STOPS** — a pass stamps `DIVERGENT_HARD_BLOCK`, or Check E fires a STALL — the
Rule 8 cycle does not end. It waits. Execute this, in this order. You cannot skip a step: the
PreToolUse hook denies every `Agent` / `Skill` / `Task` dispatch until step 3 has produced a file.

A p3 that does not stamp `EXIT_CONDITION_MET` CAPS the series (`round converge-state` state `CAPPED`, exit 1)
and STOPS it exactly as a STALL does, unless it is PROVISIONAL ("Validation cycle" item 3): its record is `s<N>/<artifact>-resolution-p3.md`, resolving
`<artifact>-adversarial-p3.md`, and the next pass declares it in `resolves_divergence:`. Every sharded
pass after a series' first reviews the REPAIR: dispatch it over the parts
`scripts/ai-dlc/go/ai-dlc round merge map --derived [--document <artifact path> | --subject <N> --base <base sha>] <that dir>` prints (files mode prints the full map; document and subject modes narrow by part digest, and a full map carries its `full width:` reason) plus the cross shard,
and the merge stamps `shard_set_derived_from:`.

In files (stories) mode, a part shard whose story is unchanged since the previous pass reviews the WHOLE story, not
only the REPAIR; its brief carries how it decides that. The cross shard reviews the REPAIR.

**STOP → ADJUDICATE → RESOLVE → VERIFY**

1. **STOP.** No further pass on the artifact as it stands. Do not dispatch a remediator: a repair
   on unchanged scope is what diverged, and running one now is the failure repeating.
2. **ADJUDICATE.** File the adjudication as a timed pending decision (`rule-bodies/rule-11.md`, section
   proceed after a 30-minute veto window). **The lead recommends the kind; the operator may veto it.**

   **Present a DECISION, not the findings.** The operator is being shown one thing — which
   resolution KIND — and everything that is not that question is material they must read past to
   answer it. Emit, in this order and nothing else:

   a. **One sentence naming the decision.** Not the finding, not its severity, not how the pass
      graded it: the choice in front of them. *"Do I fix two sentences in the spec, or delete
      them, before the discovery step closes?"*
   b. **The `DECISION PENDING` block with 2–4 option lines, never an `AskUserQuestion`.** First run
      `scripts/ai-dlc/go/ai-dlc round converge-kinds --series <the series prefix>` and
      offer only the kinds it prints as `RUNNABLE`. The text above the block's heading names the pass being
      resolved by its file name, in backticks. Each option line opens with its resolution KIND token
      (`CUT_SCOPE`, `REVERT_REPAIR`, `CHANGE_APPROACH`, `RESTART_CYCLE`, `REOPEN_AFTER_MET`), then carries the
      concrete edit it authorizes, and what it costs. An option the lead has not worked out well
      enough to state that way is not an option yet — work it out or drop it.
   c. **Exactly one option marked `(Recommended)`, with the one reason.** A menu with no
      recommendation hands the judgment back and is a defect of the presentation, not a display
      of neutrality; the lead has read the artifact and the operator has not.
      **When an option touches a `LOCKED_REQUIREMENTS` entry** — the record's
      `locked_requirements_touched:` names an entry — **still mark one option
      `(Recommended)`, and state each option's effect on that entry**, including the value it
      leaves in force (SKILL.md Rule 11(a)). The locked value is an operator-owned value: the
      operator may veto it. Cite the pass artifact the decision arises from by `path:line`.

   Where a repair weakened something LOAD-BEARING — an AC, a predicate, a guard, a
   `LOCKED_REQUIREMENTS` entry; test: *after the edit, can the check still FAIL?* — say so in (a),
   and state per option what it does to that thing rather than which option you would take.
   That is the one fact that changes which kind is correct, so it belongs in the decision
   sentence rather than in the evidence the operator has to go looking for.

   The findings, the repair that caused them, and the derivations behind them stay in the pass
   artifacts, where they already are. Reproducing them in the escalation is what turns a
   90-second decision into four round-trips.

   Record what you presented: the resolution record's `options_presented` and
   `recommended_option` are the machine-readable half of this step.
3. **RESOLVE.** *A repair edits the artifact to close findings on UNCHANGED scope. A resolution
   changes WHAT IS UNDER REVIEW.* The LEAD writes the record — not the adversary (it would only be
   echoing the lead's claim) and not the remediator (it authors repairs, which is the thing being
   stopped). Write it to `_bmad-output/planning-artifacts/s<N>/<artifact>-resolution-p<M>.md`
   (`<M>` = the pass being resolved). **This write is permitted while paused**; it is the one write
   the pause is waiting for.

   ```
   <!-- ADVERSARIAL_RESOLUTION v1
   resolves: <path of the DIVERGENT_HARD_BLOCK pass>
   resolution: REVERT_REPAIR | CHANGE_APPROACH | CUT_SCOPE | RESTART_CYCLE | REOPEN_AFTER_MET
   adjudicated_by: operator | timed
   artifact: <path of the artifact under review>
   artifact_sha_before: <MUST equal the resolved pass's artifact_sha>
   artifact_sha_after:  <sha256 after the resolution>
   artifact_bytes_before: <int>
   artifact_bytes_after: <int>
   scope_delta: <what changed, concretely>
   locked_requirements_touched: <none | entries + the operator's authorization>   # absent reads as none
   operator_authorization: <ISO-8601 UTC ts of the operator's message> | "<verbatim quote of it, >=12 chars after whitespace is collapsed; a short message is quoted whole, numbering included>"
   timed_decision: <DP-<s>-<n>, the decision that proceeded on its timer; absent when the operator answered>
   options_presented: <int, >=2>   # how many resolution options step 2(b) put to the operator
   recommended_option: <the one you marked (Recommended), named so the operator's reply identifies it>
   archive: <dir>            # RESTART_CYCLE only
   ADVERSARIAL_RESOLUTION_END -->
   ```

   **Fill exactly one of `operator_authorization:` and `timed_decision:`.** `timed_decision:` when the
   block's stated time passed with no answer, written after the entry's `**Proceeded:**` line; `operator_authorization:` when the operator answered; an answer
   under 12 characters cannot be quoted, and `rule-bodies/rule-11.md` says how to go on from it.
   `resolution:` is the kind the block's `(Recommended)` line opens with. Until the stated time, name this
   record's file in no Write, Edit or Bash call. One decision releases one record: a later stop is put on a
   block of its own, under a new id.

   | kind | what it means | what the gate checks |
   |---|---|---|
   | `REVERT_REPAIR` | put the artifact back to a state an earlier pass reviewed | `artifact_sha_after` must equal some earlier pass's `artifact_sha` |
   | `CUT_SCOPE` | remove the contested scope | `artifact_bytes_after` **<** `artifact_bytes_before`, or `scope_delta` quotes (in `"` or backticks) at least 20 bytes the resolved pass reviewed that are gone from the artifact, when this checkout still holds those reviewed bytes (the pass's snapshot, or a commit) |
   | `CHANGE_APPROACH` | a different approach, on the operator's authority | sha changed; `scope_delta` present |
   | `RESTART_CYCLE` | abandon the series and start over | as above, **plus** the passes MOVED to an existing `archive:` dir |
   | `REOPEN_AFTER_MET` | the series had already stamped `EXIT_CONDITION_MET` and the artifact moved after it | sha changed; `scope_delta` names what moved |

   **For the requirements subject** the record's `artifact:` is the subject manifest, and
   `artifact_sha_before` and `artifact_sha_after` each carry one `<stem>=<sha>` entry per subject
   file, every stem on both sides. `artifact_bytes_before` / `artifact_bytes_after` are the sums
   over the subject files, so `CUT_SCOPE` compares summed bytes, or takes a quoted span gone from every subject file. `REVERT_REPAIR` matches per
   stem: every stem's after sha equals that stem's sha in one earlier pass's `artifact_sha`.
   Write the separator as `@`; `=` is accepted when read.

   **For the stories series**, after the resolution's edit and before `artifact_sha_after` is filled, run
   `scripts/ai-dlc/go/ai-dlc strategy bind --sprint <N> --stories-dir _bmad-output/planning-artifacts/s<N>/stories`,
   with the `--letters` of `stories-test-strategy.md` section 5, and then
   `scripts/ai-dlc/go/ai-dlc provenance stamp --strip <the series' story files>`, a folded bug-fix story left
   out: the next pass's dispatch runs both too, and they must find nothing left to write.

   **After a restore for a `REVERT_REPAIR` record of the stories series**, take each `--letters` value from the restored story's own
   `## Strategy Test IDs` table: its count of rows for that criterion.

   **A `CHANGE_APPROACH`, `CUT_SCOPE` or `REVERT_REPAIR` record is written BEFORE its repair or restore, with its after
   fields `PENDING`.** Follow this order:
   1. Write the record with the literal `PENDING`, alone, as the whole value of
      `artifact_sha_after` and of `artifact_bytes_after`. Fill every other field. No other kind
      accepts `PENDING`.
   2. Clear the pause flag (`scripts/ai-dlc/go/ai-dlc session clear-pause`, as its own Bash call, which must exit 0), then dispatch the repair the
      record authorizes.
   3. When the repair is done, replace both `PENDING` values with the sha256 and the byte count of
      the files on disk, in the form the record's `artifact_sha_before` and `artifact_bytes_before`
      use. For a `REVERT_REPAIR`, write instead the earlier pass's whole `artifact_sha`, in the form that pass has it.
   4. Confirm that no `PENDING` is left in the record, and that
      `scripts/ai-dlc/go/ai-dlc round converge-state --series <the series prefix> --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`
      answers `RESOLVED`. It answers `RESOLVED` on a `PENDING` record too, so check both.
   5. Dispatch the verification pass (step 4, VERIFY).
   When a record's after-state is the only thing wrong with it, `round converge-state` answers `UNFILLED`
   (exit 1) and every dispatch is denied. That covers the last pass's own record (`PENDING` on a kind
   that does not accept it, or a value that only opens with `PENDING`) and a record a later pass has
   followed (a field still `PENDING`, or an `artifact_sha_after` that is not the sha that pass
   reviewed). Make the fix that answer names, in that same record or files; no operator decision is
   owed, and no second record is written. An `UNFILLED` line (exit 1) can also name a pass file instead of a record, whatever the records say; it then names what is wrong in that file and the fix.

   **Where a record rests on a review pass that names no `artifact_sha`, the stop waits on that pass.** Nothing in the record is then to
   be filled in. `round converge-state` prints the fix on its line for `UNFILLED`; for any other stop that line holds the state and a pass
   alone, and the fix is in the denial of the dispatch and in the message that holds the end of the turn. Put into the pass the line the
   fix gives, from the first of its sources whose condition holds, and mark the pass again with the command it prints. No operator
   decision is owed for that, and no second record is written. Where the condition of none holds, put no value in and ask the operator.

   **THE CYCLE GETS ONE SANCTIONED RESOLUTION; A SECOND MUST BE ANCHORED.** Arms C, D and E
   each STOP the cycle and all three take this same exit, so a cycle stopped and released
   repeatedly reads to every one of them as a cycle being legitimately resolved. Arm I counts
   the records. Past the first, the newest one must declare `CUT_SCOPE` or `REVERT_REPAIR` —
   the two kinds whose claim is checked against the reviewed text in the table above. A second
   `CHANGE_APPROACH` or `RESTART_CYCLE` is the cycle trying again at the same size, nothing
   can check the claim, and the hooks deny every dispatch until the kind changes and the record counts as made or
   still to come.

   The block lifts on the same pass the moment it does — it never denies the verification pass
   a record was written to authorize — and it does not apply once the series stamps
   `EXIT_CONDITION_MET`. If a document genuinely needs more, file the raise of
   `AI_DLC_RESOLUTION_CEILING` as a timed pending decision.

   **The newest release is a record for the newest pass that has a counted one, and past the first release it must also be MADE.**
   Of two records for that pass, one that was made is taken. A record for an earlier pass never stands in for one that
   was not made. Every counted record stays counted.
   - For the last pass, every file `artifact_sha_after` names is on disk with that sha256, no file the
     pass reviewed is left out while it is still there, and at least one file differs from what the pass reviewed. A
     `CUT_SCOPE` shown by its byte counts also has fewer bytes on disk than the pass reviewed.
   - For an earlier pass, of any kind, `artifact_sha_after` is the `artifact_sha` of the pass right after it, in either form, whether that
     pass declares the record or not. For a kind other than `REVERT_REPAIR` that pass also reviewed other bytes than the
     resolved one, and for a `CUT_SCOPE` shown by its byte counts fewer. A next pass that names no sha stops the series until it names it; one that was invoked before this was asked for is not compared.
   - A file that cannot be found or read counts as not made. A listed story is looked for in the sprint's
     stories directory; any other artifact by the `artifact:` of the pass, then by the record's own.
     Correct `artifact:` in the record when the stop says so. A file of the requirements subject that the subject
     manifest no longer lists cannot be looked for, and is not taken as gone.
   - A record that is refused and still counted as a release counts as not made, `REVERT_REPAIR` too, such as one refused
     for how a line is written, a cut whose snapshot file holds other bytes than those it is named for, a cut that leaves
     out of `artifact_sha_after` a reviewed file which is still on disk and still holds the quoted span, or one whose
     `timed_decision:` another record may already cite. Make the fix the stop prints.

   **`PENDING` lifts this stop before the change is made.** On a `CHANGE_APPROACH`, `CUT_SCOPE` or `REVERT_REPAIR` record for
   the last pass it says that the repair is still to come, so a `CUT_SCOPE` or `REVERT_REPAIR` record with `PENDING` in its after
   fields lets the cut or the restore be dispatched. A filled value is held against the disk, as above. A `CHANGE_APPROACH` past the ceiling stays
   stopped, filled in or not.

   **A `CUT_SCOPE` or `REVERT_REPAIR` record for the last pass must be MADE at every release, the first one too.** Wherever a sound one would
   resolve an F, C, E or M stop, it is held against the disk as above. When the cut or the revert was not made the stop stands:
   `round converge-state` answers `UNFILLED` (exit 1) with the fix, or `CEILING` (exit 1) past the ceiling while the last pass is not
   `EXIT_CONDITION_MET`, and every dispatch is denied until the record matches the disk or the change is made. `PENDING` alone in both after fields still lifts the stop before the change. Where a reviewed file is
   gone and the stories directory cannot be resolved, the record does not count, and the fix, past the first release too,
   is to make that directory readable.

   **A `REVERT_REPAIR` record goes back to a pass that reviewed OTHER bytes than the one it resolves.** One that names the
   same bytes does not count, for restoring them changes nothing. Make the fix the stop prints: go back to the pass it
   names, or resolve it again in that record as another kind.

   **A restore puts back every file the earlier pass reviewed, and removes a file only where the resolved pass reviewed it and the
   earlier pass did not.** A file neither pass reviewed stays as it is, such as a folded bug-fix story or a story made since. Then
   write the earlier pass's whole `artifact_sha` as `artifact_sha_after`, and the byte count of the files it names as
   `artifact_bytes_after`.
   If a file still differs once the restore and the commands the step runs after it are done, resolve it again in that record as
   another kind, as the stop prints.

   **`EXIT_CONDITION_MET` IS A FREEZE POINT, AND THE CYCLE IS ORDERED.** Rule 8's intensity
   arrow is a sequence — Party Mode → Advanced Elicitation → Adversarial Review — so
   elicitation runs BEFORE the convergence cycle, never after it. Once a series stamps
   `EXIT_CONDITION_MET` the artifact it notarised is frozen for that step.

   A pass that runs after MET and reports any CRITICAL or MAJOR is proof the artifact moved
   after it was signed off: the same bytes reviewed under the same contract yield the same
   residue. That is a RE-OPEN, arm J stops it, and it costs a fresh sub-cycle. A pass after
   MET that finds NOTHING is the intensity FLOOR being met and costs nothing — the arm
   requires a non-zero residue precisely so the floor is never punished as a defect.

   Rule 7 ("fix it directly in the artifact") governs findings raised INSIDE the cycle.
   After MET, an improvement is DEFERRED to the next step's artifact, or it re-opens the
   series on this record. It does not simply happen: the measured instance was an
   elicitation editing an artifact its own series had already notarised, buying a five-pass
   sub-cycle nobody scheduled.

   **Every MAJOR the terminal MET pass leaves is closed on a record** (Check 24 arm J3), the
   underived ones included. A MAJOR's key is `<shard-file>#<id>`, the remediator's `source:`
   grammar (`1.md#F-1`, `cross-2.md#F-1`; an unsharded pass keys on its own file name). Close
   each key one of two ways:
   1. REPAIRED: an entry of `<artifact>-repair-p<M>.md` or `<artifact>-serial-repair-p<M>.md` for
      the terminal pass M names it in `source:` with `disposition: repaired`, and the record
      starts from a sha that pass notarized.
   2. DEFERRED: `s<N>/<artifact>-deferral-p<M>.md` beside the pass carries the pair
      ```
      - source: <key>
      - deferred-to: <successor step>
      ```
      where the successor is `requirements` for a carry-over-evaluation (`coe`) series, whose context digest is
      `requirements-context.md`, and `architecture` for a requirements or research-requirements series, whose digest is `architecture-context.md`. The successor's analyst restates each deferred key verbatim in
      that digest, as a requirement input, and that step's Check 24 refuses a key
      the digest does not name. Any other series (stories, architecture) closes its
      MAJORs only by repair.
   Otherwise dispatch another pass in this series.

   **A MAJOR that needs an architecture decision closes the same way in the stories and
   architecture series: by way 1, REPAIRED, on that series' own repair record.** The decision
   itself, an `AD-<n>` that binds the capability or a `- **No-AD:** CAP-<n> — REASON: …` line,
   goes into `ARCHITECTURE-SPINE.md`, where Check 30 joins every capability to one of the two. A
   deferral naming the key FAILs Check 24 arm J3.

   **A key the pass header lists in `repair_introduced_keys:`, or a `NOTE (R)` of Check 24 lists,
   closes only by way 1, REPAIRED**;
   a deferral naming it does not close it (`team-roles/adversary.md`, "The verdict").

   **Convergence check after a repair or deferral closes a key.** Re-run `scripts/ai-dlc/go/ai-dlc gate verdict round converge --series <the series prefix> --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>` before dispatching the next pass; the required result is a `PASS` line and exit 0, and a `FAIL` naming arm J3 means the key is still open.

   **THE AMENDMENT PROCEDURE — a notarized artifact that must move after MET.** Check 24 arm J2
   compares the file the terminal MET pass notarized against the bytes on disk. Amend it one of
   these ways, in the same dispatch as the edit:
   1. A residue or gate repair on unchanged scope: the remediator's structured repair record, in
      the pass directory, with `artifact:`, `artifact_sha_before:` and `artifact_sha_after:`.
      Each repair's before is the previous repair's after, from the notarized sha to the disk sha.
      For the requirements subject the repair is sharded as "Adversarial repair dispatch" shards
      that subject, and each side is the per-stem `<stem>=<sha>` list, chained per stem. Write
      the separator as `@`; `=` is accepted when read.
      A split or merge of story ids is NOT item 1. When `test-strategy.md` moves so that the set of
      story ids its mapping rows name (the story column, `| ST<N>-… | <id> |`) differs between the
      notarized bytes and the bytes on disk, it is a scope change for the test strategy: follow
      items 3 and 4 (one `REOPEN_AFTER_MET` record plus ONE verify pass). Check 24 arm J2 refuses
      a repair chain that changes that set.

      A story repaired after its series met, stamped or not, goes to ONE unsharded remediator. After its last
      edit, while every story's `Kind` and `Resolves to` cells are empty, it runs
      `scripts/ai-dlc/go/ai-dlc strategy bind --sprint <N> --stories-dir _bmad-output/planning-artifacts/s<N>/stories`,
      with one `--letters <story id>:AC<label>=<k>` for each criterion whose table rows carry case letters,
      `<k>` being its count of rows, read from the stories' tables as they stand. Leave out of `--letters` every
      criterion this repair edited, unless its new text names a case it does not letter; for that one give the
      new count. It takes
      `artifact_sha_after` only after that. For a story that carries its provenance block both shas are the
      block's `artifact_sha`: the same remediator then runs
      `scripts/ai-dlc/go/ai-dlc provenance stamp --series <the stories pass prefix> <story-file>...`, and the
      after one is the new block's. For an unstamped story the before sha is
      `shasum -a 256 <file>` taken before the first edit. After the bind the same remediator runs
      `scripts/ai-dlc/go/ai-dlc provenance stamp --strip <story-file>...` over it, and the after sha is
      `shasum -a 256 <file>` then.
   2. A scope change — a later step rewording a capability: append a `(decision)` entry to the
      spec's `.memlog.md` and re-derive `SPEC.md` WHOLE from `.memlog.md` under the instructions Read
      from `.claude/skills/bmad-spec/SKILL.md`; update the `prd.md` sprint-block FR in the same dispatch.
   3. For that scope change, write ONE `REOPEN_AFTER_MET` record above, `artifact_sha_before` =
      the notarized sha and `artifact_sha_after` = the disk sha, whose `scope_delta` names the
      `CAP-<n>` or `FR-S<N>-<n>` it moves. It carries `operator_authorization:` or
      `timed_decision:` like every record; a Tier-2 `DECIDED_AUTONOMOUSLY` entry alone is not authorization.
   4. Run ONE verify pass in the same series citing that record in `resolves_divergence:`. It is
      terminal and notarizes the bytes on disk.
      For the stories series, after the last edit and before the record of item 3 takes `artifact_sha_after` or `artifact_bytes_after`, run
      `scripts/ai-dlc/go/ai-dlc provenance stamp --strip <story-file>...` over every story of the series that
      carries a provenance block. When the verify pass stamps `EXIT_CONDITION_MET`, stamp those stories again
      from it, with the commands of `stories-test-strategy.md` "Story provenance stamp, the last write to the
      sprint's stories in this step".

   **This clause lives here rather than in Rule 8 because `SKILL.md` has no room.** The
   POST-COMPACT RECOVERY PROTOCOL must end inside Claude Code's ~5000-token re-attach
   window, and it ended with THREE tokens of slack; any prose added above it pushes the
   tail out of the window a re-attaching lead can see. Rule 8 already delegates kinds and
   procedure to this file, so this is where it belongs — but the constraint, not the
   taxonomy, is what decided it.

   **EVERY kind requires `operator_authorization` or `timed_decision`, and both are verified.** A
   resolution CLEARS a HARD_BLOCK, so it rests on the operator's words or on a decision they were shown
   and did not veto. For `timed_decision`, Check 24 reads the block, its wait and the operator's silence
   from the session transcript. `operator_authorization` is not free text — it is a *timestamp* plus a
   *verbatim substring* of the operator's own message, and Check 24 checks that substring
   against the harness-owned session transcript using the genuine-operator predicate (the same
   one Rule 29 uses). If no genuine operator message in the pause window contains those words,
   the gate FAILS: a lead-authored resolution is not an operator adjudication. Quote a real span
   of what the operator actually typed (≥12 chars after whitespace is collapsed; a short message
   is quoted whole) — not a paraphrase, and not a token. The
   machine notarizes that a human said it; you and the operator own what it means.

   **FREEZE is not on this list and is rejected by name.** A hard block means CRITICALs rose in
   text a previous pass had already reviewed — text that is *already frozen*. Freezing it again
   removes nothing: the verification pass reads the same bytes and finds the same CRITICALs. There
   is no wording of a freeze that passes Check 24. (Freezing IS the remedy for a *moving artifact*
   — a cycle that cannot converge because the sprint grows under it. Opposite failure, opposite
   remedy. Conflating the two parked a live pipeline for a day.)

   **`RESTART_CYCLE` must MOVE the abandoned passes**, not leave them. A restart takes fresh pass
   numbers, never p1, p2, p3 over the dead cycle's files: `part dir` refuses a sharded series' spent number, since write-ledger rows never expire and a
   dir that holds them is refused, and a SERIAL series writes no such rows, so its restart counts past the dead cycle's last pass itself — and if the dead cycle ran to p17, then p4…p17 are still on disk,
   the glob chains them onto the new series, and the gate adjudicates the corpse. `git mv` them to
   `planning-artifacts/archive/<series>-cycle-<n>/`. Do not delete them; retro reads them.

4. **VERIFY.** Dispatch **ONE** adversary pass (procedure above, sharded exactly as a review pass is
   when the artifact is two or more files, a document `part map` partitions, or the requirements
   subject — whose verify pass is mapped by `part subject map` under the manifest's base and
   merged with `--subject` — and every shard carrying the declaration below) against the RESOLVED artifact, as the
   **next pass number in the SAME series**, declaring `resolves_divergence: <the record>`. Do not
   open a new series: `--series` spans both, the pass numbers collide, and the gate then fails on
   a cycle that did nothing wrong. That pass is the terminal clean pass Check 24 requires.

**Convergence check after a verify pass.** When the verify pass stamps `EXIT_CONDITION_MET`, run `scripts/ai-dlc/go/ai-dlc gate verdict round converge --series <the series prefix> --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`; the required result is a `PASS` line and exit 0, the same command Check 24 runs at the gate.

## Adversarial repair dispatch (referenced by step files and by the gate)

ONE procedure, TWO callers: a step file that says "repair the findings" after an adversarial
pass, and `gate-validation.md` "Gate Failure" after a check fails. **The lead does not repair the
artifact itself** — it is the most context-saturated agent in the pipeline and repairs from a
compacted summary, not the document. (Rationale + the measurement: notes R35.)

**At a gate failure, some edits are the lead's.** The edits `gate-validation.md` "Gate Failure"
step 1 names as the LEAD's are made by the lead and are not in the set the remediators take.

**Generate the member briefs of a round.** Run `scripts/ai-dlc/go/ai-dlc round brief party`, `round brief adversary`, `round brief repair` or `round brief single` for the member briefs of every round and for the beat-join command with the `--shard-header` flag its kind owns (convergence for a review round, elicitation for an elicitation round, none for a repair round); never hand-write them, and dispatch each member you spawn yourself with the prompt block the command prints for its brief, or as the line printed in place of that block says. A repair round's cross shard never joins the parallel round: put its finding tokens in `<findings dir>/cross.txt`, and after the parallel join prints `PLAN-FILE:`, run `scripts/ai-dlc/go/ai-dlc round brief cross` with the `round brief repair` arguments plus `--plan-file <that path>`. The FIRST run adds each cross.txt token to `<shard dir>/.findings-partition` as a `serial` row with files `-` unless the lead's own route file already names it, so the join deals every cross finding to exactly one `CROSS:` plan item (a `LANE-ITEM` or a `FANIN` line) and CROSS-OPEN sees it; no cross.md is dispatched, so the lane join never sees a cross shard's edit. The SECOND run refuses a cross.txt token with no or two such items and writes `cross.brief`, a note to append to the brief of each lane and the fan-in remediator carrying a `CROSS:` item; run the lane join over the lane parts with the `--artifact`, `--pass` and `--artifact-path` it prints.

When the generator prints `WARNING: .claude/skills/<skill>/SKILL.md is missing`, install that skill and run the generator again before dispatching. A round whose shards report the file missing did not run elicitation: run it again once the skill is installed.

**Dispatch** ONE `remediator` per pass, or one shard per disjoint FILE set when the artifact is
two or more files ("Shard by file" below), or one shard per SECTION when the artifact is one
document that `part map` partitions ("Shard by section" below), or one shard
per subject part when the artifact is the requirements subject ("Shard the requirements
subject's repair" below), and never one per finding. The gate-failure caller at the
requirements gate, and on `carry-over` at the architecture gate, repairs a FAILED check on a subject file the same way, as a subject repair,
under the gate record name (`scripts/ai-dlc/go/ai-dlc drive join -- --subject <N> --artifact gate-<type> --pass <M>`,
"Shard the requirements subject's repair" below).
Agent tool, bound to
`.claude/team-roles/remediator.md` per SKILL.md Rule 19 (both bindings: `model`, and the
standing role-contract Read line only when the dispatch does not select the role's rendered definition). Together the remediators take that pass's WHOLE set: every
finding of the adversarial pass, or every FAILED check of the gate pass.

**A story repaired after its series met is not sharded:** ONE unsharded remediator takes it, as "THE AMENDMENT
PROCEDURE" item 1 says.

**Adversarial repair name.** The adversarial repair record carries no round word: its shard dir is `shards/<artifact>-repair-p<M>/` and its record `<artifact>-repair-p<M>.md`, never `<artifact>-adversarial-repair-p<M>` or `<artifact>-adversarial-p<k>-repair-p<M>`, and the join refuses an artifact ending in `-adversarial`, since arm H of `round converge` reads only the first name.

**Shard by file (Rule 28, "Split dispatch": files axis).** Partition the findings by the files
their `edit:` targets name. A finding touching one file goes to that file's shard, and each
shard edits its files IN PLACE, never a copy. A finding citing more than one file goes to ONE
serial remediator dispatched after the join, which is dispatched as "Every escalated entry
reaches the serial remediator" says, not only for such a finding, and its brief carries
`shard: none (authoring-chain)` (Rule 28 exception 3), and the lead lists every such finding in `.findings-partition` ("Route file") before the shards go out. A single-file artifact is sharded by section
(below). Each shard's brief carries `shard: <i>/<N> <files>` and the parts path
`_bmad-output/planning-artifacts/s<N>/shards/<artifact>-repair-p<M>/<i>.md`. Every `edit:` line
cites the project-relative path in the ledger's spelling (`_bmad-output/planning-artifacts/s<N>/…`)
of each file it edits, and a citation must not wrap onto the next line. Beat-join
every part with
`scripts/ai-dlc/go/ai-dlc round wait --complete --since <round epoch> --dispatch <agentId> <part path>...`
(one `--dispatch` per agent the round joined), which takes a part as delivered only once it ends
in the `seat-complete:` line its remediator's `round mark` wrote. An UNFINISHED part whose body is complete and carries no `seat-complete:` line was written before parts marked: read it, then mark it with `round mark` or re-dispatch its part. Then run the join
`scripts/ai-dlc/go/ai-dlc drive join -- --sprint <N> --artifact <name> --pass <M> --artifact-path _bmad-output/planning-artifacts/s<N> --since <ISO> --until <ISO>`
over the repair window. `--artifact-path` is the sprint slot `s<N>`, not `s<N>/stories`: a
stories repair also edits `epics/epics.md` and other slot siblings, and every file a shard edits
under the slot must be cited on its `edit:` lines. Writes under `s<N>/shards/` are the parts
themselves and are not counted. It reads the harness write ledger and refuses (exit 1, `REFUSED:`,
nothing written) if any file was written by two agents, if a written file is cited by no part,
if a file is cited by two parts, or if any part is unstructured. It also refuses (exit 2, `REFUSED:`, nothing written) at a ledger row it cannot read that may be of this round; where the line says `so whether it was made in this round cannot be told`, do what the line says, then run the join again. Otherwise it writes the one
repair record below. The serial work then runs in LANES and a FAN-IN, as "Every escalated entry
reaches the serial remediator" below says: the lane remediators write PARTS that a second join
joins into their own record, and only the one fan-in remediator APPENDS to a joined record,
opening its entries with its own `- artifact:` / `- artifact_sha_before:` /
`- artifact_sha_after:` triple per file it edits, each before equal to the bytes the joins left. No two
agents ever append to one record. The join never overwrites a record, so it is run before the serial
remediators and never after them.
The shard briefs come from `scripts/ai-dlc/go/ai-dlc round brief repair --axis files`, and
each closes with its remediator's `round mark`.

**Route file.** In every parts mode (files, sections, subject, and a party or elicitation round), the lead writes `<shard dir>/.findings-partition` BEFORE dispatching the round's shards, listing every finding it routes to the serial remediator under the partitions above: a finding citing two or more files or parts, or whose fix lies outside its shard's files. Line 1 is exactly `# findings-partition v1`. Then one line per such finding, `serial<TAB><key><TAB><file>[ <file>]...`, or `serial<TAB><key><TAB>-` when its files are unknown. `<key>` is ONE whitespace-free token: `<shard-file>#<id>` for an adversarial round (`cross.md`, `cross-<g>.md` or `<n>.md`), `<seat-basename>.md#<id>` for a party or elicitation round; a finding carrying several tokens is one line per token. Each `<file>` is a project-relative path the fix touches, spelled as an `edit:` line spells it: the assembled document in document mode, the subject file in subject mode, the story or epic file in files mode. A finding the lead gave to one part's shard gets no line, and the file records the lead's ROUTE, never the review's citations. A gate-failure repair, whose findings carry no parts, never gets the file, and a lane round's shard dir never holds one (the `-serial` join refuses it). The round-one join validates the file before it writes anything and refuses (exit 1, `REFUSED:`, nothing written) a malformed one, which is never dealt from. A file written after the join's plan exists is ignored: brief those findings to the serial remediator by hand.

**Every escalated entry reaches the serial remediator.** A shard whose fix lies partly outside
its files writes two entries with one `source:` token, `repaired` and `escalated`. The join, in
every parts mode, prints one `ESCALATED: <part> <entry>` line per escalated entry, then
`ESCALATED-COUNT: <n>`, then,
only where `.findings-partition` exists, `CROSS-COUNT: <n>`, one per routed line. In every
mode (files, sections, subject), dispatch the serial remediators after the join whenever ESCALATED-COUNT is above 0 (not counting an entry that "An escalated entry on the escalation record is the lead's" below keeps from a remediator), whenever CROSS-COUNT is above 0, whenever WORKLIST-COUNT (printed after FANIN-COUNT: the `HIT` and `MOVED-CITE` items of the join's own worklist run, plus one `WORKLIST UNASSESSED:` item when that run exits non-zero, so a crashed worklist counts at least 1) is above 0, and whenever the lead routed any
finding serial, whether or not the route file exists and whether or not any finding cited two
files or parts. The join partitions that work into LANES of FILES and prints them after
CROSS-COUNT (ESCALATED-COUNT where there is none):
`LANE-EDGES:`, one `LANE: <n> files: <file>... parts: <part>...` per lane with its
`LANE-ITEM: <n> <item>` lines, one `FANIN: <item>` line per item no single lane owns, then
`LANE-COUNT:` and `FANIN-COUNT:`. A routed line is the item `CROSS: <key> files: <files | ->`: it is
`LANE-ITEM: <n> CROSS: ...` when its files resolve to exactly one lane, and otherwise
`FANIN: CROSS: ... (lanes <ls>)`, covering two or more lanes, a file in no lane and `-`; it never
joins lanes. One part's files are one lane, and a `MOVED-CITE` the join's own
`round join-worklist --keep` run finds (sections and subject mode; files mode has no
worklist) joins the two files it links. A `HIT` never joins lanes, and neither does an escalation:
one standing in, or naming files of, two or more lanes, or naming no lane's file, is a `FANIN`
item. In files mode only, an escalation whose every named file is either one lane's or a file no
part edited (on disk under the slot's `stories/` or `epics/`) is that lane's item, or a lane of its own
whose `LANE:` line lists no part. `LANE-EDGES: UNASSESSED` means the worklist did not run clean: every file is one lane, the join still routes the items listed by a run that printed `UNASSESSABLE`, and it adds the one `WORKLIST UNASSESSED:` item WORKLIST-COUNT counts, as `LANE-ITEM: 1 WORKLIST UNASSESSED:` when there is one lane (no fan-in) and otherwise as a `FANIN:` item FANIN-COUNT counts; it is the writer's.
The join also prints `LANE-ARTIFACT: <lane artifact> --pass <M>`, the lane round's name derived
from round one's record name; copy LANE-ARTIFACT, never infer it from `--artifact` or `--subject`
(the subject party round's is `requirements-party-serial --pass 1`, not `requirements-serial`,
which names the subject pass-1 round's lane record).
Beside it the round-one join prints `LANE-ARTIFACT-PATH: <path>`, the lane join's `--artifact-path`
spelled as the write ledger spells it: the slot `<state basename>/planning-artifacts/s<N>` after a
files round, the assembled document after a sections round joined without `--keep-sections`
(project-relative when it lies outside the state dir, `<state basename>/...` when inside it), round
one's `<shard dir>/sections` after a sections round joined with `--keep-sections`, the state basename after a subject round. Copy
LANE-ARTIFACT-PATH, never infer it from the slot, the state dir or the document's location. Below,
`<lane artifact>`, `<M>` and `<path>` are those lines' values.
Dispatch ONE serial remediator per lane, in parallel, for each lane that has a `LANE-ITEM:` line or a
finding the lead routed to it by hand, and none for a lane with neither, each brief carrying its `LANE:` line, its
`LANE-ITEM:` lines and every `ESCALATED:` line verbatim, the text of `cross.brief` when a `LANE-ITEM:` is a `CROSS:` item, and the line `shard: none (authoring-chain)`
(Rule 28 exception 3: it reads the joined record the shards produced; commentary goes after the
closing parenthesis), as a second PARTS-MODE round: lane `<n>`
writes its part `s<N>/shards/<lane artifact>-repair-p<M>/lane-<n>.md` and edits only its lane's
files; the part opens with its own
`- artifact:` / `- artifact_sha_before:` / `- artifact_sha_after:` triple per file it edits, each
before equal to the bytes round one's join left. Beat-join the lanes with `--complete`
and run the same join over them, files mode, `--artifact <lane artifact> --pass <M>
--artifact-path <path>` (`<path>` copied from `LANE-ARTIFACT-PATH:`), so a file two lanes wrote, or one no lane cites, refuses exactly as in round
one; it writes `s<N>/<lane artifact>-repair-p<M>.md` and prints no `LANE:` line. Then dispatch
ONE fan-in serial remediator, briefed with the same `shard: none (authoring-chain)` line, every `FANIN:` line of ROUND ONE's `.join-plan`, every `ESCALATED:` line the
lane join printed and the text of `cross.brief`, which appends to that record as above. A round whose join prints one `LANE:` line and `FANIN-COUNT: 0`,
and whose lane has a `LANE-ITEM:` line or a finding the lead routed to it by hand, is one lane with no fan-in. A round whose join prints no `LANE-ITEM:` line has no lane round and no lane remediator when the lead routed no finding to a lane by hand: where its `FANIN-COUNT` is above 0, or the lead routed a finding serial by hand, ONE serial remediator, briefed with the same `shard: none (authoring-chain)` line, the path of round one's record, every `FANIN:` and `ESCALATED:` line of round one's `.join-plan`, every finding the lead routed serial by hand and the text of `cross.brief`, appends to round one's record. In the output of `round join-sources` the
`ESCALATED:` lines are the lead's to adjudicate, never a re-dispatch of the serial remediator:
that record may be the serial remediator's own, so no `LANE:` or `FANIN:` line. An
escalated entry is closed only by a later `repaired` entry carrying `- closes: <part> <entry>`
copied from its `ESCALATED:` line, never by a shared `source:` token; the join prints each closed
one as `ESCALATED-CLOSED: <part> <entry>`. After the serial remediators finish on a record that
has no party seat files (an adversarial, elicitation or gate repair), the lead runs
`scripts/ai-dlc/go/ai-dlc round join-escalations --sprint <N> <the joined record> [<its -serial-repair record>]`,
round one's record FIRST, because a lane closes round one's escalations in its own record and
closure is read in order; the join refuses a round-one record whose lane record is on disk and
not passed after it. It reads the `closes:` lines with no `party-mode/s<N>/` directory and prints
every escalation still open; each open one is the lead's to adjudicate. A party record takes
`round join-sources` the same way, which does the same. Where round one's `.findings-partition` lies beside its
shard dir (found from the record's name), either call also prints `CROSS-OPEN: <key>` for each routed key no
serial writer's `source:` token carries across the records passed (a shard's own entry never does), then `CROSS-OPEN-COUNT: <n>`; each is
the lead's to adjudicate, as an open escalation is, and is never a refusal. The join also refuses a `repaired` MAJOR or CRITICAL whose claim sets part of the
fix aside as outside the shard or not required without naming a hand-off.

**An escalated entry on the escalation record is the lead's.** When the `edit:` line of an
`escalated` entry names `docs/escalations/pending.md` or `docs/escalations/pending-archive.md`, the
edit to that file is applied by the LEAD from the remediator's record, whichever remediator wrote
it. This authorizes no status: `RESOLVED`, `OVERRIDDEN` and `SUPPRESSED` each need the operator's
quoted words or a released timed decision (`escalations.md`). That entry alone dispatches no serial
remediator when it names no other file, whatever `ESCALATED-COUNT` and `FANIN-COUNT` read. When it
names another file too, that file stays the serial remediator's, who is dispatched for it. When a serial remediator is dispatched for other work, the lead applies the
edit first and says so in the brief, and that remediator closes the entry with a `repaired` entry
carrying the entry's `source:`, its `- closes:` line and `- edit: n/a (applied by the lead)`.
Otherwise the entry stays printed as open by `round join-escalations` or `round join-sources`, which refuse nothing
for it. A MAJOR of a pass that stamped `EXIT_CONDITION_MET` is not closed by the lead's edit alone:
Check 24's arm J3 still wants a `repaired` entry on a linked record, a deferral, or another pass in
the series.

**Hand-routed lanes owe the sweep.** When the lead routes findings by hand to any lane of a plan with two or more lanes and no `FANIN: sweep` line, dispatch the fan-in after the lane join even at `FANIN-COUNT: 0`, and write the sweep into its brief: `grep -rn -F` the text each lane replaced over the assembled files, and repair every hit a lane edit left in another lane.

**Join a hand-routed lane round from the plan's lines.** For a plan with no `LANE-ITEM:` line, `round brief cross` prints no `lane join:` command. When the lead routed a finding to a lane of that plan by hand, run this after every lane remediator has delivered:
`scripts/ai-dlc/go/ai-dlc drive join -- --sprint <N> --artifact <lane artifact> --pass <M> --artifact-path <path> --since <ISO> --until <ISO>`
Copy `<lane artifact>` and `<M>` from the plan's `LANE-ARTIFACT:` line and `<path>` from its `LANE-ARTIFACT-PATH:` line. `--since` is the time of the first lane dispatch, and `--until` is a time after the last lane delivered.

**Every lane and fan-in brief carries the SPEC render rule.** When a remediator in the round may append a `(decision)` to a spec's `.memlog.md`, its brief tells it to re-derive `SPEC.md` and append its Render line before its own `round mark` (a lane) or `round mark --repair` (the fan-in), and carries these two sentences verbatim:
A Render is one whole-file write of `SPEC.md` with the Write tool, by the writer that appends the Render line, made after walking every `(decision)` since the last true Render against the whole file; reading `SPEC.md` is allowed, a Render line whose writer made no Write of `SPEC.md` is a Hand-edit, and a Bash write onto `SPEC.md` (redirect, `cp`, a script) is a Hand-edit.
When a finding, or a `SPEC-RENDER: DEFERRED` line, names a Render line, whether or not a `(decision)` follows it, the remediator it reaches appends `- (event) Correction <pass>: line <n> "<false Render line>" was a Hand-edit` to `.memlog.md` (`<n>` is the memlog's whole-file line number, frontmatter included), walks every `(decision)` since the last true Render, Writes `SPEC.md` whole, and appends `- (event) Render <pass>-render: re-derived from memlog through <last decision>`, a pass label not already in `.memlog.md`.

**Commit each round before the next opens.** One commit per round holds the round's repair record and the artifact it repaired, made after the serial tail's last write to that artifact (a requirements bookkeeping verb, a render, a seal) and before the next round's partition. `part dir` for round M and the join of round M refuse while round M-1's record is uncommitted; commit it and rerun. A series whose pass-1 shard directory carries no `.era` token prints `ROUND-COMMIT: SKIP pre-era <name>` and is not judged; leave that series' commits as they are.

**Commit the pass that closes a series.** Each round's commit also holds the pass directory `part dir` printed, with its `.map`. The pass that closes the series is committed, its pass file and the directory `part dir` printed for it, before the gate that reads it runs.

**Section lanes for a single-document round.** Join with `--keep-sections`: the plan's lanes are section copies (the `LANE-SECTIONS:` line names them). Each lane edits only its `sections/<n>.md`, with section-local lines, never the document. After every lane has delivered, run the lane join with the `--artifact-path` that the plan's `LANE-ARTIFACT-PATH:` line prints, round one's `sections` directory. That join writes the document once from the copies, removes the copies and writes the lanes' record; never reassemble it by hand. Dispatch the fan-in only after that join exits 0. The fan-in edits the document, never a copy: it reads a `sections/<n>.md:<l>` cite in a `FANIN:` line as section `<n>` of the document and finds the place by the text the line quotes. A `--keep-sections` round with no lane round needs no reassembly: round one's join already wrote the document, and its one serial remediator edits the document.

**A section lane defers the derivations that read the document.** Each section lane's brief says: a `derivation:` fence that reads the document names it by its project-relative path, never `sections/<n>.md`, and records the output expected after the lane join reassembles it; a part with such a fence states `- derivations: deferred to the join (section/subject shard)`. The lane join replays the derivations of every lane part, deferred or not, after it reassembles the document.

**When the section-lane join refuses stale fences**, the document is already reassembled, the copies are gone and no record is written. The refusal names every stale part and fence. Send ONE fresh remediator, which corrects each named fence in its part against the document, states `- derivations: replayed <n>` in each part it corrected and closes each of those parts with `round mark`. It leaves every part the refusal does not name as it is, one that still states the deferral included. Then run the same lane join again with the same `--since` and `--until`.

**The SPEC renders where it is decided.** Whoever appends a `(decision)` to the spec's `.memlog.md` re-derives `SPEC.md` and appends its Render line before its own `round mark` or `round mark --repair`: the SPEC part's shard, and any serial, lane, fan-in or single remediator whose block appended one. No render agent is dispatched; a lead that Writes `SPEC.md` whole itself and appends its own Render line has rendered. A subject-mode join prints `SPEC-RENDER: DEFERRED` when the SPEC part marked without rendering, and still writes its record, so it is never run again and "After a join refusal" item 1b ("Re-run one part with `--rerun`") does not apply: re-dispatch the SPEC part, with its generated brief, as a NEW agent, to re-derive `SPEC.md` whole from `.memlog.md` and append its Render line before the serial remediator is dispatched. `round join-sources` and `round join-escalations` over the finished records refuse a stale SPEC. A `SPEC-RENDER: DEFERRED` that names "uncorrected Render line(s)" goes to the `round brief single` Correction path, never to a re-dispatch of the SPEC part.
A Render is one whole-file write of `SPEC.md` with the Write tool, by the writer that appends the Render line, made after walking every `(decision)` since the last true Render against the whole file; reading `SPEC.md` is allowed, a Render line whose writer made no Write of `SPEC.md` is a Hand-edit, and a Bash write onto `SPEC.md` (redirect, `cp`, a script) is a Hand-edit.
When a finding, or a `SPEC-RENDER: DEFERRED` line, names a Render line, whether or not a `(decision)` follows it, the remediator it reaches appends `- (event) Correction <pass>: line <n> "<false Render line>" was a Hand-edit` to `.memlog.md` (`<n>` is the memlog's whole-file line number, frontmatter included), walks every `(decision)` since the last true Render, Writes `SPEC.md` whole, and appends `- (event) Render <pass>-render: re-derived from memlog through <last decision>`, a pass label not already in `.memlog.md`.
With no repair round open, the lead briefs that remediator as one `round brief single` with its own `--artifact` (as `requirements-render`), naming the `SPEC.md` among its subjects: no new round and no new dispatch kind. After it marks and before the next commit that takes the memlog, the lead runs `scripts/ai-dlc/go/ai-dlc round join-escalations --sprint <N> <its record>`; a refusal re-dispatches it once, as a NEW agent under its own `--artifact` (as `requirements-render-2`, never one ending in `-serial`), briefed with the refusal's text, after which the lead re-runs `round join-escalations` on the refused record and on the new one, and both must exit 0; a second refusal is a HARD_BLOCK naming the memlog line the refusal names.

**Close the serial tail with the requirements bookkeeping verbs.** The lead runs `scripts/ai-dlc/go/ai-dlc requirements precheck <N>` there, then `requirements rederive`, `requirements mirror-lr` and `requirements seal` for the `PRECHECK FENCE` and `PRECHECK MIRROR` lines it names, until none is left. The other lines go where `requirements.md` ("Bookkeeping is a command") routes them: a `PRECHECK QUOTE` line on the slot or its PRD mirror to the lead, every other line to one remediator; `requirements precheck` runs again after that remediator until it prints `PRECHECK clean`.

**One writer decides and writes.** Each lane remediator owns and decides every `LANE-ITEM:` item
of its lane, and the fan-in remediator, which runs after every lane has joined, owns and decides every
`FANIN:` item, a `CROSS:` item among them. Each is the one writer of its files and applies its own
decisions as `remediator.md` says: it owns every serial-routed finding, so any routed finding with no
item is the writer's to decide as well. Run the lane join only after every lane remediator has
delivered, with `--since` taken from the FIRST lane dispatch, so its window arms see every lane's write.

**Dispatch from the plan file.** A parts-mode join prints `PLAN-FILE: <shard dir>/.join-plan` last (`drive join` prints the round's digest after it), a byte copy of every line it printed from `JOINED:` on. Read the `ESCALATED:`, `LANE-ARTIFACT:`, `LANE-ARTIFACT-PATH:`, `LANE:`, `LANE-ITEM:` and `FANIN:` lines the lane and fan-in briefs above carry from that file, never from a cut of the join's stdout (`| tail`, `| head`, `| grep`). A join run again over its record refuses and names that file: dispatch from the file, never re-run the join.

After a join refusal naming a file `which no dispatched agent wrote`, or a file `written by more
than one agent in the window`, or a part whose entry `sets part of the fix aside` and names no
hand-off:

1. Re-dispatch that shard, writing through Edit, Write or MultiEdit, and re-run the join. The
   join lists every reason it refused; clear each one. A refusal whose remedy names a write before
   `--since` is cured by correcting the part record (an entry whose fix was already in place takes
   `edit: n/a`) and re-running the join with the same `--since` and a new `--until`, never by
   `--rerun`, which refuses a part citing no file written in the window; one naming a write after
   `--until` is cured by a new `--until`.

1b. **Re-run one part with `--rerun`.** When the refusal is confined to one part's files, re-run
   that part alone and run the join again.
   Keep the refused join's `--since <ISO>`, take a NEW `--until <ISO>` after the re-run part reports, and add `--rerun <part>.md@<S_P>`;
   S_P falls inside that window. This holds in files, `--document` and `--subject` modes alike.
   The re-run is a NEW dispatch with a new agent id, never a continuation of the refused part's agent: the join
   refuses a re-run writer that is one of the writers it supersedes, or that wrote any other part's
   file or record in the window. The re-run writer rewrites the part's own record
   `<repair-dir>/<part>.md` after S_P, and the join refuses that record written after S_P by anyone else, or not at all by the re-run writer.
   When the cure is a record change only (the set-aside refusal above is one), the brief tells the re-run to rewrite
   the record and nothing else, and never to make an edit no finding asked for. The join reads that re-run as
   RECORD-ONLY: no cited file written after S_P, so the earlier writes on them stand, and the record's one writer after
   S_P is the re-run writer. It refuses a record-only re-run whose record has more than one writer after S_P, or whose
   writer also wrote the part's files before S_P.
   Its brief requires the re-run remediator to account for the whole section diff against the split slice
   (in files mode, against the bytes the pass reviewed), not only its own edits, because the earlier
   writer's bytes stay in the file and the re-run part's account is all that covers them.
   The lead picks S_P by reading `date -u +%Y-%m-%dT%H:%M:%SZ` after the refused part's writer has stopped and immediately before sending the re-dispatch,
   so every earlier write on that part's files falls before S_P and the re-run's first write falls at
   or after it. A refusal naming a superseded writer that also wrote outside the part's files, or
   wrote at or after S_P, is a finding to adjudicate, never a timestamp to move.

2. Only if the operator approves in this session, by answer or by a timed decision released with
   `--release DECLARE hand-assembled <the part>`: hand-assemble the record, with a disclosure
   header naming every unledgered file and the refusal's lines.

**Shard by section (Rule 28, "Split dispatch": sections axis).** When the artifact is one
document, run `scripts/ai-dlc/go/ai-dlc part map <artifact path>`. A `SERIAL:`
line keeps ONE remediator with `shard: none (serial-document)` (Rule 28 exception 4), editing the
document in place. Otherwise, in this order:

1. **Split.** `scripts/ai-dlc/go/ai-dlc part split <artifact path>
   _bmad-output/planning-artifacts/s<N>/shards/<artifact>-repair-p<M>/ --expect-sha <artifact_sha>`,
   where `<artifact_sha>` is the `artifact_sha` of the pass being repaired. It writes
   `<that dir>/sections/<ordinal>.md` and `<that dir>/sections/.manifest`, and it refuses when the
   document is not the bytes that pass reviewed or when `sections/` already exists.
2. **Parts.** Partition the findings by their `sections:` line. A finding citing one section goes
   to that section's shard; a finding citing two or more goes to ONE serial remediator after
   assembly (step 4), which is dispatched as "Every escalated entry reaches the serial
   remediator" says, not only for such a finding, and whose brief carries
   `shard: none (authoring-chain)`; the lead lists every such finding in `.findings-partition` ("Route file") before the shards go out. Each shard's brief carries `shard: <ordinal>/<K> <heading>`, the full path of
   its section file, that part's first-line offset from the map (a finding's document line `L` is
   line `L - first + 1` of the section file), and the part path `<that dir>/<ordinal>.md`. A shard
   edits ONLY its section file, never the document, and every `edit:` line cites that section
   file by its full path. A `derivation:` fence in the part names the DOCUMENT by its
   project-relative path, never the section file, because assembly removes the section file
   before the derivations validator re-runs the fence.
   The shard briefs come from `scripts/ai-dlc/go/ai-dlc round brief repair --axis sections`,
   and each closes with its remediator's `round mark`.
3. **Join and assemble.** Beat-join every part with
   `scripts/ai-dlc/go/ai-dlc round wait --complete --since <round epoch> --dispatch <agentId> <part path>...`
   (one `--dispatch` per agent the round joined), which takes a part as delivered only once it
   ends in the `seat-complete:` line its remediator's `round mark` wrote. An UNFINISHED part whose body is complete and carries no `seat-complete:` line was written before parts marked: read it, then mark it with `round mark` or re-dispatch its part. Then run
   `scripts/ai-dlc/go/ai-dlc drive join -- --document <artifact path> <that dir> --since <ISO> --until <ISO>`.
   When one section's remediator was re-run, add `--rerun <part>.md@<S_P>` as "After a join
   refusal" item 1b says.
   `--artifact-path` is refused in document mode: the section files under `<that dir>/sections/`
   are the file set, so a section written by two agents, an
   uncited section or a section cited by two parts refuses exactly as a file does. The join then
   assembles the document from its sections, and refuses when the document moved since
   the split, a section is missing or a foreign file is present; on any refusal the join exits 1
   and writes neither the document nor the record. Otherwise the document is written atomically
   from the sections, the manifest records the assembled sha, and
   the join writes the one repair record. The section copies are removed at this join, or, after a
   join with `--keep-sections`, at the lane join; with no lane round they stay, and nothing reads them.
4. **Cross-section.** The serial cross-section remediator then edits the ASSEMBLED document in
   place and APPENDS its entries to the joined record, opening them with its own `- artifact:` /
   `- artifact_sha_before:` / `- artifact_sha_after:` triple, its before equal to the join's after.
   Before that dispatch the lead runs `scripts/ai-dlc/go/ai-dlc round join-worklist <that dir>`
   once, as the subject-axis step 4 below describes, and briefs the remediator with its output.

**Shard the requirements subject's repair (Rule 28, "Split dispatch": subject axis).** When the
artifact is the requirements subject (`steps/requirements.md` section 5), the repair is sharded
by the subject map, with the base read from the subject manifest. A subject that maps to one
part keeps ONE remediator with `shard: none (serial-document)` (Rule 28 exception 4). Otherwise,
in this order:

1. **Split.** `scripts/ai-dlc/go/ai-dlc part subject split <N>
   _bmad-output/planning-artifacts/s<N>/shards/requirements-repair-p<M>/ --base <base sha>
   --expect-sha "<stem>=<sha> ..."`, naming every subject stem once with the sha the pass being
   repaired reviewed (or `--expect-sha @<file>` holding that list). Write the separator as `@`;
   `=` is accepted when read. It delegates per file and
   writes one section file per part of a file mapped into sections, under
   `<that dir>/<stem>/sections/`; it
   refuses when any subject file is not the bytes that pass reviewed. A WHOLE-FILE part — the
   SPEC always, and any file whose scoped map is SERIAL — is not split: it has no section copy,
   its one shard edits the file itself, and its expected bytes are that stem's sha.
2. **Parts.** Partition the findings by their `sections:` line. A finding citing one part goes
   to that part's shard; a finding citing two or more goes to ONE serial remediator after
   assembly, which is dispatched as "Every escalated entry reaches the serial remediator"
   says, not only for such a finding, and whose brief carries `shard: none (authoring-chain)`;
   the lead lists every such finding in `.findings-partition` ("Route file") before the shards go out.
   A section part's shard edits ONLY its section file, as "Shard by section" step 2
   describes. A whole-file part's shard edits its file in place. The SPEC part's shard never
   edits `SPEC.md` by hand: it appends a `(decision)` entry to the spec's `.memlog.md` and
   re-derives `SPEC.md` WHOLE from `.memlog.md` under the instructions Read from
   `.claude/skills/bmad-spec/SKILL.md` (the amendment procedure's item 2 path, "Divergence
   resolution dispatch"). It then appends one
   `- (event) Render <pass>: re-derived from memlog through <last decision>` line to `.memlog.md`;
   a change applied with Edit is recorded as `- (event) Hand-edit <pass>`, never as Render.
   A Render is one whole-file write of `SPEC.md` with the Write tool, by the writer that appends the Render line, made after walking every `(decision)` since the last true Render against the whole file; reading `SPEC.md` is allowed, a Render line whose writer made no Write of `SPEC.md` is a Hand-edit, and a Bash write onto `SPEC.md` (redirect, `cp`, a script) is a Hand-edit.
   When a finding, or a `SPEC-RENDER: DEFERRED` line, names a Render line, whether or not a `(decision)` follows it, the remediator it reaches appends `- (event) Correction <pass>: line <n> "<false Render line>" was a Hand-edit` to `.memlog.md` (`<n>` is the memlog's whole-file line number, frontmatter included), walks every `(decision)` since the last true Render, Writes `SPEC.md` whole, and appends `- (event) Render <pass>-render: re-derived from memlog through <last decision>`, a pass label not already in `.memlog.md`. A
   `(decision)` entry after the last such Render line is a stale SPEC, and the subject join prints `SPEC-RENDER: DEFERRED` for it. Its `edit:` lines cite
   both files by their project-relative paths under `_bmad-output/specs/s<N>/<slug>/`.
   The part briefs come from `scripts/ai-dlc/go/ai-dlc round brief repair --axis subject`,
   and each closes with its remediator's `round mark`.
3. **Join and assemble.** Beat-join every part with
   `scripts/ai-dlc/go/ai-dlc round wait --complete --since <round epoch> --dispatch <agentId> <part path>...`
   (one `--dispatch` per agent the round joined), which takes a part as delivered only once it
   ends in the `seat-complete:` line its remediator's `round mark` wrote. An UNFINISHED part whose body is complete and carries no `seat-complete:` line was written before parts marked: read it, then mark it with `round mark` or re-dispatch its part. Then run
   `scripts/ai-dlc/go/ai-dlc drive join -- --subject <N> --base <base sha> --pass <M> <that dir> --since <ISO> --until <ISO>`.
   When one part's remediator was re-run, add `--rerun <part>.md@<S_P>` as "After a join
   refusal" item 1b says.
   The file set is the four subject files, the spec's `.memlog.md`, and the section copies; a
   file written by two agents, an uncited file or one cited by two parts refuses, and a write to
   subject text outside the in-scope parts refuses. It then reassembles each file that was split,
   and refuses when such a file moved since the
   split (a whole-file part is not reassembled), and
   writes the one record `_bmad-output/planning-artifacts/s<N>/requirements-repair-p<M>.md`,
   whose `artifact:` is the subject manifest and whose sha lines are per-stem `<stem>=<sha>`
   lists. The join writes `@`; `=` is accepted when read.
4. **Cross-part and out-of-scope.** The serial remediator then edits the ASSEMBLED files in
   place and APPENDS its entries to the joined record, opening them with its own `- artifact:`
   (the subject manifest) and per-stem `- artifact_sha_before:` / `- artifact_sha_after:` lists,
   every stem on both sides, each before equal to the join's after (the SPEC stem's too, even when a re-dispatched SPEC part re-rendered after a DEFERRED join; its after is the disk sha after its own work, so its entry spans that render). It owns every finding citing two or more
   parts AND every finding whose fix lies in PRD text outside the in-scope parts — a part shard
   never edits text outside its section file, so such a finding has no other owner.
   After the join and before that dispatch, the lead runs
   `scripts/ai-dlc/go/ai-dlc round join-worklist <that dir> --record <the joined record>` ONCE
   and puts its output in the serial remediator's brief. The join's own worklist run (the lane
   edges) passes `--keep`, so this run is the lead's one consuming run, not a second one. It lists the text each shard replaced
   with every place that text still stands (`HIT`), and every cite into a repaired file whose
   line moved (`MOVED-CITE`); the remediator adjudicates those lines rather than deriving them.
   The run consumes the pre-repair copies it reads, so a later run prints `UNASSESSABLE` and exits 1
   unless the run before it passed `--keep`. A files-mode repair has no split directory, so
   a run there prints `UNASSESSABLE` too.

The party and elicitation repairs run this same procedure, under the shard dirs and record
names "Validation cycle" items 1 and 2 give them. For the requirements subject they take
`--pass party` and `--pass elicitation`. On the files and sections axes they take
`--artifact <artifact>-party --pass 1` and `--artifact <artifact>-elicitation --pass 1`: outside
the subject the join reads `--pass` only as a pass number, and refuses `--pass elicitation`
there. The requirements gate's FAILURE repair, and on `carry-over` the architecture gate's repair of a
requirements subject file, runs it with `--artifact gate-<type> --pass <M>`
(`<type>` the gate type, `<M>` numeric, one `gate-planning-repair-p<M>` numbering across the sprint's
planning gates, never renamed by hand), splitting into
`s<N>/shards/gate-<type>-repair-p<M>/` and joining into `s<N>/gate-<type>-repair-p<M>.md`, the
name the non-subject gate caller writes; `--pass party`, `--pass elicitation` and `--artifact`
are never combined. The subject's `requirements-party-repair.md` and
`requirements-elicitation-repair.md` sit outside `*-repair-p<M>.md`. The files- and
sections-axis records (`<artifact>-party-repair-p1.md`, `<artifact>-elicitation-repair-p1.md`)
and the gate record sit inside that glob; arm H of `round converge` reads a
record whose name does not carry the series' stem as another repair's (a party or elicitation
round, or a gate repair), so none of them stands in for an adversarial pass's repair record.

It writes the repaired artifact in place plus a **repair record** (`<M>` = the pass repaired) at
`_bmad-output/planning-artifacts/s<N>/<artifact>-repair-p<M>.md` when the caller is an
adversarial pass, or at
`_bmad-output/planning-artifacts/s<N>/gate-<type>-repair-p<M>.md` when the caller is a gate
failure. Both open with `- artifact:`, `- artifact_sha_before:` and `- artifact_sha_after:` —
the repaired file and its whole-file sha256 on each side, as `team-roles/remediator.md` teaches.
A serial remediator appending to a joined record opens its entries with its own such triple,
its before equal to the join's after.
Per finding — or per failed check — the disposition, the edit site, and the command
that derives every factual claim the repair asserts, with its output. The next adversarial pass
verifies against that record; so does the gate's re-run of the failed checks.

**At a gate failure, give the remediator its own agent id.** When the caller is a gate failure, the id goes to ONE remediator, never to a shard, and that brief names the live `gate_nonce`, the remediator's own id, and the pass's FAILed check ids for its `repaired_checks:`. The id is one token of at least 8 characters, carrying a digit, made of letters, digits and `_@.:-` only, its first character a letter or digit: the teammate name you dispatch it under, or, when no name is known at dispatch, the agentId the spawn result returns, sent to it after the spawn. Unsharded, it is the remediator, and it writes the id into the gate's record `s<N>/gate-<type>-repair-p<M>.md`, the only remediator record the gate reads. The guard reads that record and a second home, `_bmad-output/gate-adjudication/<nonce>.repair.md`, lifting on either only when it carries the live nonce; the gate never reads the second home, so writing it never discharges the gate's record. Sharded, the join's record carries no agent id, and the one is a serial-round remediator: the fan-in remediator when one is dispatched, otherwise the one serial remediator of a round with no lane round, otherwise the lowest-numbered lane remediator dispatched; in the sharded case only it writes `gate-adjudication/<nonce>.repair.md`, carrying its own id. When none of ESCALATED-COUNT (not counting an entry "An escalated entry on the escalation record is the lead's" keeps from a remediator), CROSS-COUNT and WORKLIST-COUNT is above 0 and the lead routed no finding serial, no serial remediator runs and the guard has no record to lift on: the deny stands until a re-run of the failed check per `gate-validation.md` "Gate Failure" writes a newest pass bound to a dispatch that records no FAIL, every FAIL is covered by an in-force SUPPRESSED entry or a verified waiver, or an operator authorization lifts it. The remediator writes its id as `remediator_agent_id:`, and the gate-remediation guard lifts on that record when this session's transcript carries the id, refuses when the transcript is readable and does not carry it, and lifts unverified, logged, when no transcript is readable at all; a record with no id lifts nothing. The record's fields and their line grammar are `team-roles/remediator.md`'s paragraph **A gate repair record carries the live gate nonce**.

**Repair record name, again.** The adversarial repair record is `<artifact>-repair-p<M>.md` with no round word, never `<artifact>-adversarial-repair-p<M>.md` or `<artifact>-adversarial-p<k>-repair-p<M>.md`, whether a join or a serial remediator writes it; the join refuses the first of those wrong shapes.

**Join** with the bounded-join beat (above): `scripts/ai-dlc/go/ai-dlc round wait --complete-repair
--dispatch <agentId> <repair_record_path>`. The serial remediator and the
unsharded `shard: none (serial-document)` remediator both end their record with
`<lead engine>/go/ai-dlc round mark --repair <record> <pass>`, which appends `repair-complete: serial
<pass> sha=<hex>`, the line only `--complete-repair` waits for. A remediator dispatched worktree-isolated carries `<lead engine>`, the LEAD checkout's `scripts/ai-dlc` path, in its brief and runs `round mark --repair` from it, never from its worktree. In a worktree `scripts/ai-dlc` is that worktree's engine, not the lead's: a remediator in a worktree whose brief gives no `<lead engine>` path stops and tells the lead to add the `<lead engine>:` line and nothing else. In the primary tree `scripts/ai-dlc` is the lead's engine. A part remediator closes its part
with `round mark` instead, and each axis's join step above beat-joins those parts with `--complete`
before the shard join runs; the joined record the shard join writes is written by that join,
synchronously, and needs no beat until the serial remediator appends to it. A serial
remediator whose block appended a `(decision)` entry to a spec's `.memlog.md` re-renders
`SPEC.md` and appends its `- (event) Render <pass>: re-derived from memlog through <last decision>`
line before its `round mark --repair`, so the render lies inside the dispatch this beat joins; the lead
dispatches no separate render agent. The brief of a remediator that writes or appends to a top-level repair record, `s<N>/<name>-repair-p<M>.md` (the fan-in, the one serial remediator of a round with no lane round, or an unsharded remediator), names `round mark --repair`, never `round mark`; the brief of a lane remediator, or of any other remediator that writes a part under `s<N>/shards/`, names `round mark`, never `round mark --repair`.

**A serial render is a whole-file write with the Write tool.** A serial or unsharded remediator's Render follows the same definition:
A Render is one whole-file write of `SPEC.md` with the Write tool, by the writer that appends the Render line, made after walking every `(decision)` since the last true Render against the whole file; reading `SPEC.md` is allowed, a Render line whose writer made no Write of `SPEC.md` is a Hand-edit, and a Bash write onto `SPEC.md` (redirect, `cp`, a script) is a Hand-edit.
When a finding, or a `SPEC-RENDER: DEFERRED` line, names a Render line, whether or not a `(decision)` follows it, the remediator it reaches appends `- (event) Correction <pass>: line <n> "<false Render line>" was a Hand-edit` to `.memlog.md` (`<n>` is the memlog's whole-file line number, frontmatter included), walks every `(decision)` since the last true Render, Writes `SPEC.md` whole, and appends `- (event) Render <pass>-render: re-derived from memlog through <last decision>`, a pass label not already in `.memlog.md`.
Its Correction, its Write and its Render line all come before its `round mark --repair`.

`DISPATCH FINISHED agent-<id>` (under `--complete-repair --dispatch`) means the dispatched agent completed and the record
has no `repair-complete: serial ` line: read the record, then resume THAT agent by id with its `round mark --repair <record> <pass>`
line; if the lead or another writer is sealing the record, beat again. The first beat that sees the agent FINISHED ends
early and is refunded, and says so with its "This beat ended early on that report" line; later beats and `round wait-status` still
print the block.
The `--complete` WARN "the brief of agent-<id> closes <T>, a serial repair record, with a seat's mark"
means a serial repair record was briefed with `round mark`: join it with `--complete-repair --dispatch`, and brief a serial or
unsharded remediator with `round mark --repair`, never `round mark`.

**A completed record is never reopened by `SendMessage`.** Once a remediator's record carries its
`repair-complete:` line, that remediator is finished, and it may not edit the record again
(`remediator.md`). When the join, a refusal or a later check needs more repair on that record,
`TaskStop` the resident remediator and send ONE fresh `Agent` dispatch, whose brief names the open
work and which appends a new block that opens with its own triple and ends in its own
`repair-complete: serial <pass> sha=<hex>` line, written by `round mark --repair`. Join that dispatch with its own `--dispatch <agentId>`.
Never resume the finished remediator with `SendMessage`, even to deliver a refusal: it can either
leave the work undone or finish it by editing past its own completion line.

SKILL.md Rule 32 touchpoint V1 applies once the repair record is joined, before the next pass.
Once the join is accepted, commit the repaired subject files (`git add` and `git commit`) before
the next pass dispatches, so a later stop cannot blur joined edits with in-flight ones.

**What the V1 consult weighs.** The V1 consult weighs the repaired subject and its repair record. A V1 remark on
prose outside a resolution record's `ADVERSARIAL_RESOLUTION v1` block is not fixed before the next pass: the
verification pass holds the record to its claim. A wrong field value inside that block is always corrected.

**Then re-run the derivations, BEFORE dispatching the next pass:**

```
scripts/ai-dlc/go/ai-dlc derivation check <the joined repair record>
scripts/ai-dlc/go/ai-dlc derivation check <assembled document path>
scripts/ai-dlc/go/ai-dlc architecture fanout <base-ref>
```

Every re-run names a FILE and never the slot directory. Run
`scripts/ai-dlc/go/ai-dlc derivation check <the joined repair record>` on the joined record itself,
then on the assembled document (for the requirements subject, each of the manifest's four files:
`prd.md`, `product-brief.md`, `architecture-impact.md` and `SPEC.md`), and on the spec's
`.memlog.md`; a repair that edited another record names that record as a file target too. A
directory target skips the frozen shard and seat records no remediator may edit, so it cannot
reach the cites a repair moved.

The second line applies to a section-sharded repair and names the ASSEMBLED document: a fenced
command that reads its own file measured a section copy while the shard ran, so only the
assembled bytes answer, and a line-number self-reference is falsified by any edit above it.
Run it after the join and after the serial cross-section remediator.

**Moved cites are the serial remediator's, after the join.** A `<file>:<n>` cite into a region a
shard's edit shifted cannot be checked inside that shard: a section shard sees only its copy.
A serial remediator, dispatched when ESCALATED-COUNT (less the entries "An escalated entry on the escalation record is the lead's" keeps from a remediator), CROSS-COUNT or WORKLIST-COUNT is above 0 or the lead routed a finding serial, re-reads every cite into each edited file AFTER the join or assembly,
before these validators run, and repairs any that moved as its own entry. After a section or subject join the lead's `round join-worklist`
output (the subject-axis step 4 above) is the starting list for the cites.

Owed derivations are refused at gate-validation.md Check 37, not here.

Exit 1 from `derivation check` on one of those file targets is a repair that falsified a
derivation — most often not its own, but one
elsewhere in the artifact set that was counting the thing this repair moved. Send it back to
the remediator now. Exit 2 is NOT a finding: an `UNRUN:` or `REFUSED:` line names a
derivation the checker could not run or compare, and nothing in the artifact is wrong. Re-run
the check; never send an exit 2 to the remediator. Exit 1 costs an exit code here and a full review-and-repair round trip if it
reaches the adversary instead: measured across four sprints of this pipeline, **78% of the
MAJOR findings raised at pass 2 and later were introduced by a prior repair**, and the single
largest sub-shape is a derivation that was correct when written, was never re-run after a
later edit, and was rediscovered one pass downstream by an agent running the same
command the artifact already carried.

Run the same command after the AUTHORING step too, before the cycle's first pass — the same
staleness reaches pass 1 from the step that wrote the artifact.

`architecture fanout` finds the dependents no derivation fence covers: it prints an
**advisory worklist** of every `` `path:N` `` citation in the mutable current-sprint corpus
whose target this repair line-shifted. `<base-ref>` is the sha this pass's repair started from;
pass it alone and the diff runs against the WORKING TREE, which is where an uncommitted repair
is. Hand the worklist to the remediator with the next pass's set. It is not a gate verdict and
no exit code of it adjudicates a gate.

Its exit codes say whether it could LOOK, never what it found. **0** means the scope resolved
and the worklist is meaningful even when empty. **2** with a `SCOPING FAILURE:` line means it never established one, so it
resolved to the wrong tree and the empty worklist beneath it states nothing about your
artifacts; **2** without that line means usage, an unresolvable ref, or not a git repository, and judges nothing
either. On a `SCOPING FAILURE:`, fix the scope and re-run: do not send it to the remediator, and do not read it as
a clean corpus.

**The lead keeps** dispatch, the join, and the **Rule 11/13 scope calls** the remediator
escalates (cut-versus-fix, `LOCKED_REQUIREMENTS`, anything changing what the sprint delivers).
Those are decisions, not edits.

## Auto-handoff evaluation (referenced by step files)

Step files invoke this helper at each safe seam defined in SKILL.md
Handoff Protocol "Auto-handoff (configurable via `auto_handoff_mode`)".
When a step file says "run auto-handoff
evaluation at Seam <X>", execute this procedure. The outcome is
either CONTINUE (no-op — the step resumes normally) or FIRE (the
lead executes the Rule 2(a) handoff and the session ENDS). This
helper MUST NOT be invoked from inside the `gate-validation.md`
Check 1–15 sequence; it is only called from step files at the defined seams.

Every defined safe seam is a clean step/sub-step boundary. Auto-handoff
MUST fire only at such a boundary; it MUST NOT fire mid-sub-step.
Auto-handoff is NOT a fifth Rule 3 pause point — it is a
session-terminating action that executes the path (a) procedure
(`steps/handoff.md`) unchanged.

**Inputs:** the seam name (`Seam A` through `Seam E`; `Seam E` is the
retro-entry seam at `retro.md` Step 1 pre-flight, before party mode) and
a short human-readable
label for the distinguishing
output line (e.g., `deploy-validate Step 0 pre-flight`,
`implementation story transition`,
`architecture adversarial pass 2`).

**Evaluate preconditions in this order. The first failing
precondition returns CONTINUE immediately — no fire, no side
effects, the step resumes.**

1. **Mode gate.** Read `AI_DLC_AUTO_HANDOFF_MODE` from
   `.claude/settings.json` "env"; unset means `off`. If `off`, return
   CONTINUE. If `deploy-only` and the seam is not `Seam A`, return
   CONTINUE. If `safe-seam`, all defined seams (`Seam A` through
   `Seam E`) are permitted.

   **Then the exclusion gate.** Read `AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED`
   — a comma-separated list of seam letters, unset meaning none. If this
   seam's letter is in it, return CONTINUE regardless of mode. A project
   that has ruled a particular seam unsafe declares it here rather than
   shadowing this procedure, because a shadow freezes the whole span and
   an exclusion is the only part it actually disagrees with.

   Proceed to precondition 2.

2. **Trigger basis (mode-dependent).** Exactly ONE of 2a / 2b applies:
   the one naming your `auto_handoff_mode`. Read that sub-item and stop.
   The other mode's rule does not apply to you. Applying the other
   mode's condition returns CONTINUE at every seam, which disables
   auto-handoff while the mode still reports itself on — indistinguishable
   from a mode whose seam was never reached.

   **2a. Under `safe-seam`** — the seam itself is the trigger. Only the
   token *magnitude* is advisory: how many tokens are in play does not
   gate the fire. The seam being reached IS the firing condition, so
   **skip the red check entirely** and proceed to precondition 3. There
   is no measured-red requirement in this mode; 2b does not apply.
   "Advisory magnitude" does NOT mean the handoff is optional — once a
   defined seam is reached and preconditions 3–7 pass, the fire is
   mandatory, not a judgment call about whether the context feels large
   enough.

   **2b. Under `deploy-only`** — require **measured red**: read
   `last_level` from `_bmad-output/.context-sensor-state` (authoritative
   and current every turn; fall back to `context_reminders_sent` in the
   snapshot Context Reminders block if the sidecar is absent). If it is
   not `red`, return CONTINUE. The sensor sets `red` only from a real
   measurement of resident context — Claude Code's own figure, read off
   the transcript — so this precondition is equivalent to "red threshold
   measured, not estimated". There is no estimate path: the sensor is
   silent when it cannot measure.

3. **Snapshot is current.** Read the most recent Recent Activity
   entry. If it does not reflect either (a) the gate passage that
   most recently ran Check 15, or (b) the sub-step snapshot update
   preceding this seam, run the sub-step snapshot update now and
   re-read. If the update fails or Recent Activity still does not
   reflect the preceding sub-step, return CONTINUE — firing
   auto-handoff on a stale snapshot would produce a broken resume
   contract.

4. **No gate validation currently executing.** This precondition is
   satisfied by-construction: step files MUST NOT invoke this
   helper from inside the Check 1–15 sequence. If the caller is
   inside Check 1–15, return CONTINUE — treat as a caller bug.

5. **No deployment currently executing.** This precondition is
   satisfied by-construction: Seam A runs at `deploy-validate.md`
   Step 0, before Step 1. No other seam runs during
   `deploy-validate.md` Steps 1–5. If the caller is between Step 1
   and Step 5, return CONTINUE.

6. **No teammate awaiting lead orchestration response.** Check the
   task list for in-progress tasks that are blocked on a lead
   mediation or response. Inspect recent teammate messages
   awaiting the lead. If any teammate is awaiting a response,
   return CONTINUE — firing handoff while a teammate is blocked
   would strand the teammate.

7. **Not at any Rule 3 pause point.** Verify the lead is not
   currently in ambiguity resolution, the Production Validation
   Checkpoint, sprint-scope
   confirmation, or the post-compact verification turn. If any
   pause point is active, return CONTINUE.

**These seven preconditions are EXHAUSTIVE — there is no eighth.**
User activity, user presence, the recency of a user message, or the
absence of an explicit stop request is NOT a precondition and MUST NOT
be treated as permission to return CONTINUE. Specifically, "the user
has been active this session but did not share `/context`, so I may
continue unless they intervene" is a PROHIBITED rationalization: it
invents a precondition that does not exist and inverts the contract
(the fire is the default at a passed seam, not something the user must
opt into). The token magnitude being advisory (precondition 2) governs
only *how large* the context is — it never converts the fire itself
into a discretionary call. If all seven preconditions pass, the outcome
is FIRE; the lead does not get to weigh whether a handoff "feels"
warranted. This applies identically under `safe-seam` and `deploy-only`
(under `deploy-only`, precondition 2's Mode-1 red requirement is itself
one of the seven — once it and the rest pass, the same
no-rationalization rule holds).

If all seven preconditions pass, FIRE auto-handoff. This is the
Rule 2(a) handoff procedure (canonical base in `steps/handoff.md`),
repeated here as the auto-handoff variant — the distinguishing output
line in step 4 identifies this handoff as automated, and steps 3/5
carry the no-human-present additions:

1. **Stop all in-flight teammates first.** Before calling `TaskStop`, run
   ONE bounded-join beat ("Bounded-join beat" above) over every
   **In-Flight Teammates** row whose `status` is `in-flight` and that names
   a deliverable path: one call per kind of deliverable, each
   `run_in_background: true` — `scripts/ai-dlc/go/ai-dlc round wait <path>
   [<path> ...]` for a plain deliverable,
   `scripts/ai-dlc/go/ai-dlc round wait --complete <path> [<path> ...]` for seat, shard, cross and repair-part files, epic part files and
   for a teammate's markdown result file whose dispatch's spawn-ledger row carries
   `"mark":"rendered"` (the scope "Bounded-join beat" states), and
   `scripts/ai-dlc/go/ai-dlc round wait --complete-repair <record>` for a
   serial-remediator row. The flag is per call and a call mixing the two flags
   is refused (exit 2), so a mixed set is up to three calls and a set of one
   kind is one. End this turn on the armed beats and resume this step when
   every one has returned. A row
   whose deliverable is DELIVERED in that beat is joined normally — apply
   the sub-step snapshot update's handling (`status: delivered-reachable`,
   or delete the row outright), never `stopped`. Only rows still absent
   after the beat get `TaskStop`. `steps/handoff.md` step 1 owns why.

   Call `TaskStop` on every `in_progress` task still absent after the beat.
   Halt any Agent-spawned teammate not bound to a task. Wait until every
   teammate has returned before proceeding. Record stopped teammates and
   in-flight artifacts in the snapshot's Open Items in Step 2, and set each
   stopped teammate's **In-Flight Teammates** row `status` to `stopped` and record the agent id its Agent
   result returned, never the name typed to `TaskStop`, in its agent cell with one call, the replace first so the status op runs last,
   `scripts/ai-dlc/go/ai-dlc snapshot update --row-replace <agent> <row> --row-status <agent> stopped` —
   rewrite the row, never delete it. For each stopped row, run
   `scripts/ai-dlc/go/ai-dlc round join-writes <agent id>` and
   write its output into the snapshot's Open Items with
   `scripts/ai-dlc/go/ai-dlc snapshot update --open-item-file <file>` as that agent's
   unrecorded partial edits, never inferring them from `git status`. When it prints no path (only the `not covered:` line, or a `no write row for agent <id>` line), check the id against the Agent result before you record that the agent left no edits. Never record that while the output holds a `line <n> of the write ledger` line: such a row may be an edit of the agent's that the path list does not show.
   `steps/handoff.md` step 1 owns why. Once a handoff counts as asked for, the continue check of `ai-dlc-hook` blocks the stop
   while any row still reads `in-flight`. It defers only while a beat's `.beat-inflight` lease is live, and lets go after
   a few blocks in a row, so a stop that goes through does not show that this step is done.
2. Finalize the pipeline snapshot — one last update capturing
   in-flight state, current sub-step, and the stopped-teammate
   record from Step 1. Then, before committing, call the advisor for the Step 3 push under SKILL.md Rule 32 touchpoint I, and commit any in-flight work, including work
   teammates left in the working tree, and the finalized snapshot in one
   call: `scripts/ai-dlc/go/ai-dlc session handoff-commit`. `steps/handoff.md`
   step 2 states what it stages and refuses.
3. Push the current branch to origin
   (`git push -u origin HEAD`) so the Step 2 commit and the finalized
   state reach the remote and are not stranded on this machine.
   SKILL.md Rule 32 touchpoint I applies before the push, and the Step 2 consult is this push's touchpoint I consult.
   A directed handoff authorises this push; the lead does not ask the operator for a go-ahead again.
   **Never `--no-verify`**: the pre-push hook runs on every pipeline push, whatever the change
   set, and the advisor-gate hook denies the flag.
   For an auto-handoff no operator directed the push: the seven preconditions above authorise
   it, and there is no operator to ask.
   **`-u origin HEAD`, never a bare `git push`** — a bare push cannot
   succeed on a branch that has never been pushed, which is every
   sprint's FIRST auto-handoff wherever a branch is cut per sprint.
   `steps/handoff.md` step 3 owns the full reason and it is not
   restated here.

   **EVERY `git push` IN THIS PIPELINE RUNS WITH AN EXPLICIT 10-MINUTE
   TIMEOUT — `timeout: 600000` on the Bash call — AND IN THE FOREGROUND.**
   The push hook runs `ai-dlc-push`, and the default tool
   timeout is 2 minutes. The harness moves a push still running at
   its timeout to the background; the gate is still running, so nothing is
   known yet about whether it will pass, and the line on a push moved to
   the background below covers that. **Do not background the push to dodge this.** A backgrounded
   push invites moving on before its result arrives; a push is a
   mutation, so the next step would be acting on a remote state that
   does not exist yet. **The push is the whole command — `git push -u
   origin HEAD` and nothing chained, piped or redirected after it.** Its
   exit code is in the tool result; a `; echo $?`, a `| tail` or a
   redirect-then-read is not needed, a pipe replaces the push's exit
   code with the last command's, and a chained push is denied by the
   steering-budget hook.
   If the push was moved to the background, do not issue another; end the
   turn and wait for its notification.

   The steering budget, `AI_DLC_STEERING_BUDGET`, does not bind this push:
   the foreground-budget hook and Check A of `steering audit`
   both exempt the push issued as the whole command, so the lead never
   passes `run_in_background` on it.

   The push is exempt because either way of keeping to the budget breaks it: in the background its exit code,
   which the rest of this step acts on, does not come back with the call, and a timeout inside the budget ends the wait
   while the push hook still runs.

   If the push fails (no
   remote configured, offline, or a protected branch), note the reason
   in the auto-handoff line and continue with
   `scripts/ai-dlc/go/ai-dlc session handoff-finish --unpublished <no-remote|offline|protected>`
   at step 4; the local commits still stand
   and the handoff is not blocked. **Those three are ENVIRONMENTAL and
   are the whole of what this fallback covers. A branch that cannot be
   published is not one of them**, and routing it here reports success
   over a sprint's output left in git nowhere. "The local commits still
   stand" is also false whenever Step 2 was skipped, so verify Step 2
   landed before relying on it.

   If the push exits non-zero, `steps/handoff.md` step 3 applies before the
   environmental fallback above: run `scripts/ai-dlc/go/ai-dlc session handoff-blocked`
   without judging the hook's last line, which a truncated tool result can drop.
   Where `session handoff-blocked` sets the pause flag (the hook refused HEAD or the commit under it), note the failing
   gate in the auto-handoff line and stop there; where it refuses, follow the
   remedy it names (one `pre-push: REFUSED.` is pushed once more).
4. Run `scripts/ai-dlc/go/ai-dlc session handoff-finish` (with
   `--unpublished <no-remote|offline|protected>` after step 3's environmental
   fallback, and only then); it exits 1 and touches nothing, first while
   work outside `_bmad-output/` is uncommitted, then while the push has not
   landed; `--unpublished` waives only the push test. Its output ends with the resume block, which ends your
   final text; everything below goes before it.
   Output the distinguishing auto-handoff line (substitute mode,
   seam label, and trigger basis), then output the resume prompt
   (SKILL.md Handoff Protocol template) wrapped in `----` delimiter
   lines. The trigger basis depends on mode: under `safe-seam` it is
   `seam trigger (token threshold advisory)`; under `deploy-only` it is
   the confirmed token count from the most recent user-shared `/context`:

   > *"Auto-handoff triggered by auto_handoff_mode=safe-seam at Seam E
   > (seam trigger, token threshold advisory)."*

   > *"Auto-handoff triggered by auto_handoff_mode=deploy-only at
   > Seam A. Context at <tokens> tokens, red threshold confirmed via
   > user-shared /context."*

   The resume line is the bare `/ai-dlc resume` (the successor reads the
   snapshot for all state). `session handoff-finish` has already run
   `mkdir -p _bmad-output/.driver && touch _bmad-output/.driver/handoff` —
   the driver's zero-content handoff signal. **The `touch` is
   unconditional**; `steps/handoff.md` step 4 owns why.

5. Create the pause flag so the continuation hook allows this
   auto-handoff to end the session (an autonomous handoff has no user
   message to set it): `touch _bmad-output/pipeline-paused.flag`, and clear the
   entry marker from the preamble: `rm -f _bmad-output/.handoff-in-progress`.
   `session handoff-finish` runs both, in that order, after step 4's touch.
   Then end the session — do not continue the pipeline in this conversation.
   Reply to any further messages with a pointer to the snapshot and the
   resume prompt. Resume itself is NOT automated: the user MUST open a
   new conversation and paste the resume prompt.

A FIRE outcome does not return control to the calling step. A
CONTINUE outcome returns silently — the step proceeds with its
next directive (typically the `gate-validation.md` call, the next
adversarial pass, or the next story transition orchestration).

## Context reminder threshold check (referenced by Check 14)

Invoked by `gate-validation.md` Check 14 at every gate. It reads and
updates the Context Reminders fields defined in Check 14's seven-section
snapshot schema (which stays resident); the evaluation mechanics below do
not.

**Context reminder threshold check (required at every gate):**

Read the Context Reminders block from the snapshot. If any required
field is absent (e.g., snapshot predates this rule), initialize
missing fields before proceeding with
`scripts/ai-dlc/go/ai-dlc snapshot update --set <key> <value> 'Context Reminders'`:
`context_reminders_sent: none` and each
`last_*_fire_tokens`/`last_*_fire_turns` to `null`.

The active thresholds are DERIVED by the sensor from the resolved
effective window — each band is a clamped percentage of the window, a
bounded lead below the ceiling (`effectiveWindow - 31,000`), not read
from a table. At a 200K window that lands at yellow 80K / red 120K; at
larger windows the bands scale with the ceiling, clamped. The sensor
records the level it fired in `_bmad-output/.context-sensor-state`.

The lead does not measure or estimate its own context window. The
context-sensor hook measures it every turn (Stop) and every tool batch (PostToolBatch) from the
session transcript, fires the Rule 2(b)/(c) reminder, and owns both
the dedupe and the recurrence arithmetic (50,000-token / 20-turn
delta). This gate check therefore **reads** the result; it does not
compute one.

The sidecar `_bmad-output/.context-sensor-state` is a flat key=value
file:

```
last_level=none|yellow|red
last_fire_tokens=<int>
last_fire_turn=<int>
turn_counter=<int>
last_measured=<int>
model_family=FABLE|OPUS|SONNET|HAIKU|OTHER
window_declared=0|1
effective_window=<int>
window_source=<string>
```

`gate close` copies it into the Context Reminders fields in its
one `snapshot update` call (`context_reminders_sent` := `last_level`,
with `imminent` recorded as `red`; the yellow or red fire pair :=
`last_fire_tokens` / `last_fire_turn`), and writes nothing when the
sidecar is absent; do not copy the sidecar yourself.

If `window_declared=0`, no context window is declared for the lead
model's family and the sensor is assuming a 200,000-token ceiling,
because the model's context-window size is not recorded anywhere in
the transcript. yellow and red still fire on that assumption, so
reminders may fire early on a 1M model; `imminent` stays off until a
window is declared. `model_family` names the family the sensor
classified from the transcript's model id (`mythos` counts as
`FABLE`; an id naming no Claude family is `OTHER`). Declare each
family's window in the project's `.claude/settings.json` `env` block,
one integer token count per family (`1m`, `400k` and bare integers
are all accepted):

```
AI_DLC_MODEL_FABLE_WINDOW
AI_DLC_MODEL_OPUS_WINDOW
AI_DLC_MODEL_SONNET_WINDOW
AI_DLC_MODEL_HAIKU_WINDOW
AI_DLC_MODEL_OTHER_WINDOW
```

The sensor never infers or caches a window; a statusline-written
`window.json` for this session outranks the declaration when present.

Do **not** re-emit the reminder here. The hook already delivered it
to the lead as `additionalContext` on the turn it fired. A user reply
to a reminder is a Rule 11 directive handled on the next turn.

User-shared `/context` output remains valid as manual confirmation. If
the user shares it and it disagrees materially with `last_measured`,
trust the user, say so, and note the discrepancy in the retro — the
sensor reads Claude Code's own figure, so a real disagreement means
the sensor is broken.
