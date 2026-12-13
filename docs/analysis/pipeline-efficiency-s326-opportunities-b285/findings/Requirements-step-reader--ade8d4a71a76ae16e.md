<!-- reply 2026-12-12T22:03:29.195Z -->

**Requirements reader: s325 requirements step against s323 and s324 (s326 ran none)**

s325 ran a full carry-over requirements step: 115 spawns, 6.90 h elapsed. That is 2.52 h of operator wait, 3.48 h of lead active time, 0.91 h of agent wait, and 4.39 h with the operator waits removed. It is the shortest requirements step of s321 to s325 on elapsed time, but only because there was no overnight ask. The 4.39 h is worse than s324's 3.66 h. The step costs $145.4 at the 1-hour cache-write rate and $123.0 at the 5-minute rate. That is about equal to s324 after the roughly $19 of its misfiled spawns, and 37% below s323.

s326 ran no requirements, research-requirements or discovery step. s326's `locked-requirements.md` was backfilled at the deploy-validate checkpoint.

No requirements gate ran in s325, because carry-over has none. Five validation rounds ran: party, elicitation and three adversarial passes. Pass 3 hit the series cap. Repair-introduced defects recurred as the s324 report's section 7.5 pattern. There were 8 operator asks in the step. One was a status ask the lead itself later called a Rule 3 violation.

## Controls

- **s326, no planning:** `out/steps.csv` has 0 rows for s326 whose step name contains requirements or discovery. The same invocation finds 1 s325 row. `spawns.jsonl`, `segs.jsonl` and `units.jsonl` have 0 s326 planning-step entries. The s325 control returns 115 spawns and 6 segs.
- **s326 `locked-requirements.md`:** it was last changed by commits `978424f3f` (12-12 09:49) and `1906b05d8` (the s326 retro, 14:39). The file's own header says the LR ids were minted at the deploy-validate checkpoint build. It is not a requirements run.
- **No gate in s325:**
  - There is no `gate-validation[requirements]` row for s325 or s326. Rows exist for s321, s322, s323 and s324, so the search can return rows.
  - In the five s325 requirements windows, 1,273 lead tool calls matched `gate-validation|gate-run|gate-adjud|run-gate` only 9 times. Those hits were `verdict.sh` validators, a `git log` search, and a Write to a file named `gated.md`.
  - The control in the same run: 29 `requirements-bookkeeping` calls and 47 `wait-for-deliverable` calls.
  - s324's `gate[requirements]` row ($18 at the API rate) was label drift, per the s324 report.
- **`research-requirements.md` and `discovery.md`:** 0 Reads in the s325 windows, against 43 Reads of `steps/requirements.md` in the same invocation. Neither ran in s324, s325 or s326. s323 had a mislabelled research row of 15 calls and $0.7.

## A. What the step is told to do

| Step file | Lines / bytes | Fence lines |
|---|---|---|
| `requirements.md`, s323 | 359 / 28,363 | not recorded |
| `requirements.md`, s324 (0.1281.0) | 391 / 33,151 | 16 |
| `requirements.md`, graph at s325 (0.1311.0) | 420 / 35,796 | not recorded |
| `requirements.md`, engine 0.1342.0 | 421 / 37,718 | 16 |
| `research-requirements.md` | 153 / 8,827 | 2 |
| `discovery.md` | 299 / 16,291 | 6 |

The s325 figure is from graph `0151af734`, and the file was unchanged until 12-06. The step file has grown 26% in bytes since s323.

Sections of `requirements.md`, with the parts a script could carry:
- Sections 0 to 3 (lines 34-199): analyst digest, prior-decision search, option check, locked slot. These are judgment, and the awk state program in section 3 could be scripted.
- Section 4 (lines 200-320): one `pm-escalated` authoring chain.
- Section 5 (lines 321-412): validation cycle.
  - Partition and SPEC render are scripted.
  - Bookkeeping is scripted (lines 366-382).
  - Party seats and the adversarial series are dispatched by the lead.
- Section 6 (lines 415-421): on carry-over, no gate; the architecture gate covers the step.

Graph extensions total 7,196 B across five files. `research-requirements-domain.md` (620 B) and `discovery-prior-decision-corpus.md` (2,097 B) hook steps that did not run in s324, s325 or s326, so they do not load in this sprint family. Graph overrides contain nothing for these steps. I did not re-derive the remaining three extensions' relevance for this sprint.

## B. What it cost

Scripts: `usd.py` and `seg.py` over `out/steps.csv`, `out/classes.jsonl` and `out/spawns.jsonl`.

| | s321 | s322 | s323 | s324 | s325 |
|---|--:|--:|--:|--:|--:|
| Elapsed h | 9.09 | 9.36 | 16.51 | 11.95 | 6.90 |
| Lead active h | 5.30 | 4.78 | 4.43 | 2.67 | 3.48 |
| Operator wait h | 1.62 | 1.16 | 9.99 | 8.29 | 2.52 |
| Agent wait h | 2.17 | 3.42 | 2.09 | 1.00 | 0.91 |
| Wall without operator wait, h | 7.5 | 8.2 | 6.5 | 3.66 | 4.39 |
| Spawns | | | 181 | 114 corrected | 115 |
| $ at 1 h / 5 m rate | 257 / 230 | 240 / 218 | 231 / 195 | 124 / 106 as labelled | 145 / 123 |
| Compactions | 2 | 9 | 11 | 2 | 9 |

s321 and s322 are from `usd.py`'s rows. s324's corrected figure from the s324 report is 147 / about 126, with the roughly $19 of elicitation spawns misfiled under `pre-step` and `unjoined` added back. The lead was local in s325, so lead dollars are $0.

s325's content differs from s324's: 10 carry-over items against 5. Any comparison between them is confounded.

**Spawns by role in s325** (`sp.py`, dollars at the 1-hour rate):
- 39 adversary shards, $73.9: 9+1 elicitation, 10 in pass 1, 10 in pass 2, 9 in pass 3.
- 42 remediators, $41.0.
- 32 party seats, $22.8: architect 8 ($9.7), tea 8 ($9.2), dev 8 ($2.2), pm 8 ($1.7).
- Analyst and authoring chain, $7.8.

Adversary rounds are 51% of the step's dollars.

**Wall time by phase** (`tl.py`, time-ordered spawns; times are UTC from 12-01 to 12-02):

| Phase | Seat or shard wave | Repair | Serial tail |
|---|---|---|---|
| Analyst and authoring chain | 7.6 + 13.7 min | | |
| Party | 9 min | 4.7 min, 7 parts | about 35 min (lane 1 15.4, fan-in 18.7) |
| Elicitation | 8.3 min | 4.4 min | 11.4 min, after 33 min waiting on an operator ask |
| Pass 1 | 11 min | 3.4 min | 12.4 min |
| Pass 2 | 7 min | 3.6 min | 7.4 min |
| Pass 3 | 10 min | 6.6 min, single remediator | none |

Serial tails total about 75 min, against about 95 in s324 and about 226 in s323. They are down on s324 even with a fifth round.

**Lead active minutes by class** (`seg.py`):

| Class | s323 | s324 | s325 |
|---|--:|--:|--:|
| other | 93 | 98 | 120 |
| idle-wait | 58 | 25 | 44 |
| merge | 43 | 17 | 5 |
| snapshot | 13 | 9 | 14 |
| dispatch | 26 | 4.5 | 8 |
| step-reread | 5.6 | 2.5 | 6.7 (54 calls) |
| compaction-recovery | 9.2 | 0.9 | 6.5 (27 calls) |
| repair | 9.7 | 1.1 | 3.8 |
| gate-run | 8.6 | 1.5 | 1.4 |

- **Reads inside the step windows:**
  - `requirements.md`: 43 in s325, against 44 in s323 and 13 in s324.
  - `_gate-procedures.md`: 36 in s325, against 23 in s323 and 18 in s324.
- **Where the compactions fell:** the 9 compactions over 5 sessions include 7 in session `21a8328e`, in 4.9 h of requirements.

**Instrument defect: the render-single spawn is overstated by about 25 min.**
- `spawns.jsonl` records 27.0 min for the render-single remediator `agent-a058a46e967b528e3`. The subagent transcript (`rs.py`) shows its last tool call at 02:15:01, its final text at 02:15:06, and the lead's next message at 02:40:26. Real work was about 1.6 min.
- The extra 25.4 min is the lead sitting on a status ask (see the asks below).
- Any sum of s325 agent-minutes carries this overstatement. The dollars ($0.59) are unaffected.

## C and D. What it produced and who reads it

The outputs are in graph at `_bmad-output/`:
- `planning-artifacts/s325/`: `requirements-context.md` (38.8 KB), `locked-requirements.md`, and the round records.
  - The round records are `requirements-elicitation.md` (79.8 KB), `requirements-adversarial-p1.md` (83.4 KB), `-p2.md` (73.2 KB) and `-p3.md` (62.4 KB).
  - The repair records are `requirements-party-repair.md` (65.5 KB) and `requirements-party-serial-repair-p1.md` (73.2 KB).
  - Also `changelog-requirements.md` and `requirements-subject.md` (453 B).
- `specs/s325/base-sweep-coinbase-offramp/SPEC.md` and `.memlog.md`.

`readers.py` counted executed calls from the lead and subagent transcripts between 12-02 09:05 and the s325 close. Errors were dropped, and each `tool_use` was paired with its `tool_result`.

| Output | Executed calls after the step |
|---|---|
| `SPEC.md` | 180 (Bash 151, Read 29) |
| `locked-requirements.md` | 161 (Bash 149, Read 12) |
| `requirements-context.md` | 11, all `grep -n` lookups by subagents |
| `changelog-requirements.md` | 3, all Bash; one reads its party and elicitation headings |
| Round records (adversarial, elicitation, party, repair, render) | about 60, Bash only, almost all validators, joins, commits and `ls` |

- **What reads the findings records:** nothing that reads their content. The control token `zzqx` returns 0 and the `SPEC.md` count is nonzero in the same invocation.
- **What the findings records are worth:** the value of a round is the repaired SPEC and PRD it produces. The 60-odd calls on the records themselves, plus the 3 on the changelog, are bookkeeping. **NOTE.**

## E. What each round caught

Counts come from finding headings in the graph round records at `afec3a889`. Control: a token that is absent returns 0.

| Round | CRITICAL | MAJOR | MINOR |
|---|--:|--:|--:|
| Party | at least 1 (`tea-1#F-1`) | not countable | not countable |
| Elicitation | 1 | 23 | 9 |
| Pass 1 | 0 | 18 | 14 |
| Pass 2 | 0 | 7 | 8 |
| Pass 3 | 0 | 4 | 9 |

- **Party round:**
  - The record routes 129 findings to 7 repair parts. The party repair record (`pr.md`) has 106 per-entry headings.
  - Dispositions: 88 repaired, 17 escalated, 1 skipped.
  - Seat headings are only parseable for shard 1, so I could not split it by seat. The only CRITICAL I could attribute is `tea-1#F-1`.
- **s324 figures for comparison:** party 2/33/33 for the architect and 1/21/33 for dev, elicitation 3/12/11, pass 1 1/9/14, pass 2 0/4/8.
- **Pass 3:** `EXIT_CONDITION_MET`, with 4 MAJOR (3 blocking, within the ceiling of 3). All four were repaired on a record, and the 9 MINORs were recorded and not repaired.
- **Catches that changed a shipped artifact:**
  - Pass 3 cross F-1: the SPEC's forced-lane clause for CAP-6 was missing from FR-S325-9, its PRD twin. The real-index test could have read SKIPPED on every default run.
  - Pass 3 F-1: the alarm literal at `execution.py:212` would page the operator on a read that never happened.
  - Party `tea-1#F-1` CRITICAL: the CAP-1 test was not RED first and had no paired control.

**Repairs that introduced defects: the s324 section 7.5 pattern recurred.** This is my title-level reading of the finding headings.
- At least 3 of pass 2's 7 MAJORs sit on repair-written text or on a SPEC-only landing:
  - `p2 part1 F-1`: CAP-6's repaired test moves onto a harness every default run skips.
  - `p2 part1 F-2`: "The p1 repair's new empty-read rule at :50 sits beside the SUCCESS-only predicate at :48".
  - `p2 cross F-1`: the CAP-8 conditional fixture "landed in the SPEC only; FR-S325-12 still demands three RED-then-GREEN fixtures unconditionally".
- At least 1 of pass 3's 4 MAJORs is of the same kind: `p3 cross F-1`, "the p2 CAP-6 forced-lane repair landed in the SPEC only". The CAP-6 forced-lane defect was repaired, re-found in the SPEC-only form, and re-found again. That makes three passes on one item.
- Two further pass-3 findings I could not trace to a repair: `p3 F-1`, and `p3 cross F-2` (the SPEC's PUT-scope list contradicts CAP-2).
- Pass 2's own text names a locator missing "in text the p1 repair wrote".
- The same SPEC-only-repair class produced the s324 pass-1 CRITICAL. It is now in three consecutive sprints, with the same cause: a repair writes one of two twin documents.
- The step file tells the remediators to repair the SPEC only through its render path. Nothing tells them to carry the same change to the PRD twin.
- **DEFECT.** A diff-scoped check on every repair, as s324's section 7.5 proposed, is still unbuilt.

**The stale-open class repeats.**
- Elicitation has 11 headings whose first words read "still reads as open", "still calls ... open" and the like, after the operator answered. Nine of them are MAJOR.
- Examples: the Summary calls OQ-4 open after D-S325-18, and FR-S325-2 calls D-S325-17 and D-S325-18 open.
- Party `pm` seats flagged the same thing ("PRD still calls D-S325-11..13 unanswered").
- s324 had the same pair at CRITICAL (D-5 and D-6 listed OPEN after LR-S324-14 and LR-S324-15).
- A mechanical join of answered decisions against open-text mentions in SPEC and PRD would catch the whole class. It belongs in `requirements-bookkeeping.sh --precheck`, which already carries FENCE and MIRROR.

## Seats: the step names two, the lead ran four

- Step line 387 names party seats "Architect, Dev". The lead recorded "Seats pm/architect/dev/tea" in the 06:23 snapshot activity line and dispatched 32 seats (4 seats x 7 parts + 4 cross).
- The extra 16 seats (pm and tea) cost $10.9 at the 1-hour rate and 30 agent-minutes, and they add findings to the party repair and its serial tail (about 35 min).
- A tea seat produced the party round's only CRITICAL I could attribute (`tea-1#F-1`). The pm seats' MAJOR was the stale-open class above.
- This is a pipeline gap, not a finding against the model. `gen-round-briefs.sh` takes `--seats` as a required argument, and the step's prose is the only carrier of the seat list.
- **DEFECT.** Hand the operator the choice: bind the seat list in the step so a lead cannot silently widen it, or add tea to the step. I did not measure whether pm or tea earn their cost beyond the one CRITICAL.

## Operator asks

`ask.py` run per session over the s325 requirements windows. Eight asks fall in the step, 8 more before 05:46 belong to carry-over-evaluation and are not counted here.

| Time (UTC) | Wait | Class |
|---|--:|---|
| 12-01 05:47 | 1.0 min | Matic stale-row disposition. Needed, unforeseeable, unbadged. |
| 05:55 | 2.8 min | LR-S325-5 lead interpretation. Took the marked recommendation. |
| 06:13 | 6.6 min | Deposit address, settlement token and quoter. Needed, unforeseeable, unbadged. |
| 06:28 | 1.6 min | Follow-up on the stable side. Same decision as 06:13, answered only in part. |
| 22:39 | 28.4 min | 4 questions from the party escalations. Unbadged. |
| 23:09 | 37.5 min | LR-S325-12 counter. Same decision answered before: it extends D-S325-5 and a 2026-11-23 ruling. Unbadged. |
| 12-02 00:13 | 33.2 min | Counted unit of the gas-read budget. Follow-up to the "2 total" answer. Unbadged. |
| 02:14 | 25.7 min | Status ask. Not a decision. |

The waits sum to 136.8 min of the step's 151 min of operator wait. The unbadged asks at 22:39, 23:09 and 00:13 are 99.1 min, 72% of ask wait.

- **Status ask (DEFECT).**
  - At 02:14 the lead asked "Proceed? Continue automatically (Recommended) / Hold before p3". The operator answered at 02:40.
  - The lead's own reply at 02:40:39 says it was not a pause the pipeline owes: "Rule 3's pause points are ambiguity, the production checkpoint, and sprint-scope confirmation".
  - Cost: 0.43 h in-session; lead dollars are $0.
  - Mechanism: no step file asks it. This is a lead choice, so any fix is in the lead's rules or a hook, not the step text.
- **Same question asked twice (DEFECT).**
  - The 06:28 ask re-asks the 06:13 item, because D-S325-12 answered only the token.
  - The 00:13 ask settles what the "2 total" gas-read budget counts. The earlier ask (05:05) named the call as "reads gas price 4 times" without naming the counted unit.
  - Fixing both needs a question-quality check at ask time, not a script.

## F. Verdicts per part

All figures are UPPER BOUND unless measured. Dollars are at the 1-hour rate; scale by 0.846 for the 5-minute rate.

| Part | Verdict | Hours and $ per sprint |
|---|---|---|
| Party round | KEEP, held to the step's two seats unless the operator rules otherwise | Extra pm/tea seats: $10.9, 30 agent-min, and some of the 35 min serial tail |
| Elicitation round | KEEP | 33 findings, 1 CRITICAL, 23 MAJOR |
| Pass 1 | KEEP | 18 MAJOR |
| Pass 2 | KEEP | 7 MAJOR, about 3 on repair-written text; about $23, 7-min seats plus repair 3.6 and lane 7.4 |
| Pass 3 | KEEP, but avoidable if repairs stop writing one twin | 4 MAJOR repaired; about $19.6, 17 min of spawn wall, lead segment about 35 min |
| Stale-open join | SCRIPT in `requirements-bookkeeping.sh --precheck` | 9 elicitation MAJORs plus the party pm MAJOR; UPPER BOUND: the party serial tail, about 35 min and $9.3 |
| Twin-sync check | SCRIPT | Prevents the CAP-6 and CAP-8 SPEC-only repairs; pass 3's $19.6 and 17 min is the ceiling |
| Status ask | CUT | 0.43 h, $0 |

- **Pass 3 as a ceiling.** Preventing repair-introduced MAJORs would not guarantee a pass-2 MET: all 7 pass-2 MAJORs counted as blocking under the over-25%-SPEC-rewrite rule, and removing 3 leaves 4, still over the ceiling of 3.
- **Pass 2 is not the saving.** Nothing here shows pass 2 removable. The saving, if any, is pass 3.

## G. The step as a whole

- **Smallest version that keeps the catches:** keep the five-round shape, but with these three changes.
  - Bind the seat list in the step.
  - Add the stale-open join and a twin-sync check to the bookkeeping script.
  - Run the diff-scoped review of each repair before the next full pass counts.
- **Redesign:** none supported by this reading.

## H. Not measured, and whether it was available

- **Party seat findings by seat:** available. Only shard 1's seat headings are parseable in the repair record, and the seat files themselves are untracked in graph. I could have read them from the lead's transcript but did not.
- **Overlap between rounds:** available (title-level read of the four files). Not done beyond the stale-open class.
- **Per-round dollars for the party, elicitation and pass-1 rounds:** available from `spawns.jsonl`. I gave only pass 2 and pass 3.
- **Whether the 129 party findings drove the 35-min serial tail:** the tail also carries 6 operator-owned escalations. I did not split them.
- **Compaction causes:** the 9 compactions and the 43 Reads of `requirements.md` are counted, not diagnosed.
- **Downstream use of the findings content:** I counted executed calls only. I did not read each later call's purpose beyond the 14 on `requirements-context.md` and the changelog.
- **Advisor calls after compactions in this step:** available, not read. The transcript at 02:11 and 02:12 shows two advisor consults during session `21a8328e`'s recovery.

## BL-508 and the other entries ai-dlc-32 owns

I did not take BL-508's done-condition reading. As instructed, I cite it as 2.57 h per story and $64.4 token-equivalent in s325, against 2.03 h and $55.6 in s323. Nothing in my step figures contradicts what I expect ai-dlc-32 to publish for the other listed entries.

## Files

Scratch directory: `/private/tmp/claude-501/s/585330788598/scratchpad/requirements.M37yq4/`, with `README.txt` naming each script.

The sources I read:
- `/Users/n8/git/ai-dlc-285-efficiency/core/skills/ai-dlc/steps/requirements.md`, `research-requirements.md` and `discovery.md`
- `/Users/n8/git/graph/.claude/skills/ai-dlc/extensions/steps-domain/`
- `/Users/n8/git/graph/_bmad-output/planning-artifacts/s325/`
- `/Users/n8/git/ai-dlc-285-efficiency/docs/analysis/pipeline-efficiency-s324-opportunities-b273/findings/step-requirements.md`
