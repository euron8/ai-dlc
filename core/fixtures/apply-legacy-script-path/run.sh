#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# apply-legacy-script-path — a core validator left at the pre-0.126.0 location is
# reported, and a LOCALLY EDITED one is reported on its own.
#
# Usage: run.sh
# Exit:  0 = every assertion holds, 1 = the check regressed, 2 = fixture broken.
#
# THE DEFECT THIS EXISTS TO CATCH.
#
# v0.126.0 moved core validators from scripts/ to scripts/ai-dlc/, and in doing so
# made the OLD path invisible to every detector at once:
#
#   - map_consumer() now sends core/scripts/X to scripts/ai-dlc/X. On a consumer
#     that has not migrated, that path does not exist yet, so the file classifies as
#     a clean ADD and the copy at scripts/X is compared against nothing.
#   - unregistered-drift.sh deliberately excludes scripts/ on the premise that "an
#     edit breaks LOUDLY, not silently". That premise was already thin: the
#     reference consumer had a validator 160 lines diverged from upstream, carrying
#     a whole derivation nothing upstream knew about, and nothing said a word about
#     it until it was diffed by hand.
#
#     It was ONE validator, not two. The original note here said two, and the
#     second was a miscount worth recording because of HOW it happened: the
#     consumer was diffed against its STAMPED BASE, which answers "does this tree
#     differ from what it was given" -- not "does it differ from what upstream has
#     NOW". Against HEAD that file was byte-identical; upstream had made the same
#     fix independently three releases later. Diffing against the base finds every
#     local change AND every upstream change the consumer has not yet pulled, and
#     reports them the same way.
#
# BEFORE the move, an edited scripts/X surfaced as a BOTH-CHANGED conflict. The move
# removed that without replacing it, which would turn a real local change into an
# orphan -- not clobbered, just never mentioned again. This is the replacement, and
# assertion 2 is the one that matters: it is the exact case the reference consumer
# is in right now.
#
# The driver REPORTS and never deletes. A difference is the very thing the new
# boundary exists to prevent, and it belongs upstream as a push candidate.

set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"

if [ -n "$ROOT" ] && [ -f "$ROOT/core/skills/ai-dlc-update/reconcile/apply.sh" ]; then
  APPLY="$ROOT/core/skills/ai-dlc-update/reconcile/apply.sh"
elif [ -n "$ROOT" ] && [ -f "$ROOT/.claude/skills/ai-dlc-update/reconcile/apply.sh" ]; then
  APPLY="$ROOT/.claude/skills/ai-dlc-update/reconcile/apply.sh"
else
  echo "FIXTURE ERROR: apply.sh not found in either layout" >&2
  exit 2
fi

WORK="$(mktemp -d "${TMPDIR:-/tmp}/apply-legacy.XXXXXX")" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT

# apply.sh derives the relocation set and each file's destination from the
# core_manifest block in setup-sites.md, resolved relative to its OWN directory. So
# the whole reconcile engine is copied here and given a manifest naming this
# fixture's synthetic validators. Running the shipped apply.sh in place would read
# the real manifest, which of course does not list them -- nothing would relocate and
# every assertion below would pass or fail for the wrong reason.
#
# The copy keeps apply.sh's repo-relative path, so the invocation judge counts the cell's program start on apply.sh's row.
RECON="$WORK/eng/core/skills/ai-dlc-update/reconcile"
mkdir -p "$RECON" || exit 2
cp "$(dirname "$APPLY")"/* "$RECON/" 2>/dev/null || { echo "FIXTURE ERROR: could not copy reconcile/" >&2; exit 2; }
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
# PRE-WRAP CONSUMER GATE (BL-878). A core fixture ships ahead of its subject: an apply.sh with neither the `apl_main() {` line
# nor the column-0 source guard predates the wrap, and loading it would run its whole body. Neither half is a named SKIP
# (exit 0 on a consumer, FIXTURE BROKEN in the distribution); exactly one half FAILS; an unreadable subject is FIXTURE BROKEN.
grep -q '^apl_main() {' "$APPLY"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$APPLY"; _wg=$?
case "$_wd$_wg" in
  00) : ;;
  11) echo "SKIP: apply-legacy-script-path: $APPLY predates the in-process wrap. Nothing was asserted."; fx_skip_exit "$HERE" ;;
  01|10) bad "$APPLY carries one half of the in-process wrap (grep exits: apl_main line $_wd, column-0 source guard $_wg) -- a respelled subject this fixture cannot drive"
     report_end apply-legacy-script-path ;;
  *) echo "FIXTURE BROKEN: cannot read $APPLY (grep exits $_wd, $_wg)" >&2; exit 2 ;;
esac
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/"
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/apply.sh"
# The load sources apply.sh in THIS shell: a top-level `exit 0` in it would end the fixture green with nothing asserted.
trap 'rm -rf "$WORK"; echo "FIXTURE BROKEN: loading $APPLY ended the run" >&2; exit 2' EXIT
inproc_load "$APPLY" || { echo "FIXTURE BROKEN: inproc_load of $APPLY failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT
# apl <apply.sh> [args...] -> what `bash <apply.sh> [args...]` prints and exits with, asked IN PROCESS (lib/inproc.sh). The
# loaded apply.sh runs as loaded; any other path (a copy) is sourced in the call's own subshell, so THAT copy's code runs
# beside its own siblings, and is counted as a pass of the loaded file.
apl() { local _f="$1"; shift; inproc_run "$_f" apl_main "$@"; }
# --- THE cli CELLS (cells.decl): eq_cell runs apply.sh as a program and then in process over ONE world at ONE path (apply.sh
# prints absolute paths): the world is snapshotted, the program runs, its result is set aside, the snapshot goes back to the
# same path and the in-process run follows. The world is left as the in-process run left it, and the arms read that run.
EQ="$WORK/eq"
eq_cell() { # eq_cell <id> <world dir> <apply.sh> [args...] -> $EQ/<id>.{cli,in}.{out,err,rc}
  local id="$1" w="$2" f="$3"; shift 3
  mkdir -p "$EQ" && cp -Rp "$w" "$EQ/$id.snap" || return 2
  FXCELL="$id" bash "$f" "$@" > "$EQ/$id.cli.out" 2> "$EQ/$id.cli.err"; echo "$?" > "$EQ/$id.cli.rc"
  mv "$w" "$EQ/$id.after-cli" && mv "$EQ/$id.snap" "$w" || return 2
  apl "$f" "$@" > "$EQ/$id.in.out" 2> "$EQ/$id.in.err"; echo "$?" > "$EQ/$id.in.rc"
}
eq_arm() { # eq_arm <id> <want exit> <the stream that must not be empty: out|err>
  local s d=""
  for s in out err rc; do cmp -s "$EQ/$1.cli.$s" "$EQ/$1.in.$s" || d="$d $s"; done
  if [ -z "$d" ] && [ "$(cat "$EQ/$1.in.rc")" = "$2" ] && [ -s "$EQ/$1.in.$3" ]; then
    ok "$1: apply.sh as a program and in process agree byte for byte on stdout, stderr and exit ($2)"
  else
    bad "$1: apply.sh as a program and in process differ in:${d:- nothing} (exit: program $(cat "$EQ/$1.cli.rc" 2>/dev/null), in process $(cat "$EQ/$1.in.rc" 2>/dev/null), want $2 with a non-empty $3)"
  fi
}
APPLY="$RECON/apply.sh"
cat > "$RECON/setup-sites.md" <<'SITES'
# Setup sites (fixture stand-in)

```yaml
core_manifest:
  - core/scripts/ai-dlc/validate-untouched.sh
  - core/scripts/ai-dlc/validate-edited.sh
```
SITES

DIST="$WORK/dist"; CONSUMER="$WORK/consumer"
mkdir -p "$DIST/core/scripts" "$CONSUMER/.claude" "$CONSUMER/scripts" || exit 2
git -C "$DIST" init -q 2>/dev/null || { echo "FIXTURE ERROR: git init failed" >&2; exit 2; }
gitc() { git -C "$DIST" -c user.email=f@f -c user.name=fixture "$@"; }

printf '1.0.0\n' > "$DIST/VERSION"
printf '#!/usr/bin/env bash\necho untouched\n' > "$DIST/core/scripts/validate-untouched.sh"
printf '#!/usr/bin/env bash\necho edited\n'    > "$DIST/core/scripts/validate-edited.sh"
# 100755 in git, or the exec-bit assertions below are vacuous: sync_mode_from_theirs
# derives the bit from ls-tree, so a 644 blob correctly yields a non-executable copy
# and there is nothing for the audit to catch.
chmod +x "$DIST/core/scripts/validate-untouched.sh" "$DIST/core/scripts/validate-edited.sh"
gitc add -A && gitc commit -q -m base
BASE="$(git -C "$DIST" rev-parse HEAD)"

printf '2.0.0\n' > "$DIST/VERSION"
gitc add -A && gitc commit -q -m theirs
THEIRS="$(git -C "$DIST" rev-parse HEAD)"

# The consumer as it stands BEFORE migrating: both validators loose in scripts/, one
# of them locally edited. Nothing in scripts/ai-dlc/ yet -- apply.sh creates it.
cp "$DIST/core/scripts/validate-untouched.sh" "$CONSUMER/scripts/"
cp "$DIST/core/scripts/validate-edited.sh"    "$CONSUMER/scripts/"
printf '# LOCAL EDIT the consumer made while the old layout permitted it\n' \
  >> "$CONSUMER/scripts/validate-edited.sh"
# A consumer-owned script that must never be mentioned.
printf '#!/usr/bin/env bash\necho mine\n' > "$CONSUMER/scripts/audit-dormant-gates.sh"
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONSUMER/.claude/.ai-dlc-version"

echo "apply-legacy-script-path:"

eq_cell cli-pass "$CONSUMER" "$APPLY" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" \
  || { echo "FIXTURE BROKEN apply-legacy-script-path: the consumer could not be snapshotted or put back" >&2; exit 2; }
OUT="$(cat "$EQ/cli-pass.in.out" "$EQ/cli-pass.in.err")"
eq_arm cli-pass 0 out

# --- 0. The move actually happened, or every assertion below is vacuous --------
if [ -f "$CONSUMER/scripts/ai-dlc/validate-untouched.sh" ]; then
  ok "setup: apply.sh placed the validators at scripts/ai-dlc/ (mkdir -p works on the update path)"
else
  bad "setup: apply.sh did not create scripts/ai-dlc/ -- the whole subtree silently failed to land"
  printf '%s\n' "$OUT" | sed 's/^/        /'
  echo; echo "FIXTURE BROKEN apply-legacy-script-path."
  exit 2
fi

# --- 1. The identical leftovers are reported, as ONE row -----------------------
# One closed question per row is the report contract; N identical files is one call.
if grep -q 'relocate-move' <<<"$OUT"; then
  ok "an identical leftover at the old path is moved and reported"
else
  bad "the identical leftover was NOT moved/reported -- the consumer keeps a silent duplicate"
fi

# --- 2. AN EDITED COPY IS OVERWRITTEN, NOT ADJUDICATED -------------------------
# Core is upstream-owned and overwrite-on-pull, and a validator is machinery with no
# consumer layer -- no overrides/ shadow, no extensions/ entry, exactly like a hook.
# So an edit at the old path is a boundary violation the new layout prevents, not a
# call the operator owes an answer to. It is reported as done, in the same row as
# every other moved copy, and never as a DECISION.
if grep -q 'DECISION.*legacy-script' <<<"$OUT"; then
  bad "an edited leftover was raised as a DECISION -- it is overwrite-on-pull, not a call to make"
  printf '%s\n' "$OUT" | grep -i legacy | sed 's/^/        /'
else
  ok "no DECISION row is raised for a locally edited leftover"
fi
if grep -q 'validate-edited\.sh' <<<"$(printf '%s' "$OUT" | grep 'relocate-move')"; then
  ok "  the edited copy is reported as moved, alongside the rest"
else
  bad "  the edited copy was moved without appearing in the move record"
fi

# --- 3. THE OLD PATH IS EMPTIED -------------------------------------------------
# A leftover shadows nothing and nothing refreshes it, so it silently diverges from
# the file it is a copy of. Both copies move: the identical one and the edited one.
if [ ! -f "$CONSUMER/scripts/validate-untouched.sh" ] \
   && [ ! -f "$CONSUMER/scripts/validate-edited.sh" ]; then
  ok "both old copies are moved away, including the edited one"
else
  bad "a core validator is still at the pre-0.126.0 path after apply"
fi
# The new copy must be UPSTREAM's, not the consumer's stale edit promoted over it.
if grep -q 'LOCAL EDIT' "$CONSUMER/scripts/ai-dlc/validate-edited.sh" 2>/dev/null; then
  bad "  the edited copy was moved ON TOP of upstream's -- the new location is not THEIRS"
else
  ok "  and the new location holds upstream's content, not the edit"
fi

# --- 4. The consumer's OWN script is never mentioned ---------------------------
# The boundary must be silent on everything that is not ours, or it gets ignored.
if grep -q 'audit-dormant-gates' <<<"$OUT"; then
  bad "a consumer-owned script was reported -- the boundary is indicting their tooling"
else
  ok "the consumer's own script is not mentioned"
fi

# --- 5. THE EXEC BIT IS AUDITED, NOT ASSUMED -----------------------------------
# v0.70.1: `git show > file` is a shell redirect and takes the mode from the umask,
# so a validator lands non-executable and INERT while every content diff reports
# green. sync_mode_from_theirs() chmods with `|| true`, so a failed chmod is silent
# -- the RESULT has to be asserted, not the attempt.
# Guard the guard: if THEIRS ever stops shipping these 755 the assertions go vacuous.
if [ "$(git -C "$DIST" ls-tree "$THEIRS" -- core/scripts/validate-untouched.sh | awk '{print $1}')" != "100755" ]; then
  bad "setup: the fixture's own dist blob is not 100755 -- the exec-bit assertions would be vacuous"
elif [ -x "$CONSUMER/scripts/ai-dlc/validate-untouched.sh" ]; then
  ok "a relocated validator lands executable"
else
  bad "the relocated validator is not executable -- installed and inert (v0.70.1)"
fi
# Now break it the way a umask would, and require the audit to catch it AND to
# withhold the re-stamp: a stamp asserting THEIRS over a tree whose validators
# cannot run is the claim v0.70.1 showed is worse than no stamp.
chmod -x "$CONSUMER/scripts/ai-dlc/validate-untouched.sh"
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONSUMER/.claude/.ai-dlc-version"
OUT2="$(apl "$APPLY" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" 2>&1)"
if grep -q 'not-executable.*validate-untouched\.sh' <<<"$OUT2"; then
  ok "  a non-executable shipped-755 file is reported by name"
else
  bad "  a non-executable validator was NOT reported -- inert and green, the v0.70.1 signature"
  printf '%s\n' "$OUT2" | sed 's/^/        /'
fi
if grep -q 'restamp-withheld' <<<"$OUT2"; then
  ok "  and the re-stamp is withheld"
else
  bad "  the re-stamp was written over a tree with an inert validator"
fi

# --- 6. THE RELOCATION SET IS THE MANIFEST'S, NOT THE DIRECTORY'S --------------
# Under a LITERAL manifest the declared set and the directory can disagree, and the
# only way to show which one drives the relocation is to make them: ship a third
# validator in core/scripts, present at BASE and UNCHANGED through THEIRS, and leave
# it out of the manifest.
#
# The SHIPPED manifest declares the directory instead (`core/scripts/ai-dlc/*`), and
# then the two cannot disagree by construction -- so case 11 re-runs this same tree
# against the glob form and requires the OPPOSITE outcome on this same file. The pair
# is what pins which source is being read; neither half means much alone.
#
# Unchanged is the load-bearing part. This asserts the LEVEL-TRIGGERED top-up loop
# only, which is the code the manifest governs. A file that CHANGED in the range is
# placed by the changed-files pass through map_consumer() -- the general mechanism
# for every core subtree, which stays a prefix mapper because I8 synthesises
# `core/scripts/PROBE` to test it and no manifest can answer for a path that does
# not exist. The first draft of this assertion used a NEW file and failed for that
# reason: it was measuring map_consumer(), not the manifest.
gitc checkout -q "$BASE" -- . 2>/dev/null || true
printf '#!/usr/bin/env bash\necho undeclared\n' > "$DIST/core/scripts/validate-undeclared.sh"
chmod +x "$DIST/core/scripts/validate-undeclared.sh"
gitc add -A && gitc commit -q --amend --no-edit -q 2>/dev/null || gitc commit -q -m rebase
BASE2="$(git -C "$DIST" rev-parse HEAD)"
printf '2.0.0\n' > "$DIST/VERSION"
gitc add -A && gitc commit -q -m theirs2
THEIRS2="$(git -C "$DIST" rev-parse HEAD)"
# Confirm the separation this assertion depends on, or it goes quietly vacuous.
if [ -n "$(git -C "$DIST" diff --name-only "$BASE2" "$THEIRS2" -- core/scripts)" ]; then
  bad "setup: core/scripts changed in the range -- the changed-files pass would place it and this proves nothing"
else
  rm -rf "$CONSUMER/scripts/ai-dlc"
  apl "$APPLY" "$DIST" "$BASE2" "$CONSUMER" "$THEIRS2" >/dev/null 2>&1
  if [ -f "$CONSUMER/scripts/ai-dlc/validate-untouched.sh" ] \
     && [ ! -f "$CONSUMER/scripts/ai-dlc/validate-undeclared.sh" ]; then
    ok "the relocation loop places only manifest-declared validators"
  else
    bad "an undeclared validator was relocated -- the DIRECTORY is driving the loop, not the manifest"
  fi
fi

# --- 7. AN UNREADABLE MANIFEST IS NOT "NOTHING TO DO" --------------------------
# The failure this guards is the one that would hurt most: a manifest the driver
# cannot parse yields an empty set, relocates nothing, and the run still re-stamps —
# a stamp claiming a version whose validators are not where every core reference
# points. Zero must be loud.
printf '# no core_manifest block here\n' > "$RECON/setup-sites.md"
rm -rf "$CONSUMER/scripts/ai-dlc"
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONSUMER/.claude/.ai-dlc-version"
OUT4="$(apl "$APPLY" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" 2>&1)"
if grep -q 'manifest-unreadable' <<<"$OUT4"; then
  ok "an unreadable manifest is reported, not treated as an empty relocation set"
else
  bad "an unreadable manifest relocated nothing SILENTLY -- the check-that-cannot-fire, one layer down"
fi
if grep -q 'restamp-withheld' <<<"$OUT4"; then
  ok "  and the re-stamp is withheld"
else
  bad "  the re-stamp was written over a tree nothing was relocated into"
fi

# --- 8. THE WHOLE DECLARED SET IS VERIFIED, NOT JUST WHAT MOVED ----------------
# The migration's worst outcome is a half-landing: the old path is emptied, so a
# validator missing from the new path is missing full stop and every reference to it
# resolves to nothing. Delete one AFTER apply has placed it, re-run with nothing left
# at the old path to trigger a move, and require the verification pass to catch it on
# presence alone.
cat > "$RECON/setup-sites.md" <<'SITES'
```yaml
core_manifest:
  - core/scripts/ai-dlc/validate-untouched.sh
  - core/scripts/ai-dlc/validate-edited.sh
```
SITES
rm -rf "$CONSUMER/scripts/ai-dlc"
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONSUMER/.claude/.ai-dlc-version"
apl "$APPLY" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" >/dev/null 2>&1
rm -f "$CONSUMER/scripts/ai-dlc/validate-untouched.sh"   # a half-landed migration
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONSUMER/.claude/.ai-dlc-version"
OUT5="$(apl "$APPLY" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" 2>&1)"
if grep -q 'declared-missing.*validate-untouched\.sh' <<<"$OUT5"; then
  ok "a declared validator missing from the new location is caught by name"
else
  # It may legitimately have been re-placed by the relocation loop; that is also a
  # correct outcome, but then it must be PRESENT. Absent AND unreported is the bug.
  if [ -f "$CONSUMER/scripts/ai-dlc/validate-untouched.sh" ]; then
    ok "a declared validator missing from the new location is re-placed"
  else
    bad "a declared validator is absent from the new location and nothing said so"
    printf '%s\n' "$OUT5" | sed 's/^/        /'
  fi
fi

# --- 8b. THE FINISH READS THE DECLARED SET TOO, IN THE RANGE OR OUTSIDE IT --------------------
# `--finish` skips the phases case 8 drives, and its tree check reads the pulled range alone, so a declared file absent
# and unchanged in the range was stamped over. The declared set has three parts: a literal script entry, a glob entry,
# and the shipping fixtures. The world holds one file of each, all present at its base and unchanged at its theirs, plus
# a `.dist-only` fixture, which does not ship. It is a copy of the dist repo, so no other case sees those files. Two
# passes over one consumer: (1) the three files are absent; (2) they are back, and validate-edited.sh -- which theirs
# ships and this manifest does not name -- is absent, so a check that read the directory withholds there. The consumer
# lacks the `.dist-only` fixture in both.
F_RUN=1
if ! grep -q '^finish_declared_present() {' "$APPLY"; then
  if [ -f "$ROOT/core/skills/ai-dlc-update/reconcile/apply.sh" ]; then
    printf '  --    (this apply.sh has no declared-set check under --finish; in the distribution case 8b runs anyway and must go red)\n'
  else
    F_RUN=0
    printf '  SKIP  %s\n' "case 8b -- the installed apply.sh predates the declared-set check under --finish; it lands with the pull that carries this fixture"
  fi
fi
if [ "$F_RUN" = 1 ]; then
  cat > "$RECON/setup-sites.md" <<'SITES'
```yaml
core_manifest:
  - core/scripts/ai-dlc/validate-untouched.sh
  - core/team-roles/*.md
```

```yaml
sites:
  - id: x-ownership-paths
    file: core/team-roles/x.md
    shape: heading-block
    heading: '## Ownership'
    next_heading: '## Responsibilities'
```
SITES
  FD="$WORK/f-dist"; FC="$WORK/f-consumer"; FS="$FC/.claude/.ai-dlc-version"
  f_git() { git -C "$FD" -c user.email=f@f -c user.name=fixture "$@"; }
  f_seed() {
    cp -Rp "$DIST" "$FD" && f_git checkout -q --detach "$BASE" || return 1
    mkdir -p "$FD/core/team-roles" "$FD/core/fixtures/fx" "$FD/core/fixtures/fx-dist" || return 1
    printf '# role x\n\n## Ownership\n\n- {x_paths}\n\n## Responsibilities\n' > "$FD/core/team-roles/x.md" || return 1
    printf '#!/usr/bin/env bash\necho fx\n' > "$FD/core/fixtures/fx/run.sh" || return 1
    printf '#!/usr/bin/env bash\necho fx-dist\n' > "$FD/core/fixtures/fx-dist/run.sh" || return 1
    printf 'its subject is not on a consumer\n' > "$FD/core/fixtures/fx-dist/.dist-only" || return 1
    chmod +x "$FD/core/fixtures/fx/run.sh" "$FD/core/fixtures/fx-dist/run.sh" || return 1
    f_git add -A && f_git commit -q -m f-base && F_BASE="$(f_git rev-parse HEAD)" || return 1
    printf '2.0.0\n' > "$FD/VERSION" || return 1
    f_git add -A && f_git commit -q -m f-theirs && F_THEIRS="$(f_git rev-parse HEAD)" || return 1
    mkdir -p "$FC/.claude/team-roles" "$FC/scripts/ai-dlc" "$FC/tests/fixtures/fx"
  }
  # The three declared files, at the destinations map_consumer() gives them.
  f_put3() {
    cp -p "$FD/core/scripts/validate-untouched.sh" "$FC/scripts/ai-dlc/validate-untouched.sh" \
      && cp -p "$FD/core/team-roles/x.md" "$FC/.claude/team-roles/x.md" \
      && cp -p "$FD/core/fixtures/fx/run.sh" "$FC/tests/fixtures/fx/run.sh"
  }
  f_seed && f_put3 && cp -p "$FD/core/scripts/validate-edited.sh" "$FC/scripts/ai-dlc/validate-edited.sh" \
    && rm "$FC/scripts/ai-dlc/validate-untouched.sh" "$FC/.claude/team-roles/x.md" "$FC/tests/fixtures/fx/run.sh" \
    || { echo "FIXTURE BROKEN: case 8b seed" >&2; exit 2; }
  printf 'version: 1.0.0\ncommit: %s\n' "$F_BASE" > "$FS"
  printf 'base: %s\ntheirs: %s\n' "$F_BASE" "$F_THEIRS" > "$FC/.claude/.ai-dlc-applying"
  f_rows() { awk -F'\t' '$1 == "WORKLIST" && $2 ~ /^finish-/ {print $2 " " $3}' <<<"$1"; }
  FB="$(cat "$FS")"
  FO1="$(apl "$APPLY" --finish "$FD" "$F_BASE" "$FC" "$F_THEIRS" 2>&1)"
  FR1="$(f_rows "$FO1")"
  f_named() { # f_named <consumer path> <which part of the declared set it stands for>
    if grep -qxF "finish-declared-missing $1" <<<"$FR1"; then
      ok "case 8b: --finish names the absent $1, $2, which the range did not change"
    else
      bad "case 8b: --finish over a tree lacking $1 ($2) printed no finish-declared-missing row naming it (rows: '$FR1')"
    fi
  }
  f_named scripts/ai-dlc/validate-untouched.sh "a literal script entry"
  f_named .claude/team-roles/x.md "a file under a glob entry"
  f_named tests/fixtures/fx/run.sh "a shipping fixture's file"
  if [ "$(grep -c '^finish-declared-missing ' <<<"$FR1")" = 3 ] && [ "$(grep -c . <<<"$FR1")" = 3 ] \
     && ! grep -q 'fx-dist' <<<"$FR1"; then
    ok "case 8b:   and those three rows are all: the .dist-only fixture the consumer lacks draws none"
  else
    bad "case 8b:   want exactly three finish-declared-missing rows and none for the .dist-only fixture, got '$FR1'"
  fi
  # The role file is setup-sited in this manifest and the script is not: only its row may ask for the tokens.
  f_row() { awk -F'\t' -v p="$1" '$1 == "WORKLIST" && $2 == "finish-declared-missing" && $3 == p' <<<"$FO1"; }
  if grep -qF 'fill each setup `{token}`' <<<"$(f_row .claude/team-roles/x.md)" \
     && grep -qF 'post-write-gates.sh --leftover-tokens .`' <<<"$(f_row .claude/team-roles/x.md)" \
     && grep -qF 'restore it: `mkdir -p' <<<"$(f_row scripts/ai-dlc/validate-untouched.sh)" \
     && ! grep -qF '{token}' <<<"$(f_row scripts/ai-dlc/validate-untouched.sh)"; then
    ok "case 8b:   the setup-sited file's row says to fill each token and names the leftover-token check; the script's row gives the bare command"
  else
    bad "case 8b:   setup-sited row: '$(f_row .claude/team-roles/x.md)' script row: '$(f_row scripts/ai-dlc/validate-untouched.sh)'"
  fi
  # The stamp's bytes are their own cell: a count lost to a subshell prints the row and stamps all the same.
  if grep -q '^DECISION	restamp-withheld' <<<"$FO1" && [ "$(cat "$FS")" = "$FB" ] && [ -f "$FC/.claude/.ai-dlc-applying" ]; then
    ok "case 8b:   and the stamp is withheld: its bytes are unchanged and the in-flight marker stands"
  else
    bad "case 8b:   the stamp advanced, or the marker went, over a tree lacking a declared file (stamp: $(tr '\n' ' ' < "$FS"))"
  fi
  f_put3 || { echo "FIXTURE BROKEN: case 8b restore" >&2; exit 2; }
  rm -f "$FC/scripts/ai-dlc/validate-edited.sh"
  FO2="$(apl "$APPLY" --finish "$FD" "$F_BASE" "$FC" "$F_THEIRS" 2>&1)"
  if grep -q '^version: 2\.0\.0$' "$FS" && [ -z "$(f_rows "$FO2")" ] && [ ! -e "$FC/.claude/.ai-dlc-applying" ]; then
    ok "case 8b: with the three files back --finish stamps, and an absent file the manifest does not declare holds nothing"
  else
    bad "case 8b: --finish did not stamp a tree whose declared files are present (rows: '$(f_rows "$FO2")', stamp: $(tr '\n' ' ' < "$FS"))"
  fi
  # Case 9 reads the manifest case 8 wrote.
  cat > "$RECON/setup-sites.md" <<'SITES'
```yaml
core_manifest:
  - core/scripts/ai-dlc/validate-untouched.sh
  - core/scripts/ai-dlc/validate-edited.sh
```
SITES
fi

# --- 9. IDEMPOTENT: THE STEADY STATE IS SILENT AND UNCHANGED -------------------
# This runs on EVERY /ai-dlc-update, not once at a migration. So the second run over
# an already-migrated tree must do nothing and say nothing about relocation: no
# placement (the files are there), no move (the old path is empty), and no rows. A
# process that keeps announcing a migration it already finished trains the operator
# to skim the report, which is how the rows that DO matter get missed.
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONSUMER/.claude/.ai-dlc-version"
apl "$APPLY" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" >/dev/null 2>&1   # settle
before="$(find "$CONSUMER/scripts" -type f 2>/dev/null | sort | while IFS= read -r f; do printf '%s %s\n' "$(cksum < "$f")" "${f#"$CONSUMER"/}"; done)"
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONSUMER/.claude/.ai-dlc-version"
OUT6="$(apl "$APPLY" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" 2>&1)"
after="$(find "$CONSUMER/scripts" -type f 2>/dev/null | sort | while IFS= read -r f; do printf '%s %s\n' "$(cksum < "$f")" "${f#"$CONSUMER"/}"; done)"
# A missing cksum leaves BOTH snapshots as bare " path" lines, which compare equal: demand a
# non-empty snapshot in which every line opens with two numbers.
for _snap in "$before" "$after"; do
  if [ -z "$_snap" ] || [ -n "$(printf '%s\n' "$_snap" | grep -vE '^[0-9]+ [0-9]+ ')" ]; then
    echo "FIXTURE BROKEN apply-legacy-script-path: the cksum snapshot is empty or carries a line without a checksum (cksum absent?)." >&2
    exit 2
  fi
done
if [ "$before" = "$after" ]; then
  ok "a second run over a migrated tree changes nothing on disk"
else
  bad "the second run altered the tree -- not idempotent"
  diff <(printf '%s\n' "$before") <(printf '%s\n' "$after") | sed 's/^/        /'
fi
if grep -qE 'relocate|legacy-script|declared-' <<<"$OUT6"; then
  bad "  the steady state still emits relocation rows -- the operator learns to skim them"
  printf '%s\n' "$OUT6" | grep -E 'relocate|legacy-script|declared-' | sed 's/^/        /'
else
  ok "  and says nothing about relocation"
fi

# --- 11. THE SHIPPED GLOB FORM IS ITERATED AS ITS MEMBERS -----------------------
# v0.160.0 replaced the manifest's 27 filenames with `core/scripts/ai-dlc/*`. Every
# case above writes a hand-ENUMERATED stand-in manifest, so all of them stay green
# against a shipped manifest the mechanism can no longer iterate. That is the exact
# vacuous shape this repo has shipped before, and it would have hidden a bad failure:
# manifest_dests() reading the glob entry literally yields one non-path (`*`), every
# cat-file probe misses, the loop runs zero times -- and case 7's manifest_n guard
# does NOT fire, because one entry is not zero. The pull would relocate nothing and
# re-stamp anyway.
#
# So this case writes the SHIPPED form and asserts POSITIVELY: the files are placed
# and the old paths are gone. Asserting only "no failure row" passes on a loop that
# ran zero times.
#
# It also completes case 6's pair. Same tree, same undeclared third validator, same
# unchanged-in-range range -- and under the glob it MUST be relocated, because the
# manifest now claims the directory it sits in. Case 6 requires it left alone under a
# literal list; this requires it carried under the glob. Only the manifest shape
# differs, so together they pin which source the loop reads.
cat > "$RECON/setup-sites.md" <<'SITES'
```yaml
core_manifest:
  - core/scripts/ai-dlc/*
```
SITES
rm -rf "$CONSUMER/scripts/ai-dlc"
for f in validate-untouched.sh validate-edited.sh validate-undeclared.sh; do
  cp "$DIST/core/scripts/$f" "$CONSUMER/scripts/$f"
done
printf 'version: 1.0.0\ncommit: %s\n' "$BASE2" > "$CONSUMER/.claude/.ai-dlc-version"
OUT7="$(apl "$APPLY" "$DIST" "$BASE2" "$CONSUMER" "$THEIRS2" 2>&1)"

placed=0; missing=""
for f in validate-untouched.sh validate-edited.sh validate-undeclared.sh; do
  if [ -f "$CONSUMER/scripts/ai-dlc/$f" ]; then placed=$((placed+1)); else missing="$missing $f"; fi
done
if [ "$placed" -eq 3 ]; then
  ok "the glob entry is expanded to its members: all 3 placed at scripts/ai-dlc/"
else
  bad "the glob entry placed only $placed of 3 --$missing left behind; manifest_dests read it literally"
  printf '%s\n' "$OUT7" | sed 's/^/        /'
fi
left=""
for f in validate-untouched.sh validate-edited.sh validate-undeclared.sh; do
  [ -f "$CONSUMER/scripts/$f" ] && left="$left $f"
done
[ -z "$left" ] && ok "  and every old path is emptied" \
              || bad "  copies remain at the old path:$left -- the move ran zero times"
if [ -f "$CONSUMER/scripts/ai-dlc/validate-undeclared.sh" ]; then
  ok "  the validator case 6 requires LEFT ALONE under a literal list is CARRIED under the glob"
else
  bad "  validate-undeclared.sh was not carried -- the glob is not claiming the whole directory"
fi
if grep -q 'manifest-unreadable' <<<"$OUT7"; then
  bad "  the shipped glob form was reported unreadable -- manifest_dests cannot parse what ships"
else
  ok "  and no manifest-unreadable row is raised for the form that actually ships"
fi

# --- 12. BL-099: THE EXEC-BIT AUDIT READS BOTH DIRECTIONS ---------------------------------------
# The audit kept 100755 alone, so a path upstream ships 100644 whose consumer copy IS executable
# was never reported -- a bit left by an earlier pull stays forever. Three seeds, ONE world, each
# a different file so every cell is read off the same run:
#   (i)   m-exec.sh   100644, consumer +x       -> named under `extra-executable`, stamp withheld
#   (ii)  m-plain.sh  100644, consumer not +x   -> named in NO DECISION row (the near-miss a fix
#                                                  testing only "not executable" would name)
#   (iii) validate-x.sh 100755, consumer -x     -> still named under `not-executable`
# And (r): every exec-bit row's remedy is the union gate's own procedure, interpolated with this
# run's arguments -- never a bare "re-run", which that gate refuses once this run has written.
# OWN DIST, so cases 1-11 keep theirs.
X_ISDIST=0; [ -f "$ROOT/core/skills/ai-dlc-update/reconcile/apply.sh" ] && X_ISDIST=1
X_RUN=1
if ! grep -qF 'say DECISION extra-executable' "$APPLY"; then
  if [ "$X_ISDIST" = 1 ]; then
    printf '  --    (BL-099: this apply.sh carries no extra-executable row; in the distribution case 12 runs anyway and must go red)\n'
  else
    X_RUN=0
    printf '  SKIP  %s\n' "case 12 (BL-099) -- the installed apply.sh predates the mirror exec-bit arm; it lands with the pull that carries this fixture"
  fi
fi
if [ "$X_RUN" = 1 ]; then
  XD="$WORK/x-dist"
  mkdir -p "$XD/core/scripts" "$XD/core/session-driver" || exit 2
  xg() { git -C "$XD" -c user.email=f@f -c user.name=fixture "$@"; }
  printf '#!/usr/bin/env bash\necho x\n' > "$XD/core/scripts/validate-x.sh"; chmod +x "$XD/core/scripts/validate-x.sh"
  for f in m-exec m-plain m-moved; do printf '#!/usr/bin/env bash\n# %s v1\n' "$f" > "$XD/core/session-driver/$f.sh"; done
  printf '1.0.0\n' > "$XD/VERSION"
  git -C "$XD" init -q 2>/dev/null && xg add -A && xg commit -qm base || { echo "FIXTURE ERROR: case 12 base" >&2; exit 2; }
  XB="$(git -C "$XD" rev-parse HEAD)"
  printf '2.0.0\n' > "$XD/VERSION"; printf '#!/usr/bin/env bash\n# m-moved v2\n' > "$XD/core/session-driver/m-moved.sh"
  xg add -A && xg commit -qm theirs || { echo "FIXTURE ERROR: case 12 theirs" >&2; exit 2; }
  XT="$(git -C "$XD" rev-parse HEAD)"
  # x_vec <apply.sh> -> "i ii iii r" (1 = holds); one fresh consumer per call.
  x_vec() {
    local c o v="" d
    c="$(mktemp -d "$WORK/x.XXXXXX")" || { printf 'BROKEN'; return; }
    mkdir -p "$c/.claude/session-driver" "$c/scripts/ai-dlc"
    cp "$XD/core/scripts/validate-x.sh" "$c/scripts/ai-dlc/validate-x.sh"; chmod -x "$c/scripts/ai-dlc/validate-x.sh"
    for f in m-exec m-plain m-moved; do git -C "$XD" show "${XB}:core/session-driver/$f.sh" > "$c/.claude/session-driver/$f.sh"; done
    chmod +x "$c/.claude/session-driver/m-exec.sh"; chmod -x "$c/.claude/session-driver/m-plain.sh"
    printf 'version: 1.0.0\ncommit: %s\n' "$XB" > "$c/.claude/.ai-dlc-version"
    o="$(apl "$1" "$XD" "$XB" "$c" "$XT" 2>/dev/null)"
    printf '%s\n' "$o" > "$c/.rows"
    if awk -F'\t' '$1=="DECISION" && $2=="extra-executable" && $3==".claude/session-driver/m-exec.sh" {f=1} END {exit !f}' <<<"$o" \
       && grep -q '^DECISION	restamp-withheld' <<<"$o" && grep -q '^version: 1\.0\.0$' "$c/.claude/.ai-dlc-version"; then
      v=1; else v=0; fi
    if ! awk -F'\t' '$1=="DECISION" && index($3, "m-plain.sh") {f=1} END {exit !f}' <<<"$o" \
       && grep -q '^DECISION	' <<<"$o"; then v="$v 1"; else v="$v 0"; fi
    if awk -F'\t' '$1=="DECISION" && $2=="not-executable" && $3=="scripts/ai-dlc/validate-x.sh" {f=1} END {exit !f}' <<<"$o"; then
      v="$v 1"; else v="$v 0"; fi
    # (r) every exec-bit row, by kind, carries the procedure with THIS run's four arguments.
    d=1
    for k in not-executable extra-executable declared-not-executable; do
      awk -F'\t' -v k="$k" '$1=="DECISION" && $2==k {f=1} END {exit !f}' <<<"$o" || continue
      awk -F'\t' -v k="$k" -v w="emit-report.sh $XD $XB $c $XT" '$1=="DECISION" && $2==k && index($4, w) && index($4, "re-approve it, then re-run apply") {f=1} END {exit !f}' <<<"$o" || d=0
      awk -F'\t' -v k="$k" '$1=="DECISION" && $2==k && $4 ~ /and re-run[.;]/ {f=1} END {exit !f}' <<<"$o" && d=0
    done
    printf '%s %s' "$v" "$d"
  }
  X_WANT="1 1 1 1"
  # ONE run of a copy of the reconcile directory scores the cells and the control.
  XC="$WORK/x-ctl"; mkdir -p "$XC" && cp "$RECON"/* "$XC"/ 2>/dev/null
  XV="$(x_vec "$XC/apply.sh")"
  set -- $XV
  [ "${1:-0}" = 1 ] && ok "case 12 (i): a 100644 file the consumer holds executable is named under extra-executable and the re-stamp is withheld" \
                    || bad "case 12 (i): an executable copy of a 100644 file was not reported, or the stamp advanced over it ($XV)"
  [ "${2:-0}" = 1 ] && ok "case 12 (ii): a non-executable 100644 sibling is named in no DECISION row" \
                    || bad "case 12 (ii): a correctly non-executable 100644 file was reported -- the mirror arm names every 100644 file ($XV)"
  [ "${3:-0}" = 1 ] && ok "case 12 (iii): a 100755 file left -x is still named under not-executable" \
                    || bad "case 12 (iii): the original direction stopped firing ($XV)"
  [ "${4:-0}" = 1 ] && ok "case 12 (r): every exec-bit row names re-render/re-approve/apply with this run's arguments, and none ends in a bare re-run" \
                    || bad "case 12 (r): an exec-bit row still prescribes a bare re-run, which the union gate refuses after this run has written ($XV)"
  set --
  # CONTROL: the copy of the reconcile dir scored the vector above.
  XCV="$XV"
  [ "$XCV" = "$X_WANT" ] && ok "case 12 CONTROL: a copy of the reconcile dir scores $XCV" \
                         || bad "case 12 CONTROL: the copy scored '$XCV', want '$X_WANT'"
fi

# --- 13. A DIRECTORY UNDER core/scripts/ IS CARRIED AS ITS FILES --------------------------------
# The member list used to be one level deep, so a directory reached the relocate loop as if it were a file: `git show` of a
# tree exits 0, `mv` dropped `<dir>.incoming.<pid>` INSIDE the existing directory, and the verify pass named the directory
# declared-missing. ONE world and one apply; every file is a different state, so each arm reads the same run:
#   pkgdir/mod.py    changed in the range          -> THEIRS' content, by the row validate-mod.sh beside the directory gets
#   pkgdir/new.py    added in the range            -> placed, 100644, by the row validate-new.sh gets
#   pkgdir/gone.py   deleted in the range          -> the gated deletion row, as validate-gone.sh beside the directory gets
#   pkgdir/still.py  unchanged, absent here        -> placed by the relocate pass (the changed-files pass never sees it)
#   pkgdir/sub/run.py unchanged, 100755, absent    -> placed, executable, two levels down
#   scripts/pkgdir/still.py  the CONSUMER's own    -> never touched: the pre-0.126.0 layout had no directory
#   scripts/ai-dlc/pkgdir/pkgdir.incoming.99999    -> an older engine's stray, removed; `mine.incoming.txt` beside it is not one
N_RUN=1
if ! grep -qF 'ls-tree -r --name-only "$THEIRS" -- core/scripts/' "$APPLY"; then
  if [ "$X_ISDIST" = 1 ]; then
    printf '  --    (this apply.sh lists core/scripts/ one level deep; in the distribution case 13 runs anyway and must go red)\n'
  else
    N_RUN=0
    printf '  SKIP  %s\n' "case 13 -- the installed apply.sh predates nested core/scripts/ files; it lands with the pull that carries this fixture"
  fi
fi
if [ "$N_RUN" = 1 ]; then
  ND="$WORK/n-dist"; NC="$WORK/n-consumer"; NP="$NC/scripts/ai-dlc/pkgdir"
  mkdir -p "$ND/core/scripts/pkgdir/sub" "$NC/.claude" "$NP" "$NC/scripts/pkgdir" || exit 2
  ng() { git -C "$ND" -c user.email=f@f -c user.name=fixture "$@"; }
  printf '#!/usr/bin/env bash\necho top\n' > "$ND/core/scripts/validate-top.sh"; chmod +x "$ND/core/scripts/validate-top.sh"
  cp -p "$ND/core/scripts/validate-top.sh" "$ND/core/scripts/validate-gone.sh"
  cp -p "$ND/core/scripts/validate-top.sh" "$ND/core/scripts/validate-mod.sh"
  for f in mod gone still; do printf '# %s v1\n' "$f" > "$ND/core/scripts/pkgdir/$f.py"; done
  printf '#!/usr/bin/env python3\n# run v1\n' > "$ND/core/scripts/pkgdir/sub/run.py"; chmod +x "$ND/core/scripts/pkgdir/sub/run.py"
  printf '1.0.0\n' > "$ND/VERSION"
  git -C "$ND" init -q 2>/dev/null && ng add -A && ng commit -qm base || { echo "FIXTURE ERROR: case 13 base" >&2; exit 2; }
  NB="$(git -C "$ND" rev-parse HEAD)"
  cp -p "$ND/core/scripts/validate-top.sh" "$ND/core/scripts/validate-gone.sh" "$ND/core/scripts/validate-mod.sh" "$NC/scripts/ai-dlc/"
  cp "$ND/core/scripts/pkgdir/mod.py" "$ND/core/scripts/pkgdir/gone.py" "$NP/"
  printf '# the consumer owns this one\n' > "$NC/scripts/pkgdir/still.py"
  printf '100644 blob\n' > "$NP/pkgdir.incoming.99999"; printf 'mine\n' > "$NP/mine.incoming.txt"
  printf 'version: 1.0.0\ncommit: %s\n' "$NB" > "$NC/.claude/.ai-dlc-version"
  printf '2.0.0\n' > "$ND/VERSION"; printf '# mod v2\n' > "$ND/core/scripts/pkgdir/mod.py"
  printf '# new v2\n' > "$ND/core/scripts/pkgdir/new.py"; rm -f "$ND/core/scripts/pkgdir/gone.py" "$ND/core/scripts/validate-gone.sh"
  printf 'echo mod v2\n' >> "$ND/core/scripts/validate-mod.sh"; cp -p "$ND/core/scripts/validate-top.sh" "$ND/core/scripts/validate-new.sh"
  ng add -A && ng commit -qm theirs || { echo "FIXTURE ERROR: case 13 theirs" >&2; exit 2; }
  NT="$(git -C "$ND" rev-parse HEAD)"
  NO="$(apl "$APPLY" "$ND" "$NB" "$NC" "$NT" 2>&1)"
  nbad=""
  for f in mod.py new.py still.py sub/run.py; do cmp -s "$ND/core/scripts/pkgdir/$f" "$NP/$f" || nbad="$nbad $f"; done
  [ -x "$NP/sub/run.py" ] || nbad="$nbad sub/run.py:not-executable"
  { [ -f "$NP/still.py" ] && [ ! -x "$NP/still.py" ]; } || nbad="$nbad still.py:mode"
  [ -z "$nbad" ] && ok "case 13: added, modified and unchanged files of a directory land with THEIRS' content and mode" \
                 || bad "case 13: a directory under core/scripts/ was not carried file by file:$nbad"
  # The changed-files pass carries them, not the relocate pass behind it: each row kind is its top-level twin's.
  nkind() { awk -F'\t' -v p="$1" '$3 == p {printf "%s%s %s", (n++ ? "," : ""), $1, $2}' <<<"$NO"; }
  nk="$(nkind scripts/pkgdir/mod.py)|$(nkind scripts/pkgdir/new.py)|$(nkind scripts/pkgdir/gone.py)"
  nkt="$(nkind scripts/validate-mod.sh)|$(nkind scripts/validate-new.sh)|$(nkind scripts/validate-gone.sh)"
  if [ "$nk" = "$nkt" ] && [ "$nk" = "RESOLVED pure-apply|RESOLVED pure-apply|DECISION deletion" ]; then
    ok "case 13: a nested file modified, added and deleted in the range gets its top-level twin's row ($nk)"
  else
    bad "case 13: the rows for modified|added|deleted read '$nk' nested and '$nkt' top-level"
  fi
  ndel="$(awk -F'\t' '$1 == "DECISION" && $2 == "deletion" {print $3}' <<<"$NO" | sort | tr '\n' ' ')"
  if [ "$ndel" = "scripts/pkgdir/gone.py scripts/validate-gone.sh " ]; then
    ok "case 13: a deleted nested file gets the gated deletion row its top-level twin gets"
  else
    bad "case 13: the deletion rows name '$ndel', want the nested file and its top-level twin"
  fi
  # Presence first: the withheld row (the gated deletions keep it there) counts zero files that could not be placed.
  if grep -q '^DECISION	restamp-withheld	.*	0 file(s) could not be placed mechanically ' <<<"$NO" && ! grep -qE 'declared-missing|unmapped-path' <<<"$NO"; then
    ok "case 13: the run counts 0 files it could not place, with no declared-missing and no unmapped-path row"
  else
    bad "case 13: the directory was reported as a file that could not be placed"
    printf '%s\n' "$NO" | grep -E '^(DECISION|WORKLIST)' | sed 's/^/        /'
  fi
  nstray="$(find "$NC/scripts/ai-dlc" -name '*.incoming.[0-9]*' ! -name '*.99999' | sed "s#^$NC/##")"
  [ -z "$nstray" ] && [ -f "$NP/new.py" ] && ok "case 13: the apply leaves no .incoming file of its own" \
                   || bad "case 13: the apply left a stray staging file: $nstray"
  if [ ! -e "$NP/pkgdir.incoming.99999" ] && [ -f "$NP/mine.incoming.txt" ]; then
    ok "case 13: an older engine's stray .incoming file is removed, and a file that is not one is kept"
  else
    bad "case 13: the older engine's stray survived the apply, or a consumer file beside it was removed"
  fi
  grep -q 'the consumer owns this one' "$NC/scripts/pkgdir/still.py" 2>/dev/null && [ -f "$NP/still.py" ] \
    && ok "case 13: the consumer's own scripts/pkgdir/still.py is untouched beside the still.py the apply placed" \
    || bad "case 13: the legacy move deleted a consumer file at scripts/pkgdir/ (it applies to top-level names only), or still.py was not placed"
fi

echo ""
report_end apply-legacy-script-path
