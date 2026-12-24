#!/usr/bin/env bash
# handoff-run.sh -- the mechanical arms of steps/handoff.md steps 2-5, around the lead's own push, and the pause-flag clear.
#
# Usage:
#   handoff-run.sh commit
#   handoff-run.sh finish [--unpublished no-remote|offline|protected]
#   handoff-run.sh blocked
#   handoff-run.sh clear-pause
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
#             and prints the one-line operator report. The one exception is the artifact-path gate: when the newest
#             line is BLOCKED, the tree is clean outside the pipeline root (whose changes it first commits under
#             `commit`'s subject), `<root>/scripts/ai-dlc/validate-artifact-paths.sh --root <root>` exits 1 and
#             `migrate-artifact-paths.sh --root <root>` (dry run, exit 0) plans exactly the validator's
#             blocking count, it applies that gate's own printed remedy (`--apply`, then the validator again). Both
#             exit 0: no pause flag, exit 1 naming `commit` and one more push. Either fails: the tree is restored to
#             HEAD and it pauses as above. Leg output goes to `<git common dir>/ai-dlc-handoff-remedy.log`; the
#             marker `<git common dir>/ai-dlc-handoff-remedy` (the sha the record names) lives across the
#             pipeline-root commit and the apply, and a later `blocked` finding it, with HEAD at that sha or one
#             pipeline-root commit past it, restores only the moves the logged dry run listed and returns HEAD to
#             that sha; dirt anywhere else outside the pipeline root keeps the marker and touches nothing.
#             Otherwise it refuses and touches nothing: one REFUSED -> push
#             once more; a newest GREEN or no line for HEAD -> the hook did not refuse this commit, so re-push or
#             `finish --unpublished <no-remote|offline|protected>`. An unreadable record or helper exits 3.
#   clear-pause  Removes `<root>/_bmad-output/pipeline-paused.flag`, then tests that it is absent and prints the
#             absolute path it tested. Exit 0 when the flag is absent, also when it already was; 1 when it is still
#             there. It needs no git and touches nothing else.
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

# THE ARTIFACT-PATH GATE'S OWN PRINTED REMEDY. Only that gate is wired: its validator is the one the hook runs
# (`<root>/scripts/ai-dlc/validate-artifact-paths.sh`, core/git-hooks/pre-push), and its FAIL output prescribes
# `migrate-artifact-paths.sh` then `--apply`. Both scripts are found from the resolved root, never by walking up from
# this script (I33). Every leg's output goes to `<git common dir>/ai-dlc-handoff-remedy.log`; the marker
# `<git common dir>/ai-dlc-handoff-remedy` holds HEAD's sha while the tree may differ from HEAD because of an apply.
hr_restore() { # the tree back at HEAD: index and tracked files from HEAD, untracked non-ignored paths removed. Only
  # after a failed leg, over a tree asserted clean against this HEAD just before the apply.
  git -C "$HR_PROJ" reset -q --hard HEAD 2>/dev/null && git -C "$HR_PROJ" clean -fdq 2>/dev/null
}
# hr_rem_pairs -> HR_REM_PS / HR_REM_PD: the sources and destinations, one per line, that the dry-run leg listed under
# "Planned moves, in full:" in the remedy log. 1 when the log is unreadable or lists none.
hr_rem_pairs() {
  local l s="" in=0
  HR_REM_PS=""; HR_REM_PD=""
  [ -f "$HR_REM_LOG" ] || return 1
  while IFS= read -r l; do
    case "$l" in
      '== migrate-artifact-paths.sh (dry run)') in=1; continue ;;
      '== '*) in=0; continue ;;
    esac
    [ "$in" = 1 ] || continue
    case "$l" in
      '      -> '*) [ -z "$s" ] || { HR_REM_PS="${HR_REM_PS}${s}
"; HR_REM_PD="${HR_REM_PD}${l#      -> }
"; }; s="" ;;
      '    '[!\ ]*) s="${l#    }" ;;
      *) s="" ;;
    esac
  done < "$HR_REM_LOG"
  [ -n "$HR_REM_PS" ]
}
# The remedy marker holds ONE sha, the one the refusal record names, from before any pipeline-root commit until the
# remedy ends. Found by a later `blocked` (an earlier one was stopped), it is that remedy's recovery when HEAD is the
# sha, or descends from it by exactly the one pipeline-root commit (single parent, `commit`'s fixed subject). Dirt
# outside `_bmad-output/` and outside the source/destination pairs the logged dry run listed keeps the marker and
# touches nothing (HR_REM_KEPT=1). Otherwise it restores ONLY those pairs (index entries reset to HEAD, sources
# checked out from HEAD, destinations removed with the directories left empty), then returns HEAD to the sha by
# `reset --mixed` where the pipeline-root commit stands (HR_REM_REWOUND=1: the record is read again).
hr_rem_recover() { # -> 0 nothing to do, restored, or kept; 3 the restore failed
  local gd="${AI_DLC_PREPUSH_RECORD%/*}" mk l="" st d p mode="" did=""
  HR_REM_RESTORED=""; HR_REM_KEPT=""; HR_REM_REWOUND=""
  mk="$gd/ai-dlc-handoff-remedy"; HR_REM_LOG="$gd/ai-dlc-handoff-remedy.log"
  [ -n "${AI_DLC_PREPUSH_RECORD:-}" ] && [ -f "$mk" ] || return 0
  read -r l < "$mk" 2>/dev/null
  [ -n "$l" ] && [ -n "${AI_DLC_PREPUSH_HEAD:-}" ] || return 0
  if [ "$l" = "$AI_DLC_PREPUSH_HEAD" ]; then
    mode=same
  elif [ "$(git -C "$HR_PROJ" rev-parse --verify -q 'HEAD^1' 2>/dev/null)" = "$l" ] \
       && ! git -C "$HR_PROJ" rev-parse --verify -q 'HEAD^2' >/dev/null 2>&1 \
       && [ "$(git -C "$HR_PROJ" log -1 --format=%s HEAD 2>/dev/null)" = "handoff: in-flight work and finalized snapshot" ]; then
    mode=commit
  else
    return 0
  fi
  st="$(git -C "$HR_PROJ" status --porcelain --untracked-files=normal 2>/dev/null)" || return 3
  if [ -z "$st" ] && [ "$mode" = same ]; then rm -f "$mk"; return 0; fi
  set -f
  set -- ':/' ':(exclude)_bmad-output'
  if hr_rem_pairs; then
    while IFS= read -r p; do [ -z "$p" ] || set -- "$@" ":(exclude,literal)$p"; done <<EOF
$HR_REM_PS$HR_REM_PD
EOF
  fi
  st="$(git -C "$HR_PROJ" status --porcelain --untracked-files=all -- "$@" 2>/dev/null)" || { set +f; return 3; }
  if [ -n "$st" ]; then
    set +f
    HR_REM_KEPT=1
    hr_say "blocked: the remedy marker $mk names $l over a tree dirty outside the moves its dry run listed in $HR_REM_LOG; nothing was restored and the marker stays. Paths:"
    printf '%s\n' "$st"
    return 0
  fi
  if [ -n "$HR_REM_PS" ]; then
    set --
    while IFS= read -r p; do [ -z "$p" ] || set -- "$@" "$p"; done <<EOF
$HR_REM_PS$HR_REM_PD
EOF
    git -C "$HR_PROJ" reset -q HEAD -- "$@" 2>/dev/null
    set --
    while IFS= read -r p; do [ -z "$p" ] || set -- "$@" "$p"; done <<EOF
$HR_REM_PS
EOF
    git -C "$HR_PROJ" checkout -q HEAD -- "$@" 2>/dev/null || { set +f; return 3; }
    while IFS= read -r p; do
      [ -n "$p" ] || continue
      git -C "$HR_PROJ" cat-file -e "HEAD:$p" 2>/dev/null && continue
      [ -d "$HR_PROJ/$p" ] || rm -f "$HR_PROJ/$p" || { set +f; return 3; }
    done <<EOF
$HR_REM_PD
EOF
    while IFS= read -r p; do # each destination, then its parents, while empty (rmdir removes only an empty directory)
      d="$p"
      while [ -n "$d" ]; do
        if [ -d "$HR_PROJ/$d" ]; then rmdir "$HR_PROJ/$d" 2>/dev/null || break; fi
        case "$d" in */*) d="${d%/*}" ;; *) d="" ;; esac
      done
    done <<EOF
$HR_REM_PD
EOF
    did="the moves its dry run listed were restored to HEAD"
  fi
  set +f
  st="$(git -C "$HR_PROJ" status --porcelain --untracked-files=all -- ':/' ':(exclude)_bmad-output' 2>/dev/null)" || return 3
  [ -z "$st" ] || return 3
  if [ "$mode" = commit ]; then
    git -C "$HR_PROJ" reset -q --mixed "$l" 2>/dev/null || return 3
    HR_REM_REWOUND=1
    did="${did:+$did, then }HEAD is back at $l, the sha the refusal record names, with the pipeline root's changes unstaged"
  fi
  rm -f "$mk"
  [ -n "$did" ] || return 0
  HR_REM_RESTORED=1
  hr_say "blocked: the remedy marker $mk names $l (an earlier blocked stopped mid-remedy): $did; nothing else was touched."
  return 0
}
# hr_rem_scan -> HR_REM_V: the last VERDICT line of the newest leg in the log; HR_REM_NB / HR_REM_NP: the validator's
# blocking count and the migrator's planned count, both as their programs print them.
hr_rem_scan() {
  local l
  HR_REM_V=""; HR_REM_NB=""; HR_REM_NP=""
  while IFS= read -r l; do
    case "$l" in
      '== '*) HR_REM_V="" ;;
      'VERDICT'*) HR_REM_V="$l" ;;
    esac
    case "$l" in
      'VERDICT: FAIL '*' blocking, '*) l="${l%% blocking, *}"; HR_REM_NB="${l##* }" ;;
      '  moves planned:'*) HR_REM_NP="${l##* }" ;;
    esac
  done < "$HR_REM_LOG"
}
# hr_rem_leg <name> <program> <args...> -> the program's exit; its output appended to the log, its verdict to HR_REM_OUT
hr_rem_leg() {
  local n="$1" x; shift
  printf '== %s\n' "$n" >> "$HR_REM_LOG"
  ( AI_DLC_PROJECT_ROOT="$HR_PROJ" bash "$@" < /dev/null >> "$HR_REM_LOG" 2>&1 ); x=$?
  hr_rem_scan
  HR_REM_OUT="${HR_REM_OUT}handoff-run: blocked: artifact-path remedy: $n: exit $x: ${HR_REM_V:-(no VERDICT line)}
"
  return "$x"
}
# hr_remedy -> 0 applied (validator passes); 1 not eligible (pause as today, nothing printed); 2 a leg failed and the
# tree was restored to HEAD (HR_REM_FAIL names the leg); 3 the restore failed (the marker stays).
# A pipeline-root commit made first is undone on every outcome but 0: HEAD goes back to the sha the refusal record
# names (`reset --mixed`, so those changes return unstaged); the marker, holding that sha, is written before the
# commit and removed only after HEAD is back. The Stop guard's blocked arm and `finish --unpublished` read the record's
# line for HEAD.
hr_remedy() {
  local gd="${AI_DLC_PREPUSH_RECORD%/*}" v="$HR_PROJ/scripts/ai-dlc/validate-artifact-paths.sh" \
        m="$HR_PROJ/scripts/ai-dlc/migrate-artifact-paths.sh" st pre="${AI_DLC_PREPUSH_HEAD:-}" r
  HR_REM_OUT=""; HR_REM_FAIL=""; HR_REM_LOG="$gd/ai-dlc-handoff-remedy.log"; HR_REM_MK="$gd/ai-dlc-handoff-remedy"
  [ "$HR_REF_STATE" = BLOCKED ] && [ -n "${AI_DLC_PREPUSH_RECORD:-}" ] && [ -f "$v" ] && [ -f "$m" ] && [ -z "$HR_REM_KEPT" ] || return 1
  st="$(git -C "$HR_PROJ" status --porcelain --untracked-files=normal 2>/dev/null)" || return 1
  if [ -n "$st" ]; then
    # THE PIPELINE ROOT IS COMMITTED FIRST. The Stop guard appends its rows to the tracked continuation log under
    # `_bmad-output/` before the push text, so a refused push leaves that tree dirty. When every dirty path lies under
    # `_bmad-output/`, those paths alone are committed under `commit`'s fixed subject (pre-commit hooks run); any
    # other dirty path keeps the pause.
    st="$(git -C "$HR_PROJ" status --porcelain --untracked-files=normal -- ':/' ':(exclude)_bmad-output' 2>/dev/null)" && [ -z "$st" ] || return 1
    [ -n "$pre" ] && printf '%s\n' "$pre" > "$HR_REM_MK" 2>/dev/null || return 1
    git -C "$HR_PROJ" add -A -- ':(top)_bmad-output' 2>/dev/null \
      && git -C "$HR_PROJ" commit -q -m "handoff: in-flight work and finalized snapshot" 2>/dev/null \
      || { git -C "$HR_PROJ" reset -q -- ':(top)_bmad-output' 2>/dev/null; rm -f "$HR_REM_MK"; return 1; }
    hr_say "blocked: committed the pipeline root's changes first: $(git -C "$HR_PROJ" rev-parse --short HEAD) handoff: in-flight work and finalized snapshot"
    hr_rem_run "$v" "$m" "$pre" keep; r=$?
    [ "$r" -ne 0 ] || return 0
    if git -C "$HR_PROJ" reset -q --mixed "$pre" 2>/dev/null; then
      [ "$r" -eq 3 ] || rm -f "$HR_REM_MK"
      hr_say "blocked: the remedy did not apply, so HEAD is back at $pre, the sha the refusal record names; the pipeline root's changes are back in the working tree, unstaged."
      return "$r"
    fi
    hr_say "blocked: the remedy did not apply, and returning HEAD to $pre, the sha the refusal record names, failed."
    return 3
  fi
  hr_rem_run "$v" "$m" "$pre" ""
}
# hr_rem_run <validator> <migrator> <recorded sha> <keep> -> hr_remedy's exits, over a tree clean at HEAD. The marker
# holds the recorded sha; with <keep> set (a pipeline-root commit stands), it is left for hr_remedy to remove after
# HEAD is back, except on success.
hr_rem_run() {
  local v="$1" m="$2" pre="$3" keep="$4" st
  st="$(git -C "$HR_PROJ" status --porcelain --untracked-files=normal 2>/dev/null)" && [ -z "$st" ] || return 1
  [ -n "$pre" ] || return 1
  : > "$HR_REM_LOG" 2>/dev/null || return 1
  hr_rem_leg "validate-artifact-paths.sh" "$v" --root "$HR_PROJ"; [ "$?" -eq 1 ] || return 1
  hr_rem_leg "migrate-artifact-paths.sh (dry run)" "$m" --root "$HR_PROJ" || return 1
  case "$HR_REM_NB" in ''|*[!0-9]*) return 1 ;; esac
  [ "$HR_REM_NP" = "$HR_REM_NB" ] || return 1
  printf '%s\n' "$pre" > "$HR_REM_MK" 2>/dev/null || return 1
  if ! hr_rem_leg "migrate-artifact-paths.sh --apply" "$m" --root "$HR_PROJ" --apply; then
    HR_REM_FAIL="migrate-artifact-paths.sh --apply"
  elif ! hr_rem_leg "validate-artifact-paths.sh (after the apply)" "$v" --root "$HR_PROJ"; then
    HR_REM_FAIL="validate-artifact-paths.sh after the apply"
  else
    rm -f "$HR_REM_MK"
    return 0
  fi
  hr_restore || return 3
  [ -n "$keep" ] || rm -f "$HR_REM_MK"
  return 2
}

hr_blocked() {
  local x r nt="Nothing was touched."
  HR_REM_RESTORED=""; HR_REM_KEPT=""; HR_REM_REWOUND=""
  [ "$#" -eq 0 ] || { hr_refuse "usage: handoff-run.sh blocked"; return 2; }
  hr_git_ready || return $?
  hr_refused; x=$?
  if [ "$x" -ne 3 ]; then
    hr_rem_recover || { hr_refuse "the remedy marker's recovery failed (restoring its listed moves, or returning HEAD to the sha it names); the marker stays. Restore the tree to that sha, then run handoff-run.sh blocked again."; return 3; }
    [ -z "$HR_REM_RESTORED" ] || nt="Nothing was touched beyond the remedy marker's recovery above."
    if [ -n "$HR_REM_REWOUND" ]; then hr_refused; x=$?; fi
  fi
  case "$x" in
    0) hr_remedy; r=$?
       [ -z "$HR_REM_OUT" ] || [ "$r" -eq 1 ] || printf '%s' "$HR_REM_OUT"
       case "$r" in
         0) hr_say "blocked: full output in $HR_REM_LOG. No pause flag was set."
            hr_refuse "the pre-push hook blocked HEAD at the artifact-path gate, and blocked applied that gate's own printed remedy: the files are moved and staged, and validate-artifact-paths.sh passes. Next: bash scripts/ai-dlc/handoff-run.sh commit, then push once more: git push -u origin HEAD  (foreground, timeout 600000); if that push exits non-zero, run handoff-run.sh blocked again."
            return 1 ;;
         2) hr_say "blocked: the artifact-path gate's remedy failed at $HR_REM_FAIL; the tree was restored to HEAD. Full output in $HR_REM_LOG." ;;
         3) hr_say "blocked: the artifact-path gate's remedy failed at $HR_REM_FAIL, and the restore to HEAD failed too; the marker $HR_REM_MK stays, and the next blocked restores the tree first. Full output in $HR_REM_LOG." ;;
       esac ;;
    3) hr_refuse "$HR_REF_WHY; nothing was touched."; return 3 ;;
    *) case "$HR_REF_STATE" in
         REFUSED1) hr_refuse "the pre-push hook refused HEAD once (REFUSED): a unit made no progress and was killed. $nt Push once more: git push -u origin HEAD  (foreground, timeout 600000); if it exits non-zero, run handoff-run.sh blocked again." ;;
         *) hr_refuse "the pre-push hook did not refuse HEAD (its record has $([ "$HR_REF_STATE" = GREEN ] && echo 'a newest GREEN line' || echo 'no line') for it), so the push failed for another reason. $nt Re-push: git push -u origin HEAD  (foreground, timeout 600000); or, for no remote configured, offline, or a protected branch, and for nothing else: handoff-run.sh finish --unpublished <no-remote|offline|protected>." ;;
       esac
       return 1 ;;
  esac
  { mkdir -p "$HR_LOG" && touch "$HR_LOG/pipeline-paused.flag"; } \
    || { hr_refuse "could not touch $HR_LOG/pipeline-paused.flag."; return 3; }
  hr_say "blocked: pause flag set; the entry marker stays and .driver/handoff is untouched, so steps 4 and 5 stay undone for the next session."
  echo "REPORT to the operator in ONE line, then stop: \"Handoff push refused by the pre-push hook at <failing gate slot>; work is committed locally, not pushed; steps 4 and 5 are left undone.\""
  [ "${r:-}" != 3 ] || return 3
  return 0
}

hr_clear_pause() {
  local f="$HR_LOG/pipeline-paused.flag"
  rm -f "$f"
  if [ -e "$f" ] || [ -L "$f" ]; then
    hr_refuse "the pause flag is still present: $f. Fix what rm named above and re-run handoff-run.sh clear-pause."
    return 1
  fi
  hr_say "clear-pause: the pause flag is absent: $f"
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
  clear-pause) [ "$#" -eq 0 ] || { hr_refuse "usage: handoff-run.sh clear-pause"; exit 2; }; hr_clear_pause; exit $? ;;
  *) echo "usage: handoff-run.sh commit | finish [--unpublished no-remote|offline|protected] | blocked | clear-pause" >&2
     echo "  nothing was done in $HR_PROJ" >&2; exit 2 ;;
esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
handoff_run_main "$@"
