#!/usr/bin/env bash
# dispatch-story.sh -- one call per dev dispatch: gh auth pre-flight, the story's worktree, the dispatch record,
# the dispatch transition row, and the brief skeleton the Agent call sends. Run from the lead checkout.
#
# usage:
#   dispatch-story.sh <s<N>-<story-index>> <base> [--teammate <name>]
#   <s<N>-<story-index>>  the record name; the index joins its parts with '-' (story 3.1 of sprint 323: s323-3-1).
#   <base>                the commit the worktree is cut from: the sprint-branch HEAD, or -- for a story that depends on
#                         a predecessor's CONTENT -- the predecessor's dev branch tip (branch name or sha), so it
#                         starts before the predecessor merges and gates.
#
# 1. `gh auth status` must succeed (HARD_BLOCK otherwise: exit 2, nothing created).
# 1b. When AI_DLC_SUITE_ADMISSION_PROBE is non-empty and no `s<N>-*` lead record carries a `dispatch:` key yet
#    (merge-review-shards.sh --sprint-dispatched <N> exits 1), `suite-admission.sh --probe-only` runs, its output on stderr:
#    rc 3 refuses (exit 3, nothing created), any other non-zero rc is a PROBE-ERROR (exit 2). With the probe unset
#    nothing runs and nothing is printed.
# 2. `git worktree add <repo>-s<N>-story-<index> -b dev/sprint-<N>/story-<index> <base sha>`.
# 3. `merge-review-shards.sh --record-dispatch <name> <base sha>` (a re-dispatch keeps the first value), then the
#    record's `worktree: <worktree>` and `deliverable: <the Deliverable: path below>` lines, each kept at its first value.
# 4. The dispatch transition row, through story-transition.sh --no-seam: ready-for-dev->in-progress, one --activity line.
#    No SEAM-C line is printed: the lead's per-transition Seam C check runs after the Agent call.
#    The In-Flight Teammates ROW is not written here: its agent cell needs the agentId the Agent call returns,
#    and ai-dlc-inflight-row.sh writes it from the brief's `Deliverable:` line.
# 5. The brief skeleton on stdout, opening with the `Deliverable: <path>` line the dispatch guard requires, then
#    the worktree line and the standing lines. The lead appends the story's route and delta and sends it.
#
# exit 0 dispatched (the brief follows the `BRIEF:` line); 2 refused for auth, usage or a probe error, nothing created past
# the failing step; 3 capacity refused by the declared admission probe, nothing created.
dss_main() {
set -u
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
refuse() { printf 'dispatch-story.sh: %s\n' "$*" >&2; exit 2; }

[ "$#" -ge 2 ] || refuse "usage: dispatch-story.sh <s<N>-<story-index>> <base> [--teammate <name>]"
NAME="$1"; BASE="$2"; shift 2
TEAMMATE="dev"
if [ "$#" -gt 0 ]; then
  [ "$#" -eq 2 ] && [ "$1" = "--teammate" ] && [ -n "$2" ] || refuse "unexpected arguments: $*"
  TEAMMATE="$2"
fi
case "$NAME" in
  s[0-9]*-?*) ;;
  *) refuse "'$NAME' is not s<N>-<story-index> (story 3.1 of sprint 323 is s323-3-1)" ;;
esac
N="${NAME%%-*}"; N="${N#s}"; IDX="${NAME#*-}"
case "$N" in '' | *[!0-9]*) refuse "'$NAME': the sprint id '$N' is not digits" ;; esac
case "$IDX" in '' | -* | *[!A-Za-z0-9_-]*) refuse "'$NAME': the story index '$IDX' may carry only letters, digits, _ and -" ;; esac
MRS="$SELF_DIR/merge-review-shards.sh"; ST="$SELF_DIR/story-transition.sh"
[ -f "$MRS" ] && [ -f "$ST" ] || refuse "merge-review-shards.sh and story-transition.sh must sit beside this program ($SELF_DIR)"

gh auth status > /dev/null 2>&1 < /dev/null || refuse "HARD_BLOCK: gh auth status failed (environment not authenticated); nothing created"
SHA="$(git --no-replace-objects rev-parse -q --verify "${BASE}^{commit}" 2> /dev/null < /dev/null)" \
  || refuse "<base> '$BASE' is not a commit in $(pwd); nothing created"
TOP="$(git rev-parse --show-toplevel 2> /dev/null < /dev/null)" || refuse "$(pwd) is not in a git repository"
# The admission probe runs only when the consumer declares one, and only on the sprint's first dispatch; it sits before the
# existing-worktree refusal so a stale worktree cannot route the lead past it.
if [ -n "${AI_DLC_SUITE_ADMISSION_PROBE:-}" ]; then
  SA="$SELF_DIR/suite-admission.sh"
  [ -f "$SA" ] || refuse "AI_DLC_SUITE_ADMISSION_PROBE is declared and suite-admission.sh is not beside this program ($SELF_DIR); nothing created"
  ( bash "$MRS" --sprint-dispatched "$N" < /dev/null ); SD_RC=$?
  case "$SD_RC" in
    0) ;;
    1) ( bash "$SA" --probe-only >&2 < /dev/null ); PR_RC=$?
       case "$PR_RC" in
         0) ;;
         3) printf 'REFUSED: the declared admission probe refuses a suite run now; report this to the operator before any dev dispatch. Nothing was created.\n' >&2; exit 3 ;;
         *) printf 'dispatch-story.sh: PROBE-ERROR rc=%s from the declared admission probe; nothing created\n' "$PR_RC" >&2; exit 2 ;;
       esac ;;
    *) refuse "--sprint-dispatched failed (rc $SD_RC); nothing created" ;;
  esac
fi
WT="${TOP}-s${N}-story-${IDX}"
BR="dev/sprint-${N}/story-${IDX}"
[ ! -e "$WT" ] || refuse "$WT exists; a rework re-dispatch reuses it and runs only: bash $MRS --record-dispatch $NAME $SHA"

( git worktree add "$WT" -b "$BR" "$SHA" > /dev/null 2>&1 < /dev/null ) || refuse "git worktree add $WT -b $BR $SHA failed"
RD_OUT="$(bash "$MRS" --record-dispatch "$NAME" "$SHA")" || refuse "--record-dispatch failed; the worktree $WT stands"
printf '%s\n' "$RD_OUT"
# The record's `worktree:` and `deliverable:` lines (validate-held-stories.sh header: MET reads them). The record path is
# the one merge-review-shards.sh's lead_record_path wrote, read off its RECORDED / RECORD-KEPT line; a key already in the
# record keeps its first value, as the dispatch sha does.
RD_F="${RD_OUT#RECORDED: }"; RD_F="${RD_F#RECORD-KEPT: }"; RD_F="${RD_F%% dispatch: *}"
[ -f "$RD_F" ] || refuse "--record-dispatch printed no record path ('$RD_OUT'); the worktree $WT stands"
RD_HAS=" "
while IFS= read -r RD_L || [ -n "$RD_L" ]; do RD_HAS="$RD_HAS${RD_L%%: *} "; done < "$RD_F"
DELIV="${WT}/_bmad-output/implementation-artifacts/s${N}/dev-${IDX}.md"
case "$RD_HAS" in *" worktree "*) ;; *) printf 'worktree: %s\n' "$WT" >> "$RD_F" || refuse "cannot write $RD_F" ;; esac
case "$RD_HAS" in *" deliverable "*) ;; *) printf 'deliverable: %s\n' "$DELIV" >> "$RD_F" || refuse "cannot write $RD_F" ;; esac
( bash "$ST" "$NAME" ready-for-dev in-progress "$TEAMMATE" --no-seam ) || refuse "story-transition.sh failed; the worktree and record stand"

cat <<EOF
BRIEF:
Deliverable: ${DELIV}
Worktree: ${WT} (branch ${BR}, cut from ${SHA}). Every absolute path in this brief is that worktree or inside it.
Every git command is \`git -C ${WT} <cmd>\`, or \`cd\` into the worktree on EVERY Bash call.
Never run \`git stash\` or \`git stash pop\` inside this worktree; for a before/after base compare use \`git worktree add --detach <base>\`.
Work only story ${NAME}; never claim another from a task list. Finished early: SendMessage to "main" and go idle.
Read at most 15 files before the first code write; commit signatures and file structure before filling bodies.
EOF
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
dss_main "$@"
