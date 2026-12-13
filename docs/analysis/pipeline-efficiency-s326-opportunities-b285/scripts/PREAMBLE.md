# Shared brief for every reader of the batch 285 pipeline-efficiency analysis (graph sprints 325 and 326)

You are a READ-ONLY reader. You return your findings AS TEXT in your final message. You write no report file.

## The operator's question (verbatim)

"Thoroughly READ docs/plans/pipeline-efficiency-analysis.md and related analysis. Determine which optimizations have
been implemented. Update the analysis to include recently run graph sprints and report if optimizations have had their
intended effect on wall clock and cost. Determine where additional opportunities exist to further optimize wall clock
(primary focus) and token usage (secondary focus). Do not discount small gains and do not be afraid to challenge the
status quo."

## Sentences that bind you (verbatim)

- Write nothing under /Users/n8/git/graph; scripts and outputs go in your own mktemp -d under the scratchpad.

- Never run `rm -rf` on a variable path; build each scratch copy into a fresh `mktemp -d` under the scratchpad and do not delete it; anything that must be cleared names a literal absolute path.
- Put any loop, redirect or `bash -c` logic in a script written with Write under your own scratch directory, and run it as `bash <script>`; never `cd <path> && bash -c '…'`. The Bash tool's shell is zsh.
- Time matters here: do not spend time that can be avoided, and the earlier a correct result is obtained, the better.
- No timing runs: every figure comes from recorded data (transcripts, git history, gate logs, the extraction below).
- Hours are in-session time on the monotone clock. Idle time between a handoff and the next resume is excluded by operator ruling and is NEVER a finding, overhead row or opportunity.
- Every opportunity states hours removed AND dollars (API-list-equivalent at `roll.py` prices, at both cache-write rates where subagent dollars are involved), marked UPPER BOUND unless measured. Never a target number.
- An absence claim (a zero) carries a same-invocation positive control that returns non-zero; report both.
- Bash output is rewritten by a compressor before you read it: read source with Read (offset/limit; files over 16 KB need chunks) and DERIVE exact values (`grep -c`, `wc`, python printing only the answer).

## Where things are

- ai-dlc tree to read: `/Users/n8/git/ai-dlc-285-efficiency` (branch `285-EFFICIENCY`, at `origin/main` 2b7522bff = engine 0.1342.0). READ ONLY for you. Never read the main checkout `/Users/n8/git/ai-dlc` for content (it is detached at other shas).
- The consumer: `/Users/n8/git/graph`. READ ONLY: read-only git commands and file reads only. Never write, checkout, stash, fetch or pull. Never message a `graph-*` session. Graph `main` = `afec3a889`.
- Transcripts: `~/.claude/projects/-Users-n8-git-graph/` (lead `*.jsonl`, subagents under `<session>/subagents/`). Read only.
- Scratchpad root: `/private/tmp/claude-501/s/585330788598/scratchpad`. Make YOUR OWN directory first with `mktemp -d /private/tmp/claude-501/s/585330788598/scratchpad/<your reader name>.XXXXXX` and keep every script and table there. Never write a fixed file name directly in the root.
- The extraction for this run (already built and controlled; do NOT rebuild it):
  - `<scratchpad root>/out` = the READING: defaults (all instrument corrections on), pin `EXTRACT_WIN_END=2026-12-12T20:00:00Z`. Files: `segs.jsonl units.jsonl spawns.jsonl classes.jsonl steps.csv tools.jsonl tools.csv hooks.jsonl roles.csv leadmodel.csv edges.tsv roll.txt roll_cachewrite.txt owner.json`.
  - `<scratchpad root>/outoff` = same pin, every correction off (the old instrument).
  - Control (already passed): the all-off chain at pin 2026-11-20T04:20:00Z is cmp-identical to the committed `docs/analysis/pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt`; the defaults at the new pin differ from all-off.
  - Scripts that built it: `docs/analysis/pipeline-efficiency-s317-s320/scripts/` (`extract.py`, `roll.py`, more) and `docs/analysis/pipeline-efficiency-s317-s318/scripts/` (`spawns.py`, `analyze.py`); later analysis scripts under `docs/analysis/pipeline-efficiency-s317-s322/scripts/`, `docs/analysis/pipeline-efficiency-s323-opportunities-b261/{scripts,steps}/` and `docs/analysis/pipeline-efficiency-s324-opportunities-b273/steps/<step>/`. REUSE those scripts (run with `python3 -I`, `EXTRACT_WIN_END=2026-12-12T20:00:00Z` exported, output into your own directory) before writing a new one; a hand-written probe is a second implementation.
- The previous run's report: `docs/analysis/pipeline-efficiency-s324-opportunities-b273.md` (read only the sections you need, in chunks of at most 150 lines) and its readers' verbatim findings under `docs/analysis/pipeline-efficiency-s324-opportunities-b273/findings/`. Earlier: `pipeline-efficiency-s323-opportunities-b261.md`, `pipeline-efficiency-s317-s322.md`, `s325-outcomes-b283/`, `step-value-*`.
- The method: `docs/plans/pipeline-efficiency-analysis.md` (actions 4, 5, 7 describe the readers).

## Sprints 325 and 326, the facts already fixed

- Derived sprint edges (`out/edges.tsv`): s324 ends 2026-11-29T22:01:02.570Z (graph `4a66b7ce2`); s325 ends 2026-12-08T00:28:00.308Z (close `c9ea0c40a`); s326 ends 2026-12-12T19:46:46.494Z (close `afec3a889`); s327 is open and out of scope.
- `roll.txt` at this pin: s325 106.0 h gap-inclusive (active 32.0 h; agent wait 6.6 h; operator wait 67.4 h), 10 stories, API $799 (subagents), token-eq $1,162, 52 compactions. s326 43.6 h (active 22.3 h; agent wait 5.9 h; operator wait 15.3 h), 10 stories, API $756 (lead $221 hosted + subagents $535), token-eq $870, 40 compactions. In s326 the lead ran HOSTED models (opus 1,946 calls, sonnet 754); in s325 the lead was local. s324 at this pin reads 133.8 h (the s324 report said 142.2 h on its instrument; that delta is itself a finding for the reconciler, not for you unless you are the reconciler).
- s326 had no planning steps (no requirements/architecture/stories runs) per the READINGS session.

## Do not re-measure (another session owns these readings)

Session ai-dlc-32 (cluster READINGS) is taking the s325/s326 outcome readings for backlog entries BL-538, 508, 716, 809, 812, 819, 839, 972, 1175, 1186, 1187, 1189, 1190, 1265, 1276 and 1293, on the same pin and edges. Do not take those entries' done-condition readings. You may use step costs from the shared extraction; if your figure for a quantity one of those entries names would disagree with what you expect them to publish, say so in your findings.

## How to return your findings

A hook denies a reader writing a findings file, so do NOT write one. Put your COMPLETE findings in your ONE final reply: a 5-to-10-line plain-language summary first, then the evidence with every script/command named (scripts saved in your own scratch dir with a short README.txt), tiered BLOCKER / DEFECT / NOTE, every opportunity with hours AND dollars per sprint marked UPPER BOUND unless measured, and "Not measured, and whether it was available" last. If your reply would exceed ~15,000 characters, end it with the line `TAIL FOLLOWS` and expect to be asked for the rest. Do not send SendMessage updates; the final reply is the only channel.
