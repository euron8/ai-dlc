#!/bin/bash
# seed-verdict-store.sh -- pre-seed the COUNTED verdict store that a push reads.
#
#   bash scripts/seed-verdict-store.sh [--keep <dir>] [--jobs <n>] [--dirty-ok] <fixture>[@consumer] [...]
#
# Run from the ROOT of a clean worktree detached at the exact sha to be pushed. Each named fixture runs through
# core/scripts/hermetic-run.sh with the invocation counter armed, so every pass is recorded in
# <store>/counted-<vk>, the one store the hook's push reads (.githooks/pre-push, "2f. THE INVOCATION BUDGET").
# Every fixture runs as a pool unit does: PREPUSH_POOL_DEPTH=1 (a fixture that drives a hook opens a nested pool of
# at most two workers) and stdin /dev/null. --jobs <n> runs <n> of them at once (xargs -P; default 1); <n> is 1 to
# 99999, anything else a refusal, since BSD `xargs -P 0` is unlimited. Each unit writes its own rc file, and every
# fixture must have one, so a unit that died without one is a refusal (exit 2), never a pass.
# A name ending `@consumer` is a unit scripts/predict-push-set.sh prints as `run <fixture>@consumer`: it is run by
# scripts/census-consumer-layout.sh --only (the hook's own cl_select and cl_publish over a scratch install, uncounted,
# into the shared store base and the placement records a push reads), and printed as `<fixture>@consumer rc=<n>`; a
# name the selection no longer holds prints `<fixture>@consumer not-selected (record current; nothing ran)`, never an
# rc line, and is not a failure. The plain pool and the consumer census run at the same time, each dispatched
# longest-first from the durations record (`<git-common-dir>/ai-dlc-fixture-durations`, a clean row over its `@red`
# row over the unknown slot, as .githooks/pre-push orders its pool), and --jobs <n> is split between them in
# proportion to their summed recorded cost, never above <n> in all; with --jobs 1, or one group empty, the plain
# group runs first and the census second, each at the full width.
# Before any unit runs the script waits, printing why, while a push gate runs in this repository (scripts/gate-wait.sh).
# With the box-wide slot pool on (core/scripts/slot-pool.sh; no store named, or a `slot-pool/policy` under it) that
# wait is the pool's: each unit starts only once a slot is held for it, --jobs is the run's own cap, and without it
# each of the two pools starts a worker for each of its units and only the slots limit it. The census draws its own slots.
# --dirty-ok seeds from a work tree with uncommitted changes. hermetic-run.sh copies the sandbox from the work tree
# and keys the entry on the same work tree (hr_population refuses when the copy population and the key manifest
# disagree), so a dirty pass is recorded under the content that ran, which a push of a different tree never matches.
#
# WHY NOT A PLAIN RUN: a plain hermetic-run.sh writes the parent store, and a run under a mktemp store writes a
# store nothing reads. A push armed with the counter reads only counted-<vk>, so neither seeds anything a push
# skips on. The arming is NOT copied here: fxcount_arm is extracted from the hook at run time (awk, from the line
# opening the function to its first closing brace) and run with POOL_DEPTH_IN=0, so the key and the store path
# are the hook's own and cannot drift from it.
#
# A RED IS NEVER RECORDED: hermetic-run.sh writes a verdict only when the fixture passed
# (`hr_rc -eq 0 && hr_missing -eq 0` guards hr_store_put), and the invocation judge runs before that write, so a
# count mismatch is the fixture's own FAIL and leaves no entry.
#
# Output: the counted store dir once, then one `<fx> rc=<n>` line per fixture, in argument order. Exit 0 only if
# every fixture passed; exit 1 on any red; exit 2 on a refusal (dirty tree without --dirty-ok, no fixture, a name
# given twice or not a plain name, a bad --jobs, wrong cwd, arming not extractable or failed, a unit with no rc, a census
# that ended with any status but 0 or 1: then no `@consumer rc=` line is printed, though some units may have a verdict).
# Honours AI_DLC_VERDICT_STORE as the BASE (default ~/.cache/ai-dlc/verdicts), like the hook.
#
# --keep <dir>: each fixture's whole output is also copied to <dir>/<fixture>.out (scripts/pregate-self-check.sh
# reads the judge's pass line there). A copy that fails is a refusal. With `<fx>@consumer` names the census output is
# <dir>/consumer.out, and the census gets --keep <dir>, which copies each red unit's whole log to <dir>/<fx>@consumer.out.
svs_main() {
set -u
# STDIN IS /dev/null FOR THE WHOLE RUN, as the push's pool gives every fixture (xargs children, and its worker's
# `< /dev/null`). bash 3.2 skips BASH_ENV in a `bash -c` at shell level 1 whose stdin is an inet socket, and the
# counter rides BASH_ENV. A session's Bash tool hands its commands such a stdin; inside a fixture, a `bash -c` reached
# through `exec` (which lowers SHLVL) or `env -i`, run in the foreground or as a `set -m` job, inherits it and goes
# uncounted, so an invocations.decl row set from a hand seed reads low against the push (BL-1053).
exec < /dev/null
keep=""; jobs=1; jobs_arg=""; jobs_set=0; dirty_ok=0
while [ "$#" -gt 0 ]; do
  case "$1" in
    --keep) keep="${2:-}"; [ -n "$keep" ] && [ -d "$keep" ] || { echo "seed-verdict-store: --keep needs an existing directory" >&2; exit 2; }; shift 2 ;;
    --jobs) jobs="${2:-}"; jobs_set=1; shift; [ "$#" -gt 0 ] && shift ;;
    --dirty-ok) dirty_ok=1; shift ;;
    *) break ;;
  esac
done
[ "$#" -gt 0 ] || { echo "usage: bash scripts/seed-verdict-store.sh [--keep <dir>] [--jobs <n>] [--dirty-ok] <fixture>[@consumer] [...]" >&2; exit 2; }
case "$jobs" in ''|*[!0-9]*|??????*) echo "seed-verdict-store: --jobs wants 1 to 99999, got '$jobs'" >&2; exit 2 ;; esac
[ "$((10#$jobs))" -ge 1 ] || { echo "seed-verdict-store: --jobs wants 1 to 99999, got '$jobs'" >&2; exit 2; }
jobs=$((10#$jobs)); [ "$jobs_set" = 0 ] || jobs_arg="$jobs"
seen=" "
for fx in "$@"; do
  case "${fx%@consumer}" in ''|*[!A-Za-z0-9._-]*|.*) echo "seed-verdict-store: '$fx' is not a fixture name" >&2; exit 2 ;; esac
  case "$seen" in *" $fx "*) echo "seed-verdict-store: $fx is named twice" >&2; exit 2 ;; esac
  seen="$seen$fx "
done
HOOK="$PWD/.githooks/pre-push"
[ -f "$HOOK" ] && [ -f "$PWD/core/scripts/hermetic-run.sh" ] \
  || { echo "seed-verdict-store: run from the root of a worktree (no .githooks/pre-push or core/scripts/hermetic-run.sh here)" >&2; exit 2; }
st="$(git status --porcelain)" || { echo "seed-verdict-store: git status failed" >&2; exit 2; }
[ -z "$st" ] || [ "$dirty_ok" = 1 ] || { echo "seed-verdict-store: worktree is dirty; seed from a clean worktree detached at the pushed sha" >&2; exit 2; }
work="$(mktemp -d "${TMPDIR:-/tmp}/seedvs.XXXXXX")" || exit 2
# THE SEEDER LEAVES ITS OWN RECORD IN A FILE, whatever launched it: ${TMPDIR:-/tmp}/seedvs.exits, appended, outside $work
# and never on stdout or stderr (scripts/seed-triage.sh refuses any line the seeder prints of its own). Two lines per run:
#   START pid=<pid> cwd=<cwd> units=<names>
#   END pid=<pid> rc=<n> signal=<TERM|INT|HUP|none> done=<units with an rc file>/<plain units>
# A pid with START and no END died untrappably (SIGKILL, the one limit); an END with signal=TERM|INT|HUP says a launcher
# stopped it. A signal sent to the seeder ALONE is handled when its foreground xargs returns (bash defers a trap past a
# foreground command); a launcher that signals the whole group stops xargs too. Builtins only, no exec. The EXIT trap is
# the one that removes $work. WITH THE SLOT POOL ON the plain xargs is a background group of its own (`$svs_xp`) and the
# shell sits in `wait`, so a signal is answered at once: svs_exit writes the feeder's stop file, so nothing further
# starts, and passes the stop on to that group as it does to the census's. A stop waits for the census to end, and with
# --keep its output is kept: the census says there which signal stopped it and which units it stopped.
svs_cpid=""; svs_xp=""; svs_sig=none; svs_units="$*"; svs_rec="${TMPDIR:-/tmp}/seedvs.exits"
printf 'START pid=%s cwd=%s units=%s\n' "$$" "$PWD" "$svs_units" 2>/dev/null >> "$svs_rec" || true
# svs_job <pid>: 0 while it is a running job of this shell. bash collects a child the moment it ends, and its number is free from then on.
svs_job() { svs_l="$(jobs -pr)"; case $'\n'"$svs_l"$'\n' in *$'\n'"$1"$'\n'*) return 0 ;; esac; return 1; }
svs_exit() {
  svs_rc=$?
  trap '' TERM INT HUP
  svs_done=0; svs_all=0
  for svs_u in $svs_units; do
    case "$svs_u" in --*|*@consumer) continue ;; esac
    [ -d "$work" ] || break
    svs_all=$((svs_all + 1)); [ -f "$work/$svs_u.rc" ] && svs_done=$((svs_done + 1))
  done
  printf 'END pid=%s rc=%s signal=%s done=%s/%s\n' "$$" "$svs_rc" "$svs_sig" "$svs_done" "$svs_all" 2>/dev/null >> "$svs_rec" || true
  # The census runs as its own process group (set -m around its spawn); a stop signal or an early exit ends that group.
  [ -z "${svs_cpid:-}" ] || ! svs_job "$svs_cpid" || kill -TERM -- "-$svs_cpid" 2>/dev/null || true
  [ -z "${svs_xp:-}" ] || { : > "$work/.pr/.stop"; ! svs_job "$svs_xp" || kill -TERM -- "-$svs_xp"; wait "$svs_xp"; } 2>/dev/null || true
  [ -z "${svs_cpid:-}" ] || wait "$svs_cpid" 2>/dev/null || true
  [ -z "$keep" ] || [ ! -f "$work/cons.out" ] || cp "$work/cons.out" "$keep/consumer.out" 2>/dev/null || true
  rm -rf "$work"
}
trap svs_exit EXIT
trap 'svs_sig=TERM; exit 143' TERM
trap 'svs_sig=INT; exit 130' INT
trap 'svs_sig=HUP; exit 129' HUP
awk '/^fxcount_arm\(\) \{/ { on = 1 } on { print } on && /^}/ { exit }' "$HOOK" > "$work/arm.sh"
if [ ! -s "$work/arm.sh" ] || ! grep -q '^fxcount_arm() {' "$work/arm.sh" || ! grep -q 'vk=' "$work/arm.sh"; then
  echo "seed-verdict-store: could not extract fxcount_arm from $HOOK" >&2; exit 2
fi
# shellcheck disable=SC1090
. "$work/arm.sh" || exit 2
sp_on=0; sp_lib=""; sp_b="${AI_DLC_VERDICT_STORE:-}"
[ -n "$sp_b" ] || [ -z "${HOME:-}" ] || sp_b="$HOME/.cache/ai-dlc/verdicts"
case "$sp_b" in */counted-*) sp_b="${sp_b%/counted-*}" ;; esac
if [ "${PREPUSH_POOL_DEPTH:-0}" = 0 ] && [ -n "$sp_b" ] && { [ -z "${AI_DLC_VERDICT_STORE:-}" ] || [ -r "$sp_b/slot-pool/policy" ]; }; then
  for c in scripts/ai-dlc/slot-pool.sh core/scripts/slot-pool.sh; do [ -f "$c" ] && { sp_lib="$c"; break; }; done
  if [ -z "$sp_lib" ]; then [ ! -r "$sp_b/slot-pool/policy" ] || echo "slot pool: off for this run: no slot-pool.sh at scripts/ai-dlc/ or core/scripts/" >&2
  elif . "$sp_lib" && slot_init seed; then sp_on=1; fi
fi
if [ "$sp_on" = 1 ]; then
  echo "seed-verdict-store: slot pool on: the push-gate wait is the pool's"
elif [ -f "$PWD/scripts/gate-wait.sh" ]; then . "$PWD/scripts/gate-wait.sh" && gate_wait seed-verdict-store; else echo "seed-verdict-store: wait skipped, no scripts/gate-wait.sh here, so a running push gate is not checked"; fi
POOL_DEPTH_IN=0
fxcount_arm > "$work/arm.out" 2>&1 || { cat "$work/arm.out" >&2; echo "seed-verdict-store: arming failed" >&2; exit 2; }
case "${AI_DLC_VERDICT_STORE:-}" in */counted-[0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f][0-9a-f]) ;; *) echo "seed-verdict-store: arming set no counted store" >&2; exit 2 ;; esac
echo "counted store: $AI_DLC_VERDICT_STORE"
# ONE UNIT, ONE RC FILE. xargs's own exit lumps several causes together (123, 124, 125), so it is not read: each
# unit writes <fx>.rc as its last act, and the report below requires one per fixture.
cat > "$work/unit.sh" <<'UNIT_END'
w="$1"; k="$2"; fx="$3"
[ ! -d "$w/.pr" ] || printf '%s\n' "$$" > "$w/.pr/$fx.k"
PREPUSH_POOL_DEPTH=1 bash core/scripts/hermetic-run.sh "$fx" > "$w/$fx.out" 2>&1 < /dev/null; rc=$?
if [ -n "$k" ]; then ( cp "$w/$fx.out" "$k/$fx.out" ) || rc=keep; fi
printf '%s\n' "$rc" > "$w/$fx.rc"
[ ! -d "$w/.pr" ] || : > "$w/.pr/$fx.k"
UNIT_END
# `<fx>@consumer` names are split off here and run by the census; the plain names keep the loop below.
cons=""; plain=""
for fx in "$@"; do
  case "$fx" in *@consumer) cons="$cons ${fx%@consumer}" ;; *) plain="$plain $fx" ;; esac
done
# LONGEST-FIRST, as .githooks/pre-push's DISPATCH LONGEST-FIRST block orders its pool: a clean row, else its `@red` row,
# else 999999 (first). Writes `<cost> <name>` lines, longest first, to $2 from the names on $3...
svs_lpt() {
  svs_rec_f="$1"; svs_out_f="$2"; shift 2
  if [ -s "$svs_rec_f" ] && [ "$#" -gt 0 ]; then
    printf '%s\n' "$@" | awk 'NR==FNR { if (NF == 2) { k = $1; if (sub(/@red$/, "", k)) red[k] = $2; else prev[k] = $2 }; next }
         { print (($0 in prev) ? prev[$0] : (($0 in red) ? red[$0] : 999999)) " " NR " " $0 }' "$svs_rec_f" - | sort -k1,1nr -k2,2n > "$svs_out_f"
  else svs_i=0; for svs_n in "$@"; do svs_i=$((svs_i + 1)); printf '0 %s %s\n' "$svs_i" "$svs_n"; done > "$svs_out_f"; fi
}
svs_sum() { awk '$1 < 999999 { s += $1 } END { print s + 0 }' "$1"; }
svs_names() { cut -d' ' -f3- "$1"; }
svs_gc="$(git rev-parse --git-common-dir 2>/dev/null)" || svs_gc=.git
# shellcheck disable=SC2086
svs_lpt "$svs_gc/ai-dlc-fixture-durations" "$work/plain.lpt" $plain
# shellcheck disable=SC2086
svs_lpt "$svs_gc/ai-dlc-fixture-durations" "$work/cons.lpt" $cons
# shellcheck disable=SC2086
set -- $plain
pjobs="$jobs"; cjobs="$jobs"; conc=0
np="$#"; nc="$(grep -c . "$work/cons.lpt")" || nc=0
if [ "$sp_on" = 1 ] && [ -z "$jobs_arg" ]; then
  pjobs="$(slot_width "" "$np")"; cjobs="" # the census finds its own width: a worker a unit with the pool on, its default without
  [ "$np" -eq 0 ] || [ "$nc" -eq 0 ] || conc=1
elif [ -n "$cons" ] && [ "$#" -gt 0 ] && [ "$jobs" -ge 2 ]; then
  conc=1
  sp="$(svs_sum "$work/plain.lpt")"; sc="$(svs_sum "$work/cons.lpt")"
  if [ "$((sp + sc))" -eq 0 ]; then sp="$np"; sc="$nc"; fi
  cjobs=$(( (jobs * sc + (sp + sc) / 2) / (sp + sc) ))
  [ "$cjobs" -ge 1 ] || cjobs=1
  [ "$cjobs" -le "$((jobs - 1))" ] || cjobs=$((jobs - 1))
  pjobs=$((jobs - cjobs))
fi
cdo=""; [ "$dirty_ok" != 1 ] || cdo=--dirty-ok
# svs_census is started by svs_cstart and collected by svs_cwait alone: the subshell becomes the census, so `$!` is the census itself
# and `wait` gives the status it ended with.
svs_census() {
  svs_only=""; for svs_n in $(svs_names "$work/cons.lpt"); do svs_only="$svs_only $svs_n"; done
  # shellcheck disable=SC2086
  exec bash scripts/census-consumer-layout.sh --only "$svs_only" ${cjobs:+--jobs "$cjobs"} $cdo ${keep:+--keep "$keep"} > "$work/cons.out" 2>&1 < /dev/null
}
svs_cstart() { set -m; svs_census & svs_cpid=$!; set +m; }
svs_cwait() { wait "$svs_cpid"; crc=$?; svs_cpid=""; }
[ "$conc" != 1 ] || svs_cstart
# THE POOL-ON FORM: xargs reads the feeder on descriptor 9 (a process substitution, so `$!` is xargs and leads the group).
# `set -m`, never a plain `&`: bash 3.2 starts a plain background job with SIGINT ignored, and every unit would inherit it.
# Opens the substitution on 9 and closes bash's own copy of it, which every unit would inherit.
sp_fd9() { exec 9< "$1"; case "$1" in /dev/fd/*) eval "exec ${1##*/}<&-" ;; esac; }
svs_pooled() {
  svs_names "$work/plain.lpt" > "$work/order"; mkdir "$work/.pr" || exit 2
  set -m
  { sp_fd9 <(slot_feed "$work/.pr" "$work/.pr/.stop" --width "$pjobs" < "$work/order")
    exec xargs -P "$pjobs" -n 1 bash "$work/unit.sh" "$work" "$keep" <&9 9<&-; } &
  svs_xp=$!
  set +m
  printf '%s\n' "$svs_xp" > "$work/.pr/.xp"
  wait "$svs_xp"; svs_xp=""
  slot_end_line "$work/.pr"
}
if [ "$#" -eq 0 ]; then :
elif [ "$sp_on" = 1 ]; then svs_pooled
else svs_names "$work/plain.lpt" | xargs -P "$pjobs" -n 1 bash "$work/unit.sh" "$work" "$keep"; fi
[ "$conc" != 1 ] || svs_cwait
fail=0
for fx in "$@"; do
  rc="$(cat "$work/$fx.rc" 2>/dev/null)" || rc=""
  case "$rc" in
    keep) echo "seed-verdict-store: could not keep $fx's output in $keep" >&2; exit 2 ;;
    ''|*[!0-9]*) echo "seed-verdict-store: $fx's unit left no rc, so it gave no verdict" >&2; exit 2 ;;
  esac
  printf '%s rc=%s\n' "$fx" "$rc"
  if [ "$rc" != 0 ]; then
    fail=1
    # A red prints the verdict lines (never a bare tail, which hid the J3 rows above it), plus the hermetic-run trailer;
    # with no verdict line at all it prints the whole output. The verdict lines include a fixture's evidence lines, the
    # ones indented `      | ` under its FAIL line (A00's stderr print and cwd_why in enforcement-map-sites, among others).
    if grep -Eq 'FAIL|J[1-5]|BROKEN|ERROR|REQUIRED input' "$work/$fx.out"; then
      grep -E "FAIL|J[1-5]|BROKEN|ERROR|REQUIRED input|^hermetic-run: $fx: rc=|^      [|] " "$work/$fx.out"
    else cat "$work/$fx.out"; fi
  fi
done
if [ -n "$cons" ]; then
  [ "$conc" = 1 ] || { svs_cstart; svs_cwait; }
  if [ -n "$keep" ]; then ( cp "$work/cons.out" "$keep/consumer.out" ) || { echo "seed-verdict-store: could not keep the consumer output in $keep" >&2; exit 2; }; fi
  case "$crc" in
    0|1) ;;
    *) n="$(grep -cE '@consumer (ok|FAIL)$' "$work/cons.out")" || n=0
       echo "seed-verdict-store: the consumer census ended with status $crc, not 0 or 1, so nothing of it is reported: $n of $nc unit(s) have a verdict. Its last lines:" >&2
       tail -n 8 "$work/cons.out" >&2; exit 2 ;;
  esac
  for fx in $cons; do
    if ( grep -qxF "${fx}@consumer ok" "$work/cons.out" ); then printf '%s@consumer rc=0\n' "$fx"
    elif grep -qF "${fx}@consumer not selected" "$work/cons.out"; then printf '%s@consumer not-selected (record current; nothing ran)\n' "$fx"
    elif grep -qxF "${fx}@consumer FAIL" "$work/cons.out"; then printf '%s@consumer rc=1\n' "$fx"; fail=1
    else echo "seed-verdict-store: ${fx}@consumer gave no verdict (census exit $crc):" >&2; tail -n 8 "$work/cons.out" >&2; exit 2; fi
  done
  [ "$fail" = 0 ] || grep -E '^census: |^--- |^ ' "$work/cons.out"
fi
exit "$fail"
}
# Loadable: sourced, this file defines svs_main and runs nothing; executed, it runs it (core/fixtures/lib/inproc.sh).
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
svs_main "$@"
