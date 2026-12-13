<!-- reply 2026-12-12T22:03:04.362Z -->

**Reader `architecture`, s325 against s323 and s324**

**Summary**
1. **Did the steps run.** s325 ran architecture and its gate (2026-12-02 09:05Z to 2026-12-03 04:29Z). ui-direction did not run in s325, and s326 ran no planning at all. Controls for both are in section 1.
2. **Wall.** Architecture plus gate took 14.69 h elapsed, of which 8.46 h was operator wait. That leaves 6.23 h in-session, against 6.36 h in s324 and 5.31 h in s323. Subagent spend was $189.9 at the 1h cache-write rate and $159.3 at 5m, against $223.5 / $189.3 in s324.
3. **The s324 gate failure repeated in a shorter form.** Check 29 graded the requirements `SPEC.md` and failed 3 of 4 passes (s324 failed 5 of 6). In-session time from first nonce to PASS was about 180 min (s324 baseline 155.6; about 157 after taking out a 21-min operator side request and a 2.6-min stall wait). The 10-check adjudicator worklist was fully re-dispatched on every pass, so none of the 0.1302 carry-forward engaged.
4. **What did engage.** `gate-run.sh arms` ran every pass. `architecture-close.sh` took 11 s. `architecture-prenonce.sh` ran 3 times, all PASS, and the three s323 format FAILs did not recur. The Check 29a script row ran and passed. The new per-bullet Check 29 rubric (0.1299) drove the pass-3 failure.
5. **Rule 8 CAPPED at pass 3 again.** The operator ask then took 457 min (7.6 h). The marked recommendation was taken. The DECISION PENDING route (0.1194.0) was used 0 times again. Rule 11 puts both the CAPPED ask and the stalled-gate ask outside that route, so s324's J2 premise is rule-barred.
6. **The cycle cost the same on a 79%-smaller spine.** The spine was 32.8 KB against 155 KB, and 23 of 144 cycle spawns' work is bought by a flat structure. The party, elicitation and adversarial shards partition all of `docs/architecture.md` (2,078 lines at review start), and the sprint's own chain changed 100 of those lines.
7. **No decision of s324's J1 was built.** That is "grade the SPEC at its producing step". Design 4e built the lint and rubric instead, and it rejected diff-scoped re-grading.

**1. Did the steps run, with controls**
- `out/segs.jsonl` and `out/spawns.jsonl` (script `seg.py`, `parts325.py`):
  - s325 has 144 spawns labelled `architecture` or `gate-validation[architecture]` (126 plus 18), and lead segments in sessions `6f6d316f`, `bc951132` and `f4f0c775`.
  - s325 has 0 `ui-direction` spawns and 0 segments. Controls: s323 and s324 each have 1 `ui-direction` spawn.
  - Reason it did not run: the stories step set `is_ui_epic=false`, so `nextStepFile_no_ui` applied. Evidence is the `f4f0c775` transcript at 04:29Z to 04:49Z, which reads `stories-test-strategy.md` lines 4-5 and 844-847.
  - s326 has 0 spawns and 0 segments for requirements, architecture, stories or ui-direction. Its steps are bug-investigation 35, gate-validation[implementation] 119, implementation 36, sprint-review 87, deploy-validate 13, and others. Control: s325 architecture is 126.
  - This confirms the READINGS statement that s326 ran no planning.
- Engine at s325: `.claude/.ai-dlc-version` read 0.1311.0 on main at 12-02 09:00Z, and 0.1324.0/0.1325.0 on the sprint branch (`c36efb49e`, `bf1685482`). s324 ran on 0.1235.0.
- The installed `steps/architecture.md` md5 `51f34298ee727d592df4617ff0c1fd85` is identical at `0151af734`, graph main, `bf1685482` and the core tree. `ui-direction.md` md5 `8eca7384…` is identical in graph and core. So A is unchanged since 0.1281: 22,268 B, 355 lines, 1 code block (the fast-track predicate at `:313`); `ui-direction.md` is 3,749 B and 77 lines.
- Graph's extensions and overrides for these steps:
  - `extensions/steps-domain/` has no architecture or ui-direction file (it holds `stories-test-strategy-domain.md` and others).
  - `overrides/` has none for them.
  - `extensions/checks/gate-validation-domain.md` (78,136 B) is the only gate-side text. Its row 929 was SKIPPED at the architecture gate.
  - `extensions/gate-read-roots.json` has a `planning` roots list (dated 11-30, so installed for s325).

**A. What the step is told to do (unchanged from the s324 reader's table)**

The parts are step entry `:15-16`, §0 analyst and J3 deferrals `:18-47`, §1 context `:49-51`, §2 architect chain `:53-116`, §2 judgment prose `:131-261` (about 34% of the file), §3 readiness `:263-283`, §4 cycle `:285-324`, §4a close and prenonce `:326-340`, vocabulary check `:344`, and §5 gate `:346-355`. About 12 KB is judgment prose; the rest is dispatch procedure that scripts already carry. The s325 lead had no analyst spawn (s324 had 1, $7.0), so §0 was not dispatched.

**B. Cost per part, s325** (script `parts325.py`; $ at 1h, multiply by 0.839 for 5m, the step ratio 159.3/189.9)

| Part | Wall (UTC, 12-02) | Spawns | Agent-min | $ (1h) |
|---|---|--:|--:|--:|
| P1 architect chain (9:07-9:21; no analyst) | 09:05 to 09:36 | 1 | 13.7 | 6.9 |
| P2 readiness (PM) and SPEC render | 10:25 to 10:35 | 2 | 4.9 | 1.3 |
| P3 party, 32 direct seats | 10:33 to 10:46 | 32 | 97.3 | 44.0 |
| P4 party repair (7 parts, lane, fan-in) | 10:45 to 11:26 | 10 | 62.5 | 19.0 |
| P6 elicitation (7 shards plus cross) | 11:31 to 11:39 | 8 | 37.9 | 16.7 |
| P7 elicitation repair, includes operator-decision repair | 11:41 to 12:23 | 10 | 23.1 | 6.3 |
| Adversarial p1, then repair p1 | 12:30 to 13:06 | 8, 11 | 47.4, 19.5 | 18.8, 5.1 |
| Adversarial p2, then repair p2 | 13:02 to 13:20 | 8, 8 | 37.0, 10.2 | 18.7, 3.2 |
| Adversarial p3 (7 MAJOR, CAPPED) | 13:20 to 13:27 | 8 | 31.3 | 15.3 |
| Operator ask on the cap | 13:29 to 21:06 (457 min) | 0 | 0 | 0 |
| Adversarial p4, then repair p4 and closes | 21:11 to 21:37 | 8, 7+4 | 33.4, 10.0+1.9 | 14.9, 2.5+0.5 |
| Close scripts (`architecture-close.sh`, `architecture-prenonce.sh`) | 21:38:30 to 21:38:41 | 0 | 0 | 0 |
| **Cycle subtotal** | | 126 | | **about 173** |
| Gate (4 adjudication passes, 18 spawns) | 21:38 to 23:10, 02:49 to 04:29 | 18 | 66.7 | 16.6 |

- Gate subtotal by role: 8 adjudicator spawns ($7.3), 3 architect re-derives ($6.8), 5 remediators ($2.0), 2 PM ($0.4).
- Lead time, 300-s-gap method (`gatewin.py`): the cycle was 111 active min and 1,198 calls (session `bc951132`, 10:22 to 21:38). The gate was 138 active min (55.2 plus 82.5) and 1,389 calls. s324's gate was 123 active min.
- Compactions in the gate: 8, against 1 in s324. In `f4f0c775` there were 5 in 65 min. Reads in the 15 min after each of 7 gate compactions: 52, 23, 35, 17, 26, 6, 15 (`compact.py`).
- Advisor consults in the gate: 8 plus 11 = 19.
- Wait-polling: 416 `ListAgents` calls in one gate window (about 6 min of consecutive-poll time). Lead model was local, so this is a call-count finding, not a dollar one.
- Gate passes, from the three committed verdicts and the transcript:

| Pass | Nonce | Arms start to verdict | Result |
|---|---|---|---|
| 1 | 214538Z | 21:45:38 to 21:57:46 | Check 29 FAIL, 9 PASS |
| 2 | 222249Z | 22:22:49 to 22:56:45 | Checks 3 and 29 FAIL, 8 PASS |
| 3 | 20261203T033001 (verdict not committed) | 03:30 to about 03:44 | Check 29 FAIL, stated in the operator ask |
| 4 | 20261203T041644Z | 04:16:44 to 04:24:53 | 10 of 10 PASS |

- Gate-program runtime: `gate-run.sh arms` ran 10 times, 3 of them errored, and took about 5 min from arms start to first adjudicator spawn on each of the 3 passes where it ran uninterrupted. That is about 15 to 20 min of program time across the gate.
- Arming ritual after the cycle closed: 21:38:41 to 21:45:38 (7 min), with a compaction at 21:41 followed by 52 Reads in 15 min and a `gate-run.sh --help` lookup. s324's was 8 min.
- Operator asks (4 `AskUserQuestion` calls): 11:32 (two questions, 3 min, UNBADGED, no recommendation), 11:54 (four questions, 23 min, UNBADGED, no recommendation, answers included non-default picks such as "Veto, restore Option A"), 13:29 (cap, 457 min, recommended taken), 03:47 (stall, 2.6 min, recommended taken).
- Could not be separated: the P3 party seats are dispatched directly in s325, not through a nested dispatcher, so the 32 are real seat times. The gate and the 22-min operator side request (a request to file an upstream push candidate at 22:25 to 22:48) overlap in the first session window.

**C. What it produced** (graph `_bmad-output/planning-artifacts/s325/`, commit `bf1685482`)
- `architecture-chain.md` 11.5 KB.
- `architecture-spine/ARCHITECTURE-SPINE.md` 32.8 KB.
- `architecture-context.md` 2.1 KB, `implementation-readiness-architecture.md` 4.4 KB, `changelog-architecture.md` 4.2 KB.
- `docs/architecture.md`: 1,980 lines before, 2,078 at review start, 2,535 lines and 422 KB at close. It grew 22% during the cycle.
- 32 party seat files in `_bmad-output/party-mode/s325/architecture-*`.
- Ten repair records: 117 + 52 party, 33 + 6 + 17 elicitation, 43 + 18 + 20 adversarial. Party plus elicitation is 225 entries (s324: 242).
- Gate: three verdicts and the repair records `gate-planning-repair-*`.

**D. Who reads it** (`rd.py`, executed non-error tool calls over the 729 s325 subagent transcripts; negative control `ZZNOSUCHTOKEN9` gave 0 and the spine token gave 60)
- Spine: adversary 16, remediator 11 plus 2, stories sm 6, gate-adjudicator 5 plus 1, architect 7, tea 4, `code-reviewer-escalated` 1. Implementation `dev` and `qa`: 0.
- `docs/architecture.md`: 164 subagents, but 99 of them are inside the cycle itself. After the step: stories remediator 4, stories adversary 3, sprint-review 9, `code-reviewer-escalated` 3. Implementation `dev`: 0.
- `architecture-index.md`: 0 subagents. Only the lead's `f4f0c775` shows 2 lines. s324 read the same way.
- `changelog-architecture.md`: 7 gate adjudicators only.
- `ui-mockups.md`: 0, because the step did not run.
- `docs/adr/`: 5 subagents, and no `ADR-S325` file was read.

**E. What it caught**
- Adversarial passes (from `changelog-architecture.md`):

| Pass | Critical | Major | Verdict |
|---|--:|--:|---|
| p1 | 1 | 15 | NOT_MET |
| p2 | 1 | 8 | NOT_MET |
| p3 | 0 | 7 | NOT_MET, CAPPED |
| p4 | 0 | 5, repaired | EXIT_CONDITION_MET |

- p2's CRITICAL was the repair's own V4 Leg-2 gas-budget carve-out, which contradicted LR-S323-27 and LR-S323-37. p3's 7 MAJORs were in the repair's own text. p4 found 5 MAJORs, so unlike s324 it was not a zero-finding pass.
- Gate: Check 29 failed 3 times, on SPEC bullets only. Passes 1 and 2 failed five distinct bullets (all repaired). Pass 3 flagged the CAP-8 counter bullet, graded by "a ledger tally rather than any program's output", so it moved to Constraints through a `bmad-spec` re-derive. That is the 0.1299 rubric's own rule applied correctly. The Check 29a script (shape and EARS) passed all along and cannot see it. Pass 2 also failed Check 3 on LR drift in the brief. No gate FAIL concerned the architecture.
- This agrees with s324: the gate FAILs are on requirements, not architecture.

**F and G. Verdicts and the smallest version**
- KEEP, from the catches above: the chain; party (one wave, 32 seats, about 13 min); elicitation; adversarial p1 to p3; p4 verify (it caught 5 MAJORs here).
- Not a gate catch, so only the gate's loop shrinks: the Check 29 loop at the architecture gate.
- Smallest version that keeps every earned catch: the same cycle, with Check 29's SPEC grading moved to the step that authors `SPEC.md`, so the architecture gate attests architecture only.

**Findings**

**DEFECT 1: the Check 29 loop at the carry-over architecture gate repeated.**
- Evidence: 3 failures in 4 passes, about 180 min in-session first nonce to PASS (s324: 5 failures in 6 passes, 155.6 min).
- 192 min gate window in-session (92 + 100 min), 138 lead-active, 8 compactions, 18 spawns and $16.6.
- Cause: carry-over has no requirements gate, so the architecture gate is the first to grade `SPEC.md`.
- Change: the s324 report's J1 (grade the SPEC once with the Check 29 rubric at the requirements step, `requirements.md` §6) was not built. Entry 4e is still PARTIAL with design item 7 owed.
- Hours removed: UPPER BOUND about 2.3 h per carry-over sprint (gate wall less one pass). Dollars: UPPER BOUND $16.6 at 1h, $13.9 at 5m.
- Disagreement flag for the READINGS session: my BL-819/4e reading is "3 FAILs and about 180 min against 5 and 155.6". It is not a drop in minutes. Pass 3's verdict is not committed, so its count rests on the lead's own account in the 03:47Z ask text.

**DEFECT 2: the 0.1302 carry-forward did not engage.**
- All 10 checks were re-dispatched on each of 3 committed verdicts, with 0 "carried from". The control is 10 `PASS` rows in the pass-4 verdict.
- Cause: every repair edited the gate's own roots (`_bmad-output/**`). Graph's `gate-read-roots.json` lists them, so the hash always moved. This is exactly what the 0.1302 CHANGELOG predicted for s324 (0 saved).

**DEFECT 3: the s324 J2 premise is barred by Rule 11.**
- The CAPPED ask concerned a live-capital design, and the stall ask is gate STOP adjudication. Both sit in `rule-11.md:227`'s list of what the pending-decision route excludes.
- The 457-min wait is operator wait, not pipeline overhead. UPPER BOUND wall freed: 0 h unless Rule 11 changes. It is not mine to narrow.

**NOTE: the cycle's cost is flat against sprint size.** The sprint's chain changed 100 of 2,078 lines of `docs/architecture.md`: 95 lines in span 3 and 4 in span 4 (`hunks.sh`). The cycle partitions all 7 spans and 144 spawns. The repairs then changed lines in every span: 123, 164, 84, 142, 3, 144 and 203 for spans 1 to 7. Spans 5 to 7 are earlier sprints' ADRs.
- A cycle scoped to the spans a sprint changes plus cross shards would freeze about $80 at 1h ($68 at 5m) per sprint. That is UPPER BOUND, from 12 of 32 party seats kept, 3 of 8 shards for elicitation and adversarial. The wall effect is near 0 h, since the shards run in parallel.
- It would lose the p3 finding "three unapplied recorded decisions in section 6", which sits in old content. I did not measure how many catches fell in unchanged spans. That measurement is available.

**NOTE: p4 narrowing.** `changelog-architecture.md` says p4's owed shards were {1,2,3,4,6} plus cross, but 8 shards were dispatched (sections 1 to 5, 7 and cross at 21:11:21, then section 6 at 21:20:38). Unresolved.

**NOTE: the arming ritual after cycle close was 7 min again** (21:38:41 to 21:45:38). Gate pass 2 spawned 3 `arms` runs in 16 min before nonce 222249, one of them an error. Two duplicate remediators were spawned at 22:10:52 and 22:11:05 ("Append SPEC amendment triple"), followed by two chain-before-sha fixes.

**NOTE: ui-direction.** Zero cost this sprint, so no verdict. s324's "keep the artifact, make the dispatch conditional" is already satisfied by the stories step's `is_ui_epic` branch.

**Changes since s324 and whether they engaged** (s324 report section I vs s325)

| Change | Release | Engaged in s325 |
|---|---|---|
| Gate program (`gate-run.sh arms`, one adjudicator per judgment check) | 0.1194.0 | Yes, 4 nonces. Worklist 10 of 10 per pass. |
| `architecture-close.sh` | 0.1192.0 | Yes, 11 s |
| `architecture-prenonce.sh` | 0.1192.0 | Yes, 3 runs, E1 and E2 PASS |
| Check 29a shape lint and per-bullet rubric | 0.1299.0 | Ran and passed. Pass 3's failure was graded under the new rubric, not caught by the lint. |
| Carry-forward re-adjudication | 0.1302.0 | No, 0 carried in 3 of 3 committed verdicts |
| p4 narrowed to owed shards | BL-911 and related | Not shown, 8 dispatched |
| Decision-pending route | 0.1194.0 | Not exercised, rule-barred for these asks |
| Compactions in step | | 10 against s324's 7 and s323's 13 |

**Not measured, and whether it was available**
- Pass 3's verdict file: not committed to graph. The pass 3 `arms.out` under `_bmad-output/gate-run/20261203T033001-29097/` was not read. Available.
- Findings per party seat by role, so the s324 per-major dollar table cannot be redone. My grep count of 144 finding lines is not comparable with s324's 157. Available.
- Whether the repairs in untouched spans 5 to 7 were true catches. Available (diff the repairs against old content).
- Whether the shipped `SPEC.md` was better for the three FAIL repairs. Available (git history of `SPEC.md`).
- Lead dollars: lead was local, priced $0. Not priced.
- Pass-level arms runtime by arm. The tool-runtime reader owns it.

Scripts and tables are in `/private/tmp/claude-501/s/585330788598/scratchpad/architecture.ySqeb1/` (README.txt names each).
