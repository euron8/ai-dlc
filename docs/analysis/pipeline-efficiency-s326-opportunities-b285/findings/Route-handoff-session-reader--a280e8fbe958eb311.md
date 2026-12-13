<!-- reply 2026-12-12T22:04:46.948Z -->

**Reader route-handoff-session: s325 and s326 against s324. Scripts and README are in `/private/tmp/claude-501/s/585330788598/scratchpad/route-handoff-session.YLADA5/`.**

## Summary
- **Start and resume.** The 0.1194.0 resume script and the 0.1289.0 `check-owed-derivations.sh --summary` backgrounding held. Start time that `check-owed-derivations.sh` took fell from 24.3 min in s324 to 0.6 min in s325 and 0.1 min in s326. Median lead minutes from resume to the first productive call went from 5.3 (s324) to 3.2 (s325) and 2.7 (s326, n=2). Calls to that point did not fall: about 32, 31 and 22 (the 22 is n=2).
- **Compaction recovery.** s324 had 89 pipeline compactions, s325 53, s326 39. The median recovery window (compact summary to first non-Read call) is 54, 55 and 36 s. Total lead time in those windows is 1.41, 0.80 and 0.50 h. The per-compaction reads did not shrink (about 104 KB in the first 30 calls in all three sprints).
- **Snapshot writes.** The extractor's snapshot class is 4.80 h, 3.13 h and 1.35 h. That is 7.2%, 9.7% and 8.4% of lead-active hours, so the share has not fallen. Cost per call is flat at about 10 s, 10.5 s and 9.9 s. The hosted s326 lead is no faster per call.
- **Slow snapshot calls.** A tail of bare `snapshot-update.sh` calls over 10 s costs 20.9, 20.2 and 24.6 min per sprint (63, 39 and 27 calls). Three s326 calls ran about 300 s each. Cause unmeasured (BL-1305 item 3 is still owed).
- **Handoff.** The `handoff-run.sh` I flagged as unbuilt in s324 now exists. s325 had 13 handoffs and s326 had 2. All 15 were triggered by an operator typing "handoff". Handoff windows cost 142.1 min in s325 and 42.8 min in s326, against 144.1 min in s324.
- **Sprint close.** The s325 close was the expensive one. `retro-close.sh finish` ran slowly with no output, and the lead misread its own snapshot-update subshells as a deadlock. It killed healthy processes and then hand-built the terminal snapshot, which is where the extra chore commits came from. The s326 close ran the 0.1341.0 `finish` in one call of 108 s.
- **Biggest remaining items.** Back-to-back snapshot calls, the slow-call tail, `land` failing on hook-dirtied tracked files, the owed-derivations INFO read at every resume, and a handoff that still takes 12 to 50 calls.

## I. Which changes were built, and their measured effect

| Change | Installed? | s324 → s325 → s326 |
|---|---|---|
| 0.1289.0: `check-owed-derivations.sh --summary`, run in the background | Graph was at 0.1311.0 from 11-30 20:21 (`git log` of graph's `chore(ai-dlc-update)` commits) | Start minutes in `check-owed-derivations.sh`: 24.3 → 0.6 → 0.1 (`start2.py`). INTENDED EFFECT: YES. |
| 0.1341.0, BL-1304/1305: `finish` writes the terminal snapshot in one call and prints `FINISH:` lines | Reached graph only in `978424f3f` (12-12 09:49), so the s326 close ran it. s325 did not. | Finish to pause flag: 10.3 min, 59 calls, 5 commits (s325) → 2.0 min, 8 calls, 0 commits (s326) (`closeseq.py`). One measured close. |
| `handoff-run.sh commit/finish/blocked` | Yes, used in every s325 and s326 handoff | `handoff-run` Bash calls take 6.4 min over 13 s325 handoffs. The bundled push-and-finish still takes 12 to 63 calls. |
| 0.1341.0: mover frees room from date-only Recent Activity entries | Not installed until the very end of s326 | Budget refusals (keyword count, fuzzy): 44 → 120 → 8 (`refuse.py`). The s326 drop cannot be this change. |

## A. What the step files tell the lead to do
- **`route.md`** is 16,892 B, 161 lines, no code blocks.
  - Step 0 (lines 25-119): dispatch on the entry token, then reconcile in-flight teammate rows (74-95), run `validate-held-stories.sh` (96-98) and read the step file (102-103).
  - Step 0a (121-157): `resume-preflight.sh` (143-145), read the whole snapshot (147), the owed-derivations block (155), the trim remedy (149).
  - Fresh start is delegated (159-161).
- **`route-fresh-start.md`** is 37,387 B, 624 lines. It holds Step 1 (line 11), Step 1a (23), Steps 2 to 6 (94-249) and the failure modes (618). A resume never loads it.
- **`handoff.md`** is 11,984 B, 190 lines, with one fenced block. Its five steps:
  1. Bounded-join beat plus `TaskStop` (27-71).
  2. Finalize the snapshot and commit with `handoff-run.sh commit` (72-81).
  3. Foreground push, with `blocked` on failure (82-142).
  4. `handoff-run.sh finish` and the resume line (143-160).
  5. Pause flag and marker (161-176).
  - Almost all of it is script or branching prose. Only steps 1 and 3's failure branch need judgment.
- **Consumer layer.** `extensions/steps-domain/route-push.md` is 5,073 B (96 lines) and `route-domain.md` is 2,936 B (53 lines). Both live under `/Users/n8/git/graph/.claude/skills/ai-dlc/extensions/steps-domain/`. `route-push.md` holds the stale-snapshot no-read rule and the reset-script initialisation. Overrides: none for route or handoff.
- **Always loaded at an `/ai-dlc` start.** `SKILL.md` (39,865 B) arrives as a 39,595 B user message. It still asks for two separate pause-flag Bash calls (`SKILL.md:440-442`) and a ToolSearch for the advisor (`:452`).

## B. Cost per part

**Sessions and starts**

| | s324 | s325 | s326 |
|---|--:|--:|--:|
| Lead sessions (all kinds) | 57 | 32 | 5 |
| Pipeline sessions | 15 | 13 | 3 |
| Resumes / fresh starts | 13 / 2 | 11 / 2 | 2 / 1 |
| Lead minutes at starts, operator ask removed | 54 | 29.7 | 7.2 |
| Median min to first step-file read | 3.6 | 1.7 | 2.5 |
| Median min, resume to first productive call | 5.3 | 3.2 | 2.7 (n=2) |

- `start2.py` gives the start minutes, `start.py` the step-file read, `startprod.py` the productive call. "Productive" there means the first Agent, Edit, Write or non-read-only Bash that is not snapshot, pause-flag, preflight or chore-commit work. It is my definition, and the fresh-start rows (0.3 to 3.2 min) are the least reliable.
- Read at each resume before the first compaction: about 115 KB (s324), 134 KB (s325) and 203 KB (s326, n=1). The read calls themselves take only 1 to 2.5 min (`startreads.py`). The cost is tokens, not wall clock.
- The two pause-flag Bash calls cost 5.1, 6.1 and 0.8 min across starts.
- Whole step file read at resume (`route.md:102`): `implementation.md` in four chunks of 66 KB at the s326 resume `822ff83c`.

**Compaction recovery** (`recov_cap.py`, windows over 600 s removed; the 3 removed s325 windows are 22,000 to 33,000 s, i.e. operator waits)

| | s324 | s325 | s326 |
|---|--:|--:|--:|
| Compactions | 89 | 53 | 39 |
| Window A median / sum | 54 s / 1.41 h | 55 s / 0.80 h | 36 s / 0.50 h |
| Window B (to first mutating call) median / sum | 90 s / 2.73 h | 94 s / 1.40 h | 54 s / 0.88 h |
| Extractor class `compaction-recovery` | 1.45 h, 429 calls | 0.87 h, 247 calls | 0.49 h, 168 calls |
| Class dollars | token-eq $21.7 | token-eq $13.3 | API $13.9 |
| Advisor within first 30 calls | 80 of 89 | 42 of 53 | 35 of 39 |

- Class dollars come from `dollars.py` and `cls.py`. s324 and s325 lead calls were local, so they appear only as token-equivalent at sonnet price.
- Mean first-30-call reads per compaction (snapshot + step + digest): about 110 KB in s324, 115 KB in s325 and 105 KB in s326. The step-file part is 49 KB in s326, so the 0.1205.0 narrowing is not visible there. Narrowed mandates: 66 of 89, 27 of 53, 20 of 39.
- `step-reread` class: 1.09 h, 0.90 h and 0.27 h.

**Snapshot writes** (`snaptime.py`, `cls.py`)

| | s324 | s325 | s326 |
|---|--:|--:|--:|
| `snapshot-update.sh` calls | 1,188 | 885 | 411 |
| Tool-run minutes | 51.3 | 37.0 | 31.5 |
| Median run | 0.7 s | 0.7 s | 0.8 s |
| Gap + run minutes (upper bound; includes compounds) | 234.7 | 180.6 | 71.6 |
| Extractor `snapshot` class | 4.80 h, $95 token-eq | 3.13 h, $60.5 token-eq | 1.35 h, $27.6 API |
| Calls that directly follow another snapshot call | 324 | 318 | 87 |
| Calls with is_error | 102 | 44 | 31 |

- Bare calls over 10 s: 63 / 39 / 27, costing 20.9 / 20.2 / 24.6 min (`slow3.py`).
- The s326 three calls near 300 s (303, 314, 302 s) each carried the post-compaction `context_reminders_sent none` reset. Their results said "written" and were not errors (`res.py`). Cause unmeasured.

**Continuation log**
- Written by hooks. `hooks/ai-dlc-continue.sh:115`, `pause.sh:63`, `acknowledge.sh:71` and others append to it.
- The lead's own cost is committing it: 116 / 26 / 18 `git commit` calls naming it (`commits.py`), costing 17.7 / 6.3 / 2.4 min gap+run. Calls that only add and commit it: 41 / 12 / 8 (4.9 / 2.0 / 1.0 min).
- The lead never uses the Read tool on it (0 / 2 / 0 reads). Bash calls naming it (not add, commit or mv): 59 / 38 / 30, mostly rotation, size checks and arm-log handling (`contread.py`).
- The only designed consumer is the retro steerability audit (`retro.md:849-870`) and the rotation at `retro.md:887`. Subagents read it 0 times (`subread.py`).

**Handoffs** (`hand.py`, `handcls.py`, `trig.py`)

| | s324 | s325 | s326 |
|---|--:|--:|--:|
| Handoffs | 13 | 13 | 2 |
| Window minutes (sum / median) | 144.1 / 9.6 | 142.1 / 8.9 | 42.8 / 21.4 |
| Calls (sum) | 384 | 381 | 84 |
| Push-call minutes | 32.5 | 14.1 | 5.6 |
| Advisor calls | 18 | 13 | 3 |
| Stop-guard fires | 15 | 9 | 2 |
| `Agent` calls inside | 0 | 0 | 0 |
| Roll step row (`handoff`) | 1.5 h active, $15 token-eq | 1.9 h, $19 token-eq | 0.5 h, $8 API |

- Minutes by call class, gaps over 600 s dropped: s325 total 112.3 = other Bash 29.6, snapshot-update 21.3, push 17.4, Read 16.9, context-mode calls 10.6, `handoff-run` 6.4, advisor 6.4.
- The best-case s325 handoff (`02fa396f`) took 12 calls and 5.7 min. A 100 s lead decode before the push, a 77 s push and a 19 s advisor call made up most of it.
- A handoff costs about 9 to 12 lead minutes, plus about 3 to resume. A compaction costs about 1.5 min. The s326 hosted lead used 39 compactions and 2 handoffs, where the s325 local lead used 53 and 13. These are different leads. This is an observation, not a recommendation, because handoffs are operator-requested.

**Sprint close** (`closeseq.py`, `tail.py`, `said.py`)

| | s325 (`686d3690`) | s326 (`822ff83c`) |
|---|--:|--:|
| Retro merge to pause flag | 11.5 min, 69 calls | 8.2 min, 29 calls |
| Merge to `finish` start | 1.3 min, 10 calls | 6.2 min, 21 calls |
| `finish` to pause flag | 10.3 min, 59 calls | 2.0 min, 8 calls |
| Stop-hook fires in the window | 7 | 0 |

- **s325 chore commits, in order:** rotate (`6dc6f231b`), backfill (`90c93aef0`), finalize (`c9ea0c40a`, hand-built), continuation-log (`0a4e2a3c1`), terminal snapshot (`3320d608e`), temp-file removal (`492de71de`).
- **How s325 went wrong.** `finish` produced the first two. At 00:17:56Z the lead believed it was deadlocked, killed processes five times, then did the last four by hand. BL-1305 (`docs/backlog.md:3907-3934`) refutes the deadlock: the "child" is the `$(snapsum)` subshell. The terminal write alone was 4 min and about 35 calls.
- **s326 chore commits.** `6864a7608`, `2b86b5bb1` and `afec3a889` (finalize) were made by one `finish` call, 19:44:33 to 19:46:21.

## C. What each part produced
- **Resume.** The snapshot is read and the step file is read. The first write is a `snapshot-update.sh --set current_step_file ... --activity` line (23:56:23 in the s326 resume). The lead then commits `arm-log.jsonl`, `operator-requests-history.md`, `pipeline-continuation-log.md` and `pipeline-snapshot.precompact.md`. Those are hook-written files, committed at 23:56:25-28 in the s326 resume.
- **Handoff.** One chore commit (`handoff-run.sh commit`), a push, the `.driver/handoff` touch, the pause flag and an entry line.
- **Close.** A rotate commit, an anchor backfill, a finalize commit and a pause flag.

## D. Who reads the outputs
- **Snapshot.** The lead reads it 329 / 196 / 118 times in s324 / s325 / s326. These are mostly the three chunked reads per compaction. Subagents read it 22 / 14 / 9 times out of 16,256 / 8,324 / 2,940 Reads (`subread.py`). 18 hook files reference it. The control search for a token no file carries returned 0, and the positive search returned 18.
- **`owed-derivations.last`.** The lead read it 1 / 15 / 8 times, 16 / 231 / 133 KB, before the first compaction. Nothing consumes it: the INFO rows are display-only debt that blocks nothing. `route.md:155` orders reading it "through its last line" and showing every INFO line whenever the INFO count is above 0. It is 50,537 B on disk, with 84 INFO lines and 0 OPEN.
- **Continuation log.** See B. The hooks write it, the lead only commits it and the retro audits it.

## E, F, G. What each part caught, and verdicts
I have no catch evidence for these parts from my data. s325 shows only that the s324 handoff guard ("push has NOT landed") fired 15 times in s324 handoffs, 9 in s325 and 2 in s326. I did not classify those fires.

| Part | Verdict | Hours / dollars per sprint (UPPER BOUND unless marked) | Engine line |
|---|---|---|---|
| 1. Merge back-to-back snapshot calls | SHRINK | s325 318 calls × 10.5 s = 0.93 h, token-eq ≤ $18; s326 87 × 9.9 s = 0.24 h, API ≤ $4.9; s324 0.94 h, ≤ $18. Includes retries after refusals, so overstated. | `route.md`, `gate-validation.md` rules naming calls |
| 2. Find and bound the bare slow-call tail (>10 s) | SCRIPT or MEASURE | 20 to 25 min of tool wait per sprint (0.33 to 0.41 h). Waits near 300 s also outlast the 5-minute cache and force a re-write of the whole context (up to about $0.75 each at 150K tokens, opus). | `snapshot-update.sh`; BL-1305 item 3 |
| 3. Make `retro-close.sh land` and `merge` tolerate hook-dirtied tracked files | SCRIPT | Both closes needed 2 to 3 attempts plus stashes: s325 1.3 min and 10 calls, s326 about 2 min and about 11 calls. | `retro-close.sh:101-123`; `cmd_land` calls `git checkout main` with no handling of dirty tracked hook files |
| 4. Stop reading `owed-derivations.last` INFO rows at every resume (show counts, read the file only at retro) | CUT | s325 15 reads, 231 KB; s326 8 reads, 133 KB. Reads take about 15 s each, so ≤ 0.1 h. Tokens ≈ 58K in s325 and 33K in s326, ≤ about $2 token-eq. | `route.md:155` |
| 5. One `handoff-run.sh` call for commit, finalize, push check, flags and resume line | MERGE | s325 non-push handoff time is about 95 min; a floor of 5 min × 13 = 65 min, so ≤ 0.5 h. Dollars ≤ 13 handoffs × about $0.5 = $6.5 token-eq. Hosted s326: 2 × 2 min = ≤ 0.07 h. | `handoff.md:72-176` |
| 6. Stop the lead committing hook-written files (arm-log, continuation-log, history, precompact) | MOVE or SCRIPT | Combined `commits.py` continuation-log class 17.7 / 6.3 / 2.4 min; the pure add-and-commit subset is 4.9 / 2.0 / 1.0 min. Hook or `snapshot-update.sh` commits them. | `ai-dlc-continue.sh`, `snapshot-update.sh` |
| 7. Drop the pause-flag `rm` plus test (two Bash calls) at `/ai-dlc` start | MERGE | 5.1 / 6.1 / 0.8 min per sprint (≤ 0.1 h). | `SKILL.md:440-442` |
| 8. Narrow recovery reads further (digest 23 KB, step file 49 KB, both first 30 calls) | SHRINK | ≤ 15 s × 39 = 0.16 h in s326. Dollars ≤ 39 × (18K tokens × ($5 + 30 × $0.2)/M) = $7.9. s325: ≤ 0.2 h. Overlaps part 5 of the previous report. | `ai-dlc-recover.sh:309-379` |

The smallest version that keeps what the steps need: resume as one program (preflight, held-stories check and the pause flag), a snapshot writer that takes the lead's ops in one call, and a handoff as one `handoff-run.sh run` call plus the beat and the push.

## DEFECT
- **s325 misdiagnosis cost.** The lead killed healthy snapshot-update subshells. `finish` printed nothing while it ran, so a slow finish looked stuck. The 0.1341.0 `FINISH: phase` lines and the one-call write address this. I have one close (s326) as evidence. The s326 close did not stall.
- **Hook-written tracked files break `land`.** Both closes hit failed `land` and `merge` cleanup because hooks re-dirtied the continuation log (s325) or compaction log and snapshot (s326). The lead stashed and re-ran, up to three times (`said.py`).
- **Three 5-minute `snapshot-update.sh` calls in s326.** Cause unmeasured.

## NOTE
- BL-1305 says snapshot calls take "20-47 s each". I found 0.7 to 0.8 s medians over all calls and 20 to 25 min per sprint in the over-10-second tail. Whoever publishes the BL-1305 outcome should use the tail figure.
- `hand.py` in the s324 scratch directory ended a handoff at the `.driver/handoff` touch. I changed the end marker to also accept `handoff-run.sh finish`, otherwise s325 handoffs read as unfinished. Figures for s323 and s324 are unchanged.
- s324 at this pin reads 133.8 h in `roll.txt`, so my s324 hours here use the extractor classes, not the s324 report's 59.0 h.

## Not measured, and whether it was available
- Which `snapshot-update.sh` calls are causally avoidable. Available, but needs replaying each snapshot state.
- The cause of the slow-call tail. Available only by instrumenting a run, which the brief forbids.
- Which handoffs the operator would have accepted a compaction instead of. Not available.
- A `handoff-run.sh` call's phase breakdown: results are not in my event stream (`ev.jsonl` keeps only result byte counts). Available in the raw transcripts, not read.
- Per-call dollars for local-lead sprints beyond token-equivalent at sonnet price. Roll prices only.
- Refusal minutes in `refuse.py`: the keyword class is fuzzy, the minute figures are gap+run for the call only and exclude the retry, so I did not use them in the table.
- The fresh-start rows (0.3 to 3.2 min to first productive call) are the least reliable figure here.
