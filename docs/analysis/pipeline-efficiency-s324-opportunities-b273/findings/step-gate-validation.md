<!-- reply 2026-11-29T22:33:09.906Z -->

**step-gate-validation, part 1 of 2** (about 9,000 characters). Scripts and tables are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-gate-validation.nYCs5I/`. Part 2 holds the part-by-part tables for A, C and D, the per-check zero-FAIL table, and the validator-by-validator build trail.

## Summary
- **The "one program per gate" decision is built and was installed for all of s324.** It is `gate-run.sh` with `gates/*.arms`, shipped in 0.1194.0. Closing a gate through it with no hand path left shipped in 0.1270.0.
- **The "one adjudicator for judgment checks only" decision is not built.** Every non-implementation gate still sends 8 to 11 checks to an adjudicator (1, 2, 3, 4, 7, 16 and others). The decision said only 3, 27, 29 and core-layer.
- **Lead time per non-implementation gate did not fall.** s324 took 259 lead-active min against 247 in s323, with fewer compactions (9 against 23). Wall clock got worse, because the 6 architecture adjudication nonces and the sprint-review nonces ran serially.
- **Total adjudication wall rose 3.2 times**, from 55.7 to 178.8 min. A nonce is one adjudication round, minted and closed with a merged verdict. 5 of the 6 architecture nonces failed Check 29 on the same SPEC.
- **Gate-file reading dropped 68%.** `gate-validation.md` was read 94 times (954 KB) in s324 against 200 times (2,967 KB) in s323.
- **Everything was derived from `out.efQCR6` (corrected reading), the graph transcripts, `gate-adjudication/*.verdict.json`, `gate-run/*` and `gate-metrics.jsonl`.**

## Engine per gate (`engine-timeline.txt`, EST commit times; UTC = EST + 5 h)
| Gate | Window (UTC) | Engine |
|---|---|---|
| carry-over | 11-22 22:49 to 11-23 01:58 | 0.1232.0 |
| requirements | 11-23 12:10 | 0.1232.0 |
| architecture | 11-23 20:22 to 23:16 | 0.1235.0 |
| stories, nonce 1 | 11-24 20:23 | 0.1235.0 |
| stories, nonce 2 | 11-25 16:12 | 0.1241.0 |
| stories, nonce 3 | 11-27 18:11 | 0.1273.0 |
| sprint review and retro | 11-29 | 0.1281.0 |

s323's gates ran on 0.1174.0, before `gate-run.sh` existed. s324's carry-over, requirements and architecture gates did not have 0.1270.0.

## B/E: per gate, s323 against s324
Source: `gatetab.py` reading `segs.jsonl` gate windows. A "call" is a distinct lead assistant message. Compactions are the instrument's per-window figure. Dollars are `spawns.jsonl` list-equivalent; I did not read the cache-write split.

Control: the old instrument (`outoff`) reproduces s323 at 302 min and 26 compactions, matching the previous report's 300 and 26. The corrected reading splits s323's sprint-review window, which was 88.7 min on the old instrument.

| Gate | Lead min s323 / s324 | Calls s323 / s324 | Compactions s323 / s324 | Adjudicator spawns, agent-min, $ s323 / s324 |
|---|---|---|---|---|
| carry-over | 19.3 / 60.6 (128 min operator wait) | 136 / 438 | 2 / 2 | 3, 6.8, $1.55 / 9, 19.2, $3.88 |
| requirements | 22.6 / 15.9 | 199 / 122 | 2 / 1 | 3, 8.2, $1.80 / 0 |
| architecture | 54.1 / 40.6 | 290 / 617 | 6 / 1 | 6, 19.0, $4.19 / 18, 53.5, $12.49 |
| stories | 77.3 / 73.6 (5 windows) | 577 / 554 | 8 / 5 | 8, 7.2, $2.84 / 9, 24.4, $5.59 |
| sprint review | 35.4 / 46.0 | 932 / 169 | 3 / 0 | 8, 22.8, $5.18 / 2, 15.7, $2.93 |
| retro | 38.4 / 22.2 | 151 / 71 | 2 / 0 | 3, 16.1, $5.13 / 4, 11.5, $2.54 |
| **Total** | **247 / 259** | | **23 / 9** | **31, 80, $20.7 / 42, 124, $27.4** |

- s323's sprint-review call count of 932 is inflated by implementation gate-3 work in the window.
- s324's stories windows are clean; they show 0 `gate-transition` calls.
- s324 also has five `gate-validation[handoff]` windows (64 lead min) that I did not count as gate time.
- Spawn counts are floors; label drift hides some.
- s324 also had 22 remediators labelled to gate windows ($9.14). 13 of them sit in the requirements window and are step repair, not gate work.

**Wall-clock per gate, s324**
- Architecture: 2 h 41 min (20:30Z to 23:11Z) over 6 nonces. Nonce mint to merged verdict ran 5.4 to 7.2 min each, 38.5 min in total.
- Sprint review: 2 nonces, nonce-to-verdict 46.7 min in total.
- Retro: the nonce-to-verdict figure was 54.8 min, but the arms ran 4 times between 19:29 and 20:10.
- Adjudication nonce-to-verdict per sprint:

| Sprint | Nonces | Minutes |
|---|---|---|
| s321 | 4 | 24 |
| s322 | 7 | 38 |
| s323 | 8 | 56 |
| s324 | 14 | 179 |

**Verdict rows by program or by hand**
- Metric rows by program: s324 non-implementation gates wrote 268 rows (`gate-metrics.jsonl`, `met3.py`). 130 carry `evidence=ledger`, 63 `verdict.json`, 56 a gate-run path, and 19 are skips. In s323 and earlier the rows were prose.
- The program decides only 4 to 12 rows. 32 to 37 stay PENDING for the adjudicator or the lead.

**Program runtime (`grun.sh`)**

| Gate | Arms runs | Runtime each |
|---|---|---|
| planning | 10 | 75 to 160 s (about 18 min total) |
| story | 7 | about 25 s |
| sprint review | 3 | about 0 s (4 arms) |
| retro | 4 | about 9 s |

**Refusals in non-implementation gate windows (floor: only the first 230 characters of each result were parsed)**

| | s323 | s324 |
|---|---|---|
| advisor-gate DENIED on `gate-run` or `gate-checkpoint` | 0 | 11 |
| steering-budget deny | 0 | 4 |
| post-compact deny | 9 | 5 |
| `sleep` blocked | 0 | 2 |
| `--merge` REFUSED | 1 | 1 |
| snapshot-update REFUSED | 6 | 8 |

- The 11 advisor-gate denials cost 13.9 min from denial to retry (`den.py`). They are procedural: each forces an advisor call, which is Rule 32's touchpoint (the rule that calls the advisor at a gate).
- Gate-run `close` refused with "the lead has not recorded N PASS or SKIP" on 6 of 8 closes. Retro refused 3 times (18, 2 and 2 fails) over 9.1 min, 20:37:16 to 20:46:18.
- The 11 to 15 consumer extension checks that read SKIP each close are hand-recorded one by one.
- Validator FAILs found by the program:
  - H2 attestation missing at the sprint's first gate.
  - Check 33 "brief not readable" (a carry-over variant false positive). The lead hand-patched `planning.arms` and `enforcement-map.yaml` inside graph. 0.1238.0's Check 33 fix is the repair.
  - Check 24 J3 open MAJOR at the stories gate (real).
  - A test-strategy series not converged (real).
  - Check 2a: a RESOLVED HARD_BLOCK with no operator citation (real).
- Adjudicator FAILs: 11 plus 1 FAIL_WAIVED across 14 nonces (the `fails.py` evidence, tabulated in J).

**What the s324 FAILs caught**
- **Check 2, carry-over:** 14 legacy statusless escalations, caught by the now fail-closed vocabulary validator. It was repaired by editing the legacy entries, not by tightening anything.
- **Check 3, architecture:** product-brief says LR-1..13 but the slot holds 17 (`validate-artifact-derivations`). This is a real shipped-artifact catch, but a script already produced it.
- **Check 29 ×5:** EARS (the structured requirement phrasing) and lean-prose issues in SPEC.md. The first four are substantive and the SPEC was rewritten. The fifth is one pointer bullet with no SHALL, which a template-shape scan catches.
- **Sprint review:**
  - Check 1: no `carried:` lines on the editor `-p2` review, and "Verdict: QA PASS" spelled wrongly (script output).
  - Check 16: false positive on a test-double comment.
  - Check 21: 104 strategy id-case pairs with no story-table row (known strategy-doc drift).
- **Story 3a ×2:** partial-by-design coverage. One FAIL, then FAIL_WAIVED. A real judgment catch with no shipped change.

## F/G verdict
- **KEEP the program.** It is the biggest structural win.
- **MOVE** checks 1, 16, 21, 3a-origin enumeration, 2, 4, 7, 20, 1c and 33 into script arms; they restate script output the lead already held.
- **KEEP as the single judgment shard:** 3, 3a (substance), 29 (substance) and 27.
- **CUT** the per-check re-adjudication of unchanged checks.
- **SHRINK** the extension load to checks that can apply.

## I. Each decided change
| Change | Built? (`core/` file:line, release) | Installed at which s324 gates | Measured effect s324 against s323 |
|---|---|---|---|
| One program per gate | Yes. `core/scripts/gate-run.sh:1`, `gate_run.py`, `core/skills/ai-dlc/gates/{planning,story,sprint-review,retro,bug-investigation}.arms`, 0.1194.0. 0.1270.0 closes every gate through it (`gate-validation.md:170`, `:208`). | Arms at all gates. 0.1270.0 at stories nonce 3, sprint review and retro. | Gate-file reads −68%. Compactions 23 to 9. Total lead-active min, not lower (247 to 259). Close refused on 6 of 8 closes. |
| One adjudicator, judgment checks only | No. `planning.arms:69-98` still lists judgment 1 2 3 4 7 16 1c 20 27 29. Sprint review lists 1 2 3 4 7 16 20 21. Retro adds 8 9 core-layer. | n/a | Planning, story and architecture still spawn 3 shards per nonce; sprint review and retro spawn 1 to 2 (the SR/retro spawn counts have no stated cause in the data). Spawns rose 31 to 42. |
| Validators at the producing step's last action | Not built. `architecture.md:352` still runs `gate-run.sh arms` as the gate; no step names a last-action validator. | n/a | The s323 Check 30, 24 and 17 failure classes did not recur at the stories gate. `gate-run` found Check 24 J3 and strategy-not-converged at the gate, after story authoring. |
| `gate_types` on consumer extension checks | Engine support exists (`gate-slice.sh:254,324`). Graph's domain file declares `gate_types: [planning, story, implementation, retro, sprint-review]` at file level only. | n/a | 19 extension rows PENDING at every planning and sprint-review run; the lead records 11 to 15 SKIPs each close. Domain file reads 41 (585 KB) against 53 (1,014 KB), which is lower only because there were fewer reads. |
| Fix the two unexamined-pass validators | Partly. Vocabulary: statusless is now fail-closed (`validate-escalation-status-vocabulary.sh:240-289,358`, 0.1194.0), and the `--open` read arrived in 0.1233.0. Locked-anchor: `validate-locked-anchor.sh:62-65,751-757` prints "EXAMINED NOTHING" without a PASS word but still exits 0. | Both at carry-over (0.1232.0). | The vocabulary arm fired on carry-over (14 legacy entries). Locked-anchor ran 18 times in one stories program run and PASSed all 18, so the unexamined case was not exercised. |
| BL-819 gate items | Partial. Subjects: 0.1200.0 (rule text kept), 0.1205.0 (re-read only the needed section), 0.1270.0 (PARTIAL lines), 0.1275.0 (backstop closes a gate the lead walked out of). | 0.1275.0 not at the architecture gate. | Compactions 23 to 9. 5 post-compact denials remain. |
| BL-913 scripted gate transition | Implementation gate 3 only (`gate-transition.sh`, 0.1006.0). | n/a | Non-implementation gates use `gate-run.sh`. One `gate-transition` call in s324 non-implementation windows. |
| 0.1279.0 convergence validator in process | Built (0.1279.0). | After 11-28 22:38 EST, so before the sprint-review and retro windows. Neither gate runs Check 24. | **Not measurable on s324.** The last Check 24 run was 11-27. |
| 0.1280.0 and 0.1281.0 check 7 by script | Built, implementation gate 3 only. | 0.1281.0 from 11-28 22:38 EST. | Outside this subject. Check 7 stays a judgment row at the non-implementation gates. |

Also: `gate-validation.md` is 249,710 B / 3,589 lines, against 247,205 B in s323. It has not shrunk.

[PART 1 of 2 — ask for the next part: J (zero-FAIL record), K (opportunities), "Not measured", and the build trail by release]

<!-- message to team-lead 2026-11-29T22:34:02.697Z -->

step-gate-validation 1 of 3 (hook denied findings.md; scripts+README in /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-gate-validation.nYCs5I/).
SUMMARY: One program per gate is BUILT (gate-run.sh + gates/*.arms, 0.1194.0; close-through-program 0.1270.0, installed as 0.1271.0 11-27 04:23Z, so after all planning gates and stories nonces 1-2 - your timing confirmed). One adjudicator for judgment only (3,27,29,core-layer) is NOT built: planning.arms:69-98 still sends 1 2 3 4 7 16 1c 20 27 29; SR 1 2 3 4 7 16 20 21; retro +8 9 core-layer; story 1 2 3 4 7 16 3a 5. Lead-active per non-impl gate did not fall: 247 (s323) vs 259 (s324) min (gatetab.py, same corrected instrument; old instrument reproduces s323 302 min/26 compactions = previous 300/26). Compactions 23->9. gate-validation.md reads 200 (2,967 KB)->94 (954 KB). Adjudication nonce->verdict wall 55.7->178.8 min (8->14 nonces). Adjudicator 31 spawns/80 agent-min/$20.7 -> 42/124/$27.4 (floor). File still 249,710 B (s323 247,205).
PER GATE lead min / calls / compactions (s323 -> s324): carry-over 19.3/136/2 -> 60.6/438/2 (+128 min operator wait, Check 33); requirements 22.6/199/2 -> 15.9/122/1 (carry-over sprints skip requirements gate adjudication, 0.1218.0); architecture 54.1/290/6 -> 40.6/617/1; stories 77.3/577/8 -> 73.6/554/5; sprint review 35.4/932(incl impl gate-3)/3 -> 46.0/169/0; retro 38.4/151/2 -> 22.2/71/0. Calls = distinct assistant messages (previous 1,440 not reproduced: different definition).
Engines: carry-over, requirements 0.1232.0; architecture, stories-1 0.1235.0; stories-2 0.1241.0; stories-3 0.1273.0; SR, retro 0.1281.0. s323 0.1174.0 (no gate-run.sh).

<!-- message to team-lead 2026-11-29T22:34:10.369Z -->

step-gate-validation 2 of 3.
SPAWNS s323 -> s324 (n, agent-min, $): carry-over 3,6.8,1.55 -> 9,19.2,3.88 (3 re-dispatched after --merge REFUSED by content seal: 6.9 agent-min, $1.15, ~9 wall min); architecture 6,19.0,4.19 -> 18,53.5,12.49; stories 8,7.2,2.84 -> 9,24.4,5.59; SR 8,22.8,5.18 -> 2,15.7,2.93; retro 3,16.1,5.13 -> 4,11.5,2.54; requirements 3,8.2,1.80 -> 0.
FAILS s324 (verdict.json, 14 nonces): 11 FAIL + 1 FAIL_WAIVED. Check 2 carry-over (14 legacy statusless escalations; vocabulary validator now fail-closed, validate-escalation-status-vocabulary.sh:240-289,358); Check 29 x5 architecture (nonces 203015,205655,211836,213658,215949; substance x3, clause-8 lean prose x1, one line SPEC.md:127 pointer bullet x1; PASS at 230026 - so five FAILs, not three); Check 3 architecture (brief says LR-1..13, slot holds 17; script validate-artifact-derivations found it); SR nonce1: Check 1 (no carried: lines; "QA PASS" spelling), 16 (stub audit on test-double comment, likely false positive), 21 (104 strategy id pairs unresolved, known drift) - all three are script output; story 3a FAIL then FAIL_WAIVED. s323: 2 FAIL; s322: 1.
REFUSALS in gate windows (floor, first 230 chars): advisor-gate DENIED on gate-run/checkpoint 0->11 (13.9 min deny-to-retry); steering-budget 0->4; post-compact 9->5; sleep-blocked 0->2; merge REFUSED 1->1; snapshot REFUSED 6->8. gate-run close refused "lead has not recorded N" on 6 of 8 closes (retro 3 times, 9.1 min). Program findings: H2 first-gate attestation (procedural), Check 33 rc2 on carry-over variant (false positive; lead hand-patched planning.arms/enforcement-map inside graph; fixed 0.1238.0), Check 24 J3 open MAJOR and test-strategy not converged at stories (real), 2a RESOLVED without operator citation (real).
PROGRAM runtime: planning 10 runs 75-160 s (~18 min), story 7 x ~25 s, SR 3 x ~0 s (4 arms), retro 4 x ~9 s. Rows by program: 268 non-impl metric rows in s324 (130 ledger, 63 verdict.json, 56 gate-run path, 19 skip); s321-s323 all hand prose. Program decides only 4-12 rows; 32-37 PENDING. Advisor calls in gate windows: 39/22.1 min -> 48/18.9 min.
DECIDED CHANGES: validators-at-producer NOT built (architecture.md:352 runs gate-run arms as the gate); gate_types per extension check unused by graph (file-level lists all 5 types; 19 extension rows PENDING at planning/SR, 16 retro; lead records 11-15 SKIPs per close); locked-anchor only re-spelled "EXAMINED NOTHING", still exit 0 (validate-locked-anchor.sh:62-65,751-757); BL-819 partial (0.1200/0.1205/0.1270/0.1275); BL-913 gate 3 only (0.1006.0); 0.1279.0 in-process convergence NOT measurable (no Check 24 run after install); 0.1280/0.1281 check 7 gate 3 only.

<!-- message to team-lead 2026-11-29T22:34:16.885Z -->

step-gate-validation 3 of 3.
J (chk.py, 33 verdict files s321-s324, 309 rows, floor; s322 pass-1 rotated away): never non-PASS: 4 (33 evals), 7 (33), 1c (17), 20 (24), 27 (17), 33 (8), 5 (6), 8, 9, core-layer (3 each). Non-PASS: 1 (2/33), 2 (2/33), 3 (2/33), 16 (1/33), 21 (1/7), 29 (5/17), 3a (2/6). Evidence cites a script output in 172/309 rows (Checks 2, 16, 33, 5 in every row: script arms in disguise). Run twice+: architecture re-adjudicated every other check on unchanged subject 5 more times: ~10 spawns, ~30 agent-min, ~$6.9 upper bound.
K (upper bounds, overlapping):
1 DEFECT gate-run close refuses 6 of 8 on unrecorded extension rows; arms should auto-NA rows no scope matches, and graph should declare per-check gate_types (also cuts 585 KB domain-file reads): ~20 min/sprint.
2 DEFECT advisor-gate hook before gate-run arms/close: 11 denials, 13.9 min; the entry is rendered by program since 0.1270.0, drop it (previous report decided; not built).
3 DEFECT re-dispatch only FAILed/changed checks: ~$6.9, ~30 agent-min (wall small).
4 Move SR 1, 16, 21 and Check 3 derivation and Check 2 into arms (sprint-review.arms has 4 arms): ~20 min SR wall + ~25 min architecture nonce.
5 Check 29 shape lint (template + SHALL per success bullet) as SPEC authoring last action: removes nonce 5 (~23 min, $2.1); fix the grader rubric before nonce 1 (5 FAILs across clauses 5, 8, one line).
6 NOTE SR/retro single adjudicator spawn 9.5 min max vs 4-6 min shards: ~4 min each. 7 NOTE 18 separate locked-anchor starts per story gate. 8 NOTE lead edited consumer-installed engine files for Check 33 (boundary breach).
Smallest gate keeping every shipped-artifact catch (s322 Check 3 LR-S322-9, J2 drift, s323 Check 35, s324 brief-stale, Check 29 SPEC rewrites, J3/convergence, statusless): one program with all script arms; one shard for 3, 3a, 27, 29, core-layer, re-dispatched only for FAILs; lead records nothing; no advisor before arms.
NOT MEASURED: lead-minute class split in s324 gates (available); cache-write dollars (available, default rate used); spawns lost to label drift (floor); operator-authorized grader fixes between architecture passes (available in pending.md, not read); 0.1279.0 effect (unavailable until a later sprint); s321 carry-over/retro unlabelled, s322 pass-1 verdicts rotated (unavailable).

<!-- reply 2026-11-29T22:34:25.208Z -->

A hook denied writing `findings.md`, so I sent the complete findings to you as three numbered messages (1 of 3 to 3 of 3). The scripts and a `README.md` are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-gate-validation.nYCs5I/`.

**Summary**
- The one-program-per-gate decision is built: `gate-run.sh` with `gates/*.arms` shipped in 0.1194.0.
- Closing every gate through that program arrived in 0.1270.0, which graph installed as 0.1271.0 on 11-27 04:23Z. That confirms your timing: every planning gate had already run.
- The single adjudicator for judgment checks only (3, 27, 29, core-layer) is not built. The arms files still send 8 to 11 checks per gate to an adjudicator.
- Lead-active time per non-implementation gate did not fall: 247 min in s323, 259 min in s324, derived the same way. The old instrument reproduces the previous report's 300 min and 26 compactions for s323.
- Compactions inside those gates fell from 23 to 9. Reads of `gate-validation.md` fell from 200 (2,967 KB) to 94 (954 KB).

**Three most important findings**
1. Adjudication wall clock (nonce minted to merged verdict) rose from 55.7 to 178.8 min, over 8 and then 14 nonces. Check 29 failed on 5 of the 6 architecture nonces: four on SPEC content, then one pointer bullet with no SHALL. Your "three times" is five.
2. The gate program creates its own friction:
   - **Hook denials:** the advisor-gate hook denied `gate-run` and `gate-checkpoint` 11 times, 13.9 min from denial to retry.
   - **Close refusals:** `gate-run close` refused 6 of 8 closes because the lead had not recorded the consumer's extension checks. Retro alone took 3 tries and 9.1 min.
   - **Check 33:** the carry-over false positive cost a 128 min operator wait, and the lead hand-patched engine files inside graph.
3. Every s324 sprint-review FAIL (checks 1, 16, 21) was script output, and the stub-audit one is likely a false positive. Moving those checks into the sprint-review arms would have caught them before the adjudicator ran, worth about 20 min of wall clock. Re-adjudicating unchanged checks across the architecture nonces is about $6.9 and 30 agent-min of repeated work.

**Contradictions with the brief and prior report**
- `gate-validation.md` is 249,710 B, not smaller than s323's 247,205 B.
- The previous report's 1,440 lead calls did not reproduce. I count distinct assistant messages, which gives 2,346, including 932 in the s323 sprint-review window.
- `validate-locked-anchor.sh` only re-spells its message to "EXAMINED NOTHING" and still exits 0. The vocabulary validator is fixed and fails closed on statusless entries.
- The 0.1279.0 in-process convergence validator cannot be measured on s324. No Check 24 run happened after it was installed.

No BLOCKER.
