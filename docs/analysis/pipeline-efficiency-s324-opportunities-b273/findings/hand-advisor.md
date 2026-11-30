<!-- reply 2026-11-29T22:34:22.190Z -->

**Advisor calls in sprint 324 (part 1 of 2: counts, post-compaction reading, comparison with s323)**

Reader `hand-advisor`. Read-only. All figures below come from my own scripts in the scratchpad (listed in part 2).

**Summary**
- The s324 lead made 427 advisor calls in the window (11-20 04:17Z to 11-29 21:59Z), spread over 58 lead sessions. 410 returned advice and 16 were hook errors. One call, in session 4a819174 (lead on `claude-opus-5-5`), has no result, so its time is not counted.
- Those 410 calls cost 2.84 h of foreground time, at a median of 24 s per call. Rule 32's own text says "median near 100 seconds", so that number is stale.
- The advisor was never unavailable in the post-compaction population. One call in session a8a5d24b (11-24 16:21) got "No such tool available: advisor" and was an error result.
- I read all 94 post-compaction first-advice results, not a sample. Classes: CAUGHT 20 (21%), CAUGHT* 24 (26%), ADJUSTED 44, CONFIRMED 2, IGNORED 2, unclassifiable 2.
- CAUGHT fell from 42% in s323 to 21%. The stale-summary class (CAUGHT*) rose from 15% to 26%. Together they fell from 58% to 47%.
- Most of the recurring catches are things a program could stop at the source (see part 2): the compaction summary's "Optional Next Step" disagreeing with the snapshot, and hand-typed gate-log rows.

**1. Every advisor call, by touchpoint**

The touchpoint is a heuristic tag from the lead's own preceding text and the next tool call (`tp.py`). Sonnet readers found 9 of 30 G1-tagged, 4 of 30 G2-tagged, 6 of 30 I-tagged and 9 of 31 V-tagged calls were really about something else, so treat the per-touchpoint split as ±25%. The total of 427 is not tag-dependent.

| Touchpoint | Calls | Error results | Seconds (sum) | Hours | Median s | Lead context forwarded (tokens, proxy) |
|---|---|---|---|---|---|---|
| R (post-compact) | 97 | 14 | 1,746 | 0.48 | 19 | 13.6 M |
| G1 | 88 | 0 | 2,173 | 0.60 | 25 | 21.9 M |
| G2 | 50 | 0 | 1,269 | 0.35 | 25 | 13.3 M |
| I (push / merge / deploy) | 108 | 0 | 2,729 | 0.76 | 25 | 25.3 M |
| V1 | 20 | 0 | 494 | 0.14 | 24 | 3.4 M |
| V2 | 6 | 0 | 159 | 0.04 | 26 | 1.2 M |
| P | 5 | 0 | 130 | 0.04 | 24 | 1.5 M |
| untagged | 53 | 2 | 1,521 | 0.42 | 26 | 13.0 M |
| **All** | **427** | **16** | **10,221** | **2.84** | **24** | **93.2 M** |

- **Dollars are not in the transcript.** The advisor's own tokens are never recorded. The lead's turn that issues each call is a local model at $0.
- **Proxy for the advisor's input.** The lead's context size at each call turn sums to 93.2 M tokens. At the opus list price (roll.py: input $4/M, cache-read $0.2/M) that is roughly $19 (all cache reads) to $373 (all uncached). Output is about 780 tokens per call at a median of 3,126 characters of advice, roughly $6 in total. Which rate is billed is not established.
- **Did a call block a dispatch?** Yes, by hook. In the window the hook denied 25 calls with "touchpoint R is owed": 5 Agent, 16 Bash, 4 Edit (`den.py`, executed-call pairing, `is_error`). It denied another 45 calls with advisor-gate DENIED: 17 push/merge, 3 gate close, 25 other Bash or Edit (Check 12 gate-log appends). Each denied call was retried after a consult.
- **How often R came first.** In 81 of the 100 compactions the advisor was called before the first dispatch or write. In 10 the dispatch or write came first and the advisor later. In 3 the segment had no dispatch or write but an advisor call. In 3 it had neither. In 3 there was a dispatch or write and no advisor at all.
- **Population note.** s323's 1.94 h counted only calls inside compaction segments (209 calls). s324's 2.84 h counts every call in the window (427). Do not subtract the two.

**2. Post-compaction calls (touchpoint R)**

- **Population.** 100 compactions fall in the window, and 94 of them have an advisor result. I read all 94, so there is no sample. Session a8a5d24b alone holds 39 of the 94; the next largest is 6192971c with 10.
- **First-result time.** The first result per compaction takes 0.57 h in total, median 20 s (s323: 0.95 h, median 30 s).
- **My reading.** I read each result, the lead's text and thinking before it, and the lead's next 10 tool calls (`dossier.py`, `show.py`). These local-model leads' thinking is visible, which s323's reader mostly lacked.

| Class | s324 | Share |
|---|---|---|
| CAUGHT | 20 (JUDG 7, OTHER 6, SNAP 5, TRUNC 2, GIT 0) | 21% |
| CAUGHT* (stale summary; do not re-dispatch) | 24 | 26% |
| ADJUSTED (includes false alarms where the lead's own claim was true) | 44 | 47% |
| CONFIRMED | 2 | 2% |
| IGNORED | 2 | 2% |
| Unclassifiable (redacted blob, or search pointer only) | 2 | 2% |

- **IGNORED 2.** In both the lead had evidence the advisor lacked, and no later fault showed.
  - 0b604ed6, 11-25 15:25: the advisor said stop the handoff, and the lead showed the operator had typed "handoff".
  - 68ab63d5, 11-20 15:26: the advisor said do not merge PR #1343, and the lead showed the `apply` invocation was in its turn.
- **Five CAUGHT instances** (file `<session>.jsonl`, advice timestamp UTC):
  - **JUDG:** `02774920-7a5f-42fc-bc47-c4fc97db1c6f`, 11-23 01:40. The re-dispatch prompts called a no-mark override "operator-directed" when it was the lead's own decision. The lead deleted the phrase.
  - **JUDG:** `a8a5d24b-c157-4f60-a078-a6479146bdc7`, 11-24 15:05. The briefs' provenance header came from the adversary-pass view, not the elicitation view. The lead confirmed the generator could not emit the right one.
  - **JUDG:** `a8a5d24b-c157-4f60-a078-a6479146bdc7`, 11-24 20:28. The lead planned two separate `gate-run.sh arms` runs, which would mint two nonces. It ran one call with both `--series`.
  - **JUDG:** `6192971c-cdf7-4e74-b787-e8870e102d5b`, 11-24 04:15. The planned mitigation (`mv` the rounds/ files, `--mark`, delete) would not remove their ledger rows, so the lane join would refuse them as UNCITED. The lead probed the join first.
  - **OTHER:** `422c8903-51f5-477b-93c9-59e82e756417`, 11-21 00:50, before the PR #1354 merge. The reconcile log said 0.1195.0 where it was 0.1194.0, the gate had last printed hard=1, and seven files had been removed from the index unapproved. The lead fixed all seven items.
- **CAUGHT* is dominated by one pattern.** The compaction summary's "Optional Next Step" says to dispatch, join or re-run something that the snapshot shows is already done. The advisor says "the snapshot, not the summary". 24 of 94 R calls (26%) show it, and 11 of those 24 are in session a8a5d24b. Five of them are in 66 minutes on 11-24, at 22:46, 23:17, 23:26, 23:42 and 23:49, each saying "do not dispatch the wave, it already went out".
- **Most R catches are not about recovery.** SNAP + TRUNC + GIT is 7 of 94 (7.4%). The other 13 CAUGHT (JUDG and OTHER) are errors in a brief or draft the lead was already writing, such as a false "operator-directed" claim or a wrong version number.

**3. Comparison with s323 (same class definitions, different reader)**

| | s323 (116 read) | s324 (94 read) |
|---|---|---|
| CAUGHT | 49 = 42% | 20 = 21% |
| CAUGHT* | 18 = 15% | 24 = 26% |
| CAUGHT + CAUGHT* | 58% | 47% |
| ADJUSTED | 44 = 38% | 44 = 47% |
| Recovery-state sub-classes (SNAP + TRUNC + GIT) | 15 = 13% (SNAP 9, TRUNC 4, GIT 2) | 7 = 7.4% (SNAP 5, TRUNC 2, GIT 0) |
| JUDG + OTHER | 33 = 28% | 13 = 14% |
| R call time | 0.95 h, median 30 s | 0.57 h, median 20 s |

- **Direction.** The share of CAUGHT fell by half. TRUNC fell from 4 to 2, which fits the section-only re-read, but 2 of 94 cannot carry the claim. CAUGHT* rose, so the advisor now spends its R calls mainly telling the lead the summary is stale.
- **Reader differs.** s324 was read by a different reader, so a step of a few points in CAUGHT is within calibration.

Split within s324 by engine install moment. Period dates are the install times in `engine-timeline.txt` (commit time + 5 h to UTC); a compaction counts in the period current at its timestamp.

| Period (engine, installed) | n with advice | CAUGHT | CAUGHT* | C + C* |
|---|---|---|---|---|
| A: 0.1177 to 0.1202, before 11-21 20:27Z | 7 | 2 | 0 | 29% |
| B: 0.1217 to 0.1235, carries 0.1205, until 11-25 14:03Z | 62 | 16 | 14 | 48% |
| C: 0.1241 to 0.1256 (digest-to-end credit), until 11-26 15:29Z | 4 | 0 | 1 | 25% |
| D: 0.1258 to 0.1273 (chunked digest and SKILL), until 11-28 02:52Z | 10 | 0 | 7 | 70% |
| E: 0.1277 to 0.1281 (resume backstop) | 11 | 2 | 2 | 36% |

- **The 0.1205 effect.** Only A is a before-period for the 0.1205 change, with 7 calls. The before and after are not comparable. A is mostly 11-20/21 work on engines 0.1177 to 0.1202, and 7 of 94 is too few to read.
- **B versus D and E.** CAUGHT is 26% in B and 0 of 10 in D, but D's CAUGHT* is 7 of 10, the highest of any period. E drops to 18% CAUGHT and 36% combined. D and E each hold about 10 calls.

[PART 1 of 2 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:34:34.687Z -->

hand-advisor, s324. Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324 (README.txt names scripts).
1) 427 advisor calls, 2.84 h, median 24 s (rule 32 text says ~100 s: stale). Hook-forced: 25 R-owed + 45 gate denials. Advisor $ not in transcript; lead-context proxy 93 M tokens = ~$19..$373 at opus list.
2) R (post-compaction), all 94 read: CAUGHT 20 (21%) vs s323 42%; CAUGHT* 24 (26%, stale "Optional Next Step" vs snapshot) vs 15%; C+C* 47% vs 58%; recovery-state subclasses 7% vs 13%. 0.1205 effect not separable (only 7 calls before it).
3) Other touchpoints (30 sampled each, Sonnet readers, looser bar): CAUGHT G1 14, G2 14, I 10 (lowest, 4 CONFIRMED), V/P 14/31. Worst catches: false pass in append-only gate-log (G2), stamp on unreviewed bytes (V), PR #1354 version mislabel + 7 unapproved removals (I).
Caveat: readers differ in calibration; tags ±25% mistagged. No BLOCKER. Full text in my final reply.

<!-- reply 2026-11-29T22:35:21.682Z -->

**Advisor calls in sprint 324: complete findings (part 1 repeated, then part 2)**

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324`. `README.txt` there names each script.

**Summary**
- The s324 lead made 427 advisor calls in the window (2026-11-20 04:17Z to 11-29 21:59Z) across 58 lead sessions. 410 returned advice and 16 were hook errors. The 427th call has no result, so its time is not counted.
- Those 410 calls cost 2.84 h of foreground time, median 24 s. Rule 32's own text says "median near 100 seconds", which is stale.
- For the 94 post-compaction first-advice results, I read every one. CAUGHT is 20 (21%), against 42% in s323. CAUGHT* (the advisor says the summary is stale) is 24 (26%), against 15%. Together they fell from 58% to 47%.
- Most R catches are not recovery-state errors. Only 7 of 94 are SNAP, TRUNC or GIT. The recurring pattern is the compaction summary's "Optional Next Step" disagreeing with the snapshot.
- The 0.1205 effect cannot be separated. Only 7 post-compaction calls fall before 0.1217, which carries it.
- At the other touchpoints the sampled catch rate is 33% to 47% (CAUGHT only, Sonnet readers with a looser bar). I (push/merge/deploy) is lowest and costs the most: 108 calls, 0.76 h.
- No BLOCKER. DEFECT: Rule 32's "median near 100 seconds" claim is stale. Everything else is NOTE.

**1. Every advisor call, by touchpoint**

Derived by `calls.py` and `tp.py`. The touchpoint tag is a heuristic from the lead's preceding text and next tool call. Sonnet readers found 9 of 30 G1-tagged, 4 of 30 G2-tagged, 6 of 30 I-tagged and 9 of 31 V/P-tagged calls were really about something else, so treat the per-touchpoint split as ±25%. The total of 427 does not depend on the tag.

| Touchpoint | Calls | Error results | Seconds | Hours | Median s | Lead context forwarded (tokens, proxy) |
|---|---|---|---|---|---|---|
| R (post-compact) | 97 | 14 | 1,746 | 0.48 | 19 | 13.6 M |
| G1 | 88 | 0 | 2,173 | 0.60 | 25 | 21.9 M |
| G2 | 50 | 0 | 1,269 | 0.35 | 25 | 13.3 M |
| I | 108 | 0 | 2,729 | 0.76 | 25 | 25.3 M |
| V1 | 20 | 0 | 494 | 0.14 | 24 | 3.4 M |
| V2 | 6 | 0 | 159 | 0.04 | 26 | 1.2 M |
| P | 5 | 0 | 130 | 0.04 | 24 | 1.5 M |
| untagged | 53 | 2 | 1,521 | 0.42 | 26 | 13.0 M |
| **All** | **427** | **16** | **10,221** | **2.84** | **24** | **93.2 M** |

- **Dollars are not in the transcript.** The lead's own turn is a local model at $0, and the advisor's tokens are never recorded.
- **Proxy for the advisor's input.** The lead's context at each call turn sums to 93.2 M tokens (`analysis.py`). At roll.py's opus list price (input $4/M, cache-read $0.2/M) that is about $19 (all cache reads) to $373 (all uncached). Output is about 780 tokens per call (median 3,126 characters of advice), about $6 in total. Which cache rate is billed is not established.
- **Did a call block a dispatch?** Yes, by hook (`den.py`, executed-call pairing, `is_error`).
  - 25 "touchpoint R is owed" denials: 5 Agent, 16 Bash, 4 Edit.
  - 45 advisor-gate DENIED: 17 push/merge, 3 gate close, 25 other Bash or Edit (Check 12 gate-log appends).
  - Each denied call was retried after a consult.
  - 81 of 100 compactions had the advisor before the first dispatch or write. In 10 the dispatch or write came first and the advisor later. In 3 there was no dispatch or write but an advisor call. In 3 there was neither. In 3 there was a dispatch or write and no advisor at all.
- **Population note.** s323's 1.94 h counted only calls inside compaction segments (209 calls). s324's 2.84 h counts every call in the window. Do not subtract the two.

**2. Post-compaction calls (R), all 94 read**

- **Population.** 100 compactions fall in the window and 94 have an advisor result. Session a8a5d24b holds 39 of the 94; the next largest, 6192971c, has 10.
- **First-result time.** 0.57 h in total, median 20 s (s323: 0.95 h, median 30 s).
- **How I read them** (`dossier.py`, `show.py`; the 94 are in `show2.txt`). For each I read the advice, the lead's text and thinking before it, and the lead's next 10 tool calls. These local-model leads' thinking is visible, which s323's reader mostly lacked.

| Class | Count | Share |
|---|---|---|
| CAUGHT | 20 (JUDG 7, OTHER 6, SNAP 5, TRUNC 2, GIT 0) | 21% |
| CAUGHT* | 24 | 26% |
| ADJUSTED (includes false alarms where the lead's claim was true) | 44 | 47% |
| CONFIRMED | 2 | 2% |
| IGNORED | 2 | 2% |
| Unclassifiable (redacted blob or search pointer only) | 2 | 2% |

- **IGNORED 2.** In both the lead had evidence the advisor lacked, and no later fault showed.
  - 0b604ed6, 11-25 15:25: the advisor said stop the handoff, and the lead showed the operator had typed "handoff".
  - 68ab63d5, 11-20 15:26: the advisor said do not merge PR #1343, and the lead showed the `apply` invocation was in its turn.
- **Five CAUGHT instances** (file `<session>.jsonl`, advice timestamp UTC):
  - **JUDG:** `02774920-7a5f-42fc-bc47-c4fc97db1c6f`, 11-23 01:40. The re-dispatch prompts called a no-mark override "operator-directed" when it was the lead's own decision. The lead deleted the phrase.
  - **JUDG:** `a8a5d24b-c157-4f60-a078-a6479146bdc7`, 11-24 15:05. The briefs' provenance header came from the adversary-pass view, not the elicitation view. The lead confirmed the generator could not emit the right one.
  - **JUDG:** `a8a5d24b-c157-4f60-a078-a6479146bdc7`, 11-24 20:28. The lead planned two separate `gate-run.sh arms` runs, which would mint two nonces. It ran one call with both `--series`.
  - **JUDG:** `6192971c-cdf7-4e74-b787-e8870e102d5b`, 11-24 04:15. The planned mitigation (`mv` the rounds/ files, `--mark`, delete) would not remove their ledger rows, so the lane join would refuse them as UNCITED. The lead probed the join first.
  - **OTHER:** `422c8903-51f5-477b-93c9-59e82e756417`, 11-21 00:50, before the PR #1354 merge. The reconcile log said 0.1195.0 where it was 0.1194.0, the gate had last printed hard=1, and seven files had been removed from the index unapproved. The lead fixed all seven items.
- **CAUGHT* is dominated by one pattern.** The compaction summary's "Optional Next Step" says to dispatch, join or re-run something the snapshot shows is already done. 24 of 94 R calls show it, and 11 of those 24 are in session a8a5d24b. Five fall in 66 minutes on 11-24, at 22:46, 23:17, 23:26, 23:42 and 23:49, each saying "do not dispatch the wave, it already went out".
- **Most R catches are not about recovery.** SNAP + TRUNC + GIT is 7 of 94 (7.4%). The other 13 CAUGHT (JUDG and OTHER) are errors in a brief or draft the lead was already writing.

**3. Comparison with s323 and split by engine**

s323 figures come from `value-advisor-r.md` (49 CAUGHT rows counted with grep: JUDG 19, OTHER 14, SNAP 9, TRUNC 4, GIT 2, plus 1 SNAP-FALSE).

| | s323 (116 read) | s324 (94 read) |
|---|---|---|
| CAUGHT | 49 = 42% | 20 = 21% |
| CAUGHT* | 18 = 15% | 24 = 26% |
| CAUGHT + CAUGHT* | 58% | 47% |
| ADJUSTED | 44 = 38% | 44 = 47% |
| SNAP + TRUNC + GIT | 15 = 13% | 7 = 7.4% |
| JUDG + OTHER | 33 = 28% | 13 = 14% |
| R call time | 0.95 h, median 30 s | 0.57 h, median 20 s |

- **Direction.** The share of CAUGHT fell by half. TRUNC fell from 4 to 2, which fits the section-only re-read, but 2 of 94 cannot carry the claim. CAUGHT* rose, so the advisor spends its R calls mainly telling the lead the summary is stale.
- **Reader differs.** s324 was read by a different reader, so a step of a few points in CAUGHT is within calibration.

Split within s324 by engine install moment (`engine-timeline.txt`, commit time + 5 h to UTC; a compaction counts in the period current at its timestamp):

| Period (engine, installed) | n with advice | CAUGHT | CAUGHT* | C + C* |
|---|---|---|---|---|
| A: 0.1177 to 0.1202, before 11-21 20:27Z | 7 | 2 | 0 | 29% |
| B: 0.1217 to 0.1235, carries 0.1205, until 11-25 14:03Z | 62 | 16 | 14 | 48% |
| C: 0.1241 to 0.1256 (digest-to-end credit), until 11-26 15:29Z | 4 | 0 | 1 | 25% |
| D: 0.1258 to 0.1273 (chunked digest and SKILL), until 11-28 02:52Z | 10 | 0 | 7 | 70% |
| E: 0.1277 to 0.1281 (resume backstop) | 11 | 2 | 2 | 36% |

- **The 0.1205 effect.** Only A is a before-period, with 7 calls, so no before/after comparison is possible. A is mostly 11-20/21 work on engines 0.1177 to 0.1202.
- **B versus D and E.** CAUGHT is 26% in B and 0 of 10 in D, but D's CAUGHT* is 7 of 10, the highest of any period. E drops to 18% CAUGHT and 36% combined. D and E each hold about 10 calls.

**4. Other touchpoints: 30 sampled per touchpoint, or all if fewer**

- **Sampling.** G1, G2 and I are random samples of 30 each (seed 324, `tpfiles.py`). V1, V2 and P are all 31 calls. `dossier_*.txt` hold the records.
- **Readers.** Four Sonnet readers classified them with my class definitions. They saw the lead text before, the advice and the lead's next actions. Their bar for CAUGHT looks looser than mine on R, because they credit a CAUGHT where the advice names an error and the lead then fixes it. Compare R and the others only with that caveat.
- **CAUGHT* is 0 everywhere else.** Stale-summary advice is an R phenomenon.

| Touchpoint | Calls (hours) | CAUGHT | ADJUSTED | CONFIRMED | IGNORED | Unclassifiable | Mistagged |
|---|---|---|---|---|---|---|---|
| G1 (30 of 88) | 88 (0.60 h) | 14 (JUDG 7, OTHER 5, TRUNC 2) = 47% | 14 | 1 | 0 | 1 | 9 |
| G2 (30 of 50) | 50 (0.35 h) | 14 (JUDG 7, OTHER 7) = 47% | 12 | 0 | 0 | 4 | 4 |
| I (30 of 108) | 108 (0.76 h) | 10 (OTHER 6, SNAP 2, GIT 1, JUDG 1) = 33% | 14 | 4 | 1 | 1 | 6 |
| V1 (all 20) | 20 (0.14 h) | 8 (JUDG 6, OTHER 2) | 12 | 0 | 0 | 0 | 5 |
| V2 (all 6) | 6 (0.04 h) | 3 (JUDG 3) | 1 | 1 | 0 | 1 | 1 |
| P (all 5) | 5 (0.04 h) | 3 (OTHER 3) | 2 | 0 | 0 | 0 | 3 |
| R (all 94) | 97 (0.48 h) | 20 = 21% (CAUGHT* 26% more) | 44 | 2 | 2 | 2 | n/a |

- **Lowest catch rate.** On CAUGHT alone, R is lowest (21%), but it was read with the stricter bar. Among the Sonnet-read set, I is lowest at 33%, with 4 CONFIRMED and 1 IGNORED.
- **Cost per sprint of the low-yield touchpoints.** I is 0.76 h and 25.3 M context tokens. R is 0.48 h and 13.6 M.
- **The I tag is soft.** My regex over the next tool call gave merge 38, push 16, local `git merge` 6, other 48 of 108. I do not trust that split, so I cannot say how many I calls were repeat pushes.
- **Harm each touchpoint actually prevented:**
  - **G1:** a repair committed in the lead checkout while gate 3 reads the worktree copy (G1-20, a wasted adjudication pass). A wrong diff-scope rationale in an adjudicator brief that would have been sealed (G1-15).
  - **G2:** a false "coverage passed" already committed to the append-only gate log, so it needed a CORRECTION entry (G2-25). Hand-recorded rows (22 PASS where 26 belonged) about to be closed (G2-12). Rows copied from another story's gate (G2-16, G2-26).
  - **I:** a rulebook PR merge without explicit operator approval, and a merge on an approval that predated a red push and reset (I-03, I-10). A draft file swept into the handoff commit and about to be pushed (I-09).
  - **V1, V2:** a stamp on bytes no pass had reviewed (VPR-22, VPR-23). A MET verdict accepted while the validator FAILed (VPR-21). Seven sealed lane parts hand-edited (VPR-10). A rewrite of the operator's own answer record (VPR-05).
  - **R:** no proven irreversible harm. Worst: 24 "do not re-dispatch running work" advisories (the lead's intent unproven), the two-nonce `arms` plan, and the rounds/ deletion plan.

**5. Verdict per touchpoint**

- **G2: KEEP.** Highest consequence (append-only log). Its catches are hand-typed rows and ids, which a program could render (see section 6), at which point G2 could SHRINK.
- **G1: KEEP.** Its catches are brief and plan errors made at gate entry. Many G1 consults are really other touchpoints, so its measured catch is real but it is partly a general review.
- **V1 and V2: KEEP.** Lowest cost (0.18 h combined) and the highest-consequence catches (stamp on unreviewed bytes, accepting a failing verdict).
- **R: KEEP, MOVE the stale-summary half.** 0.48 h, the cheapest call per consult. Its dominant catch (CAUGHT* 24 of 94) is a program-removable cause. Its per-call CAUGHT of 21% is real. I would not cut it until the summary and the snapshot cannot disagree.
- **I: SHRINK, narrowly.**
  - Its harms prevented are real and irreversible (merge, push).
  - Its catch rate is lowest in the Sonnet set, and it is the largest cost.
  - Keep it on merge and deploy and on the first push of a branch; drop it on repeat pushes. This is an upper bound on saving: I did not measure how many of the 108 were repeats.
- **P: CUT as a separate touchpoint, fold into V1.** Only 2 of 5 calls were true P firings (3 mistagged). Its P-specific catch is one (VPR-27, wrong timestamps and a late `--since`). Cost is 0.04 h, so the saving is small, and the rule's own removal test ("a step with no measured value goes") is barely met on n=2.
- **Rule 32's "median near 100 seconds" claim:** replace with the measured 24 s (n=410).

**6. New opportunities: recurring catch classes and the program that removes each**

The keyword counts below are advice-text mentions, not catches (`rec.py`, 410 advice texts). They show recurrence, not outcomes.

| Recurring class | Evidence | Program that would remove it |
|---|---|---|
| Compaction summary says dispatch/join/re-run something the snapshot shows done | CAUGHT* 24 of 94 R calls; advice mentions it in 64 of 410 (R 45) | Render the summary's "Optional Next Step" and the verification turn from the snapshot, not from the model's memory (mechanism-design rule: render safety-critical output). A recovery-gate check that refuses an Agent call whose deliverable path matches an In-Flight or delivered row would make the advisor's "do not re-dispatch" mechanical. |
| Unverified claim in the recovery or verification turn | advice mentions "unverified / nothing in transcript" 91 of 410 (I 28, R 18, G2 16, G1 15) | Same renderer for the verification turn: the lead states only what the snapshot prints. |
| Hand-typed gate-log rows, judgment rows, evidence strings and agent ids | G2 14 of 30 CAUGHT (22 PASS vs 26, fabricated `adjudicator_agent_id`, wrong H1 base sha); G1 12 of 14 JUDG/OTHER | A `gate-checkpoint` record mode that writes rows and the gate-log entry from the verdict JSON, so the model never retypes a count, id or sha. |
| Refused hook call assumed to have run (pause-flag `rm`, fire-state reset, snapshot write) | advice mentions it 31 of 410; pause flag or fire-state 66 | Make the recovery gate allow these two commands as the first call after the digest read, or have `snapshot-update.sh` report non-zero exit visibly. I-25 and I-26 are the same defect: a batch that exited 2 and wrote nothing. |
| Beat armed over the wrong paths or with ISO `--since` | advice mentions it 27 of 410 | `wait-for-deliverable.sh` should refuse a path with no In-Flight row, and take `--since` as ISO or epoch. |
| Operator approval claimed that is not in the transcript | 60 of 410 mention approval (I 37) | Resolve the approval against `operator-answers-history.md` by script before a merge; `validate-escalation-resolution` is the existing pattern. |
| Wrong or invented timestamps | 30 of 410 | Never let the lead type a time. Use `date -u` stamped into the line by the writer. |
| Truncated read of the snapshot or step file | 52 of 410 mention omission or truncation | Already addressed in part by 0.1241 and 0.1257. TRUNC fell from 4 to 2, which supports it. |

**Not measured, and whether it was available**
- **Advisor dollars, input and output tokens.** Not recorded in the transcripts. The context-size proxy is an upper bound on input. Not available.
- **Calibration of one rater across all touchpoints.** I classified R; four Sonnet readers classified the rest. Re-reading the 94 R calls with the Sonnet bar, or a sample of the others with my bar, was available and not done (time). Use R versus the rest only with that caveat.
- **Whether CAUGHT* advice prevented a real re-dispatch.** The lead's intent is not visible. A hook-denial count of actual dispatches of running work would measure it. Available but not run.
- **Tag accuracy.** Per-touchpoint call counts rest on a heuristic. A full read of the 427 would fix it. Available, not done.
- **The 53 untagged calls and the 16 hook-error results.** Not classified for catches.
- **Fraction of I calls that were repeat pushes.** Not measured, available from a window test over the I calls.
- **Whether the 0.1205 section-only re-read reduced TRUNC.** Cannot be established from 7 pre-0.1217 calls.
- **Sprint-level dollar cost of the advisor.** The roll.txt API figure ($1,428) is all subagents; advisor consults are not separated in it.

Scripts and outputs are in the scratch directory above: `calls.py`, `tp.py`, `dossier.py`, `show.py`, `tpfiles.py`, `analysis.py`, `den.py`, `rec.py`, and the `*.json` and `dossier_*.txt` they write. I ran `analysis.py` inline (the first pass) and again from the file. Every figure above reproduces from the files.
