<!-- reply 2026-11-29T22:36:35.596Z -->

**Step reader `step-impl-gates` — PART 1 of 2** (summary, installed-engine facts, item I table)

**Summary**
- s324's implementation gates ran on 0.1195.0–0.1277.0 and the engine already carried most of the previous report's gate changes. Gate 3 was one adjudicator seat per story, QA was dispatched beside code review, and the admission wait was fixed.
- The QA admission wait fell from 340 to 82 seat-minutes, and the worst single seat from 277 to 9 min. Gate-3 seats fell from 137 to 32 and their cost from $71.1 to $48.8 at the 1h rate. The prediction was about $13: one adjudicator seat costs about $1.5, not $0.5.
- Gates 1 and 2 were dispatched in one wave for only 9 of 19 stories. In 9 more, the dispatch guard refused the QA brief because of trailing text on its `shard:` line, and QA started 21.7 min late.
- Passes per story went up, not down: gate 1 1.84 (s323 1.72), gate 2 2.26 (1.56). The handoff validator now refuses four evidence classes (46 WARN lines in s323's 59 plans, 0 in s324's 82), but evidence and bookkeeping findings are still 60% of first-pass findings.
- Gate 3 had its first catch that changed shipped code in four sprints: Check 9 at story 5-3 (CSS parity). Check 22 re-judged one standing waived violation in 20 of 28 passes. 8 of the 10 gate-3 FAIL rows were decided by a script exit the seat re-ran.
- Lead time in the gate label doubled (62 vs 32 min per story). That figure includes story 5.9's authoring and is not a gates-only reading.
- Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/`. Scripts are `seats.py` (seats and $, control: recomputed $ equals `spawns.usd`), `storyfix.py` (story from the seat's brief, 181 of 181 agree with the description), `timeline.py` (J), `final.py` (passes, $/story, rework idle), `refusals.py`, `admission.py`, `gtcalls.py`, `finds.py`, `leadwin.py` and `old/` (the previous scripts re-run with s324). Other outputs are in `*.out`.

**Installed engine for the gates (derived from `engine-timeline.txt` and `git log`)**
- The first s324 commit was on 0.1195.0 (2026-11-20 20:57 EST). Gates ran 11-24 21:2x UTC to 11-29 00:15 UTC on 0.1235.0 (to 11-25 09:03 EST), 0.1241.0–0.1250.0, 0.1253.0–0.1273.0 and 0.1277.0 (from 11-27 21:52 EST).
- The last gate-3 adjudicator seat (1-4) ended 11-28 23:38 UTC, which is 18:38 EST. 0.1281.0 was pulled at 22:38 EST. **0.1280.0 was never installed.** Check 7 as a script and the 19m row did not run in any s324 gate 3.

**A. Parts (file:line verified in the worktree at 0.1281.0)**
- `implementation.md` is 749 lines, 56,858 B, 0 fences. `gate-transition.sh` is 728 lines, 47,017 B. `qa.md` 38,206 B, `code-reviewer.md` 34,188 B, `gate-adjudicator.md` 16,349 B, `pre-reviewer.md` 5,104 B, `gates/implementation-g3.arms` 2,591 B.
- Orchestrate is at `:264`. Gate-3 type loading is `:282-297`. "One call per gate transition" is `:299-337`. The commit-presence and handoff-evidence arms are `:339-373`. Gate-1 partition fan-out is `:383`. The record-only and narrow re-review routes are `:455-464`.
- DAR-fold preflight and "Gates 1 and 2 together" are `:502-529`. Gate 1 after a QA rework is `:521`. Gate 1 after a gate-3 rework (Rule A, GATE1-SKIP) is `:534`. GATE2-SKIP is `:546`. QA partition is `:572`. The lead's serial-QA re-check is `:672`.
- Gate 3 is now `gate-run.sh arms --gate implementation-g3` with `gates/implementation-g3.arms`.
  - Script rows: 2a, 2c, 4, 7, 16, 19m, 25 and H2.
  - Judgment rows: 1, 2, 3, 5, 6, 8, 9, 10, 11, 11a, 19 and 22.
  - One adjudicator seat (shard 1/1).
  - At 0.1277.0, with no 7 and no 19m, the adjudicator's worklist is 13 checks. This matches 364 rows over 28 verdict files.
- I read `:264-373` and `:502-529` and grepped the rest. I did not read the role files end to end, graph's `qa-domain.md`, `code-reviewer-domain.md`, `bug-class-sweep` override or `extensions/checks/*`.

**B. s324 costs (derivations: `seats.py`, `final.py`, `classes_tab.py`, `steps_tab.py`)**

| Per sprint | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Stories | 24 | 8 | 18 | 19 |
| Gate seats: g1 / g2 / g3 / pre | 71/60/90/0 | 26/20/13/0 | 61/68/137/2 | 69/109/32/23 |
| Closing-writer seats (a code-reviewer role) | 24 | 7 | 15 | 21 |
| Gate $ (g1+g2+g3+pre), 1h rate | 261.9 | 65.9 | 265.4 | 208.8 |
| Gate $ (g1+g2+g3+pre), 5m rate | 226.1 | 56.5 | 225.8 | 178.1 |
| Gate $ per story, 1h / 5m | 10.91 / 9.42 | 8.23 / 7.06 | 14.74 / 12.54 | 10.99 / 9.37 |
| Rework dev seats and $ (1h) | 4 / 9.3 | 3 / 1.3 | 14 / 32.6 | 12 / 16.7 |
| Remediator seats and $ (1h) | 0 | 3 / 3.7 | 0 | 31 / 23.0 |

- Seat counts and dollars come from `spawns.jsonl` step labels (`implementation`, `gate-validation[implementation]`). They exclude s324 seats after 11-29 03:40 (sprint-review fix cycles).
- The 31 s324 remediators include story 5.9's authoring repairs. About 16 of them were gate-3 record repairs (status or planning-copy drift, Check 5/6 fixes).
- Lead in `gate-validation[implementation]` (`steps.csv`, `classes.jsonl`):

| | s323 | s324 |
|---|--:|--:|
| Elapsed h | 10.5 | 50.5 (27.8 h of it operator wait) |
| Active h | 9.7 | 19.8 |
| Calls | 2,876 | 4,928 |
| Compactions | 42 | 30 |

  - Per story: 160 calls and 32 min in s323, 259 calls and 62 min in s324.
  - Class minutes, s323 → s324: other 143 → 589, idle-wait 25 → 134, merge 136 → 152, snapshot 68 → 105, dispatch 38 → 60, gate-run 88 → 82.
  - Advisor calls rose from 61 to 175. `ctx_execute` calls rose from 47 to 492.
  - Confounds: the lead ran on local models (qwen38flash, deepseek41). One lead session (`b650149b`: 445 calls, 129 min) authored story 5.9 (adversary passes, repair) under this label. Removing it leaves 236 calls and 56 min per story, still about 1.5x s323.
- Gate-transition calls (`gtcalls.py`, executed Bash pairs):

| | s323 | s324 |
|---|--:|--:|
| Gate-3 calls | 41 | 65 |
| Gate-3 mean s | 35.4 | 14.5 |
| Gate-3 sum min | 24.2 | 15.7 |
| Gate-1/2 refused calls | 25 of 86 | 14 of 73 |

- s324's gate-3 median is 0.4 s because many calls are quick re-runs.

**I. Each decided change: built? installed? effect (s324 vs s323)**

| Change | Built (file:line, release) | Installed in s324 | Measured effect |
|---|---|---|---|
| Gates 1+2 together on one sha, one merged rework | `implementation.md:516`, `qa.md:76`; 0.1189.0 | Yes, 0.1195.0 on | First g1-to-g2 seat lag, median 45.1 → 21.7 min (p90 76.1 → 21.7). 9 of 19 stories had g1 and g2 in one wave. Dispatch guard refused 9 QA seats at 22:42 on 11-24. Cause: `ai-dlc-dispatch-guard.sh:1610` takes everything after the first space of the `shard:` line as the story key, so "5-1 — whole validation…" fails. The lead re-dispatched 21.7 min later (about 195 story-min). Stories with both reviews NEEDS_REWORK at pass 1: 5 → 3. Gate-2 passes per story rose 1.56 → 2.26 |
| Gate 3: script arms + one adjudicator | 0.1189.0 (`adjudication_by_gate`, rows 2c and 16), 0.1199.0 (gate runner, check 4), 0.1280.0 (check 7, 19m), 0.1281.0 (fix-forward) | 2c, 16, 4, 2a, 25, H2 yes. Check 7 and 19m **no** | g3 seats 137 → 32, $71.1 → $48.8 (5m $59.3 → $42.7), seat-min 333 → 301. g3 plans per story 1.39 → 1.21. Rows restating a script (Checks 2, 5, 22): 84 of 364 (23%, s323 27%). Checks 3, 8, 10 stay judgment by operator ruling. The check-7 FAIL side was only seed-tested (`backlog.md` BL-1186 0.1280.0 paragraph); the lead's reading says it fails 7 of 8 s324 plans falsely (not re-derived) |
| Records-only classes refused at handoff | 0.1189.0 unit F, `HE_STRICT_TIER: 1` marker; the marker is present in the validator at all 4 s324 bases checked (control: HEAD = 1) | Yes | WARN lines for capture-unresolved, head-missing, section-empty and placeholder: 46 in 59 plans (s323) → 0 in 82 plans. head-tree WARN 653 → 934 lines in 80 of 82 plans. Records-only reworks (tier C) 6 → 7 of 24. E+B share of first-pass C/I findings 49% → 60% |
| Check 22 moved to dispatch | Not built. 0.1238.0 made a waived violation reach the adjudicator instead | Yes | 20 of 28 verdict files carry check 22 FAIL_WAIVED (one standing OVERRIDDEN entry, re-verified every pass) |
| BL-1186 admission (items 1-3) | 0.1189.0 | Yes | QA admission wait 340 → 82 min, refusal results 59 → 22, max seat 277 → 9 min (`admission.py`; control: s323 reproduces 277) |
| BL-1186 item 14 (plan aside on re-arm) | 0.1276.0 | From 0.1277.0 only | 28 g3 verdict files for 23 g3 plans. Dispatch guard refused 5 adjudicator briefs on a stale nonce (one cost 16.9 min, 5-3) |
| BL-1166 pre-reviewer | `pre-reviewer.md`; 0.1168.0 (write tools removed 0.1199.0) | Yes | 23 seats, $4.8, 0.1-0.9 min each. 15 of 24 returned findings. Gate-1 pass-1 NEEDS_REWORK 7/20 → 6/19. EVIDENCE+BOOKKEEPING share of gate-1 pass-1 C/I findings 44% → 62% |
| BL-1030 GATE1-SKIP after gate-3 rework | 0.1137.0 (gate 1), 0.1168.0 (gate 2) | Yes | 4 skip plans (3-1, 4-1; both gates), zero seats. s323's "11 skips" came from gate logs, not re-derived |
| BL-512 discards for lead paperwork | 0.1238.0 route, via BL-817 reopen | Yes | 0 passes redone for a Check 22 waiver. 5 extra adjudications came from real FAILs |
| BL-846 QA class sweep | `qa.md` + `implementation.md:273`; 0.968.0 | Yes | 5-3 QA passes 4 and 5 re-raised "5-2 record's flag-on command lines differ" and "capture head headers wrong". Not shown to prevent repeats |
| BL-507 / 808 / 809 delta re-review, record-only route | 0.1063.0 / 0.1108.0 / BL-809 outcome NOT MET | Yes | p2+ code-review files per story 0.70 → 0.84. Record-only routes in plans: 8 (g1 1, g2 7). Narrowed: 1 |
| BL-804 derivations replay | PARTIAL 0.1246.0 | Yes | Not measured here (planning-step remediator joins) |

`[PART 1 of 2 — ask for the next part: J, K, D to H, not measured]`

<!-- message to team-lead 2026-11-29T22:37:03.527Z -->

step-impl-gates (full text follows in my final reply). Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/ (README.txt).
Verified your input: gate-validation[implementation] lead active before 11-27T04:23Z = 10.96 h, after = 8.80 h (segs.jsonl); c0afdac6 op wait 864 min = 14.4 h. Confirmed. Note the label also holds story 5.9 authoring (session b650149b, 445 calls/129 min).
Top findings:
1. Most gate changes were already installed in s324 (gates 1+2 together 0.1189.0, gate 3 = script arms + ONE adjudicator 0.1189/0.1199, admission 0.1189, handoff refusals). Gate-3 seats 137->32, $71.1->$48.8 (seat $1.5, not predicted $0.5); QA admission wait 340->82 min (max seat 277->9). 0.1280.0 (check 7 script, 19m) was NEVER installed in s324 (pulled 0.1277->0.1281 after the last gate 3).
2. DEFECT: dispatch guard ai-dlc-dispatch-guard.sh:1610 takes the whole text after the first space of the shard line as the story key; a QA brief "shard: 1/1 5-1 — whole validation..." was refused for 9 stories at 22:42 on 11-24, QA started 21.7 min late (~195 story-min). Only 9/19 stories had g1+g2 in one wave. Passes/story rose: g1 1.84 (1.72), g2 2.26 (1.56); handoff WARN classes 46->0 but evidence+bookkeeping still 60% of first-pass findings.
3. Gate 3: check 22 re-judged one standing OVERRIDDEN waiver in 20 of 28 passes; 8 of 10 real FAIL rows (checks 5x5, 6x2, 1x1) were script exits the seat re-ran; Check 9 at 5-3 caused a CSS parity commit (first gate-3 shipped-code catch in 4 sprints). Gate-3 queue: four clean stories waited ~44 h for gate 3 while the lead ran 5.9 authoring and rework stories; first-pass-end to g3 start median 168 min (s323 60).
Contradiction: previous report predicted gate-3 seat ~$0.5 and ~$52 saving; measured saving ~$22.

<!-- reply 2026-11-29T22:38:18.007Z -->

# step-impl-gates: complete findings (s324 against s321–s323)

## Summary

- Most of the previous report's gate changes were already installed when s324 ran. The first s324 commit was on 0.1195.0 and the gates ran on 0.1235.0 to 0.1277.0.
  - Gate 3 is one adjudicator seat per story, QA is dispatched beside code review, the suite-admission wait is fixed, and the handoff validator refuses four evidence classes.
- **Wall clock.** Gate-3 seats fell from 137 to 32, and the QA admission wait fell from 340 to 82 seat-minutes (worst seat 277 to 9 min).
  - Passes per story went up: gate 1 1.84 (s323 1.72), gate 2 2.26 (1.56).
  - Lead time in the gate label doubled to 62 min per story, but that figure includes story 5.9's authoring.
- **Gates 1 and 2 together.**
  - They were dispatched in one wave for only 9 of 19 stories.
  - A dispatch-guard parse defect (`ai-dlc-dispatch-guard.sh:1610`) refused 9 QA briefs at 22:42 on 11-24, so QA started 21.7 min late.
- **Gate 3.**
  - Dollars fell from $71.1 to $48.8 (1h rate). The prediction was about $13, because one adjudicator seat costs about $1.5, not $0.5.
  - Check 22 re-judged one standing waived violation in 20 of 28 passes.
  - 8 of the 10 real FAIL rows were script exits that the seat re-ran.
  - Check 9 at story 5-3 produced the first gate-3 catch that changed shipped code in four sprints.
- **Queueing.** Four stories that were clean at 23:14 UTC on 11-24 waited about 44 h for gate 3 (1-1, 2-1, 5-1, 5-6). The lead was running story 5.9 authoring and the rework stories in that time.
- **0.1280.0 never ran in s324.** Graph went 0.1277.0 to 0.1281.0 after the last gate 3, so the Check 7 script and the 19m row were not exercised.
- Your input is confirmed: gate-validation[implementation] lead-active time is 10.96 h before 0.1271.0 (11-27 04:23Z) and 8.80 h after, and session `c0afdac6` has an 864 min (14.4 h) operator wait. Story 1-4 had 5 gate-1 plans and 4 gate-2 plans (three rework passes after the first).
- Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/` (scripts and outputs named in `README.txt`).

## Installed engine for the gates

Derived from `engine-timeline.txt` and `git log` in the worktree.

- The first s324 commit was on 0.1195.0 (2026-11-20 20:57 EST). The gates ran 11-24 21:2x UTC to 11-29 00:15 UTC.
- Engines during the gates: 0.1235.0 until 11-25 09:03 EST, then 0.1241.0 to 0.1250.0, 0.1253.0 to 0.1273.0, and 0.1277.0 from 11-27 21:52 EST.
- The last gate-3 seat (story 1-4) ended 11-28 23:38 UTC, which is 18:38 EST. 0.1281.0 was pulled at 22:38 EST. **0.1280.0 was never installed.**

## A. What the step is told to do

File:line anchors verified in the worktree at 0.1281.0. Sizes were measured with `wc`.

| Item | Size |
|---|---|
| `implementation.md` | 749 lines, 56,858 B, 0 fences |
| `gate-transition.sh` | 728 lines, 47,017 B |
| `qa.md` | 38,206 B |
| `code-reviewer.md` | 34,188 B |
| `gate-adjudicator.md` | 16,349 B |
| `pre-reviewer.md` | 5,104 B |
| `gates/implementation-g3.arms` | 2,591 B |

The step's parts, in order:

- Orchestrate: `:264`.
- Gate-type loading: `:282-297`.
- One call per gate transition: `:299-337`.
- Commit-presence and handoff-evidence arms: `:339-373`.
- Gate-1 partition fan-out: `:383`.
- Re-review record-only route: `:455`; narrowing: `:464`.
- DAR-fold preflight: `:502`.
- "Gates 1 and 2 together": `:516`.
- Gate 1 after a QA rework (Rule A): `:521`.
- Gate 1 after a gate-3 rework (GATE1-SKIP): `:534`.
- GATE2-SKIP: `:546`.
- Handoff preflight before gate 2: `:556`.
- QA record-only route: `:561`.
- QA partition: `:572`.
- Lead re-run of a serial QA's check: `:672`.
- Worktree freeze: `:683`.
- Per-story bookkeeping: `:702`.

Gate 3 now runs `gate-run.sh arms --gate implementation-g3` against `gates/implementation-g3.arms`.

- **Script rows:** 2a, 2c, 4, 7, 16, 19m, 25, H2.
- **Judgment rows (one adjudicator seat):** 1, 2, 3, 5, 6, 8, 9, 10, 11, 11a, 19, 22.
- **Lead rows:** 12, 13, 14, 15, H1.
- At 0.1277.0, with no 7 and no 19m, the adjudicator worklist is 13 checks. That matches 364 rows over 28 verdict files.
- The role file asks for judgment, and the call, the arms and the snapshot rows are scripts.

I read `:264-373` and `:502-529` and grepped the rest. I did not read the role files end to end, graph's `qa-domain.md`, `code-reviewer-domain.md`, the `bug-class-sweep` override, or `extensions/checks/*`.

## B. What each part cost

Derivations: `seats.py`, `final.py`, `classes_tab.py`, `steps_tab.py`, `tools_tab.py`, `gtcalls.py`. The control for `seats.py` is that recomputed 1h dollars equal `spawns.usd` exactly ($1,585.2 on 1,092 seats).

Seat counts and dollars come from the `spawns.jsonl` step labels `implementation` and `gate-validation[implementation]`. Seats after 11-29 03:40 (sprint-review fix cycles) are excluded for s324.

| Per sprint | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Stories | 24 | 8 | 18 | 19 |
| Seats g1 / g2 / g3 / pre | 71/60/90/0 | 26/20/13/0 | 61/68/137/2 | 69/109/32/23 |
| Closing-writer seats (a code-reviewer role) | 24 | 7 | 15 | 21 |
| Gate $ (g1+g2+g3+pre), 1h rate | 261.9 | 65.9 | 265.4 | 208.8 |
| Gate $ (g1+g2+g3+pre), 5m rate | 226.1 | 56.5 | 225.8 | 178.1 |
| Gate $ per story, 1h / 5m | 10.91 / 9.42 | 8.23 / 7.06 | 14.74 / 12.54 | 10.99 / 9.37 |
| Rework dev seats and $ (1h) | 4 / 9.3 | 3 / 1.3 | 14 / 32.6 | 12 / 16.7 |
| Remediator seats and $ (1h) | 0 | 3 / 3.7 | 0 | 31 / 23.0 |
| Closing writers $ (1h) | 10.8 | 2.6 | 7.1 | 5.3 |

- The 31 s324 remediators include story 5.9's authoring repairs. About 16 were gate-3 record repairs (Check 5 status drift, planning-copy sync, Check 6, deferred_acs).
- **Shards per wave.** The first figure counts seats per wave; the second counts waves (waves come from a 10-min chain per story and gate).
  - Gate 1 seats per wave: s321 2.03, s322 1.33, s323 2.00, s324 1.92.
  - Gate 2 seats per wave: 1.94, 1.56, 2.62, 2.67.
  - s324 had 36 gate-1 waves (26 with a single seat) and 40 gate-2 waves (24 with a single seat).

**Gate passes per story** (`final.py`, from gate plans):

| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Gate-1 passes | 2.12 | 2.50 | 1.72 | 1.84 |
| Gate-2 passes | 1.50 | 1.75 | 1.56 | 2.26 |
| Gate-3 passes | 1.08 | 1.88 | 1.39 | 1.21 |

- **Review-file view** (`finding_mix.py`):
  - Code-review passes per story: 1.79, 2.5, 1.7, 1.84.
  - QA passes per story: 1.35, 1.89, 1.6, 2.26.
- **Clean first time.** Stories with pass-1 APPROVED and PASS and no later review file of either kind: 5 of 24, 2 of 8, 6 of 17, 7 of 19.
- **Pass-1 verdict pairs** (`pass1_pairs.py`, s324): both ok 10, code review ok and QA NEEDS_REWORK 3 (3-1, 5-3, 5-5), both NEEDS_REWORK 3, code review NEEDS_REWORK and QA ok 3. The s323 counts were 6, 4, 5, 2.
- **Rework tiers** (`tiers.py`, s324):
  - Gate 1, 11 reviews (plus 1 with no later plan): A 1, B 7, C 2.
  - Gate 2, 13 reviews: B 7, C 5, other 1.
  - s323 had A 3, B 10, C 6 (tier A is a code path changed; B is a test path; C is records only).
  - The sole tier-A gate-1 review is 5-9's CODE-class Critical finding.
- **First-pass C/I finding classes, s324 gate 1 and gate 2 pass 1** (42 findings): CODE 1, TEST 16, EVIDENCE 13, BOOKKEEPING 12. EVIDENCE plus BOOKKEEPING is 60%. For s323 the figure was 23 of 47 (49%).

**Lead in `gate-validation[implementation]`** (`steps.csv`, `classes.jsonl`, `tools.jsonl`):

| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Elapsed h | 7.9 | 5.1 | 10.5 | 50.5 (27.8 h operator wait) |
| Active h | 6.2 | 3.5 | 9.7 | 19.8 |
| Calls | 929 | 862 | 2,876 | 4,928 |
| Compactions | 11 | 8 | 42 | 30 |
| Active min per story | 15.6 | 26.4 | 32.4 | 62.4 |

- **Class minutes, s323 to s324:** other 143 to 589, idle-wait 25 to 134, merge 136 to 152, snapshot 68 to 105, dispatch 38 to 60, gate-run 88 to 82, step-reread 32 to 18, compaction-recovery 39 to 35.
- **Calls, s323 to s324:** advisor 61 to 175, `ctx_execute` 47 to 492, Bash 1,840 to 2,982.
- The label also holds non-gate work. Session `b650149b` (445 calls, 129 min) authored story 5.9. The lead ran on local models (qwen38flash, deepseek41), so call counts are not model-neutral. Without `b650149b` the figure is 236 calls and 56 min per story, still about 1.5 times s323. This is not a gates-only reading, and I could not split the label by story.
- **Gate-transition calls** (`gtcalls.py`, executed Bash pairs):

| | s323 | s324 |
|---|--:|--:|
| Gate-3 calls | 41 | 65 |
| Mean s | 35.4 | 14.5 |
| Sum min | 24.2 | 15.7 |
| Gate-1/2 calls refused | 25 of 86 | 14 of 73 |

  - The s324 gate-3 median is 0.4 s because many are quick re-runs.
  - The REFUSED classes fell from `empty-cell` 23, `lines` 16, `dar-fold` 9, `handoff-evidence` 6 (s323) to `dar-fold` 9 and 1 each of `check-5`, `prior-review`, `prior-validation` (s324).

**Dispatch-guard refusals** (`refusals.py`, 1,341 Agent calls paired):

- 142 were refused over all roles. 112 of them carry a timestamp, and the delays below are over those.
- By role: 34 QA, 27 code-reviewer, 3 code-reviewer-escalated, 5 gate-adjudicator.
- The rest are `Deliverable:` line refusals (32 adversary, 29 remediator).
- The gate-role refusal delays sum to 237 min, with a median of 0.5 min. 195 of those minutes are the 9-story QA case below.

## C and D. What each part produced and who reads it

**Gate-3 verdicts** (`g3_checks.py`, from `_bmad-output/implementation-artifacts/s324/gate-adjudication/*.verdict.json`, 28 implementation files, control gate type NOPE = 0).

| Check | s321 P/F | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| 1 | 27/0 | 14/1 | 24/2 | 27/1 |
| 2, 3, 7, 8, 10 | 0 FAIL | 0 | 0 | 0 |
| 4 | 27/0 | 15/0 | 26/0 | script row |
| 5 | 27/0 | 15/0 | 26/0 | 23/5 |
| 6 | 27/0 | 15/0 | 26/0 | 26/2 |
| 9 | 24/3 | 15/0 | 26/0 | 26/2 |
| 11 | 27/0 | 15/0 | 24/2 | 28/0 |
| 11a | 27/0 | 14/1 | 21/5 | 28/0 |
| 16 | 27/0 | 15/0 | 26/0 | script row |
| 19 | 25/2 | 9/6 | 26/0 | 28/0 |
| 22 | 27/0 | 15/0 | 25/1 | 8 pass / 20 FAIL_WAIVED |

- Non-PASS rows in s324: 30 in 23 of 28 files.
  - 20 are check 22 FAIL_WAIVED.
  - 10 are real FAILs: check 5 ×5, check 9 ×2, check 6 ×2, check 1 ×1.
- Check 22 evidence is the same each time. `validate-spawn-ledger.sh` exits 4 RECORDED with one violation (the 3-1 closing-writer row, an unreadable role file), named by one OVERRIDDEN entry. Each adjudicator seat re-runs four arms on it.
- **Check 5 (5 FAILs: 5-5, 5-3, 3-1, 2-3, 4-1).** `sprint-status.sh check-stories` exit 1, with the story's status disagreeing between its two copies (`review` in the story file, `draft` in the planning `sprint-status.yaml`). Remediator seats then synced the planning copy.
- **Check 6 (1-2, 1-3).** The Production Integrity Tests section read `none` for a deployable story.
- **Check 1 (4-1).** `validate-carried-findings.sh` and `check-sprint-review-verdicts.sh` printed FAIL (open carried finding under an APPROVED verdict).
- **Check 9 (5-3, 3-1).** The adjudicator compared shipped CSS to `ui-mockups.md` and found four deviations at 5-3 (dark-theme override lists, a `--muted` fallback colour, the 480px width rule). Commit `f1afd187c` "s324 5-3 gate-3 rework, mockup CSS parity" followed. At 3-1 the deviations were additive and low severity, and the remedy was records.
- **Shipped-code catches in s324.**
  - Gate 1: 5-9 Critical CODE (silent validity guards on `alert_metrics`, fixed).
  - Gate 3: 5-3 Check 9 (CSS parity).
  - Gate 2: none. The one QA CODE finding (3-2 pass 3, "PositionManager address format check dropped") was withdrawn on evidence at pass 4. The sha was unchanged, and the story's AC12 prescribes the removal. That pass 4 was one wasted QA re-run.
- **TEST catches by gates 1 and 2** (the previous report counted these separately; some are test-only): 3-1 and 5-3 "CSS change has no computed-style assertion", 1-2 hand-authored external-read stubs with no provenance, 1-3 no live-derived Polygon shape, 3-2 Playwright spec still asserting removed behaviour.

**Who reads what**

- Check 1 reads review verdict lines and the carried-findings validator reads the Class lines. These are unchanged from the previous report.
- The adjudicator's verdict file is read by Check 26 through `gate-run.sh close`.
- The remediator briefs read the FAIL evidence.
- Graph's `.plan` files are read by the dispatch guard. The 4 s324 plans set aside by item 14 are named `*.plan.<nonce>` and are read by nothing.

## E. What each part caught (s324)

- **Pre-reviewer (23 seats, $4.8, 0.1–0.9 min each).** 15 of 24 returned findings (for example 5-3 unstaged work not in the diff, 5-2 AC3(a) uncovered). Gate-1 pass-1 NEEDS_REWORK went 7 of 20 to 6 of 19. Its sole-source catches cannot be derived from the verdicts.
- **Gate 1.** 1 shipped-code catch (5-9). The rest are test, evidence and bookkeeping findings: 36 pass-1 and later C/I findings on the code-review side, 16 of the pass-1 ones EVIDENCE or BOOKKEEPING.
- **Gate 2.** The honest-green canonical run is still its unique output, for example 1-4 pass 3 "canonical run not green: 2 setup errors in an untouched Docker-backed module". No production-code catch in s324.
- **Gate 3.** 1 shipped-code catch (5-3 Check 9). The other real FAILs were record fixes. Check 22 produced no repair, only a recorded waiver.
- **GATE1-SKIP and GATE2-SKIP.** 4 skip plans on 2 stories (3-1, 4-1), with zero seats.
- **Previous-report sole-source catches** carry over unchanged.

## F. Verdict per part

| Part | Verdict | Engine file |
|---|---|---|
| Handoff call and arms | KEEP. Fix the guard (below). Add refusals for the remaining records classes (Check 11a Dev Agent Record shape, Check 1 prerequisites). | `ai-dlc-dispatch-guard.sh:1610` |
| Pre-reviewer | KEEP at $4.8 and 10 min per sprint. Its effect on gate-1 first-pass NEEDS_REWORK is within noise (35% to 32%). | — |
| Gate 1 | KEEP; the first-pass fan-out is the cost to challenge (K4). | — |
| Gate 2 | KEEP, with the false-positive finding above. | — |
| Gate 3 adjudicator | SHRINK to Checks 9, 11, 11a and 19, plus a judgment half of 1 and 2. | `gates/implementation-g3.arms` |
| Closing writer | SCRIPT. It is a code-reviewer role seat, 21 seats and $5.3 in s324, 0.6 min each. | — |

## G. Smallest version that keeps every earned catch

- Gate 1 and gate 2 plus pre-review, as now.
- Gate 3 as script rows for 1, 5, 6, 22, 2a, 2c, 4, 7 and 16, plus one adjudicator for 9, 11, 11a, 19 and the judgment halves of 1 and 2. The program run before the seat decides the script rows, and the seat is told the deviations that remain.
- Records problems that gates 1 to 3 find (planning-copy drift, `deferred_acs` lag, capture heads) are fixed by the producing script, not by a remediator after the fact.

## H. Not measured, and whether it was available

- Lead time per story in the gate label: the label mixes story 5.9 authoring, sprint-level work and operator waits. A split by story is available from the lead transcripts by timestamp. I did not do it.
- Lead minutes inside each J interval, beyond the two windows I read (`leadwin.py`): available.
- The pre-reviewer's sole-source catches: available by joining its text to the gate-1 pass-1 findings. Not done.
- Whether the 3-2 QA CODE false positive would also have been avoided by a rule that a prescribed removal is not a finding: not tested.
- `extensions/checks/*` and graph's extensions: not read, available.
- BL-804 replay effect and BL-846's same-class repeat rate: not measured. The 5-3 pass 4 and 5 repeats are a read of two review files, not a rate.
- Check 7 and 19m effect on s324: not measurable, because they were not installed. The lead's "7 of 8 falsely" reading in the backlog was not re-derived.
- Operator-wait detail inside the gate label: `asks.py` resolved only 3 `AskUserQuestion` calls (all dated 11-20) of the 19 counted in `tools.jsonl`. I did not read the other 16.
- The 5 extra gate-3 verdict files (28 files for 23 plans) were matched to nonce re-arms only by BL-1186 item 14's own list, which I did not re-derive.
- Counts reproduced from the previous run's scripts match its published figures (s323 passes per story 1.7 / 1.6, tier counts, 277-min QA seat). One figure did not reproduce exactly: my s323 gate-1 seat count is 61 (it was 70), because I classify the 15 closing-writer seats separately.

## Defects (tiered)

- **DEFECT 1** (`ai-dlc-dispatch-guard.sh:1610`). In the 1/1 serial form the guard compares the plan's story with `${SPAWN_SHARD#* }`, which is everything after the first space. A QA brief that carries explanatory text after the story id ("5-1 — whole validation, canonical run in the frozen worktree at the sha.") is refused with "plan is for story `5-1`, not `5-1 — whole validation…`". On 11-24 at 22:42:24 UTC that refused 9 stories' QA seats, and the lead re-dispatched at 23:04:08, 21.7 min later (about 195 story-min of delayed gate 2). The fix is to compare only the first token. The same guard also refused 8 `shard: 3/4 3` briefs because the lead keyed a part by ordinal where the plan names files.
- **DEFECT 2.** Check 22's standing waiver is re-verified by an adjudicator seat on every gate-3 pass (20 of 28). A script that decides "every violation is named by a current-sprint OVERRIDDEN entry whose resolution validator exits 0" removes the adjudicator's four-arm re-check. The program already prints `Check 22 exit 4: RECORDED` into the plan.
- **DEFECT 3.** The gate-3 queue. 1-1, 2-1, 5-1 and 5-6 finished gate 2 at about 23:11 UTC on 11-24 and were adjudicated 11-26 18:47 to 20:33 UTC. First-pass end to gate-3 start has a median of 168 min and a p90 of 2,666 min. The four stories were not on the binding chain, but the same lead capacity ran everything else.

## J. Time between parts, per story (s321–s324)

Derivations: `timeline.py` (seat times from `seats2.tsv`; handoff is the commit time of the first gate-1 plan sha from `plans.tsv`; the lead-session coverage union subtracts time outside any lead session). Control: coverage of 2020-01-01 is 0, and coverage over a real lead session is positive.

| Interval (minutes) | s321 | s322 | s323 | s324 |
|---|---|---|---|---|
| Handoff to first gate seat: median / p90 / max | 0.8 / 2.0 / 9.9 | 5.6 / 13.3 / 34.8 | 3.2 / 6.5 / 10.0 | 46.6 / 56.1 / 715.9 |
| First gate-1 seat start to first gate-2 seat start | 20.4 / 121.9 / 604.7 | 17.4 / 40.7 / 163.3 | 45.1 / 76.1 / 369.8 | 21.7 / 21.7 / 28.9 |
| Gate-1 first-wave end to first gate-2 start | 0.9 / 107.7 / 581.3 | 9.5 / 35.9 / 160.2 | 33.0 / 72.2 / 341.1 | 17.1 / 21.0 / 22.6 |
| Final gate wave end to gate-3 start | 6.5 / 24.7 / 40.8 | 14.3 / 28.6 / 82.3 | 15.4 / 117.6 / 144.0 | 52.9 / 2,644.9 / 2,712.5 |
| First-pass end to gate-3 start | 10.4 / 73.2 / 272.8 | 24.6 / 82.3 / 1,194.3 | 60.0 / 139.5 / 318.2 | 168.4 / 2,666.0 / 4,078.3 |
| Gate-3 seat span (first start to last end per story) | 5.1 / 16.5 / 350.5 | 8.7 / 49.4 / 164.0 | 9.8 / 35.7 / 43.4 | 12.0 / 83.9 / 1,101.3 |
| Gate-3 end to closing-writer end | 6.9 / 18.4 / 91.0 | 9.2 / 13.1 / 24.9 | 19.5 / 30.0 / 56.1 | 5.4 / 80.9 / 552.8 |

- Handoff to gate 1 in s324. 17 of 19 stories were handed off at 21:26 to 21:56 UTC on 11-24 and their gate 1 dispatched at 22:42. The lead's calls in 21:30 to 22:42 (160 calls) were: gate-1 and gate-2 dispatch for 5.5, 5.7 and 5.8 at 21:35:53, gate-transition for 5-6, an `AskUserQuestion` at 21:53 (the ops seat found the rebalancer CloudWatch alert set dead on both chains), a DAR re-fold and planning-copy commit for 5-5, 5-6, 5-8, 2-1 and 2-3 (22:30 to 22:35), and a gate-3 transition for 5-7 at 22:36. Then all remaining gate-1 and gate-2 seats were dispatched at 22:42:24.
- Gate 2 in s324. The 21.7 min lag is the guard refusal in DEFECT 1. Gate-2 seats for those 9 stories started at 23:04:08, 22 min after the refused call. In that time the lead ran four snapshot updates (22:49 to 22:51) and a gate-3 close (22:57).
- Gate 2 end to gate 3 in s324. Between 11-24 23:30 and 11-26 18:40 UTC the lead made 4,709 calls (`leadwin.py`): 153 Agent dispatches (36 adversary, 31 qa, 30 remediator, 19 gate-adjudicator, 19 code-reviewer, 7 dev, 4 general-purpose, 2 dev-escalated), 757 git calls, 232 snapshot calls and 89 `wait-for-deliverable` calls. The adversary and remediator dispatches are story 5.9's test-strategy convergence rounds.
- Rework seat start minus previous gate-seat end (`final.py`, story-bound rework dev seats):

| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Seats | 4 | 2 | 13 | 9 |
| Median min | 1.6 | 0.9 | 5.1 | 80.7 |
| Max min | 12.9 | 1.3 | 11.8 | 3,963.7 |

  - In s324 the sum is 7,453 min, of which 6,059 was inside a lead session (coverage-adjusted). The long ones are stories 5-2 (495 min), 5-6 (2,699) and 5-8 (3,964).
  - `SendMessage` recipients are almost always still running (negative idle), so a "resume after idle" is not the pattern. Rework is a new seat.
- Gate-3 end to closing end in s324 has a p90 of 80.9 min and a max of 552.8 min. The max is 5-3, whose gate 3 was re-run after a rework.

## K. New opportunities (wall clock first, tokens second)

1. **Fix the dispatch-guard `shard:` parse** (DEFECT 1). Wall-clock upper bound 195 story-min of gate-2 delay in s324, on stories not on the binding chain, so sprint-wall effect is likely small. One-line fix, no cost.
2. **Decide Check 5, 6, 1 and 22 by script** (8 of the 10 real FAIL rows and the 20 waived rows).
   - Seat savings are not additive with item 4 below.
   - The remaining judgment checks (9, 11, 11a, 19) did not change shipped code except Check 9 at 5-3.
3. **Fix the planning-copy drift at its producer.** 5 Check 5 FAILs and about 16 gate-3 repair remediator seats (about $7) came from the story file and `sprint-status.yaml` disagreeing. `story-transition.sh` or the dev's last step should update both copies.
4. **Gate-3 seat cost.** One seat costs $1.5 and runs about 7 to 10 min against a 0.5 min script row. If the seat is handed the arms output and only the judgment checks, the 13-check read shrinks. The 28-seat total is $48.8; an upper bound on saving is the 23% of rows that restate a script, so about $11 per sprint.
5. **Gate-3 queue.** Run a story's gate 3 as soon as its gate 2 passes. The lead queue (DEFECT 3) put 44 h between clean QA and gate 3 for four stories. The lead's 4,709 calls in that window are mostly story 5.9 convergence and rework stories.
6. **A QA pass for a finding the AC prescribes.** The 3-2 pass 4 re-ran QA on an unchanged sha for one withdrawn finding. A rule "a finding that the story's own AC prescribes is not a finding" would have saved that pass (one 4-part wave, small).
7. **Closing writer as a script.** 21 seats and $5.3 in s324 (24, 7, 15 earlier), each 0.6 min, all in a code-reviewer role.
8. **Gate-2 fan-out.** 109 seats over 40 waves (2.67 seats per wave) against gate-1's 69 over 36. 24 gate-2 waves were a single seat. Stories with a record-only delta (8 record-only routes) still pay a QA wave.
9. **QA pass count.** 2.26 gate-2 passes per story is the largest rise; 5-3 had 6 QA passes and 1-4 had 4. The records findings (capture heads, `$` lines) are the cause (see tier C). The earlier handoff refusals did not reduce them, because the refused classes were not the ones that recur.

**Challenge to the status quo**

- **Checks never failing.** Over 96 verdict files (s321–s324), Checks 2, 3, 7, 8 and 10 never failed. Checks 4 and 16 never failed in the 68 files before they became script rows. Check 3 stays judgment by operator ruling, with a constant PASS scoring 37 of 37.
- **What would be lost if gate 3 were entirely a program.** The Check 9 catch at 5-3 (CSS parity against a mockup) and the TEST additions from Checks 11 and 11a (5-1 and 5-3 e2e specs in s323). The record-only FAILs are already script exits, so a program would lose none of them.
- **Is pre-review, review and QA one reviewer too many.**
  - On shipped-code catches in s324: pre-review 0 attributable, gate 1 1 (5-9), gate 2 0, gate 3 1.
  - Gate 2's unique outputs are the honest-green canonical run and TEST catches (computed-style assertions at 3-1 and 5-3).
  - The data does not support cutting a reviewer on s324 alone, because the previous sprints' gate-2 production catches (3 in s321 to s323) stay. Pre-review is the cheapest ($4.8) and is the one to measure sole-source on.

## Not measured, and whether it was available

See H above. Additionally: the tool outputs I used were produced by scripts re-run from files in my scratch directory (`README.txt`), except the inline queries listed: Check 9 evidence tails, HE_STRICT_TIER marker check at the four bases (`1d21827b4`, `5764a0674`, `d05736655`, `a1c1fe5dbd`), and the 0.1189.0 / 0.1199.0 / 0.1280.0 commit-message reads. Those are repeatable from the commands in this message but are not saved as scripts.
