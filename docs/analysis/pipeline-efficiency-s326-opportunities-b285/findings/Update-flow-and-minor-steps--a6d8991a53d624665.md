<!-- reply 2026-12-12T22:03:16.185Z -->

**Update flow (6.13) and minor steps, graph s325 and s326**

## Summary

- **Pulls.** Graph ran 16 working `/ai-dlc-update` pull sessions in the window, plus one empty re-invoke (`248b28d9`). They delivered 31 update PRs: 22 reconcile and 9 self-update. Engine moved 0.1281.0 to 0.1342.0, 61 versions. s324 had 28 sessions and 49 PRs for 107 versions.
- **Lead time.**
  - Lead active time was 592 min (9.9 h): 552 min in s325 and 40 min in s326. The sessions made 2,880 executed calls.
  - A pull costs 37 min and 180 calls, against 41 min and 184 calls in s324. That is flat, not improved: 19.1 min per PR against 23.7 in s324.
  - Session span was 22.2 h. Operator wait was 5.5 h, all in s325.
- **Cost.** About $131 token-equivalent for the lead, $5 to $6 API list. The control run on s324 reproduces the old $258 report as $257.
- **What changed since s324.**
  - The model no longer asks "Merge PR?". There was 1 ask in 16 pulls, a conflict hunk.
  - Dry-runs fell to 2 of 16 pulls. In s324, 12 of 25 pulls ran one.
  - `SKILL.md` shrank from 144,068 B to 132,144 B, and 20 invocations loaded it, about 2.6 MB.
  - The last 2 pulls (0.1337, 0.1342) carried the machinery slice instead of a self-update PR. That is 2 data points.
- **What did not change.** `pull.sh apply` still takes 2.6 calls per pull. Each extra round is the model hand-writing 16 to 19 layer-adjudication rows, with 46 `pull-decisions.tsv` appends in total.
- **Position of a pull.** 12 of 16 pulls sit between a `handoff` and the next session's `route`, so none interrupt a step mid-way. In s324, 18 of 28 sat mid-step. The reading is based on 16 sessions, and the other 4 had no neighbouring session.
- **Minor steps.** Of the six, only `bug-investigation` ran, once, in s326, to turn a bug report into six fix stories. It cost about $117 and 2.4 h lead-active (s326 steps.csv rows, tiered; the label overstates, see below). Its 6 one-shot reviews and 2 root-cause reviews found 10 critical and 45 major findings. The other five did not run.
- **Defect confirmed.** `bug-investigation.md:122` still names one fixed output path. The s326 run overwrote the s322 run's `bug-analysis-adversarial.md` and `bug-analysis.md` (363 to 2,286 lines). No step file was added, renamed or removed since 0.1281.0.

## (a) Update flow

Scripts are in `/private/tmp/claude-501/s/585330788598/scratchpad/update-and-minor-steps.sn11ex`, with a README.txt listing each. Pull sessions are the 16 working ones plus the empty re-invoke `248b28d9`. They are s325's 15 and s326's `3db524ea`.

**Cross-checks and population**
- **Instrument cross-check.** The steps.csv bucket `ai-dlc-update` agrees with my per-session sums. s325 reads active 9.196 h (552 min), op wait 5.486 h (329 min), agent wait 6.685 h (401 min), elapsed 21.37 h (1,282 min) and 7 compactions. s326 reads 0.854 h elapsed, 2 compactions.
- **Excluded session.** `fb5560b7` is a hand-edit session, not a pull.
- **PR count.** `git log --all` on graph, subjects `chore(ai-dlc-update)` with a `(#N)` suffix, window 2026-11-29T22:01Z to 2026-12-12T19:47Z, gives 31 PRs: 22 reconcile and 9 self-update (`prs.txt`). Only #1398 to #1409 reached `main` directly; the later ones landed on sprint branches.
- **Not counted.** `main` first-parent shows only 11 of them, so any count read there would be wrong.

**Per pull**

| | s325 (15) | s326 (1) | all 16 | s324 (28) |
|---|--:|--:|--:|--:|
| Lead active min | 552 | 40 | 592 | 1,161 |
| Executed calls | 2,606 | 274 | 2,880 | 5,164 |
| Session span min | 1,282 | 51 | 1,334 | 2,490 |
| Operator wait min | 329 | 0 | 329 | 528 |
| Compactions | 7 | 2 | 9 | 11 |
| Asks | 1 | 0 | 1 | 19 |
| Spawns | 10 | 0 | 10 | 21 |
| Advisor consults | 32 | 1 | 33 | 52 (25 pulls) |

- **Operator wait detail.** It sits in 8 sessions: `7246b222` 121, `c9254ff9` 33, `24f1dbef` 6, `6c552b05` 26, `90d123aa` 54, `2628286f` 21, `fff25cf9` 39, `5c7f1775` 29. The operator typed 20 merge approvals (`humans.py`), so the merge stays an operator act.
- **Where the s324 column comes from.** It is quoted from the previous reader's findings; I did not re-derive it.

**Failures and re-runs**
- **Subcommand counts across the 16 pulls.**

  | `resolve` | `gate` | `apply` | `deliver` | `finish` | `dry-run` |
  |--:|--:|--:|--:|--:|--:|
  | 38 | 33 | 43 | 28 | 23 | 2 |

  The apply count here is 43 from `table2.py`; `rows2.json` prints 42 because it matches `pull.sh apply` literally.
- **Apply rounds.**
  - 5 of 10 single-version pulls ran apply two or more times: `88acdcb9` 3, `6c552b05` 2, `2815f37b` 5, `5c7f1775` 3, `3db524ea` 3.
  - 5 of the 6 multi-version pulls did two or more, as expected: `7246b222` 4, `c9254ff9` 3, `d7422473` 5, `2628286f` 5 and `fff25cf9` 3. `e9681866` ran 2.
  - The second round exists because apply exits with rows the model must adjudicate. For `3db524ea` the transcript text shows "Round 1 exit 3: 18 HARD", then "16 layer adjudications written", then re-apply, then round 3 after "19 definitions written".
- **Model-written rows.** 46 `pull-decisions.tsv` append commands (2.9 per pull; s324 had 50 in 25 pulls) and 151 Write or Edit calls (s324 counted Writes only: 91).
- **Errors.** 83 error tool results, 55 of them Bash. The only operator-visible stumbles were one "no visible output" turn and one "api error, try again" in `5c7f1775`.
- **Self-update leg.** 14 `self-update-push.sh` calls ran, 8 of them timed, at least 45.8 min. The last one was 2026-12-05 (#1426).
- **Timings, lower bounds only.** Notification-timed, so a floor.

  | Subcommand | Timed calls | Minutes |
  |---|--:|--:|
  | apply | 10 of 42 | 104 |
  | deliver (graph pre-push gate) | 12 of 28 | 107 |
  | dry-run | 2 of 2 | 16 |

**Lead dollars (`usd.py`, from the `ai-dlc-update` bucket)**

| | Lead token-equivalent | Lead API | Subagent API |
|---|---|---|---|
| s325 | $118.3, priced at the s321 sonnet mix (FALLBACK; no hosted lead calls in s325) | $3.4 (48 opus lead calls) | $2.0 at the 5m cache-write rate, $2.5 at the 1h rate (68 sonnet calls) |
| s326 | $12.5, priced at the s326 hosted opus/sonnet mix | $0 | $0 |

- **Control.** The same script on s324 gives $257.1, against the old report's $258.

**A to H for the update flow, short**
- **A (parts).** Steps 1 to 9 of `core/skills/ai-dlc-update/SKILL.md`:
  - Resolve L219 and self-update L340.
  - Detect L705, classify L888 and report L908.
  - Isolate L925 and apply L958.
  - Deliver L1276 and safety L1544.

  The driver section L155 to L1208 is 87,812 B, 66% of the file. File: 132,144 B, 1,607 lines, 2 code fences. `pull.sh` is 1,832 lines (was 1,670).
- **B (cost).** See the tables above. Parts cannot be split below the subcommand because the transcript timestamps only per call.
- **C (produced).** The reconcile PR, the self-update PR, and `pull-decisions.tsv` plus the push-candidate ledger.
- **D (readers).** Not read by me. The previous reader mapped them.
- **E (catches).** Not measured; see H.
- **F (verdicts).** The only thing removable is rounds 2 and 3 of apply, by scripting the adjudications (BL-1190 residual).

  | | Hours | Dollars |
  |---|---|---|
  | Wall, UPPER BOUND | 26 extra apply calls (43 minus 16 pulls) at the 10.4 min timed mean is about 4.5 h of agent wait | Lead token-eq $131 per 9.9 h active; at most $2 per saved lead-hour at that rate is not derivable |

  I did not measure the lead-active share of an adjudication round, so there is no lead-active or dollar figure for it.
- **G (smallest version).** One apply run that writes the adjudication rows it can prove additive, and a single re-invoke.
- **H (not measured).** See the last section.

## (b) Minor steps

**Detector** (`minor_new.py`): any non-error tool call whose input names `steps/<step>.md`, over lead and subagent transcripts of s322, s324, s325 and s326.
- **Positive controls (found hits).** `implementation` hit in s322, s324, s325 and s326. `bug-investigation` in s322 gave 30 hits in 4 sessions, matching the earlier 28 in 4 for the known s322 run.
- **Negative control.** The `NOSUCHSTEP-zq9x` token returned nothing.

| Step | s325 hits | s326 hits | Ran? | Bytes / lines |
|---|--:|--:|---|---|
| codebase-inventory | 0 | 0 | no | 3,444 / 69 |
| deep-codebase-analysis | 0 | 0 | no | 3,674 / 81 |
| doc-reconciliation | 0 | 0 | no | 2,860 / 65 |
| doc-repair-backfill | 0 | 0 | no | 3,033 / 59 |
| artifact-consolidation | 0 | 0 | no | 11,056 / 189 (2 fences) |
| bug-investigation | 6, none a run | 63 | **yes, s326 only** | 18,565 / 313 |

- **s325 bug-investigation hits.** They are an update session diffing engine files and a subagent doing `wc -c` plus a heading grep. Neither is a run.
- **s326 session.** `e0e421e9` holds the real run, with a 107.6 min active segment. The hit in `45a68cea` is only a grep.
- **State vs 0.1281.0.** Sizes are at `3adf6453e` (0.1281.0) against `2b7522bff`. Only `bug-investigation.md` changed (+81 B, from 0.1295.0 and 0.1297.0) and `artifact-consolidation.md` (+1 line). `git ls-tree --name-only` of `core/skills/ai-dlc/steps` is identical across the two: 23 files, none added, renamed or removed.
- **Control for that zero.** A `diff` of a 0.1191.0-era listing (`3467249ed`) also gives 23 files, so the listing cannot show a rename in that range either; the empty `--diff-filter=ADR` log over 0.1281.0..HEAD agrees. I did not run a control that returns non-zero for this absence.
- **Other minor-step readers.** I covered `research-requirements`, `route-fresh-start` and `ui-direction` only as hit counts in the detector: `route-fresh-start` 26 hits in s325 and 36 in s326, `research-requirements` 1 in s325, none in s326.

### bug-investigation in s326 (A to H)

**A. Parts, from the file**
- Step entry L15.
- Section 0, the exploration dispatch to an analyst, L17.
- Sections 1 and 2 (context, falsification ladder, revert-control) L31 to L82.
- Section 2b, operator relief ask, L84.
- Section 2c, adversary review of the root cause, L107.
- Section 3, fix story, L136.
- Section 4, one-shot adversary plus remediators plus fold architect plus stamp, L151 to L254.
- Section 5, readiness, L256.
- Section 6, the gate: arms, adjudicator, lead rows, close, L269.
- Routing to implementation L307.

Nearly all of it is judgment dispatch. The script-able parts are the stamp command and the gate arms, and those are already scripts.

**B. Cost.** The step label stays `bug-investigation` until about 06:25Z, long after planning ended. The commit `e8db97ec3` ("six fix stories, analysis, gate PASS") landed at 03:14Z on 12-11. The later spawns, such as "1.6 g1-p5 code review", are implementation-gate work under the same label.

| steps.csv rows (tiered rate) | Lead active | Subagent active | Elapsed | Lead $ | Subagent $ |
|---|--:|--:|--:|--:|--:|
| `bug-investigation` | 1.79 h | 5.23 h | 4.55 h (op wait 1.90 h, agent wait 0.86 h) | $21.0 | $66.5 (5m rate $66.5; 1h rate $74.6) |
| `gate-validation[bug-investigation]` | 0.62 h | 1.05 h | 0.95 h | $16.5 | $13.2 (1h rate $15.0) |

- **Total.** About $117 tiered, 8.7 h of lead and subagent active time. The lead made 307 plus 174 opus calls, and subagents 585 opus plus 1,144 sonnet. Counted over both labels, the label total overstates the planning part.
- **Spawns, planning only** (before 03:00Z). 29 spawns, 303 min, $73.3 at the 1h rate: 8 adversaries, 8 remediators, 5 analysts, 6 pm, 1 architect, 1 adjudicator. The later 21 spawns ($16.3) are implementation-gate work under the same label; that mislabelling is for the reconciler.
- **Operator asks.** 8 timed asks waited 76 min in total. The two longest were the sgd133 retirement ask (36 min) and the second CONCERNS readiness hard-stop (16 min). The sgd133 ask was sent twice, the second a correction (10 min). Op wait on the step is 1.9 h, 42% of its elapsed time.

**C. Produced** (graph `e8db97ec3`, 39 files): `bug-analysis.md`, `bug-analysis-parts/{base,matic,aurora-root-cause}.md`, six fix stories 1.1 to 1.6, six `bug-fix-oneshot-*.md`, `bug-analysis-adversarial-aurora.md`, `fold-architecture`/`architect-note-1-1.md`, two readiness checks and the gate lead rows. Stories 1.7 to 1.10 were added later in implementation.

**D. Readers.**
- The engine files that name `bug-analysis` are `validate-draft-stamps.sh`, `rule-24.md`, `gate-validation.md` and this step.
- In s326 after the planning commit there were 9 executed Reads of the analysis, one-shot or part files: 8 by subagents, 1 by the lead. Control: the pattern also matches the one-shots, so a zero was possible.
- Dev subagents read the stories; I did not measure those reads.

**E. Catches** (provenance blocks, `git show afec3a889:`)

| Review | Critical | Major | Minor |
|---|--:|--:|--:|
| Root-cause adversarial (`bug-analysis-adversarial.md`) | 1 | 8 | 4 |
| Aurora root-cause review | 1 | 10 | 7 |
| One-shots for stories 1.1 to 1.6 (sum) | 8 | 27 | 32 |
| Total in planning | 10 | 45 | 43 |

- **Changed shipped artifacts.** Eight remediators ran: 28 min and 51 min on the two analysis repairs, the rest on the stories. Story 1.3 was rewritten to retire via the bastion route. Aurora fix 1.2 shipped as #1433 and the retro cites the Aurora work.
- **Not measured.** Overlap with the gate arms, and how many findings were also caught by a later part. The earlier `step-value-s317-s319.md` mentions `bug-investigation.md` only in a pin list, so there is no earlier step-value baseline. The s322 run's catch was 6 findings and a refuted premise, from the s323 report.

**F. Verdicts**
- **KEEP:** 2c and section 4, on the 10 critical findings above.
- **NOTE, KEEP:** section 5, the readiness check. It ran twice, hit a hard-stop that cost 16 min of operator wait, and its catch is unmeasured.
- **DEFECT, fix:** `core/skills/ai-dlc/steps/bug-investigation.md:122` and `:169`. Give the root-cause and adversarial outputs a per-run slug, as L169 already does for the story one-shot.
  - Proof it bit: graph `e8db97ec3^` held the s322 `bug-analysis-adversarial.md`, whose provenance names `bug-analysis-xdist-runtime-footprint-crash-guard.md`, `invoked_at 2026-11-11`. The s326 run overwrote it (391 changed lines); `bug-analysis.md` went from 363 lines to 2,286.
  - History keeps both, so this is lost working-tree files, not lost data.
  - It has now lost data twice: s322 once and s326 once. Cost to fix: a one-line change.
- **Run-side evidence.** The run improvised `bug-analysis-adversarial-aurora.md` and `bug-analysis-parts/` because the file assumes one bug. The step has no provision for several.

**G. Smallest version.** Unchanged, plus the per-run path suffix. It is a multi-bug planning step in practice, and the file text does not say so.

**Savings.** No hours or dollars are freed by the verdicts above. The one change (the path suffix) carries no wall-clock or dollar saving, only the loss it prevents.

## Not measured, and whether it was available

- **Per-subcommand lead-active minutes in a pull.** Available from transcript timestamps; not done. The timed apply, deliver and self-update figures are lower bounds.
- **Advisor consult minutes and dollars (33 consults).** Available by pairing `mcp__advisor__consult` results; not done.
- **Whether the pre-push minutes inside `deliver` are the suite or retries.** Available from the graph deliver logs; not read.
- **`humans.py` typed-turn totals.** They include system continuation messages, so 73 turns overstate human input. The 20 typed merge approvals are a regex count (`rx` in `humans.py` second block), not the whole turn count. The units.jsonl `humans` field is the better total and I did not sum it.
- **Pull-timing counts.** `errs.py`'s "attempted calls" figure (4,041) is inflated by duplicate `tool_use` records. I used only its error-result count (83).
- **The previous reader's s324 figures.** Quoted, not re-derived.
- **Minor steps in other consumers.** Not available.
- **s325 requirements and carry-over sessions.** I used these only as neighbours of pulls; their cost belongs to other readers. The same goes for the `discovery` hits in s325 (9 hits, 2 sessions, none a run).
- **The BL-1190 outcome reading.** Owned by session ai-dlc-32. My pull figures (37 min and 180 calls per pull, 2.6 applies, 1 ask) are consistent with a flat cost since the thirteenth pull in s324; I would expect it to publish the same.

Files are in `/private/tmp/claude-501/s/585330788598/scratchpad/update-and-minor-steps.sn11ex/`, with `README.txt` as the index. The key outputs are `table2.py` (per-pull rows), `usd.py` (dollars), `minor_new.py` (minor-step detector), `bi_cost.py` (bug-investigation cost) and `sizes.sh` (step files at 0.1281.0 against HEAD).
