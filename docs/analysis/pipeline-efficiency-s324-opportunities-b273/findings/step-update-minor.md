<!-- message to team-lead 2026-11-29T22:32:24.644Z -->

STEP-UPDATE-MINOR PART 2 of 2 (part 1 = my final message: summary, per-pull table, BL-1190 before/after, trend). Scratch dir: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-update-minor.d (sess.py per-session extraction, bg.py script durations, table.py/final.py per-pull rows, delta.py regression, minor.py/minor2.py minor-step reads, tools.py, asks.py, humans.py, cnt.py; outputs *.txt/*.json beside them).

C. THE FLOOR OF A PULL NOW, AND ITS PARTS
Ask-free, no-compaction, single-version pulls P19-P23 (0.1253..0.1259): wall 36-43 min, lead active 23-34, calls 84-118, 0 asks. Parts of P22 (0.1258, session ce72591e, 36 min wall, minutes from its tool-call timeline, tl_ce72.txt): resolve + gate + dry-run and the lead reading pull.sh, setup-sites.md, the report 4.6; idle until the operator re-invoked /ai-dlc-update 4.6; apply plus model adjudication (lead reads detector-rows.md and 3 consumer extension files, hand-writes a layer-adjudication row and pull-decisions.tsv) 15.7, of which about 6 is waiting on apply; operator types "merge is approved when ready" 2.7; deliver (graph pre-push gate, 5.3 timed) plus cut-from, gh pr merge, verify about 8.
A heavier recent pull, P28 (0.1281, 121 min wall, 43 active): resolve/gate/dry-run 9.6 (dry-run 7.6); session idle 24.7 until re-invoked; apply 7.2; lead reads 6 extension files and pull.sh 8.3; merge + two apply retries 35.6 (bg apply 7.4 + 15.7); finish + push-drain + deliver 11.4 (deliver 10.0 timed); operator PR wait 11.6; "approved" + merge 10.5.
Share that is graph's gate and PR mechanics, not engine (bg.py, notification-timed, LOWER BOUND, 21 of 25 driver pulls timed): pull.sh deliver (consumer pre-push suite + commit + PR) 202 min, mean 9.6; self-update-push 80 min (8 timed, mean 10.0); stray git push 26; gh pr calls 8.5 = about 5.1 h of 41.5 h session wall (12%). Engine's own: apply.sh runs 286 min (19 timed, mean 15), dry-run 22, gate 20. Wall split overall (instrument bucket ai-dlc-update, steps.csv): active 18.5 h, agent wait 9.2 h, operator wait 8.8 h, elapsed 36.6 h, compactions 9, typed human turns 95 (s323: 10.1/5.8/5.9/21.8 h, 20, 70).
Re-run overhead inside a pull (cnt.py, 25 driver pulls): resolve 64, gate 50, apply 52, deliver 43, finish 42, dry-run 12 (in 12 pulls): each subcommand runs about 2x per pull; 48 /ai-dlc-update invocations in 28 pull sessions (humans.py), each reloading the 144,068 B SKILL.md. 15 of 25 driver pulls ran apply twice or more.

D. 45 PULLS IN NINE DAYS AS A COST
The delivered count is 36 reconcile PRs (28 pull sessions) plus 13 self-update PRs = 49 update PRs (git log first-parent, both refs). Totals, same derivation: lead active 19.3 h, session wall 41.5 h (span sum; median 79 min per pull), 5,164 executed lead calls, 11 compactions, 19 asks, 100 human turns (18 short "merge ..." messages, 6 "eta?"), 21 spawns $7.39, lead 5,308 model calls on local models = API $0, list-equivalent $258 (sonnet price table P) to $324 (opus), so about $265-331 in all (1h cache-write rate; billed rate not established).
Counterfactual (regression over the 25 driver pulls, version delta d = versions skipped, delta.py): active = 29.7 + 2.5 x d min (r 0.49, weak); calls = 149 + 9.6 x d. Delivered span 0.1174 -> 0.1281 = 107 versions in 28 pull sessions. One pull a day (10 days, d about 10.7): 10 x (29.7 + 27) = about 570 min vs 1,161 actual = UPPER BOUND 9.8 h lead active and about 2,600 of 5,164 calls (about half), about $130-165 equivalent. One pull per sprint (d 107) extrapolates to about 300 min, outside the observed range (max d 16): not a measurement; and a big pull concentrates conflict risk (the same retro override conflict was asked 4 times across P05/P06 and would be asked once). Observed: 7 multi-PR sessions cost 26.7 min per PR vs 32.6 for 18 single-PR sessions. Decision on when a pull runs stays the operator's; this is the price list only.
Per-version vs per-pull: the design is per PULL, not per version: theirs = origin head at resolve, so P07 swallowed 16 versions in 2 PRs and 43 min (SKILL.md grep for "per version/each version" = 0, control "self-update" = 52 hits). The per-version part is a slope (2.5 min/version, unproven). The real per-leg costs: (1) the self-update leg: 13 of 36 deliveries paid an extra PR + push + gate + skill reload; none after #1389 (0.1259->0.1260, 11-26) because apply --carried-machinery-slice rides it (P28 uses it); (2) each re-invoke reloads the skill and repeats resolve/gate (2.6 resolves per pull).

E. OPPORTUNITIES (wall first; every figure an UPPER BOUND, overlaps noted)
1. DEFECT. Merge-permission asks: 8 of the driver's 15 asks (P07 x2, P10, P14, P16, P23, P24, plus a landing-base ask P17) are "Merge PR #n?" although the operator typed "merge approved when ready" 18 times and the PR merge is the operator's by design. Ask wait for those: about 84 min (P07 15, P10 25, P16 27, P23 12, P14 3, P24 2). Remove the ask; the typed approval or the PR click is the gate. Only 7 asks were conflict-family (retro/dev override hunks P05 x2, P06 x2, P13; classify-conflict P14). Ask wait recorded by tool timestamps undercounts (3 asks show 0); instrument op wait is 8.8 h.
2. DEFECT. The model still hand-writes decisions: 50 pull-decisions.tsv appends and 91 Writes in 25 driver pulls; 126 Reads of engine update files and 139 Reads of consumer extension files (tools.py). That is the LC-E4 / layer-adjudication loop BL-1190 meant to script; pull.sh grew 515 -> 1,670 lines and SKILL.md 128,009 -> 144,068 B since 0.1191.0 (skillsize.sh). Let pull.sh record the extension verdict rows it can prove additive (the driver already classes them SCRIPT/MODEL).
3. Drop the dry-run in driver pulls: 12 of 25 pulls still run it (1.3-7.6 min each, 22 min timed) although 0.1191.0 removed the approval stop; apply re-renders anyway.
4. Apply retries: 15 of 25 pulls ran apply >= 2 times, apply.sh mean 15 min timed; diagnose what makes a first apply not finish (pull-writes-moved / dirty-snapshot refusals) before adding more.
5. NOTE. 52 advisor consults in 25 driver pulls (4 in the 3 earlier pulls): about 2 per pull, cost and minutes not measured (available: pair mcp__advisor__consult results).
6. NOTE. Compaction already solved: 0 in 17 of the last 19 pulls (P07+ 2 total) vs 2.0 per session before.
7. Token note: SKILL.md 144,068 B reloaded 48 times = 6.9 MB of skill text (about 1.7M tokens at an ASSUMED 4 B/token) in nine days; moving step 7 prose after the driver gate cuts it, magnitude unmeasured.

F. SUBJECT 2, MINOR STEPS (sizes now: bug-investigation 18,484 B/313 L (was 16,416), artifact-consolidation 11,013/188, discovery 16,259/296, codebase-inventory 3,444/69, deep-codebase-analysis 3,674/81, doc-reconciliation 2,860/65, doc-repair-backfill 3,033/59; total 58,767 B)
Detector minor.py: executed non-error Read/Bash/ctx/Grep calls naming steps/<step>.md over lead + subagent transcripts of s317-s324. Controls in the same run: implementation 415 hits in 22 sessions (s324); bug-investigation in s322 = 28 hits in 4 sessions (known run). s324 hits: discovery 7/4 sessions, bug-investigation 3/3, artifact-consolidation 1; I read every one (minor2.py): none is a run: update sessions diffing engine files, a requirements subagent reading discovery.md L194-273 (the s4a/s4b authoring text) and grepping headings in session 02774920, the retro subagent grepping artifact-consolidation.md for "size audit" at 666051b8. Output side (graph branch since 2026-11-20 04:17Z, 2,770 files; control s324/ dir 2,368): bug-analysis*.md 0, planning-artifacts/consolidation/ 0, discovery files 0. Verdict: none of the seven ran in s324 (cost 0, produced 0, readers 0); that is graph's route, not the distribution's (route.md sends graph to carry-over/sprint-execute). s320 doc-reconciliation 2 hits = greps, not a run (minor3.py).
Only reader that exists: requirements step text borrows discovery.md s4a/s4b by reading it; do not CUT or MOVE those sections without re-homing them.
Previous defect (bug-investigation fixed adversarial path): NOT FIXED. core/skills/ai-dlc/steps/bug-investigation.md:122 still reads "It writes findings to `_bmad-output/planning-artifacts/bug-analysis-adversarial.md`", no suffix or collision rule; later edits (0.1194.0, 0.1270.0, 0.1280.0) did not touch it. Graph tree still holds the one overwritten-path file bug-analysis-adversarial.md (+ .draft). Tier NOTE: the step ran once in 8 sprints. One-line fix: a per-run suffix (the story already forbids -adversarial-p<M> at L175 for the fix-story arm, so choose a distinct one).
Per step A-H: A parts as in the s323 report (unchanged but sizes above); B-E: s324 0/0/0/0; F: KEEP all (s322 bug-investigation 2c is a named catch: 6 findings, premise refuted; s318 consolidation: 332,286 -> 65,766 tokens whole-read pool), no saving from touching 12-ish KB of the four small ones; G: nothing to shrink on this evidence; H below.

NOT MEASURED, AND WHETHER AVAILABLE: per-call dollars of update sessions by stage (available, not done); advisor consult minutes/dollars (available); whether pre-push suite minutes inside deliver are the graph suite or retries (available: read deliver logs); ask wait for 3 asks with no tool_result timestamp (instrument op wait used instead); the 4 untimed pulls' deliver minutes (notifications absent; foreground runs); whether any pull actually interrupted sprint work in the operator's eyes (only the proxy: 18 of 28 pull sessions sit between two lead sessions of the same sprint step, 5 at step boundaries, 5 not determinable); minor steps in other consumers (not available); route.md trigger evidence for s324 (artifact-budget exit) not read (available).

<!-- reply 2026-11-29T22:33:01.323Z -->

Step reader `step-update-minor`, part 1 of 2. I sent part 2 to `team-lead` by `SendMessage`; it carries the floor of a pull, the cost of the pulls in total, the one-pull-a-day counterfactual, the opportunities, subject 2 and the not-measured list. Three figures in the part 2 text are wrong and are corrected under "Corrections to part 2" below.

## Summary

- In s324 graph ran 28 pull sessions, which delivered 36 reconcile PRs and 13 self-update PRs (49 update PRs). I count 36 deliveries, not about 45. The lead was active 19.3 h, session wall was 41.5 h, and the lead made 5,164 executed calls.
- BL-1190's driver is built. `core/skills/ai-dlc-update/reconcile/pull.sh` and the 0.1191.0 release (`3467249ed`) carry it: `SKILL.md` went from 262,006 B to 128,009 B and `pull.sh` was 515 lines.
- Graph first ran it in session `7f1f7380` (pull P04, 0.1191.0 and 0.1192.0, 2026-11-20 20:40Z). The pulls before it (P01-P03) did not use it.
- The driver did cut the cost. Per pull-session, lead active time fell from 60 min to 39 min (-35%) and per delivered PR from 47 to 31 min (-34%). Compactions fell from about 2.0 to 0.32 per session. Asks per PR fell from 1.15 to 0.53. Lead calls per pull barely moved (207 to 184).
- Cost did not keep falling after the first weeks. Active minutes per pull were flat at about 35-37 from P13 on. Calls per pull fell from 233 to 133.
- The driver itself grew: `pull.sh` is now 1,670 lines (3.2x) and `SKILL.md` 144,068 B (+12%). The model still hand-writes decisions: 50 `pull-decisions.tsv` appends in 25 pulls.
- None of the seven minor steps ran in s324. The previous defect is not fixed: `core/skills/ai-dlc/steps/bug-investigation.md:122` still names the fixed path `bug-analysis-adversarial.md`.

## Method

All scripts are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-update-minor.d`.

- **Population:** the 57 s324 lead sessions in `out.efQCR6/units.jsonl`. `sess.py` pairs each `tool_use` with its `tool_result` and drops errored calls. The 28 pull sessions were assigned to pulls by reconcile branch name and PR commit time.
- **Minutes:** active time comes from `segs.jsonl`. Session wall is the sum of session spans, UTC.
- **Instrument cross-check:** `steps.csv` bucket `ai-dlc-update` for s324 reads active 18.5 h, agent wait 9.2 h, operator wait 8.8 h, elapsed 36.6 h, 9 compactions. My 19.3 h and 41.5 h agree within the extra sessions I included.
- **Baseline:** s323 on the same extractor is `sess_n.py` with `base.py`. It gives 8 pulls (0.1128 to 0.1174) at 482 min (8.0 h), which reproduces the previous report's 8.12 h.
- **Lead dollars:** the lead ran local models, so API cost is $0. The list-equivalent is $258 at sonnet prices to $324 at opus prices, using `roll.py` table P (1-hour cache write; the billed rate is not established). Subagents cost $7.39 for 21 spawns.
- **Delta:** "delta" below is the number of engine versions skipped in that pull.

## Per pull

Columns are pulls P01-P28 with the engine versions pulled, delta, session wall in min, lead active in min, lead calls, asks and ask wait in min, compactions, spawns and their dollars, push commands, and whether the pull sat between two lead sessions of the same sprint step ("same") or at a step boundary ("edge"). This is a proxy, in-session cost only. Table P01-P05 is at the end of part 1's table; the rest follows.

| P | engine | d | wall | act | calls | asks/wait | cmp | spawns/$ | pushes | mid |
|---|---|---|---|---|---|---|---|---|---|---|
| 01 | 1177 | 3 | 146 | 95 | 218 | 0/0 | 2 | 3/0.69 | 5 | ? |
| 02 | 1189 | 12 | 92 | 65 | 240 | 3/0 | 1 | 10/4.02 | 5 | ? |
| 03 | 1190 | 1 | 29 | 29 | 112 | 1/0 | 0 | 0 | 3 | ? |
| 04 | 1191+1192 | 2 | 99 | 53 | 243 | 0/0 | 1 | 0 | 7 | ? |
| 05 | 1193+94+95 | 3 | 144 | 39 | 507 | 3/19 | 2 | 6/2.19 | 16 | ? |
| 06 | 1198+1201 | 6 | 380 | 78 | 261 | 2/143 | 1 | 0 | 10 | same |
| 07 | 1202+1217 | 16 | 90 | 43 | 214 | 2/15 | 0 | 0 | 11 | same |
| 08 | 1218 | 1 | 85 | 25 | 124 | 0/0 | 1 | 0 | 2 | same |
| 09 | 1220+1221 | 3 | 120 | 57 | 228 | 0/0 | 0 | 0 | 10 | edge |
| 10 | 1223 | 2 | 80 | 32 | 146 | 1/25 | 0 | 0 | 1 | edge |
| 11 | 1226+1230 | 7 | 98 | 49 | 245 | 0/0 | 1 | 0 | 2 | edge |
| 12 | 1232 | 2 | 39 | 20 | 126 | 0/0 | 0 | 0 | 2 | edge |
| 13 | 1235 | 3 | 66 | 44 | 274 | 1/13 | 1 | 0 | 1 | edge |
| 14 | 1241 | 6 | 103 | 61 | 352 | 2/3 | 0 | 2/0.49 | 4 | same |
| 15 | 1242 | 1 | 54 | 19 | 103 | 0/0 | 0 | 0 | 4 | same |
| 16 | 1245 | 3 | 76 | 27 | 159 | 1/27 | 0 | 0 | 1 | same |
| 17 | 1248 | 3 | 85 | 42 | 152 | 1/0 | 0 | 0 | 3 | same |
| 18 | 1250 | 2 | 55 | 26 | 173 | 0/0 | 0 | 0 | 2 | same |
| 19 | 1253 | 3 | 43 | 34 | 118 | 0/0 | 0 | 0 | 2 | same |
| 20 | 1255 | 2 | 38 | 23 | 102 | 0/0 | 0 | 0 | 1 | same |
| 21 | 1256 | 1 | 37 | 25 | 107 | 0/0 | 0 | 0 | 4 | same |
| 22 | 1258 | 2 | 36 | 30 | 103 | 0/0 | 0 | 0 | 1 | same |
| 23 | 1259 | 1 | 41 | 24 | 84 | 1/12 | 0 | 0 | 2 | same |
| 24 | 1260+1265 | 6 | 76 | 67 | 165 | 1/2 | 0 | 0 | 3 | same |
| 25 | 1271 | 6 | 58 | 58 | 201 | 0/0 | 0 | 0 | 1 | same |
| 26 | 1273 | 2 | 103 | 23 | 83 | 0/0 | 1 | 0 | 1 | same |
| 27 | 1277 | 4 | 79 | 30 | 146 | 0/0 | 0 | 0 | 1 | same |
| 28 | 1281 | 4 | 139 | 43 | 178 | 0/0 | 0 | 0 | 1 | same |

- **Interruption proxy:** 18 of 28 pull sessions sit between two sessions of the same sprint step (P06-P08 and P14-P28), 5 are at a step boundary (P09-P13), and 5 cannot be determined (P01-P05).
- **P05:** active time excludes the 21.7 min of deploy-validate that ran in the same session.
- **Ask wait:** it comes from tool-result timestamps and misses 3 asks that show 0, so the instrument's 8.8 h operator wait is the better total.
- **Pushes:** these are push commands (`git push`, `self-update-push.sh`, `push-drain.sh`), not distinct pushes.

Totals from `table.py`:

| Population | Pulls | PRs | Active min | Calls | Asks | Compactions | Spawns / $ |
|---|---|---|---|---|---|---|---|
| All | 28 | 36 | 1,161 | 5,164 | 19 | 11 | 21 / $7.39 |
| Before driver (P01-P03) | 3 | 3 | 188 | 570 | 4 | 3 | 13 / $4.71 |
| With driver (P04-P28) | 25 | 33 | 973 | 4,594 | 15 | 8 | 8 / $2.68 |

Also: lead model calls 5,308, 106 push commands, 100 human turns.

## Is BL-1190's driver built, and from when

- **Release:** the CHANGELOG entry for 0.1191.0 (2026-11-20) states "an `/ai-dlc-update` pull is now driven by one script, `reconcile/pull.sh`". The commit is `3467249ed`, and `pull.sh` is 515 lines at that commit.
- **Backlog entry:** it is still PARTIAL, waiting on the outcome reading. This report is that reading.
- **Where it is wired:** `pull.sh:4-7` says the model keeps push, PR and merge. `pull.sh:1494` runs the consumer's pre-push inside `deliver`.
- **Graph's first run:** `7f1f7380`. It ran `pull.sh resolve`, `apply`, `deliver`, `gate` and `finish`. Sessions before it show none of these.
- **The first driver pull's self-update leg:** it ran under the old engine, per the consumer-boundary rule that only steps 1-2 run the old engine.

## Before and after, same derivation

| | s323 (8 pulls, 0.1128 to 0.1174) | P01-P03 | P04-P28 |
|---|---|---|---|
| Lead active per pull | 60 min | 63 min | 39 min |
| Lead active per PR | | | 29.5 min |
| Median active per PR | | 64.5 | 26.8 |
| Lead calls per pull | 207 | 190 | 184 |
| Median calls per PR | | 218 | 124 |
| Compactions per session | 2.0 (16 in 8) | 1.0 | 0.32 |
| Asks per PR | about 1.2 (10 asks) | | 0.45 |
| Spawns | 17 over 13 PRs (10 sessions) | 13 | 8 |

Whole s323 sample: 10.14 h of lead active over 13 PRs in 10 sessions (`steps.csv`), against 18.5 h over 36 PRs now. That is 46.8 against 30.9 min per PR.

The classify subagents mostly disappeared, from 13 spawns in 3 pulls to 8 in 25. The previous report's design target was 2-3 h for 8 pulls, about 9-22 min per pull. The measured floor is 23-34 min active for an ask-free single-version pull (P19-P23), so the target was missed by about 2x.

## Trend across the pulls, in order

Mean active minutes per pull and mean calls per pull, by group of pulls:

| Group | Active | Calls | Asks | Compactions |
|---|---|---|---|---|
| P04-P12 | 44.1 | 233 | 8 | 6 |
| P13-P20 | 34.5 | 179 | 5 | 1 |
| P21-P28 | 37.5 | 133 | 2 | 1 |

- **Cost fell at the driver's arrival.** The drop came from 62.5 min per PR (P01-P03) to 26.5 (P04), then settled in a 19-61 min band. P03 (29 min) shows the old flow could also be cheap when ask-free and single-version.
- **Later cost is a function of delta.** Over the 25 driver pulls, active min is about 29.7 + 2.5 x delta (r 0.49, a weak fit).

## Asks

Of the 15 asks in driver pulls:

- 6 are conflict-family: retro and dev override hunks in P05 (2), P06 (2) and P13, and a classify-conflict in P14.
- 7 are "Merge PR?" confirmations (P07 x2, P10, P14, P16, P23, P24). Ask wait for these is about 84 min.
- 1 is "Swept files" (P05).
- 1 is "Landing base" (P17).

The operator also typed a short merge message 18 times.

## Corrections to part 2

- Part 2, opportunity 1 says 8 merge asks and "7 conflict-family". The correct split is **7 merge asks and 6 conflict-family** (P05 swept-files and P17 landing-base are the other two). The 84 min is right.
- Part 2, opportunity 6 says "0 compactions in 17 of the last 19 pulls (2 total)". The correct figure is **4 compactions over P07-P28 (22 pulls)**, in P08, P11, P13 and P26. P04-P12 holds 6 of the 8 driver compactions.
- Part 2 section D says "one pull per sprint extrapolates to about 300 min". That is outside the observed delta range (max 16) and is not a measurement.

## Not measured, and whether it was available

- **Per-call dollars by stage:** available, not done.
- **Advisor consult cost:** 52 consult calls in driver pulls versus 4 in P01-P03; not priced. Available from the tool-result pairing.
- **Operator view of interruption:** I have only the same-step proxy above.
- **Timing of 4 pulls' `deliver`:** no completion notifications, so the push-gate share in part 2 is a lower bound.

`[PART 1 of 2: part 2 was sent to team-lead by SendMessage; ask here if it did not arrive]`

<!-- message to team-lead 2026-11-29T22:33:53.459Z -->

step-update-minor. Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-update-minor.d (README.md names scripts). Full text is in my final reply.
SUMMARY: s324 = 28 pull sessions, 36 reconcile PRs + 13 self-update PRs; lead active 19.3 h (33 skill-loading sessions: 19.71 h active, 41.5 h span), 5,164 calls, 11 compactions, $265-331 list-equivalent (lead local, API $0). Driver (pull.sh) shipped 0.1191.0 (3467249ed); graph first ran it in session 7f1f7380 (P04). Before/after: active per pull 60 -> 39 min, per PR 47 -> 31, compactions/session 2.0 -> 0.32, asks/PR 1.15 -> 0.53, calls/pull 207 -> 184 (barely). Flat since P13 (about 35-37 min/pull). Floor 23-34 active, 36-43 wall, 84-118 calls (target was 9-22 min).
TOP 3: (1) 7 of 15 driver asks are "Merge PR?" (84 min wait) though merge is the operator's anyway; (2) model still hand-writes 50 pull-decisions appends; pull.sh grew 515 -> 1,670 lines, SKILL.md 128,009 -> 144,068 B; (3) none of the 7 minor steps ran in s324 (controls: s322 bug-investigation 28 hits; output files 0 vs control 2,368); bug-investigation.md:122 fixed adversarial path NOT fixed.
CONTRADICTS: "none mid-step" - 18 of 28 pull sessions sit between two lead sessions of the same sprint step (proxy; the lead is one seat so they serialise). Your 19.6 h agrees with my 19.7 h active; span is 41.5 h. Corrections to my earlier part 2: 7 merge asks (not 8), 6 conflict-family (not 7), compactions 4 over P07-P28. No BLOCKER.

<!-- reply 2026-11-29T22:34:35.037Z -->

# step-update-minor: complete findings (s324)

Scratch dir: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-update-minor.d`

`README.md` there names every script. Two figures do not reproduce from one file:
- `table.txt` wall for multi-session pulls (P09, P10, P12, P14) uses min-to-max; `final.txt` uses the sum of session spans and is the one reported.
- `table.py` cannot reproduce part 1's "5 not determinable" proxy count on its own.

## Summary

- s324 had 28 pull sessions delivering 36 reconcile PRs plus 13 self-update PRs (49 update PRs). The lead was active 19.3 h, session wall was 41.5 h, and the lead made 5,164 executed calls. That is 11 compactions and about $265-331 list-equivalent (lead on local models, API $0).
- BL-1190's driver is built. `core/skills/ai-dlc-update/reconcile/pull.sh` shipped in release 0.1191.0 (`3467249ed`). Graph first ran it in session `7f1f7380` (pull P04, 0.1191.0 and 0.1192.0, 2026-11-20 20:40Z).
- Lead active per pull fell from 60 to 39 min (-35%). Compactions per session fell from 2.0 to 0.32. Asks per PR fell from 1.15 to 0.53. Calls per pull barely moved (207 to 184).
- Cost has been flat since P13 at about 35-37 active min per pull. The floor for an ask-free single-version pull is 23-34 active min, which is about 2x the design target of 9-22.
- The model still hand-writes decisions, and `pull.sh` has grown 3.2x since it shipped.
- None of the seven minor steps ran in s324. The previous defect (`bug-investigation.md` fixed output path) is NOT fixed.

## Method

- **Population:** the 57 s324 lead sessions in `out.efQCR6/units.jsonl`.
- **`sess.py`:** pairs each `tool_use` with its `tool_result` by id and drops errored calls.
- **Pull assignment:** sessions are assigned to pulls by reconcile branch name and PR commit time.
- **Active minutes:** from `segs.jsonl`. Wall is the sum of session spans.
- **Instrument cross-check:** `steps.csv` bucket `ai-dlc-update` reads active 18.5 h, agent wait 9.2, operator wait 8.8, elapsed 36.6, 9 compactions, 95 human turns. For s323 it reads 10.1 / 5.8 / 5.9 / 21.8 h, 20 compactions, 70 human turns.
- **Dollars:** the lead ran local models. List-equivalent is $258 at sonnet prices to $324 at opus prices (`roll.py` table P, 1-hour cache write; billed rate not established). Subagents cost $7.39 for 21 spawns.
- **Baseline:** s323 on the same extractor, from `sess_n.py` and `base.py` (`base.txt`). It gives 8 pulls (0.1128 to 0.1174) at 482 min, which reproduces the previous report's 8.12 h.
- **Delta:** the number of engine versions skipped in a pull.

## Per pull

Columns: pull, engine, delta, wall min, active min, calls, asks/wait min, compactions, spawns/$, push commands, mid-step proxy.

| P | engine | d | wall | act | calls | asks/wait | cmp | spawns/$ | push | mid |
|---|---|---|---|---|---|---|---|---|---|---|
| 01 | 1177 | 3 | 146 | 95 | 218 | 0/0 | 2 | 3/0.69 | 5 | ? |
| 02 | 1189 | 12 | 92 | 65 | 240 | 3/0 | 1 | 10/4.02 | 5 | ? |
| 03 | 1190 | 1 | 29 | 29 | 112 | 1/0 | 0 | 0 | 3 | ? |
| 04 | 1191+1192 | 2 | 99 | 53 | 243 | 0/0 | 1 | 0 | 7 | ? |
| 05 | 1193+94+95 | 3 | 144 | 39 | 507 | 3/19 | 2 | 6/2.19 | 16 | ? |
| 06 | 1198+1201 | 6 | 380 | 78 | 261 | 2/143 | 1 | 0 | 10 | same |
| 07 | 1202+1217 | 16 | 90 | 43 | 214 | 2/15 | 0 | 0 | 11 | same |
| 08 | 1218 | 1 | 85 | 25 | 124 | 0/0 | 1 | 0 | 2 | same |
| 09 | 1220+1221 | 3 | 120 | 57 | 228 | 0/0 | 0 | 0 | 10 | edge |
| 10 | 1223 | 2 | 80 | 32 | 146 | 1/25 | 0 | 0 | 1 | edge |
| 11 | 1226+1230 | 7 | 98 | 49 | 245 | 0/0 | 1 | 0 | 2 | edge |
| 12 | 1232 | 2 | 39 | 20 | 126 | 0/0 | 0 | 0 | 2 | edge |
| 13 | 1235 | 3 | 66 | 44 | 274 | 1/13 | 1 | 0 | 1 | edge |
| 14 | 1241 | 6 | 103 | 61 | 352 | 2/3 | 0 | 2/0.49 | 4 | same |
| 15 | 1242 | 1 | 54 | 19 | 103 | 0/0 | 0 | 0 | 4 | same |
| 16 | 1245 | 3 | 76 | 27 | 159 | 1/27 | 0 | 0 | 1 | same |
| 17 | 1248 | 3 | 85 | 42 | 152 | 1/0 | 0 | 0 | 3 | same |
| 18 | 1250 | 2 | 55 | 26 | 173 | 0/0 | 0 | 0 | 2 | same |
| 19 | 1253 | 3 | 43 | 34 | 118 | 0/0 | 0 | 0 | 2 | same |
| 20 | 1255 | 2 | 38 | 23 | 102 | 0/0 | 0 | 0 | 1 | same |
| 21 | 1256 | 1 | 37 | 25 | 107 | 0/0 | 0 | 0 | 4 | same |
| 22 | 1258 | 2 | 36 | 30 | 103 | 0/0 | 0 | 0 | 1 | same |
| 23 | 1259 | 1 | 41 | 24 | 84 | 1/12 | 0 | 0 | 2 | same |
| 24 | 1260+1265 | 6 | 76 | 67 | 165 | 1/2 | 0 | 0 | 3 | same |
| 25 | 1271 | 6 | 58 | 58 | 201 | 0/0 | 0 | 0 | 1 | same |
| 26 | 1273 | 2 | 103 | 23 | 83 | 0/0 | 1 | 0 | 1 | same |
| 27 | 1277 | 4 | 79 | 30 | 146 | 0/0 | 0 | 0 | 1 | same |
| 28 | 1281 | 4 | 139 | 43 | 178 | 0/0 | 0 | 0 | 1 | same |

- **P05:** its active time excludes the 21.7 min of deploy-validate that ran in the same session.
- **Push:** these are push commands, not distinct pushes.
- **Ask wait:** it comes from tool-result timestamps and misses 3 asks that show 0. The instrument's 8.8 h operator wait is the better total.
- **Interruption proxy:** it shows adjacency only. 18 of 28 pull sessions sit between two lead sessions of the same sprint step (P06-P08, P14-P28), 5 are at a step boundary (P09-P13), and 5 cannot be determined (P01-P05). The lead is one seat, so these pulls serialise with the step.

Totals from `table.py`:

| Population | Pulls | PRs | Active min | Calls | Asks | Compactions | Spawns/$ |
|---|---|---|---|---|---|---|---|
| All | 28 | 36 | 1,161 | 5,164 | 19 | 11 | 21 / $7.39 |
| P01-P03 | 3 | 3 | 188 | 570 | 4 | 3 | 13 / $4.71 |
| P04-P28 | 25 | 33 | 973 | 4,594 | 15 | 8 | 8 / $2.68 |

The 106 push commands, 5,308 lead model calls and 100 human turns are over all 28 pulls.

## Is the driver built, and from when

- **Release:** the CHANGELOG for 0.1191.0 (2026-11-20) states a pull "is now driven by one script, `reconcile/pull.sh`". The commit is `3467249ed`, with `pull.sh` at 515 lines.
- **Wiring:** `pull.sh:4-7` says the model keeps push, PR and merge. `pull.sh:1494` runs the consumer's pre-push inside `deliver`.
- **Backlog:** BL-1190 is still PARTIAL, waiting on this outcome reading.
- **Graph's first driver run:** session `7f1f7380` ran `pull.sh resolve`, `apply`, `deliver`, `gate` and `finish`; the earlier sessions show none of these. That session's self-update leg for 0.1191 ran under the old engine, as the consumer-boundary rule says.
- **Size growth** (`skillsize.sh`, control: a nonexistent version returns 0 commits):

| Release | `SKILL.md` | `pull.sh` | `apply.sh` |
|---|---|---|---|
| 0.1190.0 | 262,006 B, 3,386 L | none | 4,129 L |
| 0.1191.0 | 128,009 B, 1,619 L | 515 L | 4,378 L |
| 0.1235.0 | 140,930 B | 1,414 L | |
| 0.1281.0 | 144,068 B, 1,768 L | 1,670 L | 4,482 L |

## Before and after, same derivation

| | s323 (8 pulls, 0.1128 to 0.1174) | P01-P03 | P04-P28 |
|---|---|---|---|
| Lead active per pull | 60 min | 63 | 39 |
| Active per PR | | 62.5 | 29.5 |
| Median active per PR | | 64.5 | 26.8 |
| Calls per pull | 207 | 190 | 184 |
| Median calls per PR | | 218 | 124 |
| Compactions per session | 2.0 (16 in 8) | 1.0 | 0.32 |
| Asks per PR | about 1.2 (10 asks) | | 0.45 |
| Spawns | | 13 | 8 |

The whole s323 bucket is 10.14 h over 13 PRs in 10 sessions, against 18.5 h over 36 PRs now. That is 46.8 against 30.9 min per PR.

## Trend across the pulls in order

| Group | Mean active | Mean calls | Asks | Compactions |
|---|---|---|---|---|
| P04-P12 | 44.1 | 233 | 8 | 6 |
| P13-P20 | 34.5 | 179 | 5 | 1 |
| P21-P28 | 37.5 | 133 | 2 | 1 |

- **Did cost fall when the driver arrived?** Yes, immediately. Active per PR dropped from the 62.5 min of P01-P03 to 26.5 at P04 and then stayed in a 19-61 min band.
- **Later cost tracks delta.** Over the 25 driver pulls, active is about 29.7 + 2.5 x delta min (r 0.49, weak, n=25). Calls are about 149 + 9.6 x delta (r 0.32).
- **Calls fell more than minutes.** The 43% fall in calls (233 to 133) did not show up in active minutes, because most of a pull is waiting.
- **Compactions:** 4 over P07-P28 (22 pulls), in P08, P11, P13 and P26. P04-P12 holds 6 of the 8 driver compactions.

## Asks

Of the 15 asks in driver pulls:
- 6 are conflict-family: retro and dev override hunks (P05 x2, P06 x2, P13) and a classify-conflict (P14).
- 7 are "Merge PR?" confirmations (P07 x2, P10, P14, P16, P23, P24). Their wait is about 84 min (P07 15, P10 25, P16 27, P23 12, P14 3, P24 2).
- 1 is swept-files (P05) and 1 is landing-base (P17).

The operator also typed a short merge message 18 times and "eta?" 6 times.

## Floor of a pull and its parts

**Ask-free single-version pulls P19-P23:** wall 36-43 min, active 23-34, calls 84-118, no asks.

**P22 (0.1258, session `ce72591e`, 36 min wall):**
- Resolve, gate, dry-run and the lead reading `pull.sh`, `setup-sites.md` and the report: 4.6 min.
- Idle until the operator re-invoked: 4.6.
- Apply plus model adjudication: 15.7, of which about 6 is waiting on apply. The lead reads `detector-rows.md` and 3 extension files and hand-writes a layer-adjudication row and `pull-decisions.tsv`.
- Operator typing the merge approval: 2.7.
- Deliver (graph pre-push, 5.3 timed) plus cut-from, merge and verify: about 8.

**P28 (0.1281, 121 min wall, 43 active):**
- Resolve, gate and dry-run: 9.6 (dry-run 7.6).
- Session idle until re-invoked: 24.7.
- Apply: 7.2.
- Lead reads 6 extension files and `pull.sh`: 8.3.
- Merge plus two apply retries: 35.6.
- Finish, push-drain and deliver: 11.4 (deliver 10.0).
- Operator PR wait: 11.6.
- Approval and merge: 10.5.

**Graph's pre-push gate and PR mechanics** (`bg.py`, notification-timed, a LOWER BOUND, 21 of 25 driver pulls timed):
- `pull.sh deliver` (consumer pre-push, commit, PR): 202 min, mean 9.6.
- `self-update-push.sh`: 80 min over 8 timed, mean 10.0.
- Stray `git push`: 26 min. `gh pr` calls: 8.5 min.
- Together about 5.1 h of 41.5 h wall (12%).

**The engine's own timed costs:** `apply.sh` 286 min (19 timed, mean 15), dry-run 22 min, gate 20 min.

**Re-run overhead** (`cnt.py`, 25 driver pulls): resolve 64, gate 50, apply 52, deliver 43, finish 42, dry-run 12. There were 48 `/ai-dlc-update` invocations in 28 sessions. Apply ran twice or more in 15 of 25 pulls.

## The 49 update PRs as a cost, and the counterfactual

Totals are 19.3 h active, 41.5 h wall (median 79 min per pull), 5,164 calls, 11 compactions, 100 human turns and $265-331.

- **One pull a day:** 10 pulls at delta about 10.7, from the delta regression, comes to about 570 min against 1,161 actual. That is an UPPER BOUND of 9.8 h and about 2,600 calls saved, about $130-165.
- **One pull per sprint:** it extrapolates to about 300 min, but this is outside the observed delta range (max 16) and is not a measurement. It also concentrates conflict risk. The same retro override conflict was asked 4 times across P05 and P06 and would be asked once.
- **Multi- against single-PR sessions:** the 7 multi-PR sessions cost 26.7 min per PR; the 18 single-PR sessions cost 32.6.
- **When a pull runs:** it stays the operator's decision. This is only the price list.

**Per-version or per-pull:** the design is per pull.
- **Target selection:** `theirs` is origin head at resolve. P07 took 16 versions in 2 PRs and 43 min. A grep of `SKILL.md` for per-version wording returns 0 hits (control "self-update" returns 52).
- **Per-leg costs:** 13 of 36 deliveries paid an extra self-update PR, push, gate and skill reload. None after #1389, because `apply --carried-machinery-slice` rides the machinery slice. Each re-invoke reloads the skill and repeats resolve and gate (2.6 resolves per pull).

## Opportunities (wall first; all upper bounds)

1. **DEFECT:** remove the 7 "Merge PR?" asks (about 84 min of operator wait). The PR merge is the operator's anyway and they typed approval 18 times.
2. **DEFECT:** the model still hand-writes decisions: 50 `pull-decisions.tsv` appends, 91 Writes, 126 Reads of engine update files and 139 Reads of consumer extension files in 25 driver pulls. `pull.sh` should record the extension verdicts it can prove additive.
3. Drop the dry-run in driver pulls: 12 of 25 still run it (22 min timed) although 0.1191.0 removed the approval stop.
4. Diagnose why 15 of 25 pulls run apply twice or more (`apply.sh` mean 15 min).
5. **NOTE:** 52 advisor consults in driver pulls against 4 in P01-P03. Cost is unmeasured.
6. **NOTE:** compactions are mostly solved (4 over 22 pulls).
7. **NOTE:** `SKILL.md` (144,068 B) was loaded 48 times, 6.9 MB, about 1.7M tokens at an assumed 4 B/token.

## Subject 2: the minor steps

Sizes now: `bug-investigation.md` 18,484 B / 313 L (was 16,416), `artifact-consolidation.md` 11,013 / 188, `discovery.md` 16,259 / 296, `codebase-inventory.md` 3,444 / 69, `deep-codebase-analysis.md` 3,674 / 81, `doc-reconciliation.md` 2,860 / 65, `doc-repair-backfill.md` 3,033 / 59. The total is 58,767 B.

**Did each run in s324?** No, none.
- **Detector:** `minor.py` counts executed non-error Read, Bash, ctx and Grep calls naming `steps/<step>.md`, in lead and subagent transcripts for s317 to s324.
- **Controls, same run:** `implementation` has 415 hits in 22 sessions in s324. `bug-investigation` in s322 has 28 hits in 4 sessions, a known run.
- **s324 hits:** `discovery` 7 in 4 sessions, `bug-investigation` 3, `artifact-consolidation` 1. I read every one (`minor2.py`). They are update sessions diffing engine files, a requirements subagent reading `discovery.md` L194-273 in session `02774920`, and a retro subagent grepping `artifact-consolidation.md` for "size audit".
- **Output side:** 2,770 graph files changed since 2026-11-20 04:17Z; `bug-analysis*` 0, the consolidation directory 0, discovery files 0. The control `s324/` directory returns 2,368.
- **s320:** the 2 `doc-reconciliation` hits are greps (`minor3.py`).
- **Scope:** this describes graph's route only. Cost, output and readers are all 0 for s324.

**Who reads what:** the requirements step text reads `discovery.md` s4a and s4b as its authoring source. Do not cut or move those sections without re-homing them.

**Previous defect, NOT fixed:** `core/skills/ai-dlc/steps/bug-investigation.md:122` still reads "It writes findings to `_bmad-output/planning-artifacts/bug-analysis-adversarial.md`". There is no suffix or collision rule, and the later edits (0.1194.0, 0.1270.0, 0.1280.0) did not touch it. Graph's tree still holds `bug-analysis-adversarial.md` plus a `.draft`. It is a NOTE, since the step ran once in 8 sprints.

**Verdicts, A-H for all seven:**
- A (parts) is unchanged from the previous report apart from the sizes above.
- B-E: s324 cost, output, readers and catches are all 0.
- F: KEEP all. The s322 `bug-investigation` section 2c adversary is a named catch (6 findings, premise refuted). The s318 `artifact-consolidation` run cut the whole-read pool from 332,286 to 65,766 tokens.
- G: nothing to shrink; the four small files total about 12 KB.
- H: below.

## Checks on other readers' inputs

- **"32 update sessions cost 19.6 h in-session":** `chk.py` over the 33 lead sessions that loaded the update skill gives 19.71 h active and a 41.54 h span. So 19.6 h agrees with active time; mine is 19.3 h over the 28 pull sessions.
- **"None mid-step":** not supported as stated. 18 of 28 pull sessions sit between two sessions of the same sprint step, and the single-seat lead serialises them with the step.
- **37 pull targets, 98 releases, 17/25/39/34 classes:** not re-derived. My count is 36 reconcile PRs, 13 self-update PRs and 36 distinct version transitions.

## Corrections to my earlier part 2 message

- 7 merge asks, not 8.
- 6 conflict-family asks, not 7.
- Compactions were 4 over P07-P28, not 2 in 19 pulls.
- The one-per-sprint 300 min is an extrapolation.

## Not measured, and whether it was available

- Per-stage dollars: available, not done.
- Advisor consult minutes and dollars: available by pairing results.
- `deliver` timing for 4 pulls: no completion notification (foreground runs), so the push-gate share is a lower bound.
- Whether `deliver` minutes are the graph suite or retries: available from the deliver logs.
- Ask wait for the 3 asks with no timestamp: the instrument's operator wait was used instead.
- The route trigger evidence for s324 (artifact-budget exit): available, not read.
- Other consumers' use of the minor steps: not available.
- How the operator experienced interruption: only the same-step proxy exists.

I could not write `findings.md` because a hook denies it. This reply holds the full findings, and the one summary message went to `team-lead`.
