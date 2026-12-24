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
#   order    totals 1, 2 and 3 with the default classes, whose minimums add up to three: rank alone decides, so a release is
#            served first, then each class once the better-ranked ones have nothing left
#   floor    the five classes on four slots: a session run that held all four is brought down to its minimum of one while a
#            release run rises to three, and each keeps what it has when one of its own units ends
#   fair     two runs of one class on four slots, the first holding all four with units left: the second rises to two as the
#            first's units end, and after that a slot either run frees goes back to that run; the same where the class's `max`
#            and not the total is what they share
#   group    two runs of one group and an outsider of their class: the two together get the outsider's share, and with slots
#            free they stay under the ceiling together, as the outsider does alone
#   old      an owner line and a waiter file with no group are a live holder and a waiter, each in the group of its own run
#   names    holders above a lowered total and a name free below it, with room for one: of two waiters of one class that both
#            see the name, the one that is not next writes no slot file, also while the next one is about to link
#   zero     a shell that holds nothing and waits for one slot while a run that holds every slot has units left: it gets the
#            next slot that frees, before that run starts another unit, and logs how long it waited
#   record   each slot freed because its unit is over leaves one line in `done`, naming how it was freed; one given back after
#            a claim that went over the total leaves none (the lost cell holds the third kind of line)
#   polls    a refusal that reads the same is looked at again after 0.25 s four times, then once a second; a new reading, a
#            policy change and a claim bring 0.25 s back. Lengths asked for, never time that passed. The same looks run
#            `ps` over the pool only when what they read has changed or four of those seconds have gone by
#   width    total raised: waiting units start with no holder ending, past the width the run began at; total lowered:
#            nobody is stopped and nothing starts until holders fall below it; a bad edit keeps the last valid reading
#   late     a run that names no width, started under ceiling 1: raised to 2, it runs two units at once and not three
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
#            in-process call (its one cli cell)
# THE pool-run CELLS (core/scripts/pool-run.sh over stub children): one slot held while the child runs and freed after it,
#            what the child is given, when no slot is taken, the refusals, the wait, a signal
# THE HOOK CELLS (run_fixtures of the shipped pre-push hook's FIXTURE_POOL span in a consumer-layout world)
#   same     one declared stub, pool off / one slot / four slots: the stored verdict and the counted start log are equal
#   nopol    no policy file: the pool's whole output equals that of a world with no slot-pool.sh at all, and names no pool
#   depth    inside another pool no slot is taken, whatever the policy says
#   badpol   an invalid policy at start: the pool is off with one line and the suite still runs
#   hookwidth  the width the hook settles on when none is named: pool off, inside another pool, pool on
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
POOL_RUN="${SLOT_LIB_PATH%/*}/pool-run.sh"; [ -f "$POOL_RUN" ] || POOL_RUN=""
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
# The default minimums add up to three. A background run holds every slot until all three runs wait; then the unit that has
# run longest ends, one at a time, and what starts in its place is recorded.
next_up() { # NEW = the run directory and the unit of the one start since the last call; its class goes to $got
  local c u
  while :; do
    for c in release consumer session; do for u in u1 u2; do
      case " $seen " in *" $c/$u "*) continue ;; esac
      [ ! -e "$b.$c/up/$u" ] || { seen="$seen $c/$u"; got="${got:+$got }$c"; NEW="$b.$c $u"; return 0; }
    done; done
    sleep 0.1
  done
}
for t in 1 2 3; do
  s="$WORK/order$t"; b="$s.b"; st_policy "$s" "total $t" "$ST_CLASSES"
  XO=""; q=""; set --
  for i in 1 2 3; do [ "$i" -gt "$t" ] || { set -- "$@" "b$i"; q="$q $b b$i"; }; done
  st_run "$s" "$b" background "$t" "$@"; XO="$ST_X"; st_until st_n_is "$b/up" "$t"
  for c in session release consumer; do st_run "$s" "$b.$c" "$c" 4 u1 u2; XO="$XO $ST_X"; done
  for c in session release consumer; do st_until st_has "$b.$c/err" "E=$t H=$t"; done
  got=""; seen=""
  # shellcheck disable=SC2086
  for i in 1 2 3 4 5 6; do set -- $q; st_go "$1" "$2"; shift 2; next_up; q="$* $NEW"; done
  # shellcheck disable=SC2086
  set -- $q
  while [ $# -gt 0 ]; do st_go "$1" "$2"; shift 2; done
  # shellcheck disable=SC2086
  st_end $XO
  eq "order: at total $t, no more slots than minimums, the release is served first and each class once the better ones are done" \
    "$got" "release release consumer consumer session session"
done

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

# --- fair -------------------------------------------------------------------------------------------------------------
# Both runs are below their width and have units left at every step, so both wait at every step.
for v in total max; do
s="$WORK/fair.$v"; w="$s.a"; r="$s.b"
case "$v" in total) full='E=4 H=4'; st_policy "$s" 'total 4' "$ST_CLASSES" ;; max) full='E=8 H=4'; st_policy "$s" 'total 8' 'class session 4 max 4' 'default session' ;; esac
st_run "$s" "$w" session 8 a1 a2 a3 a4 a5 a6; X1="$ST_X"; st_until st_n_is "$w/up" 4; st_until st_has "$w/err" "$full"
st_run "$s" "$r" session 8 b1 b2 b3 b4; X2="$ST_X"; st_until st_has "$r/err" "$full"
for i in 1 2; do st_go "$w" "a$i"; st_until started $((4 + i)); done
got="$(st_live "$w") $(st_live "$r")"; g2="not reached"
if [ "$got" = "2 2" ]; then
  st_go "$w" a3; st_until started 7; g2="$(st_live "$w") $(st_live "$r")"
  st_go "$r" b1; st_until started 8; g2="$g2, $(st_live "$w") $(st_live "$r")"
fi
eq "fair, $v: a run that arrives when another of its class holds every slot rises to an equal share as units end" "$got" "2 2"
eq "fair, $v: at equal shares the slot a run frees goes back to that run, whichever it is" "$g2" "2 2, 2 2"
st_go "$w" a1 a2 a3 a4 a5 a6; st_go "$r" b1 b2 b3 b4; st_end "$X1" "$X2"
done

# --- group ------------------------------------------------------------------------------------------------------------
# The group's name is slot_init's own, handed on in the environment as a launcher hands it to the runs it starts.
s="$WORK/group"; w="$WORK/group.a"; r="$WORK/group.b"; q="$WORK/group.o"; st_policy "$s" 'total 4' "$ST_CLASSES"
GR="$(export AI_DLC_VERDICT_STORE="$s"; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; printf '%s' "${AI_DLC_SLOT_GROUP:-}")"
started3() { [ $(($(st_n "$w/up") + $(st_n "$r/up") + $(st_n "$q/up"))) -ge "$1" ]; }
holds3() { printf '%s %s' "$(($(st_live "$w") + $(st_live "$r")))" "$(st_live "$q")"; }  # the group, the outsider
AI_DLC_SLOT_GROUP="$GR" st_run "$s" "$w" session 8 a1 a2 a3 a4 a5 a6 a7; X1="$ST_X"; st_until st_n_is "$w/up" 4; st_until st_has "$w/err" 'E=4 H=4'
AI_DLC_SLOT_GROUP="$GR" st_run "$s" "$r" session 8 b1 b2 b3 b4; X2="$ST_X"; st_until st_has "$r/err" 'E=4 H=4'
st_run "$s" "$q" session 8 o1 o2 o3 o4; X3="$ST_X"; st_until st_has "$q/err" 'E=4 H=4'
for i in 1 2; do st_go "$w" "a$i"; st_until started3 $((4 + i)); done
got="$(holds3)"; st_go "$w" a3; st_until started3 7
eq "group: two runs of one group get together what one outsider of their class gets" "$got, $(holds3)" "2 2, 2 2"
# Eight slots for six: only the ceiling holds the group at three. Each edit of the minimum is reported once by every run
# that has units left, so after two of them each has looked at the raised total at least twice.
st_policy "$s" 'total 8' 'ceiling 3' 'class session 4 min 1' 'default session'; st_until started3 9
seen() { st_has "$1/err" "min $2 " || st_n_min "$1/up" "$3"; }  # <run dir> <min> <its number of units>
for i in 2 3; do
  st_policy "$s" 'total 8' 'ceiling 3' "class session 4 min $i" 'default session'
  st_until seen "$w" "$i" 7; st_until seen "$r" "$i" 4; st_until seen "$q" "$i" 4
done
eq "group: with two slots free the group's runs stay at the ceiling together, and so does the outsider" "$(holds3)" "3 3"
st_go "$w" a1 a2 a3 a4 a5 a6 a7; st_go "$r" b1 b2 b3 b4; st_go "$q" o1 o2 o3 o4; st_end "$X1" "$X2" "$X3"

# --- old --------------------------------------------------------------------------------------------------------------
# Both files are the library's own, less the second line: what the library before groups wrote. The holder joined the group
# above, so its own group can only come from its pid and start time.
s="$WORK/old"; w="$WORK/old.a"; r="$WORK/old.b"; st_policy "$s" 'total 1' "$ST_CLASSES"
AI_DLC_SLOT_GROUP="$GR" st_waiter "$s" "$w"; X1="$ST_W"; st_until [ -e "$w/got" ]
AI_DLC_SLOT_GROUP="$GR" st_waiter "$s" "$r"; X2="$ST_W"; st_until [ -e "$r/nap/1" ]
slotcmd "$s" status > "$WORK/old.new"
own() { read -r -a a < "$1"; printf '%s.%s_%s_%s_%s_%s' "$2" "${a[$3]}" "${a[$(($3 + 1))]}" "${a[$(($3 + 2))]}" "${a[$(($3 + 3))]}" "${a[$(($3 + 4))]}"; } # <file> <pid> <index of the start time>
for f in slots/1 "wait/session.$X2"; do sed -n 1p "$s/slot-pool/$f" > "$WORK/old.line"; cat "$WORK/old.line" > "$s/slot-pool/$f"; done
slotcmd "$s" status > "$WORK/old.st"
o1="$(own "$s/slot-pool/slots/1" "$X1" 4)"; o2="$(own "$s/slot-pool/wait/session.$X2" "$X2" 0)"
eq "old: control: a holder and a waiter of one group are shown with its name" "$(grep -c " group $GR\$" "$WORK/old.new")" 2
eq "old: with no group in its file each is live and heads a group of its own" \
  "$(lines "$WORK/old.st" "  slot 1 live class session run $X1 unit old.a worker - group $o1") $(lines "$WORK/old.st" "  waiter waiting class session run $X2 group $o2")" "1 1"
st_go "$w" free; st_go "$r" all free; st_end "$X1" "$X2"

# --- names ------------------------------------------------------------------------------------------------------------
# The holder's run has no unit left, so it does not wait. The second waiter is of its group, which holds a slot, and the first
# is a group of its own, which holds none: the first is next whatever the start times are. It is stopped after it judged
# itself next and before its link, the instant in which both see name 1 free.
s="$WORK/names"; r="$WORK/names.h"; w="$WORK/names.next"; q="$WORK/names.other"; st_policy "$s" 'total 3' "$ST_CLASSES"
AI_DLC_SLOT_GROUP="$GR" st_run "$s" "$r" session 3 h1 h2 h3; X1="$ST_X"; st_until st_n_is "$r/up" 3
u3="$(st_field "$s" 3 2)"
st_policy "$s" 'total 2' "$ST_CLASSES"
st_waiter "$s" "$w" ln; X2="$ST_W"; st_until [ -e "$w/nap/1" ]
AI_DLC_SLOT_GROUP="$GR" st_waiter "$s" "$q"; X3="$ST_W"; st_until [ -e "$q/nap/1" ]
for u in h1 h2 h3; do [ "$u" = "$u3" ] || st_go "$r" "$u"; done; st_until st_slots_is "$s" 1
: > "$w/go/1"; linking() { [ -e "$w/at-ln" ] || [ -e "$w/nap/2" ]; }; st_until linking
st_step "$q" 1 2 3
files() { local f l=""; for f in "$s"/slot-pool/slots/[1-9]* "$s/slot-pool/slots/.o.$X3".*; do [ ! -e "$f" ] || l="$l ${f##*/}"; done; printf '%s' "$l"; }
got="$(files)"
: > "$w/go/ln"; st_until st_napped "$w" 2; st_step "$q" 4
eq "names: a waiter that is not next writes no slot file while the next one is about to link" "$got; $(st_has "$q/err" 'E=2 H=1 ahead=session' && echo refused)" " 3; refused"
eq "names: the next one then links the free name, the other still has none, and no slot was given back" \
  "$(cat "$w/got" 2>/dev/null);$(files); $(lines "$s/slot-pool/log" 'given back')" "1; 1 3; 0"
st_go "$r" h1 h2 h3; st_go "$w" all free; st_go "$q" all free; st_end "$X1" "$X2" "$X3"

# --- zero -------------------------------------------------------------------------------------------------------------
# The waiter looks only when the cell says so: the run that holds both slots gets its looks first, with a slot free.
s="$WORK/zero"; r="$WORK/zero.h"; w="$WORK/zero.z"; st_policy "$s" 'total 2' "$ST_CLASSES"
st_run "$s" "$r" session 4 h1 h2 h3 h4; X1="$ST_X"; st_until st_n_is "$r/up" 2; st_until st_has "$r/err" 'E=2 H=2'
st_waiter "$s" "$w"; X2="$ST_W"; st_until [ -e "$w/nap/1" ]
st_go "$r" h1; refill() { st_has "$r/err" 'E=2 H=1 ahead=session' || st_n_min "$r/up" 3; }; st_until refill
st_looks "$s" "$r" 2 "$r/up/h3" 'total 2' "$ST_CLASSES"
got="$(st_n "$r/up")"; st_step "$w" 1
eq "zero: the run that freed the slot is refused it while a shell that holds nothing waits, and that shell gets it" \
  "$got $([ -e "$w/got" ] && echo held) $(st_n "$r/up")" "2 held 2"
eq "zero: its first look at the free slot takes it, and the wait is logged once; one that did not wait logs none" \
  "$(lines "$w/err" 'another run took the slot') $(lines "$w/err" 'given back') $(lines "$w/err" 'took a slot after ') $(grep -cE ' session took a slot after [0-9]+s in 1 waits$' "$s/slot-pool/log") $(lines "$WORK/old.a/err" 'took a slot')" "0 0 1 1 0"
st_go "$r" h1 h2 h3 h4; st_go "$w" all free; st_end "$X1" "$X2"

# workers <n>: slots 1 to <n> of $s each name a worker, so the feeder has seen every unit and no slot file changes by itself.
workers() { local n=0; while [ "$n" -lt "$1" ]; do n=$((n + 1)); case "$(st_field "$s" "$n" 3)" in ''|*[!0-9]*) return 1 ;; esac; done; }

# --- record -----------------------------------------------------------------------------------------------------------
# Two waiters of one group, which do not wait for each other, and room for one: the first is stopped before its link, the
# second takes the room, and the first's link goes over the total and is given back.
s="$WORK/record"; r="$WORK/record.h"; w="$WORK/record.p"; q="$WORK/record.q"; st_policy "$s" 'total 3' "$ST_CLASSES"
st_run "$s" "$r" session 3 h1 h2 h3; X1="$ST_X"; st_until workers 3; u3="$(st_field "$s" 3 2)"
st_policy "$s" 'total 2' "$ST_CLASSES"
AI_DLC_SLOT_GROUP="$GR" st_waiter "$s" "$q" ln; X2="$ST_W"; st_until [ -e "$q/nap/1" ]
AI_DLC_SLOT_GROUP="$GR" st_waiter "$s" "$w"; X3="$ST_W"; st_until [ -e "$w/nap/1" ]
for u in h1 h2 h3; do [ "$u" = "$u3" ] || st_go "$r" "$u"; done; st_until st_slots_is "$s" 1
: > "$q/go/1"; st_until [ -e "$q/at-ln" ]; st_step "$w" 1; : > "$q/go/ln"; st_until st_napped "$q" 2
back="$(lines "$s/slot-pool/log" 'given back')"
st_go "$r" h1 h2 h3; st_go "$w" all free; st_go "$q" all free; st_end "$X1" "$X2" "$X3"
st_until st_slots_is "$s" 0 # the feeder can outlive xargs by one poll; a slot's line is written before the slot goes
eq "record: one line for each unit that is over, all fields well formed, and none for the slot given back" \
  "$back; $(sed -nE 's/^[0-9]{10,} [0-9]+[.][^ ]+ session ([^ ]+) [0-9]+ 2 [0-9]+ (unit|lost|one)$/\1 \2/p' "$s/slot-pool/done" | sort | tr '\n' ' '); $(lines "$s/slot-pool/done" " $GR session record.") of $(grep -c . "$s/slot-pool/done")" \
  "1; h1 unit h2 unit h3 unit record.p one record.q one ; 2 of 5"

# --- polls ------------------------------------------------------------------------------------------------------------
s="$WORK/polls"; r="$WORK/polls.h"; w="$WORK/polls.one"; st_policy "$s" 'total 2' "$ST_CLASSES"
st_run "$s" "$r" session 2 h1 h2; X1="$ST_X"; st_until st_n_is "$r/up" 2
st_until workers 2
st_policy "$s" 'total 1' "$ST_CLASSES"
st_waiter "$s" "$w"; X2="$ST_W"; st_until [ -e "$w/nap/1" ]; st_step "$w" 1 2 3 4 5
st_go "$r" h1; st_until st_slots_is "$s" 1; st_step "$w" 6 7 8 9 10
st_policy "$s" 'total 1' 'ceiling 9' "$ST_CLASSES"; st_step "$w" 11 12 13 14 15 16 17 18 19
eq "polls: one waiting shell: four short looks, then long ones, until the reading changes and until the policy does" \
  "$(st_naps "$w")" "0.25 0.25 0.25 0.25 1 1 0.25 0.25 0.25 0.25 1 0.25 0.25 0.25 0.25 1 1 1 1 1 "
# The start, the ended unit, the edited policy, and the look that comes four seconds after that one.
eq "polls: those twenty looks ran ps over the pool four times" "$(grep -c . "$w/ps")" 4
st_go "$r" h2; st_go "$w" all free; st_end "$X1" "$X2"
# A dead pid in a slot that is still held: the feeder is killed, its unit runs on.
s="$WORK/polls3"; r="$WORK/polls3.h"; w="$WORK/polls3.one"; st_policy "$s" 'total 1' "$ST_CLASSES"
st_run "$s" "$r" session 1 h1; X1="$ST_X"; st_until workers 1
fd="$(st_field "$s" 1 0)"; kill -KILL "$fd"; st_until st_gone "$fd"
st_waiter "$s" "$w"; X2="$ST_W"; st_until [ -e "$w/nap/1" ]; st_step "$w" 1 2 3 4 5 6 7 8
eq "polls: with a killed feeder's unit in the slot nine looks run ps at the start and once more after four seconds" "$(grep -c . "$w/ps")" 2
st_go "$r" h1; st_go "$w" all free; st_end "$X1" "$X2"
s="$WORK/polls2"; w="$WORK/polls2.f"; st_policy "$s" 'total 2' "$ST_CLASSES"
ST_GATE="$w" st_run "$s" "$w" session 4 f1 f2 f3 f4; X1="$ST_X"; st_until st_n_is "$w/up" 2; st_until [ -e "$w/nap/1" ]; st_step "$w" 1 2 3 4 5
st_go "$w" f1; f1_over() { [ -e "$w/done/f1" ] && [ ! -s "$w/k/f1.k" ]; }; st_until f1_over; st_step "$w" 6
eq "polls: a feeder: the same, until a unit of its own ends" "$(st_naps "$w")" "0.25 0.25 0.25 0.25 1 1 0.25 "
st_go "$w" all f2 f3 f4; st_end "$X1"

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

# --- late -------------------------------------------------------------------------------------------------------------
# The processor count is the cell's own. Each edit of the minimum is reported once, so after two of them the run has looked at
# the raised ceiling at least twice; a slot is held before its unit shows, so the slots are what is counted.
s="$WORK/late"; r="$WORK/late.r"; st_policy "$s" 'total 4' 'ceiling 1' 'class session 4 min 1' 'default session'
getconf() { echo 4; }
st_run "$s" "$r" session "" a1 a2 a3 a4; X1="$ST_X"; st_until [ -e "$r/up/a1" ]
unset -f getconf
st_policy "$s" 'total 4' 'ceiling 1' 'class session 4 min 2' 'default session'; st_until seen "$r" 2 4
got="$(st_slots "$s")"
for i in 3 4 5; do st_policy "$s" 'total 4' 'ceiling 2' "class session 4 min $i" 'default session'; st_until seen "$r" "$i" 4; done
eq "late: a run that names no width follows a ceiling raised after it started" "$got $(st_slots "$s")" "1 2"
st_go "$r" a1 a2 a3 a4; st_end "$X1"
got="$(export AI_DLC_VERDICT_STORE="$s"; getconf() { echo 5; }; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; fx_inproc "$SLOT_LIB_PATH"; slot_width ""; fx_inproc "$SLOT_LIB_PATH"; slot_width 7)"
eq "late: with no width named the launch width is the processor count, and a width that is named stays" "${got//$'\n'/ }" "5 7"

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
eq "lost: and its release is recorded as one whose pid was never seen" "$(grep -cE '^[0-9]+ [^ ]+ session a1 [0-9]+ 1 [0-9]+ lost$' "$s/slot-pool/done")" 1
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

# --- pool-run ---------------------------------------------------------------------------------------------------------------
# core/scripts/pool-run.sh in process, in a subshell of its own. `prun <out> [NAME=value | -NAME]... : <its arguments>` sets
# or unsets each name first; stderr goes to <out>.err. HOME is a scratch one whose pool has two slots unless the cell says
# otherwise, and the child reports what it was given.
PR_CELLS=0
if [ -z "$POOL_RUN" ]; then
  ! fx_dist_layout "$HERE" || broken "no pool-run.sh beside $SLOT_LIB_PATH"
  echo "  PENDING  slot-pool: pool-run.sh is not installed here yet, so its cells checked nothing"
else
PR_CELLS=20
echo "HERMETIC-CONSUMED $POOL_RUN"
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$POOL_RUN" || broken "$POOL_RUN lacks the source guard"
# shellcheck source=/dev/null
. "$POOL_RUN" || broken "cannot source $POOL_RUN"
fx_inproc "$POOL_RUN"
P="$WORK/poolrun"; s="$P/home/.cache/ai-dlc/verdicts"; mkdir -p "$P"; st_policy "$s" 'total 2' "$ST_CLASSES"
cat > "$P/child.sh" <<'CHILD' # <pool's store> <exit status>
v() { eval "[ -z \"\${$1+x}\" ] && printf '%s' - || printf '[%s]' \"\${$1-}\""; }
printf 'store %s group %s class %s depth %s|' "$(v AI_DLC_VERDICT_STORE)" "$(v AI_DLC_SLOT_GROUP)" "$(v AI_DLC_SLOT_CLASS)" "$(v PREPUSH_POOL_DEPTH)"
for f in "$1"/slot-pool/slots/[1-9]*; do [ ! -e "$f" ] || { read -r _ c u _ < "$f"; printf 'slot %s %s|' "$c" "${u%%_*}"; }; done
read -r x; printf 'stdin %s\n' "$x"
exit "$2"
CHILD
prun() {
  local o="$1"; shift
  ( trap - EXIT; unset PREPUSH_POOL_DEPTH; export HOME="$P/home"
    while [ "$1" != : ]; do case "$1" in -*) unset "${1#-}" ;; AT=*) cd "${1#AT=}" || exit 125 ;; *) export "${1?}" ;; esac; shift; done
    shift; fx_inproc "$POOL_RUN"; pr_main "$@" ) > "$o" 2> "$o.err"
}
left() { printf '%s held, %s waiting' "$(st_slots "$s")" "$(st_n "$s/slot-pool/wait")"; }
# Two scratch trees, one of each layout, each with a fixture `stub` that is the child above.
for l in core/scripts:core/fixtures:.git scripts/ai-dlc:tests/fixtures:.claude; do
  t="${l%%:*}"; u="${l#*:}"; w="$P/${t%%/*}"
  mkdir -p "$w/$t" "$w/${u%:*}/stub" "$w/${u#*:}" "$w/docs/deep"
  cp "$SLOT_LIB_PATH" "$POOL_RUN" "$w/$t/"; cp "$P/child.sh" "$w/${u%:*}/stub/run.sh"
done
W1="$(cd "$P/core" && pwd -P)"; W2="$(cd "$P/scripts" && pwd -P)"

prun "$P/a" AI_DLC_VERDICT_STORE="$P/priv" PR_SCRIPT_DIR="$W1/core/scripts" AT="$W1/docs/deep" : stub "$s" 7 <<< hello; rc=$?
eq "pool-run: a fixture holds one slot of HOME's pool, keeps its private store, reads its stdin, and its status comes back" \
  "$rc $(cat "$P/a")" "7 store [$P/priv] group - class - depth [1]|slot session stub|stdin hello"
eq "pool-run: the slot is freed afterwards, with one line in done, and the private store is never made" \
  "$(left) $(cut -d' ' -f3,4,8 "$s/slot-pool/done") $([ -e "$P/priv" ] && echo made)$(cat "$P/a.err")" "0 held, 0 waiting session stub one "
prun "$P/b" PR_SCRIPT_DIR="$W2/scripts/ai-dlc" AI_DLC_PROJECT_ROOT="$W2" : stub "$s" 0 <<< hello; rc=$?
eq "pool-run: the installed layout, its root named by AI_DLC_PROJECT_ROOT" "$rc $(cat "$P/b")" "0 store - group - class - depth [1]|slot session stub|stdin hello"

prun "$P/c" AI_DLC_VERDICT_STORE= AI_DLC_SLOT_GROUP= AI_DLC_SLOT_CLASS=expedite : -- bash "$P/child.sh" "$s" 0 <<< x
eq "pool-run: a command holds one slot of the caller's class; an empty store and group stay empty" "$(cat "$P/c")" \
  "store [] group [] class [expedite] depth [1]|slot expedite bash|stdin x"
prun "$P/d" AI_DLC_SLOT_GROUP=77.abc AI_DLC_SLOT_CLASS= : -- bash "$P/child.sh" "$s" 0 <<< x
eq "pool-run: an empty class means session and stays empty; a set group and an unset store stay as they were" "$(cat "$P/d")" \
  "store - group [77.abc] class [] depth [1]|slot session bash|stdin x"

# No slot: the child still runs, with depth 1 or what it was, and one line says why. The world of the cells above, one
# property apart each time.
bare() { # <label> <reason> <depth> [NAME=value | -NAME]...
  local l="$1" y="$2" d="$3"; shift 3
  prun "$P/e" "$@" : -- bash "$P/child.sh" "$s" 3 <<< x; rc=$?
  eq "pool-run: $l: no slot, the child runs, one line" "$rc $(cat "$P/e")|$(cat "$P/e.err")" \
    "3 store ${ST:--} group - class - depth [$d]|stdin x|$y"
}
no='pool-run: running without a worker slot:'
bare "inside a pool worker" "$no this run is inside a pool worker" 1 PREPUSH_POOL_DEPTH=1
bare "at depth 2, which stays 2" "$no this run is inside a pool worker" 2 PREPUSH_POOL_DEPTH=2
bare "switched off" "$no AI_DLC_SLOT_POOL=off" 1 AI_DLC_SLOT_POOL=off
bare "no policy" "$no no slot pool policy on this box" 1 HOME="$P/nohome"
bare "no HOME" "$no no slot pool policy on this box" 1 -HOME
bare "no library" "$no no slot-pool.sh in $P" 1 PR_SCRIPT_DIR="$P"
st_policy "$P/bad" 'total many'
ST="[$P/bad]" bare "a policy that does not parse" "slot pool: off for this run: $P/bad/slot-pool/policy: line 1 does not parse: total many" 1 AI_DLC_VERDICT_STORE="$P/bad"

prun "$P/f" : -- bash -c 'kill -TERM $$'; rc=$?
eq "pool-run: a child killed by a signal gives 128+n and its slot is freed" "$rc $(left)" "143 0 held, 0 waiting"

n="$(grep -c '' "$s/slot-pool/done")"
prun "$P/g" PR_SCRIPT_DIR="$W1/core/scripts" AT="$W1" : a/b; rc=$?
prun "$P/h" PR_SCRIPT_DIR="$W1/core/scripts" AT="$W1" : nosuch; rc="$rc $?"
eq "pool-run: a name with a slash or with no run.sh is refused and no slot is taken" \
  "$rc $(cat "$P/g.err" "$P/h.err" | tr '\n' '|') $(($(grep -c '' "$s/slot-pool/done") - n))" \
  "2 2 pool-run: 'a/b' is not a fixture name|pool-run: no fixture nosuch under $W1| 0"
( cd "$W1" && HOME="$P/home" FXCELL=cli-foreign bash "$POOL_RUN" stub "$s" 0 ) > "$P/i" 2>&1; rc=$?
eq "pool-run: the program refuses to run another tree's fixture" "$rc $(cat "$P/i")" \
  "2 pool-run: $PR_SCRIPT_DIR is not the scripts directory of $W1; run that tree's own copy"

# One slot. A command that starts a program that calls pool-run: at depth 0 the inner one would wait for ever for the slot the
# outer one holds, and the library cannot tell, for the holder is not its parent.
st_policy "$s" 'total 1' "$ST_CLASSES"
printf '. "$1"; . "$2"; fx_inproc "$2"; shift 2; pr_main -- bash "$@"\n' > "$P/nest.sh"
prun "$P/j" : -- bash -c 'bash "$@"; exit "$?"' _ "$P/nest.sh" "$HERE/../lib/mutant.sh" "$POOL_RUN" "$P/child.sh" "$s" 4 <<< x; rc=$?
eq "pool-run: a pool-run inside a pool-run ends at total 1, on the outer one's slot" "$rc $(cat "$P/j")" \
  "4 store - group - class - depth [1]|slot session bash|stdin x"

# A holder and a waiter, each step ended by the cell. The holder is sent a TERM while its child runs.
printf ': > "$1.up"; until [ -e "$1.go" ]; do sleep 0.1; done; : > "$1.over"\n' > "$P/hold.sh"
pbg() { set -m; prun "$@" & X="$!"; set +m; ST_LIVE="$ST_LIVE $X"; }
waits() { [ "$(st_n "$s/slot-pool/wait")" = 1 ] && [ -s "$1.err" ]; }
pbg "$P/k" AT="$P" : -- bash hold.sh k; X1="$X"; st_until [ -e "$P/k.up" ]
pbg "$P/l" AT="$P" : -- bash hold.sh l; X2="$X"; st_until waits "$P/l"
kill -TERM "$(st_field "$s" 1 0)" # the shell that holds the slot, pool-run itself
eq "pool-run: with every slot held it waits, says so first, and has not started its child" "$([ -e "$P/l.up" ] && echo started)$(head -n 1 "$P/l.err")" \
  "pool-run: bash hold.sh l has not started; waiting for a worker slot (1 of 1 busy). Run it in the background or with a longer tool timeout."
: > "$P/k.go"; st_end "$X1"
eq "pool-run: a TERM sent to it alone acts when its child has ended" "$ST_RC $([ -e "$P/k.over" ] && echo over)" "143 over"
st_until [ -e "$P/l.up" ]; u="$(left)"; : > "$P/l.go"; st_end "$X2"
eq "pool-run: the freed slot starts the waiter, which frees it in turn" "$u, $ST_RC $(left)" "1 held, 0 waiting, 0 0 held, 0 waiting"
st_policy "$s" 'total 0' "$ST_CLASSES"
pbg "$P/m" : -- sh -c :; X1="$X"; st_until waits "$P/m"; u="$(head -n 1 "$P/m.err")"
st_policy "$s" 'total 1' "$ST_CLASSES"; st_end "$X1"
eq "pool-run: with no slots in the pool it says that it waits for the total to be raised, and then runs" "${u##*timeout. } $ST_RC" \
  "The pool has no slots now: this waits until its total is raised. 0"
fi

# --- the hook ---------------------------------------------------------------------------------------------------------
POOL="$WORK/pool-span.sh"
if ! pool_span "$HOOK" "$POOL" FIXTURE_POOL || ! grep -q 'slot_feed ' "$POOL"; then
  ! fx_dist_layout "$HERE" || broken "$HOOK has no FIXTURE_POOL span that calls slot_feed"
  echo "  PENDING  slot-pool: this pre-push hook predates the slot pool, so its six cells checked nothing"
  report_end slot-pool $((54 + PR_CELLS))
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

# The width the hook settles on when none is named, asked of its own pool_slots_on.
width_of() { # <world> <depth>
  ( cd "$1" && export AI_DLC_VERDICT_STORE="$1.verdicts" PREPUSH_POOL_DEPTH="$2" || exit 1
    getconf() { echo 5; }
    . ./.githooks/pre-push > /dev/null 2>&1; pool_slots_on 2> /dev/null; printf '%s' "$FIXTURE_JOBS" )
}
eq "hookwidth: with no width named the hook runs 12 wide with no policy, 2 inside another pool, and the processor count with the pool on" \
  "$(width_of "$WORK/h.off" 0) $(width_of "$WORK/h.depth" 1) $(width_of "$WORK/h.wide" 0)" "12 2 5"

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

report_end slot-pool $((62 + PR_CELLS))
