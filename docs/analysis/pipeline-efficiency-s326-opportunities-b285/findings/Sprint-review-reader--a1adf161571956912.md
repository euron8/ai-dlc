<!-- reply 2026-12-12T22:02:58.063Z -->

**Reader sprint-review: the s326 sprint review cost about 3x s325's because a vacuous integration-suite PASS turned into a 145-minute repair loop, and the gate then cost more than the step did.**

The brief's 5.2 h against 1.8 h is the step row alone. With the gate row added, s326 reads 8.8 h elapsed and 5.0 h lead-active against s325's 1.8 h and 1.4 h (s325 has no gate row, because its gate closed inside the step window). That is 4.9x elapsed and 3.6x active. Subagent dollars barely moved, so the extra cost is lead wall clock plus lead tokens.

- **Spawns and seats.** Both sprints dispatched 55 party seats. s326 had 11 stories, so 11 per role (the brief's "10 stories" means 10 numbered stories plus the cross seat). The party round took 10.5 min against 12 min. Subagent dollars: $107 (step) plus $6 (gate) for s326, against $90 for s325 (all at the 1h cache-write rate; the 5m figures are not computed).
- **Where the time went.** 145 of s326's ~310 step minutes (111 of 205 lead-active minutes) went to an integration-suite loop that s325 did not have (12 min). The loop was caused by the check's own implementation-phase PASS having been vacuous. Of the gate's 217 min, 136 min was two operator asks.
- **Operator asks.** The step itself had zero asks in all three sprints. The "9 humans" in `steps.csv` is the compaction count (humans equals compactions in all four rows). s326's gate had two asks; s324's had one (7.18 h wait).
- **Fix-introduced defects.** Seen in both sprints (detail in D and E).

All times are UTC. Phase minutes come from `act.py`, which reconciles to the extractor within 0.25 h.

## A. What the step is told to do

The file is `core/skills/ai-dlc/steps/sprint-review.md`: 221 lines, 12,988 B, one fenced block (L45-48). The graph copy at `/Users/n8/git/graph/.claude/skills/ai-dlc/steps/sprint-review.md` is byte-identical (diff printed nothing).

| Lines | Part |
|---|---|
| 15-19 | First action: `snapshot-update.sh --set current_step_file` |
| 21-25 | No pauses; operator decisions filed as OPERATOR_DECISION; AskUserQuestion for scope only |
| 27-38 | Pre-staging prose rule (no executor) |
| 40-61 | §0 `git fetch` plus `rev-list HEAD..origin/main` must be 0 (Rule 26(c) block at L56-61) |
| 63-65 | §0 re-run `sprint-integration-check.sh` with `--onto` and `--suite-summary` |
| 69-73 | §1 join rule (`wait-for-deliverable.sh`) |
| 76-93 | §1 one-shot adversary; repairs go to dev teammates or a remediator |
| 95-99 | Snapshot update and Seam D auto-handoff |
| 101-103 | One adversary pass per composed tree; a further pass only when a fix batch added story code |
| 107-147 | §2 party round: intensity gate, seats x story sharding, waves, Rule 26(c) block, `sprint-review-seats.sh` redispatch |
| 149-158 | §3 fix, re-review, QA loop |
| 160-194 | §3 seam non-deferral and un-exercised decision branch |
| 198-210 | §4 `validate-handoff-evidence.sh` |
| 212-221 | Seam B, `gate-run.sh arms`, adjudicator, `close`, then read `deploy-validate.md` |

**Procedure a script could carry:** L15-19, L40-65, L198-219 and the seat join at L141-147 (all already scripts). Judgment: the §1 review, the §2 seat content, §3 dispositions and the L160-194 classification rules.

**Consumer layer:**
- `overrides/steps__sprint-review__fix-and-re-validate.md` is 101 lines and 5,776 B. It shadows §3 (base_sha 5e9aafeb).
- I diffed its body against core L149-194: core already contains everything except one paragraph, "Consumer binding S258-DV-1" (project metric plus a second risk phrase).
- `extensions/steps-domain/sprint-review-domain.md` is 75 lines and 3,759 B (pipeline-infra PR rules).
- There is no other sprint-review extension.

## B. What each part cost

Hours are elapsed (lead-active in parentheses) except the gate rows, where active is the extractor's figure. API dollars are from `roll.txt`.

| Item | s324 | s325 | s326 |
|---|---|---|---|
| Step row | 1.9 (1.4–1.8) h, $38 | 1.8 (1.4) h, $76 | 5.2 (3.6) h, $91 |
| Gate row | 8.4 (0.8) h, $100, op wait 7.18 h | folded in, 12 min | 3.6 (1.4) h, $8, op wait 2.1 h |
| Lead assistant messages, step | 933 | 703 | 1,941 |
| Lead assistant messages, gate | not measured | included in step | 1,171 |
| Bash calls | 215 | 138 | 537 step, 318 gate |
| `snapshot-update.sh` calls | 44 | 48 | 70 step, 23 gate |
| Compactions | 1 | 2 | 9 step, 6 gate |
| Advisor calls (`cnt.py`) | 9 | 6 | 17 step, 9 gate |
| Token-eq (lead local) | not computed | $15 | $45 step, $24 gate |

s324's step-row figure is a roll-labelling artifact. The previous reader found 75 min labelled `implementation`, and its party round sits under the gate label, so I read s324 as step plus gate.

**s326 step phases (wall min / lead-active min), `act.py`:**

| Phase | s326 | s325 |
|---|---|---|
| Step 0 | 4 / 4 | 5 / 4 |
| Adversary p1 and dispositions | 16 / 16 | 15 / 5 |
| Party plus join | 24 / 15 | 14 / 14 |
| Repair round (incl. stash recovery) | 42 / 22 | 16 / 16 |
| Dev batch 2, reviewer, fence re-derive, QA | 38 / 11 | 8 / 8 |
| Integration-suite loop (06:59–09:24) | 145 / 111 | 12 / 12 |
| Reviewer, adversary p2, fixes-7, check-4, QA | 41 / 26 | 14 / 7 |

s325's last two phases are adversary p3 (13 min wall) and the gate (12 min). Their active minutes (10 and 5) sit on the rows above, not here.

**s326 gate phases:**

| Phase | Wall / lead-active |
|---|---|
| Check-5 and check-6 suite runs, `arms`, adjudicators (10:05–10:46) | 41 / 31 |
| Ask 1 wait plus pass-1 repair (10:46–12:26) | 100 / 9 |
| Ask 2 wait (12:26–13:02) | 36 / 1 |
| Pass 2 and close (13:02–13:42) | 40 / 40 |

**Spawn costs, s326 (1h rate):**
- Party seats: architect $26.6, tea $23.0, pm $5.5, plus the qa and dev seats. The opus architect and tea seats are about half the step's spawn dollars.
- Serial fan-in remediator: 31.2 min, $10.42, 143 calls. s325's equivalent was 8.4 min and $2.26. I did not measure s325's queue size, though it was available (the file is in `_bmad-output/planning-artifacts/s325`).
- Integration-loop dev and reviewer spawns: about $3.2 in total.
- Gate adjudicators: 16 spawns (2 passes x 8 shards), $4.7. s325 used one.

**Inseparable:** lead tokens by phase (I can only split by message count). The loop is 753 of 1,941 step messages, 39%, and 51% of output tokens.

## C. What each part produced

Paths are in the consumer, `_bmad-output/...` on `main`.

- **Adversary.** `implementation-artifacts/s326/sprint-review-adversarial.md` and `sprint-review-adversary-2.md`; s325 has `-adversarial.md`, `-p2.md` and `-p3.md`.
- **Party seats.** `party-mode/s326/sprint-review-*-NN.md`: 55 files and 158 findings (53 major, 105 minor, 0 critical). s325 has 173 findings (52 major, 119 minor, 2 note). Both come from `party.py`, which parses the `## F-n (severity)` headings.
- **Repairs.** `stories-party-repair-p1-fanin.md` (60-row queue); code fix records `sprint-review-code-fixes{,-2..-8}.md`; code-review and QA files under `docs/reviews/s326/`.
- **Integration.** `integration-suite-summary.txt` (squashed away; the commit history for it is empty).
- **Gate.** `implementation-artifacts/s326/gate-adjudication/sprint-review-20261212T103307Z.*` and `...T130304Z.*`.

## D. Who reads what it produced

- **Adversary and party files.** The lead dispositions them. Gate Check 1 reads the review verdict files through `check-sprint-review-verdicts.sh`.
- **s326 does exercise that script**, at 10:38 and 12:20 (the previous reader found 0 runs in s324).
- **`integration-suite-summary.txt`.** Its only reader is the lead's PASS bar (`suite_exit`, `pass_lines`), plus the gate.
- **`sprint-review-domain.md` extension.** I grepped each full transcript (s324, s325 and s326) for its text ("Pipeline-Infra PR Merge-Order Rule"). It was loaded 0, 0 and 0 times.
  - Controls on the same transcripts: core step text 22, 9 and 4 hits; the override (`S258-DV-1`) 9, 2 and 4.
  - So the override loads, and the extension never does.
- **Pre-staging rule L27-38.** No assistant message in any of the three windows mentions `pipeline_infra_exclusion`, `PI-S169-9` or "Merge-Order", so I found no use.

## E. What each part caught

| Part | Catch | Reached merged code? |
|---|---|---|
| Step 0 freshness | s326: 1 commit behind `origin/main`, caught and fixed | Yes, avoided a stale-tree review |
| Step 0 integration re-run | s326: **PASS was vacuous** (`suite_exit 0`, `pass_lines 0`; `ci-local` never ran) | No catch; a check that could not fire |
| Adversary p1 (s326) | F-1 MAJOR: 1.9 AC9 clause red on Matic (7,225 against 4,880), unruled, dropped from the snapshot. Plus 3 minors | Became an operator question |
| Adversary p1 (s325) | F-1 MAJOR: releasing held rolls auto-clears Matic row 25840. Plus 3 minors | Yes |
| Party round | 158 findings. Code fixes changed shipped code for about 13 (2 in batch 1, 11 in batch 2). 63 planning-artifact repairs via fan-in | See below |
| Re-review of dev batch 2 | CHANGES-NEEDED once: the new DB test was missing from the CI lane (1 Important) | Fixed |
| Adversary p2 (s326) | F-1 MAJOR (AC9 gates both release units on clauses never taken; found despite p1) plus 3 minors | F-1 yes |
| Adversary p2 (s325) | 3 MAJOR and 5 minor, mostly from the Step 3 fix | Yes, repaired |
| Adversary p3 (s325) | 1 MINOR (a quote's wording) | Yes, but cosmetic |
| Gate pass 1 (s326) | FAIL on Checks 1, 4 and 16 | See below |

**Checks that fired in the loop:** eight stale checks that pre-existed at `492de71de` were newly selected by the fix batch:
- stale server and test MANIFESTs;
- a stale `fixture-hashes.lock`;
- the il-map section dropped;
- `story-dev-record` pointing at a nonexistent default directory;
- `config-schema-staleness` using the system python;
- 5 em-dashes in `monitoring-stack.ts`;
- a stale glob in `test-s280-2-teeth-b.sh` (moved by the 0.1342 reconcile);
- 117 leaked testcontainers OOM-killing the db lane (reaped at about 09:10).

**Repair-introduced defects (s326):**
1. The lead's `git commit` (a pre-commit stash) reverted a running remediator's edits to stories 1.1, 1.8, 1.9 and 1.10 at about 05:42. The re-apply ran 05:47 to 06:20, about 38 min wall, with 5 re-apply spawns. One re-apply used a Python script, which the write-ledger check refused (`06:16 SEND`).
2. Adversary p2 F-3 and F-4 were introduced by the batch fixes. Fixes-7, re-review-3, check-4 and scoped QA followed, about 41 min wall.
3. Check 16 flagged an old comment line only because fixes-6 touched the file (whole-file audit). The DAR timestamp repair then needed a correction (`12:23`).

**Agreement with step-value history:** the party round and adversary p2 keep earning catches, as in s324. s326 adds a second case of a pass-2 MAJOR that was not repair-introduced.

**Gate pass 1:** Checks 1 and 4 failed on held story 1.3, whose exit the operator had already ruled at 04:53 ("Exit with 1.3 held"). That produced the 10:46 ask, a 92-minute wait, and the answer was the same decision again.

## F. Verdicts per part

| Part | Verdict | Hours and dollars (UPPER BOUND unless noted) |
|---|---|---|
| §0 fetch and freshness | KEEP | Caught a stale tree in s326 |
| §0 integration re-run with the suite | **SCRIPT, fix the check** | See O1 |
| §1 adversary p1 | KEEP | F-1 MAJOR both sprints |
| §1 adversary p2 | KEEP only when a fix batch added story code (L101-103) | s325 p3 found 1 minor: ≤4 min wall, $1.72 (measured) |
| §2 party round | KEEP, shrink the opus seats | Seats are about $50 per sprint on opus |
| §2 seat join (script) | KEEP | 0 errored seats; `sprint-review-seats.sh` never needed |
| §3 loop | KEEP, add commit hygiene | See O2 |
| §4 handoff-evidence | KEEP | Script |
| §4 gate | MOVE held stories out of Check 1 and 4 | See O3 |
| L27-38 pre-staging rule and the extension | CUT | 0 uses in 3 sprints |
| Graph override | MERGE the one paragraph into core, delete the override | Saves a 101-line load each pull |

**Opportunities (hours per sprint where it occurs, plus dollars):**
- **O1 (DEFECT).** Make `core/scripts/sprint-integration-check.sh` refuse `RESULT PASS` when `--suite` is given and `pass_lines` is 0. Its grep at roughly L113 counts only `^(not ok |FAIL|FAILED)` lines, so the 8 stale checks showed as one opaque `SUITE-FAIL 1`.
  - Removes at most 2.4 h wall and 1.85 h lead-active from s326's sprint review: UPPER BOUND. The work moves earlier rather than disappearing, and s325 had no such loop.
  - Dollars: lead token-eq at most $17.5 (39% of $45); spawns about $3.2 at the 1h rate.
  - It also removes 4 of s326's 9 compactions and 5 FAIL cycles (4 to 13 min each).
  - It does not fix the 117-container leak, which is a consumer reap.
- **O2 (DEFECT).** Tell the lead in §3 not to commit while a repair wave is in flight (or to use `--no-verify`). Removes about 0.6 h wall, 0.37 h active and about $1 of spawns, for one occurrence in two sprints. It also saves the roughly 6 minutes of the 06:16 ledger-refusal repair.
- **O3 (DEFECT).** Held stories out of the Check 1 and 4 population (the operator already ruled), and stop whole-file audit for Check 16 on files only touched by a comment.
  - Removes at most the 92-minute ask 1 wait, about 9 min of repair, and the second 8-shard adjudication round (about $2.0 at the 1h rate, 4 min lead).
  - The ask 2 wait is a separate cause: the Rule (b) 915 audit of a direct push. It would remain.
  - s324's 7.18 h gate ask has the same shape, and the previous reader's recommendation (file as OPERATOR_DECISION, never ask) has not been implemented. The ask-removal rule at L21-25 does not cover the gate at L215-219.
- **O4 (NOTE).** The serial fan-in remediator (31.2 min and $10.42 against 8.4 min and $2.26) is the critical path after the 10-way repair round. Sharding it by artifact could remove at most about 25 min wall at about equal dollars. I have not measured whether the queue's rows share files, which would block sharding.
- **O5 (NOTE).** Add a Rule 26(c) removal check to adversary p3 (below).

Dollars here are per sprint where the cause occurs. I did not measure a both-rate figure for the subagent items; 1h rates are what `spawns.jsonl` carries.

## G. The smallest version that keeps every earned catch

Step 0 freshness, then the integration check with a non-vacuous suite verdict (O1). Then adversary p1 in parallel with the party round, one disposition, parallel repair hands, and commits held while a wave is in flight (O2). Review and QA go on the approved tip. Adversary p2 runs only if a fix batch added story code. Then `check-sprint-review-verdicts.sh` and the handoff-evidence run before the gate. The gate runs with held stories excluded and waivers filed rather than asked (O3). Drop L27-38 and the extension; merge the override. No redesign beyond that.

## H. Not measured, and whether it was available

- **Lead dollars for the sprint-review window.** The `leadmodel.csv` rows show the lead as local in the step. I did not recompute the hosted opus calls from transcripts, though they were available.
- **Advisor calls (17 step, 9 gate).** Counted only; I did not classify them. Another reader owns that.
- **s325 fan-in queue size.** Available in the consumer, not read.
- **Whether s325's suite was a different shape.** Its integration runs were 2 to 6 min; I did not read what each ran.
- **Individual FAIL cause on the suite re-runs at 08:12, 08:40 and 08:47.** Per the repro log all pointed to the same 8 stale checks, but I took their RESULT lines only.
- **Exact stash cause.** I took the lead's own message at 05:47:50; the commit failure itself is not in my reads.

Files are in `/private/tmp/claude-501/s/585330788598/scratchpad/sprint-review.d/` (README.txt names each script). Timelines: `tl326.txt` and `tl325.txt`. Recent Activity lines: `ra.txt`. An empty directory `/private/tmp/claude-501/s/585330788598/scratchpad/sprint-review.SUQvvm` also exists from the first `mktemp`.
