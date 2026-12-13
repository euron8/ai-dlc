<!-- reply 2026-12-12T22:05:57.278Z -->

## deploy-validate reader: s325 and s326 against s324

**Summary**

- **Elapsed time and what filled it.** s325 took 34.3 h on `roll.txt` and s326 4.0 h (s324 5.0 h, at its own pin). Of s325's 34.3 h, 7.0 h is a pause-to-resume handoff gap (11:29 to 18:27Z, 12-06) that the operator ruling excludes. That leaves 27.3 h in-session, of which 23.7 h (87%) is waiting on seven `AskUserQuestion` answers. The lead and seats account for about 3.3 h. s326 had two asks (9.3 min) and one checkpoint reply (31.5 min), 40.8 min of operator wait in total.
- **Subagent dollars have not moved.** Seat spend is $35.2 for s325 and $36.4 for s326, against $35.4 for s324. At the 5-minute cache-write rate that is $30.1 and $32.4, against $31.0. Seats run 114.8 min (22 seats) in s325 and 135.8 min (13 seats) in s326. The s326 lead cost $8.5 on sonnet for 109 calls. s324 and s325 leads were local (deepseek41).
- **Step prose keeps growing.** `steps/deploy-validate.md` went from 51,710 B (799 lines) at s324, to 58,327 B (883 lines) at s325, to 64,860 B (955 lines) at s326. The 4b section went from 3.9 KB to 6.5 KB to 9.5 KB. Graph's 32 KB domain extension was opened 0 times in both lead windows, as in s324.
- **0.1341.0's new verdict classes engaged in s326.** The gate log has 38 `discharge:` rows: 26 `GREEN`, 9 `NOT-YET-DUE` and 3 `WAIVED-BY-RULING`. s325, on engine 0.1337.0, recorded two ruling-cleared rows as `GREEN`; that is the case the release was built to stop.
- **Nothing reads the new tokens mechanically.** The tokens appear only in the step prose and the `process-rule-pins` fixture.
- **Production changes inside the step.**
  - s325: a Base offramp config PUT, a live Coinbase sweep, and a rebalancer roll. A push whose pre-push hook refused it was masked by `| tail`, so PR #1430 merged a stale head. That cost 36 min.
  - s326: an aggregator, rebalancer and monitoring roll; a Matic compounding-threshold ask; and an Aurora writer downsize from `db.r7g.large` to `db.t4g.medium`. The downsize took 46.9 min after the operator's checkpoint reply and caused a 2.4 min database outage plus two new freeable-memory WATCH items.
- **Largest wall-clock levers.** All are upper bounds and none saves dollars. They are batching s325's operator asks earlier (up to 9.1 h and 94.6 min), starting the s325 3b/4b seats beside the 50 min smoke run, starting the s326 retro beside the checkpoint wait and the downsize, and splitting s326's single 4b seat.

### A. What the step is told to do

Core `steps/deploy-validate.md` is 64,841 B and 956 lines by `hd.py` (955 by `wc`), with 10 fence lines (5 blocks).

| Lines | Bytes | Part |
|---|---|---|
| 15-32 | 2.4 K | Resume table (:19-27); step-entry write (:31) |
| 33-61 | 1.8 K | §1 `check-stories --require-done`; pre-staging audit via `precheck` (:57) |
| 62-127 | 3.3 K | §2 Deploy: read deploy-protocol (:66); pre-roll reads, one `pre_roll:` line per arm (:72-90, new since s324); `{deploy_command}` (:100); `record-merge` (:116) |
| 128-172 | 2.6 K | §2a destructive one-time op |
| 173-218 | 2.8 K | §2b freshness |
| 219-439 | 13.8 K | §3 smoke (s324: 10.9 K) |
| 440-514 | 4.2 K | §3b function verification |
| 515-547 | 2.5 K | §4 visual |
| 548-666 | 9.5 K | §4b deferred-AC discharge (s324: 3.9 K). Dispositions at :565-587, verdict set at :601, pre-roll rule at :638, Rule 26(c) paragraph at :656 |
| 667-736 | 3.2 K | §5 checkpoint template |
| 737-903 | 13.6 K | §5 "Next Steps": `pvc` render (:743), plain-language rule (:745), cluster (:754), fix-forward push (:774), locked-requirement coverage (:791-858), LR deferral (:859), decisions (:870-894) |
| 904-956 | 3.3 K | §6 wait for human, §7 routing |

- **Consumer text.** Graph's installed file differs from core only at two placeholder lines (`diff`, 2 lines). Extensions: domain 32,140 B, fix-forward 7,824 B, push 5,885 B and manual-operator 1,109 B, all unchanged since s324. `deploy-validate-run.sh` grew from 15,319 B / 325 lines to 18,160 B / 372 lines. Graph has no overrides for this step.
- **Procedure versus judgment.** Roughly 30 KB is procedure a script already carries or renders: `precheck`, `record-merge`, `freshness`, `smoke`, `quiet`, `literals`, `coverage`, `pvc` and `route`. About 18 KB is judgment.

### B. Cost per part (in-session minutes, UTC)

**s326** (240.6 min on the gap classifier; roll's active 131.2, agent wait 68.3, operator 40.9):

| Part | Min | Notes |
|---|---|---|
| Entry and §1 | 0.9 | |
| Ask A | 4.9 | 13:43 to 13:48: PR approval, two accept-the-miss decisions, AC9 re-point |
| Pre-merge records, push, PR #1435, protocol | 27.4 | Pre-roll ops seat 17.1 min, $5.09 |
| Ask B | 4.4 | 14:15 to 14:19: Matic compounding threshold ($50) |
| Pre-roll record (44 `pre_roll:` lines) and merge | 29.5 | Two analysts (6.5 and 8.2 min, $4.77) and two remediators (4.5 min, $1.31); merge about 14:49 |
| Roll | 32 | One ops seat, 30.8 min, $6.69 |
| Smoke | 7 | Green, 0 first-run failures; run took 6.5 min |
| 3b and 4b | 50 | One post-roll ops seat, 35.1 min, 158 calls, $12.40; 30 min capture seat, 7.0 min, $0.85; predicate analyst, 2.0 min |
| Checkpoint | 6 | |
| Operator reply | 31.5 | 16:24 to 16:55:55 |
| Downsize and route | 46.9 | Two dev seats (1.9 min, $0.61); `cdk diff`; deploy 17:12 to 17:18:52; post-downsize read seat 22.2 min, $4.12 |

- **Critical path.** Seats ran almost end to end: their union is 133.4 min against a sum of 135.9 min. Only one seat ran at a time on average.
- **Lead.** 585 calls on this step. It ran a local `qwen38flash` after the operator's `/model` switch at 14:52, then hosted sonnet.
- **Compactions and recovery.** There were 6 compactions, one of them a manual `/compact` at 14:51:05. The reads before the first working call after each compaction were 17, 13, 6, 6, 13 and 9, and the advisor consult finished 88 to 229 s after each. That is 14.1 min to advisor-done across the six. Hook denials of the recovery order were 20 of 571 calls (42 errored calls in all).
- **Step-file reads.** 35 reads of `deploy-validate.md` (4,405 lines, about 4.6 passes, 312.6 KB). `pipeline-snapshot.md` returned 235 KB and `postcompact-digest.md` 142 KB.

**s325** (27.3 h in-session, after excluding the 7.0 h handoff gap; a second 44 min gap, 21:32 to 22:16, is also excluded):

| Part | Min | Notes |
|---|---|---|
| Entry, §1, pause at the D-S325-18 hold | 0.9 | |
| Resume, 24 Reads, row-25840 read seat | 10.3 | |
| Ask 1 | 31.1 | Rolls hold versus AC4/AC17 re-key, and the row-25840 release |
| Rulings and AC re-key remediator | 6 | |
| Prose exchange | 26 | The operator asking what disposition was needed (15.6 min gap), ending in "consider it passed" |
| Pre-roll reads | 14 | Ops seat 8.8 min, $2.71 |
| Ask 2 | 259.6 | Sprint PR approval plus four stale HARD_BLOCKs |
| Stale-merge incident | 36 | 00:15 to 00:51 |
| Pre-roll retake and roll | 20 | Ops seat 11.1 min, $3.46; roll about 7 min |
| Smoke | 51 | RED: 17 first-run failures, 15 persistent |
| Triage and Ask 3 (smoke deferral) | 6 | Answered in 163 s |
| 3b and 4b | 13 | Four seats in one block: three 4b seats at 8.6, 7.1 and 6.4 min, and 3b at 10.4 min |
| Ask 4 (PUT and slippage) | 93.8 | |
| PUT fired | 9 | Seat 10.1 min, $3.73 |
| Press and post-PUT discharge | 10 | Press seat 9.2 min, $3.19; discharge seat 5.9 min |
| Ask 6 (AC11) | 475.9 | |
| Records and coverage analyst | 13 | Analyst 8.0 min, $2.39 |
| Ask 7 (locked-requirement clauses) | 547.8 | |
| Checkpoint in the resumed session | 12.6 | Written 22:25; operator replied "Validation complete. Proceed." at 22:29 |

- **Seats.** 22 seats, 114.8 min, $35.23.
- **Lead.** 619 calls on a local model, 3 compactions.
- **Step-file reads.** 38 reads of the step file (4,592 lines, 302 KB).
- **Operator wait.** Ask 5 (the press) waited 47 s and is inside the "PUT fired" to "press" rows.

**Could not be separated.** The `roll.txt` operator-wait figure for s325 (30.9 h) mixes the handoff gap (7.0 h) with ask waits (23.7 h). Seat time overlaps operator waits inside the post-checkpoint and 4b rows.

### C. What each part produced

Graph paths are under `_bmad-output/implementation-artifacts/s<N>/`.

| Sprint | Records |
|---|---|
| s325 | `sprint-pr-merge.txt`, `sprint-pr-merge-correction.md` (the corrected merge record), `deploy-rebalancer.md`, `function-verification.md`, `discharge-{1x,2x,3x,postput}.md`, `coinbase-press-record.md`, `smoke-record.txt`, `pre-roll-reads.md`, and `production-validation-checkpoint.md` (34,311 B, 147 lines) |
| s326 | `sprint-pr-merge.txt`, `live-ops-deploy-rolls.md`, `live-ops-postroll-reads.md` (about 30 KB), `live-ops-downsize-postreads.md`, and `production-validation-checkpoint.md` (18,492 B, 105 lines) |

- **Gate logs.** s325 gate-log block lines 1535-1607. Counts below are over those lines at `ddb89cbb7`: 46 `discharge:` rows (31 `GREEN`, 14 `FAIL`, 1 `NOT-DUE`) and 4 re-deferrals with `CO-S325-…` ids. s326 has 38 `discharge:` rows and 44 `pre_roll:` lines.
- **Deferred ACs discharged.** s325 started with 36 deferred ACs across 8 stories (30 owed at 4b after 7 pre-roll arms). s326 carried 44 pre-roll arms.
- **s326 4b outcome.** Of the 38 rows, 26 are `GREEN`, 3 are `WAIVED-BY-RULING` and 9 are `NOT-YET-DUE`. All 9 went through item 2 to carry-over ids. Five `S326-4B-DESCOPE-*` or `…-GATE-MISS` entries were filed.
- **The s326 `pre_roll:` lines.** Of the 44, 8 end `re-deferred <CO id>`, 2 end `held`, and 36 carry a read plus a ruling citation.
- **s326 discharge rows.** The rows read `discharge: <story> <AC> … -> <evidence>`; the verdict token is not at the line end, so a trailing-token tally mislabels them.

### D. Who reads it

- **No script reads the tokens.** `pre_roll`, `WAIVED-BY-RULING`, `NOT-YET-DUE` and `deferred_ac_discharge` hit 0 files under `core/scripts`. The positive control is `deferred_acs`, which hits `sprint-status.sh`, `merge-review-shards.sh` and `validate-gate3-tables.sh`. The negative control `ZZQXNOSUCH` gives 0. Only the step prose (`deploy-validate.md:24,86,573,580,606-608`) and the `process-rule-pins` fixture carry the tokens.
- **Who enforced the join.** The advisor's R consult at 16:16 to 16:18 caught two waiver entries that did not name the AC their row waived, and the lead amended `S326-1-10-AC8-GATE-MISS` and `S326-4B-DESCOPE-G1B-MATIC`. Of the five entries, 2 needed amending.
- **Other readers.** The checkpoint is read by the operator. The two carried decisions `S325-SR-MANUAL-OFFRAMP-ROWS` and `S325-SR-AC2-PARITY-LIVE-VALUES` appeared in both checkpoints. Neither was answered in s325 (the reply was "Validation complete. Proceed."). They were answered, and one left unruled, 5 days later at s326's 16:55:55 reply.
- **Extension reads.** Domain, fix-forward, push and manual-operator reads in the lead windows: 0 in s325 and 0 in s326. The control is that the same `ext.py` counts 38 and 35 step-file reads, and the s325 post-handoff session read the domain extension 4 times, fix-forward 3 and push 2.

### E. What it caught

- **s325, push masking.** A background `git push … 2>&1 | tail -20` hid the hook's refusal of 46 sprint-prefixed artifact basenames. PR #1430 was merged with a stale head, and `record-merge` accepted it at 00:18:05. The ops seat's Rule (b) check reported BLOCKED at 00:24. Fix: 168 renames, 415 orphaned citations repaired, a 60-file conflict merge, and the 6,946-test suite re-run. PR #1431 landed at 00:50.
  - It did not recur in s326, where the lead checked `headRefOid` against the pushed tip before merging.
  - `record-merge` (`deploy-validate-run.sh:114-134`) checks only that `<pr-head>` is a local commit and the squash is on `origin/main`.
- **s325, smoke.** RED: 17 first-run failures, 2 cleared on in-run retry, 15 persistent. 13 were 10 s ReadTimeouts on `/api/unified-analysis`; the other two were a pool-PnL assertion and a per-pool freshness body count. It ended in an approved-deferral with no shipped artifact changed.
- **s325, other catches.**
  - The pre-roll read showed Matic PROPOSED cascade rows rising 13 to 2039.
  - 3b was `NOT_EVALUATED` until the press supplied a controlled event, then `PASSED`.
  - 4b found two evidence-form or wording gaps: AC11's press-origin conjunct, and two undelivered locked-requirement clauses (LR-8, LR-14).
  - The Base PUT and the live press executed as designed.
- **s326, smoke and pre-roll.** Smoke was green. The pre-roll ops read found Matic's live compound threshold at $50 on a path this release lets fire first. The operator accepted the risk. It also found Matic cascade PROPOSED rows at 3,230, up from 1,263, with no cause established.
- **s326, roll seat.** It noted the new aggregator image lacks two local gitignored config files (`config/config.toml`, `config/1inch/api.key`). It is unknown whether that broke anything.
- **s326, 4b.** It quantified misses the operator accepted: Matic G1/G1c 7,225 versus 4,880, Matic G1b 4,296 versus 108, and Base M4 1,060 versus a 688-920 band. None changed what shipped.
- **s326, downsize.** The post-downsize seat found `check_all raised unsupported operand type(s) for +: 'NoneType' and 'int'` (fail-closed S13_FAIL) at 17:16:50Z. It handed this to dev as O-1. It also raised two WATCH items, W-1 and W-2, on freeable memory.
- **Earlier step-value study.** `docs/analysis/step-value-sprint-review-deploy-validate-s321.md` was not re-read. The s324 reader found no catch from 2b, 1b or the visual step in s321 to s324; s325 and s326 add none for those (smoke in s326 was green and the visual step was N/A in both).

### F. Verdict per part

- **Approval and operator asks (s325):** SHRINK, up to 9.1 h at $0.
- **Pre-roll lines:** KEEP the ops read. SCRIPT the record; the checks keep prose only.
- **Smoke (s325):** KEEP; start 3b/4b beside it.
- **3b and 4b:** KEEP (s325 PUT and press, s326 the Matic compounding finding). In s326 SHRINK the single 4b seat by partitioning.
- **§5, checkpoint wait and retro start:** MOVE, as below.
- **Step file:** SCRIPT or move to read-on-need (see Opportunities).

### G. Smallest version

The s324 reader's redesign still applies. Today the file keeps 2a, 2b, the smoke prose and the 4b rules in the always-read path, and it has grown by 13.1 KB since. A script would carry the verdict and waiver join. `hd.py` over core gives the section sizes above: 13.8 KB smoke plus 9.5 KB 4b plus 13.6 KB Next Steps is 36.9 KB, or 57% of the file.

### Operator-bound waits and production decisions (all asks)

| When (UTC) | Decision | Wait | Marked recommended? | Needed? |
|---|---|---|---|---|
| 12-06 18:37 | D-S325-18 rolls hold versus AC4/AC17 re-key (Q1); row 25840 release (Q2) | 31.1 min | Neither | Needed, unforeseeable |
| 12-06 19:40 | "Verdict Pass on what exactly?" and "consider it passed" (prose) | 15.6 min gap | n/a | Recorded as AC5 ruling `GREEN per D-S325-28`, which is the pattern 0.1341.0 now blocks |
| 12-06 19:55 | Sprint PR plus push and deploy (Q1); four stale HARD_BLOCKs (Q2) | 259.6 min | Both took Recommended | PR approval is graph's seam; the HARD_BLOCKs are prior-sprint entries whose status never went terminal |
| 12-07 02:05 | Smoke RED disposition | 2.7 min | Took Recommended | |
| 12-07 02:21 | Fire Base config PUT; slippage value (UNBADGED) | 93.8 min | PUT Recommended, taken | PUT and the 150 bps fact were known from staging |
| 12-07 04:04 | Fire Coinbase press | 0.8 min | Took Recommended | Production money action |
| 12-07 04:14 | AC11 press-origin disposition | 475.9 min | Took Recommended | A wording conflict, not a production action |
| 12-07 12:23 | LR-S325-8 and LR-S325-14 disposition (UNBADGED) | 547.8 min | n/a | `descope` chosen |
| 12-12 13:43 | Sprint PR plus deploy; two accept-the-miss; AC9 re-point | 4.9 min | Two of four marked; both taken | The accept-the-miss pattern had been answered 02:42Z and 13:48Z |
| 12-12 14:15 | Matic compounding threshold (UNBADGED) | 4.4 min | n/a | Unforeseeable, from a pre-roll read |
| 12-12 16:24 | Checkpoint: count offramp rows; AC2 parity; downsize class | 31.5 min | Rule 11(a) UNBADGED, no option marked | Two of three carried from s325's sprint review |

The s325 asks took the marked recommendation in all six marked questions. The wait was in the operator's reply latency, not the shape. In s325 the lead was idle during the 476 min and 548 min waits.

### Opportunities (UPPER BOUND, same-sprint figures; none is a target)

1. **Batch the AC11 and locked-requirement asks with the next ask, and keep the lead working.** The 12:17 coverage analyst (8.0 min, $2.39) and the checkpoint assembly did not depend on the AC11 answer. s325: up to 547.8 min, 9.1 h, $0. It holds only if the operator answers the combined ask as soon as they answered AC11 (12:10Z), which I did not measure.
2. **Authorize live mutations in the PR-approval ask.** The PUT and press were named in LR-S325-6 and the staged record (which showed the 150 bps fact). s325: up to 94.6 min, $0. The s324 reader's J3 called for naming these at planning; the s325 PUT, slippage and press asks are the instance it predicted.
3. **Start 3b and 4b beside smoke.** s326 did this (post-roll ops, predicate analyst and capture seat all ran during or just after its 6.5 min smoke). s325's smoke took 51 min and the 3b/4b block dispatched after it (02:08 to 02:11). s325: up to 37-50 min of wall. s326: 0 (already done).
4. **Partition s326's 4b the way s325's was.** s325 used three seats by story group (8.6, 7.1, 6.4 min) plus 3b; s326 used one post-roll seat (35.1 min, 158 calls, $12.40). s326: up to about 20 min, $0 extra token cost (a small per-spawn fixed-context cost is not measured).
5. **Start the retro beside the checkpoint wait and the downsize (s324's J2).** s326: 31.5 min of checkpoint wait, plus the 46.9 min downsize execution, which ran inside deploy-validate before `route retro`. That is up to 78.4 min, 1.3 h. The seats ($4.74) still cost money. s325: about 3 min.
6. **Make the pre-roll record a script.** s326's pre-roll chain was 29.5 min of lead wall plus $8.0 of seats (analysts $4.77, remediators $1.31, ops $5.09 counted under item 2's ops read). Upper bound about 30 min.
7. **`record-merge` guard.** Add a check that `<pr-head>` equals the sprint branch's pushed tip. It would have flagged the stale head at 00:18:05 (6 min before the BLOCKED report). It does not remove the push-masking cause. The incident cost 36 min and $2.45 of seats once in s325.
8. **Step-file reads, tokens only.** 35 and 38 Reads, about 77 to 80 k tokens a sprint at 3.9 B/token. The s326 lead ran 6 compactions in 4 h on a local model, with recovery reads of the 65 KB step file each time. Dollars at the s326 hosted-lead price are under $0.5. The gain is context and recovery wall (14.1 min to advisor-done in s326). Moving about 30 KB to read-on-need (s324's J10) still applies.
9. **Seat model.** Opus ops seats cost $29.2 in s325 and $29.1 in s326. A sonnet-bound read seat is about half at the same tokens (`roll.py:23`: opus 4/20, sonnet 2/10). Up to about $14 per sprint. Quality is unmeasured.

### Not measured, and whether it was available

- **Operator availability behind the long waits.** Whether the 476 and 548 min waits were off-hours or competing work. Not derivable from the transcripts.
- **Why smoke took 51 min in s325.** A first run of about 32 min against 6.5 min in s326. I did not separate timeout waits from test counts. The smoke log is available in the transcript.
- **Whether the s325 push-masking hazard is covered by any consumer hook.** The graph push extension (`deploy-validate-push.md`) was grepped only for exit-handling terms. A full read was available and not done.
- **The advisor-consult classification and the lead dollars for compaction recovery.** Left to the advisor reader.
- **Whether the two gitignored config files broke the aggregator image in s326.** A later read of its smoke result was available and not done. Smoke was green.
- **Counts from the s324 reader (J-items) re-derived.** I re-measured only what is cited above. The `roll.txt` elapsed figures come from the shared extraction; I did not take the READINGS entries' outcome numbers.

**Files.** Scratch directory: `/private/tmp/claude-501/s/585330788598/scratchpad/deploy-validate.wGeQii` (README.txt names each script). Core step: `/Users/n8/git/ai-dlc-285-efficiency/core/skills/ai-dlc/steps/deploy-validate.md`. Script: `/Users/n8/git/ai-dlc-285-efficiency/core/scripts/deploy-validate-run.sh`. Graph consumer step: `/Users/n8/git/graph/.claude/skills/ai-dlc/steps/deploy-validate.md`. Transcripts: `3e4039cc-…`, `686d3690-…`, `822ff83c-…` under `~/.claude/projects/-Users-n8-git-graph/`.
