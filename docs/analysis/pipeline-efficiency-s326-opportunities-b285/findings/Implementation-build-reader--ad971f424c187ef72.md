<!-- reply 2026-12-12T22:04:06.375Z -->

**implementation-build reader: s325 and s326 against s324**

Scratch directory: `/private/tmp/claude-501/s/585330788598/scratchpad/implementation-build.Rh6pBg` (README.txt names every script). All spawn dollars are at the one-hour cache-write rate unless marked.

## Summary

- **The s324 late-dispatch defect did not recur.**
  - In s325 the two held stories started 14 min (1.2) and about 0 min (1.3) after their unblock condition. In s324 five stories started 44 to 95 h late.
  - In s326 the one held story (1.5) started 23 min after its unblock condition.
- **Dispatch-by-program was built but did not engage.**
  - The validator prints an `UNBLOCKED` line in no s325 or s326 result (0 hits; control `AGED-HOLD story-N` hits 5 and 7). The lead dispatched on its own judgment.
  - `dispatch-story.sh`, `needs_tip` and `list-edges --holds` all exist. The lead used the script for each dispatch.
- **Critical path.**
  - s325 sat on story 3.3. Its gate 1 was blocked by an engine defect (`PC-S325-PARTITION-WILDCARD-KEY-UNDISPATCHABLE`), fixed in 0.1331.0 as BL-1300. It then sat on an operator ruling to WAIT.
  - s326 sat on a chain of stories written mid-sprint (1.7 to 1.10), each started from a live ops read plus a one-shot review. Operator questions added about 2.6 h and about 2.2 h.
- **The admission wall is gone.** Refused or admitted launches: s324 23 (control, reproduced), s325 0, s326 0.
- **Cost per story, all-in build, gates and ops, at the one-hour rate.**
  - s324: $27.6 per story (19 stories).
  - s325: $19.6 per story (10 stories).
  - s326: $46.0 per story (10 stories), because stories 1.7 to 1.10 carry authoring and live-ops seats.
- **New wave-1 lag (DEFECT).** Dev reports landed 0.4 to 0.6 h after dispatch. The first gate-1 or gate-2 started 2.6 to 4.4 h after the report. It was off the critical path in s325, but it is the largest in-wave lag.
- **Dev standby.** Dev seats idled 2,018 min of 2,252 in s325. The resume re-writes are an UPPER BOUND of $27 per sprint.

## A. What the step is told to do

`core/skills/ai-dlc/steps/implementation.md` is 61,049 B and 791 lines, with 0 code fences. In s324 it was 56,858 B and 749 lines, so it grew by 4,191 B. Graph's installed copy is byte-identical (`cmp`, graph at 0.1342.0). Its parts, in order:

| Part | Lines | Purpose |
|---|---|---|
| Resume table | 13-22 | sub_step rows 2, 5, 6, 7. |
| 1. Context loading | 28 | |
| 2. Agent team | 37-168 | Rules (a) model, (b) role contract, (c) no `name` (49-74). Routing tags (82-119). Auth check (126). Capacity check (130). |
| 2 (cont.) | 132-144 | Dispatch protocol pointer. The wave-DAG plan, hold lines and `list-edges --holds` live in `_dispatch-protocol.md:207-253`. |
| 3. Closing writer and spawn ledger | 169 | |
| 5. Begin implementation | 198-265 | Dev evidence rules (211). Strategy self-check (248). |
| 6. Orchestrate | 266-773 | The gate machine, about 500 lines. |
| 7. All gates passed | 774-791 | |

- The gate machine in section 6 starts at 286 with the gate type (Rule 21). It continues with the gate-1 partitions (381), the gate-2 partitions (602), the freeze (714), bookkeeping (737) and the in-flight row (758).
- Section 6 is mostly program-carried. 75 `.sh` mentions and 12 distinct scripts: `merge-review-shards.sh` 4, `snapshot-update.sh` 3, `render-brief.sh` 2, `gate-transition.sh` 2, `dispatch-story.sh` 2.
- The judgment part is routing, wave planning and the choice among the printed `next:` lines.
- Graph's extensions for this step are `extensions/steps-domain/implementation-domain.md` and `implementation-push.md`. `extensions/roles/dev-domain.md` and the overrides `team-roles__dev__bug-class-sweep.md` and `team-roles__qa__bug-class-sweep.md` also touch it. I did not diff them.
- Reads of `implementation.md` by the lead, successful and 0 denied (script `reads.py`):

| Sprint | Reads | Bytes returned | Stories | Reads per story | KB per story |
|---|--:|--:|--:|--:|--:|
| s324 | 362 | 4.13 MB | 19 | 19 | 218 |
| s325 | 77 | 1.13 MB | 10 | 7.7 | 113 |
| s326 | 130 | 1.42 MB | 10 | 13 | 142 |

  Counts cover all steps' sessions in the sprint.

## B. What each part cost

**Dispatch lag per story.** Times are UTC. Sources: wave plans and branch commit times (`br.sh`, `devdone.sh`, `anc.sh`), spawn starts, and lead transcripts (`disp.py`).

| Sprint and story | Unblock condition met | Dispatched | Lag |
|---|---|---|---|
| s325 wave 1 (8 stories) | Plan commit 12-04 20:47:39 | 20:49:05 to 20:49:27 | about 1.5 min |
| s325 1.2 | 1.1 dev-report commit `f3ca70805` at 21:24:33 | 21:38:41 (`dispatch-story.sh`) | 14.1 min |
| s325 1.3 | 1.2 dev-branch tip already carried content at 21:45 to 21:47 | 21:48:10, from the 1.2 tip | about 0 min (dispatched while 1.2's dev was still working) |
| s326 wave 1 (1.1, 1.2, 1.4, 1.6) | Plan 12-11 03:22:28 | Script 03:22:37, seats 03:23:16 to :41 | under 1 min |
| s326 1.5 | AC0 re-measure ops seat ended 07:50:44 | 08:13:41 | 22.9 min |
| s326 1.7, 1.8, 1.9 | Not in the wave plan (see below) | | |
| s326 1.10 | Not in the wave plan | 20:26 | See below |

- s325's 14.1 min was an operator question (21:10 to 21:35) plus compaction recovery: nine Reads of the step file at 21:37.
- s325 1.3's lead call at 21:48:10 precedes 1.2's dev-deliverable commit (21:48:49), so there is no unblock lag.
- s326 1.5: the hold was external ("1.4 live indexes fired and AC0 re-measured"). The validator cannot evaluate it. The lead waived AC0 by a decision at 07:51 and dispatched 22 min later, after 1.7's authoring (07:53 to 08:13).
- s326 1.7 to 1.10 were written mid-sprint, each after a live ops read.
  - Each went through a pm-escalated authoring seat of 14 to 44 min, then a one-shot adversary.
  - 1.8: authoring began 09:25 and dispatch was 10:29, 64 min.
  - 1.9: 12:04 to 12:42, 38 min.
  - 1.10: authored and reviewed by 16:32, dispatched 20:26. About 2.2 h of that was an operator answer (18:46), and about 1.3 h was a handoff gap, which is excluded.

**Calendar span, first dev dispatch to last merge into the sprint branch** (`anc.sh`). The s324 figure is the previous reader's.

| Sprint | Span | In-session elapsed, implementation plus gates |
|---|--:|---|
| s324 | 98.6 h | 63.6 h (30.7 h operator wait) |
| s325 | 36.7 h (12-04 20:49 to 12-06 09:29) | 4.9 + 14.7 = 19.6 h (operator wait 11.4 h) |
| s326 | 18.6 h (12-11 03:23 to 21:59) | 10.4 + 11.9 = 22.3 h (operator wait 10.0 h), plus bug-investigation 4.6 and its gate 0.9 |

The s326 step labels overlap in time, so they do not sum to the calendar span.

**Step-label rows** (`steps.csv`, `roll.txt`; lead calls summed over the `lead_*_calls` columns):

| Sprint and label | Lead calls | Lead active h | Agent wait h | Operator wait h | Compactions | Subagent API $ |
|---|--:|--:|--:|--:|--:|--:|
| s324 implementation | 1,747 | 7.9 | 1.1 | 2.9 | 8 | |
| s324 gate-validation[implementation] | 5,097 | 20.4 | 2.9 | 29.0 | 32 | |
| s325 implementation | 717 | 2.9 | 0.3 | 1.7 | 3 | $124 (API $, tiered) |
| s325 gate-validation[implementation] | 981 | 4.6 | 0.4 | 9.7 | 5 | $41 (API $, tiered) |
| s326 implementation | 626 | 3.5 | 0.9 | 5.9 | 6 | $134 (API $, tiered) |
| s326 gate-validation[implementation] | 1,291 | 7.0 | 0.7 | 4.1 | 7 | $321 (API $, tiered) |

- s326 lead $ on hosted models, from `steps.csv` at `roll.py` prices: implementation $27.9, gate-validation[implementation] $108.4, bug-investigation $21.0, gate-validation[bug-investigation] $16.5.
- s325's lead was local ($0).
- Lead calls per story, impl plus gates: s324 360, s325 170, s326 192. These are step-label totals, not per-story lead calls.

**Wave-1 lane lag in s325** (`devdone.sh`, `tl.py`, spawn starts). Dev-report commit to first gate-1 or gate-2 spawn:

| Story | Lag |
|---|--:|
| 3.3 | 2.7 h |
| 1.1 | 2.6 h |
| 2.2 | 3.4 h |
| 2.3 | 3.5 h |
| 3.2 | 3.8 h |
| 2.1 | 4.4 h |
| 3.1, 3.4 | at least 4.4 h (reports at 01:16Z are rework) |

The lead was doing ops forensics, three `AskUserQuestion` waits and three compactions in that window.

## C. What each part produced

- Dev branches `dev/sprint-325/story-*` and `dev/sprint-326/story-*` in graph, plus wave plans at `_bmad-output/planning-artifacts/s325/wave-plan.md` and `s326/wave-plan.md`.
- s325 plan: 8 stories in wave 1, 1.2 and 1.3 held on `needs_tip`.
- s326 plan: 1.1, 1.2, 1.4 and 1.6 in wave 1, 1.5 held on a non-branch condition, 1.3 ops-only.
- s325 merges into the sprint branch: all ten between 09:24:39Z and 09:29:11Z on 12-06.
- s326 merges: 1.1 at 04:15Z, 1.2 03:57, 1.4 04:56, 1.6 06:44, 1.7 09:04, 1.5 10:28, 1.8 12:41, 1.9 21:58 and 1.10 21:59, all 12-11.

## D. Who reads it

- The validator output is read by the lead only at session start and after `--activity` calls. It printed no `UNBLOCKED` line in s325 or s326.
  - Detector: regex `UNBLOCKED story-\d+` over tool-result lines of every lead file in the sprint (`unb3.py`).
  - Result: s324 0, s325 0, s326 0.
  - Control in the same run: `AGED-HOLD story-\d+` returns s325 5 and s326 7.
- `list-edges` was called 4 times in s326 and 0 in s325.
- Not resolved: whether the s325 hold lines were hand-written or rendered. The wave plan only says they were written by the stories step.

## E. What each part caught (this step's lines)

- **s325 story 3.3 gate 1.**
  - The wildcard partition key made the shard undispatchable. The operator ruled WAIT, and the lead ended its turn at 18:52Z on 12-05.
  - The session then sat idle 7.3 h (19:47Z to 03:07Z next day, one compaction while idle).
  - The part-4 reviewer dispatched at 03:16Z.
  - The BL-1300 fix is already landed in the engine (archive line 52432, 0.1331.0).
- **s325 3.4 (903b read FAIL) and the live probes.** The lead held rolls and ran ops probes of 13.7 and 72 min.
- **s326 1.9.** The G1b operator question held the lead 154 min (13:25 to 16:00).

## F. Verdicts

| Part | Verdict | Upper bound removed, per sprint |
|---|---|---|
| Wave-DAG plus `dispatch-story.sh` plus `needs_tip` | KEEP | n/a (stops the 44 to 95 h defect) |
| `validate-held-stories.sh` UNBLOCKED | KEEP as a safety net, not a driver | 0 h (lead dispatched first) |
| Capacity check (`implementation.md:130`) | Inert: graph declares no `AI_DLC_SUITE_ADMISSION_PROBE` | 0 |
| Dev-report to first-gate lane lag in s325 wave 1 | SCRIPT the start from the dev's final handoff check | 0 h on s325's critical path, because merges waited on 3.3 |
| Dev standby (see G) | SHRINK | at most $27.4 (1h) / $17.1 (5m) |
| Errored Agent calls | SCRIPT (render the brief) | at most about $3.3 and about 0.1 to 0.2 h (estimate) |

The dev-lag row would speed the wave-1 gates by about 3.6 h, but it is not a calendar saving unless per-story merges replace the single end-of-wave merge.

## G. The step as a whole: smallest version that keeps the catches

- The wave plan, the per-story script, the held-story validator and the gate machine all stay.
- The s324 defect is closed by lead judgment plus the plan, not by the program. Nothing in s325 or s326 shows the program is needed to prevent it.
- Dev standby: s325 had 13 dev seats, life 2,252 min, active 234, idle 2,018 (90%), 18 resumes. s326 had 15 seats, life 464, active 197, idle 267, 18 gaps. s324 had 34 seats and 1,092 idle min in 26 gaps.
- Resume call cache-creation tokens (`standby.py`):

| Sprint | Resumes | Cache-create tokens | At 1h rate | At 5m rate |
|---|--:|--:|--:|--:|
| s324 | 29 | 5.36 M | $34.8 | $21.7 |
| s325 | 18 | 3.89 M | $27.4 | $17.1 |
| s326 | 18 | 3.05 M | $23.5 | $14.7 |

  These are UPPER BOUNDS on the avoidable part. A fresh rework seat would also write its own cache, so the net saving is unmeasured.
- Errored `Agent` calls (all steps' lead files in the sprint; `agerr.py`):

| Sprint | Agent calls | Errored | Missing `Deliverable:` line | Refused for "no line of its plan" |
|---|--:|--:|--:|--:|
| s324 | 1,394 | 193 | 85 | 63 |
| s325 | 968 | 69 | 43 | 15 |
| s326 | 480 | 52 | 40 | 2 |

  Each costs one lead round trip.

## Per-story cost (`perstory.py`, spawn $ at the 1h rate; story id matched from the spawn description)

| Sprint | Stories | Matched $ | Mean per story | Unmatched seats | Unmatched $ | All-in per story |
|---|--:|--:|--:|--|--:|--:|
| s324 | 19 | $418 | $22.0 | adversary, g1/g2, ops | $106.7 | $27.6 |
| s325 | 10 | $177.0 | $17.7 | 2 ops probes | $18.9 | $19.6 |
| s326 | 10 | $367.4 | $36.7 | remediator, ops, analyst, adversary, pm | $92.6 | $46.0 |

- **s325 outliers.** 2.2 $43.5 (dev-escalated seat $37.9, 14 resumes), 1.1 $41.6 (dev $25.2), 3.3 $27.3 (12 gate-1 seats, 15 gate-2 seats, $14.4 for the 27).
- **s326 outliers.**
  - 1.6 $77.5 (dev $29.2, gate-1 12 seats $23.8, gate-2 22 seats $13.5, five passes).
  - 1.10 $59.5, 1.9 $54.8.
  - 1.4 $46.7, of which $27.7 is ops (the 121-min live index build).
  - Stories 1.7 to 1.10 together: pm-escalated authoring $29.2, adversary $12.2.
- **Seat counts.** s325 had 13 dev seats, s326 15. In s324 the previous reader counted 41.
- **Dev seat minutes.** Wall dev seat minutes include standby.

## Admission wall (`adm.py`, `adm4.py`)

| Sprint | REFUSED results | ADMITTED results | Files scanned |
|---|--:|--:|--:|
| s324 (control) | 23 (adm4 counts 32 lines) | 44 (adm4 counts 62 lines) | 1,431 |
| s325 | 0 | 0 | 743 |
| s326 | 0 | 0 | 335 |

- The never-token control `NEVERPRESENT_x9q` returned 0, as expected. s324 reproduces the previous reader's 23.
- Waits: 0 agent-min in s325 and s326, against the previous reader's lower bound of about 47 agent-min in s324 and 1,149 in s323.
- The `suite-admission.sh` capacity check ran 1 time in s325's first session, 2 in its second, and 2 in s326's last. I did not read its output, so I cannot say it printed `NO-PROBE`.

## NOTE and DEFECT tiers

- **DEFECT, wave-1 gate lanes.** Dev reports landed 0.4 to 0.6 h after dispatch and gate 1 started 2.6 to 4.4 h later. The fix is the program-started gate from the dev's final handoff check (s324 opportunity #3). It is 0 h on s325's critical path.
- **NOTE, lead idle on an operator ruling in s325.** A 7.3 h wait on a ruling of WAIT for an engine fix that was already in the pipeline.
- **NOTE, `dispatch-story.sh` engagement in s326.** The last call this reader saw is 12 in the main session. The validator ran 21 times in the third session, with one `AGED-HOLD` finding repeating.
- **NOTE, `AGED-HOLD story-326-3`.** It printed on every validator run from 12-11 12:23Z to 12-12 14:41Z, because the hold was external (operator confirmations for the sgd133 retirement).
- **Does not agree with expected ai-dlc-32 figures:** I did not measure any BL-809, BL-812 or BL-972 quantity. My s324 implementation figures follow the previous reader's definition. The extraction differs from the s324 report's instrument (s324 implementation elapsed reads 11.9 h here against 13.1 h there).

## H. Not measured, and whether it was available

- Per-story lead calls: available from the transcripts, not done.
- Pytest suite wall time per seat, beyond the refusal and admit lines: available from tool results, not done.
- The s326 gate-2 passes on 1.6 (22 seats): why five passes were needed. Available in review files.
- Whether s325's hold lines were rendered by `list-edges --holds` or hand-written: available in the s325 planning-session transcript, not read.
- The graph extensions' text (`implementation-domain.md`, `implementation-push.md`): present, not read.
- The `AskUserQuestion` content of the three s325 waits at 20:53, 21:10 and 22:54: not read.
- Whether any s326 story other than 1.5 had a hold the validator tracked: not read.
