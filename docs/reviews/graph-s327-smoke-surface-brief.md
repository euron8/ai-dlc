# BRIEF: fill `docs/smoke-surface.txt` before sprint 327's first dev dispatch

**To: the graph session running sprint 327.** The operator carries this brief and it authorises nothing
beyond being read; your own pipeline rules decide how the change is made. **graph owns the final content of
the file.** The lines below are proposals for you to confirm, change or replace.

**Goal.** `docs/smoke-surface.txt` holds only comments, so every gate-1 and gate-2 run prints
`SKIP SMOKE-SURFACE (empty: write globs or none)` and `smoke-not-updated` cannot fire. Give the file its lines.

**Deadline: before the first `scripts/ai-dlc/dispatch-story.sh s327-...` call.** That call cuts the story's
worktree from a base commit, and gates 1 and 2 read the file at that base commit on every pass. Writing,
reviewing and repairing the story files does not read it, so the change can be made while the stories are
still in adversarial review.

## What to do

1. From the repo root, on the sprint branch, list the stories already dispatched:

   ```
   git branch --list 'dev/sprint-327/story-*'
   ```

   No output: the deadline has not passed. Go to step 3.

2. For each story step 1 lists, treat `smoke-not-updated` as unable to fire. Its base commit is fixed and has
   no lines, so every gate-1 and gate-2 pass prints `SKIP SMOKE-SURFACE (empty ...)`, rework passes included.
   Judge that story's smoke tests by hand at gate 3, then follow **If a story is already dispatched** for when
   to commit. If all of sprint 327's stories are listed, the check cannot run in sprint 327.

3. Confirm or change the candidate lines against `scripts/test-aws-smoke.sh` and the tests it runs. For each
   line ask: if this path changes, does a smoke test have to change with it? Then add the confirmed lines to
   `docs/smoke-surface.txt`, below the existing comments. If this project has no smoke surface, write the
   single line `none` instead.

4. Check what the lines cover, before committing. Skip this step if you wrote `none`.

   ```
   grep -vE '^[[:space:]]*(#|$)' docs/smoke-surface.txt | tr '\n' '\0' | xargs -0 git ls-files -- | wc -l
   grep -vE '^[[:space:]]*(#|$)' docs/smoke-surface.txt | tr '\n' '\0' | xargs -0 git ls-files -- | grep -ciE 'test|fixture'
   ```

   With the candidate lines unchanged, on `be1e4728d`: `71`, then `0`. The second number must be `0`.
   Then run `git ls-files -- '<line>' | wc -l` once for each line that is not an exclude. Each must be
   above 0; a line at 0 is a typo, and the validator does not report it when another line matches.

5. Commit that one file on the sprint branch, in its own commit, outside every story's range:

   ```
   git commit -m "chore(s327): declare the smoke surface" -- docs/smoke-surface.txt
   ```

6. Run the command under **Verify** and compare its output.

7. Pass `dispatch-story.sh` a `<base>` that contains the commit. A story cut from another story's tip, as 2.2 is
   from 2.1's, gets the lines only if that tip contains the commit.

8. Do not edit any sprint-327 story file for this brief. At each dev handoff, in that story's worktree, check
   its `## Smoke Test Updates` section: a product file the story changed, such as `server/aggregator.py`, must
   not be in backticks there. Any backticked path that changed in the range satisfies the check, so a
   backticked product file hides a missing smoke test. If one is, have the story's dev remove the backticks
   before the handoff.

9. When the first story reaches gate 1, read its plan file,
   `_bmad-output/implementation-artifacts/s327/gate-transition/<story>-g1-p1.plan`. It must not contain
   `SKIP SMOKE-SURFACE`.

10. Tell the operator the commit sha, the final lines, and any story that `smoke-not-updated` refused, with
    whether the refusal was right.

## Candidate lines (proposals)

```
# UI bundle
web/src/**
web/index.html
web/nginx.conf
# Aggregator API
:(glob)server/*.py
server/constants/**
# Rebalancer HTTP API
rebalancer/api.py
# Test files are not surface
:(exclude,glob)web/src/**/*.test.*
:(exclude,glob)web/src/**/__tests__/**
:(exclude)web/src/tests/**
:(exclude)web/src/pages/fixtures/**
:(exclude)web/src/test-setup.js
:(exclude,glob)server/test_*.py
:(exclude)server/conftest.py
```

| Lines | Smoke coverage that reads them | Files matched at `be1e4728d` |
|---|---|---|
| `web/src/**`, `web/index.html`, `web/nginx.conf` | `scripts/headless-ui-smoke.ts`, the UI bundle checks, the dashboard tab check (checks 7, 10, 10b, 11) | 165, 1, 1 before the excludes |
| `:(glob)server/*.py`, `server/constants/**` | `server/test_api_contract.py`, `server/test_live_smoke.py`, the alert and flows checks (checks 3, 5a, 6, 8, 9) | 107, 2 before the excludes |
| `rebalancer/api.py` | the `/api/rebalancer/*` requests (checks 6, 13, 13b) | 1 |

Decide these before you confirm the list:

- **A surface change that no smoke test could see is refused too.** `None` with a reason does not exempt a
  story; only a changed path in backticks does. An internal-only edit to `server/aggregator.py` is refused
  under `:(glob)server/*.py`. If you do not accept that, narrow or drop that line.
- `web/vite.config.js`, `subgraph/src/**` and `subgraph/schema.graphql` are not in the list. Add them if a
  change there has to change a smoke test.
- The other `rebalancer/*.py` modules are not in the list. Adding them as `:(glob)rebalancer/*.py` makes
  story 4.1, which changes `rebalancer/execution.py`, owe a smoke change that its section says it does not make.
- Keep the exclude lines. Without them a story that changes only tests is refused.
- **A merge brings in other stories' changes.** The range runs from the story's base commit. If a story merges
  the sprint branch after dispatch, another story's surface change counts as its own, and it is refused
  `smoke-not-updated` even if it changed no surface path. Report such a refusal as wrong under step 10.

## Grammar

- One git pathspec per line. Leading and trailing blanks are trimmed. The lines are read together as one set.
- Blank lines and lines starting with `#` are ignored. A comment goes on its own line: `web/src/** # ui` is
  read as one pathspec and matches nothing.
- `*` also matches `/`. Write `:(glob)server/*.py` to match one directory level only.
- `:(exclude)<path>` or `:!<path>` removes paths; `:(exclude,glob)<pattern>` removes by glob. Keep at least one
  line that is not an exclude.
- A lone `none`, in any case, declares that the project has no smoke surface.

| File at the story's base | Result |
|---|---|
| only comments, or absent | `SKIP SMOKE-SURFACE`; the check does not run; exit 0 |
| `none` | `SMOKE NO-SURFACE`; exit 0 |
| a line git rejects, or a set that matches no tracked path | `REFUSED smoke-surface-unevaluable`; exit 1 |
| valid lines, no surface path changed | `SMOKE OK (no smoke-surface path changed in ...)`; exit 0 |
| valid lines, a surface path changed and a path backticked in `## Smoke Test Updates` changed too | `SMOKE OK (<path> changed in range, beside ...)`; exit 0 |
| valid lines, a surface path changed and no backticked path changed | `REFUSED smoke-not-updated`; exit 1 |
| the story's own range changes `docs/smoke-surface.txt` | `REFUSED smoke-surface-edited`; exit 1 |

## Verify

After the commit, on the sprint branch:

```
bash scripts/ai-dlc/validate-handoff-evidence.sh --smoke _bmad-output/planning-artifacts/s327/stories/story-2-2-offramp-cost-only-reader-and-live-parity.md HEAD HEAD
```

Expected, with your own commit's sha, exit 0:

```
SMOKE OK (no smoke-surface path changed in <sha12>..<sha12>)
validate-handoff-evidence: smoke OK — _bmad-output/planning-artifacts/s327/stories/story-2-2-offramp-cost-only-reader-and-live-parity.md at <sha12>
```

`SKIP SMOKE-SURFACE` means the lines are not in the commit. `REFUSED smoke-surface-unevaluable` means git
rejected a line or no line matches a tracked path: correct the file and commit again. If you wrote `none`, the
first line is `SMOKE NO-SURFACE (declared none in docs/smoke-surface.txt at <sha12>)`.

What the check prints with the candidate lines in place:

- Story 2.2 changes `rebalancer/api.py` and not `server/test_live_smoke.py`: `REFUSED smoke-not-updated`, exit 1.
- Story 2.2 changes both: `SMOKE OK (server/test_live_smoke.py changed in range, beside smoke-surface path rebalancer/api.py)`, exit 0.
- Story 4.1 changes only `rebalancer/execution.py` and `rebalancer/config.py`: `SMOKE OK (no smoke-surface path changed in ...)`, exit 0.

## If a story is already dispatched

- Do not edit `docs/smoke-surface.txt` on a story branch. That story is refused `smoke-surface-edited`.
- If a dispatched story will still merge the sprint branch into itself before its gate 2 passes, hold the commit
  until that gate 2 has passed. A story that merges the commit into its range is refused `smoke-surface-edited`.
- Otherwise make the commit now, before the next dispatch. Stories dispatched after it are checked.
- If every sprint-327 story is dispatched, make the commit once the last one has passed gate 2, and before the
  next sprint's first dispatch. Tell the operator that sprint 327 ran without the check.
