<!-- reply 2026-11-29T22:32:44.175Z -->

Retro step reader `step-retro`, part 1 of 2. The retro-step cuts decided after s323 are mostly built and in effect for the whole of s324. s324's retro still took 201.2 min of wall.

## Summary
- Engine: the retro scripts and the rewritten `retro.md` shipped in 0.1194.0. s324's first commit ran 0.1195.0 and the retro ran 0.1281.0, so every cut below was installed.
- What worked:
  - The retro document fell from 147.8 KB to 17.5 KB.
  - Spawns fell from 29 to 9, and subagent dollars from $23.65 to $9.61.
  - Lead tool calls fell from 639 to 326, and compactions from 7 to 2.
  - Reads of `retro.md` went from 33 (9 denied) to 15 (none denied).
- What did not work: wall is 201.2 min against s323's 161.6 min. The 60-75 min target was not met.
  - 87.9 min of the 201.2 is operator wait: an 18.4-min pause after a false HARD_BLOCK, a 9.2-min pause for an operator confirmation, a 3.5-min question, and a 56.8-min commentary pause. Without operator time the retro was 113.3 min.
  - Lead-active was 96.3 min.
  - About 45 min went on repairing escalation citations one validator failure at a time.
  - A further 23 min went on four gate-adjudicator passes.
- The retro-open HARD_BLOCK was a false positive caused by a defect in the new `retro-open.sh`, not a true catch (section J).
- Confound: the s324 lead was a local deepseek41 model (17.5 s of thinking per call). s323's lead was qwen38flash (12.1 s per call). Calls fell 49% but lead thinking time fell only 26% (94.8 vs 128.7 min).

## Derivations
- Window: lead transcript 666051b8 from the first `retro.md` Read at 18:38:46Z to 21:59:58Z, which is 201.2 min.
  - Reproduced the s323 phase script on the new corpus: 161.6 min, 642 calls. That is the control.
- Scripts (all under `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-retro.gjvGZL/`, the "step-retro dir" below):
  - `run1.sh` plus the reused `timeline.py`
  - `phases_s324.py`, `phases_s323.py`
  - `stats.py`, `comp.py`, `count2.py`
  - `res.py`, `readers_all.py`
- Dollars: `steps.csv` with `roll.py` prices, at the 1-hour cache-write rate and the 5-minute rate (in parentheses).
- Lead tokens are local models and are not priced.
- `count.py` in the same directory has a bug; do not trust it. `count2.py` replaced it.

## A to C: s324 against earlier sprints (same derivation)
| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Wall, min | 109.5 | 244 | 161.6 | 201.2 |
| Operator wait, min | 45 | 27 | 0.9 | 87.9 |
| Wall without operator, min | 64 | 217 | 160.7 | 113.3 |
| Lead tool calls (timeline) | 259 | 949 | 639 | 326 |
| Compactions in window | 1 | 7 | 7 | 2 |
| Spawns (spawns.jsonl) | 14 | 31 | 29 | 9 |
| Subagent $ | 5.51 (4.25) | 17.71 (14.34) | 23.65 (19.85) | 9.61 (8.43) |
| Advisor consults | 0 | 7 | 12 | 14 (6.2 min direct) |
| Pushes (all executed) | 3 | 7 | 5 | 3, plus 1 inside `retro-close.sh finish` |
| `retro.md` Reads (errors) | 3 (0) | 36 (12) | 33 (9) | 15 (0) |

- s323 dollars are $23.65 on this corpus against the previous report's $23.1; I did not reconcile the $0.5.
- s324 lead model calls from `steps.csv` are 379 deepseek41 (308 retro, 71 gate), against s323's 643.
- s324 pushes: 19:29 backgrounded with the full hook, 20:48 (70.8 s), 20:51 (68.2 s). `finish` then pushes `main` once.
- s324 spawns: 2 analysts, 3 party seats, 4 gate adjudicators. The 8 other spawn-tool calls counted by the timeline include denied re-sends. The seats' first dispatch was denied and re-sent 25 s later.
- s324 operator pauses:
  - 18:40:27 to 18:58:51: false HARD_BLOCK, 18.4 min.
  - 19:57:19 to 20:06:28: operator confirmation of Decision 8, 9.2 min.
  - 20:31:49: Check 9 question, 210 s.
  - 20:52:44 to 21:49:33: commentary, 56.8 min. The reply was "No comments. Proceed."

## Phases of s324 (`phases_s324.py`, total 201.2 min, matches the window)
| Phase | Wall min | Calls | Comment |
|---|--:|--:|---|
| 1 retro-open, false HARD_BLOCK, manual carry | 22.2 | 15 | 18.4 operator |
| 2 gather analyst and 3 seats in parallel | 9.4 | 14 | |
| 3 draft shard and writing the 17.5 KB document | 10.2 | 9 | waiting on the gather analyst |
| 4 dispositions, improvements, rule audit, commits | 3.2 | 26 | |
| 5 prep: advisor, validators, `sprint-status` close | 5.4 | 27 | |
| 6 `gate-run.sh arms` loop, citation repair | 44.6 | 67 | 9.2 operator; 7 arms attempts, 4 ran clean |
| 7 adjudicators x4 plus Check 9 | 23.4 | 39 | 3.5 operator |
| 8 lead gate checks, gate entry, close | 9.4 | 40 | |
| 9 commit, push 1, PR, push 2 | 6.1 | 23 | |
| 10 commentary pause | 56.8 | 1 | operator |
| 11 merge, land, `finish`, 7b and 7d | 10.4 | 65 | `finish` ran about 6 min in the background |

- The gather analyst ran 19.4 min, 98 calls and $3.82. That is the largest single cost and set the critical path through phases 2-3. The party's opus test-architect seat took 7.4 min and $2.43.
- Against s323's phases:

| Part | s323 min | s324 min |
|---|--:|--:|
| Step 1 open | 2.9 | 3.8 without operator |
| Party | 7.3 | 8.8 (9.4 phase) |
| Document drafting | 12.6 | 10.2 |
| Dispositions (4, 4b, 4c) | 40.4 | 3.2 plus phase 5 |
| 5c prep plus gate | 44.9 | 77.4 (64.7 without operator) |
| Commit, push, PR | 12 | 6.1 |
| Post-merge rotation and 7b to 7d | 24.9 | 10.4 |

## I: each decided change, built or not, and measured (s324 vs s323)
| Change | Built? | Measured |
|---|---|---|
| Three party seats | Yes. `retro.md:105`, 0.1194.0. It was "Three seats only" in the new text and 0 hits in the parent. | 3 seats ran, against 9 spawns in s323. Seat cost $2.95 against $3.82, but party wall rose to 8.8 min because the opus test-architect seat took 7.4 min. That predicts the previous report's "wall does not fall while the test architect stays opus". |
| Cut 7-analyst drafting, keep the finding-class shard | Yes. `retro.md:219` keeps the finding-class shard. | 1 shard ($0.30, 1.1 min) against 7 shards ($7.25, 25.7 agent-min). |
| Cut gate[retro] adjudicators, script the checks | Partly. `retro.md:963` adds `retro-artifact-paths`; `retro.md:1001` says "Dispatch ONE adjudicator"; `gates/retro.arms` keeps 9 judgment rows. | 4 adjudicator passes ($2.54, 11.5 agent-min) against 3 ($5.13). `validate-artifact-paths` ran inside the arms (PASS, examined 21,315). It is never named in a lead command, so a bare grep for it reads 0. |
| Cut the 7b bundle | Yes. `retro.md:1297` says "there is no bundle file and no dispatch". | 0 spawns; the lead read the inputs while `finish` ran. |
| Script open, close, mutations, commit, post-merge rotation, one push | Yes. `core/scripts/retro-open.sh`, `retro-close.sh`, `retro-gate.sh`, 0.1194.0. `retro-close.sh:329` is the single push of `main`. | `retro-open.sh` 4 executed calls, `retro-close.sh` 13 executed; the `finish` push is a hook push of its own, a few minutes of wall. |
| Commentary pause after the PR push | Yes. `retro.md:1137-1148` and `--commentary-file`. | Pause started 20:52:44, after the push at 20:51:28. It was not on the push critical path, but 56.8 min of wall went to the operator. |
| Route the steerability audit's recurring FAIL to the engine | Yes, `retro.md:811`. | No recurring FAIL arose, so effect not measured. |
| Fix the contradictory `rm -rf` | Yes. `retro.md:885-888`; the removal is a literal path in `retro-close.sh finish`. | `rm -rf` executed 0 times in s324. The detector finds 5 executed in s323. |
| Cut sprint-ship counters | Yes. The parent had 2 hits for "Sprint-ship" and 0.1194.0 has none. | Nothing to measure. |

The part with no effect is the gate.

## J: the HARD_BLOCK at retro open
- **What happened.** The exit-3 "conflict" was a false positive.
  - The consumer working tree held a modified tracked file, `_bmad-output/pipeline-continuation-log.md`.
  - `git checkout main` and `git checkout -b ai-dlc/retro/sprint-324 origin/main` both printed "local changes would be overwritten... Aborting".
  - `retro-open.sh` has no `set -e` and no clean-tree check. The captured output is `retro-open.out` in graph's session scratchpad (`/private/tmp/claude-501/-Users-n8-git-graph/666051b8-2c10-44a4-9995-92e2778e6991/scratchpad/`).
  - The script then ran `git cherry-pick` on the sprint branch itself. The first carried commit, `82c2c8111`, was already there and so was empty, and the script reported `CARRY: HARD_BLOCK conflict`.
- **Proof.** After the lead committed the dirty file (`c3e9dadf0`) and replayed the carry by hand, there were 35 PICKED lines, 0 SKIPPED_EMPTY and 0 CONFLICT. That includes `82c2c8111`. The 35 matches the number of commits not on main. Both counts come from the same output.
- **The lead's own diagnosis was wrong.** The lead filed an escalation saying the pick was empty "because the content is already on trunk via the squash". `git show 53f4d670b:…/sprint-pr-merge.txt` returns "not in 53f4d670b", so that is false.
- **Cost.** 21.4 min: 3 min of lead work, a pause flag set at 18:40:27 as the step text requires, and 18.4 min of operator wait. The operator answered "Take recommended option".
  - s323's inline step took 2.9 min. s322's real carry block took 8.2 min.
  - The old inline text had the same unguarded checkouts, but the lead saw the output live.
- **Fix.** `retro-open.sh:23-27` should stop on a failed checkout. It should also refuse or commit tracked dirt before cutting the branch. Either one removes 21 min and one HARD_BLOCK entry. Which was cheaper is not measured.

[PART 1 of 2 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:33:35.777Z -->

step-retro summary. Scratch dir: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-retro.gjvGZL
Retro cuts from 0.1194.0 are mostly built and were installed for all of s324. s324 retro wall 201.2 min (11-29 window 18:38:46-21:59:58Z) vs s323 161.6 (control reproduced); 87.9 min is operator wait, 113.3 without; lead-active 96.3. Calls 326 vs 639, compactions 2 vs 7, spawns 9 vs 29, subagent $9.61 vs $23.65 (1h; 5m 8.43 vs 19.85), doc 17.5 KB vs 147.8 KB. Target 60-75 min not met.
Top findings: (1) CONTRADICTS the timeline reader: the retro-open HARD_BLOCK was a FALSE POSITIVE. Dirty tracked file made both checkouts fail, retro-open.sh has no set -e, so the pick ran on the sprint branch (empty). After committing the dirt, the manual replay gave 35 PICKED incl 82c2c8111, 0 SKIPPED_EMPTY, 0 CONFLICT. Cost 21.4 min (18.4 operator). (2) Check 2a reports one escalation per arms run: 7 arms attempts, 44.6 min (9.2 op). (3) Gate adjudicator not cut, only reduced to one, but ran 4 passes (23.4 min); gather analyst 19.4 min $3.82 is critical path. Your 11-20/11-26 retro-segment note is right and was used.

<!-- reply 2026-11-29T22:34:13.537Z -->

# step-retro findings (graph sprint 324 retro, against s321 to s323)

## Summary
- The retro decisions from the previous report are mostly built. They shipped in release 0.1194.0 (commit 809921d2b) as `core/scripts/retro-open.sh`, `retro-gate.sh`, `retro-close.sh` and a rewritten `retro.md`.
- s324 ran on 0.1195.0 from its first commit and its retro ran on 0.1281.0, so every cut was installed for the whole sprint.
- What worked:
  - The retro document fell from 147.8 KB to 17.5 KB.
  - Spawns fell from 29 to 9.
  - Subagent dollars fell from $23.65 to $9.61.
  - Lead tool calls fell from 639 to 326.
  - Compactions fell from 7 to 2.
  - Reads of `retro.md` went from 33 (9 denied) to 15 (none denied).
- What did not work: wall time was 201.2 min against s323's 161.6 min. The 60 to 75 min target was not met.
  - 87.9 min of the 201.2 is operator wait. Without it the retro took 113.3 min.
  - Lead-active time was 96.3 min.
- The biggest time sinks were:
  - the gate-arms repair loop (44.6 min)
  - four gate-adjudicator passes (23.4 min)
  - the false HARD_BLOCK at retro open (21.4 min)
  - the 19.4-min gather analyst on the critical path
- **Contradiction with the timeline reader's input.** The retro-open HARD_BLOCK was a false positive caused by a defect in the new script. It was not an empty pick that was already on main (section J).
- The timeline reader's note about the 11-20 and 11-26 "retro" segments is correct. I used the 11-29 window only. `steps.csv` s324 retro elapsed (9.18 h) and operator wait (7.44 h) include those other segments and must not be used.
- Confound: the s324 lead was the local deepseek41 model, at 17.5 s of thinking per call. s323's lead was qwen38flash, at 12.1 s per call. Calls fell 49% but thinking time fell only 26% (94.8 vs 128.7 min).

## Method and derivations
- **Window:** lead transcript `666051b8-2c10-44a4-9995-92e2778e6991`, from the first `retro.md` Read at 18:38:46Z to 21:59:58Z, which is 201.2 min.
- **Control:** `phases_s323.py` rerun on the new corpus reproduces 161.6 min and 642 calls.
- **Scripts**, all in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-retro.gjvGZL/` ("the step-retro dir"):
  - `run1.sh`, with the reused `docs/analysis/pipeline-efficiency-s323-opportunities-b261/steps/retro/timeline.py`, writes `tl_s321.tsv` to `tl_s324.tsv`.
  - `phases_s324.py` writes `phases_s324.out`.
  - `phases_s323.py` (reused) writes `phases_s323.out`.
  - `stats.py` writes `stats.out`.
  - `comp.py` counts compactions.
  - `count2.py` counts executed pattern hits. `count.py` is buggy; ignore it.
  - `res.py` prints tool results by time.
  - `readers_all.py` (a copy with its path retargeted) writes `readers.out`.
  - `tail.py` writes `tail.out`.
- **Dollars:** `out.efQCR6/steps.csv` `sub_*` columns with `roll.py` prices. The 1-hour cache-write rate is `roll.py`'s own; the 5-minute rate is 1.25 times input. Lead models are local and not priced.
- **Not reproduced from a script file:** the `steps.csv` dollar split and the spawns list were run inline; the formulas are given here.
- **s324 spawns** (`spawns.jsonl`):

| Spawn | Role | Time | Calls | Cost |
|---|---|--:|--:|--:|
| 4a gather | analyst | 19.4 min | 98 | $3.82 |
| Draft shard | analyst | 1.1 min | | $0.30 |
| Test architect (opus) | seat | 7.4 min | | $2.43 |
| QA | seat | | | $0.18 |
| Dev | seat | | | $0.34 |
| 4 gate adjudicators | gate-adjudicator | 11.5 agent-min total | | $2.54 |

  - Total $9.61.
  - s323 on this corpus is $23.65, against $23.1 in the previous report. I did not reconcile the $0.5.

## A to C: s324 against earlier sprints (same derivation)
| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Wall, min | 109.5 | 244 | 161.6 | 201.2 |
| Operator wait, min | 45 | 27 | 0.9 | 87.9 |
| Wall without operator, min | 64 | 217 | 160.7 | 113.3 |
| Lead tool calls (timeline) | 259 | 949 | 639 | 326 |
| Lead model calls (`steps.csv`) | 171 | 898 | 643 | 379 |
| Compactions in window | 1 | 7 | 7 | 2 |
| Spawns | 14 | 31 | 29 | 9 |
| Subagent $ at the 1-hour rate (5-minute) | 5.51 (4.25) | 17.71 (14.34) | 23.65 (19.85) | 9.61 (8.43) |
| Advisor consults | 0 | 7 | 12 | 14 |

- The s324 advisor consults took 6.2 min of direct time; s323's took 5.1 min.
- s324 compactions were at 20:20:03 (during the adjudicator wait) and 21:47:49 (during the commentary pause). The second was followed by 7 re-read calls.
- s323 pushes: 5, including 453 s, 132 s and 180 s hook runs.
- s324 pushes on the lead side: 3. These were a backgrounded push with the full hook at 19:29, then 70.8 s at 20:48 and 68.2 s at 20:51. `retro-close.sh finish` then does one `main` push (`retro-close.sh:329`).

### s324 phases (`phases_s324.py`, total 201.2 min)
| Phase | Wall min | Note |
|---|--:|---|
| 1 retro-open and the false HARD_BLOCK | 22.2 | 18.4 operator |
| 2 gather analyst and 3 seats in parallel | 9.4 | |
| 3 draft shard and writing the document | 10.2 | waiting on the gather analyst |
| 4 dispositions | 3.2 | |
| 5 prep for the gate | 5.4 | |
| 6 `gate-run.sh arms` loop | 44.6 | 9.2 operator |
| 7 adjudicators and Check 9 | 23.4 | 3.5 operator |
| 8 lead gate checks and entry | 9.4 | |
| 9 commit, push, PR | 6.1 | |
| 10 commentary pause | 56.8 | operator |
| 11 merge, land, `finish`, 7b and 7d | 10.4 | `finish` ran about 6 min in the background |

- s323's equivalents were 2.9 (open), 7.3 (party), 12.6 (drafting), 40.4 (dispositions), 9.4 plus 35.5 (gate prep and gate), 31.4 (commit, push, PR; sum of its 6a to 6d phases), 6.7 (post-merge rotation) and 13.8 (7b to 7d).
- The 4a gather analyst is on the critical path. The seats ended at 19:10, the gather analyst at 19:20:55, and the lead's dispositions began at 19:20:33.

## I: each decided change, built or not, and the s324 figure against s323
| Change | Built (file:line, release) | s324 against s323 |
|---|---|---|
| Three party seats | Yes. `retro.md:105` "Three seats only", 0.1194.0 (0 hits in the parent). | 3 seats against 9 seat spawns. Seat cost $2.95 against $3.82. Party wall rose to 8.8 min against 7.3, because the opus test-architect seat took 7.4 min. That is what the previous report predicted. |
| Cut 7-analyst drafting, keep the finding-class shard | Yes. `retro.md:219`. | 1 shard ($0.30, 1.1 min) against 7 shards ($7.25, 25.7 agent-min). Document 17.5 KB against 147.8 KB. |
| Cut gate[retro] adjudicators, script the checks, add `validate-artifact-paths` | Partly. `retro.md:963` and `retro-gate.sh:116` add the artifact-paths arm. `retro.md:1001` says "Dispatch ONE adjudicator". `gates/retro.arms` keeps 9 judgment rows. | 4 adjudicator spawns ($2.54, 11.5 agent-min) against 3 ($5.13). The artifact-paths arm ran inside the arms and passed (examined 21,315). The lead never names it in a command, so a bare grep for it reads 0. |
| Cut the 7b bundle | Yes. `retro.md:1297`: "no bundle file and no dispatch". | 0 spawns. The lead read the inputs while `finish` ran. |
| Script open, close, mutations, commit, post-merge rotation into one push | Yes. `retro-open.sh`, `retro-close.sh`, `retro-gate.sh`, 0.1194.0. | `retro-open.sh` ran 4 times, `retro-close.sh` 13 executed calls. `finish` took about 6 min in the background. |
| Operator commentary pause after the PR push | Yes. `retro.md:1137-1148` and `--commentary-file`. | The pause began at 20:52:44, after the push at 20:51:28. It was 56.8 min of operator wait. The reply was "No comments. Proceed." |
| Steerability audit's recurring FAIL routed to the engine | Yes. `retro.md:811`. | No recurring FAIL arose; effect not measured. |
| Fix the contradictory `rm -rf` | Yes. `retro.md:885-888`; `finish` removes a literal path. | `rm -rf` executed 0 times in s324. The same detector finds 5 in s323. |
| Cut sprint-ship counters | Yes. The parent had 2 "Sprint-ship" hits; 0.1194.0 has none. | Nothing to measure. |
| BL-1189's retro items (late-step scripts) | Yes, as the three scripts above. | See the rows above. |
| Section 8 row 8: 161.6 min to about 60 to 75 min | Not met. | 201.2 min; 113.3 without operator time. |

- **Detector controls:** `count2.py` finds `gate-run.sh arms` 7 times in s324 and 0 in s323. It finds `rm -rf` 0 times in s324 and 5 times in s323.

## J: the HARD_BLOCK at retro open
- **What refused.** `retro-open.sh` exited 3 with `CARRY: HARD_BLOCK conflict`.
- **Mechanism.**
  - graph's tracked `_bmad-output/pipeline-continuation-log.md` was modified.
  - `git checkout main` and `git checkout -b ai-dlc/retro/sprint-324 origin/main` both printed "local changes would be overwritten ... Aborting". This is in graph's session scratchpad `retro-open.out`.
  - `retro-open.sh` has no `set -e` and no clean-tree check, so it carried on and ran `git cherry-pick` on the sprint branch itself.
  - The first carried commit, `82c2c8111`, was already in HEAD, so that pick was empty. The script reported it as a conflict.
- **Proof it was not a true carry conflict.**
  - The lead committed the dirty file (`c3e9dadf0`) and replayed the carry by hand.
  - `res.py` on that call shows 35 PICKED, 0 SKIPPED_EMPTY and 0 CONFLICT. `82c2c8111` was PICKED. The 35 equals the number of commits not on main.
  - The lead's filed cause ("already on trunk via the squash `53f4d670b`") is false. `git show 53f4d670b:_bmad-output/implementation-artifacts/s324/sprint-pr-merge.txt` fails because the path is not in the squash.
- **Cost.** 21.4 min (18:38:52 to 19:00:18): about 3 min of lead work and an 18.4-min operator pause. The lead set the pause flag at 18:40:27 as `retro.md` requires. The operator answered "Take recommended option".
  - s323's step 1 took 2.9 min, and s322's took 8.2 min (a real carry block).
- **Verdict: DEFECT of the scripted open, not a true catch.** The old inline text had the same unguarded checkouts, but the lead could see the failure output live.
- **Fix.** `retro-open.sh` should stop on a failed checkout and commit or refuse tracked dirt before cutting the branch. Upper bound: about 21 min and one Tier 1 entry per occurrence.

## K: what the retro produced, and who reads it
- **Outputs.**
  - The retro document, 17.5 KB (s323: 147.8 KB, s322: 139.1 KB).
  - The party transcript, 36.9 KB (s323: 74.4 KB).
  - 18 party findings (s323: 34) and 11 improvements.
  - 18 distinct `PC-S324-*` ids in the push-candidate ledger. Eight of them correspond to retro improvements 1 to 7 and 10.
  - 9 `CO-S325-*` carry candidates.
  - A handoff prompt listing 8 carry-over items, 4 push candidates and 2 carve-outs.
  - A commentary file.
- **Readers.** `readers_all.py` counted executed calls and excluded the writing session. The previous retro's outputs were read in s324 as follows:

| Output | Reads in s324 | Sessions |
|---|--:|---|
| s323 retro document | 6 | 2 of 57 other lead sessions (one is the requirements context-digest brief) |
| s323 next-inputs bundle | 5 | 2 |
| s323 party transcript | 3 | 2 |
| push-candidate-ledger | 412 | across s324 sessions |

  - **Control:** with no exclusion, the retro session itself adds 24 hits on the retro document.
  - The S322 and S323 lines in `readers.out` excluded the wrong session and are not comparable. The previous report's figures stand: s323 had 5 hits and s322 had 4.
- **Cannot be measured:** s325 does not exist, so readers of s324's own outputs cannot be counted.
- **Outputs with almost no reader:** the party transcript, and the retro document beyond line citations.

## L: new opportunities (upper bounds, overlapping)
1. **DEFECT: Check 2a reports one failing escalation per arms run.**
   - The validator reports one RESOLVED escalation per run. The REMEDY lines named S324-14, then S324-41.
   - The loop took 7 arms attempts at about 2 min each, with hand fixes between. That is 44.6 min of wall, 9.2 of it operator.
   - Fix: list every failure at once, and run Check 2a where the RESOLVED line is written. BL-1190 owns the pre-gate repair.
   - Upper bound: about 30 min.
2. **DEFECT: the false HARD_BLOCK at open (J).** Upper bound 21 min, 18.4 of it operator.
3. **The 4a gather analyst is the critical path.**
   - It took 19.4 min, 98 calls and $3.82. The seats ended at 19:10 and the lead had no disposition work until 19:20:33.
   - Start it during deploy-validate's operator pause (18:29 to 18:38), or script the tables.
   - Upper bound: about 10 min and up to $3.82.
4. **Check 9 surfaced late.**
   - Four shipped UI deviations needed a verified operator acceptance. The retro caught them, forcing 4 adjudicator passes and an operator question at 20:31.
   - Capture the deviation acceptance when the deviation ships.
   - Upper bound: about 15 min and about $2.
5. **The commentary pause took 56.8 min of operator wait for "No comments".** In s323 it took 52 s.
   - Option: merge at push time and take commentary as the existing post-close amendment, or bound the wait.
   - This is the operator's decision. Upper bound: 57 min of wall.
6. **`finish` polling.** `finish` ran about 6 min in the background while the lead polled 23 times (21:54 to 21:58). One wait call would do. Upper bound: about 20 calls, no wall.
7. **Compactions during waits.** The compactions at 20:20 and 21:47 cost about 17 re-read calls, roughly 4 min.
8. **Advisor consults.** There were 14, using 6.2 min of direct time. I did not measure whether any changed an action.
9. **The retro document.** The draft shard plus the Step 3 write took 10.2 min. The document is read mainly by validators, so it could be rendered from sprint records.
- **Challenge to the status quo.** Could the retro run beside deploy-validate? The gather, the seats and the draft need only sprint artifacts (about 19 min). The branch cut needs the merged trunk. This is a hypothesis; I did not test it.

## Not measured, and whether it was available
- Per-arm duration inside `gate-run.sh arms`. It was backgrounded; the task outputs exist but I did not open them.
- The hook duration of the 19:29 backgrounded push (`retro-push.out`, available) and of `finish`'s `main` push.
- Lead dollars. The leads are local models; token counts are in `steps.csv` and were not priced.
- Whether the engine pull consumes the push-candidate ledger. It is not visible from graph.
- Phase tables for s321 and s322. `tl_s321.tsv` and `tl_s322.tsv` are built but not tabulated.
- Which of `retro.md` and graph's `overrides/steps__retro__*` the lead obeyed. The lead read `.claude/skills/ai-dlc/steps/retro.md`; I did not diff the overrides.

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-retro.gjvGZL` (scripts and outputs above; `README.md` names each).

I wrote `README.md` there. A write of `findings.md` was denied by a hook, so this reply holds the full findings.
