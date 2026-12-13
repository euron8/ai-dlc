<!-- reply 2026-12-12T22:02:54.382Z -->

**Reader `carry-over-evaluation`: step file, graph extension, and sprints s325 and s326**

## Summary

- **s326 ran no carry-over-evaluation.** It was a `bug` variant sprint. The operator typed a two-defect bug report as the `/ai-dlc` argument and answered one scope-confirm question in 121 s. `steps.csv` has no carry-over row for s326. Its 10 stories came from `bug-investigation.md` §3 and from follow-ups raised in implementation.
- **The 17-item next-sprint prompt that s325's retro emitted for s326 went unused.** Those carry-over items and the Epic-FVS theme were not touched.
- **s325 was the first full carry-over evaluation after the s324 reading.** The evaluation took 2.57 h and its gate 0.66 h, 3.23 h together. s324 took 6.07 h and s323 8.40 h (`steps.csv`).
- **s325 cost $99.8 at the 1-hour cache-write rate ($84.3 at 5 minutes) for 10 items.** That is about $10 per item, against $19.2 for s324 (5 items) and $15.1 for s323 (11 items). The lead was local, so lead dollars are $0.
- **The two s324 defects are fixed and the fixes held.** The Check 33 HARD_BLOCK did not recur: the s325 gate recorded 0 HARD_BLOCK entries, 0.66 h against 3.14 h. A final pass that stamps `EXIT_CONDITION_MET` over open MAJORs passed Check 24 first time, because the step text now covers it (:242-244).
- **New finding: stale operator decisions.** The elicitation round ran on a document that did not yet fold in the 5 operator answers recorded 03:41-03:43. At least 15 of its 33 findings were that kind, including 1 of its 3 CRITICAL. All 4 pass-2 MAJOR and 2 of the 3 pass-3 MAJOR were the same kind.
- **Operator waits.** s325: 4 batches, 13 questions, 21.9 min, none with a marked recommendation. s326: 8 batches, 75.7 min of question waits (about 114 min operator wait in the step with free-text turns). One 36-minute wait stalled work that did not depend on the answer.
- **The step file grew again.** It is now 357 lines and 23,730 B, up from 337 lines and 22,309 B. The "move rationale out" shrink from the last report was not done.

## Method and caveats

- **Cost and wall figures.**
  - The shared extraction is `scratchpad/out`: `steps.csv`, `spawns.jsonl`, `units.jsonl`, `classes.jsonl`.
  - Dollars use the `rounds.py` logic at the 1-hour cache-write rate (`opus (4,20,0.2,8)`, `sonnet (2,10,0.2,4)`) and at the 5-minute rate (1.25x input).
  - Wall times come from spawn start and end stamps and from lead transcripts.
- **Control.** `lead326.py` sums s326 lead dollars to $221.5, which matches `roll.txt` ($221).
- **My s324 spawn counts differ from the old report.** I split coe and gate: 107 + 9 = 116, the old report's figure.
- **Installed step file.** Graph's installed `steps/carry-over-evaluation.md` is `cmp`-identical to core at 0.1342.0. The s324 phrase "Every MAJOR the terminal MET pass leaves is closed on a record" reached graph in `6a4b08d41` (0.1290.0, 11-30), before s325 ran.
- **Overrides.** None exist for this step. `grep -il carry-over` hits in `overrides/` are other steps mentioning it.

## A. What the step is told to do

Core `steps/carry-over-evaluation.md`: 357 lines, 23,730 B, 0 code blocks (`grep -c '^```'` returned 0).

| Part | Lines | Purpose |
|---|---|---|
| Snapshot set | :17 | Records the current step file. |
| §0 analyst offload | :19-43 | One analyst writes the draft for the operator-confirmed items only; the join waits on completion. |
| §1 context load, §1a anchor | :45-64 | Read the live files; resolve the prior sprint's audit anchor. |
| §1b trunk audit, backlog health | :66-84 | `validate-cycle-commits.sh --audit-trunk`; flag items older than 10 sprints. |
| §2 item evaluation | :86-142 | Validity, effort, Rule 13 options, defect ladder (:97-128), process-exercise rule, `label-source-check.sh`. |
| §3 party round | :144-158 | 4 seats × 8 parts plus 4 cross agents, with live reads in the same message. |
| §3a validation cycle | :160-248 | Elicitation, pass 1 sharded, pass 2 one adversary, pass 3 capped, `--check-keys`. |
| §4 deferrals, `rare_event`, expiry | :250-299 | Deferral entries; locked-requirement deferrals asked again when they expire. |
| §4a recurrence | :301-317 | Promote an item whose defect recurred. |
| §5-6 backlog edits | :319-330 | Close and mark items. |
| §7 handoff to requirements | :332-357 | Seam B evaluation, gate, read-and-follow of `requirements.md`. |

- **Rationale text.** Six rationale passages (Catches, Removed when, False-positive cost; line ranges 117-128, 189-196, 198-219, 267-272, 282-287, 311-317) total about 5.4 KB, roughly 23%.
- **Scriptable.** §1a, §1b, the §4a cross-check and the §5-6 marks. Everything else is judgment.
- **Graph extension.** `extensions/steps-domain/carry-over-evaluation-domain.md` is 2,677 B in three clauses. Clause 900 restates core §0 and is a drift risk; 901a and 901b are domain-specific.

## B. Cost by part

Wall minutes are each round's first spawn start to last spawn end.

**s325 (`parts325.py`)**

| Part | Spawns | Agent-min | $ at 1h | $ at 5m | Wall min |
|---|--:|--:|--:|--:|--:|
| analyst | 1 | 11 | 3.4 | 3.1 | 11.3 |
| party review (36 seats and cross agents) | 36 | 75 | 26.0 | 21.6 | 8.2 |
| Day-0 ops probe (beside party) | 1 | 8 | 2.0 | 1.7 | 7.5 |
| party repair (8 shards, serial lane-1, fan-in) | 10 | 50 | 14.1 | 12.6 | 33.8 |
| elicitation review | 9 | 38 | 14.4 | 11.8 | 7.9 |
| elicitation repair | 9 | 30 | 8.5 | 7.4 | 15.2 |
| pass 1 review | 9 | 52 | 17.2 | 14.1 | 8.0 |
| pass 1 repair | 9 | 25 | 7.5 | 6.5 | 12.1 |
| pass 2 review and repair | 2 | 10 | 3.3 | 2.8 | 10.8 |
| pass 3 review and repair | 2 | 8 | 2.4 | 1.9 | 8.6 |
| gate adjudicators | 2 | 6 | 1.1 | 0.9 | 3.5 |
| **Total** | **90** | **312** | **99.8** | **84.3** | |

- There were no round dispatchers in s325. s324 had 7 at $5.6.
- The lead spawned seats itself, in one wave of 37 members.

**Elapsed hours (`steps.csv`)**

| | Elapsed | Lead active | Agent wait | Operator wait |
|---|--:|--:|--:|--:|
| s323 evaluation | 8.08 | 3.78 | 1.24 | 3.06 |
| s324 evaluation | 2.93 | 2.62 | 0.30 | 0.005 |
| **s325 evaluation** | **2.57** | **1.71** | **0.81** | **0.045** |
| s323 gate | 0.32 | 0.32 | 0 | 0 |
| s324 gate | 3.14 | 1.01 | 0 | 2.13 |
| **s325 gate** | **0.66** | **0.38** | **0** | **0.277** |

**Lead calls and active minutes (`classes.jsonl`, evaluation plus gate)**

| | Calls | Active min |
|---|--:|--:|
| s323 | 811 | 246 |
| s324 | 1,112 | 218 |
| s325 | 392 | 126 |

- s325 active minutes by class: other 39, idle-wait 38, snapshot 18, merge 15, dispatch 4.6, step re-read 3.7, compaction recovery 3.0, gate-run 2.7, repair 2.1.
- s325 had 1 compaction in the evaluation and 1 in its gate (s324: 4 in total).

**What could not be separated**
- **Wall.** The union of spawn minutes is 104 of about 148 (`cov.py`). About 44 min (30%) is lead-only time between rounds. Snapshot and merge work sits inside that gap and cannot be split from it.
- **Serial lanes.** The serial lanes run on the critical path: party lane-1 18.9 min ($6.67, 120 calls), elicitation lane 8.7, pass-1 lane 7.2, fan-in 2.3. Together that is 37 min, about 25% of the step.

**s326** has no carry-over step. Its scope-selection window is route-fresh-start plus bug-investigation plus the bug-investigation gate, up to the start of implementation.
- Steps hours (`steps.csv`): 0.162 + 4.553 + 0.945 = 5.66 h elapsed, 2.5 h lead active, about 1.93 h operator wait.
- Spawns that started before 12-11T03:10 (`plan_cmp.py`): 29 spawns, 303 agent-min, $73.3 (1h) / $65.7 (5m).
- Lead dollars in that window, hosted opus and sonnet: $2.3 + $21.0 + $16.5 = $39.8 (1h).

## C. What each part produced

**s325**
- **Evaluation document.** `_bmad-output/planning-artifacts/s325/carry-over-evaluation.md`: 42 KB draft, 190,909 B final, 4.5x. That is 19.1 KB per item, against 27 for s324 and about 19 for s323.
- **Review and repair records.** `coe-adversarial-p1..p3.md`, `coe-repair-p1..p3.md`, `coe-party-repair-p1.md`, `coe-party-serial-repair-p1.md`, `coe-elicitation-repair-p1.md`, `coe-elicitation-serial-repair-p1.md`, `coe-serial-repair-p1.md`, and `shards/coe-*`.
- **Party seat files.** `_bmad-output/party-mode/s325/carry-over-evaluation-{pm,architect,dev,tea}-{1..8,cross}.md`.
- **Gate verdict.** `gate-adjudication/planning-20261201T053459Z.verdict.json`.
- **Backlog edits.** About 20 items moved to IN SPRINT or CLOSED, and one new 903B item filed.

**s326**
- **Triage and review files.** `bug-analysis.md`, `bug-analysis-adversarial.md`, the `s326/bug-analysis-parts/` files and the one-shot reviews of stories 1.1, 1.2 and 1.3 (1.4-1.6 were reviewed later).
- **Stories.** Ten story files under `s326/stories/`, with `sprint-status.yaml` carrying 10 entries.
- **Carry-over entry.** The lead appended a `## CO-S326…` entry to `carry-over-backlog.md` at 23:20.

## D. Who reads what

- **s325 evaluation document.** Git grep at `afec3a889` finds 5 downstream citers, 3 of them the planning documents `requirements-context.md` (2 hits), `prd.md` (1) and `requirements-adversarial-p1.md` (1). Two of the 10 story files cite it: `story-3-1-alert-coverage-read.md` and `story-3-4-903b-organic-window-read.md`.
- **Controls.** `prd.md` carries 106 "S325" hits; a nonsense token returned 0.
- **Overlap with later rounds.** Downstream MAJOR sharing 2 or more backtick tokens with a COE finding: requirements p1 8/18, p2 5/7, architecture p1 4/16. These are floors from a token-overlap method; I did not read each pairing.
- **Mechanical readers.** Check 24 reads the series verdict, and `gate-adjudication` parts reference the evaluation by path.

## E. What each part caught

**s325** (`cnt.py`, `disp.py`, `ovl.py`; heading counts, so floors)
- **Party.** 150 findings, 77 MAJOR, 0 CRITICAL. By seat, unique MAJOR / total MAJOR: architect 12/21, dev 8/11, pm 11/15, tea 18/30; cross files 8/14. Overall 49 of 77 unique, using a floor method of 2 or more shared backtick tokens.
- **Party repairs.** 135 entries repaired and 32 escalated across the section and serial records. Of those, 5 became operator questions.
- **Live read.** The ops probe ($2.0) found a live production defect: matic `pending_unconfirmed` row 25675, about 24.5 h old, occupying the unique pending slot. The operator authorized clearing it at 05:48.
- **Elicitation.** 3 CRITICAL, 30 MAJOR, 12 minor. Two CRITICAL are item-5 contradictions: an AC against the operator's LR-5 answer, and a revert-control RED that cannot go red. Only 8 of 30 MAJOR share 2 or more tokens with an earlier finding.
- **Pass 1.** 32 MAJOR, 27 minor. At most 10 of the 32 MAJOR share tokens with earlier findings. Repair entries: 50 section repairs plus 17 serial lane.
- **Pass 2.** 4 MAJOR, 1 minor: NOT_MET.
- **Pass 3.** 3 MAJOR, 1 minor: `EXIT_CONDITION_MET`; `coe-repair-p3.md` repaired 3 and skipped 1.
- **Convergence.** The convergence check passed at 05:02:12, with no J3 refusal.

**Stale-decision pattern**
- **Elicitation.** Titles of 15 of the 33 findings (45%) are decisions or counts the operator or lead had already settled but the document still showed as open. That includes the cross CRITICAL. Shards 2, 4, 7, 8 and cross each say so. The lead's own read at 03:53 was "the document predates the operator's D-S325 answers".
- **Pass 1.** At least 8 of 32 by the same title regex, a lower bound.
- **Pass 2.** All 4 MAJOR are the same kind ("decided in pending.md, shown as open in the document").
- **Pass 3.** 2 of 3 MAJOR, F-1 and F-3.
- **Cause.** The step text orders sections 4-6 before elicitation (:221-225) but never says to fold the operator's answers into the document before that review.
- **Method.** I classified the elicitation findings by title regex on `D-S325`, "still shows" and similar phrases (`eltitles.py`); pass 2 and 3 I read.

**Agreement with earlier step-value work.** I did not re-read `step-value-*`. The s325 picture agrees with s324 on party, elicitation and pass 1 being where the unique catches sit.

**s326** (not carry-over; the equivalent checks)
- **One-shot adversary reviews.** Opus adversaries on each story; story 1.3 was rewritten after review.
- **Readiness checks.** The PM readiness check returned CONCERNS twice, 6 findings then 5. The second was a "hard stop" put to the operator.
- **Alternative-cause challenge.** An adversary challenged the Aurora root-cause claim; it needed a 50.8-min repair.

## F. Verdicts per part

| Part | Verdict | Basis |
|---|---|---|
| analyst, party review, ops live read | KEEP | Live read found the stale matic row; 49 of 77 party MAJOR unique. |
| party repair and fan-in | KEEP | 135 entries repaired. |
| dev seat | KEEP | 8 of 11 MAJOR unique at $2.4. The s324 "CUT candidate" does not hold in s325. |
| elicitation | KEEP | 3 CRITICAL. |
| pass 1, sharded | KEEP | 32 MAJOR, most not shared with earlier rounds. |
| s324's unsharded pass-1 trial | not supported | s325 pass 1 found 32 MAJOR, s324 14, and s324's own suggested trial ran in neither sprint. |
| pass 2 and pass 3 | KEEP as capped | Pass 3 found 3 MAJOR, but 2 are the stale-decision kind. |
| gate | KEEP | Clean run, 0 HARD_BLOCK. |
| step rationale | MOVE | About 5.4 KB to the notes channel; the step file is 23,730 B and grew. |
| §1a, §1b, §4a | SCRIPT | The step already says all three are mechanical. |

**Opportunities (hours then dollars, UPPER BOUND unless measured)**

1. **DEFECT: fold decisions into the document before elicitation.**
   - **Change.** After adjudication and operator answers, one remediator writes the decision register into the document before the elicitation round. It would be a ~3 min, ~$0.5 step, which I did not measure.
   - **Where.** `core/skills/ai-dlc/steps/carry-over-evaluation.md:221-225` ("Order within the cycle").
   - **Saves.** At least pass 3 plus its repair: $2.4 at 1h ($1.9 at 5m), 8.6 min wall. At most pass 2 and pass 3 with repairs: $5.7 ($4.6 at 5m), 19.4 min. Plus at most 45% of elicitation repair ($8.5 at 1h, $7.4 at 5m), about $3.8 ($3.3).
   - **Risk.** The remediator could mis-fold an answer. The `label-source-check.sh` pattern shows record-keeping can be scripted, but I have not proven a fold can.
2. **DEFECT: ask operator-owned questions the moment they are recorded.**
   - **What happened.** The 4 questions asked at gate start (05:05:25) had been recorded by the lead at 04:40. They cost 16.6 min of operator wait.
   - **Saves.** At most 16.6 min and $0. Asking at 04:40 could overlap pass 2 and 3 (19 min wall). Whether the operator would have answered earlier is not known.
   - **Where.** `core/skills/ai-dlc/steps/carry-over-evaluation.md:221-225`.
3. **NOTE: serial lanes cost 37 min of 148.**
   - **Basis.** The party lane-1 is 18.9 min for 45 items, 27 of them CROSS items routed serial.
   - **Hypothesis.** Split the lane by finding group where the groups touch disjoint sections.
   - **Saves.** Up to roughly half (about 18 min) wall, $0 change, UPPER BOUND. Not tested; serial exception 3 may forbid it.
4. **NOTE: step re-read and snapshot.** Step re-read 3.7 min and snapshot 17.6 min per the lead class split. Lead dollars are $0 under the local model, so this is wall only.
5. **Defect already fixed: `wait-for-deliverable.sh --dispatch` refusing hyphenated tool-use ids.** It was filed by the s325 lead; fixed in 0.1313.0 (`40690a575`). Its cost in s325 was about 3.5 lead minutes.

## G. Smallest version that keeps every earned catch

The s324 shape holds: analyst, party round with a live read, party repair, elicitation, pass 1 sharded, one final adversary pass, gate. Add the fold step from opportunity 1 before elicitation. The redesign is a tweak.

## s326: how scope was chosen, and what it cost or saved

- **Sequence.**
  1. The operator typed the bug report as the `/ai-dlc` argument at 22:38:01 (e0e421e9).
  2. One `AskUserQuestion` at 22:38:40 asked "Yes, both networks / Triage and propose only / One network first". It stated "Nothing from the carry-over backlog is included" and carried no recommendation. The answer at 22:40:42 took 121 s.
  3. Two analysts triaged Base and Polygon in parallel, starting 22:44:49.
  4. An adversary reviewed the root causes, and a remediator repaired the analysis.
  5. Stories came from `bug-investigation.md` §3: 6 stories were planned and ready before implementation (1.1-1.6, `s326/stories/`). Stories 1.7-1.10 are titled as "rows still failing" follow-ups and appeared in implementation (`sprint-status.yaml`).
  6. The operator also shaped scope by free text, such as "add new indexes if needed" (00:00) and "can we parallelize" (00:39).
- **Saved.** Against s325's planning chain I count 514 spawns, $614 at 1h ($517 at 5m) and 15.8 h lead active; 32.0 h elapsed including operator wait. That chain is carry-over-evaluation, requirements, architecture, stories-test-strategy, their gates, and mislabelled rows. s326's pre-implementation window used 29 spawns, $73.3 and 2.5 h lead active. This is a variant difference, not an optimization of carry-over. Both sprints closed with 10 stories.
- **Cost not avoided.** In s326, implementation plus its gate spawns cost $370.4 at 1h ($319.1 at 5m) with 155 spawns. s325 had 98 spawns and $195.9. Stories 1.7-1.10 are a "still failing" chain. Whether a fuller planning round would have prevented them I did not measure.
- **A mislabel.** s325's "route-fresh-start" row (17 spawns, $14.5) comes from the 12-04 `/ai-dlc resume` at the stories step (session e1805468). It is mislabelled stories work; it is included in the s325 planning total as stories work.

## Operator touchpoints and waits

**s325** (`ask2.py`, answer waits; none had a marked recommendation, all UNBADGED)

| Time (UTC, 12-01) | Where | Questions | Wait |
|---|---|--:|---|
| 02:27:20 → 02:29:58 | route-fresh-start, scope | 3 | 158 s |
| 03:39:25 → 03:41:30 | evaluation, party escalations | 4 | 125 s |
| 03:42:23 → 03:42:58 | evaluation, LR-5 | 1 | 35 s |
| 05:05:25 → 05:22:02 | gate | 4 | 997 s |

- **Total.** 13 questions in 4 batches, 1,315 s = 21.9 min.
- **Gate batch.** The 05:05 gate batch was raised by the lead after the advisor's G1 consult flagged four operator-owned locked-AC choices that would trip Check 34.
- **Prompt.** The operator also pasted a prompt with a 10-item scope at 02:20, built from s324's close-out proposals.
- **Outside the step.** The 05:47 stale-row question belongs to requirements.

**s326** (`touch.py`, answer waits in seconds)

| Time (UTC) | Subject | Wait | Recommendation |
|---|---|--:|---|
| 12-10 22:38 | Scope confirm | 121 | UNBADGED |
| 23:09 | Polygon relief | 91 | taken (Recommended) |
| 00:03 | Timeouts | 75 | none; operator rejected all |
| 00:19 | prune, sgd133 retire, query stats | 501 | partly taken |
| 00:51 | compounding | 64 | taken |
| 00:53 | sgd133 correction | 601 | taken |
| 01:18 | retire sgd133 | 2,154 | no marked option; operator chose the first |
| 02:24 | readiness CONCERNS hard stop | 934 | taken |

- **Question waits total.** 4,541 s = 75.7 min.
- **Free text.** About 14 operator typed messages and one operator action ("I fired it", the manual rebalance) add the rest of the step's 1.898 h (113.9 min) op wait, about 40 min by difference.
- **The 36-minute wait stalled independent work.** The lead's `AskUserQuestion` at 01:18:21 held the turn open until 01:54:15 (2,154 s). The Aurora analysis remediator had finished at 01:25:07. The lead made no tool call between 01:18:21 and 01:54:32, and dispatched the story writer at 01:54:56. Stories 1.4-1.6 did not depend on sgd133, so about 29.8 min were lost on the critical path. The 02:24 wait was the readiness hard stop for 1-3-line bookkeeping gaps; the recommendation was taken.

## Not measured, and whether it was available

- **Survival of each finding in shipped stories.** Available but long; not done. The downstream overlaps in D are floors.
- **Document size by commit for s325.** Not available; the branch commits are squashed on `main` (one commit, `0e05f6a00`).
- **Whether the s326 follow-up stories came from absent planning.** Available in principle; I did not read stories 1.7-1.10 or their transcripts.
- **The sprint after s326.** s327 is out of scope; its scope-selection is not read.
- **The retro's unused 17-item prompt.** For the retro reader; not examined beyond the fact.
- **Advisor calls in the step.** Counted at least 7 around the gate; not classified (another reader).
- **Whether items 1 and 2 above work.** Unbuilt; the savings are upper bounds from the s325 window.

Scratch directory: `/private/tmp/claude-501/s/585330788598/scratchpad/carry-over-evaluation.pWOtdO`, with `README.txt`.
