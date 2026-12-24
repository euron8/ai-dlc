#!/usr/bin/env bash
# fixture-inprocess -- drive the REAL scripts/validate-fixture-inprocess.sh (BL-879's static half) against seeded probe
# projects.
#
# THE SUBJECT is the shipping validator, copied byte-identical (cmp -s) with the two siblings it calls -- the judge
# scripts/validate-fixture-invocations.sh (its --static-join, --b2-census and --cells-parse) and
# scripts/validate-fixture-hygiene.sh (the ONE shared m4, extracted between its M4 markers) -- into each probe
# project, which carries VERSION so the validator's root walk resolves to the PROBE. Every verdict is read off the
# validator's output; nothing here re-implements a rule. The dynamic arms (C1-C3, the stale row) are the judge's and
# are scored by fixture-invocation-budget, through the real runner.
#
# THE WORLDS, each built once:
#   dirty   fnew starts g.sh once with no cells.decl (R), fwhy declares an e2e cell with an empty why= (C4), fguard
#           declares a cli cell on a subject whose only guard is a DATA STRING (C5); fok (one guarded cli cell) and
#           fzero (no start, no cells.decl) are the near-misses beside them. No allowlist. Three in-process loaders for
#           arm W's operand count: fwcli loads a `_main` subject and a `_cli` one behind one gate, fwif a `_main` one and
#           one with the `if`-form guard behind one gate; fwok, the near-miss, loads all three behind three gates plus a
#           fourth subject with an indented guard, which is not wrapped and owes none.
#   clean   the same eight, fixed: fnew gains its cell, fwhy its reason, fguard's subject a column-0 guard statement,
#           fwcli and fwif their second gate.
#   listed  clean plus an allowlist with one well-formed row naming fok (`--complete` must refuse it).
# THE ARMS, each one read of a validator run:
#   DR  dirty, gate          rc 1, `FAIL  R fnew: core/scripts/g.sh declares 1 start(s) against 0 cell(s)`
#   D4  dirty, gate          rc 1, the C4 line naming fwhy:1
#   D5  dirty, gate          rc 1, the C5 line naming fguard's data-string subject
#   WC  dirty, gate          rc 1, the arm W line naming fwcli's 2 wrapped subjects against 1 source-guard grep
#   WI  dirty, gate          rc 1, the same line naming fwif
#   DQ  dirty, gate          the near-misses fok, fzero and fwok carry no finding, and arm W read the 3 loaders
#   C   clean, gate          rc 0 and the OK line (a run that scanned nothing cannot print it)
#   N   clean, gate          the scanned count is the probe's own (8 fixtures), so the root walk resolved to the probe
#   DV  dirty, --derive      writes exactly fguard, fnew and fwhy as rows, the same bytes on a second run
#   K   listed, --complete   rc 1, `INCOMPLETE  1 allowlist row(s) remain`
#   DG  both pre-push hooks: the READSET_VS span, extracted and sourced the way core/scripts/hermetic-run.sh does it,
#       gives a listed fixture's digest input `#inproc listed <its cells.decl sha256>` and an unlisted one's
#       `#inproc unlisted none` (dg_drive, in process, no bash start)
#   DS  the same span extracts with readset_vs_store, readset_vs_input and readset_vs_inproc defined
#
# THE IN-PROCESS CELLS: every validator run is an in-process pass (drive -> inproc_run <probe copy> vip_main), logged as a
# pass of the shipping subject; the judge starts it makes are direct children of the pass's `#inproc` marker and are
# covered by one nested row. This fixture's cells.decl declares one cli twin per distinct CLI outcome (gate rc 1, gate
# rc 0, --complete rc 1, --derive rc 0), each compared byte for byte with the in-process answer on the same world.
#
# Usage: run.sh     Exit: 0 pass, 1 FAIL, 2 FIXTURE BROKEN.
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "fixture-inprocess: FIXTURE BROKEN: core/fixtures/lib/preamble.sh is absent" >&2; exit 2; }
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT=""; d="$HERE"
while [ -n "$d" ] && [ "$d" != / ]; do
  [ -f "$d/scripts/validate-fixture-inprocess.sh" ] && [ -f "$d/scripts/validate-fixture-invocations.sh" ] && { ROOT="$d"; break; }
  d="$(dirname "$d")"
done
[ -n "$ROOT" ] || { echo "FIXTURE ERROR: no scripts/validate-fixture-inprocess.sh walking up from $HERE" >&2; exit 2; }
VREL=scripts/validate-fixture-inprocess.sh; JREL=scripts/validate-fixture-invocations.sh; HREL=scripts/validate-fixture-hygiene.sh
for p in "$VREL" "$JREL" "$HREL"; do [ -f "$ROOT/$p" ] || { echo "FIXTURE BROKEN: $p is absent under $ROOT" >&2; exit 2; }; done

WORK="$(mktemp -d)" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd -P)"
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: lib/mutant.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }

# --- the worlds -----------------------------------------------------------------------------------------------------
mkf() { # <world> <fixture> <invocations rows |-joined> <cells rows |-joined, or ->
  local f="$1/core/fixtures/$2"
  mkdir -p "$f" && printf ':\n' > "$f/run.sh" || return 1
  printf '!core/scripts/g.sh\n!core/scripts/d.sh\n' > "$f/inputs.decl"
  printf '%s\n' "$3" | tr '|' '\n' > "$f/invocations.decl"
  [ "$4" = - ] || printf '%s\n' "$4" | tr '|' '\n' > "$f/cells.decl"
}
# mkw <world> <fixture> <gated subjects> <loaded subjects>: an in-process loader with one pre-wrap gate per gated subject. A
# subject is spelled as its entry name, <file>_main or <file>_cli.
mkw() {
  local f="$1/core/fixtures/$2" s
  mkdir -p "$f" && : > "$f/run.sh" && printf '1 *\n' > "$f/invocations.decl" && : > "$f/inputs.decl" || return 1
  for s in $3; do
    printf 'grep -qxF %s core/scripts/%s.sh && grep -qF "%s" core/scripts/%s.sh || exit 1\n' \
      "'[ \"\${BASH_SOURCE[0]}\" = \"\$0\" ] || return 0'" "${s%_*}" "$s() {" "${s%_*}" >> "$f/run.sh"
  done
  for s in $4; do
    printf 'inproc_%s core/scripts/%s.sh %s\n' run "${s%_*}" "$s" >> "$f/run.sh"
    printf '!core/scripts/%s.sh\n' "${s%_*}" >> "$f/inputs.decl"
    printf '0 core/scripts/%s.sh\n1 inproc:core/scripts/%s.sh\n' "${s%_*}" "${s%_*}" >> "$f/invocations.decl"
  done
}
mk_world() { # <dir> <dirty|clean|listed>
  local w="$1"
  mkdir -p "$w/scripts" "$w/core/scripts" && : > "$w/VERSION" && cp -p "$ROOT/$VREL" "$ROOT/$JREL" "$ROOT/$HREL" "$w/scripts/" || return 1
  cmp -s "$ROOT/$VREL" "$w/$VREL" && cmp -s "$ROOT/$JREL" "$w/$JREL" || return 1
  printf '#!/usr/bin/env bash\n[ "${BASH_SOURCE[0]}" = "$0" ] || return 0\n:\n' > "$w/core/scripts/g.sh"
  if [ "$2" = dirty ]; then printf '#!/usr/bin/env bash\necho "[ \\"${BASH_SOURCE[0]}\\" = \\"$0\\" ] || return 0"\n' > "$w/core/scripts/d.sh"
  else printf '#!/usr/bin/env bash\nif [ "${BASH_SOURCE[0]}" = "$0" ]; then\n  :\nfi\n' > "$w/core/scripts/d.sh"; fi
  mkf "$w" fok '2 *|1 core/scripts/g.sh|0 core/scripts/d.sh' 'cli core/scripts/g.sh a' || return 1
  mkf "$w" fzero '1 *|0 core/scripts/g.sh|0 core/scripts/d.sh' - || return 1
  mkf "$w" fguard '2 *|0 core/scripts/g.sh|1 core/scripts/d.sh' 'cli core/scripts/d.sh a' || return 1
  if [ "$2" = dirty ]; then
    mkf "$w" fnew '2 *|1 core/scripts/g.sh|0 core/scripts/d.sh' - || return 1
    mkf "$w" fwhy '2 *|1 core/scripts/g.sh|0 core/scripts/d.sh' 'e2e core/scripts/g.sh a why=' || return 1
  else
    mkf "$w" fnew '2 *|1 core/scripts/g.sh|0 core/scripts/d.sh' 'cli core/scripts/g.sh a' || return 1
    mkf "$w" fwhy '2 *|1 core/scripts/g.sh|0 core/scripts/d.sh' 'e2e core/scripts/g.sh a why=the wiring' || return 1
  fi
  printf '#!/usr/bin/env bash\nwm_main() {\n  :\n}\n[ "${BASH_SOURCE[0]}" = "$0" ] || return 0\nwm_main "$@"\n' > "$w/core/scripts/wm.sh"
  printf '#!/usr/bin/env bash\nwc_cli() {\n  :\n}\n[ "${BASH_SOURCE[0]}" = "$0" ] || return 0\nwc_cli "$@"\n' > "$w/core/scripts/wc.sh"
  printf '#!/usr/bin/env bash\nwi_main() {\n  :\n}\nif [ "${BASH_SOURCE[0]}" = "$0" ]; then\n  wi_main "$@"\nfi\n' > "$w/core/scripts/wi.sh"
  printf '#!/usr/bin/env bash\nwn_cli() {\n  if [ "${BASH_SOURCE[0]}" = "$0" ]; then\n    :\n  fi\n}\n' > "$w/core/scripts/wn.sh"
  mkw "$w" fwok 'wm_main wc_cli wi_main' 'wm_main wc_cli wi_main wn_cli' || return 1
  if [ "$2" = dirty ]; then mkw "$w" fwcli wm_main 'wm_main wc_cli' && mkw "$w" fwif wm_main 'wm_main wi_main' || return 1
  else mkw "$w" fwcli 'wm_main wc_cli' 'wm_main wc_cli' && mkw "$w" fwif 'wm_main wi_main' 'wm_main wi_main' || return 1; fi
  [ "$2" = listed ] && printf '# probe\nfok\tseeded\n' > "$w/scripts/fixture-inprocess-allowlist.txt"
  return 0
}
mk_world "$WORK/w-dirty" dirty && mk_world "$WORK/w-clean" clean && mk_world "$WORK/w-listed" listed \
  || { echo "FIXTURE BROKEN: could not build the probe worlds byte-identical" >&2; exit 2; }

# --- THE #inproc DIGEST ROW (arms DG, DS), read through each hook's READSET_VS span ----------------------------------
# dg_drive <hooks dir> <seed root>: for each of the two hooks, the span is extracted as core/scripts/hermetic-run.sh does
# it (the sed span, then the `^readset_vs_store() ` guard), and readset_vs_input is driven over a LISTED fixture with a
# cells.decl and an UNLISTED one with none. IN PROCESS: inproc_run sources the span in a subshell stripped of this file's
# functions and unexported variables, so a definition the span lacks is absent, and logs each pass under the hook the span
# was cut from. `set -u` heads the cut file because inproc_run clears the options.
# Prints `DS ok <hook>` when the span extracts with readset_vs_store and readset_vs_input defined,
# and `DG ok <hook>` when both digest inputs carry their exact `#inproc` row.
dg_drive() {
  local H="$1" S="$2" h sha gl gu
  sha="$(shasum -a 256 < "$S/core/fixtures/vl/cells.decl" | cut -d' ' -f1)"
  : > "$S/rows"
  for h in .githooks/pre-push core/git-hooks/pre-push; do
    { echo 'set -u'; sed -n '/^# READSET_VS_BEGIN$/,/^# READSET_VS_END$/p' "$H/$h"; } > "$S/vs.sh"
    grep -q '^readset_vs_store() ' "$S/vs.sh" || { echo "DS BAD $h no span"; continue; }
    INPROC_LOADED="$ROOT/$h" inproc_run "$S/vs.sh" declare -F readset_vs_input readset_vs_inproc > /dev/null 2>&1 && echo "DS ok $h" || echo "DS BAD $h"
    gl="$(INPROC_LOADED="$ROOT/$h" inproc_run "$S/vs.sh" readset_vs_input vl "a b" "$S/rows" "$S" | grep '^#inproc ')"
    gu="$(INPROC_LOADED="$ROOT/$h" inproc_run "$S/vs.sh" readset_vs_input vu "a b" "$S/rows" "$S" | grep '^#inproc ')"
    if [ "$gl" = "#inproc listed $sha" ] && [ "$gu" = "#inproc unlisted none" ]; then echo "DG ok $h"; else echo "DG BAD $h [$gl] [$gu]"; fi
  done
}
DGS="$WORK/dg-seed"; mkdir -p "$DGS/scripts" "$DGS/core/fixtures/vl" "$DGS/core/fixtures/vu" \
  && printf 'cli core/scripts/g.sh a\n' > "$DGS/core/fixtures/vl/cells.decl" \
  && printf '# probe\nvl\tseeded\n' > "$DGS/scripts/fixture-inprocess-allowlist.txt" \
  || { echo "FIXTURE BROKEN: could not seed the digest-row world" >&2; exit 2; }
DGH="$WORK/dg-hooks"
for h in .githooks/pre-push core/git-hooks/pre-push; do
  mkdir -p "$DGH/${h%/*}" && cp -p "$ROOT/$h" "$DGH/$h" && cmp -s "$ROOT/$h" "$DGH/$h" \
    || { echo "FIXTURE BROKEN: could not copy $h byte-identical" >&2; exit 2; }
done

# --- one drive per cell ---------------------------------------------------------------------------------------------
# drive <tag> <world dir> [mode]: the validator once, in process. The probe world's byte-identical copy is handed to
# inproc_run, which sources it in a fresh-bash subshell (its root walk resolves to the PROBE) and calls vip_main there; the
# `#inproc` parent marker is appended first (one id per drive, <tag>), so the judge starts the validator makes are
# direct untagged children of a real marker.
drive() {
  ( cd "$2" && unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE \
      && { [ -z "${FXCOUNT_LOG:-}" ] || { printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$1" "${FXCOUNT_PARENT:-}" "$2/$VREL" 2> /dev/null >> "$FXCOUNT_LOG" || :; export FXCOUNT_PARENT="i$$.$1"; }; } \
      && INPROC_LOADED="$ROOT/$VREL" inproc_run "$2/scripts/validate-fixture-inprocess.sh" vip_main ${3:+"$3"} ) > "$WORK/c.$1.out" 2> "$WORK/c.$1.err"
  echo $? > "$WORK/c.$1.rc"
}
# cli_cell <id> <world dir> <in-process tag> <want rc> <want line> [mode]: the validator as a PROGRAM once per distinct
# CLI outcome (cells.decl), its stdout, stderr and exit compared byte for byte with the in-process answer already
# recorded for <tag> on the same world. The cell also asserts its own exit code and a line of output, so two runs that
# both printed nothing cannot read as equivalent.
cli_cell() {
  local id="$1" w="$2" t="$3" rc="$4" line="$5"; shift 5
  ( cd "$w" && unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE && FXCELL="$id" bash "$w/$VREL" ${1:+"$1"} ) > "$WORK/k.$id.out" 2> "$WORK/k.$id.err"
  echo $? > "$WORK/k.$id.rc"
  cmp -s "$WORK/c.$t.out" "$WORK/k.$id.out" && cmp -s "$WORK/c.$t.err" "$WORK/k.$id.err" && cmp -s "$WORK/c.$t.rc" "$WORK/k.$id.rc" \
    && [ "$(cat "$WORK/k.$id.rc")" = "$rc" ] && grep -qF -- "$line" "$WORK/k.$id.out" "$WORK/k.$id.err"
}
has()  { grep -qF -- "$2" "$WORK/c.$1.out" "$WORK/c.$1.err"; }
rcis() { [ "$(cat "$WORK/c.$1.rc" 2>/dev/null)" = "$2" ]; }
rows() { awk -F'\t' '$0 !~ /^[[:space:]]*(#|$)/ { print $1 }' "$1" 2>/dev/null | tr '\n' ' '; }
verdict() { # <arm> <tag> [<world dir> for DV]
  local t="$2"
  case "$1" in
    DR) rcis "$t" 1 && has "$t" '  FAIL  R fnew: core/scripts/g.sh declares 1 start(s) against 0 cell(s)' ;;
    D4) rcis "$t" 1 && has "$t" '  FAIL  C4 fwhy:1: an empty why= on an e2e row' ;;
    D5) rcis "$t" 1 && has "$t" '  FAIL  C5 fguard:1: cli subject core/scripts/d.sh carries no column-0 BASH_SOURCE source guard statement' ;;
    WC) rcis "$t" 1 && has "$t" '  FAIL  W core/fixtures/fwcli/run.sh: 2 wrapped subject(s) with an inproc: row, 1 source-guard grep(s)' ;;
    WI) rcis "$t" 1 && has "$t" '  FAIL  W core/fixtures/fwif/run.sh: 2 wrapped subject(s) with an inproc: row, 1 source-guard grep(s)' ;;
    DQ) rcis "$t" 1 && has "$t" '8 fixture(s) scanned' && has "$t" 'arm W scanned 8 shipping run.sh, 3 in-process loader(s)' \
          && ! grep -qE 'FAIL  ([A-Z0-9]+ (fok|fzero|fwok)[:]|W core/fixtures/fwok/)' "$WORK/c.$t.out" ;;
    C)  rcis "$t" 0 && has "$t" 'OK: validate-fixture-inprocess -- 8 fixture(s) scanned' ;;
    N)  rcis "$t" 0 && has "$t" 'judges GRAMMAR only' && has "$t" '; 8 fixture(s) scanned; 8 predicted to pass, 0 refused' ;;
    DV) rcis "$t" 0 && has "$t" '--derive wrote 3 row(s)' && [ "$(rows "$3/scripts/fixture-inprocess-allowlist.txt")" = "fguard fnew fwhy " ] \
          && cmp -s "$3/scripts/fixture-inprocess-allowlist.txt" "$3.first" \
          && [ "$(awk -F'\t' '$1 == "fnew" { print $2 }' "$3/scripts/fixture-inprocess-allowlist.txt")" = "core/scripts/g.sh runs outside a declared cell" ] ;;
    K)  rcis "$t" 1 && has "$t" '  INCOMPLETE  1 allowlist row(s) remain in scripts/fixture-inprocess-allowlist.txt' ;;
    DG) [ "$(grep -c '^DG ok ' "$WORK/c.$t.out")" = 2 ] && ! grep -q '^DG BAD' "$WORK/c.$t.out" ;;
    DS) [ "$(grep -c '^DS ok ' "$WORK/c.$t.out")" = 2 ] && ! grep -q '^DS BAD' "$WORK/c.$t.out" ;;
    *) return 1 ;;
  esac
}
# dv <tag> <world>: --derive twice into a copy of the world, keeping the first output for the byte comparison.
dv() {
  local c="$WORK/dv-$1"
  cp -R "$2" "$c" || return 1
  drive "$1.first" "$c" --derive; cp "$c/scripts/fixture-inprocess-allowlist.txt" "$c.first" 2>/dev/null || : > "$c.first"
  drive "$1" "$c" --derive
}

# --- the unmutated arms ---------------------------------------------------------------------------------------------
drive dirty "$WORK/w-dirty" & drive clean "$WORK/w-clean" & drive k "$WORK/w-listed" --complete &
dv derive "$WORK/w-dirty" &
dg_drive "$DGH" "$DGS" > "$WORK/c.dg.out" 2>&1 &
wait
B_DR=0; B_C=0
dfail() { bad "$1 fails on the dirty world (rc $(cat "$WORK/c.dirty.rc")): $(head -c 600 "$WORK/c.dirty.out" | tr '\n' ' ')"; }
cfail() { bad "$1 fails on the clean world (rc $(cat "$WORK/c.clean.rc")): $(head -c 600 "$WORK/c.clean.out" | tr '\n' ' ') $(head -c 300 "$WORK/c.clean.err")"; }
if verdict DR dirty; then ok "DR holds on the dirty world"; B_DR=1; else dfail DR; fi
if verdict D4 dirty; then ok "D4 holds on the dirty world"; else dfail D4; fi
if verdict D5 dirty; then ok "D5 holds on the dirty world"; else dfail D5; fi
if verdict WC dirty; then ok "WC holds on the dirty world"; else dfail WC; fi
if verdict WI dirty; then ok "WI holds on the dirty world"; else dfail WI; fi
if verdict DQ dirty; then ok "DQ holds on the dirty world"; else dfail DQ; fi
if verdict C clean; then ok "C holds on the clean world"; B_C=1; else cfail C; fi
if verdict N clean; then ok "N holds on the clean world"; else cfail N; fi
if verdict DV derive "$WORK/dv-derive"; then
  ok "DV --derive writes exactly the three refused fixtures, byte-identical twice, each reason count-free"; echo "receipt-bl928: PASS"
else echo "receipt-bl928: FAIL";  bad "DV: $(tr '\n' ' ' < "$WORK/c.derive.out") rows [$(rows "$WORK/dv-derive/scripts/fixture-inprocess-allowlist.txt")]"; fi
if verdict K k; then ok "K --complete refuses a non-empty allowlist"; else bad "K (rc $(cat "$WORK/c.k.rc")): $(head -c 400 "$WORK/c.k.out" | tr '\n' ' ')"; fi
B_DG=0
if verdict DG dg; then ok "DG both hooks' digest inputs carry the fixture's own #inproc row (listed with its cells.decl sha, unlisted none)"; B_DG=1; else bad "DG: $(tr '\n' ' ' < "$WORK/c.dg.out")"; fi
if verdict DS dg; then ok "DS both hooks' READSET_VS span extracts with readset_vs_store, readset_vs_input and readset_vs_inproc"; else bad "DS: $(tr '\n' ' ' < "$WORK/c.dg.out")"; fi
if [ "$B_DR" = 1 ] && [ "$B_C" = 1 ]; then
  echo "HERMETIC-CONSUMED $VREL"
  echo "HERMETIC-CONSUMED $JREL"
  echo "HERMETIC-CONSUMED $HREL"
fi
# THE CLI CELLS (cells.decl): the validator as a program once per distinct CLI outcome, each twin of an in-process run above.
if cli_cell cli-dirty "$WORK/w-dirty" dirty 1 '  FAIL  R fnew: core/scripts/g.sh declares 1 start(s) against 0 cell(s)'; then
  ok "cli-dirty: the program fails the dirty world with its findings, exit 1, exactly as the in-process call does"
else bad "cli-dirty: the program and the in-process call differ, or the outcome is not exit 1 with the R finding (rc $(cat "$WORK/k.cli-dirty.rc"))"; fi
if cli_cell cli-clean "$WORK/w-clean" clean 0 'OK: validate-fixture-inprocess -- 8 fixture(s) scanned'; then
  ok "cli-clean: the program passes the clean world with the OK line, exit 0, exactly as the in-process call does"
else bad "cli-clean: the program and the in-process call differ, or the outcome is not exit 0 with the OK line (rc $(cat "$WORK/k.cli-clean.rc"))"; fi
if cli_cell cli-k "$WORK/w-listed" k 1 '  INCOMPLETE  1 allowlist row(s) remain in scripts/fixture-inprocess-allowlist.txt' --complete; then
  ok "cli-k: the program refuses a non-empty allowlist under --complete, exit 1, exactly as the in-process call does"
else bad "cli-k: the program and the in-process call differ, or the outcome is not exit 1 with INCOMPLETE (rc $(cat "$WORK/k.cli-k.rc"))"; fi
cp -R "$WORK/w-dirty" "$WORK/dv-cli" || { echo "FIXTURE BROKEN: cannot copy the dirty world for the derive twin" >&2; exit 2; }
if cli_cell cli-derive "$WORK/dv-cli" derive.first 0 '--derive wrote 3 row(s)' --derive \
     && cmp -s "$WORK/dv-cli/scripts/fixture-inprocess-allowlist.txt" "$WORK/dv-derive.first"; then
  ok "cli-derive: the program writes the same three allowlist rows and prints the same output as the first in-process --derive"
else bad "cli-derive: the program and the first in-process --derive differ in output, exit or the written allowlist (rc $(cat "$WORK/k.cli-derive.rc"))"; fi
if [ "$B_DG" = 1 ]; then
  echo "HERMETIC-CONSUMED .githooks/pre-push"
  echo "HERMETIC-CONSUMED core/git-hooks/pre-push"
fi

report_end fixture-inprocess
