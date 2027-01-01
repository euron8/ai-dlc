---
name: gate-validation
description: Autonomous gate validation protocol — referenced by all pipeline steps at phase transitions
---
<!-- STEP_LOADED_TOKEN: gate-validation -->

# Autonomous Gate Validation Protocol

This file is referenced (not loaded as a step) by every pipeline step at
phase transition points. When a step says "run gate validation", execute
this protocol. Every check must PASS. Any failure blocks the gate.

## Gate-type manifest (conditional check loading)

Checks in this file are **sliced by gate type**: a gate loads the
universal core plus only the checks its declared type requires, per the
`GATE_MANIFEST` below.

**Gate-type enum (canonical, co-located per Rule 26).** The invoking step
declares exactly one type when it says "run gate validation
[`<type>`]" (§5.3). Valid types:

`planning` · `story` · `implementation` · `sprint-review` · `retro`

**Deployment / schema / UI applicability is NOT a separate type.** The
schema (Check 10), visual (Check 9) and deployment-evidence (Check 8)
checks are folded into the `implementation` and `retro` slices and
self-skip only via the scope clauses their own bodies carry: Check 10 "no stories modify schema", Check 9 its `is_ui_epic` and UI-path rule, Check 8 "deployment not claimed".
"deployment not claimed" is Check 8's scope clause alone, never Check 9's.
This avoids a combined UI-and-schema sprint being unable to declare two types at once.

**Universal core (always loaded, every gate, every type).** The
`universal` row of the `GATE_MANIFEST` block below **is** the universal
core — it is the single source, and this paragraph deliberately does not
restate the set. These run regardless of gate type and are never sliced
out (§6).

`universal` is NOT a declarable gate type: the enum a gate declares stays
`planning · story · implementation · sprint-review · retro`. The row
names the set every one of them loads FIRST, in addition to its own row.

Prior releases carried the set here as prose and left the manifest to the
other rows. Every consumer of the set then had to hand-copy it, and all
three copies drifted: this paragraph omitted `2a`/`25`, `retro.md`'s
Invariant-3 array omitted `2a`/`25`/`26`, and only `enforcement-map.yaml`
was right. The manifest's own orphan rule below could not see the gap,
because it asks whether a check is claimed by a manifest ROW and the
universal core was not one — so `2a`, `25` and `26` were orphans by the
letter of the rule while being the checks that run at every gate. Making
`universal` a row is what lets that rule, and the two-way resolve in
`retro.md` Invariant 3, read the set instead of re-declaring it.

Check 16 (stub-audit) is universal, not implementation-only: it is keyed
on `changed_files` *content* (any gate whose diff touches a hot-path
file), not on gate phase, so slicing it to one type would drop it on a
planning gate that edits `scripts/*.sh`.

```
<!-- GATE_MANIFEST v1 -->
| Gate type      | Required checks                                                 |
|----------------|-----------------------------------------------------------------|
| universal      | 1, 2, 2a, 2c, 2t, 3, 4, 7, 12, 13, 14, 15, 16, 25, 26, H1, H2, failure |
| planning       | 1c, 17, 20, 20a, 23, 24, 27, 28, 29, 29a, 32, 33, 34, 35, 36, 37        |
| story          | 3a, 3b, 5, 17, 20a, 24, 30, 31                                       |
| implementation | 5, 5j, 6, 8, 9, 10, 11, 11a, 17, 19, 19m, 22, 22r               |
| sprint-review  | 17, 18, 20, 20a, 21                                                      |
| retro          | 8, 9, 17, core-layer-immutability                               |
<!-- GATE_MANIFEST_END -->
```

**Loader contract (Rule 21).** The step invoking gate validation reads
this manifest, resolves the declared gate type, and loads (READ AND
FOLLOW) the `universal` row **plus** every check ID in that type's row.
"Loaded" for `gate-validation.md` means exactly this set present in
context — not the whole file (§5.2). **The spans are emitted, not
derived by hand:** `scripts/ai-dlc/go/ai-dlc record gate-slice --type <type>` prints
one `offset<TAB>limit<TAB>checks` row per contiguous required span;
issue one native `Read` per row. On a post-compaction resume pass
`--done "$(scripts/ai-dlc/go/ai-dlc record checkpoint done --nonce <gate_nonce>)"`
so checks already verdicted at this nonce are not re-read. Each check carries a
`<!-- CHECK_LOADED: <id> -->` anchor directly under its heading; H1
reads the manifest and FAILS the gate if any required check's anchor is
absent from loaded context. A check present in this file but absent from
every manifest row (an orphan) is also an H1 FAIL — the manifest and the
check set must stay in sync. Since `universal` is a row, a check that
runs at every gate is claimed by that row and is not an orphan; there is
no second set to consult, and no way to be claimed by a set the rule
cannot read.

**Extension checks (Rule 27).** An `extensions/checks/` entry that hooks
this file may declare `gate_types:` in its frontmatter — one or more of
the types above, comma-separated. Its checks load at those types exactly
as if their IDs appeared in those rows, and the rows above stay core's.
Read the declaration when you load the layer and merge it into the set
you load for the declared gate type. This is the ONLY way a consumer
registers a check without an `overrides/` entry shadowing this whole
section, which is a shadow that carries the section's entire `base_sha`
drift in order to add one integer to one row.

A check DEFINED in an extension but carrying no
`<!-- CHECK_LOADED: <id> -->` anchor and named by no row — neither core's
nor a `gate_types:` declaration — never loads at any gate. It is not an
orphan (an orphan has an anchor) and it is not a missing id (that needs a
row), so it is invisible to the rule above; `scripts/ai-dlc/go/ai-dlc check gate-manifest`
reports it.

**Correctness rule (do not over-slice).** When a check's firing gate is
uncertain, include its ID in every candidate type's row: over-inclusion
is safe (the check self-skips), under-inclusion silently drops a check a
gate needs.

## Consumer-catalog crosswalk (label the catalog; never join by number)

A consumer's extension check numbers (`extensions/checks/`, Rule 27) are its own
namespace and DO NOT map to this file's numbers. Extensions are **additive**, so at
load time both catalogs render into ONE merged list under the SAME integers: `24` is
this file's adversarial-convergence check *and*, in a consumer, whatever that
consumer numbered 24. **A bare number is not a referent**, and the moment it is
written into a gate log it becomes a permanent one.

**So label the catalog at the point of use** — in the heading the lead reads, and in
the gate-log row `scripts/ai-dlc/go/ai-dlc gate close` writes. The distinction must survive into the durable
record; it cannot rest on the reader recalling this rule at the instant the number is
committed to evidence.

- Core check heading: `### 24. [core] The adversarial cycle CONVERGED (Rule 8).`
- Extension check heading: `### 24. [ext:<id>] Financial-display ground-truth live-verify.`
- Gate-log row id: `[core] 24 — <title>` / `[ext:<id>] 24`

In the heading `<id>` is the extension file's `id:` frontmatter; in the gate-log row it is the file's name without `.md` — the same key `GATE_METRIC v1`
already emits in its `catalog` field (Check 12), so the human render and the machine
record name the catalog identically. **The integer never moves**: `Check 24` ≡
`[ext:x] 24`. The label is added, nothing is renumbered, so existing history maps by
identity and no consumer must renumber on an upstream release.

A check read from `extensions/checks/` belongs to that file's catalog **however its
heading is written** — a consumer that has not yet added the label is still correct,
merely not yet legible. Adding the label is hardening, not a prerequisite.

**Align fire history by title/intent, never by number** — including "catches" counted
from retros and escalations. Resolve a bare `Check N` written before a consumer
adopted the label through that consumer's crosswalk table (`extensions/README.md`),
**not by date**: Check 12 mandates that gate logs are rotated cut-and-paste into
archives, so a git date on a rotated line is the *rotation* date, not the authorship
date. Dating a reference is unsound here; titling it is not.

**Minimum mechanism (Rule 26(c)).** Failure caught: two unrelated checks sharing one
integer in the merged document, so `Check 24: PASSED` in the audit trail has no
referent — and, in the other direction, a consumer check upstream already absorbed
under a *different* number, duplicated forever because the retirement signal joined on
the number. Enforced by `scripts/ai-dlc/go/ai-dlc check layer-entries` (E6: a check extension
that redefines a core check number with a different title is an ERROR) and
by the `layers` detector of `scripts/ai-dlc/go/ai-dlc-update classify`
(`EXTENSION-CHECK-NUMBER-COLLISION` / `EXTENSION-RESTATES-CORE`, both title-joined and
level-triggered, so a duplicate absorbed releases ago still reports). False-positive cost:
an additive extension that hooks a core check by reusing its number and title is reported
as a collision and must be refiled as an override reproducing the section — friction on a
legitimate entry, not data loss. Remove when core and consumer catalogs no longer share a
rendered namespace.

## Validation Checklist

**Gate-adjudication escalation (before the checklist).** The lead never judges these inline;
the `adjudication: llm` checks (read-and-compare judgment) are escalated, once per gate, to a
fresh, independent `gate-adjudicator` context.

SKILL.md Rule 32 touchpoint G1 applies here, before the script arms run.

**Script arms before the adjudicator.** At a planning, story, sprint-review, retro or bug-investigation gate, at gate entry, BEFORE dispatching anything, the lead runs
`scripts/ai-dlc/go/ai-dlc gate arms --gate <gate-id> --sprint <N> --step <the invoking step file's basename> --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`
(`<gate-id>` is the gate type, and `bug-investigation` at the bug-investigation gate, whose gate type is `implementation`; add `--series <path-prefix of the step's adversarial pass series>` for Check 24, which the planning and story gates refuse to run without, once per series Check 24 reads at this gate (each runs as its own invocation of the arm, and any FAIL fails the row), and `--story <story file>` once per story to name fewer than the sprint's stories). It runs the script arm of every check the gate's table in the program declares (a check's EFFECTIVE class at this gate is `adjudication_by_gate[<gate_type>]` when the entry carries it, else `adjudication`, and `scripts/ai-dlc/go/ai-dlc gate check-table` holds the table to that class); a check of class `llm` at this gate is listed `PENDING` and no command runs for it. It prints one `GATE-RESULT <check-id> <PASS|FAIL|SKIP|PENDING> examined=<n or -> evidence=<path:line> <message>` line per check. A `FAIL` there is a **Gate Failure** now (a command that examined nothing is printed as `FAIL`, or as `SKIP` with `reason=<word>` where its row allows that; `examined=-` on a `PASS` means the command gives no count), while no adjudicator is running: the run exits 1, prints a `REMEDY` line per FAIL, mints no nonce and writes no OPEN marker. Exit 0 means it minted `gate_nonce` (`<gate_type>-<UTC>`), wrote the adjudicator worklist `_bmad-output/gate-adjudication/<gate_nonce>.worklist`, recorded one ledger row per script arm and judgment check (judgment rows `PENDING`; no row for 26 or a lead check) and, last, opened the checkpoint as `scripts/ai-dlc/go/ai-dlc record checkpoint open` does; its `ADJUDICATE <worklist> nonce=<n>` line names both. The lead then decides this dispatch's `gate_series_id` (below) and dispatches the adjudicator against the worklist.

When `AI_DLC_SUITE_ADMISSION_PROBE` is declared, run the `gate arms` call in the background: its trunk audit (Check 36) waits its turn in the box's suite queue.

**At a `sprint-review` gate**, before dispatching the adjudicator, run
`scripts/ai-dlc/go/ai-dlc review verdicts` over every review file the sprint's stories and the
sprint adversary cite (Check 1; `--gate 1` for a code-review file, `--gate 2` for a QA file, and a
file cited for both once with each). A `FAIL` line goes to Gate Failure now and is repaired before any shard runs, so
the shards run once.

**Held stories at a `sprint-review` or `retro` gate.** Before dispatching the adjudicator at a `sprint-review` or
`retro` gate, the lead runs `scripts/ai-dlc/go/ai-dlc check held-population` and, for every
`HELD <key> (<e>.<i>)` line it prints, passes `--field held=<key>` to `scripts/ai-dlc/go/ai-dlc round brief dispatch`, which writes a
`held: <key>` line into the adjudicator brief. A story the brief names on a `held: <key>` line is outside the
population of Check 1 and Check 4 at both gates, so no waiver is filed or asked for it. A `HELD-UNRULED` story
stays in both populations. On exit 2 the brief carries no `held:` line and every story stays in. A held-exit
ruling the operator gives is filed as an escalation entry whose heading names `S<N>`, this sprint, carrying an
`Operator authorization:` line that names the story, or a `**Timed decision:**` that releases `HOLD <key>`
(`steps/_dispatch-protocol.md`, "Held stories: the hold line and its findings").

**`scripts/ai-dlc/go/ai-dlc gate transition` runs the arms at implementation gate 3.** Every implementation gate 3 is dispatched for exactly one story (its adjudicator brief carries a `story:` line). The lead runs
`scripts/ai-dlc/go/ai-dlc gate transition <story> 3 -C <worktree> --base <sha> --sprint <N> --story-file <path> --transcript-dir <dir>` (`<N>` the snapshot `sprint_id`, `<path>` the story file's canonical path, `<dir>` the directory the lead's session `transcript_path` sits in, as Check 2a below passes it), which runs the script arms that no row of implementation gate 3's table carries, then `scripts/ai-dlc/go/ai-dlc gate arms --gate implementation-g3` (every script row of that table, the nonce, `scripts/ai-dlc/go/ai-dlc record checkpoint open`, one ledger row per arm and the adjudicator worklist) in one call (see `implementation.md`, "One call per gate transition"); a refusal there is a **Gate Failure** and writes no plan. Implementation gates 1 and 2 run no gate validation: the lead records their plan's `gate-log:` lines and the verdict in the story's gate log (`implementation.md`).

At implementation gate 3, do NOT mint a nonce and do NOT run `open`: `gate_nonce` is the plan's `nonce:` line, because `scripts/ai-dlc/go/ai-dlc gate transition <story> 3 …` already minted it and ran `open`. `scripts/ai-dlc/go/ai-dlc gate arms` already recorded every script row and every judgment row (`PENDING`) at that nonce, so the `record` calls below are the lead's for the rows the plan's `lead-rows:` line (beside `nonce:`) names only, and Check 25 arrives in the plan as `steering-count:` for the lead to compare.
At every gate, then decide this dispatch's `gate_series_id` before the brief is written.

**The series id is decided at dispatch, never from `close`.** Its form is exactly `<gate_type>-<slug>-s<N>-<TS>` for a gate dispatched for exactly one story and exactly `<gate_type>-s<N>-<TS>` for every other gate, with nothing between the fields: `<slug>` is `story` followed by lowercase `[a-z0-9]`, `<N>` is the `sprint_id` line of `_bmad-output/pipeline-snapshot.md` (not `scripts/ai-dlc/go/ai-dlc sprint id`) with no leading zero, and `<TS>` is the series-entry time as `YYYYMMDDTHHMMSSZ`, never later than the nonce of a pass that carries it. `scripts/ai-dlc/go/ai-dlc check adjudication verdict` refuses any other form on a new pass. The field order is load-bearing because the dispatch guard's nonce regex is unanchored and cannot match a timestamp that directly follows `-s<N>-`, so the slug goes before the sprint field and never after it.

**The slug names the one story the gate was dispatched for.** Its only source is the `<story-index>` the lead writes on this gate's adjudicator brief as its `story: <story-index>` line (`_gate-procedures.md` "Gate-adjudication dispatch"): strip any trailing punctuation from the index, lowercase it and write each `.` or `-` as `x`, then prefix `story`, so `4` is `story4`, `4.2a`, `4-2a` and `4.2a.` are all `story4x2a`, `B6` is `storyb6`, and `B-1` is `storybx1`. A gate dispatched over several stories, or over none, carries no `story:` line and no slug, whichever gate number it is.

Find the newest stem in the live `gate-adjudication/` directory (its verdict, else its part set) whose `gate_series_id` is in that exact form for this `gate_type`, this gate's slug (or no slug) and the current `sprint_id`. A stem carrying another slug, another sprint or any other form is not a candidate, and neither is a part set whose parts disagree on the id or lack it. Then apply the first rule that holds:
1. If this dispatch is pass 1 of a **Gate Reset**, the id that reset minted wins.
2. Otherwise, if that candidate did not pass, reuse its id byte-for-byte. A pass whose parts never merged into a verdict counts as not passing. When its ledger `.gate-checkpoint/<its gate_nonce>.tsv` exists and has a `26` row, that row decides, never the verdict's per-check rows: `PASS` passes and any other value does not, because Check 26 passes over a `FAIL` that an in-force suppression covers while the verdict still records that check as `FAIL`. When the ledger is absent or has no `26` row, judge the verdict itself: a verdict with no `FAIL` row passes and one with any `FAIL` row does not, because the ledger is local to the checkout that ran the gate, and treating a pass that cleared Check 26 under a suppression as not passing only continues its series, which cannot hide a stall.
3. Otherwise mint the id in that form with `<TS>` this nonce's timestamp.

With no candidate, rule 3 mints, so a malformed id is never reused, and two stories' gates in flight together never share a series.

Whether `scripts/ai-dlc/go/ai-dlc record checkpoint close` ran plays no part in the choice. The exact-form candidate test means a series still carrying an old-form id is not continued; the next pass mints a new-form one. The series id goes in the adjudicator's brief and every shard's brief, and it is never passed as the `--nonce` of a `record checkpoint` command.

READ AND FOLLOW `_gate-procedures.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`) "Gate-adjudication dispatch": dispatch the
adjudicator `run_in_background`, join its verdict. While it runs, evaluate ONLY the remaining
`project` / `lead` checks below — the script checks are already done;
inline-evaluating an `llm` check is a Rule 20 solo violation.

**Record every verdict the moment it is reached.** At every gate, `scripts/ai-dlc/go/ai-dlc gate arms` (at implementation gate 3, called by `scripts/ai-dlc/go/ai-dlc gate transition <story> 3`) has already recorded every script and judgment row but 26, which `close` records; the lead records only the rows it owns, the ones `scripts/ai-dlc/go/ai-dlc gate arms` prints on its `LEAD-ROWS:` line (the `lead` rows of the gate's table that `close` does not execute, and every consumer-extension check without a `GATE_ARM` line), and `close` demands exactly those. At implementation gate 3 the plan's `lead-rows:` line names them. An extension check without a `GATE_ARM` line whose id a core row of the gate carries gets no row of its own, so its entry takes an id no core row carries. After each such check, run
`scripts/ai-dlc/go/ai-dlc record checkpoint put --nonce <gate_nonce> <check-id> <PASS|FAIL|SKIP|PENDING>`.
A post-compaction resume reads this ledger to skip settled checks (Rule 21). Record a
`FAIL` too. A `FAIL_WAIVED` check is checkpointed `PASS`: the checkpoint records gate progress,
as `26 PASS` does, and the per-check `FAIL_WAIVED` lives in the verdict and in GATE_METRIC. On a re-dispatch at implementation gate 3, re-run `scripts/ai-dlc/go/ai-dlc gate transition <story> 3 <flags>` (the same call as above): it mints the fresh nonce, opens it, and writes the new g3 plan the dispatch guard checks. On a re-dispatch at any other gate, re-run `scripts/ai-dlc/go/ai-dlc gate arms`; the old ledger needs no clearing. At a planning, story, sprint-review, retro or bug-investigation gate, once the adjudicator's verdict is joined and the lead's rows are recorded, run (SKILL.md Rule 32 touchpoint G2 applies before it)
`scripts/ai-dlc/go/ai-dlc gate close --gate <gate-id> --nonce <gate_nonce> --sprint <N> --step <the same step file basename> --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`,
which does Checks 26, 14, 15 and 12 and the checkpoint close in that order: the worklist ids must equal the escalated set `scripts/ai-dlc/go/ai-dlc check adjudication expected <gate_type>` derives, the verdict is adopted through Check 26 (fail-closed), the snapshot rows of Check 14 are written in one `scripts/ai-dlc/go/ai-dlc snapshot update` call first (a refusal there changes nothing else), the Check 12 gate-log entry and the `GATE_METRIC v1` lines are appended once per nonce (a retry after a later refusal appends neither again), Check 15 runs on the candidate entry before it is appended, and `scripts/ai-dlc/go/ai-dlc record checkpoint close` runs last. A refusal prints a `REMEDY` line per cause and exits 1, or 2 when something could not be read or run, with `OPEN` still set; a missing record of the first half, flags that differ from it and some failed reads and writes print one line on stderr and no `REMEDY`. One refusal also ends the nonce: a close refused only by Check 26 on the adjudicator's per-check `FAIL` verdict, with no further blocking reason (an absent `docs/escalations/pending.md` is one), closes that nonce, prints a line holding `is closed on a FAIL verdict`, and the re-dispatch below mints a fresh nonce. While a gate is open, a close naming another nonce, and an `arms` for another gate id, exit 2 having written nothing. At implementation gate 3, once the verdict is joined and the plan's `lead-rows:` are recorded, run `scripts/ai-dlc/go/ai-dlc gate close --gate implementation-g3 --nonce <gate_nonce> --sprint <N> --step implementation.md --transcript <this session's transcript_path> --transcript-dir <the directory that transcript sits in>`, which does the same (SKILL.md
Rule 32 touchpoint G2 applies before it).
Adopt the adjudicator's per-check verdicts through the terminal **Check 26** (fail-closed).
A verdict is valid ONLY for the dispatch that produced it. A re-dispatch takes a fresh `gate_nonce` (at implementation gate 3, by re-running `scripts/ai-dlc/go/ai-dlc gate transition <story> 3 <flags>`; at a planning, story, sprint-review, retro or bug-investigation gate, by re-running `scripts/ai-dlc/go/ai-dlc gate arms`) and re-derives every check from current state; it never cites or reconciles against a superseded verdict. At an implementation gate nothing is carried. The `gate_series_id` is exempt from that: the same-series rule above decides whether it carries forward. The nonce is that dispatch's identity, not a staleness comparator.

**A `SKIP` the lead records cites the clause that makes the check inapplicable.** Before recording `SKIP` for a check the lead owns, a consumer-extension check included, read that check's body. Pass, as the `record` call's note, the `path:line` of the clause in that body (its gate types, its scope or its self-skip condition) that makes the check inapplicable at this gate: `scripts/ai-dlc/go/ai-dlc record checkpoint put --nonce <gate_nonce> <check-id> SKIP <path:line>`. An `[ext:<id>]` label, an extension `id:` or a file name is not that clause. `scripts/ai-dlc/go/ai-dlc gate close` shows the note in that check's gate-log row, after `recorded by the lead at this nonce: `.

**Carrying a PASS at a non-implementation gate.** Right after `scripts/ai-dlc/go/ai-dlc gate arms`, at every nonce, run `scripts/ai-dlc/go/ai-dlc check adjudication subjects <gate_type> <gate_nonce>`. On a re-adjudication run `scripts/ai-dlc/go/ai-dlc check adjudication carry-plan <gate_type> <gate_nonce>`: its `CARRY` lines name the checks whose prior PASS stands, its `ADJUDICATE` lines the checks to dispatch (`CARRY none` means every check), and its `UNCARRIED-COUNT` the number to size the shard count N from. Dispatch only the uncarried checks, as `shard: <i>/<N>` parts per `_gate-procedures.md` "Gate-adjudication dispatch" (its shard paragraph), `1/1` included; never one unsharded adjudicator when a carry exists. Check 3 is never carried. A refusal from `subjects` or `carry-plan`, or a missing record, means carry nothing and dispatch every check, its shard commands unchanged, `--nonce` included, as `gate-adjudicator.md` runs them; a CARRY-UNATTESTED refusal is acted on with that refusal's own remedy; the close re-hashes each carried subject, so a remediation that edits a root file takes a fresh nonce (`scripts/ai-dlc/go/ai-dlc gate arms`).
H1/H2 stay with the lead — a self-test is never escalated into the mechanism it polices.

A check named by `--repaired` is never carried.

The merge and the close of a carried verdict also re-run the derivations recorded in the gate's files, and refuse when one no longer reproduces. When they could not be run to an end (CARRY-DERIVATIONS-UNRUN), run the same command again.

### 1. Validation cycle complete?
<!-- CHECK_LOADED: 1 -->

- For planning artifacts: Party Mode completed? Advanced Elicitation
  completed? Adversarial Review CONVERGED — does its terminal pass stamp
  `EXIT_CONDITION_MET`? On `carry-over` the architecture gate asks this of
  the requirements step's cycle too, since that step runs no gate.
- For implementation artifacts: Code Review approved? QA approved?
  Story Validation passed?
- **Read each verdict from its review file, do not assert it.** Before the adjudicator is
  dispatched, run `scripts/ai-dlc/go/ai-dlc review verdicts [--gate 1|2] <review-file>...`
  (`--gate 1` is the default; the gate comes from the story's Gate-status citation, below). The
  program owns the verdict-line grammar — the line it matches, how the value is read, that a
  suffixed value such as `PASS-pending-PVC` is its whole token and outside every set, and the
  `-p<M>` supersession and carried-findings run named below — and prints `PASS` or `FAIL` per file.
  A `FAIL` line fails this check. Never source a verdict from recollection: a lead-asserted gate
  claim is how a sprint ran deploy as APPROVED while its gate-1 review file on disk still read
  NEEDS_REWORK.
- **A review commit the commit guard denied.** The lead commits a review file a reviewer
  reported as left uncommitted once the wave has drained. `scripts/ai-dlc/go/ai-dlc review verdicts`
  reads the file on disk, so Check 1 does not wait on that commit.
- **The verdict line.** `grep -inE '^[-#*[:space:]]*([A-Za-z][A-Za-z-]*[[:space:]]+)?(verdict|decision)[*[:space:]]*(:.*)?$' <review-file>`
- **The gate comes from the citation, not the filename.** A file the story's
  Gate-status line cites for gate 1 is read against `code-reviewer.md`'s set; a
  file cited for gate 2 is read against `qa.md`'s. A value from the other
  gate's set is outside the set and fails. Run a file cited for BOTH gates
  once with `--gate 1` and once with `--gate 2`: no value passes both sets, so one of the two
  prints `FAIL` and this check fails. Each gate needs a review file of its own.
- **Code-review verdict values (`code-reviewer.md`)** — the set it declares under `## Verdict`: `APPROVED` passes this check; `NEEDS_REWORK` and `BLOCKED` fail it.
- **QA verdict values (`qa.md`)** — the set it declares under `## Verdict`: `PASS` passes this check; `NEEDS_REWORK` fails it.
- **A re-review supersedes the pass before it.** The program reads the `-p<M>` sibling with the
  highest M in place of the file the Gate-status line cites; name both files in the gate log.
- **A gate-1 or gate-2 re-review answers the pass before it.** When the gate-1
  file read, or a gate-2 `-qa-validation-p<M>` file, is a `-p<M>` file with M >= 2, run
  `scripts/ai-dlc/go/ai-dlc check carried-findings <pass M-1 file> <pass M file>`
  (pass M-1 is `-p<M-1>`, or the unsuffixed file when M is 2) and record its
  output line in the gate log. Exit 1 or 2 FAILS this check: a prior Critical
  or Important finding with no `carried:` line, an `open` carried finding under
  a verdict other than `NEEDS_REWORK` or `BLOCKED`, or a pair it cannot read. A
  merged review and a serial one are each one file and are read the same way.
  At gate 2 the duty holds only when the installed `qa.md` the pass ran
  against, read at the pass's `reviewed-sha:`, carries `## Carried Findings`;
  otherwise the program prints
  `LEGACY:` (exit 0) and the pass passes this check.
  `PENDING:` (exit 0) is a review whose own branch does not carry the program,
  or one committed before the program reached that branch, and it passes. A
  `NOTE:` line names a prior line it did not carry, or a program the branch
  never committed; record it. `REFUSED:` on a shallow repository fails this
  check until the history is unshallowed.
- **Zero matches FAILS this check; it is never a fallback to recollection.** The program prints `FAIL` for a file it can read no verdict from. Name the file.
- If any required validation was skipped, run it now before proceeding.
- **Evidence:** Gate log must record which validations were run and their
  outcomes. "Completed" without evidence is not completed.

**Held stories leave this check at the `sprint-review` and `retro` gates.** A story the adjudicator brief names on a
`held: <key>` line, one per `HELD` line of `scripts/ai-dlc/go/ai-dlc check held-population`, is outside this check's
population at both gates, so no waiver is filed or asked for it; a held story the mode prints without an operator
ruling stays in.

### 1c. Research-invocation enforcement (research-requirements gate, and the requirements gate on the variants that replace it).
<!-- CHECK_LOADED: 1c -->

**Scope.** This check fires at the research-requirements gate (variants
`greenfield`, `brownfield-a`, `brownfield-b`, `brownfield-c`, which still
run that step) and at the requirements gate (variants `feature` and
`carry-over`, whose `requirements` step absorbed research-requirements;
on `carry-over`, where the requirements step runs no gate, it fires at the
architecture planning gate instead), and only when the pipeline variant (read from
`_bmad-output/pipeline-snapshot.md` `pipeline_variant` field as-of
start-of-gate-check) is one of `{greenfield, feature, brownfield-a,
brownfield-b, brownfield-c, carry-over}`. SKIPS `{bug,
sprint-execute, analysis-only}`.

On missing/corrupt snapshot, reports PENDING (not FAILED) and escalates
via HARD_BLOCK to force snapshot reconstruction.

**Check.** Research-requirements phase has invoked technical research.
Two arms, either satisfies (dual-arm OR):

- **Arm (a) — commit-subject marker.** Grep branch commits (since `main`
  divergence) for a subject line matching regex
  `^Sprint [0-9]+ (research-requirements|technical.*research|research.*technical|bmad-technical-research)`.
  A single match on any commit in the branch satisfies arm (a).

- **Arm (b) — PRD content proxy.** The PRD artifact contains a "Research
  Findings" section AND ≥1 numbered marker matching regex
  `^(- |### )?\*{0,2}R[0-9]+\s+[—–-]\s`. The `\*{0,2}` optionally
  accepts bold-marker prefix `**R1 — ...**` which is the dominant
  style in real PRDs authored via `/bmad-deep-recon type=technical`. Single
  match satisfies arm (b). At the requirements gate, and on `carry-over` at the architecture planning gate, arm (b) is ALSO
  satisfied by a "Research Findings" section containing a skip record
  matching regex `^(- )?\*{0,2}Research skipped\*{0,2}:[[:space:]]+\S`,
  whose text names the SPEC `open_questions[]` state that justified
  skipping the research sub-skills.

**PASS:** arm (a) OR arm (b) matches. **FAIL:** neither matches.

### 2. No unresolved HARD_BLOCKs?
<!-- CHECK_LOADED: 2 -->

- Run `scripts/ai-dlc/go/ai-dlc check escalation-open docs/escalations/pending.md` and read its output: each `HARD_BLOCK` and `DEFERRAL_REQUEST` entry's header with its line range and its body, one `OPEN-UNACTED <STATUS> <n>` line per other open status, each statusless entry's header, then `OPEN <k> of <m>`. An absent or empty file prints `SKIP empty`. On each `TRUNCATED read lines X-Y` line, Read those lines in `offset`/`limit` chunks of at most 16 KB. Never Read `pending.md` whole.
- **First, the vocabulary.** Row `2c` at this gate's nonce decided the vocabulary script at gate entry. Read it with

      scripts/ai-dlc/go/ai-dlc record checkpoint list --nonce <gate_nonce>

  and do not run the separate vocabulary command again.
  The branches below are a closed set with no else, so an entry on a token outside it
  is neither blocked, surfaced nor recorded — no verdict is computed for it and this
  check reports PASS regardless. The script derives the set from `escalations.md` and
  FAILS the gate on any entry outside it. A finding (`esc-statusless`, `esc-out-of-vocab`, `esc-core-ambiguity`) or a non-zero exit from the
  `escalation-open` run above still FAILS this check: an entry appended after gate entry is
  caught there. Read both before the branches, not after: a
  token the branches cannot reach is not a wrong verdict, it is a missing one.

- **Second, the suppression lifetimes.** Check 2t decided them at gate entry, before the adjudicator was
  dispatched; do not run the script again. Row `2t` of the same ledger holds the result, except at implementation
  gate 3, where `scripts/ai-dlc/go/ai-dlc gate transition` ran the script before the nonce and the ledger has no row `2t`.

  At a gate opened with `gate arms --repaired`, Check 2t is answered at `gate close` and the ledger has no row `2t`.

  The run record `_bmad-output/gate-run/<gate_nonce>.json` lists the repaired checks under `repaired`.

  Do not run the script there either.

  `RESOLVED` and `OVERRIDDEN` close a QUESTION and name no check, so an operator's
  one-time permission to proceed past a failing check has no target and no expiry.
  Measured on the reference consumer: a `hard_block: true` check failed at two
  consecutive planning gates and the pipeline proceeded past both on a **single**
  operator turn, each passage logged as *"carried forward, none re-litigated"*.
  The script bounds the **licence**, not the re-run — those checks were emitted at
  every gate and re-reported `FAIL`, so an expiry that forced a re-run would be a
  no-op. Past its `**Expires after:**` count a suppression whose named check is
  still recorded `FAIL` needs fresh authorization; one whose cause was fixed
  reports nothing. The count is of gates that recorded a row for the suppressed
  `[catalog] check`, i.e. gates whose manifest loaded it; a gate type that does
  not load the check is not charged; a `[catalog] check` no gate has ever recorded is charged
  every gate. See `escalations.md` for the `SUPPRESSED`
  field set.
  **The verdict it reads is the PREVIOUS gate's.** `gate-metrics.jsonl` is
  written by Check 12, after this check, so this gate's own verdict is not yet
  in it. The expiry FAIL names the `ts` of the row it read.
  **An in-force entry supersedes an expired one.** Another `SUPPRESSED` entry in
  `pending.md` naming the same `[catalog] check`, with a different authorization
  timestamp (earlier or later), well-formed and within its own lifetime, stands
  the expired entry's re-fire down at the gate it authorizes; the run prints one
  `WARN superseded:` line naming both entries and counts `superseded=<n>` on its
  summary line. An `OVERRIDDEN` entry naming a core check N is stood down by the
  same superseding entry only when Check N's latest row is `FAIL_WAIVED` under an
  expired `SUPPRESSED` waiver that targets `[core] N`; on a plain `FAIL` row for N
  the gate still fails on that `OVERRIDDEN` entry. One operator turn, or one timed
  decision whose `(Recommended)` line carries `renewal <k>` for the k-th renewal, buys one
  window, charged only by gates that record a row for the suppressed
  `[catalog] check`, counted as above. Once the superseding entry is past its own
  `**Expires after:**`, the check's latest recorded row decides: a `FAIL_WAIVED` row fires the expiry FAIL of whichever of
  the two entries it names, a plain `FAIL` fires both, and a row that is not
  failing fires nothing. A gate that does not load the check writes no row, so
  such a FAIL persists until another operator turn, or until a gate that loads
  the check records it not failing.
  **An archived suppression is judged, not acquitted.** A `FAIL_WAIVED` row whose
  waiver is a `SUPPRESSED` entry found only in `pending-archive.md` is judged as a
  live waiver is: a waiver of another target fails, an in-force re-suppression in
  `pending.md` stands it down with the same `WARN superseded:` line, and any
  other that is not in force fails. Moving a suppression into the archive does not
  renew it, including when it was the last entry and `pending.md` is left absent or
  blank. An archived `OVERRIDDEN` waiver keeps its `NOTE`.
  **A suppression is not extended in place.** An entry that a gate let a failure through under fails when its
  lifetime or its authorization time is larger than the first gate recorded in `suppressed_by`, or when it is the
  row's waiver and now reads `OVERRIDDEN`.
  **An authorization dated in the future is refused.** An entry whose
  authorization timestamp is more than 7200 s ahead of the clock counts no gates
  and would never expire, so it is not in force, supersedes nothing, and fails
  Check 2t by name.
- **An absent or empty `pending.md` is a PASS.** Both scripts then exit 0 and print
  `SKIP empty`, and at this check that line IS a pass, because no
  escalation exists to be unresolved. An unreadable or non-regular `pending.md` is a
  REFUSAL: both scripts exit 2 with the reason on stderr, and that is never a pass.
- **For the suppression-lifetime script, that PASS holds only when no sibling
  `pending-archive.md` exists and no check's latest row is `FAIL_WAIVED` or a `FAIL`
  that Check 26 adopted under a suppression.** Beside an absent or empty `pending.md` it
  still judges every such row, a `FAIL_WAIVED` row by its waiver, read from the archive as
  above, and exits 1 on one that fails. An archive that exists and is not a readable regular
  file is a REFUSAL (exit 2, the reason on stderr), never a pass.
- **The blocking clause is SCOPED BY SPRINT, and the entry header carries the scope.**
  If an entry has status `HARD_BLOCK`, is not RESOLVED, and its header names THIS
  sprint, do NOT proceed: the gate waits until the entry is released, by the operator's
  answer or by the timed decision it was filed on (`escalations.md`, "Timed decisions"). The sprint predicate is Check 2a's, and
  it is the same one `scripts/ai-dlc/go/ai-dlc check escalation-resolution` applies: `S<N>` in the
  header, not followed by another digit.
- **A `HARD_BLOCK` filed by an EARLIER sprint is SURFACED, not blocking, at an
  `implementation`, `story` or `retro` gate.** Report it by header and by the sprint
  that filed it, proceed, and carry it to the next `planning` or `sprint-review` gate.
  Measured on the reference consumer: a nine-day-old sprint-303 finding about a
  declined UI refactor and a CI alias-table gap blocked a live production bug-fix
  sprint's implementation gate, and clearing it cost a fresh operator round-trip on an
  unrelated subject at the worst moment to ask for one. The rule as previously written
  could not distinguish this sprint's own unresolved decision from any decision anyone
  left open, ever.
- **It blocks at every `planning` and `sprint-review` gate whatever sprint filed it,
  and that is what stops the bullet above being an escape hatch.** An unresolved
  `HARD_BLOCK` cannot outrun the next planning boundary, which is where the operator is
  already dispositioning scope and where the question is not an interruption. Letting a
  sprint elapse buys a gate, never a disposition.
- **An entry whose header names NO sprint blocks at EVERY gate.** An unknown sprint is
  not a past one, and this arm fails closed.
- `DECIDED_AUTONOMOUSLY` entries do not block. They are informational. One that an
  earlier commit holds as `HARD_BLOCK` FAILS at Check 2a.
- **Run `scripts/ai-dlc/go/ai-dlc decision arm`. Exit 0 required.** It re-verifies every
  timed decision about an act that cannot be undone whose time passed since the previous
  gate, and exits 1 naming each act the transcript does not date to its own check.
- `SUPPRESSED` entries do not block **while in force**. They name a check, an
  expiry and an operator citation or timed decision, and the script above adjudicates them. Past
  expiry with the named check still failing, the gate FAILS and the prior
  citation may not be re-cited — re-suppression is a new entry and a new
  operator turn or timed decision, and that entry, while in force, supersedes the expired one as
  stated under the suppression lifetimes above. This holds for an escalated `adjudication: llm` check too:
  Check 26's validator consults the same script, verifies the citation against
  the corpus its `--transcript-dir` names, and a covered `FAIL` does not block
  there. The Rule 28 remediation guard subtracts the same in-force checks
  from its artifact lock-out, so a `FAIL` covered by a verified in-force entry
  does not hold the lead out of the corpus either.
- `DEFERRAL_REQUEST` entries block only the deferred item, not the
  pipeline. Proceed with non-deferred work.
- `OPERATOR_DECISION` entries block nothing; they are read at the production validation checkpoint
  (`deploy-validate.md` §5, `### Decisions for You`) and are informational here, as `DECIDED_AUTONOMOUSLY` is.
- A HARD_BLOCK marked `RESOLVED`/`OVERRIDDEN` must cite the operator — enforced by
  Check 2a below.
- **AC deferral requires a named observable reopen signal.** When an
  AC is deferred with classification "platform limitation", "external
  dependency", "awaiting third-party fix", or any similar phrasing,
  the escalation entry MUST name a specific, observable signal that
  would reopen the deferral. Invalid signals (examples): "first Linux
  CI run" when no such run is scheduled, "once upstream fixes it"
  with no version/date, "when the platform changes" when the platform
  is not under project control. Valid signals (examples): "first
  invocation of workflow `<name>` after `<date>`", "release of
  `<package>` version `>=X.Y`", "fix-forward PR lands". Deferrals
  missing a valid signal MUST be escalated as `HARD_BLOCK` for
  root-cause investigation rather than accepted, and that entry goes on the timed
  route (`escalations.md`, "Timed decisions"). Gate FAILS if a
  deferral entry in scope for this gate lacks a valid reopen signal.

### 2a. Escalation resolution operator-citation?
<!-- CHECK_LOADED: 2a -->

A HARD_BLOCK exists because the decision is the operator's. Marking one
`RESOLVED` (or a `DECIDED_AUTONOMOUSLY` entry `OVERRIDDEN`) asserts the
operator adjudicated it — so the entry MUST carry
`**Operator authorization:** <ISO ts> | "<verbatim operator quote, ≥12 chars after whitespace is collapsed>"`
(see `escalations.md`; a short message is quoted whole),
or `**Timed decision:** DP-<s>-<n>` naming a decision the operator was shown and let
pass (`escalations.md`, "Timed decisions").

**Check.** Invoke `scripts/ai-dlc/go/ai-dlc check escalation-resolution sprint <N> --transcript <this session's
transcript_path> --dir <the directory that transcript sits
in>`; exit 0 required. It reads **this sprint's**
RESOLVED/OVERRIDDEN entries, and its SUPPRESSED entries too, in `pending.md`
and in the sibling `pending-archive.md` (entries carry the sprint in their
header; legacy sprints are out of scope, so the gate does not wedge on old
data), plus every SUPPRESSED entry that `scripts/ai-dlc/go/ai-dlc check suppressions` holds
in force at this gate, whatever sprint its header names,
and verifies each citation against the session transcript with the same
genuine-operator predicate Rule 29 uses
(`scripts/ai-dlc/go/ai-dlc steering cite`). A lead-authored "operator disposition" whose quote appears in no
genuine operator message **FAILS**. If you made the call yourself, its status is
`DECIDED_AUTONOMOUSLY` (informational, non-blocking, no citation). Fails
**closed** if neither flag is given — a forgotten flag cannot silently
disarm the check.

**A hard block does not become the lead's own call.** An entry of this sprint committed as
`HARD_BLOCK` that now reads `DECIDED_AUTONOMOUSLY` FAILS unless its `**Timed decision:**`
verifies. The check reads this from git history; where it says a relabel cannot be read, it
judged none.

**An absent or empty `pending.md` is a PASS.** The script then exits 0 and prints
`SKIP empty`, and at this check that line IS a pass, because no
escalation exists to be unresolved. An unreadable or non-regular `pending.md` is a
REFUSAL: the script exits 2 with the reason on stderr, and that is never a pass.

**The PASS above holds only when no sibling `pending-archive.md` exists.** Beside
an absent or empty `pending.md`, the script still reads the archive's current-sprint
and in-force SUPPRESSED entries and exits 1 on one whose citation it cannot verify. An archive
that exists and is not a readable regular file is also a REFUSAL (exit 2, the reason on
stderr), never a pass.

**Pass `--dir` too. It is MANDATORY: `--transcript` alone is not an
acceptable invocation of this check.** A sprint spans sessions: an
escalation adjudicated on Monday is re-gated on Friday, and `transcript_path`
is always the session ASKING permission, never the one the operator spoke in.
Checking one file therefore rejects adjudications that genuinely happened — and
because this arm fails closed, the rejection is reported as the fabrication
above, so an honest lead is named a forger and the gate stops. Measured on the
reference consumer: the single-file invocation failed **4 of 4**
operator-resolved HARD_BLOCKs whose quotes are every one of them present in the
transcript corpus. The directory takes precedence over the single file when
both are given. Supplying ground truth must never be worse than supplying none.

### 2c. Escalation status vocabulary?
<!-- CHECK_LOADED: 2c -->

Row `2c` of the gate's table runs
`scripts/ai-dlc/go/ai-dlc check escalation-status docs/escalations/pending.md` at gate entry; exit 0 is
required. A run with nothing to examine is recorded `SKIP reason=empty`, because no escalation exists. A FAIL refuses
the gate before any adjudicator is dispatched, and its `REMEDY` line names each offending `path:line`. The
row also FAILs, as `esc-core-ambiguity: <path>:<line>:`, on a `Core ambiguity:` line with a value other than `none`
that cites no push-candidate id, or cites one no push-candidate ledger heading carries. This check carries no
adjudicator verdict.

### 2t. Suppression lifetimes?
<!-- CHECK_LOADED: 2t -->

Row `2t` of the gate's table runs
`scripts/ai-dlc/go/ai-dlc check suppressions --escalations docs/escalations/pending.md` at gate entry; exit 0 is
required. A run with nothing to examine is recorded `SKIP reason=empty`, because no escalation exists. A FAIL refuses
the gate before any adjudicator is dispatched, and its `REMEDY` line names each offending
entry. Check 2's suppression-lifetime text says what the script judges. This check carries no adjudicator
verdict.

At a gate opened with `gate arms --repaired`, row `2t` reads `PENDING` until `gate close` answers it.

At implementation gate 3 no row of the table carries this check: `scripts/ai-dlc/go/ai-dlc gate transition` runs the same script before the arms,
and a FAIL there prints `REFUSED check-2`.

Clear a FAIL by the cure its cause calls for, then re-run the arms:

1. **An expired suppression.** File a NEW `SUPPRESSED` entry in `pending.md` for the same `[catalog] check`, on a
   fresh operator turn or timed decision with a different timestamp. The prior citation may not be re-cited.
2. **A failure that can be repaired.** Fix the underlying failure. The script reads the check's last recorded
   verdict, so the FAIL stands until a gate records the check not failing.

   Where the suppression is past its lifetime and the check is a core check that an adjudicator judges at the gate, run `gate arms` again with `--repaired <check id>`, once for each repaired check.

   Row `2t` then reads `PENDING`, and `gate close` answers it `PASS` once the verdict reads `PASS` for every named check.

   A named check whose evidence starts `SKIPPED:` also stops the close, whatever its verdict reads.

   `--repaired` does not take a script check, a lead check or a project's own check.

   At implementation gate 3 the call is `scripts/ai-dlc/go/ai-dlc gate transition <story> 3 --repaired <check id>`, for a story the refusal names; `gate arms` does not take the flag there.

   There a failing row that names a story stays failing for that story until that story, or a row naming no story, records `PASS`, or a later sprint records the check.

   A gate that does not load the check cannot record it.

   A gate that fails elsewhere writes no metrics, so a new entry by cure 1 is still needed there.

   Leave the expired entry `SUPPRESSED` until the gate closes.

   In every other case, file the entry of cure 1 as well, to cover the gate that records the repair.
3. **A malformed entry.** Correct the entry the `REMEDY` line names: its status, its `**Suppresses:**` target, its
   `**Expires after:**` count of 1 to 3, or its authorization line and timestamp. A `RESOLVED` or `OVERRIDDEN`
   entry that names a failing check becomes a `SUPPRESSED` entry carrying those fields.
4. **A removed suppression.** The `REMEDY` line names a check whose last recorded `FAIL` passed under a `SUPPRESSED`
   entry that `pending.md` no longer holds. The lead restores that entry, moving it back when the FAIL names the
   archive. This clears the FAIL only while the entry is within its lifetime; past it, the lead files the NEW entry of
   cure 1, on the fresh authorization cure 1 requires.

   A repaired check that `--repaired` of cure 2 takes is named to it, with its restored entry left `SUPPRESSED`.

   Past its lifetime, any other check needs the new entry of cure 1, repaired or not.
5. **A suppression that was changed.** Write back what the finding names: the lifetime, the authorization time or the
   status. For more time, file a NEW entry by cure 1, under a heading of its own.

### 3. Requirement anchor integrity?
<!-- CHECK_LOADED: 3 -->

- For each planning artifact passing through this gate (brief, PRD,
  story files), locate the `LOCKED_REQUIREMENTS` block. On `carry-over`
  the architecture planning gate also covers the requirements step's
  brief and PRD, since that step runs no gate.
- For each requirement in the block, verify it appears in the artifact
  body with equivalent or greater specificity.
- **Drift detection:** If a locked requirement has been weakened (e.g.,
  "on the user profile settings page" → "in the settings area"), generalized
  (specific scope → vague scope), or removed entirely — the gate FAILS.
- **Remediation:** Restore the drifted requirement to match the locked
  block. If the artifact body contradicts the locked requirement in a
  way that cannot be reconciled by restoring text, escalate as
  `HARD_BLOCK` (requirement divergence).
- If no `LOCKED_REQUIREMENTS` block exists and this is a planning
  artifact derived from user input: the gate FAILS. The block must be
  created by re-reading the original user input / carry-over item /
  escalation spec before proceeding.

- **SUPERSEDED ADR LR disposition.** When an ADR is marked SUPERSEDED
  mid-sprint (per HB-class operator decision authoring a successor
  ADR-bis), every LR in the artifact body that directly instantiates
  the superseded ADR MUST carry an explicit disposition: SUPERSEDED
  (with pointer to successor ADR section) OR AMENDED (with successor
  ADR's effective LR text inline). Silent LR drop (LR text removed
  from artifact body without SUPERSEDED/AMENDED marker) FAILS the
  gate. Remediation: append disposition marker to each affected LR
  before proceeding.

### 3a. Story validation origin check (story gates only).
<!-- CHECK_LOADED: 3a -->

**Scope.** This check fires only when the gate being validated is a
story-level validation gate (invoked from `stories-test-strategy.md`
for story readiness, or from `implementation.md` for story completion).
Skip this check for all non-story gates (planning-artifact gates,
sprint-level gates, deployment gates).

**Check.** For each story being validated, identify its origin:

1. A specific requirement in the project's `CLAUDE.md` or
   `docs/coding-conventions.md`. A role whose agent definition does not
   load `CLAUDE.md` (`gate-adjudicator` among them) Reads it explicitly
   for this check (native Read, never `ctx_*`).
2. User feedback captured in an escalation or planning artifact.
3. A carry-over item from a previous sprint
   (`_bmad-output/planning-artifacts/carry-over-backlog.md`).
4. The locked requirements block from product brief or PRD.

If the story has no identifiable origin in any of the above, the
story is not origin-anchored; note it and move on (Check 3's general
requirement anchoring covers this case).

If the story IS origin-anchored, verify that the story's acceptance
criteria FULLY satisfy the original requirement text. Compare:

- Quote the original requirement verbatim from its source.
- Quote the story's acceptance criteria.
- For each substantive element of the original requirement
  (placement, behavior, scope, specific values), identify which
  acceptance criterion covers it.

**Gate FAILS** if any substantive element of the original requirement
is not covered by a story acceptance criterion, REGARDLESS of
whether the story's own ACs pass their validation. A story whose ACs
are internally consistent but which does not address the original
requirement has failed its purpose and cannot pass the gate.

**A sprint of a multi-sprint plan (Rule 14).** An element that another sprint of the plan delivers counts as covered: for a
later sprint, when `_bmad-output/planning-artifacts/s<M>/locked-requirements.md` holds the requirement's bullet with its LR id;
for an earlier one, when that sprint's production validation checkpoint marks the element delivered. Name the sprint and
the line. In the last sprint whose file holds the bullet, only an earlier sprint's checkpoint covers what the stories do not.

**Remediation.** Expand the story's acceptance criteria to cover the
uncovered elements, re-validate the story, and re-run Check 3a. If
the story cannot reasonably be expanded to cover the requirement
(because the requirement is larger than one story's scope), escalate
as Rule 12 HARD_BLOCK with `requirement divergence` as the blocker
type and the original requirement quoted verbatim, on the timed route
(`escalations.md`, "Timed decisions").

### 3b. Locked-requirement full-text anchor integrity (story gates).
<!-- CHECK_LOADED: 3b -->

**Scope.** Story-level gates only. Complements Check 3, which does
INTRA-artifact drift detection (a LOCKED block vs. its own body) and
never compares a story's block against the PARENT source of record.
So a story whose block and body both carry the same lossy summary
passes Check 3 while still being a mis-anchored, summarized
propagation. Check 3b closes that hole with a script.

**Schema (`stories-test-strategy.md` §2a).** A story `LOCKED_REQUIREMENTS`
block distinguishes a full-text CLAIM from a load POINTER:
- `full_text_source: <artifact>:<anchor>` — asserts the verbatim
  requirement lives at this anchor. Byte-enforced.
- `requires_context: <artifact>#<anchor>` — a dev-time load pointer,
  NOT a full-text claim. Its bullets are never byte-matched (honest
  cite-by-reference stays legal), but THE POINTER ITSELF IS RESOLVED:
  the artifact and the anchor must exist. A pointer that resolves to
  nothing is a dev instructed to load a section that is not there.

**Check.** For each story, invoke
`scripts/ai-dlc/go/ai-dlc check locked-anchor <story-file>`; exit 0 required. For
every `full_text_source:` citation it asserts (a) the artifact is the
byte-verbatim source of record — `locked-requirements.md` in the sprint slot,
where discovery.md §4a writes the block, or transitionally the legacy
`product-brief.md`, whose remaining claims the PASS line counts, or
`carry-over-backlog.md` for a quoted closure condition — and NOT a
condensed index (e.g. prd.md, which is only §2a-propagated); (b) the anchor resolves in
that artifact, as a token present in it or a line range within its
length; (c) every requirement bullet in the block is byte-present
(whitespace-collapsed) **within the union of the anchors the block
cites** — not merely somewhere in the artifact, which proves co-presence
rather than anchoring. For every `requires_context:` citation it asserts
the artifact and anchor resolve, and byte-matches nothing.

**PASS:** the script exits 0. **FAIL:** a `full_text_source` cites a
non-source-of-record / index artifact, a dangling anchor, or a bullet
not byte-present at the cited anchor; or a `requires_context` names an
artifact or anchor that is not there; or the story examined nothing.

**Read the verdict line, not just the exit code.** The line
`VALIDATE-LOCKED-ANCHOR: FAIL (...) — EXAMINED NOTHING: ...` (it carries no PASS word) means the story carried no
`LOCKED_REQUIREMENTS` block, or no resolvable citation of either form in any block.
It exits 1 and FAILS this check: stories-test-strategy.md §2a gives every story its own block.
Exit 0 has one road, the PASS line.

**Category-error rider.** Context/tool thresholds (e.g. the ctx
`INTENT_SEARCH_THRESHOLD`) gate what re-enters the conversation on an
intent-bearing tool call; they never gate what is written to a file.
Never shape durable artifact content — including which requirement text
a story inlines — to satisfy a tooling constraint.

### 4. Template placeholder detection?
<!-- CHECK_LOADED: 4 -->

- Scan all story files in the current sprint for template placeholders:
  `{{...}}`, `[TODO]`, `[TBD]`, `<placeholder>`, empty Dev Agent Record
  fields.
- Run: `grep -rn '{{.*}}' _bmad-output/planning-artifacts/s<N>/stories/`
- **Gate FAILS** if any placeholder is found. Dev must populate before
  proceeding. This is not a warning — it is a hard gate blocker.
- **Evidence:** Log the grep command and its output (or "0 matches") in
  the gate log entry.

**Held stories leave this check at the `sprint-review` and `retro` gates.** A story the adjudicator brief names on a
`held: <key>` line, one per `HELD` line of `scripts/ai-dlc/go/ai-dlc check held-population`, is outside this check's
population at both gates, so no waiver is filed or asked for it; a `HELD-UNRULED` story stays in.

### 5. Story status consistency?
<!-- CHECK_LOADED: 5 -->

- For every story in the current sprint, verify:
  - The story file's status (frontmatter `status:`, or the `**Status:**`
    header for a file with no frontmatter)
  - Corresponding entry in `sprint-status.yaml`, in **each** canonical copy
  - These MUST match exactly.
- Run: `scripts/ai-dlc/go/ai-dlc sprint check`. Do NOT re-derive the
  comparison by hand — read its exit code, its findings and its counts:
  - `0` — compared ≥1 story, no finding. PASS.
  - `1` — **Gate FAILS.** The printed line tells three cases apart:
    - one or more findings, each printed;
    - `the two status files disagree on` the `sprint:` key — HARD_BLOCK;
    - `EXAMINED NOTHING, COMPARED NOTHING` — **it compared NOTHING** (no canonical, or
      no `stories:` key). This is never a pass. Apply the non-vacuity sub-clause below.
  - `2` — it could not decide. **Gate FAILS.**
- **At implementation gate 3 the gated story is compared in the frozen worktree
  at the gate's sha.** `scripts/ai-dlc/go/ai-dlc gate transition <story> 3` runs
  `scripts/ai-dlc/go/ai-dlc sprint check` (row 5 of implementation gate 3's table) and
  `scripts/ai-dlc/go/ai-dlc sprint derive --check`
  with `--root <the frozen worktree> --story <the gated story file>`,
  which compare only the entries whose story file is that file, matched by file
  and never by key; the sibling stories' entries in that worktree are as stale as
  their branches left them and are not compared there. Both commands also run
  unfiltered on the lead checkout. A non-zero exit of any of them, 1 or 2, refuses the gate-3
  plan before the adjudicator is dispatched. A filtered run that exits 0 and prints
  `SKIP story-absent` is a SKIP, not a refusal: the gated
  story's entry is absent from the story worktree and present on the lead checkout (a
  story added to the sprint after that worktree branched); the unfiltered runs on
  the lead checkout compare it. An entry absent from both refuses (exit 1). The
  repair is made in the story worktree. Correct the story file's `status:` there first when it is
  the one that is wrong. When either copy there has no
  entry for the story, or one with no `status:`, run
  `scripts/ai-dlc/go/ai-dlc sprint set --root <the story worktree> --story <the gated story file> --add`.
  Then run
  `scripts/ai-dlc/go/ai-dlc sprint derive --root <the story worktree> --story <the gated story file>`.
  The refusal prints these calls with their arguments. Commit the story file and both canonical copies, and re-run
  `scripts/ai-dlc/go/ai-dlc gate transition <story> 3` at the new sha. The adjudicator does not judge Check 5 at
  implementation gate 3; it judges Check 5j.
- **Gate FAILS** if any story has mismatched status between its story file and
  its `sprint-status.yaml` entry. Determine which of the two is wrong before
  changing either — the two remedies write in opposite directions:
  - **The story file is right and the entry is stale.** The repair is a
    `scripts/ai-dlc/go/ai-dlc sprint derive` run, which rewrites the VALUES of an entry that already
    exists in every canonical copy and NEVER creates one. If the envelope
    carries no entry for the story, or one with no `status:`, create it with
    `scripts/ai-dlc/go/ai-dlc sprint set --story <story file> --add`, never by
    hand: the call takes the status from the story file and writes each
    canonical copy. In a repair made in the story worktree, give this call
    `--root <the story worktree>`, and the `--check` below
    `--root <the story worktree> --story <story file>`. The lead makes the same call for each story at
    `stories-test-strategy.md` §3 and §3a and `bug-investigation.md` §5.
    Then confirm the transcription with
    `scripts/ai-dlc/go/ai-dlc sprint derive --check`: `0 drifted key(s)` means the entry agrees with the
    story file, and a non-zero count means it does not. Confirm with `--check`
    and not with the write, which would OVERWRITE a wrong transcription and exit
    0. It does not happen here — Check 5 runs the read-only mode,
    and a gate that edits the artifact it is validating can pass a tree it just
    changed. Take it through the Gate Failure protocol at the end of this file,
    dispatched; the write's home is `steps/implementation.md`.
  - **The story file's own `status:` is wrong.** That is an artifact edit: take
    it through the Gate Failure protocol at the end of this file, dispatched.
    Do NOT run `scripts/ai-dlc/go/ai-dlc sprint derive` for this case — it takes the story file as the
    source, so it would copy the wrong status into every canonical copy and this
    check would then pass.
- **Declared derivable fields, if this project has any.** Run:
  `scripts/ai-dlc/go/ai-dlc sprint derive --check`. It is the same
  entry-to-story-file join one grain wider — `scripts/ai-dlc/go/ai-dlc sprint check` compares `status`,
  this compares every field the project declares as derived. Read its exit code:
  - `0` — every declared field agrees, or the project declares none (a worklist
    line prints and the run is clean). PASS.
  - `1` — a declared field DRIFTED, each printed with both values, **and
    nothing was written**; or the run printed `MATCHED NO STORY FILES`, or
    `EXAMINED NOTHING, COMPARED NOTHING`, which is no pass either. Gate FAILS.
  - `2` — it could not decide. Gate FAILS.
  - **`--check` NEVER WRITES, and that is why this is the mode the gate runs.**
    The write is `implementation.md`'s, in the same commit as the story's own
    status change. A gate that edits the artifact it is validating can pass a
    tree it just changed.
- **Non-vacuous assertion (implementation gates only).** At Phase 4+
  gates, `sprint-status.yaml` MUST contain ≥1 story entry for the
  current sprint. If zero stories are found at an implementation gate,
  Check 5 FAILS — a sprint with no stories cannot pass status
  consistency. Planning-phase gates (where stories are not yet created)
  are exempt from this sub-clause. The `EXAMINED NOTHING, COMPARED NOTHING` line is exactly this state, and it is
  the state every hand-run and consumer-authored version of this check has
  at some point reported as clean.
- **Duplicate parent-key drift check.** Every parent key in
  `sprint-status.yaml` (e.g., `sprint-<N>-<name>:`) MUST be
  uniquely-rooted. Multiple parent keys with the same name produced
  by parallel worktree commits is a structural drift mode that this
  check catches at the parent level (per-story drift is caught
  above). Gate FAILS if duplicate parent keys are detected; lead
  consolidates under a single parent before gate-pass. Duplicate story keys
  *inside* one `stories:` mapping are reported by `scripts/ai-dlc/go/ai-dlc sprint check`; the
  parent-key form above is yours to read.
- **Third comparand — the status the PREVIOUS gate recorded.** The two records
  compared above are not independent of each other. The repair for a stale entry
  regenerates that entry FROM the story file, so a `status:` that is wrong at the
  source is copied into every canonical copy and both comparands agree. Read the
  `story_status:` field from the **previous gate-log entry of this sprint** in
  `_bmad-output/implementation-artifacts/gate-log.md` (Check 12 owns that field)
  and compare each story's recorded value against the `status:` its story file
  carries now:
  - **A story whose current status sits EARLIER in the lifecycle than the value
    that entry recorded — Gate FAILS.** A status advances; a backward move means
    one of the two values was written wrong at its source, and no
    `scripts/ai-dlc/go/ai-dlc sprint derive` run surfaces that — the run takes the story file as the
    source and rewrites the canonical copies to agree with it.
  - **A story the previous entry recorded and the current sprint no longer lists,
    or lists under a different id — Gate FAILS.** Take it through the Gate Failure
    protocol at the end of this file, dispatched.
  - Same value, or a forward move: that story passes this comparand.
  - **A story recorded `absent`, or absent in both spellings now** — the value is
    not a lifecycle position and cannot move backward, so it passes this comparand.
    Resolve each current value by the precedence in Check 12's own `story_status:`
    clause; a reader resolving it differently from the writer compares two
    spellings rather than two times.
  - **No previous gate-log entry for this sprint** — the first gate of a sprint,
    or a log rotated at an epoch boundary. Write
    `story_status comparand: no prior gate-log entry for sprint <N>` into this
    check's evidence row and proceed. The absence is recorded AS EVIDENCE and is
    never a FAIL: a gate with nothing to compare against states that it compared
    nothing.
- **Evidence:** Log the comparison results in the gate log entry — the
  command, its exit code, and its **counts** line (entries parsed and
  comparisons made). A verdict without the counts cannot be told apart from
  one recorded over a corpus the tool never read. Log the `story_status:`
  comparand separately: the previous entry's values, the current values, and
  the per-story verdict.

### 5j. Duplicate parent keys and the previous gate's recorded status? (implementation gates)
<!-- CHECK_LOADED: 5j -->

At an implementation gate Check 5's two script comparisons are decided by
`scripts/ai-dlc/go/ai-dlc sprint check` and `scripts/ai-dlc/go/ai-dlc sprint derive --check` (Check 5 above); Check 5j is the rest of Check 5, judged.
Apply Check 5's **Duplicate parent-key drift check** and its **Third comparand**
clauses exactly as Check 5 states them, in each canonical `sprint-status.yaml`
of the lead checkout, and record their evidence as Check 5's **Evidence**
clause states it. Gate FAILS on either clause's FAIL.

Those two clauses live in section 5 above, not in this section: read them there,
also on a resume pass whose slice omits section 5 (`scripts/ai-dlc/go/ai-dlc record gate-slice --done 5`).

### 6. Production integrity tests exist? (Implementation gates only)
<!-- CHECK_LOADED: 6 -->

Skip this check for planning phase gates. Required for Phase 4+ gates.

- For every story in the sprint that modifies the deployed product,
  verify production integrity tests exist:
  - Check the story file for a "Production Integrity Tests" section
    listing test file paths and pass/fail results.
  - Verify the referenced test files exist on disk.
  - Verify the tests pass (or that pass/fail output is logged).
- **Gate FAILS** if any deployable story is missing production integrity
  tests. This is non-deferrable per coding-conventions. The dev must
  add the tests before the gate can pass.
- Stories that are documentation-only, planning-only, or infrastructure
  configuration (no deployed code changes) are exempt.
- **Evidence:** Log which stories were checked, which test files were
  found, and pass/fail status.

### 7. Artifact consistency?
<!-- CHECK_LOADED: 7 -->


- All planning artifacts referenced by stories exist on disk.
- Architecture doc exists and is current (not stale relative to PRD).
- Sprint-status.yaml exists and contains entries for all sprint stories.
- **Non-vacuous assertion (gates where stories are in scope).** When stories are
  in scope for this gate, the set of planning artifacts referenced by those
  stories MUST be non-empty. If stories exist in `sprint-status.yaml` but zero
  referenced planning artifacts are found on disk, Check 7 FAILS — the first
  bullet is satisfied vacuously by an EMPTY referenced set, and an assertion
  about every member of an empty set is not evidence. This is the same
  discipline Check 5 already applies one check earlier; it was missing here.

### 8. Deployment evidence? (Implementation gates only)
<!-- CHECK_LOADED: 8 -->

Skip this check for planning phase gates. Required for Phase 4+ gates.

- Deployment command output must be captured and logged.
- Smoke test output must be captured and logged.
- Deployed asset verification must be documented.
- **Gate FAILS** if the lead claims deployment is complete but cannot
  produce evidence (command output, test results, verification).
- **Evidence:** Include in gate log:
  - Deploy command and output
  - Smoke test command and pass/fail results, with the fields
    `first_run_failures`, `transient_failures_cleared_on_retry`,
    `persistent_failures` and `per_action_attribution` that
    `deploy-validate.md` §3 defines. An entry missing any of the four
    FAILS this check.
  - Asset verification output

### 9. Visual verification? (UI sprint gates only)
<!-- CHECK_LOADED: 9 -->

**Check 9 skips at every gate when `is_ui_epic == false`.** Skip if `is_ui_epic == false`, at an `implementation` gate and a `retro` gate alike.
If `is_ui_epic` is absent from `_bmad-output/pipeline-snapshot.md`, Check 9 is decided by the UI-path rule below at an `implementation` gate, and the sprint body below runs at a `retro` gate.
An absent flag is not a skip.

**At every `implementation` gate, Check 9 is decided per story by the UI-path rule.**
No `implementation` gate fetches a production URL.
Gates 1, 2 and 3 run before the stories they gate are deployed, so the absence of a deployment is never a Check 9 FAIL at an `implementation` gate.
A one-story gate (its adjudicator brief carries a `story:` line) decides on that story's own range, `<base>..<frozen-sha>`: `<base>` is the PASS-1 gate-1 partition manifest's `base`, the parent of the dev's first commit (`implementation.md` "Pre-gate commit-presence check."), and `<frozen-sha>` the sha this gate judges (`implementation.md`).
At an implementation gate 3 that same value is the `base:` line of the g3 plan its brief's `gate-plan:` names.
The `base` of a re-review pass's gate-1 manifest (`-p<M>`, M >= 2) is the prior reviewed sha and is never the range (`implementation.md` "A re-review, pass M >= 2").

**A gate over several stories, or over none, decides on the UNION of the gate's changed files.** Such a gate carries no `story:` line.
Its changed-file set is the union of the UI-path diff below over each gated story's own `<base>..<frozen-sha>`, or, for a gate dispatched over no story, over `<sprint-base>..HEAD`.
Such a gate's brief names no plan, so each story's `<base>` is that story's PASS-1 gate-1 partition manifest's `base`.
If that union touches no UI path, the whole gate self-skips (PASS). Otherwise the UI branch applies to the whole gate.
Over-inclusion is the accepted failure mode and it binds: it is not optional.
A story whose own diff touches no UI path, sharing a gate with a story whose diff does, takes the UI branch with it, and the adjudicator compares its surfaces too.

**The UI path is defined here, inline, as `scripts/ai-dlc/go/ai-dlc check mandatory-rules` Check 5 defines it.** Over the range the gate decides on, the adjudicator runs
`git diff --name-only --no-renames "<base>..<frozen-sha>" -- 'web/**' 'web/src/**' 'web/tests/**'`
and cites that command with its output. Check 5 then drops every test file by basename, `awk -F/ 'NF && $NF !~ /\.(test|spec)\./ {print}'`, and so does this check.
A diff touches a UI path when at least one changed web file does not match `*.test.*` or `*.spec.*` by its basename.
The test-only exemption needs ALL changed web files to be tests: one source file beside any number of test files is a UI path.
Beside the UI-path command the adjudicator cites a pathspec control: the same `git diff --name-only` over the same range with a pathspec that returned at least one path.
The UI-path command and its pathspec control both run from the worktree top, or as `git -C <worktree top> diff ...`, because a pathspec is relative to the cwd: an empty UI diff from a subdirectory, beside a control run from that same subdirectory, is not a self-skip.

**No UI path in the decided diff is a self-skip, which is a PASS.** It cites the UI-path command, its empty or test-only output, and the pathspec control that returned non-zero.
An empty UI diff without a non-zero control beside it is not a self-skip.

**A UI path in the decided diff makes the source-vs-mockup comparison MANDATORY at that gate.**
Compare each changed surface's source against the documented mockup (from the ui-direction step or `_bmad-output/planning-artifacts/s<N>/ui-mockups.md`, composed from `sprint_id` — not globbed) on copy, element structure, attributes (including `role` and `aria-*`) and class names.
Record every deviation found in this pass, not only the first. Read each mockup line whole with Read; a truncated read (`cut`, `head -c`, a pipe) is not a comparison.
The gate FAILS if that comparison was not performed, or if drift was found and not fixed.
Its evidence names the surfaces compared, each deviation found and what fixed it, and the OWED record below.

**Only layout and production rendering are OWED to `deploy-validate.md` §4 ("Visual Verification").** The gate log records them as OWED there.
An OWED record is never itself a PASS: it does not pass the source-vs-mockup comparison above, and it does not stand in for it.

**At a `retro` gate, Check 9 adopts `deploy-validate.md` §4's recorded evidence instead of a fresh fetch.** Required when the sprint introduced new visual surfaces.
The adjudicator is read-only and never fetches a production URL: the production rendering it judges is the one §4 recorded.
It reads this sprint's `## Gate Log: Sprint <N>` sections wherever the citation rule below reads them, live or archived, the live one being the section `scripts/ai-dlc/go/ai-dlc check mandatory-rules` Check 5 isolates, and cites the §4 line in them that affirmatively states the evidence kind: `USER-CONFIRMED` with the operator's words, or `playwright` on a line that also carries the run's `.zip` trace path. Check 5's tokens are a floor, not the verdict: a line that names a token to deny it, or a could-not-run row, is not evidence.
It reads §4's per-surface record, where §4 wrote one: each surface verified, whether it matched the mockup, and any drift found and what fixed it.
Compare each new surface against the mockup named below (as of the sprint's merge commit) on every dimension the mockup specifies: copy, element structure, attributes (including `role` and `aria-*`), class names, and layout.
Record every deviation found in this pass, not only the first. Read each mockup line whole with Read; a truncated read (`cut`, `head -c`, a pipe) is not a comparison.
The gate FAILS if §4 recorded no evidence, if the mockup comparison was not performed, or if drift was found and not fixed.
A drift recorded as FYI is drift not fixed.
A deviation is fixed when the code was changed to match the mockup, when the mockup was amended to the shipped code in a commit the amendment rule below accepts, or when the operator accepted that deviation in an escalation whose id the evidence cites: a `RESOLVED` entry, or a `SUPPRESSED` waiver that meets the waiver rule below.
An escalation is cited only when its id appears in this sprint's `## Gate Log: Sprint <N>` sections, either in `_bmad-output/implementation-artifacts/gate-log.md` or in `_bmad-output/implementation-artifacts/s<N>/gate-log-archive.md` and its ordinal forms `s<N>/gate-log-archive-2.md`, `s<N>/gate-log-archive-3.md` and onward, as `artifact-path-grammar.md` names a rotation archive, both paths composed from N and not searched, because a sprint's sections are archived mid-sprint.
An id that appears only under another sprint's header or in another sprint's `s<M>/` archive is not cited, and an id cited nowhere accepts nothing.
The cited entry names that surface and that deviation; an entry naming another surface, or no deviation, accepts nothing for this one.
The cited entry is read from `docs/escalations/pending.md` or `docs/escalations/pending-archive.md`, and its header names `S<N>`, this sprint, so a prior sprint's escalation accepts nothing for this sprint's drift.
That entry alone is verified, `RESOLVED` and `SUPPRESSED` alike, by `scripts/ai-dlc/go/ai-dlc check escalation-resolution entry "<that entry's header>" --dir <the directory holding this project's session transcripts, the one Check 2a passes as --dir>`.
It accepts nothing unless it exits 0. It judges every `**Operator authorization:**` line of the entry, and every `<timestamp> | "<quote>"` on a line by the quote directly after its bar and by its own time; an answer captured in `_bmad-output/operator-answers-history.md` counts. An entry that has no such line is judged by the timed decision it names.
Everywhere else a `NOMATCH-TRANSCRIPT-PRUNED` answer acquits nothing, and `steering cite` is given no `--accept-captured`.
The adjudicator records its output: each `VERIFIED` line names the route, `transcript` or `captured`, and the `EARLIEST` line is the time the floor below is taken against.
Any cited entry, `RESOLVED` or `SUPPRESSED`, counts only if its `EARLIEST` time is at or after the `Timestamp:` of the `## Gate Log: Sprint <N>` section that first records that deviation.
Where that section has no `Timestamp:` line, the floor is the latest ISO-8601 timestamp in that section's body, the one that bounds the section's write time from below, and where the body carries none the floor is unmet and the acceptance fails.
Only a body timestamp with a time of day counts toward that floor, written `YYYY-MM-DDTHH:MM` with a `T` and optional seconds and zone; a date-only value or a space-separated date and time is not counted, so a body carrying only those leaves the floor unmet and the acceptance fails.
This fallback over-reaches by any addendum appended to the section after the deviation, whose later timestamp raises the floor, so it fails closed; §4 writes a `Timestamp:` line on its own section to avoid that.
A `SUPPRESSED` waiver counts only if it also carries `**Suppresses:** [core] 9 — `, and it still counts if it has since expired.
The mockup compared is `_bmad-output/planning-artifacts/s<N>/ui-mockups.md` as of the sprint's merge commit to main, the squash or merge commit that landed the sprint, never the working tree or the retro branch.
That merge commit is derived from the `PR_HEAD` `retro.md` Step 1 derives: the first commit on `origin/main`, oldest first, whose tree equals `PR_HEAD`'s tree (a squash), or the merge commit whose second parent is `PR_HEAD`.
A mockup amendment made after that merge counts only in a commit whose message cites a `RESOLVED` escalation id that itself meets every acceptance rule here: cited, naming that surface and that deviation, and verified.
Any other amendment, on the retro branch, in the working tree or in a commit citing nothing, is the lead's own note.
A lead's or seat's own note is never acceptance, and an escalation the evidence does not cite accepts nothing.
Layout is judged from §4's recorded render; a surface whose mockup section states it adds no markup and no CSS is compared on its source alone, and a markup or CSS line that surface's diff adds is a deviation from that statement.
Its evidence names the surfaces compared, the §4 evidence kind and the gate-log line it was read from, each deviation found, and what fixed it.

### 10. Schema/API field verification? (Schema-modifying stories only)
<!-- CHECK_LOADED: 10 -->

Skip if no stories modify API queries or schema definitions. Required
when any story adds fields to API queries or schema.

<!-- Customize this check for your project's API layer. Examples:
     - GraphQL: run introspection { __type(name: "EntityName") { fields { name } } }
     - REST: verify OpenAPI spec matches live endpoint response shape
     - gRPC: verify proto definitions match deployed service reflection -->

- For every new field added to an API query or schema, verify the field
  exists in the live service before committing the change.
- **Gate FAILS** if any queried field does not exist in the live schema.
  The query change must be reverted or gated behind the service deployment.
- **Evidence:** Log the verification query, its response, and the
  field-by-field verification result.

### 11. Smoke test coverage for user-facing changes? (Implementation gates only)
<!-- CHECK_LOADED: 11 -->

Skip this check for planning phase gates. Required for Phase 4+ gates.

**Smoke surface.** A story is user-facing for this check, and for QA's smoke
HARD GATE, when its diff touches a path in the project's smoke surface: the
consumer's tracked `docs/smoke-surface.txt`, one git pathspec per line, `#`
lines and blank lines ignored, a lone `none` declaring that the project has no
smoke surface (read in any case, so `None` declares it too). An exclude pathspec (`:(exclude)<path>` or
`:!<path>`) is allowed, and removes a generated file under a surface path from
it; an exclude line needs a positive pathspec line beside it, because a surface
of exclude lines alone matches every path the excludes do not name. Test files
are not part of the smoke surface, so a glob that covers them carries an
exclude for them, e.g. `:(exclude,glob)web/src/**/*.test.*` (without `glob`
magic a `**/` needs a directory, so `web/src/a.test.js` stays in), or it refuses a range
that changes only tests. It is read at the story's base, so a story cannot move the gate's
own input. A surface whose lines, taken as one set, match no tracked path at the story's
base and none at its frozen sha is refused as unevaluable; a surface naming a directory the
story itself creates matches at the frozen sha and is not refused. The check applies to the
line set, not to each line: a typo line beside a valid line is not refused, and the typo
covers nothing. Each surface needs its own kind of smoke test: a UI path a browser
test (e.g., Playwright), an API path an HTTP endpoint test, a computation path
a live verification test.

The two mechanical sub-clauses below, "the section exists and lists files"
and "the referenced test files exist", are enforced by
`scripts/ai-dlc/go/ai-dlc check handoff evidence` at every gate-1 handoff and at the gate-2
go-signal (`scripts/ai-dlc/go/ai-dlc check handoff smoke`). The correspondence and test-type sub-clauses stay
judgment, read here.

- For every story in the sprint that introduces, modifies, or removes
  user-facing functionality, verify smoke test updates exist AND are
  adequate:
  - Check the story file for a "Smoke Test Updates" section listing
    which test files were added/modified/removed.
  - Verify the referenced test files exist on disk.
  - Verify the test changes correspond to the story's user-facing
    changes (not just copied boilerplate).
  - **Verify test type matches change type:** UI changes must have
    browser-level tests (e.g., Playwright), not just API health checks.
    API changes must have HTTP endpoint tests. Computation changes must
    have live verification tests. If the story adds a visible UI
    element and the smoke test only checks `GET /endpoint returns 200`,
    the gate FAILS — the test does not verify what the story changed.
- **Gate FAILS** if any user-facing story is missing smoke test updates
  OR if the test type does not match the change type. The dev must add
  or fix the tests before the gate can pass.
- Stories that are purely internal (no user-facing behavior change),
  documentation-only, or infrastructure configuration are exempt.
- **Evidence:** Log which stories were checked, which smoke test files
  were found, what layer each test verifies (browser/API/computation),
  and whether the test type matches the change type.

### 11a. Live-run attempted under envvar gate? (Implementation gates only)
<!-- CHECK_LOADED: 11a -->

Skip this check for planning phase gates. Required for Phase 4+ gates.

- For every story in the sprint whose smoke tests include a live-against-production path gated by an environment variable (e.g., `SMOKE_TESTS_LIVE=1`):
  - Check the story's Dev Agent Record for explicit documentation that the live run was attempted — the command invoked, the envvar that gated it, and the outcome (PASS, FAIL with details, or pool-scoped skip with justification).
  - A test-suite run with the envvar unset does NOT satisfy this check — the live path was skipped, not exercised.
- **Gate FAILS** if any story with an envvar-gated live-run path lacks attempt evidence in its Dev Agent Record. The story must re-run under the documented envvar before the gate can pass.
- Stories whose smoke tests have no live-against-production path are exempt.
- **Evidence:** Log which stories had envvar-gated live paths, the envvar names, the commands invoked, and the documented outcomes.

### 12. Append gate log entry.
<!-- CHECK_LOADED: 12 -->

**At every gate `scripts/ai-dlc/go/ai-dlc gate close` does this check, not the lead.** `scripts/ai-dlc/go/ai-dlc gate close` (see "Record every verdict" above; `--gate implementation-g3` at implementation gate 3) composes the entry below from facts on disk, one row per check of the gate's table, and appends it once per `gate_nonce`; the lead types no row. The rest of this check is the format that program writes: a heading `## Gate Log: Sprint <N> — <gate> gate (<step>)` that BEGINS `## Gate Log: Sprint <N>`, a heading block carrying `Timestamp:`, `Gate: <gate-id> | nonce: <gate_nonce>`, `validation_intensity:`, `steering_violations:`, `hard_block_fail:` and the `story_status:` lines, then the `| Check | Result | Evidence |` table with the Check 14 row last, and, in `gate-metrics.jsonl`, one `GATE_METRIC v1` line per validation check. After `hard_block_fail:` the heading block also copies, in snapshot order, each `- key: value` bullet of the snapshot's `## Context Reminders` section whose key is not one of Check 14's five fields or a heading-block field, and whose key (`[a-z_][a-z0-9_]*`, optionally `[]`) and value (letters, digits, space and `_ , . [ ] -`, at most 200) fit; any other bullet is skipped, so an extension check's fields reach the entry from the snapshot.

**Format.** Append the entry at the END of `gate-log.md`, never at the top. It opens with a level-two heading that BEGINS `## Gate Log: Sprint <N>` (`<N>` followed by whitespace or the end of the line; a trailing title such as `— Sweep Tx Idempotency` is fine), and its heading block, the lines between that heading and its first table row, carries the gate's ISO `Timestamp:` (`YYYY-MM-DDTHH:MM[:SS]Z`; seconds when two entries could share a minute). The heading is the join key `scripts/ai-dlc/go/ai-dlc check mandatory-rules` Check 5 isolates a sprint's section by, and the heading-block timestamp is Check 15's row selector: a differently shaped heading is a silent Check 5 SKIP, and a timestamp inside a table cell is not in the heading block. When the sprint's diff window carries non-test `web/**` changes, the entry's Deploy Status Report carries `USER-CONFIRMED` or playwright trace evidence, or Check 5 FAILs with `Check5_VISUAL_UI`. The format is stated here and nowhere else; never cite a "CLAUDE.md Autonomous Gate Protocol", which does not exist.

The gate log entry MUST include:
- Gate name and phase
- Timestamp, in the heading block (above)
- Result for EACH numbered check above (PASSED/FAILED/SKIPPED with reason)
- Evidence artifacts collected during checks
- Any remediations performed. `scripts/ai-dlc/go/ai-dlc gate close` writes neither these nor a Deploy
  Status Report; the lead adds them below the entry's last row once the close has exited 0
- `steering_violations: <N>` — the count Check 25 read (or `SKIP` if no transcript
  resolved). This is the **baseline the next gate compares against**, so it is
  written on every gate that closes; a refused close writes no entry, so the baseline stays the last closed gate's. Omitting it silently resets the baseline to
  0 and forgives every violation committed since the last gate.
- `story_status:` — one `<story-id>: <status>` line per story the gate was
  run for, read from the story file itself and NOT from `sprint-status.yaml`. This
  is the **third comparand Check 5 reads at the next gate**, and it is the only
  record of a story's status written by a different actor at a different time than
  the two Check 5 already compares. It is written on every gate that closes.
  Omitting it leaves the next gate's Check 5 with two comparands that are
  derivations of one another, which agree whenever the story file is wrong at the
  source.
  - **Resolve each value by ONE precedence, the same one Check 5's opening bullet
    uses: frontmatter `status:`, and the `**Status:**` header ONLY for a file with
    no frontmatter block.** The two spellings co-occur and disagree on real
    stories, so "either one" leaves the writer free to pick a value the reader then
    compares against — a story whose status never moved reads as a backward move
    and FAILS a gate that has nothing wrong with it. The reader and the writer
    resolve identically or the comparand is noise.
  - **Record the lifecycle value only.** Where the header carries a trailing
    annotation, the value is the leading token; the annotation is not part of it
    and does not belong in this field.
  - **A story with NO status in either spelling** is recorded as
    `<story-id>: absent`. It is not omitted from the field and it is not given a
    default: `absent` is a value Check 5 can compare and is never itself a backward
    move, where an omitted line is indistinguishable from a story the writer
    forgot.

**An absence claim MUST carry its control.** Any evidence row asserting that
something is not there — a zero count, "no hits", "no occurrences", "none found" —
MUST state, in the same row, the control that proves the search could have found
it: a positive match the same command returns elsewhere, a non-zero count from the
same corpus, or the command's own listing of what it did scan. A bare zero is
indistinguishable from a command that matched nothing because it was malformed,
scoped to the wrong path, or run against an empty set. A row that claims absence
without a control is incomplete, as a check with no recorded result is,
and is rewritten before proceeding.

**A state claim MUST carry its command.** Any evidence row asserting repository
state — committed, tracked, gitignored, absent, red, green — MUST carry, in the same
row, the command that produced it and that command's output. A state claim without
one is rewritten before proceeding.

**Every per-check row id carries its CATALOG** — `[core] 24 — <title>` for a check
from this file, `[ext:<id>] 24` for one from a consumer
`extensions/checks/` file (`<id>` = that file's name without `.md`). A bare `24` is
NOT acceptable: extensions are additive, so both catalogs render into one merged list
under one integer, and the number you write here is the durable audit record. This
row is the exact point at which the ambiguity becomes permanent, which is why the
label belongs here and not only in a rule upstream of it (see "Consumer-catalog
crosswalk" above). A core row carries the title as well — it is the key that resolves
any historical entry written before the label existed.

**Rotation (Rule 25(c)).** When the live gate-log exceeds its size
threshold (default 25k tokens) or at an epoch boundary, move the
closed-epoch entries to
`_bmad-output/implementation-artifacts/s<N>/gate-log-archive.md`
(cut-and-paste, verbatim) so the live log holds only the current epoch.
`<N>` is `sprint_id`; the directory is the only sprint slot
(`artifact-path-grammar.md`), and a second rotation inside one sprint
appends `-2`, `-3` — an ordinal, never a sprint token. The archive is
write-only and never re-read in the hot path.

**Structured metrics emission (`GATE_METRIC v1`).** `scripts/ai-dlc/go/ai-dlc gate close` also appends,
before the prose entry, for every **validation** check
evaluated at this gate, one JSON object per line to
`_bmad-output/implementation-artifacts/gate-metrics.jsonl` (append-only,
machine-read only, never loaded verbatim; rotates with the gate-log epoch
to `_bmad-output/implementation-artifacts/s<N>/gate-metrics-archive.jsonl`). This is the same per-check
verdict data the prose entry already carries, emitted machine-readable so
consumer history yields decisive efficacy/cost data (no prose parsing, no
cross-catalog confound). Per-line schema:

```
{"v":1,"sprint":<N>,"gate":"<type>","phase":"<step file name without .md>","ts":"<ISO8601Z>","sha":"<HEAD>","catalog":"core","check":"<id>","title":"<short>","verdict":"PASS|FAIL|FAIL_WAIVED|NA|DEFERRED","waiver_id":"<escalation header>","defect_class":null,"evidence":"<path|run-id>","tok_slice":<int>,"suppressed_by":[["<escalation header>","<lifetime in gates>","<authorization time>"]],"story":"<story index>"}
```

`suppressed_by` is present only on a `FAIL` or `FAIL_WAIVED` row that a gate let through under `SUPPRESSED` entries, one list for each entry.

`story` is written by implementation gate 3 alone, on each of its rows: the story index that gate's `gate transition` was asked for, written as it was asked; a gate that carries no such word writes the index in its one story file's name.

`FAIL_WAIVED` is a FAIL the operator waived, never a PASS, and `waiver_id` is present only on a `FAIL_WAIVED` row. Check 12 copies both from the adopted adjudication verdict. This verdict vocabulary is not a rendered vocabulary-index row.

At implementation gate 3, row 22 is a ledger row that `scripts/ai-dlc/go/ai-dlc gate transition <idx> 3` records and no row of the table carries; `scripts/ai-dlc/go/ai-dlc gate close` writes it into the gate-log entry and as a `GATE_METRIC` line like a script row's: `PASS` as `PASS`, `SKIP` as `NA`, and `WAIVED` as `FAIL_WAIVED` with `waiver_id` set to the first standing header.

- **Emit validation checks only — NOT the procedural gate-mechanics checks
  12–15** (this log-append, 13 announce, 14 snapshot, 15 verify-snapshot), nor the `failure` row.
  Emit every other check the manifest loaded for this gate type (the
  universal-core validators + the gate-type row), including those recorded
  `NA` — an `NA` exposure is signal (the check ran and self-skipped).
- **`catalog`** namespaces the check id: distribution checks emit
  `"core"`; a consumer domain check (Rule 27 `extensions/checks/*.md`)
  emits `"extension:<that file's name, its ending cut>"`. This is what makes a
  consumer's `check` numbers un-conflatable with this catalog's (see the
  "Consumer-catalog crosswalk" note above) — never attribute across
  catalogs by number.
- **`verdict`** is machine-countable; **`defect_class`** is written as `null`: the
  program assigns no taxonomy token.
- **`evidence`** is a pointer (path / run-id), never prose.
- **`tok_slice`** is **REQUIRED** (integer): the token cost of this check's
  loaded slice — the cost side of efficacy, so cost-vs-catch is computable
  without re-measuring. Never `null` — a record without a real `tok_slice`
  cannot answer "does this check earn its cost."
  `scripts/ai-dlc/go/ai-dlc gate close` measures it as this check's span in this file, from its
  `<!-- CHECK_LOADED: N -->` anchor line up to the next anchor line (the last
  check's to the end of the file), in characters divided by 4, rounded down, and at least 1; an extension check's is its entry file's bytes divided by 4.

The prose gate-log is unchanged and remains the human/audit trail; this
record is additive. Absence of the file on a consumer simply means audit
tooling falls back to the prose path.

### 13. Announce gate passage.
<!-- CHECK_LOADED: 13 -->

Record 13 `PASS` with the other lead rows: `scripts/ai-dlc/go/ai-dlc gate close` refuses without it.
Output a brief line to the conversation only AFTER Checks 14 and 15
below have also passed, which is when that close exits 0.

"Gate [name]: PASSED — all checks passed — proceeding to [next phase]"

Include the check count so the human can verify completeness at a glance.

When any check FAILs due to a HARD_BLOCK resolution, the gate
log entry MUST include `hard_block_fail: true` and cite the
HARD_BLOCK ID from `docs/escalations/pending.md`. `scripts/ai-dlc/go/ai-dlc gate close` writes
`hard_block_fail: true` when a row closes at `FAIL` (a waived row leaves it `false`); the lead adds the ID below the entry's last row.

### 14. Update pipeline snapshot.
<!-- CHECK_LOADED: 14 -->

**At every gate `scripts/ai-dlc/go/ai-dlc gate close` writes this check's rows.** It makes ONE `scripts/ai-dlc/go/ai-dlc snapshot update` call that sets `last_gate_passed` (`<gate-id> (<UTC timestamp>)`), `current_step_file` (the `--step` the gate was opened with, the step that invoked the gate), `branch` (from `git branch --show-current`), the Recent Activity entry and the Context Reminders fields copied from the context sensor's sidecar (`_gate-procedures.md` "Context reminder threshold check"), then measures the budget with `scripts/ai-dlc/go/ai-dlc gate verdict check artifact-budget --only pipeline-snapshot.md` and puts what it says of the snapshot in the Check 14 row's `evidence` cell. When the snapshot call refuses, nothing is written; when the budget measurement refuses, the snapshot is already updated and nothing else is written. With a sidecar present it writes `context_reminders_sent` and the fired colour's fire pair, creating any of those keys the snapshot lacks; with no sidecar it writes no Context Reminders field, and initializing a field the snapshot lacks stays the lead's (`_gate-procedures.md` "Context reminder threshold check"). It writes no other field and no other section below: those stay the lead's to keep current.

Update `_bmad-output/pipeline-snapshot.md` to reflect the gate passage
and current pipeline state. The snapshot is a living document maintained
throughout the pipeline and is the source of truth for state on handoff,
post-`/compact` recovery, and lead self-orientation.

**Canonical snapshot structure — seven required sections.** Lightweight
markdown, no YAML frontmatter. This is the authoritative definition of
the snapshot's shape (referenced by the SKILL.md Handoff Protocol and by
`route.md` Step 0 on resume). Refresh these sections at every gate, every
write through `scripts/ai-dlc/go/ai-dlc snapshot update` and never an Edit or Write
of the file: `--set current_step_file <step-file> 'Pipeline Position'` (and
`last_completed_step_file`, `last_gate_passed`, `branch` likewise),
`--activity <text>` for the Recent Activity entry,
`--line-add 'Locked Decisions' <text> --bottom` for a new locked decision, and
`--set <key> <value> 'Context Reminders'` for a reminder field the snapshot
lacks:

- **Pipeline Position** — variant; update `current_step_file` (just
  completed), `last_completed_step_file`, `last_gate_passed` (gate name +
  timestamp), and `branch` (refresh from
  `git branch --show-current`, recorded with
  `--set branch <value> 'Pipeline Position'`).
  **`current_step_file` is SINGLE-VALUED and is OVERWRITTEN IN PLACE.** Edit
  the existing bullet; never add a second live one above or below it. A
  superseded position is recorded under a LABELLED key — `(prior)`,
  `superseded`, or `retained history` in the key, before the colon — or it is
  not recorded at all. Three readers resolve this field
  (the recover hook, the continue hook, and
  `scripts/ai-dlc/go/ai-dlc check mandatory-rules`); on two live bullets naming different step
  files every one of them now REFUSES rather than taking whichever came
  first, so a post-compact recovery loses its mandate and its gate, and the
  retro's position check SKIPs instead of deciding.
  Plus any handoff-only resume instruction
  not derivable from the other fields (e.g., a bg watcher PID the
  successor must re-arm), recorded with
  `--set resume_instruction <value> 'Pipeline Position'`, so that a bare `/ai-dlc resume` is
  self-sufficient. This section also carries the **routing record**
  written once by `route-fresh-start.md` Step 6 and never rewritten after: the
  verbatim request and the routing signals Check 27 re-adjudicates —
  `user_request_verbatim`, `user_request_cite`, `bug_signal_present`
  (yes/no), `carryover_or_sprint_signal_present` (yes/no),
  `clarification_asked` (yes/no/n-a), `scope_confirmed`
  (confirmed/corrected/timed) and `scope_confirmed_cite`.
  `scope_confirmed` records what the operator did at the Rule 3(d)
  sprint-scope pause point, and `scope_confirmed_cite` is the `SHA256:` of
  the `operator-answers-history.md` entry holding their selection, or the
  literal `none`. That hash covers the ANSWER alone: the question was
  lead-authored, and a lead permitted to cite its own question passes a
  provenance check by talking to itself. `scope_confirmed` has no `n-a`
  value — the pause point is unconditional, so an absent confirmation is a
  missing one rather than an inapplicable one. `user_request_verbatim` is the only
  on-disk copy of the operator's original request; without it the fresh
  gate-adjudicator that Check 27 escalates to cannot re-classify the routing
  decision. `user_request_cite` is the `SHA256:` of the
  `operator-requests-history.md` entry it was copied from, or the literal
  `none` — it is what distinguishes the operator's own bytes from a lead's
  account of them, and a routing record whose verbatim field is a paraphrase,
  a summary, or a pointer to another artifact cannot carry a resolving hash.
- **Sprint Context** — sprint ID; stories in scope with
  statuses, synced with `sprint-status.yaml`
  (stories_completed_this_sprint, stories_in_progress,
  stories_not_started); `validation_intensity` (full | standard |
  carry-over-single | lightweight). Update sprint_id if it changed. If `is_ui_epic` was
  determined during this gate's step (set in `stories-test-strategy.md`
  Step 7), record it here so `deploy-validate.md` can read it from the
  snapshot after a handoff or `/compact` rather than re-detecting.
- **Recent Activity** — last ~10 entries of gate passages, significant
  commits, key artifacts touched. Insert a one-line entry at the TOP (newest first) for this gate
  passage (gate name, timestamp, key artifacts touched); older entries
  can be pruned.
- **Open Items** — unresolved triage items, pending human decisions,
  outstanding adversarial review findings; refresh from current state of
  `docs/escalations/pending.md` and any open triage items.
- **Locked Decisions** — locked requirements and human-flagged direction
  changes the lead accepted; append any new ones confirmed during this
  gate.
- **In-Flight Teammates** — one row per teammate the lead may still need
  to reach: `agent name | role | deliverable path | dispatched-at |
  status`, where `status` is `in-flight`, `delivered-reachable` or
  `stopped`, and `dispatched-at` is the output of
  `scripts/ai-dlc/go/ai-dlc round wait-dispatch-ts <agentId>` (the
  timestamp of the dispatch's spawn-ledger row), never a clock reading; `-` stands there only when no record tells the time. A row is
  written at dispatch as `in-flight` by the hook; at join it becomes `delivered-reachable`
  if the teammate is still alive and may be messaged again, and is
  **DELETED** once it will not be (see `_gate-procedures.md` "Sub-step
  snapshot update"). A teammate STOPPED before it delivered takes `stopped`
  and **keeps its row** — `steps/handoff.md` step 1 requires that, because a
  successor session cannot tell a deleted row from a teammate that never
  existed. That row has one reader and is DISCHARGED by it: the successor
  deletes it at its first snapshot write after the resume (`route.md`), so
  `stopped` is a handoff-to-resume record and never permanent history. A
  `stopped` row is also SKIPPED by every wait-beat and re-dispatch rule — its
  deliverable is absent because it was stopped, and re-arming it would restart
  work an operator ended. Reachable bounds WHETHER you can message it; Rule 28
  bounds WHAT that message may carry. An empty table is normal and means nothing is in
  flight.
  **Rows only. No prose, no struck-through history** — `status` is how a
  row says it has delivered. `scripts/ai-dlc/go/ai-dlc check artifact-budget` fails on a
  struck row. Recent Activity and the gate log already record what a
  teammate delivered; this section records only whether the lead can
  still reach it. The section is bounded by the teammates that exist.
  **A row whose `deliverable path` cell is blank FAILS this gate.** No program judges that cell, so the lead reads it before running `scripts/ai-dlc/go/ai-dlc gate close` at this gate. That row
  cannot be joined — `scripts/ai-dlc/go/ai-dlc round wait` rejects a blank target outright —
  so it records a teammate the lead has no way to reach, which presents as
  teammate death rather than as the malformed dispatch it is. A blank cell means
  the brief did not name a file, which Rule 20 forbids; the remedy is to re-issue
  the dispatch with the path stated, not to invent a path for the row.
- **Context Reminders** — `context_reminders_sent` (none | yellow |
  red), `last_yellow_fire_tokens`, `last_yellow_fire_turns`,
  `last_red_fire_tokens`, `last_red_fire_turns`. `scripts/ai-dlc/go/ai-dlc gate close`
  copies these from the context sensor's sidecar
  (`_gate-procedures.md` "Context reminder threshold check"). The sensor
  measures and fires; this gate only records what it did.

A lead that cannot address a teammate must not conclude the teammate
died. Being unreachable is not evidence of death — neither a lost
`agent_id` nor a wrong-API error is. Re-join on the deliverable path
recorded here; it needs no handle and survives compaction (Rule 29 —
the file IS the handle).

**Context reminder threshold check (required at every gate).** The
context sensor, a Stop hook, measures resident context every turn,
fires the Rule 2(b)/(c) reminder, and owns dedupe and recurrence.
`scripts/ai-dlc/go/ai-dlc gate close` copies the hook's sidecar
`_bmad-output/.context-sensor-state` into the snapshot's Context Reminders
fields at every gate; nothing evaluates a threshold or produces an
estimate. The copy rule is in `_gate-procedures.md` "Context reminder
threshold check". The fields and thresholds remain authoritative here.

The canonical section structure is defined above in this check; see the
SKILL.md Handoff Protocol and Pipeline Snapshot section for the
snapshot's role and rationale (source of truth on handoff / recovery /
self-orientation).

**The Check 14 row's `evidence` cell carries what the budget validator says of the snapshot, its `<n> tok` figure included** — the same way Check 24 cites its command and output. An evidence
cell reading `—` is not a record that the check passed; it is a record that nothing
was measured, and the two are indistinguishable afterwards. Measured in the
reference consumer: 12 consecutive Check 14 rows reading `done after this entry | —`,
across a sprint in which the snapshot went from 99% to 156% of budget.

When the budget measurement above (`scripts/ai-dlc/go/ai-dlc gate verdict check artifact-budget --only pipeline-snapshot.md`, Rule 25(d)) exits 1 or 2, **Check 14 FAILS**. Exit 2 means it could not judge, and its output names the cause, such as an in-flight row whose dispatch time is not known. Exit 1 is any of these independent verdicts:

- **Over budget.** Trim the snapshot (the `Recent Activity` section holds the last
  ~10 entries and nothing more; superseded narrative and handoff appendices move to
  `pipeline-snapshot-history.md`, which is write-only, each with
  `scripts/ai-dlc/go/ai-dlc snapshot update --move-to-history <section> <match>`). Then run
  `scripts/ai-dlc/go/ai-dlc snapshot rotate _bmad-output/pipeline-snapshot-history.md --apply`
  so the destination this trim just fed stays bounded (Rule 25(a)). On a non-zero
  exit, read the rotator's stderr and fix what it names before re-running.
- **Outside the seven-section schema.** The validator names each unknown section.
  Move it verbatim to `pipeline-snapshot-history.md` and delete it here, each section
  with `scripts/ai-dlc/go/ai-dlc snapshot update --section-move-to-history <heading>`. Do **not**
  fold its content into one of the seven — that keeps the bytes and loses the
  finding. A section nothing in core writes is a section nothing in core reads:
  not recovered after compaction, not consumed at any gate, not part of the handoff
  contract.

  **If a PROJECT legitimately carries an additional section** — one its own extension
  layer writes and reads — declare it in `AI_DLC_SNAPSHOT_EXTRA_SECTIONS` rather than
  shadowing this check. The canonical set is data, not a case list. Do NOT write an
  override to widen it: an override replaces this section in full, so it freezes every
  other line here at its `base_sha` and silently shadows away later fixes to them.

- **A stamp later than the current UTC time.** The validator names each `Recent
  Activity` stamp or In-Flight `dispatched-at` cell more than 10 minutes ahead of
  `date -u`. Apply the remedy its first FAIL line prints, without asking and
  before any trim: rewrite each Recent Activity stamp to `date -u` with
  `scripts/ai-dlc/go/ai-dlc snapshot update --line-replace 'Recent Activity' <match> <text>`, and rewrite each
  In-Flight `dispatched-at` cell with `scripts/ai-dlc/go/ai-dlc snapshot update --row-set <agent> dispatched-at <ts>`
  to its dispatch's ledger ts, never from a clock —
  when the agent cell is an agentId, a toolu_ id or a `<name>@<team>`, what
  `scripts/ai-dlc/go/ai-dlc round wait-dispatch-ts <id>` prints; otherwise
  that teammate's spawn-ledger row `ts`. Keep line order, and add the one
  `CLOCK CORRECTION` line it spells. Ranges, approximate (tilde) and
  placeholder stamps, and date-only stamps are not checked.
- **A dispatched-at earlier than its dispatch (`BACKDATED`).** The validator names
  each In-Flight row whose `dispatched-at` precedes its own spawn-ledger dispatch.
  Re-stamp each named row with `scripts/ai-dlc/go/ai-dlc snapshot update --row-set <agent> dispatched-at <ts>`
  from the dispatch itself: when the agent cell is an
  agentId, a toolu_ id or a `<name>@<team>`, what `scripts/ai-dlc/go/ai-dlc round wait-dispatch-ts <id>`
  prints; otherwise that teammate's spawn-ledger row `ts`.
  Never back-date a row to make an older deliverable count.
- **A dispatched-at that is not its dispatch's ledger ts (`LATE`).** The validator
  names each In-Flight row whose `dispatched-at` is not byte-equal to the ledger ts
  of the dispatch its agent cell resolves to, and each `LATE` line names that ts.
  Replace each `LATE` row's `dispatched-at` cell with the ts its line names, through
  `scripts/ai-dlc/go/ai-dlc snapshot update --row-set <agent> dispatched-at <ts>`, then re-run. Never stamp `dispatched-at` from a clock.
- **Superseded content marked in place.** The validator names each line that marks
  content superseded (strikethrough, a bracketed SUPERSEDED annotation, or a bare
  all-caps SUPERSEDED stamp). Move each marked line's superseded content verbatim to
  `pipeline-snapshot-history.md` (write-only, Rule 25a) and delete it here, with
  `scripts/ai-dlc/go/ai-dlc snapshot update --move-to-history <section> <match>`.
- **Struck-through In-Flight rows.** A row is deleted when the teammate will not be
  messaged again, never struck. A teammate that has delivered but is still alive and
  re-messageable gets `status: delivered-reachable` instead.
  Remedy: `--row-delete <agent>` each struck row whose teammate will not be messaged again; give a
  delivered, still-reachable teammate `--row-status <agent> delivered-reachable`.
- **An unrecognised In-Flight status.** The leading token of the status cell must be
  `in-flight`, `delivered-reachable` or `stopped`. A teammate that delivered and will
  not be messaged again has no token: delete its row. A teammate stopped at a handoff
  keeps its row and takes `stopped`.
  Remedy: KEEP the row and set its status cell with `--row-set <agent> status <word>`, where
  `<word>` is exactly `in-flight`, `delivered-reachable` or `stopped`. Do not delete it.

Then re-run `scripts/ai-dlc/go/ai-dlc gate close` with the same arguments as the close it repairs.

A `warn` line (over budget, inside the grace band) does **not** fail the gate — trim
at your next natural pause. See Rule 25(d), "Warn at 100%, block at 100% + grace."
The schema verdict has no grace band: an invented section is never a near miss.

The validator also WARNs when a dated activity entry is filed under a section other
than `Recent Activity`, naming each line. The remedy is to MOVE those lines to
`Recent Activity`; the WARN does not change the exit status and does not fail this
check.

**`--warn-only` is not available here, and "run it with `--warn-only` for now" is not a
deferral this check offers.** The flag exists for `retro.md`'s sprint-end audit, where the
sprint is over and blocking helps nobody. At a gate the sprint is still running and the
artifact is still growing, which is the whole reason the budget is enforced here rather than
only at sprint start. Adding the flag to this invocation converts a blocking gate into a
log line — it is a core edit, and if a consumer genuinely needs it, that is an
`overrides/` entry with a stated removal condition, not a flag quietly appended at the call
site. Reconcile reports have proposed the `--warn-only` route four times across one
consumer's pull series; it was never available any of those times.

The snapshot is the only artifact whose budget is enforced *at gates* rather than
only at sprint start: it is the only one that grows *within* a sprint. Checks 14/15 validate it here; the protocol
whole-reads it (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`), on every resume, and after every compaction
(the recover hook).

A snapshot over budget means the schema stopped being enforced at gate passages.
**The gates that let it grow are the finding — not the file.**

### 15. Verify snapshot reflects this gate.
<!-- CHECK_LOADED: 15 -->

**At every gate `scripts/ai-dlc/go/ai-dlc gate close` runs this check** itself, over the candidate gate-log entry BEFORE it is appended, so an entry whose Check 14 row cites no measured budget line is refused and never written. That arm reads the newest gate section by its heading-block `Timestamp:`, requires its Check 14 row's `evidence` cell to carry the `<n> tok` measurement, and refuses a PASS row whose measurement is past the ceiling (budget plus grace). A refusal prints its `REMEDY` line and the gate does not close. If `scripts/ai-dlc/go/ai-dlc gate close` refuses on Check 15 twice in a row, escalate as HARD_BLOCK — the snapshot writer is broken and the gate should not pass with a stale recovery anchor.

### 16. Stub audit (hot-path files) — content verification.
<!-- CHECK_LOADED: 16 -->

**Scope.** Runs at every gate whose `changed_files` set includes any
hot-path file. Hot-path extensions: `.py`, `.ts`, `.tsx`, `.js`,
`.sh`, `.sql`. Hot-path paths: `.github/workflows/**.yml` (directly
invoked by GitHub Actions).

**Check.** Run `scripts/ai-dlc/go/ai-dlc check stub-audit` over the gate's
`changed_files` set — as arguments, or `--changed-from <sprint-base>`.
Do NOT re-derive the elements by hand: read its exit code, its last line and its counts.

- `0` with no `SKIP empty` line — audited ≥1 in-scope file, no finding. **PASS.**
- `1` — **FAIL.** Each finding names the offending `file:line` and the
  element that rejected it.
- `2` — it could not decide, such as a stub match that needed
  the backlog when no backlog file exists. **FAILS the gate CLOSED.**
- `0` with `SKIP empty` — **it audited NOTHING**, and stderr says
  `EXAMINED NOTHING: no path given counts as audited; this is not a pass`. No path given was
  an in-scope hot-path file. Not a pass: either this check should not have loaded at this gate,
  or the `changed_files` set is wrong. Say which in the gate log.

The script requires FOUR elements in each stub match's comment block
(preceding 5 lines + the matched line): an `Item N` carry-over reference;
that item OPEN or IN SPRINT in
`_bmad-output/planning-artifacts/carry-over-backlog.md`; a `file:line`
reference with DIGITS after the colon; and a `deferral-reason:` clearing
both a length floor and a non-whitespace-density floor. **The regexes are
the script's, not this paragraph's** — it is their one home.

**Record the command, its exit code and its counts line in the gate-log
entry**, along with every path the run reported as dropped or as
resolver-undetermined. A verdict without the counts cannot be told apart
from one that audited nothing.

**Upstream-owned files are OUT of scope**, and the script drops them
BEFORE the elements run: `scripts/ai-dlc/go/ai-dlc paths core <path>`
exit 0 = dropped, exit 1 = consumer-owned and audited, **exit 2 = could
not determine, which is NOT an exemption** — the path stays in scope and
the run reports that the resolver could not answer.

The four elements are unsatisfiable on a core file, in both
directions: element 1 demands an `Item N` resolvable in the CONSUMER's
`carry-over-backlog.md`, and the core guard DENIES the in-place
edit that would add one — there is no `overrides/` shadow and no
`extensions/` entry for a hook, a validator, or the update engine. So a
marker in an upstream file left the gate with no clearing path short of
forking core (Rule 27 forbids it) or an operator waiver on every pull,
and it fired on prose: a comment in the update engine that held
the words `Phase 3` matched `Phase [0-9]`
and failed a consumer's §6 gate four times. Stub discipline for core
files is not waived — it binds in the DISTRIBUTION repo, against its own
backlog, where the edit and the item number both exist.

Do not hand-list the exempt set. `scripts/ai-dlc/go/ai-dlc paths core` derives it from
`core-manifest.md` (fallback `reconcile/setup-sites.md` plus the fixture
entries in `ai-dlc-update/fixture-manifest.md`), and
the edit-time guard asks the same function, so a file the guard protects cannot
be audited here as consumer-authored.

**PASS:** exit 0 with no `SKIP empty` line. **FAIL:** exit 1, exit 2, or a
`SKIP empty` the gate log does not account for.

### 17. Skill-invocation provenance (retro gate + sub-skill-gated gates).
<!-- CHECK_LOADED: 17 -->

**Scope.** Runs at the retro gate unconditionally. Also runs at any
gate where a validation evaluation (bmad-party-mode,
bmad-advanced-elicitation, bmad-review with the adversarial lens,
ai-dlc-adversary-review) was required by the current
phase. Also runs at EVERY implementation gate 3 for each declared folded
bug-fix story (the implementation gate arm below): that obligation is keyed
on the declaration on disk, not on what the gate produces, so an
implementation gate owes it whether or not the gate itself produced a
provenance-bearing artifact. The sprint-review gate runs
`scripts/ai-dlc/go/ai-dlc provenance strays` as its row of this check at every
intensity. A gate that is none of these four runs no arm
of this check. A sharded party round's seats are not a block-bearing evaluation:
the record of a seat is the dispatch guard's spawn-ledger row for its spawn,
written by the hook, and the seat's `scripts/ai-dlc/go/ai-dlc round mark` line (Rule 20 (v)). This check runs
no arm on a seat file. A sharded party round's seat record is joined in the party parts
join and in `scripts/ai-dlc/go/ai-dlc round join-sources`,
which refuse any sharded seat file `<step>-<seat>-<ordinal|cross>.md`
of a cited step that has no `spawn-ledger.jsonl` row of that sprint, role,
`role_contract_cited: true` and shard `<ordinal>/<K>` or `cross/<K>`.

**Block schema (`SKILL_INVOCATION_PROVENANCE v1`).** Owned by
`.claude/schemas/provenance-block.json`. It is rendered into the role files of the agents
that WRITE blocks (`team-roles/adversary.md`, `steps/retro.md`) and loaded by the
parser that READS them (`scripts/ai-dlc/go/ai-dlc provenance check`);
`scripts/ai-dlc/go/ai-dlc sync taught-schema --check` fails the build on any hand-written copy. The
field list is deliberately NOT restated here: this check's verdict is the parser's
exit code, and the lead running the gate writes no provenance block. Rule 20 owns
the `mode: subagent` requirement and names this check; the validator rejects
`mode: solo` unconditionally, per schema.

**`rules.counts_always` — every known evaluation records its residue.** All five
evaluations owe `findings_critical` / `findings_major` / `findings_minor`, not only
the verdict-bearing convergence review. Counts ONLY: a `verdict` is a convergence
exit signal Check 24 orders into a series, so party-mode and elicitation must not
stamp one. These evaluations are MEASURED, not GATED — nothing in this check reads
the values, and a genuine zero is a valid reading.

**Check.** Invoke `scripts/ai-dlc/go/ai-dlc provenance check` against the
gate's primary artifact. An artifact carrying NO block at all is a FINDING by
default, flag or no flag; `--allow-missing` is the only opt-out and it belongs
to a caller that has decided this artifact class carries none. A party seat file
under `_bmad-output/party-mode/s<N>/` is never this check's artifact; an unsharded round's record
`<step>-round.md` in that directory is judged by Check 20a.

- **Retro gate:** run `scripts/ai-dlc/go/ai-dlc provenance check
  docs/retro/s<N>/retro.md` AND
  `scripts/ai-dlc/go/ai-dlc check retro-evidence ai-dlc/retro/sprint-<N> <N>`.
  Both must exit 0. `scripts/ai-dlc/go/ai-dlc check retro-evidence` additionally
  enforces transcript file presence, byte-match against the cited
  SHA, and non-triviality floors (MIN_CHARS, MIN_PERSONAS,
  MIN_PHASES).
- **PRD gate (research-requirements phase):** run
  `scripts/ai-dlc/go/ai-dlc provenance check
  _bmad-output/planning-artifacts/prd.md --require-skill
  bmad-prd`.
  This arm is for the branches where `/bmad-prd` AUTHORS the PRD — greenfield and
  brownfield-b, `research-requirements.md` §2. On brownfield-a and brownfield-c §2
  updates the PRD by hand and nothing invokes `bmad-prd`, so this check has no PRD
  arm on those branches. I32 joins the pin to
  `research-requirements.md` by the parenthetical.
  A PRD stamped `bmad-validate-prd` still passes: BMAD's `bmad-validate-prd` is a
  deprecated shim that forwards here, and the schema's `superseded_skills` records
  that, so the pin accepts either name.
- **Story readiness gate (stories-test-strategy):** run
  `scripts/ai-dlc/go/ai-dlc provenance check <story-file>
  --require-skill ai-dlc-adversary-review` for each story EXCEPT a folded
  bug-fix story.
  **A folded bug-fix story is DECLARED, never self-selected:** it is the story
  named by the `artifact:` field of a per-bug `s<N>/bug-fix-oneshot-<slug>.md`
  provenance block in this sprint's planning slot. That story runs the bug-fix
  arm below instead of this one, and every other story runs this arm and the
  cross-check below. A story cannot opt itself out, because the declaration
  lives in the one-shot's residue, not in the story. **Only the per-bug name
  declares.** A legacy `s<N>/bug-fix-oneshot.md` NEVER declares a folded story
  at this gate: the story it names stays on this arm. The fold architecture
  gate below is the one place a legacy one-shot is read, and it reads it only
  to refuse the name in a variant that runs an architecture step.
  The stories cycle is a CONVERGENCE cycle, so it stamps the native
  identifier. A consumer whose override pins a bmad one-shot name here (the superseded
  `bmad-review-adversarial-general`, or its successor `bmad-review`) — dev/qa/code-reviewer pre-submission
  checks are the usual site — MUST update it in the same pull, or the pinned
  check fails at runtime on the first story of the next sprint.

  Then run the story-provenance CROSS-CHECK, once for the whole batch:
  `scripts/ai-dlc/go/ai-dlc provenance stamp --series
  <path-prefix-of-this-sprint's-stories-adversarial-pass-series> --check
  <story-file>...` over the same story list, folded bug-fix stories left out;
  exit 0 required. `scripts/ai-dlc/go/ai-dlc provenance check` proves the
  block is schema-SHAPED; this proves it is the RIGHT block — every
  batch-invariant field equals the terminal convergence pass (the single source
  of truth) and `artifact_sha` is the current bytes of the story it sits on. It
  is the SAME derivation the writer uses (`--check` re-runs the writer without
  writing), so the check cannot drift from the stamp. This is what closes the
  hole the block was hand-transcribed "per precedent" through: a story block
  invented, copied stale, or edited after the fact FAILS here even though it
  passes the shape validator. Use the SAME `--series` prefix Check 24 takes.

- **Bug-fix story readiness gate (bug-investigation):** run
  `scripts/ai-dlc/go/ai-dlc provenance check <story-file>
  --require-skill bmad-review`, then the CROSS-CHECK
  `scripts/ai-dlc/go/ai-dlc provenance stamp --terminal
  _bmad-output/planning-artifacts/s<N>/bug-fix-oneshot-<slug>.md --profile
  bug-story-provenance --check <story-file>`, where `<story-file>` is the story
  that one-shot's `artifact:` names; exit 0 required for both. This arm runs
  at the bug-investigation gate (the gate `bug-investigation.md` §6 runs,
  before any dev dispatch) AND, for each folded bug-fix story, at the
  stories-test-strategy gate. A story folded after that step (`route.md`
  Step 4's direct fold) runs it inside `bug-investigation.md` §4, straight
  after the stamp and the fold architecture dispatch and before any dev
  dispatch, because that is the last point at which the story body is the one
  the stamp hashed. It does NOT run at an implementation gate that
  `implementation.md` runs: the implementation gate arm below replaces it
  there. At the bug-investigation gate ONLY, a sprint
  whose one-shot predates the per-bug name reads `s<N>/bug-fix-oneshot.md`
  here.
  The bug variant's §4 review is a ONE-SHOT, so the block carries NO `verdict`
  and cites the bmad skill rather than the native one — which is why it needs its
  own arm and its own profile. `--profile bug-story-provenance` is not optional:
  the default profile pins `ai-dlc-adversary-review` and demands
  `EXIT_CONDITION_MET`, so it refuses every bug story by construction. Check 24
  self-skips this gate for the same reason (a one-shot stamps no verdict); the
  provenance obligation does not go away with it.

- **Implementation gate, declared folded bug-fix stories (implementation):** at
  implementation gate 3, the one implementation gate that runs gate validation, for
  each declared folded bug-fix story, run exactly two things: the shape
  validator on the story,
  `scripts/ai-dlc/go/ai-dlc provenance check <story-file> --require-skill bmad-review`,
  and the fold architecture gate below. Both exit 0. Never run the
  bug-fix arm's CROSS-CHECK here. `implementation.md` has the dev write Scope
  Verification, the Dev Agent Record and `Status:` into that story before gate1,
  so the story's bytes have moved by design since the stamp, the cross-check's
  `artifact_sha` no longer matches them, and it fails every correctly executed
  story. The cross-check already ran, before any dev dispatch, where the story
  was folded. The fold architecture gate is its ONE
  `scripts/ai-dlc/go/ai-dlc check fold-architect` command, which runs the
  residue's shape check itself; run no separate command on the residue. Once
  per gate, and whether or not any story is declared folded, when a legacy
  `s<N>/bug-fix-oneshot.md` is present in the slot, also run that same fold
  command on it as the fold architecture gate below spells it (residue
  `s<N>/fold-architecture.md`), exit 0 required, so a legacy name in an
  architecture variant is refused here too rather than silently declaring
  nothing.

- **Fold architecture gate (bug-investigation):** for each folded bug-fix story,
  wherever the bug-fix arm above runs for it and at every implementation gate
  3 after, the architect that `bug-investigation.md` §4 dispatches writes
  `_bmad-output/planning-artifacts/s<N>/fold-architecture-<slug>.md`, the same
  `<slug>` as the story's `s<N>/bug-fix-oneshot-<slug>.md`. Call that file
  `<residue>` and the one-shot `<one-shot>`. Run this ONE command,
  `scripts/ai-dlc/go/ai-dlc check fold-architect <residue> <one-shot> --ledger _bmad-output/spawn-ledger.jsonl --route .claude/skills/ai-dlc/steps/route-fresh-start.md`;
  exit 0 required. Run nothing else on the residue: the script runs the residue's provenance
  shape check itself, the one `scripts/ai-dlc/go/ai-dlc provenance check` runs with
  `--require-skill bmad-review`, and ONLY when the fold is
  owed and its join has passed, so a variant that owes no fold never reads a
  residue it never writes. Do not pass `--variant`: the script reads
  `pipeline_variant` from `_bmad-output/pipeline-snapshot.md` itself, and with
  neither it holds the fold OWED. It joins the residue's `tool_use_id`
  to an `architect` dispatch in this sprint, made at or after the one-shot, and
  cited by no other fold residue, and requires the residue's `artifact:` to name
  the story the one-shot names. It prints `NOT-OWED` for a variant with no
  architecture step, and `SKIP-PRE-ADOPTION` for a sprint whose ledger predates
  `tool_use_id`; neither is a PASS. An unknown variant is refused.
  **When a legacy `s<N>/bug-fix-oneshot.md` is present in the slot, run the
  same command on it as well**, once per gate, at the bug-investigation gate
  and at every implementation gate 3, whether or not any story is folded, with
  `<one-shot>` that file and `<residue>`
  `_bmad-output/planning-artifacts/s<N>/fold-architecture.md`. The legacy name
  still declares no folded story to any other arm of this check; this is the
  one place it is read. It is read here so that renaming a one-shot to the
  legacy name is REFUSED in a variant that runs an architecture step rather
  than silently leaving its fold undeclared, and the script decides that
  against the variant: FAIL in an architecture variant, `NOT-OWED` in `bug`.

**PASS:** all required provenance scripts exit 0. **FAIL:** any
script reports a missing block, malformed field, unknown skill,
`mode: solo` on any block, missing transcript file (retro
only), or SHA byte-mismatch (retro only).

### 18. Per-class test-debt audit.
<!-- CHECK_LOADED: 18 -->

**Scope.** Runs at sprint-review gate. Reads
`_bmad-output/audit-anchors.md` to determine the prior-sprint retro-PR
merge SHA.

**Check.** First run `scripts/ai-dlc/go/ai-dlc check audit-entries
_bmad-output/audit-anchors.md` — it enforces every entry conforms to the
canonical schema (`.claude/schemas/audit-anchors.json`). A non-zero exit FAILS
this check CLOSED (a malformed entry is a schema regression, not a clean file).
`scripts/ai-dlc/go/ai-dlc check audit-entries` deliberately does NOT require the rendered header — a consumer whose
file predates this schema is not wedged here; its next retro (Step 5b) re-seeds
and full-validates the header. Then resolve the audit base with
`scripts/ai-dlc/go/ai-dlc check prior-anchor
_bmad-output/audit-anchors.md <current-sprint-number>` — it does the minus-one,
finds that entry, resolves its `sha` to a commit and prints it on stdout as
`<prior_sprint_sha>`. Do not read the file and decide this by eye: every term is
decidable and the exit code IS the verdict. Non-zero FAILS this check CLOSED, on
stderr naming which cause fired (no entries, no entry for the prior sprint, a
`sha` still on its PENDING placeholder, or one resolving to no commit here);
silent skip on a missing audit-anchor is forbidden. Exit 2 is a malformed
invocation, NOT a missing anchor — fix the argument and re-run.

The prior sprint may have ended without a retro-PR merge. Its entry then carries
`close_reason: reset|abandoned|phased` and a `sha` that is the commit that sprint stopped
at, written by `scripts/ai-dlc/go/ai-dlc check audit-close` (retro.md Step 5b) or, for `phased`, by
`scripts/ai-dlc/go/ai-dlc deploy route next` (deploy-validate.md section 7). That resolves like any other
anchor and this check PASSES on it; the resolver prints a NOTE naming the reason,
so the audit window's lower bound is never silently a non-merge. **This is not an
exemption path** — a sprint with no entry at all still fails this check CLOSED,
and a close record whose sha does not resolve is refused at write time.

For each per-class test category audit applicable to the current
sprint (categories defined by the project), run
`<audit-script> --since <prior_sprint_sha>` over the project's test
directories. Capture PASS/FAIL per category in gate-log entry.

**PASS:** every applicable category audit reports PASS or
ACCEPT-WITH-RATIONALE. **FAIL:** any category reports
REFACTOR-IN-SPRINT (must be addressed before gate close) OR no
`audit-anchors.md` entry exists for prior sprint.

**Producer mandate.** `retro.md` Step 5b at sprint close MUST append
a new entry to `_bmad-output/audit-anchors.md` with the current
sprint's retro-PR merge SHA. The schema is canonical in
`.claude/schemas/audit-anchors.json`; the file header is RENDERED from it by
`scripts/ai-dlc/go/ai-dlc check audit-render` and enforced by `scripts/ai-dlc/go/ai-dlc check audit-anchors <file>` — it
is NOT defined by the live header or the (reference-only) template.

### 19. Self-reflexive Gate 2 self-discrimination map application.
<!-- CHECK_LOADED: 19 -->

**Scope.** Runs at every Gate 2 (code-review gate) for any PR
carrying acceptance criteria flagged as discrimination-evidence ACs
— specifically (a) PRs that flip a CI gate from advisory to
enforce-fail-on-detect, (b) PRs that introduce or modify a CI
detector regex/awk/script, and (c) PRs whose ACs explicitly require
the reviewer to cite FAIL→PASS run-ID evidence. SKIPS at all other
gates.

**Check.** Reviewer's draft Gate 2 verdict MUST cite by-name
application of the `code-reviewer.md` Self-Discrimination Map
section to each discrimination-evidence AC under review. Citation
format: a verdict line that names which of the three failure
patterns (Pattern 1 reviewer-asserts-without-rerun, Pattern 2
ancestor-check-fabrication, Pattern 3 rubber-stamp-without-REPL)
were checked against the draft, with the disposition for each.

A reviewer-PASS verdict on a discrimination-evidence AC without the
self-discrimination map citation FAILS this check.

**PASS:** every discrimination-evidence AC in the PR has an
accompanying map-citation block in the Gate 2 verdict, and each
named pattern is dispositioned (CLEAR, REVISED, or N/A with one-
line rationale). **FAIL:** any discrimination-evidence AC carries a
PASS verdict without map citation, OR the citation block omits one
of the three named patterns.

**Reference.** Map content + the three failure patterns are defined
in `.claude/team-roles/code-reviewer.md` "Self-Discrimination Map"
section. This check enforces application; the reviewer role file
owns the pattern definitions. No content duplication.

**Core-path wiring-citation extension.** Also at Gate 2: when the PR's
diff adds or changes a public function on a primary deliverable path (a
non-test source file on the sprint's deployed-product path), the
reviewer's PASS verdict MUST cite, per such function, EITHER (i) a
traced non-test caller — the `grep -rn "<name>" <source-root> | grep -v
/tests/` result showing more than the definition line — OR (ii) a
mutation-RED wiring test that drives the real entrypoint (call site
removed → test RED, captured run) for any function whose spec or ADR
says it runs in / is called from a loop, scheduler, or entrypoint. A
reviewer-PASS on such a function citing NEITHER FAILS this check: an
inert-feature defect (a function implemented and unit-tested but never
invoked in production) slipped through Gate 2. This is the gate-side
meta-check that the orphaned-function / core-path wiring enforcement was
actually applied — the reviewer severity is owned by
`.claude/team-roles/code-reviewer.md` "Orphaned Function / Core-Path Wiring
= Critical", the QA-inspection counterpart by `.claude/team-roles/qa.md`
"Orphaned-function / core-path wiring (HARD GATE)", and the seam
non-deferral rule by `sprint-review.md` "Core-path seam non-deferral";
this clause verifies the PASS verdict carries their evidence, exactly as
the self-discrimination clause above verifies the map was applied.
**False-positive cost:** low — the reviewer already runs the caller
trace, so this requires only that the verdict cite evidence it already
holds; a PR adding no public function on a deliverable path is N/A.
**Removal condition:** when a CI orphaned-function detector fails the
build on any un-wired new public function, making the reviewer citation
redundant.

### 19m. Self-Discrimination Map patterns named and dispositioned? (implementation gate 3)
<!-- CHECK_LOADED: 19m -->

The script half of Check 19's map citation; Check 19 owns the rule, which no gate adjudicates: the code reviewer applies it at Gate 2.
At implementation gate 3 `scripts/ai-dlc/go/ai-dlc gate arms` runs `scripts/ai-dlc/go/ai-dlc check gate3-tables 19m --review <file>` on the
story's latest gate-1 code review as `scripts/ai-dlc/go/ai-dlc gate transition` resolves it. When that review has a `Self-Discrimination
Map` heading, Pattern 1, 2 and 3 must each be named, each with CLEAR, REVISED, N/A or not matched, in the map or
elsewhere in the review; otherwise it FAILs. No review, no map heading, review files under several index forms, or
a map that names no pattern and says N/A, SKIPs.

Where it would SKIP and a map heading stands below a code fence that is never closed, it FAILs and names the fence's line.

### 20. Validation-intensity compliance (all planning gates).
<!-- CHECK_LOADED: 20 -->

**Scope.** Fires at every planning-phase gate AND at the sprint-review
gate. Skips for implementation, deploy-validate, and retro gates. The
minimum this check resolves is sourced per gate type: at a planning gate
it is the row **SKILL.md Rule 8's intensity table** gives for the
declared intensity; at the sprint-review gate that table has no row to
resolve, and the minimum is the one `sprint-review.md` declares for
itself — its Step 1 Sprint-Level Adversarial Review, owed at every
intensity, plus its Step 2 Sprint-Level Party Mode except where that
step's own intensity gate skips it. Read that step and resolve the
sprint-review minimum there, so a change to the step changes this check.

**Check.** Read `validation_intensity` from the pipeline snapshot's
Sprint Context. Resolve that intensity's minimum from the source
**Scope** names for this gate type; at a planning gate that is
**SKILL.md Rule 8's intensity table** — the `Minimum cycle per planning
artifact` column is the single source, and this check deliberately does
not restate it. Confirm the validation cycle run at this gate invoked at
least every evaluation that minimum names. SKILL.md is resident at every
gate, so the table is always readable here.

An architecture gate that reaches a NO-CHANGES-NEEDED assessment MAY
skip the validation cycle (fast-track) under `lightweight`, or at ANY
intensity when every `architecture_impact:` line of this sprint's
`_bmad-output/planning-artifacts/s<N>/architecture-impact.md` reads
exactly `architecture_impact: none` — `architecture.md` §4 carries the
predicate, and this check RUNS it against that file rather than reading
the gate log's claim; the file absent or any line not `none` means no
fast-track was available and the declared minimum was owed. The gate log
entry MUST record `validation_intensity: <level>` and
`minimum_met: true|false`, and when the fast-track was taken on declared
no-impact, `fast_track: architecture-impact-none` plus the impact file's
path. The check FAILS if the declared minimum was not met. Declared intensity MUST NOT
reduce the always-required floors — carry-over-eval Party Mode, retro
Party Mode, and deploy-validate smoke remain mandatory at every
intensity. At the requirements gate, one validation cycle run over the
brief, the spec kernel and the PRD as one subject satisfies the
per-planning-artifact minimum for all three. On `carry-over` the
requirements step runs no gate, and the architecture gate confirms that
cycle's minimum as well as its own.

**Minimum mechanism (Rule 26(c)).** Failure caught: a planning gate that
under-ran its declared intensity by SKIPPING an evaluation its row names,
or a sprint-review gate that skipped one its own step owes at the
declared intensity, silently downgrading operator-selected rigor. False-positive cost: a sanctioned fast-track
(architecture NO-CHANGES-NEEDED) counted as a miss — resolve by
recording skip provenance in the gate log, not by failing. Removal
condition: retire once validation-cycle invocation is made structurally
unskippable per intensity.

**Graph→distribution number mapping.** This is graph's Check 21
(validation-intensity) absorbed as distribution **Check 20**; recorded
so a future graph reconciliation does not re-flag it as new.

### 20a. Party-round seat files (planning, story and sprint-review gates).
<!-- CHECK_LOADED: 20a -->

**Check.** The gate runs `scripts/ai-dlc/go/ai-dlc round seats-owed --sprint <N> --step <step file>.md`;
exit 0 required. It derives every seat file the step's party rounds owe from the step's seats and fails when one
is absent, unfinished, closed for another step or seat, or, for an unsharded round, closed under another shard word
or without the round record `<step>-round.md`. A round the declared intensity or the architecture fast track does
not owe is skipped by name, and so is a round whose seat files were all last changed and committed before this row was
installed, a partial one too.

On the files axis a sharded round owes every seat at every part that the spawn rows and closing lines of the seat
files that are there state, the largest number stated, and the sprint's count of story files only where none states one. An unsharded round owes
each seat's file, all closed under one `1/1 <story file name>`.

On the files axis the round's coverage is judged over its cover record `<step>-cover.md`: a story the record names that
a seat does not cover fails the row while the sprint still holds it. A story added after the round, and a recorded
story the sprint no longer holds, are printed in a NOTE. A round with no cover record is
printed in a NOTE, its coverage not judged.

### 21. Test-strategy deliverable presence (sprint-review gate).
<!-- CHECK_LOADED: 21 -->

**Scope.** Runs at the sprint-review gate for any sprint that produced a
test-strategy deliverable (`stories-test-strategy.md` Step 5). Skips
sprints with no test-strategy artifact.

**Citation set.** The citation set is each story file's
`## Strategy Test IDs` table, in the shape `stories-test-strategy.md`'s
Strategy Test IDs Table section prescribes:

| Strategy id | Case | Kind | Resolves to |
|---|---|---|---|

A Dev Agent Record's prose mention of a test is not a citation.

**Check.** For EVERY test id the test strategy names as a required
deliverable, and for every lettered case `(a)`, `(b)`, … its strategy row
lists, confirm: (a) a `## Strategy Test IDs` row exists for that id and
that case letter; (b) for a `test` row, the node id in `Resolves to`
exists on disk — resolved by grep/collection of that node, not by the
presence of the name in prose; (c) for a `predicate` or `deploy-time`
row, `Resolves to` names the predicate or the deploy-validate step that
discharges it. A case letter with no row, a `test` row whose node is not
on disk, or a row whose `Resolves to` is empty FAILS this check.
Fail-closed: a test-strategy deliverable that cannot be resolved to a
named-and-cited test is a gap, not a pass.

**PASS:** every strategy id and every lettered case resolves through a
`## Strategy Test IDs` row, each `test` row to an on-disk node. **FAIL:**
any case letter has no row, any `test` row's node is missing on disk, OR
the strategy names tests but no story carries the table. **SKIP, saying
so:** the strategy artifact exists but carries no test-id table, so
there is no id set to resolve. Record the SKIP with that reason; it is
never a PASS.

**Minimum mechanism (Rule 26(c)).** Failure caught: a test the strategy
promised that was never written (or was written but never run/cited), so
the sprint closes claiming coverage it does not have. False-positive
cost: one grep-resolve per named test plus a DAR citation scan — cheap,
mechanical. Removal condition: retire once the test strategy is generated
as executable references (each named test is a collectable node) so
presence is structurally guaranteed.

**Graph→distribution number mapping.** Absorbed from graph's Check 33
(cross-story test-strategy §3 deliverable presence) as distribution
**Check 21**; recorded so a future graph reconciliation does not re-flag
it as new.

### 22. Teammate-spawn role binding (implementation gates only).
<!-- CHECK_LOADED: 22 -->

**Scope.** Runs at implementation-phase gates for any gate whose sprint
dispatched teammates via the Agent tool (dev, dev-escalated, code-reviewer,
qa, or a `protected-path-editor`). Skips gates with no Agent-tool spawn.

**That list is the gate TRIGGER, not the row scope, and the two are
different sets.** Rule 19 binds every team role, so the check judges every
ledger row that CITED a role contract or whose role is declared in
`aiDlcRoles` — an `adversary` or `remediator` dispatch is in scope. What is
NOT in scope is a dispatch of an agent type AI/DLC declares no role for:
the guard records `general-purpose`, `fork` and the harness's other built-in
types from `subagent_type` alone, and they carry no contract to cite and no
role file to resolve. Those rows are counted and named in `COUNTS:`, never
judged.

**THE FILTER'S JOIN KEY IS THE FIELD THE VIOLATION CORRUPTS, so read the
`NOTE:` lines, not only the roles.** A lead that dispatches a real team role
with `subagent_type: general-purpose` and no contract citation produces a row
whose `role` reads `general-purpose` — the violation and the scope key are the
same field, so the role list cannot surface it. The script reads the dispatch
NAME as a second signal and NOTEs every skipped row named after a declared
role. **Each of those is yours to disposition in the gate log**: say whether it
was that role dispatched without its Rule 19(b) citation, or a utility that
merely shares the name. It is a NOTE and not a FAIL because a consumer utility
genuinely named `dev-*` would be a false failure on correct data — the exit
code does not carry this, and the adjudicator does.

A real team role appearing in the out-of-scope ROLE list is a different and
rarer thing: it means the settings file has lost its `aiDlcRoles` entry for it.

**Check.** `_bmad-output/spawn-ledger.jsonl` is written by
the dispatch guard at PreToolUse, one row per role-bound Agent/Task
dispatch. It is the source of record, NOT the gate log's spawn table: the
table is authored by the lead about its own conduct, and a lead that
mis-dispatched cannot vouch for its own dispatch.

**That is a CONVENTION, not a guarantee — the file is append-only and any
session can write to it.** A row the guard did not write has none of the
guard's schema, and its absent fields are not observations: a missing
`role_contract_cited` would read as a Rule 19(b) violation on a dispatch that
never happened. The guard stamps `v` on every row, so a row without it is
counted and its roles named separately, never judged. **A non-zero count there
means something appended to your spawn ledger** — worth finding, and not a
finding about any teammate. Run:

```
scripts/ai-dlc/go/ai-dlc check spawn-ledger \
  --ledger _bmad-output/spawn-ledger.jsonl --sprint <N> \
  --probe _bmad-output/subagent-context.jsonl \
  --settings .claude/settings.json
```

Record its `party seats judged as shardable:` line with the `COUNTS:` block, which runs from the
`COUNTS:` line through the `remediated=` line. An exit 0 that prints
`WARN: no role file in <dir> declares a party seat` instead judged no persona's shard declaration.

**`--probe` IS WHAT MAKES THE EFFORT ARM REACHABLE, AND WITHOUT IT THAT ARM
CANNOT FIRE AT THIS GATE.** Without the flag, or with the file it names absent,
the effort join yields empty, so every row is counted `pending` on the `effort:` line and none can
become a violation — a clean-looking verdict over an arm that never ran, which is
this repository's recurring defect. `subagent-context.jsonl` is written by
the subagent probe hook into the same `_bmad-output/` the ledger lives in,
one row per teammate stop, and its rows carry the `tool_use_id` the join keys
on. The file is absent before the sprint's first teammate returns; the
validator counts the rows as pending when the file is absent, so the
flag is safe to pass on every run, but a file that is there and cannot be read, or that holds a
line that is not one JSON object, is exit 2. The `tier:` line of the `COUNTS:` block names which state it
was in. A run that omits the flag reports `no --probe was given` on that line —
read that as "the effort comparison did not happen", never as a pass.

It filters to this sprint, drops the out-of-scope rows named above, and
decides all three Rule 19 comparisons per remaining row:
**(a)** the teammate ran on its role's pin **as it stood when the teammate was
dispatched**. A row carrying `tier_pinned` (the key the guard resolved at dispatch)
is judged by the model its own transcript recorded in the `--probe` file, joined by
`tool_use_id`; with no joined row it is PENDING, and a pin changed since is a
`NOTE:`, never a failure. A row without `tier_pinned` is judged as before:
`model_bound` — the value the guard actually bound, not a self-report — against
`aiDlcRoles.<role>.model` as it reads now; **(b)** `role_contract_cited` is `true`; and
`role_file_readable` is not `false`, which is Rule 19's fail-closed case.

**`role_contract_cited` records DELIVERY of the Rule 19(b) line, by one of two
carriers, and `contract_via` names which:** `prompt` when the dispatch prompt
names `team-roles/<role>.md` (as the lead wrote it, or as the dispatch guard
put it at the head of the prompt because the selected definition was not a
current carrier for the session), `definition` when the dispatch is
definition-bound and this session's start-up copy of the `.claude/agents/<role>.md`
it selects carries that role's rendered line and embeds the current role file. `null` means neither carried it, and that row FAILS. Both are
recorded at PreToolUse, so neither proves the spawn launched (another hook can
still deny it) and neither proves the teammate read its role file. Do not read
`contract_via: definition` as weaker than `prompt`: both put the same line in
the teammate's context. Rows written before the guard recorded `contract_via`
carry `false` for definition-bound dispatches whose definition did deliver the
line. The validator does not re-read them, and they clear only through the
repair or four-arm disposition below. **The
pin rule is the script's, not this paragraph's** — it and the dispatch guard ask one
function, so the gate cannot classify a binding differently from the hook
that made it.

**Exit 0 without a `SKIP` line = clean. Exit 1 FAILS**, clearable only by the disposition
below — repair for a missing Rule 19(b) citation, an invalid serial exception or an S4 cover miss,
the four-arm path for every class — which covers every class of recorded violation that reaches this exit
code: a Rule 19(a) tier mismatch, a missing Rule 19(b) role-contract citation,
an unreadable role file, an effort mismatch, and an **invalid serial
exception** (arm S3: a shardable row whose `shard:` line named a Rule 28
exception outside the four, recorded as `invalid-exception`; the script prints
the brief's own text from `shard_raw`; the dispatch guard refuses such a
dispatch before writing a row, so S3 meets such a row only from a guard older than that deny; the guard likewise denies, before it writes a row, a G=1 cross dispatch whose brief omits a section ordinal (the S4 subject), so the repair path below is for old rows and for the guard's fail-open cases). S3 is decided before the nothing-compared answer, so it
fails a sprint whose rows are all outside Rule 19 scope too. **Exit 2 FAILS** — a fumbled
invocation, or an unreadable settings.json, ledger or probe;
nothing was compared. **Exit 0 with a `SKIP` line says nothing was compared** — either
`PRE-LEDGER:` with `SKIP pre-adoption`, or `NO ROLE-BOUND ROWS:` with `SKIP empty`, where
every in-sprint row was out of scope; it is not a pass in
either case. **The disposition is in the script's own message, which names
which branch fired and what to fall back to; this file does not restate it,
and an earlier revision said "handled below" of a paragraph that does not
exist.** Record that message in the gate log. **Record the command, its exit code and its `COUNTS:` block in the
gate-log entry.** A verdict without the counts cannot be told apart from one
that examined nothing.

A `model_requested` that disagrees with `model_bound` is a Rule 19(a) slip the
guard caught before the work ran; the script reports it as `NOTE:` and does not
fail. Do not evaluate the key, the string `aiDlcModels` maps it to, the effort,
or how an escalated role's values compare to its base role's — per Rule 19(a)
those are operator config, and an equal or lower escalated value is not a
finding.

**Dispositioning a recorded Check 22 violation that already happened.** A spawn
that ran on the wrong tier, or with no contract cited, or against an unreadable
role file, or at a level nothing bound, or under an invented serial exception is
a fact about the past. No later action
changes it, so without a clearing path this check fails forever on a sprint where
it fired once — the gate becomes unpassable by any consumer action, which is a
defect in the check and not a finding about the sprint. (Exactly that happened: a
`protected-path-editor` ran on a model other than its configured one, the lead
self-reported it, and four gate attempts failed with nothing anyone could do —
the operator could not clear it either, because this check did not read the
escalation where an authorization would live.)

**Three classes clear by REPAIR, with no escalation entry and no operator line:**
a **missing Rule 19(b) citation** (class (i), `role_contract_cited=false`), an **invalid serial exception** (class (ii), arm S3) and a **one-cross coverage gap** (class (iii), arm S4: a G=1 cross agent
whose brief omits a section ordinal of 1..K). Repair means the lead
re-dispatches V's role with a brief carrying a line-anchored
`remediates: <V tool_use_id>`. For class (ii) that brief also carries a real
`i/N` or `cross/...` shard line; `none (<n>)` does not count, because a cited
exception is a self-declaration and stays on the four-arm path. For class (iii)
that brief carries a parseable cross shard line naming every ordinal 1..K, so R is
not itself flagged by arm S4. The re-dispatched
teammate (R) must RUN: R counts only when its `tool_use_id` joins a row in
`subagent-context.jsonl`, and an unjoined R is printed as PENDING
(`pending-remedy=<n>`) and remediates nothing. R must be of V's role, in the same
sprint, LATER than V in ledger order, itself clean on V's class, and name exactly
one V with one `remediates:` line. When the validator then exits 0 it prints
`REMEDIATED: <V> by <R> (<class>)` for each pair and `remediated=<n>` on
the last line of the `COUNTS:` block. Remediation suppresses only the class (i), (ii) or S4 cover increment on V; any
other violation on the same row still fails.

The lead then writes the resolution record the series validator requires for a
FAIL→PASS check, `gate-implementation-resolution-p<M>.md`, where M is the pass
that recorded the FAIL. It carries the three fields
`scripts/ai-dlc/go/ai-dlc check adjudication series` reads, each opening its own line with the colon immediately after:
`disposition:` (repaired by re-dispatch), `edit:` (each R, its `remediates:`
target V, and the re-dispatch it was), and `derivation:` (the validator command,
its exit 0, the `REMEDIATED:` lines and the `COUNTS:` block). The verdict is
recorded **PASS**, with no `waiver_id`, and its reason cites the `REMEDIATED:`
lines and the block's `remediated=<n>` so a repaired sprint is distinguishable from a clean one.

**The residual, stated plainly:** this clear attests that a re-dispatch of V's
role RAN, is clean on V's class, and was declared by the lead as V's remedy. It
does NOT attest that the output was verified. A V that carries neither a
`tool_use_id` nor a distinct dispatch `name` cannot be remediated this way, and
the validator's FAIL text says so.

The four arms below are the alternative for those three classes and the ONLY path
for every other class (tier mismatch, unreadable role file, effort mismatch). They clear EVERY class of recorded violation the script fails
on, and the classes are its FAIL routes into that one exit code (the five named here plus arm S4,
a one-cross dispatch whose brief omits a section, whose remediation is a re-dispatch briefed with every section), not
separate dispositions: a Rule 19(a) **tier mismatch**; a **missing Rule 19(b)
role-contract citation** (`role_contract_cited=false`: the line reached the
teammate neither in the prompt nor in the definition the dispatch selected); an **unreadable role
file** (`role_file_readable=false`, Rule 19's fail-closed case); an **effort
mismatch**, where the row's `effort_bound` disagrees with the effort the
teammate's own transcript records; and an **invalid serial exception**
(`shard: invalid-exception`, Rule 28). A class the arms did not cover would be a
route that fails forever, which is the defect this section exists to prevent.

**The effort route fires only when `--probe` is passed**, as the invocation
published above passes it.

A recorded tier mismatch is CLEARED when **all four** hold, and so is a recorded
violation of any of the other four (a tier mismatch, an unreadable role file or an
effort mismatch have no repair path; a missing citation, an invalid serial
exception or an S4 cross-coverage violation may take either):

1. An escalation entry for the CURRENT sprint in `docs/escalations/pending.md`
   NAMES the offending spawn — its dispatch `name` / agent id appears verbatim
   in the entry. An entry clears exactly the spawns it names, and it may name
   several; a waiver that names no spawn clears nothing.
2. That entry's `**Status:**` is `OVERRIDDEN`.
3. `scripts/ai-dlc/go/ai-dlc check escalation-resolution sprint <N> --transcript <this session's
   transcript_path> --dir <the directory that transcript sits in>`
   exits 0 — the SAME invocation Check 2a makes, every
   flag, and `--dir` is required here for the same reason it is
   there: a waiver adjudicated in an earlier session is not in the transcript
   this one names, and the corpus is where its citation lives. It fails closed
   when neither transcript flag is given (a forgotten flag cannot
   silently disarm it) and exits 2 on missing required args, so a truncated
   command verifies nothing rather than appearing to pass. That validator
   requires the entry's
   `**Operator authorization:** <ISO ts> | "<verbatim, ≥12 chars after whitespace is collapsed>"` line and
   verifies the quoted substring against a GENUINE operator message in the
   session transcript. The verdict on this arm is the validator's exit code,
   not the adjudicator's reading — which is what makes the disposition
   unforgeable.
4. The entry states the REMEDIATION and names its artifact, and the remediation
   is worded for the CLASS that fired. For a **tier mismatch**: the work was
   redone on the pinned tier, or the teammate's output was independently
   verified against its source. For a **missing 19(b) citation**: the dispatch's
   role binding was reconstructed and the teammate's output verified against
   that role file's contract — redoing the work "on the pinned tier" remedies
   nothing here, because the tier may already have been right. For an
   **unreadable role file**: likewise — the role file the dispatch should have
   resolved is named, and the output is verified against its contract. For an
   **effort mismatch**: the work was redone at the pinned effort, or the output
   was independently verified. For an **invalid serial exception**: the work was
   re-dispatched sharded, or the exception that actually applied (one of Rule
   28's four) is named and the output verified. For an **S4 cross-coverage
violation**: the work was re-dispatched with a brief naming every section
ordinal 1..K, or the output was verified against the sections the brief omitted. An `OVERRIDDEN` carrying no remediation is a
   content-free waiver — writable without anyone having looked at the output,
   which is the forgeable-evidence shape Check 26 exists to reject.

A violation cleared by a verified `OVERRIDDEN` entry is recorded `FAIL_WAIVED`, with `waiver_id` set to that entry's escalation header, verbatim after `## `. It is never recorded `PASS`, and its gate-log line says `FAIL_WAIVED`, not `PASSED`. The operator's authority and the four-arm clearing rule are unchanged; only what is recorded changes.

**Reaching the adjudicator with a recorded violation.** `scripts/ai-dlc/go/ai-dlc gate transition <idx> 3` runs `scripts/ai-dlc/go/ai-dlc check spawn-ledger` with `--escalations docs/escalations/pending.md` when that file exists. The validator exits 1 and prints a `RECORDED:` line (not a pass) when every violation it counts is named, as a whole token, by a current-sprint `OVERRIDDEN` entry: by its `tool_use_id`, by the agent id the subagent context joins to it, or by its dispatch `name` when that differs from the role and no other row of the sprint carries it. It prints one `VIOLATION<TAB><key><TAB><class><TAB><header>` line per violation. Gate 3 then records each naming header as a `check22-waiver:` plan line and goes on to the adjudicator, who still decides all four arms. `scripts/ai-dlc/go/ai-dlc gate transition <idx> close` refuses unless check 22's verdict is `FAIL_WAIVED` with a `waiver_id` among those headers. A violation no such entry names leaves out the `RECORDED:` line, and the refusal names its key: write the entry that names it (or, for a class that clears by repair, re-dispatch with `remediates:`), then re-run gate 3.

**A standing waiver is decided by script (row 22).** At implementation gate 3 the ledger half of this check is row 22, and `scripts/ai-dlc/go/ai-dlc gate transition <idx> 3` records it from that one validator run: a clean run `22 PASS`; a run that compared nothing `22 SKIP reason=pre-ledger`; a `RECORDED:` run `22 WAIVED <header>` when every naming header is STANDING, else `22 SKIP reason=new-waiver`. Each such header is recorded as `check22-waiver: <header> digest=<id>`, the digest taken over that entry in `docs/escalations/pending.md` (its header line through the line before the next `## ` or `### ` header, trailing whitespace stripped, trailing blank lines dropped). A header is STANDING when an earlier gate-3 plan of the same sprint recorded it with the same digest AND a close plan of the sprint (`<idx>-gclose-p<M>.plan`) carries that earlier plan's nonce; a gate 3 that never closed confers no standing, and an edited entry is a new waiver. The adjudicator's verdict row for this check is `22r` (below). When row 22 reads `WAIVED`, `scripts/ai-dlc/go/ai-dlc gate transition <idx> close` does not ask 22r for the waiver again; otherwise close reads 22r where the paragraph above says check 22.

**`DECIDED_AUTONOMOUSLY` does NOT clear this**, and that exclusion is the point:
it is the lead dispositioning its own recorded violation, whether under Rule 19
or Rule 28. A repair is not that: it is a teammate that ran, joined by the
validator from another event's record. A self-report is the
right conduct and is not a clearing path. Missing any of the four arms → the
violation still FAILS, whichever class it belongs to.

This clears the RECORDED violation. It does not license the next one — the
dispatch guard binds the model before the work runs, and on a definition-bound
dispatch the selected definition delivers the Rule 19(b) line, so a spawn made
under the current guard reaches this clause only by a route the guard cannot
correct: a dispatch whose prompt cites no role file and that selects no
definition carrying the line, an unreadable role file, or an effort the
harness did not apply. The guard records a missing citation and never denies
on it.

**A row exists even for a teammate that was stopped mid-flight**, because the
ledger is written at dispatch rather than at completion. That is deliberate:
`subagent-context.jsonl` is written on `SubagentStop`, so a killed teammate
left no record at all and its absence from the spawn table was itself a FAIL
with nothing the lead could do about it after the fact.

**Do not substitute `subagent-context.jsonl` for the ledger on the role
field.** Its `role` prefers the ledger row, so the two normally agree, but the
ledger is the origin and the one to cite. Where they disagree the ledger wins:
`subagent-context.jsonl` can only fall back to deriving the role from the
subagent transcript, and injected core prose there names
`team-roles/adversary.md`, which reads as an `adversary` spawn regardless of the
role actually dispatched.

**`PRE-LEDGER`** — the file is absent, OR it exists but every row belongs
to another sprint. The two cases are one case: a consumer that pulls the guard
mid-sprint gets a ledger file whose first row is the NEXT dispatch, so "file
exists" and "this sprint is covered" are different claims and only the second
one licenses reading the ledger as complete. Fall back to the gate log's spawn
table and record in the gate log that the verdict rests on lead-authored
evidence rather than a machine record.

Do NOT report a clean PASS from a run that prints `SKIP`. Zero rows and zero spawns are
different states; a check that cannot tell them apart passes vacuously on
exactly the sprint where the mechanism was missing, which is the defect this
check was rewritten to stop committing.

Additionally, verify **story routing** against the canonical map in
`stories-test-strategy.md` "Story Routing Tags". **The validator does not decide
this** — it reads the ledger, which names spawns and not stories, so the
sprint's story set is yours to derive. For EVERY story in the sprint,
RE-DERIVE the expected role from the story file's PERSISTED frontmatter — NOT
from the spawn record's self-report — then confirm the story was serviced by
the routed role:
- `protected_path_editor: true` → a `protected-path-editor` spawn
  (serialized), NOT executed inline by the lead and NOT delegated to a
  dev teammate.
- `escalate_model: true` → a `dev-escalated` spawn, NOT a plain `dev`
  spawn.
Re-deriving from the persisted story is the point: a lead that mis-routed
cannot vouch for its own routing, so the check reads the story file the
routing was owed to, then compares the actual spawn against it. A routing
tag present in the frontmatter with no matching routed spawn FAILS.

**PASS:** every spawn record cites both a role-matched model and the
role-contract binding, and every story was serviced by the role its
persisted frontmatter routes to. **FAIL:** any spawn omits a binding,
cites a model that does not match its role file, or any story was
serviced by a role other than the one its frontmatter routes to (a
protected-path story executed inline or by a dev; an `escalate_model`
story handled by a plain `dev`).

**Minimum mechanism (Rule 26(c)).** Failure caught: a subagent run
without its role contract — a dev without its ownership/constraint
boundary, the lead absorbing a protected-path edit it should have
delegated (Rule 28), or an `escalate_model` story silently run by a
plain `dev` instead of the routed `dev-escalated` role. False-positive
cost: one JSONL read plus one frontmatter read per routed story —
persisted artifacts written by a hook and by the lead's own story files, no
new artifact. Removal condition: retire once the Agent-tool spawn API
structurally attaches the role file (no lead-authored dispatch line to
verify).

**Why the ledger and not the lead's table.** A table the lead hand-writes about
its own dispatches is a self-report on the model column, and it has nothing to
join against: `subagent-context.jsonl` is written on `SubagentStop`, so a
teammate stopped mid-flight leaves no row, and its `role` is unreliable when
derived from the transcript. The dispatch guard already resolves role, pin and
model at dispatch, so the ledger records that answer rather than reconstructing
it afterwards. Cite the ledger.

### 22r. Teammate-spawn routing and new-waiver disposition (implementation gates only).
<!-- CHECK_LOADED: 22r -->

The adjudicator's half of Check 22, on every implementation gate. Read Check 22 above. Read row 22 from the gate-3 ledger, `_bmad-output/.gate-checkpoint/<gate_nonce>.tsv` (`scripts/ai-dlc/go/ai-dlc record checkpoint list --nonce <gate_nonce>`): field 2 is its result, field 4 its note. Decide **story routing** for the gated story, always. Decide the ledger half (the four clearing arms, `FAIL_WAIVED` with `waiver_id` set to the naming entry's header) only when the gate-3 ledger's row 22 does not read `PASS` or `WAIVED`: on `SKIP reason=new-waiver`, on `SKIP reason=pre-ledger` (the gate log's spawn table), and at a gate that records no row 22 (bug investigation). A row 22 `WAIVED` is not re-judged: cite it. **PASS:** routing holds and the ledger half is PASS or not owed. **FAIL_WAIVED:** a violation or mis-route cleared by a verified `OVERRIDDEN` entry, `waiver_id` its header. **FAIL:** otherwise.

### 23. Per-sprint planning-artifact sprint stamps (all planning gates).
<!-- CHECK_LOADED: 23 -->

**Scope.** Fires at every planning-phase gate. Skips story,
implementation, sprint-review, and retro gates.

**Check.** Invoke `scripts/ai-dlc/go/ai-dlc check draft-stamps`; exit 0 required.
It asserts the six per-sprint planning artifacts are written to
their sprint-stamped paths — `planning-artifacts/s<N>/carry-over-evaluation.md`,
`planning-artifacts/s<N>/discovery-context.md`,
`planning-artifacts/s<N>/research-notes.md`,
`planning-artifacts/s<N>/requirements-context.md`,
`planning-artifacts/s<N>/architecture-context.md`,
`planning-artifacts/s<N>/test-strategy.md`, where `<N>` is
`sprint_id` from the pipeline snapshot's Sprint Context (resolved at
`route-fresh-start.md` Step 6). **The stamp is the DIRECTORY** — the basename carries
no sprint token (`artifact-path-grammar.md`).

**The subject is the PATH SHAPE, not the producer.** Five of the six are Rule 24
analyst drafts; `test-strategy.md` is a TEA deliverable and is read downstream.
It is here because the failure mode does not depend on who wrote it — one
basename, one area root, one write per sprint, nothing consolidating and nothing
rotating. This check was titled and scoped by producer once, and that is what
kept `test-strategy.md` outside it while the reference consumer accumulated 72
sprints of it. The criterion that decides membership is in
`SKILL.md` Rule 24; the enumeration and the exemptions are in the enforcer.

Two halves, because the drift has two surfaces:
- **Disk.** No unstamped draft may exist in
  `_bmad-output/planning-artifacts/`. This fires on the RENDERED
  outcome, so it catches a core regression and a consumer override
  equally.
- **Layer.** No `extensions/`/`overrides/` entry may declare an
  unstamped draft write path. A `kind: step-domain` extension restates
  its step's whole Section 0 — including the output path — so it can
  revert the stamp in the rendered pipeline while core looks correct
  (Rule 27).

The stamp lives in the **filename**. The draft's H1 is prose and is NOT
parsed — observed H1s include `Sprint 288`, `Sprint S286`,
`Sprint 285 (draft)`. Do not add an H1↔filename agreement check.

**Out of scope by design** (the script will not flag these): the
one-shot onboarding artifacts `codebase-analysis.md`,
`brownfield-inventory.md`, `doc-reconciliation.md` (written once, read
by path downstream, no sprint key), and `bug-analysis-<bug-slug>.md` with its
`bug-analysis-oneshot-<bug-slug>.md` sibling (bug-keyed, one pair per investigation).

**PASS:** exit 0. **FAIL:** exit 1 — an unstamped draft on disk, or a
layer declaring an unstamped write path.

**Minimum mechanism (Rule 26(c)).** Failure caught: a Section 0 write
path — in core, or in a consumer layer restating it — landing an analyst
draft unstamped. These drafts have no reader, no template, and no
archive pair, so the overwrite silently destroys the prior sprint's
draft, and every citation into the file then resolves against the wrong
sprint's document — a silently-wrong answer, not an error. Observed: a
story's provenance cites `carry-over-evaluation.md §7 F6` and the file
on disk, thirty sprints on, has no §7. False-positive cost: one line per
legitimately-unstamped file, named by the check; an exemption is a
visible line a reviewer sees. Removal condition: retire once the write
path is GENERATED from `sprint_id` rather than prose-specified in each
Section 0, so it cannot drift.

### 24. The adversarial cycle CONVERGED (Rule 8).
<!-- CHECK_LOADED: 24 -->

**Scope.** Fires at every gate whose step ran an adversarial CONVERGENCE cycle —
a loop that must reach its exit criteria to leave — zero CRITICAL and at most three
blocking MAJOR, declared once at `CRITICAL_EXIT_CEILING`/`MAJOR_EXIT_CEILING` in
`scripts/ai-dlc/go/ai-dlc round converge` and adjudicated by its arm B.
Those steps are:
`carry-over-evaluation`, `discovery`, `architecture`, `research-requirements`,
`requirements`
(**including its `lightweight` single-pass path** — one pass is still a convergence
pass and still stamps a verdict), `stories-test-strategy`, and `doc-repair-backfill`.

**This list is DERIVED, and I11 fails the build if it drifts.** A step whose file
dispatches an adversarial review MUST appear here and MUST also reference the repair
dispatch; I11 asserts all three sets are the same set.

**Self-skips** on any gate whose step ran no convergence cycle — including gates
whose step ran only a ONE-SHOT adversarial review (`bug-investigation`,
`sprint-review`). A
one-shot stamps no verdict and this check has nothing to read; do not drag its
artifact into the series.

**Check.** Invoke `scripts/ai-dlc/go/ai-dlc round converge --series
<path-prefix-of-this-step's-pass-series> --transcript <this session's transcript_path>
--transcript-dir <the directory that transcript sits in>`;
exit 0 required. At the requirements gate the series prefix is
`_bmad-output/planning-artifacts/s<N>/requirements-adversarial-p`, named literally, whatever its
terminal pass's `artifact:` holds. On `carry-over` the requirements step runs no gate, so the
architecture gate runs Check 24 over BOTH that requirements series and the architecture series
(when `architecture.md` §4's cycle ran), each as its own `--series`, whatever the requirements
series' terminal verdict. At the `stories-test-strategy` gate Check 24 runs over BOTH
the stories series and the test-strategy series, the latter named literally as
`_bmad-output/planning-artifacts/s<N>/test-strategy-adversarial-p`. The test-strategy series is
owed at every intensity, with no skip: a `--series` matching nothing means `stories-test-strategy`
§5 step 2 has not run, and the remedy is to run it from pass 1. A retired one-shot's residue never
satisfies it, and no PENDING or pre-migration acquittal applies. Pass `--transcript` (the current session's JSONL) so arm F6 can verify a
resolution record's `operator_authorization` quote or its `timed_decision` against ground truth; the gate **fails closed**
if a resolution cites an operator message the corpus does not contain — and fails closed
too if `--transcript` is omitted, so a forgotten flag cannot silently disarm the check. It
reads the `findings_critical` / `findings_major` / `artifact_sha` / `verdict` fields of every
pass in the series (mapping in `team-roles/adversary.md`) and enforces these arms:
**A** VOCABULARY, **B** CONSISTENCY, **C** DIVERGENCE (scope-relative), **D** TERMINAL,
**E** STALL, **F** RESOLUTION, **G** CHRONOLOGY, **H** REPAIR-RECORD, **I** RESOLUTION
CEILING, **J** RE-OPEN, **J2** TERMINAL DRIFT, **J3** OPEN MAJOR, **J3-DEFERRAL** DEFERRED FINDINGS,
**K** SHARD, **K2** SECTIONS, **K3** SUBJECT, **M** PASS CAP, **N** SHARD SET, **P1J** OPENING REPAIRS,
**R** REPAIR COUNT, **ORDER** PASS NUMBERS,
**L** ELICITATION. Arm L runs on the stories series (`s<N>/stories-adversarial-p`) and judges
the sprint's stories elicitation against `_gate-procedures.md` validation-cycle item 2: it
reads `s<N>/stories/`, `s<N>/stories-elicitation*.md` (repair records excluded),
`s<N>/shards/stories-elicitation/` and the sprint's `validation_intensity`. It owes one shard per
ordinal `scripts/ai-dlc/go/ai-dlc round merge map` prints, plus a cross part that is EITHER `cross.md`
alone (item 2's one cross-story shard) OR the complete `cross-1..G` set of
`scripts/ai-dlc/go/ai-dlc part cross-groups` (the per-group shape, still accepted); a partial
`cross-<g>` set FAILs (c).
Only `full` owes elicitation: `standard`, `lightweight` and `carry-over-single` read NOT-OWED, and
any other value prints `NOT JUDGED (L): <reason>`. So does an elicitation dated before the release that
shipped item 2's shape, and one the install history cannot date (no git, shallow clone, undated, stamp
absent); the reason names the cause, and it is
never FAIL. Only when the shard files' `shard: <i>/<K>` lines record a LARGER K than `stories/`
holds today, AND every story file `stories/` holds today is named among the elicited subjects (an
ordinal shard's `artifact:` file, a cross shard's `artifact_sha:` `<name>=` or `<name>@` entries, each counted
only under this sprint's `s<N>/stories/` and never by another sprint's same-named file), is the shard
directory judged against the recorded K; a current story no shard names FAILs, named. Complete for
the recorded K prints a `NOT JUDGED (L):` line that says `stories/ changed since the elicitation`, with both story counts, and short for
it FAILs. A story split or added after a correctly sharded elicitation is judged by NAME through
the delta clause of validation-cycle item 2: when `shards/stories-elicitation/` is complete for its
own K, only the stories no ordinal shard names (a cross shard's `<name>=` entries never cover one)
are owed, plus one `cross.md` when any story is owed (the per-group names of the current cross
groups holding an owed story are still accepted in its place), in
`s<N>/shards/stories-elicitation-delta-k<K>/`. That dir holding exactly that set PASSes. Short or
misnamed, it FAILs. Absent, the FAIL's remedy names the owed stories and the cross shard. A base not complete
for its own K, or one `shard: 1/1` voice, is never topped up, and its remedy is the full re-run. A recorded K equal to or smaller than today's is judged against today's `stories/` as
usual, so a `shard: 1/1` single voice over several stories still FAILs. Shard lines recording two
different values of K, or a K outside 1..999, FAIL. The arm's real-corpus receipt is OWED, not
covered: no consumer sprint has yet been elicited under this shape. (This list is
hand-maintained and nothing joins it to the program's arms, so it can drift.)
Arm L takes the intensity from the pipeline snapshot when the snapshot is for the series' sprint and
from `sprint-status.yaml` otherwise, and FAILs (`converge-l-intensity`) a `carry-over-single`
declaration with more than 2 story files or on a variant other than `carry-over`, for the current
sprint only.

**At every gate after the first planning gate, also run it over every earlier series in the
sprint.** For each `_bmad-output/planning-artifacts/s<N>/*-adversarial-p*` series whose terminal
pass stamps `EXIT_CONDITION_MET` and names one file in `artifact:`, invoke the same command with
that series' prefix; exit 0 required. The requirements series
`_bmad-output/planning-artifacts/s<N>/requirements-adversarial-p` is always one of them when it
exists, although its terminal pass names the subject manifest; at the carry-over architecture gate
it is already a `--series` of the arm, as above. Skip this when the sprint directory
holds no such series — a `--series` matching nothing exits 1. Arm J2 fails a series whose notarized file moved after MET
with no repair chain and no re-open on the record; the amendment procedure is in
`_gate-procedures.md`, *Divergence resolution dispatch*.
Each arm prints its own finding, `converge-<arm>: <pass file>:<line>: <text>`,
with the offending pass, the concrete counts and the fix, so the remedy arrives with the verdict and is
not restated here. Arm F is why `--transcript` is mandatory.
**Pass `--transcript-dir` too. It is MANDATORY: `--transcript` alone is not an acceptable
invocation of this check.** A resolution record OUTLIVES the session
that wrote it, while `transcript_path` is always the session ASKING permission — never the
one in which the operator spoke. Checking one file made every record unverifiable across a
handoff, `/clear` or auto-compact: the citation reported NOMATCH, the record stopped
counting, and the cycle re-deadlocked at `STALLED` with every dispatch denied.

It is COUNT-BLIND. Rule 8's intensity table names evaluations, not pass counts,
and a series that converges in one pass is a converged series.

**The resume contract — STOP → ADJUDICATE → RESOLVE → VERIFY.** A hard block does not
end the cycle; it stops it until the operator adjudicates. The exit is a **resolution
record**, `planning-artifacts/s<N>/<artifact>-resolution-p<M>.md`, and arm F reads it.
*A repair edits the artifact to close findings on UNCHANGED scope — that is what
diverged. A resolution changes WHAT IS UNDER REVIEW:* `REVERT_REPAIR` |
`CHANGE_APPROACH` | `CUT_SCOPE` | `RESTART_CYCLE` | `REOPEN_AFTER_MET`. The verification pass is the next
number **in the same series**. Procedure and record schema:
`steps/_gate-procedures.md` § *Divergence resolution dispatch*.

**An after field still reading `PENDING` FAILS this check**; `scripts/ai-dlc/go/ai-dlc round converge-state` prints `UNFILLED<TAB><pass><TAB><fix>` and exits 1 for a record whose after-state is the only thing wrong with it, whether it resolves the last pass or a later pass has followed it, and the fix is the one that line names.

**FREEZE is not a resolution and is rejected by name.** A hard block means CRITICALs
rose in text a previous pass had already reviewed — text that is *already frozen*.
Freezing it again removes nothing, so the verification pass finds the same CRITICALs
and the gate can never pass. (Freezing IS the remedy for a **moving artifact** — arm
D's scope-grew branch. Different failure, opposite remedy; conflating them is what
parked a live pipeline for a day.)

**The cycle gets ONE sanctioned resolution (arm I).** Arms C, D and E each STOP a cycle,
and all three take the same exit — a resolution record — so a cycle stopped and released
repeatedly presents to every one of them as a cycle being legitimately resolved. Nothing
counted how often. Arm I does: past the first, the newest record must declare a kind whose
claim is checked against the bytes — `CUT_SCOPE` (the artifact shrinks, or `scope_delta` quotes a span that was removed) or
`REVERT_REPAIR` (`artifact_sha_after` must match a sha an earlier pass notarized).
`CHANGE_APPROACH` and `RESTART_CYCLE` cannot be anchored arithmetically, as arm F5 says of
them, so a second one of those is the cycle trying again at the same size. The block lifts
on the same pass the moment the kind changes and the record counts as made or still to come
(`steps/_gate-procedures.md` § *Divergence resolution dispatch*) — it never denies the verification pass a
record was written to authorize — and it is suppressed entirely once the series stamps
`EXIT_CONDITION_MET`, so no converged cycle fails a gate retroactively. Operator override:
`AI_DLC_RESOLUTION_CEILING`.

**The repair between passes is delegated and recorded (arm H).** A converging series
proves findings FELL, which proves a repair happened — but not that a `remediator` did
it. `carry-over-evaluation.md` §3a fences repair to a subagent (*"the lead does not
repair the artifact itself"*), delivered as `planning-artifacts/s<N>/<artifact>-repair-p<M>.md`
that the next pass verifies against. A file- or section-sharded repair reaches arm H as the one
record `scripts/ai-dlc/go/ai-dlc round join` writes (`_gate-procedures.md`, "Adversarial repair dispatch").
Arm H asserts that record exists and is structured
(a `disposition:`, an `edit:` site, a `derivation:` per finding) for every pass whose
findings a later pass measured as repaired. The record is matched to its series by NAME:
`<artifact>-repair-p<M>.md` beside `<artifact>-adversarial-p<M>.md`. A record of any other
name (another series', a party or elicitation round's, a gate repair's) does not satisfy the
pass. That is owed for a series whose first pass postdates the release that introduced arm H, and it
prints `NOT JUDGED (H):` for an older series. It proves the record EXISTS, not who authored
it — a subagent leaves no transcript and the provenance id is shape-only, so existence +
structure is the honest floor. Without it, a lead that repairs inline writes a pass series
byte-identical to a delegated one, and arms A–G pass over it.

**PASS:** exit 0. **FAIL:** exit 1 — a pass with no verdict, a verdict
contradicting its residue, an unescalated divergent pass, a series released more than
once without an anchored kind, or a series whose last
pass is not `EXIT_CONDITION_MET`.

**Minimum mechanism (Rule 26(c)).** Failure caught: a planning gate passing over
an adversarial cycle that never converged. Rule 8 requires convergence and calls
divergence a HARD_BLOCK, but with nothing counting a CRITICAL and nothing reading
a verdict, that requirement is unfalsifiable and termination comes from the lead
overriding the adversary's own field — or (arm H) a cycle that converged only because
the lead repaired it inline, leaving no `remediator` record, which reads identically
to a delegated repair. False-positive cost: one line per pass, naming the field to
fix; the residue is already in the report, so stamping it costs the adversary
nothing it has not already computed. Arm H proves that a structured repair record exists, not who
wrote it. Removal
condition: retire once the provenance block is GENERATED from the findings table rather
than hand-stamped, so the verdict cannot disagree with the residue beside it — and, for
arm H, once the `remediator` role retires under its own condition; for arm I, once two
consecutive sprints record zero series holding more than one valid resolution record.

### 25. Rule 29 bounded-join conduct — the operator was reachable.
<!-- CHECK_LOADED: 25 -->

**Scope.** Every gate. Rule 29 binds any phase that dispatches.

**Check.** Compare this session's violation count against the one the previous gate
recorded. The validator resolves this session's transcript itself; pass no path:

    scripts/ai-dlc/go/ai-dlc steering audit --count

- **No transcript** (CI, a non-Claude-Code runner) → **SKIP**, recorded as SKIP. The
  validator says so by exiting 0 with `SKIP empty` and no integer on stdout; stderr says that
  this session's transcript was not found. With a transcript it prints the integer and
  exits 0, violations or not. Exit 2 means the audit could not run, and is never a count.
- **Damaged lines.** Where the transcript holds lines that cannot be read, `(<n> damaged line(s) left out, the count can be
  too low or too high)` follows the integer. The integer alone is the count, for the comparison and for the record. Without
  `--count` the audit names the first such line. Where the count increased, look for a damaged line near each named call before
  you record a lapse: a lost line can hide what cleared the call. Say in your gate report how many lines were left out. Never
  edit the transcript.
- Read `steering_violations:` from the **previous gate-log entry of this session**
  (Check 12 owns the field). No previous entry → baseline `0`.
- **Count INCREASED → the gate FAILS.** Unchanged → PASS.
- `scripts/ai-dlc/go/ai-dlc gate close` writes the new count as `steering_violations:` in this gate's log entry when the gate
  closes; a refused close writes no entry. Never record `25 FAIL` in the ledger: while it stands there, every close at that nonce refuses.
- Row 25 records the count and compares nothing: this comparison is the lead's.

**A row 25 that is `FAIL` when the gate's rows run is an audit that could not run, not a violation.** Its message
starts with `rc=2` and names what could not be read: a transcript, a limit such as `AI_DLC_STEERING_BUDGET`, or the
harness-origin declaration. It names no call and there is no count to compare or record, so nothing under **On FAIL**
below applies. The LEAD mends it, and `Gate Failure` step 1 dispatches no remediator for this row:

- **A transcript.** Correct the `--transcript` path that the gate's command was given. A path given there that names no
  file is this `FAIL`, not the SKIP above.
- **A limit.** Set it to a whole number written in digits, or unset it.
- **The harness-origin declaration.** It is a core file: restore it from git, never edit it.

Then run again the command that ran the gate's rows, with the corrected path where the path was wrong.

**On FAIL, the count increased.** Run `scripts/ai-dlc/go/ai-dlc steering audit` without `--count`: it exits 1 and names each offending call
under its arm, `steering-A` to `steering-D`. The remedy depends on which arm fired,
and only one of them has something left to do:

- **Arms A / C (starvation, unbounded wait).** Re-issue each still-pending wait through
  `scripts/ai-dlc/go/ai-dlc round wait` with every flag the original call of that verb carried except `--reset`, or, for a hand-rolled wait,
  with the flags `_gate-procedures.md` "Bounded-join beat" gives that deliverable (for your own job, Rule 29's
  `--own-job` form) — one call per wave, every path of it still out, `run_in_background: true` — and go on to the close, which
  records the count; `Gate Failure` step 2 is no exit here either.
- **Arm B (steamroll), and arm D.** Nothing to re-issue. These fire on a historical fact in
  an append-only transcript: the call was made, and no later action un-makes it. Do NOT read
  `Gate Failure` step 2 ("re-run the FAILED check") as the exit — re-running re-reads the same
  transcript and necessarily returns the same count. **Recording the count IS the release.**
  The close that follows the disposition records it, and at the next gate the lead compares
  against that entry, so the recorded count becomes the next read's baseline
  and the gate is not deadlocked. Disposition the conduct itself as an escalation —
  `DECIDED_AUTONOMOUSLY` for a single lapse the lead owns, `HARD_BLOCK` if it is a pattern or
  the operator's steer went unanswered — and proceed.

Stating this is the whole fix: the mechanism already behaved this way, but nothing said so,
so a true positive on arm B read as an enforcer with no release and HARD_BLOCK looked like
the only reachable exit.

**Minimum mechanism (Rule 26(c)).** Failure caught: a hand-rolled `until`/`while`/
`sleep` wait on a deliverable blocks a foreground call past the steering budget, and
a queued operator message cannot be delivered for its duration. False-positive cost:
one line, recording a count the validator already computed. Removal condition: retire
once a `PreToolUse` deny makes the unbounded wait unwritable.

### H1. Harness meta-check — each phase-specific check has a self-test fixture.
<!-- CHECK_LOADED: H1 -->

**Recursion guard.** H1 is NOT subject to H1. When H1 runs, it sets
environment variable `H1_DEPTH=1`. If H1 observes `H1_DEPTH` already
set in the environment at entry, it returns PASS immediately without
re-enumeration **or manifest resolution** (the Lever-2 completeness
pass below is also short-circuited) to prevent infinite recursion.
Check H2 (below) verifies the guard fires on a seeded
recursive-invocation fixture.

**Scope.** Meta-check. Runs at every gate. Verifies that every consumer check
that binds an adversarial fixture ships it, and that the fixture
is reachable from the check without a hand-maintained list.

**The check → fixture set is DERIVED, never enumerated here.** It is the
`fixtures:` frontmatter of every active `kind: check` entry under
`extensions/` (`extensions/README.md`, entry contract). The `fixtures:` lists of
`enforcement-map.yaml` are not read by this check. `ai-dlc-update` reports
`EXTENSION-FIXTURE-UNBOUND` for a binding that resolves to no directory,
so a declared-but-absent fixture is loud rather than counted.

This is the same single-source discipline the
manifest-completeness pass below applies to the `GATE_MANIFEST` universal
row.

**Check.** For each check with a non-empty `fixtures:` binding,
confirm both:

(i) each bound fixture directory exists and is DRIVABLE: it has a `run.sh`,
or a `README.md` declaring — with the marker ``No `run.sh`, deliberately`` —
why no driver is possible. A `README.md` and a `seed.sh` are common and
useful, but neither is required of a fixture that already has a driver, and
a gate MUST NOT fail one for lacking them. The property is drivability,
because a fixture the suite skips is the only one that cannot fail;

(ii) the binding resolves — the fixture path named in the entry is the
directory found on disk. **Do NOT require the check body to restate the
fixture path.** The entry's frontmatter is the trace from check → fixture; a
second copy in the check body is the duplication this check is meant to catch.

**Manifest completeness — the slicing fidelity prover.**
After the fixture enumeration, and only when `H1_DEPTH` was not already
set at entry (the recursion guard above short-circuits this resolution
too), H1 proves the slice loaded enough:

1. Read the `GATE_MANIFEST` block at the top of this file and the gate
   type the invoking step declared (§5.3).
2. Resolve the required set = the `universal` row of the `GATE_MANIFEST`
   block (read it, do not restate it here — the same single-source
   discipline the file states at its top and Invariant 3 already follows)
   ∪ the declared type's manifest row.
3. For each required check ID, confirm its `<!-- CHECK_LOADED: <id> -->`
   anchor is present in loaded context. A required ID whose anchor is
   absent = **FAIL** — the slice dropped a required check, identical
   severity to a skipped check.
4. Orphan check: for each `CHECK_LOADED` anchor in this file (a
   standalone-line comment directly under a check heading — not the
   `<!-- CHECK_LOADED: <id> -->` format examples written inline in this
   manifest / H1 prose), confirm the ID appears in the universal core or
   ≥1 manifest row. An anchor matching no manifest entry = **FAIL**
   (manifest drift — a check exists but no gate type requires it).
5. Unknown declared gate type (not one of `planning`, `story`,
   `implementation`, `sprint-review`, `retro`) = **FAIL**.

Seeded self-test: `scripts/ai-dlc/go/ai-dlc check attestation-seed manifest <empty directory>` writes a gate
that declares `implementation` but loads only the planning slice
(omitting Check 6/8/11); this manifest-completeness assertion MUST FAIL
it. H2 (below) re-drives that seed.

**PASS:** every bound consumer check's fixture exists and is drivable per (i),
its binding resolves per (ii), AND every manifest-required check for the
declared gate type is loaded with no orphan anchors and a known gate type.
A project with no such binding has nothing to enumerate; the manifest half still runs.
**FAIL:** any bound consumer check is missing its fixture, OR a bound fixture
has neither a `run.sh` nor the undrivable declaration, OR any
manifest-required check's `CHECK_LOADED` anchor is absent, OR an anchor
matches no manifest row, OR the declared gate type is unknown.

### H2. Harness self-test — seeded forgery fixture + H1 recursion guard.
<!-- CHECK_LOADED: H2 -->

**Scope.** Meta-meta-check. Runs in full **once per sprint** — at the sprint's
first gate. Later gates in the same sprint verify the attestation and cite it.

**Start here, at every gate:**

    scripts/ai-dlc/go/ai-dlc check attestation verify --sprint <N>

**Exit 0** — this sprint already drove H2, and the seeds and the program version are
unchanged since it did. Cite the `H2_ATTESTED v1` line the script prints. H2 PASSES. Done.

**Exit 1** — either this is the sprint's first gate, or a seed or the program version changed. Drive
all three items below in full, then:

    scripts/ai-dlc/go/ai-dlc check attestation attest --sprint <N>

which re-drives the mechanical fixture itself and, on success, prints the
`H2_ATTESTED v1` line to append to the gate log. If it exits 1, **the gate FAILS**.

Append that line on its own line at column 1, with nothing before or after it.
Any prose AFTER the line makes it unverifiable, as does any prose before it,
and `verify` will name the line. In a table log, the span ALONE in a cell is
also accepted, in a row whose Result, Verdict, Status or Outcome column reads
PASS; a table with no header row, or no such column, is refused. Nothing else
about the line may change.

The three items:

1. **H1 recursion guard fires.** Re-invoke the H1 check with `H1_DEPTH=1` pre-set
   in the environment; H1 MUST return PASS immediately without re-enumerating
   fixtures. `scripts/ai-dlc/go/ai-dlc check attestation-seed h1 <empty directory>` writes
   the state file that sets the guard. (LLM-adjudicated: the seed establishes the condition, you judge
   the response.)

2. **Seeded provenance-block forgery is caught.** `scripts/ai-dlc/go/ai-dlc check attestation attest`
   runs the five seeded variants against the real rules and asserts the matrix.
   V1–V4 must FAIL `scripts/ai-dlc/go/ai-dlc provenance check`; V5 — a well-formed block citing a
   fabricated transcript SHA — must **PASS** that rule and be caught only by
   `scripts/ai-dlc/go/ai-dlc check retro-evidence`, because git cannot resolve the SHA. V5 is the forgery floor.
   (Mechanical: `attest` runs it and fails the gate if it does not hold.)

3. **Seeded slicing-bypass is caught by H1.** `scripts/ai-dlc/go/ai-dlc check attestation-seed manifest <empty directory>`
   writes a real gate-context file declaring type `implementation` while carrying only
   the planning slice's `CHECK_LOADED` anchors — checks 5, 6, 8, 9, 10, 11, 11a, 19,
   22 are absent. H1's manifest-completeness pass MUST FAIL it, naming at least one
   missing anchor. A seed H1 passes means the conditional-slicing re-expression does not
   hold and a real gate could silently drop a required check. (LLM-adjudicated.)

**PASS:** a valid attestation for this sprint and this digest, OR all of
(1), (2) and (3) hold on a fresh drive.
**FAIL:** the recursion guard does not fire, OR the seeded forgery survives, OR H1
misses the seeded slicing-bypass, OR `attest` reports the mechanical fixture broke.

**Minimum mechanism (Rule 26(c)).** Failure caught: a harness self-test that is
absent or forged — the recursion guard silent, a seeded forgery surviving, or H1
blind to a seeded slicing bypass. False-positive cost: one attested drive per
sprint instead of one per gate. The three seeds are part of the program, so
gates 2–5 of a sprint would otherwise re-prove an identical fact 4–6 times per
planning phase. The attestation is pinned to a digest of the seeds and the program's version: change
either and the digest moves, every attestation carrying the
old digest is void, and H2 re-drives in full — the repetition is bounded, the
coverage is not. Removal condition: retire the attestation once H1 can be driven
headlessly. Items (1) and (3) are LLM-adjudicated and their seeds establish the
condition without scoring the answer, so only item (2) is mechanical today; when
all three fit inside `attest`, H2 becomes fully mechanical.

### Sub-step snapshot update (referenced by step files)

**Moved to `_gate-procedures.md`.** This procedure is
invoked by name from step files, not run in the gate sequence. When a step
says "run sub-step snapshot update", READ AND FOLLOW `_gate-procedures.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
"Sub-step snapshot update". The full Check 14 above still runs at every gate.

### Auto-handoff evaluation (referenced by step files)

**Moved to `_gate-procedures.md`.** This helper is invoked
by name from step files at defined seams, not run in the Check 1–H2 sequence.
When a step says "run auto-handoff evaluation at Seam <X>", READ AND FOLLOW (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
`_gate-procedures.md` "Auto-handoff evaluation".

### Core-layer immutability (§7.1 authoring guard — retro/close gate).
<!-- CHECK_LOADED: core-layer-immutability -->

**Scope.** Fires at the retro / sprint-close gate (where rule authoring lands).
The core guard, a PreToolUse hook, is the PRIMARY enforcement (it denies an
in-place core Edit/Write/MultiEdit at the keystroke); this check is the BACKSTOP for
whatever reached disk anyway — a shell write, a `git push --no-verify`, or a consumer
without the hook wired.
**Active only on a layered consumer** — the project has a `.claude/.ai-dlc-version`
stamp AND the skill's `overrides/` + `extensions/` layer directories exist. The
distribution source repo (no stamp) and a pre-Phase-2 consumer (no layer dirs)
are exempt: the check reports PASS (dormant) there. This is the §10
activation-ordering rule — the guard can only fire once a clean core/layer split
exists.

**Check.** Run the mechanical pass first and paste its output into the gate log:

```
scripts/ai-dlc/go/ai-dlc paths core-audit <sprint-base> HEAD
```

Exit 0 = no core path edited in place, or every touching commit is a recognized
`chore(ai-dlc-update):` reconcile, or every touched core path's mode and blob equal those of an `/ai-dlc-update` reconcile commit on a branch or remote ref that carries the installed `.claude/.ai-dlc-version` stamp (the content arm of `scripts/ai-dlc/go/ai-dlc paths core-audit`, which a squash-merged sprint passes), or `docs/escalations/pending.md` carries an
operator-authorization citation that `scripts/ai-dlc/go/ai-dlc check escalation-resolution` accepts, or a timed decision that releases `CORE-EDIT <path>` for each path (`PASS (timed decision)`).
Exit 1 = a core path edited by a non-reconcile commit with no such citation or decision.
Exit 2 = the core set could not be resolved, or git quoted a changed core path
(`git can only quote the name of a changed core path`: rename that path or review it by hand),
which is **not** a pass. A `DORMANT`
line means the activation rule below did not hold at `<sprint-base>`; it is not
evidence that no core file was edited.

That mode does exactly what the paragraph below describes, which is why it exists:
this check called itself the backstop while being adjudicated by an agent reading a
paragraph. Its findings are the input to the adjudication, not a substitute for it —
the two carve-outs (override coverage and setup-substitution sites) are yours to
apply on top, and a `PASS (with citation)` only reports that a citation exists, never
that it covers these touches.

**What the citation arm does and does not decide.** It asks
`scripts/ai-dlc/go/ai-dlc check escalation-resolution accepted`, the rule that owns the
`escalations.md` citation grammar, rather than searching for the label itself — a
second definition of "the operator authorized this" drifts from the first, and this
one had. What it accepts is a citation on an entry the **operator** dispositioned
(`RESOLVED` / `OVERRIDDEN`), carrying the timestamp and the verbatim quote
`escalations.md` specifies. A `DECIDED_AUTONOMOUSLY` entry is the lead's own call and
needs no citation, so it grants no exemption here either. **Which touches a real
citation covers is still yours to adjudicate** — the mode reports that one exists.

Internally it computes the sprint diff against the branch base,
`git diff --name-only <sprint-base>..HEAD`, and asks
`scripts/ai-dlc/go/ai-dlc paths core <path>` for each changed path: exit 0 =
core and in scope, exit 1 = not core, **exit 2 = could not determine, which is NOT
a pass** — the path stays in scope and the gate log records that the resolver could
not answer.

Do not hand-list the core set here. `scripts/ai-dlc/go/ai-dlc paths core` derives it from
`core-manifest.md` (fallback `reconcile/setup-sites.md` plus the fixture entries in
`ai-dlc-update/fixture-manifest.md`), the same source the
edit-time guard reads, so this backstop and the primary enforcement cannot
disagree about what core is. A restated list rots against the manifest silently
and in the one direction that matters: every entry it omits is a core subtree
this check stops firing on, and the omission reads exactly like a clean pass.

For each core file in that intersection lacking a matching `overrides/` entry
(frontmatter `shadows:` names that file):
(A changed core hook — an `ai-dlc-` file under `.claude/hooks/` — can have no `overrides/` shadow
and no setup-site, so it always takes the FAIL path below: hooks are machinery with
no consumer layer. A consumer's OWN hook, without the `ai-dlc-` prefix, is not core
and is not in scope.)

- If `.claude/skills/ai-dlc-update/reconcile/setup-sites.md` is present, read
  it (the one documented, one-directional exception to this file never
  otherwise depending on `ai-dlc-update`'s internals — it owns that file,
  this check only reads it) and compute the sprint's changed lines for this
  file: `git diff <sprint-base>..HEAD -- <file>`. **PASS** if every changed
  line falls entirely within a declared site's region (a `single-line` site's
  matched line, or a `heading-block` site's full span) — these are
  `ai-dlc-setup`-filled consumer config (model strings, ownership paths,
  deploy/smoke commands), not rulebook divergence, and need no override.
  **FAIL** if any changed line falls outside every declared site.
- If `setup-sites.md` is absent (an older `ai-dlc-update`, or a consumer that
  hasn't adopted it), fall back to the original file-level check: any edit at
  all to this file with no override → **FAIL**. Never treat the manifest's
  absence as a blanket pass.

**PASS overall:** the core-manifest intersection is empty, every touched file
has a declared override, or every touched file's changed lines resolve per the
above. **FAIL:** any core file has changed lines outside both override
coverage and (when applicable) declared setup-substitution sites.

**Caveat — line-granular, not sub-line.** A sprint diff that touches only the
fixed prose surrounding a masked site's captured value (leaving the value
itself untouched) still PASSES, since the whole line coincides with a
declared site. This is an accepted simplification, not an oversight: the
residual risk — a sprint quietly reording a command's fixed text — is caught
by `ai-dlc-update`'s own step-7v verification gate on the next run
(untangle) or step-7 mask/reinject anchor-drift check (ordinary pull), not at
sprint-close.

**Remediation (not "fix later"):** move the change to the correct layer — a
net-new rule to `extensions/`, a change to an existing core rule to an
`overrides/` entry shadowing it (`rule-authoring.md` routing). Then revert the
in-place core edit so core stays byte-reconcilable with upstream. (Editing a
declared setup-substitution site, e.g. re-running `/ai-dlc-setup` to change a
model string, needs no remediation — it already passes.)

**Minimum mechanism (Rule 26(c)).** Failure caught: in-place core authoring that
makes the next `/ai-dlc-update` clobber or false-conflict — the catch-22 regrown.
False-positive cost: one override declaration for a deliberate core-rule change.
Removal condition: core ships as an immutable package the skill loads, never a
writable tree.

### 26. Gate-check adjudication verdict (escalated llm checks).
<!-- CHECK_LOADED: 26 -->

**Scope.** Every gate (universal). The ONE check through which the lead adopts the
`gate-adjudicator`'s per-check verdicts for the `adjudication: llm` checks it escalated at gate
entry (the escalation preamble at the top of this file; `_gate-procedures.md`
"Gate-adjudication dispatch").

**Check.** Join the verdict at
`_bmad-output/gate-adjudication/<gate_nonce>.verdict.json`, then:

    scripts/ai-dlc/go/ai-dlc gate verdict check adjudication verdict <gate_type> <verdict_path> \
      --transcript <this session's transcript_path> \
      --transcript-dir <the directory that transcript sits in>

Exit 0 required. **Pass `--transcript-dir`. It is MANDATORY for the same reason it is at
Check 2:** the carve-out below verifies each suppression's operator citation against that
corpus, an operator authorizes a suppression in one session and the gate that leans on it
runs in another, and a gate run with no readable corpus applies the carve-out to nothing —
every `FAIL` then blocks, and the block names the reason, such as `no-corpus`. The validator DERIVES the escalated set from `enforcement-map.yaml`
(`scripts/ai-dlc/go/ai-dlc check adjudication expected <gate_type>` — the same derivation the adjudicator used) and fails closed: a
missing or unparseable verdict (exit 2), a malformed or stale verdict, an uncovered / unexpected / duplicated escalated
id, an empty evidence, an envelope or `gate_nonce` mismatch, or any per-check `FAIL` (exit 1)
blocks. The lead adopts an `llm` verdict ONLY through this check — evaluating one inline is a
Rule 20 solo violation.

**A per-check `FAIL` under an in-force `SUPPRESSED` entry does not block.** Check 2's rule
that a suppression does not block while in force reaches the escalated checks here and nowhere
else, because this is the only check that adopts them. The validator takes from
`scripts/ai-dlc/go/ai-dlc check suppressions`' own reading the suppressions that are well-formed, name a
catalog check and are within their lifetime, and joins them on `[<catalog>] <check-id>` against
the verdict's own `catalog`, and it verifies each row's `**Operator authorization:**` quote
against the transcript corpus with `scripts/ai-dlc/go/ai-dlc steering cite` — the same predicate
the Rule 28 remediation guard applies to the same rows — before the row can cover anything; a
covered `FAIL` is printed as `SUPPRESSED` and the gate proceeds.
The adjudicator's verdict is unchanged — the check is still recorded `FAIL`; what the entry
carries is the operator's licence to proceed past it, with the lifetime `escalations.md` gives
it. Absence fails closed: no `docs/escalations/pending.md`, a reading that was
refused, no readable transcript corpus, or a quote no genuine operator turn carries means that
entry (or, for an absence, every entry) covers nothing, and the block names which —
`unverified-cite` beside the failing ids when a citation did not verify, and
`verifier-error` when the verifier could not run at all, which is a tooling failure and
not a finding about the citation. The two readers differ in one respect that is a stated
limit: the guard's corpus arrives from the harness, the gate's is the directory this call site
names, so this check is only as honest as the corpus the lead points it at — the same
property `AI_DLC_ESCALATIONS` has, and of every validator the lead runs.

**PASS:** exit 0 — every escalated check covered, well-formed, each PASS or `FAIL` under an
in-force `SUPPRESSED` entry naming it. A `FAIL_WAIVED` is accepted only with a `waiver_id` resolving to a current-sprint `OVERRIDDEN` entry, or `SUPPRESSED` entry naming this check, whose citation verifies. A waived gate records `26 PASS` in gate-checkpoint, because the gate passed under a verified waiver, while the per-check value lives in the verdict. **FAIL:** any nonzero exit.
The `scripts/ai-dlc/go/ai-dlc check adjudication series` rung over these verdicts runs
at `## Gate Failure` step 4, which says how to read its vacuous line.

**Minimum mechanism (Rule 26(c)).** Failure caught: the lead judging an `adjudication: llm`
check inline, in the same context that produced and steered the work under judgment, and so
silently mis-judging or skipping it — a check that cannot fire reads exactly like one that
passed, and an absent verdict reads exactly like a clean one. False-positive cost: one
adjudicator dispatch and one script call per gate. Removal condition: retire if every
escalated check becomes script-adjudicated, or if those judgments are carried out in a fresh,
independent context by a route other than this dispatch.

### 27. Routing sanity — a subordinated defect (first planning gate).
<!-- CHECK_LOADED: 27 -->

**Scope.** Fires only at the **first planning gate** of a pipeline (the first
gate whose `last_completed_step_file` is the variant's opening step), and only
when the recorded `pipeline_variant` is one of `{greenfield, feature,
brownfield-a, brownfield-b, brownfield-c, carry-over}`. SKIPS `{bug,
sprint-execute, analysis-only}` — a defect correctly routed to `bug` needs no
re-adjudication, and the other two describe no defect. This is the same scope
posture as Check 1c: a misrouted defect lands on exactly these non-bug planning
paths, so the check fires where the failure lands. On a later planning gate in
the same pipeline, cite the first gate's verdict and PASS.

**Why escalated (`adjudication: llm`).** This is a read-and-compare judgment, so
it is escalated once per gate to the fresh `gate-adjudicator` and adopted through
Check 26 (the lead never evaluates it inline — Rule 20). The adjudicator
**re-derives the signals from `user_request_verbatim` in the snapshot's Pipeline
Position — it does NOT trust the router's recorded `bug_signal_present`.**
Re-reading the raw request is what closes the self-declaration hole: the router
that misclassified also wrote the booleans, so a check that only read them back
would pass vacuously on the exact failure it exists to catch.

**Check.** Reading `user_request_verbatim` on its own substance (a bug signal is
any description of the system behaving contrary to intent — a failure, a
misreport, wrong/stale values, a regression — whatever words carry it; the
literal token "bug" is not required — see `route-fresh-start.md` Step 2):

**FAIL** when the verbatim request describes a production defect AND also carries
a carry-over or sprint-execute signal (a backlog / "next sprint" / "run the
stories" request), while the recorded `pipeline_variant` is not `bug` AND
`clarification_asked` is neither `yes` nor `n-a`. That is a defect subordinated
into a non-bug route without the Rule 11 clarifying question `route-fresh-start.md` Step 4
makes mandatory for the mixed case — the `bug` path (repro-first triage,
Falsification ladder) was skipped for the full planning cycle on a defect that
was never triaged as one.

**PASS** when any of: the verbatim carries no defect signal; the defect and the
carry-over/sprint signal do not co-occur; `pipeline_variant` is `bug`;
`clarification_asked` is `yes` (the operator was asked) or `n-a` (the operator
pre-directed the priority — a defect the operator explicitly deferred is a
disposition, not a misroute).

**Migration safety (do not wedge an in-flight sprint).** If the snapshot carries
no `user_request_verbatim` field at all, it was written before this release and
the adjudicator has nothing to re-classify. Report **PENDING** with one line
("routing record predates v0.76.0; Check 27 cannot re-adjudicate") — never FAIL.
A pre-migration snapshot is not a misroute, and a fresh start after this release
always writes the field (`route-fresh-start.md` Step 6).

**Minimum mechanism (Rule 26(c)).** Failure caught: a prompt naming defects in
substance while carrying none of the routing tokens — a "fee-display failure"
and a "wide-mode misreport", neither containing the word "bug" — folded into a
carry-over story as sub-questions and run through the full planning cycle on an
unverified hypothesis, with the mandatory mixed-signal question never firing. False-positive
cost: one clarifying question, or one `n-a` annotation when the operator already
dispositioned the item. Removal condition: retire when routing is no longer
LLM-judged from free-text input — i.e., when the variant is derived from a
structured intake the operator fills in directly.

### 28. Spec-layer adoption is declared (all planning gates).
<!-- CHECK_LOADED: 28 -->

**Check.** Run `scripts/ai-dlc/go/ai-dlc check spec-adoption verdict <sprint_id>`.

- Exit 0 printing `IN-FORCE` — Checks 29, 30 and 31 are in scope this sprint.
- Exit 0 printing `SKIPPED-PRE-ADOPTION` — Checks 29, 30 and 31 report that same
  token and do not run. **Record the token in the gate log.**
- Exit 2 (`PENDING`) — the gate FAILS. Escalate as Rule 12 HARD_BLOCK once; the
  floor is declared with `scripts/ai-dlc/go/ai-dlc check spec-adoption declare <sprint>`, by the operator or on a timed decision that
  releases `DECLARE spec-adoption <sprint>`.
- Exit 1 — the declaration exists and is malformed. The gate FAILS.

**A missing declaration is never a pass.** A scope clause that skipped the spec
checks whenever no spec artifact was present would be indistinguishable from the
failure it masks: a project that never adopts, a project that adopted and quietly
stopped, and a project with a perfect spec all produce the same silence. The floor
replaces silence with a token. This is the same posture Check 16 takes on an absent
`setup-sites.md` — never treat an absent declaration as a blanket pass.

**Minimum mechanism (Rule 26(c)).** Failure caught: spec checks that cannot fire,
reporting nothing in a way that reads as passing. False-positive cost: one operator
declaration, once per project. Removal condition: retire when no supported
consumer predates the spec layer.

### 29. Spec kernel integrity (planning gates, spec layer in force).
<!-- CHECK_LOADED: 29 -->

**Scope.** Skip unless Check 28 reported `IN-FORCE`; on
`SKIPPED-PRE-ADOPTION` report that token and move on.

**Scope — not yet authored.** Report `NOT-YET-AUTHORED` and move on when the gate
being validated is a variant's OPENING planning gate and this sprint's
`_bmad-output/specs/s<N>/` does not exist. **`NOT-YET-AUTHORED` is deliberately not
`EXAMINED NOTHING`**: that one reports
that a validator RAN and resolved no subject, which is a legal terminal state for a
subject that claims nothing. This one reports that the check must not run yet,
because the step that authors its subject has not executed — a statement about
pipeline ORDERING, not about an empty subject. Recording the distinction here
because `NOT-YET-AUTHORED` is printed by `scripts/ai-dlc/go/ai-dlc check request-coverage` and
`scripts/ai-dlc/go/ai-dlc check spec-shape sprint` and no rule binds its spelling, so nothing mechanical
would catch a fourth spelling of either state. Check 28 resolves a DECLARATION, not an
artifact, so an adopted project reports `IN-FORCE` at a gate that runs BEFORE
`discovery.md` §4b authors the kernel (or, for `feature` and `carry-over`,
`requirements.md` §4(b)) — the carry-over variant opens at
`carry-over-evaluation.md`, which runs the planning gate at its own step. **This is
not the blanket "no spec present, so pass" that Check 28's own body refuses**, and
the difference is the whole clause: that pass cannot tell a project that never
adopted from one that adopted and stopped, whereas this arm fires only where the
authoring step demonstrably has not run yet, and reports a token rather than
silence. Where the spec directory exists and the named `SPEC.md` does not, that is
a real absence and this arm does NOT apply.

**Check.** Read `_bmad-output/specs/s<N>/<slug>/SPEC.md` in `offset`/`limit` chunks of at most 16 KB and re-grade it against
BMAD's Spec Law in a fresh `gate-adjudicator` subagent (Rule 20). Read the
`.memlog.md` verdict entries but do NOT adopt them: BMAD's Self-Validate is run by
the agent that authored the spec, and a law graded by its own author is a law with
no enforcer. Re-grade:

1. Each capability has both `intent` and `success`.
2. Intents describe WHAT, not HOW. Implementation prescription belongs in a
   companion.
3. Constraints actually bend a design decision. A constraint that rules nothing out
   is decoration.
4. At least one explicit non-goal.
5. EARS success fields, graded per bullet and per capability:
   - **Shape, per bullet.** Every bullet of every `success` field starts with one of `THE`, `WHILE`, `WHEN`,
     `WHERE`, `IF` and contains `SHALL`. A single-line `success:` value is one bullet. The adjudicator runs
     `scripts/ai-dlc/go/ai-dlc check spec-shape file <SPEC.md>` itself (a read-only Bash call) and reads its output for
     this half; it does not re-derive the shape.
   - **Substance, per bullet: name the decider of each SHALL response.** The grader judges what each `SHALL`
     asserts. Each response is decided by a test outcome; a program's output; or a read of the system's own
     built or deployed state or output (a response, refusal, log line, alarm, API reply, built default or
     stored config). A response decided only by a person's act is an obligation: an operator firing, a story
     editing, a read being taken, something being built. So is a response decided only by a record that
     evidences work: a diff read, close record, enumeration, disposition list, re-derivation, or backlog or
     ledger entry. An obligation response FAILs and moves to Constraints. A qualifier clause around an
     observable response is a NOTE, never a FAIL. A qualifier says how the response is evidenced ("with a
     recorded mutation-RED"), what ordering applies ("the test lands before …"), or what is recorded if the
     observation never comes ("recorded as an unresolved risk").
   - **Substance, per capability.** At least one bullet states the system's response to a trigger, so a
     setting that does nothing fails some bullet. A capability whose bullets only state setting values FAILs.
     This is the config-delta case the clause exists for.
6. Capability IDs are stable — no `CAP-<n>` reused or renumbered against the
   memlog.
8. Lean prose. A requirement stated twice FAILs. That means two `SHALL` responses, or a `SHALL` response and a
   Constraints item, or two Constraints items, that state the same requirement on the same subject with neither
   citing the other. The grader names both sites, and the repair keeps one home. A second mention that cites its
   home ("the ordering is the Order constraint's") is a reference. A qualifier clause that repeats a Constraint
   is a NOTE. Length and density alone are a NOTE, never a FAIL.

**Complete list.** A FAIL lists every unmet site in the whole SPEC, per clause, with its line. A later pass that
FAILs a line unchanged since an earlier pass of the same series graded it cites that earlier row.

**Gate FAILS** on any unmet clause. Remediation: re-run `bmad-spec` with the
correction as input so the kernel is re-derived from the memlog. Do NOT hand-edit
`SPEC.md` — bmad-spec is its single writer and overwrites external edits on the
next derive. The correction recasts the failing bullet or moves it to Constraints, and it never replaces a
bullet with a pointer to another bullet. The shape lint of Check 29a then runs on the re-derived `SPEC.md`.

**Minimum mechanism (Rule 26(c)).** Failure caught: a capability whose success
signal cannot be tested, graded acceptable by the agent that wrote it — the shape
that let a config-delta requirement pass discovery, research, architecture and
three gates with no acceptance criterion able to catch its inertness.
False-positive cost: one adjudicator round-trip per planning gate. Removal
condition: retire when BMAD's Self-Validate runs in a process the authoring agent
does not control.

### 29a. Spec kernel shape lint (planning gates, spec layer in force).
<!-- CHECK_LOADED: 29a -->

**Scope.** Skip unless Check 28 reported `IN-FORCE`; on `SKIPPED-PRE-ADOPTION` the
gate records SKIP `reason=pre-adoption`. At a variant's opening planning step with
this sprint's `_bmad-output/specs/s<N>/` absent, the script prints
`NOT-YET-AUTHORED` and exits 0 with `SKIP not-yet-authored`, which the gate records as
SKIP `reason=not-yet-authored`.

**Check.** Run `scripts/ai-dlc/go/ai-dlc check spec-shape sprint <n> <step.md>`; exit 0 required, exit 1 (a
finding) or exit 2 (a refusal) FAILS the
gate, and `SKIP not-yet-authored` (NOT-YET-AUTHORED, above) is SKIP `reason=not-yet-authored`. The script lints
the one `SPEC.md` under `_bmad-output/specs/s<N>/` for Check 29 clause 5's shape
half and for the presence of `intent`, `success`, a non-goal and unique `CAP-<n>`
ids. Each finding prints `<file>:<line> <arm> <CAP-id> <text>`; a WARN prints
with exit 0.

**Remediation.** Re-run `bmad-spec` with the finding as input: the correction
recasts the failing bullet or moves it to Constraints, and it never replaces a
bullet with a pointer to another bullet. Do NOT hand-edit `SPEC.md`. The lint
then runs on the re-derived file.

**Minimum mechanism (Rule 26(c)).** Failure caught: a `success` bullet with no
EARS keyword or no `SHALL`, or a bullet replaced by a pointer, reaching the
adjudicator and failing Check 29 one pass at a time. False-positive cost: none
measured on the committed SPEC versions it was run over; a hit is one `bmad-spec`
re-derive. Removal condition: retire when `bmad-spec` refuses to write a
`success` bullet that fails this shape.

### 30. Spec join integrity (story gates, spec layer in force).
<!-- CHECK_LOADED: 30 -->

**Scope.** Story-level gates only, and only for stories whose **creation** sprint
is at or after the Check 28 floor. A story authored before the floor and completed
after it is out of scope — binding to the gate's sprint instead would
retroactively spec-require a story written before the layer existed. Report
`SKIPPED-PRE-ADOPTION s<story-sprint> < s<floor>` for those.

**Check.** At the gate, `scripts/ai-dlc/go/ai-dlc gate arms` runs `check spec-join` for
this row. Of the row's files only the stories can be named to it (`--story`); every other one is read at a fixed place. The row reads the sprint's spec folder, the PRD,
each in-scope story, the sprint's locked requirements at
`_bmad-output/planning-artifacts/s<N>/locked-requirements.md`, the spine at
`_bmad-output/planning-artifacts/s<N>/architecture-spine/ARCHITECTURE-SPINE.md` and
`lint_spine.py`'s JSON output at
`_bmad-output/planning-artifacts/s<N>/architecture-spine-lint.json`.
Exit 0 required. A spine or lint JSON that is not at its path fails the row: put the architecture
step's output there (`architecture.md` section 2) and run `gate arms` again.
After any edit of the spine that repairs this gate, lint it again before `gate arms`; the lint must exit 0:
`uv run .claude/skills/bmad-architecture/scripts/lint_spine.py --workspace _bmad-output/planning-artifacts/s<N>/architecture-spine/ -o _bmad-output/planning-artifacts/s<N>/architecture-spine-lint.json`.

**A direct run of `check spec-join` PASSES `--locked-requirements` WITH THIS SPRINT'S
`locked-requirements.md` WHENEVER THE SPRINT HAS ONE.** That file DECLARES join (1)'s population. Without it the population is
every `LR-<...>` identifier appearing anywhere in the memlog, and a memlog is a running
narrative rather than a declaration — an id that a typed entry merely MENTIONS, including
one written down precisely because it does not exist, is then read back as a locked
requirement and hard-blocks the gate.

**It must name the SAME SPRINT as `--spec`.** Pointing it at a neighbouring sprint declares
a population this memlog has never mentioned; the validator refuses that rather than
passing, and the refusal names this as the likely cause.

**Only a direct run may OMIT the flag, for a sprint that genuinely ships no
`locked-requirements.md`,** and it then falls back to the scan. At the gate a missing file
fails the row. Passing an empty value is refused: it is not a way to say "there is none".

The validator prints the population it read on every path. Read that line and record it.

**`--trace-verdict` is NOT passed at this gate.** The pipeline takes no
`bmad-testarch-trace` run, so no `gate-decision.json` exists to name: the
`AC → test` leg is carried by the test strategy (`stories-test-strategy.md`, the
test-design steps 2 and 3) and by Check 21. Do not synthesise `gate-decision.json`
to arm the flag. The flag remains supported by the validator so that a trace taken
AFTER implementation can arm it without a script change.

**`CAP-<n>` may carry a single lowercase suffix, and that is the producer's grammar.**
`bmad-spec` never renumbers, so a capability inserted between two existing ones is
spelled `CAP-1a`. The validator parses that form. **A capability is DECLARED by its
definition bullet** — `- **CAP-<n>** — <intent>`, outside any fenced block — never by
being mentioned: reading ids out of prose lets the English plural in a kernel sentence
("the `CAP-1s` described above") mint a phantom capability that then hard-blocks the FR
and AD joins. **Declaring one any other way DISARMs rather than dropping it.** A heading,
a table row, a numbered item, `__CAP-2__` or `**_CAP-2_**` are all real markdown
declarations that this reader cannot parse, and a reader that narrows its population
silently is the same defect as one that cannot spell an id — the capability leaves the
set, is exempt from every join, and a story citing it is accused of citing an id that does
not exist. So the declarative-looking ids and the parsed ones are derived separately and
must agree; disagreement is the finding. A kernel that mentions capabilities and defines
none also DISARMs, because that is a producer-grammar change and not a spec with zero
capabilities. A `CAP-<digit>...` token it cannot
parse in full DISARMS at exit 2 rather than being skipped: an unparsed id is dropped
from the capability set, exempt from every join, and any story citing it is reported as
citing an id that does not exist — the accusation lands on the author, not on the gap.

The joins: every locked requirement reaches a `CAP-<n>`; every `CAP-<n>` is bound by
an architecture decision (`- **Binds:**` in the spine, where a marker line whose ENTIRE
value is `all` binds every capability — it must be the whole value, on that physical
line, because a continuation line beginning "all routing decisions are deferred…" would
otherwise fold into the marker and switch the join off spine-wide while printing the same
summary as a spine that closes it; the short-circuit now announces itself as a note) — a capability no AD governs was never designed. That leg admits a third
disposition too: `- **No-AD:** <CAP ids> — REASON: <why>` in the spine records a
capability an architect DELIBERATELY declined to write an AD for, which is the real state
of a capability that extends an existing pattern and introduces no new mechanism class.
It is type-anchored to the spine's own bullet grammar and requires the literal `REASON:`
with text after it; it is reported as a note. **Every id a No-AD names must be a
capability that no AD binds**, or the gate FAILs: a disposition for an id `SPEC.md` does
not define excuses nothing, and one for a capability an AD has since bound leaves the
spine asserting both while this join reads only the half that does not fire. Both have
the same one-line remedy: delete the id. Never author an AD to satisfy the join: that
fabricates architecture for a decision nobody made; every `CAP-<n>` is cited by
a functional-requirement entry in `prd.md` (**not** in BMAD's `FR Coverage Map`,
which is not a traceability surface at all: the strings `CAP` and `LR-` appear
nowhere in that skill, and its instructed output is literally
`FR1: Epic 1 - [Brief description]`. Whether a given run preserves a richer FR label
is the author's discretion, not the tool's contract, so a check reading that map is
non-deterministic by construction. FR-to-epic traceability is judged by the readiness gate,
`bmad-sprint-planning`'s `readiness` intent, and is advisory there); every story `capabilities:`
entry resolves to a
capability `SPEC.md` defines. The `LR → CAP` leg admits THREE dispositions, not two: map
the requirement to a capability, record it SUPERSEDED/AMENDED, or — for a requirement that
asserts no behaviour of its own and correctly maps to none, such as a WHAT/HOW meta-clause
governing how the other locked entries are READ — record
`- (disposition) LR-<id> NO-CAPABILITY <reason>` in the memlog. That entry is type-anchored
and requires the reason; it is reported as a note, never passed in silence. The `LR → CAP` leg reads the memlog, which is
append-only and never reordered; `SPEC.md` is only read for the capability set,
never as an anchor, because it is re-rendered on every derive. Byte anchoring of
requirement TEXT stays Check 3b's job against the product brief — the spec adds
no anchor target.

**Every story `frs:` entry resolves to an FR id `prd.md` spells**, read with the same
grammar as the `CAP → FR` leg. An id the PRD does not carry FAILs;
an absent or empty `frs:` field is reported as a note.

**The borrowed verdicts are decided here, not observed.** `lint_spine.py` exits 0
unconditionally and leaves the call to its caller; a non-empty `ad_fields` or
`placeholder` finding set FAILS. This gate passes no `--trace-verdict` and reads no
trace verdict. When a trace taken after implementation arms that flag, a
`bmad-testarch-trace` decision of `FAIL` FAILS, and `CONCERNS` and `WAIVED` are recorded
in the gate log with the matrix path cited.
Both verdicts are read from a NAMED KEY, never by scanning the file: `lint_spine.py`
severity comes from its own `by_severity`/`severity` fields, and the trace decision
from `gate_status` — `gate-decision.json` also carries `p0_status`, `p1_status` and a
prose `rationale`, any of which can hold the token FAIL while the gate decision is
CONCERNS. An absent or unreadable `gate_status` is DISARMED: `NOT_EVALUATED` runs
write no such file, and a gate that did not evaluate reads exactly like one that
passed.

**The story `capabilities:` field has THREE states, and they are three verdicts.** An
empty field must never print *"carries no `capabilities:` frontmatter field"* — a sentence
that is false whenever the field is sitting right there in the frontmatter. A wrong
diagnosis on a hard block is how checks get turned off: the author reads it, looks at the
field, and concludes the check is broken. Measured on the reference consumer, 3 of the 4
in-scope stories were told a field they carry is absent.

| State | Verdict |
|---|---|
| key absent | **FAIL** — nothing was claimed; add the field |
| key present, empty, no `capabilities_rationale:` | **FAIL** — the story CLAIMS it implements no capability and does not say why. A different defect from a missing field, with a different remedy |
| key present, empty, with `capabilities_rationale:` | **note** — a declared disposition, recorded in the gate log, not passed in silence |

**Exit 2 is a FAIL, not a skip** — a zero-capability kernel, an absent
`FR Coverage Map`, or an unreadable input closes every join vacuously.

**Minimum mechanism (Rule 26(c)).** Failure caught: a requirement that reaches no
capability (a silent drop that leaves every downstream artifact internally
consistent), a definition re-transcribed per story instead of cited once, and a
BMAD finding that nothing acted on. False-positive cost: one `capabilities:`
frontmatter line per story. Removal condition: retire when BMAD makes
`lint_spine.py` and `epic-coverage-validation` blocking on their own.

### 31. Acceptance-criterion falsifiability (story gates, spec layer in force).
<!-- CHECK_LOADED: 31 -->

**Scope.** As Check 30 — story gates, creation sprint at or after the floor.

**Check.** Run `scripts/ai-dlc/go/ai-dlc check ac-falsifiability <each in-scope
story>`; exit 0 required. Per acceptance criterion it asserts that no term from the
`AC_UNBOUNDED_TERMS` block in `stories-test-strategy.md` appears unless that AC
carries a `falsifiability_waiver:` line, and that every `prior_evidence:` citation
resolves to a path on disk and to a literal in that file when an anchor is given.

**Complements Check 3a, does not duplicate it.** 3a asks whether the ACs COVER the
requirement; it never reads whether an individual AC states a predicate a verifier
can fail. An AC can cover every element of its requirement and assert nothing.

**One list, not two.** The script reads the term list out of the step file between
the `AC_UNBOUNDED_TERMS` sentinels and carries no fallback copy. Exit 2 when the
list is unreadable or parses to zero terms — a zero-term scan reports every story
clean and prints the same shape of line as a full one.

**Exit 2 also fires on a story that declares acceptance criteria and presents none
in the mandated header form.** That is a FAIL. An AC the checker cannot read is not
an AC that passed.

**Minimum mechanism (Rule 26(c)).** Failure caught: an AC whose predicate has no
failing case, so a gate reading it records PASS for a verification never performed;
and an AC citing prior evidence that is not retrievable at verification time.
False-positive cost: an AC using a forbidden term over a set it does enumerate
costs one word rewritten. Removal condition: retire when Check 3a's adjudicator is
required to construct and record a concrete failing case per AC, which subsumes
both clauses.

### 32. Every BMAD invocation resolves (all planning gates).
<!-- CHECK_LOADED: 32 -->

**Check.** Run `scripts/ai-dlc/go/ai-dlc check bmad-invocations`; exit 0 required. For
every `/bmad-*` call site in the installed rulebook it asserts the skill directory
exists AND that any `LOAD the FULL <path>` target inside its `SKILL.md` resolves.

**A directory-existence check is not enough, and that is the whole reason this
exists.** BMAD ships dead loader shims beside live self-contained skills under
names that differ by one word. A shim's directory exists, its `SKILL.md` exists,
and its only instruction points into a module layout BMAD abandoned — so the
pipeline invokes a name that resolves as a skill and loads nothing, while the
working equivalent sits beside it. Resolution is against `.claude/skills` by name;
a consumer can carry a second, stale skills tree whose same-named loaders point at
abandoned paths, and reading that one inverts every verdict.

A skill whose `SKILL.md` announces itself DEPRECATED is **reported, not failed** —
it resolves today and is a dangling name on some future release, so the deadline
must be visible without blocking a working pipeline.

**Exit 2 is a FAIL** — no skills root, or zero enumerated call sites. A scan that
found no call sites prints the same clean line as one that found them all healthy.

**Minimum mechanism (Rule 26(c)).** Failure caught: a step file invoking a BMAD
name that does not exist, or one that resolves and loads nothing. Both let the lead
report having run a workflow that never ran. False-positive cost: none observed —
the check reads names the rulebook already commits to. Removal condition: retire
when BMAD publishes a machine-readable manifest of live skill names that the pull
can diff against.

### 33. Every identifier the operator named reaches this sprint's scope (all planning gates).
<!-- CHECK_LOADED: 33 -->

**Scope — not yet authored.** The script decides this clause, keyed on the gate's
own step (`--gate-step`, the `--step` the gate runs under). When this sprint's
`_bmad-output/planning-artifacts/s<N>/locked-requirements.md` does not exist, the
step is a variant's OPENING planning step, and the requests file holds an operator
entry, it prints `NOT-YET-AUTHORED` first and exits 0 with `SKIP not-yet-authored`, which the
gate records as SKIP `reason=not-yet-authored`. The opening steps are the ones the program derives from
`route-fresh-start.md`'s Step 6 route table: every step of a route's Pipeline Sequence that comes before its first
`discovery` or `requirements` step, not only its First Step (brownfield-c runs `doc-reconciliation` and then `doc-repair-backfill` before `discovery`, `route-fresh-start.md` Step 6). `discovery.md` §4a authors
the file, and the `requirements` step (§3, same grammar) writes it for the `feature`
and `carry-over` variants. Any other step with the file absent, an absent requests
file, or a requests file with no operator entry exits 2 and FAILS.

**The condition is the FILE, never the sprint slot, and keying it on the slot makes
this arm unable to fire on the case that motivated it.** The opening step writes
`s<N>/carry-over-evaluation.md` and its `s<N>/coe-adversarial-p<M>.md` series
BEFORE running its own gate, so the slot always exists by the time this check runs.
Measured at the two carry-over opening gates that produced this finding: at s307 the
slot held four files with `locked-requirements.md` absent — the reproducing case —
and at s308 it held seven with the file present. A slot-existence conjunct
self-excludes on the first and routes it to the real-absence FAIL this clause exists
to prevent.

Check 29 carries the same clause for the spec kernel, and the two are NOT symmetric:
its subject is `_bmad-output/specs/s<N>/`, which no opening step writes, so a
directory condition is correct there and wrong here. Both state their own condition
rather than sharing an anchor, because a check body is loaded on its own by
gate-type slicing and a reference to a sibling check is not loaded with it.

**Check.** Run `scripts/ai-dlc/go/ai-dlc check request-coverage --requests
_bmad-output/operator-requests-history.md --brief
_bmad-output/planning-artifacts/s<N>/locked-requirements.md --sprint <n>
--gate-step <step.md> --cite-sha <user_request_cite>`; exit 0 required, and `SKIP not-yet-authored`
(NOT-YET-AUTHORED, above) is SKIP `reason=not-yet-authored`. **`--brief` names whatever carries
this sprint's LOCKED blocks**, which since discovery.md §4a (or, for `feature` and
`carry-over`, requirements.md §3) moved them is the sprint slot's
`locked-requirements.md`, not the durable brief. Every `CO-`, `LR-`, `CAP-`
and `Epic-` identifier in the operator's captured request must appear inside a
LOCKED bullet this sprint commits to, or carry a
`<!-- NOT-IN-SCOPE: <id> — <reason> -->` disposition in those same blocks.

**What this catches that nothing else did.** Every byte-level guarantee in the
pipeline terminates at the LOCKED blocks — Check 3b anchors stories to them, Check
30 joins capabilities through them. They are the LEAD's restatement of the ask,
authored across a hop with no mechanical join at all. So a plan can be perfectly
self-consistent from the brief forward while sharing nothing with what was asked
for, and every downstream check reads green. Judge a LOCKED block by the
identifiers the operator's request names, never by the plan's own consistency:
a block that omits any of them without a NOT-IN-SCOPE disposition fails, whatever the downstream checks say.

**A mention is not a commitment.** Briefs accumulate one LOCKED block per sprint
and blocks cite each other constantly. Coverage is measured only against bullets
headed by an `LR-S<n>-` id of THIS sprint — what a committed bullet cites is
committed; what surrounding prose mentions is not. Reading the whole block instead
scores the previous sprint's references as coverage and passes the exact failure
this exists to catch.

**Exit 2 is a FAIL, and each of its causes matters.** No captured request means the
hook is absent or the ask predates it — no evidence, which must never render as no
problem. No LOCKED bullet declaring this sprint's id means there is no declared
scope to compare against — an unanswerable question, not a clean one.

**A zero identifier count is reported, not passed silently.** `identifiers_scanned`
prints on every path that compares, including NOT-APPLICABLE. Across 23 measured requests, 18
named at least one identifier (mean 4.0, max 13) and **5 named none** — on those
this check has no subject and says so. It is not a general scope-fidelity check.
**Read the line, not just the exit code.** That road exits 0 and prints
`NOT-APPLICABLE: EXAMINED NOTHING`, then `SKIP empty`. Any output line containing `EXAMINED NOTHING`
means the check verified nothing, and that exit 0 is not a pass.

**Do NOT resolve a failure by editing the captured request.** Rule 13 reserves
WHAT-changes to the operator; back-filling the ask to agree with the plan is the
silent drop this catches, laundered.

**Minimum mechanism (Rule 26(c)).** Failure caught: the dominant work of a sprint
absent from the sprint's own plan, with every downstream artifact internally
consistent. False-positive cost: one disposition line per identifier the sprint
legitimately does not take — measured at 4.0 per id-bearing request. Removal
condition: retire when a spec-layer join covers `request → CAP` directly, making
the identifier proxy redundant.

### 34. The operator saw the scope before the sprint planned against it (all planning gates).
<!-- CHECK_LOADED: 34 -->

**Check.** Run `scripts/ai-dlc/go/ai-dlc check scope-confirmation --snapshot
_bmad-output/pipeline-snapshot.md --answers
_bmad-output/operator-answers-history.md --backlog
_bmad-output/planning-artifacts/carry-over-backlog.md`; exit 0 required. The routing record's
`scope_confirmed` must read `confirmed`, `corrected` or `timed`. With `timed`,
`scope_confirmed_cite` names the `DP-<s>-<n>` that released this scope, and the script
verifies it; otherwise `scope_confirmed_cite` must resolve to a `SHA256:` entry the PostToolUse capture hook wrote — or be the
literal `none` against a capture file holding no entries at all.
`scope_deferred_items` must be `none` or a one-line bracketed list whose every id
is well-formed and resolves to a `### <id>` item, not CLOSED, in the carry-over
backlog or its archive — the part of the ask Step 6 deferred, filed where the
next sprint's carry-over evaluation will read it.

**The locked-scope arm refuses a lead-deferred confirmed item.** The check also reads
`_bmad-output/operator-requests-history.md` and `docs/escalations/pending.md`, and exits 1
on any entry whose canonical status is `DEFERRAL_REQUEST`, filed at or after the hook's
timestamp on the cited scope answer (for `timed`, the time the decision was shown), that names a confirmed item: a carry-over id the
operator's ask named (the entry `user_request_cite` resolves to) or a `CO-S<sprint_id>-`
id. Put that deferral to the operator as a Rule 12 HARD_BLOCK instead
(`carry-over-evaluation.md` §4). A leg that cannot be read — no resolvable ask cite, no
integer `sprint_id` — prints `SKIP` naming itself, and the closing line names the legs that
ran: `PASS` only when both did, `PARTIAL` when one did, `SKIP` when neither did. Read that
line, not the exit; a `PARTIAL` or `SKIP` is exit 0 and has checked less than the whole
confirmed scope. Two shapes pass this arm and are not caught: a confirmed item deferred
with no `CO-` id, and an entry naming an approved deferred id beside a locked one.

**What this catches.** A sprint that planned against a scope no operator ever saw.
Rule 3(d) makes the sprint-scope pause point mandatory at `route-fresh-start.md` Step 6, and
until this check existed that mandate had no enforcer — a prohibition with no
mechanism is a suggestion, and the sprint this was written for broke no rule at
all. It resolved the scope wrongly at hour one, and the first human to look at
that reading did so on day 7.

**Why it is separate from Check 33 rather than an arm of it.** Check 33 reports
NOT-APPLICABLE when the captured ask names no identifier, which was 5 of 23
measured requests. An arm inside it would go silent on roughly a fifth of sprints
while still printing a clean line. The pause point is unconditional, so its
verifier is too.

**The cite is the whole check; the boolean alone is worthless.** `scope_confirmed`
is a field the lead writes about a conversation the lead had — the same
self-declaration shape as the pre-`user_request_cite` routing record, where the
router that misclassified also wrote the booleans attesting it had not. The hash
resolves into `operator-answers-history.md`, which the hook writes from its own
PostToolUse payload before any agent sees it, and it covers the ANSWER only. The
lead chooses which hash to copy and cannot author what it resolves to. **A lead
must never compute this hash itself** — a hash computed over text the lead chose
resolves perfectly and proves nothing.

**A `PENDING:` line with exit 1 is a FAIL of this gate, and its four causes are deliberately narrow.** A snapshot with
no routing record at all predates the release that created one. A consumer with no
`operator-answers-history.md` has not installed the capture hook, so nothing could
have recorded the answer whatever the lead did, and failing there would blame a
lead for a missing hook. An ABSENT `scope_deferred_items` on a record whose cited
answer predates the release introducing the field is a legacy record. **"No
`scope_confirmed` field" is NOT one of them** — that reading is indistinguishable
from a lead on the current release skipping the pause point, and it fails open on
precisely the conduct this check exists to catch. Once the capture file exists the
hook is live, and a missing field is the lead's. The third cause is decided the
same way, from records no agent writes: the hook's timestamp on the cited answer
against the commit that first stamped `.claude/.ai-dlc-version` at the release
introducing the field. An answer given before that commit is PENDING; one given
after it is a FAIL. Where the date cannot be decided — a `none` cite carries no
answer timestamp, or there is no git history or no stamping commit — it is PENDING.
The fourth cause is a timed decision that could not be verified here.

**Exit 2 is a FAIL.** No snapshot at the resolved path means the verdict would be
about nothing. The same holds for a `scope_deferred_items` list whose carry-over
backlog or archive exists and cannot be read: an id looked up in a file nobody
could open is not a filed item, and it is refused rather than acquitted. `answers_entries_scanned:` prints on every path including PENDING,
so a run that scanned an empty capture file cannot read like one that scanned
forty healthy entries.

**Minimum mechanism (Rule 26(c)).** Failure caught: a planning gate passing on a
scope the operator was never shown, or on a confirmation citing a record that does
not exist. False-positive cost: none on a consumer running the capture hook — the
field is written once by `route-fresh-start.md` Step 6 and never rewritten, so the check reads
back one line the router already had to write. Removal condition: retire when the
scope confirmation becomes a harness-enforced precondition of loading the first
planning step, so a sprint cannot reach a planning gate without it.

### 35. Snapshot content that left the file went somewhere (all planning gates).
<!-- CHECK_LOADED: 35 -->

**Check.** Run `scripts/ai-dlc/go/ai-dlc check snapshot-conservation`; exit 0 required.
It diffs `pipeline-snapshot.md` from the last resolvable gate sha in
`gate-metrics.jsonl` to the working tree, and reports every substantive line that
left the file and is present in no tracked markdown file anywhere in the
repository. At or above the floor of 40 destroyed lines it FAILS and names them.

**What this catches.** A trim that deleted instead of moving. Rule 25(a) requires
superseded snapshot content to move to `pipeline-snapshot-history.md`; nothing
verified that it did.

**Why the byte budget cannot answer this.** `scripts/ai-dlc/go/ai-dlc check artifact-budget` measures
SIZE, and a snapshot that got smaller reads identically whether its content was
relocated or dropped. The two remedies are the same remedy unless something checks.

**Why the predicate is survival, not coverage.** A join requiring history additions
to match snapshot deletions was measured against the reference consumer and does
not work: six of the seven largest evictions wrote to the history file in the same
commit, and four of those six still destroyed 75% or more of what they removed. The
question Rule 25(a) asks is whether the text still exists, so that is the question
this asks.

**The floor is measured, not chosen.** Per-commit destroyed-line counts in the
reference corpus run 1..35 and then jump to 62, so any floor in 36..62 selects the
same set. Rewording lands below it; a trim that deleted a section lands above it.
Override `AI_DLC_SNAPSHOT_CONSERVATION_FLOOR`. **A reworded line reads as destroyed
here** — that is the false-positive class, and the floor is what bounds it.

**Exit 2 is a FAIL.** No git history, or a `gate-metrics.jsonl` that exists and
cannot be parsed, means the verdict would be about nothing. **NOT-APPLICABLE is
exit 0 and prints why**: no snapshot, no metrics file at all, or no recorded gate
sha this repository can resolve. `base_sha`, `lines_removed` and `lines_destroyed`
print whenever a snapshot exists, so a run that examined nothing cannot read like a run that
found nothing. **Read the verdict line, not just the exit code.** Each
NOT-APPLICABLE road prints a `verdict` line reading
`NOT-APPLICABLE -- EXAMINED NOTHING`, then `SKIP empty`. Any output line containing
`EXAMINED NOTHING` means the check verified nothing, and that exit 0 is not a pass.

**On FAIL, recover from git — do not re-author.** `git show "${base_sha}:<snapshot path>"`
holds the text verbatim; append the named lines to
`pipeline-snapshot-history.md`. The history file is append-only, so adding to it
cannot break a later read.

**Minimum mechanism (Rule 26(c)).** Failure caught: a gate passing after the
sprint's own decision record was deleted rather than archived — measured at 2,141
of 2,524 removed lines destroyed across one sprint, including its HARD_BLOCK
resolutions and operator override citations. False-positive cost: a rewrite that
rewords more than 40 substantive lines between two gates, which the reference
corpus shows happening in 3 of 9 gate intervals, all three of them genuine
destruction. Removal condition: retire when snapshot trimming is performed by a
script that writes both files in one operation, making the lead unable to delete
without moving.

### 36. The post-merge trunk audit re-runs at the gate (carry-over planning gates).
<!-- CHECK_LOADED: 36 -->

**Check.** Run `scripts/ai-dlc/go/ai-dlc check trunk-audit --sprint <sprint_id>`. It reads
`pipeline_variant` from the snapshot and, on `carry-over`, re-runs
`scripts/ai-dlc/go/ai-dlc check trunk-commits` — the invocation
`carry-over-evaluation.md` step 1b makes — and maps its exit:

- Exit 0, verdict `PASS` — the audit re-ran and found nothing.
- Exit 0, verdict `WORKLIST` with `SKIP empty` — the project declares no PR classes and nothing was
  audited. Record it as a backlog item in the gate log; it is not a clean trunk
  and not a gate failure.
- Exit 0, verdict `NOT-APPLICABLE -- EXAMINED NOTHING` with `SKIP empty` — the variant is not
  carry-over. Record the line.
- Exit 0, verdict `NOT-JUDGED` with `SKIP not-judged` — the program's own lines could not be
  re-run on a commit. Record the line; it is not a clean trunk.
- Exit 1 — findings or a malformed taxonomy. The gate FAILS; file the step-1b
  HARD_BLOCK naming each `FAIL` sha.
- Exit 2 — the audit could not run (no genesis, no contract), or no snapshot
  variant. The gate FAILS: a setup error is not a clean result.

When `AI_DLC_SUITE_ADMISSION_PROBE` is declared, run this check in the
background: each validator line of the project's own waits its turn in the
box's suite queue. A line the queue did not admit is exit 2 with the outcome
`not-admitted`. The gate FAILS, and the verdict says that admission was
refused, which is no finding about a commit: run the gate again, after fixing
the named cause when it is a probe error, an unusable lock or a bad pacing
variable.

**The exit from a finding is the operator's.** The audit stops at the first
finding and the watermark holds before it, so a fix-forward commit cannot clear
it: every re-run walks the same range and stops on the same sha. When an entry
in `docs/escalations/pending.md` or `pending-archive.md` names the first `FAIL`
sha (a hex prefix of 7 or more characters) and is `**Status:** RESOLVED` or
`OVERRIDDEN` with an `**Operator authorization:**` citation, as `escalations.md`
defines one, or with a timed decision that releases `AUDIT-PAST <that full sha>`, the script re-audits from that sha forward and maps that run. The
citation's shape is decided by `scripts/ai-dlc/go/ai-dlc check escalation-resolution`, and Check 2a
verifies it against the transcript. Without that entry the gate keeps FAILING
after a fix-forward. That is the guard holding, not a wedge to work around. Never
hand-edit `.audit-watermark`: the escalation is the tracked trace of the exit.

**Genesis.** The audit starts at `_bmad-output/.audit-watermark` when it exists.
A fresh clone carries none, because the file is gitignored, so the script falls
back to the required `sha` of the prior sprint's `audit-anchors.md` entry (the
entry step 1a reads), resolved by `scripts/ai-dlc/go/ai-dlc check prior-anchor`.
It does not read `audit_window:`. The schema marks that field optional and
documentary, and step 5b never writes it. With neither source the run exits 2,
and the remedy is to fix the anchor entry. On a shallow clone the exit-2 message
names the shallow history instead, and the remedy is `git fetch --unshallow`.

**The verdict comes from the re-run, never from a record of an earlier run.**
Step 1b's result had no reader, and a record of it is not where one can look:
measured on the reference consumer, 7 of 13 carry-over evaluations since its
sprint 303 carry the audit's summary line, and two sprints that ran the audit at
exit 0 carry none — so a check reading the artifact fails sprints that did nothing
wrong. `_bmad-output/.audit-watermark` is not a record either: it is gitignored,
unwritten on WORKLIST, and absent from a fresh clone.

**The audit advances the watermark**, so a later planning gate of the same sprint
audits only what reached the trunk since. Cost: one audit run over the window
since the watermark. When step 1b ran, that window is empty and the run checks
nothing out, though it still prints its control line.

**Minimum mechanism (Rule 26(c)).** Failure caught: a carry-over planning gate
passing with the trunk audit's result recorded nowhere — or never run — so a merge
that bypassed every hook reaches planning unaudited. False-positive cost: one
audit run per carry-over planning gate. Removal condition: retire when step 1b's
result is written by the audit itself to a tracked record a script check reads.

### 37. No owed derivation is open (all planning gates).
<!-- CHECK_LOADED: 37 -->

Run `scripts/ai-dlc/go/ai-dlc derivation owed` from the project root. **Any exit other than 0
(1, 2, 126, 127 or anything else) DENIES the gate**: print every line it emitted and do not pass
it. Exit 0 passes. An absent record is exit 0 only when the LIVING sweep also finds nothing open:
the record no longer decides the exit by itself, because the sweep runs whether or not a record
exists. An absent record, or one with no OWED row, prints an `UNMEASURED:` line: the line itself passes, and it means no reconcile has recorded what it owes, so the silence of a clean record is not being claimed. Print the line with the rest.

The deny text states, in this order:
1. Exit 1 prints one `OPEN` line per open row. **The remedy branches on the 6th column.**
   - **Any 6th column other than `living-sweep`** (a reconcile log name) is a derivation an earlier
     pull left broken, in the CURRENT sprint's `s<N>/` or in a living document (`prd.md`). **Remedy:
     append `REPOINTED<TAB><old file:line><TAB><new file:line><TAB>$ <new command>` to
     `_bmad-output/ai-dlc-update/owed-derivations.tsv`.** The reader re-derives the new derivation on
     every read, so the append closes the row only if that derivation reproduces; a REPOINTED row that
     is stale, unrunnable or aimed at a line that is not a derived-fence command stays OPEN.

     Re-recording the fence in place, with the sentence it supports, also closes the row: re-run its
     command and write the output it prints now.

     A `SHIFTED` row in that file is not an open row and prints nothing here. The validator reads it to
     accept a `grep -n` or `sed -n` line-range fence of which only the line numbers moved.

   - **A 6th column of `living-sweep`** is a fence in a LIVING document under `_bmad-output/` that
     reads an ai-dlc core file and no longer reproduces. No record row exists for it and no reconcile
     log names it, so its 5th column is `-`. Its reason is `LIVING-STALE`, `LIVING-ALLOWLIST`,
     `LIVING-READS-STDIN` or `LIVING-UNRUN`: `LIVING-` plus the validator's FAIL kind, or UNRUN.
     A GRAMMAR fail names a fence opener, which has no command and so no operand: it produces no row
     and never blocks. **Remedy: re-run the row's command and rewrite the fence and the sentence it
     supports IN PLACE.** No record write closes it, and a `REPOINTED` append does nothing for it.
     When that living file is notarized by a met series in the same sprint, so it cannot be edited
     mid-pass, follow `_gate-procedures.md` "Divergence resolution dispatch".
     **One exception: `_bmad-output/ai-dlc-update/push-candidate-ledger.md`.** Its rows are
     immutable, so its remedy is to file a SUPERSEDING row, the ledger's own append idiom, never to
     rewrite the stale row. What closes the row is a later derived fence in the same ledger carrying
     the SAME command, whose recorded output reproduces; a later row with a different command, or one
     that is itself stale, closes nothing.
     A LIVING fence whose operands are consumer code only is never shown: operator ruling (A),
     "Block on ai-dlc files only".
2. Exit 2 means the record is unreadable or malformed, or the current sprint could not be resolved: the
   rows are REFUSED and unassessed, never closed. Repair the record or the sprint envelope and re-run.
   Exit 2 also means the LIVING sweep could not decide, because the validator gave no verdict for a
   file: re-run once the fault is gone.
   Exit 2 also means one recorded command did not return within 30 minutes, the limit for one command: in
   any file in which an owed row is judged, and in a LIVING document in which no owed row is judged when it or a
   command after it in that file reads an ai-dlc core file. The `REFUSED:` line names the command's file and line, or, when git did not answer, the directory it was asked in, and then the remedy is the one it prints. The `OPEN` lines printed with it stand; every row after
   it is unassessed. **Remedy: in that file, put a command that returns within the limit in the derived
   block and in every other copy of the command that the `REFUSED:` line names, and record the output, or
   remove them, and re-run.** Once every copy is changed or gone, an owed row judged by one of them reads `MOVED`, and a `REPOINTED` row that names the new block closes it. In `push-candidate-ledger.md`
   no row appended to that file clears it, no block is removed, and none is edited without the operator's word: do what the `REFUSED:` line says.

   In a LIVING document none of whose commands reads an ai-dlc core file, a `REPOINTED` row for each owed row judged in it,
   naming a block in another file, clears the limit's refusal too. The `REFUSED:` line says so where it holds.
   This goes for `push-candidate-ledger.md` too: the row is appended to `owed-derivations.tsv`, never to the ledger.
   Where what one of its commands reads cannot be told, the line names no second way and the row may not clear it: follow the
   remedy above.

3. An `UNASSESSED` row has a file the validator exited 2 on. **An UNRUN derivation anywhere in the same
   file makes every owed row in it UNASSESSED; run or remove that derivation.**
4. **Owed work recorded in a sprint that has since finished turns INFO and STOPS BLOCKING.** An
   `INFO past-sprint` row is unrepaired debt that is no longer enforced. It is not closed. Show those
   lines in the gate output; they never deny. An `INFO history` row (a row in an archive or an
   ai-dlc rotation output) is treated the same way.
   This check runs at the PLANNING gate only. A row recorded after the planning gate is shown and carried but never refused — that is deliberate, so a sprint can always close; it is NOT closed.
5. A row in the live `_bmad-output/gate-adjudication/` is cleared by rotating it
   (`scripts/ai-dlc/go/ai-dlc gate rotate-adjudication --sprint s<N> --apply`) or re-pointing it.

**Minimum mechanism (Rule 26(c)).** Failure caught: a derivation left broken at a pull being forgotten
by the next session, because the only record of it was the model's recollection; and, by the LIVING
sweep, a fence in a LIVING document that reads an ai-dlc core file and broke before any owed row
existed, which no record can carry because the writer appends NEWLY-FAILING rows only. False-positive
cost: one validator run per file holding an owed row, plus one validator run over the fenced LIVING
files per planning gate. Removal condition: retire the owed-row half when the update's own gate
refuses a pull that leaves a NEWLY-FAILING derivation unrepaired, and the LIVING sweep when that gate
also refuses a pull that leaves any LIVING fence reading an ai-dlc core file failing.

## Gate Failure
<!-- CHECK_LOADED: failure -->

If any check fails:
1. Dispatch the pass's repair per `_gate-procedures.md`
   **Adversarial repair dispatch** — the gate is that procedure's second caller,
   and that procedure owns the remediator count and any file or section sharding (Rule 28,
   "Split dispatch" serial exception 2 between passes). It takes every FAILED check of this pass, less the edits this step names as the LEAD's, and writes its repair record to
   `_bmad-output/planning-artifacts/s<N>/gate-<type>-repair-p<M>.md`. The lead
   dispatches, joins, and adjudicates; it does not edit the artifact.
   **The snapshot files are the lead's to repair.** A FAIL whose subject is
   `pipeline-snapshot.md` or `pipeline-snapshot-history.md` is repaired by the
   LEAD, not by a remediator — recover the destroyed content from git, never
   re-author it, per Check 35's own remedy. Those two files are the first two
   entries of the gate-remediation guard's permitted set, so the lead's
   write is already permitted there. Rule 28(c) routes a repair to the remediator
   because the lead would otherwise rebuild a planning ARTIFACT from a compacted
   summary; a state record the lead already owns and the guard already permits is
   not that case. Every edit this step does not name as the LEAD's goes to that procedure's remediator dispatch.

   **The escalation record is the lead's to repair.** An edit to
   `docs/escalations/pending.md` or `docs/escalations/pending-archive.md` that a
   FAIL calls for is made by the LEAD, never by a remediator, whichever check
   FAILed. The gate-remediation guard denies a remediator `pending.md`. Apply the
   cure named by the check's `REMEDY` line, the verdict's evidence or the check's
   text in this file; deleting an entry is never the cure. This step authorizes no
   status: `RESOLVED`, `OVERRIDDEN` and `SUPPRESSED` each need the operator's
   quoted words or a released timed decision (`escalations.md`), and an open
   `HARD_BLOCK` or an expired suppression waits for one. The push-candidate row a
   `Core ambiguity:` line must cite is the lead's edit too. Where the cure also
   needs any other file, that edit goes to the remediator dispatch above, and the
   check is re-run after both edits. When the pass owes no edit but the LEAD's,
   dispatch no remediator. When a verdict recorded the FAIL and no
   remediator was dispatched for that pass, the lead writes
   `_bmad-output/planning-artifacts/s<N>/gate-<type>-resolution-p<M>.md`, where
   `<M>` is the pass that recorded the FAIL, with `disposition:`, `edit:` and
   `derivation:` each opening its own line. A script FAIL found before the nonce
   has no verdict and owes no such record.

2. Re-run the failed check. What that costs depends on where the FAIL came from.
   A script-arm FAIL found before the dispatch minted no nonce: after the repair,
   re-run `scripts/ai-dlc/go/ai-dlc gate arms` (at implementation gate 3, `scripts/ai-dlc/go/ai-dlc gate transition <story> 3 <flags>`) whole, and
   no adjudicator is involved until it passes. A FAIL inside the adjudicator's verdict is a whole
   new dispatch: the lead re-runs the same command, which mints a fresh `gate_nonce`, and the adjudicator
   re-derives every escalated check at that nonce, less those `scripts/ai-dlc/go/ai-dlc check adjudication carry-plan`
   names `CARRY` at a non-implementation gate. The failed pass's
   `gate_series_id` rides into that dispatch's brief under the same-series rule
   at gate entry.
   `scripts/ai-dlc/go/ai-dlc check adjudication verdict` refuses any verdict whose
   covered set differs from the escalated set (the schema's `coverage_exact`
   rule), so there is no other partial re-adjudication to reach for.
3. If the check now passes, continue with remaining checks.
4. If still failing after remediation, escalate as HARD_BLOCK per Rule 12. Run
   this after every recorded pass, where `<N>` is the leading integer of the
   `sprint_id` line of `_bmad-output/pipeline-snapshot.md` (the same `<N>` the
   series id carries):

       scripts/ai-dlc/go/ai-dlc check adjudication series --sprint <N> _bmad-output/gate-adjudication/

   exit 0 required. It errors when one `check_id` holds FAIL across three
   consecutive passes of one `gate_series_id`, and that non-zero exit is what
   makes the escalation fire. `--sprint <N>` counts only the current sprint's
   series: each verdict file of another sprint's series, and each legacy verdict that predates every
   series, is named on a `not counted:` line of its own, never
   silently dropped. **Read the line, not just the exit code.** A run with no
   in-scope series exits 0 and prints
   `EXAMINED NOTHING: <n> files hold no series of sprint <N>`, then `SKIP empty`. Any
   output line containing `EXAMINED NOTHING` means the rung verified nothing,
   and that exit 0 is not a pass; a sprint number other than the snapshot's
   reads exactly that way.
5. Do NOT skip a failing check. Do NOT proceed with a known failure.
   "We'll fix it later" is not an acceptable remediation for gate checks.

## Gate Reset

A gate that has already recorded passes is RESET by minting a new
`gate_series_id`. The pass count restarts at zero, and the stall rung in step 4
above counts passes of the new series only.

A reset is performed BEFORE gate entry, before pass 1's `gate_nonce` is minted, so the reset time
is never later than that nonce.

1. Mint the new id as `<gate_type>-s<N>-<reset TS>`, with `<N>` the snapshot's
   `sprint_id` and `<reset TS>` the reset time; a gate dispatched for one story keeps
   its slug, as `<gate_type>-<slug>-s<N>-<reset TS>`. Write the reset as an escalation
   entry naming the retired `gate_series_id` (or `legacy` when the retired series
   has none), the new one, and the reason for the reset.
2. Retain every verdict file of the retired series on disk under its own
   `gate_series_id`. A reset deletes nothing and overwrites nothing.
3. Run the gate from pass 1 under the new `gate_series_id`, which is stamped on the next dispatch's brief.

## Not self-authorizable

The lead may not authorize itself to:

1. **Skip, defer, or self-adjudicate a gate check or a validator run.** Every
   check the `GATE_MANIFEST` loads for the gate type runs on every pass, and so
   does every validator whose exit code that check's body makes decisive.
2. **Override a dispatched teammate's refusal.** A teammate that declines an
   action and records why has made that call. The lead escalates it or dispatches
   a different seat; it does not perform the refused action itself, and it does
   not re-dispatch the same action to a seat that will not refuse it.

**`DECIDED_AUTONOMOUSLY` does NOT clear either**, and that exclusion is the
point: it is the lead authorizing its own deviation. Both lift on an operator
authorization that Check 2a verifies, the verbatim citation or a released timed
decision, and on nothing else.
