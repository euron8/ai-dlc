<!-- reply 2026-11-29T22:35:48.557Z -->

**Task: Outcome readings for BL-1030 and BL-1166 on s324. Both drafts fail the validator on one arm, the missing value citation.**

Scratch dir: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-b-fork-b.9TTVdB`. The paragraphs are `para1030.txt` and `para1166.txt` there.

## PART 1 of 2: BL-1030

**Plain words.** BL-1030 lets gate 1 and gate 2 skip their review seats after a gate-3 rework when the delta is records-only. In s324 the skip fired on the one rework that offered the case. Story 3-1 recorded `GATE1-SKIP` and `GATE2-SKIP` with 0 seats. No seat ran over a records-only delta (0 of 10 class (a) seats), so the expected movement holds. Step-level cost per story did not fall, so the step figure neither confirms nor refutes this mechanism.

**Versions.** The gate-1 skip shipped in 0.1137.0 and the gate-2 skip in 0.1168.0.
- The 3-1 and 5-3 reworks ran on 0.1235.0 (11-24).
- The 2-3 and 5-2 reworks ran on 0.1250.0 (11-25).
- All four rework plans' `sha:` read 0.1235.0.
- Both mechanisms were installed.

**Population.** s324 has 19 stories and 4 gate-3 reworks. Derived by `docs/analysis/bl844-gate2-route-seats/derive-g3.sh` and `engine-at-pass.sh` at graph 4a66b7ce2.

| Rework | Seats that followed |
|---|---|
| 2-3 p2 | none (no g1 or g2 plan between g3 p1 and p2) |
| 5-2 p2 | none |
| 3-1 p2 | g1 p3 `GATE1-SKIP`, g2 p3 `GATE2-SKIP`, 0 seats, 0 non-record paths |
| 5-3 p2 | 17 seats: (a) 10, (b) 7, (c) 0, all over code deltas |

**Before and after.**

| | before (s321 to s323) | s324 |
|---|---|---|
| class (a) seats over a records-only delta | 0 (no discriminating input) | 0 of 10 (a), skip taken on the one case offered |
| plans naming `GATE1-SKIP` | s321 12, s322 6, s323 11 | 14 |
| step `implementation`, per story, gap-inclusive hours (s322 to s324) | 0.99 h | 0.69 h |
| token-equivalent / API / tokens (s322 to s324) | $13.6 / $6.9 / 43.2M | $19.7 / $14.3 / 58.5M |
| lead (s322 to s324) | 0.73 h, $6.6 | 0.48 h, $5.4 |
| subagent (s322 to s324) | 0.60 h, $6.9 | 0.86 h, $14.3 |

- **Step cost:** it rose in dollars, partly because s324 had 13 escalated dev seats (s322 had 6) and 12 escalated reviewer seats (s322 had 0).
- **Seat dollars:** these are estimates at the s324 implementation-step mean per seat (code-reviewer $0.36 over 17 spawns, qa $0.63 over 38). The 10 class (a) seats come to about $5.0 and the 7 class (b) seats to about $4.1. The two skipped seats are at most about $1 as single seats and about $5 as full partitions, an upper bound.

**Script defects found.**
- `derive-g3.sh` refuses on this tree. `core/fixtures/gate-transition/run.sh` no longer asserts the `GATE1-RERUN` form, so the matcher control exits 2.
- On a `skip` route it also prints seats `?` and crashes the seat sum (line 174).
- I ran a scratch copy (`derive-g3.copy3.sh`). It turns the refusal into a printed note and counts a `skip` route as 0 seats.
- Control: the copy's default s321 and s322 run at a9b015557 equals the committed `out-g3.txt` (0 diff lines below the first lines).
- One awk "newline in string" error remains. It comes from an older story with two index spellings and does not touch s324 (4 reworks, matching the plan listing).

**Verdict.** The entry's own measure came out as intended. Its Expected movement was that class (a) seats over a records-only delta stay 0, and it did. The entry's Receipt says it closes on an Outcome line that names the sprint, `derive-g3.sh`, the class (a), (b) and (c) seats with dollars and hours, and the `GATE1-SKIP` records. That is satisfied, with per-seat dollars and hours estimated rather than measured. The entry can close on its own condition. The validator will not let it be stamped LANDED, because the `Verdict: implementation did not fall` line owes a value citation and none exists (see the validator result below). I did not invent one.

**Drafted paragraph.** It goes immediately before the entry's closing `verify: manual` line. The `Verdict:` line follows after a blank line.

```
Outcome measured: s324 (graph 2026-11-20 to 2026-11-29, population: 19 stories, 4 gate-3 reworks), the first complete sprint with gate-3 reworks whose gate-1 and gate-2 re-opens ran on an engine at or above 0.1168.0: the sprint branch read 0.1235.0 at the 3-1 and 5-3 reworks (2026-11-24, engine-timeline of graph's `.claude/.ai-dlc-version` by commit) and 0.1250.0 at the 2-3 and 5-2 reworks (2026-11-25), every rework plan's `sha:` reads 0.1235.0, so both the gate-1 skip (0.1137.0) and the gate-2 skip (0.1168.0) were installed. Tools: `docs/analysis/bl844-gate2-route-seats/derive-g3.sh` and `engine-at-pass.sh` at graph 4a66b7ce2 (the s324 close), `docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py` with `--seats` over the s324 extraction (pin 2026-11-29T22:00:00Z, all instrument corrections on, STORIES 324 = 19 and FALLBACK 324 = 321 patched in a scratch copy). `derive-g3.sh` refused on this tree because the gate-transition fixture no longer asserts the GATE1-RERUN form, and a skip route printed seats `?` and stopped its seat sum; a scratch copy turned the first into a printed note and counted a `skip` route as 0 seats, and its default s321 and s322 run at graph a9b015557 then equals the committed `out-g3.txt` (0 differing lines below the first two). Seats after the 4 s324 reworks: 2-3 and 5-2 were followed by no gate-1 or gate-2 plan (0 seats); 3-1 was followed by `GATE1-SKIP` (g1 p3) and `GATE2-SKIP` (g2 p3), both records-only deltas of 0 non-record paths, 0 seats; 5-3 was followed by 17 seats, class (a) 10 (g1 p3 and g2 p4, 5 seats each, over 2 code paths), class (b) 7, class (c) 0, and no seat over a records-only delta. Class (a) seats over a records-only delta: 0 of 10 after, 0 before (s321, s322 and s323 at engines below 0.1168.0), so the expected movement holds and the first discriminating input is present: the one rework that offered a records-only re-open (3-1) took the skip at both gates, and s324 carries 14 plans naming GATE1-SKIP against 11 on s323, 6 on s322 and 12 on s321. Cost of the seats, estimated and not measured per seat at the s324 implementation-step mean (code-reviewer $0.36 over 17 spawns, qa $0.63 over 38): the 10 class (a) seats about $5.0 and the 7 class (b) seats about $4.1; the 2 seats the 3-1 skips removed are at most about $1.0 as one seat each and about $5 as full partitions, an upper bound. Per story, step `implementation`, before s322 against after s324 on one clock: 0.99 h gap-inclusive (gap 0.26 h) to 0.69 h gap-inclusive (gap 0.21 h), token-equivalent $13.6 (API $6.9, 43.2M tokens) to token-equivalent $19.7 (API $14.3, 58.5M tokens); lead 0.73 h and $6.6 (API $0.0) to lead 0.48 h and $5.4 (API $0.0), subagent 0.60 h and $6.9 to subagent 0.86 h and $14.3. The step's per-story dollars rose from before to after, driven in part by 13 escalated dev seats (s322 6) and 12 escalated reviewer seats (s322 0) on s324, so the step figure neither confirms nor refutes this mechanism. Not measured: the dollars and hours of the individual seats, and the share of the 3-1 skips' saving that the pre-reviewer (BL-1166) would have taken anyway.

Verdict: implementation did not fall.
```

**Not measured.**
- Per-seat dollars and hours. They are estimated from step means.
- Whether the 3-1 skips would have saved anything the `pre-reviewer` did not already take.
- The 2-3 and 5-2 reworks' own engine at dispatch is taken from the branch timeline, not from the lead's session.

## PART 2 of 2: BL-1166

**Plain words.** The dev now dispatches one `pre-reviewer` before gate 1. In s324 it ran on 19 of 19 stories, 24 spawns, $4.90 and 10.1 minutes in total, about $0.20 per spawn against the entry's $0.64 ceiling. Gate-1 passes per story fell from 2.50 on s322 to 1.84 on s324, and first-pass clean stories rose from 2 of 8 to 10 of 19. Most of that fall predates the mechanism: the 15 s323 stories finished before the install read 1.93 and 6 of 15, so only 0.09 passes of the fall can be set against the mechanism. Story mixes differ (8, 18 and 19 stories). The verdict is partly as intended, not attributable alone.

**Version.** `pre-reviewer` shipped in 0.1168.0 and its `disallowedTools` carrier in 0.1199.0. The first implementation dev seat of s324 started 2026-11-24 21:24Z on branch engine 0.1235.0. The first `pre-reviewer` spawn followed at 21:26Z.

**Before and after.** Gate-1 passes come from `g1passes.sh` in the scratch dir, which repeats the s323 reading's method (highest pass per story among `docs/reviews/<sprint>/<story>-code-review[-pN].md` at each sprint's close sha, shards and sprint-review files excluded). Hours, dollars and tokens come from the patched `roll.py --seats`, as in Part 1.

| | s322 (before) | s323 | s324 (after) |
|---|---|---|---|
| gate-1 passes per story | 2.50 (20 over 8) | 1.78 (32 over 18) | 1.84 (35 over 19) |
| first-pass clean | 2 of 8 (25%) | 9 of 18 | 10 of 19 (53%) |
| code-reviewer dollars on passes 2+ per story (description-parsed, a heuristic) | $1.35 | $1.02 | $1.25 ($23.84 of $92.52) |
| step `implementation` per story: gap-inclusive h, token-equivalent $ (API $), tokens | 0.99 h, $13.6 ($6.9), 43.2M | | 0.69 h, $19.7 ($14.3), 58.5M |
| lead | 0.73 h, $6.6 | | 0.48 h, $5.4 |
| subagent | 0.60 h, $6.9 | | 0.86 h, $14.3 |

- **Controls:** the counter reproduces s322 (2.50, 2 of 8) and s323 (1.78, 9 of 18), which are the figures the entry already records. An impossible sprint s999 reads 0 files.
- **Step dollars:** these rose, partly from escalated seats that are not the `pre-reviewer`'s cost.

**Verdict.** Partly as intended. The entry's own rule is that the reviewer "stays only if gate-1 passes fall". They fell against the s322 baseline, but the fall is mostly not attributable. The Owed Outcome line is the done condition, and this paragraph supplies it. The validator rejects it for lack of a value citation, so the entry stays PARTIAL unless the lead rules otherwise.

**Drafted paragraph.** Same placement as Part 1.

```
Outcome measured: s324 (graph 2026-11-20 to 2026-11-29, population: 19 stories, 35 gate-1 code-review files), the first sprint opened on an engine at or above 0.1168.0: the sprint branch read 0.1195.0 from its first commit and 0.1235.0 from 2026-11-23, so `pre-reviewer` (0.1168.0) and its `disallowedTools` carrier (0.1199.0) were installed before the first dev seat of the sprint (2026-11-24). Tools: `docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py` with `--seats` over the s324 extraction (pin 2026-11-29T22:00:00Z, all instrument corrections on, STORIES 324 = 19 and FALLBACK 324 = 321 patched in a scratch copy) for the step dollars, hours and tokens, and a gate-1 pass counter that repeats the s323 reading's method (highest pass per story among `docs/reviews/<sprint>/<story>-code-review[-pN].md` at the sprint's close sha, shards and sprint-review files excluded) over s322, s323 and s324 in one invocation. Control: the counter reproduces s322 at 20 passes over 8 stories (2.50, 2 of 8 first-pass clean) and s323 at 32 over 18 (1.78, 9 of 18), the figures this entry already records, and an impossible sprint reads 0 files. Gate-1 passes per story, before s322 and after s324: 2.50 (2 of 8 first-pass clean, 25%) to 1.84 (35 passes over 19 stories, 10 of 19 clean, 53%); s323 reads 1.78 and 9 of 18 with the `pre-reviewer` on 3 of 18 stories, and the 15 s323 stories finished before the install read 1.93 and 6 of 15, so the fall from 1.93 to 1.84 with the mechanism on every story is 0.09 passes and the fall from s322 is 0.66 passes, over different story mixes of 8, 18 and 19 stories and not attributable to the mechanism alone. Coverage: the `pre-reviewer` ran on 19 of 19 s324 stories in 24 spawns (`sonnet`/`low`; spawn ledger, `spawns.jsonl` role `pre-reviewer`), costing $4.90 and 10.1 minutes in total, $0.20 per spawn against the entry's $0.64 ceiling, $0.26 per story. Gate-1 `code-reviewer` dollars on passes 2 and later (description-parsed, a heuristic) per story: $1.35 on s322 to $1.25 on s324, $23.84 of $92.52 on s324. Per story, step `implementation`, before s322 against after s324 on one clock: 0.99 h gap-inclusive (gap 0.26 h) to 0.69 h gap-inclusive (gap 0.21 h), token-equivalent $13.6 (API $6.9, 43.2M tokens) to token-equivalent $19.7 (API $14.3, 58.5M tokens); lead 0.73 h and $6.6 (API $0.0) to lead 0.48 h and $5.4 (API $0.0), subagent 0.60 h and $6.9 to subagent 0.86 h and $14.3. The step's per-story dollars rose from before to after, driven in part by 13 escalated dev seats (s322 6) and 12 escalated reviewer seats (s322 0) on s324, which are not the pre-reviewer's cost. Not measured: the share of pass-1 blocking findings the `pre-reviewer` raised (its findings are returned to the dev and written nowhere), the agent-hours of dev rework resumes on s324, and a story-mix adjustment.

Verdict: implementation did not fall.
```

**Not measured.**
- The share of pass-1 findings the `pre-reviewer` raised.
- Dev rework-resume agent-hours on s324.
- A story-mix adjustment.
- The gate-1 pass-2+ dollar figure is heuristic (spawn descriptions parsed for the pass number).

## Validator result (both entries)

The efficiency arms judge only entries stamped `**LANDED (v`. For the test I made copies of `docs/backlog.md` in `<scratch>/vt.uK9zqt/`. Each copy has a LANDED stamp and the paragraph inserted before the entry's `verify:` line. The tree is untouched. The command, run from the worktree, was:

`bash scripts/validate-backlog-receipts.sh <copy> --root /Users/n8/git/ai-dlc-wt-273-efficiency --efficiency-only --base origin/main`

**Output names my copy.** The output line reads `CITE1-POPULATION: not evaluated -- .../vt.uK9zqt/BL-1030.good.md is outside ...`.

| Variant | BL-1030 | BL-1166 |
|---|---|---|
| draft as written | NO-VALUE-CITATION only | NO-VALUE-CITATION only |
| subagent seat word removed | SHAPE | SHAPE |
| script path removed | NO-SCRIPT | NO-SCRIPT |
| `Verdict:` line removed | NO-DIRECTION | NO-DIRECTION |
| `fell` stated beside rising figures | FELL-ROSE | FELL-ROSE |
| before, after and `to` pairs removed | NO-FIGURES | NO-FIGURES |

- Only the entry under test appears in each run's findings (`FAIL: E: 1 efficiency finding`).
- The draft passes every other arm: SHAPE, NO-SCRIPT, NO-FIGURES, NO-TOKENS, the step bound and the Verdict binding. Neither entry has an earlier `Verdict:` field, so there is no first-field conflict.
- Removing only the words `before` and `after` did not trip NO-FIGURES, because the `<num> to <num>` pair still satisfies the arm.
- A control that appended BL-512's `s323-catches.md:76` table row as a citation read VALUE-NULL. That row does not qualify as a catch for these entries.

**What remains owed for the validator.** No qualifying value line (a table row with a non-null Failure caught, Unique or Catch cell, or a `Failure caught:` line under `core/skills/ai-dlc/steps/`) exists for either mechanism. Closing either entry as LANDED needs a ruling on that, which is the lead's to make.

**Outside scope.** The same `roll.seats.txt` shows `gate[implementation]` per-story figures, which I did not use because both entries' `Step:` is `implementation`.
