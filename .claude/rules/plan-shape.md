---
paths:
  - "docs/plans/**"
---

<!-- no-stub: work on a plan begins by reading `docs/plans/<slug>.md`, so the trigger
     fires before the first edit. The one case that reads nothing first -- PROMOTING a
     new plan into docs/plans/ -- is covered because validate-plan-shape.sh gates it at
     push, which is a mechanism rather than a pointer. -->

# A plan that must survive the session lives in `docs/plans/`

Plan mode writes to `~/.claude/plans/`, outside the repo, where nothing can check it and
nobody else can read it. The moment a plan becomes a handoff — the thing a later session
is told to READ and FOLLOW — promote it to `docs/plans/<slug>.md` and commit it. Then it
is reviewable in the PR that does the work, and `scripts/validate-plan-shape.sh` holds it
to a shape a stranger can act on.

The shape, and the reason for each part, measured on this repo's first plan at the moment
it was handed off:

- **The RESUME ONE-LINER, in the plan, naming the plan.** The operator resumes with exactly
  `READ and FOLLOW docs/plans/<slug>.md` and nothing else, so that sentence has to appear in
  the file, at the top, above the history, with the current state and the numbered next
  actions beside it. It names THIS file: a plan copied from another inherits the ancestor's
  line and sends the session somewhere else, which is the failure that actually happens.
  Carried by **P10** of `scripts/validate-plan-shape.sh`, scoped to live plans.

  **Keep the discharge vocabulary out of the head window while you write it.** A resume block
  wants to say the records below it are *superseded* — and `SUPERSEDED` is a discharge token,
  so that sentence makes a live plan read as a spent one and silences P9 and P10 together.
  Say "this block replaces it" instead.
- **`## Start here`**, naming the repos and the read/write boundary. Without a declared
  entry point a resuming session acts on whichever section it reads first.
- **A numbered next-action list**, blocked items marked as blocked. A plan that records
  state and never says what to do next is a report.
- **One current status record.** It had two, and the older one predated a release; a
  superseded section is fine, but it has to say so where the reader is, not elsewhere.
- **Completed work marked completed.** Two release sections still read as work to do
  after they had merged. A session told to FOLLOW the file would have redone them.
- **Citations that resolve.** `path:line` is this repo's evidence form, and one that
  cannot be located at resume time is a promissory note against evidence.
- **A file under the byte ceiling.** A plan is a handoff that also accumulates a retrospective
  record: the instruction does not grow and the record grows every batch, so a fresh session
  reading top-down eventually meets the record before the instruction. Measured on this repo's
  longest plan — 1158744 bytes across 276 commits of monotone growth, never once shrinking, its
  genuine instruction under 4% of the file. Carried by arm `P8` of
  `scripts/validate-plan-shape.sh` at 150000 bytes, `AI_DLC_PLAN_BYTES` overriding.
  `scripts/plan-rotate.sh` is the remedy: it MOVES spent sections to
  `docs/plans/archive/<slug>.md`, never deletes, and leaves a pointer line behind.

  **That arm is scoped to EVERY plan, spent ones included, and that is deliberate.** Every other
  arm here exempts a discharged plan, so a discharge banner in the head window silences six of
  them at once — measured at eleven bytes, one word, taking a firing arm from one hit to zero.
  Those arms' remedy is a sentence; this one's is hours of rotation, and an escape hatch cheaper
  than the remedy is an instruction that ships its own opt-out. A spent plan satisfies the
  ceiling by being ROTATED, not by carrying a word. Rotate it rather than reaching for an
  exemption; there is no exemption list and one must not be added.
- **An operator-ping instruction.** The plan is executed by a session the operator cannot see,
  where "still working" and "stopped, waiting on you" look identical from outside — so silence
  is a stall found only by polling. Every plan tells its executor to ping on any question, on
  any decision, and on completion (including an early stop). Measured across this repo's own
  runs: every consumer-session stall ended with the operator asking rather than the session
  reporting, including one sitting on a blocking question and one that had already FINISHED.
- **A done-when whose PASS you have CHECKED IS REACHABLE.** See [[plan-shape-measured]] for
  the two measured failures that produced this clause and the observation-point rule.
- **A numbered action telling the executor to re-derive this block AFTER THE MERGE.** The merge
  is when a handoff goes stale and nothing else marks that moment: the block just followed
  becomes a description of finished work, and a session that stops there hands the next one an
  instruction to redo it. Carried by **P11**, scoped to live plans. The arm cannot check that
  the re-derivation HAPPENED — that is an act, not a property of the text — so it binds only
  that the plan says to. Fix the COMMAND and not merely the prose: see [[plan-shape-measured]].
- **A numbered action AFTER the re-derivation whose sole job is the FRESH-RESUME CHECK.** The
  re-derivation happens in the working tree; a fresh session resumes from `main` with one
  sentence and reads whatever landed there. Measured at batch 52 of the ledger drain: the block
  was re-derived, the validator green, and the block sat on an unmerged branch, so a fresh
  session would have read the previous batch's block and redone the batch. The step: merge the
  docs commit, read the plan from a fresh checkout of `origin/main` as a stranger, re-run the
  derive block there, assert the next-action list names no id a commit on `origin/main` has
  shipped, run the validator there as the floor. Carried by **P12**, scoped to live plans.
- **A LAST numbered action that hands the plan to a local ai-dlc session, then stops.** Operator
  instruction at batch 52: once the fresh-resume check passes, `ListAgents`; if a local
  `ai-dlc-*` session is found (never the consumer's `graph-*` session), `SendMessage` it exactly
  `READ and FOLLOW docs/plans/<slug>.md` and nothing else; if none is found there is nothing
  further to do. Operator instruction at batch 99: a SPENT session — one that has already run a
  plan — answers with a one-line `REFUSED: …` reply, and on that reply the sender tries the next
  untried qualifying session from the same listing, idle ones first, until one accepts or the
  list is exhausted; only an explicit refusal advances the iteration, silence does not. An
  unspent receiver replies `ACCEPTED <path>` before acting. Once a session accepts, the sender
  has no further work and communicates no further with it. Carried by **P13**, scoped to live
  plans. The RECEIVING session, having been invoked by a session and not by the operator,
  proceeds on the next item(s) its own derivation recommends without stopping to ask, states the
  choice in its first ping, batches multiple items into one release wherever the plan's
  separability conditions allow, and delegates generously so the lead's context stays on plan
  execution.
- **A numbered action that DESIGNATES THE LEAD before anything is dispatched.** Operator
  instruction at batch 236: "if multiple fresh ai-dlc sessions exist that we designate a lead
  session for orchestration", and "I want this to be a standard plan shape going forward." The
  session that accepts the one-liner is the lead; it runs `ListAgents`, surveys every other
  `ai-dlc-*` session for its state, and assigns each available one a cluster as one release after
  scoping. The lead ORCHESTRATES and NEVER BUILDS ("this is the lead session and should be
  orchestrating, not building"), and it alone allocates VERSIONs and backlog ids — measured at
  batch 210, sessions each took the next VERSION with no allocator and releases collided. Owners
  build through hands: an owner makes NO edits ("<owner> is not using subagents", given twice).
  The owner-rules block the lead sends verbatim lives in the plan, in
  `docs/plans/graph-ledger-full-drain.md`'s action of that title, and other plans cite it there.
  The measured train logs are `docs/analysis/b235-release-train.md` and
  `docs/analysis/b236-release-train.md`. The action also carries the six train rules by label:
  RELEASES BEFORE MEASUREMENTS, SHORTEST GATE FIRST, NO IDLE SESSIONS, NO TIMING RUNS ("box load
  should not matter. Stop timing things that don't need to be timed."; one push at a time, no
  slots), RELEASE TEXT IS PREPARED IN ADVANCE and BUNDLE ONLY TO CUT WALL CLOCK (ready releases are collected
  onto one integration branch and gated once, only when that cuts overall wall clock). Carried by
  **P14**, scoped to live plans.
- **A dispatch action that FANS OUT by deliverable, with the adversary's contract pass BEFORE the
  builders spawn.** Operator instruction at batch 101, on a build measured at over an hour serial:
  one builder carried the fix, the fixture, the backlog entry, the docs carriers and four
  independent measurements in nine numbered steps, and the adversary's five contract blockers
  landed after it had started, so finished parts were rebuilt. A subject that ships ALONE is
  one release, not one hand. The plan's dispatch action names the deliverables the contract
  separates and assigns each its own hand: one FIX hand first; on its first commit sha, in one
  spawn block, a FIXTURE hand, a DOCS-AND-ENTRY hand, and a MEASUREMENT hand (timing in a
  detached worktree, consumer rehearsal, reverify diff), each rebasing onto that sha; the lead
  collects by content. The adversary attacks the CONTRACT in its own block before the fix hand
  spawns, and attacks the TIP after collection. Wall clock is the fix plus the longest fan-out
  arm, never the sum.
- **Every hand's brief forbids `rm -rf` on a variable path.** Operator instruction at batch 106:
  an adversary's scratch-tree build ran `rm -rf "$S/$d"` in a loop and the harness stopped it as
  a dangerous delete on a possibly-empty variable, which is the one case that heuristic exists
  for, so it is not to be allow-listed. A hand builds every scratch copy inside one
  `mktemp -d` root under the scratchpad, saves what it cites outside it, removes each
  worktree inside it without `--force`, and deletes the root before its final reply, by its literal
  absolute path; a root that holds a dirty worktree, or that its brief says another agent needs,
  stays, and the hand reports its path and size. The sentence lives in each hand definition under `.claude/agents/`, bound by
  arm A8 of `scripts/validate-claude-rules.sh`.
- **Every hand is spawned from a tracked definition**: `ai-dlc-hand-writer`, `ai-dlc-hand-reader`,
  `ai-dlc-contract-adversary` or `ai-dlc-tip-adversary` under `.claude/agents/`, each carrying the
  time sentence, the `rm -rf` sentence and the script sentence verbatim (arm A8 of
  `scripts/validate-claude-rules.sh`). The plan's designation action names the subagent_types.
  Carried by **P14**, inside the designation action.
- **A brief NEVER says "leave the worktrees in place", and the lead removes every one it
  spawned before reporting the batch closed.** Operator instruction at batch 129, on a measured
  accumulation: **39 agent worktrees, 1.0G**, dating back three days across batches 114-129.
  The `Agent` tool auto-removes a worktree only if it is UNCHANGED, so every hand that writes
  anything leaves one behind permanently — the default is accumulation, and nothing prunes it.
  Three of those 39 were spawned by the batch that found them, by briefs that said in as many
  words *"do not delete the worktrees"* so their evidence would survive collection. **That
  instruction is the defect**: a hand's deliverable is its TEXT and the tree it commits, never a
  directory the lead reads afterwards, so the evidence never needed to outlive the report.
  A brief tells its hand to work in `mktemp -d` under the scratchpad, and the lead runs
  `git worktree remove` over `.claude/worktrees/` at collection — `git worktree remove` deletes
  the DIRECTORY and never the branch, so nothing committed is at risk and the rescue is only
  ever the uncommitted files. Two of those 39 held uncommitted work, one of them a complete
  unlanded fixture; snapshot those before removing. **A locked worktree needs `-f -f`, and the
  lock names a pid — CHECK IT IS NOT A LIVE AGENT before forcing.** A lock naming the
  SESSION's own pid is not a running hand.
  Accumulation is not merely disk: `.claude/worktrees/` is gitignored, so a read-set derivation
  taken while they exist records them into a TRACKED map (`BL-264` — 8512 of 32107 rows), and
  any count over the shipped `.sh` set moves with how many agents happen to be live.
- **Every hand runs on this machine as a background `Agent`.** A writing hand passes
  `isolation: "worktree"`; a read-only hand passes no isolation. The cloud isolation value is
  never used. Every dispatch action's spawn instructions say so. Carried by **P15** of
  `scripts/validate-plan-shape.sh`, over every plan outside `docs/plans/archive/` and every
  `.claude/rules/` file.
- **Before any read-set derivation (`core/scripts/derive-fixture-readsets.sh`), clear the hands'
  worktrees.** Writing hands leave them under `.claude/worktrees/agent-*`: record
  `git status --porcelain` for each, then `git worktree remove` the clean ones, never with
  `--force`. The hazard is the worktree-accumulation bullet above.

None of that is about writing quality. Each one makes the file produce WRONG WORK when
followed literally, which is the only thing a handoff is for.

The opt-out rule — "an instruction that ships its own opt-out is not an instruction" —
also binds every plan written here, but it is NOT restated in this file. It stays in
`CLAUDE.md` because it governs the authoring of `CLAUDE.md` itself as well as
`docs/plans/`, and a rule scoped to `docs/plans/**` cannot fire for the other half of its
own scope.
