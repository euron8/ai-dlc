<!-- reply 2026-12-12T22:13:13.395Z -->

The reconcile pass is done. The uncorrected rerun matches `outoff` byte for byte, and the s324 delta traces to two of the BL-1265 switches.

**Summary**
- **Control (a) passes.** A fresh all-switches-off chain at the 2026-12-12T20:00Z pin is `cmp`-identical to `outoff` on `roll.txt`, `steps.csv`, `segs.jsonl`, `units.jsonl`, `spawns.jsonl` and `classes.jsonl`. `outoff` has no `edges.tsv`, so there was nothing to compare there. A fresh defaults chain is `cmp`-identical to `out` on those six plus `edges.tsv` and `roll_cachewrite.txt`. All-off vs defaults `roll.txt` differ (control).
- **s324 delta is explained.** The s324 report's 142.2 h and $1,428 are reproduced exactly (142.2 h, $1,428, 15,372 calls, 91 compactions) by turning off the 7 switches that arrived with BL-1265. Two of them account for the whole gap: `EXTRACT_EDGE_CROSS` removes 6.04 h and `EXTRACT_LABEL_IN_FORCE` removes 2.40 h. This pin's 133.8 h and $1,426 are the right figures.
- **Per-step tables.** s323 to s326 are in `tables2.out`. Each corrected row's classes sum to its elapsed hours (asserted per row, all four sprints). Spawns and lead calls are unchanged by relabelling (control below).
- **Not applied as switches.** Your two inputs (the s325 resume gaps and the s324 call counts) are answered below. The s325 exclusion is a proposal and is not built as a switch.

**(a) Uncorrected rerun**
- Script: `/private/tmp/claude-501/s/585330788598/scratchpad/reconcile.570V8N/runvar.sh off`. It runs the dump extractor, `spawns.py`, `analyze.py` and `roll.py`, built by `make_dump.py` from the current `extract.py` (a patched copy, not a second implementation).
- The dump takes each record's class from the difference in the extractor's own `active`, `op_wait` and `agent_wait` counters.
- `agg.py` (a per-record re-aggregation against `steps.csv`) shows 4 differing rows, all s317/s318 (`implementation` and `stories-test-strategy` for s317; `requirements` and `retro` for s318), and the same 4 in the all-off, edges-only and defaults runs. That is 0 differences on every s319 to s326 row, with no dump rows missing from `steps.csv`.

**(b) One switch at a time**
- Runs: `runall.sh` (all-off plus each switch on, and defaults) and `runall2.sh` (pin 2026-11-29T22:00Z, each of the 7 new switches added and dropped).
- Summary: `sw.py` over the `v_*` dirs.
- Hours and API dollars by variant (each switch alone on top of all-off, hand edges):

| variant | s321 | s322 | s323 | s324 | s325 | s326 |
|---|--:|--:|--:|--:|--:|--:|
| all off | 111.0 / $2,367 | 66.4 / $989 | 81.6 / $1,580 | 315.5 / $3,478 | none | none |
| EDGES derived only | 111.0 | 66.4 | 81.6 | 137.0 / $1,690 | 135.0 / $947 | 43.6 / $840 |
| IDLE_TAIL | 101.0 | 65.2 | 81.5 | 287.1 | none | none |
| SPLIT_SEGS | 111.0 | 66.4 | 75.4 | 321.8 | none | none |
| EDGE_CROSS | 111.0 | 66.4 | 75.6 | 315.5 | none | none |
| FORK_DEDUPE | 110.0 | 66.4 | 81.6 | 315.5 | none | none |
| ROLL_CACHE_TIER ($ only) | $2,136 | $879 | $1,332 | $2,983 | none | none |
| defaults | 100.1 / $2,134 | 65.2 / $879 | 75.4 / $1,332 | 133.8 / $1,426 | 106.0 / $799 | 43.6 / $756 |

- The all-off s324 is 315.5 h only because the hand edge list has no s325 or s326 edge, so s324 absorbs everything to the pin.
- The other switches (RELABEL, OPWAIT, PAUSE_IDLE_ONLY, BG_WAIT, SET_QUOTED, LABEL_IN_FORCE, QUEUED_HUMAN, ROLL_DERIVE_CONSTANTS) change no s321 to s326 total on their own. They act on the class split and step labels (OPWAIT) or need edges to show an effect.
- Old and corrected per-step tables with the class split, spawns, subagent dollars (1 h / 5 min cache-write), lead calls and compactions are in `/private/tmp/claude-501/s/585330788598/scratchpad/reconcile.570V8N/tables2.out` (20,675 bytes). Written by `tables2.py` through `tables_lib.py`, for s323, s324, s325 and s326. It carries two old columns: all-off and edges-only.
- Corrected per-step rows for s324 to s326 follow. Columns: elapsed, lead own, idle, waiting on agents under 5 min, operator, long agent wait, spawns, subagent $ at 1 h / 5 min, lead calls, compactions.

| s324 step | el h | lead own | idle | wait<5m | op | long | spawns | sub $ 1h / 5m | calls | comp |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| carry-over-evaluation | 6.1 | 2.3 | 0.2 | 1.1 | 2.1 | 0.3 | 116 | 96.0 / 80.2 | 1112 | 4 |
| requirements | 12.5 | 1.5 | 0.0 | 1.3 | 8.4 | 1.2 | 113 | 145.3 / 123.8 | 860 | 3 |
| architecture | 7.3 | 2.5 | 0.2 | 2.5 | 1.1 | 0.9 | 151 | 221.8 / 187.7 | 1345 | 6 |
| ui-direction | 0.2 | 0.0 | 0.0 | 0.0 | 0.0 | 0.1 | 1 | 1.7 / 1.5 | 25 | 1 |
| stories-test-strategy | 20.1 | 5.7 | 0.5 | 2.9 | 10.3 | 0.6 | 481 | 488.7 / 406.5 | 2649 | 26 |
| implementation build | 11.9 | 4.2 | 0.8 | 2.9 | 2.9 | 1.1 | 129 | 275.8 / 234.5 | 1747 | 8 |
| implementation gates | 52.4 | 11.0 | 2.7 | 6.8 | 29.0 | 2.9 | 239 | 248.9 / 212.7 | 5097 | 32 |
| sprint-review | 10.3 | 1.0 | 0.5 | 1.0 | 7.2 | 0.5 | 140 | 163.0 / 138.4 | 502 | 1 |
| deploy-validate | 5.0 | 0.6 | 0.6 | 0.9 | 2.1 | 0.9 | 10 | 35.4 / 31.0 | 309 | 2 |
| retro | 3.6 | 1.1 | 0.6 | 0.1 | 1.4 | 0.3 | 9 | 9.6 / 8.4 | 399 | 2 |
| route/handoff/pre-step | 4.6 | 2.5 | 0.9 | 0.2 | 0.7 | 0.2 | 0 | 0.0 / 0.0 | 783 | 4 |
| other steps | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 0.0 | 1 | 1.7 / 1.3 | 0 | 0 |
| **TOTAL** | 133.8 | 32.6 | 7.1 | 19.9 | 65.2 | 8.9 | 1390 | 1687.9 / 1426.0 | 14828 | 89 |

| s325 step | el h | lead own | idle | wait<5m | op | long | spawns | sub $ 1h / 5m | calls | comp |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| carry-over-evaluation | 3.2 | 1.3 | 0.2 | 0.7 | 0.3 | 0.8 | 90 | 99.7 / 84.3 | 392 | 2 |
| requirements | 6.9 | 2.3 | 0.3 | 0.9 | 2.5 | 0.9 | 115 | 145.4 / 123.0 | 1136 | 9 |
| architecture | 14.7 | 3.5 | 0.9 | 1.5 | 8.5 | 0.3 | 144 | 189.8 / 159.3 | 2383 | 10 |
| stories-test-strategy | 7.2 | 2.9 | 0.2 | 1.2 | 2.0 | 0.8 | 142 | 162.3 / 136.5 | 1255 | 11 |
| implementation build | 4.9 | 1.7 | 0.1 | 1.1 | 1.7 | 0.3 | 44 | 147.5 / 124.2 | 717 | 3 |
| implementation gates | 14.7 | 2.2 | 0.3 | 2.2 | 9.7 | 0.4 | 54 | 48.4 / 41.4 | 981 | 5 |
| sprint-review | 1.8 | 0.5 | 0.4 | 0.5 | 0.0 | 0.4 | 83 | 90.5 / 76.2 | 264 | 2 |
| deploy-validate | 34.3 | 1.0 | 0.5 | 1.0 | 30.9 | 0.9 | 22 | 35.2 / 30.1 | 619 | 3 |
| retro | 2.0 | 0.9 | 0.4 | 0.3 | 0.0 | 0.4 | 8 | 13.8 / 12.3 | 443 | 2 |
| route/handoff/pre-step | 16.3 | 2.2 | 0.7 | 0.3 | 11.8 | 1.3 | 17 | 14.5 / 11.5 | 807 | 5 |
| **TOTAL** | 106.0 | 18.5 | 3.9 | 9.6 | 67.4 | 6.6 | 719 | 947.2 / 798.8 | 8997 | 52 |

| s326 step | el h | lead own | idle | wait<5m | op | long | spawns | sub $ 1h / 5m | calls | comp |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| implementation build | 10.4 | 1.1 | 0.1 | 2.4 | 5.9 | 0.9 | 36 | 122.3 / 106.4 | 626 | 6 |
| implementation gates | 11.9 | 2.0 | 0.1 | 4.9 | 4.1 | 0.7 | 119 | 248.2 / 212.8 | 1291 | 7 |
| sprint-review | 8.8 | 3.0 | 0.9 | 1.1 | 2.1 | 1.7 | 108 | 113.1 / 95.7 | 1343 | 15 |
| deploy-validate | 4.0 | 1.4 | 0.2 | 0.5 | 0.7 | 1.1 | 13 | 36.4 / 32.5 | 585 | 6 |
| retro | 2.0 | 1.0 | 0.4 | 0.1 | 0.2 | 0.3 | 6 | 9.0 / 7.7 | 381 | 3 |
| route/handoff/pre-step | 1.0 | 0.5 | 0.2 | 0.0 | 0.4 | 0.0 | 0 | 0.0 / 0.0 | 151 | 1 |
| other steps | 5.5 | 0.8 | 0.1 | 1.4 | 1.9 | 1.2 | 50 | 89.5 / 79.7 | 488 | 2 |
| **TOTAL** | 43.6 | 9.9 | 2.0 | 10.4 | 15.3 | 5.9 | 332 | 618.5 / 534.7 | 4865 | 40 |

- s326 "other steps" is the `bug-investigation` step and its gate.
- s326 lead dollars of $221 hosted are on top of the subagent $535 (roll.txt).
- `boundary-source` lines from the defaults run (`v_defaults/chain.log`):

| sprint | declared | inferred |
|---|--:|--:|
| 317 | 3 | 49 |
| 318 | 2 | 33 |
| 319 | 3 | 43 |
| 320 | 3 | 37 |
| 321 | 7 | 38 |
| 322 | 6 | 33 |
| 323 | 14 | 22 |
| 324 | 2 | 56 |
| 325 | 1 | 47 |
| 326 | 1 | 18 |

- The all-off chain prints none, because RELABEL is off. s324, s325 and s326 are mostly inferred (s325 and s326 have 1 declared boundary each), so their per-step splits rest on counted reads.
- **Control for relabelling** (`ctl.py`, RELABEL-only against all-off): per-sprint lead calls and spawn counts are equal for s317 to s324 and in total (95,263 calls, 9,778 spawns). The `steps.csv` row count moved 166 to 171, so the relabel did act.

**(c) Sprint totals, s321 to s326**
- Source: `totals.py` over `v_defaults` and `roll.txt`, written to `totals_new.out`.
- Dollars: "API $" is the roll.py tiered figure, which the s324 report's row also uses. The s324 report's "API $ (subagents)" row reads $1,428 under that same tiered figure. The subagent pair is spawn-joined.

| | s321 | s322 | s323 | s324 | s325 | s326 |
|---|--:|--:|--:|--:|--:|--:|
| Stories | 25 | 8 | 18 | 19 | 10 | 10 |
| In-session hours | 100.1 | 65.2 | 75.4 | 133.8 | 106.0 | 43.6 |
| lead model generating | 13.3 | 16.8 | 22.4 | 23.8 | 14.9 | 8.0 |
| lead tool execution | 3.1 | 3.1 | 5.6 | 8.8 | 3.6 | 1.9 |
| lead idle, no agent running | 5.7 | 3.0 | 3.0 | 7.1 | 3.9 | 2.0 |
| lead waiting on running agents (under 5 min) | 27.2 | 13.2 | 15.4 | 19.9 | 9.6 | 10.4 |
| operator wait | 28.0 | 11.6 | 20.2 | 65.2 | 67.4 | 15.3 |
| long waits on agents (over 5 min) | 22.8 | 17.5 | 8.9 | 8.9 | 6.6 | 5.9 |
| Hours per story | 4.0 | 8.1 | 4.2 | 7.0 | 10.6 | 4.4 |
| Hours per story, without operator and long agent waits | 1.97 | 4.51 | 2.57 | 3.14 | 3.20 | 2.23 |
| API $ (tiered; s326 includes lead $221 hosted) | 2,134 | 879 | 1,332 | 1,426 | 799 | 756 |
| Token-equivalent $ | 2,154 | 1,238 | 1,825 | 2,215 | 1,162 | 870 |
| Subagent $, 1 h / 5 min cache write | 1,877.8 / 1,647.3 | 989.4 / 878.8 | 1,580.2 / 1,331.8 | 1,687.9 / 1,426.0 | 947.2 / 798.8 | 618.5 / 534.7 |
| Spawns (pipeline) | 1,230 | 657 | 1,130 | 1,390 | 719 | 332 |
| Lead calls | 7,082 | 9,304 | 11,744 | 14,828 | 8,997 | 4,865 |
| Compactions (pipeline) | 56 | 71 | 135 | 89 | 52 | 40 |

- Control: the six classes minus elapsed hours is 0.0000 in every column.
- The s324 report's "without operator and long agent waits" row does not recompute from its own columns. (142.2 − 74.7 − 8.6) / 19 = 3.10, not 3.55, and for s323 it gives 2.57, not 3.06. I used (elapsed − operator − long) / stories. Whoever republishes that row should say which formula it uses.
- s321 and s322 spawns read 1,230 and 657 here, against 1,234 and 668 in the s324 report (compactions 71 vs 72 for s322). The all-off chain gives 1,234 and 668. The difference is the pipeline-bucket filter on the corrected labels, not a new count of spawns.

**(d) The s324 delta**
- **Reproduction.** At the report's pin (2026-11-29T22:00Z) with the 7 BL-1265 switches off, the s324 totals are 142.2 h (active 59.0, op 74.7, agent wait 8.6), $1,428, 15,372 calls and 91 compactions. That is the report's section 4 exactly. Runs: `w_p1_new7off` and `w_p2_new7off` (the same switches off at the 12-12 pin, which reads 142.2 h and 15,375 calls). s321 to s323 match the report too: 100.1, 65.2 and 75.4 h.
- **Cause.** Commit `5eb863830` (2026-11-29, BL-1265) added the 7 switches after the report's instrument. Each was added and dropped at the report's pin:

| switch | effect on s324 |
|---|---|
| `EXTRACT_EDGE_CROSS` | 142.2 to 136.2 h (6.0 h) |
| `EXTRACT_LABEL_IN_FORCE` | 142.2 to 139.8 h (2.4 h); $1,428 to $1,426; calls 15,372 to 14,825; compactions 91 to 89 |
| `EXTRACT_PAUSE_IDLE_ONLY` | 0 h on elapsed; moves 2.3 h from operator wait into active time |
| `EXTRACT_BG_WAIT` | 0 h on elapsed; moves 1.4 h from operator wait into agent wait and active time |
| `EXTRACT_SET_QUOTED`, `EXTRACT_QUEUED_HUMAN`, `ROLL_DERIVE_CONSTANTS` | no change |

- **EDGE_CROSS (6.04 h).** One gap beginning 2026-11-20T04:17Z, in a session labelled retro/324, crosses the s323 to s324 edge. It is the idle between sprints. The old instrument charged it whole to s324 as operator wait (74.7 to 68.6 h with EDGE_CROSS on). Excluding it is correct under the handoff-idle ruling.
- **LABEL_IN_FORCE (2.40 h).** It moves `ai-dlc-update` session time out of the pipeline bucket. The update bucket rises from 36.57 to 38.98 h while the pipeline bucket falls from 142.19 to 139.79 h. That is 547 calls, 2 compactions and $2 of subagent spend. Hours, calls and spend show the same move.
- **Sum.** 142.19 − 6.04 − 2.41 = 133.74 h. The other 0.06 h is the later pin (133.7 h at 11-29T22:00Z, 133.8 h at 12-12T20:00Z).
- **Your input 2.** The lead-time reader's 14,828 calls against the report's 15,372 is the 547-call LABEL_IN_FORCE move (to 14,825) plus 3 calls after the old pin. s323 reproduces exactly because there is no update session there. The 28.9 vs 29.8 model hours is the same move of update sessions out of the bucket. I did not recompute the model-hour figure separately.
- **Which is right.** The corrected 133.8 h and $1,426. The report's `/ai-dlc-update` sessions are outside its 142.2 h by its own statement (section 3), and the 6.04 h gap is idle between sprints.
- **Also moved at this pin.** s325 reads 107.5 h and $799 on the old instrument and 106.0 h now, token-equivalent PENDING on the old one because it needs `ROLL_DERIVE_CONSTANTS`. s326 is unchanged at 43.6 h. The s324-instrument totals are in `totals_old.out`.

**Your input 1: s325 resume gaps** (`hr.py`, `pwrows.json` from `operator-asks.VushqZ`)
- The 5 gaps total 7.99 h, which is 479.7 min: 54.8 + 363.8 + 37.9 + 7.6 + 15.6. The lead's "418.6 min" is two contiguous pieces, 54.8 and 363.8. The first ends at 12:23:47 and the second ends at 18:27:34 with the typed `/ai-dlc resume`, so they must be counted once.
- Recommended rule: exclude any pause span that ends in a typed `/ai-dlc resume` prompt, taking all its pieces. That is 6.98 h in s325 (the 418.6 min). The record shows the operator had not replied before that prompt.
- The other three gaps (37.9, 7.6 and 15.6 min) end in a real operator reply: "wxit", "what AC6 disposition…" and "Verdict Pass on what exactly?". They stay as operator wait, 1.02 h. The lead's last text told the operator to resume, but the operator answered with something else.
- s325 both ways:

| | hours |
|---|--:|
| as read | 106.0 |
| excluding the typed-resume span (6.98 h) | about 99.0 |
| excluding all five (7.99 h) | about 98.0 |

- Operator wait would read 60.4 h and 59.4 h respectively. I did not implement this as a switch. These are derived figures, not extractor output.
- s326 has none.

**NOTE**
- The all-off chain with hand edges cannot show s325 or s326. The tables use "edges derived only" as the second old column for those.
- Everything above was produced with `python3 -I`. Nothing was written under graph, `out` or `outoff`.

**Not measured, and whether it was available**
- Leave-one-out at the 12-12 pin was available and not run. Only add-one and drop-one at the 11-29 pin were.
- A cumulative ladder in the runbook order was available and not run. Single-switch-on was the brief's reading.
- The 3 non-load-bearing s317/s318 `agg.py` differences were not traced. They sit outside s319 to s326.
- The 4 s317 and s318 rows differing in the `agg.py` control are unexplained.

All scripts and outputs are in `/private/tmp/claude-501/s/585330788598/scratchpad/reconcile.570V8N/`:
- `make_dump.py`, `runvar.sh`, `runvar2.sh`, `runall.sh`, `runall2.sh`
- `agg.py`, `tables_lib.py`, `tables2.py`, `totals.py`, `sw.py`, `ctl.py`, `calls.py`, `d1.py`
- `tables2.out`, `totals_new.out`, `totals_old.out`
- One `v_*`/`w_*` directory per variant
