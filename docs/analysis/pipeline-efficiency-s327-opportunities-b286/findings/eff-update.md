<!-- reply 2026-12-23T06:43:46.827Z -->

**Plain-language summary**

- s327 has spent about 9.2 hours (first command to merged update PR) on nine engine pulls, and 7.6 of them fell on Dec 22-23. On those two days pull work took about 59% of in-session time and the sprint about 41%.
- A pull costs roughly 35-45 minutes however little it delivers. One pull shipped nothing to graph and still took 44 minutes.
- No pipeline step ran between the seven Dec 22-23 pulls, so every intermediate version went unused. One pull before resuming would likely have done the same job.
- About 80% of pull time is scripts running: apply, then delivery with graph's pre-push test suite. Six of the nine pulls first ran a full apply that refused and wrote nothing.
- s327 filed 14 engine-defect reports. 13 are fixed. The worst killed a stories review round and left a question waiting about 25 hours for the operator.

**Population and method**

- Pulls: 9 `/ai-dlc-update` sessions. Dec 13: `3b0d6a60`, `fd75c98a`. Dec 22-23: `a7434904`, `5887f9ab`, `5f81c28a`, `27964268`, `7b562f0e`, `81b2c807`, `6611cc51`.
- A pull's window runs from its `/ai-dlc-update` command to the merge of its reconcile PR. Work after the merge is excluded.
- The authoritative script is `fix.py` (output `fix.out`).
- Hosted dollars are list price at the 1-hour / 5-minute cache-write rates. Local-model calls (`qwen`, `deepseek`) are priced token-equivalent at Sonnet rates and listed separately.

## Q1. Totals

| Measure | s327 |
|---|---|
| Pull time, command to merge | 552 min (9.2 h): Dec 13 98 min, Dec 22-23 453 min |
| Lead-active minutes (whole sessions, `segs`) | about 200 (3.3 h) |
| Executed lead calls | 864 (96 per pull) |
| Hosted dollars | $11.9 / $9.9 |
| Local token-equivalent | $12.9, plus one $0.27 subagent |

**Share of Dec 22-23**

- The two sprint sessions (`41f7cec6`, `e295338f`) total 320 min (5.3 h).
- Pulls are 453 min, or 59% against the sprint. With post-merge work in the update sessions (push-candidate filing, an extension follow-up PR #1443, a review) it is about 63%.

**Against earlier figures**

| Measure | Before | s327 |
|---|---|---|
| Lead hours of pulls a sprint | 4.72 / 5.92 / 8.12 (BL-1190), 9.9 (s325/s326) | 3.3 (partial sprint) |
| Active minutes per pull | 37 | 22 |
| Calls per pull | 180 | 96 |
| Apply runs per pull | 2.6 | 1.7 (15 over 9) |
| Operator questions | 1 in 16 pulls | 0 |
| Dry runs | 2 in 16 | 0 |

- **DEFER:** the self-update gate deferred in 7 of 9 pulls. One ran a self-update and one had nothing to self-update.
- **Spawns:** one classify or adjudication agent on Dec 13, none on Dec 22-23.
- **Adjudication rows:** the driver renders the decisions rows (84 rows, no FALLBACK line in any session). The model still reads each entry and writes every verdict into the register.
- **BL-1190:** items 1-5, 7a and 7c are built. 7b, 7d and 7e are marked deferred.

## Q2. Fixed cost versus size

| Pull | Releases | Shipping files / non-fixture (ai-dlc diff) | Minutes | Apply runs (min) |
|---|---|---|---|---|
| 1342 to 1348 | 6 | 166 / 62 | 44 | 1.4 + 6.9 |
| 1348 to 1350 | 2 | 70 / 39 | 54 | 6.6 + 12.3 |
| 1350 to 1351 | 1 | 18 / 7 | 77 | 8.3 + 16.8 |
| 1351 to 1354 | 3 | 106 / 28 | 133 | 25.4 + 71.0 |
| 1354 to 1359 | 5 | 104 / 22 | 65 | 10.3 + 14.1 |
| 1359 to 1362 | 3 | 143 / 53 | 36 | 3.7 + 11.1 |
| 1362 to 1364 (2 PRs) | 2 | 56 / 29 | 55 | 18.3 |
| 1364 to 1365 | 1 | 5 / 2 | 43 | 9.5 |
| 1365 to 1365 | 0 | 0 | 44 | 16.5 |

- **Time does not track size.** The empty pull took as long as a 166-file pull.
- **The fixed part** is the gate, one apply (9-18 min), delivery with graph's pre-push suite (1.5-32 min), a typed merge approval, and model time.
- **Summed over nine pulls:** apply about 232 min, delivery about 150, self-update push 15.
- **Premise corrections:** there were seven Dec 22-23 pulls, not six. By UTC author date, 10 releases are dated Dec 22, and 0.1351 to 0.1368 span Dec 22 17:38Z to Dec 23 05:51Z.
- **One pull instead of seven (UPPER BOUND):** single pulls ran 36-133 min, against 453 for the seven. That saves 5.3-7.0 h elapsed, about 2 h lead-active, and about $12 hosted plus $3 token-equivalent.
  - The range 1350 to 1365 is 348 shipping files, 102 non-fixture, which is larger than any observed pull. The single-pull figure is therefore an estimate.

## Q3. Why two commits, self-update, and same-version pulls

- **Two reconcile commits per pull** are the branch tip plus its squash merge, both visible only because the log was read with `--all`. They share a parent and cost nothing.
- **The self-update commits** (`cecd47e51`, `a2ea5855c`) are SKILL step 2 landing machinery on its own cycle, PR #1446 before #1447 (`SKILL.md:348`). That cost 15.1 min of extra push.
- **0.1365.0 to 0.1365.0 (DEFECT, avoidable):** upstream moved by `7892ad81` (BL-1363) without bumping VERSION. All three changed core files belong to `.dist-only` fixtures.
  - The pull still ran a 16.5 min apply and merged PR #1449, which changed only the stamp and records.
  - Fix: stop at resolve when no shippable path changed (`reconcile/pull.sh:163`, `pl_resolve`). Saves 44 min and about $1.7 token-equivalent per occurrence (UPPER BOUND).

## Q4. What needs the lead model

| Step (`SKILL.md`) | Scripted or judgment |
|---|---|
| 1 resolve (`:227`) | Script; model only invokes it |
| 2 gate and self-update (`:348`) | Gate is script; branch, commit, push, PR, merge and re-invoke are mechanical but hand-chained |
| 3 detect (`:713`) | Script |
| 3f ledger close (`:750`) | Judgment (confirming a fix upstream) |
| 4 classify (`:896`) | Judgment, only when needed; 0 agents on Dec 22-23 |
| 6-7 isolate and apply (`:933`, `:966`) | Script, then judgment rows: layer verdicts, override re-adoption, settings and derivation rows |
| finish and post-write gates | Script |
| 8 deliver (`:1284`) | Script; merge needs a typed operator message, then `gh pr merge` and the return procedure |

- **Time split:** commands were in flight for about 455 of 552 min (82%). That includes 10 min of detached hard-blockers in `81b2c807`. Model time and operator wait together are about 97 min.
- **Per-step lead minutes:** not separable.

**DEFECT: the refused first apply.** All six two-apply pulls refused first on missing layer adjudications and wrote nothing.

- Narrated counts: 21 entries, 18 (plus one override drift), 1, 6, 9 and 7.
- Those first runs took 55.7 min together (UPPER BOUND saving, about 6 min a pull). Dollars are near zero because the lead idles.
- This is the same cause s324 recorded as 86 refused minutes (design `Q5-7d.md`).
- Fix: list the missing adjudications before the expensive render, in `pl_apply` (`pull.sh:1009`). The lister already exists (`pull.sh:1607`).

**DEFECT: detector reuse shows no sign of firing.**

- 0.1305.0 added reuse of a refused round's detector results (`PL_SEED` in `pl_apply`).
- Neither surviving second-apply output (`a7434904`, `27964268`) prints `PULL seed:`, and both pulls had refused on their first round. Those first outputs show `HARD` rows, so the search can match.
- The other first-apply outputs were overwritten.

**Verdicts.** All 84 register verdicts in this window were still-additive. The full register holds 1,759 still-additive, 29 contradicts-core and 22 retire, so blanket auto-approval is not safe. Any auto rule must first flag all 51 historical exceptions.

**Merge approval.** `SKILL.md:1436-1442` requires a typed message and forbids an invocation argument.

- It may be typed any time after the pull starts, and several times it was.
- Where it came late, the waits were 12.6, 17.1 and 2.2 min.
- Saving about 32 min (UPPER BOUND) by typing it at the start, with no engine change.

**Smallest flow.** One program runs resolve, gate, self-update, apply, finish, gates and deliver, then merges if approval was typed. It stops only for a listed adjudication, conflict or question. The upper bound on lead-active time saved is about 2-2.5 h per nine pulls, within a pull-window lead cost of about $25 (mixed hosted and equivalent).

## Q5. Did pulls disturb the stories series?

No round was re-run and no record re-derived because of a pull.

- The Dec 13 pulls ended before the first s327 sprint session.
- The Dec 22 pulls began after the last one ended (16:37Z), and none ran again before the pin.
- No pull commit touches `planning-artifacts/s327` (0 files in each of 10 commits; the control, the version stamp, matches once in each).
- `8e0d9440e`, `72f118fd3` and `f8a4ae15b` did change `owed-derivations.tsv` (4, 1 and 1 matching paths), as did `59be15db6` on Dec 13 (9).
- The effect on resume is not yet observable: the stories series will continue on a newer engine.

## Push-candidate filing and engine-defect tax

- **Count:** 14 distinct `PC-S327-*` entries. One is live (`VALIDATOR-QUOTE-BLIND…`) and 13 are archived as adopted.
- **Filing cost:** 12 were filed from sprint sessions. Ledger-touching episodes total at most about 97 min elapsed, with 145 calls naming the ledger or an id (UPPER BOUND, since other work overlapped).
- **Diagnosis, workaround and filing together:** at most about 3.3 h, summed from the windows below. These are read from lead narration and ledger entries, so each is an upper bound.

| # | Defect | Minutes (upper bound) | Redone | Fixed in |
|---|---|---|---|---|
| 1 | Cross-dir merge refusal | about 59 to the question, then about 25 h operator wait overnight | Stories p2 (15 reviewers, $27.7) discarded; p3 run instead | 0.1351.0 |
| 2 | Keep-sections lane join | 36 | Lane entries re-worded ($2.6 remediators) | 0.1354.0 |
| 3 | Serial opener position | 36 | Fan-in block repaired | 0.1354.0 |
| 4 | Cap deny demands a sha of bytes that do not exist | 17 | Placeholder record | 0.1354.0 |
| 5 | In-flight row regex | 10 | Killed agent resumed | 0.1351.0 |
| 6 | Brief generator refuses the subject axis | 10 | Briefs by hand | 0.1351.0 |
| 7 | Quote-blind metacharacter ban (in a pull session) | about 25, plus 36 operator wait | None | Not fixed at the pin |
| 8 | Spec-join shorthand | 8 | Restatement entry | 0.1351.0 |
| 9 | Serial round with all lanes empty | 8 | Fan-in-only round | 0.1354.0 |
| 10 | Carry-over UNBADGED clause | 6 | None | 0.1351.0 |

- **Smaller:** focus-file series glob (5 min, guard failed open silently, fixed 0.1354.0), gate idempotence (3 min, 0.1351.0), unquoted heading in briefs (1 min, 0.1351.0).
- **The fourteenth,** the pull ask-ledger replay, was fixed in 0.1361.0. BL-1355 item 8 is still open.
- **Downstream of #1 (inference from the ask text):** the dead p2 appears to have used a pass number. The next run was p3, already at the cap, which led into the cap handling behind #4. I have not put minutes on that.

## Minor steps

Population: the 15 s327 sessions and their subagents, pinned. Sizes are bytes at 0.1350.0, then 0.1368.0. Positive control: `stories-test-strategy` was read in 3 sessions.

| Step | Ran in s327 | Bytes | Batch 285/286 change |
|---|---|---|---|
| `artifact-consolidation` | No (0) | 11,215, 11,215 | 0.1349.0 |
| `bug-investigation` | No (0) | 18,625, 21,527 | 0.1348.0, 0.1349.0, 0.1352.0 |
| `codebase-inventory` | No (0) | 3,444 same | none |
| `deep-codebase-analysis` | No (0) | 3,674 same | none |
| `doc-reconciliation` | No (0) | 2,860 same | none |
| `doc-repair-backfill` | No (0) | 3,033 same | none |
| `discovery` | Not as a step; one read, apparently by a subagent in the carry-over authoring chain | 16,291 same | none |
| `research-requirements` | No (0) | 8,827 same | none |
| `ui-direction` | No (0) | 3,749 same | none |

- **`bug-investigation` fixed path: fixed** in 0.1352.0. Every path now carries `<bug-slug>` (`:20-67`, `:152-214`).
- None of these can be judged for value from s327.

## Instrument defect (DEFECT)

`segs.op_wait` books a gap as operator wait whenever a human message ends it, including "eta?" typed while apply was running. In `5887f9ab` it shows 80.9 min of operator wait, but commands were in flight for all but about 2 of 133 min. Do not use its 213-min operator total for pulls.

## Not measured, and whether it was available

- **Which detector inside apply takes the time** (up to 71 min in one run): no per-detector timing is recorded. Adding a timing line per detector would supply it.
- **Delivery's split between the suite and git or PR work:** not separated.
- **One full-range pull:** not run, so the counterfactual is an estimate.
- **Lead-active minutes trimmed to the pull window:** not done. The 200 min is whole-session.
- **Why `5887f9ab`'s second apply took 71 min:** not established.
- **Diagnosis minutes per defect:** read from narration, not instrumented.

Scripts and tables are in `/private/tmp/claude-501/s/993211726063/scratchpad/eff-update.SEq3PL/`, indexed by its `README.txt`.
