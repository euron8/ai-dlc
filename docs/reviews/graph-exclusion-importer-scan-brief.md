# BRIEF — narrow the exclusion-importer scan to the code that is deployed

**For the operator to carry into a graph session.** It asks graph to change one file of its own,
`scripts/check-exclusion-importers.sh`. ai-dlc does not ship
that file, so no ai-dlc release can make this change. Backlog entry on the ai-dlc side: BL-1276,
dropped by the operator, not met.

**READY, not authorized.** The operator decides when a graph session starts this. A graph session
makes every change; the ai-dlc session that wrote this wrote nothing to graph.

**This now stands for Part A alone. Part B, the re-record, is WITHDRAWN: do not run it, its row check or the
Done checks.** Its script, `scripts/ai-dlc/derive-fixture-readsets.sh`, no longer ships, and the Done checks
read a record that the new push program does not write. Part A stays for one reason: a shorter scan on every
push, cost not measured. The figures below on how many pushes run the test describe the old hook, which skipped
a test whose inputs had not changed.

Every figure below carries one of four labels:

- **measured**: read from graph's files, or produced by running graph's own scripts on a scratch copy;
- **replayed**: computed from graph's past pushes by a script, not by the push hook;
- **simulated**: decided by graph's own hook functions in a scratch clone with the submodule checked out;
  the decision is the hook's, and no fixture suite was run;
- **inferred**: reasoned from the hook's code, not observed.

The scratch copies were `git archive` exports of graph commit
`be1e4728d4463ff4c218bdcd0d48b25484bc3255`, and the clone was at `87d22b1dc`, both taken 2026-12-22 with
ai-dlc 0.1350.0 installed.

## What it saves

The fixture `exclusion-importer` checks that no runtime code imports a file on the gate-side exclusion
list. Its last arm scans the whole repository, so every directory in the repository, `_bmad-output/`
included, counts as one of its inputs. Almost any commit moves one.

| | Today | After part A, the script edit | After part B, the re-record (WITHDRAWN) | Label |
|---|---|---|---|---|
| Directories the live scan walks | 3,728 | 11 | 11 | measured, scratch copy |
| Inputs the push hook compares | 3,018, of which 1,173 are at or under `_bmad-output` | about the same | 217, none under `_bmad-output` or `hook` | today: measured in graph's key record; after B: measured with graph's own tracer |
| Pushes that run the fixture, of 30 | 30 | about 16 | about 5 | today: inferred from the held record; the others: replayed, below |
| Cost of one run | 41 s when this was written; 147 s on a later, busier push | not measured | not measured | `.git/ai-dlc-fixture-durations`, a cost under load |

**Today every push runs it.** The fixture's record is held `stale` (measured, 2026-12-22). A stale record
clears only when graph's local trace matches the tree, and for this fixture two rows never match:
`hook/lib` and `hook/lib/v4-core`. The trace runs in a copy where the submodule is an empty directory, and
the hook compares it with the real checkout. The other 4,035 rows matched (measured).

**Part A alone removes that cause,** because the narrowed scan does not read the submodule. The fixture then
skips a push that moves none of its recorded inputs (simulated). But graph's committed map,
`.ai-dlc-fixture-readsets.tsv`, still lists the old whole-repository inputs for it, and the hook adds the
committed rows to the local ones. So a push that moves a listed directory, `_bmad-output/` for one, still
runs it (simulated).

**Part B removes the old rows,** and then only the 217 real inputs count.

The 16 and the 5 come from 30 consecutive push pairs in graph's `origin` reflogs, 2026-12-05 to
2026-12-22: a pair counts when a recorded input moved between the two commits (replayed). Untracked and
uncommitted files are not in those counts, and they do move inputs, so the real numbers are higher. With part A
alone, a push that changes an input also causes one more run on the next push while the record settles; with
both parts it does not (simulated), provided the trace that follows a green push records its result.

At 41 s a run, that is at most about 10 minutes of fixture time over 30 such pushes after part A, and about
17 after part B (inferred: 14 x 41 s and 25 x 41 s). Part A saves less than that, because of the extra
settling run. The saving in push wall clock is smaller, because
fixtures run in parallel.

## What coverage is lost, and the question graph answers first

After the change the check looks for importers in three places only:

- `rebalancer/` and `server/`: the two directories an excluded path can live under
  (`scripts/ai-dlc-local/lib/gate-side-exclude.sh:15-20`), and the two whose changes trigger the check
  (`scripts/ci-local.sh:1798-1803`).
- `infra/lambda/`: its Python is deployed. `infra/lib/monitoring-stack.ts:649-650` and
  `infra/lib/cicd-stack.ts:239` package its two directories as Lambda functions.

An importer anywhere else is caught today and will not be caught afterwards. That covers these tracked
Python files outside `tests/` directories (measured): 55 under `scripts/`, 1 under `subgraph/`,
`conftest.py` and `progress_monitor.py` at the root, and those under `_bmad/`, `_bmad-output/`, `docs/`,
`hook/` and `test-results/`. A new service or Lambda directory outside the three roots is not scanned
until it is added to the list in the script.

**Question for graph: is any Python file outside `rebalancer/`, `server/` and `infra/lambda/` built into a
deployed image or Lambda bundle, or copied onto a host that runs a service?** A script someone starts by hand
from a checkout does not count: a change to an excluded file needs no deploy to reach it. Known examples that
do not count, unless graph knows of a deployed copy: `progress_monitor.py` (`README.md:207-208`),
`scripts/router-win-monitor.sh:207` and `scripts/deploy-validate/run-deployed-ranges.sh:65`. Check one by
name: `scripts/migrate-rebalancer-sqlite-to-pg.py:9-12` describes a run inside the live container, and neither
Dockerfile copies `scripts/` into it.

What was checked: `rebalancer/Dockerfile` copies its own build
context, `server/Dockerfile` copies `server/` and `config/`, and a search of `infra/lib`, `infra/bin`,
`docker-compose.yml` and `.github` found no `scripts/*.py`, and none for `progress_monitor` in the
compose files, the Dockerfiles, `infra/`, `.github` or `scripts/`. What was not checked: anything started by
cron or by a host outside those files. `scripts/lib/test-smoke/chainhead_monitor_shim.py` and
`check_external_chainhead.py` are the originals of two Lambda files; the deployed copies are the ones in
`infra/lambda/`, which stays scanned.

## Part A: the script edit

Run everything from `/Users/n8/git/graph`, the main checkout. Start when no other graph session is working in
that checkout, because the steps commit there. Part A goes out alone.

1. Answer the question above from graph's own knowledge of its deployments, and write the answer, with
   what it was checked against, in the commit message of step 4.
   - If the answer is no, go to step 2.
   - If the answer is yes, stop and report the directory to the operator. The roots list needs that
     directory, and this brief was not rehearsed with it.

2. Save this patch as `/tmp/exclusion-importer.patch`:

```diff
--- a/scripts/check-exclusion-importers.sh
+++ b/scripts/check-exclusion-importers.sh
@@ -8,7 +8,8 @@
 #
 # Usage:
 #   check-exclusion-importers.sh [<scan-root>]
-#     scan-root : root searched for importers (default: repo root derived
+#     scan-root : tree whose runtime roots (rebalancer/, server/, infra/lambda/)
+#                 are searched for importers (default: repo root derived
 #                 from this script's location). Must be parameterizable so
 #                 fixture test trees can be scanned instead of the live repo.
 #
@@ -80,6 +81,17 @@
   exit 0
 fi
 
+# Runtime roots: the service dirs an excluded path lives under (gate-side-exclude.sh
+# contract), plus the Lambda asset bundles that infra/lib deploys.
+roots=()
+for r in rebalancer server infra/lambda; do
+  [ -d "$SCAN_ROOT/$r" ] && roots+=("$SCAN_ROOT/$r")
+done
+if [ "${#roots[@]}" -eq 0 ]; then
+  echo "ERROR: no runtime root (rebalancer/, server/, infra/lambda/) under $SCAN_ROOT" >&2
+  exit 1
+fi
+
 found=0
 
 for entry in "${paths[@]}"; do
@@ -110,7 +122,7 @@
   hits=$(
     grep -rnE \
       "^[[:space:]]*(import[[:space:]]+${module_name}([[:space:],;#]|$)|from[[:space:]]+${dotted}[[:space:]]+import|import[[:space:]]+${dotted}([[:space:],;#]|$))" \
-      "$SCAN_ROOT" \
+      "${roots[@]}" \
       --include='*.py' \
       --exclude-dir=tests \
       2>/dev/null \
@@ -129,5 +141,5 @@
   exit 1
 fi
 
-echo "OK: no runtime importers found for any exclusion-listed module under $SCAN_ROOT"
+echo "OK: no runtime importers found for any exclusion-listed module under: ${roots[*]}"
 exit 0
```

3. Apply it and check the syntax. Each command must exit 0:

```bash
git apply --check /tmp/exclusion-importer.patch
git apply /tmp/exclusion-importer.patch
bash -n scripts/check-exclusion-importers.sh
```

   If `git apply --check` fails, the file has changed since `be1e4728d`. Stop and report to the operator.

4. Commit that one file on a branch, following graph's normal process. Do not push yet. Then run the
   check in "How to verify part A" and continue only when its last line is `ALL AS EXPECTED`.

5. Once the check in "How to verify part A" ends with `ALL AS EXPECTED`, push part A alone and merge by
   graph's normal process.

## How to verify part A

Save this as `/tmp/exclusion-importer-verify.sh` and run it after the commit in step 4 as
`bash /tmp/exclusion-importer-verify.sh <sha>~1 <sha>`, where `<sha>` is the step 4 commit. It
works on exported copies in a temporary directory and does not touch the checkout.

```bash
#!/usr/bin/env bash
# usage: verify.sh <commit before the change> <commit with the change>
set -u
W="$(mktemp -d)"; bad=0
mkdir "$W/old" "$W/new"
git archive "$1" | tar -xf - -C "$W/old"
git archive "$2" | tar -xf - -C "$W/new"
say() { # <got> <want> <label>
  if [ "$1" = "$2" ]; then echo "ok   $3: exit $1"; else echo "BAD  $3: exit $1, expected $2"; bad=1; fi
}
for t in old new; do
  bash "$W/$t/scripts/tests/test-exclusion-importers.sh" > "$W/$t.out" 2>&1; say $? 0 "$t six arms"
  [ "$(grep -c '^PASS (' "$W/$t.out")" = 6 ] || { echo "BAD  $t: not six PASS lines"; bad=1; }
done
plant() { # <dir> <import line> <want old> <want new>
  local t want
  for t in old new; do
    [ "$t" = old ] && want="$3" || want="$4"
    printf '%s\n' "$2" > "$W/$t/$1/zz_plant.py"
    bash "$W/$t/scripts/check-exclusion-importers.sh" "$W/$t" > "$W/plant.out" 2>&1
    say $? "$want" "$t, '$2' in $1"
    if [ "$want" = 1 ] && ! grep -q 'zz_plant\.py:1:' "$W/plant.out"; then echo "BAD  the planted file is not named"; bad=1; fi
    rm "$W/$t/$1/zz_plant.py"
  done
}
I='import execlog_reason_classify'
plant rebalancer "$I" 1 1
plant server "$I" 1 1
plant infra/lambda/chainhead-monitor "$I" 1 1
plant infra/lambda/execution-state-gate "$I" 1 1
plant scripts "$I" 1 0
plant subgraph "$I" 1 0
plant rebalancer 'import execlog_reason_other' 0 0
plant rebalancer/tests "$I" 0 0
mkdir "$W/empty"
for t in old new; do
  bash "$W/$t/scripts/check-exclusion-importers.sh" "$W/empty" > /dev/null 2>&1
  [ "$t" = old ] && say $? 0 "old, tree with no runtime root" || say $? 1 "new, tree with no runtime root"
done
[ "$bad" = 0 ] && echo "ALL AS EXPECTED" || { echo "NOT AS EXPECTED"; exit 1; }
```

Exit 1 is red (an importer was found), exit 0 is a pass. What the rehearsal showed, and what graph must
see:

| Case | Before | After |
|---|---|---|
| The six arms of `scripts/tests/test-exclusion-importers.sh` | pass | pass |
| Importer planted in `rebalancer/`, `server/` or either `infra/lambda/` directory | red | red |
| Importer planted in `scripts/` or `subgraph/` (the lost coverage) | red | **pass** |
| Control: a different module imported in `rebalancer/` | pass | pass |
| Control: importer in `rebalancer/tests/`, which the check has always ignored | pass | pass |
| A tree with none of the three roots | pass | red, with an error naming the roots |

## Part B: re-record the fixture's inputs (WITHDRAWN)

**WITHDRAWN. Do not run these steps.** The script in step 1 no longer ships.

Do this on the same branch, right after the part A commit and before any push. The hook's record is `stale`
today, and a stale record is rebuilt from the new input list. If part A is pushed alone first, the record
settles with the old list and the hook carries that list forward, so part B then takes effect later
(inferred).

**What it touches.** The only supported command that rewrites the committed map is the one in step 1. It
replaces this fixture's 18,230 rows, and it also drops the rows of every fixture that has an `inputs.decl`:
41,273 rows of 116 fixtures. The hook reads those fixtures' `inputs.decl` and not the map, so their rows are
unused. There is no option that keeps them. Do not edit the map by hand.

**Why the other fixtures stay safe, and the condition to check.** The hook sees files inside the submodule
`hook/lib/v4-core` only because the map names them. If the map named none, a submodule change would no
longer re-run a fixture that depends on it (backlog entry BL-1351 on the ai-dlc side). In the rehearsal the
re-recorded map still named the same 218 submodule files for 61 fixtures, among them all 21 others without
an `inputs.decl`, and no row of those 21 changed (measured). Editing a submodule file, or bumping the
submodule with a content change, still ran all 21 (simulated); with every submodule row removed as a
control, it ran only 4. A bump that only adds a file is missed with today's map and with the new one alike
(simulated); BL-1351 covers that, and this change makes it neither better nor worse. Step 2 checks
this condition on graph's real result.

1. Run the tracer in the main checkout, without `sudo`. Use this exact list. `--all` or `--reconcile` would
   re-trace the other fixtures in a copy where the submodule is empty, and could remove the submodule rows that
   keep them safe:

```bash
bash scripts/ai-dlc/derive-fixture-readsets.sh --list "exclusion-importer" --tracer sandbox
```

   It took 66 s and 218 s on two scratch copies (measured, the second on a busy box); graph's checkout is larger and was not timed. It also worked
   with uncommitted `_bmad-output` changes present (measured), so those can stay. Expect exit 0 and a line
   `exclusion-importer  <n> paths`, with `n` near 217. If it fails while copying `.git`, git was repacking in
   the background: run it again once. If it fails twice, stop and report.

2. Before committing, save this as `/tmp/exclusion-importer-rowcheck.sh` and run it with `bash` from the
   checkout:

```bash
#!/usr/bin/env bash
# usage: rowcheck.sh   (run in the checkout, after the re-record and before committing the map)
set -u
M=.ai-dlc-fixture-readsets.tsv; T="$(mktemp -d)"
git show HEAD:"$M" > "$T/old"; cp "$M" "$T/new"
for d in tests/fixtures/*/; do
  f="$(basename "$d")"
  [ -f "$d/inputs.decl" ] || [ "$f" = exclusion-importer ] || echo "$f"
done > "$T/keep"
rows() { awk -F'\t' 'NR == FNR { k[$1] = 1; next } !/^#/ && ($1 in k)' "$T/keep" "$1" | sort; }
rows "$T/old" > "$T/old.rows"; rows "$T/new" > "$T/new.rows"
echo "rows of other fixtures without inputs.decl: $(grep -c . "$T/old.rows") before, $(grep -c . "$T/new.rows") after"
echo "fixtures naming a submodule file after: $(awk -F'\t' '$2 ~ /^hook\/lib\/v4-core\//{print $1}' "$T/new" | sort -u | grep -c .)"
echo "exclusion-importer rows: $(grep -c '^exclusion-importer	' "$T/old") before, $(grep -c '^exclusion-importer	' "$T/new") after"
if [ -s "$T/old.rows" ] && cmp -s "$T/old.rows" "$T/new.rows" &&
   awk -F'\t' '$1 != "exclusion-importer" && $2 ~ /^hook\/lib\/v4-core\//{n = 1} END{exit !n}' "$T/new.rows" &&
   ! grep -qE '^exclusion-importer	(_bmad-output|hook)(/|$)' "$T/new" && grep -q '^exclusion-importer	rebalancer' "$T/new"
then echo "SAFE TO COMMIT"; else echo "DO NOT COMMIT"; exit 1; fi
```

   The last line must be `SAFE TO COMMIT`. In the rehearsal it was, with 8,924 rows before and after for the
   other fixtures, 61 fixtures naming a submodule file, and 18,230 rows going to 217 for this one. It printed
   `DO NOT COMMIT` for a map with the submodule rows removed, for a map missing one other fixture, and for the
   map as it is today (measured).

   If it prints `DO NOT COMMIT`, run `git checkout -- .ai-dlc-fixture-readsets.tsv`, stop, and report its
   output to the operator. Part B then waits for an ai-dlc release that carries BL-1351. Push part A alone;
   it is worth the middle column of the table until then.

3. Commit the map on the same branch, push both commits, and merge by graph's normal process.

## Done (WITHDRAWN)

**WITHDRAWN. Do not run these checks.** The new push program does not write the record they read.

The hook's key record for the fixture is:

```bash
K=~/.cache/ai-dlc/verdicts/fixture-keys/86f8e06019e92589997fc090269da666fbe3456c/exclusion-importer.key
```

**Check right after the push in part B step 3 finishes green.** The fixture runs on that push, because its
own script changed. The first number must be 0 and the second above 0. Today the first is about 2,000:

```bash
grep -cE '^(_bmad-output|hook)/' "$K"
grep -cE '^rebalancer/' "$K"
```

**Then check `grep '^#state' "$K"`.** It must print `#state ok`; today it prints `#state stale`. If it still
prints `stale`, one of the 217 inputs changed between the re-record and the push. Check once more after the
next green push that changes nothing under `rebalancer/`, `server/`, `infra/lambda/`, `scripts/` or
`tests/fixtures/`.

**If only part A was pushed,** the numbers do not change. Check `#state ok` after the second green push that
changes nothing in those directories.

If a check fails, copy the hook's lines that name `exclusion-importer` and the record's `#state` line into
the report and stop.

## Report back

Report to the operator on any question, on any decision, on completion, and on an early stop.
Include the answer to the question, the commit and the verify script's output.
