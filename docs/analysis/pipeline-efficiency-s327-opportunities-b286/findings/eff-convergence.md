<!-- reply 2026-12-23T06:38:42.425Z -->

**Convergence series, sprint 327 (engine 0.1350.0 ran every pass)**

- The adversarial series cost **$482 (1h cache-write rate) / $397 (5m)** of $845 / $702 subagent spend, and about **17.7 in-session hours**. The lead ran on a local model, so lead dollars are $0.
- Passes 1 to 3 earn their cost. Later passes on the stories still found real blocking defects. The last requirements passes found mostly paperwork.
- The largest wall-clock item is waiting for rulings: about **34 h on requirements and 96 h on stories**, ask to answer, nights included. Every series ruling that was answered took the "(Recommended)" option.
- One rule changed a verdict on its own. The "25% rewritten" test counts whole lines, so small edits to long lines look like rewrites. Without it, stories pass 4 would have passed.
- Recommended shape: passes 1 to 3, one verification pass, then stop. It saves about 6.6 h and $147 / $118, and it does lose real catches (listed below).

My scripts are in `/private/tmp/claude-501/s/993211726063/scratchpad/conv.rl1OXt/` (`README.txt` names each).

## Method

- **Cost:** `passes.py` over `out/spawns.jsonl` and `units.jsonl`, with pass windows cut by hand from spawn clusters and commits.
- **In-session minutes:** the union of lead-record gaps of 10 minutes or less and agent run time, minus AskUserQuestion waits. "No agent" means lead-only time.
- **Waits:** `asks2.py`.
- **Findings:** `find.py`. From pass 3 on I read **68 of 68 blocking-severity MAJORs** (first ~420 characters; two requirements p7 items by title) and **7 of 9 CRITICAL bodies** (2 by title). Passes 1 and 2 are header counts only.

## A and B: cost and yield per pass

"Adv" is reviewer count and dollars. "Rep" is repairer dollars. Dollars are 1h/5m rate. Findings are CRITICAL/MAJOR/minor. "Wait" is operator ask-to-answer time.

| Pass | Adv | Rep $ | In-session / no agent (min) | Findings | Wait (min) | Verdict |
|---|---|---|---|---|---|---|
| Carry-over p1 | 9, $15/12 | 3.4/2.8 | 23 / 6 | 1/15/17 | 0 | not met |
| Carry-over p2 | 1, $4/4 | 0.5/0.4 | 31 / 13 | 0/1/3 | 0 | met |
| Requirements p1 | 8, $16/14 | 5.1/4.3 | 47 / 20 | 3/25/13 | 0 | not met |
| Requirements p2 | 8, $22/19 | 6.0/5.0 | 50 / 14 | 2/14/13 | 0 | not met |
| Requirements p3 | 10, $23/19 | 4.8/3.9 | 42 / 17 | 1/12/16 | 69 | capped |
| Requirements p4 + cut | **20**, $46/39 | 6.1/5.2 | 139 / 87 | 1/11/13 | 961 + 288 | capped |
| Requirements p5 + cut | 10, $27/23 | 4.8/3.9 | 103 / 76 | 2/8/19 | 741 | DIVERGENT |
| Requirements p6 + cut | 8, $21/18 | 1.9/1.5 | 65 / 51 | 0/6/3 | 1 | not met (4 over ceiling 3) |
| Requirements p7 | 7, $16/13 | 1.9/1.5 | 45 / 29 | 0/4/3 | 0 | met |
| Architecture p1 | 9, $22/18 | 5.5/4.5 | 80 / 58 | 1/19/19 | 0 | not met |
| Architecture p2 | 9, $16/14 | 1.5/1.3 | 38 / 25 | 0/10/8 (6 repair-introduced) | 0 | not met |
| Architecture p3 | 9, $16/13 | 0.3/0.2 | 27 / 15 | 0/4/1 (1 repair-introduced) | 0 | met |
| Stories p1 | 15, $30/25 | 4.9/4.1 | 35 / 16 | 0/28/32 | 0 | not met |
| Stories p2 | 15, $27/23 | none | 37 / 24 | 0/8/15, never merged | 1,488 | merge dead |
| Stories p3 | 15, $23/19 | 3.4/2.8 | 45 / 37 | 0/14/12 | 878 | capped |
| Stories p4 | 16, $29/24 | 0.9/0.7 | 71 / 51 | 0/4/13 | 2,999 | not met |
| Stories p5 | 15, $20/16 | 1.7/1.3 | 92 / 59 | 2/3/12 | 85 + 206 | DIVERGENT |
| Stories p6 | 15, $21/16 | 1.1/0.8 | 54 / 33 | 2/0/13 | 130 | not met |
| Stories p7 | 15, $22/17 | 1.2/0.9 | 35 / 20 | 1/2/14 | 2 | not met, still open |

Series totals including dispatchers:

| Series | Cost (1h / 5m) |
|---|---|
| Requirements | $201.5 / $168.4 |
| Stories | $196.1 / $158.7 |
| Architecture | $61.8 / $51.1 |
| Carry-over | $22.8 / $18.7 |

**The 68 blocking-severity MAJORs from pass 3 on** (my judgment):

| Series | Substantive | Records, citations, missing quote or derivation | Duplicate (same defect from the cross shard) |
|---|---|---|---|
| Requirements (41) | 17 | 18 | 6 |
| Stories (23) | 18 | 4 | 1 |
| Architecture (4) | 3, one underlying issue | 0 | 1 |

- **Requirements p7:** 0 substantive of 4. One was a re-raise of an unrepaired p6 item.
- **Stories p3:** 3 of the 14 were operator decisions not propagated into stories.
- **Repair-introduced, by the engine's own test** (all quoted text new since the previous pass), MAJOR and CRITICAL together:

| Pass | Repair-introduced |
|---|---|
| Requirements p2 | 5 of 16 |
| Requirements p3 | 1 of 13 |
| Requirements p4 | 5 of 12 |
| Requirements p5 | 3 of 10 |
| Requirements p7 | 2 of 4 |
| Stories p3 | 3 of 14 |
| Stories p4 | 4 of 4 |
| Stories p6 | 0 of 2 |
| Stories p7 | 0 of 3 |

- **Prior-scope CRITICALs:** requirements p5 (2, one defect), stories p6 (2), stories p7 (1).

## C: what each repair changed

Net document bytes per repair (`diffs.py`):

| Series | Net bytes by pass |
|---|---|
| Requirements | p1 +16.3K, p2 +15.6K, p3 +12.5K, p4 cut −2.1K, p5 +1.4K, p6 +1.3K, p7 +0.5K |
| Stories | p1 +9.4K, p3 +5.3K, p4 +0.3K, p5 +0.3K, p6 +0.3K, p7 +3.4K |
| Architecture | +10.2K, +1.4K, +0.1K |

Later passes contradicted repairs:
- The requirements p4 cut moved derivation blocks out of the document. p5 then raised MAJORs for the missing derivations (part 1 F-2, cross F-2).
- The stories p4 repair created the p5 CRITICAL in story 5.2 and the story 5.3 off-by-one.
- The requirements p5 repair created p6 part 6 F-1.

Contradiction by implementation could not be measured, because implementation has not started.

## D: what stopped convergence

**BLOCKER: the 25% rewrite test is line-based** (`core/scripts/merge-adversarial-shards.sh:1636` and `:1655`; `ri.py`).
- At stories p4 all four MAJORs quote only new text, so they are repair-introduced and should not block.
- Three stories tripped the test at 44%, 37% and 33% of **line** share. Their **word** share was 6% or less, by my difflib measure.
- With a word measure, blocking is 4 − 4 = 0, so p4 is **met**. This is my re-computation, not a merge run.
- That would also have skipped the p5 to p7 catches listed below.
- It is the only verdict I found that the measure flips.

**DEFECT: requirements p5 DIVERGENT came from counting one defect twice.**
- Part 5 and the cross shard both filed the same CRITICAL. The merge sums shards (`merge-adversarial-shards.sh:3064`), and the file says "stamped by: summed findings_critical_prior_scope 2 > … 1".
- Deduplicated it is 1 > 1, which is not DIVERGENT. It would still have been not met and capped, so the direct saving is $0.

**DEFECT: the cut rule generated its own findings** (`validate-adversarial-convergence.sh:1491`, `:2028`).
- A second resolution must shrink the bytes.
- p4 closed 17 bytes under the mark by moving derivation blocks out, and p5 filed them as missing.

**DEFECT: a full p4 round was dispatched on a capped series and then redone.**
- Ten reviewers started at 22:03Z on 12-13, before the p3 cap answer at 23:21Z. Ten more started at 23:34Z.
- The wasted round cost **$23.0 (about $19 at 5m)**.
- 0.1354.0's CAPGUARD (BL-1344) touches this guard. I did not establish that it covers this case.

**Other verdicts**

| Cause | Passes |
|---|---|
| Real defects | p1 and p2 of requirements and stories; requirements p3 and p4; stories p3 |
| Ceiling arithmetic | requirements p6: 4 over 3, with 3 of the 6 MAJORs citation or derivation items |
| Real prior-scope CRITICALs | stories p6, p7 |
| Merge mechanics | stories p2 ($27.6 / $22.8, 37 min, then a 24.8 h wait) |

The stories p2 failure looks like the one BL-1352 fixes in 0.1358.0. I did not run it, so count it as claimed fixed, not as a new saving.

**DEFECT: an unrelated question held a finished round.** The stories p3 reviewers finished about 02:25Z on 12-17. A restart/exec-lock/HPE question was asked at 02:20Z and answered 1,572 minutes later, and the p3 merge was committed only after that (04:36Z on 12-18).

## E: the operator's part

- **Requirements:** 5 series rulings, waits of 69, 961, 288, 741 and 1 min (34.4 h).
- **Stories:** 7 series rulings, waits of 1,488, 878, 2,999, 85, 206, 130 and 2 min (96.5 h). The first two were bundled with other questions.
- All 12 took the recommended option. The requirements p3 cap question was re-asked once after a refused first call.
- **Why 0.1349.0's 30-minute rule never applied:**
  - `_gate-procedures.md:927` says "The operator picks the kind".
  - The validator refuses a resolution without the operator's verbatim words (`validate-adversarial-convergence.sh:1602`, `:1702`).
- **A standing rule would serve:** at a cap or ceiling, the lead takes its recommendation, records it, and proceeds. Operator questions stay only for locked requirements and for what the sprint delivers.
- **Upper bound:** about 131 h of elapsed waiting, $0, and no in-session hours.

## Marginal value and comparison

| Sprint | Requirements passes | Stories passes | Requirements $ | Stories $ |
|---|---|---|---|---|
| s323 | 2 | 2 | not computed | not computed |
| s324 | 2 | 5 (met at p3) | 81 | 305 |
| s325 | 3 | 2 | 106 | 89 |
| s327 | 7 | 7 (6 merged), open | 233 | 235 |

Dollars are adversary plus remediator for the whole step, so they include elicitation reviewers and differ from the series totals above. s326 had no planning series.

- **Requirements value falls off.** Real catches run through p4, thin out at p5 and p6, and reach zero at p7.
- **Stories value does not saturate.** Four of the five p5 to p7 CRITICALs were in the **first draft** (`45bf74b05`, checked with `git log -S`): story 1.2 AC10, 2.2 AC9, 5.1 merge-base and 2.1 AC3. Six earlier passes missed them. They surfaced only because unchanged stories are re-reviewed whole (`_gate-procedures.md:920`).
- **So do not narrow verification to the repair diff.** It would cut about $49 / $39 and almost no wall clock, since shards run in parallel, and it would lose those catches.

## Recommended shape and opportunities

The savings overlap; do not add them.

**1. Passes 1 to 3, one verification pass, stop.**
- After that, check only the repair of any CRITICAL and its mirror locations. Carry remaining MAJORs as story-level risks.
- Change `_gate-procedures.md:913`, `:927` and `:1024`, and the cap and ceiling arms (`validate-adversarial-convergence.sh:545`, `:2028`).
- **Upper bound, dropping p5 to p7:**

| Series | In-session | Cost | Waits |
|---|---|---|---|
| Requirements | 3.55 h | $72 / $60 | 12.4 h |
| Stories | 3.0 h | $75 / $58 | 57 h (from the p4 ruling on) |
| Total | 6.6 h | $147 / $118 | about 69 h |

- **What would be lost:**
  - Story 2.2 AC9. This is the serious one: a reader built to the AC's words passes and ships a wrong windowed P&L.
  - Story 1.2, 5.1 and 2.1 AC3. These fail loudly the first time a developer runs them.
  - Story 2.1 two-session fixture, and two story 4.1 items (mutation arm, existing guard turning red).
  - Requirements p5: 4 OPEN items missing from the triage set (CRITICAL, consequential; same root as the p4 CRITICAL).
  - Requirements p6: an escape clause conflicting with a locked requirement, and two different OPEN definitions.
- A hard stop at p3 with no verification removes $230 / $187 and 10.1 h. It also loses the p4 CRITICAL (37 OPEN items dropped), so I don't recommend it.

**2. Measure rewrite share on changed text, not lines** (`merge-adversarial-shards.sh:1636`, `:1655`). Upper bound: stories p5 to p7, 3.0 h, $75 / $58, 57 h of waiting. It needs recalibration against past sprints.

**3. Make missing-quote, citation and derivation items a script check that does not block.** At requirements p6 that gives 6 − 3 = 3, which is met. Upper bound: p7, 0.75 h, $17.6 / $14.5.

**4. Standing rule for cap and ceiling rulings** (section E). About 131 h of waiting, upper bound.

**5. Check prescribed commands at authoring time** against the derivation allowlist (`validate-artifact-derivations.sh:155`).
- Two CRITICALs were a story requiring a command the validator refuses (`python3` at p5, `git merge-base` at p6).
- That is a script's job at pass 1. Its benefit is my hypothesis, and it saves nothing without item 1 or 2.

**6. Deduplicate cross-shard findings before summing** (`merge-adversarial-shards.sh:3064`). $0 direct; it stops false DIVERGENT stamps.

**NOTE:** lead-only time is 294 of 491 in-session minutes on requirements and 240 of 369 on stories. The series' wall clock is mostly the lead working between agents, not the reviewers.

## Not measured, and whether it was available

- **Whether any catch or repair held up in implementation:** not available, since implementation has not started.
- **Per-ruling resolution cost apart from its pass:** not separated. The commits and transcripts would allow it.
- **Passes 1 and 2 finding bodies:** available, not read.
- **s323 step dollars:** available, not computed.
- **Word-share recalibration on earlier sprints:** the snapshots needed may exist; not run.
- **Whether 0.1354.0 and 0.1358.0 fix the two dispatch and merge failures:** would need a run, which the brief forbids.
