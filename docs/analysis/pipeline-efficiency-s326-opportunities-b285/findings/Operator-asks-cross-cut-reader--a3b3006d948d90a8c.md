<!-- reply 2026-12-12T22:05:48.604Z -->

**operator-asks reader: classification of every operator ask in s325 and s326**

## Summary

- **Asks.** There were 79 `AskUserQuestion` calls in the two sprints: 43 in s325 and 36 in s326. Six were denied by the ask-shape hook and nothing reached the operator, so 73 asks were answered. Their total wait is 41.02 h in s325 and 14.30 h in s326. This matches the extraction's own ask accounting exactly (see Commands).
- **Concentration.** In s325, 8 asks of an hour or more hold 35.1 h, which is 52% of the 67.4 h operator wait. Add three non-ask waits (a 546 min blocked-handoff wait and two pause-flag spans of 495 and 419 min) and 11 waits hold about 55 h, or 81.5%. In s326, 4 asks of an hour or more hold 8.6 h of 15.3 h (56%).
- **Critical path.** Almost nothing else ran during waits. In s325 sessions other than the waiting lead were active 0 min across all 39 answered asks. The waiting lead's own subagents were active 42 of 2,461 ask-minutes (1.7%). In s326 other sessions were again 0 min and own subagents were active 66 of 858 ask-minutes (7.7%, up from 1.8% in s324). The same check on the 9 non-ask waits of 30 min or more also gives 0 activity.
- **Standing-rulings record.** It was not created in graph. `_bmad-output/operator-standing-rulings.md` is absent at graph main `afec3a889`, with 0 commits on any ref. The control, `operator-answers-history.md`, has 285 commits. The hook and reader are installed in graph, but with no record the hook fails open and can never fire. 0 of the 79 asks carried the `Standing ruling proposal: match=` marker, against a control of 43 asks that carried `(Recommended)`.
- **By design the record cannot reach most of these asks.** Rule 11 limits rows to `pipeline-family` and `update-family`. It puts locked-requirement, gate-stop, operator-relief and scope-confirmation asks on an Outside list. The s325 and s326 asks were mostly money-path values, live-database changes, locked requirements and gate waivers.
- **Marked recommendations.** The ask-shape hook (0.1295.0) engaged: 6 of 79 calls were denied, each re-asked within about a minute. Of 119 questions that reached the operator, 71 were `UNBADGED`, 53 carried `(Recommended)` and 6 carried both. No-recommendation asks fell from 30 asks and 2,337 min in s324 to 18 asks and 774 min in s325 and 12 asks and 103 min in s326.
- **UNBADGED backlash.** Four operator replies rejected the question itself:
  - #21: "I don't know why you won't give a recommendation becuase it's a 'money-path' item… needs to be fixed."
  - #52 Q4: "I don't understand the ramifications of these choices or why it's a choice at all."
  - #64: "literally have no clue why you are asking me this."
  - #46: "increasing timeouts is papering over fhe actual problem."
- **Proceed-on-recommendation.** It is installed but nearly unused. The only ids in graph at `afec3a889` are DP-325-1, DP-325-17 and DP-326-1. A `DECISION PENDING — DP-` heading appears in 2 transcript lines. DP-325-17 was a lead decision followed by ask #22, which cost 85.7 min. By its own rule it excludes live-system, money-path, locked-requirement, scope and gate-STOP decisions.
- **Handoff-idle check.** The extraction does count some resume-adjacent gaps. In s325, 5 operator-wait gaps (7.99 h) follow a lead turn that told the operator to type `/ai-dlc resume`: 418.6 min of pause, 37.9 and 15.6 min of human gaps, and 7.6 min of pause. These are 11.9% of 67.4 h. s326 has 0. They are in the pipeline bucket, so they are in the 67.4 h, and the operator has already ruled such gaps out. Whether to subtract all 7.99 h or only the 363.8 min piece that ended in the typed `/ai-dlc resume` is the reconciler's call.

## Evidence

### Classes (my rules, applied in this order)

- **E:** not a decision (a status question, or a hook-denied re-ask).
- **B:** the lead re-asked something the operator had already answered.
- **C:** the operator took the marked recommendation.
- **D:** no recommendation marked. All 31 are `UNBADGED`, and #21 is the one where the operator rejected the question.
- **A:** the operator picked a non-recommended option or typed a redirect.

The class split is by hand against the extracted question text. Which asks were repeats is a judgement, not a regex.

| Class | s325 asks | s325 h | s326 asks | s326 h |
|---|--:|--:|--:|--:|
| A needed and unforeseeable | 3 | 3.19 | 4 | 1.06 |
| B same decision answered before | 2 | 2.99 | 3 | 0.33 |
| C took the marked recommendation | 14 | 21.19 | 15 | 6.14 |
| D no recommendation marked | 19 | 13.21 | 12 | 6.77 |
| E not a decision | 5 (4 denied, 1 status) | 0.43 | 2 (denied) | 0.00 |
| Total | 43 | 41.02 | 36 | 14.29 |

- **Class B citations.** The same decision answered before:
  - #22: the "2 total" gas budget, answered in #5 and re-asked in #13, #21 and #22.
  - #40: the Base offramp PUT authorization, settled in #2 Q2 and #11 Q2.
  - #64: the "All versions" ruling from #62, applied to a sibling story.
  - #77: scope grew past the operator's 08:49Z approval.
  - #79: the earlier gate waiver in #75.
- **Lead errors that cost operator time.** #33 withdrew a premise the lead had relayed falsely (32.8 min). #49 corrected the lead's own omission (10.0 min). #70 and #69 followed the lead's wording "undo on any regression", which the operator had never said (#69 is 142.7 min, class D).
- **Option-label reading, same grouping as the s324 table.** s325: 18 asks / 1,568 min where every question carried a badge, 3 asks / 119 min where some did, 18 asks / 774 min where none did. s326: 15 / 407 min, 7 / 348 min, 12 / 103 min.

### Asks of 20 min or more

Columns are ask number, UTC start, step, wait in minutes, class, and whether the pipeline could have proceeded on a recommendation. "Y" means DP-eligible, "excl" means a recommendation was marked but Rule 11 excludes proceeding, and "no-rec" means UNBADGED.

```
s325: 43 deploy 12-07T12:23 547.8 D no-rec | 42 deploy 12-07T04:14 476.0 C excl
17 arch 12-02T13:29 457.1 C Y* | 37 deploy 12-06T19:55 259.6 C excl | 10 route 12-01T20:10 97.4 A
40 deploy 12-07T02:21 93.8 B excl | 34 g[impl] 12-05T02:45 87.2 A | 22 g[stories] 12-04T16:17 85.7 B excl
12 req 37.5 D | 13 req 33.2 D | 33 impl 32.8 C Y | 36 deploy 31.1 D | 11 req 28.4 D | 14 req 25.7 E Y
21 g[stories] 24.9 D | 27 impl 24.2 D | 16 arch 23.1 D
s326: 68 impl 12-11T13:17 162.6 D | 69 g[impl] 12-11T16:23 142.7 D | 74 impl 12-12T02:55 117.2 C excl
75 g[review] 12-12T10:46 91.4 C excl | 72 impl 40.3 D | 71 g[impl] 38.7 C excl | 50 bug 35.9 D | 76 g[review] 35.0 C excl
59 bug 29.8 A | 66 g[impl] 26.3 C excl | 67 impl 24.2 A | 63 g[impl] 23.1 C excl
```

`*` #17 is an escalation from the adversary series cap, which is arguably a gate-STOP decision that Rule 11 excludes. The full 79-row table is `/private/tmp/claude-501/s/585330788598/scratchpad/operator-asks.VushqZ/table.txt`.

Overnight, using 23:00 to 07:00 ET (an assumption, taken from graph's -0500 commit offsets), 18.67 h of s325 operator wait and 4.03 h of s326 fell in the night. #43 (12-07T12:23Z, about 07:23 ET) ran 9.1 h in daytime.

### Non-ask waits

These are 26.4 h of the s325 67.4 h and 0.5 h of s326.

- **546 min, handoff step.** Session 038453, 12-05T05:37Z to 14:43Z. The lead ended with "Blocked by the guard defect. Awaiting your ruling on gitleaks and the artifact-path renames." This was a plain-text turn, not an `AskUserQuestion` call. The operator replied "you broke it, you fix it".
- **495 min, pause flag.** Session f22e84, gate-validation[implementation]. The operator replied "what do you need from me?".
- **419 min, pause flag.** Session 3e4039, deploy-validate. This is the span that ends in `/ai-dlc resume`. The next two operator replies were "what AC6 disposition is needed from me, exactly?" and "Verdict Pass on what exactly?".
- **update-bucket merge approvals.** The 10 "merge approved" waits (4.93 h) sit in the ai-dlc-update bucket (5.49 h), which `roll.txt` leaves out. This was an inference from 5.49 + 67.41 = 72.90 h in the oplog.

## Findings

**DEFECT: pause-flag and handoff-block turns carry no question.** All three operator replies to them were "what do you need". They hold 24.3 h in s325 (9.11 + 8.25 + 6.98) and 0.5 h in s326. This is an UPPER BOUND on removable hours, because a blocked lead may genuinely have nothing to run. Dollars: $0 direct (the s325 lead is local), and cache re-write after the idle is not measured. The remedy is that a pause turn ends on one stated decision, or on an `AskUserQuestion` with a recommendation.

**DEFECT: UNBADGED is the single largest class of operator pushback.** Class D holds 13.21 h in s325 and 6.77 h in s326, 19.98 h in total. No D ask can proceed on a recommendation by construction. The operator rejected the question four times. In s326 most UNBADGED asks are tuning limits on a production database (bitmap-scan limits, "window rows"), where the operator said they could not tell what was being decided. Six questions carry both `UNBADGED` and a `(Recommended)` option, which contradicts Rule 11's neutral-presentation requirement. Whether UNBADGED should shrink is the operator's scope decision, so I leave it as a question for them. The hours at stake are an UPPER BOUND, and $0 direct.

**DEFECT: proceed-on-recommendation reaches almost nothing.** Asks that carried a badge and were taken (C, B and the status ask) hold 24.61 h in s325 and 6.46 h in s326. After applying the DP exclusions (live system, money path, locked requirement, scope, gate-STOP), the DP-eligible subset is 8.95 h in s325 and 0.43 h in s326. If #17 and #18 count as gate-STOP, the s325 figure falls to 1.3 h (77.5 min). All are UPPER BOUNDS, and $0 direct.

**DEFECT: a status question held the turn.** #14 asked "No action needed… Proceed?" and cost 25.7 min. It is fully avoidable.

**NOTE:**
- Ask-shape denies cost about nothing (6 re-asks).
- The 5 repeat asks (class B) cost 3.32 h, and Rule 11's search of `operator-answers-history.md` before asking did not stop them.
- Standing rulings and dispatch-then-ask did not engage in these two sprints.

## Commands

All scripts are in `/private/tmp/claude-501/s/585330788598/scratchpad/operator-asks.VushqZ/`, with `README.txt` there.

- **Oplog.** `extract_oplog.py` is the current `extract.py` plus a logging patch (`patch.py`). `run.sh` runs it at the pin `EXTRACT_WIN_END=2026-12-12T20:00:00Z`. `segs.jsonl` is `cmp`-identical to the committed `out/segs.jsonl`. That control confirms the patch changes no accounting.
- **Ask spans.** `dump.py` is `dump324.py` with the new window and edges. It gave 43 asks / 41.02 h and 36 asks / 14.30 h, equal to the oplog `ask` class sums (`agg.py`).
- **Reconciliation.** `st.py` shows the roll pipeline bucket is 67.41 h (s325) and 15.33 h (s326). The update bucket is 5.49 h, and 67.41 + 5.49 = 72.90 h, which is the oplog total.
- **Classification.** `mech.py` and `final.py` (hand class map), `lab.py` (option-label reading) and `sr.py` (question counts and the proposal-marker zero).
- **Activity during waits.** `lanes.py`, `lanes2.py` and `lanes4.py` read every transcript. The control (any unit active in the 60 min after s325 ask #4) returned 58 of 60 minutes.
- **Non-ask waits and idle checks.** `pw.py`, `pw2.py`, `hr.py` (the resume-adjacent gaps) and `night.py` (control 3,600 s inside, 0 outside).
- **Graph reads.** Record absence: `git log --all -- _bmad-output/operator-standing-rulings.md` gave 0 against a control of 285. DP ids come from `git grep` at `afec3a889`; the absent control `DP-999-` gave 0.

## Not measured, and whether it was available

- **Operator timezone and availability.** Not recorded, so the overnight split rests on the ET inference. It could not be checked.
- **Whether DP-325-1 and DP-325-17 were true proceed-on-recommendation decisions.** I took the ids from `git grep`, and only DP-326-1 is confirmed as a `DECIDED_AUTONOMOUSLY` entry. Reading each entry was available and I did not do it.
- **Lead idle cost after TTL expiry.** Cache re-write dollars on long waits are not measured. They are $0 in s325 because the lead is local. The data was available for s326, whose lead is hosted, but I did not compute it.
- **Dispatch-then-ask adjacency.** I used own-subagent activity during the wait as a proxy and did not measure adjacent dispatch directly.
