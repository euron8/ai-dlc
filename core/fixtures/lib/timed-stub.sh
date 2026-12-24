# shellcheck shell=bash
# core/fixtures/lib/timed-stub.sh -- a world in which timed-decision.sh and its callers can be asked about a timed decision.
#
# The predicate itself (validate-steering-budget.sh --timed-proceed) has its own cells; these helpers put a stub in its
# place, so a cell states what the predicate answers and asserts what the caller does with it.
#
# timed_stub <scripts dir>        writes validate-steering-budget.sh there. Asked --timed-proceed it answers from:
#                                   STUB_LINE   the block's (Recommended) line: a --binds-badged literal absent from it is
#                                               NOMATCH-UNBOUND, exit 2
#                                   STUB_OUT    when set, printed as the answer with exit STUB_RC (default 2)
#                                   STUB_ACT    the act time of the MATCH it prints otherwise
#                                 Like the predicate it reports its corpus on stderr first. Any other question is NOMATCH, exit 2. Each timed question adds its arguments to
#                                 STUB_LOG when that is set.
# timed_corpus <root> <home>      a one-record transcript of session `s-1` in the directory the harness names for <root>;
#                                 sets TIMED_DIR to it.
# timed_entry <DP id> [<field line>...]   prints the decision's own entry: filed at implementation.md, due 2026-12-01T10:35Z.
#                                 A `**Filed at step:**` or `**Proceeds at:**` argument replaces the default line.
timed_stub() {
  cat > "$1/validate-steering-budget.sh" <<'STUB'
#!/usr/bin/env bash
all="$*"; timed=0; un=""
while [ $# -gt 0 ]; do
  case "$1" in
    --timed-proceed) timed=1; shift ;;
    --binds-badged) case "${STUB_LINE:-}" in *"$2"*) ;; *) un="${un:-$2}" ;; esac; shift ;;
    --quiet|--accept-captured) shift ;;
    *) shift ;;
  esac
done
[ "$timed" = 1 ] || { echo "NOMATCH"; exit 2; }
echo "timed: scanned 1 transcript(s) from here" >&2
[ -z "${STUB_LOG:-}" ] || printf '%s\n' "$all" >> "$STUB_LOG"
[ -z "$un" ] || { echo "NOMATCH-UNBOUND $un"; exit 2; }
[ -z "${STUB_OUT:-}" ] || { printf '%b\n' "$STUB_OUT"; exit "${STUB_RC:-2}"; }
echo "MATCH 2026-12-01T10:00:00.120Z 2026-12-01T10:35:00Z ${STUB_ACT:-2026-12-01T10:36:00.500Z}"
STUB
}
timed_corpus() {
  local r
  r="$(cd "$1" && pwd -P)" || return 1
  TIMED_DIR="$2/.claude/projects/${r//[!A-Za-z0-9]/-}"
  mkdir -p "$TIMED_DIR" && printf '{}\n' > "$TIMED_DIR/s-1.jsonl"
}
timed_entry() {
  local id="$1" step='**Filed at step:** implementation.md' at='**Proceeds at:** 2026-12-01T10:35Z' a more=""; shift
  for a in "$@"; do
    case "$a" in
      '**Filed at step:**'*) step="$a" ;;
      '**Proceeds at:**'*) at="$a" ;;
      *) more="$more$a"$'\n' ;;
    esac
  done
  printf '## [note %s] [lead] - 2026-12-01T10:00:00Z\n**Status:** DECIDED_AUTONOMOUSLY\n**Decision/Question:** source: recommendation, a decision\n%s\n**Veto window:** open \342\200\224 %s\n%s\n%s\n' \
    "$id" "$step" "$id" "$at" "$more"
}
# timed_answer <dir>              writes a stub timed-decision.sh there, for a caller whose cell asks what it does with the
#                                 answer: exit 0 with a MATCH line when the arguments after `verify` start with
#                                 STUB_RELEASES, else TIMED-UNBOUND, exit 2; STUB_OUT, STUB_RC and STUB_LOG as above.
#                                 `entries` and `own-words` are answered by the real program, unlogged; under STUB_ENTRIES=none
#                                 they print nothing and exit 0, as a reader that stopped before its `Z` does.
timed_answer() {
  local here; here="$(cd "${BASH_SOURCE[0]%/*}" && pwd)" || return 1
  printf '#!/usr/bin/env bash\nTD_LIB=%q\n' "$here" > "$1/timed-decision.sh"
  cat >> "$1/timed-decision.sh" <<'STUB'
stub_real() { for real in "$TD_LIB/../../scripts/timed-decision.sh" "$TD_LIB/../../../scripts/ai-dlc/timed-decision.sh"; do [ ! -f "$real" ] || return 0; done; return 1; }
td_entries() { [ "${STUB_ENTRIES:-}" != none ] || return 0; stub_real && . "$real" && td_entries "$1"; }
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
case "${1:-}" in entries|own-words)
  [ "${STUB_ENTRIES:-}" != none ] || exit 0
  ! stub_real || exec bash "$real" "$@" ;;
esac
[ -z "${STUB_LOG:-}" ] || printf '%s\n' "$*" >> "$STUB_LOG"
[ -z "${STUB_OUT:-}" ] || { printf '%b\n' "$STUB_OUT"; exit "${STUB_RC:-2}"; }
case "$*" in "verify ${STUB_RELEASES:-no release} "*|"verify ${STUB_RELEASES:-no release}") echo "MATCH 2026-12-01T10:00:00Z 2026-12-01T10:35:00Z 2026-12-01T10:36:00Z"; exit 0 ;; esac
echo "TIMED-UNBOUND $*"; exit 2
STUB
}
