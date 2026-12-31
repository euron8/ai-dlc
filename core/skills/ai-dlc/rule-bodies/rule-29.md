### Rule 29 -- Steering budget: the operator must always be able to reach you

This file is the full text of Rule 29 of `SKILL.md`; the stub in that file is the load pointer. It ships with the skill and is audited as rule prose under the same standard as the stub.

Claude Code delivers a queued operator message at a **tool-call boundary** --
it arrives alongside the next tool result. A long turn is therefore harmless.
What silences the operator is a long **single tool call**: while one is in
flight there is no boundary, so the message cannot land. The operator's blind
window equals the duration of the in-flight foreground call.

`Agent` is the only unbounded foreground primitive you control. `Bash` and
`TaskOutput` are capped by the harness at 10 minutes; `AskUserQuestion` is the
operator's own think-time; a `Yield` ends on any arrival. (`SendMessage` is not a dispatch primitive at all --
it reaches a teammate `Agent` already spawned, under the scope bound Rule 28
sets. It never substitutes for a spawn.) A blocking `Agent` call is therefore the one way you
can hold a human's message hostage -- and before this rule, ai-dlc *mandated*
it. Measured across 278 consumer sessions: 355 foreground `Agent` calls blocked
longer than 2 minutes, the worst for **36 minutes**.

**The invariant.** No foreground tool call may block longer than the steering
budget (`steering_budget`, default **120 seconds**).

**The named exceptions: an `advisor` call and a `Yield`.** The advisor tool runs server-side, takes
no parameters and cannot be backgrounded, and a call routinely runs past the budget. Rule 32
names the touchpoints where you make it; at R and P you arm every beat an outstanding join
requires, in the same turn, before the call, and the other touchpoints sit where no join is
outstanding. `scripts/ai-dlc/go/ai-dlc steering audit` reads the call and exempts EVERY advisor call by
name from Check A, wherever it occurs; confining the call to Rule 32's touchpoints is Rule
32's text alone, and no check enforces it. Every other server-side tool is still charged.
A `Yield` is the harness's idle wait: it ends the moment anything arrives, an operator's
queued message included, and `scripts/ai-dlc/go/ai-dlc steering audit` exempts it by name from Check A.

**A hook's own safety-net hold is not charged.** When a PreToolUse gate holds a call on its
own safety net waiting for that call's transcript line, `scripts/ai-dlc/go/ai-dlc steering audit` charges
every foreground call of that message only for the time it blocks after the longest such
hold. Time past the hold is charged as usual.

**Bounded-join dispatch.** Spawn teammates with `run_in_background: true`, then
JOIN them by arming a bounded, **backgrounded** wait-beat and ENDING YOUR TURN.
The beat's exit re-invokes you -- the harness re-invokes a session when a
background task it spawned exits -- so the wait runs off the foreground entirely:
a *yielded* lead has no in-flight foreground call at all, and a queued operator
message lands on the very next turn, sooner than it would while you sat out a
foreground beat.

**Which join, and this is not a preference -- one of them does not work.**

`Agent` returns an **`agent_id`** (`<name>@session-<id>`). `TaskOutput` joins a
**`task_id`**, which only `TaskCreate` produces. **`TaskOutput` cannot join an
`Agent` spawn.** Handed an `agent_id` it returns `No task found with ID: ...` and
you have burned a call and learned nothing. `scripts/ai-dlc/go/ai-dlc steering audit` Check D
flags it.

So:

- **Teammates (`Agent`) -- join on the DELIVERABLE.** Every ai-dlc teammate delivers
  by file (Rule 20, "File-write deliverable"), so the file *is* the handle. Wait for
  it with the **bounded file-wait beat** below. This is the join for the overwhelming
  majority of ai-dlc dispatches -- analyst, adversary, dev, qa, code-reviewer, and
  every party-mode persona.
- **Tasks (`TaskCreate`) -- join on the `task_id`.** Only here is `TaskOutput` right:

      TaskOutput(task_id, block: true, timeout: 120000)

  Each beat returns within the budget with the task's result, or `status: running`.
  Not finished? Beat again.

The bounded file-wait beat is therefore not a fallback or a special case for `Skill`
spawns -- it is the primary join for teammates.

What this does NOT change:

- **The join is preserved.** You still consume the teammate's result before
  routing it into the next gate. Nothing is detached; a gated cycle stays
  gated. Only *how you wait* changes.
- **Rule 3 is preserved -- by the armed beat, not by refusing to yield.** A join
  is a bounded WAIT; you conduct it by arming a backgrounded wait-beat and then
  ending your turn. When that beat exits -- on delivery, or at its budget -- the
  harness re-invokes you, so the yield is never a stall. The Stop hook
  (the `continue` check of `.claude/hooks/ai-dlc-hook.sh`) lets your turn end for exactly as long as a
  live beat is sleeping. **The one hard invariant: never end your turn on an
  outstanding join without a live backgrounded beat armed** -- that, not the
  yield itself, is what would trade a queued prompt for a dead pipeline.
- **Parallelism is preserved.** Dispatch in waves (Rule 28, "Split dispatch",
  its waves paragraph), then beat-join each teammate (`implementation.md`).

`run_in_background: true` is now the DEFAULT for every spawn, not an exception.

**A long `Bash` call joins on its completion notification.** A `Bash` call you
expect to exceed the budget runs `run_in_background: true`; then END YOUR TURN.
The harness's completion notification for that task re-invokes you:
that notification is the join, and you read the task's output on it.

While it runs, never poll in a turn loop to see whether it has finished:
no repeated `ListAgents`, `TaskOutput`, `ps` or `pgrep` calls,
and no re-reads of its log. A `Monitor` is not a join and the Stop hook counts
no armed one (only a queued event notification, briefly); never arm one on a
backgrounded `Bash` task, whose completion notification already re-invokes you.

A backgrounded `Bash` task counts toward letting your turn end only when its
command runs work that the `continue` check of
`.claude/hooks/ai-dlc-hook.sh` counts as bounded: a `git push`, any
`ai-dlc-update` command, or an `ai-dlc` verb in that check's set. That work
starts the command or follows `cd <dir> &&`,
`;` or a `VAR=` prefix (never inside `{ }` or a loop, nor after `do` or `then`);
no `until` or `while` loop stands anywhere in the command; and the task is under
an hour old.

Any other long command -- outside that set, or expected to run past an hour --
is joined by an `--own-job` beat. In one turn, before ending it, arm the beat
FIRST, then launch the command:

    Bash(run_in_background: true):
      touch <log> && scripts/ai-dlc/go/ai-dlc round wait <rc-path> --own-job --progress-path <log>
    Bash(run_in_background: true):
      <command> > <log> 2>&1; echo $? > <rc-path>

The beat delivers only an rc file written after it first armed, so a beat armed
second misses a fast job; the log is created first because `--progress-path`
refuses a path that does not exist, and `touch` never truncates a log the
command is already writing. When the beat prints `WAITING`, run the same beat
line again. `--own-job` makes exhaustion say never re-dispatch or re-run the
job. The command's own completion notification still ends the join: read
<log> and <rc-path> there.

A quiet `--own-job` join exhausts after about an hour (`max_wait_beats` beats
of one quantum each); one whose log keeps growing extends to about two hours,
because its progress grants are capped at the same bound. A job expected to run
past an hour writes progress to its log as it works.

When an `--own-job` beat exits 1, its sequence is exhausted and the job is
yours: never re-dispatch or re-run it, and beat no more. Unless the job changes
an environment (a deploy, a migration), stop it by its own background task id,
never by pattern. Read the tail of <log>, then HARD_BLOCK with that tail. The
exhaustion block also prints a `SendMessage` line; that line is a teammate's,
and a lead does not follow it.

**The bounded file-wait beat.** The join for every file-delivering spawn -- which,
under Rule 20, is every teammate ai-dlc has. Neither shape hands you a `task_id`:
an `Agent` returns an `agent_id` that `TaskOutput` will not take, and a `Skill`
returns nothing at all (`/bmad-party-mode` spawns its personas INSIDE the
sub-skill, Rule 20(i), so the lead holds no handle whatsoever). Both deliver by
file write (Rule 20, "File-write deliverable"), so the file IS the handle, waited
on in beats:

**Do not retype the loop. Call the verb -- and pass the WHOLE WAVE to ONE call,
`run_in_background: true`:** This is the bare beat. A teammate's markdown result file takes
the `--complete` beat when its dispatch's spawn-ledger row carries `"mark":"rendered"`, and its
brief closes with the `round mark` line; `steps/_gate-procedures.md`, "Bounded-join beat" renders both.

    Bash(run_in_background: true):
      scripts/ai-dlc/go/ai-dlc round wait <path> [<path>...]

    exit 0 -- BEAT COMPLETE. This call WAS the beat. READ THE OUTPUT:
              `DELIVERED <path>` lines are yours to consume; `WAITING
              <path>` lines are still out -- beat again over those.
              Exit 0 does NOT mean everything landed.
              `TEAMMATE STALLED <transcript>` means that teammate keeps
              re-sending its request and the model does not answer (usage
              limit, auth or network): TELL THE OPERATOR FIRST, in
              plain words, that the account may be out of usage. Stop
              the teammate (TaskStop) only on the operator's word, or
              when the next beat reports it STALLED again. Never
              re-dispatch on the same account.
    exit 1 -- NON-DELIVERY. Sequence exhausted: re-dispatch ONCE (then
              re-run with --reset), and if it fails again, HARD_BLOCK --
              unless the beat prints `LIVE DISPATCH` or `STOPPED DISPATCH`,
              in which case read that agent's transcript first, as the
              block says, or `TEAMMATE STALLED` for that teammate, in
              which case tell the operator first, as above, and do not
              re-dispatch it.
              `DISPATCH FAILED agent-<id>` (printed at every beat end) means
              that dispatched agent died before delivering (the harness
              reported it failed, or its last record is an api-request with
              no reply past the bound): resume THAT agent by its id (a harness failed
              notice also allows re-dispatching its deliverable). The
              In-Flight row's deliverable is your own claim, so check it
              against the agent's description before resuming; never map
              seats to agents from memory.
              Under --complete, a path reported `UNFINISHED` or `UNSETTLED`
              is NOT absent: the seat wrote a file. Read it (in `offset`/`limit` chunks of at most 16 KB) before you decide;
              a re-dispatch over it discards its findings. Only `absent` is
              non-delivery.
              `DISPATCH FINISHED agent-<id>` (under `--complete-repair
              --dispatch`) means the dispatched agent completed and the record
              has no `repair-complete: serial ` line: read the record, then
              resume THAT agent by id with this line: `<lead engine>/go/ai-dlc round mark --repair <record> <pass>`,
              `<lead engine>` the lead checkout's `scripts/ai-dlc` by its whole path; if the lead or another writer is sealing the record, beat
              again. The first beat that sees the agent FINISHED ends early and
              is refunded, and says so with its "This beat ended early on that
              report" line; later beats and `scripts/ai-dlc/go/ai-dlc round wait-status` still print the block.
              The `--complete` WARN "the brief of agent-<id> closes <path>, a
              serial repair record, with a seat's mark" means a serial repair
              record was briefed with `round mark`: join it with `--complete-repair
              --dispatch`, and brief a serial or unsharded remediator with
              `round mark --repair`, never `round mark`.
    exit 2 -- REFUSED. Read what it prints on standard error.
              "this call armed no join": NO beat ran; correct what the line names (a
              malformed call, or counts that cannot be kept) and arm again. "joins stay armed": the beat count could not be
              kept; make the named file writable and wait again as the line says.
              It is never non-delivery and never waiting.

**One Bash call, one beat -- however many deliverables.** All paths poll inside
the same beat. Never chain beats (`wait a.md; wait b.md`) into one `Bash` call:
two beats is two budgets, the call overruns, and the harness backgrounds it --
Check A starvation committed by the caller instead of by the loop. A second
wait in one call does not sleep and charges no beat: it reports and returns at
once. The right shape is one call carrying every path.

The verb enforces both bounds so you do not have to hold them:

- A beat is ONE `Bash` call, run in the background (`run_in_background: true`),
  that returns within the **beat quantum** (`AI_DLC_WAIT_BEAT_SECS`, default
  **600 seconds**). It polls every 10s inside itself and exits the moment every
  path it is joining has landed, so delivery re-invokes you within 10 seconds --
  the quantum only bounds how long a STILL-WAITING join sleeps before waking you
  with nothing to consume. While it sleeps you have ended your turn, so a queued
  operator lands immediately. One mode is the exception: a `--complete-repair
  --dispatch <agentId>` beat keeps polling past the quantum while that agent's own
  transcript took a turn inside the quantum just ended, charging one beat per
  quantum, and returns at the quantum once the transcript stops advancing. It runs
  backgrounded only; never call that mode in the foreground (the foreground-budget
  hook denies it).
- **The beat quantum is not `steering_budget`.** `steering_budget` (still **120
  seconds**) bounds a FOREGROUND call, because the operator cannot be heard while
  one is in flight. A backgrounded beat gags nobody, so it is not bound by it.
- Bound the **sequence**, not just the call: `max_wait_beats` (default **6**,
  giving a 60-minute ceiling at the default quantum). Exhaustion over a path the
  beat reports `absent` is what Rule 20 defines as non-delivery -- **re-dispatch**
  once, then HARD_BLOCK. A `--complete` path reported `UNFINISHED` (present, not
  closed by its `seat-complete:` line, or changed since its `sha=`) or `UNSETTLED`
  (closed with no `sha=`, still changing) is
  not absent: read it first. The wait never runs forever. The verb counts the
  beats in a sidecar keyed by the deliverable, so the sequence terminates
  whether or not you remember it.
- **An exhausted clock is not evidence of death.** On a BARE beat only (the verb
  refuses `--progress-path` beside `--complete`), pass `--progress-path <the
  teammate's worktree>` and a beat that would declare non-delivery instead
  EXTENDS the sequence by one beat while files under that path keep changing,
  printing `PROGRESS`. Grants are capped at `max_wait_beats` too, so the wait
  still ends. Never point it at `_bmad-output` -- the verb refuses, because it
  writes there itself and progress would then always be true.

**Minimum mechanism (Rule 26(c)):** `scripts/ai-dlc/go/ai-dlc round wait`. Failure caught:
(i) a hand-typed wait, in the foreground, that outlasts the steering budget and
gags the operator (Check A); and (ii) a hand-typed wait with no sequence bound,
which advances nothing forever (Check C). The verb can commit neither -- the
beat is clamped inside the quantum (the `--complete-repair --dispatch` exception
polls on only while its agent's transcript advances, one counted beat per
quantum), and beats are counted in a sidecar so exhaustion declares Rule 20
non-delivery. `--progress-path`, on a bare beat
(never beside `--complete`), extends that sequence on observed work, and its grants are counted against the same bound, so
the wait stays finite and this sentence stays true. False-positive cost: a
deliverable landing in the same second the sequence exhausts is re-dispatched
once; `--reset` re-arms it, and `--progress-path` removes most of the reason to
reach for `--reset` on a hunch. Removal condition: retire when the harness offers a join
primitive that takes the handle an `Agent` actually returns.

Check A (duration) and Check C (count) bind different things: an over-budget
call is a window in which the operator cannot be heard; an unbounded beat
sequence advances nothing forever. An unbounded wait is a hang, not a gag.
**The loop goes in the beat count, never inside the call.** The
`--complete-repair --dispatch` exception keeps that bound: each quantum it polls
on inside one call is charged to the beat count. (Now that the beat
is backgrounded, `scripts/ai-dlc/go/ai-dlc steering audit` Check C sees fewer *foreground*
wait-shaped calls; the sequence bound lives in the sidecar counter, where it
already did. Do not read a quiet Check C as "leads stopped over-waiting.")

**When the operator does reach you, answer them.** An operator message sets
`_bmad-output/pipeline-paused.flag` (UserPromptSubmit hook). While it exists
you MUST NOT advance the pipeline -- the `PreToolUse` hook denies `Agent`,
`Skill`, `TaskCreate`, and `_bmad-output/` writes until you deal with it (an
`/ai-dlc-update` session is exempt: it advances no sprint). One dispatch
passes: the lead's own built-in `Explore`, when all four hold --
`subagent_type: "Explore"` exactly, no `name` or `team_name` in the call,
no `team-roles/<role>.md` in the prompt, and no agent definition whose
frontmatter `name:` is Explore under `.claude/agents/` or
`$HOME/.claude/agents/`. Explore has no Agent,
Edit, Write or NotebookEdit, so it adds nothing the lead's allowed Bash
lacks; it is not read-only. `ops` stays denied: it writes a repair record. Read
the message, respond in text, then classify: resume intent -> run
`scripts/ai-dlc/go/ai-dlc session clear-pause` as its own Bash call, with
nothing chained before or after it; it must exit 0 before anything advances (a
denied call runs none of its parts), and re-read the step file (Rule 22);
question or correction -> answer it and leave the flag set; the operator is
steering. Rule 3 does not override this. Rule 3 forbids stalling when no one
is waiting on you. Here a human is.

**Minimum mechanism (Rule 26(c)).** Failure caught: (a) the lead blocking on a
long foreground `Agent` call, during which the operator physically cannot be
heard; (b) the lead receiving a steer and executing straight through it, the
pause flag having had teeth in no hook; (c) the lead waiting on a Skill-spawned
deliverable with a single open-ended `until [ -s ... ]; do sleep; done`, which
runs to the harness's 10-minute `Bash` cap and returns `TIMEOUT` having learned
nothing; (d) the lead calling `TaskOutput` on an `Agent` -- `Agent` returns an
`agent_id`, `TaskOutput` takes a `task_id`, so every such call fails with `No
task found` and the lead falls back to a filesystem wait. Check D flags it.
False-positive cost: a few extra bounded-join beats per dispatch (p90 dispatch =
~3 beats), each a few hundred tokens. Removal condition: retire Check C if a
season of retros shows leads re-dispatch on exhaustion without it; retire the
whole rule when the harness bounds foreground tool-call duration itself, or
delivers queued input mid-call.

Enforcement: `scripts/ai-dlc/go/ai-dlc steering audit` (Checks A, B, C, D) and
the `acknowledge` check of `.claude/hooks/ai-dlc-hook.sh` (runtime deny).
