<!-- reply 2026-11-29T23:08:15.920Z -->

**hand-tools, s324 against s323: tool runtime, the admission wall, serial tails (one part, about 9,000 characters)**

**Summary**
- **The admission wall mostly went away.** The detector that found 110 distinct refusals in s323 finds 9 in s324. Agent time lost to refusals was at most 47 minutes (s323: 394 by the same method). Graph's step-down (PR #1340) ran 30 times in 14 agents. What remains is real memory starvation, with headroom at 11 to 21 GiB.
- **The lead's `git push` did not get cheaper.** 127 calls and 1.44 h in s324 (s323: 71 calls, 0.47 h). Foreground pushes average 107 s (s323: 165 s, 10 calls).
- **Remediator solo time fell.** 9.9 h to 6.1 h. All s324 planning ran on engines before 0.1248.0, so the later remediator releases (0.1246.0, 0.1261.0, 0.1273.0) did not run on a planning step.
- **Subagent waiting got cheaper.** Subagent `wait-for-deliverable.sh` went from 9.9 h to 3.3 h, but a new `Yield` tool took 3.5 h. Over-limit or denied Reads fell from 15.5% to 6.0% of subagent Reads.
- **Dead agents are nearly gone.** 44 in s323, 2 in s324 (both resumed in under a minute). Cap-rejected spawns went from 10 to 0.
- **New wall clock.** `validate-escalation-resolution.sh` runs at 50 to 120 s a call (s323: 11 s, 66 calls, 1.2 h). `check-owed-derivations.sh` took 0.57 h in the lead. `validate-mutation-red.sh` grew from 0.52 h to 2.4 h of agent time.

All data comes from the scripts in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tools.CtxNI3/` (called `$H` below). The extraction pin was `EXTRACT_WIN_END=2026-11-29T22:00:00Z`.

**1. Bash by family** (`build.py` then `fam.py`, `named.py`, `slow.py`, `push2.py`; 128,302 paired calls, errored ones counted in Bash totals)

| Pool | s323 | s324 |
|---|---|---|
| Lead Bash | 8,009 calls, 4.45 h | 12,625 calls, 7.68 h |
| Subagent Bash | 25,317 calls, 21.0 h | 31,284 calls, 15.77 h |

Lead families, seconds (s per call):

| Family | s323 | s324 |
|---|---|---|
| `git push` | 1,705 (71 calls) | 5,183 (127 calls) |
| `snapshot-update.sh` | 1,602 (1.7 s) | 3,099 (2.6 s; 1,191 calls) |
| `check-owed-derivations.sh` | 151 | 2,069 (61 s) |
| `validate-escalation-resolution.sh` | 435 | 2,602 (52 s) |
| `gate-run.sh` | not in s323's top 20 | 1,377 |
| `gate-transition.sh` | 2,260 (14.0 s) | 1,288 (8.0 s) |
| `layer-drift.sh` | 557 | 1,020 |
| `check-orphaned-fn.sh` | 39 | 593 |
| `wait-for-deliverable.sh` | 523 (545 calls) | 568 (623 calls, 0.9 s) |
| `gate-checkpoint.sh` | 277 | 367 |

Subagent families, seconds (s per call):

| Family | s323 | s324 |
|---|---|---|
| `wait-for-deliverable.sh` | 35,858 (1,128 calls, 31.8 s) | 11,968 (1,500 calls, 8.0 s; p90 180 s to 2.9 s) |
| `pytest` | 15,118 (11.4 s) | 12,097 (9.7 s) |
| `validate-mutation-red.sh` | 1,878 (424 calls, 4.4 s) | 8,513 (920 calls, 9.3 s) |
| `validate-escalation-resolution.sh` | 186 (12 calls) | 2,704 (34 calls, 80 s) |
| `validate-spawn-ledger.sh` | 3,338 (70 calls, 47.7 s) | 483 (69 calls, 7.0 s) |
| `merge-review-shards.sh` | 500 | 1,089 |

- **BL-1167 (push):** the concurrent pre-push is `core/git-hooks/pre-push`, built in 0.1170.0, so it predates s324's 0.1195.0 start. That means there is no before/after inside s324.
  - Pushes of 5 s or more (a foreground proxy): s323 had 10 calls, mean 165 s, p90 453 s. s324 had 48 calls, mean 107 s, median 80 s, p90 205 s.
  - The count grew because s324 pushed during implementation. Total seconds per push call rose, but per foreground push they fell.
  - Within s324, pushes before 0.1265.0 (installed 11-26 20:43 EST, carries 0.1263.0's BL-1167 change) averaged 117 s (36 calls). From 0.1265.0 they averaged 78 s (12 calls). That is a small sample. Run-to-run variation and the push's file mix are not controlled for.
- **BL-1168:** `validate-spawn-ledger.sh` was 47.7 s a call in s323 (median 49.7). In s324 it is 4.3 s in the first reading (0.1235.0), 7.0 s overall; lead 2.1 s. One outlier of 138 s on 0.1277.0.
- **`validate-mutation-red.sh`:** s324 means by engine are 11.2 s (0.1235.0), 10.2 s (0.1259.0), 6.3 s (0.1273.0), 12.0 s (0.1277.0), 5.1 s (0.1281.0). Roughly 6,600 more seconds than in s323, from twice the calls at twice the cost.
- **`snapshot-update.sh`:** 103 of 1,191 calls errored (s323: 37 of 969).
- **`gate-transition.sh`:** 14.0 to 8.0 s a call. It was 15.4 s on 0.1235.0, then 0.4 to 7.7 s on later engines.
- **Graph pytest:** the lead ran 101 calls for 103 s. Subagents ran 1,251 calls for 12,097 s (3.4 h agent time, median 2.1 s). The admission wrapper (`suite-admission.sh`) was 121 subagent calls, 661 s.
- **Context-mode tools:** lead `ctx_execute` 1,480 calls, 2,175 s. Subagents 1,103 calls, 862 s.

Non-Bash tools, calls and seconds:

| Pool and tool | s323 | s324 |
|---|---|---|
| Lead Read, executed | 2,075 (589 s) | 3,217 (1,135 s) |
| Lead Read, error | 459 (18%) | 119 (3.6%) |
| Subagent Read, executed | 6,485 | 9,495 |
| Subagent Read, error | 1,188 (15.5%) | 610 (6.0%) |
| Lead advisor | 222 calls, 7,345 s (33 s) | 418 calls, 9,752 s (23 s) |
| Lead Agent | 1,033 calls, 4,821 s | 1,039 calls, 6,572 s |
| Subagent Agent | 317 calls, 522 s | 521 calls, 4,706 s |

- The error Reads are mostly over-limit, by a text match on the result (586 of the 610 subagent errors). They cost about 100 s in total.
- **New tool `Yield`** (first seen 11-24 14:53Z): a blocking wait that ends on a notification. Lead had 294 calls and 23,937 s (6.65 h; one call 3,569 s). Subagents had 121 calls and 12,714 s (3.5 h). The engine's `core/` step files never name it (the one `core` grep for the word hit two scripts, unrelated to the tool); I did not read the harness side.
- AskUserQuestion was 219,789 s in s324 (operator wait, excluded).

**2. The admission wall** (`admscan.py` then `adm_an.py`, `adm_an2.py`, `adm_an3.py`)

| | s323 | s324 |
|---|---|---|
| Distinct (agent, refused-predicate line), old detector | 110 in 22 agents (108 without Read results) | 9 in 6 agents |
| Same, by seat | qa 54, dev-escalated 24, code-reviewer-escalated 16, dev 14, lead 3, 3 other | dev-escalated 4, qa 3, lead 3 (10 incl. lead) |
| Agent time, first to last refusal | 394 min over 27 agents (281.7 min is one QA seat) | 48 min over 6 agents |

- **Detector control:** on s323 it reproduces 110, not the report's 134 (36 agents). It is about 18% lower because my scan keeps at most 40 matching lines per result and uses the exact predicate form. Read the ratio, 110 to 9, not the absolute.
- **Rate in s324:** refusals fell on 11-24 (1), 11-26 (1), 11-27 (6), 11-28 (2). Rate is about 1 per day; s323's were 108 of its 111 on 11-18 alone.
- **What the wrapper prints now:** one `admission:` artifact line, for example `step-down: -n 8 does not fit headroom X GiB; running -n 6 | version ok | predicate: … ok`. The refused form `predicate: 8 x 1.25 + 16 = 26.00 GiB <= headroom … GiB: REFUSED` is unchanged, so the old detector still fires and does not read a false zero. It cannot count step-downs, which succeed. Those are 30 lines in 14 agents (11-20: 5, 11-24: 5, 11-26: 5, 11-27: 28, 11-29: 4 by line timestamp).
- **Engine queue (0.1189.0) never engaged on graph.** `SUITE-ADMISSION: QUEUED` and `ESCALATE` appear 0 times in Bash results. Control: `admission: ADMITTED` has 28 lines. Graph's `.claude/settings.json` at `4a66b7ce2` carries 0 `AI_DLC_SUITE_ADMISSION` lines (control: 10 `AI_DLC_` lines). That is the engine's no-probe path, where the suite runs directly.
- **Residual refusals are memory starvation.** On 11-27 headroom was 20.78, 20.35 and 20.42 GiB against 21.00 for `-n 4`. Dev story 1-3 lost about 25 min. On 11-28 it was 15.0 and 11.6 GiB, and QA 4-1 lost about 22 min (11-28 20:11 to 20:33). The branch `dev/tooling/pytest-admission-no-memory` (11-27, removes the predicate and the step-down) is not in `main` at `4a66b7ce2`.
- **Critical path:** I did not simulate it. The bound is at most about 47 agent-minutes (25 + 22), against 4.3 h in s323. Implementation had 4.1 h with one agent running, 2.5 h of it dev-escalated, so the 1-3 wait plausibly sits on the path.

**3. Which seat the lead waits on** (`poles.py`, `seats.py`, `serial_tail.py` reused; `rem_eng.py` for engine buckets)

| | s323 | s324 |
|---|---|---|
| Wall clock with any agent running | 39.0 h | 37.8 h |
| Wall clock with exactly one agent | 24.8 h | 24.2 h |
| Solo remediator | 9.9 | 6.1 |
| Solo gate-adjudicator | 2.1 | 3.8 |
| Solo dev | 1.8 | 3.4 |
| Solo adversary | 3.2 | 3.4 |
| Solo dev-escalated | 2.2 | 3.3 |
| Solo ops | below top 6 | 2.4 |
| Solo qa | 4.6 | 2.4 or less |

- Only the top six solo roles are printed per sprint. Code-reviewer and qa in s324 fall below the sixth (2.4 h).
- **Adversary:** 149 to 234 spawns, median 5.6 to 4.3 min, p90 11.6 to 7.8, $2.14 to $1.86 a spawn, 1 to 0 over 45 min.
- **Remediator:** 258 to 387 spawns, median 2.4 to 1.7 min, p90 9.5 to 5.6, $1.15 to $0.69 a spawn, 0 to 1 over 45 min.
- **Remediator solo, width 1:** 8.55 h to 4.78 h. By round type: single-lane rounds 6.19 to 2.59, fan-in after a multi-lane round 0.95 to 0.69, no round-one join 0.60 to 1.26. Writer turns are 43% of width-1 time (s323: 40%).
- **Engine attribution:** all 326 s324 planning remediator spawns and all 232 adversary spawns (176 of them planning) started before 0.1248.0 was installed (11-26 01:31Z).

Built or not, from release subjects:

| Item | Built in | Installed when | Ran in s324? |
|---|---|---|---|
| BL-716 partition and route-key dirs | 0.1173.0 and 0.1178.0 | Before the first s324 pass (0.1195.0) | Yes. The effect is the width-1 fall above; the partition's own share is not separated. |
| BL-508 sibling repair (0.1246.0) | 0.1246.0 | 0.1248.0 on 11-25 | No planning step after it |
| BL-541 item 3 serial-remediator join (0.1273.0) and one writer per item (0.1261.0) | 0.1273.0, 0.1261.0 | 0.1265.0 / 0.1273.0 | Not measurable in s324; first reading is s325 |
| One writer per file, 7.5a | not found in the release subjects | | |
| BL-975 silent-shard rule, 7.5c | not found in the release subjects | | |

For the last two rows I found no matching release subject in `git log` (a title-level check only).

**4. Resumes, deaths, caps, polls**

- **Resumes** (`resumes.py`), count, agent-hours idle, idle per resume:

| | s323 | s324 |
|---|---|---|
| gate-rework | 18, 10.0 h, 33 min | 21, 16.9 h, 48 min (dev 10, dev-escalated 7, remediator 2) |
| join-refusal | 4, 0.4 h, 7 min | 7, 0.7 h, 6 min (adversary 6, remediator 1) |
| escalation | 6, 2.6 h | 6, 3.8 h |
| other | 36, 11.7 h | 18, 5.2 h |
| api-error | 0 | 0 |

  Control: the same script reads s322 join-refusal as 16 resumes and 11.2 h.
- **Dead agents** (`scan.sh`, BL-975's script): s323 reads 44 (arm A 44), matching the earlier report. s324 reads 2 (arm A; none by arm B, none by the report channel), resumed 42 s and 19 s after death. Control: 8,716 agent files scanned, absent-token 0, `api-request` in 7,300 files. `scan.sh` refused against today's `wait-for-deliverable.sh` (0.1273.0 changed the lifted line), so I ran it against the 0.1272.0 copy, `wfd-0.1272.sh`.
- **Cap-rejected spawns** (`cap_rejections.py`): s323 10 of 1,033 Agent calls, s324 0 of 1,039. Control: s318 reads 53.
- **Subagent sleep polling:** the BL-514 classifier is still running after about 50 min over 8,700 files. Outputs will land in `$H/poll323.out` and `$H/poll324.out`, under the same background shell (`run2.sh`). My own proxy, not the hook rule: subagent Bash calls matching a sleep loop or a long sleep were 92 calls and 1,250 s in s323 and 38 calls and 1,210 s in s324. Control: 101 s324 subagent calls contain `sleep` at all.

**5. Long waits on agents** (`biglead2.py`)

I took lead gaps over 300 s that no human prompt closed, with at least one subagent alive. That gives 69 gaps and 10.7 h (the unreconciled `roll.txt` figure is 8.6 h; the two cuts differ).
- **By step:** gate-validation[implementation] 4.55 h in 21 gaps, implementation 1.16, requirements 1.16, architecture 0.97, deploy-validate 0.77, stories-test-strategy 0.56.
- **By seat alive:** dev 2.6 h, dev-escalated 1.9, ops 1.3, remediator 1.1, gate-adjudicator 0.6, analyst 0.55.
- **Largest:** 74 min on 11-28 20:14 (one dev alive, nothing in the record shows why) and 29 min on 11-27 23:13 (dev). The next two are 23 and 18 min on a dev-escalated seat, 11-26.
- **What the lead could have done:** the open call at gap start was the lead's own end-of-turn text (12 gaps, 1.6 h), `Yield` (7 gaps, 1.0 h), `Read` (2, 1.4 h) or `Bash` (5, 0.8 h). Most gaps are shorter than 10 minutes and are beats (`text:Beat…`), so this is waiting on the shard, not on the lead. I did not test which work the lead had to hand.

**6. New opportunities, wall clock first** (all upper bounds, overlaps not netted)

| # | Finding | Upper bound |
|---|---|---|
| a | `validate-escalation-resolution.sh`: 66 calls, about 4,300 s; mean 38 s (0.1235.0), 78 s (0.1241.0), 102 s (0.1250.0), 71 s (0.1259.0), 73 s (0.1273.0), 88 s (0.1277.0), 27.5 s but median 0.2 s on 0.1281.0 (21 calls, may be a fix). s323 was 11 s. | Unmeasured; the s323 rate is 11 s, so about 1.0 h of lead and agent time |
| b | `check-owed-derivations.sh` in the lead, 34 calls, 2,069 s, mean 61 s. It does not appear after 0.1241.0. | 0.57 h, already gone if that is a fix |
| c | `validate-mutation-red.sh` doubled calls and cost: 8,513 s in subagents. | Agent time, not wall clock; 4.4 to 9.3 s a call is the thing to explain |
| d | `check-orphaned-fn.sh` 15 calls, 593 s, mean 39.5 s; `layer-drift.sh` 104 calls, 1,020 s; `gate-run.sh` 204 calls, 1,377 s. | 0.7 h combined, lead time |
| e | Lead `git push`: 48 foreground pushes at 107 s are 1.4 h. | A shorter or backgrounded push saves at most 1.4 h |
| f | `Yield` in the lead takes 6.65 h, and 3.5 h in subagents. Rounds whose length is set by one slow shard: the 74-minute dev gap on 11-28 and the two ops seats (2.4 h solo, deploy-validate). | Not sized |

**Not measured, and whether it was available**
- The BL-514 classifier result: available, still running.
- The admission critical path with and without waits: available (transcripts), not simulated.
- Per-step attribution of the push's 107 s: the hook's `step elapsed` lines are in the push result text; I stored only the first 200 characters of each result, so I did not read them.
- Why the 74-minute dev gap on 11-28 happened, and what `Yield` does inside the harness: not read.
- Width-1 remediator time per engine bucket: available from `serial_tail.py` with a small change, not run.

<!-- message to team-lead 2026-11-29T23:08:28.658Z -->

hand-tools summary. Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tools.CtxNI3 (README.txt).
1) ADMISSION: confirmed fall. Old detector on s323 = 110 distinct (agent,predicate) refusals/22 agents (report said 134; mine lower, line cap), s324 = 9/6 agents (10 incl lead; qa 3, dev-escalated 4, lead 3). First-to-last refusal agent-minutes 394 -> 48 (dev 1-3 ~25 min 11-27, QA 4-1 ~22 min 11-28). Critical path <=~47 min, not simulated. Detector still fires (refused line unchanged); 30 step-down lines/14 agents. Inventory claim VERIFIED: graph settings.json has 0 AI_DLC_SUITE_ADMISSION lines (control 10 AI_DLC_), QUEUED/ESCALATE 0 in Bash results; suite-admission.sh ran 121x as no-probe. Residual refusals are memory (headroom 11-21 GiB). Suite-run overlap and duration: NOT measured.
2) BASH s324 vs s323: lead 7.68h/12625 vs 4.45h; subs 15.77h vs 21.0h. Lead push 5183s/127 calls vs 1705s/71 (fg>=5s: 107s mean x48 vs 165s x10; 117s before 0.1265.0, 78s after). validate-spawn-ledger 47.7->7.0 s/call. sub wait-for-deliverable 35858s->11968s. New: Yield tool lead 6.65h, subs 3.5h. validate-escalation-resolution 11s->50-120 s/call (66 calls ~1.2h); check-owed-derivations lead 2069s; validate-mutation-red 1878s->8513s.
3) SEATS: remediator solo 9.9h->6.1h (width-1 8.55->4.78, single-lane rounds 6.19->2.59); all s324 planning ran on engines <0.1248.0, so 0.1246/0.1261/0.1273 releases untested. One-agent wall 24.8->24.2h. Deaths 44->2; cap rejections 10->0; Read errors 15.5%->6.0%.
Items 4-5 done; poll classifier (BL-514) unfinished. Full text in final reply.

<!-- reply 2026-11-29T23:09:18.719Z -->

**hand-tools, s324 against s323: tool runtime, the admission wall, serial tails**

This is the full text, complete in one reply. Scratch directory (`$H`): `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tools.CtxNI3/`; `README.txt` there names each script and its output. The extraction pin was `EXTRACT_WIN_END=2026-11-29T22:00:00Z`.

**Summary**
- **The admission wall mostly went away.** The old detector finds 110 distinct refusals in s323 and 9 in s324. Agent time lost to refusals was 394 minutes in s323 and 48 in s324. Graph's step-down (PR #1340) ran 30 times in 14 agents. What remains is real memory starvation, with headroom at 11 to 21 GiB.
- **The lead's `git push` did not get cheaper in total.** 127 calls and 1.44 h in s324, against 71 calls and 0.47 h in s323. Foreground pushes average 107 s, against 165 s in s323.
- **Remediator solo time fell.** 9.9 h to 6.1 h. All s324 planning ran before 0.1248.0 was installed, so the later remediator releases (0.1246.0, 0.1261.0, 0.1273.0) did not run on a planning step.
- **Subagent waiting got cheaper.** `wait-for-deliverable.sh` in subagents fell from 9.9 h to 3.3 h, but a new `Yield` tool took 3.5 h. Over-limit or denied Reads fell from 15.5% to 6.0% of subagent Reads.
- **Dead agents are nearly gone.** 44 in s323, 2 in s324. Cap-rejected spawns went from 10 to 0.
- **New wall clock.** `validate-escalation-resolution.sh` costs 50 to 120 s a call. `check-owed-derivations.sh` took 0.57 h in the lead. `validate-mutation-red.sh` grew from 0.52 h to 2.4 h of agent time.

**Tiering**
- **BLOCKER:** none.
- **DEFECT:** `validate-escalation-resolution.sh` runs at 50 to 120 s a call in s324 (s323: 11 s). Residual memory refusals still cost about 47 agent-minutes, and the no-memory branch is unmerged. The 0.1246.0, 0.1261.0 and 0.1273.0 repair-round releases have no planning-step reading yet.
- **NOTE:** everything else below.

**1. Bash by command family**

Scripts: `build.py` (all paired tool calls, 128,302 in `calls.jsonl`), then `fam.py`, `named.py`, `slow.py`, `push2.py`. Outputs are `fam.out` and `named.out` in `$H`. Latency is `tool_result` minus `tool_use` timestamp, so a backgrounded call reads about 0. Errored calls are included in the Bash totals.

| Pool | s323 | s324 |
|---|---|---|
| Lead Bash | 8,009 calls, 4.45 h | 12,625 calls, 7.68 h |
| Subagent Bash | 25,317 calls, 21.0 h | 31,284 calls, 15.77 h |

Top 20 lead families, seconds and s per call (from `fam.out`; the family regex is generic, so `cd`, `for`, `while`, `grep` and `ls` are shell wrappers and not scripts):

| Family | s323 | s324 |
|---|---|---|
| `gate-transition.sh` | 2,103 (13.7) | 1,074 (8.2) |
| `git push` | 1,691 (28.2) | 4,971 (47.8) |
| `for` loops | 1,540 (20.8) | 330 (3.6) |
| `snapshot-update.sh` | 1,540 (1.6; 944 calls) | 3,042 (2.6; 1,151 calls) |
| `cd` | 863 (0.6) | 463 (0.4) |
| `wait-for-deliverable.sh` | 507 (1.0; 522 calls) | 507 (0.9; 594 calls) |
| `verdict.sh` | 415 (4.1) | 386 (6.3) |
| `layer-drift.sh` | 408 (24.0; 17 calls) | 941 (9.9; 95 calls) |
| `validate-snapshot-conservation.sh` | 293 (8.4) | not in top 20 |
| `hard-blockers.sh` | 266 (22.1; 12 calls) | not in top 20 |
| `validate-artifact-derivations.sh` | 262 (6.9) | not in top 20 |
| `git add` | 240 (1.1) | 581 (1.3; 445 calls) |
| `validate-escalation-resolution.sh` | 238 (9.9; 24 calls) | 1,598 (48.4; 33 calls) |
| `gate-checkpoint.sh` | 237 (1.1; 209 calls) | not in top 20 |
| `diag-aggregator-sentinel.sh` | 221 (110.4; 2 calls) | not in top 20 |
| `validate-artifact-budget.sh` | 218 | not in top 20 |
| `emit-report.sh` | 192 | not in top 20 |
| `pytest` | 187 | not in top 20 |
| `join-remediator-shards.sh` | 181 | not in top 20 |
| `validate-escalation-status-vocabulary.sh` | 175 (17.5; 10 calls) | 447 (22.3; 20 calls) |
| `check-owed-derivations.sh` | not in top 20 | 2,057 (66.4; 31 calls) |
| `while` loops | not in top 20 | 1,608 (50.3; 32 calls) |
| `gate-run.sh` | not in top 20 | 1,232 (7.7; 160 calls) |
| `check-orphaned-fn.sh` | not in top 20 | 589 (58.9; 10 calls) |
| `sprint-status.sh` | not in top 20 | 296 (3.0; 97 calls) |

`named.out` counts a second set of calls under the same names (for example `git push` 127 calls, 5,183 s), because its regex is broader. I give both where they differ.

Top 20 subagent families:

| Family | s323 | s324 |
|---|---|---|
| `wait-for-deliverable.sh` | 35,642 (33.7; 1,058 calls) | 11,935 (8.2; 1,462 calls) |
| `pytest` | 15,118 (11.4; 1,329 calls) | 12,097 (9.7; 1,251 calls) |
| `cd` | 3,653 (0.8) | 6,054 (1.1) |
| `validate-spawn-ledger.sh` | 3,338 (47.7; 70 calls) | 483 (7.0; 69 calls) |
| `grep` | 2,619 | 2,942 |
| `for` loops | 2,440 (30.9) | not in top 20 |
| `validate-artifact-derivations.sh` | 1,246 (1.9) | 1,252 (1.0) |
| `python3` | 1,116 | not in top 20 |
| `git diff` | 927 | 792 |
| `git rev-parse` | 759 | 578 |
| `git worktree` | 721 (6.0) | 1,121 (5.9) |
| `until` loops | 585 (16.2) | not in top 20 |
| `git status` | 444 | 699 |
| `validate-mutation-red.sh` | 401 (4.0; 100 calls) | 4,612 (12.3; 376 calls) |
| `merge-review-shards.sh` | 285 | 1,009 (3.2; 320 calls) |
| `validate-escalation-resolution.sh` | not in top 20 | 2,704 (81.9; 33 calls) |
| `bash` | not in top 20 | 821 (82.1; 10 calls) |
| `aws` | 373 | 775 |
| `s324-1-2-mutations.sh` | not in top 20 | 702 (15.6; 45 calls) |
| `validate-handoff-evidence.sh` | 430 | 464 |

The named-families view (`named.out`) gives the other count for `validate-mutation-red.sh`: 424 calls and 1,878 s in s323, 920 calls and 8,513 s in s324.

Checked by name:
- **`git push` in the lead (BL-1167).**
  - The concurrent pre-push is `core/git-hooks/pre-push`, built in release 0.1170.0 (`6b00db863`). That release predates s324's first engine, 0.1195.0 (11-20 20:57 EST, per `engine-timeline.txt`). No before/after inside s324 is possible for the concurrent hook itself.
  - Pushes of 5 s or more, a foreground proxy (`push2.py`):

| | Calls | Mean | Median | p90 |
|---|---|---|---|---|
| s323 | 10 | 165 s | 146 s | 453 s |
| s324 | 48 | 107 s | 80 s | 205 s |

  - Within s324, release 0.1263.0 (BL-1167) was installed as 0.1265.0 on 11-26 20:43 EST. Before it: 36 foreground pushes at 117 s. After it: 12 at 78 s. That is a small sample, with no control for the push's file mix.
  - Whole-sprint push time rose because s324 pushed during implementation, 127 calls against 71.
- **`validate-spawn-ledger.sh` (BL-1168).**
  - s323: 47.7 s a call (median 49.7, 70 subagent calls). s324 subagents: 7.0 s mean, first reading 4.3 s on 0.1235.0. The lead reads 2.1 s.
  - One 138 s outlier on 0.1277.0.
  - The fix is release 0.1168.0. I did not establish which engine s323 ran on.
- **`validate-mutation-red.sh`.** s324 mean by engine, in s: 11.2 (0.1235.0, 355 calls), 10.2 (0.1259.0), 2.1 (0.1265.0, 18 calls), 6.3 (0.1273.0), 12.0 (0.1277.0), 5.1 (0.1281.0). s323 was 4.5 s. The call count doubled and the per-call cost roughly doubled.
- **`wait-for-deliverable.sh`.**
  - Subagents: 1,128 calls and 35,858 s in s323 (31.8 s mean, p90 180.5 s); 1,500 calls and 11,968 s in s324 (8.0 s mean, p90 2.9 s).
  - Lead: 545 calls and 523 s; 623 calls and 568 s.
  - Over-600 s calls: none in either sprint.
- **`snapshot-update.sh`.** Lead: 969 calls, 1,602 s, 37 errors in s323; 1,191 calls, 3,099 s, 103 errors in s324.
- **`gate-transition.sh`.** Lead 14.0 s a call to 8.0 s. By engine: 15.4 s (0.1235.0), 2.9 s (0.1241.0), 0.4 s (0.1250.0), 2.9 s (0.1259.0), 5.6 s (0.1273.0), 7.7 s (0.1277.0).
- **`gate-checkpoint.sh`.** Lead 265 calls and 277 s; then 166 calls and 367 s.
- **`gate-run.sh`.** Lead, s324 only: 204 calls and 1,377 s.
- **Graph pytest and its admission wrapper.** The lead ran 101 pytest calls, 103 s, in s324. Subagents ran 1,251 calls and 12,097 s (median 2.1 s). The wrapper pattern (`pytest-footprint|admit`) matched 127 subagent calls at 16.2 s mean, 33.3 s p90.
- **Context-mode tools.** Lead `ctx_execute`: 1,198 calls, 1,233 s, then 1,480 calls, 2,175 s. Subagent `ctx_execute`: 2,276 calls, 1,283 s, then 1,103 calls, 862 s.

Non-Bash tools (`named.out`):

| Pool and tool | s323 | s324 |
|---|---|---|
| Lead Read, executed | 2,075 calls, 589 s | 3,217 calls, 1,135 s |
| Lead Read, error | 459 (18%), 280 s | 119 (3.6%), 43 s |
| Subagent Read, executed | 6,485 calls, 1,433 s | 9,495 calls, 1,769 s |
| Subagent Read, error | 1,188 (15.5%), 122 s | 610 (6.0%), 61 s |
| Lead Agent | 1,033 calls, 4,821 s | 1,039 calls, 6,572 s |
| Subagent Agent | 317 calls, 522 s | 521 calls, 4,706 s |
| Lead advisor | 222 calls, 7,345 s (33 s a call) | 418 calls, 9,752 s (23 s a call) |

- The error Reads are split by a text match on the result: 586 of the 610 subagent errors, and 52 of the 119 lead errors (a further 56 are `denied/other`), are over-limit or 16 KB. They cost about 100 s in total.
- **`Yield`** is a new blocking tool, first seen 2026-11-24T14:53Z.
  - Lead: 294 calls, 23,937 s (6.65 h), mean 81 s, one call of 3,569 s.
  - Subagents: 121 calls, 12,714 s (3.5 h), mean 105 s.
  - Its result reads "The wait has ended."
  - A grep of the engine's `core/` found no step text naming it. I did not read the harness side.
- Operator wait (`AskUserQuestion`) was 219,789 s in s324 and is excluded.

**2. The admission wall**

Scripts: `admscan.py` (every result carrying an admission token, in `admlines.jsonl`), then `adm_an.py`, `adm_an2.py`, `adm_an3.py`.

| Measure | s323 | s324 |
|---|---|---|
| Distinct (agent, refused-predicate line), old detector | 110 in 22 agents (108 without Read results) | 9 in 6 agents (10 with a lead line) |
| By seat | qa 54, dev-escalated 24, code-reviewer-escalated 16, dev 14, lead 3, adversary 1, code-reviewer 1, gate-adjudicator 1 | dev-escalated 4, qa 3, lead 3 |
| First-to-last refusal span over refused agents | 394 min over 27 agents (281.7 min is one QA seat) | 48 min over 6 agents |

- **Detector control:** on s323 it gives 110, not the report's 134 (36 agents). It is about 18% lower because my scan keeps at most 40 matching lines per result. Read the ratio of 110 to 9.
- **Rate in s324:** refused-predicate results by day were 11-24: 1, 11-26: 1, 11-27: 6, 11-28: 2. That is about 1 a day. In s323, 108 of 111 fell on 11-18 alone.
- **What the wrapper prints now:** the refused form (`predicate: 8 x 1.25 + 16 = 26.00 GiB <= headroom X GiB: REFUSED`) is unchanged, so the old detector does not read a false zero. It cannot count step-downs, which are admits. The step-down text is `admission: step-down: -n 8 does not fit headroom X GiB; running -n 6 | version ok | predicate: … ok`. That is 30 lines in 14 agents (by line timestamp, 11-20: 5, 11-24: 5, 11-26: 5, 11-27: 28, 11-29: 4).
- **The inventory reader's claim is verified.** Graph's `.claude/settings.json` at `4a66b7ce2` has 0 `AI_DLC_SUITE_ADMISSION` lines (control: 10 `AI_DLC_` lines). `SUITE-ADMISSION: QUEUED` and `ESCALATE` appear in 0 Bash results (control: 28 `admission: ADMITTED` lines). `suite-admission.sh` ran 121 times in subagents (661 s, mean 5 s) on the engine's no-probe path, so the 0.1189.0 queue never engaged on graph.
- **What the refused lines show:**
  - 11-27 02:34 to 03:00, dev story 1-3: headroom 20.78, 20.35 and 20.42 GiB against 21.00 needed for `-n 4`. About 25 minutes.
  - 11-28 20:11 and 20:33, QA 4-1 (gate-2 pass 2): headroom 15.01 and 11.60 GiB. About 22 minutes.
  - 11-27 15:24, a lead line at headroom 1.00 GiB.
  - The inventory reader's 11-28 20:33Z operator-bypass snapshot line is not in my scan. The QA refusal at 20:33:22 matches its time.
- **Branch status:** `dev/tooling/pytest-admission-no-memory` (11-27, two commits) removes the predicate and the step-down. It is not in graph `main` at `4a66b7ce2`.
- **Against the step-impl-build reader's 7 real refused launches on 4 agents:** my 9 distinct lines on 6 agents includes 2 `admission: REFUSED`-only agents and 3 lead lines. I did not reconcile the two readings line by line.
- **Critical path:** I did not simulate it. The bound is at most about 47 agent-minutes (25 + 22), against 4.3 h in s323. Implementation had 4.1 h with exactly one agent running, 2.5 h of it dev-escalated, so the 1-3 wait plausibly sits on the path.
- **Suite-run overlap and suite duration: not measured.** The transcripts are available. I ran out of time, so these were not run.

**3. Which seat the lead waits on**

Scripts: `poles.py`, `seats.py` (adversary and remediator), `serial_tail.py` (all reused unchanged), and `rem_eng.py` for engine buckets. Outputs: `poles.out`, `seats-adv.out`, `seats-rem.out`, `serial_tail.out`.

| | s323 | s324 |
|---|---|---|
| Wall clock with any agent running | 39.0 h | 37.8 h |
| Wall clock with exactly one agent | 24.8 h | 24.2 h |
| Solo remediator | 9.9 h | 6.1 h |
| Solo gate-adjudicator | 2.1 h | 3.8 h |
| Solo dev | 1.8 h | 3.4 h |
| Solo adversary | 3.2 h | 3.4 h |
| Solo dev-escalated | 2.2 h | 3.3 h |
| Solo ops | below top 6 | 2.4 h |
| Solo qa | 4.6 h | at most 2.4 h |

- Only the top six solo roles are printed per sprint, so s324 qa and code-reviewer fall below 2.4 h.
- **Adversary:** 149 to 234 spawns, median 5.6 to 4.3 min, p90 11.6 to 7.8, $2.14 to $1.86 a spawn, 1 to 0 over 45 min.
- **Remediator:** 258 to 387 spawns, median 2.4 to 1.7 min, p90 9.5 to 5.6, $1.15 to $0.69 a spawn, 0 to 1 over 45 min.
- **Remediator solo time, width 1:** 8.55 h to 4.78 h. By round type: single-lane rounds 6.19 to 2.59, fan-in after a multi-lane round 0.95 to 0.69, no round-one join 0.60 to 1.26. Writer turns are 43% of width-1 time (s323: 40%).
- **Engine attribution (`rem_eng.py`):** all 326 s324 planning remediator spawns and all 176 planning adversary spawns started before 0.1248.0 (installed 11-26 01:31Z). The later remediator releases ran only on 8 and 17 non-planning spawns.

Built or not, by release subject:

| Item | Release | Installed in s324 | Ran on a planning step? |
|---|---|---|---|
| BL-716 findings partition and route-key directories | 0.1173.0 and 0.1178.0 | before the first pass (0.1195.0) | Yes; the fall in width-1 time is the effect, and the partition's own share is not separated |
| BL-508 siblings | 0.1246.0 | 0.1248.0 on 11-25 | No |
| BL-541 item 3 serial-remediator join | 0.1273.0 | 11-27 | No; first reading is s325 |
| One writer decides every item | 0.1261.0 | 0.1265.0 on 11-26 | No |
| 7.5a one writer per file; 7.5c silent-shard rule | not found in release subjects | | not assessed |

**4. Resumes, dead agents, cap rejections, polling**

- **Resumes** (`resumes.py`; `resumes.out`):

| Class | s323 | s324 |
|---|---|---|
| gate-rework | 18 resumes, 10.0 agent-h idle, 33 min each | 21, 16.9 h, 48 min (dev 10, dev-escalated 7, remediator 2) |
| join-refusal | 4, 0.4 h, 7 min | 7, 0.7 h, 6 min (adversary 6, remediator 1) |
| escalation | 6, 2.6 h | 6, 3.8 h |
| other | 36, 11.7 h | 18, 5.2 h |
| api-error | 0 | 0 |

  Control: the same script reads s322 join-refusal as 16 resumes and 11.2 h.
- **Dead agents** (`docs/analysis/dispatch-death-bl975/scan.sh`; `death323.out`, `death324.out`):
  - s323 reads 44 (arm A 44, channel R 8), matching the earlier report.
  - s324 reads 2 (arm A only; arm B 0, candidates 0), resumed 42 s and 19 s after death.
  - Control: 8,716 agent files scanned equal 8,716 listed, an absent token finds 0, and `api-request` is in 7,300 files.
  - `scan.sh` refused against today's `wait-for-deliverable.sh` (0.1273.0 changed the lifted line), so I ran it on the 0.1272.0 copy, `wfd-0.1272.sh`.
- **Cap rejections** (`cap_rejections.py`; `cap.out`): s323 10 of 1,033 Agent calls, s324 0 of 1,039. Control: s318 reads 53.
- **Subagent sleep polling:** the BL-514 classifier (`classify.sh`; `poll323.out`, `poll324.out`) was still running after about 50 minutes over 8,700 files and had printed only its self-probe PASS. This part is unfinished. My own proxy, not the hook's rule, counts Bash calls matching a sleep loop or a long sleep. Subagents made 92 such calls (1,250 s) in s323 and 38 calls (1,210 s) in s324. The lead made 28 calls (4 s) and 114 calls (1,785 s). Control: 101 s324 subagent Bash calls contain `sleep` at all.

**5. Long waits on agents** (`biglead2.py`; `biglead2.out`)

- I took lead gaps over 300 s that no human prompt closed and that had at least one subagent alive. That gives 69 gaps and 10.7 h. The unreconciled `roll.txt` figure is 8.6 h; the two cuts differ.
- **By step:** gate-validation[implementation] 4.55 h in 21 gaps, implementation 1.16, requirements 1.16, architecture 0.97, deploy-validate 0.77, stories-test-strategy 0.56, gate-validation[sprint-review] 0.41, carry-over-evaluation 0.30.
- **By seat alive:** dev 2.59 h, dev-escalated 1.90, ops 1.29, remediator 1.14, gate-adjudicator 0.64, analyst 0.55, architect 0.37, tea 0.33.
- **Largest gaps:** 74 min on 11-28 20:14 (one dev alive, open call a `Read`), 29 min on 11-27 23:13 (dev), 23 min and 18 min on a dev-escalated seat on 11-26.
- **What the lead could have done meanwhile:** the open call at gap start was the lead's own end-of-turn text (12 gaps, 1.6 h), `Yield` (7 gaps, 1.0 h), `Read` (2 gaps, 1.4 h) or `Bash` (5 gaps, 0.8 h). Most gaps are under 10 minutes and are armed beats. I did not test what work the lead had on hand.

**6. New opportunities, wall clock first**

All are upper bounds. They overlap each other and are not netted.

| # | Finding | Bound |
|---|---|---|
| a | `validate-escalation-resolution.sh`: 66 calls, about 4,300 s. Mean by engine: 37.6 s (0.1235.0), 77.6 (0.1241.0), 102.2 (0.1250.0), 71.2 (0.1259.0), 73.4 (0.1273.0), 88.3 (0.1277.0). On 0.1281.0 the mean is 27.5 s but the median is 0.2 s (21 calls), which may be a fix. | About 1 h of lead and agent time at s323's 11 s a call |
| b | `check-owed-derivations.sh`: 34 calls and 2,069 s in the lead, mean 61 s, none after 0.1241.0 (4 calls at 97.7 s) | 0.57 h, probably already gone |
| c | `validate-mutation-red.sh`: 920 calls, 8,513 s in subagents | Agent time, not wall clock |
| d | `check-orphaned-fn.sh` (15 calls, 593 s), `layer-drift.sh` (104 calls, 1,020 s), `gate-run.sh` (204 calls, 1,377 s) in the lead | About 0.8 h combined |
| e | Foreground lead pushes: 48 calls at 107 s | At most 1.4 h; backgrounded pushes read 0 s |
| f | The lead's `Yield` waits (6.65 h) and rounds set by one slow shard: the 74-minute dev gap on 11-28, and ops 2.4 h solo in deploy-validate | Not sized |

**Not measured, and whether it was available**
- **BL-514 classifier result:** available, still running when I stopped.
- **Admission critical path with and without waits:** transcripts available, not simulated.
- **Suite-run overlap in time and suite duration:** transcripts available, not measured.
- **Push step attribution:** the hook's `step elapsed` lines are in the push results. I stored only the first 200 characters of each result, so I did not read them.
- **Why the 74-minute dev gap on 11-28 happened, and what `Yield` does inside the harness:** not read.
- **Width-1 remediator time per engine bucket:** available from `serial_tail.py` with a small change, not run.
- **s323's installed engine for the BL-1168 comparison:** not established.
