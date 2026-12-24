#!/usr/bin/env bash
# pool-run.sh -- run one fixture, or one command, holding ONE slot of the box's shared worker-slot pool
# (core/scripts/slot-pool.sh). The usage text below is the contract; run it with no argument to print it.
#
# WHICH POOL. The one beside AI_DLC_VERDICT_STORE when that store has a readable policy, else the one under HOME, so a run
# that keeps its verdicts in a private store still takes its slot from the box's pool. With no policy in either, a caller
# that named no store starts the pool under HOME, as every caller of the library does. The child gets AI_DLC_VERDICT_STORE,
# AI_DLC_SLOT_CLASS and AI_DLC_SLOT_GROUP as the caller had them: set, empty or unset.
# THE CHILD is a plain foreground child: its stdin, its process group and Ctrl-C are those of a direct run. With no slot
# taken this script becomes the child by `exec`.
# Sourcing this file defines functions and PR_SCRIPT_DIR, its own directory, and nothing else.

PR_SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"

pr_usage() {
  cat >&2 <<'USAGE'
usage: pool-run.sh <fixture> [args]        run that fixture's run.sh from the repository root, holding one worker slot
       pool-run.sh -- <command> [args]     run any command from where you are, holding one worker slot
  The hermetic (sandboxed) run: pool-run.sh -- bash <scripts dir>/hermetic-run.sh <fixture>
  It counts nothing: invocations.decl rows are set only from scripts/seed-verdict-store.sh.
  It waits for a free slot, runs the child, frees the slot and exits with the child's status (128+n for signal n).
  The slot's class is AI_DLC_SLOT_CLASS, or session. The child runs with PREPUSH_POOL_DEPTH=1, or higher if it was,
  so nothing inside it takes a second slot. A toy world that needs depth 0 sets it inside its own command.
  Never wrap a push, the seeder or the pre-check in it: they take their own slots, one for each unit.
  With no AI_DLC_VERDICT_STORE set, the first run on a box starts its pool. The child runs without a slot when a store
  is set and no pool exists, inside a pool worker, when the pool's policy says off, or with AI_DLC_SLOT_POOL=off.
  The child inherits AI_DLC_SLOT_POOL=off, so a pool runner started inside it takes no slots either.
  A TERM sent to this script alone acts when the child ends; a HUP sent to it alone while the child runs does nothing.
  A kill -9 of it alone leaves the child running while its slot is given to another run.
USAGE
  exit 2
}
pr_die() { printf 'pool-run: %s\n' "$1" >&2; exit 2; }

# --- AI_DLC_ROOT ---
# The chain every core script uses (validate-provenance-block.sh says why it is inline).
ai_dlc_resolve_root() {
  local d="$1"
  while [ -n "$d" ] && [ "$d" != "/" ] && [ "$d" != "." ]; do
    if [ -e "$d/.git" ] || [ -d "$d/.claude" ] || [ -d "$d/core/skills/ai-dlc" ]; then printf '%s\n' "$d"; return 0; fi
    d="$(dirname "$d")"
  done
  return 1
}
pr_root() { # sets PR_ROOT
  PR_ROOT="${AI_DLC_PROJECT_ROOT:-}"
  [ -n "$PR_ROOT" ] || PR_ROOT="$(ai_dlc_resolve_root "$PR_SCRIPT_DIR" || true)"
  [ -n "$PR_ROOT" ] || PR_ROOT="${CLAUDE_PROJECT_DIR:-}"
  [ -n "$PR_ROOT" ] || PR_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
  [ -n "$PR_ROOT" ] || { echo "pool-run: no repository root found" >&2; exit 2; }
}
# --- end AI_DLC_ROOT ---
# pr_fixture <name>: sets PR_ROOT and PR_RUN, the fixture's run.sh relative to it. Exits 2 when there is none, and when the
# caller stands in (or names) another tree than the one this file belongs to: a worktree that calls the main checkout's
# copy would test the wrong tree.
pr_fixture() {
  local d
  case "$1" in ''|-*) pr_usage ;; */*) pr_die "'$1' is not a fixture name" ;; esac
  pr_root
  d="${AI_DLC_PROJECT_ROOT:-}"; [ -n "$d" ] || d="$(ai_dlc_resolve_root "$(pwd -P)")" || d="$PR_ROOT"
  PR_RUN="$d"; d="$(cd "$d" 2>/dev/null && pwd -P)"
  case "$PR_SCRIPT_DIR" in "$d/core/scripts"|"$d/scripts/ai-dlc"|"$d/scripts") ;;
    *) pr_die "$PR_SCRIPT_DIR is not the scripts directory of $PR_RUN; cd into the tree you mean to test and run its own copy" ;;
  esac
  PR_RUN=""
  for d in core/fixtures tests/fixtures; do [ ! -f "$PR_ROOT/$d/$1/run.sh" ] || { PR_RUN="$d/$1/run.sh"; break; }; done
  [ -n "$PR_RUN" ] || pr_die "no fixture $1 under $PR_ROOT"
}
pr_base() { # sets PR_BASE, the store whose slot-pool/ has a readable policy; 1 when there is none
  local b
  for b in "${AI_DLC_VERDICT_STORE:-}" "${HOME:+${HOME:-}/.cache/ai-dlc/verdicts}"; do
    b="${b%/}"
    case "$b" in '') continue ;; */counted-*) b="${b%/counted-*}" ;; esac
    if [ -f "$b/slot-pool/policy" ] && [ -r "$b/slot-pool/policy" ]; then PR_BASE="$b"; return 0; fi
  done
  return 1
}
# pr_take <unit>: takes the slot. SP_ONE says whether one is held; when none is, one line on stderr has said why.
pr_take() {
  local why=""
  SP_ONE=""; SP_WF=""
  case "${PREPUSH_POOL_DEPTH:-0}" in 0) ;; *) why="this run is inside a pool worker" ;; esac
  if [ -n "$why" ]; then :
  elif [ "${AI_DLC_SLOT_POOL:-}" = off ]; then why="AI_DLC_SLOT_POOL=off"
  elif ! pr_base && { [ -n "${AI_DLC_VERDICT_STORE:-}" ] || [ -z "${HOME:-}" ]; }; then why="no slot pool policy on this box"
  elif [ ! -f "$PR_SCRIPT_DIR/slot-pool.sh" ]; then why="no slot-pool.sh in $PR_SCRIPT_DIR"
  elif ! . "$PR_SCRIPT_DIR/slot-pool.sh"; then why="$PR_SCRIPT_DIR/slot-pool.sh does not load"
  else
    # With no store named the library is given none: it finds the pool under HOME, or writes its first policy.
    [ -n "${AI_DLC_VERDICT_STORE:-}" ] || PR_BASE=""
    if ! AI_DLC_VERDICT_STORE="$PR_BASE" slot_init seed; then # it said why, but for these two
      if [ "$SP_OFF" = 1 ]; then why="the pool's policy says off"
      elif [ ! -e "$SLOT_DIR/policy" ]; then why="the pool's first policy cannot be written"; fi
      [ -z "$why" ] || printf 'pool-run: running without a worker slot: %s\n' "$why" >&2
      return 0
    fi
    # The library's own first refusal is the moment the wait begins.
    PR_NAME="$1"; PR_TOLD=""
    eval "pr_lib_$(declare -f sp_refused)"
    sp_refused() { [ -n "$PR_TOLD" ] || pr_tell; pr_lib_sp_refused; }
    trap pr_free EXIT
    trap 'exit 130' INT; trap 'exit 129' HUP; trap 'exit 143' TERM
    slot_take_one "$1"
    [ -n "$SP_ONE" ] || why="the process that started this one holds a slot"
  fi
  [ -z "$why" ] || printf 'pool-run: running without a worker slot: %s\n' "$why" >&2
}
pr_tell() {
  local z=""
  PR_TOLD=1
  [ "$SP_E" -gt 0 ] || z=" The pool has no slots now: this waits until its total is raised."
  printf 'pool-run: %s has not started; waiting for a worker slot (%s of %s busy). Run it in the background or with a longer tool timeout.%s\n' \
    "$PR_NAME" "$SP_H" "$SP_E" "$z" >&2
}
pr_free() { sp_wait_off; slot_free_one; }

pr_main() {
  local unit had="${AI_DLC_SLOT_GROUP+set}" group="${AI_DLC_SLOT_GROUP:-}" rc
  PR_ROOT=""
  if [ "${1:-}" = -- ]; then
    shift; [ $# -gt 0 ] || pr_usage
    unit="$*"; unit="${unit:0:60}"; unit="${unit//[[:space:]]/ }"
  else
    pr_fixture "${1:-}"
    unit="$1"; shift; set -- bash "$PR_RUN" "$@"
  fi
  pr_take "$unit"
  if [ -n "$had" ]; then export AI_DLC_SLOT_GROUP="$group"; else unset AI_DLC_SLOT_GROUP; fi
  case "${PREPUSH_POOL_DEPTH:-0}" in 0) export PREPUSH_POOL_DEPTH=1 ;; esac
  [ -z "$PR_ROOT" ] || cd "$PR_ROOT" || exit 2
  [ -n "$SP_ONE" ] || exec "$@"
  # The child has had an INT or a HUP itself, as a member of this process group; its own status is the answer.
  trap : INT HUP
  ( exec "$@" ); rc=$?
  exit "$rc"
}

[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
set -uo pipefail
pr_main "$@"
