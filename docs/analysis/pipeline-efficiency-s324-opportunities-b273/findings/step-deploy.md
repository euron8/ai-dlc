<!-- message to team-lead 2026-11-29T22:36:00.654Z -->

step-deploy PART 2 of 4 (C produced, D readers, E caught, F verdicts). Scratch dir: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-deploy.5Zfyut

C. WHAT s324 PRODUCED (graph branch ai-dlc/carry-over/base-capital-path, dir _bmad-output/implementation-artifacts/s324/)
- sprint-pr-merge.txt (commit 82c2c8111, 14:07Z); deploy-range.txt (force-added, commit 568503ab9); smoke-record.txt; production-validation-checkpoint.md (e28efeeab, 55 lines, 6.4 KB, 8 decisions); ten docs(s324) decision-record commits (e28efeeab to 7e25809cb); seat records rb-idle-read.md, rb-deploy-ops.md, ops-3b-exec-health.md, deferred-ac-discharge.md (lead-reported 1,010 lines), deferred-ac-discharge-2.md (800 lines), base-put-fired.md, base-put-gaskeys-removed.md; 14 playwright trace.zip; two Tier-1/escalation entries (embedded-sweep persist defect; S5 ASG v51) and later [S324-RETRO-OPEN-CARRY-CONFLICT].
- 11 git commit calls and 3 git push calls in the window (derived: win.py over e666.calls.tsv).

D. WHO READS IT (grep core/ and graph@7e25809cb; control token smoke_run_evidence found in 3 graph files, so the greps can fire)
- sprint-pr-merge.txt: core/scripts/retro-open.sh:42 and steps/retro.md:45 (mechanical reader; see DEFECT 3).
- smoke-record.txt: core/scripts/deploy-validate-run.sh (pvc skeleton) and deploy-validate.md; the lead then hand-corrected it (DEFECT 2).
- deploy-range.txt: 0 readers of the FILE in core/ or graph .claude/ + scripts/ (control: token DEPLOY_RANGE has 11 hits in graph's Check 26 text and deploy-validate-domain.md; they read the variable that record-merge prints, not the file). The lead spent a commit force-adding a gitignored file (14:28:31). NOTE.
- deferred-ac-discharge*.md, base-put-*.md, ops-3b-exec-health.md, PVC: no engine reader (0 hits in core). The lead read the seat files once each (rb-idle-read.md 1 Read, rb-deploy-ops.md 1 Read; discharge verdicts were read through the seats' report text), the operator read the PVC; retro 4a consumes dispositions through the escalation entries. sprint-status.sh close (exit 3 while deferred_acs ids remain) is the one mechanical reader of the 4b outcome.
- A deploy-validate gate-log section: none in s324 (gate-log at 7e25809cb has no 'deploy-validate' section for sprint 324; only one lead append, the 14:04 record-only note) and roll.txt has no gate[deploy-validate] row for s324 (s322 0.2 h and s323 0.2 h do). Control: s323 has the row. Step text (deploy-validate.md:199-203, :426-428) says an entry without smoke_run_evidence / function_verification_evidence fails the gate; the fields live in smoke-record.txt and the PVC instead. Whether any retro check noticed: not measured.

E. WHAT IT CAUGHT in s324 (earlier study: docs/analysis/step-value-sprint-review-deploy-validate-s321.md; s321 catches were fix-forward PRs on capital paths)
- CAUGHT, 4b seat 1: the cdk deploy of three authorized stacks traversed dependencies and bumped the ASG LaunchTemplate v50->v51 with an unreviewed AMI (AC17/S5). cdk diff said "no differences". Operator accepted (no shipped artifact changed; knowledge only). Gates 1-3 and smoke could not see it. Consequence if unseen: next host launch boots the unreviewed AMI. Cost $13.68 for the seat.
- CAUGHT, 3b + 4b: an embedded-sweep tx-hash persist defect on stale pending rows (dup-key); filed as carry-over; operator authorized a production DB clear (D6). Real, pre-existing.
- CAUGHT, 4b: roll-gate ordering deviation (AC21, 1.3 AC11, 5.1 AC11) -> recorded deviation, no harm (D3).
- CAUGHT, 3b: Matic function NOT_EVALUATED (0 attempts, 61 no-op cycles) was not passed; Base passed on an organic REBALANCE SUCCESS 14:53:41Z (104 txs). The quiet-window rule did its job.
- NO catch in s324 (and none s321-s324): 2b freshness (PASS x5: aggregator, ui, rebalancer x2, lambda timestamp fallback), step 1 pre-staging audit, 4 visual (14/14 specs), smoke (3 transient failures twice: same TestUnifiedAnalysis trio; s323 had a "gated-pair trio").
- Also fired: DEFECT 3 (retro-open) and the pre-push tier-1 EMBEDDED_DATE, which were found by the push hook, not by this step's own checks.

F. VERDICT PER PART (hours/dollars are s324 upper bounds; wall = elapsed minutes in that part)
1 precheck+1b: KEEP, already scripted (1.3 min).
Approval wait (graph seam): KEEP the approval; MOVE the ask earlier and stage PR+push during the wait (J8): up to 8 min.
2 pre-merge push x3: SHRINK: 4.8 min of hook wall for 3 pushes, 2 red; fail-fast + early push (J8): ~2.5 min.
2 deploy (agg, ui, cdk diff sequential 9.2 min): SHRINK, parallelize (consumer): ~5 min.
2a destructive op: MOVE to read-on-need (2.6 KB; self-skipped, no 2a use s321-s324 seen in s324; earlier sprints not re-checked).
2b freshness: SCRIPT already; KEEP the script, CUT prose to 3 lines (2.8 KB), graph 902d duplicates it. 0 catches in 4 sprints.
3 smoke: KEEP smoke; FIX the recorder for in-run retry (DEFECT 2); SHRINK 11.3 KB prose to the four judgments. Two full runs = 13 min bg wall.
3b: KEEP post-activation read; seat 13.6 min $3.15 can run beside 4/4b (J1).
4 visual: MERGED already; the playwright seat (10.7 min, $0.62) should start with 3b/4b, and fix the Chromium-version install hang (about 5 min).
4b: KEEP (the S5 catch); SCRIPT the worklist partition (seat 1 got 5 of 18 stories; seat 2 started 21 min later): up to 25-45 min wall, $0 extra. $20.04 is 57% of the step's subagent dollars.
5 PVC: SCRIPT done for the skeleton; the lead's two blocks need a shape check (4 of 8 decisions needed an explain round; none carried a Recommended option though :583-587 requires it): upper bound 48 min of operator wait (D5 12.4 + D8 35.8), not additive with J3.
6 wait: KEEP the human gate, make retro run beside it (J2): up to ~1.4 h.
7 routing: SCRIPT exists (route retro), not used in s324 (hand snapshot-update 18:38:41); 1 min.
Ops seats (10): rebalancer idle-read seat duplicated the deploy script's own Rule (d) check once tunnels opened: MERGE: 5.4 min, $0.93.
Advisor consults: 6, 136 s (s323 37, 904 s); no mechanism changed (SKILL.md:405 window still counts assistant messages); not attributable.

<!-- message to team-lead 2026-11-29T22:36:29.289Z -->

step-deploy PART 3 of 4 (G smallest version, H not measured, I every decided change).

G. SMALLEST VERSION THAT KEEPS EVERY EARNED CATCH
Earned catches (s321-s324): post-activation production reads (s323 mTLS verify-mode, s324 Base organic event), 4b predicate reads at the deployed sha (s324 S5 LaunchTemplate/AMI, s323), smoke (s321 nav tests), operator decisions on capital-path fixes (s321). Everything else has no catch on record. Redesign beyond a tweak:
1. Sprint-review close hands deploy-validate a READY packet: PR open, branch already pushed (hook green), 4b worklist partitioned by story, planned live mutations listed with their authorization text (J1, J3, J8).
2. deploy-validate-run.sh gains `enter` printing the consumer extension's required-step checklist (DEFECT 1), `worklist` (4b partition), `decisions` (refuses an item with no Recommended option or no plain-language clause), and the smoke recorder takes the harness's in-run retry line.
3. Dispatch 3b, 4 and the 4b partitions in ONE block right after the smoke record; join with one beat.
4. PVC goes out at the first moment it is complete; retro Steps 1-3 start beside it with decisions marked pending; retro 4a waits for the last decision (J2).
5. The step file keeps the four judgments; 2a, 2b, the escalation-release rule, the smoke prose and locked-requirement coverage rules (rendered by `coverage`) move to read-on-need files (about 28 KB of 51.7 KB).
Critical path then: approval -> merge -> deploy (about 25 min) -> smoke (7) -> parallel reads (about 25-38) -> PVC -> decisions (operator-bound) -> retro 4a.

H. NOT MEASURED, AND WHETHER AVAILABLE
- Why the s324 lead never opened deploy-validate-domain.md (32,140 B): the lead's own text says "referenced"; available (read the sub-agent-free transcript around 13:38:01) and not done beyond the token count. Whether the missing 902e/903b/905c obligations were noticed by a later check (Check 926, retro gate): available in the retro gate-adjudication files, not done.
- The cause of the retro-open exit 3 (empty pick): available by re-running retro-open in a scratch clone of graph at 7e25809cb (no consumer writes allowed from this run), not done. The lead's stated cause (squash carries it) is contradicted: `git cat-file -e 53f4d670b:<path>` fails, and the replay created commit 13155f9f7 touching the file.
- Lead dollars: lead was local (deepseek41 309 calls in the window), $0 API; token-equivalent not derived per step.
- s321/s322 per-ask text and defaults: only s324 asks were read in full here; the s321-s323 default-taken record is the previous report's (16 of 16), not re-derived.
- 4b ops seat output quality vs a cheaper model: not available as a counterfactual.
- Whether the three s324 compactions cost more than the extractor's 1.8 min recovery: partly (gaps 14:02, 15:44, 17:23 were 25, 10, and 50 min on the clock but overlap pushes, seats and the operator wait).
- Operator-wait instrument: roll.txt books waits on background Bash completions as operator wait (225 min for s324; my split: human 131 + background commands 95 = 226). Same booking in s321-s323 not re-checked.

I. EVERY CHANGE THE PREVIOUS REPORT DECIDED (section 9b row "Deploy-validate", section 8 row 10 = BL-1189, BL-972, BL-1167)
Installed engine when s324's deploy-validate ran: graph .claude/.ai-dlc-version = 0.1281.0 at 7e25809cb (derived: git show). graph's installed deploy-validate.md is byte-identical to core's except the two {deploy_command}/{smoke_test_command} placeholders (diff), and deploy-validate-run.sh is 15,319 B in both. All items below were installed (0.1195.0 from the sprint's first commit; 0.1281.0 at this step). Source for versions: git log in /Users/n8/git/ai-dlc-wt-273-efficiency.

Row | built? (core file:line, release) | s324 vs s323 effect
1. Scripted spine | YES, core/scripts/deploy-validate-run.sh (325 lines; subcommands enter, record-merge, route, precheck, freshness, smoke, quiet, literals, cluster, escalations, coverage, pvc), release 0.1194.0 (809921d2b, BL-1189 items 7). Used in s324: precheck 1, record-merge 1, freshness 3 (5 units), smoke 1, pvc 2; NOT used: enter, route, literals, quiet. | record-merge 1 attempt (s323: 3 in 70 s). Lead active 50.4 min / 309 calls vs 211.0 / 1,116 (extractor; 259 calls by paired count). Merge-class calls 46 vs 298. Offsetting: smoke recorder false RED x2 (DEFECT 2) and retro-open exit 3 after the record commit (DEFECT 3).
2. Step file shrinks to four judgments (about 15 KB), 2a/2b/escalation rule read-on-need | NO. File is 799 lines, 51,690 B (s323: 770 lines, 46,451 B): +29 lines, +5.2 KB. Graph extensions: domain 32,140 B (517 lines) unchanged, fix-forward 7,824 B (new), push 5,885 B (s323 14,750 B), manual-operator 1,109 B: 98.6 KB vs 93 KB. | 24 Reads of the file in s324 (about 310 KB, about 80 K tokens at 3.9 B/token), 3 compactions (s323: 17 chunked Reads, 9).
3. Visual confirm merged into browser smoke | YES, deploy-validate.md:432, 0.1194.0. | 0 visual asks (s323: 1 ask, 15.1 min operator). Replaced by a dev seat running playwright --trace on: 10.7 min, $0.62, 14/14; about 5 min of that was a hung Chromium install (1255 vs pinned 1217). Wall about even; no longer an operator wait.
4. Quiet-window PASS needs a controlled event | YES, deploy-validate.md:392-395 and `quiet` subcommand, 0.1194.0. | Fired as designed: Matic 0 attempts/61 cycles = NOT_EVALUATED; Base PASS on organic event. `quiet` itself not invoked. Cost 0; no operator touch.
5. Fix branches pushed from clean worktree; approval not re-asked | YES, deploy-validate.md:629-635, 0.1194.0 (BL-972 fix-forward ask dropped). | UNTESTED: 0 fix-forward PRs (first-parent trunk walk 53f4d670b..f81ff305d shows only the retro merge). s323: 1 loop (#1338, 3 spawns $8.1).
6. Sprint-PR merge approval stays (graph's seam) | n/a, graph Rule (b). | 16.9 min wait (13:39:17 -> 13:56:09). Took the plain "deploy approved".
7. BL-972 proceed-on-recommendation | YES, 0.1171.0 (17e4714d4), SKILL.md Rule 11(a); fix-forward half 0.1194.0. | PVC: 0 of 8 decisions carried a Recommended option; the operator asked "what do you recommend" for D8 (35.8 min wait, then answered in 7 s with the lead's pick). 4 of 8 needed an explain round (D1, D5, D7, D8). s323 had "plain language" paragraph missing from graph's copy (DEFECT 2 then); it is installed now (:600-607) and did not prevent it.
8. BL-1167 concurrent consumer pre-push | YES, 0.1170.0 (6b00db863) plus 0.1247.0/0.1253.0/0.1263.0/0.1271.0 refinements, installed. | git push (real) s324: 3, durations 109, 69, 112 s (bgpush.py: tool-use to task notice); s323: 15 real, 5 timed 76-178 s; s322: 5 real, 3 timed 96-294 s. In the s324 hook output the sum of step elapsed is 126 s against 112 s wall and one 86 s fixture step dominates: concurrency cannot go below 86 s. No measurable change in the lead's per-push wall; 2 of 3 s324 pushes were red (tier-1 EMBEDDED_DATE at gate-validation-domain.md:115, found 20 s in, reported after 69-109 s).
9. Visual / 4b literal check, route | `literals` exists (deploy-validate.md:513); 0 uses in s324 (the 4b seats checked by hand); `route` 0 uses.
10. Advisor window by time | NO (SKILL.md:405 counts assistant messages). | consults 6 / 136 s vs 37 / 904 s: not attributable to a change.

Class split on one derivation (gapcls.py: wall of each gap classed by the NEXT record; step window as the lead's records, excludes the mislabeled s324 update session):
sprint | elapsed | human replies | background commands + seat joins | agent notices | lead working/compaction | lead active min / calls | AUQ asks | subagents n/$(1h)/agent-min
s321 | 28.0 h | 1,131 min (AUQ 1,062 + prose 69) | 285 | 48 | rest | 437 / 977 | 18 | 44/97.6/460
s322 | 3.5 h | 59 | 26 | 0 | 125 | 91 / 541 | 0 | 3/5.2/15
s323 | 4.8 h | 68 (AUQ 31 + prose 37) | 59 | 11 | 154 | 211 / 1,116 | 7 | 13/19.9/77
s324 | 5.0 h | 131 | 95 | 26 | 56 | 50 / 309 | 1 (68 s) | 10/35.4/119 ($31.0 at the 5-minute rate; s323 $16.2)
(s321 one duplicate spawn row, 949aab, removed; s324 and s323 dollars re-derived from steps.csv token columns: opus cache-write all 5-minute tier.)

<!-- message to team-lead 2026-11-29T22:36:58.365Z -->

step-deploy PART 4 of 4 (J new opportunities, ranked by wall clock first; scripts). All savings are UPPER BOUNDS on one s324-like sprint; overlaps named.

J1 (wall 25-45 min, $0): dispatch 3b, 4 and 4b in one block and partition 4b by story. s324 ran them serially: 3b seat 14:46:55 -> 15:00, 4 seat 15:02 -> 15:13, 4b seat 1 15:13 -> 15:45, 4b seat 2 15:34 -> 15:50 (63 min for 3 read-only jobs). 4b seat 1 got 5 of 18 stories (324-5..9); the lead found the other 13 only at 15:34 by re-running check-stories (its own text: "owes ~30 ACs across 18 stories"). The worklist is in sprint-status.yaml before deploy. Scripted `worklist` splits it at dispatch. Critical path becomes the longest seat (4b, 16-32 min) instead of the sum. Overlaps J2 only at the PVC edge. Evidence: tt.txt 14:46-15:51, spawns.jsonl.
J2 (wall up to 1.4 h in the dependent step): retro starts beside the decision loop. The human-decision window was 15:52 -> 18:38 (2.8 h; PVC complete at 15:51:58, the lead's own work after it was 4 seats and one smoke re-run). Retro s324 active time was 1.45 h (steps.csv, retro row); retro Steps 1-3 (context loading, party, document) need only the facts the PVC already holds; 4a close-out waits for the last disposition. Needs: retro marks open decisions "pending" and re-reads dispositions at 4a. Evidence: gapcls.py, steps.csv. This is the answer to "which part waits for a human to look at production": the human looks twice (sprint-PR approval 16.9 min; final sweep->HODL check 6.6 min), the other 108 min of reply gaps are decisions about records, not looks.
J3 (up to 25 min of operator gaps, 4 round trips): name planned live mutations at planning. D2 (fire staged Base PUT), D5 (two production POSTs), D6 (stale-row DB clear), D7 (second Base PUT) were all staged by sprint stories (1.3, 5-7, escalation S324-EMBEDDED-SWEEP...). Each needed an operator reply and a re-pause/resume cycle (Rule 22 re-read, snapshot trim: 8 resumes). Operator gaps for them: D5 12.4 + 7.1, D6 1.2, D7 4.3 = 25 min. Authorization text per named action satisfies 2a's "recorded per action" (deploy-validate.md:107-112) if written at planning; the consumer holds Rule 916. Overlaps J4 (D5, D8).
J4 (up to 48 min of operator wait): `deploy-validate-run.sh decisions` refuses an item with no (Recommended) option and no plain clause. D8 waited 35.8 min and ended in "what do you recommend", answered in 7 s; D5 12.4 min of "tell me more"; D1 and D7 also asked to be explained. The step text already requires the shape (:583-587, :714-737); nothing enforces it. Enforcer by arm, not by prose.
J5 (up to 8 min): during the 16.9 min approval wait the lead idles; the sprint PR push (3 pushes, 4.8 min hook wall, one defect found) could run then, so approval is followed by merge in 1 minute instead of 11 (phase 2 took 11.1 min). Graph's Rule (b) restricts the MERGE, not the push (derived from 13:39:01 text: "agent merges only after the human approves"). Also run the hook's tier-1 scan (20 s step) first: fail-fast saves 65-90 s per red push (s324: 2 red pushes).
J6 (DEFECT, 2-4 min and 2 false REDs): smoke recorder accepts only a second junit (deploy-validate-run.sh:15-19, :196-199). The harness retries in-run (the step text allows "in-run retry, same output", deploy-validate.md:228-229), so a transient trio is written persistent and exits RED (14:46:14 call: "RED smoke: 3 persistent failure(s) enter the fix loop"). The lead hand-corrected twice (14:46-14:46:45 and the rerun). Same trio class in s323 ("gated-pair trio"). Fix: parse the output file's `retry-pass:` lines or a harness retry junit.
J7 (DEFECT 3, 21 min and one operator ask, recurring): retro-open.sh:106-110 treats an empty cherry-pick as HARD_BLOCK conflict (RC=3 at 18:40; operator waited 18:40:35 -> 18:58:45; retro branch cut at 19:00). The commit is deploy-validate's own record commit (82c2c8111; record-merge force-adds a *.txt file since 0.1194.0). The lead reported "the squash already carries it", but `git cat-file -e 53f4d670b:<path>` fails and the replay committed it (13155f9f7): the cause is NOT established. Fix: skip an empty pick in the carry loop; every sprint with a record commit meets this path.
J8 (consumer side, 5-7 min): aggregator (3.3 min), ui (2.6), cdk diff (1.6) ran one after another (14:07:51-14:17:05, 9.2 min); they are independent builds. `cdk deploy` failed once on the missing TTY (14:20:21, 1.2 min lost): the authorized command should carry --require-approval never. Rebalancer: the idle-read seat (5.4 min, $0.93) was repeated by the deploy script's own Rule (d) check once tunnels opened (14:27:50 abort, 14:30:34 pass): fold into the tunnel seat.
J9 (DEFECT 1, risk not wall): graph's domain extension (32,140 B) was never opened in s323 or s324: Read(steps-domain) 0 in both; s322 15 reads, s321 4; run-exec-health 0 in s324 (s323 20, s322 26; control NONEXISTENT 0 in all four), 902e 0 (s323 3, s322 217). The extension calls Step 2e (deployed-ranges gate) "NON-SKIPPABLE" for any rebalancer/** deploy; s324 rolled both rebalancers. Some of the wall saved s322 -> s324 is gates not run, so the step-time comparison with s321/s322 is not like-for-like. Fix: `enter` prints the extension's required-step list (engine side), so a pointer cannot be skipped.
J10 (tokens, secondary): step file 51.7 KB re-read in 24 Reads (about 6 passes, 80 K tokens, 3 compactions). Move to read-on-need: 2a 2.6 KB, 2b 2.8 KB, smoke prose 11.3 KB (:194-371), locked-requirement coverage 6.9 KB (:646-713, rendered by `coverage`), 8 Minimum-mechanism paragraphs 4.7 KB: about 28 KB, about 40 K tokens a sprint of re-reads. Lead is local ($0), so the gain is context and compaction wall (extractor: step-reread 1.6 min + recovery 1.8 min in s324; s323 2.4 + 4.0).
J11 (dollars, secondary): ops seats are bound to opus (all 9 of 10 seats; spawns.jsonl model_bound). 4b alone $20.04 (33.9 + 15.8 Mtok, almost all cache read). A sonnet-bound read seat would cost about half at the same token counts (price table roll.py:23: opus 4/20/0.2 vs sonnet 2/10/0.2 per M), up to about $10 on 4b and $7 on the rest; quality (the S5 find) is not measured, so NOTE only.
NOTE: the extractor labels two s324 pieces "deploy-validate" that are not: segment 422c8903 (11-21 00:09-01:17Z, 1.13 h) is an /ai-dlc-update apply session (first user record "/ai-dlc-update apply"), and five sub-agent segments on 11-24. roll.txt 6.2 h and its 1.2 h active read high by that; the step is 5.0 h. Instrument fix: label by the step pointer at each record, not the last pointer seen.
NOTE: deploy-range.txt has no reader of the file; skip the force-add commit.

SCRIPTS (all in /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-deploy.5Zfyut): tx.py (compact transcript timeline), ev.py (paired tool calls with seconds, asks), win.py (window stats: calls, asks, pushes, advisor), bgpush.py (git push duration via task notices), gapcls.py (wall split by what the lead waited for), gaps.py (gaps over a threshold), phases.py (per-phase minutes and calls), q1.py/q2.py/q3.py (steps.csv, segs/spawns, class split from out.efQCR6), reads.py, ask.py (full AskUserQuestion text), atext.txt/tt.txt (the s324 timeline), g_*.md and core_dv.md (graph and core copies), bl1189.txt/bl972.txt/bl1167.txt (backlog entries).

<!-- reply 2026-11-29T22:37:19.337Z -->

**step-deploy, part 1 of 4: summary, A (what the step says) and B (what each part cost).** Parts 2 to 4 are already in your inbox by `SendMessage`: part 2 covers C–F, part 3 covers G–I, part 4 covers J, notes and scripts. No file was written under `docs/`. Scratch is `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-deploy.5Zfyut`.

## Summary

- **Elapsed time.** s324 deploy-validate ran 5.0 h (2026-11-29 13:38:01 to 18:38:46Z) on engine 0.1281.0. `roll.txt` shows 6.2 h (unreconciled) because it counts a 1.13 h `/ai-dlc-update` session (`422c8903`) as this step.
- **Where the 5.0 h went.** Waiting on the operator's replies was 131 min (43%). Waiting on commands and ops seats the lead had started was 95 min. Waiting on seat reports was 26 min. The lead worked for 56 min. `roll.txt`'s "operator wait" of 225 min is the first two rows added together.
- **Lead work is far down.** 50 min and 309 calls, against 211 min and 1,116 calls in s323. The scripted spine (`deploy-validate-run.sh`) was used, no fix-forward PR was needed, and live reads went to ops seats.
- **The operator wait is not smaller.** There was one `AskUserQuestion` (68 s), plus the sprint-PR approval (16.9 min). The checkpoint carried 8 decisions answered one at a time over 2.6 h. None carried a Recommended option, though the step text requires one. 4 of the 8 needed an explain round.
- **Cost.** 10 subagent spawns at $35.4 ($31.0 at the five-minute cache-write rate), against 13 at $19.9 in s323. The §4b deferred-AC discharge was two seats and $20.0, 57% of the total.
- **Version.** 0.1281.0 was installed throughout. The previous report's decided changes are mostly built (full list in part 3).
  - The scripted spine, visual-into-smoke, quiet-window and fix-forward clauses landed in 0.1194.0.
  - BL-1167's concurrent pre-push landed in 0.1170.0.
  - The step file did not shrink. It grew from 46.5 KB to 51.7 KB.
- **Four defects found** (details in parts 2 and 4):
  1. Graph's 32 KB domain extension was never read in s323 or s324, so its "non-skippable" gates did not run.
  2. The smoke recorder writes an in-run retry as a persistent failure; it was hand-corrected twice.
  3. `retro-open` exited 3 on the deploy-validate record commit. That cost 21 min and one operator ask, and the cause is not established.
  4. The checkpoint's decisions have no enforced shape.
- **Biggest wall-clock levers** (J, upper bounds):
  - Start retro beside the decision loop: up to 1.4 h.
  - Dispatch the §3b, §4 and §4b seats together and partition §4b by story: 25–45 min.
  - Enforce the decision shape: up to 48 min.

## A. What the step is told to do

`core/skills/ai-dlc/steps/deploy-validate.md` is 799 lines and 51,690 B, with 10 fences (5 code blocks). Graph's installed copy is 51,710 B and differs only in two placeholder lines (`diff`). Graph's extensions add about 47 KB: domain 32,140 B (517 lines), fix-forward 7,824 B, push 5,885 B, manual-operator 1,109 B. `deploy-validate-run.sh` is 325 lines and 15,319 B, identical in core and graph.

| Part | Lines | Bytes | What it does | Script or judgment |
|---|---|---|---|---|
| Resume table and entry | 15-32 | 2.6 K | sub_step map; step-entry write | scripted (`enter`) |
| 1 Pre-check, 1b pre-staging | 33-61 | 1.8 K | `check-stories --require-done`, prestaging audit | scripted (`precheck`) |
| 2 Deploy, merge record | 62-102 | 1.7 K | read deploy-protocol, run `{deploy_command}`, write merge record | `record-merge` scripted; the deploy is the consumer's |
| 2a Destructive one-time op | 103-147 | 2.6 K | operator fires; probe must match blast radius | judgment, self-skips |
| 2b Freshness | 148-193 | 2.8 K | digest equals built, rollout after merge | scripted (`freshness`) |
| 3 Smoke | 194-371 | 11.3 K | run, four-field record, one mutation per run, red-triage loop, prior-escalation release rule | record scripted (`smoke`); triage is judgment; prose is long |
| 3b Function verification | 372-429 | 3.2 K | production execution telemetry; zero activity is NOT_EVALUATED, never PASS | scripted (`quiet`); post-activation read is judgment |
| 4 Visual | 430-462 | 2.5 K | playwright with trace; USER-CONFIRMED only when no automated surface | mostly procedure |
| 4b Deferred-AC discharge | 463-522 | 3.9 K | run each predicate at the deployed sha; discharge or re-defer | `literals` scripted; predicates are judgment |
| 5 Checkpoint template | 523-597 | 3.4 K | rendered by `pvc` | scripted skeleton; two blocks written by the lead |
| 5 Cluster, coverage, decisions | 598-747 | 12.6 K | fix-forward cluster, locked-requirement coverage (646-713, 6.9 K), decisions shape (:583-587, :714-737) | `cluster` and `coverage` scripted; the rest is judgment |
| 6 Wait for human | 748-762 | 0.7 K | pause flag, stop | human |
| 7 Routing | 763-799 | 2.6 K | `route retro\|next` | scripted |

- The file holds 8 "Minimum mechanism" paragraphs (4.7 KB).
- About 28 KB is procedure a script carries or renders. About 18 KB is judgment: red-smoke triage, post-activation reads, 4b predicates, the two checkpoint blocks, the 2a probe.
- The s324 lead did 24 Reads of the step file (about 310 KB, about 6 passes after 3 compactions) and 0 Reads of the extensions (control in part 4).

## B. What each part cost in s324

Elapsed minutes come from the timeline. Calls are paired calls from `phases.py`; the extractor counts 309. The operator column is reply gaps only, derived by `gapcls.py`.

| Phase | Min | Lead calls | Spawns and $ (1 h rate) | Notes |
|---|---|---|---|---|
| 0 entry, precheck | 1.3 | 6 | none | check-stories 38/38 |
| 1 await sprint-PR approval | 16.9 | 0 | none | operator wait, graph's seam |
| 2 pre-merge, 3 pushes, merge, record | 11.1 | 39 | none | pushes 109, 69, 112 s; first two red on tier-1 EMBEDDED_DATE; 1 compaction |
| 3 deploy aggregator, ui, cdk | 16.3 | 40 | none | 68 s ask; first cdk deploy failed on TTY (1.2 min) |
| 4 rebalancer | 15.4 | 23 | 2 ops seats, $3.18 | idle-read seat repeated by the deploy script's own idle check |
| 5 smoke #1 and record | 7.8 | 7 | none | smoke ran 6.7 min in background |
| 6 §3b probe | 14.2 | 7 | 1 ops seat, $3.15 | Base PASS on an organic event |
| 7 §4 playwright | 12.1 | 11 | 1 dev seat, $0.62 | about 5 min of Chromium install hang |
| 8 §4b | 37.6 | 26 | 2 ops seats, $20.04 | seat 1 covered 5 of 18 stories |
| 9 checkpoint write | 1.4 | 4 | none | |
| 10 decisions loop | 157.5 | 89 | 4 ops seats, $8.44, plus a 6.5 min smoke re-run | about 114 min of operator reply gaps |
| 11 final validate and route | 9.3 | 6 | none | the operator ran sweep to HODL themselves |

- The 12 phase rows sum to 300.9 min and 258 calls.
- The inseparable parts are the decisions loop and the §4b seats. Seat time overlaps the operator's gaps, and a seat's join is a background Bash wait that the extractor books as operator wait.

[PART 1 of 4. Parts 2 to 4 are in your inbox. Ask if any needs resending.]

<!-- message to team-lead 2026-11-29T22:37:34.174Z -->

step-deploy summary. Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-deploy.5Zfyut (README.txt). Full A-J in my final reply.
s324 deploy-validate = 5.0 h (13:38:01-18:38:46Z, engine 0.1281.0 throughout); roll.txt 6.2 h counts a 1.13 h /ai-dlc-update session (422c8903) as this step. Split (gapcls.py): operator replies 131 min, lead-started background commands/seat joins 95 (roll books these as operator wait: 225 total), seat notices 26, lead 56. Lead active 50 min/309 calls vs s323 211/1,116. 1 AskUserQuestion (68 s) + approval 16.9 min + 8 PVC decisions one at a time (none with Recommended option; 4 needed explaining). 10 spawns $35.4 ($31.0 at 5m), 4b two seats $20.0.
Top findings: (1) DEFECT: graph's 32 KB domain extension never read in s323/s324 (Read 0; s322 15, s321 4; control tokens present) so 902e/903b gates not run on a rebalancer deploy; step-time comparison with s321/s322 not like-for-like. (2) DEFECT: smoke recorder (deploy-validate-run.sh:196-199) writes harness in-run retries as persistent/RED; hand-corrected twice. (3) DEFECT: retro-open.sh:106-110 exit 3 on deploy-validate's record commit, 21 min + operator ask; lead's stated cause (squash carries it) is false (cat-file fails); real cause unestablished. Levers: retro beside decision loop up to 1.4 h; dispatch 3b/4/4b together + partition 4b 25-45 min; enforce decision shape up to 48 min.
Contradicts earlier report: step file grew 46.5->51.7 KB (not shrunk); BL-1167 push wall unchanged (69-112 s; one 86 s fixture step dominates); s323 elapsed 4.8 h not 5.5 h.
No BLOCKER.

<!-- reply 2026-11-29T22:38:43.381Z -->

# step-deploy: complete findings for s324 deploy-validate (A to J)

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-deploy.5Zfyut`. `README.txt` there names every script. No BLOCKER was found.

## Summary

- **Elapsed time.** s324 deploy-validate ran 5.0 h, from 13:38:01 to 18:38:46Z on 2026-11-29. The engine was 0.1281.0 throughout. `roll.txt` shows 6.2 h (unreconciled) because it counts a 1.13 h `/ai-dlc-update` session (`422c8903`, 11-21) as this step.
- **Where the 5.0 h went.**

| What the lead waited for | Minutes | Share |
|---|---|---|
| Operator replies | 131 | 43% |
| Commands and ops seats the lead had started | 95 | |
| Seat reports | 26 | |
| Lead working | 56 | |

  - `roll.txt` books the background-command row as operator wait, which gives its 225 min.
- **Lead work.** 50 min and 309 calls, against s323's 211 min and 1,116 calls.
- **Operator touches.** There was one `AskUserQuestion` (68 s) and a sprint-PR approval (16.9 min). Eight checkpoint decisions were then answered one at a time. None carried a Recommended option, and 4 needed an explanation.
- **Cost.** 10 spawns at $35.4 ($31.0 at the five-minute cache-write rate), against s323's 13 at $19.9. The §4b deferred-AC discharge was two seats and $20.0, which is 57% of the step's subagent dollars.
- **Changes from the previous report.** Most of the decided changes are built (0.1194.0 and earlier), but the step file grew from 46.5 KB to 51.7 KB.
- **Biggest levers (J).**
  - Start retro beside the decision loop: up to 1.4 h.
  - Dispatch §3b, §4 and §4b together and split §4b by story: 25 to 45 min.
  - Enforce the decision shape: up to 48 min.
- **Defects.** Graph's domain extension was not read in s323 or s324, so its gates did not run. The smoke recorder writes in-run retries as failures. `retro-open` exited 3 on deploy-validate's record commit. The checkpoint's decisions are not held to their required shape.

## A. What the step is told to do

`core/skills/ai-dlc/steps/deploy-validate.md` has 799 lines and 51,690 B. It holds 10 fences (5 code blocks) and 8 "Minimum mechanism" paragraphs (4.7 KB). Graph's installed copy is 51,710 B and differs only in two placeholder lines (`diff` of `g_dv.md` against `core_dv.md`). Graph's extensions add about 47 KB:

| Extension | Lines | Bytes |
|---|---|---|
| domain | 517 | 32,140 |
| fix-forward (new since s323) | 132 | 7,824 |
| push | 104 | 5,885 |
| manual-operator-ac-domain | 24 | 1,109 |

`core/scripts/deploy-validate-run.sh` is 325 lines and 15,319 B, identical in core and graph.

| Part | Lines | Bytes | What it does | Script or judgment |
|---|---|---|---|---|
| Resume table and entry | 15-32 | 2.6 K | sub_step map; step-entry write | scripted (`enter`) |
| 1 Pre-check, 1b pre-staging | 33-61 | 1.8 K | `check-stories --require-done`, prestaging audit | scripted (`precheck`) |
| 2 Deploy, merge record | 62-102 | 1.7 K | read deploy-protocol, run `{deploy_command}`, write merge record | `record-merge` scripted; the deploy is the consumer's |
| 2a Destructive one-time op | 103-147 | 2.6 K | operator fires; probe must match blast radius | judgment, self-skips |
| 2b Freshness | 148-193 | 2.8 K | digest equals built, rollout after merge | scripted (`freshness`) |
| 3 Smoke | 194-371 | 11.3 K | run, four-field record, one mutation per run, red-triage loop, prior-escalation release rule | record scripted (`smoke`); triage is judgment; prose is long |
| 3b Function verification | 372-429 | 3.2 K | production telemetry; zero activity is NOT_EVALUATED, never PASS | `quiet` scripted; post-activation read is judgment |
| 4 Visual | 430-462 | 2.5 K | playwright with trace; USER-CONFIRMED only when no automated surface | mostly procedure |
| 4b Deferred-AC discharge | 463-522 | 3.9 K | run each predicate at the deployed sha; discharge or re-defer | `literals` scripted; predicates are judgment |
| 5 Checkpoint template | 523-597 | 3.4 K | rendered by `pvc` | skeleton scripted; two blocks by the lead |
| 5 Cluster, coverage, decisions | 598-747 | 12.6 K | fix-forward cluster, locked-requirement coverage (646-713, 6.9 K), decisions shape (:583-587, :714-737) | `cluster` and `coverage` scripted; the rest is judgment |
| 6 Wait for human | 748-762 | 0.7 K | pause flag, stop | human |
| 7 Routing | 763-799 | 2.6 K | `route retro\|next` | scripted |

- About 28 KB of the file is procedure a script carries or renders. About 18 KB is judgment: red-smoke triage, post-activation reads, 4b predicates, the two checkpoint blocks and the 2a probe.
- The s324 lead did 24 Reads of the step file. That is about 310 KB, or about 6 passes after 3 compactions (`reads.py`).
- It did 0 Reads of the extensions. In the s324 window the extension names occur only in pointer text. The tokens `deploy-validate-domain.md` (4 lines) and `deploy-validate-fix-forward` (15 lines) are pointer text, `deploy-validate-push` has 0 and `manual-operator-ac-domain` has 0 (grep over the raw transcript; control `NONEXISTENT-TOKEN-QQ9` = 0).

## B. What each part cost in s324

Calls are paired calls from `phases.py`; the extractor counts 309. The operator column is reply gaps only (`gapcls.py`).

| Phase | Min | Lead calls | Spawns and $ (1 h rate) | Notes |
|---|---|---|---|---|
| 0 entry, precheck | 1.3 | 6 | none | check-stories 38/38 |
| 1 await sprint-PR approval | 16.9 | 0 | none | operator wait, graph's seam |
| 2 pre-merge, 3 pushes, merge, record | 11.1 | 39 | none | pushes 109, 69, 112 s; the first two red on tier-1 EMBEDDED_DATE; 1 compaction |
| 3 deploy aggregator, ui, cdk | 16.3 | 40 | none | 68 s ask; first cdk deploy failed on TTY (1.2 min) |
| 4 rebalancer | 15.4 | 23 | 2 ops seats, $3.18 | the idle-read seat was repeated by the deploy script's own idle check |
| 5 smoke #1 and record | 7.8 | 7 | none | smoke ran 6.7 min in background |
| 6 §3b probe | 14.2 | 7 | 1 ops seat, $3.15 | Base PASS on an organic event |
| 7 §4 playwright | 12.1 | 11 | 1 dev seat, $0.62 | about 5 min Chromium install hang |
| 8 §4b | 37.6 | 26 | 2 ops seats, $20.04 | seat 1 covered 5 of 18 stories |
| 9 checkpoint write | 1.4 | 4 | none | |
| 10 decisions loop | 157.5 | 89 | 4 ops seats, $8.44, plus a 6.5 min smoke re-run | about 114 min of operator reply gaps |
| 11 final validate and route | 9.3 | 6 | none | the operator ran sweep to HODL themselves |

- The phase rows sum to 300.9 min and 258 calls.
- Parts that cannot be separated: the decisions loop and the §4b seats. Seat time overlaps the operator's gaps. A seat's join is a background Bash wait, which the extractor books as operator wait.

## C. What s324 produced

The paths are in graph, on branch `ai-dlc/carry-over/base-capital-path`, under `_bmad-output/implementation-artifacts/s324/`.

- **Records.**
  - `sprint-pr-merge.txt` (commit `82c2c8111`)
  - `deploy-range.txt` (force-added, `568503ab9`)
  - `smoke-record.txt`
  - `production-validation-checkpoint.md` (`e28efeeab`, 55 lines, 6.4 KB, 8 decisions)
- **Ten decision-record commits.** Ten `docs(s324)` commits, `e28efeeab` to `7e25809cb`.
- **Seat records.**
  - `rb-idle-read.md`
  - `rb-deploy-ops.md`
  - `ops-3b-exec-health.md`
  - `deferred-ac-discharge.md` (1,010 lines, as the lead reported)
  - `deferred-ac-discharge-2.md` (800 lines, as reported)
  - `base-put-fired.md`
  - `base-put-gaskeys-removed.md`
- **Evidence.** 14 playwright `trace.zip`, and escalation entries for the embedded-sweep persist defect, the ASG v51 change and the later retro-open conflict.
- **Calls.** The window holds 11 `git commit` calls and 3 `git push` calls (`win.py`).

## D. Who reads it

The grep covered core and graph at `7e25809cb`. Control: the token `smoke_run_evidence` is found in 3 graph files.

- **`sprint-pr-merge.txt`.** `core/scripts/retro-open.sh:42` and `steps/retro.md:45` read it (see DEFECT 3).
- **`smoke-record.txt`.** Read by the `pvc` skeleton in `deploy-validate-run.sh`. The lead then hand-corrected it (DEFECT 2).
- **`deploy-range.txt`.** Nothing reads the file; the lead spent a commit force-adding it (14:28:31). Graph's Check 26 and `deploy-validate-domain.md` read the `DEPLOY_RANGE` value that `record-merge` prints (11 hits for that token). NOTE.
- **Seat files, PVC and `base-put-*.md`.** No engine reader (0 hits in core). The lead read `rb-idle-read.md` and `rb-deploy-ops.md` once each. The operator reads the PVC. Retro 4a consumes dispositions through the escalation entries.
- **`sprint-status.sh close`.** This is the one mechanical reader of the 4b outcome (it exits 3 while `deferred_acs` ids remain).
- **Deploy-validate gate-log section.** There is none in s324.
  - The gate log at `7e25809cb` has no deploy-validate section for sprint 324. The only lead append is the 14:04 record-only note.
  - `roll.txt` has no `gate[deploy-validate]` row for s324. s322 and s323 have one (0.2 h each).
  - The step text (`deploy-validate.md:199-203` and `:426-428`) says an entry without `smoke_run_evidence` or `function_verification_evidence` fails the gate. The fields live in `smoke-record.txt` and the PVC instead.
  - Whether a retro check noticed: not measured.

## E. What it caught

- **CAUGHT, §4b seat 1.** The cdk deploy of three authorized stacks traversed dependencies and bumped the ASG LaunchTemplate from v50 to v51 with an unreviewed AMI (AC17/S5). `cdk diff` said "no differences".
  - The operator accepted it, so no shipped artifact changed.
  - Without the seat, the next host launch would have booted the unreviewed AMI. The seat cost $13.68.
- **CAUGHT, §3b and §4b.** A pre-existing embedded-sweep tx-hash persist defect on stale pending rows (duplicate key). It was filed as carry-over, and the operator authorized a production DB clear (D6).
- **CAUGHT, §4b.** A roll-gate ordering deviation (AC21, 1.3 AC11, 5.1 AC11) became a recorded deviation with no harm (D3).
- **CAUGHT, §3b.** Matic was NOT_EVALUATED (0 attempts, 61 no-op cycles) and not passed. Base passed on an organic REBALANCE SUCCESS at 14:53:41Z (104 txs).
- **No catch in s324** from:
  - 2b freshness (PASS ×5)
  - the step 1 pre-staging audit
  - §4 visual (14/14 specs)
  - smoke (the same `TestUnifiedAnalysis` trio failed first-run twice and cleared on retry; s323 had a "gated-pair trio").
- **Earlier sprints.** The s321 catches were fix-forward PRs on capital paths (`docs/analysis/step-value-sprint-review-deploy-validate-s321.md`). The s323 catch was the mTLS verify-mode defect.

## F. Verdict per part

Upper bounds, for one s324-like sprint.

| Part | Verdict | Bound | Engine change |
|---|---|---|---|
| 1 and 1b pre-checks | KEEP (already scripted) | 1.3 min | none |
| Approval wait | KEEP the approval; MOVE the ask earlier and stage the PR and push during the wait (J5) | 8 min | consumer rule |
| Pre-merge push ×3 | SHRINK: fail-fast hook and earlier push | 2.5 min | `core/git-hooks/pre-push` |
| Deploy aggregator, ui, cdk diff run one after another (9.2 min) | SHRINK: parallelize | 5 min | consumer script |
| 2a | MOVE to read-on-need (2.6 KB; self-skips) | tokens | `:103-147` |
| 2b | KEEP the script, CUT the prose to 3 lines (2.8 KB); 0 catches in 4 sprints | tokens | `:148-193` |
| 3 smoke | KEEP smoke; FIX the recorder (DEFECT 2); SHRINK the prose from 11.3 KB to the four judgments | 2–4 min and 2 false REDs | `deploy-validate-run.sh:196-199` |
| 3b | KEEP the post-activation read; run the seat beside 4 and 4b | in J1 | none |
| 4 visual | merged already; start the seat with 3b/4b; fix the Chromium-version hang | about 5 min | none |
| 4b | KEEP (the S5 catch); SCRIPT the worklist split | 25–45 min, $0 extra | new `worklist` |
| 5 PVC | skeleton scripted; enforce the decisions shape (:583-587) | 48 min of operator wait | new `decisions` |
| 6 wait | KEEP the human gate; run retro beside it | up to 1.4 h | `retro.md` |
| 7 routing | SCRIPT exists, was not used | 1 min | none |
| Rebalancer idle seat | MERGE into the tunnel seat | 5.4 min, $0.93 | consumer runbook |
| Advisor | no change | not attributable | none |

## G. Smallest version that keeps every earned catch

The earned catches across s321 to s324 are the post-activation production reads, the 4b predicate reads at the deployed sha, smoke, and the operator's decisions on capital-path fixes. Nothing else has a catch on record.

1. Sprint review hands over a READY packet: PR open, branch pushed with the hook green, the 4b worklist partitioned by story, and planned live mutations listed with their authorization text.
2. `deploy-validate-run.sh` gains:
   - `enter`, which prints the extension's required-step checklist (DEFECT 1);
   - `worklist`, which splits 4b;
   - `decisions`, which refuses an item with no Recommended option or no plain clause;
   - smoke recording that accepts the harness's in-run retry line.
3. Dispatch 3b, 4 and the 4b partitions in one block right after the smoke record, with one join.
4. The checkpoint goes out as soon as it is complete. Retro Steps 1 to 3 start beside it with decisions marked pending. Retro 4a waits for the last disposition.
5. The step file keeps the four judgments, and about 28 KB moves to read-on-need files.

The critical path is then: approval, merge and deploy (about 25 min), smoke (7 min), parallel reads (25 to 38 min), the checkpoint, the operator's decisions, then retro 4a.

## H. Not measured, and whether it was available

- **Extension not opened.** Why the s324 lead never opened `deploy-validate-domain.md` is available from the transcript around 13:38. I only counted tokens. Whether a later check (Check 926, the retro gate) noticed the unexecuted 902e, 903b and 905c steps is in the retro gate-adjudication files and was not read.
- **Retro-open cause.** Available by re-running `retro-open` in a scratch clone of graph at `7e25809cb`; not done. The lead's stated cause is contradicted. `git cat-file -e 53f4d670b:<path>` fails, and the replay committed the file in `13155f9f7`.
- **Lead dollars.** The lead was local (deepseek41), so $0 API. Token-equivalent per step was not derived.
- **s321 to s323 asks.** Only s324's asks were read in full. The previous report's "default taken 16 of 16" was not re-derived. The s321 to s323 ask counts and waits come from the `AskUserQuestion` call durations (`win.py`).
- **Cheaper model for the 4b seats.** No counterfactual is available.
- **Compactions.** The extractor shows 1.8 min of recovery. The wall gaps around them (14:02, 15:44, 17:23) overlap pushes, seats and operator waits, so their true cost is not separable.
- **Operator-wait booking.** I did not re-check whether `roll.txt` books background-command waits as operator wait in s321 to s323. The s324 figures match: human 131 plus background 95 equals 226 min, against `roll.txt`'s 225.
- **s322 split.** The s322 "lead working" figure in the table below is a residual and rough.

## I. The changes the previous report decided

The installed engine when s324's deploy-validate ran was 0.1281.0 (`git show 7e25809cb:.claude/.ai-dlc-version`). 0.1195.0 was installed from the sprint's first commit. Versions come from `git log` in `/Users/n8/git/ai-dlc-wt-273-efficiency`.

| # | Change | Built? (core file:line, release) | s324 vs s323 |
|---|---|---|---|
| 1 | Scripted spine | YES. `core/scripts/deploy-validate-run.sh` (325 lines; subcommands `enter`, `record-merge`, `route`, `precheck`, `freshness`, `smoke`, `quiet`, `literals`, `cluster`, `escalations`, `coverage`, `pvc`). Release 0.1194.0 (`809921d2b`, BL-1189 item 7) | Used: `precheck` 1, `record-merge` 1, `freshness` 3 (5 units), `smoke` 1, `pvc` 2. Not used: `enter`, `route`, `literals`, `quiet`. `record-merge` took 1 attempt (s323: 3 in 70 s). Lead active 50 min and 309 calls against 211 min and 1,116. Merge-class calls 46 against 298. Offset by DEFECT 2 and DEFECT 3 |
| 2 | Step file shrinks to the four judgments (about 15 KB); 2a, 2b and the escalation rule read-on-need | NO. 799 lines and 51,690 B against s323's 770 and 46,451 B (+5.2 KB). Extensions total 98.6 KB against 93 KB | 24 Reads (about 80 K tokens at 3.9 B per token) and 3 compactions (s323: 17 chunked Reads, 9) |
| 3 | Visual confirm merged into browser smoke | YES. `deploy-validate.md:432`, 0.1194.0 | 0 visual asks (s323: 1 ask, 15.1 min). Replaced by a dev seat running playwright with trace: 10.7 min, $0.62, 14/14, about 5 min of it a hung Chromium install (1255 against the pinned 1217). Wall about even, no longer an operator wait |
| 4 | Quiet-window PASS needs a controlled event | YES. `:392-395` and the `quiet` subcommand, 0.1194.0 | Fired as designed: Matic NOT_EVALUATED, Base PASS on an organic event. `quiet` itself was not invoked. Cost 0 |
| 5 | Fix branches pushed from a clean worktree; approval not re-asked | YES. `:629-635`, 0.1194.0 | Untested: 0 fix-forward PRs (first-parent walk `53f4d670b..f81ff305d` shows only the retro merge, so the range is non-empty). s323 had 1 loop (#1338, 3 spawns, $8.1) |
| 6 | Sprint-PR merge approval stays (graph's seam) | n/a | 16.9 min wait (13:39:17 to 13:56:09); the operator replied "deploy approved" |
| 7 | BL-972 proceed-on-recommendation and fix-forward asks dropped | YES. 0.1171.0 (`17e4714d4`, Rule 11(a)); fix-forward half 0.1194.0 | 0 of 8 PVC decisions carried a Recommended option. D8 waited 35.8 min and ended in "what do you recommend", answered in 7 s. 4 of 8 needed an explain round (D1, D5, D7, D8). The plain-language paragraph (`:600-607`) is installed now and did not prevent it |
| 8 | BL-1167 concurrent consumer pre-push | YES. 0.1170.0 (`6b00db863`), refined in 0.1247.0, 0.1253.0, 0.1263.0 and 0.1271.0 | Real pushes: s324 3 (109, 69, 112 s); s323 15 real, 5 timed (76–178 s); s322 5 real, 3 timed (96–294 s) (`bgpush.py`). In the s324 hook output the step elapsed times sum to 126 s against 112 s wall, and one 86 s fixture step dominates, so concurrency cannot go below 86 s. No measurable change in the lead's per-push wall. 2 of 3 s324 pushes were red (tier-1 EMBEDDED_DATE at `gate-validation-domain.md:115`, found at 20 s, reported after 69–109 s) |
| 9 | 4b literal check and `route` | `literals` exists (`:513`) | 0 uses in s324 |
| 10 | Advisor window by time | NO. `SKILL.md:405` still counts assistant messages | 6 consults (136 s) against 37 (904 s); not attributable to a change |

Class split on one derivation (`gapcls.py`, with `win.py`, `q3.py` and `q2.py`; the step window uses the lead's records and excludes the mislabeled update session):

| | s321 | s322 | s323 | s324 |
|---|---|---|---|---|
| Elapsed | 28.0 h | 3.5 h | 4.8 h | 5.0 h |
| Human replies | 1,131 min (AUQ 1,062 + prose 69) | 59 | 68 (AUQ 31 + prose 37) | 131 |
| Background commands and seat joins | 285 | 26 | 59 | 95 |
| Agent notices | 48 | 0 | 11 | 26 |
| Lead active min / calls | 437 / 977 | 91 / 541 | 211 / 1,116 | 50 / 309 |
| `AskUserQuestion` asks | 18 | 0 | 7 | 1 (68 s) |
| Subagents n / $ at 1 h rate / agent-min | 44 / 97.6 / 460 | 3 / 5.2 / 15 | 13 / 19.9 / 77 | 10 / 35.4 / 119 |
| Compactions | 7 | 3 | 9 | 3 |
| Advisor consults (seconds) | 0 | 9 (205) | 37 (904) | 6 (136) |
| Fix-forward loops | 3 or more PRs | not derived | 1 | 0 |

- The s321 spawns table holds a duplicate row (`949aab`); it is removed from the figures above.
- Dollars at the five-minute cache-write rate: s324 $31.0, s323 $16.2. Both were re-derived from the `steps.csv` token columns; opus cache-write is all in the 5 m tier.
- s323's elapsed time is 4.8 h by this window, not the earlier report's 5.5 h.

**The s324 asks, one by one** (wait is the reply gap):

| # | Ask | Wait | Default taken? | Classification |
|---|---|---|---|---|
| 1 | Sprint-PR approval (prose) | 16.9 min | no options offered; "deploy approved" | needed, graph's seam, same answer every sprint |
| 2 | `AskUserQuestion`: fire all 3 cdk stacks (Rule 916, EFS ClientMount) | 68 s | took the first option, which was not marked Recommended | needed, seen only at `cdk diff` |
| 3 | D1, the ASG v51 change | 39.3 min to first reply, plus a "what's the change?" round | accepted | needed, unforeseeable; no recommendation marked |
| 4 | D2, fire the staged Base PUT | about 0.6 min | "you fire it" | foreseeable (staged by a story) |
| 5 | D3 deviation and D4 smoke re-run | 11.9 min | "record deviation, rerun smoke" | D4 was already required (one mutation per run) |
| 6 | D5, two production POSTs | 12.4 + 7.1 min, with a "tell me more" round | "run it" | needs a per-action authorization; no recommendation |
| 7 | D6, stale-row DB clear | 1.2 min | "authorize" | per-action authorization |
| 8 | D7, dead gas keys PUT | 4.3 min, after an "explain in plain language" | chose option b | no recommendation |
| 9 | D8, AC8 predicate semantics | 35.8 min | asked for a recommendation, then took (a) | not an operator decision |
| 10 | Final validation | 6.6 min | the operator ran sweep to HODL themselves, then validated | the real production look |

## J. New opportunities

Wall clock first, then tokens. All are upper bounds on one s324-like sprint, with overlaps named.

**Which parts wait for a human to look at production.** The human looked at production twice: the sprint-PR approval (16.9 min) and the final sweep to HODL check (6.6 min). The other 108 min of reply gaps are decisions about records.

1. **J1: dispatch §3b, §4 and §4b together and split §4b by story (25 to 45 min, $0).**
   - s324 ran the seats one after another. The §3b seat ran 14:46:55 to 15:00, the §4 seat 15:02 to 15:13, 4b seat 1 15:13 to 15:45 and 4b seat 2 15:34 to 15:50. That is 63 min for three read-only jobs.
   - Seat 1 got 5 of the 18 stories. The lead found the other 13 only at 15:34 by re-running `check-stories`. The worklist is in `sprint-status.yaml` before deploy, so a scripted `worklist` can split it at dispatch.
   - The critical path becomes the longest seat (16 to 32 min). The evidence is `tt.txt` and `spawns.jsonl`.
2. **J2: run retro beside the decision loop (up to 1.4 h).**
   - The decision window ran 15:52 to 18:38 (2.8 h). The checkpoint was complete at 15:51:58, and the lead's own work after it was 4 seats and one smoke re-run.
   - Retro's s324 active time was 1.45 h (`steps.csv`). Retro Steps 1 to 3 need only facts the checkpoint already holds. Retro 4a waits for the last disposition.
   - This needs retro to mark open decisions as pending and re-read them at 4a.
3. **J3: name planned live mutations at planning (up to 25 min, 4 round trips).**
   - D2, D5, D6 and D7 were all staged by sprint stories. Each needed an operator reply and a re-pause and resume cycle: 8 resumes, each with a Rule 22 re-read and snapshot trim.
   - Their reply gaps total 25 min (D5 12.4 + 7.1, D6 1.2, D7 4.3). A per-action authorization written at planning satisfies `deploy-validate.md:107-112` if the consumer's Rule 916 allows it. This overlaps J4.
4. **J4: enforce the decisions shape (up to 48 min of operator wait).**
   - A scripted `decisions` subcommand refuses an item with no Recommended option or no plain clause. D8 waited 35.8 min and D5 12.4 min on explain rounds.
   - The step text already requires the shape (`:583-587`, `:714-737`), but nothing enforces it.
5. **J5: stage the PR and push during the approval wait (up to 8 min).**
   - The lead idles for 16.9 min. The 3 pushes (4.8 min of hook wall, one defect found) could run then, so approval is followed by a merge in about 1 min instead of 11 (phase 2 took 11.1 min).
   - Graph's Rule (b) restricts the merge, not the push. Running the hook's 20 s tier-1 scan first would save 65 to 90 s per red push.
6. **DEFECT 2 (J6): smoke recorder false RED (2–4 min and 2 false REDs).**
   - The recorder takes only a second junit (`deploy-validate-run.sh:15-19`, `:196-199`). The harness retries in-run, and the step text allows "in-run retry, same output" (`deploy-validate.md:228-229`).
   - A transient trio is therefore written persistent and exits RED. The 14:46:14 call printed "RED smoke: 3 persistent failure(s) enter the fix loop". The lead hand-corrected it, and again on the re-run.
   - The fix is to parse the output file's `retry-pass:` lines or a harness retry junit.
7. **DEFECT 3 (J7): `retro-open` exit 3 (21 min and one operator ask, recurring).**
   - `retro-open.sh:106-110` treats an empty cherry-pick as a HARD_BLOCK conflict. It exited 3 at 18:40, the operator waited 18:40:35 to 18:58:45, and the retro branch was cut at 19:00.
   - The commit is deploy-validate's own record commit `82c2c8111` (`record-merge` force-adds a gitignored `.txt` file since 0.1194.0).
   - The lead said "the squash already carries it". That is false: `git cat-file -e 53f4d670b:<path>` fails and the replay committed the file as `13155f9f7`. The cause is not established.
   - Fix: skip an empty pick in the carry loop. Every sprint with a record commit meets this path.
8. **J8: consumer-side deploy time (5 to 7 min).**
   - The aggregator (3.3 min), ui (2.6) and `cdk diff` (1.6) ran one after another from 14:07:51 to 14:17:05 (9.2 min). They are independent builds.
   - `cdk deploy` failed once on the missing TTY (14:20:21, 1.2 min lost). The authorized command should carry `--require-approval never`.
   - The rebalancer idle-read seat (5.4 min, $0.93) was repeated by the deploy script's own Rule (d) check once tunnels opened (abort at 14:27:50, pass at 14:30:34). Fold it into the tunnel seat.
9. **DEFECT 1 (J9): the domain extension is never opened (a risk, not wall time).**
   - `Read(steps-domain)` was 0 in both s323 and s324, against 15 in s322 and 4 in s321.
   - `run-exec-health` appears 0 times in s324 (s323: 20, s322: 26, s321: 25). `902e` appears 0 times in s324 (s323: 3, s322: 217, s321: 162). The control token appears 0 times in all four, so these zeros come from a search that ran.
   - The extension calls Step 2e (deployed-ranges gate) "NON-SKIPPABLE" for any `rebalancer/**` deploy, and s324 rolled both rebalancers.
   - Some of the wall saved from s322 to s324 is gates not run, so the comparison with s321 and s322 is not like-for-like.
   - Fix: `enter` prints the extension's required-step list, so a pointer cannot be skipped.
10. **J10 (tokens): shrink the step file.**
    - 24 Reads of 51.7 KB is about 80 K tokens and 3 compactions. Move to read-on-need:
      - 2a (2.6 KB)
      - 2b (2.8 KB)
      - the smoke prose (11.3 KB, `:194-371`)
      - the locked-requirement coverage rules (6.9 KB, `:646-713`, rendered by `coverage`)
      - the 8 "Minimum mechanism" paragraphs (4.7 KB)
    - That is about 28 KB and about 40 K tokens of re-reads per sprint. The lead is local ($0), so the gain is context and compaction wall time (s324: step re-read 1.6 min plus recovery 1.8 min; s323: 2.4 plus 4.0).
11. **J11 (dollars): ops seat model.**
    - 9 of the 10 spawns were ops seats bound to opus (`spawns.jsonl` `model_bound`). §4b alone cost $20.04 (33.9 and 15.8 Mtok, almost all cache read).
    - A sonnet-bound seat would cost about half at the same token counts (prices in `roll.py:23`: opus 4/20/0.2 against sonnet 2/10/0.2 per M). That is up to about $10 on §4b and $7 on the rest. Seat quality (the S5 find) is not measured, so this is a NOTE only.
12. **NOTE: extractor mislabel.**
    - Segment `422c8903` (1.13 h) is an `/ai-dlc-update` apply session, and 5 sub-agent segments on 11-24 are also labeled deploy-validate. `roll.txt`'s 6.2 h and 1.2 h active read high by that.
    - The `roll.txt` $31 matches my 5 m figure. The fix is to label records by the step pointer in force at each record.

## Scripts and commands behind the figures

All are in the scratch directory above and named in `README.txt`.

| Script or file | What it did |
|---|---|
| `tx.py` | compact transcript timeline, giving `tt.txt` and `atext.txt` |
| `ev.py` | paired tool calls with seconds, giving the `e666`, `e323`, `e322`, `e321a` and `e321b` `.calls.tsv` and `.humans.txt` files |
| `win.py` | window stats: tool counts, ask waits, advisor, pushes, commits |
| `bgpush.py` | git push duration from tool use to task notice |
| `gapcls.py`, `gaps.py` | wall split by what the lead waited for; gaps over a threshold |
| `phases.py` | per-phase minutes and calls |
| `q1.py`, `q2.py`, `q3.py` | `steps.csv` rows; segs and spawns; lead class split |
| `reads.py`, `ask.py` | Reads of step files; full `AskUserQuestion` text |
| `g_*.md`, `core_dv.md`, `bl*.txt`, `pvc0.md`, `gl324.md` | copies of graph and core files, the three backlog entries, the first PVC and the gate log, kept for re-derivation |
