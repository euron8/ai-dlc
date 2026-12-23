<!-- reply 2026-12-23T06:47:58.104Z -->

**Plain-language summary**
- The lead ran entirely on local models in s327 and was active for 24.1 h. It was generating text for 13.8 h of that, and 11.1 h of the generating (81%) happened with no agent working, against 66% in s325. The lead's own pace now sets much of the wall clock.
- The biggest time sinks are reading review and repair records (2.7 h), record bookkeeping (3.0 h), refused calls and their repair (up to 2.3 h) and compactions (74, about 2 h). These figures overlap, so do not add them.
- Two earlier fixes worked in s327: `ListAgents` polling fell from 588 calls (s325) to 4, and no 300 s gate hold occurred.
- DEFECT in our own cost tool: it leaves s327's main lead model out. The lead's token-equivalent cost is $418, not $28.

All s327 pipeline steps ran engine 0.1350.0. The pin is 2026-12-23T06:00Z. Scripts and outputs are in `/private/tmp/claude-501/s/993211726063/scratchpad/leadtime.BJ0yNZ/` (`README.txt` indexes them). "Dollars" below are token-equivalent at about $0.047 per lead call ($418 / 8,839). Actual API cost of the local lead is $0.

## DEFECT: `roll.py` omits local model families
`docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py:38` `LOCAL` lacks `qwen38flash-m5max`, `qwen4a3b` and `qwen4a3b-8bit`. I added them in a copy (`rollx/roll.py`, output `roll_fixed.txt`).

| | token-eq total | lead |
|---|---|---|
| s327, `roll.txt` | $731 | $28 |
| s327, fixed | $1,120 | $418 |
| s325, `roll.txt` | $951 | $218 |
| s325, fixed | $1,016 | $283 |

Every reader using `roll.txt` is affected.

## 1. Models and time split (`p1.py`, `model.py`, `split.py`)
- The pipeline lead made 8,839 calls: `qwen38flash-m5max` 8,257 and `deepseek41` 576, plus 6 synthetic.
- There were no hosted pipeline-lead calls (control: s326 had 1,946 opus calls). The opus and sonnet calls on s327's "pre-step" rows are outside this population.

| | qwen m5max | deepseek41 |
|---|---|---|
| Mean / median context | 164k / 165k | 199k / 186k |
| Output tokens per call, mean / median | 798 / 400 | 456 / 285 |
| Seconds per call, mean / median / p90 | 5.3 / 2.8 / 12.2 | 5.2 / 3.4 / 11.8 |
| Output tokens per second | 150 | 88 |

- Latency does not rise with uncached input in the range that matters (median 2.9 s at 500 tokens or less, 3.1 s at 2,000 or less).
- Median seconds rise slowly with output size: 2.0 s at about 170 tokens, 6.8 s at about 4,700. Fewer calls is therefore a surer lever than shorter output.

Lead-active hours (intervals of 300 s or less):

| | s327 | of which no agent running | s325 |
|---|---|---|---|
| Model generating | 13.78 | 11.13 | 18.09 |
| Tools | 3.50 | 2.91 | 4.06 |
| Idle wait on agents | 4.39 | 0.23 | 7.47 |
| Harness and wake | 2.39 | 1.07 | 3.55 |
| Total | 24.07 | | 33.16 |

Matched planning steps (carry-over, requirements, architecture, stories, without gate-validation):
- s327: 7,795 calls, 11.64 model-h, 14 stories, stories still open.
- s325: 3,847 calls, 7.67 model-h, 10 stories.
- By step (calls, s325 → s327): requirements 1,136 → 2,898; stories 1,202 → 2,695; architecture 1,185 → 1,440; carry-over 324 → 762.
- s327 had far more adversarial passes, so this is not a like-for-like efficiency comparison.

## 2. Where the generating time goes (`classify.py`, `fix.py`)
Each call is classed by its first tool. Text-only turns take the preceding class. Model hours sum to 13.1; the rest of the 13.8 is in compaction-recovery intervals and intervals with no call.

| Activity | Calls | Model h | Tool h | Harness h | $ |
|---|---|---|---|---|---|
| (b) reading deliverables and subject | 3,047 | 4.76 | 0.54 | 0.44 | 144 |
| (d) record bookkeeping | 1,237 | 1.55 | 0.67 | 0.80 | 58 |
| (c) joins, merges, validators, gates | 847 | 1.33 | 0.51 | 0.25 | 40 |
| (a) dispatch and briefs | 748 | 1.28 | 0.21 | 0.13 | 35 |
| (i) push candidates and engine diagnosis | 570 | 1.00 | 0.18 | 0.09 | 27 |
| (h) lead-authored edits | 332 | 0.63 | 0.04 | 0.06 | 16 |
| reading step, role and skill prose | 505 | 0.57 | 0.03 | 0.10 | 24 |
| advisor | 142 | 0.38 | 0.82 | 0.02 | 7 |
| wait and poll | 319 | 0.37 | 0.03 | 0.18 | 15 |
| (g) operator | 32 | 0.12 | 0.14 | 0 | 2 |
| pause flag | 142 | 0.13 | 0.01 | 0.01 | 7 |
| git, search for cut output, other | 553 | 0.87 | 0.27 | 0.18 | 26 |
| (f) post-compaction calls outside the recovery intervals | 365 | 0.13 | 0.04 | 0.02 | 17 |

Class (b) is not all deliverables (`bsub.py`; hours include tool and harness time):

| Subject | Calls | Hours |
|---|---|---|
| Finding and repair records (adversarial, repair, resolution, party, elicitation) | 1,326 | 2.71 |
| PRD, architecture, stories, SPEC | 760 | 1.42 |
| Other `_bmad-output` | 413 | 0.62 |
| Round and shard listings | 220 | 0.35 |
| Agent `.output` files | 208 | 0.22 |

By step, the largest classes (hours) were:
- Requirements: reading 1.74, refusals 0.73, text-only after bookkeeping and others 0.71.
- Stories: reading 1.58, refusals 0.76.
- Architecture: reading 0.86, refusals 0.36.
- Full table: `classify.out`.

### (e) Refusals and repair
1,184 calls, 2.34 h, $56. This is an upper bound: it counts each refused call plus the calls up to that tool's or script's next success, capped at 12.

| Source | Calls | Hours |
|---|---|---|
| Post-compact recovery hook | 289 | 0.34 |
| Failed Bash commands | 100 | 0.23 |
| `snapshot-update.sh` | 148 | 0.21 |
| `join-remediator-shards.sh` | 109 | 0.16 |
| `merge-adversarial-shards.sh` | 50 | 0.15 |
| Heredoc on bash 3.2 | 45 | 0.14 |
| Dispatch guard, no Deliverable line | 44 | 0.11 |
| Snapshot write guard | 40 | 0.10 |
| Ask-shape hook | 29 | 0.09 |

- **Dispatch guard (DEFECT):** 71 refused `Agent` calls (60 adversary), in 19 lead messages, mostly Dec 13 and 15.
  - The lead sent stubs such as "Read X.brief and do exactly what it says". The guard expands only a `Brief:` line (`core/hooks/ai-dlc-dispatch-guard.sh:405-420`). Of the 16 stubs matching that form, 15 pointed at briefs that did have a `Deliverable:` line.
  - Cause: `gen-round-briefs.sh` prints ready dispatch prompts for party rounds (lines 459-469) but not for other rounds (lines 902-903). This still holds at 0.1368.0.
- **Recovery hook:** 156 refused results in 133 messages. 85 demanded the snapshot read first, 23 the step read second, and 21 refused an unbounded snapshot read.
- **Snapshot:** 503 `snapshot-update.sh` calls. There were 61 script refusals: budget 13, stamp 13, unknown argument 11, existing row 7, row shape 5, other 12. 71 were `--help` calls.

### Engine source and `--help` reading (cuts across a, c, d and i)
718 messages (8.1% of calls), 1.16 h, $34. That is 157 `--help` calls, 147 file reads and 414 greps or seds of scripts and hooks. s325 was 3.4% and 0.57 h; s326 3.4%.

## 3. Compactions (`p1.py`, `comp.py`, `waste.py`, `fix.py`)

| | s325 | s327 |
|---|---|---|
| Compactions | 52 | 74 (73 automatic) |
| Median minutes apart | 37.5 | 22.2 |
| Calls per compaction | 173 | 119 |
| Median tokens before / after | 239k / 54k | 232k / 40k |
| Recovery class hours | 0.82 | 0.79 |

- **Cost in s327:** recovery takes a median 46 s and 8.9 calls per compaction (1.08 h in all). The compaction step itself took 0.87 h.
- **Recovery reads per compaction:** about 69 KB, of which snapshot 27.8 KB and post-compact digest 22.7 KB.
- **What fills the context** (fit of context growth per call, 8,181 qwen call pairs): tool results about 39%, retained thinking about 38%, everything else 23%. Retained thinking is a property of how the local server keeps history, not an engine file.
- **Reads:** 1,744 successful, 11.90 MB over 389 files. 6.46 MB is step, skill and rule prose. context-mode cut or denied 16.

Top 20 files by bytes (KB / reads):

| File | KB | Reads |
|---|---|---|
| `pipeline-snapshot.md` | 2,183 | 201 |
| `postcompact-digest.md` | 1,749 | 139 |
| `steps/gate-validation.md` | 1,135 | 78 |
| `_gate-procedures.md` | 829 | 85 |
| `steps/requirements.md` | 606 | 76 |
| `steps/architecture.md` | 513 | 48 |
| `gate-validation-domain.md` | 413 | 17 |
| `steps/stories-test-strategy.md` | 392 | 85 |
| `prd.md` | 358 | 23 |
| `steps/carry-over-evaluation.md` | 267 | 31 |
| `validate-adversarial-convergence.sh` | 197 | 41 |
| `escalations/pending.md` | 182 | 46 |
| `s327/carry-over-evaluation.md` | 173 | 16 |
| `gen-round-briefs.sh` | 167 | 29 |
| `join-remediator-shards.sh` | 118 | 32 |
| `requirements-adversarial-p6.md` | 103 | 4 |
| `steps/handoff.md` | 88 | 17 |
| `carry-over-backlog.md` | 88 | 13 |
| `steps/route.md` | 87 | 8 |
| `gate-log.md` | 59 | 4 |

Bash results totalled 4.21 MB: git 1.6 MB, grep 0.46, join 0.33, snapshot 0.29, briefs 0.27.

## 4. Calls that did nothing (`waste.py`)
- **ListAgents:** 4 calls.
- **Sleeps:** 26 calls, 47 s of tool time.
- **`wait-for-deliverable`:** 279 calls; only 103 s of tool time but 0.31 h of generating.
- **Poll loop (NOTE):** one git commit output file was read 79 times between 13:06 and 13:11 on Dec 13 (140 s of generating).
- **Pause flag:** 144 calls mention it; 59 do nothing but remove it (184 s).
- **Identical repeated calls:** 597, 0.5 h. This includes legitimate re-reads after compaction and the poll above.
- **Refused messages from hooks and the harness:** 249.

| Denier | Messages |
|---|---|
| Recovery hook | 133 |
| Heredoc | 20 |
| Dispatch guard, no Deliverable | 19 |
| context-mode | 16 |
| Input validation | 16 |
| Steering budget | 12 |
| Ask-shape | 11 |
| Snapshot write guard | 8 |
| Commit in flight | 6 |
| Others | 8 |

## 5. Long calls and gate holds
Excluding operator questions (16 waits, not counted as lead time), 11 calls ran past 110 s:
- Three `validate-gate-adjudication.sh` calls at 120 s (`--subjects` twice, `--merge` once).
- `handoff-run`, a `git add`, a `git status` chain, a party-mode `awk` loop and a `ctx_execute` at about 120-140 s.
- `git push` at 115 s, 125 s and 601 s.

The 120 s rows hit the default timeout and moved to the background, so their true durations are unknown. Why the gate-adjudication validator takes that long was not examined.

**Gate holds (0.1347.0 engaged):**
- s325: one hold of 301 s. s326: four, 1,206 s.
- s327: none of 280 s or more. Three advisor-gate stand-downs at 15.6 s, 47 s in all.

`git commit`: 136 calls, median 22.7 s. Tool time on commits (0.77 h) is about level with advisor consults (0.82 h).

## 6. Hooks
- Recorded lead hook time is 0.06 h (s325 0.14, s326 0.35). This is a floor, because silent hooks appear to leave no record.
- Upper bound: the median trivial call takes 0.164 s, which across 8,963 calls is 0.41 h.
- The slowest recorded hooks were `ai-dlc-advisor-gate.sh` (47 s), `ai-dlc-recover.sh` (46 s) and `ai-dlc-dispatch-guard.sh` (24 s).
- No hook speed-up is worth much.

## 7. Opportunities, ranked by lead hours per sprint (all UPPER BOUND, s327 to date, overlapping)

Status "open BL-819" means it falls under the lead-hours goal and I found nothing that ships it.

1. **A script that digests each round's finding and repair records, so the lead stops reading them.** 2.71 h, $63. Candidate home: `core/scripts/verdict.sh` or the join scripts. Open BL-819. I did not test which of those reads the lead's decisions need.
2. **One round driver: join or merge, convergence check, verdict and snapshot rows in one call.** Classes (c) and (d) total about 5 h and $98; only the scripted part of that is recoverable.
   - None of `join-remediator-shards.sh`, `merge-adversarial-shards.sh` or `verdict.sh` calls `snapshot-update` (0 mentions each; control: 22 in `snapshot-update.sh`).
   - The `snapshot-update` calls alone are 0.85 h and about $23. Open BL-819.
3. **Cut refusals at the source.** 2.34 h, $56.
   - Each script prints the exact usage in its refusal.
   - The recovery hook's demands are reduced (`core/hooks/ai-dlc-recover-gate.sh:994,1015,1077`).
   - Partly built, not yet run: a later release removed one merge refusal (a member writing its shard under `rounds/`).
4. **Fewer, smaller compactions.** Halving 74 saves about 1 h and $16.
   - Engine side: a smaller digest and snapshot, and fewer step re-reads.
   - Consumer or server side: not keeping earlier thinking in history, about 38% of growth.
   - Open BL-819.
5. **Stop the lead reading engine source.** 1.16 h, $34. New as a measured item; it overlaps 2 and 3.
6. **Thinking volume as a server setting.** About 4.9M of 6.85M output tokens are thinking (estimate). At the fitted 1.31 s per 1,000 tokens that is up to 1.8 h and $49. The fit is weak, so treat it as soft.
7. **Commit hook cost.** 0.77 h of tool time, $0. This is consumer-side.
8. **Print dispatch prompts for every round** (`core/scripts/gen-round-briefs.sh:902-903`) and/or accept the "Read X.brief" stub (`ai-dlc-dispatch-guard.sh:405-420`). About 0.11 h, $2, plus some of the 82 reads of `.brief` files. Small and cheap. New.
9. **Pause flag cleared by script instead of by the lead** (`core/skills/ai-dlc/rule-bodies/rule-29.md:278`). Up to 0.15 h, $7.

**Lead duties that look like a script's job:** writing snapshot rows after a join, running convergence and verdict after a join, composing dispatch prompts, summarising round records and clearing the pause flag.

## Not measured, and whether it was available
- s325 and s324 were not classed into (a)-(i): the data is available, but I did not build tool inputs for them.
- How much of the finding-record reading changed a lead decision: available in the transcripts, not measured.
- Real hook time for silent hooks: not recorded.
- Why `validate-gate-adjudication.sh` exceeded 120 s: not examined, and no validator runs are allowed.
- Effect of dropping retained thinking: not available without a run.
- `lib.py` drops tool results during recovery intervals from its attachment and result table (`comp.out`), so attachment totals are floors. The per-file table and the growth fit above use the full results.
