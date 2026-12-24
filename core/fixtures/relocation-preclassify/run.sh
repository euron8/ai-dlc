#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# relocation-preclassify — preclassify.sh detects the pre-0.126.0 validators at the OLD
# path, distinguishes a locally edited copy from an identical one, and is silent on the
# consumer's own scripts.
#
# Usage: run.sh
# Exit:  0 = every assertion holds, 1 = the check regressed, 2 = fixture broken.
#
# THE DEFECT THIS EXISTS TO CATCH.
#
# v0.126.0 moved the core validators scripts/ -> scripts/ai-dlc/. On a consumer that has
# not migrated, every copy is still at scripts/X, and preclassify was blind to all of them:
#
#   - map_consumer() sends core/scripts/X to scripts/ai-dlc/X, which is EMPTY there, so the
#     changed-files pass read the upstream-modified validators as `consumer-deleted` and
#     filed each a CLASSIFY row — a semantic-merge task for a file nobody deleted and apply
#     moves mechanically. The UNCHANGED validators are not in the base..theirs diff at all,
#     so that pass never named them.
#   - unregistered-drift.sh excludes scripts/ by design.
#
# So a locally edited validator at the old path produced NO row a report could show, and a
# live dry-run asserted OURS==BASE for all 25 against a comparison that never ran — the
# unsafe direction, because apply then overwrites the local adaptation with nothing said.
#
# WHAT THE ARMS HOLD. A: the unedited copies, one of them absent from the diff, each get a RELOCATE-MOVE row.
# C: no core/scripts/ path is filed CLASSIFY. D: the consumer's own script is not mentioned. E: a copy already
# moved gets no RELOCATE row. G: a pull whose one core/ change deletes a core/scripts/ file is zero work, in
# preclassify and in the render. The edited copy (alpha) is in the world for C; no arm here reads its own row.
#
# BOTH SUBJECTS ARE ASKED IN PROCESS. preclassify.sh is sourced once and prec_main called in a subshell (pc_run);
# emit-report.sh runs through inproc_run (er_main), whose own starts of preclassify.sh stay programs (the nested row of
# cells.decl). One program start of preclassify.sh remains, cli-rows, compared byte for byte with the in-process
# pass on the same input.

set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"

for cand in "$ROOT/core/skills/ai-dlc-update/reconcile" "$ROOT/.claude/skills/ai-dlc-update/reconcile"; do
  [ -f "$cand/preclassify.sh" ] && RECON="$cand" && break
done
[ -n "${RECON:-}" ] || { echo "FIXTURE ERROR: reconcile/preclassify.sh not found in either layout" >&2; exit 2; }
PCS="$RECON/preclassify.sh"; ERS="$RECON/emit-report.sh"

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# THE PRE-WRAP GATE, per subject. A core fixture can reach a consumer before a subject's in-process wrap. Neither half
# of the wrap (`<entry>() {`, the column-0 source guard) is a subject that predates it: SKIP. Exactly one half is a
# respelled subject this fixture cannot drive: FAIL, before anything is loaded.
wrap_halves() { # wrap_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_pw="$(wrap_halves "$PCS" prec_main)" || exit 2
_ew="$(wrap_halves "$ERS" er_main)" || exit 2
for _w in "$PCS prec_main $_pw" "$ERS er_main $_ew"; do
  case "$_w" in *" 11"|*" 00") continue ;; esac
  bad "one half of the in-process wrap (file, entry line, column-0 source guard: $_w) -- a respelled subject this fixture cannot drive"
  report_end relocation-preclassify
done
for _w in "$PCS $_pw" "$ERS $_ew"; do
  case "$_w" in *" 00") echo "SKIP: relocation-preclassify: ${_w% 00} predates the in-process wrap. Nothing was asserted."; fx_skip_exit "$HERE" ;; esac
done
# Printed AFTER the gate: a SKIP leaves the REQUIRED inputs unprinted, so hermetic-run.sh reports the run as PENDING on a consumer
# and never as a pass that checked nothing.
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/"
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/preclassify.sh"
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/emit-report.sh"

# The load sources the subject in THIS shell: a top-level `exit 0` in it would end the fixture green with nothing asserted.
trap 'echo "FIXTURE BROKEN: loading $PCS ended the run" >&2; exit 2' EXIT
. "$RECON/preclassify.sh" || { echo "FIXTURE BROKEN: sourcing $PCS failed" >&2; exit 2; }
trap - EXIT
declare -F prec_main > /dev/null || { echo "FIXTURE BROKEN: sourcing $PCS defined no prec_main" >&2; exit 2; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/reloc-pc.XXXXXX")" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

# --- a synthetic distribution, two commits ------------------------------------
# Three validators upstream ships under core/scripts/. One is MODIFIED between base and
# theirs; the other two are UNCHANGED — they must still be detected, because the pass is
# level-triggered, not keyed on the base..theirs diff. A base..theirs pass would miss them.
DIST="$WORK/dist"
mkdir -p "$DIST/core/scripts" || exit 2
git -C "$DIST" init -q 2>/dev/null || { echo "FIXTURE ERROR: git init failed" >&2; exit 2; }
gitc() { git -C "$DIST" -c user.email=f@f -c user.name=fixture "$@"; }

printf '#!/usr/bin/env bash\necho A base\n'  > "$DIST/core/scripts/validate-alpha.sh"
printf '#!/usr/bin/env bash\necho B\n'       > "$DIST/core/scripts/validate-beta.sh"
printf '#!/usr/bin/env bash\necho C\n'       > "$DIST/core/scripts/validate-gamma.sh"
printf '1.0.0\n' > "$DIST/VERSION"
gitc add -A && gitc commit -q -m base
BASE="$(git -C "$DIST" rev-parse HEAD)"

# theirs: only alpha changes. beta/gamma are byte-identical to base.
printf '#!/usr/bin/env bash\necho A theirs\n' > "$DIST/core/scripts/validate-alpha.sh"
# A file added in a directory of core/scripts/, whose name the consumer already uses for a file of its own.
mkdir -p "$DIST/core/scripts/pkgdir" && printf '# new\n' > "$DIST/core/scripts/pkgdir/n.py" || exit 2
printf '2.0.0\n' > "$DIST/VERSION"
gitc add -A && gitc commit -q -m theirs
THEIRS="$(git -C "$DIST" rev-parse HEAD)"

# --- a pre-relocation consumer ------------------------------------------------
# All three validators loose in scripts/ (nothing in scripts/ai-dlc/ yet). alpha is
# locally EDITED; beta/gamma are pristine copies of base. Plus a consumer-authored script
# that shares the directory and must never be mentioned — scripts/ is shared, and a
# find-the-directory pass would indict it.
CONS="$WORK/consumer"
mkdir -p "$CONS/.claude" "$CONS/scripts" || exit 2
cp "$DIST/core/scripts/validate-beta.sh"  "$CONS/scripts/"
cp "$DIST/core/scripts/validate-gamma.sh" "$CONS/scripts/"
git -C "$DIST" show "$BASE:core/scripts/validate-alpha.sh" > "$CONS/scripts/validate-alpha.sh"
printf '# LOCAL EDIT made while the old layout permitted it\n' >> "$CONS/scripts/validate-alpha.sh"
printf '#!/usr/bin/env bash\necho mine\n' > "$CONS/scripts/audit-dormant-gates.sh"
mkdir -p "$CONS/scripts/pkgdir" && printf '# mine\n' > "$CONS/scripts/pkgdir/n.py" || exit 2
printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$CONS/.claude/.ai-dlc-version"

# pc_run <tag> <args...>: one in-process pass of preclassify.sh, kept in $WORK/pc-<tag>.{out,err,rc}. A git or staging
# failure inside the subject signals `$$` with USR1; in a subshell `$$` is THIS shell, so the signal is recorded here and
# fails the arm. Never call pc_run inside `$( )`: a flag set in this shell is what it reads.
pc_sig=0
trap 'pc_sig=1' USR1
pc_run() {
  local t="$1"; shift
  pc_sig=0
  fx_inproc "$PCS"
  ( prec_main "$@" ) > "$WORK/pc-$t.out" 2> "$WORK/pc-$t.err"; echo "$?" > "$WORK/pc-$t.rc"
  [ "$pc_sig" = 0 ] || bad "$t: preclassify.sh signalled a failed git call or walk (USR1), which ends the program with exit 2: $(head -1 "$WORK/pc-$t.err")"
}

echo "relocation-preclassify"
pc_run rows "$DIST" "$BASE" "$THEIRS" "$CONS"; PC="$(cat "$WORK/pc-rows.out")"

# --- the one program start (cells.decl), against the pass above, before the world is changed ---
FXCELL=cli-rows bash "$PCS" "$DIST" "$BASE" "$THEIRS" "$CONS" > "$WORK/cli-rows.out" 2> "$WORK/cli-rows.err"; echo "$?" > "$WORK/cli-rows.rc"
_tw=""
for _k in out err rc; do cmp -s "$WORK/pc-rows.$_k" "$WORK/cli-rows.$_k" || _tw="$_tw $_k-differs"; done
[ "$(cat "$WORK/cli-rows.rc")" = 0 ] || _tw="$_tw exit-$(cat "$WORK/cli-rows.rc")"
grep -q 'RELOCATE-MOVE' "$WORK/cli-rows.out" || _tw="$_tw no-RELOCATE-MOVE-row"
if [ -z "$_tw" ]; then ok "cli-rows: the program exits 0 with a RELOCATE-MOVE row and is byte-identical to its in-process pass (stdout, stderr, exit)"
else bad "cli-rows: the program and its in-process pass:$_tw"; for _k in out err rc; do diff "$WORK/pc-rows.$_k" "$WORK/cli-rows.$_k" | sed 's/^/        /'; done; fi

row_bucket() { # row_bucket <cons-rel> -> the bucket string, or empty
  printf '%s\n' "$PC" | awk -F'\t' -v c="$1" '$3==c {print $4}'
}

# --- A. the identical unchanged copies are RELOCATE-MOVE -----------------------
# gamma never changed between base and theirs and so is absent from the diff; only a
# level-triggered pass can see it. beta likewise.
for v in validate-beta.sh validate-gamma.sh; do
  b="$(row_bucket "scripts/$v")"
  case "$b" in
    RELOCATE-MOVE\ *|RELOCATE-MOVE) ok "$v (identical, unchanged-in-range) → RELOCATE-MOVE" ;;
    *) bad "$v should be RELOCATE-MOVE, got '${b:-<no row>}'" ;;
  esac
done

# --- C. no spurious CLASSIFY row for any core/scripts path --------------------
# The false consumer-deleted verdict is exactly the semantic-merge noise this replaces.
n="$(printf '%s\n' "$PC" | awk -F'\t' '$2 ~ /^core\/scripts\// && $4 ~ /CLASSIFY/' | wc -l | tr -d ' ')"
[ "$n" = 0 ] && ok "no core/scripts/* path is filed as a CLASSIFY (semantic-merge) row" \
             || bad "$n core/scripts/* CLASSIFY row(s) survived — the spurious semantic-merge tasks"

# --- D. the consumer's OWN script is never mentioned --------------------------
# Derived from the upstream tree, not from find scripts/. audit-dormant-gates.sh is theirs.
if grep -q . <<<"$(printf '%s\n' "$PC" | awk -F'\t' '$3 ~ /audit-dormant-gates/')"; then
  bad "a consumer-authored script was reported — the pass globbed the shared dir instead of the upstream tree"
else
  ok "the consumer's own scripts/audit-dormant-gates.sh is not mentioned"
fi

# --- D2. a nested core/scripts/ file is never read against the consumer's scripts/<dir>/ ---------
# The old layout was flat, so the consumer's own scripts/pkgdir/n.py is not an old copy: the added file is a plain add.
b="$(printf '%s\n' "$PC" | awk -F'\t' '$2 == "core/scripts/pkgdir/n.py" {print $1 " " $3 " " $4}')"
if [ "$b" = "A scripts/ai-dlc/pkgdir/n.py UPSTREAM-ONLY-ADD" ]; then
  ok "a nested file added upstream is UPSTREAM-ONLY-ADD beside a consumer's own scripts/pkgdir/n.py"
elif ! grep -qF 'core/scripts/*/*) ;;' "$PCS" && case "$RECON" in */core/skills/ai-dlc-update/reconcile) false ;; esac; then
  printf '  SKIP  D2 -- the installed preclassify.sh predates nested core/scripts/ files; it lands with the pull that carries this fixture\n'
else
  bad "a nested file added upstream beside a consumer's own scripts/pkgdir/n.py reads '${b:-<no row>}'"
fi

# --- E. a MIGRATED copy is NOT a relocation row -------------------------------
# Once the file is at the canonical new path, it is a normal core file and the
# changed-files pass owns it. Move beta across and re-run: its RELOCATE row must vanish.
mkdir -p "$CONS/scripts/ai-dlc" || exit 2
git -C "$DIST" show "$THEIRS:core/scripts/validate-beta.sh" > "$CONS/scripts/ai-dlc/validate-beta.sh"
rm -f "$CONS/scripts/validate-beta.sh"
pc_run moved "$DIST" "$BASE" "$THEIRS" "$CONS"; PC2="$(cat "$WORK/pc-moved.out")"
if grep -q . <<<"$(printf '%s\n' "$PC2" | awk -F'\t' '$2=="core/scripts/validate-beta.sh" && $4 ~ /RELOCATE/')"; then
  bad "a migrated validator still emits a RELOCATE row — the new-path guard is not firing"
else
  ok "a migrated validator (now at scripts/ai-dlc/) emits no RELOCATE row"
fi

# --- G. A PRE-RELOCATION CONSUMER PULLING A core/scripts/* DELETION IS ZERO WORK, NOT A REFUSAL ---
# THE NEAR-MISS FOR THE EMPTY-RESULT GUARD. emit-report and apply refuse an EMPTY row set while
# base..theirs moves core/, because preclassify used to go silent under a git failure. This is the
# one legitimate pull that USED to print zero rows over such a range: its only core/ change deletes
# core/scripts/x.sh, and the consumer still holds scripts/x.sh at the old path. The relocation pass
# enumerates theirs, where x.sh is gone, and the changed-files pass skipped the pre-relocation path
# with a bare `continue` -- so emit-report refused five sections and apply stopped on a pull with
# nothing to do, and no re-run could clear it. preclassify now emits an inert PRE-RELOCATION-NOOP
# row there. apply's half of this world is apply-drift-refile arm h.
#
# Its OWN world: the range above changes a validator's content, so it cannot host a zero-row pull.
#
# G is one arm with two conjuncts: the row is printed, and the render carries no preclassify
# refusal.
case "$RECON" in */core/skills/ai-dlc-update/reconcile) G_DIST=1 ;; *) G_DIST=0 ;; esac
G_RUN=1
if ! grep -qF 'PRE-RELOCATION-NOOP' "$RECON/preclassify.sh"; then
  if [ "$G_DIST" = 0 ]; then
    printf '  SKIP  G -- the installed preclassify.sh predates PRE-RELOCATION-NOOP; it lands with the pull that carries this fixture\n'
    G_RUN=0
  else
    printf '  --    (G: this preclassify.sh carries no PRE-RELOCATION-NOOP row; in the distribution the arm runs anyway and must go red)\n'
  fi
fi
if [ "$G_RUN" = 1 ]; then
  ZD="$WORK/zr-dist"; ZC="$WORK/zr-consumer"
  mkdir -p "$ZD/core/scripts" "$ZD/core/rules" "$ZC/scripts" "$ZC/.claude/rules" || exit 2
  zg() { git -C "$ZD" -c user.email=f@f -c user.name=fixture "$@" >/dev/null 2>&1; }
  printf '#!/usr/bin/env bash\necho x\n' > "$ZD/core/scripts/x.sh"
  printf 'rule\n' > "$ZD/core/rules/r.md"; printf '0.1.0\n' > "$ZD/VERSION"
  { zg init -q && zg add -A && zg commit -q -m base; } || { echo "FIXTURE ERROR: G base commit failed" >&2; exit 2; }
  ZB="$(git -C "$ZD" rev-parse HEAD)"
  printf '0.2.0\n' > "$ZD/VERSION"
  { zg rm -q core/scripts/x.sh && zg commit -qam theirs; } || { echo "FIXTURE ERROR: G theirs commit failed" >&2; exit 2; }
  ZT="$(git -C "$ZD" rev-parse HEAD)"
  cp "$ZD/core/rules/r.md" "$ZC/.claude/rules/r.md" 2>/dev/null || git -C "$ZD" show "${ZB}:core/rules/r.md" > "$ZC/.claude/rules/r.md"
  git -C "$ZD" show "${ZB}:core/scripts/x.sh" > "$ZC/scripts/x.sh"
  printf 'version: 0.1.0\ncommit: %s\n' "$ZB" > "$ZC/.claude/.ai-dlc-version"
  # The world must be the one described: exactly one core/ change, a deletion under core/scripts/,
  # and theirs shipping NO core/scripts/ file the relocation pass could emit a row for.
  _zr="$(git -C "$ZD" diff --no-renames --name-status "$ZB" "$ZT" -- core/)"
  _zt="$(git -C "$ZD" ls-tree --name-only "$ZT" core/scripts/)"
  if [ "$_zr" != "$(printf 'D\tcore/scripts/x.sh')" ] || [ -n "$_zt" ] || [ ! -f "$ZC/scripts/x.sh" ] || [ -e "$ZC/scripts/ai-dlc/x.sh" ]; then
    echo "FIXTURE ERROR: G world is not a lone core/scripts/ deletion pulled by a pre-relocation consumer (range: $(printf '%s' "$_zr" | tr '\t\n' ' '))" >&2
    exit 2
  fi
  # er_run <out> <args...>: one in-process pass of emit-report.sh, stderr dropped. Under a counted run it first appends one
  # `#inproc` parent marker (the previous FXCOUNT_PARENT, the subject's path) and exports the marker's id as
  # FXCOUNT_PARENT inside its own subshell, so the preclassify.sh programs the pass starts name it as their parent and the
  # nested row covers them.
  er_run() (
    _o="$1"; shift
    if [ -n "${FXCOUNT_LOG:-}" ]; then
      printf '#inproc\t%s\t\t%s\t%s\n' "i$$.er-g" "${FXCOUNT_PARENT:-}" "$ERS" 2>/dev/null >> "$FXCOUNT_LOG" || :
      export FXCOUNT_PARENT="i$$.er-g"
    fi
    inproc_run "$RECON/emit-report.sh" er_main "$@" > "$_o" 2>/dev/null
  )
  pc_run g "$ZD" "$ZB" "$ZT" "$ZC"
  er_run "$WORK/g-tip.md" "$ZD" "$ZB" "$ZC" "$ZT"
  # g_score -> empty, or what failed, read from the two passes above
  g_score() {
    local _m="" _rc _n
    _rc="$(cat "$WORK/pc-g.rc")"
    [ "$_rc" = 0 ] || _m="${_m}preclassify-rc=$_rc "
    LC_ALL=C awk -F'\t' '$1=="D" && $2=="core/scripts/x.sh" && $4=="PRE-RELOCATION-NOOP" {f=1} END {exit !f}' "$WORK/pc-g.out" \
      || _m="${_m}no-PRE-RELOCATION-NOOP-row "
    grep -qF 'BEGIN GENERATED: reconcile-mechanical' "$WORK/g-tip.md" || _m="${_m}no-region "
    _n="$(grep -cF 'DETECTOR-REFUSED  preclassify.sh' "$WORK/g-tip.md")" || _n=0
    [ "$_n" = 0 ] || _m="${_m}render-refusals=$_n "
    printf '%s' "$_m"
  }
  g="$(g_score)"
  if [ -z "$g" ]; then
    ok "G a pre-relocation consumer pulling a lone core/scripts/ deletion gets a PRE-RELOCATION-NOOP row, and the render carries 0 preclassify refusals"
  else
    bad "G the zero-work pre-relocation pull was not classified as zero work: $g"
  fi
fi

echo ""
report_end relocation-preclassify
