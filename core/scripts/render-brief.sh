#!/usr/bin/env bash
# render-brief.sh -- render a dispatch brief file whose Deliverable, shard and --mark lines are written by this
# script, never retyped by the lead. The dispatch prompt then carries one line, `Brief: <printed path>`, and the
# dispatch guard and ai-dlc-inflight-row.sh read the file's text for those lines (brief_expand in both hooks).
#
#   render-brief.sh --role <role> --step <step> [--shard <id>] --deliverable <path> --mark-step <step>
#                   [--field k=v ...] [--plan <join output>] --out DIR
#
# Writes DIR/<role>-<step>[-<shard>].md, prints its path. Exit 2 on a refusal: an empty deliverable, a missing
# argument, or a brief over 16384 bytes (context-mode cannot Read a larger file verbatim). The printed path must sit
# under <project>/_bmad-output/planning-artifacts/ for the guard to expand it. A `*.json` or `*.jsonl` deliverable gets
# no closing --mark line: a marker appended to it is not JSON and unseals a gate part; --mark-step is still required.
# A remediator brief whose deliverable is a serial repair record (basename *-repair-p<digits>.md, no shards/ segment)
# closes with `--mark-repair <deliverable> <digits>` instead of the --mark line: the form _gate-procedures.md requires
# and the only one that seals the record with repair-complete: serial. --shard also takes `none (<word>)`, the value
# a serial remediator carries (remediator-serial.md); the --mark line then still names shard none.
rbf_main() {
set -uo pipefail

# deliverable_of: byte-identical to the copies in ai-dlc-dispatch-guard.sh and ai-dlc-inflight-row.sh (I33 forbids
# sourcing one core file from another; the dispatch-model-guard fixture binds the three).
deliverable_of() {
  LC_ALL=C awk '
    /^Deliverable:/ {
      sub(/^Deliverable:[[:blank:]]*/, "")
      n = split($0, w, /[[:blank:]]+/)
      for (i = 1; i <= n; i++) {
        t = w[i]; gsub(/`/, "", t); sub(/^[(]+/, "", t); sub(/[.,;:)]+$/, "", t)
        if (t == "" || index(t, "|")) continue
        if (t ~ /\// || t ~ /\.[A-Za-z0-9]+$/) { print t; exit }
      }
      exit
    }'
}

die() { printf 'render-brief: %s\n' "$*" >&2; exit 2; }

ROLE=""; STEP=""; SHARD=""; DELIV=""; MSTEP=""; PLAN=""; OUT=""; FIELDS=""
while [ $# -gt 0 ]; do
  case "$1" in
    --role|--step|--shard|--deliverable|--mark-step|--field|--plan|--out)
      [ $# -ge 2 ] || die "$1 needs a value" ;;
  esac
  case "$1" in
    --role) ROLE="$2"; shift 2 ;;
    --step) STEP="$2"; shift 2 ;;
    --shard) SHARD="$2"; shift 2 ;;
    --deliverable) DELIV="$2"; shift 2 ;;
    --mark-step) MSTEP="$2"; shift 2 ;;
    --plan) PLAN="$2"; shift 2 ;;
    --out) OUT="$2"; shift 2 ;;
    --field)
      case "$2" in [A-Za-z_]*=*) ;; *) die "--field wants k=v, got '$2'" ;; esac
      FIELDS="${FIELDS}${2%%=*}: ${2#*=}
"; shift 2 ;;
    *) die "unknown argument '$1'" ;;
  esac
done

[ -n "$ROLE" ] || die "--role is required"
[ -n "$STEP" ] || die "--step is required"
[ -n "$MSTEP" ] || die "--mark-step is required"
[ -n "$OUT" ] || die "--out is required"
[ -n "$DELIV" ] || die "--deliverable is empty: a brief with no deliverable would write no In-Flight row"
SHARD_CK="$SHARD"
case "$SHARD" in
  "none ("*")") SHARD_CK="none ${SHARD#none (}"; SHARD_CK="${SHARD_CK%)}" ;;
esac
case "$ROLE$STEP$SHARD_CK$MSTEP" in *[!A-Za-z0-9_./\ -]*) die "role, step, shard and mark-step take letters, digits and _ . / - only (a shard may also be none (<word>))" ;; esac
case "$DELIV" in *[[:space:]]*|*'`'*|*'|'*) die "--deliverable must be one path with no blank, backtick or pipe" ;; esac
[ "$(printf '%s\n' "Deliverable: $DELIV" | deliverable_of)" = "$DELIV" ] \
  || die "--deliverable '$DELIV' is not a path the dispatch guard reads (needs a / or a dotted extension)"
if [ -n "$PLAN" ]; then
  case "$PLAN" in *[[:space:]]*) die "--plan is one path with no blank" ;; esac
fi

mkdir -p "$OUT" || die "cannot create $OUT"
SH_TAG=""; [ -n "$SHARD" ] && SH_TAG="-$(printf '%s' "$SHARD_CK" | tr '/ ' '--')"
F="$OUT/${ROLE}-${STEP}${SH_TAG}.md"
MSH="${SHARD:-none}"
[ "$SHARD_CK" != "$SHARD" ] && MSH="none"
REPAIR_N=""
if [ "$ROLE" = remediator ]; then
  case "/$DELIV" in
    */shards/*|*..*|*\\*) ;;
    *-repair-p[0-9]*.md)
      REPAIR_N="${DELIV##*-repair-p}"; REPAIR_N="${REPAIR_N%.md}"
      case "$REPAIR_N" in *[!0-9]*) REPAIR_N="" ;; esac ;;
  esac
fi

{
  printf '# Brief: %s, %s%s\n\n' "$ROLE" "$STEP" "${SHARD:+, shard $SHARD}"
  printf 'Deliverable: %s\n' "$DELIV"
  [ -n "$SHARD" ] && printf 'shard: %s\n' "$SHARD"
  [ -n "$PLAN" ] && printf 'gate-plan: %s\n' "$PLAN"
  [ -n "$FIELDS" ] && printf '%s' "$FIELDS"
  case "$DELIV" in
    *.json|*.jsonl) ;;
    *) if [ -n "$REPAIR_N" ]; then
         printf '\nWhen the deliverable is written, run `scripts/ai-dlc/wait-for-deliverable.sh --mark-repair %s %s` as your last act.\n' "$DELIV" "$REPAIR_N"
       else
         printf '\nWhen the deliverable is written, run `scripts/ai-dlc/wait-for-deliverable.sh --mark %s %s %s %s findings=<n>` with <n> the number of findings in it (0 when none).\n' \
           "$DELIV" "$MSTEP" "$ROLE" "$MSH"
       fi ;;
  esac
} > "$F" || die "cannot write $F"

SZ="$(wc -c < "$F" | tr -d ' ')"
if [ "$SZ" -gt 16384 ]; then
  rm -f "$F"
  die "the brief is $SZ bytes, over the 16384-byte Read ceiling; shorten the fields or the plan"
fi
printf '%s\n' "$F"
}
# Loadable: sourcing defines rbf_main and runs nothing; run as a program, it runs rbf_main.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
rbf_main "$@"
