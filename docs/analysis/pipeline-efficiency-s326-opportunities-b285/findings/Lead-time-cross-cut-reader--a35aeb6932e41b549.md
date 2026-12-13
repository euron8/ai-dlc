<!-- reply 2026-12-12T22:04:45.248Z -->

**lead-time findings: the lead's own time in s325 and s326 against s323 and s324**

**Summary**
- The lead made 8,997 calls in s325 and 4,865 in s326, against 11,744 (s323) and 14,828 (s324). That is 900 and 486 calls per story (10 stories each), against 652 and 780.
- Lead model-generating time was 17.3 h in s325 and 8.9 h in s326, against 23.8 h and 28.9 h. Per story that is 1.73 h and 0.89 h. Tool time was 4.1 h and 2.3 h.
- Hosting the lead bought almost no latency. I applied the local per-call time fit to the s326 hosted calls' own output sizes, and they would have taken 4.82–4.87 h against 4.52 h actual (about 7% less). I applied the hosted fit to s325's 8,981 local calls, and they would have taken 16.92 h against 17.34 h (2.4% less).
- The hosted lead cost $221.7 for 2,700 calls (about $0.082 per call), or about $49 per hosted model-hour. Cache reads are $148.5 of that (67%).
- s326 was not a fully hosted lead. 2,143 calls, 44%, ran on local `qwen38flash`. The operator switched models inside sessions: local for implementation, sprint-review and the first half of deploy-validate, hosted for bug-investigation, gate-validation, retro and the rest.
- Most of the s326 drop is the missing planning steps. s325's planning steps were 3,722 calls and 7.37 model-hours. On the matched steps, s325 is 520 calls and 0.99 model-h per story, and s326 is 454 and 0.83 (-13% calls, -16% hours). The hosted/local split inside those steps cannot be separated from the sprint mix.
- On the same session and step (deploy-validate in `822ff83c`), local ran 8.0 s per call and hosted 7.8 s.
- The earlier claim that the local lead is "decode-bound at about 10 s per 1,000 output tokens" is only half right. The fit shows a fixed 4–5.6 s per call plus 2–6 s per 1,000 tokens. At the median of about 350 output tokens the fixed part dominates.
- 29% of s326's lead active time (6.8 h of 23.5 h) is idle-wait after turn ends. Only 14% of that (0.92 h) had no subagent running; s325 was 18% (1.37 h).
- The lead work a script could carry totals about 0.6 h and $14 of the hosted cost (the snapshot, `date` and wait-follow-up rows below) and, as an upper bound, the 3.6 h merge class. No single item is large.

**Method and controls**
- `lead_time.py` in `pipeline-efficiency-s317-s322/scripts/` reads its sprint EDGES from `extract.py`'s hand list. That list ends s324 at 2099, so its s324 row covers s324 through s326 (149.4 h active, 37,115 calls). Do not use that output for s324 onward. It is saved as `lead_time.out` (command: `python3 -I lead_time.py 14`) and was not used for any figure below.
- I rebuilt the b273 `steps/lead-time` pipeline (`build.py`, `lib.py`, `p1.py`) against this tree's `extract.py`. The window was `EXTRACT_WIN_END=2026-12-12T20:00:00Z` and the population is the pipeline bucket (units that ran a step).
- Control, s323 reproduces the b273 report exactly. `p1.py` gives 11,744 calls, 39.8 h active, 23.8 h model, 5.8 h tool and 135 compactions. The snapshot class is 1,255 calls and 3.57 h.
- Control, hosted dollars. `k.py` gives $221.7 at the 1-hour cache-write price and $202.3 at the 5-minute price. `roll_cachewrite.txt` gives lead $221.7 and $202.3.
- Instrument disagreement for the reconciler. s324 at this pin reads 14,828 calls and 28.9 model-h in my build, against the b273 report's 15,372 calls and 29.8 h. That is -544 calls (-3.5%), and s323 matches exactly.
- Two model-hour figures appear. The per-call figure (`p1.py`) is 17.34 h (s325) and 8.91 h (s326). Section 1 of `a.py` also counts model intervals that have no call, giving 18.09 h and 9.18 h.
- Dollars are API-list-equivalent at `roll.py` prices. s325's lead was local, so it has no API dollars. Its token-equivalent lead cost is $363 (`roll.txt`).

**1. Lead time per sprint** (`a.py` and `p1.py`, output in `lt/a.out` and `lt/p1.out`)

| | s323 | s324 | s325 | s326 |
|---|--:|--:|--:|--:|
| Calls | 11,744 | 14,828 | 8,997 | 4,865 |
| Calls per story | 652 | 780 | 900 | 486 |
| Model h (per-call) | 23.8 | 28.9 | 17.3 | 8.9 |
| Model h per story | 1.32 | 1.52 | 1.73 | 0.89 |
| Tool h | 5.8 | 9.4 | 4.1 | 2.3 |
| Idle-wait h (turn end to wake, ≤300 s) | 7.0 | 9.8 | 7.5 | 6.8 |
| Compactions | 135 | 89 | 52 | 40 |
| Compaction recovery h (class) | 1.88 | 1.37 | 0.82 | 0.48 |
| Median min between compactions | 18.6 | 26.5 | 37.5 | 42.0 |

- The compaction median in s326 is 231k tokens (hosted 368k, local 230k).
- Recovery is 0.72–0.95 min per compaction. In s326 that is about 4.2 recovery calls per compaction.

Active time (≤300 s intervals) splits as follows.
- **s325:** 33.2 h = model 18.1 (54%) + idle-wait 7.5 (22%) + tool 4.1 + harness 3.4 + wake 0.2.
- **s326:** 23.5 h = model 9.2 (39%) + idle-wait 6.8 (29%) + harness 5.1 (22%) + tool 2.3 (10%) + wake 0.1.
- **s326 harness time:** 3.9 h of the 5.1 h is intervals closed by a `queue-operation enqueue`. Most follow another queue record (`remove` 2.53 h, `enqueue` 0.61 h) or a `pr-link` record (0.39 h). No tool is in flight there (`q.py`). It is the same wake family as the idle-wait row and belongs with BL-538, which is not mine to re-measure.

Per step, calls / model h (`p1.py`):

| Step | s325 | s326 |
|---|---|---|
| gate-validation | 2,495 / 4.15 | 2,089 / 3.50 |
| implementation | 718 / 1.64 | 626 / 0.98 |
| deploy-validate | 620 / 1.09 | 585 / 1.33 |
| sprint-review | 264 / 0.50 | 836 / 1.76 |
| retro | 388 / 0.95 | 264 / 0.50 |
| handoff | 447 / 0.90 | 95 / 0.18 |
| bug-investigation | n/a | 313 / 0.55 |
| requirements, architecture, stories-test-strategy, carry-over | 3,722 / 7.37 together | none |

- s326 sprint-review is 836 calls, up from 264, and all of it ran on local `qwen38flash`.
- s325 handoff and route-fresh-start together are 609 calls. In s326 they are 127.

**2. Hosting the lead (natural experiment)** (`p1.py`, `a.py` section 2, `e.py`)

| Model, sprint | Calls | Mean s/call | Median s/call | Fit fixed s + s per 1k output |
|---|--:|--:|--:|---|
| opus, s326 | 1,909 | 5.3 | 2.4 | 2.4 + 6.8 |
| sonnet, s326 | 747 | 8.1 | 3.5 | 5.6 + 4.0 |
| `qwen38flash`, s326 | 2,143 | 7.3 | 3.5 | 5.6 + 2.0 |
| `deepseek41`, s325 | 4,700 | 6.9 | 4.0 | 4.1 + 6.0 |
| `qwen38flash`, s325 | 2,364 | 7.0 | 3.6 | 5.2 + 2.4 |
| `qwen4a3b` (both variants), s325 | 1,917 | 7.0 | 5.5 | 4.6 + 3.4 |

- Opus has the lowest fixed cost per call (2.4 s) but a slower decode slope than local `qwen38flash` (6.8 against 2.0 s per 1,000 tokens).
- Sonnet ran at a mean context of 315k tokens, and was slower than opus per call.
- Same-step comparison in gate-validation: s326 opus 5.2 s per call (398 output tokens per call), s325 `deepseek41` 5.9 s (373).
- Within-session A/B, session `822ff83c` (a single deploy-validate and retro run, not the whole step):

| Run | Calls | s/call | Output tokens/call | Mean context |
|---|--:|--:|--:|--:|
| Local, 14:53–17:11 | 476 | 8.0 | 1,006 | 158k |
| Hosted, 17:11–19:46 | 436 | 7.8 | 639 | 257k |

- The hosted run covers retro 264 calls, gate-validation 116 and deploy-validate 40.
- Counterfactual dollars. Hosting all of s325's lead at s326's $0.082 per call would be about $738. It would save about 0.4 h of generation time, roughly $1,700 per hour saved. This is an estimate from regression fits (UPPER BOUND on the saving), not a measurement.
- Where the $221.7 went (`k.py`):
  - **By activity:** Bash $128.4 (1,561 calls), text-only $39.3, Read $25.4, Agent $12.1.
  - **By step:** gate-validation $136.4, implementation $27.9, bug-investigation $21.0, retro $16.9, deploy-validate $8.5.
  - **By token type:** cache-read $148.5, cache-write $51.9, output $21.3.
  - **Post-compaction calls:** $0.236 per call, against about $0.08 for the rest. That is $13.9 on 59 calls, about $0.87 per hosted compaction (16 of them).
- Context above 200k tokens accounts for $46.1 of cache-read cost on 2,160 hosted calls. Hosted sessions compact at about 367k tokens against 230k local.

**3. Lead tool execution** (`o.py` and `lt/tools.csv`)
- Tool-execution time excluding operator waits and `Yield` was 3.73 h in s325 and 1.90 h in s326. Advisor consults are the largest: 143 calls (0.84 h) and 37 calls (0.22 h), at about 21 s each. They are hook-required, not scriptable.
- Next in s326: `git push` 10 calls at 60 s each (0.17 h), `python3 -` 62 calls (0.16 h), `Agent` 169 calls (0.16 h), `snapshot-update.sh` 287 calls (0.15 h). In s325: `until` loops 36 calls at 47 s each (0.47 h), `git push` 32 calls (0.28 h).
- By tool latency: `Bash` averages 1.8 s (s325) and 2.1 s (s326); `Agent` averages 5.5 s and 3.3 s.

**4. Where the calls went** (`a.py` sections 4 and 4b)

By class, calls and active h:

| Class | s325 | s326 |
|---|---|---|
| other | 5,303 / 15.4 | 2,134 / 9.2 |
| merge | 1,272 / 2.7 | 1,373 / 3.6 |
| snapshot | 1,070 / 3.2 | 493 / 1.35 |
| dispatch | 289 / 1.2 | 196 / 0.8 |
| gate-run | 336 / 1.0 | 237 / 0.8 |
| step-reread | 394 / 0.9 | 221 / 0.3 |
| compaction-recovery | 246 / 0.8 | 168 / 0.5 |
| repair | 87 / 0.3 | 43 / 0.3 |

The "merge" class is the lead reading paths a subagent was told to write (`extract.py`'s `merge_hit`). Its time went up in s326 despite half the calls overall.

By activity (first tool of the call), calls:

| Activity | s325 | s326 |
|---|--:|--:|
| Bash | 4,641 | 2,914 |
| Read | 1,509 | 674 |
| text-only | 640 | 698 |
| `ctx_execute` | 658 | 115 |
| Agent | 262 | 169 |
| advisor | 143 | 37 |
| `ListAgents` | 585 | 1 |
| Edit | 186 | 40 |

- Bash families in s326 (`g.py`): grep 560, snapshot-update.sh 287, sed 236, cat 189, wait-for-deliverable.sh 184, ls 143.
- Calls that follow a text-only turn (s326): 223 text-only after text-only, 126 `wait-for-deliverable.sh` followed by a text-only turn, 99 `snapshot-update.sh` followed by a text-only turn.

**5. Script-carriable lead work** (UPPER BOUND unless noted; hosted $ at the s326 rate per call from `k.py`)

All rows are s326 unless marked s325. s325 dollars are $0 API.

| # | Item | s325 h | s326 h | s326 $ | Source |
|---|---|--:|--:|--:|---|
| 1 | `snapshot-update.sh` calls issued back-to-back (second call of a pair): s325 307 calls, s326 81 | 0.80 | 0.24 | 6.6 | `d.py` |
| 2 | Hook-owned state writes (`--set context_reminders_sent` 33 calls and `--set last_red_fire_tokens` 25 calls) | 0.20 | 0.25 | 4.8 | `d.py` |
| 3 | Lead `date` calls (s325 70, s326 37) | 0.14 | 0.07 | 3.0 | `g.py` |
| 4 | Text-only turns after a `wait-for-deliverable.sh` (138 / 126) | n/m | 0.10 | 8.7 | `g.py`, model time only |
| 5 | Whole merge class | 2.68 | 3.56 | 57.2 measured on 745 hosted calls | `a.py`, `k.py` |

- Rows 1–3 overlap, so the combined figure is below the sum. The three together are about 0.55 h and $14.4 for s326.
- The merge class is an upper bound, not a recommendation. A script digest would replace the greps, seds and cats the lead runs on subagent output (`m.py`):
  - **gate-log** 77 calls, 0.45 h (5.8 s per call, the slowest target);
  - **stories and planning artifacts** 373 calls, 0.84 h;
  - **pending escalations** 102 calls, 0.27 h;
  - **review shards** 134 calls, 0.34 h;
  - **implementation artifacts** 135 calls, 0.33 h.
- Snapshot class in s326: 493 calls, 1.35 h, $27.7 on 297 hosted calls. In s325: 1,070 calls, 3.24 h.
- Compaction recovery in s326: 0.48 h, $13.9. The postcompact digest is already built.

Checked, not an opportunity:
- Identical Reads (same file, offset and limit) repeated within one compaction epoch are 58 of 1,435 (s325) and 16 of 606 (s326). That is 0.07 h and 0.02 h (`m.py`). The positive control is those same non-zero counts.
- Reads of the skill tree (steps, digest, checks) fell from 708 calls (1.85 h) to 402 calls (0.72 h) (`i.py`).

**BL-538 cross-reference.** The brief gives idle wakes of 28% (152/538) in s325 and 55% (230/417) in s326. I measure idle-wait as 22% and 29% of active time and did not redo the wake counts. The two use different units.

**BLOCKER / DEFECT / NOTE**
- **DEFECT (instrument):** `lead_time.py` carries a stale hand-written EDGES list. Its s324 row runs to 2099 and mixes s324, s325 and s326. Any reader using it for s324 or later is wrong.
- **DEFECT (reconciler):** s324 does not reproduce at this pin: 14,828 calls and 28.9 h, against 15,372 and 29.8 h in the b273 report.
- **NOTE:** The "decode-bound" statement in the s324 findings needs the fixed-cost-plus-slope correction above. Local calls carry about 4–5.6 s fixed.
- **NOTE:** The s326 lead hours fall is mostly the absence of planning steps (3,722 calls, 7.37 h in s325). Hosting is not shown to have caused it.
- **NOTE:** Within s326, local `qwen38flash` compacted once per 90 calls (24 compactions on 2,165 calls). Hosted compacted once per 169 calls (16 on 2,700), and s325 once per 173.

**Not measured, and whether it was available**
- Quality or accuracy effects of the hosted lead, such as fewer repair rounds. Not separable from the sprint mix. It was partly available through gate and repair rates, and I did not take them.
- Why the operator switched models inside sessions. No transcript text states a reason. I searched the model-run boundaries only, not the prompts.
- Story count per sprint for s323 and s324 (18 and 19) is carried from the b273 report, not re-derived.
- The real hosted cost of compaction summaries. The summary generation call is not a separate record in the data.
- Hosted-lead dollars under the 5-minute cache-write price per item. The total is $202.3 (`k.py`); the per-item figures use the 1-hour price.
- What the queue-operation intervals are waiting on. Available by joining queue records to notification text. I left it to BL-538's owner.

Scratch directory: `/private/tmp/claude-501/s/585330788598/scratchpad/lead-time.sYSPxB/lt/` (scripts above, outputs `p1.out`, `a.out`, `b.out`, and `README.txt` one level up).
