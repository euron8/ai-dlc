<!-- reply 2026-11-29T22:35:09.664Z -->

Part 1 of 2: summary and items 1, 2 and 4. Items 3, 5 and 6 and the "not measured" list are in part 2.

# hand-lead: the lead's own time, s324 against s323

**Summary**
- The lead's calls rose from 11,744 to 15,372 (+31%). Per story that is 652 to 809 (+24%); per spawn it is 10.2 to 10.9. (Stories 18 to 19, counted from `story-324-*` in graph's `sprint-status.yaml` at `4a66b7ce2`. Spawns 1,147 to 1,412.)
- Lead model-generating time rose from 23.8 h to 29.8 h and tool time from 5.8 h to 9.7 h.
- 68% of the growth is inside the gate-validation step: 4,060 to 6,519 calls, +2,459.
- The largest growth is the "other" class, +3,866 calls. It is mostly shell look-ups of artifacts, rules and scripts (+1,505 calls), 248 new `Yield` waits, extra text-only turns, advisor consults and `snapshot-update.sh` calls.
- The local model is decode-bound at about 10 s per 1,000 output tokens (s/1k) and is not slowed by context size. `deepseek41` is 60% slower per output token than `qwen38flash`.
- About two thirds of the lead's output tokens are thinking. This is estimated at 3.5 characters per token, calibrated on text-only calls, and the thinking text is recorded.
- Most lead-time levers named last time were built before s324 began. Their lead-side effect is mixed: dispatch briefs are shorter, over-limit Read denials fell 156 to 24, but gate calls, snapshot writes and shell reads rose. Part 2 has the detail.

**Method.** I rebuilt the s323 reader's `lead-time` scripts on the pinned extraction.
- `build.py` was patched only for the extract.py of this tree, which differs from the one the s323 reader used. Output is `…/hand-lead.3t7qtF/lt/x/rec.jsonl` and `lib.pkl`.
- The window is `EXTRACT_WIN_END=2026-11-29T22:00:00Z`, and the population is the pipeline bucket (same filter as s323).
- Controls matched the s323 report on the same instrument:
  - snapshot class 1,255 calls and 3.57 h;
  - "other" class 4,520 calls and 19.9 h;
  - text-only 572 calls;
  - 211 advisor consults;
  - 211 refused of 1,025 dispatches;
  - 329 dispatch calls with at least 1,000 output tokens (1.03 M tokens);
  - 396 reads of `gate-validation.md` (report: 391) and 65 compactions inside gate validation.
- I count 135 compactions for s323 (report: 134).

## 1. Lead time per sprint and per step

| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Calls | 7,082 | 9,304 | 11,744 | 15,372 |
| Active h | 31.2 | 26.2 | 39.8 | 51.3 |
| Model h | 14.6 | 17.3 | 23.8 | 29.8 |
| Tool h | 4.1 | 3.3 | 5.8 | 9.7 |
| Compactions | 57 | 71 | 135 | 91 |
| Median min between compactions | 65 | 39 | 18.6 | 26.6 |
| Stories / spawns | 25 / 1,234 | 8 / 659 | 18 / 1,147 | 19 / 1,412 |

"Active" counts intervals of 300 s or less, so it includes waits. Source: `lt/p1.py` (output `lt/p1.out`), `lt/sp.py`.

Per step, s323 then s324 (calls, model h, tool h, compactions):

| Step | s323 | s324 |
|---|---|---|
| gate-validation | 4,060 / 8.16 / 2.20 / 65 | 6,519 / 12.27 / 4.93 / 40 |
| stories-test-strategy | 1,255 / 2.31 / 0.27 / 11 | 2,393 / 4.77 / 0.65 / 23 |
| implementation | 1,183 / 2.28 / 0.70 / 12 | 1,966 / 5.10 / 1.11 / 9 |
| architecture | 748 / 1.43 / 0.22 / 7 | 1,192 / 1.78 / 0.54 / 5 |
| requirements | 1,062 / 2.58 / 0.42 / 11 | 738 / 1.21 / 0.28 / 2 |
| carry-over-evaluation | 702 / 1.70 / 0.34 / 6 | 681 / 1.29 / 0.22 / 2 |
| deploy-validate | 1,116 / 1.67 / 0.55 / 9 | 590 / 1.06 / 0.25 / 3 |
| sprint-review | 806 / 1.85 / 0.30 / 8 | 96 / 0.23 / 0.10 / 0 |
| retro | 527 / 1.27 / 0.33 / 6 | 325 / 0.58 / 0.38 / 2 |

- Sprint-review gate work is labelled gate-validation in s324, so it is counted there.
- Median minutes between compactions, s323 then s324: gate-validation 13.6 to 33.8, stories-test-strategy 35.6 to 20.5, implementation 15.4 to 14.2, architecture 35 to 58.9.

**Seconds per 1,000 output tokens** (model interval over output tokens, `lt/p1.py`):

| | s323 | s324 |
|---|--:|--:|
| All | 10.22 | 11.08 |
| `qwen38flash` | 9.89 | 9.52 |
| `deepseek41` | 14.55 | 15.36 |
| Median call | 4.0 s | 4.1 s |

By context band, all models (s323 then s324): under 80K 6.0 / 11.2; 80–120K 9.0 / 9.3; 120–160K 9.8 / 10.2; 160–200K 9.7 / 10.2; over 200K 13.3 / 12.0.
- `deepseek41` is flat across bands at 14 to 16 s/1k.
- `qwen38flash` is 7.4 to 8.5 below 200K and 10.6 above (s324).
- `deepseek41` went from 1,061 to 4,825 calls and from 18% to 37% of model hours (11.1 of 29.8 h).
- The mix shift alone moves the blended speed 10.2 to 11.1 s/1k (+8%).
- Running `deepseek41`'s 2.60 M output tokens at `qwen38flash`'s speed would have taken 6.9 h instead of 11.1 h. That is an upper bound of 4.2 h and ignores any quality difference.
- It would also add compactions, because `qwen38flash` compacts at about 235K and `deepseek41` at about 387K (`lt/q15.py`). `deepseek41` ran 254 calls per compaction against 146 for `qwen38flash`. I estimate that offset at 0.7 h or less.
- Same-step comparison, s324 (`lt/q16.py`):

| Step | `qwen38flash` s/call | `deepseek41` s/call |
|---|--:|--:|
| gate-validation | 6.1 | 7.9 |
| implementation | 7.9 | 10.0 |

Within-session A/B across the two mid-session switches, `deepseek41` against `qwen38flash`: e56cbcad 13.7 against 9.7 s/1k, c0afdac6 15.2 against 10.6.

**Which model ran where (`lt/p2.py`; changed by the operator, reason not recorded)**
- `qwen38flash` ran every session up to a8a5d24b (ends 11-25 03:37Z).
- `deepseek41` ran b650149b through 12199375, except 0b604ed6, which was `qwen38flash`.
- e56cbcad started on `deepseek41` and has `/model qwen38flash` ("saved as your default") at 11-27 16:02:59Z.
- c0afdac6 started on `deepseek41` and switched to `qwen38flash` at 11-28 20:35Z. I found no `/model` record in that transcript.
- 666051b8 ran `deepseek41` throughout.
- No transcript text gives a reason for any switch. I did not find the reason, and the data was available.
- s323's `deepseek41` calls were 460 in carry-over-evaluation and 440 in requirements.

## 2. Section 7.1 classes, s323 against s324 (active h, from `lt/q1.py`, `q10.py`, `q11.py`, `q19.py`)

| Class | s323 | s324 |
|---|---|---|
| 7.1a Calls to the first productive action after a compaction (recovery flag) | 697 calls, 5.2 per compaction | 519 calls, 5.9 per compaction |
| Advisor consult within 40 calls of a compaction | 78% | 93% |
| Advisor calls, all | 211 / 2.72 h | 366 / 3.24 h |
| 7.1b Dispatch calls with at least 1,000 output tokens | 329 calls, 1.03 M tokens, 2.80 h | 244 calls, 0.66 M tokens, 2.01 h |
| Agent prompts under 800 characters | 13% | 44% |
| Dispatches refused | 211 of 1,025 (20.6%) | 144 of 1,022 (14.1%) |
| 7.1c Reads of `gate-validation.md` | 396, 5.9 MB | 189, 2.2 MB |
| Compactions inside gate validation | 65 | 40 |
| 7.1d `snapshot-update.sh` calls | 960 (class 1,255 calls, 3.57 h) | 1,171 (class 1,647 calls, 4.78 h) |
| Back-to-back snapshot calls | 263, 0.64 h | 309, 0.83 h |
| Snapshot calls with `--move-to-history` | 57 | 310 (1.05 h, 0.25 M tokens) |
| Snapshot calls with `--row-delete` | 60 | 154 |
| Snapshot calls with `--row-add` | 40 | 118 |
| Snapshot calls with `--activity` | 384 | 544 |
| Snapshot calls errored | 37 | 100 (19 budget refusals or "move superseded") |
| 7.1f shell reads (Bash grep, sed, cat, ls, awk and others) in the "other" class | 1,096 calls, 1.87 h | 2,635 calls, 4.76 h |
| `ctx_execute` in the "other" class | 855 calls, 2.59 h | 958 calls, 3.19 h |
| 7.1g Stop-hook forced-continuation messages | 69 | 121 (73 "Pipe…", 46 HANDOFF, 2 RULE) |
| First call after each Stop-hook message, active | 0.20 h | 0.43 h |
| Text-only turns | 572 / 5.61 h active, 0.78 h model | 831 / 6.45 h active, 1.42 h model |

7.1e (scripted spines for sprint review, deploy-validate and retro) is not reproduced here. The lead's sprint-review, deploy-validate and retro steps fell from 2,449 to 1,011 calls.

## 4. Why calls rose

By step, +3,628 total:
- gate-validation +2,459.
- stories-test-strategy +1,138.
- implementation +783.
- architecture +444.
- Offsetting falls: sprint-review −710, deploy-validate −526, requirements −324, retro −202.

By class: "other" +3,866, snapshot +392, dispatch +47, gate-run −80, merge −397, step-reread −30.

Within "other" (`lt/q2.py`, `q17.py`):
- Bash grep +718, scripts +312, ls +286, sed +170, cat +120.
- Reads of `scripts/`, planning artifacts, task output and the snapshot +137, +118, +116 and +101.
- `Yield` +248 (new tool), text-only +259, advisor +139.
- Shell read targets, s323 then s324: sprint artifacts, gate logs and reviews 334 to 1,116; ai-dlc scripts, rules and skills 360 to 1,060; `/tmp` and task outputs 213 to 217; source code 32 to 43.

Inside gate-validation, +2,459 (`lt/q2.py`): `ctx_execute` +338, scripts +327, grep +321, text-only +201, `git add` +175, `Yield` +129, advisor +110, task-output Reads +106, `git push` +46.

Per story, "other" is 251 calls in s323 and 441 in s324. Per spawn, calls are 10.2 against 10.9, so most of the rise is per story, not per spawn: s324 ran more spawns per story and more lead calls per spawn on look-ups. Part 2 has the rest.

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-lead.3t7qtF`. Scripts are in `lt/`; each writes to stdout or a `.out` file there. The ones used here: `p1` (sprint, step and model speed), `p2` (model per session), `sp` (spawns and stories), `q1`, `q2`, `q10`, `q11`, `q17`, `q19` (call classes and growth), `q15`, `q16` (model comparison).

[PART 1 of 2 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:35:24.832Z -->

hand-lead summary. Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-lead.3t7qtF (lt/, README.txt).
Lead calls 11,744->15,372 (+31%); per story 652->809 (18->19 stories, sprint-status), per spawn 10.2->10.9. Model h 23.8->29.8, tool h 5.8->9.7. 68% of growth is gate-validation (+2,459); 'other' class +3,866 (shell look-ups 1,096->2,635 calls, 1.9->4.8 h).
Top findings: (1) ~2/3 of lead output tokens are thinking (est. 3.5 chars/token): biggest model-time lever, operator-owned. (2) deepseek41 is 15.4 s/1k vs qwen 9.5 (1.6x); 37% of model h; upper bound 4.2 h if qwen. Model switches are operator /model, no reason recorded. (3) Built before s324 (0.1192/0.1194: render-brief, gate-run) but lead calls rose: dispatch typed briefs 329->244 calls, prompts<800 chars 13%->44%; snapshot-update calls 960->1171, --move-to-history 57->310; Stop-hook forced continuations 69->121 (7.1g unbuilt); shell-read lookup (7.1f) unbuilt. Over-limit Read denials 156->24; 0.1278 installed only 11-29 03:38Z, last 1,074 calls: 0 denials, too few to discriminate.
Verified your input: 91 compactions in 14 units, a8a5d24b 40 (qwen). Contradiction: new harness 'Yield' wait tool (250 calls) in 3 sessions only cuts text-only wakes (2.6% vs 7.1%). 0.1205/0.1257 recovery changes: calls to first productive action 5.2->5.9, unchanged.

<!-- reply 2026-11-29T22:36:22.318Z -->

# hand-lead: the lead's own time, s324 against s323 (complete findings)

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-lead.3t7qtF`. The scripts are in `lt/`, `lt/README.txt` names them, and `changelog-heads.txt` is there too. Hours are in-session, and the idle time between a handoff and the next resume is excluded.

## Summary
- Lead calls rose from 11,744 to 15,372 (+31%). Per story that is 652 to 809 (+24%), and per spawn 10.2 to 10.9.
- Stories are 18 and 19 (the s324 count is from graph's `sprint-status.yaml` at `4a66b7ce2`). Spawns are 1,147 and 1,412.
- Lead model time rose from 23.8 h to 29.8 h and tool time from 5.8 h to 9.7 h.
- 68% of the extra calls are in the gate-validation step. The "other" call class grew by 3,866 calls, mostly shell look-ups, 248 new `Yield` waits, text-only turns and advisor consults.
- The lead-side effect of the levers installed before s324 is mixed. Dispatch briefs are shorter and over-limit Read denials fell from 156 to 24. Snapshot writes, Stop-hook forced continuations and shell look-ups rose.
- About two thirds of the lead's output tokens are thinking. That is an estimate at 3.5 characters per token. It is the largest model-time lever, and the operator owns the setting.
- `deepseek41` decodes 60% slower than `qwen38flash`. The switches between them were operator `/model` choices, and no transcript records a reason.

## Method and controls
- I rebuilt the s323 reader's `lt/` scripts: `build.py` patched for this tree's `extract.py`, then `lib.py` made `lib.pkl`.
- The pin is `EXTRACT_WIN_END=2026-11-29T22:00:00Z`.
- The population is the pipeline bucket. That is a lead session that reached a step beyond pre-step.
- The s324 compaction count is 91, in 14 units; the 17 s324 units include 3 that held no compaction. Controls against the s323 report:
  - Snapshot class: 1,255 calls and 3.57 h.
  - "Other" class: 4,520 calls and 19.9 h.
  - Text-only turns: 572.
  - Advisor consults: 211.
  - Refused dispatches: 211 of 1,025.
  - Dispatch calls with at least 1,000 output tokens: 329 calls and 1.03 M tokens.
  - `gate-validation.md` Reads: 396 (the report says 391), and 65 compactions inside gate validation.
  - Compactions: 135 (the report says 134).
- Unlike the other controls, my shell-read class filter differs from the report's, so it did not reproduce its 1,146 and 593. I give my own counts.
- The timeline reader's inputs, verified:
  - The pipeline compactions are 91, in 14 units.
  - Session a8a5d24b holds 40 of them, on `qwen38flash`, from 11-24 14:25 to 11-25 03:37Z.
  - The switch to `deepseek41` starts with b650149b at 11-25 03:46Z (the timeline reader said 03:44Z).
  - I did not re-derive 57.9 h of pipeline lead-active. My active figure is 51.3 h of call time at 300 s or less.

## 1. Per sprint and per step
| | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| Calls | 7,082 | 9,304 | 11,744 | 15,372 |
| Active h | 31.2 | 26.2 | 39.8 | 51.3 |
| Model h | 14.6 | 17.3 | 23.8 | 29.8 |
| Tool h | 4.1 | 3.3 | 5.8 | 9.7 |
| Compactions | 57 | 71 | 135 | 91 |
| Median min between compactions | 65 | 39 | 18.6 | 26.6 |
| Stories / spawns | 25 / 1,234 | 8 / 659 | 18 / 1,147 | 19 / 1,412 |

Source: `lt/p1.py` (output `lt/p1.out`), `lt/sp.py`.

Per step, s323 then s324, as calls / model h / tool h / compactions:
- gate-validation: 4,060 / 8.16 / 2.20 / 65, then 6,519 / 12.27 / 4.93 / 40.
- stories-test-strategy: 1,255 / 2.31 / 0.27 / 11, then 2,393 / 4.77 / 0.65 / 23.
- implementation: 1,183 / 2.28 / 0.70 / 12, then 1,966 / 5.10 / 1.11 / 9.
- architecture: 748 / 1.43 / 0.22 / 7, then 1,192 / 1.78 / 0.54 / 5.
- requirements: 1,062 / 2.58 / 0.42 / 11, then 738 / 1.21 / 0.28 / 2.
- carry-over-evaluation: 702 / 1.70 / 0.34 / 6, then 681 / 1.29 / 0.22 / 2.
- deploy-validate: 1,116 / 1.67 / 0.55 / 9, then 590 / 1.06 / 0.25 / 3.
- sprint-review: 806 / 1.85 / 0.30 / 8, then 96 / 0.23 / 0.10 / 0. Its gate work is labelled gate-validation in s324.
- retro: 527 / 1.27 / 0.33 / 6, then 325 / 0.58 / 0.38 / 2.

Median minutes between compactions by step, s323 then s324: gate-validation 13.6 to 33.8, stories-test-strategy 35.6 to 20.5, implementation 15.4 to 14.2, architecture 35 to 58.9.

### Speed (`lt/p1.py`)
Seconds per 1,000 output tokens (s/1k), s323 then s324:
- All models: 10.22 to 11.08.
- `qwen38flash`: 9.89 to 9.52.
- `deepseek41`: 14.55 to 15.36.
- Median call: 4.0 s to 4.1 s.

By context band, all models:
- Under 80K: 6.0 to 11.2.
- 80–120K: 9.0 to 9.3.
- 120–160K: 9.8 to 10.2.
- 160–200K: 9.7 to 10.2.
- Over 200K: 13.3 to 12.0.

Context size matters little for `deepseek41`, which is flat at 14 to 16 s/1k. `qwen38flash` runs 7.4 to 8.5 s/1k below 200K and 10.6 above it.

### `deepseek41` share and what it did to speed
- `deepseek41` went from 1,061 to 4,825 calls and from 18% to 37% of model hours (11.1 of 29.8 h).
- The mix shift alone moves the blended speed from 10.2 to 11.1 s/1k.
- Its 2.60 M output tokens at `qwen38flash`'s speed would take 6.9 h instead of 11.1 h. That is an upper bound of 4.2 h, with no quality difference counted.
- `qwen38flash` compacts at about 235K tokens and `deepseek41` at about 387K (`lt/q15.py`). `deepseek41` ran 254 calls per compaction against 146 for `qwen38flash`.
- Moving its calls to `qwen38flash` would add compactions. I put that at 0.7 h or less, so I estimate a net saving of about 3.5 h.
- Same step, s324 (`lt/q16.py`), seconds per call: gate-validation 6.1 on `qwen38flash` against 7.9 on `deepseek41`; implementation 7.9 against 10.0.
- Within-session A/B across the two mid-session switches, `deepseek41` against `qwen38flash`: e56cbcad 13.7 against 9.7 s/1k, and c0afdac6 15.2 against 10.6.

### Which model ran where (`lt/p2.py`, `lt/p3.py`)
- `qwen38flash` ran every session up to a8a5d24b, which ends 11-25 03:37Z.
- `deepseek41` ran b650149b, aaafe3c2, d624a92f, 07b5aa8d and 12199375. Session 0b604ed6 on 11-25 was `qwen38flash`.
- e56cbcad started on `deepseek41`. Its transcript has `/model qwen38flash` ("saved as your default for new sessions") at 11-27 16:02:59Z, and `qwen38flash` calls start at 16:09Z.
- c0afdac6 started on `deepseek41` and switched to `qwen38flash` at 11-28 20:35Z. I found no `/model` record in that transcript.
- 666051b8 ran `deepseek41` throughout.
- Both mid-session switches go from `deepseek41` to `qwen38flash`.
- No transcript text gives a reason for any switch.

## 2. Section 7.1 classes (`lt/q1.py`, `q10.py`, `q11.py`, `q19.py`)
| Class | s323 | s324 |
|---|---|---|
| 7.1a Calls to the first productive action after a compaction | 697 calls, 5.2 per compaction | 519 calls, 5.9 per compaction |
| Advisor consult within 40 calls of a compaction | 78% | 93% |
| Advisor calls, all | 211, 2.72 h | 366, 3.24 h |
| 7.1b Dispatch calls with 1,000 or more output tokens | 329 calls, 1.03 M tokens, 2.80 h active | 244 calls, 0.66 M tokens, 2.01 h |
| Agent prompts under 800 characters | 13% | 44% |
| Dispatches refused | 211 of 1,025 (20.6%) | 144 of 1,022 (14.1%) |
| 7.1c Reads of `gate-validation.md` | 396, 5.9 MB | 189, 2.2 MB |
| Compactions inside gate validation | 65 | 40 |
| 7.1d `snapshot-update.sh` calls | 960 | 1,171 |
| Snapshot class, all calls | 1,255 calls, 3.57 h | 1,647 calls, 4.78 h |
| Back-to-back snapshot calls | 263, 0.64 h | 309, 0.83 h |
| Snapshot calls with `--move-to-history` | 57 | 310 (1.05 h, 0.25 M tokens) |
| Snapshot calls with `--row-delete` | 60 | 154 |
| Snapshot calls with `--row-add` | 40 | 118 |
| Snapshot calls with `--activity` | 384 | 544 |
| Snapshot calls errored | 37 | 100 (19 budget refusals or "move superseded") |
| 7.1f Shell reads (grep, sed, cat, ls, awk and others) in the "other" class | 1,096 calls, 1.87 h | 2,635 calls, 4.76 h |
| `ctx_execute` in the "other" class | 855 calls, 2.59 h | 958 calls, 3.19 h |
| 7.1g Stop-hook forced continuations | 69 | 121 (73 "Pipe…", 46 HANDOFF, 2 RULE) |
| First call after each Stop-hook message, active | 0.20 h | 0.43 h |
| Text-only turns | 572, 5.61 h active, 0.78 h model | 831, 6.45 h active, 1.42 h model |

7.1e (scripted spines for sprint review, deploy-validate and retro) is not reproduced here. The lead's sprint-review, deploy-validate and retro steps fell from 2,449 to 1,011 calls.

## 3. Each change that targets the lead's time
Install moments come from `engine-timeline.txt`. They are the graph branch's reconcile commit time converted to UTC, which is a proxy for the pull time. Release facts come from `CHANGELOG.md` (`changelog-heads.txt`) and `git log` in the tree.

**Built before s324 and present for all of it.** s323 closed at engine 0.1174.0, so s323 mostly ran without these; graph pulled 0.1177 to 0.1195 on 11-20 after s323 closed.
- 0.1192.0 added `gen-round-briefs.sh`, and 0.1194.0 added `render-brief.sh` and `gate-run.sh` (gate as one program, the gate runner writes the snapshot rows it knows, and the snapshot budget is enforced at write).
- 0.1194.0 is the only release in this set that was never absent from any s324 window. Its effects therefore compare as s323 against s324 only, with the s323 baseline mostly pre-0.1177.
- What s324 shows:
  - Typed dispatch calls fell: 329 to 244 calls, 1.03 M to 0.66 M tokens, 2.80 h to 2.01 h active.
  - Prompts under 800 characters rose from 13% to 44%.
  - `render-brief.sh` appears 25 times inside gate-validation.
  - Refused dispatches fell from 20.6% to 14.1%.
  - Typed snapshot calls did not fall: calls of 880 or more characters went from 380 to 548, and calls with three or more flags from 184 to 372.
  - `--move-to-history` calls rose from 57 to 310. The snapshot-budget refusal text appears in 19 errors. I cannot show the budget caused this, because there is no s324 time before 0.1194.0.
  - Lead calls per gate-run close inside gate-validation did not fall (below).

**Recovery state injected by a hook: not built.**
- I found no release that injects the snapshot slice or digest after a compaction. The recovery releases are 0.1184, 0.1205, 0.1241, 0.1257 and 0.1260, and they only order or chunk the Reads.
- Calls to the first productive action: 5.2 per compaction in s323 and 5.9 in s324.
- By release window (`lt/q14.py`): 6.0 after 0.1205 (n = 67), 6.5 after 0.1257 (n = 16), and 5.8 after 0.1278 (n = 5). Only 2 compactions fall before 0.1205, so there is no before/after for it inside s324.
- The post-compaction advisor call stays, per the s323 report.

**0.1205.0 (re-read only the step-file section after a compaction).** Installed with the 0.1217.0 reconcile at 11-21 20:27Z. The 67 compactions after it show no change in calls to the first productive action, as above. Step-file Reads fell from 1,021 to 989 and gate-validation.md Reads from 396 to 189. The mix of steps differs, so I cannot attribute the fall to this release.

**0.1229.0 (subagent and stall-block Reads chunk at 16 KB).** Installed with 0.1230.0 at 11-22 17:44Z (`lt/q6.py`):
- Read denials "over the one-read limit" in s323 were 156 of 1,683 Reads. In s324 they were 24 of 2,052 Reads before 0.1278.
- Before 0.1229 there were 6 of 186 Reads, and after 0.1229 there were 18 of 1,866 Reads (about 1%).
- All Read denials fell from 172 to 49. The denial cost was about 0.45 h in s323.
- I attribute the fall to the 0.1184, 0.1229, 0.1241, 0.1257 and 0.1260 releases together. I cannot separate them.

**0.1278.0, BL-1212 (never Read a file over 16 KiB whole).** Installed with 0.1281.0 at 11-29 03:38Z, so it covers only the last 1,074 calls (the retro).
- Reads per call: 0.144 before and 0.150 after.
- Reads per (session, file): 3.00 before and 2.52 after. Extra Read calls per file were not measured as a rise.
- Denials after the install: 0 of 161 Reads. At the earlier rate of 1.7 per 1,000 calls I would expect about 1.8, so zero cannot discriminate.
- Chunked Reads: 82% before and after.
- I cannot measure the effect on lead model time or context growth from this window.
- Reads per call are flat across the sprint, so this rule has not moved the lead's call count.

**Rule and step text lookups (`lt/q18.py`).**
- s323: 1,332 calls and 2.47 h. s324: 1,337 calls and 1.99 h.
- Per 1,000 calls it fell from 113 to 87.
- The step text did not move to shell reads. Bash reads of rule or step text went from 23 to 25 per 1,000 calls. `ctx_execute` lookups of it fell from 121 to 26 calls.

**BL-538 (a lead turn per agent notification).** It is still PARTIAL: the round-dispatcher shipped in 0.1000.0 and the hook half was retired.
- Wakes in s323 were 485 task-notification records and in s324 537.
- The next call was a text-only turn on 143 of 485 wakes (29%) and 162 of 537 (30%). No reduction.
- The first call after a wake took 12.8 s on average in s323 and 10.6 s in s324.
- Wakes cost 1.72 h and 1.59 h of next-call active time.
- Each wake also carries about 5 KB of context: a task-notification record, a queued_command record, and the recall hook injection (`lt/q8.py`).
- A harness `Yield` tool appears in s324 in three sessions only (`lt/q3.py`, `q12.py`, `q13.py`):
  - a8a5d24b: 121 calls. 07b5aa8d: 95. e56cbcad: 34.
  - It was used between 11-24 14:53Z and 11-27 23:55Z.
  - Its result reads "The wait has ended. The line after this result says why."
  - Claude Code versions 2.1.331 and 2.1.332 appear in both sessions with and without it, so the version does not explain it.
  - In those sessions text-only turns are 2.6% of calls against 7.1% elsewhere, and task-notification records are 76 against 461.
  - I did not find what enables it.

**Wait-for-deliverable polling.** `wait-for-deliverable.sh` calls inside gate-validation went from 117 to 204. Nothing built reduces them.

**Gates as programs (0.1194.0 `gate-run.sh`; 0.1270.0 closes every gate through the gate program).** 0.1270.0 was installed with 0.1271.0 at 11-27 04:23Z (`lt/q21.py`).
- Gate-validation lead calls per `gate-run.sh close`: 91 before 0.1270 (3,737 calls, 41 closes) and 126 after (2,782 calls, 22 closes).
- Gate-validation calls were 3,737 before, 1,398 in the next window, and 1,384 after 0.1275 (installed 11-28 02:52Z).
- The `gate-checkpoint.sh record` calls did not vanish: 49 before and 35 across the two windows after.
- The step label also covers work between gates, and the mix changed, so treat the comparison as unresolved.
- Gate-validation.md Reads halved (396 to 189).

**7.1f (one call that prints a finding's cited lines): not built.** I found no release for it in the changelog headings (`changelog-heads.txt`).

**7.1g (allow the stop while a background agent runs): not built.** Forced continuations rose from 69 to 121. One session shows 11 HANDOFF GUARD events in 9 minutes at 11-25 03:06 to 03:15Z.

## 4. Why calls rose
- By step, +3,628 total: gate-validation +2,459, stories-test-strategy +1,138, implementation +783, architecture +444. Offsets: sprint-review −710, deploy-validate −526, requirements −324, retro −202.
- By class: "other" +3,866, snapshot +392, dispatch +47, gate-run −80, merge −397, step-reread −30, repair −36, compaction-recovery −134.
- Within "other" (`lt/q2.py`, `q17.py`): grep +718, scripts +312, ls +286, text-only +259, `Yield` +248, sed +170, advisor +139, Reads of `scripts/` +137, cat +120, Reads of planning artifacts +118 and of task output +116, Reads of the snapshot +101.
- Shell read targets in the "other" class, s323 then s324 (calls, hours):
  - Sprint artifacts, gate logs and reviews: 334 (0.66 h) to 1,116 (2.15 h).
  - ai-dlc scripts, rules and skills: 360 (0.53 h) to 1,060 (1.75 h).
  - `/tmp` and task output: 213 to 217.
  - Source code: 32 to 43.
- Inside gate-validation (+2,459): `ctx_execute` +338, scripts +327, grep +321, text-only +201, `git add` +175, `Yield` +129, advisor +110, task-output Reads +106, `git push` +46 (0 to 46 calls, 0.93 h of tool time).
- Per story, the "other" class is 251 calls in s323 and 441 in s324. Per spawn, total calls are 10.2 and 10.9.
- Most of the rise is per story: s324 ran more spawns per story (74 against 64) and more lead look-ups per spawn.
- Tool hours rose 3.9 h, with `git push` +1.0 h, advisor tool time 1.77 h to 2.25 h, and scripts.

## 5. Compaction
- The compaction trigger is 229.8K median in s323 and 249.6K in s324; 45 of 91 s324 compactions fell above 300K.
- By model (`lt/q15.py`): `qwen38flash` triggers at about 235K, with 72 compactions and a 22.7-minute median gap. `deepseek41` triggers at 387K, with 19 compactions and a 99-minute median gap.
- The post-compaction baseline grew from 44.6K (s323) to 55.2K (s324) tokens.
- `qwen38flash` ran 146 calls per compaction against 86 in s323, so each call added less context.
- Compactions by day in s324: 37 on 11-24 (the a8a5d24b session) out of 91.

What fills the context per cycle (`lt/q7.py`, `q8.py`; 140 cycles in s323, 108 in s324):

| KB per cycle | s323 | s324 |
|---|--:|--:|
| Total fill | 483 | 559 |
| `prompt_snapshot` attachment | 65.4 | 66.8 |
| Bash results | 34.2 | 57.1 |
| `UserPromptSubmit` recall injection | 24.4 | 33.3 |
| `queued_command` | 19.2 | 30.3 |
| Other user texts | 26.7 | 37.0 |
| `instructions` re-injection | 50.1 | 34.7 |
| Step-file Reads, total | 66.9 | 68.6 |
| `gate-validation.md` Reads | 42.4 | 20.3 |
| `implementation.md` Reads | 6.3 | 23.9 |
| Reads of the snapshot | 8.4 | 19.2 |
| Reads of planning artifacts | 4.9 | 13.3 |
| Advisor results | 4.6 | 10.0 |

- The snapshot attachment is about 33 KB per injection (9.2 MB over 278 in s323 and 7.2 MB over 213 in s324), two per cycle.
- The `ai-dlc` SKILL.md load shrank from 68 KB to 41 KB (5 loads in s323, 15 in s324), consistent with 0.1200.0.
- Largest avoidable contributors in bytes, per cycle: the snapshot attachment (66.8 KB), Bash results (57.1 KB), and agent-notification carriage: recall injection, `queued_command` and task-notification records, about 64 KB.
- A slimmer snapshot slice and a rendered shell-read output are the two largest.

## 6. New opportunities
Wall clock first. All are upper bounds, measured on s324.

1. **Thinking tokens (`lt/q20.py`).** An estimated 6.4 M of 9.7 M lead output tokens are thinking (66%; 64% in s323). At 11 s/1k that is about 20 h of model time. Capping thinking is the largest single lever; halving it would save up to about 9.8 h, but with no quality measurement. It is an operator setting. Shell-read and script calls carry 61 to 75% thinking.
2. **Model choice.** Using `qwen38flash` for all calls saves at most 4.2 h, or about 3.5 h net of extra compactions. Quality is unmeasured.
3. **Shell look-ups (7.1f).** The "other" class has 3,593 calls and 7.95 h (shell reads 2,635 and `ctx_execute` 958). A command that prints a finding's cited lines is unbuilt. A reasonable bound is half of it, about 4 h.
4. **Snapshot rows.** `--move-to-history` (1.05 h), `--row-delete` (0.55 h) and `--row-add` (0.36 h) are calls a program could make; the upper bound is about 1.6 h and about 0.5 M tokens. The overlap with `--activity` calls (1.78 h) was not tested.
5. **Stop-hook forced continuations (7.1g).** 121 events cost 0.43 h of next-call time, and 0.24 h of that is the HANDOFF GUARD events (46). The fix is unbuilt.
6. **Agent notifications.** Making the `Yield` mechanism the default could save up to 1.59 h of next-call time, with 5 KB less context per wake. Root cause of why it was on in three sessions is unknown.
7. **Pure relay turns.** Dispatches typed from the plan (244 calls, 2.01 h) and wake turns that only restate a covered join (162, about 0.4 h model) are relays a program could take from the same inputs. About 0.66 M output tokens (7%) are typed briefs, and about 0.94 M (9.7%) are snapshot-update calls. Neither of these two figures is additive with the shell-read bound.
8. **`git push`.** 77 foreground pushes took 1.36 h of tool time, 46 of them inside gate-validation (0.93 h). Whether they ran in the foreground was not examined.
9. **Compaction cost.** About 48 s per compaction is firm per the s323 report, so 91 compactions cost about 1.2 h. Context slimming would reduce this only modestly.

## Not measured, and whether it was available
- Lead waiting on running agents versus idle with no agent running (15.4 h and 2.9 h in the s323 report). I did not recompute them for s324. The data was available.
- Hook wall time and the s324 counts of denials by hook type other than Read. Available.
- The reason for each model switch and for `Yield` being on in three sessions. Not in any transcript I read.
- Per-gate compaction recovery cost in hours, comparable to the "window B" 4.29 h. I used calls to the first productive action only. Available.
- The effect of 0.1278.0 on model time and context, and any before/after for 0.1205.0. Not measurable in the s324 window (see section 3).
- Quality effects of every proposal. Not measurable from transcripts.
- Story counts for s321 to s323 are taken from the brief (25, 8, 18). I re-derived only s324 (19).
