<!-- reply 2026-11-29T22:31:50.267Z -->

Part 1 of 1. Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-build.xdj9Ov`.

**Summary**
- Every BL-1186 build-side item that was meant to ship is in the engine and was installed for s324. They shipped in 0.1189.0 and 0.1199.0, and s324 implementation ran on 0.1235.0 or later.
- s324 still ran slower than s323. The 13-wide first wave went out in one message at 21:24Z on 11-24, as the plan said. Six later stories then started 44 to 95 hours late.
- The cause was not content dependency. The wave plan's own unblock rule ("predecessor tip exists") was met 0.4 to 2.1 h in. Nothing dispatched them. The lead put gate lanes first.
- The admission wall did not recur: 7 distinct refused launches against 134 in s323. The cause is probably graph's own fix (step-down, then removal of the memory predicate), not the engine's capacity check, which returned NO-PROBE both times.
- The build half cost more per story. It ran $16.7 against $13.3. Lead calls rose from 66 to 104 per story, and from 225 to 363 once the gates are included.

**I. Items decided in section 9b, and their state in s324**

| Item | Built? (`core/` cite, release) | Installed in s324 | Effect in s324 |
|---|---|---|---|
| Wave plan by content only, successor on predecessor tip | `_dispatch-protocol.md:205-232`, 0.1189.0 | Yes (plan 21:20Z) | The plan obeyed it, execution did not (below). |
| One dispatch script per story | `dispatch-story.sh`, `implementation.md:126`, 0.1189.0 | Yes | 23 calls in implementation sessions against 0 in s323. |
| Per-story bookkeeping script | `story-transition.sh`, `implementation.md:703`, 0.1189.0 | Yes | 35 calls. `snapshot-update` still ran 828 times across all sessions. |
| Dev runs the handoff check last | `dev.md:350`, 0.1189.0 or 0.1199.0. I could not see which. `--dev-check` does not exist in the engine (0 matches; control: `dev.md:350` matches). | Yes | The validator was the last Bash call in 19 of 41 dev seats, against 13 of 32 in s323. |
| Run summaries, not logs | `dev.md:341-347` | Yes | Not measured (graph commits not diffed). |
| Cut dead step sections | 0 matches for "Task list", "self-validate" or "TaskCreate" in `implementation.md`. The file is still 56,858 B (749 lines), up from 52,676 B. | Yes | The file grew despite the cut. |
| Capacity check before wave 1 | `implementation.md:130`, `suite-admission.sh`, 0.1189.0 | Yes | Ran twice and printed `NO-PROBE`. Graph declares no `AI_DLC_SUITE_ADMISSION_PROBE`, so it admitted nothing and refused nothing. |
| Single-flight admission call | `suite-admission.sh` | Yes | Seats made 124 Bash calls to it (s323: 0). With no probe declared it passes straight through. |
| Refusal escalation | `suite-admission.sh` | Yes | Counts probe refusals only, so it had nothing to count on graph. |
| BL-1166 pre-reviewer | `dev.md` | Yes | 24 spawns, $4.9, 10.1 min in all. About 9 of 24 returned findings (first 150 chars read). |
| BL-838 dev seat | In the archive. Roles ran unchanged: dev on sonnet, dev-escalated on opus. | n/a | n/a |
| BL-397 evidence sections | Open (`docs/backlog.md:1748`) | n/a | No new measurement. |
| Graph PR #1340 (step-down 8, 6, 4) | Consumer side | Yes | Refusal lines still show `8 x 1.25 + 16 = 26.00 GiB`, as a first-line readout. |
| `dev/tooling/pytest-admission-no-memory` | Consumer side. The tip is an ancestor of the sprint branch. | Dev record 11-27 | Refusals recurred once after it (11-28T20:11, QA 4-1) with the old predicate in its worktree. |

On the BL-1186 numbers, the wave plan, its "held" lines and the "serial chain" quote are from `wave-plan.md` and the lead transcripts. The release versions and `file:line` cites are from `core/` at 0.1281.0.

**I. Measured effect, s324 against s323** (derivation: `out.efQCR6/spawns.jsonl`, `steps.csv`, and scripts `devstory.py`, `tl2.py`, `gaps.py`, `adm.py`, `adm3.py`)

| | s323 | s324 |
|---|--:|--:|
| Build-label elapsed h (lead calls) | 5.8 (1,183) | 13.1 (1,968) |
| Build spawns / $ at one-hour cache-write rate | 118 / 240.1 | 154 / 317.3 |
| Build $ per story | 13.3 (18 stories) | 16.7 (19 stories) |
| Gate-label elapsed h (operator wait) | 10.5 (0.3) | 50.5 (27.8) |
| Gate-label lead calls | 2,876 | 4,928 |
| Compactions, build plus gates | 54 | 39 |
| Dev seats / $ | 32 / 162.5 | 41 / 219.3 |
| First-dispatch seats | 17 / $116.8 | 19 / $173.6 |
| Rework or fix seats | 15 / $45.7 | 22 / $45.7 |
| Dev $ per story, matched stories | 9.5 | 10.6 |
| Dev seats per story, matched stories | 1.82 | 1.58 |
| Dev minutes per story, matched stories | 94 | 86 |
| Dev idle gaps over 5 min | 37 gaps, 1,073 min | 24 gaps, 1,044 min |

- **Matching and cache-write rates.** Per-story rows match on the story id in the spawn description. The five-minute cache-write rate for the build half alone was not derived. The whole-sprint ratio is 0.845 (1,427.7 over 1,690.1), so the build half is about $268, scaled and not derived.
- **Opus seats.** Escalated (opus) seats rose from 7 to 16. The 16 includes the sprint-review fix seats.
- **Dispatch-guard refusals.** 120 errored `Agent` calls across all roles in the implementation sessions. 62 name a missing `Deliverable:` line. Dev-class refusals were 5, against 47 dev-class dispatches accepted.
- **Waves.** s324 dispatched in six clusters: +0 h (13 wide), +3.0 h (5.9, a story added mid-sprint), +44.2 h (1.2 and 2.2), +52.9 h (1.3), +73.6 h (3.2), +94.7 h (1.4). s323 had five clusters over 24 h: widths 9, 1, 1, 4, 2.
- **Reads of `implementation.md` by the lead.** 348 reads succeeded and 0 were denied. s323 had 55 denials. The snapshot read denials fell from 56 to 11, and the digest read denials from 32 to 23.

**Late starts, why, and merges** (`tl2.py`; merge times are UTC from graph first-parent history)

| Story | Dispatch | Late by | Merge | Why late |
|---|---|--:|---|---|
| 1.2 | 11-26 17:36 | 44.2 h | 11-27 02:09 | Plan said held on 1.1's tip and probe (ii). Both were ready at about 21:50Z on 11-24. |
| 2.2 | 11-26 17:36 | 44.2 h | 11-26 21:02 | Needed only 2.1's tip, which existed at 21:56Z on 11-24. A shared file is not a reason to serialize. |
| 1.3 | 11-27 02:18 | 52.9 h | 11-27 17:11 | The stories step wrote "serial chain: 1.3, 3.2, 5.1" as an ordering edge, which the lead re-derived at 17:30Z on 11-26. 5.1 had merged at 19:07Z. |
| 3.2 | 11-27 22:58 | 73.6 h | 11-28 15:20 | Behind 1.3 under the same chain. Then live ops reads, then an operator pool-manager decision at 22:57Z. |
| 1.4 | 11-28 20:05 | 94.7 h | 11-28 23:49 | Genuinely external: the operator's own press after the deploy of 1.2 and 1.3. |

- **Lead's own wording.** At 17:33Z the advisor's advice, recorded by the lead, was "dispatch wave-B devs (1-2, 2-2) before grinding gate lanes". The lead's own recap says the same.
- **Wave-1 merges.** Wave 1 (13 stories) merged between 11-25T03:59Z and 11-26T20:38Z, which is 40.7 h for 13 stories, about 3.1 h each. 1.1, 2.1, 5.1 and 5.6 merged together at 19:07 to 20:38Z on 11-26, after the lead hand-synced the planning copy (`planning=draft` against `story=review`) in five held worktrees.
- **Operator hold.** An operator gate-3 hold on 7 stories ran from 06:09Z to 18:17Z on 11-25.

**Admission wall, s324 against s323** (`adm.py` and `adm3.py`; control token `NEVERPRESENT_x9q` returned 0)

| | s323 | s324 |
|---|--:|--:|
| Refused result blocks | 145 | 23 |
| Distinct (agent, predicate line) | 139 | 21 |
| Real launch refusals | not counted separately | 7, on 4 agents |

- **s324 breakdown.** The other 14 distinct readings are source listings of `pytest_admission.py` and refusals from other windows. The 7 real refusals are QA 5-6 (1), dev 2-2 rework (1), dev 1-3 (3), and QA 4-1 (2). Dev 1-3 waited 25.4 min from 02:34:46Z to 03:00:11Z on 11-27. QA 4-1 waited at least 22 min.
- **Comparability.** The previous report counted 134 distinct. Mine is 139 on the same definition family, a floor.
- **Lower-bound agent-minutes.** About 47 in s324 (25 + 22), against 1,149 in s323.
- **Critical path.** The 1-3 wait sat on the 5.1, 1.3, 3.2 chain, and the 4-1 wait sat on 4.1's gate. Together they are at most about 0.8 h of wall. They do not extend the final merges at 23:11Z to 23:58Z on 11-28. The wall did not recur.

**J. Critical path of s324 implementation**
- **Chain.** 5.1 dev (11-24 21:24Z, 23 min) waits 44.4 h of gate lanes and the planning-copy sync, and merges 11-26 19:07Z. The lead dispatches 1.3 at 02:18Z, 7.2 h later. It merges 11-27 17:11Z. 3.2 dispatches at 22:58Z, 5.8 h later, and merges 11-28 15:20Z. 1.4 dispatches 20:05Z and merges 23:49Z. 4.1 (23:11Z) and 5.4 (23:58Z) end the step.
- **5.4 and 4.1.** 5.4's code was ready 11-24T23:23Z and merged 11-28T23:58Z. AC6 orders 5-2 first. I did not establish why the merge waited until 11-28. 4.1's dev ran 8 min, then its clean smoke run held it for 98 h.
- **Span.** The calendar span is 98.6 h (11-24 21:24Z to 11-28 23:58Z). The in-session figures are 63.6 h elapsed (13.1 h build plus 50.5 h gates), of which 30.7 h is operator wait.
- **Early-dispatch scenario.** 1.2, 1.3 and 2.2 go at +0.5 h on predecessor tips, and 3.2 at about +2 h. They enter the lead-serial lanes at 3.1 h per merge. The last wave-1 merge falls at about +47 h, and 5 extra stories add about +16 h, so the bound is about +63 h against +98.6 h actual.
- **Bound.** Saving at most 35 to 51 h of calendar span. This is an upper bound and assumes the gate lanes keep their pace. 1.4 (the operator's press), 4.1 (clean smoke) and 5.4/5.8/5.9 stay as they were. The in-session share cannot be separated; scaled by span, it is at most 12 h of the 33 h of non-operator in-session time (an assumption).

**K. New opportunities**

| # | Opportunity | Evidence | Bound |
|---|---|---|---|
| 1 | The join beat prints `UNBLOCKED: <story>` and dispatches via `dispatch-story.sh` for every held story whose predecessor branch has a dev report. | 1.2, 2.2 and 1.3 sat 44 to 53 h; unblock text in `wave-plan.md`. | 35 to 51 h calendar |
| 2 | Stories step marks "ordering edges" separately from content edges, and the wave script ignores ordering-only ones. | 1.3 and 3.2 story files say the spine "leaves the order to the lead". | part of #1 |
| 3 | A dev's final handoff check triggers gate 1 directly, with the lead not in the loop. | Wave-1 lag 0.8 to 0.9 h for 4 stories (lead in recovery after compaction, which occurred 6 times in 2.5 h). | about 1 h on wave 1 |
| 4 | `story-transition.sh` syncs the planning copy to the story status. | Five worktrees failed `check-stories`, and 1.1, 2.1, 5.1 and 5.6 merged together. | about 1 to 3 h of lead |
| 5 | Remove the NO-PROBE capacity check at `implementation.md:130`, or make it read graph's own `--admit-only`. It is vacuous on graph. | 2 NO-PROBE results. | NOTE |
| 6 | Dev standby cache rewrites: 24 idle gaps, 1,044 min. | `gaps.py`. | small, $ |

**Not measured, and whether it was available**
- Per-story lead calls. Available from the transcripts, not done.
- Gate internals, which belong to another reader.
- Item 10, run summaries against logs. Available in graph git, not done.
- Why 5.4 and 5.8 merged late, and why 1.3's gate-1 attribution reads 17:09Z.
- s321 and s322 per-story tables, which `devstory.py` prints. Their stories label differently.
- `--dev-check`, which does not exist. The last-action item is carried by `dev.md:350` as prose only.

<!-- reply 2026-11-29T22:32:30.318Z -->

The Write of `findings.md` was denied by a hook, so there is no findings file. I also wrote `README.md` in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-build.xdj9Ov/`, but it names `findings.md` and is only partly right. My earlier long message holds the full findings; it may have been cut in transit. I can resend it as numbered messages of at most 3,000 characters if you ask. Scripts and outputs are in the same scratch directory.

**Summary**
- The BL-1186 build-side items are in the engine from 0.1189.0 and 0.1199.0. They were installed for s324, whose implementation ran on 0.1235.0 or later.
- s324 still ran slower than s323. Wave 1 (13 devs) went out in one message at 21:24Z on 11-24. Six later stories started 44 to 95 h late.
- Content dependency did not cause the late starts. The plan's own unblock rule (predecessor tip exists) was met 0.4 to 2.1 h in, and the lead put gate lanes first.

**Top findings**
1. **Late starts (DEFECT).** 1.2 and 2.2 started 44.2 h late, 1.3 52.9 h, 3.2 73.6 h, and 1.4 94.7 h. Only 1.4 had an external gate (the operator's press after the deploy). 1.3 and 3.2 waited behind an "ordering edge" the stories step wrote: "serial chain 1.3, 3.2, 5.1". The calendar span was 98.6 h. Dispatching on predecessor tips would end it at about 63 h. That saves at most 35 to 51 h calendar, an upper bound that assumes the lanes keep their pace (3.1 h per merge). The in-session share is not separable; scaled by span it is at most about 12 h, an assumption.
2. **Admission wall did not recur.** There were 7 real launch refusals on 4 agents, with at least 47 agent-minutes waiting. s323 had 134 distinct refusals and 1,149 agent-minutes. Critical-path effect is at most about 0.8 h.
3. **Cost per story rose.** Build-half spend was $16.7 a story against $13.3, at the one-hour cache-write rate. Lead calls were 104 against 66 per story (363 against 225 with gates). Gate-label elapsed time was 50.5 h against 10.5 h, of which 27.8 h was operator wait.

**Verification of the inventory reader's input**
- **Probe setting.** Graph's `.claude/settings.json` has 0 matches for `AI_DLC_SUITE_ADMISSION_PROBE`. The control, `AI_DLC_`, matches 10 lines in the same file.
- **Capacity check.** Both runs of the `suite-admission.sh` capacity check printed `NO-PROBE`, so the engine's admission items are inert on graph. The improvement comes from graph's own change.
- **Memory-refusal bypass line.** I did not find the 2026-11-28T20:33Z operator-bypass line in the sprint-branch snapshot. A refusal at 20:33:22Z by the 4-1 QA agent does exist in its transcript.

**Contradicts the brief or another report**
- `--dev-check` does not exist in the engine. The "dev runs the handoff check last" item is prose at `dev.md:350`. The validator was the last Bash call in 19 of 41 dev seats.
- `implementation.md` is 56,858 B (749 lines), larger than the 52,676 B the previous report recorded, despite the dead-section cut.

I found no BLOCKER.
