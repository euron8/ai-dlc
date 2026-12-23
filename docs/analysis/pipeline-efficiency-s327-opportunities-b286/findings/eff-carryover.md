<!-- reply 2026-12-23T06:42:47.466Z -->

**Carry-over evaluation, sprint 327 (engine 0.1350.0, lead `qwen38flash-m5max`)**

**Summary**
- The step took 5.96 h (07:07:25 to 13:05:12Z, 12-13), or 3.83 h without the operator wait. Sprint 325 took 3.23 h (about 2.9 h without it). Sprint 327 evaluated 18 items against 10, so per item it was faster (12.8 against about 17.5 minutes, operator excluded).
- Subagent spend was flat in total and about half per item: $83.2 against $90.6.
- Folding operator answers into the next review worked. None of the 39 elicitation findings re-raises an answered decision, judged from headings; sprint 325 had at least 15 of 33.
- The largest new problem is at the gate. It hashed the whole repository (221,019 files, including `.git` and `node_modules`) four times over. Each merge took about 8 minutes and wrote a 115 MB file.
- The operator was waited on for 128 minutes. All six answers took the recommendation.

Scripts are in `/private/tmp/claude-501/s/993211726063/scratchpad/co-eval.pquejX/` (`README.txt` names each). Times are Z, from the transcript. Lead calls are local ($0). Dollars are subagents only, shown as 1h / 5m cache-write rate.

## BLOCKER

**B1. The gate hashes the whole repository (open at 0.1368.0).**
- **Cause.** `core/scripts/gate_adjudication.py` `derived_operands` (about :1362-1377) treats any non-flag token of a derived-fence command that names a directory as an operand and walks it. The idiom `grep -c .` yields the token `.`, which is the repository root. `d.py` finds 702 fence commands carrying it under `_bmad-output` and `docs`. `:1457-1459` adds those operands to each check's subject set.
- **Effect.** `planning-20261213T125123Z.merge-subjects.tsv` is 115,491,657 B and 884,076 lines: checks 1, 20, 27 and 29 times 221,018 files each (`.git` 63,784, `_bmad-output` 60,483, `node_modules` 21,577). The architecture gate on 12-15 wrote 117,934,265 B.
- **Merge time.** Three merges took 12:25:27 to 12:33:28, 12:38:37 to 12:46:44 and 12:56:04 to 13:04:19 (about 8 min each).
- **First merge refused.** `CARRY-UNREADABLE` on a vanished `_bmad-output/.gate-pending/*.advisor` file. That path is inside graph's `_bmad-output/**` root and not in `carry_exclude` (`enforcement-map.yaml:119`), so fixing `.` alone may not stop the refusal.
- **Knock-on.** `git add -A` swept the files into the gitleaks pre-commit scan. The gate commit message records two failed commits (one ran 8m39s). The gate passed at 13:05:12, the commit landed 13:16:56, and the requirements analyst started 13:17:28.
- **Bought nothing this time.** The lead ran `--subjects` (12:16:18, still running at 12:20:51) and I saw no `--carry-plan` command at the re-adjudication. Both second-pass shards re-judged all ten checks.
- **History.** Carry arrived in 0.1302.0. Why sprint 325 has no such file was not determined. I found no backlog or CHANGELOG entry for the operand walk.
- **Fix.** In `derived_operands`, ignore `.`, the root and any ancestor of it (or take directory operands only under read roots), and add `.gate-pending/**` to `carry_exclude`.
- **Saving.** Up to about 25 min of merge time per planning gate with a re-adjudication, plus up to 12 min of commit delay, $0. UPPER BOUND, since `_bmad-output/**` alone still holds about 60k files. A sprint has several planning gates.

## DEFECT

**D1. A gate FAIL the step could have caught when it wrote the entry.**
- The lead wrote pending entries 17 and 18 at 10:30:30 with `**Status:** OPEN`, which is outside the vocabulary. The adjudicator failed check 2 at 12:24:57. Repair, re-adjudication and close ran to 13:05:12 (40 min, mostly B1 merge time).
- `validate-escalation-status-vocabulary.sh` is cited once each by the requirements, architecture and stories steps and zero times by `carry-over-evaluation.md`.
- Fix: run it at the end of §6 (:338-343 at HEAD).
- Saving: up to about 31 min and about $1.1 (one remediator, a second adjudication) alone. UPPER BOUND.
- B1 and D1 together: up to about 50 min of this gate. Do not add the two separately.

**D2. The other two FAILs came from the first arms run** (12:05:29; arms passed 12:16:12, so up to 9 min).
- H2 is the sprint's first-gate attestation, which is structural.
- Check 37 found six stale ledger fences. The repair commit names two pull ranges: `c3793fab..d5c6a342` is that morning's 0.1342 to 0.1348 pull, and `7676ac20..f8415f5` dates from 12-02.
- Fix: have the pull's finish step run `check-owed-derivations.sh` and repair then (`skills/ai-dlc-update/reconcile/apply.sh`, near :2165). About 5 min, $0, UPPER BOUND.

**D3. Operator questions were asked late.**
- The analyst draft (07:30) already named FVS-a (the seeded-defect probe), FVS-c (the marker-count corpus) and item 16's undefined P&L surface under `## Gaps`, worded as lead decisions.
- They were asked at 08:16. That ask blocked 89.2 min, then a second ask blocked 38.7 min, with no subagent running in either.
- Asking at the analyst join would have overlapped the party round and repair: up to about 43 min, $0, UPPER BOUND (assumes the same reply time).
- Fix: `carry-over-evaluation.md` §3 should put draft-recorded operator questions in the same message as the party seats.

**D4. The step settled a direction without pinning the full test, and requirements paid.**
- **FVS-a triage set.** The draft searched out 15 items. Elicitation F-1 raised the set to 28, and the lead pinned "28". Requirements pass 5 returned CRITICAL because the line-anchored status search still missed 4 items. That took an operator re-ruling on 12-15 at 11:51 and passes 6 and 7. Requirements spawns after the ruling cost $45.3 / $37.6 (39 spawns), an UPPER BOUND because those passes also closed unrelated findings. No round in this step found the 4.
- **Item 16** ("cost-only") came back in requirements as D-1 and D-2, and later as a reverted-swap question.
- **Item 3** ("accept + monitoring") came back as D-3, D-4 and D-5 (retry budget, error classes, window counting), after LR-S327-13.
- None of the six answers was reversed. These were follow-on questions.

## NOTE
- All six in-step questions change acceptance criteria, a threshold or P&L meaning, so rule-11's 30-minute proceed did not apply. `**Proceeds at:**` appears 0 times in `pending.md` (control: `DECIDED_AUTONOMOUSLY` 441).
- FVS-c and the timeouts question each carried two "(Recommended)" options. The hook requires at least one.
- The dispatch guard refused 19 briefs for a missing `Deliverable:` line, mostly whole waves that were then re-sent.
- The step had 7 compactions against 2 in sprint 325. Lead calls were 945 against 392 (`classes.jsonl`, both).
- **Instrument defect.** The `gate[carry-over-evaluation]` row reads 0.5 h; the gate really ran 12:02:50 to 13:05:12 (62 min), because labels flip after the 12:35 compaction. Do not publish it as better than sprint 325's 0.66 h.

## Engine pulls and releases
The pulls ran 03:39Z to 05:16Z. The sprint prompt arrived 06:59, so nothing overlapped; check 37 is the only effect seen. The whole step ran on 0.1350.0. Since then `derived_operands` is unchanged, and the step file differs by one line.

| Release | Engaged here | Effect |
|---|---|---|
| 0.1343 large-tree adjudication | Yes | The argument-limit crash did not occur; merges completed, slowly (B1) |
| 0.1344 commit-in-flight guard, party-record source refusal | No deny seen from the guard; refusal not checked | none seen |
| 0.1345 | No (suite and retro) | none |
| 0.1346 skills list off | Yes | First-call context, median: remediator 30.8k to 20.0k, tea 25.0k to 13.4k. Estimate about $3 for this step |
| 0.1347 15 s gate stand-down, advisor lines | Not measured | |
| 0.1348 label-source check | Yes (analyst draft) | Output 1 labelled, 1 backed; no decision raised |
| 0.1349 badged asks | Yes | Every ask badged; one `(Rec)` draft denied |
| 0.1349 answers folded | Yes | All six in the elicitation brief's "do not report these open" list; no stale re-reports |
| 0.1349 30-minute proceed | Not eligible | none |
| 0.1350 | No consumer change | none |

Round briefs came from `gen-round-briefs.sh`. The party repair used a serial lane.

## Parts (A to H)
**A. Step file.** 373 lines, 25,160 B at 0.1350.0, no code blocks; installed copy identical to core. Order: analyst (§0-2), party (§3), elicitation and adversarial passes (§3a), deferrals and backlog (§4-6), requirements (§7). The graph extension has three clauses (exploration restatement, intensity re-derivation, subgraph prune check). Trunk audit, label check, recurrence cross-check and backlog marks are scriptable; the rest is judgment.

**B. Cost.**

| Part | Window | Min | Spawns | $ 1h / 5m |
|---|---|--:|--:|--:|
| analyst | 07:08-07:31 | 23 (s325 11) | 1 | 3.8 / 3.5 |
| party | 07:31-07:42 | 11.5 | 32 | 25.5 / 20.6 |
| party repair (lane 1 is 17.4 min serial) | 07:42-08:14 | 31.5 | 10 | 8.1 / 7.0 |
| operator asks | 08:16-10:24 | 128 | 0 | 0 |
| §4-6 edits | 10:25-10:36 | 11 | 0 | lead |
| elicitation | 10:37-10:47 | 9 | 8 | 14.2 / 11.6 |
| its repair (14.4 min serial) | 10:49-11:15 | 26.5 | 8 | 6.7 / 5.8 |
| pass 1 and repair | 11:16-11:38 | 22 | 19 | 18.2 / 14.8 |
| pass 2 and repair | 11:39-11:58 | 18.5 | 2 | 4.6 / 3.9 |
| gate | 12:02-13:05 | 62 | 5 | 2.1 / 1.6 |

- Total 85 spawns, $83.2 / $68.8, 322 agent-minutes. Sprint 325 was 90, $90.6 / $75.1; sprint 324 was 116, $88.4 / $72.7.
- The previous report's $99.7 / $84.3 is on another price basis. I believe it is the sonnet cache-read fix, unconfirmed (`outoff` returned no carry-over spawn rows).

**C. Output.** `s327/carry-over-evaluation.md` (455 lines at the draft, 982 and 194,841 B final), 32 party seat files, `coe-*` review and repair records, backlog and `pending.md` edits (`0ade3b089`). The "routing record" in `b3b1dea97` is the snapshot plus operator request and answer history, not a separate file.

**D. Readers.** Requirements (57 agents) and stories (48) read the evaluation. Across 115 downstream agents it was 362 calls and 1.34 MB, median 5.6 KB per agent. Architecture adversarial passes mention FVS 0 times. I did not check who reads each party seat file or shard later.

**E. Catches.**
- Party: 150 findings, 59 MAJOR (s325: 77).
- Elicitation: 39 (18 MAJOR), including the 15-to-28 set.
- Pass 1: 33 (1 CRITICAL, 15 MAJOR). The CRITICAL was in repair text written for an operator answer, which is the named catch for this round.
- Pass 2: 4 (1 MAJOR, a lead-versus-operator attribution the repair reintroduced). It converged, with no pass 3.
- I did not de-duplicate across rounds.

**F. Verdicts.**

| Part | Verdict |
|---|---|
| analyst, party, elicitation, pass 1, pass 2 | KEEP, each has its own catch above |
| serial lanes (about 41 min; s325 37) | SHRINK by splitting on finding group: up to about 18 min, the s325 figure, untested |
| §1a/§1b and §5-6 marks | SCRIPT, minutes only, not separable |
| operator asks | MOVE earlier (D3) |
| §6 | add the status validator (D1) |
| gate | fix B1 |

**G. Smallest version.** Same rounds, questions sent with the party dispatch, the status check at §6, and the operand fix. No redesign is justified by this sprint. When asking for a direction, require the question to pin the set, threshold and counting rule (D4).

## Not measured, and whether it was available
- Dollars for the lead's `advisor-mcp` consults (19-20 lead calls in the step): available in transcripts; that is the advisor reader's job.
- 0.1347 effects and the 0.1344 source-line refusal: available, not checked.
- `--subjects` run time beyond "over 4.5 min": available in the background task record, not extracted.
- Which findings duplicate each other across rounds: available, needs a meaning-level read.
- Whether the draft also named the 13/14, P5 and timeout questions as operator questions: available. The terms appear; I did not verify the framing.
- Sprint 324 per-part and per-item comparison: available in the earlier reports, only totals redone.
