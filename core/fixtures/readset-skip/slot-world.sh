#!/usr/bin/env bash
# slot-world.sh -- drives the read-set deriver's TRACE-WINDOW SLOT (BL-584) in a stub-stream world.
#
# Usage: slot-world.sh <deriver> <hook> [scenario ...]
#   <deriver>  a copy of core/scripts/derive-fixture-readsets.sh (the shipped one)
#   <hook>     the pre-push hook whose READSET_LOCK span the world's runner carries
#   scenario   any of: order nested stalemark foreign stale beat plain file stray noparent rebreak oldempty
#              (default: all)
# Prints one `PASS <scenario>` or `FAIL <scenario>: <why>` line per scenario.
# Exit:  0 = every scenario passed, 1 = one did not, 9 = the world could not be built (not a verdict).
#
# core/fixtures/readset-skip's `slot` unit runs it against the shipped deriver, and BL-584 names it as the evidence that drives the slot (that entry's receipt is manual).
# It DRIVES the deriver; it never greps its text.
#
# NO REAL `log stream`, AND NO CLOCK. The deriver's one LOG_BIN line is pointed at a stub that tails a
# feed file, and a stub sandbox-exec appends the report lines a profile would. Every property is read
# off an ORDERING RECORD (the fixtures write `a-in`, `b-waited`, `a-out`, `b-in`, `b-out`; the stream stub
# writes `<t>-stream-up` and `<t>-stream-down`, see it below) or off a line the deriver must PRINT; the
# only waits are bounded polls that exist so a regressed deriver cannot hang the caller, and their bound
# is never the thing measured.
#
# THE WORLD: one repo whose runner carries the hook's READSET_LOCK span and the FXROOT line, with two
# fixtures. `fa`, traced by deriver A, records `a-in`, then (in the scenarios that need a second
# deriver) starts deriver B on `fb` with a chosen READSET_SLOT_HOLDER, waits until B either prints
# `slot: waiting` (recorded as `b-waited`), stops its stream or exits, and records `a-out`. `fb` records
# `b-in` and `b-out`. The deriver takes the slot before its stream starts and releases it after the
# stream is stopped, so two windows in sequence read SEQ below, with A's stream-down before B's
# stream-up and each fixture inside its own stream; B's window nested inside A's reads with B's whole
# stream inside A's.
#   order      B a sibling (no marker): must wait                -> SEQ
#   nested     B inherits A's live marker: must NOT wait         -> B's stream inside A's, and B says nested
#   stalemark  B's marker names a DEAD pid on this slot: waits   -> SEQ
#   foreign    B's marker names a LIVE pid the slot's pid file does not: waits -> SEQ
#   stale      the slot is pre-held by a dead pid: A breaks it, says so, and never says waiting
#   beat       the slot is pre-held by a live pid: a waiting A prints a heartbeat (interval cut to 1 poll)
#   plain      the slot is pre-held by a live pid: a plain `--list --tracer sandbox` run does not wait
# FAIL-OPEN: a slot that cannot be taken prints ONE `slot: UNSLOTTED -- <slot> <reason>` line, never waits,
# and runs its window unslotted:
#   file       an old regular FILE at the slot path                     -> "exists and is not a directory"
#   stray      an old slot dir holding a stray file (rmdir fails)       -> "is a stale directory that rmdir ..."
#   noparent   the slot's parent directory does not exist               -> "cannot be created (its parent ..."
#   rebreak    a dead holder's pid file in an unwritable dir: it breaks again every poll, so the breaks are
#              bounded (-> "was broken 5 times ...") and a sleep separates each one from the next
#   oldempty   CONTROL: an old EMPTY slot dir with no pid file is broken once and acquired, as before
# THE WORLD'S OWN PROCESSES ARE REAPED BY PROCESS GROUP, NEVER BY PID OR PATTERN. Every deriver A starts in
# a group of its own (job control around its launch), and that group is recorded. A kill takes the whole
# group: the deriver, its stub stream and that stream's `tail -f`, the fixture, and any deriver B the fixture
# started. Killed by pid alone, the deriver dies and its stream stub, whose TERM trap never runs, keeps a
# `tail -f` alive under init forever -- measured: slot-world's own `stub/logstream` processes found live up
# to 15 hours after the run that started them.
#   hold       SEED: fa holds inside its stream until the world kills it, so a live stream is killed -- the
#              state that leaked. PASS means the stream and the fixture were both up when the kill landed.
#   reaped     NOT A SCENARIO: printed after every run, over every group the run recorded. PASS requires at
#              least one recorded group (a world that started nothing cannot read clean) and no live member
#              of any of them.
# THE GROUP RECORD IS THE CALLER'S TOO (BL-875). Every group this world starts -- each deriver A AND the live-pid
# control -- RECORDS ITSELF. The launched child's first act appends its own pid (its pgid under job control) to
# $SW_GROUPS; deriver A then writes it to an independent pid file, exits unless the world that forked it is alive, and
# only then writes a `.checked` sentinel and starts its work. A child that is a process (the control, a CLI twin) is a
# `bash -c` that reads its pid from `$$`. A child that is a subshell (deriver A in process) has the caller's `$$`, so a
# `bash -c` it runs reads the subshell's pid from `$PPID`. Deriver A, in either form, is given the world's pid as WPID: a
# CLI twin's parent is the `$( )` its scenario runs in, not the world. The control is forked by the world itself and
# reads it from `$PPID`. This world appends nothing for a child, so each group has exactly one record line, and the world waits on each
# child's sentinel before it goes on. The caller names the record (outside the world, which a clean exit deletes) and
# reaps every group in it after this world returns, however it ended: the EXIT trap below never runs on a SIGKILL, and
# the groups are not this shell's group, so a KILL of this world alone leaves every one of them alive. Run standalone,
# the record is $W/pgids.
# THE CELL TAG (BL-879). The only derivers this world starts as programs are the CLI twins (see SW_TWIN below). With
# SW_CELL set, the twin of scenario <s> is started as FXCELL=<SW_CELL>.<s>, a `cli` cell of the caller's cells.decl.
# The tag is exported by the exec'd `bash -c` after its own start has logged, so the wrapper does not carry it. Run
# standalone (SW_CELL unset) the tag is empty.
# NO FORK-TO-RECORD WINDOW REMAINS, BY ORDER, in either form: a child records itself BEFORE it checks its world, and a caller that kills
# this world `wait`s on it before reading the record. A child whose check found the world alive (or killed and not yet
# waited on, which reads the same) has therefore already written its line when the caller reads the record; a child
# whose check comes later finds the world gone, has started nothing, and exits. What remains is outside the record: a
# reuse of the dead world's pid inside that one check, and a KILL of the CALLER itself, which reaps nothing.
set -uo pipefail

[ $# -ge 2 ] || { echo "usage: slot-world.sh <deriver> <hook> [scenario ...]" >&2; exit 9; }
DV_IN="$1"; HK_IN="$2"; shift 2
[ -f "$DV_IN" ] && [ -f "$HK_IN" ] || { echo "slot-world: cannot read $DV_IN or $HK_IN" >&2; exit 9; }
DV_IN="$(cd "$(dirname "$DV_IN")" && pwd -P)/$(basename "$DV_IN")"
HK_IN="$(cd "$(dirname "$HK_IN")" && pwd -P)/$(basename "$HK_IN")"
SCEN="$*"; [ -n "$SCEN" ] || SCEN="order nested stalemark foreign stale beat plain file stray noparent rebreak oldempty hold"

W="$(mktemp -d "${TMPDIR:-/tmp}/slot-world.XXXXXX")" || exit 9
W="$(cd "$W" && pwd -P)"
# This world's own pid, for deriver A's liveness check: `$$` is the caller's when the world runs in process.
WPID="$(exec bash -c 'echo $PPID' </dev/null)"
LIVE=""
SW_GROUPS="${SW_GROUPS:-$W/pgids}"
: >> "$SW_GROUPS" || { echo "slot-world: cannot write the group record $SW_GROUPS" >&2; exit 9; }
# kill_tree <pgid>: the whole group, never the leader by its pid: bash collects a child the moment it ends, and its number is free from then on.
kill_tree() { kill -KILL -- "-$1" 2>/dev/null; return 0; }
# Every group this world started, so the exit path can reap them however the run ended.
cleanup() {
  local g
  [ -n "$LIVE" ] && kill_tree "$LIVE"
  [ -f "$SW_GROUPS" ] && while IFS= read -r g; do kill -KILL -- "-$g" 2>/dev/null; done < "$SW_GROUPS"
  [ -n "${SW_KEEP:-}" ] || rm -rf "$W"
}
trap cleanup EXIT

# THE STUB STREAM'S DELIVERY is the STUB_STREAM span of readset-skip/run.sh (its comment says why each poll
# then ends on its first iteration). run.sh exports STUB_STREAM_LIB; run standalone, this world extracts the
# span from its sibling run.sh itself.
if [ -z "${STUB_STREAM_LIB:-}" ] || [ ! -r "$STUB_STREAM_LIB" ]; then
  STUB_STREAM_LIB="$W/stub-stream.sh"
  sed -n '/^# STUB_STREAM_BEGIN$/,/^# STUB_STREAM_END$/p' "$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/run.sh" > "$STUB_STREAM_LIB" 2>/dev/null
fi
export STUB_STREAM_LIB
grep -q '^ss_wait() ' "$STUB_STREAM_LIB" 2>/dev/null || { echo "slot-world: no STUB_STREAM span in $STUB_STREAM_LIB" >&2; exit 9; }
# THE IN-PROCESS DRIVE (BL-878 item 7): deriver A of every scenario runs through inproc_run from lib/inproc.sh, in a
# backgrounded subshell that leads a process group of its own, so this world kills and reaps it by that group exactly as
# it does a process. The deriver's `$$`, the slot's holder, is then the caller's pid: live for the whole window, and never
# deriver B's, whose `$$` is fa's run.sh, so the two keep the distinct identities the slot separates.
SW_LIBDIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../lib" 2>/dev/null && pwd)"
[ -r "$SW_LIBDIR/inproc.sh" ] || { echo "slot-world: no lib/inproc.sh beside this fixture ($SW_LIBDIR)" >&2; exit 9; }
export SW_LIBDIR
. "$SW_LIBDIR/inproc.sh" || { echo "slot-world: cannot source $SW_LIBDIR/inproc.sh" >&2; exit 9; }

# THE STUBS. sandbox-exec strips `-D FXTAG=<tag>` and `-f <profile>`, delivers one tagged report line per
# absolute-path argument (the sentinel and end-marker reads) through the STUB_STREAM span, and execs the command.
ST="$W/stub"; mkdir -p "$ST" "$W/beatbin" || exit 9
cat > "$ST/sandbox-exec" <<'STUB'
#!/bin/bash
. "$STUB_STREAM_LIB"
tag=""
[ "${1:-}" = -D ] && { tag="${2#FXTAG=}"; shift 2; }
[ "${1:-}" = -f ] && shift 2
for a in "$@"; do case "$a" in /*) ss_wait "$a"; ss_emit "$(printf 'x Sandbox: cat(1) allow file-read-data %s\nFXTAG=%s;' "$a" "$tag")" ;; esac; done
# NOT `exec`: the deriver's profile probe runs `true`, and under hermetic-run's PATH there is no `true`
# binary for exec to find -- run as a command, bash takes its builtin.
"$@"
STUB
# The stream stub records `<t>-stream-up` when it starts and `<t>-stream-down` when the deriver stops it,
# from its TERM trap, so the order record also places every window's stream: <t> is the fixture tag with
# its leading `f` dropped (`fa` -> a), `p` for an untagged plain-mode stream, and the liveness probe's
# stream is not recorded. The deriver kills it and then `wait`s on it, so the down line is on disk before
# the deriver's next statement. ONE FORCED INTERLEAVING, so the early-release order is not a race: in a pair
# scenario, a stream of A's stopped while the slot's pid file no longer names A's holder pid (SW_AHOLD, which the
# in-process launch exports as its `$$`; its deriver, `$PPID`, for a CLI twin) after B has recorded `b-waited`, holds
# its down line until another stream has come up (bounded polls).
# The shipped deriver releases after the stop, so its pid file names A at every stop and the hold never runs.
cat > "$ST/logstream" <<'STUB'
#!/bin/bash
t=""
for a in "$@"; do case "$a" in *FXTAG=*) t="${a#*FXTAG=}"; t="${t%%;*}" ;; esac; done
. "$STUB_STREAM_LIB"
case "$t" in
  __liveness__) ss_register live; exec tail -f /dev/null ;;
  '') t=p ;;
  f*) t="${t#f}" ;;
esac
echo "$t-stream-up" >> "$SW_ORDER"
ss_register live
tail -f /dev/null &
tp=$!
down() {
  if [ -n "${SW_B_MODE:-}" ] && [ "$t" = a ] && grep -qx b-waited "$SW_ORDER"; then
    rp=""; { read -r rp _; } < "$AI_DLC_READSET_SLOT/pid" 2>/dev/null
    if [ "$rp" != "${SW_AHOLD:-$PPID}" ]; then
      n0="$(grep -c -e '-stream-up$' "$SW_ORDER")" || n0=0
      i=0
      while kill -0 "$PPID" 2>/dev/null; do
        n="$(grep -c -e '-stream-up$' "$SW_ORDER")" || n=0
        [ "$n" -gt "$n0" ] && break
        /bin/sleep 0.1
      done
    fi
  fi
  echo "$t-stream-down" >> "$SW_ORDER"
  kill "$tp" 2>/dev/null
  exit 0
}
trap down TERM INT
wait "$tp"
STUB
# The beat scenario's sleep counts its calls, so the world can wait for N wait-loop polls without a clock.
# With SW_SLEEP_MARK set it also writes `SW-SLEEP` to stdout, shared with the deriver's own stdout so the two interleave in program order, so the rebreak
# scenario can read off that output whether a sleep separates two consecutive stale breaks.
# With SW_SLEEP_CAP set, the call that brings the count to the cap BLOCKS until the world kills it, so the
# waiter makes exactly that many polls whatever the load, and the world reads the count, not a clock.
cat > "$W/beatbin/sleep" <<'STUB'
#!/bin/bash
echo x >> "$SW_SLEEPS"
[ -n "${SW_SLEEP_MARK:-}" ] && echo SW-SLEEP
if [ -n "${SW_SLEEP_CAP:-}" ]; then
  n="$(grep -c . "$SW_SLEEPS")" || n=0
  [ "$n" -ge "$SW_SLEEP_CAP" ] && exec tail -f /dev/null
fi
# With SW_SLEEP_MARK set (rebreak) a sleep taken once the deriver has printed `slot: waiting` BLOCKS: the world
# kills a waiter on that line, and how many wait polls slept before the kill landed followed scheduling.
if [ -n "${SW_SLEEP_MARK:-}" ] && [ -n "${SW_AOUT:-}" ] && grep -q 'slot: waiting' "$SW_AOUT" 2>/dev/null; then
  : > "$SW_AOUT.blocked"
  exec tail -f /dev/null
fi
# The same for an unbounded breaker (a deriver with no break bound): the sleep after its 20th `slot: broke` line
# BLOCKS, so it takes exactly 20 sleeps before failopen's kill, never 19 or 20 by how the kill raced the next one.
if [ -n "${SW_SLEEP_MARK:-}" ] && [ -n "${SW_AOUT:-}" ]; then
  nb="$(grep -c 'slot: broke' "$SW_AOUT" 2>/dev/null)" || nb=0
  [ "$nb" -ge 20 ] && { : > "$SW_AOUT.blocked"; exec tail -f /dev/null; }
fi
exec /bin/sleep "$@"
STUB
chmod +x "$ST/sandbox-exec" "$ST/logstream" "$W/beatbin/sleep" || exit 9

R="$W/repo"
mkdir -p "$R/.githooks" "$R/core/scripts" "$R/core/fixtures/fa" "$R/core/fixtures/fb" || exit 9
{ printf '#!/bin/bash\nFXROOT="core/fixtures/"\nfor d in "$FXROOT"*/; do :; done\n'
  sed -n '/^# READSET_LOCK_BEGIN$/,/^# READSET_LOCK_END$/p' "$HK_IN"; } > "$R/.githooks/pre-push"
grep -q '^readset_lock_stale() ' "$R/.githooks/pre-push" \
  || { echo "slot-world: $HK_IN carries no READSET_LOCK span with readset_lock_stale -- nothing to source" >&2; exit 9; }
sed "s|^LOG_BIN=/usr/bin/log\$|LOG_BIN=\"$ST/logstream\"|" "$DV_IN" > "$R/core/scripts/derive-fixture-readsets.sh"
cmp -s "$DV_IN" "$R/core/scripts/derive-fixture-readsets.sh" \
  && { echo "slot-world: the LOG_BIN line is gone from $DV_IN, so the stream cannot be stubbed" >&2; exit 9; }
sed 's/^RS_SLOT_BEAT=100$/RS_SLOT_BEAT=1/' "$R/core/scripts/derive-fixture-readsets.sh" > "$W/deriver.beat.sh"
cmp -s "$R/core/scripts/derive-fixture-readsets.sh" "$W/deriver.beat.sh" \
  && { echo "slot-world: no 'RS_SLOT_BEAT=100' line in $DV_IN, so the heartbeat interval cannot be cut" >&2; exit 9; }
cat > "$R/core/fixtures/fa/run.sh" <<'FX'
#!/bin/bash
O="$SW_ORDER"; echo a-in >> "$O"
if [ -n "${SW_HOLD:-}" ]; then
  # The live-pid control's pid, written by the FIXTURE from its env and not from the world's group record, so a
  # caller can census that control even when the record lost it.
  echo "$SW_LIVEPID" > "$O.live"
  echo a-hold >> "$O"
  # A HANG TARGET WITH NO CLOCK (BL-868): it never exits on its own; the world's group kill ends it.
  tail -f /dev/null </dev/null
fi
if [ -n "${SW_B_MODE:-}" ]; then
  case "$SW_B_MODE" in
    sibling)   m="" ;;
    nested)    m="${READSET_SLOT_HOLDER:-}" ;;
    stalemark) m="$SW_DEADPID:$AI_DLC_READSET_SLOT" ;;
    foreign)   m="$SW_LIVEPID:$AI_DLC_READSET_SLOT" ;;
  esac
  ( cd "$SW_R" && export READSET_SLOT_HOLDER="$m" STUB_FEED="$SW_FEEDB" AI_DLC_READSET_TRACE_ROOT="$SW_TRB" \
      && . "$SW_LIBDIR/inproc.sh" && inproc_run core/scripts/derive-fixture-readsets.sh rs_main --list fb --tracer sandbox --in-pool "$SW_IPB" ) > "$SW_BOUT" 2>&1 </dev/null &
  echo "$!" > "$SW_BPID"
  while :; do
    grep -q 'slot: waiting' "$SW_BOUT" 2>/dev/null && { echo b-waited >> "$O"; break; }
    grep -qx b-stream-down "$O" && break
    bp="$(cat "$SW_BPID" 2>/dev/null)"; case $'\n'"$(jobs -pr)"$'\n' in *$'\n'"$bp"$'\n'*) ;; *) break ;; esac
    /bin/sleep 0.1
  done
fi
echo a-out >> "$O"
FX
printf '#!/bin/bash\necho b-in >> "$SW_ORDER"\necho b-out >> "$SW_ORDER"\n' > "$R/core/fixtures/fb/run.sh"
( cd "$R" && git init -q . && git add -A && git -c user.email=s@w -c user.name=s commit -qm slot-world ) >/dev/null 2>&1 || exit 9

# The live-pid control never exits on its own (BL-868): a `sleep 600` would read dead in a world slower than its timer.
# It leads a group of its own (job control around this one launch) and records itself like every deriver A, so a
# caller can reap it by group after a KILL of this world, and the reaped line reads it. The world goes on only once
# its sentinel is written (or it is gone), so its record line precedes deriver A's.
set -m
bash -c 'echo $$ >> "$1"; kill -0 $PPID 2>/dev/null || exit 0; : > "$2"; exec tail -f /dev/null' sw-live "$SW_GROUPS" "$W/live.checked" </dev/null >/dev/null 2>&1 &
LIVE=$!
set +m
while [ ! -e "$W/live.checked" ] && kill -0 "$LIVE" 2>/dev/null; do /bin/sleep 0.1; done
# reap_b below asks a group for its members: a pgrep that cannot list this one would read every deriver B as ended.
[ "$(pgrep -g "$LIVE" 2>/dev/null)" = "$LIVE" ] || { echo "slot-world: pgrep does not list the live control $LIVE in its own group" >&2; exit 9; }
( : ) & DEAD=$!; wait "$DEAD"
kill -0 "$DEAD" 2>/dev/null && { echo "slot-world: the dead-pid control $DEAD is alive" >&2; exit 9; }

# wait_for <pid> <file> <ERE> -- poll until <file> matches or <pid> exits; bounded, never measured.
wait_for() {
  while :; do
    grep -Eq "$3" "$2" 2>/dev/null && return 0
    kill -0 "$1" 2>/dev/null || { grep -Eq "$3" "$2" 2>/dev/null; return; }
    /bin/sleep 0.1
  done
}
# reap <pid> -- wait for a deriver A, a child of this shell, to finish on its own (no count of polls: a deriver still
# working is not a leak at any load). Nothing is killed here: a member it left behind is in its group, which the reaped line reads.
reap() {
  wait "$1" 2>/dev/null
  echo "$?" > "${SD:-$W}/rc.last"
  return 0
}
# reap_b <pid> -- the same for deriver B, which is fa's child: it is still B for as long as it is a member of deriver A's group.
reap_b() {
  while case $'\n'"$(pgrep -g "$APID" 2>/dev/null)"$'\n' in *$'\n'"$1"$'\n'*) true ;; *) false ;; esac; do /bin/sleep 0.1; done
}

rc=0
pass() { echo "PASS $1"; }
fail() { echo "FAIL $1: $2"; rc=1; }

# run_a <scenario> <dir> <deriver> <B mode> <mode args...> -- starts deriver A in the background; sets APID.
# JOB CONTROL FOR THE ONE LAUNCH, in either form: deriver A leads a process group of its own, whose id is its pid. It
# records that pid itself, in the group record and in $d/apid, before it checks its world is alive.
run_a() {
  local s="$1" d="$2" dv="$3" bm="$4"; shift 4
  mkdir -p "$d" || exit 9
  : > "$d/order"; : > "$d/feedA"; : > "$d/feedB"; : > "$d/bout"; : > "$d/sleeps"
  cp "$dv" "$R/core/scripts/derive-fixture-readsets.sh" || exit 9
  local P="$ST:$PATH" M="" H="" C=""
  case "$s" in beat) P="$W/beatbin:$P"; C=3 ;; rebreak) P="$W/beatbin:$P"; M=1 ;; hold) H=1 ;; esac
  if [ -n "${A_IP:-}" ]; then
    set -m
    ( bash -c 'echo $PPID >> "$1"; echo $PPID > "$2"; kill -0 "$3" 2>/dev/null && : > "$2.checked"' sw-rec "$SW_GROUPS" "$d/apid" "$WPID"
      [ -e "$d/apid.checked" ] || exit 0
      cd "$R" && unset READSET_SLOT_HOLDER && export SW_AHOLD="$$" && export PATH="$P" STUB_FEED="$d/feedA" \
        AI_DLC_READSET_TRACE_ROOT="$d/trA" SW_ORDER="$d/order" SW_B_MODE="$bm" SW_R="$R" SW_FEEDB="$d/feedB" \
        SW_TRB="$d/trB" SW_IPB="$d/ipB" SW_BOUT="$d/bout" SW_BPID="$d/bpid" SW_DEADPID="$DEAD" SW_LIVEPID="$LIVE" \
        SW_SLEEPS="$d/sleeps" SW_SLEEP_MARK="$M" SW_SLEEP_CAP="$C" SW_AOUT="$d/aout" SW_HOLD="$H" AI_DLC_READSET_SLOT="${SW_SLOT_AT:-$d/slot}" \
      && inproc_run core/scripts/derive-fixture-readsets.sh rs_main "$@" ) > "$d/aout" 2> "$d/aerr" </dev/null &
    APID=$!
    set +m
  else
    set -m
    ( cd "$R" && exec env -u READSET_SLOT_HOLDER PATH="$P" STUB_FEED="$d/feedA" \
        AI_DLC_READSET_TRACE_ROOT="$d/trA" SW_ORDER="$d/order" SW_B_MODE="$bm" SW_R="$R" SW_FEEDB="$d/feedB" \
        SW_TRB="$d/trB" SW_IPB="$d/ipB" SW_BOUT="$d/bout" SW_BPID="$d/bpid" SW_DEADPID="$DEAD" SW_LIVEPID="$LIVE" \
        SW_SLEEPS="$d/sleeps" SW_SLEEP_MARK="$M" SW_SLEEP_CAP="$C" SW_AOUT="$d/aout" SW_HOLD="$H" AI_DLC_READSET_SLOT="${SW_SLOT_AT:-$d/slot}" \
        SW_REC="$SW_GROUPS" SW_APID="$d/apid" SW_WPID="$WPID" SW_CELLA="${SW_CELL:+$SW_CELL.$s}" \
        bash -c 'echo $$ >> "$SW_REC"; echo $$ > "$SW_APID"; kill -0 "$SW_WPID" 2>/dev/null || exit 0; : > "$SW_APID.checked"; export FXCELL="$SW_CELLA"; exec bash "$@"' sw-deriver \
        core/scripts/derive-fixture-readsets.sh "$@" ) > "$d/aout" 2> "$d/aerr" </dev/null &
    APID=$!
    set +m
  fi
  # SW_FORK_GATE (the caller's slot-forkkill arm): the statement after the launch, in either form. Once the
  # child has recorded itself and passed its check, record that, and BLOCK in the builtin `wait` on the live control,
  # which never exits, so the caller's SIGKILL of this world lands here, with no record line written by this world.
  # The gate waits for A's fixture to reach `a-hold` first, so A's whole tree has started before the KILL, and the
  # number of programs A started does not depend on where in its startup the KILL landed.
  while [ ! -e "$d/apid.checked" ] && kill -0 "$APID" 2>/dev/null; do /bin/sleep 0.1; done
  if [ -n "${SW_FORK_GATE:-}" ]; then
    while ! grep -qx a-hold "$d/order" 2>/dev/null && kill -0 "$APID" 2>/dev/null; do /bin/sleep 0.1; done
    : > "$SW_FORK_GATE"; wait "$LIVE"
  fi
}
order_of() { tr '\n' ' ' < "$1/order" | sed 's/ $//'; }
# IN PROCESS ONLY: A has exited, and its holder pid (`$$`) is still live, so B can never break a slot A failed to
# release and would wait forever. A pid file still naming `$$` is that failure, read before B is waited on. A CLI
# deriver's pid dies with it, so there B breaks the slot and the read would race that break.
pair() { # <scenario> <B mode> <expected order>
  local s="$1" d="${SD:-$W/$1}" got bp rp
  run_a "$s" "$d" "$W/deriver.in.sh" "$2" --list fa --tracer sandbox --in-pool "$d/ipA"
  wait_for "$APID" "$d/aout" 'slot: (waiting|broke)|copying the tree' >/dev/null
  reap "$APID"
  if [ -n "${A_IP:-}" ]; then
    rp=""; { read -r rp _; } 2>/dev/null < "$d/slot/pid"
    if [ "$rp" = "$$" ]; then kill_tree "$APID"; fail "$s" "deriver A exited still holding the slot (pid file names $rp)"; return; fi
  fi
  bp="$(cat "$d/bpid" 2>/dev/null)"
  [ -n "$bp" ] && reap_b "$bp"
  got="$(order_of "$d")"
  if [ "$got" != "$3" ]; then fail "$s" "order '$got', expected '$3' -- A: $(cat "$d/aout" "$d/aerr" | grep -m1 'ERROR' | cut -c1-300) B: $(grep -m1 'slot:\|ERROR' "$d/bout" | cut -c1-100)"; return; fi
  case "$s" in
    nested) grep -q 'slot: nested inside holder' "$d/bout" || { fail "$s" "deriver B ran inside A's window without saying it was nested"; return; } ;;
  esac
  pass "$s"
}
cp "$R/core/scripts/derive-fixture-readsets.sh" "$W/deriver.in.sh" || exit 9
# failopen <scenario> <slot path> <reason text> -- a slot that cannot be taken: A must print ONE `slot: UNSLOTTED`
# line naming the slot and exactly this reason, never wait, and run its window unslotted. Bounded by the
# deriver exiting, by the line, or by 20 `broke` lines (a regressed loop that breaks forever), never a clock.
failopen() {
  local s="$1" sl="$2" why="$3" d="${SD:-$W/$1}" n
  run_a "$s" "$d" "$W/deriver.in.sh" "" --list fa --tracer sandbox --in-pool "$d/ipA"
  while kill -0 "$APID" 2>/dev/null; do
    grep -Eq 'slot: (UNSLOTTED|waiting)' "$d/aout" 2>/dev/null && break
    n="$(grep -c 'slot: broke' "$d/aout")" || n=0
    [ "$n" -ge 20 ] && break
    /bin/sleep 0.1
  done
  # A rebreak waiter (a deriver that never breaks) is killed only once its first wait sleep has BLOCKED, so the
  # number of sleeps it took is one whatever the load; an unbounded breaker that sleeps between breaks (nobound)
  # only once the sleep after its 20th break has BLOCKED, so it took twenty. An unbounded breaker that never
  # slept would have no sleep to block, so the wait is skipped for it rather than hung. Bounded; the bound reads
  # as the waiter's own exit.
  n="$(grep -c 'slot: broke' "$d/aout")" || n=0
  if [ "$s" = rebreak ] && { grep -q 'slot: waiting' "$d/aout" || { [ "$n" -ge 20 ] && [ -s "$d/sleeps" ]; }; }; then
    while [ ! -e "$d/aout.blocked" ] && kill -0 "$APID" 2>/dev/null; do /bin/sleep 0.1; done
  fi
  grep -q 'slot: UNSLOTTED' "$d/aout" || kill_tree "$APID"
  reap "$APID"
  if [ "$(grep -c 'slot: UNSLOTTED' "$d/aout")" = 1 ] && grep -qF "slot: UNSLOTTED -- $sl $why" "$d/aout" \
     && ! grep -q 'slot: waiting' "$d/aout" && [ "$(order_of "$d")" = 'a-stream-up a-in a-out a-stream-down' ]; then
    return 0
  fi
  fail "$s" "expected one 'slot: UNSLOTTED -- $sl $why', no wait, and fa run unslotted: order '$(order_of "$d")', $(grep 'slot:' "$d/aout" | sort | uniq -c | head -3 | tr '\n' ' ' | cut -c1-240)"
  return 1
}

# TWO WINDOWS IN SEQUENCE, as the deriver places them: A takes the slot before its stream starts and gives it up
# after the stream is stopped, so A's stream-down precedes B's stream-up, and each fixture runs inside its own stream.
SEQ='a-stream-up a-in b-waited a-out a-stream-down b-stream-up b-in b-out b-stream-down'

scen() { # <SD, A_IP and $s set by the caller>
  local d="${SD:-$W/$s}"
  case "$s" in
    order)     pair order sibling "$SEQ" ;;
    nested)    pair nested nested 'a-stream-up a-in b-stream-up b-in b-out b-stream-down a-out a-stream-down' ;;
    stalemark) pair stalemark stalemark "$SEQ" ;;
    foreign)   pair foreign foreign "$SEQ" ;;
    file)
      mkdir -p "$d" && printf 'junk\n' > "$d/slot" && touch -t 202001010000 "$d/slot" || exit 9
      failopen file "$d/slot" 'exists and is not a directory' && pass file ;;
    stray)
      mkdir -p "$d/slot" && : > "$d/slot/stray" && touch -t 202001010000 "$d/slot" || exit 9
      failopen stray "$d/slot" 'is a stale directory that rmdir could not remove' && pass stray ;;
    noparent)
      mkdir -p "$d" || exit 9
      SW_SLOT_AT="$d/missing/slot" failopen noparent "$d/missing/slot" "cannot be created (its parent $d/missing is missing or not writable)" && pass noparent ;;
    rebreak)
      # A stale pid file in a directory this user cannot write: neither `rm` nor `rmdir` can clear it, so
      # every poll breaks the same slot again. The breaks must be bounded and each must be followed by a
      # sleep before the next one (read off the stub sleep's `SW-SLEEP` lines in the deriver's own output).
      mkdir -p "$d/slot" && printf '%s %s\n' "$DEAD" "$(date +%s)" > "$d/slot/pid" && chmod 555 "$d/slot" || exit 9
      if failopen rebreak "$d/slot" 'was broken 5 times in this acquire and is still not free'; then
        if awk '/slot: broke/ { if (b) bad = 1; b = 1 } /^SW-SLEEP$/ { b = 0 } END { exit bad }' "$d/aout"; then pass rebreak
        else fail rebreak "two stale breaks with no sleep between them: the break path spins"; fi
      fi
      chmod 755 "$d/slot" ;;
    oldempty)
      # CONTROL for the fail-open arms: an old EMPTY slot directory with no pid file is stale and removable,
      # so A breaks it once and acquires it, exactly as before.
      mkdir -p "$d/slot" && touch -t 202001010000 "$d/slot" || exit 9
      run_a oldempty "$d" "$W/deriver.in.sh" "" --list fa --tracer sandbox --in-pool "$d/ipA"
      wait_for "$APID" "$d/aout" 'slot: (waiting|UNSLOTTED)|^  fa ' >/dev/null
      grep -Eq 'slot: (waiting|UNSLOTTED)' "$d/aout" && kill_tree "$APID"
      reap "$APID"
      if [ "$(grep -c 'slot: broke a stale slot' "$d/aout")" = 1 ] && ! grep -Eq 'slot: (waiting|UNSLOTTED)' "$d/aout" \
         && [ "$(order_of "$d")" = 'a-stream-up a-in a-out a-stream-down' ] && [ ! -e "$d/slot" ]; then pass oldempty
      else fail oldempty "an old empty slot dir must be broken once and acquired: order '$(order_of "$d")', $(grep 'slot:' "$d/aout" | head -2 | tr '\n' ' ' | cut -c1-160)"; fi ;;
    stale)
      mkdir -p "$d/slot" && printf '%s %s\n' "$DEAD" "$(date +%s)" > "$d/slot/pid" || exit 9
      run_a stale "$d" "$W/deriver.in.sh" "" --list fa --tracer sandbox --in-pool "$d/ipA"
      wait_for "$APID" "$d/aout" 'slot: (waiting|broke)' >/dev/null
      grep -q 'slot: waiting' "$d/aout" && kill_tree "$APID"
      reap "$APID"
      if grep -q "slot: broke a stale slot .* (holder pid $DEAD)" "$d/aout" && ! grep -q 'slot: waiting' "$d/aout" \
         && [ "$(order_of "$d")" = 'a-stream-up a-in a-out a-stream-down' ]; then pass stale
      else fail stale "expected 'broke a stale slot' naming pid $DEAD, no wait, and fa run: order '$(order_of "$d")', $(grep -m1 'slot:' "$d/aout" | cut -c1-100)"; fi ;;
    beat)
      mkdir -p "$d/slot" && printf '%s %s\n' "$LIVE" "$(date +%s)" > "$d/slot/pid" || exit 9
      run_a beat "$d" "$W/deriver.beat.sh" "" --list fa --tracer sandbox --in-pool "$d/ipA"
      # The beat sleep blocks at its third call (SW_SLEEP_CAP=3), so A makes exactly three wait polls.
      if wait_for "$APID" "$d/aout" 'slot: waiting'; then
        while kill -0 "$APID" 2>/dev/null; do
          n="$(grep -c . "$d/sleeps")" || n=0
          [ "$n" -ge 3 ] && break
          /bin/sleep 0.1
        done
      fi
      kill_tree "$APID"; reap "$APID"
      if grep -q 'slot: waiting' "$d/aout" && grep -q 'slot: heartbeat, still waiting' "$d/aout" && ! grep -qx a-in "$d/order"; then pass beat
      else fail beat "a waiter behind live pid $LIVE printed no heartbeat over 3 polls (or never waited, or ran fa): $(grep 'slot:' "$d/aout" | head -2 | tr '\n' ' ' | cut -c1-160)"; fi ;;
    plain)
      mkdir -p "$d/slot" && printf '%s %s\n' "$LIVE" "$(date +%s)" > "$d/slot/pid" || exit 9
      run_a plain "$d" "$W/deriver.in.sh" "" --list fa --tracer sandbox
      wait_for "$APID" "$d/aout" 'slot: waiting|^  fa ' >/dev/null
      grep -q 'slot: waiting' "$d/aout" && kill_tree "$APID"
      reap "$APID"
      if ! grep -q 'slot:' "$d/aout" && [ "$(order_of "$d")" = 'p-stream-up a-in a-out p-stream-down' ] && [ -d "$d/slot" ]; then pass plain
      else fail plain "a plain --list run touched the slot held by live pid $LIVE: order '$(order_of "$d")', $(grep -m1 'slot:' "$d/aout" | cut -c1-100)"; fi ;;
    hold)
      # A LIVE STREAM KILLED MID-WINDOW: fa holds after a-in, the world kills deriver A while its stream stub
      # and that stub's `tail -f` are up. The reaped line below then reads whether that tree survived.
      run_a hold "$d" "$W/deriver.in.sh" "" --list fa --tracer sandbox --in-pool "$d/ipA"
      wait_for "$APID" "$d/order" '^a-hold$' >/dev/null
      if grep -qx a-hold "$d/order" && grep -qx a-stream-up "$d/order" && kill -0 "$APID" 2>/dev/null; then
        # SW_KILL_GATE (the caller's slot-kill arm): before this world reaps A itself, record that A's tree is up and
        # BLOCK in the builtin `wait` on the live control, which never exits, so the caller's SIGKILL of this world
        # is the only thing that can end it -- the KILL lands with every recorded group live, at any load.
        if [ -n "${SW_KILL_GATE:-}" ]; then : > "$SW_KILL_GATE"; wait "$LIVE"; fi
        kill_tree "$APID"; reap "$APID"; pass hold
      else
        kill_tree "$APID"; reap "$APID"
        fail hold "the stream and the holding fixture were not both up for the kill: order '$(order_of "$d")', $(cat "$d/aout" "$d/aerr" | grep -m1 'ERROR' | cut -c1-160)"
      fi ;;
    *) echo "slot-world: unknown scenario '$s'" >&2; exit 9 ;;
  esac
}
# THE CLI TWINS: every scenario runs in process, and one per distinct CLI outcome (order: a free slot taken, held against
# a waiter and released; plain: no slot; stale: break and acquire; file: fail open; beat: wait with a heartbeat) is also
# run as the real program, `bash <deriver>` (a `cli` cell tagged <SW_CELL>.<scenario>), from a second copy of the same
# seed. Its deriver output, ordering record and exit status are compared with the in-process run's, the directory name
# and the log clock stamp masked. A twinned scenario's in-process run lives in $W/<s>.ip, any other in $W/<s>.
SW_TWIN=" order stale beat plain file "
for s in $SCEN; do
  SD=""; A_IP=1
  case "$SW_TWIN" in *" $s "*) SD="$W/$s.ip" ;; esac
  scen
  case "$SW_TWIN" in
    *" $s "*)
      SD="$W/$s"; A_IP=""
      co="$(scen)"
      if grep -q '^FAIL' <<< "$co"; then fail "cli$s" "the CLI run of the scenario did not pass: $(grep -m1 '^FAIL' <<< "$co" | cut -c1-200)"
      elif [ "$(sed "s|$W/$s[.a-z]*|<d>|g; s/^\[[0-9:]*\] //" "$W/$s/aout")" = "$(sed "s|$W/$s[.a-z]*|<d>|g; s/^\[[0-9:]*\] //" "$W/$s.ip/aout")" ] \
         && [ "$(sed "s|$W/$s[.a-z]*|<d>|g" "$W/$s/aerr")" = "$(sed "s|$W/$s[.a-z]*|<d>|g" "$W/$s.ip/aerr")" ] \
         && [ "$(tr '\n' ' ' < "$W/$s/order"; cat "$W/$s/rc.last")" = "$(tr '\n' ' ' < "$W/$s.ip/order"; cat "$W/$s.ip/rc.last")" ] \
         && [ -s "$W/$s/aout" ]; then pass "cli$s"
      else fail "cli$s" "the CLI run and the in-process run of $s differ (stdout, stderr, order or exit)"; fi ;;
  esac
done
# REAPED: no member of any group this world recorded is alive. A kill is asynchronous, so the read waits
# until the group is EMPTY or every live member is BLOCKED WITH NO SIGNAL PENDING -- one the kill never
# reached, which will never go. A killed member is runnable, exiting or carries the signal pending, so it is
# never read as a leak at any load (BL-868; a fixed count of polls was the verdict here). At least one group
# must have been recorded, or this line reads clean over a world that started nothing. The live-pid control is a
# recorded group too, so it is taken down, and waited for (or it reads as a zombie member), before the read.
sw_settled() { # <pgid>: 0 when it has a live member and every live member is blocked with nothing pending
  local p st pd n=0
  for p in $(pgrep -g "$1" 2>/dev/null); do
    kill -0 "$p" 2>/dev/null || continue
    st="$(ps -o stat= -p "$p" 2>/dev/null | tr -d ' ')"; pd="$(ps -o pending= -p "$p" 2>/dev/null | tr -d ' ')"
    [ -n "$st" ] || return 0
    case "$st" in S*|I*|T*) ;; *) return 1 ;; esac
    case "$pd" in ''|*[!0]*) return 1 ;; esac
    n=$((n + 1))
  done
  [ "$n" -gt 0 ]
}
# A group read empty leaves the record, so neither the EXIT trap nor the caller signals its number again.
kill_tree "$LIVE"; wait "$LIVE" 2>/dev/null; LIVE=""
ng=0; live=""; left=""
if [ -f "$SW_GROUPS" ]; then
  while IFS= read -r g; do
    ng=$((ng + 1))
    while kill -0 -- "-$g" 2>/dev/null && ! sw_settled "$g"; do /bin/sleep 0.1; done
    kill -0 -- "-$g" 2>/dev/null || continue
    left="$left$g"$'\n'; live="$live group $g: $(pgrep -g "$g" 2>/dev/null | tr '\n' ',' | sed 's/,$//');"
  done < "$SW_GROUPS"
  printf '%s' "$left" > "$SW_GROUPS"
fi
if [ "$ng" -gt 0 ] && [ -z "$live" ]; then echo "PASS reaped ($ng group(s), none alive)"
elif [ "$ng" -eq 0 ]; then fail reaped "no process group was recorded, so a leak could not be seen"
else fail reaped "a recorded group outlived the world:$live"; fi
exit "$rc"
