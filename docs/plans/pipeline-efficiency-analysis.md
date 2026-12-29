# Pipeline efficiency analysis: the repeatable runbook

**Resume: READ and FOLLOW docs/plans/pipeline-efficiency-analysis.md**

Run this when the operator asks for the pipeline efficiency analysis again. Its worked example is
`docs/analysis/pipeline-efficiency-s323-opportunities-b261.md` and its directory
`docs/analysis/pipeline-efficiency-s323-opportunities-b261/` (`steps/`, `findings/`, `scripts/`, `README.md`).
The extraction and roll scripts are `docs/analysis/pipeline-efficiency-s317-s320/scripts/extract.py` and
`roll.py`. This block replaces any older copy of these instructions; the figures and the sprint range in the
first reader's brief are the only state that changes between runs.

## Start here

- Repos: `/Users/n8/git/ai-dlc` is written, in a worktree outside the main checkout, on one branch from
  `origin/main`. `/Users/n8/git/graph` is the consumer: read it, never write it, and dispatch no pull
  (`.claude/rules/operator-rulings.md`, "A consumer pull is NOT preapproved").
- Corpus: `~/.claude/projects/-Users-n8-git-graph/`, read only.
- Clock: hours are in-session time on the monotone clock (BL-1174). Idle time between a handoff and the next
  resume is excluded; state that exclusion once, in the method section.
- Dollars are API-list-equivalent at `roll.py` prices, stated at both cache-write rates (one-hour and
  five-minute); never claim which is billed.
- The engine's step files are `core/skills/ai-dlc/steps/*.md`; the check that the form of this runbook is
  valid is `core/scripts/go/ai-dlc-release plan shape` (`core/scripts/go/internal/release/plan_shape_decide.go:98`).
- **Do not run this analysis on a sprint of a project whose engine is Go until the extractor is a Go program that
  knows the new command names.** The check: the
  sprint's transcripts call `scripts/ai-dlc/go/ai-dlc`. The extractor knows only the old command names, so the
  declared step and gate boundaries are lost and the hours and dollars come out wrong without an error.
- **No session of this project runs Python.** The `.py` chains that actions 3, 5, 7, 12 and 13 order cannot be run by
  a session until the extractor is a Go program. The commands stay: they are what that program has to
  reproduce.

## Current state

The latest analysis is at `docs/analysis/pipeline-efficiency-s327-opportunities-b286.md`, with its directory. It reads
graph sprint s327 (carry-over variant, 14 stories, a wholly local lead, nine engine pulls) MID-FLIGHT at the pin
`EXTRACT_WIN_END=2026-12-23T06:00:00Z`: carry-over evaluation, requirements and architecture done, stories in its seventh
adversarial pass, every pipeline round on engine 0.1350.0. Implementation, its gates, sprint review, deploy-validate and
retro had not run, so every change to them is built and unmeasured. The analysis before it is at
`docs/analysis/pipeline-efficiency-s326-opportunities-b285.md` (s325 and s326, pin `EXTRACT_WIN_END=2026-12-12T20:00:00Z`);
its totals are restated in the s327 report's section 9. The instrument defects these runs found are BL-1265. The next run
re-reads s327 whole once it closes, with the sprints after it, and writes a new report named
`docs/analysis/pipeline-efficiency-<last sprint>-opportunities-b<batch>.md`, with its directory.

## Next actions

0. DESIGNATE THE LEAD. The session that accepts the one-liner is the lead. It runs `ListAgents`, surveys every
   other `ai-dlc-*` session for its state, and assigns each available one a cluster as one release after
   scoping. The lead never builds: owners build through hands, and an owner makes no edits itself (every edit
   goes to a hand). Hands spawn as subagent_type `ai-dlc-hand-writer` (with `isolation: "worktree"`) or `ai-dlc-hand-reader`, adversaries as `ai-dlc-contract-adversary` or `ai-dlc-tip-adversary`. Every hand runs on this
   machine as a background `Agent`; a writing hand passes `isolation: "worktree"`, a read-only hand passes
   none. A hand's brief forbids `rm -rf` on a variable path and never says to leave worktrees in place; the
   lead removes every worktree it spawned before reporting closed. Train rules, by label: RELEASES BEFORE
   MEASUREMENTS, SHORTEST GATE FIRST, NO IDLE SESSIONS, NO TIMING RUNS, RELEASE TEXT IS PREPARED IN ADVANCE,
   BUNDLE ONLY TO CUT WALL CLOCK. The lead alone allocates VERSIONs and backlog ids.

1. Fix the population. Take the sprint range from the operator. List the graph engine versions each sprint
   ran: read the `ai-dlc-update reconcile <old>-><new>` commits in `/Users/n8/git/graph` over the window
   (`git log --grep` there, read only) and the version stamps in
   `_bmad-output/implementation-artifacts/s<N>/gate-adjudication/*.verdict.json`. Write the version list and
   the pin `EXTRACT_WIN_END=<utc timestamp>` at the top of the report's method section.

2. Fix the scope. The step list is the union of (a) every file under `core/skills/ai-dlc/steps/` at each
   engine version from action 1 (this repo has no version tags; a release is the commit whose subject starts
   `<version> —` or `<version>:`. Find it with `git log --format='%H %s' origin/main | grep -E '^[0-9a-f]+ <version>[ :]'`, then run
   `git ls-tree --name-only "<sha>:core/skills/ai-dlc/steps"`; never a glob against the
   manifest, which declares `steps/*.md` as one wildcard), (b) the current tree's
   `core/skills/ai-dlc/steps/`, (c) `core/skills/ai-dlc-update/` (the update skill), and (d) the consumer's
   extensions and overrides for each step: `/Users/n8/git/graph/.claude/skills/ai-dlc/steps/`,
   `/Users/n8/git/graph/.claude/skills/ai-dlc/extensions/` (`checks/`, `roles/`, `steps-domain/`) and
   `/Users/n8/git/graph/.claude/skills/ai-dlc/overrides/`. State the engine version beside each step. The
   report carries one section per step in the list; the analysis covers the entire pipeline.

3. Rebuild the extraction. (not runnable by a session until the extractor is a Go program) From the repo root, with the pin from action 1:
   `export EXTRACT_WIN_END=<pin>; B=docs/analysis/pipeline-efficiency-s317-s320/scripts;
   A=docs/analysis/pipeline-efficiency-s317-s318/scripts; python3 -I $B/extract.py $OUT && python3 -I
   $A/spawns.py $OUT && python3 -I $A/analyze.py $OUT && python3 -I $B/roll.py $OUT > $OUT/roll.txt`, where
   `$OUT` is a fresh `mktemp -d` under the scratchpad. Control, run before the reading, at the fixed observation point `EXTRACT_WIN_END=2026-11-20T04:20:00Z`: run the
   same chain into a second fresh `$OUT0` with that pin and every correction off, `EXTRACT_WIN_END=2026-11-20T04:20:00Z EXTRACT_EDGES=hand EXTRACT_RELABEL=0 EXTRACT_OPWAIT=0 EXTRACT_FORK_DEDUPE=0 EXTRACT_IDLE_TAIL=0 EXTRACT_SPLIT_SEGS=0 ROLL_CACHE_TIER=0 EXTRACT_EDGE_CROSS=0 EXTRACT_PAUSE_IDLE_ONLY=0 EXTRACT_BG_WAIT=0 EXTRACT_SET_QUOTED=0 EXTRACT_LABEL_IN_FORCE=0 ROLL_DERIVE_CONSTANTS=0 EXTRACT_QUEUED_HUMAN=0 ROLL_ADVISOR=0 ROLL_PRICE_FIX=0 EXTRACT_ADVISOR_TOOL=0 EXTRACT_TYPED_RESUME=0 ROLL_PER_STORY_ROW=0 EXTRACT_SLICED_READ=0 ROLL_LOCAL_FAMILIES=0 EXTRACT_IDLE_GAP=0 EXTRACT_BLOCKED_HANDOFF=0 EXTRACT_GATE_RUN=0 EXTRACT_PULL_INFLIGHT=0`. Its whole-file `roll.txt` must `cmp` identical to the
   committed `docs/analysis/pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt`, and a `cmp` against
   `roll.default-clock.txt` must report a difference; a pin later than that one adds the next sprint's rows and fails
   the whole-file `cmp`. Then take the reading from the run on the defaults at the new pin: its `roll.txt` must DIFFER
   from the all-off `roll.txt`. The derived sprint edges read the first-parent main of `EXTRACT_GRAPH_REPO` (default
   `/Users/n8/git/graph`, read-only), so that checkout must be current before either run. Do not proceed on a failed
   control.
   Instrument defects of BL-1265 (items 13 to 18, 20 and 23 to 25): items 13 to 15, 17, 18, 20 and 23 to 25 are each corrected by a switch on
   by default (0 restores the previous output); item 16 is corrected when `LEAD_TIME_EDGES` names an `edges.tsv` path.
   State each where it moves a figure:
   - Item 13, `roll.py` omitted advisor dollars: the server-side `advisor` tool's tokens sit in
     `usage.iterations[type=advisor_message]`, outside the top-level usage; corrected by `ROLL_ADVISOR`, which prints
     them on their own ADVISOR line per sprint in `roll.txt`.
   - Item 14, `roll.py` and `spawns.py` priced sonnet cache reads at 0.2 per million tokens; the list price is 0.10;
     corrected by `ROLL_PRICE_FIX`.
   - Item 15, `out/tools.csv` missed the server-side `advisor` tool; corrected by `EXTRACT_ADVISOR_TOOL`.
   - Item 16, `lead_time.py` read a stale hand-written EDGES list whose last sprint runs to 2099; corrected by
     `LEAD_TIME_EDGES`. (not runnable by a session until the extractor is a Go program) Run `LEAD_TIME_EDGES=$OUT/edges.tsv EXTRACT_WIN_END=<pin> python3 -I
     docs/analysis/pipeline-efficiency-s317-s322/scripts/lead_time.py`; unset or `0` reproduces the committed outputs on
     the hand list (unset also prints one stale-list warning to stderr).
   - Item 17, a pause span that ends in a typed bare `/ai-dlc resume` is handoff idle; corrected by `EXTRACT_TYPED_RESUME`.
   - Item 18, the per-story row without operator and long agent waits, (elapsed − operator wait − long agent wait) /
     stories; corrected by `ROLL_PER_STORY_ROW`.
   - Item 20, a sliced consult of a step file moved the step label; corrected by `EXTRACT_SLICED_READ`.
   - Item 23, three local model families were priced at $0; corrected by `ROLL_LOCAL_FAMILIES`. A new local family is
     added to `LOCAL` in `roll.py`.
   - Item 24, a gap of an idle lead closed by no human record was agent wait (`EXTRACT_IDLE_GAP`), a blocked handoff ended
     by `/restart` was charged (`EXTRACT_BLOCKED_HANDOFF`), and `gate-run.sh` was unknown (`EXTRACT_GATE_RUN`).
   - Item 25, a pull session's command-in-flight time was operator wait; corrected by `EXTRACT_PULL_INFLIGHT`.

4. Dispatch one reader per step from action 2, in parallel, each as a read-only background `Agent`. Each
   brief carries the time sentence of action 0 and the preamble of the previous run (`steps/` README of the
   report directory names it). Each reader answers, for its step, over the analyzed sprints (the last sprint in
   most detail, the others so one sprint's accident is not read as the step's nature):
   A. What the step is told to do: read the step file end to end in chunks, list its parts in order (every
      sub-step, round, agent dispatch, script, gate, commit, push and operator touchpoint) each with file:line
      and one line of purpose; state the file's bytes, lines and code blocks and how much is procedure a
      script could carry versus judgment; read the consumer's extensions and overrides for the step as part of
      its text.
   B. What each part cost, per sprint: wall-clock minutes, lead-active minutes and calls, agent spawns,
      agent-minutes and dollars, operator wait, critical path or beside another part; name the parts that
      could not be separated and why.
   C. What each part produced: the files, records, findings, commits or decisions, with paths in the consumer.
   D. Who reads what it produced: grep the engine and the consumer for readers of each path, check later
      transcripts for a Read of it, check whether its findings were repaired, cited or carried on. An output
      nothing reads is a finding; a reader that only checks existence is a finding.
   E. What each part caught: findings by severity, how many changed a shipped artifact, how many another part
      also caught, and the named failure case with a real instance; read the earlier `docs/analysis/step-value-*`
      files first and check whether the new sprints agree.
   F. A verdict per part: KEEP (with the catch that earns it), SHRINK, MERGE, SCRIPT, MOVE or CUT, with hours
      and dollars freed per sprint (upper bound where it is one), what could be lost, and the engine file:line
      that would change.
   G. The step as a whole: the smallest version that keeps every earned catch, and the redesign if larger
      than a tweak.
   H. What was not measured and whether it was available.
   Readers keep scripts and small result tables in one named directory,
   `docs/analysis/<report>/steps/<step>/`, created under the scratchpad first and copied at action 11, with a
   10-line README naming each script and its output. Readers return findings as text, tiered BLOCKER /
   DEFECT / NOTE, in parts of at most 9,000 characters (a hook denies a subagent writing a report file).

5. Dispatch the cross-cutting readers beside the step readers, each read-only: lead time (decode-bound
   latency, compactions, post-compaction recovery), tokens and subagent dollars (fixed context per spawn),
   operator asks (classify every ask: needed and unforeseeable, same decision answered before, took the
   marked recommendation, no recommendation, not a decision), tool runtime, the test-suite admission wall
   (count distinct refusals as a floor, per-seat and per-hour, and the critical path with and without the
   waits), and the advisor calls (every post-compaction call read and classified CAUGHT, ADJUSTED,
   CONFIRMED or IGNORED).
   Advisor consult outcomes (BL-1265 item 19). (not runnable by a session until the extractor is a Go program) Run `EXTRACT_WIN_END=<snapshot> python3 -I
   docs/analysis/pipeline-efficiency-s317-s320/scripts/consults.py <OUT> <sprints>`, where `<OUT>` is an `extract.py`
   output directory with `edges.tsv` and `<sprints>` is a comma list. For each sprint and seat, read consults, success,
   errors (left out of coverage), lines with each class's share, and coverage = successes with a line / successes. The
   classes are the agent's self-report, not a catch value. A sprint before the role-contract line shipped reads 0 lines.

6. Recover findings verbatim. Each reader's text is copied from its transcript into
   `docs/analysis/<report>/findings/<reader>.md` by the lead, never retyped. Check a payload cut at about
   16,000 characters by asking the reader for the tail. Scan every findings file for the operator's email
   address, credentials, tokens, private keys and long verbatim operator messages before committing; keep a
   line or two of quoted operator evidence, trim the rest to a one-line paraphrase marked [trimmed], and list
   the trimmed passages in the report to the operator.

7. Run the reconcile pass BEFORE any figure is published. (not runnable by a session until the extractor is a Go program) One reader (`steps/reconcile/`) (a) reruns the
   uncorrected aggregation and requires it to match the committed `steps.csv` rows and `cmp`-identical
   `roll.txt` of action 3, (b) then applies the instrument corrections one at a time and prints the old and
   the corrected per-step table with the class split (lead model, lead tool, idle with no agent running,
   waiting on agents under 300 s, operator, long agent wait), spawns, subagent dollars at both cache-write
   rates, lead calls and compactions. The extractor applies each correction by default, each behind its own
   switch set to 0 to turn it off: step attribution from the lead's declared transitions
   (`snapshot-update.sh --set current_step_file`, gate open and close records, `gate-checkpoint.sh --nonce`
   spans) with a counted-read fallback (`EXTRACT_RELABEL`), operator wait over the whole span of every ask plus
   the pause flag to the next human prompt (`EXTRACT_OPWAIT`), forked sessions counted once
   (`EXTRACT_FORK_DEDUPE`), idle tails after a session's last tool call removed (`EXTRACT_IDLE_TAIL`), and
   sprint edges derived from the consumer's sprint-close commits (`EXTRACT_EDGES`) and segments split at sprint edges (`EXTRACT_SPLIT_SEGS`), a gap that crosses a sprint edge not charged whole to the later sprint (`EXTRACT_EDGE_CROSS`), only the idle part of a pause span booked as operator wait (`EXTRACT_PAUSE_IDLE_ONLY`), the wait on a background command the lead started booked as tool wait (`EXTRACT_BG_WAIT`), a quoted `--set current_step_file` read as a mention and not a declaration (`EXTRACT_SET_QUOTED`), labels taken from the pointer in force at the record (`EXTRACT_LABEL_IN_FORCE`), operator text typed mid-turn (a `queued_command` attachment of origin `human`) counted as a human prompt (`EXTRACT_QUEUED_HUMAN`), the story count and pricing sprint derived in `roll.py` instead of a hand constant per sprint (`ROLL_DERIVE_CONSTANTS`), a passage consult does not move the step label and a declaration wins over a sliced read of a file outside the step order (`EXTRACT_SLICED_READ`), advisor-iteration dollars on their own ADVISOR line (`ROLL_ADVISOR`), sonnet cache reads at the $0.10 list price, in `roll.py` and `spawns.py`, and Fable 5.2 advisor iterations at their own list price (`ROLL_PRICE_FIX`), server-side advisor calls counted in `tools.csv` (`EXTRACT_ADVISOR_TOOL`), a pause span closed by a typed bare `/ai-dlc resume` booked as handoff idle (`EXTRACT_TYPED_RESUME`), and the per-story row without operator and long agent waits (`ROLL_PER_STORY_ROW`). The reconcile pass prints
   the old table (all switches off) against the corrected one (defaults) per step, plus the
   `boundary-source sprint=N declared=X inferred=Y` lines. Control: every corrected row's classes sum to its elapsed hours, and spawns
   and lead calls are unchanged by relabelling.

7a. Take step and gate boundaries from the pipeline's own records. (a) Every redesign that replaces a file the
   lead reads (a gate run as a program, a split step file, a scripted late step) still writes the snapshot's
   `current_step_file` sets and the gate open and close records. (b) The extractor takes step and gate
   boundaries from those records and sprint boundaries from the consumer's sprint-close commits, and writes the
   sprint edges to `$OUT/edges.tsv`, the one edge source for `extract.py` and its downstream chain (`spawns.py`, `analyze.py`, `roll.py`);
   `lead_time.py` reads `$OUT/edges.tsv` through `LEAD_TIME_EDGES`; run without it, it uses the hand list, which is stale from s324 on, and older analysis scripts
   carry their own edge lists only to reproduce their committed outputs. (c) Every item lands before the next graph sprint, so
   that sprint measures the items together: the per-step tables attribute an effect to a step, not to one
   change inside it. No pull is dispatched by this action.

8. Answer every question the record can answer before it reaches the operator. Each value reading (does a
   round, panel, pass or call earn its place) ends in a verdict supported by named catches and read to the
   point of the verdict; an item open "pending a reading" is a defect of the run. A reading that overturns an
   earlier reader's proposal is stated in the decisions section with the evidence.

9. Decide on the standing rule. Removing, merging or reshaping a pipeline step, round or sub-step is decided
   from evidence under `.claude/rules/operator-rulings.md`, "A step with no measured value goes", and
   reported, not asked. Dropping a FILED backlog item, or narrowing a goal, is put to the operator as a choice
   with a marked recommendation, one question at a time, each with a plain-language explanation, the decision
   criteria, pros and cons, and the ground truth read first. Record each answer with its date.

10. Write the report whole, never appended, at the new path, following the structure of
    `docs/analysis/pipeline-efficiency-s323-opportunities-b261.md`: within the first 5 lines, a link to this runbook whose target is exactly `(../plans/pipeline-efficiency-analysis.md)`;
    the answer in plain numbered statements; population, method, controls, clock and scope; sprint totals and
    corrected per-step tables; whether each earlier optimization worked; the pipeline step by step in the
    order a sprint runs, each with cost, a part table (part with file:line, purpose, cost, output and its
    reader, what it caught, verdict), named catches, defects, redesigned shape, upper-bound saving with its
    overlap note, and what was not measured; what cuts across steps; ranked levers on wall clock with their
    sequencing constraints; decisions; instrument defects; corrections to earlier published figures; what was
    not established and whether it was available; how to reproduce. Every saving is marked upper bound unless
    measured; figures are quoted from the reconcile tables. Each step's `### ` section carries one line
    starting `Step files: ` (outside code fences) followed by backticked bare basenames such as `route.md`,
    or `ai-dlc-update/SKILL.md` for the update flow, with nothing else on the line but commas and `and`; a full path there is malformed. Each declared name must
    also appear on another line of the same section. `core/scripts/go/ai-dlc-release plan coverage` (PE1)
    checks this at push.

11. Commit as one records-only commit on `origin/main`: the report, its directory (`steps/`, `findings/`,
    `scripts/`, README listing every script, the reader that produced it and how to run it), and the backlog
    entries the run files (one entry per goal). On the exact tree, run `bash -n` on each edited script,
    `core/scripts/go/ai-dlc-release plan shape`, the backlog verbs
    `core/scripts/go/ai-dlc-release backlog size`, `core/scripts/go/ai-dlc-release backlog receipts` and
    `core/scripts/go/ai-dlc-release backlog closes`, and step 5 of `CLAUDE.md`'s "Build process"; every figure in the report equals the reconcile
    tables and a grep for any superseded count returns zero beside a control that returns non-zero. Ping the
    operator on any question, on any decision, and on completion including an early stop.

12. Update this runbook in the same commit when a step file was added, renamed or removed since the last run:
    re-derive action 2's list from the steps directory and the engine versions (`core/scripts/go/ai-dlc-release plan coverage`, PE1, is the push-time check that a new report has a section for every step file present in the commit that adds it), re-derive the Current state
    section, and re-run every command in this file after the merge (the Python ones are not runnable by a session until the extractor is a Go program) so none prints a figure the file no longer
    states.

13. Run the fresh-resume check after the docs merge: merge the docs commit, then read this runbook from a
    fresh checkout of `origin/main` as a stranger resuming it, re-run the commands of actions 1 to 3 there (the Python ones are not runnable by a session until the extractor is a Go program),
    assert the Current state names no report path that a commit on `origin/main` has not landed, and run
    `core/scripts/go/ai-dlc-release plan shape` in that checkout as the floor.

14. Hand the plan on and stop. Run `ListAgents`; if a local `ai-dlc-*` session is found (never a `graph-*`
    session), `SendMessage` it exactly `READ and FOLLOW docs/plans/pipeline-efficiency-analysis.md` and
    nothing else. A spent session answers `REFUSED: ...`, and only that reply advances to the next untried
    qualifying session from the same listing, idle ones first; an unspent receiver answers
    `ACCEPTED <path>` before acting. Once a session accepts, the sender has no further work and sends nothing
    further to it; if none is found there is nothing further to do. A session that accepts CONTINUES the run
    from the recorded state and does not restart it: it reads the decisions record and the readers' findings
    already on disk, resumes at the first action above not yet marked done, and re-runs no reader whose
    findings exist.
