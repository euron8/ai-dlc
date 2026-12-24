#!/bin/bash
# census-consumer-layout.sh -- the ONE-TIME consumer-layout census the push gate reuses (BL-1043).
#
#   bash scripts/census-consumer-layout.sh [--jobs N] [--pool <extracted FIXTURE_POOL span>] [--only "<fx> ..."]
#                                          [--dirty-ok] [--predict] [--keep <dir>]
#
# Run from the ROOT of a clean worktree detached at the exact sha to be pushed. It builds the consumer-layout
# tree the way the hook's suite step does (scripts/install.sh into a fresh scratch tree with `_bmad/` over the
# hook's fixed root commit, one commit), then drives the HOOK'S OWN cl_select, cl_publish and cl_write: the
# FIXTURE_POOL span is extracted from .githooks/pre-push at run time and sourced, so the keys, the selection and
# the records are the hook's and cannot drift from it. cl_select runs in `census` mode, the one mode that selects
# without an existing record; every selected unit runs as the pool runs `<fx>@consumer` (hermetic-run.sh --root
# <tree> for a declared fixture, its run.sh from the tree otherwise). EVERY PASS IS KEPT THE MOMENT IT HAPPENS, in
# the SHARED verdict store base (AI_DLC_VERDICT_STORE, default ~/.cache/ai-dlc/verdicts, never a counted-<vk>
# store): hermetic-run.sh writes a declared unit's store entry, and cl_publish its placement record under
# <base>/consumer-placement-keys/<repository root commit>. A unit that fails gets neither, so the next run runs it.
# `--pool` sources the span from that file instead; core/fixtures/prepush-pool-depth drives its mutated spans
# through it.
#
# WHY IT EXISTS: a push never runs every shipping fixture in the consumer layout. With no record at all the
# hook FAILs its consumer-layout step and names this script; after it, a push runs only the units whose
# installed inputs moved. Re-running it is safe, and so is stopping it: a unit already recorded at these inputs
# is not selected again, from this clone or any other.
#
# --predict selects and prints `run <fx>@consumer` for every unit a push of this tree would run, then stops: nothing is
# run, no record or store entry is written, and the clean-tree refusal does not apply (scripts/predict-push-set.sh
# calls it). --only "<fx> ..." runs just the named units of that selection (a name the selection does not hold is
# reported `not selected`: its record is current), which is how scripts/seed-verdict-store.sh seeds `<fx>@consumer`
# names. --dirty-ok lets a dirty tree run; the keys are built from the tree that ran. Before any unit runs the script
# waits while a push gate runs (scripts/gate-wait.sh); with the box-wide slot pool on (core/scripts/slot-pool.sh) each unit
# waits for a slot instead, and without --jobs there is a worker for each unit. --keep <dir> (an existing directory) copies each red unit's WHOLE
# log to <dir>/<fx>@consumer.out, beside the last 8 lines printed (scripts/seed-verdict-store.sh passes its own --keep);
# a copy that fails prints a line and changes no verdict or exit code.
#
# Output: the tree, the selection line cl_select prints with its verdict-store line naming every `<fx>@consumer` unit
# skipped on a store entry or an unconfirmed placement record, one `<fx>@consumer ok|FAIL` line per unit run (`<fx>@consumer no verdict: <why>` for one that could not start or was stopped), and a summary. A run stopped by INT, TERM or HUP says so in one line, with how many units have a verdict. Exit 0 when every selected unit passed, 1 on any red (each named), 2 on a refusal (wrong cwd, dirty
# tree, the span not extractable, the install failed, the keys could not be built).
set -u
jobs=4; jobs_arg=""; pool=""; only=""; dirty_ok=0; predict=0; keep=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --jobs) jobs="${2:-}"; jobs_arg="$jobs"; shift 2 || { echo "census-consumer-layout: --jobs needs a value" >&2; exit 2; } ;;
    --pool) pool="${2:-}"; shift 2 || { echo "census-consumer-layout: --pool needs a file" >&2; exit 2; } ;;
    --only) only="${2:-}"; shift 2 || { echo "census-consumer-layout: --only needs a name list" >&2; exit 2; }
            [ -n "$only" ] || { echo "census-consumer-layout: --only needs a name list" >&2; exit 2; } ;;
    --dirty-ok) dirty_ok=1; shift ;;
    --predict) predict=1; shift ;;
    --keep) keep="${2:-}"; shift 2 || { echo "census-consumer-layout: --keep needs a directory" >&2; exit 2; }
            [ -d "$keep" ] || { echo "census-consumer-layout: --keep needs an existing directory" >&2; exit 2; } ;;
    *) echo "usage: bash scripts/census-consumer-layout.sh [--jobs N] [--pool <span file>] [--only \"<fx> ...\"] [--dirty-ok] [--predict] [--keep <dir>]" >&2; exit 2 ;;
  esac
done
case "$jobs" in ''|*[!0-9]*|0) echo "census-consumer-layout: --jobs must be a positive integer" >&2; exit 2 ;; esac
HOOK="$PWD/.githooks/pre-push"
[ -f "$HOOK" ] && [ -f "$PWD/scripts/install.sh" ] \
  || { echo "census-consumer-layout: run from the root of a worktree (no .githooks/pre-push or scripts/install.sh here)" >&2; exit 2; }
st="$(git status --porcelain)" || { echo "census-consumer-layout: git status failed" >&2; exit 2; }
[ -z "$st" ] || [ "$dirty_ok" = 1 ] || [ "$predict" = 1 ] || { echo "census-consumer-layout: worktree is dirty; run from a clean worktree detached at the pushed sha" >&2; exit 2; }
work="$(mktemp -d "${TMPDIR:-/tmp}/clcensus.XXXXXX")" || exit 2
tree="$(mktemp -d /tmp/cl.XXXXXX)" || exit 2
# xargs is a background group (`$cl_xp`) and this shell sits in `wait`, so a signal to it alone is answered at once: with the slot pool
# on the stop writes the feeder's stop file, and the group gets a TERM. xargs does not wait for its units, so the tree and the logs
# are removed only once the GROUP is empty. Never a KILL: a unit that ignores TERM is waited for, and a line says so. A child a fixture
# put in another group is that fixture's runner's to end.
cl_xp=""; out=""; cl_listed=""
cleanup() {
  local i=0
  trap '' INT TERM HUP
  if [ -n "$cl_xp" ]; then
    { [ ! -d "$out/.pr" ] || : > "$out/.pr/.stop"; kill -TERM -- "-$cl_xp"; wait "$cl_xp"; } 2>/dev/null
    while kill -0 -- "-$cl_xp" 2>/dev/null; do
      i=$((i + 1)); [ "$i" != 50 ] || echo "census-consumer-layout: stopping: waiting for units of process group $cl_xp that have not ended on TERM"
      sleep 0.1
    done
  fi
  rm -rf -- "$work" "$tree"
}
cl_stop() { # <signal> <status>
  local b n=0 m=0
  if [ -z "$cl_listed" ]; then echo "census-consumer-layout: stopped by $1 before any unit was selected"; exit "$2"; fi
  while IFS= read -r b; do
    [ -n "$b" ] || continue
    m=$((m + 1)); [ ! -s "$out/$b@consumer" ] || n=$((n + 1))
  done < "$out/.cl.sel"
  echo "census-consumer-layout: stopped by $1: $n of $m selected units have a verdict"
  exit "$2"
}
trap cleanup EXIT; trap 'cl_stop INT 130' INT; trap 'cl_stop TERM 143' TERM; trap 'cl_stop HUP 129' HUP
if [ -n "$pool" ]; then cp "$pool" "$work/pool.sh" || { echo "census-consumer-layout: cannot read --pool $pool" >&2; exit 2; }
else sed -n '/^# FIXTURE_POOL_BEGIN$/,/^# FIXTURE_POOL_END$/p' "$HOOK" > "$work/pool.sh"; fi
grep -q '^cl_select() ' "$work/pool.sh" && grep -q '^cl_write() ' "$work/pool.sh" && grep -q '^cl_tree_init() ' "$work/pool.sh" \
  || { echo "census-consumer-layout: could not extract cl_select and cl_write from ${pool:-$HOOK}" >&2; exit 2; }
# The tree, as the hook's suite step builds it.
# shellcheck disable=SC1090
. "$work/pool.sh" > /dev/null 2>&1
sp_depth="${PREPUSH_POOL_DEPTH:-0}"; unset PREPUSH_POOL_DEPTH; POOL_DEPTH_IN=0
# The hook's own cl_tree_init: its fixed root commit is the one consumer project id, so the store entries written
# here are the ones a push reads.
if ! { mkdir "$tree/_bmad" && cl_tree_init "$tree"; } > /dev/null 2>&1; then
  echo "census-consumer-layout: git init $tree failed" >&2; exit 2
fi
if ! bash scripts/install.sh "$tree" > "$work/install.log" 2>&1; then
  echo "census-consumer-layout: scripts/install.sh $tree failed:" >&2; tail -n 5 "$work/install.log" >&2; exit 2
fi
if ! { git -C "$tree" add -A && GIT_AUTHOR_NAME=ai-dlc GIT_AUTHOR_EMAIL=ai-dlc@invalid GIT_COMMITTER_NAME=ai-dlc \
    GIT_COMMITTER_EMAIL=ai-dlc@invalid GIT_AUTHOR_DATE=2000-01-01T00:00:00Z GIT_COMMITTER_DATE=2000-01-01T00:00:00Z \
    git -C "$tree" -c commit.gpgsign=false commit -q --no-verify -m 'consumer-layout tree'; } > /dev/null 2>&1; then
  echo "census-consumer-layout: the tree's commit failed" >&2; exit 2
fi
echo "tree: $tree"
out="$work/out"; mkdir -p "$out" || exit 2
cl_tree="$tree"
cl_select "$out" census
if [ -s "$out/.cl.refused" ]; then echo "census-consumer-layout: $(sed -n 1p "$out/.cl.refused")" >&2; exit 2; fi
if [ "$predict" = 1 ]; then
  n_sel="$(grep -c . "$out/.cl.sel")" || n_sel=0
  echo "CONSUMER $n_sel"
  awk '{ print "run " $0 "@consumer" }' "$out/.cl.sel"
  exit 0
fi
if [ -n "$only" ]; then
  : > "$out/.cl.only"
  for b in $only; do
    b="${b%@consumer}"
    if grep -qxF "$b" "$out/.cl.sel"; then printf '%s\n' "$b" >> "$out/.cl.only"; else printf '%s@consumer not selected: its record is current\n' "$b"; fi
  done
  cp "$out/.cl.only" "$out/.cl.sel"
fi
cl_listed=1
sp_on=0; sp_lib=""; sp_b="${AI_DLC_VERDICT_STORE:-}"
[ -n "$sp_b" ] || [ -z "${HOME:-}" ] || sp_b="$HOME/.cache/ai-dlc/verdicts"
case "$sp_b" in */counted-*) sp_b="${sp_b%/counted-*}" ;; esac
if [ "$sp_depth" = 0 ] && [ -n "$sp_b" ] && { [ -z "${AI_DLC_VERDICT_STORE:-}" ] || [ -r "$sp_b/slot-pool/policy" ]; }; then
  for c in scripts/ai-dlc/slot-pool.sh core/scripts/slot-pool.sh; do [ -f "$c" ] && { sp_lib="$c"; break; }; done
  if [ -z "$sp_lib" ]; then [ ! -r "$sp_b/slot-pool/policy" ] || echo "slot pool: off for this run: no slot-pool.sh at scripts/ai-dlc/ or core/scripts/" >&2
  elif . "$sp_lib" && slot_init census; then sp_on=1; fi
fi
if [ "$sp_on" = 1 ]; then
  echo "census-consumer-layout: slot pool on: the push-gate wait is the pool's"
  jobs="$(slot_width "$jobs_arg" "$(grep -c . "$out/.cl.sel")")"
  mkdir -p "$out/.pr" || exit 2
elif [ -f "$PWD/scripts/gate-wait.sh" ]; then . "$PWD/scripts/gate-wait.sh" && gate_wait census-consumer-layout; else echo "census-consumer-layout: wait skipped, no scripts/gate-wait.sh here, so a running push gate is not checked"; fi
# Each selected unit, as the pool runs `<fx>@consumer`: from the tree, with its own TMPDIR and a scratch store.
mkdir -p "$out/.log" || exit 2
cat > "$work/unit.sh" <<'UNIT'
#!/bin/bash
ct="$1"; out="$2"; cf="$3"; k=/dev/null; [ ! -d "$out/.pr" ] || k="$out/.pr/$cf.k"; t=""
# The fixture gets the same signal, and bash runs a trap once its foreground child has ended: the directory is not removed under it.
stopped() { # <signal>; a unit that has its verdict goes on to record and report it
  [ ! -s "$out/$cf@consumer" ] || return 0
  trap '' INT TERM HUP
  printf '%s@consumer no verdict: stopped by %s\n' "$cf" "$1"
  [ -z "$t" ] || rm -rf -- "$t"
  : > "$k"
  exit 0
}
trap 'stopped INT' INT; trap 'stopped TERM' TERM; trap 'stopped HUP' HUP
printf '%s\n' "$$" > "$k"
t="$(mktemp -d /tmp/cu.XXXXXX)" || { : > "$k"; printf '%s@consumer no verdict: could not make a temp dir under /tmp\n' "$cf"; exit 0; }
if [ -f "$ct/tests/fixtures/$cf/inputs.decl" ]; then set -- bash "$ct/scripts/ai-dlc/hermetic-run.sh" --root "$ct" "$cf"
else set -- bash "tests/fixtures/$cf/run.sh"; fi
cs=""; read -r cs < "$out/.cl.store"
if [ -n "$cs" ] && ( cd "$ct" && TMPDIR="$t" env -u FXCOUNT_RC -u FXCOUNT_DIR -u FXCOUNT_JUDGE -u AI_DLC_FX_CL_TREE -u PREPUSH_POOL_DEPTH \
     AI_DLC_VERDICT_STORE="$cs" "$@" ) < /dev/null > "$out/.log/$cf@consumer" 2>&1; then v=ok; else v=FAIL; fi
printf '%s' "$v" > "$out/$cf@consumer"
trap '' INT TERM HUP # from here a stop would cut only the record and the clean-up, which end by themselves
# A PASS IS KEPT THE MOMENT IT HAPPENS: the hook's own cl_publish, as cl_select wrote it, never batched for the end.
[ "$v" != ok ] || { . "$out/.cl.pub" && cl_publish "$out" "$cf"; }
printf '%s@consumer %s\n' "$cf" "$v"
rm -rf -- "$t"
: > "$k"
UNIT
tr '\n' '\000' < "$out/.cl.sel" > "$work/order"
if [ ! -s "$out/.cl.sel" ]; then :
elif [ "$sp_on" = 1 ]; then
  # xargs reads the feeder on descriptor 9 and leads its own group; `set -m`, because a plain `&` ignores SIGINT.
  # Opens the substitution on 9 and closes bash's own copy of it, which every unit would inherit.
  sp_fd9() { exec 9< "$1"; case "$1" in /dev/fd/*) eval "exec ${1##*/}<&-" ;; esac; }
  set -m
  { sp_fd9 <(slot_feed "$out/.pr" "$out/.pr/.stop" --width "$jobs" --nul < "$work/order")
    exec xargs -0 -n 1 -P "$jobs" bash "$work/unit.sh" "$tree" "$out" <&9 9<&-; } &
  cl_xp=$!
  set +m
  printf '%s\n' "$cl_xp" > "$out/.pr/.xp"
  wait "$cl_xp"; cl_xp=""
  slot_end_line "$out/.pr"
else
  set -m
  { exec xargs -0 -n 1 -P "$jobs" bash "$work/unit.sh" "$tree" "$out" < "$work/order"; } &
  cl_xp=$!
  set +m
  wait "$cl_xp"; cl_xp=""
fi
n_sel="$(grep -c . "$out/.cl.sel")" || n_sel=0
n_ok=0; n_fail=0; n_none=0; reds=""
while IFS= read -r b; do
  [ -n "$b" ] || continue
  case "$(cat "$out/$b@consumer" 2>/dev/null)" in
    ok) n_ok=$((n_ok + 1)) ;;
    FAIL) n_fail=$((n_fail + 1)); reds="$reds $b" ;;
    *) n_none=$((n_none + 1)); reds="$reds $b(no verdict)" ;;
  esac
done < "$out/.cl.sel"
cl_write "$out"
kd="$(cat "$out/.cl.keys")"; n_rec=0
for f in "$kd"/*.key; do [ -f "$f" ] && n_rec=$((n_rec + 1)); done
echo "census: $n_sel unit(s) run, $n_ok passed and recorded, $n_fail failed, $n_none gave no verdict; $n_rec record(s) now in $kd"
if [ -n "$reds" ]; then
  echo "census: no record for:$reds"
  for b in $reds; do b="${b%(no verdict)}"; echo "--- $b@consumer (last 8 lines)"; tail -n 8 "$out/.log/$b@consumer" 2>/dev/null
    [ -z "$keep" ] || cp "$out/.log/$b@consumer" "$keep/$b@consumer.out" 2>/dev/null || echo "census: could not keep $b@consumer's log in $keep"; done
  exit 1
fi
exit 0
