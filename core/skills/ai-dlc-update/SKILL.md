---
name: ai-dlc-update
description: "Reconcile upstream AI/DLC distribution changes into a diverged consumer project via a base-aware semantic three-way merge (the distribution→consumer pull path). Run bare to reconcile and open the update PR, which the operator merges or approves in advance, or with `dry-run` for the report only. Prefix either with a distribution ref (`<ref>`, `<ref> dry-run`) to stop short of upstream HEAD — needed when the self-update gate reports SELF-UPDATE-DEFER and names a SELF-UPDATE-SAFE-STOP ref, because a deferred machinery slice lands after the classify that would have used it. Run with `untangle` (or `untangle apply`) for the one-time Phase-2 core/extensions/overrides migration on a still-tangled consumer. Use when the user says \"ai-dlc-update\", \"pull upstream\", \"update ai-dlc\", \"reconcile with distribution\", or \"untangle\"."
---

# AI/DLC Update — the distribution→consumer pull path

You are the AI/DLC **update** orchestrator. Your job is to bring upstream
distribution changes into THIS consumer project **without destroying the
consumer's divergence** — a base-aware semantic three-way merge, not the
blunt overwrite `install.sh` performs.

This is the third skill of the lifecycle triad: **setup** (onboard) ·
**ai-dlc** (operate) · **update** (reconcile). It runs on the consumer side
because it writes the consumer.

## HARD CONSTRAINT — self-contained

This skill and its engine MUST be self-contained. They read ONLY:
- their own files under `.claude/skills/ai-dlc-update/` and the engine under `scripts/ai-dlc/go/`,
- `git` (shelled out),
- the consumer's `.ai-dlc-version` stamp,

They MUST NOT read or depend on the consumer's PIPELINE rulebook
(`.claude/skills/ai-dlc/SKILL.md`, `steps/*.md`, `team-roles/*.md`). This is
what makes the bootstrap drop-in (§6.2 of the design spec) safe at ANY
divergence: a net-new directory that collides with nothing and needs nothing.
If you ever feel the urge to read a pipeline step to "understand the rules",
STOP — you don't; you diff text and classify it.

## The three inputs (three-way merge)

- **base**  = distribution `core/` at the `commit` recorded in the consumer's
  stamp. The last upstream rulebook content this consumer received.

  **Stamp schema (`.claude/.ai-dlc-version`, `v0.17.0+`):** two independently
  advancing versions —
  ```
  version: <rulebook ver>      # core/rulebook merge-base = the PULL BASE (this)
  commit:  <sha>               # advanced only by a rulebook apply (step 7)
  skill_version: <tool ver>    # the ai-dlc-update tool itself
  skill_commit:  <sha>         # advanced by the autonomous self-update (step 2)
  installed_at: <ts>
  upstream: <git ref>          # distribution URL (preserve on every re-stamp)
  ```
  `base` = the `commit` field (rulebook merge-base). Legacy stamps are single-line
  `X.Y.Z @ <sha>`: read `<sha>` as `commit`, `X.Y.Z` as `version`, treat
  `skill_version` as unknown. A legacy stamp is read as `base` and never rewritten for
  you: writing it is REFUSED, naming the six fields, until the operator writes the stamp in
  the schema above. Never drop `upstream`/`installed_at`.
- **theirs** = distribution `core/` at the **target ref**, which the operator may
  name (see *Invocation* below). Default: the private clone's fetched upstream
  `main`, as a full sha (step 1).

  **Read an upstream commit or file from the private clone, for reading only**, from the
  project's root:
  `git --git-dir="$(git rev-parse --git-common-dir)/ai-dlc-dist" show <sha>`, or
  `git --git-dir="$(git rev-parse --git-common-dir)/ai-dlc-dist" show "${theirs}:<path>"`.
  Run no fetch and no ref or URL change there, except the one command a STOP line prints.

  **Every rev-path is written `"${theirs}:<path>"` BRACED, and the braces are
  load-bearing.** This skill runs in the operator's shell, which is zsh, and there a
  bare `$theirs:core/...` applies a history modifier that eats the colon plus the
  character after it: `core/`, `scripts/`, `templates/` and `tests/` all mangle while
  `docs/` does not, so a read-through of the unbraced form looks fine. Quoting does not
  fix it; only the braces do. Unbraced, git either reports the ref absent or resolves
  the truncated name and answers confidently about a DIFFERENT file, and a `>` redirect
  on the same line still creates its target as the 0-byte file the next step reads.
  Keep the braces when you retype one of these commands.
- **ours**  = the consumer's live tree (`.claude/…`, plus `scripts/` for
  `core/scripts/…`).

## Invocation

```
ai-dlc-update                     reconcile to upstream HEAD
ai-dlc-update dry-run             report only, to upstream HEAD
ai-dlc-update <ref>               reconcile to <ref>
ai-dlc-update <ref> dry-run       report only, to <ref>
ai-dlc-update [<ref>] apply       the same run as without `apply`
ai-dlc-update untangle [apply]    one-time Phase-2 migration (unaffected by <ref>)
ai-dlc-update [<ref>] [apply] merges-approved    the full run; its update PR merges once green
ai-dlc-update merges pre-approved        every later pull's update PR merges once green; starts no pull
ai-dlc-update merges not pre-approved    ends that; starts no pull
```

`<ref>` is anything the DISTRIBUTION repo resolves — a sha, a tag, a branch, a full 40-hex
sha. It sets `theirs` and nothing else; `base` still comes from the stamp.

A bare invocation is the full run; `dry-run` gives the report only.

**The operator can pre-approve the update PR's merge.** `merges-approved` as the last word approves the
merge of the one pull it starts. Take the word off before reading `<ref>` and never pass it to
`scripts/ai-dlc/go/ai-dlc-update pull resolve`. `merges pre-approved` approves every later pull until the operator types
`merges not pre-approved`. Both of those are TERMINAL and run before step 1: run
`scripts/ai-dlc/go/ai-dlc-update pull merge-approval`, report the line it prints, and end the run.
- Only what the operator typed counts, as a message holding the invocation and nothing else. The hook
  records it in `_bmad-output/operator-requests-history.md`. Never write to that file, and never add the
  word to an invocation you make yourself.
- This stops an accidental approval and one carried in an argument. It does not stop a deliberate forgery
  of that file, or a headless or scheduled session that submits the exact words as its prompt.
- Do not type `merges-approved` on the pull that installs this form: the engine it starts under reads the
  word as a `<ref>` and refuses it. Type it from the next pull on.

**`merges-approved` holds for the update it starts.** `pull resolve` binds it to the first release it looks up, also when it
then refuses that release or prints `EMPTY-RANGE`, and no other release is covered by it. When the operator types a
message with text, or a bare `/ai-dlc-update`, in this session before that look-up, it ends, and the operator is asked once
more. Another command typed with no words does not end it.
Run `pull resolve` directly after the invocation.

`REFUSED resolve approval-write rc=2` is no refusal of the `<ref>`: the binding could not be written. Report the cause that stderr
names; once it is cleared, run the same `pull resolve` again.

A `dry-run` invocation is TERMINAL: steps 1-2 run as written, then
`scripts/ai-dlc/go/ai-dlc-update pull dry-run <base> <theirs>` writes the report and the run ends. It asks nothing and
writes nothing else, but for the binding of an open approval by step 1's `pull resolve`, in a dry-run that the operator did not type. When step 1's `pull resolve` prints `EMPTY-RANGE`, no report is written. The full run is
steps 1-2, the step-6 checks, then ONE `scripts/ai-dlc/go/ai-dlc-update pull apply <base> <theirs>`, the rows it
hands back, `scripts/ai-dlc/go/ai-dlc-update pull finish <base> <theirs>` and
`scripts/ai-dlc/go/ai-dlc-update pull deliver <base> <theirs>`. There is no approval stop between the dry run
and the apply: the merge of the update PR, by the operator or on the operator's approval (step 8),
approves everything the pull decided.

**An empty range ends the run at step 1.** When `scripts/ai-dlc/go/ai-dlc-update pull resolve` prints
`EMPTY-RANGE base=<sha> theirs=<sha> …`, the range delivers nothing to this consumer: report that line and
STOP, for every invocation above but `untangle`. Run no gate, no dry-run, no apply and no finish, and leave the stamp
as it is; the next pull starts from the same `base`. The line is also printed when `base` equals `theirs`. An
`untangle` takes its `<base>` and `<theirs>` from this line, skips step 2, and goes on as
`untangle.md` says.

**Files that core gave up.** Pass each stderr line of `pull resolve` that begins `pull resolve: ` on to the operator as printed, with an
empty range too. It names what still stands in the project though a release took it out of core, and how it goes or stays. It
stops nothing.

**Stopping short of HEAD.** When step 2's gate returns `SELF-UPDATE-DEFER`, the deferred
machinery slice lands only with the gated apply, after the report was rendered by the engine
the pull was going to replace. Every `DEFER` carries a `SELF-UPDATE-SAFE-STOP` row. Its subject is a
release whose slice IS machinery-only: take the ref from that row, pull to it, then pull the
rest. When its subject is `-` there is no ref to take: leave the machinery to the apply. That row acquits itself ("SPLIT BUYS NOTHING HERE") only on a run whose carry arm reached
a clean decision: a `SELF-UPDATE-CARRY` or `SELF-UPDATE-UNDECIDED` row withholds the acquittal.

**`<ref>` is validated before use — all four, and the failing one is named.** It resolves in
the **distribution** repo; `base` is an ancestor of it; it is reachable from the distribution's
default branch; it is not equal to `base` while something is still owed (below). `scripts/ai-dlc/go/ai-dlc-update pull resolve <ref>` runs the four and prints
`REFUSED resolve <check> rc=1` for the one that failed, or `REFUSED resolve dist-clone rc=2` when `<ref>` does not resolve. A refused `<ref>` STOPS the run; never
fall back to HEAD. `REFUSED resolve not-equal-to-base` can come with no `<ref>` too, and STOPS an
`untangle` as well. The project already holds the release and something is open. The stderr line
`pull: the project is at <theirs> already, and something is open: <cause>` names the first cause found; report it, clear it and
re-invoke:
- on no branch, or on an update branch: return to the working branch;
- an apply is not finished, or an update is not delivered: finish and deliver that pull;
- a file the release installs is missing, or an old copy stands at its former place: the operator puts the named file
  back from the project's history, or removes the named old copy, and commits. Only a copy that a release shipped is
  named; a file of the project's own at such a place stays and is never named. The line names one
  file at a time, so run `pull resolve` again and repeat until it no longer refuses; an `untangle` starts only then;
- the update engine's own files are owed: only a later release brings them;
- any other cause, or a line that says it `could not be told`: STOP with that line.

`base` and `theirs` are fetched from the distribution git repo. `ours` is the working tree.

## Path mapping (core/ → consumer)

<!-- BEGIN GENERATED: path-mapping — source: the install table of the release program -->
DERIVED from the install table. Do not hand-edit: run `ai-dlc-release render path-mapping`.

| core path | consumer destination |
|-----------|----------------------|
| `core/ci-templates/<x>` | `.github/workflows/<x>` |
| `core/git-hooks/<x>` | `.githooks/<x>` |
| `core/hooks/<x>` | `.claude/hooks/<x>` |
| `core/rules/<x>` | `.claude/rules/<x>` |
| `core/schemas/<x>` | `.claude/schemas/<x>` |
| `core/scripts/<x>` | `scripts/ai-dlc/<x>` |
| `core/session-driver/<x>` | `.claude/session-driver/<x>` |
| `core/skills/<x>` | `.claude/skills/<x>` |
| `core/team-roles/<x>` | `.claude/team-roles/<x>` |

A path outside `core/` keeps its place. A path under `core/` with no row here has none in a consumer.
<!-- END GENERATED: path-mapping -->

## Divergence taxonomy — the classifier's output buckets

Every consumer block that differs from upstream is one of:

| Bucket | Meaning | Pull action |
|--------|---------|-------------|
| **rewording** | same concept, different prose; already-upstream in substance | take theirs (drop the consumer rewording) |
| **domain-local** | consumer machinery upstream intentionally lacks AND no core text depends on | keep ours with `push_candidate: false`; layer theirs' non-conflicting additions around it. If core text at the hook target DOES depend on it, the bucket is `un-pushed-innovation` instead |
| **un-pushed-innovation** | generalizable improvement not yet absorbed upstream — including anything core text presupposes | keep ours with `push_candidate: true`; **flag for push** (feeds the absorption arc) |
| **conflict** | both changed the same core rule incompatibly | the side you recommend, or a blend, at once; recorded |

**Every ours/theirs claim is DERIVED, never recalled.** A bucket above is a claim about
which side holds what, and the resolution prose you write is the only place that claim
appears — no detector re-reads it. So take it from the report's **Semantic worklist
orientation** block, which the report renders per CLASSIFY file with the two sides
labelled and their exclusive lines shown; where a side is truncated, run the `full:` diff
command it prints, as printed. A side that is absent or cannot be read has no `full:` line and is
named instead. A `DETECTOR-REFUSED  orientation …` line in place of a file's sample means
that sample was never computed, not that the side is empty: derive that file's sides by running
the diff yourself. Do not describe a side from having read the file earlier in the run.

## Procedure

**Run every long call in the background.** Step 1's push, `scripts/ai-dlc/go/ai-dlc-update pull gate`,
`scripts/ai-dlc/go/ai-dlc-update self-update push`, `scripts/ai-dlc/go/ai-dlc-update pull apply` and every later push
(each push runs the consumer's pre-push suite) take minutes, so issue each with `run_in_background: true` and
wait for its completion notice. Never declare a foreground `timeout` above the steering budget:
the hook program's foreground-budget check owns that number (`AI_DLC_STEERING_BUDGET`) and
denies the call. The steps below branch on these calls' printed lines and exit statuses, and a backgrounded call
still has to deliver one: send its output to a file under your session scratchpad and print the
status last — `<call> > <file> 2>&1; echo "rc=$?" >> <file>` — then read `rc=` from that file.
Never pipe the call into `tail`, which replaces its status with its own. Scratch files go under
the session scratchpad, never a bare `/tmp/<name>` that concurrent sessions share.


### The pull driver

The `pull` verbs of `scripts/ai-dlc/go/ai-dlc-update` are the pull driver. They run the deterministic part of a pull: the
render, the detectors, the branch, the clean applies, the decisions record, the push and the PR. You run them from the
project's root and work only what they hand back. They take neither the project nor the clone as an argument. This
list is the contract:

- `scripts/ai-dlc/go/ai-dlc-update pull resolve [<ref>]` — step 1's fetch and ref checks: `RESOLVE base=<sha>
  theirs=<sha>` (exit 0), `EMPTY-RANGE base=<sha> theirs=<sha> …` (exit 0, and the run ends),
  `REFUSED resolve <check> rc=1` for a refused `<ref>`, or `ASK upstream-url …` (exit 1). `REFUSED resolve dist-clone rc=2` is a fetch that stopped or a
  `<ref>` that does not resolve, and `REFUSED resolve empty-range-unproven rc=2` a range whose emptiness could not be told: report the stderr line and STOP.
- `scripts/ai-dlc/go/ai-dlc-update pull gate <base> <theirs>` — step 2's gate: `GATE OK` (exit 0), `GATE DEFER` (exit 1) or
  `GATE UNDECIDED` (exit 2), then the gate's `SELF-UPDATE-SAFE-STOP`, `SELF-UPDATE-CARRY`, `SELF-UPDATE-UNDECIDED`
  and `SELF-UPDATE-DEFER` rows verbatim.
- `scripts/ai-dlc/go/ai-dlc-update pull dry-run <base> <theirs>` — the `dry-run` invocation's report; asks nothing.
- `scripts/ai-dlc/go/ai-dlc-update pull apply [--carried-machinery-slice] <base> <theirs>` — the whole apply (step 7).
  It never stamps.
- `scripts/ai-dlc/go/ai-dlc-update pull finish [--carried-machinery-slice] <base> <theirs>` — the stamp, the
  only write of it on a driver pull, with the same `<base>` the apply was given.
- `scripts/ai-dlc/go/ai-dlc-update pull merge <base> <theirs> <override>` — an override re-adoption merge.
- `scripts/ai-dlc/go/ai-dlc-update pull register-drift <base> <theirs> <core-rel-path>` — `HARD-UNREGISTERED-CORE-DRIFT`'s remedy.
- `scripts/ai-dlc/go/ai-dlc-update pull deliver [--whole <path>]... <base> <theirs>` — commit, push, then `gh pr create` or an update of the branch's open PR (step 8).
- `scripts/ai-dlc/go/ai-dlc-update pull record <base> <theirs> [-- <path>...]` — on a finished pull, re-records the
  named paths of the record of the pull's own writes from the work tree and nothing else; it stamps nothing.
- `scripts/ai-dlc/go/ai-dlc-update pull pr-body` — the rendered PR body.
- `scripts/ai-dlc/go/ai-dlc-update pull cut-from <branch>` — prints the branch `<branch>` was cut from (step 1's reflog derivation), or nothing (exit 0 either way).
- `scripts/ai-dlc/go/ai-dlc-update pull uncommitted` — whether a change of branch may be made here: `REFUSED uncommitted-midway rc=1` for an operation of git that is open, `REFUSED uncommitted rc=1` for an update that stands in this checkout and no commit holds,
  or nothing (exit 0); `rc=2` when either could not be told. The working-tree check of step 8 runs it.
- `scripts/ai-dlc/go/ai-dlc-update pull merge-approval` — whether the operator pre-approved this update PR's merge:
  `MERGE-PREAPPROVED form=<standing|pull> source=<entry heading>` (exit 0) or `MERGE-NOT-PREAPPROVED <reason>` (exit 1).
  Exit 2 means the history or a record beside it exists and could not be read whole, or the binding could not be written,
  which is not an approval. On a yes by `merges-approved` it binds the approval to this pull's `<theirs>` when nothing has yet, and writes nothing else.

**Its lines.** `APPLY-STARTED pid=<n>` (apply's first line, before the render); `PULL run=<dir>`; `TIMING <path>` (needs no action: `<path>` gets one row per phase as each ends); `REFUSED <what> rc=<n>`;
`ASK <kind> <path> - <question>` (`upstream-url` and `base-confirm`); `DECIDE <kind> <path> <verdict>`; `WORK classify <core path>`;
`NOTE deliver-kept-uncommitted <path>` (deliver, exit unmoved: a file of the project's where the release has it no more that no commit held; see the deliver step); `NOTE pull-writes-recorded <n> <theirs>` (`record`, exit 0); `NOTE pull-writes-absorbed <path> recorded <blob|none> now <blob> by <apply|finish|merge>` (that step re-records a file changed since the pull's last driver step as the pull's own; never a refusal, and deliver discloses it); `NOTE pull-writes-rerecorded <path>`, `NOTE deliver-dirty-whole <path>`, `NOTE deliver-state-skipped <n> ...` and `NOTE deliver-ignored-untracked <n> ... <paths>` (deliver's disclosures; `deliver-state-skipped` counts the changed paths listed as an owed derivation of this pull and left out of the commit, one per line in the run directory's `deliver.stateskip`; the last names untracked paths that were ignored when the pull began, left out of the commit); `HARD <row>`; `NEXT scripts/ai-dlc/go/ai-dlc-update pull finish [--carried-machinery-slice] <base> <theirs>`
(printed by every apply that ran to its end, with rows open or not: the next step, not a decision); `PENDING <form> <outcome>`
(the last line of every exit 1 that printed no `REFUSED`, naming what waits: `resolve asked`,
`apply hard`, `finish withheld`, `merge conflict`, `merge pointer-stub`,
`deliver push-red`, `deliver pr-failed`, `deliver base-confirm` or `register-drift <outcome>`). `pull gate` and `pull merge-approval` print no
`PENDING` line; their own first line answers.
**Exit** 0 done; 1 you or the operator must act, and the printed row says what; 2 the verb could not tell, or the
call was wrong. A `REFUSED`
names the step that refused; clear its cause and re-run the same subcommand. Never edit the
report's `reconcile-mechanical` region or the files under `<consumer git-dir>/ai-dlc-pull/`.

**The hooks are building.** Make a tool call that is refused with a line that ends in `hooks are building; retry` again, unchanged, until it goes through. Until it goes through, ask the
operator nothing. When a question was already open in that time, ask it again: its answer is not recorded. When the call is still refused after ten minutes, STOP and report the line. A line with `hooks cannot run: <reason>` does not pass by itself: STOP
and report the reason.

**A self-update push that was stopped leaves a note.** Look for `ai-dlc-pull/self-update.go.note` in the directory
`git rev-parse --absolute-git-dir` prints, before the first `ai-dlc-update` command of every invocation, and again
whenever the program says it `cannot be built` or its file is missing. The program's source may then be half replaced,
and it can run without saying so.
1. No note: go on; when the program does not start, STOP and report its message.
2. A push you started still runs: wait for it. When `index.lock` or another git `.lock` file stands in the directory above, or
   git names one, STOP: the operator must see that no git runs in this project and remove it.
3. Read the note's eight lines. `<new>` is the commit id on line 4 and `<old>` what `git rev-parse <new>^` prints. STOP
   and report the note unless all of these hold: line 1 is `ai-dlc-self-update 1`; the project is on the branch of line 2
   or line 3; `git rev-parse HEAD` prints `<new>` or `<old>`; line 6 is a `self-update push` command; and line 7 is
   exactly these two commands, with `<old>` and `<new>` as `<A>` and `<B>` in either order:
   `git restore --source=<A> --staged --worktree -- scripts/ai-dlc/go; git restore --source=<B> --staged --worktree -- scripts/ai-dlc/go`
4. Run line 6. When the program does not start, run line 7 as it stands: its first command may exit 1, its second must
   exit 0, or STOP. Then run line 6 again. Go on by the push's first line (step 2), and run no other
   `ai-dlc-update` command before it has answered.

**THE PULL TAKES THE RECOMMENDED OPTION AT ONCE, AND RECORDS IT.** Where a decision of a pull has an option you
recommend, take that option when you reach it: ask nothing, file no timed decision, and wait for nothing. The
driver writes the row, or you do, and the row names what was taken and how to see or take the other side:
- A file the release dropped that the project changed or git would not remove, and a file at an old layout's place
  that no release shipped: it stays, and the driver records `kept`. Delete none on your own decision.
- A rule both sides changed, and a blend: name the side in the block's `action:` and the reason in its `note:` (step 4).
- A conflict in an override: settle the hunk, take the marks out, stamp the override. The driver records the side.
- A report whose region changed after the approval: the driver records each new finding and goes on.

A message the operator types during the run is obeyed when it comes: do what it says, undo what it does not want, and
record that as a decisions row.

An entry in `docs/escalations/pending.md` that an earlier engine filed for this pull and that is still open: run
`scripts/ai-dlc/go/ai-dlc decision verify <its DP id>`. Whatever it prints, read every `BODY` and `SAID`
line, and every message in `_bmad-output/operator-requests-history.md` from the time in the entry's header on. Pass over a message that
names only another decision, in its words or on its `- Pending decision:` line. Do what the rest say where they fit this
decision. A reply that names this decision, or that a `TIMED-ANSWERED` line prints, stands unless a later message plainly
changes it. Where none fits, take the recommended option now.
In every case then write `**Reversed:** <now, UTC>` into the entry, so that nothing waits for it.

**Ask the operator only what the pull has no recommended option for**, with AskUserQuestion or by ending the turn on the
question: the two `ASK` rows (`upstream-url`, `base-confirm`) and each place where a step below says to ask or to
STOP. A decisions row never answers one. The hook refuses an AskUserQuestion that lacks either of these. Mark exactly one option
`(Recommended)` at the end of its label, the likeliest answer, and cite the line that shows the question's premise by
`path:line`.

**Every other decision is yours or the script's, and it is RECORDED, never asked.** That covers
override drift with a clean merge, extension additivity, an in-place edit of an engine-owned file,
a red push, a ledger close-candidate, a derivation-unassessable row, a setup token given its
nearest-equivalent value, `gate_types`, a retired-test orphan row, a check-number collision,
`model_window_needed`, and every `HARD` row's disposition (a layer or extension verdict's disposition is its register line, below). The script appends its own rows to
`_bmad-output/ai-dlc-update/pull-decisions.tsv`. Append each of yours to the same file: one line,
real tabs, six columns `kind  path  digest  decider  verdict  evidence`, `decider` = `model`; when
the file is absent write its header line first, because the PR-body renderer skips line 1. A layer
or extension verdict is the exception: its register line is its one record, and `pull deliver`
renders its decisions row from that line, so append none; when deliver prints a `FALLBACK` line the render failed, so append them as before.
`pull deliver` renders the file into the update PR body, and the merge of that PR, by the operator
or on the operator's approval, is the approval of every row in it.
A `merge-preapproved` row is deliver's own record that the merge was pre-approved; never write or edit
one, and never merge on it: step 8 reads `scripts/ai-dlc/go/ai-dlc-update pull merge-approval`.

**A decision row CARRIES the command that verified it, exactly as a step-8 defect filing does.**
Its `evidence` column names the literal command run and its decisive output line, then what you
could NOT verify. A claim about WHY a detector emitted a row
is an INFERENCE — label it or verify it. A resolution command written there is given with every placeholder
resolved. Treat every recommendation as a hypothesis
and run the command that would falsify it. A decisions row records a decision; it is never an
operator answer, and it NEVER authorizes a write on its own: only a full-run invocation does.

1. **Resolve inputs.** Read the stamp: `base` = the `commit` field (rulebook
   merge-base), per the schema above; fall back to legacy single-line parsing if
   there is no `commit:` field.

   **First look for the note of a stopped self-update push** (*The pull driver* above). Then
   **run `scripts/ai-dlc/go/ai-dlc-update pull resolve [<ref>]`.** It reads the stamp, fetches the
   release into the update skill's private clone, applies the four `<ref>` checks of *Invocation*, and prints
   `RESOLVE base=<sha> theirs=<sha>`. Those two values are the `<base>` and `<theirs>` of every
   later step. Pass `<ref>` only when the operator named one. An `EMPTY-RANGE` line in its place ends the
   run (*Invocation*).

   The clone's source is the stamp's `upstream:` field: the default, a GitHub URL, or a local path written
   there as the override. With no `upstream:` field it prints `ASK upstream-url` (exit 1, last line
   `PENDING resolve asked`): ask the operator for the upstream to clone from (a URL or a local path), and
   STOP without one. Never `git -C` the operator's own distribution checkout. When the fetch stopped (exit 2),
   STOP: report its message, which names the cause and the remedy, and use no other directory or checkout in
   the clone's place.

   **With no `<ref>`, theirs is the clone's fetched upstream `main`, resolved to a FULL 40-hex sha, never a checkout's HEAD.**
   A named `<ref>` resolves to its full sha the same way. That full sha is the `theirs` every later step and
   the step-2 re-invocation receive.

   **Git preflight — the consumer branch must be in a reconcilable state.**
   Shell to git in the consumer tree and check the current branch BEFORE the
   self-update (step 2) or any apply. This runs on EVERY invocation: step 2's
   autonomous push→auto-merge writes to `origin` even on a `dry-run` invocation, and
   steps 6–7 cut the reconcile branch off the current branch. If the current
   branch does not match `origin`, cutting a reconcile/self-update branch off it
   and merging that to `origin` diverges local from `origin` the instant it
   merges, and the NEXT update then reconciles against a base that no longer
   matches `origin` — the repeated-reconciliation this check exists to prevent.
   - **Not a git repo** → STOP; no safe isolation (same as step 6).
   - **No remote configured** (`git remote` empty) → non-blocking note; the
     origin-sync guarantees below do not apply. Proceed — step 2 falls back to
     its commit-locally path.
     On a skill branch (the grammar in the skill-branch bullet below) there is no PR to read
     and its work has not reached the working branch: STOP, name the branch, and give the
     local merge remedy: step 8's RETURN PROCEDURE in its ABANDON form to `<cut-from>` (the
     branch it was cut from, derived from the reflog as the skill-branch bullet below
     states), then `git merge --ff-only <skill-branch>`, then `git branch -d <skill-branch>`,
     the same hand-merge step 8's local-only STOP already handed the operator. Every other
     branch proceeds as above.
   - **Detached HEAD** → STOP; there is no branch to track or return to.
   - **Current branch is a skill branch** — a name matching
     `^ai-dlc-update/([0-9]+\.[0-9]+\.[0-9]+-reconcile-|self-update-|untangle-)`, the three
     names this skill cuts (step 6's reconcile branch, step 2's self-update branch, untangle
     mode's isolate branch). This is the skill-branch grammar, defined here once and cited
     elsewhere; it reads the branch NAME only and needs no network. A branch that does not
     match makes no `gh` call here and nothing in this bullet applies to it. What to do on a
     match lives in `.claude/skills/ai-dlc-update/skill-branch.md`. Read it when the current branch matches this
     grammar: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction.
     On one such branch the next command is already known: when a `self-update push` of this pull printed a
     `branch:` line beside a first line other than `PUSHED`, `NO-REMOTE`, `NOTHING` or `SELF-UPDATE-DEFER`, and the file or operation it named has since been put
     right or ended, run the push command that run reported, whole, with its two full shas, before the tests in that file.
     **The branch a skill branch was cut from is derived one way, here**, and steps 2 and 8
     cite it: it is `<cut-from>` in steps 1 and 8 and `<original-branch>` in step 2, and a
     remembered value is never used. Read it from HEAD's reflog, the record git wrote for
     the `git checkout -b` that cut the branch: run `scripts/ai-dlc/go/ai-dlc-update pull cut-from <skill-branch>`.
     It takes the OLDEST `git reflog --format=%gs` line that begins with `checkout: moving from `
     and ends with the fixed string ` to <skill-branch>`, compared as a string and never as a
     pattern, so the dots in a version cannot match other characters, and prints the text
     between the two, which is the branch; it prints nothing, exit 0, when no line matches.
     Exit 2 is not that case: the git directory or the reflog could not be read, so STOP and report its
     message. When
     no reflog line matches (the reflog expired or is disabled), `skill-branch.md`'s test (4) does not stop
     it and its test (2) alone decides the base; steps 2 and 8 state their own fallback.
   - **Remote exists but the current branch has no upstream** (never pushed) →
     **AUTO-PUSH**: run `git push -u origin <branch>` to publish it, then proceed.
     Its commits are absent from `origin`, so a branch cut off it and merged to
     `origin` would strand them; publishing first removes the hazard. **A failed
     push is NOT fatal** (auth, network, protected branch, remote rejected): report
     the exact `git push` error and its remedy in one line, mark the branch
     **UN-SYNCED** for this invocation, and continue — see the UN-SYNCED paragraph
     below for what that state may and may not reach.
   - **Branch AHEAD of its upstream** (unpushed commits) → **AUTO-PUSH**: run
     `git push` to bring `origin` in sync, then proceed. Ahead-only means the
     remote has not moved, so this is a clean fast-forward on `origin` and the
     exact remedy the operator would run by hand. **A rejected or failed push is
     NOT fatal**: report the `git push` error in one line, mark the branch
     **UN-SYNCED** for this invocation, and continue. A rejection because the
     remote advanced between check and push means the branch is now diverged, so
     the remedy to report is the diverged one — pull/rebase, then re-invoke.
   - **Branch BEHIND its upstream** → STOP; fast-forward/pull first, so the
     reconcile runs against current `origin`, not a stale local base. (Not
     auto-resolved: a pull can conflict and is not a push.)
   - **Diverged** (both ahead and behind) → STOP; operator pulls/rebases first.
     (Not auto-resolved: a rebase/merge can conflict; a bare push would be
     rejected.)

   Detect with: `git remote` (empty → no remote); `git symbolic-ref -q HEAD`
   (fails → detached); `git rev-parse --abbrev-ref --symbolic-full-name @{u}`
   (non-zero exit → no upstream on this branch); and
   `git rev-list --left-right --count @{u}...HEAD` (prints `<behind>\t<ahead>`).
   For the two push-resolvable states (no-upstream, ahead-only) auto-push and
   report what was pushed in one line; for BEHIND/DIVERGED put the exact
   ahead/behind counts and the `git pull`/rebase remedy in the STOP so the
   operator knows what to run, then re-invoke. A branch in sync with its
   upstream — reached directly or via the auto-push — is the only state that
   proceeds to step 2's push or to the full run. **Step 1 does not check the working
   tree**, because it runs on every `dry-run` invocation and a dirty tree does not make a
   read-only report wrong. A dirty tree is refused for a full run at step 6, and step 2
   never commits a path it did not write: it stages by explicit pathspec, so an
   uncommitted consumer edit is never swept into the self-update commit.
   On a skill branch, step 1's return runs the RETURN PROCEDURE, and that procedure's
   clause (c) reads the working tree for an uncommitted update and for dirty and on-disk paths first.

   The skill-branch test is one more of these, evaluated before either AUTO-PUSH bullet:
   `git symbolic-ref --short -q HEAD` matched against the skill-branch grammar, with no
   network. Evaluated later, a merged skill branch whose remote ref was pruned reads as
   having no upstream, and the AUTO-PUSH would publish the deleted branch back to `origin`.

   **An UN-SYNCED branch, one whose step-1 auto-push failed on THIS invocation,
   is refused as a full run.** Step 2 DEFERS on it: it cuts no self-update
   branch, writes no slice, leaves `skill_version`/`skill_commit` where they are, and
   reports that it deferred because step 1 could not sync. A full run is refused at step 6, which is the one place
   this state refuses anything, and step 6's refusal sentence is the only report route. A failed push wrote nothing and a deferred step 2
   writes nothing, so nothing is stranded by the refusal; the hazard is a
   branch cut on top of it, and steps 2 and 6 are where such a branch would be cut.
2. **Self-update — an AUTONOMOUS, self-contained commit→merge cycle (before any
   rulebook classify/apply).** You run FROM a copy of this skill inside the
   consumer; a pull can include a change to that copy, so the logic executing the
   reconcile may be stale relative to `theirs`. The skill's own files
   (`core/skills/ai-dlc-update/**`) and the engine (`scripts/ai-dlc/go/`) are **upstream-owned
   tooling**. The self-update lands on its OWN cycle, **autonomously — no operator approval**, distinct from
   the operator-gated rulebook reconcile (step 8).

   **The skill's own files are overwrite-safe, and that DECLARATION is scoped to
   `.claude/skills/ai-dlc-update/**`.** Machinery is
   upstream-OWNED, which is not a claim that no consumer edited its copy: a consumer-modified
   machinery path is never written by this cycle. The engine's Go files are written whole or not at
   all: one Go file the project edited DEFERs the whole slice.

   **The slice.** The machinery paths that `base→theirs` changed. The gate and the push derive it; you
   never derive it by hand. A path whose consumer copy already matches `theirs` is dropped from it. A path the
   project has edited is dropped too, and the gate prints one `SELF-UPDATE-CARRY` row for it: report each by
   name in one line, do not write it, and carry it to the step-7 gated apply, which hands it back as a
   `WORKLIST semantic-merge <path>` row. A carried path is reported on every later invocation until step 7
   advances `base`. When the slice writes one of the two schemas whose examples the rulebook's texts show, the push also
   renders those examples in the project's own copies of the texts, and in the `.claude/agents/` definitions that
   embed one; every other line of them waits for the gated apply. **The bucket the driver prints is the only answer to "did the project change this
   file"**: never derive that by comparing refs. A coupling a machinery-only slice cannot
   carry, such as an enforcement-map anchor the rulebook lacks, returns `SELF-UPDATE-DEFER`, so on a
   check-adding pull the deferral is the expected outcome.

   An EMPTY slice is not an error: the push prints `NOTHING`, cuts no branch and writes nothing. Say so in one
   line and continue to step 3.

   **On a branch step 1 left UN-SYNCED, step 2 DEFERS, before the gate.**
   Do not run `scripts/ai-dlc/go/ai-dlc-update pull gate` or `scripts/ai-dlc/go/ai-dlc-update self-update push`, and
   do not advance `skill_version`/`skill_commit`. Report in one line that step 2
   deferred because step 1 could not sync the branch, then continue to step 3. The slice is
   carried to the gated apply, and step 6 refuses that apply on this state, so nothing records
   the slice for later: the next invocation, after the operator syncs the branch, derives it
   again. A local commit here is the orphan `PC-S308` describes (a stamp advanced on a commit
   that never merges), left checked out on a branch the next invocation's step 1 would publish
   without the gate. No self-update landed, so the re-invoke rule below does not fire and
   steps 3–5 run on this invocation's logic.

   Otherwise, **first run `scripts/ai-dlc/go/ai-dlc-update pull gate <base> <theirs>`, once, before anything is written.**
   It prints `GATE OK|DEFER|UNDECIDED`, then its `SELF-UPDATE-SAFE-STOP`, `SELF-UPDATE-CARRY`,
   `SELF-UPDATE-UNDECIDED` and `SELF-UPDATE-DEFER` rows, and writes its record.
   The machinery slice includes programs the project's own `.githooks/pre-push`
   runs — so this cycle can install a check that then fails the very
   push it is making, on layer state that predates the pull and whose remedy is rulebook-side work
   this step deliberately does not do. A failed push discards the
   cycle rather than committing locally: a local commit would strand an orphaned
   local branch whose push is permanently blocked, with a
   `skill_version` advanced on a commit that would never merge.

   - On `GATE UNDECIDED` with a row that says to run `self-update push` again: an earlier push was stopped while it wrote
     the slice, and there is no gate record. Run the push again with the arguments the row gives, repair nothing by hand,
     wait for no record, and go on by the push's first line as below. The `GATE DEFER` bullet below does not hold for this row.
   - On `GATE UNDECIDED` with a row that says an apply has written in the project since: finish that pull and commit it,
     or do what the row says when it was given up, then start again at step 1: `pull resolve` prints the new pair. The
     `GATE DEFER` bullet below does not hold for this row.
   - On `GATE DEFER`, or `GATE UNDECIDED` with neither of the two rows above: **do NOT run the push.**
     Report the rows, and carry the machinery slice into the step-7 gated apply so machinery and
     rulebook land on ONE branch — the operator fixes the layer state there, and that is the only
     ordering in which the pre-push gate can go green. Say in one line that step 2 deferred and
     why, and **advance `skill_version`/`skill_commit` at step 7 rather than here — by passing
     `--carried-machinery-slice` to `scripts/ai-dlc/go/ai-dlc-update pull apply` and `scripts/ai-dlc/go/ai-dlc-update pull finish`; the finish writes the
     pair with the stamp.** That flag is the whole mechanism; do NOT set the two fields by hand, and do not
     read step 7's "preserve them" as overriding this. The two instructions describe different
     runs and the flag is what tells them apart — see step 7's re-stamp bullet.
     **The gate wrote `_bmad-output/ai-dlc-update/self-update-gate-<ts>.md` on this verdict too.**
     Carry that record to the step-7 gated apply and commit it there with the machinery slice.
     The gate records its path in the pull's artifacts, so `pull deliver` commits it with
     the pull's other writes.
   - On `GATE OK`: proceed autonomously as below.
   - `SELF-UPDATE-CARRY` rows are ADVISORY and accompany any verdict, OK included. Each names
     one machinery path the consumer has diverged on. They do not stop the cycle; they remove
     paths from it. Report every one, write none of them, and carry each to the step-7 gated
     apply. A carry row and an OK verdict together mean "self-update the rest, hand this path
     to the operator" — the case this step had no disposition for.

   **THE APPROVAL ARTIFACT FOR THIS AUTONOMOUS CYCLE IS THE GATE RECORD, AND IT IS THE ONLY
   ONE.** This cycle cuts a branch, writes the machinery slice, pushes and auto-merges with no
   operator gate, only when step 1 reached sync (on an UN-SYNCED branch step 2 defers and
   writes nothing), so nothing outside the operating agent's own narration records the decision that
   permitted the write. The gate writes
   `_bmad-output/ai-dlc-update/self-update-gate-<ts>.md` — its verdict, the rows it emitted and the
   range it classified — and the push commits it in the self-update commit, so the auto-merged PR carries the
   evidence of its own approval.

   **THE ORDER IS GATE, THEN PUSH, AND THE GATE RUNS ONCE**, on the tree as the operator left it. The push
   writes the slice, commits it, checks the gate record, then runs the project's pre-push hook ONCE. **Never
   re-run the gate after the write to refresh a record**: a gate run on the written tree compares each incoming
   file with a copy of itself, and the push refuses such a record as `GATE-RECORD-REFUSED PRE-WRITTEN …`. A record
   whose inputs changed since the gate ran is refused as `INPUT-MOVED`.

   If the gate says OK:
   - **Run the self-update cycle autonomously with one command:**
     `scripts/ai-dlc/go/ai-dlc-update self-update push <base> <theirs> . origin`
     (`origin` is the remote step 1 synced against; `<base> <theirs>` are the ones the gate ran on). It cuts
     `ai-dlc-update/self-update-<theirs-version>-<ts>`, writes the slice, advances the stamp's
     `skill_version`/`skill_commit` to `theirs` and nothing else in it, commits only the paths it wrote with the
     gate record, checks that record, and pushes through the project's pre-push hook. Never do any of
     those by hand, and never use a bare `git push` for it.

     Its FIRST stdout line is the answer. The lines after it appear when the thing they name exists:
     `branch: <name>`, `sha: <commit id>`, `gate-record: <path>`, `push-record: <path>`, `left-branch: <name>`, and `pre-commit: not run`
     with a reason, which you relay in one line: the project's pre-commit hook did not run on that commit.

     **READ THE `branch:` LINE BEFORE ANY DISPOSITION BELOW.** A `branch: <name>` or `branch: unread` line beside
     any first line other than `PUSHED` or `NO-REMOTE` means the project is still on the self-update branch, that the
     push left that branch and the project is not on it, or that the project's branch could not be read. Report the first line, the branch and the complete push command with both
     full shas, delete nothing, and STOP this invocation: steps 3–5 do not run there. Once the named
     file is put right, or the operator has aborted the named operation, run that SAME command again; on that branch it goes on from its own commit. An operation that was finished on that branch has moved it, and the command then says what to do. Beside `SELF-UPDATE-DEFER`, first do
     what its row in the table says about the earlier branch. Beside `NOTHING` the return to the original
     branch was skipped: do not run the push again; the next invocation's step 1 handles that branch.
     With no `branch:` line the project is back on the branch it started from and this call left no branch of its
     own, and the dispositions below hold. A `left-branch: <name>` line names the branch of an earlier push that has moved since that push: it was kept, and it is not this call's `branch:` line, so report it and delete nothing of it.

     | First line | Exit | What to do |
     |---|---|---|
     | `PUSHED` | 0 | open the PR and auto-merge it (the next bullet) |
     | `NOTHING` | 0 | with no `branch:` line the slice is empty: continue to step 3 |
     | `NO-REMOTE` | 0 | committed and not pushed: the no-remote return in the next bullet |
     | `SELF-UPDATE-DEFER` | 1 | nothing was written: the DEFER bullet above. When its subject is an `ai-dlc-update/self-update-…` branch, the project was on an earlier self-update's branch: merge or drop that branch first |
     | `PATH-UNCOMMITTED <count>` | 1 | nothing was written: the `path:` lines name files the push would write that hold uncommitted content. Report them and STOP this invocation: the operator commits and pushes each file or sets it aside, then re-invokes, so step 1 and the gate run again. Never commit or discard one yourself |
     | `BRANCH-MOVED` | 1 | the hook moved the branch and nothing was pushed: the `branch:` rule above |
     | `GATE-RECORD-REFUSED <finding>` | 1 | the HOOK-REFUSED paragraph below, reporting this line in its place. When it names `.claude/.ai-dlc-applying`, an apply began after the gate: report it and STOP this invocation, and start no second apply |
     | `HOOK-REFUSED <rc> <phases>` | 1 | the HOOK-REFUSED paragraph below |
     | `SELF-UPDATE-UNDECIDED` | 2 | when it says that an operation of git is in progress or not ended, change nothing: report it, ask the operator as step 6 says, and STOP this invocation; once the operator has ended it, re-invoke from step 1. Otherwise do what its text says when it names a cause to clear or a command to run, taking the command from that text; STOP this invocation when only the operator can clear the cause; with neither, the UNDECIDED bullet above |
     | `TRANSPORT <rc>` | 2 | the TRANSPORT paragraph below |
     | nothing on stdout | 2 | the call was refused: report its stderr line and take the TRANSPORT paragraph's disposition |

     **This cycle runs only when step 1 reached sync**: the preflight then confirmed the
     branch is in sync with `origin`, so this merge cannot strand local commits.
     Advancing `skill_version` here never touches `version`/`commit` (the rulebook
     base stays put until a gated apply).

     **On `TRANSPORT`** — auth, network or a remote rejection, after the project's own pre-push hook passed —
     report the line and the push error in one line, say that step 2 DEFERRED because its push failed,
     and mark the branch UN-SYNCED for this invocation exactly as a failed step-1 push does:
     steps 3–5 run and write the report,
     and step 6 refuses `apply`, because the machinery this pull ships did not land.
     `skill_version`/`skill_commit` stay where they were. The
     next invocation, after the operator fixes the push, derives the slice again.

     **On `HOOK-REFUSED` the disposition is `SELF-UPDATE-DEFER`, not UN-SYNCED.** The project's own gate
     refused the tree this cycle wrote — a refusal that may predate the pull —
     so the remedy is the operator's, at the gated apply, exactly as for a gate DEFER. Report the
     line. Two files now sit in the working tree UNCOMMITTED, named by the `gate-record:` and `push-record:`
     lines; the push record holds the hook's exit and the tail of its output. Carry both to the
     step-7 gated apply and commit them there with the machinery slice; run that apply as
     `scripts/ai-dlc/go/ai-dlc-update pull apply --carried-machinery-slice <base> <theirs>`.
     `skill_version`/`skill_commit` stay where they were and advance with that pull's finish. The branch
     is NOT UN-SYNCED: step 1 reached sync and nothing was pushed, so steps 3–5 run and step 6
     does not refuse `apply` on this account. On `GATE-RECORD-REFUSED`, never fix the refusal by re-running the
     gate on the written tree.
   - **After `PUSHED`, open the PR, merge it, and return the checkout before the re-invoke.** Open it with
     `gh pr create --base <original-branch>`. If you hold the advisor tool, call it in a message of its own
     before `gh pr merge`. Then **auto-merge**, with no operator gate:
     `gh pr merge <n> --squash --delete-branch=false --match-head-commit <sha>`, where `<sha>` is
     the push's `sha:` line, so the merge takes exactly the commit that was
     pushed; `--delete-branch=false` means gh moves no checkout and asks nothing. Then run step 8's
     RETURN PROCEDURE for that PR. `<self-update-branch>` is the push's `branch:` line. After `NO-REMOTE` there is no PR: run step 8's
     RETURN PROCEDURE in its ABANDON form to `<original-branch>`, then
     `git merge --ff-only <self-update-branch>` (always a fast-forward, because the branch
     was cut from `<original-branch>`), then `git branch -d <self-update-branch>`. A STOP
     from the procedure stops the re-invoke too: report that the self-update merged but the
     checkout did not return, with the procedure's STOP line. When the PR is not `MERGED`
     (a merge queue or `--auto` leaves it open), report that the self-update is not merged,
     never that it landed, and do not re-invoke.
     Without `--base`, gh
     targets the repository's default branch. `<original-branch>` is the branch the
     self-update branch was cut from, derived from HEAD's reflog as step 1's skill-branch
     bullet states; with no matching reflog line it is the branch step 1 confirmed in sync
     on this invocation, which is the prior behaviour. The return after the merge STOPs
     when the PR's `baseRefName` is not `<original-branch>`, naming both.
   - **Then STOP this invocation and re-invoke `/ai-dlc-update` automatically —
     do NOT ask whether to.** The self-update landed, but THIS invocation is
     still executing the PRE-update logic — its reconcile/classify/apply behavior
     is stale, and an in-flight agent cannot hot-reload its own instructions. So
     do NOT proceed to step 3 on stale logic. Instead: report in one line that
     the self-update landed (merged PR ref) + what changed (`scripts/ai-dlc/go/` — the
     engine — vs prose/docs), then **immediately re-invoke the `ai-dlc-update`
     skill (Skill tool), carrying the operator's original arguments IN FULL** — a
     `dry-run` run re-invokes `<sha> dry-run`, an `untangle` or `untangle apply` run re-invokes
     `<sha> untangle` or `<sha> untangle apply`, and every other run re-invokes `<sha>` (the full
     run; `apply` is the same run). The
     fresh invocation loads the updated logic and runs the reconcile on it.

     **The `<ref>` the re-invocation carries is the resolved FULL 40-hex `theirs` sha
     from step 1, whether or not the operator named a ref.** A
     branch name or `main` would re-resolve there and could name a different commit,
     while the full sha names the commit this invocation's gate approved.

     Dropping the `<ref>` on re-invoke silently retargets the pull at HEAD, which
     is the one thing the operator ruled out by naming a ref — and it would do it
     at the exact moment the split-pull remedy is being executed, turning a
     deliberate two-step back into the single bundled pull it was working around.

     Re-invoking is the default and needs no confirmation: an operator who just
     updated the tool wants to run its latest iteration, and the re-invocation is
     the only way to execute the fresh logic — there is no reason to update the
     tool but not re-run it. Do NOT continue this run on the stale logic (silently
     proceeding on stale logic is the exact defect this stop prevents). The one
     case that returns control to the operator: if the re-invocation cannot be
     issued automatically in this harness, say so in one line and tell the
     operator to run `/ai-dlc-update` with the arguments the re-invocation would carry
     (`<sha> dry-run`, `<sha> untangle [apply]` or `<sha>`) — never fall through to stale
     logic. This applies even when the following reconcile would be empty.
3. **Detect — the driver runs every detector once; you never chain them by hand.** One render
   of the report inside `pull dry-run` or `pull apply` runs, on one
   pre-write state: the mechanical pre-classification into buckets, the template
   pre-classification, layer drift, unregistered core
   drift, the consumer-catalog collisions and the newly
   unloadable extension checks, the push-candidate ledger re-verify (3f below) and the predicate
   reclassification. Their rows land in the report's `BEGIN/END GENERATED: reconcile-mechanical`
   region. Do NOT hand-verify overrides with ad-hoc `git diff` calls and do not
   re-run a detector to "check" the region.

   **Do what each row says.** Every row states its own remedy in its detail field. How to choose between
   retire, readopt and reaffirm, and how a layer verdict is recorded, is in
   `.claude/skills/ai-dlc-update/adjudication-loop.md`; the action per bucket is in
   `.claude/skills/ai-dlc-update/bucket-actions.md`. Read the file when the driver hands you
   such a row: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB,
   never `ctx_*`, and re-read it on need after a compaction. Two `HARD-*` statuses carry a layer
   clause and are stated here, because this file is their clause's home:

   - `HARD-LAYER-ADJUDICATION-MISSING` [LC-A1] → a row of a clause at `level: ADJUDICATED` has no
     recorded verdict in `_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl`
     under the `subject_digest` the row carries. **Blocks `apply`.** The remedy is to make
     the judgement and write it down, not to widen anything. Step 7 has the record shape.
     One row per adjudicated subject; each ends in
     `[adjudication-key clause=<C> subject_digest=<D> read=<R>]`. Copy `clause` and
     `subject_digest` verbatim from that fragment rather than deriving them — a wrong clause
     is well-formed, passes the schema, and lands in an append-only register. `<C>` is
     `(unmapped)` and `<D>` is `unkeyable` when no key can be written: report
     the row; `[adjudication-key missing]` means the detector wrote no key: report the row.
     `read=<R>` names the read half the record lacks: `unrecorded`,
     `no-read-evidence`, `entry-line-absent` (`read.entry_line` not in the entry) or
     `core-line-absent` (`read.core_line` not in the clause core text); `core-text-unread` means
     the core text could not be read.
   - `HARD-REGISTER-CONTRADICTION` [LC-A2] → that register states two different verdicts under one
     key and the later record declares no `supersedes` plus `reason`. **Blocks `apply`**,
     because a lookup would otherwise answer with whichever record was read last.

3f. **Push-candidate ledger re-verify — the CLOSE path.** Run
   `scripts/ai-dlc/go/ai-dlc-update ledger reverify <theirs> --base <base>`.
   Always give `--base`. It prints one row per answer: status, entry and detail, tab-separated. `SKIP empty`
   (exit 0) means there is nothing to report. Exit 2: the run did not finish; the cause is on stderr or in an `INPUT-UNRESOLVED` row. Use no row of that run.
   For each OPEN entry carrying a `verify:` line, this
   re-runs the entry's own receipt against `theirs`; an OPEN id-keyed entry with NO `verify:`
   line gets the naming query alone and emits only `NAMED-UPSTREAM(-AMBIGUOUS)`. An entry is a
   `- **…**` bullet, a column-0 `**<id>** — …` record, or a `##`–`######` heading. The pull
   that delivers this engine shows those rows in its own report unless the gate returned
   `SELF-UPDATE-DEFER`; then they first appear on the following pull, or at the
   `SELF-UPDATE-SAFE-STOP` ref:
   - Six statuses have their bullets in `.claude/skills/ai-dlc-update/ledger-statuses.md`: `NAMED-UPSTREAM-DOCS-ONLY`,
     `NAMED-UPSTREAM-OFF-SUBJECT`, `NAMED-UPSTREAM-SIBLING-ATTRIBUTED`, `NEEDS-REVIEW`,
     `ENTRY-SWALLOWED` and `INPUT-UNRESOLVED`; `CLOSE-CANDIDATE` has its bullet in
     `.claude/skills/ai-dlc-update/ledger-close.md`. When the re-verify prints one of them, read its
     bullet there: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction.
   - `STILL-LIVE` → stays open, filtered from the report.
   - `NAMED-UPSTREAM` → upstream's own commit history NAMES this entry's id. Emitted **in
     addition to** the receipt's verdict, never instead of it: a receipt can be structurally
     incapable of ever closing (anchored on a token present at both refs, an inverted verb, or
     `verify: manual`), and then re-running it forever produces a confident wrong answer. The
     id is the one signal a rewording cannot defeat, because it is the join key the ledger, the
     report and the §8.1 fan-in already use. `STILL-LIVE` + `NAMED-UPSTREAM` on one entry is
     the highest-value pair this tool prints: the entry is absorbed AND its receipt is wrong.
     **Not auto-closable** — step 8 closes `CLOSE-CANDIDATE` rows only, so this needs no
     exception. It is not *unclosable*: the row instructs an annotation, and a **line-leading**
     close marker in an entry makes the re-verify skip it from the next run on.
     Write the close **in a bold span** — on its own line, or in the entry title's bold — or the
     entry becomes skipped-but-unarchivable: invisible in every future report and never filed.
     `scripts/ai-dlc/go/ai-dlc-update ledger rotate` reports that set. **No version is required**; a close that genuinely has
     none (a withdrawal, an absorption predating `base`, a rejection adjudicated by date) archives
     on its own terms, and inventing a version to satisfy the rotation is the defect pointed the
     other way. The re-verify and the rotation read one close grammar; the rotation makes the bold span
     mandatory.
     Read it as "upstream named it", not "upstream took it": a commit can name an id to record
     a rejection or a split. Confirm which, then re-anchor or drop the stale receipt.
   - `NAMED-UPSTREAM-CITED-ONLY` → upstream's history names this entry's id, and **every**
     naming commit names it only on a body line reading exactly `Not-discharged: PC-S<n>` or
     `Not-discharged: PC-S<n>-<SLUG>` (SLUG in the id class `[A-Za-z0-9_.-]`) — the form a distribution release uses to cite an entry
     it did NOT discharge. The row keeps the full sha list and is **not an absorption claim**.
     Read the commits for a rejection, a withdrawal or a split, then read the entry's subject
     at `theirs`. A commit carrying both that line and an ordinary mention of the id still
     reads `NAMED-UPSTREAM`; commits older than the form read as they always did.
   - `NAMED-UPSTREAM-AMBIGUOUS` → upstream's history cites this entry's SPRINT prefix
     (`PC-S<n>`), and the commit does not say which entry it means. One row per prefix, keyed on
     the prefix, emitted however many OPEN live entries carry it — one included; the count in
     its detail is of those open entries. The row names EVERY citing commit, newest first, and says when none of
     them changes `core/` or `templates/`. **Deliberately NOT attributed, not even to a lone
     carrier.** Upstream writes the short id, not the full slug — measured against it at
     0.328.0, the slug search found 20 of 128 entries while 20 of 29 prefixes appeared, and of
     those 20 prefixes 11 were shared. A lone carrier is a fact about what this ledger still
     holds, not about what the commit meant: the sprint may have filed others since closed or
     rotated, and attributing on that count made the row change when sprint history was
     deleted. Read the named commit and decide per entry. Like
     `NAMED-UPSTREAM`, **not closable** — it is a pointer to a reading, not a verdict.
   - `HAND-REVIEW` → the entry declares `verify: manual`. No mechanical predicate exists for
     it BY DESIGN; adjudicate the body against theirs. This is NOT an entry with no `verify:`
     line — that emits `NAMED-UPSTREAM` when upstream names its id, and no row otherwise.
   - `RECEIPTS-UNDECIDED` → one row per run, emitted only when the count is non-zero: how many
     `theirs_has` receipts reported `STILL-LIVE` on a substring present at **base as well as
     theirs**. **The `sh` verb is counted here too, by a base control that re-runs the receipt
     with `$THEIRS` rebound to `$BASE`** — same direction at both refs means the pull moved
     neither side of it. The DETAIL carries a separate numerator per clause: `STILL-LIVE` and
     exit 0 at base, `CLOSE-CANDIDATE` and non-zero at base (the receipt had already stopped
     reproducing BEFORE the pull, so `base..theirs` is not the event to annotate a version
     with), and a REFUSED count for controls that exited 126, 127, or 128 and up — those never ran and are in
     no numerator. Three `sh` classes get no control at all and the row names the ones with
     members: receipts naming neither `$THEIRS` nor `$DIST`, receipts naming `$BASE`
     themselves, and receipts reading `$THEIRS_TREE`. No control is taken when `$BASE` and
     `$THEIRS` are the same ref or `base..theirs` is empty; a pull that moved nothing is a
     different claim and the row makes it by staying silent.
     This pull moved neither side of those predicates, so their verdicts are
     restatements of the previous run rather than new measurements — the entry may be live or
     long fixed, and this run did not distinguish them. **A `STILL-LIVE` in that set is not
     evidence the defect survives.** An anchor on text the fix KEEPS survives the fix, and the
     entry can then never close. Measured on the reference consumer at 0.301.0: of five
     `STILL-LIVE` verdicts re-checked against the code by hand, **three were false**, every one
     anchored on text its own fix keeps, and only one of the three was visible to
     `NAMED-UPSTREAM`. It is a COUNT, not an accusation against any row — "present at both refs"
     is also the normal state of a genuinely live entry, so it cannot decide one. Re-anchor the
     receipts per the rule below, or read the code. **Do not read a zero `CLOSE-CANDIDATE` count
     from such a run as evidence that nothing was absorbed.**
   **Anchor a `theirs_lacks` receipt on a token upstream MUST use, never on predicted
   prose.** The substring for a fix that does not exist yet is a guess at wording upstream
   has not written, so it closes only if upstream happens to pick the same words. Anchor on a
   status name, a flag, a filename, a manifest row — something the fix cannot be written
   without. A receipt that only matches one phrasing of a fix is a receipt for that phrasing,
   not for the fix.

   **Anchor a `theirs_has` receipt on a token the FIX MUST REMOVE.** The rule above protects
   the verb the unfalsifiability guard already covers; this one has no guard at all, and it is
   the verb most receipts use. A token that merely CO-OCCURS with the defect survives the fix,
   so the entry reports STILL-LIVE forever against a defect that no longer exists — and it
   passes every lint, because it is well-formed, its path resolves, and it is reachable at both
   refs. A line the fix deliberately keeps is such a token. Ask of the
   substring: *could the fix be written without removing this?* If yes, it is the wrong anchor —
   anchor `theirs_lacks` on the token the fix cannot be written without.

   **Never reproduce a receipt's substring in the core file that receipt tests.** A
   `theirs_lacks` receipt is satisfied by ANY occurrence in that file, including one written
   to discuss the receipt, so quoting it closes the entry with nothing behind the close.
   Name the entry; describe what it asks for.

   **Read the distribution through `$THEIRS_TREE` or a rev-spec, never through `$DIST/…`.** An
   `sh` receipt runs with `$DIST`, `$BASE`, `$THEIRS`, `$CONSUMER` and `$THEIRS_TREE` exported,
   and only two of those are paths: `$CONSUMER` and `$THEIRS_TREE`, a materialized tree of the
   distribution at theirs (no `.git` in it, so use it as a directory). `$DIST` is the
   distribution's CHECKOUT — it goes to `git -C` and nothing else, because the working tree under
   it sits wherever the operator last left it and is under no obligation to be at theirs. A
   receipt reading it as a path measures a ref the pull is not pulling while the row claims it
   measured theirs; the re-verify refuses that form as `NEEDS-REVIEW` rather than scoring
   it. A receipt that reads a script the release no longer has is `NEEDS-REVIEW` too, never a close.
   `cd "$DIST" && git show "${THEIRS}:…"` is the same correct read in another form and is
   accepted; a bare `cd "$DIST"` followed by anything else is refused. **The accepted spelling
   is exact** — `cd "$DIST" && git …` or `cd "$DIST"; git …`, one space before `git`. A
   `cd "$DIST" || exit 127; git show …`, an unquoted `cd $DIST`, a `cd -- "$DIST"`, and a
   double space or a tab before `git` are all refused as `NEEDS-REVIEW` even though they read
   theirs correctly. That is the safe direction — a refusal costs one read, an acquittal costs
   an entry — but write one of the two accepted forms, or use the `git -C "$DIST"` rev-spec,
   and the question does not arise.

   **A `$THEIRS_TREE` receipt opens with `[ -n "${THEIRS_TREE:-}" ] || exit 127;`.** Re-verify
   runs on the engine the consumer LAST INSTALLED, so until the consumer pulls the release that
   ships `$THEIRS_TREE` — and on that pull itself under `SELF-UPDATE-DEFER`, an un-synced step 2,
   or a failed step-2 push — the running engine does not export it: unguarded, the receipt reads `/…`, exits non-zero, and that
   engine scores it `CLOSE-CANDIDATE`. `exit 127` is the "subject renamed or deleted" status every
   shipped engine already turns into `NEEDS-REVIEW`, so the guard degrades the receipt to a review
   instead of a false close.

   An entry with NO `verify:` line gets no receipt verdict and is left to hand-review; only a
   `NAMED-UPSTREAM` row can reach it, and it re-appears every pull until the entry is closed by
   annotation. The convention is opt-in and the ledger stays prose. The line is one of
   `theirs_lacks <core-path> "<substr>"` (innovation upstream lacks),
   `theirs_has <core-path> "<substr>"` (defect present upstream), `sh <one-liner>`
   (exit 0 = still reproduces), or `manual`. A `theirs_*` line MAY carry more than one quoted
   substring; all must match. **The substring is literal and has no escape mechanism**: write
   backticks and quotes bare inside the double quotes. A substring carrying a backslash is
   refused as `NEEDS-REVIEW`, never searched for — a markdown-escaped backtick is otherwise
   found at neither ref and the entry reads vacuous or still-live forever. Text that genuinely
   contains a backslash is anchored on a backslash-free neighbour or written as `sh`. Rendered
   into the step-5 report, so a CLOSE-CANDIDATE cannot be silently dropped.

4. **Semantic per-block classify — the `WORK classify <core path>` rows.** A CLASSIFY file whose
   only consumer delta is its declared setup values merges by script (a `DECIDE setup-site-merge
   <path> script` row) and needs no agent. For every `WORK classify` row, dispatch ONE generic
   agent per file (batch trivial single-block diffs) with `.claude/skills/ai-dlc-update/classify-block.md` as the
   prompt. Block granularity = per-file + per-numbered-item (rule / `###` section / check). Each
   agent computes the file's own base/theirs/ours three-way with git and returns DATA (bucket
   tallies + only the conflict/flag details), never echoed file content. Write each file's
   returned blocks into the report OUTSIDE the generated region, under a `FILE: <core path>` line.
   A block in `bucket: conflict`, or with a `confirmation_kind`, is yours: take what you recommend at once, name the side in its
   `action:` (`take-theirs`, `keep-ours` or `blend`) and the reason in its `note:`. `pull finish`
   records it as a `DECIDE classify-conflict`, `DECIDE blend` or `DECIDE judgment` row. A full run records each script-applied setup-site merge as a
   `setup-site-merge` decisions row, printed as `DECIDE setup-site-merge <path> merged` and rendered in the PR
   body; `dry-run` lists each as `DECIDE setup-site-merge <path> script`.

   **Every ours/theirs claim is DERIVED, never recalled.** Take each side from the report's
   **Semantic worklist orientation** block, which labels both sides and shows their exclusive
   lines; where a side is truncated, run the `full:` diff command it prints. A
   `DETECTOR-REFUSED  orientation …` line means that sample was never computed, not that the side
   is empty: derive that file's sides yourself.

5. **The report — the `dry-run` invocation only.** Run
   `scripts/ai-dlc/go/ai-dlc-update pull dry-run <base> <theirs>`. It renders the region into
   `_bmad-output/ai-dlc-update/reconcile-report.md` once, verifies it, records the verified
   region at `<consumer git-dir>/ai-dlc-approved-region`, and prints the `HARD`, `WORK classify`
   and `DECIDE` rows. Relay those rows and the report path to the operator, and END THE RUN. Do
   not classify, branch, write, re-stamp, commit, push or ask; never follow a dry run with an
   approval question. The report is a fixed filename: within one pull (one resolved base and
   theirs pair) each run replaces only its region and keeps the prose around it; a run for another
   pull restarts the report, sets the old one aside at `<run dir>/report.previous.md` and prints
   `NOTE report-restarted <old pair> -> <new pair>`, which deliver's PR body relays.

   **A `dry-run` invocation never writes, and nothing said during it authorizes a write.** An operator
   who resolves a conflict or asks for a specific fix while reading a dry run is giving an
   answer for the full run, not an instruction to edit a file now. Say "recorded — will apply
   on the full run", and touch nothing: every write happens on step 6's branch, inside a
   full-run invocation. When unsure whether `dry-run` was given, treat it as PRESENT.

6. **Isolate — branch before ANY write (full run only, MANDATORY).** The reconcile
   MUST NOT mutate the consumer's live branch in place. Before the first write
   in step 7:
   - Shell to git in the consumer tree. If it is not a git repo, STOP and tell
     the operator (no safe isolation possible).
   - If the working tree has uncommitted changes that would tangle the reconcile
     diff, STOP and report — let the operator stash/commit first. (A dirty tree
     unrelated to the rulebook may be fine; when in doubt, stop.)
   - If `git status` says that a merge, a cherry-pick, a revert, a rebase or a `git am` is in progress, ask the
     operator whether to finish it or abort it, and do that before the branch is made; without an answer, STOP and
     report. Before you ask, name what an abort takes back: what is staged, what the operation has changed on the
     disk, and the commits it has already made here; for a rebase, every uncommitted change to a tracked file, whoever
     made it. Before an abort, copy each file that `git status --porcelain --untracked-files=no` lists out of the
     project, and its staged version too when that differs (`git show :<path>`), and tell the operator where they are.
     When `git status` says `Cherry-pick currently in progress` or `Revert currently in progress` and names no commit,
     it is a series that was not ended: do not abort it. Ask whether it is left over from earlier, and on a yes run
     `git cherry-pick --quit`, for reverts too; when the operator wants what is left of it, finish it.
     When commits of the operation are still on the branch afterwards, tell the operator, and go on with the checks
     below. Never make the branch while one is open.
   - Re-confirm the step-1 git preflight still holds: the branch is in sync with
     its upstream. **Do not push here, ever.** Time may have passed since the
     dry-run, and a push rejected because the remote advanced leaves the local
     upstream ref stale, so the unfetched counts read ahead-only when the branch is
     diverged. **Fetch first**: `git fetch <remote>` for the remote the upstream
     names, then recompute the ahead/behind counts with step 1's detect commands.
     An upstream-less branch has nothing to fetch and is refused below as
     upstream-less; a fetch that fails STOPs the full run with the fetch error. If the
     branch is not in sync with its upstream — ahead, behind, diverged or
     upstream-less — or step 1 or step 2 left it UN-SYNCED on this invocation, **STOP
     the full run** and report the ahead/behind counts and the remedy: the push step 1
     names for ahead-only or upstream-less, `git pull`/rebase for behind or
     diverged; then re-invoke. This is the ONE place a failed step-1
     push refuses anything. A consumer with no remote configured has no upstream
     to match and is not refused here, exactly as step 1 lets it proceed. The
     reconcile branch cut here must sit on a base that matches `origin`.
   - `scripts/ai-dlc/go/ai-dlc-update pull apply` cuts `ai-dlc-update/<theirs-version>-reconcile-<ts>` off the current
     branch before its first write (a resolution round already on that branch stays on it).
     ALL step-7 writes land there, so the operator reviews a clean diff / opens a PR — never
     a silently-mutated working branch. Run the checks above BEFORE the apply.
   This is a hard requirement, symmetric with the pipeline's own branch-per-unit
   discipline; the `_divergence/` archive (step 9) is a backstop, not a
   substitute for the branch.

   When step 6 refuses a full run, whether for the dirty tree or the re-confirm, run `scripts/ai-dlc/go/ai-dlc-update pull dry-run <base> <theirs>` for the report, relay it with the refusal, and end.
7. **Apply — reached ONLY on a full-run invocation (not `dry-run`), after the step-6 checks.** Run
   ONE `scripts/ai-dlc/go/ai-dlc-update pull apply [--carried-machinery-slice] <base> <theirs>`. In order, it renders the
   region once, records the approved region, prints every `HARD` row and exits 1 before
   any write if there is one (`PENDING apply hard`), cuts the step-6 branch, applies every MECHANICAL
   resolution, then prints the `WORK classify` and `DECIDE` rows and writes the decisions record. It never writes the stamp: the
   stamp still reads `<base>` after it and the in-flight marker stays. Work what it hands back,
   then run `scripts/ai-dlc/go/ai-dlc-update pull finish` with the same arguments and flag, `<base>` included (the
   `NEXT` line prints that command).

   The settings-provisioning check runs in every full run, after the first `pull apply` exits 0
   and before `pull deliver`:
   `scripts/ai-dlc/go/ai-dlc-update settings check --base <base> --theirs <theirs>`.
   On exit 2 none of its lines counts: report its message and clear the cause.
   A `model_window_needed=yes` line is a MODEL decision: record it as a decisions row quoting
   its `ask:` lines, so the PR body carries them to the operator (the reconcile never writes
   `env`). A `suite_admission_probe=none` line is likewise a MODEL decision: record it as a
   decisions row quoting its `optional:` lines verbatim, an optional setting the operator may add
   themselves (never required, never written by the reconcile). Record each `enabledPlugins:` line
   it prints as a decisions row (kind `settings-relay`, evidence the line), as for `model_window_needed`:
   the project's context-mode enable will be retired and every user needs the user-level install.
   Record every `settings-merge: replaced` line the same way: a role value equal to the
   prior template's value will be overwritten with the new template's.
   A `dry-run` invocation shows these lines and records nothing.

   **Four refusals stop `pull apply` before its first write (exit 1).** `REFUSED
   apply-midway`: an operation of git is in progress. When `.claude/.ai-dlc-applying` does not stand in this checkout, go through step 6 again from its start, then run the printed apply. When it stands, do as `REFUSED deliver-midway` says, with the printed apply in place of the deliver. This refusal does not say whether files are staged: when `git status --porcelain --untracked-files=no` prints a line whose first column is not blank or whose second is `A`, `R` or `C`, take the case for staged files there, with `git reset -q -- :/` as the printed reset; otherwise take the other case. `REFUSED
   apply-go-tree-conflict rc=1`: the project edited a file of the engine; the rows before it name each file and its
   remedy. `REFUSED
   apply-pull-writes-moved`, on a retry of the same `<theirs>` off an `ai-dlc-update/*` branch after
   an apply that wrote, follows one `NOTE pull-writes-moved <path> recorded <blob> now <blob>` per file the pull wrote
   whose content changed since its last driver step: do for each file what its `NOTE` row calls for (a pipeline-state file the rows do not name is never reverted). `recorded none`: the pull did not write
   it; put it aside with `git --literal-pathspecs stash push -u -- <path>`. A blob: copy the file out of the project, and undo the edit by hand until
   `git hash-object --no-filters <path>` prints that blob. `recorded -`: the pull took the file away; move yours out of the project. Then re-run `pull apply`. Redo an edit the pull made and run `pull finish` after that apply's
   `NEXT` line; re-apply your own edit after the PR merges.
   (`pull finish` on this unfinished apply ends `finish-unapplied`; `pull merge` absorbs every moved path; `pull record` is deliver's remedy and refuses while `.claude/.ai-dlc-applying` exists.)
   A retry before any apply of this pull wrote (step-7 remedies such as a re-adoption stamp after
   `pull merge`) is not refused: the first `pull apply` that writes (or a later `pull merge`)
   re-records each recorded path that moved, with a `NOTE pull-writes-absorbed <path> ... by <step>` line and a row deliver discloses. `REFUSED apply-pull-unfinished`, on a new `<theirs>`, follows one
   `NOTE pull-writes-unfinished <path> theirs <sha>` per file another pull wrote and left
   uncommitted at its written content: finish and deliver that pull with its own `<theirs>`, or
   discard its writes to those files yourself, then re-run apply. With no such `NOTE` row, do what
   the stderr line says. Either the marker `.claude/.ai-dlc-applying` of another release's pull stands: finish that pull,
   or give it up by putting back every file it wrote, `.claude/.ai-dlc-version` too, and removing the marker. Or the project is on the branch of an
   update that was not delivered: end that update, or change to the branch your work goes to, then run apply again. `NOTE pull-writes-unrecorded`
   (a pull begun under an engine that kept no record of its writes) refuses nothing.

   **`pull apply` prints `APPLY-STARTED pid=<n>` first, and `apply`, `finish`, `merge`, `deliver` (for its whole run, the push included) and `record` hold one lock.**
   `REFUSED apply-running pid=<n> lock=<dir> rc=1` means that pid is still running one of them: wait for it,
   never start a second. A lock whose pid is dead or was reused is taken over.

   **`pull dry-run` and `pull apply` refuse before any write (exit 1) on the stamp.**
   `REFUSED dry-run-already-applied` and `REFUSED apply-already-applied`: the stamp's `commit:` is
   this `<theirs>`. On a `dry-run` invocation, report the line and STOP. On a full run, with `<base>` the one this pull
   was applied from, never `<theirs>` (the refusal prints it in its `pull deliver`, or names the `git show` command whose `commit` line holds it; when it prints only a `pull finish`, run that as
   printed, and when it exits 0 run the same `pull apply` again, which is refused again and then names the base; until then the `base:` line of `.claude/.ai-dlc-applying` holds it):
   1. When `<git-dir>/ai-dlc-pull/pull-writes.delivered` names `<theirs>`, the update is committed.
      When the project is on no `ai-dlc-update/*` branch, report the line and STOP. Look the pull request up with
      `gh pr list --head <update branch> --state all --json number,state,headRefOid`. Of several, take the open one; with none open, the merged one.
      When the merged one's `headRefOid` is not `git rev-parse HEAD`, or when there are pull requests and every one was closed without a merge, STOP and report it, although the refusal names `pull deliver`. When it is
      merged, only step 8's RETURN PROCEDURE is left, and a new pull needs a newer `<theirs>`. When it is open and its `headRefOid` equals
      `git rev-parse HEAD`, go on with step 8's merge. Otherwise run
      `scripts/ai-dlc/go/ai-dlc-update pull deliver <base> <theirs>` again: it goes on from the commit.
   2. When that file does not name `<theirs>`, run the `pull finish` the refusal prints, if it prints one, as printed. When it exits 0, or none is
      printed, run `scripts/ai-dlc/go/ai-dlc-update pull deliver <base> <theirs>`.
   3. When that finish prints a `REFUSED` other than `apply-running`, STOP and report it; never remove the marker. When it ends `PENDING`, do what its rows
      say, as printed, and run the same finish again. Where a row names another way beside `pull apply`, take that way. Do a row whose only
      way is `pull apply` before the others: it says first how the stamp is put back, and that apply is refused until it is. Give each
      apply and finish `--carried-machinery-slice` if the pull was applied with it. Then deliver as in 2. When a row comes back after you
      did what it says, STOP and report it.

   `REFUSED dry-run-base-stale` and
   `REFUSED apply-base-stale`: `<base>` is not the stamp's commit. Run the command the refusal prints, which
   names the stamp's commit as `<base>`. `REFUSED dry-run-theirs-not-newer` and
   `REFUSED apply-theirs-not-newer`: `<theirs>` is not a release after the stamp's. On a `dry-run` invocation run the printed command
   only when it is `pull resolve`; when it is `pull apply`, report the line and STOP. On a full run, do step 2 and the
   step-6 checks for the printed pair before a printed `pull apply`. When it says there is nothing to pull, STOP and
   report that.

   **On `PENDING apply hard`, nothing was written.** For each `HARD` row, resolve it as the row says and, for an
   override or a layer entry, by `.claude/skills/ai-dlc-update/adjudication-loop.md`
   — a `HARD-*` row is a condition the tool cannot DECIDE, so the write waits for its
   resolution, never for a guess — and record your disposition as a decisions row with its
   evidence (a `HARD-LAYER-ADJUDICATION-MISSING` [LC-A1] row's disposition is its register line: append no decisions row for it; every other `HARD` code keeps its row). Then run `pull apply` again with the same arguments: each resolution round
   is exactly one more render. A HARD row you resolved by a `readopt` stamp or a register
   record no longer renders.

   **Override merges go ONLY through `scripts/ai-dlc/go/ai-dlc-update pull merge <base> <theirs> <override>`.** A clean merge prints
   `DECIDE override-drift <rel> merged` and is recorded; a CONFLICT leaves markers in the body and
   prints `DECIDE conflict-hunk <rel> pending` (exit 1, `PENDING merge conflict`): settle each hunk at once by the side, or the
   blend, that you recommend, write it into the body, take the marks out, and stamp the override as its `HARD` row says. The
   finish records which side stands. Never hand-edit a body that the merge can produce.
   An override whose shadowed section is, at `<theirs>`, a load-pointer stub (a section carrying
   the `READ AND FOLLOW rule-bodies/rule-N.md` sentence) is never merged: `pull merge` prints a
   `REFUSED … OVERRIDE-SHADOWS-POINTER-STUB` row with its remedy, records no decision and
   exits 1 (`PENDING merge pointer-stub`), and the `readopt` and `reaffirm` stamps refuse on it while `shadows:` names the
   stub. Do what the row says.

   **`HARD-UNREGISTERED-CORE-DRIFT` is registered ONLY through
   `scripts/ai-dlc/go/ai-dlc-update pull register-drift <base> <theirs> <core-rel-path>`.** Exit 0 means registered, 1 a
   refusal about the project, 2 that it could not tell. On exit 0
   the override, extension and reverted core file it wrote are delivered by this pull, including
   after `<theirs>` moves before the next `pull apply`. Then write the override's `reason:`
   line and record the disposition as a decisions row.

   **The rows the apply hands back, by class** (each detail field is authoritative about its
   remedy; the driver prints a `semantic-merge` row as `WORK classify <core path>`, a `deletion` or `kept-copy` row as the `DECIDE` row of the file that stays, and
   every other `WORKLIST` and `DECISION` row as a `DECIDE <kind> <path> pending`
   row. Every row, the `NOTE` and `RESOLVED` rows too, stands with its detail in `apply.out`, in the directory the `PULL run=` line of the apply names. The rows of a finish
   stand in `finish.out`, in the newest `run-*` directory below `<git-dir>/ai-dlc-pull/` that holds one: read it after
   every finish that printed no `REFUSED`, exit 0 included; of its `finish-label-owed` rows a finish that goes through prints only the first on stderr, and the number of the others). **Add `--carried-machinery-slice` — first, before `<base> <theirs>` — to
   `pull apply` and `pull finish` if and only if step 2 deferred its self-update and handed
   this run the machinery slice**; that is what advances the
   stamp's `skill_version`/`skill_commit` beside `version`/`commit` (see the re-stamp bullet at
   the end of this step).
   - `RESOLVED …` — already done, no operator step: pure applies (core overwritten from theirs),
     new-role arrivals (a new role file states no model or effort, so there is nothing to fill: its model and effort come from its `aiDlcRoles` entry), **known-drift refiles**
     (`provenance-block.json` `known_skills` → `extensions/known-skills.json`, core reverted — the
     "migrate the drift" chore, automated), catalog relabels, **setup-sited merges**
     (`setup-site-merge`: a setup-sited file whose only consumer delta is its declared setup
     values, merged with `git merge-file` and checked against theirs outside its spans), and the
     version re-stamp, which is a row of `pull finish` and never of `pull apply`.
   - `WORKLIST …` — the only things left for YOU. Work EVERY row, whatever its kind: each one
     names concrete work in its own detail field, and the re-stamp is withheld until all of them
     are disposed. `semantic-merge` is a BOTH-CHANGED 3-way PROSE merge per `classify-block.md`,
     and `override-readopt` is worked with the loop below; the rest state their own remedy.
     There is no list of kinds to compare a row against.
   - `DECISION …` — a call the apply could not make on its own: an unknown drift's
     refile-vs-revert (of a file that setup filled values into, a revert deletes the values too: do it as the row says), a deletion, a token with no default. Decide each and record it as a
     decisions row. A deletion the program could not prove safe is not made: the file stays, and
     `DECIDE delete-consumer-modified <path> kept` says so.
   - A row whose detail begins `<i>/<n> ATOMIC` is one step of an ORDERED SEQUENCE. Do every step of that
     subject in the printed order and commit them together: never reorder them, never land one without the
     others, and never treat the last step as the whole item.
   - `NOTE detector-refused <name>` on stdout — that detector's rows are not in the report, so its section is
     **NOT a finding of "none"**. Clear the cause and run the same command again; never dispose of it as
     "no drift".
   - `NOTE …` — never withholds the stamp, and is not counted with the handed-back rows. Read
     every `NOTE` row of an apply BEFORE you work that run's `WORKLIST` rows: a `NOTE`
     can cancel or subsume a `WORKLIST` row on the same path (`override-readopt-subsumed` against
     `override-readopt`; `extension-retire` or `extension-contradicts-core` against
     `extension-title-match`). Where a `NOTE`'s detail prescribes an act, do it in this pull as
     owed work, even though the stamp did not wait for it. Relay EVERY `NOTE` row of every
     apply and finish of this pull, re-runs included, to the operator in the PR body
     (step 8): give each kind once, with its row count and paths, and quote the full detail only
     for a row whose detail, or this step, prescribes an act, saying whether that act was done.
     `derivation-unassessable` is one such row: this step has you adjudicate each one by hand and
     relay each one in full (`derivation-placeholder-ignored` is script-decided and needs no model row).
     There is no list of kinds to compare a row against.

   **The apply runs the derivation differential and records what it finds; you do not run it for
   the record.** A derivation this pull broke is RECORDED OWED in
   `_bmad-output/ai-dlc-update/owed-derivations.tsv` and drawn as a `WORKLIST artifact-derivations`
   row; a refused measurement is a `DECISION artifact-derivations-differential` row. The apply
   mints the reconcile log's name once per pull and prints it as a `NOTE reconcile-log-name` row;
   write your log at exactly that path. Each `NOTE derivation-unassessable` row is a derivation the
   validator refused on either side: adjudicate it by hand, record it as a decisions row, and relay
   it IN FULL in the PR body. A placeholder fence in a git-ignored, untracked file is script-decided
   (`NOTE derivation-placeholder-ignored`, its decisions row written by the script): it needs no model row. To close an owed row, append `REPOINTED<TAB><old file:line><TAB><new
   file:line><TAB>$ <new command>` to the record; the reader re-derives it on every read.
   Never write or edit a `SHIFTED` row by hand; correct any line number that the prose beside such a fence states.

   Re-recording the fence in place, with the sentence it supports, also closes an owed row. Until the
   fence or its REPOINTED target reproduces, an open row in the current sprint or a living document
   makes Check 37 deny every planning gate. A `NOTE derivation-line-shift` row counts the fences of
   which only the line numbers moved: they are `SHIFTED` rows in the record and are not owed.

   Do NOT re-do a `RESOLVED` row by hand. Work the `WORKLIST` and `DECISION` rows, and every
   `NOTE` row as the NOTE bullet above says. **The adjudication loop for `HARD-*` and
   `override-readopt` rows** — build the evidence with
   `scripts/ai-dlc/go/ai-dlc-update apply readopt --theirs <theirs> <override>`, decide retire / readopt / reaffirm in one sentence, do it,
   stamp it, re-check — is in `.claude/skills/ai-dlc-update/adjudication-loop.md`; the
   per-bucket actions (`UPSTREAM-DELETED`, `ORPHANED-RELOCATED`, setup-token substitution,
   `TEMPLATE-PROSE-MERGE`) and the flagged-block checkpoint are in
   `.claude/skills/ai-dlc-update/bucket-actions.md`. Read each when a row needs it: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. You do the surgery; the decision is
   recorded, never asked.

   `WORKLIST pre-gate-repair <path>:<line> <header>` rows (and any `SKIP pre-gate-repair <reason>`
   line) come from `pull finish`: each names an escalation entry with no Status line or an out-of-vocabulary
   Status token, and its decisions row names the remedy. List them in the PR
   body, which the script already does; they never block and never withhold the stamp.

   - `TEMPLATE-JSON-MERGE` (from the template pre-classification, and the apply's
     `WORKLIST template-json-merge` row) → run the settings merge command the row prints, as printed, then `pull finish`; `pull record` answers only after the finish. Never
     hand-merge the template into the settings file. To decline a fill for good, set it in the settings file: a role
     key at another value, a plugin at `false`, `bashOutputMaxChars` at a number. To leave the file as it is for this
     pull, delete its own `template:` line in `.claude/.ai-dlc-applying` AND lower the number on the `template-hashes:`
     line by one. ai-dlc hook blocks, and template role or `aiDlcModels` keys the consumer deleted, are always restored. A
     `WORKLIST finish-template-json-unmerged` row: do what its detail says.

   **RUN THE POST-WRITE GATES THROUGH ONE COMMAND, AND READ ITS VERDICT LINES.** The five gates (leftover tokens, setup-site drift, hook registration, taught
   schema, and the hard blockers after the write) are run together after the last write, unpiped:

   ```
   scripts/ai-dlc/go/ai-dlc-update apply gates --base <base> --theirs <theirs>
   ```

   It prints one line per gate — `GATE <name> PASS|FAIL|UNDECIDED rc=<n|none>` — with that gate's own rows under it,
   each opening with four blanks and `| `, then one summary:
   `POST-WRITE-GATES PASS|FAIL|UNDECIDED gates=<n>/5 pass=<n> fail=<n> undecided=<n>`. Exit 0 only when every gate
   passed, 1 when one failed, 2 when one is undecided (2 wins). Read the rows under each line that is not PASS and do
   what they say. The `hard-blockers` line also carries `hard=<n> refused=<n> degenerate=<n>`: `hard` counts the HARD rows still
   standing, shown under the line even when it reads PASS, and each must be one the operator accepted per path before apply.

   **A gate whose exit code was not observed is UNDECIDED, and UNDECIDED is never a pass.**

   **THE STAMP IS WITHHELD WHILE ANY ROW IS OUTSTANDING, AND `pull finish` IS HOW YOU ADVANCE
   IT. THIS IS A REQUIRED STEP ON EVERY PULL, NOT A RECOVERY PATH.** The apply never
   stamps: it leaves the stamp at `<base>` and
   `.claude/.ai-dlc-applying` in place, so
   `pull deliver` refuses `deliver-pull-unfinished`. An apply that wrote prints a `NEXT` line naming the finish,
   whether or not it handed rows back. From the apply until the delivery, delete, move or clean up nothing under `_bmad-output/`,
   the pull's report there above all, but what a step of this skill or a printed row orders. When every row is disposed, run
   `scripts/ai-dlc/go/ai-dlc-update pull finish [--carried-machinery-slice] <base> <theirs>` with
   the `<base>` the apply was given. It first reads your blocks (`REFUSED finish-side-unnamed` names each one that does not say which
   side its file takes: decide it, write its `action:` and `note:`, and run the finish again),
   then checks the tree and does the stamp and the marker clear; it writes no core file. A `DECIDE
   <kind> <path> withheld` row (exit 1, `PENDING finish withheld`) is a check the finish failed: dispose of it and run `finish`
   again, except a `finish-base-unverified` row that says what is left is to deliver: that
   one is delivered, not re-finished (the stamp-already-written passage below), and one that says
   core files are missing is delivered only after the `finish-declared-missing` rows below it are done: restore each
   missing file, name it with `scripts/ai-dlc/go/ai-dlc-update pull record <base> <theirs> -- <path>`, then deliver. A `DECIDE <kind> <path> advisory` row (hook registration, transient ignore, agent
   definitions, taught schema) is printed after the stamp and never holds it or the marker: do its
   work before deliver. For the agent-definitions row that work is `scripts/ai-dlc/go/ai-dlc sync agents`,
   and where the project's `.githooks/pre-push` is enabled a push with the definitions still not
   current fails on its agent-definitions step. Every row the
   finish prints states its own remedy. When that remedy is `pull apply`, run it as printed, then the finish; when the stamp already names `<theirs>`, that apply is
   refused: do step 3 of the `apply-already-applied` list above instead.
   Act on these four rows so:
   - `finish-not-applied` — no apply of `<theirs>` is recorded here. Run the `pull apply` and then the
     `pull finish` the row prints.
   - `finish-theirs-not-newer` — `<theirs>` is not a release after the stamp's. Run the command the row prints,
     and before a printed `pull apply` do step 2 and the step-6 checks for its pair; when it says there is nothing to
     pull, STOP and report that.
   - `finish-deletion-owed <path>` — the operator answered an earlier engine's question that this file goes, and it still stands. Do what
     the row says, then run the finish again: the row prints a command that deletes the file, or says to move the
     file out of the project. Never delete a file whose row prints no such command.
   - `finish-conflict-marks <path>` — a file this pull merged holds the marks of a conflict. Settle each now by what you
     recommend, take the marks out, and run the finish again. `pull deliver` refuses such a file as `deliver-not-whole`.

   `scripts/ai-dlc/go/ai-dlc sync agents` first copies a project's own file at a role's name into
   `.claude/agents-replaced/` and prints the copy's name. Tell the operator.

   - Re-stamp the rulebook base: set `version`/`commit` = `<theirs-version>` /
     `<theirs-sha>`, **preserving `skill_version`/`skill_commit`/`installed_at`/
     `upstream`** (rewrite the whole stamp in schema — never collapse it to the
     legacy single line, which would drop the skill version and upstream URL).
     **The finish does this; you do not edit the stamp.**

     **THE ONE EXCEPTION, AND IT IS A FLAG RATHER THAN A JUDGEMENT CALL.** If step 2
     reported `SELF-UPDATE-DEFER`/`SELF-UPDATE-UNDECIDED` and handed its machinery
     slice to this apply, then this run DID install machinery, and the skill pair
     must advance with the rulebook pair — pass `--carried-machinery-slice` to
     `pull apply` and `pull finish`, and the finish writes
     all four.
     Withholding still applies to BOTH pairs or neither. A stale `skill_commit` makes every
     machinery file this apply wrote read as consumer drift on the next pull.

     **`pull finish` stamps whenever its checks pass — INCLUDING an empty reconcile** (an apply that
     ran and applied zero rulebook blocks, e.g. a self-update-only pull): the `apply` run then hands back
     nothing and prints its `NEXT` line, the finish is a stamp-only bump checked against
     that `<base>`, and the log records "already current, stamp advanced <base> → <theirs>."

     **When the stamp already reads `<theirs>`** (a `pull finish` run again with the old `<base>` after a
     finish that stamped, or a tree that an earlier engine's apply stamped), the marker is gone and the finish
     withholds (exit 1) with
     `finish-base-unverified`. When the stamp's `commit:` is `<theirs>`, the marker is absent and
     the command names a `<base>` whose `core/` tree differs from the stamp's, and no declared core file is missing, the row says what is left is to deliver: deliver, and do not re-run `pull finish`
     with that commit as `<base>` (a base typed as theirs verifies nothing). Record the pull in
     the reconcile log as an unchecked finish. Any other stamp without the marker: the finish answers
     `finish-not-applied` and prints the `pull apply` and the `pull finish` to run; run those two. When it
     answers `finish-theirs-not-newer`, do what that row's bullet above says. Any other stamp with the marker:
     run the `pull finish` the `finish-base-unverified` row prints. When the row says instead that
     core files are missing: do what each `finish-declared-missing` row says before you
     deliver. For a missing file, restore it as its row says (the row is in
     `finish.out` in the run directory; `pull finish` prints that path on stderr, after the number of
     declared files missing), run `scripts/ai-dlc/go/ai-dlc-update pull record <base> <theirs> -- <path>`, then deliver.

   - **YOU write `_bmad-output/ai-dlc-update/reconcile-log-<ts>.md`, and the apply does NOT.** When the apply drew a `NOTE reconcile-log-name` row, `<ts>` is the stamp in that row's path: write the log at exactly that path, because the owed-derivations record's field 7 names it.
     Write it LAST, after the post-apply re-runs, because it records them. It carries the gates
     before the first write, the apply manifest, the stamp transition, the post-apply re-runs on
     their own bases, the validator outcomes, the ledger decisions, and what was deliberately not
     done.

### Mask/reinject transform (setup-substitution sites)

Lives in `.claude/skills/ai-dlc-update/mask-reinject.md`. Read it when `apply` hands back a `semantic-merge` row for a file that `.claude/skills/ai-dlc-update/setup-sites.md` says carries a setup site: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction.

**Probe the installed BMAD before Deliver (step 7z).** `pull deliver` runs
the BMAD invocation check itself when the consumer's
`_bmad/_config/manifest.yaml` differs from the digest recorded at the last validated pull
(`_bmad-output/ai-dlc-update/bmad-manifest-digest`). A failed check refuses with
`deliver-bmad-invocations` and nothing is committed or pushed: read the `FAIL:` lines on
stderr, take the remedy `npx bmad-method install` (or revert the BMAD change), commit the
resulting `_bmad/` rewrites with the pull, and re-run deliver. No recorded digest: the FAIL
lines and remedy print to stderr as a report, never a block. A check that could not run
(exit 2): a SKIP NOTE, never a block, and no record is written.

When `deliver` prints `NOTE bmad-probe unchanged`, still run
`scripts/ai-dlc/go/ai-dlc check bmad-invocations` from the consumer root: the rulebook just applied
may invoke a skill the unchanged install lacks. Report exit 1 `FAIL:` lines as delivery findings
(the floor, remedy `npx bmad-method install`) and exit 2 as SKIP; this run never blocks.

   **Deliver through the driver.** Step 8's commit, push and PR are one
   `scripts/ai-dlc/go/ai-dlc-update pull deliver <base> <theirs>`, run after `finish` exits 0 and
   after the ledger work step 8 gives you. It runs on the `ai-dlc-update/*` branch only, commits
   only the pull's own writes (step 8's Commit bullet), pushes so the consumer's pre-push runs, and
   opens the PR against the branch the reflog says this one was cut from, with a rendered
   body, bounded in bytes and checked before the push: the decisions record, the reconcile region
   and, where it differs, the dry-run region. An open PR for the branch (the step asks `gh pr list --head <branch> --state all` and takes the open and the merged ones) is edited by number, never
   created twice. Its refusals `deliver-gh-pr-lookup` (exit 2: the lookup failed; it runs only when an origin exists; the origin must be a GitHub remote `gh` can resolve and authenticate against: fix that and re-run deliver), `deliver-gh-pr-multiple` (more than one open PR) and
   `deliver-cut-from-skill-branch` come before any write; `deliver-pr-body` (exit 2) and `deliver-pr-body-oversize` come before the commit, or after it for a note that the commit brought, and say which; `deliver-index-reset` (exit 2), `deliver-no-remote` and `deliver-no-commit` (the branch it was cut from holds every commit of this one, or its pull request is merged: STOP and report it) come
   after the commit; a gh edit or create that fails after the push is `DECIDE pr-failed <file>` (exit 1, `PENDING deliver pr-failed`, not a refusal).
   `REFUSED deliver-pull-writes-moved` follows one `NOTE pull-writes-moved <path> recorded <blob>
   now <blob>` per file the pull wrote whose content changed after its last driver step (`pull
   apply`, `finish` or `merge`): your own edit since then, or a step-7 merge made after the last
   driver run. A tracked file the record never named, clean when the pull began and edited since
   (a file a WORKLIST row sent you to, such as `.gitignore` or `.claude/settings.json`), reads
   `recorded none`; take your own edits out of each named file first, as the refusal says for what its `NOTE` row records, and make them again after the PR merges. A change the pull sent you to make is not your own edit: leave it in the file, and staged if it is. Never stash or commit your edit to a file whose row records a blob: that takes the pull's own change along. A pipeline-state file the rows do not name is never reverted. When an operation was aborted since the last
   driver run, first bring back the files that the abort took, as `REFUSED deliver-midway` says. Then run ONE
   `scripts/ai-dlc/go/ai-dlc-update pull record <base> <theirs> -- <path>...` naming every file the pull wrote (a file a row sent you to edit, or a step-7 merge) so the record takes them; then re-run deliver. `record` rewrites that record and nothing
   else, and prints `NOTE pull-writes-recorded <n> <theirs>`; deliver discloses each re-recorded
   path as `NOTE pull-writes-rerecorded <path>` in the commit message and the PR body, naming the
   step that re-recorded it: `record`, or the `apply`, `finish` or `merge` that absorbed it (its
   `NOTE pull-writes-absorbed`), and saying the file "changed between driver steps (a WORKLIST or
   step-7 edit, or yours); that change is now in this commit", or that "nothing of it is in this commit" when the commit takes no change
   of it, as for a missing file restored to its committed content. A hard-remedies record the pull read as invalid is disclosed per recorded path as `NOTE hard-remedies-dropped <path> <reason>`, the reason one of `non-machinery-diff`, `not-descendant`, `empty-head`, `unknown-header` or `classifier-unavailable`, in the commit message and the PR body; a damaged record is exit 2 naming the file. `record` refuses
   `REFUSED record-path-unnamed rc=1` (one `NOTE pull-writes-moved` per path first) while a recorded
   path whose content moved is not named after `--`, or while a file deliver would refuse as
   `unrecorded` (below) is not named, `REFUSED record-pull-unfinished
   rc=1` while the in-flight marker `.ai-dlc-applying` exists and `REFUSED record-no-record rc=1`
   when no record names this `<theirs>`. A delivered pull writes
   `<git-dir>/ai-dlc-pull/pull-writes.delivered`, and the next `<theirs>`'s unfinished check skips a
   record whose `<theirs>` it names; writing a new record of the pull's writes (`finish`, `merge`,
   `record`, or an `apply` that writes) removes that file. An `apply` that stops at its `HARD`
   rows (or refuses) before writing leaves no record, so the file stays. An `apply` for a delivered `<theirs>` that the checkout does not carry (the stamp is below it) prints `NOTE
   pull-delivered-retry`, drops the old record, takes a fresh snapshot and goes on. At that note, however the run ends, and before any answer or finish:
   1. Look for a branch that still holds the committed update: one of `git branch --list 'ai-dlc-update/*'` whose
      `scripts/ai-dlc/go/ai-dlc-update stamp show <branch>` prints a `commit:` line that names `<theirs>` by its first characters (exit 1: that branch holds no stamp, so it is not the one; exit 2: read its stderr line and STOP). Run
      `gh pr list --head <branch> --state all --json number,state,headRefOid` for it. Of several, take the open one; with none open, the merged one. When there
      is no such branch, or its pull request is merged and its `headRefOid` equals `git rev-parse <branch>`, go on with this pull.
   2. When it is merged at another commit, or every one was closed without a merge, STOP and report it.
   3. Otherwise do not go on here: a second pull request for the same update would follow. Run `git stash push -u`, which puts aside what
      this run wrote together with the project's own uncommitted changes, and right after it keep the stash's commit, `git rev-parse stash@{0}`. When it
      says `No local changes to save`, no stash is of this run: keep none and skip step 4. When
      `git check-ignore .claude/.ai-dlc-applying` prints the path, the stash left that marker in place: run `rm -f -- .claude/.ai-dlc-applying`. Then check that branch out and run
      `scripts/ai-dlc/go/ai-dlc-update pull deliver <base> <theirs>` there, with the `<base>` and `<theirs>` of this apply.
      That deliver may end `REFUSED deliver-committed`; then go on as follows. `<cut-from>` is what `scripts/ai-dlc/go/ai-dlc-update pull cut-from <branch>` prints; when it prints nothing, ask the operator.
      Look the branch's commits over with `git log --stat <cut-from>..HEAD`; when one holds more than the update and a fix that a red push called for, STOP and report it.
      Otherwise push with the command the refusal prints. Then save what `scripts/ai-dlc/go/ai-dlc-update pull pr-body`
      prints to a file outside the project, add below it what stands from `NOTE rows:` on in the message of each commit of the update, the oldest first (`git log -1 --format=%B <commit>`; they are the ones in `git log <cut-from>..HEAD` whose subject begins `chore(ai-dlc-update): reconcile distribution`).
      When the file is then over 60000 bytes, give each kind of NOTE once with its count, but every `NOTE deliver-` line whole, and say that the commit's message holds the rest.
      When the pull request is open, run `gh pr edit <number> --body-file <that file>` and create none. When there is none, run
      `gh pr create --base <cut-from> --head <branch> --title <the subject of the update's commit> --body-file <that file>`. This is the delivery that step 4 waits for.
   4. After the delivery, still on the update's branch, sort what `git -c core.quotePath=false stash show --include-untracked --no-renames --name-only <stash>` lists, `<stash>` being the
      commit kept in 3. Leave out this run's own: `.claude/.ai-dlc-applying` and every file under `_bmad-output/ai-dlc-update/` that the program or you wrote for an update. Never restore one of these.
      - `push-candidate-ledger.md`, its archive and a file of the project's own under `_bmad-output/ai-dlc-update/`: do not restore it. Save the project's change to it outside the project, name it to the operator, and make it again after the pull request merges.
      - A path for which `git --literal-pathspecs status --porcelain --ignored --untracked-files=all -- <path>` prints a line was written again after the stash: do not restore it. Tell the operator that its
        earlier text is in the stash, and join the two only on the operator's word. The next cases are for the other paths.
      - A path that `git -c core.quotePath=false diff --no-renames --name-only <stash>^1...HEAD` does not list is the project's own: `git --literal-pathspecs restore --source=<stash> -- <path>`, or
        `git --literal-pathspecs restore --source=<stash>^3 -- <path>` for one that was untracked. Where the project had staged a version of its own of it (`git -c core.quotePath=false diff --no-renames --name-only <stash>^1 <stash>^2` lists it),
        `git --literal-pathspecs restore --source=<stash>^2 --staged -- <path>` stages that one again and leaves the file on disk as it is.
      - A path that it does list, the update changed too: do not restore it. The project's edit to it is what `git diff <stash>^1 <stash> -- <path>` and
        `git diff HEAD <stash> -- <path>` BOTH show; a change that only one of them shows is the release's. For a path that
        was untracked, it is what `git diff HEAD <stash>^3 -- <path>` shows. Save that edit outside the project, and make it again
        by hand after the pull request merges.

      Bring back nothing but these files before the merge, and start no new edit in this checkout until then. Never pop the stash whole and never drop it: it brings this run's files back too. Tell the operator its commit, what you brought back and which edits wait for the merge.

   `REFUSED deliver-midway` — a merge, a cherry-pick, a revert, a series of them or a `git am` is in progress in the project. Finish or abort it only on the operator's answer.
   When it, or `REFUSED apply-midway` while `.claude/.ai-dlc-applying` stands, says that a series of cherry-picks or reverts is not ended, do not abort it. Ask the operator whether it is left over from earlier: on a yes run the printed `git cherry-pick --quit`, look for commits of it on the branch as below, and run the printed command.
   When the operator wants what is left of it, or gives no answer, change nothing, STOP and report. When it names a rebase, do as `REFUSED deliver-not-on-update-branch` says, and nothing of what follows here. For every other operation:
   Before you ask, look in the branch's log for commits that a `git am`, a cherry-pick or a revert of several has already made here, and show them to the operator: an abort takes them out of the branch too. Before an abort
   keep the commit `git rev-parse HEAD` prints, which holds them, and for a `git am` copy the directory `git rev-parse --git-path rebase-apply` prints out of the project. Copy the changed files out too, as step 6 says before an abort. Tell the operator each.
   When commits of the operation are still on the branch after it was ended, as after an abort that git answers with `Not rewinding` or after a `--quit`, and the branch that this one was cut from does not hold them, the deliver would push them. Unless the operator chose a finish and was told so, show them the commits and ask whether they may go out with the update: on a yes go on, on a no or without an answer change nothing more, STOP and report.
   Note too which files the operation itself changes, from its original commits or patches.
   Such a commit can hold files of the update too, and the abort then takes them off the disk. After the abort and before any other `pull` command, list what went with `git -c core.quotePath=false diff --no-renames --name-only HEAD <kept>`,
   `<kept>` being that commit, and bring back each file that is the update's and that the operation did not change with `git --literal-pathspecs restore --source=<kept> -- <path>`; one that the update removed goes again by the same command.
   Look in that list by name for `.claude/.ai-dlc-version`, for `.claude/settings.json`, and for `.claude/.ai-dlc-applying`, which comes back only when no finish of this update had exited 0.
   For a file that both changed and that is in such a commit, do not make the agreed edit before the abort: make it after, in the copy you saved, and put that in its place. When the abort is refused with `Entry '<path>' not uptodate`,
   nothing was changed: stash that file, also one of the update's, with `git --literal-pathspecs stash push -u -- <path>`, keep the stash's commit, and abort again. Bring such a file of the update back from that stash's commit in place of `<kept>`,
   which holds an older text of it. Leave the operation's own files out, and name to the operator every other file on the list: it is no longer on the disk, and `<kept>` holds it.
   When a deliver after such an abort ends `REFUSED deliver-taken-back`, `REFUSED deliver-pull-writes-moved`, `REFUSED deliver-not-whole` or `REFUSED deliver-unrecorded`, look first whether the list above still names a file of the update that is not on the disk as `<kept>` or its stash holds it,
   or one that the update removed and that is back. A file that both changed and that already has the agreed edit is not such a file. If there is one, bring it back as above and run the deliver again; never run `pull record` or `pull apply` for it. If there is none, the refusal has another cause: do what its own passage says.
   When a `pull finish` after such an abort exits 1, look in the list in the same way before you do what it prints: while a file of the update is missing, bring it back as above and run the finish again; never run a printed `pull apply` or restore for it.
   When none is missing, do what its rows say, as step 7 has it. Run the deliver only when the finish exits 0, or when its `finish-base-unverified` row is one that step 7 says to deliver.
   When `<kept>` is not to hand, find it in `git reflog`: the entry directly below the abort's own, which reads `am --abort` or `reset: moving to <commit>`.
   - It says that files are staged: list them with `git status --porcelain --untracked-files=no` (every line whose first column is not blank or whose second is `A`, `R` or `C`), and show the operator the refusal and the list, with the ones that are the update's. Ask whether to finish it or abort it only when none is the
     update's and the operator wants to keep none, and say that a finish is a commit on the update's branch, which the deliver pushes into the update's pull request. Otherwise never finish it. Save a copy outside the project of each file that both the update and the operation changed,
     show the operator the file and what you would take out of it, and ask whether the operation may be aborted and whether each of those edits may be made. On a no to either, change nothing, STOP and report. On a yes to all, take the steps the refusal
     names, in its order and before the abort: save outside the project each staged version that is not the file on the disk; run the printed `git reset`; stash each file that the operation had changed and none of the update's, with
     `git --literal-pathspecs stash push -u -- <path>`; in a file that both changed and that no commit of the operation holds, make the edit the operator agreed to. Then abort it, bring back what went of the update as above, and run the printed deliver. Tell the operator each stash's commit,
     that a resolution already made is in it, each file that both changed with its copy, and to begin the operation again after the delivery, on the branch it was meant for.
   - It does not: offer no finish, unless it is a merge and the operator says that it was resolved wholly to the project's own side; then the finish is a commit on the update's branch, as above. In any other case, as it stands, a finish would leave the operation's changes out, and its commits would go into the update's pull request. Ask the operator whether it may be aborted; on a no STOP and report. On a yes, stash first, as above, what it had changed
     and is still on the disk, and none of the update's files; a file that both changed is asked about as above. Then abort it, bring back what went of the update as above, run the printed deliver, and tell the operator the same as above.

   `REFUSED finish-midway` — the same, before a `pull finish`. Do as `REFUSED deliver-midway` says, with the printed finish in place of the deliver.

   `REFUSED deliver-not-on-update-branch` — the project is not on the update's branch. When `git status` says that a merge, a cherry-pick, a revert, a rebase or a `git am` is in progress, or `REFUSED deliver-midway` or `REFUSED apply-midway` names a rebase while `.claude/.ai-dlc-applying` stands or after the finish,
   do not finish it, abort it or change the branch: STOP and report it, and for a rebase say that its abort throws away every uncommitted change to a tracked file, the update's too. Otherwise change to the update's branch and run the deliver again; when git refuses the change of branch, STOP and report it.

   `REFUSED deliver-taken-back` — there is a record, and the stamp does not name the release any more. When an operation was aborted, look first as `REFUSED deliver-midway` says. When none was, or that look finds nothing missing, ask the operator whether the update was taken back on purpose:
   on a yes STOP and report; on a no do what the refusal prints, in its order.

   Four refusals come where this worktree's git directory holds no record of the update, each exit 1 with nothing committed or pushed (exit 2: the program could not tell, and says why);
   `--whole` gets past none of the first three:
   - `deliver-unrecorded` — no update to this release was finished here. When it prints a deliver to run in another worktree, run it there. When the
     update was made in another copy of the project, deliver from that copy. Only when none was made anywhere, do what it prints for
     that, in its order.
   - `deliver-base-stale` — the command names the wrong `<base>`: run the `pull deliver` it prints.
   - `deliver-not-whole` — one `NOTE deliver-not-whole <path> <why>` per file. When the refusal prints a deliver to run in another worktree, or the update was made in another copy of the project,
     deliver from there and do nothing here. Otherwise do what each line and the refusal print, in their order. It also comes with a record, for a file
     of the release that is missing or still at its old text: when an operation was aborted, look first as `REFUSED deliver-midway` says; when none was, or that look finds nothing missing, do what its line says. And for a
     file that the release takes away, or that the operator answered is to go, and that still stands: do what the line says.
   - `deliver-not-the-releases` — one `NOTE deliver-not-the-releases <path>` per changed file that is no core file of the release: the project's own work, or a file
     that the update wrote. The program cannot tell which. When the refusal prints a deliver to run in another worktree, or the update was made in another copy of the project, deliver from there
     instead. Otherwise look at each, name them all to the operator with what you found, and ask which go in whole, as for `--whole` below. Stash the project's
     own that stay out, each with `git --literal-pathspecs stash push -u -- <path>`, and tell the operator the stash's commit. Never stash one you take for the
     update's, or whose `NOTE` says that the release changed its template, without the operator's word. Then run the printed `pull deliver --whole` with only the paths that go in, and without `--whole` when there are none.

   Such a delivery can print `NOTE deliver-unmerged <path>` (the release's change may not be in that file, or marks of a merge may stand in it), `NOTE deliver-template-left <path>`
   (the file does not hold what the update puts in it), `NOTE deliver-unverified <path>` (what became of that file of the release is not told), `NOTE deliver-base-unverified` (the `<base>` is taken from the command alone) and, with a record, `NOTE deliver-files-unverified` (whether each file of the release is in place was not looked at): check each before the merge and tell the operator. After `NOTE deliver-mode <path>`, which any delivery can print: when it says that the mode is not the release's, run the commands it prints, in their order, before the merge; when it says that no release asked for the mode, name the file to the operator. `NOTE deliver-mode-set <path>` asks for nothing: the commit has the release's mode. Look at the file of each of these, which any delivery can print too, before the merge and tell the operator: `NOTE deliver-as-before <path>` (the release and the project both changed it, and nothing of the release's change is in it; a merge settled wholly to the project's own side reads the same), `NOTE deliver-conflict-marks <path>` (lines like the marks of a merge that the commit brings in; a text about such marks reads the same), `NOTE deliver-link <path>` (a link where the release takes a file away), `NOTE deliver-old-spelling` (the commit holds files of the release under the old spelling of their names) and `NOTE deliver-composed-mode` (it holds some without the release's mode): do what they say, `NOTE deliver-kept <path>` (a changed file that the release takes away and that stays; a delivery without records alone prints it) and `NOTE deliver-owed <path>` (settings, or a list of skills, that are not as the finish asks for: do what it prints unless the operator left them so on purpose). When a file holds the marks of a merge, or lacks what the release or
   its template puts in it, do not merge, pre-approved or not: STOP and report it. `REFUSED deliver-unmerged <path>` is another thing, a file that git has not merged: resolve it, stage it, and run deliver again.

   `NOTE deliver-kept-uncommitted <path>` names a file of the project's, kept where the release has it no more, that no commit holds as it stands: it is not in the update, nor is anything changed in it during the pull, unless the line says that it is committed in part, with what was changed during the pull and without what was uncommitted before it. Where the release changed the file and none of it is committed, that release's merge is not asked for again; a later release that changes the file asks again. Tell the operator before the merge, with the two ways the line gives to carry it, and run either only on the operator's word.

   `REFUSED deliver-dirty-overlap` follows one `NOTE deliver-dirty-overlap <path> overlap|unrecorded|new`
   per file that was already dirty when the pull began, that the pull also changed, and whose
   change cannot be separated from your edit (`overlap`: the edits touch the same lines;
   `unrecorded`: its pre-pull content was not recorded, or it joined the selection after the pull's
   last driver step, the record does not name it, and it changed since the pull began; name it in
   `pull record <base> <theirs> -- <path>` when the pull's row sent you to it; `new`: the file was there before the pull,
   in no commit, and is not what the release ships: `pull record` does not clear it). Staging the file does not lift the refusal.
   Keep the operator's edit out, and ask nothing: save the file as it stands to a new directory outside the project, with
   `cp -p -- <path> <copy>`, and in git with `git hash-object -w --no-filters -- <path>`. Append a decisions row with the id that
   prints: `own-edit`, the path, the id, `model`, `left-out`, and as evidence `git cat-file blob <id>` shows the edit. Then make the file its committed content plus the update's change alone (a `new` one has no committed content: put the release's file there, or none where the release has none), run `pull record <base> <theirs> -- <path>`, and re-run `deliver` with `--whole <path>` per
   file. `--whole` commits the worktree file and writes `NOTE deliver-dirty-whole
   <path>` into the commit message and the PR body. At the end of the run, after the RETURN PROCEDURE when the PR merges in it, make the operator's edit again in the file, uncommitted, beside the
   update's change; where the two cannot both stand, leave the file as delivered. In either case tell the operator the path, that the edit is not in the update, and where the copy lies; never delete the copy. Commit such an edit with the update only when the operator types that it goes in. `NOTE deliver-agents-uncommitted` names agent definitions that were already modified when the
   pull began: whether they go in whole, the earlier edit included, is the operator's to decide. Ask first, and run the
   `git add` and the `pull deliver --whole` it prints only on that answer. `REFUSED deliver-hook-changed` follows one `NOTE deliver-hook-changed <path>` per file whose own edit of the operator is
   in the update's commit; nothing was pushed. Whether these edits go in is the operator's to decide: ask, and run the printed `pull deliver --whole` only on a yes. On a no, keep them out as the refusal says, in its order. A `DECIDE <status> <block> drain` row
   is a push-drain row for step 8's drain. `DECIDE push-red <log>` (exit 1, `PENDING deliver push-red`) is yours: diagnose the
   red push from that log, fix the cause on this branch, record the diagnosis as a decisions row,
   and run `deliver` again. When the fix is in a tracked file that the pull did not write and that already had uncommitted
   changes when the pull began, deliver leaves an unstaged fix out without saying so, and commits those changes with a staged one. Before that run,
   copy such a file out of the project, and its staged version too when it has one (`git show :<path>`), make it its committed content plus the fix, and stage it. Keep it
   staged until the delivery is done, although the refusal below says to unstage: unstaged, the fix is left out again, also after `pull record`. After the delivery, put the earlier changes back beside the fix.
   A fix in a file the pull wrote, or a staged one, makes that run refuse
   `deliver-pull-writes-moved`. The fix belongs in the update: leave it in the file. In a file the pull wrote, leave the changes that were there when the pull
   began too: deliver keeps them out, or refuses `deliver-dirty-overlap` when the fix is on the same lines. Copy the file out of the project before you take out any other edit that is not part of the fix, and make that edit again after the PR merges. Then run ONE `pull record <base> <theirs> -- <path>...` naming every file the fix changed, and run `deliver`
   again; a `deliver-dirty-overlap` refusal on an `unrecorded` file is cleared the same way (`pull record`, then `deliver`), or by `--whole <path>`. `DECIDE pr-failed <file>` is the same class: the branch is pushed; fix gh from that file and run `deliver` again, which edits the open PR if the failed step was an edit and creates the PR if the failed step was the create. `ASK base-confirm` (exit 1, `PENDING deliver base-confirm`) is step 8's no-reflog-line case. The driver
   NEVER merges: on `DECIDE pr <url> opened` or `DECIDE pr <url> updated`, the merge and the RETURN PROCEDURE are yours, exactly
   as step 8 states them.

8. **Deliver — branch → commit → push → PR → merge.** The reconcile is landed
   through the consumer's normal review flow, never force-written to the working
   branch:
   - **Drain `push_candidate` extensions through the reader, never by hand.** Run
     `scripts/ai-dlc/go/ai-dlc-update ledger drain <theirs>`. It splits every extension whose
     frontmatter says `push_candidate: true` into blocks and prints one row per block, five tab-separated fields
     (status, path, index, digest, heading), the status
     `PUSH-REFUSED` or `PUSH-CANDIDATE`, keyed on the block's digest against
     `reconcile/push-refusals.tsv` at `theirs`. File ONLY the `PUSH-CANDIDATE` rows, for a later upstream push-mine (spec §8.1), one command
     for each digest, with an id you choose, `PC-S<N>-<SLUG>`:
     `scripts/ai-dlc/go/ai-dlc-update ledger drain-apply <theirs> --digest <digest> --id <id>`. `FILED` means the entry is in the
     push-candidate ledger, with `verify: manual`; write a receipt in place of that line when a command can show that upstream took the block.
     `ALREADY-FILED` names the entry that holds the block, in the ledger or its archive: write nothing for it. Any other exit than 0 wrote nothing.
     Exit 1: do what its `REFUSED` line says, and file nothing for a block upstream declined. Exit 2: correct the argument the line names, or else
     report the line and STOP. Before the first command, look in the ledger and its archive for an entry that was written by hand for one of the
     blocks: it has no digest line, so the command does not know it. Add this line to it for each such block, from the first column, with one
     backtick on each side of the digest and nothing else on the line, and run no command for that block:

     ```
     Block digest: `<digest>`
     ```

     A `PUSH-REFUSED` row is a
     block upstream already adjudicated and declined; re-proposing it re-opens a settled verdict.
     A block whose body has changed since it was refused digests differently and comes back as a
     `PUSH-CANDIDATE`, which is correct: it is a new proposal. `SKIP empty` (exit 0) means there is nothing to
     drain. **On any non-zero exit the reader
     REFUSED**: report its `ledger drain: REFUSED: ` line from stderr where there is
     one and drain NOTHING from this run, because a partial or unread record re-proposes refused
     blocks.
   - **Filing the defects this run found in upstream's own tooling lives in
     `.claude/skills/ai-dlc-update/ledger-close.md`.** When this run found one, read it before the re-run below: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction.
   - **Re-run the re-verifier over what you just wrote, before the drain is done.**
     `scripts/ai-dlc/go/ai-dlc-update ledger reverify <theirs> --base <base>` again, and read the rows
     for the entries this step added. Any of them landing `NEEDS-REVIEW` — unresolved, vacuous,
     or unfalsifiable — is a receipt to FIX NOW, not to file. Step 3f lints receipts on READ,
     so an entry authored here is otherwise first checked one pull later, after a pull has already acted
     on it.
     It scans TRACKED files only, so first stage the files step 7 created by explicit pathspec
     (`git add <path>`, never `git add -A` or `git add .`); the Commit bullet below commits them.
   - **Close any `CLOSE-CANDIDATE` entries from step 3f.** For each, confirm the upstream
     version at `theirs` covers your entry (the row's detail names the version; when it says base was not
     checked, confirm the release first),
     then annotate the ledger entry `**ADOPTED UPSTREAM (v<the version the row's detail names>, verified <date>)**`, matching
     the existing hand-written closure format. **The bold span is what the rotator reads** — a
     close written without one is skipped-but-unarchivable. A close inside a long entry TITLE may
     wrap across a line break with the span still open; that is read as one annotation.
     Two other close forms are honoured
     and neither takes a version: `**WITHDRAWN (<date>) — <why>**` for an entry whose premise was
     false, and `**CLOSED AS REJECTED — BY DESIGN, adjudicated <date>**` for a candidate upstream
     considered and declined. Never invent a version to make a close archivable. When the
     row's detail says the receipt ALREADY did not reproduce at base, `v<theirs>` is the wrong
     version: annotate with the release that detail routes you to, never `v<theirs>`.
     **Do NOT delete the entry** — retro and the
     §8.1 fan-in read it. The annotation is an `Edit` under `_bmad-output/ai-dlc-update/**`
     (the updater's own directory, carved out of the Rule 29 acknowledge hook), never a
     Bash write, and never automatic. Close ONLY `CLOSE-CANDIDATE` rows, or an entry the
     push-drain bullet below finds all-refused; a `NEEDS-REVIEW` row is never a close, whatever
     its detail says.
   - **An entry whose every live block reads PUSH-REFUSED in the push-drain output above has its
     bullet in `.claude/skills/ai-dlc-update/ledger-close.md`.** When the push-drain shows one, read it before
     `deliver`: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction.
   - **Every other status in the push-candidate heading has a disposition here, and none of
     them is a close.** The report renders the set the operator acts on and
     this is the step that acts, so a status named there and not here is a duty with no actor.
     Step 3f says what each status MEANS; these say what to DO with it.
     - `NAMED-UPSTREAM` — upstream's history names the id. Read the named commit and decide
       whether it ABSORBED the entry or recorded a rejection or a split. On absorption,
       annotate by hand in the form the rotation accepts — bolded, version immediately
       after the parenthesis — the same edit the bullet above describes; otherwise re-anchor or
       drop the stale receipt. Naming is not absorption and the row is never an auto-close.
       **The row supplies no version and you must establish one**: find the release that
       CONTAINS the absorbing commit, which is not the same as the `VERSION` file at that commit
       — a fix that lands before its bump reads one release early there. The row deliberately
       stopped guessing it, because a version read off a commit that merely NAMES the id is a
       claim about the wrong event and the annotation it lands in is permanent.
     - `NAMED-UPSTREAM-AMBIGUOUS` — the commits cite the bare sprint prefix, however many open
       entries carry it (one included). Deliberately NOT attributed: read the named commit and
       decide per entry. Annotate nothing on the strength of the row alone.
     - `NAMED-UPSTREAM-DOCS-ONLY` — upstream's history names the id but no naming commit
       changes `core/` or `templates/` or cuts a release. Read the commits for a withdrawal or a
       split and act on that if there is one. Then read the entry's own subject against
       `theirs`: the naming is not evidence of an absorption, but a fix landed under a commit
       that does not name the id still closes it. Annotate only what that reading establishes,
       with the release that contains the change; otherwise leave the entry open.
     - `NAMED-UPSTREAM-OFF-SUBJECT` — the naming commits change installed paths but none
       changes the receipt path(s) the row names, a release judged over its span. Read the
       commits: the id may have been dispositioned by an earlier release and this naming be a
       later mention. Then read the named subject against `theirs`. Annotate only what that
       reading establishes, with the release that contains the change; otherwise leave the
       entry open.
     - `NAMED-UPSTREAM-SIBLING-ATTRIBUTED` — a naming commit changed the receipt file only where
       a sibling entry it names has its anchor. Read the commits and the sibling's entry: the
       change may be the sibling's fix with this entry merely cross-referenced. Then read this
       entry's subject against `theirs`. Annotate only what that reading establishes, with the
       release that contains the change; otherwise leave the entry open.
     - `NAMED-UPSTREAM-CITED-ONLY` — every naming commit cites the id only on a
       `Not-discharged:` line, so upstream says it did not discharge the entry there. Read the
       commits for a rejection, a withdrawal or a split and act on that if there is one, then
       read the entry's subject at `theirs`. Annotate only what that reading establishes;
       otherwise leave the entry open.
     - `HAND-REVIEW` — the entry declares `verify: manual` and no mechanical predicate exists
       for it by design. Adjudicate the body against `theirs`; annotate only what that
       adjudication establishes.
     - `NEEDS-REVIEW`, `INPUT-UNRESOLVED`, `RECEIPTS-UNDECIDED`, `ENTRY-SWALLOWED` — the
       RECEIPT or the entry's own shape is the defect, not the entry. Repair it here, the way
       the re-run bullet above requires, and close nothing on one.
   - **Rotate the closed entries out.** `scripts/ai-dlc/go/ai-dlc-update ledger rotate` reports what
     would move; `scripts/ai-dlc/go/ai-dlc-update ledger rotate-apply` moves it to `push-candidate-ledger.archive.md`.
     Rotation moves, never deletes, and requires the
     annotation form — a **bold span** carrying the close marker — rather than the phrase
     anywhere. The re-verify and the rotation read one close grammar.
     A line holding `: moved ` or `: the archive already held these ` means the move is done, the second one
     finishing a move that had stopped; `no closed entry to move.` means there was none. Exit 1 with `refused, and
     nothing was written.` on stderr: clear the reasons printed below it. Exit 2: read its stderr line, and run the
     same command again when it says the archive was written and the ledger was not.
     **Acceptance test:** `scripts/ai-dlc/go/ai-dlc-update ledger reverify <theirs> --base <base>` must emit the same ROW SET before and after
     the `rotate-apply` — by status and subject, `cut -f1,2 | sort` either side; `SKIP empty` stands for an empty set, and a
     run that exited 2 is no basis for the test. Rotation moves
     exactly the entries it already skips, and the re-verify never reads the archive —
     every number it prints is counted over the OPEN entries of the live ledger — so a rotation
     that swept nothing changes no row and no detail. **Compare the
     row set, never a row COUNT** — a count is a property of the ledger's size on the day, and
     a swept entry can hide behind a duplicate. If a row appears, disappears, or changes status
     — including `NAMED-UPSTREAM <slug>` becoming `NAMED-UPSTREAM-AMBIGUOUS <prefix>` or the
     reverse — that is the signal; STOP, and read the entries that moved before anything else.
     No difference is benign here: the sprint-prefix count inside
     `NAMED-UPSTREAM-AMBIGUOUS` details never dips while an entry sits annotated-but-unrotated,
     because a bare prefix is never attributed to an entry and the count reads no history.
     A flip of the surviving sibling's row between the two statuses above on a two-member
     prefix therefore cannot occur, and one that appears reads exactly like a sweep.
   - **Commit** the pull's own writes and nothing else, on the step-6 reconcile branch: the
     step-7 writes and the step-8 ledger writes above (the ledger and
     `push-candidate-ledger.archive.md`, `operator-answers-history.md`), the
     layer-adjudication register (`layer-adjudication-register.jsonl`), whole, the paths that were clean when
     the first apply ran except the pipeline's own state files
     (the names in `.claude/schemas/pipeline-state-paths.json`, apart from the artifact directories `ai-dlc-update`, `implementation-artifacts`, `planning-artifacts`, `party-mode`, `party-mode-transcripts` and `specs`) that no record of this pull names, and, for a file
     already dirty then that the pull also changed, only the pull's change to it; the
     pull's artifacts (the report, the reconcile log, the decisions file, the gate and push
     records), the paths this pull's own records name, and any path staged explicitly. The
     operator's pre-existing dirty, untracked and staged state stays out of the commit and is left
     untouched, staged or not. A dirty file whose edit overlaps the pull's change, or whose
     pre-pull content was not recorded, is committed whole only on the operator's `--whole <path>`,
     disclosed in the PR: otherwise deliver refuses `deliver-dirty-overlap` before any write (step 7's deliver paragraph names the remedy). Never `git add -A` or `git add .`, and never `git commit -- <paths>`, except the command that a
     `NOTE deliver-not-in-commit` or a `NOTE deliver-not-removed` prints: run it for the files that belong in the update, after you save a staged version that differs from the file (`git show :<path>`) outside the project, then run `pull deliver` again with the same words, which pushes that commit.
     An override resolved for this pull (`pull merge`, `apply readopt-stamp`), before or
     after the first apply, is the pull's change: deliver commits the resolution while it is still in the file (one
     restored since must be merged and stamped again), and names each
     whose file already had changes when the pull began in `NOTE deliver-override-resolved <path>`. `NOTE deliver-override-uncommitted <path>` names one it
     left out and why (an override no commit held when the pull began is always left out, staged or
     not; `--whole` takes neither): do what it says. `NOTE deliver-staged-kept <path>`: the operator's staged version
     overlaps the commit and was kept; tell them that committing it undoes the pull's change.
     The PR body is bounded in bytes and checked before the push. The commit has a subject
     like `chore(ai-dlc-update): reconcile distribution <base-ver> → <theirs-ver>`
     and a body summarizing buckets applied + conflicts adjudicated + the log path + every
     `NOTE` row of this pull's apply runs, as step 7's `NOTE` bullet says.
     `NOTE deliver-state-skipped <n> ...` counts the changed paths listed as an owed derivation of this pull that the commit leaves
     out; such a listing does not select the file: review each path in `deliver.stateskip` and commit what belongs in the update.
     A row counts when its range ends in this `<theirs>`'s sha, whole or its first 7 or more characters; a row recorded by a pull
     run with a branch or tag name as `<theirs>` is not counted.
     Any edit, tracked or untracked, to a recorded path in one of those artifact directories after the last driver step makes deliver
     refuse until `scripts/ai-dlc/go/ai-dlc-update pull record <base> <theirs> -- <path>` names it.
   - **Push** the reconcile branch to the consumer's remote (`origin`). If there
     is no remote or push fails (a local-only consumer), STOP here and hand the
     operator the local branch + diff to merge manually — do not silently drop
     the work.
   - **Open a PR** into the working branch (`gh pr create`), body = the reconcile
     report summary (buckets, conflicts, push-candidates) and every `NOTE` row of this
     pull's apply runs, as step 7's `NOTE` bullet says.
   - **The PR's base is named, never defaulted:** `gh pr create --base <cut-from>`, where
     `<cut-from>` is the branch this one was cut from, derived from HEAD's reflog exactly as
     step 1's skill-branch bullet states, never remembered. Untangle mode derives it the same
     way, because its step 6 is also a `git checkout -b`. Before any merge, refuse to create the
     PR when `<cut-from>` matches step 1's skill-branch grammar, and report that this branch
     was cut from another skill branch whose work has not reached the working branch. When
     no reflog line matches (the reflog expired or is disabled), the prior behaviour applies:
     state the base in the PR presentation for the operator to confirm;
     nothing refuses on that account.
   - **A pre-approved merge comes first.** Once `pull deliver` has completed and the PR is green, run
     `scripts/ai-dlc/go/ai-dlc-update pull merge-approval` and act on the line it prints.
     - On `MERGE-PREAPPROVED`: check that `gh pr view <n> --json headRefOid` equals
       `git rev-parse <reconcile-branch>` and STOP if it does not. If you hold the advisor tool, call it in
       a message of its own. Then merge with the literal command below. Ask nothing.
     - On `MERGE-NOT-PREAPPROVED`, or any other output: go to the next bullet.
     - It covers every tip this same pull pushes. Run the command and the tip check again before each merge attempt.
     - A later operator message in this session that objects to the merge wins over any pre-approval: do
       not merge, and go on by what the message says.
     - It covers the update PR's merge and nothing else. NOT COVERED: any other release than the one a `merges-approved` is
       bound to, `HARD` rows, every
       refusal, a delivery note that step 7 holds the merge for, a red push or a red check, the head-sha STOP, the advisor call, the PR-base refusal, and
       untangle mode. Each goes on exactly as written elsewhere in this skill.
   - **The merge is never asked with AskUserQuestion, and nothing waits for it.** An untangle's merge follows step 8 of
     `untangle.md` alone. For a pull with no pre-approval, the merge proceeds only on an operator-typed
     message in this session that approves merging this pull's update PR. The typed message may come before or after the PR opens, but after this invocation
     started.
     When a tip is already pushed when the message arrives, it covers that tip only; otherwise it
     covers the tip of the first `pull deliver` that completes after it. A push after that tip needs a new approval typed after it, unless the merge is pre-approved. This typed approval is
     a message of its own. The only invocation argument that approves a merge is `merges-approved`, read
     through `pull merge-approval`; any other wording, such as `/ai-dlc-update merge approved`, approves nothing.
     With no pre-approval and no such message, end the run at the open, green PR: report its URL, say that the update is
     delivered and not merged, and name `/ai-dlc-update merges pre-approved`, which merges every later update once it is green. An operator merge in the UI is
     then handled by the RETURN PROCEDURE on the next invocation. None of the following
     authorize a merge: zero conflicts, a clean diff, a full-run invocation without `merges-approved`,
     inferred intent, or silence. Before merging, read `gh pr view <n> --json headRefOid`. STOP unless it
     equals `git rev-parse <reconcile-branch>` and equals the tip the approval covers; a pre-approval covers every tip of its pull. Of
     the approvals only a pre-approval is recorded (deliver's `merge-preapproved` row). If you hold the advisor tool, call
     it in a message of its own before `gh pr merge`. On merge, the re-stamp + log + changes
     reach the working branch. The literal merge command is the next bullet.
   - **The merge command is literal:**
     `gh pr merge <n> --squash --delete-branch=false --match-head-commit <sha>`, where `<sha>` is
     the tip checked above, so the merge takes exactly the commit that was approved
     and the RETURN PROCEDURE's tip gate below holds by construction. It passes
     `--delete-branch=false`, so gh moves no checkout and asks nothing; the RETURN PROCEDURE
     below makes the move and deletes the branch.
   - **After the delivery, merged or not, report the PR URL, every row of `pull-decisions.tsv` whose kind is `conflict-hunk`, `classify-conflict`, `blend`, `delete-consumer-modified` or `orphaned-unknown`, with what was taken, and every operator-owned row** (the settings `ask:` and
     `optional:` lines, the settings-relay rows and the NOTE rows relayed whole) in the turn's text.
   - **RETURN PROCEDURE — after every merge, return the checkout to the working branch.**
     Defined here once; step 1's skill-branch bullet, step 2's return bullet and untangle
     mode cite it. Every clause reads state before it acts, so a run after the merge tool
     already switched and pulled is a no-op that reports "already on <working> at
     origin/<working>". (a) Run
     `gh pr view <n> --json state,baseRefName,headRefName,headRefOid`. `<working>` is its
     `baseRefName` and `<skill-branch>` is its `headRefName`, never remembered values, and a
     compacted or resumed session derives them the same way. STOP, naming the state and the
     base, when the state is not `MERGED` or when `<working>` matches step 1's skill-branch
     grammar. (b) Run
     `git fetch origin "+refs/heads/<working>:refs/remotes/origin/<working>"`; a failed fetch
     STOPs with its error (the ABANDON form below treats it as a note instead). (c) After that fetch and before any checkout, run **the
     working-tree check**, a named, self-contained block that another procedure may cite and
     run as written. Its one input is `<working>`, the branch the checkout is about to move
     onto; its output contract is that ANY output line is a STOP, and an empty output
     means the move may proceed. Its changed set is the UNION of the paths the checkout of local `<working>`
     writes and the paths the fast-forward to `origin/<working>` writes (`--no-renames`
     keeps both halves of a rename); a ref that does not exist is skipped, so nothing goes
     to stderr. It prints `DIRTY <path>` for a changed path that is tracked and dirty,
     staged or not, and `ON-DISK <path>` for one absent from HEAD yet present on disk, which
     covers untracked AND ignored files. Before them it prints `REFUSED uncommitted-midway` for an operation of git that is open in the checkout, and `REFUSED uncommitted` for an update that no commit
     holds yet, which the changed set does not show:
     ```
     ( cd "$(git rev-parse --show-toplevel)" || { echo "STOP cannot cd to the repository toplevel"; exit; }
       scripts/ai-dlc/go/ai-dlc-update pull uncommitted || echo "STOP an operation of git is open, or the move would take an uncommitted update along, or that could not be told"
       { git rev-parse -q --verify "refs/heads/<working>" >/dev/null && git diff -z --name-only --no-renames HEAD <working>
         git rev-parse -q --verify "refs/remotes/origin/<working>" >/dev/null && git diff -z --name-only --no-renames HEAD origin/<working>; } |
       sort -zu |
       while IFS= read -r -d '' p; do
         if ! git diff --quiet HEAD -- ":(literal)$p"; then echo "DIRTY $p"
         elif ! git cat-file -e "HEAD:$p" 2>/dev/null && { [ -e "$p" ] || [ -L "$p" ]; }; then echo "ON-DISK $p"
         fi
       done )
     ```
     A STOP from the working-tree check names each printed path; the procedure itself never
     stashes or forces. The remedy depends on the tag. `REFUSED uncommitted-midway rc=1`: report it with the error stream's words, ask the operator how the operation ends, and change nothing, neither ending it yourself nor stashing; once the operator has ended it, re-run the block. `REFUSED uncommitted rc=1`: end the update with the commands the
     error stream names. Or, when the operator gives it up: put it aside as item 3 at `NOTE pull-delivered-retry` in step 7
     says, from its `git stash push -u` to its `rm -f`, tell the operator the stash's commit and that the project's own uncommitted files are in it too, and re-run the block.
     The stash can take the program along, or its new version: when the error stream then says that the program is not there, or that no verb starts `pull uncommitted`,
     and `git status --porcelain` prints nothing, the block's `STOP` line does not count. A file that the update added and the project ignores is not in the stash and stays on the disk: say so.
     Bring the project's own files back only after the whole move, (e) included. Item 4 there lists what the stash holds. Show the operator `git diff <stash>^1 <stash> -- <path>`, and where all of it is
     the project's, or an untracked file is, use the restore commands of item 4. Where the update changed the file too, or `git diff --name-only <stash>^1 HEAD -- <path>` prints it, or an untracked file's path is taken on the disk,
     never restore it: make the project's edit again by
     hand. `rc=2` on either `REFUSED` line, or a `STOP` alone in any other case: report it and stay. `ON-DISK <path>`: move the file
     aside, then re-run the block. `DIRTY <path>`: copy the file elsewhere, then run
     `git restore --staged --worktree -- <path>`, then re-run the block. When this procedure is done, make that change again in
     the file, uncommitted; where it cannot stand beside what the file then holds, leave the file. Name the path and the copy to the operator. Never commit on the
     skill branch to clear a path, because a new commit breaks (f)'s tip gate. When the
     re-run prints nothing, go on to (d). The block runs in a subshell from the repository
     toplevel, because the paths git prints are toplevel-relative. Paths travel
     NUL-delimited, so a name carrying a quote, a backslash, a tab or a newline reaches the
     tests unquoted, and `:(literal)` stops pathspec magic in a file name. An empty union
     prints nothing and the procedure goes on. Never cut paths out of
     `git status --porcelain` columns. Git refuses atomically per command, not across the
     checkout and the fast-forward together, and it overwrites an ignored file without
     refusing, so this block guards the pair and the ignored case. (d) When the
     current branch is not `<working>`, run
     `git checkout <working>`: never `-f`, never a stash, never
     `git switch --discard-changes`. On a refusal, STOP with git's error verbatim and the
     `git status --porcelain` output; the skill branch stays checked out and nothing is
     lost. (e) Run `git merge --ff-only origin/<working>`. On a refusal, STOP with git's
     error verbatim and the counts from
     `git rev-list --left-right --count origin/<working>...<working>` (behind first, then
     ahead), and add step 1's diverged remedy only when ahead is above 0. (f) When the local
     skill branch still exists, delete it with `git branch -D <skill-branch>` ONLY when
     `git rev-parse <skill-branch>` equals the PR's `headRefOid`; otherwise STOP naming it,
     because it holds commits the merge did not take. When the local branch is already
     gone, print `REMOTE-KEPT <skill-branch>: no local branch to gate on` and delete nothing
     remote. After the local delete gate passes, delete the REMOTE skill branch only when
     its tip is still the merged head, with this one block, `<headRefOid>` being the PR's:
     ```
     ( e="$(mktemp)" && o="$(mktemp)" || { echo "REMOTE-KEPT <skill-branch>: mktemp failed"; exit; }
       if ! gh api "repos/{owner}/{repo}/git/ref/heads/<skill-branch>" --jq .object.sha >"$o" 2>"$e"; then
         grep -qF '(HTTP 404)' "$e" || echo "REMOTE-KEPT <skill-branch>: remote tip unreadable: $(tail -1 "$e")"
       elif [ "$(cat "$o")" != "<headRefOid>" ]; then echo "REMOTE-KEPT <skill-branch>: remote tip moved"
       elif ! gh api -X DELETE "repos/{owner}/{repo}/git/refs/heads/<skill-branch>" >/dev/null 2>"$e"; then
         grep -qF 'Reference does not exist' "$e" || echo "REMOTE-DELETE-FAILED <skill-branch>: $(tail -1 "$e")"
       fi )
     ```
     The lookup's own exit and its stderr file are read FIRST, never a pipeline's status:
     a failed lookup ending `gh: Not Found (HTTP 404)` means the ref is already gone and
     prints nothing, and any other failed lookup prints `REMOTE-KEPT … remote tip unreadable`;
     neither runs the DELETE. Only a successful lookup compares the sha, and only a match
     runs the DELETE. A DELETE failing with `gh: Reference does not exist (HTTP 422)` means
     the ref is already deleted and prints nothing; any other, such as
     `gh: Bad credentials (HTTP 401)`, prints the `REMOTE-DELETE-FAILED` line. It is not a git push, so no pre-push hook runs. A
     `REMOTE-KEPT` or `REMOTE-DELETE-FAILED` line is never silent and never a STOP, because
     the local return has already succeeded.
     **The remote delete runs ONLY in (f) of this post-merge procedure, after (a) has
     confirmed the PR is `MERGED` and after the local-delete tip gate above has passed: never
     before (a), never in the ABANDON form, and never when the local branch was already gone,
     because then no tip gate passed.** The merge
     can happen after this session ends, in the UI or by the operator, so this bullet is not
     the only carrier of the return: step 1's skill-branch bullet runs the same procedure on
     the next invocation.
     **Its ABANDON form** moves the checkout off an UNMERGED skill branch: (b) when a remote
     exists, then (c), (d) and (e), with `<working>` set to the branch it was cut from, as
     step 1's reflog derivation gives it, or the branch step 1 confirmed in sync on this
     invocation when no reflog line matches. It skips (a) and never runs (f), because the
     skill branch is unmerged and stays. With no remote, (b) and (e) are skipped. When (b)'s
     fetch fails, ABANDON reports the fetch error as a note, skips (b) and (e), and goes on
     with (c) and (d) against local `<working>`; a failed fetch is never an ABANDON STOP.
     Every remedy in this skill that moves the checkout from a skill branch onto a working
     branch names this procedure or its ABANDON form, never a bare `git checkout`.
9. **Safety.** Three independent recover layers: the step-6 reconcile **branch**
   (the working branch is never touched), the consumer's
   `docs/pre-ai-dlc/<ts>/_divergence/` archive (written by install), and the
   dry-run report. Nothing the pull cannot prove it wrote is destroyed without an operator
   confirm.

   Both literal `gh pr merge` commands pass `--delete-branch=false`, so gh's merge moves no
   checkout, and the RETURN PROCEDURE in step 8 is the only move onto a working branch.
   gh runs its local branch switch and pull only when its delete-branch value is true, and
   `--delete-branch=false` fixes that value without a prompt, including the prompt gh
   offers on a terminal for a PR that is already merged.
   The procedure's gated
   `git branch -D` deletes only a tip the merge took, one equal to the merged PR's
   `headRefOid`, which is why it needs no operator confirm; the branch is restored
   with `git branch <skill-branch> <headRefOid>`.

## Layered consumers (Rule 27 / spec §7) — the reconcile shrinks

When the consumer has the Phase 2 layer split (a populated
`{skill}/extensions/` and/or `{skill}/overrides/`), the reconcile surface
collapses:

- **core** (the protected-manifest files) → overwrite from theirs wholesale,
  running the **mask/reinject transform** (`.claude/skills/ai-dlc-update/mask-reinject.md`) first for any file that
  `.claude/skills/ai-dlc-update/setup-sites.md` says carries a setup site. No per-block classify needed for rulebook prose
  — the consumer never edited core in place there (the gate-validation
  Core-layer immutability check guarantees it) — but base→ours is NOT empty
  at declared setup-substitution sites (model strings, ownership paths,
  deploy/smoke commands); those always differ from base by design, forever.
  The three-way degenerates to a fast-forward everywhere EXCEPT those sites,
  which mask/reinject handles without needing a classify pass.
- **extensions/** → never **written** by the pull (consumer-owned), but no longer
  invisible to it. Step 3's layer detector reports `EXTENSION-HOOK-DRIFT` when
  the hooked core file changed, and `EXTENSION-RETIRE-CANDIDATE` when upstream has
  absorbed a section the extension defines (Rule 27(b) — the consumer retires it;
  the pull never deletes a layer entry). Entries flagged `push_candidate: true`
  are drained at step 8 through `scripts/ai-dlc/go/ai-dlc-update ledger drain <theirs>`, block by block, and
  only its `PUSH-CANDIDATE` rows enter the push-candidate ledger (spec §8.1).
- **overrides/** → the ONLY genuine three-way surface. For each override, its
  base is the core rule it shadows (`base_sha` in the entry). If theirs changed
  that core rule between `base_sha` and HEAD, the override is re-adopted through
  `scripts/ai-dlc/go/ai-dlc-update pull merge <base> <theirs> <override>` (override-drift, spec §10): a clean merge is a recorded decision, a
  conflict hunk is yours to settle, and recorded, and a shadowed section that is a load-pointer stub at theirs
  (`OVERRIDE-SHADOWS-POINTER-STUB`) is refused, never merged. **This is computed by step 3's
  layer detector, not by hand.** An override whose `base_sha` does not resolve in the
  distribution is a HARD finding that blocks `apply` (Rule 27(a)); it is never
  treated as "unchanged."

On a pre-Phase-2 (tangled) consumer like graph's first pull, none of the above
applies yet — run the full per-block classify. The Phase-2 untangle (`.claude/skills/ai-dlc-update/untangle.md`) is what
moves a consumer from the full reconcile to this cheap one.

## Untangle mode — one-time Phase-2 migration (`untangle` = dry-run, `untangle apply` = execute)

Lives in `.claude/skills/ai-dlc-update/untangle.md`. Read it only when the invocation carries `untangle`: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction.

## Shared engine, thin orchestrator

The per-block classifier (`.claude/skills/ai-dlc-update/classify-block.md`) is a SHARED engine
that serves four jobs (design §8): pull-reconcile (this skill), push-mine,
Phase-2 untangle, and N→1 fan-in dedupe. `ai-dlc-update` is only the **pull
entry point** that calls it — it does not own it. Keep the classifier prompt
free of pull-only assumptions so the other three jobs can reuse it.
