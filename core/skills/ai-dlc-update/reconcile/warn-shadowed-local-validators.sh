#!/usr/bin/env bash
# warn-shadowed-local-validators.sh — flag a local validator fork whose divergence has
# been upstreamed, so the operator re-evaluates whether to retire it.
#
# WHY THIS EXISTS. A consumer that could not run a stock core validator (its CI lived
# elsewhere, its schema carried a consumer-only field) forked it into
# `scripts/ai-dlc-local/X.sh` and filed the generalizable delta as a push-candidate ledger
# entry. When that entry is later ADOPTED UPSTREAM, the fork's reason for existing may be
# gone — stock core now covers the case — but nothing says so. The fork sits beside its
# now-upstreamed twin indefinitely, and the next reader cannot tell a still-needed local
# adaptation from a stale one. This is the twin of ledger-reverify.sh's CLOSE-CANDIDATE and
# layer-drift.sh's EXTENSION-RETIRE-CANDIDATE: a mechanical signal the OPERATOR confirms.
#
# WHAT IT DOES NOT DO. It does not delete anything, and it never blocks. Retiring a fork
# needs a covers-my-case judgment this script cannot make — the upstream may cover only
# PART of the fork's divergence (a consumer-specific remainder can legitimately survive).
# It emits the SIGNAL; the operator reads the fork against stock core and decides.
#
# THE LINK. A ledger entry is CLOSED when it carries `ADOPTED UPSTREAM` (the annotation
# ledger-reverify.sh's CLOSE-CANDIDATE tells the operator to add). An entry names the
# validator it concerns by its `.sh` basename (in its title and its `verify:` line, e.g.
# `core/scripts/validate-ci-gates.sh`). A fork is a retire-candidate when: the entry naming
# its basename is CLOSED, AND a fork of that basename exists under the local dir, AND a core
# validator of that basename exists (so the fork genuinely shadows stock core, not some
# unrelated script). The last two conditions filter the `.sh` tokens that appear in prose.
#
# Usage:  warn-shadowed-local-validators.sh [--root R] [--ledger L] [--local-dir D] [--core-dir C]
# Output: TSV — STATUS<TAB>FORK-PATH<TAB>DETAIL, one RETIRE-CANDIDATE per shadowed fork.
# Exit:   0 on every CLASSIFICATION, including "nothing to report" — this is a classifier, not a
#         gate, and the signal never blocks on what it finds. 2 when it could not classify at all:
#         a bad argument, an unresolvable root, an unsourceable lib.sh, a close grammar
#         `ledger_close_awk` refused to lift, a lib.sh entry emitter that did not run or emitted
#         nothing, a closed-entry scan that did not run, or a basename set or fork walk that could
#         not be staged (each with a `REFUSED —` line on stderr). That distinction is the contract — a caller must be
#         able to tell "no forks are shadowed" from "this never ran", and those are the same empty
#         output. This line read `0 ALWAYS` while three `exit 2` paths already existed.
#
# The whole program is ws_main, so a fixture can SOURCE this file and call it in process; nothing above
# the guard at the end runs in the sourcing shell except that definition. Inside ws_main,
# BASH_SOURCE[0] is still this file, so SELF and the siblings resolve beside it either way.
ws_main() {
set -uo pipefail
# GLOBBING OFF: every consumer path is read through consumer-read.sh, and an unquoted expansion
# must never resolve names against the caller's cwd.
set -f

ROOT=""; LEDGER=""; LOCAL_DIR=""; CORE_DIR=""
while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --root)      ROOT="${2:-}"; shift 2 ;;
    --ledger)    LEDGER="${2:-}"; shift 2 ;;
    --local-dir) LOCAL_DIR="${2:-}"; shift 2 ;;
    --core-dir)  CORE_DIR="${2:-}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "$1 needs a value" >&2; exit 2; }
done

# Resolve the consumer root by walking UP for a marker when not given — the same
# self-location every core validator uses, never a fixed hop count.
ai_dlc_resolve_root() {
  local d="$1"
  while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
    if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then
      printf '%s\n' "$d"; return 0
    fi
    d="$(dirname "$d")"
  done
  return 1
}
if [ -z "$ROOT" ]; then
  case "${BASH_SOURCE[0]}" in */*) SELF_DIR="${BASH_SOURCE[0]%/*}"; SELF_DIR="${SELF_DIR:-/}" ;; *) SELF_DIR=. ;; esac
  SELF_DIR="$(cd "$SELF_DIR" && pwd)"
  ROOT="$(ai_dlc_resolve_root "$SELF_DIR" || true)"
  [ -n "$ROOT" ] || ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
fi
[ -n "$ROOT" ] || { echo "ERROR: cannot resolve the consumer root; pass --root" >&2; exit 2; }

[ -n "$LEDGER" ]    || LEDGER="${ROOT}/_bmad-output/ai-dlc-update/push-candidate-ledger.md"
# The consumer machinery home. DECLARED in setup-sites.md's `consumer_machinery_home:`,
# not chosen here — this skill's HARD CONSTRAINT forbids reading core-manifest.md at
# runtime, so the value is a copy, and `validate-enforcement-map.sh` I43 binds this literal
# to every other spelling in both directions. It was five independent spellings joined by
# nothing until v0.194.0. Do not edit it here alone; the build fails.
[ -n "$LOCAL_DIR" ] || LOCAL_DIR="${ROOT}/scripts/ai-dlc-local"
[ -n "$CORE_DIR" ]  || CORE_DIR="${ROOT}/scripts/ai-dlc"

# `${0%/*}`, not `dirname`: no fork. A slashless `$0` (`bash x.sh` from this directory) is `.` and
# `/x.sh` is `/`, which is what `dirname` answered.
case "${BASH_SOURCE[0]}" in */*) SELF="${BASH_SOURCE[0]%/*}"; SELF="${SELF:-/}" ;; *) SELF=. ;; esac
SELF="$(cd "$SELF" && pwd)"
. "$SELF/consumer-read.sh" || { echo "warn-shadowed-local-validators: cannot source $SELF/consumer-read.sh" >&2; exit 2; }

# EVERY INPUT IS A (root, root-relative path) PAIR, read through consumer-read.sh. The defaults sit
# under ROOT; an override under ROOT is re-expressed relative to it, and one elsewhere is read from
# `/` (an absolute override) or the cwd (a relative one); consumer-read.sh refuses a `..` or
# absolute relative part either way.
ws_split() { # ws_split <path> -> sets WS_R (root) and WS_P (relative path)
  case "$1" in
    "$ROOT"/*) WS_R="$ROOT"; WS_P="${1#"$ROOT"/}" ;;
    /*)        WS_R=/; WS_P="${1#/}" ;;
    *)         WS_R="$(pwd)"; WS_P="$1" ;;
  esac
}
ws_split "$LEDGER";    LEDGER_R="$WS_R"; LEDGER_P="$WS_P"
ws_split "$LOCAL_DIR"; LOCAL_R="$WS_R";  LOCAL_P="$WS_P"
ws_split "$CORE_DIR";  CORE_R="$WS_R";   CORE_P="$WS_P"

# No ledger, or no local forks -> nothing this signal could fire on. A path consumer-read.sh
# refuses (rc 2: a `..` component) is no verdict, never "absent".
_ws_t=0; cr_test "$LEDGER_R" -f "$LEDGER_P" || _ws_t=$?
[ "$_ws_t" -ne 2 ] || { echo "warn-shadowed-local-validators: REFUSED — the ledger path $LEDGER could not be read through consumer-read.sh; no verdict" >&2; exit 2; }
[ "$_ws_t" -eq 0 ] || exit 0
_ws_t=0; cr_test "$LOCAL_R" -d "$LOCAL_P" || _ws_t=$?
[ "$_ws_t" -ne 2 ] || { echo "warn-shadowed-local-validators: REFUSED — the local-dir path $LOCAL_DIR could not be read through consumer-read.sh; no verdict" >&2; exit 2; }
[ "$_ws_t" -eq 0 ] || exit 0

emit() { printf '%s\t%s\t%s\n' "$1" "$2" "$3"; }

# Every `.sh` basename named inside a CLOSED ledger entry. An entry is a `- **bullet**` or a
# `##`-`######` heading; either ends the one before it.
#
# THE ENTRY-WALK AND THE CLOSE TEST ARE BOTH LIFTED, AND BOTH USED TO BE HAND-COPIES HERE. The
# comment this replaces said "same entry-walk as ledger-reverify.sh" while re-implementing
# `/^- \*\*/` and `/^#{2,6}[ \t]/` inline — a prose claim of provenance is not a reader, and this
# was the THIRD copy of a boundary rule `lib.sh` already single-homes. The close test was worse
# than a copy: it was `/ADOPTED UPSTREAM/` UNANCHORED, so an OPEN entry whose body merely says
# "annotate it ADOPTED UPSTREAM once X is upstreamed" scored as closed and this script advised
# RETIRING a fork that is still needed. Reproduced end to end against the real script.
#
# IT EMITS NO ROW ON THE REFERENCE CONSUMER TODAY, and that is not why it was left alone. The
# zero comes from the fork-exists and core-exists filters downstream, not from the predicate:
# 48 `.sh`-naming lines sit inside entries the old rule called closed. Latent and reachable.
# shellcheck source=lib.sh
. "$SELF/lib.sh" || { echo "warn-shadowed-local-validators: cannot source $SELF/lib.sh" >&2; exit 2; }

# COMPUTED ONCE AND GUARDED, BECAUSE A REFUSAL MUST NOT BE SURVIVABLE. `ledger_close_awk` refuses
# when the close grammar is missing from ledger-reverify.sh, or no longer single-homed there.
# Interpolated straight into an awk program that refusal became an EMPTY string, awk then died on
# an undefined function, and this script exited 0 having emitted no rows -- a silent clean run,
# byte-indistinguishable from a corpus with nothing in it. MEASURED before this guard existed:
# rc=0 with 0 rows on the refusal path, against rc=0 with 1 row when the lift resolves.
CLOSE_AWK="$(ledger_close_awk)" || exit 2
# THE ENTRY-LINE RULE IS LIFTED TOO, AND IT USED TO BE THE LAST HAND-WRITTEN TOKEN LIST IN THIS
# DIRECTORY. The rule below read `/ADOPTED UPSTREAM|WITHDRAWN/` inline, so it held a MEMBERSHIP
# OPINION of its own: a close token added to the single home reached the body rule through
# `ledger_close_awk` and never reached this line. MEASURED at the commit that added one: this
# file contained the new token ZERO times while the two engines carried it 1, 2 and 5 times
# (same invocation, same directory; impossible-token control 0 in all four files). An entry
# closed on the title by that token then scored OPEN here, and an open entry is exactly what
# suppresses the RETIRE-CANDIDATE row -- a silent non-finding, in the direction that reads clean.
CLOSE_AWK="${CLOSE_AWK}
$(ledger_entry_line_close_awk)" || exit 2
# THE ENTRY EMITTER IS CAPTURED ONCE, WITH ITS STATUS READ, AND AN EMPTY PROGRAM REFUSES. It was
# interpolated inline as `$(ledger_entry_awk)`, whose status nothing read. That emitter was a
# `cat <<'AWK'` heredoc in lib.sh, and bash 3.2 stages every heredoc to a temp file: when that
# write failed -- `ulimit -f`, a full disk -- the emitter printed nothing, awk then died on an
# undefined function, and this script exited 0 with no row (measured under `ulimit -f 2`, SIGXFSZ
# ignored: rc 0 and 0 rows against 1 row above the emitter's size). Since 0.661.0 the emitter is a
# `printf` literal with no staging step, so this refusal should not fire; it stays because it is
# the one caller that reads the emitter's status.
LEA="$(ledger_entry_awk)" || { echo "warn-shadowed-local-validators: REFUSED — lib.sh's ledger_entry_awk did not run (exit $?); no verdict" >&2; exit 2; }
[ -n "$LEA" ] || { echo "warn-shadowed-local-validators: REFUSED — lib.sh's ledger_entry_awk emitted an empty program; no verdict" >&2; exit 2; }
# THE CLOSED-BASENAME SET'S STATUS IS READ, and `pipefail` (set above) makes any stage's failure
# the pipeline's. A dead awk used to read as "no closed entry names a .sh", which is `exit 0`.
_ws_rc=0
closed_basenames="$(cr_read "$LEDGER_R" "$LEDGER_P" | awk "${LEA}${CLOSE_AWK}"'
  function flush(){ if (closed && names != "") printf "%s", names; closed=0; names="" }
  ledger_entry_shape($0) != "" { flush() }
  # TWO SCOPES, THE WAY reverify HAS THEM. A body line closes only on the ANCHORED rule; an ENTRY
  # LINE closes on the marker anywhere in it, because the legacy id-less form writes the close
  # inside the title, and on the retained-copy parenthetical, which carries no marker of its own.
  ledger_body_closes($0) { closed=1 }
  ledger_entry_shape($0) != "" && ledger_entry_line_closes($0) { closed=1 }
  {
    s=$0
    while (match(s, /[A-Za-z0-9._-]+\.sh/)) {
      names = names substr(s, RSTART, RLENGTH) "\n"
      s = substr(s, RSTART+RLENGTH)
    }
  }
  END { flush() }
' | awk 'NF' | sort -u)" || _ws_rc=$?
[ "$_ws_rc" -eq 0 ] || { echo "warn-shadowed-local-validators: REFUSED — the closed-entry scan of $LEDGER did not run (exit $_ws_rc); no verdict" >&2; exit 2; }

[ -n "$closed_basenames" ] || exit 0

# BOTH LOOP FEEDS ARE STAGED TO FILES WHOSE WRITE STATUS IS READ. They used to be `<<EOF` heredocs,
# the inner one with a `$(find …)` body whose status was lost besides. bash 3.2 stages a heredoc
# to a temp file, and when that write fails the loop runs ZERO times: measured with 900 closed
# basenames under `ulimit -f 16`, SIGXFSZ ignored, rc 0 and 0 rows against 1 row without the
# limit. A failed write, or a walk that did not run, now exits 2 -- the refusal this script's
# header reserves for "this never ran". `printf '%s\n'` writes the bytes the heredoc fed.
WS_T="$(mktemp -d "${TMPDIR:-/tmp}/warn-shadowed-local-validators.XXXXXX")" || {
  echo "warn-shadowed-local-validators: REFUSED — could not create a staging directory; no verdict" >&2; exit 2; }
trap 'rm -rf "$WS_T"' EXIT
ws_refuse_staging() { # ws_refuse_staging <what> <its exit status>
  echo "warn-shadowed-local-validators: REFUSED — $1 could not be staged (exit $2); no verdict" >&2
  exit 2
}
printf '%s\n' "$closed_basenames" > "$WS_T/closed" || _ws_rc=$?
[ "$_ws_rc" -eq 0 ] || ws_refuse_staging "the closed-entry basename set" "$_ws_rc"

while IFS= read -r base; do
  [ -n "$base" ] || continue
  # It must shadow a real core validator, or this is some unrelated `.sh` token from prose.
  _ws_t=0; cr_test "$CORE_R" -f "${CORE_P}/${base}" || _ws_t=$?
  [ "$_ws_t" -ne 2 ] || { echo "warn-shadowed-local-validators: REFUSED — ${CORE_DIR}/${base} could not be read through consumer-read.sh; no verdict" >&2; exit 2; }
  [ "$_ws_t" -eq 0 ] || continue

  # THE WHOLE HOME, not its top level. The home's internal layout is the CONSUMER's —
  # core declares the directory and makes no claim about what is inside it. A flat
  # `[ -f "$LOCAL_DIR/$base" ]` reported forks at the root and was blind to every one a
  # consumer had filed under a subdirectory, which is the natural thing to do once the
  # home holds more than a handful of scripts. A fork this could not see reads exactly
  # like a home with no forks in it: the script exits 0 and prints nothing either way.
  # Walking the tree needs no subdirectory list, and a list core cannot enforce would be
  # one more restatement of a value that already has a home.
  #
  # The walk keeps the `2>/dev/null` and `sort` it always had; `pipefail` makes a find that DIED
  # this pipeline's failure, where the heredoc body used to swallow it as "no fork found".
  _ws_rc=0
  # cr_walk prints names relative to LOCAL_R; the row prints them as the old absolute walk did once
  # ROOT was stripped: root-relative under ROOT, absolute under `/`, as given under the cwd.
  cr_walk "$LOCAL_R" "$LOCAL_P" -type f -name "$base" 2>/dev/null | sort > "$WS_T/forks" || _ws_rc=$?
  [ "$_ws_rc" -eq 0 ] || ws_refuse_staging "the fork walk of $LOCAL_DIR for $base" "$_ws_rc"
  while IFS= read -r fork; do
    [ -n "$fork" ] || continue
    case "$LOCAL_R" in /) fork="/$fork" ;; esac
    emit RETIRE-CANDIDATE "$fork" \
      "its push-candidate ledger entry is CLOSED (ADOPTED UPSTREAM) — the divergence is now in core/scripts/${base}. Re-evaluate: diff the fork against stock core. Retire it if core covers your case, or narrow it to the still-divergent remainder. This is a SIGNAL; confirm before deleting."
  done < "$WS_T/forks"
done < "$WS_T/closed"

exit 0   # classifier — the signal never blocks
}
# Executed, it runs; sourced, it has defined ws_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
ws_main "$@"
