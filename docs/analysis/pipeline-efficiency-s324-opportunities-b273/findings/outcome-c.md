<!-- reply 2026-11-29T22:49:02.548Z -->

Part 1 of 3 covers the summary, method, validator result and BL-1174. Parts 2 and 3 hold the other six drafted paragraphs, the before/after tables and "Not measured".

## Plain-language verdicts (s324, on mixed engines)

| Entry | Verdict | In one line |
|---|---|---|
| BL-1174, extractor clock | Effect as intended. The entry can close on its done condition. | The old clock would have published s324 at 224.5 h; the corrected reading is 142.2 h. Tokens and dollars are identical on both clocks. |
| BL-1167, lead push | Partly. It stays PARTIAL. | Median hook-running pipeline push: 163 s (s323) to 81 s (s324). `layer entries`: 32 s to 20 s since 0.1265.0. But s324 had 35 such pushes against 8, so the push total rose to 1.10 h. |
| BL-1168, three scripts | As intended for the fixed script. The done condition is met. | `validate-spawn-ledger.sh`: 35.0 s a call (s322) to 7.0 s (s324). `wait-for-deliverable.sh`: 8.0 s a call, unchanged by design (88.6% of its seconds are waiting). `test-pytest-admission.sh`: 0 calls. |
| BL-1175, planning | None. It stays open. | Planning elapsed is 47.3 h (all corrections off), against about 40 h before. Less operator wait it is 24.4 h, the lowest of four sprints. Subagent dollars per story are flat ($40.6 against $41.2), and operator wait doubled to 23.0 h. |
| BL-1189, late steps | Partly. The lead decides; the other owner is editing its INTEGRATION item. | Lead calls fell 2,770 to 1,251 and subagent dollars fell $214.5 to $141.0. Elapsed did not fall, because operator wait inside the steps rose from 5.45 h to 12.4 h. |
| BL-1190, update flow | Partly; worse at sprint level. | Per update session the cost fell against s322 and s323 (lead 1.02 h to 0.57 h). The sprint total rose from 8.12 h to 18.68 h, because update sessions grew from 8 to 33. |
| BL-1255, ledger-reverify | No move gains. Close on the done condition's second branch. | Shard a loaded cost went 555 s to 109 s, so it is the floor of no suite. Only 1 of 100 recovered s324 push outputs dispatched it. |

Engines (`engine-timeline.txt`): every item measured here was installed from graph's first s324 commit (0.1195.0), except where a paragraph says otherwise.
- BL-1167's item (d) reached graph as 0.1265.0 on 2026-11-26 at 20:43 EST, and I split the push readings there.
- BL-1190's driver `pull.sh` arrived with 0.1191.0. Four pulls ran before it.
- The late steps ran on 2026-11-29 on 0.1277.0, then 0.1281.0.
- Planning ran 2026-11-21 to 11-25 on 0.1198.0 to 0.1241.0.

## Method and scripts

Scratch directory: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3`

- **Extraction.** I read `out.efQCR6` (defaults) and `outoff.yzxEqK` (all corrections off, new pin). I also ran one extra chain, `oldclock-out.pUXxXT`, which differs only in `EXTRACT_MONOTONE_SEGS=0` at the same pin. `oldclock.sh` made it. It is a measurement, not a timing run.
- **`mkroll.sh`.** It makes `roll_scratch.py`: roll.py with `STORIES[324]=19` and s323/s324 added to POPS (3 changed lines). I counted 19 stories from `sprint-status.yaml` at graph `4a66b7ce2`. Control: its plain run matches `out.efQCR6/roll.txt` except the s324 TOTAL line's per-story suffix. Outputs are `seats324.txt` and `roll324.txt`.
- **`collect.py`.** A scratch copy of `bash_by_sprint.py`'s pairing. It reads sprint edges from `edges.tsv` and keeps `is_error`, the command and the session's first prompt. `collect2.py` is the same with a second pattern list.
  - Analyses: `an1.py` (BL-1168 and lead pushes), `an2.py` (late scripts), `an3.py` and `steps_push.py` (BL-1167).
  - Control: the s322 window reproduces `validate-spawn-ledger.sh` exactly, 35 calls at 35.0 s. `wait-for-deliverable.sh` reads 478 calls at 3.8 s against the entry's 502 at 6.5 s, and `test-pytest-admission.sh` 51 against 53. That roughly 5% call-count gap is unreconciled.
- **Other scripts.**
  - `late.py`, `late2.py`, `groups.py`: late steps.
  - `plan.py`, `plan2.py`: planning.
  - `upd.py`, `upd2.py`, `pulls.sh`, `pulls2.sh`: BL-1190.
  - `rv.sh`: BL-1255.
  - `g1.sh`, `g2.sh`: read-only git on graph.
- **Validator harness.** `mkclone.sh` makes a `git clone --local` of the tree into `clone.5r3NAA/r`, checked out at 70c7de7bb, with `origin/main` set to that sha in the clone only. `harness.py`, `harness_p.py`, `runall.sh`, `runsub.sh` and `runp.sh` use it. The repo itself was never written.
- **Drafts.** The paragraphs are in `drafts/BL-*.txt`. The measured paragraphs name scratch scripts under `docs/analysis/pipeline-efficiency-s324-outcomes-b273/scripts/`. The lead should commit copies there, and the scratch scripts carry scratchpad-absolute paths inside. Recommended: set `STORIES[324]` to 19 in the committed roll.py.

## Validator result

I ran `scripts/validate-backlog-receipts.sh docs/backlog.md --efficiency-only --root <clone> --base origin/main` against my copy, with `AI_DLC_PROJECT_ROOT` set to the clone. The output named clone paths, confirming my copy was read. I did not run the full pre-push invocation (receipt checkouts, `--traced-removal`).

- **Baseline.** The unmodified ledger gives `OK ... 36 entries, 0 in the efficiency close population`.
- **Appended as PARTIAL.** Six of seven give OK, exit 0, with the paragraph appended and no LANDED stamp. This is only a population-0 pass: it shows the line is accepted, not that E1 judged it.
- **BL-1189 as PARTIAL.** It exits 1 on `CITE1 CITE-STALE-LINE BL-1189 docs/backlog.md:4150`. The existing text cites `core/scripts/gate_run.py:476-479` for "extension checks: judgment rows, never a script row", and the phrase is now at line 481. Any edit to BL-1189 must re-cite it. This also blocks the other owner's INTEGRATION edit.
- **Stamped test.** I added a LANDED stamp, a `Verdict:` line and the paragraph before the `Step:` line. That exercises E1 and E2.

| Entry | Variant | Result |
|---|---|---|
| BL-1174, BL-1168, BL-1255 (Verdict fell) | as drafted | OK, exit 0, "1 in the efficiency close population" |
| BL-1167, BL-1189, BL-1190, BL-1175 (did-not-fall verdict) | as drafted | Stop at NO-VALUE-CITATION. This is expected: those entries do not close, and every earlier arm (SHAPE, NO-SCRIPT, NO-FIGURES, NO-TOKENS, direction) passed. |
| all seven | script paths removed | NO-SCRIPT |
| all seven | "token-equivalent" removed | SHAPE |
| all seven | before/after and "x to y" removed | NO-FIGURES |
| BL-1174 | outcome sentence replaced | NO-OUTCOME |

The first runs also fired as expected on my own defects. A missing "N M tokens" phrase gave NO-TOKENS on BL-1174, BL-1190 and BL-1175, and a missing "gap-inclusive" gave SHAPE on BL-1190 and BL-1175. I fixed the drafts and re-ran.

## BL-1174, the extractor clock

**What it is.** A segment clock that charged an out-of-order record twice, so every published sprint-hours figure was overstated. The change made the monotone clock the default and added switches for the other corrections. The intended effect was published hours falling to their true values with no dollar change.

**Before and after, same pin (2026-11-29T22:00:00Z), pipeline bucket:**

| Hours, gap-inclusive | s323 | s324 |
|---|---|---|
| Before: monotone clock off, other switches default | 187.0 | 224.5 (active 64.9, agent wait 84.8, operator wait 74.8) |
| After: corrected instrument (defaults) | 75.4 | 142.2 (active 59.0, agent wait 8.6, operator wait 74.7) |
| All corrections off, monotone on (`outoff`) | 81.6 | 137.0 |

- **Dollars and tokens.** API $1,428 and 6.74B tokens are equal on both clocks. The s324 token-equivalent is PENDING on both, because there is no hosted lead call to price.
- **Pin stability.** s323 reads 75.4 h at pin 2026-11-20T04:20Z and at 2026-11-29T22:00Z. With every correction off it reads 81.6 h at the later pin, which is the 81.5 h the E8 paragraph predicted.
- **Controls.** `out0b.C8MPoG/roll.txt` (all-off, pin 2026-11-20T04:20Z, `ROLL_CACHE_TIER=0`) is `cmp`-identical to `docs/analysis/pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt`. `out0.wNKpUF/roll.txt` (same, without `ROLL_CACHE_TIER=0`) differs on 56 diff lines (28 changed lines, the tiered cache-write price). So action 3's command is the defect, not the extractor, as the lead said.
- **Engine.** This is extractor work in this repo, so no graph engine carries it.
- **Closing.** The done condition is "the outcome reading at the next graph sprint on the corrected instrument", and this reading meets it. The entry lists readers not converted (`lead_time.py` on hand edges and others) as historical, and the lead can keep them as a NOTE. Add `Verdict: pipeline fell` if stamped.

```
Outcome measured: graph s324 on the corrected extractor against the same sprint with only the monotone segment clock switched off (`EXTRACT_MONOTONE_SEGS=0`, every other switch default; its own extraction at the same pin `EXTRACT_WIN_END=2026-11-29T22:00:00Z`, run in the same session), pipeline bucket, 19 stories; this is extractor work in this repo, so no graph engine carries it. Hours, gap-inclusive: s324 before 224.5 h (active 64.9 h, agent wait 84.8 h, operator wait 74.8 h), after 142.2 h (active 59.0 h, agent wait 8.6 h, operator wait 74.7 h); s323 before 187.0 h, after 75.4 h (20.3 h operator wait, 8.9 h agent wait). Lead active 64.9 h to 59.0 h; subagent-hours 92 h on both clocks; 6.74B tokens on both clocks, API $1,428 (lead $0, subagent $1,428) on both, and the s324 token-equivalent is PENDING on both (no hosted lead call to price from), so the clock moved hours only. Pin stability: s323 reads 75.4 h at pin 2026-11-20T04:20:00Z and at 2026-11-29T22:00:00Z on the corrected instrument, and 81.6 h at the later pin with every correction off (the 81.5 h the E8 paragraph predicted), so a corrected sprint total no longer moves with the pin. Controls: the all-off chain at pin 2026-11-20T04:20:00Z with `ROLL_CACHE_TIER=0` gives a `roll.txt` `cmp`-identical to `docs/analysis/pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt`; the same chain without `ROLL_CACHE_TIER=0` differs on 56 diff lines (28 changed lines, the tiered cache-write price), which is a defect of the runbook's action 3 control command and not of the extractor. Measured by `docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py` over `extract.py`, `spawns.py` and `analyze.py` output.
```

**Not measured (BL-1174 only).** Every other sprint on the old clock, which is available by re-running the one chain per sprint. The `lead_time.py` hand-edge variant at s324, which is available.

[PART 1 of 3 — ask for the next part]

<!-- message to team-lead 2026-11-29T22:49:18.663Z -->

outcome-c done (BL-1167/1168/1174/1175/1189/1190/1255). Scratch: /private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3 (outcome-BL-<id>.txt = paragraphs; README.txt).
Verdicts: 1174 as intended (s324 old clock 224.5 h -> 142.2 h corrected; $/tokens equal; s323 187.0 -> 75.4; controls verified: out0b cmp-identical, out0 differs 56 lines) - can close. 1168 as intended for validate-spawn-ledger (35.0 -> 7.0 s/call, all s324 post-fix); wait-for-deliverable 8.0 s unchanged by design; pytest 0 calls - done condition met. 1255 no move gains, shard a 555 -> 109 s, 1 of 100 s324 push outputs dispatched it - close on 2nd branch. 1167 partly: median hook push 163 -> 81 s, layer entries 32 -> 20 s since 0.1265.0, but 35 pushes vs 8. 1189 partly: lead calls 2770 -> 1251, sub $214.5 -> 141.0, elapsed 18.1 -> 24.7 (own session 17.3), operator wait 5.45 -> 12.4 h. 1190: per update session better vs s322/s323 (1.02 -> 0.57 h), sprint total worse 8.12 -> 18.68 h (8 -> 33 sessions). 1175: planning none: 47.3 h elapsed, 24.4 less op wait (lowest), sub $/story flat.
BLOCKER-ish: editing BL-1189 trips CITE1 CITE-STALE-LINE at backlog.md:4150 (gate_run.py:476-479 phrase now at 481); the other BL-1189 owner will hit it. Validator (--efficiency-only on a scratch clone at 70c7de7bb) accepts all drafts; malformed variants fire. Scratch scripts should be committed under docs/analysis/pipeline-efficiency-s324-outcomes-b273/scripts/; roll.py STORIES needs 324:19. Control gap: wait-for-deliverable s322 reads 478 calls vs entry 502.

<!-- reply 2026-11-29T22:49:54.981Z -->

I took the `Outcome measured:` reading on s324 for all seven entries and drafted a paragraph for each. Each paragraph passed the validator when stamped LANDED, except the four whose verdict is "did not fall", which stop at NO-VALUE-CITATION, as expected for entries that do not close.

Part 1 of the earlier reply has already been sent. It covers the summary, the method, the validator result and the full BL-1174 table and paragraph. Everything below completes the findings, so this reply is self-contained.

## Verdicts

| Entry | Verdict |
|---|---|
| BL-1174, extractor clock | Effect as intended. It can close on its done condition. |
| BL-1168, three subagent scripts | As intended for the fixed script. The done condition is met. |
| BL-1255, ledger-reverify shards | No move gains. It can close on the done condition's second branch. |
| BL-1167, lead push | Partly. It stays PARTIAL. |
| BL-1189, late steps | Partly. It stays PARTIAL; the lead decides. |
| BL-1190, update flow | Per session partly better, at sprint level worse. It stays PARTIAL. |
| BL-1175, planning | No effect. It stays open. |

## Before and after, per entry

**BL-1167, hook-running pipeline `git push`.** I counted foreground, non-errored pushes of at least 20 s in lead pipeline sessions.

| | s323 | s324 | s324 from 0.1265.0 |
|---|---|---|---|
| Pushes | 8 | 35 | 10 |
| Median | 163 s | 81 s | 71 s |
| Maximum | 453 s | 344 s | 108 s |
| Total | 1,514 s | 3,960 s (1.10 h) | 768 s |

- On 0.1263.0 or earlier, s324 had 25 pushes at median 90 s.
- The pool-concurrent hook has been installed since 0.1170.0, and item (d) arrived as 0.1265.0.
- From 40 recovered s324 push outputs, the `layer entries` step median is 32 s over 30 pushes before 0.1265.0 and 20 s over 10 pushes after. Its maximum went from 107 s to 34 s.
- Update pushes (6 recovered): fixture-suite median 316 s, maximum 556 s. The batch-268 reading was median 128 s over 9.
- Subagents made 0 pushes; the control found 104 lead pushes in the same file.
- Items (a), (b) and (c) are not discharged.

**BL-1168, three scripts (subagent seat).**

| | s322 | s323 | s324 |
|---|---|---|---|
| `validate-spawn-ledger.sh` | 35.0 s a call, 35 calls, 0.34 h | 48.4 s, 0.93 h | 7.0 s, 69 calls, 0.13 h |
| `wait-for-deliverable.sh` | 3.8 s on my count (6.5 s recorded) | 33.6 s | 8.0 s, 1,418 calls, 3.15 h |
| `test-pytest-admission.sh` | 51 calls | 0 | 0 |

- Every s324 call ran on 0.1195.0 or later, so the whole sprint is post-fix.
- Waiting is 88.6% of `wait-for-deliverable.sh`'s seconds in s324 (97.5% in s323). It is left unchanged by design, because the checking share refuses.

**BL-1255, shard a (`ledger-reverify`).** Loaded cost fell from 555 s to 109 s. Shard b went 108 s to 106 s and shard c 60 s to 37 s. The longest plain unit is `reconcile-pull-driver` at 322 s, so shard a is the floor of no suite. One push of 100 recovered s324 push outputs dispatched shard a: the `/ai-dlc-update` session 40bd16ae push, whose fixture-suite step read 344 s. In s323 the figure is 0 of 9, but its control (`ledger-reverify-unfalsifiable`) also read 0 there, so that zero shows only the skip.

**BL-1189, three late steps with their gates.**

| | s323 | s324 |
|---|---|---|
| Elapsed | 18.12 h | 24.67 h |
| Lead active | 11.08 h | 4.34 h |
| Lead calls | 2,770 | 1,251 |
| Subagent dollars (5-minute cache-write rate) | $214.5 | $141.0 |
| Tokens | 943.7M | 621.6M |

- Elapsed as labelled includes 7.39 h of segments outside the 2026-11-29 session (a 6.04 h operator wait on 2026-11-20 and a 0.78 h one on 2026-11-21, among others). Inside that one session it is 17.28 h.
- Operator wait inside the steps was 5.45 h in s323 and 12.4 h in the s324 session.
- Per step, before then after:
  - sprint review: 9.92 h, 957 lead calls, $178.5 to 8.91 h, 265, $101.6;
  - deploy-validate: 4.99 h, 1,170, $16.2 to 6.15 h, 590, $31.0;
  - retro: 3.22 h, 643, $19.8 to 9.61 h, 396, $8.4.
- The shipped scripts ran in s324 and in no s322 or s323 call: `sprint-integration-check.sh` 41 calls, `check-sprint-review-verdicts.sh` 68, `sprint-review-seats.sh` 3, `deploy-validate-run.sh` 10, `retro-open.sh` 4, `retro-close.sh` 16 (4 errored) and `gate-run.sh` 172 (26 errored).

**BL-1190, update sessions.** I used the all-corrections-off instrument, which reproduces the baseline exactly (4.72, 5.92 and 8.12 h; 881, 1,317 and 1,751 lead calls; 4, 11 and 8 spawns).

| | s321 | s322 | s323 | s324 |
|---|---|---|---|---|
| Update sessions | 13 | 8 | 8 | 33 |
| Lead active (sprint) | 4.72 h | 5.92 h | 8.12 h | 18.68 h |
| Lead active per session | 0.36 h | 0.74 h | 1.02 h | 0.57 h |
| Lead calls per session | 68 | 165 | 219 | 143 |
| Compactions per session | 0.15 | 1.25 | 2.00 | 0.27 |
| Questions per session | 0.85 | 1.38 | 1.38 | 0.58 |

- s324 sprint-level: elapsed 16.42 h to 38.99 h, 272.4M tokens to 858.1M, 8 spawns at $2.05 to 21 spawns at $7.39, and 4,727 lead calls (1,751 in s323).
- `pull.sh` ran in 29 of the 33 update lead sessions (419 calls that did not error). Four of the 37 s324 reconcile PRs ran before the driver arrived in 0.1191.0. The operator kept the pull pace, as the entry records.

**BL-1175, planning.**

| | s321 | s322 | s323 | s324 |
|---|---|---|---|---|
| Elapsed | 40.8 h | 36.9 h | 39.6 h | 47.3 h |
| Less operator wait | 36.8 h | 30.0 h | 27.0 h | 24.4 h |
| Operator wait | 4.0 h | 6.9 h | 12.5 h | 23.0 h |
| Subagent API dollars | $995 | $651 | $742 | $771 |
| Lead calls | 2,729 | 4,287 | 4,623 | 5,997 |

- Subagent dollars per story: $39.8, $81.4, $41.2 and $40.6.
- Item 6 on s324: 23 adversarial pass files, 6 of them first passes, so 17 later passes (28 over s321 to s323). Of the 23, 14 carry `findings_major_repair_introduced`, and 4 passes subtracted 7 MAJORs from NOT_MET. Five of the 23 carry the era token.
- Items 3, 4 and 22 to 26 cannot be separated on s324: one reading covers four steps. Item 15's in-process merge (0.1279.0) reached graph after planning ended, so it is not measured.

## The paragraphs

BL-1174 is verbatim in Part 1 and in `outcome-BL-1174.txt`. For the other six, read the file; each is a single line, ready to append, and the text is identical to the draft the validator ran. `Verdict:` lines to add only if the lead stamps an entry LANDED:
- `Verdict: pipeline fell` for BL-1174, BL-1168 and BL-1255.
- `Verdict: pipeline did not fall` for BL-1167, BL-1189 and BL-1190.
- BL-1175 stays open.

## Findings by tier

- **DEFECT, BL-1189.** Any edit to BL-1189 fails the `CITE1` check (`CITE-STALE-LINE`). The existing text at `docs/backlog.md:4150` cites `core/scripts/gate_run.py:476-479` for "extension checks: judgment rows, never a script row", and the phrase is now at line 481. The other owner editing its INTEGRATION item will hit this, and appending my paragraph alone triggers it.
- **DEFECT, runbook.** Action 3's control command omits `ROLL_CACHE_TIER=0`. With it, the all-off chain's `roll.txt` is `cmp`-identical to `roll.monotone-clock.txt`. Without it, it differs on 56 diff lines (28 changed lines). I verified both runs, and the extractor is not at fault.
- **NOTE.** `roll.py` has no `STORIES[324]`. I used a scratch copy with 19 and recommend committing that change.
- **NOTE.** The s322 control for `wait-for-deliverable.sh` reads 478 calls at 3.8 s against the entry's 502 at 6.5 s. `test-pytest-admission.sh` reads 51 against 53. `validate-spawn-ledger.sh` reproduces exactly (35 calls at 35.0 s). The gap is unreconciled; I kept the entry's recorded baselines for those two.
- **NOTE.** BL-1189's retro elapsed of 9.61 h includes a 6.04 h segment from 2026-11-20 (session 64926214) that the extractor labels with that step. The s324 session's own retro is 3.36 h.

## Commands and scripts

Everything is in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3`, and `README.txt` there names each script. The commands behind the main figures:

- **Roll-up figures.** `mkroll.sh` makes `roll_scratch.py` (roll.py with `STORIES[324]=19`) and writes `seats324.txt` and `roll324.txt`. Control: `roll324.txt` equals `out.efQCR6/roll.txt` except the s324 TOTAL line's per-story suffix.
- **Push, script and update figures.** `collect.py` and `collect2.py` produce `calls.jsonl` and `calls2.jsonl`. `an1.py`, `an2.py`, `an3.py`, `steps_push.py` and `steps_push2.py` analyse them. `pulls.sh`, `pulls2.sh`, `upd.py` and `upd2.py` cover pull counts and update sessions.
- **Late steps, planning, graph and BL-1255.** `late.py`, `late2.py`, `groups.py`, `plan.py`, `plan2.py`, `g1.sh`, `g2.sh` and `rv.sh`.
- **Old-clock run.** `oldclock.sh` made `oldclock-out.pUXxXT`.
- **Validator.** `mkclone.sh` made a `git clone --local` in the scratch directory, checked out at 70c7de7bb, with `origin/main` set to that sha in the clone only. `harness.py`, `harness_p.py`, `runall.sh`, `runsub.sh` and `runp.sh` build the variants. Results are in `val-all.txt`, `val-sub2.txt`, `val-sub3.txt` and `val-p.txt`. I ran the efficiency and `CITE1` arms of `scripts/validate-backlog-receipts.sh` (`--efficiency-only`) with `AI_DLC_PROJECT_ROOT` set to the clone, not the full pre-push invocation.
- **Committing the scripts.** The paragraphs name scratch scripts under `docs/analysis/pipeline-efficiency-s324-outcomes-b273/scripts/` (`collect.py`, `an1.py`, `an3.py`, `steps_push.py`, `rv.sh`, `upd.py`, `upd2.py`, `pulls.sh`, `groups.py`, `late.py`, `plan.py`, `g2.sh`). The lead has to commit them there, because the validator checks that the named script exists, and they carry scratchpad-absolute paths inside. I put copies in the clone to test.

## Not measured, and whether it was available

- **Other sprints on the old clock (BL-1174).** Available: one extraction chain per sprint. Not taken.
- **Per-script seconds saved (BL-1189).** BL-1189's items 7 to 11 separately, item 4's Check 1 refusals and the per-script seconds saved were not measured. Available from the transcripts.
- **Hook step attribution by push (BL-1167).** Seconds per hook step for every s324 push exist for only 46 of the pushes (40 pipeline, 6 update), because the other outputs are unrecoverable. Update-push hook shares per pull were not attributed.
- **Per-item shares inside BL-1175.** Item 27 (commits per planning round) and the joinable share of item 6's ceiling were not read. Both are available from graph git. Per-item shares inside the four planning steps cannot be separated from one reading.
- **Hosted-lead dollars in s324.** The lead ran local models, so the token-equivalent is PENDING for BL-1175, BL-1189 and BL-1190. Not available.
- **BL-1255.** Per-unit shard seconds are not printed by any push, which is not available. Whether the 555 s to 109 s fall came from other changes is not established.
- **BL-1190.** The 0.1191.0 engine's effect on the four earlier pulls alone was not isolated. The same-definition pull count in the s323 window (12 reconcile PRs) differs from the entry's 8; I used the update-session count, which reproduces the baseline's 13, 8 and 8.
- **Full pre-push validator.** Not run. It is heavy, and the efficiency arms and `CITE1` were.

Files are in `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3`:
- `outcome-BL-1167.txt`
- `outcome-BL-1168.txt`
- `outcome-BL-1174.txt`
- `outcome-BL-1175.txt`
- `outcome-BL-1189.txt`
- `outcome-BL-1190.txt`
- `outcome-BL-1255.txt`
- `README.txt`
