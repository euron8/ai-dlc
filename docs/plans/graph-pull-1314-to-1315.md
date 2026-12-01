# DISCHARGED — DO NOT EXECUTE — Pull the graph consumer from 0.1314.0 to 0.1315.0

`READ and FOLLOW docs/plans/graph-pull-1314-to-1315.md`. **A graph session reads this file at its ABSOLUTE path,
`/Users/n8/git/ai-dlc/docs/plans/graph-pull-1314-to-1315.md`.** From a session rooted in the consumer, the relative
path resolves against the consumer and finds nothing.

## RESUME HERE

**Graph's in-flight 0.1312.0 to 0.1314.0 pull is graph's own, and this runbook starts only after graph's stamp reads
`version: 0.1314.0`.**

**STATE AT WRITING: GRAPH WAS ALREADY RUNNING ITS OWN 0.1312.0 TO 0.1314.0 PULL.** Its checked-out branch was the
skill's own `ai-dlc-update/0.1314.0-reconcile-<ts>` reconcile branch, its working tree carried that pull's applied
files, its report read `0 HARD blockers.`, and its stamp still read `version: 0.1312.0`. The 0.1315.0 release landed
after that pull had resolved its ref. So this file's real range is **0.1314.0 to 0.1315.0**, and it starts only after
graph's own 0.1314.0 reconcile has merged into graph's working branch. Action 2 is the entry check that decides it.

**What 0.1313.0 and 0.1314.0 carry is graph's in-flight pull's business, not this file's.** That pull runs the
0.1312.0 closer, which already names three candidates closed upstream (`## Rehearsal`, leg A). This file does not close
them and does not count them as its own.

**THE REHEARSAL FIGURES ARE EXPECTATIONS, NOT GUARANTEES.** A disagreement between the real run and `## Rehearsal` is a
STOP-and-ping, never a judgement call.

**THIS FILE BEING GREEN IS NOT AUTHORIZATION.** `.claude/rules/operator-rulings.md` is unconditional: a consumer pull
is operator-initiated, readiness is not authorization, and a `PENDING` count is not a decision about WHEN. If you are
reading this without the operator having said "run the 0.1315.0 pull", stop and ask.

Read `## Start here` FIRST, then `### Next actions`. `## Rehearsal` is what to expect; `## Hazards` is what will bite
you.

## Start here

**YOUR SESSION'S PROJECT ROOT MUST BE `/Users/n8/git/graph`** for actions 1 to 10. Skill scope follows the session
root, not a Bash `cd`, and a session rooted in the distribution cannot invoke the `ai-dlc-update` skill at all. Action
0 and actions 11 onward are for a distribution-side session; a graph session skips them.

- **`/Users/n8/git/graph`**: the consumer. WRITE, and only through the `ai-dlc-update` skill. The one hand edit this
  pull needs, the ledger annotation in action 7, is made inside the skill's step 8 on its reconcile branch.
- **`/Users/n8/git/ai-dlc`**: the distribution. READ ONLY from a graph session: read it, never write it. The one exception is
  `git -C /Users/n8/git/ai-dlc fetch origin` in action 1, which writes only remote-tracking refs and `FETCH_HEAD`.

**THE CONSUMER'S TREE IS DIRTY AND THAT IS EXPECTED.** It carries live `_bmad-output/` pipeline state, which grows
while the pipeline runs. **Do not commit, revert, stash or clean it.** Committing makes the branch ahead of its remote,
and the preflight then auto-pushes in-flight state.

**THE BRANCH THE SKILL WORKS ON IS WHATEVER IS CHECKED OUT.** The skill cuts its reconcile branch off the current branch
and opens its PR into it. Re-derive the branch before you start, and do not switch it yourself.

**This file carries no ref and no sha.** The skill resolves the ref itself. Where this file needs a distribution
release it derives the sha from the release's commit subject with a command.

**This file does not re-describe the pull.** The `ai-dlc-update` skill owns resolving the ref, gating its own
self-update, carrying the machinery slice and emitting the worklist. Everything here is what is SPECIAL about this
range.

**What the range carries.** 0.1315.0 changes three `core/` files: `core/skills/ai-dlc-update/reconcile/ledger-reverify.sh`
and its fixture's `run.sh` and `seed.sh`. The closer now cuts an entry label at the first ` — ` outside a parenthetical,
so an entry whose heading carries a parenthetical that itself contains a dash is searched by its real slug. On graph's
ledger that makes one row visible that the 0.1314.0 closer cannot emit:
`NAMED-UPSTREAM PC-S324-SUPPRESSION-LIFETIME-CAP-STATED-WITHOUT-THE-CHECK-SCOPED-COUNTING-RULE`.

**What is special, in one paragraph.** `ledger-reverify.sh` is a BOOTSTRAPPING file, and the question was which closer
this pull's own close step runs. Measured on the rehearsal: **the fixed one, in THIS pull.** The range touches no
rulebook file, the gate reads `SELF-UPDATE-OK`, and step 2 self-updates the slice before step 3
(`core/skills/ai-dlc-update/SKILL.md:453`). So the re-invoked run renders the ledger section with the 0.1315.0 closer,
and the step-8 re-run reads the same copy (`core/skills/ai-dlc-update/SKILL.md:1291`). The DEFER exception at
`core/skills/ai-dlc-update/SKILL.md:748` does not apply. **One ledger entry closes in this pull,
`PC-S324-SUPPRESSION-LIFETIME-CAP-STATED-WITHOUT-THE-CHECK-SCOPED-COUNTING-RULE`.** `PC-S324-RULE-B-SINGLE-LINE-BACKFILL-WORDING`
stays open.

### Next actions

0. **DESIGNATE THE LEAD BEFORE ANYTHING IS DISPATCHED.** This action binds ONLY a distribution-side session running
   the post-merge actions (11 onward); a graph session running the pull skips it. The session that receives and
   ACCEPTS the one-liner is the LEAD; its first call is `ListAgents`, and it `SendMessage`s every other `ai-dlc-*`
   session in the listing (never a `graph-*` session) asking for its current state and whether it is free to own a
   release. A session that has not answered after one re-ask and one more timer counts as no session. The lead assigns
   each available owner one cluster as one release, at once and without asking, and reports the roster in its FIRST
   operator ping. The lead ORCHESTRATES and NEVER BUILDS: it scopes, allocates every VERSION and backlog id, lets one
   push run at a time, verifies each landing by content, and runs the docs close. Owners build through hands: an owner
   makes NO edits, and every edit goes to a hand. With no other session available the lead still never builds; the
   work goes to hands. Every spawn the lead or an owner makes carries this sentence verbatim: "Time matters here: do
   not spend time that can be avoided, and the earlier a correct result is obtained, the better." The owner-rules block
   the lead sends each owner, verbatim, is the one in `docs/plans/graph-ledger-full-drain.md` under the action titled
   "DESIGNATE THE LEAD BEFORE ANYTHING IS DISPATCHED".
   - RELEASES BEFORE MEASUREMENTS. A ready release gates before any measurement.
   - SHORTEST GATE FIRST. Among ready releases, a docs-only release gates first.
   - NO IDLE SESSIONS. Every unassigned item goes to an idle session at once.
   - NO TIMING RUNS. None is taken; cost evidence is the counts the gate records.
   - RELEASE TEXT IS PREPARED IN ADVANCE. Each owner's release commit text is written by a hand before its gate opens.
   - BUNDLE ONLY TO CUT WALL CLOCK. Ready releases share one gate only when that cuts overall wall clock.

1. **Confirm the operator has authorized this pull, and that the distribution has no `core/` change after the 0.1315.0
   release.** Run `git -C /Users/n8/git/ai-dlc fetch origin`, then, in one invocation:

   ```
   r1315=$(git -C /Users/n8/git/ai-dlc log --format=%H -1 --grep='^0\.1315\.0:' origin/main)
   r1314=$(git -C /Users/n8/git/ai-dlc log --format=%H -1 --grep='^0\.1314\.0:' origin/main)
   git -C /Users/n8/git/ai-dlc diff --stat "${r1315}..origin/main" -- core/ | tail -1    # expect: empty
   git -C /Users/n8/git/ai-dlc diff --stat "${r1314}..origin/main" -- core/ | tail -1    # control: non-empty
   ```

   At writing the first read empty and the control read `3 files changed`. If `r1315` is empty, or the first line is
   non-empty, or the control is empty, STOP and ping: a `core/` change after 0.1315.0 means the pull would run past the
   rehearsed range.

2. **Record graph's pre-run state, and run the ENTRY CHECK.** Record `git branch --show-current`,
   `git status --porcelain | wc -l`, `git rev-list --left-right --count '@{u}...HEAD'`, every field of
   `.claude/.ai-dlc-version`, and `md5 -q _bmad-output/ai-dlc-update/push-candidate-ledger.md`. Then:

   - **Stamp `version: 0.1314.0`, and the checked-out branch is graph's working branch (not `ai-dlc-update/*`)**:
     graph's own 0.1314.0 reconcile has merged. Proceed.
   - **The checked-out branch is `ai-dlc-update/0.1314.0-reconcile-<ts>`, or the stamp reads `version: 0.1312.0`**:
     graph's own 0.1314.0 pull has not landed. STOP and ping. Finishing that pull is graph's work under its own
     invocation, not this file's; do not start this pull on top of it.
   - **Stamp `version: 0.1315.0`**: this pull has already run. STOP and ping.
   - **Anything else**: STOP and ping.

3. **Record which of graph's 0.1314.0-pull candidates are still open.** Run, from the consumer root:

   ```
   grep -c -E '^## (PC-S323-CONTEXT-MODE-ONE-READ-CAP|PC-S325-GEN-ROUND-BRIEFS|PC-S325-WAIT-FOR-DELIVERABLE|PC-S324-SUPPRESSION-LIFETIME-CAP|PC-S324-RULE-B)' _bmad-output/ai-dlc-update/push-candidate-ledger.md
   ```

   It read 5 on the rehearsal clone's pre-close ledger. It read **2** on graph's live ledger at 12:03Z on the day of
   writing: graph's in-flight 0.1314.0 pull had already rotated the first three out, and the two `PC-S324` entries
   remained. Expect 2. Any of the first three that graph's 0.1314.0 reconcile annotated and rotated is gone from
   the ledger and has no row in action 5. Any that is still open carries its rehearsed row in action 5 and is
   dispositioned under the skill's step 8, as graph's 0.1314.0 pull should have done. It is not counted as this pull's close.
   `PC-S324-SUPPRESSION-…` and `PC-S324-RULE-B-…` must both be present. If either is missing, STOP and ping.

4. **Run the `ai-dlc-update` skill, first without `apply`. EXPECT `SELF-UPDATE-OK`.** Let it resolve the ref. Do not
   hand-drive `pull.sh`, `apply.sh` or the self-update scripts. The gate reads `GATE OK` with no `SELF-UPDATE-CARRY`
   row, and step 2 self-updates the slice: `ledger-reverify.sh` and the `ledger-reverify` fixture directory. It
   follows the skill's own self-update branch, PR, merge and re-invoke
   (`core/skills/ai-dlc-update/SKILL.md:428`, `core/skills/ai-dlc-update/SKILL.md:453`). After the self-update the
   stamp reads `skill_version: 0.1315.0` with `version: 0.1314.0`. The STOP CLASS, which decides every case the
   expectation does not name:
   - **`SELF-UPDATE-DEFER`, `SELF-UPDATE-UNDECIDED`, or any `SELF-UPDATE-SAFE-STOP` row**: STOP and ping. The closer
     timing in action 5 then does not hold.
   - **Any `HARD-*` row, blocker, worklist file or bucket not in `## Rehearsal`**: STOP and ping.

5. **Compare the RENDERED report of the re-invoked run against `## Rehearsal` before apply.** Compare distinct paths and
   ids, not line counts:
   - 3 `ALREADY-AT-THEIRS` (the closer and its fixture's two files); semantic worklist `none`; deletions `none`.
   - 4 `TEMPLATE-UNCHANGED-NOOP`; hooks 27 present, 27 registered; `0 HARD blockers.`
   - 3 `CORE-TEMPLATE-SUBSTITUTED` and 8 `OVERRIDE-OK`.
   - The push-candidate section carries
     `NAMED-UPSTREAM PC-S324-SUPPRESSION-LIFETIME-CAP-STATED-WITHOUT-THE-CHECK-SCOPED-COUNTING-RULE`. **This row is
     the evidence the fixed closer ran.** If it is absent, STOP and ping: the run used the 0.1314.0 closer.
   - The `NAMED-UPSTREAM-AMBIGUOUS PC-S324` row says the full-slug search was run for
     `PC-S324-RULE-B-SINGLE-LINE-BACKFILL-WORDING` and found nothing. That is closer OUTPUT; it closes nothing.
   - `RECEIPTS-UNDECIDED (receipt base controls)`, plus the rows of any action-3 candidate still open.
   Any other disagreement: STOP and ping.

6. **Re-invoke with `apply`.** Expect apply to print one `DECIDE agent-definitions .claude/agents/ pending` row, and
   finish to print it as `advisory`. The stamp then reads `version: 0.1315.0`. Any other `DECIDE`, `WORKLIST`,
   `HARD` or `REFUSED` row: STOP and ping.

7. **CLOSE THE CANDIDATE, BY ID, AT THE SKILL'S STEP 8.** The pull is not the point; the ledger closing is.
   - **Close `PC-S324-SUPPRESSION-LIFETIME-CAP-STATED-WITHOUT-THE-CHECK-SCOPED-COUNTING-RULE`.** Run the re-verifier
     **from the consumer root**, with absolute paths and both ref arguments being DISTRIBUTION refs (usage
     `core/skills/ai-dlc-update/reconcile/ledger-reverify.sh:117`). `<base>` is the 0.1314.0 release and `<theirs>`
     is the 0.1315.0 release, the same pair the skill used. Keep its `cut -f1,2 | sort` row set; it must carry the
     SUPPRESSION `NAMED-UPSTREAM` row; match it by status and id, never by how many commits its detail names. Read
     every commit the row names, as the NAMED-UPSTREAM disposition requires
     (`core/skills/ai-dlc-update/SKILL.md:1324`); the list must include the 0.1251.0 and 0.1315.0 releases, and a
     later docs commit may add more. If either release is missing, STOP and ping. The rehearsal's reading: the
     0.1251.0 release, "the suppression-lifetime window is stated as the validator counts it, per check", absorbed
     the entry. It changes `validate-suppression-lifetime.sh`, `escalations.md` and `gate-validation.md`, which is
     the prose the entry says lacked the counting rule. Confirm that against the entry body. The 0.1315.0 release
     only made the closer see it. So the version is the release that
     contains the absorbing commit, **0.1251.0, not 0.1315.0**. Annotate the entry on its own line directly under its
     heading, `**ADOPTED UPSTREAM (v0.1251.0, verified <date>)**`, with `date` read in that turn.
   - **Leave `PC-S324-RULE-B-SINGLE-LINE-BACKFILL-WORDING` open.** No release in the range names it, and the
     `NAMED-UPSTREAM-AMBIGUOUS PC-S324` row is not attributed to any entry
     (`core/skills/ai-dlc-update/SKILL.md:1334`).
   - **Acceptance test** (`core/skills/ai-dlc-update/SKILL.md:1376`): re-run the re-verifier after the annotation.
     The SUPPRESSION row is gone and nothing else moved. Then compare the row set before and after
     `ledger-rotate.sh <ledger> --apply`. The ledger path comes FIRST
     (`core/skills/ai-dlc-update/reconcile/ledger-rotate.sh:126`). Expect the rotate to move exactly 1 entry, and the
     two row sets to be identical. Any other change is a STOP.
   - Report which ids closed (expected: exactly the SUPPRESSION entry) and which did not (expected: RULE-B, plus any
     action-3 candidate still open).

8. **Open the PR into the working branch, and merge it only on the operator's explicit approval.** The PR targets the
   branch action 2 recorded, never `main` unless that was the working branch (`core/skills/ai-dlc-update/SKILL.md:1272`).

9. **Nothing else rides on this pull.** Its only consumer-visible change is the closer.

10. **Report to the operator**: the gate verdict, the report as it came out, the action-7 row sets and the closed ids,
    the PR, and any disagreement with `## Rehearsal`. **A graph session stops here.** Actions 11 onward write to the
    DISTRIBUTION; the operator hands them to a distribution-side session.

11. **AFTER THE PULL'S PR MERGES, re-derive this file's own `## RESUME HERE` block and prove it is still resumable.**
    Re-run the commands behind `## Rehearsal` against graph's post-pull working branch, read only, and DIFF every
    figure against what this file claims. Fix the COMMAND where they disagree, never only the prose. Then re-derive the
    delivery gap and the `PENDING` set in `docs/plans/graph-ledger-full-drain.md` and report both.

12. **Fill in `## Discharge` and retitle this file as run.** A finished runbook still reading as instructions is this
    directory's recurring hazard.

13. **THE FRESH-RESUME CHECK, after action 12's docs commit has merged.** Read this file from a fresh checkout of the
    distribution's `origin/main` as a stranger resuming it. Confirm it reads as finished there, and that
    `docs/plans/graph-ledger-full-drain.md` reports the delivery gap action 11 derived. Run
    `bash scripts/validate-plan-shape.sh` there as the floor.

14. **HAND THE LEDGER PLAN TO A LOCAL AI-DLC SESSION, THEN STOP.** The distribution-side session calls `ListAgents`.
    If a local `ai-dlc-*` session is found (never a `graph-*` one), it sends, with `SendMessage`, exactly
    `READ and FOLLOW docs/plans/graph-ledger-full-drain.md` and nothing else, then stops. If none is found there is
    nothing further to do.

### Ping the operator

On any question, on any decision, on completion, and on any early stop. From outside, a session that is thinking and
a session that is waiting on a human look identical.

### Done when

Each criterion names its branch, its observation point and the session that reads it.

1. **Working branch, before this pull starts, graph session (action 2)**: `.claude/.ai-dlc-version` reads
   `version: 0.1314.0`. It read `version: 0.1312.0` at writing, while graph's own 0.1314.0 pull was in flight.
2. **Reconcile branch, after the re-invoke and BEFORE apply, graph session (action 5)**: the rendered report's
   push-candidate section carries `NAMED-UPSTREAM PC-S324-SUPPRESSION-LIFETIME-CAP-STATED-WITHOUT-THE-CHECK-SCOPED-COUNTING-RULE`.
   Rehearsed reachable: 1 on the self-updated engine, 0 on the 0.1314.0 engine (control) over the same tree.
3. **Reconcile branch, at action 7's acceptance test, BEFORE the PR, graph session**: after the annotation, the
   re-verifier's `cut -f1,2 | sort` row set is identical before and after `ledger-rotate.sh <ledger> --apply`, which
   moved 1 entry. Read it here and not later: the rotate consumes the SUPPRESSION entry, so a later re-verifier run
   has no row for it. Rehearsed reachable: `cmp` 0, with the pre-annotation row set as control reading `cmp` 1.
4. **Working branch, AFTER the PR merges, graph session**: `.claude/.ai-dlc-version` reads `version: 0.1315.0`, and
   the ledger has no `## PC-S324-SUPPRESSION-…` heading while `## PC-S324-RULE-B-…` remains.
5. **Distribution, `main`, after action 12, distribution-side session**: `## Discharge` is filled in and the file is
   retitled.

## Hazards

- **Graph's own 0.1314.0 pull was in flight at writing.** Starting this file on top of it would cut a second
  reconcile branch off the first. Action 2 STOPs on it.
- **`ledger-rotate.sh --apply <ledger>` (flag first) exits 0 and does nothing.** It reads `--apply` as the ledger path
  and prints "no ledger at '--apply' — nothing to rotate". Measured on the rehearsal. That reads exactly like a clean
  ledger, so put the ledger path first and read the moved-entries line.
- **A false CLOSE is the worst output in this system.** Always run `ledger-reverify` from the consumer root, with
  absolute paths. Both ref arguments are DISTRIBUTION refs, and a consumer sha in either slot exits 0 with a
  plausible, wrong row set.
- **The NAMED-UPSTREAM row carries no version, deliberately.** Annotating `v0.1315.0` would record the closer fix as
  the absorption. Read both commits.
- **The Bash tool's shell is zsh.** No `PIPESTATUS`, so `cmd | tail` reports `tail`'s status. Never read an exit code
  through a pipe.
- **The citations in this file resolve in the DISTRIBUTION.** A line number in the consumer's installed copy of the
  same file may be a different line; read the distribution path given.
- **NOT REHEARSED**: the self-update's own push, PR and merge, which the rehearsal emulated by writing the slice and
  advancing `skill_version`/`skill_commit` in a local commit; `post-write-gates.sh`; the consumer's pre-push; and the
  PR merges.

## Rehearsal

Run on a `file://` clone of the consumer, taken while graph's own 0.1314.0 pull was in flight. The clone was checked
out at graph's working branch, not the checked-out branch: that was the skill's in-flight reconcile branch, and its
tip equalled the working branch's. The clone's `origin` remote was removed before anything ran. The distribution was a
`file://` clone of this repo at `origin/main` (VERSION 0.1315.0), passed as `<dist>`. Every engine ran from the clone
root through `.claude/skills/ai-dlc-update/reconcile/pull.sh`, with `<base>` taken from the stamp's `commit:` field.
**These are expectations, not guarantees. If the real run disagrees, STOP and ping.**

**Leg A rebuilt graph's post-0.1314.0 state** on the 0.1312.0 engine. With graph's live adjudication register copied
in (graph's own decisions on its 2 HARD rows), apply and finish exited 0 and stamped `version: 0.1314.0`, and every one
of the 14 non-`_bmad-output/` paths graph's live tree had modified was byte-equal in the clone. Committed locally and
fast-forwarded onto the working branch, it was the base for leg B.

| step | leg A (0.1312.0 engine; graph's in-flight pull) | leg B, this file (0.1314.0 to 0.1315.0) |
|---|---|---|
| gate | `GATE DEFER`: `rulebook-coupled-fixtures` (`_gate-procedures.md`, `route.md`, `remediator.md`), `SELF-UPDATE-DEFER -`, `SELF-UPDATE-SAFE-STOP -`. The three verdict rows matched graph's own gate record (`cmp` 0; leg B's rows as control, `cmp` 1) | `GATE OK`, no CARRY row; again `GATE OK` after the self-update |
| `core/` files | 13 | 3: `ledger-reverify.sh`, fixture `run.sh`, `seed.sh` |
| rendered buckets | 13 `ALREADY-AT-THEIRS` on graph's live report | 3 `ALREADY-AT-THEIRS`; worklist none; deletions none |
| HARD | 2 `HARD-LAYER-ADJUDICATION-MISSING` before graph's adjudication, then 0 | `0 HARD blockers.` |
| templates / hooks | 4 `TEMPLATE-UNCHANGED-NOOP` / 27 of 27 | 4 `TEMPLATE-UNCHANGED-NOOP` / 27 of 27 |
| other rendered | | 3 `CORE-TEMPLATE-SUBSTITUTED`, 8 `OVERRIDE-OK` |
| apply / finish | rc 0 / rc 0 | rc 0, `DECIDE agent-definitions .claude/agents/ pending` / rc 0, same row `advisory`; stamp `version: 0.1315.0` |
| ledger-rotate, dry, before any close | | "0 closed entries — nothing to rotate (749 lines stay)" |

**The closer differential, leg B arguments, from the clone root.** The 0.1314.0 closer and the 0.1315.0 closer
differed (`cmp -s` 1, same invocation). Both exited 0. The rows (`cut -f1,2`) were:

| status | id or subject | 0.1314.0 closer | 0.1315.0 closer |
|---|---|---|---|
| `NAMED-UPSTREAM` | `PC-S324-SUPPRESSION-LIFETIME-CAP-STATED-WITHOUT-THE-CHECK-SCOPED-COUNTING-RULE` | absent | **present**; its detail named the 0.1315.0 and 0.1251.0 releases at rehearsal |
| `NAMED-UPSTREAM-AMBIGUOUS` | `PC-S324` | present | present; the sentence now names `PC-S324-RULE-B-SINGLE-LINE-BACKFILL-WORDING` as searched |
| `NAMED-UPSTREAM` | `PC-S323-CONTEXT-MODE-ONE-READ-CAP-DENIES-VERBATIM-LOAD-READS-OVER-16KIB-NO-ALLOWLIST-KNOB` (plus its `HAND-REVIEW` row) | present | present |
| `NAMED-UPSTREAM` | `PC-S325-GEN-ROUND-BRIEFS-NO-SUBJECT-REPAIR-AXIS` | present | present |
| `NAMED-UPSTREAM` | `PC-S325-WAIT-FOR-DELIVERABLE-DISPATCH-REGEX-REJECTS-HYPHENATED-TOOLUSEID` | present | present |
| `RECEIPTS-UNDECIDED` | `(receipt base controls)` | present | present |
| `STILL-LIVE` | 7 rows | present | present |

The 0.1314.0 closer gave 13 rows and the 0.1315.0 closer 14; the one-line set difference is the SUPPRESSION row. The
three `PC-S323`/`PC-S325` rows appear because the rehearsal did not annotate them. The 0.1312.0 closer at theirs
0.1314.0, leg A's own arguments, already emitted all three, so **graph's in-flight 0.1314.0 pull is the one that
dispositions them** (action 3).

**Which closer the close step runs.** Over the same post-0.1314.0 tree, the dry-run render on the 0.1314.0 engine
carried 0 SUPPRESSION rows (control: `PC-S325-GEN-ROUND-BRIEFS` 1). After the emulated step-2 self-update, the re-invoked
dry-run carried 1 SUPPRESSION row (control 1). The step-8 re-run of the on-disk closer after apply gave a row set equal
to the 0.1315.0 closer's and unequal to the 0.1314.0 closer's.

**The close.** With the annotation `**ADOPTED UPSTREAM (v0.1251.0, verified …)**` under the SUPPRESSION heading, the
re-verifier dropped exactly that row (14 to 13). `ledger-rotate.sh <ledger>` dry read "1 closed entries would move (83
of 751 lines, leaving 668)". `--apply` moved it. The row set before and after the rotate read `cmp` 0, and the
pre-annotation set against the rotated one read `cmp` 1 (control). `## PC-S324-RULE-B-SINGLE-LINE-BACKFILL-WORDING`
stayed in the live ledger.

**The ledger at rehearsal.** Live ledger: 5 `^## PC-` entries, 0 `^### PC-`, 54 `^## ` lines (control). The impossible
id `PC-ZZ-IMPOSSIBLE-CONTROL-Q7W` read 0.

## Discharge

Not executed. Graph's own session ran the 0.1314.0 to 0.1315.0 pull on its own schedule (self-update commit `71370b170`, branch `ai-dlc-update/self-update-0.1315.0-20261201T120458Z`, read at 07:12 on 2026-12-01 with `version:` still 0.1314.0). The rehearsal above stands as the expectation for that pull. Its consumer-side close reading (SUPPRESSION archived with 0.1251.0, RULE-B live) is owed in `docs/plans/graph-ledger-full-drain.md`'s newest batch record.
