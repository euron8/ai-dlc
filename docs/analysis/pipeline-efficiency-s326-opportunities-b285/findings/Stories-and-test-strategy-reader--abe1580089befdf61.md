<!-- reply 2026-12-12T22:01:58.126Z -->

**stories-test-strategy reader: s325 and s326, with s323 and s324 as comparators**

**Summary**
- The s324→s325 drop is mostly fewer stories (10 vs 19) plus the absence of s324's excess events. It is not a measured effect of one release.
- Elapsed fell 19.2 h → 4.5 h. Of that, 10.0 h is operator wait (10.22 → 0.17 h), because the s324 lane-record stall did not recur.
- Excluding operator wait, elapsed per story is flat: 25.6, 28.4 and 26.0 min for s323, s324 and s325.
- Step dollars fell $388 → $130. Scaling s324 by story count alone predicts $204, so $54 is s324 excess that did not recur: no discarded party round, 2 stories passes instead of 5, 1 strategy pass instead of 5, no late story.
- Per story, s325 ($13.0) is close to s323 ($15.2). The step is no cheaper per story than before s324.
- The 0.1321.0 party-seat refusal (BL-1175/BL-974) is untested in s325: 44 seats ran once, so the guard never fired.
- s326 ran no stories-test-strategy step: 0 lead segments and 0 spawns under that label, against a same-invocation control of 5 s325 segments. Its 10 stories came from bug-investigation (1.1–1.6) and later additions. No stories party, elicitation, adversarial pass or test-strategy was run for them.
- No BLOCKER. Two DEFECTs: the s325 step label hides stories pass 2, and merge and J3 disagree at p2. Opportunities are small. The largest is lead time between rounds, which is 42% of the 12-03 window.

**A. What the step is told to do**
- `/Users/n8/git/ai-dlc-285-efficiency/core/skills/ai-dlc/steps/stories-test-strategy.md` is 58,788 B and 885 lines, with 2 code fences (`k.py`).
- The consumer copy `/Users/n8/git/graph/.claude/skills/ai-dlc/steps/stories-test-strategy.md` is byte-identical to the core file (`cmp` SAME, from the 0.1342 reconcile).
- Graph's step text was 50,587 B at s323 close (a9b015557), 56,638 B at s324 close (4a66b7ce2), 56,967 B at s325 close (be223c647) and 58,787 B at s326 close. That is +12% by s324 and +3% since.
- The consumer has no override for this step. Its extensions are `extensions/steps-domain/stories-test-strategy-domain.md` (110 lines, 5,966 B) and `-push.md` (36 lines, 1,569 B).
  - The domain extension adds the PI-S194-3 manual SSM dry-run AC, the PI-S287-4 locked-requirement surface rule, and pre-flight items (x1) and (x2).
  - The push extension adds the out-of-scope AC template and a decision-source citation clause.
- Parts, with line ranges and bytes (percent of file):

| Part | Lines | Bytes | Purpose |
|---|---|---|---|
| Resume table | 14-26 | 1,518 (2.6%) | resume after compaction |
| §1 readiness | 31-44 | 921 | `/bmad-sprint-planning intent=readiness`, route findings to pm/architect |
| Routing tags and protected paths | 45-118 | 4,413 (7.5%) | routing map and protected-path catalog |
| Authoring standards (discriminating-AC, layered accounting, pre-flight, strategy IDs table, rename, out-of-scope, smoke AC precision) | 119-404 | about 24.3 KB (41%) | reference, authoring rules |
| §2 epics and stories | 405-465 | 4,390 | `/bmad-create-epics-and-stories`, facilitator-driven |
| §2a locked requirements | 466-581 | 6,813 (11.6%) | CAP and LR propagation, Check 3b anchors |
| §2b architecture refs and gate-2 hard-gate mapping | 582-603 | 2,207 | architecture refs, `find`/`awk` mapping |
| §3 sprint planning | 604-631 | 1,744 | sprint-status, second readiness |
| §3a fold a defect | 632-655 | 1,516 | folded bug-fix stories |
| §4 validation cycle | 656-719 | 4,194 | party, elicitation, adversarial passes, provenance stamp |
| §5 test strategy | 720-845 | 10,154 (17.3%) | tea authors, convergence series, `--bind`, `--check-strategy`, self-check, vocabulary check, spec-join |
| §6 commit | 846-862 | 680 | commit planning artifacts |
| §7 UI routing | 863-885 | 1,300 | UI detection and routing |

- Procedure a script could carry: the provenance stamp, strategy rows, bind and check, self-check, vocabulary check and spec-join already run as scripts. The remainder is judgment or reference prose.
- The reference prose (routing tags plus authoring standards, about 29 KB) is read by authors and checkers, not run by the lead. How much of it the lead re-reads is not measured.

**B. Cost per part and per sprint**
- Step row from `roll.txt` (elapsed/active h, API $ tiered):

| Sprint | Elapsed / active | $ | Operator wait | Compactions | Human msgs |
|---|---|---|---|---|---|
| s323 | 7.7/5.9 | $273 | 0 | 11 | 11 |
| s324 | 19.2/8.4 | $388 | 10.22 h | 23 | 26 |
| s325 | 4.5/3.6 | $130 | 0.17 h | 10 | 13 |

- Lead calls (`h.py`): s323 1,266; s324 2,378; s325 1,077. s325 used a local qwen lead, so lead dollars are $0.
- Lead calls per story: s323 70, s324 125, s325 108. s325 is not cheaper per story than s323.
- s325 lead active by class, 218 min total: other 84, merge 36, snapshot 28, idle-wait 39, dispatch 11, compaction-recovery 8.4, step-reread 5.5, repair 3.7.
- Tool latency (`l.py`): s325 advisor 18 calls, 6.6 min. AskUserQuestion 1 call, 1.3 min (s324: 5 calls, 613 min).
- s325 spawns by phase, from `f.py`. Dollars are `spawns.jsonl` flat; the step's `roll.txt` tiered/flat ratio is 0.84, which I measured, and I infer that spawns.jsonl prices at a single rate:

| Phase | Spawns | $ flat | Wall |
|---|---|---|---|
| Authoring (10 sm + probe) | 11 | 8.8 | 7 min |
| Party seats | 44 | 51.2 | 15 min |
| Party repair, serial lanes, fan-in, rulings | 22 | 20.0 | 53 min |
| Elicitation seats | 11 | 20.5 | 7 min |
| Elicitation repair and fan-in | 11 | 7.8 | 10 min |
| p1 (dispatcher, shards, repair, fan-in) | 22 | 21.2 | 19 min |
| p1 fan-in record re-home (12-04) | 1 | 0.3 | n/a |
| p2 | 17 | 14.5 | 35 min window |
| Strategy author | 2 | 14.6 | 30 min |
| Strategy p1 review | 5 | 7.5 | 6 min |
| Strategy repairs and binding | 4 | 2.6 | n/a |
| Final AC rows | 1 | 0.3 | n/a |

- The total is 151 spawns and $169.2 flat (about $142 tiered), including the 17 p2 spawns.
- Party seats are 44 = 4 seats × 10 stories + 4 cross seats, run once.
- Inseparable: lead-active minutes per part. Only the per-segment totals and the class split are recorded.
- Critical path: every round is serial behind the previous one. Within the 12-03 window (04:40–07:08, 149 min) the spawn-busy union is 87 min and inter-round gaps total 62 min (7, 5, 2, 2, 5, 5, 5, 1, 2, 6, 1, 18, 1, 2). The 18-min gap is before p1. Windows for p2 and strategy have 19 and 12 min of gaps (`j.py`).
- Operator wait in the step is 0.17 h. The gate that follows is not mine: `gate[stories-test-strategy]` reads 2.7/0.7 h, $6, with 1.84 h operator wait in one segment.

**Comparison per story (this is the step label, tiered `roll.txt`)**

| | s323 | s324 | s325 |
|---|---|---|---|
| Stories | 18 | 19 | 10 |
| ACs (my count at sprint close, `ac.py`) | 147 | 201 | 101 |
| Elapsed per story | 25.6 min | 60.7 min (28.4 ex-operator wait) | 27.0 min (26.0 ex) |
| Active per story | 19.8 min | 26.6 min | 21.8 min |
| $ per story | 15.2 | 20.4 | 13.0 |
| $ per AC | 1.86 | 1.93 | 1.29 |
| Active min per AC | 2.4 | 2.5 | 2.2 |
| Spawns in label | 244 | 461 | 134 |

- My s324 AC count is 201, the prior reader's was 189, and s323 was 146 (mine 147). My count is the whole-file regex at sprint-close sha, not re-reconciled; use it only for ratios within this table.

**C. What each part produced**
- Under `_bmad-output/planning-artifacts/s325/` in graph:
  - `stories/` holds 10 story files.
  - `stories-party-repair-p1.md`, `stories-party-serial-repair-p1.md` and `stories-elicitation-repair-p1.md`.
  - `stories-adversarial-p1.md` and `-p2.md`, with `stories-repair-p1.md` and `-p2.md`.
  - `test-strategy.md` (122,592 B, 151 rows), `test-strategy-adversarial-p1.md` and `test-strategy-repair-p1.md`.
  - Gate close commit be223c647 at 12-04 20:34 UTC.
- s324's strategy was 175,956 B with 237 rows. s325's is smaller because there are fewer stories.

**D. Who reads the outputs**
- Check 24 reads the `test-strategy-adversarial-p` series, and Check 21 resolves the Strategy Test IDs rows at the sprint-review gate (step file lines 795-796 and 764).
- `validate-adversarial-convergence.sh` J3 reads only `<stem>-repair-p<M>` and `<stem>-serial-repair-p<M>` names. I did not grep the engine for readers of every produced path.
- Reader-existence for each output is not measured.

**E. What each part caught**
- All figures are from `g.sh`, counting `### F-` headers in the merged passes.

| Round | s325 | s324 |
|---|---|---|
| Party repair dispositions | 163 (+57 serial) | 291 (+70 serial) |
| Elicitation | 64 findings: 3C/24M/37m | 78 dispositions: 3C/38M/39m |
| Stories p1 | 1C/6M/12m | 3C/23M/35m |
| Stories p2 | 0C/2M/3m | 0C/10M/15m |
| Stories p3–p5 | none run | 0C/1M/2m, 0C/4M/1m, 0C/0M/3m |
| Test-strategy p1 | 0C/0M/3m | 2C/7M/8m |
| Test-strategy p2–p5 | none run | 3 MAJOR then 4 MAJOR + 1 CRITICAL at p4 |

- Findings per story at p1: s325 about 1.9, s324 about 3.2 (MAJOR 0.6 vs 1.2).
- Real s325 elicitation CRITICALs, named in commit 0d2b7d47b:
  - Story 1.2 AC3 count fence.
  - Story 3.1 AC5 verdict.
  - Story 2.3 AC1 cells.
- s325 p2 caught a repair-introduced MAJOR: "pass-1 F-1 only partly closed". The p2 record shows `findings_major_repair_introduced: 1`.
- s324 strategy p1 caught a real ordering CRITICAL: story 1.4 AC8 records written at step 13, after the 4b step that must discharge them. s325 strategy p1 found only 3 MINOR.
- Earlier `step-value-*` files: s325 agrees with s324's finding that elicitation is productive and party/p1 earn their cost.
- Another part also catching the same defect: not measured.

**F. Verdicts**
- Party round: KEEP, $51.2 + $20.0 flat (about $60 tiered), 42% of the step. It was run once at 163+57 dispositions in s325. The cross seats are the round's slowest. No cut is justified by this evidence.
- Elicitation: KEEP. $28.3 flat for 3 CRITICAL, 24 MAJOR.
- p1/p2 stories: KEEP. p1 $21.2, p2 $14.5 flat.
- Test-strategy p1 review: KEEP on the s324 ordering catches, not on s325. s325 caught no MAJOR; cost was $7.5 flat review plus $2.6 flat repairs. Its Rule 26(c) removal condition ("no unique MAJOR/CRITICAL over measured sprints") is not met, because s324 shows a CRITICAL.
- Strategy author: SHRINK candidate, NOTE only. One tea agent took 30 min for 151 rows in s325, against 22.6 min for 229 rows in s324. The cause is not measured. Sharding by section would add per-spawn context cost, so no net dollar saving is shown.
- Round dispatchers: s325 used 3 (`Round-dispatcher stories-p1` $1.8, `Run stories pass-2 round` $1.66, `Dispatch test-strategy pass-1 round` $0.3, flat, about $3.8 total). The p1 dispatcher ran 06:49–07:02, the same wall as its shards, so it adds no wall time. UPPER BOUND saving $3.2 tiered, 0 h, per sprint of this size. The prior reader found s324's elicitation and p1–p5 ran with no dispatcher.

**Opportunities, UPPER BOUND unless measured**
- Lead time between rounds: 93 min of gaps across the three s325 windows (62 + 19 + 12), at most about 1.5 h elapsed per sprint of this size. I did not read what the lead does in those gaps (available: lead transcript). Lead dollars are $0 in s325, since the lead was local. A hosted lead (s326) is not priced by step here. Not measured.
- BL-1005 (unchanged-text p2 shards, cited from `docs/analysis/s325-outcomes-b283/bl1005/out3.txt:18,30,33`): in s325 p2 cost $10.91 and 1 of 10 shards was unchanged, $0.75. s324's p3 had 5 of 18 unchanged, $6.72 (line 124). Bound per sprint: $0.75 (s325), $6.72 (s324).
- Step reread: 5.5 min, 52 calls, 2.5% of lead active.

**G. Smallest version**
- The s325 shape (party → repair → elicitation → repair → p1 → p2 → strategy p1 → gate) already keeps every earned catch. The redesign is not larger than a tweak: the opportunities above are lead-gap and dispatcher trims. Neither is grounded in a catch I could remove.

**DEFECTs**
- **D1: the step label understates s325.** The 17 stories pass-2 spawns (12-04 13:24–13:59, $14.5 flat) and 0.51 h lead active sit under `route-fresh-start`. Correct step cost is about $142 tiered (10 stories, $14.2 per story), not $130. For the reconciler, s324's prior reader found 54 hidden spawns for $73.9, so label drift exists in both sprints. The same applies to any figure here I took from the label.
- **D2: merge and J3 disagree at p2.** Commit 49825d5a8 states the merge stamped EXIT_CONDITION_MET over 2 MAJOR while `validate-adversarial-convergence.sh` returned J3 OPEN MAJOR, so a repair round ran: 3 remediators plus fan-in, about $1.2 flat (the changelog append is needed anyway) and about 17 min wall. UPPER BOUND $1.0 tiered, 0.3 h. It needs a validator/merge reconcile, not a step edit.
- **D3: the fan-in record was named by hand.** `-fanin-` is the name J3 does not read (commit 2abb3533a). Fixing it cost one resume segment on 12-04 06:01–06:15 (0.25 h active) and one $0.3 flat remediator. UPPER BOUND 0.25 h, $0.3. Who chose the name is not measured.

**Not measured, and whether it was available**
- Per-part lead-active minutes: not recorded. Lead transcripts are available.
- What the lead does inside the inter-round gaps: available.
- Whether 0.1321's seat refusal works in practice: not exercised in s325.
- Engine version at each s325 step: only the committed text was derived (rulebook waits for the reconcile PR), not the live scripts.
- Readers of each produced path (D): not grepped.
- The cause of the slower 30-min strategy authoring: available.
- s326 stories' authoring cost: the `bug-investigation` step row is $88 for 4.6/1.8 h, but it also carries analysts and triage, so I did not split it.

Scripts and results are in `/private/tmp/claude-501/s/585330788598/scratchpad/stories-test-strategy.tV4PfO/`: `a.py` through `l.py`, `ac.py`, `g.sh`, and a README.txt.
