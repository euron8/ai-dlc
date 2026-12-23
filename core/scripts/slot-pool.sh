#!/usr/bin/env bash
# slot-pool.sh -- one worker-slot pool per user on a box, shared by every fixture runner (BL-1373).
#
#   bash slot-pool.sh status                      the policy, the slots, who holds them, who waits, what is dead
#   bash slot-pool.sh check                       validate the policy file; exit 0 valid, 1 not
#   bash slot-pool.sh set <directive ...>         add or replace one policy line; `set total <n>` creates the policy
#   bash slot-pool.sh unset ceiling | class <name> | hold [<reason>]
#
# WHERE. `<base>/slot-pool/`, <base> being AI_DLC_VERDICT_STORE with a trailing counted-<vk> removed, default
# ~/.cache/ai-dlc/verdicts. The pool is ON for a run only while `<base>/slot-pool/policy` is readable and the run is not
# inside another pool (PREPUSH_POOL_DEPTH 0). Every caller tests that with builtins BEFORE it sources this file.
#
# THE POLICY, one directive a line; a `#` at the start of a line or after a blank opens a comment:
#   total <n>                                   required; 0 starts nothing new
#   ceiling <n>                                 the most one run may hold; also a run's width when it names none
#   hold <n> <reason ...>                       subtracted from total; zero or more
#   class <name> <rank> [min <n>] [max <n>]     rank 1 is served first
#   default <name>                              the class of a run that names none the policy lists
# It is re-read before every claim, so an edit applies to the next unit started: a raise at once, a lower as running
# units end. An edit that does not parse leaves the last valid reading in force. The pool signals nothing.
#
# FILES. `slots/<n>` is one held slot: `<feeder pid> <class> <unit> <worker pid or -> <feeder start time>`, and once the
# worker is known ` | <worker start time>`. It is made by `ln` of the claimer's OWN owner file, which succeeds for one
# caller and carries its owner from its first instant. `slots/<n>.take` marks a take-over in progress and is a link to the
# taker's owner line, `slots/.o.*` are owner files not yet linked or already replaced, `wait/<class>.<pid>` is a waiter
# (its content the start time), `log` holds `<utc> <pid> <class> <event>` lines.
# LEFTOVERS. A starting run (sp_start) deletes the `wait/*` and `slots/.o.*` files whose pid no longer answers, and those
# under its own pid that carry another start time (an earlier process had the pid). It leaves
# `slots/<n>` and `slots/<n>.take`: a dead slot is taken over in place by the next claim that needs it, and a dead run's
# .take is removed by that same claim.
# A SLOT IS LIVE while its feeder or its recorded worker is: alive, not a zombie, and with the start time recorded for it.
# A pid that answers `kill -0` and has no `ps` row is live (a sandbox denies ps), and so is an owner that does not parse.
# Start times are always read under TZ=UTC0 LC_ALL=C: `ps` renders them in the reader's zone and locale otherwise.
#
# THE ORDER. A waiting feeder claims when fewer than E slots (total minus the holds) are live and no waiting class comes
# before its own: classes under their `min` first, then better rank. Order is read with no lock, so two feeders in one
# instant can swap a unit; the bound is the slot name, not the order.
#
# FUNCTIONS (all others are internal, `sp_`):
#   slot_init <push|pregate|seed|census|trace|detached>   sets SLOT_DIR SLOT_CLASS SLOT_CEILING; 1 = off, one stderr line
#   slot_width <explicit or empty>                        the -P to use with the pool on
#   slot_feed <kdir> <stop file> [--width <n>] [--nul | --word1]
#                                                         stdin records out one by one, each once a slot is held for it.
#                                                         --width is the -P the caller gave xargs; without it, SLOT_CEILING
#   slot_peak <kdir>, slot_end_line <kdir>                the peak; the run's closing line. The feeder can outlive xargs
#                                                         by one poll, so the caller prints the closing line itself
#   slot_take_one <unit>, slot_free_one                   one slot for the calling shell. Nothing is taken when the
#                                                         process that started this one already holds a live slot
# Sourcing this file defines functions and nothing else.

sp_num() { case "${1:-}" in ''|*[!0-9]*|??????*) return 1 ;; esac; return 0; }
sp_name() { local LC_ALL=C; case "${1:-}" in [a-z]*) ;; *) return 1 ;; esac; case "$1" in *[!a-z0-9-]*) return 1 ;; esac; return 0; }
sp_utc() { date -u +%Y-%m-%dT%H:%M:%SZ; }

sp_base() { # sets SLOT_DIR; 1 when there is no store base
  local b="${AI_DLC_VERDICT_STORE:-}"
  [ -n "$b" ] || [ -z "${HOME:-}" ] || b="$HOME/.cache/ai-dlc/verdicts"
  b="${b%/}"
  case "$b" in */counted-*) b="${b%/counted-*}" ;; esac
  case "$b" in '') SLOT_DIR=""; return 1 ;; /*) ;; *) b="$PWD/$b" ;; esac
  SLOT_DIR="$b/slot-pool"
}

# --- the policy -------------------------------------------------------------------------------------------------------
# sp_policy_line <words of one line>: judges one directive into the sp_policy_read locals.
sp_policy_line() {
  local d="$1" nm rk mn=0 mx=-
  shift
  case "$d" in
    total) [ $# -eq 1 ] && sp_num "$1" && [ -z "$tot" ] || return 1; tot=$((10#$1)) ;;
    ceiling) [ $# -eq 1 ] && sp_num "$1" && [ -z "$ceil" ] && [ "$((10#$1))" -ge 1 ] || return 1; ceil=$((10#$1)) ;;
    hold) [ $# -ge 2 ] && sp_num "$1" || return 1; holds=$((holds + 10#$1)) ;;
    default) [ $# -eq 1 ] && sp_name "$1" && [ -z "$def" ] || return 1; def="$1" ;;
    class)
      [ $# -ge 2 ] && sp_name "$1" && sp_num "$2" && [ "$((10#$2))" -ge 1 ] || return 1
      nm="$1"; rk=$((10#$2)); shift 2
      case " $cls" in *" $nm:"*) return 1 ;; esac
      while [ $# -gt 0 ]; do
        [ $# -ge 2 ] && sp_num "$2" || return 1
        case "$1" in min) mn=$((10#$2)) ;; max) mx=$((10#$2)) ;; *) return 1 ;; esac
        shift 2
      done
      [ "$mx" = - ] || [ "$mx" -ge "$mn" ] || return 1
      [ "$rk" -lt "$last" ] || last=$((rk + 1))
      cls="$cls$nm:$rk:$mn:$mx " ;;
    *) return 1 ;;
  esac
}
# sp_policy_read <file>: 0 and the SP_* reading replaced, or 1 with SP_ERR and the previous reading untouched.
sp_policy_read() {
  local line n=0 tot="" ceil="" holds=0 cls="" def="" last=1 IFS=$' \t'
  SP_ERR=""
  if [ ! -f "$1" ] || [ ! -r "$1" ]; then SP_ERR="no readable policy file"; return 1; fi
  while IFS= read -r line || [ -n "$line" ]; do
    n=$((n + 1))
    line="${line%%[[:blank:]]#*}"
    case "$line" in ''|'#'*) continue ;; *[![:blank:]]*) ;; *) continue ;; esac
    # shellcheck disable=SC2086 # the split into words is the point
    sp_policy_line $line || { SP_ERR="line $n does not parse: $line"; return 1; }
  done 2>/dev/null < "$1"
  [ -n "$tot" ] || { SP_ERR="no total line"; return 1; }
  if [ -n "$def" ]; then case " $cls" in *" $def:"*) ;; *) SP_ERR="default names $def, which has no class line"; return 1 ;; esac; fi
  SP_TOTAL="$tot"; SP_HOLDS="$holds"; SP_CEIL="$ceil"; SP_CLS="$cls"; SP_DEF="$def"; SP_LAST="$last"
  SP_E=$((tot - holds)); [ "$SP_E" -ge 0 ] || SP_E=0
}
sp_class() { # <name>: sets SP_RK SP_MN SP_MX; 1 (last rank, no min, no max) when the policy does not list it
  local w IFS=$' \t\n'
  SP_RK="$SP_LAST"; SP_MN=0; SP_MX=-
  for w in $SP_CLS; do
    [ "${w%%:*}" = "$1" ] || continue
    w="${w#*:}"; SP_RK="${w%%:*}"; w="${w#*:}"; SP_MN="${w%%:*}"; SP_MX="${w#*:}"
    return 0
  done
  return 1
}
sp_resolve() { # sets SLOT_CLASS from SP_REQ under the current reading; 1 when the policy does not list SP_REQ
  SLOT_CLASS="$SP_REQ"
  sp_class "$SP_REQ" && return 0
  [ -z "$SP_DEF" ] || SLOT_CLASS="$SP_DEF"
  return 1
}
# sp_refresh: re-reads the policy; one line when E, the ceiling or this run's class row moved, one when it stops parsing.
sp_refresh() {
  local fp
  if sp_policy_read "$SLOT_DIR/policy"; then
    SP_BAD=""
    sp_resolve || :
    sp_class "$SLOT_CLASS" || :
    fp="$SP_E slots, ceiling ${SP_CEIL:--}, class $SLOT_CLASS rank $SP_RK min $SP_MN max $SP_MX"
    if [ "$fp" != "$SP_FP" ]; then
      [ -z "$SP_FP" ] || sp_event "policy changed: $fp"
      SP_FP="$fp"
    fi
  elif [ "$SP_BAD" != "$SP_ERR" ]; then
    SP_BAD="$SP_ERR"; sp_event "policy not usable ($SP_ERR); the last valid reading stays: $SP_E slots"
  fi
}
sp_event() { # <text>: one timed line on stderr and in the pool's log
  local t
  t="$(sp_utc)"
  printf 'slot pool: %s %s\n' "$t" "$1" >&2
  { printf '%s %s %s %s\n' "$t" "$SP_ME" "$SLOT_CLASS" "$1" >> "$SLOT_DIR/log"; } 2>/dev/null
}

# --- processes --------------------------------------------------------------------------------------------------------
# sp_identity: SP_ME is the pid of the shell that calls this, a subshell included, where $$ is not; SP_ST its start time.
sp_identity() {
  local IFS=$' \t\n'
  SP_ME="$(exec sh -c 'printf %s "$PPID"')"
  # shellcheck disable=SC2046
  set -- $(TZ=UTC0 LC_ALL=C ps -o lstart= -p "$SP_ME" 2>/dev/null)
  if [ $# -eq 5 ]; then SP_ST="$*"; else SP_ST=-; fi
}
sp_ps_rows() { while [ $# -ge 7 ]; do SP_PSS[$1]="$2"; SP_PST[$1]="$3 $4 $5 $6 $7"; shift 7; done; }
sp_ps() { # one `ps` over every pid the last scans saw and this run's own workers
  local n p l="$SP_ME" IFS=$' \t\n'
  for n in $SP_TL; do [ -z "${SP_TF[$n]}" ] || l="$l,${SP_TF[$n]}"; done
  for n in $SP_SL; do
    [ -z "${SP_OF[$n]}" ] || l="$l,${SP_OF[$n]}"
    [ "${SP_OW[$n]}" = - ] || l="$l,${SP_OW[$n]}"
  done
  for p in $SP_WP; do l="$l,$p"; done
  for n in $SP_MY; do [ -z "${SP_UW[$n]:-}" ] || l="$l,${SP_UW[$n]}"; done
  SP_PSS=(); SP_PST=()
  # shellcheck disable=SC2046
  sp_ps_rows $(TZ=UTC0 LC_ALL=C ps -o pid= -o stat= -o lstart= -p "$l" 2>/dev/null)
}
sp_alive() { # <pid> <start time or -> : judged on the last sp_ps
  kill -0 "$1" 2>/dev/null || return 1
  case "${SP_PSS[$1]:-}" in '') return 0 ;; Z*) return 1 ;; esac
  [ "$2" = - ] || [ "${SP_PST[$1]}" = "$2" ]
}

# --- the slots and the waiters ---------------------------------------------------------------------------------------
# sp_owner <file>: one owner line into SP_LINE (its fields one blank apart) and the caller's a (feeder) b (class) c (unit) d (worker) e (feeder start)
# w (worker start, - when the line has none).
sp_owner() {
  a=""; b=""; c=""; d=""; e=""; w=-
  { read -r a b c d e < "$1"; } 2>/dev/null
  SP_LINE="$a $b $c $d $e"
  case "$e" in *' | '*) w="${e#* | }"; e="${e%% | *}" ;; esac
}
sp_scan() { # SP_SL: the slot numbers on disk; SP_OF/OC/OU/OW/OS/OX/OR: each one's owner (SP_OF empty: unreadable), OR its whole line
  local f n a b c d e w IFS=$' \t\n'
  SP_SL=""; SP_RAW=0; SP_TL=""
  for f in "$SLOT_DIR"/slots/[1-9]*; do
    n="${f##*/}"
    case "$n" in # a take-over: SP_TL its slot number, SP_TF/TC/TS/TR the taker
      *.take) n="${n%.take}"; sp_num "$n" && [ -e "$f" ] || continue
              sp_owner "$f"; case "$a" in *[!0-9]*) a="" ;; esac; [ -n "$e" ] || a=""
              SP_TF[$n]="$a"; SP_TC[$n]="${b:--}"; SP_TS[$n]="$e"; SP_TR[$n]="$SP_LINE"; SP_TL="$SP_TL$n "; continue ;;
    esac
    sp_num "$n" && [ -e "$f" ] || continue
    sp_owner "$f"
    case "$a" in ''|*[!0-9]*) a="" ;; esac
    case "$d" in -) ;; ''|*[!0-9]*) a="" ;; esac
    [ -n "$e" ] || a=""
    [ -n "$a" ] || d=-
    SP_OF[$n]="$a"; SP_OC[$n]="${b:--}"; SP_OU[$n]="${c:--}"; SP_OW[$n]="$d"; SP_OS[$n]="$e"; SP_OX[$n]="$w"; SP_OR[$n]="$SP_LINE"
    SP_SL="$SP_SL$n "; SP_RAW=$((SP_RAW + 1))
  done
}
sp_wscan() { # SP_WP: the other waiters' pids; SP_WC/SP_WS: class and start time by pid
  local f p s IFS=$' \t\n'
  SP_WP=""
  for f in "$SLOT_DIR"/wait/*.*; do
    p="${f##*.}"
    case "$p" in ''|*[!0-9]*|"$SP_ME") continue ;; esac
    s=""; { read -r s < "$f"; } 2>/dev/null
    f="${f##*/}"; SP_WC[$p]="${f%.*}"; SP_WS[$p]="${s:--}"
    SP_WP="$SP_WP$p "
  done
}
sp_judge() { # after sp_scan, sp_wscan and sp_ps: SP_H live slots, SP_DEAD the dead ones, SP_LC their classes
  local n IFS=$' \t\n'
  SP_H=0; SP_DEAD=" "; SP_LC=" "
  for n in $SP_SL; do
    if [ -z "${SP_OF[$n]}" ] || sp_alive "${SP_OF[$n]}" "${SP_OS[$n]}" \
      || { [ "${SP_OW[$n]}" != - ] && sp_alive "${SP_OW[$n]}" "${SP_OX[$n]}"; }; then
      SP_H=$((SP_H + 1)); SP_LC="$SP_LC${SP_OC[$n]} "
    else SP_DEAD="$SP_DEAD$n "; fi
  done
}
sp_look() { sp_scan; sp_wscan; sp_ps; sp_judge; }
sp_held() { # <class>: SP_HC, its live slots
  local w IFS=$' \t\n'
  SP_HC=0
  for w in $SP_LC; do [ "$w" != "$1" ] || SP_HC=$((SP_HC + 1)); done
}
sp_key() { # <class>: SP_K, its place in the order (lower first); 1 when the class is at its max and so does not wait
  sp_held "$1"; sp_class "$1" || :
  [ "$SP_MX" = - ] || [ "$SP_HC" -lt "$SP_MX" ] || return 1
  if [ "$SP_HC" -lt "$SP_MN" ]; then SP_K="$SP_RK"; else SP_K=$((SP_RK + 1000000)); fi
}
sp_ahead() { # SP_AH: the best waiting class that comes before this run's, or -; 1 when this run's class is at its max
  local p mine best IFS=$' \t\n'
  SP_AH=-
  sp_key "$SLOT_CLASS" || return 1
  mine="$SP_K"; best="$mine"
  for p in $SP_WP; do
    [ "${SP_WC[$p]}" != "$SLOT_CLASS" ] || continue
    sp_alive "$p" "${SP_WS[$p]}" || continue
    case "${SP_PSS[$p]:-}" in T*) continue ;; esac
    sp_key "${SP_WC[$p]}" || continue
    [ "$SP_K" -ge "$best" ] || { best="$SP_K"; SP_AH="${SP_WC[$p]}"; }
  done
  return 0
}
sp_wait_on() {
  local f="$SLOT_DIR/wait/$SLOT_CLASS.$SP_ME"
  [ "$SP_WF" != "$f" ] || return 0
  sp_wait_off
  { printf '%s\n' "$SP_ST" > "$f"; } 2>/dev/null && SP_WF="$f"
}
sp_wait_off() { [ -z "$SP_WF" ] || rm -f "$SP_WF"; SP_WF=""; }

# sp_put <file> [<worker pid> <worker start>]: writes an owner line for SP_UNIT under this run's identity. A blank in the unit would
# shift the fields after it, and an owner that does not parse counts as live for good.
sp_put() {
  local u="${SP_UNIT//[[:space:]]/_}"
  printf '%s %s %s %s %s%s\n' "$SP_ME" "$SLOT_CLASS" "${u:--}" "${2:--}" "$SP_ST" "${2:+ | ${3:--}}" > "$1"
}
sp_mine() { # <n>: 0 while slot <n> is still this run's
  local a b c d e w IFS=$' \t\n'
  sp_owner "$SLOT_DIR/slots/$1"
  [ "$a" = "$SP_ME" ] && [ "$e" = "$SP_ST" ]
}
sp_drop() { # <n>: frees slot <n> if it is this run's
  local n IFS=$' \t\n' l=""
  if sp_mine "$1"; then rm -f "$SLOT_DIR/slots/$1" "${SP_UT[$1]}"; else rm -f "${SP_UT[$1]}"; fi
  for n in $SP_MY; do [ "$n" = "$1" ] || l="$l$n "; done
  SP_MY="$l"; SP_MYN=$((SP_MYN - 1))
}
sp_take() { # <n> <own file>: puts the own file over the DEAD slot <n>, in place; 1 when another run is ahead of this one
  local s="$SLOT_DIR/slots/$1" a b c d e w IFS=$' \t\n'
  if ! ln "$2" "$s.take" 2>/dev/null; then
    # Only the .take the last scan read, by a taker the last ps read dead, is removed; any other is a live take-over.
    case " $SP_TL" in *" $1 "*) ;; *) return 1 ;; esac
    [ -n "${SP_TF[$1]}" ] && ! sp_alive "${SP_TF[$1]}" "${SP_TS[$1]}" || return 1
    sp_owner "$s.take"; [ "$SP_LINE" = "${SP_TR[$1]}" ] || return 1
    rm -f "$s.take"; ln "$2" "$s.take" 2>/dev/null || return 1
  fi
  sp_owner "$s"
  if [ "$SP_LINE" != "${SP_OR[$1]}" ] || [ ! "$s.take" -ef "$2" ]; then [ ! "$s.take" -ef "$2" ] || rm -f "$s.take"; return 1; fi
  mv -f "$2" "$s"; rm -f "$s.take"
}
# sp_claim: one attempt for SP_UNIT. 0 = held (SP_GOT). 1 = refused, SP_WHY its reading. A free slot with nobody waiting
# costs one `ln`; anything else costs one `ps`, which covers every holder, waiter and own worker.
sp_claim() {
  local n t
  SP_WHY=""; SP_GOT=""
  sp_class "$SLOT_CLASS" || :
  sp_scan; sp_wscan
  if [ -n "$SP_WP" ] || [ "$SP_RAW" -ge "$SP_E" ] || [ "$SP_MX" != - ]; then
    sp_ps; sp_judge
    if ! sp_ahead; then
      sp_wait_off; SP_WHY="E=$SP_E H=$SP_H ahead=- (class at its max)"; return 1
    fi
    sp_wait_on
    if [ "$SP_H" -ge "$SP_E" ] || [ "$SP_AH" != - ]; then SP_WHY="E=$SP_E H=$SP_H ahead=$SP_AH"; return 1; fi
  else SP_DEAD=" "; SP_H="$SP_RAW"; fi
  SP_SEQ=$((SP_SEQ + 1)); t="$SLOT_DIR/slots/.o.$SP_ME.$SP_SEQ"
  sp_put "$t" 2>/dev/null || { SP_WHY="E=$SP_E H=$SP_H ahead=- (cannot write $SLOT_DIR/slots)"; return 1; }
  n=0
  while [ "$n" -lt "$SP_E" ]; do
    n=$((n + 1))
    case "$SP_DEAD" in *" $n "*) sp_take "$n" "$t" && { SP_GOT="$n"; break; }; continue ;; esac
    case " $SP_SL" in *" $n "*) continue ;; esac
    ln "$t" "$SLOT_DIR/slots/$n" 2>/dev/null && { SP_GOT="$n"; break; }
  done
  if [ -z "$SP_GOT" ]; then rm -f "$t"; SP_WHY="E=$SP_E H=$SP_H ahead=- (another run took the slot)"; return 1; fi
  SP_UT[$SP_GOT]="$t"; SP_UU[$SP_GOT]="$SP_UNIT"; SP_UW[$SP_GOT]=""; SP_UX[$SP_GOT]=-; SP_UE[$SP_GOT]=0
  SP_MY="$SP_MY$SP_GOT "; SP_MYN=$((SP_MYN + 1))
  # THE RECOUNT. After E is lowered, live holders can sit above E while a name in 1..E is free.
  sp_scan
  if [ "$SP_RAW" -gt "$SP_E" ]; then
    sp_wscan; sp_ps; sp_judge
    if [ "$SP_H" -gt "$SP_E" ]; then sp_drop "$SP_GOT"; SP_WHY="E=$SP_E H=$((SP_H - 1)) ahead=- (given back)"; return 1; fi
  fi
  return 0
}

# --- the caller's side ----------------------------------------------------------------------------------------------
sp_start() { # what a run needs before its first claim; sweeps the files of runs that are gone
  local f p a b c d e w IFS=$' \t\n'
  SP_MY=""; SP_MYN=0; SP_SEQ=0; SP_WF=""; SP_FP=""; SP_BAD=""; SP_SL=""; SP_WP=""; SP_TL=""; SP_XP=""
  SP_OF=(); SP_OC=(); SP_OU=(); SP_OW=(); SP_OS=(); SP_OX=(); SP_OR=(); SP_TF=(); SP_TC=(); SP_TS=(); SP_TR=(); SP_WC=(); SP_WS=(); SP_PSS=(); SP_PST=()
  SP_UT=(); SP_UU=(); SP_UW=(); SP_UX=(); SP_UE=()
  sp_identity
  for f in "$SLOT_DIR"/slots/.o.* "$SLOT_DIR"/wait/*.*; do
    case "$f" in */.o.*) p="${f##*/.o.}"; p="${p%%.*}" ;; *) p="${f##*.}" ;; esac
    case "$p" in ''|*[!0-9]*) continue ;; esac
    if [ "$p" = "$SP_ME" ]; then # this pid's: an earlier process's when its start time is another one
      case "$f" in */.o.*) sp_owner "$f" ;; *) e=""; { read -r e < "$f"; } 2>/dev/null ;; esac
      [ "$SP_ST" = - ] || [ "$e" = "$SP_ST" ] || rm -f "$f"
    else kill -0 "$p" 2>/dev/null || rm -f "$f"; fi
  done
  sp_refresh
}
slot_init() { # <kind>
  local why="" d
  SLOT_CLASS=""; SLOT_CEILING=""; SP_CLS=""; SP_DEF=""; SP_LAST=1; SP_E=0; SP_CEIL=""
  case "${1:-}" in
    push) d=release; case "${BASH_SOURCE[0]}" in scripts/ai-dlc/slot-pool.sh|*/scripts/ai-dlc/slot-pool.sh) d=consumer ;; esac ;;
    pregate|seed|census|trace) d=session ;;
    detached) d=background ;;
    *) printf 'slot pool: off for this run: slot_init knows no kind "%s"\n' "${1:-}" >&2; return 1 ;;
  esac
  if ! sp_base; then why="no verdict store base"
  elif ! sp_policy_read "$SLOT_DIR/policy"; then why="$SLOT_DIR/policy: $SP_ERR"
  elif ! mkdir -p "$SLOT_DIR/slots" "$SLOT_DIR/wait" 2>/dev/null || [ ! -w "$SLOT_DIR/slots" ] || [ ! -w "$SLOT_DIR/wait" ]; then why="$SLOT_DIR is not writable"
  fi
  if [ -n "$why" ]; then printf 'slot pool: off for this run: %s\n' "$why" >&2; return 1; fi
  SP_REQ="${AI_DLC_SLOT_CLASS:-$d}"
  if ! sp_name "$SP_REQ"; then
    printf 'slot pool: AI_DLC_SLOT_CLASS "%s" is not a class name; this run is %s\n' "$SP_REQ" "$d" >&2; SP_REQ="$d"
  fi
  sp_resolve || printf 'slot pool: the policy lists no class %s; this run is %s\n' "$SP_REQ" "$([ "$SLOT_CLASS" = "$SP_REQ" ] && echo 'served last' || echo "$SLOT_CLASS")" >&2
  SLOT_CEILING="$SP_CEIL"
  [ -n "$SLOT_CEILING" ] || SLOT_CEILING="$(getconf _NPROCESSORS_ONLN 2>/dev/null)" || SLOT_CEILING=""
  sp_num "$SLOT_CEILING" && [ "$SLOT_CEILING" -ge 1 ] || SLOT_CEILING=12
  return 0
}
slot_width() { if [ -n "${1:-}" ]; then printf '%s\n' "$1"; else printf '%s\n' "$SLOT_CEILING"; fi; }
slot_peak() { [ ! -s "$1/.slot-peak" ] || cat "$1/.slot-peak"; }
slot_end_line() { # <kdir>
  local p="" s="" k=""
  { read -r p < "$1/.slot-peak"; read -r s k < "$1/.slot-waited"; } 2>/dev/null
  printf '   slot pool: peak %s, waited %ss in %s waits\n' "${p:-0}" "${s:-0}" "${k:-0}"
}

sp_stats() { { printf '%s\n' "$SP_PEAK" > "$SP_KD/.slot-peak"; printf '%s %s\n' "$SP_WS_S" "$SP_WS_N" > "$SP_KD/.slot-waited"; } 2>/dev/null; }
# sp_units: frees each own slot whose unit's pid was recorded and has ended: `.k` empty, or that pid gone, a zombie (xargs
# does not reap while it waits for input) or another process by its start time. A pid seen for the first time goes into
# the slot with its start time. A slot whose pid was never seen is sp_lost's.
sp_units() {
  local n k p l IFS=$' \t\n'
  l="$SP_MY"
  for n in $l; do
    k="$SP_KD/${SP_UU[$n]}.k"
    if [ -n "${SP_UW[$n]}" ]; then
      [ -s "$k" ] && sp_alive "${SP_UW[$n]}" "${SP_UX[$n]}" || sp_drop "$n"
    elif [ -s "$k" ]; then
      p=""; { read -r p < "$k"; } 2>/dev/null
      case "$p" in ''|*[!0-9]*) continue ;; esac
      SP_UW[$n]="$p"; SP_UNIT="${SP_UU[$n]}"
      # shellcheck disable=SC2046
      set -- $(TZ=UTC0 LC_ALL=C ps -o lstart= -p "$p" 2>/dev/null)
      [ $# -ne 5 ] || SP_UX[$n]="$*"
      sp_mine "$n" && sp_put "${SP_UT[$n]}.p" "$p" "${SP_UX[$n]}" 2>/dev/null && mv -f "${SP_UT[$n]}.p" "$SLOT_DIR/slots/$n"
    fi
  done
}
# sp_kids: what xargs is doing, SP_KS. `idle`: it sleeps with no live child that no own slot accounts for, so it has read
# every record it was given and each unit it started is known or over (a sleeping xargs is in read on an empty pipe, or
# waits for a child). `busy`: it runs, or has such a child, which may be the unit of a slot with no pid yet. `-`: no .xp,
# or ps does not show an xargs that leads its own process group.
sp_kids() {
  local n known=" $SP_ME " st="" live=0 IFS=$' \t\n'
  SP_KS=-
  [ -n "$SP_XP" ] || return 0
  for n in $SP_MY; do known="$known${SP_UW[$n]} "; done
  # shellcheck disable=SC2046
  set -- $(ps -g "$SP_XP" -o pid= -o ppid= -o stat= 2>/dev/null)
  while [ $# -ge 3 ]; do
    if [ "$1" = "$SP_XP" ]; then st="$3"
    elif [ "$2" = "$SP_XP" ]; then case "$known" in *" $1 "*) ;; *) case "$3" in Z*) ;; *) live=1 ;; esac ;; esac; fi
    shift 3
  done
  case "$live$st" in 0S*|0I*) SP_KS=idle ;; ?) ;; *) SP_KS=busy ;; esac
}
# sp_lost: once per poll, right after its sleep. Frees an own slot whose unit ended with no pid ever seen: it was killed
# before it wrote `.k`, or it ran between two polls. An empty `.k` alone does not say so (a writer truncates before it
# writes), so it takes an idle xargs on two polls in a row. With no .xp to ask, an empty `.k` on two polls in a row counts
# and a missing one holds its slot.
sp_lost() {
  local n IFS=$' \t\n'
  SP_KS=""
  for n in $SP_MY; do
    [ -z "${SP_UW[$n]}" ] || continue
    [ -n "$SP_KS" ] || sp_kids
    case "$SP_KS" in
      idle) SP_UE[$n]=$((SP_UE[$n] + 1)) ;;
      busy) SP_UE[$n]=0 ;;
      *) if [ -f "$SP_KD/${SP_UU[$n]}.k" ] && [ ! -s "$SP_KD/${SP_UU[$n]}.k" ]; then SP_UE[$n]=$((SP_UE[$n] + 1)); else SP_UE[$n]=0; fi ;;
    esac
    [ "${SP_UE[$n]}" -lt 2 ] || sp_drop "$n"
  done
}
sp_refused() { # prints the refusal once per reading and starts the wait clock
  [ -n "$SP_W0" ] || { SP_W0="$SECONDS"; SP_WS_N=$((SP_WS_N + 1)); [ -z "$SP_KD" ] || sp_stats; }
  [ "$SP_WHY" != "$SP_SAID" ] || return 0
  SP_SAID="$SP_WHY"; sp_event "waiting, class $SLOT_CLASS: $SP_WHY"
}
sp_claimed() {
  [ -z "$SP_W0" ] || SP_WS_S=$((SP_WS_S + SECONDS - SP_W0))
  SP_W0=""; SP_SAID=""
  [ "$SP_MYN" -le "$SP_PEAK" ] || SP_PEAK="$SP_MYN"
}

# slot_feed runs in a process of its own (a process substitution or a pipeline stage). It leaves on the stop file, when
# <kdir> or the xargs in <kdir>/.xp is gone, or when every unit it released has ended. Its output is closed right after
# the last record, so xargs never waits on a feeder that waits on a dead worker.
slot_feed() { # <kdir> <stop file> [--width <n>] [--nul | --word1]
  local stop="$2" mode=line width="" rec="" key="" have=0 eof=0 i=0 slept=0 cap IFS=$' \t\n'
  SP_KD="$1"; shift 2
  while [ $# -gt 0 ]; do
    case "$1" in
      --width) width="${2:-}"; shift; [ $# -eq 0 ] || shift ;;
      --nul) mode=nul; shift ;;
      --word1) mode=word1; shift ;;
      *) printf 'slot pool: slot_feed: unknown argument %s\n' "$1" >&2; return 2 ;;
    esac
  done
  sp_num "$width" && [ "$((10#$width))" -ge 1 ] || width="$SLOT_CEILING"
  width=$((10#$width))
  trap '' PIPE
  exec 7<&0 0</dev/null
  SP_PEAK=0; SP_WS_S=0; SP_WS_N=0; SP_W0=""; SP_SAID=""
  sp_start; sp_look; sp_stats
  printf '   slot pool: class %s, %s slots (%s held)\n' "$SLOT_CLASS" "$SP_E" "$SP_H" >&2
  { printf '%s %s %s start: %s slots, %s held, width %s\n' "$(sp_utc)" "$SP_ME" "$SLOT_CLASS" "$SP_E" "$SP_H" "$width" >> "$SLOT_DIR/log"; } 2>/dev/null
  while :; do
    [ ! -e "$stop" ] && [ -d "$SP_KD" ] || break
    [ -n "$SP_XP" ] || { { read -r SP_XP < "$SP_KD/.xp"; } 2>/dev/null; case "$SP_XP" in *[!0-9]*) SP_XP="" ;; esac; }
    [ -z "$SP_XP" ] || kill -0 "$SP_XP" 2>/dev/null || break
    if [ "$have" = 0 ] && [ "$eof" = 0 ]; then
      if [ "$mode" = nul ]; then IFS= read -r -d '' -u 7 rec || eof=1; else IFS= read -r -u 7 rec || eof=1; fi
      if [ "$eof" = 1 ] && [ -z "$rec" ]; then exec 1>/dev/null
      elif [ -n "$rec" ]; then
        have=1
        case "$mode" in
          line) key="${rec%/}"; key="${key##*/}" ;;
          word1) key="${rec#"${rec%%[![:blank:]]*}"}"; key="${key%%[[:blank:]]*}" ;;
          nul) key="$rec" ;;
        esac
      else continue; fi
    fi
    SP_PSS=(); SP_PST=()
    sp_units
    [ "$slept" = 0 ] || { sp_lost; slept=0; }
    if [ "$have" = 0 ]; then
      [ -n "$SP_MY" ] || break
      sp_wait_off; SP_SL=""; SP_WP=""; SP_TL=""; sp_ps; sp_units
      [ -n "$SP_MY" ] || break
      sleep 1; slept=1; continue
    fi
    sp_refresh
    cap="$width"; [ -z "$SP_CEIL" ] || [ "$SP_CEIL" -ge "$cap" ] || cap="$SP_CEIL"
    if [ "$SP_MYN" -ge "$cap" ]; then
      sp_wait_off; i=$((i + 1))
      [ $((i % 4)) -ne 0 ] || { SP_SL=""; SP_WP=""; SP_TL=""; sp_ps; sp_units; }
      sleep 0.25; slept=1; continue
    fi
    SP_UNIT="$key"
    if sp_claim; then
      SP_UU[$SP_GOT]="$key"; sp_claimed; sp_stats
      if [ "$mode" = nul ]; then { printf '%s\0' "$rec"; } 2>/dev/null || break
      else { printf '%s\n' "$rec"; } 2>/dev/null || break; fi
      have=0; rec=""
      [ "$eof" = 0 ] || exec 1>/dev/null
      continue
    fi
    sp_refused
    # The refusal's own `ps` also covered this run's workers: a killed one is a zombie until xargs reads again.
    i="$SP_MYN"; sp_units
    [ "$SP_MYN" -ge "$i" ] || continue
    sleep 0.25; slept=1
  done
  sp_wait_off
  sp_units
  # A unit still running keeps its slot by its recorded pid; one never started gives it back.
  for i in $SP_MY; do if [ -n "${SP_UW[$i]}" ]; then rm -f "${SP_UT[$i]}"; else sp_drop "$i"; fi; done
  [ -z "$SP_W0" ] || { SP_WS_S=$((SP_WS_S + SECONDS - SP_W0)); sp_stats; }
  { printf '%s %s %s end: peak %s, waited %ss in %s waits\n' "$(sp_utc)" "$SP_ME" "$SLOT_CLASS" "$SP_PEAK" "$SP_WS_S" "$SP_WS_N" >> "$SLOT_DIR/log"; } 2>/dev/null
  return 0
}

slot_take_one() { # <unit>
  local n IFS=$' \t\n'
  SP_ONE=""; SP_KD=""; SP_PEAK=0; SP_WS_S=0; SP_WS_N=0; SP_W0=""; SP_SAID=""
  sp_start; sp_look
  for n in $SP_SL; do
    if [ "${SP_OF[$n]}" = "$PPID" ] && sp_alive "$PPID" "${SP_OS[$n]}"; then return 0; fi
  done
  SP_UNIT="${1:-}"
  until sp_claim; do sp_refused; sleep 0.25; sp_refresh; done
  sp_claimed; sp_wait_off; SP_ONE="$SP_GOT"
  return 0
}
slot_free_one() { [ -z "${SP_ONE:-}" ] || sp_drop "$SP_ONE"; SP_ONE=""; return 0; }

# --- the command -----------------------------------------------------------------------------------------------------
sp_err() { printf 'slot-pool: %s\n' "$*" >&2; }
sp_status() {
  local n p st IFS=$' \t\n'
  if [ ! -f "$SLOT_DIR/policy" ]; then echo "slot pool: off, no policy file at $SLOT_DIR/policy"; return 0; fi
  echo "policy $SLOT_DIR/policy"
  sed 's/^/  /' "$SLOT_DIR/policy"
  if ! sp_policy_read "$SLOT_DIR/policy"; then echo "NOT VALID: $SP_ERR"; return 1; fi
  SLOT_CLASS=-; SP_REQ=-; SP_ME=$$; SP_ST=-; SP_MY=""
  SP_OF=(); SP_OC=(); SP_OU=(); SP_OW=(); SP_OS=(); SP_OX=(); SP_OR=(); SP_TF=(); SP_TC=(); SP_TS=(); SP_TR=(); SP_WC=(); SP_WS=(); SP_PSS=(); SP_PST=()
  sp_look
  echo "slots $SP_E (total $SP_TOTAL, on hold $SP_HOLDS), held $SP_H"
  for n in $SP_SL; do
    st=live; case "$SP_DEAD" in *" $n "*) st=dead ;; esac
    echo "  slot $n $st class ${SP_OC[$n]} run ${SP_OF[$n]:-?} unit ${SP_OU[$n]} worker ${SP_OW[$n]}"
  done
  for n in $SP_TL; do
    st=live; [ -z "${SP_TF[$n]}" ] || sp_alive "${SP_TF[$n]}" "${SP_TS[$n]}" || st=dead
    echo "  take-over of slot $n $st class ${SP_TC[$n]} run ${SP_TF[$n]:-?}"
  done
  for p in $SP_WP; do
    if ! sp_alive "$p" "${SP_WS[$p]}"; then st=dead
    else case "${SP_PSS[$p]:-}" in T*) st=stopped ;; *) st=waiting ;; esac; fi
    echo "  waiter $st class ${SP_WC[$p]} run $p"
  done
}
# sp_same <key words> -- <line words>: 0 when the policy line is the one the key names.
sp_same() {
  local k="" d
  while [ "$1" != -- ]; do k="$k $1"; shift; done
  shift; [ $# -gt 0 ] || return 1
  d="$1"
  case "$d" in
    hold) [ $# -ge 2 ] || return 1; shift 2; [ "$k" = " hold $*" ] || [ "$k" = " hold" ] ;;
    class) [ "$k" = " class ${2:-}" ] ;;
    *) [ "$k" = " $d" ] ;;
  esac
}
sp_edit() { # <new line or empty> <key words...>: replaces the first line the key names, drops the rest, or appends
  local new="$1" line cut done_=0 hit=0 t="$SLOT_DIR/policy.tmp.$$" IFS=$' \t\n'
  shift
  [ "$1" != hold ] || [ -n "$new" ] || [ $# -gt 1 ] || [ "$(grep -c '^[[:blank:]]*hold[[:blank:]]' "$SLOT_DIR/policy")" -le 1 ] \
    || { sp_err "more than one hold; name its reason"; return 1; }
  while IFS= read -r line || [ -n "$line" ]; do
    cut="${line%%[[:blank:]]#*}"
    # shellcheck disable=SC2086
    case "$line" in '#'*) false ;; *) sp_same "$@" -- $cut ;; esac || { printf '%s\n' "$line"; continue; }
    hit=1
    [ -z "$new" ] || [ "$done_" = 1 ] || { printf '%s\n' "$new"; done_=1; }
  done < "$SLOT_DIR/policy" > "$t" || return 1
  if [ -n "$new" ]; then [ "$done_" = 1 ] || printf '%s\n' "$new" >> "$t"
  elif [ "$hit" = 0 ]; then rm -f "$t"; sp_err "the policy has no line for: $*"; return 1; fi
  sp_install "$t"
}
sp_install() { # <temp file>: validate, then rename over the policy
  if ! sp_policy_read "$1"; then rm -f "$1"; sp_err "refused, the policy is unchanged: $SP_ERR"; return 1; fi
  mv -f "$1" "$SLOT_DIR/policy" || return 1
  echo "policy $SLOT_DIR/policy"; sed 's/^/  /' "$SLOT_DIR/policy"
}
slot_main() {
  local v="${1:-}" t
  [ $# -eq 0 ] || shift
  sp_base || { sp_err "no verdict store base (AI_DLC_VERDICT_STORE and HOME are both unset)"; return 2; }
  case "$v" in
    status) sp_status ;;
    check) if sp_policy_read "$SLOT_DIR/policy"; then echo "ok: $SP_E slots (total $SP_TOTAL, on hold $SP_HOLDS)"; else sp_err "$SLOT_DIR/policy: $SP_ERR"; return 1; fi ;;
    set)
      [ $# -ge 2 ] || { sp_err "set wants a directive: total | ceiling | hold | class | default"; return 2; }
      if [ ! -f "$SLOT_DIR/policy" ]; then
        [ "$1" = total ] || { sp_err "no policy file yet: start with 'set total <n>'"; return 1; }
        mkdir -p "$SLOT_DIR" || return 1
        t="$SLOT_DIR/policy.tmp.$$"
        printf '%s\n' "$*" 'class release 1' 'class expedite 2 min 1' 'class consumer 3 min 1' 'class session 4 min 1' \
          'class background 5' 'default session' > "$t" || return 1
        sp_install "$t"; return
      fi
      case "$1" in
        class) sp_edit "$*" class "$2" ;;
        hold) [ $# -ge 3 ] || { sp_err "set hold wants <n> <reason>"; return 2; }; t="$*"; shift 2; sp_edit "$t" hold "$@" ;;
        *) sp_edit "$*" "$1" ;;
      esac ;;
    unset)
      [ -f "$SLOT_DIR/policy" ] || { sp_err "no policy file at $SLOT_DIR/policy"; return 1; }
      case "${1:-}:$#" in ceiling:1|class:2|hold:*) sp_edit "" "$@" ;; *) sp_err "unset wants: ceiling | class <name> | hold [<reason>]"; return 2 ;; esac ;;
    *) echo "usage: slot-pool.sh status | check | set <directive ...> | unset <ceiling | class <name> | hold [<reason>]>" >&2; return 2 ;;
  esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
slot_main "$@"
