---
name: implementation
description: Transition to Agent Teams lead, spawn teammates, create tasks, orchestrate build
nextStepFile: ./sprint-review.md
---
<!-- STEP_LOADED_TOKEN: implementation -->

# Implementation (Phase 3)

## Resume

After a compaction the snapshot's Pipeline Position carries `sub_step`, the section of this file the lead was inside. Enter each section below by adding `--set sub_step implementation.md#<value> 'Pipeline Position'` to the `scripts/ai-dlc/go/ai-dlc snapshot update` call that section already makes (a standalone call only where none runs). Use the value only when the text before `#` equals `current_step_file`; any other value is stale from another step, so delete it and read this file from its top. Otherwise read the named section of this file, the snapshot's Open Items and teammate rows, and take the next action; never re-dispatch a teammate that the snapshot's teammate rows already lists.

| sub_step | Section | Next action |
|---|---|---|
| `2` | 2. Create Agent Team | spawn only the teammates the snapshot's teammate rows does not list, then set `5` |
| `5` | 5. Begin Implementation | message each teammate whose row shows no acknowledged instruction, then set `6` |
| `6` | 6. Orchestrate | read `sprint-status.yaml` and the newest gate-log entry (`grep -n '^## Gate Log:' <gate-log path> | tail -1` gives its header line; Read from that `offset` in `offset`/`limit` chunks of at most 16 KB, never the whole file); join each pending deliverable, then dispatch the next unblocked story |
| `7` | 7. All Gates Passed | re-check every story is closed (section 7) in both sprint-status views, then run this step's closing gate |

## EXECUTION SEQUENCE

**First action:** `scripts/ai-dlc/go/ai-dlc snapshot update --set current_step_file implementation.md 'Pipeline Position'`

### 1. Context Loading

Read sprint stories from `_bmad-output/planning-artifacts/s<N>/stories/`.
Read `_bmad-output/implementation-artifacts/sprint-status.yaml`.
Slice-read the architecture document (SKILL.md Rule 25(b)): its current-state
head plus only the section(s) the sprint's stories name in `architecture_refs`
— never the whole file. Use `docs/architecture-index.md` to locate sections when
a story lacks refs.

### 2. Create Agent Team

Create an agent team.

A backgrounded repair on the entering gate does not delay this spawn. The
lead dispatches the story dev now and joins the repair on its own beat;
Section 7 holds the land bar until that gate PASSes.

Spawn the following teammates using role files in `.claude/team-roles/`.
Each spawn MUST bind the FULL role contract, not just the model
(SKILL.md Rule 19):

**(a) Model.** Every Agent tool invocation dispatching a role with a
rendered `.claude/agents/<role>.md` MUST name that role as
`subagent_type`; the definition is the binding for both model and
effort (SKILL.md Rule 19(a)), and the dispatch guard deletes any
`model` param on that path rather than injecting one. For a role with
no matching definition, the `model` parameter MUST still be set
explicitly, to `aiDlcRoles.<role>.model` in `.claude/settings.json`, as
the dispatch-guard-enforced net on that fallback path — do NOT
hardcode a role-to-model table here. Omitted `model` on the fallback
path inherits from the parent conversation and bypasses the role
contract.

**(b) Role contract.** Every role-bound dispatch MUST deliver the
standing line (Rule 19(b)). A dispatch that selects the role's rendered
definition (`subagent_type: <role>`) omits it from the brief: the
definition carries the line and embeds the role file, and the dispatch
guard puts the line at the head of the prompt itself when this session's
copy of the definition is not current. Any other dispatch carries it in
the prompt — byte-identical across dispatches, in the shared block (see
Dispatch-prompt cache discipline below): *"Your operating contract is
`.claude/team-roles/<role>.md`. Read it and follow it as your FIRST
action before any other work, reading it with native Read in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`."* The subagent takes its own
identity/ownership/constraints/escalation from that contract (Rule 19(b));
the lead does not restate them per dispatch.

**(c) No `name`.** A role-bound dispatch MUST NOT pass a `name`
parameter (SKILL.md Rule 19(c)) — doing so drops the definition's
effort binding. Reach the spawned hand afterward by `SendMessage` to its
`ListAgents` agent id.

Violation of (a), (b), or (c) fails gate-validation Check 22 on
detection at the implementation gate. Per SKILL.md Rule 19.

**Pre-dispatch routing (Rule 28).** Before dispatching for any story,
the lead MUST inspect the story's frontmatter for a **routing tag** and,
if one is present, bind the routed role (per Rule 19(a)+(b)) instead of
the default `dev`. The flag→role map is canonical in
`stories-test-strategy.md` "Story Routing Tags" — bind from that map, do
NOT hardcode a second copy here. The two routes today:

- `protected_path_editor: true` → dispatch the story to a
  `protected-path-editor` teammate (from
  `.claude/team-roles/protected-path-editor.md`) — NOT execute it inline
  (Rule 28: protected-path editing is delegable, not lead-only) and NOT
  delegate it to a dev teammate. The `protected-path-editor` returns a
  review-ready diff; the lead reviews the diff before merging it (the
  lead-owned safety on a delegated edit). Stories with
  `single_dev_serialized: true` MUST NOT be dispatched to parallel
  teammates that touch the same protected file — protected-path stories
  are dispatched one at a time.
- `escalate_model: true` → dispatch the story to a `dev-escalated`
  teammate (from `.claude/team-roles/dev-escalated.md`) instead of
  `dev`. Same Dev contract, on the model and effort configured for
  `dev-escalated` in `aiDlcRoles`. Do NOT instead
  pass a different `model` param to a `dev` dispatch — the dispatch guard
  binds `dev`'s model to `aiDlcRoles.dev` and rebinds a call-site override
  back to it, so a different `model` on a `dev` dispatch is silently corrected
  to the configured key, never honored. Escalation is a ROLE, not a call-site param.

- Before a story's FIRST dev dispatch, if its `escalate_model` is absent
  or `false` and its owned paths meet the routing map's capital-path /
  high-blast-radius criterion, the lead sets `escalate_model: true` in the
  canonical story file (Rule 28(b), routing) and commits it so it is
  reachable on the dev's branch base (`_dispatch-protocol.md`
  canonical-story-file pre-flight (b)) BEFORE the dev worktree is cut, then
  dispatches `dev-escalated`. Check 22 re-derives the route from that
  persisted tag. A story already dispatched keeps its route, rework
  included, and the lead never removes the tag. If the write is refused,
  dispatch per the persisted tag and record the owed escalation in
  `docs/escalations/pending.md`, which the refusing hook permits, and in the
  gate log once the deny lifts; never route around the hook that refused it.

Lead MAY invoke validation sub-skills via the Skill tool per Rule 20.
Catalog and field semantics defined in `stories-test-strategy.md` "Story
Routing Tags" subsection. Violation fails gate-validation Check 22 on
detection at the implementation gate.

**Pre-dispatch auth check.** Authenticating is the operator's act and never goes on the timed route.

**The dispatch protocol — READ AND FOLLOW `_dispatch-protocol.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`) before
issuing the first `Agent` call of this step.** That file carries the full,
binding text of: worktree-explicit dev dispatch (the 8-point protocol,
including the no-`git stash` standing line and the worktree-relative
deliverable-path rule); the bounded-join dispatch mandate (Rule 29 — dispatch
`run_in_background: true`, join on the deliverable file with
`round wait`, end the turn, and never yield on an outstanding
join without a live beat armed); bounded-join ≠ serial execution and the
wave-DAG planning output; dispatch-prompt cache discipline; the dev-brief
bug-class checklist; the canonical-story-file pre-flight check; and the
dev-dispatch exploration budget. Load it once per sprint at the first
dispatch and follow it at every later one. Dev dispatch is Rule 28, "Split dispatch": files
axis, as `_dispatch-protocol.md` "Bounded-join ≠ serial execution" applies it.

- **dev** from `dev.md`. Assign ownership based on story scope per the
  ownership paths defined in the dev role file.
- **code-reviewer** from `code-reviewer.md`. Read-only, produces reviews
  in docs/reviews/. For a capital-path or high-blast-radius diff (the
  criterion the routing map's `escalate_model` row states), dispatch a
  `code-reviewer-escalated` teammate (from `code-reviewer-escalated.md`)
  instead — same review contract, on the model and effort configured
  for `code-reviewer-escalated` in `aiDlcRoles`. As with
  `dev-escalated`, escalation is a ROLE, not a call-site `model` param: a
  different `model` on a plain `code-reviewer` dispatch is silently corrected to
  `aiDlcRoles.code-reviewer` by the dispatch guard. A gate-1 review is Rule 28,
  "Split dispatch": files axis, over the story's changed-file set:
  `part diff map` derives the parts and
  `round merge review` joins them (Section 6, gate-1 dispatch).
- **qa** from `qa.md`. Validates acceptance criteria, runs tests. A gate-2
  validation is Rule 28, "Split dispatch": files axis, over the story's
  changed-file set at the go-signal SHA: `part diff map`
  derives the parts and `round merge review --gate qa` joins them
  (Section 6, gate-2 dispatch).

Spawn additional dev teammates if stories span multiple ownership
boundaries (e.g., dev-frontend + dev-backend).

### 3. Closing Writer And Spawn Ledger

4. Closing writer → blocked by gate 3. **Once gate 3 passes, the lead
   dispatches one `code-reviewer` as the closing writer, `shard: 1/1
   <story-index>`, for every story, serial or sharded.** The closing writer
   reads the gate-1 review file (the merged file for a sharded review) and
   QA's verdict (the merged QA file for a sharded validation), and the
   closing writer makes exactly these writes and nothing else: the `done`
   transition (the story file's status and `sprint-status.yaml`),
   `deferred_acs` in both sprint-status views taken from the merged QA file's
   `## Deferred ACs`, or the deferred record in the serial file, the
   upstream close-out section 5 requires, and the closing commit carrying
   them (`code-reviewer.md` "As the Closing Writer"). The lead
   does NOT make these writes. **The closing writer is also owed to a story
   already past gate 3 without its closing writes** — still `review`, or closed
   (section 7) with no `deferred_acs` field in both views, including every such story a
   pull finds in flight: the lead dispatches it at the lead's next turn. On a story in a closing status
   that the project declares, the brief says so, and the closing writer leaves the status as it is and
   makes the other writes.
   The closing writer's brief carries `gate-plan: <plan path>` naming the story's g3
   plan, or, for a story already past gate 3 with no g3 plan,
   the `close` plan that `gate transition <story> close <flags>` writes after verifying
   the story's last gate-3 ledger holds a `26 PASS` row.

   The closing writer's brief also carries `<lead engine>`, the lead checkout's `scripts/ai-dlc` path, and the root of the story's worktree, or, when that worktree is removed, of the tree the closing commit is made in.

Once before the first gate, run the rule Check 22 applies:

```
scripts/ai-dlc/go/ai-dlc check spawn-ledger \
  --ledger _bmad-output/spawn-ledger.jsonl --sprint <N> \
  --probe _bmad-output/subagent-context.jsonl \
  --settings .claude/settings.json
```

Never Read the ledger whole (the file grows without bound). Act on what the check prints:

- **A violation whose line carries `Repair:`** — make that re-dispatch now, before the gate, unless one for it is
  still running or the four arms of Check 22 in `gate-validation.md` already hold for it. No re-dispatch clears a
  row that has no tool_use_id and has no name, or shares its name with another violating row: such a row takes the
  four arms.
- **Any other violation** — it takes those four arms, and nothing else. The command names it still when they hold.
- **`PENDING-REMEDY`** — a re-dispatch that is not recorded as ended. While it runs, wait for it and run the
  command again. If it was denied or stopped, no other re-dispatch for that violation is running, and the command
  still names the violation, dispatch again with the same `remediates:` line, unless the four arms hold for it. The
  line of the dead re-dispatch is printed on every later run and asks for nothing once the violation is cleared.
- **Exit 2** — something could not be read or judged. Mend the command, the settings or the role file it names, and
  run it again. Never edit the ledger or `subagent-context.jsonl`: what cannot be read or judged in them goes to the
  operator.

Do not restate the ledger's contents in the gate log as a substitute for the run.

### 5. Begin Implementation

Instruct all teammates:
- Read `docs/coding-conventions.md` in `offset`/`limit` chunks of at most 16 KB (halve the limit when one is refused for size) before writing or reviewing code
- Slice-read the architecture doc — only the section(s) named in the story's
  `architecture_refs` (Rule 25(b)), never whole — and read assigned story files
  before writing code
- Use three-tier escalation model (Rule 12)
- Implement the smallest diff that satisfies the ACs (SKILL.md Rule
  26): no speculative abstraction, no parallel path beside a proven
  one, no guard machinery the story does not require
- Update sprint-status.yaml in same commit as story status changes, by the
  `sprint derive` call under "mandatory evidence requirements" below

**Dev teammates — mandatory evidence requirements:**
- Before each commit: run `git diff --staged` and verify every changed
  file is within the story's stated scope. Log the diff summary in the
  story file under "Scope Verification". Out-of-scope changes must be
  stashed or committed separately.
- For rename/refactor stories: run grep for old identifier across ALL
  project files. Log the grep command and output in the story file.
  Zero matches required before submitting for review.
- For stories touching financial calculations: run live smoke tests
  ({smoke_test_command}) and log output in the story file. Unit tests
  alone are not sufficient.
  <!-- {smoke_test_command}: Command to run live smoke tests (e.g., python3 -m pytest tests/test_smoke.py -v) -->
- For stories adding API/schema fields: run schema introspection to
  verify fields exist in the live schema BEFORE committing the query
  change. Log introspection result in the story file. Gate validation
  check #10 will verify this evidence exists.
  <!-- Customize the introspection approach for your project's API layer -->
- Populate Dev Agent Record completely — no empty placeholders. Gate
  validation check #4 will reject templates with `{{...}}`.
- Update sprint-status.yaml in the same commit as story Status: change.
  Gate validation check #5 will reject mismatches.
  - Update both canonical copies on the story branch. Gate 3 compares this
    story's entries in both copies in the story worktree at the frozen sha.
  - Run `scripts/ai-dlc/go/ai-dlc sprint derive --story <the story file>` in the story worktree,
    with `--lead-root` as `dev.md` "Workflow Per Task" item 10 gives it,
    instead of hand-editing the entry: it rewrites `status`, and each field the project
    declares as derived, from the story file into both canonical copies, touching only the
    value token and leaving field order, inline comments and block scalars byte-verbatim. It
    never creates an entry, and it exits 0 when only one copy has one: read `1 resolved` on both
    its `implementation:` and `planning:` lines. **THE WRITE BELONGS HERE AND NOT AT THE GATE** — check #5 runs
    `--check`, which reports and never writes, because a gate that edits the artifact it is
    validating can pass a tree it just changed. A project that declares no fields gets a
    worklist line, exit 0, and its `status` written.
- Before reporting to gate 1, the dev dispatches one `pre-reviewer`
  (`.claude/team-roles/dev.md`, item 15) over its diff and the story's
  acceptance criteria. Its spawn is ledgered under the dev as parent; it
  writes no file and is not a gate review.

**Run the strategy self-check before handoff.** Before QA handoff, run `scripts/ai-dlc/go/ai-dlc strategy handoff-check --story <this story's file>` and repair every `FAILED` line; its last line is `STRATEGY-SELF-CHECK: PASS` or `FAIL`. On an exit 2 with no such line, mend what it names and re-run.
- On story transition to `done`, the closing writer (item 4 of section 3)
  closes out any upstream source item the story satisfies, in the closing
  commit — do not defer to retro:
  - If the story traces to a carry-over backlog item: update
    `_bmad-output/planning-artifacts/carry-over-backlog.md`, change the
    item's status from `IN SPRINT` to `CLOSED - delivered in sprint <N>
    via <story-id>` in the same commit as the story Status: change.
  - If the story resolves an entry in `docs/escalations/pending.md`:
    append `RESOLVED - <sprint>/<story-id> - <one-line outcome>` to the
    entry in the same commit.
  - If neither applies, skip. Tracing is determined by reading the
    story's LOCKED_REQUIREMENTS block and the `Source:` / provenance
    fields written at story creation.

**Code reviewer — mandatory severity rules (see code-reviewer.md).**
**QA — validate every AC, send failures to dev, re-validate.**

### 6. Orchestrate

Monitor task progress:
- Detect blocked teammates and resolve deadlocks
- Mediate file conflicts between teammates
- When code reviewer sends findings → ensure dev applies ALL fixes
  (simplification/removal findings included, per Rule 7 and Rule 26(d))
- When QA sends failures → ensure dev fixes and QA re-validates; gate 1
  re-runs on that rework first unless Rule A answers `GATE1-SKIP`
  (**Gate 1 after a QA rework**, below). The dev rework brief carries each finding's `Instances:` list verbatim.
- When a QA `NEEDS_REWORK` names a `requirement divergence` HARD_BLOCK
  (`qa.md` Validation Checklist), put it to the operator on the timed
  route (`escalations.md`, "Timed decisions"), with no flag, before dispatching any dev rework.
  The decision marks one option `(Recommended)` and cites the `HARD_BLOCK` entry by `path:line`.
- Gate progress is recorded in each gate's `gate transition` plan and the story's gate log;
  `sprint-status.yaml` carries no gate fields.
- Every implementation gate 3 is dispatched for exactly one story (its adjudicator brief carries a
  `story:` line) through `gate transition <story> 3`. Its `gate-adjudicator` brief carries
  `gate-plan: <plan path>` naming the g3 plan, beside the `story:` line `gate-validation.md` requires.

**Gate type for validation loading (Rule 21 / Lever 2).** The gates run
at this step are `implementation` gates, and gate validation
(`gate-validation.md`) runs at gate 3 only; declare it `run gate
validation [implementation]`.
Gates 1 and 2 run no gate validation: the lead records their plan's
`gate-log:` lines and the verdict in the story's gate log.
At gate 3 Check 17 runs its implementation gate arm for every
declared folded bug-fix story in the sprint: the story's shape check, pinned to
the `bmad-review` adversarial-lens one-shot that `bug-investigation.md` §4
stamps it with, and the fold architecture gate, which is ONE
`check fold-architect` command that runs the residue's own
shape check itself. Once per gate, a legacy `s<N>/bug-fix-oneshot.md` in the
slot is run through that same command too. That arm leaves out the bug-fix
arm's cross-check, because the Scope Verification, Dev Agent Record and
`Status:` the dev writes into the story move the bytes the stamp hashed.

<!-- ai-dlc: gate-transition-plan-required v1 -->

**One call per gate transition.** Before any gate-1, gate-2 or gate-3 reviewer,
QA, adjudicator or closing-writer dispatch (the gate-3 call and the adjudicator only
at an implementation gate 3, which is dispatched for exactly one story and whose adjudicator brief carries a `story:` line), run in the lead checkout

`scripts/ai-dlc/go/ai-dlc gate transition <story> <gate> [--pass M] -C <worktree> --base <sha> --sprint <N> --story-file <path> [--transcript-dir <dir>]`

where `<gate>` is `1`, `2`, `3` or `close`, `<story>` is the story index,
`<sha>` is the base the gate-1 partition records, `<N>` is the `sprint_id` line of
`_bmad-output/pipeline-snapshot.md`, `<path>` is the story file's canonical path
relative to the worktree top, and `--transcript-dir` is required at gate 3 only: the
directory the lead's own session transcript (`transcript_path`) sits in. Every later
`gate transition <story> …` in this file means that call with the same flags
(`<flags>`). The plan's `<gate>` segment is `gclose` for `close`; at gate 3 the program
calls `gate arms --gate implementation-g3`, which mints the nonce, runs `record checkpoint open`, records the
script rows of the gate table's `implementation-g3` gate and the judgment rows as `PENDING`, and writes the adjudicator worklist; the
lead's `record checkpoint put --nonce <n> <check id> <verdict>` calls for the rows the plan's `lead-rows:` line names (beside `nonce:`) stay the lead's. At an implementation gate 3, after the
adjudicator's verdict, the lead runs `scripts/ai-dlc/go/ai-dlc gate close --gate implementation-g3 --nonce <n> --sprint <N> --step
implementation.md --transcript <this session's transcript_path> --transcript-dir <the directory it sits in>`, which adopts
the verdict through Check 26 and writes the snapshot rows, the gate-log entry and the checkpoint close. Check 25 is written
into the plan as a `steering-count:` input for the lead to judge. The program writes
`_bmad-output/implementation-artifacts/s<N>/gate-transition/<idx>-g<gate>-p<M>.plan` only after every
sub-check has exited 0. The plan lists the shards, the route and the brief inputs
(the frozen sha, the worktree, the manifest, the map lines, the carried-findings
lines and the handoff output). A `REFUSED` line (exit 1) or a `COULD NOT RUN` line (exit 2) prints its remedy, and neither writes a
plan; an exit 2 with neither line names the argument or path at fault, and writes none either: correct the named input and re-run the same command, which is idempotent and
calls no `open` at gates 1 and 2. Every gated brief below carries
`gate-plan: <plan path relative to the project root>`. The dispatch guard judges
against its plan a code-reviewer, code-reviewer-escalated or qa brief that carries exactly
one valid `shard:` line (`<i>/<N> <key>`, `cross/<N> <key>` or `none (<n>)`), and a
gate-adjudicator brief that carries a `story:` line and either an implementation gate
nonce or `shard: <i>/<N> implementation`. It denies one whose plan is absent or
carries a `gate:` its role may not cite; a reviewer or QA brief whose shard line does
not match its plan's story or map; a plan whose sha differs from the partition manifest
it names (a `manifest: none` plan gets no sha check); and an adjudicator brief whose
plan's nonce is not the open gate's. It does not compare the adjudicator's `story:` line
with the plan. A reviewer or QA brief whose `shard:` line is missing, malformed or
repeated is not judged against a plan. A gate-adjudicator brief with no
`story:` line is not judged against a plan. The decisions stay with the
lead, and the paragraphs below state what each outcome means.

**Pre-gate commit-presence check.** The program confirms that the story branch
holds at least one non-merge commit in `<base>..HEAD`. Gating a
zero-commit story is a process violation; surface at retro. At the frozen SHA the
program also runs `check handoff evidence` and `check handoff strategy`.
`<base>` is the gate-1 partition manifest's `base`, the parent of the dev's
first commit, on every handoff including a rework re-handoff.
Exit 1 refuses the handoff: send the dev its `REFUSED` lines (for a
story the lead executed, the lead writes a one-line DAR carrying `lead (self-executed`, which
`check mandatory-rules` Check 6 fails unless `docs/escalations/pending.md` has a
`DECIDED_AUTONOMOUSLY` or `HARD_BLOCK` entry naming the story) and do not dispatch code review while either
exits 1. A `SKIP STATUS (<reason>)` line means a status check could not decide
(no yaml, no row); it does not refuse, and the lead records it in the gate log.
A SKIP whose reason names the story's or the yaml's own content goes back to the
dev; only a structural SKIP (no envelope yet)
proceeds to dispatch.
`WARN` lines do not refuse (`placeholder` for a `<name>`
left unexpanded on a capture's `$ ` line is one).

**Gate-1 dispatch: the review partitions by changed-file group.** At the
commit-presence check, with the frozen SHA recorded (the freeze below),
`gate transition <story> 1 <flags>` lists the captures and partitions the diff, the shard
directory being `docs/reviews/s<N>/shards/<story-index>-code-review-<sha12>` for the
full `<base>` range, `<frozen-sha>` the full SHA and `<sha12>` its first twelve
characters. When the capture list exits 2 the program partitions without the capture
exclusion and the plan carries that line, which the lead records in the story's gate
log. The cited captures leave the threshold COUNT
only: they stay in the parts and in the range every reviewer reads. Under the
flag, a range of at most one counted file answers `SERIAL`. A
later pass appends its pass marker to the directory,
`<story-index>-code-review-<sha12>-p<M>`, matching the `-p<M>` of the review
file it merges into.
Review sharding is on by default: the program answers `SERIAL:`
when the story's counted reviewable files fall below the threshold, which is the
built-in default in `part diff map`;
`AI_DLC_REVIEW_SHARD_MIN_FILES` in `.claude/settings.json` `env` overrides it,
and setting it to `0` turns review sharding off. On `SERIAL`, dispatch one
reviewer with `shard: 1/1 <story-index>`. On a plan whose `route:` opens with `refused`
(e.g. a base that is not an ancestor of the frozen SHA), likewise
dispatch one reviewer with `shard: 1/1 <story-index>` and record the
refusal line verbatim in the story's gate log. Otherwise dispatch one reviewer
per line the map prints, briefed `shard: <i>/<N> <groups>` (the map line's
groups column, whole) with the map
and its shard path `<ordinal>.md` in the shard directory, plus ONE cross
reviewer, briefed `shard: cross/<K> g1/1 <ordinals>` (K = N, `<ordinals>` every
ordinal 1..K comma-joined without padding) with the whole map, the whole
diff to read (it may cite any part; Rule 28, "One cross-part agent, never one
per group") and its shard path `cross.md`
(Rule 28, "Split dispatch": files axis), all in the same wave and
the first cross reviewer in the first wave.
Each part reviewer replays the mutation-REDs whose anchor file lies in its part with `<lead engine>/go/ai-dlc check mutation-red`.
The first cross reviewer's (`cross`, or `cross-1` of a per-group set) brief names
the absolute path of every part shard file, the round's epoch and a beat state directory of its own, as the first
cross QA's does below.
Every shard brief carries the absolute path of the LEAD checkout's `scripts/ai-dlc` (`<lead engine>`); the seat runs every `<lead engine>/go/ai-dlc <verb>` command from it, never from its worktree, with `check mutation-red` run in the worktree it replays in as its working directory, and the first cross reviewer's `session admit` suite run in the frozen worktree as its working directory.
Every shard checks itself with `<lead engine>/go/ai-dlc round merge check-shard <shard dir> --gate code-review <shard file>`
until SHARD-OK. The join beat is `scripts/ai-dlc/go/ai-dlc round wait <path> [<path> ...] --complete`.
After a beat that ends with exit 1, take each spent path out and call the beat over the others. `_gate-procedures.md`, "Bounded-join beat", says what each spent path and each printed line asks for, and it binds here. Before you re-dispatch a spent path, look whether its seat still works (its transcript, or the file moved since the last beat), for an `absent` path too: a serial QA seat at work holds an EMPTY file, which reads `absent`. An `UNFINISHED` file is read first. While the seat works, do not re-dispatch it: begin its wait again with `--reset`, ONCE for each seat and pass; a lead that cannot tell whether it has used that one, as after a compaction, takes it as NOT used. The `--reset` call keeps the join's other flags and carries the join's start as "Bounded-join beat" gives it, ordinarily `--dispatch <agentId>` of that seat's current dispatch; for a serial seat sent back by message it is the `--since` of its re-join and no `--dispatch` ("The re-join of a serial seat sent back by message", below). Where the seat no longer works, go on as "Bounded-join beat" and Rule 29 say, which let an `UNFINISHED` path be re-dispatched once its file is read. Where its one `--reset` is used and the seat still works, do not begin that wait again, whatever a printed line offers: stop the seat (`TaskStop`), then re-dispatch it ONCE, as Rule 29 says. An agent resumed after `DISPATCH FAILED`, or waited for again after the operator has cleared `TEAMMATE STALLED`, is not this case.
Join with the LEAD checkout's
`scripts/ai-dlc/go/ai-dlc round merge review <shard-dir> --gate code-review --out <frozen worktree>/docs/reviews/s<N>/<story-index>-code-review.md --transcript-dir <transcript dir>`,
run against the shard directory in the frozen worktree,
passing the pass-specific name on a later pass (`-p2`, ...). After a refused
merge, re-dispatch each seat that every REFUSED line's `[owner: <key>]` names, in one wave,
handing it every line naming it verbatim: it corrects its own shard, re-runs the shard check
and re-marks, then the lead re-merges. The lead never edits, moves findings
between, or re-marks a reviewer's shard; an `[owner: lead]` refusal is corrected
in the lead's own inputs, never in a shard body. The merge
re-derives the parts and refuses (nothing written) or writes the one review file Check 1 reads, verdict recomputed as the worst
shard verdict and raised to at least `NEEDS_REWORK` by a replay that is not
`RED`. A gate-1 reviewer,
serial or shard, does NOT make the `done` transition, `deferred_acs` or the
closing commit; the closing writer does, after gate 3. Persisting the gate-1
review file is unchanged: a serial reviewer commits it to its Git-tracked path
before the verdict is recorded, as Check 1 requires. With `--transcript-dir` the merge
persists the shard directory together with the merged file, in the frozen worktree, once both gates' records exist. A serial review writes its findings the way a
shard does, each a `#### ` heading under its container, never a bullet, and carries one column-0
`reviewed-sha: <full frozen sha>` line, because the next pass carries by that heading and
partitions from that sha.
**The record-only route of a re-review.** For a re-review, pass M >= 2,
`gate transition <story> 1 --pass M <flags>` first asks the record-only route question of the
pass M-1 file. On `ROUTE:` the pass is the handoff validator plus ONE serial reviewer: the plan
records `route: record-only` and the validator's output, and the lead dispatches one reviewer,
`shard: 1/1 <story-index>`, carrying every carried-findings line the plan lists and that output.
Any other answer (`FULL:` or a refusal) is a full re-review as follows. Never route on the
findings' `Class:` lines alone: a rework that edits a test under bookkeeping findings is exactly what a full pass catches.
**Narrowing a mixed re-review.** On `FULL:` the program asks the narrowing question of the same file.
On `NARROW:` the plan carries the `NARROW:` line, which names the delta's code paths that the
prior's CODE and TEST findings' `Files:` lines name, and the `RESIDUE:` line, every other code
path of the delta. The plan's shard lines are the narrowed map, which partitions the named
paths and puts every residue path in one last part, `residue`, into the shard directory
`docs/reviews/s<N>/shards/<story-index>-code-review-<sha12>-p<M>`. Dispatch one reviewer per shard
line plus the cross reviewer, exactly as the gate-1 fan-out does. The narrowed map REPLACES the
un-narrowed delta partition in the next paragraph, and the program never writes the un-narrowed map
into the same shard directory after it. When the narrowed run is refused (including a narrowed map
that would need more reviewers than the full delta map), the plan records the refusal line, the
lead records it in the gate log, and the plan's map is the un-narrowed delta partition of the next
paragraph, written into the same shard directory; the refusal wrote no manifest there. On `SERIAL`
the pass is one reviewer, `shard: 1/1 <story-index>`, briefed with the full delta and both lines,
who reviews the WHOLE delta: every `NARROW:` path and every `RESIDUE:` path. The pass's EVIDENCE
and BOOKKEEPING findings also go through the handoff-evidence validator, whose output the plan
carries into the first cross reviewer's brief, or the serial reviewer's. Carried findings
go as below, unchanged. Every delta code path is in exactly one part, or, under `SERIAL`, reviewed
by the one reviewer. Any other answer to the narrowing question (`FULL:` or a refusal) is the full
re-review below.
A re-review, pass M >= 2, reviews the fix delta and dispatches through this same fan-out:
the partition runs with `<prior-sha>` in place of `<base>`, where `<prior-sha>` is the
column-0 `reviewed-sha:` of the pass M-1 review file and the captures are listed at
`<frozen-sha>` as above, so the manifest's `base` line records the prior sha, and dispatch on
the plan's answer exactly as above, `SERIAL` included: a delta of at most one counted file is one reviewer, `shard: 1/1 <story-index>`. When that run is refused (the prior sha does not resolve
or is not an ancestor of the frozen sha, after a rebase or a force-push), the program records the refusal
line in the plan and partitions the full `<base>..<frozen-sha>` range instead; a re-review
never dispatches a `shard: 1/1` delta of no stated range. The partition drops the scan
roots (the story file, its Dev Agent Record, RED evidence, `pending.md`), so the first cross
reviewer, or the serial reviewer, is briefed with the whole story record and the full
`git diff <prior-sha>..<frozen-sha>` including scan-root paths, and every part reviewer gets
the story record as context. Every Critical and Important `#### ` finding of pass M-1 is
carried: to each delta part holding a file it cites, else to the first cross reviewer.
Paste each carried-findings line the plan lists (the program ran `check carried-findings --list` of the pass M-1 file) into the brief of the shard that carries that finding, verbatim, as the string its `carried:` line must name. The
new review answers each with one column-0 line `carried: <prior heading> — resolved` or
`carried: <prior heading> — open`, and an `open` one is re-emitted as a finding of this
pass, so it carries again. Gate validation Check 1 runs `check carried-findings` on
the two files.

**DAR-fold preflight before gate-2 dispatch.** Gate 1 (code review) and gate 2 (QA) are
dispatched together on one frozen sha, so BEFORE dispatching either, the lead
MUST copy the Dev Agent Record the dev wrote on the story branch into the canonical sprint-branch story file;
`gate transition <story> 2 <flags>` then verifies that file's Dev Agent Record section is non-empty and equal to the story-branch section, performs no copy, and refuses when the fold is not done — a mechanical
section-presence check, the same class as gate-validation check #4's Dev Agent Record
completeness check. The dev authors the record in the story file before submission (dev.md step 8); the copy never authors it. Failure caught: a QA reviewer dispatched against a
worktree-stale story copy reads an empty or old DAR and false-FAILs a
story whose evidence is actually complete. False-positive cost: none —
the check is a cheap section-presence test on a section the dev already
authored. Removal condition: retire this preflight once the dev's DAR
is guaranteed present in the canonical story file by the merge step
itself, making the fold redundant. Dispatching gate2 with an empty DAR
section is a retro finding.

**Gates 1 and 2 together.** On a story's first pass the lead runs `gate transition <story> 1` and
`gate transition <story> 2` on the one frozen sha and dispatches the seats of both plans in one wave: no QA seat
waits for the gate-1 verdict. When both gates return findings the lead sends the dev ONE rework list, the merge of the
two review files' findings, and one rework follows.

**A `shard: 1/1` seat's brief is rendered, at gate 1 and at gate 2.** Before you dispatch a serial reviewer or a serial QA,
run in the lead checkout
`scripts/ai-dlc/go/ai-dlc round brief dispatch --role <role> --step s<N>-g1-p<M> --shard '1/1 <story-index>' --deliverable <root>/docs/reviews/s<N>/<story-index>-code-review[-p<M>].md --mark-step implementation --plan <plan path relative to the project root> [--field k=v ...] --out <project>/_bmad-output/planning-artifacts/briefs`,
at gate 2 with `--step s<N>-g2-p<M>` and `<story-index>-qa-validation[-p<M>].md`, `<role>` being the role you actually
dispatch (`code-reviewer` or `code-reviewer-escalated` at gate 1, `qa` at gate 2) and `<root>` the absolute
path of the frozen worktree. Dispatch it as `_gate-procedures.md`, "Gate-adjudication dispatch", says of a rendered brief;
the prompt repeats none of the brief's `Deliverable:`, `shard:`, `gate-plan:` and `round mark` lines. The brief then
carries the `Deliverable:` and `round mark` lines that `_gate-procedures.md`, "Bounded-join beat", names, so the
spawn-ledger row reads `rendered` and the join is the `--complete` one. A `shard: 1/1` file is no shard file: at gate 1 as
at gate 2 its row decides the join, and a row that reads `bare` takes the plain one. A serial seat that is refused or sent
to a later sha corrects its own file, runs `round merge check-serial` again until SERIAL-OK and marks it again; the lead
never edits or marks that file.

**The re-join of a serial seat sent back by message.**
1. Read the clock ONCE, `date +%s`, immediately before you send the message. That second is `<sent>`, in the line below and in
   the join's `--since` alike.
2. Write the line `serial re-join <file> since <sent>`, and nothing more, into the snapshot's Open Items with
   `scripts/ai-dlc/go/ai-dlc snapshot update --open-item 'serial re-join <file> since <sent>'`, `<file>` being the path the join watches.
   Where a line for that file still stands, put `--close-item 'serial re-join <file> since '` first in the same call.
3. Send the message, then join. The spawn-ledger row that decided the seat's first join decides the form. `rendered`, which the
   row of every serial seat briefed with `round brief dispatch` reads:
   `scripts/ai-dlc/go/ai-dlc round wait --complete --reset --since <sent> <file>`. The plain
   `scripts/ai-dlc/go/ai-dlc round wait --reset --since <sent> <file>` is only for a seat that does not mark, because its
   brief carries no `round mark` line and its correction lands in one whole write. `--reset` goes on the FIRST beat only;
   every later beat carries the same `--since <sent>` and no `--reset`.
4. Pass NO `--dispatch`, on any beat: a message returns no Agent result, and the id you hold is the first dispatch's, which hands
   the file you sent back to you again. A FRESH dispatch has an `agentId` of its own: join it on `--dispatch <that agentId>`.
5. Once the corrected file is joined, delete the line with
   `scripts/ai-dlc/go/ai-dlc snapshot update --close-item 'serial re-join <file> since '`, so that it does not stand for a later pass.

After a compaction take `<sent>` from that line, never from the In-Flight row, whose `dispatched-at` is the first dispatch's
time. With no such line, never pass the first dispatch's id: send the seat back again by 1 to 4, the message saying to finish
the correction, run `check-serial` until SERIAL-OK, and run the same `round mark` call even where the file is corrected and
marked already (a seat that does not mark lands the whole file again in one `Write`). That write falls after the new `<sent>`,
so the join takes it.

**A QA that sends you a REFUSED line naming `round merge record-dispatch`** claims a waiver the lead has not backed. Run
`scripts/ai-dlc/go/ai-dlc round merge record-dispatch s<N>-<story-index> <dispatch sha>` from the lead checkout, with the sha the
story was dispatched on, then read the clock, message the seat to run its check and its mark again, and re-join it as above.

**Gate 3 once gates 1 and 2 have passed.** A `MERGED:` or `SERIAL-OK:` line of `round merge review` or `round merge check-serial` and a
successful `gate transition <story> close` are followed by one `next: scripts/ai-dlc/go/ai-dlc gate transition <story> 3
...` line for every story of the sprint whose newest gate-1 pass reads APPROVED or GATE1-SKIP, whose newest gate-2 pass
reads PASS, and which has no gate-3 plan at or after both. The lead runs the printed `next:` gate-3 lines ONE AT A
TIME, each with its `--transcript-dir` filled in and each only after the open gate 3 has closed: one gate 3 is open
at a time.
`scripts/ai-dlc/go/ai-dlc round merge next-gate3 <N>` prints the same lines for sprint N.

The lead passes `--transcript-dir <transcript dir>` on the merge, on the serial re-check and on
`gate transition <story> close`. With it, the call that completes a story's pair of gate records commits them in the frozen worktree
and starts gate 3 on that commit
(`GATE3-STARTED: <story>`); the lead dispatches the adjudicator from that line. `GATE3-REFUSED: <story> rc=<n>` carries
`gate transition`'s own refusal, which the lead corrects; `GATE3-REFUSED: <story> (...)` names a start lock that could not be
taken: the lead mends it, then runs the story's printed `next:` line. `GATE3-QUEUED: <story> (...)` means nothing started, because a gate is
in flight, another start is running or the gate ledger is unreadable. Once the gate closes, the other start has ended with no gate open, or the ledger is mended, run the
printed `next:` lines by hand when a `PERSISTED:` line stands before it, and re-run the same call when none does;
after a `gate transition <story> close`, run `round merge next-gate3 <N> --transcript-dir <transcript dir>` in place of that re-run. On a
`PERSIST-DEFERRED: <story> waiting for <what>` line nothing was committed: the call that completes the missing record commits both.
When the line prints a `gate transition <story> 2` command, run it and dispatch QA again. On a `PERSIST-REFUSED: <reason>`
other than FREEZE-VOID (below) the lead corrects the named cause, re-runs the same call, and runs a printed `next:` line by hand only when the program
printed it instead of starting.

**A void freeze at persist.** `PERSIST-REFUSED: FREEZE-VOID: <reason> (the gate-2 plan <plan> pins <sha>)` at the persist,
or `REFUSED freeze: FREEZE-VOID: ...` from `gate transition <story> 3`, which asks the same freeze before its first check, means the
frozen worktree's HEAD is neither the gate-2 plan's `sha:` nor a chain past it that changes only the sprint's review and
test records, the sprint-status copies, the dev deliverable and dev reports, gate repair records, the docs gate 3's Check 7
reads (`check gate3-tables 7-reads`), and the story file outside its
Acceptance Criteria section and its front-matter list of deferred ACs, or the QA record's `reviewed-sha:` is neither the pin nor the full sha of a descendant of it in HEAD's history that changes only those records (never the story file or the Check 7 docs): the tree holds a change QA never
judged. Nothing is committed, gate 3 does not start, and the story's own `next:` line is not printed. The lead
answers it with the freeze's re-pin and re-dispatch (the worktree gate-verification freeze below) as the NEXT gate-2
pass, the `gate transition <story> 2 --pass <K+1> <flags>` command a gate-3 refusal prints; never by re-running the same call, by running a `next:` line
by hand, or by `round merge next-gate3 <N>` without `--transcript-dir`. `REFUSED freeze: FREEZE-DEFERRED: ...` is
answered by its printed remedy. After a gate-3 remedy whose repair commits in the frozen worktree the lead re-runs
`gate transition <story> 3`, and the freeze decides whether gate 2 re-pins.

**A check held for a story at gate 3.** When `gate transition <story> 3` refuses `check-2` because the check of an expired suppression still fails for a story, record that story's repair in that story's worktree while the story branches are not merged: repair the check, commit, pin gate 2 again on the new sha, then run `scripts/ai-dlc/go/ai-dlc gate transition <that story> 3 --repaired <check id> -C <worktree> --base <sha> --sprint <N> --story-file <path> --transcript-dir <dir> [--pass <next gate-3 pass>]`, one call for each story the refusal names, with one `--repaired` flag for each check that story is named under. Give `--pass` when a gate 3 of that story has already run: one more than its highest pass. Where the refusal prints no such call, `--repaired` records no repair of that check for a story, and only the two ways below remain. After the story branches are merged, file a fresh `SUPPRESSED` entry on fresh operator authorization, or on the merged tree run `scripts/ai-dlc/go/ai-dlc gate arms --gate bug-investigation --sprint <N> --step bug-investigation.md --repaired <check id> --transcript <transcript> --transcript-dir <dir>`. The refusal prints that command only when the bug investigation judges every expired check; otherwise it names the checks that need a fresh `SUPPRESSED` entry first.

**Gate 1 after a QA rework (Rule A).** After that one rework (or after any QA `NEEDS_REWORK`), gate 1 re-runs
iff the range adds a test file
or changes a code or test file on a line that is not blank, a comment or a
docstring. Captures and records never trigger it. At gate 2 the program asks
first whether gate 1 re-runs, `<go-signal-sha>` being the base the program takes: the QA reviewed-sha, or the reviewed-sha of an APPROVED latest gate-1 re-review that descends from it.
`GATE1-SKIP:` (a records-only delta) leaves the transition a gate-2 one and dispatches QA's
re-validation directly, after the handoff preflight below, as the record-only route does.
`GATE1-RERUN:`, or any refusal of that question, is a code-changing delta: gate 1 and gate 2 re-run
together on the new frozen sha. The one `gate transition <story> 2 --pass M <flags>` call runs the
gate-1 transition itself, writes both plans, and records the gate-1 plan's path on a `gate1-plan:` line of the gate-2 plan.
The lead dispatches the seats of both plans in one wave, each brief citing its own plan, and merges
the findings of both into one rework list for the dev. No plan reads `gate: rerun`.

**Gate 1 after a gate-3 rework (Rule A).** At gate 1, pass M >= 2, when the story's newest g3
plan names a sha the pass M-1 reviewed-sha is an ancestor of or equal to, the frozen sha is not
that g3 sha, and the pass M-1 review reads APPROVED, `gate transition <story> 1 --pass M <flags>`
asks whether gate 1 re-runs, from that reviewed-sha, before the route question.
`GATE1-SKIP:` writes a `gate: skip` plan, `manifest: none` and no shard line: it authorizes no
seat. The
lead records the plan's `route:` line in the story's gate log and runs the plan's `next:` gate-2
command with the next QA pass. A gate-1 pass at the very sha gate 3 judged (the re-review gate 3
asked for), or after a pass M-1 review that does not read APPROVED, is not asked and runs as a
re-review. That answer, `GATE1-RERUN:` and any refusal are each a `gate-log:` line in the plan,
which the lead records, and the pass goes on as a re-review.

**Gate 2 after a gate-3 rework (GATE2-SKIP).** At gate 2, pass M >= 2, when the story has a g3 plan
and the QA pass M-1 file reads PASS, `gate transition <story> 2 --pass M <flags>` asks
whether gate 2 may be skipped, from that file's reviewed-sha. `GATE2-SKIP` answers when the
g3 plan's sha is a strict ancestor of the frozen sha and the delta carries no code or test path and
no story-file change outside its Dev Agent Record: the plan reads `gate: skip`, `manifest: none`, no
shard line, and authorizes no seat. The lead records the plan's `route:` line in the story's gate
log and runs the plan's `next:` gate-3 command, never close. Any other answer is a `gate-log:` line
in the plan, and the pass is a full validation. A later pass at either gate takes its prior review
file from the newest earlier pass that has one, past each pass whose plan reads `gate: skip`.

**Handoff preflight before every gate-2 dispatch.** Before every gate-2
dispatch, including one that follows `GATE1-SKIP:`, the program runs
`check handoff evidence --gate2` in the frozen dev worktree.

**The record-only route of a QA re-validation.** For a QA
re-validation, pass M >= 2, `gate transition <story> 2 --pass M <flags>` first asks the record-only route question of the
QA pass M-1 file.
On `ROUTE:` the pass is the handoff validator plus ONE serial QA: the plan records
`route: record-only` and the output of `check handoff evidence --gate2`, and the lead dispatches one QA,
`shard: 1/1 <story-index>`, briefed `route: record-only`, carrying every carried-findings line
the plan lists and the validator's output, its validation file made first as **Gate-2 dispatch** below says. Any other answer (`FULL:` or a refusal) is the
full fan-out below. Never route on the findings' `Class:` lines alone.

**Gate-2 dispatch: the validation partitions by changed-file group too.**
After the DAR-fold preflight, with the go-signal SHA recorded (it may differ
from gate 1's frozen SHA after a rework pass), and before any QA is dispatched,
`gate transition <story> 2 <flags>` runs `check handoff smoke`
(the mechanical half of `gate-validation.md` Check 11, **Smoke surface.**). Exit 1
refuses the go-signal. A `SKIP SMOKE-SURFACE (<reason>)` or `SMOKE NO-SURFACE`
line is carried in the plan, the lead records it in the story's gate log, and it does not refuse; a smoke check that could not
run stops the transition with `COULD NOT RUN`, as the handoff checks do. The program then partitions in the frozen dev worktree, fresh on that SHA,
into `<root>/docs/reviews/s<N>/shards/<story-index>-qa-validation-<sha12>`, with the captures
listed at `<go-signal-sha>` as at gate 1 (on the capture list's exit 2, without the exclusion,
the line recorded in the gate log), where `<root>` is the absolute path of the frozen worktree,
the base is the same two-dot base gate 1 used, `<go-signal-sha>` is the full
SHA and `<sha12>` its first twelve characters. When it writes the shard directory, the program
runs `round merge record-partition` on it with the LEAD CHECKOUT as the working
directory, AFTER the map and BEFORE ANY QA SEAT IS
DISPATCHED, because the record trusts the shard directory's `.manifest` only while no seat has touched it: it
records that partition's base, sha and qa.md era in the lead's story record, which the merge reads
back, and it is re-run on every re-partition. A later pass appends its pass
marker, `<story-index>-qa-validation-<sha12>-p<M>`, matching the `-p<M>` of the
validation file it merges into. The threshold is gate 1's: the built-in default
in `part diff map`, overridden by `AI_DLC_REVIEW_SHARD_MIN_FILES`,
and `0` turns sharding off for both gates.
Before EVERY `shard: 1/1` QA dispatch, and only where no file is there, create the seat's validation file empty: `mkdir -p <root>/docs/reviews/s<N> && touch <root>/docs/reviews/s<N>/<story-index>-qa-validation[-p<M>].md`. A file that is there is never touched and never emptied. Where that seat's ledger row makes its join the plain one (`_gate-procedures.md`), pass `--progress-path <that file>` with it; a `--complete` join takes no such flag. While the seat works that file reads `absent`, so when its wait is spent go on as the code review join above does after exit 1, and look whether the seat still works before any re-dispatch.
On `SERIAL`, dispatch one QA
with `shard: 1/1 <story-index>`, the whole validation. On a `refused` route, likewise
dispatch one QA with `shard: 1/1 <story-index>` and record the refusal line
verbatim in the story's gate log. Otherwise dispatch one QA per line the map
prints, briefed `shard: <i>/<N> <groups>` (the map line's groups column, whole)
with the map and the absolute path of
its shard file `<ordinal>.md` in the shard directory, in Rule 28 waves
("Split dispatch": files axis). On a pass M >= 2, paste each line of
`scripts/ai-dlc/go/ai-dlc check carried-findings --list <QA pass M-1 file>`
verbatim into the brief of the shard that carries that finding (a part holding a cited
file, else the first cross QA), as at gate 1. ONE cross QA, briefed
`shard: cross/<K> g1/1 <ordinals>` (K = N, `<ordinals>` every ordinal 1..K
comma-joined without padding) with the whole map and the whole diff to read,
writing `cross.md` there, is dispatched in the same wave as the part QAs, the first cross QA in
the first wave whatever the cap leaves for the rest, and the first cross QA's
brief names the absolute path of every part shard file, the round's epoch and
a beat state directory of its own, given as an absolute path outside the shard
directory, and never the lead's. The first cross QA does the Handoff Evidence Precondition before it joins the
part shard files. Every shard checks itself with
`<lead engine>/go/ai-dlc round merge check-shard <shard dir> --gate qa <shard file>` until
SHARD-OK. Every shard brief carries the absolute path of the LEAD checkout's `scripts/ai-dlc` as `<lead engine>`; the seat runs every `<lead engine>/go/ai-dlc <verb>` command from it, never from its worktree, with `check mutation-red` run in the worktree it replays in as its working directory. The join beat is
`scripts/ai-dlc/go/ai-dlc round wait <path> [<path> ...] --complete`. After a beat that ends with exit 1, go on as the code review join above does.
Each shard gets the go-signal
`gate-2 go-signal: <story-id> @ <SHA>` with the full SHA the manifest records.
Join with the LEAD checkout's
`scripts/ai-dlc/go/ai-dlc round merge review <shard-dir> --gate qa --out <root>/docs/reviews/s<N>/<story-index>-qa-validation.md --story <story-file>`,
run with the LEAD CHECKOUT as the working directory against the shard directory in the frozen worktree,
passing the pass-specific name on a later pass (`-p2`, ...). The merge binds `--story` whether the review claims a run or the record-only exemption. After a refused
merge, re-dispatch each seat that every REFUSED line's `[owner: <key>]` names, in one wave,
handing it every line naming it verbatim: it corrects its own shard, re-runs the shard check
and re-marks, then the lead re-merges. The lead never edits, moves findings
between, or re-marks a reviewer's shard; an `[owner: lead]` refusal is corrected
in the lead's own inputs, never in a shard body. The merge
re-derives the parts and refuses (nothing written) or writes the one validation file Check 1
reads, verdict recomputed as the worst shard verdict. A QA shard does NOT make
any closing write; the closing writer makes them, after gate 3, reading the
merged file. The lead persists the shard directory together with the merged
file.

**The lead re-runs a serial QA's check.** Before recording a gate-2 verdict from a `shard: 1/1` QA, the
lead runs, from its own checkout and its own working directory,
with `<lead engine>` the LEAD checkout's `scripts/ai-dlc` that every serial brief carries,
`env -i PATH="$PATH" HOME="$HOME" <lead engine>/go/ai-dlc round merge check-serial <root>/docs/reviews/s<N>/<story-index>-qa-validation[-p<M>].md --gate qa --story <story-file> --lead-range <seat base> <go-signal sha>`,
the review path being the one the lead assigned, `<story-file>` the lead's own, `<go-signal sha>` the
full sha of the go-signal, and `<seat base>` the `--range` base the QA's own check used. `<go-signal sha>` is
the last full sha the lead itself sent this QA to review: the go-signal's, or a later sha the lead told QA to re-run on and
record. A `FREEZE-HELD records-only <HEAD>` re-pin alone does not change it. A `LEGACY-UNRECORDED:` line names the story; record it in the gate log. Anything but `SERIAL-OK` refuses
the verdict: the QA's own `SERIAL-OK` is not evidence.

**Worktree gate-verification freeze.** Once the lead dispatches a gate
reviewer (gate-1 code review or gate-2 QA) against a dev worktree, that
worktree is FROZEN: the dev MUST NOT push further commits to it until
the verdict lands. At reviewer dispatch the lead MUST record the exact
`git -C <worktree> rev-parse HEAD` SHA. Before recording any gate
verdict the lead MUST run `scripts/ai-dlc/go/ai-dlc round merge freeze-check <worktree> <pinned sha>`.
`FREEZE-VOID` VOIDS the verdict — the lead re-pins the
SHA and re-dispatches / re-verifies. That command alone decides whether the freeze held; the lead never decides it by comparing a printed `PERSISTED:` line or its `parent=` field.
Violation: gate verdict void + retro finding. Failure caught: a
reviewer's SHA-labeled verdict desyncing from the worktree file-state —
a mid-review commit (even a benign dead-code removal) breaks the
label→state binding, so the recorded verdict certifies a tree that no
longer exists. False-positive cost: one `rev-parse HEAD` at dispatch
plus one equality re-check at verdict — two cheap reads, no dev-side
work when the freeze is honored. Removal condition: retire once the
gate pipeline pins reviews to an immutable content ref (a tag or a PR
merge-commit) instead of a live worktree HEAD.

`FREEZE-HELD` and `FREEZE-HELD records-only <HEAD>` (HEAD descends from the pinned sha and
every path changed since it is one the freeze admits, "A void freeze at persist" above) hold the freeze, and the lead re-pins to that `<HEAD>`; `FREEZE-VOID` voids the verdict.

**Per-story bookkeeping during implementation.** The lead MUST run
`scripts/ai-dlc/go/ai-dlc story transition <story-id> <from-status> <to-status> <teammate> [-- <snapshot update op> ...]`
after every story transition: ready-for-dev → in-progress, in-progress →
review, review → done. One call writes the Recent Activity line through
`snapshot update` (the extra ops after `--` ride in the same call; no
`gate-log.md` line is written) and runs the Seam C check of `_gate-procedures.md`
"Auto-handoff evaluation". Its last line is `SEAM-C: CONTINUE` or
`SEAM-C: FIRE`. On FIRE the lead checks preconditions 6 and 7 of that
procedure and, when both hold, executes the Rule 2(a) handoff and the session
ends; on CONTINUE orchestration resumes. `story dispatch` makes the
dispatch-time call itself with `--no-seam`, so it prints no `SEAM-C:` line: the
lead runs the per-transition Seam C check (`story transition` without
`--no-seam`) after the `Agent` call returns, never before it.

**The in-progress → review transition syncs the story worktree's views.** The
lead passes `--worktree <story worktree>` to `story transition` on that
transition, and runs it before gate 1 freezes its sha. Gate 3 check #5 keeps running `--check` only.

**The In-Flight Teammates row at dispatch.** The inflight-row check of `ai-dlc-hook` writes
the row, one per teammate a wave launched, from the brief's
`Deliverable: <path>` line in the same turn as the `Agent` call.

**Minimum mechanism (Rule 26(c)) — the dispatch-time In-Flight Teammates
row.** Failure caught: the lead cannot address a dispatched
teammate, reads that as teammate *death*, and re-dispatches work still
running or already delivered. False-positive
cost: one table row per dispatch, deleted at join, or held as
`delivered-reachable` while the teammate can still be messaged. Removal
condition: retire once the harness gives the lead a handle that both survives
compaction and is valid for the spawn shape it used.

### 7. All Gates Passed

When ALL sprint stories have passed all three gates AND the closing writer has
landed every story's closing commit, leaving every story closed (`done`, or in a closing status that the project declares in
`.claude/skills/ai-dlc/extensions/closing-statuses.json`) with a
`deferred_acs` field in both sprint-status views, AND the entering gate that
routed into this step has reached PASS — including any check whose repair was
dispatched in parallel with that routing. The closing writer has not run for a
story past gate 3 that is still `review`, or closed with no `deferred_acs` field
in a view: dispatch the closing writer now (section 3, item 4) and route only after
the closing writer's closing commit lands. The lead does NOT make these writes
itself.
Run `scripts/ai-dlc/go/ai-dlc check held-stories` (`_dispatch-protocol.md`, "Held stories: the hold line and its findings"); a STALE-HOLD blocks the exit.

Run `scripts/ai-dlc/go/ai-dlc story integrate --sprint <N> --onto <sprint branch> --base <sprint base> --append-only <each append-only log> --story-file <each story file> --registry <the test registry, ci-local> --suite <the registry's runner, the command that runs ci-local> --suite-summary _bmad-output/implementation-artifacts/s<N>/integration-suite-summary.txt <every story branch>` in the sprint tree: it refuses (exit 2) unless the tree is `--onto`, merges each story branch not yet an ancestor of the sprint branch, aborts and reports a conflicting one, and reports a lost append-only log line, a story file without exactly one `## Dev Agent Record`, a new test file the registry does not name, a suite command that does not name the registry (`SUITE-NOT-REGISTRY`), a failing suite, a suite ended because nothing reached its log for 1800 seconds (`SUITE-SILENT`; `AI_DLC_SUITE_SILENCE` in `.claude/settings.json` `env` sets other seconds, and the summary says what to do), and a suite exiting 0 with no pass line (`SUITE-VACUOUS`). It writes the suite's pass and fail counts and failing lines, never its log, to the summary file; commit that file. A `RESULT FAIL` blocks the exit: send each finding to a dev teammate, then re-run until `RESULT PASS`.

Call `story integrate` with the Bash tool's `run_in_background: true` and wait for its completion notification, never in the foreground. `--suite` takes the bare runner, not the runner inside `session admit`: with the project's admission probe declared (`AI_DLC_SUITE_ADMISSION_PROBE`), `story integrate` waits for its own turn. While it waits it prints `SUITE-ADMISSION: TICKET <id>` once and one `SUITE-ADMISSION: WAITING` line per slice, with the reason and `refusals=<n>/6`; keep waiting. `SUITE-ADMISSION: ESCALATE` means the probe refused 6 slices and the suite was not run: append the entry it printed to `docs/escalations/pending.md`, or nothing when it says an open escalation already covers the cause. A `SUITE-NOT-ADMITTED` finding goes to no dev teammate. The exit stays blocked, and the same `story integrate` call is made again once that escalation is answered. An exit 2 after the wait began means the suite was not run: mend what it names, commit the summary file, which now opens with `SUITE-NOT-FINISHED`, and make the same call again.

**Operator source of a label written during the sprint.** For every backlog item this sprint labelled held, deferred or operator-labelled, run `scripts/ai-dlc/go/ai-dlc retro label-sources --items <those item ids, comma-separated>,pipeline-snapshot --sprint <N>`; the `pipeline-snapshot` token also checks every operator-held, operator-deferred or operator directive line of the pipeline snapshot. This never blocks. An exit 2 means it could not read its input, so mend what it names and re-run. Act on any `DECISION to surface` block it prints.

**READ AND FOLLOW:** `{project-root}/.claude/skills/ai-dlc/steps/sprint-review.md` (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`)
