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
#
# SHARD GRAMMAR. --role, --step and --mark-step take letters, digits and _ . / - and blank, tested under LC_ALL=C.
# --shard takes (a) `none (<word>)` or any value of that same class, or (b) `<i>/<N> <key>` or `cross/<K> <key>`,
# where <i>, <N> and <K> are digits only and <key> is non-empty, neither starts nor ends with a blank, and carries
# no tab, newline, carriage return or run of two blanks; any other byte is admitted in <key>. A shell metacharacter
# (` * ? [ ] $ \ " ' | ; & < > ( ) { } # ~ !) in a value admitted only under (b) is refused unless the deliverable
# is a review shard (below) or the brief carries no --mark line naming the shard; `,` and blank stay admitted.
# Anything else is refused.
# FILE NAME. <cksum> is the first field of POSIX `cksum` over the exact --shard value. A shard admitted only under
# (b), or of shape (b) with a <key> carrying any byte other than letters, digits, `_` and `-` (under LC_ALL=C) or
# ending in `-`, is tagged `-<i>-<N>-<cksum>` or `-cross-<K>-<cksum>`. Any other shard is tagged
# `-<shard with / and blank as ->`, `none (<word>)` read as `none <word>`, unless that tag ends in `-`; such a shard
# is tagged `-<cksum>`.
# MARK WORD. When the deliverable is a review shard -- its directory name, less one `-p<digits>` suffix, ends in
# `-code-review-<12 lower hex>` or `-qa-validation-<12 lower hex>`, and its basename is `<1-9 digits>.md`,
# `cross.md` or `cross-<1-9 digits>.md` -- the --mark line's <shard> word is the basename without `.md`. This script
# classifies the directory name as given; wait-for-deliverable.sh --mark classifies the resolved path. Every other
# deliverable's --mark line names the --shard value.
# FIELDS. --field refuses a key or value carrying a line break, a key carrying a `:`, and a key that reads shard,
# deliverable or gate-plan in any letter case once blanks, `*`, `_` and backticks around it are dropped; pass those
# as --shard, --deliverable and --plan.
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
      case "$2" in *$'\n'*|*$'\r'*) die "--field takes one line; '${2%%=*}' carries a line break" ;; esac
      rb_fk="${2%%=*}"
      case "$rb_fk" in *:*) die "--field key '$rb_fk' carries a colon; a key holds none, so the line it writes names only that key" ;; esac
      while :; do case "$rb_fk" in [[:blank:]*_\`]*) rb_fk="${rb_fk#?}" ;; *[[:blank:]*_\`]) rb_fk="${rb_fk%?}" ;; *) break ;; esac; done
      case "$rb_fk" in
        [Ss][Hh][Aa][Rr][Dd]|[Dd][Ee][Ll][Ii][Vv][Ee][Rr][Aa][Bb][Ll][Ee]|[Gg][Aa][Tt][Ee]-[Pp][Ll][Aa][Nn])
          die "--field '${2%%=*}' writes a line only --shard, --deliverable or --plan writes; pass the value there" ;;
      esac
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
# rb_wide <value>: 0 when <value> is `<i>/<N> <key>` or `cross/<K> <key>` (header: SHARD GRAMMAR (b)).
rb_wide() {
  local h="${1%% *}" r="${1#* }" a b
  case "$1" in *" "*) ;; *) return 1 ;; esac
  case "$h" in
    cross/*) a=0; b="${h#cross/}" ;;
    */*) a="${h%%/*}"; b="${h#*/}" ;;
    *) return 1 ;;
  esac
  case "$a" in ""|*[!0123456789]*) return 1 ;; esac
  case "$b" in ""|*[!0123456789]*) return 1 ;; esac
  case "$r" in ""|[[:blank:]]*|*[[:blank:]]|*"  "*|*$'\t'*|*$'\n'*|*$'\r'*) return 1 ;; esac
  return 0
}
rb_lc="${LC_ALL-}"; rb_lcs="${LC_ALL+1}"; LC_ALL=C
rb_bad=""; case "$ROLE$STEP$MSTEP" in *[!A-Za-z0-9_./\ -]*) rb_bad=1 ;; esac
SH_WIDE=""; case "$SHARD_CK" in *[!A-Za-z0-9_./\ -]*) SH_WIDE=1 ;; esac
rb_kx=""; case "${SHARD#* }" in *[!A-Za-z0-9_-]*) rb_kx=1 ;; esac
if [ -n "$rb_lcs" ]; then LC_ALL="$rb_lc"; else unset LC_ALL; fi
[ -z "$rb_bad" ] || die "role, step and mark-step take letters, digits and _ . / - and blank only"
if [ -n "$SH_WIDE" ]; then
  rb_wide "$SHARD" || die "--shard takes letters, digits and _ . / - and blank, none (<word>), or <i>/<N> <key> or cross/<K> <key> (digits-only ordinals; a key with no tab, line break or double blank, not starting or ending with a blank)"
fi
case "$DELIV" in *[[:space:]]*|*'`'*|*'|'*) die "--deliverable must be one path with no blank, backtick or pipe" ;; esac
[ "$(printf '%s\n' "Deliverable: $DELIV" | deliverable_of)" = "$DELIV" ] \
  || die "--deliverable '$DELIV' is not a path the dispatch guard reads (needs a / or a dotted extension)"
if [ -n "$PLAN" ]; then
  case "$PLAN" in *[[:space:]]*) die "--plan is one path with no blank" ;; esac
fi

mkdir -p "$OUT" || die "cannot create $OUT"
SH_TAG=""; rb_ckr=""
if [ -n "$SHARD" ]; then
  if [ -n "$SH_WIDE" ] || { [ -n "$rb_kx" ] && rb_wide "$SHARD"; }; then
    rb_ckr=wide
  else
    SH_TAG="-$(printf '%s' "$SHARD_CK" | tr '/ ' '--')"
    case "$SH_TAG" in *-) rb_ckr=bare; rb_wide "$SHARD" && rb_ckr=wide ;; esac
  fi
fi
if [ -n "$rb_ckr" ]; then
  rb_ck="$(printf '%s' "$SHARD" | cksum)"; rb_ck="${rb_ck%% *}"
  case "$rb_ck" in ""|*[!0123456789]*) die "cksum gave no checksum for the --shard value" ;; esac
  rb_h="${SHARD%% *}"
  if [ "$rb_ckr" = wide ]; then SH_TAG="-${rb_h%%/*}-${rb_h#*/}-$rb_ck"; else SH_TAG="-$rb_ck"; fi
fi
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
# A review shard (header: MARK WORD): the classifier arms of wait-for-deliverable.sh --mark, on the name as given.
case "$DELIV" in */*) rb_bd="${DELIV%/*}"; rb_bd="${rb_bd##*/}" ;; *) rb_bd="" ;; esac
case "$rb_bd" in *-p[0-9]*) rb_bs="${rb_bd%-p*}"; case "${rb_bd##*-p}" in *[!0-9]*) rb_bs="$rb_bd" ;; esac ;; *) rb_bs="$rb_bd" ;; esac
rb_gate=""; rb_key=""
case "$rb_bs" in
  *-code-review-????????????) rb_gate=code-review ;;
  *-qa-validation-????????????) rb_gate=qa ;;
esac
if [ -n "$rb_gate" ]; then case "${rb_bs##*-}" in *[!0-9a-f]*) rb_gate="" ;; esac; fi
if [ -n "$rb_gate" ]; then
  rb_b="${DELIV##*/}"; rb_key=""
  case "$rb_b" in
    cross.md) rb_key=cross ;;
    cross-*.md) rb_g="${rb_b#cross-}"; rb_g="${rb_g%.md}"
      case "$rb_g" in ""|*[!0-9]*|??????????*) ;; *) rb_key="${rb_b%.md}" ;; esac ;;
    *.md) rb_g="${rb_b%.md}"
      case "$rb_g" in ""|*[!0-9]*|??????????*) ;; *) rb_key="$rb_g" ;; esac ;;
  esac
  [ -z "$rb_key" ] || MSH="$rb_key"
fi
case "$DELIV" in *.json|*.jsonl) rb_marks="" ;; *) rb_marks=1 ;; esac
[ -z "$REPAIR_N" ] || rb_marks=""
if [ -n "$SH_WIDE" ] && [ -n "$rb_marks" ] && [ -z "$rb_key" ]; then
  case "$SHARD" in
    *'`'*|*'*'*|*'?'*|*'['*|*']'*|*'$'*|*'\'*|*'"'*|*"'"*|*'|'*|*';'*|*'&'*|*'<'*|*'>'*|*'('*|*')'*|*'{'*|*'}'*|*'#'*|*'~'*|*'!'*)
      die "--shard '$SHARD' carries a shell metacharacter (one of \` * ? [ ] \$ \\ \" ' | ; & < > ( ) { } # ~ !), which the --mark line would carry; such a key is admitted only for a review shard deliverable" ;;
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
