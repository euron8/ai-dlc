#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# slot-pool -- every fixture runner on a box draws its worker slots from one pool with one priority order, and the pool's
# width can be changed while runs are going (core/scripts/slot-pool.sh, BL-1373).
#
# Every cell has its own scratch store base. Units are stubs that end when the cell creates a file, so what is running is
# always the cell's decision. A cell that says "nothing started" first waits for the feeder's own refusal line naming the
# slots and the holders it read, and only then counts starts. No wait is bounded: a hang is the pool runner's to refuse.
#
# THE LIBRARY CELLS (lib.sh st_run: xargs over a feeder, as the runners do it)
#   prio     a release run gets each slot a session run frees; the session's units are never signalled
#   order    two classes under their minimum and a release waiter, on one slot: all three are served, minimums first
#   floor    the five classes on four slots: a session run that held all four is brought down to its minimum of one while a
#            release run rises to three, and each keeps what it has when one of its own units ends
#   width    total raised: waiting units start with no holder ending, past the width the run began at; total lowered:
#            nobody is stopped and nothing starts until holders fall below it; a bad edit keeps the last valid reading
#   orphan   a feeder killed with SIGKILL: its slot stays held while its unit lives and is taken over afterwards
#   reuse    a dead feeder's slot whose worker pid now belongs to another process reads dead and is taken over
#   takeover a take-over abandoned by a dead run, its pid now another process's, is shown as dead and does not lose the slot
#   trunc    a unit whose record is still empty while it runs keeps its slot however often the feeder looks
#   lost     a worker killed before it wrote its record gives its slot back
#   zombie   a killed worker frees its slot at total 1 and the run ends
#   start    a live pid with another start time reads dead; a time written under one TZ and locale reads live under another
#   max      a class at its max, and a run at its own width, block nobody
#   stop     the stop file ends a waiting run with nothing started
#   nested   slot_take_one takes nothing when the parent process holds a live slot, and one when it does not
#   cmd      set, unset, check: a valid edit lands, an invalid one leaves the policy's bytes alone; the program equals the
#            in-process call (the one cli cell)
# THE HOOK CELLS (run_fixtures of the shipped pre-push hook's FIXTURE_POOL span in a consumer-layout world)
#   same     one declared stub, pool off / one slot / four slots: the stored verdict and the counted start log are equal
#   nopol    no policy file: the pool's whole output equals that of a world with no slot-pool.sh at all, and names no pool
#   depth    inside another pool no slot is taken, whatever the policy says
#   badpol   an invalid policy at start: the pool is off with one line and the suite still runs
#   dead     a feeder that dies fails the suite, naming the unit it never handed out
#
# Usage: run.sh     Exit 0 = every arm holds, 1 = one regressed, 2 = fixture broken.
set -uo pipefail

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
for _l in report mutant layout world pool-span; do
  # shellcheck source=/dev/null
  . "$HERE/../lib/$_l.sh" || { echo "FIXTURE BROKEN: cannot source lib/$_l.sh" >&2; exit 2; }
done
broken() { echo "FIXTURE BROKEN: $1" >&2; exit 2; }

echo "slot-pool:"
# Both layouts, named rather than derived from one another (I33).
SLOT_LIB_PATH=""; HOOK=""; RUNNER=""
for _c in "$HERE/../../scripts" "$HERE/../../../scripts/ai-dlc"; do
  [ -f "$_c/slot-pool.sh" ] && { SLOT_LIB_PATH="$(cd "$_c" && pwd)/slot-pool.sh"; break; }
done
if [ -z "$SLOT_LIB_PATH" ]; then echo "SKIP: slot-pool.sh is not installed here yet"; fx_skip_exit "$HERE"; fi
for _c in "$HERE/../../git-hooks" "$HERE/../../../.githooks"; do
  [ -f "$_c/pre-push" ] && { HOOK="$(cd "$_c" && pwd)/pre-push"; break; }
done
for _c in "$HERE/../../scripts" "$HERE/../../../scripts/ai-dlc"; do
  [ -f "$_c/hermetic-run.sh" ] && { RUNNER="$(cd "$_c" && pwd)/hermetic-run.sh"; break; }
done
[ -n "$HOOK" ] && [ -n "$RUNNER" ] || broken "no pre-push hook or no hermetic-run.sh in either layout from $HERE"
[ -n "$(ps -o pid= -p $$ 2>/dev/null)" ] || broken "ps is denied here, so no cell could tell a live process from a dead one"

echo "HERMETIC-CONSUMED $SLOT_LIB_PATH"
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SLOT_LIB_PATH" && grep -qxF 'slot_main() {' "$SLOT_LIB_PATH" \
  || broken "$SLOT_LIB_PATH lacks the source guard or its slot_main() { line, so it cannot be asked in process"
# shellcheck source=/dev/null
. "$SLOT_LIB_PATH" || broken "cannot source $SLOT_LIB_PATH"
fx_inproc "$SLOT_LIB_PATH"
# shellcheck source=/dev/null
. "$HERE/lib.sh" || broken "cannot source lib.sh beside run.sh"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/slot-pool.XXXXXX")" && WORK="$(cd "$WORK" && pwd -P)" || broken "mktemp failed"
trap 'st_reap_runs; rm -rf "$WORK"' EXIT
ST_UNIT="$WORK/unit.sh"; st_unit_write "$ST_UNIT"
lines() { local n; n="$(grep -cF -e "$2" "$1" 2>/dev/null)" || n=0; printf '%s' "${n:-0}"; }  # <file> <text>
slotcmd() { ( export AI_DLC_VERDICT_STORE="$1"; shift; fx_inproc "$SLOT_LIB_PATH"; slot_main "$@" ); }  # <store> <args>
eq() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1: got '$2', wanted '$3'"; fi; }                    # <label> <got> <want>

# --- prio -------------------------------------------------------------------------------------------------------------
s="$WORK/prio"; r="$WORK/prio.r"; w="$WORK/prio.s"
st_policy "$s" 'total 2' 'class release 1' 'class session 4' 'default session'
st_run "$s" "$w" session 4 s1 s2 s3; X1="$ST_X"
st_until st_n_is "$w/up" 2; st_until st_has "$w/err" 'E=2 H=2'
st_run "$s" "$r" release 4 r1 r2; X2="$ST_X"
st_until st_has "$r/err" 'E=2 H=2'
eq "prio: a release run that finds every slot held says so and has started nothing" "$(st_n "$r/up")" 0
# The next unit to start may be either run's; whose it was is the assertion.
started() { [ $(($(st_n "$w/up") + $(st_n "$r/up"))) -ge "$1" ]; }
st_go "$w" s1; st_until started 3; st_go "$w" s2; st_until started 4
eq "prio: both slots the session run freed went to the release run, none to the session's third unit" "$(st_n "$w/up")" 2
st_go "$r" r1 r2; st_until [ -e "$w/up/s3" ]; st_go "$w" s3; st_end "$X1" "$X2"
eq "prio: every session unit ended by itself, none signalled" "$(st_n "$w/done") $(st_n "$w/sig")" "3 0"

# --- order ------------------------------------------------------------------------------------------------------------
s="$WORK/order"; b="$WORK/order.b"
st_policy "$s" 'total 1' "$ST_CLASSES"
st_run "$s" "$b" background 1 b1; XB="$ST_X"; st_until [ -e "$b/up/b1" ]
XO=""
for c in session release consumer; do st_run "$s" "$b.$c" "$c" 2 "u-$c"; XO="$XO $ST_X"; done
for c in session release consumer; do st_until st_has "$b.$c/err" 'E=1 H=1'; done
got=""
next_up() { # adds the one run that started since the last call to $got
  local c
  while :; do
    for c in session release consumer; do
      case " $got " in *" $c "*) continue ;; esac
      [ ! -e "$b.$c/up/u-$c" ] || { got="${got:+$got }$c"; NEW="$c"; return 0; }
    done
    sleep 0.1
  done
}
st_go "$b" b1; next_up; st_go "$b.$NEW" "u-$NEW"; next_up; st_go "$b.$NEW" "u-$NEW"; next_up; st_go "$b.$NEW" "u-$NEW"
# shellcheck disable=SC2086
st_end $XB $XO
eq "order: one slot serves both under-minimum classes, then the release waiter" "$got" "consumer session release"

# --- floor ------------------------------------------------------------------------------------------------------------
# The session run is first and takes all four slots, so the release run can only gain what the order gives it. While the
# session run still holds a slot its minimum has no effect; the last step ends that one, and there only the minimum gives
# the slot back to it. Both runs have units left and are below their width throughout, so both wait at every step, and
# each step waits for the next unit to start, whichever run's it is.
s="$WORK/floor"; r="$WORK/floor.r"; w="$WORK/floor.s"; st_policy "$s" 'total 4' "$ST_CLASSES"
holds() { printf '%s %s' "$(($(st_n "$w/up") - $(st_n "$w/done")))" "$(($(st_n "$r/up") - $(st_n "$r/done")))"; }  # session, release
st_run "$s" "$w" session 6 s1 s2 s3 s4 s5 s6 s7; X1="$ST_X"; st_until st_n_is "$w/up" 4; st_until st_has "$w/err" 'E=4 H=4'
st_run "$s" "$r" release 6 r1 r2 r3 r4 r5 r6 r7; X2="$ST_X"; st_until st_has "$r/err" 'E=4 H=4'
eq "floor: the session run holds all four slots and the release run waits" "$(holds)" "4 0"
for i in 1 2 3; do st_go "$w" "s$i"; st_until started $((4 + i)); done
got="$(holds)"; g2="not reached"; g3="not reached"
if [ "$got" = "1 3" ]; then st_go "$r" r1; st_until started 8; g2="$(holds)"; fi
if [ "$g2" = "1 3" ]; then st_go "$w" s4; st_until started 9; g3="$(holds)"; fi
eq "floor: as session units end the release run rises to three slots and the session run keeps one" "$got" "1 3"
eq "floor: the slot a release unit frees goes to the release run again" "$g2" "1 3"
eq "floor: the slot the session run's only unit frees goes to the session run again, its minimum" "$g3" "1 3"
st_go "$w" s1 s2 s3 s4 s5 s6 s7; st_go "$r" r1 r2 r3 r4 r5 r6 r7; st_end "$X1" "$X2"
eq "floor: every unit of both runs ended by itself, none signalled" "$(st_n "$w/done") $(st_n "$r/done") $(st_n "$w/sig") $(st_n "$r/sig")" "7 7 0 0"

# --- width ------------------------------------------------------------------------------------------------------------
s="$WORK/width"; r="$WORK/width.r"
st_policy "$s" 'total 2' 'ceiling 8' "$ST_CLASSES"
st_run "$s" "$r" session "" a1 a2 a3 a4 a5; X1="$ST_X"
st_until st_n_is "$r/up" 2; st_until st_has "$r/err" 'E=2 H=2'
eq "width: a run that names no width starts as many units as there are slots" "$(st_n "$r/up")" 2
slotcmd "$s" set total 4 > "$WORK/width.set" || broken "set total 4 was refused"
st_until st_n_is "$r/up" 4
eq "width: raising the total starts waiting units with no holder ending" "$(st_n "$r/up") $(st_n "$r/done")" "4 0"
slotcmd "$s" set total 1 > "$WORK/width.set" || broken "set total 1 was refused"
st_until st_has "$r/err" 'E=1 H=4'
for i in 1 2 3; do st_go "$r" "a$i"; st_until st_has "$r/err" "E=1 H=$((4 - i))"; done
eq "width: lowering it stops nobody and starts nothing while a holder is left" "$(st_n "$r/up") $(st_n "$r/sig")" "4 0"
printf 'nonsense\n' > "$s/slot-pool/policy"; st_until st_has "$r/err" 'the last valid reading stays: 1 slots'
st_go "$r" a4; st_until [ -e "$r/up/a5" ]; ok "width: after an edit that does not parse the run goes on at the last valid total"
st_go "$r" a5; st_end "$X1"
fx_inproc "$SLOT_LIB_PATH"; slot_end_line "$r/k" > "$WORK/width.end"
if st_has "$WORK/width.end" 'slot pool: peak 4, waited ' && st_has "$r/err" 'policy changed: 4 slots'; then ok "width: the run reports its peak and the change it saw"
else bad "width: end line '$(cat "$WORK/width.end")'"; fi

# --- orphan -----------------------------------------------------------------------------------------------------------
s="$WORK/orphan"; r="$WORK/orphan.a"; q="$WORK/orphan.b"
st_policy "$s" 'total 1' "$ST_CLASSES"
st_run "$s" "$r" session 2 a1 a2; X1="$ST_X"; st_until [ -e "$r/up/a1" ]
read -r wk < "$r/k/a1.k"; wk_recorded() { [ "$(st_field "$s" 1 3)" = "$wk" ]; }; st_until wk_recorded
fd="$(st_field "$s" 1 0)"
st_run "$s" "$q" release 2 b1; X2="$ST_X"; st_until st_has "$q/err" 'E=1 H=1'
kill -KILL "$fd"; st_until st_gone "$fd"
st_looks "$s" "$q" 2 "$q/up/b1" 'total 1' "$ST_CLASSES"
eq "orphan: with its feeder dead a running unit still holds its slot" "$(st_n "$q/up") $(st_field "$s" 1 0)" "0 $fd"
st_go "$r" a1; st_until [ -e "$q/up/b1" ]
eq "orphan: the slot is taken over in place once that unit ends" "$(st_slots "$s") $(st_field "$s" 1 1)" "1 release"
st_go "$q" b1; st_end "$X1" "$X2"

# --- reuse ------------------------------------------------------------------------------------------------------------
# The slot is the library's own, left by a killed feeder; the unit still runs, and the start time recorded last is changed,
# which is what a pid given to an unrelated process looks like.
s="$WORK/reuse"; r="$WORK/reuse.a"; q="$WORK/reuse.b"
st_policy "$s" 'total 1' "$ST_CLASSES"
st_run "$s" "$r" session 1 a1; X1="$ST_X"; st_until [ -e "$r/up/a1" ]
read -r wk < "$r/k/a1.k"; st_until wk_recorded; fd="$(st_field "$s" 1 0)"
kill -KILL "$fd"; st_until st_gone "$fd"
st_run "$s" "$q" session 1 b1; X2="$ST_X"; st_until st_has "$q/err" 'E=1 H=1'
sed 's/ 20[0-9][0-9]$/ 1999/' "$s/slot-pool/slots/1" > "$WORK/reuse.old"; cp "$WORK/reuse.old" "$s/slot-pool/slots/r.new"
mv -f "$s/slot-pool/slots/r.new" "$s/slot-pool/slots/1"
st_looks "$s" "$q" 2 "$q/up/b1" 'total 1' "$ST_CLASSES"
if st_has "$q/err" "ceiling 42"; then : > "$q/k/.stop"; else st_until [ -e "$q/up/b1" ]; fi
eq "reuse: a worker pid that now belongs to another process does not hold a dead run's slot" "$(st_n "$q/up")" 1
st_go "$r" a1; st_go "$q" b1; st_end "$X1" "$X2"

# --- takeover ---------------------------------------------------------------------------------------------------------
s="$WORK/takeover"; q="$WORK/takeover.b"; st_policy "$s" 'total 1' "$ST_CLASSES"
( export AI_DLC_VERDICT_STORE="$s"; fx_inproc "$SLOT_LIB_PATH"; slot_init seed && { fx_inproc "$SLOT_LIB_PATH"; slot_take_one gone; } )
# This shell is the live process that has the dead taker's pid; the start time in the line is another one's.
sed -e "s/^[0-9]* /$$ /" -e 's/ 20[0-9][0-9]$/ 1999/' "$s/slot-pool/slots/1" > "$s/slot-pool/slots/1.take"
slotcmd "$s" status > "$WORK/takeover.st"
st_run "$s" "$q" session 1 b1; X1="$ST_X"
st_first() { [ -e "$q/up/b1" ] || st_has "$q/err" waiting; }
st_until st_first
st_looks "$s" "$q" 2 "$q/up/b1" 'total 1' "$ST_CLASSES"
if st_has "$q/err" "ceiling 42"; then : > "$q/k/.stop"; fi
eq "takeover: a take-over abandoned by a dead run does not lose the slot" "$(st_n "$q/up") $(lines "$WORK/takeover.st" 'take-over of slot 1 dead')" "1 1"
st_go "$q" b1; st_end "$X1"

# --- trunc ------------------------------------------------------------------------------------------------------------
# a1's writer stops between the truncation and the write of its record until the cell lets it go on.
s="$WORK/trunc"; r="$WORK/trunc.a"; st_policy "$s" 'total 1' "$ST_CLASSES"
cat > "$WORK/trunc.sh" <<'UNIT'
r="$1"; u="$2"
if [ "$u" = a1 ]; then : > "$r/k/$u.k"; : > "$r/up/$u"; until [ -e "$r/go/write" ]; do sleep 0.1; done; fi
printf '%s\n' "$$" > "$r/k/$u.k"; : > "$r/up/$u"
until [ -e "$r/go/$u" ]; do sleep 0.1; done
: > "$r/done/$u"; : > "$r/k/$u.k"
UNIT
UN="$ST_UNIT"; ST_UNIT="$WORK/trunc.sh"; st_run "$s" "$r" session 2 a1 a2; X1="$ST_X"; ST_UNIT="$UN"
st_until [ -e "$r/up/a1" ]; st_until st_has "$r/err" waiting
st_looks "$s" "$r" 4 "$r/up/a2" 'total 1' "$ST_CLASSES"
eq "trunc: four looks at an empty record of a running unit start nothing beside it" "$(st_n "$r/up") $(st_slots "$s")" "1 1"
st_go "$r" write a1 a2; st_end "$X1"
eq "trunc: both units then run to their end" "$(st_n "$r/done") $ST_RC" "2 0"

# --- lost -------------------------------------------------------------------------------------------------------------
s="$WORK/lost"; r="$WORK/lost.a"; st_policy "$s" 'total 1' "$ST_CLASSES"
cat > "$WORK/lost.sh" <<'UNIT'
r="$1"; u="$2"
if [ "$u" = a1 ]; then printf '%s\n' "$$" > "$r/a1.pid"; until [ -e "$r/go/$u" ]; do sleep 0.1; done; fi
printf '%s\n' "$$" > "$r/k/$u.k"; : > "$r/up/$u"; : > "$r/k/$u.k"
UNIT
ST_UNIT="$WORK/lost.sh"; st_run "$s" "$r" session 2 a1 a2; X1="$ST_X"; ST_UNIT="$UN"
st_until [ -s "$r/a1.pid" ]; st_until st_has "$r/err" waiting
read -r wk < "$r/a1.pid"; kill -KILL "$wk"
wk_over() { case "$(ps -o stat= -p "$wk" 2>/dev/null)" in ''|Z*) return 0 ;; esac; return 1; }; st_until wk_over
st_until [ -e "$r/up/a2" ]
eq "lost: a worker killed before it wrote its record gives its slot to the next unit" "$(st_n "$r/up") $([ -e "$r/k/a1.k" ] && echo record)" "1 "
st_end "$X1"
# At its own width a run waits for its unit, not for a slot, and prints nothing: here a1 leaves with no record at width 1.
s="$WORK/lost1"; r="$WORK/lost1.a"; st_policy "$s" 'total 1' "$ST_CLASSES"
printf '[ "$2" != a1 ] || exit 1\nprintf "%%s\\n" "$$" > "$1/k/$2.k"; : > "$1/up/$2"; : > "$1/k/$2.k"\n' > "$WORK/lost1.sh"
ST_UNIT="$WORK/lost1.sh"; st_run "$s" "$r" session 1 a1 a2; X1="$ST_X"; ST_UNIT="$UN"
st_until [ -e "$r/up/a2" ]; st_end "$X1"
eq "lost: so does one that leaves with no record in a run at its own width" "$(st_n "$r/up") $([ -e "$r/k/a1.k" ] && echo record)" "1 "

# --- zombie -----------------------------------------------------------------------------------------------------------
s="$WORK/zombie"; r="$WORK/zombie.a"
st_policy "$s" 'total 1' "$ST_CLASSES"
st_run "$s" "$r" session 2 a1 a2; X1="$ST_X"; st_until [ -e "$r/up/a1" ]; st_until st_has "$r/err" 'E=1 H=1'
read -r wk < "$r/k/a1.k"; kill -KILL "$wk"
st_until [ -e "$r/up/a2" ]; st_go "$r" a2; st_end "$X1"
eq "zombie: a killed worker frees the only slot and the run goes on to its end" "$(st_n "$r/up") $(st_n "$r/done")" "2 1"

# --- start ------------------------------------------------------------------------------------------------------------
s="$WORK/start"; st_policy "$s" 'total 2' "$ST_CLASSES"
( export AI_DLC_VERDICT_STORE="$s" TZ=Asia/Tokyo LC_ALL=fr_FR.UTF-8
  fx_inproc "$SLOT_LIB_PATH"; slot_init seed && { fx_inproc "$SLOT_LIB_PATH"; slot_take_one held; } && : > "$WORK/start.up"; st_until [ -e "$WORK/start.go" ] ) 2> "$WORK/start.err" & SP1=$!
st_until [ -e "$WORK/start.up" ]
( export TZ=America/New_York; slotcmd "$s" status ) > "$WORK/start.live"
sed 's/ 20[0-9][0-9]$/ 1999/' "$s/slot-pool/slots/1" > "$WORK/start.old"; cat "$WORK/start.old" > "$s/slot-pool/slots/1"
slotcmd "$s" status > "$WORK/start.dead"
: > "$WORK/start.go"; wait "$SP1"
if st_has "$WORK/start.live" '  slot 1 live class session'; then ok "start: a start time written in one zone and locale reads live in another"
else bad "start: $(grep '  slot' "$WORK/start.live")"; fi
if st_has "$WORK/start.dead" '  slot 1 dead class session'; then ok "start: a live pid with another start time reads dead"
else bad "start: $(grep '  slot' "$WORK/start.dead")"; fi

# --- max --------------------------------------------------------------------------------------------------------------
s="$WORK/max"; r="$WORK/max.r"; q="$WORK/max.q"; w="$WORK/max.w"
st_policy "$s" 'total 5' 'class release 1 max 1' 'class session 4' 'class background 5' 'default session'
st_run "$s" "$r" release 4 r1 r2; X1="$ST_X"
settled() { st_has "$r/err" 'class at its max' || st_n_is "$r/up" 2; }   # told it is at its max, or wrongly given a second slot
st_until [ -e "$r/up/r1" ]; st_until settled
st_run "$s" "$q" session 1 q1 q2; X2="$ST_X"; st_until [ -e "$q/up/q1" ]
st_run "$s" "$w" background 4 w1 w2; X3="$ST_X"; st_until st_n_is "$w/up" 2
eq "max: a class at its max and a run at its own width, both with units left, block nobody below them" "$(st_n "$r/up") $(st_n "$q/up") $(st_n "$w/up")" "1 1 2"
st_go "$r" r1 r2; st_go "$q" q1 q2; st_go "$w" w1 w2; st_end "$X1" "$X2" "$X3"

# --- stop -------------------------------------------------------------------------------------------------------------
s="$WORK/stop"; r="$WORK/stop.r"; st_policy "$s" 'total 0' "$ST_CLASSES"
st_run "$s" "$r" session 2 a1 'a 2'; X1="$ST_X"; st_until st_has "$r/err" 'E=0 H=0'
: > "$r/k/.stop"; st_end "$X1"
eq "stop: a run told to stop while it waits ends with nothing started and its wait record gone" "$ST_RC $(st_n "$r/up") $(st_n "$s/slot-pool/wait")" "0 0 0"

# --- nested -----------------------------------------------------------------------------------------------------------
s="$WORK/nested"; st_policy "$s" 'total 3' "$ST_CLASSES"
cat > "$WORK/child.sh" <<'CHILD'
. "$2" || exit 1 # lib/mutant.sh, for fx_inproc: these passes are counted as the fixture's own are
. "$1" || exit 1
fx_inproc "$1"; slot_init trace || exit 1
fx_inproc "$1"; slot_take_one child; echo "child took '${SP_ONE:-}'"
fx_inproc "$1"; slot_free_one
CHILD
( export AI_DLC_VERDICT_STORE="$s"
  fx_inproc "$SLOT_LIB_PATH"; slot_init detached || exit 1
  fx_inproc "$SLOT_LIB_PATH"; slot_take_one list; bash "$WORK/child.sh" "$SLOT_LIB_PATH" "$HERE/../lib/mutant.sh"; echo "parent holds $(st_slots "$s")"
  fx_inproc "$SLOT_LIB_PATH"; slot_free_one; bash "$WORK/child.sh" "$SLOT_LIB_PATH" "$HERE/../lib/mutant.sh"; echo "left $(st_slots "$s")" ) > "$WORK/nested.out" 2>&1
eq "nested: under a parent that holds a slot the child takes none, otherwise it takes one" \
  "$(tr '\n' '|' < "$WORK/nested.out")" "child took ''|parent holds 1|child took '1'|left 0|"

# --- cmd --------------------------------------------------------------------------------------------------------------
s="$WORK/cmd"; p="$s/slot-pool/policy"; mkdir -p "$s"
slotcmd "$s" set total 12 > "$WORK/cmd.out" 2>&1; rc=$?
slotcmd "$s" set hold 4 other run >> "$WORK/cmd.out" 2>&1 && slotcmd "$s" set hold 5 other run >> "$WORK/cmd.out" 2>&1 \
  && slotcmd "$s" set class session 4 min 2 max 6 >> "$WORK/cmd.out" 2>&1; rc="$rc $?"
eq "cmd: set creates the policy and replaces one line at a time" \
  "$rc $(slotcmd "$s" check) $(lines "$p" 'hold 5 other run') $(lines "$p" 'hold ') $(lines "$p" 'class session 4 min 2 max 6')" \
  "0 0 ok: 7 slots (total 12, on hold 5) 1 1 1"
cp "$p" "$WORK/cmd.before"
slotcmd "$s" set class session 4 min 3 max 1 > "$WORK/cmd.bad" 2>&1; rc=$?
if [ "$rc" = 1 ] && st_has "$WORK/cmd.bad" 'refused, the policy is unchanged' && cmp -s "$p" "$WORK/cmd.before"; then ok "cmd: an edit that does not parse is refused and the file keeps its bytes"
else bad "cmd: rc $rc, $(cat "$WORK/cmd.bad")"; fi
slotcmd "$s" unset hold other run > "$WORK/cmd.un" 2>&1
eq "cmd: unset removes the line it names" "$(slotcmd "$s" check)" "ok: 12 slots (total 12, on hold 0)"
slotcmd "$s" status > "$WORK/cmd.in" 2>&1; rc=$?
AI_DLC_VERDICT_STORE="$s" FXCELL=cli-status bash "$SLOT_LIB_PATH" status > "$WORK/cmd.cli" 2>&1; rc="$rc $?"
if [ "$rc" = "0 0" ] && st_has "$WORK/cmd.cli" 'slots 12 (total 12, on hold 0), held 0' && cmp -s "$WORK/cmd.in" "$WORK/cmd.cli"; then ok "cmd: the program answers as the in-process call does"
else bad "cmd: rc $rc, $(diff "$WORK/cmd.in" "$WORK/cmd.cli")"; fi

# --- the hook ---------------------------------------------------------------------------------------------------------
POOL="$WORK/pool-span.sh"
if ! pool_span "$HOOK" "$POOL" FIXTURE_POOL || ! grep -q 'slot_feed ' "$POOL"; then
  ! fx_dist_layout "$HERE" || broken "$HOOK has no FIXTURE_POOL span that calls slot_feed"
  echo "  PENDING  slot-pool: this pre-push hook predates the slot pool, so its five cells checked nothing"
  report_end slot-pool 32
fi

# drive <tree> <out> [NAME=value ...]: the hook's pool, run_fixtures, over <tree> in a shell of its own. The tree's
# .githooks/pre-push is the FIXTURE_POOL span and nothing else, so no line of the hook outside the declared span can decide
# a cell; the runner takes its own spans from that same file. Its exit goes to <out>.rc. Depth 0 unless a NAME=value says so.
cat > "$WORK/drive.sh" <<'DRIVE'
set -uo pipefail
cd "$1" || exit 125
o="$2"; export AI_DLC_READSET_LIVE_TRACE=0 AI_DLC_VERDICT_STORE="$1.verdicts" PREPUSH_POOL_DEPTH=0
shift 2
for v in "$@"; do export "${v?}"; done
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY
. ./.githooks/pre-push || exit 125
run_fixtures > "$o" 2>&1 < /dev/null
echo "$?" > "$o.rc"
DRIVE
drive() { bash "$WORK/drive.sh" "$@"; }
# plain <out> <tree>: the pool's whole output with what differs between two worlds taken out: the tree's path, the scratch
# names and every number (a time or a file count).
plain() { sed -e "s|$2|TREE|g" -e 's|fx\.[A-Za-z0-9]*|fx|g' -e 's/[0-9][0-9]*/N/g' "$1"; }
world() { # <tree>: a committed consumer-layout world with the hook, the runner and the library
  mkdir -p "$1/.githooks" "$1/scripts/ai-dlc" "$1/src" "$1/tests/fixtures/one" "$1/tests/fixtures/two" \
    && cp "$POOL" "$1/.githooks/pre-push" && cp "$RUNNER" "$1/scripts/ai-dlc/hermetic-run.sh" \
    && cp "$SLOT_LIB_PATH" "$1/scripts/ai-dlc/slot-pool.sh" && printf 'v1\n' > "$1/src/a.txt" || return 1
}
commit() { world_repo "$1" && world_commit "$1" world; }
H="$WORK/h"; world "$H" || broken "could not build the hook world"
# `one` is DECLARED, so it runs in the sandbox, is counted and leaves a stored verdict; `two` is a plain passenger.
printf 'src/a.txt\n' > "$H/tests/fixtures/one/inputs.decl"; printf 'bash\n' > "$H/tests/fixtures/one/tools.decl"
printf '#!/usr/bin/env bash\nbash -c :\nbash -c :\necho "one: ran"\nexit 0\n' > "$H/tests/fixtures/one/run.sh"
printf '#!/usr/bin/env bash\necho "two: ran"\nexit 0\n' > "$H/tests/fixtures/two/run.sh"
commit "$H" >/dev/null 2>&1 || broken "could not commit the hook world"
# The start counter, armed as a push arms it, with a one-line rc and a judge that passes everything and gives the key row
# a counted pass is stored under.
printf 'printf "%%s\\n" "${0##*/} ${BASH_EXECUTION_STRING:-}" >> "$FXCOUNT_LOG"\n' > "$WORK/count.rc"
printf '[ "$1" != --key-rows ] || printf "one\\t#judge f1 stub unlisted\\n"\nexit 0\n' > "$WORK/judge.sh"
for v in off narrow wide nolib depth badpol; do
  cp -Rp "$H" "$WORK/h.$v" && mkdir -p "$WORK/h.$v.verdicts" "$WORK/h.$v.count" || broken "could not copy the hook world"
  case "$v" in
    narrow) st_policy "$WORK/h.$v.verdicts" 'total 1' "$ST_CLASSES" ;;
    wide)   st_policy "$WORK/h.$v.verdicts" 'total 4' "$ST_CLASSES" ;;
    depth)  st_policy "$WORK/h.$v.verdicts" 'total 4' "$ST_CLASSES" ;;
    badpol) st_policy "$WORK/h.$v.verdicts" 'total many' ;;
    nolib)  rm -f "$WORK/h.$v/scripts/ai-dlc/slot-pool.sh" ;;
  esac
  # One worker where the whole output is compared, so its `done` lines come in one order; no width named elsewhere.
  case "$v" in off|nolib) set -- AI_DLC_FIXTURE_JOBS=1 ;; depth) set -- PREPUSH_POOL_DEPTH=1 ;; *) set -- ;; esac
  drive "$WORK/h.$v" "$WORK/h.$v.out" ${1+"$@"} "FXCOUNT_RC=$WORK/count.rc" "FXCOUNT_JUDGE=$WORK/judge.sh" "FXCOUNT_DIR=$WORK/h.$v.count"
done
green() { [ "$(cat "$1.rc")" = 0 ] && st_has "$1" '   ok    one' && st_has "$1" '   ok    two'; }  # <out>
entry() { # <variant>: the stored verdict of `one`, by content
  local e
  e="$(grep -rlx '#fixture one' "$WORK/h.$1.verdicts" 2>/dev/null | grep -v /fixture-keys/ | sed -n 1p)"
  [ -z "$e" ] || cat "$e"
}
for v in off narrow wide; do entry "$v" > "$WORK/h.$v.entry"; done
if green "$WORK/h.off.out" && [ -s "$WORK/h.off.entry" ] && [ "$(lines "$WORK/h.off.count/one" ' :')" = 2 ]; then ok "same: with the pool off the stub passes, is stored and is counted"
else bad "same: control: rc $(cat "$WORK/h.off.out.rc"), entry $(grep -c . "$WORK/h.off.entry") lines, count: $(tr '\n' '|' < "$WORK/h.off.count/one")"; tail -n 15 "$WORK/h.off.out" | sed 's/^/      | /'; fi
for v in narrow:1 wide:4; do
  e="${v#*:}"; v="${v%:*}"
  if green "$WORK/h.$v.out" && st_has "$WORK/h.$v.out" "slot pool: class consumer, $e slots (0 held)" && st_has "$WORK/h.$v.out" 'slot pool: peak ' \
    && [ -s "$WORK/h.$v.entry" ] && cmp -s "$WORK/h.off.entry" "$WORK/h.$v.entry" && cmp -s "$WORK/h.off.count/one" "$WORK/h.$v.count/one"; then
    ok "same: $v ($e slots): the stored verdict and the start log are the pool-off run's, byte for byte"
  else bad "same: $v: rc $(cat "$WORK/h.$v.out.rc")"; { grep 'slot pool' "$WORK/h.$v.out"; diff "$WORK/h.off.entry" "$WORK/h.$v.entry"; diff "$WORK/h.off.count/one" "$WORK/h.$v.count/one"; } | sed 's/^/      | /'; fi
done
for v in off nolib; do plain "$WORK/h.$v.out" "$WORK/h.$v" > "$WORK/$v.plain"; done
if green "$WORK/h.nolib.out" && [ "$(lines "$WORK/h.off.out" 'slot pool')" = 0 ] && cmp -s "$WORK/off.plain" "$WORK/nolib.plain"; then ok "nopol: with no policy file the pool's output is that of a world without the library, line for line, and nothing names the pool"
else bad "nopol: $(grep 'slot pool' "$WORK/h.off.out")"; diff "$WORK/off.plain" "$WORK/nolib.plain" | sed 's/^/      | /'; fi
if green "$WORK/h.depth.out" && [ "$(lines "$WORK/h.depth.out" 'slot pool')" = 0 ] && [ ! -e "$WORK/h.depth.verdicts/slot-pool/log" ]; then ok "depth: a run inside another pool takes no slot"
else bad "depth: rc $(cat "$WORK/h.depth.out.rc"), $(grep 'slot pool' "$WORK/h.depth.out")"; fi
if green "$WORK/h.badpol.out" && [ "$(lines "$WORK/h.badpol.out" 'slot pool: off for this run: ')" = 1 ] && [ "$(lines "$WORK/h.badpol.out" 'slot pool')" = 1 ]; then ok "badpol: an invalid policy leaves the pool off with one line and the suite runs"
else bad "badpol: rc $(cat "$WORK/h.badpol.out.rc"), $(grep 'slot pool' "$WORK/h.badpol.out")"; fi

# --- dead: two units that block, one slot, and the feeder killed while the second waits ---------------------------------
D="$WORK/d"; world "$D" || broken "could not build the dead-feeder world"
mkdir -p "$WORK/d.up" "$WORK/d.go"
for u in one two; do
  printf '#!/usr/bin/env bash\n: > "%s/d.up/%s"\nuntil [ -e "%s/d.go/%s" ]; do sleep 0.1; done\nexit 0\n' "$WORK" "$u" "$WORK" "$u" > "$D/tests/fixtures/$u/run.sh"
done
commit "$D" >/dev/null 2>&1 || broken "could not commit the dead-feeder world"
s="$D.verdicts"; st_policy "$s" 'total 1' "$ST_CLASSES"
drive "$D" "$D.out" AI_DLC_FIXTURE_JOBS=2 & HP=$!
st_until st_n_is "$WORK/d.up" 1; st_until st_has "$D.out" 'waiting, class consumer: E=1 H=1'
fd="$(st_field "$s" 1 0)"; u="$(st_field "$s" 1 2)"
case "$u" in one) o=two ;; two) o=one ;; *) broken "slot 1 names unit '$u'" ;; esac
kill -KILL "$fd"; : > "$WORK/d.go/$u"; wait "$HP"
rc="$(cat "$D.out.rc")"
if [ "$rc" != 0 ] && st_has "$D.out" "   ok    $u" && st_has "$D.out" "   FAIL  $o  (no verdict recorded)" && [ ! -e "$WORK/d.up/$o" ]; then ok "dead: a feeder that dies fails the suite and names the unit it never handed out"
else bad "dead: rc $rc"; tail -n 15 "$D.out" | sed 's/^/      | /'; fi

report_end slot-pool 39
