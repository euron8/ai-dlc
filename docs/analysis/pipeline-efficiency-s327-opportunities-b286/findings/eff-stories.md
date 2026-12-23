<!-- reply 2026-12-23T06:38:54.534Z -->

**Stories and test strategy reader, sprint 327 to the pin (engine 0.1350.0 for every round)**

**Summary**
- About 123 of the step's 131 elapsed hours were spent waiting for the operator to answer a question. The agent review rounds together ran about 4.3 hours.
- The largest avoidable wait: a question block stopped the lead for 26 hours while a finished review round sat unmerged.
- The operator chose the lead's recommended option on all 15 answered questions.
- The step cost $325 in subagents (1h cache rate; about $270 tiered) plus $109 of advisor calls. s325 cost $158 (about $132) plus $50.
- The late review passes were not waste. p5 to p7 found five CRITICALs: checks that could never pass, or wrong logic.
- The test strategy was written before the stories settled, has not been reviewed, and 22 of its 155 rows belong to criteria changed since.

Scripts are in `/private/tmp/claude-501/s/993211726063/scratchpad/stories-ts.AM2Pmz/` (`README.txt` names each).

## A. What the step is told to do
- `steps/stories-test-strategy.md` is 888 lines and 59,126 B. The `eff` copy is `cmp`-identical to graph's installed copy at the pin and the same size as at sprint start.
- Order: readiness (:31), routing tags and authoring standards (:45-404, reference prose), epics and stories (:405), locked requirements (:466), architecture refs and gate-2 mapping (:582-603), sprint planning (:604), fold a defect (:632), validation cycle (:656-719), test strategy (:720-848), commit (:850), UI routing (:867).
- Extensions: `stories-test-strategy-domain.md` and `-push.md`. There is no step override.
- Scripts already carry strategy rows, bind, check, self-check, vocabulary and spec-join. Text and code-block split is unchanged from the predecessor's section A.

## B. Cost by round (`e.py`; dollars at the 1h cache rate; advisor separate)

| Round | UTC | Wall min | Spawns | $ | Advisor $ |
|---|---|---|---|---|---|
| Authoring | 12-15 21:19 | 19 | 7 | 12.5 | 5.7 |
| Party seats | 21:45 | 15 | 61 | 61.4 | 8.1 |
| Party repair, lanes, fan-in | 22:01 | 40 | 26 | 17.9 | 7.3 |
| Elicitation | 22:43 | 11 | 16 | 27.5 | 5.8 |
| Elicitation repair | 22:55 | 18 | 18 | 7.1 | 2.5 |
| Adversarial p1 | 23:43 | 9 | 16 | 30.3 | 8.1 |
| p1 repair | 23:58 | 13 | 18 | 5.3 | 2.5 |
| p2 (merge dead) | 12-16 00:17 | 13 | 16 | 27.7 | 8.3 |
| Strategy digest | 00:54 | 11 | 1 | 2.4 | 1.3 |
| p3 | 12-17 02:19 | 7 | 16 | 23.4 | 6.1 |
| p3 repair | 12-18 19:29 | 11 | 16 | 3.8 | 1.2 |
| p4 | 20:00 | 19 | 17 | 29.6 | 7.3 |
| p4 repair | 12-20 22:41 | 11 | 4 | 0.9 | 0.7 |
| p5 | 23:02 | ~36 (members ended by 23:35) | 16 | 23.1 | 12.6 |
| p5 repair | 12-22 10:59 | 7 | 6 | 1.7 | 1.5 |
| p6 | 11:12 | 21 | 16 | 23.9 | 16.6 |
| p6 repair | 14:30 | 5 | 3 | 1.1 | 1.6 |
| p7 | 14:44 | 14 | 16 | 24.0 | 11.0 |
| p7 repair | 15:05 | 5 | 3 | 1.2 | 0.8 |
| **Total** | | | **292** | **324.8** | **109.1** |

- The p5 row's raw span (353 min, 410 agent-min) is one dispatcher that ended late. The 15 members used 58 agent-min.
- `roll.txt` step row: 130.6 h elapsed, 5.9 h active, $241 tiered. That row omits 10 dispatcher spawns ($11.7) and 18 p6-repair and p7 spawns ($22.8) labelled `gate-validation[stories-test-strategy]`. I counted both.
- Tiered equals the 5m rate for subagents this sprint (sprint ratio 0.831), giving about $270.
- Lead dollars are $0 (local model).

**Like for like with s325**
- s325: 10 stories. The brief gives 7.2 h, 142 spawns, $162.3/$136.5. My population (step label plus the `route-fresh-start` stories spawns) is 151 spawns, $158.3 and advisor $49.9. I did not reconcile the two populations. `roll.txt`'s label row is 5.1/4.1 h.
- s327: 14 stories. Authoring through p2 cost $189.7, or $13.6 per story, against s325's $15.8.
- p3 to p7 and their repairs added $132.7 (41%). s325 stopped at p2.

## C, D. Outputs and readers
- 14 stories; party, elicitation and repair records; `stories-adversarial-p1` and `p3` to `p7`; resolutions p3 to p7; `test-strategy.md` (73,643 B). p8 has not been generated (snapshot).
- After the strategy commit, 92 of 113 subagents read a story file and **1** read `test-strategy.md`. The lead touched it in 1 Bash call.

## E, Q2. The calendar

The eight question waits sum to 7,361 min = **122.7 h**, matching the extractor's operator wait of 122.64 h (`g.py`).

| # | Asked (UTC) | Wait | What it was | Eligible for 30-min proceed (`rule-11.md:247`)? |
|---|---|---|---|---|
| W1 | 12-16 01:26 | 24.8 h | 4 questions: restart dead p2 as p3, ceiling renewal, withdrawal valuation, parity values | Restart: plausibly yes. Valuation and parity: no |
| W2 | 12-17 02:20 | 26.2 h | 4 questions: restart obligation, lock read, retry class set, threshold number | Lock read and class set: plausibly yes. Others: no |
| W3 | 12-18 04:41 | 14.6 h | p3 capped | No: the operator picks the kind (`_gate-procedures.md:927`) |
| W4 | 12-18 20:22 | 50.0 h | p4 capped | No |
| W5 | 12-20 23:40 | 1.4 h | p5 divergent | No |
| W6 | 12-21 01:15 | 3.4 h | The recommended option just chosen could not be executed | No |
| W7 | 12-22 11:37 | 2.2 h | p6 capped | No |
| W8 | 12-22 15:01 | 0.0 h | p7 capped | No |

- The escalations file has 0 `Proceeds at` entries (control: 438 `DECIDED_AUTONOMOUSLY`). The timed route was never used.
- Five earlier sends were refused by the ask-shape hook.
- Separate, and not counted: from 12-21 04:54Z to 16:36Z the session sat with a handoff push refused by the pre-push rule-file audit (3 `ORIGIN_TAG` findings in a consumer extension).

**DEFECT 1: an open question stops the lead.**
- p3's members finished about 02:26Z on 12-17. The W2 questions went out at 02:20Z.
- The lead made **0 tool calls** until the answer at 12-18 04:32Z (control: 57 in the 7 minutes before). p3 merged at 04:36Z.
- By their subjects, none of the four questions held the merge. The CAPPED question (W3) could not even be formed until then.
- The same freeze covers W3 and W4 (0 calls each).
- Engine: `rule-bodies/rule-11.md:225-237` ("dispatch, then ask") assumes the question costs nothing to hold open.

**DEFECT 2: the recommended option could not be executed (W6).** The hook denied the dispatch the chosen "fix all five, restart" needed, so the lead asked again. Engine: `_gate-procedures.md:927-960` should require each option to be checked against `--cycle-state` and the resolution ceiling before it is offered.

## Q3. The dead p2
- Rule "one dispatch, one shard dir" (installed `merge-adversarial-shards.sh:2643-2657`). Three members wrote a first copy under `rounds/` because their briefs carried a relative deliverable path. The ledger rows are append-only, so the refusal could not be cleared.
- Lost: $27.7 plus $8.3 advisor, 13 min, and unmerged shard findings (8 MAJOR, 12 MINOR by header count). It also caused question W1.
- Batch 286 fix: BL-1339, in 0.1351.0 (CHANGELOG:615-619; now `:2654-2668`). Rows under `rounds/` are ignored and the brief generator refuses a wrong `--shard-dir`. graph received it on 12-22, and no dead-merge case has exercised it since.

## Q4. 15 shards per pass
- In files mode the derived map is the full map (`_gate-procedures.md:917`), and an unchanged story is reviewed whole (`:920`). So every pass is 14 story shards plus one cross shard.
- Per pass: $23 to $30, plus $6 to $17 advisor. A part shard averages $1.2 to $1.8.
- Fixed first-call context is 37k to 45k tokens. Read-tool bytes per shard are about 100 to 230 KB. The 14 stories are 471 KB; story 2.2 alone is 82 KB.
- **Do not narrow to changed stories.** Of the 10 CRITICAL or MAJOR findings in p5 to p7, **8 were in stories unchanged since the previous pass**:

| Pass | Stories changed before it | Findings in unchanged stories |
|---|---|---|
| p5 | 2-2, 5-2, 5-3 | 3 of 5 (1.2 CRITICAL; 2.1, 4.1) |
| p6 | 1-2, 2-1, 4-1, 5-2, 5-3 | 2 of 2 (2.2, 5.1, both CRITICAL) |
| p7 | 2-2, 5-1 | 3 of 3 (2.1 twice, 4.1) |

The corollary: earlier passes had read that text and missed it. Single-pass recall is what keeps the series open. A convergence-series question.

## Q5. Ceilings
There are two. The exit limit is 3 blocking MAJORs. The operator's "ceiling" rulings raised `AI_DLC_RESOLUTION_CEILING` (default 1) to 2, 3, 4 and 5. **No finding was accepted unfixed**: every chosen option authorised a repair.

| Pass | Result | Why |
|---|---|---|
| p1 | 28 MAJOR | real |
| p3 | 13 blocking | all 14 marked unjoined; I did not establish why |
| p4 | 4 MAJOR | **the 25% rewrite rule only** |
| p5, p6, p7 | 2, 2 and 1 CRITICAL | CRITICALs always block |

- p4: all four MAJORs quote text absent from the p3 input stories and present in the p4 input (substring check across all stories). Without the 25% rule (`merge-adversarial-shards.sh:1538`) they would count as repair-introduced, blocking 0, and p4 would have been MET.
- That one rule caused the 50 h wait (W4) and led to p5 to p7. Those passes then found five real CRITICALs.

## Q6. Test strategy: **DEFECT 3**
- Committed 12-16 01:17Z, after the dead p2 and before p3, although §5 follows story convergence (`:718-720`). One commit since.
- No `test-strategy-adversarial-p*` file exists (control: 6 `stories-adversarial-p*`). So §5 items 2 and 3 are still owed, the bind has not run, and the story strategy tables are empty.
- 17 of 102 acceptance criteria (first line compared, so a floor) changed afterwards, covering **22 of the 155 rows**. It has not been re-derived.
- The strategy was lead-authored (local, $0) plus one $2.4 digest, so the cost is rework rather than dollars so far.
- Later readers are Check 24, Check 21, the bind and check scripts, and dev at handoff.

## Q7. QA checklist (BL-847)
The premise no longer holds. Step `:602` reads the HARD GATE items, consumer extensions included. All 14 stories carry a mapping heading and 13 cite the extension or override files. None of the 6 authoring agents' transcripts shows the step's `find` glob, so how they collected the items is unverified. BL-847 stays PARTIAL for its outcome line and smoke leg.

## Q8. Stopping earlier
Every pass's findings were repaired in place, so "first pass repairable in place" is literally p1.

- **Stop after the p1 repair:** $162 and about 2.9 h, with no question waits. It would ship everything p3 to p7 found.
- **Stop after the p4 repair** (p4 MET without the 25% rule): avoids $75 plus $44 advisor, and 7.1 h of W5 to W8 as well as W4's 50 h. It would ship five CRITICALs: 1.2 AC10, 2.2 AC9, 5.1 AC1 and 2.1 AC3 (checks a correct build cannot pass), and 5.2 AC2 (a missed reopen). Whether dev or QA would have caught them later is not measured.

## F. Verdicts
| Part | Verdict |
|---|---|
| Party, elicitation, p1 | KEEP (yield is the sibling reader's and the predecessor's; not re-tested) |
| Later passes at full width | KEEP (8 of 10 findings in unchanged text) |
| 25% rewrite rule | KEEP: it cost 50 h of waiting and led to five CRITICAL catches; fix the wait |
| Test strategy | MOVE: enforce "after the series is MET" at `strategy-rows.sh`/§5 |
| How questions are asked | CHANGE (below) |

**G. Smallest version:** the same rounds, with no question able to stop finished work, and the strategy written once after MET.

## Opportunities (UPPER BOUND, per sprint of this shape; they overlap, so do not add them)

| # | Change | Hours | Dollars |
|---|---|---|---|
| 1 | Never leave a blocking question open over an in-flight round; use the pending-decision form, or merge first (`rule-11.md:225-249`) | up to 26.2, plus 14.6 if the next question shares the visit | $0 |
| 2 | Ask each question separately so eligible ones take the timed route (`:245-249`) | up to 24.8 (W1) | $0 |
| 3 | Let a capped-series repair proceed after 30 min when it touches no locked requirement or money path (`_gate-procedures.md:927`; this is an operator decision, and several of these did touch money paths) | up to 71.6 (W3 to W7) | $0 |
| 4 | Feasibility-check the options before asking | 3.4 | $0 |
| 5 | Drop advisor calls in adversary rounds (catch value not measured) | not measured | $70 |
| 6 | Write the strategy after MET | lead minutes, not measured | $2.4 plus $1.3 advisor, plus the review of 22 stale rows |

No BLOCKER.

**NOTE:** the step label puts 18 stories spawns under the gate step.

## Not measured, and whether it was available
- Which p2 MAJORs p3 re-found: available.
- Why p3 marked all 14 unjoined: probably available from the snapshots.
- SPEC and architecture reads by shards: `k.py` counts the Read tool only, so their absence is not a finding. Bash inputs are available.
- Minutes of advisor latency per round: available.
- Advisor consult outcomes for these seats: available (`consults.py`), not run.
- Whether the CRITICALs would have been caught at implementation: not available, since implementation has not started.
- Lead minutes spent authoring the strategy: available.
