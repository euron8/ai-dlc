#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# handoff-run -- assert scripts/ai-dlc/handoff-run.sh, the mechanical arms of steps/handoff.md steps 2-5.
#
# Usage: run.sh
# Exit:  0 = every assertion holds, 1 = a regression, 2 = fixture broken.
#
# Worlds, each a fresh repository with its own bare remote under this fixture's mktemp:
#   W1 commit on a clean tree makes no commit and still prints the push as the next action.
#   W2 commit stages the whole tree except .claude/settings.local.json and .claude/worktrees; the near-misses
#      .claude/settings.json and .claude/worktrees-not/ are committed.
#   W3 commit on a dirty tree (tracked edit, untracked file): exactly one commit, nothing dirty outside the root.
#   W4 finish before the push: exit 1, and nothing touched (marker kept, no driver signal, no pause flag).
#   W5 finish after the push: driver signal, pause flag, marker gone, the resume block printed last.
#      Then the REAL Stop guard (ai-dlc-continue.sh, in process) is asked about that tree with a transcript ending
#      on the resume block: it must allow. Its twin, the same tree one unpushed commit ahead, must block on the
#      push arm with a HANDOFF_GUARD_BLOCK row, so the allow is the guard's and not a guard that never ran.
#   W6 finish --unpublished: a reason outside the three is exit 2, a dirty tree is exit 1 (the commit test runs
#      first, and --unpublished waives only the push test), a committed tree ahead of its upstream is exit 0.
#   W7 blocked reads the pre-push hook's refusal record in the git common dir: no record, one REFUSED for HEAD, a GREEN
#      after HEAD's BLOCKED, or a BLOCKED for another sha is exit 1 touching nothing; a BLOCKED for HEAD or two REFUSED
#      for HEAD sets the pause flag, keeps the marker, no driver signal. finish --unpublished under a BLOCKED line for
#      HEAD is exit 1 naming blocked; the same tree with no record finishes.
#   W8 finish pushed but dirty, W9 finish with no remote and dirty: exit 1, marker kept, no pause flag, no driver signal.
# No assertion reads a clock, a sleep or a count that moves with load.
set -uo pipefail
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR CLAUDE_CODE_STOP_HOOK_BLOCK_CAP
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR GIT_NAMESPACE 2>/dev/null || true
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }

# Both layouts: core/scripts + core/hooks in the distribution, scripts/ai-dlc + .claude/hooks in a consumer.
HR=""; FX_CONT=""
for _c in "$HERE/../../scripts/handoff-run.sh" "$HERE/../../../scripts/ai-dlc/handoff-run.sh"; do
  [ -f "$_c" ] && { HR="$(cd "$(dirname "$_c")" && pwd)/handoff-run.sh"; break; }
done
for _c in "$HERE/../../hooks/ai-dlc-continue.sh" "$HERE/../../../.claude/hooks/ai-dlc-continue.sh"; do
  [ -f "$_c" ] && { FX_CONT="$(cd "$(dirname "$_c")" && pwd)/ai-dlc-continue.sh"; break; }
done
if [ -z "$HR" ]; then echo "SKIP: handoff-run.sh is not installed in either layout"; fx_skip_exit "$HERE"; fi
[ -n "$FX_CONT" ] || { echo "FIXTURE BROKEN: ai-dlc-continue.sh not found in either layout" >&2; exit 2; }

# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a subject with neither its entry line nor the column-0 source guard
# predates the in-process wrap and SKIPs through fx_skip_exit; exactly one half FAILs; an unreadable one is broken.
hr_halves() { # <file> <entry> -> "<def><guard>"
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x)" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
hr_gate() { # <file> <entry> <halves>
  case "$3" in
    11) : ;;
    00) echo "SKIP: $1 predates the in-process wrap"; fx_skip_exit "$HERE" ;;
    *) bad "$1 carries one half of the in-process wrap ($2 line, source guard: $3)"; report_end handoff-run ;;
  esac
}
_h="$(hr_halves "$HR" handoff_run_main)" || exit 2
hr_gate "$HR" handoff_run_main "$_h"
_h="$(hr_halves "$FX_CONT" hkcont_main)" || exit 2
hr_gate "$FX_CONT" hkcont_main "$_h"
# jq is checked after every subject-absent SKIP above, so a consumer without the subject reads SKIP, not broken.
command -v jq >/dev/null 2>&1 || { echo "FIXTURE BROKEN: jq is required (the Stop guard reads its payload with it)" >&2; exit 2; }
echo "HERMETIC-CONSUMED $HR"
inproc_load "$HR" || { echo "FIXTURE BROKEN: sourcing $HR defined nothing" >&2; exit 2; }
export FX_CONT

WORK="$(mktemp -d)" || exit 2
trap 'rm -rf "$WORK"' EXIT
WORK="$(cd "$WORK" && pwd -P)"
T="$WORK/out"; mkdir -p "$T"

# mkworld <name> -> a repository pushed to its own bare remote, with a snapshot under _bmad-output/; path on stdout
mkworld() {
  local w="$WORK/$1"
  world_git init -q --bare "$w.remote.git" || return 1
  world_repo "$w" || return 1
  world_git -C "$w" config user.name fixture && world_git -C "$w" config user.email fixture@invalid \
    && world_git -C "$w" config commit.gpgsign false && world_git -C "$w" config core.hooksPath /dev/null \
    && world_git -C "$w" config maintenance.auto false && world_git -C "$w" config gc.auto 0 \
    && world_git -C "$w" config core.excludesFile /dev/null || return 1
  mkdir -p "$w/_bmad-output" && echo seed > "$w/seed.txt" && printf '# Pipeline Snapshot\n' > "$w/_bmad-output/pipeline-snapshot.md"
  world_commit "$w" base || return 1
  world_git -C "$w" remote add origin "$w.remote.git" && world_git -C "$w" push -q -u origin main 2>/dev/null || return 1
  printf '%s' "$w"
}
marker() { : > "$1/_bmad-output/.handoff-in-progress"; }

# hr <world> <args...> -> $T/hr.{out,err}, RC. The subject runs in process with its root pinned to the world:
# from core/scripts/ its own walk-up would resolve THIS repository.
hr() {
  local w="$1"; shift
  case "$w" in "$WORK"/*) ;; *) echo "FIXTURE BROKEN: refusing to run the subject outside $WORK ($w)" >&2; exit 2 ;; esac
  ( cd "$w" && export AI_DLC_PROJECT_ROOT="$w" CLAUDE_PROJECT_DIR="$w" && inproc_run "$HR" handoff_run_main "$@" ) \
    > "$T/hr.out" 2> "$T/hr.err"
  RC=$?
}
# eqv <cell-id> <world> <args...> -> the in-process answer in $T/hr.* and RC, compared with one FXCELL program start
eqv() {
  local id="$1" w="$2"; shift 2
  hr "$w" "$@"
  cp "$T/hr.out" "$T/$id.ip.out"; cp "$T/hr.err" "$T/$id.ip.err"; echo "$RC" > "$T/$id.ip.rc"
  ( cd "$w" && AI_DLC_PROJECT_ROOT="$w" CLAUDE_PROJECT_DIR="$w" FXCELL="$id" bash "$HR" "$@" ) \
    > "$T/$id.cl.out" 2> "$T/$id.cl.err"
  echo "$?" > "$T/$id.cl.rc"
  cmp -s "$T/$id.ip.out" "$T/$id.cl.out" && cmp -s "$T/$id.ip.err" "$T/$id.cl.err" && cmp -s "$T/$id.ip.rc" "$T/$id.cl.rc"
}
twin() { printf 'in-process rc=%s / program rc=%s err=[%s]' "$(cat "$T/$1.ip.rc")" "$(cat "$T/$1.cl.rc")" "$(cat "$T/$1.cl.err")"; }
dirty_outside() { world_git -C "$1" status --porcelain -- ':/' ':(exclude)_bmad-output'; }
head_of() { world_git -C "$1" rev-parse HEAD; }

echo "handoff-run: $HR"

# --- usage: one program start for the usage outcome ---------------------------------------------------------
W0="$(mkworld w0)" || { echo "FIXTURE BROKEN: world w0 not built" >&2; exit 2; }
if eqv cli-usage "$W0" bogus && [ "$RC" = 2 ] && grep -q '^usage: handoff-run.sh commit' "$T/hr.err"; then
  ok "cli-usage: an unknown subcommand is exit 2 with the usage line, in process and as a program alike"
else bad "cli-usage: $(twin cli-usage)"; fi

# --- W1: commit on a clean tree ---------------------------------------------------------------------------
W1="$(mkworld w1)" || { echo "FIXTURE BROKEN: world w1 not built" >&2; exit 2; }
_b="$(head_of "$W1")"
hr "$W1" commit
if [ "$RC" = 0 ] && [ "$(head_of "$W1")" = "$_b" ] && grep -qxF 'handoff-run: commit: nothing to commit' "$T/hr.out" \
   && grep -qxF 'NEXT: git push -u origin HEAD  (foreground, timeout 600000, nothing chained)' "$T/hr.out"; then
  ok "W1: commit on a clean tree makes no commit, says so, and prints the push as the next action"
else bad "W1: commit on a clean tree (rc=$RC, HEAD moved: $([ "$(head_of "$W1")" = "$_b" ] && echo no || echo yes)): $(cat "$T/hr.out" "$T/hr.err")"; fi

# --- W2: the staging exclusions and their near-misses ------------------------------------------------------
W2="$(mkworld w2)" || { echo "FIXTURE BROKEN: world w2 not built" >&2; exit 2; }
mkdir -p "$W2/.claude/worktrees/agent-x" "$W2/.claude/worktrees-not"
echo '{}' > "$W2/.claude/settings.local.json"; echo '{}' > "$W2/.claude/settings.json"
echo x > "$W2/.claude/worktrees/agent-x/f"; echo y > "$W2/.claude/worktrees-not/f"
# No ignore rule may hide the subject: with one, the exclusion arm below would hold with the exclusion deleted.
for _p in .claude/settings.local.json .claude/worktrees/agent-x/f; do
  world_git -C "$W2" check-ignore -q "$_p"; _ci=$?
  case "$_ci" in
    1) ;;
    0) echo "FIXTURE BROKEN: W2's $_p is ignored, so the staging exclusion is unobservable" >&2; exit 2 ;;
    *) echo "FIXTURE BROKEN: check-ignore exit $_ci on W2's $_p" >&2; exit 2 ;;
  esac
done
hr "$W2" commit
_tree="$(world_git -C "$W2" ls-tree -r --name-only HEAD)"
if [ "$RC" = 0 ] && grep -qxF '.claude/settings.json' <<<"$_tree" && grep -qxF '.claude/worktrees-not/f' <<<"$_tree" \
   && ! grep -qxF '.claude/settings.local.json' <<<"$_tree" && ! grep -q '^\.claude/worktrees/' <<<"$_tree"; then
  ok "W2: commit leaves .claude/settings.local.json and .claude/worktrees/ out of the commit, and commits .claude/settings.json and .claude/worktrees-not/"
else bad "W2: the staging exclusions are wrong (rc=$RC); HEAD carries: $(tr '\n' ' ' <<<"$_tree")"; fi

# W2i: the same two paths present AND gitignored. `git add` exits 1 on its ignored-path advisory when an exclude
# pathspec names such a path; the commit must still be made, with the ordinary file in it and the two paths out.
W2I="$(mkworld w2i)" || { echo "FIXTURE BROKEN: world w2i not built" >&2; exit 2; }
mkdir -p "$W2I/.claude/worktrees/agent-x"
printf '.claude/settings.local.json\n.claude/worktrees/\n' > "$W2I/.gitignore"
echo '{}' > "$W2I/.claude/settings.local.json"; echo x > "$W2I/.claude/worktrees/agent-x/f"; echo edit > "$W2I/ordinary.txt"
{ world_git -C "$W2I" check-ignore -q .claude/settings.local.json && world_git -C "$W2I" check-ignore -q .claude/worktrees/agent-x/f; } \
  || { echo "FIXTURE BROKEN: W2i's excluded paths are not ignored, so the advisory path is not reached" >&2; exit 2; }
_b="$(head_of "$W2I")"
hr "$W2I" commit
_tree="$(world_git -C "$W2I" ls-tree -r --name-only HEAD)"
if [ "$RC" = 0 ] && [ "$(world_git -C "$W2I" rev-list --count "$_b..HEAD")" = 1 ] && grep -qxF 'ordinary.txt' <<<"$_tree" \
   && ! grep -qxF '.claude/settings.local.json' <<<"$_tree" && ! grep -q '^\.claude/worktrees/' <<<"$_tree"; then
  ok "W2i: commit with the excluded paths present and gitignored is exit 0, makes the commit and leaves both paths out"
else bad "W2i: ignored excluded paths (rc=$RC): $(cat "$T/hr.err") / HEAD carries: $(tr '\n' ' ' <<<"$_tree")"; fi

# W2n: .claude/worktrees NOT ignored and holding a repository with no commit. The staging must not walk inside the
# excluded directory (git add exits 1 there: "does not have a commit checked out").
W2N="$(mkworld w2n)" || { echo "FIXTURE BROKEN: world w2n not built" >&2; exit 2; }
mkdir -p "$W2N/.claude/worktrees/n"; echo f > "$W2N/.claude/worktrees/n/f"; echo edit > "$W2N/ordinary.txt"
world_git -C "$W2N/.claude/worktrees/n" init -q || { echo "FIXTURE BROKEN: W2n nested repository not built" >&2; exit 2; }
world_git -C "$W2N" check-ignore -q .claude/worktrees; _ci=$?
[ "$_ci" = 1 ] || { echo "FIXTURE BROKEN: W2n's .claude/worktrees is ignored or check-ignore failed (exit $_ci)" >&2; exit 2; }
_b="$(head_of "$W2N")"
hr "$W2N" commit
_tree="$(world_git -C "$W2N" ls-tree -r --name-only HEAD)"
if [ "$RC" = 0 ] && [ "$(world_git -C "$W2N" rev-list --count "$_b..HEAD")" = 1 ] && grep -qxF 'ordinary.txt' <<<"$_tree" \
   && ! grep -q '^\.claude/worktrees' <<<"$_tree"; then
  ok "W2n: commit with a non-ignored .claude/worktrees holding a commit-less repository is exit 0, makes the commit and leaves the directory out"
else bad "W2n: commit-less repository under .claude/worktrees (rc=$RC): $(cat "$T/hr.err") / HEAD carries: $(tr '\n' ' ' <<<"$_tree")"; fi

# W2l: a genuine git add failure (index.lock held) still refuses, with nothing committed.
W2L="$(mkworld w2l)" || { echo "FIXTURE BROKEN: world w2l not built" >&2; exit 2; }
echo edit > "$W2L/ordinary.txt"; : > "$W2L/.git/index.lock"
_b="$(head_of "$W2L")"
hr "$W2L" commit
if [ "$RC" = 1 ] && grep -qF 'git add failed; nothing was committed' "$T/hr.err" && [ "$(head_of "$W2L")" = "$_b" ]; then
  ok "W2l: a genuine git add failure (index.lock held) is exit 1 naming git add, and commits nothing"
else bad "W2l: index.lock held (rc=$RC): $(cat "$T/hr.out" "$T/hr.err")"; fi

# --- W3: commit on a dirty tree, then W4 and W5 on the same world --------------------------------------------
W3="$(mkworld w3)" || { echo "FIXTURE BROKEN: world w3 not built" >&2; exit 2; }
marker "$W3"; echo edited >> "$W3/seed.txt"; echo left > "$W3/left-behind.md"
[ "$(dirty_outside "$W3" | wc -l | tr -d ' ')" = 2 ] || { echo "FIXTURE BROKEN: W3 does not carry its two dirty paths" >&2; exit 2; }
_b="$(head_of "$W3")"
hr "$W3" commit
if [ "$RC" = 0 ] && [ -z "$(dirty_outside "$W3")" ] && [ "$(world_git -C "$W3" rev-list --count "$_b..HEAD")" = 1 ] \
   && [ "$(world_git -C "$W3" log -1 --format=%s)" = "handoff: in-flight work and finalized snapshot" ]; then
  ok "W3: commit on a tracked edit plus an untracked file makes exactly one commit with the fixed subject and leaves nothing dirty outside _bmad-output/"
else bad "W3: commit on a dirty tree (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / dirty: $(dirty_outside "$W3" | tr '\n' ' ')"; fi

# W4: committed, not pushed. The in-process side of the cli-refuse cell is the assertion's run.
eqv cli-refuse "$W3" finish; _eq=$?
if [ "$RC" = 1 ] && grep -qF 'the push has not landed: HEAD is 1 commit(s) ahead of origin/main' "$T/hr.err" \
   && grep -qF 'handoff-run.sh finish --unpublished <no-remote|offline|protected>' "$T/hr.err" \
   && grep -qF 'handoff-run.sh blocked' "$T/hr.err" && [ -f "$W3/_bmad-output/.handoff-in-progress" ] \
   && [ ! -e "$W3/_bmad-output/.driver/handoff" ] && [ ! -e "$W3/_bmad-output/pipeline-paused.flag" ]; then
  ok "W4: finish before the push is exit 1 naming the three ways on, and touches nothing (marker kept, no driver signal, no pause flag)"
else bad "W4: finish before the push (rc=$RC): $(cat "$T/hr.err") / marker:$([ -f "$W3/_bmad-output/.handoff-in-progress" ] && echo y || echo n) driver:$([ -e "$W3/_bmad-output/.driver/handoff" ] && echo y || echo n) flag:$([ -e "$W3/_bmad-output/pipeline-paused.flag" ] && echo y || echo n)"; fi
if [ "$_eq" = 0 ]; then ok "cli-refuse: the program refuses exactly as the in-process call does (stdout, stderr, exit)"
else bad "cli-refuse: $(twin cli-refuse)"; fi

# W5: pushed.
world_git -C "$W3" push -q 2>/dev/null || { echo "FIXTURE BROKEN: W5 push to the bare remote failed" >&2; exit 2; }
hr "$W3" finish
_last3="$(tail -3 "$T/hr.out")"
if [ "$RC" = 0 ] && [ -f "$W3/_bmad-output/.driver/handoff" ] \
   && ! [ "$W3/_bmad-output/pipeline-snapshot.md" -nt "$W3/_bmad-output/.driver/handoff" ] \
   && [ -f "$W3/_bmad-output/pipeline-paused.flag" ] && [ ! -e "$W3/_bmad-output/.handoff-in-progress" ] \
   && [ "$_last3" = "$(printf '%s\n' '----' '/ai-dlc resume' '----')" ]; then
  ok "W5: finish after the push touches the driver signal (not older than the snapshot), sets the pause flag, clears the marker and ends on the resume block"
else bad "W5: finish after the push (rc=$RC): $(cat "$T/hr.out" "$T/hr.err")"; fi

# The REAL Stop guard on that tree, in process: the shim body is handoff-completion-assertion's.
SESS="sess-handoff-run-0001"
jq -nc --arg u "hand off the sprint" '{message:{role:"user",content:$u}}' > "$T/t.jsonl"
jq -nc --arg a "$(printf 'Snapshot finalized.\n\n```\n----\n/ai-dlc resume\n----\n```\n')" '{message:{role:"assistant",content:$a}}' >> "$T/t.jsonl"
cont_drive() { # <world> -> the guard's stdout in $T/cont.out
  jq -nc --arg t "$T/t.jsonl" --arg s "$SESS" '{transcript_path:$t,session_id:$s}' > "$T/stop.json"
  ( export CLAUDE_PROJECT_DIR="$1"; _p="$FX_CONT"
    _x=" $(compgen -e) "; _x="${_x//$'\n'/ }"
    for _v in $(compgen -v); do
      case "$_x" in *" $_v "*) continue ;; esac
      case "$_v" in
        _x|_v|_p) continue ;;
        BASH|BASH_*|BASHOPTS|BASHPID|COMP_WORDBREAKS|DIRSTACK|EUID|FUNCNAME|GROUPS|HISTCMD|HOSTNAME|HOSTTYPE) continue ;;
        IFS|LINENO|MACHTYPE|OPTERR|OPTIND|OSTYPE|PIPESTATUS|PPID|PS4|PWD|OLDPWD|RANDOM|SECONDS|SHELL|SHELLOPTS) continue ;;
        SHLVL|TERM|UID|_) continue ;;
      esac
      unset "$_v" 2>/dev/null
    done
    for _f in $(compgen -A function); do [ "$_f" = fx_inproc ] || unset -f "$_f"; done
    unset _f _x _v
    OPTIND=1; set +eufx +o pipefail; hash -r
    fx_inproc "$_p"; unset -f fx_inproc; . "$_p" && hkcont_main
  ) < "$T/stop.json" > "$T/cont.out" 2>/dev/null
}
GLOG="$W3/_bmad-output/pipeline-continuation-log.md"
echo "HERMETIC-CONSUMED $FX_CONT"
cont_drive "$W3"
if ! jq -e '.decision=="block"' "$T/cont.out" >/dev/null 2>&1 && ! grep -qF 'HANDOFF_GUARD_BLOCK' "$GLOG" 2>/dev/null; then
  ok "guard: the real Stop guard allows the stop on the tree finish left, with the resume block as the last text"
else bad "guard: the Stop guard blocked the tree finish left: $(jq -r '.reason // empty' "$T/cont.out" 2>/dev/null | cut -c1-300)"; fi
# The allow wrote the completion stamp for THIS session: a presence-shaped line, not merely a file.
if grep -qxF "session: $SESS" "$W3/_bmad-output/.handoff-complete" 2>/dev/null; then
  ok "guard: the allow stamps .handoff-complete with the session line 'session: $SESS'"
else bad "guard: .handoff-complete lacks the line 'session: $SESS': $(cat "$W3/_bmad-output/.handoff-complete" 2>/dev/null | head -3 | tr '\n' '|')"; fi
# The twin: the same tree, the hook's own state cleared, one commit ahead of its upstream.
rm -f "$GLOG" "$W3/_bmad-output/handoff-guard-state.txt" "$W3/_bmad-output/.handoff-guard-armed" "$W3/_bmad-output/.handoff-complete"
echo ahead > "$W3/ahead.txt"; world_commit "$W3" ahead >/dev/null || { echo "FIXTURE BROKEN: twin commit failed" >&2; exit 2; }
cont_drive "$W3"
if jq -e '.decision=="block"' "$T/cont.out" >/dev/null 2>&1 \
   && grep -qF "step 3's push has NOT landed" <<<"$(jq -r '.reason' "$T/cont.out")" && grep -qF -- '-- HANDOFF_GUARD_BLOCK (' "$GLOG" 2>/dev/null; then
  ok "guard twin: the same tree one unpushed commit ahead blocks on the push arm with a HANDOFF_GUARD_BLOCK row"
else bad "guard twin: the unpushed tree did not block on the push arm: $(cut -c1-300 "$T/cont.out")"; fi

# --- W6: finish --unpublished ------------------------------------------------------------------------------
W6="$(mkworld w6)" || { echo "FIXTURE BROKEN: world w6 not built" >&2; exit 2; }
marker "$W6"; echo work > "$W6/work.txt"
hr "$W6" finish --unpublished flaky
if [ "$RC" = 2 ] && grep -qF "'flaky' is none of them" "$T/hr.err" && [ ! -e "$W6/_bmad-output/pipeline-paused.flag" ]; then
  ok "W6: --unpublished with a reason outside no-remote, offline, protected is exit 2 and touches nothing"
else bad "W6: a bad --unpublished reason (rc=$RC): $(cat "$T/hr.err")"; fi
world_git -C "$W6" commit -q --allow-empty -m ahead || { echo "FIXTURE BROKEN: W6 commit failed" >&2; exit 2; }
hr "$W6" finish --unpublished offline
if [ "$RC" = 1 ] && grep -qF 'work.txt' "$T/hr.err" && [ ! -e "$W6/_bmad-output/pipeline-paused.flag" ] \
   && [ -f "$W6/_bmad-output/.handoff-in-progress" ]; then
  ok "W6: --unpublished offline over a dirty tree is exit 1 naming the dirty path, and touches nothing"
else bad "W6: --unpublished offline over a dirty tree (rc=$RC): $(cat "$T/hr.err")"; fi
world_commit "$W6" work >/dev/null || { echo "FIXTURE BROKEN: W6 commit failed" >&2; exit 2; }
hr "$W6" finish --unpublished offline
if [ "$RC" = 0 ] && grep -qF '(offline)' "$T/hr.out" && [ -f "$W6/_bmad-output/pipeline-paused.flag" ] \
   && [ -f "$W6/_bmad-output/.driver/handoff" ] && [ ! -e "$W6/_bmad-output/.handoff-in-progress" ]; then
  ok "W6: --unpublished offline with step 2 landed and the branch ahead is exit 0, names the reason and finishes"
else bad "W6: --unpublished offline with step 2 landed (rc=$RC): $(cat "$T/hr.out" "$T/hr.err")"; fi

# --- W7: blocked reads the pre-push hook's refusal record; the in-process side of cli-blocked is W7b's run -----
# One world, built once: the record parser installed where a consumer holds it (.claude/hooks/, committed, so the tree
# stays clean), pushed, then one commit ahead with the entry marker up. Each state is a copy with its own record,
# seeded in the world's git common dir as the hook writes it (`<epoch> <GREEN|BLOCKED|REFUSED> <sha>`, write order).
# Every seed carries a line for a sha that is NOT HEAD (the pushed base), so a reader that ignores the sha is seen.
PRR="$(dirname "$FX_CONT")/ai-dlc-prepush-refusal.sh"
[ -f "$PRR" ] || { echo "FIXTURE BROKEN: ai-dlc-prepush-refusal.sh not found beside $FX_CONT" >&2; exit 2; }
echo "handoff-run: refusal-record parser $PRR"
W7="$(mkworld w7)" || { echo "FIXTURE BROKEN: world w7 not built" >&2; exit 2; }
{ mkdir -p "$W7/.claude/hooks" && cp "$PRR" "$W7/.claude/hooks/ai-dlc-prepush-refusal.sh" && world_commit "$W7" parser >/dev/null \
  && world_git -C "$W7" push -q 2>/dev/null; } || { echo "FIXTURE BROKEN: W7 parser not committed and pushed" >&2; exit 2; }
W7B="$(head_of "$W7")"
echo ahead > "$W7/ahead.txt"; world_commit "$W7" ahead >/dev/null || { echo "FIXTURE BROKEN: W7 ahead commit failed" >&2; exit 2; }
marker "$W7"; W7H="$(head_of "$W7")"
{ [ "$W7B" != "$W7H" ] && [ "$(world_git -C "$W7" rev-parse --git-common-dir)" = .git ] && [ -z "$(dirty_outside "$W7")" ] \
  && [ "$(world_git -C "$W7" rev-list --count '@{u}..HEAD')" = 1 ]; } \
  || { echo "FIXTURE BROKEN: W7 is not clean, one commit ahead, with its common dir at .git" >&2; exit 2; }
w7() { # <state> <record line>... -> a copy of W7 at $WORK/w7-<state> carrying exactly those record lines (none: no file)
  local w="$WORK/w7-$1"; shift
  cp -R "$W7" "$w" || { echo "FIXTURE BROKEN: W7 copy $w failed" >&2; exit 2; }
  [ "$#" -eq 0 ] || printf '%s\n' "$@" > "$w/.git/ai-dlc-prepush-refusals"
}
untouched() { [ -f "$1/_bmad-output/.handoff-in-progress" ] && [ ! -e "$1/_bmad-output/pipeline-paused.flag" ] && [ ! -e "$1/_bmad-output/.driver/handoff" ]; }
state() { printf 'marker:%s flag:%s driver:%s' "$([ -f "$1/_bmad-output/.handoff-in-progress" ] && echo y || echo n)" \
  "$([ -e "$1/_bmad-output/pipeline-paused.flag" ] && echo y || echo n)" "$([ -e "$1/_bmad-output/.driver/handoff" ] && echo y || echo n)"; }
w7 none
w7 blk "1764900000 GREEN $W7B" "1764900100 BLOCKED $W7H" "1764900200 GREEN $W7B"
w7 r1 "1764900000 REFUSED $W7B" "1764900100 REFUSED $W7H"
w7 r2 "1764900000 REFUSED $W7H" "1764900100 GREEN $W7B" "1764900200 REFUSED $W7H"
w7 gab "1764900000 BLOCKED $W7H" "1764900100 GREEN $W7H"
w7 oth "1764900000 BLOCKED $W7B"
w7 fin "1764900000 GREEN $W7B" "1764900100 BLOCKED $W7H"
# The parser's two root shapes: under core/hooks/ (the distribution's), and absent from both (exit 3).
w7 core "1764900000 GREEN $W7B" "1764900100 BLOCKED $W7H"
{ mkdir -p "$WORK/w7-core/core/hooks" && mv "$WORK/w7-core/.claude/hooks/ai-dlc-prepush-refusal.sh" "$WORK/w7-core/core/hooks/"; } \
  || { echo "FIXTURE BROKEN: W7 core-layout parser not moved" >&2; exit 2; }
w7 nolib "1764900000 GREEN $W7B" "1764900100 BLOCKED $W7H"
rm -f "$WORK/w7-nolib/.claude/hooks/ai-dlc-prepush-refusal.sh"

# W7a: no record at all -> refused, nothing touched, the remedy names a re-push and finish --unpublished.
hr "$WORK/w7-none" blocked
if [ "$RC" = 1 ] && grep -qF 'the pre-push hook did not refuse HEAD (its record has no line for it)' "$T/hr.err" \
   && grep -qF 'finish --unpublished <no-remote|offline|protected>' "$T/hr.err" && untouched "$WORK/w7-none"; then
  ok "W7a: blocked with no refusal record is exit 1 naming the re-push and finish --unpublished, and touches nothing"
else bad "W7a: blocked with no record (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-none")"; fi

# W7b: the newest line for HEAD is BLOCKED (a GREEN for another sha after it) -> the pause flag, the report.
eqv cli-blocked "$WORK/w7-blk" blocked; _eq=$?
if [ "$RC" = 0 ] && grep -qF 'REPORT to the operator in ONE line' "$T/hr.out" && [ -f "$WORK/w7-blk/_bmad-output/pipeline-paused.flag" ] \
   && [ -f "$WORK/w7-blk/_bmad-output/.handoff-in-progress" ] && [ ! -e "$WORK/w7-blk/_bmad-output/.driver/handoff" ]; then
  ok "W7b: blocked over a BLOCKED line for HEAD sets the pause flag, keeps the marker, leaves the driver signal untouched and prints the operator report"
else bad "W7b: blocked over a BLOCKED line for HEAD (rc=$RC): $(cat "$T/hr.out" "$T/hr.err")"; fi
if [ "$_eq" = 0 ]; then ok "cli-blocked: the program answers exactly as the in-process call does (stdout, stderr, exit)"
else bad "cli-blocked: $(twin cli-blocked)"; fi

# W7c: one REFUSED for HEAD (another sha's REFUSED before it) -> refused, push once more.
hr "$WORK/w7-r1" blocked
if [ "$RC" = 1 ] && grep -qF 'the pre-push hook refused HEAD once (REFUSED)' "$T/hr.err" && grep -qF 'Push once more' "$T/hr.err" \
   && untouched "$WORK/w7-r1"; then
  ok "W7c: blocked over one REFUSED for HEAD (another sha's REFUSED beside it) is exit 1 naming one more push, and touches nothing"
else bad "W7c: blocked over one REFUSED for HEAD (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-r1")"; fi

# W7d: two REFUSED for HEAD, another sha's GREEN between them -> the pause flag.
hr "$WORK/w7-r2" blocked
if [ "$RC" = 0 ] && grep -qF 'blocked: pause flag set' "$T/hr.out" && [ -f "$WORK/w7-r2/_bmad-output/pipeline-paused.flag" ] \
   && [ -f "$WORK/w7-r2/_bmad-output/.handoff-in-progress" ] && [ ! -e "$WORK/w7-r2/_bmad-output/.driver/handoff" ]; then
  ok "W7d: blocked over two REFUSED for HEAD (another sha's GREEN between them) sets the pause flag and keeps the marker"
else bad "W7d: blocked over two REFUSED for HEAD (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-r2")"; fi

# W7e: GREEN for HEAD after its BLOCKED -> the refusal is cancelled.
hr "$WORK/w7-gab" blocked
if [ "$RC" = 1 ] && grep -qF 'its record has a newest GREEN line for it' "$T/hr.err" && untouched "$WORK/w7-gab"; then
  ok "W7e: blocked where a GREEN for HEAD follows its BLOCKED is exit 1 (the refusal is cancelled), and touches nothing"
else bad "W7e: GREEN after BLOCKED (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-gab")"; fi

# W7f: BLOCKED for another sha only -> not this commit's refusal.
hr "$WORK/w7-oth" blocked
if [ "$RC" = 1 ] && grep -qF 'its record has no line for it' "$T/hr.err" && untouched "$WORK/w7-oth"; then
  ok "W7f: blocked where the only BLOCKED line names another sha is exit 1, and touches nothing"
else bad "W7f: BLOCKED for another sha (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-oth")"; fi

# W7h: the parser found under core/hooks/ when .claude/hooks/ has none -> a BLOCKED line for HEAD still pauses.
hr "$WORK/w7-core" blocked
if [ "$RC" = 0 ] && grep -qF 'blocked: pause flag set' "$T/hr.out" && [ -f "$WORK/w7-core/_bmad-output/pipeline-paused.flag" ]; then
  ok "W7h: blocked finds the parser under core/hooks/ (none under .claude/hooks/) and pauses over a BLOCKED line for HEAD"
else bad "W7h: parser under core/hooks/ (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-core")"; fi
# W7i: no parser in either place -> exit 3 naming it, nothing touched, though the record says BLOCKED for HEAD.
hr "$WORK/w7-nolib" blocked
if [ "$RC" = 3 ] && grep -qF 'ai-dlc-prepush-refusal.sh is missing or unreadable' "$T/hr.err" && untouched "$WORK/w7-nolib"; then
  ok "W7i: blocked with no parser under .claude/hooks/ or core/hooks/ is exit 3 naming ai-dlc-prepush-refusal.sh, and touches nothing"
else bad "W7i: no parser (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-nolib")"; fi

# W7g: finish --unpublished offline under a BLOCKED line for HEAD -> refused, naming blocked; its twin, the same
# committed, ahead tree with no record (W7a's, untouched), finishes.
hr "$WORK/w7-fin" finish --unpublished offline
if [ "$RC" = 1 ] && grep -qF 'but the pre-push hook refused this commit (its record reads BLOCKED for HEAD)' "$T/hr.err" \
   && grep -qF 'Run handoff-run.sh blocked' "$T/hr.err" && untouched "$WORK/w7-fin"; then
  ok "W7g: finish --unpublished offline while the record says the hook refused HEAD is exit 1 naming blocked, and touches nothing"
else bad "W7g: finish --unpublished under a BLOCKED record (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / $(state "$WORK/w7-fin")"; fi
hr "$WORK/w7-none" finish --unpublished offline
if [ "$RC" = 0 ] && grep -qF '(offline)' "$T/hr.out" && [ -f "$WORK/w7-none/_bmad-output/.driver/handoff" ] \
   && [ ! -e "$WORK/w7-none/_bmad-output/.handoff-in-progress" ]; then
  ok "W7g twin: the same tree with no refusal record finishes under --unpublished offline"
else bad "W7g twin: finish --unpublished offline with no record (rc=$RC): $(cat "$T/hr.out" "$T/hr.err")"; fi

# --- W8 and W9: finish on a dirty tree whose push arm is met, copies of W0 (clean, pushed, untouched by bogus) ----
# W8 pushed but dirty; W9 the same with no remote. Each must refuse on the commit arm and touch nothing, or the
# marker -- the Stop guard's only arming key in a lead-started handoff -- is cleared over a tree the guard blocks.
cp -R "$W0" "$WORK/w8" && cp -R "$W0" "$WORK/w9" || { echo "FIXTURE BROKEN: W8/W9 not copied from W0" >&2; exit 2; }
W8="$WORK/w8"; W9="$WORK/w9"
world_git -C "$W9" remote remove origin || { echo "FIXTURE BROKEN: W9 remote not removed" >&2; exit 2; }
for _w in "$W8" "$W9"; do marker "$_w"; echo left > "$_w/left-behind.md"; done
[ -z "$(world_git -C "$W9" remote)" ] && [ "$(world_git -C "$W8" rev-list --count '@{u}..HEAD')" = 0 ] \
  || { echo "FIXTURE BROKEN: W8 is not pushed or W9 still has a remote" >&2; exit 2; }
for _n in 8 9; do
  eval "_w=\$W$_n"
  hr "$_w" finish
  if [ "$RC" = 1 ] && grep -qF 'left-behind.md' "$T/hr.err" && grep -qF 'Run handoff-run.sh commit' "$T/hr.err" \
     && [ -f "$_w/_bmad-output/.handoff-in-progress" ] && [ ! -e "$_w/_bmad-output/pipeline-paused.flag" ] \
     && [ ! -e "$_w/_bmad-output/.driver/handoff" ]; then
    ok "W$_n: finish on a dirty tree whose push arm is met ($([ "$_n" = 8 ] && echo pushed || echo no remote)) is exit 1 naming the path and handoff-run.sh commit, and touches nothing"
  else bad "W$_n: finish on a dirty tree (rc=$RC): $(cat "$T/hr.out" "$T/hr.err") / marker:$([ -f "$_w/_bmad-output/.handoff-in-progress" ] && echo y || echo n) flag:$([ -e "$_w/_bmad-output/pipeline-paused.flag" ] && echo y || echo n) driver:$([ -e "$_w/_bmad-output/.driver/handoff" ] && echo y || echo n)"; fi
done

if [ "$(cat "$T/cli-usage.cl.rc")$(cat "$T/cli-refuse.cl.rc")$(cat "$T/cli-blocked.cl.rc")" = "210" ]; then
  ok "cli cells discriminate: usage, refusal and blocked over a BLOCKED record for HEAD exit 2, 1 and 0"
else bad "cli cells do not discriminate: $(cat "$T/cli-usage.cl.rc") $(cat "$T/cli-refuse.cl.rc") $(cat "$T/cli-blocked.cl.rc")"; fi

report_end handoff-run
