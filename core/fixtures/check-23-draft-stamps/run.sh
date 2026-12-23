#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# check-23-draft-stamps/run.sh -- drive validate-draft-stamps.sh over the project trees seed.sh builds.
#
#   bad-disk    an UNSTAMPED draft in planning-artifacts        -> exit 1, the disk half names it
#   bad-layer   a step-domain extension restating the unstamped
#               Section 0 write path (the real graph consumer's
#               carry-over-evaluation-domain.md shape)          -> exit 1, the layer half names it
#   bad-test-strategy
#               an UNSTAMPED test-strategy.md at the area root,
#               its own H1 naming one sprint                    -> exit 1, the disk half names it
#   good        stamped artifacts + stamped layer               -> exit 0, PASS
#   decoy       a step file naming the STEP `carry-over-evaluation.md`
#               in a routing table, plus the one-shot onboarding
#               artifacts that are deliberately out of scope,
#               plus the STEP file `stories-test-strategy.md`   -> exit 0, PASS
#   bare        an empty directory: neither half has a subject  -> exit 0, PASS WITH SKIPS
#
# The decoy case is the one that decides whether the script is shippable: a naive basename grep flags every step file
# (each step's own filename collides with its artifact's). The validator must anchor on the
# `_bmad-output/planning-artifacts/` path prefix. good and decoy each hold one layer file, and their cells require
# `1 layer file(s) scanned`, so a pass that never read the layer is not a pass.
#
# THE SUBJECT IS ASKED IN PROCESS (vds_main through inproc_run, lib/inproc.sh). It starts as a program only in the three
# cli cells of cells.decl, one per exit code (1, 0, 2), each compared byte for byte (stdout, stderr, exit) with the
# in-process pass on the same input.
#
# Exit: 0 = every assertion holds, 1 = something regressed, 2 = the harness could not run.
set -uo pipefail

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }

SUBJ=""
for cand in \
  "$HERE/../../scripts/validate-draft-stamps.sh" \
  "$HERE/../../../scripts/ai-dlc/validate-draft-stamps.sh"; do
  [ -f "$cand" ] && SUBJ="$cand" && break
done
if [ -z "$SUBJ" ]; then
  echo "SKIP: validate-draft-stamps.sh is not present in this tree yet. Nothing was asserted."
  fx_skip_exit "$HERE"
fi

# THE PRE-WRAP GATE. A consumer can receive this fixture one pull before the wrapped script, and sourcing a pre-wrap
# script would run its whole body here. Neither half of the wrap is a script that predates it: SKIP. Exactly one half is
# a respelled script this fixture cannot drive: FAIL.
vds_def=0; vds_guard=0
grep -qxF 'vds_main() {' "$SUBJ"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $SUBJ (grep exit $_gx)" >&2; exit 2; }
[ "$_gx" -ne 0 ] || vds_def=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SUBJ"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $SUBJ (grep exit $_gx)" >&2; exit 2; }
[ "$_gx" -ne 0 ] || vds_guard=1
case "$vds_def$vds_guard" in
  11) : ;;
  00) echo "SKIP: check-23-draft-stamps: $SUBJ predates the in-process wrap. Nothing was asserted."; fx_skip_exit "$HERE" ;;
  *) bad "$SUBJ carries one half of the in-process wrap (vds_main line: $vds_def, column-0 source guard: $vds_guard) -- a respelled script this fixture cannot drive"
     report_end check-23-draft-stamps ;;
esac
# Printed only past both SKIP gates: a run that asserted nothing reports no input consumed.
echo "HERMETIC-CONSUMED core/scripts/validate-draft-stamps.sh"

. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
# The load sources the subject in THIS shell: a top-level `exit 0` in it would end the fixture green with nothing asserted.
trap 'echo "FIXTURE BROKEN: loading $SUBJ ended the run" >&2; exit 2' EXIT
inproc_load "$SUBJ" || { echo "FIXTURE BROKEN: inproc_load of $SUBJ failed" >&2; exit 2; }
trap - EXIT

TMP="$(mktemp -d)" || { echo "FIXTURE BROKEN: mktemp failed" >&2; exit 2; }
trap 'rm -rf "$TMP"' EXIT
T="$TMP/trees"; R="$TMP/runs"
mkdir -p "$T/bare" "$R" || { echo "FIXTURE BROKEN: mkdir failed" >&2; exit 2; }
# Seeded once and read by every cell: the subject writes nothing, so no cell needs its own copy.
bash "$HERE/seed.sh" "$T" || { echo "FIXTURE BROKEN: seed failed" >&2; exit 2; }

# ip <cell> <project root>: one in-process pass, kept in $R/<cell>.{out,err,rc}. 125, 126 and 127 are the harness's own
# failures, never the subject's answer.
ip() {
  local rc
  inproc_run "$SUBJ" vds_main "$2" > "$R/$1.out" 2> "$R/$1.err"; rc=$?
  echo "$rc" > "$R/$1.rc"
  case "$rc" in
    125|126|127) echo "FIXTURE BROKEN: the in-process pass of $1 did not run (status $rc): $(head -1 "$R/$1.err")" >&2; exit 2 ;;
  esac
}
rc_is() { [ "$(cat "$R/$1.rc")" = "$2" ]; }
said() { grep -qF -- "$2" "$R/$1"; }
show() { printf 'exit %s, stdout [%s], stderr [%s]' "$(cat "$R/$1.rc")" "$(head -2 "$R/$1.out" | tr '\n' '|')" "$(head -2 "$R/$1.err" | tr '\n' '|')"; }
passed() { # <cell>: the verdict line is a PASS that checked all six artifact names and scanned the tree's one layer file
  local l; l="$(tail -1 "$R/$1.out")"
  case "$l" in 'PASS: '*'(6 artifact name(s) checked on disk, 1 layer file(s) scanned)'*) return 0 ;; esac
  return 1
}
DISK='unstamped per-sprint planning artifact on disk'
LAYER='consumer layer declares an UNSTAMPED'

echo "check-23-draft-stamps:"

ip bad-disk "$T/bad-disk"
if rc_is bad-disk 1 && said bad-disk.out "$DISK" && said bad-disk.out '_bmad-output/planning-artifacts/carry-over-evaluation.md'; then
  ok "bad-disk: an unstamped draft on disk is refused by name"
else bad "bad-disk: expected exit 1 naming carry-over-evaluation.md on disk; $(show bad-disk)"; fi

ip bad-layer "$T/bad-layer"
if rc_is bad-layer 1 && said bad-layer.out "$LAYER" && said bad-layer.out 'carry-over-evaluation-domain.md:' && ! said bad-layer.out "$DISK"; then
  ok "bad-layer: a layer restating the unstamped path is refused by the layer half alone"
else bad "bad-layer: expected exit 1 from the layer half alone; $(show bad-layer)"; fi

ip bad-test-strategy "$T/bad-test-strategy"
if rc_is bad-test-strategy 1 && said bad-test-strategy.out "$DISK" && said bad-test-strategy.out '_bmad-output/planning-artifacts/test-strategy.md'; then
  ok "bad-test-strategy: an unstamped test-strategy.md is refused by name"
else bad "bad-test-strategy: expected exit 1 naming test-strategy.md on disk; $(show bad-test-strategy)"; fi

ip good "$T/good"
if rc_is good 0 && passed good; then
  ok "good: stamped artifacts and a stamped layer pass, the layer file scanned"
else bad "good: expected exit 0 and a PASS line with 1 layer file scanned; $(show good)"; fi

ip decoy "$T/decoy"
if rc_is decoy 0 && passed decoy; then
  ok "decoy: step names and out-of-scope artifacts pass, the layer file scanned"
else bad "decoy: expected exit 0 and a PASS line with 1 layer file scanned; $(show decoy)"; fi

ip bare "$T/bare"
if rc_is bare 0 && said bare.out 'PASS WITH SKIPS: ' && said bare.out 'disk(no ' && said bare.out 'layer(no '; then
  ok "bare: a tree with neither half's subject passes and names both skips"
else bad "bare: expected exit 0 and a PASS WITH SKIPS line naming both halves; $(show bare)"; fi

# --- The cli cells (cells.decl): the script as a PROGRAM once per exit code, against the in-process pass on the same input.
# Each also asserts its own exit and a line of output, so two runs that both printed nothing cannot read as equivalent.
twin() { # <program run> <in-process cell>: stdout, stderr and exit, each byte for byte
  cmp -s "$R/$1.out" "$R/$2.out" && cmp -s "$R/$1.err" "$R/$2.err" && cmp -s "$R/$1.rc" "$R/$2.rc"
}
FXCELL=cli-refuse bash "$SUBJ" "$T/bad-disk" > "$R/cli-refuse.out" 2> "$R/cli-refuse.err"; echo "$?" > "$R/cli-refuse.rc"
if twin cli-refuse bad-disk && rc_is cli-refuse 1 && said cli-refuse.out "$DISK"; then
  ok "cli-refuse: the program refuses bad-disk exactly as the in-process pass does (stdout, stderr, exit 1)"
else bad "cli-refuse: program: $(show cli-refuse); in process: $(show bad-disk)"; fi

FXCELL=cli-pass bash "$SUBJ" "$T/good" > "$R/cli-pass.out" 2> "$R/cli-pass.err"; echo "$?" > "$R/cli-pass.rc"
if twin cli-pass good && rc_is cli-pass 0 && passed cli-pass; then
  ok "cli-pass: the program passes good exactly as the in-process pass does (stdout, stderr, exit 0)"
else bad "cli-pass: program: $(show cli-pass); in process: $(show good)"; fi

ip usage "$T/no-such-dir"
FXCELL=cli-usage bash "$SUBJ" "$T/no-such-dir" > "$R/cli-usage.out" 2> "$R/cli-usage.err"; echo "$?" > "$R/cli-usage.rc"
if twin cli-usage usage && rc_is cli-usage 2 && said cli-usage.err 'error: not a directory: '; then
  ok "cli-usage: a root that is no directory is a usage error, exactly as in process (stdout, stderr, exit 2)"
else bad "cli-usage: program: $(show cli-usage); in process: $(show usage)"; fi

cmp -s "$R/cli-refuse.out" "$R/cli-pass.out"; _cx=$?
if [ "$_cx" -eq 1 ]; then
  ok "the refusing and the passing program runs print different output, so the comparisons above can tell them apart"
else bad "the refusing and the passing program runs do not differ (cmp exit $_cx); the comparisons above prove nothing"; fi

echo
report_end check-23-draft-stamps 10
