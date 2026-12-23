#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# layer-extends-grain — the charter's load-bearing `extends:` assertion, proved on the
# axis no fixture varies today: THE SPAN.
#
# THE ASSERTION (charter, fixtures table): a commit changing the hooked file OUTSIDE the
# declared anchor produces NO drift row for the anchored entry. That is what says the
# narrowing is real and not a relabelling.
#
# WHY THIS IS NOT layer-qualifier-grain RESTATED, since that fixture states the same
# sentence in its own header and asserts it in Part 1a. It asserts it by varying the
# ENTRY inside ONE span: three entries, three anchors, three verdicts from a single
# base..theirs. Every verdict there is attributable to something the entry declares, so a
# classifier keyed on anything entry-intrinsic — the id, the basename, merely WHETHER
# `extends:` is present — reproduces its entire result table without reading a section
# body at either ref. The charter's second arm is the one that closes that hole: the SAME
# entry, across a second span in which its OWN anchor moved. Held fixed, an entry cannot
# supply the difference, so the difference has to come from the bytes.
#
# The two runs are a full 2x2 and the two anchored entries SWAP verdicts between them:
#
#                       run 1  BASE..MID        run 2  MID..TIP
#   anchored-alpha      EXTENSION-OK            EXTENSION-ANCHOR-DRIFT
#   anchored-beta       EXTENSION-ANCHOR-DRIFT  EXTENSION-OK
#   unanchored          EXTENSION-HOOK-DRIFT    EXTENSION-HOOK-DRIFT
#
# Row 1 column 1 is the charter's arm. Row 1 column 2 is the same entry once its own
# anchor moves. Row 2 column 2 is the diagonal — a sibling staying quiet in the very run
# where its neighbour reports, which is what separates narrowing from silencing. Row 3 is
# the liveness witness: every EXTENSION-OK above is an ABSENCE of a drift row, and a
# classifier that had stopped emitting would satisfy all of them, so one entry has to
# report in both runs for any of it to mean anything.
#
# Usage: run.sh [path-to-layer-drift.sh] [path-to-validate-layer-entries.sh]
# Exit:  0 = every assertion holds, 1 = something regressed, 2 = fixture broken.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"

# TWO LAYOUTS. install.sh splits what shares a parent here: core/fixtures/ becomes
# tests/fixtures/ and core/scripts/ becomes scripts/ai-dlc/. Every candidate is rooted at
# this file's own location and both layouts are named — I33 fails the build on a fixture
# that reaches a core subtree by walking up from a path some other resolver produced.
pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
DRIFT="$(pick "${1:-}" "$HERE/../../skills/ai-dlc-update/reconcile/layer-drift.sh" \
                       "$HERE/../../../.claude/skills/ai-dlc-update/reconcile/layer-drift.sh" \
                       "$HERE/../../../core/skills/ai-dlc-update/reconcile/layer-drift.sh")"
LINTER="$(pick "${2:-}" "$HERE/../../scripts/validate-layer-entries.sh" \
                        "$HERE/../../../scripts/ai-dlc/validate-layer-entries.sh" \
                        "$HERE/../../../core/scripts/validate-layer-entries.sh")"
[ -n "$DRIFT" ]  || { echo "FIXTURE ERROR: cannot locate layer-drift.sh from $HERE" >&2; exit 2; }
[ -n "$LINTER" ] || { echo "FIXTURE ERROR: cannot locate validate-layer-entries.sh from $HERE" >&2; exit 2; }
case "$DRIFT" in /*) ;; *) DRIFT="$(cd "$(dirname "$DRIFT")" && pwd)/${DRIFT##*/}" ;; esac

# IN PROCESS (BL-878). The validator is SOURCED ONCE into this shell (its guard returns after defining vle_main), and
# its one drive calls vle_main inside a subshell, so its `exit`, `set -u`, EXIT trap and function definitions stay
# there. It starts as a program only in the cli cell (cells.decl). A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a subject
# with neither its `vle_main() {` line nor the column-0 source guard predates the wrap and reads SKIP through
# fx_skip_exit (exit 0 on a consumer, FIXTURE BROKEN in the distribution; never an ok); exactly one half is a
# respelled subject and FAILs; a subject grep cannot READ (exit 2) is FIXTURE ERROR.
# The classifier is asked in process too: ld_eng runs ld_main through lib/inproc.sh's inproc_run, which sources
# layer-drift.sh inside a subshell made to look like a fresh `bash layer-drift.sh`. It has the same gate and never
# starts as a program here: layer-title-join owns its cli equivalence cells.
wrap_gate() { # wrap_gate <file> <entry> -> 0 wrapped, 3 predates the wrap, 1 one half only (FAIL printed), 2 unreadable
  local d g
  grep -q "^$2() {\$" "$1"; d=$?
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; g=$?
  if [ "$d" -gt 1 ] || [ "$g" -gt 1 ]; then
    echo "FIXTURE ERROR: cannot read $1 (grep exit $d/$g), so the in-process wrap cannot be judged; nothing was asserted" >&2
    return 2
  fi
  [ "$d$g" = 00 ] && return 0
  [ "$d$g" = 11 ] && return 3
  if [ "$d" = 1 ]; then echo "  FAIL  $1 carries the column-0 source guard but no \`$2() {\` line -- a respelled subject this fixture cannot drive"
  else echo "  FAIL  $1 defines \`$2() {\` but carries no column-0 source guard -- a respelled subject; sourcing it would run $2 in this shell"; fi
  return 1
}
wrap_gate "$LINTER" vle_main; g_vle=$?
[ "$g_vle" = 2 ] && exit 2
[ "$g_vle" = 1 ] && { echo "layer-extends-grain: 1 FAILED"; exit 1; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
[ "$g_vle" = 3 ] && { echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE"; }
wrap_gate "$DRIFT" ld_main; g_ld=$?
[ "$g_ld" = 2 ] && exit 2
[ "$g_ld" = 1 ] && { echo "layer-extends-grain: 1 FAILED"; exit 1; }
[ "$g_ld" = 3 ] && { echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE"; }
echo "HERMETIC-CONSUMED core/scripts/validate-layer-entries.sh"
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/layer-drift.sh"
[ -f "$(dirname "$LINTER")/artifact-path-config.sh" ] && echo "HERMETIC-CONSUMED core/scripts/artifact-path-config.sh"

ROOT="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$ROOT"' EXIT
DIST="$ROOT/dist"; CONS="$ROOT/consumer"
CP="core/skills/ai-dlc/steps/demo.md"
BASE="$(git -C "$DIST" rev-parse --short HEAD~2)"
MID="$(git -C "$DIST" rev-parse --short HEAD~1)"
TIP="$(git -C "$DIST" rev-parse --short HEAD)"

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: lib/mutant.sh not found" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }
# THE MEMO. A program run sources lib.sh at BASH_SUBSHELL 0 and builds a private memo; a subshell does not, so ld_eng
# hands each run a FRESH memo of its own.
ld_eng() { # <engine> [args...] -> what `bash <engine> [args...]` prints and exits with, in process
  local _e="$1" _m _rc; shift
  _m="$(mktemp -d "${TMPDIR:-/tmp}/reconcile-memo.XXXXXX")" || return 125
  AI_DLC_RECONCILE_MEMO="$_m" inproc_run "$_e" ld_main "$@"; _rc=$?
  rm -rf "$_m"
  return "$_rc"
}
fx_inproc "$LINTER"
. "$LINTER" || { echo "FIXTURE ERROR: sourcing $LINTER failed" >&2; exit 2; }
declare -F vle_main > /dev/null || { echo "FIXTURE ERROR: sourcing $LINTER defined no vle_main" >&2; exit 2; }

# EXPECTED_ASSERTIONS is not bookkeeping: counting what actually ran is what stops an arm that
# silently did not execute from reading as a short green run. The count has to be a literal
# here rather than derived from the assertions, or it disappears with them.
# 8 premises (2 span-changed + 6 section-identity) + 9 shipped arms + 1 textconv arm + 1 lint.
EXPECTED_ASSERTIONS=20

echo "layer-extends-grain:"

# vector <drift-script> <base> <theirs> -> "alpha=<status> beta=<status> unanchored=<status>"
# A cell with no row reads as `-`, and a cell with two reads as both joined by `+`, so a
# classifier that emitted nothing and one that emitted twice are both distinguishable from
# the expected vector rather than collapsing into it.
vector() {
  local out cell v=""
  out="$(ld_eng "$1" "$DIST" "$2" "$3" "$CONS" 2>&1)"
  for e in anchored-alpha anchored-beta multi unanchored; do
    cell="$(printf '%s\n' "$out" | awk -v e="/$e.md" -F'\t' 'index($2, e) {print $1}' \
            | grep '^EXTENSION-' | sort -u | paste -sd+ -)"
    v="$v${v:+ }${e#anchored-}=${cell:--}"
  done
  printf '%s' "$v"
}

V1="$(vector "$DRIFT" "$BASE" "$MID")"
V2="$(vector "$DRIFT" "$MID" "$TIP")"

WANT1='alpha=EXTENSION-OK beta=EXTENSION-ANCHOR-DRIFT multi=EXTENSION-ANCHOR-DRIFT unanchored=EXTENSION-HOOK-DRIFT'
WANT2='alpha=EXTENSION-ANCHOR-DRIFT beta=EXTENSION-OK multi=EXTENSION-OK unanchored=EXTENSION-HOOK-DRIFT'

# --- Part 0: the seed is two real spans, measured WITHOUT the code under test ----------
# The claims "the file moved" and "this section did not" are the fixture's own premises.
# Reading them back through lib.sh's section_of would make the premise and the conclusion
# the same measurement: a resolver that returned the empty string for everything would
# report every section unchanged AND make every anchored entry report EXTENSION-OK, and
# this fixture would call that a pass. So the sections are extracted here by an
# independent awk that shares no code with the classifier.
sect() { # sect <ref> <heading-text>
  git -C "$DIST" show "$1:$CP" 2>/dev/null \
    | awk -v h="## $2" 'index($0,h)==1 {f=1; next} f && /^## / {exit} f {print}'
}
premise() { # premise <label> <same|differ> <ref-a> <ref-b> <heading> <why>
  local want="$2" a b
  a="$(sect "$3" "$5")"; b="$(sect "$4" "$5")"
  [ -n "$a" ] && [ -n "$b" ] || { bad "$1 — the independent extractor read an EMPTY '$5' at $3 or $4, so this premise is unmeasured and every verdict below rests on it"; return; }
  if [ "$a" = "$b" ]; then
    [ "$want" = same ] && ok "$1" || bad "$1 — '$5' is byte-identical $3..$4 but the seed needs it to MOVE. $6"
  else
    [ "$want" = differ ] && ok "$1" || bad "$1 — '$5' changed $3..$4 but the seed needs it byte-identical. $6"
  fi
}
for span in "$BASE $MID run1" "$MID $TIP run2"; do
  set -- $span
  if git -C "$DIST" diff --quiet "$1" "$2" -- "$CP"; then
    bad "$3: the hooked file does not change $1..$2 at all — 'the anchored entry went quiet' would be trivially true and would hold against a classifier that had stopped running"
  else
    ok "$3: the hooked file really does change $1..$2 (so silence has to be earned)"
  fi
done
premise "run1 premise: '#Alpha gate' is byte-identical while the file moves" same   "$BASE" "$MID" "Alpha gate"  "This is THE charter arm; if it moved, the arm proves nothing."
premise "run1 premise: '#Beta review' is what moved"                        differ "$BASE" "$MID" "Beta review" "Without it the run-1 file change is not attributable."
premise "run2 premise: '#Alpha gate' is what moved"                         differ "$MID" "$TIP" "Alpha gate"   "This is the same-entry-second-span arm."
premise "run2 premise: '#Beta review' is byte-identical while the file moves" same "$MID" "$TIP" "Beta review"  "This is the diagonal."
premise "run1 premise: '#Gamma notes' is byte-identical" same "$BASE" "$MID" "Gamma notes" "multi declares it FIRST; if it moved, multi's run-1 drift would be attributable to the first span and the every-span arm would prove nothing."
premise "run2 premise: '#Gamma notes' is byte-identical" same "$MID" "$TIP" "Gamma notes" "multi's run-2 OK rests on both of its spans holding still."

# --- Part 1: the shipped verdicts, per arm --------------------------------------------
# Asserted per arm rather than as a vector so a regression names the arm it broke.
arm() { # arm <label> <vector> <key=status> <why>
  case " $2 " in *" $3 "*) ok "$1" ;;
    *) bad "$1 — got '${2}', wanted '$3'. $4" ;; esac
}
arm "run1  anchor OUTSIDE the change: EXTENSION-OK" "$V1" "alpha=EXTENSION-OK" \
  "anchored-alpha declares '#Alpha gate', which Part 0 measured byte-identical across this span while the file itself moved. A drift row here means the anchor is not being read and this is file grain wearing a new name."
arm "run1  anchor AT the change: EXTENSION-ANCHOR-DRIFT" "$V1" "beta=EXTENSION-ANCHOR-DRIFT" \
  "anchored-beta's declared span is the one body this span rewrites. A quiet row here is the narrowing swallowing a real change."
arm "run2  THE SAME ENTRY, span where its OWN anchor moved: EXTENSION-ANCHOR-DRIFT" "$V2" "alpha=EXTENSION-ANCHOR-DRIFT" \
  "anchored-alpha is byte-identical to the entry that went quiet in run 1 — same file, same frontmatter, same anchor. Only the span changed. If it stays quiet here, the run-1 silence was a property of the entry rather than of the bytes, and the narrowing is a relabelling."
arm "run2  THE DIAGONAL: sibling anchored elsewhere stays EXTENSION-OK in that same run" "$V2" "beta=EXTENSION-OK" \
  "anchored-beta must be quiet in the run where anchored-alpha reports, and loud in the run where it does not. One entry reporting proves the classifier can speak; this pair inverting in the same runs is what proves it is speaking about the declared span."
arm "run1  SEVERAL SPANS: the entry whose SECOND declared span moved reports EXTENSION-ANCHOR-DRIFT" "$V1" "multi=EXTENSION-ANCHOR-DRIFT" \
  "multi declares '#Gamma notes, #Beta review' and only Beta moved. A quiet row here is a classifier watching the first declared span and letting the others move in silence."
arm "run2  SEVERAL SPANS: neither declared span moved, so EXTENSION-OK while the file moves" "$V2" "multi=EXTENSION-OK" \
  "Alpha moved in this span and multi declares neither Alpha nor the whole file. A drift row here means several anchors fell back to file grain."
R1="$(ld_eng "$DRIFT" "$DIST" "$BASE" "$MID" "$CONS" 2>&1 | awk -F'\t' 'index($2, "/multi.md")')"
if grep -Fq "'Beta review'" <<<"$R1" && ! grep -Fq "'Gamma notes'" <<<"$R1"; then
  ok "run1  the multi-span drift row NAMES the span that moved ('Beta review') and not the one that did not"
else
  bad "run1  the multi-span drift row does not name exactly the moved span — a row that cannot say which of several spans moved re-introduces the file-grain report. Row: $R1"
fi
arm "run1  liveness: an entry declaring no anchor keeps file grain" "$V1" "unanchored=EXTENSION-HOOK-DRIFT" \
  "the narrowing must not reach entries that never asked for it, and without a row in this run every EXTENSION-OK above is satisfied by a classifier that emitted nothing."
arm "run2  liveness: an entry declaring no anchor keeps file grain" "$V2" "unanchored=EXTENSION-HOOK-DRIFT" \
  "same, for the second span."

# BL-704: the hooked-file change test must read BYTES. A textconv driver that maps both
# versions of the hooked file to one text makes a plain `git diff --quiet` call the file
# unchanged, and every entry would then report EXTENSION-OK while the file moved. The
# driver is seeded into a COPY of dist, and the liveness premise (plain diff says "same",
# --no-textconv says "differ") is measured first so the arm cannot pass on a dead driver.
TCD="$ROOT/dist-textconv"; cp -R "$DIST" "$TCD"
git -C "$TCD" config diff.same.textconv 'sh -c "echo same" --'
mkdir -p "$TCD/.git/info"; echo '* diff=same' > "$TCD/.git/info/attributes"
tc_plain=0; git -C "$TCD" diff --quiet "$BASE" "$MID" -- "$CP" 2>/dev/null || tc_plain=$?
tc_raw=0;   git -C "$TCD" diff --quiet --no-textconv "$BASE" "$MID" -- "$CP" 2>/dev/null || tc_raw=$?
TCV="$(ld_eng "$DRIFT" "$TCD" "$BASE" "$MID" "$CONS" 2>&1 | awk -F'\t' 'index($2, "/unanchored.md") {print $1}' | grep '^EXTENSION-' | sort -u | paste -sd+ -)"
if [ "$tc_plain" -ne 0 ] || [ "$tc_raw" -ne 1 ]; then
  bad "run1  textconv premise: the seeded driver is not live (plain diff rc=$tc_plain, --no-textconv rc=$tc_raw; wanted 0 and 1), so the arm below would pass on a driver that does nothing"
elif [ "$TCV" = "EXTENSION-HOOK-DRIFT" ]; then
  ok "run1  textconv: a driver mapping two different hooked-file blobs to one text still reports EXTENSION-HOOK-DRIFT (the change test reads bytes)"
else
  bad "run1  textconv: got '${TCV:--}', wanted EXTENSION-HOOK-DRIFT — the change test followed the textconv driver and read two different blobs as unchanged"
fi

# --- Part 2: the seeded entries are ones a consumer could actually author --------------
# E11 rejects several `extends:` spellings. If the seed's entries were among them, the
# whole table above would be describing classifier behaviour on input the authoring linter
# forbids — green here, unreachable in any real consumer.
LINT_OUT="$( ( fx_inproc "$LINTER"; vle_main "$CONS" ) 2>&1)"
if grep -q '^ERROR' <<<"$LINT_OUT"; then
  bad "the seeded consumer draws authoring errors, so every verdict above is measured on entries no consumer could ship:
$(printf '%s' "$LINT_OUT" | grep '^ERROR' | sed 's/^/        /')"
else
  ok "the seeded consumer lints clean, so the classified entries are authorable"
fi

# THE CLI CELL (cells.decl): the validator run as a PROGRAM once, for the one CLI outcome this fixture reads (exit 0 on
# the seeded consumer), compared byte for byte with an in-process call on the same input: stdout, stderr and exit.
EQ="$ROOT/eq"; mkdir -p "$EQ" || exit 2
( fx_inproc "$LINTER"; vle_main "$CONS" ) > "$EQ/ip.out" 2> "$EQ/ip.err"; echo "$?" > "$EQ/ip.rc"
FXCELL=cli-pass bash "$LINTER" "$CONS" > "$EQ/cl.out" 2> "$EQ/cl.err"; echo "$?" > "$EQ/cl.rc"
if cmp -s "$EQ/ip.out" "$EQ/cl.out" && cmp -s "$EQ/ip.err" "$EQ/cl.err" && cmp -s "$EQ/ip.rc" "$EQ/cl.rc" \
   && [ "$(cat "$EQ/cl.rc")" = 0 ] && grep -q '^LAYER_CONFORMANCE v1 .* errors=0 ' "$EQ/cl.out"; then
  ok "cli-pass: the program passes the seeded consumer exactly as the in-process call does (stdout, stderr, exit 0)"
else
  bad "cli-pass: the program and the in-process call differ, or the outcome is not exit 0 with errors=0: in-process rc=$(cat "$EQ/ip.rc") program rc=$(cat "$EQ/cl.rc")"
fi

echo
report_end layer-extends-grain "$EXPECTED_ASSERTIONS"
