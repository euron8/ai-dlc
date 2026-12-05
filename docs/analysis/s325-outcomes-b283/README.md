# s325 outcome readings (batch 283, cluster READINGS)

Read-only readings of graph's Claude Code transcripts and a `file://` clone of graph, recorded in `docs/backlog.md`.
Pins: `EXTRACT_WIN_END=2026-12-04T20:40:00Z` for every s325 reading (derived s324/s325 edge 2026-11-29T22:01:02.570Z);
`EXTRACT_WIN_END=2026-11-29T22:00:00Z` for the bl809 s324 reading.

- `bl974/` — BL-974 close: join-refusal resumes (`resumes_list.py`, `lead_resumes.py`, `resume_gaps.py`), the lead's
  REFUSED join and merge results (`join_refusals_lead_s325.py`, `classify.py`, with the s323 positive control in
  `classify_s323_s325.txt`), the sealed population (`mark_population.py`), the `- source: n/a` trace and the
  per-story requirements cost (`seats325.sh.txt`, `rollcopy.diff` against `roll.py`). `draft_outcome.txt` is the draft
  the BL-974 line was copied from.
- `bl1005/` — BL-1005 close: unchanged-text stories p2 shards and their spend (`scripts/bl1005_s325.py`, `run.sh.txt`,
  `out3.txt`), with checks and exclusions.
- `bl1175/` — BL-1175 s325 planning reading with every correction off (`chain.sh.txt`; `extract.diff`, `roll.diff` and
  `plan.diff` are the copies' changes against the tree's scripts), item 6 (`g2x.sh.txt`), items 8a, 8b, 8d, 8e, 8f.
- `bl809/` — BL-809 s324 reading: gate-1 re-review passes (`count.sh.txt`, `keys.sh.txt`), the record-only route
  (`route.sh.txt`, `route321.txt`, `route324.txt`) and machine hours (`pipe.sh.txt`, `hours.py`, `gates.py`; `out2/` at the
  tree's scripts, `out_af/` at af44929cc); `count.out`, `hours.out` and `gates.out` are their outputs.
- `bl1270/` — BL-1270: CITE1 and `--stack-diff` readings on batch 273 stacks 3 and 4.
- `ext/` — the shared s325 extraction driver, its edges and roll output.

Extraction outputs (`*.jsonl`, `owner.json`, csv tables), graph clones and scratch ledger copies are not committed.

The committed scripts hard-code paths under the session scratch (`/private/tmp/claude-501/s/654607012075/scratchpad/`)
and the removed worktree `/Users/n8/git/ai-dlc-wt-283-readings`; edit those paths before any re-run.
The shell scripts are committed as `.sh.txt` records of what was run (scratch-bound, see above), not as runnable files.
