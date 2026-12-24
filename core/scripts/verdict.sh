#!/usr/bin/env bash
# verdict.sh -- run a validator, print ONE decisive line, exit with ITS code.
#
# WHY THIS EXISTS. The validators print their working: section headers, per-check
# PASS lines, remediation prose. That is right for a human reading a gate failure
# and wrong for a lead that needs a verdict. So the lead wraps them:
#
#     bash scripts/ai-dlc/validate-artifact-budget.sh --only pipeline-snapshot.md 2>&1 \
#       | grep -E 'warn|OVER|PASS' | head -2
#
# Measured on the reference consumer's S289 implementation phase: 71 such calls,
# ~26k resident tokens of tool-call parameter spent hand-rolling output filters.
# Every one of them a fresh grep, none of them the same, several of them wrong.
#
# THE TRAP THIS CLOSES. `cmd | grep ...` takes the exit status of GREP, not of
# `cmd`. S289 shipped a fix for exactly this ("the harness could print FAIL and
# exit 0") -- a validator that failed loudly and reported success, because its
# status died in a pipe. This script NEVER pipes the validator. It captures the
# status directly, and the status it exits with is the validator's own.
#
# USAGE
#   scripts/ai-dlc/verdict.sh <validator> [args...]
#   scripts/ai-dlc/verdict.sh --all                  # every validator that needs no args
#
# OUTPUT
#   PASS  <validator>
#         <the measurement lines, verbatim, up to AI_DLC_VERDICT_LINES>
#   FAIL  <validator>
#         <the failing lines, verbatim, up to AI_DLC_VERDICT_LINES>
#         … <n> more matching line(s); run scripts/ai-dlc/<validator> directly for all
#
# Each surfaced line is the validator's own line behind six spaces AND its `grep -n` line
# number: `      19:LATE  ...`. A reader that greps this output with a pattern anchored on
# the token (`^[[:space:]]*LATE`) reads 0 against it; match after the `<n>:` prefix instead.
#
# THE TRUNCATION NOTICE. A filter that keeps fewer lines than it matched says so, with n =
# matched - shown, both counted on the filter's OWN match set (one grep, captured whole, then
# cut). Measured on graph: a LATE verdict showed 5 of its 16 rows and nothing said the list
# was cut. No notice is printed when
# everything matched was shown.
#
# A PASS LINE MUST CARRY EVIDENCE OF A RUN. It used to be `PASS  <validator>` and
# nothing else -- content-free, and therefore derivable from the command alone.
# That is not a theoretical hazard. Measured in the reference consumer at gate
# `story-20260722T014002Z`: Check 14's evidence cell read
#
#     Budget validator: `PASS  validate-artifact-budget.sh` (exit 0).
#
# while the snapshot it names measured 126% of budget at the commit before that
# gate and 212% at the commit after -- the validator exits 1 at both, and at every
# commit in between. gate-validation.md Check 14 asks the lead to "paste the
# validator's verdict line verbatim" and Check 15 rejects a cell that is `-` or "a
# restatement like 'budget OK'". Both were satisfied by a string a lead can
# transcribe out of the instruction without ever running anything.
#
# Every check that passed honestly at that same gate cited run-specific content:
# `36 manifest ids / 36 anchors`, `digest=e1254177c37c8e23`, `1 block(s)` (was 0).
# None of those can be written without the run. So: surface the validator's own
# measurement on PASS, the same way failing lines are surfaced on FAIL. The cell
# then carries a number, and a number joins -- against the file on disk, by the
# reader or by a script.
#
# EXIT
#   The validator's own exit code, unmodified. 64 for a usage error here.
#
# ENV
#   AI_DLC_VERDICT_LINES   lines to echo under a verdict     (default 6)
#   AI_DLC_SCRIPTS_DIR     where validators live           (default: this dir)

vrd_main() {
set -u

LINES="${AI_DLC_VERDICT_LINES:-6}"
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SCRIPTS_DIR="${AI_DLC_SCRIPTS_DIR:-$SELF_DIR}"

if [ $# -lt 1 ]; then
  echo "FAIL: usage: ${BASH_SOURCE[0]} <validator> [args...]   (or --all)" >&2
  exit 64
fi

# ---------------------------------------------------------------------------
# show_hits <match set> <validator name> -> the first LINES lines of the match set,
# indented, and one notice line when the set holds more than that. The count is taken on
# the same captured set that is cut, never by a second grep over anything.
# ---------------------------------------------------------------------------
show_hits() {
  _n="$(printf '%s\n' "$1" | wc -l | tr -d ' ')"
  printf '%s\n' "$1" | head -n "$LINES" | sed 's/^/      /'
  [ "$_n" -le "$LINES" ] || printf '      … %d more matching line(s); run scripts/ai-dlc/%s directly for all\n' "$((_n - LINES))" "$2"
}

# ---------------------------------------------------------------------------
# run_one <validator> [args...] -> prints one verdict line (+ failing lines),
# returns the validator's status.
# ---------------------------------------------------------------------------
run_one() {
  v="$1"; shift

  # Accept a bare name, a name.sh, or a path.
  case "$v" in
    */*) target="$v" ;;
    *.sh|*.js) target="${SCRIPTS_DIR}/${v}" ;;
    *)   target="${SCRIPTS_DIR}/${v}.sh" ;;
  esac

  if [ ! -f "$target" ]; then
    echo "FAIL  ${v}"
    echo "      no such validator: $target"
    return 64
  fi

  name="$(basename "$target")"
  out="$(mktemp)" || return 70

  # THE WHOLE POINT: status is taken from the command itself. No pipe, no
  # process substitution, no `| tee`. Anything that puts the validator on the
  # left of a `|` hands its status to the right-hand side and loses it.
  case "$target" in
    *.js) ( node "$target" "$@" ) >"$out" 2>&1 ;;
    *)    ( bash "$target" "$@" ) >"$out" 2>&1 ;;
  esac
  rc=$?

  if [ "$rc" -eq 0 ]; then
    echo "PASS  ${name}"
    # Surface the measurement, not the transcript. The validators print their
    # working; what belongs in a gate-log evidence cell is the line carrying the
    # number they measured. `ok` / `warn` are validate-artifact-budget.sh's
    # per-artifact lines; `OK:` and `PASS` are the other validators' summary
    # forms.
    #
    # SILENCE IS A LEGITIMATE PASS. A validator that prints nothing matchable --
    # or nothing at all, or was run --quiet -- still passed, and rendering that
    # as an error or as empty output would break every caller that reads this as
    # a verdict. The bare line above is the floor; these lines are additive.
    #
    # `OVER` AND `WARN:` BELONG IN THE rc=0 SET, NOT ONLY THE rc!=0 SET. A run under
    # --warn-only reports over-budget artifacts and still exits 0 by contract, so keying
    # the evidence on rc alone renders `PASS <name>` over a run that listed breaches and
    # surfaces neither the count nor the rows. That is the same false-clean surface the
    # reference consumer filed against the budget script's own summary line
    # (PC-S303-BUDGET-SCRIPT-PASS-LINE-UNCONDITIONAL), one layer out. No core call site
    # pairs verdict.sh with --warn-only today; this closes the path before one does.
    #
    # `FUTURE` IS IN BOTH SETS. validate-artifact-budget.sh names each snapshot stamp later
    # than the clock on a `FUTURE` row, and those rows are the lines the lead must rewrite.
    # Absent from the alternation, the lead saw a FAIL line naming no stamp, and cleared it
    # by trimming the future lines into the history file. Only that validator prints the
    # token, so every other caller's output is unchanged.
    #
    # `BACKDATED` IS IN BOTH SETS FOR THE SAME REASON: its FAIL line says "re-stamp each row
    # below", and without the token the rows it names never reach the lead.
    #
    # `LATE` IS IN BOTH SETS FOR THE SAME REASON: each LATE row names the ts to copy into its
    # dispatched-at cell, and without the token the value never reaches the lead.
    #
    # `SKIP` IS IN BOTH SETS, AND THIS IS THE SET IT MATTERS IN. A SKIP line says an arm judged
    # nothing (validate-artifact-budget.sh: no spawn ledger, no jq, no resolver beside it, or
    # in-flight rows whose agent cell does not resolve in this session), and the run still
    # exits 0. Absent from the alternation, the lead saw `PASS` over an arm that never ran,
    # which is a check that reads as passing when it did not run. Every emitter is conditional
    # and only that validator prints the token, so every other caller's output is unchanged.
    ok_hits="$(grep -nE '^[[:space:]]*(ok|warn|OK:|PASS|WARN|OVER|FUTURE|BACKDATED|SKIP|LATE)' "$out" 2>/dev/null)"
    [ -z "$ok_hits" ] || show_hits "$ok_hits" "$name"
  else
    echo "FAIL  ${name}  (rc=${rc})"
    # Surface the lines that carry the failure, not the whole transcript. If the
    # validator names no FAIL line, show the tail rather than nothing -- a
    # non-zero status with no explanation must never render as silence.
    #
    # `SKIP` is here too. A failing run can carry an arm that judged nothing beside the one
    # that refused, and the lead fixing the refusal must also see what was never judged, or
    # the re-run PASS hides it. The cost is a line of the cap, and the truncation notice
    # makes that cost visible instead of letting a SKIP push a FAIL row out unannounced.
    # validate-artifact-budget.sh prints its FUTURE verdict before any SKIP line, so the
    # stamp remedy is never the line a SKIP pushes out.
    hits="$(grep -nE '^[[:space:]]*(FAIL|ERROR|OVER|WARN|warn|FUTURE|BACKDATED|SKIP|LATE)' "$out" 2>/dev/null)"
    if [ -n "$hits" ]; then
      show_hits "$hits" "$name"
    else
      # No notice here: the tail is the transcript's last lines, not a match set, so there is
      # no "more matching" to count, and the lines above it are prose the filter found nothing
      # in.
      tail -n "$LINES" "$out" 2>/dev/null | sed 's/^/      /'
    fi
  fi

  ( rm -f "$out" ) 2>/dev/null || true
  return "$rc"
}

# ---------------------------------------------------------------------------
if [ "$1" = "--all" ]; then
  # Only the validators that are meaningful with no arguments. The rest need a
  # sprint number, a transcript, or a target file, and guessing one would be a
  # check that cannot fail -- worse than no check at all.
  WORST=0
  for v in validate-artifact-budget.sh validate-compact-window.sh \
           validate-reattach-budget.sh validate-layer-entries.sh; do
    [ -f "${SCRIPTS_DIR}/${v}" ] || continue
    run_one "$v" || WORST=$?
  done
  exit "$WORST"
fi

run_one "$@"
exit $?
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vrd_main "$@"
