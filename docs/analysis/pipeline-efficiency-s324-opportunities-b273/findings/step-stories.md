<!-- reply 2026-11-29T22:33:22.345Z -->

**PART 1 of 2: ask for part 2 (B–H detail tables and part J)**

**Summary**
- s324 ran the stories step in full: readiness, 18 stories authored by 5 epic-seats, party, elicitation, adversarial passes, strategy, gate. A 19th story (5.9) was added mid-sprint. Nothing was skipped or carried. The 0.1218 carry-over trims touch other steps; the party round here still used a dispatcher.
- Engine at the part: **0.1235.0** from 11-23 10:33 EST. The pull to 0.1241 landed 11-25 09:03 EST, so strategy passes 4–5 ran on 0.1241. s323 ran on 0.1174.
- The step cost more, not less (roll.txt, unreconciled). Elapsed 19.3 h vs 7.66 h. Active plus agent wait 9.08 h vs 7.66 h. Dollars $496 in-label ($570 counting stories-family spawns the extractor filed under implementation) vs $348. Spawns 488 (542) vs 264. Per story: $26.1 in-label, $30.0 with the stories-family spawns outside the step label, vs $19.35. Per AC (189 vs 146): 2.9 vs 3.15 active minutes, and $3.02 vs $2.39.
- The built tools worked as designed. The strategy ids and rows came from `strategy-rows.sh`; the self-check, the Kind enforcement, the brief generator, per-round commits and both stall guards (never triggered, so untested) were all installed. None of them was where the extra cost came from.
- Four causes carried the excess:
  1. Party seats spawned with pointer prompts. The join refused the round after the repair had run, so the repair was discarded and all 76 seats were re-run (about $49.9, about 24 min).
  2. Pass 2 failed on the 25%-rewrite rule, forcing passes 3–5 (about $48.7 plus a 26-minute operator ruling).
  3. The strategy needed 5 passes and cost about $100 vs $28.
  4. The late story 5.9 cost about $44.
- One stall of about 7.5 h of operator wait was caused by an engine path defect (part J, item 3).

**Population.** Spawn figures come from `out.efQCR6/spawns.jsonl` by sprint and step. The scripts are in the scratchpad directory named at the end.

**Step as run, with s323 beside it** (`b1.py`, `b3.py`, `b10.py`)

| | s323 | s324 |
|---|---|---|
| Stories, ACs | 18, 146 | 18 + 5.9, 189 |
| Step elapsed (active + agent wait + operator wait) | 7.66 h (5.92 + 1.74 + 0) | 19.30 h (8.50 + 0.58 + 10.22) |
| Gate elapsed | 1.40 h | 2.69 h (1.23 active, 1.47 operator wait; gate ran 3 times) |
| Compactions, human messages | 11, 11 | 23, 26 |
| Executed lead calls, same method | 1,110 | 2,778 (11-24 01:00–21:30; `calls.py`) |
| Spawns in step label | 264 | 488 |
| Roles in label (spawn count) | remediator 101, adversary 67, tea 20, dispatchers 10 | remediator 187, adversary 117, tea 39, dispatchers 5 |

- The s324 lead calls are 1,583 Bash and 540 Read, against 651 Bash and 228 Read in s323.
- The step label hides 54 stories-family spawns, $73.9: 30 for story 5.9 ($39.7) and 24 for strategy passes 3–5 plus a mapping fix ($34.2). `b8.py` selects them by description pattern.
- The s324 step elapsed includes 10.2 h of operator wait. About 7.5 h of that is the lane-11 stall and about 3 h is the pass-cap ruling.

**Round-by-round, s324** (`b4.py`, `cnt.py`; UTC 11-24, widths in members)

| Round | Wall | Width | $ | Findings |
|---|---|---|---|---|
| Epics authoring (pm) | 26 min | 5 | 16.1 | 189 ACs |
| Party seats | 19.1 min (s323 25.8) | 76 | 83.9 (s323 96.5) | 416 (s323 475) |
| Party repair 1, discarded | 7 min | 18 | 22.2 | |
| Seat re-run | 4.7 min | 76 | 27.7 | |
| Repair 2, then serial tail | 9.5 min, then 12 min | 18, then 17 | 25.9 + 9.9 | |
| Lane-11 and fan-in after stall | 14 min | 2 | 3.6 | |
| Elicitation, repair, serial | 10.7 / 3.3 / 12 min | 19 / 18 / 8 | 37.6 / 9.0 / 5.2 | 3C/38M/39m |
| p1, repair, serial | 11.7 / 2.0 / 17.9 min | 19 / 18 / 21 | 40.8 / 7.5 / 11.0 | 3C/23M/35m |
| p2, repair, serial | 10.7 / 1.4 / 5.8 min | 19 / 13 / 16 | 37.9 / 4.6 / 5.4 | 0C/10M/15m |
| p3 | 9.7 min | 19 | 25.1 | 1M/2m plus a held shard CRITICAL |
| p4 | 6.5 min | 7 | 11.0 | 4M/1m |
| p5 | 5.4 min | 3 | 5.1 | 3m |
| Strategy (author, p1–p5, repairs, fixes) | 22.6 min author, 77 min to p2 repair | | about 100 (s323 28) | 2C/7M/8m at p1, 12M at p3 |

- Party wall is first seat spawned to last seat ended. The slowest seat is dev-cross at 18.2 min; the next slowest ends at 11.2. The median seat ends in about 3 min.
- Party findings are the commit's 416 (s323: 475). The repair record holds 289 blocks (2C/137M/150m). The 259 repaired blocks changed stories or the spine.
- Pass 3 ran with the full 18-row map. Five shards fell outside the derived set and were held, and held shard 08 held a lead-confirmed CRITICAL. It was a production defect, a config editor that cannot remove a security-critical array entry (commit `e371e9c0d`). BL-1005, fixed in 0.1272, was filed for this.
- Pass 2 had 10 MAJOR, all counted blocking because the p1 repair rewrote more than 25% of 8 stories (commit `cd7dd412d`). 9 were repaired.
- Repaired findings per round (`cnt.py`): elicitation 71 blocks, p1 53, p2 19, p3 5, p4 4. Critical and major repaired: p1 22, p2 9, p3 2, p4 3.
- s323 had 17 elicitation critical-or-major findings; s324 had 41 (2C/39M) and 71 repaired blocks. Elicitation was productive this sprint.

**Serial tail** (last parallel part's end to fan-in end, from `b4.py`): party 33 min, then lane-11 and fan-in after the stall 14 min; elicitation 25.7; p1 25.9; p2 14.2; p3 4.9; p4 11.3. About 116 min over 6 repair rounds, excluding the stall. s323 was 50 + 12 + 24 min.

**The two s323 stalls.** Neither recurred, and neither was exercised.
- The dispatcher that idled after its remediators finished: elicitation and p1–p5 ran with no dispatcher (the lead spawned all 19 members in one second). The flag refusal is at `core/scripts/wait-for-deliverable.sh:1148-1158`.
- A silent p2 shard: the longest s324 adversary shard was 11.7 min. `REVIEW SEAT HUNG` is at `wait-for-deliverable.sh:2682` and never printed.

**Not measured and available.** Uniqueness of each round's catches. Per-round commits now exist (for example `5ae35e7f1`, `715022f38`, `b403fe149`), so the bytes before each repair can be diffed. I did not do it.

**[PART 1 of 2: ask for the next part]**

I did not read all 834 lines of the step file. I read the outline, the byte and line counts, and the diffs between the 0.1174, 0.1235 and 0.1281 versions. The lead-active minutes per part could not be separated.

Scratchpad directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-stories.tF5UFy/`

<!-- message to team-lead 2026-11-29T22:33:38.350Z -->

step-stories summary. s324 ran the stories step in full (18 stories + late 5.9, 189 ACs) on engine 0.1235.0 (strategy p4-p5 on 0.1241). It cost MORE than s323 (roll.txt, unreconciled): elapsed 19.3h vs 7.66h (active+agent wait 9.08h vs 7.66h; 10.2h operator wait); $496 in-label, $570 incl 54 stories-family spawns filed under implementation (s323 $348); per story $26-30 vs $19.35; per AC $3.02 vs $2.39.
Top findings: (1) Party dispatcher used pointer prompts; join refused AFTER repair; repair discarded, 76 seats re-run: ~$49.9, ~24 min, ~35 lead calls. gen-round-briefs.sh has no party mode (lead hand-builds briefs); guard doesn't deny a seat with no shard line. (2) Pass-2 exit failed on the 25% rewrite rule (10 MAJOR counted blocking) -> p3-p5 ~$48.7; p3 full-map dispatch put 5 shards in held dir, held shard held a real production-defect CRITICAL (BL-1005, fixed 0.1272). (3) Strategy $100 vs $28, 5 passes; late story 5.9 ($44) reopened it; ST ids are ordinal and drifted (3 later re-bind fixes, 34-min fix on 11-27).
Built and installed at the part: strategy-rows, self-check, Kind enforcement, gen-round-briefs, per-round commits, both stall guards (0.1192). Neither s323 stall recurred (untested). New stall: lane records in rounds/ vs shards/ -> hand-assembly ask -> ~7.5h operator wait (fixed 0.1240, after the part). Elicitation was productive in s324 (2C/39M repaired), contradicting s323's merge proposal.
Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-stories.tF5UFy/

<!-- reply 2026-11-29T22:34:32.521Z -->

# step-stories: complete findings (parts 1 and 2 combined)

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-stories.tF5UFy/`. Its `README.txt` names each script and output. Every figure came from a script run from a file there, and every figure reproduced. The part I could not finish is part A (listed at the end).

## Summary

- s324 ran the stories step in full.
  - 18 stories were authored by 5 epic-seats, with 189 ACs. Story 5.9 was added at 11-24 23:04 UTC, taking the total to 19 story files at the branch tip.
  - Readiness, party, elicitation, adversarial passes 1–5, strategy and the gate all ran. Nothing was skipped or carried.
  - The party round still used a round-dispatcher. The 0.1218 carry-over trims did not apply to it.
- The engine at the part was 0.1235.0 (installed 11-23 10:33 EST). The pull to 0.1241 landed 11-25 09:03 EST, so strategy passes 4–5 ran on 0.1241. s323 ran on 0.1174.
- The step cost more than s323 (roll.txt, unreconciled):

| | s323 | s324 |
|---|---|---|
| Step elapsed | 7.66 h | 19.30 h |
| Active + agent wait | 7.66 h | 9.08 h |
| Dollars, in-label | $348 | $496 |
| Dollars, incl. stories-family spawns filed under implementation | $348 | $570 |
| Spawns | 264 | 488 in-label, 542 with the hidden ones |
| Dollars per story | $19.35 | $26.1 in-label, $30.0 with hidden spawns |
| Dollars per AC | $2.39 | $3.02 |
| Active minutes per AC | 3.15 | 2.9 |

- All the s324 optimizations from the previous report that I could test were built and installed when the part ran, and they worked as designed. The excess did not come from them. Four things caused it:
  1. Party seats spawned with pointer prompts. The join refused the round after the repair had already run, so the repair was discarded and all 76 seats re-ran (about $49.9, about 24 min).
  2. Pass 2 failed on the 25%-rewrite rule, which forced passes 3–5 (about $48.7).
  3. The strategy needed 5 passes and cost about $100 against $28.
  4. The late story 5.9 added about $44.
- A new stall of about 7.5 h of operator wait came from an engine path defect (DEFECT 3 below).
- The two s323 stalls did not recur. Neither was tested, because no shard went silent.

## I. Status of each decided change (section 9b "Stories" row and the listed items)

| Change | Built? (`core/` file:line, release) | Installed at the s324 part? | Measured effect, s324 vs s323 |
|---|---|---|---|
| Keep party, p1, p2, gate | Decision, no build | n/a | All kept. See the catch evidence below. |
| Strategy ids and case rows by script | `core/scripts/strategy-rows.sh`; `--rows` at :52, `--bind` at :53, `--check-strategy` at :55; 0.1192.0. Step text in 0.1235 at lines ~703 and ~774. Letterer fix in 0.1240.0. | Yes (0.1235) | The tea author seat ran `--rows` and `--check-strategy` and got `ok -- 229 mapping row(s)` on the first check. Authoring wall was unchanged (22.6 min vs 24, $11.79 vs $8.1). Strategy wall and cost grew because of review passes and late re-binds (see DEFECT 4). The id-minutes were never the cost. |
| Authoring self-check script | `core/scripts/strategy-self-check.sh`; Kind arm at :135-173; 0.1192.0 | Yes | Ran 3 times at 20:19–20:22 UTC. It named one catch, a story 5.7 locked-anchor block split (commit `39eb8de06`). The story gate then still failed round 1 with 3+16 FAILs (commit `5bffb89e8`: LR-S324-16 on story 5.8, J3 doc triples, escalation citations). None of those is among the self-check's arms. |
| Shipped brief generator | `core/scripts/gen-round-briefs.sh`; 0.1192.0 | Yes | Used for elicitation, p1–p5 and repair rounds. It has no party mode: its usage line at :4 lists `review\|elicitation\|repair`, and `party` appears 0 times in the file (control: the same grep finds `elicitation`). The lead hand-built the 76 party briefs (02:12–02:43). The script prints `unknown argument '--help'` and exits 2, so the lead re-read its header about 35 times (see NOTE 6). |
| Fix the two stalls | `wait-for-deliverable.sh:1148-1158` refuses `--shard-header` on a repair directory; `:2682` prints `REVIEW SEAT HUNG`; 0.1192.0 | Yes | No recurrence. No dispatcher lag occurred, because elicitation and p1–p5 ran with no dispatcher. The longest adversary shard was 11.7 min against a 49-min stall in s323. The hung-seat print never fired, so it is untested. |
| Enforce the Kind vocabulary | `strategy-self-check.sh --handoff`, and the Kind arm above; 0.1192.0. It is forward-only by an era token. | Yes | The Kind arm read `ok (19 judged, 0 SKIP pre-era)` at self-check time. Off-vocabulary cells still needed repair later: commit `710c7503f` re-kinded level-valued cells. |
| Per-round commits (section 8 row 15) | `join-remediator-shards.sh:264` and `:2314-2327`; 0.1192.0 | Yes | Each round has its own commit (`5ae35e7f1`, `715022f38`, `b403fe149`, `cd7dd412d`, `e371e9c0d`, ...). This makes uniqueness readings possible, which s323 could not do. |
| BL-1175's other stories items | Partial; see 0.1181, 0.1192, 0.1216 and 0.1240 in the CHANGELOG | Yes up to 0.1235 | The 0.1216 K2 arm accepted the carry-over pass shape. Elicitation shards merged only from 0.1240.0 (BL-1233), after the part. |
| BL-695 party waves, BL-515 held spawns | Not re-built | n/a | The wave cap of 42 held. The dispatcher recorded 1 cap refusal (tea-13) and re-dispatched it. Tea-13 to 18 started 4 min after tea-1. |
| BL-811 cross collapse | Not built (cross seats still run in every round) | n/a | The cross shard is the round's last finisher: p1 11.7 min vs 9.6 next, p2 10.7 vs 6.8, p3 9.3 vs 5.1, elicitation 10.7 vs 6.9, party dev-cross 18.2 vs 11.2. |
| BL-911 pass cap | Built earlier (Stop hook "RULE 8 CAPPED at p3") | Yes | It fired for the test-strategy series at p3 (11-25 08:30 UTC). The operator ruled repair-once-more about 3 h later. The stories series did not hit the cap. |
| BL-398 early case binding | Not changed | n/a | Binding stayed at the end of step 5. Not re-measured. |
| BL-550 real repo paths for seats | Cited-path block dropped from elicitation and adversary briefs in 0.1254.0 | No (0.1254 is after the part) | Party briefs keep the block. |
| Section 8 row 11 (stalls 88 min, strategy about 55 min, self-check about 60 min) | See above | Yes | Stalls: none, but a larger one appeared (DEFECT 3). Strategy: wall to the p2 repair grew from about 55 to 77 min (19:01–20:18), and total cost grew 3.5x. Self-check: ran, but gate round 1 still failed. |
| BL-1005 (found in s324) | 0.1272.0 | No | s324 p3 shard 08 is its named instance. |

## Part B–H: the step as run in s324

All figures are UTC 11-24 unless a date is shown. Derivations: `b4.py` for clusters, `cnt.py` for findings, `sum.sh` for dollars, `b9.py` for party seats.

| Part | Wall | Spawns, $ | Produced and caught |
|---|---|---|---|
| Readiness gate (3 runs) plus pm/architect fixes | 01:30–02:39 | 9, about $7 | 7 post-epics gate findings, fixed (commit `282105b44`). Keep. |
| Epics and stories authoring, 5 pm seats by epic | 26 min (Epic 1 straggler; the others ≤14.5) | 6 pm, 2 analyst, $16.1 | 18 stories, 189 ACs. |
| Party seats (76 + dispatcher) | 19.1 min (s323 25.8) | 77, $83.9 seats (s323 $96.5) | 416 findings (s323 475). The repair record holds 289 blocks (2C/137M/150m); 259 repaired. |
| Party repair 1, discarded | 03:03–03:11 | 19, $22.2 | Thrown away. |
| Seat re-run (76) | 03:21–03:26 | 77, $27.7 | Re-marked; 7 findings edited. |
| Repair 2, serial tail, lane 11 and fan-in | 03:27–04:10, then 12:03–12:20 | 20 + 18 + 2, $39.4 | See the serial-tail table below. |
| Lead rulings repair | 14:50–15:08 | 4, $7.8 | 9 stories, 2 PRD files, 5 spine/ADR items edited. |
| Elicitation round, repair, serial | 15:11–15:55 | 19 + 18 + 8, $51.9 (s323 $60.8) | 3C/38M/39m; 71 repaired blocks. |
| p1, repair, serial | 16:03–16:45 | 19 + 18 + 21, $59.3 (s323 $58.7) | 3C/23M/35m, NOT_MET; 53 repaired blocks. |
| p2, repair, serial | 16:51–17:21 | 19 + 13 + 16, $48.2 (s323 $42.1) | 0C/10M/15m; 19 repaired blocks. |
| p3, repair | 17:27–17:54 | 19 + 11, $29.2 | 1M/2m, plus held shards 1C/3m. |
| p4, repair | 17:56–18:43 | 7 + 5, $14.4 | 4M/1m. A 26-min gap sits before the repair (18:03→18:29), the operator's reopen ruling. |
| p5 | 18:53–18:58 | 3, $5.1 | 3 MINOR, EXIT_CONDITION_MET. |
| Strategy author, p1–p5, repairs, mapping fixes | 19:01–20:18 to the p2 repair; p3–p5 on 11-25; mapping fix on 11-27 | in-label 66.3 plus outside 34.2, about $100 (s323 $28.2) | 2C/7M/8m at p1, 12M/5m at p3, 1C/1m at p4. |
| Story gate | 20:46–21:07, then 11-25 16:23 and 11-27 | 7 + more, $5.75 | Round 1: 3+16 FAILs, repaired. Round 2: PASS 25/0/14. |

Totals: in-label spawns by role were remediator 187, adversary 117, tea 39, dev 39, architect 41, sm 38, pm 8, general-purpose 5, gate-adjudicator 9, analyst 3. The party seat re-run doubled the dev and sm counts.

**Convergence widths and wall.** The stories series ran 5 passes. Widths were 19, 19, 19, 7 and 3 shards, and wall was 11.7, 10.7, 9.7, 6.5 and 5.4 min. s323 ran 2 passes.

**Serial tail** (last parallel part's end to fan-in end; `b4.py` plus timestamps):

| Round | Tail |
|---|---|
| Party | 33 min, plus 14 min after the stall |
| Elicitation | 25.7 min |
| p1 | 25.9 min |
| p2 | 14.2 min |
| p3 | 4.9 min |
| p4 | 11.3 min |
| Total | about 116 min over 6 repair rounds, excluding the stall |

s323 tails were 50, 12 and 24 min.

**Lead load** (`calls.py`, 11-24 01:00–21:30):

| Window | Executed lead calls |
|---|---|
| Whole span | 2,778 |
| Strategy p1/p2 plus repairs (72 min) | 404 |
| Lane 11, fan-in and rulings | 313 |
| Elicitation, repair, serial | 286 |
| Readiness plus epics | 274 |

s323 had 1,110 over its whole step.

**Who reads what, and what changed shipped stories.** Repaired blocks per round, as an upper bound on "changed a shipped story": party 259, elicitation 71, p1 53, p2 19, p3 5, p4 4. Critical-or-major repaired: p1 22, p2 9, p3 2, p4 3. I did not repeat s323's reader survey (which of these seats read `test-strategy.md`) for s324.

## Findings by tier

### BLOCKER

None.

### DEFECT

1. **Party seats spawned with pointer prompts, then the repair was discarded.**
   - The dispatcher passed a pointer to each brief file instead of the brief bytes. Its final text admits "the prompts are pointers, not brief bytes".
   - The seats' spawn-ledger rows had no `shard` field and no mark file (`lead1.out` lines 9–18).
   - The seat-row join (`join-remediator-shards.sh:628`) refused only after the 18 repairs ran. The lead then reverted the stories (`git checkout`), re-dispatched all 76 seats, and re-ran the repair.
   - Cost: $22.2 + $27.7 = $49.9, and 03:11→03:37 plus the lead's diagnosis (03:11–03:21).
   - Two causes in `core/`:
     - The dispatch guard reads the shard line from the prompt and treats absence as null (`ai-dlc-dispatch-guard.sh:860`). It denies a seat with no shard line only in the cases at :1419 and :1550.
     - `gen-round-briefs.sh` has no party mode.
   - Proposed fix: have the guard refuse a sharded-party-round seat with no `shard:` or `Brief:` line, and run the seat-row check right after the seats and before the repair dispatch.
2. **The 25% rewrite rule forced three extra passes.**
   - The p1 repair rewrote more than 25% of 8 stories. All 10 pass-2 MAJOR findings were counted blocking, so p2 read NOT_MET (commit `cd7dd412d`).
   - 9 of the 10 findings were real and repaired. Passes 3–5 cost $41.2 for the passes alone, about $48.7 with their repairs.
   - Calibration text is at `validate-adversarial-convergence.sh:3135`.
3. **Operator wait of about 7.5 h from an engine path defect.**
   - Lane records were written under `rounds/` while the join expected `shards/` (the dispatcher's final text, and commit `79cfd06c7` "join infeasible; hand-assembly ask").
   - The ask was recorded at 04:32 UTC, and the operator approved hand-assembly at about 12:03 UTC (commit `795811260`).
   - This was fixed in 0.1240.0 (BL-1234), after the part. I could not confirm from a transcript that the lead was idle for the whole interval; it is read from commit timestamps.
4. **Strategy cost and wall grew 3.5x.**
   - Ids are ordinal (ST324-n), so they shift when an AC is added or removed. Evidence: commit `51ac85e93` ("42..47 collide with 1.3"), commit `63e43ae8e` (re-derive, 266 rows against 229 at author time), a 34-min mapping fix on 11-27 ($4.19), and Check 21 repairs `e06956175` and `710c7503f` on 11-29.
   - Story 5.9 joined an approved strategy, which drove the p3 findings (12M/5m, 4 blocking above the ceiling of 3). Commit `908729978` shows the repair scheduling 5.9.
   - The cap then fired and needed an operator ruling.
5. **The p3 dispatch used the full 18-row map where the derived map was expected.** Five shards were moved to `stories-p3-held/`. Held shard 08 held a CRITICAL, a lead-confirmed production defect (the config editor cannot remove a security-critical array entry). BL-1005, fixed in 0.1272.0, covers it.

### NOTE

1. **Elicitation was productive.** s324 elicitation produced 3C/38M/39m, 71 repaired blocks, a 2C/39M C/M count against 17 in s323. This supports keeping it separate (decision 9c).
2. **Catches that would have been lost to a single-pass design:**
   - party: 2 CRITICAL and 259 repaired blocks;
   - elicitation: 2C;
   - p1: 3C;
   - p3: 1 held CRITICAL, found on an unchanged story;
   - strategy: p1 2C and p4 1C.
   - None of these catches can be called unique without the diff-by-round reading (see the end of this reply).
3. **Gate pass 1 failed on three arms the self-check does not cover.** Adding the J3 doc-triple and escalation-citation arms to `strategy-self-check.sh` would pre-empt them. The upper bound is one adjudication round, about 10 min and $1.3.
4. **Cross seats set each round's wall.** Splitting cross by group could save the gap between cross and the next-slowest seat: 2.1 + 3.9 + 4.4 + 3.8 + 2.1 ≈ 16 min per sprint. This overlaps with fan-in tails.
5. **Epic 1 authoring took 26 min against at most 14.5 for the other epics.** Splitting it across two seats could save up to about 11 min of wall.
6. **No usage text from `gen-round-briefs.sh`.** `--help` exits 2, and about 35 of the 187 executed matching calls (`g2.py`) are usage-hunting re-reads after compactions. A `--help` and a usage line on missing arguments would remove that. The saving is upper-bound and is not computable as minutes.

## Part J: new opportunities, wall clock first

| # | Opportunity | Upper bound | Overlaps |
|---|---|---|---|
| 1 | Guard or beat refuses a party seat with no shard line; run the seat-row check before the repair | $49.9 and about 24 min per occurrence | Needs item 2 for prevention |
| 2 | Add `--round party` to `gen-round-briefs.sh` | About 15–30 min of lead wall (the 02:12–02:43 brief build), plus removes the defect class | Item 1 |
| 3 | Make a lane/shard path mismatch recover by script, not by an operator ask | About 7.5 h of operator wait when it recurs (fixed for files mode in 0.1240) | None |
| 4 | Calibrate or relax the 25% rewrite rule | $48.7 and about 90 min for p3–p5 | Item 5 |
| 5 | Keep the full-shard-map dispatch (already built, 0.1272). Do not narrow, because p3's CRITICAL sat on an unchanged story | none | Item 4 |
| 6 | Strategy ids keyed by story and AC label instead of ordinal | Part of the $34.2 strategy overrun and the 34-min mapping fix | Item 7 |
| 7 | A late story gets its own strategy rows inside its own cycle instead of reopening the sprint strategy | Up to $78 (5.9's $44 plus strategy p3–p5 $34) | Item 6 |
| 8 | A round-step program (partition, gen briefs, spawn list, join) so the lead stops re-learning flags | Part of 2,778 vs 1,110 lead calls | Item 6 of the NOTE list |
| 9 | Self-check gains the J3, escalation-citation and locked-requirement arms | One gate round, about 10 min and $1.3 | None |
| 10 | Split Epic 1 across two seats | Up to about 11 min | None |

**Challenge to the status quo.** I estimate what a single authoring agent per story plus one adversarial pass would have lost in s324 from the named catches in NOTE 2. It would have lost the 259 party-repaired blocks (2 CRITICAL), the p1 CRITICALs, and the p3 held CRITICAL, which was a real production defect that every earlier rung missed. It would have kept $240 or more of spend (party $83.9 + $49.9 waste, elicitation $51.9, p2–p5 $90.6 or so). Whether the party and elicitation catches are redundant with p1 is unknown, because uniqueness was not measured.

## Not measured, and whether it was available

- **Part A, the step file read end to end.** I did not read all 834 lines. I read the outline, the bytes and lines (0.1174: 50,587 B and 801 lines; 0.1235: 55,335 B and 834 lines; 0.1281: 56,638 B and 854 lines), and the diffs between the three versions. I did not read graph's extension files (`stories-test-strategy-domain.md`, `-push.md`, `tea-consumer.md`, the drift override). The files were available.
- **Uniqueness of each round's catches.** Available: per-round commits exist now, so the bytes before each repair can be diffed. Not done.
- **Lead-active minutes per part.** Not separable. Only call counts per window were derived.
- **Who reads `test-strategy.md`, the story Changelog and the strategy table in s324.** The s323 readership counts were not re-derived. Available from the transcripts.
- **Whether the lead was idle for the whole 04:32–12:03 UTC window.** Read from commit timestamps. A transcript read of 04:32–12:17 was available and not done.
- **The operator-ruling gap at p4 (18:03→18:29).** Read from commit messages and the gap, not from a transcript.
- **Why the dispatcher chose pointer prompts.** Taken from its own final text, not replayed.
- **Cache-write rate split.** All dollars here use `roll.py`'s prices; I did not give the two cache-write rates for these spawns.
- **Dollars and spawns outside the step label.** Selected by description pattern (`b8.py`), so they are a floor.
