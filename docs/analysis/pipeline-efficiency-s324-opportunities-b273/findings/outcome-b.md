<!-- reply 2026-11-29T22:50:08.915Z -->

## Reader outcome-b, part 1 of 5: summary of all seven entries, then BL-512

**Summary.** I took the s324 reading for all seven entries. I did BL-512, BL-541 item 3 and BL-804 myself, and two forks of me did the other four. Every s324 figure comes from `out.efQCR6` with roll.py patched for s324 (19 stories, `FALLBACK 324->321`). The same scripts, run in the same invocation, give the baseline sprint's figure. Each draft passes the validator in a scratch copy. A malformed variant of each is rejected, and the tree is untouched.

| Entry | What s324 shows | Verdict |
|---|---|---|
| BL-512 (lead paperwork discards) | Lead-caused discards fell to 0 of 42 verdicts, against 6 of 38 before. Discards per verdict did not fall, and gate cost per story rose from 0.50 h to 3.56 h. | Partly |
| BL-541 item 3 (serial join wakes) | Wakes per repair record fell from 4.1 (s319) to 2.1 (s323) to 1.4 (s324). Cap returns on `--complete-repair --dispatch` fell from 22 of 38 to 0 of 18. The four-step planning group did not fall. | Partly |
| BL-804 (`not replayed` re-dispatch) | 24 refusals since the fix, 0 re-dispatches, against a baseline of 1 in 5. | As intended |
| BL-972 (ask holds the lead) | ADJ-DISPATCH is 1 of 69 asks (1.4%), against a bar of 9.5%. | None |
| BL-974 (record-format refusals) | Join-refusal resumes fell from 13 to 7. The target of 2 or fewer is not met, and the clause-2 breach recurred once. | Partly |
| BL-1030 (zero-seat gate-1 skip) | 0 of 10 class (a) seats ran over a records-only delta, and the skip fired on the one case offered. | As intended |
| BL-1166 (pre-reviewer) | Gate-1 passes per story fell from 2.50 to 1.84. Only 0.09 of that fall is attributable, because the fall mostly predates the install. | Partly |

Notes that bind all seven:
- **Engines.** The version carrying each change was installed for every measured part (details per entry below).
- **Validator population.** The E arms judge only entries stamped `**LANDED (v`. All seven are PARTIAL, so I tested in a copy outside the tree with a LANDED stamp added. The copy sits outside the repo, so the STEP-AT-CLOSE and CITE1 arms are not evaluated.
- **Value citation.** A `did not fall` line needs a `Failure caught:` line under `core/skills/ai-dlc/steps/`, or a table row under a Failure caught, Unique or Catch column. BL-512's own catch table has no such column. I confirmed it returns VALUE-NULL.
- **First Verdict field.** BL-512's first `Verdict:` line reads `Verdict: PARTIAL.`, so a close must rename it. With it kept, the validator reports NO-DIRECTION.
- **Scratch scripts to commit.** These are written to the earlier batches' stated methods, and none is committed yet: `wakes.py`, `grp4.py` and `bl804_scan.py` (my scratch dir `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-b.Am5o9R/`), and the forks' scripts in their dirs.

## BL-512 (gate passes discarded for lead paperwork)

The fix is a dispatch-guard arm (0.784.0) that refuses a gate-adjudicator dispatch when a Check 22 waiver is bad. The intended effect was fewer discarded gate passes and a lower per-story cost of the gate-validation steps. The guard shipped long before s324, so it was installed for the whole sprint (engines 0.1195.0 to 0.1281.0).

Verdict: partly. The lead-caused subset went to 0. The cost per story did not fall, and discards per verdict are not lower. It stays PARTIAL, because the entry's own condition is a reading plus value evidence, and the value evidence is b271's s323 catches.

Read with `count_discards.py` at graph 4a66b7ce2 (s324 close, `--win-end 2026-11-29T22:00:00Z`, sprints 317 to 324). Controls: it reproduces s323 at 8/26 and 10/34, the positive control reads 3 of 3, and the impossible token reads 0 against 88 for the present token.

| | before (s317+s318) | s323 | s324 |
|---|---|---|---|
| Lead-caused discards (waiver + other) | 6 of 38 (4 + 2) | 0 of 34 | 0 of 42 |
| Every-gate discards per verdict | 10/38 = 0.263 | 10/34 = 0.294 | 17/42 = 0.405 |
| Implementation | 6/26 | 8/26 | 7/28 = 0.250 |
| Guard refusals of an adjudicator dispatch | s319: 3 | 56 | 4 (0 from Check 22) |

Cost per story, s318 against s324 (roll.py `--seats` and `gate_total.py`, one invocation, control s999 reads 0 lines):

| Every gate step | s318 (13 stories, 6 steps) | s324 (19 stories, 8 steps) |
|---|---|---|
| Gap-inclusive hours | 0.50 (gap 0.17) | 3.56 (gap 2.24) |
| Token-equivalent / API | $7.0 / $7.0 | $37.4 / $18.1 |
| Tokens | 19.0M | 126.2M |
| Lead, active and dollars | 0.34 h, $3.6 | 1.32 h, $19.4 |
| Subagent, active and dollars | 0.42 h, $3.3 | 1.50 h, $18.1 |

- The six steps both sprints share read 0.50 h to 3.48 h, and $7.0 to $36.7.
- `gate[implementation]`, the entry's step, reads 0.21 h to 2.66 h, and $3.7 to $25.3 (API $10.9).
- The lead ran a local model on s324. So the lead's dollars are token-equivalent and its API dollars are $0.0.

Draft to append at the END of the entry:

```
Outcome measured: graph s324 (19 stories, whole sprint on engines 0.1195.0 to 0.1281.0; the dispatch guard's Check 22 arm shipped in 0.784.0 and the b270 counter fix is a script change, so the fix was installed for every gate of the sprint), taken with the scripts this entry already names, `docs/analysis/step-value-b256/bl512/count_discards.py` (graph read in place at 4a66b7ce2, the s324 close, `--win-end 2026-11-29T22:00:00Z`, `--sprints 317` to `324`, every gate including retro; output to be committed as `docs/analysis/step-value-b256/bl512/count_discards.b273.out.txt`) for the discards, and `docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py` with `--seats` plus `docs/analysis/step-value-b256/bl512/gate_total.py` for the per-story cost, over the pinned s324 extraction (EXTRACT_WIN_END=2026-11-29T22:00:00Z, all instrument corrections on; roll.py run from a scratch copy with STORIES 324 = 19 and FALLBACK 324 -> 321 added), s318 and s324 printed in the same invocation so before and after are counted alike. Controls, same invocations: the counter reproduces s323 at 8 of 26 implementation discards and 10 of 34 every-gate, as recorded; POSITIVE CONTROL reads 3 of 3 Check 22 waivers and the impossible token reads 0 against 88 transcript records for the present token; gate_total.py's absent-sprint control s999 reads 0 lines. Lead-caused discards, the entry's own subject: 0 of 42 verdicts on s324 (Check 22 waiver 0, other lead-caused 0) against 6 of 38 before (s317 plus s318: waiver 4, other 2), and 0 on s321, s322 and s323; the guard's own refusals of a gate-adjudicator dispatch read 4 on s324 (3 for a brief with no `Deliverable:` line, 1 for no live OPEN marker, 0 from the Check 22 arm) against 3 on s319. Discards per verdict are NOT lower: every gate 17 of 42 = 0.405 (s323 0.294, before 10 of 38 = 0.263); planning 6 of 8, story 3 of 3, implementation 7 of 28 = 0.250 against 6 of 26 = 0.231 before, sprint-review 1 of 2, retro 0 of 1; all 17 s324 discards class `other` (adjudicator FAILs followed by a later nonce), and no hand reading of their catches was taken. Per story, every gate-validation step, before s318 (13 stories, 6 steps) 0.50 h gap-inclusive (gap 0.17 h), token-equivalent $7.0 (API $7.0), 19.0M tokens, lead active 0.34 h and $3.6, subagent active 0.42 h and $3.3; after s324 (19 stories, 8 steps, adding `gate[handoff]` and `gate[retro]`, 0.08 h and $0.7 together) 3.56 h gap-inclusive (gap 2.24 h), token-equivalent $37.4 (API $18.1), 126.2M tokens, lead active 1.32 h and $19.4, subagent active 1.50 h and $18.1; on the six steps both sprints share, 0.50 h to 3.48 h and token-equivalent $7.0 to $36.7 (API $18.1); on `gate[implementation]`, the entry's Step, 0.21 h to 2.66 h gap-inclusive (gap 1.62 h) and token-equivalent $3.7 to $25.3 (API $10.9, 88.6M tokens); s323 reads 0.83 h and $21.1 (API $11.5) on this extraction. The lead seat ran a local model on s324, so its dollars are token-equivalent and its API dollars are $0.0. The step did not fall: hours, dollars and tokens rose at both seats, and the rise is mostly gap (2.24 of 3.56 h), which the extractor splits between operator wait and agent wait. Value citation, the catch the implementation gate's Check 22 owns, an `escalate_model` story run by a plain `dev` (caught at s323 story 3-2, recorded in this entry): `core/skills/ai-dlc/steps/gate-validation.md:2113 "Failure caught: a subagent run"`; the entry's own catch table `docs/analysis/step-value-b256/bl512/s323-catches.md` has no `Failure caught`, `Unique` or `Catch` column, so the validator's live rule does not accept its rows. Not measured: the catches of the 17 s324 discards (the b271 hand reading was taken on s323 only), the share of the cost rise owed to s324's larger story and gate count, and the split of the gap between operator wait and agent wait.
```

Pair this paragraph with the line `Verdict: gate-validation[implementation] did not fall.` and rename the old `Verdict: PARTIAL.` line.

**Validator** (copy outside the tree, `--efficiency-only --root <worktree> --base origin/main`; output names my copy):
- Paragraph as drafted: `OK ... 1 in the efficiency close population, every one carrying a valid outcome line`.
- Malformed variants, each rejected on its own code: NO-SCRIPT, SHAPE (no subagent seat), NO-DIRECTION (no Verdict line), NO-VALUE-CITATION (citation phrase altered), NO-TOKENS.
- The table-row citation gives VALUE-NULL.

**Not measured.** The catches of the 17 s324 discards were available but not hand-read. The paragraph cites a step-level catch for Check 22. It is not a catch from s324.

[PART 1 of 5 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:50:27.400Z -->

outcome-b done. Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-b.Am5o9R/ (README.txt; paragraphs in outcome-BL-<id>.txt for 512 541 804 972 974 1030 1166).
Verdicts (s324, same scripts, baseline re-run in the same invocation):
- BL-512 partly: lead-caused discards 0/42 vs 6/38 before; discards/verdict not lower (17/42=0.405); gate cost/story 0.50h->3.56h, $7.0->$37.4 (API 7.0->18.1). PARTIAL.
- BL-541 item 3 partly: wakes/repair record 4.1 (s319)->2.1->1.4; cap returns on --complete-repair --dispatch 22/38 -> 0/18; but 45/93 joins still plain --since; 4-step planning group did not fall (1.83h->2.15h, $48.2->$53.3).
- BL-804 as intended: 24 post-fix refusals, 0 re-dispatches vs 1-in-5 before (p~0.005); done condition met, but entry has NO Step: line, so a LANDED close needs one filed a release earlier (STEP-AT-CLOSE).
- BL-972 none: ADJ-DISPATCH 1/69 (1.4%) vs bar 9.5%; Tier-2 hand read owed.
- BL-974 partly: resumes 13->7, target <=2 not met, clause 2 breached once.
- BL-1030 as intended: 0/10 class (a) seats over records-only delta; skip fired on the one case (3-1).
- BL-1166 partly: gate-1 passes/story 2.50->1.84, only 0.09 attributable.
Validator: E arms judge only LANDED entries; tested on scratch copies with a LANDED stamp; all drafts OK, each malformed variant rejected. Caveats: BL-512's catch table has no Catch column (VALUE-NULL), so the paragraph cites a step-file Failure-caught line; BL-512's first 'Verdict: PARTIAL.' line must be renamed at close; 1030/1166 citation (implementation.md:507) is weak. Scratch counters (wakes.py, bl804_scan.py, grp4.py) are uncommitted.

<!-- reply 2026-11-29T22:50:38.473Z -->

All seven outcome readings on s324 are drafted, one paragraph per entry. Each draft passes the validator in a scratch ledger copy outside the repo, and a malformed variant of each is rejected. The tree is untouched. Part 1 of my earlier reply holds the BL-512 detail. The other entries' figures, tables and caveats are in the lead message and the paragraph files, not repeated here.

The efficiency arms of `scripts/validate-backlog-receipts.sh` judge only entries stamped `**LANDED (v`, and all seven are PARTIAL. I tested with a LANDED stamp added in the copy. Because the copy sits outside the repo, the STEP-AT-CLOSE and CITE1 arms were not evaluated.

| Entry | s324 reading | Verdict |
|---|---|---|
| BL-512 | Lead-caused discards 0 of 42 verdicts, against 6 of 38 before. Discards per verdict not lower (17/42 = 0.405). Gate cost per story rose from 0.50 h / $7.0 to 3.56 h / $37.4. | Partly; stays PARTIAL |
| BL-541 item 3 | Wakes per repair record 4.1 (s319), 2.1 (s323), 1.4 (s324). Cap returns on `--complete-repair --dispatch` 22/38, then 2/13, then 0/18, but 45 of 93 joins were still plain `--since`. Four-step planning group did not fall (1.83 h to 2.15 h, $48.2 to $53.3). | Partly |
| BL-804 | 24 post-fix refusals and 0 re-dispatches, against 1 in 5 before. The count now discriminates. The entry's close condition is met. | As intended |
| BL-972 | ADJ-DISPATCH 1 of 69 asks (1.4%), against the 9.5% bar. | None; stays PARTIAL |
| BL-974 | Join-refusal resumes fell from 13 to 7, but the target of 2 or fewer is not met and the clause-2 breach recurred once. | Partly |
| BL-1030 | 0 of 10 class (a) seats over a records-only delta. The skip fired on the one case offered (story 3-1). | As intended |
| BL-1166 | Gate-1 passes per story 2.50 to 1.84. Only 0.09 of the fall is attributable, because it mostly predates the install. | Partly |

Things the lead should know before using the drafts:
- **BL-804 has no `Step:` line in the ledger.** A LANDED close would fire STEP-AT-CLOSE, so a `Step:` line has to be filed a release earlier. The copy test cannot show this arm.
- **BL-512's first `Verdict:` line reads `Verdict: PARTIAL.`** At close it must be renamed to `Reading:`, or the validator reports NO-DIRECTION.
- **BL-512's catch table cannot serve as a value citation.** It has no Failure caught, Unique or Catch column, and the validator returns VALUE-NULL. The draft cites `gate-validation.md:2113` instead. That is a step-level catch for Check 22, not an s324 catch.
- **The BL-972 and BL-1030/1166 value citations are weak.** BL-972 cites the same `gate-validation.md:2113` step-level line. For BL-1030 and BL-1166 I added `implementation.md:507`, a QA false-FAIL catch. It is the only qualifying line I found in `implementation.md`. Rule on whether it is honest enough, or leave the Verdict line off while the entries are PARTIAL.
- **Scratch scripts are not committed.** The BL-541 and BL-804 counters (`wakes.py`, `bl804_scan.py`) re-implement the earlier batches' method and reproduce their controls. For BL-541, `wakes.py` reproduces s323 lead `68cf8de7` exactly (87 calls, 17 joins, 17 wakes) and s319 `62eadbbe` at 20 calls. `bl804_scan.py` reproduces N = 4 to the s323 close and N = 20 for s324.
- **I did not re-derive the fork-produced figures** for BL-972, BL-974, BL-1030 and BL-1166. They come from the fork reports, with the forks' own controls.

Not measured, and available: the hand reading of BL-512's 17 s324 discards, the Tier 2 hand reading for BL-972 (34 `DECIDED_AUTONOMOUS` entries), and whether the pass after each BL-804 refusal was for the same artifact.

Files are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-b.Am5o9R/`. The fork scratch dirs are `ob-fork-a.1Yasu3` and `outcome-b-fork-b.9TTVdB` in the same scratchpad.
- `outcome-BL-512.txt`
- `outcome-BL-541.txt`
- `outcome-BL-804.txt`
- `outcome-BL-972.txt`
- `outcome-BL-974.txt`
- `outcome-BL-1030.txt`
- `outcome-BL-1166.txt`
- `README.txt`
