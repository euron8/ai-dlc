#!/bin/bash
# BL-706 receipt. usage: receipt-bl706.sh [<reconcile dir> [<reader> [<cell groups>]]]; any cwd.
#   Drives the SHIPPING reconcile/apply.sh (and the helper beside it) over seeded pulls, then the reader
#   (check-owed-derivations.sh) over the record each leaves. One line per cell:  CELL <id> ok|FAIL <what>
#   exit 0   every cell run holds
#   exit 1   a cell failed
#   exit 9   the receipt cannot measure: a subject is missing, or a world could not be built
#   <cell groups> is a space-separated subset of: a bd c e f g h i j k m u eq   (default: all).
#   Cells: a  core paths changed, no fence names them -> record present with 0 OWED rows (the reader prints it)
#          b  a derivation reading a changed file its command line never names -> NEWLY-FAILING, recorded
#          c  no fence in scope -> record created
#          d  the same range run twice -> the row is recorded exactly once
#          e  a refusal (no resolvable base root) -> record ABSENT and apply.sh emits the DECISION row
#          f  the tree did not move -> record created, no validator run, both core shas named
#          g  a write AFTER the old call site changes a verdict -> still found (the call sits after the writes)
#          h  an exported VD_ALL changes neither apply.sh's WORKLIST join nor the helper's non-record join
#          i  an apply that writes ONLY an ignored file a derivation reads: the short-circuit (stamp walk) records exactly what
#             the full differential (--base-root, a worktree that holds no ignored file) records; both ignored-file shapes
#          j  a fence naming a moved path whose derivation newly fails draws ONE WORKLIST row (artifact-derivations), no -owed row
#          k  a scope-classifier failure draws ONE artifact-derivations DECISION row (-unscoped), no -differential refusal row
#          l  (inside bd) the record's field 7 is the name of the NOTE reconcile-log-name row apply.sh printed, and has the
#             reconcile-log-<UTC stamp>.md shape the reader classes as HISTORY
#          e2 (inside e) the refusal row's hand remedy carries --base-root where the refusal is base-root
#          a4 a5 a6 (inside a, helper exit 0) and b4 b5 b6 (inside bd, helper exit 1): the differential's INFO stamps row, its
#             NOTE row for a seeded untracked file, its SUMMARY row (a6) and its UNASSESSABLE row for a fence the validator
#             refuses (b6) and its one INFO out-of-scope row, with the PAST and HISTORY files counted (b7), each reach the manifest as one 4-field
#             NOTE derivation-* row
#          b8 (inside bd) and c2 (inside c): an unreadable PAST file draws no artifact-derivations-unreadable row, an unreadable
#             CURRENT one draws it
#          m1 m2 m3  the differential exits 0 over a fence naming a moved path (a pure line shift): m1 three such fences -> ONE
#             line-shift NOTE naming 3, a NOTE that all were measured, no WORKLIST row, and the stamp moves; m2 the same with a refused fence naming that path -> the WORKLIST row, naming the refused key;
#             m3 the same with a refused fence naming only an unmoved path -> the NOTE again
#   This script never names a git ref of the distribution.
set -uo pipefail
H="$(cd "$(dirname "$0")" && pwd)"
pick() { for c in "$@"; do [ -n "$c" ] && [ -e "$c" ] && { printf '%s' "$c"; return; }; done; }
RECON="$(pick "${1:-}" "$H/../../skills/ai-dlc-update/reconcile" "$H/../../../.claude/skills/ai-dlc-update/reconcile")"
RD="$(pick "${2:-}" "$H/../../scripts/check-owed-derivations.sh" "$H/../../../scripts/ai-dlc/check-owed-derivations.sh")"
VAL="$(pick "$H/../../scripts/validate-artifact-derivations.sh" "$H/../../../scripts/ai-dlc/validate-artifact-derivations.sh")"
GROUPS_RUN="${3:-a bd c e f g h i j k m u eq}"
[ -n "$RECON" ] && [ -f "$RECON/apply.sh" ] && [ -f "$RECON/derivation-differential.sh" ] && [ -n "$RD" ] && [ -n "$VAL" ] || exit 9
RECON="$(cd "$RECON" && pwd)"; RD="$(cd "$(dirname "$RD")" && pwd)/$(basename "$RD")"; VAL="$(cd "$(dirname "$VAL")" && pwd)/$(basename "$VAL")"
D="$(mktemp -d "${TMPDIR:-/tmp}/bl706rcpt.XXXXXX")" || exit 9
[ -d "$D" ] || exit 9
[ -f "$H/../lib/world.sh" ] || exit 9
. "$H/../lib/world.sh" || exit 9
# apply.sh is loaded ONCE and every apply drive is its inproc_run (one pass each, the inproc: row). The helper is driven the
# same way with INPROC_LOADED empty for that call, so inproc_run sources it in the subshell and logs the pass under ITS path;
# the two never share a namespace. The reader is driven in process too (rd): $RD is loaded once, first, so a top-level exit in it is
# met there and not inside a cell. What stays a program: the helper apply.sh starts and the reader and validator those start (nested
# rows), and the seeded validator wrapper at the installed path, which carries no source guard.
[ -f "$H/../lib/inproc.sh" ] || exit 9
. "$H/../lib/inproc.sh" || exit 9
APPLY="$RECON/apply.sh"; DDS="$RECON/derivation-differential.sh"
trap 'echo "FIXTURE BROKEN: loading $RD ended the run" >&2; exit 9' EXIT
inproc_load "$RD" || exit 9
trap - EXIT
inproc_load "$APPLY" || exit 9
g() { local d="$1"; shift; git -C "$d" -c user.name=r -c user.email=r@example.invalid -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
stub() { printf '#!/usr/bin/env bash\n[ "${1:-}" = sprint-id ] || exit 2\nshift; r=""; [ "${1:-}" = --root ] && r="${2:-}"\n[ -f "$r/.sprint-id" ] || exit 1\ncat "$r/.sprint-id"\n' > "$1/sprint-status.sh"; }
REC=_bmad-output/ai-dlc-update/owed-derivations.tsv
fails=0
cell() { # <id> <0|1 holds> <what>
  if [ "$2" = 0 ]; then printf 'CELL %s ok %s\n' "$1" "$3"; else printf 'CELL %s FAIL %s\n' "$1" "$3"; fails=$((fails + 1)); fi
}
rows() { awk -F'\t' -v a="$2" -v b="$3" '$1 == a && ($2 == b || b == "") { n++ } END { print n + 0 }' <<<"$1"; }

# ---- the distribution: toy.sh changes in the range (qqalpha -> qqgamma); stable.sh and relo.sh do not --------------
DIST="$D/dist"; mkdir -p "$DIST/core/scripts" || exit 9; world_git init -q "$DIST" || exit 9
printf '1.0.0\n' > "$DIST/VERSION"
printf 'qqalpha\n' > "$DIST/core/scripts/toy.sh"; printf 'qqx\n' > "$DIST/core/scripts/stable.sh"
printf 'qqold\n' > "$DIST/core/scripts/relo.sh"; printf '#!/usr/bin/env bash\necho v\n' > "$DIST/core/scripts/validate-synthetic.sh"
g "$DIST" add -A; g "$DIST" commit -qm base
BASE="$(g "$DIST" rev-parse HEAD)"
printf '2.0.0\n' > "$DIST/VERSION"; printf 'qqgamma\n' > "$DIST/core/scripts/toy.sh"
g "$DIST" add -A; g "$DIST" commit -qm theirs
THEIRS="$(g "$DIST" rev-parse HEAD)"
[ -n "$BASE" ] && [ -n "$THEIRS" ] && [ "$BASE" != "$THEIRS" ] || exit 9
# DIST2: the same range plus a new core file the consumer's .gitignore ignores, so an apply writes ONLY an ignored path.
DIST2="$D/dist2"; mkdir -p "$DIST2/core/scripts" || exit 9; world_git init -q "$DIST2" || exit 9
printf '1.0.0\n' > "$DIST2/VERSION"
printf 'qqalpha\n' > "$DIST2/core/scripts/toy.sh"; printf 'qqx\n' > "$DIST2/core/scripts/stable.sh"
printf 'qqold\n' > "$DIST2/core/scripts/relo.sh"; printf '#!/usr/bin/env bash\necho v\n' > "$DIST2/core/scripts/validate-synthetic.sh"
g "$DIST2" add -A; g "$DIST2" commit -qm base
BASE2="$(g "$DIST2" rev-parse HEAD)"
printf '2.0.0\n' > "$DIST2/VERSION"; printf 'qqgamma\n' > "$DIST2/core/scripts/toy.sh"; printf 'qqx\n' > "$DIST2/core/scripts/ignnew.sh"
g "$DIST2" add -A; g "$DIST2" commit -qm theirs
THEIRS2="$(g "$DIST2" rev-parse HEAD)"
[ -n "$BASE2" ] && [ -n "$THEIRS2" ] && [ "$BASE2" != "$THEIRS2" ] || exit 9

# mkc <dir> <variant> [<stamp commit>] -> a consumer committed at the pre-pull tree, stamped at BASE
#   clean (fence on stable.sh) | hidden (fence greps scripts/ai-dlc/ without naming toy.sh) | nofence
#   | relo (fence on the legacy path scripts/relo.sh, which the apply deletes) | atheirs (the apply writes no tracked path)
mkc() {
  local c="$1" v="$2" stamp="${3:-$BASE}"
  mkdir -p "$c/scripts/ai-dlc" "$c/.claude" "$c/_bmad-output" || return 1; world_git init -q "$c" || return 1
  cp "$RD" "$c/scripts/ai-dlc/check-owed-derivations.sh" && stub "$c/scripts/ai-dlc" || return 1
  printf '#!/usr/bin/env bash\nexit 0\n' > "$c/scripts/ai-dlc/validate-hook-registration.sh"; chmod +x "$c/scripts/ai-dlc/validate-hook-registration.sh"
  # the installed validator is a wrapper that logs each start beside the world, then runs the real one
  printf '#!/usr/bin/env bash\necho run >> "%s/validator.ran"\nexec bash "%s/vad-copy.sh" "$@"\n' "$(dirname "$c")" "$c/scripts/ai-dlc" > "$c/scripts/ai-dlc/validate-artifact-derivations.sh"
  cp "$VAL" "$c/scripts/ai-dlc/vad-copy.sh" || return 1
  printf '1\n' > "$c/.sprint-id"
  printf 'qqalpha\n' > "$c/scripts/ai-dlc/toy.sh"; printf 'qqx\n' > "$c/scripts/ai-dlc/stable.sh"
  printf '#!/usr/bin/env bash\necho v\n' > "$c/scripts/ai-dlc/validate-synthetic.sh"
  printf 'version: 1.0.0\ncommit: %s\n' "$stamp" > "$c/.claude/.ai-dlc-version"
  case "$v" in
    clean)  printf '# Story\n\n```derived\n$ grep -c qqx scripts/ai-dlc/stable.sh\n1\n```\n' > "$c/_bmad-output/story.md" ;;
    hidden) printf '# Story\n\n```derived\n$ grep -rl qqalpha scripts/ai-dlc\nscripts/ai-dlc/toy.sh\n```\n' > "$c/_bmad-output/story.md" ;;
    nofence) printf '# Story\n\nno derivation here\n' > "$c/_bmad-output/story.md" ;;
    relo)   printf 'qqold\n' > "$c/scripts/relo.sh"; printf '# Story\n\n```derived\n$ grep -c qqold scripts/relo.sh\n1\n```\n' > "$c/_bmad-output/story.md" ;;
    named)  printf '# Story\n\n```derived\n$ grep -c qqalpha scripts/ai-dlc/toy.sh\n1\n```\n' > "$c/_bmad-output/story.md" ;;
    ign)    printf 'qqgamma\n' > "$c/scripts/ai-dlc/toy.sh"; printf 'qqold\n' > "$c/scripts/ai-dlc/relo.sh"
            printf 'scripts/ai-dlc/ignnew.sh\nscripts/ai-dlc/ignop.txt\n' > "$c/.gitignore"; printf 'qqz\n' > "$c/scripts/ai-dlc/ignop.txt"
            printf '# Story\n\n```derived\n$ grep -rl qqx scripts/ai-dlc\nscripts/ai-dlc/stable.sh\n```\n\n```derived\n$ grep -c qqz scripts/ai-dlc/ignop.txt\n1\n```\n' > "$c/_bmad-output/story.md" ;;
    atheirs) printf 'qqgamma\n' > "$c/scripts/ai-dlc/toy.sh"; printf 'qqold\n' > "$c/scripts/ai-dlc/relo.sh"
             printf '# Story\n\n```derived\n$ grep -c qqx scripts/ai-dlc/stable.sh\n1\n```\n' > "$c/_bmad-output/story.md" ;;
  esac
  g "$c" add -A; g "$c" commit -qm "pull"
}
# Every pull that reaches the differential is an in-process apply pass: apply.sh starts the helper as a child, whose start is
# covered by the nested row only when its logged parent is apply.sh. apl_mark, called inside the pass's own $( ) under a counted
# run, appends one `#inproc` row to the start log (id i<receipt pid>.<n>, the previous FXCOUNT_PARENT, apply.sh's path) and
# exports FXCOUNT_PARENT as that id, so the helper's start names the pass as its parent; the export dies with the $( ).
# EVERY in-process apply.sh pass is marked, cell eq's two included: the judge requires the marker count to equal the
# apply.sh `.inproc` row count, else every start parented by one of those markers reads C1.
APN=0
apl_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  local p="$APPLY"; case "$p" in /*) ;; *) p="$PWD/$p" ;; esac
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$APN" "${FXCOUNT_PARENT:-}" "$p" 2>/dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$APN"
}
apply() { APN=$((APN + 1)); APPLY_OUT="$(cd / && export TMPDIR="$D" && apl_mark && inproc_run "$APPLY" apl_main "$DIST" "$BASE" "$1" "$THEIRS" 2>/dev/null)"; APPLY_RC=$?; }
# rd <consumer> <cell>: the reader's answer from the consumer's INSTALLED copy, in process. INPROC_LOADED is the reader's core path for
# the call, because the pass is logged under it and the invocation judge maps no installed path for a pass. cod_mark (apl_mark's
# shape, the cell as its id, since rd runs inside $( )) names the reader as the parent of the validator it starts.
cod_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  printf '#inproc\t%s\t\t%s\t%s\n' "o$$.$1" "${FXCOUNT_PARENT:-}" "$RD" 2>/dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="o$$.$1"
}
rd() { ( cd / && cod_mark "$2" && INPROC_LOADED="$RD" && export AI_DLC_PROJECT_ROOT="$1" && inproc_run "$1/scripts/ai-dlc/check-owed-derivations.sh" cod_main 2>&1 ); }
# rd_ck: inproc_run's own refusals mean the reader did not run, which is no answer of its.
rd_ck() { case "$1" in 125|126|127) echo "FIXTURE BROKEN: an in-process pass did not run the reader (status $1): $2" >&2; exit 9 ;; esac; }
owed_rows() { awk -F'\t' '$1 == "OWED" { n++ } END { print n + 0 }' "$1/$REC" 2>/dev/null || echo 0; }
sent() { awk 'END { print NR + 0 }' "$1/validator.ran" 2>/dev/null || echo 0; }
apply2() { APN=$((APN + 1)); APPLY_OUT="$(cd / && export TMPDIR="$D" && apl_mark && inproc_run "$APPLY" apl_main "$DIST2" "$BASE2" "$1" "$THEIRS2" 2>/dev/null)"; APPLY_RC=$?; }
dd2() { ( cd / && export TMPDIR="$D" && INPROC_LOADED="" && dd_mark && inproc_run "$DDS" dd_main "$DIST2" "$BASE2" "$@" 2>&1 ); }
okeys() { awk -F'\t' '$1 == "OWED" { print $2 }' "$1" 2>/dev/null | sort | paste -sd, - ; }
dd_direct() { ( cd / && export TMPDIR="$D" && INPROC_LOADED="" && dd_mark && inproc_run "$DDS" dd_main "$DIST" "$BASE" "$@" 2>&1 ); }
# dd_mark: apl_mark for an in-process differential pass (dd2, dd_direct): dd_main starts the reader and the validator as
# children, covered by the nested rows only when their logged parent is the differential. The id is drawn from a counter FILE
# (builtins only), because dd_direct is also called inside $( ), where a shell counter's increment is lost. One marker per pass,
# so the markers equal the differential's `.inproc` rows.
dd_mark() {
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  local n=0 p="$DDS"; case "$p" in /*) ;; *) p="$PWD/$p" ;; esac
  { read -r n < "$D/.ddmark.n"; } 2>/dev/null || n=0; n=$((n + 1)); printf '%s\n' "$n" > "$D/.ddmark.n"
  printf '#inproc\t%s\t\t%s\t%s\n' "d$$.$n" "${FXCOUNT_PARENT:-}" "$p" 2>/dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="d$$.$n"
}

# dd_rows <cell prefix> <apply output>: the differential's INFO stamps row and its NOTE row for the seeded untracked file
# each reach the manifest as a 4-field NOTE row (cells <p>4 and <p>5), whatever the helper's exit
dd_rows() {
  local st nt
  st="$(awk -F'\t' '$1 == "NOTE" && $2 == "derivation-info-stamps" && $3 == "_bmad-output/" && $4 ~ /stamp commit/ && NF == 4 { n++ } END { print n + 0 }' <<<"$2")"
  nt="$(awk -F'\t' '$1 == "NOTE" && $2 == "derivation-note" && $3 == "zz-untracked.txt" && $4 ~ /^uncommitted in the consumer/ && NF == 4 { n++ } END { print n + 0 }' <<<"$2")"
  cell "${1}4" "$([ "$st" = 1 ] && echo 0 || echo 1)" "the differential's INFO stamps row reaches the manifest as one NOTE derivation-info-stamps row ($st, want 1)"
  cell "${1}5" "$([ "$nt" = 1 ] && echo 0 || echo 1)" "the differential's NOTE row for an untracked file reaches the manifest as one NOTE derivation-note row naming it ($nt, want 1)"
}
cell_a() {
  local w="$D/wa" out n
  mkdir -p "$w"; mkc "$w/c" clean || exit 9
  # an untracked file outside the range's changed set, so the differential prints a NOTE row naming that path
  printf 'u\n' > "$w/c/zz-untracked.txt"
  apply "$w/c"; out="$(rd "$w/c" a)"; rd_ck "$?" "$out"; n="$(sent "$w")"
  dd_rows a "$APPLY_OUT"
  cell a6 "$([ "$(rows "$APPLY_OUT" NOTE derivation-summary)" = 1 ] && echo 0 || echo 1)" "the differential's SUMMARY row reaches the manifest as one NOTE derivation-summary row ($(rows "$APPLY_OUT" NOTE derivation-summary), want 1)"
  local ok=1
  [ -f "$w/c/$REC" ] && [ "$(owed_rows "$w/c")" = 0 ] && case "$out" in UNMEASURED:*"present with 0 OWED rows"*) ok=0 ;; esac
  cell a "$ok" "record present with 0 OWED rows after an apply whose fence names no changed path (reader: ${out:-<empty>})"
  cell a2 "$([ "$n" -ge 2 ] && echo 0 || echo 1)" "a full differential ran the validator on both sides (starts $n >= 2), so cell f's 0 is a measurement"
  cell a3 "$([ "$(rows "$APPLY_OUT" WORKLIST artifact-derivations)" = 0 ] && [ "$(rows "$APPLY_OUT" DECISION artifact-derivations-differential)" = 0 ] && echo 0 || echo 1)" "a measured-clean pull draws no artifact-derivations row"
}
cell_bd() {
  local w="$D/wb" b_n b_w d_n
  mkdir -p "$w"; mkc "$w/c" hidden || exit 9
  # a second fence the validator refuses (ALLOWLIST), so the differential prints an UNASSESSABLE row; and an untracked
  # file outside the range's changed set, so it prints a NOTE row naming that path
  printf '\n```derived\n$ curl scripts/ai-dlc/stable.sh\n1\n```\n' >> "$w/c/_bmad-output/story.md"
  # one PAST-sprint document (the sprint is 1) whose fence names the changed toy.sh, and two HISTORY files with no fence: the join
  # opens none of them and the helper prints one INFO out-of-scope row with both counts. The PAST one is made unreadable after the
  # commit, so a join that opened it would draw artifact-derivations-unreadable.
  mkdir -p "$w/c/_bmad-output/planning-artifacts/s0" "$w/c/_bmad-output/planning-artifacts/s1/archive" || exit 9
  printf 'archived\n' > "$w/c/_bmad-output/planning-artifacts/s1/archive/h1.md"; printf 'archived\n' > "$w/c/_bmad-output/planning-artifacts/s1/archive/h2.md"
  printf '# Old sprint\n\n```derived\n$ grep -c qqalpha scripts/ai-dlc/toy.sh\n1\n```\n' > "$w/c/_bmad-output/planning-artifacts/s0/old.md"
  g "$w/c" add -A; g "$w/c" commit -qm unassessable || exit 9
  printf 'u\n' > "$w/c/zz-untracked.txt"
  chmod 000 "$w/c/_bmad-output/planning-artifacts/s0/old.md"
  [ ! -r "$w/c/_bmad-output/planning-artifacts/s0/old.md" ] || { echo "receipt-bl706: old.md is still readable after chmod 000, so cell b8 cannot measure" >&2; exit 9; }
  apply "$w/c"
  dd_rows b "$APPLY_OUT"
  local un; un="$(awk -F'\t' '$1 == "NOTE" && $2 == "derivation-unassessable" && $3 ~ /^_bmad-output\/story\.md:[0-9]+$/ && $4 ~ /^base=.*[$] curl / && NF == 4 { n++ } END { print n + 0 }' <<<"$APPLY_OUT")"
  cell b6 "$([ "$un" = 1 ] && echo 0 || echo 1)" "the refused derivation reaches the manifest as one 4-field NOTE derivation-unassessable row keyed on story.md:<line> ($un, want 1)"
  local os; os="$(awk -F'\t' '$1 == "NOTE" && $2 == "derivation-info-out-of-scope" && $3 == "_bmad-output/" && index($4, "1 PAST file(s) ") == 1 && index($4, " and 2 HISTORY file(s) ") > 0 && NF == 4 { n++ } END { print n + 0 }' <<<"$APPLY_OUT")"
  cell b7 "$([ "$os" = 1 ] && echo 0 || echo 1)" "the INFO out-of-scope row reaches the manifest as one 4-field NOTE derivation-info-out-of-scope row counting 1 PAST and 2 HISTORY files ($os, want 1)"
  cell b8 "$([ "$(rows "$APPLY_OUT" DECISION artifact-derivations-unreadable)" = 0 ] && [ "$os" = 1 ] && echo 0 || echo 1)" "an unreadable PAST file draws no artifact-derivations-unreadable row ($(rows "$APPLY_OUT" DECISION artifact-derivations-unreadable), want 0) in the run whose out-of-scope row counts it"
  b_n="$(owed_rows "$w/c")"; b_w="$(rows "$APPLY_OUT" WORKLIST artifact-derivations-owed)"
  cell b "$([ "$b_n" = 1 ] && [ "$b_w" = 1 ] && echo 0 || echo 1)" "the NEWLY-FAILING derivation is recorded ($b_n OWED row(s), want 1) and apply.sh draws the WORKLIST row ($b_w, want 1)"
  local nm fld shape=1
  nm="$(awk -F'\t' '$1 == "NOTE" && $2 == "reconcile-log-name" { n = $3; sub(/.*\//, "", n); print n; exit }' <<<"$APPLY_OUT")"
  fld="$(awk -F'\t' '$1 == "OWED" { print $7; exit }' "$w/c/$REC" 2>/dev/null)"
  case "$nm" in reconcile-log-[0-9]*T[0-9]*Z.md) shape=0 ;; esac
  cell l "$([ -n "$nm" ] && [ "$nm" = "$fld" ] && [ "$shape" = 0 ] && echo 0 || echo 1)" "the record's field 7 ('${fld:-<none>}') is the name on the NOTE reconcile-log-name row ('${nm:-<none>}'), shaped reconcile-log-<UTC stamp>.md ($shape, want 0)"
  dd_direct "$w/c" "$THEIRS" --record-owed "$w/c/$REC" --log-name reconcile-log-again.md >/dev/null
  d_n="$(owed_rows "$w/c")"
  cell d "$([ "$d_n" = 1 ] && echo 0 || echo 1)" "a second run of the same range leaves $d_n OWED row(s) (want 1)"
}
cell_c() {
  local w="$D/wc" out
  mkdir -p "$w"; mkc "$w/c" nofence || exit 9
  apply "$w/c"; out="$(rd "$w/c" c)"; rd_ck "$?" "$out"
  cell c "$([ -f "$w/c/$REC" ] && [ "$(owed_rows "$w/c")" = 0 ] && echo 0 || echo 1)" "no fence in scope: record created with 0 OWED rows (reader: ${out:-<empty>})"
  # b8's twin: the same pull over a consumer whose CURRENT-sprint file cannot be opened
  mkdir -p "$D/wc2"; mkc "$D/wc2/c" nofence || exit 9
  mkdir -p "$D/wc2/c/_bmad-output/planning-artifacts/s1" || exit 9
  printf 'current\n' > "$D/wc2/c/_bmad-output/planning-artifacts/s1/cur.md"; g "$D/wc2/c" add -A; g "$D/wc2/c" commit -qm current || exit 9
  chmod 000 "$D/wc2/c/_bmad-output/planning-artifacts/s1/cur.md"
  apply "$D/wc2/c"
  local ur; ur="$(awk -F'\t' '$1 == "DECISION" && $2 == "artifact-derivations-unreadable" && index($4, "1 of 2 markdown file(s) were opened") > 0 { n++ } END { print n + 0 }' <<<"$APPLY_OUT")"
  cell c2 "$([ "$ur" = 1 ] && echo 0 || echo 1)" "an unreadable CURRENT-sprint file draws the artifact-derivations-unreadable row, which says 1 of 2 files were opened ($ur, want 1)"
}
cell_e() {
  local w="$D/we" ref t
  mkdir -p "$w"; mkc "$w/c" clean 0000000000000000000000000000000000000000 || exit 9
  apply "$w/c"
  ref="$(awk -F'\t' '$1 == "DECISION" && $2 == "artifact-derivations-differential" { print $4; exit }' <<<"$APPLY_OUT")"
  case "$ref" in *"REFUSED"*"base-root"*) t=0 ;; *) t=1 ;; esac
  local hand=1; case "$(awk -F'\t' '$1 == "DECISION" && $2 == "artifact-derivations-differential" { print $4; exit }' <<<"$APPLY_OUT")" in *'`'*"--base-root <a checkout"*'`'*) hand=0 ;; esac
  cell e2 "$hand" "the base-root refusal's hand remedy names --base-root ($hand, want 0)"
  cell e "$([ ! -e "$w/c/$REC" ] && [ "$(rows "$APPLY_OUT" DECISION artifact-derivations-differential)" = 1 ] && [ "$t" = 0 ] && echo 0 || echo 1)" "a refused measurement leaves the record absent ($([ -e "$w/c/$REC" ] && echo present || echo absent)) and apply.sh emits the DECISION row quoting the REFUSED line ($(rows "$APPLY_OUT" DECISION artifact-derivations-differential), quoted: $t)"
}
cell_f() {
  local w="$D/wf" n info names
  mkdir -p "$w"; mkc "$w/c" atheirs || exit 9
  apply "$w/c"; n="$(sent "$w")"
  # the helper alone on a fresh copy of the world: the apply above re-stamps, which is a movement the helper sees afterwards
  mkdir -p "$D/wf2"; mkc "$D/wf2/c" atheirs || exit 9
  info="$(dd_direct "$D/wf2/c" "$THEIRS" --record-owed "$D/wf2/c/$REC" | awk -F'\t' '$1 == "INFO" && $2 == "unmoved"')"
  names=1; case "$info" in *"$BASE"*"$THEIRS"*) names=0 ;; esac
  cell f "$([ -f "$w/c/$REC" ] && [ "$n" = 0 ] && [ "$names" = 0 ] && [ -f "$D/wf2/c/$REC" ] && echo 0 || echo 1)" "tree did not move: record created, $n validator start(s) from apply.sh (want 0), INFO row names both core shas ($names)"
}
cell_g() {
  local w="$D/wg"
  mkdir -p "$w"; mkc "$w/c" relo || exit 9
  apply "$w/c"
  cell g "$([ "$(owed_rows "$w/c")" = 1 ] && [ ! -e "$w/c/scripts/relo.sh" ] && echo 0 || echo 1)" "the relocation that deletes scripts/relo.sh runs, and the derivation it breaks is recorded ($(owed_rows "$w/c") OWED row(s), want 1; old path $([ -e "$w/c/scripts/relo.sh" ] && echo still-present || echo removed))"
}
cell_h() {
  local w="$D/wh" wl dd
  mkdir -p "$w"; mkc "$w/c" clean || exit 9
  APN=$((APN + 1)); APPLY_OUT="$(cd / && export VD_ALL=1 && export TMPDIR="$D" && apl_mark && inproc_run "$APPLY" apl_main "$DIST" "$BASE" "$w/c" "$THEIRS" 2>/dev/null)"
  wl="$(rows "$APPLY_OUT" WORKLIST artifact-derivations)"
  mkdir -p "$D/wh2"; mkc "$D/wh2/c" clean || exit 9
  dd="$(VD_ALL=1 dd_direct "$D/wh2/c" "$THEIRS")"
  local ref=1; case "$dd" in *$'REFUSED\tjoin\tno fenced derivation names a path this range changed'*) ref=0 ;; esac
  cell h "$([ "$wl" = 0 ] && [ "$ref" = 0 ] && echo 0 || echo 1)" "with VD_ALL=1 exported apply.sh draws $wl artifact-derivations WORKLIST row(s) (want 0) and the non-record helper still refuses on the join ($ref)"
}

cell_i() {
  local w="$D/wi" c wk fl
  # X: an ignored OPERAND only (ignop.txt, absent from the base worktree): the base run fails it, the consumer run passes it.
  # Y: X plus the ignored file the apply writes (ignnew.sh), which a directory-walking derivation reads: the base run passes
  #    it (no such file there), the consumer run fails it, so the full differential scores it NEWLY-FAILING.
  # Each world is run twice by the helper itself: the stamp walk (the short-circuit applies) and --base-root a worktree of the
  # pre-pull commit (always the full run). The two records must be equal.
  local xk yk xw yw xf yf
  for t in x y; do
    mkdir -p "$w/$t"; mkc "$w/$t/c" ign "$BASE2" || exit 9
  done
  printf 'qqx\n' > "$w/y/c/scripts/ai-dlc/ignnew.sh"
  for t in x y; do
    c="$w/$t/c"
    g "$c" worktree add -q --detach "$w/$t/base" HEAD >/dev/null 2>&1 || exit 9
    # the oracle's base root is the PRE-pull tree: toy.sh as core had it at BASE2, so the full run's two-sides-differ control holds
    printf 'qqalpha\n' > "$w/$t/base/scripts/ai-dlc/toy.sh"
    dd2 "$c" "$THEIRS2" --record-owed "$w/$t/walk.tsv" >/dev/null
    dd2 "$c" "$THEIRS2" --base-root "$w/$t/base" --record-owed "$w/$t/full.tsv" >/dev/null
  done
  xw="$(okeys "$w/x/walk.tsv")"; xf="$(okeys "$w/x/full.tsv")"; yw="$(okeys "$w/y/walk.tsv")"; yf="$(okeys "$w/y/full.tsv")"
  cell i "$([ -f "$w/x/walk.tsv" ] && [ -f "$w/y/walk.tsv" ] && [ -f "$w/x/full.tsv" ] && [ -f "$w/y/full.tsv" ] && [ "$xw" = "$xf" ] && [ "$yw" = "$yf" ] && [ -z "$xf" ] && [ -n "$yf" ] && echo 0 || echo 1)" "short-circuit and full differential record the same rows over an ignored operand (walk '$xw' / full '$xf', want both empty) and over an ignored file a directory walk reads (walk '$yw' / full '$yf', want equal and non-empty)"
  # the apply-driven leg: the shipping apply.sh writes ONLY the ignored file, and the derivation it breaks is recorded
  mkdir -p "$w/z"; mkc "$w/z/c" ign "$BASE2" || exit 9
  apply2 "$w/z/c"
  local prem=1; [ -f "$w/z/c/scripts/ai-dlc/ignnew.sh" ] && grep -q qqx "$w/z/c/scripts/ai-dlc/ignnew.sh" && prem=0
  cell i2 "$([ "$prem" = 0 ] && [ "$(owed_rows "$w/z/c")" = 1 ] && echo 0 || echo 1)" "apply.sh wrote the ignored file (premise $prem, want 0) and recorded the derivation it broke ($(owed_rows "$w/z/c") OWED row(s), want 1)"
}
cell_j() {
  local w="$D/wj" wl ow n
  mkdir -p "$w"; mkc "$w/c" named || exit 9
  apply "$w/c"
  wl="$(rows "$APPLY_OUT" WORKLIST artifact-derivations)"; ow="$(rows "$APPLY_OUT" WORKLIST artifact-derivations-owed)"; n="$(owed_rows "$w/c")"
  local named=1; case "$(awk -F'\t' '$1 == "WORKLIST" && $2 == "artifact-derivations" { print $4; exit }' <<<"$APPLY_OUT")" in *"story.md:"*) named=0 ;; esac
  cell j "$([ "$wl" = 1 ] && [ "$ow" = 0 ] && [ "$n" = 1 ] && [ "$named" = 0 ] && echo 0 || echo 1)" "a fence naming a moved path that newly fails draws $wl WORKLIST artifact-derivations row (want 1) naming the key ($named, want 0), $ow -owed row(s) (want 0), and records $n OWED row(s) (want 1)"
}
# u: the role files' placeholder fence (`$ <the exact command>`, refused on both sides) in an IGNORED UNTRACKED carrier is decided by the
# script (NOTE derivation-placeholder-ignored plus one `script` decisions row) when a pull run records decisions; three near-misses stay model
# rows (derivation-unassessable): the same placeholder in a TRACKED file, an ignored file holding a real refused command (curl), and an
# ignored file whose command merely CONTAINS the placeholder. With no pull run every row stays derivation-unassessable.
cell_u() {
  local w="$D/wu" PH='$ <the exact command>' run="$D/wu/run" o1 o2 s_n s_dec near=0 lone=0 f
  mkdir -p "$w" "$run"; mkc "$w/c" nofence || exit 9
  printf '_bmad-output/ign-*.md\n' > "$w/c/.gitignore"
  printf '\n```derived\n%s\n1\n```\n' "$PH" > "$w/c/_bmad-output/trk-ph.md"
  printf '\n```derived\n%s\n1\n```\n' "$PH" > "$w/c/_bmad-output/ign-trk.md"; g "$w/c" add -A; g "$w/c" add -f _bmad-output/ign-trk.md; g "$w/c" commit -qm placeholder || exit 9
  printf '\n```derived\n%s\n1\n```\n' "$PH" > "$w/c/_bmad-output/plain-ph.md"
  printf '\n```derived\n%s\n1\n```\n' "$PH" > "$w/c/_bmad-output/ign-ph.md"
  printf '\n```derived\n$ curl scripts/ai-dlc/stable.sh\n1\n```\n' > "$w/c/_bmad-output/ign-curl.md"
  printf '\n```derived\n%s extra\n1\n```\n' "$PH" > "$w/c/_bmad-output/ign-ph-extra.md"
  cp -R "$w/c" "$w/c2" || exit 9
  AI_DLC_PULL_RUN="$run" apply "$w/c"; o1="$APPLY_OUT"
  apply "$w/c2"; o2="$APPLY_OUT"
  s_n="$(awk -F'\t' '$1 == "NOTE" && $2 == "derivation-placeholder-ignored" && $3 ~ /^_bmad-output\/ign-ph[.]md:[0-9]+$/ && $4 == "base=ALLOWLIST consumer=ALLOWLIST  $ <the exact command>" && NF == 4 { n++ } END { print n + 0 }' <<<"$o1")"
  s_dec="$(awk -F'\t' '$1 == "derivation-placeholder-ignored" && $2 ~ /^_bmad-output\/ign-ph[.]md:[0-9]+$/ && $4 == "script" && $5 == "noop" && NF == 6 { n++ } END { print n + 0 }' "$run/decisions.tsv" 2>/dev/null)"
  cell u "$([ "$s_n" = 1 ] && [ "$s_dec" = 1 ] && [ "$(awk 'END { print NR + 0 }' "$run/decisions.tsv" 2>/dev/null)" = 1 ] && echo 0 || echo 1)" "an ignored untracked placeholder fence under a pull run is ONE NOTE derivation-placeholder-ignored row ($s_n, want 1) and ONE script/noop decisions row ($s_dec, want 1), the only decisions row"
  for f in trk-ph ign-trk plain-ph ign-curl ign-ph-extra; do
    [ "$(awk -F'\t' -v f="_bmad-output/$f.md" '$1 == "NOTE" && $2 == "derivation-unassessable" && index($3, f ":") == 1 && NF == 4 { n++ } END { print n + 0 }' <<<"$o1")" = 1 ] || near=1
  done
  [ "$(rows "$o1" NOTE derivation-placeholder-ignored)" = 1 ] || near=1
  cell u2 "$near" "the near-misses (tracked placeholder, ignored curl, ignored placeholder-plus-text) each stay ONE NOTE derivation-unassessable row under a pull run, and only the ignored placeholder left that kind ($near, want 0)"
  for f in ign-ph trk-ph ign-trk plain-ph ign-curl ign-ph-extra; do
    [ "$(awk -F'\t' -v f="_bmad-output/$f.md" '$1 == "NOTE" && $2 == "derivation-unassessable" && index($3, f ":") == 1 && NF == 4 { n++ } END { print n + 0 }' <<<"$o2")" = 1 ] || lone=1
  done
  [ "$(rows "$o2" NOTE derivation-placeholder-ignored)" = 0 ] || lone=1
  cell u3 "$lone" "with no pull run every one of the four rows stays ONE NOTE derivation-unassessable row and none is script-decided ($lone, want 0)"
}
cell_k() {
  local w="$D/wk" un df
  mkdir -p "$w"; mkc "$w/c" named || exit 9
  rm -f "$w/c/.sprint-id"
  apply "$w/c"
  un="$(rows "$APPLY_OUT" DECISION artifact-derivations-unscoped)"; df="$(rows "$APPLY_OUT" DECISION artifact-derivations-differential)"
  cell k "$([ "$un" = 1 ] && [ "$df" = 0 ] && [ ! -e "$w/c/$REC" ] && echo 0 || echo 1)" "a scope-classifier failure draws $un artifact-derivations-unscoped DECISION row (want 1) and $df -differential refusal row(s) (want 0); the record stays $([ -e "$w/c/$REC" ] && echo present || echo absent) (want absent)"
}
# m: a pull that only adds a line above what a fence reads. The consumer carries the real validator at the installed path (mkc's wrapper
# holds no SHIFTED token, so the differential would leave the fence owed). One distribution, three consumers one fence apart.
cell_m() {
  local w="$D/wm" t v wl nt ls st un sm rk lb sk=_bmad-output/story.md sc="grep -n" sp=scripts/ai-dlc/toy.sh
  mkdir -p "$w"; cp -R "$DIST" "$w/dist" || exit 9
  g "$w/dist" checkout -q --detach "$BASE" || exit 9
  printf '2.0.0\n' > "$w/dist/VERSION"; printf 'pad\nqqalpha\n' > "$w/dist/core/scripts/toy.sh"
  g "$w/dist" add -A; g "$w/dist" commit -qm shift; v="$(g "$w/dist" rev-parse HEAD)"; [ -n "$v" ] && [ "$v" != "$BASE" ] || exit 9
  for t in 1 2 3; do
    mkdir -p "$w/$t"; mkc "$w/$t/c" nofence || exit 9
    cp "$VAL" "$w/$t/c/scripts/ai-dlc/validate-artifact-derivations.sh" || exit 9
    printf '# Story\n\n```derived\n$ grep -n qqalpha scripts/ai-dlc/toy.sh\n1:qqalpha\n```\n' > "$w/$t/c/_bmad-output/story.md"
    case "$t" in
      1) printf '\n```derived\n$ grep -n qqalph scripts/ai-dlc/toy.sh\n1:qqalpha\n```\n\n```derived\n$ grep -n qqalp scripts/ai-dlc/toy.sh\n1:qqalpha\n```\n' >> "$w/$t/c/_bmad-output/story.md" ;;
      2) printf '\n```derived\n$ curl scripts/ai-dlc/toy.sh\n1\n```\n' >> "$w/$t/c/_bmad-output/story.md" ;;
      3) printf '\n```derived\n$ curl scripts/ai-dlc/stable.sh\n1\n```\n' >> "$w/$t/c/_bmad-output/story.md" ;;
    esac
    g "$w/$t/c" add -A; g "$w/$t/c" commit -qm story || exit 9
    APN=$((APN + 1)); APPLY_OUT="$(cd / && export TMPDIR="$D" && apl_mark && inproc_run "$APPLY" apl_main "$w/dist" "$BASE" "$w/$t/c" "$v" 2>/dev/null)"
    wl="$(rows "$APPLY_OUT" WORKLIST artifact-derivations)"; nt="$(rows "$APPLY_OUT" NOTE artifact-derivations-measured)"
    ls="$(awk -F'\t' '$1 == "NOTE" && $2 == "derivation-line-shift" && NF == 4 { n++; d = $4 } END { print n + 0 " naming " d + 0 }' <<<"$APPLY_OUT")"
    un="$(awk -F'\t' '$1 == "WORKLIST" && $2 == "artifact-derivations" && index($4, "refused: _bmad-output/story.md:9.") { n++ } END { print n + 0 }' <<<"$APPLY_OUT")"
    # which fences moved is in the record's SHIFTED rows alone: each must name its fence by file, line and command
    rk="$(awk -F'\t' '$1 == "SHIFTED" { printf "%s[%s %s]", (n++ ? " " : ""), $2, $3 }' "$w/$t/c/$REC" 2>/dev/null)"
    lb="$(LC_ALL=C awk -F'\t' '$1 == "NOTE" && $2 == "derivation-line-shift" { b += length($0) + 1 } END { print b + 0 }' <<<"$APPLY_OUT")"
    st="$(sed -n 's/^commit:[[:space:]]*//p' "$w/$t/c/.claude/.ai-dlc-version")"   # apply.sh stamps a short sha
    case "$v" in "${st:-none}"*) st=moved ;; *) st=held ;; esac
    sm="WORKLIST $wl, NOTE measured $nt, NOTE line-shift $ls, refused key named $un, stamp $st"
    case "$t" in
      1) cell m1 "$([ "$sm" = "WORKLIST 0, NOTE measured 1, NOTE line-shift 1 naming 3, refused key named 0, stamp moved" ] \
           && [ "$rk" = "[$sk:4 $sc qqalpha $sp] [$sk:9 $sc qqalph $sp] [$sk:14 $sc qqalp $sp]" ] && echo 0 || echo 1)" "three shifted fences and nothing broken: ONE line-shift NOTE naming 3, a NOTE that all were measured, no WORKLIST row, the stamp moves, and the record names each fence ($sm; the note is $lb bytes; SHIFTED rows: $rk)" ;;
      2) cell m2 "$([ "$sm" = "WORKLIST 1, NOTE measured 0, NOTE line-shift 1 naming 1, refused key named 1, stamp held" ] && echo 0 || echo 1)" "a refused fence naming the moved path keeps the WORKLIST row and is named in it ($sm)" ;;
      3) cell m3 "$([ "$sm" = "WORKLIST 0, NOTE measured 1, NOTE line-shift 1 naming 1, refused key named 0, stamp moved" ] && echo 0 || echo 1)" "a refused fence naming only an unmoved path keeps the NOTE ($sm)" ;;
    esac
  done
}
# eq: the CLI half of apply.sh's two distinct outcomes -- a refusal (unknown option, exit 2) and a passing pull -- each started ONCE as
# a program (FXCELL=cli-refuse / cli-pass) and compared byte for byte (stdout, stderr, exit) with the in-process answer on the same
# input. The pass world is built once and copied, so both runs start from the same bytes at the same path. With no artifact
# directory the pass reaches no differential and writes no reconcile log name, so its output carries no clock stamp.
cell_eq() {
  local w="$D/weq" ipo r ok=0
  mkdir -p "$w/snap"
  # the pass world carries no artifact directory, so apply.sh makes no differential start (that child has no tagged parent here)
  mkc "$w/c" clean || exit 9; rm -rf "$w/c/_bmad-output" || exit 9; g "$w/c" add -A; g "$w/c" commit -qm noart; cp -R "$w/c" "$w/snap/c" || exit 9
  APN=$((APN + 1)); (cd / && export TMPDIR="$D" && apl_mark && inproc_run "$APPLY" apl_main "$DIST" "$BASE" "$w/c" "$THEIRS") > "$w/ip-pass.out" 2> "$w/ip-pass.err"; echo "$?" > "$w/ip-pass.rc"
  mv "$w/c" "$w/ip-c" && cp -R "$w/snap/c" "$w/c" || exit 9
  (cd / && export TMPDIR="$D" && FXCELL=cli-pass bash "$APPLY" "$DIST" "$BASE" "$w/c" "$THEIRS") > "$w/cl-pass.out" 2> "$w/cl-pass.err"; echo "$?" > "$w/cl-pass.rc"
  APN=$((APN + 1)); (cd / && apl_mark && inproc_run "$APPLY" apl_main --bogus) > "$w/ip-ref.out" 2> "$w/ip-ref.err"; echo "$?" > "$w/ip-ref.rc"
  (cd / && FXCELL=cli-refuse bash "$APPLY" --bogus) > "$w/cl-ref.out" 2> "$w/cl-ref.err"; echo "$?" > "$w/cl-ref.rc"
  for r in pass ref; do
    for ipo in out err rc; do cmp -s "$w/ip-$r.$ipo" "$w/cl-$r.$ipo" || ok=1; done
  done
  # the two outcomes differ, and each is the outcome it names (a refusal exits 2 naming the option; a pass exits 0 with rows)
  [ "$(cat "$w/ip-pass.rc")" = 0 ] && [ "$(cat "$w/ip-ref.rc")" = 2 ] && [ -s "$w/ip-pass.out" ] && ! cmp -s "$w/ip-pass.out" "$w/ip-ref.out" \
    && grep -q 'unknown option: --bogus' "$w/ip-ref.err" || ok=1
  cell eq "$([ "$ok" = 0 ] && echo 0 || echo 1)" "apply.sh as a program answers byte for byte as in process on a passing pull (exit $(cat "$w/cl-pass.rc"), $(wc -c < "$w/cl-pass.out" | tr -d ' ') B stdout) and on a refusal (exit $(cat "$w/cl-ref.rc")), and the two outcomes differ"
}

for grp in $GROUPS_RUN; do
  case "$grp" in
    a) cell_a ;; bd) cell_bd ;; c) cell_c ;; e) cell_e ;; f) cell_f ;; g) cell_g ;; h) cell_h ;; i) cell_i ;; j) cell_j ;; k) cell_k ;; m) cell_m ;; u) cell_u ;; eq) cell_eq ;;
    *) printf 'receipt-bl706: unknown cell group %s\n' "$grp" >&2; exit 9 ;;
  esac
done
printf 'WORLDS %s\n' "$D"
[ "$fails" = 0 ]
