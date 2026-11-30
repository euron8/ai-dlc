<!-- reply 2026-11-29T22:32:29.580Z -->

**Step reader `step-review`, part 1 of 2**

**Summary**
- s324's sprint review ran 2026-11-29 00:16Z to 13:38Z. The engine was 0.1277.0 until 03:38Z, then 0.1281.0 (`engine-timeline.txt`). The 3 h handoff gap (00:52Z to 03:41Z) is excluded.
- Every 0.1194.0 change (sha `809921d2b`, 2026-11-20) was installed. graph was on 0.1195.0 from its first s324 commit.
- In-session elapsed was 10.3 h (617 min), and 7.18 h of that was one blocking `AskUserQuestion` at the gate (05:49Z to 13:00Z). The rest was 3.1 h against s323's 5.7 h (s323 total 9.9 h, 4.2 h of it operator wait).
- Most of the saving is in the party round. It took 16 min on 100 seats with no errored seats, against s323's 41 min plus 19 min of rate-limit retry.
- Three changes did not take effect:
  - The verdict-grammar script was never run (0 executed calls).
  - The integration script never printed `RESULT PASS`, because of a bug in the script.
  - The ask-removal rule did not cover the gate.
- Four fix branches reflect fix-introduced defects, not late-found ones. The second adversary pass found a Critical that the first fix batch had created.
- The roll.txt "sprint-review 0.55 h / gate 8.36 h" for s324 is mislabelled. 75 min of the lead's review work sits under `implementation`. Every figure below uses my own time window, 00:15Z to 13:40Z, unreconciled with roll.txt.

**I. Decided changes**

| Change | Built (core file:line, version) | Installed at s324? | Effect on s324 |
|---|---|---|---|
| One adversary pass per composed tree, fix re-review | `sprint-review.md:76-103`, 0.1194.0 | yes | 2 passes. Pass 2 earned its place: it found 1 Critical (`fire_on_change` never fires on a first look), 1 Major and 4 minors. 4 of those 6 findings are in p1-fix code (F-1, F-3, F-4, F-5). The F-1 cause is `git show b6b387f18`. The re-review found a RED capital test and a NEEDS_REWORK on the editor branch. The report's "pass 2 is a script" claim is refuted: a script could not find these. |
| Integration script at implementation close and Step 0 | `core/scripts/sprint-integration-check.sh`; `implementation.md:745`; `sprint-review.md:63-65`, 0.1194.0 | yes | Ran 19 times in the window and never printed `RESULT PASS`. See the bug below. Step 0 found 0 integration defects (13/13 branches ANCESTOR, 19 story files). It missed 4 integration-class major clusters. |
| Retry errored seats | `sprint-review-seats.sh`, `sprint-review.md:141-147`, 0.1194.0 | yes | Ran once at 03:49Z: `examined=100 joined=100 redispatch=0`. No seat errored, so the retry path was never exercised. The effect cannot be shown. |
| Verdict-line grammar as a script | `check-sprint-review-verdicts.sh`; `gate-validation.md:231` says run it before dispatching the adjudicator | yes | 0 executed calls in lead session 666051 (positive controls: `sprint-review-seats.sh` 2, `sprint-integration-check` 17). `gates/sprint-review.arms` lists Check 1 as `judgment`, so no arm forces it. Check 1 failed at adjudication (verdict at 05:40Z), and the repair was part of the 22-min gate-repair dev run. |
| Decisions go to the deploy-validate list, except scope | `sprint-review.md:21-25`, 0.1194.0 | yes | It worked once: the lead filed `S324-14-DEAD-BASE-GAS-KEYS` as `OPERATOR_DECISION` at 00:36Z. It did not cover the gate: the Check 915 ask at 05:49Z was not scope. |
| Cut `sprint-review-next` | deleted in 0.1194.0; last live reference removed in 0.1229.0 | n/a | No effect measurable. |
| Pre-staging rule move | NOT built: `sprint-review.md:27-38` still present | n/a | graph's extension pre-staging check ran 0 times (controls positive). |

- **Integration script bug.** At `core/scripts/sprint-integration-check.sh:28`, `set -uo pipefail` is on. At lines 114-115, a group ending in `grep -E … | head | cut | sed` has `|| exit 2`. A suite log with no FAIL line therefore makes the script exit 2 silently on a clean suite. The s324 lead reproduced it (`bug_exit=2` on a clean suite, `ctl_exit=1` with a FAIL line) and filed it as a push candidate. The file is unchanged since 0.1194.0. I do not propose edits, since BL-1189's INTEGRATION fix is another owner's.
- **Integration-class majors the script's four conditions cannot see:**
  - The story 2-3 merge (11-25 22:54 EST) reverted edits from story 5.9. This was raised by architect-7, pm-7, tea-7 and qa-7.
  - The story 3-2 legacy overlay (11-27 18:31 EST) swallowed 5 modules that this sprint added. This was raised by architect-9, architect-cross, tea-11 and adversary-p1 F-2.
  - A registry-listed `db_required` module was never executed (architect-4).
  - The S323-3.2 gate fixtures went stale (architect-15).
- Each of these was found 0.7 to 3.9 days after it was created.

**s323 vs s324 (same derivation)**

Derivation: `cost.py`, `seats.py`, `branches.py`, `tl.py` and `cls.py`, all in `step-review.fvNj6b`, run over `out.efQCR6/spawns.jsonl` and `units.jsonl`. Dollars are given at the 1 h and 5 m cache-write rates. The s323 population is the report's step label, and the s324 population is my time window.

| | s323 | s324 |
|---|--:|--:|
| In-session elapsed, step plus gate | 9.9 h | 10.3 h |
| Operator wait | 4.2 h | 7.18 h |
| Elapsed excluding operator wait | 5.7 h | 3.1 h |
| Lead own / waiting on agents / long agent wait | 2.5 / 2.2 / 1.0 h | 2.1 / 0.5 / 0.5 h |
| Spawns | 167 | 140 |
| Seat spawns (errored) | 130 (34) | 100 (0) |
| Seat dollars | $139.8 / $114.9 | $97.0 / $79.9 |
| Step total dollars | $214.7 / $178.5 | $163.0 / $138.4 |
| Seat dollars per story | $7.8 (18 stories) | $5.1 (19 stories) |
| Compactions | 11 | 1 |
| Adversary passes | 3 | 2 ($10.7) |
| Party findings | 26 major + 95 minor | 116: 20 major, 85 minor |
| Distinct majors | 13 | 10 |

- s324's 10 distinct major clusters: native Leg 1 lost its owner (4 majors), stale AC3 fence (4), AC15 reverted (3), overlay (3), close-predicate CI wiring, `deepMergeEdits`, deferred AC11 selector, smoke SSM trap leak, pre-run gate, and the stale S323-3.2 fixtures. All were fixed; none was deferred.
- The 20 majors came from architect 9, tea 6, pm 3 and dev 2. qa raised 1 important and 2 mediums, and no major.
- **Severity by role** (derived with `party.py` from `sprint-review-party-findings.md`):

| Role | Findings | Breakdown |
|---|--:|---|
| architect | 35 | 9 major, 26 minor |
| tea | 36 | 6 major, 30 minor |
| dev | 18 | 2 major, 15 minor, 1 nit |
| pm | 17 | 3 major, 1 medium, 10 minor, 3 low |
| qa | 10 | 1 important, 2 medium, 4 minor, 3 low |

- **Sole-source majors, all fixed, all architect or tea.** Architect had 4: arch4 F-1 (a second tea-4 minor co-raised it), arch8 F-1, arch8 F-2, arch15 F-1. Tea had 2: tea-10 F-1 and tea-10 F-2. The only sole non-major fix was qa-8 F-1 (important, a code fix).
- Dev, pm and qa seats cost $25.2 and raised 0 sole majors this sprint. That is a one-sprint reading. The report's earlier three-sprint table still shows pm and qa sole raisers in s322, so it supports no cut.
- Cost per distinct fixed major: $10.0 at the 1 h rate ($100 over 10), against $14.16 in s323.

**Fix loop**
- The four branches are `sprint-review-fixes` (the overlay), `-editor-fix`, `-server-fix` and `-capital-fix`. Each ran two rounds, p1 and then p2.

| Branch | Dev minutes | Review and QA |
|---|---|---|
| overlay | 11 (stopped at the handoff) + 5.5 redo | review 1.0 min, QA 19.5 min span |
| editor | 3.3 + 12.4 rework + 2.6 | review 1.0 + 0.7 re-review |
| server | 13.4 + 1.2 | review 0.9 |
| capital | 16.1 + 9.5 | opus review 10.5, then a 13.4 min p2 review |

- Reviewer spans per spawn (not lead minutes) were about 1 min on three branches, against 10.5 and 13.4 min for the escalated reviews.
- The server branch carried the Critical (`fire_on_change` never fires on a first look) and was approved after a 0.9 min review.
- The fix hands, reviews, QA and remediators, plus adversary p2, cost about $46 at the 1 h rate. Gate repair added $8.5.
- Wall clock from 04:02Z to 05:34Z was 92 min. p2 alone took 46 min (04:48Z to 05:34Z).
- The operator's mid-review handoff request (00:39Z) cost 11 min of lost overlay dev work, 4.3 min of three fix-branch pushes, and 8 min before the first spawn after resume.
- Lead compactions: 1, at 05:07Z.

**Operator asks**
- 1 ask in the window, the Check 915 waiver, with 4 options and none marked recommended.
- The graph extension's own measured blocks (S308/S313/S316/S318) show this check was widened 4 times before, so it is the same decision class asked again.
- The ask was answered 7.18 h later. It was answered "Widen exemption pattern" (the commit message says "915 widen"; the answer text itself was truncated in the transcript).
- The gate-repair dev run (Checks 915, 1, 16 and 21) started only after the answer. Checks 1, 16 and 21 were mechanical repairs that did not need it. They sat idle for 7 h.

**J. New opportunities**
1. **DEFECT: the gate's pre-adjudicator step does not run.** Make Check 1's verdict script an `@close`-style script arm in `gates/sprint-review.arms`, and run Checks 16 and 21 pre-dispatch the same way. Upper bound: about 20 min of gate repair plus one adjudicator round (about 9.5 min, $2.1) per sprint.
2. **DEFECT: a failing gate check blocks on an ask.** When a gate check needs an operator waiver, file `OPERATOR_DECISION`, run the mechanical repairs and close with the check recorded FAIL-pending. Upper bound: 7.18 h in s324, and this is the only large lever. The Check 915 allow-list itself is graph's extension, which is consumer-owned.
3. **DEFECT: fix-introduced defects.** Fix batches carry a 1 min review on three of four branches. Run the escalated review on every fix, and run adversary p2 and the p1 re-review in parallel. Upper bound: about 25 min, and it removes a Critical that passed the p1 review.
4. **NOTE: per-merge checks.** The overlay-list-versus-new-tests, merge-reverted-story-edit and CI-lane-actually-executes classes are each mechanical. Run them at each story merge into the sprint branch, which was 3.9, 2.9 and 0.7 days before review. Not built; the cost of the checks was not measured.
5. **NOTE: step reread.** The step is read 5 times across the two sessions, about 13 KB per read (12,988 B, 221 lines). The graph override duplicates core §3 verbatim. Saving is small.

[PART 1 of 2 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:33:31.632Z -->

findings.md Write was denied by a hook; findings follow as 4 messages. (1 of 4) SUMMARY + A.
SUMMARY: s324 sprint review ran 11-29 00:16Z-13:38Z; engine 0.1277.0 to 03:38Z, then 0.1281.0; handoff gap 00:52-03:41Z excluded. All 0.1194.0 changes (sha 809921d2b) were installed (graph on 0.1195.0 from first s324 commit). In-session elapsed 10.3 h (617 min); 7.18 h = one AskUserQuestion at the gate (05:49:43Z -> 13:00:30Z, ask.py). Excluding it 3.1 h vs s323 5.7 h (s323 total 9.9). Party round 16 min for 100 seats, 0 errored (s323: 41 min + 19 min retry, 34 errored). Verified your timeline input: "passes p1..p10" are sprint-review-repair-p1..p10.md record repairs; adversary passes were 2 (sprint-adversarial-p1/p2.md). roll.txt labels s324 review 0.55 h + gate 8.36 h; 75 min of lead review work sits under `implementation` (666051, 03:46-05:07Z). My window 00:15Z-13:40Z, 140 spawns (cost.py), unreconciled with roll.txt.
A. sprint-review.md: 221 lines, 12,988 B, 1 code block (was 186 / 10,167 B before 0.1194.0; the release grew it +35 lines). Parts: snapshot 15-19; no-pause/OPERATOR_DECISION rule 21-25; pre-staging rule 27-38 (prose, 0 uses); Step 0 freshness + integration re-run 40-65 (script); Step 1 one adversary per composed tree 67-103; Step 2 party round + seat join script 105-147; Step 3 fix/re-validate + seam rules 149-194; Step 4 handoff validator, gate arms/adjudicator/close 196-221. ~85 lines procedure a script carries, ~90 judgment. graph layers: extensions/steps-domain/sprint-review-domain.md (75 lines; pre-staging check, 0 executed uses; controls sprint-review-seats 6, integration-check 19) and overrides/steps__sprint-review__fix-and-re-validate.md (101 lines, shadows core section 3 verbatim plus consumer binding).

<!-- message to team-lead 2026-11-29T22:33:38.428Z -->

(2 of 4) B/E: cost and catches (scripts cost.py, seats.py, branches.py, tl.py, cls.py, party.py in step-review.fvNj6b).
Timeline (Z): Step 0 00:16-00:18; adversary p1 00:19-00:30 ($5.4); party dispatcher 00:23-00:40 ($3.1), seats 100 spawns 196 agent-min $97.0 (1h) / $79.9 (5m); fix hands 00:33; operator handoff 00:39-00:52 (overlay dev stopped 11 min lost, 3 pushes 4.3 min); resume 03:41, first spawn 03:49, disposition 04:01; p1 fixes 04:02-04:23; reviews 04:06-04:31; QA 04:08-04:30; merges 04:36; adversary p2 04:49-05:02 ($5.3); p2 fixes 05:03-05:13; p2 review 05:07-05:20 (NEEDS_REWORK: capital fix turned a test RED); merges 05:27; suites 05:28-05:34; gate arms 05:35, adjudicator 05:44-05:54, ask 05:49, answer 13:00, gate repair dev-escalated 13:01-13:23 ($8.5), close 13:37.
Totals 1h/5m: s321 169 spawns $209.1/$176.8; s322 65 $82.1/$68.8; s323 167 $214.7/$178.5; s324 140 $163.0/$138.4. Seats: s321 130 $154.9; s322 45 $60.8; s323 130 $139.8/$114.9; s324 100 $97.0/$79.9 (architect $38.7, tea $33.0, dev $10.8, pm $8.1, qa $6.3). Per story seat $: 6.2, 7.6, 7.8, 5.1. Compactions 11 vs 1. Lead own/waiting on agents/long agent wait: s323 2.5/2.2/1.0 h; s324 2.1/0.5/0.5 h.
Findings by role (116): architect 35 (9 major), tea 36 (6), dev 18 (2), pm 17 (3 + 1 medium), qa 10 (1 important, 2 medium). 20 majors = 10 clusters, all fixed: native Leg-1 owner lost (4 majors), stale AC3 fence (4), AC15 reverted by story 2-3 merge (3), overlay (3 + adversary p1 F-2), close-predicate not run in CI, deepMergeEdits [""], AC11 selector, smoke SSM leak, pre-run gate, stale S323-3.2 fixtures. Sole-source majors (all fixed): architect 4, tea 2, dev/pm/qa 0 (qa-8 important sole, code fix). One sprint only; do not read as a cut for pm/qa.
Adversary p1: 0C/2M/1m. p2: 1 CRITICAL (fire_on_change never fires on first look; introduced by p1 fix b6b387f18), 1 MAJOR (story 5.3 spec stale), 4 minors; F-1,3,4,5 are defects in p1 fix code. Server p1 review ran 0.9 min and approved the Critical-bearing change.
Cost per distinct fixed major: ~$10.0 (1h) vs s323 $14.16.

<!-- message to team-lead 2026-11-29T22:33:44.809Z -->

(3 of 4) I: decided changes.
1. One adversary pass per composed tree + fix re-review: sprint-review.md:76-103, 0.1194.0, installed. 2 passes (s323 3); p2 earned (Critical). The old claim "pass 2 is a script" is refuted: a script cannot find fire_on_change.
2. Integration script at implementation close + Step 0: core/scripts/sprint-integration-check.sh, implementation.md:745, sprint-review.md:63-65, 0.1194.0, installed. 19 invocations in window, 0 `RESULT PASS` lines. BUG: script line 28 `set -uo pipefail`; lines 114-115 group ending `grep -E FAIL|head|cut|sed > $sumfile || exit 2` exits 2 silently on a clean suite. Lead repro bug_exit=2 vs control ctl_exit=1; filed PC-S324-INTEGRATION-CHECK-SILENT-EXIT-2-ON-CLEAN-SUITE; cost ~22 min at impl close. File unchanged since 0.1194.0. No edit proposed (BL-1189 INTEGRATION fix is another owner's). Step 0 found 0 defects (13/13 ANCESTOR, 19 stories). Integration-class majors it cannot see: story 2-3 merge reverted 5.9 edits (merged 11-25 22:54 EST, found 3.9 d later); overlay swallowing sprint tests (11-27 18:31 EST, 0.7 d); native Leg-1 owner lost (story 1-2 merge 11-26, 2.9 d); close-predicate registry module never executed.
3. Seat retry script: sprint-review-seats.sh, sprint-review.md:141-147, installed. Ran once, examined=100 joined=100 redispatch=0. Retry unexercised: effect not demonstrable (s323: 34+2 errored, $22.49, 19 min).
4. Verdict-grammar script: check-sprint-review-verdicts.sh, gate-validation.md:231 says run before adjudicator. 0 executed calls in session 666051 (controls: seats script 2, integration 17). gates/sprint-review.arms lists Check 1 as `judgment`, so nothing forces it. Check 1 failed at adjudication.
5. Decisions to deploy-validate list: sprint-review.md:21-25. Worked for E-1 (filed 00:36Z, no ask). Not covered: gate Check 915 waiver ask, non-scope, 7.18 h, no marked recommendation; same class widened at S308/S313/S316/S318. Checks 1/16/21 mechanical repairs waited behind it.
6. Cut sprint-review-next: deleted 0.1194.0, last reference 0.1229.0. 7. Pre-staging rule move: not built (sprint-review.md:27-38 present).
Fix branches: 4 (overlay, editor, server, capital), 2 rounds each. Dev minutes: overlay 11+5.5, editor 3.3+12.4+2.6, server 13.4+1.2, capital 16.1+9.5. Review spans overlay 1.0, editor 1.0+0.7, server 0.9, capital 10.5, p2 shared 13.4. Fix loop wall 04:02-05:34Z 92 min, ~$46 + gate repair $8.5.

<!-- message to team-lead 2026-11-29T22:33:50.070Z -->

(4 of 4) C/D, F, G, J, H.
C/D: outputs sprint-adversarial-p1/p2.md, party-mode/s324/sprint-review-*.md (100 files, 66 with findings), collation + disposition files, fix/review/QA records, repair-p1..p10. Readers: lead disposition, analyst collator, repair hands, gate Check 1 (verdict files); Check 20 counts seats only.
F verdicts: Step 0 KEEP after script fix; adversary p1 KEEP; adversary p2 KEEP when a fix added code; party round KEEP five roles, dispatch already shrunk; seat join KEEP; fix re-review KEEP and escalate depth; gate Check 1 SCRIPT as arm; gate waiver MOVE to OPERATOR_DECISION; pre-staging rule L27-38 + graph extension MOVE/CUT (0 uses); graph section-3 override MERGE into core.
G smallest version: fixed Step 0 script -> adversary p1 parallel with party round -> disposition -> parallel fix hands each with escalated review -> QA on approved tip -> adversary p2 only if fix added code -> pre-dispatch script arms for Checks 1/16/21 -> gate; waivers filed not asked; per-merge mechanical checks during implementation (overlay list vs new tests, merge-reverted story edits, registry module executed).
J (upper bounds): DEFECT wire Check 1/16/21 pre-checks as script arms: ~20 min + one adjudicator round (9.5 min, $2.1). DEFECT gate waiver must not block: up to 7.18 h (graph's Check 915 allow-list is consumer-owned; invert to deny-list). DEFECT escalated review on every fix branch, p2 adversary parallel with p1 re-review: ~25 min. NOTE per-merge checks would have flagged 3 of 4 integration clusters 0.7-3.9 d earlier (cost unmeasured). NOTE step read 5 times (~13 KB each). NOTE first 3 fix dispatches refused 13 s by Deliverable-line guard.
H not measured: s321/s322 sole-source and errored-seat numbers taken from the previous report (available); story-gate transcripts not read to test whether a per-story gate could have caught the fix-batch defects (available); lead dollars not computed; operator reason for the 7 h delay (overnight 00:49-08:00 EST) unknowable; roll.txt step labels differ from my window (unreconciled).

<!-- message to team-lead 2026-11-29T22:33:56.486Z -->

Summary (the 4 numbered messages are superseded by my final reply). s324 sprint review 11-29 00:16Z-13:38Z (engines 0.1277.0 then 0.1281.0 from 03:38Z; every 0.1194.0 change installed). Elapsed 10.3 h in-session, of which 7.18 h one AskUserQuestion at the gate (Check 915 waiver, non-scope); the rest 3.1 h vs s323 5.7 h. Party round 100 seats, 0 errored, 16 min, $97.0/$79.9 (s323 130 seats, 34 errored, $139.8/$114.9).
Top 3: (1) DEFECT: ask-removal rule did not cover the gate; 7.18 h wait, and Checks 1/16/21 mechanical repairs waited behind it. (2) DEFECT: sprint-integration-check.sh:114-115 exits 2 silently on a clean suite under pipefail (19 runs, 0 RESULT PASS; repro bug_exit=2 vs ctl_exit=1); check-sprint-review-verdicts.sh was run 0 times (gate-validation.md:231; arms file lists Check 1 as judgment). (3) Fix-introduced defects: adversary p2 found a Critical created by the p1 fix (b6b387f18); server fix review ran 0.9 min; so "pass 2 is a script" is refuted.
Contradicts the brief/report: roll.txt s324 labels (review 0.55 h, gate 8.36 h) omit 75 min labelled `implementation`; "passes p1..p10" are record-repair files, not adversary passes (2 adversary passes). Seat retry script unexercised (0 errors). No BLOCKER.
Scratch dir: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-review.fvNj6b

<!-- reply 2026-11-29T22:34:32.887Z -->

# step-review: s324 sprint review (complete findings)

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-review.fvNj6b`. It holds `README.md` and the scripts listed under the evidence. The `findings.md` write was denied by a hook, so this reply is the complete record.

## Summary

- The s324 sprint review ran 2026-11-29 00:16Z to 13:38Z. The engine was 0.1277.0 until 03:38Z, then 0.1281.0.
- Every 0.1194.0 change (sha `809921d2b`, 2026-11-20) was installed. graph was on 0.1195.0 from its first s324 commit.
- The 3 h handoff gap (00:52Z to 03:41Z) is excluded.
- In-session elapsed time was 10.3 h (617 min). 7.18 h of that was one blocking `AskUserQuestion` at the gate (05:49:43Z to 13:00:30Z).
- Excluding that ask, the review took 3.1 h, against s323's 5.7 h (s323 total 9.9 h, of which 4.2 h was operator wait).
- The party round ran 100 seats in 16 min with no errored seats and cost $97.0 (1 h cache-write) or $79.9 (5 m). s323 had 130 seat spawns, 34 of them errored, at $139.8 or $114.9.
- Three decided changes did not take effect:
  - The verdict-grammar script was never run.
  - The integration script never printed `RESULT PASS`, because of a bug in the script.
  - The rule against asking the operator did not cover the gate.
- The four fix branches reflect fix-introduced defects. Adversary pass 2 found a Critical that the first fix batch had created.
- Your timeline input checks out on the wait but not on the passes. The 7.2 h wait is confirmed. The "passes p1 to p10" are `sprint-review-repair-p1..p10.md` record repairs, not adversary passes. There were 2 adversary passes.
- Figures use my own window, 00:15Z to 13:40Z on 11-29, with 140 spawns. They are unreconciled with `roll.txt`. `roll.txt` labels s324 as "sprint-review 0.55 h, gate 8.36 h", but 75 min of the lead's review work sits under `implementation`.

## A. What the step is told to do

`core/skills/ai-dlc/steps/sprint-review.md` is 221 lines and 12,988 B, with one code block. Before 0.1194.0 it was 186 lines and 10,167 B, so that release grew it by 35 lines.

| Part | Lines | Purpose |
|---|---|---|
| Snapshot update | 15-19 | set `current_step_file` |
| No-pause rule, `OPERATOR_DECISION` filing | 21-25 | file non-scope decisions for deploy-validate |
| Pre-staging rule | 27-38 | sprint PR assembled incrementally; prose only |
| Step 0 | 40-65 | freshness check and integration re-run |
| Step 1 | 67-103 | one adversary pass per composed tree |
| Step 2 | 105-147 | party round, seat-join script |
| Step 3 | 149-194 | fix and re-validate, seam rules |
| Step 4 | 196-221 | handoff validator, gate arms, adjudicator, close |

About 85 lines are procedure a script can carry (15-25, 40-65, 69-74, 141-147, 196-221). About 90 are judgment (76-93, 117-132, 149-194). The rest is rule prose.

graph's two layers on this step:
- `extensions/steps-domain/sprint-review-domain.md` (75 lines) holds a PR-composition pre-staging check. I found 0 executed uses in the window. Controls in the same scan were positive: `sprint-review-seats` 6, `sprint-integration-check` 19.
- `overrides/steps__sprint-review__fix-and-re-validate.md` (101 lines) shadows core section 3 verbatim and adds a consumer binding.

## B. What each part cost

Scripts: `cost.py`, `seats.py`, `branches.py`, `tl.py`, `cls.py`.

Timeline (Z):

| Time | Event |
|---|---|
| 00:16-00:18 | Step 0 and integration re-run |
| 00:19-00:30 | adversary p1 (10.8 min, $5.4) |
| 00:23-00:40 | party dispatcher (17.2 min, $3.1), with the 100 seats between 00:24 and 00:40 |
| 00:33 | fix hands dispatched |
| 00:39-00:52 | operator-requested handoff |
| 03:41 | resume |
| 03:49 | first spawn |
| 04:01 | disposition written |
| 04:02-04:23 | p1 fix hands |
| 04:06-04:31 | reviews |
| 04:08-04:30 | QA |
| 04:36 | merges |
| 04:49-05:02 | adversary p2 (13.4 min, $5.3) |
| 05:03-05:13 | p2 fixes |
| 05:07-05:20 | p2 review (NEEDS_REWORK) |
| 05:27 | p2 merges |
| 05:28-05:34 | suites |
| 05:35 | gate arms |
| 05:44-05:54 | adjudicator |
| 05:49 | ask |
| 13:00 | answer |
| 13:01-13:23 | gate repair (dev-escalated, $8.5) |
| 13:26-13:32 | re-adjudication |
| 13:37 | close |

The handoff cost a dev's overlay work (stopped after 11 min), three fix-branch pushes (4.3 min), and 8 min before the first spawn after resume.

Step totals, at the 1 h and 5 m cache-write rates:

| | Spawns | Step total | Seats only |
|---|--:|--:|--:|
| s321 | 169 | $209.1 / $176.8 | $154.9 / $130.5 (130 seats) |
| s322 | 65 | $82.1 / $68.8 | $60.8 / $50.7 (45 seats) |
| s323 | 167 | $214.7 / $178.5 | $139.8 / $114.9 (130 seats) |
| s324 | 140 | $163.0 / $138.4 | $97.0 / $79.9 (100 seats) |

- s324 seat dollars by role at the 1 h rate: architect $38.7, tea $33.0, dev $10.8, pm $8.1, qa $6.3.
- Seat dollars per story: $6.2 (s321), $7.6 (s322), $7.8 (s323, including $22.5 of errored seats), $5.1 (s324).
- Compactions: 11 in s323, 1 in s324.
- Lead own, waiting on agents, long agent wait: 2.5, 2.2 and 1.0 h in s323; 2.1, 0.5 and 0.5 h in s324.
- Non-seat s324 spend at the 1 h rate:
  - adversary 2 spawns, $10.7
  - remediators 11 spawns, $13.5
  - fix devs and reviewers about $28
  - p2 shared review and QA, $3.2
  - gate adjudicators, $2.9
  - gate repair, $8.5
- The fix loop (04:02Z to 05:34Z) took 92 min and cost about $46.

## C and D. Outputs and readers

- Adversary reports: `s324/sprint-adversarial-p1.md` and `-p2.md`.
- Party seat files: `_bmad-output/party-mode/s324/sprint-review-*.md`. There are 100, and 66 carry findings.
- Collation: `sprint-review-party-findings.md`. Disposition: `sprint-review-party-disposition.md`.
- Fix, review and QA records, and `repair-p1..p10`.
- Readers: the lead's disposition, an analyst collator, the repair hands, and gate Check 1 for verdict files. Check 20 counts seats only and never reads findings.

## E. What was caught

Party findings, 116 in total, from `party.py` over `sprint-review-party-findings.md`:

| Role | Findings | Major |
|---|--:|--:|
| architect | 35 | 9 |
| tea | 36 | 6 |
| dev | 18 | 2 |
| pm | 17 | 3 (plus 1 medium) |
| qa | 10 | 0 (1 important, 2 medium) |

The 20 majors fall into 10 distinct clusters, and all 10 were fixed:
- native Leg-1 owner lost (4 majors)
- stale AC3 fence (4)
- AC15 reverted by the story 2-3 merge (3)
- legacy overlay swallowing the sprint's tests (3, plus adversary p1 F-2)
- close-predicate module not run in CI
- `deepMergeEdits` writing `[""]`
- deferred AC11 selector
- smoke SSM session leak
- missing pre-run gate
- stale S323-3.2 fixtures

Sole-source majors, all fixed: architect 4, tea 2, and none from dev, pm or qa. qa-8 F-1 (important) was a sole code fix. This is one sprint, so it is not a case for cutting the pm or qa seats.

Adversary passes:
- **p1:** 0 critical, 2 major, 1 minor.
- **p2:** 1 Critical, 1 Major and 4 minors. The Critical is that `fire_on_change` never fires on a first look. The p1 fix `b6b387f18` introduced it. F-3, F-4 and F-5 are also defects in or gaps left by p1 fix code.
- **Fix re-review:** the p2 review found the capital fix had turned a test red, and the editor branch came back NEEDS_REWORK at p1. The server review ran 0.9 min and approved the change that carried the Critical.
- **Cost per distinct fixed major:** about $10.0 at the 1 h rate, against $14.16 in s323.

## F. Verdict per part

| Part | Verdict |
|---|---|
| Step 0 | KEEP, after the script fix |
| Adversary p1 | KEEP |
| Adversary p2 | KEEP whenever a fix batch added code |
| Party round | KEEP all five roles; the dispatch is already shrunk |
| Seat join script | KEEP |
| Fix re-review | KEEP, and make review depth uniform |
| Gate Check 1 | SCRIPT it as an arm |
| Gate waivers | MOVE to `OPERATOR_DECISION` |
| Pre-staging rule (lines 27-38) and graph's pre-staging extension | MOVE or CUT (0 uses) |
| graph's section-3 override | MERGE into core |

## G. Smallest version that keeps every earned catch

1. Run a fixed Step 0 script.
2. Run adversary p1 in parallel with the party round.
3. Disposition the findings.
4. Dispatch parallel fix hands, each with an escalated review.
5. Run QA on the approved tip.
6. Run adversary p2 only if a fix added code.
7. Run pre-dispatch script arms for Checks 1, 16 and 21.
8. Go to the gate. File waivers, don't ask for them.

Add per-merge mechanical checks during implementation: overlay list against new test files, merge-reverted story edits, and registry module actually executed.

## I. Decided changes: built, installed, measured effect

| Change | Built (file:line, version) | Installed | Effect on s324 against s323 |
|---|---|---|---|
| Panel kept, one adversary pass per composed tree, fix re-review | `sprint-review.md:76-103`, 0.1194.0 | yes | 2 passes (s323: 3). Pass 2 earned its place. "Pass 2 is a script" is refuted, since a script cannot find `fire_on_change`. |
| Integration script at implementation close and Step 0 | `core/scripts/sprint-integration-check.sh`; `implementation.md:745`; `sprint-review.md:63-65`, 0.1194.0 | yes | 19 invocations in the window, 0 `RESULT PASS` lines (bug below). Step 0 found 0 defects (13 of 13 ANCESTOR, 19 stories). |
| Retry errored seats | `sprint-review-seats.sh`; `sprint-review.md:141-147`, 0.1194.0 | yes | Ran once: examined 100, joined 100, redispatch 0. No seat errored, so the retry path was never exercised and the effect cannot be shown. s323: 34 seats and 2 dispatchers errored, $22.49, 19 min. |
| Verdict-grammar script | `check-sprint-review-verdicts.sh`; `gate-validation.md:231` | yes | 0 executed calls in lead session 666051 (`ver.py`; controls: seats script 2, integration check 17). `gates/sprint-review.arms` lists Check 1 as `judgment`, so nothing forces the call. Check 1 failed at adjudication. |
| Decisions to the deploy-validate list, except scope | `sprint-review.md:21-25` | yes | Worked for `S324-14-DEAD-BASE-GAS-KEYS` (filed at 00:36Z, no ask). Did not cover the gate: the Check 915 ask was non-scope. |
| Cut `sprint-review-next` | deleted in 0.1194.0; last live reference removed in 0.1229.0 | n/a | none measurable |
| Move the pre-staging rule | not built (lines 27-38 still present) | n/a | none |

**Integration script bug.** `core/scripts/sprint-integration-check.sh:28` sets `set -uo pipefail`. Lines 114-115 end a command group with `grep -E '^(not ok |FAIL|FAILED)' | head | cut | sed > "$sumfile" || exit 2`. A suite log with no FAIL line makes `grep` exit 1, and under pipefail the script exits 2 silently.
- The s324 lead reproduced it: `bug_exit=2` on a clean suite, and `ctl_exit=1` on a suite that printed FAIL.
- The lead filed it as `PC-S324-INTEGRATION-CHECK-SILENT-EXIT-2-ON-CLEAN-SUITE`.
- It cost about 22 min at implementation close.
- The file is unchanged since 0.1194.0.
- BL-1189's INTEGRATION fix belongs to another owner, so I propose no edit.

**Integration-class majors the script's four conditions cannot see.** Each was found days after it was created:
- The story 2-3 merge reverted story 5.9's edits (merged 11-25 22:54 EST, found 3.9 days later).
- The legacy overlay swallowed the sprint's tests (11-27 18:31 EST, 0.7 days).
- The native Leg-1 owner was lost at the story 1-2 merge (11-26 21:09 EST, 2.9 days).
- A registry-listed close-predicate module was never executed.

**Operator asks.** One ask in the window: the Check 915 waiver. It had four options and none was marked recommended. graph's extension records four earlier widenings of the same check (S308, S313, S316, S318), so this is the same decision class asked again. The answer was "Widen exemption pattern". There was also one operator-requested handoff mid-step.

**Fix branches.** Four branches, two rounds each:

| Branch | Dev minutes | Review spans | QA spans |
|---|---|---|---|
| overlay | 11 + 5.5 | 1.0 | 19.5 |
| editor | 3.3 + 12.4 + 2.6 | 1.0 + 0.7 | 5.6 |
| server | 13.4 + 1.2 | 0.9 | 0.8 |
| capital | 16.1 + 9.5 | 10.5 | 0.8 |

The p2 shared review ran 13.4 min and the p2 QA ran 3.0 min. All spans are spawn spans and include resume gaps.

## J. New opportunities (upper bounds, wall clock first)

1. **DEFECT:** run Check 1, 16 and 21 pre-checks as script arms before the adjudicator is dispatched. Upper bound: about 20 min of repair plus one adjudicator round (9.5 min, $2.1) per sprint.
2. **DEFECT:** a gate check that needs an operator waiver should not block. File `OPERATOR_DECISION`, run the mechanical repairs in parallel, and close with the check recorded. Upper bound: up to 7.18 h in s324. graph's Check 915 allow-list is consumer-owned, and inverting it to a deny-list would stop the repeated widening.
3. **DEFECT:** run an escalated review on every fix branch, and run adversary p2 in parallel with the p1 re-review. Upper bound: about 25 min. A Critical passed a 0.9 min review.
4. **NOTE:** the per-merge checks in G would have flagged 3 of the 4 integration-class clusters 0.7 to 3.9 days earlier. Their cost is unmeasured.
5. **NOTE:** the step was read 5 times across the two sessions, about 13 KB each. The graph override duplicates core section 3.
6. **NOTE:** the first three fix dispatches were refused for 13 s by the Deliverable-line guard.

Per the brief's challenge to the status quo, four fix branches in one review mean the defects were created late, not found late. The fix batch added a Critical, an incomplete native-Leg-1 guard and a toast overlap. A per-story or per-merge check would not catch those, but an escalated fix review might.

## Not measured, and whether it was available

- The s321 and s322 sole-source tables, errored-seat counts and fix-branch counts come from the previous report and were not re-derived. This was available but not done.
- I did not read the story-gate transcripts, so I cannot say whether a per-story gate would have caught the fix-batch defects. Available.
- The lead's dollar share was not computed. The lead ran local models, so its API cost is $0.
- I could not establish why the operator took 7 h to answer. It was overnight (00:49 to 08:00 EST).
- `roll.txt` step labels differ from my window and are unreconciled.
- Counts of core line numbers were taken with inline greps by hand, not from a saved script.

## Scripts and outputs

All are in the scratch directory:
- `cost.py` writes `cost.out`.
- `seats.py`, `branches.py`, `tl.py`, `cls.py`, `party.py` and `party2.py` print to stdout.
- `lead.py` produced `lead_c0.txt` and `lead_66.txt`; `res.py` and `ask.py` read results and the Check 915 ask.
- `ver.py` counts verdict-script calls.
- `integ.py` and `integ1.txt` cover the integration-check runs.
- `err.py` scans for seat errors.
- `rel.sh` and `rel2.sh` look up release versions.
