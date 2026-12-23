<!-- reply 2026-12-23T06:36:55.391Z -->

**Summary for the operator**
- Architecture in sprint 327 took 6.1 hours with no operator wait; sprint 325 took 14.7 hours, 8.5 of them waiting. Spawn cost was about the same ($171 against $178). The Check 29 loop did not recur.
- **New defect, still present at 0.1368.0:** a derived command containing `''` (as in `grep -c ''`) makes the gate script hash the whole project, including `.git` and `node_modules`. Each verdict merge then takes about 8 minutes, and one merge was refused.
- The "re-judge only what failed" option (4b) has carried nothing, and it is what pays that cost.
- The 36-seat party round earned its cost: 106 issues that were repaired came from one seat only.
- Running the validators at the step that writes the record is only partly built.

Scripts are in `/private/tmp/claude-501/s/993211726063/scratchpad/arch.HNFePr/` (`README.txt` lists them). Some figures came from inline Python that was not saved.

My one advisor call returned instructions meant for the lead's session (a roll-call reply to a socket). I did not act on them.

## BLOCKER: the gate merge hashes the whole repository

- **Cause.** `core/scripts/gate_adjudication.py:1365-1374` (`_derived_operands`) treats every command token that is not an option and names a directory as something to walk. An empty token joins to the project root.
- **Probe on the 0.1368.0 file** (`probe.py`, scratch tree): `grep -c '' a.md` returns `a.md` and `sub/other.bin`; the control `grep -c 'x' a.md` returns only `a.md`.
- **Corpus.** Markdown under graph's `_bmad-output` and `docs` holds 74,334 derived command lines, with 240 `''` tokens and 203 `.` tokens.
- **Effect.** The three `merge-subjects.tsv` files are 115 to 118 MB.
  - In the 20261215 pass: 902,060 rows, 225,515 unique paths for each of checks 1, 20, 27 and 29, 241,532 `node_modules` rows and 195,200 `.git/objects` rows.
  - The tree now holds 222,685 files, 8.25 GB.
- **Time, from the lead transcripts and file mtimes:**

| Operation | Window (UTC) | Minutes |
|---|---|---|
| Merge, refused | Dec 13 12:25:27 to 12:33:31 | 8 |
| Debugging the refusal | 12:33:31 to 12:38:37 | 5 |
| Merge | 12:38:37 to 12:46:45 | 8.1 |
| Merge | 12:56:04 to 13:04:14 | 8.2 |
| Merge | Dec 15 20:54:15 to 21:02:36 | 8.4 |
| Subjects wait before dispatch | Dec 13 12:16:18 to 12:21:59 (includes brief rendering) | 5.7 |
| Subjects wait before dispatch | Dec 15 20:37:28 to 20:48:16 | 10.8 |

- **Refusals.** Both refusals were `CARRY-UNREADABLE` on a temporary file: `.gate-pending/*.advisor` in one, `.pipeline-snapshot.md.candidate.7512` in the other.
- **4b carried nothing.** There is no `carry.tsv` for any of the three verdicts (control: three verdicts and three merge-subjects files exist). No `.subjects.tsv` was ever written, so the plan at 20:49 printed `CARRY-SUBJECTS-UNATTESTED` for checks 1, 20, 27 and 29 and `NOT-DECLARED` for the other six.
- **Fixing the walk alone probably would not make it carry** (inference, not run). graph's `gate-read-roots.json` includes `_bmad-output/**`, and `carry_exclude` (`enforcement-map.yaml:119`) does not exclude `.wait-beats`, `.subagent-final` or `.gate-pending`, which change between passes.
- **Backlog.** `docs/backlog.md` has 0 lines matching `merge-subjects|derived_operands|CARRY-UNREADABLE` (control: the archive matches). The archived fix shipped in 0.1343.0 addressed a different failure, the argument-length limit.
- **Recommendation: remove the carry path** (subjects, merge-subjects, carry-plan).
  - It has carried 0 checks in s327, and the previous report found 0 of 3.
  - At most 4 of 10 checks are eligible, and a whole adjudication pass costs about $1 and 3 to 6 minutes.
  - Sites: `gate_adjudication.py:1650`, `:1682`, `:1832`, and `carry_by_gate` at `enforcement-map.yaml:126,510,742,783`.
  - If it is kept instead: skip empty and `.` tokens, prune `.git` and `node_modules`, and widen `carry_exclude`.
- **Saving, upper bound** (some lead work overlapped the waits):
  - About 0.8 h across s327's two gates.
  - About 1.3 to 1.6 h over a whole sprint, if the stories and sprint-review gates pay the same.
  - $0 in API spend, since the lead was local. Spawn cost is unchanged.

## Q1: architecture row, like for like (architecture plus its gate)

| Sprint | Elapsed h | Active h | Operator wait h | Compactions | Spawns | $ at 1h / 5m |
|---|---|---|---|---|---|---|
| s324 | 7.29 | 5.31 | 1.11 | 6 | not derived | 205.5 / 171.5 |
| s325 | 14.69 | 5.89 | 8.46 | 10 | 144 | 178.2 / 147.6 |
| s327 | 6.07 | 4.68 | 0.00 | 19 | 120 | 171.4 / 144.6 |

- s327 ran on engine 0.1350.0.
- The previous report's $189.8 / $159.3 for s325 is probably the old sonnet cache-read price; I did not re-run the old pricing.
- **Check 29:** PASS in all three s327 verdicts, 0 FAILs. The same count finds Check 2's one FAIL.
- **What changed in 0.1343.0 to 0.1350.0:**
  - 0.1343.0, large-tree gate adjudication: it ran, but the walk above remains.
  - 0.1349.0, catching SPEC defects earlier: `validate-spec-shape.sh` appears in 25 subagent Bash calls that mention s327. These are attempted calls, not paired with their results.
  - 0.1347.0, the 15 s gate-hold stand-down: not checked.
- **ui-direction did not run.** s327 has no row for it (control: s324 has one, 0.17 h, $1.4). The carry-over route does not reach it. The step is 77 lines, 3,749 bytes. KEEP.

## Q2: every s327 gate pass

The requirements step has **no gate of its own**. `gate-log.md` has two s327 headers, carry-over and architecture, and commit `5d5c028df` says the gate is shared.

| Pass | Script-arm FAILs | Adjudicated | Adjudicator $ (1h) | Time |
|---|---|---|---|---|
| Carry-over 1 (121441Z) | H2 attestation, Check 37 | FAIL: Check 2 (9 of 10 PASS) | 1.04, 2 spawns | 12:04:38 to 12:46:45, 42 min |
| Carry-over 2 (125123Z) | none | 10 of 10 PASS | 0.80, 2 spawns | 12:51:22 to 13:04:14, 13 min |
| Architecture (203546Z) | 2a, 24.1 (then re-run) | 10 of 10 PASS | 1.48, 2 spawns | 20:18:04 to 21:02:36, 45 min |

- **Whole carry-over gate:** 12:04:38 to 13:16:56, 72 min. The last 13 are close and commit.
- **Whole architecture gate:** 20:05:06 (step closed) to 21:14:20, 69 min:
  - 13 min changelog fixes
  - 7 min finding its place after compaction
  - 8.6 min arms repair
  - 11 min subjects wait
  - 6 min adjudication
  - 8.4 min merge
  - 12 min close and commit
- **Repair between carry-over passes:** one remediator ($0.29, 1.7 min) changed two `OPEN` statuses in `pending.md`.

| FAIL | Would a script at the producing step have caught it? | Built at 0.1368.0? |
|---|---|---|
| Check 2: two entries with status `OPEN` | Yes, `validate-escalation-status-vocabulary` | **No for carry-over** (0 mentions in `carry-over-evaluation.md`). It is in `architecture.md:344`, `requirements.md:415` and stories. |
| 2a: four RESOLVED entries lacked verbatim operator quotes | Yes, `validate-escalation-resolution.sh` | **No** (0 mentions in the four planning step files) |
| 24.1: focus files counted as review passes | It was an engine defect | Fixed in 0.1354.0; no gate has exercised it since |
| Check 37: owed derivations | Yes, `check-owed-derivations.sh` | **No** (0 mentions in those step files) |
| H2: attestation line missing | No, the lead writes it at gate time | not applicable |

`architecture-close.sh` at 0.1350.0 names no validator. **Opportunity:** run 2a and Check 37 at step end, and the vocabulary check at carry-over end. Edit `carry-over-evaluation.md`, `requirements.md:415`, and `architecture.md:344` or `architecture-close.sh`. It would save the 8.6 min arms repair, about 8 min of carry-over arms repair, and one full second pass (13 min plus the repair). That is about 0.5 h per sprint, upper bound, and about $1 of adjudicator and remediator spend.

## Q3 and Q4: carried checks, and what reaches the adjudicator

- **Carried:** 0 in each of the three verdicts (see the BLOCKER).
- **`gates/planning.arms`:**
  - 10 judgment checks to the adjudicator: 1, 2, 3, 4, 7, 16, 1c, 20, 27, 29.
  - 15 script rows, counting check 26 at close.
  - 6 lead rows.
  - The file is unchanged from 0.1350.0 to 0.1368.0.
- **NOTE:** Check 2 is classed as judgment, but the pass-1 verdict is the output of `validate-escalation-status-vocabulary` and `validate-suppression-lifetime`. It is a candidate for a script arm, saving cents.

## Q5: the party round, 36 seats and 173 findings

- **Seats:** architect, dev, pm and tea, each with 8 section seats and 1 cross seat.
- **Cost:** 15:53:03 to 16:02:53 UTC, about 10 min, $52.3 at 1h.

| Role | Model | Cost $ | Findings | Sole repaired issues at MAJOR or above |
|---|---|---|---|---|
| tea | opus | 21.5 | 50 | 25 |
| architect | opus | 21.8 | 43 | 18 |
| dev | sonnet | 4.9 | 35 | 9 |
| pm | sonnet | 4.0 | 45 | 6 |

- **Severity:** 1 CRITICAL, 95 MAJOR, 77 MINOR.
- **Duplicates:** 132 distinct issues, grouped by shared `source:` ids in the part repair records.
- **Changed the document:** 128 of those issues (168 of 173 findings) carry a `repaired` disposition. I did not check each against the diff. `docs/architecture.md` moved +470 / -388 in `245e20e62`.
- **Seat value:** 106 repaired issues came from a single seat, 58 of them MAJOR or above. Only dev-6, dev-7 and tea-7 contributed no sole repaired finding.
- **Against s325:** 33 party spawns, $42.7 (seat count not separately derived).
- **Verdict: KEEP.** Dropping seats that had no sole MAJOR would be fitted to one sprint.
- **Later rounds still found defects:**

| Round | Findings | Spawn $ (1h) | Window including repair (UTC) |
|---|---|---|---|
| Party | 173 | 52.3 seats | 15:53 to 17:05 |
| Elicitation | 41 (1 CRITICAL, 12 MAJOR) | 21.1 | 17:06 to 17:37 |
| p1 | 39 (1 CRITICAL, 19 MAJOR) | p1 and p2 together 38.4 | 17:43 to 18:48 |
| p2 | 18 | (above) | 19:01 to 19:38 |
| p3 | 4 MAJOR, 1 MINOR | not split out | 19:40 to 20:04 |

## Q6: record mechanics before the gate

- **Changelog fixes:** 20:05:06 to 20:18:04, 13 min, including one compaction. Commits:
  - `e5622cf0d`: derivation fences for the counts, 50 lines added.
  - `c9431c6e3`: a one-line timing correction.
  - `5d5c028df` and `4d7525093`: the same two disclosures, written into two changelogs.
- **What demanded it:**
  - The advisor consult at 20:06 cited Rule 31 (`SKILL.md:363`) and said the gate would read the changelog.
  - The disclosures came from a note in the pipeline snapshot.
  - `gate-validation.md` never mentions changelogs (0 lines). The adjudicator did cite the changelog as evidence under checks 1 and 20.
- **Value:** no gate verdict turned on the new fences.
- **Recommendation:** have `architecture-close.sh` write the counts and hash chain itself, keep counts out of the lead's prose, and write each shared disclosure once. Upper bound about 13 min per gated planning step, about 0.4 h per sprint, $0 with a local lead.
- **`1ef601110` is different:** it fixed two real script FAILs. Verbatim operator citation is worth keeping; move it to write time.

## Step structure (parts A and F)

`architecture.md` is 355 lines, 22,268 bytes, with no code blocks. graph has no override for it.

| Part | Line |
|---|---|
| 0 exploration dispatch | :18 |
| 1 context | :49 |
| 2 create or update | :53 |
| 2d invariant guards | :198 |
| 2e field divergence | :227 |
| 3 solutioning gate | :263 |
| 4 validation cycle | :285 |
| 4a index | :326 |
| 5 gate | :346 |

- **Gate files:** `gate-validation.md` is 262,945 bytes and `_gate-procedures.md` 173,174. graph adds four check extensions, 89,413 bytes, of which `gate-validation-domain.md` is 78,718.
- **Whole step:** keep the rounds. Cut the carry path and the hand-written record counts, and move the validators to step end.

## NOTEs

- The post-compaction hook refused 17 of 416 lead calls between 20:05 and 21:14 (27 errors in total).
- The carry-over gate log records two commits that failed after about 9 minutes each (`files were modified by this hook`), attributed there to gitleaks and a stash collision. The hook is graph's own, and I did not verify the cause.

## Not measured, and whether it was available

- I did not read `gate-validation.md`, `_gate-procedures.md`, graph's extensions or `architecture.md` end to end (available). The A-part list comes from headings only.
- Per-part lead minutes and agent-minutes for parts 0 to 3 are not split out (available from the transcripts).
- I did not check overlap between party, elicitation and p1 to p3 findings (available).
- s325 and s324 merge times were not checked for the same walk (partly available).
- 0.1347.0 gate-hold engagement was not checked (available).
- Story-gate and sprint-review costs of the walk are not available for s327; they had not run by the pin.
