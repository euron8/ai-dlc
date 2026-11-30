<!-- reply 2026-11-29T22:40:43.594Z -->

Reading `outcome-a` is done for BL-538, BL-583, BL-846 and BL-397. None of the four can close or LAND: every s324 reading is "did not fall" and none has a value citation. The four drafted `Outcome measured:` paragraphs are in files; I have not pasted them here yet (see the end).

All figures below come from the extraction `out.efQCR6`, which reproduced the control figures in the same runs. Four numbers were not re-derived: s321's 520 of 1,070 idle wakes, s320's 6 of 7 same-class pairs, s323's 0 of 2 same-class pairs, and the 12 s per push the BL-583 entry priced.

**Verdicts**
- **BL-538 (idle lead wakes):** partly. The idle-wake share fell, but the bucket cost did not. It is still PARTIAL.
- **BL-583 (push-suite deletion):** not measurable on s324. The deletion reached graph but is below the resolution of this reading, and the bucket did not fall. It is still PARTIAL.
- **BL-846 (QA class sweep):** the declared effect (a repeat gate-2 pass caused by a missed instance) is not shown. The group cost rose to 2.4 times s320. Three consecutive NEEDS_REWORK pairs give one probable sweep miss, which is too few to call a rate. Still PARTIAL.
- **BL-397 (evidence sections):** the step did not fall. The 0 QA rejects in s324 is by construction, because 0.1199.0 removed that REJECT. Still PARTIAL.

**Engines.** s324 ran on 0.1195.0 or later from its first commit, and its implementation step ran on 0.1235.0 to 0.1281.0 (first record 2026-11-24T16:53Z). That covers 0.968.0 (BL-846), 0.1136.0 and 0.1199.0 (BL-397), 0.1155.0, 0.1163.0 and 0.1181.0 (BL-538), and 0.1221.0 (BL-583, which reached graph at 2026-11-22T04:40Z).

**Scripts.** The group figures come from `roll.py` through a scratch copy with only `STORIES[324]=19` and `FALLBACK[324]=321`. The copy reproduces roll.txt's s324 TOTAL line exactly (142.2 h, API $1,428). `cost_rows.py` was copied with 324 added to its sprint list. Both live under `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-a.vkLjTl`. I did not touch the tree.

**Per-story tables.** Hours are gap-inclusive. The s324 gap includes 74.7 h of operator wait (roll.txt, unreconciled).

Step group implementation plus gate-validation[implementation] (BL-846 and BL-397):

| | s320 | s321 | s322 | s323 | s324 |
|---|---|---|---|---|---|
| stories | 13 | 25 | 8 | 18 | 19 |
| token-equivalent $ (API) | 18.7 (18.7) | 23.1 (23.1) | 25.5 (14.6) | 30.4 (20.7) | 45.0 (25.1) |
| tokens | 80.0M | 67.1M | 80.5M | 93.0M | 147.1M |
| elapsed h (gap) | 1.52 (0.52) | 0.98 (0.30) | 1.63 (0.46) | 0.91 (0.13) | 3.35 (1.83) |
| lead active h, lead $ | 1.00, 9.9 | 0.68, 7.6 | 1.17, 10.9 | 0.78, 9.7 | 1.52, 19.9 |
| subagent active h, subagent $ | 1.67, 8.9 | 1.44, 15.5 | 1.20, 14.6 | 1.83, 20.7 | 1.94, 25.1 |

- **BL-397's before side:** the b244 pin is $29.0 (API $23.1) and 71.4M tokens (control REPRODUCED). The script's rule reads DID NOT FALL at the fallback and both bracket ends ($45.0 and $48.8).
- **Instrument shift:** the older entry lines read s320 at $20.7 and s323 at $31.9. The same rows now read $18.7 and $30.4, so s324 is compared on this instrument alone.

Whole pipeline bucket (BL-538 and BL-583):

| | s321 | s322 | s323 | s324 |
|---|---|---|---|---|
| token-equivalent $ (API) | 86.2 (85.3) | 154.7 (109.9) | 101.4 (74.0) | 118.3 (75.1) |
| tokens | 201.7M | 396.8M | 285.8M | 354.5M |
| elapsed h (gap) | 4.00 (2.07) | 8.15 (3.69) | 4.19 (1.62) | 7.48 (4.38) |
| lead active h, lead $ | 1.94, 20.3 | 4.45, 44.9 | 2.56, 27.4 | 3.10, 43.2 |
| subagent active h, subagent $ | 6.88, 65.9 | 10.90, 109.9 | 5.37, 74.0 | 4.83, 75.1 |

**BL-538: idle lead wakes**

Counted with `idle_wakes_by_role.py` over all 58 s324 lead sessions, less the s323 head of session 64926214. The s322 and s323 controls reproduce in the same run (143 of 538 and 181 of 485).

| | s321 | s322 | s323 | s324 |
|---|---|---|---|---|
| idle wakes | 520 of 1,070 (49%) | 143 of 538 (27%) | 181 of 485 (37%) | 174 of 737 (24%) |
| idle wakes per story | 20.8 | 17.9 | 10.1 | 9.2 |

- The eight largest s324 sessions alone read 155 of 460 (34%).
- Idle wakes from sharded remediators, sharded adversaries and cross agents fell from 62 in s323 (23, 35, 4) to 8 in s324 (5, 3, 0).
- Idle wakes from single adversaries (6 to 29), serial remediators (19 to 31) and interim notices (9 to 22) rose. Ten of the 22 interim wakes are the ops role, which option C did not rewrite.
- Graph's `.claude/team-roles/` at 4a66b7ce2 carries the foreground-job paragraph in 4 role files (the old "background and block" text reads 0 files).
- The per-wake lead cost is available in the transcripts and was not taken.

**BL-583: push suite**

0.1221.0 deleted 64 fixture directories, 50 of them shipping, and graph's fixture set went from 244 to 194.

| graph push outputs (retained floor) | pushes | median fixtures run | median step elapsed | mean step elapsed |
|---|---|---|---|---|
| s324 before the deletion (244) | 6 | 6 | 111.5 s | 157 s |
| s324 after (194), all green | 34 | 5 | 92.5 s | 127 s |

- Dispatched units that name a deleted family: 3 of 80 before, 0 of 258 after.
- I do not attribute the drop from 111.5 s to 92.5 s to the deletion (populations of 6 and 34, different release mix). The 3 of 80 matches the entry's own estimate of about 12 s per push.
- The 40 recovered outputs total 1.46 h of gate steps against 59.0 h of s324 active time.
- Not measurable: the wall clock of the other 73 `git push` calls (113 found with a result), and s323's per-push wall clock, because the `step elapsed` line is absent from s323-era outputs. The 6 pre-deletion pushes are therefore also the only pre-deletion baseline.

**BL-846: QA class sweep (graph 4a66b7ce2, `docs/reviews/s324`)**

| | s320 | s321 | s322 | s323 | s324 |
|---|---|---|---|---|---|
| gate-2 files with a Critical or Important finding that carry `Instances:` | 0 of 21 | 16 of 16 | 7 of 7 | 14 of 14 | 18 of 18 |
| gate-2 passes per story | 2.23 | 1.50 | 1.75 | 1.61 | 2.26 (43 passes) |

- The control `ZZNOPE-8f3a1q` reads 0 paths, against 240 for s324.
- s324 has 3 consecutive NEEDS_REWORK pairs: 1.2 p1 to p2, 5.3 p1 to p2, and 5.3 p4 to p5.
- One probable sweep miss: 1.2 p2 lists the Matic control's stubs that p1's `Instances:` does not. I did not check whether they existed at p1's sha.
- One unresolved: 5.3 p4 to p5, where the same class label covers two different defects.
- Story 5.3 alone carries 6 of the 43 passes.

**BL-397: evidence sections**

`precondition_rejects.py` at 4a66b7ce2 reads s321 1 reject, s322 1, s323 3 (the in-run control) and s324 0 of 43 reports.

**Validator.** The drafts were checked on scratch copies of `docs/backlog.md` with `validate-backlog-receipts.sh <copy> --efficiency-only --root <worktree> --base origin/main`, and I confirmed from the output that it read my copy. I also ran the full pre-push invocation on a copy with all four paragraphs appended, which gave OK rc=0 (a control with the unmodified ledger also gave OK).

- **Unjudged while PARTIAL:** a PARTIAL entry is outside the E1 close population, so appended paragraphs are not judged (0 in the population). I added a scratch `**LANDED (v0.1282.0).**` stamp to exercise the arms.
- **Stamped, no citation:** all four give exactly `NO-VALUE-CITATION` and nothing else. The shape arms pass (sprint, token-equivalent, API, gap-inclusive, per-seat figures, script, before/after, tokens, step binding).
- **Stamped, with a borrowed citation:** the row `docs/analysis/bl583-outside-families-b263.md:74 "six silent-failure redirects"` turns each result to OK. That row is a different entry's evidence, borrowed for the test only.
- **Arm can fire:** seeded mutants give NO-FIGURES, NO-SCRIPT, SHAPE (seat removed) and NO-TOKENS on all four entries. NO-SPRINT fires on BL-583, BL-846 and BL-397. My BL-538 sprint mutant was malformed (it created a `sprint 143` token), so it proves nothing for that entry.
- **BL-846 trap:** it already has an anchored `Outcome measured:` line (s323) and a `Verdict:` line. The validator reads the first of each, so an appended s324 line is not judged. The s324 line must replace or de-anchor the s323 one, as BL-397 did with its bold-form line. I proved this with a variant that removes the old paragraph first.

**Not measured, and whether it was available**
- BL-538 per-wake lead cost: available in the transcripts, not taken.
- BL-397 dev-side channels (`value_observable.py`, `handoff_runs.py`): their runners are pinned to s323, so I did not rerun them for s324. Retargeting them was available.
- BL-846's 5.3 and 1.2 pair classification rests on reading the review files; the first-3000-character verdict heuristic reads 13 NEEDS_REWORK files.
- No timing runs were taken. The s324 transcripts' mixed engines are attributed per pass above.

Files are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-a.vkLjTl`:
- `p538.txt`
- `p583.txt`
- `p846.txt`
- `p397.txt`
- `valsummary.txt`
- `full.out`

[PART 1 of 3 — ask for the next part to get the four paragraphs verbatim in fenced blocks]

<!-- message to team-lead 2026-11-29T22:40:59.571Z -->

outcome-a (BL-538, 583, 846, 397). Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-a.vkLjTl (README.txt; drafts outcome-BL-538/583/846/397.txt there).
Verdicts: none can close or LAND; all four stay PARTIAL.
1. BL-538: idle lead wakes 49% (520/1070, s321, entry's figure) -> 24% (174/737, s324; 9.2/story vs 10.1 s323). Sharded-round idle wakes 62 (s323) -> 8, but single adversary 6->29, serial remediator 19->31, interim 9->22 (10 are ops, not covered by option C). Pipeline bucket per story $86.2 -> $118.3 (s321), did not fall. Partly.
2. BL-846 / BL-397 group (impl + gate[impl]) per story: s320 $18.7/80.0M -> s324 $45.0/147.1M (API $25.1); BL-397 vs b244 pin $29.0/71.4M, rule DID NOT FALL. BL-846: 3 consecutive NEEDS_REWORK gate-2 pairs, 1 probable sweep miss (1.2), Instances 18/18; passes/story 2.26. BL-397: 0 QA rejects of 43, by construction (REJECT removed 0.1199.0).
3. BL-583: deletion (244->194 fixtures) reached graph before s324 work; 3 of 80 pre units were deleted families; push step median 111.5 s (n=6) -> 92.5 s (n=34), not attributable. Bucket $101.4 -> $118.3 did not fall. Not measurable as an effect.
Contradictions/traps: BL-846 already has an anchored `Outcome measured:` + Verdict (s323); validator reads the FIRST, so an appended s324 line is unjudged; replace or de-anchor the old one. PARTIAL entries are outside the E1 close population: judged only with a LANDED stamp (tested on scratch copies): all four give exactly NO-VALUE-CITATION; with a borrowed table-row citation OK; seeded mutants fire NO-FIGURES/NO-SCRIPT/SHAPE/NO-TOKENS (NO-SPRINT on 3; my BL-538 sprint mutant was malformed). Full pre-push invocation on a copy with all four appended: OK rc=0. Instrument now reads s320 $18.7 / s323 $30.4 where older lines say $20.7 / $31.9. No BLOCKER.
Note: RETURN-FORMAT.md says findings.md is denied; I wrote none.

<!-- reply 2026-11-29T22:41:14.387Z -->

I took the s324 readings for BL-538, BL-583, BL-846 and BL-397, and none of them can close or LAND. Every s324 verdict is "did not fall", and none has a value citation, so all four stay PARTIAL.

I wrote each drafted `Outcome measured:` paragraph, with its `Verdict:` line, to its own file. I did not write `findings.md`, because `RETURN-FORMAT.md` says a hook denies that file and asks for the findings in this final reply.

All figures below come from the extraction `out.efQCR6`. Four figures from the backlog entries were not re-derived: s321's 520 of 1,070 idle wakes, s320's 6 of 7 same-class pairs, s323's 0 of 2 same-class pairs, and the 12 s per push BL-583 priced.

**Engines.** s324 ran on 0.1195.0 or later from its first commit. Its implementation step ran on 0.1235.0 to 0.1281.0 (first record 2026-11-24T16:53Z). That covers 0.968.0 (BL-846), 0.1136.0 and 0.1199.0 (BL-397), 0.1155.0, 0.1163.0 and 0.1181.0 (BL-538), and 0.1221.0 (BL-583, installed in graph at 2026-11-22T04:40Z).

**Verdicts.**
- **BL-538 (idle lead wakes):** partly. The idle-wake share fell, but the bucket cost did not.
- **BL-583 (push-suite deletion):** not measurable on s324. The deletion reached graph but is below this reading's resolution, and the bucket did not fall.
- **BL-846 (QA class sweep):** the declared effect is not shown. The group cost rose to 2.4 times s320, and 3 pairs cannot call a rate.
- **BL-397 (evidence sections):** the step did not fall.

**BL-538 detail.** Idle lead wakes went from 49% (520 of 1,070, s321) to 24% (174 of 737, s324). Per story that is 9.2, against 10.1 in s323. Counted with `idle_wakes_by_role.py` over all 58 s324 lead sessions, less the s323 head of session 64926214. The s322 and s323 controls reproduced (143 of 538 and 181 of 485).

| Idle wakes from | s323 | s324 |
|---|---|---|
| sharded remediators, sharded adversaries and cross agents | 62 | 8 |
| single adversaries | 6 | 29 |
| serial remediators | 19 | 31 |
| interim notices | 9 | 22 (10 are the ops role, which option C did not rewrite) |

The pipeline bucket went from $86.2 per story in s321 to $118.3 in s324, so it did not fall.

**Step group (implementation plus gate-validation[implementation]) per story.** This covers BL-846 and BL-397. The group rose to 2.4 times s320.

| | s320 | s323 | s324 |
|---|---|---|---|
| token-equivalent $ (API) | 18.7 (18.7) | 30.4 (20.7) | 45.0 (25.1) |
| tokens | 80.0M | 93.0M | 147.1M |

Against the b244 pin ($29.0, 71.4M tokens), `cost_rows.py` reads DID NOT FALL at the fallback and at both bracket ends. This instrument reads s320 at $18.7 and s323 at $30.4, where older entry lines say $20.7 and $31.9.

- **BL-846:** gate-2 files with a Critical or Important finding that carry `Instances:` were 18 of 18, and gate-2 passes per story were 2.26 (s320 2.23, s323 1.61). There were 3 consecutive NEEDS_REWORK pairs, with one probable sweep miss (story 1.2) and one unresolved (story 5.3).
- **BL-397:** QA rejects citing the precondition were 0 of 43 reports. That zero is by construction, because 0.1199.0 removed the REJECT. The same script reads 3 rejects on s323 as its control.

**BL-583 detail.** The deletion cut graph's fixture set from 244 to 194. Of the units dispatched in graph pushes before the deletion reached graph, 3 of 80 were deleted families, and 0 of 258 after. The median push gate step went from 111.5 s (6 pushes) to 92.5 s (34 pushes), and I do not attribute that drop to the deletion. The pipeline bucket went from $101.4 per story in s323 to $118.3 and did not fall.

**Validator.** I checked the drafts on scratch copies of `docs/backlog.md` with `validate-backlog-receipts.sh <copy> --efficiency-only --root <worktree> --base origin/main`, and confirmed from the output that it read my copy.
- **Appended, unstamped:** appended to a PARTIAL entry, the paragraphs are not judged at all (0 in the close population). To exercise the arms I added a scratch `**LANDED (v0.1282.0).**` stamp.
- **Stamped:** all four give exactly NO-VALUE-CITATION, so the shape arms pass.
- **Borrowed citation:** with the row `docs/analysis/bl583-outside-families-b263.md:74 "six silent-failure redirects"` added, each result turns OK. That row is another entry's evidence, borrowed for the test only.
- **Arm can fire:** seeded mutants gave NO-FIGURES, NO-SCRIPT, SHAPE (seat figure removed) and NO-TOKENS on all four entries, and NO-SPRINT on BL-583, BL-846 and BL-397. My BL-538 sprint mutant was malformed, so NO-SPRINT is unproved there.
- **Full hook invocation:** run on a copy with all four paragraphs appended, it gave OK rc=0, and an unmodified copy gave OK too.
- **BL-846 trap:** it already has an anchored `Outcome measured:` line and a `Verdict:` line (s323), and the validator reads the first of each. An appended s324 line would not be judged. Replace or de-anchor the old one, as BL-397 did with its bold-form line.

**Not measured, and whether it was available.**
- **BL-538:** the per-wake lead cost (context size at each idle wake) is in the transcripts and was available, but I did not take it.
- **BL-397:** the dev-side channels of `value_observable.py` and `handoff_runs.py`, because their runners are pinned to s323. Retargeting them was available.
- **BL-583:** the wall clock of the other 73 `git push` calls (113 found with a result). The s323 per-push wall clock was not recoverable, because s323-era outputs lack the `step elapsed` line.
- **BL-846:** the class labels for pairs 5.3 p1 to p2 and p4 to p5 rest on reading the review files, and I did not check whether story 1.2's missed stubs existed at p1's sha.
- **Timing:** no timing runs were taken, per the standing ruling.

Files are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-a.vkLjTl/`:
- outcome-BL-538.txt
- outcome-BL-583.txt
- outcome-BL-846.txt
- outcome-BL-397.txt
- README.txt
- valsummary.txt
- full.out
