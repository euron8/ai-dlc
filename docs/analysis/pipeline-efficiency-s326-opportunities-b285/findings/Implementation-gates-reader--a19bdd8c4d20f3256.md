<!-- reply 2026-12-12T22:05:00.206Z -->

Gate wall clock per story fell sharply in s325 and s326. The s324 pattern of clean stories waiting about 44 h for gate 3 did not recur, and lead calls inside gate validation fell. Two things hold in s326 that are not engine fixes: its lead was hosted (opus and sonnet, not local), and 9 of its 10 stories went through gates. Dollars per gated story fell in s325 and were flat in s326. The extension-check "lead rows" at gate 3 are now the largest identifiable gate cost nobody has scripted.

## Summary

- **Gate 3 queue (s324 44 h).** I reproduced it on s324 as a control: 1-1, 2-1, 5-1 and 5-6 each waited 2,613–2,713 min from last review seat to first gate-3 seat. In s325 the worst wait was 55 min and the median 8. In s326 the worst was 164 min (1-9) and the median 3.
- **Handoff to gate-3 end per story (median / mean):**

  | Sprint | Median min | Mean min |
  |---|---|---|
  | s324 | 835 | 1,548 |
  | s325 | 144 | 407 |
  | s326 | 81 | 118 |

  The s325 mean is one stall: story 3-3 sat behind an operator ask. A 1,489-min window around it holds 1,031 min of operator wait.
- **Lead time in gate validation.** Lead calls and active minutes in the implementation label fell from 5,097 calls and 1,226 min in s324 to 981 calls and 279 min in s325, and 1,291 calls and 421 min in s326. In s326 the lead ran hosted models; in s325 and s324 it ran local ones.
- **Gate dollars per gated story, at the 1h cache-write rate:**

  | Sprint | Gated stories | Gate $ per story |
  |---|---|---|
  | s324 | 19 | $11.35 |
  | s325 | 10 | $6.88 |
  | s326 | 9 | $10.33 |

  s326's 4.3 gate-1 passes and 3.1 gate-2 passes per story on the index-build stories explain its level (table below).
- **0.1271.0 ("every gate closes through the gate program").** It engaged: `gate-run.sh close` ran 87 / 62 / 46 times in s324 / s325 / s326, and `gate-checkpoint.sh close` was never called by hand (control below).
- **Later gate releases engaged.** Check 22 moved to a script (0.1296.0): 20 waived rows in s324, 0 in s325 and s326. Checks 7 and 19m dropped off the adjudicator's list, so the worklist went from 13 rows to 11. The s324 dispatch-guard shard parse bug (`ai-dlc-dispatch-guard.sh:1693` now compares the first token) produced 0 refusals of that class in s325 and s326, against 18 QA refusals in s324.
- **New cost.** The s326 lead delegated the gate-3 extension-check "lead rows" to analyst seats: 9 seats, $24.4, 115 agent-minutes. In s324 and s325 those rows were recorded by hand (109 and 77 `gate-checkpoint.sh record` calls; 51 in s326).
- **Wall-clock outlier (s325).** A `render-brief.sh` charset bug blocked story 3-3's gate 1. It stalled the lead and 1-3 behind an operator ask until the 0.1331.0 pull. It is fixed.

## A. What the steps are told to do

The four files all grew since 0.1281.0, the release s324's reader measured:

| File (`core/skills/ai-dlc/steps/`) | 0.1281.0 lines / bytes | Now lines / bytes | Code fences now |
|---|---|---|---|
| `implementation.md` | 749 / 56,858 | 791 / 61,049 | 0 |
| `gate-validation.md` | 3,589 / 249,710 | 3,673 / 260,108 | 8 |
| `_gate-procedures.md` | 1,840 / 156,079 | 1,911 / 168,165 | 10 |
| `_dispatch-protocol.md` | 352 / 22,250 | 379 / 24,084 | 0 |
| Total | 484,897 | 513,406 | |

The total is +28,509 B (+5.9%). Sizes come from `git show <sha>:<path> | wc -lc`.

Anchors in `implementation.md`:
- Orchestrate: `:266`.
- "One call per gate transition": `:305`.
- Gate-1 partition fan-out: `:381`.
- Record-only re-review route: `:454`.
- DAR-fold preflight: `:501`.
- "Gates 1 and 2 together": `:515`.
- "Gate 3 once gates 1 and 2 have passed": `:520`.
- GATE1-SKIP: `:568`.
- GATE2-SKIP: `:576`.
- All Gates Passed: `:774`.

Anchors in `gate-validation.md`:
- Gate manifest: `:13`.
- Checks 1–37, H1 and H2: `:219–2624`.
- Check 22: `:1835`.
- Check 22r: `:2162`.
- Check 19m: `:1720`.
- Core checks all run through `gate-run.sh arms` against `gates/*.arms`. `implementation-g3.arms` has script rows (2a, 2c, 4, 5, 7, 16, 19m, 25, H2), judgment rows (1, 2, 3, 5j, 6, 8, 9, 10, 11, 11a, 22r) and lead rows (12–15, H1).

Consumer side:
- `/Users/n8/git/graph/.claude/skills/ai-dlc/extensions/checks/` has four files with 0 `GATE_ARM` lines (`grep -c`), so every extension check is a lead row.
- Overrides present: `steps__gate-validation__check-20.md` and `check-5.md`.

What a script could carry:
- Mostly all of it. At gate 3 the judgment worklist is 11 rows, and 7 of those 11 rows never failed in s325 and s326 (checks 2, 5j, 8, 9, 10, 11, 11a).
- The extension lead rows are policy text for a script row. Their only judgment is the SKIP clause. 0.1340.0 requires the clause to be cited.

Installed engine for the gates (graph pull commits, `git log --all`, local time EST):
- s325 gates ran on 0.1330.0 (installed 12-04 19:35Z). 1-3's pass 2 ran after 0.1331.0 (12-05 15:27Z). 3-3's later passes ran on 0.1332.0, with 0.1337.0 arriving 12-06 08:15Z.
- s326's gates ran entirely on 0.1337.0. No later pull appears in the graph log, so 0.1338.0–0.1342.0 were not installed for s326.

## B. Per-story times and seats (`tl2.py`, `tl324.py`, `usd.py`, `pass.py`)

Controls:
- `tl324.py` reproduces the s324 44 h queue for 1-1, 2-1, 5-1 and 5-6.
- `usd.py` recomputes 1h dollars equal to `spawns.usd` for all three sprints.
- `pass.py` reproduces s324's 23 gate-3 plans (1.21 per story).
- s324 gate-1 and gate-2 passes read 1.95 and 2.37 on plan files, against 1.84 and 2.26 in the s324 report, which used a different file definition.

Handoff is the first pre-reviewer or review seat. Intervals include operator wait and rework time.

| | s324 (19 stories) | s325 (10) | s326 (9 gated, plus 1-3 held) |
|---|---|---|---|
| Gate-1 / gate-2 / gate-3 passes per story | 1.95 / 2.37 / 1.21 | 1.50 / 1.70 / 1.40 | 2.56 / 3.11 / 1.44 |
| Seats g1 / g2 / g3 / pre | 88 / 109 / 35 / 24 | 33 / 29 / 14 / 5 | 28 / 38 / 14 / 17 |
| Gate $ at 1h rate (5m rate) | $215.6 ($183.5) | $68.8 ($59.4) | $93.0 ($79.4) |
| Last review end to first gate-3 start, median / sum min | 63 / 13,802 | 8 / 161 | 3 / 210 |
| Gate-3 seat span per story, median / max min | 12 / 1,101 | 4 / 98 | 8 / 266 |
| Gate-3 end to closing writer end, median min | 5 | 12 | 7 |
| Adjudicator seats; mean $ per seat | 35; $1.43 | 14; $1.22 | 14; $1.09 |

Story-level notes:
- **s325 3-3:** 11 gate-1 seats, 15 gate-2 seats, 3 gate-3 passes, $17.9.
- **s326 1-6:** 6 gate-1 and 17 gate-2 seats, $29.3.
- **s326 1-10:** $18.2.
- **s326 1-9:** gate-3 pass 1 at 16:05Z, then a 22r FAIL. The lead was authoring 1-10 and firing live ops; the 164 min window holds 82 lead-active and 77 operator-wait min.
- **Gate-3 serialisation (rule at `implementation.md:523–525`):**
  - s325's successive gate-3 seats were separated by 8.0, 8.2, 7.0, 7.3, 4.3, 5.1, 1.7, 5.9 and 7.5 min. That is a lead overhead of about 6 min on a 5 min seat.
  - s326 gaps ran 1.2 to 109 min, set by the lead's other work.

Lead cost inside the gate label `gate-validation[implementation]`, from `steps.csv`:

| | s323 | s324 | s325 | s326 |
|---|---|---|---|---|
| Elapsed h (operator-wait h) | 10.5 (0.3) | 52.4 (29.0) | 14.7 (9.7) | 11.9 (4.1) |
| Active h | 9.7 | 20.4 | 4.6 | 7.0 |
| Lead calls | 2,876 | 5,097 | 981 | 1,291 |
| Compactions | 42 | 32 | 5 | 7 |
| Calls / active min per gated story | 160 / 32 | 268 / 64.5 | 98 / 27.9 | 143 / 46.8 |
| Lead model | qwen38flash | deepseek41 + qwen38flash | deepseek41 + qwen4a3b | opus 1,056, sonnet 201 |

- Per-story figures in the table divide by 19 / 10 / 9 stories for s324 / s325 / s326. The s323 figure carries over from the s324 report.
- Hosted lead dollars in that label for s326: $88.36 opus plus $20.22 sonnet. The earlier sprints' lead was local ($0).
- s324 calls read 5,097 here against 4,928 in the s324 report: a different instrument at this pin.
- Share of all lead calls that sit in gate-validation labels (`share.py`):

  | Sprint | Share of lead calls |
  |---|---|
  | s323 | 29% |
  | s324 | 32% |
  | s325 | 21% |
  | s326 | 41% |

  s326's share is high because it had no planning steps and 5,127 lead calls in total.
- Lead class minutes in the gate-3 label (`cls.py`):

  | Class | s324 | s325 | s326 |
  |---|---|---|---|
  | `other` | 613 | 105 | 123 |
  | `merge` | 157 | 22 | 45 |
  | `idle-wait` | 136 | 86 | 175 |
  | `snapshot` | 107 | 19 | 25 |
  | `gate-run` | 83 | 24 | 24 |

  In s326 `idle-wait` includes AskUserQuestion latency: 15 asks, 247 min, nearly all live-ops decisions on the index builds (1.4, 1.5, 1.6, 1.7, 1.8, 1.9, 1.10).
- Advisor calls over the whole sprint were 507 / 211 / 45 for s324 / s325 / s326. A loose search for advisor-gate denials on gate commands found 32 / 25 / 9. Treat that as a ceiling, since the pattern is loose.
- s325 architecture gate: 432 `ListAgents` polls in that label out of 1,199 lead calls. The whole-sprint count of `ListAgents` is 5 / 588 / 1 for s324 / s325 / s326, so this is a one-sprint local-model behaviour.

Other gates (`nv.py`, `vd.py`):

| | s324 | s325 | s326 |
|---|---|---|---|
| Lead active min: architecture / carry-over / stories / retro / sprint-review / bug-investigation | 41 / 61 / 46 / 22 / 46 / – | 140 / 23 / 42 / 15 / – / – | – / – / – / 32 / 81 / 37 |
| Non-implementation nonce-to-verdict minutes | 179 | 110 | 29 |

- s325's sprint review has no `gate-validation[sprint-review]` label in `steps.csv`; its single nonce took 10 min.
- s326 had no planning gates.
- Check 29 (spec kernel) still fails planning gates: 5 times in s324, 3 times in s325, plus Check 3 once in s325.
- s326's sprint review used 8-way sharded adjudication: 16 seats over 2 nonces, $4.7 in total.

## C and E. What the gates produced and caught

Gate-3 verdict files and rows (`vd.py`, `cf.py`):

| | s324 | s325 | s326 |
|---|---|---|---|
| Verdict files | 28 | 13 | 16 |
| Rows per file | 13 | 11 | 11 |
| Non-PASS rows | 10 FAIL + 20 FAIL_WAIVED | 2 FAIL | 2 FAIL |

- FAIL rows by check: s324 had checks 5 ×5, 9 ×2, 6 ×2 and 1; s325 had 1 and 6; s326 had 3 and 22r.
- Gate-3 catches that earned their seat:
  - s325 1-1, Check 1: QA never judged the reworked tree, so QA re-ran.
  - s326 1-8, Check 3: the rework edited text inside the LOCKED_REQUIREMENTS block. This is the only catch that needs Check 3 as judgment.
  - s326 1-9, Check 22r: story frontmatter carried no routing tag.
  - s325 1-?, Check 6: the Production Integrity Tests section was missing for a deployable story.
- Gate-1 CODE findings (shipped code changed): s325 1-3 (two findings, one a silent exception swallow) and 3-3 (three findings). s326 1-4 pass 2 (allow-list literals) and 1-6 pass 2 (Check 3b fails a correct release). s324 had a single gate-1 shipped-code catch in 19 stories.
- `fd.py` counted pass-1 Class lines by class:

  | Sprint | Gate | CODE | TEST | EVIDENCE | BOOKKEEPING |
  |---|---|---|---|---|---|
  | s325 | gate 1 | 2 | 1 | 4 | 0 |
  | s325 | gate 2 | 0 | 0 | 3 | 0 |
  | s326 | gate 1 | 0 | 5 | 1 | 3 |
  | s326 | gate 2 | 0 | 2 | 1 | 2 |

  Counting every pass, s325 and s326 each had 2 CODE-class gate-1 findings. Gate-2 verdict parsing was incomplete, so read these as indicative.
- Gate-transition refusals (`gt2.py`, executed calls whose result carries REFUSED):

  | Sprint | Refused / calls | Main classes |
  |---|---|---|
  | s324 | 23 of 189 | dar-fold 13 |
  | s325 | 38 of 120 | snapshot budget 14 (6,600-token ceiling), dar-fold 10, handoff-evidence 3 |
  | s326 | 2 of 84 | dar-fold 1, snapshot budget 1 |

- Dispatch-guard refusals (`rf.py`):

  | Sprint | Refused / Agent calls | Gate-role refusals |
  |---|---|---|
  | s324 | 142 / 1,394 | qa and code-reviewer plan/story refusals: 18 + 16 + 8 + 4 + 4 |
  | s325 | 56 / 968 | 10, "no line of its plan" |
  | s326 | 42 / 480 | 20, no `Deliverable:` line (10 qa, 10 code-reviewer-escalated), plus 2 gate-adjudicator |

Who reads the products:
- The verdict files are read by Check 26 through `gate-run.sh close`.
- The plan files are read by the dispatch guard. The set-aside plans `*.plan.<nonce>` are read by nothing; there are 2 in each of s325 and s326.
- The analyst lead-row files (for example `_bmad-output/planning-artifacts/s326/gate-lead-rows-*.md`) are written by a seat and then recorded by the lead through `gate-checkpoint.sh record`.

Engagement of the gate program (`gc.py`, `rec.py`, executed Bash calls):

| Command | s324 | s325 | s326 |
|---|---|---|---|
| `gate-run.sh close` | 87 | 62 | 46 |
| `gate-checkpoint.sh … record` (one row per call) | 109 | 77 | 51 |

- `gate-checkpoint.sh close` ran 0 times in all three sprints.
- The control for that zero is the `record` pattern in the same invocation, which returns non-zero.
- Gate 3 is minted through `gate-transition.sh`, not by hand. The hand-mint pattern appeared 5 times in s324 and 0 times in s325 and s326.

## F. Verdicts per part, with hours and dollars

- **DEFECT, gate-3 lead rows delegated to analyst seats.** KEEP the work, SCRIPT it.
  - Cost: 9 seats, $24.4 at the 1h rate, 115 agent-minutes in s326. At the 5m rate the figure is below $24.4 (about $20.7 on the gate-seat ratio 0.85). The same rows were hand-recorded in s324 (109 calls) and s325 (77 calls).
  - Each of the 9 seats sits between the adjudicator and the close for 7–21 min, on a serial chain.
  - Change: give the consumer extension checks `GATE_ARM` rows, or add a default row type so `gate-run.sh arms` records them. The lines are in graph's `extensions/checks/*.md`. The engine side is in `implementation-g3.arms`.
  - Removed: UPPER BOUND, s326 about 2 h of chain time and $24.4; s325 about 1 h of lead-active time.
- **NOTE, gate-3 serial rule** (`implementation.md:523–525`). In s325 the nine gate-3 passes took 109 min for 5-min seats. UPPER BOUND about 1.5 h of wall if the rule were lifted and the stories were on the binding chain. $0 dollars.
- **NOTE, held story 1-3 in s326.** It had no review or QA file. It failed sprint-review Check 1 (one FAIL, then FAIL_WAIVED on the re-run) and retro Check 1. It also added two operator asks (12-12 10:46Z and 18:47Z). An engine declaration for a held story would drop one sprint-review nonce and one retro round, UPPER BOUND about 25 min of gate time plus the asks.
- **NOTE, `ListAgents` polling in s325.** 432 calls in the architecture gate. UPPER BOUND about 50 min of lead-active time (432 of 1,199 calls times 140 min). $0 hosted, because the lead was local. Evidence: tool counts only; I did not read why.
- **NOTE, repeated planning-gate FAIL on Check 29.** 3 of 5 s325 planning nonces, plus 5 of 6 in s324. UPPER BOUND about 40 min and $4.4 for s325 (3/5 of the $7.3 adjudicator spend).
- **NOTE, missing `Deliverable:` line in gate briefs** (20 seats, s326). Each costs one re-dispatch turn. The hosted lead hand-writes briefs. Engine: `render-brief.sh` renders the line.
- **NOTE, 8-way sprint-review sharding.** Each nonce used 8 seats at $0.2–0.5 against about $1.4 for a single seat. UPPER BOUND $1.9 for both s326 nonces.
- **KEEP, Check 3 as judgment.** The 1-8 catch is the instance.
- **KEEP, gate 1 and 2.** CODE catches in both new sprints, 2 each, against 1 in s324.

## G. Smallest version that keeps every earned catch

- Script the extension lead rows and the SKIP clauses (item above). Hold the judgment worklist at the 11 rows.
- Keep one adjudicator seat per gate-3 pass (seat span median 4–8 min).
- Let a held story declare itself so sprint-review and retro Check 1 do not fail on it.

## H. Not measured, and whether it was available

- BL-809/812, BL-972 and BL-1186/1189/1190 readings: ai-dlc-32's. I did not take them.
- Time between gate events excludes nothing: durations are wall between seats, not monotone-clock. I split only the stalled windows with `win.py`. Splitting the rest by monotone clock was available.
- Gate-2 verdict parsing was incomplete (some pass-1 files read "?"). Finding severity per file was available but not tallied.
- Role files, graph `qa-domain.md`, `code-reviewer-domain.md` and the `bug-class-sweep` override were not read. They were available.
- The advisor and steering denial counts use loose patterns. The text of each denial was available but not read.
- Whether the s326 hosted lead is why call counts fell (against the s325 local lead) is confounded; I did not isolate it.

## Scripts

All in `/private/tmp/claude-501/s/585330788598/scratchpad/gates.FKzh8q/`, with `README.txt` there:
- Timeline: `tl2.py`, `tl324.py`, `win.py`, `asks.py`.
- Seats and dollars: `usd.py`, `a1.py`, `an.py`.
- Passes and verdicts: `pass.py`, `vd.py`, `fl.py`, `cf.py`, `nv.py`.
- Gate-script calls, refusals, hand records and advisor: `gc.py`, `gt2.py`, `rec.py`, `rf.py`, `den.py`.
- Lead label time and tools: `a3.py`, `cls.py`, `mdl.py`, `tc.py`, `la.py`, `share.py`.
