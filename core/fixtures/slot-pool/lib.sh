# shellcheck shell=bash
# core/fixtures/slot-pool/lib.sh -- scratch pools and stub runs for run.sh. The caller has loaded slot-pool.sh into this
# shell (SLOT_LIB_PATH its path), sourced lib/mutant.sh for fx_inproc, and exports nothing the library reads.
#
# A STUB RUN is what a real runner is: xargs over a feeder, in its own process group. Its directory <r> holds
#   k/<unit>.k    the unit record    go/<unit>       created by a cell, ends the unit
#   up/<unit>     the unit started   sig/<unit>      the unit was signalled
#   err           the feeder's messages and slot_init's       done/<unit>  the unit ended by itself
# Every wait is on a condition with no bound: a cell whose condition never comes hangs and the pool refuses it.

# st_unit_write <file>: the stub unit, `bash <file> <run dir> <unit>`.
st_unit_write() {
  cat > "$1" <<'UNIT'
r="$1"; u="$2"
trap ': > "$r/sig/$u"; : > "$r/k/$u.k"; exit 9' TERM INT HUP
printf '%s\n' "$$" > "$r/k/$u.k"
: > "$r/up/$u"
until [ -e "$r/go/$u" ]; do sleep 0.1; done
: > "$r/done/$u"
: > "$r/k/$u.k"
UNIT
}
st_until() { until "$@"; do sleep 0.1; done; }           # wait on a condition
st_has() { grep -qF -e "$2" "$1" 2>/dev/null; }          # <file> <text>
st_n() { local f n=0; for f in "$1"/*; do [ -e "$f" ] && n=$((n + 1)); done; printf '%s' "$n"; }  # files in a directory
st_n_is() { [ "$(st_n "$1")" = "$2" ]; }
st_n_min() { [ "$(st_n "$1")" -ge "$2" ]; }
st_gone() { ! kill -0 "$1" 2>/dev/null; }
st_slots() { local f n=0; for f in "$1"/slot-pool/slots/[1-9]*; do case "${f##*/}" in *[!0-9]*) ;; *) [ -e "$f" ] && n=$((n + 1)) ;; esac; done; printf '%s' "$n"; }
st_live() { printf '%s' "$(($(st_n "$1/up") - $(st_n "$1/done")))"; } # <run dir>: its units that run now
st_slots_is() { [ "$(st_slots "$1")" = "$2" ]; }
st_job() { local l; l="$(jobs -pr)"; case $'\n'"$l"$'\n' in *$'\n'"$1"$'\n'*) return 0 ;; esac; return 1; } # <pid>: a running child of this shell
st_left() { [ -z "${SP_TP:-}" ] || ! st_job "$SP_TP" || kill -TERM "$SP_TP"; return 0; } # for a shell that ends and leaves its one slot behind: ends the readings it started
st_policy() { # <store> <policy line>...: replaced by a rename, as `set` does. The tuner is off in it: how long a cell takes is no input
  local s="$1"; shift
  mkdir -p "$s/slot-pool" && : > "$s/slot-pool/tune-off" && printf '%s\n' "$@" > "$s/slot-pool/p.new" && mv -f "$s/slot-pool/p.new" "$s/slot-pool/policy"
}
ST_CLASSES='class release 1
class expedite 2 min 1
class consumer 3 min 1
class session 4 min 1
class background 5
default session'
# Through a function, as the hooks do it: bash closes its own copy of the substitution when the function returns.
st_fd9() { exec 9< "$1"; }
st_run() { # <store> <run dir> <class> <width or empty> <unit>...: ST_X = the run's xargs, the leader of its group
  local s="$1" r="$2" c="$3" w="$4"
  shift 4
  mkdir -p "$r/k" "$r/go" "$r/up" "$r/sig" "$r/done" || return 1
  printf '%s\n' "$@" > "$r/list"; : > "$r/err"
  set -m
  ( export AI_DLC_VERDICT_STORE="$s" AI_DLC_SLOT_CLASS="$c"; unset PREPUSH_POOL_DEPTH
    trap - EXIT
    [ "${ST_GATE:-}" != "$r" ] || st_gated "$r"
    fx_inproc "$SLOT_LIB_PATH"; slot_init seed 2>> "$r/err" || exit 97
    fx_inproc "$SLOT_LIB_PATH"; w="$(slot_width "$w")"
    fx_inproc "$SLOT_LIB_PATH"; st_fd9 <(slot_feed "$r/k" "$r/k/.stop" --width "$w" < "$r/list" 2>> "$r/err")
    exec xargs -P "$w" -I{} bash "$ST_UNIT" "$r" {} <&9 9<&- > "$r/out" 2>&1 ) &
  ST_X=$!
  set +m
  ST_LIVE="$ST_LIVE $ST_X"
  printf '%s\n' "$ST_X" > "$r/k/.xp"
}
# st_gated <run dir>: from here on every `sleep` of the calling shell, which in the library is the pause between two looks,
# writes its length to <run dir>/naps and lasts until the cell creates go/<k>, <k> being its number, or go/all. nap/<k> says
# it has begun, so the cell decides when each look happens. SECONDS becomes a plain variable that grows by the lengths asked
# for, so no time that passes reaches the library; looks/ps gets a line for each `ps` over more than one process. st_run does this for a run whose directory is ST_GATE.
st_gated() {
  ST_GR="$1"; ST_GK=0; ST_GQ=0
  unset SECONDS; SECONDS=0
  mkdir -p "$1/nap" "$1/go"
  ps() { case " $* " in *' -ax '*|*[0-9],[0-9]*) echo ps >> "$ST_GR/ps" ;; esac; command ps "$@"; }
  sleep() {
    ST_GK=$((ST_GK + 1)); printf '%s\n' "$1" >> "$ST_GR/naps"; : > "$ST_GR/nap/$ST_GK"
    until [ -e "$ST_GR/go/$ST_GK" ]; do command sleep 0.1; [ ! -e "$ST_GR/go/all" ] || break; done
    case "$1" in 0.25) ST_GQ=$((ST_GQ + 1)) ;; *) ST_GQ=$((ST_GQ + 4 * $1)) ;; esac
    SECONDS=$((ST_GQ / 4))
  }
}
# st_waiter <store> <run dir> [ln]: ST_W = a shell that takes one slot as a session run, each of its looks gated. `got` names
# the slot it was given; go/free ends it. With `ln` its first link, the moment after it judged itself next, waits for go/ln.
st_waiter() {
  local s="$1" r="$2" l="${3:-}"
  mkdir -p "$r"
  set -m
  ( export AI_DLC_VERDICT_STORE="$s"; unset PREPUSH_POOL_DEPTH
    trap - EXIT
    st_gated "$r"
    [ -z "$l" ] || ln() { : > "$ST_GR/at-ln"; until [ -e "$ST_GR/go/ln" ]; do command sleep 0.1; done; command ln "$@"; }
    fx_inproc "$SLOT_LIB_PATH"; slot_init seed || exit 97
    fx_inproc "$SLOT_LIB_PATH"; slot_take_one "${r##*/}"
    printf '%s\n' "$SP_ONE" > "$r/got.new"; mv -f "$r/got.new" "$r/got"
    until [ -e "$r/go/free" ]; do command sleep 0.1; done
    fx_inproc "$SLOT_LIB_PATH"; slot_free_one ) 2> "$r/err" &
  ST_W=$!
  set +m
  ST_LIVE="$ST_LIVE $ST_W"
}
st_napped() { [ -e "$1/nap/$2" ] || [ -e "$1/got" ]; } # <run dir> <k>: pause <k> has begun, or the waiter was given a slot
st_step() { local r="$1" k; shift; for k in "$@"; do : > "$r/go/$k"; st_until st_napped "$r" "$((k + 1))"; done; } # ends pauses <k>..., each up to the next
st_naps() { tr '\n' ' ' < "$1/naps"; } # <run dir>: the lengths asked for, in order
# The next three make a waiting run report edits of its policy, one after another: each is read in a later pass of the
# feeder's loop than the one before, so after <n> of them the feeder has looked at the pool at least <n> times. A run with
# nothing left to start reads no policy, so <done file> ends the wait too.
st_reported() { st_has "$1" "ceiling $2" || [ -e "$3" ]; } # <err> <ceiling> <done file>
st_looks() { # <store> <run dir> <n> <done file> <policy line>...
  local s="$1" r="$2" n="$3" d="$4" i=0
  shift 4
  while [ "$i" -lt "$n" ]; do i=$((i + 1)); st_policy "$s" "ceiling $((40 + i))" "$@"; st_until st_reported "$r/err" "$((40 + i))" "$d"; done
}
# THE TUNER'S CELLS. st_box makes the calling subshell a box of its own: its processors, its id, its clock (an epoch of today's
# size, moved only by the cell), what the timed loop prints and what its processors did. sp_loop and sp_ticks are the two functions of
# the library a cell replaces, so the shipped code reads and judges every line. ST_FREE is how many processors, in tenths, the box
# leaves unused from here on; empty, the box has nothing that tells, and the loop decides alone.
ST_WAITED='0.250 0.150 0.010'; ST_CLEAR='0.163 0.150 0.010' # 90 ms and 3 ms over the loop's own time
st_box() { # <processors> <reading>
  ST_CPUS="$1"; ST_SAY="$2"; ST_LOOPS=0
  unset SECONDS; SECONDS=0
  ST_FREE=""; ST_TI=4294960000; ST_TA=4294850000 # both counters wrap on the way
  sp_ticks() { # 30 seconds at 100 ticks a second for each processor since the last call
    [ -n "$ST_FREE" ] || return 1
    ST_TI=$(((ST_TI + ST_FREE * 300) % 4294967296)); ST_TA=$(((ST_TA + ST_CPUS * 3000) % 4294967296))
    SP_TI="$ST_TI"; SP_TA="$ST_TA"
  }
  date() { case "$*" in +%s) echo $((1700000000 + 86400 * ${ST_DAY:-0})) ;; *) command date "$@" ;; esac; }
  getconf() { [ -n "$ST_CPUS" ] && echo "$ST_CPUS"; }
  ioreg() { printf '  | "IOPlatformUUID" = "%s"\n' "${ST_ID:-BOX-1}"; }
  sp_loop() {
    local v="$ST_SAY"
    ST_LOOPS=$((ST_LOOPS + 1))
    case "$v" in
      w) v="$ST_WAITED" ;; c) v="$ST_CLEAR" ;;
    esac
    printf '%s\n' "$v" > "$1"
  }
}
st_on() { local s="$1"; st_policy "$@"; rm -f "$s/slot-pool/tune-off"; mkdir -p "$s/slot-pool/slots" "$s/slot-pool/wait"; } # <store> <policy line>...: a policy that is tuned
st_from() { local s="$1" n="$2"; shift 2; st_on "$s" 'total 77' ${1+"$@"} "$ST_CLASSES"; printf 'total %s 0\n' "$n" > "$s/slot-pool/auto"; } # <store> <total> [<policy line>...]: a pool some tuner left at that total
st_first_tick() { : >> "$AI_DLC_VERDICT_STORE/slot-pool/tick.$(($(date +%s) / 30))"; } # after st_box: another run has taken the interval the cell begins in. Appended to: a tick a run of the cell left is the same file as its `auto`
# Another run's slot and its wait file. The pid is the fixture's own shell, which lives as long as the cell does.
st_held() { printf '%s %s x - -\n%s.x\ntune\n' "$$" "$3" "$$" > "$1/slot-pool/slots/$2"; } # <store> <slot> <class>
st_waits() { printf '%s\n%s.x\ntune\n' - "$$" > "$1/slot-pool/wait/$2.$$"; } # <store> <class>
# st_tune <store> <processors> <width> <step>...: ONE run of the shipped loop on that box, slot_init and then slot_feed at that
# width over the units of ST_LIST, which never end by themselves (a width of `one`: slot_take_one and slot_free_one; `units`: no
# width named, the launch width for that list). ST_DAY=<n> puts the run n days later. The loop's own pause is where the steps are
# taken, so one call goes through all of them and ends with the last: no cell can wait for a state that does not come. A step is
#   <reading>[x<n>]  n intervals of 30 s with that reading; prints the total in force after each
#   !<commands>      runs them, then lets the loop look once more in the same interval
#   =<commands>      runs them at once        e  prints the slots in force
# <store>.k/ps gets a line for each `ps` over the pool. After a lowering the run's newest units end before the next step, unless ST_KEEP is set.
# A shell that dies on the way (a signal, a fork the system refuses) ends without a word of its own, so its status and the last
# lines of its stderr are printed for it: a red then names what ended the run.
st_tune() {
  st_tune_run "$@"; set -- "$1" "$?"
  [ "$2" = 0 ] || printf 'the shell of this run died: status %s, stderr: %s' "$2" "$(grep -v '^ *slot pool: ' "$1.k/err" | tail -n 2)"
}
st_tune_run() (
  s="$1"; export AI_DLC_VERDICT_STORE="$s"; st_box "$2" c; ST_W="$3"; shift 3
  st_first_tick
  ST_STEPS=(); ST_I=0; ST_Q=0; ST_PR=""; ST_KEEP=""
  for r in "$@"; do
    n=1; case "$r" in [=!]*) ;; *x[0-9]*) n="${r##*x}"; r="${r%x*}" ;; esac
    while [ "$n" -gt 0 ]; do n=$((n - 1)); ST_STEPS[${#ST_STEPS[@]}]="$r"; done
  done
  sleep() {
    local r u k
    if [ -z "$ST_KEEP" ] && [ -n "$SP_KD" ] && [ "$SP_MYN" -gt "$SP_E" ]; then
      ST_Q=$((ST_Q + 1)); [ "$ST_Q" -le 9 ] || { printf 'units that ended keep their slots' >&3; exit 0; }
      k="$SP_E"; for u in $SP_MY; do k=$((k - 1)); [ "$k" -ge 0 ] || : > "$SP_KD/${SP_UU[$u]}.k"; done
      return 0
    fi
    ST_Q=0
    [ -z "$ST_PR" ] || printf '%s ' "${SP_TT:-}" >&3
    ST_PR=""
    while [ "$ST_I" -lt "${#ST_STEPS[@]}" ]; do
      r="${ST_STEPS[$ST_I]}"; ST_I=$((ST_I + 1))
      case "$r" in
        e) printf '%s ' "$SP_E" >&3 ;;
        =*) eval "${r#=}" >&3 ;;
        '!'*) eval "${r#!}" >&3; return 0 ;;
        *) ST_SAY="$r"; SECONDS=$((SECONDS + 30)); ST_PR=1; return 0 ;;
      esac
    done
    exit 0
  }
  mkdir -p "$s.k"; exec 3>&1 > /dev/null 2> "$s.k/err"; rm -f "$s.k"/*.k; ST_PSF="$s.k/ps"; : > "$ST_PSF"
  ps() { case " $* " in *' -ax '*) echo ps >> "$ST_PSF" ;; esac; command ps "$@"; }
  fx_inproc "$SLOT_LIB_PATH"; slot_init seed || { printf 'no pool' >&3; exit 0; }
  [ "$ST_W" != units ] || { fx_inproc "$SLOT_LIB_PATH"; ST_W="$(slot_width "" "$(grep -c . "$ST_LIST")")"; }
  if [ "$ST_W" = one ]; then fx_inproc "$SLOT_LIB_PATH"; slot_take_one u; printf 'took %s' "$SP_ONE" >&3; fx_inproc "$SLOT_LIB_PATH"; slot_free_one
  else fx_inproc "$SLOT_LIB_PATH"; slot_feed "$s.k" "$s.k/.stop" --width "$ST_W" < "$ST_LIST"; printf 'the loop ended' >&3; fi
)
# A step of st_tune: the run's oldest unit whose pid the loop has seen ends in the pause that follows, and every other one is given a pid.
st_ends() {
  local n o=""
  for n in $SP_MY; do
    if [ -z "$o" ] && [ -n "${SP_UW[$n]}" ]; then o="$n"; : > "$SP_KD/${SP_UU[$n]}.k"; else echo "$$" > "$SP_KD/${SP_UU[$n]}.k"; fi
  done
}
st_lib() { fx_inproc "$SLOT_LIB_PATH"; "$@"; } # <function of the library> <args>: one counted pass
# The tuner's log lines less the time: st_moves the steps, less the unused processors too, st_reads every reading as it stands.
st_moves() { sed -nE -e 's/^[0-9]+ (UP|DOWN) (.*) [^ ]+$/\1 \2/p' -e 's/^[0-9]+ (RESET) /\1 /p' "$1/slot-pool/log" | tr '\n' ';'; } # <store>
st_reads() { sed -nE 's/^[0-9]+ (UP|DOWN|STAY) /\1 /p' "$1/slot-pool/log" | tr '\n' ';'; } # <store>
st_go() { local r="$1" u; shift; for u in "$@"; do : > "$r/go/$u"; done; }
st_field() { local a; { read -r -a a < "$1/slot-pool/slots/$2"; } 2>/dev/null; printf '%s' "${a[$3]:-}"; } # <store> <slot> <index>
st_end() { # <xargs pid>...: waits for each run; ST_RC the last one's exit
  local x p l=""
  for x in "$@"; do wait "$x"; ST_RC=$?; done
  for p in $ST_LIVE; do case " $* " in *" $p "*) ;; *) l="$l $p" ;; esac; done
  ST_LIVE="$l"
}
st_reap_runs() { local p; for p in $ST_LIVE; do kill -KILL -- "-$p" 2>/dev/null; done; ST_LIVE=""; } # EXIT trap: runs never waited for
ST_LIVE=""
