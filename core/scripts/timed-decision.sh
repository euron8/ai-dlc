#!/usr/bin/env bash
# timed-decision.sh -- the one caller of the timed-proceed predicate for every record that a timed decision
# releases in place of the operator's own words.
#
#   timed-decision.sh proceed DP-<s>-<n>  --release <KIND> <target>...  [corpus] [--pending P]...
#   timed-decision.sh verify  DP-<s>-<n>  --release <KIND> <target>...  [corpus] [--pending P]... [--also L]... [--closed]
#   timed-decision.sh pre-act DP-<s>-<n> [--release <KIND> <target>...] [--pending P]... [-- '<command>']
#   timed-decision.sh entries <file>
#   timed-decision.sh own-words <requests history> <answers history>  < message
#   timed-decision.sh arm     [--since-gate <ISO>] [--before-deploy --sprint S<N>] [corpus] [--pending P]...
#   corpus := --transcript PATH | --dir PATH      (none: this session's, from CLAUDE_CODE_SESSION_ID)
#
# proceed  run by the lead at the moment it proceeds. On MATCH it writes `**Proceeded:** <now>` into the entry. That
#          call, as the transcript holds it, dates the act for every later verify; no time is read from the entry.
#          --release is required: a block whose (Recommended) line lacks the literal is refused here, before any work.
#          `--release NONE` is for a decision no program reads: it writes `**Unbound:**`, and verify then refuses the
#          entry for every record.
# verify   asked by a reader at a gate. It answers for one record and changes nothing.
# pre-act  the check immediately before an act that cannot be undone. With `-- '<command>'`, one argument equal to
#          the act the entry names, it checks and then runs that text with `bash -c`, recording `**Act check:**` and `**Act result:**`.
# arm      re-verifies every irreversible entry whose time has passed since the previous gate; with --before-deploy,
#          every entry carrying `**Ships value:**` too.
#
# entries  prints an operator history as records (td_entries below), for a program that reads what the operator typed.
# own-words  splits a message not yet recorded into the operator's own lines and the entries quoted in it (td_own_words below).
#
# THE BINDING is computed here, from --release, and must sit on the block's `(Recommended)` option line:
#   ENTRY <header key>     (verify) the terminal entry naming this decision; the literal follows its status:
#                          RESOLVED `RESOLVE <key>`, OVERRIDDEN `WAIVE <key>`,
#                          SUPPRESSED `SUPPRESS <catalog> <check> <S<N>, story id or key>`
#   RESOLVE <header key>   WAIVE <header key>   SUPPRESS <catalog> <check> <S<N>, story id or key>
#                          (proceed) the same three literals, before the record that names the decision is written
#   WAIVE <story> <AC id>  AUTHORIZE <gate nonce>  HOLD <story key>  CORE-EDIT <path>...  AUDIT-PAST <full sha>
#   Confirm|Strike|Reword <LR id>   Confirm scope S<N> <hash>
#   RULING <finding id> in <record>/<part>   (in <record>.md for an entry under no shard marker)
#   PULL <Keep|Delete|Theirs|Ours|Blend> <64-hex digest>   ROUTE <retro|next> S<N>
#   MERGE #<PR> <40-hex head sha>   DECLARE <what> <value>
#
# THE CLASS. An entry is irreversible when it carries `**Irreversible act:**`, or when `**Filed at step:**` names
# deploy-validate.md and it carries no `**Reversible:** <undo command>`. An irreversible entry is always read closed.
#
# FIRST LINE and EXIT
#   0  MATCH <heading time> <stated time> <act time>. From verify a second line `LATE-OPERATOR-RECORD <ts> [<heading>]`
#      names an operator message after the act that is tagged to no decision, or, after an act that cannot be undone,
#      any reply to it with its BODY lines. It refuses nothing: the lead reads it.
#   2  a refusal: a NOMATCH-* token of the predicate, or TIMED-REVERSED, TIMED-REUSED, TIMED-NO-ENTRY, TIMED-INCOMPLETE,
#      TIMED-UNBOUND, TIMED-NOT-PROCEEDED, TIMED-LATE-ANSWER, TIMED-SPENT, TIMED-NOT-LEADS, TIMED-WRONG-MODE, TIMED-STALE
#   3  TIMED-UNVERIFIABLE <reason>: the question could not be asked. Under --closed this is exit 2.
#   4  TIMED-ANSWERED <history heading>, then one `BODY <line>` per line of the operator's typed reply. The
#      reader applies the body with its own option grammar.
#   1  usage; or, for pre-act, the command ran and failed; or, for arm, an entry failed
#
# LIMITS. The engine cannot see an act a lead performs without running pre-act; arm reports it at the next gate. A lead
# that can write the transcript directory can forge the block, as it can for a cited quote. pre-act reads this session's
# transcript alone, so words typed in another session are not seen by it. A block a retention sweep removed reads as no
# block in the transcript.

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

td_usage() { echo "timed-decision: $*" >&2; exit 1; }

# td_epoch <ISO UTC> -> TD_E, epoch seconds; 1 when the text is not one. Seconds and a fraction are optional.
td_epoch() {
  local v="$1" y m d H M S
  TD_E=""
  case "$v" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9][T\ ][0-9][0-9]:[0-9][0-9]*) ;;
    *) return 1 ;;
  esac
  y="${v:0:4}"; m="${v:5:2}"; d="${v:8:2}"; H="${v:11:2}"; M="${v:14:2}"; S=0
  case "${v:16}" in :[0-9][0-9]*) S="${v:17:2}" ;; esac
  y=$((10#$y)); m=$((10#$m)); d=$((10#$d))
  [ "$m" -gt 2 ] || { y=$((y - 1)); m=$((m + 12)); }
  TD_E=$(( (365 * y + y / 4 - y / 100 + y / 400 + (153 * (m - 3) + 2) / 5 + d - 719469) * 86400 \
           + 10#$H * 3600 + 10#$M * 60 + 10#$S ))
}

# td_iso <epoch> -> TD_I
td_iso() {
  if ( date -u -d '@0' +%s >/dev/null 2>&1 ); then TD_I="$(date -u -d "@$1" +%Y-%m-%dT%H:%M:%SZ)"
  else TD_I="$(date -u -r "$1" +%Y-%m-%dT%H:%M:%SZ)"; fi
}

td_out() { TD_LINE="$1"; printf '%s\n' "$1"; }
td_unver() {
  if [ "$TD_CLOSED" = 1 ]; then td_out "TIMED-UNVERIFIABLE $1 (closed: only the operator's own words release this)"; return 2; fi
  td_out "TIMED-UNVERIFIABLE $1"; return 3
}

# td_records -> TD_RECS: one row per entry of the pending files that either IS a timed decision (its Veto window names a
# DP id) or NAMES one (`**Timed decision:**`). Fields are 0x1f-separated: tag (D|R), id, file, key, then
#   D: status, filed-step, proceeds-at, reversed, proceeded, act, performer, reversible, act-check, act-result, ships,
#      late-answer, not-taken, unbound
#   R: status, catalog, check
td_records() {
  local f
  TD_RECS=""
  while IFS= read -r f; do
    [ -n "$f" ] && [ -f "$f" ] || continue
    [ -r "$f" ] || { TD_BADFILE="$f"; return 1; }
    TD_RECS="$TD_RECS$(LC_ALL=C awk -v file="$f" '
      function val(l,   x) { x = l; sub(/^\*\*[^*]*\*\*[ \t]*/, "", x); sub(/[ \t\r]+$/, "", x); gsub(/\037/, " ", x); return x }
      function dp(s) { return match(s, /DP-[0-9]+-[0-9]+/) ? substr(s, RSTART, RLENGTH) : "" }
      function flush(   k) {
        if (hdr == "") return
        k = hdr; sub(/^###? /, "", k); sub(/[ \t\r]+$/, "", k)
        if (v["w"] != "")
          printf "D\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\037%s\n", v["w"], file, k, v["st"], v["fs"], v["pa"], v["rv"], v["pr"], v["ia"], v["pf"], v["rb"], v["ac"], v["ar"], v["sv"], v["la"], v["nt"], v["ub"]
        if (v["td"] != "")
          printf "R\037%s\037%s\037%s\037%s\037%s\037%s\n", v["td"], file, k, v["st"], v["sc"], v["ck"]
      }
      function keep(k, x) { if (v[k] == "") v[k] = (x == "" ? "-" : x) }
      /^###? / { flush(); hdr = $0; split("", v); next }
      hdr == "" { next }
      /^\*\*[Ss]tatus:\*\*/ { x = val($0); if (match(x, /[A-Z_]+/)) v["st"] = substr(x, RSTART, RLENGTH); next }
      /^\*\*Veto window:\*\*/ { if (v["w"] == "") v["w"] = dp($0); next }
      /^\*\*Timed decision:\*\*/ { if (v["td"] == "") v["td"] = dp($0); next }
      /^\*\*Filed at step:\*\*/ { keep("fs", val($0)); next }
      /^\*\*Proceeds at:\*\*/ { keep("pa", val($0)); next }
      /^\*\*Reversed:\*\*/ { keep("rv", val($0)); next }
      /^\*\*Proceeded:\*\*/ { v["pr"] = val($0); if (v["pr"] == "") v["pr"] = "-"; next }
      /^\*\*Irreversible act:\*\*/ { keep("ia", val($0)); next }
      /^\*\*Act performer:\*\*/ { keep("pf", val($0)); next }
      /^\*\*Reversible:\*\*/ { x = val($0); if (x != "") v["rb"] = x; next }
      /^\*\*Act check:\*\*/ { v["ac"] = val($0); if (v["ac"] == "") v["ac"] = "-"; next }
      /^\*\*Act result:\*\*/ { v["ar"] = val($0); next }
      /^\*\*Ships value:\*\*/ { keep("sv", val($0)); next }
      /^\*\*Late answer:\*\*/ { v["la"] = (v["la"] == "" ? "" : v["la"] "|") val($0); next }
      /^\*\*Unbound:\*\*/ { keep("ub", val($0)); next }
      /^\*\*Not taken:\*\*/ { x = val($0); if (x != "") v["nt"] = x; next }
      /\*\*Suppresses:\*\*/ {
        if (v["ck"] != "") next
        x = $0; sub(/^.*\*\*Suppresses:\*\*[ \t]*/, "", x); gsub(/`/, "", x); v["sc"] = "core"
        if (match(x, /^\[[^]]*\]/)) { v["sc"] = substr(x, RSTART + 1, RLENGTH - 2); x = substr(x, RLENGTH + 1) }
        sub(/^[ \t]+/, "", x); sub(/[ \t]*(\342\200\224|\342\200\223|-)[ \t].*$/, "", x); sub(/[ \t\r]+$/, "", x); v["ck"] = x
      }
      END { flush() }' "$f")
"
  done <<<"$TD_PEND"
}

# td_load <DP id> -> the E_* fields of its one entry; 1 with the refusal printed otherwise.
td_load() {
  local tag id rest n=0
  while IFS=$'\037' read -r tag id rest; do
    [ "$tag" = D ] && [ "$id" = "$1" ] || continue
    n=$((n + 1))
    IFS=$'\037' read -r E_FILE E_KEY E_ST E_FS E_PA E_RV E_PR E_IA E_PF E_RB E_AC E_AR E_SV E_LA E_NT E_UB <<<"$rest"
  done <<<"$TD_RECS"
  if [ "$n" -ne 1 ]; then
    td_out "TIMED-NO-ENTRY $n entries of the escalation files under $TD_ROOT carry a **Veto window:** line naming $1; exactly one must"
    return 1
  fi
  E_IA="${E_IA//\`/}"
  E_IRR=0
  if [ -n "$E_IA" ]; then E_IRR=1; else
    case "$E_FS" in *deploy-validate*) [ -n "$E_RB" ] || E_IRR=1 ;; esac
  fi
  [ "$E_IRR" = 0 ] || TD_CLOSED=1
  if [ -n "$E_RV" ]; then
    td_out "TIMED-REVERSED $1 was reversed and releases nothing again; only the operator's own words do"
    return 1
  fi
  if [ -z "$E_FS" ]; then
    td_out "TIMED-INCOMPLETE the entry of $1 carries no **Filed at step:** line, so its class cannot be read; add the snapshot's current_step_file as it was when the entry was filed"
    return 1
  fi
  if [ "$E_IRR" = 1 ] && [ -z "$E_IA" ]; then
    td_out "TIMED-INCOMPLETE $1 was filed at deploy-validate.md and names neither **Irreversible act:** nor **Reversible:** <the undo command>"
    return 1
  fi
  return 0
}

# td_one_record <DP id>: one decision releases one record.
td_one_record() {
  local tag id rest n=0 where="" f
  while IFS=$'\037' read -r tag id rest; do
    [ "$tag" = R ] && [ "$id" = "$1" ] || continue
    n=$((n + 1)); rest="${rest#*$'\037'}"; where="$where; entry ${rest%%$'\037'*}"
  done <<<"$TD_RECS"
  for f in "$TD_ROOT"/_bmad-output/gate-adjudication/*.authorization.md; do
    [ -f "$f" ] && ( LC_ALL=C grep -qE "^[[:space:]]*timed_decision:[[:space:]]*$1([^0-9]|\$)" "$f" ) || continue
    n=$((n + 1)); where="$where; ${f##*/}"
  done
  f="$TD_ROOT/_bmad-output/pipeline-snapshot.md"
  if [ -f "$f" ] && ( LC_ALL=C grep -qE "scope_confirmed_cite[*_\`]*[[:space:]]*:[*_\`]*[[:space:]]*[*_\`]*$1([^0-9]|\$)" "$f" ); then
    n=$((n + 1)); where="$where; scope_confirmed_cite"
  fi
  [ "$n" -le 1 ] || { td_out "TIMED-REUSED $1 is named by $n records and one decision releases one${where}"; return 1; }
}

# td_bind <KIND> <target>... -> TD_BIND, one literal per line; 1 with the refusal printed when a target is missing.
td_bind() {
  local kind="$1" a tag id rest file key st sc ck tok; shift
  TD_BIND=""
  for a in "$@"; do [ -n "$a" ] || { td_out "TIMED-UNBOUND an empty target; the (Recommended) line must carry: $kind $*"; return 1; }; done
  if [ "$TD_LIT" = 1 ]; then
    case "$kind:$#" in
      ENTRY:*) td_usage "at proceed no record names the decision yet; --release takes the literal itself: RESOLVE <header>, WAIVE <header> or SUPPRESS <catalog> <check> <S<N>, story id or header>" ;;
      SUPPRESS:3) TD_BIND="SUPPRESS $*"; return 0 ;;
      RESOLVE:1|WAIVE:1)
        key="${1#\#\# }"; key="${key#\#\#\# }"
        while IFS= read -r a; do
          [ -f "$a" ] || continue
          if ( LC_ALL=C grep -qxF -e "## $key" -e "### $key" -- "$a" ); then TD_BIND="$kind $key"; return 0; fi
        done <<<"$TD_PEND"
        td_out "TIMED-UNBOUND no entry is headed \"$key\"; $kind takes the whole header line"; return 1 ;;
    esac
  fi
  case "$kind:$#" in
    ENTRY:1)
      key="$1"; key="${key#\#\# }"; key="${key#\#\#\# }"; TD_BIND=""
      while IFS=$'\037' read -r tag id file rest st sc ck; do
        [ "$tag" = R ] && [ "$id" = "$TD_DP" ] || continue
        # A caller that prints a header cut to 92 characters is held to that prefix.
        if [ "$rest" != "$key" ]; then [ "${#key}" -ge 80 ] && [ "${rest#"$key"}" != "$rest" ] || continue; fi
        case "$st" in
          SUPPRESSED)
            tok="$(printf '%s\n' "$rest" | LC_ALL=C awk '{ if (match($0, /(^|[^A-Za-z0-9])[Ss][0-9]+/)) { x = substr($0, RSTART, RLENGTH); sub(/^[^Ss]/, "", x); print x } else if (match($0, /story-[0-9]+[.0-9-]*[0-9]/)) print substr($0, RSTART, RLENGTH); else print $0 }')"
            [ -n "$ck" ] || { td_out "TIMED-UNBOUND the entry names no **Suppresses:** check; the (Recommended) line must carry: SUPPRESS ${sc:-core} <check> $tok"; return 1; }
            TD_BIND="SUPPRESS ${sc:-core} $ck $tok" ;;
          OVERRIDDEN) TD_BIND="WAIVE $rest" ;;
          # DECIDED_AUTONOMOUSLY: a hard block relabelled, which the escalation gate asks about.
          RESOLVED|DECIDED_AUTONOMOUSLY) TD_BIND="RESOLVE $rest" ;;
          *) td_out "TIMED-UNBOUND the entry \"$rest\" is ${st:-without a status}, not RESOLVED, OVERRIDDEN or SUPPRESSED"; return 1 ;;
        esac
      done <<<"$TD_RECS"
      [ -n "$TD_BIND" ] || { td_out "TIMED-UNBOUND no entry headed \"$key\" carries **Timed decision:** $TD_DP"; return 1; } ;;
    CORE-EDIT:*)
      [ "$#" -ge 1 ] || { td_out "TIMED-UNBOUND the (Recommended) line must carry: CORE-EDIT <path>, one per path"; return 1; }
      for a in "$@"; do TD_BIND="$TD_BIND${TD_BIND:+$'\n'}CORE-EDIT $a"; done ;;
    NONE:0) td_usage "--release NONE belongs to proceed, for a decision no program reads" ;;
    WAIVE:2|AUTHORIZE:1|HOLD:1|AUDIT-PAST:1|DECLARE:2) TD_BIND="$kind $*" ;;
    RULING:*) case "$*" in ?*" in "?*) TD_BIND="RULING $*" ;; *) td_usage "RULING takes <finding id> in <record>/<part>, or in <record>.md" ;; esac ;;
    ROUTE:2) case "$1:$2" in retro:S[0-9]*|next:S[0-9]*) TD_BIND="ROUTE $*" ;; *) td_usage "ROUTE takes retro|next and S<N>" ;; esac ;;
    PULL:2)
      case "$1" in Keep|Delete|Theirs|Ours|Blend) ;; *) td_usage "PULL takes Keep, Delete, Theirs, Ours or Blend" ;; esac
      case "$2" in *[!0-9a-f]*) td_usage "PULL takes a 64-hex digest" ;; esac
      TD_BIND="PULL $*" ;;
    MERGE:2)
      case "$2" in *[!0-9a-f]*) td_usage "MERGE takes a 40-hex head sha" ;; esac
      [ "${#2}" -eq 40 ] || td_usage "MERGE takes a 40-hex head sha"
      TD_BIND="MERGE #${1#\#} $2" ;;
    Confirm:1|Strike:1|Reword:1)
      case "$1" in LR-S[0-9]*-[0-9]*) TD_BIND="$kind $1" ;; *) td_usage "$kind takes an LR-S<N>-<m> id" ;; esac ;;
    Confirm:3) [ "$1" = scope ] || td_usage "Confirm takes an LR id, or scope S<N> <hash>"; TD_BIND="Confirm $*" ;;
    *) td_usage "--release $kind takes other targets (got $#); the header names each form" ;;
  esac
}

# td_corpus <file|dir> -> TD_CF/TD_CV, the corpus flag and value; non-zero with the reason in TD_WHY.
# THE PROJECT BOUNDARY: the transcript directory's name is the harness's encoding of the directory its session started
# in, so a session of another project releases nothing here. A linked worktree also answers for its main checkout.
td_corpus() {
  local f n=0 dir="" slug main
  TD_CF="$TD_CFLAG"; TD_CV="$TD_CVAL"
  if [ -z "$TD_CF" ]; then
    case "${CLAUDE_CODE_SESSION_ID:-}" in
      ''|*[!A-Za-z0-9-]*) TD_WHY="no session id, so this session's transcript cannot be found"; return 1 ;;
    esac
    for f in "${HOME:-/nonexistent}"/.claude/projects/*/"$CLAUDE_CODE_SESSION_ID".jsonl; do
      [ -r "$f" ] || continue
      n=$((n + 1)); TD_CV="$f"
    done
    [ "$n" -eq 1 ] || { TD_WHY="$n transcripts carry this session's id"; return 1; }
    if [ "$1" = file ]; then TD_CF="--transcript"; else TD_CF="--dir"; TD_CV="${TD_CV%/*}"; fi
  fi
  if [ "$TD_CF" = --dir ]; then dir="$TD_CV"; else dir="$(dirname "$TD_CV")"; fi
  [ -d "$dir" ] && [ -r "$TD_CV" ] || { TD_WHY="the transcript $TD_CV is not readable"; return 1; }
  dir="$(cd "$dir" && pwd)"; slug="${dir##*/}"
  for f in "$TD_ROOT" "$(cd "$TD_ROOT" 2>/dev/null && pwd -P)"; do
    [ "$slug" != "${f//[!A-Za-z0-9]/-}" ] || return 0
  done
  main="$(cd "$TD_ROOT" 2>/dev/null && unset GIT_DIR GIT_WORK_TREE && git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)"
  main="${main%/.git}"
  [ -z "$main" ] || [ "$slug" != "${main//[!A-Za-z0-9]/-}" ] || return 0
  TD_WHY="the transcript directory $slug is another project's, not $TD_ROOT's"
  return 1
}

# td_acted <verb>: the call that dates an act, as the transcript may hold it: this program's spelling, and the Go program's.
td_acted() { printf '%s\n%s' "timed-decision.sh $1 $TD_DP" "ai-dlc decision $1 $TD_DP"; }

# td_ask <act literals, one per line, or empty> <corpus kind> <plain binds, newline-separated> -> the predicate's answer in P_RC, P_L1, P_LATE
td_ask() {
  local acted="$1" want="$2" plain="$3" pred="$TD_SELF/validate-steering-budget.sh" l out f
  P_RC=3; P_L1=""; P_LATE=""; TD_AQ="$acted"; TD_WQ="$want"
  # The blocks and the failed calls stay those of the last question that named the acts.
  [ -z "$acted" ] || { P_BLOCKS=""; P_FAILS=""; }
  [ -f "$pred" ] || { TD_WHY="validate-steering-budget.sh is not beside this script"; return 1; }
  # A reply in a history that cannot be read is not a reply that was never sent.
  for f in "$TD_ROOT/_bmad-output/operator-requests-history.md" \
           "$TD_ROOT/_bmad-output/operator-answers-history.md"; do
    [ ! -e "$f" ] || td_readable "$f" || { TD_WHY="$f cannot be read"; return 1; }
  done
  td_corpus "$want" || return 1
  set -- "$TD_CF" "$TD_CV" --timed-proceed "$TD_DP" --facts
  # The bound only spares old transcripts, and must never hide the id's FIRST block: a reply to that one ends the id.
  # `**Proceeds at:**` moves when the block is shown again, so the bound is the filing time in the entry's header, less a
  # week in case the header was written again. A header with no time gives no bound, and the whole directory is read.
  if [ "$want" = dir ] && [[ $E_KEY =~ [0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}[0-9:.]*Z ]] && td_epoch "${BASH_REMATCH[0]}"; then
    td_iso $((TD_E - 604800)); set -- "$@" --since "$TD_I"
  fi
  while IFS= read -r l; do [ -z "$l" ] || set -- "$@" --binds "$l"; done <<<"$plain"
  while IFS= read -r l; do [ -z "$l" ] || set -- "$@" --binds-badged "$l"; done <<<"$TD_BIND$TD_ALSO"
  while IFS= read -r l; do [ -z "$l" ] || set -- "$@" --acted-path "$l"; done <<<"$acted"
  while IFS= read -r f; do [ -n "$f" ] && [ -f "$f" ] && set -- "$@" --pending "$f"; done <<<"$TD_PEND"
  # The answer is stdout; the predicate reports its corpus and its usage errors on stderr.
  out="$(bash "$pred" "$@" 2>/dev/null)"; P_RC=$?
  while IFS= read -r l; do
    [ -n "$P_L1" ] || P_L1="$l"
    case "$l" in
      "LATE-OPERATOR-RECORD "*) P_LATE="${l#LATE-OPERATOR-RECORD }" ;;
      "BLOCK "*) [ -z "$acted" ] || P_BLOCKS="$P_BLOCKS${l#BLOCK }"$'\n' ;;
      "FAILED-CALL "*) [ -z "$acted" ] || P_FAILS="$P_FAILS${l#FAILED-CALL }"$'\n' ;;
    esac
  done <<<"$out"
  case "$P_RC:$P_L1" in
    0:"MATCH "*) return 0 ;;
    2:NOMATCH-TRANSCRIPT-PRUNED*|2:NOMATCH-NO-RECORDS*) TD_WHY="$P_L1"; return 1 ;;
    2:NOMATCH*) return 0 ;;
    *) TD_WHY="the predicate exited $P_RC: ${P_L1:-no answer, so it may be older than this script}"; return 1 ;;
  esac
}

# td_entries <file> -> an operator history as records, the one reader of the entry format the capture hooks write. `H <heading>` opens an entry,
# `F <line>` is a non-blank line outside its body, `B <line>` a line of its body, `Z` the end of the file. A body ends at the
# entry's own `- Bytes:` count, so a fence line, a heading or a made-up entry in a message is body. `X <heading>` reports a
# malformed entry: no count, a count that does not end at a closing fence, or no body. Its body ends at the
# first fence line, and a later line may be quoted text or may be lost: the caller decides what an `X` means to it.
# The entry after one cut off before its closing fence is read as that one's body and is not listed.
# The heading of a multi-line `/command` message is followed by the first word of each later line, a "```text" among them. That one is no
# opener: the entry still has its count to come. Such a word holds no space, so it spells neither a count line nor a dated heading.
#
# `Q <line>` is a line of a QUOTED entry: a run of lines byte-identical, heading through closing fence, to a well-formed entry that stands
# earlier in the file, or anywhere in the other of the two histories beside it. The one blank line after the run goes with it. A run
# is `Q` inside a body, in place of an entry, and inside a malformed entry, whose body then goes on after it, up to that body's fence
# or to a dated heading that starts no run. Nothing else is ever `Q`: an altered, truncated, indented, `> `-prefixed or CRLF quote, a
# quote from another project's history and a made-up entry stay as they are. The words a reader judges are the `B` lines alone.
# Exit 1 when the file, or the other history where it exists, cannot be read; a list with no `Z` is not whole.
td_entries() {
  local f="$1" s="" k
  td_readable "$f" || return 1
  case "$f" in /*) ;; *) f="./$f" ;; esac
  case "${f##*/}" in
    operator-requests-history.md) s="${f%/*}/operator-answers-history.md"; k=a ;;
    operator-answers-history.md) s="${f%/*}/operator-requests-history.md"; k=q ;;
  esac
  if [ -n "$s" ] && [ -e "$s" ]; then
    td_readable "$s" || return 1
    td_scan seg="$k" "$s" seg=m "$f"
  else td_scan seg=m "$f"; fi
}
td_readable() { [ -f "$1" ] && [ -r "$1" ]; }

# td_own_words <requests history> <answers history>: a message on stdin -> `Q <line>` for each line of an entry of either
# history quoted in it, `B <line>` for every other line, then `Z`. A missing history holds no entry; an unreadable one is exit 1.
td_own_words() {
  local f k=q
  local -a segs
  segs=()
  for f in "$1" "$2"; do
    if [ -e "$f" ]; then
      td_readable "$f" || return 1
      case "$f" in /*) ;; *) f="./$f" ;; esac
      segs+=(seg="$k" "$f")
    fi
    k=a
  done
  td_scan ${segs+"${segs[@]}"} seg=o -
}

# td_scan [seg=<q|a|m|o> <file>]...: q the requests and a the answers, read for their entries; m the history to list; o the message
# to split. From q and a only an entry of that hook's own heading counts, so a copy quoted there never hides its original here.
td_scan() {
  LC_ALL=C awk '
    function out(l) { if (show) print l }
    function dated(l) { return l ~ /^## [0-9][0-9][0-9][0-9]-/ }
    function count_ahead(j, lim) {
      while (++j <= lim && !dated(a[j])) if (a[j] ~ /^- Bytes: [0-9]+$/) return 1
      return 0
    }
    # The well-formed entry s..e joins those a later run is compared with.
    function store(s, e) {
      if (part != "m" && (a[s] ~ / -- AskUserQuestion$/) != (part == "a")) return
      at[a[s], ++known[a[s]]] = s; last[s] = e
    }
    # The closing fence of the stored entry that the lines from the dated heading i repeat, within lim; 0 when none does.
    function run(i, lim,   c, s, m, len) {
      if (!(a[i] in known)) return 0
      for (c = 1; c <= known[a[i]]; c++) {
        s = at[a[i], c]; len = last[s] - s
        if (i + len > lim) continue
        for (m = 1; m <= len && a[i + m] == a[s + m]; m++) ;
        if (m > len) return i + len
      }
      return 0
    }
    function quoted(i, e, lim) {
      if (e < lim && a[e + 1] == "") e++
      for (; i <= e; i++) out("Q " a[i])
      return e
    }
    function text(i, lim,   e) {
      for (; i <= lim; i++) if (dated(a[i]) && (e = run(i, lim))) i = quoted(i, e, lim); else out("B " a[i])
    }
    # The first line past the body of a malformed entry: its fence, or, after a run, a dated heading that starts none.
    function rough_end(i, lim,   e, after) {
      for (; i <= lim && a[i] != "```"; i++) if (dated(a[i])) {
        if (e = run(i, lim)) { i = e; after = 1 } else if (after) break
      }
      return i
    }
    function shut() {
      if (fit) store(hs, he)
      else if (hs && !body) { out("X " substr(a[hs], 4)); body = 1 }
      fit = 0
    }
    function scan(i, lim,   e, got, need) {
      hs = 0; body = 0; fit = 0
      for (; i <= lim; i++) {
        if (dated(a[i])) {
          shut()
          if (e = run(i, lim)) { i = quoted(i, e, lim); continue }
          hs = i; need = 0; body = 0; out("H " substr(a[i], 4)); continue
        }
        if (!hs || a[i] != "```text" || (!body && !need && count_ahead(i, lim))) {
          if (hs && !body && !need && a[i] ~ /^- Bytes: [0-9]+$/) need = substr(a[i], 10) + 1
          if (a[i] ~ /[^ \t\r]/) out("F " a[i])
          continue
        }
        got = 0; e = i + 1
        while (e <= lim && got < need) got += length(a[e++]) + 1
        fit = (!body && need && got == need && e <= lim && a[e] == "```"); he = e
        if (!fit) { out("X " substr(a[hs], 4)); e = rough_end(i + 1, lim) }
        text(i + 1, e - 1)
        i = (e <= lim && a[e] != "```") ? e - 1 : e
        body = 1
      }
      shut()
    }
    { if (!(seg in lo)) lo[seg] = n + 1; a[++n] = $0; hi[seg] = n }
    END {
      for (c = 1; c <= 3; c++) {
        part = substr("qam", c, 1); show = (part == "m")
        if (part in lo) scan(lo[part], hi[part])
      }
      show = 1
      if ("o" in lo) text(lo["o"], hi["o"])
      print "Z"
    }' "$@"
}

# td_history <DP id> <from ISO or empty> <before ISO or empty> <newest|all> -> the operator's entries that answer this
# decision and are dated in that range: a typed request the hook tagged with the id, alone or among others (one tag line
# per decision the message names), or a captured answer whose question or body names it. Each is its heading, then `BODY <line>` per line; under `all` the heading opens `HEAD `. 1 when none.
td_history() {
  local h="$TD_ROOT/_bmad-output/operator-requests-history.md" a="$TD_ROOT/_bmad-output/operator-answers-history.md" id="$1" from="$2" to="$3" how="$4"
  [ -r "$h" ] || [ -r "$a" ] || return 1
  { [ ! -r "$h" ] || td_entries "$h"; [ ! -r "$a" ] || { echo A; td_entries "$a"; }; } \
    | LC_ALL=C awk -v id="$id" -v from="${from:0:19}" -v to="${to:0:19}" -v how="$how" '
    function names(l) { return l ~ ("(^|[^A-Za-z0-9_.-])" id "($|[^0-9])") }
    function keep(   i, t, o) {
      t = substr(ts, 1, 19)
      if (hd != "" && tag == id && t >= from && (to == "" || t < to)) {
        o = (how == "all" ? "HEAD " : "") hd
        for (i = 1; i <= n; i++) o = o "\n" "BODY " b[i]
        if (how == "all") { print o; found = 1 } else if (t >= best) { best = t; out = o; found = 1 }
      }
      hd = ""; tag = ""; n = 0
    }
    { l = substr($0, 3) }
    /^A/ { keep(); ans = 1; next }
    /^H/ { keep(); hd = l; ts = $2; next }
    /^F/ && !ans && l ~ /^- Pending decision: / { if ($5 == id) tag = id; next }
    /^F/ && ans && l ~ /^- Question/ { if (names(l)) tag = id; next }
    /^B/ { sub(/\r$/, "", l); if (ans && names(l)) tag = id; b[++n] = l }
    END { keep(); if (!found) exit 1; if (how != "all") print out }'
}

# td_agrees <body lines> -> 0 when the one non-blank line is a literal the (Recommended) line carries.
td_agrees() {
  local l one="" n=0
  while IFS= read -r l; do
    l="${l#BODY }"; l="${l#"${l%%[![:space:]]*}"}"; l="${l%"${l##*[![:space:]]}"}"
    [ -n "$l" ] || continue
    n=$((n + 1)); one="$l"
  done <<<"$1"
  [ "$n" = 1 ] || return 1
  case "$one" in "$TD_DP:"*) one="${one#"$TD_DP:"}"; one="${one#"${one%%[![:space:]]*}"}" ;; esac
  one="${one% (Recommended)}"
  while IFS= read -r l; do [ -z "$l" ] || [ "$l" != "$one" ] || return 0; done <<<"$TD_BIND"
  return 1
}

# td_late <act ISO>: every answer to this decision after the act, wherever it sits. 0 when the entry disposes of each.
td_late() {
  local all l hd="" body="" la="|$E_LA|"
  all="$(td_history "$TD_DP" "$1" "" all)" || return 0
  la="${la//|\#\# /|}"
  # An act already performed that cannot be undone stands. The reply is printed, and its remedy is a decision of its own.
  if [ "$E_IRR" = 1 ]; then
    while IFS= read -r l; do case "$l" in HEAD*) l="${l#HEAD }"; l="LATE-OPERATOR-RECORD ${l%% *} $l" ;; esac; TD_NOTE="$TD_NOTE$l"$'\n'; done <<<"$all"
    return 0
  fi
  while IFS= read -r l; do
    case "$l" in
      BODY*) body="$body$l"$'\n'; continue ;;
    esac
    if [ -n "$hd" ]; then
      case "$la" in *"|$hd|"*) ! td_agrees "$body" || hd="" ;; esac
      [ -z "$hd" ] || break
    fi
    hd="${l#HEAD }"; body=""
  done <<<"$all"$'\n'"HEAD "
  [ -n "$hd" ] || return 0
  td_out "TIMED-LATE-ANSWER ${hd%% *} the operator answered $TD_DP after it proceeded ($hd). When the reply is the recommended literal itself write **Late answer:** with that heading in its entry; when it agrees in other words quote it as **Operator authorization:** in place of the timed line; when it disagrees write **Reversed:** and undo the change"
  printf '%s' "$body"
  return 1
}

# td_advise: P_LATE, an operator message after the act that names no decision. It refuses nothing; the lead reads it. A
# captured answer to another question and a message tagged to a decision are not it, and then the next untagged request is the one to read.
td_advise() {
  local h="$TD_ROOT/_bmad-output/operator-requests-history.md" a="$TD_ROOT/_bmad-output/operator-answers-history.md" e lo hi m
  [ -n "$P_LATE" ] && td_epoch "$P_LATE" || return 0
  e="$TD_E"; td_iso $((e - 300)); lo="$TD_I"; td_iso $((e + 300)); hi="$TD_I"
  # near <file> <lo> <hi> [any]: the first untagged heading in the range, or the first of any kind
  near() {
    [ -r "$1" ] || return 0
    td_entries "$1" | LC_ALL=C awk -v lo="$2" -v hi="$3" -v any="${4:-}" '
      function keep() { if (hd != "" && !tag && !done) { print hd; done = 1 } hd = "" }
      /^H/ { keep(); tag = 0; if ($2 >= lo && (hi == "" || $2 <= hi)) hd = substr($0, 3); next }
      /^F - Pending decision: / && !any { tag = 1 }
      END { keep() }'
  }
  m="$(near "$h" "$lo" "$hi")"
  if [ -z "$m" ] && [ -n "$(near "$a" "$lo" "$hi"; near "$h" "$lo" "$hi" any)" ]; then
    m="$(near "$h" "$P_LATE" "")"
    [ -n "$m" ] || return 0
    P_LATE="${m%% *}"
  fi
  TD_NOTE="$TD_NOTE""LATE-OPERATOR-RECORD $P_LATE${m:+ $m}"$'\n'
}

# td_before [<act ISO>]: 0 when the operator answered this decision before the act, with the answer printed as exit 4 is.
# The predicate starts the quiet window at the id's first block, so a reply it can see has already refused. This reads what
# the hooks recorded, which also holds an answer the transcript corpus no longer shows. Either way the way on is a new id.
td_before() {
  local a
  a="$(td_history "$TD_DP" "" "${1:-}" newest)" && a="$(td_history "$TD_DP" "" "" newest)" || return 1
  td_say "$a"
}

# td_say <td_history's newest>: the reply as the answer, and a line after it where a call of this decision's act came before it.
td_say() {
  local hd="${1%%$'\n'*}" act
  td_out "TIMED-ANSWERED $hd"
  case "$1" in *$'\n'*) printf '%s\n' "${1#*$'\n'}" ;; esac
  while read -r _ act; do
    [ -n "$act" ] && [ "$act" != - ] || continue
    if ! [[ "${act:0:19}" > "${hd:0:19}" ]]; then
      echo "ACT-BEFORE-REPLY $act a call that proceeds on $TD_DP came before this reply: where something was done on it that the reply does not want, undo it"; return 0
    fi
  done <<<"$P_BLOCKS"
}

# td_answered: the predicate refused because the operator spoke. A typed reply the hook tagged with this id is the answer.
td_answered() {
  local ts="${P_L1#NOMATCH-OPERATOR-SPOKE}" a
  ts="${ts# }"; ts="${ts%% *}"
  if td_epoch "$ts"; then td_iso $((TD_E - 300)); ts="$TD_I"; else ts=""; fi
  a="$(td_history "$TD_DP" "$ts" "" newest)" || return 1
  td_say "$a"
}

# td_early: the predicate refused on a time, before it looked at what the operator said. 4: a reply was recorded for this
# decision after its block and before any act of the lead's; the newest reply is printed. 2: an act came before every
# reply; the refusal stands and names the reply. 1: neither.
td_early() {
  local shown act again="" until over="" a
  case "$P_L1" in NOMATCH-EARLY*|NOMATCH-ACTED-EARLY*) ;; *) return 1 ;; esac
  while read -r shown act; do
    [ -n "$shown" ] || continue
    until="$again"
    if [ "$act" != - ]; then
      if [ -z "$over" ] && a="$(td_history "$TD_DP" "$act" "$again" newest)"; then
        over="$P_L1 -- an act of this decision at $act came before the operator's reply (${a%%$'\n'*}), so the reply does not release it: quote the reply, or put the decision again under a new DP id"
      fi
      until="$act"
    fi
    if a="$(td_history "$TD_DP" "$shown" "$until" newest)" && a="$(td_history "$TD_DP" "$shown" "" newest)"; then
      td_say "$a"; return 4
    fi
    again="$shown"
  done <<<"$P_BLOCKS"
  [ -n "$over" ] || return 1
  td_out "$over"; return 2
}

# td_again: the call that wrote the newest **Proceeded:** line is known to have failed, and every act that did not fail is
# later than the line, whichever time the block was put up. The line was written between a failed call and its result; a
# call that is in no transcript, or whose end is not, may have done its work, so it leaves the decision spent. So does a
# line whose time is not in the one form that proceed writes.
td_again() {
  local wrote act from to
  td_epoch "$E_PR" || return 1
  wrote="$TD_E"; td_iso "$wrote"
  [ "$TD_I" = "$E_PR" ] || return 1
  [ -n "$P_BLOCKS" ] || return 1
  while read -r _ act; do
    [ -n "$act" ] && [ "$act" != - ] || continue
    td_epoch "$act" && [ "$TD_E" -gt "$wrote" ] || return 1
  done <<<"$P_BLOCKS"
  while read -r from to; do
    td_epoch "$from" && [ "$TD_E" -le "$wrote" ] || continue
    td_epoch "$to" && [ "$TD_E" -ge "$wrote" ] && return 0
  done <<<"$P_FAILS"
  return 1
}

td_nomatch() {
  local u b also rc
  td_early; rc=$?
  [ "$rc" = 1 ] || return "$rc"
  case "$P_L1" in NOMATCH-UNBOUND*)
    # The reply may name an option the badge is not on. Asked without the binding, only a reply counts: no MATCH does.
    u="$P_L1"; b="$TD_BIND"; also="$TD_ALSO"; TD_BIND=""; TD_ALSO=""
    td_ask "$TD_AQ" "$TD_WQ" "" || P_L1=""
    TD_BIND="$b"; TD_ALSO="$also"
    case "$P_L1" in NOMATCH-OPERATOR-SPOKE*) td_answered && return 4 ;; esac
    td_early; rc=$?
    [ "$rc" = 1 ] || return "$rc"
    P_L1="$u"; P_LATE="" ;;
  esac
  case "$P_L1" in
    NOMATCH-OPERATOR-SPOKE*) td_answered && return 4
      td_out "$P_L1 -- the operator spoke inside the window. If it answers this decision quote it, and a new proposal takes a new DP id. Any reply that is not about another decision ends this id, a question too: put the decision again under a new DP id" ;;
    NOMATCH-NO-HEADING*) td_out "$P_L1 -- no block for $TD_DP is in the transcript this check can read" ;;
    NOMATCH-UNBOUND*) td_out "$P_L1 -- the block's (Recommended) line must carry: ${TD_BIND//$'\n'/ ; }${TD_ALSO//$'\n'/ ; }" ;;
    *) td_out "$P_L1" ;;
  esac
  return 2
}

# td_irr_binds: an irreversible entry is bound to its act and to the warning the operator reads.
td_irr_binds() { TD_PLAIN="$E_IA"; TD_BIND="$TD_BIND${TD_BIND:+$'\n'}cannot be undone"; }

# td_verify_core: TD_DP loaded, TD_BIND set. The act must be dated from the transcript.
td_verify_core() {
  local verb=proceed t0 act rc
  TD_NOTE=""
  if [ "$E_IRR" = 1 ]; then
    td_irr_binds
    [ "$E_PF" = operator ] || verb=pre-act
  fi
  t0="$(date -u +%Y%m%d%H%M%S)"
  td_ask "$(td_acted "$verb")" dir "$TD_PLAIN" || { td_unver "$TD_WHY"; return $?; }
  if [ "$P_RC" -ne 0 ]; then td_nomatch; rc=$?; return "$rc"; fi
  act="${P_L1##* }"; TD_ACT="$act"
  act="${act//[!0-9]/}"; act="${act:0:14}"
  if [ -z "$act" ] || [ "$act" -ge "$t0" ]; then
    td_out "TIMED-NOT-PROCEEDED no successful \`timed-decision.sh $verb $TD_DP\` call is in the transcript; the window has passed, so run it now$([ "$verb" = pre-act ] || printf '%s' ", with its --release")"
    return 2
  fi
  ! td_before "$TD_ACT" || return 4
  td_late "$TD_ACT" || return 2
  td_advise
  td_out "$P_L1"; printf '%s' "$TD_NOTE"
}

# td_write <field line>: add the line to TD_DP's entry, below its Veto window line and every act line already there, so
# the newest act line is the last one.
td_write() {
  local t
  t="$(mktemp "$E_FILE.XXXXXX")" || return 1
  if ( LC_ALL=C TD_L="$1" awk -v id="$TD_DP" '
      NR == FNR {
        if (/^###? /) on = 0
        if (!at && /^\*\*Veto window:\*\*/ && match($0, /DP-[0-9]+-[0-9]+/) && substr($0, RSTART, RLENGTH) == id) { on = 1; at = FNR }
        if (on && /^\*\*(Proceeds at|Unbound|Proceeded|Act check|Act result):\*\*/) at = FNR
        next
      }
      { print }
      FNR == at { print ENVIRON["TD_L"]; done = 1 }
      END { exit !done }' "$E_FILE" "$E_FILE" > "$t" ) && cat "$t" > "$E_FILE"; then rm -f "$t"; return 0; fi
  rm -f "$t"; return 1
}

td_now() { TD_NOW="$(date -u +%Y-%m-%dT%H:%M:%SZ)"; }

td_proceed() {
  local rc
  td_load "$TD_DP" || return 2
  if [ "$E_IRR" = 1 ] && [ "$E_PF" != operator ]; then
    td_out "TIMED-WRONG-MODE $TD_DP names an act that cannot be undone; run timed-decision.sh pre-act $TD_DP"; return 2
  fi
  if [ -n "$E_PR" ] && { [ "$TD_NREL" -eq 0 ] || [ "$*" = NONE ] || [ -n "$E_UB" ]; }; then
    td_out "TIMED-SPENT $TD_DP already proceeded at $E_PR"; return 2
  fi
  [ "$TD_NREL" -gt 0 ] || td_usage "proceed needs --release <KIND> <target>..., the literal on the block's (Recommended) line, or --release NONE for a decision no program reads"
  if [ "$*" != NONE ]; then TD_LIT=1; td_bind "$@" || return 2
  elif [ "$E_IRR" = 1 ] || [ -n "$E_SV" ]; then
    td_out "TIMED-UNBOUND the gate reads $TD_DP (an act that cannot be undone, or a value that ships), so --release NONE is refused; name its literal"; return 2
  fi
  [ "$E_IRR" = 0 ] || td_irr_binds
  # Verify's question first: an act already dated too early makes verify refuse whatever is written here.
  td_ask "$(td_acted proceed)" dir "$TD_PLAIN" || { td_unver "$TD_WHY"; return $?; }
  if [ "$P_RC" -ne 0 ]; then td_nomatch; rc=$?; return "$rc"; fi
  [ -z "$E_PR" ] || td_again || { td_out "TIMED-SPENT $TD_DP already proceeded at $E_PR"; return 2; }
  # Then the stricter one, with no act: the operator's silence has to last until now.
  td_ask "" dir "$TD_PLAIN" || { td_unver "$TD_WHY"; return $?; }
  if [ "$P_RC" -ne 0 ]; then td_nomatch; rc=$?; return "$rc"; fi
  ! td_before || return 4
  if [ "$*" = NONE ]; then
    td_write "**Unbound:** no program reads this decision" || { td_out "TIMED-INCOMPLETE **Unbound:** could not be written to $E_FILE"; return 2; }
  fi
  td_now
  td_write "**Proceeded:** $TD_NOW" || { td_out "TIMED-INCOMPLETE **Proceeded:** could not be written to $E_FILE"; return 2; }
  td_out "$P_L1"
}

td_verify() {
  td_load "$TD_DP" || return 2
  td_one_record "$TD_DP" || return 2
  [ "$TD_NREL" -gt 0 ] || td_usage "verify needs --release <KIND> <target>..."
  [ -z "$E_UB" ] || { td_out "TIMED-UNBOUND $TD_DP proceeded with --release NONE and releases no record; put a new decision whose (Recommended) line carries: $*"; return 2; }
  td_bind "$@" || return 2
  td_verify_core
}

td_preact() {
  local rc=0 cmd="$TD_CMD" now
  TD_CLOSED=1
  td_load "$TD_DP" || return 2
  [ -n "$E_IA" ] && [ "$E_IA" != - ] || { td_out "TIMED-INCOMPLETE the entry of $TD_DP names no **Irreversible act:**"; return 2; }
  case "$E_PF" in
    lead) ;;
    operator) td_out "TIMED-NOT-LEADS the operator performs this act; a MATCH authorizes staging and never firing"; return 2 ;;
    *) td_out "TIMED-INCOMPLETE the entry of $TD_DP names no **Act performer:** lead or operator"; return 2 ;;
  esac
  if [ -n "$E_UB" ]; then td_out "TIMED-UNBOUND $TD_DP carries **Unbound:** and releases no act; put a new decision"; return 2; fi
  if [ -n "$cmd" ] && [ "$cmd" != "$E_IA" ]; then
    td_out "TIMED-UNBOUND the command is not the act the block named. Named: $E_IA"; return 2
  fi
  td_one_record "$TD_DP" || return 2
  if [ -n "$E_AC" ]; then
    # Only a merge that failed may run again under its own decision: a failed merge changed nothing.
    case "$cmd:$E_AR" in
      "gh pr merge "*:*"rc=0"|"gh pr merge "*:|"gh pr merge "*:-) rc=1 ;;
      "gh pr merge "*:*"rc="*) case "$E_AC" in *" MATCH $cmd") ;; *) rc=1 ;; esac ;;
      *) rc=1 ;;
    esac
    [ "$rc" = 0 ] || { td_out "TIMED-SPENT $TD_DP already released one act (**Act check:** $E_AC); a further act needs a new decision"; return 2; }
  fi
  if ! td_epoch "$E_PA"; then td_out "TIMED-INCOMPLETE the entry of $TD_DP carries no readable **Proceeds at:**"; return 2; fi
  td_now; now="$TD_E"; td_epoch "$TD_NOW"
  if [ $((TD_E - now)) -gt 86400 ]; then
    td_out "TIMED-STALE $TD_DP was due more than 24 hours ago; show it again with a fresh **Proceeds at:** and wait its window, under the same id only when the operator sent no reply since its first block, else under a new DP id"; return 2
  fi
  if [ "$TD_NREL" -gt 0 ]; then td_bind "$@" || return 2; fi
  td_irr_binds
  # What verify and arm will ask once the act is done, then the stricter question with no act.
  for rc in dir file; do
    if [ "$rc" = dir ]; then td_ask "$(td_acted pre-act)" dir "$TD_PLAIN"; else td_ask "" file "$TD_PLAIN"; fi \
      || { td_unver "$TD_WHY"; return 2; }
    if [ "$P_RC" -ne 0 ]; then
      td_nomatch; [ $? -eq 4 ] && echo "The operator answered: act on those words, not on this decision."
      return 2
    fi
  done
  if td_before; then echo "The operator answered: act on those words, not on this decision."; return 2; fi
  td_write "**Act check:** $TD_NOW MATCH${cmd:+ $cmd}" || { td_out "TIMED-INCOMPLETE **Act check:** could not be written to $E_FILE; the act is not released"; return 2; }
  td_out "$P_L1"
}

td_arm() {
  local since="$1" deploy="$2" tag id rest n=0 bad=0 fail=0 now f rc
  if [ -z "$since" ]; then
    # The previous gate's last row: this gate writes its own after Check 2.
    f="$TD_ROOT/_bmad-output/implementation-artifacts/gate-metrics.jsonl"
    [ ! -r "$f" ] || since="$(LC_ALL=C awk 'match($0, /"ts"[ ]*:[ ]*"[^"]*"/) { x = substr($0, RSTART, RLENGTH) } END { sub(/^"ts"[ ]*:[ ]*"/, "", x); sub(/"$/, "", x); print x }' "$f")"
  fi
  if [ -n "$since" ]; then td_epoch "$since" || td_usage "--since-gate takes an ISO UTC time (got $since)"; since="$TD_E"; else since=0; fi
  td_now; td_epoch "$TD_NOW"; now="$TD_E"
  while IFS=$'\037' read -r tag id rest; do
    [ "$tag" = D ] || continue
    TD_DP="$id"; TD_BIND=""; TD_PLAIN=""; TD_CLOSED=1; TD_LINE=""
    IFS=$'\037' read -r E_FILE E_KEY E_ST E_FS E_PA E_RV E_PR E_IA E_PF E_RB E_AC E_AR E_SV E_LA E_NT E_UB <<<"$rest"
    [ -z "$E_RV" ] && [ -z "$E_NT" ] || continue
    E_IRR=0
    if [ -n "$E_IA" ]; then E_IRR=1; else case "$E_FS" in *deploy-validate*) [ -n "$E_RB" ] || E_IRR=1 ;; esac; fi
    [ "$E_IRR" = 1 ] || { [ "$deploy" = 1 ] && [ -n "$E_SV" ]; } || continue
    if ! td_epoch "$E_PA"; then echo "FAIL: $id has no readable **Proceeds at:** ($E_KEY)"; n=$((n + 1)); bad=$((bad + 1)); continue; fi
    if [ "$TD_E" -gt "$now" ]; then
      [ "$deploy" = 1 ] && [ -n "$E_SV" ] && [ "${id%-*}" = "DP-$TD_SPRINT" ] || continue
      echo "FAIL: $id decides a value that ships (${E_SV}) and its window is open until $E_PA; deploy after it"; n=$((n + 1)); bad=$((bad + 1)); continue
    fi
    [ "$TD_E" -ge "$since" ] || { [ "$deploy" = 1 ] && [ -n "$E_SV" ] && [ "${id%-*}" = "DP-$TD_SPRINT" ]; } || continue
    n=$((n + 1))
    if [ -n "$E_UB" ]; then echo "FAIL: $id TIMED-UNBOUND it carries **Unbound:**, which a decision this gate reads cannot"; bad=$((bad + 1)); continue; fi
    # An act that ran and failed is on record, not an act nobody checked.
    case "$E_AC:$E_AR" in
      :*|*" rc=0") ;;
      *" rc="*) fail=$((fail + 1)); f="a further try needs a new decision"; case "$E_IA" in "gh pr merge "*|"\`gh pr merge "*) f="the merge may run again under this decision" ;; esac
        echo "ACT-FAILED: $id was checked, ran and failed (${E_AR##* }): $f"; continue ;;
    esac
    if ! td_load "$id" > /dev/null || ! td_one_record "$id" > /dev/null; then
      echo "FAIL: $TD_LINE"; bad=$((bad + 1)); continue
    fi
    [ -z "$E_SV" ] || TD_BIND="$E_SV"
    td_verify_core > /dev/null; rc=$?
    if [ "$rc" -eq 0 ]; then echo "OK: $id ${TD_LINE}"; printf '%s' "$TD_NOTE"; else echo "FAIL: $id $TD_LINE"; bad=$((bad + 1)); fi
  done <<<"$TD_RECS"
  if [ "$bad" -gt 0 ]; then
    echo "TIMED-ARM: FAIL -- $bad of $n timed decision(s) in scope have no dated release. An act performed without its check is reported to the operator; one not performed is closed with **Not taken:** <reason>."
    return 1
  fi
  if [ "$n" -eq 0 ]; then echo "TIMED-ARM: EXAMINED NOTHING -- no irreversible timed decision came due since the previous gate."
  else echo "TIMED-ARM: OK -- $n timed decision(s) in scope, each with a dated release$([ "$fail" = 0 ] || echo " or, for $fail, a failed act on record")."; fi
}

td_main() {
  set -u
  local mode="${1:-}" since="" deploy=0 rc a
  TD_SELF="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# --- AI_DLC_ROOT ------------------------------------------------------------
  TD_SCRIPT_DIR="$TD_SELF"
  TD_ROOT="${AI_DLC_PROJECT_ROOT:-}"
  [ -n "$TD_ROOT" ] || TD_ROOT="$(ai_dlc_resolve_root "$TD_SCRIPT_DIR" || true)"
  [ -n "$TD_ROOT" ] || TD_ROOT="${CLAUDE_PROJECT_DIR:-}"
  [ -n "$TD_ROOT" ] || TD_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
  [ -n "$TD_ROOT" ] || { echo "timed-decision: cannot resolve the project root from ${TD_SCRIPT_DIR}; set AI_DLC_PROJECT_ROOT" >&2; exit 1; }
# --- end AI_DLC_ROOT --------------------------------------------------------
  TD_ROOT="${TD_ROOT%/}"
  TD_DP=""; TD_CFLAG=""; TD_CVAL=""; TD_PEND=""; TD_CLOSED=0; TD_ALSO=""; TD_NREL=0; TD_LIT=0; TD_CMD=""; TD_BIND=""; TD_PLAIN=""
  TD_WHY=""; TD_LINE=""; TD_NOTE=""; TD_BADFILE=""; TD_SPRINT=""
  # MODE_DISPATCH_BEGIN
  case "$mode" in
    proceed|verify|pre-act) shift; TD_DP="${1:-}"; [ $# -gt 0 ] && shift
      [[ $TD_DP =~ ^DP-[0-9]+-[0-9]+$ ]] || td_usage "$mode takes DP-<sprint>-<n> directly after it (got '$TD_DP')"
      TD_SPRINT="${TD_DP#DP-}"; TD_SPRINT="${TD_SPRINT%-*}" ;;
    arm) shift ;;
    entries) [ $# -eq 2 ] || td_usage "entries takes one file"; td_entries "$2"; exit $? ;;
    own-words) [ $# -eq 3 ] || td_usage "own-words takes the requests history and the answers history, and the message on stdin"
      td_own_words "$2" "$3"; exit $? ;;
    -h|--help) awk 'NR == 1 { next } !/^#/ { exit } { print }' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) td_usage "the mode is proceed, verify, pre-act, entries, own-words or arm" ;;
  esac
  # MODE_DISPATCH_END
  local rel=()
  while [ $# -gt 0 ]; do
    a="$1"; shift
    case "$a" in
      --) [ "$mode" = pre-act ] && [ $# -eq 1 ] && [ -n "$1" ] || td_usage "-- belongs to pre-act and takes the act as ONE quoted argument, exactly as **Irreversible act:** states it"
          TD_CMD="$1"; shift ;;
      --closed) TD_CLOSED=1 ;;
      --before-deploy) deploy=1 ;;
      --release)
        while [ $# -gt 0 ]; do case "$1" in --*) break ;; esac; rel+=("$1"); shift; TD_NREL=$((TD_NREL + 1)); done
        [ "$TD_NREL" -gt 0 ] || td_usage "--release needs a kind" ;;
      --transcript|--dir|--pending|--also|--since-gate|--sprint)
        [ $# -gt 0 ] || td_usage "$a needs a value"
        case "$a" in
          --transcript|--dir) [ "$mode" != pre-act ] || td_usage "pre-act reads this session's own transcript and takes no $a"
            TD_CFLAG="$a"; TD_CVAL="$1" ;;
          --pending) TD_PEND="$TD_PEND${TD_PEND:+$'\n'}$1" ;;
          --also) TD_ALSO="$TD_ALSO"$'\n'"$1" ;;
          --since-gate) since="$1" ;;
          --sprint) TD_SPRINT="${1#[Ss]}" ;;
        esac
        shift ;;
      *) td_usage "unknown argument: $a" ;;
    esac
  done
  [ "$deploy" = 0 ] || [ -n "$TD_SPRINT" ] || td_usage "--before-deploy needs --sprint S<N>"
  [ -n "$TD_PEND" ] || TD_PEND="$TD_ROOT/docs/escalations/pending.md"$'\n'"$TD_ROOT/docs/escalations/pending-archive.md"
  if ! td_records; then
    td_unver "$TD_BADFILE could not be read"; exit $?
  fi
  case "$mode" in
    proceed) td_proceed ${rel+"${rel[@]}"}; exit $? ;;
    verify) td_verify ${rel+"${rel[@]}"}; exit $? ;;
    arm) td_arm "$since" "$deploy"; exit $? ;;
  esac
  td_preact ${rel+"${rel[@]}"} || exit $?
  [ -n "$TD_CMD" ] || exit 0
  ( bash -c "$TD_CMD" ); rc=$?
  td_now
  td_write "**Act result:** $TD_NOW rc=$rc" || echo "timed-decision: **Act result:** rc=$rc could not be written to $E_FILE" >&2
  echo "TIMED-ACT rc=$rc"
  [ "$rc" -eq 0 ] || exit 1
}

[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
td_main "$@"
