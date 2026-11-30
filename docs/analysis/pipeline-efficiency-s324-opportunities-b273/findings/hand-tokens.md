<!-- reply 2026-11-29T22:32:33.585Z -->

Part 1 of 2: summary, subagent dollars and tokens, and first-request context. Part 2 covers what was built, where the money is now, the lead's tokens, always-loaded bytes, new opportunities, and what was not measured.

**Summary**
- s324 subagents cost $1,436 at the 5-minute cache-write rate and $1,700 at the 1-hour rate (`roll.txt`, unreconciled: $1,428). s323 was $1,335 and $1,585 on the same pricing, so cost rose 7.6%.
- s324 had 1,412 spawns against 1,147 and 14 stories against 18, so cost per story rose from $74 to $103. Cost per spawn fell 12% ($1.16 to $1.02).
- The fixed first-request context fell from 37.3K to 30.6K tokens per spawn (-18%), and its dollar share from 28% to 25%.
- The project-instructions block is now carried by 175 spawns instead of 804. Its cost fell from $131.6 to $19.9. The dev seats still carry it.
- The saving is mostly given back. Since 0.1190 the role file is embedded in every spawn's system prompt, which costs about $117 per sprint at s324 volumes. Adversary's first request grew from 25.1K to 35.5K tokens.
- Nine roles still load the skills list, about 9.5 to 10.8K tokens per spawn. Disallowing the Skill tool for them is worth up to $125.5. Adding "Skill" to the disallow list for the six roles that never used it is worth up to $62.7.
- Enabling the 1-hour cache for subagents is a net loss, +$211 in s323 and +$237 in s324. The previous report's $63 row ignored the premium on all writes.
- The opus share rose from 44% to 48% of calls because of seat mix. No role's model binding changed (0 differences between `a9b015557` and `4a66b7ce2`).

Scripts and tables are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ/`.
- `extract_spawn.py` and `lib.py` are the s323 hand's scripts, re-pointed at `out.efQCR6`.
- `t1.py` is totals by role, step and model. `t2.py` and `t4.py` are first-request context by role and engine epoch.
- `t3.py` is top cells, top spawns and unproductive spawns. `t5.py` is the skills-list estimate. `t7.py` is cache expiry and the 1-hour tier.
- `t8.py` is the fixed-context dollars. `t9.py`, `t10.py`, `t11.py` and `t12.py` are Reads. `t13.py` is lead context. `t14.py` and `t15.py` are the embedded role contract. `t16.py` is sibling cache hits.
- Outputs are `t1.out`, `t2.out` and `t3.out`; the others print to the terminal.

**Method and controls**
- Basis: 1,147 s323 and 1,412 s324 subagent transcripts, extracted by `extract_spawn.py` from `out.efQCR6/spawns.jsonl`. Prices are `lib.py`'s (the `roll.py` prices). The 5-minute rate is 1.25x input.
- Cache writes: every subagent write in both sprints is 5-minute tier, with 0 one-hour tokens (`calls[6]` summed). So "tiered" equals "5-minute" and one pricing covers both sprints.
- Control on the extractor: s323 recomputes to $1,332.0 tiered (`roll_cachewrite.txt`) against my $1,335.2. The fixed-context figure of $370.8 matches the CHANGELOG's restated figure for s323 exactly.
- Calls counted by message id: sonnet 19,255 and opus 17,732, against `roll.txt`'s 19,139 and 17,650.
- Bytes per token is 2.5, assumed.
- Stories: 18 in s323 (the previous report). In s324 I counted 14 distinct `dev/sprint-324/story-*` branches in graph, with a control of 0 for `sprint-999`. The sprint-review fix branches are not stories.

**1. Totals, s323 and s324**

| | s323 | s324 |
|---|--:|--:|
| Spawns / calls | 1,147 / 32,218 | 1,412 / 36,987 |
| Calls per spawn | 28.1 | 26.2 |
| Spawns per story | 63.7 | 100.9 |
| Input / cache-write / cache-read / output (M tokens) | 0.1 / 121.0 / 3,167 / 20.1 | 0.1 / 121.5 / 3,255 / 23.6 |
| Cache-read share of all input | 96.3% | 96.4% |
| $ split at the 1-hour rate (in / write / read / out) | 0.2 / 666 / 633 / 285 | 0.2 / 705 / 651 / 344 |
| $ at the 1-hour rate | 1,585.0 | 1,700.5 |
| $ at the 5-minute rate | 1,335.2 | 1,436.1 |
| $ per spawn at the 5-minute rate | 1.16 | 1.02 |
| $ per story at the 5-minute rate | 74.2 | 102.6 |
| Sonnet: spawns / calls / $5m | 797 / 17,962 / 632.5 | 950 / 19,255 / 566.8 |
| Opus: spawns / calls / $5m | 334 / 14,215 / 702.7 | 462 / 17,732 / 869.3 |

Opus is now 60.5% of dollars at the 5-minute rate, against 52.6% in s323.

**By role** (spawns / calls / $ at the 5-minute rate; the 1-hour rate is about 1.19x):

| Role | s323 | s324 |
|---|--:|--:|
| adversary | 149 / 5,985 / 267.7 | 234 / 7,629 / 359.3 |
| remediator | 258 / 6,419 / 258.1 | 387 / 7,762 / 228.7 |
| architect | 76 / 2,647 / 124.5 | 90 / 3,195 / 146.2 |
| dev-escalated | 13 / 1,516 / 105.9 | 17 / 2,215 / 150.2 |
| tea | 66 / 2,092 / 100.2 | 77 / 2,199 / 91.7 |
| dev | 114 / 2,509 / 93.1 | 116 / 2,286 / 90.1 |
| qa | 99 / 2,907 / 98.6 | 137 / 3,047 / 70.9 |
| gate-adjudicator | 168 / 3,262 / 76.7 | 74 / 2,560 / 65.8 |
| code-reviewer-escalated | 24 / 1,377 / 70.1 | 20 / 1,246 / 54.1 |
| ops | 17 / 464 / 22.1 | 18 / 1,009 / 50.3 |
| code-reviewer | 58 / 1,162 / 37.3 | 75 / 1,172 / 24.2 |
| pm | 34 / 454 / 15.2 | 46 / 741 / 23.8 |

**By step** (spawns / $ at the 5-minute rate):

| Step | s323 | s324 |
|---|--:|--:|
| stories-test-strategy | 243 / 271.5 | 461 / 388.4 |
| gate-validation | 247 / 204.9 | 400 / 343.0 |
| implementation | 118 / 203.3 | 154 / 271.3 |
| requirements | 177 / 193.8 | 89 / 105.8 |
| architecture | 60 / 108.3 | 145 / 183.1 |
| carry-over-evaluation | 84 / 141.6 | 107 / 77.0 |
| sprint-review | 158 / 173.9 | 5 / 1.1 |
| deploy-validate | 13 / 16.2 | 10 / 31.0 |
| pre-step | 18 / 4.2 | 31 / 23.9 |
| retro | 26 / 15.3 | 7 / 8.0 |

Sprint-review fell from 158 spawns to 5, while stories-test-strategy and gate-validation roughly doubled. The mix moved; it is not one saving.

**2. Fixed first-request context** (input plus cache-write plus cache-read of call 1)

Median tokens by role, with the project-block share in the s323 column. The E2+ column is every spawn from 2026-11-22T17:44Z (the 0.1230 pull) onward; the E1 column is the stretch before that.

| Role | s323 | s324 E1 (n) | s324 E2+ (n) |
|---|--:|--:|--:|
| remediator | 43.9K (100% carry the block) | 32.9K (45) | 32.7K (342) |
| adversary | 25.1K (0%) | 37.6K (17) | 35.5K (217) |
| qa | 44.1K (100%) | none | 24.8K (135) |
| dev | 44.0K (100%) | 51.4K (8, 100%) | 48.9K (106, 100%) |
| architect | 43.7K (100%) | 29.8K (8) | 28.8K (82) |
| tea | 43.5K (100%) | 26.4K (8) | 25.4K (69) |
| code-reviewer | 44.3K (100%) | none | 23.4K (74) |
| gate-adjudicator | 23.6K (0%) | none | 16.7K (74) |
| sm | 45.2K (100%) | none | 13.0K (40) |
| ops | 43.3K (100%) | 14.5K (3) | 14.5K (15) |
| code-reviewer-escalated | 44.3K (100%) | none | 13.4K (20) |

Two moments split s324 (`t2.py`, `t4.py`):
- **Role keys installed.** Graph's `.claude/settings.json` gained `omitClaudeMd` for 16 roles and `disallowedTools` for 14 in graph commit `63c4a2607` (0.1193.0 to 0.1194.0 pull, 2026-11-20 19:58 EST). Before it, 20 s324 spawns (E0, $9.7) ran with the project block (95%). Control: `a9b015557` carried 4 `omitClaudeMd` and 0 `disallowedTools`; `b00756c1e` carried 16 and 14.
- **Graph `CLAUDE.md` shrink.** Commit `885f53e83` (#1341, 2026-11-20 06:38 EST) took `CLAUDE.md` from 21,850 B to 10,249 B (10,205 B at close). The block a dev seat loads fell from 48,820 B to a median of 33,875 B. That equals 10,205 + 6,147 (two rule files) + 17,467 (graph's `MEMORY.md`) = 33,819 B, so the block is derived, not guessed.

What the first requests read, before and after, by direct byte counts:
- Tools definition: 18.2 KB unrestricted. Roles with "Agent" disallowed are 12.8 KB. Roles with "Skill, Agent" disallowed are 11.0 to 11.8 KB.
- Skills list and env, the residual not visible in the shape: about 30 KB in the nine roles that do not disallow Skill, and 4.4 to 7.2 KB in the roles that do.
- The residual is 30.1 to 33.3 KB for adversary, architect, dev, dev-escalated, pm-escalated, remediator, tea, pm and analyst. It is 4.4 to 7.2 KB for qa, code-reviewer, code-reviewer-escalated, gate-adjudicator, sm, ops and pre-reviewer.
- The headless test (17,027 to 8,583 tokens) is borne out: sm drops from 45.2K to 13.0K, ops from 43.3K to 14.5K, and code-reviewer-escalated from 44.3K to 13.4K, even after adding an embedded role contract of 5 to 15K tokens.

**Fixed-context dollars** (first-request tokens times the write rate plus later calls at the read rate, `t8.py`):

| | s323 | s324 |
|---|--:|--:|
| At the 5-minute rate | $370.8 of 1,335.2 (28%) | $361.4 of 1,436.1 (25%) |
| At the 1-hour rate | $452.3 of 1,585.0 (29%) | $448.0 of 1,700.5 (26%) |
| Per spawn at the 5-minute rate | $0.323 | $0.256 (-21%) |
| Project block (spawns / $ at 5-minute) | 804 / $131.6 | 175 / $19.9 |

The s324 spawns that still carry the block are dev 116, general-purpose 37, dev-escalated 17, plus 5 others. Median block 33,875 B.

[PART 1 of 2 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:34:06.180Z -->

hand-tokens: s324 subagents $1,436 (5m rate; $1,700 at 1h; roll.txt $1,428) vs s323 $1,335/$1,585: +7.6%. 1,412 spawns vs 1,147; 14 stories vs 18 -> $/story 74 -> 103; $/spawn 1.16 -> 1.02. All writes are 5m tier in both sprints, so one pricing.
Top findings: (1) Project block 804 -> 175 spawns ($131.6 -> $19.9), role keys installed in graph 11-20 19:58 EST (63c4a2607); but role contract embedded in system prompt since 0.1190 costs $117.5 and gave most of it back: fixed context $370.8 -> $361.4 total (-21% per spawn). (2) 9 roles still load the ~30 KB skills list (Skill not disallowed): up to $125.5; six roles never used Skill: $62.7. (3) 1h cache for subagents is net loss (+$211/+$237); earlier $63 row ignored the write premium.
Also: 0.1229 chunking cut denied role-file Reads 0.69 -> 0.00/spawn with no rise in Reads; 0.1276 effect only 14 spawns (too few). Opus share rise = seat mix, no binding change. Lead (local) pipeline tokens 1.84B -> 3.35B, per-call context 157K -> 218K; token-eq lead $493 -> $820 (fallback mix). API-error deaths 36 ($19.3) -> 0.
Contradiction: roll.txt s324 token-eq PENDING; roll_cachewrite.txt gives lead $819.9. No BLOCKER.
Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ

<!-- reply 2026-11-29T22:34:57.913Z -->

# hand-tokens: tokens and subagent dollars, s324 against s323

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ/`. It holds the scripts and their `.out` files. `README.md` names each script and its output; its lines on `t3.py` and `t17.py` are stale, so read them as follows. Outputs (`t1.out` to `t17.out`, `a3b_323.out`, `a3b_324.out`) were re-run from the script files. The `t3.py` "compaction signal" line did not reproduce credibly and is discarded. CLAUDE.md sizes, role-key commits and story-branch counts came from read-only git commands in graph, not scripts.

## Summary
- s324 subagents cost $1,436 at the 5-minute cache-write rate and $1,700 at the 1-hour rate (`roll.txt`, unreconciled: $1,428). s323 cost $1,335 and $1,585 on the same pricing. That is +7.6%.
- s324 had 1,412 spawns against 1,147 and 14 stories against 18. Cost per story rose from $74 to $103. Cost per spawn fell 12% ($1.16 to $1.02).
- Fixed first-request context fell from 37.3K to 30.6K tokens per spawn (-18%). Its dollar share fell from 28% to 25%.
- The project-instructions block is carried by 175 spawns instead of 804, which takes its cost from $131.6 to $19.9. The dev seats still carry it.
- Since 0.1190 the role file is embedded in every spawn's system prompt. That costs about $117 per sprint at s324 volumes and gave most of the saving back. Adversary's first request grew from 25.1K to 35.5K tokens.
- Nine roles still load the skills list, about 9.5 to 10.8K tokens per spawn.
- Enabling the 1-hour cache for subagents is a net loss: +$211 in s323 and +$237 in s324.
- The opus share rose from 44% to 48% of calls because of seat mix. No role's model binding changed (0 differences between graph `a9b015557` and `4a66b7ce2`).

## Method and controls
- The basis is 1,147 s323 and 1,412 s324 subagent transcripts, extracted by `extract_spawn.py` from `out.efQCR6/spawns.jsonl`. Prices are `lib.py`'s, which are the `roll.py` prices. The 5-minute rate is 1.25x input.
- Every subagent cache write in both sprints is 5-minute tier. I summed `calls[6]` (the one-hour tokens) and got 0 in both. The control is `roll_cachewrite.txt`, where tiered equals the 5-minute figure for both sprints. So one pricing covers both sprints.
- Controls on the totals:
  - s323 recomputes to $1,332.0 tiered in `roll_cachewrite.txt`, against my $1,335.2.
  - s323 fixed-context $370.8 equals the CHANGELOG's restated figure exactly.
  - s324 is $1,436.1 against `roll.txt`'s $1,428. I did not trace the $8.
- I counted calls by message id: sonnet 19,255 and opus 17,732, against `roll.txt`'s 19,139 and 17,650.
- Bytes per token is 2.5, assumed. As a check, the s323 remediator versus adversary first-request gap is 18.8K tokens for 48.8 KB, which is 2.6.
- Stories: 18 in s323, from the previous report. For s324 I counted 14 distinct `dev/sprint-324/story-*` branches in graph. The control was 0 for `sprint-999`. Sprint-review fix branches are not counted.
- Engine epochs use the first sprint-branch commit carrying each pull (`engine-timeline.txt`). A spawn's epoch is its start time (UTC).

| Epoch | Ends | Engines | Carries |
|---|---|---|---|
| E0 | 2026-11-21T00:58Z | role keys not yet installed | |
| E1 | 11-22T17:44Z | 0.1195 to 0.1226 | |
| E2 | 11-27T04:23Z | 0.1230 to 0.1265 | 0.1229 |
| E3 | 11-28T02:52Z | 0.1271 to 0.1273 | 0.1268 |
| E4 | 11-29T03:38Z | 0.1277 | 0.1276 |
| E5 | after | 0.1281 | 0.1278 |

## 1. Totals (`t1.py`, `t1.out`)

| | s323 | s324 |
|---|--:|--:|
| Spawns / calls | 1,147 / 32,218 | 1,412 / 36,987 |
| Calls per spawn | 28.1 | 26.2 |
| Spawns per story | 63.7 | 100.9 |
| Input / cache-write / cache-read / output, M tokens | 0.1 / 121.0 / 3,167 / 20.1 | 0.1 / 121.5 / 3,255 / 23.6 |
| Cache-read share of input | 96.3% | 96.4% |
| $ split at 1h (in / write / read / out) | 0.2 / 666 / 633 / 285 | 0.2 / 705 / 651 / 344 |
| $ at 1h | 1,585.0 | 1,700.5 |
| $ at 5m | 1,335.2 | 1,436.1 |
| $ per spawn at 5m | 1.16 | 1.02 |
| $ per story at 5m | 74.2 | 102.6 |
| Sonnet: spawns / calls / $5m | 797 / 17,962 / 632.5 | 950 / 19,255 / 566.8 |
| Opus: spawns / calls / $5m | 334 / 14,215 / 702.7 | 462 / 17,732 / 869.3 |

Opus is 60.5% of s324 dollars at 5m, against 52.6% in s323. Output dollars rose 285 to 344 (+21%).

By role (spawns / calls / $5m; 1h is about 1.19x):

| Role | s323 | s324 |
|---|--:|--:|
| adversary | 149 / 5,985 / 267.7 | 234 / 7,629 / 359.3 |
| remediator | 258 / 6,419 / 258.1 | 387 / 7,762 / 228.7 |
| architect | 76 / 2,647 / 124.5 | 90 / 3,195 / 146.2 |
| dev-escalated | 13 / 1,516 / 105.9 | 17 / 2,215 / 150.2 |
| tea | 66 / 2,092 / 100.2 | 77 / 2,199 / 91.7 |
| dev | 114 / 2,509 / 93.1 | 116 / 2,286 / 90.1 |
| qa | 99 / 2,907 / 98.6 | 137 / 3,047 / 70.9 |
| gate-adjudicator | 168 / 3,262 / 76.7 | 74 / 2,560 / 65.8 |
| code-reviewer-escalated | 24 / 1,377 / 70.1 | 20 / 1,246 / 54.1 |
| ops | 17 / 464 / 22.1 | 18 / 1,009 / 50.3 |
| code-reviewer | 58 / 1,162 / 37.3 | 75 / 1,172 / 24.2 |
| pm | 34 / 454 / 15.2 | 46 / 741 / 23.8 |

By step (spawns / $5m):

| Step | s323 | s324 |
|---|--:|--:|
| stories-test-strategy | 243 / 271.5 | 461 / 388.4 |
| gate-validation | 247 / 204.9 | 400 / 343.0 |
| implementation | 118 / 203.3 | 154 / 271.3 |
| requirements | 177 / 193.8 | 89 / 105.8 |
| architecture | 60 / 108.3 | 145 / 183.1 |
| carry-over-evaluation | 84 / 141.6 | 107 / 77.0 |
| sprint-review | 158 / 173.9 | 5 / 1.1 |
| deploy-validate | 13 / 16.2 | 10 / 31.0 |
| pre-step | 18 / 4.2 | 31 / 23.9 |
| retro | 26 / 15.3 | 7 / 8.0 |

Sprint-review fell from 158 spawns to 5, while stories-test-strategy and gate-validation roughly doubled. The mix moved; it is not one saving.

## 2. Fixed first-request context (`t2.py`, `t4.py`, `t8.py`)

Median first-request tokens (input plus cache-write plus cache-read of call 1). "Block" means the project block was present.

| Role | s323 | s324 E1 (n) | s324 E2+ (n) |
|---|--:|--:|--:|
| remediator | 43.9K (block) | 32.9K (45) | 32.7K (342) |
| adversary | 25.1K (no block) | 37.6K (17) | 35.5K (217) |
| qa | 44.1K | none | 24.8K (135) |
| dev | 44.0K | 51.4K (8, block) | 48.9K (106, block) |
| architect | 43.7K | 29.8K (8) | 28.8K (82) |
| tea | 43.5K | 26.4K (8) | 25.4K (69) |
| code-reviewer | 44.3K | none | 23.4K (74) |
| gate-adjudicator | 23.6K (no block) | none | 16.7K (74) |
| sm | 45.2K | none | 13.0K (40) |
| ops | 43.3K | 14.5K (3) | 14.5K (15) |
| code-reviewer-escalated | 44.3K | none | 13.4K (20) |

E0 (20 spawns, $9.7) ran before graph carried the role keys. 95% of them had the block, with a median first request of 38.3K.

Install moments:
- **Role keys.** Graph's `.claude/settings.json` gained `omitClaudeMd` for 16 roles and `disallowedTools` for 14 in graph commit `63c4a2607` (the 0.1193.0 to 0.1194.0 pull, 2026-11-20 19:58 EST).
  - Control: `a9b015557` had 4 and 0; `b00756c1e` (the first sprint-branch commit, 0.1195.0) had 16 and 14.
  - dev, dev-escalated and protected-path-editor keep the block.
  - No `disallowedTools`: adversary, architect, dev, dev-escalated, pm-escalated.
  - Agent only: analyst, pm, remediator, tea.
  - Skill and Agent: the other seven roles.
- **Graph CLAUDE.md shrink.** Graph commit `885f53e83` (#1341, 2026-11-20 06:38 EST) took `CLAUDE.md` from 21,850 B to 10,249 B (10,205 B at close). The dev-seat block fell from 48,820 B to a median of 33,875 B. That is derived: 10,205 + 6,147 (two rule files) + 17,467 (graph `MEMORY.md`) = 33,819 B.
- **What first requests read.** The tools definition is 18.2 KB unrestricted, 12.8 KB with Agent disallowed, and 11.0 to 11.8 KB with Skill and Agent disallowed. The residual (first request x 2.5, minus tools, system and the first user message) is 30.1 to 33.3 KB for the nine roles that do not disallow Skill, and 4.4 to 7.2 KB for those that do (`t5.out`). This bears out the headless test (17,027 to 8,583 tokens): sm went from 45.2K to 13.0K, ops from 43.3K to 14.5K, and code-reviewer-escalated from 44.3K to 13.4K. Each of those added an embedded role contract of 5 to 15K tokens.

Fixed-context dollars (first-request tokens x write rate, plus later calls x read rate):

| | s323 | s324 |
|---|--:|--:|
| At 5m | $370.8 of 1,335.2 (28%) | $361.4 of 1,436.1 (25%) |
| At 1h | $452.3 of 1,585.0 (29%) | $448.0 of 1,700.5 (26%) |
| Per spawn at 5m | $0.323 | $0.256 (-21%) |
| Block: spawns / $5m | 804 / 131.6 | 175 / 19.9 |

The s324 spawns that still carry the block are dev 116, general-purpose 37, dev-escalated 17, and 5 others.

## 3. What was built, and the effect

| Item | core/ evidence | Release | Installed in graph | Effect in s324 |
|---|---|---|---|---|
| BL-1187 `omitClaudeMd` and `disallowedTools` role keys | `templates/settings.json.template`; `render-agent-definitions.sh` | 0.1188.0 (2026-11-20 11:52 EST); settings fill 0.1191.0 and 0.1195.0 | Graph `63c4a2607`, 2026-11-20 19:58 EST (0.1194.0 pull) | Block carried by 804 spawns, now 175 ($131.6 to $19.9). Skill and Agent are disallowed for 7 of 16 roles. Not delivered: 9 roles still load the skills list. |
| 0.1190.0 role file embedded in the agent definition (ROLE-CONTRACT markers) | `render-agent-definitions.sh` around :236-240 | 0.1190.0 | Before 0.1194.0 | Adds 4.5 to 15.4K tokens per spawn. System text beyond the 2.4 KB base costs $117.5 over 1,369 spawns (`t14.py`). s323's whole role-file read cost was $82.3 (`t10.py`), and s324 still pays $58.8 of role-file reads on top. Net role-contract cost rose by roughly $94 a sprint. A compliance gain and a token loss. |
| 0.1205.0 tiered pricing in the scripts | efficiency scripts | 0.1205.0 | Analysis side only | An instrument change, not a saving. s323 $1,585 (1h) vs $1,335 (5m); s324 $1,700.5 vs $1,436.1. On one pricing, s323 to s324 is +7.6% at 5m and +7.3% at 1h. |
| 0.1229.0 and 0.1278.0 chunked Reads (BL-1212) | context-mode guard follows tool names; subagent Reads chunk at 16 KB | 0.1229.0; 0.1278.0 | 0.1230 pull 11-22 17:44Z; 0.1281 pull 11-29 03:38Z | Denied role-file Reads per spawn: 0.69 (s323), 0.42 (E1), 0.00 (E2 to E5). Reads per spawn 6.7 to 7.4 (+10%); Read result MB per spawn 0.056 to 0.057 (`t9.out`). Chunking added no calls or tokens. E5 holds only 54 spawns. |
| 0.1268.0 remediator resolution guidance moved out | `team-roles/appendix` | 0.1268.0 | 0.1271 pull | The remediator file went from 27,753 B to 26,776 B. Too small to read in the data. |
| 0.1276.0 round briefs skip a bound role file | `gen-round-briefs.sh` | 0.1276.0 | 0.1277 pull, 11-28 02:52Z | Before: adversary 4.19 role-file Reads per spawn ($24.0 over 215 spawns), remediator 1.72 ($10.4 over 330). After: adversary 2 reads over 2 spawns, remediator 1 over 12 (`t12.out`). The direction is right but n is too small to size. The sprint-wide potential was $34. |
| Graph #1341 | graph repo | n/a | 2026-11-20 06:38 EST | Block 48.8 KB to 33.9 KB. See section 2. |
| Shared-cache sibling briefs (7.4d) | role contract now in the system prompt | via 0.1190 | | Later-sibling first-call cache-read share rose from 15-28% (s323) to 51% (adversary, remediator), 37-44% (dev, architect, tea) and 62% (sm). It is still 0% for code-reviewer (n 33) and gate-adjudicator (n 28), and 18% for qa (`t16.out`). The remaining bound is $47.2 in s324 and $61.9 in s323, assuming 6K-token briefs. |
| Opus share 44% to 48% of calls | none: role bindings identical | none | none | Mix. adversary spawns 149 to 234. gate-validation opus calls: adversary 287 to 923, architect 0 to 832, tea 0 to 715, ops 0 to 252. implementation opus calls: dev-escalated 919 to 1,903, adversary 0 to 497. code-reviewer-escalated gate calls fell 988 to 481 (`t17.out`). |

## 4. Where the money is now (`t3.out`, `t7.out`)

**Top ten (role, step) cells at 5m, s324:**
- adversary / stories-test-strategy $157.7 (11.0%, 104 spawns)
- dev-escalated / implementation $134.3 (13 spawns)
- remediator / stories-test-strategy $101.2
- adversary / architecture $68.6
- qa / gate-validation[implementation] $44.6
- tea / stories-test-strategy $42.1
- architect / stories-test-strategy $41.9
- gate-adjudicator / gate-validation[implementation] $41.4
- remediator / architecture $39.2
- architect / architecture $38.1

s323's top cells were adversary / stories-test-strategy $94.0, remediator / requirements $90.6, remediator / stories-test-strategy $74.7 and dev-escalated / implementation $68.9. The adversary and dev-escalated cells roughly doubled.

**Top ten single spawns, s324 ($5m):**
- dev-escalated "Dev story 1-2" $35.14 (383 calls, 291 min, max context 448K)
- dev-escalated story 2-2 $16.40 (237 calls)
- dev-escalated story 3.1 editor $14.43
- architect "Live-doc ADR fold" $12.78 (179 calls, 577K context)
- ops "section 4b deferred-AC discharge" $12.30
- dev-escalated story 1-3 $12.04
- dev story s324-3-2 $10.44
- dev-escalated story 2.3 $10.28
- tea "Author s324 test strategy" $10.14
- dev-escalated story 2.1 $9.94

Seven of the ten are dev-escalated. s323's largest was $21.95.

**Unproductive spawns:**
- **Died on API errors** (final text starts "API Error"): s323 had 36 spawns, $19.3, 206 min; s324 had 0. The control is that 1,411 s324 finals are not API errors. A rate-limit-phrase match in the first 300 characters hits 36 s324 finals; those are content about rate limits, not deaths. I found no re-dispatch pairs by role, step and description in either sprint.
- **Tiny spawns:** finals under 40 characters were 1 in s323 ($0.2) and 6 in s324 ($0.7, "no findings"). Spawns with 3 or fewer calls were 21 in s323 ($0.7) and 7 in s324 ($0.9).
- **Repeated descriptions:** s324 has 120 keys with 138 extra spawns, $55.9. None started within 10 minutes of its twin (s323: 3, $1.4). These are repeat rounds with a reused description ("repair shard NN" x3), not re-sends.
- **Superseded spawns, or deliverables the lead never read:** not measured.

**Calls per spawn and context** (s324 mean calls / mean max context):
- dev-escalated 130 / 349K ($150.2 over 17 spawns)
- code-reviewer-escalated 62 / 261K
- architect 35.5 / 200K
- gate-adjudicator 34.6 / 154K (19.4 / 114K in s323)
- adversary 32.6 / 217K
- tea 28.6 / 152K

Splitting each spawn of 40 or more calls at the midpoint with a 4K-token handoff is bounded at $110: dev-escalated $26.7, architect $13.3, remediator $10.2, adversary $9.9, dev $8.7, gate-adjudicator $8.6. s323 was $104.7. This assumes the first half's context is not needed, so the real saving is lower. The in-spawn compaction signal in `t3.py` (846 and 1,018 spawns) is not credible and is discarded.

**Cache expiry** (`t7.out`):
- Calls that rewrote about the whole context after a gap over 300 s: s323 63 ($38.7 over a cache read); s324 50 ($27.5; dev 15, dev-escalated 12, adversary 7, remediator 4).
- Making every write 1-hour tier adds a premium of $249.8 (s323) and $264.3 (s324), a net of +$211 and +$237.
- For the dev seats alone the premium is about $40 against about $15 saved.

## 5. The lead's tokens (`t17.out`, `t13.out`)
- **Pipeline lead calls:** s323 11,744 calls and 1.84B tokens (157K a call); s324 15,372 calls and 3.35B tokens (218K a call). Tokens are up 82%, calls up 31%, per-call context up 39%. 99% of lead input is cache read.
- **Lead models:** qwen38flash and deepseek41. Deepseek41's share went from 9% to 31% of calls (0.15B to 1.04B tokens).
- **Token-equivalent dollars** (`roll_cachewrite.txt`, fallback s321 hosted mix): lead $493.5 (s323) to $819.9 (s324), or $27.4 to $58.6 per story. `roll.txt` itself shows s324 token-eq as PENDING.
- **Lead sessions** went from 18 to 57. The median first-call context went from 94K to 60K, and the median maximum from 229K to 266K.
- **Fixed parts per lead call:** tools about 33.8 KB, system 7.1 KB, CLAUDE.md 10.2 KB, rule files 6.1 KB, memory index 17.5 KB. Accrued conversation is the rest.
- **Hook injection into the lead:**

| Hook | s323 | s324 |
|---|--:|--:|
| UserPromptSubmit | 1,858 firings / 3.73 MB | 1,861 / 3.70 MB |
| SessionStart | 1.59 MB | 1.14 MB |
| PostToolBatch | 0.48 MB | 0.60 MB |
| Total additional context | 5.94 MB | 5.71 MB |

  If each injected KB is re-read for about 50 calls (assumed from about 100 calls per compaction window), that is roughly 3% of lead tokens. This is not measured per turn.
- **Lead time:** on a local model, 39% more context per call is lead time. Lead tokens per story went from 102M to 239M (s323 on 18 stories, s324 on 14).

## 6. Always-loaded bytes per spawn and per lead turn

| | s323 | s324 |
|---|--:|--:|
| Project block | 48,820 B in 15 roles | 33,875 B in dev, dev-escalated, general-purpose; none elsewhere |
| Tools definition | 18.2 KB, all roles | 11.0 to 12.8 KB where disallowed; 18.2 to 19.1 KB for adversary, architect, dev |
| System prompt | 2.3 KB | 7.5 KB (dev-escalated) to 40.7 KB (qa); includes the embedded role contract |
| Skills list (residual) | about 30 KB in all roles | about 30 KB in 9 roles; 4 to 7 KB elsewhere |
| First user message (brief) | 2 to 6 KB | 3 to 5 KB |
| Subagent hook additional context | 45 KB total | 142 KB total (182 firings; PostToolUse:Read 134 firings, 55 KB) |

Role files in the distribution (`wc -c`, tree at 0.1281.0):
- Over 16,384 B: qa 38,206; adversary 34,321; code-reviewer 34,188; dev 30,665; remediator 26,776.
- Under 16,384 B: gate-adjudicator 16,349; architect 15,611; tea 10,962.

Lead turn: CLAUDE.md 10.2 KB + rules 6.1 KB + memory index 17.5 KB + tools 33.8 KB + system 7.1 KB.

## 7. New opportunities (upper bounds; tokens and dollars first)
1. **DEFECT. Disallow Skill for roles that never call it** (graph settings plus template).
   - Dev, dev-escalated, remediator, tea, pm and analyst used Skill 0 times in s324. The control is that adversary (39 spawns), architect (2) and pm-escalated (5) did use it, so the detector works. Adversary used bmad-advanced-elicitation and pm-escalated used bmad-spec.
   - The saving is about 10K tokens of first request each: $62.7 at 5m (dev $7.8, dev-escalated $12.8, remediator $24.4, tea $13.8, pm $2.6, analyst $1.3).
   - Architect adds $18.1 with an exception for its 2 uses. Adversary adds $43.6 only if the elicitation skill moves to a separate seat. All nine roles together: $125.5.
   - Wall-clock side effect: about 10K fewer tokens written on every first call, a small gain.
2. **DEFECT. Cut role files over 16 KB to 16,384 B**, with appendices read on demand. The embedded role contracts cost $117.5. The cut is worth $44.3 (adversary $19.0, remediator $10.2, qa $8.1, dev $4.1, code-reviewer $2.9). It overlaps the remaining BL-1187 item 3.
3. **NOTE. Trim the dev seats' block ($19.9, 175 spawns).** Either trim graph's `MEMORY.md` (17.5 KB of the 33.9 KB) or opt dev out and carry one path in its brief.
4. **NOTE. Find what differs before the role contract for code-reviewer, gate-adjudicator and qa.** Their sibling first calls hit 0 to 18% of the prefix, against 37 to 62% elsewhere. The all-role bound is $47.2; these three seats' share is small.
5. **NOTE. Do not enable the 1-hour tier for subagents.** It is a net loss of $211 to $237.
6. **NOTE. Dev-escalated.** 17 spawns are $150.2 (10.5% of s324), at 130 calls and 349K context each. A midpoint handoff is bounded at $26.7. The better lever is fewer escalations, which belongs to the dev-step readers.
7. **NOTE. Cheaper-model seats.** I gathered no catch data here. The record (s323 report line 213) shows moving adversary from sonnet/high to opus/medium (BL-971) was cheaper per spawn ($2.14 against $2.89) and 2x faster, so a downgrade is not clearly a saving. Seats to test on catches, not habit: tea (opus, $91.7, 77 spawns) and ops (opus, $50.3, 96% opus calls). Architect's opus gate-validation calls rose from 0 to 832.
8. **NOTE. Role-file reads still cost $58.8** on top of the embed. Per-spawn reads: code-reviewer-escalated 5.6 and 4.3, dev-escalated 2.7 to 2.9. 0.1276 removes the adversary and remediator reads. Extending the same "skip a bound role file" rule to code-reviewer-escalated and dev-escalated is worth about $5 each.
9. **NOTE. API-error deaths fell** from 36 spawns ($19.3, 206 min) to 0. The cause is not measured and it is not an engine change I can name.

Tiers: no BLOCKER. DEFECT: items 1 and 2. NOTE: the rest.

## Contradictions with the brief or earlier reports
- The brief's "$300 reachable" rested on 7.4a and 7.4b.
  - 7.4a delivered: block cost $131.6 to $19.9.
  - 7.4b is half delivered: Skill and Agent are disallowed for 7 of 16 roles.
  - The embedded role contract added $117.5, so total fixed-context dollars moved only from $370.8 to $361.4, though that is -21% per spawn.
- The "$63 one-hour cache gap" row in 7.4 is a net loss, not a saving.
- `roll.txt` s324 token-eq is PENDING. `roll_cachewrite.txt` supplies the lead's $819.9.

## Not measured, and whether it was available
- **Superseded spawns, or deliverables the lead never read.** Available (lead transcripts, tool_use pairing); not done.
- **Catch rates per seat and model.** Probably available from other readers' step-value outputs; not gathered here.
- **Why the code-reviewer and gate-adjudicator prefixes differ between siblings.** Available (first-request blobs); not diffed.
- **In-spawn compaction.** My signal is not credible. A per-spawn context-reset check was available and not done.
- **Per-turn alignment of hook injection to lead context.** Available. The 3% figure is an assumption.
- **Lead context beyond the fixed parts.** Residual, not itemised.
- **The $8 gap between my $1,436.1 and `roll.txt`'s $1,428.** Not traced.
- **Spawns outside the pipeline window.** I used the `roll.txt` window as given.
