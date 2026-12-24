#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# snapshot-update-stamps/run.sh — drive the REAL snapshot-update.sh against seeded snapshots and
# prove that it writes a valid update and writes NOTHING when the stamp check refuses.
#
# THE SUBJECT. A write of pipeline-snapshot.md made from a Bash call reaches no PostToolUse hook,
# so the derivation-capture hook's `validate-artifact-budget.sh --stamps-only` never sees it.
# snapshot-update.sh runs that mode itself, on the lines it adds, before it writes. The failure
# this fixture exists for is the program writing a stamp the hook would have named: a check that
# cannot fire reads exactly like one that passed, so every refusal arm asserts BOTH the exit code
# AND that the snapshot is byte-identical afterwards.
#
# ARMS (each is a CELL: it takes a program and answers pass or fail)
#   VALID      four ops in one call (activity, set, row-status, close-item) -> exit 0 and each
#              change is present in the file
#   PIPED      the same row update on a snapshot whose table is written `| a | b |` -> exit 0 and
#              the row keeps its pipes (the second spelling of an In-Flight row)
#   FUTURE     an activity line stamped two hours ahead -> exit 1, FUTURE named, file unchanged
#   FUTUREROW  a row whose dispatched-at is two hours ahead -> exit 1, file unchanged
#   MALFORMED  `T10:2xZ` -> exit 1, MALFORMED named, file unchanged
#   NEARMISS   `T1x:00Z` (the declared placeholder form) and `~2026-...` -> exit 0: the program
#              refuses what the validator refuses and nothing else
#   OLDLINE    a FUTURE stamp already in the snapshot is not re-judged when an unrelated line is
#              added -> exit 0 (only the added lines are the payload)
#   PAYLOADDUP a second copy of the already-present future-stamped line is payload (counted per occurrence) -> exit 1, FUTURE, file unchanged;
#              OLDLINE is its near-miss (an unrelated line leaves the old one unjudged)
#   AMBIG      a target matching zero or two lines, a wrong cell count -> exit 2, file unchanged
#              (three cells: AMBIG-zero, AMBIG-two, AMBIG-cells)
#   NOVAL      the program copied without its sibling validator -> exit 2, file unchanged
#   LOCKWAIT   FORCED interleave, never a race: the fixture holds the lock with its own live pid,
#              starts a writer in the background, blocks on the writer's own ops file (a CONDITION
#              the writer creates before it tries the lock), asserts the writer has neither written
#              nor exited, writes a row as the holder, releases the lock and `wait`s on the writer's
#              pid -> exit 0 and BOTH rows present. The writer's wait (3600 s) is a ceiling no
#              assertion reads: the verdict comes from the `wait`, not from a clock.
#   LOCKSTALE  a lock whose pid file names a reaped (dead) pid -> broken, exit 0, the line written
#   LOCKTIMEOUT the lock held for the WHOLE run, AI_DLC_SNAPSHOT_LOCK_TENTHS=1 -> exit 3, LOCK
#              TIMEOUT named, file unchanged. Its verdict holds at any load: the lock is never free.
#   BLOCKSET   `--set user_request_verbatim x` on the scrubbed live snapshot's block -> exit 2, unchanged
#   BLOCKCONTENT `--set-block` content carrying `- current step: x.md` -> exit 2, unchanged; on
#              graph-skeleton.md (no position bullet) content `the current step is x` -> exit 2 naming
#              --set current_step_file, unchanged; the same content on live-snapshot.md is written
#   STATUSVOC  `--row-set A status 'in-flight (join: x)'` and `--row-status A delivered` -> exit 2, unchanged
#   READERS    an op-only snapshot (`--init`, `--set current_step_file`, `--set-block` on Pipeline
#              Position) read by the SHIPPED continue hook (`Current step: route.md.`), recover hook
#              (`step_file=route.md`) and the dispatch guard's sprint_id sed, extracted from the guard
#              by its anchor and evaluated (42). The count grammar is never copied here (I113).
#   SETBOLD    `--set current_step_file` on a `- **current_step_file:**` seed rewrites it canonical
#              in place (one bullet), and the continue hook reads the new value
#   LIVE       every NONE class of the s319-s321 walk as ops, in one call, on live-snapshot.md: a row
#              cell rewrite, a row replace (delete + add), the `(none in flight ...)` placeholder
#              retired by --line-delete, a Recent Activity rewrite (--line-replace) and trim
#              (--move-to-history), a key add (--set ... <section>) and a key delete, an Open Items
#              bullet rewrite, a Locked Decisions append, handoff finalisation (a row set `stopped`,
#              --open-item-file) and the block rewrite (--set-block); the initial write (--init) is
#              READERS'. Each is asserted, and the prose above the In-Flight header is kept byte for byte.
#   SECADD     --section-add on graph-skeleton.md (the reference consumer's reset-skeleton heredoc,
#              extracted read-only): In-Flight Teammates with its header and a declared extra, both
#              before Context Reminders; the suffixed `Deploy Baseline (...)` heading resolves to its
#              declared name, so a second add is refused; `Deploy Baselines` (undeclared) is refused;
#              Sprint Context lands between Pipeline Position and Recent Activity
#   SECMOVE    --section-move-to-history moves an invented section whole, history first; Open Items refused
#   SWALLOW    swallowed-row.md (graph c3c00660f's tail, scrubbed: a row ending `| in-flight## Context
#              Reminders`) repaired by --row-replace then --section-add 'Context Reminders'
#   ROWREPLACE --row-replace rewrites one row; bad cell count and non-member status exit 2; an identical
#              --row-add is exit 0 with no change; a differing one is exit 2 naming --row-replace
#   WRAPPED    a bullet with continuation lines is taken whole by --close-item, --line-replace,
#              --line-delete and --move-to-history
#   KEYLINE    `- is_ui_epic: true` (a non-position key, so guard() cannot be what refuses it) by
#              --line-add into Sprint Context and a bold key by --line-replace into Pipeline Position:
#              exit 2; the same line into Locked Decisions is written
#   SETCREATE  --set create on graph-skeleton.md: a render_skeleton key (pipeline_variant) and an extra
#              allowlist key (is_ui_epic) are created; `lorem_key` and `current_branch` (the skeleton
#              key is `branch`) are refused
#   SECADD also refuses a declared extra named `Open Items Archive` (it begins with one of the seven)
#   ROWIDDUP   --row-replace whose new agent cell carries ANOTHER row's id is exit 2, unchanged; the
#              hit row's own id kept (a toolu_ id added) is written
#   HDRREMEDY  a row op on an In-Flight section with no header names `--line-add 'In-Flight Teammates'
#              '<header>'`, and that op, run as named, writes the header
#   SECDUP     two `## Open Items`: an op on the section is refused; --section-move-to-history moves
#              the LAST copy to history; the ops work again; validate-artifact-budget.sh --only
#              pipeline-snapshot.md exits 0 with no SCHEMA line (it cannot see a duplicate, so this is a
#              regression check only) and the continue, recover and Check 8 readers read route.md
#   POSLINE    with no dash position bullet, `* current_step_file:` and bare `current_step_file:` into
#              Pipeline Position, the bare one into Recent Activity, and `* pipeline_variant:` into
#              Pipeline Position, and `- <stamp> the current step is x: note` into Recent Activity while Pipeline
#              Position holds no dash bullet (the hooks' whole-file fallback reads it) are each exit 2,
#              unchanged; the SHIPPED continue hook, recover hook and
#              validate-mandatory-rules.sh Check 8 read no `wrong.md` (Check 8 SKIP as the control); a
#              dated activity line with a colon is written (near-miss); after the --set create all
#              three read route.md, the same activity line is then written (the counted state), and
#              `* current_step_file: wrong.md` into Recent Activity is still exit 2
#   HELDLINE   --line-replace of graph's s326 unbulleted `held:` line into Open Items writes it as `- held:`;
#              an unbulleted non-hold line there and a `held:` line into Recent Activity are written as given
#   IFADDREFUSE  --line-add into In-Flight Teammates of a row whose status is free text or `done`: exit 2,
#              the value named, unchanged (BL-963)
#   IFADDWRITE   the twin: a member-status row and a --- rule are written by --line-add there; a header
#              into a header-less section is HDRREMEDY's applied half
#   IFADDDUPHDR  a second header line-added beside the present one: exit 2, unchanged
#   ESTIMATED    BL-806: four --activity lines with a bare `~HH:MMZ` -> exit 0, all four written, exactly one
#              WARN ESTIMATED on stderr naming the estimated-now line; ESTMIDNIGHT: ~00:15Z at 23:58Z warns
#   BUDGET       BL-819 item 5: over the ceiling and growing is exit 1, file identical; a net shrink and a grow inside the grace band are written; --gate-passed
#   NOTJUDGED    a git world whose gate-metrics file carries no sha, so the conservation check exits 2, and a line
#              deleted: exit 0, the line gone, the check's ERROR and one NOT JUDGED line on stderr; the same
#              call with a refused stamp added is exit 1 and prints no NOT JUDGED line; the twin with no
#              metrics file (JUDGED, the check exits 0) is written and prints no NOT JUDGED line
#   RELSNAP      NOTJUDGED's write through a relative --snapshot path from the root, then through an absolute one
#              that reaches the root by a symlink: the check runs for both
#   HISTNL       --move-to-history onto a history file with no final newline: its last record and the
#              `## [MOVED` heading are each a whole line; the twin that ends in a newline gains no blank line
#   HELP         a bare --help is under 40 lines and carries every op name the unknown-argument refusal lists, no other;
#              --help <op> prints that op's usage lines whole, continuation included
# CLOCK AND BACKGROUND, per arm: only LOCKWAIT runs a background process, and it blocks on the
# writer's own file and on `wait`, never on a sleep's length; its poll loop is bounded by the writer
# being alive. LOCKSTALE's dead pid is a subshell reaped before the lock is seeded. No arm reads the
# wall clock for its verdict: AI_DLC_SNAPSHOT_NOW_EPOCH pins the stamp check's "now".
# live-snapshot.md is a copy of a reference consumer's live snapshot, words scrubbed to `lorem`
# and `LOREM`, every structural byte kept: the 7 headings, the unpiped table, two prose paragraphs
# above its header, an agent cell with trailing words, a 5-paragraph block scalar with blank lines.
set -uo pipefail

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"
PROG=""; VAL=""
for d in "$ROOT/core/scripts" "$ROOT/scripts/ai-dlc"; do
  if [ -f "$d/snapshot-update.sh" ] && [ -f "$d/validate-artifact-budget.sh" ]; then
    PROG="$d/snapshot-update.sh"; VAL="$d/validate-artifact-budget.sh"; break
  fi
done
[ -n "$PROG" ] || { echo "FIXTURE ERROR: snapshot-update.sh and validate-artifact-budget.sh not found together in either layout" >&2; exit 2; }
# The shipped position and sprint readers (READERS, SETBOLD), in either layout.
hookpick() { local c; for c in "$ROOT/core/hooks/$1" "$ROOT/.claude/hooks/$1"; do [ -f "$c" ] && { printf '%s' "$c"; return 0; }; done; return 1; }
CONT_HOOK="$(hookpick ai-dlc-continue.sh)" && RECOVER_HOOK="$(hookpick ai-dlc-recover.sh)" && GUARD="$(hookpick ai-dlc-dispatch-guard.sh)" \
  || { echo "FIXTURE ERROR: ai-dlc-continue.sh, ai-dlc-recover.sh or ai-dlc-dispatch-guard.sh not found in either layout" >&2; exit 2; }
# The guard's sprint_id read, taken from the guard itself by its anchor: exactly one line, never retyped here.
GUARD_SPRINT_LINE="$(grep -F 'SPAWN_SPRINT="$(sed -n' "$GUARD")"
[ "$(printf '%s\n' "$GUARD_SPRINT_LINE" | grep -c .)" = 1 ] \
  || { echo "FIXTURE ERROR: ai-dlc-dispatch-guard.sh carries $(printf '%s\n' "$GUARD_SPRINT_LINE" | grep -c .) SPAWN_SPRINT sed line(s), not one" >&2; exit 2; }
# The third shipped position reader (POSLINE): Check 8 of validate-mandatory-rules.sh, beside the program.
VMR="${PROG%/*}/validate-mandatory-rules.sh"
[ -f "$VMR" ] || { echo "FIXTURE ERROR: validate-mandatory-rules.sh is not beside $PROG" >&2; exit 2; }
LIVE="$(cd "$(dirname "$0")" && pwd)/live-snapshot.md"
[ -s "$LIVE" ] || { echo "FIXTURE ERROR: live-snapshot.md is missing beside run.sh" >&2; exit 2; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/snapshot-update-stamps.XXXXXX")" || exit 2
trap 'rm -rf "$WORK"' EXIT

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/world.sh" || { echo "FIXTURE BROKEN: cannot source lib/world.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }

# IN PROCESS (BL-878). snapshot-update.sh is loaded once and asked through inproc_run (snu_run). Every other start a cell
# makes -- the budget validator (also started by snapshot-update.sh itself), the mandatory-rules validator, the continue
# hook and the recover hook -- goes through the `bash` shim below: the wrapped subjects run their entry in a subshell made
# fresh the way inproc_run makes one, the unwrapped recover hook is sourced in one (its `exit` ends the subshell). One
# command-line start per distinct CLI outcome remains (cells.decl), each compared byte for byte with the in-process answer.
# A core fixture ships ahead of its subjects: a subject with neither the `<p>_main() {` line nor the column-0 source guard
# predates the wrap and SKIPs (FIXTURE BROKEN in the distribution); exactly one half FAILs; an unreadable subject is
# FIXTURE ERROR.
sus_halves() { # <file> <entry> -> "<def><guard>"
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
sus_pre=""
sus_gate() { # <file> <entry>: one call line per wrapped subject
  local h
  h="$(sus_halves "$1" "$2")" || exit 2
  case "$h" in
    11) : ;;
    00) sus_pre="$sus_pre $1" ;;
    *) bad "$1 carries one half of the in-process wrap ($2 line, column-0 source guard: $h) -- a respelled subject this fixture cannot drive"
       report_end snapshot-update-stamps ;;
  esac
}
sus_gate "$PROG" snu_main
sus_gate "$VAL" vab_main
sus_gate "$CONT_HOOK" hkcont_main
sus_gate "$RECOVER_HOOK" hrec_main
sus_gate "$VMR" vmr_main
if [ -n "$sus_pre" ]; then echo "SKIP: subject predates the in-process wrap:$sus_pre"; fx_skip_exit "$HERE"; fi
# Both layouts print the resolved absolute paths: the runner maps a consumer's declared path and
# accepts it prefixed by the sandbox root, so a sentinel printed in one layout only fails the other.
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$PROG" "$VAL"
printf 'HERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\nHERMETIC-CONSUMED %s\n' "$CONT_HOOK" "$RECOVER_HOOK" "$GUARD"
printf 'HERMETIC-CONSUMED %s\n' "$VMR"

. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }
export FX_SNU="$PROG" FX_VAB="$VAL" FX_CONT="$CONT_HOOK" FX_REC="$RECOVER_HOOK" FX_VMR="$VMR" # exported: inproc_run keeps exported variables and drops the rest
bash() { # a start of one of these five subjects runs in process (fresh-options subshell); any other start is real
  local _p="${1:-}" _e=""
  if [ -n "$_p" ] && [ -f "$_p" ]; then
    if [ "$_p" -ef "$FX_SNU" ]; then _e=snu_main
    elif [ "$_p" -ef "$FX_VAB" ]; then _e=vab_main
    elif [ "$_p" -ef "$FX_CONT" ]; then _e=hkcont_main
    elif [ "$_p" -ef "$FX_VMR" ]; then _e=vmr_main
    elif [ "$_p" -ef "$FX_REC" ]; then _e=hrec_main; fi
  fi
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
      snu_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && snu_main "$@" ;;
      vab_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && vab_main "$@" ;;
      hkcont_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && hkcont_main "$@" ;;
      vmr_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && vmr_main "$@" ;;
      hrec_main) ! declare -F fx_inproc >/dev/null 2>&1 || fx_inproc "$_p"; . "$_p" && hrec_main "$@" ;;
    esac
  )
}
inproc_load "$PROG" || { echo "FIXTURE ERROR: $PROG defines no snu_main (not loadable)" >&2; exit 2; }
SUS_FNS="${INPROC_FNS}bash "
# inproc_run strips every function the loaded subject did not define; the shim is part of the kept set.
snu_run() { # <program> <snapshot-update args> -> its answer in process; <program> is the loaded one or a copy of it (NOVAL)
  local _pr="$1"; shift
  INPROC_LOADED="$PROG"; INPROC_FNS="$SUS_FNS"; INPROC_DEFS="$(declare -f $INPROC_FNS)"
  if [ "$_pr" = "$PROG" ]; then inproc_run "$PROG" snu_main "$@"; else inproc_run "$LONE" snu_main "$@"; fi
}
LONE="$WORK/lone/snapshot-update.sh" # NOVAL's copy of the program, with no sibling validator beside it

NOW=1792964000                      # 2026-10-25T21:33:20Z, pinned so the arms do not race the clock
export AI_DLC_SNAPSHOT_NOW_EPOCH="$NOW"
T_OK="2026-10-25T21:30Z"
T_FUT="2026-10-25T23:40Z"           # ~2 h ahead of NOW, past the validator's 600 s slack

# seed <dir> <piped 0|1> -> a project root with .claude/ and a snapshot; prints the snapshot path
seed() {
  local p="$1" bar="" end=""
  [ "$2" = 1 ] && { bar="| "; end=" |"; }
  mkdir -p "$p/.claude" "$p/_bmad-output"
  {
    printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step: implementation\n- last_gate_passed: none\n\n'
    printf '## Recent Activity\n- 2026-10-25T20:00Z older entry\n- 2026-10-25T23:59Z an old line already carrying a future stamp\n\n'
    printf '## Open Items\n- fan-out round story-1 since 2026-10-25T19:00Z\n- fan-out round story-2 since 2026-10-25T19:05Z\n\n'
    printf '## In-Flight Teammates\n'
    printf '%sagent | role | deliverable | dispatched-at | status%s\n' "$bar" "$end"
    printf '%s--- | --- | --- | --- | ---%s\n' "$bar" "$end"
    printf '%sa1111111111111111 | dev | /w/a.md | 2026-10-25T19:00:00Z | in-flight%s\n' "$bar" "$end"
  } > "$p/_bmad-output/pipeline-snapshot.md"
  printf '%s' "$p/_bmad-output/pipeline-snapshot.md"
}

# seed_live <dir> -> a project root holding the scrubbed copy of graph's live snapshot, with one
# `(none in flight ...)` placeholder line seeded above the In-Flight header; prints the snapshot path
seed_live() {
  local p="$1"
  mkdir -p "$p/.claude" "$p/_bmad-output"
  awk '/^agent \| role \|/ && !d { print "(none in flight -- every teammate joined)"; d = 1 } { print }' "$LIVE" > "$p/_bmad-output/pipeline-snapshot.md"
  printf '%s' "$p/_bmad-output/pipeline-snapshot.md"
}

# seed_copy <dir> <file> -> a project root holding <file> as its snapshot; prints the snapshot path
seed_copy() {
  mkdir -p "$1/.claude" "$1/_bmad-output"; cp "$2" "$1/_bmad-output/pipeline-snapshot.md"
  printf '%s' "$1/_bmad-output/pipeline-snapshot.md"
}
# sect <file> <heading prefix> -> the section's lines, heading included
sect() { awk -v h="## $2" 'index($0, h) == 1 { f = 1; print; next } /^## / { f = 0 } f' "$1"; }
GSKEL="$HERE/graph-skeleton.md"; SWALLOW="$HERE/swallowed-row.md"
[ -s "$GSKEL" ] && [ -s "$SWALLOW" ] || { echo "FIXTURE ERROR: graph-skeleton.md or swallowed-row.md is missing beside run.sh" >&2; exit 2; }
XSEC="Deploy Baseline,Operator Identity"

# seed_hook <project root> -> install the shipped handoff hook, whose record expression the budget move reads
seed_hook() {
  local h; h="$(hookpick ai-dlc-handoff-pending.sh)" || { echo "FIXTURE BROKEN: no ai-dlc-handoff-pending.sh to copy" >&2; exit 2; }
  mkdir -p "$1/.claude/hooks" && cp "$h" "$1/.claude/hooks/ai-dlc-handoff-pending.sh"
}
# padsnap <snapshot> <bytes> -> append a Locked Decisions section of numbered 100-byte lines up to <bytes>
padsnap() {
  local sz; sz="$(wc -c < "$1" | tr -d ' ')"
  awk -v n="$(( ($2 - sz) / 100 ))" 'BEGIN { print "\n## Locked Decisions"
    for (i = 0; i < n; i++) printf "- locked %03d %s\n", i, "xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx" }' >> "$1"
}
RC=""; OUT=""
# drive <program> <snapshot> <ops...>
drive() { local pr="$1" s="$2"; shift 2
  OUT="$(AI_DLC_PROJECT_ROOT="${s%/_bmad-output/*}" snu_run "$pr" --snapshot "$s" "$@" 2>&1)"; RC=$?; }

# cell <CELL> <program> <tag> -> 0 when the cell holds on that program (GREEN), 1 when it fails (RED).
# CELL_MSG carries the detail of a failure. Each cell seeds its own project under $WORK/<tag>-<cell>.
CELL_MSG=""
cell() {
  local c="$1" pr="$2" t="$3" s cs
  CELL_MSG=""
  case "$c" in
    VALID)
      s="$(seed "$WORK/$t-valid" 0)"
      drive "$pr" "$s" --activity "$T_OK gate PASS" --set last_gate_passed implementation \
        --row-status a1111111111111111 delivered-reachable --close-item story-1
      if [ "$RC" = 0 ] && grep -qF -- "- $T_OK gate PASS" "$s" && grep -qx -- '- last_gate_passed: implementation' "$s" \
         && grep -q 'delivered-reachable$' "$s" && ! grep -q 'story-1' "$s"; then return 0; fi
      CELL_MSG="rc=$RC"; return 1 ;;
    FUTURE)
      s="$(seed "$WORK/$t-future" 0)"; cs="$(cksum < "$s")"
      drive "$pr" "$s" --activity "$T_FUT planned"
      if [ "$RC" = 1 ] && grep -q '^FUTURE ' <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC,changed=$([ "$(cksum < "$s")" = "$cs" ] && echo no || echo yes)"; return 1 ;;
    PIPED)
      s="$(seed "$WORK/$t-piped" 1)"
      drive "$pr" "$s" --row-status a1111111111111111 delivered-reachable \
        --row-add "a2222222222222222 | qa | /w/b.md | 2026-10-25T21:00:00Z | in-flight"
      if [ "$RC" = 0 ] && grep -qx '| a1111111111111111 | dev | /w/a.md | 2026-10-25T19:00:00Z | delivered-reachable |' "$s" \
         && grep -qx '| a2222222222222222 | qa | /w/b.md | 2026-10-25T21:00:00Z | in-flight |' "$s"; then return 0; fi
      CELL_MSG="rc=$RC $(sed -n '/In-Flight/,$p' "$s" | tr '\n' ' ')"; return 1 ;;
    FUTUREROW)
      s="$(seed "$WORK/$t-futrow" 0)"; cs="$(cksum < "$s")"
      drive "$pr" "$s" --row-add "a2222222222222222 | qa | /w/b.md | 2026-10-25T23:40:00Z | in-flight"
      if [ "$RC" = 1 ] && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC"; return 1 ;;
    MALFORMED)
      s="$(seed "$WORK/$t-malformed" 0)"; cs="$(cksum < "$s")"
      drive "$pr" "$s" --activity "2026-10-25T21:2xZ placeholder"
      if [ "$RC" = 1 ] && grep -q '^MALFORMED ' <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC"; return 1 ;;
    NEARMISS)
      s="$(seed "$WORK/$t-nearmiss" 0)"
      drive "$pr" "$s" --activity "2026-10-25T2x:xxZ declared placeholder" --open-item "~2026-10-25T21:30Z approximate"
      if [ "$RC" = 0 ] && grep -qF 'declared placeholder' "$s" && grep -qF -- '- ~2026-10-25T21:30Z approximate' "$s"; then return 0; fi
      CELL_MSG="rc=$RC $OUT"; return 1 ;;
    OLDLINE)
      s="$(seed "$WORK/$t-oldline" 0)"
      drive "$pr" "$s" --activity "$T_OK unrelated"
      if [ "$RC" = 0 ] && grep -qF "$T_OK unrelated" "$s"; then return 0; fi
      CELL_MSG="rc=$RC $OUT"; return 1 ;;
    PAYLOADDUP)
      # The payload is counted per occurrence: a second copy of a line the old file holds once IS added. The seeded stale line is
      # in the file once; adding it again is refused (FUTURE, exit 1, unchanged); adding a differently-worded line is the near-miss.
      s="$(seed "$WORK/$t-payloaddup" 0)"; cs="$(cksum < "$s")"
      drive "$pr" "$s" --activity "2026-10-25T23:59Z an old line already carrying a future stamp"
      if [ "$RC" = 1 ] && grep -q '^FUTURE ' <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC,changed=$([ "$(cksum < "$s")" = "$cs" ] && echo no || echo yes)"; return 1 ;;
    ESTIMATED)
      # NOW is 21:33:20Z: (i) and (ii) read 1180 s ahead, (iii) 1200 s behind, (iv) 280 s ahead (inside the slack).
      s="$(seed "$WORK/$t-estimated" 0)"
      drive "$pr" "$s" --activity "cont999 (~21:53Z) estimated now" --activity "cont997 window to ~21:53Z" \
        --activity "cont996 (~21:13Z) behind" --activity "cont995 (~21:38Z) inside the slack"
      local nw ln; nw="$(grep -c '^WARN ESTIMATED ' <<<"$OUT")" || nw=0
      ln="$(grep -n -F -- '- cont999 (~21:53Z) estimated now' "$s")"; ln="${ln%%:*}"
      if [ "$RC" = 0 ] && [ -n "$ln" ] && grep -qF -- '- cont997 window to ~21:53Z' "$s" \
         && grep -qF -- '- cont996 (~21:13Z) behind' "$s" && grep -qF -- '- cont995 (~21:38Z) inside the slack' "$s" \
         && [ "$nw" = 1 ] && grep -qF "WARN ESTIMATED pipeline-snapshot.md:$ln: ~21:53Z is 1180s ahead of date -u" <<<"$OUT"; then return 0; fi
      CELL_MSG="rc=$RC warn=$nw line=$ln $OUT"; return 1 ;;
    ESTMIDNIGHT)
      # NOW pinned to 2026-10-25T23:58:00Z: a bare ~00:15Z with no own date is tomorrow's, 1020 s ahead; the
      # same time carrying its own date 2026-10-25 is 85380 s past and stays past (no next-day roll: `!own`).
      s="$(seed "$WORK/$t-estmidnight" 0)"
      AI_DLC_SNAPSHOT_NOW_EPOCH=$((NOW + 8680)) drive "$pr" "$s" --activity "cont998 (~00:15Z)" \
        --activity "cont994 2026-10-25T~00:15Z own-dated"
      local nw ln; nw="$(grep -c '^WARN ESTIMATED ' <<<"$OUT")" || nw=0
      ln="$(grep -n -F -- '- cont998 (~00:15Z)' "$s")"; ln="${ln%%:*}"
      if [ "$RC" = 0 ] && [ -n "$ln" ] && grep -qF -- '- cont994 2026-10-25T~00:15Z own-dated' "$s" \
         && [ "$nw" = 1 ] && grep -qF "WARN ESTIMATED pipeline-snapshot.md:$ln: ~00:15Z is 1020s ahead" <<<"$OUT"; then return 0; fi
      CELL_MSG="rc=$RC warn=$nw line=$ln $OUT"; return 1 ;;
    AMBIG-zero|AMBIG-two|AMBIG-cells)
      s="$(seed "$WORK/$t-$c" 0)"; cs="$(cksum < "$s")"
      case "$c" in
        AMBIG-zero)  drive "$pr" "$s" --close-item "no-such-item" ;;
        AMBIG-two)   drive "$pr" "$s" --close-item "fan-out round" ;;
        AMBIG-cells) drive "$pr" "$s" --row-add "a3 | qa | in-flight" ;;
      esac
      if [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC"; return 1 ;;
    NOVAL)
      mkdir -p "${LONE%/*}"; cp "$pr" "$LONE"
      s="$(seed "$WORK/$t-noval" 0)"; cs="$(cksum < "$s")"
      drive "$LONE" "$s" --activity "$T_OK x"
      if [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC"; return 1 ;;
    LOCKWAIT)
      # FORCED INTERLEAVE, never a race: this fixture holds the lock (its own live pid), starts the
      # writer in the background with a wait far longer than the arm needs, blocks on a CONDITION --
      # the writer's own ops file, which it creates before it tries the lock -- then asserts the
      # writer has neither written nor exited, writes a row itself as the holder, releases the lock
      # and `wait`s on the writer's pid. Both rows must be present: the writer read the file the
      # holder left, not the one it found when it started.
      s="$(seed "$WORK/$t-lockwait" 0)"; cs="$(cksum < "$s")"
      local lk="${s%/*}/.pipeline-snapshot.md.lock" wt="$WORK/$t-lockwait/tmp" wp f seen=0
      mkdir -p "$wt" "$lk" && printf '%s\n' "$$" > "$lk/pid"
      # The writer runs in process, in subshells under $wp, so it starts in its own process group
      # (set -m) and the broken-release path below stops the whole group, not $wp alone.
      set -m
      ( AI_DLC_PROJECT_ROOT="${s%/_bmad-output/*}" AI_DLC_SNAPSHOT_LOCK_TENTHS=36000 TMPDIR="$wt" \
        snu_run "$pr" --snapshot "$s" --row-add "a2222222222222222 | qa | /w/b.md | 2026-10-25T21:00:00Z | in-flight" \
        > "$WORK/$t-lockwait/out" 2>&1 ) &
      wp=$!
      set +m
      while kill -0 "$wp" 2>/dev/null; do
        for f in "$wt"/snapshot-update-ops.*; do [ -e "$f" ] && seen=1; done
        [ "$seen" = 1 ] && break
        sleep 0.05
      done
      if [ "$seen" != 1 ] || ! kill -0 "$wp" 2>/dev/null || [ "$(cksum < "$s")" != "$cs" ]; then
        rm -f "$lk/pid"; rmdir "$lk" 2>/dev/null; wait "$wp"
        CELL_MSG="the writer did not block behind the held lock (sentinel=$seen, rc=$?): $(cat "$WORK/$t-lockwait/out")"; return 1
      fi
      printf '%s\n' "a3333333333333333 | pm | /w/c.md | 2026-10-25T21:10:00Z | in-flight" >> "$s"
      rm -f "$lk/pid"; rmdir "$lk"
      # A release that did not take (measured: rmdir absent from the sandbox) would leave the writer
      # waiting out its whole ceiling. Stop it by the pid this cell recorded, and say why.
      if [ -d "$lk" ]; then
        kill -TERM -- "-$wp" 2>/dev/null; wait "$wp"
        CELL_MSG="FIXTURE BROKEN: the held lock could not be released (rmdir failed), so the writer was stopped"; return 1
      fi
      wait "$wp"; RC=$?
      if [ "$RC" = 0 ] && grep -q '^a2222222222222222 ' "$s" && grep -q '^a3333333333333333 ' "$s" && [ ! -d "$lk" ]; then return 0; fi
      CELL_MSG="rc=$RC $(cat "$WORK/$t-lockwait/out")"; return 1 ;;
    LOCKSTALE)
      # A lock whose recorded holder is dead is broken and the write proceeds. The dead pid is a
      # subshell this fixture started and reaped, so it is dead by construction.
      s="$(seed "$WORK/$t-lockstale" 0)"
      local lk2="${s%/*}/.pipeline-snapshot.md.lock" dp
      ( exit 0 ) & dp=$!; wait "$dp"
      mkdir -p "$lk2" && printf '%s\n' "$dp" > "$lk2/pid"
      drive "$pr" "$s" --activity "$T_OK after a stale lock"
      if [ "$RC" = 0 ] && grep -qF -- "- $T_OK after a stale lock" "$s" && [ ! -d "$lk2" ]; then return 0; fi
      CELL_MSG="rc=$RC $OUT"; return 1 ;;
    LOCKTIMEOUT)
      # The lock is held by this fixture's live pid for the WHOLE run, so the writer can never take
      # it; a one-tenth wait makes it give up on its second look. Exit 3, nothing read or written.
      s="$(seed "$WORK/$t-locktimeout" 0)"; cs="$(cksum < "$s")"
      local lk3="${s%/*}/.pipeline-snapshot.md.lock"
      mkdir -p "$lk3" && printf '%s\n' "$$" > "$lk3/pid"
      OUT="$(AI_DLC_PROJECT_ROOT="${s%/_bmad-output/*}" AI_DLC_SNAPSHOT_LOCK_TENTHS=1 snu_run "$pr" --snapshot "$s" --activity "$T_OK blocked" 2>&1)"; RC=$?
      rm -f "$lk3/pid"; rmdir "$lk3" 2>/dev/null
      if [ "$RC" = 3 ] && grep -q 'LOCK TIMEOUT' <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC changed=$([ "$(cksum < "$s")" = "$cs" ] && echo no || echo yes)"; return 1 ;;
    BLOCKSET)
      # graph's real block shape (the scrubbed live snapshot): `--set` on a block scalar is refused.
      s="$(seed_live "$WORK/$t-blockset")"; cs="$(cksum < "$s")"
      drive "$pr" "$s" --set user_request_verbatim x
      if [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="rc=$RC $OUT"; return 1 ;;
    BLOCKCONTENT)
      s="$(seed_live "$WORK/$t-blockcontent")"; cs="$(cksum < "$s")"
      printf 'the request\n- current step: x.md\n' > "$WORK/$t-blockcontent/blk"
      drive "$pr" "$s" --set-block "Pipeline Position" user_request_verbatim "$WORK/$t-blockcontent/blk"
      { [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; } || { CELL_MSG="rc=$RC $OUT"; return 1; }
      # The fallback state (graph-skeleton.md: no position bullet): content merely NAMING the key is
      # refused, the remedy naming --set current_step_file; one property apart, the same content into
      # a world WITH a position bullet (live-snapshot.md) is written.
      local wf="$WORK/$t-blockfb" sf
      sf="$(seed_copy "$wf" "$GSKEL")"; cs="$(cksum < "$sf")"
      printf 'the current step is x\n' > "$wf/blk"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$sf" --set-block "Pipeline Position" user_request_verbatim "$wf/blk"
      { [ "$RC" = 2 ] && grep -qF -- '--set current_step_file' <<<"$OUT" && [ "$(cksum < "$sf")" = "$cs" ]; } || { CELL_MSG="fallback rc=$RC $OUT"; return 1; }
      AI_DLC_SNAPSHOT_NOW_EPOCH=1793923200 drive "$pr" "$s" --set-block "Pipeline Position" user_request_verbatim "$wf/blk"
      { [ "$RC" = 0 ] && grep -qx '    the current step is x' "$s"; } || { CELL_MSG="counted-twin rc=$RC $OUT"; return 1; }
      return 0 ;;
    STATUSVOC)
      s="$(seed "$WORK/$t-statusvoc" 0)"; cs="$(cksum < "$s")"
      drive "$pr" "$s" --row-set a1111111111111111 status 'in-flight (join: x)'; local r1="$RC"
      drive "$pr" "$s" --row-status a1111111111111111 delivered
      if [ "$r1" = 2 ] && [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; then return 0; fi
      CELL_MSG="row-set rc=$r1, row-status rc=$RC"; return 1 ;;
    READERS)
      # bl913: an op-only snapshot is read by the SHIPPED readers -- the continue hook's position
      # parse, the recover hook's step_file, and the dispatch guard's sprint_id sed (extracted from
      # the guard by its anchor and evaluated, never retyped).
      local w="$WORK/$t-readers" cont
      mkdir -p "$w/_bmad-output" "$w/.claude" "$w/home"; s="$w/_bmad-output/pipeline-snapshot.md"
      printf 'the request, line one\n\nline two\n' > "$w/blk"
      drive "$pr" "$s" --init steps-x.md 42 --set current_step_file route.md --set-block "Pipeline Position" user_request_verbatim "$w/blk"
      [ "$RC" = 0 ] || { CELL_MSG="the ops refused: rc=$RC $OUT"; return 1; }
      cont="$(printf '{"session_id":"t","transcript_path":""}' | HOME="$w/home" CLAUDE_PROJECT_DIR="$w" bash "$CONT_HOOK" 2>/dev/null)"
      printf '{"source":"compact","session_id":"t","transcript_path":""}' | HOME="$w/home" CLAUDE_PROJECT_DIR="$w" bash "$RECOVER_HOOK" > /dev/null 2>&1
      local SPAWN_SNAPSHOT="$s" SPAWN_SPRINT=""; eval "$GUARD_SPRINT_LINE"
      if grep -qF 'Current step: route.md.' <<<"$cont" && grep -qx 'step_file=route.md' "$w/_bmad-output/.recover-fired" 2>/dev/null \
         && [ "$SPAWN_SPRINT" = 42 ]; then return 0; fi
      CELL_MSG="continue=[$(grep -o 'Current step: [^ ]*' <<<"$cont")] recover=[$(grep '^step_file=' "$w/_bmad-output/.recover-fired" 2>/dev/null)] guard sprint=[$SPAWN_SPRINT]"; return 1 ;;
    SETBOLD)
      # A bold `- **current_step_file:**` seed is rewritten in place, canonical, never appended:
      # two bullets naming two step files resolve to NOTHING in the readers.
      local w="$WORK/$t-setbold" cont
      mkdir -p "$w/_bmad-output" "$w/.claude" "$w/home"; s="$w/_bmad-output/pipeline-snapshot.md"
      printf '# Pipeline Snapshot\n\n## Pipeline Position\n- **current_step_file:** old.md\n- last_gate_passed: none\n\n## Sprint Context\n- sprint_id: 7\n' > "$s"
      drive "$pr" "$s" --set current_step_file route.md
      cont="$(printf '{"session_id":"t","transcript_path":""}' | HOME="$w/home" CLAUDE_PROJECT_DIR="$w" bash "$CONT_HOOK" 2>/dev/null)"
      if [ "$RC" = 0 ] && grep -qF 'Current step: route.md.' <<<"$cont" && grep -qx -- '- current_step_file: route.md' "$s" \
         && [ "$(grep -c 'current_step_file' "$s")" = 1 ]; then return 0; fi
      CELL_MSG="rc=$RC continue=[$(grep -o 'Current step: [^ ]*' <<<"$cont")] bullets=$(grep -c 'current_step_file' "$s")"; return 1 ;;
    SUBDROP)
      # A bare `--set current_step_file` that MOVES the position drops `- sub_step:` (its value belongs to the step file it was
      # set in), as --set-in does; the near-miss, a bare --set of an unrelated key, keeps it.
      local w="$WORK/$t-subdrop" mv keep
      mkdir -p "$w/_bmad-output"; s="$w/_bmad-output/pipeline-snapshot.md"
      printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: a.md\n- sub_step: a.md#x\n- last_gate_passed: none\n\n## Sprint Context\n- sprint_id: 7\n' > "$s"
      mkdir -p "$w/keep/_bmad-output"; cp "$s" "$w/keep/_bmad-output/pipeline-snapshot.md"
      drive "$pr" "$s" --set current_step_file b.md; mv="$RC"
      { [ "$mv" = 0 ] && grep -qx -- '- current_step_file: b.md' "$s" && ! grep -q 'sub_step' "$s"; } || { CELL_MSG="move rc=$mv sub_step still present=[$(grep sub_step "$s")]"; return 1; }
      s="$w/keep/_bmad-output/pipeline-snapshot.md"
      drive "$pr" "$s" --set last_gate_passed gate-1; keep="$RC"
      if [ "$keep" = 0 ] && grep -qx -- '- last_gate_passed: gate-1' "$s" && grep -qx -- '- sub_step: a.md#x' "$s"; then return 0; fi
      CELL_MSG="near-miss rc=$keep sub_step=[$(grep sub_step "$s")]"; return 1 ;;
    LIVE)
      # Every NONE class of the s319-s321 walk, as ops, on a scrubbed copy of graph's live snapshot:
      # unpiped rows, prose paragraphs above the In-Flight header, agent cells with trailing words, and
      # the multi-line user_request_verbatim with blank lines inside it. Stamps there run to
      # 2026-11-05, so this cell pins the stamp check's "now" to 2026-11-06.
      s="$(seed_live "$WORK/$t-live")"; local w="$WORK/$t-live" prose
      prose="$(awk '/^## In-Flight Teammates/{f=1;next} f && /^agent \|/{exit} f && !/^[(]none in flight/' "$s" | cksum)"
      printf 'the handoff item one\nthe handoff item two\n' > "$w/items"
      printf 'the request, rewritten\n\nwith a second paragraph\n' > "$w/blk"
      AI_DLC_SNAPSHOT_NOW_EPOCH=1793923200 drive "$pr" "$s" \
        --row-set a459c61a43cd916a8 deliverable s321/rewritten.md \
        --row-add "a0000000000000001 toolu_01old | dev | s321/a.md | 2026-11-05T00:30:00Z | in-flight" \
        --row-delete a0000000000000001 \
        --row-add "a0000000000000002 toolu_01new | dev | s321/a.md | 2026-11-05T00:31:00Z | in-flight" \
        --line-delete "In-Flight Teammates" "(none in flight" \
        --line-replace "Recent Activity" "2026-11-04T19:55:30Z" "- 2026-11-04T19:55:30Z rewritten in place" \
        --move-to-history "Recent Activity" "2026-10-30 (" \
        --set last_imminent_fire_turns 0 "Context Reminders" \
        --key-delete "Context Reminders" "hard_block_class[]" \
        --line-replace "Open Items" "1793774009" "- fan-out round since 1793774009 consumed" \
        --line-add "Locked Decisions" "- a second locked decision" --bottom \
        --set-block "Pipeline Position" user_request_verbatim "$w/blk" \
        --row-set a0000000000000002 status stopped \
        --open-item-file "$w/items"
      [ "$RC" = 0 ] || { CELL_MSG="the ops refused: rc=$RC $OUT"; return 1; }
      local miss=""
      grep -q '^a459c61a43cd916a8 (lorem a459c61a43cd916a8) | lorem | s321/rewritten.md | 2026-11-04T23:34:15Z | stopped$' "$s" || miss="$miss row-cell-rewrite"
      { ! grep -q '^a0000000000000001 ' "$s" && grep -qx 'a0000000000000002 toolu_01new | dev | s321/a.md | 2026-11-05T00:31:00Z | stopped' "$s"; } || miss="$miss row-replace+stopped"
      ! grep -qF '(none in flight' "$s" || miss="$miss placeholder"
      { grep -qx -- '- 2026-11-04T19:55:30Z rewritten in place' "$s" && [ "$(grep -c '2026-11-04T19:55:30Z' "$s")" = 1 ]; } || miss="$miss activity-rewrite"
      { ! grep -qF '2026-10-30 (' "$s" && grep -qF '2026-10-30 (' "${s%/*}/pipeline-snapshot-history.md" 2>/dev/null; } || miss="$miss activity-trim"
      grep -qx -- '- last_imminent_fire_turns: 0' <<<"$(awk '/^## Context Reminders/{f=1;next} /^## /{f=0} f' "$s")" || miss="$miss key-add"
      ! grep -qF 'hard_block_class[]' "$s" || miss="$miss key-delete"
      grep -qx -- '- fan-out round since 1793774009 consumed' "$s" || miss="$miss open-item-rewrite"
      [ "$(awk '/^## Locked Decisions/{f=1;next} /^## /{f=0} f && NF' "$s" | tail -1)" = "- a second locked decision" ] || miss="$miss locked-append"
      [ "$(awk '/^## Open Items/{f=1;next} f && NF {print; if (++n == 2) exit}' "$s" | tr '\n' '|')" = "- the handoff item one|- the handoff item two|" ] || miss="$miss open-item-file"
      { grep -qx '    with a second paragraph' "$s" && ! grep -q '^    I lorem' "$s" && grep -qx -- '- user_request_cite: d24ed24ee6bbc0d3edf01e5ab78c8d5df82b9212e05ea50fbb847f561bce6aad' "$s"; } || miss="$miss block-rewrite"
      { [ "$(grep -c '^## ' "$s")" = 7 ] && grep -qx -- '- current_step_file: lorem-lorem-lorem.md' "$s" \
          && [ "$(awk '/^## In-Flight Teammates/{f=1;next} f && /^agent \|/{exit} f && !/^[(]none in flight/' "$s" | cksum)" = "$prose" ]; } || miss="$miss shape-kept"
      [ -z "$miss" ] && return 0
      CELL_MSG="not expressed:$miss"; return 1 ;;
    SECADD)
      # E1. On the reference consumer's reset skeleton (no In-Flight section, a suffixed declared
      # extra heading): In-Flight Teammates is added with its table header, before Context Reminders;
      # a declared extra is added; the suffixed `Deploy Baseline (...)` heading is found by its
      # declared name and a second one refused; an undeclared near-miss name is refused. On seed(),
      # Sprint Context lands in canonical order, before Recent Activity.
      local w="$WORK/$t-secadd" miss="" r1 r2 r3 r4
      s="$(seed_copy "$w" "$GSKEL")"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --section-add "In-Flight Teammates" --section-add "Operator Identity"; r1="$RC"
      cs="$(cksum < "$s")"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --section-add "Deploy Baseline"; r2="$RC"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --section-add "Deploy Baselines"; r3="$RC"
      [ "$r1" = 0 ] || miss="$miss add-rc=$r1"
      [ "$(grep -A1 '^## In-Flight Teammates$' "$s" | tail -1)" = "agent | role | deliverable | dispatched-at | status" ] || miss="$miss header"
      [ "$(grep '^## ' "$s" | tail -3 | tr '\n' '|')" = "## In-Flight Teammates|## Operator Identity|## Context Reminders|" ] || miss="$miss order"
      # D3: a declared extra whose name begins with one of the seven is refused.
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="Open Items Archive" drive "$pr" "$s" --section-add "Open Items Archive"; r4="$RC"
      { [ "$r2" = 2 ] && [ "$r3" = 2 ] && [ "$r4" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss refusals=$r2,$r3,$r4"
      s="$(seed "$w/b" 0)"; drive "$pr" "$s" --section-add "Sprint Context"
      { [ "$RC" = 0 ] && [ "$(grep '^## ' "$s" | head -3 | tr '\n' '|')" = "## Pipeline Position|## Sprint Context|## Recent Activity|" ]; } || miss="$miss canonical-order rc=$RC"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    SECMOVE)
      # E2. An invented section moves to history whole, history first; one of the seven is refused.
      local w="$WORK/$t-secmove" miss=""
      s="$(seed "$w" 0)"
      printf '\n## Teammate Ledger (detail)\n- lorem ledger line one\n- lorem ledger line two\n' >> "$s"
      drive "$pr" "$s" --section-move-to-history "Teammate Ledger"
      { [ "$RC" = 0 ] && ! grep -q 'Teammate Ledger\|lorem ledger' "$s"; } || miss="$miss moved rc=$RC"
      [ "$(grep -cE '^## Teammate Ledger \(detail\)$|^- lorem ledger line' "${s%/*}/pipeline-snapshot-history.md" 2>/dev/null)" = 3 ] || miss="$miss history"
      cs="$(cksum < "$s")"; drive "$pr" "$s" --section-move-to-history "Open Items"
      { [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss canonical-refused rc=$RC"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    SWALLOW)
      # E3. The measured shape (graph, a row line ending `| in-flight## Context Reminders`, so the
      # Context Reminders keys read as In-Flight rows' neighbours): --row-replace rewrites the row
      # without the tail and --section-add puts the heading back directly under it.
      local w="$WORK/$t-swallow" miss="" row="aca6a74f6452df2c7 | pm | lorem/s321/lorem.md (lorem p2 lorem) | 2026-11-04T06:29:01Z | in-flight"
      s="$(seed_copy "$w" "$SWALLOW")"
      AI_DLC_SNAPSHOT_NOW_EPOCH=1793923200 drive "$pr" "$s" --row-replace aca6a74f6452df2c7 "$row" --section-add "Context Reminders"
      [ "$RC" = 0 ] || miss="$miss rc=$RC"
      grep -qx -- "$row" "$s" || miss="$miss row"
      [ "$(sect "$s" "Context Reminders" | grep -c '^- ')" = 7 ] || miss="$miss reminders-body"
      [ "$(sect "$s" "In-Flight Teammates" | grep -c '|')" = 2 ] || miss="$miss inflight-body"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss $OUT"; return 1 ;;
    ROWREPLACE)
      # E4. --row-replace rewrites the one row (cell count and status membership hold); an identical
      # --row-add is a no-op exit 0; the same id with different cells is exit 2 naming --row-replace.
      local w="$WORK/$t-rowrep" miss="" r1 r2 r3
      s="$(seed "$w" 0)"
      drive "$pr" "$s" --row-replace a1111111111111111 "a1111111111111111 | dev | /w/a2.md | 2026-10-25T19:00:00Z | in-flight"
      { [ "$RC" = 0 ] && grep -qx 'a1111111111111111 | dev | /w/a2.md | 2026-10-25T19:00:00Z | in-flight' "$s" && [ "$(grep -c '^a1111111111111111 ' "$s")" = 1 ]; } || miss="$miss replace rc=$RC"
      cs="$(cksum < "$s")"
      drive "$pr" "$s" --row-replace a1111111111111111 "a1111111111111111 | dev | in-flight"; r1="$RC"
      drive "$pr" "$s" --row-replace a1111111111111111 "a1111111111111111 | dev | /w/a2.md | 2026-10-25T19:00:00Z | delivered"; r2="$RC"
      drive "$pr" "$s" --row-add "a1111111111111111 | dev | /w/a2.md | 2026-10-25T19:00:00Z | in-flight"; r3="$RC"
      { [ "$r1" = 2 ] && [ "$r2" = 2 ] && [ "$r3" = 0 ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss shape=$r1,$r2,same-readd=$r3"
      drive "$pr" "$s" --row-add "a1111111111111111 | qa | /w/a3.md | 2026-10-25T19:00:00Z | in-flight"
      { [ "$RC" = 2 ] && grep -qF -- '--row-replace' <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss differing-readd rc=$RC"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    WRAPPED)
      # E5. A bullet with continuation lines is acted on whole by --close-item, --line-replace,
      # --line-delete and --move-to-history; nothing is orphaned.
      local w="$WORK/$t-wrapped" miss=""
      s="$(seed "$w" 0)"
      awk '{ print }
        /^## Recent Activity$/ { print "- 2026-10-25T20:30Z lorem wrapped one"; print "    lorem cont one"
          print "- 2026-10-25T20:20Z lorem wrapped two"; print "    lorem cont two"
          print "- 2026-10-25T20:10Z lorem wrapped three"; print "    lorem cont three" }
        /^## Open Items$/ { print "- lorem item wrapped since 2026-10-25T19:10Z"; print "    lorem cont four" }' "$s" > "$w/x" && mv "$w/x" "$s"
      drive "$pr" "$s" --close-item "lorem item wrapped" \
        --line-replace "Recent Activity" "lorem wrapped one" "- 2026-10-25T20:30Z lorem one line" \
        --line-delete "Recent Activity" "lorem wrapped two" \
        --move-to-history "Recent Activity" "lorem wrapped three"
      [ "$RC" = 0 ] || miss="$miss rc=$RC"
      ! grep -q 'lorem cont\|lorem wrapped\|lorem item' "$s" || miss="$miss orphaned"
      grep -qx -- '- 2026-10-25T20:30Z lorem one line' "$s" || miss="$miss replaced"
      grep -qx '    lorem cont three' "${s%/*}/pipeline-snapshot-history.md" 2>/dev/null || miss="$miss history"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss $OUT"; return 1 ;;
    KEYLINE)
      # E6. In Pipeline Position and Sprint Context a `- key:` line (bold or not) is refused by
      # --line-add and --line-replace; the same line into Locked Decisions is written.
      local w="$WORK/$t-keyline" miss="" r1 r2
      s="$(seed_copy "$w" "$GSKEL")"; cs="$(cksum < "$s")"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --line-add "Sprint Context" "- is_ui_epic: true"; r1="$RC"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --line-replace "Pipeline Position" "<!-- FILL" "- **pipeline_variant:** full"; r2="$RC"
      { [ "$r1" = 2 ] && [ "$r2" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss refused=$r1,$r2"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --line-add "Locked Decisions" "- is_ui_epic: true" --bottom
      { [ "$RC" = 0 ] && [ "$(sect "$s" "Locked Decisions" | grep -c '^- is_ui_epic: true$')" = 1 ]; } || miss="$miss twin rc=$RC"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    SETCREATE)
      # E6. --set <key> <value> <section> creates in Pipeline Position / Sprint Context exactly the
      # keys of the create allowlist: a render_skeleton key (pipeline_variant, absent from the reset
      # skeleton) and an extra key (is_ui_epic) are created; a key in neither is refused.
      local w="$WORK/$t-setcreate" miss=""
      s="$(seed_copy "$w" "$GSKEL")"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --set pipeline_variant full "Pipeline Position" --set is_ui_epic TBD "Sprint Context"
      { [ "$RC" = 0 ] && [ "$(sect "$s" "Pipeline Position" | grep -c '^- pipeline_variant: full$')" = 1 ] \
          && [ "$(sect "$s" "Sprint Context" | grep -c '^- is_ui_epic: TBD$')" = 1 ]; } || miss="$miss created rc=$RC $OUT"
      cs="$(cksum < "$s")"
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --set lorem_key x "Sprint Context"
      { [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss unlisted rc=$RC"
      # N1: the skeleton key for the branch is `branch`; a second key for it is not admitted.
      AI_DLC_SNAPSHOT_EXTRA_SECTIONS="$XSEC" drive "$pr" "$s" --set current_branch x "Pipeline Position"
      { [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss current_branch rc=$RC"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    ROWIDDUP)
      # B1. --row-replace refuses a new agent cell carrying an id ANOTHER row carries (two rows the
      # dedupe and the lookups would take for one); the hit row's own id, kept, is written.
      local w="$WORK/$t-rowiddup" miss=""
      s="$(seed "$w" 0)"
      printf '%s\n' 'agentabc123 | dev | /w/a.md | 2026-10-25T19:00:00Z | in-flight' 'agentxyz999 | qa | /w/b.md | 2026-10-25T19:00:00Z | in-flight' >> "$s"
      cs="$(cksum < "$s")"
      drive "$pr" "$s" --row-replace agentabc123 'agentxyz999 | dev | /w/a.md | 2026-10-25T19:00:00Z | in-flight'
      { [ "$RC" = 2 ] && grep -qF 'agentxyz999' <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss shared-id rc=$RC"
      drive "$pr" "$s" --row-replace agentabc123 'agentabc123 toolu_01q | dev | /w/a9.md | 2026-10-25T19:00:00Z | in-flight'
      { [ "$RC" = 0 ] && grep -qx 'agentabc123 toolu_01q | dev | /w/a9.md | 2026-10-25T19:00:00Z | in-flight' "$s"; } || miss="$miss own-id rc=$RC $OUT"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    HDRREMEDY)
      # D4. The section exists without its header: a row op's refusal names the op that writes the
      # header, and that op, run exactly as named, writes it.
      local w="$WORK/$t-hdrremedy" miss="" rem
      mkdir -p "$w/.claude" "$w/_bmad-output"; s="$w/_bmad-output/pipeline-snapshot.md"
      printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step_file: a.md\n\n## In-Flight Teammates\n' > "$s"
      drive "$pr" "$s" --row-status a1111111111111111 in-flight
      rem="--line-add 'In-Flight Teammates' 'agent | role | deliverable | dispatched-at | status'"
      { [ "$RC" = 2 ] && grep -qF -- "$rem" <<<"$OUT"; } || miss="$miss remedy rc=$RC [$OUT]"
      drive "$pr" "$s" --line-add 'In-Flight Teammates' 'agent | role | deliverable | dispatched-at | status'
      { [ "$RC" = 0 ] && [ "$(sect "$s" "In-Flight Teammates" | grep -cx 'agent | role | deliverable | dispatched-at | status')" = 1 ]; } || miss="$miss applied rc=$RC"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    SECDUP)
      # D5. A duplicated canonical heading (Check 14 SCHEMA) is repairable: its LAST occurrence moves
      # to history whole, the first stays, the section ops work again, and the stamp validator and the
      # shipped continue hook read the result clean.
      local w="$WORK/$t-secdup" miss="" cont vout c8
      mkdir -p "$w/.claude" "$w/_bmad-output" "$w/home"; s="$w/_bmad-output/pipeline-snapshot.md"
      drive "$pr" "$s" --init route.md 5 --open-item 'lorem first item'
      printf '\n## Open Items\n- lorem dup item\n' >> "$s"
      drive "$pr" "$s" --open-item 'lorem refused'; [ "$RC" = 2 ] || miss="$miss pre-dup-op rc=$RC"
      drive "$pr" "$s" --section-move-to-history 'Open Items'
      { [ "$RC" = 0 ] && [ "$(grep -c '^## Open Items' "$s")" = 1 ] && grep -qx -- '- lorem first item' "$s" && ! grep -q 'lorem dup item' "$s"; } || miss="$miss moved rc=$RC $OUT"
      grep -qx -- '- lorem dup item' "$w/_bmad-output/pipeline-snapshot-history.md" 2>/dev/null || miss="$miss history"
      drive "$pr" "$s" --open-item 'lorem after'; [ "$RC" = 0 ] || miss="$miss post-op rc=$RC"
      # The discriminators are the refused op before the move and the working op after it. The
      # validator does not detect a duplicate heading, so its clean run is a regression check only.
      vout="$(AI_DLC_PROJECT_ROOT="$w" bash "$VAL" --root "$w" --only pipeline-snapshot.md 2>&1)"; local vrc=$?
      { [ "$vrc" = 0 ] && ! grep -q 'SCHEMA' <<<"$vout"; } || miss="$miss validator rc=$vrc"
      cont="$(printf '{"session_id":"t","transcript_path":""}' | HOME="$w/home" CLAUDE_PROJECT_DIR="$w" bash "$CONT_HOOK" 2>/dev/null | grep -o 'Current step: [^ ]*')"
      printf '{"source":"compact","session_id":"t","transcript_path":""}' | HOME="$w/home" CLAUDE_PROJECT_DIR="$w" bash "$RECOVER_HOOK" > /dev/null 2>&1
      c8="$(cd "$w" && HOME="$w/home" bash "$VMR" 900 2>&1 | grep 'CHECK 8:')"
      { grep -qF 'Current step: route.md.' <<<"$cont" && grep -qx 'step_file=route.md' "$w/_bmad-output/.recover-fired" 2>/dev/null && grep -qF 'at route.md' <<<"$c8"; } || miss="$miss readers=[$cont][$c8]"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    POSLINE)
      # N6. With no dash position bullet in Pipeline Position, every shipped reader falls back to a
      # looser grammar: the continue and recover hooks to the first line anywhere naming the key,
      # Check 8 to the first such line in the section, and all three read a `* key:` or a bare
      # `key:` line. So outside --set/--init a `* current_step_file:` or bare `current_step_file:`
      # line is refused in any section, and a `* key:` line in Pipeline Position. The SHIPPED readers
      # then run on what is on disk: none may read wrong.md. Positive half: the --set create the
      # refusals name is written and all three read route.md.
      local w="$WORK/$t-posline" miss="" rr="" cont c8 rec
      mkdir -p "$w/.claude" "$w/_bmad-output" "$w/home"; s="$w/_bmad-output/pipeline-snapshot.md"
      printf '# Pipeline Snapshot\n\n## Pipeline Position\n- last_gate_passed: none\n\n## Sprint Context\n- sprint_id: 7\n\n## Recent Activity\n- 2026-10-25T20:00Z older entry\n' > "$s"
      cs="$(cksum < "$s")"
      drive "$pr" "$s" --line-add 'Pipeline Position' '* current_step_file: wrong.md'; rr="$rr $RC"
      drive "$pr" "$s" --line-add 'Pipeline Position' 'current_step_file: wrong.md'; rr="$rr $RC"
      drive "$pr" "$s" --line-add 'Recent Activity' 'current_step_file: wrong.md' --bottom; rr="$rr $RC"
      drive "$pr" "$s" --line-add 'Pipeline Position' '* pipeline_variant: full'; rr="$rr $RC"
      drive "$pr" "$s" --line-add 'Recent Activity' '- 2026-10-25T21:31Z the current step is x: note' --bottom; rr="$rr $RC"
      { [ "$rr" = " 2 2 2 2 2" ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss refused=[$rr]"
      posread() {
        cont="$(printf '{"session_id":"t","transcript_path":""}' | HOME="$w/home" CLAUDE_PROJECT_DIR="$w" bash "$CONT_HOOK" 2>/dev/null | grep -o 'Current step: [^ ]*')"
        rm -f "$w/_bmad-output/.recover-fired"
        printf '{"source":"compact","session_id":"t","transcript_path":""}' | HOME="$w/home" CLAUDE_PROJECT_DIR="$w" bash "$RECOVER_HOOK" > /dev/null 2>&1
        rec="$(grep '^step_file=' "$w/_bmad-output/.recover-fired" 2>/dev/null)"
        c8="$(cd "$w" && HOME="$w/home" bash "$VMR" 900 2>&1 | grep 'CHECK 8:')"
      }
      posread
      ! grep -qE 'wrong\.md|is x' <<<"$cont $rec $c8" || miss="$miss readers-read-wrong=[$cont][$rec][$c8]"
      grep -qF 'CHECK 8: SKIP' <<<"$c8" || miss="$miss c8-control=[$c8]"
      drive "$pr" "$s" --line-add 'Recent Activity' '- 2026-10-25T21:30Z lorem note: done' --bottom; [ "$RC" = 0 ] || miss="$miss nearmiss rc=$RC"
      drive "$pr" "$s" --set current_step_file route.md 'Pipeline Position'; [ "$RC" = 0 ] || miss="$miss set rc=$RC $OUT"
      # With the position bullet written, the readers count it and the same activity line is fine.
      drive "$pr" "$s" --line-add 'Recent Activity' '- 2026-10-25T21:32Z the current step is x: note' --bottom; [ "$RC" = 0 ] || miss="$miss counted-state rc=$RC"
      # In the counted state the fallback guard is off, so the position-bullet shape alone must
      # still refuse a `*` bullet outside Pipeline Position.
      cs="$(cksum < "$s")"
      drive "$pr" "$s" --line-add 'Recent Activity' '* current_step_file: wrong.md' --bottom
      { [ "$RC" = 2 ] && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss counted-star rc=$RC"
      posread
      { grep -qF 'Current step: route.md.' <<<"$cont" && [ "$rec" = step_file=route.md ] && grep -qF 'at route.md' <<<"$c8"; } || miss="$miss readers-after-set=[$cont][$rec][$c8]"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    IFLINEREFUSE)
      # BL-953. --line-replace into In-Flight Teammates applies the status vocabulary to a table row it
      # writes: free text and `done` are exit 2 with the cell VALUE named in quotes, file unchanged.
      local w="$WORK/$t-iflr" miss="" st row
      s="$(seed "$w" 0)"; cs="$(cksum < "$s")"
      for st in "in-flight (join: x)" done; do
        row="a1111111111111111 | dev | /w/a.md | 2026-10-25T19:00:00Z | $st"
        AI_DLC_SNAPSHOT_NOW_EPOCH="$NOW" drive "$pr" "$s" --line-replace "In-Flight Teammates" a1111111111111111 "$row"
        [ "$RC" = 2 ] || miss="$miss rc=$RC($st)"
        grep -qF "the status cell '$st' is not in-flight" <<<"$OUT" || miss="$miss msg($st)=$OUT"
        [ "$(cksum < "$s")" = "$cs" ] || miss="$miss changed($st)"
      done
      # A `dispatched-at` decoy cell is not the header, and a row of bare `-` cells is not a table rule.
      for st in "WIP" "-"; do
        if [ "$st" = WIP ]; then row="a1111111111111111 | dev | dispatched-at | 2026-10-25T19:00:00Z | WIP"
        else row="- | - | - | - | -"; fi
        AI_DLC_SNAPSHOT_NOW_EPOCH="$NOW" drive "$pr" "$s" --line-replace "In-Flight Teammates" a1111111111111111 "$row"
        [ "$RC" = 2 ] || miss="$miss rc=$RC($st)"
        grep -qF "the status cell '$st' is not in-flight" <<<"$OUT" || miss="$miss msg($st)=$OUT"
        [ "$(cksum < "$s")" = "$cs" ] || miss="$miss changed($st)"
      done
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    IFLINEWRITE)
      # BL-953 twin. A member status written by --line-replace into In-Flight Teammates is rc 0 and
      # written (the guard is not refuse-all); a Recent Activity --line-replace is written; the
      # header text and the --- rule are no row, so they are not judged (here: the rule is rewritten).
      local w="$WORK/$t-iflw" miss="" row="a1111111111111111 | dev | /w/a.md | 2026-10-25T19:00:00Z | delivered-reachable"
      s="$(seed "$w" 0)"
      AI_DLC_SNAPSHOT_NOW_EPOCH="$NOW" drive "$pr" "$s" --line-replace "In-Flight Teammates" a1111111111111111 "$row"
      { [ "$RC" = 0 ] && grep -qxF -- "$row" "$s"; } || miss="$miss member rc=$RC $OUT"
      AI_DLC_SNAPSHOT_NOW_EPOCH="$NOW" drive "$pr" "$s" --line-replace "Recent Activity" "older entry" "- 2026-10-25T20:00Z rewritten by line-replace"
      { [ "$RC" = 0 ] && grep -qxF -- "- 2026-10-25T20:00Z rewritten by line-replace" "$s"; } || miss="$miss activity rc=$RC $OUT"
      AI_DLC_SNAPSHOT_NOW_EPOCH="$NOW" drive "$pr" "$s" --line-replace "In-Flight Teammates" "--- | ---" "---- | ---- | ---- | ---- | ----"
      { [ "$RC" = 0 ] && grep -qxF -- "---- | ---- | ---- | ---- | ----" "$s"; } || miss="$miss rule rc=$RC $OUT"
      # A rewrite of the header LINE itself, which names dispatched-at, is written.
      AI_DLC_SNAPSHOT_NOW_EPOCH="$NOW" drive "$pr" "$s" --line-replace "In-Flight Teammates" "agent | role" "agent  |  role | deliverable | dispatched-at | status"
      { [ "$RC" = 0 ] && grep -qxF -- "agent  |  role | deliverable | dispatched-at | status" "$s"; } || miss="$miss header rc=$RC $OUT"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    HELDLINE)
      # An unbulleted `held:` line written by --line-replace into Open Items gets the `- ` bullet --open-item adds (the
      # shape graph's s326 snapshot carried without it); an unbulleted non-hold line into Open Items and an unbulleted
      # `held:` line into Recent Activity are written as given.
      local w="$WORK/$t-held" miss="" hl="held: story-326-3 until operator per-command graphman confirmations for sgd133 retirement, run only after the release (re-confirmed by the operator at the deploy-validate approval 'Approve merge and deploy (Recommended)' with 1.3 held, 13:48:10Z; the operator's release-time action, unchanged) since 1797086521"
      s="$(seed "$w" 0)"
      drive "$pr" "$s" --line-replace "Open Items" "story-1 since" "$hl" --line-replace "Open Items" "story-2 since" "fan-out round story-2 resumed" \
        --line-replace "Recent Activity" "older entry" "held: story-1 until noted since 1792960000"
      { [ "$RC" = 0 ] && [ "$(sect "$s" "Open Items" | grep -cxF -- "- $hl")" = 1 ]; } || miss="$miss bullet rc=$RC $OUT"
      [ "$(sect "$s" "Open Items" | grep -cxF -- "fan-out round story-2 resumed")" = 1 ] || miss="$miss nonhold"
      [ "$(sect "$s" "Recent Activity" | grep -cxF -- "held: story-1 until noted since 1792960000")" = 1 ] || miss="$miss othersection"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    IFADDREFUSE)
      # BL-963. --line-add into In-Flight Teammates applies the status vocabulary to the row it adds:
      # free text and `done` are exit 2 with the cell VALUE named in quotes, file unchanged.
      local w="$WORK/$t-ifar" miss="" st
      s="$(seed "$w" 0)"; cs="$(cksum < "$s")"
      for st in "18/19 delivered (still out: x)" done; do
        drive "$pr" "$s" --line-add "In-Flight Teammates" "a2222222222222222 | qa | /w/b.md | 2026-10-25T21:00:00Z | $st" --bottom
        [ "$RC" = 2 ] || miss="$miss rc=$RC($st)"
        grep -qF "the status cell '$st' is not in-flight" <<<"$OUT" || miss="$miss msg($st)=$OUT"
        [ "$(cksum < "$s")" = "$cs" ] || miss="$miss changed($st)"
      done
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    IFADDWRITE)
      # BL-963 twin. A member-status row added by --line-add into In-Flight Teammates is rc 0 and
      # written (the guard is not refuse-all), and so is a --- rule.
      local w="$WORK/$t-ifaw" miss="" row="a2222222222222222 | qa | /w/b.md | 2026-10-25T21:00:00Z | in-flight"
      s="$(seed "$w" 0)"
      drive "$pr" "$s" --line-add "In-Flight Teammates" "$row" --bottom
      { [ "$RC" = 0 ] && grep -qxF -- "$row" "$s"; } || miss="$miss member rc=$RC $OUT"
      drive "$pr" "$s" --line-add "In-Flight Teammates" "---- | ---- | ---- | ---- | ----" --bottom
      { [ "$RC" = 0 ] && grep -qxF -- "---- | ---- | ---- | ---- | ----" "$s"; } || miss="$miss rule rc=$RC $OUT"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    IFADDDUPHDR)
      # BL-963. A second header line-added beside the one present is a row whose status cell reads
      # `status`: exit 2, file unchanged, one header. (A header into a header-less section is written:
      # HDRREMEDY's applied half.)
      local w="$WORK/$t-ifdh" miss=""
      s="$(seed "$w" 0)"; cs="$(cksum < "$s")"
      drive "$pr" "$s" --line-add "In-Flight Teammates" "agent | role | deliverable | dispatched-at | status" --bottom
      { [ "$RC" = 2 ] && grep -qF "the status cell 'status' is not in-flight" <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ]; } || miss="$miss rc=$RC $OUT"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    BUDGET)
      # BL-819 item 5. The budget is enforced at write: a candidate past budget + grace (6000 + 10% tokens)
      # AND larger than the file it replaces first moves its oldest-keyed Recent Activity entries to
      # history down to budget x 4 bytes (never a handoff record, an operator-source line or a stamped
      # line for sitting at the bottom; a date-only `- YYYY-MM-DD ` entry keyed at midnight, an unstamped entry keyed as the stamped
      # one below it, equal keys bottom first); with no movable entry
      # left it is exit 1 with the file byte-identical and no history; the same call that
      # also moves a line to history (net shrink) is written; a candidate that grows inside the grace band
      # is written; --gate-passed writes the gate facts from its arguments and never current_step_file.
      local w="$WORK/$t-budget" miss="" n pad
      local hk; hk="$(hookpick ai-dlc-handoff-pending.sh)" || { echo "FIXTURE BROKEN: no ai-dlc-handoff-pending.sh to copy" >&2; exit 2; }
      s="$(seed "$w-over" 0)"; padsnap "$s" 28000; cs="$(cksum < "$s")"
      mkdir -p "$w-over/.claude/hooks"; cp "$hk" "$w-over/.claude/hooks/ai-dlc-handoff-pending.sh"
      drive "$pr" "$s" --activity "$T_OK grow gggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggggg"
      { [ "$RC" = 1 ] && grep -qF 'REFUSED by the budget' <<<"$OUT" && [ "$(cksum < "$s")" = "$cs" ] \
        && [ ! -e "$w-over/_bmad-output/pipeline-snapshot-history.md" ]; } || miss="$miss over-grow rc=$RC $OUT"
      # The offender: Recent Activity is the weight. A handoff record and an operator-source line sit at the
      # OLDEST stamps; the padding runs newest-first so its oldest entries are at the bottom of the padding;
      # one stamped line sits last, newest of all. The oldest padding entries go, not the bottom line.
      local ov="$s"; s="$(seed "$w-mv" 0)"; mkdir -p "$w-mv/.claude/hooks"; cp "$hk" "$w-mv/.claude/hooks/ai-dlc-handoff-pending.sh"
      local hist="$w-mv/_bmad-output/pipeline-snapshot-history.md" hp='  - **HANDOFF POINT 2026-10-01T00:00Z** sess old' os='- 2026-10-01T00:01Z operator source: for "row x" held by the operator'
      awk -v hp="$hp" -v os="$os" '{ print } /^## Recent Activity/ { print "- 2026-10-01T00:00Z session handoff note"; print hp; print os
        for (i = 299; i >= 1; i--) printf "- 2026-10-02T%02d:%02dZ pad%03d xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx\n", int(i / 60), i % 60, i
        print "- 2026-10-25T21:00Z newest line sitting last" }' "$s" > "$s.new" && mv "$s.new" "$s"
      drive "$pr" "$s" --activity "$T_OK grow"
      { [ "$RC" = 0 ] && [ "$(wc -c < "$s" | tr -d ' ')" -le 24000 ] && grep -qxF -- "$hp" "$s" && grep -qxF -- "$os" "$s" \
        && grep -qF -- 'newest line sitting last' "$s" && grep -qF -- "$T_OK grow" "$s" && grep -qF 'pad299 ' "$s" \
        && ! grep -qF 'pad001 ' "$s" && grep -qF 'pad001 ' "$hist" && ! grep -qF 'newest line sitting last' "$hist" \
        && grep -qF 'moved to history (budget): Recent Activity: - 2026-10-02T00:01Z pad001' <<<"$OUT" \
        && grep -qE 'snapshot-update: [0-9]+ entr\(ies\) moved to history by the budget' <<<"$OUT"; } || miss="$miss over-move rc=$RC $OUT"
      # Date-only stamps (BL-1306). Recent Activity holds no timed entry (the seed's two are dropped), as on the consumer; Locked
      # Decisions pads the candidate to ~27080 bytes (padsnap lines are 97 bytes), so about 3080 must go: the unstamped entry at the very
      # bottom first (nothing stamped below it, so it is the oldest), then the older date-only entry, then of the two big same-day entries the BOTTOM one, and the loop stops. The newer date-only entry, the top
      # same-day entry and the oldest-dated pinned entries (a handoff record continuation, an operator-source
      # line) stay.
      s="$(seed "$w-do" 0)"; mkdir -p "$w-do/.claude/hooks"; cp "$hk" "$w-do/.claude/hooks/ai-dlc-handoff-pending.sh"
      local dh="$w-do/_bmad-output/pipeline-snapshot-history.md" dhp='  - **HANDOFF POINT 2026-09-01T00:00Z** sess older' \
        dos='- 2026-09-01 operator source: for "row y" held by the operator' big
      big="$(awk 'BEGIN { while (n++ < 3150) printf "y" }')"
      awk -v hp="$dhp" -v os="$dos" -v big="$big" '/^- 2026-10-25T2[03]:[0-9][0-9]Z / { next } { print } /^## Recent Activity/ {
        print "- 2026-10-20 newer date-only entry stays"
        print "- 2026-10-05 same-day TOP entry stays"; print "  " big
        print "- 2026-10-05 same-day BOTTOM entry moves"; print "  " big
        print "- 2026-10-04 older date-only entry moves"
        print "- 2026-09-01 session handoff note"; print hp; print os
        print "- an unstamped entry, oldest of all" }' "$s" > "$s.new" && mv "$s.new" "$s"
      padsnap "$s" 27700
      drive "$pr" "$s" --activity "$T_OK grow"
      { [ "$RC" = 0 ] && grep -qxF 'snapshot-update: 3 entr(ies) moved to history by the budget' <<<"$OUT" \
        && grep -qF 'older date-only entry moves' "$dh" && ! grep -qF 'older date-only entry moves' "$s" \
        && grep -qF 'same-day BOTTOM entry moves' "$dh" && ! grep -qF 'same-day BOTTOM entry moves' "$s" \
        && grep -qF 'same-day TOP entry stays' "$s" && grep -qF 'newer date-only entry stays' "$s" \
        && grep -qxF -- "$dhp" "$s" && grep -qxF -- "$dos" "$s" \
        && grep -qxF -- '- an unstamped entry, oldest of all' "$dh" && ! grep -qF 'an unstamped entry, oldest of all' "$s" \
        && grep -qxF 'moved to history (budget): Recent Activity: - an unstamped entry, oldest of all' <<<"$OUT" \
        && grep -qF -- "$T_OK grow" "$s"; } || miss="$miss date-only rc=$RC $OUT"
      # Unstamped entries. (i) Graph's shape: 23 of them, about 16 KB, and no stamped one. The bottom ones go, the top ones stay.
      local un="$w-un" uh big3="${big:0:2950}" side='- 2026-10-20T00:00Z newer stamped entry stays'
      s="$(seed "$un" 0)"; seed_hook "$un"; uh="$un/_bmad-output/pipeline-snapshot-history.md"
      awk -v f="${big:0:680}" '/^- 2026-10-25T2[03]:[0-9][0-9]Z / { next } { print } /^## Recent Activity/ {
        for (i = 1; i <= 23; i++) printf "- entry u%02d %s\n", i, f }' "$s" > "$s.new" && mv "$s.new" "$s"
      padsnap "$s" 26300
      drive "$pr" "$s" --activity "$T_OK grow ${big:0:500}"
      { [ "$RC" = 0 ] && grep -qF -- '- entry u23 ' "$uh" && grep -qF -- '- entry u22 ' "$uh" && ! grep -qF 'entry u23 ' "$s" \
        && grep -qF -- '- entry u01 ' "$s" && grep -qF -- '- entry u02 ' "$s" && ! grep -qF 'entry u02 ' "$uh" \
        && [ "$(wc -c < "$s" | tr -d ' ')" -le 24000 ]; } || miss="$miss unstamped-only rc=$RC $OUT"
      # (ii) An unstamped entry above a stamped one, about 2960 bytes each: at about 26700 bytes one must go, the stamped one; at
      # about 28000 both go. The newer stamped entry above them stays.
      for n in 27200 28500; do
        s="$(seed "$un$n" 0)"; seed_hook "$un$n"; uh="$un$n/_bmad-output/pipeline-snapshot-history.md"
        awk -v f="$big3" -v side="$side" '/^- 2026-10-25T2[03]:[0-9][0-9]Z / { next } { print } /^## Recent Activity/ {
          print side; print "- unstamped above " f; print "- 2026-10-05T00:00Z stamped below " f }' "$s" > "$s.new" && mv "$s.new" "$s"
        padsnap "$s" "$n"
        drive "$pr" "$s" --activity "$T_OK grow"
        { [ "$RC" = 0 ] && grep -qF 'stamped below ' "$uh" && ! grep -qF 'stamped below ' "$s" && grep -qxF -- "$side" "$s"; } || miss="$miss mixed-$n rc=$RC $OUT"
        if [ "$n" = 27200 ]; then grep -qF -- '- unstamped above ' "$s" && grep -qF 'snapshot-update: 1 entr(ies) moved' <<<"$OUT" || miss="$miss mixed-one $OUT"
        else grep -qF -- '- unstamped above ' "$uh" && grep -qF 'snapshot-update: 2 entr(ies) moved' <<<"$OUT" || miss="$miss mixed-both $OUT"; fi
      done
      # (iii) What an unstamped line keeps its place for. The one movable entry frees less than the budget asks, so every movable
      # entry goes, and each line still there is one the mover may not take.
      s="$(seed "$un-keep" 0)"; seed_hook "$un-keep"; uh="$un-keep/_bmad-output/pipeline-snapshot-history.md"
      printf '%s\n' '- branch: x' '- **`git_branch`**: y' '- HANDOFF POINT sess unstamped' '- operator source: for "row z" held by the operator' \
        '- Operator Source: for "row w" held by the operator' 'a bare column-0 line' > "$WORK/$t-keep.txt"
      awk -v f="${big:0:2400}" -v kf="$WORK/$t-keep.txt" '/^- 2026-10-25T2[03]:[0-9][0-9]Z / { next } { print } /^## Recent Activity/ {
        print "- movable unstamped " f; while ((getline l < kf) > 0) print l }' "$s" > "$s.new" && mv "$s.new" "$s"
      padsnap "$s" 27250
      drive "$pr" "$s" --activity "own unstamped entry"
      { [ "$RC" = 0 ] && grep -qF -- '- movable unstamped ' "$uh" && grep -qxF 'snapshot-update: 1 entr(ies) moved to history by the budget' <<<"$OUT" \
        && grep -qxF -- '- own unstamped entry' "$s"; } || miss="$miss keep rc=$RC $OUT"
      while IFS= read -r n; do grep -qxF -- "$n" "$s" || miss="$miss moved($n)"; done < "$WORK/$t-keep.txt"
      s="$ov"
      drive "$pr" "$s" --activity "$T_OK trim" --move-to-history 'Locked Decisions' 'locked 001 '
      { [ "$RC" = 0 ] && grep -qF -- "$T_OK trim" "$s" && ! grep -qF 'locked 001 ' "$s"; } || miss="$miss over-shrink rc=$RC $OUT"
      s="$(seed "$w-grace" 0)"; padsnap "$s" 25200
      drive "$pr" "$s" --activity "$T_OK grow"
      { [ "$RC" = 0 ] && grep -qF -- "$T_OK grow" "$s"; } || miss="$miss grace-grow rc=$RC $OUT"
      s="$(seed "$w-gate" 0)"; sed -i '' "s/^- current_step: implementation/- current_step_file: old.md/" "$s"
      drive "$pr" "$s" --gate-passed "retro gate" n123 2026-10-25T21:30:00Z implementation.md
      { [ "$RC" = 0 ] && grep -qx -- '- last_gate_passed: retro gate (2026-10-25T21:30:00Z)' "$s" \
        && grep -qF -- '2026-10-25T21:30Z gate retro gate passed (nonce n123)' "$s" \
        && grep -qx -- '- current_step_file: implementation.md' "$s"; } || miss="$miss gate-passed rc=$RC $OUT"
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    NOTJUDGED|JUDGED|RELSNAP)
      local p="$WORK/$t-$c" old='- fan-out round story-1 since 2026-10-25T19:00Z' err='gate-metrics.jsonl exists but carries no parseable "sha" field.' nj
      s="$(seed "$p" 0)"; world_git init -q "$p" || { echo "FIXTURE BROKEN: git init in $p" >&2; exit 2; }
      grep -qxF -- "$old" "$s" || { echo "FIXTURE BROKEN: the seed holds no '$old'" >&2; exit 2; }
      if [ "$c" != JUDGED ]; then
        mkdir -p "$p/_bmad-output/implementation-artifacts"
        printf '{"v":1,"sprint":300,"gate":"planning","sha":"","check":"14","verdict":"PASS"}\n' > "$p/_bmad-output/implementation-artifacts/gate-metrics.jsonl"
      fi
      if [ "$c" = NOTJUDGED ]; then
        cell JUDGED "$pr" "$t" || { CELL_MSG="twin with no metrics file: $CELL_MSG"; return 1; }
        cs="$(cksum < "$s")"
        drive "$pr" "$s" --line-delete 'Open Items' story-1 --activity "$T_FUT planned"
        if [ "$RC" != 1 ] || ! grep -q '^FUTURE ' <<<"$OUT" || grep -qF 'NOT JUDGED' <<<"$OUT" || [ "$(cksum < "$s")" != "$cs" ]; then
          CELL_MSG="refused stamp: rc=$RC $OUT"; return 1; fi
      fi
      if [ "$c" = RELSNAP ]; then
        nj="_bmad-output/pipeline-snapshot.md"
        OUT="$(cd "$p" && AI_DLC_PROJECT_ROOT="$p" snu_run "$pr" --snapshot "$nj" --line-delete 'Open Items' story-1 2>&1)"; RC=$?
        if [ "$RC" != 0 ] || ! grep -qxF -- "snapshot-update: NOT JUDGED by the conservation check (exit 2); $nj was written without it." <<<"$OUT"; then
          CELL_MSG="relative path: rc=$RC $OUT"; return 1; fi
        ln -s "$p" "$p-link" || { echo "FIXTURE BROKEN: ln -s $p-link" >&2; exit 2; }
        nj="$p-link/_bmad-output/pipeline-snapshot.md"; old="${old//story-1/story-2}"; old="${old/19:00Z/19:05Z}"
        grep -qxF -- "$old" "$s" || { echo "FIXTURE BROKEN: the world holds no '$old'" >&2; exit 2; }
        OUT="$(AI_DLC_PROJECT_ROOT="$p" snu_run "$pr" --snapshot "$nj" --line-delete 'Open Items' story-2 2>&1)"; RC=$?
      else nj="$s"; drive "$pr" "$s" --line-delete 'Open Items' story-1; fi
      nj="snapshot-update: NOT JUDGED by the conservation check (exit 2); $nj was written without it."
      if [ "$RC" = 0 ] && ! grep -qxF -- "$old" "$s" && grep -qxF '## Open Items' "$s" && grep -qF 'snapshot-update: 1 op(s) written to ' <<<"$OUT"; then
        if [ "$c" = JUDGED ]; then grep -qF 'NOT JUDGED' <<<"$OUT" || return 0
        elif [ "$(grep -cxF -- "$nj" <<<"$OUT")" = 1 ] && grep -qF "$err" <<<"$OUT"; then return 0; fi
      fi
      CELL_MSG="rc=$RC $OUT"; return 1 ;;
    HISTNL)
      local h rec='- an old moved record, last line' end miss=""
      for end in '' '\n'; do
        s="$(seed "$WORK/$t-histnl${end:+-twin}" 0)"; h="${s%/*}/pipeline-snapshot-history.md"
        printf "# History\n\n$rec$end" > "$h"
        drive "$pr" "$s" --move-to-history 'Open Items' story-1
        { [ "$RC" = 0 ] && [ "$(sed -n 3p "$h")" = "$rec" ] && sed -n 4p "$h" | grep '^## \[MOVED .*--move-to-history\]$' >/dev/null \
          && grep -qxF -- '- fan-out round story-1 since 2026-10-25T19:00Z' "$h"; } || miss="$miss end='$end' rc=$RC [$(cat "$h")]"
      done
      [ -z "$miss" ] && return 0
      CELL_MSG="$miss"; return 1 ;;
    *) echo "FIXTURE BROKEN unknown cell $c" >&2; exit 2 ;;
  esac
}

echo "snapshot-update-stamps:"

# --- shipped program --------------------------------------------------------
# The shipped program, one cell per arm.
if cell VALID "$PROG" ship; then ok "VALID: four ops in one call are written"; else bad "VALID: $CELL_MSG"; fi
if cell FUTURE "$PROG" ship; then ok "FUTURE: a stamp two hours ahead is refused and the file is unchanged"; else bad "FUTURE: $CELL_MSG"; fi
if cell PIPED "$PROG" ship; then ok "PIPED: a row update on a \`| a | b |\` table keeps its pipes"; else bad "PIPED: $CELL_MSG"; fi
if cell FUTUREROW "$PROG" ship; then ok "FUTUREROW: a future dispatched-at is refused, file unchanged"; else bad "FUTUREROW: $CELL_MSG"; fi
if cell MALFORMED "$PROG" ship; then ok "MALFORMED: \`T21:2xZ\` is refused, file unchanged"; else bad "MALFORMED: $CELL_MSG"; fi
if cell NEARMISS "$PROG" ship; then ok "NEARMISS: the declared placeholder and a \`~\` approximation are written"; else bad "NEARMISS: $CELL_MSG"; fi
if cell OLDLINE "$PROG" ship; then ok "OLDLINE: a future stamp already in the file is not re-judged"; else bad "OLDLINE: $CELL_MSG"; fi
if cell PAYLOADDUP "$PROG" ship; then ok "PAYLOADDUP: a second copy of a line already in the file is part of the payload and is judged"; else bad "PAYLOADDUP: $CELL_MSG"; fi
for c in zero two cells; do
  if cell "AMBIG-$c" "$PROG" ship; then ok "AMBIG/$c: refused with exit 2, file unchanged"; else bad "AMBIG/$c: $CELL_MSG"; fi
done
if cell NOVAL "$PROG" ship; then ok "NOVAL: no sibling validator is exit 2, nothing written"; else bad "NOVAL: $CELL_MSG"; fi
if cell LOCKWAIT "$PROG" ship; then ok "LOCKWAIT: a writer behind a held lock neither writes nor exits; released, it writes on top of the holder's row"; else bad "LOCKWAIT: $CELL_MSG"; fi
if cell LOCKSTALE "$PROG" ship; then ok "LOCKSTALE: a lock whose holder is dead is broken and the write proceeds"; else bad "LOCKSTALE: $CELL_MSG"; fi
if cell LOCKTIMEOUT "$PROG" ship; then ok "LOCKTIMEOUT: a lock held for the whole run is exit 3, LOCK TIMEOUT named, file unchanged"; else bad "LOCKTIMEOUT: $CELL_MSG"; fi
if cell BLOCKSET "$PROG" ship; then ok "BLOCKSET: --set on the live multi-line user_request_verbatim is exit 2, file unchanged"; else bad "BLOCKSET: $CELL_MSG"; fi
if cell BLOCKCONTENT "$PROG" ship; then ok "BLOCKCONTENT: --set-block content carrying \`- current step: x.md\` is exit 2, file unchanged"; else bad "BLOCKCONTENT: $CELL_MSG"; fi
if cell STATUSVOC "$PROG" ship; then ok "STATUSVOC: --row-set status 'in-flight (join: x)' and --row-status delivered are exit 2, file unchanged"; else bad "STATUSVOC: $CELL_MSG"; fi
if cell READERS "$PROG" ship; then ok "READERS: an op-only snapshot (--init, --set, --set-block) resolves route.md in the continue and recover hooks and sprint 42 in the guard's sed"; else bad "READERS: $CELL_MSG"; fi
if cell SETBOLD "$PROG" ship; then ok "SETBOLD: --set on a bold current_step_file rewrites it canonical in place, and the continue hook reads it"; else bad "SETBOLD: $CELL_MSG"; fi
if cell SUBDROP "$PROG" ship; then ok "SUBDROP: a bare --set current_step_file that moves the position drops sub_step; a bare --set of another key keeps it"; else bad "SUBDROP: $CELL_MSG"; fi
if cell LIVE "$PROG" ship; then ok "LIVE: every NONE class of the walk is expressed as ops on the scrubbed live snapshot, its shape kept"; else bad "LIVE: $CELL_MSG"; fi
if cell SECADD "$PROG" ship; then ok "SECADD: --section-add writes In-Flight with its header and a declared extra before Context Reminders, Sprint Context in canonical order, and refuses the suffixed extra twice and an undeclared name"; else bad "SECADD: $CELL_MSG"; fi
if cell SECMOVE "$PROG" ship; then ok "SECMOVE: --section-move-to-history moves an invented section whole to history and refuses one of the seven"; else bad "SECMOVE: $CELL_MSG"; fi
if cell SWALLOW "$PROG" ship; then ok "SWALLOW: --row-replace plus --section-add 'Context Reminders' repairs a row that swallowed the heading"; else bad "SWALLOW: $CELL_MSG"; fi
if cell ROWREPLACE "$PROG" ship; then ok "ROWREPLACE: --row-replace rewrites one row; a bad shape or status is refused; an identical re-add is a no-op and a differing one names --row-replace"; else bad "ROWREPLACE: $CELL_MSG"; fi
if cell WRAPPED "$PROG" ship; then ok "WRAPPED: --close-item, --line-replace, --line-delete and --move-to-history take a wrapped bullet whole"; else bad "WRAPPED: $CELL_MSG"; fi
if cell KEYLINE "$PROG" ship; then ok "KEYLINE: a - key: line is refused by --line-add/--line-replace in Sprint Context/Pipeline Position and written in Locked Decisions"; else bad "KEYLINE: $CELL_MSG"; fi
if cell SETCREATE "$PROG" ship; then ok "SETCREATE: --set creates a skeleton key and an allowlisted extra key in the two sections and refuses an unlisted key"; else bad "SETCREATE: $CELL_MSG"; fi
if cell ROWIDDUP "$PROG" ship; then ok "ROWIDDUP: --row-replace refuses an agent cell carrying another row's id, and keeps the hit row's own id"; else bad "ROWIDDUP: $CELL_MSG"; fi
if cell HDRREMEDY "$PROG" ship; then ok "HDRREMEDY: a row op on a header-less In-Flight section names the --line-add that writes the header, and that op writes it"; else bad "HDRREMEDY: $CELL_MSG"; fi
if cell SECDUP "$PROG" ship; then ok "SECDUP: a duplicated Open Items heading loses its last copy to history; the ops, the validator and the continue hook read the result clean"; else bad "SECDUP: $CELL_MSG"; fi
if cell POSLINE "$PROG" ship; then ok "POSLINE: \`* current_step_file:\` and bare \`current_step_file:\` lines are refused, and the shipped continue, recover and Check 8 readers read no wrong position"; else bad "POSLINE: $CELL_MSG"; fi
if cell IFLINEREFUSE "$PROG" ship; then ok "IFLINEREFUSE: --line-replace into In-Flight Teammates refuses a free-text and a done status cell, names the value, file unchanged"; else bad "IFLINEREFUSE: $CELL_MSG"; fi
if cell IFLINEWRITE "$PROG" ship; then ok "IFLINEWRITE: --line-replace writes a member status row, a Recent Activity line and a rewritten --- rule"; else bad "IFLINEWRITE: $CELL_MSG"; fi
if cell HELDLINE "$PROG" ship; then ok "HELDLINE: --line-replace writes an unbulleted held: line into Open Items as \`- held:\`, a non-hold line and a held: line into Recent Activity as given"; else bad "HELDLINE: $CELL_MSG"; fi
if cell IFADDREFUSE "$PROG" ship; then ok "IFADDREFUSE: --line-add into In-Flight Teammates refuses a free-text and a done status cell, names the value, file unchanged"; else bad "IFADDREFUSE: $CELL_MSG"; fi
if cell IFADDWRITE "$PROG" ship; then ok "IFADDWRITE: --line-add into In-Flight Teammates writes a member status row and a --- rule"; else bad "IFADDWRITE: $CELL_MSG"; fi
if cell IFADDDUPHDR "$PROG" ship; then ok "IFADDDUPHDR: --line-add of a second header beside the present one is refused, file unchanged"; else bad "IFADDDUPHDR: $CELL_MSG"; fi
if cell ESTIMATED "$PROG" ship; then ok "ESTIMATED: an --activity write of four ~HH:MMZ lines is exit 0, all four written, and exactly one WARN ESTIMATED names the estimated-now line (not the connector twin, the past one or the one inside the slack)"; else bad "ESTIMATED: $CELL_MSG"; fi
if cell ESTMIDNIGHT "$PROG" ship; then ok "ESTMIDNIGHT: at 23:58Z a bare ~00:15Z is read as the next day and warned 1020 s ahead, the line written"; else bad "ESTMIDNIGHT: $CELL_MSG"; fi
if cell BUDGET "$PROG" ship; then ok "BUDGET: over the ceiling and growing is exit 1 with the file byte-identical; a net shrink and a grow inside the grace band are written; --gate-passed writes the gate facts and current_step_file from its argument"; else bad "BUDGET: $CELL_MSG"; fi
if cell NOTJUDGED "$PROG" ship; then ok "NOTJUDGED: a write the conservation check could not judge goes through, with the check's own error and one NOT JUDGED line; a write refused later, and one the check did judge, print no such line"; else bad "NOTJUDGED: $CELL_MSG"; fi
if cell RELSNAP "$PROG" ship; then ok "RELSNAP: a relative --snapshot path under the root is checked too, and so is an absolute one through a symlink to the root"; else bad "RELSNAP: $CELL_MSG"; fi
if cell HISTNL "$PROG" ship; then ok "HISTNL: lines moved to a history file with no final newline start on their own line, and one that ends in a newline gains no blank line"; else bad "HISTNL: $CELL_MSG"; fi

# --- EQUIVALENCE: one command-line start per distinct CLI outcome (cells.decl), each held byte for byte (stdout, stderr, exit and
# the written snapshot) to the in-process answer on the same input. The world is seeded once at one path and copied back for the
# second run, so a path printed in a message is the same string in both answers.
EQ_PROG=""; EQ_ID=""; EQ_IN=""; EQ_LOCK=0; EQ_CWD=""; EQ_ARGS=()
eq_run() { # <ip|cl> <world> -> the subject's answer; stderr to $2.err.<mode>
  local mode="$1" p="$2"
  (
    cd "${EQ_CWD:-$p}" || exit 99
    export AI_DLC_PROJECT_ROOT="$p" HOME="$p/home" CLAUDE_PROJECT_DIR="$p"
    if [ "$EQ_LOCK" = 1 ]; then
      mkdir -p "$p/_bmad-output/.pipeline-snapshot.md.lock" && printf '%s\n' "$$" > "$p/_bmad-output/.pipeline-snapshot.md.lock/pid"
      export AI_DLC_SNAPSHOT_LOCK_TENTHS=1
    fi
    if [ "$mode" = ip ]; then
      printf '%s' "$EQ_IN" | bash "$EQ_PROG" ${EQ_ARGS[@]+"${EQ_ARGS[@]}"} 2>"$p.err.ip"
    else
      printf '%s' "$EQ_IN" | FXCELL="$EQ_ID" command bash "$EQ_PROG" ${EQ_ARGS[@]+"${EQ_ARGS[@]}"} 2>"$p.err.cl"
    fi
  )
}
# eq_norm: the subject names its candidate and payload temp files with its own pid, which is the fixture's in process and a
# child's on the command line; only that number is masked.
eq_norm() { sed -E 's/(candidate|payload)\.[0-9]+/\1.PID/g'; }
eq_check() { # <world> <wanted exit> <label>
  local p="$1" want="$2" lbl="$3" o1 r1 s1 o2 r2 s2
  rm -rf "$p.orig"; cp -R "$p" "$p.orig"
  o1="$(eq_run ip "$p" | eq_norm)"; r1=$?; s1="$(cksum < "$p/_bmad-output/pipeline-snapshot.md")"
  rm -rf "$p"; cp -R "$p.orig" "$p"
  o2="$(eq_run cl "$p" | eq_norm)"; r2=$?; s2="$(cksum < "$p/_bmad-output/pipeline-snapshot.md")"
  if [ "$r1" = "$want" ] && [ "$r2" = "$want" ] && [ "$o1" = "$o2" ] && [ "$(eq_norm < "$p.err.ip")" = "$(eq_norm < "$p.err.cl")" ] && [ "$s1" = "$s2" ] \
     && [ -n "$o1$(cat "$p.err.ip")" ]; then
    ok "EQUIVALENCE: $lbl -- the in-process answer is the command line's (exit $want, stdout, stderr, snapshot)"
  else
    bad "EQUIVALENCE: $lbl -- in-process rc=$r1 cli rc=$r2 (want $want), stdout $([ "$o1" = "$o2" ] && echo same || echo DIFFERS), stderr $([ "$(eq_norm < "$p.err.ip")" = "$(eq_norm < "$p.err.cl")" ] && echo same || echo DIFFERS), snapshot $([ "$s1" = "$s2" ] && echo same || echo DIFFERS)"
  fi
}
eq_snu() { # <id> <wanted exit> <label> <snapshot-update args...>
  local id="$1" want="$2" lbl="$3" p s; shift 3
  p="$WORK/eqv-$id"; s="$(seed "$p" 0)"; mkdir -p "$p/home"
  EQ_PROG="$PROG"; EQ_ID="$id"; EQ_IN=""; EQ_CWD=""; EQ_LOCK=0
  [ "$id" != cli-snu-lock ] || EQ_LOCK=1
  EQ_ARGS=(--snapshot "$s" "$@")
  eq_check "$p" "$want" "$lbl"
}
eq_snu cli-snu-ok 0 "snapshot-update.sh, a valid op" --activity "$T_OK equivalence"
eq_snu cli-snu-refuse 1 "snapshot-update.sh, a stamp two hours ahead" --activity "$T_FUT planned"
eq_snu cli-snu-ambig 2 "snapshot-update.sh, a target matching no line" --close-item "no-such-item"
eq_snu cli-snu-lock 3 "snapshot-update.sh, a lock held for the whole run" --activity "$T_OK blocked"
for _e in "cli-vab-ok:0" "cli-vab-refuse:1"; do
  p="$WORK/eqv-${_e%%:*}"; seed "$p" 0 >/dev/null; mkdir -p "$p/home"
  EQ_PROG="$VAL"; EQ_ID="${_e%%:*}"; EQ_IN=""; EQ_CWD=""; EQ_LOCK=0
  case "$EQ_ID" in
    cli-vab-ok) printf '# Pipeline Snapshot\n\n## Pipeline Position\n- current_step: x\n' > "$p/_bmad-output/pipeline-snapshot.md"
                EQ_ARGS=(--root "$p" --only pipeline-snapshot.md); _l="validate-artifact-budget.sh, a snapshot inside its budget" ;;
    *) EQ_ARGS=(--root "$p" --only pipeline-snapshot.md); _l="validate-artifact-budget.sh, the seeded snapshot it refuses" ;;
  esac
  eq_check "$p" "${_e##*:}" "$_l"
done
p="$WORK/eqv-cli-vmr-ok"; seed "$p" 0 >/dev/null; mkdir -p "$p/home"
EQ_PROG="$VMR"; EQ_ID=cli-vmr-ok; EQ_IN=""; EQ_CWD=""; EQ_LOCK=0; EQ_ARGS=(900)
eq_check "$p" 1 "validate-mandatory-rules.sh, a snapshot with no pipeline-position field"
p="$WORK/eqv-cli-cont-ok"; seed "$p" 0 >/dev/null; mkdir -p "$p/home"
EQ_PROG="$CONT_HOOK"; EQ_ID=cli-cont-ok; EQ_IN='{"session_id":"t","transcript_path":""}'; EQ_CWD=""; EQ_LOCK=0; EQ_ARGS=()
eq_check "$p" 0 "ai-dlc-continue.sh, an active pipeline's Stop"

# HELP: the bare --help against the refusal's own op list, unique names (`--set` has two usage lines), and one op whole.
hb="$(AI_DLC_PROJECT_ROOT="$p" snu_run "$PROG" --help 2>&1)"; hbrc=$?
hu="$(AI_DLC_PROJECT_ROOT="$p" snu_run "$PROG" --no-such-op 2>&1)"; hurc=$?
hc="$(AI_DLC_PROJECT_ROOT="$p" snu_run "$PROG" --help close-item 2>&1)"; hcrc=$?
hb_ops="$(sed -n 's/^  \(--[a-z-]*\) .*/\1/p' <<<"$hb" | sort -u)"
hu_ops="$(sed -n 's/^.*; the ops are: //p' <<<"$hu" | tr ' ' '\n' | grep -e '^--' | sort -u)"
hb_n="$(grep -c . <<<"$hb")" || hb_n=0
hc_x="$(awk '/^#   --close-item /{f=1;print;next} /^#   -/{f=0} f' "$PROG")"
if [ "$hbrc" = 0 ] && [ "$hurc" = 2 ] && [ "$hb_n" -lt 40 ] && [ "$(grep -c . <<<"$hu_ops")" -gt 10 ] && [ "$hb_ops" = "$hu_ops" ] \
   && grep -qF 'usage: snapshot-update.sh [--snapshot <path>] <op>' <<<"$hb" && [ "$(tail -1 <<<"$hb")" = "snapshot-update.sh --help <op> prints that op's usage lines whole." ]; then
  ok "HELP: a bare --help prints $hb_n lines: the call form, a line for each op the unknown-argument refusal lists, the pointer to --help <op>"
else bad "HELP: bare --help rc=$hbrc, $hb_n lines, ops [$(tr '\n' ' ' <<<"$hb_ops")] against the refusal's (rc=$hurc) [$(tr '\n' ' ' <<<"$hu_ops")]"; fi
if [ "$hcrc" = 0 ] && [ "$(grep -c . <<<"$hc")" = 2 ] && [ "$hc" = "$hc_x" ]; then ok "HELP: --help close-item prints its usage line and its continuation, as the header carries them"
else bad "HELP: --help close-item rc=$hcrc printed [$hc]"; fi

left="$(ls -a "$WORK"/*/_bmad-output 2>/dev/null)"
n_out="$(grep -c 'pipeline-snapshot\.md$' <<<"$left")" || n_out=0
if grep -q '\.candidate\.\|\.payload\.' <<<"$left"; then bad "LEFTOVER: a candidate or payload file survived a run"
elif [ "$n_out" -lt 10 ]; then bad "LEFTOVER: the listing saw $n_out snapshot(s), so it read no seeded project"
else ok "LEFTOVER: no candidate or payload file survives across $n_out seeded projects"; fi

report_end snapshot-update-stamps
