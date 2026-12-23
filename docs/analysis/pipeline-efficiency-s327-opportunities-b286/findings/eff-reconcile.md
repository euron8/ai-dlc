<!-- reply 2026-12-23T06:51:33.812Z -->

Findings are below. All paths are under `/private/tmp/claude-501/s/993211726063/scratchpad/reconciler.K6ng6F/` (called `$R`). The pin is 2026-12-23T06:00:00Z, and every s327 step ran on engine 0.1350.0.

## Plain summary
- **s327 so far: 194.6 h in session with handoff idle excluded, of which 163.3 h is waiting on you.** The roll line says 206.3 h. The difference is one 11.7 h handoff idle that the instrument booked as "long agent wait".
- **The 163.3 h operator wait holds up.** About 162 h of it is 20 unanswered-then-answered questions. None of it is handoff idle.
- **All 40 questions you answered in s327 took the recommended option.** The "proceed after 30 minutes" rule never fired.
- **The roll script was not pricing three local models.** s327's token-equivalent is $1,120, not $731. s325's is $1,016, not $951.
- **Real agent waiting is about 6.4 h**, plus a 68-minute wait on one `git push`.

## Controls
- **(a) All-off chain:** my fresh run is `cmp`-identical to `outoff` on all 13 outputs, and my default run is identical to `out` on all 14. Off versus default differs on every compared file, so the comparison can fail (`bash $R/runall.sh`).
- **Re-aggregation** (`python3 -I -B $R/agg.py $R/<v> $R/<v>`): 0 differing rows on s324 to s327. The only differing rows are s317/s318: 2 with defaults, 4 with all off.
- **Class sums:** the six classes minus elapsed is 0.0000 h in every column (`$R/tab.py`, output `tab.out`).
- **Subagent dollars:** my 5-minute-rate sums (1290.8, 732.8, 486.5, 702.3) match `roll.txt`'s subagent API $ (1291, 733, 487, 702).

## Sprint totals at the new pin (pipeline bucket)
| | s324 | s325 | s326 | s327 (partial) |
|---|--:|--:|--:|--:|
| Stories | 19 | 10 | 10 | 14, unfinished |
| In-session hours | 133.8 | 99.0 | 43.6 | **206.3** (194.6 without handoff idle) |
| lead model generating | 23.8 | 14.9 | 8.0 | 12.2 |
| lead tool execution | 8.8 | 3.6 | 1.9 | 3.4 |
| lead idle, no agent running | 7.1 | 3.9 | 2.0 | 2.5 |
| waiting on agents under 5 min | 19.9 | 9.6 | 10.4 | 5.9 |
| operator wait | 65.2 | 60.4 | 15.3 | 163.3 |
| long agent waits | 8.9 | 6.6 | 5.9 | **19.1** (7.4 without handoff idle) |
| Hours per story | 7.0 | 9.9 | 4.4 | - |
| Same, without operator and long agent waits | 3.14 | 3.20 | 2.23 | - |
| API $ (lead / sub) | 1,291 (0/1,291) | 733 (0/733) | 684 (198/487) | 702 (0/702) |
| Token-equivalent $, `roll.py` as shipped | 1,761 | 951 | 789 | 731 (invalid) |
| Token-equivalent $, local models priced | 1,761 | **1,016** | 789 | **1,120** (lead 418) |
| Subagent $ at 1 h / 5 min cache write | 1552.7 / 1290.8 | 881.1 / 732.8 | 570.4 / 486.5 | 845.3 / 702.3 |
| ADVISOR $ (lead/sub) | 469.0 (0/469.0) | 275.7 (0/275.7) | 246.9 (89.9/157.1) | 296.9 (0/296.9) |
| Spawns | 1,390 | 719 | 332 | 688 |
| Lead calls | 14,828 | 8,997 | 4,865 | 8,839 |
| Compactions | 89 | 52 | 40 | 74 |

The token-equivalent column is not like-for-like. s322 to s325 price local lead calls at s321's hosted mix, and s327 at s326's. s326 itself ran a partly hosted lead.

## Corrections to the previous report's section 3
I turned each newer switch off one at a time (`$R/drop_*`). The old pin with current code gives identical s324 to s326 totals, so the pin moved nothing.

| Figure | Published → now | What moved it |
|---|---|---|
| s325 hours; operator wait; hours per story | 106.0 → 99.0; 67.4 → 60.4; 10.6 → 9.9 | `EXTRACT_TYPED_RESUME`. The report had already stated about 99.0 beside its table |
| API $, s324/5/6 | 1,426→1,291; 799→733; 756→684 (lead 221→198) | `ROLL_PRICE_FIX` |
| Token-eq, s324/5/6 | 2,215→1,761; 1,162→951; 870→789 | `ROLL_PRICE_FIX`. s325 then goes to 1,016 with local models priced |
| Subagent $ (1 h/5 min), s324/5/6 | 1687.9/1426.0→1552.7/1290.8; 947.2/798.8→881.1/732.8; 618.5/534.7→570.4/486.5 | `ROLL_PRICE_FIX` |
| s325 stories row; route row | 7.2→7.8 h (142→159 spawns); 16.3→15.7 h (17→0 spawns) | `EXTRACT_SLICED_READ` |
| s325 deploy-validate row | 34.3→27.3 h, operator 30.9→23.9 | `EXTRACT_TYPED_RESUME` |

s324 and s326 hours did not move.

## Per step: s325 and s327 (gates merged into their step)
The columns are: elapsed h | lead own | idle | agents <5 min | operator | long agent | spawns | sub $ 1h/5m | calls | compactions.

**s325**

| Step | El | Own | Idle | <5m | Op | Long | Sp | Sub $ | Calls | Cmp |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| carry-over-evaluation | 3.2 | 1.3 | 0.2 | 0.7 | 0.3 | 0.8 | 90 | 90.6/75.1 | 392 | 2 |
| requirements | 6.9 | 2.3 | 0.3 | 0.9 | 2.5 | 0.9 | 115 | 135.4/113.0 | 1,136 | 9 |
| architecture | 14.7 | 3.5 | 0.9 | 1.5 | 8.5 | 0.3 | 144 | 178.2/147.6 | 2,383 | 10 |
| stories-test-strategy | 7.8 | 3.2 | 0.2 | 1.4 | 2.1 | 0.8 | 159 | 165.3/136.6 | 1,380 | 11 |
| implementation build | 4.9 | 1.7 | 0.1 | 1.1 | 1.7 | 0.3 | 44 | 142.1/118.8 | 717 | 3 |
| implementation gates | 14.7 | 2.2 | 0.3 | 2.2 | 9.7 | 0.4 | 54 | 40.1/33.2 | 981 | 5 |
| sprint-review | 1.8 | 0.5 | 0.4 | 0.5 | 0.0 | 0.4 | 83 | 84.7/70.4 | 264 | 2 |
| deploy-validate | 27.3 | 1.0 | 0.5 | 1.0 | 23.9 | 0.9 | 22 | 34.1/29.0 | 619 | 3 |
| retro | 2.0 | 0.9 | 0.4 | 0.3 | 0.0 | 0.4 | 8 | 10.6/9.1 | 443 | 2 |
| route/handoff/pre-step | 15.7 | 1.9 | 0.7 | 0.1 | 11.7 | 1.3 | 0 | 0/0 | 682 | 5 |
| **TOTAL** | 99.0 | 18.5 | 3.9 | 9.6 | 60.4 | 6.6 | 719 | 881.1/732.8 | 8,997 | 52 |
| update sessions (not in total) | 21.4 | 5.2 | 3.9 | 0.1 | 5.5 | 6.7 | 10 | 3.3/2.4 | 2,687 | 7 |

**s327**

| Step | El | Own | Idle | <5m | Op | Long | Sp | Sub $ | Calls | Cmp |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| carry-over-evaluation | 6.0 | 1.5 | 0.2 | 1.1 | 2.1 | 1.0 | 85 | 83.2/68.8 | 945 | 7 |
| requirements | 48.6 | 5.2 | 0.8 | 2.6 | 38.4 | 1.7 | 190 | 265.7/221.8 | 2,898 | 24 |
| architecture | 6.1 | 3.3 | 0.3 | 1.1 | 0.0 | 1.4 | 120 | 171.4/144.6 | 1,732 | 19 |
| stories-test-strategy | 131.3 | 4.8 | 0.6 | 1.0 | 122.7 | 2.2 | 282 | 313.1/258.1 | 2,915 | 22 |
| route/handoff/pre-step | 14.2 | 0.8 | 0.5 | 0.0 | 0.1 | 12.8 | 0 | 0/0 | 349 | 2 |
| unjoined dispatchers | 0 | 0 | 0 | 0 | 0 | 0 | 11 | 11.9/8.9 | 0 | 0 |
| **TOTAL** | 206.3 | 15.6 | 2.5 | 5.9 | 163.3 | 19.1 | 688 | 845.3/702.3 | 8,839 | 74 |
| update sessions (not in total) | 11.4 | 1.4 | 1.9 | 0.0 | 3.5 | 4.5 | 1 | 0.3/0.2 | 949 | 2 |

- **Without handoff idle:** the route/handoff row is 2.5 h elapsed and 1.1 h long agent wait.
- **Unjoined spawns:** all 11 are round dispatchers. Ten are stories rounds (p1 to p7, two repairs, elicitation). One, `p3-round-dispatcher` at 12-15 19:39, falls in the architecture period.
- **Token-eq per step with local models priced** (`roll_local_v_defaults.txt`; API $ → token-eq): carry-over 68→102, requirements 222→366, architecture 143→209, stories 241→361. s325 for the same four: 74→86, 113→145, 136→170, 131→167.

Boundary lines:
```
boundary-source sprint=324 declared=2 inferred=53
boundary-source sprint=325 declared=1 inferred=45
boundary-source sprint=326 declared=1 inferred=16
boundary-source sprint=327 declared=0 inferred=23
```
`declared=0` does not mean nothing was declared. s327 has `--set current_step_file` calls for requirements, architecture and stories. `extract.py:263-266` counts a declaration only when it changes the label, and counted reads had already changed it.

## s327 operator-wait audit
`$R/spans.py 327 o 30` finds 15 spans over 30 min, totalling 162.94 of 163.28 h. The other 8 spans total 0.34 h. Night means 23:00 to 07:00 at UTC-5, the offset on graph's commits; that window is my assumption.

| # | UTC start → end | Min | Session | Opened by → closed by | Night h | Class |
|--:|---|--:|---|---|--:|---|
| 1 | 12-13 08:16→10:24 | 128 | fb59fa3a | ask → answer | 2.1 | decision |
| 2 | 12-13 15:00→16:07 | 67 | fb59fa3a | "Prompt is too long · automatic compaction failed" → typed "api error, try again" | 0 | **other: harness failure** |
| 3 | 12-13 16:11→17:11 | 60 | fb59fa3a | ask → answer | 0 | decision |
| 4 | 12-13 18:13→19:56 | 103 | fb59fa3a | ask → answer | 0 | decision |
| 5 | 12-13 22:11→23:21 | 69 | fb59fa3a | ask (p3 cap) → answer | 0 | decision |
| 6 | 12-13 23:54→12-14 15:55 | 961 | fb59fa3a | ask (p4 cap) → answer | 8.0 | decision |
| 7 | 12-14 16:22→21:11 | 288 | fb59fa3a | ask (cut scope) → answer | 0 | decision |
| 8 | 12-14 23:29→12-15 11:51 | 742 | 4eb4a9a3 | pause flag + ask (p5) → answer | 7.9 | decision |
| 9 | 12-16 01:26→12-17 02:14 | 1,489 | 3616ea71 | ask → answer | 8.0 | decision |
| 10 | 12-17 02:20→12-18 04:32 | 1,572 | 3616ea71 | ask → answer | 8.5 | decision |
| 11 | 12-18 04:41→19:19 | 878 | 3616ea71 | ask (capped series) → answer | 7.3 | decision |
| 12 | 12-18 20:22→12-20 22:21 | 2,999 | 3616ea71 | ask (p4) → answer | 16.0 | decision |
| 13 | 12-20 23:40→12-21 01:05 | 85 | 3616ea71 | ask (p5) → answer | 0 | decision |
| 14 | 12-21 01:15→04:41 | 206 | 3616ea71 | ask (ceiling) → answer | 0.7 | decision |
| 15 | 12-22 11:37→13:47 | 130 | 41f7cec6 | ask (p6) → answer | 0.4 | decision |

- **Totals:** 14 spans are decision waits and 1 is a harness failure. No bare `/ai-dlc resume` closed any of them.
- **Overnight:** 59.0 h of the 163.3 h falls in the night window. It overlaps the decision class rather than being separate from it.
- **Session gaps:** 19.5 h between pipeline sessions is not charged. 206.3 + 19.5 matches the 225.7 h from the first record (12-13 06:53) to the last (12-22 16:37).

### The 11.67 h handoff idle (12-21 04:55:49 → 16:36:08, `3616ea71`)
- **What happened:** you asked for a handoff and the pre-push rule-file audit refused the push. The lead ended its turn, leaving steps 4-5 to "the next session", with the pause flag set. No agent was alive. It ended with `/restart` and then a typed "complete the handoff".
- **Why it is in the wrong class:** the closing record is a `system` record, so `extract.py:686-687` books it as agent wait.
- **Reading used:** handoff idle, excluded. This gives 194.6 h elapsed, 163.3 h operator and 7.4 h long agent wait.
- **Alternative:** it did not close on a resume. If it counts as operator wait, the figures are 206.3 h elapsed, about 175.0 h operator and 7.4 h agent.

## s327 long agent waits over 30 minutes
There are 19.07 h in this class. Of that, 13.28 h had no agent alive (`$R/gaps2.py 327`).

| Span (UTC) | Min | What it was |
|---|--:|---|
| 12-21 04:55→16:36 | 700 | The handoff idle above, no agents |
| 12-22 15:36→16:34 (`e295338f`) | 58 | Waiting on the handoff `git push`, no agents. With the adjacent 10 min, about 68 min |
| 12-15 16:20→16:57 (`3616ea71`, architecture) | 35 | Several shorter gaps merged, covering two serial repair remediators (sonnet): lane 1 for 10 min, then fan-in for 30 min |

The push is tool wait, not agent wait, and stays in the total. Its fixture-suite step took 4,369 s and ran 204 of 204 fixtures (202 changed, 2 stale). The read-set map was 228 commits old (task output `bce4w02x6.output`).

The other 6.4 h is gaps of under 30 min:

| By step | h |
|---|--:|
| stories | 2.02 |
| requirements | 1.69 |
| architecture | 1.28 |
| carry-over | 1.00 |
| gates | 0.27 |

By the longest agent alive in each gap, remediators account for 2.58 h, adversaries 1.00 h, analysts 0.69 h and the p5 to p7 dispatchers 0.96 h.

## Instrument defects
- **DEFECT, `roll.py:38`:** `LOCAL` lacks `qwen38flash-m5max`, `qwen4a3b` and `qwen4a3b-8bit`, so those lead calls are priced at $0 in token-equivalent. That is 93% of s327's lead calls and 21% of s325's. I recomputed with `$R/roll_local.py`; s322 to s324 and s326 are unchanged.
- **DEFECT, `extract.py:686-687`:** a long gap closed by any non-human record is booked as agent wait, even with no agent alive.
    - s327: the 11.67 h above.
    - s325: 0.92 h (12-05 04:41, `038453ec`). The lead had said "Awaiting your ruling on `gitleaks`", and an idle compaction closed the gap. That is operator wait, so s325 stays at 99.0 h with about 0.9 h in the wrong class.
- **DEFECT, `extract.py:670-673`:** `EXTRACT_TYPED_RESUME` covers only pause-flag spans closed by a typed resume, so this blocked-handoff shape is missed.
- **NOTE, column label:** "long agent wait" also holds background tool waits, such as the push.
- **NOTE, `extract.py:211-218`:** gate detection knows `gate-checkpoint.sh open/close` but not `gate-run.sh` (7 calls in `fb59fa3a`, 14 in `3616ea71`). s327 prints no `gate-terminator` line at all. The merged step tables are unaffected.
- **Not defects:**
    - The `[FALLBACK: s326 …]` note is the designed rule, though it makes the columns unlike.
    - There is no s327 story count because `roll.py:117-120` derives it from a close commit.
    - I found no pipeline time misattributed through the 2099 open edge. Update sessions sit in their own bucket.

## Opportunities seen while reconciling (all upper bounds, no subagent dollars saved)
- **Questions that took the recommendation:** up to 162 h of ask wait in s327. All 40 of 40 answers took the recommended option across 20 asks (`$R/asks.py`).
    - The 30-minute rule (`core/skills/ai-dlc/rule-bodies/rule-11.md:245-253`) never fired. `Proceeds at:` and `DP-327-` both count 0 in `pending.md`, against 438 for `DECIDED_AUTONOMOUSLY`.
    - Many of the longest asks are cap or ceiling decisions that the rule excludes, so this does not show the lead ignored it.
- **Handoff push:** up to 1.1 h per occurrence on the consumer's full fixture run.
- **Blocked handoff:** 11.7 h of idle followed a refused push. This is excluded idle, so I report it as a defect to look at rather than as hours saved.

## Not measured
- **Value of each question:** whether any recommended answer would have been unsafe to take automatically. This was available to the operator-asks reader.
- **Engine versions for s324 to s326:** not re-derived; that was available.
- **Dollar effect of operator wait**, such as cache re-writes after long idles: not measured, though the usage records allow it.
- **s326 per-step table:** not re-printed. The only changes over 3 minutes against switch-off were retro (+0.1 h) and route (under 0.05 h).

`$R` is kept, at 3.9 GB, mostly the per-record dumps. `$R/README.txt` lists the scripts.
