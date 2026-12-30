# Pipeline efficiency analysis: the repeatable runbook

**Resume: READ and FOLLOW docs/plans/pipeline-efficiency-analysis.md**

Run this when the operator asks for the pipeline efficiency analysis again. It reads the hours and the dollars of a
project's sprints from the project's session transcripts, with one Go command of this repository, and ends in a report
under `docs/analysis/`. The worked example of a report is
`docs/analysis/pipeline-efficiency-s323-opportunities-b261.md`. This block replaces any older copy of these
instructions, and so do the actions below: a brief, a script or a method kept beside an earlier report binds nobody.

## Start here

- **The tool** is `core/scripts/go/ai-dlc-release analysis extract` (`core/scripts/go/internal/extract/verbs.go:92`). It
  refuses to run outside this repository. `core/scripts/go/internal/extract/doc.go` names its tables, and BL-1578 in
  `docs/backlog.md`, "Limits of item 2", says what they do not show. Read both before the first run.
- **What is written:** this repository, in a worktree outside the main checkout, on one branch from `origin/main`.
- **What is read:** the project's checkout and its transcript directory, called `<project>` and `<transcripts>` below.
  The operator names both. Read it, never write it. `docs/go-unit-standards.md` 8.5 is the leave to read them and its limits; it binds every
  reader of the run too. No pull is dispatched (`.claude/rules/operator-rulings.md`, "A consumer pull is NOT
  preapproved").
- **The run's own record** is `~/.cache/ai-dlc/handoffs/batch-<batch>/efficiency-run.md`: `<project>`, `<transcripts>`,
  the sprints, the `--until` time, the output directory, the operator's decisions, and which action is done. The names of
  the project and its directories stand there and never in this file.
- **Programs:** no Python (`docs/go-unit-standards.md` 8.1). The `.py` files beside the earlier reports are records of how
  those were made.
- **Hours** are time inside a session. The time between a handoff and the next resume is in no class; say so
  once, in the report's method section. `handoff_h` of `sprints.tsv` is only the part of it that lies inside one session's
  file and inside one sprint.
- **Dollars** are what the tokens would cost at the published API prices. `lead_usd` and `agent_usd` price each cache
  write at the lifetime its record states. `agent_usd_5m` and `agent_usd_1h` price every cache write of the agents at one
  lifetime: state both, and never claim which was billed. `advisor_usd` is in none of these: in
  `sprints.tsv` and `steps.tsv` it is the lead's and the agents' together, and `roles.tsv` has the agents' alone. A row's
  total is `lead_usd` + `agent_usd` + `advisor_usd`. `stand_in_usd` takes the place of `lead_usd` + `agent_usd` and is
  never added to them.
- **The form of this file** is checked by `core/scripts/go/ai-dlc-release plan shape`.

## Current state

The latest report is `docs/analysis/pipeline-efficiency-s327-opportunities-b286.md`. It and every report before it were
made with the Python scripts. Its last sprint was read before it closed; the next run reads that sprint whole. No report has been made with the Go tool yet.

Items 4 to 6 of BL-1578 are open:

- **Item 4:** the tool's figures were compared with the published ones of s324, s325 and s326; the entry
  gives what differs and why. The reading that BL-1265 names is left. **No figure of the tool is used for a decision before item 4 is built.**
- **Item 5:** no sprint that ran under the Go programs has been reconciled by hand. No split by step or gate of such a
  sprint is published before item 5 is built.
- **Item 6:** the code that reads the old program names is deleted after the last sprint that used them has been read
  again.

The status of these items is read from BL-1578 at the start of a run, not from this section. A new report is named
`docs/analysis/pipeline-efficiency-<last sprint>-opportunities-b<batch>.md`, with a directory of the same name.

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

1. Fix the population. Take from the operator `<project>`, `<transcripts>` and the sprints, and write them into the run's
   record. Choose the `--until` time: a full UTC time such as `2030-01-31T18:00:00Z` that is already past (a date alone
   means the start of that day). Read the status of items 4 to 6 of BL-1578 and write it into the record: it decides
   what actions 7 to 10 may do. List the engine versions each sprint ran, by reading files of `<project>`:
   `.claude/.ai-dlc-version` holds the version of now, and each `_bmad-output/ai-dlc-update/reconcile-log-<time>.md` tells
   of one earlier update and its versions. A sprint whose version no file tells is listed as not known. The sprints, the
   `--until` time and the version list open the report's method section.

2. Fix the scope. The step list is the union of (a) every file under `core/skills/ai-dlc/steps/` at each
   engine version from action 1 (this repository has no version tags; a release is the commit whose subject starts
   `<version> —` or `<version>:`. Find it with `git log --format='%H %s' origin/main | grep -E '^[0-9a-f]+ <version>[ :]'`, then run
   `git ls-tree --name-only "<sha>:core/skills/ai-dlc/steps"`; never a glob against the
   manifest, which declares `steps/*.md` as one wildcard), (b) the current tree's
   `core/skills/ai-dlc/steps/`, (c) `core/skills/ai-dlc-update/` (the update skill), and (d) the project's own
   text for each step: `<project>/.claude/skills/ai-dlc/steps/`,
   `<project>/.claude/skills/ai-dlc/extensions/` (`checks/`, `roles/`, `steps-domain/`) and
   `<project>/.claude/skills/ai-dlc/overrides/`. State the engine version beside each step. The
   report carries one section per step in the list; the analysis covers the entire pipeline.

3. Extract the figures.
   a. Compare the prices first. Read the published page named at the top of
      `core/scripts/go/internal/extract/price_decide.go` and compare every row of `models` with it: input, both cache
      writes, cache read, output, the higher price for a long prompt and the prompt length it starts at, the fast
      mode's factor, and the factor for inference kept in the United States. A difference is corrected in that file, in
      a commit of its own by `CLAUDE.md`'s "Build process", and the extraction runs on a tree that has the correction.
      Write the date of the comparison into the method section.
   b. Make a new empty directory for this run beside the run's record,
      `mktemp -d ~/.cache/ai-dlc/handoffs/batch-<batch>/extract.XXXXXX`, and write its path into the record: a restart
      empties the scratchpad. The tool refuses one that is missing, that holds anything, or that stands inside `<project>`,
      `<transcripts>` or this repository.
   c. Run it from the root of the worktree, with the sprint numbers joined by commas:
      `core/scripts/go/ai-dlc-release analysis extract --transcripts <transcripts> --project <project> --sprints <N>,<N> --until <UTC time> --out <directory>`.
      Add `--stand-in <model id>` when a sprint was led by a local model: the `stand_in_usd` column then holds the
      row's dollars with the local model's tokens priced as that hosted model's, and the report names the model.
   d. Read the exit code, then every line of `checks.txt`.
      - **Exit 2: there are no figures.** Standard error says why. Use nothing that stands in the directory, correct
        the cause, and run again into another new directory.
      - **Exit 1: the tables are written, and some figures may not be used.** This is what to expect of real
        transcripts. Each line that starts `WRONG: ` names what is affected. Copy each into the run's record with the
        figures it takes out, by the list in (e).
      - **Exit 0:** no line starts `WRONG: `. The other lines still limit what a figure says, and are read too.
   e. What a `WRONG: ` line takes out:
      - No price for a model: the dollars of every row that model is in. Such a cell holds `-`, and its row counts the
        messages in `unpriced`: the dollars are withheld and never zero. For a model that is not in the table, add its row
        as in (a) and run again. For one named with `(fast mode)`, read on the published page whether it has that mode and
        at what price, correct its row, and run again. For one named with `several turns that do not add up`, nothing
        cures it and the dollars stay withheld.
      - Gates that cannot be told apart from their steps: that sprint's split by gate. Its gate time stands in its steps.
      - Step files read and no step change found: that sprint's split by step.
      - A call of which it cannot be told whether it opened or closed a gate, changed a step or ended a sprint: the
        split by step and gate around that time, and the sprint's edge where the call was about one.
      - A sprint's start, end or first hours in doubt, or a gate that the gate metrics put in another sprint: that
        sprint's totals, and those of the sprint beside it.
      - An agent whose calls moved the pipeline, or may have: the line gives the agent and the session, and no time. Find
        the calls in that agent's transcript. Out are the split by step and gate from each such call to the next step
        change known, and the sprint's edge and totals when one of them may have started or closed a sprint.
      - Lines or records of a transcript, or their times, that could not be read; command lines that could not be read to
        their end; lines of the spawn ledger or the step record that are no record: a step change, a gate, a sprint's start
        or its close may be missing. Out is the split by step and gate. A sprint keeps its totals only when all of this
        holds: its own row and the row of the sprint before it in `sprints.tsv` have `close` under `end_read_from`, and
        for both the `to` time fits the close date that `checks.txt` prints. When the sprint before it was not asked for,
        run again with it added to `--sprints`. Where the close date has no clock time, say beside the totals that the
        edge may be off. The hours and dollars of what could not be read are in no figure either.
      - Pauses of the handoff log that could not be read: `elapsed_h` and its classes, `clock_h`, `handoff_h`
        and the hours per story, of every sprint and step. The hours may be too high. The dollars stand.
      - Lines of the gate metrics that are no record, or no gate metrics at all: every split by gate of the run.
      - Files that say who an agent is: `roles.tsv` by role, `consults.tsv` by seat, and, because such an agent may
        stand in the step `unknown`, the agents' columns of `steps.tsv` and the `step` of `spawns.jsonl`. The totals of the
        sprint stand.
      - Answers of an advisor: `consults.tsv`. The totals stand.
      - An audit-anchors file that cannot be read as text: only the close dates that `checks.txt` prints.
      - Token counts: the dollars may be too low. Say so beside every total.
      - Any other `WRONG: ` line: every figure of the sprint it names, or of the whole run when it names none.
   f. Control: show that the tool saw its subject. Print, for each sprint, its time, its lead's calls and where its end
      was read from:
      `awk -F'\t' 'NR==1{for(i=1;i<=NF;i++)c[$i]=i;next} $c["bucket"]=="pipeline"{print $c["sprint"],$c["clock_h"],$c["lead_calls"],$c["end_read_from"]}' <directory>/sprints.tsv`,
      and what was read:
      `grep -E '^read [0-9]+ lead files|dispatches in the spawn ledger' <directory>/checks.txt`.
      The first must print one row for each sprint asked for, with `clock_h` and `lead_calls` above zero. A row with
      `open` is a sprint of which no close was found. When `checks.txt` prints a close date for it that is before the
      `--until` time, it did close, its end is wrong, and its totals are out. Otherwise the report calls it unfinished and
      never compares its totals with those of a closed one. The second must show lead files, agent files, and for each sprint
      dispatches in the ledger and dispatches with a transcript, all above zero. Where fewer dispatches have a transcript
      than stand in the ledger, account for the missing ones before a figure of that sprint is used: unless only the
      file that says who the agent is could not be read, their hours and dollars are in no table. A sprint that fails has no figures in this run: find out why, and do not report its zero.
      Then take the `session` of every row of `spawns.jsonl`: each must have its `<session>.jsonl` in `<transcripts>`. Where
      one has none, that lead's own hours and dollars are missing, and the totals of that sprint are out. A session whose
      files are all gone shows only as dispatches without a transcript, and not at all when it dispatched nobody: the
      report says so.

4. Dispatch one reader per step from action 2, in parallel, each as a read-only background `Agent`. Write the
   brief new. It carries: the operator's question; this action's parts A to H; the worktree, the output directory of
   action 3 and the run's record; the lines of `checks.txt` that limit its step; the limits of
   `docs/go-unit-standards.md` 8.1 and 8.5; that hours and dollars come from the tables and are not counted a second time
   from the transcripts, and that a row behind a table is found through the session, line and time in the `.jsonl` file
   beside it; that a figure names its population, and a zero has a control that is not zero; that every saving is an
   upper bound unless measured. Each reader answers, for its step, over the analyzed sprints (the last sprint in
   most detail, the others so one sprint's accident is not read as the step's nature):
   A. What the step is told to do: read the step file end to end in chunks, list its parts in order (every
      sub-step, round, agent dispatch, script, gate, commit, push and operator touchpoint) each with file:line
      and one line of purpose; state the file's bytes, lines and code blocks and how much is procedure a
      script could carry versus judgment; read the project's extensions and overrides for the step as part of
      its text.
   B. What each part cost, per sprint: wall-clock minutes, lead-active minutes and calls, agent spawns,
      agent-minutes and dollars, operator wait, critical path or beside another part; name the parts that
      could not be separated and why. The sources are `steps.tsv`, `roles.tsv`, `spawns.jsonl`, `intervals.jsonl`,
      `gates.jsonl` and `steps.jsonl`.
   C. What each part produced: the files, records, findings, commits or decisions, by the engine's own path for each.
   D. Who reads what it produced: search the engine and the project's files for readers of each path, check later
      transcripts for a Read of it, check whether its findings were repaired, cited or carried on. An output
      nothing reads is a finding; a reader that only checks existence is a finding.
   E. What each part caught: findings by severity, how many changed a shipped artifact, how many another part
      also caught, and the named failure case with a real instance; read the earlier `docs/analysis/step-value-*`
      files first and check whether the new sprints agree. Before writing "no catch", read the next pass's findings.
   F. A verdict per part: KEEP (with the catch that earns it), SHRINK, MERGE, SCRIPT, MOVE or CUT, with hours
      and dollars freed per sprint (upper bound where it is one), what could be lost, and the engine file:line
      that would change.
   G. The step as a whole: the smallest version that keeps every earned catch, and the redesign if larger
      than a tweak.
   H. What was not measured and whether it was available.
   Readers keep small result tables, and any script, in a directory of their own under the scratchpad, with a 10-line
   README naming each and what it holds. When a reader is done the lead copies that directory, and the reader's
   findings, beside the run's record; action 11 says which of them are committed. Readers return findings as text,
   tiered BLOCKER / DEFECT / NOTE, in parts of at most 9,000 characters (a hook denies a subagent writing a report file).

5. Dispatch the cross-cutting readers beside the step readers, each read-only, with the same brief:
   - lead time: the six classes in `steps.tsv`, the longest stretches in `intervals.jsonl`, and compactions with the
     time to recover from each (`compactions.jsonl`);
   - tokens and agent dollars, with the fixed context of each spawn (`roles.tsv`, `spawns.jsonl`);
   - operator asks (`asks.jsonl`): classify every ask as needed and unforeseeable, same decision answered before, took
     the marked recommendation, no recommendation, or not a decision;
   - tool and hook time (`tools.tsv`, `hooks.tsv` and the `.jsonl` file behind each);
   - the wait for a turn at the test suite: count distinct refusals as a floor, per seat and per hour, and the critical
     path with and without the waits;
   - advisor calls (`consults.tsv`, `consults.jsonl`): for each sprint and seat, the consults, those answered, the errors,
     those with an outcome line, and the share of each outcome. The seat `ALL` is the sum of the others. Coverage is `with_outcome` over `answered`. An outcome is
     the agent's own report and not proof of a catch: read every consult made after a compaction and class it CAUGHT,
     ADJUSTED, CONFIRMED or IGNORED.

6. Recover findings verbatim. Each reader's text is copied from its transcript into
   `findings/<reader>.md` of the report's directory by the lead, never retyped. Check a payload cut at about
   16,000 characters by asking the reader for the tail. Before a commit, read every findings file for the operator's email
   address, credentials, tokens, private keys, session ids, and text of the project's. Text quoted from a transcript or a
   file of the project's is at most two lines in one place, and only where the finding cannot be understood without it;
   trim the rest to a one-line paraphrase marked [trimmed], and list the trimmed passages in the report to the operator.

7. Settle which figures stand BEFORE any is published. One reader (`findings/reconcile.md`):
   a. takes every `WRONG: ` line from the run's record and names each table row and each reader's figure that it takes
      out, by action 3(e), and compares every figure in the findings with its table;
   b. while item 5 of BL-1578 is open, takes out every step and gate figure of each sprint that ran under the Go programs:
      its rows in `steps.tsv`, `roles.tsv` and the readers' tables, and those figures in the findings. The sprint's row
      in `sprints.tsv` stays;
   c. when item 4 is open and this run is assigned it: does what BL-1578 says is left of it, and for a comparison puts the tool's figures for
      the sprints that item 4 names beside the published ones, row by row, and explains each difference by its cause. A difference that is not
      explained is a defect of the tool until shown otherwise, and item 4 stays open;
   d. when item 5 is open and this run is assigned it: takes one sprint that ran under the Go programs and accounts by
      hand for each closed gate of `gates.jsonl` against the project's gate metrics, both ways, and for each step change
      in `steps.jsonl` against the project's step record.
   The lead writes the outcome of (c) and (d) into BL-1578 in the commit of action 11.

8. Answer every question the record can answer before it reaches the operator. Each value reading (does a
   round, panel, pass or call earn its place) ends in a verdict supported by named catches and read to the
   point of the verdict; an item open "pending a reading" is a defect of the run. While item 4 is open, a verdict rests on
   what a part caught and who reads its output, and its hours and dollars are given as not yet a base for a decision. A reading that
   overturns an earlier reader's proposal is stated in the decisions section with the evidence.

9. Decide on the standing rule. While item 4 is open, take no decision that rests on an hour or a dollar of the
   tool: list it in the report as waiting for item 4. Every other removal, merge or reshaping of a pipeline step, round or
   sub-step is decided from evidence under `.claude/rules/operator-rulings.md`, "A step with no measured value goes", and
   reported, not asked. Dropping a FILED backlog item, or narrowing a goal, is put to the operator as a choice
   with a marked recommendation, one question at a time, each with a plain-language explanation, the decision
   criteria, pros and cons, and the ground truth read first. Record each answer with its date.

10. Write the report whole, never appended, at the new path, following the structure of
    `docs/analysis/pipeline-efficiency-s323-opportunities-b261.md`: within the first 5 lines, a link to this runbook whose target is exactly `(../plans/pipeline-efficiency-analysis.md)`;
    the answer in plain numbered statements; population, method, controls, clock and scope, with the exit of the
    extraction and what its `WRONG: ` lines take out; sprint totals and
    per-step tables; whether each earlier optimization worked; the pipeline step by step in the
    order a sprint runs, each with cost, a part table (part with file:line, purpose, cost, output and its
    reader, what it caught, verdict), named catches, defects, redesigned shape, upper-bound saving with its
    overlap note, and what was not measured; what cuts across steps; ranked levers on wall clock with their
    sequencing constraints; decisions; instrument defects; corrections to earlier published figures; what was
    not established and whether it was available; how to reproduce. Every saving is marked upper bound unless
    measured, and every figure is one that action 7 let stand. While item 4 is open, the answer says at its top that
    item 4 of BL-1578 is open, what is left of it, and that no decision rests on the tool's figures. While item 5 is open,
    the section of each step of a sprint that ran under the Go programs says that its hours and dollars are withheld, and
    gives none; the sprint's totals may be given. Each step's `### ` section carries one line
    starting `Step files: ` (outside code fences) followed by backticked bare basenames such as `route.md`,
    or `ai-dlc-update/SKILL.md` for the update flow, with nothing else on the line but commas and `and`; a full path there is malformed. Each declared name must
    also appear on another line of the same section. `core/scripts/go/ai-dlc-release plan coverage` (PE1)
    checks this at push.

11. Commit as one records-only commit on `origin/main`: the report; its directory with `findings/`, the readers' small
    result tables under `steps/<step>/`, and a README that lists every file, the reader that made it and how; and the
    backlog entries the run files (one entry per goal). Of the tool's own files, `sprints.tsv`, `steps.tsv`, `roles.tsv` and
    `consults.tsv` may be committed, without the rows that action 7 took out, by action 7(b)
    too; the readers' tables and the findings are held to the same. A role, seat or step name that stands in no file under
    this repository's `core/` is the project's own: write a neutral label in its place first. `checks.txt`, the `.jsonl` files,
    `tools.tsv` and `hooks.tsv` are not committed: they hold session ids, descriptions and names of the project's. On the
    exact tree, run
    `core/scripts/go/ai-dlc-release plan shape`, `core/scripts/go/ai-dlc-release plan coverage`, the backlog verbs
    `core/scripts/go/ai-dlc-release backlog size`, `core/scripts/go/ai-dlc-release backlog receipts` and
    `core/scripts/go/ai-dlc-release backlog closes`, and step 5 of `CLAUDE.md`'s "Build process"; every figure in the report equals its
    table, and a grep for any superseded count returns zero beside a control that returns non-zero.
    Ping the operator on any question, on any decision, and on completion including an early stop.

12. Update this runbook in the same commit. Re-derive the Current state section of this file, so that it is right after the merge: the latest report, and the status of items 4 to 6 of BL-1578.
    When a step file was added, renamed or removed since the last run, re-derive action 2's list from the steps directory
    and the engine versions. After the merge, re-run the commands of action 2 and the usage line of the tool
    (`core/scripts/go/ai-dlc-release analysis extract` with no arguments prints it and exits 2), so that none prints
    what this file no longer states. The extraction itself is not run again for this.

13. Run the fresh-resume check after the docs merge: read this runbook from a fresh checkout of `origin/main` as a stranger resuming it.
    Re-run the commands of action 12 there, assert the Current state names no report path that a commit on
    `origin/main` has not landed, and run `core/scripts/go/ai-dlc-release plan shape` in that checkout as the floor.

14. Hand the plan on and stop. Write into the run's record which actions are done. Run `ListAgents`; if a local
    `ai-dlc-*` session is found (never a session of a consumer's), `SendMessage` it exactly `READ and FOLLOW docs/plans/pipeline-efficiency-analysis.md` and
    nothing else. A spent session answers `REFUSED: ...`, and only that reply advances to the next untried
    qualifying session from the same listing, idle ones first; an unspent receiver answers
    `ACCEPTED <path>` before acting. Once a session accepts, the sender has no further work and sends nothing
    further to it; if none is found there is nothing further to do. A session that accepts CONTINUES the run
    from the recorded state and does not restart it: it reads the newest
    `~/.cache/ai-dlc/handoffs/batch-*/efficiency-run.md` and the readers' findings already on disk, resumes at the first
    action not marked done there, and re-runs no reader whose findings exist. When that record marks every action done,
    or there is none, the operator has not asked for a new run: it says so to the operator and stops.
