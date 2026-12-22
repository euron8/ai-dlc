#!/usr/bin/env bash
# retro-open.sh <sprint-branch> <N> -- retro Step 1: cut the retro branch ai-dlc/retro/sprint-<N>
# from origin/main and carry onto it every sprint commit made after the sprint PR's head. Local
# main is never moved. When HEAD is the sprint branch, tracked dirt under the state dir is first
# committed on it as one bookkeeping commit (a `BOOKKEEPING <sha> <k> path(s)` line) and carried
# with the rest; on any other HEAD, a detached one included, that dirt is refused like any other.
# Every outcome prints one `CARRY: ` line (steps/retro.md Step 1 states what each outcome means and
# what to do on it).
#
# exit: 0 the carry line is a count or `none`; 2 `HARD_BLOCK on-disk` or `HARD_BLOCK dirty` (nothing
#       moved; ON-DISK then DIRTY lines name the paths) or `HARD_BLOCK landing` (the bookkeeping
#       commit or the retro branch cut failed; no pick ran); 3 `HARD_BLOCK unresolved`,
#       `underivable` or `conflict`; 64 bad usage.
# It writes no snapshot (the retro step-entry snapshot write is the step prose's first action) and
# files no escalation (the Tier 1 HARD_BLOCK filing on a HARD_BLOCK line is the lead's). It writes
# state-dir files only through the BOOKKEEPING commit, which commits every tracked change under the
# state dir, a gate-log change included. The carry moves sprint commits as they are, whatever files
# they touch.
# Runs from inside the repository (cwd); it locates no sibling file.
# Loadable: sourced, it defines rop_main and runs nothing. rop_main exits, so a source-and-call outside a subshell
# (inproc_run's) ends the caller.

rop_main() {
SPRINT_BRANCH="${1:-}"; SPRINT_N="${2:-}"
case "$SPRINT_N" in ''|*[!0-9]*) echo "usage: retro-open.sh <sprint-branch> <N>" >&2; exit 64 ;; esac
[ -n "$SPRINT_BRANCH" ] || { echo "usage: retro-open.sh <sprint-branch> <N>" >&2; exit 64; }
OPEN_RC=0; CL=""
SD="${AI_DLC_STATE_DIR:-_bmad-output}"; SD="${SD%/}"
# retro Step 1: cut the retro branch from the trunk, then carry the post-squash sprint commits
git fetch origin main
TOP="$(git rev-parse --show-toplevel)"
HEAD_WAS="$(git symbolic-ref -q --short HEAD)"
# The bookkeeping commit is made only on the sprint branch: SDX is the state-dir prefix the DIRTY
# check skips, and on any other HEAD (a detached one included) it is empty, so no path is skipped.
SDX=""; [ "$HEAD_WAS" = "$SPRINT_BRANCH" ] && SDX="$SD/"
# Every path origin/main would write that HEAD does not hold and is on disk (ON-DISK), and every
# path origin/main changes that holds a tracked change against HEAD in the working tree or the
# index (DIRTY), outside the state dir when HEAD is the sprint branch. Nothing has moved yet.
TRUNK_HOLD="$( cd "$TOP" || exit
  DIRT="$( { git diff -z --name-only --no-renames --ignore-submodules HEAD
             git diff -z --cached --name-only --no-renames --ignore-submodules HEAD; } | tr '\0' '\n' )"
  git diff -z --name-only --no-renames HEAD origin/main | sort -zu |
  while IFS= read -r -d '' p; do
    if ! git cat-file -e "HEAD:$p" 2>/dev/null && { [ -e "$p" ] || [ -L "$p" ]; }; then echo "ON-DISK $p"
    elif { [ -z "$SDX" ] || [ "${p#"$SDX"}" = "$p" ]; } && grep -qxF -- "$p" <<<"$DIRT"; then echo "DIRTY $p"
    fi
  done )"
if [ -n "$TRUNK_HOLD" ]; then
  if grep -q '^ON-DISK ' <<<"$TRUNK_HOLD"; then
    echo "CARRY: HARD_BLOCK on-disk — origin/main tracks the ON-DISK paths, HEAD does not, and a file is on disk at each; move each ON-DISK path aside, commit each DIRTY path on the sprint branch (never stash: the carry takes that commit onto the retro branch), and re-run the block"
  else
    echo "CARRY: HARD_BLOCK dirty — each DIRTY path holds a tracked change and origin/main changes it; commit each DIRTY path on the sprint branch (never stash: the carry takes that commit onto the retro branch) and re-run the block"
  fi
  grep '^ON-DISK ' <<<"$TRUNK_HOLD"
  grep '^DIRTY ' <<<"$TRUNK_HOLD"
  exit 2
fi
SD_DIRT=""; BK_PRE=""; BK=""
[ -n "$SDX" ] && SD_DIRT="$( cd "$TOP" && { git diff --name-only --ignore-submodules HEAD -- "$SD/"
                            git diff --cached --name-only --ignore-submodules HEAD -- "$SD/"; } | sort -u )"
if [ -n "$SD_DIRT" ]; then
  # A path whose change is staged only (working tree equal to HEAD) commits its staged bytes.
  BK_PRE="$(git rev-parse HEAD)"
  if ! ( cd "$TOP" || exit
         while IFS= read -r p; do
           if git diff --quiet HEAD -- "$p" 2>/dev/null; then git checkout -q -- "$p" || exit; fi
         done <<<"$SD_DIRT"
         git add -u -- "$SD/" && git commit -q -m "chore(s${SPRINT_N}): bookkeeping before retro carry" -- "$SD/" ); then
    echo "CARRY: HARD_BLOCK landing — the bookkeeping commit of the tracked changes under $SD/ on $HEAD_WAS failed; no retro branch was cut and no pick ran"
    exit 2
  fi
  BK="$(git rev-parse HEAD)"
  echo "BOOKKEEPING $BK $(git diff --name-only "$BK^" "$BK" | grep -c '') path(s)"
fi
SPRINT_TIP="$(git rev-parse --verify -q "${SPRINT_BRANCH}^{commit}")"
if ! git checkout -b "ai-dlc/retro/sprint-${SPRINT_N}" origin/main; then
  BK_NOTE=""; [ -n "${BK:-}" ] && BK_NOTE="; the bookkeeping commit $BK stays on $HEAD_WAS"
  echo "CARRY: HARD_BLOCK landing — git checkout -b ai-dlc/retro/sprint-${SPRINT_N} origin/main failed; HEAD is still $(git symbolic-ref -q --short HEAD || git rev-parse HEAD)${BK_NOTE}"
  exit 2
fi
if [ -z "$SPRINT_TIP" ]; then
  CL="CARRY: HARD_BLOCK unresolved — the sprint branch does not resolve, so its post-squash commits cannot be located"
  OPEN_RC=3
elif git merge-base --is-ancestor "$SPRINT_TIP" origin/main; then
  CL="CARRY: none — the sprint tip is already on origin/main"
else
  SPRINT_CHAIN="$(git rev-list --first-parent "$SPRINT_TIP")"
  FORK="$(while read -r c; do if git merge-base --is-ancestor "$c" origin/main; then echo "$c"; break; fi; done <<<"$SPRINT_CHAIN")"
  PR_HEAD=""; REC_SRC=""; REC_WHY=""; REC=""
  # A sprint already on origin/main before the bookkeeping commit (landed by fast-forward): the
  # carry's PR head is that pre-commit tip, so exactly the bookkeeping commit is carried.
  if [ -n "$BK_PRE" ] && git merge-base --is-ancestor "$BK_PRE" origin/main; then
    PR_HEAD="$BK_PRE"; REC_SRC=" (the sprint tip before the bookkeeping commit, already on origin/main)"
  else
    REC="$(git show "${SPRINT_TIP}:${AI_DLC_STATE_DIR:-_bmad-output}/implementation-artifacts/s${SPRINT_N}/sprint-pr-merge.txt" 2>/dev/null)"
  fi
  if [ -n "$REC" ]; then
    REC_L="$(grep -c '' <<<"$REC")"; REC_1="${REC%%$'\n'*}"
    # A record whose line 1 alone is well-formed had lines appended after the writer committed it:
    # name the writer re-run that rewrites it to line 1, never use line 1 silently.
    if [ "$REC_L" != 1 ] && grep -qxE '[0-9]+ [0-9a-f]{40} [0-9a-f]{40}' <<<"$REC_1"; then
      read -r R_N R_H R_M <<<"$REC_1"
      REC_WHY="the record has $REC_L lines and its line 1 is a well-formed record; check out $SPRINT_BRANCH, delete ai-dlc/retro/sprint-${SPRINT_N}, commit any correction prose (the lines after line 1) as $SD/implementation-artifacts/s${SPRINT_N}/sprint-pr-merge-correction.md, run 'bash scripts/ai-dlc/deploy-validate-run.sh record-merge $SPRINT_N $R_N $R_H $R_M' to rewrite the record to that one line, and re-run the block"
    elif [ "$REC_L" != 1 ] || grep -vqxE '[0-9]+ [0-9a-f]{40} [0-9a-f]{40}' <<<"$REC"; then
      REC_WHY="the record is not one line: PR number, head sha, squash sha"
    else
      read -r R_N R_H R_M <<<"$REC"
      if ! git merge-base --is-ancestor "$R_M" origin/main 2>/dev/null; then
        REC_WHY="squash $R_M of #$R_N is not on origin/main"
      elif ! git cat-file -e "${R_H}^{commit}" 2>/dev/null \
          && ! { git fetch -q origin "pull/$R_N/head" 2>/dev/null && git cat-file -e "${R_H}^{commit}" 2>/dev/null; }; then
        REC_WHY="PR head $R_H of #$R_N not local and not fetchable"
      elif git merge-base --is-ancestor "$R_H" "$SPRINT_TIP" 2>/dev/null || [ "$R_M" = "$FORK" ]; then
        PR_HEAD="$R_H"; REC_SRC=" (merged PR #$R_N, from the sprint-merge record)"
      else
        REC_WHY="PR head $R_H of #$R_N is not an ancestor of the sprint tip and squash $R_M is not its fork point"
      fi
    fi
  fi
  if [ -z "$PR_HEAD" ] && [ -z "$REC" ] && [ -n "$FORK" ]; then
    TRUNK_TREES="$(git log --format=%T origin/main --not "$FORK")"
    SPRINT_ROWS="$(git log --first-parent --format='%T %H' "$SPRINT_TIP" --not "$FORK")"
    PR_HEAD="$(while read -r t h; do if grep -qxF "$t" <<<"$TRUNK_TREES"; then echo "$h"; break; fi; done <<<"$SPRINT_ROWS")"
  fi
  PR_SRC="$REC_SRC"; GH_WHY=""
  [ -n "$REC" ] && FORK=""
  if [ -z "$PR_HEAD" ] && [ -n "$FORK" ]; then
    if ! command -v gh >/dev/null 2>&1; then
      GH_WHY="gh unavailable"
    elif ! GH_ROWS="$(gh pr list --head "$SPRINT_BRANCH" --state merged --json number,headRefOid,mergeCommit \
        --jq '.[] | "\(.number) \(.headRefOid) \(.mergeCommit.oid)"')"; then
      GH_WHY="gh pr list exited non-zero"
    elif [ -z "$GH_ROWS" ]; then
      GH_WHY="gh lists no merged PR from $SPRINT_BRANCH"
    elif grep -vqE '^[0-9]+ [0-9a-f]{40} [0-9a-f]{40}$' <<<"$GH_ROWS"; then
      GH_WHY="gh printed a row that is not: PR number, head sha, merge sha"
    elif [ "$(awk -v f="$FORK" '$3 == f {n++} END {print n+0}' <<<"$GH_ROWS")" != 1 ]; then
      GH_WHY="not exactly one merged PR from $SPRINT_BRANCH has merge commit $FORK"
    else
      read -r GH_N GH_H GH_M <<<"$(awk -v f="$FORK" '$3 == f' <<<"$GH_ROWS")"
      GH_NEWER="$(while read -r n h m; do
          [ "$m" = "$GH_M" ] && continue
          git merge-base --is-ancestor "$GH_M" "$m" 2>/dev/null; r=$?
          [ "$r" = 1 ] || printf ' #%s' "$n"
        done <<<"$GH_ROWS")"
      if [ -n "$GH_NEWER" ]; then
        GH_WHY="merged PR(s)$GH_NEWER from $SPRINT_BRANCH descend from #$GH_N or cannot be compared with it"
      elif ! git cat-file -e "${GH_H}^{commit}" 2>/dev/null \
          && ! { git fetch -q origin "pull/$GH_N/head" 2>/dev/null && git cat-file -e "${GH_H}^{commit}" 2>/dev/null; }; then
        GH_WHY="PR head $GH_H of #$GH_N not local and not fetchable"
      elif [ "$(git rev-parse "${GH_H}^{tree}")" != "$(git rev-parse "${GH_M}^{tree}")" ]; then
        GH_WHY="the tree of PR head $GH_H differs from the tree of merge commit $GH_M of #$GH_N"
      else
        PR_HEAD="$GH_H"; PR_SRC=" (merged PR #$GH_N, from gh)"
      fi
    fi
  fi
  if [ -z "$PR_HEAD" ]; then
    if [ -n "$REC_WHY" ]; then
      CL="CARRY: HARD_BLOCK underivable — the sprint-merge record at the sprint tip is refused: $REC_WHY"
    else
      CL="CARRY: HARD_BLOCK underivable — no sprint commit's tree equals a trunk commit's tree, so the squash's PR head is unknown${GH_WHY:+; gh fallback: $GH_WHY}"
    fi
    OPEN_RC=3
  else
    CARRY_N="$(git rev-list --count --no-merges "$SPRINT_TIP" --not "$PR_HEAD" origin/main)"
    if [ "$CARRY_N" = 0 ]; then
      CL="CARRY: none — no sprint commit follows PR head $PR_HEAD$PR_SRC"
    elif git cherry-pick --no-merges "$SPRINT_TIP" --not "$PR_HEAD" origin/main; then
      CL="CARRY: $CARRY_N commit(s) past PR head $PR_HEAD$PR_SRC carried onto the retro branch"
    else
      git cherry-pick --abort
      CL="CARRY: HARD_BLOCK conflict — a carried commit did not apply; the pick was aborted and the retro branch is back at origin/main"
      OPEN_RC=3
    fi
  fi
fi
printf '%s\n' "$CL"
exit "$OPEN_RC"
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
rop_main "$@"
