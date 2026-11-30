<!-- reply 2026-11-29T22:35:52.235Z -->

**Step reader `step-architecture`, PART 1 of 3: summary, whether the step ran, A, B**

**Summary**
1. In s324 both steps ran. Architecture was 15:58Z to 23:16Z on 2026-11-23 and ui-direction was 21:07Z to 21:17Z on 11-24. Both ran entirely on engine 0.1235.0. It was installed 11-23 10:33 EST and replaced by 0.1241.0 on 11-25 (`engine-timeline.txt`). Every batch-261 release (0.1184 to 0.1194) was therefore installed for the whole step. None was installed for s323, because graph pulled 0.1177 to 0.1195 only on 11-20, after s323's architecture.
2. Architecture plus its gate took 7.29 h elapsed in s324, against 5.2 h in s323. Subagent spend was $221.8 at the one-hour cache-write rate and $187.8 at the five-minute rate, against $130.0 and $112.1.
3. The sprint was bigger, which explains part of that. The spine was 155 KB against 109 KB. Party findings were 157 against 121. Party plus elicitation repair entries were 242 against about 150.
4. The step's built features worked where they were exercised. The `architecture-close.sh` call took 11 seconds against about 27 minutes for the old close. `architecture-prenonce.sh` ran three times and passed. s323's three record-format gate FAILs did not recur. Compaction recovery and step re-reads fell from 0.41 h to 0.13 h.
5. The gate is the new problem. The architecture gate took 174 minutes and six adjudication passes, against 52 minutes in s323. Five of the six failed on Check 29, grading the requirements `SPEC.md`, not the architecture. The step also needed four adversarial passes against two, with a Rule 8 CAPPED stop.
6. The step asked the operator four times. Each time the marked recommendation was taken. The waits total 66.9 minutes. No decision-pending block (`DECISION PENDING`) was used, so the 0.1194.0 proceed-on-recommendation route was not exercised.
7. ui-direction ran one ux seat for 8.4 minutes and $1.7. It produced a 36.5 KB mockup file and caught a real implementation FAIL (Check 9, story 5.3).

**Did the steps run, and in what form (control included)**
- `spawns.jsonl` for s324 holds 145 spawns labelled `architecture`, 6 labelled `gate-validation[architecture]` and 1 labelled `ui-direction`. The control is the same query on s323 (68 and 1), which is non-zero.
- Lead sessions are `6192971c` (architecture and gate, 6,739 lines) and `a8a5d24b` (ui-direction, inside a long session). Both contain the `snapshot-update.sh --set current_step_file architecture.md` and `ui-direction.md` entry lines.
- The variant was carry-over. Requirements has no gate of its own, so the architecture planning gate also grades requirements, and Check 29 grades `SPEC.md` there.
- The ledger label `gate-validation[architecture]` shows only 0.68 h and $5.4, but the real gate window is 20:22Z to 23:16Z (174 min). I use my own windows from tool timestamps (`parts324.py`, `leadparts.py`).

**A. What the step is told to do**
Engine files at 0.1235.0: `steps/architecture.md` is 22,171 B, 355 lines, 1 code block (the fast-track awk predicate at `:313`). `ui-direction.md` is 3,749 B, 77 lines, 0 code blocks. Graph's installed copies are byte-identical at 0.1235. At 0.1281 `architecture.md` differs by one line (`:51`, the 16 KB chunked Read) and is 22,268 B. The consumer extension that touches the gate is `extensions/checks/gate-validation-domain.md` (checks 902, 914, 917).

Parts of architecture.md, in order:

| Part | Lines | Purpose |
|---|---|---|
| Step entry | `:15-16` | set `current_step_file` |
| §0 analyst, J3 deferrals | `:18-47` | as-is digest |
| §1 context | `:49-51` | read PRD and brief |
| §2 one architect chain | `:53-116` | write spine, run `lint_spine`, join on chain record |
| §2 history rotation, Rule 26, HPE, spike, 2d, 2e | `:131-261` | judgment prose for the architect, 7,633 B (34% of file) |
| §3 readiness | `:263-283` | route design findings to architect or pm |
| §4 cycle | `:285-324` | party, elicitation, adversarial, fast-track predicate |
| §4a close and prenonce | `:326-340` | `architecture-close.sh`, `architecture-prenonce.sh` |
| Vocabulary check | `:344` | last action before the gate |
| §5 gate | `:346-355` | `gate-run.sh arms`, then READ AND FOLLOW stories |

Procedure a script already carries: the predicate, the index and changelog and commit (`architecture-close.sh`), the format arms (`architecture-prenonce.sh`), brief rendering (`render-brief.sh`, `gen-round-briefs.sh`) and the gate program (`gate-run.sh`). About 12 KB of the file is judgment prose and the rest is dispatch procedure.

ui-direction.md parts: step entry `:15`; §0 one ux dispatch `:17-33`; §1 mockups `:35-44`; §2 accessibility `:46-57`; §3 present non-blocking `:59-68`; §4 write file `:70-73`; §5 proceed `:75-77`. Mostly dispatch procedure.

**B. Cost per part, s324 (windows from lead tool timestamps; spawns from the ledger)**
Dollars are the ledger rate (one-hour cache write). Multiply by 0.847 for the five-minute rate; that is the step-level ratio 187.8/221.8. Lead-active minutes use gaps of 300 s or less.

| Part | Wall min | Lead-active min | Lead calls | Spawns | Agent-min | $ (1h) |
|---|--:|--:|--:|--:|--:|--:|
| P0 analyst, P1 authoring chain (to 16:39) | 41 | 18.6 | 83 | 2 | 32.9 | 15.9 |
| P2 readiness plus ADR fold | 31 | 20.8 | 79 | 3 | 35.4 | 15.1 |
| P3 party, 32 seats in one wave | 16 | 4.1 | 35 | 33 | 122.0 | 45.7 |
| P4 party repair, 7 parts plus lane plus fan-in | 44 | 28.3 | 106 | 17 | 94.5 | 23.2 |
| P6 elicitation, 6 parts plus cross | 24 | 23.6 | 115 | 7 | 84.9 | 25.1 |
| P7 elicitation repair | 18 | 18.0 | 84 | 15 | 31.5 | 8.7 |
| Adversarial p1 / repair | 11 / 13 | 5.7 / 12.8 | 27 / 37 | 7 / 8 | 46.6 / 19.3 | 18.6 / 5.2 |
| Adversarial p2 / repair | 11 / 11 | 20.3 for both | 66 for both | 7 / 10 | 36.9 / 14.6 | 15.3 / 3.9 |
| Adversarial p3 | 11 | 10.9 | 27 | 7 | 31.2 | 13.2 |
| CAPPED stop (operator ask) | 20 | 0.9 | 11 | 0 | 0 | 0 |
| p3 repair plus p4 verify, then close | 13 | 12.9 | 51 | 4 + 7 | 33.8 | 13.4 |
| **Cycle subtotal** | **264** | **177** | | **134** | **~550** | **~203** |
| Gate pass 1 / 2 / 3 | 34 / 22 / 18 | 33.9 / 18.4 / 17.9 | 219 / 49 / 61 | 5 / 5 / 4 | 14.5 / 21.6 / 17.4 | 3.1 / 4.3 / 3.4 |
| Gate pass 4 / 5 (46 min ask) / 6 and close | 23 / 60 / 17 | 22.7 / 13.9 / 16.9 | 88 / 88 / 102 | 4 / 3 / 3 | 7.5 / 7.5 / 7.2 | 3.8 / 2.3 / 1.8 |
| **Gate subtotal** | **174** | **123** | | **24** | | **18.7** |

The "Gate pass 4" agent-minutes of 80.7 in the ledger are a resume artifact. The p5 dedup remediator finished at 21:52 and was resumed at 22:54, so I show 7.5 as the real figure. The gate spawn count of 24 includes the remediators, so the cycle and gate spawn counts add to the 158 in the window, not the 152 in the ledger.

ui-direction: 1 ux spawn, 8.4 agent-min, $1.7. Lead active 2.4 min. The window includes one compaction (21:15:57) and a recovery of about 1.5 minutes. It is on the critical path (the lead waits at the join), so 10 minutes of wall.

Class split of the lead's time, architecture plus gate, in hours of active time:

| Class | s323 | s324 |
|---|--:|--:|
| idle-wait | 0.01 | 2.31 |
| other | 1.96 | 1.61 |
| merge | 0.65 | 0.50 |
| snapshot | 0.29 | 0.31 |
| gate-run | 0.16 | 0.19 |
| dispatch | 0.12 | 0.19 |
| compaction-recovery | 0.18 | 0.07 |
| step-reread | 0.23 | 0.06 |
| repair | 0.19 | 0.08 |

`classes.jsonl` via `stepcost.py`. Gap time (idle) is 0.73 h agent wait and 1.26 h in the "other" class, of which 1.1 h is the operator wait.

**Where parts could not be separated.** P3's party dispatcher is nested (one `general-purpose` seat dispatches 32 seats), so its 33 spawns are a single wave and I cannot split the dispatcher's own time from the seats'. Gate passes 5 and 6 share a window with the 46-minute operator ask. Lead calls are tool calls, not model calls.

[PART 1 of 3 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:36:05.637Z -->

step-architecture: s324 architecture+gate 7.29 h, $221.8 (1h) / $187.8 (5m) vs s323 5.2 h, $130.0/$112.1. Whole step ran on engine 0.1235.0 (every batch-261 release installed; none was for s323).
1. BLOCKER-class wall: carry-over architecture gate took 174 min, 6 passes (s323: 52 min). 5 of 6 FAILed Check 29 grading requirements SPEC.md (graders applied different criteria; repairs introduced new defects: dup prose, CAP-17 pointer). Gate spawns only $18.7; cost is lead time (123 min active) + 46 min operator ask.
2. 4 AskUserQuestion, all took (Recommended), waits 19.1+0.5+1.2+46.1 = 66.9 min; 0 DECISION PENDING blocks (0.1194 route unused). Rule 8 CAPPED at p3 (2 repair-introduced CRITICALs), p4 verify 0 findings. Adversarial passes 4 x 7 shards vs 2 x 5 in s323.
3. Built and worked: architecture-close.sh (11 s vs ~27 min), architecture-prenonce.sh (3 runs, E1-E3 PASS; s323's Check 2/15/35 FAILs did not recur; it does not cover Check 15), step-label leak fixed (0.1189). Compactions 13->6; recovery+reread 0.41->0.13 h. Defect: gen-round-briefs baked wrong skill into 6 elicitation briefs (5 min + 6 resumes; fixed 0.1240, after step). Ledger row gate-validation[architecture] (0.68 h) understates the gate (real 2.9 h).
ui-direction: 1 ux seat 8.4 min $1.7, 36.5 KB mockups, caught Check 9 FAIL on story 5.3 (code fixed) - keep artifact, make dispatch background/conditional.
Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-architecture.Yfw4eH

<!-- reply 2026-11-29T22:37:10.236Z -->

**Step reader `step-architecture`: full findings (parts A to J). Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-architecture.Yfw4eH`. The `README.txt` there names each script and its output.**

## Summary
1. s324 ran both steps. Architecture ran 15:58Z to 23:16Z on 11-23, and ui-direction ran 21:07Z to 21:17Z on 11-24. Both ran entirely on engine 0.1235.0. It was installed 11-23 10:33 EST and replaced by 0.1241.0 on 11-25 (`engine-timeline.txt`).
2. Every batch-261 release (0.1184 to 0.1194) was installed for all of s324. None was installed for s323, because graph pulled 0.1177 to 0.1195 only on 11-20, after s323's architecture ran.
3. Architecture plus its gate took 7.29 h in s324, against 5.2 h in s323. Subagent spend was $221.8 at the one-hour cache-write rate and $187.8 at the five-minute rate, against $130.0 and $112.1. The sprint was larger, which explains part of that:

   | | s324 | s323 |
   |---|--:|--:|
   | Spine | 155 KB | 109 KB |
   | Party findings | 157 | 121 |
   | Party plus elicitation repair entries | 242 | about 150 |

4. The built features worked where they were exercised:
   - `architecture-close.sh` took 11 s, against about 27 min for the old close.
   - `architecture-prenonce.sh` ran three times and passed each time.
   - s323's three record-format gate FAILs did not recur.
   - Compaction recovery plus step re-reads fell from 0.41 h to 0.13 h.
5. The gate is the new problem. It took 174 min and six passes, against 52 min in s323. Five of the six passes failed Check 29, grading the requirements `SPEC.md`, not the architecture.
6. The cycle needed four adversarial passes against two. It ended in a Rule 8 CAPPED stop at pass 3.
7. The step asked the operator four times. Each time the marked recommendation was taken, and the waits total 66.9 min. No `DECISION PENDING` block was used.
8. ui-direction was one ux seat: 8.4 min, $1.7, a 36.5 KB mockup file. That file caught a real implementation FAIL (Check 9, story 5.3).

## Did the steps run, with a control
- **s324 spawns.** `spawns.jsonl` for s324 holds 145 spawns labelled `architecture`, 6 labelled `gate-validation[architecture]`, and 1 labelled `ui-direction`. The control is the same query on s323 (68 and 1 spawns), which is non-zero.
- **Lead sessions.** `6192971c` ran architecture and the gate. `a8a5d24b` ran ui-direction inside a long session.
- **Variant.** The variant was carry-over. Requirements has no gate of its own, so the architecture planning gate also grades requirements. Check 29 grades `SPEC.md` there.
- **Gate window.** The ledger row `gate-validation[architecture]` shows only 0.68 h and $5.4. The real gate window is 20:22Z to 23:16Z, which is 174 min. I use my own windows from tool timestamps.

## A. What the step is told to do
**Files at 0.1235.0**
- `architecture.md`: 22,171 B, 355 lines, one code block (the fast-track predicate, `:313`). At 0.1281 it is 22,268 B and differs by one line (`:51`, a chunked-Read instruction).
- `ui-direction.md`: 3,749 B, 77 lines, no code blocks.
- Graph's installed copies equal core at 0.1235.
- The consumer extension that touches the gate is `extensions/checks/gate-validation-domain.md` (checks 902, 914, 917).

**Parts of `architecture.md`**

| Part | Lines | Purpose |
|---|---|---|
| Step entry | `:15-16` | set `current_step_file` |
| §0 analyst, J3 deferrals | `:18-47` | as-is digest |
| §1 context | `:49-51` | read PRD and brief |
| §2 one architect chain | `:53-116` | write spine, run `lint_spine`, join on chain record |
| §2 history rotation, Rule 26, HPE, spike, 2d, 2e | `:131-261` | judgment prose for the architect, 7,633 B (34% of file) |
| §3 readiness | `:263-283` | route design findings to architect or pm |
| §4 cycle | `:285-324` | party, elicitation, adversarial, fast-track predicate |
| §4a close and prenonce | `:326-340` | `architecture-close.sh`, `architecture-prenonce.sh` |
| Vocabulary check | `:344` | last action before the gate |
| §5 gate | `:346-355` | `gate-run.sh arms`, then READ AND FOLLOW stories |

**Procedure a script already carries.** The predicate, close, index, changelog and commit (`architecture-close.sh`), the format arms (`architecture-prenonce.sh`), brief rendering (`render-brief.sh`, `gen-round-briefs.sh`), and the gate program (`gate-run.sh`). About 12 KB of the file is judgment prose; the rest is dispatch procedure.

**Parts of `ui-direction.md`**

| Part | Lines |
|---|---|
| Step entry | `:15` |
| §0 one ux dispatch | `:17-33` |
| §1 mockups | `:35-44` |
| §2 accessibility check | `:46-57` |
| §3 present, non-blocking | `:59-68` |
| §4 write file | `:70-73` |
| §5 proceed | `:75-77` |

## B. Cost per part, s324
**Method.** Windows come from lead tool timestamps (`leadparts.py`). Spawns, agent-minutes and dollars come from the ledger (`parts324.py`). Dollars are at the one-hour cache-write rate; multiply by 0.847 for the five-minute rate (the step-level ratio 187.8/221.8). Lead-active minutes use gaps of 300 s or less.

| Part | Wall min | Lead-active min | Lead calls | Spawns | Agent-min | $ (1h) |
|---|--:|--:|--:|--:|--:|--:|
| P0 analyst and P1 authoring chain (15:58 to 16:39) | 41 | 18.6 | 83 | 2 | 32.9 | 15.9 |
| P2 readiness plus ADR fold | 31 | 20.8 | 79 | 3 | 35.4 | 15.1 |
| P3 party, 32 seats in one wave | 16 | 4.1 | 35 | 33 | 122.0 | 45.7 |
| P4 party repair (7 parts, lane, fan-in) | 44 | 28.3 | 106 | 17 | 94.5 | 23.2 |
| P6 elicitation (6 parts plus cross) | 24 | 23.6 | 115 | 7 | 84.9 | 25.1 |
| P7 elicitation repair | 18 | 18.0 | 84 | 15 | 31.5 | 8.7 |
| Adversarial p1 | 11 | 5.7 | 27 | 7 | 46.6 | 18.6 |
| p1 repair | 13 | 12.8 | 37 | 8 | 19.3 | 5.2 |
| Adversarial p2 | 11 | 20.3 (p2 with its repair) | 66 (same) | 7 | 36.9 | 15.3 |
| p2 repair | 11 | (included above) | (included above) | 10 | 14.6 | 3.9 |
| Adversarial p3 | 11 | 10.9 | 27 | 7 | 31.2 | 13.2 |
| CAPPED stop (operator ask) | 20 | 0.9 | 11 | 0 | 0 | 0 |
| p3 repair plus p4 verify, then close | 13 | 12.9 | 51 | 4 + 7 | 33.8 | 13.4 |
| **Cycle subtotal** | **264** | **177** | | **134** | **about 550** | **about 203** |
| Gate pass 1 | 34 | 33.9 | 219 | 5 | 14.5 | 3.1 |
| Gate pass 2 | 22 | 18.4 | 49 | 5 | 21.6 | 4.3 |
| Gate pass 3 | 18 | 17.9 | 61 | 4 | 17.4 | 3.4 |
| Gate pass 4 | 23 | 22.7 | 88 | 4 | 7.5 | 3.8 |
| Gate pass 5 (includes 46 min ask) | 60 | 13.9 | 88 | 3 | 7.5 | 2.3 |
| Gate pass 6 and close | 17 | 16.9 | 102 | 3 | 7.2 | 1.8 |
| **Gate subtotal** | **174** | **123** | | **24** | | **18.7** |

- **Pass 4 agent-minutes.** The ledger shows 80.7 for pass 4. That is a resume artifact: the p5 dedup remediator finished at 21:52 and was resumed at 22:54 (a 61-minute gap in its transcript). I show 7.5.
- **Spawn count.** Cycle plus gate adds to 158, against 151 in the ledger window, because the passes overlap window edges.

**ui-direction.** One ux spawn, 8.4 agent-min, $1.7, and 2.4 lead-minutes. One compaction hit at 21:15:57, costing about 1.5 min of recovery. The step is on the critical path, so it adds about 10 min of wall.

**Four-sprint comparison, architecture plus gate (plus ui-direction where it ran), from `stepcost.py`**

| | Elapsed h | $ at 1h | $ at 5m | Compactions | Operator wait h |
|---|--:|--:|--:|--:|--:|
| s321 | 9.96 | 263.5 | 237.9 | 4 | 0 |
| s322 | 5.72 | 109.9 | 99.8 | 6 | 0 |
| s323 | 5.32 | 131.3 | 113.2 | 13 | 0 |
| s324 | 7.46 | 223.5 | 189.3 | 6 | 1.1 |

My s323 architecture plus gate figure (130.0 and 112.1) reproduces the previous report's.

**Lead-time class split, architecture plus gate (active hours; classes from `classes.jsonl`)**

| Class | s323 | s324 |
|---|--:|--:|
| idle-wait | 0.01 | 2.31 |
| other | 1.96 | 1.61 |
| merge | 0.65 | 0.50 |
| snapshot | 0.29 | 0.31 |
| gate-run | 0.16 | 0.19 |
| dispatch | 0.12 | 0.19 |
| compaction-recovery | 0.18 | 0.07 |
| step-reread | 0.23 | 0.06 |
| repair | 0.19 | 0.08 |

Gap time in s324 is 0.73 h of agent wait and 1.26 h in the "other" class, of which 1.1 h is operator wait.

**Spawns by role, s324 against s323 (architecture plus gate, $ at 1h)**

| Role | s324 spawns | s324 $ | s323 spawns | s323 $ |
|---|--:|--:|--:|--:|
| Adversary | 35 | 83.9 | 15 | 45.2 |
| Remediator | 60 | 48.8 | 24 | 33.1 |
| Architect | 10 | 43.2 | 6 | 23.9 |
| Tea | 8 | 14.4 | 5 | 15.4 |
| Gate adjudicator | 18 | 12.5 | 6 | 4.2 |
| Dev | 8 | 5.6 | 5 | 4.7 |
| Pm | 10 | 4.5 | 6 | 3.6 |
| Analyst | 1 | 7.0 | 0 | 0 |
| General-purpose (party dispatcher) | 1 | 1.9 | 0 | 0 |
| Total | 151 | 221.8 | 67 | 130.0 |

**Parts that could not be separated.** P3's party dispatcher is nested (one `general-purpose` seat dispatches 32 seats), so I cannot split its own time from the seats'. Gate passes 5 and 6 share a window with the 46-minute operator ask.

## C. What each part produced
In graph at `_bmad-output/planning-artifacts/s324/` unless noted.

| Part | Output |
|---|---|
| P0 analyst | `architecture-context.md` |
| P1 chain | `architecture-chain.md` (16.3 KB record), `architecture-spine/ARCHITECTURE-SPINE.md` (155 KB, 608 lines, 6 AD headings, 23 distinct AD ids), `architecture-spine-lint.json` |
| P2 readiness and fold | `implementation-readiness-architecture.md`, `architecture-readiness-repair-p1/p2.md` (PRD R-1 to R-7), `architecture-fold.md` (23.7 KB), `docs/adr/ADR-S324-1..6`, `docs/architecture.md` (1,980 lines). Commits `b23528632` and `1634e3d9a`. |
| P3 party | 32 seat files in `_bmad-output/party-mode/s324/`: architect 44 findings (18 major), dev 38 (10), pm 16 (5), tea 59 (39), so 157 findings, 72 major, 0 critical |
| P4 party repair | `architecture-party-repair-p1.md` (114 KB), `architecture-party-serial-repair-p1.md` (86 KB) |
| P6/P7 elicitation | elicitation record, `ARCHITECTURE-SPINE-elicitation-repair-p1.md` (40 KB) and serial |
| Adversarial passes | `ARCHITECTURE-SPINE-adversarial-p1..p4.md`, `-repair-p1..p4.md`, `-serial-repair-p1..p3.md`, `-resolution-p3.md` |
| Close | `changelog-architecture.md` (3.5 KB, 16 records inventoried), `docs/architecture-index.md`, commit `2e52df97c` |
| Gate | six `planning-2026112*` adjudication verdicts, `gate-planning-repair-p1..p6.md` |

## D. Who reads what it produced
These are counts of distinct agents with at least one executed, non-error Read, Bash, Grep or Edit mentioning the path (`readers.py`).

- **Spine (`ARCHITECTURE-SPINE.md`).** Read by stories architect 33, remediator 31, adversary 21, dev 9, sm 8, tea 8, pm 7, plus implementation gate adjudicator 13, dev-escalated 6, and sprint-review architect 3. Implementation `dev` reads it too (the s323 count of zero did not hold).
- **`docs/architecture.md`.** Read by stories architect 5, sprint-review architect 3, implementation code-reviewer-escalated 3, remediator 3, dev-escalated 2, and others.
- **`docs/adr/ADR-S324`.** Read by stories remediator 14, adversary 9, architect 7, tea 6, implementation-gate adjudicator 6, implementation qa 5.
- **`architecture-index.md`.** Zero readers besides the lead that wrote it. The control is the lead file itself, which counts 1. The s323 figure was 3 of 1,138.
- **`changelog-architecture.md`.** Read by 7 gate adjudicators and by nothing else.
- **`ui-mockups.md`.** Read by implementation-gate adjudicators 10 (one per gate pass), retro adjudicators 4, dev 1 (plus 1 more at a gate), and dev-escalated 1. The control is the ux writer, who counts 1.
- **Window caveat.** Reader lists come from transcript files modified after 11-23 20:00 local (15:30 for the two small files), and the spawn map covers s324 only.

## E. What each part caught
- **Party.** 157 findings and 72 major. The dollars below cover seats only.

  | Seat | Major | Seat spend | Per major |
  |---|--:|--:|--:|
  | tea | 39 | $14.4 | $0.37 |
  | dev | 10 | $5.6 | $0.56 |
  | pm | 5 | $3.3 | $0.66 |
  | architect | 18 | $20.5 | $1.14 |

  The s323 figures were tea 20 major for $15.4, dev 12 for $4.7, architect 11 for $15.5, pm 5 for $3.0. The party round took all 32 seats in one wave; its slowest seat took 8.8 min.
- **Elicitation.** It closed four CRITICALs, per adversary pass 1 line 112 (the `execution_log` row disagreement, among others). Pass 1 then raised its own CRITICAL: `poolkey_mismatch` rule 1(a) still wrote a row.
- **Adversarial passes (`advp.sh`).**

  | Pass | Critical | Major | Minor | Verdict |
  |---|--:|--:|--:|---|
  | p1 | 2 | 9 | 14 | NOT_MET |
  | p2 | 3 | 6 | 5 | NOT_MET |
  | p3 | 2 | 2 | 1 | NOT_MET |
  | p4 | 0 | 0 | 0 | MET |

  p3's two CRITICALs and two MAJORs were all introduced by the earlier repairs. The operator question describes them: a Base-deletion gate "written so it can never open", and a deploy-ordering rule deleted without a decision. p4 found nothing.
- **Gate (`verdicts.py`).**

  | Nonce | Result | Detail |
  |---|---|---|
  | 203015 | 1 FAIL | Check 29: SPEC.md exists, so the earlier NOT-YET-AUTHORED pass no longer holds |
  | 205655 | 2 FAILs | Check 3 and Check 29 |
  | 211836 | Check 29 FAIL | |
  | 213658 | Check 29 FAIL | |
  | 215949 | Check 29 FAIL | |
  | 230026 | 11 of 11 PASS | |

  By the lead's own account in the operator question, each grader applied a different criterion. The pass-3 grader rejected forms the pass-2 grader had accepted and listed as its own fix. Clause 5 (EARS) failed three times and then passed. Clause 8 (lean prose) then failed because the repair itself duplicated text. A final failure was the CAP-17 pointer line the dedup introduced. No FAIL concerned the architecture.
- **Readiness.** It produced seven PRD rewords (R-1 to R-7).
- **Mechanical checks.** `architecture-prenonce.sh` E1, E2 and E3 passed three times. E3 reported 12 to 13 lines below the conservation floor of 40, which passes.
- **ui-direction (gate-log).** There are two FAILs citing the mockup:
  - Story 5.3 Check 9: four deviations, fixed by a dev rework in code.
  - Story 3.1: resolved by amending the mockup to the shipped class (commit `a6859fdc9`), not the code.

## F. Verdicts per part
| Part | Verdict | Basis |
|---|---|---|
| P0 analyst | KEEP | $7.0 |
| P1 chain | KEEP | |
| P2 readiness | KEEP | 7 PRD fixes |
| P2 early ADR fold | SHRINK or MOVE | see J4 |
| P3 party | KEEP | 72 major; one wave |
| P4 party repair | KEEP | serial tail 29 min, down from 44 |
| P6 elicitation | KEEP | closed 4 CRITICALs |
| p1 adversarial | KEEP | |
| p2 adversarial | KEEP | |
| p3 adversarial | KEEP | repair-introduced CRITICALs |
| p4 verify | SHRINK | 0 findings, full width |
| Check 29 loop at the architecture gate | MOVE and SHRINK | see J1 |
| Four operator asks | SCRIPT | see J2 |
| ui-direction | MOVE | artifact kept, step dissolved; see J6 |

## G. The step as a whole
**Smallest version that keeps every earned catch**
1. Keep the cycle (chain, readiness, party in one wave, elicitation, adversarial to MET).
2. Move Check 29's SPEC grading to the step that authors `SPEC.md`, so the gate attests architecture only.
3. Give each later gate pass the previous pass's graded verdicts, and a diff-scoped re-grade.
4. Use the standing-rulings or `DECISION PENDING` route for CAPPED and gate-stall asks.
5. Verify after a CAPPED repair on the repaired parts only.
6. Run ui-direction as a conditional background dispatch.

**Redesign.** This is a tweak to a structure whose pieces are mostly scripted now. The remaining wall is in the gate loop and the asks, not in the cycle.

## H. Not measured, and whether it was available
- Whether `docs/architecture.md` and the ADR files match the final spine. Both fold commits precede elicitation and all four adversarial passes, and no commit touches those files in the step afterwards. Available (diff the spine against the folded files); not done.
- Whether the 242 repair entries survived into code or shipped artifacts. Available (cite-chasing); not done.
- s321 and s322 per-part lead time. Available; I used the ledger and `classes.jsonl` for those sprints.
- Repair-introduced against first-authored share per party finding. Available; not done.
- What `SPEC.md` changes at Check 29 were worth (whether the five repairs improved the shipped SPEC). Available (git history of SPEC.md); not done.
- Lead dollars (local model; priced $0) and what a missed finding would have cost. Not priced.
- Per-compaction recovery wall for s321 to s323. Available; not done.

## I. Changes the previous report decided for this step
s324 ran on 0.1235.0, so every row below was installed unless a row says otherwise. Compare s324 with s323 on the same derivation.

| Change | Built | Installed at s324 | Measured effect, s324 against s323 |
|---|---|---|---|
| Keep the cycle | decision | n/a | cycle ran in full; 4 adversarial passes against 2 |
| Pre-nonce script arm for record-format checks | `core/scripts/architecture-prenonce.sh`, 0.1192.0, called at `architecture.md:337-340` | yes | 3 runs (20:22, 21:57, 22:59), all PASS. s323's three format FAILs (Checks 2, 15, 35) did not recur. It covers Check 2 and Check 35 but not Check 15 (header: "cannot be examined here"). |
| Changelog, index and commit script | `core/scripts/architecture-close.sh`, 0.1192.0 | yes | 11 s (20:21:58 to 20:22:09), 16 records inventoried. s323's post-MET close was 27 min including a 7.5-min resume. |
| `snapshot-update.sh` refuses a trim that destroys lines | `core/scripts/snapshot-update.sh`, 0.1192.0 | yes | It did not fire. There were 125 calls, and the 4 refusals were budget refusals (candidate 6,600 tokens or more). A refusal control returns non-zero, so the search is valid. |
| Fix the step-label leak | `implementation.md:26` step-entry write, 0.1189.0 | yes | ui-direction costs $1.7 and 0.17 h; s323 uncorrected charged 0.35 h and $22 to it. Residual leak: the gate window sits under the `architecture` label, so the ledger gate row understates the gate (0.68 h shown, 2.9 h real). |
| Section 8 row 14 (about 50 min) | the two scripts above | yes | close and prenonce delivered. The gate row did not shrink; it grew (J1). |
| Section 8 row 15 serial tails | `--keep-sections` lanes, one writer per file, silent-shard rule, 0.1192.0 | yes | party serial tail 29.1 min against 44. Elicitation 10.8 min against about 11. p1 repair 7.4 min against 8. Total 56.5 min over 5 rounds against about 72 over 4 in s323. No hung-seat line appeared (`REVIEW SEAT HUNG` 0 times). |
| BL-1175 item 6 (passes per series) | shipped (`findings_major_repair_introduced`, 0.1174/0.1181) | yes | the field appears in p2 and p3. It did not relieve p3 because CRITICALs always block. |
| BL-1175 item 5 and BL-911 (pass 2 no wider than the repair) | 0.1229 closed BL-911 | yes (rulebook sentence) | width stayed 7 of 7 in p2, p3 and p4. Both passes stamp `shard_set_derived_from`; replay yield predicted 68 of 72 shards still owed. |
| BL-974 join-refusal resumes | `--check-part` seat checks, 0.1057.0 and 0.1068.0 | yes | 7 of 17 `SendMessage` resumes were format refusals (6 elicitation shards, 1 lane `edit:` line). s321 had 25 sends, s322 5, s323 2. |
| BL-976 shard-directory denial | 0.1055.0 | yes | 0 wrong-directory corrections in s324 (s321: 7 identical "Lead correction: the merge requires shard dir" messages) |
| Dispatch refusals (about 10 min in s323) | dispatch hold, rendered briefs, 0.1194.0 | yes | 11 of 130 Agent calls refused. 7 were missing `Deliverable:` lines (hand-written adjudicator briefs, re-sent after 11 s), 1 an unknown agent type, 3 designed CAPPED stops. 0 were "R touchpoint owed". |
| Compactions in the step | | | 6 against 13 in s323 |

**Defect found while checking**
- `gen-round-briefs.sh` baked `skill: ai-dlc-adversary-review` into the six elicitation briefs.
- The merge rejected the shards, and the lead diagnosed it from 18:29:26 to 18:34:43 (5.3 min), then resumed six finished agents.
- This was fixed in 0.1240.0, after the step.

## J. New opportunities (wall clock first)
Every saving is an upper bound.

**J1. DEFECT, about 120 min wall and $12 to $14. The Check 29 loop at the carry-over architecture gate.**
- **Cost:** 174 min, 123 lead-active, 24 spawns ($18.7), 46 min of operator wait.
- **Cause:** `SPEC.md` is authored at requirements, but carry-over has no requirements gate, so the architecture gate is the first to grade it. Graders then disagreed across passes.
- **Fix:**
  - Grade the SPEC with Check 29's rubric once, at the producing step.
  - Give each later pass the previous pass's graded verdicts and accepted forms.
  - Re-grade only lines changed since the last pass.
- **What would be lost:** the SPEC repairs themselves; their shipped value is not measured.
- **Overlaps:** J2.

**J2. DEFECT, up to 67 min wall. Four operator asks, all took "(Recommended)".**
- **Waits:** the CAPPED stop 19.1 min; gate stalls 0.5 min, 1.2 min and 46.1 min.
- **Not exercised:** the decision-pending route (0.1194.0) was used 0 times. The control `AskUserQuestion` appears 292 times in the same transcript.
- **Fix:** let CAPPED and a stalled-gate ask use the decision-pending route or a standing ruling when the grader or reviewers have already named the fix.
- **Overlaps:** J1 removes the three gate asks.

**J3. NOTE, about 19 min and $6. CAPPED at p3 when every remaining finding was repair-introduced and specified.**
- **Sequence:** after the repair, p4 re-ran all 7 shards ($11.7).
- **Fix:** verify the repaired parts and the cross shard only (4 shards). That would also apply BL-911 narrowing, which did not narrow here.
- **Overlaps:** J2.

**J4. NOTE, up to 25 min, hypothesis.**
- **Observation:** the ADR fold took 27 min (16:39 to 17:06), with 20.8 lead-active min fixing fences the fold broke. s323's whole P2 took 6 min. Folding at convergence once, instead of before the review rounds, would remove the early fold and its fence re-pin.
- **To check first:** whether the early fold is stale against the final spine (see H).

**J5. NOTE, about 3 min each.**
- **Hand-written party briefs:** the lead copied s322 party briefs with a scratch script, and the first dispatch was refused (unknown agent type `ai-dlc-round-dispatcher`). A renderer for party briefs, like `gen-round-briefs.sh`, would remove that.
- **Gate usage lookups:** at passes 5 and 6 the lead looked up `gate-run.sh` and `gate-checkpoint.sh` usage four times, about 2.5 min.
- **Gate arming ritual:** after the 20:26 compaction there were 32 Reads and 4 advisor consults before the gate armed at 20:30:15 (8 min after the cycle closed).

**J6. ui-direction, KEEP the artifact, MOVE the step.**
- **Cost:** 8.4 min of seat wall on the critical path, plus 2.4 min of lead time and one compaction.
- **Value:** the mockup had a real catch (Check 9 FAIL, story 5.3) and 3 of 18 stories were UI-bearing.
- **Change:** make the dispatch conditional (a script tests whether a story path touches `web/`) and run the seat in the background while non-UI stories start. That frees up to about 10 min of wall. Dollars stay the same.

**Challenging the status quo: rounds with no surviving catch**
- p4, the verify pass, found 0 findings.
- The p2 pass found 3 CRITICALs and 6 MAJORs, so it earned its place. The rounds that carry weight are party, elicitation, p1, p2 and p3.
- The advisor consults (24 executed, 9.0 min wall, 21 of them in the gate) caught real defects (an unarmed gate, an unverified pass-6 commit) and are not a cut.

**Scripts used.** `timeline.py`, `humans.py`, `stepcost.py`, `parts324.py`, `serial.py`, `leadparts.py`, `verdicts.py`, `advp.sh`, `party2.py`, `p3.py`, `readers.py`, `compact.py`, `adv.py` and `s323b.py`, all in the scratch directory above.
