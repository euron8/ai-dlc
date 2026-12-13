# Pipeline efficiency through graph sprint 326: did the s324 optimizations work, where the time goes now, and what to do next

Measured 2026-12-12 (batch 285). To update this analysis, follow
[`../plans/pipeline-efficiency-analysis.md`](../plans/pipeline-efficiency-analysis.md).
That runbook names the readers, the controls and the reconciliation that must run before any figure here is republished.

This extends [`pipeline-efficiency-s324-opportunities-b273.md`](pipeline-efficiency-s324-opportunities-b273.md) through
graph sprints 325 and 326. s325 closed on 2026-12-08 at graph `c9ea0c40a` (engine 0.1337.0); s326 closed on 2026-12-12 at
graph `afec3a889` (engine 0.1342.0). It answers three questions: which of the s324 report's ranked items are built,
whether they had their intended effect on wall clock and cost, and where the next gains are (wall clock first, dollars
second). Graph was read only and no pull was dispatched. The readers' findings are committed verbatim under
[`pipeline-efficiency-s326-opportunities-b285/findings/`](pipeline-efficiency-s326-opportunities-b285/findings/), and their
scripts under `steps/`.

## 1. Answer

1. **Neither s325 nor s326 is the sprint that measures the items together.** s325 took 21 engine pulls (0.1281.0 to
   0.1337.0) and ran a local lead; every step before sprint review ran across 3 to 22 engines. s326 was a `bug` variant
   (no planning steps) with a hosted opus and sonnet lead plus local `qwen38flash`, and one pull (0.1337.0 to 0.1342.0)
   in the middle of implementation. Any s325-against-s326 reading is also a variant reading and a lead-model reading.
2. **Hours per story without operator wait and long agent waits: s324 3.14, s325 3.20, s326 2.23.** Flat on s325, down on
   s326. API dollars per story: s324 $75, s325 $80, s326 $76 (s326 includes the hosted lead's $221).
3. **What worked:**
   - start-up: the owed-derivations check took 24.3 min of start time in s324, 0.6 in s325 and 0.1 in s326;
   - the gate-3 queue: the 44 h wait of four clean stories in s324 is gone; handoff to gate-3 end, median, 835 min to
     144 to 81;
   - the test-suite admission wall: 23 refused launches in s324, 0 in s325 and s326;
   - the update flow's merge ask is gone (1 ask in 16 pulls), and dry-runs ran in 2 of 16 pulls;
   - the retro commentary pause: 56.8 min of operator wait in s324, 0 in s325 and s326;
   - the skills list in subagent first requests: $94.8 (s324) to $50.6 (s325) to $12.2 (s326);
   - the s324 late-dispatch defect (five stories 44 to 95 h late) did not recur;
   - the 0.1341.0 sprint finish: 2.0 min and 8 calls in s326, against 10.3 min, 59 calls and a hand-built terminal
     snapshot in s325;
   - the 0.1341.0 deploy-validate verdict classes engaged: 26 `GREEN`, 9 `NOT-YET-DUE` and 3 `WAIVED-BY-RULING`.
4. **What did not:**
   - operator wait still dominates: 67.4 h of s325's 106.0 h. Asks with no marked recommendation (`UNBADGED`) hold
     19.98 h across both sprints (13.21 h in s325, 6.77 h in s326);
   - proceeding on a marked recommendation is installed and nearly unused (three decision ids in graph);
   - the standing-rulings record was never created in graph (item 2b is not built);
   - the Check 29 loop at the carry-over architecture gate repeated, with no drop in minutes;
   - the held-story validator never printed `UNBLOCKED`; the lead dispatched held stories by hand;
   - a new wave-1 lag: dev reports landed 0.4 to 0.6 h after dispatch, and the first gate started 2.6 to 4.4 h after the
     report.
5. **The largest levers left (all UPPER BOUNDS, overlapping; section 7 ranks them):** asks answerable on first read
   (the operator-wait component), the wave and gate flow, the step gates (Check 29 at its producing step), and the late
   steps.
6. **The measuring instrument moved the s324 figures.** s324 restates from 142.2 h and $1,428 to 133.8 h and $1,426 under
   the BL-1265 switches (section 9). roll.py omits advisor dollars and overprices sonnet cache reads (section 3;
   BL-1265 items 13 and 14).
7. **The operator decided four questions on 2026-12-12 (section 8a).** The action plan is folded into the open goal
   entries; every ask carries a recommendation and a premise; a reversible decision proceeds on the lead's recommendation
   after 30 minutes without an answer; subagent advisor consults are measured for one sprint before keep or cut.

## 2. Population, method and clock

- **Corpus.** `~/.claude/projects/-Users-n8-git-graph/`, read only. `EXTRACT_WIN_END=2026-12-12T20:00:00Z`. Sprint edges
  from `edges.tsv`: s324 ends 2026-11-29T22:01:02.570Z; s325 ends 2026-12-08T00:28:00.308Z (graph `c9ea0c40a`, engine
  0.1337.0); s326 ends 2026-12-12T19:46:46.494Z (graph `afec3a889`, engine 0.1342.0).
- **What s325 was.** A carry-over variant, "base-sweep-coinbase-offramp": 10 stories planned, 10 done, none added, no
  deferred ACs. The full planning sequence ran (carry-over evaluation, requirements, architecture, stories and test
  strategy). ui-direction did not run (`is_ui_epic=false`).
- **What s326 was.** A `bug` variant, "Rebalance trigger inconsistency (base + matic)": 6 stories planned at the
  bug-investigation commit `e8db97ec3`, grown to 10 during implementation (1.7 to 1.10); 9 done, 1.3 held as the
  operator's release-time action. `route-fresh-start.md:139` sets `pipeline_variant = "bug"`, so requirements,
  architecture and stories-test-strategy never run on this path.
- **Engine versions.** By merge time of `.claude/.ai-dlc-version` on the sprint branch (an engine may be live up to one
  pull session earlier). s325: carry-over evaluation on 0.1311.0; requirements on four engines (0.1311 to 0.1323);
  architecture on three (0.1323 to 0.1325); stories on three (0.1325 to 0.1330); implementation on three (0.1330 to
  0.1337); sprint review, deploy-validate and retro on 0.1337.0. s326: bug-investigation on 0.1337.0; implementation 86% on
  0.1337.0 and 14% (about 1.5 h) on 0.1342.0; sprint review, deploy-validate and retro on 0.1342.0. Gate verdict files carry
  no engine field; the join is by `generated_at`.
- **Lead model.** s325: local throughout (`deepseek41`, `qwen38flash`, `qwen4a3b`), except two short hosted-opus update
  sessions. s326: hosted opus for bug-investigation and most of implementation, then sonnet plus local `qwen38flash`
  (2,143 of 4,865 calls, 44%, ran local).
- **Clock.** Hours are in-session time on the monotone clock (BL-1174). Idle time between a handoff and the next resume is
  excluded by operator ruling and is not a finding anywhere in this report. Dollars are API-list-equivalent at `roll.py`
  prices, at the one-hour and the five-minute cache-write rates; every subagent cache write in s325 and s326 is
  five-minute tier.
- **Extraction controls (all PASS).** The all-corrections-off chain at the fixed pin 2026-11-20T04:20Z gives a `roll.txt`
  `cmp`-identical to `pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt` (rc 0) and different from
  `roll.default-clock.txt` (rc 1). At the new pin the defaults `roll.txt` differs from the all-off one (rc 1). The
  reconciler's fresh all-off chain is `cmp`-identical to the run's on six outputs, and its per-record re-aggregation
  shows 0 differences on every s319 to s326 row.
- **Graph was read only. One incident:** a reader wrote an untracked `/Users/n8/git/graph/snap.sh`. It was removed,
  graph's porcelain was restored, and the incident was reported to b4 and the operator.
- **No timing run was taken.** Every figure is read from transcripts, git history and records already on disk.
- **How the readings were taken.** Eighteen read-only readers: one per pipeline step group, cross-cutting readers for
  the lead's time, operator asks, tokens, tools and the advisor, a reconciler, a timeline reader and an inventory of what
  is built. The outcome readings owed by backlog entries were taken by ai-dlc-32 and are cited, not re-measured.
- **"Upper bound".** Every saving is an UPPER BOUND on the sprint named unless it says measured. Rows overlap unless
  they say disjoint. A count of zero findings is a floor on catches.

## 3. Sprint totals, s321 to s326

Defaults chain at the 2026-12-12T20:00Z pin; the six class rows sum to the in-session hours in every column (control:
0.0000 difference).

| | s321 | s322 | s323 | s324 | s325 | s326 |
|---|--:|--:|--:|--:|--:|--:|
| Stories | 25 | 8 | 18 | 19 | 10 | 10 |
| In-session hours | 100.1 | 65.2 | 75.4 | 133.8 | 106.0 | 43.6 |
| of which lead model generating | 13.3 | 16.8 | 22.4 | 23.8 | 14.9 | 8.0 |
| of which lead tool execution | 3.1 | 3.1 | 5.6 | 8.8 | 3.6 | 1.9 |
| of which lead idle, no agent running | 5.7 | 3.0 | 3.0 | 7.1 | 3.9 | 2.0 |
| of which lead waiting on running agents (gaps under 5 min) | 27.2 | 13.2 | 15.4 | 19.9 | 9.6 | 10.4 |
| of which operator wait | 28.0 | 11.6 | 20.2 | 65.2 | 67.4 | 15.3 |
| of which long waits on agents (gaps over 5 min) | 22.8 | 17.5 | 8.9 | 8.9 | 6.6 | 5.9 |
| Hours per story | 4.0 | 8.1 | 4.2 | 7.0 | 10.6 | 4.4 |
| Hours per story without operator and long agent waits | 1.97 | 4.51 | 2.57 | 3.14 | 3.20 | 2.23 |
| API $ (`roll.py`, tiered) | 2,134 | 879 | 1,332 | 1,426 | 799 | 756 (incl. lead $221) |
| Token-equivalent $ | 2,154 | 1,238 | 1,825 | 2,215 | 1,162 | 870 |
| Subagent $ at the one-hour / five-minute cache-write rate | 1,877.8 / 1,647.3 | 989.4 / 878.8 | 1,580.2 / 1,331.8 | 1,687.9 / 1,426.0 | 947.2 / 798.8 | 618.5 / 534.7 |
| Spawns (pipeline bucket) | 1,230 | 657 | 1,130 | 1,390 | 719 | 332 |
| Lead calls | 7,082 | 9,304 | 11,744 | 14,828 | 8,997 | 4,865 |
| Lead compactions (pipeline sessions) | 56 | 71 | 135 | 89 | 52 | 40 |

The row without waits is (elapsed − operator wait − long agent wait) / stories. The s324 report's row used another formula
(section 9).

Corrections beside the table:

- **The typed-resume handoff span.** In s325 one pause span of 6.98 h (418.6 min, two contiguous pieces) ends in a typed
  `/ai-dlc resume` before any operator reply. Excluded as handoff idle (section 8b), s325 reads about 99.0 h with 60.4 h
  of operator wait. The other three resume-adjacent gaps (37.9, 7.6 and 15.6 min) end in a real operator reply and stay.
  The exclusion is derived, not extractor output.
- **Advisor dollars are missing from `roll.txt`.** Subagents and the hosted lead run the server-side `advisor` tool; its
  tokens sit in `usage.iterations[type=advisor_message]`, which the top-level usage excludes. Measured on claude-opus-5-5
  and deduplicated by message id (`steps/advisor-dollars/advisor_dollars.out`, script beside it):

  | Sprint | Subagents | Lead |
  |---|--:|--:|
  | s324 | $469.6 | $6.3 |
  | s325 | $275.7 (est. ≈$386 counting calls that lack a usage record) | $1.7 |
  | s326 | $157.1 (est. ≈$191) | $89.9 |

  These figures are CONFIRMED by the READINGS session (ai-dlc-32), not double-counted: advisor iterations carry 0 cache
  tokens, and their input and output (49.4M in, 3.90M out on s325's subagents) are absent from the top-level usage, whose
  input on the same advisor-carrying records is 2,141 tokens (`steps/advisor-dollars/advisor_dollars.out`); `extract.py:537-539` (`docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py`) sums the
  iterations' cache writes only.

- **Sonnet cache reads are overpriced in `roll.py`.** It charges sonnet-5-5 cache reads at 0.2 per million tokens; the list
  price is $0.10 per million (opus-5-5 at 0.2 is correct). Overstatement: s324 subagents ≈$136; s325 ≈$67; s326 ≈$48 plus
  the lead ≈$24 (`steps/advisor-dollars/advisor_dollars.out`: $136.1, $66.6, $48.2 and $23.6).
- Both `roll.py` defects are BL-1265 items 13 and 14, filed by the READINGS session (ai-dlc-32) at `48393c636`. Neither is
  corrected in the table.

### Per step, s325 and s326, reconciled

Each row is one pipeline step with its gate; implementation is split into its build and its gates.

**s325**

| Step (with its gate) | Elapsed h | Lead own (model + tool) h | Idle h | Waiting on agents under 5 min h | Operator wait h | Long agent wait h | Spawns | Subagent $ (1 h / 5 min) | Lead calls | Compactions |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| carry-over-evaluation | 3.2 | 1.3 | 0.2 | 0.7 | 0.3 | 0.8 | 90 | 99.7 / 84.3 | 392 | 2 |
| requirements | 6.9 | 2.3 | 0.3 | 0.9 | 2.5 | 0.9 | 115 | 145.4 / 123.0 | 1,136 | 9 |
| architecture | 14.7 | 3.5 | 0.9 | 1.5 | 8.5 | 0.3 | 144 | 189.8 / 159.3 | 2,383 | 10 |
| stories-test-strategy | 7.2 | 2.9 | 0.2 | 1.2 | 2.0 | 0.8 | 142 | 162.3 / 136.5 | 1,255 | 11 |
| implementation build | 4.9 | 1.7 | 0.1 | 1.1 | 1.7 | 0.3 | 44 | 147.5 / 124.2 | 717 | 3 |
| implementation gates | 14.7 | 2.2 | 0.3 | 2.2 | 9.7 | 0.4 | 54 | 48.4 / 41.4 | 981 | 5 |
| sprint-review | 1.8 | 0.5 | 0.4 | 0.5 | 0.0 | 0.4 | 83 | 90.5 / 76.2 | 264 | 2 |
| deploy-validate | 34.3 | 1.0 | 0.5 | 1.0 | 30.9 | 0.9 | 22 | 35.2 / 30.1 | 619 | 3 |
| retro | 2.0 | 0.9 | 0.4 | 0.3 | 0.0 | 0.4 | 8 | 13.8 / 12.3 | 443 | 2 |
| route/handoff/pre-step | 16.3 | 2.2 | 0.7 | 0.3 | 11.8 | 1.3 | 17 | 14.5 / 11.5 | 807 | 5 |
| TOTAL | 106.0 | 18.5 | 3.9 | 9.6 | 67.4 | 6.6 | 719 | 947.2 / 798.8 | 8,997 | 52 |

**s326**

| Step (with its gate) | Elapsed h | Lead own (model + tool) h | Idle h | Waiting on agents under 5 min h | Operator wait h | Long agent wait h | Spawns | Subagent $ (1 h / 5 min) | Lead calls | Compactions |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| bug-investigation (in "other steps") | 5.5 | 0.8 | 0.1 | 1.4 | 1.9 | 1.2 | 50 | 89.5 / 79.7 | 488 | 2 |
| implementation build | 10.4 | 1.1 | 0.1 | 2.4 | 5.9 | 0.9 | 36 | 122.3 / 106.4 | 626 | 6 |
| implementation gates | 11.9 | 2.0 | 0.1 | 4.9 | 4.1 | 0.7 | 119 | 248.2 / 212.8 | 1,291 | 7 |
| sprint-review | 8.8 | 3.0 | 0.9 | 1.1 | 2.1 | 1.7 | 108 | 113.1 / 95.7 | 1,343 | 15 |
| deploy-validate | 4.0 | 1.4 | 0.2 | 0.5 | 0.7 | 1.1 | 13 | 36.4 / 32.5 | 585 | 6 |
| retro | 2.0 | 1.0 | 0.4 | 0.1 | 0.2 | 0.3 | 6 | 9.0 / 7.7 | 381 | 3 |
| route/handoff/pre-step | 1.0 | 0.5 | 0.2 | 0.0 | 0.4 | 0.0 | 0 | 0.0 / 0.0 | 151 | 1 |
| TOTAL | 43.6 | 9.9 | 2.0 | 10.4 | 15.3 | 5.9 | 332 | 618.5 / 534.7 | 4,865 | 40 |

Source: `steps/reconcile/` (`tables2.py` over `tables_lib.py`, output `tables2.out`). Known mislabels inside these rows,
none corrected in the tables: s325's deploy-validate row holds the 6.98 h typed-resume span; s325's route/handoff/pre-step
row holds 17 spawns ($14.5) of stories work and the stories pass-2 lead time (0.51 h); s326's bug-investigation label runs
until about 06:25Z and holds 21 implementation-gate spawns ($16.3). s325 and s326 have one declared step boundary each
(47 and 18 inferred), so their per-step splits rest on counted reads.

## 4. Did each s324 optimization work?

"Built" is read from the backlog entries' PARTIAL lines and the tree at `origin/main` `2b7522bff`. Every efficiency release
from 0.1286.0 to 0.1328.0 first reached graph during s325, the first of them 9 h 36 min after s325 started; none first
reached graph during s326. Of the 61 releases from 0.1282.0 to 0.1342.0, 24 are pipeline-efficiency changes, 30 consumer
correctness fixes and 7 internal to ai-dlc. Full table: `findings/Inventory-of-built-optimizations--*.md`.

| Item (s324 section 8) | Built | Engaged in s325 / s326 | Effect measured | Source |
|---|---|---|---|---|
| 1a, 1c held stories printed UNBLOCKED; status views synced | 0.1293.0 | No: `UNBLOCKED` printed 0 times (control `AGED-HOLD` 5 and 7) | The late dispatch did not recur (14 min, about 0 min, 23 min), by the lead's own judgment | implementation-build |
| 1b ordering edges apart from content edges | 0.1303.0 | `list-edges` 0 calls in s325, 4 in s326 | Not separable | implementation-build |
| 2a recommendation required on every ask | 0.1295.0 | Yes: the hook denied 6 of 79 calls | No-recommendation asks 30 and 2,337 min (s324) to 18 and 774 min (s325) and 12 and 103 min (s326) (option-label reading: asks with no option labelled Recommended; section 6.2's class D, 19 and 12 asks and 13.21 and 6.77 h, is the hand classification of answered asks); 71 of 119 questions still `UNBADGED` | operator-asks |
| 2b standing ruling proposed when an ask repeats | Not built | The record was never created (0 commits; control 285) | 5 repeat asks, 3.32 h across both sprints | operator-asks |
| 2c proceed on the recommendation | 0.1295.0 (prose) | Nearly unused: DP-325-1, DP-325-17, DP-326-1 | DP-eligible asks 8.95 h (s325), 0.43 h (s326) | operator-asks |
| 2d a refusal stops only its own lane | 0.1295.0 (prose) | Not measured | Not measured | inventory |
| 3a dispatch-guard parse fix | 0.1296.0 | Yes | 0 refusals of that class, against 18 QA refusals in s324 | implementation-gates |
| 3b checks 5 and 22 by script; Check 19 dropped | 0.1296.0 | Yes | Check 22 waived rows 20 to 0 and 0; worklist 13 rows to 11 | implementation-gates |
| 3c gate 3 started by program | 0.1304.0 | Yes: hand-minted gate 3 5 to 0 and 0 | Last review to first gate-3 seat, median 63 to 8 to 3 min; handoff to gate-3 end, median 835 to 144 to 81 min | implementation-gates |
| 4a judgment checks only to the adjudicator | Not built | `gates/planning.arms` still sends 10 judgment checks | — | inventory |
| 4b re-adjudicate only what failed | 0.1302.0, opt-in (graph added `gate-read-roots.json`) | No: 0 checks carried in 3 of 3 committed architecture verdicts | Every repair edits the gate's own roots, so the hash always moves | architecture |
| 4c extension rows recorded by the program | Not separately recorded | Graph's extension checks have 0 `GATE_ARM` lines | s326 delegated the rows to analyst seats: $24.4 | implementation-gates |
| 4d reading of the consults after gate-hook denials | Reading filed; no hook change | — | — | inventory |
| 4e Check 29 lint and per-bullet rubric | 0.1299.0 | Yes: the lint ran and passed | Not a drop: 3 FAILs in 4 passes (s324 5); 399.3 min wall, 277.0 without gaps, 181.8 also without update session `90d123aa`, against 155.6 in s324 | architecture; ai-dlc-32 |
| 4f locked-anchor empty pass | 0.1287.0 | Not read | Not read | inventory |
| 5a `retro-open.sh` guards | 0.1294.0 | Yes | The false HARD_BLOCK did not recur in either sprint | retro |
| 5b escalation check reports all at once | 0.1294.0 | Yes | Arms attempts 7 (s324) to 2 and 4 (s326 including the out-of-memory runs) | retro |
| 5c late steps beside production decisions | 0.1300.0, partly by design | Yes | Retro commentary pause 56.8 min to 0 and 0; retro wall without operator time 113.3 to 117.6 to 110.0 min | retro |
| 5d deploy read-only checks in one block | Not built | — | — | inventory |
| 5e decision shape check | Not built | — | — | inventory |
| 5f consumer extension's required steps at entry | Not built | Graph's 32 KB deploy extension opened 0 times in both sprints | — | deploy-validate |
| 6a snapshot trimmed at write | 0.1289.0 | Yes | Budget refusals 44 to 120 to 8 (fuzzy count); the snapshot share of lead-active hours did not fall (7.2%, 9.7%, 8.4%) | route-handoff-session |
| 6b handoff script | 0.1311.0, partly | Yes, in every handoff | Handoff windows 144.1 to 142.1 to 42.8 min; a handoff still takes 12 to 63 calls | route-handoff-session |
| 6c one look-up command | 0.1301.0 | Graph effect not read | — | inventory |
| 6d the slow start-up script | 0.1289.0 | Yes | Start minutes in `check-owed-derivations.sh` 24.3 to 0.6 to 0.1 | route-handoff-session |
| 6e forced continuations; background Bash join | 0.1301.0, 0.1311.0, 0.1325.0 | Graph effect not read | — | inventory |
| 7a no merge ask | 0.1292.0 | Yes | Asks in pulls 19 (s324) to 1 in 16 pulls | update |
| 7b decisions recorded by the driver | 0.1305.0 | Partly | The model still wrote 46 `pull-decisions.tsv` appends (50 in 25 pulls in s324) | update |
| 7c no dry-run | 0.1292.0 | Yes | Dry-runs 12 of 25 pulls (s324 pulls that ran apply) to 2 of 16 | update |
| 7d one apply | 0.1305.0 | Partly | Still 2.6 apply calls a pull; 5 of 10 single-version pulls ran apply two or more times | update |
| 7e skill file split | 0.1310.0, partial | Yes | `SKILL.md` 144,068 B to 132,144 B | update |
| 8a party briefs by the generator, and a guard | 0.1311.0, 0.1314.0, 0.1321.0, 0.1337.0 | Untested: 44 stories seats ran once | No discarded party round in s325 | stories-test-strategy |
| 8b stable strategy ids | 0.1290.0 | Yes | One strategy pass in s325, against five in s324 (not attributed to one release) | stories-test-strategy |
| 8c reading of the 25%-rewrite rule | Closed on a reading (0.1298.0) | — | — | inventory |
| 8d repair record for a MAJOR left on a MET pass | 0.1290.0 | Yes | The carry-over final pass passed Check 24 first time | carry-over-evaluation |
| 8e option reach in the decision form | 0.1290.0 | Not measured | Not measured | inventory |
| 8f round dispatchers removed | 0.1311.0 | Partly | Carry-over 0 dispatchers (s324 7 at $5.6); stories still used 3 (about $3.8 flat) | carry-over-evaluation; stories-test-strategy |
| 9a skills list off | 0.1288.0, 3 of 9 roles | Yes | Skills list $94.8 to $50.6 to $12.2 | tokens |
| 9b embedded role contract | 0.1298.0, partly | Yes | Own-role-file reads $49.3 to $7.4 to $0.1; the embedded contract is still $63.0 and $27.8 | tokens |
| 9c step files back to their judgments | Not built; they grew | — | `deploy-validate.md` 51,690 to 64,840 B (the distribution at 0.1282.0 `7a5dcf91a` and 0.1342.0 `224f7afcd`); `implementation.md` 56,858 to 61,049 B; `carry-over-evaluation.md` 22,309 to 23,730 B | inventory |
| 9d the vacuous capacity check | 0.1288.0 moved the probe into the dispatch script; removal not verified | `implementation.md:130` still inert on graph | 0 | inventory; implementation-build |
| 10 the measuring instrument | BL-1265 switches (7 added in `5eb863830`) | Yes | s324 restated (section 9) | reconcile |
| Validators as the producing step's last action | Not built | — | — | inventory |
| Dev's handoff check as an enforced last action | Not built (prose at `dev.md:288-309`) | — | — | inventory |
| `bug-investigation.md:122` fixed adversarial path | Not fixed | Yes, it bit | The s326 run overwrote the s322 files | update |

**Outcome readings owed by backlog entries.** ai-dlc-32 (batch 285, READINGS) read s325 and s326 for BL-508, 538, 716,
809, 812, 819, 839, 972, 1175, 1186, 1187, 1189, 1190, 1265, 1276 and 1293. Its verdicts, cited from `docs/backlog.md` at
`48393c636` (the citable source, with its pins) and not re-measured: CLOSE for BL-1293, BL-839, BL-1175 and BL-1270;
PARTIAL for BL-508, 538, 716, 809, 812, 819 (its items 8, 3 and 4e recorded closed inside the entry), 972, 1186, 1187,
1189, 1190, 1265, 1274 and 1276. Figures:

| Entry | s325 | s326 | Reading |
|---|---|---|---|
| BL-538 | idle wakes 28% (152/538); $116.2 token-equivalent a story; 10.60 h a story (about 9.9 with the typed-resume span excluded) | 55% (230/417) | PARTIAL: no `Failure caught:` line names a catch of its mechanism |
| BL-972 | ADJ-DISPATCH 3/43 = 7.0% | 1/36 | PARTIAL |
| BL-508 | 2.57 h a story, $64.4 (against s323 2.03 h, $55.6) | | PARTIAL |
| BL-1187 | $186.9 of $801.8 (23.3%) | $82.5 (15.4%) | PARTIAL |
| BL-809 | passes a story 0.40 | 1.44 | PARTIAL |
| BL-1293 | | | CLOSE |
| BL-819 / 4e | Check 29: 3 FAILs (s324: 5); 399.3 min wall, 277.0 without gaps, 181.8 also without update session `90d123aa`, against 155.6 in s324 | | not a drop; entry PARTIAL, items 8, 3 and 4e closed by recording |

The pass-3 verdict `planning-20261203T033001Z.verdict.json` IS committed at graph `c9ea0c40a`; the architecture reader's
"verdict not committed" is corrected (section 9).

## 5. The pipeline, step by step

Steps are taken in the order a sprint runs them. Each section gives the engine the step ran on, its cost, what the built
changes did, the defects found, the opportunities (UPPER BOUNDS) and the reader whose full text it summarizes. Item
numbers such as "rank 3" refer to the action plan of section 7.

### 5.1 Route and session start

Step files: `route.md`, `route-fresh-start.md`

- **Ran on:** every s325 engine (13 pipeline sessions: 11 resumes, 2 fresh starts) and 0.1337.0 in s326 (3 sessions).
  `route.md` is 16,892 B and 161 lines; `route-fresh-start.md` is 37,387 B and 624 lines and a resume never loads it.
- **Cost:** lead minutes at starts, operator ask removed, 54 (s324), 29.7 (s325), 7.2 (s326). Median minutes from resume to
  the first productive call 5.3, 3.2 and 2.7 (s326 n=2). Calls to that point did not fall: about 32, 31 and 22.
- **What worked:** 0.1289.0 runs `check-owed-derivations.sh --summary` in the background: 24.3 min of start time to 0.6
  and 0.1.
- **What did not:** `route.md:155` still orders reading `owed-derivations.last` through its last line at every resume
  (50,537 B, 84 INFO lines, 0 OPEN): 15 reads and 231 KB in s325, 8 and 133 KB in s326. Nothing consumes it. The two
  pause-flag Bash calls at `SKILL.md:440-442` cost 5.1, 6.1 and 0.8 min a sprint.
- **Compaction recovery:** 89, 53 and 39 compactions (the route reader's count of recoveries; `roll.txt` reads 89, 52 and 40); median recovery window 54, 55 and 36 s; 1.41, 0.80 and 0.50 h in
  total. The reads per recovery did not shrink (about 104 KB in the first 30 calls in all three sprints).
- **Opportunities:** stop reading the INFO rows at resume (≤0.1 h; about $2 token-equivalent; rank 7); one call for the
  pause flag (≤0.1 h).
- Reader: `findings/Route-handoff-session-reader--*.md`.

### 5.2 Carry-over evaluation

Step files: `carry-over-evaluation.md`

- **Ran on:** 0.1311.0 for the whole step in s325. s326 ran none (a `bug` variant). Graph's installed
  `carry-over-evaluation.md` is `cmp`-identical to core at 0.1342.0; it is 357 lines and 23,730 B, up from 22,309 B.
- **Cost (s325):** evaluation 2.57 h and gate 0.66 h, 3.23 h together, against 6.07 h (s324) and 8.40 h (s323). $99.8 at
  the one-hour rate ($84.3 at five minutes) for 10 items, about $10 an item against $19.2 (s324) and $15.1 (s323). Lead
  calls 392 against 1,112.
- **What worked:** the s324 Check 33 HARD_BLOCK did not recur (0 HARD_BLOCK entries; gate 0.66 h against 3.14 h). A final
  pass stamping `EXIT_CONDITION_MET` over open MAJORs passed Check 24 first time (`carry-over-evaluation.md:242-244`). No
  round dispatchers ran (s324: 7 at $5.6).
- **What did not:** the elicitation round ran on a document that had not yet folded in 5 operator answers. At least 15 of
  its 33 findings were stale decisions, including 1 of 3 CRITICAL; so were all 4 pass-2 MAJOR and 2 of 3 pass-3 MAJOR.
  `carry-over-evaluation.md:221-225` orders sections 4 to 6 before elicitation but never says to fold the answers in.
  Four operator-owned questions recorded at 04:40 were asked at gate start (05:05), costing 16.6 min.
- **Caught:** party 150 findings (77 MAJOR; 49 of 77 unique on a floor method); the ops live read ($2.0) found a live
  production defect (matic `pending_unconfirmed` row 25675, about 24.5 h old); elicitation 3 CRITICAL and 30 MAJOR; pass 1
  32 MAJOR; pass 2 4 MAJOR; pass 3 3 MAJOR. The dev seat raised 8 of 11 MAJOR unique at $2.4; the s324 "cut candidate"
  does not hold.
- **Opportunities:** fold the operator's answers before elicitation (≤19.4 min, $5.7 plus up to about $3.8 of
  elicitation repair; rank 6); ask operator-owned questions when recorded (≤16.6 min, $0; rank 6); split the serial lane by
  finding group (≤about 18 min, not tested).
- **s326's scope selection** (route-fresh-start, bug-investigation and its gate): 5.66 h elapsed, 29 spawns and $73.3 before
  implementation, against s325's planning chain of 514 spawns and $614. This is a variant difference, not an optimization.
- Reader: `findings/Carry-over-evaluation-reader--*.md`.

### 5.3 Requirements

Step files: `requirements.md`, `research-requirements.md`, `discovery.md`

- **Ran on:** 0.1311.0 to 0.1323.0, in full carry-over form, in s325 only. `research-requirements.md` and `discovery.md`
  were read 0 times (against 43 reads of `requirements.md` in the same window); neither ran in s324, s325 or s326.
  `requirements.md` is 37,718 B at 0.1342.0, 26% larger than at s323.
- **Cost (s325):** 6.90 h elapsed: 2.52 h operator wait, 3.48 h lead active, 0.91 h agent wait. Without operator wait
  4.39 h, worse than s324's 3.66 h. 115 spawns; $145.4 at the one-hour rate ($123.0 at five minutes). Adversary rounds are
  51% of the dollars. Serial tails about 75 min, against about 95 (s324) and 226 (s323).
- **What did not:** repair-introduced defects recurred (the s324 section 7.5 pattern). At least 3 of pass 2's 7 MAJORs and
  1 of pass 3's 4 sit on repair-written text or a SPEC-only landing; the CAP-6 forced-lane defect was found in three
  passes. Remediators repair the SPEC through its render path and nothing tells them to carry the change to the PRD twin.
  Eleven elicitation headings flag decisions "still open" after the operator answered (nine MAJOR). Step line 387 names
  two party seats; the lead ran four (the extra pm and tea seats cost $10.9). A status ask ("Proceed?") cost 0.43 h.
- **Caught:** elicitation 1 CRITICAL, 23 MAJOR; pass 1 18 MAJOR; pass 2 7 MAJOR; pass 3 4 MAJOR (`EXIT_CONDITION_MET`).
  Three catches changed a shipped artifact, among them a forced-lane clause missing from FR-S325-9 and an alarm literal at
  `execution.py:212` that would page on a read that never happened.
- **Opportunities:** the stale-open join in `requirements-bookkeeping.sh --precheck` (UPPER BOUND the 35-min party serial
  tail and $9.3); a twin-sync check (pass 3's $19.6 and 17 min is the ceiling); the seat list bound in the step (rank 6);
  no status asks (rank 1). All on rank 3 except where noted.
- Reader: `findings/Requirements-step-reader--*.md`.

### 5.4 Architecture and ui-direction

Step files: `architecture.md`, `ui-direction.md`

- **Ran on:** 0.1323.0 to 0.1325.0 in s325. `architecture.md` is unchanged since 0.1281 (22,268 B, 355 lines).
  `ui-direction.md` (3,749 B) did not run: the stories step set `is_ui_epic=false`. s326 ran no planning.
- **Cost (s325):** architecture plus gate 14.69 h elapsed, of which 8.46 h operator wait; 6.23 h in-session without it
  (6.36 h in s324, 5.31 h in s323). $189.9 at the one-hour rate ($159.3 at five minutes), against $223.5 / $189.3.
- **What engaged:** `gate-run.sh arms` every pass; `architecture-close.sh` 11 s; `architecture-prenonce.sh` 3 runs, all
  PASS; the s323 format FAILs did not recur; the Check 29a script row ran and passed.
- **What did not:** Check 29 graded the requirements `SPEC.md` and failed 3 of 4 passes (s324: 5 of 6); about 180 min
  in-session from first nonce to PASS. The 10-check worklist was re-dispatched in full on every pass: the 0.1302.0
  carry-forward engaged on 0 checks, because every repair edits the gate's own roots. Rule 8 capped the cycle at pass 3
  again and the ask took 457 min; the marked recommendation was taken, and Rule 11 puts both that ask and the stall ask
  outside the decision-pending route. 432 `ListAgents` polls in one gate window (a local-lead behaviour; 5 in s324 and 1 in
  s326 over whole sprints). Eight compactions in the gate (1 in s324).
- **The cycle cost the same on a 79% smaller spine** (32.8 KB against 155 KB). The sprint's own chain changed 100 of
  2,078 lines of `docs/architecture.md`; the party, elicitation and adversarial shards partition the whole file.
- **Caught:** adversarial p1 1 CRITICAL and 15 MAJOR; p2 1 CRITICAL (the repair's own gas-budget carve-out) and 8 MAJOR;
  p3 7 MAJOR (CAPPED); p4 5 MAJOR, repaired. Every gate FAIL was on SPEC bullets, none on the architecture.
- **Opportunities:** J1, grade the SPEC at requirements (UPPER BOUND about 2.3 h a carry-over sprint and $16.6 at the
  one-hour rate; rank 3); scope the cycle to the spans a sprint changes (≤$80 a sprint at the one-hour rate, near 0 h; it
  would lose one p3 finding in old content; rank 3). ui-direction: no verdict at zero cost; the `is_ui_epic` branch already
  makes its dispatch conditional.
- Reader: `findings/Architecture-and-ui-direction-reader--*.md`.

### 5.5 Stories and test strategy

Step files: `stories-test-strategy.md`

- **Ran on:** 0.1325.0 to 0.1330.0 in s325. s326 ran none (0 segments and 0 spawns; control: 5 s325 segments).
  `stories-test-strategy.md` is 58,788 B and 885 lines, byte-identical in graph.
- **Cost (s325), the step without its gate:** 4.5 h elapsed, 3.6 h active, $130 in the label ($142 tiered with the 17 pass-2 spawns filed under
  `route-fresh-start`). Operator wait 0.17 h against 10.22 h. Per story $13.0 (about $14.2 corrected) against $20.4 (s324)
  and $15.2 (s323); elapsed per story without operator wait 26.0 min against 28.4 and 25.6. The fall is fewer stories plus
  the absence of s324's excess events, not a measured effect of one release.
- **What worked:** no discarded party round; 2 stories passes against 5; 1 strategy pass against 5; no late story.
- **Defects:** the step label hides stories pass 2 (D1); merge stamped `EXIT_CONDITION_MET` over 2 MAJOR while
  `validate-adversarial-convergence.sh` returned J3 OPEN, so a repair round ran (D2, ≤0.3 h, $1.0); a hand-named `-fanin-`
  record that J3 does not read (D3, ≤0.25 h, $0.3).
- **Caught:** elicitation 3 CRITICAL, 24 MAJOR; stories p1 1 CRITICAL, 6 MAJOR; p2 2 MAJOR (one repair-introduced);
  strategy p1 3 MINOR. KEEP every round; strategy p1 is kept on s324's ordering CRITICAL.
- **Opportunities:** lead gaps between rounds (93 min across three windows, at most about 1.5 h; what fills them is not
  read); round dispatchers ($3.2 tiered, 0 h).
- Reader: `findings/Stories-and-test-strategy-reader--*.md`.

### 5.6 Implementation build

Step files: `implementation.md`, `_dispatch-protocol.md`

- **Ran on:** 0.1330.0 to 0.1337.0 (s325); 0.1337.0 then 0.1342.0 (s326). `implementation.md` is 61,049 B and 791 lines
  (56,858 B in s324); `_dispatch-protocol.md` is 24,084 B.
- **Late dispatch did not recur.** s325's held stories started 14.1 min (1.2) and about 0 min (1.3) after their unblock
  condition; s326's held story 1.5 started 22.9 min after its external condition. The lead dispatched each with
  `dispatch-story.sh` on its own judgment: `validate-held-stories.sh` printed `UNBLOCKED` 0 times in s324, s325 and s326
  (control `AGED-HOLD`: 5 and 7).
- **Calendar span, first dispatch to last merge:** 98.6 h (s324), 36.7 h (s325), 18.6 h (s326).
- **New wave-1 lag (DEFECT).** In s325 dev reports landed 0.4 to 0.6 h after dispatch and the first gate-1 or gate-2 seat
  started 2.6 to 4.4 h later (3.3 2.7 h, 1.1 2.6 h, 2.2 3.4 h, 2.3 3.5 h, 3.2 3.8 h, 2.1 4.4 h). The lead was doing ops
  forensics, three asks and three compactions. Off the critical path in s325, because every merge waited on story 3.3.
- **Critical path.** s325 sat on story 3.3: its gate 1 was blocked by an engine defect (fixed in 0.1331.0 as BL-1300),
  then on an operator ruling to WAIT, and the session sat idle 7.3 h. s326 sat on the mid-sprint chain 1.7 to 1.10, each
  authored after a live ops read.
- **Cost a story, build, gates and ops, at the one-hour rate:** $27.6 (s324), $19.6 (s325), $46.0 (s326; 1.7 to 1.10 carry
  authoring and live-ops seats).
- **Admission wall:** 23 refused launches in s324 (control, reproduced), 0 in s325 and 0 in s326.
- **Dev standby:** s325 dev seats idled 2,018 of 2,252 min; resume re-writes cost $27.4 at the one-hour rate ($17.1 at five
  minutes), an UPPER BOUND on the avoidable part (rank 8). Errored `Agent` calls 193, 69, 52 (missing `Deliverable:`
  line 85, 43, 40).
- **Opportunities:** start the gate from the dev's final handoff check (about 3.6 h faster wave-1 gates; not a calendar
  saving unless merges are per story; rank 2); make `UNBLOCKED` print (rank 2).
- Reader: `findings/Implementation-build-reader--*.md`.

### 5.7 Implementation gates

Step files: `implementation.md`

- **Ran on:** s325 gates on 0.1330.0 to 0.1337.0; s326 gates entirely on 0.1337.0. The gate machine is section 6 of
  `implementation.md` (`:266` to `:773`).
- **Cost:** lead calls in the label 5,097 (s324), 981 (s325), 1,291 (s326); active minutes per gated story 64.5, 27.9 and
  46.8. Gate dollars per gated story at the one-hour rate $11.35, $6.88, $10.33. Hosted lead dollars in the s326 label:
  $88.36 opus plus $20.22 sonnet.
- **What worked:** the s324 gate-3 queue is gone. Last review to first gate-3 seat, median, 63 to 8 to 3 min; handoff to
  gate-3 end, median, 835 to 144 to 81 min. `gate-run.sh close` ran 87, 62 and 46 times and `gate-checkpoint.sh close` 0
  times. Check 22 waived rows 20 to 0. Dispatch-guard QA refusals of the s324 class 18 to 0.
- **What did not:**
  - Graph's extension checks carry 0 `GATE_ARM` lines, so every one is a lead row. The s326 lead delegated them to 9
    analyst seats: $24.4, 115 agent-minutes, each 7 to 21 min on a serial chain (rank 2).
  - The gate-3 serial rule (`implementation.md:523-525`): nine s325 gate-3 passes took 109 min for 5-min seats (≤1.5 h;
    rank 2).
  - Held story 1.3 (s326) had no review or QA file and failed sprint-review and retro Check 1 (rank 4).
  - 20 s326 gate briefs lacked a `Deliverable:` line.
- **Caught:** gate-3 FAIL rows 10 plus 20 FAIL_WAIVED (s324), 2 (s325), 2 (s326). s326 1-8 Check 3 (the rework edited text
  inside the LOCKED_REQUIREMENTS block) is the instance that keeps Check 3 as judgment. Gate 1 caught shipped-code defects
  twice in each new sprint, against once in 19 stories in s324.
- Reader: `findings/Implementation-gates-reader--*.md`.

### 5.8 Gate validation as a procedure

Step files: `gate-validation.md`, `_gate-procedures.md`

- **Size:** `gate-validation.md` 260,108 B (249,710 B at 0.1281.0); `_gate-procedures.md` 168,165 B (156,079 B). The four
  gate and implementation files total 513,406 B, up 5.9%.
- **Step-closing gates:** lead-active minutes architecture / carry-over / stories / retro / sprint-review /
  bug-investigation: 41 / 61 / 46 / 22 / 46 / – (s324), 140 / 23 / 42 / 15 / – / – (s325), – / – / – / 32 / 81 / 37 (s326).
  Non-implementation nonce-to-verdict minutes 179, 110 and 29. Check 29 failed planning gates 5 times in s324 and 3 in
  s325, plus Check 3 once in s325.
- **Not built:** the planning worklist still sends 10 judgment checks (item 4a). Validators still run as the gate, not as
  the producing step's last action.
- **Advisor-gate hook:** a loose search finds 32, 25 and 9 denials on gate commands (a ceiling).
- **s326 sprint-review sharding:** 8 adjudicator seats a nonce at $0.2 to $0.5 against about $1.4 for one seat (≤$1.9 for
  both nonces).
- **The share of lead calls in gate-validation labels:** 29%, 32%, 21% and 41% (s323 to s326; s326 is high because it had no
  planning steps).
- Readers: `findings/Implementation-gates-reader--*.md`, `findings/Architecture-and-ui-direction-reader--*.md`.

### 5.9 Sprint review

Step files: `sprint-review.md`

- **Ran on:** 0.1337.0 (s325) and 0.1342.0 (s326). `sprint-review.md` is 221 lines and 12,988 B, byte-identical in graph
  and unchanged since s324.
- **Cost:** s326 step plus gate 8.8 h elapsed and 5.0 h lead-active, against s325's 1.8 h and 1.4 h (s325's gate closed
  inside the step window). Both dispatched 55 party seats; subagent dollars $107 plus $6 (s326) against $90 (s325) at the
  one-hour rate, so the rise is lead wall clock and lead tokens.
- **What went wrong in s326:** 145 of about 310 step minutes (111 of 205 lead-active) went to an integration-suite loop.
  The implementation-phase `sprint-integration-check.sh` PASS was vacuous (`suite_exit 0`, `pass_lines 0`; `ci-local` never
  ran); eight stale checks then surfaced one at a time as one opaque `SUITE-FAIL 1` (the empty failed-suite summary is
  fixed in 0.1343.0, BL-1332: it now carries an `unmatched:` line and keeps the full log). Of the gate's 217 min, 136 were two
  operator asks; ask 1 (a 92-min wait) re-asked the operator's own 04:53 ruling to exit with 1.3 held. A lead `git commit`
  (pre-commit stash) rolled back a running remediator's edits (about 38 min to re-apply).
- **What worked:** `check-sprint-review-verdicts.sh` ran (0 runs in s324); 0 errored seats; Step 0 freshness caught a
  stale tree.
- **Caught:** adversary p1 a MAJOR in both sprints; party 158 findings (53 MAJOR), about 13 changing shipped code;
  adversary p2 a MAJOR in s326 not introduced by a repair. s325 p3 found 1 MINOR ($1.72, measured).
- **Unused text:** the pre-staging rule at `sprint-review.md:27-38` was used 0 times in three sprints and graph's
  `sprint-review-domain.md` extension was loaded 0, 0 and 0 times. Cut both (section 8b).
- **Opportunities (rank 4):** refuse `RESULT PASS` when `--suite` is given and `pass_lines` is 0 (≤2.4 h wall; $17.5 lead
  token-equivalent plus about $3.2 of spawns); no lead commits during a repair wave (about 0.6 h); held stories out of the Check 1
  and 4 population (the 92-min re-ask); shard the serial fan-in remediator (≤about 25 min).
- Reader: `findings/Sprint-review-reader--*.md`.

### 5.10 Deploy-validate

Step files: `deploy-validate.md`

- **Ran on:** 0.1337.0 (s325) and 0.1342.0 (s326). graph's installed `deploy-validate.md` grew from 51,710 B (s324, graph `7e25809cb`) to
  58,327 B (s325, `0e05f6a00`) to 64,860 B (s326, `afec3a889`); the 4b section from 3.9 to 9.5 KB. Graph's 32 KB domain extension was opened 0 times in both lead
  windows.
- **Cost:** s325 34.3 h on `roll.txt`, of which 7.0 h is the typed-resume span; of the 27.3 h left, 23.7 h (87%) is seven
  ask waits and about 3.3 h is the lead and seats. s326 4.0 h, with 40.8 min of operator wait. Seat spend $35.2 (s325) and
  $36.4 (s326) against $35.4 (s324).
- **What worked:** the 0.1341.0 verdict classes engaged in s326 (38 `discharge:` rows: 26 `GREEN`, 9 `NOT-YET-DUE`, 3
  `WAIVED-BY-RULING`); s325 had recorded two ruling-cleared rows as `GREEN`, the case the release stops. No script read the
  new tokens in s325 or s326; the advisor's consult caught two waiver entries that did not name their AC. Fixed in
  0.1343.0 (BL-1334): `deploy-validate-run.sh discharge` reads the rows and refuses a waiver no operator authorized for its
  AC.
- **What did not (s325):** a background `git push … 2>&1 | tail -20` hid a pre-push refusal, PR #1430 merged a stale head,
  and `record-merge` accepted it; the repair cost 36 min. The longest asks were AC11 (475.9 min) and the locked-requirement
  clauses (547.8 min), both while the lead was idle; the live PUT and press were asked separately (93.8 and 0.8 min).
- **Caught:** s325 smoke RED (15 persistent failures, 13 of them ReadTimeouts); the Matic PROPOSED cascade rising; s326 the
  Matic live compound threshold at $50, and a fail-closed `S13_FAIL` after the Aurora writer downsize.
- **Opportunities (rank 4; all $0 except where noted):** batch the AC11 and locked-requirement asks (≤9.1 h, inside rank
  1); authorize live mutations in the PR-approval ask (≤94.6 min); start 3b and 4b beside smoke (≤50 min); start the retro
  beside the checkpoint wait and the downsize (≤1.3 h; seats still $4.74); a scripted pre-roll record (≤30 min); a
  `record-merge` guard that `<pr-head>` equals the pushed tip (the 36-min incident); a sonnet read seat (≤about $14; rank 8;
  quality unmeasured).
- Reader: `findings/Deploy-validate-reader--*.md`.

### 5.11 Retro

Step files: `retro.md`

- **Ran on:** 0.1337.0 (s325) and 0.1342.0 (s326). `retro.md` is 1,469 lines and 90,493 B; with graph's two overrides and
  nine extensions the lead loads 170,592 B of step text.
- **Cost:** 117.6 min (s325, no operator wait) and 124.0 min (s326, 14.0 operator), against 201.2 (s324). Without operator
  time 113.3, 117.6 and 110.0 min: flat. Subagent $13.76 and $9.03 at the one-hour rate; the s326 hosted sonnet lead $25.4.
- **What worked:** the commentary pause is gone (56.8 min to 0 and 0); the false open-time HARD_BLOCK did not recur; the
  0.1341.0 `retro-close.sh finish` ran clean in 1.9 min in s326 (the retro reader's tool runtime; the route reader's call window is 2.0 min) (in s325 the lead killed it mid-run).
- **What did not:** the rule-file audit is not re-run after the gate edits: an s325 push ran about 20 min before
  "pre-push: BLOCKED" on an origin tag written after the audit. The arms run hits a node out-of-memory in
  `validate-escalation-resolution.sh` (about 6 min; fixed in 0.1343.0, BL-1327, whose citation reader now streams the
  transcript directory). A sprint-review waiver for a held story is spent at one gate and asked
  again at the retro gate (14 min). The retro document grew to 86,979 B in s326 (17,493 B in s324), mostly a deferral
  reconciliation table.
- **Who reads it:** the s325 retro document was read once by s326; the party transcript and `retro-artifacts` 0 times. The
  push-candidate ledger and the carry-over backlog are the live outputs.
- **Opportunities (rank 4):** run the audit inside `retro-close.sh cmd_commit` (≤20 min); carry a held-story waiver across
  gates (≤14 min); script the deferral falsifiers (≤20 to 30 min, ≤about $11); run the
  retro-branch smoke, `cdk diff` and full gitleaks during deploy-validate's pause (≤20 min, about $2.2).
- Reader: `findings/Retro-step-reader--*.md`.

### 5.12 Handoff, recovery and snapshot duties

Step files: `handoff.md`

- **Handoff:** `handoff.md` is 11,984 B and 190 lines. `handoff-run.sh` (built in 0.1311.0) ran in every handoff. 13
  handoffs (s325) and 2 (s326), all operator-requested; windows 142.1 and 42.8 min against 144.1 (s324). A handoff still
  takes 12 to 63 calls; one `handoff-run.sh` call for commit, finalize, push check, flags and resume line is worth ≤0.5 h a
  sprint (rank 7).
- **Snapshot:** the extractor's snapshot class is 4.80, 3.13 and 1.35 h, a flat share of lead-active hours. Calls that
  directly follow another snapshot call: 324, 318, 87 (s325 about 0.93 h, rank 7). A tail of bare calls over 10 s costs 20.9,
  20.2 and 24.6 min a sprint; three s326 calls ran about 300 s each (cause unmeasured).
- **Sprint close:** s325's `finish` was killed mid-run and the terminal snapshot built by hand (10.3 min, 59 calls, 5
  commits). s326 ran the 0.1341.0 `finish` in one call (2.0 min from first to last call, 8 calls, 0 extra commits; its tool runtime is 1.9 min).
- **Hook-written tracked files break `retro-close.sh land`** in both closes: the lead stashed and re-ran up to three times.
- Readers: `findings/Route-handoff-session-reader--*.md`, `findings/Lead-time-cross-cut-reader--*.md`.

### 5.13 The update flow

Step files: `ai-dlc-update/SKILL.md`

- **What ran:** 16 working pull sessions (15 in s325, 1 in s326) delivering 31 update PRs (22 reconcile, 9 self-update)
  for 61 versions. Lead active 592 min (9.9 h), 2,880 executed calls; about $131 token-equivalent for the lead. Operator
  wait 5.5 h, all in s325, sits in the update bucket outside the pipeline hours.
- **Per pull:** 37 min and 180 calls, against 41 min and 184 in s324: flat, not improved.
- **What changed:** 1 ask in 16 pulls (19 in s324); dry-runs in 2 of 16 pulls (12 of 25); `ai-dlc-update/SKILL.md` from
  144,068 B to 132,144 B. 12 of 16 pulls sat between a handoff and the next route, against 18 of 28 mid-step in s324 (28 counts every s324 pull session, 25 those that ran apply).
- **What did not:** `pull.sh apply` still takes 2.6 calls a pull, because apply exits with rows the model must adjudicate
  (16 to 19 layer-adjudication rows a round; 46 `pull-decisions.tsv` appends in all).
- **Opportunity (rank 5):** apply writes the adjudication rows it can prove additive: 26 extra apply calls at the 10.4-min
  timed mean is about 4.5 h of agent wait (UPPER BOUND).
- Reader: `findings/Update-flow-and-minor-steps--*.md`.

### 5.14 The minor steps

Step files: `artifact-consolidation.md`, `bug-investigation.md`, `codebase-inventory.md`, `deep-codebase-analysis.md`, `doc-reconciliation.md`, `doc-repair-backfill.md`

- `artifact-consolidation.md`, `codebase-inventory.md`, `deep-codebase-analysis.md`, `doc-reconciliation.md` and
  `doc-repair-backfill.md` did not run in s325 or s326 (0 hits; positive control: `bug-investigation` 30 hits in s322). No
  step file was added, renamed or removed since 0.1281.0 (23 files).
- **`bug-investigation.md` ran in s326**, once, to turn a two-network bug report into six fix stories. It is 18,565 B and
  313 lines. Cost about $117 tiered across its step and gate labels, 2.4 h lead-active; the label overstates the planning
  part (planning alone: 29 spawns, 303 min, $73.3 at the one-hour rate). Operator wait on the step 1.9 h, 42% of its
  elapsed; one 36-min ask held the turn while independent story work waited (about 29.8 min on the critical path).
- **Caught:** root-cause adversarial 1 CRITICAL and 8 MAJOR; Aurora root-cause review 1 CRITICAL and 10 MAJOR; six story
  one-shots 8 CRITICAL and 27 MAJOR: 10 CRITICAL and 45 MAJOR in planning. Story 1.3 was rewritten; the Aurora fix shipped
  as PR #1433. KEEP (section 8b).
- **DEFECT:** `bug-investigation.md:122` still names one fixed adversarial output path. The s326 run overwrote the s322
  run's `bug-analysis-adversarial.md` and `bug-analysis.md` (363 to 2,286 lines). History keeps both. Fix: a per-run slug,
  as line 169 already does for the story one-shot. The step also assumes one bug; the run improvised per-part files.
- Reader: `findings/Update-flow-and-minor-steps--*.md`.

## 6. What cuts across steps

### 6.1 The lead's own time

| | s323 | s324 | s325 | s326 |
|---|--:|--:|--:|--:|
| Lead calls | 11,744 | 14,828 | 8,997 | 4,865 |
| Calls a story | 652 | 780 | 900 | 486 |
| Model h (the reader's per-call clock) | 23.8 | 28.9 | 17.3 | 8.9 |
| Tool h (the reader's clock) | 5.8 | 9.4 | 4.1 | 2.3 |
| Compactions | 135 | 89 | 52 | 40 |
| Median minutes between compactions | 18.6 | 26.5 | 37.5 | 42.0 |

- **Hosting the lead bought almost no latency.** Fitting the local per-call model to the s326 hosted calls' output sizes
  predicts 4.82 to 4.87 h against 4.52 h actual (about 7% less); the hosted fit on s325's local calls predicts 16.92 h
  against 17.34 h. On the same session and step, local ran 8.0 s a call and hosted 7.8 s. Most of the s326 drop is the
  missing planning steps (3,722 calls and 7.37 model-hours in s325). This is data for the operator, not a finding against
  a local lead.
- **The "decode-bound" statement in the s324 findings is half right.** Each call carries a fixed 4 to 5.6 s plus 2 to 6 s
  per 1,000 output tokens; at the median of about 350 output tokens the fixed part dominates.
- **The hosted lead cost $221.7** for 2,700 calls ($202.3 at the five-minute rate), 67% of it cache reads.
- **Script-carriable lead work (UPPER BOUND):** back-to-back snapshot calls 0.80 h (s325) and 0.24 h (s326); hook-owned
  state writes 0.20 and 0.25 h; `date` calls 0.14 and 0.07 h. The three overlap: about 0.55 h and $14.4 for s326 (rank 7).
- **Instrument defect:** `lead_time.py` carries a stale hand-written EDGES list; its s324 row runs to 2099 and mixes s324
  to s326 (BL-1265, rank 10).
- Reader: `findings/Lead-time-cross-cut-reader--*.md`.

### 6.2 Waiting on the operator

- **Asks.** 79 `AskUserQuestion` calls across both sprints (43 in s325, 36 in s326), of which 6 were denied by the
  ask-shape hook and never reached the operator. Answered-ask wait: 41.02 h (s325) and 14.30 h (s326). In s325 8 asks of an
  hour or more hold 35.1 h (52% of the 67.4 h).
- **Nothing else ran.** Other sessions were active 0 min during any answered ask in either sprint; the waiting lead's own
  subagents 1.7% (s325) and 7.7% (s326) of ask-minutes.
- **Classes:**

  | Class | s325 asks | s325 h | s326 asks | s326 h |
  |---|--:|--:|--:|--:|
  | A needed and unforeseeable | 3 | 3.19 | 4 | 1.06 |
  | B same decision answered before | 2 | 2.99 | 3 | 0.33 |
  | C took the marked recommendation | 14 | 21.19 | 15 | 6.14 |
  | D no recommendation marked (`UNBADGED`) | 19 | 13.21 | 12 | 6.77 |
  | E not a decision | 5 | 0.43 | 2 | 0.00 |
  | Total | 43 | 41.02 | 36 | 14.29 |

- **`UNBADGED` is the largest class of operator pushback:** 19.98 h across both sprints. Four replies rejected the question
  itself:
  - "I don't know why you won't give a recommendation becuase it's a 'money-path' item… needs to be fixed."
  - "I don't understand the ramifications of these choices or why it's a choice at all."
  - "literally have no clue why you are asking me this."
  - "increasing timeouts is papering over fhe actual problem."
- **Pause and handoff-block turns with no question.** All three operator replies to them were variants of "what do you
  need". They hold 24.3 h in s325 (9.11 + 8.25 + 6.98) and 0.5 h in s326. The 24.3 h INCLUDES the 6.98 h typed-resume
  handoff span; the two must not be added.
- **Repeat asks:** 5 (class B), 3.32 h across both sprints; Rule 11's search of `operator-answers-history.md` before asking
  did not stop them.
- **Proceed-on-recommendation:** the DP-eligible subset of badged asks is 8.95 h (s325) and 0.43 h (s326); Rule 11
  excludes live-system, money-path, locked-requirement, scope and gate-STOP decisions, which were most of these asks.
- **The standing-rulings record** is absent from graph (0 commits on any ref); with no record the hook fails open. 0 of 79
  asks carried the proposal marker. By Rule 11's family limits it could not reach most of these asks anyway.
- **A status question** ("No action needed… Proceed?") cost 25.7 min.
- Reader: `findings/Operator-asks-cross-cut-reader--*.md` (the 79-row table is `steps/operator-asks/table.txt`; the question text is not committed and `view.py` re-creates it).

### 6.3 Subagent tokens and dollars

- **Totals at the five-minute / one-hour rate:** s325 $801.8 / $950.9 (729 spawns, the tokens reader's population of every spawn in the window; `roll.txt`'s pipeline bucket reads $798.8 over 719), s326 $534.7 / $618.5 (332 spawns).
  Per story $80.2 and $53.5 (s326 has no planning steps).
- **Fixed first-request context:** $171.6 of $801.8 (s325) and $76.4 of $534.7 (s326), crediting first-call cache hits at
  the read rate (BL-1187's own figures $186.9 and $82.5). Share 28% (s323), 25%, 23.3%, 15.4%.
- **What worked:** the skills list $94.8 to $50.6 to $12.2; redundant reads of a spawn's own role file $49.3 to $7.4 to
  $0.1.
- **The embedded role contract is now the largest piece:** $63.0 (s325) and $27.8 (s326).
- **Still reachable (rank 8):** the skills list in remediator, tea and general-purpose, which never used the Skill tool
  (≤$25 in s325); opus-seat bounds for the code-reviewer-escalated primary reviewer (≤$14); dev-standby resume rewrites
  (≤$27); sonnet ops read seats (≤$14, quality unmeasured).
- **Do not build:** a one-hour cache for subagents (net +$126.1 in s325 and +$64.3 in s326).
- **The price table.** `roll.py` charges sonnet cache reads at 0.2 per million against a $0.10 list price (section 3). The
  tokens reader asked instead whether opus reads should be 0.4; the list-price check answers it.
- Reader: `findings/Tokens-and-subagent-dollars-reader--*.md`.

### 6.4 Tools, serial tails and the advisor

- **Admission wall: gone.** 19 distinct refused predicate readings in s324 (control), 0 in s325 and s326. Graph's s324
  close commit `53f4d670b` removed the memory predicate. `AI_DLC_SUITE_ADMISSION_PROBE` is not set.
- **Tool runtime.** Lead Bash 7.69 h (s324), 3.30 h, 1.82 h; subagent Bash 15.77, 5.08, 10.61 h. Five hook waits of about
  301 s each (`R_NET=300` and `_netcap=300`) cost 25.1 min across both sprints; they belong to BL-1336 (filed by batch
  285's STEER release; 0.1343.0's BL-1328 stops charging the hold to check A, and the hold itself is still spent). The s325 lead's `Yield` calls that follow a
  background `pull.sh` cost 2.06 h solo (7,430 s over 50 yields).
- **Lead advisor consults:** 173 (s325) and 111 (s326); 1.11 h and 1.95 h; median 22 s local, 76 to 104 s hosted.
- **Post-compaction first consults, all 92 read:** CAUGHT 25, CAUGHT* (stale summary) 12, ADJUSTED 32, CONFIRMED 3,
  IGNORED 4, unreadable 16 (redacted). 37 of 92 caught something: 49% of the 76 readable, against 47% in s324. Kept.
- **Subagent consults are near-mandatory:** nearly every adversary, remediator, tea or architect spawn consults once
  (first consults 544 in s325, 208 in s326). 2.79 h (s325) and 1.27 h (s326) of solo wall; dollars in section 3. Every
  subagent advice is `advisor_redacted_result`, so its catch value cannot be read (rank 9).
- **The merge "against advisor advice" is refuted.** The tools reader found two merges (PR 1417 in session `2815f37b` and
  PR 1434 in `3db524ea`) after the advisor said "no operator approval", and found no human-origin approval record. Both
  sessions carry a human-origin `queued_command` "merge is approved when ready": `2815f37b` at 2026-12-02T08:05:09Z and
  `3db524ea` at 2026-12-11T23:24:30Z. The real finding is that the advisor cannot see a queued human message typed
  mid-turn: the advisor-gate hook denied a legitimate merge at 23:46:37Z.
- **Instrument defect:** `out/tools.csv` counts 40 lead advisor calls in s326 against 111; it misses the server-side tool
  (BL-1265, rank 10).
- Reader: `findings/Tools-tails-and-advisor-reader--*.md`.

## 7. Ranked action plan

Ordered by the wall-clock hours an item can remove (UPPER BOUND), then by dollars. Rows overlap: the operator-wait
component is ranked once, in rank 1, and the overlap is noted where another row touches it. Each item lands as numbered
work on the live goal entry named.

| Rank | Item | UPPER BOUND, hours | UPPER BOUND, dollars | Goal entry |
|--:|---|---|---|---|
| 1 | Operator asks answerable on first read: a recommendation and a premise on every ask, money-path and Rule 11 asks included; the standing-rulings record (2b) built; no question-less pause turns; deploy asks batched; no status "Proceed?" asks | `UNBADGED` 19.98 h (s325 13.21 + s326 6.77) + class-B repeats 3.32 h (2.99 + 0.33) + question-less pause turns 24.3 h (s325) less the 6.98 h handoff span; deploy batching ≤9.1 h sits inside these | ~$0 (the lead is idle) | BL-972 items 10 to 14 (decisions (b) and (c), section 8a) |
| 2 | Wave and gate flow: the UNBLOCKED validator actually prints; the dev-report to gate-start lag (2.6 to 4.4 h); gate-3 extension rows as `GATE_ARM` rows (about 2 h of chain); the gate-3 serial rule (≤1.5 h); `ListAgents` polling (432 calls) | ≤7.7 h, the item sum (`ListAgents` not sized) | ≤$25 (extension seats $24.4) | BL-1186 items 15 to 19 |
| 3 | Step gates: J1, grade the SPEC at requirements (Check 29 loop about 180 min; ≤2.3 h, $16.6); scope the architecture cycle to changed spans (≤$80 a sprint); the SPEC/PRD twin-repair defect; the stale-open join in `requirements-bookkeeping.sh --precheck` | ≤3.2 h, the item sum | ≤$125.5, the item sum | BL-819 items 24 to 27 |
| 4 | Sprint review and late steps: refuse PASS when `pass_lines` is 0 (≤2.4 h, $20.7); no lead commits during a repair wave (0.6 h); a held-story declaration (the 92-min re-ask); retro re-runs the rule-file audit (20 min), spent-waiver re-ask (14 min), node out-of-memory (6 min; fixed in 0.1343.0, BL-1327), scripted deferral reconciliation (20 to 30 min); deploy: live mutations authorized with PR approval (≤94.6 min), 3b and 4b beside smoke (≤50 min), retro beside the checkpoint (≤1.3 h), scripted pre-roll record (30 min), a `record-merge` guard against `\| tail` (36 min); cut the pre-staging rule and the unused domain extension | ≤10.75 h, the item sum; the deploy asks overlap rank 1 | ≤$40 | BL-1189 items 14 to 19 |
| 5 | Update flow: adjudication rows written by the driver, not the lead (≤4.5 h of agent wait); 12 of 16 pulls already land between handoff and route | ≤4.5 h | $0 (agent wait; the lead-active share was not measured, per the update reader) | BL-1190 item 6 |
| 6 | Planning cycle: fold the operator's answers before elicitation (≤19.4 min, $9.5); release held questions when recorded (16.6 min); party seats per the step (+$10.9); the p2 label | ≤1.15 h, the item sum | ≤$25 | BL-819 items 28 to 30 (BL-1175 closes in READINGS) |
| 7 | Lead time: back-to-back snapshot calls ≤0.93 h plus a 20 to 25 min a sprint slow tail; one-call handoff ≤0.5 h; the owed-derivations INFO at every resume; hook-dirtied `land` | ≤1.8 h | ≤$16.4 (item 31's $14.4 plus about $2 for the INFO rows, section 5.1) | BL-819 items 31 to 33 |
| 8 | Tokens: skills list off for remediator, tea and general-purpose (≤$25); opus seat bounds (≤$14); dev-standby resume rewrites (≤$27); sonnet ops read seats (≤$14); step files back to their judgments (9c) | ~0 h | ≤$80 | BL-1187 items 8 to 12 |
| 9 | Subagent advisor consults: near-mandatory per agent; ≤2.79 h + 1.27 h of solo wall; ≤$386 (s325) + $191 (s326); catch value unmeasurable (advice encrypted). Measure first, by operator decision (d) (section 8a) | ≤4.06 h | ≤$577 | BL-1265 item 19 |
| 10 | The instrument: advisor dollars in `roll.txt`; the sonnet cache-read price; the `tools.csv` advisor undercount (40 against 111); the stale EDGES list in `lead_time.py`; a switch for the typed-resume handoff gap; the s324 per-story row formula | accuracy | accuracy | BL-1265 items 13 and 14 (already filed by READINGS) and 15 to 18 |

**Overlap notes.** Rank 1's ceiling mixes two sprints (the `UNBADGED` and class-B figures) with one (the pause turns); it is
a ceiling on operator wait, not a forecast. Rank 4's deploy asks (AC11 and the locked-requirement clauses) sit inside rank
1's `UNBADGED` hours. Rank 2's dev-report lag is not a calendar saving unless merges are per story. Rank 7's snapshot and
handoff items overlap each other.

**Already fixed in 0.1343.0 (`8a91b77d5`), not open actions:** the empty failed-suite summary behind s326's opaque
`SUITE-FAIL 1` (BL-1332; rank 4's PASS refusal stays open), the retro arms run's node out-of-memory (BL-1327), and the
unread deploy-validate `discharge:` rows (BL-1334). **Elsewhere:** the five 300 s gate holds (25.1 min, section 6.4) go
to BL-1336, filed by batch 285's STEER release; 0.1343.0's BL-1328 stops charging them to steering check A.

**Outside the engine.** For graph, through the operator: `GATE_ARM` lines on graph's extension checks (rank 2); graph's
`sprint-review-domain.md` extension (rank 4); graph's override `steps__sprint-review__fix-and-re-validate.md`, whose body
core already carries except one paragraph; the 117 leaked testcontainers in the s326 db lane.

## 8. Decisions

### 8a. Operator decisions

Asked by the owner (ai-dlc-b6) through AskUserQuestion on 2026-12-12, each with a marked recommendation. Question and
chosen answer label verbatim:

| | Question | Answer | Carried by |
|---|---|---|---|
| (a) | "How should the 10-item action plan be filed in the backlog?" | "Fold into open entries (Recommended)" | Every entry that receives items: BL-972, 1186, 819, 1189, 1190, 1187, 1265. No new entry. |
| (b) | "The lead asks you money-path and 'Rule 11' questions with no recommendation, and you pushed back on this four times. Should every ask carry a recommendation, those included?" | "Every ask, no exceptions (Recommended)" | BL-972 item 10 |
| (c) | "For reversible decisions, should the lead go ahead on its own recommendation when you haven't answered in a set time, instead of stalling the sprint?" | "Yes, but 30 min" | BL-972 item 11 |
| (d) | "Agent reviewer ('advisor') calls cost up to $577 and about 4 h across s325–s326, and we cannot see what they catch because the advice comes back encrypted. What should happen?" | "Measure first (Recommended)" | BL-1265 item 19 |

- **(b)** Every ask carries a recommendation and a `path:line` premise, money-path and Rule 11 asks included; the
  ask-shape hook refuses an ask without them. The operator can still overrule. The recommended option was chosen.
- **(c)** For REVERSIBLE decisions only (no merge, money, delete or live mutation), the lead proceeds on its own
  recommendation after 30 minutes without an answer, records what it did, and the operator can reverse it. The operator
  chose 30 min over the recommended 2 h.
- **(d)** Measure first: agents record whether each advisor consult changed their action; one sprint is run, then keep or
  cut is decided on that evidence. The recommended option was chosen.

### 8b. Decided from evidence under the standing rules (reported, not asked)

| Subject | Decision | Evidence in a line |
|---|---|---|
| The s325 typed-resume span (6.98 h) | Excluded as handoff idle | It ends in a typed `/ai-dlc resume` before any operator reply; the handoff-idle ruling covers it |
| The hosted lead | Data only | A local lead is a goal; hosting bought about 7% latency (section 6.1) |
| Every story and planning round | KEEP | Each round has named catches in s325 or s324 (sections 5.2 to 5.5, 5.9) |
| bug-investigation | KEEP | 10 CRITICAL and 45 MAJOR in planning; a rewritten story; the Aurora fix shipped |
| The sprint-review pre-staging rule and graph's unused domain extension | Cut | 0 uses and 0 loads in three sprints |

## 9. Corrections to earlier published figures

- **s324 totals.** 142.2 h, $1,428, 15,372 lead calls and 91 compactions become 133.8 h, $1,426, 14,828 calls and 89
  compactions under the seven BL-1265 switches. `EXTRACT_EDGE_CROSS` removes 6.04 h of inter-sprint idle;
  `EXTRACT_LABEL_IN_FORCE` removes 2.40 h and 547 calls of update-session time from the pipeline bucket. With the seven
  switches off, the report's figures reproduce, except lead calls (15,375 against the s324 report's 15,372;
  `steps/reconcile/totals_old.out`).
- **s324 "hours per story without operator and long agent waits"** does not recompute from its own columns:
  (142.2 − 74.7 − 8.6) / 19 = 3.10, not 3.55; s323 gives 2.57, not 3.06. This report uses (elapsed − operator − long) /
  stories.
- **The advisor merge "defect" is refuted** (section 6.4).
- **The architecture reader's "pass-3 verdict not committed" is corrected:** `planning-20261203T033001Z.verdict.json` is
  committed at graph `c9ea0c40a`.
- **Advisor dollars and the sonnet cache-read price** (section 3): every subagent dollar figure published from `roll.txt`
  omits advisor dollars and overstates sonnet cache reads.
- **This run's readers.** The gates reader's "0.1338.0 to 0.1342.0 were not installed for s326" is corrected by the timeline
  and inventory readers: PR #1434 merged at 2026-12-11T23:49Z during implementation; s326's gates ran on 0.1337.0, and its
  sprint review, deploy-validate and retro on 0.1342.0. The tokens reader's question whether opus cache reads should be
  0.4 is replaced by the list-price check of section 3.

## 10. Not established and not measured

- **The advisor's catch value in subagent seats.** Not available: the advice is encrypted (`advisor_redacted_result`).
- **The quality effect of a cheaper ops or reviewer seat.** No catch data was gathered; available in the step-value and
  gate-adjudication records.
- **The engine-only effect of any release.** Not separable: s325's 21 pulls and the lead-model change between s325 and
  s326 confound every comparison.
- **The operator's timezone** is not recorded; overnight splits use graph's -0500 commit offsets.
- **Whether the s326 follow-up stories 1.7 to 1.10 came from absent planning.** Available in principle; not read.
- **The cause of the three 300-s snapshot calls in s326.** Available only by instrumenting a run.
- **s327 readers of the s326 retro outputs.** Not available: no s327 transcripts.

## 11. Reproduce

The method as a runbook: [`../plans/pipeline-efficiency-analysis.md`](../plans/pipeline-efficiency-analysis.md). The readers,
their scripts and the committed outputs are listed in
[`pipeline-efficiency-s326-opportunities-b285/README.md`](pipeline-efficiency-s326-opportunities-b285/README.md).

```
# extraction, control and reading chain, as run (paths inside name this run's scratch directory)
bash docs/analysis/pipeline-efficiency-s326-opportunities-b285/scripts/extract.sh.txt
# findings recovered verbatim from each reader's transcript
python3 -I docs/analysis/pipeline-efficiency-s324-opportunities-b273/scripts/recover.py <subagents dir> <out dir>
# reconcile pass: one variant per switch, then the tables
bash docs/analysis/pipeline-efficiency-s326-opportunities-b285/steps/reconcile/runall.sh.txt
bash docs/analysis/pipeline-efficiency-s326-opportunities-b285/steps/reconcile/runall2.sh.txt
python3 -I docs/analysis/pipeline-efficiency-s326-opportunities-b285/steps/reconcile/tables2.py
python3 -I docs/analysis/pipeline-efficiency-s326-opportunities-b285/steps/reconcile/totals.py
```

Shell scripts are committed as `<name>.sh.txt`: run one with `bash <name>.sh.txt`, and where it calls a sibling, copy the
directory and strip the `.txt` first.
