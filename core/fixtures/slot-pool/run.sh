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
#   takeover a take-over abandoned by a dead run, its pid now another process's, is shown as dead and does not lose the slot; a
#            starting run leaves the row behind it for the claim
#   begin    what a starting run tidies: the rows of runs that are gone, inside and above the slots in force, and an old `log` and `done`
#   trim     which first line makes a file move, and that no line is lost when two runs move it at once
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
# THE TUNER'S CELLS (a box, a clock and a timing line of the cell's own; lib.sh st_box)
#   tune     the rule: where the total starts, what raises it, what lowers it, by how much, where it stops, and what is no reading
#   unused   a box with a whole processor unused over the interval is not lowered, whatever the loop says; what is no count of that,
#            where the loop decides alone, and the readers of the box's own counters
#   tunesw   what takes the tuner's total out of force and that it comes back: tuning off, a total of 0, a record that does not
#            parse, holds, a run of a library that does not tune, the pool's own off
#   tick     one reading an interval, whoever takes it
#   held     a shell that holds one slot reads too, in a background shell that ends with the slot; a number that is no running
#            child of the shell gets no signal
#   box      the processor count, a control group's quota included
#   first    the first policy where no store is named, a home that cannot be written, a second machine on one home
#   over     a claim that puts its class over the max is given back
#   live     a release goes first at a tuned total; a shell that waits for its one slot tunes too
# THE HOOK CELLS (run_fixtures of the shipped pre-push hook's FIXTURE_POOL span in a consumer-layout world)
#   same     one declared stub, pool off / one slot / four slots: the stored verdict and the counted start log are equal
#   nopol    no policy file: the pool's whole output equals that of a world with no slot-pool.sh at all, and names no pool
#   depth    inside another pool no slot is taken, whatever the policy says
#   badpol   an invalid policy at start: the pool is off with one line and the suite still runs
#   hookwidth  the width the hook settles on when none is named, and what its step title says: pool off, inside another pool, pool on
#   hookunits  with the pool on and no width named the suite starts a worker for each unit
#   hookcold the hook starts a pool only where no store is named, the library is there and nothing switched it off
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
got="$(export AI_DLC_VERDICT_STORE="$s"; getconf() { echo 5; }; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; fx_inproc "$SLOT_LIB_PATH"; slot_width ""; fx_inproc "$SLOT_LIB_PATH"; slot_width "" 40; fx_inproc "$SLOT_LIB_PATH"; slot_width 3 40)"
eq "late: with no width named the launch width is the processor count, or the number of units when that is given; a width that is named stays" "${got//$'\n'/ }" "5 40 3"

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
( export AI_DLC_VERDICT_STORE="$s"; fx_inproc "$SLOT_LIB_PATH"; slot_init seed && { fx_inproc "$SLOT_LIB_PATH"; slot_take_one gone; st_left; } )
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
  fx_inproc "$SLOT_LIB_PATH"; slot_init seed && { fx_inproc "$SLOT_LIB_PATH"; slot_take_one held; } && st_left && : > "$WORK/start.up"; st_until [ -e "$WORK/start.go" ] ) 2> "$WORK/start.err" & SP1=$!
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
s="$WORK/cmd"; p="$s/slot-pool/policy"; mkdir -p "$s/slot-pool"; : > "$s/slot-pool/tune-off" # so the totals are the policy's on any box
check1() { local o; o="$(slotcmd "$1" check)"; printf '%s' "${o%%$'\n'*}"; } # <store>: the first line of `check`; the second depends on this box
slotcmd "$s" set total 12 > "$WORK/cmd.out" 2>&1; rc=$?
slotcmd "$s" set hold 4 other run >> "$WORK/cmd.out" 2>&1 && slotcmd "$s" set hold 5 other run >> "$WORK/cmd.out" 2>&1 \
  && slotcmd "$s" set class session 4 min 2 max 6 >> "$WORK/cmd.out" 2>&1; rc="$rc $?"
eq "cmd: set creates the policy and replaces one line at a time" \
  "$rc $(check1 "$s") $(lines "$p" 'hold 5 other run') $(lines "$p" 'hold ') $(lines "$p" 'class session 4 min 2 max 6')" \
  "0 0 ok: 7 slots (total 12, on hold 5) 1 1 1"
cp "$p" "$WORK/cmd.before"
slotcmd "$s" set class session 4 min 3 max 1 > "$WORK/cmd.bad" 2>&1; rc=$?
if [ "$rc" = 1 ] && st_has "$WORK/cmd.bad" 'refused, the policy is unchanged' && cmp -s "$p" "$WORK/cmd.before"; then ok "cmd: an edit that does not parse is refused and the file keeps its bytes"
else bad "cmd: rc $rc, $(cat "$WORK/cmd.bad")"; fi
slotcmd "$s" unset hold other run > "$WORK/cmd.un" 2>&1
eq "cmd: unset removes the line it names" "$(check1 "$s")" "ok: 12 slots (total 12, on hold 0)"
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
PR_CELLS=23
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
  ( trap - EXIT; unset PREPUSH_POOL_DEPTH; export HOME="$P/home"; st_box 5 c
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
ST="[$P/none]" bare "a store its caller named, no policy anywhere" "$no no slot pool policy on this box" 1 HOME="$P/nohome" AI_DLC_VERDICT_STORE="$P/none"
u="$([ -e "$P/none" ] || [ -e "$P/nohome" ] || echo untouched)"; prun "$P/n" HOME="$P/nohome" : -- bash "$P/child.sh" "$P/nohome/.cache/ai-dlc/verdicts" 0 <<< x
eq "pool-run: that wrote nothing; with no store named the first run writes the policy and holds a slot of the new pool" \
  "$u $(cat "$P/n")$(cat "$P/n.err") $(sed -n 1p "$P/nohome/.cache/ai-dlc/verdicts/slot-pool/policy")" "untouched store - group - class - depth [1]|slot session bash|stdin x total 5"
bare "a home that cannot be written" "$no the pool's first policy cannot be written" 1 HOME="$P/child.sh"
st_policy "$P/said/.cache/ai-dlc/verdicts" 'total 2' off
bare "a policy that says off" "$no the pool's policy says off" 1 HOME="$P/said"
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
  "2 pool-run: $PR_SCRIPT_DIR is not the scripts directory of $W1; cd into the tree you mean to test and run its own copy"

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

# --- tune -------------------------------------------------------------------------------------------------------------
# Each cell is one run of the feeder's own loop on a box of its own (lib.sh st_tune): no time passes that the cell did not name.
# What it prints is the total in force after each interval of 30 seconds. `log` lines: old, new, the reading, slots held, slots in
# force. st_from leaves `auto` as a tuner would have; the policy's total is always another number than the one expected.
ST_LIST="$WORK/t.list"; awk 'BEGIN { for (i = 1; i <= 200; i++) print "u" i }' > "$ST_LIST"
auto() { printf '%s\n' "$1" > "$s/slot-pool/auto"; }
rec() { cat "$s/slot-pool/auto"; }
# The holder and the waiter of an older library are another run's files less the third line.
old() { sed -n 1,2p "$1" > "$1.n"; mv -f "$1.n" "$1"; }
sc() { slotcmd "$s" "$@" > /dev/null; }
s="$WORK/t.start"; st_on "$s" 'total 4' "$ST_CLASSES"
eq "tune: the first start on a box is at the processor count, not at the policy's total, and the first reading writes the tuner's record" \
  "$(st_tune "$s" 30 40 e '=[ -e "$s/slot-pool/auto" ] || printf "no record "' w =rec) $(st_moves "$s")" "30 no record 27 total 27 56666667 DOWN 30 27 waited 30 30;"
eq "tune: a later run that starts alone, on what is now a box of eight, begins at that total" "$(ST_DAY=1 st_tune "$s" 8 40 e =rec)" "27 total 27 56666667"
(st_box 8 c; slotcmd "$s" set total 7) > "$WORK/t.set7" # on the box whose pool it is
eq "tune: a total typed by hand between two runs changes neither the total in force nor the record, and says so" \
  "$(ST_DAY=2 st_tune "$s" 8 40 e =rec) $(sed -n 's/^  \(total .*\)/\1/p' "$WORK/t.set7") $(grep -c "^tuning is on: the tuner.s total, 27, stays in force, and the line above applies only while tuning is off" "$WORK/t.set7")" "27 total 27 56666667 total 7 1"
s="$WORK/t.oldset"; st_from "$s" 9; st_held "$s" 1 session; old "$s/slot-pool/slots/1"
typed() { (st_box 8 c; slotcmd "$s" "$@") | grep -v '^policy \|^  ' | tr '\n' '|'; }
got="$(typed set total 7) $(typed check)"; : > "$s/slot-pool/tune-off"
eq "tune: where the typed total does apply, under a live run of an older version or with tuning off, the command says that, and check agrees" "$got $(typed set total 6)" \
  "tuning held: a run of an older version is live (the policy's total, 7, applies)| ok: 7 slots (total 7, on hold 0)|tuning held: a run of an older version is live (the policy's total, 7, applies)| tuning off: set tune off (the policy's total, 6, applies)|"
s="$WORK/t.free"; st_from "$s" 10
eq "tune: with slots free a reading is taken all the same, one an interval, and one that waited lowers the total" \
  "$(st_tune "$s" 30 2 w w '=printf "%s " "$ST_LOOPS"' '!:' '!:' '=printf "%s " "$ST_LOOPS"' =rec) $(st_moves "$s")" "9 8 2 2 total 8 56666668 DOWN 10 9 waited 2 10;DOWN 9 8 waited 2 9;"
s="$WORK/t.full"; st_from "$s" 8
eq "tune: so does each one at a full pool" "$(st_tune "$s" 30 30 w w =rec) $(st_moves "$s")" "7 6 total 6 56666668 DOWN 8 7 waited 8 8;DOWN 7 6 waited 7 7;"
s="$WORK/t.over"; st_from "$s" 4
eq "tune: and while more slots are held than the lowered total allows" "$(st_tune "$s" 30 30 =ST_KEEP=1 w w) $(st_moves "$s")" "3 2  DOWN 4 3 waited 4 4;DOWN 3 2 waited 4 3;"
s="$WORK/t.up"; st_from "$s" 2
eq "tune: one clear reading raises the total when every slot is in use though no run waits; not while one is free, and again once it is taken" \
  "$(st_tune "$s" 30 2 '=printf "%s waiting " "$(st_n "$s/slot-pool/wait")"' c c c '!st_held "$s" 3 session' c =rec) $(st_moves "$s")" \
  "0 waiting 3 3 3 4 total 4 56666670 UP 2 3 clear 2 2;UP 3 4 clear 3 3;"
s="$WORK/t.above"; st_on "$s" 'total 3' "$ST_CLASSES"
eq "tune: it climbs past the processor count for as long as the run fills the slots, and stays one above what that can use" \
  "$(st_tune "$s" 4 8 e cx7 =rec) $(st_moves "$s")" "4 5 6 7 8 9 9 9 total 9 56666673 UP 4 5 clear 4 4;UP 5 6 clear 5 5;UP 6 7 clear 6 6;UP 7 8 clear 7 7;UP 8 9 clear 8 8;"
awk 'NR <= 12' "$ST_LIST" > "$WORK/t.list12"; s="$WORK/t.units"; st_on "$s" 'total 3' "$ST_CLASSES"
eq "tune: one run with twelve units and no width named does so by itself" "$(ST_LIST="$WORK/t.list12" st_tune "$s" 4 units e cx3)$(st_moves "$s")" \
  "4 5 6 7 UP 4 5 clear 4 4;UP 5 6 clear 5 5;UP 6 7 clear 6 6;"
s="$WORK/t.one"; st_on "$s" 'total 5' "$ST_CLASSES"
eq "tune: a box of one processor starts at one and rises" "$(st_tune "$s" 1 30 e c c =rec) $(st_moves "$s")" "1 2 3 total 3 56666668 UP 1 2 clear 1 1;UP 2 3 clear 2 2;"
s="$WORK/t.floor"; st_from "$s" 3
eq "tune: under steady queueing the total goes to one and stays there" "$(st_tune "$s" 30 30 wx4 =rec) $(st_moves "$s")" "2 1 1 1 total 1 56666670 DOWN 3 2 waited 3 3;DOWN 2 1 waited 2 2;"
s="$WORK/t.floor2"; st_from "$s" 3 'hold 2 other work'
eq "tune: so it does under a hold, with one slot in force throughout, and taking the hold away leaves the record alone" \
  "$(st_tune "$s" 30 30 e w e w e w e '!sc unset hold' e =rec) $(st_moves "$s")" "1 2 1 1 1 1 1 1 total 1 56666669 DOWN 3 2 waited 1 1;DOWN 2 1 waited 1 1;"
s="$WORK/t.step"; st_from "$s" 16
eq "tune: a step is an eighth of the total" "$(st_tune "$s" 30 30 c w w =rec) $(st_moves "$s")" "18 16 14 total 14 56666669 UP 16 18 clear 16 16;DOWN 18 16 waited 18 18;DOWN 16 14 waited 16 16;"
s="$WORK/t.alt"; st_from "$s" 4
eq "tune: and at least one; readings that alternate move the total every time, and the record holds the total and the interval, nothing else" \
  "$(st_tune "$s" 30 30 w c w c =rec) $(st_moves "$s")" "3 4 3 4 total 4 56666670 DOWN 4 3 waited 4 4;UP 3 4 clear 3 3;DOWN 4 3 waited 4 4;UP 3 4 clear 3 3;"
s="$WORK/t.ceil"; st_from "$s" 3 'ceiling 2'
eq "tune: slots that a ceiling keeps a run from taking are free ones" "$(st_tune "$s" 30 30 c c '!sc unset ceiling' c =rec) $(st_moves "$s")" "3 3 4 total 4 56666669 UP 3 4 clear 3 3;"
# Short units: one ends in every pause, so its slot is over when the loop looks again.
s="$WORK/t.short"; st_from "$s" 4
eq "tune: a slot whose unit ended in the pause is in use for the reading that follows" "$(st_tune "$s" 30 30 '!st_ends' =st_ends c =st_ends c =st_ends w)$(st_moves "$s")" \
  "5 6 5 UP 4 5 clear 4 4;UP 5 6 clear 5 5;DOWN 6 5 waited 6 6;"
# gone <slot>...: rows of runs that are gone, the fixture's own pid under another start time. They come once the run has begun, for one
# that starts removes them.
gone() { local i; for i in "$@"; do printf '%s session x - Mon Jan 1 00:00:00 2001\n%s.x\ntune\n' "$$" "$$" > "$s/slot-pool/slots/$i"; done; }
s="$WORK/t.dead"; st_from "$s" 4
eq "tune: slots of runs that are gone are not in use, as many of them as there are slots in force" \
  "$(st_tune "$s" 30 1 '!gone 2 3 4 5 6' c c '=printf "%s %s " "$ST_LOOPS" "$SP_H"' =rec) $(st_slots "$s") $(st_moves "$s")" "4 4 2 1 total 4 56666668 6 "
s="$WORK/t.bad"; st_from "$s" 2; got="$(st_tune "$s" 30 30 c '0,163 0,150 0,010' 'no numbers' '' '0.163 0.150' c)"
eq "tune: a timing that does not parse is no reading and is said once" "$got$(lines "$s/slot-pool/log" 'the timing does not parse')" "3 3 3 3 3 4 1"
got="$( (export AI_DLC_VERDICT_STORE="$WORK/t.real"; st_policy "$WORK/t.real" 'total 1' "$ST_CLASSES"; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; SP_ME=$$; SP_TX=0
  SP_SM=""; st_lib sp_sample "$WORK/t.real/f"; [ "$SP_SM" != waited ] || SP_SM=clear; grep -cE '^[0-9]+[.][0-9]{3} [0-9]+[.][0-9]{3} [0-9]+[.][0-9]{3}$' "$WORK/t.real/f"; printf '%s ' "$SP_SM"; printf '%s' "${TIMEFORMAT-unset}") 2>/dev/null)"
eq "tune: the shipped loop writes a line the shipped reader takes, and leaves the caller's time format alone" "${got//$'\n'/ }" "1 clear unset"

# --- unused -----------------------------------------------------------------------------------------------------------
# The first reading of a run has no count from the interval before it. Log: old, new, the reading, held, in force, processors unused.
s="$WORK/u.full"; st_from "$s" 8
eq "unused: with one processor or more unused a loop that waited raises a full pool, with less it lowers it, and with no count before it it moves nothing" \
  "$(st_tune "$s" 30 30 =ST_FREE=70 w w =ST_FREE=9 w =ST_FREE=10 w =ST_FREE=0 w =rec) $(st_reads "$s")" \
  "8 9 8 9 8 total 8 56666671 STAY 8 8 waited 8 8 -;UP 8 9 free 8 8 7.0;DOWN 9 8 waited 9 9 0.9;UP 8 9 free 8 8 1.0;DOWN 9 8 waited 9 9 0.0;"
s="$WORK/u.part"; st_from "$s" 8
eq "unused: with slots free it leaves the total where it is" "$(st_tune "$s" 30 2 =ST_FREE=70 w w) $(st_reads "$s")" "8 8  STAY 8 8 waited 2 8 -;STAY 8 8 free 2 8 7.0;"
s="$WORK/u.clear"; st_from "$s" 8
eq "unused: none of it lowers nothing by itself, and a clear loop raises with no count before it" "$(st_tune "$s" 30 30 =ST_FREE=0 c c) $(st_reads "$s")" "9 10  UP 8 9 clear 8 8 -;UP 9 10 clear 9 9 0.0;"
s="$WORK/u.alone"; st_from "$s" 8
eq "unused: where it cannot be read, or the run may not use the whole box, the loop decides alone" \
  "$(st_tune "$s" 30 30 w =ST_FREE=70 w w =SP_LIM=1 w '=[ -e "$s/slot-pool/idle" ] && printf "count "') $(st_reads "$s")" \
  "7 7 8 7 count  DOWN 8 7 waited 8 8 -;STAY 7 7 waited 7 7 -;UP 7 8 free 7 7 7.0;DOWN 8 7 waited 8 8 -;"
s="$WORK/u.count"; st_from "$s" 8
idle() { printf '%s\n' "$1" > "$s/slot-pool/idle"; }
eq "unused: an older count, a damaged one and one from a box that has restarted since are no count; counters that stand still leave it to the loop" \
  "$(st_tune "$s" 30 2 =ST_FREE=70 w '=SECONDS=$((SECONDS + 30))' w '=idle "56666669 5"' w '=idle "56666670 1 2 3"' w '=idle "56666671 x 9"' w '=idle "56666672 $((ST_TI + 30000)) $((ST_TA + 100000))"' w w '=sp_ticks() { SP_TI=5; SP_TA=9; }' w w)$(st_reads "$s" | tr ';' '\n' | awk '{ printf "%s%s ", $1, $NF }')" \
  "8 8 8 8 8 8 8 8 7 STAY- STAY- STAY- STAY- STAY- STAY- STAY7.0 STAY- DOWN- "
# The shipped readers. Linux's is given files of its own, macOS's a python3 that only prints; the stub in /usr/bin is never run.
mkdir -p "$WORK/proc/self" "$WORK/py/usr/bin" "$WORK/nopy"; echo 'cpu  10 5 5 100 20 1 2 3 90 90' > "$WORK/proc/stat"; echo 'cpu0 1 2 3 4 5 6 7 8 9 9' > "$WORK/nopy/stat"
printf '#!/bin/bash\necho 7 21\n' > "$WORK/py/python3"; cp "$WORK/py/python3" "$WORK/py/usr/bin/python3"; chmod +x "$WORK/py/python3" "$WORK/py/usr/bin/python3"
ticks() { SP_PY=""; st_lib sp_ticks; printf '%s:%s:%s ' "$?" "$SP_TI" "$SP_TA"; }
eq "unused: Linux's counters count a wait for a disk as unused and a guest's time once; a file with no total is no count" \
  "$( (SP_PROC="$WORK/proc"; ticks; SP_PROC="$WORK/nopy"; ticks) 2>&1)" "0:120:146 1:: "
eq "unused: macOS's come from python3, from the developer tools' one where the one found may be the stub, and from none otherwise" \
  "$( (SP_PROC="$WORK/none"; PATH="$WORK/py:$PATH"; ticks
    command() { if [ "$*" = '-v python3' ]; then echo /usr/bin/python3; else builtin command "$@"; fi; }; xcode-select() { echo "$WORK/py"; }; ticks
    xcode-select() { return 2; }; ticks; printf '%s ' "$SP_PY"; command() { return 1; }; ticks) 2>&1)" "0:7:21 0:7:21 1:: - 1:: "

# --- tunesw -----------------------------------------------------------------------------------------------------------
# What takes the tuner's total out of force, and that it is back afterwards. Every line starts from a total of 9 the run has just
# reached from 8, under a policy total of 5.
tuned9() { local s="$1"; shift; st_on "$s" 'total 5' "$ST_CLASSES"; auto 'total 8 0'; st_tune "$s" 30 30 c "$@"; } # <store> <step>...
s="$WORK/t.off"
eq "tunesw: with tuning off the policy's total applies at once and nothing is read; switched on again the tuner's last total is back" \
  "$(tuned9 "$s" '!sc set tune off' e '=printf "%s " "$(slotcmd "$s" check | grep -c "^tuning off: set tune off (the policy.s total, 5, applies)")"' c '!sc unset tune' e c)" "9 5 1 5 9 10 "
eq "tunesw: that is no line in the log" "$(st_moves "$s")" "UP 8 9 clear 8 8;UP 9 10 clear 9 9;"
s="$WORK/t.zero"
eq "tunesw: a total of 0 starts nothing new though tuning is on, any other one typed by hand is not used" \
  "$(tuned9 "$s" '!sc set total 0' e '=printf "%s; " "$SP_TUNE"' c '!sc set total 6' e =rec) $(st_moves "$s")" "9 0 off: the policy's total is 0; 0 9 total 9 56666667 UP 8 9 clear 8 8;"
s="$WORK/t.junk"
eq "tunesw: a record that does not parse is removed, and the processor count is the start again" \
  "$(tuned9 "$s" '!auto "total 9 8 30 0 0 1"' e '=[ -e "$s/slot-pool/auto" ] || printf "gone "' '!auto total' e '!auto "total 0 5"' e '=check1 "$s"') $(st_moves "$s")" \
  "9 30 gone 30 30 ok: $(fx_inproc "$SLOT_LIB_PATH"; sp_cpus; printf '%s slots (total %s' "$SP_NCPU" "$SP_NCPU"), on hold 0) UP 8 9 clear 8 8;RESET 9 30 it does not parse;RESET - 30 it does not parse;RESET 0 30 it does not parse;"
s="$WORK/t.hold"
eq "tunesw: a hold comes off the total and leaves one slot; it never changes the total, and the slots it leaves are all there are to fill" \
  "$(tuned9 "$s" '!sc set hold 3 other' e c '!sc set hold 12 other' e '!sc unset hold' e)$(st_moves "$s")" "9 6 10 1 10 UP 8 9 clear 8 8;UP 9 10 clear 6 6;"
s="$WORK/t.old"
eq "tunesw: while a holder or a waiter without the mark lives the policy's total applies and nothing is read, and then the tuner's is back" \
  "$(tuned9 "$s" '!st_held "$s" 20 session; old "$s/slot-pool/slots/20"' e '=ST_LOOPS=0' c '=printf "%s; " "$ST_LOOPS"' '!rm -f "$s/slot-pool/slots/20"' e c \
    '!st_waits "$s" background; old "$s/slot-pool/wait/background.$$"' e '!rm -f "$s/slot-pool/wait/background.$$"' e)$(st_moves "$s")" \
  "9 5 5 0; 9 10 5 10 UP 8 9 clear 8 8;UP 9 10 clear 9 9;"
# The pid of a dead holder names another process now. Its row comes once the run has begun, together with the end of a unit, so the
# run claims again; there are free slots, so no other look at the processes comes first.
s="$WORK/t.reuse"; st_from "$s" 9; st_held "$s" 5 session
eq "tunesw: a slot without the mark whose pid now names another process leaves the tuner's total in force" "$(st_tune "$s" 30 2 '!st_ends' '!gone 7; old "$s/slot-pool/slots/7"; st_ends' '!:' e =rec) $(st_field "$s" 7 2)" "9 total 9 0 x"
# Ten more looks after the one that found an older run, none of which finds anything new.
s="$WORK/t.oldps"; st_on "$s" 'total 1' "$ST_CLASSES"; st_held "$s" 1 session; old "$s/slot-pool/slots/1" # one ps at the start, one when the older run's total comes in force
pss='=printf "%s " $(($(wc -l < "$ST_PSF")))'
eq "tunesw: looks that find the same older run within four seconds of a ps run no further one" "$(st_tune "$s" 30 30 !: "$pss" !: !: !: !: !: !: !: !: !: !: "$pss" '=printf "%s, %s" "$SP_WHY" "$SP_TUNE"')" \
  "2 2 E=1 H=1 ahead=-, held: a run of an older version is live"
s="$WORK/t.oldgone"; st_from "$s" 9; st_held "$s" 5 session
eq "tunesw: a run at its own width sees that an older one has gone" \
  "$(st_tune "$s" 30 2 '!st_held "$s" 20 session; old "$s/slot-pool/slots/20"' c '!rm -f "$s/slot-pool/slots/20"' e =rec) $(st_moves "$s")" "77 9 total 9 0 "
s="$WORK/t.whole"; st_from "$s" 1
eq "tunesw: a waiter file has all its lines when it gets its name" \
  "$(st_tune "$s" 30 30 '!rm -f "$SP_WF"; SP_WF=""; mv() { case "$3" in */wait/*) wc -l < "$2" > "$s.lines" ;; esac; command mv "$@"; }' '=printf "%s " $(($(cat "$s.lines"))) $(($(wc -l < "$SP_WF")))')" "3 3 "
# The reader of 0.1387.0, its lines as they were, over files this library wrote.
r1387() { a=""; b=""; c=""; d=""; e=""; g=""; { { read -r a b c d e; read -r g; } < "$1"; } 2>/dev/null; }
w1387() { s=""; g=""; { { read -r s; read -r g; } < "$1"; } 2>/dev/null; }
mark() { local a b c d e g s; r1387 "$SLOT_DIR/slots/1"; [ "$a $e" = "$SP_ME $SP_ST" ] && st_lib sp_group_ok "$g" && [ "$g" = "$SP_GR" ] && printf 'slot '; w1387 "$SP_WF"; [ "$s $g" = "$SP_ST $SP_GR" ] && printf 'waiter '; sed -n 3p "$SLOT_DIR/slots/1"; }
s="$WORK/t.mark"; eq "tunesw: the mark is a third line, and the reader of 0.1387.0 still finds the group on the second" "$(tuned9 "$s" =mark)" "9 slot waiter tune"
s="$WORK/t.swoff"; starts() { (export AI_DLC_VERDICT_STORE="$s"; st_box 30 c; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; printf '%s ' "$?") 2>&1; }
eq "tunesw: off keeps new runs out in silence, over every other line, and a live run keeps its total and stops stepping" \
  "$(tuned9 "$s" '=printf "%s " "$(slotcmd "$s" set off | grep -c "the pool is off: a run that starts now")"; starts' c '!sc set tune off; sc set hold 2 other; sc set total 0' '=starts' e '!sc unset off' '=starts' e '=AI_DLC_SLOT_POOL=off; starts')" \
  "9 1 1 9 1 9 0 0 1 "

# --- tick -------------------------------------------------------------------------------------------------------------
s="$WORK/t.tick"; st_from "$s" 2; : > "$s/slot-pool/tick.5"; : > "$s/slot-pool/tick.99999999"
eq "tick: one run takes an interval, the leftover ticks go, an interval already read is not read again with its tick gone, and a clock set back stops nothing" \
  "$(st_tune "$s" 30 30 c '=ls "$s/slot-pool" | grep "^tick" | tr "\n" " "' '!SP_TB=""' '=printf "%s " "$ST_LOOPS"' '!rm -f "$s"/slot-pool/tick.*; SP_TB=""' '=printf "%s; " "$ST_LOOPS"' c c '=SECONDS=$((SECONDS - 90))' c '=printf %s "$ST_LOOPS"')" \
  "3 tick.56666667 1 1; 4 5 6 4"
s="$WORK/t.stall"; st_from "$s" 2
eq "tick: a run whose tick another one removed meanwhile writes nothing" \
  "$(st_tune "$s" 30 30 c '=sp_loop() { printf "%s\n" "$ST_CLEAR" > "$1"; rm -f "$SLOT_DIR"/tick.*; }' c =rec)" "3 3 total 3 56666667"

# Four runs, one after another; the second one's clock is an interval behind, and it takes the tick the first one never made.
s="$WORK/t.behind"; st_from "$s" 2
eq "tick: a run one interval behind reads nothing and leaves the record, so the interval is not read again; the next one is, once" \
  "$(st_tune "$s" 30 30 c)$(st_tune "$s" 30 30 '!rm -f "$s"/slot-pool/tick.*; SP_TB=""' '=ls "$s/slot-pool" | grep "^tick" | tr "\n" " "' e)$(st_tune "$s" 30 30 c)$(st_tune "$s" 30 30 '=rm -f "$s"/slot-pool/tick.*' c c =rec) $(st_moves "$s")" \
  "3 tick.56666666 3 3 3 4 total 4 56666668 UP 2 3 clear 2 2;UP 3 4 clear 3 3;"

# --- held -------------------------------------------------------------------------------------------------------------
# A shell that holds one slot. The cell ends its background shell, the slot out of the way first as slot_free_one has it, and calls the beat itself, an interval apart.
s="$WORK/beat"; st_from "$s" 9; got="$( (export AI_DLC_VERDICT_STORE="$s"; st_box 30 w; st_first_tick; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; fx_inproc "$SLOT_LIB_PATH"; slot_take_one u
  mv "$s/slot-pool/slots/1" "$s/row"; st_left; wait "${SP_TP:-}"; SP_TP=""; mv "$s/row" "$s/slot-pool/slots/1"
  beat() { SECONDS=$((SECONDS + 30)); st_lib sp_beat; printf '%s ' "$SP_TT"; }; beat; : > "$s/slot-pool/tune-off"; beat; rm -f "$s/slot-pool/tune-off"; beat; printf '%s ' "$ST_LOOPS"; fx_inproc "$SLOT_LIB_PATH"; slot_free_one) 2>/dev/null)"
eq "held: a shell that holds one slot takes the readings too, and again after tuning was off for a while" "$got$(st_moves "$s")" "8 77 7 2 DOWN 9 8 waited 1 9;DOWN 8 7 waited 1 8;"
# The substitution ends when nobody holds its descriptors any more: the holder lets go of them, the background shell never had them.
s="$WORK/held"; st_policy "$s" 'total 2' "$ST_CLASSES"
got="$( (trap - EXIT; export AI_DLC_VERDICT_STORE="$s"; exec 8>&1; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; fx_inproc "$SLOT_LIB_PATH"; slot_take_one u
  tp="${SP_TP:-}"; echo "${tp:-none}" > "$WORK/held.tp"; exec 8>&- > /dev/null 2>&1; st_until [ -e "$WORK/held.go" ]; fx_inproc "$SLOT_LIB_PATH"; slot_free_one
  if kill -0 "${tp:-none}"; then echo runs; else echo gone; fi > "$WORK/held.new"; mv -f "$WORK/held.new" "$WORK/held.end") & )"
read -r tp < "$WORK/held.tp"; kill -0 "$tp" 2>/dev/null && got="${got}lives"
: > "$WORK/held.go"; st_until [ -e "$WORK/held.end" ]
eq "held: its background shell lives while the slot is held, has none of the caller's descriptors, and is gone when the slot is freed" "$got, $(cat "$WORK/held.end")" "lives, gone"

# The number of a background shell that has ended names a process of somebody else's.
s="$WORK/stray"; st_policy "$s" 'total 1' "$ST_CLASSES"; while [ -d "$WORK" ]; do sleep 0.1; done & by=$!
got="$( (export AI_DLC_VERDICT_STORE="$s"; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; fx_inproc "$SLOT_LIB_PATH"; slot_take_one u; st_left; SP_TP="$by"; fx_inproc "$SLOT_LIB_PATH"; slot_free_one) 2>/dev/null; kill -0 "$by" 2>/dev/null && printf lives)"
st_lib sp_job "$by"; got="$got $? $(st_slots "$s")"; { kill "$by"; wait "$by"; } 2>/dev/null; st_lib sp_job "$by"
eq "held: a number that is no running child of the shell is not signalled when the slot is freed; a running child is known as one, an ended one is not" "$got $?" "lives 0 0 1"

# --- begin ------------------------------------------------------------------------------------------------------------
# One world for each of the two calls that start a run. Rows 1, 5 and 12 are of runs that are gone, 6 too but with a take-over in
# progress, 2 is held, 3 has a dead feeder and a live worker, 4 does not parse. Another run takes 7 over between the look and the
# removal: the first `ln` to its `.take` finds the new owner. The files begin one second past the seven days.
ln() { case "${2:-}" in */7.take) printf '%s background y - -\n%s.y\ntune\n' "$$" "$$" > "${2%.take}" ;; esac; command ln "$@"; }
for v in 1:slot_feed one:slot_take_one; do
  s="$WORK/begin.${v%%:*}"; st_from "$s" 9; st_held "$s" 2 session; gone 1 5 6 7 12; cp "$s/slot-pool/slots/6" "$s/slot-pool/slots/6.take"
  printf '%s session x %s Mon Jan 1 00:00:00 2001 | -\n%s.x\ntune\n' "$$" "$$" "$$" > "$s/slot-pool/slots/3"; echo junk > "$s/slot-pool/slots/4"
  printf '2023-11-07T22:13:19Z 1 session a\n1699999999 1 session b\n' > "$s/slot-pool/log"; echo '1699395199 g session a 3 9 1 unit' > "$s/slot-pool/done"; echo older > "$s/slot-pool/log.1"
  got="$(st_tune "$s" 30 "${v%%:*}")"; rm -f "$s/slot-pool/slots/1" # the run's own: the feeder leaves it, the other one gave it back
  eq "begin: ${v#*:}: the rows of runs that are gone go, whatever their number; a held one, one with a live worker, one that does not parse, one being taken over and one taken over meanwhile stay" \
    "$got $(ls "$s/slot-pool/slots" | tr '\n' ' ')$(st_field "$s" 7 2)" "$([ "${v%%:*}" = 1 ] || echo 'took 1') 2 3 4 6 6.take 7 y"
  eq "begin: ${v#*:}: a log and a release record that begin more than seven days back are moved, whole, over the ones before" \
    "$(cut -d' ' -f4 "$s/slot-pool/log.1" | tr '\n' ' ')$(grep -c . "$s/slot-pool/done.1") $(grep -c ' session [ab]$' "$s/slot-pool/log" 2>/dev/null) $(ls "$s/slot-pool" | grep -c '[.]mv[.]')" \
    "a b 1 $([ "${v%%:*}" = 1 ] && echo 0) 0"
done
unset -f ln

# --- trim -------------------------------------------------------------------------------------------------------------
# Now is 1700000000, 2023-11-14T22:13:20Z. trimmed <first line>...: `moved` or `left`, for a file that begins with it.
tf="$WORK/trim" # not `f`: sp_trim has its own, and the `mv` below runs inside it
got="$( (st_box 1 c; SP_T0=1700000000; SP_ME=$$; SP_ID=""
  trimmed() { local l; for l in "$@"; do printf '%s\nlast\n' "$l" > "$tf"; rm -f "$tf.1"; st_lib sp_trim "$tf"; if [ -e "$tf" ] && [ ! -e "$tf.1" ]; then printf 'left '; elif [ "$(tail -n 1 "$tf.1")" = last ]; then printf 'moved '; fi; done; }
  trimmed '1699395199 x' '1699395200 x' '2023-11-07T22:13:19Z x' '2023-11-07T22:13:20Z x' '2023-11-09T08:09:08Z x' '2023-11-08T09:08:09Z x' 'no time' '' '12 x'
  SP_T0=0; trimmed '1600000000 x' 'no time'; rm -f "$tf" "$tf.1"; st_lib sp_trim "$tf"; : > "$tf"; st_lib sp_trim "$tf"; ls "$tf"* | grep -c .) 2>&1)"
eq "trim: a file moves when its first line, in either format, is more than seven days old or carries no time; not when a run with no usable clock stamped it, nor when this one has none, nor when it is empty or missing" \
  "$got" "moved left moved left left left moved moved left left left 1"
# This run judged the old file; before its rename another one moved that away and two lines were logged, and a third comes after it.
got="$( (SP_T0=1700000000; SECONDS=0; SP_ME=$$; echo '1600000000 old' > "$tf"; rm -f "$tf.1"; : > "$tf.mv.99999999"
  mv() { [ "$2" != "$tf.mv.$$" ] || { command mv "$tf" "$tf.1"; printf '1699999998 one\n1699999999 two\n' > "$tf"; }; command mv "$@"; [ "$2" != "$tf.mv.$$" ] || echo '1700000000 three' >> "$tf"; }
  st_lib sp_trim "$tf"; sort "$tf" "$tf.1" | cut -d' ' -f2 | tr '\n' ' '; ls "$tf".mv.* 2>/dev/null | grep -c .) )"
eq "trim: a run that loses the race puts the young file back, so no line of either is lost, and removes what a dead run left half moved" "$got" "old one two three 0"

# --- box --------------------------------------------------------------------------------------------------------------
cg="$WORK/cg"; mkdir -p "$cg/v2" "$cg/half" "$cg/max" "$cg/v1/cpu" "$cg/none"
echo '200000 100000' > "$cg/v2/cpu.max"; echo '150000 100000' > "$cg/half/cpu.max"; echo 'max 100000' > "$cg/max/cpu.max"
echo 50000 > "$cg/v1/cpu/cpu.cfs_quota_us"; echo 100000 > "$cg/v1/cpu/cpu.cfs_period_us"
got="$( (st_box 64 c; for v in v2 half max v1 none; do SP_CG="$cg/$v"; st_lib sp_cpus; printf '%s ' "$SP_NCPU"; done; ST_CPUS=""; st_lib sp_cpus; printf '%s' "$SP_NCPU") 2>/dev/null)"
eq "box: the processor count is a control group's quota rounded up when that is less, and nothing when the count cannot be read" "$got" "2 2 64 1 64 0"
echo '6400000 100000' > "$cg/v2/cpu.max"; printf 'Name:\tx\nCpus_allowed_list:\t0-63\nMems_allowed_list:\t0\n' > "$WORK/proc/self/status"; echo 0-63 > "$cg/online"; echo 0-31,64-95 > "$cg/more"; echo 0-15,32-63 > "$cg/fewer"
got="$( (st_box 64 c; SP_PROC="$WORK/proc"; SP_ONLINE="$cg/online"; for v in v2 half none; do SP_CG="$cg/$v"; st_lib sp_cpus; printf '%s ' "$SP_LIM"; done; for v in more fewer nofile; do SP_ONLINE="$cg/$v"; st_lib sp_cpus; printf '%s ' "$SP_LIM"; done) 2>/dev/null)"
eq "box: a quota below the processors that are on, or a list of allowed ones that leaves one of them out, says the run may not use the whole box; a longer list does not" "$got" "0 1 0 1 0 1 "

# --- first ------------------------------------------------------------------------------------------------------------
# No store is named, the home is the cell's.
home() { unset AI_DLC_VERDICT_STORE; export HOME="$1"; mkdir -p "$1"; d="$1/.cache/ai-dlc/verdicts/slot-pool"; st_box "$2" c; } # <home> <processors>
init() { fx_inproc "$SLOT_LIB_PATH"; slot_init seed; printf '%s ' "$?"; }
got="$( (home "$WORK/h1" 7; init; printf '%s ' "$SP_E" "$SP_TUNE"; sed -n 1p "$d/policy"; cat "$d/machine"; ls "$d" | grep -c tmp) 2>&1)"
eq "first: with no store named the first run writes the policy at the processor count and names the machine" "${got//$'\n'/ }" "0 7 on total 7 BOX-1 0"
got="$( (home "$WORK/h2" ""; init; printf '%s ' "$SP_E" "$SP_TUNE"; st_lib slot_width "") 2>&1)"
eq "first: where the processors cannot be counted it is 12 and is not tuned" "$got" "0 12 off: the number of processors cannot be read 12"
# The second run's link finds the first one's policy in place, which is the race lost.
got="$( (home "$WORK/h3" 5; ln() { [ -e "$SLOT_DIR/policy" ] || st_lib sp_default 'total 3' > "$SLOT_DIR/policy"; command ln "$@"; }; init; printf '%s ' "$SP_TOTAL"; ls "$d" | grep -c tmp) 2>/dev/null)"
eq "first: of two first runs one writes the policy and the other reads it" "$got" "0 3 0"
got="$( (st_box 5 c; export AI_DLC_VERDICT_STORE="$WORK/h4"; init; [ -e "$WORK/h4" ] || printf 'nothing written') 2>/dev/null)"
eq "first: under a store that was named nothing is created and the pool is off" "$got" "1 nothing written"
: > "$WORK/h5"; got="$( (home "$WORK/h5/no" 5; init) 2>/dev/null; (unset AI_DLC_VERDICT_STORE; export HOME="$WORK/h5"; st_box 5 c; init) 2>&1)"
eq "first: a home that cannot be written leaves the pool off in silence" "$got" "1 1 "
got="$( (home "$WORK/h6" 5; AI_DLC_SLOT_POOL=off; init; [ -e "$d" ] || printf 'nothing written') 2>&1)"
eq "first: switched off for one run it writes nothing" "$got" "1 nothing written"
got="$( (home "$WORK/h1" 9; ST_ID=BOX-2; init; printf '%s %s ' "${SLOT_DIR#"$d"}" "$SP_E"; sed -n 1p "$d/policy"; ST_ID='../x'; init; printf '%s' "${SLOT_DIR#"$d"}") 2>&1)"
eq "first: another machine on the same home gets a directory of its own, and an id that is no name gets none" "${got//$'\n'/ }" "0 /m.BOX-2 9 total 7 0 "

# --- over -------------------------------------------------------------------------------------------------------------
# Another run of the class takes its last slot under the max between this run's look and its link.
got="$( (export AI_DLC_VERDICT_STORE="$WORK/over"; st_policy "$WORK/over" 'total 4' 'class session 4 max 1' 'default session'; fx_inproc "$SLOT_LIB_PATH"; slot_init seed; st_lib sp_start; SP_UNIT=u
  ln() { printf '%s session x - -\n' "$$" > "$SLOT_DIR/slots/4"; command ln "$@"; }; st_lib sp_claim; printf '%s %s %s' "$?" "$(st_slots "$WORK/over")" "$SP_WHY") 2>/dev/null)"
eq "over: a claim that puts its class over the max is given back" "$got" "1 1 E=4 H=1 ahead=- (returned, its class is at its max)"

# --- live -------------------------------------------------------------------------------------------------------------
# Another run holds both slots of a box that has room for a third, and a second class waits beside this run.
two() { st_from "$1" 2; st_held "$1" 1 session; st_held "$1" 2 session; st_waits "$1" "$2"; } # <store> <class that waits>
third='=printf "%s, slot 3: %s" "${SP_WHY#* * }" "$(st_field "$s" 3 1)"'
s="$WORK/live"; two "$s" session; got="$(AI_DLC_SLOT_CLASS=release; export AI_DLC_SLOT_CLASS; st_tune "$s" 3 4 c "$third") $(st_moves "$s")"
s="$WORK/live.s"; two "$s" release; got="$got $(st_tune "$s" 3 4 c "$third") $(st_moves "$s")"
eq "live, release: the slot that a raised total gives goes to the release" "$got" \
  "3 ahead=-, slot 3: release UP 2 3 clear 2 2; 3 ahead=release, slot 3:  UP 2 3 clear 2 2;"
s="$WORK/live3"; st_from "$s" 1; st_held "$s" 1 session
eq "live, one: a shell that waits for its one slot takes readings, and the slot this gives" "$(st_tune "$s" 2 one c) $(st_moves "$s")" "took 2 UP 1 2 clear 1 1;"

# --- the hook ---------------------------------------------------------------------------------------------------------
POOL="$WORK/pool-span.sh"
if ! pool_span "$HOOK" "$POOL" FIXTURE_POOL || ! grep -q 'slot_feed ' "$POOL"; then
  ! fx_dist_layout "$HERE" || broken "$HOOK has no FIXTURE_POOL span that calls slot_feed"
  echo "  PENDING  slot-pool: this pre-push hook predates the slot pool, so its cells checked nothing"
  report_end slot-pool $((117 + PR_CELLS))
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
    . ./.githooks/pre-push > /dev/null 2>&1; pool_slots_on 2> /dev/null; printf '%s, %s' "$FIXTURE_JOBS" "$(pool_width_label)" )
}
eq "hookwidth: with no width named the hook runs 12 wide with no policy, 2 inside another pool, and says that the pool decides when it is on" \
  "$(width_of "$WORK/h.off" 0); $(width_of "$WORK/h.depth" 1); $(width_of "$WORK/h.wide" 0)" "12, 12-way; 2, 2-way; 5, as wide as the slot pool lets it"
eq "hookunits: the suite of two units, no width named, went out with two workers on four slots" "$(sed -n 's/.* start: //p' "$WORK/h.wide.verdicts/slot-pool/log")" "4 slots, 0 held, width 2"

# The span as a push has it: without the store pool_span exports for its worlds. After the hook has started, the store is
# exported as the distribution hook's fxcount_arm does it, before the pool is asked.
grep -v '^export AI_DLC_VERDICT_STORE=' "$POOL" > "$WORK/cold.sh"
cold() { # <world> <home> [<the caller's store>]
  ( cd "$1" && unset AI_DLC_VERDICT_STORE && export HOME="$2" PREPUSH_POOL_DEPTH=0; mkdir -p "$2"; [ -z "${3:-}" ] || export AI_DLC_VERDICT_STORE="$3"
    . "$WORK/cold.sh" > /dev/null 2>&1; st_box 5 c; export AI_DLC_VERDICT_STORE="${AI_DLC_VERDICT_STORE:-$HOME/.cache/ai-dlc/verdicts}/counted-aaaaaaaaaaaa"
    pool_slots_on 2>&1; printf '%s %s %s' "$POOL_SLOTS" "$FIXTURE_JOBS" "$(cd "$2" && find . -name policy)" )
}
eq "hookcold: with no store named by its caller the hook's first run starts the pool, though the hook has exported one since; with no library it says nothing and runs as before; nor does it when switched off" \
  "$(cold "$WORK/h.off" "$WORK/hc1"); $(cold "$WORK/h.nolib" "$WORK/hc2"); $(AI_DLC_SLOT_POOL=off; export AI_DLC_SLOT_POOL; cold "$WORK/h.off" "$WORK/hc3")" "1 5 ./.cache/ai-dlc/verdicts/slot-pool/policy; 0 12 ; 0 12 "
eq "hookcold: with a store its caller named and no policy it creates nothing, there or in the home" "$(cold "$WORK/h.off" "$WORK/hc4" "$WORK/hc4.vs")$([ -e "$WORK/hc4.vs" ] && echo made)" "0 12 "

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

report_end slot-pool $((128 + PR_CELLS))
