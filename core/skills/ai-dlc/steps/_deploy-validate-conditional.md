---
name: _deploy-validate-conditional
description: The parts of deploy-validate.md that bind only when their condition holds (a destructive one-time operation, a red smoke run, a config-gated feature) — extracted so they stay out of the step's read path and load only at their seam
---
<!-- STEP_LOADED_TOKEN: deploy-validate-conditional -->

# Deploy and Validate, conditional parts (invoked by reference)

This file is NOT a pipeline step and has no `nextStepFile`. `deploy-validate.md`
loads one section of it by name when that section's condition holds. Every
section, "above", "below" and item number cited here is one of
`deploy-validate.md`'s or of the section it stands in.

## Destructive one-time operation (section 2a)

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

## Red smoke run (section 3)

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
   `docs/escalations/pending.md` carrying the smoke run's output path and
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
HARD_BLOCK id, the recorded disposition, the smoke run's output path, and the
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

## Config-gated features (section 3b)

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
