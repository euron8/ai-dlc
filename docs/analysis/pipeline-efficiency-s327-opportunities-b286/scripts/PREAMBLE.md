# Shared brief for every reader of the batch 286 pipeline-efficiency analysis (graph sprint 327, mid-flight)

You are a READ-ONLY reader. You return your findings AS TEXT in your final message. You write no report file.

## The operator's question (verbatim)

"Thoroughly READ docs/plans/pipeline-efficiency-analysis.md and related analysis. Determine which optimizations have
been implemented. Update the analysis to include recently completed and mid-flight graph sprints and report if
optimizations have had their intended effect on wall clock and cost.

Determine where additional opportunities exist to further optimize wall clock (primary focus) and token usage
(secondary focus). Do not discount small gains and do not be afraid to challenge the status quo.

Present the operator with your findings in plain language as well as write them to a report and align with the
operator on an action plan."

## Sentences that bind you (verbatim)

- Write nothing under /Users/n8/git/graph or under ~/.claude/projects/-Users-n8-git-graph: no edit, commit, push, stash, fetch, checkout, and no file created there. Scripts and outputs go in your own `mktemp -d` under the scratchpad. Never message any other session.
- Never run `rm -rf` on a variable path; build each scratch copy into a fresh `mktemp -d` under the scratchpad and do not delete it; anything that must be cleared names a literal absolute path.
- Put any loop, redirect or `bash -c` logic in a script written with Write under your own scratch directory, and run it as `bash <script>`; never `cd <path> && bash -c '…'`. The Bash tool's shell is zsh.
- Time matters here: do not spend time that can be avoided, and the earlier a correct result is obtained, the better.
- No timing runs, no fixture runs, no gate runs, no validator runs against graph: every figure comes from recorded data (transcripts, git history, gate logs, the extraction below).
- Hours are in-session time on the monotone clock. Idle time between a handoff and the next `/ai-dlc resume` is excluded by operator ruling and is NEVER a finding, overhead row or opportunity.
- A transcript replay counts EXECUTED calls: pair each `tool_use` with its `tool_result` by id and drop denied or `is_error` calls.
- Every figure names the population it was taken over. An absence claim (a zero) carries a same-invocation positive control that returns non-zero; report both. A number from an earlier analysis is a hypothesis until re-derived.
- "Implemented" is established by content on the ai-dlc tree named below and by what graph's installed engine version actually ran at the time measured, never by a LANDED line or a release note. Say which engine version ran each thing you measure.
- Every opportunity states hours removed AND dollars (API-list-equivalent at `roll.py` prices, at both cache-write rates where subagent dollars are involved), marked UPPER BOUND unless measured. Never a target number. A finding with no dollar figure is still reported.
- A step, round or sub-step with no measured value goes: name the failure it prevents and the findings no other round catches, or recommend its removal. Judge a rare high-consequence catch on consequence. Before writing "no catch", read the NEXT pass's findings too.
- A defect seen under a local-model lead is a pipeline finding, never a finding against the model.
- Do not narrow your scope; if something could not be measured say so and whether it was available.
- Bash output is rewritten by a compressor before you read it: read source with Read (offset/limit; files over 16 KB need chunks) and DERIVE exact values (`grep -c`, `wc`, python printing only the answer).
- Clock times in your text come from the record, never estimated.

## Where things are

- ai-dlc tree to read: `/private/tmp/claude-501/s/993211726063/scratchpad/eff` (branch `286-EFFANALYSIS`, at `origin/main` 32812dc6d = engine 0.1368.0). READ ONLY for you. Never read the main checkout `/Users/n8/git/ai-dlc` for content (it is detached at other shas). A release is the commit whose subject starts `<version>:` or `<version> —`; read an older engine's file with `git -C <tree> show "<sha>:<path>"`.
- The consumer: `/Users/n8/git/graph`. READ ONLY: read-only git commands and file reads only. It is checked out on branch `ai-dlc/carry-over/epic-fvs-closeout` (the s327 sprint branch; HEAD moves, a graph session is live). Graph local `main` = `7b64668ce` (2026-12-13T05:16Z).
- Transcripts: `~/.claude/projects/-Users-n8-git-graph/` (lead `*.jsonl`, subagents under `<session>/subagents/`). Read only.
- Scratchpad root: `/private/tmp/claude-501/s/993211726063/scratchpad`. Make YOUR OWN directory first with `mktemp -d /private/tmp/claude-501/s/993211726063/scratchpad/<your reader name>.XXXXXX` and keep every script and table there, with a 10-line README.txt naming each script and its output. Never write a fixed file name directly in the root.
- The extraction for this run (already built and controlled; do NOT rebuild it):
  - `<scratchpad root>/out` = the READING: defaults (all instrument corrections on), pin `EXTRACT_WIN_END=2026-12-23T06:00:00Z`. Files: `segs.jsonl units.jsonl spawns.jsonl classes.jsonl steps.csv tools.jsonl tools.csv hooks.jsonl roles.csv leadmodel.csv edges.tsv roll.txt roll_cachewrite.txt owner.json`.
  - `<scratchpad root>/outoff` = same pin, every correction off (the old instrument).
  - Scripts that built it: `docs/analysis/pipeline-efficiency-s317-s320/scripts/` (`extract.py`, `roll.py`, `consults.py`, more) and `docs/analysis/pipeline-efficiency-s317-s318/scripts/` (`spawns.py`, `analyze.py`); later analysis scripts under `docs/analysis/pipeline-efficiency-s317-s322/scripts/`, `docs/analysis/pipeline-efficiency-s324-opportunities-b273/steps/<step>/` and `docs/analysis/pipeline-efficiency-s326-opportunities-b285/steps/<reader>/`. REUSE those scripts (run with `python3 -I`, `EXTRACT_WIN_END=2026-12-23T06:00:00Z` exported, output into your own directory) before writing a new one; a hand-written probe is a second implementation.
- The previous run: `docs/analysis/pipeline-efficiency-s326-opportunities-b285.md` (797 lines; sections 1, 3, 4 and 7 are its answer, totals, did-it-work table and ranked plan; read the sections you need in chunks of at most 90 lines) and its readers' verbatim findings under `docs/analysis/pipeline-efficiency-s326-opportunities-b285/findings/` (your predecessor's file is your baseline). Earlier: `pipeline-efficiency-s324-opportunities-b273.md`, `pipeline-efficiency-s323-opportunities-b261.md`, `step-value-*`.
- The method: `docs/plans/pipeline-efficiency-analysis.md` (actions 4, 5, 7 describe the readers: for a step reader, parts A to H of action 4).
- Live backlog: `docs/backlog.md`; closed entries: `docs/backlog.archive.md`. The open efficiency goals are BL-809, 812, 819, 972, 974, 1186, 1187, 1189, 1190, 1265, 716.

## Sprint 327, the facts already fixed (re-derive any you lean on)

- s326 closed at graph `afec3a889` (2026-12-12T19:44:53Z). s327 is OPEN: `git -C /Users/n8/git/graph log --all --format=%h --grep='sprint 327 closed'` prints 0 lines (control `sprint 326 closed` = 1).
- s327 is a carry-over variant on branch `ai-dlc/carry-over/epic-fvs-closeout`. From graph's commit subjects: carry-over evaluation Dec 13 (planning gate PASS `planning-20261213T125123Z`); requirements Dec 13 to Dec 15 with an adversarial series that ran passes p1 to p7 (capped at p3, CHANGE_APPROACH, CUT rounds, a DIVERGENT_HARD_BLOCK at p5, terminal EXIT_CONDITION_MET at p7); architecture Dec 15 (party, elicitation, p1 to p3; planning gate PASS `planning-20261215T203546Z`); stories and test strategy from Dec 15 (14 stories; adversarial series p1 to p7 so far, capped at p3, CHANGE_APPROACH, DIVERGENT_HARD_BLOCK at p5, operator ceiling rulings at p5, p6, p7; last sprint commit `b93676f07` 2026-12-22T15:18Z). Implementation, sprint review, deploy-validate and retro have NOT started.
- Engine versions graph ran (its `chore(ai-dlc-update): reconcile distribution A → B` commits, all refs): 0.1342.0 → 0.1348.0 (2026-12-13T03:39Z to 03:59Z), 0.1348.0 → 0.1350.0 (04:58Z to 05:16Z), then NOTHING until 0.1350.0 → 0.1351.0 at 2026-12-22T18:31Z; then 0.1354.0 (21:52Z), 0.1359.0 (23:49Z), 0.1362.0 (Dec 23 01:27Z), 0.1364.0 (02:31Z self-update, 03:10Z reconcile), 0.1365.0 (03:56Z to 04:54Z). So every s327 pipeline step to date ran on 0.1350.0. Releases 0.1343.0 to 0.1350.0 are batch 285's builds of the previous report's action plan (asks carry a recommendation and evidence and a reversible decision proceeds after 30 minutes: 0.1349.0; gate holds stand down after 15 s and agents record what each advisor consult changed: 0.1347.0; skills list off for remediator and tea: 0.1346.0; late-step scripts: 0.1348.0). s327 is their first sprint. Releases 0.1351.0 to 0.1368.0 are batch 286, built from s327's own defects; none had run in a pipeline step at the pin.
- The pin is 2026-12-23T06:00:00Z; s327's row is a partial sprint. Never compare an s327 total with a closed sprint's total as if both were whole: compare like steps (carry-over evaluation, requirements, architecture, stories against s325's, the last carry-over variant with a full planning sequence, and s324's).

## How to return your findings

A hook denies a reader writing a findings file, so do NOT write one. Put your COMPLETE findings in your ONE final reply: a 5-to-10-line plain-language summary first (what a non-engineer operator needs to know), then the evidence with every script/command named, tiered BLOCKER / DEFECT / NOTE, every opportunity with hours AND dollars per sprint marked UPPER BOUND unless measured, the engine file:line (in the tree above) that would change, and "Not measured, and whether it was available" last. If your reply would exceed ~15,000 characters, end it with the line `TAIL FOLLOWS` and expect to be asked for the rest. Do not send SendMessage updates; the final reply is the only channel.
