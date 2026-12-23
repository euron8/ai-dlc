---
name: _dispatch-protocol
description: The teammate-dispatch protocol invoked by reference from implementation.md step 2 — worktree-explicit dispatch, the bounded-join mandate, prompt-cache discipline, and the per-dispatch pre-flight checks — extracted so its body stays out of the per-story read path and loads only at the dispatch seam
---
<!-- STEP_LOADED_TOKEN: dispatch-protocol -->

# Dispatch Protocol (invoked by reference)

This file is the full text of the dispatch protocol that `implementation.md`
step 2 "Create Agent Team" invokes — it is NOT a pipeline step and has no
`nextStepFile`. A step file loads it `READ AND FOLLOW`-style when it says
"run the dispatch protocol" before spawning teammates. `implementation.md`
carries a one-line forwarding pointer at this text's former location.

It ships with the skill and is audited as pipeline-step prose under the same
standard as the step file that points at it.

**Worktree-explicit dev dispatch.** The Agent tool's
`isolation: worktree` parameter is NOT a reliable isolation mechanism
when combined with `subagent_type: general-purpose` — multiple parallel
devs collapse into shared CWD and branch-thrash each other. Lead MUST
follow the worktree-explicit dispatch protocol:

0. Lead MUST commit all planning artifacts the dev needs (story
   files, analysis docs, sprint-status.yaml) to the sprint branch
   BEFORE pre-creating any dev worktree. The worktree base MUST
   contain the canonical story file by construction; a worktree cut
   from a HEAD that predates the artifact commit strands the dev
   without its story spec and forces teardown + recreate. Violation:
   dispatch rework; surface at retro.
1. Lead pre-creates a physical worktree per dispatched story BEFORE
   issuing the Agent call, with one command from the lead checkout:
   `scripts/ai-dlc/dispatch-story.sh s<N>-<story-index> <base>`, for example
   `dispatch-story.sh s323-3-1 dev/sprint-323/story-3-0` (the index joins its
   parts with `-`, never `.`). `<base>` is the sprint-branch HEAD, or the
   predecessor story's dev branch tip for a by-content dependent story.
   It checks `gh auth status`, runs the suite-admission probe when
   AI_DLC_SUITE_ADMISSION_PROBE is set and no `s<N>-*` record carries `dispatch:`
   yet (a REFUSED exit 3 goes to the operator; `dispatch-story.sh` header step 1b), runs
   `git worktree add <repo>-s<N>-story-<X> -b dev/sprint-<N>/story-<X> <base>`,
   records that sha as the story's dispatch
   (`scripts/ai-dlc/merge-review-shards.sh --record-dispatch s<N>-<story-index> <base>`),
   writes the dispatch transition through `story-transition.sh --no-seam` (no
   `SEAM-C:` line: the lead's per-transition Seam C check runs after the Agent
   call), and prints the brief skeleton, whose first line is the `Deliverable:` line.
   A rework re-dispatch runs only the record call again and the first value is
   kept (`RECORD-KEPT:`).
2. Dev branches MUST branch off the current sprint-branch HEAD at
   dispatch time. The lead MUST NOT branch dev worktrees off `main`
   unless the sprint branch has not diverged from main.
3. The Agent call MUST set `mode: "bypassPermissions"` and include
   the worktree absolute path in the prompt. Every absolute path the
   prompt carries is that worktree path or a path inside it (see 7),
   apart from the lead checkout's `scripts/ai-dlc` path, which the brief
   carries as `<lead engine>` when the teammate runs in a worktree and
   must run the lead's engine. The brief carries
   two standing lines, in the dispatch template like 6:
   - Every git command the dev runs is
     `git -C <worktree absolute path> <cmd>`, or the dev `cd`s into the
     worktree on EVERY Bash call, because a teammate's working directory
     resets between calls. A first-action `cd` alone is not compliance.
     Failure caught: a later `git add -A` or `git commit -a` that lands on
     whatever branch the primary tree has checked out. False-positive
     cost: none. Removal condition: only if a teammate's working
     directory begins persisting across Bash calls.
   - The dev works only the story it was dispatched for, one story per
     dispatch, and never claims another from a task list; finished early,
     it sends its report with `SendMessage` `to: "main"` and goes idle.
     Failure caught: a dev claiming a second story inside a worktree cut
     for the first, outside the lead's merge and gate order.
     False-positive cost: an idle dev the lead re-dispatches. Removal
     condition: none while one worktree is cut per dispatched story (1).
4. On story completion, the lead merges the dev branch into the
   sprint branch and removes the worktree:
   `git merge dev/sprint-<N>/story-<X> && git worktree remove <path>`
5. If merge conflicts arise, the lead resolves them — not the dev.
6. Every dispatch brief into a worktree (dev, code reviewer, or QA)
   MUST include this standing line: "Never run `git stash` or `git
   stash pop` inside this worktree. All worktrees under one repository
   share a single stash stack, so a stash or pop here can surface or
   consume an UNRELATED stash from another worktree. For a before/after
   base compare, use `git worktree add --detach <base>` instead." Keep
   it in the dispatch template, not per-sprint prose the lead must
   remember to re-add. Failure caught: a cross-worktree stash collision
   that silently mutates another dev's working tree. False-positive
   cost: none — an isolated alternative (`--detach`) is provided.
   Removal condition: only if worktrees under one repository stop
   sharing a single stash stack (a git invariant today).
7. A worktree-isolated teammate's deliverable path is ALWAYS inside
   its OWN worktree, never in the primary tree. Its brief names it as
   `<deliverable>`, the ABSOLUTE path inside that worktree and never under
   its `_bmad-output/planning-artifacts/`; the beat watches that same
   absolute path (`_gate-procedures.md`, "Bounded-join beat"). The lead MUST
   NOT ask it to write outside that worktree, and MUST NOT name a
   primary-tree path for a file the teammate is to produce. Naming two
   roots for one file in one sentence — "write to `<worktree>/…/x.md`,
   resolved relative to the primary tree" — is satisfiable in neither
   reading, and the teammate correctly writes inside its own worktree.
   The lead reads the file from the primary tree AFTER merging the dev
   branch (step 4), and translates the path itself if it needs one.
   Two consequences, and both have to be stated because the second is
   where the cost landed:
   - **Do not arm a `wait-for-deliverable.sh` beat on a primary-tree
     path for a worktree dispatch.** That path cannot exist until the
     merge, and the merge is downstream of the join, so the beat can
     never be satisfied. Join on the WORKTREE path, or join on nothing
     and read the file after step 4.
   - **A beat reporting non-delivery is not evidence the teammate is
     working.** Before re-arming the same beat a second time, check
     teammate liveness directly; an idle teammate with an absent
     deliverable is a diverged path, not a slow one.
   Failure caught: a dev completed its fix in ~7 minutes and went idle
   while the lead's beat watched a primary-tree path, re-armed twice,
   and the real state took three separate reads to reconstruct. The
   equivalent warning already existed in `team-roles/adversary.md`,
   which is the ONE role told never to run worktree-isolated — so it
   sat where it could not fire. False-positive cost: none, the lead
   loses no capability it had. Removal condition: only if a
   worktree-isolated agent's absolute paths begin resolving against
   the primary tree.

**Bounded-join dispatch mandate (Rule 29).** A gated story-dev cycle is
synchronous: the lead's immediate next action reads the dev's result
and routes it into gate-1. That JOIN is mandatory and unchanged. What
is forbidden is waiting for it in a single blocking Agent call, which can
run for tens of minutes. While that call is in flight there is no tool
boundary, so a queued operator message cannot be delivered: the human is
locked out for the duration.

The lead MUST therefore dispatch teammates with `run_in_background: true`
and JOIN on the **deliverable file**, not a `task_id` — conducting that
join by arming a **backgrounded** wait-beat and ENDING THE TURN.

A dev, code-reviewer, and qa are all `Agent` spawns. **`TaskOutput`
cannot join an `Agent` spawn** (Rule 29, "Which join, and this is not a
preference") — it takes a `task_id`, which only `TaskCreate` produces.
Every ai-dlc teammate delivers by file (Rule 20), so the file IS the
handle. Wait on it with Rule 29's **bounded file-wait beat**, run in the
background — do not retype the loop:

    Bash(run_in_background: true):
      scripts/ai-dlc/wait-for-deliverable.sh <path> [<path>...]

That is the bare beat. A teammate's markdown result file takes the brief's
closing `--mark` line and the `--complete` beat whenever its dispatch's
spawn-ledger row carries `"mark":"rendered"`, exactly as
`_gate-procedures.md`, "Bounded-join beat" renders both; copy them from
there, never retype them.

Then END YOUR TURN. The beat sleeps off the foreground; when it exits the
harness re-invokes you with its result. Branch on the exit code THEN:

    exit 0 — BEAT COMPLETE. Read the output, do not infer from the code:
             `DELIVERED <path>` — consume it, route into gate-1.
             `WAITING <path>`  — re-arm the beat (Bash,
             `run_in_background: true`) over the still-pending paths and
             yield again. Do NOT foreground-poll, do NOT narrate-then-stop.
             A beat that is still waiting exits 0; that is not a failure.
    exit 1 — NON-DELIVERY. Re-dispatch ONCE (--reset), then HARD_BLOCK — unless the
             beat prints `LIVE DISPATCH` or `STOPPED DISPATCH`, in which case read
             that agent's transcript first, as the block says, or `TEAMMATE STALLED` for
             that teammate, in which case tell the operator first and do not re-dispatch it.
             `DISPATCH FAILED agent-<id>` — that dispatched agent died before delivering
             (harness failed notice, or an api-request with no reply past the bound):
             resume THAT agent by its id (a harness failed notice also allows
             re-dispatching its deliverable). The In-Flight row's deliverable is your own
             claim, so check it against the agent's description before resuming; never
             map seats to agents from memory.
             `DISPATCH FINISHED agent-<id>` (under `--complete-repair --dispatch`) — the
             dispatched agent completed and the record has no `repair-complete: serial `
             line: read the record, then resume THAT agent by id with its
             `--mark-repair <record> <pass>` line; if the lead or another writer is sealing
             the record, beat again. The first beat that sees the agent FINISHED ends early
             and is refunded, and says so with its "This beat ended early on that report"
             line; later beats and `--status` still print the block. The `--complete` WARN "the dispatch guard recorded a `--mark`
             (seat-complete:) invocation on <T> in agent-<id>'s brief" means a serial repair record was briefed
             with `--mark`: join it with `--complete-repair --dispatch`, and brief a serial or
             unsharded remediator with `--mark-repair`, never `--mark`.

**The one hard invariant: never end your turn on an outstanding join
without a live backgrounded beat armed.** The armed beat IS your own
re-invocation; a yield without one is a dead pipeline. While a beat is
live the Stop hook (`ai-dlc-continue.sh` Check 2b) allows the turn to
end — a yielded lead is reachable *immediately*, better than mid-beat,
not worse.

**Each beat names every outstanding path at once** (Rule 28, "Split
dispatch", says how large a wave may be). Pass every outstanding
teammate's deliverable to a single invocation — they poll inside the
same beat. A refill launched while that beat runs gets its own beat over
only its new paths, never a `--reset` of the live one. Never chain beats (`wait a.md; wait b.md`) into one `Bash`
call: two beats is two budgets and the call overruns.

The script bounds the sequence for you (`max_wait_beats`, default 6, giving a
60-minute ceiling at the default beat quantum).
The lead consumes the deliverables and routes them into gate-1 exactly
as before; nothing is detached and no gate is skipped.

The deliverable path for each teammate is the one recorded in the
snapshot's **In-Flight Teammates** row at dispatch — the same path, and
the same handle, that survives a compaction.

A blocking (`run_in_background: false` / omitted) dev dispatch is a
lead-conduct retro finding: it reintroduces a window in which the
operator cannot be heard. `scripts/ai-dlc/validate-steering-budget.sh` fails
the gate on it.

**Bounded-join ≠ serial execution.** The beat governs HOW the lead
waits on a dev, NOT how MANY run at once. This is Rule 28's "Split
dispatch" files axis applied to dev work. Waves follow REAL CONTENT
DEPENDENCY only. Stories that write one source file run together, each in
its own worktree, and merge at close; a shared file is not a
reason to serialize them. A story that depends on a predecessor's content
(its gate-1 reads the predecessor's output) starts from the predecessor's
dev BRANCH tip, not after the predecessor merges and gates:
`dispatch-story.sh s<N>-<story-index> <predecessor branch>`. The one stated
exception is Rule 28's protected-path serial rule: protected-path editors
run one at a time. Every other story is dispatched at once, in one wave.
Parallelism comes from per-story worktrees plus the join.
Before the first dispatch the lead MUST emit, as a written planning output,
a **story dependency-DAG + wave plan**: for each story, the files it owns
and the stories it depends on by content, with wave grouping derived from
it. Every story not in wave 1 gets a `held:` line when the plan is written,
its unblock action naming its predecessor branch. The plan states the
sprint's earliest close, copied from the `EARLIEST-CLOSE` line of
`scripts/ai-dlc/validate-ac-falsifiability.sh --stories-dir <stories dir>`
only from a run that exits 0, never computed by hand. A default-to-serial dispatch the operator must
challenge to parallelize, or a missing / after-the-fact wave-DAG, is a
lead-conduct retro finding.

Each held story's hold is written to the snapshot in the grammar of the
`scripts/ai-dlc/validate-held-stories.sh` header when the wave plan is
written. A content hold names only predecessor dev branches
(`dev/sprint-<N>/story-<index>`); any other prerequisite is its own hold
line; an ordering-only edge writes no hold. The validator reports a story
whose every predecessor is met as UNBLOCKED, with its dispatch and close
commands, at the next `--activity` call (every story-transition /
snapshot-update with --activity).

The wave plan's holds for `needs_tip` edges are the lines printed by
`scripts/ai-dlc/sprint-status.sh list-edges --holds`, run as printed (each line
carries `bash scripts/ai-dlc/snapshot-update.sh ...`) and never retyped. Merge-order edges need no record; gate-ancestry edges are `needs_tip`. Close a hand-written hold for an edge that has a rendered one.
`validate-held-stories.sh` reports MISSING-HOLD, UNDECLARED-HOLD and
EDGE-INVALID against the grammar in its header; run the `run:` line it prints
under the first two.

**Minimum mechanism (Rule 26(c)) — the wave-DAG planning output.**
Failure caught: silent over-serialization — stories queued behind a chain
they share no content dependency with, or behind a predecessor's merge and
gates when its branch tip was enough, wasting wall-clock and parallel
capacity. False-positive cost: one written dependency-DAG + wave grouping
per sprint before dispatch. Removal condition: retire once dispatch
parallelism is derived mechanically from a per-story file-ownership
manifest rather than lead judgment.

**Dispatch-prompt cache discipline.** When dispatching multiple
teammates (parallel devs, or a dev plus QA on the same story), order
each dispatch prompt as a **stable shared block first, variable tail
last**. The shared block — sprint conventions, architecture pointer,
the Rule 19(b) role-contract line (*"Your operating contract is
`.claude/team-roles/<role>.md`. Read it and follow it as your FIRST
action before any other work, reading it with native Read in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`."*) on a dispatch that does not select the role's rendered definition (a selected definition carries it, Rule 19(b)), branch/merge protocol — MUST be byte-identical across every
dispatch of the same role in the sprint. Put only the per-story content
(worktree path, story id, acceptance criteria, dev-brief findings)
after it. Prompt-cache entries are content-addressed: an identical
leading block means the first dispatch writes it and every later
dispatch reads it from cache instead of re-writing. Reordering or
re-wording the shared block per dispatch defeats this and forces a
cold write on each spawn.

**Round-dispatcher brief.** A round that Rule 28 "A wide round is run by
a round-dispatcher" names goes out through this brief. Outside a party
round the lead writes each member's brief, verbatim as the step file renders it (its
role-contract line when the brief carries one, its `role:` line, which
the dispatch guard reads under THE ROLE LINE, its `shard:` line and its
`--mark` line), to
`_bmad-output/planning-artifacts/s<N>/rounds/<round>/<i>.brief`, and the
dispatcher brief LISTS every brief path and states their count, and never carries a prompt block `gen-round-briefs.sh` printed; the
dispatcher never globs that directory, because a reused round name would
spawn an earlier round's briefs. The dispatcher is spawned with no `name`
and no `subagent_type`, and its own brief names no `team-roles/` path and
carries no `role:` line and no `shard:` line, since the dispatch guard binds
a spawn to the first role file its prompt names or, when it names none, to
its `role:` line. A convergence pass after the series'
first lists only the briefs for the parts `merge-adversarial-shards.sh [--document | --subject] --derived-map` prints plus
the cross agent (files mode prints the full map with a `full width:` reason; document and subject modes narrow by part digest and print the full map only with a `full width:` reason). Copy the block below, stable block
first; only the tail varies per round.

    You are a round-dispatcher. Spawn every member below, the cross
    agent included, with the `Agent` tool, `run_in_background: true`, no `name`, the member's
    role as `subagent_type` and, as `prompt`, the three lines
    `role: <role>`, `Brief: <brief path>` and `Read that brief file whole and follow it.` for a brief under
    `_bmad-output/planning-artifacts/` of at most 16384 bytes that names no `team-roles/` path, otherwise the
    bytes of its brief file, in waves exactly as Rule 28 "Waves" and "A rejected
    spawn is undelivered" say. Join them with FOREGROUND Bash calls,
    each `timeout: 600000`, never `run_in_background`:
    `AI_DLC_WAIT_BEAT_SECS=540 scripts/ai-dlc/wait-for-deliverable.sh --complete [--shard-header <axis>] --since <epoch> --dispatch <agentId> --dispatch <agentId> ... <path>...`
    (one `--dispatch` per member). Pass `--shard-header <axis>` with the tail's Axis, `convergence`
    or `elicitation`, and omit it when the tail's Axis is `none`.
    Never set `AI_DLC_MAX_WAIT_BEATS` and never pass `--reset`.
    Re-call the beat while any path reads WAITING or PROGRESS; at each
    return read the queued exits, release undispatched members into
    freed slots and re-dispatch a held rejected set. Do not end your
    turn until every path is DELIVERED, MISSING, FAILED, REJECTED or
    UNLAUNCHED. Never re-dispatch a member that launched: a path the
    beat reports NON-DELIVERY is written MISSING. As your last act, in ONE
    write, write the return file: one line per member path,
    `DELIVERED|MISSING|FAILED|REJECTED|UNLAUNCHED <path> <agentId|->`,
    a MISSING line ending in the beat's kind for that path
    (`absent`, `UNFINISHED`, `UNSETTLED` or `UNCHANGED`), and one
    `rejected: <description> cap=<N>` line per refusal you received.
    Return at once, the rest REJECTED or UNLAUNCHED, when you hold a
    rejected or undispatched set and no member of yours is live. Run
    no merge, judge nothing, edit no artifact, and send nothing with
    `SendMessage`.

    A member's task-notification is not a turn's work, before or after
    the return file is written: the beat reports its path. Post no
    status line, restate none of its findings or counts, and re-check
    or read nothing; your next act is the beat, or ending the turn
    once the return file is written. Three are acted on: one whose
    status is failed, the first exit since a spawn was rejected while
    you hold that rejected set, and an exit while members remain
    undispatched.

    ---
    Round: <round>. Epoch: <epoch>. Axis: <axis>. Return file:
    _bmad-output/planning-artifacts/s<N>/rounds/<round>.return
    Members (<count>), one `<role> <brief path> <deliverable path>` per line:
    <role> <brief path> <deliverable path>

The lead's beat over the return file carries `--dispatch <dispatcher agentId>` (Rule 28, "The round's epoch is written down before wave 1.").

**A party round through this brief.** The lead writes no seat brief by
hand: `scripts/ai-dlc/gen-round-briefs.sh --round party` with
`--out-dir _bmad-output/planning-artifacts/s<N>/rounds/<round>` writes
`<seat>-<ordinal>.brief` and `<seat>-cross.brief` there, in place of
`<i>.brief`. Each Members line carries the three fields of one
`members.tsv` row, space-separated, one row per line in its order.

**A repair round through this brief.** A sharded repair round goes out
through this brief with one remediator brief per part, `Axis: none`, and
each member's part file as its deliverable path. The lead runs the round's
`join-remediator-shards.sh` over the parts once the return file is
written. Each member joins as its own writer, and a member's own subagent
folds into that member, never into the dispatcher (Rule 28, "A wide round
is run by a round-dispatcher.").

**Dev-brief bug-class checklist.** When the dev-brief includes a
bug-class finding from the code-reviewer (see `code-reviewer.md`
bug-class audit mandate), the dev MUST grep for same-shape call-sites
listed in the finding and verify each one in the fix commit. The
dev record MUST cite the grep command and match count. Partial
enumeration (fixing the reported instance but not grepping for
siblings) fails gate-validation.

**Canonical-story-file pre-flight check before dev dispatch.** Before
dispatching dev for any story, the lead MUST verify two conditions:
(a) the canonical story file exists at
`_bmad-output/planning-artifacts/s<N>/stories/story-<M>-*.md`, where `<M>`
is the story INDEX and the sprint comes from the directory — a story file
carries no sprint token; (b) the
canonical story file is reachable on the dev's branch base (on `main`
or merged into the sprint branch before dev spawn). If (b) fails
because the canonical spec lives on an unmerged PR, the lead MUST
either merge that PR first or pin the dev branch base to a commit
that includes it. Dispatching dev without both conditions satisfied
is a story-scope failure mode. Violation fails gate-validation
Check 22 on detection at the implementation gate.

**Dev-dispatch exploration budget.** Every dev brief MUST bound
exploration and force an early write. The brief MUST state: (a) an
explicit read ceiling (default: ≤15 file reads before the first code
write); (b) a mandatory early-scaffold commit — commit function
signatures and file structure before filling bodies, so a mid-work
interruption loses body-fill, not the entire output; (c) if the dev
nears its budget without committed code, it MUST priority-order the
remaining acceptance criteria, implement top-down, and report
DONE-vs-REMAINING per AC. A brief omitting (a)+(b)+(c) is
dispatch-incomplete.
