#!/usr/bin/env bash
# held-stories/run.sh -- drive the REAL validate-held-stories.sh, through the REAL sibling
# `sprint-status.sh list-stories`, against seeded sprint worlds.
#
# THE SUBJECT (BL-839). On the reference consumer's s320 the lead held stories 2.1 and 2.2 behind a
# tolerance amendment that never landed. The hold lived only in the lead's context; nothing at a
# wave join or at implementation's exit saw two ready-for-dev stories that were neither in flight nor
# held. The validator's grammar and contract are in its own header; this fixture does not restate
# them.
#
# ARMS (every world is a fresh root; stories 1.1 done, 1.3 and 2.1 ready-for-dev, file stems carry
# `<epic>-<index>` and the yaml keys are story-320-<M>, so the two spellings differ):
#   h1   the s320 shape: 1.3 dispatched (an In-Flight row whose DELIVERABLE carries its file stem),
#        2.1 held by yaml key -> exit 0 and the OK line names 3 stories
#   h2   h1 with the hold line deleted -> exit 1, UNACCOUNTED story-320-4 (2.1)
#   p1-p5 the account is owed only at implementation.md (BL-1297): h2 at stories-test-strategy.md -> exit 0 (p1);
#        the line absent (p2), decorated (p4) or empty (p5) -> exit 1, UNACCOUNTED (fail closed); the h1 hold at
#        stories-test-strategy.md is not STALE-HOLD (p3); e1p is e1 at stories-test-strategy.md, no MISSING-HOLD
#   f1   h1 with a fence inside Open Items holding a `- held:` line and `## Notes`, the hold after it -> exit 0
#   h3   2.1 moved to review, hold kept -> exit 1, STALE-HOLD story-320-4 (2.1)
#   h4   a hold line with no `since` -> exit 1, MALFORMED-HOLD
#   h5   no snapshot -> exit 2; also no `## Open Items` -> exit 2, an unclosed code fence -> exit 2, and no yaml (list-stories exit 2) -> exit 2
#   g1-g4 --gate-population: an authorized hold reads HELD once for two hold lines, an unnamed one HELD-UNRULED (g1);
#        an archived authorization rules 2.1 and `story 1.30` does not rule 1.3
#        (g2); no pending.md -> exit 2 (g3); an S319 entry naming 2.1 and an S320 one naming 2.1.3 rule neither hold, an
#        unbulleted held: line in graph's s326 shape is a hold (HELD-UNRULED for 1.3, HELD for 2.2 an S320 entry names),
#        an unbulleted one with no `since` is MALFORMED-HOLD (g4)
#   h6   1.3 accounted by a row whose ROLE names `story 1.3` -> exit 0
#   h6b  the row names `story 1.30` instead -> exit 1, UNACCOUNTED story-320-3 (1.3) (boundary near-miss)
#   h6n  1.3 dispatched in spawn-ledger.jsonl only, no row, no hold -> exit 1, UNACCOUNTED (the ledger is never read)
#   h7   the 2.1 hold is 16h old -> exit 1, AGED-HOLD story-320-4 (2.1) 16h (the amendment that never lands)
#   h7n  the 2.1 hold is 1h old -> exit 0
#   h8   a wave-2 story 2.2 held `until 1.3 passes gate 3` -> exit 0, 4 stories
#   h9   `held: 2.1 ...` matches yaml key story-320-4 whose file is story-2-1-*.md -> exit 0
#   h0   a `stories:` key with no entries (list-stories exit 0, empty output) -> exit 0, 0 stories
#   s3   BL-1015, the sub-step site: the sibling snapshot-update.sh writes one --activity line into the
#        h2 world -> the line is written, exit 0, and its output carries UNACCOUNTED story-320-4 (2.1)
#        and the WAS-written line
#   s3n  the same write into the h1 world -> exit 0 and the OK line, no UNACCOUNTED
#   u1-u16 content holds (BL-1186 1a), each named in the spec list below; u-worlds are git repositories
#        whose dev worktrees and lead records are seeded in dispatch-story.sh's form
#   S1   implementation.md section 7 carries the validator's invocation line and its STALE-HOLD exit-block
#   S2   ai-dlc-recover.sh's verification turn names every `held:` Open Item
set -uo pipefail

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
VAL=""; SS=""; SCHEMA=""; SU=""; VAB=""
for d in "$ROOT/core/scripts" "$ROOT/scripts/ai-dlc"; do
  if [ -f "$d/validate-held-stories.sh" ] && [ -f "$d/sprint-status.sh" ] && [ -f "$d/snapshot-update.sh" ] && [ -f "$d/validate-artifact-budget.sh" ]; then
    VAL="$d/validate-held-stories.sh"; SS="$d/sprint-status.sh"; SU="$d/snapshot-update.sh"; VAB="$d/validate-artifact-budget.sh"; break
  fi
done
for s in "$ROOT/core/schemas/sprint-status.json" "$ROOT/.claude/schemas/sprint-status.json"; do
  [ -f "$s" ] && { SCHEMA="$s"; break; }
done
[ -n "$VAL" ] && [ -n "$SCHEMA" ] || { echo "FIXTURE ERROR: validate-held-stories.sh, sprint-status.sh, snapshot-update.sh, validate-artifact-budget.sh and sprint-status.json not found together in either layout" >&2; exit 2; }
# The sibling resolves its schema script-relative first; a mutant copy carries schemas/ beside it,
# and the override makes both layouts read the one schema this fixture resolved.
export AI_DLC_SPRINT_STATUS_SCHEMA="$SCHEMA"

WORK="$(mktemp -d "${TMPDIR:-/tmp}/held-stories.XXXXXX")" || exit 2
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }

# IN PROCESS (BL-878). validate-held-stories.sh and snapshot-update.sh are the two top-level subjects, loaded once each and
# asked through inproc_run (vhs_drive, snu_drive). Every nested start they make (snapshot-update.sh starts the budget
# validator and the held-stories validator, which starts sprint-status.sh) goes through the `bash` shim below, which runs
# the subject's entry in a subshell made fresh the way inproc_run makes one. A core fixture ships ahead of its subjects: a
# subject with neither the `<p>_main() {` line nor the column-0 source guard predates the wrap and SKIPs (FIXTURE BROKEN in
# the distribution); exactly one half FAILs; an unreadable subject is FIXTURE ERROR.
hs_halves() { # <file> <entry> -> "<def><guard>"
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
hs_pre=""
hs_gate() { # hs_gate <file>:<entry> -- one call line per wrapped subject, so each carries its own gate
  local _s="$1" _h
  _h="$(hs_halves "${_s%%:*}" "${_s##*:}")" || exit 2
  case "$_h" in
    11) : ;;
    00) hs_pre="$hs_pre ${_s%%:*}" ;;
    *) bad "${_s%%:*} carries one half of the in-process wrap (${_s##*:} line, column-0 source guard: $_h) -- a respelled subject this fixture cannot drive"
       report_end held-stories ;;
  esac
}
hs_gate "$VAL:vhs_main"
hs_gate "$SS:ss_main"
hs_gate "$SU:snu_main"
hs_gate "$VAB:vab_main"
if [ -n "$hs_pre" ]; then echo "SKIP: subject predates the in-process wrap:$hs_pre"; fx_skip_exit "$HERE"; fi
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$VAL" "$SS" "$SCHEMA"
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$SU" "$VAB"

. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }
export FX_VAB="$VAB" FX_VHS="$VAL" FX_SS="$SS" FX_SU="$SU" # exported: inproc_run keeps exported variables and drops the rest
bash() { # a subject's own `bash <sibling>` start of one of the three validators runs its entry in a fresh-options subshell; any other start is real
  # Arm e6 evaluates the printed `bash scripts/ai-dlc/snapshot-update.sh ...` line in a consumer-layout world: that spelling sources
  # the INSTALLED copy and is logged as one pass of the repository's snapshot-update.sh; the budget validator the installed copy
  # starts from its own directory is routed the same way.
  local _p="${1:-}" _e=""
  case "$_p" in
    "$FX_VAB") _e=vab_main ;;
    "$FX_VHS") _e=vhs_main ;;
    "$FX_SS") _e=ss_main ;;
    scripts/ai-dlc/snapshot-update.sh) _e=snu_main ;;
    */scripts/ai-dlc/validate-artifact-budget.sh) _e=vab_main ;;
    "${FX_VHS%/*}/timed-decision.sh") [ "${*:2}" = "verify ${FX_TIMED:-}" ] && { echo "MATCH"; return 0; }; echo "TIMED-UNBOUND ${*:2}"; return 2 ;;
  esac
  if [ -z "$_e" ]; then command bash "$@"; return; fi
  shift
  (
    _x=" $(compgen -e) "; _x="${_x//$'\n'/ }"
    for _v in $(compgen -v); do
      case "$_x" in *" $_v "*) continue ;; esac
      case "$_v" in
        _x|_v|_e|_p) continue ;;
        BASH|BASH_*|BASHOPTS|BASHPID|COMP_WORDBREAKS|DIRSTACK|EUID|FUNCNAME|GROUPS|HISTCMD|HOSTNAME|HOSTTYPE) continue ;;
        IFS|LINENO|MACHTYPE|OPTERR|OPTIND|OSTYPE|PIPESTATUS|PPID|PS4|PWD|OLDPWD|RANDOM|SECONDS|SHELL|SHELLOPTS) continue ;;
        SHLVL|TERM|UID|_) continue ;;
      esac
      unset "$_v" 2>/dev/null
    done
    OPTIND=1; set +eufx +o pipefail; hash -r
    case "$_e" in
      vab_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && vab_main "$@" ;;
      vhs_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && vhs_main "$@" ;;
      ss_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && ss_main "$@" ;;
      snu_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$FX_SU"; unset -f fx_inproc; . "$_p" && snu_main "$@" ;;
    esac
  )
}
inproc_load "$VAL" || { echo "FIXTURE ERROR: $VAL defines no vhs_main (not loadable)" >&2; exit 2; }
HS_VHS_FNS="${INPROC_FNS}bash "
inproc_load "$SU" || { echo "FIXTURE ERROR: $SU defines no snu_main (not loadable)" >&2; exit 2; }
HS_SNU_FNS="${INPROC_FNS}bash "
# inproc_run strips every function the loaded subject did not define; use_subj selects which loaded subject is current and
# names the shim with its set (inproc_run then checks the set's definitions are unchanged, and bash is part of it).
use_subj() {
  case "$1" in
    vhs) INPROC_LOADED="$VAL"; INPROC_FNS="$HS_VHS_FNS" ;;
    snu) INPROC_LOADED="$SU"; INPROC_FNS="$HS_SNU_FNS" ;;
  esac
  INPROC_DEFS="$(declare -f $INPROC_FNS)"
}
vhs_drive() { use_subj vhs; inproc_run "$VAL" vhs_main "$@"; } # <validator args> -> its answer, in process
snu_drive() { use_subj snu; inproc_run "$SU" snu_main "$@"; }  # <snapshot-update args> -> its answer, in process

NOW=1793200000
export AI_DLC_NOW="$NOW"
SP="_bmad-output/planning-artifacts/s320/stories"

# world <dir> <2.1 status> [extra yaml entry: 2.2] -> a root with .claude/ and the implementation yaml
world() {
  local w="$1"
  mkdir -p "$w/.claude" "$w/_bmad-output/implementation-artifacts"
  {
    printf 'sprint: 320\nname: "s"\nvariant: carry-over\nstatus: in_progress\nstories:\n'
    printf '  story-320-1:\n    status: done\n    file: %s/story-1-1-a-sweep-row.md\n' "$SP"
    printf '  story-320-3:\n    status: ready-for-dev\n    file: %s/story-1-3-each-dated-monitor.md\n' "$SP"
    printf '  story-320-4:\n    status: %s\n    file: %s/story-2-1-read-one-active-position.md\n' "$2" "$SP"
    [ "${3:-}" = with22 ] && printf '  story-320-5:\n    status: ready-for-dev\n    file: %s/story-2-2-correct-the-aggregator.md\n' "$SP"
  } > "$w/_bmad-output/implementation-artifacts/sprint-status.yaml"
}
# snap <dir> <open-items lines (\n-separated, may be empty)> <in-flight rows (may be empty)> [<current_step_file>]
# The fourth argument defaults to implementation.md; an explicit empty one writes the line with no value, and @absent omits it.
snap() {
  {
    printf '# Pipeline Snapshot\n\n## Pipeline Position\n'
    case "${4-implementation.md}" in
      @absent) ;;
      '') printf -- '- current_step_file:\n' ;;
      *) printf -- '- current_step_file: %s\n' "${4-implementation.md}" ;;
    esac
    printf '\n'
    printf '## Recent Activity\n\n'
    printf '## Open Items\n- fan-out round story-320-3 since 2026-10-27T21:14Z\n'
    [ -n "$2" ] && printf '%s\n' "$2"
    printf '\n## In-Flight Teammates\nteammate | role | deliverable | dispatched-at | status\n--- | --- | --- | --- | ---\n'
    [ -n "$3" ] && printf '%s\n' "$3"
    printf '\n## Context Reminders\n- context_reminders_sent: none\n'
  } > "$1/_bmad-output/pipeline-snapshot.md"
}
# CONTENT HOLDS (BL-1186 1a). gworld <dir> [<2.1 status>] -> world() as a git repository, every file committed: the lead
# checkout. pred_open <dir> <index> [<base ref>] -> the dev worktree <dir>-s320-story-<index> on dev/sprint-320/story-<index>,
# one code commit past its dispatch sha, its deliverable on disk and UNTRACKED (a dev still writing it), and the lead
# record carrying dispatch, worktree and deliverable in dispatch-story.sh's `key: value` form. pred <same args> -> the same
# world with the deliverable committed at the branch tip by the dev's last commit, the worktree clean and still present.
gworld() { world "$1" "${2:-ready-for-dev}"; world_repo "$1" && world_commit "$1" seed; } # world's status is its last test's
pred_open() {
  local w="$1" i="$2" wt="$1-s320-story-$2" d dl
  d="$(world_git -C "$w" rev-parse "${3:-main}")" || return 1
  world_git -C "$w" worktree add -q "$wt" -b "dev/sprint-320/story-$i" "$d" || return 1
  wt="$(cd "$wt" && pwd -P)"; dl="$wt/_bmad-output/implementation-artifacts/s320/dev-$i.md"
  printf 'code %s\n' "$i" > "$wt/code-$i.txt"; world_commit "$wt" "story $i code" || return 1
  mkdir -p "${dl%/*}" "$w/.git/ai-dlc/stories"; printf 'report %s\n' "$i" > "$dl"
  printf 'dispatch: %s\nworktree: %s\ndeliverable: %s\n' "$d" "$wt" "$dl" > "$w/.git/ai-dlc/stories/s320-$i"
}
pred() { pred_open "$@" && world_commit "$1-s320-story-$2" report; }
held_on() { printf -- '- held: %s until %s since %s' "$1" "$2" "$((NOW - 600))"; } # <id> <action> -> a hold line
# EDGE WORLDS (BL-1186 N1). ewld <dir> [<2.1 needs_tip text>] [<2.2 needs_tip text>] -> gworld's shape with the story files on
# disk under s320/stories/; a third argument adds story 2.2 (key story-320-5). Each text is the raw `needs_tip:` frontmatter the
# story file carries, empty for no key.
ewld() {
  local w="$1" d="$1/$SP" f
  if [ "$#" -ge 3 ]; then world "$w" ready-for-dev with22; else world "$w" ready-for-dev; fi
  mkdir -p "$d"
  for f in story-1-1-a-sweep-row story-1-3-each-dated-monitor; do printf -- '---\ntitle: t\n---\nbody\n' > "$d/$f.md"; done
  { printf -- '---\ntitle: t\n'; [ -z "${2:-}" ] || printf '%s\n' "$2"; printf -- '---\nbody\n'; } > "$d/story-2-1-read-one-active-position.md"
  [ "$#" -lt 3 ] || { printf -- '---\ntitle: t\n'; [ -z "$3" ] || printf '%s\n' "$3"; printf -- '---\nbody\n'; } > "$d/story-2-2-correct-the-aggregator.md"
  world_repo "$w" && world_commit "$w" seed
}
T13='dev/sprint-320/story-1-3'
pend_line() { # <index> -> the exact PENDING line of a 2.1 hold on that predecessor, its worktree listed
  printf '%s' "PENDING story-320-4 (2.1) dev/sprint-320/story-$1 the predecessor's report _bmad-output/implementation-artifacts/s320/dev-$1.md is not committed at the branch tip (absent or empty there): wait for the predecessor dev's own commit; commit it yourself only when that dev has reported done and named the report as left uncommitted"
}
one_pending() { [ "$(grep -c '^PENDING ' <<<"$OUT")" = 1 ] && has "$1" && ! grep -q '^UNBLOCKED' <<<"$OUT"; } # <line>
ok_banner() { [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT"; }
last_finding() { local l r=""; while IFS= read -r l; do case "$l" in 'held-stories: '*) ;; *) r="$l" ;; esac; done <<<"$OUT"; printf '%s' "$r"; } # the last line before the banner
U13='UNBLOCKED story-320-4 (2.1) dev/sprint-320/story-1-3'
D13='  run: bash scripts/ai-dlc/dispatch-story.sh s320-2-1 dev/sprint-320/story-1-3'
ROW_DELIV='a18da3c11dffb05ab | ops reads (AC1/2/3) | /w/graph-s320-story-1-3/_bmad-output/implementation-artifacts/s320/dev-report-story-1-3.md | 2026-10-27T19:54:23Z | delivered-reachable'
ROW_21='a2bb3c4d5e6f70811 | ops reads | /w/graph-s320-story-2-1/_bmad-output/implementation-artifacts/s320/dev-report-story-2-1.md | 2026-10-27T19:54:23Z | in-flight'
ROW_ROLE='ae0266c9c421f266a | code-reviewer gate 1 story 1.3 part 1/4 | /w/shards/1.md | 2026-10-27T21:14:47Z | in-flight'
ROW_130='ae0266c9c421f266a | code-reviewer gate 1 story 1.30 part 1/4 | /w/shards/1.md | 2026-10-27T21:14:47Z | in-flight'
HOLD_KEY="- held: story-320-4 until the 2.1 tolerance amendment lands since $((NOW - 600))"

RC=""; OUT=""
drive() { OUT="$(AI_DLC_PROJECT_ROOT="$2" vhs_drive --root "$2" 2>&1)"; RC=$?; }
le() { OUT="$(AI_DLC_PROJECT_ROOT="$1" bash "$SS" list-edges "${@:2}" --root "$1" 2>&1)"; RC=$?; }
has() { grep -qxF -- "$1" <<<"$OUT"; }
# su_drive <validator path> <world>: snapshot-update.sh (in process) writes one
# --activity line into the world's snapshot (the sub-step site's story-transition write)
ACT_LINE='2026-10-27T21:20Z story 2.1 transition observed'
su_drive() {
  OUT="$(AI_DLC_PROJECT_ROOT="$2" snu_drive --snapshot "$2/_bmad-output/pipeline-snapshot.md" --activity "$ACT_LINE" 2>&1)"; RC=$?
  grep -qxF -- "- $ACT_LINE" "$2/_bmad-output/pipeline-snapshot.md"
}

# arm <program> <name> -> builds the arm's world, drives it, sets A_<name>=1 on the expected outcome
arm() {
  local pr="$1" n="$2" w="$WORK/$3-$2"
  case "$n" in
    h1)  world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    h2)  world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV" implementation.md; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-4 (2.1)' && ! grep -q 'story-320-3' <<<"$OUT" ;;
    p1)  world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV" stories-test-strategy.md; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! grep -q 'UNACCOUNTED' <<<"$OUT" ;;
    p2)  world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV" @absent; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-4 (2.1)' ;;
    p3)  world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_DELIV" stories-test-strategy.md; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! grep -q 'STALE-HOLD' <<<"$OUT" ;;
    p4)  world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV" 'implementation.md (Story 2.1)'; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-4 (2.1)' ;;
    p5)  world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV" ''; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-4 (2.1)' ;;
    f1)  world "$w" ready-for-dev; snap "$w" '```text'$'\n''- held: story-320-9 until x since 1'$'\n''## Notes'$'\n''```'$'\n'"$HOLD_KEY" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! grep -q 'UNACCOUNTED\|MALFORMED-HOLD' <<<"$OUT" ;;
    h3)  world "$w" review; snap "$w" "$HOLD_KEY" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'STALE-HOLD story-320-4 (2.1)' ;;
    h4)  world "$w" ready-for-dev; snap "$w" "- held: story-320-4 until the 2.1 tolerance amendment lands" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'MALFORMED-HOLD - held: story-320-4 until the 2.1 tolerance amendment lands' ;;
    h6)  world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_ROLE"; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    h6b) world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_130"; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-3 (1.3)' ;;
    h6n) world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" ""
         printf '{"agent_id":"a18da3c11dffb05ab","role":"dev","story":"story-1-3","deliverable":"dev-report-story-1-3.md"}\n' > "$w/_bmad-output/spawn-ledger.jsonl"
         drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-3 (1.3)' ;;
    h7)  world "$w" ready-for-dev; snap "$w" "- held: story-320-4 until the 2.1 tolerance amendment lands since $((NOW - 16 * 3600))" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'AGED-HOLD story-320-4 (2.1) 16h' ;;
    h7n) world "$w" ready-for-dev; snap "$w" "- held: story-320-4 until the 2.1 tolerance amendment lands since $((NOW - 3600))" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    h8)  world "$w" ready-for-dev with22
         snap "$w" "$HOLD_KEY"$'\n'"- held: story-320-5 until 1.3 passes gate 3 since $((NOW - 600))" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 4 stories' <<<"$OUT" ;;
    h0)  mkdir -p "$w/.claude" "$w/_bmad-output/implementation-artifacts"
         printf 'sprint: 321\nname: "s"\nvariant: carry-over\nstatus: in_progress\nstories:\n' > "$w/_bmad-output/implementation-artifacts/sprint-status.yaml"
         snap "$w" "" ""; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 0 stories' <<<"$OUT" ;;
    h9)  world "$w" ready-for-dev; snap "$w" "- held: 2.1 until the 2.1 tolerance amendment lands since $((NOW - 600))" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    s3)  world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV"; su_drive "$pr" "$w" \
           && [ "$RC" = 0 ] && has 'UNACCOUNTED story-320-4 (2.1)' \
           && grep -q '^snapshot-update: the snapshot WAS written; do not re-run this call' <<<"$OUT" ;;
    s3n) world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_DELIV"; su_drive "$pr" "$w" \
           && [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! grep -q 'UNACCOUNTED' <<<"$OUT" ;;
    u12) gworld "$w" && pred_open "$w" 1-3 && snap "$w" "$(held_on story-320-4 "$T13")" "$ROW_DELIV" && drive "$pr" "$w"
         ok_banner && one_pending "$(pend_line 1-3)" ;;
    u1)  OUT=""; RC=""; w="$WORK/$3-u12"; world_commit "$w-s320-story-1-3" report && drive "$pr" "$w"
         [ "$RC" = 1 ] && has "$U13" && has "$D13" \
           && has "  run: bash scripts/ai-dlc/snapshot-update.sh --close-item 'held: story-320-4 until dev/sprint-320/story-1-3 since '" ;;
    u2)  gworld "$w" && pred "$w" 1-3 && world_git -C "$w" worktree remove "$w-s320-story-1-3" \
           && snap "$w" "$(held_on s320-2-1 dev/sprint-320/story-1-3)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has "$U13" && has "$D13" \
           && has "  run: bash scripts/ai-dlc/snapshot-update.sh --close-item 'held: s320-2-1 until dev/sprint-320/story-1-3 since '" ;;
    u3)  gworld "$w" && pred "$w" 1-3 \
           && snap "$w" "$(held_on story-320-4 dev/sprint-320/story-1-3)"$'\n'"$(held_on 2.1 'the gas probe passes')" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    u4)  gworld "$w" && snap "$w" "$(held_on story-320-4 dev/sprint-320/story-1-3)"$'\n'"$(held_on story-320-3 'the gas probe passes')" "" && drive "$pr" "$w"
         [ "$RC" = 0 ] && has 'edges: PENDING -- no story declares needs_tip' && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" \
           && ! grep -q 'HOLD-UNEVALUABLE\|^UNBLOCKED' <<<"$OUT" ;;
    u4r) gworld "$w" && snap "$w" "$(held_on story-320-4 dev/sprint-320/story-1-3)"$'\n'"$(held_on story-320-3 'the gas probe passes')" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && grep -q '^HOLD-UNEVALUABLE story-320-4 (2.1) dev/sprint-320/story-1-3 no dispatch record at ' <<<"$OUT" && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    u4n) gworld "$w" && pred "$w" 1-3 && grep -v '^deliverable:' "$w/.git/ai-dlc/stories/s320-1-3" > "$w/rec.tmp" && mv "$w/rec.tmp" "$w/.git/ai-dlc/stories/s320-1-3" \
           && snap "$w" "$(held_on story-320-4 dev/sprint-320/story-1-3)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && grep -q '^HOLD-UNEVALUABLE story-320-4 (2.1) dev/sprint-320/story-1-3 the dispatch record .* carries no deliverable: line; the record needs both worktree: <path> (the predecessor worktree) and deliverable: <path> (copied from the predecessor brief Deliverable: line), the second below the first' <<<"$OUT" && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    e1)  cp -R "$WORK/ew-base" "$w" && snap "$w" "" "$ROW_DELIV" implementation.md && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'MISSING-HOLD story-320-4 story-320-3' \
           && has "  run: bash scripts/ai-dlc/snapshot-update.sh --open-item 'held: story-320-4 until $T13 since $NOW'" \
           && ! has 'edges: PENDING -- no story declares needs_tip' ;;
    e1p) cp -R "$WORK/ew-base" "$w" && snap "$w" "" "$ROW_DELIV" stories-test-strategy.md && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! has 'edges: PENDING -- no story declares needs_tip' \
           && ! grep -q 'MISSING-HOLD\|UNACCOUNTED' <<<"$OUT" ;;
    e1n) cp -R "$WORK/ew-base" "$w" && mkdir -p "$w/.git/ai-dlc/stories" && printf 'dispatch: %s\n' "$(world_git -C "$w" rev-parse main)" > "$w/.git/ai-dlc/stories/s320-2-1" \
           && snap "$w" "" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! has 'edges: PENDING -- no story declares needs_tip' && ! grep -q 'MISSING-HOLD' <<<"$OUT" ;;
    e1r) cp -R "$WORK/ew-base" "$w" && snap "$w" "" "$ROW_DELIV"$'\n'"$ROW_21" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! has 'edges: PENDING -- no story declares needs_tip' && ! grep -q 'MISSING-HOLD' <<<"$OUT" ;;
    e1h) cp -R "$WORK/ew-base" "$w" && snap "$w" "$(held_on story-320-4 "$T13")"$'\n'"$(held_on story-320-3 'the gas probe passes')" "" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! has 'edges: PENDING -- no story declares needs_tip' \
           && ! grep -q 'MISSING-HOLD\|UNDECLARED-HOLD\|HOLD-UNEVALUABLE' <<<"$OUT" ;;
    e6)  OUT=""; RC=1; cp -R "$WORK/ew-base" "$w" && mkdir -p "$w/scripts/ai-dlc" && cp "${SU%/*}"/*.sh "$w/scripts/ai-dlc/" && snap "$w" "$(held_on story-320-3 'the gas probe passes')" "" && le "$w" --holds && [ "$RC" = 0 ] \
           && ( cd "$w" && export AI_DLC_PROJECT_ROOT="$w" && eval "$OUT" ) > "$WORK/e6.run" 2>&1 \
           && grep -qxF -- "- held: story-320-4 until $T13 since $NOW" "$w/_bmad-output/pipeline-snapshot.md" && drive "$pr" "$w"
         [ "$RC" = 0 ] && ! grep -q 'MISSING-HOLD' <<<"$OUT" && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    e2)  cp -R "$WORK/ew-base" "$w" && snap "$w" "$(held_on story-320-4 "$T13")"$'\n'"$(held_on story-320-4 dev/sprint-320/story-1-1)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNDECLARED-HOLD story-320-4 dev/sprint-320/story-1-1' \
           && has "  run: bash scripts/ai-dlc/snapshot-update.sh --close-item 'held: story-320-4 until dev/sprint-320/story-1-1 since '" \
           && ! grep -q 'UNDECLARED-HOLD story-320-4 dev/sprint-320/story-1-3' <<<"$OUT" ;;
    e2x) cp -R "$WORK/ew-base" "$w" && snap "$w" "$(held_on story-320-4 "$T13")"$'\n'"$(held_on story-320-4 dev/sprint-319/story-1-3)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNDECLARED-HOLD story-320-4 dev/sprint-319/story-1-3' \
           && has "  run: bash scripts/ai-dlc/snapshot-update.sh --close-item 'held: story-320-4 until dev/sprint-319/story-1-3 since '" ;;
    e3)  cp -R "$WORK/ew-none" "$w" && snap "$w" "$HOLD_KEY" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 0 ] && has 'edges: PENDING -- no story declares needs_tip' && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    e4)  cp -R "$WORK/ew-two" "$w" && snap "$w" "$(held_on story-320-4 'the gas probe passes')"$'\n'"$(held_on story-320-5 "$T13")"$'\n'"$(held_on story-320-3 'the gas probe passes')" "" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 4 stories' <<<"$OUT" && ! has 'edges: PENDING -- no story declares needs_tip' \
           && ! grep -q 'MISSING-HOLD\|UNDECLARED-HOLD' <<<"$OUT" ;;
    e4n) cp -R "$WORK/ew-two" "$w" && snap "$w" "$(held_on story-320-4 'the gas probe passes')" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'MISSING-HOLD story-320-5 story-320-3' ;;
    e5)  ewld "$w" $'needs_tip:\n  - 1.3' && snap "$w" "$HOLD_KEY" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && [[ "$(last_finding)" == 'EDGE-INVALID story-320-4: needs_tip in story-2-1-read-one-active-position.md is not one single-line'* ]] \
           && grep -q '^held-stories: FAIL' <<<"$OUT" ;;
    u5)  gworld "$w" && pred "$w" 1-3 && pred "$w" 1-1 \
           && snap "$w" "$(held_on 2.1 'dev/sprint-320/story-1-3, dev/sprint-320/story-1-1')" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'NEEDS-MERGE story-320-4 (2.1) dev/sprint-320/story-1-3,dev/sprint-320/story-1-1' && ! grep -q 'dispatch-story' <<<"$OUT" ;;
    u5n) gworld "$w" && pred "$w" 1-3 && pred "$w" 1-1 dev/sprint-320/story-1-3 \
           && snap "$w" "$(held_on 2.1 'dev/sprint-320/story-1-3, dev/sprint-320/story-1-1')" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNBLOCKED story-320-4 (2.1) dev/sprint-320/story-1-3,dev/sprint-320/story-1-1' \
           && has '  run: bash scripts/ai-dlc/dispatch-story.sh s320-2-1 dev/sprint-320/story-1-1' ;;
    u6)  world "$w" draft; snap "$w" "" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-4 (2.1)' ;;
    u6r) gworld "$w" draft && mkdir -p "$w/.git/ai-dlc/stories" && printf 'dispatch: %s\n' "$(world_git -C "$w" rev-parse main)" > "$w/.git/ai-dlc/stories/s320-2-1" \
           && snap "$w" "" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    u6g) gworld "$w" draft && mkdir -p "$w/.git/ai-dlc/stories" && printf 'dispatch: %s\n' "$(world_git -C "$w" rev-parse main)" > "$w/.git/ai-dlc/stories/s321-2-1" \
           && snap "$w" "" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNACCOUNTED story-320-4 (2.1)' ;;
    u6n) world "$w" draft; snap "$w" "" "$ROW_DELIV" stories-test-strategy.md; drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" ;;
    u7)  gworld "$w" && pred "$w" 1-10 && world_git -C "$w" branch dev/sprint-320/story-1-1 main \
           && printf 'dispatch: %s\nworktree: %s\ndeliverable: %s\n' "$(world_git -C "$w" rev-parse main)" "$w-s320-story-1-1" "$w-s320-story-1-1/_bmad-output/implementation-artifacts/s320/dev-1-1.md" > "$w/.git/ai-dlc/stories/s320-1-1" \
           && snap "$w" "$(held_on story-320-4 dev/sprint-320/story-1-1)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    u8)  gworld "$w" && pred "$w" 1-3 && printf 'edited\n' >> "$w-s320-story-1-3/code-1-3.txt" \
           && snap "$w" "$(held_on story-320-4 dev/sprint-320/story-1-3)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 0 ] && grep -q '^held-stories: OK -- 3 stories' <<<"$OUT" && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    u8p) gworld "$w" && pred_open "$w" 1-3 && printf 'edited\n' >> "$w-s320-story-1-3/code-1-3.txt" \
           && snap "$w" "$(held_on story-320-4 "$T13")" "$ROW_DELIV" && drive "$pr" "$w"
         ok_banner && ! grep -q '^UNBLOCKED\|^PENDING ' <<<"$OUT" ;;
    u9)  world "$w" ready-for-dev; snap "$w" "$HOLD_KEY"$'\n'"$(held_on 9.9 'the 9.9 amendment')" "$ROW_DELIV"; drive "$pr" "$w"
         [ "$RC" = 1 ] && has "MALFORMED-HOLD $(held_on 9.9 'the 9.9 amendment')" ;;
    u10) gworld "$w" && pred "$w" 1-3 && world_git -C "$w" worktree remove "$w-s320-story-1-3" \
           && world_git -C "$w" branch dev/sprint-319/story-1-3 dev/sprint-320/story-1-3 && cp "$w/.git/ai-dlc/stories/s320-1-3" "$w/.git/ai-dlc/stories/s319-1-3" \
           && snap "$w" "$(held_on story-320-4 dev/sprint-319/story-1-3)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'UNBLOCKED story-320-4 (2.1) dev/sprint-319/story-1-3' \
           && has '  run: bash scripts/ai-dlc/dispatch-story.sh s320-2-1 dev/sprint-319/story-1-3' ;;
    u11) gworld "$w" && pred "$w" 1-3 && world_git -C "$w" worktree remove --force "$w-s320-story-1-3" && world_git -C "$w" branch -D dev/sprint-320/story-1-3 > /dev/null \
           && snap "$w" "$(held_on story-320-4 dev/sprint-320/story-1-3)" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has 'HOLD-UNEVALUABLE story-320-4 (2.1) dev/sprint-320/story-1-3 the branch is gone and _bmad-output/implementation-artifacts/s320/dev-1-3.md is not in the lead checkout HEAD' \
           && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    u13) gworld "$w" && pred "$w" 1-3 && pred_open "$w" 1-1 \
           && snap "$w" "$(held_on 2.1 "$T13,dev/sprint-320/story-1-1")" "$ROW_DELIV" && drive "$pr" "$w"
         ok_banner && one_pending "$(pend_line 1-1)" ;;
    u14) gworld "$w" && pred_open "$w" 1-3 && world_git -C "$w" worktree remove --force "$w-s320-story-1-3" \
           && snap "$w" "$(held_on story-320-4 "$T13")" "$ROW_DELIV" && drive "$pr" "$w"
         ok_banner && one_pending "$(pend_line 1-3); no worktree is present for the branch: restore the report, or decide MET by hand" ;;
    u15) gworld "$w" && pred "$w" 1-3 && grep -v '^worktree:' "$w/.git/ai-dlc/stories/s320-1-3" > "$w/rec.tmp" && mv "$w/rec.tmp" "$w/.git/ai-dlc/stories/s320-1-3" \
           && snap "$w" "$(held_on story-320-4 "$T13")" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && grep -q '^HOLD-UNEVALUABLE story-320-4 (2.1) dev/sprint-320/story-1-3 the dispatch record .* deliverable: line (.*/dev-1-3.md) is not below its worktree: line (none); the record needs both worktree: <path>' <<<"$OUT" && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    u16n) gworld "$w" && pred "$w" 1-3 && world_git -C "$w" merge -q --ff-only "$T13" && world_git -C "$w" worktree remove "$w-s320-story-1-3" && world_git -C "$w" branch -d "$T13" > /dev/null \
           && snap "$w" "$(held_on story-320-4 "$T13")" "$ROW_DELIV" && drive "$pr" "$w"
         [ "$RC" = 1 ] && has "$U13" && has '  run: bash scripts/ai-dlc/dispatch-story.sh s320-2-1 main' ;;
    u16) OUT=""; RC=""; w="$WORK/$3-u16n"; grep -v '^worktree:' "$w/.git/ai-dlc/stories/s320-1-3" > "$w/rec.tmp" && mv "$w/rec.tmp" "$w/.git/ai-dlc/stories/s320-1-3" && drive "$pr" "$w"
         [ "$RC" = 1 ] && grep -q '^HOLD-UNEVALUABLE story-320-4 (2.1) dev/sprint-320/story-1-3 the dispatch record .* deliverable: line (.*/dev-1-3.md) is not below its worktree: line (none); the record needs both worktree: <path>' <<<"$OUT" && ! grep -q '^UNBLOCKED' <<<"$OUT" ;;
    *)   return 1 ;;
  esac
}

ewld "$WORK/ew-base" 'needs_tip: [1.3]' && ewld "$WORK/ew-none" '' && ewld "$WORK/ew-two" '' 'needs_tip: [story-320-3]' \
  || { echo "FIXTURE BROKEN: cannot build the edge worlds" >&2; exit 2; }
echo "held-stories:"
echo "  subject: $VAL"

for spec in \
  "h1|the s320 shape (1.3 by a row's deliverable stem, 2.1 held by key) is clean" \
  "h2|the hold deleted reports UNACCOUNTED story-320-4 (2.1) and nothing for the dispatched 1.3" \
  "p1|the h2 world at current_step_file stories-test-strategy.md owes no account: OK, no UNACCOUNTED" \
  "p2|the h2 world with no current_step_file line fails closed: UNACCOUNTED story-320-4 (2.1)" \
  "p3|the h1 world (2.1 held, ready-for-dev) at stories-test-strategy.md is not STALE-HOLD" \
  "p4|the h2 world at a decorated 'implementation.md (Story 2.1)' fails closed: UNACCOUNTED story-320-4 (2.1)" \
  "p5|the h2 world with an empty current_step_file value fails closed: UNACCOUNTED story-320-4 (2.1)" \
  "f1|a fenced held: line and a fenced ## Notes inside Open Items are not read; the h1 hold after the fence is: OK" \
  "h3|a hold on a story at review reports STALE-HOLD" \
  "h4|a hold with no since is MALFORMED-HOLD" \
  "h6|a row whose role names story 1.3 accounts it" \
  "h6b|a row naming story 1.30 does not account 1.3" \
  "h6n|a ledger-only dispatch is still UNACCOUNTED" \
  "h7|a 16h-old hold reports AGED-HOLD 16h" \
  "h7n|a 1h-old hold is quiet" \
  "h8|a wave-2 story held until 1.3 passes gate 3 is accounted" \
  "h9|held: 2.1 matches yaml key story-320-4 through its file stem" \
  "h0|a sprint with no story entries (list-stories exit 0, empty) is clean with 0 stories" \
  "s3|snapshot-update.sh --activity on the h2 world writes the line, exits 0 and prints UNACCOUNTED story-320-4 (2.1)" \
  "s3n|snapshot-update.sh --activity on the h1 world writes the line and prints the OK line, no UNACCOUNTED" \
  "u12|a content hold whose predecessor has a code commit past dispatch, a clean tracked tree and its report on disk UNTRACKED prints the exact PENDING line, no UNBLOCKED, exit 0 and OK" \
  "u1|the u12 world after the report is added and committed, nothing else changed, prints UNBLOCKED and its two commands" \
  "u2|a content hold (s<N>-<e>-<i> id) whose deliverable is committed at the tip, worktree removed, prints UNBLOCKED" \
  "u3|the u1 world with a second, free-text hold on the story is not UNBLOCKED" \
  "u4|a content hold on a predecessor that is itself held, pre-dispatch, with no row and no record reads not met, silently: PENDING and OK, no HOLD-UNEVALUABLE" \
  "u4r|the same predecessor named by an In-Flight row and still without a record is HOLD-UNEVALUABLE no dispatch record" \
  "u4n|a content hold whose predecessor is dispatched but whose record has no deliverable line is still HOLD-UNEVALUABLE" \
  "u5|two met predecessors with non-nested tips print NEEDS-MERGE and no dispatch command" \
  "u5n|two met predecessors, one tip containing the other, print UNBLOCKED based on the containing tip" \
  "u6|a draft story at implementation.md with no hold and no row is UNACCOUNTED" \
  "u6r|the same draft story in a git root with its dispatch record s320-2-1 and no row is accounted" \
  "u6g|the same git root whose only record is another sprint's s321-2-1 reads UNACCOUNTED" \
  "u6n|the same draft story at stories-test-strategy.md is not counted" \
  "u7|a hold on story-1-1 is not met by a met story-1-10 beside an unmet story-1-1" \
  "u8|a predecessor worktree with a tracked modification is not met" \
  "u8p|the same tracked modification beside an uncommitted report is a silent not-met: OK, no PENDING" \
  "u9|a hold whose id resolves to no story is MALFORMED-HOLD" \
  "e1|a story declaring needs_tip [1.3] with no dispatch record and no hold reports MISSING-HOLD and the list-edges --holds line as its run: remedy" \
  "e1p|the e1 world at current_step_file stories-test-strategy.md owes no account: OK, no MISSING-HOLD" \
  "e1n|the same story with a dispatch record is quiet" \
  "e1r|the same story named by an In-Flight row is quiet" \
  "e1h|the same story with the matching token hold is quiet" \
  "e6|in a consumer-layout world (engine at scripts/ai-dlc/) the --holds line runs as printed from the root, lands its hold in Open Items and clears MISSING-HOLD" \
  "e2|a token hold naming a predecessor the story does not declare reports UNDECLARED-HOLD with its --close-item remedy; the declared token beside it does not" \
  "e2x|a token hold on another sprint's branch (dev/sprint-319/story-1-3) reports UNDECLARED-HOLD" \
  "e3|a sprint where no story declares needs_tip prints the PENDING line and the OK banner" \
  "e4|a free-text hold on a story without an edge is quiet beside a declared token hold on another" \
  "e4n|the same sprint with story 2.2 declaring needs_tip and no hold reports MISSING-HOLD story-320-5" \
  "e5|a block-sequence needs_tip key reports EDGE-INVALID last, under exit 1, never exit 2" \
  "u10|a hold on another sprint's branch prints the dispatch name from the held story's own sprint (s320-2-1)" \
  "u11|a content hold whose predecessor branch is gone and whose deliverable is not in the lead checkout HEAD is HOLD-UNEVALUABLE, never UNBLOCKED" \
  "u13|a hold naming a met branch and one whose report is uncommitted prints one PENDING line naming only the second, no UNBLOCKED" \
  "u14|a predecessor whose worktree was removed with its report never committed prints PENDING with the restore text" \
  "u15|a record with dispatch: and deliverable: lines but no worktree: line is HOLD-UNEVALUABLE naming both lines, never a silent not-met" \
  "u16n|a predecessor merged into the lead checkout, its worktree and branch gone and its report in HEAD, prints UNBLOCKED based on the lead checkout's branch" \
  "u16|the u16n world with the record's worktree: line dropped, nothing else changed, is HOLD-UNEVALUABLE naming both lines, never the report missing from HEAD"; do
  n="${spec%%|*}"; msg="${spec#*|}"
  if arm "$VAL" "$n" ship; then ok "$n: $msg"; eval "A_$n=1"
  else bad "$n: $msg (rc=$RC: $(tr '\n' ' ' <<<"$OUT"))"; eval "A_$n=0"; fi
done

# h5: unevaluable inputs are exit 2, never a pass
w="$WORK/h5-nosnap"; world "$w" ready-for-dev; drive "$VAL" "$w"
[ "$RC" = 2 ] && grep -q 'no snapshot' <<<"$OUT" && ok "h5: no snapshot is exit 2" || bad "h5: no snapshot rc=$RC $OUT"
w="$WORK/h5-nooi"; world "$w" ready-for-dev
printf '# Pipeline Snapshot\n\n## In-Flight Teammates\nteammate | role | deliverable | dispatched-at | status\n--- | --- | --- | --- | ---\n' > "$w/_bmad-output/pipeline-snapshot.md"
drive "$VAL" "$w"
[ "$RC" = 2 ] && grep -q 'Open Items' <<<"$OUT" && ok "h5: no Open Items section is exit 2" || bad "h5: no Open Items rc=$RC $OUT"
w="$WORK/h5-fence"; world "$w" ready-for-dev; snap "$w" '```text'$'\n''## Notes'$'\n'"$HOLD_KEY" "$ROW_DELIV"
drive "$VAL" "$w"
[ "$RC" = 2 ] && grep -q 'an unclosed code fence' <<<"$OUT" && ok "h5: an unclosed code fence is exit 2" || bad "h5: unclosed fence rc=$RC $OUT"
w="$WORK/h5-noyaml"; world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_DELIV"
rm "$w/_bmad-output/implementation-artifacts/sprint-status.yaml"
drive "$VAL" "$w"
[ "$RC" = 2 ] && grep -q 'list-stories exited 2' <<<"$OUT" && ok "h5: list-stories unevaluable (no yaml) is exit 2" || bad "h5: no yaml rc=$RC $OUT"

# g-arms: --gate-population (the Check 1/4 population at the sprint-review and retro gates). Each world holds 2.1 by yaml key
# and again as `2.1` (one story, one line), and 1.3 by `<e>.<i>`; an entry authorizes 2.1 as `story 2.1`. g1: that entry is in
# pending.md and nothing names 1.3; g2: that entry is in pending-archive.md and pending.md's one entry names `story 1.30`;
# g3: no pending.md.
gpw() { # <dir> <file for the 2.1 entry: pending.md or pending-archive.md> <second pending.md entry body, may be empty>
  world "$1" ready-for-dev
  snap "$1" "$HOLD_KEY"$'\n'"$(held_on 1.3 'the gas probe passes')"$'\n'"$(held_on 2.1 "$T13")" "$ROW_DELIV" sprint-review.md
  mkdir -p "$1/docs/escalations"; printf '# Escalations\n' > "$1/docs/escalations/pending.md"
  printf '\n## [S320-ESC-1] hold story 2.1\n- **Status:** RESOLVED\n**Operator authorization:** 2026-12-01 hold story 2.1 out of the sprint\n' >> "$1/docs/escalations/$2"
  [ -z "$3" ] || printf '\n## [S320-ESC-2] defer\n%s\n' "$3" >> "$1/docs/escalations/pending.md"
}
gdrive() { OUT="$(AI_DLC_PROJECT_ROOT="$1" vhs_drive --root "$1" --gate-population 2>&1)"; RC=$?; }
gone() { [ "$(grep -c '^HELD story-320-4 ' <<<"$OUT")" = 1 ]; } # the two 2.1 hold lines print one line
w="$WORK/g1"; gpw "$w" pending.md ""; gdrive "$w"
[ "$RC" = 0 ] && has 'HELD story-320-4 (2.1)' && gone && has 'HELD-UNRULED story-320-3 (1.3)' && has 'RESULT held=1 unruled=1 malformed=0' \
  && ok "g1: a hold an entry authorizes reads HELD once for its two hold lines, a hold no entry names reads HELD-UNRULED" || bad "g1: rc=$RC $(tr '\n' ' ' <<<"$OUT")"
w="$WORK/g2"; gpw "$w" pending-archive.md '**Operator authorization:** 2026-12-01 story 1.30 deferred'; gdrive "$w"
[ "$RC" = 0 ] && has 'HELD story-320-4 (2.1)' && gone && has 'HELD-UNRULED story-320-3 (1.3)' && has 'RESULT held=1 unruled=1 malformed=0' \
  && ok "g2: an archived authorization rules 2.1; one naming story 1.30 does not rule the 1.3 hold" || bad "g2: rc=$RC $(tr '\n' ' ' <<<"$OUT")"
w="$WORK/g3"; gpw "$w" pending.md ""; rm "$w/docs/escalations/pending.md"; gdrive "$w"
[ "$RC" = 2 ] && grep -q 'UNEVALUABLE -- no escalations file at .*/docs/escalations/pending.md' <<<"$OUT" && ! grep -q '^HELD' <<<"$OUT" \
  && ok "g3: no pending.md is exit 2 naming it" || bad "g3: rc=$RC $(tr '\n' ' ' <<<"$OUT")"
# g4: another sprint's entry (S319) authorizes `story 2.1` (ids restart per sprint), this sprint's entry names `2.1.3` and
# `story 2.2`. 1.3 and 2.2 are held only by unbulleted `held:` lines in the shape graph's s326 snapshot carried (written by
# snapshot-update.sh --line-replace before it added the bullet): each is a hold, 1.3 unruled (2.1.3 does not name it) and
# 2.2 ruled. An unbulleted `held:` line with no `since` is MALFORMED-HOLD.
G4ACT="operator per-command graphman confirmations for sgd133 retirement, run only after the release (re-confirmed by the operator at the deploy-validate approval 'Approve merge and deploy (Recommended)' with 1.3 held, 13:48:10Z; the operator's release-time action, unchanged)"
w="$WORK/g4"; world "$w" ready-for-dev with22
snap "$w" "$HOLD_KEY"$'\n'"held: story-320-3 until $G4ACT since 1797086521"$'\n'"held: story-320-5 until $G4ACT since 1797086521"$'\n'"held: story-320-1 until the gas probe passes" "$ROW_DELIV" sprint-review.md
mkdir -p "$w/docs/escalations"
printf '# Escalations\n\n## [S319-ESC-9] hold story 2.1\n**Operator authorization:** 2026-11-01 hold story 2.1 out of the sprint\n\n## [S320-ESC-2] defer\n**Operator authorization:** 2026-12-01 story 2.1.3 deferred\n**Operator authorization:** 2026-12-01 hold story 2.2 until the release\n' > "$w/docs/escalations/pending.md"
gdrive "$w"
[ "$RC" = 0 ] && has 'HELD-UNRULED story-320-4 (2.1)' && has 'HELD-UNRULED story-320-3 (1.3)' && has 'HELD story-320-5 (2.2)' \
  && has "MALFORMED-HOLD held: story-320-1 until the gas probe passes" && has 'RESULT held=1 unruled=2 malformed=1' \
  && ok "g4: an S319 entry naming 2.1 rules no S320 hold, 2.1.3 does not rule 1.3, an unbulleted s326-shape held: line is a hold (unruled 1.3, ruled 2.2), one with no since is MALFORMED-HOLD" || bad "g4: rc=$RC $(tr '\n' ' ' <<<"$OUT")"
# g5: the 2.1 entry names a timed decision in place of the quote. Released for 2.1's own key it rules the hold; released for
# another story, or with no `**Timed decision:**` line, it does not.
w="$WORK/g5"; gpw "$w" pending.md ""; sed -i.b 's/^\*\*Operator authorization:.*/**Timed decision:** DP-320-1/' "$w/docs/escalations/pending.md"
export FX_TIMED="DP-320-1 --release HOLD story-320-4"; gdrive "$w"
[ "$RC" = 0 ] && gone && has 'HELD story-320-4 (2.1)' && has 'RESULT held=1 unruled=1 malformed=0' && ! grep -q '^TIMED-ASK' <<<"$OUT" \
  && ok "g5: a timed decision released for this story rules its hold" || bad "g5: rc=$RC $(tr '\n' ' ' <<<"$OUT")"
FX_TIMED="DP-320-1 --release HOLD story-320-3"; gdrive "$w"; unset FX_TIMED
[ "$RC" = 0 ] && has 'HELD-UNRULED story-320-4 (2.1)' && has 'HELD story-320-3 (1.3)' && has 'RESULT held=1 unruled=1 malformed=0' && grep -q '^timed decision DP-320-1 does not release HOLD story-320-4' <<<"$OUT" \
  && ok "g6: one released for story 1.3 rules 1.3 and not 2.1, and the refusal is printed" || bad "g6: rc=$RC $(tr '\n' ' ' <<<"$OUT")"

# l-arms: sprint-status.sh list-edges, through the shim's in-process entry. Each refusal is exit 2 with ONE stderr line naming its
# reason; the allow twin is the declared edge, which prints its line and exits 0.
refuse() { # <id> <world> <reason text after the UNEVALUABLE prefix>
  le "$2"
  if [ "$RC" = 2 ] && [ "$OUT" = "sprint-status: list-edges UNEVALUABLE — $3" ]; then ok "$1: list-edges refuses with exit 2 and its reason"
  else bad "$1: list-edges rc=$RC out=$OUT"; fi
}
SF=story-2-1-read-one-active-position.md
ewld "$WORK/l-unres" 'needs_tip: [9.9]'; refuse l1 "$WORK/l-unres" "story-320-4: needs_tip names '9.9', which resolves to no story of the sprint"
ewld "$WORK/l-self" 'needs_tip: [2.1]'; refuse l2 "$WORK/l-self" "story-320-4: needs_tip names itself ('2.1')"
ewld "$WORK/l-cyc" 'needs_tip: [2.2]' 'needs_tip: [2.1]'; refuse l3 "$WORK/l-cyc" "needs_tip edges form a cycle: story-320-4 -> story-320-5 -> story-320-4"
ewld "$WORK/l-blk" $'needs_tip:\n  - 1.3'; refuse l4 "$WORK/l-blk" "story-320-4: needs_tip in $SF is not one single-line \`[..]\` list (a block sequence is refused, never read as no edge): \`(empty value)\`"
le "$WORK/ew-base"; EV="$(printf 'story-320-4\tstory-320-3\t%s' "$T13")"
[ "$RC" = 0 ] && [ "$OUT" = "$EV" ] && ok "l5: list-edges prints <key> TAB <pred key> TAB <token> for the declared edge" || bad "l5: list-edges rc=$RC out=$OUT"
le "$WORK/ew-base" --holds
[ "$RC" = 0 ] && [ "$OUT" = "bash scripts/ai-dlc/snapshot-update.sh --open-item 'held: story-320-4 until $T13 since $NOW'" ] && ok "l6: list-edges --holds prints the exact open-item line stamped with AI_DLC_NOW" || bad "l6: list-edges --holds rc=$RC out=$OUT"
le "$WORK/ew-none"
[ "$RC" = 0 ] && [ -z "$OUT" ] && ! [ "$(le "$WORK/l-unres"; echo "$RC")" = 0 ] && ok "l7: a sprint with no needs_tip key lists nothing and exits 0, where l1 exits 2" || bad "l7: list-edges rc=$RC out=$OUT"

# --- S-arms: the two prose carriers this validator relies on ----------------
# Each resolves its subject in both layouts and first proves its section was found, so a moved
# heading reads FIXTURE BROKEN rather than a clean absence.
IMPL_MD=""; RECOVER=""
for f in "$ROOT/core/skills/ai-dlc/steps/implementation.md" "$ROOT/.claude/skills/ai-dlc/steps/implementation.md"; do [ -f "$f" ] && { IMPL_MD="$f"; break; }; done
for f in "$ROOT/core/hooks/ai-dlc-recover.sh" "$ROOT/.claude/hooks/ai-dlc-recover.sh"; do [ -f "$f" ] && { RECOVER="$f"; break; }; done
if [ -z "$IMPL_MD" ] || [ -z "$RECOVER" ]; then
  bad "FIXTURE BROKEN: implementation.md or ai-dlc-recover.sh not found in either layout"
else
  printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$IMPL_MD" "$RECOVER"
  S7="$(awk '/^### 7\. All Gates Passed$/ { on = 1 } on && /^\*\*READ AND FOLLOW:\*\*/ { exit } on { print }' "$IMPL_MD")"
  if [ -z "$S7" ]; then bad "FIXTURE BROKEN: implementation.md has no '### 7. All Gates Passed' section"
  elif grep -qxF 'Run `scripts/ai-dlc/validate-held-stories.sh`; a STALE-HOLD blocks the exit.' <<<"$S7"; then
    ok "S1: implementation.md section 7 runs validate-held-stories.sh before its exit and a STALE-HOLD blocks it"
  else bad "S1: implementation.md section 7 no longer runs validate-held-stories.sh"; fi
  VT="$(awk '/^Before acting, emit a verification turn naming:/ { on = 1 } on && /^$/ { exit } on { print }' "$RECOVER" | tr '\n' ' ')"
  if [ -z "$VT" ]; then bad "FIXTURE BROKEN: ai-dlc-recover.sh has no verification-turn paragraph"
  elif grep -qF 'state below, \`held:\`, and' <<<"$VT"; then
    ok "S2: ai-dlc-recover.sh's verification turn names every held: Open Item"
  else bad "S2: ai-dlc-recover.sh's verification turn no longer names the held: Open Items"; fi
fi
ROUTE_MD=""
for f in "$ROOT/core/skills/ai-dlc/steps/route.md" "$ROOT/.claude/skills/ai-dlc/steps/route.md"; do [ -f "$f" ] && { ROUTE_MD="$f"; break; }; done
if [ -z "$ROUTE_MD" ]; then bad "FIXTURE BROKEN: route.md not found in either layout"
else
  printf 'HERMETIC-CONSUMED %s\n' "$ROUTE_MD"
  RB="$(awk '/^   - Holds come only/ { on = 1; print; next } on && /^   - / { exit } on { print }' "$ROUTE_MD" | tr -s ' \n' '  ')"
  if [ -z "$RB" ]; then bad "FIXTURE BROKEN: route.md has no 'Holds come only' resume bullet"
  elif grep -qF 'Holds come only from the committed `held:` Open Items, never from story prose; run `scripts/ai-dlc/validate-held-stories.sh`, dispatch each UNBLOCKED story it prints and run each `run:` line it prints.' <<<"$RB"; then
    ok "S3: route.md's resume step runs validate-held-stories.sh, dispatches each UNBLOCKED story and runs each printed run: line"
  else bad "S3: route.md's resume bullet no longer carries the held-stories sentence: $RB"; fi
fi

# --- the cli cells (cells.decl): each program run as a PROGRAM once per distinct CLI outcome ----------------------
# One `FXCELL=<id> bash <subject>` start per outcome, compared with the in-process answer on the same input (stdout,
# stderr and exit each on its own, and for snapshot-update the resulting snapshot), each reading the SAME world path restored between the two runs.
EQ="$WORK/eq"; mkdir -p "$EQ"
cell_vhs() { # <id> <world>
  local id="$1" w="$2"
  ( AI_DLC_PROJECT_ROOT="$w" vhs_drive --root "$w" ) > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  ( AI_DLC_PROJECT_ROOT="$w" FXCELL="$id" command bash "$VAL" --root "$w" ) > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
}
cell_snu() { # <id> <world>
  local id="$1" w="$2" snapf="$2/_bmad-output/pipeline-snapshot.md"
  cp "$snapf" "$EQ/$id.pre"
  ( AI_DLC_PROJECT_ROOT="$w" snu_drive --snapshot "$snapf" --activity "$ACT_LINE" ) > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  cp "$snapf" "$EQ/$id.ip.snap"; cp "$EQ/$id.pre" "$snapf"
  ( AI_DLC_PROJECT_ROOT="$w" FXCELL="$id" command bash "$SU" --snapshot "$snapf" --activity "$ACT_LINE" ) > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cp "$snapf" "$EQ/$id.cl.snap"
}
same_cell() { cmp -s "$EQ/$1.ip.out" "$EQ/$1.cl.out" && cmp -s "$EQ/$1.ip.err" "$EQ/$1.cl.err" && cmp -s "$EQ/$1.ip.rc" "$EQ/$1.cl.rc"; }
w="$WORK/cell-vhs-ok"; world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_DELIV"; cell_vhs cli-vhs-ok "$w"
w="$WORK/cell-vhs-fail"; world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV"; cell_vhs cli-vhs-fail "$w"
w="$WORK/cell-vhs-unev"; world "$w" ready-for-dev; cell_vhs cli-vhs-unev "$w"
w="$WORK/cell-snu-ok"; world "$w" ready-for-dev; snap "$w" "$HOLD_KEY" "$ROW_DELIV"; cell_snu cli-snu-ok "$w"
w="$WORK/cell-snu-warn"; world "$w" ready-for-dev; snap "$w" "" "$ROW_DELIV"; cell_snu cli-snu-warn "$w"
# The third word is the stream the outcome text is on.
for c in "cli-vhs-ok 0 out held-stories: OK" "cli-vhs-fail 1 out UNACCOUNTED story-320-4" "cli-vhs-unev 2 err no snapshot"; do
  set -- $c; id="$1"; rc="$2"; st="$3"; shift 3
  if same_cell "$id" && [ "$(cat "$EQ/$id.cl.rc")" = "$rc" ] && grep -qF -- "$*" "$EQ/$id.cl.$st"; then ok "$id: validate-held-stories.sh as a program matches the in-process answer (exit $rc, names '$*')"
  else bad "$id: the program and the in-process call disagree (rc cl=$(cat "$EQ/$id.cl.rc") ip=$(cat "$EQ/$id.ip.rc"))"; fi
done
for c in "cli-snu-ok held-stories: OK" "cli-snu-warn UNACCOUNTED story-320-4"; do
  set -- $c; id="$1"; shift
  if same_cell "$id" && cmp -s "$EQ/$id.ip.snap" "$EQ/$id.cl.snap" && [ "$(cat "$EQ/$id.cl.rc")" = 0 ] && grep -qF -- "$*" "$EQ/$id.cl.out" \
     && grep -qxF -- "- $ACT_LINE" "$EQ/$id.cl.snap"; then ok "$id: snapshot-update.sh as a program matches the in-process answer and snapshot (exit 0, names '$*')"
  else bad "$id: the program and the in-process call disagree (rc cl=$(cat "$EQ/$id.cl.rc") ip=$(cat "$EQ/$id.ip.rc"))"; fi
done
if ! cmp -s "$EQ/cli-snu-ok.cl.out" "$EQ/cli-snu-warn.cl.out"; then ok "the snapshot-update cells differ"; else bad "the snapshot-update cells are identical"; fi

report_end held-stories
