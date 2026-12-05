#!/usr/bin/env bash
# ai-dlc-prepush-refusal.sh -- the ONE reader of the pre-push hook's refusal record. A sourced library, not a hook:
# no event invokes it. ai-dlc-continue.sh sources it as a sibling; handoff-run.sh finds it under <root>/.claude/hooks/
# then <root>/core/hooks/.
#
# THE RECORD is `<git common dir>/ai-dlc-prepush-refusals`, written by core/git-hooks/pre-push's EXIT trap on every
# exit past its fixture-suite step: one line `<epoch> <GREEN|BLOCKED|REFUSED> <HEAD sha>`, kind from the exit code
# (0 GREEN, 2 REFUSED, any other BLOCKED), appended under a lock and replaced by rename, newest 20 lines kept. Lines
# are in write order, so the LAST line for a sha is its newest.
#
# THE PREDICATE refused(HEAD): among the lines whose sha is HEAD, the newest is BLOCKED, or the newest two are both
# REFUSED. A GREEN newer than a refusal cancels it; a new commit moves HEAD and leaves every earlier line behind.
#
# ai_dlc_prepush_refused <work dir> [<head sha>]
#   0  refused
#   1  not refused (no record file, no line for HEAD, newest GREEN, or one REFUSED)
#   2  unreadable (no git, not a work tree, no HEAD, or a record file that exists and cannot be read)
#   Sets AI_DLC_PREPUSH_RECORD (absolute path), AI_DLC_PREPUSH_HEAD, AI_DLC_PREPUSH_STATE
#   (BLOCKED|REFUSED2|REFUSED1|GREEN|NONE|UNREADABLE) and AI_DLC_PREPUSH_LINE (the newest line for HEAD, or empty).

ai_dlc_prepush_record_path() { # <work dir> -> absolute record path on stdout; 1 when git cannot name the common dir
  local d
  d="$(git -C "$1" rev-parse --git-common-dir 2>/dev/null)" && [ -n "$d" ] || return 1
  case "$d" in
    /*) ;;
    *) d="$(cd "$1" 2>/dev/null && cd "$d" 2>/dev/null && pwd -P)" && [ -n "$d" ] || return 1 ;;
  esac
  printf '%s/ai-dlc-prepush-refusals\n' "$d"
}

ai_dlc_prepush_refused() { # <work dir> [<head sha>]
  local wd="$1" head="${2:-}" rec out
  AI_DLC_PREPUSH_RECORD=""; AI_DLC_PREPUSH_HEAD=""; AI_DLC_PREPUSH_STATE=UNREADABLE; AI_DLC_PREPUSH_LINE=""
  command -v git >/dev/null 2>&1 || return 2
  rec="$(ai_dlc_prepush_record_path "$wd")" || return 2
  AI_DLC_PREPUSH_RECORD="$rec"
  if [ -z "$head" ]; then
    head="$(git -C "$wd" rev-parse --verify -q HEAD 2>/dev/null)" && [ -n "$head" ] || return 2
  fi
  AI_DLC_PREPUSH_HEAD="$head"
  if [ ! -e "$rec" ]; then
    AI_DLC_PREPUSH_STATE=NONE; return 1
  fi
  [ -f "$rec" ] && [ -r "$rec" ] || return 2
  out="$(awk -v h="$head" '
    $3 == h && ($2 == "GREEN" || $2 == "BLOCKED" || $2 == "REFUSED") { k2 = k1; k1 = $2; ln = $0 }
    END {
      s = "NONE"
      if (k1 == "BLOCKED") s = "BLOCKED"
      else if (k1 == "REFUSED" && k2 == "REFUSED") s = "REFUSED2"
      else if (k1 == "REFUSED") s = "REFUSED1"
      else if (k1 == "GREEN") s = "GREEN"
      print s; print ln
    }' "$rec" 2>/dev/null)" || return 2
  AI_DLC_PREPUSH_STATE="${out%%
*}"
  case "$out" in *'
'*) AI_DLC_PREPUSH_LINE="${out#*
}" ;; esac
  case "$AI_DLC_PREPUSH_STATE" in
    BLOCKED|REFUSED2) return 0 ;;
    REFUSED1|GREEN|NONE) return 1 ;;
  esac
  AI_DLC_PREPUSH_STATE=UNREADABLE
  return 2
}
