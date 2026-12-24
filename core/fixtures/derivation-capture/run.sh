#!/usr/bin/env bash
# derivation-capture/run.sh — drive the REAL ai-dlc-derivation-capture.sh hook with
# synthesized PostToolUse JSON and prove a ```derived block is witnessed at the moment
# it is written.
#
# THE DEFECT THIS EXISTS TO CATCH. `validate-artifact-derivations.sh` runs at the gate,
# so a fabricated output that happens to be RIGHT is indistinguishable from an observed
# one, and a fabricated output that is WRONG is caught a gate late — after the passes
# that read the number have already reasoned from it. This hook re-runs the command
# inside the tool call that wrote it. Reported by the reference consumer at sprint 304
# as PC-S304-DERIVED-BLOCK-VERIFIES-REPRODUCIBILITY-NOT-PROVENANCE.
#
# THE ARM THAT DECIDES THE DESIGN is A5/A6, the pair-grain pair. Measured on that same
# consumer's active sprint, 12 of the 40 artifact files carrying a fence already fail
# whole-file validation, so a hook that submitted the whole file would refuse an
# unrelated edit in 30% of live files and be turned off within a sprint. A5 and A6 edit
# two pairs of ONE block and require opposite verdicts; a mask that works at block grain
# passes every other arm here and fails those two.
#
set -uo pipefail

# The pre-push gate exports every AI_DLC_* tunable a consumer set in settings.json into
# this process. Scrub them so the hook and the validator are tested against their own
# defaults, not the tester's env.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
NOROOT_DIRS=""
# shellcheck disable=SC2086 # NOROOT_DIRS is a space-joined list of mktemp paths, split on purpose
trap 'rm -rf "$WORK" $NOROOT_DIRS' EXIT
# shellcheck source=/dev/null
. "$WORK/env.sh"

command -v jq >/dev/null 2>&1 || { echo "FIXTURE ERROR: jq is required to build payloads" >&2; exit 2; }

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# A literal-tail path, never `. "$VAR"`: in a fixture opted in by an inproc: row, P1 reads an opaque source as a drive.
[ -f "$HERE/../lib/mutant.sh" ] || { echo "FIXTURE ERROR: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: sourcing lib/mutant.sh failed" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# THE HOOK AND THE VALIDATOR, IN PROCESS (BL-878). hook_f and val_f hand the INSTALLED COPY the seed made to
# lib/inproc.sh's inproc_run, which sources that file in its own fresh-bash subshell and calls its entry function, so
# sibling and root resolution still start from the copy's location. INPROC_LOADED, assigned in the pass's subshell and
# never exported, names the subject in its own layout, so a copy's pass is logged as a pass of the subject (the two
# `inproc:` rows). THE OPERAND IS A LITERAL TAIL, "${_f%/*}/<basename>": arm P2 of
# scripts/validate-fixture-invocations.sh rows an operand no literal path resolves, and the wrapper refuses (125) a file
# of another name. The programs run only in the cells of cells.decl.
HOOK_SRC=""; VAL_SRC=""
for _c in "$HERE/../../../core/hooks/ai-dlc-derivation-capture.sh" "$HERE/../../../.claude/hooks/ai-dlc-derivation-capture.sh"; do
  [ -f "$_c" ] && { HOOK_SRC="$_c"; break; }
done
for _c in "$HERE/../../../core/scripts/validate-artifact-derivations.sh" "$HERE/../../../scripts/ai-dlc/validate-artifact-derivations.sh"; do
  [ -f "$_c" ] && { VAL_SRC="$_c"; break; }
done
[ -n "$HOOK_SRC" ] && [ -n "$VAL_SRC" ] || { echo "FIXTURE ERROR: the hook or the validator is in neither layout" >&2; exit 2; }
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A subject with neither its entry line nor the column-0 source guard
# predates the wrap, and sourcing it would run its whole body: the fixture SKIPs, exit 0 (FIXTURE BROKEN in the
# distribution). Exactly one half is a respelled subject this fixture cannot drive, which FAILS and wins over a SKIP of
# the other subject. An unreadable subject is FIXTURE ERROR.
dc_halves() { # <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_dc_pre=""; _dc_half=0
dc_gate() { # <file> <entry>
  local h; h="$(dc_halves "$1" "$2")" || exit 2
  case "$h" in
    11) : ;;
    00) _dc_pre="$_dc_pre ${1##*/}" ;;
    *) bad "${1##*/} carries one half of the in-process wrap ($2 line, column-0 source guard: $h) -- a respelled subject this fixture cannot drive"; _dc_half=1 ;;
  esac
}
# THE HOOK'S AND THE VALIDATOR'S CONSUMED LINES ARE PRINTED ONLY AFTER THE GATE BELOW HAS PASSED BOTH: a consumer run that
# SKIPs on a pre-wrap subject leaves them unprinted, which core/scripts/hermetic-run.sh reads as PENDING, never as a pass.
# The splitter is resolved here too (its rules are at THE SECTION SPLIT below) and prints its own line whether or not it
# predates the wrap, because the rest of the fixture runs without it. The other four `!` inputs print from seed.sh.
PDOC=""
for _c in "$HERE/../../../core/scripts/partition-document.sh" "$HERE/../../../scripts/ai-dlc/partition-document.sh"; do
  [ -f "$_c" ] && { PDOC="$_c"; break; }
done
PD_PREWRAP=0
if [ -n "$PDOC" ]; then
  pd_def=0; pd_guard=0
  grep -q '^pdoc_main() {$' "$PDOC" && pd_def=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$PDOC" && pd_guard=1
  if [ "$pd_def$pd_guard" = 00 ]; then PDOC=""; PD_PREWRAP=1; fi
  if [ "$pd_def$pd_guard" = 01 ]; then echo "  FAIL  $PDOC carries the column-0 source guard but no \`pdoc_main() {\` line -- a respelled splitter this fixture cannot drive" >&2; exit 1; fi
  if [ "$pd_def$pd_guard" = 10 ]; then echo "  FAIL  $PDOC defines \`pdoc_main() {\` but carries no column-0 source guard -- sourcing it would run pdoc_main with this file's argv" >&2; exit 1; fi
  echo "HERMETIC-CONSUMED core/scripts/partition-document.sh"
fi
dc_gate "$HOOK" adc_main
dc_gate "$VALIDATOR" vad_cli
[ "$_dc_half" = 0 ] || report_end derivation-capture
if [ -n "$_dc_pre" ]; then echo "SKIP: derivation-capture:$_dc_pre predate(s) the in-process wrap"; fx_skip_exit "$HERE"; fi
echo "HERMETIC-CONSUMED core/hooks/ai-dlc-derivation-capture.sh"
echo "HERMETIC-CONSUMED core/scripts/validate-artifact-derivations.sh"
# dc_mark: in the pass's own subshell, the #inproc parent marker (scripts/validate-fixture-invocations.sh, "AN IN-PROCESS
# PARENT"). The hook starts the project's validator as a program; that start is logged under the marker and the nested row
# of cells.decl covers it. EVERY hook pass carries one, a pass that never reaches the validator included (the judge's
# marker-row equality). The id comes from a counter FILE, since a pass may run in a pipeline or a $( ).
DCMF="$WORK/dc-marks"; : > "$DCMF"
dc_mark() {
  local _n
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  _n="$(wc -l < "$DCMF" | tr -d ' ')"; echo x >> "$DCMF"
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$_n" "${FXCOUNT_PARENT:-}" "$HOOK_SRC" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$_n"
}
hook_f() { # <hook copy> <project dir>, the payload on stdin -> adc_main's stdout, stderr and exit
  local _f="$1"
  case "$_f" in */ai-dlc-derivation-capture.sh) ;; *) echo "FIXTURE BROKEN: hook_f was handed $_f" >&2; return 125 ;; esac
  ( export CLAUDE_PROJECT_DIR="$2"; INPROC_LOADED="$HOOK_SRC"; dc_mark; inproc_run "${_f%/*}/ai-dlc-derivation-capture.sh" adc_main )
}
val_f() { # <validator copy> [args...] -> vad_cli's stdout, stderr and exit; the caller's subshell sets cwd and environment
  local _f="$1"; shift
  case "$_f" in */validate-artifact-derivations.sh) ;; *) echo "FIXTURE BROKEN: val_f was handed $_f" >&2; return 125 ;; esac
  ( INPROC_LOADED="$VAL_SRC"; inproc_run "${_f%/*}/validate-artifact-derivations.sh" vad_cli "$@" )
}
# ip_rc <status> <what> <stderr file> [<captured text>]: called in THIS shell after every in-process pass. 125, 126 and 127 are the harness's own (a
# refused pass, a copy that did not source, an entry that is not there) and no exit of either subject, so none of them
# may be read as a verdict by a cell that asserts only a status, or none at all. The message ends in the first 300
# characters of the file or, where the pass was captured into a variable (the file is then ""), of that text.
ip_rc() {
  local t="${4:-}"
  case "$1" in 125|126|127) echo "FIXTURE BROKEN: the in-process pass ($2) ended $1, which is the harness's status and not the subject's: $(head -c 300 "${3:-/dev/null}")${t:0:300}" >&2; exit 2 ;; esac
}

# THE SECTION SPLIT, IN PROCESS (BL-878). The splitter is not this fixture's subject -- the hook is -- so the split
# is made by the REAL partition-document.sh when either layout carries it (the manifest is then the producer's
# bytes), and otherwise by the manifest the splitter's own header specifies, written here; the run says which.
# Each split SOURCES the splitter inside a subshell and calls pdoc_main, the line its own tail runs: its `exit` and
# its EXIT trap end that subshell, its `set -u` stays there, and pipefail is off as the program runs it. It is
# sourced per call, never into this shell, so its functions cannot shadow this file's. Calls stay SERIAL: the
# splitter names its temp files by $$, which is this shell's pid for every in-process call. Each source is one
# fx_inproc pass (the inproc: row).
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A splitter with neither the `pdoc_main() {` line nor the column-0
# source guard predates the in-process wrap: it is treated as absent (the header-specified manifest, said on the
# split line), never sourced, since sourcing it would run its whole program in the subshell with this file's
# argv. Exactly one of the two halves is a respelled splitter this fixture can no longer drive, and FAILS.
# With no splitter to drive the cli cells do not run, and a SKIP line names them: the run goes on on a consumer and is
# FIXTURE BROKEN, exit 2, in the distribution, where the splitter is always present and wrapped. PDOC and PD_PREWRAP are
# set above the two gates.
if [ -z "$PDOC" ]; then
  echo "  SKIP  the cli cells (cli-split-pass, cli-split-refuse): partition-document.sh is absent or predates the in-process wrap; the section split is made by hand"
  fx_dist_layout "$HERE" && fx_skip_exit "$HERE"
fi
# pd_split <doc> <dir>: one in-process --split, streams discarded as the seed discarded them; returns its exit.
pd_split() {
  fx_inproc "$PDOC"
  ( set +o pipefail; . "$PDOC" || exit 97; pdoc_main --split "$1" "$2" ) >/dev/null 2>&1
}
# split_seed <doc> <dir>: the seeded document's section split; sets SPLIT_BY.
split_seed() {
  if [ -n "$PDOC" ]; then
    pd_split "$1" "$2" || { echo "FIXTURE ERROR: partition-document.sh --split refused the seeded document" >&2; exit 2; }
    SPLIT_BY="partition-document.sh"
  else
    mkdir -p "$2/sections"
    sed -n '1,7p' "$1" > "$2/sections/1.md"
    sed -n '8,13p' "$1" > "$2/sections/2.md"
    sed -n '14,16p' "$1" > "$2/sections/3.md"
    { printf 'document\t%s/%s\n' "$(cd "$(dirname "$1")" && pwd -P)" "$(basename "$1")"
      printf 'sha256\t%s\n' "$(shasum -a 256 "$1" | cut -d' ' -f1)"
      printf 'part\t1\t1\t7\t## Goals\npart\t2\t8\t13\t## Scope\npart\t3\t14\t16\t## Risks\n'; } > "$2/sections/.manifest"
    if [ "$PD_PREWRAP" = 1 ]; then SPLIT_BY="the fixture (the partition-document.sh present predates the in-process wrap)"
    else SPLIT_BY="the fixture (no partition-document.sh in either layout)"; fi
  fi
}
split_seed "$SPLIT_DOC" "$REPDIR"

OUT="$WORK/stdout"; ERR="$WORK/stderr"
# fire <json> -> sets RC, writes the hook's streams to $OUT/$ERR
fire() {
  printf '%s' "$1" | hook_f "$HOOK" "$CONSUMER" >"$OUT" 2>"$ERR"
  RC=$?; ip_rc "$RC" fire "$ERR"
}
edit_json()      { jq -nc --arg f "$1" --arg s "$2" '{tool_name:"Edit",tool_input:{file_path:$f,old_string:"IRRELEVANT",new_string:$s}}'; }
multiedit_json() { jq -nc --arg f "$1" --arg s "$2" '{tool_name:"MultiEdit",tool_input:{file_path:$f,edits:[{old_string:"IRRELEVANT",new_string:$s}]}}'; }
write_json()     { jq -nc --arg f "$1" --arg c "$(cat "$1")" '{tool_name:"Write",tool_input:{file_path:$f,content:$c}}'; }
other_json()     { jq -nc --arg f "$1" '{tool_name:"Read",tool_input:{file_path:$f}}'; }

# The four pairs as an author would have written them.
PAIR_STALE_A="$(printf '```derived\n$ grep -c stale VERSION\n99\n```')"
PAIR_FRESH_B="$(printf '```derived\n$ grep -c 0 VERSION\n1\n```')"
PAIR_FRESH_C="$(printf '$ cat VERSION\n0.0.0')"
PAIR_STALE_C="$(printf '$ grep -c neverpresent VERSION\n7')"

echo "derivation-capture:"

# --- A0: SANITY — the hook and the validator are present and runnable ---------
[ -x "$HOOK" ] || bad "hook not executable: $HOOK"
[ -r "$VALIDATOR" ] || bad "validator not readable: $VALIDATOR"

# --- A1: CONTROL — the seed really is half stale, and all four pairs are seen --
# Without this, every silent arm below would read the same whether the seed
# discriminated or the validator never saw a pair.
CTL="$( ( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" && val_f "$VALIDATOR" "$ART" ) 2>&1 )"
CTL_RC=$?; ip_rc "$CTL_RC" CTL "" "$CTL"
if [ "$CTL_RC" = 1 ] && grep -q '2 stale or unrunnable derivation(s) of 4 checked' <<<"$CTL"; then
  ok "control: the seeded artifact is 2-of-4 stale under the real validator"
else
  bad "control: expected rc 1 and '2 stale ... of 4 checked', got rc $CTL_RC — the seed no longer discriminates, so every arm below is vacuous"
fi

# --- A1b: CONTROL — the indented artifact is 1-of-2 stale under the real validator
# The validator half of PC-S308-VALIDATE-ARTIFACT-DERIVATIONS-INDENTED-FENCE-BLIND-SPOT.
# A validator matching the opener at column 0 reports "0 derivation(s) in 0 block(s)" here
# with exit 0, and then every indented arm below is a statement about nothing.
ICTL="$( ( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" && val_f "$VALIDATOR" "$IND_ART" ) 2>&1 )"
ICTL_RC=$?; ip_rc "$ICTL_RC" ICTL "" "$ICTL"
if [ "$ICTL_RC" = 1 ] && grep -q '1 stale or unrunnable derivation(s) of 3 checked' <<<"$ICTL"; then
  ok "control: the indented artifact is 1-of-3 stale under the real validator"
else
  bad "control: expected rc 1 and '1 stale ... of 3 checked' on the indented artifact, got rc $ICTL_RC — the validator cannot see an indented fence, so the indented arms below are vacuous"
fi

# EVERY SILENT ARM ON A SEEDED PAIR FIRST PROVES ITS PAYLOAD IS IN THE ARTIFACT. A silent arm
# asserts exit 0 and no stderr, which a payload found in NO artifact also produces -- so a
# seed-versus-payload drift on a fresh block would leave the arm green for the wrong reason.
# The conjunct is the `$ ` line of the payload, whole and exact, present in the file.
seeded() { # $1 artifact  $2 payload -> 0 when the payload's command line is a line of the file
  grep -qxF "$(printf '%s\n' "$2" | grep -m1 '\$ ')" "$1"
}

# --- A2: an edit that wrote the STALE block → BLOCK ---------------------------
fire "$(edit_json "$ART" "$PAIR_STALE_A")"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "edit writing a stale pair → exit 2"
else
  bad "edit writing a stale pair exited $RC (expected 2) — the capture is not firing"
fi

# --- A2b: the message names the REAL artifact, not the mask -------------------
if grep -q '_bmad-output/planning-artifacts/s1/stories-repair-p1.md:8' "$ERR"; then
  ok "the block message cites the real path and the real line"
else
  bad "the message does not cite stories-repair-p1.md:8 — a report pointing at a temp file sends the author nowhere"
fi

# --- A2c: it blocks on stderr and prints NOTHING on stdout --------------------
# A PostToolUse hook's stdout is transcript noise on every passing edit; the verdict
# belongs on stderr, which is what exit 2 feeds back to the author.
[ ! -s "$OUT" ] && ok "nothing on stdout" \
  || bad "the hook wrote $(wc -c <"$OUT") bytes to stdout — every passing edit would carry it too"

# --- A3: an edit that wrote only the FRESH block → SILENT ---------------------
fire "$(edit_json "$ART" "$PAIR_FRESH_B")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "edit writing a reproducing pair → exit 0, silent"
else
  bad "edit writing a reproducing pair exited $RC with $(wc -c <"$ERR") bytes of stderr — a check that flags everything discriminates nothing"
fi

# --- A4: an edit that touched only prose → SILENT -----------------------------
# The file still carries two stale pairs. Reporting them here is the wedge this
# fixture's header measures: it would refuse an edit that wrote no derivation at all.
fire "$(edit_json "$ART" "One line carries the version.")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "edit touching only prose → exit 0, though the file holds two stale pairs"
else
  bad "an edit that wrote no derivation exited $RC — this is the wedge that gets the hook turned off"
fi

# --- A5: the FRESH pair of the two-pair block → SILENT ------------------------
fire "$(edit_json "$ART" "$PAIR_FRESH_C")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "pair grain: the reproducing pair of a mixed block → exit 0"
else
  bad "the reproducing pair of a mixed block exited $RC — the mask is working at BLOCK grain, so its stale sibling is dragging it down"
fi

# --- A6: the STALE pair of the SAME block → BLOCK -----------------------------
fire "$(edit_json "$ART" "$PAIR_STALE_C")"
if [ "$RC" = 2 ] && grep -q 'stories-repair-p1.md:28' "$ERR"; then
  ok "pair grain: the stale pair of the same block → exit 2 at its own line"
else
  bad "the stale pair of a mixed block exited $RC (expected 2 citing :28) — the mask is dropping pairs it should submit"
fi

# --- A7: an edit that rewrote only an OUTPUT line → BLOCK ---------------------
# The fabrication shape is not always a whole new block. Retyping a recorded output
# from expectation, leaving the command line untouched, is the same defect, and a mask
# keyed on the `$ ` line alone would miss exactly it.
fire "$(edit_json "$ART" "99")"
if [ "$RC" = 2 ]; then
  ok "edit rewriting only a recorded output line → exit 2"
else
  bad "an output-only rewrite exited $RC (expected 2) — the mask is keyed on the command line alone"
fi

# --- A8: a whole-file Write → BLOCK (every pair is in scope) ------------------
fire "$(write_json "$ART")"
if [ "$RC" = 2 ]; then
  ok "Write of the whole file → exit 2 (a Write authors every pair in it)"
else
  bad "a whole-file Write exited $RC (expected 2) — .tool_input.content is not being read"
fi

# --- A9: MultiEdit carries its payload in edits[] -----------------------------
fire "$(multiedit_json "$ART" "$PAIR_STALE_A")"
if [ "$RC" = 2 ]; then
  ok "MultiEdit writing a stale pair → exit 2"
else
  bad "MultiEdit exited $RC (expected 2) — edits[].new_string is not being read, so every MultiEdit is unwitnessed"
fi

# --- A10: a file with no fence at all → SILENT --------------------------------
fire "$(edit_json "$PROSE_ART" "42 things, asserted and underived.")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "a file carrying no fence → exit 0"
else
  bad "an unfenced file exited $RC — the cheap reject is not rejecting"
fi

# --- A11: a non-Write/Edit tool → SILENT --------------------------------------
fire "$(other_json "$ART")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "a Read payload → exit 0"
else
  bad "a Read payload exited $RC — the hook is judging tools that wrote nothing"
fi

# --- A12: a non-markdown path → SILENT ----------------------------------------
cp "$ART" "$CONSUMER/notes.txt"
fire "$(edit_json "$CONSUMER/notes.txt" "$PAIR_STALE_A")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "a non-markdown path → exit 0"
else
  bad "a .txt path exited $RC — the artifact grammar is markdown"
fi

# --- A13: FAIL OPEN — validator absent (a consumer that has not pulled it) ----
# A core hook ships ahead of its subject: it lands in one pull and the validator it
# calls may already be there or may not. Blocking a write because a script is missing
# would make the pipeline's ability to save a file depend on the pull order.
mv "$VALIDATOR" "$WORK/validator.bak"
fire "$(edit_json "$ART" "$PAIR_STALE_A")"
mv "$WORK/validator.bak" "$VALIDATOR"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "validator absent → exit 0, silent (fails open)"
else
  bad "with the validator absent the hook exited $RC — an infrastructure state must never fail a tool call"
fi

# --- A15: the validator refusing to START is not a verdict --------------------
# Exit 2 out of validate-artifact-derivations.sh is usage or an unresolvable root. The
# hook reads only exit 1 as a statement about the text; anything else is infrastructure
# and must not fail the author's write.
cp "$VALIDATOR" "$WORK/validator.bak"
printf '#!/bin/sh\nexit 2\n' > "$VALIDATOR"
fire "$(edit_json "$ART" "$PAIR_STALE_A")"
cp "$WORK/validator.bak" "$VALIDATOR"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "validator exiting 2 → exit 0, silent (only rc 1 is a verdict)"
else
  bad "a validator that refused to start exited the hook $RC — usage and root-resolution failures would block writes"
fi

# --- A23-A26: EXIT 2 HAS TWO MEANINGS, AND THE VALIDATOR'S OWN LINES SEPARATE THEM ----------
# The validator exits 2 both when it cannot START and when a derivation this edit wrote did not
# run to completion (an `UNRUN:` line, then a `REFUSED:` summary). The second withholds every
# verdict in the file, STALE included, so a hook that reads every 2 as infrastructure lets one
# unrunnable block hide a real mismatch in the same write. Measured at the prior tip: a Write of
# one stale block beside one `"$FILE_ZZ_UNSET"` block gave hook rc=0 with nothing shown.
unset FILE_ZZ_UNSET
[ -z "${FILE_ZZ_UNSET+x}" ] && ok "control: FILE_ZZ_UNSET is unset, so A23's second block names an unbound variable" \
  || bad "control: FILE_ZZ_UNSET is set, so A23 is not about an unbound variable"
CAP_DIR="$CONSUMER/_bmad-output/planning-artifacts/s1"

# A23: the adversary's two-block Write -- one stale block, one bare unbound `$VAR` block. The
# unbound variable expands empty (the validator's eval runs with `set -u` off), `grep` on an
# empty operand prints nothing, and both blocks are STALE: exit 2 with the stale finding shown.
printf '# s\n\n```derived\n$ grep -c 0 VERSION\n9\n```\n\n```derived\n$ grep -c 0 "$FILE_ZZ_UNSET"\n1\n```\n' > "$CAP_DIR/unbound-write.md"
fire "$(write_json "$CAP_DIR/unbound-write.md")"
if [ "$RC" = 2 ] && grep -q 'unbound-write.md:4 records an output' "$ERR" && ! grep -q '^UNRUN' "$ERR"; then
  ok "a Write of a stale block beside a bare unbound \$VAR block → exit 2, the stale finding shown"
else
  bad "the stale-plus-unbound Write exited $RC without naming unbound-write.md:4 as stale — one block that aborts the eval is hiding a real STALE"
fi

# A24: a Write whose ONLY derivation has no verdict -- `awk 'END{exit 137}' VERSION`. The
# allowlist admits it (no `$`, read-only awk), and it does run to completion, but it exits 137,
# which run_pair's marker cannot tell from a SIGKILL of the command, so the validator scores it
# UNRUN and withholds the verdict. The old seed, `$[1/0]`, is refused at the allowlist now and
# never reaches the UNRUN path. The validator says UNRUN and REFUSED at exit 2; that is a
# statement about the text this edit wrote, so it reaches the author.
printf '# s\n\n```derived\n$ awk '\''END{exit 137}'\'' VERSION\n1\n```\n' > "$CAP_DIR/unrun-only.md"
fire "$(write_json "$CAP_DIR/unrun-only.md")"
if [ "$RC" = 2 ] && grep -q '^UNRUN: _bmad-output/planning-artifacts/s1/unrun-only.md:4 ' "$ERR" && grep -q '^REFUSED: 1 derivation' "$ERR"; then
  ok "an UNRUN-only Write → exit 2, the UNRUN line shown at the real path"
else
  bad "an UNRUN-only Write exited $RC without surfacing its UNRUN line — a derivation that never ran was written unwitnessed"
fi

# A25: an UNRUN block BESIDE a stale block. The validator withholds its verdict, but it still
# prints the STALE it reached; the hook shows both, because a stale block this edit wrote is
# the author's to fix whether or not a sibling ran.
printf '# s\n\n```derived\n$ grep -c 0 VERSION\n9\n```\n\n```derived\n$ awk '\''END{exit 137}'\'' VERSION\n1\n```\n' > "$CAP_DIR/unrun-beside-stale.md"
fire "$(write_json "$CAP_DIR/unrun-beside-stale.md")"
if [ "$RC" = 2 ] && grep -q 'unrun-beside-stale.md:4 records an output' "$ERR" && grep -q '^UNRUN: .*unrun-beside-stale.md:9 ' "$ERR"; then
  ok "an UNRUN block beside a stale block → exit 2, both the STALE and the UNRUN shown"
else
  bad "an UNRUN block beside a stale one exited $RC without showing both — the unrunnable block hid the stale one"
fi

# A26: THE NEAR-MISS. An exit 2 that carries no UNRUN or REFUSED line is the validator refusing
# to start, and it stays exit 0. The refusal text is the REAL validator's, captured by running it
# where no root resolves (a bare temp dir, no marker, no project variables), then replayed by a
# stub -- the hook always hands the validator a root, so the real refusal cannot be reached
# through it. The capture carries its own control: rc 2 and the root-resolution ERROR line.
# THE CAPTURE DIR IS TRIED UNDER /tmp FIRST, because `$WORK` sits under `$TMPDIR` and an
# ancestor of that may carry a marker the resolver accepts -- measured on the operator's
# machine, a `.claude/` directory two levels above `$TMPDIR`, so the copy resolved a root and
# exited 1. The first candidate whose run is a real root refusal is used.
NR_RC=""; NR_TXT="$WORK/refusal-root.txt"
for NR_BASE in /tmp "$WORK"; do
  NOROOT="$(mktemp -d "$NR_BASE/derivcap-noroot.XXXXXX" 2>/dev/null)" || continue
  NOROOT_DIRS="${NOROOT_DIRS:-} $NOROOT"
  # The copy sits at the INSTALLED relative path because the invocation judge matches a start by its path's suffix: from
  # $NOROOT/v.sh the tagged start of cli-val-noroot matches no path row, so the judge FAILs it (C2, a tag on no subject)
  # and finds no start for the declared cell (C3). The path adds no root: vad_root walks up for .git, .claude or
  # core/skills/ai-dlc, and scripts/ai-dlc is none of them.
  NR_VAL="$NOROOT/scripts/ai-dlc/validate-artifact-derivations.sh"
  mkdir -p "$NOROOT/scripts/ai-dlc" && cp "$VALIDATOR" "$NR_VAL"
  ( cd "$NOROOT" && unset CLAUDE_PROJECT_DIR AI_DLC_PROJECT_ROOT && val_f "$NR_VAL" "$ART" ) > "$NR_TXT" 2>&1
  NR_RC=$?; ip_rc "$NR_RC" "the no-root copy" "$NR_TXT"
  [ "$NR_RC" = 2 ] && grep -q '^ERROR: cannot resolve the project root' "$NR_TXT" && break
done
replay() { # $1 captured text  $2 status -> installs a stub validator that replays them
  { printf '#!/bin/sh\ncat <<'"'"'REFUSAL'"'"' >&2\n'; cat "$1"; printf 'REFUSAL\nexit %s\n' "$2"; } > "$VALIDATOR"
}
cp "$VALIDATOR" "$WORK/validator.bak"
replay "$NR_TXT" "$NR_RC"
fire "$(edit_json "$ART" "$PAIR_STALE_A")"
cp "$WORK/validator.bak" "$VALIDATOR"
if [ "$NR_RC" = 2 ] && grep -q '^ERROR: cannot resolve the project root' "$NR_TXT" \
   && [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "an unresolvable-root refusal (the real validator's text, exit 2) → exit 0, silent"
else
  bad "an unresolvable-root refusal: capture rc $NR_RC, hook rc $RC with $(wc -c <"$ERR") bytes — an infrastructure refusal must not fail the write, or no candidate dir gave a real root refusal"
fi

# A27: the second infrastructure refusal, bad usage -- the real validator run with no operand,
# which exits 2 on every machine. Same replay, same verdict: exit 0, silent.
( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" && val_f "$VALIDATOR" ) > "$WORK/refusal-usage.txt" 2>&1
NU_RC=$?; ip_rc "$NU_RC" "the usage refusal" "$WORK/refusal-usage.txt"
replay "$WORK/refusal-usage.txt" "$NU_RC"
fire "$(edit_json "$ART" "$PAIR_STALE_A")"
cp "$WORK/validator.bak" "$VALIDATOR"
if [ "$NU_RC" = 2 ] && grep -q '^usage: ' "$WORK/refusal-usage.txt" && [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "a usage refusal (the real validator's text, exit 2) → exit 0, silent"
else
  bad "a usage refusal: capture rc $NU_RC, hook rc $RC with $(wc -c <"$ERR") bytes — an infrastructure refusal must not fail the write"
fi

# --- A16: a REFUSED command blocks at write time too --------------------------
# The validator refuses a command it cannot run read-only, and that refusal is a FAIL,
# not a skip. It has to reach the author at the moment the fence is written rather than
# at the gate, and the headline must not claim the block "does not reproduce" -- it was
# never run.
REFUSED_PAIR="$(printf '```derived\n$ python3 -c "print(2)"\n2\n```')"
printf '\n%s\n' "$REFUSED_PAIR" >> "$ART"
fire "$(edit_json "$ART" "$REFUSED_PAIR")"
if [ "$RC" = 2 ] && grep -q 'ALLOWLIST' "$ERR"; then
  ok "a command the allowlist refuses → exit 2, named as a refusal"
else
  bad "a refused command exited $RC without naming ALLOWLIST — a refusal that reaches nobody is a skip"
fi

# --- A17: an edit to PROSE in a file whose only fences are INDENTED → SILENT --
# The indented artifact's block A is stale. A hook whose mask cannot see an indented opener
# passes that block through UNMASKED, so the stale pair is submitted on every edit to the
# file and an author who touched only prose is refused -- the wedge this fixture's header
# measures, arriving through the fence form the mask could not spell.
IND_PAIR_STALE="$(printf '  ```derived\n  $ grep -c neverpresent VERSION\n  7\n  ```')"
IND_PAIR_FRESH="$(printf '  ```derived\n  $ cat VERSION\n  0.0.0\n  ```')"
fire "$(edit_json "$IND_ART" "- Finding B, the same shape, fresh.")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
  ok "indented file, edit touching only prose → exit 0, though its block A is stale"
else
  bad "a prose-only edit to the indented file exited $RC — the mask is passing an indented block through unmasked"
fi

# --- A18: an edit that wrote the INDENTED stale pair → BLOCK at its real line ---
# Both cheap rejects sit in front of the validator: the fence grep that scopes the hook to
# files carrying a fence, and the `$ ` grep that skips a mask holding no command. Either one
# matching at column 0 only exits 0 here, and the indented stale pair is written unwitnessed.
fire "$(edit_json "$IND_ART" "$IND_PAIR_STALE")"
if [ "$RC" = 2 ] && grep -q 'indented-repair-p1.md:6' "$ERR"; then
  ok "indented stale pair written → exit 2 citing indented-repair-p1.md:6"
else
  bad "an edit writing the indented stale pair exited $RC (expected 2 citing :6) — an indented fence is not witnessed"
fi

# --- A19: an edit that wrote the INDENTED fresh pair → SILENT ------------------
# The near-miss beside A18: same file, same shape, the reproducing block. A hook that refused
# every indented fence would pass A18 and fail this.
fire "$(edit_json "$IND_ART" "$IND_PAIR_FRESH")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$IND_ART" "$IND_PAIR_FRESH"; then
  ok "indented fresh pair written → exit 0, silent (payload seeded in the artifact)"
else
  bad "an edit writing the indented FRESH pair exited $RC, or its payload is not in the artifact — the hook is refusing indented fences, or the arm is passing on a pair nothing submitted"
fi

# --- A22: an edit rewriting ONLY the command line of the pair whose output is a deeper `$ `
# line → SILENT. The hook-side half of "shed exactly the fence indent", and the payload is
# the command line ALONE on purpose: a mask shedding all leading blanks reads the eight-space
# `$ x` as a second command and therefore a second, UNTOUCHED pair, blanks it, and submits the
# real command with no recorded output -- STALE, and a reproducing block is refused. With the
# whole pair in the payload both masks keep both lines and the difference is invisible.
IND_PAIR_DEEP="$(printf '  $ printf '"'"'      $ x\\n'"'"'')"
fire "$(edit_json "$IND_ART" "$IND_PAIR_DEEP")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$IND_ART" "$IND_PAIR_DEEP"; then
  ok "indented pair whose output is a deeper \$ line → exit 0, silent (payload seeded)"
else
  bad "the deeper-\$-output pair exited $RC (expected 0), or its payload is not in the artifact — the mask is shedding all leading blanks, so a deeper \$ line reads as a command"
fi

# --- A1c: CONTROL — the prose-opener artifact is 1-of-1 stale under the real validator
# A validator whose opener accepts any text after `derived` opens a phantom block on line 4,
# closes it on the real opener at line 6, and reports 0 checked with exit 0.
OCTL="$( ( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" && val_f "$VALIDATOR" "$OPN_ART" ) 2>&1 )"
OCTL_RC=$?; ip_rc "$OCTL_RC" OCTL "" "$OCTL"
if [ "$OCTL_RC" = 1 ] && grep -q '1 stale or unrunnable derivation(s) of 1 checked' <<<"$OCTL"; then
  ok "control: the prose-opener artifact is 1-of-1 stale under the real validator"
else
  bad "control: expected rc 1 and '1 stale ... of 1 checked' on the prose-opener artifact, got rc $OCTL_RC — the prose line is swallowing the real block"
fi

# --- A20: an edit to PROSE in a file whose real block sits below a prose line that begins
# with the fence token → SILENT. The near-miss beside A21: same file, one property apart. It
# holds under a mask that misreads the prose line too, and moves only when every pair is
# submitted regardless of the payload (file grain).
fire "$(edit_json "$OPN_ART" "A sentence that wraps so its continuation begins with the fence token, and the block")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && grep -qxF "A sentence that wraps so its continuation begins with the fence token, and the block" "$OPN_ART"; then
  ok "prose-opener file, edit touching only prose → exit 0 (payload seeded in the artifact)"
else
  bad "a prose-only edit to the prose-opener file exited $RC, or its payload is not in the artifact — a pair this edit did not write was submitted, or the arm drifted from its seed"
fi

# --- A21: an edit that wrote that file's real stale pair → BLOCK at its real line -----
# A mask that reads the prose line as an opener blanks the REAL opener as that phantom block's
# closer, so the real pairs reach the validator outside any fence and are never run: the pair
# is written unwitnessed and the hook exits 0. Silent, in the direction that matters.
fire "$(edit_json "$OPN_ART" "$PAIR_STALE_C")"
if [ "$RC" = 2 ] && grep -q 'prose-opener-p1.md:7' "$ERR"; then
  ok "prose-opener file, stale pair written → exit 2 citing prose-opener-p1.md:7"
else
  bad "an edit writing the prose-opener file's stale pair exited $RC (expected 2 citing :7)"
fi

# --- A28-A33: THE SECTION-COPY EXEMPTION (BL-372) -----------------------------------------
# A section remediator edits `shards/prd-repair-p1/sections/<i>.md`, a copy, while prd.md stays at
# its split bytes until the join assembles it. A fence in the copy that derives from prd.md
# describes the ASSEMBLED document and cannot reproduce yet, so that pair alone is exempt. Every
# arm below writes the SAME self-referencing stale pair unless it says otherwise, so the only
# property that moves between A28 and A30-A33 is WHERE it is written.
SELF_REL="_bmad-output/planning-artifacts/s1/prd.md"
PAIR_SELF="$(printf '```derived\n$ grep -c scope %s\n97\n```' "$SELF_REL")"
PAIR_GUESS="$(printf '```derived\n$ grep -c 0 VERSION\n9\n```')"
PAIR_LONGER="$(printf '```derived\n$ grep -c scope %s.orig\n97\n```' "$SELF_REL")"
sec_write() { # <file> <pair> -> append the pair to the file, then fire an Edit that wrote it
  mkdir -p "$(dirname "$1")"; printf '\n%s\n' "$2" >> "$1"
  fire "$(edit_json "$1" "$2")"
}
echo "  (section split made by $SPLIT_BY)"

# THE CLI CELLS (cells.decl): the splitter run as a PROGRAM once per distinct outcome this fixture relies on and its
# refusal -- exit 0 with the sections written (cli-split-pass) and exit 2 with one REFUSED line on stderr and nothing
# written (cli-split-refuse) -- each compared byte for byte with the in-process call on the same input: stdout, stderr
# and exit separately, and the written tree (moved aside after each side, so both write the same <dir> from the same
# state). Each cell also asserts its own outcome, and the two must differ, so two runs that did nothing cannot agree.
if [ -n "$PDOC" ]; then
  EQ="$WORK/eq"; mkdir -p "$EQ"
  pd_eqv() { # <cell-id> <args...> -> $EQ/<id>.{ip,cl}.{out,err,rc,tree}; 0 when every pair is identical
    local id="$1"; shift
    fx_inproc "$PDOC"
    ( set +o pipefail; . "$PDOC" || exit 97; pdoc_main "$@" ) > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
    if [ -d "$EQ/d" ]; then mv "$EQ/d" "$EQ/$id.ip.tree"; fi
    FXCELL="$id" bash "$PDOC" "$@" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
    if [ -d "$EQ/d" ]; then mv "$EQ/d" "$EQ/$id.cl.tree"; fi
    cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc" || return 1
    if [ -d "$EQ/$id.ip.tree" ] || [ -d "$EQ/$id.cl.tree" ]; then diff -r "$EQ/$id.ip.tree" "$EQ/$id.cl.tree" >/dev/null 2>&1 || return 1; fi
    return 0
  }
  pd_twin() { printf 'in-process rc=%s err=[%s] / program rc=%s err=[%s]' "$(cat "$EQ/$1.ip.rc")" "$(cat "$EQ/$1.ip.err")" \
    "$(cat "$EQ/$1.cl.rc")" "$(cat "$EQ/$1.cl.err")"; }
  if pd_eqv cli-split-pass --split "$SPLIT_DOC" "$EQ/d" && [ "$(cat "$EQ/cli-split-pass.cl.rc")" = 0 ] \
     && [ -f "$EQ/cli-split-pass.cl.tree/sections/.manifest" ] && [ -f "$EQ/cli-split-pass.cl.tree/sections/2.md" ] \
     && [ ! -s "$EQ/cli-split-pass.cl.err" ]; then
    ok "cli-split-pass: the splitter as a program splits the seeded document exactly as the in-process call does (stdout, stderr, exit 0, the sections and manifest)"
  else
    bad "cli-split-pass: the program and the in-process split differ, or the outcome is not exit 0 with a manifest ($(pd_twin cli-split-pass))"
  fi
  if pd_eqv cli-split-refuse --split "$WORK/no-such-document.md" "$EQ/d" && [ "$(cat "$EQ/cli-split-refuse.cl.rc")" = 2 ] \
     && [ ! -s "$EQ/cli-split-refuse.cl.out" ] && [ ! -e "$EQ/cli-split-refuse.cl.tree" ] \
     && [ "$(grep -c '^partition-document: REFUSED' "$EQ/cli-split-refuse.cl.err")" = 1 ]; then
    ok "cli-split-refuse: the splitter as a program refuses a missing document exactly as the in-process call does (stdout, stderr, exit 2, nothing written)"
  else
    bad "cli-split-refuse: the program and the in-process refusal differ, or the outcome is not exit 2 with one REFUSED line ($(pd_twin cli-split-refuse))"
  fi
  if ! cmp -s "$EQ/cli-split-pass.cl.rc" "$EQ/cli-split-refuse.cl.rc"; then
    ok "cli cells discriminate: the passing and the refusing input give different exits"
  else
    bad "cli cells do not discriminate: cli-split-pass and cli-split-refuse gave the same exit"
  fi
fi

# CONTROL: the pair really is stale, so every exit 0 below is the exemption and not a match.
printf '# c\n\n%s\n' "$PAIR_SELF" > "$WORK/self-ctl.md"
SCTL="$( ( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" && val_f "$VALIDATOR" "$WORK/self-ctl.md" ) 2>&1 )"
SCTL_RC=$?; ip_rc "$SCTL_RC" SCTL "" "$SCTL"
if [ "$SCTL_RC" = 1 ] && grep -q '1 stale or unrunnable derivation(s) of 1 checked' <<<"$SCTL" \
   && [ -f "$REPDIR/sections/.manifest" ] && [ -f "$REPDIR/sections/2.md" ]; then
  ok "control: the self-referencing pair is stale under the real validator, and the split carries sections/.manifest"
else
  bad "control: expected the self-referencing pair stale (rc 1) and a split manifest, got rc $SCTL_RC — every section arm below is vacuous"
fi

# A28: THE EXEMPTION. The self-referencing pair written into a listed section copy -> silent.
sec_write "$REPDIR/sections/2.md" "$PAIR_SELF"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$REPDIR/sections/2.md" "$PAIR_SELF"; then
  ok "section copy, a pair deriving from the split document -> exit 0 (exempt until assembly)"
else
  bad "a self-referencing pair in a section copy exited $RC — the section-sharded repair cannot record a derivation of its own document"
fi

# A29: a pair in the SAME copy that does not name the document is witnessed as anywhere else.
sec_write "$REPDIR/sections/2.md" "$PAIR_GUESS"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "section copy, a guessed pair that does not name the document -> exit 2"
else
  bad "a non-self-referencing guess in a section copy exited $RC (expected 2) — the exemption covers every command in a section copy"
fi

# A30: the REAL document is never exempt.
sec_write "$SPLIT_DOC" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "the split document itself, the same pair -> exit 2"
else
  bad "the same pair written into the real document exited $RC (expected 2) — the exemption reaches the document"
fi

# A31: the remediator's PART beside sections/ carries the same exemption for the same pair. The
# part's derivation is copied into the joined record the gate re-runs; a fence naming the section
# file instead goes stale when the join's assembly removes the copies (A38 refuses that shape).
sec_write "$REPDIR/2.md" "$PAIR_SELF"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$REPDIR/2.md" "$PAIR_SELF"; then
  ok "the repair part <dir>/2.md, a pair deriving from the split document -> exit 0 (exempt until assembly)"
else
  bad "a self-referencing pair in the repair part exited $RC — a section repair cannot record a derivation that survives the join"
fi

# A36: a pair in the part that does not name the document is witnessed as anywhere else.
sec_write "$REPDIR/2.md" "$PAIR_GUESS"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "repair part, a guessed pair that does not name the document -> exit 2"
else
  bad "a non-self-referencing guess in a repair part exited $RC (expected 2) — the exemption covers every command in a part"
fi

# A37: a leading `./` on the document path is the same token; `../` is not.
PAIR_DOT="$(printf '```derived\n$ grep -c scope ./%s\n97\n```' "$SELF_REL")"
PAIR_DOTDOT="$(printf '```derived\n$ grep -c scope ../%s\n97\n```' "$SELF_REL")"
sec_write "$REPDIR/2.md" "$PAIR_DOT"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$REPDIR/2.md" "$PAIR_DOT"; then
  ok "repair part, the document spelled ./<path> -> exit 0 (the same token)"
else
  bad "a ./-prefixed document path in a repair part exited $RC — the leading ./ is not normalised"
fi
# A37b: the ./ token after a redirect, `<./<path>`. The canonical spelling (A44-A49) also resolves a
# bare `./<path>` to the document, so A37 alone is covered by two guards. Here the whitespace field is `<./...`, whose directory does not exist, so only the ./
# normalisation in the token match can exempt it. Written into part 1.md, which no other arm touches.
PAIR_DOTREDIR="$(printf '```derived\n$ grep -c scope <./%s\n96\n```' "$SELF_REL")"
sec_write "$REPDIR/1.md" "$PAIR_DOTREDIR"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$REPDIR/1.md" "$PAIR_DOTREDIR"; then
  ok "repair part, the document spelled <./<path> -> exit 0 (the ./ after a redirect is the same token)"
else
  bad "a redirected ./-prefixed document path in a repair part exited $RC — the leading ./ is not normalised"
fi
sec_write "$REPDIR/2.md" "$PAIR_DOTDOT"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "repair part, the document spelled ../<path> -> exit 2 (a different file)"
else
  bad "a ../-prefixed document path in a repair part exited $RC (expected 2) — the ./ normalisation also swallows ../"
fi

# A38: a part pair that reads the SECTION COPY is refused at write time even though it reproduces
# now -- the join's assembly removes that file, so the gate would fail the correct repair. Its
# own control: the same pair reproduces under the real validator, so exit 2 here is the shape.
SEC_REL="_bmad-output/planning-artifacts/s1/shards/prd-repair-p1/sections/2.md"
SEC_N="$( ( cd "$CONSUMER" && grep -c 'scope item' "$SEC_REL" ) )" || SEC_N=0
PAIR_SECFILE="$(printf '```derived\n$ grep -c %s %s\n%s\n```' "'scope item'" "$SEC_REL" "$SEC_N")"
printf '# c\n\n%s\n' "$PAIR_SECFILE" > "$WORK/secfile-ctl.md"
SFC="$( ( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" && val_f "$VALIDATOR" "$WORK/secfile-ctl.md" ) 2>&1 )"
SFC_RC=$?; ip_rc "$SFC_RC" SFC "" "$SFC"
sec_write "$REPDIR/2.md" "$PAIR_SECFILE"
if [ "$SFC_RC" = 0 ] && [ "$SEC_N" -gt 0 ] && [ "$RC" = 2 ] && grep -q 'reads the section copy' "$ERR" \
   && grep -q 'prd-repair-p1/2.md:' "$ERR"; then
  ok "repair part, a REPRODUCING pair that reads sections/2.md -> exit 2 'reads the section copy' (validator rc 0 on the same pair)"
else
  bad "a part pair reading the section copy exited $RC (validator on it: rc $SFC_RC, count $SEC_N) — a derivation doomed at assembly is accepted"
fi

# A39: a part whose ordinal the manifest does not list is not a part.
sec_write "$REPDIR/9.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "repair part 9.md beside a manifest that lists no part 9, the same pair -> exit 2"
else
  bad "an unlisted part ordinal exited $RC (expected 2) — any .md in a repair dir is exempt"
fi

# A40: a part-shaped file whose repair dir carries no split is a user file.
sec_write "$CONSUMER/_bmad-output/planning-artifacts/s1/shards/notes-repair-p1/2.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "a part-shaped 2.md in a repair dir with no split manifest, the same pair -> exit 2"
else
  bad "a part-shaped file with no manifest exited $RC (expected 2) — the part exemption is keyed on the path alone"
fi

# A41: a `2.md` NESTED below a repair dir, beside its own copy of sections/, is not a part: the
# case pattern's `*` crosses `/`. The nesting is `shards/nested/` so that the parent-is-shards
# test passes and only the repair-dir name test keeps it out (A42 owns the other test).
mkdir -p "$REPDIR/shards/nested"; cp -R "$REPDIR/sections" "$REPDIR/shards/nested/"
sec_write "$REPDIR/shards/nested/2.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && [ -f "$REPDIR/shards/nested/sections/.manifest" ]; then
  ok "a 2.md nested below a repair dir beside a manifest copy, the same pair -> exit 2"
else
  bad "a nested part-shaped file exited $RC (expected 2) — the part path test is not keyed on the repair dir itself"
fi

# A42: a repair-named dir that does not sit directly under shards/ is not a repair dir.
XDIR="$CONSUMER/_bmad-output/planning-artifacts/s1/shards/x/prd-repair-p1"
mkdir -p "$XDIR"; cp -R "$REPDIR/sections" "$XDIR/"
sec_write "$XDIR/2.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && [ -f "$XDIR/sections/.manifest" ]; then
  ok "a part in shards/x/prd-repair-p1/ (not directly under shards/), the same pair -> exit 2"
else
  bad "a part under a nested repair-named dir exited $RC (expected 2) — the repair dir's parent is not checked"
fi

# A43: once the manifest records `assembled`, the document holds the edit and the part is witnessed.
ADIR="$CONSUMER/_bmad-output/planning-artifacts/s1/shards/prd-repair-p7"
mkdir -p "$ADIR"; cp -R "$REPDIR/sections" "$ADIR/"
printf 'assembled\t%064d\n' 0 >> "$ADIR/sections/.manifest"
sec_write "$ADIR/2.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && grep -q '^assembled' "$ADIR/sections/.manifest"; then
  ok "a part beside an ASSEMBLED manifest, the same pair -> exit 2 (the exemption ends at assembly)"
else
  bad "a part after assembly exited $RC (expected 2) — the part exemption outlives the join"
fi

# A80-A84: A SECTION LANE'S PART. prd-repair-p7 is now round one after its join: an assembled manifest and the numbered
# copies still there. Its lane round's part is exempt for the document while the copies are kept, and only then.
LANE_DIR="$CONSUMER/_bmad-output/planning-artifacts/s1/shards/prd-serial-repair-p7"
# The same edit carries A84's twin: the document read beside another file, through a pipe.
PAIR_PIPE="$(printf '```derived\n$ cat %s VERSION | grep -c item\n97\n```' "$SELF_REL")"
sec_write "$LANE_DIR/lane-1.md" "$PAIR_SELF

$PAIR_PIPE"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$LANE_DIR/lane-1.md" "$PAIR_SELF" && seeded "$LANE_DIR/lane-1.md" "$PAIR_PIPE" && [ -f "$ADIR/sections/2.md" ]; then
  ok "A80: a lane part beside round one's kept copies, two stale pairs reading the document, one of them with another file through a pipe -> exit 0 (exempt until the lane join)"
else
  bad "A80: a section lane's pair over its document exited $RC — the lane cannot record a derivation of the reassembled document"
fi
# A84: a lane's pair that only NAMES the document, in a comment and as grep's pattern, is witnessed. Both in one edit: the
# validator reports each stale pair on its own line, so neither hides the other.
printf 'third\n' > "$CONSUMER/third.txt"
sec_write "$LANE_DIR/lane-2.md" "$(printf '```derived\n$ cat VERSION # %s\n9.9.9\n```\n\n```derived\n$ grep -c %s VERSION third.txt\nVERSION:9\nthird.txt:9\n```' "$SELF_REL" "$SELF_REL")"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && grep -q 'FAIL (STALE): .*prd-serial-repair-p7/lane-2.md:3' "$ERR" \
   && grep -q 'FAIL (STALE): .*prd-serial-repair-p7/lane-2.md:8' "$ERR" && [ -f "$ADIR/sections/2.md" ]; then
  ok "A84: a lane part, the document only in a comment (:3) and only as grep's pattern (:8) -> exit 2 naming both"
else
  bad "A84: a lane's stale pair that names the document without reading it exited $RC, or one was not named: $(grep 'FAIL (' "$ERR" | tr '\n' ' ')"
fi
# A81: the pair reproduces now, and the lane join removes the copy it reads.
SEC7_REL="_bmad-output/planning-artifacts/s1/shards/prd-repair-p7/sections/2.md"
SEC7_N="$( ( cd "$CONSUMER" && grep -c 'scope item' "$SEC7_REL" ) )" || SEC7_N=0
sec_write "$LANE_DIR/lane-1.md" "$(printf '```derived\n$ grep -c %s %s\n%s\n```' "'scope item'" "$SEC7_REL" "$SEC7_N")"
if [ "$SEC7_N" -gt 0 ] && [ "$RC" = 2 ] && grep -q 'reads the section copy' "$ERR" && grep -q 'prd-serial-repair-p7/lane-1.md:' "$ERR" \
   && grep -qF -- '`- derivations: deferred to the join (section/subject shard)`' "$ERR"; then
  ok "A81: the lane part, a REPRODUCING pair over the section copy -> exit 2 'reads the section copy', printing the deferral line"
else
  bad "A81: a lane part's pair over the section copy exited $RC (count $SEC7_N), or the deferral line was not printed"
fi
# A82: an ordinary files-mode lane of the same pass, no round-one split beside it (prd-repair-p7's copies are still kept).
sec_write "$CONSUMER/_bmad-output/planning-artifacts/s1/shards/stories-serial-repair-p7/lane-1.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && [ -f "$ADIR/sections/2.md" ]; then
  ok "A82: an ordinary lane part (stories-serial-repair-p7), the same pair -> exit 2"
else
  bad "A82: a files-mode lane's stale pair exited $RC (expected 2) — the exemption reaches a lane whose own round kept no copies"
fi
# A83: A80's part once the copies are gone, the manifest left as the lane join leaves it.
rm -f "$ADIR/sections/1.md" "$ADIR/sections/2.md" "$ADIR/sections/3.md"
sec_write "$LANE_DIR/lane-1.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && [ -f "$ADIR/sections/.manifest" ]; then
  ok "A83: A80's part and pair with the copies gone -> exit 2 (the exemption ends at the lane join)"
else
  bad "A83: a lane part's stale pair exited $RC after the copies were removed (expected 2)"
fi

# A32: a matching path with NO manifest is a user file, not a section copy.
sec_write "$CONSUMER/_bmad-output/planning-artifacts/s1/shards/notes-repair-p1/sections/2.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "a sections/2.md with no manifest beside it, the same pair -> exit 2"
else
  bad "a manifest-less file at a section path exited $RC (expected 2) — the exemption is keyed on the path alone"
fi

# A33: a file beside the manifest whose ordinal the manifest does not list.
sec_write "$REPDIR/sections/9.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "sections/9.md beside a manifest that lists no part 9, the same pair -> exit 2"
else
  bad "an unlisted ordinal in a split dir exited $RC (expected 2) — any file beside a manifest is exempt"
fi

# A34: a command naming a LONGER path that merely contains the document path is not the document.
sec_write "$REPDIR/sections/3.md" "$PAIR_LONGER"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR"; then
  ok "section copy, a command naming prd.md.orig -> exit 2 (the document path is a whole token)"
else
  bad "a command naming a longer path exited $RC (expected 2) — the self-reference test is a substring match"
fi

# A35: a COPY of the split's sections/ (manifest included) outside `shards/*-repair-p*/` is not a
# section copy. The one input only the path glob separates: A30 and A31 are also kept out by the
# manifest test, so without this arm the glob could widen to every file with nothing reddening.
mkdir -p "$CONSUMER/_bmad-output/planning-artifacts/s1/scratch"
cp -R "$REPDIR/sections" "$CONSUMER/_bmad-output/planning-artifacts/s1/scratch/"
sec_write "$CONSUMER/_bmad-output/planning-artifacts/s1/scratch/sections/2.md" "$PAIR_SELF"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" \
   && [ -f "$CONSUMER/_bmad-output/planning-artifacts/s1/scratch/sections/.manifest" ]; then
  ok "a sections/2.md with a listing manifest but outside shards/*-repair-p*/, the same pair -> exit 2"
else
  bad "a manifest-carrying copy outside a repair dir exited $RC (expected 2) — the exemption is not keyed on the repair-dir path"
fi

# --- A44-A48: THE SAME DOCUMENT UNDER ANOTHER SPELLING (BL-380) ---------------------------------
# The manifest stores the document's PHYSICAL path, and the three spellings the exemption compared
# are that path, the project-relative one, and CLAUDE_PROJECT_DIR plus it. The harness's cwd is
# physical, so a command reaching the document through a symlink -- a logical /tmp path, or a
# directory that is itself a link -- matched none of them and a correct self-derivation was
# refused. Every arm writes into sections/1.md, which no earlier arm touches, silent arms first and
# near-misses last, so a file-grain mask cannot drag an earlier stale pair into a silent arm.
S1="$REPDIR/sections/1.md"
PD_PHYS="$(cd "$CONSUMER" && pwd -P)"
fire_pd() { # <project dir> <json> -> fire with the project dir spelled as given
  printf '%s' "$2" | hook_f "$HOOK" "$1" >"$OUT" 2>"$ERR"
  RC=$?; ip_rc "$RC" fire_pd "$ERR"
}
# pair_on <path> [output]: the near-misses each record their OWN output, because a recorded output
# line in the payload touches every pair in the file that records it, and a shared `97` would drag
# an earlier near-miss's stale pair into a later arm and refuse it for the wrong reason.
pair_on() { printf '```derived\n$ grep -c scope %s\n%s\n```' "$1" "${2:-97}"; }
# A second prd.md in ANOTHER directory: the near-misses spell a path whose basename is the
# document's and whose canonical directory is not. It carries no `scope` line, so 97 is stale.
OTHER_DIR="$CONSUMER/_bmad-output/planning-artifacts/s2"
mkdir -p "$OTHER_DIR"; printf '# other\n' > "$OTHER_DIR/prd.md"
# The ancestor alias: a symlink to the project root itself, OUTSIDE it, as /tmp is to /private/tmp.
ALIAS="$WORK/alias-root"; ln -s "$CONSUMER" "$ALIAS"
# The in-project alias: a directory link inside the project, spelled relative.
ln -s _bmad-output/planning-artifacts/s1 "$CONSUMER/lnk"
ln -s _bmad-output/planning-artifacts/s2 "$CONSUMER/lnk2"

# A44: the ancestor alias, the harness handing the PHYSICAL project dir. The arm first proves the
# two spellings differ and resolve to one directory, or it compares a spelling with itself.
PAIR_ALIAS="$(pair_on "$ALIAS/$SELF_REL")"
if [ "$ALIAS/$SELF_REL" != "$PD_PHYS/$SELF_REL" ] && [ "$(cd "$ALIAS" && pwd -P)" = "$PD_PHYS" ]; then
  mkdir -p "$(dirname "$S1")"; printf '\n%s\n' "$PAIR_ALIAS" >> "$S1"
  fire_pd "$PD_PHYS" "$(edit_json "$S1" "$PAIR_ALIAS")"
  if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$S1" "$PAIR_ALIAS"; then
    ok "section copy, the document spelled through a symlinked ANCESTOR, physical project dir -> exit 0"
  else
    bad "the document spelled through a symlinked ancestor exited $RC — a logical spelling of the split document is refused"
  fi
else
  bad "FIXTURE BROKEN: the ancestor alias does not differ from, or does not resolve to, $PD_PHYS"
fi

# A45: the in-project directory link, spelled relative.
PAIR_LNK="$(pair_on "lnk/prd.md")"
sec_write "$S1" "$PAIR_LNK"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$S1" "$PAIR_LNK" && [ -L "$CONSUMER/lnk" ]; then
  ok "section copy, the document spelled through an in-project directory symlink -> exit 0"
else
  bad "the document spelled through a symlinked directory exited $RC — a path through a directory link is refused"
fi

# A46: the literal /tmp spelling. A second seed under /tmp, whose manifest therefore holds the
# /private/tmp path, driven with the physical project dir as the harness has it. Where /tmp is not
# a symlink the spelling cannot differ and the arm says so instead of passing.
if [ "$(cd /tmp && pwd -P)" != /tmp ] && TW="$(TMPDIR=/tmp bash "$HERE/seed.sh" 2>/dev/null)" && [ -f "$TW/env.sh" ]; then
  # Cleaned by the EXIT trap with the other temp dirs this run made outside $WORK.
  NOROOT_DIRS="${NOROOT_DIRS:-} $TW"
  T_CONSUMER="$( . "$TW/env.sh"; printf '%s' "$CONSUMER" )"; T_REPDIR="$( . "$TW/env.sh"; printf '%s' "$REPDIR" )"
  T_HOOK="$( . "$TW/env.sh"; printf '%s' "$HOOK" )"
  # The second seed's split, made here as the first one's is (split_seed, in process).
  split_seed "$( . "$TW/env.sh"; printf '%s' "$SPLIT_DOC" )" "$T_REPDIR"
  T_PHYS="$(cd "$T_CONSUMER" && pwd -P)"
  T_DOCLINE="$(sed -n 's/^document	//p' "$T_REPDIR/sections/.manifest")"
  PAIR_TMP="$(pair_on "$T_CONSUMER/$SELF_REL")"
  printf '\n%s\n' "$PAIR_TMP" >> "$T_REPDIR/sections/1.md"
  printf '%s' "$(edit_json "$T_REPDIR/sections/1.md" "$PAIR_TMP")" | hook_f "$T_HOOK" "$T_PHYS" >"$OUT" 2>"$ERR"
  RC=$?; ip_rc "$RC" "the /tmp world" "$ERR"
  case "$T_CONSUMER" in /tmp/*) T_LOGICAL=1 ;; *) T_LOGICAL=0 ;; esac
  if [ "$T_LOGICAL" = 1 ] && [ "$T_DOCLINE" = "$T_PHYS/$SELF_REL" ] && [ "$T_PHYS" != "$T_CONSUMER" ] \
     && [ "$RC" = 0 ] && [ ! -s "$ERR" ]; then
    ok "section copy, the document spelled /tmp/... with the manifest and project dir at /private/tmp/... -> exit 0"
  else
    bad "the /tmp spelling of a /private/tmp document exited $RC (manifest '$T_DOCLINE', project dir '$T_PHYS', command under '$T_CONSUMER')"
  fi
else
  printf '  n/a   the /tmp spelling: /tmp is not a symlink on this host, so A44 and A45 carry the mechanism\n'
fi

# A47: NEAR-MISS through the ancestor alias -- the same basename in ANOTHER directory. The
# canonical directory differs, so it is a different file and is witnessed.
PAIR_ALIAS_OTHER="$(pair_on "$ALIAS/_bmad-output/planning-artifacts/s2/prd.md" 91)"
printf '\n%s\n' "$PAIR_ALIAS_OTHER" >> "$S1"
fire_pd "$PD_PHYS" "$(edit_json "$S1" "$PAIR_ALIAS_OTHER")"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && [ -f "$ALIAS/_bmad-output/planning-artifacts/s2/prd.md" ]; then
  ok "section copy, another prd.md spelled through the ancestor alias -> exit 2 (a different directory)"
else
  bad "another directory's prd.md through the ancestor alias exited $RC (expected 2) — the canonical spelling acquits a different file"
fi

# A48: NEAR-MISS through an in-project link to the OTHER directory.
PAIR_LNK_OTHER="$(pair_on "lnk2/prd.md" 92)"
sec_write "$S1" "$PAIR_LNK_OTHER"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && [ -L "$CONSUMER/lnk2" ]; then
  ok "section copy, lnk2/prd.md linking to another directory -> exit 2"
else
  bad "a directory link to another prd.md exited $RC (expected 2) — the canonical spelling is keyed on the basename alone"
fi

# A49: NEAR-MISS in the document's OWN directory, through the same link: a different basename is a
# different file, though its directory canonicalises to the document's.
printf '# notes\n' > "$CONSUMER/_bmad-output/planning-artifacts/s1/notes.md"
PAIR_LNK_SIB="$(pair_on "lnk/notes.md" 93)"
sec_write "$S1" "$PAIR_LNK_SIB"
if [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" && [ -f "$CONSUMER/lnk/notes.md" ]; then
  ok "section copy, lnk/notes.md beside the document -> exit 2 (same directory, another file)"
else
  bad "a sibling of the document through the link exited $RC (expected 2) — the canonical spelling is keyed on the directory alone"
fi

# --- A50-A53: THE SECTION-COPY REFUSAL UNDER ANOTHER SPELLING ------------------------------------
# A38 refuses a part pair naming the split's sections/ dir by its three literal spellings. A command
# reaching the same file through a symlink matched none of them: accepted, 0 bytes of stderr, and
# `--assemble` then removed the file the joined record re-runs against. Every arm writes into part
# 3.md, which no earlier arm touches, silent near-misses first, and each pair records its OWN output
# so a payload line cannot touch another arm's pair. The two offenders REPRODUCE (4 and 1 under the
# real validator, A38's control), so exit 2 is the path and never a stale count.
P3="$REPDIR/3.md"
SEC2="_bmad-output/planning-artifacts/s1/shards/prd-repair-p1/sections/2.md"
# A sibling of sections/ whose name EXTENDS it, carrying a reproducing copy: the near-miss for a
# prefix test that forgets the `/`.
mkdir -p "$REPDIR/sections.bak"; cp "$REPDIR/sections/2.md" "$REPDIR/sections.bak/2.md"
ln -s _bmad-output/planning-artifacts/s1/shards/prd-repair-p1/sections "$CONSUMER/seclnk"
sec_pair() { printf '```derived\n$ grep -c %s %s\n%s\n```' "'$1'" "$2" "$3"; }

# A52: NEAR-MISS -- the reproducing pair over sections.bak/2.md, through the ancestor alias.
PAIR_BAK="$(sec_pair 'scope item' "$ALIAS/_bmad-output/planning-artifacts/s1/shards/prd-repair-p1/sections.bak/2.md" 4)"
printf '\n%s\n' "$PAIR_BAK" >> "$P3"
fire_pd "$PD_PHYS" "$(edit_json "$P3" "$PAIR_BAK")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$P3" "$PAIR_BAK" && [ -f "$REPDIR/sections.bak/2.md" ]; then
  ok "repair part, a reproducing pair over sections.bak/2.md through the ancestor alias -> exit 0 (outside sections/)"
else
  bad "a reproducing part pair over sections.bak/ through an alias exited $RC (expected 0) — the aliased refusal is a prefix match without the slash"
fi

# A53: NEAR-MISS -- the DOCUMENT through the ancestor alias, in the part: exempt (BL-380), not doomed.
PAIR_PDOC="$(pair_on "$ALIAS/$SELF_REL" 81)"
printf '\n%s\n' "$PAIR_PDOC" >> "$P3"
fire_pd "$PD_PHYS" "$(edit_json "$P3" "$PAIR_PDOC")"
if [ "$RC" = 0 ] && [ ! -s "$ERR" ] && seeded "$P3" "$PAIR_PDOC"; then
  ok "repair part, the document spelled through the ancestor alias -> exit 0 (exempt, not the section copy)"
else
  bad "the document through an alias in a repair part exited $RC (expected 0) — the aliased refusal or the part's canonical exemption is wrong"
fi

# A50: THE OFFENDER -- sections/2.md through the ancestor alias, harness handing the physical dir.
PAIR_SECALIAS="$(sec_pair 'scope item' "$ALIAS/$SEC2" 4)"
printf '\n%s\n' "$PAIR_SECALIAS" >> "$P3"
fire_pd "$PD_PHYS" "$(edit_json "$P3" "$PAIR_SECALIAS")"
if [ "$RC" = 2 ] && grep -q 'reads the section copy' "$ERR" && grep -q 'prd-repair-p1/3.md:' "$ERR" \
   && [ "$ALIAS/$SEC2" != "$PD_PHYS/$SEC2" ]; then
  ok "repair part, a reproducing pair over sections/2.md through the ancestor alias -> exit 2 'reads the section copy'"
else
  bad "the section copy reached via an aliased root exited $RC (expected 2 'reads the section copy') — a doomed pair is accepted under another spelling"
fi

# A51: THE OFFENDER -- a relative link whose target IS the sections/ dir.
PAIR_SECLNK="$(sec_pair 'second scope' "seclnk/2.md" 1)"
sec_write "$P3" "$PAIR_SECLNK"
if [ "$RC" = 2 ] && grep -q 'reads the section copy' "$ERR" && grep -q 'seclnk/2.md' "$ERR" && [ -L "$CONSUMER/seclnk" ]; then
  ok "repair part, a reproducing pair over seclnk/2.md (a link to sections/) -> exit 2 'reads the section copy'"
else
  bad "the section copy reached via a link into sections/ exited $RC (expected 2 'reads the section copy') — a doomed pair is accepted under another spelling"
fi

# --- A54-A61: A RECORD'S RE-DERIVATION IS JUDGED WITH THE GATE'S SUPERSESSION (BL-727) ----------
# The mask sits under a `mktemp -d` parent, where `is_record` never holds, and it blanks every pair
# the write did not touch -- including the LATER copy that supersedes a touched earlier one. So the
# hook passes the real file as AI_DLC_DERIV_SUPERSEDE_FROM and the validator reads the record test
# and the later copies from it. Eight rows, each in its own file so no row's payload touches
# another's pairs: A54-A57 are re-derivations the gate passes (exit 0, silent), A58-A61 are writes
# the gate fails (exit 2, FAIL (STALE) at the cited line). Every row also runs the GATE -- the real
# validator, env unset, on the real file -- so a silent arm proves its file really holds a
# superseded stale pair (SUPERSEDED, rc 0), and a refusing arm proves the gate agrees (rc 1).
SUP_PA="_bmad-output/planning-artifacts"
sup_path() { # <row> -> the row's file, relative to the project
  case "$1" in
    7) printf '%s/s1/sup7-live.md' "$SUP_PA" ;;
    8) printf '%s/sup8-repair-p1.md' "$SUP_PA" ;;
    *) printf '%s/s1/sup%s-repair-p1.md' "$SUP_PA" "$1" ;;
  esac
}
sup_body() { # <row> -> the file as it stands after the write
  case "$1" in
    1|4|7|8) printf '# r\n\n```derived\n$ echo alpha\nbeta\n```\n\nlater\n\n```derived\n$ echo alpha\nalpha\n```\n' ;;
    2) printf '# r\n\n```derived\n$ echo alpha\nbeta2\n```\n\nlater\n\n```derived\n$ echo alpha\nalpha\n```\n' ;;
    3) printf '# r\n\n```derived\n$ echo one\n1\n```\n\nlater\n\n```derived\n$ echo one\none\n```\n\n```derived\n$ echo 1\n1\n```\n' ;;
    5) printf '# r\n\n```derived\n$ echo gamma\ndelta\n```\n' ;;
    6) printf '# r\n\n```derived\n$ echo alpha\nalpha\n```\n\nlater\n\n```derived\n$ echo alpha\nbeta\n```\n' ;;
  esac
}
sup_payload() { # <row> -> the text the write carried
  case "$1" in
    1|7|8) printf 'later\n\n```derived\n$ echo alpha\nalpha\n```' ;;
    2) printf 'beta2' ;;
    3) printf '```derived\n$ echo 1\n1\n```' ;;
    4|6) printf '```derived\n$ echo alpha\nbeta\n```' ;;
    5) printf '```derived\n$ echo gamma\ndelta\n```' ;;
  esac
}
sup_line() { # <row> -> the line the hook must cite as stale, 0 for a silent row
  case "$1" in 1|2|3|4) echo 0 ;; 6) echo 11 ;; *) echo 4 ;; esac
}
sup_fire() { # <project dir> <row> -> write the row's file, fire that project's hook with its Edit
  mkdir -p "$(dirname "$1/$(sup_path "$2")")"
  sup_body "$2" > "$1/$(sup_path "$2")"
  printf '%s' "$(edit_json "$1/$(sup_path "$2")" "$(sup_payload "$2")")" \
    | hook_f "$1/.claude/hooks/ai-dlc-derivation-capture.sh" "$1" >"$OUT" 2>"$ERR"
  RC=$?; ip_rc "$RC" sup_fire "$ERR"
}
sup_ok() { # <row> -> 0 when the last fire is that row's verdict
  if [ "$(sup_line "$1")" = 0 ]; then
    [ "$RC" = 0 ] && [ ! -s "$ERR" ]
  else
    [ "$RC" = 2 ] && grep -q 'is not backed by' "$ERR" \
      && grep -qF "FAIL (STALE): $(sup_path "$1"):$(sup_line "$1") records an output" "$ERR"
  fi
}
sup_stale_at4() { # <row> -> 0 when the last fire refused the row's EARLIER pair, line 4
  [ "$RC" = 2 ] && grep -qF "FAIL (STALE): $(sup_path "$1"):4 records an output" "$ERR"
}
sup_seeded() { # <project dir> <row> -> 0 when every non-empty payload line is a line of the file
  local l
  while IFS= read -r l; do
    [ -z "$l" ] && continue
    grep -qxF -- "$l" "$1/$(sup_path "$2")" || return 1
  done <<<"$(sup_payload "$2")"
}
sup_gate() { # <project dir> <row> -> GRC and $WORK/sup-gate.txt: the validator, env unset, on the real file
  ( cd "$1" && unset AI_DLC_DERIV_SUPERSEDE_FROM && export AI_DLC_PROJECT_ROOT="$1" \
      && val_f "$1/scripts/ai-dlc/validate-artifact-derivations.sh" "$1/$(sup_path "$2")" ) > "$WORK/sup-gate.txt" 2>&1
  GRC=$?; ip_rc "$GRC" sup_gate "$WORK/sup-gate.txt"
}
SUP_WHAT_1="record, earlier stale \$ echo alpha/beta, Edit appends the correct copy"
SUP_WHAT_2="record, Edit rewrites only the superseded earlier pair's output to beta2"
SUP_WHAT_3="record, earlier superseded pair records 1, Edit adds an unrelated correct \$ echo 1/1"
SUP_WHAT_4="record, a stale copy inserted ABOVE a correct later identical command"
SUP_WHAT_5="record, a stale block with no later copy"
SUP_WHAT_6="record, a STALE later copy appended after a correct earlier one"
SUP_WHAT_7="LIVE document s1/sup7-live.md, earlier stale copy, Edit appends the correct copy"
SUP_WHAT_8="record-named file OUTSIDE s<N>/, earlier stale copy, Edit appends the correct copy"
for _r in 1 2 3 4 5 6 7 8; do
  sup_fire "$CONSUMER" "$_r"
  eval "_w=\$SUP_WHAT_$_r"
  sup_gate "$CONSUMER" "$_r"
  if [ "$(sup_line "$_r")" = 0 ]; then
    if sup_ok "$_r" && sup_seeded "$CONSUMER" "$_r" && [ "$GRC" = 0 ] && grep -q '^SUPERSEDED: ' "$WORK/sup-gate.txt"; then
      ok "A5$((_r + 3)): $_w -> exit 0, silent (the gate: rc 0, SUPERSEDED)"
    else
      bad "A5$((_r + 3)): $_w exited $RC (expected 0, silent; gate rc $GRC, expected 0 with SUPERSEDED): $(head -3 "$ERR")"
    fi
  else
    if sup_ok "$_r" && sup_seeded "$CONSUMER" "$_r" && [ "$GRC" = 1 ]; then
      ok "A$((_r + 53)): $_w -> exit 2, FAIL (STALE) at :$(sup_line "$_r") (the gate: rc 1)"
    else
      bad "A$((_r + 53)): $_w exited $RC (expected 2, FAIL (STALE) at :$(sup_line "$_r"); gate rc $GRC, expected 1): $(head -3 "$ERR")"
    fi
  fi
done

# --- A62-A63: THE JOIN GUARD, at the validator directly ------------------------------------------
# A62: AI_DLC_DERIV_SUPERSEDE_FROM naming a file that does not carry the argument's commands at the
# same lines is a REFUSAL (exit 2), never a verdict. The argument is row 1's file, whose earlier pair
# is stale, so a validator without the guard reads the other file's one command, skips the pre-pass
# and answers FAIL (STALE) at rc 1 -- which is why the arm requires the REFUSED text and no FAIL.
JR_TXT="$WORK/sup-join-refusal.txt"
( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" AI_DLC_DERIV_SUPERSEDE_FROM="$CONSUMER/$(sup_path 5)" \
    && val_f "$VALIDATOR" "$CONSUMER/$(sup_path 1)" ) > "$JR_TXT" 2>&1
JR_RC=$?; ip_rc "$JR_RC" JR_RC "$JR_TXT"
if [ "$JR_RC" = 2 ] && grep -q '^REFUSED: AI_DLC_DERIV_SUPERSEDE_FROM=.* does not carry the commands of ' "$JR_TXT" \
   && ! grep -q 'FAIL (STALE)' "$JR_TXT"; then
  ok "A62: SUPERSEDE_FROM naming a file that does not join the argument -> REFUSED, exit 2, no verdict"
else
  bad "A62: a non-joining SUPERSEDE_FROM exited $JR_RC (expected 2 with the join REFUSED line and no FAIL): $(head -2 "$JR_TXT")"
fi
# A63: the near-miss -- SUPERSEDE_FROM naming the argument itself joins, and supersession fires.
( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" AI_DLC_DERIV_SUPERSEDE_FROM="$CONSUMER/$(sup_path 1)" \
    && val_f "$VALIDATOR" "$CONSUMER/$(sup_path 1)" ) > "$WORK/sup-selfjoin.txt" 2>&1
_sj=$?; ip_rc "$_sj" _sj "$WORK/sup-selfjoin.txt"
if [ "$_sj" = 0 ] && grep -q '^SUPERSEDED: ' "$WORK/sup-selfjoin.txt" && ! grep -q '^REFUSED' "$WORK/sup-selfjoin.txt"; then
  ok "A63: SUPERSEDE_FROM naming the argument itself -> exit 0, SUPERSEDED"
else
  bad "A63: a self-joining SUPERSEDE_FROM exited $_sj (expected 0 with SUPERSEDED): $(head -2 "$WORK/sup-selfjoin.txt")"
fi

# --- A65-A67: THE SUPERSEDE_FROM PRE-CHECK, at the validator directly ----------------------------
# SUPERSEDE_FROM names the ONE real file a single masked argument stands for, so two arguments, or a
# real file that is not there, is refused BEFORE any walk, with its own text. Without the pre-check
# the join guard refuses these too, but under the "does not carry the commands" text and after a
# walk -- so the arms key on the pre-check's own sentence.
SUP_PRE='^REFUSED: AI_DLC_DERIV_SUPERSEDE_FROM=.* needs exactly one file argument and a readable file to read supersession from; no verdict\.$'
# A65: env set + two file arguments -> rc 2, the pre-check text, no verdict.
( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" AI_DLC_DERIV_SUPERSEDE_FROM="$CONSUMER/$(sup_path 1)" \
    && val_f "$VALIDATOR" "$CONSUMER/$(sup_path 1)" "$CONSUMER/$(sup_path 5)" ) > "$WORK/sup-pre-two.txt" 2>&1
_p2=$?; ip_rc "$_p2" _p2 "$WORK/sup-pre-two.txt"
if [ "$_p2" = 2 ] && grep -q "$SUP_PRE" "$WORK/sup-pre-two.txt" && ! grep -q 'FAIL' "$WORK/sup-pre-two.txt"; then
  ok "A65: SUPERSEDE_FROM with two file arguments -> REFUSED by the pre-check, exit 2, no verdict"
else
  bad "A65: SUPERSEDE_FROM with two file arguments exited $_p2 (expected 2 with the pre-check REFUSED line and no FAIL): $(head -2 "$WORK/sup-pre-two.txt")"
fi
# A66: env set to a real file that is not there -> rc 2, the pre-check text, no verdict.
( cd "$CONSUMER" && export AI_DLC_PROJECT_ROOT="$CONSUMER" AI_DLC_DERIV_SUPERSEDE_FROM="$CONSUMER/$SUP_PA/s1/sup-absent.md" \
    && val_f "$VALIDATOR" "$CONSUMER/$(sup_path 1)" ) > "$WORK/sup-pre-missing.txt" 2>&1
_pm=$?; ip_rc "$_pm" _pm "$WORK/sup-pre-missing.txt"
if [ ! -e "$CONSUMER/$SUP_PA/s1/sup-absent.md" ] && [ "$_pm" = 2 ] && grep -q "$SUP_PRE" "$WORK/sup-pre-missing.txt" \
   && ! grep -q 'FAIL' "$WORK/sup-pre-missing.txt"; then
  ok "A66: SUPERSEDE_FROM naming a missing file -> REFUSED by the pre-check, exit 2, no verdict"
else
  bad "A66: SUPERSEDE_FROM naming a missing file exited $_pm (expected 2 with the pre-check REFUSED line and no FAIL): $(head -2 "$WORK/sup-pre-missing.txt")"
fi
# A67: the near-miss -- env UNSET, the same two arguments: the normal walk runs and answers. Row 5's
# pair is stale and row 1's earlier pair is superseded, so the walk's own verdict is rc 1.
( cd "$CONSUMER" && unset AI_DLC_DERIV_SUPERSEDE_FROM && export AI_DLC_PROJECT_ROOT="$CONSUMER" \
    && val_f "$VALIDATOR" "$CONSUMER/$(sup_path 1)" "$CONSUMER/$(sup_path 5)" ) > "$WORK/sup-pre-unset.txt" 2>&1
_pu=$?; ip_rc "$_pu" _pu "$WORK/sup-pre-unset.txt"
if [ "$_pu" = 1 ] && grep -qF "FAIL (STALE): $CONSUMER/$(sup_path 5):4 records an output" "$WORK/sup-pre-unset.txt" \
   && grep -q '^SUPERSEDED: ' "$WORK/sup-pre-unset.txt" && ! grep -q '^REFUSED' "$WORK/sup-pre-unset.txt"; then
  ok "A67: env unset, the same two arguments -> the normal walk (rc 1, SUPERSEDED and FAIL (STALE)), no REFUSED"
else
  bad "A67: env unset with two arguments exited $_pu (expected 1 with SUPERSEDED, FAIL (STALE) at :4 and no REFUSED): $(head -2 "$WORK/sup-pre-unset.txt")"
fi

# --- THE CLI CELLS OF THE HOOK AND THE VALIDATOR (cells.decl) --------------------------------------
# Each subject run as a PROGRAM once per distinct outcome this fixture relies on, and compared with the in-process call on
# the same input: stdout, stderr and exit separately, byte for byte, nothing filtered. Each cell also asserts its own
# outcome, and the passing and refusing cells must differ. Nine cells here; cli-hook-join-refused runs inside A64, where
# the replay stub stands in the validator's place.
CE="$WORK/cli-eq"; mkdir -p "$CE"
cli_same() { # <id> -> 0 when stdout, stderr and exit of the two sides are each byte-identical
  cmp -s "$CE/$1.ip.out" "$CE/$1.cl.out" && cmp -s "$CE/$1.ip.err" "$CE/$1.cl.err" && cmp -s "$CE/$1.ip.rc" "$CE/$1.cl.rc"
}
cli_twin() { printf 'in-process rc=%s out=[%s] err=[%s] / program rc=%s out=[%s] err=[%s]' "$(cat "$CE/$1.ip.rc")" "$(head -c 300 "$CE/$1.ip.out")" \
  "$(head -c 300 "$CE/$1.ip.err")" "$(cat "$CE/$1.cl.rc")" "$(head -c 300 "$CE/$1.cl.out")" "$(head -c 300 "$CE/$1.cl.err")"; }
hook_eqv() { # <cell-id> <json> -> $CE/<id>.{ip,cl}.{out,err,rc}; 0 when the sides agree
  local id="$1" r
  printf '%s' "$2" > "$CE/$id.json"
  hook_f "$HOOK" "$CONSUMER" < "$CE/$id.json" > "$CE/$id.ip.out" 2> "$CE/$id.ip.err"; r=$?
  ip_rc "$r" "$id" "$CE/$id.ip.err"; echo "$r" > "$CE/$id.ip.rc"
  CLAUDE_PROJECT_DIR="$CONSUMER" FXCELL="$id" bash "$HOOK" < "$CE/$id.json" > "$CE/$id.cl.out" 2> "$CE/$id.cl.err"; echo "$?" > "$CE/$id.cl.rc"
  cli_same "$id"
}
val_env() { # <project root, or empty> <supersede-from, or empty>: both sides' environment, set in the side's own subshell
  unset CLAUDE_PROJECT_DIR AI_DLC_PROJECT_ROOT AI_DLC_DERIV_SUPERSEDE_FROM
  [ -z "$1" ] || export AI_DLC_PROJECT_ROOT="$1"
  [ -z "$2" ] || export AI_DLC_DERIV_SUPERSEDE_FROM="$2"
}
val_eqv() { # <cell-id> <validator copy> <cwd> <root> <supersede-from> [args...] -> as hook_eqv
  local id="$1" v="$2" cwd="$3" root="$4" from="$5" r; shift 5
  ( cd "$cwd" && val_env "$root" "$from" && val_f "$v" "$@" ) > "$CE/$id.ip.out" 2> "$CE/$id.ip.err"; r=$?
  ip_rc "$r" "$id" "$CE/$id.ip.err"; echo "$r" > "$CE/$id.ip.rc"
  ( cd "$cwd" && val_env "$root" "$from" && FXCELL="$id" bash "$v" "$@" ) > "$CE/$id.cl.out" 2> "$CE/$id.cl.err"; echo "$?" > "$CE/$id.cl.rc"
  cli_same "$id"
}
cli_is() { [ "$(cat "$CE/$1.cl.rc")" = "$2" ]; } # <id> <status> -> 0 when the program exited <status>
cli_say() { # <status of the cell's test> <id> <what>
  if [ "$1" = 0 ]; then ok "$2: $3, the program and the in-process call byte-identical (stdout, stderr, exit)"
  else bad "$2: the program and the in-process call differ, or the outcome is not '$3' ($(cli_twin "$2"))"; fi
}
printf '# c\n\n%s\n' "$PAIR_FRESH_B" > "$WORK/cli-fresh.md"
hook_eqv cli-hook-silent "$(edit_json "$ART" "$PAIR_FRESH_B")" && cli_is cli-hook-silent 0 \
  && [ ! -s "$CE/cli-hook-silent.cl.out" ] && [ ! -s "$CE/cli-hook-silent.cl.err" ]
cli_say "$?" cli-hook-silent "the hook on a reproducing pair, exit 0 and silent"
hook_eqv cli-hook-stale "$(edit_json "$ART" "$PAIR_STALE_A")" && cli_is cli-hook-stale 2 && grep -q 'is not backed by' "$CE/cli-hook-stale.cl.err"
cli_say "$?" cli-hook-stale "the hook on a stale pair, exit 2 'is not backed by'"
hook_eqv cli-hook-unrun "$(write_json "$CAP_DIR/unrun-only.md")" && cli_is cli-hook-unrun 2 \
  && grep -q 'did not run to' "$CE/cli-hook-unrun.cl.err" && grep -q '^UNRUN: ' "$CE/cli-hook-unrun.cl.err"
cli_say "$?" cli-hook-unrun "the hook on a pair that did not run to completion, exit 2 with the UNRUN line"
val_eqv cli-val-pass "$VALIDATOR" "$CONSUMER" "$CONSUMER" "" "$WORK/cli-fresh.md" && cli_is cli-val-pass 0 \
  && [ -s "$CE/cli-val-pass.cl.out" ] && ! grep -q 'FAIL' "$CE/cli-val-pass.cl.out"
cli_say "$?" cli-val-pass "the validator on a reproducing file, exit 0"
val_eqv cli-val-stale "$VALIDATOR" "$CONSUMER" "$CONSUMER" "" "$OPN_ART" && cli_is cli-val-stale 1 \
  && cat "$CE/cli-val-stale.cl.out" "$CE/cli-val-stale.cl.err" > "$CE/stale.both" && grep -q '^FAIL (STALE): ' "$CE/stale.both"
cli_say "$?" cli-val-stale "the validator on a stale file, exit 1 FAIL (STALE)"
val_eqv cli-val-usage "$VALIDATOR" "$CONSUMER" "$CONSUMER" "" && cli_is cli-val-usage 2 && grep -q '^usage: ' "$CE/cli-val-usage.cl.err"
cli_say "$?" cli-val-usage "the validator with no operand, exit 2 usage"
val_eqv cli-val-noroot "$NR_VAL" "$NOROOT" "" "" "$ART" && cli_is cli-val-noroot 2 \
  && grep -q '^ERROR: cannot resolve the project root' "$CE/cli-val-noroot.cl.err"
cli_say "$?" cli-val-noroot "the validator where no root resolves, exit 2 naming the root"
val_eqv cli-val-unrun "$VALIDATOR" "$CONSUMER" "$CONSUMER" "" "$CAP_DIR/unrun-only.md" && cli_is cli-val-unrun 2 \
  && cat "$CE/cli-val-unrun.cl.out" "$CE/cli-val-unrun.cl.err" > "$CE/unrun.both" && grep -q '^UNRUN: ' "$CE/unrun.both"
cli_say "$?" cli-val-unrun "the validator on a pair that did not run to completion, exit 2 UNRUN"
val_eqv cli-val-supersede-refused "$VALIDATOR" "$CONSUMER" "$CONSUMER" "$CONSUMER/$(sup_path 5)" "$CONSUMER/$(sup_path 1)" \
  && cli_is cli-val-supersede-refused 2 \
  && cat "$CE/cli-val-supersede-refused.cl.out" "$CE/cli-val-supersede-refused.cl.err" > "$CE/sup.both" \
  && grep -q '^REFUSED: AI_DLC_DERIV_SUPERSEDE_FROM=' "$CE/sup.both"
cli_say "$?" cli-val-supersede-refused "the validator handed a SUPERSEDE_FROM that does not join, exit 2 REFUSED"

# --- A64: the hook's join-guard arm is a fail-open, and it SAYS so -------------------------------
# A join REFUSED is hook/validator drift no author can repair, so the hook exits 0 -- but a silent
# fail-open reads exactly like a pass, so the hook names the refusal and the gate backstop. On exit
# 0 a PostToolUse hook's stderr never reaches the model, so the line goes out as additionalContext
# JSON on stdout, and stderr stays empty. The LAST line of additionalContext is compared, so a world
# carrying the provenance library (which prepends its marker line) still matches.
# The validator's REAL refusal (A62's capture) is replayed by a stub: the hook builds its mask from
# the file it names, so the real join cannot be broken through it.
sup_replay() { # <captured text> <status> <dest> -> a stub validator replaying them
  { printf '#!/bin/sh\ncat <<'"'"'REFUSAL'"'"' >&2\n'; cat "$1"; printf 'REFUSAL\nexit %s\n' "$2"; } > "$3"
}
sup_jg_ok() { # -> 0 when the last fire is the join-guard verdict: exit 0, stderr empty, the JSON on stdout
  local ev ctx
  [ "$RC" = 0 ] && [ ! -s "$ERR" ] || return 1
  ev="$(jq -r '.hookSpecificOutput.hookEventName // empty' "$OUT" 2>/dev/null)" || return 1
  [ "$ev" = PostToolUse ] || return 1
  ctx="$(jq -r '.hookSpecificOutput.additionalContext // empty' "$OUT" 2>/dev/null)" || return 1
  grep -q "^AI/DLC derivation capture: the write-time check could not run -- the validator refused the supersession input (REFUSED: AI_DLC_DERIV_SUPERSEDE_FROM=.* does not carry the commands of .*); this edit was NOT checked, and the gate re-runs the file\.\$" <<<"$(tail -n 1 <<<"$ctx")"
}
cp "$VALIDATOR" "$WORK/validator.bak"
sup_replay "$JR_TXT" "$JR_RC" "$VALIDATOR"
sup_fire "$CONSUMER" 1
# cli-hook-join-refused: both sides while the stub stands (its outcome is read after A64, whose streams are $OUT and $ERR).
hook_eqv cli-hook-join-refused "$(edit_json "$CONSUMER/$(sup_path 1)" "$(sup_payload 1)")"; _jq=$?
cp "$WORK/validator.bak" "$VALIDATOR"
if [ "$JR_RC" = 2 ] && sup_jg_ok && ! grep -q 'did not run to' "$ERR"; then
  ok "A64: a join-guard REFUSED from the validator -> exit 0, stderr empty, PostToolUse additionalContext on stdout naming the refusal and the gate"
else
  bad "A64: a replayed join REFUSED (capture rc $JR_RC) gave hook rc $RC with stdout: $(head -c 300 "$OUT") stderr: $(head -2 "$ERR") -- expected exit 0, empty stderr and the 'could not run' additionalContext"
fi
[ "$_jq" = 0 ] && cli_is cli-hook-join-refused 0 && [ ! -s "$CE/cli-hook-join-refused.cl.err" ] \
  && grep -q 'PostToolUse' "$CE/cli-hook-join-refused.cl.out" && grep -q 'could not run' "$CE/cli-hook-join-refused.cl.out"
cli_say "$?" cli-hook-join-refused "the hook on a join-guard REFUSED, exit 0 with the PostToolUse JSON on stdout"
if [ "$(cat "$CE/cli-hook-silent.cl.rc")" != "$(cat "$CE/cli-hook-stale.cl.rc")" ] \
   && ! cmp -s "$CE/cli-hook-silent.cl.out" "$CE/cli-hook-join-refused.cl.out" && ! cmp -s "$CE/cli-hook-stale.cl.err" "$CE/cli-hook-unrun.cl.err" \
   && [ "$(cat "$CE/cli-val-pass.cl.rc")" != "$(cat "$CE/cli-val-stale.cl.rc")" ] && [ "$(cat "$CE/cli-val-stale.cl.rc")" != "$(cat "$CE/cli-val-usage.cl.rc")" ]; then
  ok "cli cells discriminate: the passing and the refusing cells of the hook and of the validator differ"
else
  bad "cli cells do not discriminate: a passing and a refusing cell gave the same answer"
fi

# --- A14: the artifact is not modified by the hook ----------------------------
# The rejected design overwrote the recorded output with the captured one. It must
# stay rejected: a wrong COMMAND would then be silently paired with its own real
# output and read as machine-verified forever.
fire "$(edit_json "$ART" "$PAIR_STALE_A")"
if grep -q '^99$' "$ART"; then
  ok "the hook does not rewrite the artifact — the author reconciles, the hook does not launder"
else
  bad "the artifact's recorded output changed under the hook — overwrite is the rejected design"
fi
report_end derivation-capture
