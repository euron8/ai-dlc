#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# reconcile-pull-driver-b/run.sh -- shard 'b' of reconcile-pull-driver: the arms for the apply start line and driver.lock,
# the apply writes-moved remedy, the single layer-verdict record deliver renders (and its refusal), and a refused round's
# store seeding the next round (BL-1190).
#
# THIS IS A SCHEDULING BOUNDARY, NOT A SUBJECT BOUNDARY. It drives the same subject through the sibling's seed.sh and
# escalation-validator.seed, and builds only the worlds its arms read (k, hr and a delivered pull), so the sibling's
# invocation and assertion counts do not carry these arms.
#
# Arms:
#   E2     the apply writes-moved remedy of an unfinished pull names re-apply and says finish and merge are not the remedy.
#   F      apply prints APPLY-STARTED pid=<n> before the render and holds driver.lock: gone after exit 0, 2 and 3; a live
#          holder refuses (REFUSED apply-running); a live pid with another start time and a dead pid are taken over.
#   F takeover race  two takers of one stale lock, interleaved by construction: one owner, one refusal.
#   S2     deliver renders one decisions row per register line the pull's --list-adjudications keys, and drops a model's
#          equal-digest duplicate; other kinds and unkeyed rows stay.
#   S2-fallback  a render that fails (no jq on PATH, a present register) prints the append instruction and deliver still succeeds; a healthy render prints none.
#   rr     a refused round's store seeds the next round: after a register and decisions-file edit that leaves layer-drift's rows unchanged only layer-drift starts,
#          and the seeded round's region and HARD rows equal a full render of the same inputs.
#   rr-clear  a register line that clears HARD-LAYER-ADJUDICATION-MISSING after a refused round: the seeded round re-runs
#          hard-blockers on layer-drift's changed rows (2 starts), drops the row, and equals a full render of the same inputs.
#
# Usage: bash core/fixtures/reconcile-pull-driver-b/run.sh   (from the repository root)
# Exit:  0 every assertion holds (or SKIP on a consumer whose engine predates the driver); 1 a regression; 2 fixture broken.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
PARENT="$HERE/../reconcile-pull-driver"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
[ -f "$PARENT/seed.sh" ] && . "$PARENT/seed.sh" || { echo "FIXTURE BROKEN: cannot source the sibling's seed.sh" >&2; exit 2; }

# THE ROOT IS THE WORKING DIRECTORY (fixture-contract C1); both layouts resolve from it.
ROOT="$(pwd -P)"
if [ -f "$ROOT/core/skills/ai-dlc-update/reconcile/apply.sh" ]; then
  REC_SRC="$ROOT/core/skills/ai-dlc-update/reconcile"; HOOK_SRC="$ROOT/core/hooks/ai-dlc-answer-capture.sh"
  ESC_SRC="$ROOT/core/skills/ai-dlc/escalations.md"; REC_REL=core/skills/ai-dlc-update/reconcile; HOOK_REL=core/hooks
elif [ -f "$ROOT/.claude/skills/ai-dlc-update/reconcile/apply.sh" ]; then
  REC_SRC="$ROOT/.claude/skills/ai-dlc-update/reconcile"; HOOK_SRC="$ROOT/.claude/hooks/ai-dlc-answer-capture.sh"
  ESC_SRC="$ROOT/.claude/skills/ai-dlc/escalations.md"; REC_REL=.claude/skills/ai-dlc-update/reconcile; HOOK_REL=.claude/hooks
else
  echo "FIXTURE BROKEN: reconcile/apply.sh not found under $ROOT in either layout (run from the repository root)" >&2
  exit 2
fi
echo "resolved: $REC_SRC"
# THE SUBJECT, AND ITS OLD-TEXT SIGNATURE (a consumer whose engine predates these arms): SKIP, never ok.
if [ ! -f "$REC_SRC/pull.sh" ] || ! grep -q '^pl_render_adjudications() {' "$REC_SRC/pull.sh" || ! grep -qF 'APPLY-STARTED pid=' "$REC_SRC/pull.sh" \
   || ! grep -q '^pl_writes_record() {' "$REC_SRC/pull.sh" \
   || ! grep -q '^pl_hook_pre_gate_repair() {' "$REC_SRC/pull.sh"; then
  echo "SKIP reconcile-pull-driver-b: reconcile/pull.sh with the apply start line, the driver lock and the adjudication render is not installed; it arrives with the pull that carries this fixture"
  fx_skip_exit "$HERE"
fi
[ -f "$HOOK_SRC" ] && [ -f "$ESC_SRC" ] && [ -f "$PARENT/escalation-validator.seed" ] \
  || { echo "FIXTURE BROKEN: the answer-capture hook, escalations.md or the sibling's escalation-validator.seed is missing" >&2; exit 2; }
SCHEMA_SRC=""
for _s in "$ROOT/core/schemas/pipeline-state-paths.json" "$ROOT/.claude/schemas/pipeline-state-paths.json"; do
  [ -f "$_s" ] && { SCHEMA_SRC="$_s"; break; }
done
[ -n "$SCHEMA_SRC" ] || { echo "FIXTURE BROKEN: pipeline-state-paths.json not found under $ROOT in either layout" >&2; exit 2; }
echo "resolved: $SCHEMA_SRC"
for _t in jq git awk ps; do command -v "$_t" >/dev/null 2>&1 || { echo "FIXTURE BROKEN: $_t is not on PATH" >&2; exit 2; }; done

WORK="$(mktemp -d "${TMPDIR:-/tmp}/reconcile-pull-driver-b.XXXXXX")" || { echo "FIXTURE BROKEN: mktemp" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd -P)"
trap 'rm -rf "$WORK"' EXIT

# --- the world copy of reconcile/ and of the answer hook ---------------------------------------------------
# Each copy sits in its own engine dir (no world, no .git/.claude/core/schemas marker) at a path ending in the subject's
# repo path, so the invocation judge matches every start of it (cells.decl).
mkdir -p "$WORK/eng-rec/core/skills/ai-dlc-update" \
  && cp -R "$REC_SRC" "$WORK/eng-rec/core/skills/ai-dlc-update/reconcile" || { echo "FIXTURE BROKEN: cannot copy reconcile/" >&2; exit 2; }
REC="$WORK/eng-rec/core/skills/ai-dlc-update/reconcile"
for _s in pull.sh pull-key.sh apply.sh readopt-override.sh emit-report.sh; do echo "HERMETIC-CONSUMED $REC_REL/$_s"; done
prd_instrument "$REC" "$WORK/prd-on" || { echo "FIXTURE BROKEN: prd_instrument" >&2; exit 2; }
mkdir -p "$WORK/eng-hook/core/hooks" && cp "$HOOK_SRC" "$WORK/eng-hook/core/hooks/ai-dlc-answer-capture.sh" || { echo "FIXTURE BROKEN: cannot copy the answer hook" >&2; exit 2; }
HOOK="$WORK/eng-hook/core/hooks/ai-dlc-answer-capture.sh"
echo "HERMETIC-CONSUMED $HOOK_REL/ai-dlc-answer-capture.sh"
VAL="$PARENT/escalation-validator.seed"

prd_seed_main "$WORK/seed-main" "$ESC_SRC" "$VAL" || { echo "FIXTURE BROKEN: prd_seed_main" >&2; exit 2; }
copy_world() { [ ! -e "$WORK/$2" ] && cp -R "$WORK/$1" "$WORK/$2" || { echo "FIXTURE BROKEN: cannot copy world $1" >&2; exit 2; }; }
SENT_REL=.claude/session-driver/ai-dlc-session-driver.sh
count_on() { printf '%s\n%s\n%s\n%s\n' "$2" "$WORK/$1/c/$SENT_REL" "# driver v1" "${3:-}" > "$WORK/prd-on"; : > "$2"; }
count_off() { rm -f "$WORK/prd-on"; }
pre_rows() { awk -F'\t' -v d="$2" '$2 == "pre" && $1 != "emit-report.sh" && (d == "" || $1 == d)' "$1" | wc -l | tr -d ' '; }
renders() { awk -F'\t' '$1 == "emit-report.sh" && $3 !~ /--verify/' "$1" | wc -l | tr -d ' '; }
answer() { # <cell> <consumer> <question> <answer>: the hook start is tagged FXCELL=<cell>
  local _cell="$1"; shift
  jq -n --arg q "$2" --arg a "$3" \
    '{tool_name:"AskUserQuestion",session_id:"fx-prd",tool_use_id:"fx-prd-tu",tool_response:{answers:{($q):$a}}}' > "$1.payload.json" || return 1
  CLAUDE_PROJECT_DIR="$1" FXCELL="$_cell" bash "$HOOK" < "$1.payload.json" >/dev/null 2>&1
  grep -q -- "$2" "$1/_bmad-output/operator-answers-history.md" 2>/dev/null
}
run_dir() { sed -n 's/^PULL run=\([^ ]*\) .*/\1/p' "$1" | tail -1; }

# ================================ the delivery stubs: a bare file:// origin, consumer hooks, a stub gh ============
mkdir -p "$WORK/bin" || { echo "FIXTURE BROKEN: mkdir bin" >&2; exit 2; }
cat > "$WORK/bin/gh" <<'GHSTUB' && chmod +x "$WORK/bin/gh" || { echo "FIXTURE BROKEN: cannot write the gh stub" >&2; exit 2; }
#!/usr/bin/env bash
sub="${1:-} ${2:-}"; bf=""
while [ $# -gt 0 ]; do case "$1" in --body-file) bf="$2"; shift ;; esac; shift; done
[ -z "$bf" ] || wc -c < "$bf" | tr -d " " > "$GH_LOG"
case "$sub" in
  "pr list") exit 0 ;;
esac
echo https://example.invalid/pr/1
GHSTUB
deliver_env() {
  world_git init -q --bare "$WORK/$1-origin.git" && world_git -C "$WORK/$1/c" remote add origin "file://$WORK/$1-origin.git" || return 1
  printf '%s\n' '#!/usr/bin/env bash' 'git diff --cached --name-only > "$PRECOMMIT_LOG"' > "$WORK/$1/c/.git/hooks/pre-commit" || return 1
  printf '%s\n' '#!/usr/bin/env bash' 'ls "$(git rev-parse --absolute-git-dir)"/ai-dlc-pull/run-*/pr-body.md > "$PREPUSH_LOG" 2>/dev/null; exit 0' > "$WORK/$1/c/.git/hooks/pre-push" || return 1
  chmod +x "$WORK/$1/c/.git/hooks/pre-commit" "$WORK/$1/c/.git/hooks/pre-push"
}
# deliver_with <engine dir> <world> <base> <theirs>: one deliver of world <world>, output in $WORK/<world>-deliver.{out,err},
# tagged FXCELL=dw-<world> (each world is delivered once).
deliver_with() {
  FXCELL="dw-$2" PATH="$WORK/bin:$PATH" GH_LOG="$WORK/$2-gh" PRECOMMIT_LOG="$WORK/$2-precommit" PREPUSH_LOG="$WORK/$2-prepush" \
  GIT_AUTHOR_NAME=fixture GIT_AUTHOR_EMAIL=fixture@invalid GIT_COMMITTER_NAME=fixture GIT_COMMITTER_EMAIL=fixture@invalid \
    bash "$1/pull.sh" deliver "$WORK/$2/dist" "$3" "$WORK/$2/c" "$4" > "$WORK/$2-deliver.out" 2> "$WORK/$2-deliver.err" < /dev/null
}

# ================================ k: the pull applied on its update branch, then ABANDONed ==========================
copy_world seed-main k
Kw="$WORK/k"; KB="$(cat "$Kw/.B")"; KT="$(cat "$Kw/.T")"
chmod +x "$Kw/c/scripts/ai-dlc/validate-gone.sh"
K_ORIG="$(world_git -C "$Kw/c" symbolic-ref -q --short HEAD)"
FXCELL=k bash "$REC/pull.sh" apply "$Kw/dist" "$KB" "$Kw/c" "$KT" > "$WORK/k.out" 2> "$WORK/k.err" < /dev/null; k_rc=$?
k_dg="$(awk '$1 == "ASK" && $2 == "delete-consumer-modified" && $3 == "scripts/validate-gone.sh" {print $4; exit}' "$WORK/k.out")"
answer ans-k "$Kw/c" "Delete validate-gone.sh? digest $k_dg" "keep it" || { echo "FIXTURE BROKEN: the k answer hook wrote no record" >&2; exit 2; }
FXCELL=k2 bash "$REC/pull.sh" apply "$Kw/dist" "$KB" "$Kw/c" "$KT" > "$WORK/k2.out" 2> "$WORK/k2.err" < /dev/null; k2_rc=$?
K_SD=.claude/session-driver/ai-dlc-session-driver.sh
K_BR="$(world_git -C "$Kw/c" symbolic-ref -q --short HEAD)"
world_git -C "$Kw/c" checkout -q "$K_ORIG" 2>/dev/null || { echo "FIXTURE BROKEN: cannot ABANDON world k to $K_ORIG" >&2; exit 2; }
[ "$k_rc" = 3 ] && [ "$k2_rc" = 0 ] && grep -qF '# driver v2 UPSTREAM' "$Kw/c/$K_SD" && [ "$K_BR" != "$K_ORIG" ] && [ -f "$Kw/c/.git/ai-dlc-pull/pull-writes" ] \
  || { echo "FIXTURE BROKEN: world k did not apply on its own branch (rc $k_rc/$k2_rc), or left no pull-writes record" >&2; exit 2; }
for _v in kr kl kd kx; do copy_world k "$_v"; done
printf '# operator edit after the abandon\n' >> "$WORK/kr/c/$K_SD"
FXCELL=kr bash "$REC/pull.sh" apply "$WORK/kr/dist" "$KB" "$WORK/kr/c" "$KT" > "$WORK/kr.out" 2> "$WORK/kr.err" < /dev/null; kr_rc=$?
FXCELL=kr0 bash "$REC/pull.sh" apply "$Kw/dist" "$KB" "$Kw/c" "$KT" > "$WORK/kr0.out" 2> "$WORK/kr0.err" < /dev/null; kr0_rc=$?
# E2: the apply writes-moved remedy of an UNFINISHED pull never steers into `pull.sh finish` (finish-unapplied) or `pull.sh merge`.
if grep -qF 'is not its remedy (it ends finish-unapplied)' "$WORK/kr.err" && grep -qF 're-run `pull.sh apply` with the same arguments' "$WORK/kr.err" \
   && ! grep -qF 'run `pull.sh finish` with the same arguments so the record takes it' "$WORK/kr.err"; then
  ok "E2: the apply writes-moved remedy names re-apply and says finish and merge are not the remedy"
else
  bad "E2: remedy: $(head -c 600 "$WORK/kr.err")"
fi
# F: apply prints its start line before the render, holds driver.lock, and releases it on every exit.
kr0_lk="$Kw/c/.git/ai-dlc-pull/driver.lock"; kr_lk="$WORK/kr/c/.git/ai-dlc-pull/driver.lock"
f_start="$(grep -n '^APPLY-STARTED pid=[0-9][0-9]*$' "$WORK/kr0.out" | head -1 | cut -d: -f1)"; f_pull="$(grep -n '^PULL run=' "$WORK/kr0.out" | head -1 | cut -d: -f1)"
if [ -n "$f_start" ] && [ -n "$f_pull" ] && [ "$f_start" -lt "$f_pull" ] && [ ! -e "$kr0_lk" ] && [ ! -e "$kr_lk" ] && [ "$kr0_rc" = 0 ] && [ "$kr_rc" = 2 ]; then
  ok "F start: APPLY-STARTED pid=<n> precedes the render's PULL line; driver.lock is gone after a normal exit and after a refusal (exit 2)"
else
  bad "F start: rc $kr0_rc/$kr_rc start line $f_start pull line $f_pull lock after exit 0: $([ -e "$kr0_lk" ] && echo present || echo absent), after refusal: $([ -e "$kr_lk" ] && echo present || echo absent)"
fi
# A live owner: this fixture's own pid. A dead owner: a child that has exited and been waited for.
kl_id="$(env -i PATH=/usr/bin:/bin LC_ALL=C ps -o lstart= -p "$$" 2>/dev/null | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
[ -n "$kl_id" ] || { echo "FIXTURE BROKEN: ps -o lstart= gave no start time for this fixture's own pid" >&2; exit 2; }
mkdir "$WORK/kl/c/.git/ai-dlc-pull/driver.lock" && printf '%s\n' "$kl_id" > "$WORK/kl/c/.git/ai-dlc-pull/driver.lock/ident" && printf '%s\n' "$$" > "$WORK/kl/c/.git/ai-dlc-pull/driver.lock/pid" || { echo "FIXTURE BROKEN: cannot seed the live lock" >&2; exit 2; }
FXCELL=kl bash "$REC/pull.sh" apply "$WORK/kl/dist" "$KB" "$WORK/kl/c" "$KT" > "$WORK/kl.out" 2> "$WORK/kl.err" < /dev/null; kl_rc=$?
if [ "$kl_rc" = 2 ] && grep -q "^REFUSED apply-running pid=$$ lock=.*/ai-dlc-pull/driver.lock rc=2\$" "$WORK/kl.out" && grep -q 'rm -f .*driver.lock/pid .*driver.lock/ident && rmdir .*driver.lock' "$WORK/kl.err" \
   && [ "$(cat "$WORK/kl/c/.git/ai-dlc-pull/driver.lock/pid")" = "$$" ] \
   && [ "$(world_git -C "$WORK/kl/c" symbolic-ref -q --short HEAD)" = "$K_ORIG" ]; then
  ok "F lock: a live recorded pid refuses the second apply (REFUSED apply-running pid=<n>), the lock kept, no branch cut"
else
  bad "F lock: rc=$kl_rc out: $(tr '\n' '|' < "$WORK/kl.out" | cut -c1-300) err: $(head -c 300 "$WORK/kl.err")"
fi
# A reused pid: a LIVE pid this fixture owns (its own), recorded with another start time than the process really has.
mkdir "$WORK/kx/c/.git/ai-dlc-pull/driver.lock" && printf '%s\n' "Thu Jan  1 00:00:00 1970" > "$WORK/kx/c/.git/ai-dlc-pull/driver.lock/ident" && printf '%s\n' "$$" > "$WORK/kx/c/.git/ai-dlc-pull/driver.lock/pid" \
  || { echo "FIXTURE BROKEN: cannot seed the reused-pid lock" >&2; exit 2; }
kill -0 "$$" && [ "$(env -i PATH=/usr/bin:/bin LC_ALL=C ps -o lstart= -p "$$" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')" = "$kl_id" ] || { echo "FIXTURE BROKEN: the reused-pid owner is not live with its own start time" >&2; exit 2; }
FXCELL=kx bash "$REC/pull.sh" apply "$WORK/kx/dist" "$KB" "$WORK/kx/c" "$KT" > "$WORK/kx.out" 2> "$WORK/kx.err" < /dev/null; kx_rc=$?
if [ "$kx_rc" = 0 ] && grep -q '^PULL run=' "$WORK/kx.out" && ! grep -q '^REFUSED' "$WORK/kx.out" && [ ! -e "$WORK/kx/c/.git/ai-dlc-pull/driver.lock" ] \
   && [ "$(world_git -C "$WORK/kx/c" symbolic-ref -q --short HEAD)" != "$K_ORIG" ]; then
  ok "F reused pid: a live pid whose recorded start time differs is not the holder; the lock is taken over and the apply proceeds"
else
  bad "F reused pid: rc=$kx_rc out: $(tr '\n' '|' < "$WORK/kx.out" | cut -c1-300) err: $(head -c 300 "$WORK/kx.err")"
fi
( exit 0 ) & kd_pid=$!; wait "$kd_pid"
if kill -0 "$kd_pid" 2>/dev/null; then echo "FIXTURE BROKEN: the dead-owner pid $kd_pid is alive" >&2; exit 2; fi
mkdir "$WORK/kd/c/.git/ai-dlc-pull/driver.lock" && printf '%s\n' "$kd_pid" > "$WORK/kd/c/.git/ai-dlc-pull/driver.lock/pid" || { echo "FIXTURE BROKEN: cannot seed the dead lock" >&2; exit 2; }
FXCELL=kd bash "$REC/pull.sh" apply "$WORK/kd/dist" "$KB" "$WORK/kd/c" "$KT" > "$WORK/kd.out" 2> "$WORK/kd.err" < /dev/null; kd_rc=$?
if [ "$kd_rc" = 0 ] && grep -q '^PULL run=' "$WORK/kd.out" && ! grep -q '^REFUSED' "$WORK/kd.out" && [ ! -e "$WORK/kd/c/.git/ai-dlc-pull/driver.lock" ] \
   && [ "$(world_git -C "$WORK/kd/c" symbolic-ref -q --short HEAD)" != "$K_ORIG" ]; then
  ok "F takeover: a lock whose recorded pid is dead is taken over, the apply proceeds, and the lock is gone after"
else
  bad "F takeover: rc=$kd_rc out: $(tr '\n' '|' < "$WORK/kd.out" | cut -c1-300) err: $(head -c 300 "$WORK/kd.err")"
fi

# F takeover race, by construction (no processes race): pl_lock_take is extracted from pull.sh and run over a stale lock (the dead pid
# above) with `mv` shadowed so that, at the stale taker's rename, a rival has already taken the lock over and holds a LIVE one (this
# fixture's parent). The taker must end refused naming the rival, the rival's lock back in place with its pid, and no lock without a
# pid, stale directory or temporary directory left behind.
LKX="$WORK/lkx"; mkdir -p "$LKX/gd/ai-dlc-pull" || { echo "FIXTURE BROKEN: mkdir lkx" >&2; exit 2; }
awk '/^PL_LOCK=""$/ { p = 1 } /^# pl_writes_arm / { p = 0 } p' "$REC_SRC/pull.sh" > "$LKX/lock-fns.sh"
[ "$(grep -c '^pl_lock_take() {$' "$LKX/lock-fns.sh")" = 1 ] || { echo "FIXTURE BROKEN: pl_lock_take was not extracted from pull.sh" >&2; exit 2; }
mkdir "$LKX/gd/ai-dlc-pull/driver.lock" && printf '%s\n' "$kd_pid" > "$LKX/gd/ai-dlc-pull/driver.lock/pid" || { echo "FIXTURE BROKEN: cannot plant the stale lock" >&2; exit 2; }
LKX_RIVAL="$PPID"; kill -0 "$LKX_RIVAL" || { echo "FIXTURE BROKEN: the rival pid is not live" >&2; exit 2; }
(
  GD="$LKX/gd"; refuse() { echo "REFUSED $1 rc=$2"; exit 2; }
  . "$LKX/lock-fns.sh" || exit 9
  mv() {
    case "$2" in
      *driver.lock.stale.*)
        command mv "$1" "$1.rival-moved" && mkdir "$1" && pl_lock_ident "$LKX_RIVAL" > "$1/ident" && printf '%s\n' "$LKX_RIVAL" > "$1/pid" && rm -rf "$1.rival-moved" || exit 9 ;;
    esac
    command mv "$@"
  }
  pl_lock_take
) > "$LKX/out" 2> "$LKX/err"; lkx_rc=$?
if [ "$lkx_rc" = 2 ] && grep -qx "REFUSED apply-running pid=$LKX_RIVAL lock=$LKX/gd/ai-dlc-pull/driver.lock rc=2" "$LKX/out" \
   && [ "$(cat "$LKX/gd/ai-dlc-pull/driver.lock/pid")" = "$LKX_RIVAL" ] && [ -n "$(cat "$LKX/gd/ai-dlc-pull/driver.lock/ident")" ] \
   && [ "$(ls "$LKX/gd/ai-dlc-pull" | tr '\n' ' ')" = "driver.lock " ]; then
  ok "F takeover race: two takers of one stale lock end with exactly one owner (the rival, its lock intact with pid and ident) and exactly one refusal naming it; no stale or temporary directory is left"
else
  bad "F takeover race: rc=$lkx_rc out: $(tr '\n' '|' < "$LKX/out" | cut -c1-200) err: $(head -c 200 "$LKX/err") dir: $(ls "$LKX/gd/ai-dlc-pull" | tr '\n' ' ')"
fi

# ================================ s2: a delivered pull whose register lines deliver renders ===========================
# World s2: the seed pull applied (the classify row resolved by taking theirs) and finished; deliver is the subject.
copy_world seed-main s2
S2="$WORK/s2"; S2B="$(cat "$S2/.B")"; S2T="$(cat "$S2/.T")"
FXCELL=s2-a1 bash "$REC/pull.sh" apply "$S2/dist" "$S2B" "$S2/c" "$S2T" > "$WORK/s2-a1.out" 2> "$WORK/s2-a1.err" < /dev/null; s2a1_rc=$?
world_git -C "$S2/dist" show "${S2T}:core/session-driver/ai-dlc-both-changed.sh" > "$S2/c/.claude/session-driver/ai-dlc-both-changed.sh"
FXCELL=s2-a2 bash "$REC/pull.sh" apply "$S2/dist" "$S2B" "$S2/c" "$S2T" > "$WORK/s2-a2.out" 2> "$WORK/s2-a2.err" < /dev/null; s2a2_rc=$?
FXCELL=s2-fin bash "$REC/pull.sh" finish "$S2/dist" "$S2B" "$S2/c" "$S2T" > "$WORK/s2-fin.out" 2> "$WORK/s2-fin.err" < /dev/null; s2fin_rc=$?
[ "$s2a1_rc$s2a2_rc$s2fin_rc" = 000 ] \
  || { echo "FIXTURE BROKEN: world s2 did not apply and finish (rc $s2a1_rc/$s2a2_rc/$s2fin_rc): $(tr '\n' '|' < "$WORK/s2-fin.out" | cut -c1-300) $(head -c 300 "$WORK/s2-fin.err")" >&2; exit 2; }
S2D1=1111111111111111111111111111111111111111; S2D2=2222222222222222222222222222222222222222
S2REG="$S2/c/_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl"; S2DEC="$S2/c/_bmad-output/ai-dlc-update/pull-decisions.tsv"
mkdir -p "${S2REG%/*}" && {
  jq -nc --arg d "$S2D1" '{clause:"LC-E4",entry:"entry1",subject_digest:$d,verdict:"still-additive",recorded_utc:"2026-01-01T00:00:00Z",reason:"tab\there\nnewline",read:{entry_line:"E-LINE",core_line:"C-LINE"}}'
  jq -nc --arg d "$S2D2" '{clause:"LC-E4",entry:"entry2",subject_digest:$d,verdict:"still-additive",recorded_utc:"2026-01-01T00:00:00Z",reason:"not this pull",read:{entry_line:"E2",core_line:"C2"}}'
  } >> "$S2REG" \
  && { [ -f "$S2DEC" ] || printf 'kind\tpath\tdigest\tdecider\tverdict\tevidence\n' > "$S2DEC"; } \
  && printf 'layer-adjudication\tentry1\t%s\tmodel\tstill-additive\tMODEL-DUP-EVIDENCE\n' "$S2D1" >> "$S2DEC" \
  && printf 'layer-adjudication\tentry2\t%s\tmodel\tstill-additive\tMODEL-KEEP-D2\n' "$S2D2" >> "$S2DEC" \
  && printf 'judgment\tdocs/j.md\t-\tmodel\tdecided\tclassify block JA (confirmation_kind: judgment)\n' >> "$S2DEC" \
  && printf 'judgment\tdocs/j.md\t-\tmodel\tdecided\tclassify block JB (confirmation_kind: judgment)\n' >> "$S2DEC" \
  && printf 'settings-relay\t.claude/settings.json\t-\tmodel\trelayed\tMODEL-KEEP-RELAY\n' >> "$S2DEC" \
  && printf 'hard-register-contradiction\tentry1\t%s\tmodel\tremedied\tMODEL-KEEP-OTHERKIND\n' "$S2D1" >> "$S2DEC" \
  || { echo "FIXTURE BROKEN: cannot seed the S2 register and decisions rows" >&2; exit 2; }
copy_world s2 s4
# The layer-drift listing is the one stubbed seam: a world copy of reconcile/ whose layer-drift.sh prints the ADJUDICABLE rows of
# the register the arm seeds.
S2R="$WORK/eng-s2/core/skills/ai-dlc-update/reconcile"
mkdir -p "$WORK/eng-s2/core/skills/ai-dlc-update" && cp -R "$REC" "$S2R" \
  && printf '%s\n' '#!/usr/bin/env bash' "printf 'ADJUDICABLE\\tentry1\\ttarget1\\t$S2D1\\tstill-additive\\tLC-E4\\n'" > "$S2R/layer-drift.sh" \
  || { echo "FIXTURE BROKEN: cannot build the S2 world copies" >&2; exit 2; }
S4R="$WORK/eng-s4/core/skills/ai-dlc-update/reconcile"
mkdir -p "$WORK/eng-s4/core/skills/ai-dlc-update" && cp -R "$REC" "$S4R" && printf '%s\n' '#!/usr/bin/env bash' 'echo "listing stub: cannot list" >&2' 'exit 3' > "$S4R/layer-drift.sh" \
  || { echo "FIXTURE BROKEN: cannot build the S4 world copy" >&2; exit 2; }
deliver_env s2 && deliver_env s4 || { echo "FIXTURE BROKEN: deliver_env s2/s4" >&2; exit 2; }
deliver_with "$S2R" s2 "$S2B" "$S2T"; s2_rc=$?
deliver_with "$S4R" s4 "$S2B" "$S2T"; s4_rc=$?
S2H="$(world_git -C "$S2/c" show "HEAD:_bmad-output/ai-dlc-update/pull-decisions.tsv" 2>/dev/null)"
s2_cnt() { printf '%s\n' "$S2H" | grep -c -- "$1"; true; }
s2_rend="$(printf '%s\n' "$S2H" | awk -F'\t' -v d="$S2D1" '$1 == "layer-adjudication" && $2 == "entry1" && $3 == d && $4 == "model" && $5 == "still-additive" && $6 == "register LC-E4: tab here newline [read entry_line: E-LINE | core_line: C-LINE]"' | wc -l | tr -d ' ')"
s2_bad="$(printf '%s\n' "$S2H" | awk -F'\t' 'NF != 6' | wc -l | tr -d ' ')"
if [ "$s2_rc" = 0 ] && grep -qx 'DECIDE pr https://example.invalid/pr/1 opened' "$WORK/s2-deliver.out" && [ "$s2_rend" = 1 ] && [ "$s2_bad" = 0 ] \
   && [ "$(s2_cnt MODEL-DUP-EVIDENCE)" = 0 ] && [ "$(s2_cnt MODEL-KEEP-D2)" = 1 ] && [ "$(s2_cnt 'classify block JA')" = 1 ] && [ "$(s2_cnt 'classify block JB')" = 1 ] \
   && grep -qF 'core_line: C-LINE' "$(ls -td "$S2/c/.git/ai-dlc-pull"/run-*/ | head -1)pr-body.md" \
   && [ "$(s2_cnt MODEL-KEEP-RELAY)" = 1 ] && [ "$(s2_cnt MODEL-KEEP-OTHERKIND)" = 1 ] && [ "$(s2_cnt "$S2D2.*MODEL-KEEP-D2")" = 1 ] && [ "$(printf '%s\n' "$S2H" | grep -c 'not this pull')" = 0 ]; then
  ok "S2: deliver commits one rendered row for the keyed register line (tab and newline in its reason are spaces, six columns on every row), drops the model's equal-digest duplicate, keeps the unkeyed D2 row, a model row of another kind carrying the rendered digest, both judgment rows of one file and the settings-relay row, and renders nothing for the unkeyed register line"
else
  bad "S2: rc=$s2_rc rendered=$s2_rend badcols=$s2_bad dup=$(s2_cnt MODEL-DUP-EVIDENCE) d2=$(s2_cnt MODEL-KEEP-D2) ja=$(s2_cnt 'classify block JA') jb=$(s2_cnt 'classify block JB') relay=$(s2_cnt MODEL-KEEP-RELAY) otherkind=$(s2_cnt MODEL-KEEP-OTHERKIND) err: $(head -c 400 "$WORK/s2-deliver.err") table: $(printf '%s\n' "$S2H" | cut -c1-80 | tr '\n' '|')"
fi

# S2-fallback: the listing fails (the stubbed seam exits 3) with a register present: deliver keeps its stderr line, prints the append
# instruction and still delivers, rendering no row; the healthy s2 render above prints no fallback.
S4DEC="$WORK/s4/c/_bmad-output/ai-dlc-update/pull-decisions.tsv"
if [ "$s4_rc" = 0 ] && grep -qF 'FALLBACK: the layer-adjudication decisions rows were NOT rendered; append each' "$WORK/s4-deliver.err" \
   && grep -q 'exited 3, so the layer-adjudication register' "$WORK/s4-deliver.err" && grep -qx 'DECIDE pr https://example.invalid/pr/1 opened' "$WORK/s4-deliver.out" \
   && ! grep -q 'register LC-E4' "$S4DEC" && [ "$s2_rc" = 0 ] && ! grep -q 'FALLBACK' "$WORK/s2-deliver.err"; then
  ok "S2-fallback: a failed listing prints the append instruction beside the stderr line, deliver still opens the PR and renders no row; the healthy render prints no FALLBACK"
else
  bad "S2-fallback: rc=$s4_rc err: $(head -c 400 "$WORK/s4-deliver.err") healthy-fallback=$(grep -c FALLBACK "$WORK/s2-deliver.err")"
fi

# ================================ hr: HARD rows (F exit 3), and rr: a refused round's store seeds the next ============
HR="$WORK/hr"; HRD="$HR/dist"; HRC="$HR/c"; HR_OVR=.claude/skills/ai-dlc/overrides
hr_skill='# Rules\n\nSTATUS-OK is a status.\n\n## Rule 8 -- Depth\n\nLine A base.\n\n## Rule 9 -- Tail\n\nTail X base.\n'
HR_ALPHA=.claude/skills/ai-dlc/steps/alpha.md
# THE ADJUDICABLE EXTENSION (rr-clear): a contract with LC-E4 at ADJUDICATED and the register schema (shapes of
# layer-adjudication-tier/seed.sh, written here), steps/gamma.md whose body moves base..t1, and a consumer extension that
# hooks it -- so layer-drift writes one HARD-LAYER-ADJUDICATION-MISSING row until a register line clears it.
HR_EXT=.claude/skills/ai-dlc/extensions/rr-ext.md
HR_EXT_LINE='The consumer check this rr entry adds below its numbered heading.'
HR_CORE_LINE='Gamma body at T1, rewritten upstream for the rr adjudication.'
hr_adj_files() { # <skill dir> <schema dir>
  mkdir -p "$1/steps" "$2" || return 1
  printf '%s\n' '# LAYER_CONTRACT (seeded, reconcile-pull-driver-b)' 'contract_version: 7' '' 'clauses:' '' \
    '  - id: LC-E4' '    subject: extension' '    level: ADJUDICATED' '    since: 1' '    normative: >-' \
    '      Seeded stand-in for the re-read duty.' '    prose_home: core/skills/ai-dlc/extensions/README.md' \
    '    enforcer: core/skills/ai-dlc-update/reconcile/layer-drift.sh' '    code: EXTENSION-HOOK-DRIFT' > "$1/layer-contract.yaml" || return 1
  printf '%s\n' '{' '  "type": "object",' '  "required": ["clause", "entry", "subject_digest", "verdict", "recorded_utc", "reason"],' \
    '  "properties": {' '    "verdict": {' '      "type": "string",' '      "enum": [' '        "still-additive",' \
    '        "contradicts-core",' '        "retire"' '      ]' '    }' '  }' '}' > "$2/layer-adjudication-register.json" || return 1
  printf '# gamma step\n\n## Gamma\n\nGamma body at base.\n' > "$1/steps/gamma.md"
}
mkdir -p "$HRD/core/skills/ai-dlc/steps" "$HRD/core/session-driver" && world_git init -q "$HRD" \
  && printf '1.0.0\n' > "$HRD/VERSION" && printf "$hr_skill" > "$HRD/core/skills/ai-dlc/SKILL.md" \
  && printf '# alpha step\n\n## Alpha\n\nDo alpha.\n\n## Beta\n\nDo beta.\n' > "$HRD/core/skills/ai-dlc/steps/alpha.md" \
  && printf '#!/usr/bin/env bash\n# driver v1\n' > "$HRD/core/session-driver/ai-dlc-session-driver.sh" \
  && hr_adj_files "$HRD/core/skills/ai-dlc" "$HRD/core/schemas" \
  && HRB="$(prd_dist_commit "$HRD" base)" && printf '2.0.0\n' > "$HRD/VERSION" \
  && printf '#!/usr/bin/env bash\n# driver v2 UPSTREAM\n' > "$HRD/core/session-driver/ai-dlc-session-driver.sh" \
  && printf '# gamma step\n\n## Gamma\n\n%s\n' "$HR_CORE_LINE" > "$HRD/core/skills/ai-dlc/steps/gamma.md" \
  && HRT1="$(prd_dist_commit "$HRD" t1)" \
  && mkdir -p "$HRC/.claude/skills/ai-dlc/steps" "$HRC/$HR_OVR" "$HRC/.claude/session-driver" "$HRC/.claude/schemas" \
  && cp "$SCHEMA_SRC" "$HRC/.claude/schemas/" && printf "$hr_skill" > "$HRC/.claude/skills/ai-dlc/SKILL.md" \
  && hr_adj_files "$HRC/.claude/skills/ai-dlc" "$HRC/.claude/schemas" && mkdir -p "$HRC/.claude/skills/ai-dlc/extensions" \
  && printf -- '---\nkind: check\nhooks: steps/gamma.md\nreason: rr entry whose hooked core file moves base..t1\n---\n\n### 901. [ext:rr-ext] Consumer entry.\n\n%s\n' "$HR_EXT_LINE" > "$HRC/$HR_EXT" \
  && printf '# alpha step\n\n## Alpha\n\nDo alpha.\n\n## Beta\n\nDo beta, CONSUMER WAY.\n' > "$HRC/$HR_ALPHA" \
  && printf '#!/usr/bin/env bash\n# driver v1\n' > "$HRC/.claude/session-driver/ai-dlc-session-driver.sh" \
  && printf 'version: 1.0.0\ncommit: %s\n' "$HRB" > "$HRC/.claude/.ai-dlc-version" \
  && printf -- '---\nshadows: SKILL.md#Rule 8\nreason: fixture\n---\n\n## Rule 8 -- Depth\n\nLine A OURS.\n' > "$HRC/$HR_OVR/SKILL__Rule-8.md" \
  && printf -- '---\nshadows: SKILL.md#Rule 9\nreason: fixture\n---\n\n## Rule 9 -- Tail\n\nTail X OURS.\n' > "$HRC/$HR_OVR/SKILL__Rule-9.md" \
  && prd_consumer_commit "$HRC" >/dev/null && deliver_env hr \
  && printf '\nOPERATOR NOTE before the pull.\n' >> "$HRC/$HR_OVR/SKILL__Rule-9.md" \
  || { echo "FIXTURE BROKEN: cannot build world hr" >&2; exit 2; }
copy_world hr rr
FXCELL=hr-t1 bash "$REC/pull.sh" apply "$HRD" "$HRB" "$HRC" "$HRT1" > "$WORK/hr-t1.out" 2> "$WORK/hr-t1.err" < /dev/null; hr1_rc=$?
if [ "$hr1_rc" = 3 ] && grep -q '^APPLY-STARTED pid=' "$WORK/hr-t1.out" && grep -q '^HARD ' "$WORK/hr-t1.out" && [ ! -e "$HRC/.git/ai-dlc-pull/driver.lock" ]; then
  ok "F exit 3: an apply that ends on HARD rows (exit 3) leaves no driver.lock"
else
  bad "F exit 3: rc=$hr1_rc lock $([ -e "$HRC/.git/ai-dlc-pull/driver.lock" ] && echo present || echo absent) out: $(tr '\n' '|' < "$WORK/hr-t1.out" | cut -c1-200)"
fi
# ---- rr: a refused round's store seeds the next round (BL-1190, Q5-7d A2) ----------------------------------------------
# World rr is a copy of hr before its T1, so every round below runs at rr's own paths (a detector's recorded argv holds them).
# r1 is refused on the override HARD rows and the adjudication row and keeps its store; the register and the decisions file are then edited and r2
# runs: only layer-drift starts, the rest is answered from r1's store. r3 is the SAME inputs with the store deleted, a full
# render, and r2's region and HARD rows must equal it. r4 adds one more file to the tree, so r1/r3's store no longer
# matches and every detector starts.
RR="$WORK/rr"; RRD="$RR/dist"; RRC="$RR/c"; RR_STORE="$RRC/.git/ai-dlc-pull/refused-raw"
rr_apply() { # <tag>
  count_on rr "$WORK/rr-$1.log"
  FXCELL=rr-$1 bash "$REC/pull.sh" apply "$RRD" "$HRB" "$RRC" "$HRT1" > "$WORK/rr-$1.out" 2> "$WORK/rr-$1.err" < /dev/null; eval "rr_$1_rc=\$?"
  count_off
}
rr_apply r1
rr_kept=0; [ -f "$RR_STORE/FP" ] && [ -f "$RR_STORE/F" ] && rr_kept=1
mkdir -p "$RRC/_bmad-output/ai-dlc-update" && printf '{"r":1}\n' > "$RRC/_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl" \
  && printf 'kind\tpath\tdigest\tdecider\tverdict\tevidence\noverride-base\t%s\t-\tmodel\tremedied\trr disposition row\n' "$HR_OVR/SKILL__Rule-9.md" \
       > "$RRC/_bmad-output/ai-dlc-update/pull-decisions.tsv" \
  || { echo "FIXTURE BROKEN: cannot write the rr edits" >&2; exit 2; }
rr_apply r2
rm -rf "$RR_STORE"
rr_apply r3
# Edit B: one register line that CLEARS r3's HARD-LAYER-ADJUDICATION-MISSING row (its digest copied from the row, read
# evidence quoted from the entry and the range diff). r5 runs on r3's store: layer-drift's rows change, so hard-blockers'
# --ld-rows content moves and it starts again; the other override HARD rows remain (exit 3). r6 is the same inputs with
# the store deleted, a full render.
rr_d="$(grep '^HARD HARD-LAYER-ADJUDICATION-MISSING' "$WORK/rr-r3.out" | sed -n 's/.*subject_digest[= ]\([0-9a-f]\{40\}\).*/\1/p' | head -1)"
if [ -n "$rr_d" ]; then
  jq -nc --arg d "$rr_d" --arg e "$HR_EXT" --arg el "$HR_EXT_LINE" --arg cl "$HR_CORE_LINE" \
    '{clause:"LC-E4",entry:$e,subject_digest:$d,verdict:"still-additive",recorded_utc:"2026-01-01T00:00:00Z",reason:"rr: read against the gamma rewrite",read:{entry_line:$el,core_line:$cl}}' \
    >> "$RRC/_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl" || { echo "FIXTURE BROKEN: cannot append the rr register line" >&2; exit 2; }
fi
rr_apply r5
rm -rf "$RR_STORE"
rr_apply r6
printf 'one more file in the tree\n' > "$RRC/rr-control.txt" || { echo "FIXTURE BROKEN: cannot write rr-control.txt" >&2; exit 2; }
rr_apply r4
rr_n1="$(pre_rows "$WORK/rr-r1.log" "")"; rr_n2="$(pre_rows "$WORK/rr-r2.log" "")"; rr_n3="$(pre_rows "$WORK/rr-r3.log" "")"; rr_n4="$(pre_rows "$WORK/rr-r4.log" "")"
rr_l2="$(pre_rows "$WORK/rr-r2.log" layer-drift.sh)"
rr_reg2="$(run_dir "$WORK/rr-r2.out")/region"; rr_reg3="$(run_dir "$WORK/rr-r3.out")/region"
rr_h2="$(grep '^HARD ' "$WORK/rr-r2.out")"; rr_h3="$(grep '^HARD ' "$WORK/rr-r3.out")"
if [ "$rr_r1_rc$rr_r2_rc$rr_r3_rc$rr_r4_rc" = 3333 ] && [ "$rr_kept" = 1 ] \
   && [ "$(renders "$WORK/rr-r1.log")$(renders "$WORK/rr-r2.log")$(renders "$WORK/rr-r3.log")$(renders "$WORK/rr-r4.log")" = 1111 ] \
   && [ "$rr_n1" -gt 1 ] && [ "$rr_n2" = 1 ] && [ "$rr_l2" = 1 ] && [ "$rr_n3" = "$rr_n1" ] && [ "$rr_n4" = "$rr_n1" ] \
   && grep -q '^PULL seed: reused [1-9][0-9]* detector call(s)$' "$WORK/rr-r2.out" \
   && ! grep -q '^PULL seed:' "$WORK/rr-r3.out" && ! grep -q '^PULL seed:' "$WORK/rr-r4.out"; then
  ok "rr-reuse: a register and decisions-file edit after a refused round starts only layer-drift ($rr_n2 of $rr_n1 detector starts); the same inputs with no store start $rr_n3; one more file in the tree starts $rr_n4"
else
  bad "rr-reuse: rc=$rr_r1_rc$rr_r2_rc$rr_r3_rc$rr_r4_rc kept=$rr_kept starts r1..r4=$rr_n1/$rr_n2/$rr_n3/$rr_n4 layer-drift r2=$rr_l2 seed r2: $(grep '^PULL seed' "$WORK/rr-r2.out") err: $(head -c 300 "$WORK/rr-r2.err")"
fi
if [ -s "$rr_reg2" ] && [ -s "$rr_reg3" ] && cmp -s "$rr_reg2" "$rr_reg3" && [ -n "$rr_h2" ] && [ "$rr_h2" = "$rr_h3" ]; then
  ok "rr-rows: the seeded round's region and HARD rows equal a full render of the same inputs (empty diff, $(wc -l < "$rr_reg2" | tr -d ' ') region lines)"
else
  bad "rr-rows: the seeded region differs from a full render: $(diff "$rr_reg2" "$rr_reg3" 2>&1 | head -c 400)"
fi
# rr-clear: the register line clears the row on the SEEDED round, so hard-blockers was re-run on the new layer-drift rows
# (its --ld-rows content hash moved) rather than answered from r3's store, and the seeded round equals a full render.
rr_hbk() { awk -F'\t' '$1 == "hard-blockers.sh" && $2 == "pre"' "$1" | sed -n 's/.*--ld-rows content:\([0-9a-f]\{40\}\).*/\1/p' | head -1; }
rr_c3="$(grep -c '^HARD HARD-LAYER-ADJUDICATION-MISSING' "$WORK/rr-r3.out")" || rr_c3=0
rr_c5="$(grep -c '^HARD HARD-LAYER-ADJUDICATION-MISSING' "$WORK/rr-r5.out")" || rr_c5=0
rr_n5="$(pre_rows "$WORK/rr-r5.log" "")"; rr_l5="$(pre_rows "$WORK/rr-r5.log" layer-drift.sh)"; rr_b5="$(pre_rows "$WORK/rr-r5.log" hard-blockers.sh)"
rr_k3="$(rr_hbk "$WORK/rr-r3.log")"; rr_k5="$(rr_hbk "$WORK/rr-r5.log")"
rr_reg5="$(run_dir "$WORK/rr-r5.out")/region"; rr_reg6="$(run_dir "$WORK/rr-r6.out")/region"
rr_h5="$(grep '^HARD ' "$WORK/rr-r5.out")"; rr_h6="$(grep '^HARD ' "$WORK/rr-r6.out")"
if [ "$rr_c3" -ge 1 ] && [ "$rr_c5" = 0 ] && [ -n "$rr_d" ] && [ "${rr_r5_rc:-}" = 3 ] && [ "${rr_r6_rc:-}" = 3 ] \
   && [ "$rr_n5" = 2 ] && [ "$rr_l5" = 1 ] && [ "$rr_b5" = 1 ] && [ -n "$rr_k3" ] && [ -n "$rr_k5" ] && [ "$rr_k3" != "$rr_k5" ] \
   && grep -q '^PULL seed: reused [1-9][0-9]* detector call(s)$' "$WORK/rr-r5.out" \
   && [ -s "$rr_reg5" ] && [ -s "$rr_reg6" ] && cmp -s "$rr_reg5" "$rr_reg6" && [ -n "$rr_h5" ] && [ "$rr_h5" = "$rr_h6" ]; then
  ok "rr-clear: a register line clears HARD-LAYER-ADJUDICATION-MISSING on the seeded round ($rr_c3 row(s) at r3, 0 at r5, exit 3 on the other HARD rows); r5 starts layer-drift and hard-blockers only ($rr_n5 starts, --ld-rows content moved), and its region and HARD rows equal a full render"
else
  bad "rr-clear: rows r3/r5=$rr_c3/$rr_c5 digest=${rr_d:-none} rc r5/r6=${rr_r5_rc:-}/${rr_r6_rc:-} starts r5=$rr_n5 (layer-drift $rr_l5, hard-blockers $rr_b5) ld-rows r3/r5=${rr_k3:-none}/${rr_k5:-none} seed: $(grep '^PULL seed' "$WORK/rr-r5.out") region diff: $(diff "$rr_reg5" "$rr_reg6" 2>&1 | head -c 300)"
fi

report_end reconcile-pull-driver-b
