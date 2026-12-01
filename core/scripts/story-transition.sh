#!/usr/bin/env bash
# story-transition.sh -- one call per story transition during implementation: the snapshot row and
# the Seam C auto-handoff check. The lead runs it where it ran two separate steps (a snapshot update,
# an auto-handoff evaluation). It writes no gate-log line: the snapshot activity row is the record.
#
# usage:
#   story-transition.sh <story-id> <from-status> <to-status> <teammate> [--no-seam] [--worktree <dir>] [-- <snapshot-update.sh op> ...]
#   --no-seam  write the snapshot row only; Seam C is not evaluated and no SEAM-C line is printed (the caller
#              evaluates it itself; dispatch-story.sh passes it, the lead's per-transition check follows the Agent call).
#   --worktree <dir>  BEFORE the snapshot write, sync the two sprint-status views in the story's worktree <dir>:
#              run `sprint-status.sh derive-stories --story <yaml key> --root <dir>` (the existing writer, limited to the one entry; <id> is a yaml key, `s<N>-<e>-<i>` or `<e>.<i>`) and commit ONLY the view
#              files it changed, `git -C <dir> commit --only -m 'sprint-status: sync views for story <id>' -- <views>`.
#              The views are _bmad-output/{implementation,planning}-artifacts/sprint-status.yaml; a commit touching
#              only them is record-only (record-only-diff.sh), so a frozen gate sha is not disturbed. Refused (exit 2,
#              nothing written, no snapshot row) when <dir> is not a git worktree, <story-id> is not an entry of its
#              implementation view with a resolvable story file, that story file or either view is modified or
#              untracked in <dir>, or <dir>'s git index.lock exists. Without it nothing here runs.
#
# 1. SNAPSHOT. `snapshot-update.sh --activity '<utc> story <id> <from>-><to> (<teammate>)'` plus every op
#    after `--`, in ONE call. snapshot-update.sh is the only snapshot writer; this program never edits the
#    snapshot, and a refusal of that call (exit 1 or 2) is this program's exit, with nothing else written.
# 2. SEAM C. Preconditions 1-3 of `_gate-procedures.md` "Auto-handoff evaluation" that a program can read:
#    the mode gate (`AI_DLC_AUTO_HANDOFF_MODE` in `.claude/settings.json` env; only `safe-seam` reaches Seam C),
#    the seam exclusion (`AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED`), and a current snapshot (step 1 just wrote it).
#    The LAST output line is `SEAM-C: CONTINUE <reason>` or `SEAM-C: FIRE`. FIRE means preconditions 1-3
#    hold; the lead then checks 6 (no teammate awaiting a response) and 7 (no Rule 3 pause point) and runs
#    the Rule 2(a) handoff; this program never ends the session itself.
#
# exit 0 written (read the SEAM-C line); 1 the snapshot call refused on a finding, or derive-stories / the view commit
# failed under --worktree; 2 usage or environment (a --worktree refusal included).
stt_main() {
set -u
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
refuse() { printf 'story-transition.sh: %s\n' "$*" >&2; exit 2; }

[ "$#" -ge 4 ] || refuse "usage: story-transition.sh <story-id> <from-status> <to-status> <teammate> [--no-seam] [-- <snapshot-update.sh op> ...]"
STORY="$1"; FROM="$2"; TO="$3"; TEAMMATE="$4"; shift 4
NO_SEAM=0; WT=""
while [ "$#" -gt 0 ]; do
  case "$1" in
    --no-seam) NO_SEAM=1; shift ;;
    --worktree) [ "$#" -ge 2 ] && [ -n "$2" ] || refuse "--worktree needs a directory"; WT="$2"; shift 2 ;;
    *) break ;;
  esac
done
for v in "$STORY" "$FROM" "$TO" "$TEAMMATE"; do
  case "$v" in '' | *[!A-Za-z0-9._-]*) refuse "'$v' is not a plain token (letters, digits, . _ -)" ;; esac
done
if [ "$#" -gt 0 ]; then
  [ "$1" = "--" ] || refuse "extra ops follow a literal --; got '$1'"
  shift
fi

# --- AI_DLC_ROOT ------------------------------------------------------------
# Resolve the project root by walking UP for a marker, never by a fixed number of `..` hops
# (distribution, consumer scripts/ai-dlc/, and older consumer layouts all run this script).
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
ST_SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ST_ROOT="${AI_DLC_PROJECT_ROOT:-}"
[ -n "$ST_ROOT" ] || ST_ROOT="$(ai_dlc_resolve_root "$ST_SCRIPT_DIR" || true)"
[ -n "$ST_ROOT" ] || ST_ROOT="${CLAUDE_PROJECT_DIR:-}"
[ -n "$ST_ROOT" ] || ST_ROOT="$(ai_dlc_resolve_root "$(pwd)" || true)"
ST_ROOT="${ST_ROOT:-/nonexistent}"
# --- end AI_DLC_ROOT --------------------------------------------------------
[ -d "$ST_ROOT" ] || refuse "no project root: none found above $ST_SCRIPT_DIR or $(pwd); set AI_DLC_PROJECT_ROOT"
ROOT="$ST_ROOT"
STATE="$ROOT/${AI_DLC_STATE_DIR:-_bmad-output}"
case "${AI_DLC_STATE_DIR:-}" in /*) STATE="$AI_DLC_STATE_DIR" ;; esac
SNAP="$STATE/pipeline-snapshot.md"
SU="$SELF_DIR/snapshot-update.sh"
[ -f "$SU" ] || refuse "snapshot-update.sh is not beside this program ($SELF_DIR)"
[ -f "$SNAP" ] || refuse "no snapshot at $SNAP"

# --- --worktree: sync the two views in the story's worktree, BEFORE the snapshot write ------------------
if [ -n "$WT" ]; then
  SSH="$SELF_DIR/sprint-status.sh"
  [ -f "$SSH" ] || refuse "sprint-status.sh is not beside this program ($SELF_DIR)"
  [ -d "$WT" ] || refuse "--worktree $WT is not a directory"
  WT="$(cd "$WT" && pwd)"
  git -C "$WT" rev-parse --git-dir > /dev/null 2>&1 || refuse "--worktree $WT is not a git worktree"
  VW_IMPL="_bmad-output/implementation-artifacts/sprint-status.yaml"
  VW_PLAN="_bmad-output/planning-artifacts/sprint-status.yaml"
  LOCK="$(git -C "$WT" rev-parse --git-path index.lock)"
  case "$LOCK" in /*) ;; *) LOCK="$WT/$LOCK" ;; esac
  [ ! -e "$LOCK" ] || refuse "$LOCK exists; a git process is running in $WT (not retried)"
  LS="$(bash "$SSH" list-stories --resolved --root "$WT" 2> /dev/null)" || refuse "sprint-status.sh list-stories --resolved failed in $WT; cannot locate the story file for '$STORY'"
  # <story-id> is a yaml entry key verbatim, else `s<N>-<e>-<i>` or `<e>.<i>` / `<e>-<i>`, matched to the ONE entry whose
  # story file basename is `story-<e>-<i>.md` or starts `story-<e>-<i>-` (bounded: 1-1 never matches 1-10).
  SKEY="$(printf '%s\n' "$LS" | awk -F'\t' -v k="$STORY" '$1 == k { print $1; exit }')"
  if [ -z "$SKEY" ]; then
    IDX="$(printf '%s' "$STORY" | sed -E 's/^s[0-9]+-//; s/\./-/')"
    case "$IDX" in
      *[!0-9-]* | -* | *- | *-*-* | '') refuse "story '$STORY' is no entry key of $WT and not an <e>.<i> or s<N>-<e>-<i> id" ;;
      *-*) ;;
      *) refuse "story '$STORY' is no entry key of $WT and not an <e>.<i> or s<N>-<e>-<i> id" ;;
    esac
    SKEY="$(printf '%s\n' "$LS" | awk -F'\t' -v b="story-$IDX" '{ n = split($4, a, "/"); f = a[n]; if (f == b ".md" || index(f, b "-") == 1) print $1 }')"
    case "$SKEY" in
      '') refuse "story '$STORY' matches no entry of the implementation view of $WT" ;;
      *$'\n'*) refuse "story '$STORY' matches more than one entry of the implementation view of $WT" ;;
    esac
  fi
  SF="$(printf '%s\n' "$LS" | awk -F'\t' -v k="$SKEY" '$1 == k { print $4; exit }')"
  case "$SF" in '' | -) refuse "story '$STORY' does not resolve to one story file under the implementation view of $WT" ;; esac
  DIRTY="$(git -C "$WT" status --porcelain --untracked-files=all -- "$SF" "$VW_IMPL" "$VW_PLAN")" || refuse "git status failed in $WT"
  [ -z "$DIRTY" ] || refuse "uncommitted or untracked change in $WT, nothing written: $(printf '%s' "$DIRTY" | tr '\n' ';')"
  DOUT="$(bash "$SSH" derive-stories --story "$SKEY" --root "$WT" 2>&1)"; drc=$?
  [ "$drc" -eq 0 ] || { printf '%s\n' "$DOUT" >&2; printf 'story-transition.sh: derive-stories exited %s in %s; no snapshot row written; it may have changed the views: git -C %s checkout -- %s %s\n' "$drc" "$WT" "$WT" "$VW_IMPL" "$VW_PLAN" >&2; exit 1; }
  CHANGED=()
  for v in "$VW_IMPL" "$VW_PLAN"; do
    git -C "$WT" diff --quiet -- "$v" || CHANGED+=("$v")
  done
  if [ "${#CHANGED[@]}" -gt 0 ]; then
    git -C "$WT" commit --only -q -m "sprint-status: sync views for story $STORY" -- "${CHANGED[@]}" > /dev/null || { printf 'story-transition.sh: committing the view files in %s failed; no snapshot row written; the views are changed: git -C %s checkout -- %s\n' "$WT" "$WT" "${CHANGED[*]}" >&2; exit 1; }
  fi
fi

TS="$(date -u +%Y-%m-%dT%H:%MZ)"
bash "$SU" --snapshot "$SNAP" --activity "$TS story $STORY $FROM->$TO ($TEAMMATE)" "$@"
rc=$?
[ "$rc" -eq 0 ] || { printf 'story-transition.sh: snapshot-update.sh exited %s; Seam C not evaluated\n' "$rc" >&2; exit "$rc"; }

[ "$NO_SEAM" -eq 0 ] || exit 0

# Seam C, preconditions 1-3.
settings_env() {
  [ -f "$ROOT/.claude/settings.json" ] || return 0
  command -v jq > /dev/null 2>&1 || return 0
  jq -r --arg k "$1" '.env[$k] // empty' "$ROOT/.claude/settings.json" 2> /dev/null
}
MODE="$(settings_env AI_DLC_AUTO_HANDOFF_MODE)"
EXCL="$(settings_env AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED)"
case "$MODE" in
  safe-seam) ;;
  deploy-only) echo "SEAM-C: CONTINUE mode deploy-only reaches Seam A only"; exit 0 ;;
  *) echo "SEAM-C: CONTINUE auto_handoff_mode is off (AI_DLC_AUTO_HANDOFF_MODE='${MODE}')"; exit 0 ;;
esac
case ",$(printf '%s' "$EXCL" | tr -d ' ')," in
  *,C,*) echo "SEAM-C: CONTINUE Seam C is in AI_DLC_AUTO_HANDOFF_SEAMS_EXCLUDED"; exit 0 ;;
esac
echo "SEAM-C: FIRE"
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
stt_main "$@"
