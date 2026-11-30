<!-- reply 2026-11-29T22:35:38.753Z -->

**Step reader `step-route`, part 1 of 2: summary, item I (built or not, with measured effect), item J (new opportunities).** Part 2 holds A to H, the scripts and "Not measured".

All s324 figures come from `out.efQCR6` (`units.jsonl`, `segs.jsonl`, `classes.jsonl`, roll.txt, unreconciled) and graph lead transcripts, read through my scripts in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/` (listed in part 2). Population is the 15 s324 pipeline sessions (skill `ai-dlc`), against s323's 5. Only timestamped rows are counted; `api-request-blob` rows repeat history.

## Summary
- **The route and fresh-start changes worked on calls and bytes, not on minutes.** `resume-preflight.sh` and `route-fresh-start.md` shipped in 0.1194.0. They were installed before s324's first commit, which ran 0.1195.0. A resume now takes a median 16 calls, against 32 in s323. Lead minutes to the first step-file read are a median 3.6 against 3.8. Snapshot work at start fell from 6.9 to 0.9 minutes over the sessions.
- **One script ate the saving.** `check-owed-derivations.sh` took 24.3 of 54.0 non-operator start minutes (45%). It made 37 calls with a median of 52 s, against 12 s in s323. Eight calls hit the 120 s Bash ceiling. It printed 84 INFO lines and 0 OPEN, the same output as s323.
- **Handoff is unchanged in cost.** There are 13 handoffs, 144.1 minutes, and 29.5 calls each. No handoff script exists. The one-beat rule held: 0 `Agent` calls inside handoffs, against 52 in s322. The Stop guard fired 47 times, 44 of them before 0.1244.0 reached graph. After 0.1245.0 landed (11-25 19:28 EST) it fired twice.
- **Snapshot writing grew with the sprint and did not shrink.** The budget at write is a refusal, not an auto-trim. Snapshot minutes went from 182.5 to 237.2 (+30%) while active lead hours went from 46.2 to 59.0 (+28%).
- **s324 compacted 89 times in pipeline sessions (s323: 134).** Each recovery cost a median 54 s, 5.2 calls and 55 KB of reads. The reads are only about 15 s of the roughly 56 s per compaction. The earlier report's 3.0 h upper bound for recovery was too high; reading avoidance is worth at most about 0.37 h per sprint.

## I. Each proposed or decided change

| Change | Built: file:line, release | Installed at s324? | Measured s324 vs s323 |
|---|---|---|---|
| Resume pre-flight script | `core/scripts/resume-preflight.sh`; `route.md:138-142`; 0.1194.0 (`809921d2b`) | Yes. First s324 commit was 0.1195.0; sessions began after pulls on 11-20. | 13 resumes: 16 calls (s323 32), 3.6 min median (3.8), mean 3.7 (5.2). The script ran 16 times in 14 sessions, about 1 s each; 1 FAIL, a snapshot at 103% of budget plus an in-place marker. Start snapshot ops 6.9 → 0.9 min. check-owed 1.8 → 24.3 min. |
| Fresh-start path in its own file | `route-fresh-start.md` (36,398 B); `route.md` 53,509 → 15,620 B; 0.1194.0 | Yes | `route.md` bytes read per start 39 → 15 KB (reads 3.8 → 2.5 per session). 2 fresh starts: 3.5 min lead median plus 4.1 min operator ask, 64 calls in all. |
| Snapshot budget enforced at write | `snapshot-update.sh:866-882` refuses an over-ceiling write and does not move lines; 0.1194.0 | Yes | Snapshot class 3.56 → 4.73 h (1,255 → 1,652 calls). My own gap-plus-run measure: 182.5 → 237.2 min, which is 3.95 → 4.02 min per active hour, so flat. 43 budget refusals. Move-to-history ops 246 → 737. 346 calls carry a move (s323: 58). 40 follow a budget refusal and 54 are move-only. |
| Handoff is one beat, then stop | `handoff.md:68-71`; 0.1194.0 | Yes | 0 `Agent` calls in handoffs (s322 52, s323 0). 13 handoffs, 144.1 min (s323 4 handoffs, 35.8 min). Median 9.6 min; push-call minutes 32.5. |
| Guard treats a live backgrounded push as pending | `ai-dlc-continue.sh:178-263`; 0.1194.0 added 115 lines to `ai-dlc-continue.sh`; re-arm fix 0.1244.0 (`aae772918`) | 0.1244.0 installed with 0.1245.0 on 11-25 19:28 EST | 40 "push has NOT landed" fires; 0 had an open background push. Control: 18 of 77 pushes were moved to background. Fires fell from 47 to 2 after 0.1245.0. The background-push clause is untested: no instance arose. |
| Recovery hand-off by state excerpt | NOT built as proposed. Only a snapshot slice (`ai-dlc-recover.sh:906-930`, 0.1194.0), which is coverage credit only. | n/a | The slice was Read once in 89 compactions. The hook still mandates the snapshot Read first. |
| 0.1205.0: re-read only the step-file section | `ai-dlc-recover.sh:309-379`; `ai-dlc-recover-gate.sh` | Yes, from 0.1205.0 | 66 of 89 compactions had a narrowed mandate. Same file, `implementation.md` recoveries: 39.7 KB per compaction (s323, n 48, whole-file mandate), 29.1 narrowed (n 35), 84.2 whole (n 5). All step-file bytes in the first 30 calls: 6.39 → 2.44 MB. Of the 3.95 MB fall, 2.25 MB is `gate-validation.md` (2.70 → 0.45 MB), from gates running as a program, not from the narrowing. |
| Advisor tool loaded at session start | `SKILL.md:452`, as an instruction; the ToolSearch call remains | Yes | ToolSearch at start in 14 of 15 sessions, 0.6 min in all. |
| SKILL.md as a small core | 72,688 B → 61,895 B (0.1194.0) → 39,073 B (0.1200.0, `34d544aa6`); the proposal was about 8 KB | Yes, from 0.1201.0 | `postTokens` after compaction rose from median 45K to 54K. I have no explanation, so the shrink is not an achieved token effect. |
| Pause flag not created for the `/ai-dlc` invocation | NOT built (`SKILL.md:435-442` still asks for 2 Bash calls) | n/a | 2 calls in 14 of 15 starts, 5.1 min in all. |
| `handoff-run.sh` | NOT built. Control: `ls core/scripts \| grep -i handoff` returns only `validate-handoff-evidence.sh`; `grep -c handoff-run` returns 0. | n/a | 29.5 calls per handoff against 25.5. |
| Snapshot rows written by programs (BL-819) | `ai-dlc-inflight-row.sh` writes row adds. Row delete and row status are still typed by the lead. | Yes | Lead `--row-delete` ops 106 → 494 and `--row-status` 44 → 122. |

**Recovery cost, s324 against s323.** These cover pipeline sessions, from the compact-summary record to the first non-Read call.

| | s323 | s324 |
|---|--:|--:|
| Compactions (steps.csv pipeline bucket: 135 / 91) | 134 | 89 (one session has 40) |
| Median window | 51 s | 54 s |
| Mean window (s324 excludes one 9,887 s idle) | 52 s | 58 s |
| Calls | 4.6 | 5.2 |
| Read KB | 42.8 | 55.3 |
| Median time to first mutating call | 88 s | 91 s |
| Window total | 1.95 h | 1.41 h |
| Advisor result after compaction | median 29 s, 0.84 h | median 19 s, 0.40 h |

The advisor latency change is not attributed to any item in this step. The window total fell because there were 45 fewer compactions, not because each was cheaper.

Extractor classes: compaction-recovery 2.22 h / 566 calls → 1.42 h / 429; step-reread 1.69 h / 684 → 1.09 h / 654. The s324 reads cost about 25 s for the snapshot (the first call after the summary, so mostly prefill), 9 s for the step file, 5 s for the digest, and 15 s of gap before the first non-read call.

## J. New opportunities
Wall clock first. Upper bounds are on s324 and overlap where stated.

1. **Take `check-owed-derivations.sh` off the start's critical path.** It ran 37 times for 34.5 tool minutes, and 8 calls were cut at 120 s. The lead re-ran it up to 3 times in one session (`0b604ed6`) to count lines. Output is the same as s323's (84 INFO, about 33 KB, 0 OPEN), so output growth is not the cause. I have not attributed why the median went from 12 s to 52 s. 0.1189.0 touched the script only for a source guard. The remedies do not depend on the cause. Run it once with `run_in_background` beside the snapshot Read, have preflight print INFO counts, and show OPEN lines only. Upper bound about 0.4 h per sprint of lead minutes (24.3 min of start time).
2. **Make the start one program.** Fold into `resume-preflight.sh` the flag removal and test, the `ls extensions/overrides` call (seen in every session I printed), the `wc` call and the snapshot read-ahead. Stop the `UserPromptSubmit` hook creating the flag for `/ai-dlc` itself. Resume calls would go from 16 to about 4. Upper bound about 10 min per sprint, excluding item 1.
3. **A handoff program that runs the commit, snapshot-finalize assertion, foreground push, resume line, flags and `.driver` touch.** Of the 144.1 min, 32.5 is push-call time. Non-push is about 111 min. Roughly 85 min per sprint is a ceiling with 2 min per handoff left in. One handoff (`aaafe3c2`, 27 min) had 3 operator turns. There were 18 advisor calls in 13 handoffs.
4. **Auto-trim at snapshot write instead of refusing.** It would move the oldest Recent Activity lines in the same call. Ceiling is the 346 move-carrying calls. They mostly carry other ops, so the real saving is smaller. Check the readers of Recent Activity first: `gate_run.py` and `label-source-check.sh` name it, and I have not read them.
5. **A join program that deletes or statuses the In-Flight row.** Row-delete calls cost 30.3 min (123 calls, s323 15.9 min) plus 16.2 min for other row ops.
6. **Narrow the post-compaction reads further, not by injection.** The `_gate-procedures.md` re-reads are the biggest left: 78 reads, 615 KB after compactions in s324. Each recovery costs about 15 s of reads. Cutting the digest and step reads entirely saves 0.37 h per sprint at most.
7. **The 40 compactions in session `a8a5d24b`** (13 h, 11-24 to 11-25) carry about 45% of s324's compactions. That is for the lead-time reader.

[PART 1 of 2 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:35:52.460Z -->

step-route: summary, top findings, scratch dir (full text in my final reply)
Summary: 0.1194.0 resume-preflight.sh and route-fresh-start.md were installed for all of s324 and work (resume 16 calls vs 32, 3.6 vs 3.8 min median), but check-owed-derivations.sh now takes 24.3 of 54.0 start minutes. Handoff is unchanged (no script). Snapshot budget-at-write is a refusal, not an auto-trim, and snapshot time is flat per active hour.
Top findings:
1. check-owed-derivations.sh: 37 calls, 34.5 tool min, median 52 s (s323 12 s), 8 hit the 120 s ceiling; 0 OPEN, 84 INFO as in s323; cause of slowdown not attributed. Run once in background / print counts: ~0.4 h/sprint.
2. Recovery: 89 compactions (s323 134), median window 54 s vs 51 s, 5.2 calls, 55 KB read; reads are only ~15 s of ~56 s, so the earlier 3.0 h upper bound is wrong (real ~0.37 h). Step-file bytes in first 30 calls 6.39 -> 2.44 MB, but 2.25 MB of the fall is gate-validation.md (gates as program), not the 0.1205.0 narrowing (same-file implementation.md: 39.7 -> 29.1 KB).
3. Handoff: 13 handoffs, 144.1 min, 29.5 calls each, push calls 32.5 min; no handoff script; guard fires 47, 44 before 0.1244.0 (2 after 0.1245.0).
Contradicts earlier report: CHANGELOG 0.1194.0 says the recovery hook hands a state excerpt; only a credit-only snapshot slice exists (read once). My s323 snapshot-update count 969 does not reproduce the earlier 1,343.
BLOCKER: none.
Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc

<!-- reply 2026-11-29T22:36:49.645Z -->

# step-route: complete findings (parts 1 and 2 in one reply)

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/`. `README.txt` there names each script and its output. Several figures were computed inline and are not saved as files; the lines under "Not measured" list them.

All s324 figures use `out.efQCR6` (`units.jsonl`, `segs.jsonl`, `classes.jsonl`, `steps.csv`, roll.txt) and graph's lead transcripts. roll.txt figures are unreconciled. The population is the 15 s324 pipeline sessions (skill `ai-dlc`) against 5 in s323. Counts use timestamped rows only, because `api-request-blob` rows repeat history without timestamps.

## Summary
- **Route and fresh start:** `resume-preflight.sh` and `route-fresh-start.md` shipped in 0.1194.0. They were installed before s324's first commit (0.1195.0) and worked on calls and bytes. A resume takes a median 16 calls against 32 in s323. Lead minutes to the first step-file read are a median 3.6 against 3.8, and a mean 3.7 against 5.2.
- **What ate the saving:** `check-owed-derivations.sh` took 24.3 of 54.0 non-operator start minutes (45%). It made 37 calls with a median of 52 s, against 12 s in s323. Eight calls hit the 120 s Bash ceiling. It printed 84 INFO lines and 0 OPEN, the same output as s323.
- **Handoff:** cost is unchanged. There were 13 handoffs, 144.1 minutes and 29.5 calls each, and no handoff script exists. The one-beat rule held: 0 `Agent` calls inside handoffs against 52 in s322.
- **Stop guard:** it fired 47 times in s324. 44 of those were before 0.1244.0 reached graph; there were 2 after 0.1245.0.
- **Snapshot:** writing grew with the sprint. Snapshot minutes rose 30% while active lead hours rose 28%. The budget at write is a refusal, not an auto-trim.
- **Compaction recovery:** s324 had 89 compactions in pipeline sessions against 134. Each cost a median 54 s, 5.2 calls and 55 KB of reads. Reads are only about 15 s of roughly 56 s, so the earlier report's 3.0 h upper bound for recovery was too high. The real ceiling for avoiding reads is about 0.37 h per sprint.

## I. Each proposed or decided change

| Change | Built: file:line, release | Installed at s324? | Measured s324 vs s323 |
|---|---|---|---|
| Resume pre-flight script | `core/scripts/resume-preflight.sh`; `route.md:138-142`; 0.1194.0 (`809921d2b`) | Yes. First s324 commit was 0.1195.0. | 13 resumes: 16 calls (s323 32), 3.6 min median (3.8), mean 3.7 (5.2). It ran 16 times in 14 sessions, about 1 s each. 1 FAIL: a snapshot at 103% of budget plus an in-place marker, about 3 min. Start snapshot ops 6.9 → 0.9 min. check-owed 1.8 → 24.3 min. |
| Fresh-start path in its own file | `route-fresh-start.md` (36,398 B); `route.md` 53,509 → 15,620 B; 0.1194.0 | Yes | `route.md` bytes read per start 39 → 15 KB (reads per session 3.8 → 2.5). 2 fresh starts: 3.5 min lead median, plus 4.1 min operator ask, 64 calls in all. |
| Snapshot budget enforced at write | `snapshot-update.sh:866-882` refuses an over-ceiling write and does not move lines; 0.1194.0 | Yes | Snapshot class 3.56 → 4.73 h (1,255 → 1,652 calls). My own gap-plus-run measure: 182.5 → 237.2 min, which is 3.95 → 4.02 min per active hour, so flat. 43 budget refusals (s323 0). 346 calls carry a move (s323 58). 40 follow a budget refusal, and 54 are move-only. |
| Handoff is one beat, then stop | `handoff.md:68-71`; 0.1194.0 | Yes | 0 `Agent` calls in handoffs. 13 handoffs, 144.1 min (s323 4 handoffs, 35.8 min). Median 9.6 min. Push-call minutes 32.5. |
| Guard treats a live backgrounded push as pending | `ai-dlc-continue.sh:178-263`; 0.1194.0 touched it (+115 lines); re-arm fix 0.1244.0 (`aae772918`) | 0.1244.0 arrived with 0.1245.0 on 11-25 19:28 EST | 40 "push has NOT landed" fires; 0 had an open background push. Control: 18 of 77 pushes were moved to background. Fires fell from 47 to 2 after 0.1245.0. The background-push clause is untested because no instance arose. |
| Recovery hand-off by state excerpt | NOT built as proposed. Only a snapshot slice (`ai-dlc-recover.sh:906-930`, 0.1194.0), which is coverage credit only. | n/a | The slice was Read once in 89 compactions. The hook still mandates the snapshot Read first. The 0.1194.0 CHANGELOG sentence about a state excerpt overstates this. |
| 0.1205.0: re-read only the step-file section | `ai-dlc-recover.sh:309-379`; `ai-dlc-recover-gate.sh` | Yes, from 0.1205.0 | 66 of 89 compactions had a narrowed mandate. Same file, `implementation.md` recoveries: 39.7 KB per compaction (s323, n 48, whole-file mandate), 29.1 narrowed (n 35), 84.2 whole (n 5). Step-file bytes in the first 30 calls: 6.39 → 2.44 MB. Of the 3.95 MB fall, 2.25 MB is `gate-validation.md` (2.70 → 0.45 MB), from gates running as a program rather than from the narrowing. |
| Advisor tool loaded at session start | `SKILL.md:452`, as an instruction; the ToolSearch call remains | Yes | ToolSearch at start in 14 of 15 sessions, 0.6 min in all. |
| SKILL.md as a small core | 72,688 B → 61,895 B (0.1194.0) → 39,073 B (0.1200.0, `34d544aa6`); the proposal was about 8 KB | Yes, from 0.1201.0 | `postTokens` after compaction rose from median 45K to 54K. I have no explanation, so the shrink is not an achieved token effect. |
| Pause flag not created for the `/ai-dlc` invocation | NOT built (`SKILL.md:435-442` still asks for 2 Bash calls) | n/a | 2 calls in 14 of 15 starts, 5.1 min in all. |
| `handoff-run.sh` | NOT built. Control: `ls core/scripts \| grep -i handoff` returns only `validate-handoff-evidence.sh`; `grep -c handoff-run` returns 0. | n/a | 29.5 calls per handoff against 25.5. |
| Snapshot rows written by programs (BL-819) | `ai-dlc-inflight-row.sh` writes row adds. Row delete and row status are still typed by the lead. | Yes | Lead `--row-delete` ops 106 → 494, `--row-status` 44 → 122. |

**Compactions and recovery.** I count 89 compactions in s324 pipeline sessions against 134 in s323. steps.csv's pipeline bucket gives 91 and 135, so I am 2 and 1 off the extractor. Including non-pipeline lead sessions, s324 has 100. One session, `a8a5d24b`, accounts for 40.

| | s323 | s324 |
|---|--:|--:|
| Window A median (summary record → first non-Read call) | 51 s | 54 s |
| Window A mean (s324 excludes one 9,887 s idle gap) | 52 s | 58 s |
| Window A calls | 4.6 | 5.2 |
| Window A read KB | 42.8 | 55.3 |
| Window A total | 1.95 h | 1.41 h |
| Median to first mutating call (window B) | 88 s | 91 s |
| Advisor result after compaction, within 30 calls | median 29 s, 0.84 h (98 of 134) | median 19 s, 0.40 h (80 of 89) |

The total fell because there were 45 fewer compactions, not because each was cheaper. The advisor latency change is not attributed to any item in this step.

- **Per-compaction read bytes:** s324 window A read KB is 55.3 against 42.8 in s323. The digest part rose from 8.4 to 14.9 KB, consistent with 0.1241.0 crediting only a digest read to the end.
- **Time split per compaction:** about 25 s for the snapshot Read (it is the first call after the summary, so mostly prefill), 9 s for the step file, 5 s for the digest, and 15 s of gap before the first non-read call.
- **Extractor classes:** compaction-recovery 2.22 h / 566 calls → 1.42 h / 429. Step-reread 1.69 h / 684 → 1.09 h / 654.
- **By engine bin (s324):** 61 of the 89 compactions ran on 0.1229 to 0.1235, so most of what I measured is the 0.1205.0 and 0.1229.0 behaviour, not 0.1257.0 and later. Bin medians stayed between 46 and 69 s.

## J. New opportunities
Wall clock first. Upper bounds are on s324 and overlap where stated.

1. **Take `check-owed-derivations.sh` off the start's critical path.**
   - It ran 37 times for 34.5 tool minutes, and 8 calls were cut at 120 s.
   - The lead re-ran it up to 3 times in one session (`0b604ed6`) to count lines.
   - Output matches s323 (84 INFO, about 33 KB, 0 OPEN), so output growth is not the cause. I have not attributed why the median went from 12 s to 52 s.
   - 0.1189.0 touched the script only for a source guard.
   - The remedies do not depend on the cause: run it once with `run_in_background` beside the snapshot Read, have preflight print INFO counts, show OPEN lines only, and pass an explicit timeout.
   - Upper bound about 0.4 h per sprint of lead minutes (24.3 min of start time).
   - Control for the zero: the same output carried `INFO_LINES=84`, so the INFO match was live and `OPEN_LINES=0` is a real zero.
2. **Make the start one program.**
   - Fold into `resume-preflight.sh` the flag removal and test, the `ls extensions/overrides` call, the `wc` call and the snapshot read-ahead.
   - Stop the `UserPromptSubmit` hook creating the flag for `/ai-dlc` itself.
   - Resume calls would go from 16 to about 4. Upper bound about 10 min per sprint, excluding item 1.
3. **A handoff program** that runs the commit, snapshot-finalize assertion, foreground push, resume line, flags and `.driver` touch.
   - Of the 144.1 min, 32.5 is push-call time. Non-push is about 111 min.
   - Roughly 85 min per sprint is a ceiling with 2 min per handoff left in.
   - One handoff (`aaafe3c2`, 27 min) had 3 operator turns. There were 18 advisor calls in 13 handoffs.
4. **Auto-trim at snapshot write** instead of refusing, moving the oldest Recent Activity lines in the same call.
   - The ceiling is the 346 move-carrying calls. They mostly carry other ops, so the real saving is smaller.
   - Check the readers of Recent Activity first. `gate_run.py` and `label-source-check.sh` name it and I have not read them.
5. **A join program that deletes or statuses the In-Flight row.** Row-delete calls cost 30.3 min (123 calls; s323 15.9 min), plus 16.2 min for other row ops.
6. **Narrow post-compaction reads further.**
   - The biggest left are `_gate-procedures.md` re-reads: 78 reads, 615 KB after compactions in s324 (s323 97 reads, 817 KB).
   - Each recovery spends about 15 s on reads. Cutting the digest and step reads entirely saves 0.37 h per sprint at most.
7. **Compaction clustering.** The 40 compactions in session `a8a5d24b` (13 h, 11-24 to 11-25) carry about 45% of s324's total. That is for the lead-time reader.
8. **Challenging whether the lead needs the step file for the mechanical parts.**
   - At resume the lead reads `route.md` (15.6 KB, 2.5 reads) only to learn to run one script, read the snapshot and read the named step file.
   - A resume could be one program that prints the target step file and sub-step, then the lead Reads that file.
   - `route.md:35-55` and `:64-69` carry measurement prose that resident-context rules exclude.
   - `.driver/handoff` does have readers: `ai-dlc-continue.sh:658` and `ai-dlc-driver-signal.sh`. The 0-byte file in graph (Nov 28 19:51) is a completion assertion for the hook, not dead.

## A. What the step is told to do
Sizes: `route.md` 15,620 B, 158 lines, 0 fences. `route-fresh-start.md` 36,398 B, 614 lines, 1 block. `handoff.md` 9,387 B, 155 lines, 1 block. `_dispatch-protocol.md` 22,250 B, 352 lines, 0 fences; it is invoked by `implementation.md`, not by route or handoff. `SKILL.md` 39,407 B, 457 lines. Graph's `route.md`, `handoff.md`, `route-fresh-start.md` and `_dispatch-protocol.md` are byte-identical to the engine at 0.1281.0 (`cmp`). I read the step files at 0.1281.0 and checked s324-time sizes through git: the first s324 pull had `route.md` 15,620 B and `SKILL.md` 61,895 B, which is why s324 ran the new files.

Parts in order:
- **`SKILL.md:25-98`, post-compact protocol.** It is loaded fresh at each invocation. It says the hook block is authoritative and the digest and `SKILL.md` Reads are the fallback.
- **`SKILL.md:433-457`, INITIALIZATION.**
  - `:435-442` removes the pause flag with 2 Bash calls.
  - `:444-450` loads consumer layers.
  - `:452` loads the advisor tool.
  - `:454-457` reads `route.md`.
- **`route.md:31-55`, Step 0 entry token.** `handoff` goes to `handoff.md`; `resume` continues. Lines 48-55 are measurement rationale.
- **`route.md:57-116`, Step 0 paths 1-5.**
  - Resume dispatch (`:70-103`) reads `current_step_file`, acknowledges, and reconciles each In-Flight row.
  - `:82` arms a wait beat.
  - `:87-95` discharges `stopped` rows by hand.
  - `:99-100` reads the step file.
- **`route.md:118-154`, Step 0a.**
  - `:138-142` runs the script, which does checks 1, 3, 4, 5, 6 and 7.
  - `:144` is check 2, the lead's full snapshot Read.
  - `:146` is the trim remedy.
  - `:148` is the pause-flag plus HARD_BLOCK arm.
  - `:150` gives the replies.
  - `:152` is the owed derivations run and show.
- **`route.md:156-158`, fresh-start pointer.**
- **`route-fresh-start.md`.** Step 1 (`:11`), Step 1a budget gate (`:23`), Steps 2-5 (`:93-239`), Step 6 compose and begin (`:240-607`, about 60% of the file), and failure modes (`:608`).
- **`handoff.md:27-141`, five steps.**
  - Step 1 (`:27-71`): bounded join beat, TaskStop, row rewrite, one-beat rule.
  - Step 2 (`:72`): commit.
  - Step 3 (`:74-119`): finalize snapshot, push `-u origin HEAD` in the foreground, with the REFUSED and BLOCKED arms.
  - Step 4 (`:120-130`): resume line and `.driver/handoff` touch.
  - Step 5 (`:131-141`): pause flag and marker removal.
- **Graph extensions.**
  - `route-domain.md` (3,001 B, 53 lines): `has_ready_sprint` and intensity path lists, used only on fresh start.
  - `route-push.md` (5,073 B, 96 lines): stale-snapshot no-read, and Step 6 snapshot reset plus ECS deploy baseline. Fresh start only.
  - `retro-push-next-sprint-prompt.md` (1,435 B): retro only.
  - `SKILL-domain.md` (7,030 B) and `SKILL-push.md` (10,106 B): rule bodies 913-932 and 919-929, loaded as rule extensions at initialization.

**Procedure a script could carry versus judgment:** nearly everything in Step 0a is mechanical. The pause flag, preflight checks, owed-derivations run, stopped-row discharge, resume line, flags and handoff commit and push are mechanical. Judgment is the failure replies, the stale-row decisions, and the scope confirmation in fresh-start Step 6.

## B. What each part cost
Lead active minutes by `segs.jsonl` segment step:

| Segment | s321 | s322 | s323 | s324 |
|---|--:|--:|--:|--:|
| route | 10.3 | 48.4 | 23.4 | 45.2 |
| handoff | 83.8 | 81.4 | 35.7 | 77.2 |

s324 also has a `route-fresh-start` segment of 0.073 h active and a `gate-validation[handoff]` segment of 1.065 h active; the latter is outside this step's cost.

Start phase, first record to first step-file Read, in minutes (my `start2.py`):

| | s322 (7 sessions) | s323 (5) | s324 (15) |
|---|--:|--:|--:|
| Total | 58.1 | 26.3 | 58.5 |
| check-owed | 7.1 | 1.8 | 24.3 |
| pause flag | 3.1 | 2.3 | 5.1 |
| `route.md` reads | 2.1 | 1.2 | 2.4 |
| Snapshot read | 1.2 | 0.8 | 1.4 |
| resume-preflight | n/a | n/a | 1.2 |
| Snapshot ops | 14.8 | 6.9 | 0.9 |
| AskUserQuestion (operator wait) | 9.2 | 1.0 | 4.5 |
| ToolSearch | 0.0 | 0.2 | 0.6 |

- **Resume against fresh:** s324 resume (n 13) is 48.6 lead min, median 3.6, 218 calls. s324 fresh (n 2) is 7.0 lead min, median 3.5, 64 calls, with 4.1 min of operator ask removed. s323's 5 sessions were all pre-preflight: 26.1 lead min, median 3.8, 161 calls.
- **Start to first call:** median 15 s, sum 4.2 min over 15 sessions (s323 median 18 s, 1.9 min over 5).
- **Handoff:** s324 handoffs run 144.1 min (s323 35.8, s321 196.6). The s322 figure, 573.7 min in my window against 434 in the earlier report, is a different window and is not reconciled.
- **Per handoff in s324:** advisor 18 calls, snapshot-update 63, TaskStop 5, wait beats 3, guard fires 15 inside the window (12 in `aaafe3c2`).
- **Spawns:** none in route or handoff. Operator wait is the AskUserQuestion time above.
- **Critical path:** start and handoff sit entirely on the critical path, because the lead is otherwise idle.
- **Not separable:** the model's generation gap and tool run time. I attribute each interval to the call that follows it.

## C. What each part produced
- **Resume-preflight output:** `PREFLIGHT OK` or `FAIL` lines, read by the lead only.
- **Owed-derivations output:** INFO and OPEN lines, shown to the user and read by no later script.
- **The pause flag:** read by the Stop hook and the driver signal.
- **Snapshot writes:** read by `recover.sh`, `continue.sh`, the handoff guard and the context sensor.
- **Handoff:** the pushed branch, the snapshot, the resume line, `.handoff-in-progress`, `.driver/handoff` and the pause flag.
- **Fresh start:** the routing record and the snapshot reset, which is `ai-dlc-reset-snapshot.sh` in graph.

## D. Who reads it
- `.driver/handoff` is read by `ai-dlc-continue.sh:658` and `ai-dlc-driver-signal.sh`, so it is not unread.
- `Recent Activity` is named by 10 scripts and hooks in `core/` (control: `Pipeline Position` is named by 14). New since the earlier report: `gate_run.py` and `label-source-check.sh` name it. I have not read them, so I make no unread claim.
- The check-owed output has no later reader in what I examined. In s324 the lead re-ran it only to count lines.
- The extension files `route-domain.md` and `route-push.md` are read only on fresh start. Graph's `README.md` under extensions was Read 7 times in 15 sessions, 53 KB, and I did not trace why.

## E. What each part caught
- **resume-preflight:** 1 FAIL in 16 runs, the budget at 103% plus an in-place marker in `d624a92f`. It cost about 3 min, including the lead Reading the script.
- **check-owed:** 0 OPEN in every s324 output I checked (control: INFO matches on the same output).
- **Stop guard:** 47 fires in s324, and a re-arm defect fixed in 0.1244.0 (44 before, 2 after).
- **Post-compact advisor:** the earlier report's 49 CAUGHT in s323 stand as its hypothesis. I did not re-read advice text for s324.
- **Scope confirmation in fresh start:** the earlier catch (the 7-day misread sprint, `route.md` history) is not re-derived here.
- **Other parts:** I did not find a catch for the 2 pause-flag calls or the advisor ToolSearch.

## F. Verdicts

| Part | Verdict | Hours / dollars | Could be lost | File:line |
|---|---|---|---|---|
| check-owed at every resume | SCRIPT and MOVE (background; counts only) | up to 0.4 h per sprint, $0 (local lead) | OPEN rows shown late | `route.md:152` |
| Pause-flag create and remove | CUT | 5.1 min per sprint | Stop hook treats the invocation as a stall | `SKILL.md:435-442` |
| Preflight, route read, snapshot read | SCRIPT into one program | about 10 min per sprint | none found | `route.md:138-144` |
| Handoff steps 2-5 | SCRIPT | up to 85 min per sprint | the REFUSED and BLOCKED arms need the lead | `handoff.md:72-141` |
| Snapshot budget at write | SHRINK (auto-trim) | up to 0.9 h | a trim that destroys state | `snapshot-update.sh:866-882` |
| Row delete and status | SCRIPT in the join | up to 0.77 h | none found | `handoff.md:47-62`, join scripts |
| Narrow step read after compaction | KEEP, extend (digest, `_gate-procedures.md`) | 0.37 h at most | stale beliefs; not shown to be removed | `ai-dlc-recover.sh:309-379` |
| Fresh-start file | KEEP | n/a | n/a | n/a |
| SKILL.md core | SHRINK further, tokens only | unmeasured | rule bodies | `SKILL.md` |

## G. The step as a whole: smallest version that keeps every earned catch
- One start program: remove the flag, run preflight, print Position and In-Flight state, and start the owed-derivations check in the background.
- One handoff program, with the lead keeping only the BLOCKED and REFUSED replies.
- The budget enforced by trimming at write, with the lead's writes limited to Open Items and Locked Decisions.
- The recovery mandate as is, since the earned catches (the skipped-reads cases) are about skipped reads.

## H. Not measured, and whether it was available
- Whether the 8 check-owed timeouts follow corpus growth: available by running the script on a scratch copy, not run (the standing rule forbids timing runs).
- The s321 and s322 resume split with the same definitions: available, not run (my start table covers s322 to s324).
- Whether checks 5, 6 and 7 ever fired in s324: available from the 16 preflight results, and none printed a check 5, 6 or 7 fail; I did not scan s321-s323 text.
- The `postTokens` rise from 45K to 54K: not explained. Whether the lead model or the story mix is responsible is available from `leadmodel.csv`, not examined.
- The lead dollar cost: the lead ran locally, so every lead figure is wall clock at $0. Advisor dollars are not in `spawns.jsonl`.
- Advisor R catch rate for s324: available, not read.
- I did not read graph's `SKILL-domain.md` and `SKILL-push.md` rule bodies beyond their headings.

**Reproducibility notes.**
- **Contradictions with the earlier report.**
  - My s323 snapshot-update count (969 by `snap.py`) does not reproduce the earlier 1,343 or its 98 `--help` calls (I get 79). I report mine as unreconciled and use the same method on all four sprints.
  - My s323 session start (26.3 min over 5 sessions) is close to the earlier 28.1.
  - The earlier 3.04 h recovery window equals about 150 compactions at 73 s mean; mine is 134 at 52 s mean, both on the same median.
- **Figures computed inline** and not saved as scripts: the check-owed per-call timings and outputs, the ToolSearch and Read lists at start, the advisor-after-compaction latency, the snapshot gap-plus-run minutes by kind, the engine-version bins, the resume-preflight result list and the background-push count. These could not be re-run from files.
