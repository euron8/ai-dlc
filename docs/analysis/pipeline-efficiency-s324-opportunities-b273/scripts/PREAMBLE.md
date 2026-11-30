# Shared brief for every reader of the batch 273 pipeline-efficiency analysis (graph sprint 324)

You are a READ-ONLY reader. You return your findings AS TEXT in your final message. You write no report file.

## The operator's question (verbatim)

"Thoroughly READ docs/analysis/pipeline-efficiency-s317-s322.md and related analysis. Determine which optimizations
have been implemented. Update the analysis to include recently run graph sprints and report if optimizations have had
their intended effect on wall clock and cost. Determine where additional opportunities exist to further optimize wall
clock (primary focus) and token usage (secondary focus). Do not discount small gains and do not be afraid to challenge
the status quo."

## Three sentences that bind you (verbatim)

- Never run `rm -rf` on a variable path; build each scratch copy into a fresh `mktemp -d` under the scratchpad and do not delete it; anything that must be cleared names a literal absolute path.
- Put any loop, redirect or `bash -c` logic in a script written with Write under the scratchpad, and run it as `bash <script>`; never `cd <path> && bash -c '…'`.
- Time matters here: do not spend time that can be avoided, and the earlier a correct result is obtained, the better.

## Where things are

- ai-dlc tree to read (the engine, the earlier reports, the backlog): `/Users/n8/git/ai-dlc-wt-273-efficiency`
  (branch `273-efficiency`, at `origin/main` 70c7de7bb = engine 0.1281.0). READ ONLY for you. Never read the main
  checkout `/Users/n8/git/ai-dlc` for content.
- The consumer: `/Users/n8/git/graph`. READ ONLY: read-only git commands and file reads only. Never write, never
  checkout, never stash, never fetch, never pull. Never message a `graph-*` session.
- Transcripts: `~/.claude/projects/-Users-n8-git-graph/` (lead `*.jsonl`, subagents under `<session>/subagents/`). Read only.
- Scratchpad root: `/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad`.
  Make YOUR OWN directory first with `mktemp -d <scratchpad root>/<your reader name>.XXXXXX` and keep every script
  and table there (other readers share the root: never write a fixed file name directly in the root). Name that
  directory in your final message with a one-line description of each script and its output.
- The extraction for this run (already built and controlled; do NOT rebuild it):
  - `<scratchpad root>/out.efQCR6` = the READING: defaults (all instrument corrections on), pin
    `EXTRACT_WIN_END=2026-11-29T22:00:00Z`. Files: `segs.jsonl units.jsonl spawns.jsonl classes.jsonl steps.csv
    tools.jsonl tools.csv hooks.jsonl roles.csv leadmodel.csv edges.tsv roll.txt roll_cachewrite.txt owner.json`.
  - `<scratchpad root>/outoff.yzxEqK` = same pin, every correction off (the old instrument).
  - Scripts that built it: `docs/analysis/pipeline-efficiency-s317-s320/scripts/` (`extract.py`, `roll.py`, more) and
    `docs/analysis/pipeline-efficiency-s317-s318/scripts/` (`spawns.py`, `analyze.py`); the later analysis scripts are
    under `docs/analysis/pipeline-efficiency-s317-s322/scripts/` and
    `docs/analysis/pipeline-efficiency-s323-opportunities-b261/{scripts,steps}/`. REUSE those scripts (run them with
    `python3 -I`, `EXTRACT_WIN_END=2026-11-29T22:00:00Z` exported, output into your own directory) before writing a new
    one; a hand-written probe is a second implementation.
- The previous run's report: `docs/analysis/pipeline-efficiency-s323-opportunities-b261.md` (2,944 lines; read only the
  sections you need, in chunks of at most 150 lines; a Read of a file over 16 KB whole is denied by a hook, so always
  pass offset and limit) and its readers' verbatim findings under
  `docs/analysis/pipeline-efficiency-s323-opportunities-b261/findings/`. Earlier: `pipeline-efficiency-s317-s322.md`,
  `pipeline-efficiency-s323-complete-b261.md`, `s323-outcomes-b261/`, `step-value-*`.
- The method: `docs/plans/pipeline-efficiency-analysis.md` (actions 4, 5, 7 describe the readers).

## Sprint 324, the facts already fixed

- s323 closed at graph `a9b015557` (2026-11-20T04:13:06Z). s324 closed at graph `main` `4a66b7ce2`
  (2026-11-29T21:58:29Z, "finalize snapshot — sprint 324 closed"); no commit follows it on `main`. The extractor's
  derived s324 window is 2026-11-20T04:17:36Z to 2026-11-29T21:59:58Z (`out.efQCR6/edges.tsv`).
- The sprint's work ran on graph branch `ai-dlc/carry-over/base-capital-path` (local tip `c3e9dadf0`, 1,080 commits
  not on main, first commit `b00756c1e` 2026-11-21T01:57:10Z), squash-merged as `53f4d670b` (#1396); the retro on
  `ai-dlc/retro/sprint-324` merged as `f81ff305d` (#1397). Story branches: `dev/sprint-324/*`.
  Sprint artifacts: `/Users/n8/git/graph/_bmad-output/implementation-artifacts/s324/` and
  `_bmad-output/planning-artifacts/` on that branch / on main.
- `roll.txt` s324 TOTAL (defaults): elapsed 142.2 h (active 59.0 h + gaps 83.2 h = agent wait 8.6 h + operator wait
  74.7 h); API $1,428 (all subagents; the lead ran local models `qwen38flash` 10,547 calls and `deepseek41` 4,825
  calls). s323 on the same run: 75.4 h (46.2 active, 8.9 agent wait, 20.3 operator wait), API $1,332.
  These are instrument output, not yet reconciled: quote them as "roll.txt, unreconciled".
- MIXED ENGINES. s324 did NOT run on one engine. graph pulled the engine 36 times during the sprint. The engine at a
  moment is `.claude/.ai-dlc-version` at the sprint-branch commit current at that moment; the full table (UTC-5 commit
  times) is in `<scratchpad root>/engine-timeline.txt`. In short: 0.1195.0 from the first commit (11-20 20:57 EST);
  0.1198.0 to 0.1221.0 on 11-21; 0.1223.0 to 0.1232.0 on 11-22; 0.1235.0 from 11-23 10:33; 0.1241.0 to 0.1250.0 on
  11-25; 0.1253.0 to 0.1273.0 on 11-26 and early 11-27; 0.1277.0 from 11-27 21:52; 0.1281.0 from 11-28 22:38 EST.
  ATTRIBUTE EVERY EFFECT PER PASS from the engine at that pass, never from graph `main` (0.1281.0). When you judge
  whether an optimization "had its effect", first establish that the version that carries it was installed when the
  part ran; say so beside the figure. In this repo a release is the commit whose subject starts `<version>`; find it
  with `git log --format='%H %s' origin/main | grep -E '^[0-9a-f]+ <version>[: ]'`.

## Rules of evidence (the operator's standing rulings)

- NO TIMING RUNS. Never run a fixture, a gate, a suite or a benchmark. Read transcripts, git history and records.
- Every figure is derived from data and you name the derivation (script path + input) beside it. A number from an
  earlier report, a backlog entry or another reader is a hypothesis until you re-derive it.
- A zero is not a finding: any "none / 0 / absent" claim carries, from the same invocation, a control that returns
  non-zero (a token known present in the same corpus). Report both.
- Text about a program is not the program: count executed calls (pair each `tool_use` with its `tool_result` by id and
  drop denied or `is_error` calls), not mentions.
- Count both sides of a before/after the same way, on the same clock, and state the population each number was taken
  over. If the two sides are different work (different story mix, different story count), say so and normalise
  (per story, per spawn, per pass) as well as absolute.
- Hours are in-session time. The idle time between a handoff and the next resume is excluded and is never a finding.
- Dollars are API-list-equivalent at `roll.py`'s prices; give subagent dollars at both cache-write rates where the
  script gives them (`roll_cachewrite.txt`); never claim which is billed.
- Every saving you propose is an UPPER BOUND unless measured; say what it overlaps with.
- Tier findings BLOCKER / DEFECT / NOTE on consequence. Do not discount small gains: a 5-minute or $5 saving is
  still a row. Challenge the status quo: for every part ask "what would be lost if this did not exist", and answer
  from named catches, not from the step file's own claims.
- Shell: the Bash tool is zsh; bash is 3.2; BSD tools. Brace every rev-path (`"${sha}:path"`). `git grep -E` has no
  `\b`/`\s`. Use `/usr/bin/grep` in scripts. Never kill a process you did not start. Use
  `mcp__plugin_context-mode_context-mode__ctx_execute` (print only the answer) for anything over about 20 lines.
- Privacy: never quote the operator's email address, credentials or tokens; quote at most a line or two of any
  operator message.

## What to return

Your final message is the deliverable, as plain text (markdown tables welcome), in parts of at most 9,000 characters
each: if you need more, end part 1 with `[PART 1 of N — ask for the next part]` and wait to be asked. Lead with a
5-to-10-line plain-language summary a non-specialist can read, then the evidence. End with "Not measured, and whether
it was available". State every command/script that produced a figure.
