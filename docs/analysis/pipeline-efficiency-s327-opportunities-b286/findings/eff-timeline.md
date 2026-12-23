<!-- reply 2026-12-23T06:38:23.830Z -->

**TIMELINE reader, sprint 327 (pin 2026-12-23T06:00Z)**

**Summary**
- In the 250.2 h from s326's close to the pin, pipeline sessions worked 31.4 h and sat on an unanswered operator question for 162.0 h. Another 1.1 h waited on other operator messages. The remaining 55.8 h were between sessions or handoff idle, which is excluded.
- The sprint is still in stories. Requirements and stories hit capped or diverging adversarial series again and again, and each one stopped everything until a ruling arrived.
- One 26.2 h wait held back a review round whose 15 reviewers had finished within minutes. The lead had asked four unrelated questions in a blocking prompt and could not merge until they were answered.
- A tool defect cost a 24.8 h wait and a redone round. It is fixed in 0.1351.0, which arrived after the round.
- All 40 questions answered in the window took the option marked Recommended. The "proceed after 30 minutes" route shipped for this sprint was never used.
- Every s327 pipeline round ran on engine 0.1350.0.

## 1. The sprint

Source: `_bmad-output/pipeline-snapshot.md:5-39` and `planning-artifacts/s327/epics/`.
- **Variant and branch:** carry-over, `ai-dlc/carry-over/epic-fvs-closeout`, `is_ui_epic: false`.
- **Name:** "Epic FVS falsifiable validator closure".
- **Stories:** 14 planned (1.1, 1.2, 1.3, 2.1, 2.2, 3.1, 3.2, 3.3, 4.1, 4.2, 5.1, 5.2, 5.3, 6.1).
- **Carried in:** 17 s325 carry-over items, plus `CO-S326-OFFRAMP-ROWS-COUNT-IN-PNL`, plus an Epic-CRS stretch item. Two requested items were already closed and not taken.

## 2. Steps and rounds

"In" is in-session time: gaps of 300 s or less, plus long agent waits. "Ask" is operator wait. Both come from record timestamps (`cal.py`), with round edges at the closing commit (`log.txt`). All times are UTC, December.

| Step | Round | Start | End | Cal h | In h | Ask h | What ended it |
|---|---|---|---|--:|--:|--:|---|
| Carry-over | draft | 13 06:59 | 07:31 | .53 | .52 | 0 | analyst join |
| | party, repair, adjudication | 07:31 | 10:36 | 3.08 | .95 | 2.13 | 18 escalations adjudicated |
| | elicitation | 10:36 | 11:15 | .65 | .65 | 0 | |
| | adversarial p1, p2 | 11:15 | 11:58 | .71 | .71 | 0 | p2 MET |
| | gate | 11:58 | 13:16 | 1.30 | 1.30 | 0 | PASS `planning-20261213T125123Z` |
| Requirements | author, party, elicitation | 13 13:16 | 17:58 | 4.70 | 2.51 | 2.19 | |
| | p1, p2 | 17:58 | 21:14 | 3.27 | 1.56 | 1.71 | p1 3C/25M; p2 2C/14M, NOT_MET |
| | p3 | 21:14 | 21:53 | .65 | .65 | 0 | capped |
| | ruling + p4 | 21:53 | 23:53 | 2.00 | .85 | 1.15 | CHANGE_APPROACH; p4 NOT_MET, re-capped |
| | p4 CUT | 13 23:53 | 14 23:09 | 23.27 | 1.60 | 20.83 | CUT_SCOPE |
| | p5 | 14 23:09 | 23:29 | .33 | .33 | 0 | DIVERGENT_HARD_BLOCK |
| | p5 CUT + record fixes | 14 23:29 | 15 13:11 | 13.70 | 1.34 | 12.36 | CUT_SCOPE |
| | p6, p6 CUT, p7 | 15 13:11 | 15:09 | 1.97 | 1.88 | 0 | p7 MET |
| Architecture | party, elicitation | 15 15:09 | 17:42 | 2.55 | 2.55 | 0 | |
| | p1, p2, p3 | 17:42 | 20:04 | 2.37 | 2.37 | 0 | p3 MET |
| | changelog + gate | 20:04 | 21:14 | 1.17 | 1.17 | 0 | PASS `planning-20261215T203546Z` |
| Stories | author, party, elicitation | 15 21:14 | 23:41 | 2.45 | 2.45 | 0 | 14 stories |
| | p1 + repair | 23:41 | 16 00:15 | .57 | .57 | 0 | 28 MAJOR, over ceiling |
| | p2 | 16 00:15 | 00:52 | .62 | .62 | 0 | merge refused permanently |
| | test strategy | 00:52 | 01:26 | .57 | .57 | 0 | |
| | wait on restart ruling | 16 01:26 | 17 02:19 | 24.88 | .07 | 24.81 | "restart as p3" |
| | p3 | 17 02:19 | 18 04:36 | 26.28 | .08 | 26.20 | NOT_MET, capped |
| | ruling + repair | 18 04:36 | 19:57 | 15.35 | .71 | 14.64 | CHANGE_APPROACH |
| | p4 | 18 19:57 | 20 22:35 | 50.63 | .65 | 49.98 | NOT_MET (4 blocking) |
| | p4 repair, p5 | 20 22:35 | 23:40 | 1.08 | 1.08 | 0 | DIVERGENT_HARD_BLOCK |
| | rulings, handoffs, p5 repair | 20 23:40 | 22 11:10 | 35.50 | .89 | 4.84 | ceiling 3; rest is excluded handoff idle |
| | p6 | 22 11:10 | 11:36 | .43 | .43 | 0 | NOT_MET (2 CRITICAL) |
| | ruling + repair | 11:36 | 14:41 | 3.08 | .44 | 2.17 | ceiling 4 |
| | p7 + repair | 14:41 | 15:18 | .62 | .59 | .03 | NOT_MET (1C/2M), ceiling 5; p8 not generated |

Per step, lead `segs.jsonl`, in-session = active + agent_wait (gate folded into its step). The s324 and s325 columns are the same query.

| Step | s327 in h (op h) | s325 in h (op h) | s324 in h (op h) | s327 lead calls, model |
|---|---|---|---|---|
| Carry-over | 3.86 (2.13) | 2.91 (0.32) | 3.93 (2.14) | 945 qwen |
| Requirements | 10.25 (38.37) | 4.39 (2.52) | 4.09 (8.42) | 2,892 qwen |
| Architecture | 6.07 (0.00) | 6.23 (8.46) | 6.18 (1.11) | 1,732 qwen |
| Stories (unfinished) | 8.68 (122.67) | 5.66 (2.14) | 9.77 (10.28) | 2,403 qwen + 512 deepseek41 |

## 3. Engine version: confirmed 0.1350.0

- `git show <sha>:.claude/.ai-dlc-version` prints 0.1350.0 at `b3b1dea97`, `45bf74b05`, `b93676f07` and `197c2dfde`.
- The next reconcile commit is `c30c059de`, 12-22 18:31Z.
- No update session ran between 12-13 05:17 and 12-22 17:46. The last pipeline session ended at 16:37.

## 4. Lead sessions

Source: `gaps.py`. Call counts are distinct message ids.

| Session | Span (UTC, Dec) | Calls | Compact summaries | Model | Work |
|---|---|--:|--:|---|---|
| fb59fa3a | 13 06:59 to 14 21:40 | 2,719 | 20 | qwen38flash-m5max | route, carry-over, requirements to p4 |
| 4eb4a9a3 | 14 22:30 to 15 13:52 | 929 | 8 | qwen38flash | requirements p5, p6 |
| 3616ea71 | 15 13:56 to 21 16:43 | 4,615 | 45 | qwen38flash | p7, architecture, stories to p5 |
| 41f7cec6 | 22 10:49 to 13:54 | 252 | 0 | deepseek41 | stories p5 repair, p6 |
| e295338f | 22 14:22 to 16:37 | 324 | 1 | deepseek41 | stories p6 repair, p7 |

`8c57aa05` (12-15 13:55) made no calls.

- **Handoffs:** 5, from the `handoff:` commits (12-14 21:37; 12-15 13:49; 12-21 04:47; 12-22 13:50; 12-22 15:19).
- **Restarts:** 4 `/ai-dlc resume` and 1 `/restart` (12-21).

Update sessions (in-session hours):

| Session | Start (Dec) | In h | Model | PRs, by commit time |
|---|---|--:|---|---|
| 3b0d6a60 | 13 03:15 | .74 | qwen38flash | #1437 |
| fd75c98a | 13 04:22 | .91 | qwen38flash | #1438 |
| a7434904 | 22 17:46 | 2.20 | deepseek41 + sonnet-5-6 | #1439 |
| 5887f9ab | 22 20:06 | .87 | sonnet-5-6 | #1440 |
| 123d82dd | 22 22:19 | .12 | opus-5-6 | #1441, a perf brief and not a pull |
| 5f81c28a | 22 23:09 | .95 | sonnet-5-6 | #1442 to #1444 |
| 27964268 | 23 01:07 | .61 | sonnet-5-6 | #1445 |
| 7b562f0e | 23 02:30 | .71 | opus-5-6 | #1446, #1447 |
| 81b2c807 | 23 03:25 | .73 | deepseek41 | #1448 |
| 6611cc51 | 23 04:10 | .92 | deepseek41 | #1449, #1450 |

## 5. Calendar (250.2 h)

| Bucket | Hours |
|---|--:|
| Pipeline in-session | 31.4 (23.9 active, 7.5 long agent waits) |
| Unanswered AskUserQuestion | 162.0 |
| Other operator-message wait | 1.1 |
| Excluded: handoff idle and between sessions | 55.8 (includes the hours before s327 started and the time update sessions ran) |

Update sessions add 8.8 h in-session, which overlaps the excluded bucket. These figures reconcile with `segs.jsonl` to within 0.2 h.

- **Days with no pipeline work:** 12-19 (0.00 h). 12-17 had 0.09 h. 12-23 had none up to the pin (update sessions only).
- **Four largest events (117 h):**

| Event | Cap or block fired | Answered and resumed | Wait |
|---|---|---|--:|
| Stories p4 capped | 12-18 20:22 | 12-20 22:21 | 49.98 h |
| Four unrelated questions held p3's merge | 12-17 02:20 | 12-18 04:32 (merge 04:36) | 26.20 h |
| p2 merge refused | 12-16 01:26 | 12-17 02:14 | 24.81 h |
| Requirements p4 re-capped | 12-13 23:54 | 12-14 15:55, plus a second question 16:23 to 21:11 | 16.02 h (+4.81) |

The next two are stories p3 capped (14.64 h) and requirements p5 divergent (12.36 h). Eight series or ceiling questions were answered, all Recommended.

## 6. Dec 22 afternoon to Dec 23

- **No sprint pipeline work.** Stories did not advance: 0 commits touch `planning-artifacts` from 12-22 15:21Z to the pin (control: 8 from 10:00 to 15:21).
- **The work was:** 8 sessions, 7.1 h in-session. Seven are pulls (0.1350.0 to 0.1365.0, plus the push-candidate filing #1450).
- **Three commits are project fixes, not sprint work:**
  - `5dcc75091` (#1441) narrows `check-exclusion-importers.sh`.
  - `9cfa543a4` and `5d8dddd0c` (#1443, #1444) fix the `deploy-validate` verdicts.

## 7. Is s327 the joint measurement sprint?

For planning, yes: one engine (0.1350.0) through carry-over, requirements, architecture and stories p1 to p7. Later steps have not run, and resumed stories will be on 0.1365.0 or later, so stories will be split. Confounds:
- **Lead model.** s327 is qwen38flash-m5max, with deepseek41 for stories p6 and p7. s325 was mostly deepseek41 in carry-over and architecture and mostly local in requirements and stories (`leadmodel.csv`).
- **Size.** 14 stories against s325's 10.
- **Difficulty.** The epic is about validator falsifiability. Requirements took 7 passes and stories at least 7. Difficulty against engine behaviour is not separable from one sprint.

## Findings

Dollar figures: the pipeline lead was local, and waiting spends no lead tokens. Every calendar item below is **$0 API**.

**BLOCKER 1: a blocking question froze a join that did not depend on it** (engine 0.1350.0).
- p3 reviewers' last record is 12-17 02:26. The questions went out at 02:20 and were answered 12-18 04:32. They concerned a Base restart step, an `execution_lock` read, retry classes and a rollup tolerance.
- **UPPER BOUND 26.2 h, $0.** The next step was itself an operator ruling, so the real gain is only that it would have been asked a day earlier.
- **Change:** `core/skills/ai-dlc/rule-bodies/rule-11.md:227`. "Dispatch, then ask" covers lanes that have already completed but not a lane still in flight, and the blocking prompt stops the lead from joining it. When a lane is in flight and the question does not hold its join, the question should go out as an ended-turn pending block (same file, `:241-253`), or wait for that join.

**BLOCKER 2: capped series stop the sprint.**
- The eight or so cap and ceiling questions account for about 106 h. That is my sum of 1.15, 16.02, 4.81, 12.36, 14.64, 49.98, 1.42, 3.43 and 2.17. The 14.64 h question also asked for a threshold number.
- All were answered Recommended.
- `grep -c DP-327-` on graph's `pending.md` is 0 (control: `S327` = 164). The 30-minute route (`rule-11.md:245-247`) excludes decisions "a step reserves to the operator", locked requirements and scope. My reading is that this covers cap resolutions; I did not test that against the hook.
- **UPPER BOUND about 106 h, $0.** Changing it means letting a Recommended CHANGE_APPROACH proceed on the timer, or raising or removing the ceiling. That is an operator decision.
- 0.1354.0 touches the capped-series guard only for stray files.

**DEFECT 3: merge-tool refusal.** The p2 round was dead: 24.81 h of waiting plus a redone 15-shard round. 0.1351.0 (BL-1339) fixes it by its CHANGELOG entry; I did not re-run it. No further action beyond confirming it on resumed stories.

**DEFECT 4 (measurement instrument):** `extract.py` books the 11.67 h gap ending in `/restart` (12-21) as handoff `agent_wait`. s327's handoff row therefore reads 13.92 h in-session when about 2.25 h is real. Anyone using `segs.jsonl` or `steps.csv` totals must subtract it. **0 h saved, $0.** The fix is in `docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py:676-687`.

**NOTE:** all 40 answered questions took Recommended, matched on the exact option label. 11 of 31 `AskUserQuestion` calls were errored or denied and are excluded from the answer count.

## Not measured, and whether it was available

- **Why the hook or lead did not use the timed route on any question:** not traced. Transcripts are available.
- **Which findings each round alone caught:** left to the step readers.
- **Dollars for the update sessions' hosted models:** not computed here. `leadmodel.csv` gives s327 pre-step lead at opus $5.29 and sonnet $10.37, lead only. Subagent spend is available in `units.jsonl` and `roll.py`.
- **Whether 12-19 had operator activity elsewhere:** not available from this corpus.
- **Advisor:** my one call was rate-limited, so these readings have had no second review.

Scripts and outputs are in `/private/tmp/claude-501/s/993211726063/scratchpad/timeline.Khmv2E/` (`README.txt`, `cal.py`, `asks.py`, `gaps.py` and their `.out` files).
