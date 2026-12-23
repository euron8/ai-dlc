<!-- reply 2026-12-23T06:38:59.009Z -->

**Reader: route, handoff, recovery and snapshot (s327 to the pin, all on engine 0.1350.0)**

## Summary
- **Compaction is now the big cost in my area.** s327 had 74 compactions in 23.9 lead-active hours, or 3.1 an hour, against 1.7 in s325 and 1.75 in s326. Getting from a compaction back to real work took a median of 168 s, 4.05 h in total. The s325 total was 2.81 h.
- **Every lead commit now takes about 23 s.** It was about 1 s in s325 and s326. Over 136 commits that is about 46 minutes of extra waiting. I did not find the cause.
- **The pipeline writes 115 MB work files into the repository.** It ships no rule to keep them out of commits. One handoff stuck for about 18 minutes while the secret scanner chewed on them.
- **Two earlier fixes worked.** Resume no longer reads the 50 KB owed-derivations file, and the 300-second snapshot writes did not recur.
- **The nine handoff commits are five handoffs.** The pairs happen because the lead commits, then asks the advisor, then has to commit again.
- **The lead is a local model in all five pipeline sessions.** Its dollar figures below are token equivalents at the sonnet price, not money spent.

## Population and controls
- **Sessions:** 16 s327 lead sessions, of which 5 are pipeline (`fb59fa3a`, `4eb4a9a3`, `3616ea71`, `41f7cec6`, `e295338f`) and 11 are update or other.
- **`fb59fa3a`:** it carries no `ai-dlc` skill tag, so I forced it into the pipeline set. A skill-tag filter alone gives 54 compactions instead of 74.
- **Engine:** all five pipeline sessions ran after the 0.1350.0 reconcile (Dec 13 05:16Z) and before the next one (Dec 22 18:31Z).
- **Reproduction control:** the retargeted scripts give s325 53 compactions and 13 handoffs, and s326 39 and 2, matching the predecessor.
- **Scripts:** `/private/tmp/claude-501/s/993211726063/scratchpad/route-handoff.Ri0965/` (see `README.txt`).

## 1. Session starts and resumes (`start2.py`, `startprod.py`, `startreads.py`)

| | s324 | s325 | s326 | s327 |
|---|--:|--:|--:|--:|
| Pipeline sessions (resume / fresh) | 13 / 2 | 11 / 2 | 2 / 1 | 4 / 1 |
| Start minutes, total | 58.5 | 130.6 (100.9 operator ask) | 9.3 | 10.8 |
| Median min, resume to first productive call | 5.3 | 3.2 | 2.7 | 3.9 |
| Owed-check minutes | 24.3 | 0.6 | 0.1 | 0.1 |
| `owed-derivations.last` reads | 1 | 15 | 8 | **0** |
| KB read per resume (median) | 115 | 134 | 203 (n=1) | 120 |

- **s327 calls to the first productive call:** 28, 36, 45 and 58 on the four resumes.
- **What the start reads:** step files 48 KB, snapshot 24 KB, route files 18 KB, other 59 KB.
- **BL-819 item 33 (INFO rows at resume):** built in 0.1349.0 and engaged.

## 2. Handoffs (`hand.py`, `handcls_each.py`, `res327.py`)
- **Count and cost:** 5 handoffs, 202 calls (median 26, range 10 to 94). Active time is about 63 min: 53.3 min after dropping gaps over 600 s, plus one 601 s push that the cap dropped.
- **By handoff, active minutes:** `fb59` 25.4, `4eb4` 4.1, `3616` 18.5, `41f7` 4.1, `e295` about 11.
- **Where the time goes:** other Bash 24.4 min (mostly the stuck commit), push 18.7, `handoff-run.sh` 5.6, snapshot writes 4.3, advisor 3.3, reads 3.2.
- **Why the pairs:**
  - `e295`: commit at 15:19:42Z, the advisor asked for one more snapshot line, recommit at 15:20:18Z.
  - `3616`, 04:47Z: commit, the advisor asked for the operator ruling to be checked on disk, edits, recommit.
  - `3616`, 16:38Z: commit, the advisor asked for a timestamp correction, recommit. This was the same handoff, resumed by "complete the handoff".
  - The cause is `handoff.md:72-85`, which puts the commit (step 2) before the advisor consult (before the push).
- **The `3616` push was refused** by the pre-push hook at 04:53Z. `handoff-run.sh blocked` committed, tried the remedy, rolled back and paused. The operator completed it 11.7 h later.
- **What a handoff writes:** snapshot, snapshot history, logs, `pending.md`. The next resume reads the snapshot and, in some cases, the handoff line.

## 3. Compactions (`recov*.py`, `comp.py`, `fill.py`)

| | s324 | s325 | s326 | s327 |
|---|--:|--:|--:|--:|
| Pipeline compactions | 89 | 53 | 39 | **74** |
| Per lead-active hour | 1.50 | 1.66 | 1.75 | **3.09** |
| Summary to first non-Read call, median / total | 54 s / 1.41 h | 55 s / 0.80 h | 36 s / 0.50 h | 36 s / 0.82 h |
| To first mutating call, total | 2.73 h | 1.40 h | 0.88 h | 1.71 h |
| To first productive action, total | 4.72 h | 2.81 h | 1.80 h | **4.05 h** |
| Calls to productive, median | 21 | 21 | 20.5 | 25 |
| Recorded summarising time | 0.28 h | 0.25 h | 0.09 h | 0.87 h |
| Extractor `compaction-recovery` class | 1.45 h | 0.87 h | 0.49 h | 0.80 h, $12.9 |

- **"Productive"** means an Agent call, a non-snapshot Edit or Write, or a commit, push, gate or join command. It is my definition, applied alike to all four sprints. Windows over 1200 s are dropped (4 in s327).
- **Share of lead-active time:** summarising plus reaching productive work is about 4.9 h of 23.9 h (21%), against about 9 to 10% in s325 and s326. This is approximate, because the two clocks cap gaps differently.
- **Summarising time:** 37 of the 74 boundaries record a duration of zero, so 0.87 h is a floor.
- **By step, per active hour:** requirements 2.8 (s325: 2.6), stories 3.5 (2.4), architecture 3.4 (0.6).
- **Trigger:** 73 of 74 were automatic, at a median of 232K tokens before and 41K after. Those sizes are about the same as in s325 and s326, so the change is faster growth.
- **What fills the context** (transcript characters, duplicate request blobs and prompt snapshots dropped, not all attachments are necessarily in context):

| Source | s327 share |
|---|--:|
| Lead thinking | 30% (s325 21%, s326 16%) |
| Lead tool inputs | 7.5% |
| Step-file reads | 6.8% |
| Invoked skills, instructions | 6.1%, 5.2% |
| Engine rule reads, hook text | 4.2%, 4.1% |
| Bash reads, snapshot reads, artifact reads | 3.9%, 3.7%, 3.5% |

- **Growth per active hour, excluding thinking:** 1.74 MB against 1.37 (s325) and 1.17 (s326). Both thinking and reading grew.
- **Step re-reads:** 446 step-chunk reads, 166 of them exact repeats within one session. `requirements.md@321` was read 29 times and `stories-test-strategy.md@1` 28 times. `gate-validation.md` totalled 1.1 MB and `_gate-procedures.md` 0.8 MB.
- **What the recovery window is made of (s327, 4.14 h):**

| Calls in the window | Hours | n |
|---|--:|--:|
| Bash read and state queries | 1.39 | 581 |
| Other Bash | 0.51 | 251 |
| Advisor | 0.46 | 75 |
| Snapshot reads | 0.35 | 187 |
| Step and extension reads | 0.27 | 242 |
| Other reads | 0.27 | 176 |

  Of the 688 read-only Bash calls counted up to the first productive action, 316 touched planning artifacts. The lead is rebuilding the state of the current round by hand.
- **"34th recovery" (`fb94e28f9`):** this is the lead's own running counter in snapshot activity rows. 39 snapshot calls mention recovery, and 18 set `context_reminders_sent`, which `ai-dlc-recover.sh:735-740` asks the lead to reset.

## 4. Snapshot writes (`snaptime.py`, `snap.py`, `err.py`, `commits.py`)

| | s324 | s325 | s326 | s327 |
|---|--:|--:|--:|--:|
| `snapshot-update.sh` calls | 1188 | 885 | 411 | 502 |
| Errored | 103 | 44 | 31 | 48 |
| Back-to-back calls | 324 | 318 | 87 | 192 |
| Extractor `snapshot` class | 4.80 h | 3.13 h | 1.35 h | 1.51 h, $29.9 |
| Share of lead-active | 7.2% | 9.7% | 8.4% | 6.3% |
| Bare calls over 10 s | 63 | 39 | 27 | **1** |

- **Item 31 (back-to-back):** still present, 192 calls and 17.9 min.
- **Budget refusals:** 9 (keyword count, fuzzy), against 120 in s325 and 8 in s326.
- **`--help`:** 70 calls, 111 KB, 3.6 min. 65 were bare `--help`; 0.1349.0's `--help <op>` was used 5 times.
- **Chore commits you named** (`ebe71bd59`, `6294852d5`, `9819e20a9`, `aebf2253b`): under 6 lead minutes together. `fb94e28f9`'s 8.2 min was mostly filing a push candidate. This is not a cost worth a change.

## 5. Pause flag and pause turns (`engaged.py`)
- **What 0.1349.0 changed:** the Stop hook blocks once a pause turn that ends on neither a question nor an `Operator action:` line. Reversible decisions proceed after 30 minutes as `DECISION PENDING`.
- **Engagement:** the lead touched the pause flag itself twice. Both turns asked `AskUserQuestion`, one after 12 h overnight. The new block never fired (control: 35 other Stop-hook blocks were counted), and `DECISION PENDING` was never used (control: one `Operator action:` line was found). There is no evidence either way.
- **Other Stop fires:** "ended your turn without a tool" 17 times, about 7 min. Handoff guard 16 times, 11 of them during the stuck commit.

## 6. What 0.1343.0 to 0.1350.0 changed, and whether it engaged
| Change | Engaged in s327? |
|---|---|
| Resume shows owed counts only | Yes: 0 reads |
| `--help <op>` | Barely: 5 of 70 |
| Gate close copies context-reminder fields | Not measured; the post-compaction reset is still done by hand |
| `retro-close.sh land` with hook-dirtied files | Not run (no retro yet) |
| Pause-turn block and timed decisions | No data (above) |

Releases 0.1351.0 to 0.1368.0 had not run in a pipeline step. 0.1359.0 also changes the snapshot check, history moves of unstamped entries, and handoff recognition: built, not yet run.

## Findings, tiered

**DEFECT**
1. **Commits take about 23 s.** 136 lead commit calls outside `handoff-run.sh`: median 22.7 s and 49.3 min total, against 1.1 s / 9.7 min (s325) and 0.8 s / 4.6 min (s326). It is slow in every s327 pipeline session and fast in the update sessions. A one-file, 15-line commit took 23 s. The pre-commit config did not change. Cause unmeasured.
2. **115 MB `*.merge-subjects.tsv` files.** `gate_adjudication.py:1832-1849` writes them into `_bmad-output/gate-adjudication/` (about 900K rows each, three on disk). `handoff-run.sh:124` runs `git add -A`. The consumer added a local `.git/info/exclude` rule; I found no ignore rule shipped by the engine. In `fb59` the commit started at 21:15:58Z and succeeded only after 21:37Z.
3. **The compaction rate doubled** (section 3).

**NOTE**
- Large tracked logs are committed with every handoff: `.artifact-writes.jsonl` 27 MB, `spawn-ledger.jsonl` 6 MB.
- A compaction at 04:42:46Z, in the middle of a handoff, hid the operator's `handoff` message from the advisor, which cost about 10 verification calls.

## Opportunities (per sprint, all UPPER BOUND; lead dollars are token equivalents)

| # | Change | Hours | $ | Where |
|---|---|--:|--:|---|
| 1 | Generated recovery state block (below) | 2.7 | ≤ $13 | `core/hooks/ai-dlc-recover.sh:638-690` |
| 2 | Cut context growth, back to 1.75 compactions an hour (32 fewer) | 1.9 | ≤ $10 | step-file section sizes, repeated re-reads, `ai-dlc-recover.sh:380` |
| 3 | Find and remove the commit delay | 0.75 | none (waiting) | cause first; graph git hooks or engine commit hooks |
| 4 | Scripts write the state they change (teammate rows, history moves, reminder reset) | 0.5 | ≤ $15 | `snapshot-update.sh`, the dispatch and join scripts, `ai-dlc-recover.sh:735-740` |
| 5 | Merge back-to-back snapshot writes (item 31) | 0.3 | ≤ $6 | `snapshot-update.sh` callers |
| 6 | Ignore or move the merge-subjects files | 0.3 per stuck handoff | none | `gate_adjudication.py:1841`, installer ignore rule |
| 7 | Advisor consult before `handoff-run.sh commit` | 0.1 | under $2 | `core/skills/ai-dlc/steps/handoff.md:72-85` |
| 8 | Bare `--help` prints one line per op | 0.06 | under $2 | `snapshot-update.sh` usage printer |

Rows 1 and 2 overlap, as do 4 and 5. Do not add them.

**Should recovery be one generated digest?** Yes, for state, not for rules. A script can emit about 4K tokens: step and section, current round directory, records present, live teammates, last commit, next command. The lead spends 581 read-only calls rebuilding exactly this. The mandated snapshot and step reads (0.6 h together) are the smaller part. The 23 KB rules digest costs only 0.08 h.

**Should scripts write the snapshot?** For mechanical state, yes. Teammate rows (101 calls), history moves (43) and reminder resets (18) need no judgment. Decisions and activity notes should stay with the lead. The whole snapshot tool time is 55 min, so this is a small gain.

## Not measured, and whether it was available
- **Cause of the 23 s commits:** not available under the no-timing rule; `pre-commit` and hook output record no duration.
- **Whether the local lead's thinking is re-sent in context:** not established, so its 30% share may overstate its effect on compaction.
- **Which re-reads were causally avoidable:** available by replaying sessions, not done.
- **Commit latency of subagent commits:** available, not read.
- **The reminder-field copy at gate close:** available in the gate transcripts, not read.

My one closing `advisor` call returned instructions meant for the lead session (architecture and reconciler readers). I did not act on them; you may want to know the advisor can cross sessions this way.
