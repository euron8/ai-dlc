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
st_policy() { # <store> <policy line>...: replaced by a rename, as `set` does
  local s="$1"; shift
  mkdir -p "$s/slot-pool" && printf '%s\n' "$@" > "$s/slot-pool/p.new" && mv -f "$s/slot-pool/p.new" "$s/slot-pool/policy"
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
