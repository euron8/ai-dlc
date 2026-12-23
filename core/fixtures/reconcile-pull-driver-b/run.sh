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
#   rr     a refused round's store seeds the next round: after a register and decisions-file edit that leaves layer-drift's rows unchanged only layer-drift (once),
#          ledger-reverify and predicate-differential (twice each: the render and the verify pass) start,
#          and the seeded round's region and HARD rows equal a full render of the same inputs.
#   rr-clear  a register line that clears HARD-LAYER-ADJUDICATION-MISSING after a refused round: the seeded round re-runs
#          hard-blockers on layer-drift's changed rows (6 starts: layer-drift, hard-blockers, ledger-reverify twice, predicate-differential twice), drops the row, and equals a full render of the same inputs.
#   BL-1355 item 8 (the override record: a pull's commit holds every override resolved for it and nothing else). World rs, one
#   delivery of twenty-seven overrides, each a rule of its own; each arm reads the commit's diff of its override, the edit left in
#   the worktree and deliver's NOTE for it:
#   A1     21 a conflict answered, resolved by hand and stamped before the first apply.   A2  22 a clean `pull.sh merge`, stamped.
#   A8     23 merged before the first apply, stamped after it: text and base_sha together.   A7  24 the operator's staged edit
#          survives in the index, on a file the ask ledger names.   A9  25 reaffirmed and 26 retired, clean files.   mretire  33 merged, then retired.
#   A4     27 merged, stamped, restored, edited elsewhere, reaffirmed: the edit stays out.   A4b  28 the same on the merged line.
#   A4c    29 merged, restored by git, edited on the merged line, stamped after the first apply: nothing of it is committed.
#   A4e    40 the same after an answered conflict, so the ask ledger names the file: its base_sha line stays out too.
#   A4d    38 merged, stamped, restored, edited before the first apply and again before finish: no part of the file is committed.
#   A5     30 the operator's edit made before the merge stays in the worktree.   A6  31 untracked, in the ask ledger, no record row: not committed, named.   A6b  39 recorded, staged and never committed: the staged entry stays.
#   cleanhand  32 a clean merge adapted by hand.   mxtweak  34 resolved by hand, reworded after the first apply.
#   unsure9  35 a row an abandoned merge left `unsure` does not hold back the pull's own later resolution.
#   A12    36 no record row: NOTE deliver-asked-uncommitted names it.   A10  37 an earlier pull's resolution, committed by hand,
#          then the operator's edit and a merge of a newer theirs of the same section: no refusal.
#   A13    the commit message counts the overrides resolved before the first apply; the operator's other dirty file stays out.
#   repush  the push was red: a second deliver's PR body still names the committed overrides as resolved.
#   A14    42 merged, stamped, restored after the first apply, then edited: the edit is not committed, another override is.
#   A14b   22 edited after the delivery: a further finish and deliver do not commit the edit.
#   A15    41 dirty at the first apply, resolved after it: a deliver whose commit a pre-commit hook refused does not lose it.
#   A16    43 the same, but restored, edited on the merged line and reaffirmed, in the decisions file: not committed, named.
#   A17    44 retired while a version of it was staged: the deletion is not committed, the staged version stays.
#   A18    45 restored and edited before the first apply, then restored, merged and stamped: the resolution is committed, a later edit is not.
#   A19    46 a row left `unsure`, then a clean merge and a stamp, in no ask-ledger row: committed.
#   A20    47 a mode the operator staged stays staged, on the committed content.
#   A3     (world rn) `pull.sh merge` before the first apply, which then runs at a newer theirs: not refused; both overrides are committed, named and counted.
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
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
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
# IN PROCESS (BL-878). Every start of the subjects below is an ip_* call (seed.sh): the subject's entry in a fresh-bash subshell,
# one logged pass each. The program starts left are the cli cells of cells.decl, each compared byte for byte with its in-process twin.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a subject with neither its entry line nor the column-0 source guard predates the wrap
# (SKIP on a consumer, FIXTURE BROKEN in the distribution); exactly one half FAILS; an unreadable subject is FIXTURE BROKEN.
ip_gate() { # <file> <entry>
  local d=0 g=0 x
  grep -q "^$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  case "$d$g" in
    11) return 0 ;;
    00) echo "SKIP reconcile-pull-driver-b: $1 predates the in-process wrap; it arrives with the pull that carries this fixture"; fx_skip_exit "$HERE" ;;
  esac
  bad "$1 carries one half of the in-process wrap ($2 line, column-0 source guard: $d$g): a respelled subject this fixture cannot drive"
  report_end reconcile-pull-driver-b
}
ip_gate "$REC_SRC/pull.sh" pl_main
ip_gate "$REC_SRC/readopt-override.sh" rov_main
ip_gate "$HOOK_SRC" aac_main
# Two passes in one second share this fixture's pid, so pull.sh must be the one that names a free run directory (a code line of pl_setup).
if ! grep -q '^  while \[ -e "\$RUN" \]' "$REC_SRC/pull.sh"; then
  echo "SKIP reconcile-pull-driver-b: pull.sh's pl_setup does not step past a run directory that exists; it arrives with the pull that carries this fixture"
  fx_skip_exit "$HERE"
fi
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
answer() { # <consumer> <question> <answer>: one record through the answer hook, in process
  jq -n --arg q "$2" --arg a "$3" \
    '{tool_name:"AskUserQuestion",session_id:"fx-prd",tool_use_id:"fx-prd-tu",tool_response:{answers:{($q):$a}}}' > "$1.payload.json" || return 1
  CLAUDE_PROJECT_DIR="$1" ip_hook < "$1.payload.json" >/dev/null 2>&1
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
# deliver_with <engine dir> <world> <base> <theirs>: one deliver of world <world>, output in $WORK/<world>-deliver.{out,err}.
deliver_with() {
  PATH="$WORK/bin:$PATH" GH_LOG="$WORK/$2-gh" PRECOMMIT_LOG="$WORK/$2-precommit" PREPUSH_LOG="$WORK/$2-prepush" \
  GIT_AUTHOR_NAME=fixture GIT_AUTHOR_EMAIL=fixture@invalid GIT_COMMITTER_NAME=fixture GIT_COMMITTER_EMAIL=fixture@invalid \
    ip_pull_at "$1" deliver "$WORK/$2/dist" "$3" "$WORK/$2/c" "$4" > "$WORK/$2-deliver.out" 2> "$WORK/$2-deliver.err" < /dev/null
}

# The rs and rn arms key on the override record: a consumer whose engine predates it SKIPs them (named); the distribution never does.
rs_on=1
if { ! grep -q '^pk_ovr_record() {' "$REC/pull-key.sh" || ! grep -q '^pl_note_overrides() {' "$REC/pull.sh"; } && ! fx_dist_layout "$HERE"; then
  echo "SKIP reconcile-pull-driver-b A1-A13, cleanhand, mretire, mxtweak, unsure9, repush, A14-A20: the installed reconcile/ predates the override record; they arrive with the pull that carries this fixture"
  rs_on=0
fi

# ================================ k: the pull applied on its update branch, then ABANDONed ==========================
copy_world seed-main k
Kw="$WORK/k"; KB="$(cat "$Kw/.B")"; KT="$(cat "$Kw/.T")"
chmod +x "$Kw/c/scripts/ai-dlc/validate-gone.sh"
K_ORIG="$(world_git -C "$Kw/c" symbolic-ref -q --short HEAD)"
ip_pull apply "$Kw/dist" "$KB" "$Kw/c" "$KT" > "$WORK/k.out" 2> "$WORK/k.err" < /dev/null; k_rc=$?
k_dg="$(awk '$1 == "ASK" && $2 == "delete-consumer-modified" && $3 == "scripts/validate-gone.sh" {print $4; exit}' "$WORK/k.out")"
answer "$Kw/c" "Delete validate-gone.sh? digest $k_dg" "keep it" || { echo "FIXTURE BROKEN: the k answer hook wrote no record" >&2; exit 2; }
tw_arm 0 "pull.sh apply, answered" k2 "$Kw" "$WORK/k2" pull apply "$Kw/dist" "$KB" "$Kw/c" "$KT"; k2_rc="$(cat "$WORK/k2.rc")"
K_SD=.claude/session-driver/ai-dlc-session-driver.sh
K_BR="$(world_git -C "$Kw/c" symbolic-ref -q --short HEAD)"
world_git -C "$Kw/c" checkout -q "$K_ORIG" 2>/dev/null || { echo "FIXTURE BROKEN: cannot ABANDON world k to $K_ORIG" >&2; exit 2; }
[ "$k_rc" = 3 ] && [ "$k2_rc" = 0 ] && grep -qF '# driver v2 UPSTREAM' "$Kw/c/$K_SD" && [ "$K_BR" != "$K_ORIG" ] && [ -f "$Kw/c/.git/ai-dlc-pull/pull-writes" ] \
  || { echo "FIXTURE BROKEN: world k did not apply on its own branch (rc $k_rc/$k2_rc), or left no pull-writes record" >&2; exit 2; }
for _v in kr kl kd kx; do copy_world k "$_v"; done
printf '# operator edit after the abandon\n' >> "$WORK/kr/c/$K_SD"
tw_arm 2 "pull.sh apply refused over an edited file" kr "$WORK/kr" "$WORK/kr" pull apply "$WORK/kr/dist" "$KB" "$WORK/kr/c" "$KT"; kr_rc="$(cat "$WORK/kr.rc")"
ip_pull apply "$Kw/dist" "$KB" "$Kw/c" "$KT" > "$WORK/kr0.out" 2> "$WORK/kr0.err" < /dev/null; kr0_rc=$?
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
# A live owner: this fixture's parent, never its own pid, which is pull.sh's `$$` in process (a lock pull.sh reads as its own).
# A dead owner: a child that has exited and been waited for.
KL_PID="$PPID"; [ "$KL_PID" != "$$" ] && kill -0 "$KL_PID" || { echo "FIXTURE BROKEN: the parent pid $KL_PID is not a live pid of another process" >&2; exit 2; }
kl_id="$(env -i PATH=/usr/bin:/bin LC_ALL=C ps -o lstart= -p "$KL_PID" 2>/dev/null | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')"
[ -n "$kl_id" ] || { echo "FIXTURE BROKEN: ps -o lstart= gave no start time for this fixture's parent" >&2; exit 2; }
mkdir "$WORK/kl/c/.git/ai-dlc-pull/driver.lock" && printf '%s\n' "$kl_id" > "$WORK/kl/c/.git/ai-dlc-pull/driver.lock/ident" && printf '%s\n' "$KL_PID" > "$WORK/kl/c/.git/ai-dlc-pull/driver.lock/pid" || { echo "FIXTURE BROKEN: cannot seed the live lock" >&2; exit 2; }
ip_pull apply "$WORK/kl/dist" "$KB" "$WORK/kl/c" "$KT" > "$WORK/kl.out" 2> "$WORK/kl.err" < /dev/null; kl_rc=$?
if [ "$kl_rc" = 2 ] && grep -q "^REFUSED apply-running pid=$KL_PID lock=.*/ai-dlc-pull/driver.lock rc=2\$" "$WORK/kl.out" && grep -q 'rm -f .*driver.lock/pid .*driver.lock/ident && rmdir .*driver.lock' "$WORK/kl.err" \
   && [ "$(cat "$WORK/kl/c/.git/ai-dlc-pull/driver.lock/pid")" = "$KL_PID" ] \
   && [ "$(world_git -C "$WORK/kl/c" symbolic-ref -q --short HEAD)" = "$K_ORIG" ]; then
  ok "F lock: a live recorded pid refuses the second apply (REFUSED apply-running pid=<n>), the lock kept, no branch cut"
else
  bad "F lock: rc=$kl_rc out: $(tr '\n' '|' < "$WORK/kl.out" | cut -c1-300) err: $(head -c 300 "$WORK/kl.err")"
fi
# A reused pid: a LIVE pid (the same parent), recorded with another start time than the process really has.
mkdir "$WORK/kx/c/.git/ai-dlc-pull/driver.lock" && printf '%s\n' "Thu Jan  1 00:00:00 1970" > "$WORK/kx/c/.git/ai-dlc-pull/driver.lock/ident" && printf '%s\n' "$KL_PID" > "$WORK/kx/c/.git/ai-dlc-pull/driver.lock/pid" \
  || { echo "FIXTURE BROKEN: cannot seed the reused-pid lock" >&2; exit 2; }
kill -0 "$KL_PID" && [ "$(env -i PATH=/usr/bin:/bin LC_ALL=C ps -o lstart= -p "$KL_PID" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')" = "$kl_id" ] || { echo "FIXTURE BROKEN: the reused-pid owner is not live with its own start time" >&2; exit 2; }
ip_pull apply "$WORK/kx/dist" "$KB" "$WORK/kx/c" "$KT" > "$WORK/kx.out" 2> "$WORK/kx.err" < /dev/null; kx_rc=$?
if [ "$kx_rc" = 0 ] && grep -q '^PULL run=' "$WORK/kx.out" && ! grep -q '^REFUSED' "$WORK/kx.out" && [ ! -e "$WORK/kx/c/.git/ai-dlc-pull/driver.lock" ] \
   && [ "$(world_git -C "$WORK/kx/c" symbolic-ref -q --short HEAD)" != "$K_ORIG" ]; then
  ok "F reused pid: a live pid whose recorded start time differs is not the holder; the lock is taken over and the apply proceeds"
else
  bad "F reused pid: rc=$kx_rc out: $(tr '\n' '|' < "$WORK/kx.out" | cut -c1-300) err: $(head -c 300 "$WORK/kx.err")"
fi
( exit 0 ) & kd_pid=$!; wait "$kd_pid"
if kill -0 "$kd_pid" 2>/dev/null; then echo "FIXTURE BROKEN: the dead-owner pid $kd_pid is alive" >&2; exit 2; fi
mkdir "$WORK/kd/c/.git/ai-dlc-pull/driver.lock" && printf '%s\n' "$kd_pid" > "$WORK/kd/c/.git/ai-dlc-pull/driver.lock/pid" || { echo "FIXTURE BROKEN: cannot seed the dead lock" >&2; exit 2; }
ip_pull apply "$WORK/kd/dist" "$KB" "$WORK/kd/c" "$KT" > "$WORK/kd.out" 2> "$WORK/kd.err" < /dev/null; kd_rc=$?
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
        command mv "$1" "$1.rival-moved" && mkdir "$1" && env -i PATH=/usr/bin:/bin LC_ALL=C ps -o lstart= -p "$LKX_RIVAL" 2>/dev/null | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' > "$1/ident" && printf '%s\n' "$LKX_RIVAL" > "$1/pid" && rm -rf "$1.rival-moved" || exit 9 ;;
    esac
    command mv "$@"
  }
  ip_mark "$REC/pull.sh"
  fx_inproc "$REC/pull.sh"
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
ip_pull apply "$S2/dist" "$S2B" "$S2/c" "$S2T" > "$WORK/s2-a1.out" 2> "$WORK/s2-a1.err" < /dev/null; s2a1_rc=$?
world_git -C "$S2/dist" show "${S2T}:core/session-driver/ai-dlc-both-changed.sh" > "$S2/c/.claude/session-driver/ai-dlc-both-changed.sh"
ip_pull apply "$S2/dist" "$S2B" "$S2/c" "$S2T" > "$WORK/s2-a2.out" 2> "$WORK/s2-a2.err" < /dev/null; s2a2_rc=$?
ip_pull finish "$S2/dist" "$S2B" "$S2/c" "$S2T" > "$WORK/s2-fin.out" 2> "$WORK/s2-fin.err" < /dev/null; s2fin_rc=$?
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
ip_pull apply "$HRD" "$HRB" "$HRC" "$HRT1" > "$WORK/hr-t1.out" 2> "$WORK/hr-t1.err" < /dev/null; hr1_rc=$?
if [ "$hr1_rc" = 3 ] && grep -q '^APPLY-STARTED pid=' "$WORK/hr-t1.out" && grep -q '^HARD ' "$WORK/hr-t1.out" && [ ! -e "$HRC/.git/ai-dlc-pull/driver.lock" ]; then
  ok "F exit 3: an apply that ends on HARD rows (exit 3) leaves no driver.lock"
else
  bad "F exit 3: rc=$hr1_rc lock $([ -e "$HRC/.git/ai-dlc-pull/driver.lock" ] && echo present || echo absent) out: $(tr '\n' '|' < "$WORK/hr-t1.out" | cut -c1-200)"
fi
# ---- rr: a refused round's store seeds the next round (BL-1190, Q5-7d A2) ----------------------------------------------
# World rr is a copy of hr before its T1, so every round below runs at rr's own paths (a detector's recorded argv holds them).
# r1 is refused on the override HARD rows and the adjudication row and keeps its store; the register and the decisions file are then edited and r2
# runs: only layer-drift (once), ledger-reverify and predicate-differential (never answered from a store, so once each in
# the render and once each in the verify pass) start among the logged detectors, the rest is answered from r1's store. r3 is the SAME inputs with the store deleted, a full
# render, and r2's region and HARD rows must equal it. r4 adds one more file to the tree, so r1/r3's store no longer
# matches and every detector starts.
RR="$WORK/rr"; RRD="$RR/dist"; RRC="$RR/c"; RR_STORE="$RRC/.git/ai-dlc-pull/refused-raw"
rr_apply() { # <tag>
  count_on rr "$WORK/rr-$1.log"
  ip_pull apply "$RRD" "$HRB" "$RRC" "$HRT1" > "$WORK/rr-$1.out" 2> "$WORK/rr-$1.err" < /dev/null; eval "rr_$1_rc=\$?"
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
# --ld-rows content moves and it starts again, beside layer-drift once, ledger-reverify twice and predicate-differential twice; the other override HARD rows remain (exit 3). r6 is the same inputs with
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
   && [ "$rr_n1" -gt 1 ] && [ "$rr_n2" = 5 ] && [ "$rr_l2" = 1 ] && [ "$(pre_rows "$WORK/rr-r2.log" ledger-reverify.sh)" = 2 ] && [ "$(pre_rows "$WORK/rr-r2.log" predicate-differential.sh)" = 2 ] && [ "$rr_n3" = "$rr_n1" ] && [ "$rr_n4" = "$rr_n1" ] \
   && grep -q '^PULL seed: reused [1-9][0-9]* detector call(s)$' "$WORK/rr-r2.out" \
   && ! grep -q '^PULL seed:' "$WORK/rr-r3.out" && ! grep -q '^PULL seed:' "$WORK/rr-r4.out"; then
  ok "rr-reuse: a register and decisions-file edit after a refused round starts only layer-drift once, ledger-reverify twice and predicate-differential twice, render and verify ($rr_n2 of $rr_n1 detector starts); the same inputs with no store start $rr_n3; one more file in the tree starts $rr_n4"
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
   && [ "$rr_n5" = 6 ] && [ "$rr_l5" = 1 ] && [ "$rr_b5" = 1 ] && [ "$(pre_rows "$WORK/rr-r5.log" ledger-reverify.sh)" = 2 ] && [ "$(pre_rows "$WORK/rr-r5.log" predicate-differential.sh)" = 2 ] && [ -n "$rr_k3" ] && [ -n "$rr_k5" ] && [ "$rr_k3" != "$rr_k5" ] \
   && grep -q '^PULL seed: reused [1-9][0-9]* detector call(s)$' "$WORK/rr-r5.out" \
   && [ -s "$rr_reg5" ] && [ -s "$rr_reg6" ] && cmp -s "$rr_reg5" "$rr_reg6" && [ -n "$rr_h5" ] && [ "$rr_h5" = "$rr_h6" ]; then
  ok "rr-clear: a register line clears HARD-LAYER-ADJUDICATION-MISSING on the seeded round ($rr_c3 row(s) at r3, 0 at r5, exit 3 on the other HARD rows); r5 starts only layer-drift once, hard-blockers once, ledger-reverify twice and predicate-differential twice, render and verify ($rr_n5 starts, --ld-rows content moved), and its region and HARD rows equal a full render"
else
  bad "rr-clear: rows r3/r5=$rr_c3/$rr_c5 digest=${rr_d:-none} rc r5/r6=${rr_r5_rc:-}/${rr_r6_rc:-} starts r5=$rr_n5 (layer-drift $rr_l5, hard-blockers $rr_b5) ld-rows r3/r5=${rr_k3:-none}/${rr_k5:-none} seed: $(grep '^PULL seed' "$WORK/rr-r5.out") region diff: $(diff "$rr_reg5" "$rr_reg6" 2>&1 | head -c 300)"
fi

# ================================ rs, rn: the overrides a pull resolved (BL-1355 item 8) ============================
# rs_pull <name> <pull.sh arguments>... / rs_ro <name> <readopt-override.sh arguments>...: one pass, output in $WORK/<name>.{out,err}.
rs_pull() { local _o="$1"; shift; ip_pull "$@" > "$WORK/$_o.out" 2> "$WORK/$_o.err" < /dev/null; }
rs_ro() { local _o="$1"; shift; ip_ro "$@" > "$WORK/$_o.out" 2> "$WORK/$_o.err" < /dev/null; }
rs_ovr() { printf '.claude/skills/ai-dlc/overrides/SKILL__Rule-%s.md\n' "$1"; }
# rs_merge <cell> <rule> [<theirs>] / rs_pmerge <cell> <rule> / rs_stamp <cell> <rule> <outcome> [<theirs>]: on world $RS_W.
rs_merge() { rs_ro "$1" "$RS_D" "${3:-$RS_T}" "$RS_C" "$RS_C/$(rs_ovr "$2")" --merge; }
rs_pmerge() { rs_pull "$1" merge "$RS_D" "$RS_B" "$RS_C" "$RS_T" "$(rs_ovr "$2")"; }
rs_stamp() {
  rs_ro "$1" "$RS_D" "${4:-$RS_T}" "$RS_C" "$RS_C/$(rs_ovr "$2")" --stamp "$3" --note why \
    || { echo "FIXTURE BROKEN: $1 did not stamp Rule $2: $(head -c 300 "$WORK/$1.err")" >&2; exit 2; }
}
rs_answer() { # <cell> <rule>: the operator's answer to the rule's newest ledger row
  local d
  d="$(awk -F'\t' -v p="$(rs_ovr "$2")" '$2 == p { x = $3 } END { print x }' "$RS_C/.git/ai-dlc-pull/asks.tsv")"
  [ "${#d}" = 64 ] && answer "$RS_C" "Resolve the Rule $2 hunk? digest $d" "blend" || { echo "FIXTURE BROKEN: $1: no ledger row or no answer for Rule $2" >&2; exit 2; }
}
rs_hand() { # <rule> <word>: the hunk resolved to theirs' side, in the operator's words
  awk '/^<<<<<<< /{s=1;next} /^=======/{s=0;next} /^>>>>>>> /{next} !s' "$RS_C/$(rs_ovr "$1")" | sed "s/^Tail X THEIRS.*/Tail X THEIRS, $2./" > "$WORK/rs.tmp" \
    && cp "$WORK/rs.tmp" "$RS_C/$(rs_ovr "$1")"
}
rs_edit() { sed "$2" "$RS_C/$(rs_ovr "$1")" > "$WORK/rs.tmp" && ! cmp -s "$WORK/rs.tmp" "$RS_C/$(rs_ovr "$1")" && cp "$WORK/rs.tmp" "$RS_C/$(rs_ovr "$1")" || { echo "FIXTURE BROKEN: the Rule $1 edit '$2' changed nothing" >&2; exit 2; }; }
rs_deliver() { ( PATH="$WORK/bin:$PATH" GH_LOG="$WORK/rs-gh" PRECOMMIT_LOG="$WORK/rs-precommit"; export PATH GH_LOG PRECOMMIT_LOG
  rs_pull "$1" deliver "$RS_D" "$RS_B" "$RS_C" "$RS_T" ); } # <cell>
RS_YE='s/^Tail Y OURS\.$/Tail Y OURS EDIT./'
rs_restore() { world_git -C "$RS_C" checkout -q -- "$(rs_ovr "$1")"; }
# rs_flat: a unified diff on stdin as its changed lines, `|`-ended, a base_sha line cut to its sign.
rs_flat() { grep '^[-+][^-+]' | sed 's/^\([-+]\)base_sha: .*/\1sha/;s/RE-AFFIRMED against [^:]*:/RE-AFFIRMED:/' | tr '\n' '|'; }
# rs_arm <label> <rule> <diff in the commit> <diff left in the worktree> <NOTE kind> <what holds>
rs_arm() {
  local p g wt nt
  p="$(rs_ovr "$2")"
  g="$(world_git -C "$RS_C" diff -U0 "$RS_H0" "$RS_H1" -- "$p" | rs_flat)"; wt="$(world_git -C "$RS_C" diff -U0 HEAD -- "$p" | rs_flat)"
  nt="$(sed -n "s#^NOTE \(deliver-[a-z-]*\) $p .*#\1#p" "$RS_OUT" | tr '\n' ' ')"
  if [ "$g" = "$3" ] && [ "$wt" = "$4" ] && [ "$nt" = "${5:+$5 }" ]; then ok "$1: $6"
  else bad "$1: commit '$g' want '$3'; worktree '$wt' want '$4'; NOTE '$nt' want '$5'"; fi
}
rs_world() { RS_W="$WORK/$1"; RS_D="$RS_W/dist"; RS_C="$RS_W/c"; RS_B="$(cat "$RS_W/.B")"; RS_T="$(cat "$RS_W/.T")"; }
if [ "$rs_on" = 1 ]; then
  prd_seed_res "$WORK/seed-res" || { echo "FIXTURE BROKEN: prd_seed_res" >&2; exit 2; }
  copy_world seed-res rn
  copy_world seed-res rs; rs_world rs; RS_T1="$(cat "$RS_W/.T1")"
  # Before the first apply. Rule 37's earlier pull, committed by hand; Rule 35's operator text on the line theirs changes.
  rs_merge rs-m37 37 "$RS_T1"; rs_stamp rs-s37 37 readopt "$RS_T1"
  rs_edit 35 's/^Tail X base 35\.$/Tail X OPERATOR./'
  world_git -C "$RS_C" commit -q -am "an earlier pull, by hand" || { echo "FIXTURE BROKEN: cannot commit world rs" >&2; exit 2; }
  printf 'mine\n' >> "$RS_C/notes.txt"
  tw_arm 1 "readopt-override.sh --merge with a conflict" rs-m21 "$RS_W" "$WORK/rs-m21" ro "$RS_D" "$RS_T" "$RS_C" "$RS_C/$(rs_ovr 21)" --merge
  rs_answer ans-21 21; rs_hand 21 hand; rs_stamp rs-s21 21 readopt
  rs_pmerge rs-p22 22; rs_stamp rs-s22 22 readopt
  tw_arm 0 "readopt-override.sh --merge, clean" rs-m23 "$RS_W" "$WORK/rs-m23" ro "$RS_D" "$RS_T" "$RS_C" "$RS_C/$(rs_ovr 23)" --merge
  rs_edit 24 "$RS_YE"; world_git -C "$RS_C" add -- "$(rs_ovr 24)"; rs_merge rs-m24 24; rs_answer ans-24 24; rs_hand 24 hand; rs_stamp rs-s24 24 readopt
  rs_stamp rs-s25 25 reaffirm; rs_stamp rs-s26 26 retire
  rs_merge rs-m27 27; rs_stamp rs-s27 27 readopt; rs_restore 27; rs_edit 27 "$RS_YE"; rs_stamp rs-s27b 27 reaffirm
  rs_merge rs-m28 28; rs_stamp rs-s28 28 readopt; rs_restore 28; rs_edit 28 's/^Tail X base 28\.$/Tail X base EDIT./'; rs_stamp rs-s28b 28 reaffirm
  rs_merge rs-m29 29; rs_restore 29; rs_edit 29 's/^Tail X base 29\.$/Tail X base EDIT./'
  rs_merge rs-m40 40; rs_answer ans-40 40; rs_restore 40; rs_edit 40 's/^Tail X OURS 40\.$/Tail X OURS EDIT./'
  rs_edit 30 "$RS_YE"; rs_merge rs-m30 30; rs_stamp rs-s30 30 readopt
  rs_merge rs-m31 31; rs_answer ans-31 31; rs_hand 31 hand; rs_stamp rs-s31 31 readopt
  world_git -C "$RS_C" add -- "$(rs_ovr 39)"; rs_merge rs-m39 39; rs_answer ans-39 39; rs_hand 39 hand; rs_stamp rs-s39 39 readopt; rs_i39="$(world_git -C "$RS_C" ls-files -s -- "$(rs_ovr 39)")"
  rs_merge rs-m38 38; rs_stamp rs-s38 38 readopt; rs_restore 38; rs_edit 38 "$RS_YE"
  rs_merge rs-m32 32; rs_edit 32 's/^Tail X THEIRS 32\.$/Tail X THEIRS, adapted./'; rs_stamp rs-s32 32 readopt
  rs_merge rs-m33 33; rs_stamp rs-s33 33 retire
  rs_merge rs-m34 34; rs_answer ans-34 34; rs_hand 34 hand
  rs_merge rs-m35 35; rs_answer ans-35 35; rs_hand 35 one; rs_merge rs-m35b 35; rs_answer ans-35b 35; rs_restore 35; rs_edit 35 "$RS_YE"
  rs_merge rs-m36 36; rs_answer ans-36 36; rs_hand 36 hand; rs_stamp rs-s36 36 readopt
  if [ -f "$RS_C/.git/ai-dlc-pull/override-resolutions" ]; then # Rules 31 and 36: resolutions an engine without the record left
    awk -F'\t' -v p="$(rs_ovr 36)" -v q="$(rs_ovr 31)" '$1 != p && $1 != q' "$RS_C/.git/ai-dlc-pull/override-resolutions" > "$WORK/rs.tmp" && cp "$WORK/rs.tmp" "$RS_C/.git/ai-dlc-pull/override-resolutions"
  fi
  rs_edit 37 "$RS_YE"; rs_merge rs-m37b 37; rs_stamp rs-s37b 37 readopt
  rs_edit 41 "$RS_YE"; rs_edit 43 "$RS_YE"; rs_merge rs-m42 42; rs_stamp rs-s42 42 readopt
  rs_edit 44 "$RS_YE"; world_git -C "$RS_C" add -- "$(rs_ovr 44)"; world_git -C "$RS_C" show "HEAD:$(rs_ovr 44)" > "$RS_C/$(rs_ovr 44)"; rs_stamp rs-s44 44 retire
  rs_merge rs-m45 45; rs_stamp rs-s45 45 readopt; rs_restore 45; rs_edit 45 's/^Tail X base 45\.$/Tail X base EDIT./'
  rs_merge rs-m46 46; rs_restore 46; rs_edit 46 's/^Tail X base 46\.$/Tail X base EDIT./'; rs_stamp rs-s46 46 reaffirm; rs_restore 46; rs_edit 46 "$RS_YE"
  chmod +x "$RS_C/$(rs_ovr 47)"; world_git -C "$RS_C" add -- "$(rs_ovr 47)"; rs_merge rs-m47 47; rs_stamp rs-s47 47 readopt
  # The first apply, the rest of the resolutions, and the delivery with a red pre-push.
  rs_pull rs-a1 apply "$RS_D" "$RS_B" "$RS_C" "$RS_T"; rs_a1=$?
  rs_stamp rs-s23 23 readopt; rs_stamp rs-s29 29 reaffirm; rs_stamp rs-s40 40 reaffirm
  rs_edit 34 's/, hand\.$/, hand, second wording./'; rs_stamp rs-s34 34 readopt
  rs_pmerge rs-p35 35; rs_answer ans-35c 35; rs_hand 35 two; rs_stamp rs-s35 35 readopt
  rs_merge rs-m41 41; rs_stamp rs-s41 41 readopt
  rs_pmerge rs-p43 43; rs_restore 43; rs_edit 43 's/^Tail X base 43\.$/Tail X base EDIT./'; rs_stamp rs-s43 43 reaffirm
  rs_restore 45; rs_merge rs-m45b 45; rs_stamp rs-s45b 45 readopt; rs_edit 45 "$RS_YE"; rs_merge rs-m46b 46; rs_stamp rs-s46b 46 readopt
  rs_pull rs-a2 apply "$RS_D" "$RS_B" "$RS_C" "$RS_T"; rs_a2=$?
  rs_edit 38 's/^filler two$/filler two EDIT/'; rs_restore 42; rs_edit 42 "$RS_YE"
  rs_pull rs-f finish "$RS_D" "$RS_B" "$RS_C" "$RS_T"; rs_f=$?
  deliver_env rs && printf '#!/usr/bin/env bash\nexit 1\n' > "$RS_C/.git/hooks/pre-push" || { echo "FIXTURE BROKEN: deliver_env rs" >&2; exit 2; }
  RS_H0="$(world_git -C "$RS_C" rev-parse HEAD)"
  # A first deliver whose commit the consumer's pre-commit hook refuses.
  rs_pc="$RS_C/.git/hooks/pre-commit"; [ ! -f "$rs_pc" ] || mv "$rs_pc" "$WORK/rs.pre-commit"
  printf '#!/usr/bin/env bash\nexit 1\n' > "$rs_pc"; chmod +x "$rs_pc"; rs_deliver rs-d0; rs_d0=$?
  rm -f "$rs_pc"; [ ! -f "$WORK/rs.pre-commit" ] || mv "$WORK/rs.pre-commit" "$rs_pc"
  RS_HP="$(world_git -C "$RS_C" rev-parse HEAD)"
  deliver_with "$REC" rs "$RS_B" "$RS_T"; rs_d1=$?
  RS_H1="$(world_git -C "$RS_C" rev-parse HEAD)"; RS_OUT="$WORK/rs-deliver1.out"; cp "$WORK/rs-deliver.out" "$RS_OUT"
  [ "$rs_a1" = 3 ] && [ "$rs_a2" = 0 ] && [ "$rs_f" = 0 ] || { echo "FIXTURE BROKEN: world rs: apply rc $rs_a1/$rs_a2 finish rc $rs_f: $(grep -h '^HARD\|^ASK\|^REFUSED' "$WORK/rs-a2.out" "$WORK/rs-f.out" | tr '\n' '|' | cut -c1-500)" >&2; exit 2; }
  rs_ox() { printf -- '-sha|+sha|-Tail X %s.|+Tail X %s.|' "$1" "$2"; }
  RS_YW='-Tail Y OURS.|+Tail Y OURS EDIT.|'; RS_XW='-Tail X base 28.|+Tail X base EDIT.|'; RS_RA='-sha|+sha|+  RE-AFFIRMED: why|'
  rs_gone() { printf -- '-shadows: SKILL.md#Rule %s|-sha|-reason: fixture|-## Rule %s -- Tail|-Tail X base %s.|-filler one|-filler two|-filler three|-Tail Y OURS.|' "$1" "$1" "$1"; }
  rs_res=deliver-override-resolved; rs_unc=deliver-override-uncommitted
  rs_arm A1 21 "$(rs_ox 'OURS 21' 'THEIRS, hand')" "" "$rs_res" "a conflict answered, resolved by hand and stamped before the first apply is in the commit and named"
  rs_arm A2 22 "$(rs_ox 'base 22' 'THEIRS 22')" "" "$rs_res" "a clean pull.sh merge stamped before the first apply is in the commit and named"
  rs_arm A8 23 "$(rs_ox 'base 23' 'THEIRS 23')" "" "$rs_res" "merged before the first apply and stamped after it: the merged text and the base_sha line are committed together"
  rs_arm A7 24 "$(rs_ox 'OURS 24' 'THEIRS, hand')" "$RS_YW" "$rs_res" "the resolution is committed and the operator's edit is not"
  rs_ix="$(world_git -C "$RS_C" diff --cached -U0 -- "$(rs_ovr 24)" | rs_flat)"
  if [ "$rs_ix" = "$RS_YW" ]; then ok "A7: the operator's staged edit is still staged, on top of the committed resolution"; else bad "A7: staged diff '$rs_ix' want '$RS_YW'"; fi
  rs_arm A9 25 "$RS_RA" "" "$rs_res" "a clean override reaffirmed before the first apply is committed and named"
  rs_arm A9 26 "$(rs_gone 26)" "" "$rs_res" "a clean override retired before the first apply: its deletion is committed and named"
  rs_arm mretire 33 "$(rs_gone 33)" "" "$rs_res" "an override merged, then retired: its deletion is committed and named"
  rs_arm A4 27 "$RS_RA" "$RS_YW" "$rs_res" "after a stamped merge is restored, an edit elsewhere in the file is not committed with the next stamp"
  rs_arm A4b 28 "$RS_RA" "$RS_XW" "$rs_res" "the same with the edit on the merged line"
  rs_arm A4c 29 "" "-sha|+sha|+  RE-AFFIRMED: why|-Tail X base 29.|+Tail X base EDIT.|" "$rs_unc" "an unstamped merge restored by git, then an edit on the merged line: nothing of the file is committed, and it is named"
  rs_arm A4e 40 "" "-sha|+sha|+  RE-AFFIRMED: why|-Tail X OURS 40.|+Tail X OURS EDIT.|" "$rs_unc" "the same on a file the ask ledger names: neither the edit nor the base_sha line is committed, and it is named"
  rs_arm A4d 38 "" "-filler two|+filler two EDIT|$RS_YW" "" "a stamped merge restored before the first apply: neither the edit made then nor one made before finish is committed"
  rs_arm A5 30 "$(rs_ox 'base 30' 'THEIRS 30')" "$RS_YW" "$rs_res" "the operator's edit made before the merge stays in the worktree, the resolution is committed"
  rs_arm A6 31 "" "" "$rs_unc" "an untracked override in the ask ledger is not committed, and is named"
  if ! world_git -C "$RS_C" cat-file -e "$RS_H1:$(rs_ovr 39)" 2>/dev/null && [ -n "$rs_i39" ] && [ "$(world_git -C "$RS_C" ls-files -s -- "$(rs_ovr 39)")" = "$rs_i39" ] \
     && grep -qx 'Tail X THEIRS, hand\.' "$RS_C/$(rs_ovr 39)" && grep -q "^NOTE $rs_unc $(rs_ovr 39) " "$RS_OUT"; then
    ok "A6b: an override staged but never committed is not in the commit, is named, and its staged entry is unchanged"
  else
    bad "A6b: status '$(world_git -C "$RS_C" status --porcelain=v1 -- "$(rs_ovr 39)")' index '$(world_git -C "$RS_C" ls-files -s -- "$(rs_ovr 39)")' want '$rs_i39' notes: $(grep -F "$(rs_ovr 39)" "$RS_OUT" | cut -c1-200)"
  fi
  rs_arm cleanhand 32 "$(rs_ox 'base 32' 'THEIRS, adapted')" "" "$rs_res" "a clean merge adapted by hand before its stamp is committed as adapted"
  rs_arm mxtweak 34 "$(rs_ox 'OURS 34' 'THEIRS, hand, second wording')" "" "$rs_res" "resolved by hand, reworded after the first apply, then stamped: the last wording is committed"
  rs_arm unsure9 35 "$(rs_ox OPERATOR 'THEIRS, two')" "$RS_YW" "$rs_res" "the pull's own resolution is committed over a row an abandoned merge left unsure; the operator's edit is not"
  rs_arm A12 36 "" "$(rs_ox 'OURS 36' 'THEIRS, hand')" deliver-asked-uncommitted "with no record row, NOTE deliver-asked-uncommitted still names the file"
  rs_arm A10 37 "$(rs_ox 'FIRST 37' 'THEIRS 37')" "$RS_YW" "$rs_res" "an earlier pull's resolution committed by hand does not make this pull's one overlap"
  if grep -qx 'Tail X THEIRS 22\.' <<< "$(world_git -C "$RS_C" show "$RS_H1:$(rs_ovr 22)")"; then
    rs_arm A14 42 "" "$RS_YW" "$rs_unc" "a stamped merge restored after the first apply, then edited: the edit is not committed, Rule 22's resolution is"
  else bad "A14: Rule 22's resolution is not in the commit"; fi
  if [ "$rs_d0" = 2 ] && grep -q '^REFUSED deliver-commit ' "$WORK/rs-d0.out" && [ "$RS_HP" = "$RS_H0" ]; then
    rs_arm A15 41 "$(rs_ox 'base 41' 'THEIRS 41')" "$RS_YW" "$rs_res" "resolved after the first apply on a file dirty at it: after a refused commit the next deliver still commits it"
  else bad "A15: the deliver under a refusing pre-commit hook: rc $rs_d0 $(grep '^REFUSED' "$WORK/rs-d0.out" | tr '\n' '|')"; fi
  rs_arm A16 43 "" "-sha|+sha|+  RE-AFFIRMED: why|-Tail X base 43.|+Tail X base EDIT.|" "$rs_unc" "a merge restored and edited on the merged line after the first apply: a decisions row does not commit the edit, and it is named"
  rs_arm A17 44 "" "$(rs_gone 44)" "$rs_unc" "retired while a version of it was staged: the deletion is not committed, and is named"
  rs_ix="$(world_git -C "$RS_C" diff --cached -U0 -- "$(rs_ovr 44)" | rs_flat)"
  if [ "$rs_ix" = "$RS_YW" ]; then ok "A17: the version the operator had staged is still staged"; else bad "A17: staged diff '$rs_ix' want '$RS_YW'"; fi
  rs_arm A18 45 "$(rs_ox 'base 45' 'THEIRS 45')" "$RS_YW" "$rs_res" "left out at the first apply, then restored, merged and stamped: the resolution is committed, an edit made after it is not"
  rs_arm A19 46 "$(rs_ox 'base 46' 'THEIRS 46')" "$RS_YW" "$rs_res" "a clean merge resets a row left unsure: the resolution is committed"
  rs_arm A20 47 "$(rs_ox 'base 47' 'THEIRS 47')" "" "$rs_res" "the resolution of a file whose mode the operator had staged is committed"
  rs_ix="$(world_git -C "$RS_C" ls-files -s -- "$(rs_ovr 47)")"
  case "$rs_ix" in "100755 $(world_git -C "$RS_C" rev-parse "HEAD:$(rs_ovr 47)") "*) ok "A20: the staged mode is still staged, on the committed content" ;; *) bad "A20: index '$rs_ix'" ;; esac
  if grep -qx 'Overrides resolved before the first apply: 14\.' <<< "$(world_git -C "$RS_C" log -1 --format=%B "$RS_H1")" && [ "$(world_git -C "$RS_C" diff -U0 HEAD -- notes.txt | rs_flat)" = "+mine|" ] \
     && [ "$(world_git -C "$RS_C" status --porcelain=v1 -- "$(rs_ovr 31)")" = "?? $(rs_ovr 31)" ]; then
    ok "A13: the commit message counts the 14 overrides resolved before the first apply; the operator's dirty and untracked files stay as they were"
  else
    bad "A13: message: $(world_git -C "$RS_C" log -1 --format=%B "$RS_H1" | grep '^Overrides\|^Buckets' | tr '\n' '|') notes '$(world_git -C "$RS_C" diff -U0 HEAD -- notes.txt | rs_flat)' untracked '$(world_git -C "$RS_C" status --porcelain=v1 -- "$(rs_ovr 31)")'"
  fi
  # The same deliver again, the push green: the commit already holds the overrides.
  printf '#!/usr/bin/env bash\nexit 0\n' > "$RS_C/.git/hooks/pre-push"
  rs_deliver rs-d2; rs_d2=$?
  rs_pb="$(ls -td "$RS_C"/.git/ai-dlc-pull/run-*/ | head -1)pr-body.md"
  rs_n1="$(sed -n 's/^NOTE \(deliver-override-[a-z]* [^ ]*\) .*/\1/p' "$RS_OUT" | LC_ALL=C sort)"; rs_n2="$(sed -n 's/^- NOTE \(deliver-override-[a-z]* [^ ]*\) .*/\1/p' "$rs_pb" | LC_ALL=C sort)"
  if [ "$rs_d1" = 3 ] && grep -q '^DECIDE push-red ' "$RS_OUT" && [ "$rs_d2" = 0 ] && [ "$(grep -c "^$rs_res " <<< "$rs_n2")" = 18 ] && [ "$rs_n1" = "$rs_n2" ]; then
    ok "repush: after a red push the second deliver's PR body names the same overrides, the 18 committed ones as resolved"
  else
    bad "repush: deliver rc $rs_d1/$rs_d2, first run: $(tr '\n' '|' <<< "$rs_n1" | cut -c1-700) PR body: $(tr '\n' '|' <<< "$rs_n2" | cut -c1-700)"
  fi
  # The delivered pull again, over an edit the operator made since.
  rs_edit 22 "$RS_YE"; rs_pull rs-f3 finish "$RS_D" "$RS_B" "$RS_C" "$RS_T"; rs_deliver rs-d3; rs_d3=$?
  RS_H1="$(world_git -C "$RS_C" rev-parse HEAD)"; RS_OUT="$WORK/rs-d3.out"
  if [ "$rs_d3" = 0 ]; then
    rs_arm A14b 22 "$(rs_ox 'base 22' 'THEIRS 22')" "$RS_YW" "$rs_res" "an edit made after the delivery is not committed by the next deliver"
  else bad "A14b: finish and deliver after the delivery: rc $rs_d3 $(grep '^REFUSED\|^NOTE pull-writes-moved' "$RS_OUT" | tr '\n' '|' | cut -c1-300)"; fi

  # rn: the first apply is at a theirs newer than the merges'.
  rs_world rn
  printf 'mine\n' >> "$RS_C/notes.txt"
  for _n in 21 22 23 24 25 26 27 28 29 30 32 33 34 35 36 37 38 40 41 42 43 44 45 46 47; do case "$_n" in 21|22) ;; *) world_git -C "$RS_C" rm -q -- "$(rs_ovr "$_n")" ;; esac; done
  rm -f "$RS_C/$(rs_ovr 31)" "$RS_C/$(rs_ovr 39)"; world_git -C "$RS_C" commit -q -m "two overrides" || { echo "FIXTURE BROKEN: cannot commit world rn" >&2; exit 2; }
  tw_arm 3 "pull.sh merge ending on an ASK row" rn-p21 "$RS_W" "$WORK/rn-p21" pull merge "$RS_D" "$RS_B" "$RS_C" "$RS_T" "$(rs_ovr 21)"
  rs_answer ans-rn 21; rs_hand 21 hand; rs_stamp rn-s21 21 readopt
  rs_pmerge rn-p22 22; rs_stamp rn-s22 22 readopt
  printf '3.0.0\n' > "$RS_D/VERSION"; RS_T="$(prd_dist_commit "$RS_D" "theirs moves")" || { echo "FIXTURE BROKEN: cannot move rn's theirs" >&2; exit 2; }
  rs_pull rn-a apply "$RS_D" "$RS_B" "$RS_C" "$RS_T"; rn_a=$?
  rs_pull rn-f finish "$RS_D" "$RS_B" "$RS_C" "$RS_T"; rn_f=$?
  deliver_env rn || { echo "FIXTURE BROKEN: deliver_env rn" >&2; exit 2; }
  RS_H0="$(world_git -C "$RS_C" rev-parse HEAD)"
  deliver_with "$REC" rn "$RS_B" "$RS_T"; rn_d=$?
  RS_H1="$(world_git -C "$RS_C" rev-parse HEAD)"; RS_OUT="$WORK/rn-deliver.out"
  rs_arm A3 21 "$(rs_ox 'OURS 21' 'THEIRS, hand')" "" "$rs_res" "a conflict answered at one theirs, the first apply at a newer one: committed and named"
  rs_arm A3 22 "$(rs_ox 'base 22' 'THEIRS 22')" "" "$rs_res" "a clean merge at one theirs, the first apply at a newer one: committed and named"
  if [ "$rn_a$rn_f$rn_d" = 000 ] && ! grep -q '^REFUSED apply' "$WORK/rn-a.out" && grep -qx 'Overrides resolved before the first apply: 2\.' <<< "$(world_git -C "$RS_C" log -1 --format=%B)" \
     && [ "$(world_git -C "$RS_C" diff -U0 HEAD -- notes.txt | rs_flat)" = "+mine|" ]; then
    ok "A3: pull.sh merge before the first apply records no writes, so the newer theirs is not refused; both overrides are counted"
  else
    bad "A3: apply/finish/deliver rc $rn_a/$rn_f/$rn_d out: $(grep '^REFUSED\|^HARD\|^ASK' "$WORK/rn-a.out" | tr '\n' '|' | cut -c1-300) message: $(world_git -C "$RS_C" log -1 --format=%B | grep '^Overrides')"
  fi
fi

hook_twins
report_end reconcile-pull-driver-b
