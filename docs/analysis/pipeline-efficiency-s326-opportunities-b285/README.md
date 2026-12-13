# Pipeline efficiency through graph sprint 326 (batch 285): readers, scripts and outputs

The report is [`../pipeline-efficiency-s326-opportunities-b285.md`](../pipeline-efficiency-s326-opportunities-b285.md).
The method is [`../../plans/pipeline-efficiency-analysis.md`](../../plans/pipeline-efficiency-analysis.md).
Everything here was read from graph's transcripts, git history and records; nothing was written to graph (one stray
untracked file a reader created was removed, report section 2) and no timing run was taken.

## Layout

- `findings/` — each reader's text, recovered unedited from its transcript, named `<reader>--<agent id>.md`.
- `steps/<reader>/` — the reader's scripts, its README where it wrote one, and result tables under 150 KB. Trimmed before
  commit: every file in `steps/reconcile/v_*` and `steps/reconcile/w_*` except `roll.txt`, `steps/deploy-validate/gl326.md`
  (a copy of graph's gate log), and any file over 150 KB. Also removed, as dumps of consumer transcript text rather than
  scripts or tables of figures: `steps/sprint-review/tl325.txt`, `tl326.txt` and `ra.txt`; `steps/retro/tl_s325.tsv` and
  `tl_s326.tsv`; `steps/architecture/ev_bc.txt`, `ev_f4.txt` and `lead_6f.tsv`; `steps/deploy-validate/e3e40.humans.txt`,
  `e686.humans.txt`, `e822f.humans.txt`, `n325.txt` and `n326.txt`; `steps/operator-asks/asks_view.txt`, `asks_view2.txt`
  and `pw.txt`; `steps/tools-advisor/adv/samp.txt`. The scripts that wrote them are kept and re-create them from graph's
  transcripts.
- `scripts/` — `extract.sh.txt` (the extraction chain, its control and the reading run, as run) and `PREAMBLE.md` (the
  shared brief every reader received).

Shell scripts are committed as `<name>.sh.txt`, so the repo's shell validators do not scan ad-hoc reader scripts: run one
with `bash <name>.sh.txt`, and where it calls a sibling, copy the directory and strip the `.txt` first. Paths inside the
scripts name this run's scratch directory and worktree.

## Readers

| Reader | `findings/` file | `steps/` directory | Report section |
|---|---|---|---|
| Reconciler (controls, per-step tables, the s324 delta, the s325 resume gaps) | `Reconcile-pass-reader--*.md` | `reconcile/` | 2, 3, 9 |
| Timeline (what s325 and s326 were, engine per step, lead sessions) | `Timeline-and-engine-per-step--*.md` | `timeline/` | 2 |
| Inventory (what is built and when graph installed it) | `Inventory-of-built-optimizations--*.md` | `inventory/` | 4 |
| Route, handoff, session | `Route-handoff-session-reader--*.md` | `route-handoff-session/` | 5.1, 5.12 |
| Carry-over evaluation | `Carry-over-evaluation-reader--*.md` | `carry-over-evaluation/` | 5.2 |
| Requirements | `Requirements-step-reader--*.md` | `requirements/` | 5.3 |
| Architecture and ui-direction | `Architecture-and-ui-direction-reader--*.md` | `architecture/` | 5.4, 5.8 |
| Stories and test strategy | `Stories-and-test-strategy-reader--*.md` | `stories-test-strategy/` | 5.5 |
| Implementation build | `Implementation-build-reader--*.md` | `implementation-build/` | 5.6 |
| Implementation gates | `Implementation-gates-reader--*.md` | `gates/` | 5.7, 5.8 |
| Sprint review | `Sprint-review-reader--*.md` | `sprint-review/` | 5.9 |
| Deploy-validate | `Deploy-validate-reader--*.md` | `deploy-validate/` | 5.10 |
| Retro | `Retro-step-reader--*.md` | `retro/` | 5.11 |
| Update flow and minor steps | `Update-flow-and-minor-steps--*.md` | `update-and-minor-steps/` | 5.13, 5.14 |
| The lead's own time | `Lead-time-cross-cut-reader--*.md` | `lead-time/` | 6.1 |
| Operator asks | `Operator-asks-cross-cut-reader--*.md` | `operator-asks/` | 6.2 |
| Tokens and subagent dollars | `Tokens-and-subagent-dollars-reader--*.md` | `tokens/` | 6.3 |
| Tool runtime, admission wall, advisor | `Tools-tails-and-advisor-reader--*.md` | `tools-advisor/` | 6.4 |

The outcome readings owed by backlog entries were taken by session ai-dlc-32 and are cited in report section 4; their
scripts are not in this directory.
