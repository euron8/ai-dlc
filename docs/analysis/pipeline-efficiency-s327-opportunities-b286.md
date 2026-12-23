# Pipeline efficiency through graph sprint 327 (mid-flight): did the s326 round of optimizations work, where the time goes now, and what to do next

Measured 2026-12-23 (batch 286). To update this analysis, follow
[`../plans/pipeline-efficiency-analysis.md`](../plans/pipeline-efficiency-analysis.md).
That runbook names the readers, the controls and the reconciliation that must run before any figure here is republished.

This extends [`pipeline-efficiency-s326-opportunities-b285.md`](pipeline-efficiency-s326-opportunities-b285.md), which
covered graph sprints 325 and 326. It adds sprint 327 alone: no sprint has closed since s326 (`afec3a889`,
2026-12-12), and s327 is open at the pin. Evidence, reader findings and scripts are in
[`pipeline-efficiency-s327-opportunities-b286/`](pipeline-efficiency-s327-opportunities-b286/README.md).

## 1. Answer

**s327 has waited 163.3 hours on the operator and worked about 31.** At the pin (2026-12-23T06:00Z) it has finished
carry-over evaluation, requirements and architecture and is in the seventh adversarial pass of stories. 162.0 of the
waiting hours are 20 executed question calls holding 40 questions, and all 40 answers took the lead's recommended
option. 130.8 hours are questions the adversarial-series rules force: how to resolve a capped series, or whether to raise
its resolution ceiling by one.

**Did the s326 round of optimizations work?** Three separate verdicts:

- *Worked, measured in s327's planning steps:* every question carries a recommendation (40 of 40); operator answers
  folded before carry-over elicitation (0 of 39 findings re-raise an answered decision; s325 at least 15 of 33);
  `ListAgents` polling (588 calls in s325, 4 in s327); the gate overlap hold (no 300 s hold; three of about 16 s);
  the skills list off for remediator and tea seats (0 of 276 spawns carry it); resume no longer reads the owed-derivations
  file (15 reads in s325, 0); engine pulls (22 lead-active minutes each against 37).
- *Installed but never engaged:* the 30-minute proceed rule fired 0 times, because its own wording excludes every
  decision that cost time; the standing-rulings record was never created in graph.
- *Built but not measured:* every change to implementation, its gates, sprint review, deploy-validate and retro. None of
  those steps has run in s327.

**Wall clock, which was the question.** The operator wait went up, not down: 163.3 h against 13.4 h for the same four
planning steps in s325. The recommendation requirement changed the shape of the questions and not the wait, because the
cost was never the question's shape. Lead working time on the planning steps is close to s325's per story, and subagent
dollars per adversarial shard are flat (median $1.28, $1.27, $1.29 in s324, s325, s327).

**Cost.** Subagents $702 / $845 (five-minute / one-hour cache-write rate) plus $297 of advisor consults, on four planning
steps of a 14-story sprint; s325's whole sprint was $733 / $881 plus $276. The extra planning money is passes 4 to 7 of
the requirements and stories series (about $249 with their consults), not dearer agents.

**The largest opportunities** (upper bounds, overlapping; section 7 ranks them):

1. Every operator decision proceeds on the lead's recommendation after a 30-minute veto window: up to 154.3 h of waiting
   (the time beyond the 30th minute of the 15 asks that waited longer), 101.5 to 125.8 h of it at caps and ceilings, $0.
   The operator ruled this on 2026-12-23 (section 8a).
2. A question never holds finished work, and an offered option is checked runnable first: up to 34 h, $0.
3. The lead stops rebuilding round state by hand: a script digest of round records, one round driver, a generated
   recovery block: about 5 to 7 lead hours, about $100 token-equivalent.
4. The series' own rule artifacts (a line-based rewrite test, a byte-count cut, a double-counted finding): about one
   pass, about 2 lead hours, $20 to $40, and the 50-hour question one of them opened.
5. Drop the first of the two advisor consults: $95.3 for the pre-edit consult of agents with two or more successful
   consults (a second measure, every successful consult after an agent's first, is $124), up to 0.8 h. The operator
   chose this (section 8a).

## 2. Population, method and clock

- **Sprints.** The previous analysis covered s325 and s326 at the pin `EXTRACT_WIN_END=2026-12-12T20:00:00Z`. This run
  adds s327, mid-flight, at `EXTRACT_WIN_END=2026-12-23T06:00:00Z`. Control for "no other sprint closed": graph
  sprint-close commits on all refs, newest s326 `afec3a889`; `sprint 327 closed` returns 0 against 1 for 326.
- **s327.** Carry-over variant, "Epic FVS falsifiable validator closure", 14 stories, not a UI epic. The lead is a local
  model in all five pipeline sessions (`qwen38flash-m5max`; `deepseek41` for stories passes 6 and 7). Five handoffs, four
  `/ai-dlc resume` and one `/restart`.
- **Engine.** graph reconciled 0.1342.0 → 0.1348.0 → 0.1350.0 on Dec 13 before the sprint prompt, then nothing until
  Dec 22 18:31Z. Every s327 pipeline round ran on 0.1350.0. graph's installed engine at the pin is 0.1365.0. A byte
  comparison of 49 touched engine paths between the 0.1350.0 distribution and graph's copy: 46 identical, 3 differing
  only in filled template placeholders.
- **"Implemented"** means content on ai-dlc `origin/main` at `32812dc6d` (0.1368.0) and what graph's installed engine ran.
  Main moved to 0.1370.0 during the run; section 10 lists what that changes.
- **Clock.** In-session time only. The idle between a handoff and the next `/ai-dlc resume` is excluded and is not a
  finding. Six classes: lead model, lead tool, lead idle, waiting on agents under 5 minutes, operator wait, long agent wait.
- **Calls.** Executed tool calls only: each `tool_use` paired with its `tool_result`, denied and errored calls dropped.
- **Dollars.** API-list-equivalent at `roll.py` prices, at both cache-write rates, shown five-minute / one-hour unless
  marked. The advisor line is separate. The local lead costs $0; its token-equivalent is stated where it matters.
- **Extraction controls** (all passed): the all-switches-off chain at the old pin is `cmp`-identical to the previous
  run's output; defaults against all-off differ on every compared file; the six classes sum to elapsed in every column;
  the reconcile reader's fresh runs are identical to the extraction on 13 and 14 outputs.
- **Readers.** Fifteen local read-only readers, one per step or cross-cut, each with its own scratch directory; their
  findings are recovered verbatim from their transcripts into `findings/`.
- **Every opportunity figure is an upper bound** taken on s327 to the pin unless it names another sprint.

Which step files ran in s327 (executed lead Reads or `current_step_file`; control `stories-test-strategy.md`, 85 Reads):

| Ran | Did not run |
|---|---|
| `route.md`, `route-fresh-start.md`, `carry-over-evaluation.md`, `requirements.md`, `architecture.md`, `stories-test-strategy.md`, `gate-validation.md`, `_gate-procedures.md`, `handoff.md`, `_dispatch-protocol.md` (planning rounds only), `ai-dlc-update/SKILL.md` | `implementation.md`, `sprint-review.md`, `deploy-validate.md`, `retro.md`, `research-requirements.md`, `discovery.md` (one subagent read), `ui-direction.md`, `artifact-consolidation.md`, `bug-investigation.md`, `codebase-inventory.md`, `deep-codebase-analysis.md`, `doc-reconciliation.md`, `doc-repair-backfill.md` |

## 3. Sprint totals, s324 to s327

Pipeline bucket; update sessions are outside it.

| | s324 | s325 | s326 | s327 (partial) |
|---|--:|--:|--:|--:|
| Stories | 19 | 10 | 10 | 14, unfinished |
| In-session hours | 133.8 | 99.0 | 43.6 | **194.6** |
| lead model generating | 23.8 | 14.9 | 8.0 | 12.2 |
| lead tool execution | 8.8 | 3.6 | 1.9 | 3.4 |
| lead idle, no agent running | 7.1 | 3.9 | 2.0 | 2.5 |
| waiting on agents under 5 min | 19.9 | 9.6 | 10.4 | 5.9 |
| operator wait | 65.2 | 60.4 | 15.3 | **163.3** |
| long agent waits | 8.9 | 6.6 | 5.9 | 7.4 |
| Hours per story without operator and long agent waits | 3.14 | 3.20 | 2.23 | not yet |
| API $ (lead / subagents) | 1,291 (0 / 1,291) | 733 (0 / 733) | 684 (198 / 487) | 702 (0 / 702) |
| Token-equivalent $, local models priced | 1,761 | 1,016 | 789 | 1,120 (lead 418) |
| Subagent $, five-minute / one-hour | 1,290.8 / 1,552.7 | 732.8 / 881.1 | 486.5 / 570.4 | 702.3 / 845.3 |
| Advisor $ | 469.0 | 275.7 | 246.9 | 296.9 |
| Spawns | 1,390 | 719 | 332 | 688 |
| Lead calls | 14,828 | 8,997 | 4,865 | 8,839 |
| Compactions | 89 | 52 | 40 | 74 |

- The extractor's own s327 line reads 206.3 h and 19.1 h of long agent wait. 11.67 h of that is one handoff idle
  (Dec 21 04:55Z to 16:36Z, a refused push, no agent alive) that the instrument books as agent wait; it is excluded here.
  If it is read as operator wait instead, the figures are 206.3 h and about 175.0 h.
- The token-equivalent column is not like for like: local lead calls are priced at the nearest hosted lead mix.
- The 163.3 h operator wait is 14 decision spans over 30 minutes (161.8 h), one 67-minute harness failure
  ("Prompt is too long, automatic compaction failed"), and 0.34 h in eight short spans. No bare resume closed any of them.
  The asks reader's 20 calls sum to the same 162.0 h; the stories reader's eight waits sum to 122.7 h against the
  extractor's 122.64 h.

### Per step, s325 and s327 (gates merged into their step)

Columns: elapsed h | lead own | idle | agents under 5 min | operator | long agent | spawns | subagent $ one-hour / five-minute | lead calls | compactions.

| Step | El | Own | Idle | <5m | Op | Long | Sp | Sub $ | Calls | Cmp |
|---|--:|--:|--:|--:|--:|--:|--:|--:|--:|--:|
| s325 carry-over evaluation | 3.2 | 1.3 | 0.2 | 0.7 | 0.3 | 0.8 | 90 | 90.6 / 75.1 | 392 | 2 |
| s327 carry-over evaluation | 6.0 | 1.5 | 0.2 | 1.1 | 2.1 | 1.0 | 85 | 83.2 / 68.8 | 945 | 7 |
| s325 requirements | 6.9 | 2.3 | 0.3 | 0.9 | 2.5 | 0.9 | 115 | 135.4 / 113.0 | 1,136 | 9 |
| s327 requirements | 48.6 | 5.2 | 0.8 | 2.6 | 38.4 | 1.7 | 190 | 265.7 / 221.8 | 2,898 | 24 |
| s325 architecture | 14.7 | 3.5 | 0.9 | 1.5 | 8.5 | 0.3 | 144 | 178.2 / 147.6 | 2,383 | 10 |
| s327 architecture | 6.1 | 3.3 | 0.3 | 1.1 | 0.0 | 1.4 | 120 | 171.4 / 144.6 | 1,732 | 19 |
| s325 stories and test strategy | 7.8 | 3.2 | 0.2 | 1.4 | 2.1 | 0.8 | 159 | 165.3 / 136.6 | 1,380 | 11 |
| s327 stories and test strategy (open) | 131.3 | 4.8 | 0.6 | 1.0 | 122.7 | 2.2 | 282 | 313.1 / 258.1 | 2,915 | 22 |
| s327 route, handoff, pre-step | 2.5 | 0.8 | 0.5 | 0.0 | 0.1 | 1.1 | 0 | 0 | 349 | 2 |
| s327 unjoined round dispatchers | | | | | | | 11 | 11.9 / 8.9 | | |

s327 differs from s325 in three ways a comparison must carry: 14 stories against 10, 18 carry-over items against 10, and
a lead that is wholly local.

## 4. Did each earlier optimization work?

Verdicts: **worked** (measured in s327 planning), **not engaged** (installed, never fired), **not measured** (its step
has not run), **not built**. "Rel" is the first release carrying it; all are at or before 0.1350.0 unless marked.

| Change | Rel | Enforced by | Verdict in s327 |
|---|---|---|---|
| Every question carries a recommendation and a premise | 0.1349.0 | hook | **Worked.** 40 of 40 with a recommendation, 39 of 40 with a premise; 11 calls denied, 10 re-asked within seconds. Two leniencies: section 6.2 |
| A reversible decision proceeds after 30 minutes | 0.1349.0 | prose plus Stop-hook allowance | **Not engaged.** 0 timed decisions (control: 438 autonomous-decision lines). Eligible hours under the rule as written: 0 |
| "Answered before is decided" | 0.1349.0 | prose | Partly: 4 asks (5.65 h) repeat an earlier decision, all four ceiling raises |
| Block a lead-written pause with no operator action | 0.1349.0 | hook | No data: the block never fired (control: 35 other Stop-hook blocks) |
| Standing-rulings record | 0.1349.0 | hook and script | **Not engaged.** The file has 0 commits in graph; the schema cannot hold step-reserved decisions |
| Fold operator answers before carry-over elicitation | 0.1349.0 | prose | **Worked.** 0 of 39 findings re-raise an answered decision |
| Check 29 clauses graded at requirements | 0.1349.0 | prose | Consistent with working: Check 29 passed at the only architecture gate run; s325 failed 3 of 4. One sprint |
| SPEC and PRD twin sentence in repair briefs | 0.1349.0 | script | **Did not hold.** Present in 16 of 81 remediator transcripts; at least 6 later MAJORs are twin mismatches |
| Resume shows owed counts only | 0.1349.0 | script | **Worked.** 0 reads of the owed-derivations file (s325 15) |
| `snapshot-update --help <op>` | 0.1349.0 | script | Barely used: 5 of 70 help calls |
| `ListAgents` polling guard | 0.1348.0 | hook | **Worked** by count (4 calls); the lead model also changed, so the hook is not credited alone |
| Gate overlap hold 300 s to 15 s | 0.1347.0 | script | **Worked.** 3 holds, 47 s in all; about 14 minutes saved against the old rule |
| Skills list off for remediator and tea | 0.1346.0 | settings | **Worked.** 0 of 237 remediator and 39 tea spawns carry it (control: 254 of 254 adversary spawns do) |
| No lead commit during a repair wave | 0.1344.0 | hook | Engaged: 6 denials |
| Large-tree adjudication | 0.1343.0 | script | Engaged: no argument-limit crash; merges completed, slowly (section 5.8) |
| Advisor outcome line in role files | 0.1347.0 | prose | **Worked as an instrument:** 487 of 599 successful consults carry one (s325, s326: 0) |
| Update flow per pull | several | scripts | **Worked:** lead-active minutes 37 → 22, calls 180 → 96, apply runs 2.6 → 1.7, operator questions 0 |
| Late-step changes (vacuous-suite refusal, held-story declaration, retro audit re-run, scripted deferral reconciliation, pre-roll record, record-merge guard, gate-2 freeze before gate 3) | 0.1348.0, 0.1358.0 | scripts and prose | **Not measured.** Two will not fire as things stand: graph has 0 `Falsifier:` lines and 0 `GATE_ARM` rows in its four extension check files |

Still not built from the previous plan, with the later measurement beside the earlier bound: adjudication rows written
by the update driver (was 4.5 h; refused applies measured 27.0 min, and 55.7 min in s327, section 5.13); starting the gate
from the dev handoff (was 3.6 h; 0 h calendar effect measured); the gate-3 serial rule (0 h on the binding chain); the
repeat-ask hook (header equality caught 0 of 5 repeats); the twin PRECHECK line; opus seat bounds.

Two rows of the previous report's section 4 are corrected: `UNBLOCKED` did print in both s325 holds and a `| tail -3`
cut it; "validators as the producing step's last action" exists as step prose with no enforcer.

s327 filed 14 engine-defect push candidates. 13 are fixed and installed in graph (0.1351.0 to 0.1365.0); the
quote-blind metacharacter ban is in flight in this batch. None of the 13 fixes has run in a pipeline step.

## 5. The pipeline, step by step

### 5.1 Route and session start

Step files: `route.md`, `route-fresh-start.md`

`route.md` ran on four resumes and `route-fresh-start.md` once. Together they cost 10.8 start minutes in all (s325: 130.6, of which 100.9 was one operator ask). The
median resume reaches its first productive call in 3.9 minutes after reading about 120 KB (step files 48 KB, snapshot
24 KB, route files 18 KB). Nothing here is worth a change beyond the recovery block in section 6.1.

### 5.2 Carry-over evaluation

Step files: `carry-over-evaluation.md`

`carry-over-evaluation.md` took 5.96 h elapsed, 3.83 h without the operator wait, for 18 items; s325 took 3.23 h for 10. Per item, 12.8 minutes against
about 17.5, and $83.2 against $90.6 (one-hour rate). Every round has its own catch on record (party 150 findings,
elicitation 39 including a triage set that grew from 15 to 28, pass 1 a CRITICAL in repair text): **keep all rounds.**

- **DEFECT.** Two pending entries were written with a status outside the vocabulary; the gate failed Check 2 two hours
  later. The status-vocabulary validator is cited by the other three planning steps and not by this one. Up to 31
  minutes and $1.1.
- **DEFECT.** The analyst draft already named the operator's questions; they were asked 46 minutes later, with no agent
  running during the 128 minutes of waiting. Sent with the party dispatch they overlap the round: up to 43 minutes.
- **DEFECT.** The step settled directions without pinning the set, threshold and counting rule; requirements paid
  (a CRITICAL at pass 5 on four items the pinned set still missed, and five follow-on decisions).
- The serial repair lanes took about 41 minutes (s325: 37): section 6.4.

### 5.3 Requirements

Step files: `requirements.md`, `research-requirements.md`, `discovery.md`

`requirements.md` took 48.6 h elapsed against 6.9 h in s325; 38.4 h waiting on the operator. Up to the three-pass limit the step looked like
s325: $142 against $135 (one-hour rate) and about 4.7 h against 4.4 h without operator waits. Everything after is the
post-limit series: 78 spawns, $124, 5.65 lead hours and 34.4 h of waiting for five cap rulings. `research-requirements.md`
and `discovery.md` did not run as steps.

- **Value by pass.** Real catches through pass 4 (38 backlog ids wrongly called status-less; a triage set defined the
  old way). By pass 7, 0 of 4 findings are substantive. Of the post-limit blocking MAJORs, 17 are substantive, 18 are
  record, citation or derivation items and 6 are duplicates.
- **DEFECT: the byte cut.** The cut anchor counted all of SPEC plus the whole PRD (231,224 B; about 100 KB of it assigned
  to no shard). Pass 4's fixes grew the subject by 3,284 B; closing the cut took a 288-minute question and 140 lead
  minutes to end 17 B under, and pass 5 raised two MAJORs about the cut.
- **DEFECT.** One defect filed by two shards was summed as two and stamped pass 5 divergent.
- **DEFECT.** A full pass 4 was dispatched past the cap, stopped and redone ($23.0). The cap-guard cause matches a fix in
  0.1354.0 that has not run on this step.
- **DEFECT.** Elicitation reviewed text the operator had already overruled: 14 of 32 findings turn on answered
  decisions. The fold-before-elicitation rule was built for carry-over evaluation only.
- **DEFECT.** A consult on the prose of one resolution record took 28 minutes and 147 calls after the cycle state was
  already resolved; no later step read that record.
- The sprint's requirements text grew from 61 KB to 131 KB with the requirement count unchanged at 16. The same
  requirements live twice (SPEC 39 KB, PRD section 91 KB).

### 5.4 Architecture and ui-direction

Step files: `architecture.md`, `ui-direction.md`

`architecture.md` took 6.07 h elapsed, 4.68 h active, 0 h operator wait, $144.6 / $171.4; s325 took 14.69 h with 8.46 h of operator wait at
$147.6 / $178.2. Check 29 had 0 FAILs. The party round (36 seats, 173 findings, $52.3, 106 issues repaired on a single
seat's report) stays. `ui-direction.md` did not run (not a UI epic). Changelog and record mechanics before the gate took
13 minutes that a close script could write.

### 5.5 Stories and test strategy

Step files: `stories-test-strategy.md`

`stories-test-strategy.md` has taken 131.3 h elapsed so far; 122.7 h waiting on eight questions; the agent rounds together ran about 4.3 h. $325 in subagents
(one-hour rate) plus $109 of advisor consults, against $158 plus $50 in s325. Authoring through pass 2 cost $13.6 per
story against s325's $15.8; passes 3 to 7 added $132.7.

- **The late passes are not waste.** Passes 5 to 7 found five CRITICALs (acceptance checks a correct build could not
  pass in stories 1.2, 2.1, 2.2 and 5.1, and a missed reopen in 5.2). 8 of the 10 CRITICAL or MAJOR findings in those
  passes sat in stories unchanged since the previous pass, so narrowing a pass to changed stories would have missed them.
- **BLOCKER: a question froze finished work.** Four unrelated questions went out while pass 3 ran. Its members finished
  six minutes later and sat unmerged for 26.2 h; the lead made 0 tool calls until the answer (control: 57 in the seven
  minutes before).
- **BLOCKER: the 25%-rewrite test counts whole lines.** All four pass 4 MAJORs quote text the repair introduced. On a
  word measure the pass is met (a reader's recomputation, not a merge run). The cap it produced opened the 50.0 h
  question and led into passes 5 to 7.
- **DEFECT.** Pass 2's merge was refused by a cross-directory rule and could not be cleared: $27.7 plus $8.3 of consults
  discarded and a 24.8 h question. Fixed in 0.1351.0, not yet exercised.
- **DEFECT.** An option the operator chose could not run without a ceiling raise it did not mention: a second question, 3.4 h.
- **DEFECT.** The test strategy was written after the dead pass 2 and before the stories settled. 22 of its 155 rows
  belong to criteria changed since, and no adversarial review of it exists.

### 5.6 Implementation build

Step files: `implementation.md`, `_dispatch-protocol.md`

Did not run. 0 lead Reads of `implementation.md` (`_dispatch-protocol.md` was read only for planning rounds), 0 qa and 0 code-reviewer seats (control: 254 adversary seats). The built
items of the previous plan are installed and unmeasured. The record-only re-review route is built and still owes a sprint.

### 5.7 Implementation gates

Step files: `implementation.md`

The gates of `implementation.md` did not run. From committed verdict files of s321 to s326 (125 files): Checks 2, 5j, 8 and 10 have 0 FAILs. 5j is
mechanical and could be a script row; Check 2 guards a rare serious miss and should fold into the 2a/2c scripts rather
than go; 8 and 10 stay by the operator's earlier ruling. Removing a row does not remove the seat, so the saving is
small. The earlier "7 of 11 never failed" is wrong for 11 and 11a (2 and 6 FAILs).

### 5.8 Gate validation as a procedure

Step files: `gate-validation.md`, `_gate-procedures.md`

Two planning gates ran under `gate-validation.md`. Carry-over: 62 minutes, one FAIL pass and one PASS. Architecture: 69 minutes, PASS.

- **BLOCKER (BL-1365, in flight in this batch).** `gate_adjudication.py` treats any directory a derived-fence command
  names as an operand and walks it; the token `.` (in `grep -c .`, found by the carry-over reader) and the empty token
  (in `grep -c ''`, found by the architecture reader) both resolve to the repository root. Each merge hashed 221,018
  files for each of four checks, `.git` and `node_modules` included, took about 8 minutes (four merges: 8.0, 8.1, 8.2,
  8.4), and wrote a 115 to 118 MB merge-subjects file. Two merges were refused on a vanished transient file. The files
  then entered `git add -A` and the secret scan: two failed gate commits and one handoff commit stuck for about 20
  minutes. About 0.55 h of merge calls in s327 plus up to 0.5 h of commit delay; up to 1.3 to 1.6 h a sprint if the
  later gates pay the same. The 8 minutes is the whole merge call, not the walk's share.
- The carry path this walk serves carried 0 checks in 3 verdicts. Whether it carries anything once the walk is fixed is
  open, and is recorded under BL-1365.
- Ten planning checks still go to the adjudicator by judgment; Check 2 is a script-arm candidate and is in flight.
- `_gate-procedures.md` holds the series rules of sections 5.3 and 5.5 and the reservation "The operator picks the kind".

### 5.9 Sprint review

Step files: `sprint-review.md`

`sprint-review.md` did not run. New from the step text and s326's record: dispatch the adversary with the party round, one disposition and
one repair wave: up to 16 minutes (s326), about $0.

### 5.10 Deploy-validate

Step files: `deploy-validate.md`

`deploy-validate.md` did not run. New: retro's read-only seats and close-out gather can start at the production checkpoint (up to 15.3
minutes in s326); pre-roll production reads can be dispatched during the sprint-review gate (up to 17.1 minutes). The
previous 1.3 h bound for this seam included a one-off 46.9-minute database downsize; the repeatable ceiling is the
31.5-minute checkpoint wait.

### 5.11 Retro

Step files: `retro.md`

`retro.md` did not run. s326's 87 KB retro document had 0 Reads in s327's sessions (control: the push-candidate ledger, 174 hits in
14 sessions). That supports trimming its drafted prose (26.0 and 32.5 minute draft phases in s325 and s326), not cutting
the document: s325's was read 9 times inside s326's retro.

### 5.12 Handoff, recovery and snapshot duties

Step files: `handoff.md`

- **Compactions:** 74 in 23.9 lead-active hours, 3.1 an hour against 1.7 (s325) and 1.75 (s326). Sizes before and after
  are unchanged, so the cause is faster growth: tool results about 39% of it, retained thinking about 38%. From a
  compaction back to productive work takes a median 168 s, 4.05 h in all; 581 of the calls in those windows are read-only
  state queries. The lead is rebuilding the round's state by hand.
- **Handoffs:** five, about 63 active minutes. Nine handoff commits for five handoffs, because `handoff.md` puts the
  commit before the advisor consult.
- **Snapshot writes:** 502 calls, 1.51 h; calls over 10 s fell from 39 (s325) to 1. Back-to-back writes remain (192).
- **Commits (graph side):** 136 lead commits at a median 22.7 s, 49 minutes in all, against about 1 s in s325 and s326.
  Cause not measured; the pre-commit configuration did not change. Reported to the operator, not an engine item.
- One handoff's push was refused by the pre-push rule-file audit and sat 11.7 h (excluded idle, reported as a defect to
  look at); another waited 68 minutes on graph's full pre-push suite.

### 5.13 The update flow

Step files: `ai-dlc-update/SKILL.md`

Nine pulls under `ai-dlc-update/SKILL.md`, 552 minutes from command to merged PR (Dec 13: 98; Dec 22 to 23: 453), about 200 lead-active minutes,
$9.9 / $11.9 hosted plus $12.9 token-equivalent. Commands were in flight for 82% of that time.

- A pull costs 35 to 45 minutes whatever it delivers: time does not track files or releases.
- **DEFECT.** One pull delivered no version change (upstream moved by a commit touching only distribution-only fixtures)
  and still ran a 16.5-minute apply and a PR: 44 minutes.
- **DEFECT.** Six of nine pulls ran a full apply that refused on missing layer adjudications and wrote nothing: 55.7
  minutes. A lister for the missing rows already exists and runs after the render.
- **DEFECT.** The reuse of a refused round's detector results (0.1305.0) shows no sign of firing.
- No pipeline step ran between the seven Dec 22 to 23 pulls. One pull would have saved an estimated 5.3 to 7.0 h
  elapsed. When graph pulls is the operator's; it is reported, not planned.
- Blanket auto-approval of layer verdicts is not safe: the register holds 51 historical exceptions.

### 5.14 The minor steps

Step files: `artifact-consolidation.md`, `bug-investigation.md`, `codebase-inventory.md`, `deep-codebase-analysis.md`, `doc-reconciliation.md`, `doc-repair-backfill.md`

None of `artifact-consolidation.md`, `codebase-inventory.md`, `deep-codebase-analysis.md`, `doc-reconciliation.md` and
`doc-repair-backfill.md` ran in s327 (0 executed reads each). `bug-investigation.md` did not run either; its fixed output
path was corrected in 0.1352.0. None
can be judged for value from this sprint.

## 6. What cuts across steps

### 6.1 The lead's own time

24.1 lead-active hours, 8,839 calls; the lead generated for 13.8 h, and 81% of that with no agent running (s325: 66%).
Seconds per call barely rise with output size, so fewer calls is the surer lever.

| Where it goes (overlapping) | Calls | Hours | Token-equivalent $ |
|---|--:|--:|--:|
| Reading finding and repair records | 1,326 | 2.71 | 63 |
| Record bookkeeping (snapshot, ledgers) | 1,237 | 3.0 | 58 |
| Joins, merges, validators, gates | 847 | 2.1 | 40 |
| Refused calls and their repair | 1,184 | up to 2.34 | 56 |
| Reading engine source and `--help` | 718 | 1.16 | 34 |
| Compaction and recovery | | about 2 | 16 |

- 71 `Agent` calls were refused by the dispatch guard for a missing deliverable line: the brief generator prints ready
  dispatch prompts for party rounds only.
- Step files total 980,533 B at 0.1368.0 (961,992 at 0.1342.0; 971,235 at 0.1350.0). The trim to the implementation step
  in 0.1346.0 has been outgrown. 166 of 446 step-chunk reads were exact repeats within a session.

### 6.2 Waiting on the operator

| Class | s324 asks / h | s325 | s326 | s327 |
|---|---|---|---|---|
| Needed and unforeseeable | 7 / 8.0 | 3 / 3.2 | 4 / 1.1 | 0 / 0 |
| Same decision answered before | 22 / 10.7 | 2 / 3.0 | 3 / 0.3 | 4 / 5.65 |
| Took the marked recommendation | 24 / 17.7 | 14 / 21.2 | 15 / 6.1 | 16 / 156.3 |
| No recommendation | 13 / 15.6 | 19 / 13.2 | 12 / 6.8 | 0 / 0 |
| Not a decision | 3 / 9.1 | 5 / 0.4 | 2 / 0.0 | 0 / 0 |

- The operator's ruling of 2026-12-23 (section 8a) removes every exclusion named below; they are described here as
  they stood in s327.
- Twelve asks (130.8 h) are forced by the series mechanics; four of them raised the ceiling one step at a time (55.6 h).
- **Why the 30-minute rule never fired.** Its exclusion list names money path, live mutation, locked requirement,
  scope, step-reserved decisions and operator-owned values, "a cap, a ceiling" among them. The gate procedure reserves
  the cap kind to the operator, and the convergence validator refuses a resolution record that does not quote an
  operator message written after the blocking pass. The timed route is a background beat the lead must choose and arm;
  the lead used the question dialog all 20 times, and a pending dialog holds it completely: no lead output inside any of
  the 20 spans, and a task notification queued for 26 hours.
- 66.9 h of the 162.0 h fall between 22:00 and 07:00 local. Inside every ask over 30 minutes there are 0 typed
  operator messages in any project on the machine (control: 140 in the window): the operator was away, not deliberating.
- No notification is configured to say a question is waiting.
- **Hook leniencies.** A byte count written `~180` passes as a premise locator; two Recommended badges on one question pass.

### 6.3 Subagent tokens and dollars

689 spawns, $702 / $846, plus $297 of advisor.

| Seat | Spawns | Exec $ five-minute | Advisor $ |
|---|--:|--:|--:|
| Adversarial shard | 194 | 271.9 | 131.5 |
| Party seat | 156 | 132.5 | 25.8 |
| Cross shard | 19 | 69.9 | 27.2 |
| Elicitation adversary | 40 | 63.5 | 22.7 |
| Remediator part | 177 | 59.5 | 34.3 |
| Others | 103 | 105.4 | 55.4 |

- Fixed first-request context is $144 (20.5%): embedded role contract $55, skills list $35, tool definitions $31.
- The skills list is still loaded by the adversary role ($28). It is used by elicitation (40 of 40 spawns) and never by
  adversarial or cross shards (0 of 213), so switching it off needs a separate shard role.
- **DEFECT.** Agents read their own role file although it is embedded: $8.4 / $10. Two step files order that read
  against the dispatch protocol.
- **Rejected on measurement:** part-scoped subject extracts (about $5); a one-hour cache tier for subagents (it would add
  $143 to save $3.5).
- Repricing every opus-class seat at the cheaper model: up to $266 / $320, with no quality evidence from s327.

### 6.4 Tools, serial tails and the advisor

- **Serial tail after a parallel repair.** Across 19 repair waves the parallel wave totals 1.36 h and the serial lane
  and fan-in after it 5.58 h (lead time between steps included). Splitting the lane two to four ways: 1.40 to 2.11 h, $0.
- **Advisor.** 936 attempts, 599 successes, 221 rate-limited. Outcome lines on 487: 124 caught, 320 adjusted, 43
  confirmed, 0 ignored. Of the 124 catches, 78 are content defects ($3.81 each), 25 are unverified claims, 21 are record
  mechanics. After a "caught" the agent re-edited its file in 87 of 111 cases; after a "confirmed" in 7 of 34: the
  self-report discriminates. The first of the two consults: 180 calls, $95.3, 3 catches, up to 0.81 h of wall.
  That is the pre-edit consult of agents with two or more successful consults. A second measure over a different
  population, every successful consult after an agent's first, is 196 calls and $124. Consults at the chunked-write
  call points were not classed separately.
- By role: remediator $0.79 per catch (keep); adversary's pre-deliverable consult removes false findings before repair
  (keep); tea, architect, pm keep; analyst $7.3 for one catch of an unverified claim.
- The lead made 158 successful consults (72 of them the first after a compaction) and has no outcome-line duty.

## 7. Ranked action plan

Ranked by wall clock. Every row is an upper bound on s327 to the pin unless marked; rows overlap and must not be added.
Carriers are existing open entries except rank 4; the lead allocates ids.

| # | Goal and changes | Hours | Dollars | Carrier |
|--:|---|--:|--:|---|
| 1 | Every operator decision, whatever its tier, proceeds on the recommendation after a 30-minute veto window, filed as a pending decision and never as a dialog; the rule's exclusion list goes and the validator accepts the recorded decision | up to 154.3 waiting (101.5 to 125.8 at caps and ceilings) | $0 | BL-972 |
| 2 | A question that gates no work never blocks; each offered option is checked runnable; carry-over's questions go out with the party dispatch; a waiting question is announced | 25.7 + 8.2 + 0.7 waiting | $0 | BL-972 |
| 3 | The lead's round work becomes scripts: a digest of round records, one round driver, a generated recovery block, dispatch prompts for every round, validators at the producing step | about 5 to 7 lead | about $100 token-equivalent | BL-819 |
| 4 | The series' rule artifacts: word-based rewrite test; no byte cut on a planning subject; one defect counts once; record findings do not block; consult scoped to the document; answers folded before requirements elicitation; test strategy after the series is met | about 2 lead and one pass, plus the questions they opened | $20 to $40 | new goal |
| 5 | Split the serial lane and fan-in after a parallel repair | 1.40 to 2.11 | $0 | BL-716 |
| 6 | The gate merge stops walking the repository; merge-subjects files stay out of commits | 1.3 to 1.6 a sprint | $0 | BL-1365 |
| 7 | The update flow stops at resolve when nothing shippable changed, lists missing adjudications before the render, and times its detectors | about 1.7 per nine pulls | about $2 | BL-1190 |
| 8 | Drop the first advisor consult; give the lead the outcome line | 0.81 | $95.3 (pre-edit consults); $124 by a second measure (section 6.4) | BL-1265 |
| 9 | Sprint-review adversary beside the party round; retro's read-only seats at the production checkpoint (s326 figures) | about 0.5 | $0 | BL-1189 |
| 10 | Fixed context: no role-file re-read; `Agent` disallowed on adversary and architect; a shard role without the skills list | 0 | $13 to $17, plus $28 to $34 | BL-1187 |
| 11 | Instrument: price the local models; stop booking a no-agent gap as agent wait; know `gate-run.sh` | 0 | 0 | BL-1265 |

## 8. Decisions

### 8a. Operator decisions (2026-12-23)

1. **Every operator decision takes the 30-minute timed route, whatever its tier.** The lead records its recommendation
   with a 30-minute veto window, keeps working, and proceeds unless vetoed. The operator first chose this for cap and
   ceiling rulings, then widened it in the same session: money path, scope, locked requirement, step-reserved and
   operator-owned decisions are no longer excluded. The rule's exclusion list goes; the veto window is the control.
2. **Late passes: keep reviewing to convergence at full width, and fix the rules** that made the passes slow.
3. **Advisor: drop the first consult,** keep the one before the deliverable, for every role. This takes the keep-or-cut
   decision left open in the previous report.
4. **Seat models: no change.**

### 8b. Decided from evidence under the standing rules (reported, not asked)

- Every review round of carry-over evaluation, and the party and elicitation rounds of requirements, architecture and
  stories, stays: each has a named catch.
- Narrowing an adversarial pass to changed stories is not built: 8 of 10 late findings sat in unchanged text.
- Part-scoped subject extracts and a one-hour subagent cache tier are not built.
- The gate walk is a defect and was scheduled by the lead as BL-1365 without waiting for this report.
- Not removed for lack of evidence either way: the gate carry path (0 checks carried in 3 verdicts, under a defect that
  may be why), the round dispatcher seat ($15 / $19; what it saves the lead was not measured), the analyst consult.

### 8c. Graph's side, reported to the operator

Seven pulls in two days with no step between them; 23-second commits; no `GATE_ARM` rows in the extension checks and no
`Falsifier:` lines, so two built engine items cannot fire; no notification configured; a typed merge approval given late
cost 32 minutes over three pulls.

## 9. Corrections to earlier published figures

| Figure | Published → now | Cause |
|---|---|---|
| s325 hours; operator wait; hours per story | 106.0 → 99.0; 67.4 → 60.4; 10.6 → 9.9 | typed-resume switch (the earlier report stated about 99.0 beside its table) |
| API $, s324 / s325 / s326 | 1,426 → 1,291; 799 → 733; 756 → 684 | sonnet cache-read price fix |
| Token-equivalent $, s324 / s325 / s326 | 2,215 → 1,761; 1,162 → 1,016; 870 → 789 | price fix; s325 also gains the local models `roll.py` did not price |
| Subagent $ one-hour / five-minute, s325 | 947.2 / 798.8 → 881.1 / 732.8 | price fix |
| s325 stories row | 7.2 → 7.8 h, 142 → 159 spawns | sliced-read switch |
| s325 deploy-validate row | 34.3 → 27.3 h | typed-resume switch |
| "`UNBLOCKED` printed 0 times" | false: it printed in both holds | a `tail -3` cut it |
| "7 of 11 gate-3 judgment rows never failed" | wrong for 11 and 11a | 2 and 6 FAILs over s321 to s326 |
| Pulls on Dec 22 to 23, stated during this run as six, then eight | seven sessions, six version transitions | one pull delivered no version change |

Instrument defects found by this run: `roll.py` omits three local model names (93% of s327's lead calls priced at $0 in
token-equivalent); `extract.py` books a long gap closed by a non-human record as agent wait with no agent alive (11.67 h
in s327, 0.92 h in s325), does not recognise `gate-run.sh`, and prints `declared=0` for a sprint with declarations; the
`gate[carry-over-evaluation]` row reads 0.5 h for a 62-minute gate; the update bucket books command-in-flight time as
operator wait.

## 10. Not established and not measured

- **Any effect on implementation, its gates, sprint review, deploy-validate or retro:** not available until a sprint runs them.
- **Whether the operator would have vetoed any timed default,** or was reachable on another device: not available.
- **Hours a non-blocked lead could have used during series-blocked asks:** needs a dependency replay; only one ask has direct evidence.
- **Whether the five late stories CRITICALs would have been caught at implementation:** not available.
- **Findings per shard with and without a successful consult,** and whether the next pass would have found each advisor catch anyway: available, not run.
- **The cause of graph's 23-second commits, the 71-minute apply, and the walk's share of the 8-minute merge:** need timing runs, which this analysis does not make.
- **What the round dispatcher saves the lead; which record reads changed a lead decision; s324 and s325 classed the same way as section 6.1:** available, not done.
- **Dollars of the lead's 146 advisor consults through the stand-in tool:** not in the transcripts.
- **The 0.1347.0 advisor-gate lines and the 0.1344.0 source-line refusal:** available, not checked.
- **Landed since the pinned tree:** 0.1369.0 (pull override commits, held-story report), 0.1370.0 (gate-2 freeze shard
  merge) and 0.1371.0 (a fixture conversion around the update flow's hard-blockers script) touch `pull.sh`, the update
  skill, `validate-held-stories.sh`, `merge-review-shards.sh` and `implementation.md`. None builds a row of section 7. In flight in this batch and overlapping it: BL-1365 (rank 6), the Check 2 vocabulary
  arm (rank 3's validator row), the quote-blind validator fix.

## 11. Reproduce

```
# extraction, control and reading chain, as run (paths inside name this run's scratch directory)
bash docs/analysis/pipeline-efficiency-s327-opportunities-b286/scripts/extract.sh.txt
# findings recovered verbatim from each reader's transcript
python3 -I docs/analysis/pipeline-efficiency-s324-opportunities-b273/scripts/recover.py <subagents dir> <out dir>
# reconcile pass: one variant per switch, then the tables
bash docs/analysis/pipeline-efficiency-s327-opportunities-b286/steps/reconcile/runall.sh.txt
```
