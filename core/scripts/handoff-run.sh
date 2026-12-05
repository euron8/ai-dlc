#!/usr/bin/env bash
# handoff-run.sh -- the mechanical arms of steps/handoff.md steps 2-5, around the lead's own push.
#
# Usage:
#   handoff-run.sh commit
#   handoff-run.sh finish [--unpublished no-remote|offline|protected]
#   handoff-run.sh blocked
#
#   commit    Stages the whole worktree, the pipeline root included (`git add -A -- ':/'`, with an
#             `:(exclude)` for `.claude/settings.local.json` and `.claude/worktrees` each that is not gitignored), then
#             `git reset`s those two paths so neither is ever committed (a tracked one keeps its HEAD state), and makes ONE commit with the fixed subject
#             `handoff: in-flight work and finalized snapshot` when anything is staged. Pre-commit hooks run;
#             there is no `--no-verify`. A clean tree makes no commit. Then asserts the Stop guard's commit arm
#             (ai-dlc-continue.sh COMMIT_OK): the porcelain outside the pipeline root and those two paths is
#             empty. Prints the push as the next action.
#   finish    First asserts the Stop guard's commit arm, on every path: a dirty tree refuses and touches
#             nothing. Then asserts the push arm (ai-dlc-continue.sh PUSH_OK): no remote, or an upstream with
#             `@{u}..HEAD` at 0. Unmet, it refuses unless `--unpublished <reason>` names one of the three
#             environmental causes; `--unpublished` waives only the push test. Then, in this order:
#             `.driver/handoff` is touched, the pause flag is touched, the entry marker is removed. Prints the
#             resume block the final text ends with.
#             `--unpublished` refuses while the pre-push hook's refusal record says it refused HEAD: a hook refusal
#             is not environmental, and `blocked` is its path.
#   blocked   Run after a push that exited non-zero. Reads the pre-push hook's refusal record
#             (`<git common dir>/ai-dlc-prepush-refusals`, parsed by ai-dlc-prepush-refusal.sh under
#             `<root>/.claude/hooks/` or `<root>/core/hooks/`). When the newest line for HEAD is BLOCKED, or the
#             newest two are REFUSED, it touches the pause flag, leaves the entry marker and `.driver/handoff` alone,
#             and prints the one-line operator report. Otherwise it refuses and touches nothing: one REFUSED -> push
#             once more; a newest GREEN or no line for HEAD -> the hook did not refuse this commit, so re-push or
#             `finish --unpublished <no-remote|offline|protected>`. An unreadable record or helper exits 3.
#
# THE PUSH IS NOT HERE. It stays the lead's own `git push -u origin HEAD`: ai-dlc-advisor-gate.sh kinds a lead
# Bash `git push` as a push (Rule 32 touchpoint I) and denies `--no-verify` on it; a push inside this script is
# not kinded. The resume block is the lead's final text: the Stop guard reads it from the transcript.
#
# Root: AI_DLC_PROJECT_ROOT, else walk up from this script, else CLAUDE_PROJECT_DIR, else walk up from cwd (I75:
# CLAUDE_PROJECT_DIR never outranks the install path). Every git call runs from that root, and the pipeline root
# is `<root>/_bmad-output`.
#
# Exit: 0 done; 1 refused, the remedy printed; 2 usage; 3 environment (no git, no work tree, no root, a write
# that failed).

hr_say() { printf 'handoff-run: %s\n' "$*"; }
hr_refuse() { printf 'handoff-run: REFUSED: %s\n' "$*" >&2; }

hr_git_ready() { # -> 0 when git runs and the root is a work tree
  command -v git >/dev/null 2>&1 || { hr_refuse "git is not on PATH; nothing was done."; return 3; }
  git -C "$HR_PROJ" rev-parse --is-inside-work-tree >/dev/null 2>&1 \
    || { hr_refuse "$HR_PROJ is not a git work tree; nothing was done."; return 3; }
  return 0
}

# The Stop guard's commit arm, with its three exclusions, read from the project dir as the guard reads it.
hr_dirty() { # -> the offending porcelain on stdout; 3 when the status is unreadable
  git -C "$HR_PROJ" status --porcelain -- ':/' ":(exclude)${HR_LOG##*/}" \
    ':(exclude).claude/settings.local.json' \
    ':(exclude).claude/worktrees' 2>/dev/null || return 3
}

# The Stop guard's push arm: no remote, or an upstream that HEAD is 0 commits ahead of.
hr_push_ok() { # -> 0 met; 1 not met, the reason in HR_PUSH_WHY
  local up ahead
  HR_PUSH_WHY=""
  [ -n "$(git -C "$HR_PROJ" remote 2>/dev/null)" ] || return 0
  if ! up="$(git -C "$HR_PROJ" rev-parse --abbrev-ref '@{u}' 2>/dev/null)" || [ -z "$up" ]; then
    HR_PUSH_WHY="a remote exists and the branch has no upstream (never pushed)"; return 1
  fi
  ahead="$(git -C "$HR_PROJ" rev-list --count '@{u}..HEAD' 2>/dev/null)"
  case "$ahead" in
    ''|*[!0-9]*|0) return 0 ;;
    *) HR_PUSH_WHY="HEAD is $ahead commit(s) ahead of $up"; return 1 ;;
  esac
}

# The pre-push hook's refusal record, read through the one parser both readers share. -> 0 refused; 1 not refused;
# 3 the helper or the record is unreadable (HR_REF_WHY names which). HR_REF_STATE carries the parser's state.
hr_refused() {
  local lib="" c
  HR_REF_STATE=""; HR_REF_WHY=""
  for c in "$HR_PROJ/.claude/hooks/ai-dlc-prepush-refusal.sh" "$HR_PROJ/core/hooks/ai-dlc-prepush-refusal.sh"; do
    [ -f "$c" ] && { lib="$c"; break; }
  done
  if [ -z "$lib" ] || ! [ -r "$lib" ] || ! . "$lib" 2>/dev/null || ! declare -F ai_dlc_prepush_refused >/dev/null; then
    HR_REF_WHY="the refusal-record parser ai-dlc-prepush-refusal.sh is missing or unreadable under $HR_PROJ/.claude/hooks/ and $HR_PROJ/core/hooks/"
    return 3
  fi
  ai_dlc_prepush_refused "$HR_PROJ"; c=$?
  HR_REF_STATE="${AI_DLC_PREPUSH_STATE:-}"
  case "$c" in
    0) return 0 ;;
    1) return 1 ;;
  esac
  HR_REF_WHY="the pre-push refusal record ${AI_DLC_PREPUSH_RECORD:-under the git common dir} or HEAD is unreadable"
  return 3
}

hr_commit() {
  local dirty x
  hr_git_ready || return $?
  # An `:(exclude)` pathspec naming a gitignored path makes `git add` exit 1 on its ignored-path advisory, so a path
  # carries its exclude only when `git check-ignore -q` says it is NOT ignored (rc 1; `git add -A` never adds an
  # untracked ignored path, and a non-ignored `.claude/worktrees` stays unwalked). Any other rc refuses. Then both
  # paths are reset, so neither is ever committed: a tracked one is committed at its HEAD state.
  set -- ':/'
  for x in .claude/settings.local.json .claude/worktrees; do
    git -C "$HR_PROJ" check-ignore -q -- "$x"
    case "$?" in
      0) ;;
      1) set -- "$@" ":(exclude)$x" ;;
      *) hr_refuse "git check-ignore failed on $x; nothing was committed."; return 3 ;;
    esac
  done
  git -C "$HR_PROJ" add -A -- "$@" \
    || { hr_refuse "git add failed; nothing was committed. Fix the cause and re-run handoff-run.sh commit."; return 1; }
  git -C "$HR_PROJ" reset -q -- .claude/settings.local.json .claude/worktrees \
    || { hr_refuse "git reset of .claude/settings.local.json and .claude/worktrees failed; nothing was committed. Fix the cause and re-run handoff-run.sh commit."; return 1; }
  if git -C "$HR_PROJ" diff --cached --quiet; then
    hr_say "commit: nothing to commit"
  else
    git -C "$HR_PROJ" commit -q -m "handoff: in-flight work and finalized snapshot" \
      || { hr_refuse "git commit failed (a pre-commit hook may have refused it). Fix what it names and re-run handoff-run.sh commit; never --no-verify."; return 1; }
    hr_say "commit: $(git -C "$HR_PROJ" rev-parse --short HEAD) handoff: in-flight work and finalized snapshot"
  fi
  dirty="$(hr_dirty)"; x=$?
  [ "$x" -eq 0 ] || { hr_refuse "git status is unreadable in $HR_PROJ; step 2 cannot be asserted."; return 3; }
  if [ -n "$dirty" ]; then
    hr_refuse "the tree is still dirty outside the pipeline root after the commit; the Stop guard blocks on these paths:"
    printf '%s\n' "$dirty" >&2
    return 1
  fi
  echo "NEXT: git push -u origin HEAD  (foreground, timeout 600000, nothing chained)"
  return 0
}

hr_finish() {
  local reason="" dirty x
  case "$#" in
    0) ;;
    2) [ "$1" = "--unpublished" ] || { hr_refuse "usage: handoff-run.sh finish [--unpublished no-remote|offline|protected]"; return 2; }
       case "$2" in
         no-remote|offline|protected) reason="$2" ;;
         *) hr_refuse "--unpublished takes no-remote, offline or protected, the three environmental causes; '$2' is none of them. A branch that cannot be published is not one."; return 2 ;;
       esac ;;
    *) hr_refuse "usage: handoff-run.sh finish [--unpublished no-remote|offline|protected]"; return 2 ;;
  esac
  # `no-remote` is kept for one case: hr_push_ok passes outright when NO remote is configured, so there the waiver
  # is a no-op on the test and only names the cause in the final-text line. It is the right waiver where the test
  # would refuse: a remote is configured (so a missing upstream or an unpushed commit refuses) but is not a
  # publish target for this checkout. Removing it would change the CLI usage strings, handoff.md and _gate-procedures.md.
  hr_git_ready || return $?
  dirty="$(hr_dirty)"; x=$?
  [ "$x" -eq 0 ] || { hr_refuse "git status is unreadable in $HR_PROJ; step 2 cannot be asserted. Nothing was touched."; return 3; }
  if [ -n "$dirty" ]; then
    hr_refuse "the tree is dirty outside the pipeline root, and the Stop guard blocks on these paths. Run handoff-run.sh commit (then the push) first. Nothing was touched. Paths:"
    printf '%s\n' "$dirty" >&2
    return 1
  fi
  if ! hr_push_ok; then
    # A HOOK REFUSAL IS NOT ENVIRONMENTAL. While the record says the pre-push hook refused HEAD, the waiver is refused
    # and `blocked` is named. An unreadable record or helper leaves the waiver as it was.
    if [ -n "$reason" ] && hr_refused; then
      hr_refuse "--unpublished $reason names an environmental cause, but the pre-push hook refused this commit (its record reads $HR_REF_STATE for HEAD). Nothing was touched. Run handoff-run.sh blocked."
      return 1
    fi
    if [ -z "$reason" ]; then
      hr_refuse "the push has not landed: $HR_PUSH_WHY. Nothing was touched. Take exactly one:"
      echo "  - re-run the push: git push -u origin HEAD  (foreground, timeout 600000), then handoff-run.sh finish" >&2
      echo "  - the push failed for no remote configured, offline, or a protected branch, and for nothing else:" >&2
      echo "    handoff-run.sh finish --unpublished <no-remote|offline|protected>" >&2
      echo "  - the push exited non-zero: handoff-run.sh blocked (it reads the pre-push hook's refusal record)" >&2
      return 1
    fi
  fi
  { mkdir -p "$HR_LOG/.driver" && touch "$HR_LOG/.driver/handoff"; } \
    || { hr_refuse "could not touch $HR_LOG/.driver/handoff."; return 3; }
  touch "$HR_LOG/pipeline-paused.flag" || { hr_refuse "could not touch $HR_LOG/pipeline-paused.flag."; return 3; }
  rm -f "$HR_LOG/.handoff-in-progress" || { hr_refuse "could not remove $HR_LOG/.handoff-in-progress."; return 3; }
  hr_say "finish: driver signal touched, pause flag set, entry marker cleared."
  if [ -n "$reason" ]; then
    hr_say "finish: the push did not land ($reason). Name that in one line of the final text, before the block (in an auto-handoff, in the distinguishing auto-handoff line)."
  fi
  echo "END THIS TURN with this block as the end of your final text, and nothing after it. In an auto-handoff the distinguishing auto-handoff line goes before it:"
  printf '%s\n' "----" "/ai-dlc resume" "----"
  return 0
}

hr_blocked() {
  local x
  [ "$#" -eq 0 ] || { hr_refuse "usage: handoff-run.sh blocked"; return 2; }
  hr_git_ready || return $?
  hr_refused; x=$?
  case "$x" in
    0) ;;
    3) hr_refuse "$HR_REF_WHY; nothing was touched."; return 3 ;;
    *) case "$HR_REF_STATE" in
         REFUSED1) hr_refuse "the pre-push hook refused HEAD once (REFUSED): a unit made no progress and was killed. Nothing was touched. Push once more: git push -u origin HEAD  (foreground, timeout 600000); if it exits non-zero, run handoff-run.sh blocked again." ;;
         *) hr_refuse "the pre-push hook did not refuse HEAD (its record has $([ "$HR_REF_STATE" = GREEN ] && echo 'a newest GREEN line' || echo 'no line') for it), so the push failed for another reason. Nothing was touched. Re-push: git push -u origin HEAD  (foreground, timeout 600000); or, for no remote configured, offline, or a protected branch, and for nothing else: handoff-run.sh finish --unpublished <no-remote|offline|protected>." ;;
       esac
       return 1 ;;
  esac
  { mkdir -p "$HR_LOG" && touch "$HR_LOG/pipeline-paused.flag"; } \
    || { hr_refuse "could not touch $HR_LOG/pipeline-paused.flag."; return 3; }
  hr_say "blocked: pause flag set; the entry marker stays and .driver/handoff is untouched, so steps 4 and 5 stay undone for the next session."
  echo "REPORT to the operator in ONE line, then stop: \"Handoff push refused by the pre-push hook at <failing gate slot>; work is committed locally, not pushed; steps 4 and 5 are left undone.\""
  return 0
}

handoff_run_main() {
set -u

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of `..` hops:
# this runs from <root>/core/scripts/ and from a consumer's <root>/scripts/ai-dlc/. Inline on
# purpose, as in every script that needs it -- locating a shared lib is the same unsolved problem.
ai_dlc_resolve_root() {
  local d="$1"
  while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
    if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then
      printf '%s\n' "$d"; return 0
    fi
    d="$(dirname "$d")"
  done
  return 1
}
AI_DLC_SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
AI_DLC_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$AI_DLC_SELF_DIR" || true)"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$AI_DLC_ROOT" ] || AI_DLC_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
[ -n "$AI_DLC_ROOT" ] || {
  echo "handoff-run: REFUSED: cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root. Nothing was done." >&2
  exit 3
}
# --- end AI_DLC_ROOT --------------------------------------------------------
HR_PROJ="$AI_DLC_ROOT"
HR_LOG="$HR_PROJ/_bmad-output"

local sub="${1:-}"
[ "$#" -eq 0 ] || shift
case "$sub" in
  commit) [ "$#" -eq 0 ] || { hr_refuse "usage: handoff-run.sh commit"; exit 2; }; hr_commit; exit $? ;;
  finish) hr_finish "$@"; exit $? ;;
  blocked) hr_blocked "$@"; exit $? ;;
  *) echo "usage: handoff-run.sh commit | finish [--unpublished no-remote|offline|protected] | blocked" >&2
     echo "  nothing was done in $HR_PROJ" >&2; exit 2 ;;
esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
handoff_run_main "$@"
