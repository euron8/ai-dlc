# Pipeline efficiency through graph sprint 324 (batch 273): readers, scripts and outputs

The report is [`../pipeline-efficiency-s324-opportunities-b273.md`](../pipeline-efficiency-s324-opportunities-b273.md).
The method is [`../../plans/pipeline-efficiency-analysis.md`](../../plans/pipeline-efficiency-analysis.md).
Everything here was read from graph's transcripts, git history and records; nothing was written to graph and no timing
run was taken.

## Layout

- `findings/` — each reader's text, recovered unedited from its transcript by `scripts/recover.py` (every reply over 400
  characters and every message it sent, in order, each under a comment giving its UTC time). A reader that sent numbered
  parts and then one complete reply appears with both; the last complete reply is the one to read.
- `steps/<reader>/` — the reader's scripts, its README, and result tables of at most 6 KB. Larger outputs and dumps of
  consumer text (timelines, human turns, copies of consumer files) are not committed; each script regenerates its own.
- `out/` — the extraction's outputs for this run.
- `scripts/` — the commands this run used to build the extraction, recover the findings and assemble this directory.
- [`../pipeline-efficiency-s324-outcomes-b273/scripts/`](../pipeline-efficiency-s324-outcomes-b273/scripts/) — the
  outcome readers' scripts, at the path the backlog entries' `Outcome measured:` paragraphs cite.

## Readers

| Reader | `findings/` file | `steps/` directory | Report section |
|---|---|---|---|
| Reconciler (instrument controls, per-step tables, operator-wait decomposition) | `reconcile.md` | `reconcile/` | 3, 4, 10 |
| Timeline (what s324 was, engine per step, sessions) | `timeline.md` | `timeline/` | 3 |
| Inventory (what is built and when graph installed it) | `inventory.md` and five `Inventory-*.md`, `Part-3-*.md` sub-readers | `inventory/` | 5 |
| Route, handoff, session | `step-route.md` | `route-handoff-session/` | 6.1, 6.12 |
| Carry-over evaluation | `step-carryover.md` | `carry-over-evaluation/` | 6.2 |
| Requirements | `step-requirements.md` | `requirements/` | 6.3 |
| Architecture and ui-direction | `step-architecture.md` | `architecture/` | 6.4 |
| Stories and test strategy | `step-stories.md` | `stories-test-strategy/` | 6.5 |
| Implementation build | `step-impl-build.md` | `implementation-build/` | 6.6 |
| Implementation gates | `step-impl-gates.md` | `implementation-gates/` | 6.7 |
| Gate validation | `step-gate-validation.md` | `gate-validation/` | 6.8 |
| Sprint review | `step-review.md` | `sprint-review/` | 6.9 |
| Deploy-validate | `step-deploy.md` | `deploy-validate/` | 6.10 |
| Retro | `step-retro.md` | `retro/` | 6.11 |
| Update flow and minor steps | `step-update-minor.md` | `update-and-minor-steps/` | 6.13, 6.14 |
| The lead's own time | `hand-lead.md` | `lead-time/` | 7.1 |
| Operator asks | `hand-asks.md` | `operator-asks/` | 7.2 |
| Tokens and subagent dollars | `hand-tokens.md` | `tokens/` | 7.4 |
| Tool runtime, admission wall, serial tails | `hand-tools.md` | `tools/` | 7.3, 7.6 |
| Advisor calls | `hand-advisor.md` and four `Classify-advisor-catches-*.md` sub-readers | `advisor/` | 7.6 |
| Outcome readings: BL-538, 583, 846, 397 | `outcome-a.md` | `outcome-a/` | 5 |
| Outcome readings: BL-512, 541, 804, 972, 974, 1030, 1166 | `outcome-b.md`, `Outcome-readings-*.md` | `outcome-b/`, `outcome-b-fork-a/`, `outcome-b-fork-b/` | 5 |
| Outcome readings: BL-1167, 1168, 1174, 1175, 1189, 1190, 1255 | `outcome-c.md` | `outcome-c/` | 5 |
| Integration-check runs by mode, re-derived after the report (BL-1189) | — | `outcome-c/sic_runs.out.txt`; script `sic_runs.py` in the outcomes directory | 5, 6.9, 11 |
| Mid-turn operator text (does counting queued operator messages move a figure) | `midturn-reader.md` | `midturn/` | 11 |

## `out/`

| File | What it is |
|---|---|
| `roll.txt` | Default chain at `EXTRACT_WIN_END=2026-11-29T22:00:00Z`, rolled with this commit's `roll.py` (`STORIES[324]`, `FALLBACK[324]`) |
| `roll.before-s324-constants.txt` | The same extraction rolled with `roll.py` as at `origin/main` `70c7de7bb`: s324's token-equivalent reads PENDING |
| `roll_cachewrite.txt`, `steps.csv`, `edges.tsv` | The same default chain's other outputs (before the constants) |
| `roll.all-off.txt` | Same pin, every instrument correction off (cache tier at its default) |
| `roll.control-2026-11-20T0420Z.all-off.tier0.txt` | The runbook's action 3 control: `cmp`-identical to `pipeline-efficiency-s323-complete-b261/out/roll.monotone-clock.txt` |
| `engine-timeline.txt` | The engine version at each first-parent commit of graph's sprint branch where it changes |

## `scripts/`

| Script | What it does | How to run |
|---|---|---|
| `extract-chain.sh.txt` | The control run, the reading run and the all-off run at the new pin, with the three `cmp` controls | `bash extract-chain.sh.txt` (edit the scratch paths at its top) |
| `control2.sh.txt` | The control with `ROLL_CACHE_TIER=0`, which is the one that reproduces the committed roll | `bash control2.sh.txt` |
| `engine-timeline.sh.txt` | Prints `out/engine-timeline.txt` from graph, read only | `bash engine-timeline.sh.txt` |
| `recover.py` | Recovers every reader's text from its transcript | `python3 -I recover.py <subagents dir> <out dir>` |
| `assemble.sh.txt` | Builds `findings/`, `steps/` and `out/` from the scratch directories and runs the privacy scan | `bash assemble.sh.txt` |
| `outcome-scripts.sh.txt` | Copies the outcome readers' scripts to the path their paragraphs cite and checks every cited path resolves | `bash outcome-scripts.sh.txt` |
| `build-report.py` | Joins the report's part files and applies the `roll.py` and runbook edits | `python3 -I build-report.py` |
| `apply-backlog.py`, `bl-1265.md` | Appends the outcome paragraphs, the closes and the new entry to `docs/backlog.md` | `python3 -I apply-backlog.py <backlog.md>` |
| `PREAMBLE.md`, `RETURN-FORMAT.md` | The shared brief every reader was given | — |

The scripts name this run's scratch directory in absolute paths; a later run changes those paths, not the logic.
Every shell script in this directory and under `steps/` and the outcomes directory is committed as `<name>.sh.txt`: they are
evidence, not shipping code, and the repo's shell validators (portability, executable bit, the fixture input lists) read
every tracked `*.sh`. A script that calls a sibling names it without the `.txt`.

## Known limits

- A reader could not write a findings file (a hook denies it), so findings were recovered from transcripts.
- Three readers computed some counts inline; their texts say which (the route reader, the requirements reader, and the
  inventory reader's per-entry counts, which were consolidated by hand).
- The token reader's per-story figures use a wrong story count (14); the report's section 11 corrects them to 19.
- `midturn-reader.md` is the reader's final reply with one operator sentence replaced by a description. Three of its
  corrected copies are now the committed scripts (`steps/deploy-validate/ev.py` and `tx.py`,
  `steps/route-handoff-session/ev.py`): they count operator text typed mid-turn, so a rerun of those three prints
  the unpublished counts the reader lists as moved, and every published figure as before. `steps/midturn/` holds
  the scripts the reader wrote.
- Trimmed: no operator message is quoted beyond a few words; consumer-text dumps the readers kept in scratch are not here.
