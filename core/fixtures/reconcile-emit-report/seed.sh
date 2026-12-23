#!/usr/bin/env bash
# reconcile-emit-report/seed.sh — a consumer with a real in-place core drift, and three candidate
# reports: one carrying emit-report's rendered mechanical region verbatim, one with NO region, and
# one whose region was hand-edited to drop the blocker. run.sh proves --verify passes the first and
# fails the other two. Idempotent.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"

D_ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
C_ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
if [ -n "$D_ROOT" ] && [ -f "$D_ROOT/core/skills/ai-dlc-update/reconcile/emit-report.sh" ]; then
  EMIT="$D_ROOT/core/skills/ai-dlc-update/reconcile/emit-report.sh"
elif [ -n "$C_ROOT" ] && [ -f "$C_ROOT/.claude/skills/ai-dlc-update/reconcile/emit-report.sh" ]; then
  EMIT="$C_ROOT/.claude/skills/ai-dlc-update/reconcile/emit-report.sh"
else
  echo "FIXTURE ERROR: emit-report.sh not found in either layout" >&2
  exit 2
fi

# IN PROCESS (BL-878), ON THE CALLER'S REQUEST. reconcile-emit-report, emit-report-refusal and
# procsub-staged-refusal-boot run this seed as `RER_SEED_INPROC=1 bash seed.sh`: the seed render is then a subshell that sources the subject and calls
# er_main, one fx_inproc pass (lib/mutant.sh), never `bash emit-report.sh`. Not lib/inproc.sh: emit-report-refusal
# declares an unguarded bash subject, and inproc.sh's own operand sources would read as unpaired P2 drives there.
# Any other caller gets the program run.
# RER_SEED_MARK=1 makes this pass write the `#inproc` parent marker (scripts/validate-fixture-invocations.sh, AN
# IN-PROCESS PARENT MARKER). Two callers ask for it. procsub-staged-refusal-boot covers the children this render starts
# with `nested` rows, which need the marker. reconcile-emit-report writes a marker on each of its other passes of this
# subject, and a subject's markers must equal its `inproc:` rows, so this pass needs one too. Unset, none is written.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT, and sourcing an emit-report.sh that predates the wrap would run its
# whole body here, so in process its two halves are read first and the answer is this seed's exit code, which every
# requesting caller maps: neither the `er_main() {` line nor the column-0 source guard -> exit 3 (the caller prints
# SKIP and never an ok); exactly one half -> exit 4 (the caller FAILs, naming it on this stderr); a subject the
# gate cannot read -> exit 2.
RER_INPROC=0
if [ "${RER_SEED_INPROC:-}" = 1 ]; then
  RER_INPROC=1
  er_def=0; er_guard=0
  grep -q '^er_main() {$' "$EMIT"; _gx=$?
  [ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $EMIT (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$_gx" -ne 0 ] || er_def=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$EMIT"; _gx=$?
  [ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $EMIT (grep exit $_gx) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$_gx" -ne 0 ] || er_guard=1
  [ "$er_def$er_guard" != 00 ] || exit 3
  if [ "$er_def" = 0 ]; then echo "   FAIL  $EMIT carries the column-0 source guard but no \`er_main() {\` line -- a respelled subject this fixture cannot drive" >&2; exit 4; fi
  if [ "$er_guard" = 0 ]; then echo "   FAIL  $EMIT defines \`er_main() {\` but carries no column-0 source guard -- a respelled subject; sourcing it would run er_main in this shell" >&2; exit 4; fi
  [ -f "$HERE/../lib/mutant.sh" ] || { echo "FIXTURE ERROR: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
  . "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: sourcing lib/mutant.sh failed" >&2; exit 2; }
fi

WORK="$(mktemp -d "${TMPDIR:-/tmp}/reconcile-emit.XXXXXX")" || exit 2
DIST="$WORK/dist"
CONSUMER="$WORK/consumer"
mkdir -p "$DIST/core/schemas" "$CONSUMER/.claude/schemas"

printf '{\n  "rule": "original"\n}\n' > "$DIST/core/schemas/thing.json"

# THE SUBJECT OF run.sh's MOVED-REF ARMS, and it is shaped to reproduce the incident exactly.
#
# Those arms move a branch across a core change and require the region to change. That proves
# nothing unless the region's OTHER rows hold still — if the move also adds a bucket row, the
# arm fires on the bucket and would pass against a renderer carrying no content key at all.
# So this file is upstream-modified base->theirs ALREADY: its bucket row exists in the approved
# render, and a further edit to its CONTENT moves the `core/` tree while every row keyed on
# STATUS+path stays byte-identical. The consumer carries the BASE bytes at the installed path
# (`core/scripts/<x>` lands at `scripts/ai-dlc/<x>`), which keeps it out of CLASSIFY and so out
# of the orientation block, whose sample WOULD render its bytes.
#
# Measured while building this: with the file merely PRESENT at base and theirs unchanged, the
# harmful move added `UPSTREAM-MOD+consumer-deleted->CLASSIFY` plus three orientation lines, and
# the arm passed for the wrong reason. run.sh re-derives that hold-still property on every run
# rather than trusting this comment.
mkdir -p "$DIST/core/scripts" "$CONSUMER/scripts/ai-dlc"
printf '#!/usr/bin/env bash\necho MOVED-REF-PROBE base\n' > "$DIST/core/scripts/moved-ref-probe.sh"
cp "$DIST/core/scripts/moved-ref-probe.sh" "$CONSUMER/scripts/ai-dlc/moved-ref-probe.sh"

# THE FOUR TEMPLATES `template-sites.md`'s `template_manifest:` NAMES, at the paths it names them.
#
# Before this the seed committed no `templates/*.template` at all, so every row of step 3b's
# classification bucketed CONSUMER-MISSING-NOOP — `ours_present` is tested FIRST, and with no
# consumer file the template delta is never consulted. One bucket out of four, reached for a
# reason that has nothing to do with the template delta the classifier exists to read.
#
# The four are seeded to reach ALL FOUR buckets in ONE render, which is what makes the row
# assertion below a statement about the classifier rather than about its fallback:
#   CLAUDE.md.template              CHANGED base->theirs, consumer HAS CLAUDE.md
#                                     -> TEMPLATE-PROSE-MERGE   (token-prose kind)
#   settings.json.template          CHANGED base->theirs, consumer HAS .claude/settings.json
#                                     -> TEMPLATE-JSON-MERGE    (json-merge kind)
#   coding-conventions.md.template  byte-IDENTICAL at both refs, consumer HAS the file
#                                     -> TEMPLATE-UNCHANGED-NOOP
#   QUICKSTART.md.template          present at both refs, consumer does NOT have QUICKSTART.md
#                                     -> CONSUMER-MISSING-NOOP
# The two MERGE buckets are the ones carrying step-7 actions that rewrite a live consumer file,
# so they are the rows whose omission costs something; the two NOOPs are the near-misses that
# stop "every row is a merge" from passing.
#
# `templates/` is OUTSIDE `core/`, which is the whole reason step 3b exists as a separate mode —
# the core-manifest globs in setup-sites.md cannot see these paths, so nothing in the default
# preclassify run buckets them and no other section of the region moves because they are here.
mkdir -p "$DIST/templates" "$CONSUMER/docs" "$CONSUMER/.claude"
printf '# {project_name}\n\nboilerplate at base.\n\n- Deploy command: `{deploy_command}`\n' \
  > "$DIST/templates/CLAUDE.md.template"
printf '# Coding conventions\n\nUnchanged boilerplate.\n\n- Style: `{style}`\n' \
  > "$DIST/templates/coding-conventions.md.template"
printf '# Quickstart\n\nboilerplate at base.\n\n- Start: `{start_command}`\n' \
  > "$DIST/templates/QUICKSTART.md.template"
printf '{\n  "hooks": {},\n  "env": {"AT": "base"}\n}\n' \
  > "$DIST/templates/settings.json.template"

git -C "$DIST" init -q
git -C "$DIST" -c user.email=f@f -c user.name=fixture add -A
git -C "$DIST" -c user.email=f@f -c user.name=fixture commit -q -m base
BASE="$(git -C "$DIST" rev-parse HEAD)"
THEIRS="$BASE"

# Consumer edits the core schema IN PLACE → a HARD blocker the mechanical region must carry.
printf '{\n  "rule": "consumer-edited"\n}\n' > "$CONSUMER/.claude/schemas/thing.json"

# A BOTH-ADDED file: upstream and the consumer each added the same path independently, with
# DISTINGUISHABLE exclusive content on each side. This is the CLASSIFY shape whose resolution
# is prose, and prose is where OURS and THEIRS get swapped -- the sentinels below let run.sh
# assert the orientation block attributes each side's line to the correct side.
mkdir -p "$DIST/core/skills/ai-dlc/templates" "$CONSUMER/.claude/skills/ai-dlc/templates"
printf 'shared line\nSENTINEL-THEIRS-ONLY upstream process class\n' \
  > "$DIST/core/skills/ai-dlc/templates/classes.md"
# The moved-ref probe is upstream-modified in this same commit, so its bucket row is already in
# the APPROVED render and a later content move cannot add one. See the block above.
printf '#!/usr/bin/env bash\necho MOVED-REF-PROBE approved\n' > "$DIST/core/scripts/moved-ref-probe.sh"
# TWO of the four templates move at theirs; the other two are left byte-identical DELIBERATELY.
# A seed that moved all four could not tell TEMPLATE-UNCHANGED-NOOP from a classifier that never
# compared the two refs, and a seed that moved none could not produce either MERGE bucket.
printf '# {project_name}\n\nboilerplate at THEIRS, one line added.\n\n- Deploy command: `{deploy_command}`\n' \
  > "$DIST/templates/CLAUDE.md.template"
printf '{\n  "hooks": {"SessionStart": []},\n  "env": {"AT": "theirs"}\n}\n' \
  > "$DIST/templates/settings.json.template"
git -C "$DIST" -c user.email=f@f -c user.name=fixture add -A
git -C "$DIST" -c user.email=f@f -c user.name=fixture commit -q -m theirs-adds-template
THEIRS="$(git -C "$DIST" rev-parse HEAD)"
printf 'shared line\nSENTINEL-OURS-ONLY consumer domain class\n' \
  > "$CONSUMER/.claude/skills/ai-dlc/templates/classes.md"

# THREE OF THE FOUR GENERATED FILES, at the `consumer:` paths the manifest names. QUICKSTART.md
# is left ABSENT on purpose: it is the only seed that reaches CONSUMER-MISSING-NOOP once the
# templates exist, and without it that bucket is unreachable from this fixture. These carry
# FILLED-IN token values, not the raw template bytes, because that is what a real consumer holds
# and the classifier's contract is that it never hash-compares ours against the template.
printf '# fixture-consumer\n\nboilerplate at base.\n\n- Deploy command: `make deploy`\n' \
  > "$CONSUMER/CLAUDE.md"
printf '# Coding conventions\n\nUnchanged boilerplate.\n\n- Style: `two-space`\n' \
  > "$CONSUMER/docs/coding-conventions.md"
printf '{\n  "hooks": {},\n  "env": {"AT": "consumer"}\n}\n' \
  > "$CONSUMER/.claude/settings.json"

# A SYMBOLIC spelling of theirs, parked at the same commit the sha-spelled assertions use.
# `--verify` re-renders from whatever the caller passes, so a branch is the shape of theirs an
# operator actually types (`origin/main`, `main`, "upstream HEAD") and the shape whose RESOLUTION
# can change between the dry run that was approved and the apply that writes. run.sh moves this
# ref; nothing above reads it.
MOVEREF="fixture-moving-theirs"
git -C "$DIST" branch -f "$MOVEREF" "$THEIRS"

# A PUSH-CANDIDATE LEDGER. Without one, `ledger-reverify.sh` short-circuits on a missing file
# and the region's ledger section renders `none` — so every assertion about that section passes
# on an empty string, which is how two label defects and a dropped DETAIL field shipped.
#
# Two entries, both mechanical faults rather than manual declarations, because HAND-REVIEW is
# the one status whose detail the report deliberately does not carry:
#   - an unknown verb            -> NEEDS-REVIEW, detail `unresolved: …`
#   - theirs_lacks on a substring present at base AND theirs -> NEEDS-REVIEW, `vacuous predicate:`
# The first id carries a parenthetical AFTER the id and BEFORE the em dash, which is the shape
# that used to be clipped mid-word: the split leaves more than seventy characters, so the clip
# fired on text that was already correct. Copied from the reference consumer, where the real
# heading's pre-dash text is 105 characters.
mkdir -p "$CONSUMER/_bmad-output/ai-dlc-update"
cat > "$CONSUMER/_bmad-output/ai-dlc-update/push-candidate-ledger.md" <<'LEDGER'
# Push-candidate ledger (fixture)

## PC-FIXTURE-EMIT-UNKNOWN-VERB (a parenthetical this long pushes the pre-dash text past seventy characters) — the verb is not one of the four

verify: theirs_maybe core/schemas/thing.json "rule"

## PC-FIXTURE-EMIT-VACUOUS — theirs_lacks a substring both refs already carry

verify: theirs_lacks core/schemas/thing.json "rule"

## PC-CLOSED-SHADOW — validate-shadowprobe.sh: divergence
Prose about core/scripts/validate-shadowprobe.sh.
ADOPTED UPSTREAM (v0.130.0, verified 2026-07-22)

## PC-OPEN-KEEP — validate-keepprobe.sh: divergence
Prose about core/scripts/validate-keepprobe.sh — still diverging.
LEDGER

# THE SHADOWED-LOCAL-VALIDATOR STATE LIVES IN THE SEED, so the seed render is the ONE render of it.
# It used to be written into the consumer by run.sh after the first assertions, which forced a second
# render of the same consumer ("the post-shadow region") in every shard that read it. The two ledger
# entries above (one CLOSED with a line-leading `ADOPTED UPSTREAM (...)`, one still open) and these four
# forks are the producer's shape: a fork under scripts/ai-dlc-local and its core twin under scripts/ai-dlc.
mkdir -p "$CONSUMER/scripts/ai-dlc-local" "$CONSUMER/scripts/ai-dlc"
printf '#!/bin/sh\nexit 0\n' > "$CONSUMER/scripts/ai-dlc-local/validate-shadowprobe.sh"
printf '#!/bin/sh\nexit 0\n' > "$CONSUMER/scripts/ai-dlc/validate-shadowprobe.sh"
printf '#!/bin/sh\nexit 0\n' > "$CONSUMER/scripts/ai-dlc-local/validate-keepprobe.sh"
printf '#!/bin/sh\nexit 0\n' > "$CONSUMER/scripts/ai-dlc/validate-keepprobe.sh"

# The driver's rendered region — ground truth.
#
# ITS STDERR IS KEPT, NOT DISCARDED. Print mode always exits 0, so the exit says nothing, and the
# stderr is the only record of WHY a render came out wrong. run.sh prints it as DIAG lines when a
# render arm fails -- every pool red this fixture had in batch 151 was a render arm, and each of
# them was red with nothing on the page but the verdict.
REGION="$WORK/region.md"
SEED_ERR="$WORK/seed-render.stderr"
if [ "$RER_INPROC" = 1 ]; then
  ( if [ "${RER_SEED_MARK:-}" = 1 ] && [ -n "${FXCOUNT_LOG:-}" ]; then
      printf '#inproc\t%s\t\t%s\t%s\n' "i$$.seed" "${FXCOUNT_PARENT:-}" "$EMIT" 2>/dev/null >> "$FXCOUNT_LOG" || :
      export FXCOUNT_PARENT="i$$.seed"
    fi
    fx_inproc "$EMIT"; . "$EMIT" || exit 126; er_main "$DIST" "$BASE" "$CONSUMER" "$THEIRS" ) > "$REGION" 2>"$SEED_ERR"
else
  bash "$EMIT" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" > "$REGION" 2>"$SEED_ERR"
fi

# A SEED WHOSE CLASSIFIER REFUSED IS NOT A SEED. Every assertion in run.sh reads this region as
# ground truth, and with preclassify refused its buckets, worklist, orientation, deletions and
# relocation sections are all the refusal line -- so the arms that read them would report on
# emit-report.sh for a world that was never classified. Refused as FIXTURE ERROR, never a verdict.
#
# KEYED ON `DETECTOR-REFUSED  preclassify.sh`, NEVER ON THE BARE `DETECTOR-REFUSED`: this world
# carries a `retired-layer-token.sh` refusal on every clean run, so the bare token fires always.
if grep -qF 'DETECTOR-REFUSED  preclassify.sh' "$REGION"; then
  echo "FIXTURE ERROR: the seed render's preclassify.sh refused, so the region every arm reads is not a classified world:" >&2
  grep -F 'DETECTOR-REFUSED  preclassify.sh' "$REGION" | head -2 | sed 's/^/  region: /' >&2
  head -20 "$SEED_ERR" | sed 's/^/  seed render stderr: /' >&2
  exit 2
fi

# GOOD: header + the region verbatim.
{ echo "# Reconcile report (fixture)"; echo; cat "$REGION"; } > "$WORK/report-good.md"
# MISSING: no region at all (the narrated-report bug).
{ echo "# Reconcile report (fixture)"; echo; echo "## Blocking-layer"; echo "None."; } > "$WORK/report-missing.md"
# STALE: the region, but with the HARD blocker line hand-deleted (LLM edited a rendered region).
{ echo "# Reconcile report (fixture)"; echo; grep -v 'HARD-UNREGISTERED-CORE-DRIFT' "$REGION"; } > "$WORK/report-stale.md"

cat > "$WORK/env.sh" <<ENV
EMIT="$EMIT"
DIST="$DIST"
BASE="$BASE"
THEIRS="$THEIRS"
CONSUMER="$CONSUMER"
MOVEREF="$MOVEREF"
MOVED_PROBE_PATH="core/scripts/moved-ref-probe.sh"
REGION="$REGION"
SEED_ERR="$SEED_ERR"
REPORT_GOOD="$WORK/report-good.md"
REPORT_MISSING="$WORK/report-missing.md"
REPORT_STALE="$WORK/report-stale.md"
ENV

printf '%s\n' "$WORK"
