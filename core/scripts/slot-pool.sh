#!/usr/bin/env bash
# slot-pool.sh -- one worker-slot pool per user on a box, shared by every fixture runner (BL-1373).
#
#   bash slot-pool.sh status                      the policy, the slots, who holds them, who waits, what is dead
#   bash slot-pool.sh check                       validate the policy file; exit 0 valid, 1 not
#   bash slot-pool.sh set <directive ...>         add or replace one policy line; `set total <n>` and `set off` create the policy
#   bash slot-pool.sh set tune off                stop tuning the total: the policy's own total applies at once, until `unset tune`
#   bash slot-pool.sh unset ceiling | class <name> | hold [<reason>] | off | tune
#
# WHERE. `<base>/slot-pool/`, <base> being AI_DLC_VERDICT_STORE with a trailing counted-<vk> removed, default
# ~/.cache/ai-dlc/verdicts. The pool is ON for a run that is not inside another pool (PREPUSH_POOL_DEPTH 0) when a policy is
# readable there, or when AI_DLC_VERDICT_STORE is unset: then slot_init writes the first policy, its total the processor
# count. Under a store that was named nothing is ever created. Every caller tests that much with builtins BEFORE it sources this
# file. AI_DLC_SLOT_POOL=off turns the pool off for one run, the policy line `off` for every run that starts while it is there.
# A home shared by several machines: `machine` names the one the directory belongs to, and any other uses `m.<its id>/`
# inside it, with a policy, slots and records of its own (a process id means nothing on another machine).
#
# THE POLICY, one directive a line; a `#` at the start of a line or after a blank opens a comment:
#   total <n>                                   required; the total while tuning is off, and nothing else reads it but its 0:
#                                               0 starts nothing new, tuning or not
#   ceiling <n>                                 the most the runs of one group may hold together
#   hold <n> <reason ...>                       subtracted from the total in force; zero or more
#   class <name> <rank> [min <n>] [max <n>]     rank 1 is served first
#   default <name>                              the class of a run that names none the policy lists
#   off                                         no run that starts now uses the pool; one already going keeps its last total
# It is re-read before every claim, so an edit applies to the next unit started: a raise at once, a lower as running
# units end. An edit that does not parse leaves the last valid reading in force. The pool signals nothing.
#
# THE TUNER. `auto` is its record and nothing else writes it, one line:
#   total <n> <number of the last interval read>
# That total is the one in force for as long as tuning is on: a run that starts takes it as it finds it. With no `auto`, the first start
# on a box, it is the processor count (sp_cpus). A total typed into the policy is never the tuner's, and no command sets that.
# Once in 30 seconds while a run is live, however many slots are held, one run (the one that links `tick.<interval>`) times a
# fixed loop. Elapsed time more than 3 ms above the loop's own processor time says it had to queue for a processor: `waited`,
# otherwise `clear`; 3 ms is what three values printed to 1 ms can be out by, on any box. The loop sees one instant, so the run also
# reads how much processor time the box left unused since the reading of the interval before (sp_free). With one whole processor or
# more unused on average a `waited` reads `free`. ONE reading moves the total by one step, an eighth of it and at least 1: `waited`
# lowers it, whatever is held; `clear` and `free` raise it when every slot in force is held, and leave it where it is otherwise.
# There is no upper limit; the lower one is 1. Unused time never lowers the total. A `waited` with no count from the interval before
# to compare with leaves the total where it is. The loop decides alone where that time cannot be read (no python3 on macOS) and where
# it would be another box's: under a control group's quota, or on part of the processors (SP_LIM).
# WHAT FOLLOWS. A box that stays saturated loses a step every 30 seconds, down to 1, the slots of long units that are still
# running included. The total climbs only while there are units to fill it. Slots under a hold count as in use; slots that a
# ceiling or a class `max` keeps a run from taking count as free. Under a hold as large as the total one slot is left.
# It sees processors and nothing else: not disk or memory, and time spent inside the kernel is a busy processor like any other.
# It does not tune (sp_total gives the reason, `status` shows it), and the policy's total applies: with the file `tune-off` there, at
# total 0, with no `auto` and a processor count that cannot be read, or while a live holder or waiter was written by a library
# that does not tune: that one cannot see `auto`, and two totals would be in force. `auto` stays as it is meanwhile and is in
# force again afterwards. One that does not parse is removed, and the processor count is the start again.
#
# FILES. `slots/<n>` is one held slot: `<feeder pid> <class> <unit> <worker pid or -> <feeder start time>`, and once the
# worker is known ` | <worker start time>`; its second line is the run's group, its third the word `tune`. It is made by `ln` of the claimer's OWN owner file, which succeeds for one
# caller and carries its owner from its first instant. `slots/<n>.take` marks a take-over in progress and is a link to the
# taker's owner line, `slots/.o.*` are owner files not yet linked or already replaced, `wait/<class>.<pid>` is a waiter
# (its start time, its group and the word `tune`, a line each), `log` holds `<epoch s> <pid> <class> <event>` lines and, for each
# reading of the tuner, `<epoch s> UP|DOWN|STAY <old total> <new total> <clear|waited|free> <live slots> <slots in force> <processors
# unused on average, to a tenth, or - when that is not known>`, and for an `auto`
# that was removed `<epoch s> RESET <old total or -> <new total> it does not parse`, `idle` is
# `<number of the last interval read> <unused> <all>`, the box's processor time since it started in clock ticks, `done` the release
# record: one line for each slot freed because the unit it was held for is over,
#   <epoch s> <group> <class> <unit> <seconds held> <slots in force> <live at the last scan> <path>
# <path> being `unit` (sp_units saw the unit's pid end), `lost` (sp_lost: no pid was ever seen, so the seconds are an upper
# bound) or `one` (slot_free_one). A slot given back after a claim, or dropped because the run stops, leaves no line. A later
# library may append fields; a reader ignores those it does not know. Nothing here reads it but its first line.
# THE TRIM. A starting run moves `log`, and `done`, to `<file>.1`, over the one before it, when the first line is more than 7 days old
# or carries no time (sp_trim). A `log` line of an older library begins with `YYYY-MM-DDTHH:MM:SSZ`, which is read too. With no usable clock
# nothing is moved, nor for a line stamped by a run that had none. `<file>.mv.<pid>` is a move in
# progress; one left by a run that was killed in it is deleted, lines and all, by the next run that moves the file.
# LEFTOVERS. A starting run (sp_start) deletes the `wait/*` and `slots/.o.*` files whose pid no longer answers, and those
# under its own pid that carry another start time (an earlier process had the pid). It leaves
# `slots/<n>` and `slots/<n>.take`: a dead slot is taken over in place by the next claim that needs it, and a dead run's
# .take is removed by that same claim. Right after its first look the run removes each row it read as dead, whatever its number
# (sp_sweep). It takes the row's `.take` for that, so a claimer that meets it may be refused once and looks again after its usual
# pause. A dead row behind a dead `.take` stays until a claim reaches it.
# A SLOT IS LIVE while its feeder or its recorded worker is: alive, not a zombie, and with the start time recorded for it.
# A pid that answers `kill -0` and has no `ps` row is live (a sandbox denies ps), and so is an owner that does not parse.
# Start times are always read under TZ=UTC0 LC_ALL=C: `ps` renders them in the reader's zone and locale otherwise.
#
# A GROUP is a launcher and the runs it starts. The first slot_init of a process tree names it, `<pid>.<start time>` with no
# blank, and exports AI_DLC_SLOT_GROUP; a slot_init that finds one keeps it. `detached` always names its own: that trace
# outlives the push that started it. A slot or waiter whose file has no second line (a library older than groups wrote it)
# is a group of its own, named from its pid and start time. The second line is invisible to such a library, which reads
# the first line only and takes everything after its fourth field for the start time.
#
# THE ORDER. A waiting feeder claims when fewer than E slots (total minus the holds) are live and no waiter comes before it.
# Between classes: those under their `min` first, then better rank; with no more slots than the policy's minimums add up to,
# rank alone, or the minimums would keep a better class out for as long as they have work. A class at its `max` is passed
# over by the others. Inside a class: the group with the fewest live slots, then the waiter with the earlier start time,
# then the lower pid. Runs of one group never wait for each other, and a waiter whose group is at the ceiling is passed over;
# such a run, like one at its own width, leaves no waiter file. Order is read with no lock, so two feeders in one instant
# can swap a unit; the bound is the slot name and the recount (total, ceiling and class max), not the order.
#
# THE POLL. A refused feeder looks again after 0.25 s four times, then once a second while the refusal reads the same. A new
# reading, a policy change, or a slot of its own that ends or looks lost puts it back to 0.25 s. It runs `ps` again only when
# a file it read has changed, the policy has, 4 seconds have passed, or it is about to take a slot (sp_reuse), so a zombie
# holder or a reused pid can go unseen for those seconds and one more look.
#
# FUNCTIONS (all others are internal, `sp_`):
#   slot_init <push|pregate|seed|census|trace|detached>   sets SLOT_DIR SLOT_CLASS SLOT_CEILING and exports
#                                                         AI_DLC_SLOT_GROUP; 1 = off, with one stderr line unless
#                                                         it was switched off or the first policy cannot be written
#   slot_width <named width or empty> [<units>]           the -P to use with the pool on
#   slot_feed <kdir> <stop file> [--width <n>] [--nul | --word1]
#                                                         stdin records out one by one, each once a slot is held for it.
#                                                         --width is the -P the caller gave xargs; without it, SLOT_CEILING
#   slot_peak <kdir>, slot_end_line <kdir>                the peak; the run's closing line. The feeder can outlive xargs
#                                                         by one poll, so the caller prints the closing line itself
#   slot_take_one <unit>, slot_free_one                   one slot for the calling shell, with a background shell that takes
#                                                         the tuner's readings while it is held (sp_ticker). Nothing is
#                                                         taken when the process that started this one holds a live slot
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
    off) [ $# -eq 0 ] || return 1; off=1 ;;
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
      cls="$cls$nm:$rk:$mn:$mx "; mins=$((mins + mn)) ;;
    *) return 1 ;;
  esac
}
# sp_policy_read <file> [live]: 0 and the SP_* reading replaced, or 1 with SP_ERR and the previous reading untouched. With `live`,
# what a run already going passes, an `off` line is a 1: that run keeps the reading it has.
sp_policy_read() {
  local line n=0 tot="" ceil="" holds=0 mins=0 cls="" def="" last=1 off=0 IFS=$' \t'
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
  SP_OFF="$off"
  if [ "$off" = 1 ] && [ "${2:-}" = live ]; then SP_ERR="it says off"; return 1; fi
  SP_TOTAL="$tot"; SP_HOLDS="$holds"; SP_CEIL="$ceil"; SP_CLS="$cls"; SP_DEF="$def"; SP_LAST="$last"; SP_MSUM="$mins"
  sp_total
}
# sp_total: SP_TT the total in force, SP_E the slots it leaves after the holds, SP_TUNE why it is or is not tuned, SP_AB the interval in
# `auto`, SP_RS the old number of an `auto` that does not parse (- when it has none). Run after every policy reading and whenever
# SP_OLD changes. Under an `off` line a run keeps the SP_E it has.
sp_total() {
  local k="" n="" b="" x="" IFS=$' \t\n'
  SP_RS=""
  if [ "$SP_OFF" = 1 ] && [ -n "$SP_E" ]; then SP_TUNE="off: the policy says off"; return 0; fi
  SP_TT="$SP_TOTAL"; SP_AB=""
  if [ "$SP_OFF" = 1 ]; then SP_TUNE="off: the policy says off"
  elif [ -e "$SLOT_DIR/tune-off" ]; then SP_TUNE="off: set tune off"
  elif [ "$SP_TOTAL" -eq 0 ]; then SP_TUNE="off: the policy's total is 0"
  elif [ "$SP_OLD" = 1 ]; then SP_TUNE="held: a run of an older version is live"
  else
    SP_TUNE=on
    { read -r k n b x < "$SLOT_DIR/auto"; } 2>/dev/null
    case "$b" in ''|*[!0-9]*) x=bad ;; esac # it has more digits than sp_num takes
    if [ "$k" = total ] && sp_num "$n" && [ "$((10#$n))" -ge 1 ] && [ -z "$x" ]; then SP_TT=$((10#$n)); SP_AB="$b"
    else
      if [ "$SP_NCPU" -ge 1 ]; then SP_TT="$SP_NCPU"; else SP_TUNE="off: the number of processors cannot be read"; fi
      [ -z "$k" ] || { SP_RS=-; ! sp_num "$n" || SP_RS="$n"; }
    fi
  fi
  SP_E=$((SP_TT - SP_HOLDS)); [ "$SP_E" -ge 0 ] || SP_E=0
  [ "$SP_TUNE" != on ] || [ "$SP_E" -ge 1 ] || SP_E=1
  SP_MINS=0; [ "$SP_E" -le "$SP_MSUM" ] || SP_MINS=1 # 1 while there are more slots than minimums; otherwise no minimum applies
  return 0
}
sp_reset() { # removes an `auto` that does not parse. Of several runs that see it the one whose rename succeeds logs it
  local f="$SLOT_DIR/auto.gone.$$.$RANDOM"
  mv "$SLOT_DIR/auto" "$f" 2>/dev/null || return 0
  rm -f "$f"
  sp_log "RESET $SP_RS $SP_TT it does not parse"
  return 0
}
sp_log() { { printf '%s %s\n' "$((SP_T0 + SECONDS))" "$1" >> "$SLOT_DIR/log"; } 2>/dev/null; } # <text>: one line in the pool's log, builtins only
sp_clock() { SP_T0="$(date +%s)"; case "$SP_T0" in ''|*[!0-9]*) SP_T0="$SECONDS" ;; esac; SP_T0=$((SP_T0 - SECONDS)); }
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
  # A run at its own width claims nothing, so it would not see that the older run it saw has gone.
  [ "$SP_OLD" = 0 ] || { sp_scan; sp_wscan; sp_old; }
  if sp_policy_read "$SLOT_DIR/policy" live; then
    SP_BAD=""
    [ -z "$SP_RS" ] || sp_reset
    sp_resolve || :
    sp_class "$SLOT_CLASS" || :
    fp="$SP_E slots, ceiling ${SP_CEIL:--}, class $SLOT_CLASS rank $SP_RK min $SP_MN max $SP_MX"
    if [ "$fp" != "$SP_FP" ]; then
      [ -z "$SP_FP" ] || sp_event "policy changed: $fp"
      SP_FP="$fp"; SP_NP=0; SP_PG=""
    fi
  elif [ "$SP_BAD" != "$SP_ERR" ]; then
    SP_BAD="$SP_ERR"; sp_event "policy not usable ($SP_ERR); the last valid reading stays: $SP_E slots"
  fi
}
sp_event() { # <text>: one timed line on stderr and in the pool's log
  local t
  t="$(sp_utc)"
  printf 'slot pool: %s %s\n' "$t" "$1" >&2
  sp_log "$SP_ME $SLOT_CLASS $1"
}

# --- the box ----------------------------------------------------------------------------------------------------------
# sp_cpus: SP_NCPU, the processor count: the processors that are on, or a control group's quota rounded up when that is less; 0
# when it cannot be read. SP_LIM is 1 when this run may not use all of the box: a quota below the processors that are on, or, on Linux,
# a list of allowed processors that leaves one of those out or cannot be read. SP_CG, SP_PROC and SP_ONLINE are the cells' way to files of their own.
sp_cpus() {
  local q="" p="" l="" d="${SP_CG:-/sys/fs/cgroup}" IFS=$' \t\n'
  SP_LIM=0
  SP_NCPU="$(getconf _NPROCESSORS_ONLN 2>/dev/null)" || SP_NCPU=""
  sp_num "$SP_NCPU" || { SP_NCPU=0; return 0; }
  SP_NCPU=$((10#$SP_NCPU))
  if [ -r "${SP_PROC:-/proc}/self/status" ]; then
    while read -r p l; do [ "$p" != Cpus_allowed_list: ] || q="$l"; done < "${SP_PROC:-/proc}/self/status"
    l=""; { read -r l < "${SP_ONLINE:-/sys/devices/system/cpu/online}"; } 2>/dev/null
    sp_within "$l" "$q" || SP_LIM=1
    q=""; p=""
  fi
  if [ -r "$d/cpu.max" ]; then { read -r q p < "$d/cpu.max"; } 2>/dev/null
  else { read -r q < "$d/cpu/cpu.cfs_quota_us"; read -r p < "$d/cpu/cpu.cfs_period_us"; } 2>/dev/null; fi
  case "$q" in ''|*[!0-9]*) return 0 ;; esac # `max` and -1 are no quota
  case "$p" in ''|*[!0-9]*|0) return 0 ;; esac
  [ "$q" -ge $((SP_NCPU * p)) ] || SP_LIM=1
  q=$(((q + p - 1) / p)); [ "$q" -ge 1 ] || q=1
  [ "$q" -ge "$SP_NCPU" ] || SP_NCPU="$q"
  return 0
}
# sp_within <list> <list>: 0 when every range of the first, as in 0-3,8, lies in one of the second; not when either is empty. Linux
# allows an unrestricted process every processor the box could have, so its list can be longer than that of the ones that are on.
sp_within() {
  local r s f IFS=,
  [ -n "$1" ] && [ -n "$2" ] || return 1
  for r in $1; do
    f=1
    for s in $2; do { [ "${r%-*}" -ge "${s%-*}" ] && [ "${r#*-}" -le "${s#*-}" ]; } 2>/dev/null && { f=0; break; }; done
    [ "$f" = 0 ] || return 1
  done
  return 0
}
sp_mid() { # SP_MID: the machine whose process ids these are, empty when it cannot be read
  local l="" IFS=$' \t\n'
  SP_MID=""
  if [ -r /etc/machine-id ]; then
    { read -r SP_MID < /etc/machine-id; } 2>/dev/null
    l="$(readlink /proc/self/ns/pid 2>/dev/null)" || l=""
    l="${l##*[}"; SP_MID="$SP_MID-${l%]}"
  else
    while read -r l; do case "$l" in *IOPlatformUUID*) l="${l%\"*}"; SP_MID="${l##*\"}" ;; esac; done < <(ioreg -rd1 -c IOPlatformExpertDevice 2>/dev/null)
  fi
  case "$SP_MID" in *[!A-Za-z0-9-]*) SP_MID="" ;; esac
  return 0
}
sp_where() { # SLOT_DIR becomes this machine's own directory when the pool's belongs to another one
  local m="" IFS=$' \t\n'
  SP_MID=""
  [ -e "$SLOT_DIR/machine" ] || return 0
  sp_mid
  { read -r m < "$SLOT_DIR/machine"; } 2>/dev/null
  [ -z "$SP_MID" ] || [ -z "$m" ] || [ "$m" = "$SP_MID" ] || SLOT_DIR="$SLOT_DIR/m.$SP_MID"
  return 0
}
sp_settle() { # the first run that tunes in a pool directory with no `machine` file makes it this machine's
  local t="$SLOT_DIR/machine.tmp.$$"
  [ "$SP_TUNE" = on ] && [ -z "$SP_MID" ] && [ ! -e "$SLOT_DIR/machine" ] || return 0
  sp_mid
  [ -n "$SP_MID" ] || return 0
  { printf '%s\n' "$SP_MID" > "$t" && ln "$t" "$SLOT_DIR/machine"; } 2>/dev/null
  rm -f "$t"
}
sp_default() { # <total line>: the policy a first run or `set` writes
  printf '%s\n' "$1" 'class release 1' 'class expedite 2 min 1' 'class consumer 3 min 1' 'class session 4 min 1' 'class background 5' 'default session'
}
sp_first() { # with no store named and no policy: writes one, by a link, so of two first runs one wins and both read it. 1 = none
  local t="$SLOT_DIR/policy.tmp.$$" n="$SP_NCPU"
  [ -z "${AI_DLC_VERDICT_STORE:-}" ] && [ ! -e "$SLOT_DIR/policy" ] || return 0
  [ "$n" -ge 1 ] || n=12
  { mkdir -p "$SLOT_DIR" && sp_default "total $n" > "$t" && ln "$t" "$SLOT_DIR/policy"; rm -f "$t"; } 2>/dev/null
  [ -e "$SLOT_DIR/policy" ]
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
sp_token() { SP_TK="$1.${2//[[:space:]]/_}"; } # <pid> <start time or ->: SP_TK, the name of the group that process heads
sp_group_ok() { # <text>: 0 when it is a group's name
  local LC_ALL=C
  case "${1:-}" in *[!A-Za-z0-9:._-]*|[!0-9]*) return 1 ;; [0-9]*.?*) ;; *) return 1 ;; esac
  case "${1%%.*}" in *[!0-9]*) return 1 ;; esac
  return 0
}
sp_when() { # <start time>: SP_T, a number that grows with it; 0 when there is none
  local m=JanFebMarAprMayJunJulAugSepOctNovDec IFS=$' \t\n'
  SP_T=0
  # shellcheck disable=SC2086
  set -- $1
  [ $# -eq 5 ] || return 0
  case "$3$5${4//:/}" in *[!0-9]*) return 0 ;; esac
  m="${m%%$2*}"
  SP_T=$(((10#$5 * 10000 + (${#m} / 3 + 1) * 100 + 10#$3) * 1000000 + 10#${4//:/}))
}
# sp_ps: the rows of every pid the last scans saw and of this run's own workers, picked out of the whole table: on macOS `ps -p`
# with a list of pids costs several times as much as `ps -ax`, nearly all of it in the kernel.
sp_ps() {
  local n p l="$SP_ME" s t u v w x IFS=$' \t\n'
  for n in $SP_TL; do [ -z "${SP_TF[$n]}" ] || l="$l,${SP_TF[$n]}"; done
  for n in $SP_SL; do
    [ -z "${SP_OF[$n]}" ] || l="$l,${SP_OF[$n]}"
    [ "${SP_OW[$n]}" = - ] || l="$l,${SP_OW[$n]}"
  done
  for p in $SP_WP; do l="$l,$p"; done
  for n in $SP_MY; do [ -z "${SP_UW[$n]:-}" ] || l="$l,${SP_UW[$n]}"; done
  SP_PSS=(); SP_PST=(); SP_PV=1; SP_PG="$SP_SG"; SP_PT="$SECONDS"
  while read -r p s t u v w x; do
    case ",$l," in *",$p,"*) SP_PSS[$p]="$s"; SP_PST[$p]="$t $u $v $w $x" ;; esac
  done < <(TZ=UTC0 LC_ALL=C ps -ax -o pid= -o stat= -o lstart= 2>/dev/null)
}
sp_ps_own() { SP_SL=""; SP_WP=""; SP_TL=""; SP_SG=""; sp_ps; } # this run's own workers only
# sp_reuse: 0 when the rows of the last sp_ps may stand for the scans just taken: every slot, take-over and waiter file reads
# as it did then, and fewer than 4 seconds have passed. A pid that has gone is seen all the same, by sp_alive. What it cannot see in that time is a pid
# that became a zombie, was stopped, or now names another process. So a reused reading only refuses; sp_claim takes a slot,
# a dead one included, on a fresh one.
sp_reuse() {
  [ -n "$SP_PG" ] && [ "$SP_SG" = "$SP_PG" ] && [ $((SECONDS - SP_PT)) -lt 4 ] || return 1
  SP_PV=1
}
sp_alive() { # <pid> <start time or -> : judged on the last sp_ps while SP_PV is 1, on `kill -0` alone otherwise
  kill -0 "$1" 2>/dev/null || return 1
  [ "$SP_PV" = 1 ] || return 0
  case "${SP_PSS[$1]:-}" in '') return 0 ;; Z*) return 1 ;; esac
  [ "$2" = - ] || [ "${SP_PST[$1]}" = "$2" ]
}

# --- the slots and the waiters ---------------------------------------------------------------------------------------
# sp_owner <file>: one owner line into SP_LINE (its fields one blank apart) and the caller's a (feeder) b (class) c (unit) d (worker) e (feeder start)
# w (worker start, - when the line has none) g (its group, from the second line, else named from a and e). SP_MK is its third line.
sp_owner() {
  a=""; b=""; c=""; d=""; e=""; g=""; w=-; SP_MK=""
  { { read -r a b c d e; read -r g; read -r SP_MK; } < "$1"; } 2>/dev/null
  SP_LINE="$a $b $c $d $e"
  case "$e" in *' | '*) w="${e#* | }"; e="${e%% | *}" ;; esac
  sp_group_ok "$g" || { sp_token "$a" "${e:--}"; g="$SP_TK"; }
}
sp_scan() { # SP_SL: the slot numbers on disk; SP_OF/OC/OU/OW/OS/OX/OG/OR: each one's owner (SP_OF empty: unreadable), OG its group,
  # OM its mark, OR its whole line; SP_MT: how many belong to this run's group and not to this run; SP_SG: all that this and sp_wscan read
  local f n a b c d e w g IFS=$' \t\n'
  SP_SL=""; SP_RAW=0; SP_TL=""; SP_MT=0; SP_SG="slots"
  for f in "$SLOT_DIR"/slots/[1-9]*; do
    n="${f##*/}"
    case "$n" in # a take-over: SP_TL its slot number, SP_TF/TC/TS/TR the taker
      *.take) n="${n%.take}"; sp_num "$n" && [ -e "$f" ] || continue
              sp_owner "$f"; case "$a" in *[!0-9]*) a="" ;; esac; [ -n "$e" ] || a=""
              SP_TF[$n]="$a"; SP_TC[$n]="${b:--}"; SP_TS[$n]="$e"; SP_TR[$n]="$SP_LINE"; SP_TL="$SP_TL$n "; SP_SG="$SP_SG|take $n $SP_LINE"; continue ;;
    esac
    sp_num "$n" && [ -e "$f" ] || continue
    sp_owner "$f"
    case "$a" in ''|*[!0-9]*) a="" ;; esac
    case "$d" in -) ;; ''|*[!0-9]*) a="" ;; esac
    [ -n "$e" ] || a=""
    [ -n "$a" ] || d=-
    SP_OF[$n]="$a"; SP_OC[$n]="${b:--}"; SP_OU[$n]="${c:--}"; SP_OW[$n]="$d"; SP_OS[$n]="$e"; SP_OX[$n]="$w"; SP_OG[$n]="$g"; SP_OM[$n]="$SP_MK"; SP_OR[$n]="$SP_LINE"
    SP_SL="$SP_SL$n "; SP_RAW=$((SP_RAW + 1)); SP_SG="$SP_SG|$n $SP_LINE $g"
    [ "$g" != "$SP_GR" ] || [ "$a" = "$SP_ME" ] || SP_MT=$((SP_MT + 1))
  done
}
sp_wscan() { # SP_WP: the other waiters' pids; SP_WC/SP_WS/SP_WG/SP_WM: class, start time, group and mark by pid
  local f p s g m IFS=$' \t\n'
  SP_WP=""
  for f in "$SLOT_DIR"/wait/*.*; do
    p="${f##*.}"
    case "$p" in ''|*[!0-9]*|"$SP_ME") continue ;; esac
    s=""; g=""; m=""; { { read -r s; read -r g; read -r m; } < "$f"; } 2>/dev/null
    [ -n "$s" ] || m=tune # not written yet, or gone: that says nothing about its library
    sp_group_ok "$g" || { sp_token "$p" "${s:--}"; g="$SP_TK"; }
    f="${f##*/}"; SP_WC[$p]="${f%.*}"; SP_WS[$p]="${s:--}"; SP_WG[$p]="$g"; SP_WM[$p]="$m"
    SP_WP="$SP_WP$p "; SP_SG="$SP_SG|$f $s $g"
  done
}
sp_judge() { # after sp_scan, sp_wscan and sp_ps: SP_H live slots, SP_DEAD the dead ones, SP_LC and SP_LG the live ones' classes and groups
  local n IFS=$' \t\n'
  SP_H=0; SP_DEAD=" "; SP_LC=" "; SP_LG=" "
  for n in $SP_SL; do
    if [ -z "${SP_OF[$n]}" ] || sp_alive "${SP_OF[$n]}" "${SP_OS[$n]}" \
      || { [ "${SP_OW[$n]}" != - ] && sp_alive "${SP_OW[$n]}" "${SP_OX[$n]}"; }; then
      SP_H=$((SP_H + 1)); SP_LC="$SP_LC${SP_OC[$n]} "; SP_LG="$SP_LG${SP_OG[$n]} "
    else SP_DEAD="$SP_DEAD$n "; fi
  done
  sp_old
}
sp_old() { # after sp_scan and sp_wscan: SP_OLD, 1 while a live holder or waiter lacks the mark; the total follows it at once. A pid
  # that answers may be another process by now, so `kill -0` alone never says yes: the rows of a `ps` do, the last one's while they stand (sp_reuse).
  local was="$SP_OLD"
  sp_unmarked
  [ "$SP_OLD" = 0 ] || [ "$SP_PV" = 1 ] || { sp_reuse || sp_ps; sp_unmarked; }
  [ "$SP_OLD" = "$was" ] || sp_total
}
sp_unmarked() {
  local n IFS=$' \t\n'
  SP_OLD=0
  for n in $SP_SL; do
    [ -n "${SP_OF[$n]}" ] && [ "${SP_OM[$n]}" != tune ] || continue
    if sp_alive "${SP_OF[$n]}" "${SP_OS[$n]}" || { [ "${SP_OW[$n]}" != - ] && sp_alive "${SP_OW[$n]}" "${SP_OX[$n]}"; }; then SP_OLD=1; fi
  done
  for n in $SP_WP; do [ "${SP_WM[$n]}" = tune ] || ! sp_alive "$n" "${SP_WS[$n]}" || SP_OLD=1; done
}
sp_look() { sp_scan; sp_wscan; sp_ps; sp_judge; }
sp_held() { # <class>: SP_HC, its live slots
  local w IFS=$' \t\n'
  SP_HC=0
  for w in $SP_LC; do [ "$w" != "$1" ] || SP_HC=$((SP_HC + 1)); done
}
sp_gheld() { # <group>: SP_GN, its live slots, of whatever class
  local w IFS=$' \t\n'
  SP_GN=0
  for w in $SP_LG; do [ "$w" != "$1" ] || SP_GN=$((SP_GN + 1)); done
}
sp_key() { # <class>: SP_K, its place in the order (lower first); 1 when the class is at its max and so does not wait
  sp_held "$1"; sp_class "$1" || :
  [ "$SP_MX" = - ] || [ "$SP_HC" -lt "$SP_MX" ] || return 1
  if [ "$SP_MINS" = 1 ] && [ "$SP_HC" -lt "$SP_MN" ]; then SP_K="$SP_RK"; else SP_K=$((SP_RK + 1000000)); fi
}
sp_before() { # <pid of a waiter of this run's class and another group> <its group's live slots> <this group's>: 0 when it is served first
  local t
  [ "$2" -eq "$3" ] || { [ "$2" -lt "$3" ]; return; }
  sp_when "$SP_ST"; t="$SP_T"; sp_when "${SP_WS[$1]}"
  [ "$SP_T" -eq "$t" ] || { [ "$SP_T" -lt "$t" ]; return; }
  [ "$1" -lt "$SP_ME" ]
}
sp_ahead() { # SP_AH: the best waiting class that comes before this run (its own class: a waiter of another group does), or -;
  # 1 when this run's class is at its max
  local p mine best held IFS=$' \t\n'
  SP_AH=-
  sp_key "$SLOT_CLASS" || return 1
  mine="$SP_K"; best="$mine"
  sp_gheld "$SP_GR"; held="$SP_GN"
  for p in $SP_WP; do
    [ "${SP_WC[$p]}" != "$SLOT_CLASS" ] || [ "${SP_WG[$p]}" != "$SP_GR" ] || continue
    sp_alive "$p" "${SP_WS[$p]}" || continue
    case "${SP_PSS[$p]:-}" in T*) continue ;; esac
    sp_gheld "${SP_WG[$p]}"
    [ -z "$SP_CEIL" ] || [ "$SP_GN" -lt "$SP_CEIL" ] || continue
    if [ "${SP_WC[$p]}" = "$SLOT_CLASS" ]; then
      [ "$SP_AH" != - ] || ! sp_before "$p" "$SP_GN" "$held" || SP_AH="$SLOT_CLASS"
      continue
    fi
    sp_key "${SP_WC[$p]}" || continue
    [ "$SP_K" -ge "$best" ] || { best="$SP_K"; SP_AH="${SP_WC[$p]}"; }
  done
  return 0
}
sp_wait_on() {
  local f="$SLOT_DIR/wait/$SLOT_CLASS.$SP_ME"
  [ "$SP_WF" != "$f" ] || return 0
  sp_wait_off
  # Moved into place whole: one read after its first line would pass for an older library's.
  { printf '%s\n%s\ntune\n' "$SP_ST" "$SP_GR" > "$SLOT_DIR/slots/.o.$SP_ME.w" && mv -f "$SLOT_DIR/slots/.o.$SP_ME.w" "$f"; } 2>/dev/null && SP_WF="$f"
}
sp_wait_off() { [ -z "$SP_WF" ] || rm -f "$SP_WF"; SP_WF=""; }

# sp_put <file> [<worker pid> <worker start>]: writes an owner line for SP_UNIT under this run's identity. A blank in the unit would
# shift the fields after it, and an owner that does not parse counts as live for good.
sp_put() {
  local u="${SP_UNIT//[[:space:]]/_}"
  printf '%s %s %s %s %s%s\n%s\ntune\n' "$SP_ME" "$SLOT_CLASS" "${u:--}" "${2:--}" "$SP_ST" "${2:+ | ${3:--}}" "$SP_GR" > "$1"
}
# sp_record <n> <path>: the line in `done` for own slot <n>, about to be dropped. Builtins only: the time is SP_T0, one `date`
# in slot_init, plus SECONDS (bash 3.2 has no printf %(...)T). The policy is read again, for a feeder with nothing left to
# start and a shell that holds its one slot have not read it since.
sp_record() {
  local u="${SP_UU[$1]//[[:space:]]/_}"
  sp_mine "$1" || return 0
  sp_policy_read "$SLOT_DIR/policy" live || :
  { printf '%s %s %s %s %s %s %s %s\n' "$((SP_T0 + SECONDS))" "$SP_GR" "$SLOT_CLASS" "${u:--}" "$((SECONDS - SP_US[$1]))" "$SP_E" "$SP_H" "$2" >> "$SLOT_DIR/done"; } 2>/dev/null
  return 0
}
sp_mine() { # <n>: 0 while slot <n> is still this run's
  local a b c d e w g IFS=$' \t\n'
  sp_owner "$SLOT_DIR/slots/$1"
  [ "$a" = "$SP_ME" ] && [ "$e" = "$SP_ST" ]
}
sp_drop() { # <n>: frees slot <n> if it is this run's
  local n IFS=$' \t\n' l=""
  if sp_mine "$1"; then rm -f "$SLOT_DIR/slots/$1" "${SP_UT[$1]}"; else rm -f "${SP_UT[$1]}"; fi
  for n in $SP_MY; do [ "$n" = "$1" ] || l="$l$n "; done
  SP_MY="$l"; SP_MYN=$((SP_MYN - 1)); SP_NP=0
}
sp_take() { # <n> <own file>: puts the own file over the DEAD slot <n>, in place; 1 when another run is ahead of this one
  local s="$SLOT_DIR/slots/$1" a b c d e w g IFS=$' \t\n'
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
sp_full() { [ -n "$SP_CEIL" ] && [ "$SP_MT" -gt 0 ] && [ $((SP_MT + SP_MYN)) -ge $((SP_CEIL + $1)) ]; } # <n>: the last scan has the group at the ceiling + <n>, dead slots counted
sp_over() { # after sp_class of this run's class: 0 when the last scan has it above its max, dead slots counted
  local n c=0 IFS=$' \t\n'
  [ "$SP_MX" != - ] || return 1
  for n in $SP_SL; do [ "${SP_OC[$n]}" != "$SLOT_CLASS" ] || c=$((c + 1)); done
  [ "$c" -gt "$SP_MX" ]
}
sp_refuse() { # after sp_judge: 0 when this run may not take a slot now, SP_WHY its reading
  if sp_full 0; then
    sp_gheld "$SP_GR"
    if [ "$SP_GN" -ge "$SP_CEIL" ]; then sp_wait_off; SP_WHY="E=$SP_E H=$SP_H ahead=- (its group is at the ceiling)"; return 0; fi
  fi
  if ! sp_ahead; then
    # The file stays, so the run of this class that frees a slot sees who waits. Other classes pass over one at its max.
    sp_wait_on; SP_WHY="E=$SP_E H=$SP_H ahead=- (class at its max)"; return 0
  fi
  sp_wait_on
  [ "$SP_H" -ge "$SP_E" ] || [ "$SP_AH" != - ] || return 1
  SP_WHY="E=$SP_E H=$SP_H ahead=$SP_AH"
}
# sp_claim: one attempt for SP_UNIT. 0 = held (SP_GOT). 1 = refused, SP_WHY its reading. A free slot with nobody waiting
# costs one `ln`; anything else costs at most one `ps` (two while a run of an older library is live), which covers every holder, waiter and own worker. A run alone in its group
# never pays one for the ceiling: slot_feed has judged that on its own count.
sp_claim() {
  local n t
  SP_WHY=""; SP_GOT=""
  sp_class "$SLOT_CLASS" || :
  sp_scan; sp_wscan; sp_old
  if [ -n "$SP_WP" ] || [ "$SP_RAW" -ge "$SP_E" ] || [ "$SP_MX" != - ] || sp_full 0; then
    if sp_reuse; then sp_judge; ! sp_refuse || return 1; fi
    sp_ps; sp_judge
    ! sp_refuse || return 1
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
  SP_UT[$SP_GOT]="$t"; SP_UU[$SP_GOT]="$SP_UNIT"; SP_US[$SP_GOT]="$SECONDS"; SP_UW[$SP_GOT]=""; SP_UX[$SP_GOT]=-; SP_UE[$SP_GOT]=0
  SP_MY="$SP_MY$SP_GOT "; SP_MYN=$((SP_MYN + 1))
  # THE RECOUNT. After E is lowered, live holders can sit above E while a name in 1..E is free. Two runs of one group can
  # also take its last slot under the ceiling at once, and two of one class its last under the max; all are counted on this one scan.
  sp_scan; sp_class "$SLOT_CLASS" || :
  if [ "$SP_RAW" -gt "$SP_E" ] || sp_full 1 || sp_over; then
    sp_wscan; sp_ps; sp_judge
    if [ "$SP_H" -gt "$SP_E" ]; then sp_drop "$SP_GOT"; SP_WHY="E=$SP_E H=$((SP_H - 1)) ahead=- (given back)"; return 1; fi
    sp_gheld "$SP_GR"
    if sp_full 1 && [ "$SP_GN" -gt "$SP_CEIL" ]; then sp_drop "$SP_GOT"; SP_WHY="E=$SP_E H=$((SP_H - 1)) ahead=- (returned, its group is at the ceiling)"; return 1; fi
    sp_held "$SLOT_CLASS"
    if [ "$SP_MX" != - ] && [ "$SP_HC" -gt "$SP_MX" ]; then sp_drop "$SP_GOT"; SP_WHY="E=$SP_E H=$((SP_H - 1)) ahead=- (returned, its class is at its max)"; return 1; fi
  fi
  return 0
}

# --- the tuner --------------------------------------------------------------------------------------------------------
# sp_loop <file>: the fixed work, and its `<elapsed> <user> <system>` seconds into <file>. It runs in a subshell, so no child this
# shell reaps meanwhile is in the figures. The cells replace this function, sp_ticks, and nothing else.
sp_loop() {
  local TIMEFORMAT='%3R %3U %3S' LC_ALL=C i
  { time ( for ((i = 0; i < 60000; i++)); do :; done ); } 2> "$1"
}
sp_sample() { # <file>: SP_SM = waited or clear; 1, said once per run, when the timing cannot be read
  local v x="" ms="" IFS=$' \t\n'
  { sp_loop "$1"; read -r v x < "$1"; } 2>/dev/null
  for v in $v $x; do
    case "$v" in *.*.*|*[!0-9.]*|????????????*) ms=""; break ;; [0-9]*.[0-9][0-9][0-9]) ms="$ms $((10#${v/./}))" ;; *) ms=""; break ;; esac
  done
  # shellcheck disable=SC2086
  set -- $ms
  if [ $# -ne 3 ]; then
    [ "$SP_TX" = 1 ] || sp_event "no reading of the box: the timing does not parse; the total stays"
    SP_TX=1; return 1
  fi
  SP_SM=clear; [ $(($1 - $2 - $3)) -le 3 ] || SP_SM=waited
}
# sp_ticks: SP_TI and SP_TA, the box's unused and its whole processor time in clock ticks since it started, both modulo 2^32, where the
# counters of macOS wrap; 1 when they cannot be read. Linux: the first line of /proc/stat, builtins only; a processor that waits for a
# disk is unused. macOS: one start of python3 (SP_PY, looked up once per run). /usr/bin/python3 may be a stub that offers an install
# when it is run, so it is never run: the one in the installed developer tools is.
sp_ticks() {
  local k="" u n s i w q r t x IFS=$' \t\n'
  SP_TI=""; SP_TA=""
  if [ -r "${SP_PROC:-/proc}/stat" ]; then
    { read -r k u n s i w q r t x < "${SP_PROC:-/proc}/stat"; } 2>/dev/null
    [ "$k" = cpu ] || return 1
    case "$u$n$s$i$w$q$r$t" in ''|*[!0-9]*) return 1 ;; esac
    SP_TI=$(((i + w) & 4294967295)); SP_TA=$(((u + n + s + i + w + q + r + t) & 4294967295))
    return 0
  fi
  if [ -z "$SP_PY" ]; then
    SP_PY="$(command -v python3)" || SP_PY=-
    if [ "$SP_PY" = /usr/bin/python3 ] || [ "$SP_PY" -ef /usr/bin/python3 ]; then
      SP_PY="$(xcode-select -p 2>/dev/null)" || SP_PY=""
      SP_PY="${SP_PY:+$SP_PY/usr/bin/python3}"
    fi
    [ -x "$SP_PY" ] || SP_PY=-
  fi
  [ "$SP_PY" != - ] || return 1
  read -r u n x < <("$SP_PY" -I -S -c '
import ctypes
l = ctypes.CDLL("/usr/lib/libSystem.dylib")
a = (ctypes.c_uint32 * 4)()
n = ctypes.c_uint32(4)
if l.host_statistics(l.mach_host_self(), 3, a, ctypes.byref(n)) == 0: print(a[2], sum(a) % 2**32)
' < /dev/null 2>/dev/null)
  case "$u" in ''|*[!0-9]*) return 1 ;; esac
  case "$n" in ''|*[!0-9]*) return 1 ;; esac
  SP_TI="$u"; SP_TA="$n"
}
# sp_free <interval>: SP_FR, the processors the box left unused on average since the reading of the interval before, in tenths; `none`
# when `idle` has no count from that interval; `alone` when there is nothing to read here, and the loop decides by itself.
sp_free() {
  local b="" i="" a="" x="" t="$SLOT_DIR/slots/.o.$SP_ME.i" IFS=$' \t\n'
  SP_FR=alone
  [ "$SP_LIM" = 0 ] && [ "$SP_NCPU" -ge 1 ] && sp_ticks || return 0
  SP_FR=none
  { read -r b i a x < "$SLOT_DIR/idle"; } 2>/dev/null
  { printf '%s %s %s\n' "$1" "$SP_TI" "$SP_TA" > "$t" && mv -f "$t" "$SLOT_DIR/idle"; } 2>/dev/null || rm -f "$t"
  [ "$b" = $(($1 - 1)) ] && [ -n "$i" ] && [ -n "$a" ] && [ -z "$x" ] || return 0
  case "$i$a" in *[!0-9]*|?????????????????????*) return 0 ;; esac
  i=$(((SP_TI - 10#$i) & 4294967295)); a=$(((SP_TA - 10#$a) & 4294967295))
  [ "$a" -ge 1 ] || { SP_FR=alone; return 0; } # counters that stand still tell nothing, in any interval
  [ "$i" -le "$a" ] || return 0
  SP_FR=$((i * SP_NCPU * 10 / a))
}
# sp_tick: after every pause of a run. The first run to link this interval's tick looks at the pool and takes one reading. The number
# in `auto` is what keeps an interval from being read twice, by a run whose clock is one interval behind the reader's too: no reading
# is taken in the interval recorded there nor in the one before it. Deleting the other ticks only tidies.
sp_tick() {
  local b t o f n s IFS=$' \t\n'
  case "$SP_TUNE" in on|held*) ;; *) return 0 ;; esac
  b=$(((SP_T0 + SECONDS) / 30))
  [ "$b" != "$SP_TB" ] || return 0
  SP_TB="$b"; t="$SLOT_DIR/tick.$b"; o="$SLOT_DIR/slots/.o.$SP_ME.t"
  [ ! -e "$t" ] || return 0
  { sp_put "$o" && ( ln "$o" "$t" ); } 2>/dev/null || { rm -f "$o"; return 0; }
  set --
  for f in "$SLOT_DIR"/tick.*; do [ "$f" = "$t" ] || set -- ${1+"$@"} "$f"; done
  [ $# -eq 0 ] || rm -f "$@"
  sp_refresh; sp_look; sp_total
  if [ "$SP_TUNE" != on ] || [ "$SP_AB" = "$b" ] || [ "$SP_AB" = "$((b + 1))" ] || ! sp_sample "$o"; then rm -f "$o"; return 0; fi
  sp_free "$b"; f=-
  case "$SP_FR" in
    none|alone) ;;
    *) f="$((SP_FR / 10)).$((SP_FR % 10))"; [ "$SP_SM" = clear ] || [ "$SP_FR" -lt 10 ] || SP_SM=free ;;
  esac
  n="$SP_TT"; s=$((n / 8)); [ "$s" -ge 1 ] || s=1
  if [ "$SP_SM" = waited ]; then [ "$SP_FR" = none ] || n=$((n - s)); [ "$n" -ge 1 ] || n=1
  elif [ "$SP_H" -ge "$SP_E" ]; then n=$((n + s)); fi
  s=STAY; [ "$n" -le "$SP_TT" ] || s=UP; [ "$n" -ge "$SP_TT" ] || s=DOWN
  { printf 'total %s %s\n' "$n" "$b" > "$o"; } 2>/dev/null
  if [ "$t" -ef "$o" ] && mv -f "$o" "$SLOT_DIR/auto" 2>/dev/null; then
    sp_log "$s $SP_TT $n $SP_SM $SP_H $SP_E $f"
  else rm -f "$o"; fi
  sp_total
}
sp_beat() { sp_refresh; sp_tick; } # the policy first: `set tune off` or a total of 0 may be over since the last look

# --- the caller's side ----------------------------------------------------------------------------------------------
sp_start() { # what a run needs before its first claim; sweeps the files of runs that are gone
  local f p a b c d e w g IFS=$' \t\n'
  SP_MY=""; SP_MYN=0; SP_SEQ=0; SP_WF=""; SP_FP=""; SP_BAD=""; SP_SL=""; SP_WP=""; SP_TL=""; SP_XP=""; SP_NP=0; SP_MT=0; SP_PV=0; SP_PG=""; SP_SG=""; SP_TB=""; SP_TX=0; SP_PY=""
  SP_OF=(); SP_OC=(); SP_OU=(); SP_OW=(); SP_OS=(); SP_OX=(); SP_OG=(); SP_OM=(); SP_OR=(); SP_TF=(); SP_TC=(); SP_TS=(); SP_TR=(); SP_WC=(); SP_WS=(); SP_WG=(); SP_WM=(); SP_PSS=(); SP_PST=()
  SP_UT=(); SP_UU=(); SP_US=(); SP_UW=(); SP_UX=(); SP_UE=()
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
# sp_aged <file>: 0 when its first line is a reason to move it away: more than 7 days old, or no time at all. Builtins only.
sp_aged() {
  local l="" x y m d now=$((SP_T0 + SECONDS)) IFS=$' \t\n'
  [ "$now" -ge 1000000000 ] || return 1 # sp_clock fell back: seconds since this shell began
  { read -r l x < "$1"; } 2>/dev/null
  [ -n "$l" ] || { [ -s "$1" ]; return; }
  case "$l" in
    [0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z)
      # Days since 1970-01-01, the year counted from March so that a leap day is its last.
      y=$((10#${l:0:4})); m=$((10#${l:5:2})); d=$((10#${l:8:2}))
      [ "$m" -gt 2 ] || { y=$((y - 1)); m=$((m + 12)); }
      l=$(((365 * y + y / 4 - y / 100 + y / 400 + (153 * (m - 3) + 2) / 5 + d - 719469) * 86400 + 10#${l:11:2} * 3600 + 10#${l:14:2} * 60 + 10#${l:17:2})) ;;
    *[!0-9]*|?????????????*) return 0 ;;
    *) l=$((10#$l)); [ "$l" -ge 1000000000 ] || return 1 ;; # a run with no usable clock stamped it
  esac
  [ $((now - l)) -gt 604800 ]
}
# sp_trim <file>: moves it to <file>.1 when it is aged. With no lock: of several runs that see it so, the rename of one takes the old
# file and another's may take the new one a third began meanwhile. So the file in hand is read again, and a young one goes back.
sp_trim() {
  local h="$1.mv.$SP_ME" f p
  sp_aged "$1" && mv "$1" "$h" 2>/dev/null || return 0
  if sp_aged "$h"; then mv -f "$h" "$1.1"; else cat "$h" >> "$1" && rm -f "$h"; fi 2>/dev/null
  for f in "$1".mv.*; do
    p="${f##*.}"; case "$p" in ''|*[!0-9]*|"$SP_ME") continue ;; esac
    kill -0 "$p" 2>/dev/null || rm -f "$f"
  done
  return 0
}
# sp_sweep: after sp_look, removes the rows it read as dead. Never a bare `rm`: another run may take the row over meanwhile, so it goes
# only under this run's own `.take`, and only while its owner line is the one judged.
sp_sweep() {
  local n s t="$SLOT_DIR/slots/.o.$SP_ME.s" SP_UNIT=sweep a b c d e w g IFS=$' \t\n'
  [ "$SP_DEAD" != " " ] && sp_put "$t" 2>/dev/null || return 0
  for n in $SP_DEAD; do
    s="$SLOT_DIR/slots/$n"
    [ ! -e "$s.take" ] && ln "$t" "$s.take" 2>/dev/null || continue
    sp_owner "$s"
    [ "$SP_LINE" != "${SP_OR[$n]}" ] || [ ! "$s.take" -ef "$t" ] || rm -f "$s"
    [ ! "$s.take" -ef "$t" ] || rm -f "$s.take"
  done
  rm -f "$t"
}
sp_begin() { sp_start; sp_look; sp_trim "$SLOT_DIR/log"; sp_trim "$SLOT_DIR/done"; sp_sweep; } # once for each run that starts
slot_init() { # <kind>
  local why="" d
  SLOT_CLASS=""; SLOT_CEILING=""; SP_CLS=""; SP_DEF=""; SP_LAST=1; SP_E=""; SP_CEIL=""; SP_OFF=0; SP_OLD=0; SP_NCPU=0
  case "${1:-}" in
    push) d=release; case "${BASH_SOURCE[0]}" in scripts/ai-dlc/slot-pool.sh|*/scripts/ai-dlc/slot-pool.sh) d=consumer ;; esac ;;
    pregate|seed|census|trace) d=session ;;
    detached) d=background ;;
    *) printf 'slot pool: off for this run: slot_init knows no kind "%s"\n' "${1:-}" >&2; return 1 ;;
  esac
  [ "${AI_DLC_SLOT_POOL:-}" != off ] || return 1
  if ! sp_base; then why="no verdict store base"
  else sp_where; sp_cpus; sp_first || return 1; fi
  if [ -n "$why" ]; then :
  elif ! sp_policy_read "$SLOT_DIR/policy"; then why="$SLOT_DIR/policy: $SP_ERR"
  elif [ "$SP_OFF" = 1 ]; then return 1
  elif ! mkdir -p "$SLOT_DIR/slots" "$SLOT_DIR/wait" 2>/dev/null || [ ! -w "$SLOT_DIR/slots" ] || [ ! -w "$SLOT_DIR/wait" ]; then why="$SLOT_DIR is not writable"
  fi
  if [ -n "$why" ]; then printf 'slot pool: off for this run: %s\n' "$why" >&2; return 1; fi
  sp_settle
  sp_clock
  SP_REQ="${AI_DLC_SLOT_CLASS:-$d}"
  if ! sp_name "$SP_REQ"; then
    printf 'slot pool: AI_DLC_SLOT_CLASS "%s" is not a class name; this run is %s\n' "$SP_REQ" "$d" >&2; SP_REQ="$d"
  fi
  sp_resolve || printf 'slot pool: the policy lists no class %s; this run is %s\n' "$SP_REQ" "$([ "$SLOT_CLASS" = "$SP_REQ" ] && echo 'served last' || echo "$SLOT_CLASS")" >&2
  SLOT_CEILING="$SP_CEIL"
  [ -n "$SLOT_CEILING" ] || SLOT_CEILING="$SP_NCPU"
  [ "$SLOT_CEILING" -ge 1 ] || SLOT_CEILING=12
  if [ "$1" = detached ] || ! sp_group_ok "${AI_DLC_SLOT_GROUP:-}"; then
    sp_identity; sp_token "$SP_ME" "$SP_ST"; export AI_DLC_SLOT_GROUP="$SP_TK"
  fi
  SP_GR="$AI_DLC_SLOT_GROUP"
  return 0
}
# slot_width: xargs -P cannot change once xargs runs, so a run that names no width gets one worker for each unit it is about to feed:
# it can use no more, and the feeder, which hands out a unit only once a slot is held, is the only gate. Without a unit
# count it is one for each processor (SP_NCPU), or the ceiling when that is more.
slot_width() {
  local n="${1:-}"
  if [ -n "$n" ]; then :
  elif [ -n "${2:-}" ]; then n="$2"; [ "$n" -ge 1 ] || n=1
  else n="$SP_NCPU"; [ "$n" -ge "$SLOT_CEILING" ] || n="$SLOT_CEILING"; fi
  printf '%s\n' "$n"
}
slot_peak() { [ ! -s "$1/.slot-peak" ] || cat "$1/.slot-peak"; }
slot_end_line() { # <kdir>
  local p="" s="" k=""
  { read -r p < "$1/.slot-peak"; read -r s k < "$1/.slot-waited"; } 2>/dev/null
  printf '   slot pool: peak %s, waited %ss in %s waits\n' "${p:-0}" "${s:-0}" "${k:-0}"
}

sp_stats() { { printf '%s\n' "$SP_PEAK" > "$SP_KD/.slot-peak"; printf '%s %s\n' "$SP_WS_S" "$SP_WS_N" > "$SP_KD/.slot-waited"; } 2>/dev/null; }
# sp_units: frees each own slot whose unit's pid was recorded and has ended: `.k` empty, or that pid gone, a zombie (xargs
# does not reap while it waits for input) or another process by its start time. A pid seen for the first time goes into
# the slot with its start time. A slot whose pid was never seen is sp_lost's. With an argument the run is stopping, and a slot
# freed leaves no line in `done`.
sp_units() {
  local n k p l stop="${1:-}" IFS=$' \t\n'
  l="$SP_MY"
  for n in $l; do
    k="$SP_KD/${SP_UU[$n]}.k"
    if [ -n "${SP_UW[$n]}" ]; then
      [ -s "$k" ] && sp_alive "${SP_UW[$n]}" "${SP_UX[$n]}" || { [ -n "$stop" ] || sp_record "$n" unit; sp_drop "$n"; }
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
      idle) SP_UE[$n]=$((SP_UE[$n] + 1)); SP_NP=0 ;;
      busy) SP_UE[$n]=0 ;;
      *) if [ -f "$SP_KD/${SP_UU[$n]}.k" ] && [ ! -s "$SP_KD/${SP_UU[$n]}.k" ]; then SP_UE[$n]=$((SP_UE[$n] + 1)); SP_NP=0; else SP_UE[$n]=0; fi ;;
    esac
    [ "${SP_UE[$n]}" -lt 2 ] || { sp_record "$n" lost; sp_drop "$n"; }
  done
}
sp_refused() { # prints the refusal once per reading and starts the wait clock
  [ -n "$SP_W0" ] || { SP_W0="$SECONDS"; SP_WS_N=$((SP_WS_N + 1)); [ -z "$SP_KD" ] || sp_stats; }
  [ "$SP_WHY" != "$SP_SAID" ] || return 0
  SP_SAID="$SP_WHY"; SP_NP=0; sp_event "waiting, class $SLOT_CLASS: $SP_WHY"
}
sp_nap() { # the sleep between two looks of a refused run: SP_NP counts the short ones since the last change
  if [ "$SP_NP" -lt 4 ]; then SP_NP=$((SP_NP + 1)); sleep 0.25; else sleep 1; fi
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
  local stop="$2" mode=line width="" rec="" key="" have=0 eof=0 i=0 n slept=0 cap IFS=$' \t\n'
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
  sp_begin; sp_stats
  printf '   slot pool: class %s, %s slots (%s held)\n' "$SLOT_CLASS" "$SP_E" "$SP_H" >&2
  sp_log "$SP_ME $SLOT_CLASS start: $SP_E slots, $SP_H held, width $width"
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
    # The tick comes first: a slot whose unit ended in the pause is in use until sp_units gives it back, and counts as such.
    [ "$slept" = 0 ] || sp_tick
    SP_PV=0
    sp_units
    [ "$slept" = 0 ] || { sp_lost; slept=0; }
    if [ "$have" = 0 ]; then
      [ -n "$SP_MY" ] || break
      # While an older run is live sp_refresh needs a `ps` of its own: a fresh one here covers this run's workers too.
      SP_PG=""; sp_refresh; sp_wait_off
      [ "$SP_PV" = 1 ] || sp_ps_own
      sp_units
      [ -n "$SP_MY" ] || break
      sleep 1; slept=1; continue
    fi
    sp_refresh
    cap="$width"; [ -z "$SP_CEIL" ] || [ "$SP_CEIL" -ge "$cap" ] || cap="$SP_CEIL"
    if [ "$SP_MYN" -ge "$cap" ]; then
      sp_wait_off; i=$((i + 1))
      [ $((i % 4)) -ne 0 ] || { sp_ps_own; sp_units; }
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
    sp_nap; slept=1
  done
  sp_wait_off
  # xargs gone, or <kdir> removed after it, with every record handed out is how a run ends: its last units are over and are
  # recorded. The stop file, or a record still in hand, is a stop.
  i=""; [ ! -e "$stop" ] && [ "$have" = 0 ] || i=stop
  sp_units $i
  # A unit still running keeps its slot by its recorded pid; one never started, or over before its pid was seen, gives it back.
  for n in $SP_MY; do if [ -n "${SP_UW[$n]}" ]; then rm -f "${SP_UT[$n]}"; else [ -n "$i" ] || sp_record "$n" lost; sp_drop "$n"; fi; done
  [ -z "$SP_W0" ] || { SP_WS_S=$((SP_WS_S + SECONDS - SP_W0)); sp_stats; }
  sp_log "$SP_ME $SLOT_CLASS end: peak $SP_PEAK, waited ${SP_WS_S}s in $SP_WS_N waits"
  return 0
}

slot_take_one() { # <unit>
  local n IFS=$' \t\n'
  SP_ONE=""; SP_TP=""; SP_KD=""; SP_PEAK=0; SP_WS_S=0; SP_WS_N=0; SP_W0=""; SP_SAID=""
  sp_begin
  for n in $SP_SL; do
    if [ "${SP_OF[$n]}" = "$PPID" ] && sp_alive "$PPID" "${SP_OS[$n]}"; then return 0; fi
  done
  SP_UNIT="${1:-}"
  until sp_claim; do sp_refused; sp_nap; sp_tick; sp_refresh; done
  n="$SP_W0"; sp_claimed; sp_wait_off; SP_ONE="$SP_GOT"
  [ -z "$n" ] || sp_event "took a slot after ${SP_WS_S}s in $SP_WS_N waits"
  sp_ticker < /dev/null > /dev/null 2>&1 3>&- 4>&- 5>&- 6>&- 7>&- 8>&- 9>&- &
  SP_TP=$!
  return 0
}
# sp_ticker: the readings of a shell that holds one slot, in a background shell of its own (SP_TP) and under the holder's identity.
# It goes on while the slot is the holder's and the holder lives: a holder killed with KILL leaves it for one pause at most.
# The slot is the stop signal and TERM only shortens the pause: one that lands before the trap is set may be lost.
sp_ticker() {
  local p=""
  trap - EXIT
  trap 'rm -f "$SLOT_DIR/slots/.o.$SP_ME.t" "$SLOT_DIR/slots/.o.$SP_ME.i"; [ -z "$p" ] || kill -TERM "$p"; exit 0' TERM
  while sp_mine "$SP_ONE"; do
    sp_ps_own; sp_alive "$SP_ME" "$SP_ST" || break
    sp_beat
    ( exec sleep 30 ) & p=$!
    wait "$p"; p=""
  done
}
# sp_job <pid>: 0 while it is a running job of this shell. bash collects a child the moment it ends, and its number is free from then on.
sp_job() { local l; l="$(jobs -pr)"; case $'\n'"$l"$'\n' in *$'\n'"$1"$'\n'*) return 0 ;; esac; return 1; }
slot_free_one() {
  [ -z "${SP_ONE:-}" ] || { sp_record "$SP_ONE" one; sp_drop "$SP_ONE"; }
  [ -z "${SP_TP:-}" ] || { ! sp_job "$SP_TP" || kill -TERM "$SP_TP"; wait "$SP_TP"; } 2>/dev/null
  SP_ONE=""; SP_TP=""
  return 0
}

# --- the command -----------------------------------------------------------------------------------------------------
sp_err() { printf 'slot-pool: %s\n' "$*" >&2; }
sp_peek() { # the policy, then the pool as `status` and `check` show it; 1 when the policy does not parse
  sp_policy_read "$SLOT_DIR/policy" || return 1
  SLOT_CLASS=-; SP_REQ=-; SP_ME=$$; SP_ST=-; SP_GR=-; SP_MY=""
  SP_OF=(); SP_OC=(); SP_OU=(); SP_OW=(); SP_OS=(); SP_OX=(); SP_OG=(); SP_OM=(); SP_OR=(); SP_TF=(); SP_TC=(); SP_TS=(); SP_TR=(); SP_WC=(); SP_WS=(); SP_WG=(); SP_WM=(); SP_PSS=(); SP_PST=()
  sp_look
}
sp_tuning() {
  if [ "$SP_TUNE" = on ]; then echo "tuning on (the total is the tuner's own; the policy's total, $SP_TOTAL, applies only while tuning is off)"
  else echo "tuning $SP_TUNE (the policy's total, $SP_TOTAL, applies)"; fi
  [ "$SP_OFF" = 0 ] || echo "the pool is off for every run that starts now"
}
sp_status() {
  local n p st IFS=$' \t\n'
  if [ ! -f "$SLOT_DIR/policy" ]; then echo "slot pool: no policy file at $SLOT_DIR/policy; the first run with AI_DLC_VERDICT_STORE unset writes one"; return 0; fi
  echo "policy $SLOT_DIR/policy"
  sed 's/^/  /' "$SLOT_DIR/policy"
  if ! sp_peek; then echo "NOT VALID: $SP_ERR"; return 1; fi
  echo "slots $SP_E (total $SP_TT, on hold $SP_HOLDS), held $SP_H"
  sp_tuning
  for n in $SP_SL; do
    st=live; case "$SP_DEAD" in *" $n "*) st=dead ;; esac
    echo "  slot $n $st class ${SP_OC[$n]} run ${SP_OF[$n]:-?} unit ${SP_OU[$n]} worker ${SP_OW[$n]} group ${SP_OG[$n]}"
  done
  for n in $SP_TL; do
    st=live; [ -z "${SP_TF[$n]}" ] || sp_alive "${SP_TF[$n]}" "${SP_TS[$n]}" || st=dead
    echo "  take-over of slot $n $st class ${SP_TC[$n]} run ${SP_TF[$n]:-?}"
  done
  for p in $SP_WP; do
    if ! sp_alive "$p" "${SP_WS[$p]}"; then st=dead
    else case "${SP_PSS[$p]:-}" in T*) st=stopped ;; *) st=waiting ;; esac; fi
    echo "  waiter $st class ${SP_WC[$p]} run $p group ${SP_WG[$p]}"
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
sp_total_note() { # after a typed total: whether it applies now. It looks first, for a live run of an older version puts it in force
  sp_peek || return 1
  if [ "$SP_TUNE" = on ]; then echo "tuning is on: the tuner's total, $SP_TT, stays in force, and the line above applies only while tuning is off"
  else sp_tuning; fi
}
sp_off_note() { echo "the pool is off: a run that starts now runs at its own full width and waits for nobody; a run already going keeps its last total"; }
slot_main() {
  local v="${1:-}" t
  [ $# -eq 0 ] || shift
  sp_base || { sp_err "no verdict store base (AI_DLC_VERDICT_STORE and HOME are both unset)"; return 2; }
  SP_E=""; SP_OFF=0; SP_OLD=0
  sp_where; sp_cpus; sp_clock
  case "$v" in
    status) sp_status ;;
    check) if sp_peek; then echo "ok: $SP_E slots (total $SP_TT, on hold $SP_HOLDS)"; sp_tuning; else sp_err "$SLOT_DIR/policy: $SP_ERR"; return 1; fi ;;
    set)
      [ $# -ge 2 ] || [ "${1:-}" = off ] || { sp_err "set wants a directive: total | ceiling | hold | class | default | off | tune off"; return 2; }
      if [ "$1" = tune ]; then
        [ "$*" = 'tune off' ] || { sp_err "set tune wants: off"; return 2; }
        mkdir -p "$SLOT_DIR" && : > "$SLOT_DIR/tune-off" || return 1
        echo "tuning is off: the policy's own total applies from the next look of every run; the tuner's total is kept for unset tune"; return
      fi
      if [ ! -f "$SLOT_DIR/policy" ]; then
        case "$1" in total|off) ;; *) sp_err "no policy file yet: start with 'set total <n>'"; return 1 ;; esac
        mkdir -p "$SLOT_DIR" || return 1
        t="$SLOT_DIR/policy.tmp.$$"
        if [ "$1" = total ]; then sp_default "$*" > "$t" || return 1
        else [ "$SP_NCPU" -ge 1 ] || SP_NCPU=12; { sp_default "total $SP_NCPU"; echo "$*"; } > "$t" || return 1; fi
        sp_install "$t" || return
        if [ "$1" = total ]; then sp_total_note; else sp_off_note; fi
        return
      fi
      case "$1" in
        class) sp_edit "$*" class "$2" ;;
        hold) [ $# -ge 3 ] || { sp_err "set hold wants <n> <reason>"; return 2; }; t="$*"; shift 2; sp_edit "$t" hold "$@" ;;
        total) sp_edit "$*" total && sp_total_note ;;
        off) sp_edit "$*" off && sp_off_note ;;
        *) sp_edit "$*" "$1" ;;
      esac ;;
    unset)
      if [ "$*" = tune ]; then
        rm -f "$SLOT_DIR/tune-off" || return 1
        echo "tuning is on, from the tuner's last total, or from the processor count when it has none"; return
      fi
      [ -f "$SLOT_DIR/policy" ] || { sp_err "no policy file at $SLOT_DIR/policy"; return 1; }
      case "${1:-}:$#" in ceiling:1|off:1|class:2|hold:*) sp_edit "" "$@" ;; *) sp_err "unset wants: ceiling | class <name> | hold [<reason>] | off | tune"; return 2 ;; esac ;;
    *) echo "usage: slot-pool.sh status | check | set <directive ... | off | tune off> | unset <ceiling | class <name> | hold [<reason>] | off | tune>" >&2; return 2 ;;
  esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
slot_main "$@"
