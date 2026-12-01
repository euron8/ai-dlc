#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# story-transition-worktree/run.sh -- drive the REAL story-transition.sh through its `--worktree <dir>` option: the
# in-progress -> review transition syncs the two sprint-status views in the story's worktree BEFORE the snapshot write.
# The option's contract is the program's own header; this fixture does not restate it.
#
# ARMS (every world is a fresh pair: <w> the lead root holding the snapshot, <wt> a git worktree of the story; the story
# file and the implementation view read `review`, the planning view reads `draft`):
#   t1   --worktree <wt> -> exit 0, one new commit in <wt> touching ONLY the planning view, both views read review,
#        `sprint-status.sh check-stories --root <wt>` passes, the snapshot row is written, SEAM-C is the last line
#   t2   t1's world with the story file modified and uncommitted -> exit 2, no commit, snapshot unchanged, no SEAM-C line
#   t3   t1's world with the planning view modified and uncommitted -> exit 2, same
#   t4   t1's world with <wt>'s git index.lock present -> exit 2, same
#   t5   t1's world, an id that is no entry of the view -> exit 2, same
#   t6   no --worktree -> exit 0, the snapshot row written, no commit in <wt>, views still disagree, SEAM-C last line
# t2-t5 are the refusals; t1 is their allow twin (the same world with the one property restored).
HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
STT=""; SS=""; SU=""; VAB=""; VHS=""; SCHEMA=""
for d in "$ROOT/core/scripts" "$ROOT/scripts/ai-dlc"; do
  if [ -f "$d/story-transition.sh" ] && [ -f "$d/sprint-status.sh" ] && [ -f "$d/snapshot-update.sh" ] && [ -f "$d/validate-artifact-budget.sh" ] && [ -f "$d/validate-held-stories.sh" ]; then
    STT="$d/story-transition.sh"; SS="$d/sprint-status.sh"; SU="$d/snapshot-update.sh"; VAB="$d/validate-artifact-budget.sh"; VHS="$d/validate-held-stories.sh"; break
  fi
done
for s in "$ROOT/core/schemas/sprint-status.json" "$ROOT/.claude/schemas/sprint-status.json"; do
  [ -f "$s" ] && { SCHEMA="$s"; break; }
done
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
if [ -z "$STT" ] || [ -z "$SCHEMA" ]; then
  echo "SKIP: story-transition.sh with its siblings and sprint-status.json not found together in either layout"
  fx_skip_exit "$HERE"
fi
# A subject that predates --worktree is a core fixture shipped ahead of it: SKIP, never a pass.
if ! grep -qF -- '--worktree' "$STT"; then
  echo "SKIP: story-transition.sh predates --worktree"
  fx_skip_exit "$HERE"
fi
# IN PROCESS (BL-878). story-transition.sh (stt_main) and sprint-status.sh (ss_main) are asked through inproc_run; the
# cli cells (cells.decl) start each once and are compared with the in-process answer on a copy of the same world. A CORE
# FIXTURE SHIPS AHEAD OF ITS SUBJECT: a subject with neither its `<p>_main() {` line nor the column-0 source guard predates
# the wrap and reads SKIP through fx_skip_exit; exactly one half FAILs; an unreadable one is FIXTURE ERROR.
stw_halves() { # stw_halves <subject> <prefix>
  grep -q "^$2_main() {\$" "$1"; _wd=$?
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; _wg=$?
  if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then
    echo "FIXTURE ERROR: cannot read $1 (grep exit $_wd/$_wg), so the in-process wrap cannot be judged; nothing was asserted" >&2; exit 2
  fi
  case "$_wd$_wg" in
    00) ;;
    11) echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE" ;;
    01) echo "  FAIL $1 defines \`$2_main() {\` but carries no column-0 source guard -- a respelled subject"; echo "story-transition-worktree: FAIL (1 assertion(s))"; exit 1 ;;
    *) echo "  FAIL $1 carries the column-0 source guard but no \`$2_main() {\` line -- a respelled subject this fixture cannot drive"; echo "story-transition-worktree: FAIL (1 assertion(s))"; exit 1 ;;
  esac
}
stw_halves "$STT" stt
stw_halves "$SS" ss
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
inproc_load "$STT" || { echo "FIXTURE BROKEN: sourcing $STT defined nothing" >&2; exit 2; }
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$STT" "$SS" "$SCHEMA"
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$SU" "$VAB" "$VHS"
export AI_DLC_SPRINT_STATUS_SCHEMA="$SCHEMA"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/story-transition-worktree.XXXXXX")" || exit 2
trap 'rm -rf "$WORK"' EXIT

SP="_bmad-output/planning-artifacts/s320/stories"
IMPL="_bmad-output/implementation-artifacts/sprint-status.yaml"
PLAN="_bmad-output/planning-artifacts/sprint-status.yaml"
STORY="story-320-1"
SFILE="$SP/story-1-1-a-sweep-row.md"

SIB="story-320-2"
SIBFILE="$SP/story-1-2-b-sibling.md"
# view <path> <status of the story> <status of the sibling>: one sprint-status view holding both stories
view() {
  mkdir -p "$(dirname "$1")"
  printf 'sprint: 320\nname: "s"\nvariant: carry-over\nstatus: in_progress\nstories:\n  %s:\n    status: %s\n    file: %s\n  %s:\n    status: %s\n    file: %s\n' \
    "$STORY" "$2" "$SFILE" "$SIB" "$3" "$SIBFILE" > "$1"
  # TENTH=1 adds story 1.10 (yaml key story-320-10): the near-miss of 1.1 for an id given as 1.1 or s320-1-1
  [ -z "${TENTH:-}" ] || printf '  story-320-10:\n    status: %s\n    file: %s\n' "${4:-draft}" "$SP/story-1-10-tenth.md" >> "$1"
}
# world <name> [<planning view status of the sibling>] -> <WORK>/<name>/{root,wt}; wt is a committed repository whose views disagree
world() {
  local r="$WORK/$1/root" t="$WORK/$1/wt"
  mkdir -p "$r/.claude" "$r/_bmad-output/implementation-artifacts"
  view "$r/$IMPL" done done done
  {
    printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: implementation.md\n\n## Recent Activity\n\n'
    printf '## Open Items\n\n## In-Flight Teammates\nteammate | role | deliverable | dispatched-at | status\n--- | --- | --- | --- | ---\n\n'
    printf '## Context Reminders\n- context_reminders_sent: none\n'
  } > "$r/_bmad-output/pipeline-snapshot.md"
  world_repo "$t" || exit 2
  mkdir -p "$t/$SP"
  printf -- '---\nstatus: review\n---\n# Story 1.1\n' > "$t/$SFILE"
  printf -- '---\nstatus: ready-for-dev\n---\n# Story 1.2\n' > "$t/$SIBFILE"
  [ -z "${TENTH:-}" ] || printf -- '---\nstatus: review\n---\n# Story 1.10\n' > "$t/$SP/story-1-10-tenth.md"
  view "$t/$IMPL" review ready-for-dev review
  view "$t/$PLAN" draft "${2:-ready-for-dev}" draft
  world_commit "$t" seed || exit 2
}
# st_mark: an in-process pass whose subject starts counted children logs an #inproc parent marker, so the sprint-status.sh and
# snapshot-update.sh it starts are covered by the nested rows of cells.decl (the judge reads the marker as their parent).
STN=0
st_mark() { # <subject>
  STN=$((STN + 1))
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$STN" "${FXCOUNT_PARENT:-}" "$1" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$STN"
}
# run_st <id> <world> <story-id> [flags...] -> <world>/<id>.o, .e (stdout, stderr), .out (both) and .rc: stt_main IN PROCESS
run_st() {
  local id="$1" w="$2" st="$3"; shift 3
  ( cd "$w/root" && st_mark "$STT" && AI_DLC_PROJECT_ROOT="$w/root" GIT_AUTHOR_NAME=fx GIT_AUTHOR_EMAIL=fx@invalid GIT_COMMITTER_NAME=fx GIT_COMMITTER_EMAIL=fx@invalid \
      inproc_run "$STT" stt_main "$st" in-progress review dev "$@" ) > "$w/$id.o" 2> "$w/$id.e" < /dev/null
  echo "$?" > "$w/$id.rc"
  cat "$w/$id.o" "$w/$id.e" > "$w/$id.out"
}
# cli_st <id> <world> <story-id> [flags...] -> <world>/<id>.co, .ce, .crc: the program started as FXCELL=<id> bash
cli_st() {
  local id="$1" w="$2" st="$3"; shift 3
  ( cd "$w/root" && AI_DLC_PROJECT_ROOT="$w/root" GIT_AUTHOR_NAME=fx GIT_AUTHOR_EMAIL=fx@invalid GIT_COMMITTER_NAME=fx GIT_COMMITTER_EMAIL=fx@invalid \
      FXCELL="$id" command bash "$STT" "$st" in-progress review dev "$@" ) > "$w/$id.co" 2> "$w/$id.ce" < /dev/null
  echo "$?" > "$w/$id.crc"
}
# norm <file>: the world's own directory and the snapshot row's minute are the only text that differs between a world and its copy
norm() { sed -E "s#[^ ]*/story-transition-worktree\.[A-Za-z0-9]+/[A-Za-z0-9]+/#W/#g; s#[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}Z#TS#g" "$1"; }
# cli_same <id> <ip world> <cli world> <label>: the program and stt_main agree on stdout, stderr and exit, and on the snapshot written
cli_same() {
  local id="$1" a="$2" b="$3" l="$4" f
  norm "$a/$id.o" > "$a/$id.no"; norm "$b/$id.co" > "$b/$id.nco"; norm "$a/$id.e" > "$a/$id.ne"; norm "$b/$id.ce" > "$b/$id.nce"
  norm "$a/root/_bmad-output/pipeline-snapshot.md" > "$a/$id.nsn"; norm "$b/root/_bmad-output/pipeline-snapshot.md" > "$b/$id.nsn"
  [ -s "$a/$id.no" ] || [ -s "$a/$id.ne" ] || { bad "$l: the in-process run printed nothing to compare"; return 0; }
  if cmp -s "$a/$id.no" "$b/$id.nco" && cmp -s "$a/$id.ne" "$b/$id.nce" && [ "$(cat "$a/$id.rc")" = "$(cat "$b/$id.crc")" ] && cmp -s "$a/$id.nsn" "$b/$id.nsn"; then
    ok "$l: the program and stt_main agree byte for byte (stdout, stderr, snapshot, exit $(cat "$b/$id.crc"))"
  else
    bad "$l: the program and stt_main differ (rc ip=$(cat "$a/$id.rc") cli=$(cat "$b/$id.crc"); stderr cli '$(head -c 200 "$b/$id.nce")')"
  fi
}
snap_of() { cat "$1/root/_bmad-output/pipeline-snapshot.md"; }
head_of() { world_git -C "$1/wt" rev-parse HEAD; }
status_of() { sed -n 's/^    status: //p' "$1" | sed -n 1p; }
last_line() { tail -n 1 "$1"; }
# refusal <id> <w> <before-head> <before-snap-file>: the common shape of t2-t5
refusal() {
  local id="$1" w="$2" h="$3" sn="$4"
  [ "$(cat "$w/$id.rc")" = 2 ] && [ "$(head_of "$w")" = "$h" ] && [ "$(snap_of "$w")" = "$(cat "$sn")" ] \
    && ! grep -q '^SEAM-C:' "$w/$id.out" && grep -q '^story-transition.sh: ' "$w/$id.out"
}

# --- t1: the allow twin ---
W1="$WORK/t1"; world t1
cp -R "$W1" "$WORK/t1c"; cli_st stt-sync "$WORK/t1c" "$STORY" --worktree "$WORK/t1c/wt"
H0="$(head_of "$W1")"; N0="$(world_git -C "$W1/wt" rev-list --count HEAD)"
run_st stt-sync "$W1" "$STORY" --worktree "$W1/wt"
N1="$(world_git -C "$W1/wt" rev-list --count HEAD)"
CF="$(world_git -C "$W1/wt" diff-tree --no-commit-id --name-only -r HEAD)"
# sprint-status.sh asked in process (ss_main, a pass of $SS; INPROC_LOADED is emptied so the pass is credited to $SS, not to the
# loaded story-transition.sh) and as the cli cell stt-check on the same worktree
ck_rc=0; ( INPROC_LOADED=""; cd "$W1/wt" && AI_DLC_PROJECT_ROOT="$W1/wt" inproc_run "$SS" ss_main check-stories --root "$W1/wt" ) > "$W1/ck.out" 2> "$W1/ck.err" || ck_rc=$?
cat "$W1/ck.err" >> "$W1/ck.out"
( cd "$W1/wt" && AI_DLC_PROJECT_ROOT="$W1/wt" FXCELL=stt-check command bash "$SS" check-stories --root "$W1/wt" ) > "$W1/ck.co" 2> "$W1/ck.ce"; echo "$?" > "$W1/ck.crc"
echo "story-transition-worktree:"
[ "$(cat "$W1/stt-sync.rc")" = 0 ] && [ "$(last_line "$W1/stt-sync.out")" = "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='')" ] \
  && ok "t1 --worktree: exit 0, SEAM-C last" || bad "t1 --worktree: exit $(cat "$W1/stt-sync.rc"), last line '$(last_line "$W1/stt-sync.out")'"
[ "$N1" = "$((N0 + 1))" ] && [ "$CF" = "$PLAN" ] \
  && ok "t1 exactly one new commit, touching only the planning view" || bad "t1 commits $N0 -> $N1, files '$CF'"
[ "$(status_of "$W1/wt/$IMPL")" = review ] && [ "$(status_of "$W1/wt/$PLAN")" = review ] && [ -z "$(world_git -C "$W1/wt" status --porcelain)" ] \
  && ok "t1 both views read review and the worktree is clean" || bad "t1 views read '$(status_of "$W1/wt/$IMPL")' / '$(status_of "$W1/wt/$PLAN")'"
[ "$ck_rc" = 0 ] && grep -q 'PASS' "$W1/ck.out" && ok "t1 check-stories passes in the worktree" || bad "t1 check-stories exit $ck_rc: $(head -c 300 "$W1/ck.out")"
grep -q "story $STORY in-progress->review (dev)" "$W1/root/_bmad-output/pipeline-snapshot.md" && ok "t1 the snapshot row is written" || bad "t1 no snapshot row"
cli_same stt-sync "$W1" "$WORK/t1c" "t1 cli-stt-sync (--worktree, exit 0)"
[ "$ck_rc" = "$(cat "$W1/ck.crc")" ] && cmp -s "$W1/ck.out" <(cat "$W1/ck.co" "$W1/ck.ce") && [ -s "$W1/ck.co" ] \
  && ok "t1 cli-stt-check: the program and ss_main agree byte for byte (exit $ck_rc)" || bad "t1 cli-stt-check: the program and ss_main differ (rc ip=$ck_rc cli=$(cat "$W1/ck.crc"))"

# --- t7: a sibling story whose planning row is stale keeps that row byte-identical ---
W7="$WORK/t7"; world t7 in-progress
cp "$W7/wt/$PLAN" "$W7/plan.before"
run_st stt-sibling "$W7" "$STORY" --worktree "$W7/wt"
CF7="$(world_git -C "$W7/wt" diff-tree --no-commit-id --name-only -r HEAD)"
sed -n "/^  $SIB:/,\$p" "$W7/plan.before" > "$W7/sib.before"; sed -n "/^  $SIB:/,\$p" "$W7/wt/$PLAN" > "$W7/sib.after"
[ "$(cat "$W7/stt-sibling.rc")" = 0 ] && [ "$CF7" = "$PLAN" ] && [ "$(status_of "$W7/wt/$PLAN" | sed -n 1p)" = review ] \
  && [ -s "$W7/sib.after" ] && cmp -s "$W7/sib.before" "$W7/sib.after" && grep -q 'status: in-progress' "$W7/sib.after" \
  && ok "t7 the story's row is synced and the sibling's stale planning row is byte-identical" || bad "t7 sibling: rc $(cat "$W7/stt-sibling.rc"), files '$CF7', sibling '$(cat "$W7/sib.after")'"

# --- t8-t10: the id as dispatch-story.sh and the lead spell it, with a 1.10 entry beside 1.1 ---
TENTH=1
W8="$WORK/t8"; world t8
run_st stt-id-sn "$W8" s320-1-1 --worktree "$W8/wt"
CF8="$(world_git -C "$W8/wt" diff-tree --no-commit-id --name-only -r HEAD)"
sed -n "/^  story-320-10:/,\$p" "$W8/wt/$PLAN" > "$W8/ten.after"
[ "$(cat "$W8/stt-id-sn.rc")" = 0 ] && [ "$CF8" = "$PLAN" ] && [ "$(status_of "$W8/wt/$PLAN")" = review ] \
  && grep -q 'status: draft' "$W8/ten.after" && ! grep -q 'status: review' "$W8/ten.after" \
  && ok "t8 s320-1-1 syncs story-320-1 only; the 1.10 row stays draft" || bad "t8 s320-1-1: rc $(cat "$W8/stt-id-sn.rc"), files '$CF8', 1.10 '$(cat "$W8/ten.after")'"
W9="$WORK/t9"; world t9
run_st stt-id-dot "$W9" 1.1 --worktree "$W9/wt"
sed -n "/^  story-320-10:/,\$p" "$W9/wt/$PLAN" > "$W9/ten.after"
[ "$(cat "$W9/stt-id-dot.rc")" = 0 ] && [ "$(status_of "$W9/wt/$PLAN")" = review ] && grep -q 'status: draft' "$W9/ten.after" \
  && ok "t9 1.1 syncs story-320-1 and not 1.10" || bad "t9 1.1: rc $(cat "$W9/stt-id-dot.rc"), 1.10 '$(cat "$W9/ten.after")'"
TENTH=""

# --- t2-t5: the refusals, each one property apart from t1 ---
refuse_arm() { # <id> <arm> <label> <story-id> ; the world is mutated by the caller before this runs
  local id="$1" w="$WORK/$2"
  run_st "$id" "$w" "$4" --worktree "$w/wt"
  if refusal "$id" "$w" "$(cat "$w/h0")" "$w/s0"; then ok "$2 $3: exit 2, no commit, snapshot unchanged, no SEAM-C"; else bad "$2 $3: rc $(cat "$w/$id.rc"): $(head -c 300 "$w/$id.out")"; fi
}
prep() { world "$1"; head_of "$WORK/$1" > "$WORK/$1/h0"; snap_of "$WORK/$1" > "$WORK/$1/s0"; }
prep t2; printf 'edit\n' >> "$WORK/t2/wt/$SFILE"
refuse_arm stt-dirty-story t2 "dirty story file" "$STORY"
prep t3; printf '# edit\n' >> "$WORK/t3/wt/$PLAN"
refuse_arm stt-dirty-view t3 "dirty planning view" "$STORY"
prep t4; : > "$WORK/t4/wt/.git/index.lock"
refuse_arm stt-lock t4 "index.lock present" "$STORY"
prep t5
cp -R "$WORK/t5" "$WORK/t5c"; cli_st stt-noid "$WORK/t5c" "story-320-9" --worktree "$WORK/t5c/wt"
refuse_arm stt-noid t5 "unknown story id" "story-320-9"
cli_same stt-noid "$WORK/t5" "$WORK/t5c" "t5 cli-stt-noid (refusal, exit 2)"
prep t10
refuse_arm stt-id-none t10 "an id matching no entry (s320-1-3)" "s320-1-3"
prep t11
for v in "$IMPL" "$PLAN"; do
  printf '  story-320-6:\n    status: draft\n    file: %s/story-1-6-a.md\n  story-320-7:\n    status: draft\n    file: %s/story-1-6-a-b.md\n' "$SP" "$SP" >> "$WORK/t11/wt/$v"
done
for f in story-1-6-a story-1-6-a-b; do printf -- '---\nstatus: draft\n---\n# Story 1.6\n' > "$WORK/t11/wt/$SP/$f.md"; done
world_commit "$WORK/t11/wt" two-entries-for-1-6 || exit 2
head_of "$WORK/t11" > "$WORK/t11/h0"
refuse_arm stt-id-amb t11 "an id matching two entries (1.6)" "1.6"
grep -qxF "story-transition.sh: story '1.6' matches more than one entry of the implementation view of $(cd "$WORK/t11/wt" && pwd)" "$WORK/t11/stt-id-amb.out" \
  && ok "t11 the ambiguous-id refusal names the id and the worktree" || bad "t11 refusal text: $(head -c 300 "$WORK/t11/stt-id-amb.out")"

# --- t6: no --worktree is today's behaviour ---
W6="$WORK/t6"; world t6; H6="$(head_of "$W6")"
run_st stt-plain "$W6" "$STORY"
[ "$(cat "$W6/stt-plain.rc")" = 0 ] && [ "$(last_line "$W6/stt-plain.out")" = "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='')" ] \
  && grep -q "story $STORY in-progress->review (dev)" "$W6/root/_bmad-output/pipeline-snapshot.md" \
  && [ "$(head_of "$W6")" = "$H6" ] && [ "$(status_of "$W6/wt/$PLAN")" = draft ] \
  && ok "t6 no --worktree: snapshot row, one SEAM-C line, worktree untouched" || bad "t6 no --worktree: rc $(cat "$W6/stt-plain.rc"): $(head -c 300 "$W6/stt-plain.out")"

report_end story-transition-worktree
