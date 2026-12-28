---
name: handoff
description: The human-requested (path a) handoff procedure — stop teammates, commit, finalize snapshot and push to origin, emit resume line, pause. Loaded at a handoff seam; terminal.
nextStepFile: STOP
---
<!-- STEP_LOADED_TOKEN: handoff -->

# Handoff Procedure (path a — human-requested)

Loaded when a path (a) handoff fires (SKILL.md Rule 2 / Handoff
Protocol "Handoff triggers"). The lead reaches this file by an explicit
user handoff request (directly, or in response to a Rule 2(b)/(c)
reminder), or by auto-handoff (SKILL.md "Auto-handoff") executing the
path (a) procedure unchanged at a safe seam. Rule 11(b) preamble
applies. Only path (a) initiates a handoff; paths (b)/(c) are reminders
only. `shard: n/a (no dispatch)`.

Reading this file recorded `_bmad-output/.handoff-in-progress`
(the handoff-entry check of `ai-dlc-hook`). You do not create it. A compaction can land on
any turn of the five steps below, and that marker is what routes the
post-compact Read back to THIS file rather than to the step the handoff
interrupted — the snapshot still names that step, correctly, until step 2
rewrites it. Step 5 removes the marker, through `session handoff-finish`.

Execute this 5-step procedure in order:

1. **Stop all in-flight teammates first.** Before calling `TaskStop`, run
   ONE bounded-join beat (`_gate-procedures.md` "Bounded-join beat") over
   every **In-Flight Teammates** row whose `status` is `in-flight` and that
   names a deliverable path: one call per kind of deliverable, each
   `run_in_background: true` —
   `scripts/ai-dlc/go/ai-dlc round wait <path> [<path> ...]` for a plain deliverable,
   `scripts/ai-dlc/go/ai-dlc round wait --complete <path> [<path> ...]` for seat, shard, cross and repair-part files, epic part files and
   for a teammate's markdown result file whose dispatch's spawn-ledger row carries
   `"mark":"rendered"` (the scope "Bounded-join beat" states), and
   `scripts/ai-dlc/go/ai-dlc round wait --complete-repair <record>` for a
   serial-remediator row. The flag is per call and a call mixing the two flags
   is refused (exit 2), so a mixed set is up to three calls and a set of one
   kind is one. End this turn on the armed beats and resume this step when
   every one has returned. A row whose deliverable is DELIVERED in that beat is joined normally —
   apply the sub-step snapshot update's handling (`status:
   delivered-reachable`, or delete the row outright), never `stopped`. Only
   rows still absent after the beat get `TaskStop`. Stopping a pass that is
   already near delivery discards it and the successor redoes it from
   scratch, so wait out the beat before any stop.

   Call `TaskStop` on every `in_progress` task still absent after the beat.
   Halt any Agent-spawned teammate not bound to a task. Wait until every
   teammate has returned before proceeding. Record stopped teammates and
   in-flight artifacts in the snapshot's Open Items in Step 2, and set each
   stopped teammate's **In-Flight Teammates** row `status` to `stopped`,
   recording the agent id its Agent result returned, never the name typed to `TaskStop`, in the row's agent cell, with one call,
   the replace first so the status op runs last:
   `scripts/ai-dlc/go/ai-dlc snapshot update --row-replace <agent> <row> --row-status <agent> stopped`.
   **Rewrite the row; do not delete it** — at a handoff the successor
   needs to know what was running, and a deleted row is
   indistinguishable from a teammate that never existed. For each stopped
   row, run `scripts/ai-dlc/go/ai-dlc round join-writes <agent id>`
   and write its output into the snapshot's Open Items as
   that agent's unrecorded partial edits with
   `scripts/ai-dlc/go/ai-dlc snapshot update --open-item-file <file>` (save the output to the file
   first), never inferring them from `git status`. When it prints no path (only the
   `not covered:` line, or a `no write row for agent <id>` line), check the id against the
   Agent result before you record that the agent left no edits.
   On a `line <n> of the write ledger` line, never record that the agent left no edits: copy the
   line into the Open Items with the rest of the output.
   The continue check of `ai-dlc-hook` defers while this step's beat holds a
   live `.beat-inflight` lease, so the turn ends on the beat; once the
   lease has expired it blocks the stop while any row still reads
   `in-flight`.

   **The handoff dispatches nothing new, and after the push only steps 4 and 5 run.** No Agent
   call, teammate or gate run starts from this step to the end of the handoff: a row still absent
   after the beat gets `TaskStop`, never a replacement dispatch. A push moved to the background is
   waited on by ending the turn, and nothing is dispatched while it runs.
2. Finalize the pipeline snapshot — one last update capturing
   anything not yet reflected, including the stopped-teammate
   record from Step 1. Then, before committing, call the advisor for the Step 3 push under SKILL.md Rule 32 touchpoint I, and commit any in-flight work, including
   work teammates left in the working tree, and the finalized snapshot
   in one call: `scripts/ai-dlc/go/ai-dlc session handoff-commit`. It stages the
   whole tree (`git add -A`, `_bmad-output/` included,
   `.claude/settings.local.json` and `.claude/worktrees` excluded), makes one
   commit with the pre-commit hooks running, and exits 1 naming every path
   still dirty outside `_bmad-output/`; fix what it names and run it again.
   Issue it as the whole command with no `timeout`.
3. Push the current branch to origin
   (`git push -u origin HEAD`) so the Step 2 commit and the finalized
   state reach the remote and are not stranded on this machine.
   SKILL.md Rule 32 touchpoint I applies before the push, and the Step 2 consult is this push's touchpoint I consult.
   A directed handoff authorises this push; the lead does not ask the operator for a go-ahead again.
   **Never `--no-verify`**: the pre-push hook runs on every pipeline push, whatever the change
   set, and the advisor check of `ai-dlc-hook` denies the flag.
   **`-u origin HEAD`, never a bare `git push`.** A bare push cannot
   succeed on a branch that has never been pushed — which is every
   sprint's FIRST handoff wherever a branch is cut per sprint — and it
   fails with `fatal: The current branch <b> has no upstream branch`.
   `ai-dlc-update`'s step 1 has resolved this exact state with the `-u`
   form all along; two step files disagreeing about one command is what
   made this survivable. **Push in the foreground
   with `timeout: 600000`, and the push is the whole command — nothing
   chained, piped or redirected after it; its exit code is in the tool
   result** — `_gate-procedures.md` ("Auto-handoff evaluation", step 3)
   owns why, and the reason is not restated here.
   If the push was moved to the background, do not issue another; end the
   turn and wait for its notification.
   If the push fails (no
   remote configured, offline, or a protected branch), report it to the
   operator in one line and continue with
   `scripts/ai-dlc/go/ai-dlc session handoff-finish --unpublished <no-remote|offline|protected>`;
   the local commits still stand and the handoff is not blocked. **Those three are ENVIRONMENTAL and are
   the whole of what this fallback covers. A branch that cannot be
   published is not one of them** — routing it here is what discarded a
   sprint's planning artifacts and party-mode transcripts, leaving them
   in git nowhere while the handoff reported success and emitted a
   resume line for a successor with nothing durable behind it. And
   "the local commits still stand" is false whenever Step 2 was also
   skipped, so verify Step 2 landed before relying on this sentence.
   **A push that exits non-zero runs
   `scripts/ai-dlc/go/ai-dlc session handoff-blocked` next, before any other
   branch of this step, the environmental fallback above included.** Do
   not judge the hook's last line yourself: a truncated tool result keeps
   the head of the output and can drop the `pre-push: BLOCKED.` or
   `pre-push: REFUSED.` line. `handoff-blocked` reads the pre-push hook's own
   record of its verdict for HEAD. Where the hook refused HEAD (its output
   ended `pre-push: BLOCKED.`, or `pre-push: REFUSED.` twice), `handoff-blocked`
   sets the pause flag and prints the one-line operator report: send that
   line naming the failing gate and stop there, leaving steps 4 and 5
   undone. The one exception is the artifact-path gate
   (`check artifact-paths`): on a tree clean outside
   `_bmad-output/` (whose changes `handoff-blocked` commits first, under
   `handoff-commit`'s subject) where its blocking
   count equals the moves `sync artifact-paths` plans, `handoff-blocked`
   applies that gate's own printed remedy (`--apply`, then the check
   again), sets no pause flag, exits 1 and names
   `scripts/ai-dlc/go/ai-dlc session handoff-commit` and one more push; follow
   it. Where that remedy fails, `handoff-blocked` restores the tree to HEAD and
   pauses as above. Do not retry, do not pass `--no-verify`, and do not
   fix the hook's findings yourself inside the handoff: the only
   in-handoff fix is the one `handoff-blocked` applies. The next session puts
   the fix as a timed decision that recommends it, and `--no-verify` is never
   an option on one; the entry marker stays, so that session
   finishes this procedure. Otherwise `handoff-blocked` exits 1, touches nothing
   (the artifact-path remedy aside) and names the remedy: after a single `pre-push: REFUSED.` (a test
   made no progress and was killed, and no gate reached a verdict) push
   once more; where the hook did not refuse HEAD, re-push or, where its output
   prints the `--unpublished` command, take the environmental fallback above. Exit 2 with no `REPORT` line is no verdict: repair what its message
   names and run it again. Exit 2 with a `REPORT` line has set the pause flag, but the tree may not
   be back at HEAD: send that line, add the marker the output names, and stop there as above. On this path only `handoff-blocked` sets the
   pause flag; never create it by hand.

   `handoff-blocked` pauses as above, too, where HEAD is a `handoff-commit`
   commit directly on top of a commit the hook refused and that refusal still
   stands, also after a single `pre-push: REFUSED.` for HEAD. Send its report
   line and stop there: do not push again and do not take the environmental
   fallback. Where the marker of a cut-off remedy still stands,
   `handoff-blocked` can take HEAD back to the refused commit first; if it then
   exits 1, follow the remedy it names.
4. Run `scripts/ai-dlc/go/ai-dlc session handoff-finish` (with
   `--unpublished <no-remote|offline|protected>` after step 3's environmental
   fallback, and only then). It exits 1 and touches nothing, first while
   work outside `_bmad-output/` is uncommitted (naming the paths and
   `session handoff-commit`), then while the push has not landed, printing
   the ways on; `--unpublished` waives only the push test. Otherwise it runs
   `mkdir -p _bmad-output/.driver && touch _bmad-output/.driver/handoff` —
   the driver's zero-content handoff signal; the continuation hook
   refuses to let this session end without it — and then step 5's two
   commands. Then emit the successor's entry line, as `handoff-finish` prints it,
   as the end of your final text — exactly `/ai-dlc resume`, wrapped in
   `----` delimiter lines (one before, one after) for copy-paste. Nothing
   else: no narrated body.

   **The `touch` is unconditional.** A session cannot tell from inside
   itself whether a driver is attached, so a conditional here is a
   condition nobody can evaluate. With no driver the marker is inert —
   nothing reads it; with one, the driver consumes and deletes it.
5. Create the pause flag so the continuation hook allows this session to
   end cleanly: `touch _bmad-output/pipeline-paused.flag`, and clear the
   entry marker from the preamble: `rm -f _bmad-output/.handoff-in-progress`.
   `session handoff-finish` runs both, in that order, after step 4's touch.
   Then end the session — do not continue the pipeline in this conversation.
   On step 3's blocked path neither step 4 nor this step runs: `handoff-blocked`
   has set the pause flag, the entry marker stays, and the continuation
   hook lets the session end once step 1's sweep and step 2's commit are
   recorded.

   **The marker is cleared here and nowhere earlier.** It means "inside this
   procedure", so removing it before step 4 would blind the recovery for the
   steps that are still to run — which are exactly the steps that have been
   skipped. If a later session finds it present with the pause flag gone, the
   resume path has already cleared the pause and the marker is stale; delete
   it and continue.

**Resume is snapshot-driven.** The entry line is the bare skill
invocation; the resume path (`route.md` Step 0) reads
`_bmad-output/pipeline-snapshot.md` for ALL state (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`). Do NOT narrate
pipeline state (sprint, branch, step, open items, decisions) into the
resume line — the snapshot is the single source of truth, and any
handoff-only instruction that is not derivable from other snapshot fields
belongs in the snapshot (step 2), not the resume line.

```
----
/ai-dlc resume
----
```

**The handoff turn ends on what it needs from the operator.** The `/ai-dlc resume` block that step 4 emits last is that line, and nothing follows it. On step 3's blocked path, which emits no resume line, end after the report `blocked` prints on a final line opening `Operator action:` that names the exact action the operator takes.
