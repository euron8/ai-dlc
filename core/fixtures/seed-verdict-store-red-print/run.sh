#!/usr/bin/env bash
# seed-verdict-store-red-print -- drive scripts/seed-verdict-store.sh against stub fixtures and assert WHAT IT
# PRINTS when a fixture goes red (BL-882).
#
# THE DEFECT. The red branch printed `tail -5` of the fixture's output, so a J3 verdict row sitting above more than
# five trailing lines was never shown and the cause of a red seed was not derivable from the script's output.
#
# THE WORLD. One scratch git repo carries a stub .githooks/pre-push (a fxcount_arm that sets a counted store, which
# is all the subject extracts) and a stub core/scripts/hermetic-run.sh that emits three kinds of fixture output.
# ONE run of the subject covers all three:
#   red-filter  a J3 row, then eight noise lines, then the runner trailer, exit 1 (the row is ABOVE five lines)
#   red-plain   eight lines naming no verdict token, then the trailer, exit 1 (nothing for the filter to match)
#   green       a line that must NOT be printed, exit 0 (the pass path stays unchanged)
#
# ARMS   a1 the J3 row is printed, the noise is not, and the trailer is printed
#        a2 with no verdict line the WHOLE output is printed (first line included)
#        a3 the pass path prints its `rc=0` line and none of the fixture's output
#        a4 every hermetic-run.sh the subject starts reads /dev/null on stdin, as the push's pool gives it, though the
#           subject itself is driven from a regular file (BL-1053: a counted run inheriting a session's socket stdin
#           leaves a `bash -c` at shell level 1 uncounted)
#        a5 a line indented `      | ` (a fixture's evidence under its FAIL line) is printed, though it names no verdict
#           token, and the noise beside it is not
#        a4-cli a4 asked of the program start of the same drive
# BL-1092 CELLS (one drive each)
#   b_pred   census --predict lists both shipping units as `run <fx>@consumer`, CONSUMER 2, runs and writes nothing
#   b_only   census --only cl-a@consumer runs only cl-a; the re-predict then lists cl-b and no longer cl-a (seeding X@consumer
#            removes it from the re-predict)
#   b_run    a plain census runs every selected unit (the twin of --predict and --only)
#   b_nomk   a unit whose temp dir cannot be made says so on a line of its own, neither ok nor FAIL; the census counts it as no verdict
#   b_stop_off b_stop_on   a TERM to the census alone, slot pool off and on, one unit done and one running: one line with the signal and the
#            count, a no-verdict line for the running unit, and that unit's temp dir is gone when the census has ended
#   c_skip   a census in a world with no scripts/gate-wait.sh prints that its wait was skipped
#   b_hpred b_moved   over the world's hook span: a never-recorded unit is selected; a seeded unit whose run.sh then
#            MOVED is selected again by the re-predict
#   g_live g_dead g_reuse g_cap g_gone   gate_wait: a live marker waits and releases; a dead pid and a reused pid (wrong start
#            time) are ignored; AI_DLC_GATE_WAIT_MAX=0 proceeds at once; a dead marker is deleted
#   h_green h_red h_int h_term   the hook's GATE_HELD span: one marker while the hook runs, none after a green, red, INT or TERM exit
#   h_nogate no marker when the push delivers no tree (PUSH_LINES empty)
#   s_route s_none s_skip   the seed's @consumer names go to the census as --only "<names>", rc 0/1 by its verdict line,
#            a name with no verdict is exit 2, and a missing scripts/gate-wait.sh prints that the wait was skipped
#   s_kill   a census killed after one `ok` line: a refusal with its status and the count, no `@consumer rc=` line, its output kept; s_skip,
#            whose census ends 0, prints that line
#   s_stop   a TERM to the seeder waits for the census and keeps what it said on being stopped
#   p_dist p_cons   predict-push-set prints its distribution lines, then CONSUMER <m> and `run <fx>@consumer`
#
# THE SUBJECT IS ASKED IN PROCESS: each drive is one inproc_run of svs_main over a staged copy. The two cells that send it a signal
# (s-term, s-stop) start it as a program, and three more program starts remain,
# one per exit code (control exits 1, s-none 2, s-skip 0; cells.decl), each compared byte for byte (stdout, stderr, exit)
# with its in-process drive, and a4 is asked of both control drives. The other scripts the cells start (census, gate-wait,
# predict-push-set) are still programs.
#
# Usage: run.sh     Exit 0 = every arm holds, 1 = one regressed, 2 = fixture broken.
set -u

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
[ -f "$HERE/../lib/preamble.sh" ] || { echo "FIXTURE ERROR: lib/preamble.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/preamble.sh"
ROOT=""
for cand in "$HERE/../../.." "$HERE/../.."; do
  if [ -f "$cand/scripts/seed-verdict-store.sh" ]; then ROOT="$(cd "$cand" && pwd)"; break; fi
done
[ -n "$ROOT" ] || { echo "FIXTURE ERROR: no scripts/seed-verdict-store.sh above $HERE" >&2; exit 2; }
SUBJ="$ROOT/scripts/seed-verdict-store.sh"
echo "HERMETIC-CONSUMED scripts/seed-verdict-store.sh"

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found beside $HERE" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found beside $HERE" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/pool-span.sh" || { echo "FIXTURE ERROR: lib/pool-span.sh not found beside $HERE" >&2; exit 2; }

T="$(mktemp -d)"; trap 'rm -rf "$T"' EXIT
mkdir -p "$T/w/.githooks" "$T/w/core/scripts" "$T/tmp" "$T/v"
cat > "$T/w/.githooks/pre-push" <<EOF
fxcount_arm() {
  vk=aaaaaaaaaaaa
  AI_DLC_VERDICT_STORE="$T/store/counted-\$vk"; export AI_DLC_VERDICT_STORE
  mkdir -p "\$AI_DLC_VERDICT_STORE"
}
EOF
cat > "$T/w/core/scripts/hermetic-run.sh" <<'EOF'
#!/bin/bash
fx="$1"; n=1
# a4's record: one line per start, `devnull` when stdin is /dev/null. The cwd is the scratch root, so ../ is outside it.
if [ /dev/stdin -ef /dev/null ]; then echo "$fx devnull" >> ../stdin.rec; else echo "$fx other" >> ../stdin.rec; fi
case "$fx" in
  red-filter) echo "J3 mismatch: cell-x counted 9, declared 4"; while [ "$n" -le 8 ]; do echo "noise $n"; [ "$n" = 4 ] && echo "      | evidence-under-fail"; n=$((n + 1)); done; r=1 ;;
  red-plain)  while [ "$n" -le 8 ]; do echo "plain $n"; n=$((n + 1)); done; r=1 ;;
  green)      echo "okline-must-not-print"; r=0 ;;
  *) exit 2 ;;
esac
printf 'hermetic-run: %s: rc=%s sandbox_files=0 required_missing=0\n' "$fx" "$r"
exit "$r"
EOF
mkdir -p "$T/w/scripts"
cat > "$T/w/scripts/census-consumer-layout.sh" <<'SC'
#!/bin/bash
# stub census: records its argv (one per line) in ../census.argv, answers per name
printf '%s\n' "$@" > ../census.argv
only=""; while [ "$#" -gt 0 ]; do case "$1" in --only) only="$2"; shift 2 || exit 2 ;; *) shift ;; esac; done
rc=0
for n in $only; do case "$n" in
  s-kill) echo "$n@consumer ok"; kill -KILL $$ ;;
  s-hold) trap 'echo "census: stopped by TERM"; exit 143' TERM; echo "$n@consumer ok"; : > ../census.up; while [ -e ../census.up ]; do sleep 0.1; done ;;
  s-ok*) echo "$n@consumer ok" ;; s-red*) echo "$n@consumer FAIL"; rc=1 ;; s-cur*) echo "$n@consumer not selected: its record is current" ;; esac; done
echo "census: stub"; exit "$rc"
SC
(
  cd "$T/w" || exit 2
  git init -q . && git add -A \
    && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m world
) >/dev/null 2>&1 || { echo "FIXTURE BROKEN: could not build the scratch repo" >&2; exit 2; }

# svs_ip <subject file> <out file> <args...>: one IN-PROCESS drive of the subject from the scratch root, with a regular file
# on stdin (never /dev/null, so a4 can tell the subject's redirect from the caller's). stdout, stderr and exit are kept
# apart in <out file>.{o,e,x}; <out file> is the two streams and an `exit=<n>` line; the stubs' stdin record is moved to
# <out file>.stdin.
# svs_cli <cell> <subject file> <out file> <args...>: the same drive as a program start tagged FXCELL=<cell>.
printf 'not-devnull\n' > "$T/feed"
svs_ip() {
  local v="$1" o="$2"; shift 2
  rm -f "$T/stdin.rec"
  ( cd "$T/w" && TMPDIR="$T/tmp" inproc_run "$v" svs_main "$@" > "$o.o" 2> "$o.e" < "$T/feed" ); echo "exit=$?" > "$o.x"
  svs_keep "$o"
}
svs_cli() {
  local id="$1" v="$2" o="$3"; shift 3
  rm -f "$T/stdin.rec"
  ( cd "$T/w" && TMPDIR="$T/tmp" FXCELL="$id" bash "$v" "$@" > "$o.o" 2> "$o.e" < "$T/feed" ); echo "exit=$?" > "$o.x"
  svs_keep "$o"
}
svs_keep() {
  cat "$1.o" "$1.e" "$1.x" > "$1"
  if [ -f "$T/stdin.rec" ]; then mv "$T/stdin.rec" "$1.stdin"; else : > "$1.stdin"; fi
}
# twin <cell> <exit> <in-process out> <program out>: byte-identical stdout, stderr and exit, the exit stated, and output said.
twin() {
  local k r=""
  for k in o e x; do cmp -s "$3.$k" "$4.$k" || r="$r $k-differs"; done
  [ "$(cat "$4.x")" = "exit=$2" ] || r="$r $(cat "$4.x")-not-$2"
  [ -s "$4.o" ] || r="$r no-output"
  if [ -z "$r" ]; then ok "cli $1: the program exits $2 and is byte-identical to its in-process drive (stdout, stderr, exit)"
  else bad "cli $1: the program and its in-process drive:$r"; for k in o e x; do diff "$3.$k" "$4.$k" | sed 's/^/  | /'; done; fi
}
has() { grep -qF -- "$2" "$1"; }
cell() { # <arm> <out file> -> 0 when the arm holds on that output
  case "$1" in
    a1) has "$2" "J3 mismatch: cell-x counted 9" && ! has "$2" "noise 3" && has "$2" "hermetic-run: red-filter: rc=1" ;;
    a2) has "$2" "plain 1" && has "$2" "plain 8" && has "$2" "hermetic-run: red-plain: rc=1" ;;
    a3) has "$2" "green rc=0" && ! has "$2" "okline-must-not-print" ;;
    a4) [ "$(grep -c ' devnull$' "$2.stdin")" = 3 ] && [ "$(grep -c . "$2.stdin")" = 3 ] ;;
    a5) has "$2" "      | evidence-under-fail" && ! has "$2" "noise 5" ;;
  esac
}

# The copy keeps the subject's repo-relative path, so the invocation judge matches its starts to the subject's row.
SVS="$T/eng-control/scripts/seed-verdict-store.sh"
mkdir -p "${SVS%/*}" && cp "$SUBJ" "$SVS" || { echo "FIXTURE BROKEN: could not stage the subject copy" >&2; exit 2; }
svs_ip "$SVS" "$T/control.out" red-filter red-plain green
# The control must prove the subject RAN before any verdict is read: a harness that died prints neither line.
if has "$T/control.out" "counted store: $T/store/counted-aaaaaaaaaaaa" && has "$T/control.out" "red-filter rc=1" && has "$T/control.out" "exit=1"; then
  ok "control: the subject ran against the stub world and exited 1 on the reds"
else
  echo "FIXTURE BROKEN: the subject did not run against the scratch world"; sed 's/^/  | /' "$T/control.out"; exit 2
fi
if cell a1 "$T/control.out"; then ok "a1 a red prints the J3 row above five trailing lines, not the noise, and the trailer"
else bad "a1 the J3 row, the absence of noise, or the trailer is wrong"; sed 's/^/  | /' "$T/control.out"; fi
if cell a2 "$T/control.out"; then ok "a2 a red with no verdict line prints the whole output"
else bad "a2 the whole-output fallback did not print"; sed 's/^/  | /' "$T/control.out"; fi
if cell a3 "$T/control.out"; then ok "a3 the pass path prints its rc line and none of the fixture's output"
else bad "a3 the pass path changed"; sed 's/^/  | /' "$T/control.out"; fi
if cell a4 "$T/control.out"; then ok "a4 every hermetic-run.sh the subject starts reads /dev/null on stdin, the subject itself driven from a file"
else bad "a4 a hermetic-run.sh the subject started did not read /dev/null on stdin"; sed 's/^/  | /' "$T/control.out.stdin"; fi
if cell a5 "$T/control.out"; then ok "a5 a red prints the evidence line indented under its FAIL line, sitting among unprinted noise"
else bad "a5 the indented evidence line was not printed, or the noise around it was"; sed 's/^/  | /' "$T/control.out"; fi
svs_cli control "$SVS" "$T/control.cl" red-filter red-plain green
twin control 1 "$T/control.out" "$T/control.cl"
if cell a4 "$T/control.cl"; then ok "a4-cli the same holds when the subject is started as a program"
else bad "a4-cli a hermetic-run.sh the program started did not read /dev/null on stdin"; sed 's/^/  | /' "$T/control.cl.stdin"; fi

# s_term: with the slot pool on and no slot to be had, a TERM to the seeder alone is answered at once, and its list never runs
mkdir -p "$T/term/tmp" "$T/term/store/slot-pool" && cp -Rp "$T/w" "$T/term/w" && cp "$ROOT/core/scripts/slot-pool.sh" "$T/term/w/core/scripts/slot-pool.sh" \
  && printf 'total 0\nclass session 1\ndefault session\n' > "$T/term/store/slot-pool/policy" \
  && ( cd "$T/term/w" && git add -A && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m pool ) > /dev/null 2>&1 \
  || { echo "FIXTURE BROKEN: could not build the slot-pool world" >&2; exit 2; }
( cd "$T/term/w" && export TMPDIR="$T/term/tmp" PREPUSH_POOL_DEPTH=0 AI_DLC_VERDICT_STORE="$T/term/store" FXCELL=s-term \
    && exec bash "$SVS" red-plain green > "$T/term/out" 2>&1 < /dev/null ) & tpid=$!
# The wait ends on the feeder's refusal line, or on the seeder being gone (it died, or ran with the pool off): never on time.
tseen=0
while :; do
  if has "$T/term/out" 'waiting, class session: E=0 H=0' 2>/dev/null; then tseen=1; break; fi
  kill -0 "$tpid" 2>/dev/null || break
  sleep 0.1
done
[ "$tseen" = 0 ] || kill -TERM "$tpid" 2>/dev/null
wait "$tpid"; trc=$?
if [ "$tseen" = 1 ] && [ "$trc" = 143 ] && has "$T/term/tmp/seedvs.exits" "END pid=$tpid rc=143 signal=TERM done=0/2" && [ ! -e "$T/term/stdin.rec" ]; then
  ok "s_term: a seeder sent TERM while it waits for a slot stops without running its list"
else bad "s_term: refusal line seen $tseen, rc $trc, $(tail -n 1 "$T/term/tmp/seedvs.exits" 2>/dev/null), $(cat "$T/term/stdin.rec" 2>/dev/null)"; sed 's/^/  | /' "$T/term/out"; fi


# ============================================================================================================
# BL-1092: the @consumer seed path, the census's --predict/--only, predict-push-set's consumer tail, gate-wait.sh and
# the hook's GATE_HELD marker. One drive per cell. Every verdict reads a value the subject printed or wrote, never elapsed time: a wait is
# ended by a condition (the waiter's own "waiting" line), and the cap cell uses AI_DLC_GATE_WAIT_MAX=0 so it fires
# on the first look.
# ============================================================================================================
CENSUS="$ROOT/scripts/census-consumer-layout.sh"; GATEW="$ROOT/scripts/gate-wait.sh"; PREDICT="$ROOT/scripts/predict-push-set.sh"
HOOKSRC="$ROOT/.githooks/pre-push"
for _f in "$CENSUS" "$GATEW" "$PREDICT" "$HOOKSRC"; do [ -f "$_f" ] || { echo "FIXTURE ERROR: $_f not found" >&2; exit 2; }; done
echo "HERMETIC-CONSUMED scripts/census-consumer-layout.sh"
echo "HERMETIC-CONSUMED scripts/gate-wait.sh"
echo "HERMETIC-CONSUMED scripts/predict-push-set.sh"
mkdir -p "$T/v2" "$T/cw0" || exit 2

# ---- the census world: the hook's FIXTURE_POOL span only, a stub install.sh, two shipping fixtures, committed.
CW="$T/cw0"; mkdir -p "$CW/.githooks" "$CW/scripts/ai-dlc" "$CW/core/fixtures/cl-a" "$CW/core/fixtures/cl-b" "$CW/lib"
pool_span "$HOOKSRC" "$CW/.githooks/pre-push" FIXTURE_POOL && grep -q '^cl_select() ' "$CW/.githooks/pre-push" \
  || { echo "FIXTURE ERROR: no FIXTURE_POOL span with cl_select in $HOOKSRC" >&2; exit 2; }
for _f in cl-a cl-b; do printf '#!/usr/bin/env bash\nexit 0\n' > "$CW/core/fixtures/$_f/run.sh"; done
printf 'input\n' > "$CW/lib/input.txt"
printf '#!/usr/bin/env bash\nexit 0\n' > "$CW/scripts/ai-dlc/hermetic-run.sh"
cat > "$CW/scripts/install.sh" <<'IN'
#!/usr/bin/env bash
t="${1:-.}"
[ -d "$t/_bmad" ] || exit 1
mkdir -p "$t/tests/fixtures" "$t/scripts/ai-dlc" || exit 1
for d in core/fixtures/*/; do
  [ -f "$d/run.sh" ] || continue
  b="${d%/}"; b="${b##*/}"; mkdir -p "$t/tests/fixtures/$b" && cp "$d"* "$t/tests/fixtures/$b/" || exit 1
done
cp scripts/ai-dlc/hermetic-run.sh "$t/scripts/ai-dlc/hermetic-run.sh"
mkdir -p "$t/.githooks" && cp .githooks/pre-push "$t/.githooks/pre-push" || exit 1
cp -R lib "$t/lib" || exit 1
mkdir -p "$t/.claude" && printf 'version: 1.%s\ncommit: c%s\ninstalled_at: %s\n' $$ $$ $$ > "$t/.claude/.ai-dlc-version" || exit 1
IN
cp "$CENSUS" "$CW/scripts/census-consumer-layout.sh"; cp "$GATEW" "$CW/scripts/gate-wait.sh"
( cd "$CW" && git init -q . && git add -A && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m world ) > /dev/null 2>&1 \
  || { echo "FIXTURE BROKEN: could not build the census world" >&2; exit 2; }

# cw_run <variant census file|-> <tag> <args...>: the census over a FRESH copy of the world (its own store), run from
# the world root; its output in $T/cw.<tag>.out, the exit in $T/cw.<tag>.rc. The world dir is $T/cw.<tag>.
# The variant replaces the world's census, or the world file CW_DST names (the hook span, for the b_moved cells).
cw_run() {
  local v="$1" tag="$2" dst="${CW_DST:-scripts/census-consumer-layout.sh}"; shift 2
  [ -d "$T/cw.$tag" ] || { cp -Rp "$CW" "$T/cw.$tag" || return 1; }
  if [ "$v" != - ] && ! cmp -s "$v" "$T/cw.$tag/$dst"; then
    cp "$v" "$T/cw.$tag/$dst" \
      && ( cd "$T/cw.$tag" && git add -A && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m variant ) > /dev/null 2>&1 || return 1
  fi
  ( cd "$T/cw.$tag" && unset PREPUSH_POOL_DEPTH PREPUSH_CL_ENTRY AI_DLC_FX_CL_TREE \
    && AI_DLC_VERDICT_STORE="$T/cw.$tag.vs" AI_DLC_READSET_LIVE_TRACE=0 TMPDIR="$T/tmp" \
       bash scripts/census-consumer-layout.sh "$@" > "$T/cw.$tag.out" 2>&1 < /dev/null; echo "$?" > "$T/cw.$tag.rc" )
}
cw_keys() { ls "$T/cw.$1.vs/consumer-placement-keys"/*/ 2>/dev/null | grep -c '\.key$' || true; }
# cell b_pred: --predict lists both shipping units as run <fx>@consumer, says CONSUMER 2, exits 0, runs and writes nothing
cell_b_pred() { # <variant|-> <tag>
  cw_run "$1" "$2" --predict || return 1
  has "$T/cw.$2.out" "CONSUMER 2" && has "$T/cw.$2.out" "run cl-a@consumer" && has "$T/cw.$2.out" "run cl-b@consumer" \
    && [ "$(cat "$T/cw.$2.rc")" = 0 ] && ! has "$T/cw.$2.out" "census:" && [ "$(cw_keys "$2")" = 0 ]
}
# cell b_only: --only cl-a@consumer runs ONLY cl-a (ok, 1 unit run); the re-predict then lists cl-b and no longer cl-a
cell_b_only() { # <variant|-> <tag>
  cw_run "$1" "$2" --only cl-a@consumer || return 1
  has "$T/cw.$2.out" "cl-a@consumer ok" && has "$T/cw.$2.out" "census: 1 unit(s) run, 1 passed" && ! has "$T/cw.$2.out" "cl-b@consumer ok" \
    && [ "$(cat "$T/cw.$2.rc")" = 0 ] || return 1
  cp "$T/cw.$2.out" "$T/cw.$2.only.out"
  cw_run "$1" "$2" --predict || return 1
  has "$T/cw.$2.out" "CONSUMER 1" && has "$T/cw.$2.out" "run cl-b@consumer" && ! has "$T/cw.$2.out" "run cl-a@consumer"
}

# cell b_run: a plain census (no flag) runs every selected unit, so --only and --predict are the only narrowing
cell_b_run() { # <variant|-> <tag>
  cw_run "$1" "$2" || return 1
  has "$T/cw.$2.out" "census: 2 unit(s) run, 2 passed" && [ "$(cat "$T/cw.$2.rc")" = 0 ]
}
# cell b_nomk: b_run with no temp dir for one unit's own `mktemp -d /tmp/cu.*` (the function reaches it through the environment)
cell_b_nomk() { # <variant|-> <tag>
  ( mktemp() { case "$*" in */cu.*) return 1 ;; esac; command mktemp "$@"; }; export -f mktemp; cw_run "$1" "$2" --only cl-b@consumer ) || return 1
  grep -qxF "cl-b@consumer no verdict: could not make a temp dir under /tmp" "$T/cw.$2.out" \
    && has "$T/cw.$2.out" "census: 1 unit(s) run, 0 passed and recorded, 0 failed, 1 gave no verdict" \
    && has "$T/cw.$2.out" "census: no record for: cl-b(no verdict)" && [ "$(cat "$T/cw.$2.rc")" = 1 ] \
    && ! grep -qE '^cl-b@consumer (ok|FAIL)$' "$T/cw.$2.out"
}
# cells b_stop_*: cl-a has passed and cl-b runs, one unit at a time, when the census alone gets a TERM. cl-b names its temp dir in the
# hold file and goes on for as long as that dir is there, so nothing but the stop ends it.
own_job() { local l; l="$(jobs -pr)"; case $'\n'"$l"$'\n' in *$'\n'"$1"$'\n'*) return 0 ;; esac; return 1; } # <pid>: a running child of this shell
cell_b_stop() { # <variant> <tag> <off|on>
  local w="$T/cw.$2" h="$T/cw.$2.hold" o="$T/cw.$2.out" p rc d
  cp -Rp "$CW" "$w" && cp "$1" "$w/scripts/census-consumer-layout.sh" || return 1
  printf '#!/usr/bin/env bash\nprintf "%%s\\n" "$TMPDIR" > "%s.new" && mv "%s.new" "%s"\nwhile [ -d "$TMPDIR" ]; do sleep 0.1; done\n' "$h" "$h" "$h" > "$w/core/fixtures/cl-b/run.sh"
  if [ "$3" = on ]; then
    mkdir -p "$w/core/scripts" "$w.vs/slot-pool" && cp "$ROOT/core/scripts/slot-pool.sh" "$w/core/scripts/slot-pool.sh" && : > "$w.vs/slot-pool/tune-off" \
      && printf 'total 1\nclass session 1\ndefault session\n' > "$w.vs/slot-pool/policy" || return 1
  fi
  ( cd "$w" && git add -A && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m hold ) > /dev/null 2>&1 || return 1
  ( cd "$w" && unset PREPUSH_POOL_DEPTH PREPUSH_CL_ENTRY AI_DLC_FX_CL_TREE && export AI_DLC_VERDICT_STORE="$w.vs" AI_DLC_READSET_LIVE_TRACE=0 TMPDIR="$T/tmp" \
    && exec bash scripts/census-consumer-layout.sh --jobs 1 ) > "$o" 2>&1 < /dev/null &
  p=$!
  while [ ! -e "$h" ] && own_job "$p"; do sleep 0.1; done
  ! own_job "$p" || kill -TERM "$p"
  wait "$p"; rc=$?; d="$(cat "$h" 2>/dev/null)"
  case "$d" in /tmp/cu.*) ;; *) return 1 ;; esac
  [ "$rc" = 143 ] && [ ! -e "$d" ] && grep -qxF "census-consumer-layout: stopped by TERM: 1 of 2 selected units have a verdict" "$o" \
    && grep -qxF "cl-a@consumer ok" "$o" && grep -qxF "cl-b@consumer no verdict: stopped by TERM" "$o" && ! grep -qE '^cl-b@consumer (ok|FAIL)$' "$o" \
    && [ "$(grep -c "slot pool on: the push-gate wait is the pool's" "$o")" = "$([ "$3" = on ] && echo 1 || echo 0)" ]
}
# cell c_skip: a world with no scripts/gate-wait.sh: the census PRINTS that its wait was skipped (a name it does not
# select, so no unit runs)
cell_c_skip() { # <variant|-> <tag>
  if [ ! -d "$T/cw.$2" ]; then
    cp -Rp "$CW" "$T/cw.$2" && ( cd "$T/cw.$2" && git rm -q scripts/gate-wait.sh \
      && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m nowait ) > /dev/null 2>&1 || return 1
  fi
  cw_run "$1" "$2" --only zz-none@consumer || return 1
  has "$T/cw.$2.out" "census-consumer-layout: wait skipped, no scripts/gate-wait.sh here" && has "$T/cw.$2.out" "zz-none@consumer not selected"
}
# the b_moved cells run over a variant of the world's hook span (the FIXTURE_POOL span cl_select keys with)
SUBJ_HOOK="$T/v2/cl.base.sh"; cp "$CW/.githooks/pre-push" "$SUBJ_HOOK" || exit 2
# cell b_hpred: b_pred over the hook variant: a never-recorded unit is selected
cell_b_hpred() { # <hook variant|-> <tag>
  local CW_DST=.githooks/pre-push
  cell_b_pred "$1" "$2"
}
# cell b_moved: cl-a seeded, then its run.sh MOVED and committed: the re-predict lists cl-a@consumer again
cell_b_moved() { # <hook variant|-> <tag>
  local CW_DST=.githooks/pre-push
  cw_run "$1" "$2" --only cl-a@consumer || return 1
  has "$T/cw.$2.out" "cl-a@consumer ok" || return 1
  cw_run "$1" "$2" --predict || return 1
  has "$T/cw.$2.out" "CONSUMER 1" && ! has "$T/cw.$2.out" "run cl-a@consumer" || return 1
  printf '#!/usr/bin/env bash\n# moved\nexit 0\n' > "$T/cw.$2/core/fixtures/cl-a/run.sh"
  ( cd "$T/cw.$2" && git add -A && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m moved ) > /dev/null 2>&1 || return 1
  cw_run "$1" "$2" --predict || return 1
  has "$T/cw.$2.out" "run cl-a@consumer" && [ "$(cat "$T/cw.$2.rc")" = 0 ]
}

# ---- the gate_wait cells, over a variant of scripts/gate-wait.sh, in a scratch repo $T/gwr
mkdir -p "$T/gwr" && ( cd "$T/gwr" && git init -q . ) > /dev/null 2>&1 || { echo "FIXTURE BROKEN: gwr" >&2; exit 2; }
gw_run() { # <variant gate-wait.sh> <mode> <out file>: modes live dead reuse cap
  local v="$1" mode="$2" out="$3" sp w maxv=3 dead
  rm -f "$T/gwr/.git"/ai-dlc-gate-held.* "$out"; : > "$out"
  tail -f /dev/null > /dev/null 2>&1 & sp=$!
  case "$mode" in
    live)  maxv=600; printf '%s %s\n' "$sp" "$(ps -o lstart= -p "$sp")" > "$T/gwr/.git/ai-dlc-gate-held.$sp" ;;
    cap)   maxv=0;   printf '%s %s\n' "$sp" "$(ps -o lstart= -p "$sp")" > "$T/gwr/.git/ai-dlc-gate-held.$sp" ;;
    reuse) printf '%s Thu Jan  1 00:00:00 1970\n' "$sp" > "$T/gwr/.git/ai-dlc-gate-held.$sp" ;;
    dead)  dead="$(bash -c 'echo $$')"; printf '%s\n' "$dead" > "$T/gwr/.git/ai-dlc-gate-held.$dead" ;;
  esac
  # the variant is sourced under one fixed literal name, so the in-process scan resolves the operand (no subject)
  cp "$v" "$T/gwr/gw-under-test.sh" || return 1
  ( cd "$T/gwr" && AI_DLC_GATE_WAIT_POLL=1 AI_DLC_GATE_WAIT_MAX="$maxv" bash -c '. ./gw-under-test.sh; gate_wait probe' > "$out" 2>&1 < /dev/null ) &
  w=$!
  # a live gate is ended by a CONDITION: the waiter said it is waiting (or it already left)
  while kill -0 "$w" 2>/dev/null && ! grep -q 'waiting' "$out"; do sleep 0.2; done
  ls "$T/gwr/.git" | grep -c 'ai-dlc-gate-held' > "$T/gw.markers.$mode" || true
  kill "$sp" 2>/dev/null; wait "$w" 2>/dev/null; wait "$sp" 2>/dev/null
  rm -f "$T/gwr/.git"/ai-dlc-gate-held.*
  return 0
}
cell_g_live()  { gw_run "$1" live  "$T/gw.live.out";  has "$T/gw.live.out" "probe: waiting, a push gate" && has "$T/gw.live.out" "no push gate is running now" && ! has "$T/gw.live.out" "anyway"; }
cell_g_dead()  { gw_run "$1" dead  "$T/gw.dead.out";  [ ! -s "$T/gw.dead.out" ]; }
cell_g_reuse() { gw_run "$1" reuse "$T/gw.reuse.out"; [ ! -s "$T/gw.reuse.out" ]; }
cell_g_cap()   { gw_run "$1" cap   "$T/gw.cap.out";   has "$T/gw.cap.out" "past AI_DLC_GATE_WAIT_MAX=0; proceeding anyway" && ! has "$T/gw.cap.out" "no push gate is running now"; }
# the dead marker is also DELETED by the waiter (a stale marker never lingers)
cell_g_gone() { gw_run "$1" dead "$T/gw.gone.out"; [ "$(cat "$T/gw.markers.dead")" = 0 ]; }

# ---- the hook's GATE_HELD marker, over a variant of the span, in a scratch repo $T/ghr
mkdir -p "$T/ghr" && ( cd "$T/ghr" && git init -q . ) > /dev/null 2>&1 || { echo "FIXTURE BROKEN: ghr" >&2; exit 2; }
sed -n '/^# GATE_HELD_BEGIN$/,/^# GATE_HELD_END$/p' "$HOOKSRC" > "$T/v2/gh.base.sh"
grep -q 'ai-dlc-gate-held' "$T/v2/gh.base.sh" || { echo "FIXTURE ERROR: no GATE_HELD span in $HOOKSRC" >&2; exit 2; }
gh_run() { # <variant span> <push lines> <exit mode: green red int term> -> "<markers while running>|<markers after exit>"
  local v="$1" pl="$2" mode="$3" during after body rcx
  rm -f "$T/ghr/.git"/ai-dlc-gate-held.*
  case "$mode" in green) body='exit 0' ;; red) body='exit 1' ;; int) body='kill -INT $$; :' ;; term) body='kill -TERM $$; :' ;; esac
  # under job control the drive has the default INT disposition, which a caller's plain `&` would have turned to ignored
  # the variant span is sourced under one fixed literal name, so the in-process scan resolves the operand (no subject)
  cp "$v" "$T/ghr/gh-under-test.sh" || return 1
  set -m
  ( cd "$T/ghr" && env -u PREPUSH_POOL_DEPTH PUSH_LINES="$pl" bash -c '. ./gh-under-test.sh; ls .git | grep -c "ai-dlc-gate-held"; '"$body" > "$T/gh.out" 2> /dev/null; echo "$?" > "$T/gh.rc" ) 2> /dev/null &
  wait "$!"
  set +m
  during="$(sed -n 1p "$T/gh.out")"; rcx="$(cat "$T/gh.rc")"
  after="$(ls "$T/ghr/.git" | grep -c 'ai-dlc-gate-held')" || after=0
  rm -f "$T/ghr/.git"/ai-dlc-gate-held.*
  printf '%s|%s|%s' "$during" "$after" "$rcx"
}
# the exit status is part of the cell: an INT or TERM cell that the hook did not die from would read as a pass
cell_h_green()  { [ "$(gh_run "$1" 'a b c d' green)" = '1|0|0' ]; }
cell_h_red()    { [ "$(gh_run "$1" 'a b c d' red)" = '1|0|1' ]; }
cell_h_int()    { [ "$(gh_run "$1" 'a b c d' int)" = '1|0|130' ]; }
cell_h_term()  { [ "$(gh_run "$1" 'a b c d' term)" = '1|0|143' ]; }
cell_h_nogate() { [ "$(gh_run "$1" '' green)" = '0|0|0' ]; }

# ---- the seed's @consumer routing, over a variant of scripts/seed-verdict-store.sh, in the stub world $T/w (whose stub
# census records its argv in ../census.argv and answers per name: s-ok* ok, s-red* FAIL, s-cur* not selected, else silence)
cell_s_route() { # <variant>
  rm -f "$T/census.argv"
  svs_ip "$1" "$T/s.route.out" s-ok@consumer s-red@consumer s-cur@consumer
  # s-cur, not selected, prints its own line and no rc line: a current record is never read as a fresh pass
  has "$T/s.route.out" "s-ok@consumer rc=0" && has "$T/s.route.out" "s-red@consumer rc=1" \
    && has "$T/s.route.out" "s-cur@consumer not-selected (record current; nothing ran)" && ! grep -qF "s-cur@consumer rc=" "$T/s.route.out" \
    && has "$T/s.route.out" "exit=1" && [ "$(sed -n 1p "$T/census.argv" 2>/dev/null)" = "--only" ] \
    && [ "$(sed -n 2p "$T/census.argv" 2>/dev/null)" = " s-ok s-red s-cur" ] \
    && ! grep -qxF -- --dirty-ok "$T/census.argv"
}
cell_s_none() { # a name the census gives no verdict for is a refusal, never a pass
  svs_ip "$1" "$T/s.none.out" s-none@consumer
  has "$T/s.none.out" "s-none@consumer gave no verdict" && has "$T/s.none.out" "exit=2"
}
cell_s_skip() { # no scripts/gate-wait.sh in the world: the skipped wait is PRINTED
  svs_ip "$1" "$T/s.skip.out" s-ok@consumer
  has "$T/s.skip.out" "seed-verdict-store: wait skipped, no scripts/gate-wait.sh here" && has "$T/s.skip.out" "s-ok@consumer rc=0"
}
cell_s_kill() {
  mkdir -p "$T/kill.keep"; svs_ip "$1" "$T/s.kill.out" --keep "$T/kill.keep" s-kill@consumer
  has "$T/s.kill.out" "seed-verdict-store: the consumer census ended with status 137, not 0 or 1, so nothing of it is reported: 1 of 1 unit(s) have a verdict" \
    && has "$T/s.kill.out" "exit=2" && ! has "$T/s.kill.out" "@consumer rc=" && has "$T/kill.keep/consumer.out" "s-kill@consumer ok"
}
cell_s_stop() {
  local p rc
  rm -f "$T/census.up"; mkdir -p "$T/stop.keep"
  ( cd "$T/w" && export TMPDIR="$T/tmp" FXCELL=s-stop && exec bash "$1" --keep "$T/stop.keep" s-hold@consumer > "$T/s.stop.out" 2>&1 < /dev/null ) & p=$!
  while [ ! -e "$T/census.up" ] && own_job "$p"; do sleep 0.1; done
  ! own_job "$p" || kill -TERM "$p"
  wait "$p"; rc=$?; rm -f "$T/census.up"
  [ "$rc" = 143 ] && has "$T/stop.keep/consumer.out" "s-hold@consumer ok" && has "$T/stop.keep/consumer.out" "census: stopped by TERM"
}

# ---- predict-push-set.sh's consumer tail, over a variant, in the stub world $T/pw (a stub hook span whose composer
# says `fxa` runs, and a stub census whose --predict says stub-x@consumer runs)
pw_run() { # <variant> <out>
  rm -rf "$T/pw.o"
  ( cd "$T/pw" && AI_DLC_VERDICT_STORE="" bash "$1" "$T/pw" "$T/pw.o" > "$2" 2>&1 < /dev/null; echo "exit=$?" >> "$2" )
}
cell_p_dist() { pw_run "$1" "$T/p.out"; has "$T/p.out" "RUN 1" && has "$T/p.out" "run fxa"; }
cell_p_cons() { pw_run "$1" "$T/p.out"; has "$T/p.out" "CONSUMER 1" && has "$T/p.out" "run stub-x@consumer" && has "$T/p.out" "exit=0"; }


# ---- the predict world
mkdir -p "$T/pw/.githooks" "$T/pw/core/fixtures/fxa" "$T/pw/scripts" || exit 2
cat > "$T/pw/.githooks/pre-push" <<PWH
# FIXTURE_POOL_BEGIN
FXROOT=core/fixtures/
KEYS_DIR=/dev/null/k; VERIFIED_RECORD=/dev/null/v; VERIFIED_FORMAT=/dev/null/v.format
apply_readset_skip() { printf 'fxa\trun\tr\tk\n' > "\$2/.kdec"; echo "   ..    read-set keys: 1 of 1 fixture(s) run"; }
# FIXTURE_POOL_END
fxcount_arm() {
  AI_DLC_VERDICT_STORE="$T/pw.store/counted-aaaaaaaaaaaa"; export AI_DLC_VERDICT_STORE
  mkdir -p "\$AI_DLC_VERDICT_STORE"
}
PWH
printf '#!/usr/bin/env bash\nexit 0\n' > "$T/pw/core/fixtures/fxa/run.sh"
cat > "$T/pw/scripts/census-consumer-layout.sh" <<'PWC'
#!/bin/bash
echo "tree: /nowhere"
echo "   ..    consumer layout: 1 of 1 shipping fixture(s) run as <fx>@consumer in /nowhere"
echo "   ..      stub-x@consumer: changed somewhere"
echo "CONSUMER 1"
echo "run stub-x@consumer"
PWC
( cd "$T/pw" && git init -q . && git add -A && git -c core.hooksPath=/dev/null -c user.name=fx -c user.email=fx@example.invalid commit -q -m world ) > /dev/null 2>&1 \
  || { echo "FIXTURE BROKEN: could not build the predict world" >&2; exit 2; }

# ---- every cell on the subjects
G_CELLS="b_pred b_only b_run b_nomk b_stop_off b_stop_on c_skip b_hpred b_moved g_live g_dead g_reuse g_cap g_gone h_green h_red h_int h_term h_nogate s_route s_none s_skip s_kill s_stop p_dist p_cons"
SUBJ_CENSUS="$CENSUS"; SUBJ_GATEW="$GATEW"; SUBJ_SPAN="$T/v2/gh.base.sh"; SUBJ_PRED="$PREDICT"
cell_of() { # <cell> <variant> -> 0 when the cell holds
  case "$1" in
    b_pred) cell_b_pred "$2" "$1.$$.$RANDOM" ;; b_run) cell_b_run "$2" "$1.$$.$RANDOM" ;; b_only) cell_b_only "$2" "$1.$$.$RANDOM" ;;
    b_nomk) cell_b_nomk "$2" "$1.$$.$RANDOM" ;; c_skip) cell_c_skip "$2" "$1.$$.$RANDOM" ;; b_hpred) cell_b_hpred "$2" "$1.$$.$RANDOM" ;; b_moved) cell_b_moved "$2" "$1.$$.$RANDOM" ;;
    b_stop_off) cell_b_stop "$2" "$1.$$.$RANDOM" off ;; b_stop_on) cell_b_stop "$2" "$1.$$.$RANDOM" on ;;
    g_live) cell_g_live "$2" ;; g_dead) cell_g_dead "$2" ;; g_reuse) cell_g_reuse "$2" ;; g_cap) cell_g_cap "$2" ;; g_gone) cell_g_gone "$2" ;;
    h_green) cell_h_green "$2" ;; h_red) cell_h_red "$2" ;; h_int) cell_h_int "$2" ;; h_term) cell_h_term "$2" ;; h_nogate) cell_h_nogate "$2" ;;
    s_route) cell_s_route "$2" ;; s_none) cell_s_none "$2" ;; s_skip) cell_s_skip "$2" ;; s_kill) cell_s_kill "$2" ;; s_stop) cell_s_stop "$2" ;;
    p_dist) cell_p_dist "$2" ;; p_cons) cell_p_cons "$2" ;;
  esac
}
subj_of() { # <cell> -> the subject file
  case "$1" in b_hpred|b_moved) echo "$SUBJ_HOOK" ;; b_*|c_*) echo "$SUBJ_CENSUS" ;; g_*) echo "$SUBJ_GATEW" ;; h_*) echo "$SUBJ_SPAN" ;; s_*) echo "$SVS" ;; p_*) echo "$SUBJ_PRED" ;; esac
}
if cell_of b_pred "$(subj_of b_pred)"; then ok "n-b_pred holds on the unmutated subject"; else bad "n-b_pred does not hold on the unmutated subject"; fi
if cell_of b_only "$(subj_of b_only)"; then ok "n-b_only holds on the unmutated subject"; else bad "n-b_only does not hold on the unmutated subject"; fi
if cell_of b_run "$(subj_of b_run)"; then ok "n-b_run holds on the unmutated subject"; else bad "n-b_run does not hold on the unmutated subject"; fi
if cell_of b_nomk "$(subj_of b_nomk)"; then ok "n-b_nomk holds on the unmutated subject"; else bad "n-b_nomk does not hold on the unmutated subject"; fi
if cell_of b_stop_off "$(subj_of b_stop_off)"; then ok "n-b_stop_off holds on the unmutated subject"; else bad "n-b_stop_off does not hold on the unmutated subject"; sed 's/^/  | /' "$T"/cw.b_stop_off.*.out; fi
if cell_of b_stop_on "$(subj_of b_stop_on)"; then ok "n-b_stop_on holds on the unmutated subject"; else bad "n-b_stop_on does not hold on the unmutated subject"; sed 's/^/  | /' "$T"/cw.b_stop_on.*.out; fi
if cell_of c_skip "$(subj_of c_skip)"; then ok "n-c_skip holds on the unmutated subject"; else bad "n-c_skip does not hold on the unmutated subject"; fi
if cell_of b_hpred "$(subj_of b_hpred)"; then ok "n-b_hpred holds on the unmutated subject"; else bad "n-b_hpred does not hold on the unmutated subject"; fi
if cell_of b_moved "$(subj_of b_moved)"; then ok "n-b_moved holds on the unmutated subject"; else bad "n-b_moved does not hold on the unmutated subject"; fi
if cell_of g_live "$(subj_of g_live)"; then ok "n-g_live holds on the unmutated subject"; else bad "n-g_live does not hold on the unmutated subject"; fi
if cell_of g_dead "$(subj_of g_dead)"; then ok "n-g_dead holds on the unmutated subject"; else bad "n-g_dead does not hold on the unmutated subject"; fi
if cell_of g_reuse "$(subj_of g_reuse)"; then ok "n-g_reuse holds on the unmutated subject"; else bad "n-g_reuse does not hold on the unmutated subject"; fi
if cell_of g_cap "$(subj_of g_cap)"; then ok "n-g_cap holds on the unmutated subject"; else bad "n-g_cap does not hold on the unmutated subject"; fi
if cell_of g_gone "$(subj_of g_gone)"; then ok "n-g_gone holds on the unmutated subject"; else bad "n-g_gone does not hold on the unmutated subject"; fi
if cell_of h_green "$(subj_of h_green)"; then ok "n-h_green holds on the unmutated subject"; else bad "n-h_green does not hold on the unmutated subject"; fi
if cell_of h_red "$(subj_of h_red)"; then ok "n-h_red holds on the unmutated subject"; else bad "n-h_red does not hold on the unmutated subject"; fi
if cell_of h_int "$(subj_of h_int)"; then ok "n-h_int holds on the unmutated subject"; else bad "n-h_int does not hold on the unmutated subject"; fi
if cell_of h_term "$(subj_of h_term)"; then ok "n-h_term holds on the unmutated subject"; else bad "n-h_term does not hold on the unmutated subject"; fi
if cell_of h_nogate "$(subj_of h_nogate)"; then ok "n-h_nogate holds on the unmutated subject"; else bad "n-h_nogate does not hold on the unmutated subject"; fi
if cell_of s_route "$(subj_of s_route)"; then ok "n-s_route holds on the unmutated subject"; else bad "n-s_route does not hold on the unmutated subject"; fi
if cell_of s_none "$(subj_of s_none)"; then ok "n-s_none holds on the unmutated subject"; else bad "n-s_none does not hold on the unmutated subject"; fi
svs_cli s-none "$SVS" "$T/s.none.cl" s-none@consumer; twin s-none 2 "$T/s.none.out" "$T/s.none.cl"
if cell_of s_skip "$(subj_of s_skip)"; then ok "n-s_skip holds on the unmutated subject"; else bad "n-s_skip does not hold on the unmutated subject"; fi
svs_cli s-skip "$SVS" "$T/s.skip.cl" s-ok@consumer; twin s-skip 0 "$T/s.skip.out" "$T/s.skip.cl"
if cell_of s_kill "$(subj_of s_kill)"; then ok "n-s_kill holds on the unmutated subject"; else bad "n-s_kill does not hold on the unmutated subject"; sed 's/^/  | /' "$T/s.kill.out"; fi
if cell_of s_stop "$(subj_of s_stop)"; then ok "n-s_stop holds on the unmutated subject"; else bad "n-s_stop does not hold on the unmutated subject"; sed 's/^/  | /' "$T/s.stop.out"; fi
if cell_of p_dist "$(subj_of p_dist)"; then ok "n-p_dist holds on the unmutated subject"; else bad "n-p_dist does not hold on the unmutated subject"; fi
if cell_of p_cons "$(subj_of p_cons)"; then ok "n-p_cons holds on the unmutated subject"; else bad "n-p_cons does not hold on the unmutated subject"; fi

echo "seed-verdict-store-red-print: 5 arms; BL-1092: $(printf "%s" "$G_CELLS" | wc -w | tr -d " ") cells"
report_end seed-verdict-store-red-print
