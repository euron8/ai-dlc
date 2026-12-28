#!/usr/bin/env bash
# reconcile-region: exempt — the pull DRIVER (BL-1190). It calls emit-report.sh to render the region and apply.sh to act on it; it renders no finding of its own.
#
# reconcile/pull.sh — runs the deterministic part of an engine-update pull and hands the model only
# real decisions. The update skill (SKILL.md) calls it; the model keeps the auto-push preflight, the
# self-update branch, push, PR, merge and re-invoke, and the update PR's merge (`gh pr merge` is
# never run here). The driver pushes nothing and merges nothing.
#
# Usage:
#   pull.sh resolve <consumer> [<ref>]
#   pull.sh gate    <dist> <base> <consumer> <theirs>
#   pull.sh dry-run <dist> <base> <consumer> <theirs>
#   pull.sh apply   [--carried-machinery-slice] <dist> <base> <consumer> <theirs>
#   pull.sh finish  [--carried-machinery-slice] <dist> <base> <consumer> <theirs>
#   pull.sh merge   <dist> <base> <consumer> <theirs> <override>
#   pull.sh register-drift <dist> <base> <consumer> <theirs> <core-rel-path>
#   pull.sh deliver [--whole <path>]... <dist> <base> <consumer> <theirs>
#   pull.sh record  <dist> <base> <consumer> <theirs> [-- <path>...]
#   pull.sh pr-body <consumer>
#   pull.sh cut-from <consumer> <branch>
#   pull.sh merge-approval <consumer>
#
# STDOUT, one item per line (every other line a subcommand prints is listed with it below):
#   RESOLVE dist=<path> base=<sha> theirs=<sha>        resolve, exit 0
#   EMPTY-RANGE base=<sha> theirs=<sha> <sentence>     resolve, exit 0, in place of RESOLVE: the range delivers
#                                                     nothing to this consumer (pl_range_empty) and the stamp is
#                                                     unchanged. TERMINAL: no later subcommand is run.
#   GATE <OK|DEFER|UNDECIDED>                         gate, then its SAFE-STOP, CARRY, UNDECIDED and DEFER rows verbatim
#   PULL run=<dir> key=<12> renders=<n>               dry-run and apply, after the render; an empty key
#                                                     means no store was kept and every detector runs fresh
#   PULL seed: reused <n> detector call(s)            apply: a refused round's store answered <n> calls
#   REPORTS THAT NEED NO ACTION (the pull is as correct with them as without):
#   NOTE store-not-kept <why>                         dry-run and apply: later detector calls run fresh
#   NOTE seed-rejected <why>                          apply: the refused round's store answered nothing
#   NOTE store-not-saved <why>                        apply, refused on HARD rows: the next round renders fresh
#   TIMING <path>                                     apply, before the render: the file that gets one
#                                                     `<phase><TAB><program><TAB><seconds><TAB><ran|reused|seeded>` row
#                                                     as each detector and each phase ends
#   REFUSED <what> rc=<n>                             a step that refused (exit 2); for a detector named in
#                                                     the region's DETECTOR-REFUSED line it is a report only,
#                                                     and the union gate decides on that line as it always has
#   ASK <kind> <path> <digest> <one-line question>    an ASK family (reconcile/ask-families.tsv) only
#   DECIDE <kind> <path> <verdict>                    a MODEL or SCRIPT decision row
#   WORK classify <core path>                         a CLASSIFY file the classify agent must take
#   HARD <row>                                        a HARD-* blocker row the model resolves (SKILL.md step 7)
#   apply also prints `WORKLIST pre-gate-repair <path>:<line> <header>` rows (report-only; a statusless or
#   out-of-vocabulary escalation entry) and/or `SKIP pre-gate-repair <reason>` lines; finish also writes `ASK-UNANSWERED<TAB>family<TAB>path<TAB>digest` on stderr.
#   finish prints `DECIDE <kind> <path> withheld` for a finish check that withholds the stamp (exit 3) and
#   `DECIDE <kind> <path> advisory` for a row apply.sh printed after the stamp, which never sets the exit.
#   apply's last line, when apply.sh deferred the stamp (it never stamps under the driver), is
#   `NEXT pull.sh finish [--carried-machinery-slice] <dist> <base> <consumer> <theirs>`: the step that
#   writes the stamp, with the same <base>; it is not a decision and nothing is pending on it.
#   apply, on a retry of the same theirs off an `ai-dlc-update/*` branch after an apply.sh ran since
#   the snapshot, and deliver: one
#   `NOTE pull-writes-moved <path> recorded <blob> now <blob>` per path the pull wrote whose content
#   moved since its last driver step, then `REFUSED apply-pull-writes-moved rc=2` or
#   `REFUSED deliver-pull-writes-moved rc=2`; with no record of the pull's writes for this theirs,
#   one `NOTE pull-writes-unrecorded ...` line and no refusal. record, on a finished pull (no in-flight
#   marker) whose record names this theirs: `NOTE pull-writes-recorded <n> <theirs>`, exit 0; otherwise
#   `REFUSED record-pull-unfinished rc=2` or `REFUSED record-no-record rc=2`. record re-records only the
#   paths after `--`: a recorded path whose content moved and that is not named prints
#   `NOTE pull-writes-moved <path> recorded <blob> now <blob>`, then `REFUSED record-path-unnamed rc=2`;
#   deliver discloses each re-recorded path as `NOTE pull-writes-rerecorded <path> ...` in the commit and the PR body. apply, about to snapshot a new theirs
#   while another theirs's pull, not yet delivered, still has uncommitted writes: one `NOTE pull-writes-unfinished <path>
#   theirs <sha>` per path, then `REFUSED apply-pull-unfinished rc=2`.
#   deliver, before any write: `REFUSED deliver-gh-pr-lookup rc=2` (the open-PR lookup failed) or
#   `REFUSED deliver-gh-pr-multiple rc=2` (more than one open PR for the branch).
#   dry-run and apply, before any write: `REFUSED dry-run-already-applied rc=2` or
#   `REFUSED apply-already-applied rc=2` when the stamp's `commit:` is <theirs>; otherwise
#   `REFUSED dry-run-base-stale rc=2` or `REFUSED apply-base-stale rc=2` when it is not <base>.
#   apply's first line is `APPLY-STARTED pid=<n>`, before the stamp gate and the render. apply, finish, merge, deliver and record hold
#   `<git-dir>/ai-dlc-pull/driver.lock` until exit: a second one while the recorded pid is alive prints
#   `REFUSED apply-running pid=<n> lock=<dir> rc=2` (exit 2, nothing written); a lock whose pid is dead, or alive with another
#   start time than the lock recorded (a reused pid), is taken over.
#   deliver renders one decisions row per layer-adjudication register line this pull's `layer-drift.sh --list-adjudications`
#   keys, before its selection; a model-appended row with an equal digest is dropped.
#   deliver also prints `DECIDE push-red <log>` (exit 3), `ASK base-confirm <branch> - <question>`
#   (exit 3), one `DECIDE <status> <block> drain` per push-drain.sh row, and `DECIDE pr <url> opened` (`updated` when an open PR for the branch was edited), `DECIDE pr-failed <log>` (exit 3: the branch is pushed, the gh edit or create failed);
#   with no dirty snapshot for this theirs, one `NOTE deliver-no-snapshot ...` line. A file dirty at
#   the snapshot whose pull change cannot be separated from the operator's edit: one
#   `NOTE deliver-dirty-overlap <path> overlap|unrecorded` per path, then
#   `REFUSED deliver-dirty-overlap rc=2`, before any write. Staging the file does not lift it; only
#   `--whole <path>` (one per path) commits such a path whole, as the worktree holds it, with
#   `NOTE deliver-dirty-whole <path> ...` in the commit message and the PR body. A file this pull asked about that
#   is dirty and of which nothing is committed: one `NOTE deliver-asked-uncommitted <path> ...` in both, no refusal.
#   Beside an ASK row whose answer cited a short digest: `NOTE ask-short-cite <path> ... <digest>`.
#   register-drift runs `register-drift.sh <dist> <base> <consumer> <core-rel-path> --apply` (the
#   HARD-UNREGISTERED-CORE-DRIFT remedy) and relays its stdout, stderr and exit verbatim; on exit 0 the paths
#   its REGISTERED, EXTENSION and `core reverted:` lines name join the hard-remedies record (THE RUN, below).
#   cut-from prints the branch <branch> was cut from (SKILL.md step 1's reflog derivation), or nothing
#   when no reflog line matches, exit 0; exit 2 on usage; git's own exit (128) when <consumer> is no repository.
#   merge-approval prints exactly one line and writes nothing (pl_merge_approval):
#   MERGE-PREAPPROVED form=<standing|pull> source=<entry heading>   exit 0: the operator pre-approved this update PR's merge
#   MERGE-NOT-PREAPPROVED <reason>                    exit 1: every other answer, a missing input included
# Exit: 0 done; 2 refused (usage too); 3 pending: an ASK row awaits an operator answer, or a HARD row
# must be resolved before anything is written, or (finish) a WORKLIST row withholds the stamp (an
# advisory row does not). merge-approval alone uses 1: not pre-approved.
#
# THE RUN: `<consumer git-dir>/ai-dlc-pull/run-<utc>-<pid>/` (`run-<utc>-<pid>.<n>`, n from 2, when that name is
# taken: pl_setup) holds `raw/` (emit-report.sh --keep-raw),
# `region`, `decisions.tsv` and the subjects' own logs. `<git-dir>/ai-dlc-pull/pull-writes` records
# the pull's own writes (pl_writes_record). `<git-dir>/ai-dlc-pull/asks.tsv` is the pull's
# ask ledger (conflict hunks, classify blocks tagged conflict or blend, gated deletions), read by apply.sh's
# CONFLICT GUARD: `family<TAB>path<TAB>digest<TAB>state<TAB>theirs`, column 5 the commit the row was raised for
# (an engine that predates it wrote four columns); pl_ledger_epoch scopes it to one pull.
# `<git-dir>/ai-dlc-pull/hard-remedies` names the files a HARD row's remedy may write
# (pl_hr_add). Decision rows are copied to the tracked `_bmad-output/ai-dlc-update/pull-decisions.tsv` only
# after the last detector-reuse site, so writing them never moves the fingerprint F.
#
# Detectors run ONCE per `apply`: one render with --keep-raw, then the union gate and apply.sh's three
# pre-write calls answer from that store while F (reconcile/pull-key.sh) is unchanged.
pl_main() { set -uo pipefail

case "${BASH_SOURCE[0]}" in */*) R="${BASH_SOURCE[0]%/*}" ;; *) R=. ;; esac
R="$(cd "$R" && pwd)"
. "$R/pull-key.sh" || { echo "REFUSED pull-key rc=2"; exit 2; }
ASKS="$R/ask-families.tsv"
TAB="$(printf '\t')"
REPORT_REL="_bmad-output/ai-dlc-update/reconcile-report.md"
DECISIONS_REL="$PK_DECISIONS_REL"
REQUESTS_REL="_bmad-output/operator-requests-history.md"
HIST_REL="_bmad-output/operator-answers-history.md"
BMAD_DIGEST_REL="_bmad-output/ai-dlc-update/bmad-manifest-digest"

usage() { sed -n '/^# Usage:/,/^# STDOUT/p' "$R/pull.sh" | sed '$d' >&2; exit 2; }
refuse() { echo "REFUSED $1 rc=$2"; exit 2; }
# ra_recorded, the union gate's answer reader, is apply.sh's; it is loaded from there, never copied.
eval "$(awk '/^ra_recorded\(\) \{/,/^\}/' "$R/apply.sh" 2>/dev/null)"
command -v ra_recorded >/dev/null 2>&1 || refuse "ra_recorded-unloadable" 2
# ra_row_at, which says at what path a row of the ask ledger is judged, is loaded the same way.
eval "$(awk '/^ra_row_at\(\) \{/,/^\}/' "$R/apply.sh" 2>/dev/null)"
command -v ra_row_at >/dev/null 2>&1 || {
  echo "pull: $R/apply.sh has no function ra_row_at: it is of an older release than this pull.sh, or is the project's edited copy. Merge this release's apply.sh into it, then run this command again." >&2
  refuse "ra_row_at-unloadable" 2; }
# ra_short_cited, the short-digest diagnostic beside it, is loaded the same way.
eval "$(awk '/^ra_short_cited\(\) \{/,/^\}/' "$R/apply.sh" 2>/dev/null)"
command -v ra_short_cited >/dev/null 2>&1 || refuse "ra_short_cited-unloadable" 2

# question_of <family> [path] -- the family's question (ask-families.tsv column 4), then, given the row's
# path, the locator of the row's premise, so the printed ask passes ai-dlc-ask-shape.sh's premise arm: the
# first conflict marker line of the consumer file the row names; else the row's line in the reconcile
# report (the first line naming the path); else line 1 of the consumer file; else line 1 of the report.
# The path is tried as written, then through map_consumer as given and under `core/`.
question_of() {
  local q c l="" n
  q="$(awk -F'\t' -v f="$1" '!/^#/ && $1 == f {print $4; exit}' "$ASKS" 2>/dev/null)"
  [ -n "${2:-}" ] || { printf '%s\n' "$q"; return 0; }
  for c in "$2" "$(map_consumer "$2")" "$(map_consumer "core/$2")"; do
    [ -n "$c" ] && [ -f "$CONSUMER/$c" ] && break
    c=""
  done
  if [ -n "$c" ]; then
    n="$(grep -n -m1 '^<<<<<<< ' "$CONSUMER/$c" 2>/dev/null | cut -d: -f1)"
    [ -n "$n" ] && l="$c:$n"
  fi
  if [ -z "$l" ] && [ -f "$CONSUMER/$REPORT_REL" ]; then
    n="$(grep -n -m1 -F -- "$2" "$CONSUMER/$REPORT_REL" 2>/dev/null | cut -d: -f1)"
    [ -n "$n" ] && l="$REPORT_REL:$n"
  fi
  [ -n "$l" ] || { [ -n "$c" ] && l="$c:1"; }
  [ -n "$l" ] || l="$REPORT_REL:1"
  printf '%s (premise: %s)\n' "$q" "$l"
}
gitdir_of() { git -C "$1" rev-parse --absolute-git-dir 2>/dev/null; }
# pl_short_note <path> <digest> -- beside a re-asked ASK row: the answer the history holds cites a
# short digest, so it did not count (ra_recorded is unchanged).
pl_short_note() {
  ra_short_cited "$CONSUMER/$HIST_REL" "$2" || return 0
  echo "NOTE ask-short-cite $1 the answer is recorded but its question cited a short digest; re-ask quoting the full 64-hex digest $2"
}
# pl_artifact_add <git-dir> <theirs sha> <consumer-relative path> -- the pull's artifacts record,
# `<git-dir>/ai-dlc-pull/pull-artifacts`: a header keyed on theirs (another theirs replaces the
# record), then one path per line that this pull wrote outside the dirty snapshot's reach. deliver
# always stages them. reconcile/self-update-push.sh appends its own record the same way.
pl_artifact_add() {
  local f="$1/ai-dlc-pull/pull-artifacts"
  mkdir -p "$1/ai-dlc-pull" || return 1
  if [ ! -f "$f" ] || [ "$(sed -n 1p "$f")" != "ai-dlc-pull-artifacts 1 $2" ]; then
    printf 'ai-dlc-pull-artifacts 1 %s\n' "$2" > "$f" || return 1
  fi
  grep -qxF -- "$3" "$f" || printf '%s\n' "$3" >> "$f"
}

# --- resolve ------------------------------------------------------------------------------------
# pl_range_empty <dist> <base> <theirs> <consumer> <skill_commit or empty> -- 0 when base..theirs delivers nothing
# to this consumer and this consumer owes nothing from an earlier pull. Any other answer, and any condition that
# cannot be decided, is 1: resolve then prints RESOLVE and the pull runs as it always has. A subshell: the functions
# it loads and the names they read stay inside it. Cheapest condition first.
pl_range_empty() (
  dist="$1"; BASE="$2"; THEIRS="$3"; c="$4"; sk="$5"; DIST="$dist"; SELF="$R"; last=""
  set -f; nl="$(printf '\n_')"; IFS="${nl%_}"
  # No path under templates/, nor under core/ outside a fixture that is `.dist-only` at theirs.
  files="$(git -C "$dist" -c core.quotePath=false diff --no-renames --name-only "$BASE" "$THEIRS" 2>/dev/null)" || exit 1
  for p in $files; do
    case "$p" in
      core/fixtures/*/*)
        p="${p#core/fixtures/}"; p="${p%%/*}"
        [ "$p" != "$last" ] || continue
        git -C "$dist" cat-file -e "${THEIRS}:core/fixtures/$p/.dist-only" 2>/dev/null || exit 1
        last="$p" ;;
      core/*|templates/*) exit 1 ;;
    esac
  done
  # The checkout is on a branch, and not on one an unfinished pull left.
  br="$(git -C "$c" symbolic-ref -q --short HEAD 2>/dev/null)" || exit 1
  case "$br" in ''|ai-dlc-update/*) exit 1 ;; esac
  # No apply in flight, and no pull whose writes are recorded and not delivered.
  [ ! -e "$c/$PK_MARKER_REL" ] && [ ! -L "$c/$PK_MARKER_REL" ] || exit 1
  GD="$(gitdir_of "$c")" && [ -n "$GD" ] || exit 1
  f="$(pl_writes_file)"
  if [ -e "$f" ]; then
    h="$(sed -n '1s/^ai-dlc-pull-writes 1 //p' "$f" 2>/dev/null)"
    [ -n "$h" ] && [ "$(cat "$f.delivered" 2>/dev/null)" = "$h" ] || exit 1
  fi
  # No machinery slice an earlier pull deferred: every machinery path (preclassify.sh's machinery_paths) reads
  # the same at the stamp's skill_commit and at theirs.
  # A stamp with no skill_commit line never split: its machinery is at its commit. A line with no value is unknown.
  if [ -z "$sk" ]; then
    grep -q '^skill_commit:' "$c/.claude/.ai-dlc-version" 2>/dev/null; [ "$?" -eq 1 ] || exit 1
    sk="$BASE"
  fi
  sk="$(git -C "$dist" rev-parse -q --verify "${sk}^{commit}" 2>/dev/null)" || exit 1
  mp="$(awk '/^machinery_paths\(\) \{/,/^\}/' "$R/preclassify.sh" 2>/dev/null)" || exit 1
  q0='"$0"'; q1='"$R/preclassify.sh"'
  eval "${mp/"$q0"/$q1}"
  command -v machinery_paths >/dev/null 2>&1 || exit 1
  # The list is split on blanks inside machinery_paths, so it runs under the default IFS.
  mp="$(IFS="$(printf ' \t')$IFS"; BASE="$sk"; machinery_paths)" && [ -n "$mp" ] || exit 1
  GIT_LITERAL_PATHSPECS=1 git -C "$dist" diff --quiet --no-renames "$sk" "$THEIRS" -- $mp 2>/dev/null || exit 1
  # apply.sh's place-arm has nothing to place and no old-path copy to remove: its own list and test, loaded, never copied.
  eval "$(awk '/^manifest_dests\(\) \{/,/^\}/' "$R/apply.sh" 2>/dev/null)"
  eval "$(awk '/^script_shipped\(\) \{/,/^\}/' "$R/apply.sh" 2>/dev/null)"
  command -v manifest_dests >/dev/null 2>&1 && command -v script_shipped >/dev/null 2>&1 || exit 1
  dests="$(manifest_dests)" && [ -n "$dests" ] || exit 1
  for p in $dests; do
    [ -f "$c/$p" ] || exit 1
    # The old layout was flat: scripts/<dir>/<file> is the consumer's own, never an old copy.
    case "${p#scripts/ai-dlc/}" in */*) continue ;; esac
    # A file there that no release shipped is the consumer's own too: apply.sh keeps it, so nothing is owed for it.
    old="$c/scripts/${p#scripts/ai-dlc/}"
    [ -f "$old" ] && [ ! -L "$old" ] || continue
    script_shipped "$old" "${p#scripts/ai-dlc/}"; [ "$?" -eq 1 ] || exit 1
  done
  # The classifier agrees: any row but DIST-ONLY-SKIP is work, or the consumer's own state. Its --templates mode is
  # not asked: every path in template-sites.md is under templates/, and a change there already ended the test above.
  rows="$(bash "$R/preclassify.sh" "$dist" "$BASE" "$THEIRS" "$c" 2>/dev/null)" || exit 1
  printf '%s\n' "$rows" | awk -F'\t' 'NF && $4 != "DIST-ONLY-SKIP" { bad = 1 } END { exit bad }' || exit 1
)
pl_resolve() {
  local c="${1:-}" ref="${2:-}" st base up sk out dist theirs head
  [ -n "$c" ] && [ -d "$c" ] || usage
  st="$c/.claude/.ai-dlc-version"
  [ -f "$st" ] || refuse "resolve stamp-absent" 2
  base="$(sed -n 's/^commit:[[:space:]]*\([^[:space:]]*\).*/\1/p' "$st" | head -1)"
  [ -n "$base" ] || base="$(head -1 "$st" | awk '{print $NF}')"
  up="$(sed -n 's/^upstream:[[:space:]]*\([^[:space:]]*\).*/\1/p' "$st" | head -1)"
  sk="$(sed -n 's/^skill_commit:[[:space:]]*\([^[:space:]]*\).*/\1/p' "$st" | head -1)"
  [ -n "$up" ] || { echo "ASK upstream-url .claude/.ai-dlc-version - The stamp records no upstream: which URL or local path should the distribution be cloned from? (premise: .claude/.ai-dlc-version:1)"; exit 3; }
  [ -n "$base" ] || refuse "resolve stamp-commit" 2
  if [ -n "$ref" ]; then
    out="$(bash "$R/dist-clone.sh" --theirs "$ref" "$c" "$up" "$base" ${sk:+"$sk"})" || refuse "resolve dist-clone" "$?"
  else
    out="$(bash "$R/dist-clone.sh" "$c" "$up" "$base" ${sk:+"$sk"})" || refuse "resolve dist-clone" "$?"
  fi
  dist="$(printf '%s\n' "$out" | sed -n 1p)"
  theirs="$(printf '%s\n' "$out" | sed -n 's/^theirs //p' | head -1)"
  [ -n "$dist" ] && [ -n "$theirs" ] || refuse "resolve dist-clone-output" 2
  # The four ref checks (SKILL.md step 1): resolves in the dist; base is an ancestor; reachable from
  # the dist's default branch; not equal to base.
  theirs="$(git -C "$dist" rev-parse -q --verify "${theirs}^{commit}" 2>/dev/null)" || refuse "resolve ref-resolves-in-dist" 2
  base="$(git -C "$dist" rev-parse -q --verify "${base}^{commit}" 2>/dev/null)" || refuse "resolve base-resolves-in-dist" 2
  git -C "$dist" merge-base --is-ancestor "$base" "$theirs" 2>/dev/null || refuse "resolve base-is-ancestor" 2
  head="$(git -C "$dist" rev-parse -q --verify HEAD 2>/dev/null)" || refuse "resolve default-branch" 2
  git -C "$dist" merge-base --is-ancestor "$theirs" "$head" 2>/dev/null || refuse "resolve reachable-from-default-branch" 2
  [ "$theirs" != "$base" ] || refuse "resolve not-equal-to-base" 2
  if pl_range_empty "$dist" "$base" "$theirs" "$c" "$sk"; then
    echo "EMPTY-RANGE base=$base theirs=$theirs nothing in this range reaches this consumer; the stamp is unchanged and this pull ends here"
    exit 0
  fi
  echo "RESOLVE dist=$dist base=$base theirs=$theirs"
  exit 0
}

# --- gate ---------------------------------------------------------------------------------------
# self-update-gate.sh takes <dist> <base> <theirs> <consumer> and exits 0 always; the verdict is its
# rows': any DEFER wins, else any UNDECIDED, else OK.
pl_gate() {
  local out v=OK gd th f before=" " rd="_bmad-output/ai-dlc-update"
  for f in "$3/$rd"/self-update-gate-*.md; do [ -e "$f" ] && before="$before${f##*/} "; done
  out="$(bash "$R/self-update-gate.sh" "$1" "$2" "$4" "$3")" || refuse "self-update-gate" "$?"
  # The gate record this run wrote joins the pull's artifacts record; an older one does not.
  gd="$(gitdir_of "$3")" || gd=""
  th="$(git -C "$1" rev-parse -q --verify "${4}^{commit}" 2>/dev/null)" || th="$4"
  if [ -n "$gd" ]; then
    for f in "$3/$rd"/self-update-gate-*.md; do
      [ -e "$f" ] || continue
      case "$before" in *" ${f##*/} "*) continue ;; esac
      pl_artifact_add "$gd" "$th" "$rd/${f##*/}" || echo "pull: the gate record $rd/${f##*/} could not join the pull's artifacts record; deliver stages it only if it was absent when apply began" >&2
    done
  fi
  case "$out" in *"SELF-UPDATE-UNDECIDED"*) v=UNDECIDED ;; esac
  case "$out" in *"SELF-UPDATE-DEFER"*) v=DEFER ;; esac
  case "$out" in *"SELF-UPDATE-OK"*|*"SELF-UPDATE-DEFER"*|*"SELF-UPDATE-UNDECIDED"*) ;; *) v=UNDECIDED ;; esac
  echo "GATE $v"
  printf '%s\n' "$out" | awk -F'\t' '$1 == "SELF-UPDATE-SAFE-STOP" || $1 == "SELF-UPDATE-CARRY" || $1 == "SELF-UPDATE-UNDECIDED" || $1 == "SELF-UPDATE-DEFER"'
  exit 0
}

# --- the render ---------------------------------------------------------------------------------
# pl_render: one emit-report.sh render with --keep-raw into the run dir; the region is written into
# the report; RENDERS counts it. A render that refused, or whose store was not kept, is never reused.
RENDERS=0
PL_SEED=""
# pl_refused_persist: a refused round (exit 3 on HARD rows) keeps its store at `<git-dir>/ai-dlc-pull/refused-raw/`
# with the partial fingerprint (pull-key.sh: F without the register and the decisions file) as FP, so the next
# apply's render answers every detector but layer-drift from it while only those two files moved. Kept only while
# the tree still carries the F the store was rendered at. pl_apply deletes it after an apply that is not refused.
# Status 1 with the reason in PL_WHY when it could not be saved; the next round then renders fresh.
PL_WHY=""
pl_refused_persist() {
  local d="$GD/ai-dlc-pull/refused-raw" fp
  PL_WHY="the render kept no store"
  [ -d "$RUN/raw" ] || return 1
  PL_WHY="the fingerprint moved after the render"
  pk_reuse_ok "$RUN/raw" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" || return 1
  fp="$(pk_partial_fingerprint "$DIST" "$BASE" "$CONSUMER" "$THEIRS")"
  PL_WHY="partial fingerprint ${fp#pull-key-partial }"
  case "$fp" in "pull-key-partial 1 "*) ;; *) return 1 ;; esac
  PL_WHY="the store could not be copied to $d"
  rm -rf "$d.new" && cp -R "$RUN/raw" "$d.new" && printf '%s\n' "$fp" > "$d.new/FP" && rm -rf "$d" && mv "$d.new" "$d"
}
# pl_timing_open: `$RUN/timing.tsv`, exported for pull-key.sh's pk_timing in every program this run starts. A file
# that cannot be made leaves the variable unset, and every site then writes no row.
pl_timing_open() {
  unset AI_DLC_PULL_TIMING AI_DLC_PULL_PHASE
  { : > "$RUN/timing.tsv"; } 2>/dev/null || return 1
  export AI_DLC_PULL_TIMING="$RUN/timing.tsv"
}
# pl_phase <name>: the phase every row until the next one carries. pl_phase_row <program>: that phase's own row.
PL_T0=0
pl_phase() { export AI_DLC_PULL_PHASE="$1"; PL_T0="$SECONDS"; }
pl_phase_row() { pk_timing "$1" "$PL_T0" ran; }
pl_render() {
  local kept rc
  pl_phase render
  bash "$R/emit-report.sh" --keep-raw "$RUN/raw" ${PL_SEED:+--seed "$PL_SEED"} "$DIST" "$BASE" "$CONSUMER" "$THEIRS" > "$RUN/region" 2> "$RUN/render.err"
  rc=$?
  pl_phase_row emit-report.sh
  RENDERS=$((RENDERS + 1))
  [ "$rc" -eq 0 ] || refuse "emit-report" "$rc"
  pl_write_region || refuse "report-write" 2
  echo "PULL run=$RUN key=$(sed -n 's/^pull-key 1 \(............\).*/\1/p' "$RUN/raw/F" 2>/dev/null || true) renders=$RENDERS"
  # A detector that refused is reported, and the region carries its DETECTOR-REFUSED line exactly as
  # a plain render does (the gate decides on it as it always has). Its store is not kept, so the
  # PULL line's key is empty and every later detector call in this invocation runs fresh.
  sed -n 's/^DETECTOR-REFUSED  \([^ ]*\)\(.*exited \([^ ]*\)\)\{0,1\}.*/REFUSED \1 rc=\3/p' "$RUN/region"
  sed -n -e 's/^emit-report: seed: reused /PULL seed: reused /p' -e 's/^emit-report: seed: rejected (\(.*\))$/NOTE seed-rejected \1/p' \
    -e 's/^emit-report: keep-raw: not kept (\(.*\))$/NOTE store-not-kept \1/p' "$RUN/render.err"
  kept="$(grep -c '^emit-report: keep-raw: kept ' "$RUN/render.err")" || kept=0
  REUSED=0; [ "$kept" = 1 ] && REUSED=1
}
# pl_report_pair <report>: `<base> <theirs>` as typed on the first line inside the report's
# reconcile-mechanical region that is emit-report.sh's `_base_ `<b>` → _theirs_ `<t>`.` line; nothing
# when there is no region or no such line.
pl_report_pair() {
  awk '
    /BEGIN GENERATED: reconcile-mechanical/ { reg = 1; next }
    /END GENERATED: reconcile-mechanical/ { if (reg) exit }
    reg && /^_base_ `[^` ]+` → _theirs_ `[^` ]+`\.$/ {
      b = $0; sub(/^_base_ `/, "", b); t = b; sub(/`.*$/, "", b)
      sub(/^[^`]*` → _theirs_ `/, "", t); sub(/`\.$/, "", t)
      print b " " t; exit }' "$1"
}
# pl_commit_of <rev>: the commit <rev> names in DIST, 40 hex; nothing when it does not resolve.
pl_commit_of() { git -C "$DIST" rev-parse -q --verify "${1}^{commit}" 2>/dev/null; }
# pl_write_region: the region replaces the report's region in place while the report describes this
# pull (its region's resolved base/theirs pair is this run's); a report describing another pull, or no
# identifiable one, is set aside at $RUN/report.previous.md and restarted under a header naming this
# pull (NOTE report-restarted); no report starts one.
pl_write_region() {
  local rep="$CONSUMER/$REPORT_REL" tmp old ob ot nb nt was="<unidentified>" restart=0
  mkdir -p "${rep%/*}" || return 1
  tmp="$rep.pull.$$"
  if [ -f "$rep" ]; then
    restart=1
    nb="$(pl_commit_of "$BASE")" || nb=""
    nt="$(pl_commit_of "$THEIRS")" || nt=""
    old="$(pl_report_pair "$rep")" || old=""
    if [ -n "$old" ]; then
      ob="$(pl_commit_of "${old%% *}")" || ob=""
      ot="$(pl_commit_of "${old#* }")" || ot=""
      if [ -n "$ob" ] && [ -n "$ot" ]; then
        was="$(printf '%.12s..%.12s' "$ob" "$ot")"
        [ -n "$nb" ] && [ -n "$nt" ] && [ "$ob" = "$nb" ] && [ "$ot" = "$nt" ] && restart=0
      fi
    fi
  fi
  if [ "$restart" = 1 ]; then
    cp "$rep" "$RUN/report.previous.md" || return 1
    { printf '# reconcile report — %.12s..%.12s\n\n' "${nb:-$BASE}" "${nt:-$THEIRS}"; cat "$RUN/region"; } > "$tmp" || { rm -f "$tmp"; return 1; }
    mv -f "$tmp" "$rep" || return 1
    printf 'NOTE report-restarted %s -> %.12s..%.12s: the report'"'"'s prose described another pull; it was set aside at %s/report.previous.md\n' \
      "$was" "${nb:-$BASE}" "${nt:-$THEIRS}" "$RUN"
    # The PR body's copy: `<git-dir>/ai-dlc-pull/report-restarted`, header `ai-dlc-report-restarted 1
    # <theirs>`, one tab-form NOTE row per restart (appended under that exact header, replaced under any
    # other: another theirs, or the ` delivered` mark deliver adds once it commits); pl_note_rows reads it
    # while its theirs is the dirty snapshot's; a delivered retry drops it while it is still marked.
    local rr="$GD/ai-dlc-pull/report-restarted" rh
    rh="ai-dlc-report-restarted 1 $(pl_theirs_sha)"
    [ -f "$rr" ] && [ "$(sed -n 1p "$rr")" = "$rh" ] || printf '%s\n' "$rh" > "$rr" \
      || echo "pull: $rr could not be written; the PR body will not carry this report-restarted row" >&2
    printf 'NOTE\treport-restarted\t%s/report.previous.md\t%s -> %.12s..%.12s\n' "ai-dlc-pull/${RUN##*/}" "$was" "${nb:-$BASE}" "${nt:-$THEIRS}" >> "$rr" 2>/dev/null \
      || echo "pull: $rr could not be written; the PR body will not carry this report-restarted row" >&2
    return 0
  elif [ -f "$rep" ]; then
    awk -v rf="$RUN/region" '
      /BEGIN GENERATED: reconcile-mechanical/ { while ((getline l < rf) > 0) print l; skip = 1; next }
      skip && /END GENERATED: reconcile-mechanical/ { skip = 0; next }
      !skip { print }' "$rep" > "$tmp" || { rm -f "$tmp"; return 1; }
  else
    { printf '# reconcile report\n\n'; cat "$RUN/region"; } > "$tmp" || { rm -f "$tmp"; return 1; }
  fi
  mv -f "$tmp" "$rep"
}

# --- asks ---------------------------------------------------------------------------------------
# pl_classify_ledger: classify blocks in the report (outside the region) tagged `bucket: conflict` or
# `confirmation_kind: blend` join the ask ledger, first-wins per digest, with the consumer file's blob
# as the state the CONFLICT GUARD compares; `confirmation_kind: judgment` blocks are DECIDE rows.
# The core-to-consumer map is preclassify.sh's map_consumer(), loaded from there as apply.sh loads it.
eval "$(awk '/^map_consumer\(\) \{/,/^\}/' "$R/preclassify.sh" 2>/dev/null)"
command -v map_consumer >/dev/null 2>&1 || refuse "map_consumer-unloadable" 2
pl_consumer_of() { map_consumer "$1"; }
pl_classify_ledger() {
  local rep="$CONSUMER/$REPORT_REL" file id kind cp d blob th
  [ -f "$rep" ] || return 0
  awk '
    /BEGIN GENERATED: reconcile-mechanical/ { reg = 1 } /END GENERATED: reconcile-mechanical/ { reg = 0; next } reg { next }
    /^FILE: / { file = $2; id = ""; next }
    /^[[:space:]]*- id: / { id = $0; sub(/^[[:space:]]*- id: /, "", id); next }
    /^[[:space:]]*bucket: conflict/ && file != "" { print "classify-conflict\t" file "\t" id }
    /^[[:space:]]*confirmation_kind: blend/ && file != "" { print "blend\t" file "\t" id }
    /^[[:space:]]*confirmation_kind: judgment/ && file != "" { print "judgment\t" file "\t" id }' "$rep" \
    > "$RUN/classify-blocks" || refuse "classify-blocks" 2
  [ -s "$RUN/classify-blocks" ] || return 0
  th="$(pl_theirs_sha)"
  while IFS="$TAB" read -r kind file id; do
      [ -n "$file" ] || continue
      cp="$(pl_consumer_of "$file")"; [ -n "$cp" ] || cp="$file"
      if [ "$kind" = judgment ]; then
        echo "DECIDE judgment $cp model"
        printf '%s\t%s\t%s\t%s\t%s\t%s\n' judgment "$cp" "-" model decided "classify block ${id} (confirmation_kind: judgment)" >> "$RUN/decisions.tsv"
        continue
      fi
      # The state is the consumer's COMMITTED blob (pk_ask_ctx): pre-merge whenever this runs, since a
      # pull's writes stay uncommitted until deliver.
      d="$( { printf 'classify\t%s\t%s\t%s\n' "$file" "$id" "$kind"; pk_ask_ctx "$DIST" "$THEIRS" "$CONSUMER" "$cp"; } | pk_sha256)" || continue
      grep -q "${TAB}${d}${TAB}" "$LEDGER" 2>/dev/null && continue
      blob="$(git -C "$CONSUMER" rev-parse -q --verify "HEAD:$cp" 2>/dev/null)" || blob=MISSING
      printf '%s\t%s\t%s\t%s\t%s\n' "$kind" "$cp" "$d" "$blob" "$th" >> "$LEDGER"
  done < "$RUN/classify-blocks"
}
# pl_ask_name <family> <path> -- the name a question prints: core's, also where the ledger's row holds the place in the project.
pl_ask_name() {
  case "$1:$2" in
    delete-consumer-modified:tests/fixtures/*)     printf '%s\n' "fixtures/${2#tests/fixtures/}" ;;
    delete-consumer-modified:.github/workflows/*)  printf '%s\n' "ci-templates/${2#.github/workflows/}" ;;
    delete-consumer-modified:.githooks/*)          printf '%s\n' "git-hooks/${2#.githooks/}" ;;
    *)                                             printf '%s\n' "$2" ;;
  esac
}
# pl_print_asks: every ASK row still unanswered -- region rows in ASK families, and ledger rows. Sets ASK_N.
ASK_N=0
pl_print_asks() {
  local f p d row st q hist="$CONSUMER/$HIST_REL" stg
  stg="$RUN/asks.region"
  pk_region_asks "$RUN/region" "$ASKS" "$DIST" "$THEIRS" "$CONSUMER" > "$stg" || refuse "ask-families" 2
  while IFS="$TAB" read -r f p d row; do
    [ -n "$d" ] || continue
    ra_recorded "$hist" "$d" "*" "$f" "$p" "$row" && continue
    echo "ASK $f $p $d $(question_of "$f" "$p")"; ASK_N=$((ASK_N + 1))
    pl_short_note "$p" "$d"
  done < "$stg"
  [ -f "$LEDGER" ] || return 0
  while IFS="$TAB" read -r f p d st; do
    [ -n "$d" ] || continue
    ra_recorded "$hist" "$d" "*" "$f" "$(ra_row_at "$f" "$p")" && continue
    p="$(pl_ask_name "$f" "$p")"
    echo "ASK $f $p $d $(question_of "$f" "$p")"; ASK_N=$((ASK_N + 1))
    pl_short_note "$p" "$d"
  done < "$LEDGER"
}

# --- the stamp gate (dry-run and apply only) -----------------------------------------------------
# pl_stamp_gate <cmd> <dist> <base> <consumer> <theirs> -- runs before pl_setup, so before any write.
# The stamp's `commit:`, <theirs> and <base> are each resolved in <dist> (rev-parse ^{commit}).
# Stamp equal to theirs: the tree already carries this pull (REFUSED <cmd>-already-applied). Otherwise
# stamp not equal to base: <base> is not the one `pull.sh resolve` derives (REFUSED <cmd>-base-stale).
# A missing stamp, a stamp with no `commit:` line, or a side that does not resolve decides nothing here.
pl_stamp_gate() {
  local cmd="$1" d="$2" b="$3" c="$4" t="$5" sc so to bo gd dl=""
  [ -f "$c/.claude/.ai-dlc-version" ] || return 0
  sc="$(sed -n 's/^commit:[[:space:]]*\([^[:space:]]*\).*/\1/p' "$c/.claude/.ai-dlc-version" | head -1)"
  [ -n "$sc" ] || return 0
  so="$(git -C "$d" rev-parse -q --verify "${sc}^{commit}" 2>/dev/null)" || return 0
  to="$(git -C "$d" rev-parse -q --verify "${t}^{commit}" 2>/dev/null)" || to=""
  if [ -n "$to" ] && [ "$so" = "$to" ]; then
    gd="$(gitdir_of "$c")" || gd=""
    if [ -n "$gd" ] && [ -f "$gd/ai-dlc-pull/pull-writes.delivered" ]; then
      dl="$(git -C "$d" rev-parse -q --verify "$(sed -n 1p "$gd/ai-dlc-pull/pull-writes.delivered")^{commit}" 2>/dev/null)" || dl=""
    fi
    if [ "$dl" = "$to" ]; then
      echo "pull: the stamp records $sc, which is this theirs ($to), so this tree already carries the pull, and <git-dir>/ai-dlc-pull/pull-writes.delivered names it: there is nothing to do here; a new pull needs a newer theirs. Nothing was written." >&2
    else
      echo "pull: the stamp records $sc, which is this theirs ($to), so this tree already carries the pull; <git-dir>/ai-dlc-pull/pull-writes.delivered does not name it, so run \`pull.sh deliver\` with this pull's arguments. Nothing was written." >&2
    fi
    refuse "$cmd-already-applied" 2
  fi
  bo="$(git -C "$d" rev-parse -q --verify "${b}^{commit}" 2>/dev/null)" || return 0
  [ "$so" = "$bo" ] && return 0
  echo "pull: the stamp records $sc ($so), but this command names $b ($bo) as <base>. <base> must be the stamp's commit, the base \`pull.sh resolve\` derives: re-run with $so as <base>, or run \`pull.sh resolve <consumer>\`. Nothing was written." >&2
  refuse "$cmd-base-stale" 2
}

# --- setup --------------------------------------------------------------------------------------
pl_setup() {
  DIST="$1"; BASE="$2"; CONSUMER="$3"; THEIRS="$4"
  [ -d "$CONSUMER" ] || usage
  CONSUMER="$(cd "$CONSUMER" && pwd)"
  GD="$(gitdir_of "$CONSUMER")" || refuse "consumer-git-dir" 2
  [ -n "$GD" ] || refuse "consumer-git-dir" 2
  mkdir -p "$GD/ai-dlc-pull" || refuse "run-dir" 2
  LEDGER="$GD/ai-dlc-pull/asks.tsv"
  local run n=2
  run="$GD/ai-dlc-pull/run-$(date -u +%Y%m%dT%H%M%SZ)-$$"; RUN="$run"
  # Two setups in one process and one second: the later takes `<name>.<n>`. No `-` in the suffix: `${t%-*}` orders runs by second.
  while [ -e "$RUN" ] && [ "$n" -le 99 ]; do RUN="$run.$n"; n=$((n + 1)); done
  { [ ! -e "$RUN" ] && mkdir "$RUN"; } || refuse "run-dir" 2
  : > "$RUN/decisions.tsv"
}
# pl_flush_decisions: the run's rows join the tracked decisions file. Called only after the last
# detector-reuse site of the invocation.
# A row already in the file is not appended again.
pl_flush_decisions() {
  local t="$CONSUMER/$DECISIONS_REL"
  [ -s "$RUN/decisions.tsv" ] || return 0
  mkdir -p "${t%/*}" || return 1
  [ -f "$t" ] || printf 'kind\tpath\tdigest\tdecider\tverdict\tevidence\n' > "$t"
  awk 'FNR == NR { have[$0] = 1; next } !($0 in have) { have[$0] = 1; print }' "$t" "$RUN/decisions.tsv" > "$RUN/decisions.new" || return 1
  cat "$RUN/decisions.new" >> "$t"
}
# pl_decisions_epoch: the decisions file holds ONE pull's rows. The first apply render for a theirs
# other than the one `<git-dir>/ai-dlc-pull/decisions-theirs` records cuts the file back to its header
# (the earlier pull's rows were delivered with its PR) and records this theirs. When this apply's
# snapshot carried a HARD remedy across the theirs change (PL_HR_CARRIED), the rows are the same
# undelivered pull's and are kept. So are they on an `ai-dlc-update/*` branch whose recorded theirs is not
# the one `<pull-writes>.delivered` names: that pull was applied, never delivered, and its theirs moved.
# With no recorded theirs nothing shows the rows are this pull's, so nothing is kept on that ground.
# The ask ledger is scoped at the same moment (pl_ledger_epoch), before the new theirs is recorded, so a
# failed rewrite is repeated by the retry.
pl_ledger_epoch() { # <theirs>: cut each row an earlier theirs raised and the operator answered; an unanswered row always stays
  local f p d s s5
  [ -f "$LEDGER" ] || return 0
  while IFS="$TAB" read -r f p d s s5 || [ -n "$f" ]; do
    [ "$s5" != "$1" ] && ra_recorded "$CONSUMER/$HIST_REL" "$d" "*" "$f" "$(ra_row_at "$f" "$p")" && continue
    printf '%s\t%s\t%s\t%s%s\n' "$f" "$p" "$d" "$s" "${s5:+$TAB$s5}" || return 1
  done < "$LEDGER" > "$LEDGER.epoch.$$" && mv -f "$LEDGER.epoch.$$" "$LEDGER"
}
pl_decisions_epoch() {
  local t="$CONSUMER/$DECISIONS_REL" rec="$GD/ai-dlc-pull/decisions-theirs" th
  th="$(git -C "$DIST" rev-parse -q --verify "${THEIRS}^{commit}" 2>/dev/null)" || th="$THEIRS"
  [ -f "$rec" ] && [ "$(cat "$rec")" = "$th" ] && return 0
  case "$(git -C "$CONSUMER" symbolic-ref -q --short HEAD 2>/dev/null)" in
    ai-dlc-update/*) [ ! -f "$rec" ] || [ "$(cat "$(pl_writes_file).delivered" 2>/dev/null)" = "$(cat "$rec")" ] || PL_HR_CARRIED=1 ;;
  esac
  [ "$PL_HR_CARRIED" = 1 ] || pl_ledger_epoch "$th" || return 1
  if [ -f "$t" ] && [ "$PL_HR_CARRIED" = 0 ]; then sed -n 1p "$t" > "$t.epoch.$$" && mv -f "$t.epoch.$$" "$t" || return 1; fi
  printf '%s\n' "$th" > "$rec"
}

# --- the dirty snapshot (what deliver may commit) -------------------------------------------------
# pl_status_rows <out-prefix> <hash-worktree 0|1> -- `<out-prefix>.rows`, one row per status entry:
# `<XY>\t<index blob or ->\t<worktree blob or ->\t<path>\t<pair>`; with 1, each non-untracked regular
# file's worktree blob is WRITTEN to the object store (deliver's dirty merge reads it back). <pair> is `-`, or for a rename or
# copy record `<n>` on the new path and `<n>o` on the original path (its own -z field, which follows).
pl_status_rows() {
  local o="$1" xy pth pair
  git -C "$CONSUMER" -c core.quotePath=false status --porcelain=v1 -z --untracked-files=all > "$o.z" 2>/dev/null || return 1
  tr '\0' '\n' < "$o.z" | awk -v T="$TAB" '
    want { print xy T $0 T n "o"; want = 0; next }
    length($0) > 3 { xy = substr($0, 1, 2); p = substr($0, 4)
      if (xy ~ /^[RC]/ || xy ~ /^.[RC]/) { n++; print xy T p T n; want = 1 } else print xy T p T "-" }' > "$o.st" || return 1
  git -C "$CONSUMER" ls-files -s -z 2>/dev/null | tr '\0' '\n' \
    | awk -v T="$TAB" '{ t = index($0, T); split(substr($0, 1, t - 1), m, " "); if (m[3] == "0") print substr($0, t + 1) T m[2] }' > "$o.idx" || return 1
  : > "$o.wt"
  if [ "$2" = 1 ]; then
    : > "$o.wtp"
    while IFS="$TAB" read -r xy pth pair; do
      [ "$xy" = "??" ] && continue
      [ -f "$CONSUMER/$pth" ] && [ ! -L "$CONSUMER/$pth" ] && printf '%s\n' "$pth" >> "$o.wtp"
    done < "$o.st"
    if [ -s "$o.wtp" ]; then
      ( cd "$CONSUMER" && git hash-object -w --no-filters --stdin-paths < "$o.wtp" ) > "$o.wth" || return 1
      paste "$o.wtp" "$o.wth" > "$o.wt" || return 1
    fi
  fi
  awk -F'\t' -v T="$TAB" -v fi="$o.idx" -v fw="$o.wt" '
    FILENAME == fi { ix[$1] = $2; next }
    FILENAME == fw { wt[$1] = $2; next }
    { print $1 T (($2 in ix) ? ix[$2] : "-") T (($2 in wt) ? wt[$2] : "-") T $2 T $3 }' "$o.idx" "$o.wt" "$o.st" > "$o.rows"
}
# pl_theirs_sha -- theirs as the commit the decisions epoch keys on.
pl_theirs_sha() { git -C "$DIST" rev-parse -q --verify "${THEIRS}^{commit}" 2>/dev/null || printf '%s\n' "$THEIRS"; }
# pl_dirty_snapshot -- `<git-dir>/ai-dlc-pull/dirty-snapshot`: the consumer's dirty set before the
# pull's first apply write, header `ai-dlc-dirty-snapshot 2 <theirs> <run>` (1: no worktree blobs
# written), then pl_status_rows' rows. The rules, per call:
#   on an `ai-dlc-update/*` branch: keep whatever is recorded; with no snapshot for this theirs, write
#     none (deliver then prints `NOTE deliver-no-snapshot`).
#   off such a branch, a different theirs or no snapshot: write one, unless another theirs's pull
#     still has uncommitted writes at their recorded content (pl_writes_unfinished refuses).
#   off such a branch, same theirs already delivered (`<pull-writes>.delivered` names it): the pull is
#     finished; NOTE, take a fresh snapshot, and only once it is written drop the record and the
#     delivery marker (a failed write leaves both; a later failed record write is the no-record case).
#   off such a branch, same theirs (a retry, e.g. after an ABANDON): keep it (the first attempt's
#     writes can still be in the worktree, so a rewrite would call them the operator's own clean
#     state), and, once an apply.sh ran since the snapshot, refuse while a file the pull wrote moved
#     since its last driver step (pl_writes_check), since this retry would record that edit as the
#     pull's own; before that, the first `pull.sh apply` that runs `apply.sh` (or a later `pull.sh
#     merge`) re-records each recorded path that moved, with a `NOTE pull-writes-absorbed <path> ...
#     by <step>` line.
#   off such a branch, a different theirs while the hard-remedies record is valid (pl_hr_valid) and no
#     live record of the pull's writes exists (absent, or the one its `.delivered` names): the fresh
#     snapshot takes, for each recorded path, the old snapshot's row, or no row where the old one had
#     none, so the remedy written between the rounds stays the pull's (PL_HR_CARRIED=1).
# The snapshot itself is never deleted.
# pl_ovr_snapshot <snapshot rows> -- an override readopt-override.sh merged, stamped or retired before the snapshot is dirty
# at it, and what the pull resolved in it is not the operator's. For each live row of the override record (pull-key.sh)
# dirty now, the snapshot row's worktree blob becomes the operator's side: the file with the recorded change taken out,
# or O where the two cannot be separated and the merge was never undone. `$RUN/ovr.side`, one row per such path:
# `<path> <taken|left> <HEAD blob>`. taken: deliver commits the resolution. left: the resolution cannot be told from the
# operator's edit, and deliver commits nothing of it. A file the recorded change is not in gets no row.
pl_ovr_snapshot() {
  local p o x h st ix xy w s r rc
  : > "$RUN/ovr.side"; : > "$RUN/ovr.sub"
  pk_ovr_live "$CONSUMER" "$GD" > "$RUN/ovr.live"
  [ -s "$RUN/ovr.live" ] || return 0
  awk -F'\t' -v OFS='\t' -v fr="$1" 'FILENAME == fr { xy[$4] = $1; w[$4] = $3; next } ($1 in xy) { print $0, xy[$1], w[$1] }' "$1" "$RUN/ovr.live" > "$RUN/ovr.dirty" || return 1
  while IFS="$TAB" read -r p o x h st ix xy w; do
    s=left; r=""
    if [ "$xy" = "??" ] || [ "$h" = - ]; then :
    elif [ "$x" = - ]; then [ "$st" != retired ] || [ "$w" != - ] || s=taken
    elif [ "$o" != "?" ] && [ "$w" != - ]; then
      r="$(pk_merge3 "$CONSUMER" "$w" "$x" "$o")"; rc=$?
      if [ "$rc" = 0 ] && [ "$r" = "$w" ]; then continue
      elif [ "$rc" = 0 ]; then s=taken
      elif [ "$rc" = 1 ] && [ "$st" = merged ] && ! pk_ovr_restored "$CONSUMER" "$p" "$h" "$ix"; then s=taken; r="$o"; fi
      [ "$s" != taken ] || printf '%s\t%s\n' "$p" "$r" >> "$RUN/ovr.sub"
    fi
    printf '%s\t%s\t%s\n' "$p" "$s" "$h" >> "$RUN/ovr.side"
  done < "$RUN/ovr.dirty"
  [ -s "$RUN/ovr.sub" ] || return 0
  awk -F'\t' -v OFS='\t' -v fs="$RUN/ovr.sub" 'FILENAME == fs { r[$1] = $2; next } ($4 in r) { $3 = r[$4] } { print }' "$RUN/ovr.sub" "$1" > "$1.ovr" \
    && mv -f "$1.ovr" "$1"
}
PL_HR_CARRIED=0
pl_dirty_snapshot() {
  local rec="$GD/ai-dlc-pull/dirty-snapshot" th cur drop=0 carry=0 pw ph=""
  th="$(pl_theirs_sha)"
  cur="$(git -C "$CONSUMER" symbolic-ref -q --short HEAD 2>/dev/null)" || cur=""
  case "$cur" in
    ai-dlc-update/*) return 0 ;;
  esac
  if [ -f "$rec" ] && [ "$(sed -n 1p "$rec" | awk '{print $3}')" = "$th" ]; then
    if [ "$(cat "$(pl_writes_file).delivered" 2>/dev/null)" = "$th" ]; then
      # Delivered, then retried at the same theirs: that pull is finished. Its record and snapshot
      # describe a worktree the operator has since edited, so both are replaced.
      echo "NOTE pull-delivered-retry this theirs was already delivered; its record of the pull's writes is dropped and a fresh snapshot is taken"
      drop=1
    else
      pl_writes_check apply
      return 0
    fi
  fi
  pl_writes_unfinished
  pl_status_rows "$RUN/snapshot" 1 || return 1
  if [ "$drop" = 0 ] && [ -f "$rec" ] && pl_hr_valid; then
    pw="$(pl_writes_file)"
    [ ! -f "$pw" ] || ph="$(sed -n 1p "$pw" | awk '{print $3}')"
    if [ ! -f "$pw" ] || { [ -n "$ph" ] && [ "$(cat "$pw.delivered" 2>/dev/null)" = "$ph" ]; }; then
      awk -F'\t' -v fh="$(pl_hr_file)" -v fo="$rec" '
        FILENAME == fh { if (FNR > 1 && $0 != "") p[$0] = 1; next }
        FILENAME == fo { if (FNR > 1 && ($4 in p)) old[$4] = $0; next }
        !($4 in p) { print }
        END { for (k in old) print old[k] }' "$(pl_hr_file)" "$rec" "$RUN/snapshot.rows" > "$RUN/snapshot.carried" \
        && mv -f "$RUN/snapshot.carried" "$RUN/snapshot.rows" || return 1
      carry=1
    fi
  elif [ "$drop" = 0 ] && [ -f "$rec" ]; then
    pl_hr_note_dropped
  fi
  pl_ovr_snapshot "$RUN/snapshot.rows" || return 1
  { printf 'ai-dlc-dirty-snapshot 2 %s %s\n' "$th" "${RUN##*/}"; cat "$RUN/snapshot.rows"; } > "$rec.$$" || return 1
  # The ignored sidecar, written before the snapshot it keys on: header `ai-dlc-dirty-ignored 1 <theirs>
  # <run>` (the snapshot's), then each `!!` row of status (a matched directory ends in `/`). deliver
  # leaves an untracked path it covers out (pl_deliver_select). Unwritable: none, and the filter is off.
  if ! { printf 'ai-dlc-dirty-ignored 1 %s %s\n' "$th" "${RUN##*/}"
         git -C "$CONSUMER" -c core.quotePath=false status --porcelain=v1 -z --ignored=matching --untracked-files=normal 2>/dev/null \
           | tr '\0' '\n' | awk 'substr($0, 1, 3) == "!! "'; } > "$rec.ignored.$$" \
     || ! mv -f "$rec.ignored.$$" "$rec.ignored"; then
    rm -f "$rec.ignored.$$" "$rec.ignored"
  fi
  # The overrides sidecar, keyed the same way: pl_ovr_snapshot's rows, read by deliver.
  if ! { printf 'ai-dlc-dirty-overrides 1 %s %s\n' "$th" "${RUN##*/}"; cat "$RUN/ovr.side"; } > "$rec.overrides.$$" \
     || ! mv -f "$rec.overrides.$$" "$rec.overrides"; then
    rm -f "$rec.overrides.$$" "$rec.overrides"
  fi
  # A carried pull's decisions and answered asks are this theirs's too: recorded before the snapshot moves, so a
  # retry after a write that failed here still finds them (the new snapshot in place, the carry is not seen again).
  # With no recorded theirs nothing shows the answers are this pull's: none is written, and the epoch cuts them.
  [ "$carry" = 0 ] || [ ! -f "$GD/ai-dlc-pull/decisions-theirs" ] || { PL_HR_CARRIED=1; printf '%s\n' "$th" > "$GD/ai-dlc-pull/decisions-theirs"; } || return 1
  mv -f "$rec.$$" "$rec" || return 1
  if [ "$carry" = 1 ]; then
    # The record follows its snapshot: re-keyed to this run, its rows kept (a later round adds to them).
    { printf 'ai-dlc-hard-remedies 2 %s %s\n' "${RUN##*/}" "$(sed -n 1p "$(pl_hr_file)" | awk '{print $4}')"; sed -n '2,$p' "$(pl_hr_file)"; } > "$(pl_hr_file).$$" \
      && mv -f "$(pl_hr_file).$$" "$(pl_hr_file)" \
      || { rm -f "$(pl_hr_file).$$"; echo "pull: the hard-remedies record could not be re-keyed to this snapshot; a later theirs change does not carry its paths" >&2; }
  fi
  [ "$drop" = 0 ] || rm -f "$(pl_writes_file)" "$(pl_writes_file).delivered"
  # A report-restarted record still marked delivered is the delivered pull's (a restart since replaced it).
  [ "$drop" = 0 ] || [ "$(sed -n 1p "$GD/ai-dlc-pull/report-restarted" 2>/dev/null)" != "ai-dlc-report-restarted 1 $th delivered" ] \
    || rm -f "$GD/ai-dlc-pull/report-restarted"
}

# --- the pull's own writes (what deliver compares) --------------------------------------------------
# `<git-dir>/ai-dlc-pull/pull-writes`: header `ai-dlc-pull-writes 1 <theirs>`, then `<path>\t<blob>`
# for each path deliver's selection (pl_deliver_select) takes at that moment, less the always-stage
# set and the pull-artifacts paths (pl_always_stage, and the selection's own strong set) and the
# in-flight marker (the finish removes it; deliver refuses while it stands). <blob> is
# the worktree content hashed raw (`--no-filters`; an identity, never a commit form), `-` for an
# absent path, `L:<target>` for a symlink. Rewritten whole by pl_writes_trap on EVERY exit of
# apply, finish and merge once apply.sh or readopt-override.sh has started, so it holds the content
# as the pull's last driver step left it.
PW_ON=0
pl_writes_file() { printf '%s\n' "$GD/ai-dlc-pull/pull-writes"; }
pl_writes_blob() { # <consumer-relative path> -> its raw content id, `-` absent, `L:<target>` symlink
  if [ -L "$CONSUMER/$1" ]; then printf 'L:%s\n' "$(readlink "$CONSUMER/$1")"
  elif [ -f "$CONSUMER/$1" ]; then git -C "$CONSUMER" hash-object --no-filters -- "$1" 2>/dev/null || printf '?\n'
  elif [ -e "$CONSUMER/$1" ]; then printf '?\n'
  else printf -- '-\n'; fi
}
# pl_writes_unrecorded <record rows file> <out> -- `<out>`: each path deliver's third selection disjunct takes now
# (clean at the snapshot, outside the state tree (the filter applied to keep-selected paths too), less the record's own exclusions: always-stage, strong, marker and schema-ledger paths) that the record does not name, is tracked in
# HEAD and whose content, hashed WITH the path's filters, differs from HEAD's blob: an edit made after the last
# driver step. Untracked paths, renames and deletions are never named. Runs deliver's selection in a subshell
# (it reassigns RUN). With a third argument `late` (record and pl_writes_arm; never pl_writes_check, whose deliver
# caller leaves them to pl_deliver_merge's `unrecorded` refusal) it also names each path DIRTY at the snapshot that
# the selection keeps, under the same exclusions, tracked in HEAD and a regular file, whose raw (--no-filters) worktree
# blob differs from the one the snapshot recorded.
# pl_writes_excl <selection run dir> -- the record's exclusions, one path per line: always-stage, the selection's
# strong set, the schema ledgers, the in-flight marker.
pl_writes_excl() {
  pl_always_stage "$(pl_theirs_sha)"; cat "$1/deliver.strong" "$1/deliver.ledgers" 2>/dev/null; printf '%s\n' .claude/.ai-dlc-applying
}
pl_writes_unrecorded() {
  local snap="$GD/ai-dlc-pull/dirty-snapshot" p k w h h1="" h2="" h3="" late=0
  [ "${3:-}" != late ] || late=1
  : > "$2"
  [ -f "$snap" ] || return 0
  # A snapshot written for another theirs is one deliver does not use (deliver-no-snapshot): nothing is clean at it.
  read -r h1 h2 h3 _ < "$snap"
  case "$h1 $h2 $h3" in "ai-dlc-dirty-snapshot 1 $(pl_theirs_sha)"|"ai-dlc-dirty-snapshot 2 $(pl_theirs_sha)") ;; *) return 0 ;; esac
  ( RUN="$RUN/pw-unrec.sel"; mkdir -p "$RUN" && pl_deliver_select > /dev/null 2>&1 && cp "$RUN/deliver.sel" "$2.sel" && cp "$RUN/deliver.state" "$2.state" && cp "$RUN/deliver.ledgers" "$2.ledgers" && cp "$RUN/deliver.notes" "$2.notes" \
    && cp "$RUN/deliver.keep" "$2.keep" && pl_writes_excl "$RUN" > "$2.excl" ) || return 1
  # The state-tree filter deliver's third disjunct applies, plus the schema ledgers (deliver.ledgers, which deliver itself still commits), applied here to every candidate, keep-selected or not. Without
  # the schema or jq it is off, so a state path cannot be told from another: nothing is named (deliver's own pass prints its deliver-state-unfiltered NOTE).
  [ -s "$2.state" ] || return 0
  awk -F'\t' -v T="$TAB" -v late="$late" -v fs="$snap" -v fr="$1" -v fx="$2.excl" -v fst="$2.state" -v fl="$2.ledgers" -v fk="$2.keep" '
    function isstate(q,   i) { for (i = 0; i < ns; i++) if (q == st[i] || index(q, st[i] "/") == 1) return 1; return 0 }
    FILENAME == fs { if (FNR > 1) { insnap[$4] = 1; w0[$4] = $3 } next }
    FILENAME == fr { rec[$1] = 1; next }
    FILENAME == fx { x[$0] = 1; next }
    FILENAME == fst { st[ns++] = $0; next }
    FILENAME == fl { lg[$0] = 1; next }
    FILENAME == fk { keep[$0] = 1; next }
    $5 == "-" && $1 !~ /[?DR]/ && (!($4 in insnap) || (late == 1 && ($4 in keep))) && !($4 in rec) && !($4 in x) && !($4 in lg) && !isstate($4) && !seen[$4]++ {
      print $4 T (($4 in insnap) ? "late" : "clean") T (($4 in insnap) ? w0[$4] : "-") }' \
    "$snap" "$1" "$2.excl" "$2.state" "$2.ledgers" "$2.keep" "$2.sel" > "$2.cand" || return 1
  while IFS="$TAB" read -r p k w0; do
    [ -n "$p" ] || continue
    [ -f "$CONSUMER/$p" ] && [ ! -L "$CONSUMER/$p" ] || continue
    h="$(git -C "$CONSUMER" rev-parse -q --verify "HEAD:$p" 2>/dev/null)" || continue
    # Dirty at the snapshot and kept: pl_deliver_merge's `unrecorded` test, less a file whose raw worktree
    # blob still equals the snapshot's (the merge then commits nothing of the operator's).
    if [ "$k" = late ]; then
      [ "$(git -C "$CONSUMER" hash-object --no-filters -- "$p" 2>/dev/null)" = "$w0" ] || printf '%s\n' "$p" >> "$2"
      continue
    fi
    w="$(git -C "$CONSUMER" hash-object -- "$p" 2>/dev/null)" || continue
    [ "$w" = "$h" ] || printf '%s\n' "$p" >> "$2"
  done < "$2.cand"
}
pl_writes_record() {
  local f th p
  f="$(pl_writes_file)"; th="$(pl_theirs_sha)"
  RUN="$RUN/pull-writes.sel"
  mkdir -p "$RUN" || return 1
  pl_deliver_select > /dev/null 2>&1 || return 1
  pl_writes_excl "$RUN" > "$RUN/pw.excl"
  awk -F'\t' -v fx="$RUN/pw.excl" 'FILENAME == fx { x[$0] = 1; next } !($4 in x) && !seen[$4]++ { print $4 }' \
    "$RUN/pw.excl" "$RUN/deliver.sel" > "$RUN/pw.paths" || return 1
  { printf 'ai-dlc-pull-writes 1 %s\n' "$th"
    while IFS= read -r p; do
      [ -n "$p" ] || continue
      printf '%s\t%s\n' "$p" "$(pl_writes_blob "$p")"
    done < "$RUN/pw.paths"; } > "$f.$$" || { rm -f "$f.$$"; return 1; }
  mv -f "$f.$$" "$f" || return 1
  # A new record supersedes the delivery marker: the pull it records is not the delivered one.
  rm -f "$f.delivered"
}
# pl_writes_trap -- the EXIT trap pl_apply, pl_finish and pl_merge set before their writer runs. The
# record is written in a subshell with no output, so a failure there never prints or exits for the
# subcommand; the subcommand's own exit status is kept.
pl_writes_trap() {
  local rc=$?
  if [ "$PW_ON" = 1 ]; then
    PW_ON=0
    ( pl_writes_record ) > /dev/null 2>&1 || echo "pull: the record of this pull's own writes ($(pl_writes_file)) could not be written; the next retry or deliver compares against the previous one" >&2
  fi
  pl_lock_release
  exit "$rc"
}
# The driver lock, `<git-dir>/ai-dlc-pull/driver.lock/{pid,ident}`: apply, finish, merge, deliver and record each hold it from after pl_setup
# to exit. `ident` is the holder's process start time (`ps -o lstart=`), so a pid a later process reuses never matches it.
# pl_lock_take refuses (`REFUSED apply-running pid=<n> rc=2`, exit 2) only while the recorded pid answers `kill -0` AND
# its start time equals `ident` (an `ident` that is absent or empty, because `ps` gave none, falls back to `kill -0` alone);
# a lock whose pid is dead, unreadable or reused is taken over. pl_lock_take's EXIT trap releases it on every
# exit before pl_writes_arm; pl_writes_arm's trap (pl_writes_trap) releases it after the record is written.
PL_LOCK=""
pl_lock_ident() { env -i PATH=/usr/bin:/bin LC_ALL=C ps -o lstart= -p "$1" 2>/dev/null | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//'; }
pl_lock_clear() { rm -f "$1/pid" "$1/ident"; rmdir "$1" 2>/dev/null; return 0; }
pl_lock_release() {
  [ -n "$PL_LOCK" ] || return 0
  local hp
  hp="$(cat "$PL_LOCK/pid" 2>/dev/null)"
  # Only our own lock is removed; one that another pid holds now is left to that pid, and the overlap is said.
  if [ "$hp" = "$$" ]; then
    pl_lock_clear "$PL_LOCK"
  else
    echo "pull: pid ${hp:-none} took this command's driver lock $PL_LOCK while it ran, and another driver step may have run at the same time. Check git status before the next step." >&2
  fi
  PL_LOCK=""
  return 0
}
pl_lock_trap() { local rc=$?; pl_lock_release; exit "$rc"; }
pl_lock_take() {
  local ld="$GD/ai-dlc-pull/driver.lock" tmp="$GD/ai-dlc-pull/driver.lock.$$" st="$GD/ai-dlc-pull/driver.lock.stale.$$" op="" oi np hp n
  for n in 1 2; do
    # The holder builds pid and ident inside its own directory and renames it into place: no reader ever sees a lock without a pid.
    pl_lock_clear "$tmp"
    { mkdir "$tmp" 2>/dev/null && pl_lock_ident "$$" > "$tmp/ident" && printf '%s\n' "$$" > "$tmp/pid"; } || { pl_lock_clear "$tmp"; refuse "driver-lock" 2; }
    [ -e "$ld" ] || mv "$tmp" "$ld" 2>/dev/null
    # A rename onto an existing lock moves the directory INSIDE it: the lock is ours only when it is not nested and holds our pid.
    if [ ! -e "$ld/${tmp##*/}" ] && [ "$(cat "$ld/pid" 2>/dev/null)" = "$$" ]; then
      PL_LOCK="$ld"; trap pl_lock_trap EXIT
      return 0
    fi
    pl_lock_clear "$ld/${tmp##*/}"; pl_lock_clear "$tmp"
    op="$(cat "$ld/pid" 2>/dev/null)"
    case "$op" in
      ''|*[!0-9]*) ;;
      *) if kill -0 "$op" 2>/dev/null; then
           oi="$(cat "$ld/ident" 2>/dev/null)"
           if [ -z "$oi" ] || [ "$oi" = "$(pl_lock_ident "$op")" ]; then
             echo "pull: another pull.sh apply, finish, merge, deliver or record (pid $op) holds the driver lock $ld and is still running. Wait for it to exit, then re-run this command; do not start a second one. Nothing was written. If pid $op is not a pull.sh, remove the stale lock with: rm -f $ld/pid $ld/ident && rmdir $ld" >&2
             echo "REFUSED apply-running pid=$op lock=$ld rc=2"; exit 2
           fi
         fi ;;
    esac
    # A stale takeover renames the lock away first; only the taker whose rename succeeds goes on, and it removes its own literal path.
    mv "$ld" "$st" 2>/dev/null || continue
    np="$(cat "$st/pid" 2>/dev/null)"
    if [ "$np" != "$op" ]; then
      # What was renamed away is another taker's fresh lock, not the stale one read above: put it back and refuse.
      # The put-back is the same rename as a take: it worked only when it is not nested and the lock holds pid $np.
      if mv "$st" "$ld" 2>/dev/null && [ ! -e "$ld/${st##*/}" ] && [ "$(cat "$ld/pid" 2>/dev/null)" = "$np" ]; then
        echo "pull: another pull.sh apply, finish, merge, deliver or record (pid $np) took the driver lock $ld while this one was reading it. Wait for it to exit, then re-run this command. Nothing was written." >&2
        echo "REFUSED apply-running pid=$np lock=$ld rc=2"; exit 2
      fi
      hp="$(cat "$ld/pid" 2>/dev/null)"; pl_lock_clear "$ld/${st##*/}"; pl_lock_clear "$st"
      echo "pull: another pull.sh apply, finish, merge, deliver or record (pid $np) took the driver lock $ld while this one was reading it, and pid $np's lock could not be put back; pid ${hp:-none} holds $ld now, and pid $np and pid ${hp:-none} may both be running a driver step. Nothing was written by this one. Wait for both to exit, check git status, then re-run." >&2
      echo "REFUSED apply-running pid=${hp:-$np} lock=$ld rc=2"; exit 2
    fi
    pl_lock_clear "$st"
  done
  refuse "driver-lock" 2
}
# pl_writes_arm <apply|finish|merge> -- before the step's writer runs: when the record names this theirs, each
# recorded path whose content moved and each path pl_writes_unrecorded names (`late`) is about to be re-recorded
# as the pull's own by the EXIT trap. Each is disclosed, never refused: `NOTE pull-writes-absorbed <path> recorded
# <blob|none> now <blob> by <step>` on stdout, and a `<path>\t<step>` row in `pull-writes.rerecorded`, which
# deliver discloses. A failed read or write here prints one stderr line and never moves the exit.
pl_writes_arm() { pl_writes_absorbed "$1"; PW_ON=1; trap pl_writes_trap EXIT; }
pl_writes_absorbed() {
  local f th h1="" h2="" h3="" p b now
  f="$(pl_writes_file)"; th="$(pl_theirs_sha)"
  [ ! -f "$f" ] || read -r h1 h2 h3 < "$f"
  [ "$h1 $h2 $h3" = "ai-dlc-pull-writes 1 $th" ] || return 0
  : > "$RUN/pw-absorbed"
  if sed -n '2,$p' "$f" > "$RUN/pw-abs.rows"; then
    while IFS="$TAB" read -r p b; do
      [ -n "$p" ] || continue
      now="$(pl_writes_blob "$p")"
      [ "$now" = "$b" ] && continue
      echo "NOTE pull-writes-absorbed $p recorded $b now $now by $1"
      printf '%s\t%s\n' "$p" "$1" >> "$RUN/pw-absorbed"
    done < "$RUN/pw-abs.rows"
    if pl_writes_unrecorded "$RUN/pw-abs.rows" "$RUN/pw-abs.new" late; then
      while IFS= read -r p; do
        [ -n "$p" ] || continue
        echo "NOTE pull-writes-absorbed $p recorded none now $(pl_writes_blob "$p") by $1"
        printf '%s\t%s\n' "$p" "$1" >> "$RUN/pw-absorbed"
      done < "$RUN/pw-abs.new"
    else echo "pull: the files changed since the pull's last driver step could not all be listed; $1 re-records them as the pull's own without a disclosure" >&2; fi
  else echo "pull: the record of this pull's own writes ($f) could not be read; $1 re-records it without disclosing what changed since the last driver step" >&2; fi
  [ -s "$RUN/pw-absorbed" ] || return 0
  pl_rerecorded_add "$RUN/pw-absorbed" \
    || echo "pull: $(pl_writes_file).rerecorded could not be written; deliver will not disclose the files $1 absorbed above" >&2
  return 0
}
# pl_rerecorded_add <rows file> -- appends rows to `pull-writes.rerecorded` (header `ai-dlc-pull-rerecorded 1
# <theirs>`; a row is `<path>` from record, `<path>\t<step>` from pl_writes_absorbed). Another theirs's list is
# replaced; this theirs's grows, each row once.
pl_rerecorded_add() {
  local rr th
  rr="$(pl_writes_file).rerecorded"; th="$(pl_theirs_sha)"
  if [ -f "$rr" ] && [ "$(sed -n 1p "$rr")" = "ai-dlc-pull-rerecorded 1 $th" ]; then cp "$rr" "$rr.$$" || return 1
  else printf 'ai-dlc-pull-rerecorded 1 %s\n' "$th" > "$rr.$$" || return 1; fi
  awk 'NR == 1 || !seen[$0]++' "$rr.$$" "$1" > "$rr.$$.u" && mv -f "$rr.$$.u" "$rr" || return 1
  rm -f "$rr.$$"
}
# pl_writes_ran -- 0 when a run since this theirs's snapshot started apply.sh (its run dir holds an apply.out).
pl_writes_ran() {
  local snap="$GD/ai-dlc-pull/dirty-snapshot" s="" r t
  s="$(sed -n 1p "$snap" 2>/dev/null | awk '{print $4}')"
  for r in "$GD"/ai-dlc-pull/run-*; do
    [ -f "$r/apply.out" ] || continue
    t="${r##*/}"; [ -z "$s" ] || [[ ! "${t%-*}" < "${s%-*}" ]] || continue
    return 0
  done
  return 1
}
# The hard-remedies record, `<git-dir>/ai-dlc-pull/hard-remedies`: header `ai-dlc-hard-remedies 2 <run> <head>` (the
# dirty snapshot's run; the consumer's HEAD when the record was first started, kept when it is re-keyed), then one consumer-relative or core-relative path per line, each once: the column-2 path
# of each HARD row an apply ended on at exit 3 (and its consumer path), and the files `pull.sh register-drift`
# wrote. Valid only while its run is the snapshot's and no apply.sh has run since (pl_writes_ran); otherwise it
# is ignored, never refused; so is one whose <head> is not HEAD or an ancestor of it with only core-manifest paths
# (the consumer's scripts/ai-dlc/core-paths.sh --is-core) changed since, and a v1 header. A non-empty record so read as
# invalid is disclosed per path (pl_hr_note_dropped). pl_dirty_snapshot carries its paths across a theirs change; deliver drops it.
pl_hr_file() { printf '%s\n' "$GD/ai-dlc-pull/hard-remedies"; }
pl_hr_snaprun() { sed -n 1p "$GD/ai-dlc-pull/dirty-snapshot" 2>/dev/null | awk '{print $4}'; }
pl_hr_head() { git -C "$CONSUMER" rev-parse -q --verify HEAD 2>/dev/null; }
# pl_hr_check -- 0 when the record is valid. Otherwise 1, with PL_HR_WHY naming the key rule's reason (empty for an
# absent record, another run's, or a pull whose apply has run).
pl_hr_check() {
  local f s h1="" h2="" h3="" h4="" cur p rc
  PL_HR_WHY=""
  f="$(pl_hr_file)"; s="$(pl_hr_snaprun)"
  [ -n "$s" ] && [ -f "$f" ] || return 1
  read -r h1 h2 h3 h4 < "$f"
  [ "$h1 $h2" = "ai-dlc-hard-remedies 2" ] || { PL_HR_WHY="unknown-header"; return 1; }
  { [ "$h3" = "$s" ] && ! pl_writes_ran; } || return 1
  cur="$(pl_hr_head)"
  [ -n "$h4" ] && [ -n "$cur" ] || { PL_HR_WHY="empty-head"; return 1; }
  [ "$h4" != "$cur" ] || return 0
  git -C "$CONSUMER" merge-base --is-ancestor "$h4" "$cur" 2>/dev/null || { PL_HR_WHY="not-descendant"; return 1; }
  git -C "$CONSUMER" -c core.quotePath=false diff --name-only --no-renames "$h4" "$cur" > "$RUN/hr-diff.paths" 2>/dev/null || { PL_HR_WHY="non-machinery-diff"; return 1; }
  pl_always_stage "$(pl_theirs_sha)" > "$RUN/hr-always.paths"
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    # The self-update's own records are machinery: the stamp (pl_always_stage's own list) and the gate log
    # (hand-listed: self-update-gate.sh writes it to GATE_REC_DIR, no shared constant).
    grep -qxF -- "$p" "$RUN/hr-always.paths" && continue
    case "$p" in _bmad-output/ai-dlc-update/self-update-gate-*.md) continue ;; esac
    # The consumer's installed engine and its own manifest (cwd is the manifest's root); 1 = not core, anything else = unanswered.
    ( cd "$CONSUMER" && bash scripts/ai-dlc/core-paths.sh --is-core "$p" ) > /dev/null 2>&1; rc=$?
    [ "$rc" = 0 ] && continue
    if [ "$rc" = 1 ]; then PL_HR_WHY="non-machinery-diff"; else PL_HR_WHY="classifier-unavailable"; fi
    return 1
  done < "$RUN/hr-diff.paths"
  return 0
}
pl_hr_valid() { pl_hr_check; }
# pl_hr_note_dropped -- after a pl_hr_check that named a reason: one `<path> <reason>` row per recorded path into
# `<git-dir>/ai-dlc-pull/hard-remedies.dropped` (header `ai-dlc-hard-remedies-dropped 1 <theirs>`), which deliver
# discloses as `NOTE hard-remedies-dropped <path> <reason>`. An empty record or no reason: no row.
pl_hr_note_dropped() {
  local f="$GD/ai-dlc-pull/hard-remedies.dropped" th p
  [ -n "${PL_HR_WHY:-}" ] || return 0
  th="$(pl_theirs_sha)"
  if [ -f "$f" ] && [ "$(sed -n 1p "$f")" = "ai-dlc-hard-remedies-dropped 1 $th" ]; then cp "$f" "$f.$$" || return 0
  else printf 'ai-dlc-hard-remedies-dropped 1 %s\n' "$th" > "$f.$$" || return 0; fi
  # The record holds a path and its core-mapped twin (a consumer path mapped again is `.claude/.claude/...`); only a path that exists in the consumer is a row.
  sed -n '2,$p' "$(pl_hr_file)" > "$f.$$.r" || { rm -f "$f.$$" "$f.$$.r"; return 0; }
  { cat "$f.$$"; while IFS= read -r p; do [ -z "$p" ] || [ ! -e "$CONSUMER/$p" ] || printf '%s %s\n' "$p" "$PL_HR_WHY"; done < "$f.$$.r"; } > "$f.$$.v" \
    && awk 'NR == 1 || !seen[$0]++' "$f.$$.v" > "$f.$$.u" \
    && mv -f "$f.$$.u" "$f" || { rm -f "$f.$$.u"; echo "pull: the dropped hard-remedies rows could not be recorded; the PR body will not name them" >&2; }
  rm -f "$f.$$.r" "$f.$$.v"
  rm -f "$f.$$"
}
# pl_hr_add <paths file> -- appends the paths to the record, starting a new one when the current one is not valid.
pl_hr_add() {
  local f s
  f="$(pl_hr_file)"; s="$(pl_hr_snaprun)"
  [ -n "$s" ] || return 1
  if pl_hr_valid; then cp "$f" "$f.$$" || return 1
  else pl_hr_note_dropped; printf 'ai-dlc-hard-remedies 2 %s %s\n' "$s" "$(pl_hr_head)" > "$f.$$" || return 1; fi
  awk 'NR == 1 || ($0 != "" && !seen[$0]++)' "$f.$$" "$1" > "$f.$$.u" && mv -f "$f.$$.u" "$f" || { rm -f "$f.$$" "$f.$$.u"; return 1; }
  rm -f "$f.$$"
}
# pl_sq <value> -- SQ: the value single-quoted for a printed command line, an embedded quote as '\''.
pl_sq() { SQ="$1"; case "$SQ" in *"'"*) SQ="$(printf '%s' "$SQ" | sed "s/'/'\\\\''/g")" ;; esac; SQ="'$SQ'"; }
# pl_hr_lost <message> [<paths file>] -- the stderr line after a pl_hr_add that did not record. On an `ai-dlc-update/*` branch
# with no snapshot no record is ever kept, and deliver commits every changed path there (deliver-no-snapshot): say that.
# Any other state, an empty <paths file> included: <message>.
pl_hr_lost() {
  local cur=""
  if [ ! -f "$GD/ai-dlc-pull/dirty-snapshot" ] && { [ $# -lt 2 ] || [ -s "$2" ]; }; then cur="$(git -C "$CONSUMER" symbolic-ref -q --short HEAD 2>/dev/null)" || cur=""; fi
  case "$cur" in
    ai-dlc-update/*) echo "pull: no dirty snapshot is recorded (this pull is on an ai-dlc-update/* branch), so no hard-remedies record is kept. deliver on this branch commits every changed path: the remedies, and any uncommitted or untracked file of your own. If you leave this branch and run apply again, a remedy still uncommitted counts as your own edit and is left out." >&2 ;;
    *) echo "$1" >&2 ;;
  esac
}
# pl_writes_check <apply|deliver> -- refuses (`REFUSED <apply|deliver>-pull-writes-moved rc=2`) when a
# path the record names no longer holds its recorded content, naming each path. No record for this
# theirs (a pull begun under an earlier engine): one NOTE, no refusal. apply before any apply.sh since
# the snapshot (pl_writes_ran): not checked.
pl_writes_check() {
  local f th h1 h2 h3 p b now n=0 named=""
  if [ "$1" = apply ] && ! pl_writes_ran; then return 0; fi # not checked before any apply.sh since the snapshot: the first apply that runs apply.sh (or a later merge) re-records each recorded path that moved
  f="$(pl_writes_file)"; th="$(pl_theirs_sha)"
  h1=""; h2=""; h3=""
  [ ! -f "$f" ] || read -r h1 h2 h3 < "$f"
  if [ "$h1 $h2 $h3" != "ai-dlc-pull-writes 1 $th" ]; then
    echo "NOTE pull-writes-unrecorded no record of this pull's own writes for this theirs (a pull begun under an earlier engine), so an edit made since its last driver step is not checked"
    return 0
  fi
  sed -n '2,$p' "$f" > "$RUN/pw-check.rows" || refuse "$1-pull-writes-read" 2
  while IFS="$TAB" read -r p b; do
    [ -n "$p" ] || continue
    now="$(pl_writes_blob "$p")"
    [ "$now" = "$b" ] && continue
    echo "NOTE pull-writes-moved $p recorded $b now $now"; n=$((n + 1)); pl_sq "$p"; named="$named $SQ"
  done < "$RUN/pw-check.rows"
  # A tracked path the record never named, edited after the last driver step, would be committed whole.
  pl_writes_unrecorded "$RUN/pw-check.rows" "$RUN/pw-check.new" || refuse "$1-pull-writes-read" 2
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    echo "NOTE pull-writes-moved $p recorded none now $(pl_writes_blob "$p")"; n=$((n + 1)); pl_sq "$p"; named="$named $SQ"
  done < "$RUN/pw-check.new"
  [ "$n" -eq 0 ] && return 0
  # deliver runs only on a finished pull, where finish refuses (finish-base-unverified on the stamped tree):
  # its remedy is `record`, which only rewrites the record. apply's retry is before the finish.
  # An apply retry reaches here only after an apply.sh ran since the snapshot, on an UNFINISHED pull: `pull.sh finish` there
  # ends `finish-unapplied` (apply.sh finish_verify_tree), and `pull.sh merge` absorbs every moved path, so neither is its
  # remedy. Only the re-apply re-writes the pull's files.
  local step="copy it out of the tree, undo the edit by hand until \`git hash-object --no-filters <path>\` prints the \`recorded\` blob on its NOTE line (\`git checkout -- <path>\` for a \`recorded none\` row), re-run \`pull.sh apply\` with the same arguments, redo the edit on the re-applied file, and run \`pull.sh finish\` only after that apply prints its \`NEXT\` line" ra="" rv
  # The four values single-quoted, as apply.sh's rec_cmd_args prints them, then every path a NOTE line above names: the command
  # runs as printed. A named file whose edit was moved aside is back at its recorded content, and record passes over it.
  if [ "$1" = deliver ]; then
    for rv in "$DIST" "$BASE" "$CONSUMER" "$THEIRS"; do pl_sq "$rv"; ra="$ra$SQ "; done
    step="ONE \`pull.sh record ${ra}--$named\`, which names every file above, after moving your own edits to the files named above aside (the PR discloses each one)"
  fi
  if [ "$1" = apply ]; then
    echo "pull: $n file(s) this pull wrote changed after its last driver step (pull.sh apply, finish, merge or record): your own edit since the pull's last step, or an edit made after an apply that is not finished. Nothing was written. This apply is unfinished, so \`pull.sh finish\` is not its remedy (it ends finish-unapplied) and \`pull.sh merge\` is not either (it absorbs every moved path): for each file named above, $step. Your own edit, as against one the pull's step 7 made, is re-applied after the PR merges, not before finish. Pipeline-state files outside PL_STATE_EXEMPT are never named here; do not revert them." >&2
  else
    echo "pull: $n file(s) this pull wrote changed after its last driver step (pull.sh apply, finish, merge or record): your own edit since the pull's last step, or a step-7 merge made after the last driver run. Nothing was written. If the pull wrote the change (a step-7 merge, or an edit a WORKLIST row sent you to make), run $step so the record takes it; if it is your own edit to a file named above, move that edit aside (stash it, or commit it on the working branch) and re-apply it after the PR merges. Pipeline-state files outside PL_STATE_EXEMPT are never named here; do not revert them. Then re-run $1." >&2
  fi
  refuse "$1-pull-writes-moved" 2
}
# pl_record -- `pull.sh record <dist> <base> <consumer> <theirs> [-- <path>...]`: rewrites this theirs's
# record of the pull's own writes from the work tree, and nothing else. Only on a finished pull (the
# in-flight marker gone) that already holds a record for this theirs; it stamps nothing and runs no
# apply.sh check. Every recorded path whose content moved, and every path pl_writes_unrecorded names
# (`late`: deliver's `unrecorded` refusal paths too), must be named after `--` (else
# `REFUSED record-path-unnamed`, naming them); each named path that moved is appended to
# `<git-dir>/ai-dlc-pull/pull-writes.rerecorded` (header `ai-dlc-pull-rerecorded 1 <theirs>`), which
# deliver discloses as `NOTE pull-writes-rerecorded`.
pl_record() {
  local f th h1 h2 h3 p b now n=0 named nl
  nl="$(printf '\n_')"; nl="${nl%_}"
  named=""
  if [ $# -gt 4 ]; then
    for p in "${@:6}"; do named="$named$nl$p"; done
  fi
  named="$named$nl"
  pl_setup "$1" "$2" "$3" "$4"
  pl_lock_take
  [ ! -e "$CONSUMER/.claude/.ai-dlc-applying" ] && [ ! -L "$CONSUMER/.claude/.ai-dlc-applying" ] || refuse "record-pull-unfinished" 2
  f="$(pl_writes_file)"; th="$(pl_theirs_sha)"
  h1=""; h2=""; h3=""
  [ ! -f "$f" ] || read -r h1 h2 h3 < "$f"
  [ "$h1 $h2 $h3" = "ai-dlc-pull-writes 1 $th" ] || refuse "record-no-record" 2
  sed -n '2,$p' "$f" > "$RUN/pw-check.rows" || refuse "record-read" 2
  : > "$RUN/pw-rerecorded"
  while IFS="$TAB" read -r p b; do
    [ -n "$p" ] || continue
    now="$(pl_writes_blob "$p")"
    [ "$now" = "$b" ] && continue
    case "$named" in
      *"$nl$p$nl"*) printf '%s\n' "$p" >> "$RUN/pw-rerecorded" ;;
      *) echo "NOTE pull-writes-moved $p recorded $b now $now"; n=$((n + 1)) ;;
    esac
  done < "$RUN/pw-check.rows"
  pl_writes_unrecorded "$RUN/pw-check.rows" "$RUN/pw-check.new" late || refuse "record-read" 2
  while IFS= read -r p; do
    [ -n "$p" ] || continue
    case "$named" in
      *"$nl$p$nl"*) printf '%s
' "$p" >> "$RUN/pw-rerecorded" ;;
      *) echo "NOTE pull-writes-moved $p recorded none now $(pl_writes_blob "$p")"; n=$((n + 1)) ;;
    esac
  done < "$RUN/pw-check.new"
  if [ "$n" -gt 0 ]; then
    echo "pull: $n file(s) above changed since the pull's last driver step and were not named. record re-records only the files named after \`--\`, and deliver discloses each one in the PR. Nothing was written. Name each file whose new content belongs in the update (\`pull.sh record <dist> <base> <consumer> <theirs> -- <path>...\`), and move your own edit out of any other file named above. Pipeline-state files outside PL_STATE_EXEMPT are never named here; do not revert them." >&2
    refuse "record-path-unnamed" 2
  fi
  ( pl_writes_record ) > /dev/null 2>&1 || refuse "record-write" 2
  if [ -s "$RUN/pw-rerecorded" ]; then
    pl_rerecorded_add "$RUN/pw-rerecorded" || refuse "record-write" 2
  fi
  echo "NOTE pull-writes-recorded $(($(wc -l < "$f") - 1)) $th"
  exit 0
}
# pl_writes_unfinished -- before a NEW theirs's snapshot: a record for another theirs whose paths are
# still uncommitted (in the status) at their recorded content is an unfinished pull; refuse, naming them.
pl_writes_unfinished() {
  local f th h1 h2 h3 p b n=0
  f="$(pl_writes_file)"; th="$(pl_theirs_sha)"
  [ -f "$f" ] || return 0
  read -r h1 h2 h3 < "$f"
  [ "$h1 $h2" = "ai-dlc-pull-writes 1" ] && [ "$h3" != "$th" ] || return 0
  # A pull whose deliver committed is finished: what is still dirty in its files is the operator's.
  [ "$(cat "$(pl_writes_file).delivered" 2>/dev/null)" != "$h3" ] || return 0
  pl_status_rows "$RUN/pw-unfinished" 0 || refuse "dirty-snapshot" 2
  awk -F'\t' '{print $4}' "$RUN/pw-unfinished.rows" > "$RUN/pw-unfinished.dirty"
  sed -n '2,$p' "$f" > "$RUN/pw-unfinished.rec" || refuse "dirty-snapshot" 2
  while IFS="$TAB" read -r p b; do
    [ -n "$p" ] || continue
    grep -qxF -- "$p" "$RUN/pw-unfinished.dirty" || continue
    [ "$(pl_writes_blob "$p")" = "$b" ] || continue
    echo "NOTE pull-writes-unfinished $p theirs $h3"; n=$((n + 1))
  done < "$RUN/pw-unfinished.rec"
  [ "$n" -eq 0 ] && return 0
  echo "pull: $n file(s) above are still uncommitted at the content the pull to $h3 wrote: that pull is unfinished. Nothing was written. Finish and deliver it (pull.sh finish, then deliver, with its theirs), or discard its writes to those files yourself, then re-run apply." >&2
  refuse "apply-pull-unfinished" 2
}

# --- dry-run ------------------------------------------------------------------------------------
# The `dry-run` invocation's terminal report. Writes only the report (and the git-dir record a plain verify
# keeps); asks nothing.
pl_dry_run() {
  local vrc cc
  pl_stamp_gate dry-run "$@"
  pl_setup "$@"
  pl_timing_open || :
  pl_render
  pl_phase verify
  bash "$R/emit-report.sh" --verify --reuse "$RUN/raw" "$CONSUMER/$REPORT_REL" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" > "$RUN/verify.out" 2> "$RUN/verify.err"
  vrc=$?
  pl_phase_row emit-report.sh
  [ "$vrc" -eq 0 ] || refuse "emit-report-verify" "$vrc"
  pl_phase classify-check
  awk '/^HARD-/ { r = $0; gsub(/[[:space:]]+/, " ", r); if (!(r in s)) { s[r] = 1; print "HARD " r } }' "$RUN/region"
  AI_DLC_PULL_RUN="$RUN" bash "$R/apply.sh" --classify-check "$DIST" "$BASE" "$CONSUMER" "$THEIRS" > "$RUN/classify-check.out" 2> "$RUN/classify-check.err"
  cc=$?
  pl_phase_row apply.sh
  [ "$cc" -eq 0 ] || refuse "classify-check" "$cc"
  awk -F'\t' '$1 == "CLASSIFY-CHECK" && $3 == "FAIL" {print $2}' "$RUN/classify-check.out" | pl_work_classify
  awk -F'\t' '$1 == "CLASSIFY-CHECK" && $3 == "PASS" {print "DECIDE setup-site-merge " $2 " script"}' "$RUN/classify-check.out"
  exit 0
}

# --- apply --------------------------------------------------------------------------------------
# pl_work_classify: a WORK row for each core-relative name on stdin, by its core path: the form the report's `FILE:` line
# takes and map_consumer maps. A name without core/ would key the block's question on a path the project does not have.
pl_work_classify() { awk 'NF { print "WORK classify core/" $0 }'; }
# pl_ask_deletions <apply.out> <theirs-sha> -- a gated deletion is an ASK: its ledger row (first-wins, the committed blob
# as state) holds it open for `finish`; DEL_N counts the unanswered ones, which end the apply at exit 3.
# The family is delete-consumer-modified: an unprovably-pristine copy is that question, asked of the file at the place
# apply.sh judged, the row's fifth column. The question names the core-relative path; a copy at a place that the core name
# does not map to today is named by that place, as the Go updater names it and reads it from this ledger. So it and a file
# at today's place are two questions, and an answer about the one never names the other.
DEL_N=0
pl_ask_deletions() {
  local p d blob cp now row
  DEL_N=0
  awk -F'\t' '$1 == "DECISION" && $2 == "deletion" {print $3 "\t" $5}' "$1" > "$RUN/deletions" || refuse "deletions" 2
  while IFS="$TAB" read -r p cp; do
    [ -n "$p" ] || continue
    now="$(pl_consumer_of "core/$p")"; [ -n "$now" ] || now="$p"
    [ -n "$cp" ] || cp="$now"
    [ "$cp" = "$now" ] || p="$cp"
    # The row says at which place the file stands, where an older layout had another one; the digest and the question keep the name.
    row="$p"; case "$p" in fixtures/*|ci-templates/*|git-hooks/*) row="$cp" ;; esac
    d="$( { printf 'delete-consumer-modified\t%s\n' "$p"; pk_ask_ctx "$DIST" "$THEIRS" "$CONSUMER" "$cp"; } | pk_sha256)" || refuse "deletion-digest" 2
    blob="$(git -C "$CONSUMER" rev-parse -q --verify "HEAD:$cp" 2>/dev/null)" || blob=MISSING
    grep -q "${TAB}${d}${TAB}" "$LEDGER" 2>/dev/null || printf 'delete-consumer-modified\t%s\t%s\t%s\t%s\n' "$row" "$d" "$blob" "$2" >> "$LEDGER"
    ra_recorded "$CONSUMER/$HIST_REL" "$d" "*" delete-consumer-modified "$cp" && continue
    echo "ASK delete-consumer-modified $p $d $(question_of delete-consumer-modified "$p")"
    pl_short_note "$p" "$d"
    DEL_N=$((DEL_N + 1))
  done < "$RUN/deletions"
}
pl_apply() {
  local vrc arc hard br cur ver rows flag=""
  # apply.sh runs with --stamp-at-finish: it never stamps, so `finish` (which forwards
  # --carried-machinery-slice, the flag that advances the skill pair with the rulebook pair) writes
  # the stamp after its tree check against this same <base>. The flag is still passed here so the
  # apply's own withheld row names the finish command with it.
  if [ "${1:-}" = --carried-machinery-slice ]; then flag="$1"; shift; fi
  [ $# -eq 4 ] || usage
  echo "APPLY-STARTED pid=$$"
  pl_stamp_gate apply "$@"
  pl_setup "$@"
  pl_lock_take
  # Before the first write this apply makes (the decisions epoch, the render, the region record).
  pl_dirty_snapshot || refuse "dirty-snapshot" 2
  pl_decisions_epoch || refuse "decisions-epoch" 2
  PL_SEED=""; [ ! -d "$GD/ai-dlc-pull/refused-raw" ] || PL_SEED="$GD/ai-dlc-pull/refused-raw"
  if pl_timing_open; then echo "TIMING $AI_DLC_PULL_TIMING"; fi
  pl_render
  # The driver's FIRST render of this apply replaces a bare-run or old-format approved-region record
  # (emit-report.sh --pull-record), before the union gate reads it; a record an earlier apply round
  # wrote stays first-wins.
  pl_phase verify
  bash "$R/emit-report.sh" --pull-record --verify --reuse "$RUN/raw" "$CONSUMER/$REPORT_REL" "$DIST" "$BASE" "$CONSUMER" "$THEIRS" > "$RUN/verify.out" 2> "$RUN/verify.err"
  vrc=$?
  pl_phase_row emit-report.sh
  [ "$vrc" -eq 0 ] || refuse "emit-report-verify" "$vrc"
  pl_classify_ledger
  pl_print_asks
  hard="$(awk '/^HARD-/ { r = $0; gsub(/[[:space:]]+/, " ", r); if (!(r in s)) { s[r] = 1; print "HARD " r } }' "$RUN/region")"
  [ -z "$hard" ] || printf '%s\n' "$hard"
  if [ -n "$hard" ]; then
    # The files the HARD rows' remedies write are the pull's: recorded for a theirs change before the next round.
    awk '/^HARD-/ && $2 != "" { print $2 }' "$RUN/region" > "$RUN/hard-remedies.raw" \
      && while IFS= read -r p; do printf '%s\n' "$p"; map_consumer "core/$p" || :; done < "$RUN/hard-remedies.raw" > "$RUN/hard-remedies.add" \
      && pl_hr_add "$RUN/hard-remedies.add" \
      || pl_hr_lost "pull: the hard-remedies record could not be written; a remedy made before a theirs change may be left out of deliver's commit"
    pl_refused_persist || echo "NOTE store-not-saved $PL_WHY"
  fi
  if [ "$ASK_N" -gt 0 ] || [ -n "$hard" ]; then exit 3; fi
  # THE BRANCH (SKILL.md step 6): every write lands on an `ai-dlc-update/*` branch cut off the
  # current branch; a resolution round already on one stays there.
  cur="$(git -C "$CONSUMER" symbolic-ref -q --short HEAD 2>/dev/null)" || cur=""
  case "$cur" in
    ai-dlc-update/*) ;;
    *) ver="$(git -C "$DIST" show "${THEIRS}:VERSION" 2>/dev/null | tr -d '[:space:]')"
       br="ai-dlc-update/${ver:-$(git -C "$DIST" rev-parse --short "$THEIRS" 2>/dev/null)}-reconcile-$(date -u +%Y%m%dT%H%M%SZ)"
       git -C "$CONSUMER" checkout -q -b "$br" 2>"$RUN/branch.err" || refuse "branch" "$?" ;;
  esac
  pl_writes_arm apply
  pl_phase apply.sh
  AI_DLC_PULL_RUN="$RUN" bash "$R/apply.sh" --stamp-at-finish ${flag:+"$flag"} "$DIST" "$BASE" "$CONSUMER" "$THEIRS" > "$RUN/apply.out" 2> "$RUN/apply.err"
  arc=$?
  pl_phase_row apply.sh
  if grep -q '^ASK-UNANSWERED' "$RUN/apply.err"; then
    awk -F'\t' '$1 == "ASK-UNANSWERED" {print $2 "\t" $3 "\t" $4}' "$RUN/apply.err" > "$RUN/apply.asks" || refuse "apply-asks" 2
    while IFS="$TAB" read -r f p d; do
      p="$(pl_ask_name "$f" "$p")"
      echo "ASK $f $p $d $(question_of "$f" "$p")"
      pl_short_note "$p" "$d"
    done < "$RUN/apply.asks"
    exit 3
  fi
  [ "$arc" -eq 0 ] || refuse "apply" "$arc"
  rm -rf "$GD/ai-dlc-pull/refused-raw"
  # THE LAST REUSE SITE HAS RUN: decision rows may now reach the tracked file.
  awk -F'\t' '$1 == "WORKLIST" && $2 == "semantic-merge" {print $3}' "$RUN/apply.out" | pl_work_classify
  pl_ask_deletions "$RUN/apply.out" "$(pl_theirs_sha)"
  awk -F'\t' '($1 == "WORKLIST" && $2 != "semantic-merge") || ($1 == "DECISION" && $2 != "deletion") {print "DECIDE " $2 " " ($3 == "" ? "-" : $3) " pending"}' "$RUN/apply.out"
  awk -F'\t' '$1 == "NOTE" && $2 == "relocate-kept" {print $1 " " $2 " " $3 " " $4}' "$RUN/apply.out"
  awk -F'\t' '{print "DECIDE " $1 " " $2 " " $5}' "$RUN/decisions.tsv"
  # HOOK pre-gate-repair (H-X1), after apply and before deliver: report-only rows, then the flush.
  pl_phase pre-gate-repair
  pl_hook_pre_gate_repair
  pl_phase_row pre-gate-repair
  pl_flush_decisions || refuse "decisions-write" 2
  # apply.sh deferred the stamp (its stderr `STAMP-DEFERRED` line): the finish, with this <base>, writes it.
  if grep -q '^STAMP-DEFERRED' "$RUN/apply.err"; then
    echo "NEXT pull.sh finish${flag:+ $flag} $DIST $BASE $CONSUMER $THEIRS"
  fi
  [ "$DEL_N" -eq 0 ] || exit 3
  exit 0
}
# pl_hook_pre_gate_repair -- BL-819's pre-gate repair, REPORT-ONLY: it never blocks and never moves the
# exit code. It runs the consumer's installed escalation-status validator from the project root on
# docs/escalations/pending.md, as the gates do (row `2c` of each gate's gates/<gate-id>.arms, run by
# gate-run.sh arms at gate entry), and turns each
# `STATUSLESS <path>:<line> <header>` line and each `OUT-OF-VOCAB <path>:<line> '<tok>' <header>` line into
# one `WORKLIST pre-gate-repair <path>:<line> <header>` row and one decisions row, so the PR body carries it.
# Rows key on those lines, never on the exit. It SKIPs (one `SKIP pre-gate-repair <reason>` line, no row)
# when the validator is absent, lacks the `STATUSLESS-ENTRY` signature (an engine that predates it), or
# exits anything but 0 or 1. A validator with STATUSLESS-ENTRY but without the `OUT-OF-VOCAB` signature
# gives one `SKIP pre-gate-repair the installed validator predates OUT-OF-VOCAB` line and STATUSLESS rows only.
pl_hook_pre_gate_repair() {
  local v="scripts/ai-dlc/validate-escalation-status-vocabulary.sh" pend="docs/escalations/pending.md" n rc vocab term loc hdr tok oov seen=" "
  [ -f "$CONSUMER/$v" ] || { echo "SKIP pre-gate-repair the validator is not installed ($v)"; return 0; }
  n="$(grep -c 'STATUSLESS-ENTRY' "$CONSUMER/$v")" || n=0
  [ "$n" -gt 0 ] || { echo "SKIP pre-gate-repair the installed validator predates STATUSLESS-ENTRY"; return 0; }
  oov="$(grep -c 'OUT-OF-VOCAB' "$CONSUMER/$v")" || oov=0
  [ "$oov" -gt 0 ] || echo "SKIP pre-gate-repair the installed validator predates OUT-OF-VOCAB"
  ( cd "$CONSUMER" && bash "$v" "$pend" ) > "$RUN/pgr.out" 2> "$RUN/pgr.err" < /dev/null
  rc=$?
  case "$rc" in 0|1) ;; *) echo "SKIP pre-gate-repair the validator exited $rc"; return 0 ;; esac
  # The tokens an entry is authored with (escalations.md's `**Status:**` line) and resolved with (its
  # `**Terminal statuses**` line): the two lines the validator reads its closed set from.
  vocab="$(awk '/^\*\*Status:\*\*/ { s = $0; sub(/^\*\*Status:\*\*[[:space:]]*/, "", s); gsub(/`/, "", s); print s; exit }' \
            "$CONSUMER/.claude/skills/ai-dlc/escalations.md" 2>/dev/null)"
  [ -n "$vocab" ] || vocab="a token from the \`**Status:**\` line of .claude/skills/ai-dlc/escalations.md"
  term="$(awk '/^\*\*Terminal statuses\*\*/ { s = $0; sub(/^[^:]*:[[:space:]]*/, "", s); gsub(/`/, "", s); print s; exit }' \
            "$CONSUMER/.claude/skills/ai-dlc/escalations.md" 2>/dev/null)"
  [ -n "$term" ] || term="a token from the \`**Terminal statuses**\` line of .claude/skills/ai-dlc/escalations.md"
  # The offender line is `STATUSLESS <path>:<line> <header>` or `OUT-OF-VOCAB <path>:<line> '<tok>' <header>`,
  # or the same behind a leading `FAIL: ` (on either stream); all parse. Dedup on <path>:<line> spans both.
  cat "$RUN/pgr.out" "$RUN/pgr.err" > "$RUN/pgr.lines" 2>/dev/null
  while read -r n loc hdr; do
    if [ "$n" = "FAIL:" ]; then n="${loc}"; loc="${hdr%% *}"; hdr="${hdr#* }"; fi
    [ -n "$loc" ] || continue
    case "$n" in
      STATUSLESS) ;;
      OUT-OF-VOCAB) [ "$oov" -gt 0 ] || continue; tok="${hdr%% *}"; tok="${tok#\'}"; tok="${tok%\'}"; hdr="${hdr#* }" ;;
      *) continue ;;
    esac
    case "$seen" in *" $loc "*) continue ;; esac; seen="$seen $loc "
    echo "WORKLIST pre-gate-repair $loc $hdr"
    if [ "$n" = STATUSLESS ]; then
      printf '%s\t%s\t%s\t%s\t%s\t%s\n' pre-gate-repair "$loc" "-" script worklist \
        "dated escalation entry ${hdr} has no **Status:** field and fails the planning gate; add a \`**Status:** <token>\` line under it, the token one of: ${vocab}" >> "$RUN/decisions.tsv"
    elif [ "$tok" = "(none)" ]; then
      printf '%s\t%s\t%s\t%s\t%s\t%s\n' pre-gate-repair "$loc" "-" script worklist \
        "escalation entry ${hdr} carries no token after Status: and fails the planning gate; add a token after Status:, one of the \`**Status:**\` line (${vocab}) or the \`**Terminal statuses**\` line (${term}) of escalations.md" >> "$RUN/decisions.tsv"
    else
      printf '%s\t%s\t%s\t%s\t%s\t%s\n' pre-gate-repair "$loc" "-" script worklist \
        "escalation entry ${hdr} carries the out-of-vocabulary status '${tok}' and fails the planning gate; replace '${tok}' with one of the \`**Status:**\` line (${vocab}) or the \`**Terminal statuses**\` line (${term}) of escalations.md" >> "$RUN/decisions.tsv"
    fi
  done < "$RUN/pgr.lines"
  return 0
}

# --- finish -------------------------------------------------------------------------------------
pl_finish() {
  local flag="" frc f p d n
  if [ "${1:-}" = --carried-machinery-slice ]; then flag="$1"; shift; fi
  [ $# -eq 4 ] || usage
  pl_setup "$@"
  pl_lock_take
  # Classify blocks written since the apply join the ledger. apply.sh --finish owns the ledger check
  # (every row pending or answered before the stamp, exit 3 otherwise), so a bare --finish runs it too.
  pl_classify_ledger
  pl_writes_arm finish
  # The run directory carries an answer given since the apply into this pull's decisions file (apply.sh pr_decide).
  AI_DLC_PULL_RUN="$RUN" bash "$R/apply.sh" --finish ${flag:+"$flag"} "$DIST" "$BASE" "$CONSUMER" "$THEIRS" > "$RUN/finish.out" 2> "$RUN/finish.err"
  frc=$?
  if [ "$frc" -eq 3 ] && grep -q '^ASK-UNANSWERED' "$RUN/finish.err"; then
    awk -F'\t' '$1 == "ASK-UNANSWERED"' "$RUN/finish.err" >&2
    awk -F'\t' '$1 == "ASK-UNANSWERED" {print $2 "\t" $3 "\t" $4}' "$RUN/finish.err" > "$RUN/finish.asks" || refuse "finish-asks" 2
    while IFS="$TAB" read -r f p d; do
      p="$(pl_ask_name "$f" "$p")"
      echo "ASK $f $p $d $(question_of "$f" "$p")"
      pl_short_note "$p" "$d"
    done < "$RUN/finish.asks"
    exit 3
  fi
  [ "$frc" -eq 0 ] || refuse "apply-finish" "$frc"
  # A WORKLIST row before apply.sh's first `restamp*` row is a finish check that withholds the
  # stamp; one after it is an advisory row (hook registration, transient ignore, agent
  # definitions, taught schema), printed after the stamp and never holding it.
  awk -F'\t' 'index($2, "restamp") == 1 {s = 1} $1 == "WORKLIST" {print "DECIDE " $2 " " ($3 == "" ? "-" : $3) (s ? " advisory" : " withheld")}' "$RUN/finish.out"
  pl_flush_decisions || refuse "decisions-write" 2
  if awk -F'\t' 'index($2, "restamp") == 1 {s = 1} $1 == "WORKLIST" && !s {f = 1} END {exit !f}' "$RUN/finish.out"; then
    n="$(grep -c "^WORKLIST${TAB}finish-declared-missing${TAB}" "$RUN/finish.out")" || n=0
    if [ "$n" -gt 0 ]; then n="$n declared core file(s) missing; "; else n=""; fi
    echo "pull: ${n}the full text of each withheld row, with its remedy, is in $RUN/finish.out" >&2
    exit 3
  fi
  exit 0
}

# --- merge (override drift) ---------------------------------------------------------------------
# readopt-override.sh --merge, recorded: a clean merge is a SCRIPT decision row; a conflict hunk joins
# the ask ledger and prints its ASK row. A pointer-stub refusal (OVERRIDE-SHADOWS-POINTER-STUB) prints
# readopt-override's row line on stdout and its remedy lines on stderr, verbatim, and exits 3: an
# operator edit is pending, nothing was written, and no decision row is recorded.
pl_merge() {
  local ovr="${5:-}" rel rc d
  [ -n "$ovr" ] || usage
  pl_setup "$1" "$2" "$3" "$4"
  pl_lock_take
  case "$ovr" in /*) rel="${ovr#"$CONSUMER"/}" ;; *) rel="$ovr"; ovr="$CONSUMER/$ovr" ;; esac
  # Before this theirs's first apply no snapshot tells the operator's dirty files from the pull's: a record written now
  # would name every one of them, and a first apply at a newer theirs would read them as an unfinished pull.
  [ "$(sed -n 1p "$GD/ai-dlc-pull/dirty-snapshot" 2>/dev/null | awk '{print $3}')" != "$(pl_theirs_sha)" ] || pl_writes_arm merge
  bash "$R/readopt-override.sh" "$DIST" "$THEIRS" "$CONSUMER" "$ovr" --merge > "$RUN/merge.out" 2> "$RUN/merge.err"
  rc=$?
  if [ "$rc" -eq 0 ]; then
    echo "DECIDE override-drift $rel merged"
    printf '%s\t%s\t%s\t%s\t%s\t%s\n' override-drift "$rel" "$(git hash-object --no-filters -- "$ovr" 2>/dev/null)" script merged "readopt-override.sh --merge: clean 3-way merge" >> "$RUN/decisions.tsv"
    pl_flush_decisions || refuse "decisions-write" 2
    exit 0
  fi
  if [ "$rc" -eq 1 ] && grep -q '^REFUSED  [^ ]*: OVERRIDE-SHADOWS-POINTER-STUB ' "$RUN/merge.err"; then
    grep '^REFUSED  [^ ]*: OVERRIDE-SHADOWS-POINTER-STUB ' "$RUN/merge.err" || refuse "merge-relay" 2
    grep -v '^REFUSED  [^ ]*: OVERRIDE-SHADOWS-POINTER-STUB ' "$RUN/merge.err" >&2
    exit 3
  fi
  if [ "$rc" -eq 1 ] && grep -q 'CONFLICT' "$RUN/merge.err" && grep -q '^<<<<<<< ' "$ovr"; then
    # readopt-override.sh already appended the ledger row; the same writer, first-wins, names its digest.
    d="$(pk_conflict_ledger "$CONSUMER" "$ovr" "$(pl_theirs_sha)")" || refuse "merge-ledger" 2
    echo "ASK conflict-hunk $rel $d $(question_of conflict-hunk "$rel")"
    exit 3
  fi
  refuse "readopt-override" "$rc"
}

# --- register-drift (HARD-UNREGISTERED-CORE-DRIFT's remedy) -------------------------------------
# register-drift.sh --apply, relayed verbatim (stdout, stderr, exit). The files its own REGISTERED, EXTENSION and
# `core reverted:` lines name join the hard-remedies record; it arms no record of the pull's writes.
pl_register_drift() {
  local rc
  pl_setup "$1" "$2" "$3" "$4"
  bash "$R/register-drift.sh" "$DIST" "$BASE" "$CONSUMER" "$5" --apply > "$RUN/register-drift.out" 2> "$RUN/register-drift.err"
  rc=$?
  cat "$RUN/register-drift.out"; cat "$RUN/register-drift.err" >&2
  [ "$rc" -eq 0 ] || exit "$rc"
  sed -n -e 's/^REGISTERED  *//p' -e 's/^EXTENSION  *\([^ ]*\)  (.*$/\1/p' -e 's/^  core reverted: \(.*\) restored to .*$/\1/p' \
    "$RUN/register-drift.out" > "$RUN/register-drift.paths"
  [ -s "$RUN/register-drift.paths" ] && pl_hr_add "$RUN/register-drift.paths" \
    || pl_hr_lost "pull: the files register-drift.sh wrote could not join the hard-remedies record; a theirs change before the next apply may leave them out of deliver's commit" "$RUN/register-drift.paths"
  exit 0
}

# --- deliver (SKILL.md step 8's mechanical part: commit, push, PR) --------------------------------
# On an `ai-dlc-update/*` branch only. Never `gh pr merge`, never the RETURN PROCEDURE: both stay with
# the model. Staging is by explicit pathspec, one path at a time, never `git add -A` or `git add .`.
SKILL_BRANCH_RE='^ai-dlc-update/([0-9]+\.[0-9]+\.[0-9]+-reconcile-|self-update-|untangle-)'
pl_cut_from() { # <consumer> <branch> -> the branch it was cut from, by HEAD's reflog (SKILL.md step 1)
  git -C "$1" reflog --format=%gs 2>/dev/null \
    | awk -v s=" to $2" 'index($0, "checkout: moving from ") == 1 && length($0) > length(s) && substr($0, length($0) - length(s) + 1) == s' \
    | tail -1 | awk -v s=" to $2" '{ x = substr($0, length("checkout: moving from ") + 1); print substr(x, 1, length(x) - length(s)) }'
}
# pl_deliver_select -- `$RUN/deliver.sel`, the status rows deliver commits. A changed path is taken
# when it is in the always-stage set (the report, the decisions file, the answers history, the
# push-candidate ledger and its archive, the layer-adjudication register, the stamp, the
# pull-artifacts record's paths, this pull's reconcile log), or this pull's own record names it,
# exactly (RESOLVED/DECISION/WORKLIST rows of its runs' apply.out and finish.out, column 2 of the
# decisions file and of the ask ledger), or it was dirty at the snapshot and its index blob moved
# since, or it was clean at the snapshot and is not under the pipeline-state tree (a schema name under
# the schema's root, less PL_STATE_EXEMPT) and is not an untracked path the snapshot's ignored sidecar
# covers (an exact `!!` entry, or a `!!` directory above it; one deliver NOTE counts them, and
# `$RUN/deliver.ignored` lists them). A file created after the snapshot under a FILE-level ignore
# pattern the pull then drops is not covered; one under a matched DIRECTORY is. A state-tree path outside
# PL_STATE_EXEMPT, clean at the snapshot, is a hook's or the operator's write, not the pull's. A changed path left out that
# an OWED row of this theirs names is counted by one deliver NOTE, and `$RUN/deliver.stateskip` lists each;
# the row is a report's input only: it never joins `$RUN/deliver.keep` and never selects a file. Anything else is the
# operator's: a hook appending to a file that was already dirty, an untracked file, a staged entry. A
# rename pair is taken or left whole. No snapshot for this theirs (a pull begun under an older
# engine): every changed path, and one NOTE line. Without the schema or jq: the state filter is off,
# and one NOTE line.
# AN OVERRIDE RESOLVED FOR THIS PULL is taken as well, when its row of the override record is live and `stamped` and that row's
# change is in the file now, whatever the snapshot's overrides sidecar says of it; a `left` one only where the change comes
# out of the file cleanly, and what is then left of the file is its merge base. So is a `taken` one retired and gone from
# the worktree. `$RUN/deliver.hold` lists every other one the sidecar or a `stamped` or `unsure` row names on a file dirty
# at the snapshot, one already committed (its row no longer live) included, and each file of the project's own at a core name of ours: it is never taken, whatever else names it, and its staged entry stays as it is. Nor is an override HEAD did not have when the
# pull began (untracked, added or renamed); `$RUN/deliver.ovrnew` lists each one a row names.
# pl_deliver_merge commits a keep-selected path dirty at the snapshot as the pull's change only (base
# the snapshot's worktree blob, or `$RUN/deliver.ovrbase`'s, ours HEAD, theirs the worktree, all three in repository form); the
# operator's own edit comes back as an unstaged diff, and what they had staged stays staged (pl_deliver_commit).
# Where that cannot be done (the merge overlaps, or the pre-pull content was not recorded) deliver
# REFUSES, naming the paths, unless the operator named the path with `--whole`: then it is committed
# whole, the operator's edit in it, and a deliver NOTE says so. Staging never stands in for `--whole`.
# Always-stage and pull-artifacts paths are committed whole. A settings-merge key the operator also
# set, where user wins, leaves the template's key out of the commit.
# PL_STATE_EXEMPT: the schema's artifact directories, whose files a pull's WORKLIST row can order repaired. HAND-WRITTEN: no
# schema field yields the set. `transient` cannot: of the schema's 61 entries 22 are `transient: false`; 6 of those are the
# directories below, and 16 must stay filtered (15 files hooks, gates or the operator write, and gate-adjudication, whose verdicts a gate
# writes). A new schema name is filtered until it is added here.
PL_STATE_EXEMPT="ai-dlc-update implementation-artifacts planning-artifacts party-mode party-mode-transcripts specs"
# pl_always_stage <theirs sha> -- the always-stage set, then the pull-artifacts record's paths when
# it is this theirs's; one path per line. deliver commits them whole; the pull-writes record omits them.
pl_always_stage() {
  local pa="$GD/ai-dlc-pull/pull-artifacts"
  printf '%s\n' "$REPORT_REL" "$DECISIONS_REL" "_bmad-output/ai-dlc-update/push-candidate-ledger.md" ".claude/.ai-dlc-version" \
    "$HIST_REL" "_bmad-output/ai-dlc-update/push-candidate-ledger.archive.md" "$BMAD_DIGEST_REL" \
    "$PK_REGISTER_REL"
  [ -f "$pa" ] && [ "$(sed -n 1p "$pa")" = "ai-dlc-pull-artifacts 1 $1" ] && sed -n '2,$p' "$pa"
  return 0
}
# pl_dnote <line> -- a deliver NOTE: printed, and kept in $RUN/deliver.notes for the commit message and the PR body.
pl_dnote() { echo "$1"; echo "$1" >> "$RUN/deliver.notes"; }
pl_deliver_select() {
  : > "$RUN/deliver.notes"
  local snap="$GD/ai-dlc-pull/dirty-snapshot" th k h1 h2 h3 h4 sch why="" o x h st s w r rc
  pl_status_rows "$RUN/deliver" 0 || return 1
  pl_go_tree || { pl_go_unread; return 1; }
  th="$(pl_theirs_sha)"
  h1=""; h2=""; h3=""; h4=""
  [ ! -f "$snap" ] || read -r h1 h2 h3 h4 < "$snap"
  case "$h1 $h2 $h3" in
    "ai-dlc-dirty-snapshot 1 $th"|"ai-dlc-dirty-snapshot 2 $th") ;;
    *)
    echo "NOTE deliver-no-snapshot no dirty snapshot is recorded for this theirs (an apply begun under an earlier engine); every changed path is committed"
    cp "$RUN/deliver.rows" "$RUN/deliver.sel"
    rm -f "$RUN/deliver.strong"
    return ;;
  esac
  : > "$RUN/deliver.state"; : > "$RUN/deliver.ledgers"
  sch="$CONSUMER/.claude/schemas/pipeline-state-paths.json"
  [ -f "$sch" ] || sch="$CONSUMER/core/schemas/pipeline-state-paths.json"
  if [ ! -f "$sch" ]; then why="no $CONSUMER/.claude/schemas/pipeline-state-paths.json"
  elif ! command -v jq >/dev/null 2>&1; then why="no jq"
  else
    # deliver.state: every schema name outside PL_STATE_EXEMPT; the isstate of deliver's third disjunct, of pl_writes_unrecorded
    # and of pl_deliver_merge read it. deliver.ledgers: every ledger file of every
    # entry, an exempt tree's included; only pl_writes_unrecorded reads it, so deliver still commits a ledger clean at the snapshot.
    jq -er --arg ex "$PL_STATE_EXEMPT" '($ex | split(" ")) as $e | .root as $r | select($r | type == "string")
      | .paths[].name | select(. as $n | ($e | map(. == $n) | any) | not) | $r + "/" + .' "$sch" > "$RUN/deliver.state" 2>>"$RUN/deliver.err" \
      && [ -s "$RUN/deliver.state" ] || { why="jq could not read the state names from $sch"; : > "$RUN/deliver.state"; }
    if [ -z "$why" ] && ! jq -er '.root as $r | select($r | type == "string") | .paths[] | .name as $pn | (.ledgers // [])[] | $r + "/" + $pn + "/" + .name' "$sch" > "$RUN/deliver.ledgers" 2>>"$RUN/deliver.err"; then
      : > "$RUN/deliver.ledgers"
    fi
  fi
  [ -z "$why" ] || pl_dnote "NOTE deliver-state-unfiltered $why -- pipeline state files changed since the first apply may be in this commit"
  : > "$RUN/deliver.strong.raw"; : > "$RUN/deliver.weak.raw"
  pl_always_stage "$th" >> "$RUN/deliver.strong.raw"
  pl_run_outs "$GD" \
    | awk -F'\t' -v sf="$RUN/deliver.strong.raw" -v wf="$RUN/deliver.weak.raw" '
        $1 == "NOTE" && $2 == "reconcile-log-name" { print $3 >> sf }
        $1 == "RESOLVED" || $1 == "DECISION" || $1 == "WORKLIST" { print $3 >> wf }'
  { awk -F'\t' 'NR > 1 {print $2}' "$CONSUMER/$DECISIONS_REL" 2>/dev/null
    awk -F'\t' '{print $2}' "$LEDGER" 2>/dev/null; } >> "$RUN/deliver.weak.raw"
  # The overrides sidecar counts only when its header is this snapshot's theirs and run.
  : > "$RUN/deliver.ovr"; : > "$RUN/deliver.ovrnew"; : > "$RUN/deliver.hold"
  if [ -f "$snap.overrides" ] && [ "$(sed -n 1p "$snap.overrides")" = "ai-dlc-dirty-overrides 1 $h3 $h4" ]; then sed -n '2,$p' "$snap.overrides" > "$RUN/deliver.ovr"; fi
  pk_ovr_live "$CONSUMER" "$GD" > "$RUN/deliver.ovrlive"
  # One row per override to judge: `<path> <O> <X> <HEAD blob> <state> <taken|left|late|->`. Each `taken` or `left` sidecar
  # row; each other file dirty at the snapshot and now with a live `stamped` or `unsure` row (`-`); and each `late` row with
  # no such row. State `-`: the record holds no live row, as after a commit of the path: what a commit could take is in HEAD.
  awk -F'\t' -v OFS='\t' -v fs="$snap" -v fo="$RUN/deliver.ovr" -v fr="$RUN/deliver.rows" '
    FILENAME == fs { if (FNR > 1) d[$4] = 1; next } FILENAME == fo { if ($2 == "late") lt[$1] = 1; else s[$1] = $2; next } FILENAME == fr { now[$4] = 1; next }
    $1 in s { print $1, $2, $3, $4, $5, s[$1]; seen[$1] = 1; next }
    ($1 in d) && ($1 in now) && ($5 == "stamped" || $5 == "unsure") { print $1, $2, $3, $4, $5, "-"; seen[$1] = 1; next }
    $5 == "retired" { seen[$1] = 1 }
    END { for (p in lt) if (!(p in s)) s[p] = "late"
      for (p in s) if (!(p in seen)) print p, "-", "-", "-", "-", s[p] }' "$snap" "$RUN/deliver.ovr" "$RUN/deliver.rows" "$RUN/deliver.ovrlive" > "$RUN/deliver.ovrjudge"
  # `$RUN/deliver.ovrlate`: `<path> <state> <HEAD blob>`, those the sidecar does not judge that a NOTE names: a `stamped` one
  # whose change is not in the file is held without one. `$RUN/deliver.ovrbase`:
  # `<path> <blob>`, the merge base of a `left` one taken after all.
  : > "$RUN/deliver.ovrlate"; : > "$RUN/deliver.ovrbase"
  while IFS="$TAB" read -r k o x h st s; do
    why=hold
    if [ "$st" = retired ]; then [ "$s" != taken ] || [ -e "$CONSUMER/$k" ] || why=take
    elif [ "$st" = stamped ] && [ "$h" != - ] && [ "$o" != "?" ] && [ -f "$CONSUMER/$k" ] \
         && w="$(git -C "$CONSUMER" hash-object -w --no-filters -- "$k" 2>/dev/null)"; then
      r="$(pk_merge3 "$CONSUMER" "$w" "$x" "$o")"; rc=$?
      if [ "$rc" = 0 ] && [ "$r" != "$w" ]; then
        why=take; [ "$s" != left ] || printf '%s\t%s\n' "$k" "$r" >> "$RUN/deliver.ovrbase"
      elif [ "$rc" = 1 ] && [ "$s" != left ] && ! pk_ovr_unstamped "$CONSUMER" "$w" "$o" "$x"; then why=take; fi
    fi
    if [ "$why" = take ]; then printf '%s\n' "$k" >> "$RUN/deliver.weak.raw"; else printf '%s\n' "$k" >> "$RUN/deliver.hold"; fi
    [ "$s" = - ] && { [ "$why" = take ] || [ "$st" = unsure ]; } && printf '%s\t%s\t%s\n' "$k" "$st" "$h" >> "$RUN/deliver.ovrlate"
  done < "$RUN/deliver.ovrjudge"
  # A row may name a core-relative path, `scripts/x.sh` for core/scripts/x.sh: the pull's file is then its consumer path
  # ALONE, because the project may hold a file of its own at the name as written. deliver.corenames: every path either release
  # holds, and, for one as it stands under core/, that path less `core/`. The one row that names the old place itself is
  # relocate-move, and only while nothing stands there: a file there now was put back, or is another. A file that does stand
  # at such a name, or that apply.sh kept (relocate-kept), is held: one that is staged or edited after the apply too.
  # No file of the pull's is held by this: no path under core/ is, less `core/`, a path that map_consumer gives.
  { git -C "$DIST" -c core.quotePath=false ls-tree -r --name-only "$BASE" -- core/ \
      && git -C "$DIST" -c core.quotePath=false ls-tree -r --name-only "$THEIRS" -- core/; } > "$RUN/deliver.corels" 2>>"$RUN/deliver.err" && [ -s "$RUN/deliver.corels" ] \
    || { echo "pull: the files under core/ of the two releases could not be listed from $DIST, so which names are the project's own is not known: $(tail -1 "$RUN/deliver.err" 2>/dev/null)" >&2; return 1; }
  awk '{ if (!s[$0]++) print; sub(/^core\//, ""); if (!s[$0]++) print }' "$RUN/deliver.corels" > "$RUN/deliver.corenames" || return 1
  # The status of pl_run_outs is not read: it is not 0 where a run has no finish.out.
  pl_run_outs "$GD" > "$RUN/deliver.outs"
  awk -F'\t' '$1 == "RESOLVED" && $2 == "relocate-move" { print $3 }' "$RUN/deliver.outs" > "$RUN/deliver.oldgone" || return 1
  awk -v fc="$RUN/deliver.corenames" 'FILENAME == fc { c[$0] = 1; next } !($0 in c)' "$RUN/deliver.corenames" "$RUN/deliver.weak.raw" > "$RUN/deliver.weak.own" || return 1
  while IFS= read -r k; do
    [ -e "$CONSUMER/$k" ] || [ -L "$CONSUMER/$k" ] || printf '%s\n' "$k" >> "$RUN/deliver.weak.own"
  done < "$RUN/deliver.oldgone"
  { awk -F'\t' '$1 == "NOTE" && $2 == "relocate-kept" { print $3 }' "$RUN/deliver.outs" \
      && awk -v fc="$RUN/deliver.corenames" 'FILENAME == fc { c[$0] = 1; next } $0 in c' "$RUN/deliver.corenames" "$RUN/deliver.weak.raw"; } > "$RUN/deliver.theirown" || return 1
  while IFS= read -r k; do
    [ ! -e "$CONSUMER/$k" ] && [ ! -L "$CONSUMER/$k" ] || printf '%s\n' "$k" >> "$RUN/deliver.hold"
  done < "$RUN/deliver.theirown"
  : > "$RUN/deliver.keep"; : > "$RUN/deliver.strong"
  while IFS= read -r k; do
    [ -n "$k" ] || continue
    { printf '%s\n' "$k"; map_consumer "core/$k"; } | tee -a "$RUN/deliver.strong" >> "$RUN/deliver.keep"
  done < "$RUN/deliver.strong.raw"
  while IFS= read -r k; do
    [ -n "$k" ] || continue
    map_consumer "core/$k" >> "$RUN/deliver.keep"
  done < "$RUN/deliver.weak.raw"
  cat "$RUN/deliver.weak.own" >> "$RUN/deliver.keep" || return 1
  # The ignored sidecar counts only when its header is this snapshot's theirs and run; otherwise the filter is off.
  : > "$RUN/deliver.ign"; : > "$RUN/deliver.ignored"
  if [ -f "$snap.ignored" ] && [ "$(sed -n 1p "$snap.ignored")" = "ai-dlc-dirty-ignored 1 $h3 $h4" ]; then
    sed -n '2,$p' "$snap.ignored" | awk 'substr($0, 1, 3) == "!! " { print substr($0, 4) }' > "$RUN/deliver.ign"
  fi
  awk -F'\t' -v fs="$snap" -v fk="$RUN/deliver.keep" -v fst="$RUN/deliver.state" -v fig="$RUN/deliver.ign" -v fio="$RUN/deliver.ignored" -v fon="$RUN/deliver.ovrnew" -v fho="$RUN/deliver.hold" -v fgo="$RUN/deliver.gosame" '
    function isnew(p) { return sxy[p] ~ /^([?ARC]|.[RC])/ && p ~ /^\.claude\/skills\/[^\/]+\/overrides\// }
    function isstate(p,   i) { for (i = 0; i < ns; i++) if (p == st[i] || index(p, st[i] "/") == 1) return 1; return 0 }
    function ign(p,   i) { if (p in ig) return 1
      for (i = 1; i < length(p); i++) if (substr(p, i, 1) == "/" && (substr(p, 1, i) in ig)) return 1
      return 0 }
    FILENAME == fs { if (FNR > 1) { insnap[$4] = 1; sxy[$4] = $1; sidx[$4] = $2; sp = $5; sub(/o$/, "", sp); spair[$4] = sp } next }
    FILENAME == fk { keep[$0] = 1; next }
    FILENAME == fst { st[ns++] = $0; next }
    FILENAME == fig { ig[$0] = 1; next }
    FILENAME == fho { hold[$0] = 1; next }
    FILENAME == fgo { gotree[$0] = 1; next }   # a file of the Go tree as the release ships it, though ignored then, belongs to the pull
    FNR == 1 { pass++ }
    pass == 1 {
      if (isnew($4)) { if ($4 in keep) print $4 > fon; next }
      if ($4 in hold) next
      if (($4 in keep) || (($4 in insnap) && $2 != sidx[$4]) || (!($4 in insnap) && !isstate($4) && !($1 == "??" && ign($4) && !($4 in gotree)))) {
        sel[$4] = 1
        cp = $5; sub(/o$/, "", cp); if (cp != "-") gc[cp] = 1
        if (($4 in spair) && spair[$4] != "-") gs[spair[$4]] = 1
      } else if ($1 == "??" && !($4 in insnap) && !isstate($4) && ign($4)) print $4 > fio
      next
    }
    isnew($4) || ($4 in hold) { next }
    { cp = $5; sub(/o$/, "", cp)
      if (($4 in sel) || (cp != "-" && (cp in gc)) || (($4 in spair) && spair[$4] != "-" && (spair[$4] in gs))) print }' \
    "$snap" "$RUN/deliver.keep" "$RUN/deliver.state" "$RUN/deliver.ign" "$RUN/deliver.hold" "$RUN/deliver.gosame" "$RUN/deliver.rows" "$RUN/deliver.rows" > "$RUN/deliver.sel" || return 1
  # The changed paths left out that the owed-derivations record lists for this theirs (an OWED row's key less the `:<line>`): a report,
  # never a selection. No record or an empty one: no NOTE. The writer puts theirs in the range as the pull was given it, so a row is this
  # theirs's when the text after `..` is its full sha or a hexadecimal prefix of it, 7 characters or longer. A row whose range
  # ends in a ref name (a branch or a tag) or in a shorter prefix is not matched, and its path is not reported.
  local od="$CONSUMER/_bmad-output/ai-dlc-update/owed-derivations.tsv" ns
  : > "$RUN/deliver.stateskip"
  if [ -s "$od" ]; then
    awk -F'\t' -v fo="$od" -v fs="$RUN/deliver.sel" -v th="$th" '
      function ours(r) { sub(/^.*[.][.]/, "", r); if (r == th) return 1; r = tolower(r); return length(r) >= 7 && r ~ /^[0-9a-f]+$/ && index(th, r) == 1 }
      FILENAME == fo { if ($1 == "OWED" && ours($6)) { k = $2; sub(/:[0-9]+$/, "", k); owed[k] = 1 } next }
      FILENAME == fs { sel[$4] = 1; next }
      ($4 in owed) && !($4 in sel) && !seen[$4]++ { print $4 }' "$od" "$RUN/deliver.sel" "$RUN/deliver.rows" > "$RUN/deliver.stateskip" || return 1
    if [ -s "$RUN/deliver.stateskip" ]; then
      ns="$(wc -l < "$RUN/deliver.stateskip" | tr -d ' ')"
      pl_dnote "NOTE deliver-state-skipped $ns changed path(s) listed as an owed derivation of this pull are left out of this commit; review each and commit what belongs in the update yourself (full list: ai-dlc-pull/${RUN##*/}/deliver.stateskip under the git dir)"
    fi
  fi
  # A rendered agent definition the operator had already modified when the pull began, and that changed since, is left out like
  # any such file: one NOTE names each. Its raw blob must differ from the snapshot's worktree blob and from its index blob
  # (at the index blob `git add` moves nothing). A version-1 snapshot holds no worktree blob: off.
  if [ "$h2" = 2 ]; then
    local ag=""
    ( awk -F'\t' -v OFS='\t' -v fs="$snap" -v fse="$RUN/deliver.sel" '
      FILENAME == fs { if (FNR > 1) { ix[$4] = $2; wt[$4] = $3 } next }
      FILENAME == fse { sel[$4] = 1; next }
      $4 ~ /^\.claude\/agents\/[^\/]+\.md$/ && $2 != "-" && ($4 in ix) && !($4 in sel) && !seen[$4]++ { print $4, ix[$4], wt[$4] }' \
      "$snap" "$RUN/deliver.sel" "$RUN/deliver.rows" > "$RUN/deliver.agents" ) || return 1
    while IFS="$TAB" read -r k x w; do
      r="$(pl_writes_blob "$k")"
      case "$r" in ""|"$w"|"$x"|*[!0-9a-f]*) continue ;; esac
      [ -z "$(grep -lF -- '<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/render-agent-definitions.sh' "$CONSUMER/$k" 2>/dev/null)" ] || ag="$ag $k"
    done < "$RUN/deliver.agents"
    [ -z "$ag" ] || pl_dnote "NOTE deliver-agents-uncommitted$ag already modified when the pull began and changed since, so this commit leaves it out and the push can carry a stale definition; \`git add --$ag\` and re-run deliver to commit them whole, your own edit included."
  fi
  [ -s "$RUN/deliver.ignored" ] || return 0
  local ni pl
  ni="$(wc -l < "$RUN/deliver.ignored" | tr -d ' ')"
  pl="$(LC_ALL=C awk '{ if (len + length($0) + 2 <= 400) { s = s (s == "" ? "" : ", ") $0; len += length($0) + 2; sh++ } }
    END { printf "%s", s; if (NR > sh) printf " +%d more", NR - sh }' "$RUN/deliver.ignored")"
  pl_dnote "NOTE deliver-ignored-untracked $ni untracked path(s) ignored when the pull began and no longer ignored are left out of this commit as yours: $pl (full list: ai-dlc-pull/${RUN##*/}/deliver.ignored under the git dir)"
}
# pl_deliver_merge -- `$RUN/deliver.dm`: the selected paths staged by merge rather than whole (the
# keep-selected paths dirty at the snapshot, tracked in HEAD, not always-stage); `$RUN/deliver.merged`:
# their `<HEAD mode> <merged blob>\t<path>` lines for pl_deliver_commit's temporary index;
# `$RUN/deliver.overlap`: `<path>\t<overlap|unrecorded>` for each candidate it cannot merge (the
# caller refuses on it); `$RUN/deliver.dmsame`: each merged path whose result is HEAD's own content, and
# each held override and file of the project's own (pl_deliver_select's `$RUN/deliver.hold`), so nothing of it is committed (pl_note_asked, and the pull-writes-rerecorded NOTE). Writes objects and files under $RUN only.
# ONE FORM FOR ALL THREE INPUTS, the repository's: ours is the HEAD blob; base is the snapshot's raw
# worktree blob and theirs the worktree file, each hashed WITH the path's attributes (eol, clean,
# LFS); the merged result is then repository form and is hashed `--no-filters`.
# pl_deliver_unmerged <path> <overlap|unrecorded> -- a candidate the merge cannot make: a `deliver.overlap`
# row (the caller refuses on it), or, for a path the operator named with `--whole`, nothing staged by
# merge (the whole worktree file is committed) and a deliver NOTE.
PL_WHOLE=""
pl_deliver_unmerged() {
  local nl
  nl="$(printf '\n_')"; nl="${nl%_}"
  case "$nl$PL_WHOLE$nl" in
    *"$nl$1$nl"*) pl_dnote "NOTE deliver-dirty-whole $1 delivered whole at the operator's request; your uncommitted edits in it are in this commit" ;;
    *) printf '%s\t%s\n' "$1" "$2" >> "$RUN/deliver.overlap" ;;
  esac
}
pl_deliver_merge() {
  local snap="$GD/ai-dlc-pull/dirty-snapshot" v p w0 mode b bb tb fu un h1 h2 h3
  : > "$RUN/deliver.dm"; : > "$RUN/deliver.merged"; : > "$RUN/deliver.overlap"; : > "$RUN/deliver.dmsame"
  [ -f "$RUN/deliver.strong" ] || return 0
  v="$(sed -n 1p "$snap" | awk '{print $2}')"
  # A candidate the record of this theirs does not name, outside its exclusions (pl_writes_excl) and the state tree,
  # joined the selection after the pull's last driver step: its worktree content is not the pull's side (column 5 `u`).
  # No record for this theirs, or no state filter (pl_writes_unrecorded then names nothing): off.
  : > "$RUN/deliver.dmrec"; : > "$RUN/deliver.dmx"; un=0
  cat "$RUN/deliver.hold" >> "$RUN/deliver.dmsame"
  h1=""; h2=""; h3=""
  [ ! -f "$(pl_writes_file)" ] || read -r h1 h2 h3 < "$(pl_writes_file)"
  if [ "$h1 $h2 $h3" = "ai-dlc-pull-writes 1 $(pl_theirs_sha)" ] && [ -s "$RUN/deliver.state" ]; then
    sed -n '2,$p' "$(pl_writes_file)" > "$RUN/deliver.dmrec" && pl_writes_excl "$RUN" > "$RUN/deliver.dmx" || refuse "deliver-pull-writes-read" 2
    un=1
  fi
  awk -F'\t' -v T="$TAB" -v un="$un" -v fs="$snap" -v fk="$RUN/deliver.keep" -v fst="$RUN/deliver.strong" -v fr="$RUN/deliver.dmrec" -v fx="$RUN/deliver.dmx" -v fss="$RUN/deliver.state" -v fb="$RUN/deliver.ovrbase" '
    function isstate(q,   i) { for (i = 0; i < ns; i++) if (q == st[i] || index(q, st[i] "/") == 1) return 1; return 0 }
    FILENAME == fs { if (FNR > 1) { w0[$4] = $3; sx[$4] = $2 } next }
    FILENAME == fk { keep[$0] = 1; next }
    FILENAME == fst { strong[$0] = 1; next }
    FILENAME == fr { rec[$1] = 1; next }
    FILENAME == fx { x[$0] = 1; next }
    FILENAME == fss { st[ns++] = $0; next }
    FILENAME == fb { if ($1 in w0) w0[$1] = $2; next }
    ($4 in w0) && ($4 in keep) && !($4 in strong) && $5 == "-" && $1 !~ /[?D]/ {
      print $4 T w0[$4] T sx[$4] T $2 T ((un == 1 && !($4 in rec) && !($4 in x) && !isstate($4)) ? "u" : "-") }' \
    "$snap" "$RUN/deliver.keep" "$RUN/deliver.strong" "$RUN/deliver.dmrec" "$RUN/deliver.dmx" "$RUN/deliver.state" "$RUN/deliver.ovrbase" "$RUN/deliver.sel" > "$RUN/deliver.dmc"
  while IFS="$TAB" read -r p w0 sx ix fu; do
    [ -n "$p" ] || continue
    [ -f "$CONSUMER/$p" ] && [ ! -L "$CONSUMER/$p" ] || continue
    git -C "$CONSUMER" cat-file blob "HEAD:$p" > "$RUN/dm.ours" 2>/dev/null || continue
    tb="$(git -C "$CONSUMER" hash-object -w -- "$p")" && [ -n "$tb" ] \
      && git -C "$CONSUMER" cat-file blob "$tb" > "$RUN/dm.theirs" || refuse "deliver-dirty-merge" 2
    # A late candidate whose raw worktree blob still equals the snapshot's carries nothing of the operator's past
    # the snapshot: the merge below takes only the pull's side.
    if [ "$fu" = u ] && [ "$v" = 2 ] && [ "$(git -C "$CONSUMER" hash-object --no-filters -- "$p" 2>/dev/null)" = "$w0" ]; then fu=-; fi
    if [ "$v" != 2 ] || [ "$w0" = "-" ] || ! git -C "$CONSUMER" cat-file -e "${w0}^{blob}" 2>/dev/null || [ "$fu" = u ]; then
      pl_deliver_unmerged "$p" unrecorded
      continue
    fi
    bb="$(git -C "$CONSUMER" cat-file blob "$w0" | git -C "$CONSUMER" hash-object -w --stdin --path="$p")" && [ -n "$bb" ] \
      && git -C "$CONSUMER" cat-file blob "$bb" > "$RUN/dm.base" || refuse "deliver-dirty-merge" 2
    if ! git merge-file -p "$RUN/dm.ours" "$RUN/dm.base" "$RUN/dm.theirs" > "$RUN/dm.out" 2>>"$RUN/deliver.err"; then
      pl_deliver_unmerged "$p" overlap
      continue
    fi
    b="$(git -C "$CONSUMER" hash-object -w --no-filters "$RUN/dm.out")" || refuse "deliver-dirty-merge" 2
    mode="$(GIT_LITERAL_PATHSPECS=1 git -C "$CONSUMER" ls-tree HEAD -- "$p" | awk '{print $1; exit}')"
    [ -n "$mode" ] && [ -n "$b" ] || refuse "deliver-dirty-merge" 2
    printf '%s %s\t%s\n' "$mode" "$b" "$p" >> "$RUN/deliver.merged"
    printf '%s\n' "$p" >> "$RUN/deliver.dm"
    ! cmp -s "$RUN/dm.ours" "$RUN/dm.out" || printf '%s\n' "$p" >> "$RUN/deliver.dmsame"
  done < "$RUN/deliver.dmc"
}
# pl_note_overrides -- one deliver NOTE per override of the snapshot's overrides sidecar and per path of
# `$RUN/deliver.ovrnew` and `$RUN/deliver.ovrlate`: `deliver-override-resolved` when the commit, or this branch since the
# snapshot, takes content of it, `deliver-override-uncommitted` with the reason when it does not. An override resolved after the first apply, on a file
# the operator had already edited, is noted too, and joins the sidecar so that a re-run of deliver still notes it.
# `$RUN/deliver.ovrn`: the overrides resolved before the first apply that the commit or branch holds.
pl_note_overrides() {
  local snap="$GD/ai-dlc-pull/dirty-snapshot" p s h st b n=0 m
  : > "$RUN/deliver.ovrnoted"; printf '0\n' > "$RUN/deliver.ovrn"
  [ -f "$RUN/deliver.strong" ] || return 0
  awk -F'\t' -v OFS='\t' -v fo="$RUN/deliver.ovr" -v fv="$RUN/deliver.ovrlive" -v fl="$RUN/deliver.ovrlate" -v fm="$RUN/deliver.merged" -v fr="$RUN/deliver.rows" -v fsel="$RUN/deliver.sel" '
    FILENAME == fm { split($1, a, " "); mb[$2] = a[2]; next }
    FILENAME == fr { now[$4] = 1; next }
    FILENAME == fsel { sel[$4] = 1; next }
    FILENAME == fo { if (!($1 in s)) ord[++n] = $1; s[$1] = $2; h[$1] = $3; next }
    FILENAME == fv { st[$1] = $5; next }
    FILENAME == fl { if (!($1 in s)) ord[++n] = $1; s[$1] = "late"; h[$1] = $3; next }
    !($1 in s) { ord[++n] = $1; s[$1] = "left"; h[$1] = "-" }
    END { for (i = 1; i <= n; i++) { p = ord[i]
      print p, s[p], h[p], ((p in st) ? st[p] : "-"), ((p in mb) ? mb[p] : (p in sel) ? "worktree" : "head"), ((p in now) ? 1 : 0) } }' \
    "$RUN/deliver.merged" "$RUN/deliver.rows" "$RUN/deliver.sel" "$RUN/deliver.ovr" "$RUN/deliver.ovrlive" "$RUN/deliver.ovrlate" "$RUN/deliver.ovrnew" > "$RUN/deliver.ovrall" || return 1
  while IFS="$TAB" read -r p s h st b m; do
    if [ "$b" = worktree ] && [ ! -e "$CONSUMER/$p" ]; then b=-
    elif [ "$b" = worktree ]; then b="$(git -C "$CONSUMER" hash-object -- "$p" 2>/dev/null)"
    elif [ "$b" = head ]; then b="$(git -C "$CONSUMER" rev-parse -q --verify "HEAD:$p" 2>/dev/null)" || b=-; fi
    if [ "$b" != "$h" ]; then
      [ "$s" != taken ] || n=$((n + 1))
      # Its base is the snapshot's HEAD blob, so the row outlives the commit that voids the record's own.
      if [ "$s" = late ] && [ -f "$snap.overrides" ] && ! grep -qxF -- "$p${TAB}late${TAB}$h" "$snap.overrides" && [ "$(sed -n 1p "$snap.overrides" | cut -d' ' -f3-)" = "$(sed -n 1p "$snap" | cut -d' ' -f3-)" ]; then
        printf '%s\tlate\t%s\n' "$p" "$h" >> "$snap.overrides"
      fi
      m="An edit you made before the pull began is left uncommitted; one you made between the first apply and this commit is in it, so read its diff"
      [ "$s" != left ] || m="Any edit of yours still in the file is left uncommitted"
      pl_dnote "NOTE deliver-override-resolved $p was resolved for this pull and is in this update; it had uncommitted changes when the pull began. $m"
    elif [ "$m" = 0 ]; then
      [ "$s" != late ] || continue
      pl_dnote "NOTE deliver-override-uncommitted $p was resolved for this pull, but the file holds no change now, so nothing of it is in this update"
    elif [ "$h" = - ]; then
      pl_dnote "NOTE deliver-override-uncommitted $p was not in any commit when the pull began, so nothing of it is in this update; commit it yourself if it belongs (git add -- $p); deliver --whole does not take it"
    elif [ "$st" = merged ]; then
      pl_dnote "NOTE deliver-override-uncommitted $p was merged for this pull and never stamped, so nothing of it is in this update; stamp it (readopt-override.sh --stamp), name it in pull.sh record, and deliver again; deliver --whole does not take it"
    else
      pl_dnote "NOTE deliver-override-uncommitted $p has changes the pull cannot tell from an edit of your own, so nothing of it is in this update; review it (git diff -- $p) and commit what belongs in the update yourself, or restore the file, merge and stamp it again (readopt-override.sh), name it in pull.sh record and deliver again; deliver --whole does not take it"
    fi
    printf '%s\n' "$p" >> "$RUN/deliver.ovrnoted"
  done < "$RUN/deliver.ovrall"
  printf '%s\n' "$n" > "$RUN/deliver.ovrn"
}
# pl_note_asked -- report-only: one deliver NOTE per file this pull asked the operator about (an ask-ledger row
# with a theirs in column 5) that is dirty and of which the commit takes nothing (`$RUN/deliver.dmsame`), unless
# pl_note_overrides noted it.
pl_note_asked() {
  local f p d s s5 c seen
  [ -f "$LEDGER" ] && [ -s "$RUN/deliver.dmsame" ] || return 0
  seen="$RUN/deliver.asked"; cp "$RUN/deliver.ovrnoted" "$seen" 2>/dev/null || : > "$seen"
  while IFS="$TAB" read -r f p d s s5; do
    [ -n "$s5" ] || continue
    c="$(map_consumer "$(ra_row_at "$f" "$p")")"; p="${c:-$p}"
    grep -qxF -- "$p" "$RUN/deliver.dmsame" && ! grep -qxF -- "$p" "$seen" || continue
    printf '%s\n' "$p" >> "$seen"
    pl_dnote "NOTE deliver-asked-uncommitted $p was already dirty at this pull's first apply, so its uncommitted content is not in this commit, the resolution of a conflict you answered included; review it (git diff -- $p) and commit what belongs in the update"
  done < "$LEDGER"
}
# pl_deliver_commit -- the commit is built on a TEMPORARY index (HEAD plus each selected path's
# real-index entry, or its removal), so an entry the operator staged before the pull is not swept in;
# then the real index's selected paths are reset to the new HEAD, so nothing reads as a staged revert
# (a consumer pre-commit hook's own `git add` lands only in the temporary index). Never
# `git commit -- <paths>` / `--only`: that re-adds a `git rm --cached` path still in the worktree.
# A path staged by merge whose index entry held a version or a mode the operator had staged keeps it: the entry becomes that version
# with the commit's change merged in, or, where the two overlap, stays as staged and a deliver NOTE names it.
# pl_go_tree -- $RUN/deliver.gotree: the project's path of each Go-tree file the release ships; none for a release without the tree.
# $RUN/deliver.gosame: those of them that are untracked (pl_status_rows ran before) and have the release's content.
PL_GO_TREE="scripts/ai-dlc/go"
pl_go_tree() {
  git -C "$DIST" -c core.quotePath=false ls-tree -r "$(pl_theirs_sha)" -- core/scripts/go > "$RUN/deliver.goships" 2>>"$RUN/deliver.err" || return 1
  awk -F'\t' -v to="$PL_GO_TREE/" 'index($2, "core/scripts/go/") == 1 { split($1, m, " "); print to substr($2, 17) "\t" m[3] }' "$RUN/deliver.goships" > "$RUN/deliver.goblobs" || return 1
  awk -F'\t' '{ print $1 }' "$RUN/deliver.goblobs" > "$RUN/deliver.gotree" || return 1
  awk -F'\t' -v fg="$RUN/deliver.gotree" 'FILENAME == fg { ships[$1] = 1; next } $1 == "??" && ($2 in ships) { print $2 }' "$RUN/deliver.gotree" "$RUN/deliver.st" > "$RUN/deliver.gonew" || return 1
  pl_go_same "$RUN/deliver.gonew" > "$RUN/deliver.gosame"
}
# pl_go_same <list> -- the paths of the list at which a plain file with the release's content stands.
pl_go_same() {
  local p
  while IFS= read -r p; do
    [ -f "$CONSUMER/$p" ] && [ ! -L "$CONSUMER/$p" ] && printf '%s\n' "$p"
  done < "$1" > "$RUN/deliver.gofiles"
  ( cd "$CONSUMER" && git hash-object --no-filters --stdin-paths < "$RUN/deliver.gofiles" ) > "$RUN/deliver.gohash" 2>>"$RUN/deliver.err" || return 1
  paste "$RUN/deliver.gofiles" "$RUN/deliver.gohash" > "$RUN/deliver.gohave" || return 1
  awk -F'\t' -v fg="$RUN/deliver.goblobs" 'FILENAME == fg { ships[$0] = 1; next } ($0 in ships) { print $1 }' "$RUN/deliver.goblobs" "$RUN/deliver.gohave"
}
pl_go_unread() { echo "pull: the files of $PL_GO_TREE could not be compared with the release's: $(tail -n 1 "$RUN/deliver.err"). No commit was made." >&2; }
# pl_go_tree_whole <index file> -- refuses a commit that would hold a part of the Go tree: the programs cannot be built from it. A commit
# that holds none of the tree is the project's choice. What it prints writes and stages the files that are cut and no other.
pl_go_tree_whole() {
  local n p put="" add="add" cut
  GIT_INDEX_FILE="$1" git -C "$CONSUMER" -c core.quotePath=false ls-files -- "$PL_GO_TREE/" > "$RUN/deliver.goheld" 2>>"$RUN/deliver.err" || refuse "deliver-index" 2
  [ -s "$RUN/deliver.goheld" ] || return 0
  awk -v fh="$RUN/deliver.goheld" 'FILENAME == fh { held[$0] = 1; next } !($0 in held)' "$RUN/deliver.goheld" "$RUN/deliver.gotree" > "$RUN/deliver.gocut" || refuse "deliver-index" 2
  [ -s "$RUN/deliver.gocut" ] || return 0
  pl_go_same "$RUN/deliver.gocut" > "$RUN/deliver.gocutsame" || { pl_go_unread; refuse "deliver-index" 2; }
  : > "$RUN/deliver.goother"; : > "$RUN/deliver.goput"
  awk -v fs="$RUN/deliver.gocutsame" 'FILENAME == fs { same[$0] = 1; next } !($0 in same)' "$RUN/deliver.gocutsame" "$RUN/deliver.gocut" > "$RUN/deliver.gorest" || refuse "deliver-index" 2
  while IFS= read -r p; do
    if [ -e "$CONSUMER/$p" ] || [ -L "$CONSUMER/$p" ]; then printf '%s\n' "$p" >> "$RUN/deliver.goother"
    else printf '%s\n' "core/scripts/go/${p#"$PL_GO_TREE/"}" >> "$RUN/deliver.goput"; fi
  done < "$RUN/deliver.gorest"
  n="$(awk 'END { print NR }' "$RUN/deliver.gocut")"
  cut="pull: the update's commit would hold $PL_GO_TREE without $n of its files, $(sed -n 1p "$RUN/deliver.gocut") among them (full list: $RUN/deliver.gocut), so no other checkout could build the programs. No commit was made."
  if [ -s "$RUN/deliver.goother" ]; then
    echo "$cut $(awk 'END { print NR }' "$RUN/deliver.goother") of them are not the release's in this project, $(sed -n 1p "$RUN/deliver.goother") among them (full list: $RUN/deliver.goother). Move each of those out of $PL_GO_TREE, then run the deliver again, which prints how to put the release's in." >&2
    refuse "deliver-not-whole" 1
  fi
  if [ -s "$RUN/deliver.goput" ]; then
    pl_sq "$DIST"; put="\`mkdir -p $PL_GO_TREE && git -C $SQ -c core.autocrlf=false archive $(pl_theirs_sha) core/scripts/go | tar -xf - -C $PL_GO_TREE --strip-components=3 -T "
    pl_sq "$RUN/deliver.goput"; put="$put$SQ\`, for $(awk 'END { print NR }' "$RUN/deliver.goput") of them are not on disk, then "
  fi
  [ "$(git -C "$CONSUMER" config --type=bool --get core.sparseCheckout)" = true ] && add="add --sparse"
  pl_sq "$RUN/deliver.gocut"
  echo "$cut From the project's root run $put\`git --literal-pathspecs $add -f --pathspec-from-file=$SQ\`, then run the deliver again." >&2
  refuse "deliver-not-whole" 1
}
pl_deliver_commit() {
  local ti="$RUN/deliver.index" oh p m b hm hb nb
  awk -F'\t' '{print $4}' "$RUN/deliver.sel" > "$RUN/deliver.selp"
  if [ ! -s "$RUN/deliver.selp" ]; then
    rm -f "$ti"
    GIT_INDEX_FILE="$ti" git -C "$CONSUMER" read-tree HEAD 2>>"$RUN/deliver.err" || refuse "deliver-index" 2
    pl_go_tree_whole "$ti"
    return 0
  fi
  git -C "$CONSUMER" ls-files -s -z 2>/dev/null | tr '\0' '\n' > "$RUN/deliver.lsf" || refuse "deliver-index" 2
  awk -v T="$TAB" -v fp="$RUN/deliver.selp" -v fr="$RUN/deliver.rm" '
    FILENAME == fp { want[$0] = 1; next }
    { p = substr($0, index($0, T) + 1); if (p in want) { print; have[p] = 1 } }
    END { printf "" > fr; for (p in want) if (!(p in have)) print p > fr }' "$RUN/deliver.selp" "$RUN/deliver.lsf" > "$RUN/deliver.info" \
    || refuse "deliver-index" 2
  rm -f "$ti"
  GIT_INDEX_FILE="$ti" git -C "$CONSUMER" read-tree HEAD 2>>"$RUN/deliver.err" || refuse "deliver-index" 2
  if [ -s "$RUN/deliver.info" ]; then
    tr '\n' '\0' < "$RUN/deliver.info" | GIT_INDEX_FILE="$ti" git -C "$CONSUMER" update-index -z --index-info 2>>"$RUN/deliver.err" || refuse "deliver-index" 2
  fi
  if [ -s "$RUN/deliver.rm" ]; then
    tr '\n' '\0' < "$RUN/deliver.rm" | GIT_INDEX_FILE="$ti" git -C "$CONSUMER" update-index -z --force-remove --stdin 2>>"$RUN/deliver.err" || refuse "deliver-index" 2
  fi
  if [ -s "$RUN/deliver.merged" ]; then
    tr '\n' '\0' < "$RUN/deliver.merged" | GIT_INDEX_FILE="$ti" git -C "$CONSUMER" update-index -z --index-info 2>>"$RUN/deliver.err" || refuse "deliver-index" 2
  fi
  pl_go_tree_whole "$ti"
  GIT_INDEX_FILE="$ti" git -C "$CONSUMER" diff --cached --quiet && return 0
  oh="$(git -C "$CONSUMER" rev-parse HEAD)"
  awk -v T="$TAB" -v fd="$RUN/deliver.dm" '
    FILENAME == fd { want[$0] = 1; next }
    { t = index($0, T); p = substr($0, t + 1); split(substr($0, 1, t - 1), a, " "); if ((p in want) && a[3] == "0") e[p] = a[1] T a[2] }
    END { for (p in e) print p T e[p] }' "$RUN/deliver.dm" "$RUN/deliver.lsf" > "$RUN/deliver.staged" || refuse "deliver-index" 2
  GIT_INDEX_FILE="$ti" git -C "$CONSUMER" commit -q -F "$RUN/commit.msg" 2>>"$RUN/deliver.err" || refuse "deliver-commit" 2
  tr '\n' '\0' < "$RUN/deliver.selp" > "$RUN/deliver.selz"
  GIT_LITERAL_PATHSPECS=1 git -C "$CONSUMER" reset -q HEAD --pathspec-from-file="$RUN/deliver.selz" --pathspec-file-nul 2>>"$RUN/deliver.err" \
    || refuse "deliver-index-reset" 2
  while IFS="$TAB" read -r p m b; do
    read -r hm _ hb <<< "$(GIT_LITERAL_PATHSPECS=1 git -C "$CONSUMER" ls-tree "$oh" -- "$p" | cut -f1)"
    [ "$b" != "$hb" ] || [ "$m" != "$hm" ] || continue
    nb="$(git -C "$CONSUMER" rev-parse -q --verify "HEAD:$p" 2>/dev/null)" || nb=-
    if ! nb="$(pk_merge3 "$CONSUMER" "$b" "$hb" "$nb")"; then
      nb="$b"
      pl_dnote "NOTE deliver-staged-kept $p had a version staged that overlaps what this update committed, so your staged version is kept as it was; committing it would undo the update's change to this file, so unstage it (git restore --staged -- $p) or merge the two first"
    fi
    printf '%s %s\t%s\0' "$m" "$nb" "$p" | git -C "$CONSUMER" update-index -z --index-info 2>>"$RUN/deliver.err" || refuse "deliver-index-reset" 2
  done < "$RUN/deliver.staged"
}
# pl_bmad_probe -- the upgrade-time BMAD probe. Runs the installed validator only when the manifest's blob
# differs from the one recorded at the last validated pull; exit 1 refuses, any other non-0 exit is a SKIP,
# a missing record degrades to a report. The record is written only on exit 0 or 1 of a run that did not refuse.
pl_bmad_probe() {
  local mf="_bmad/_config/manifest.yaml" cur rec rc
  [ -f "$CONSUMER/$mf" ] || { echo "NOTE bmad-probe no-manifest"; return 0; }
  cur="$(git -C "$CONSUMER" hash-object --no-filters -- "$mf" 2>/dev/null)" || cur=""
  [ -n "$cur" ] || { echo "NOTE bmad-probe SKIP rc=hash"; return 0; }
  rec="$(awk 'NR == 1 && $1 == "ai-dlc-bmad-manifest" && $2 == "1" {print $3}' "$CONSUMER/$BMAD_DIGEST_REL" 2>/dev/null)"
  if [ "$rec" = "$cur" ]; then echo "NOTE bmad-probe unchanged"; return 0; fi
  ( AI_DLC_PROJECT_ROOT="$CONSUMER" bash "$CONSUMER/scripts/ai-dlc/validate-bmad-invocations.sh" > "$RUN/bmad-probe.out" 2> "$RUN/bmad-probe.err" )
  rc=$?
  case "$rc" in
    0|1) ;;
    *) echo "NOTE bmad-probe SKIP rc=$rc $(cat "$RUN/bmad-probe.out" "$RUN/bmad-probe.err" 2>/dev/null | head -n 1 | tr '\t' ' ')"; return 0 ;;
  esac
  if [ -z "$rec" ]; then
    echo "NOTE bmad-probe no-baseline rc=$rc"
    if [ "$rc" -eq 1 ]; then
      { cat "$RUN/bmad-probe.out" "$RUN/bmad-probe.err"
        echo "pull: the BMAD manifest changed and an invocation the rulebook makes no longer resolves (see FAIL lines and the BMAD floor above). Run npx bmad-method install, or revert the BMAD change, then re-run deliver."; } >&2
    fi
  elif [ "$rc" -eq 1 ]; then
    { cat "$RUN/bmad-probe.out" "$RUN/bmad-probe.err"
      echo "pull: the BMAD manifest changed and an invocation the rulebook makes no longer resolves (see FAIL lines and the BMAD floor above). Run npx bmad-method install, or revert the BMAD change, then re-run deliver."; } >&2
    refuse "deliver-bmad-invocations" 2
  else
    echo "NOTE bmad-probe pass"
  fi
  mkdir -p "$CONSUMER/${BMAD_DIGEST_REL%/*}" && printf 'ai-dlc-bmad-manifest 1 %s\n' "$cur" > "$CONSUMER/$BMAD_DIGEST_REL"
}
# pl_deliver_prepare -- the selection, the unmerged-entry refusal and the dirty merge; refuses
# `deliver-dirty-overlap` (one NOTE per path first) when a candidate cannot be merged.
pl_deliver_prepare() {
  local xy ix wt p pair why
  pl_deliver_select || refuse "deliver-status" 2
  while IFS="$TAB" read -r xy ix wt p pair; do
    [ -n "$p" ] || continue
    case "$xy" in UU|AA|DD|AU|UD|UA|DU) refuse "deliver-unmerged $p" 2 ;; esac
  done < "$RUN/deliver.sel"
  pl_deliver_merge
  [ -s "$RUN/deliver.overlap" ] || return 0
  while IFS="$TAB" read -r p why; do
    [ -n "$p" ] || continue
    echo "NOTE deliver-dirty-overlap $p $why"
  done < "$RUN/deliver.overlap"
  local ra="" rv
  for rv in "$DIST" "$BASE" "$CONSUMER" "$THEIRS"; do
    case "$rv" in *"'"*) rv="$(printf '%s' "$rv" | sed "s/'/'\\\\''/g")" ;; esac
    ra="$ra'$rv' "
  done
  echo "pull: each file above was already dirty when the pull began and the pull changed it too, and its change cannot be separated from your own edit (overlap: the edits touch the same lines; unrecorded: the pre-pull content was not recorded). Nothing was committed. Staging a file does not change this. For an unrecorded file the pull itself wrote, run ONE \`pull.sh record ${ra}-- <path>...\` naming it (after moving your own edits to it aside), then re-run deliver. Otherwise, for each file, re-run deliver with \`--whole <path>\` (one per file): deliver then commits the file whole as the worktree holds it, your uncommitted edit in it included, and says so in the commit message and the PR body. To keep your edit out of the commit, first save it aside and take it out of the file, re-run with \`--whole <path>\`, then restore your edit." >&2
  refuse "deliver-dirty-overlap" 2
}
# The NOTE kinds the PR body relays whole: those whose detail prescribes an act, or that SKILL.md step 7
# has the model act on or adjudicate by hand. Step 7: derivation-unassessable (adjudicate, relay in full),
# reconcile-log-name (write the log at that path), override-readopt-subsumed, extension-retire,
# extension-contradicts-core (each cancels or subsumes a WORKLIST row). Emit text (reconcile/apply.sh):
# the finish-* rows (confirm by hand, restore a file), taught-schema-merge-first (merge, then re-check),
# extension-adjudicated-unrouted (check the register), relocate-kept (a file of the project's that stays). Every other kind
# is one line per kind in the body.
PL_NOTE_FULL=" derivation-unassessable reconcile-log-name override-readopt-subsumed extension-retire extension-contradicts-core finish-unverified finish-classify-unrecorded finish-template-unrecorded finish-template-manifest-unreadable taught-schema-merge-first extension-adjudicated-unrouted derivation-line-shift artifact-derivations-measured relocate-kept "
# Every other NOTE kind apply.sh emits, every deliver note (pl_dnote; listed whole under "Deliver notes"), and
# the NOTE kinds pull.sh itself records for the body (report-restarted, pl_write_region) are counted:
# PL_NOTE_FULL and PL_NOTE_COUNTED together classify every kind, `derivation-info-` being a prefix.
# core/fixtures/reconcile-pull-driver nr-bind fails on an emitted kind in neither.
PL_NOTE_COUNTED=" blockers-resolved derivation-note derivation-summary extension-adjudicated override-adjudicated reapproval-narrowed report-unverified report-verified derivation-info- deliver-dirty-whole deliver-state-unfiltered deliver-state-skipped pull-writes-rerecorded deliver-ignored-untracked report-restarted hard-remedies-dropped deliver-asked-uncommitted deliver-override-resolved deliver-override-uncommitted deliver-staged-kept derivation-placeholder-ignored deliver-agents-uncommitted "
# pl_run_set <git-dir> -- the run directories this pull reads, one per line: from the run the dirty
# snapshot names, whatever theirs it was written for (pl_deliver_select checks theirs; this does not), so
# a snapshot left by an earlier pull makes this read from that pull's first run onward. With no
# snapshot, or a v1 one naming no run, every run. pl_note_rows, deliver's "Buckets applied" count and
# pl_deliver_select read it (through pl_run_outs); none globs run-* itself. With a second argument `outs`
# it prints each such run's apply.out and finish.out instead of its directory.
pl_run_set() {
  local h1="" h2="" h3="" h4="" d t
  [ ! -f "$1/ai-dlc-pull/dirty-snapshot" ] || read -r h1 h2 h3 h4 < "$1/ai-dlc-pull/dirty-snapshot"
  for d in "$1"/ai-dlc-pull/run-*; do
    [ -d "$d" ] || continue
    t="${d##*/}"; [ -z "$h4" ] || [[ ! "${t%-*}" < "${h4%-*}" ]] || continue
    if [ "${2:-}" = outs ]; then cat "$d/apply.out" "$d/finish.out" 2>/dev/null; else printf '%s\n' "$d"; fi
  done
}
# pl_run_outs <git-dir> -- apply.out and finish.out of every run pl_run_set names, concatenated.
pl_run_outs() { pl_run_set "$1" outs; }
# pl_note_rows <consumer> -- the NOTE rows (tab-separated, unique) of every apply and --finish run of this
# consumer's pulls in pl_run_set, and the report-restarted record's rows when its theirs is the dirty
# snapshot's; the commit message and the PR body both read it. Stands alone: GD is resolved when unset.
pl_note_rows() {
  local gd="${GD:-}" st="" rt="" l k
  [ -n "$gd" ] || gd="$(gitdir_of "$1")" || return 0
  [ ! -f "$gd/ai-dlc-pull/dirty-snapshot" ] || st="$(sed -n 1p "$gd/ai-dlc-pull/dirty-snapshot" | awk '{print $3}')"
  [ ! -f "$gd/ai-dlc-pull/report-restarted" ] || rt="$(sed -n 1p "$gd/ai-dlc-pull/report-restarted")"
  { pl_run_outs "$gd"
      case "$rt" in "ai-dlc-report-restarted 1 $st"|"ai-dlc-report-restarted 1 $st delivered") [ -z "$st" ] || sed -n '2,$p' "$gd/ai-dlc-pull/report-restarted" ;; esac
  } | awk -F'\t' '$1 == "NOTE"' | LC_ALL=C sort -u | while IFS= read -r l; do
    # A file that one run kept and that is gone since is no kept file.
    case "$l" in "NOTE${TAB}relocate-kept${TAB}"*) k="${l#"NOTE${TAB}relocate-kept${TAB}"}"; k="${k%%"$TAB"*}"; [ -e "$1/$k" ] || [ -L "$1/$k" ] || continue ;; esac
    printf '%s\n' "$l"
  done
}
# pl_restart_mark_delivered -- the report-restarted record's header `ai-dlc-report-restarted 1 <theirs>`
# becomes `ai-dlc-report-restarted 1 <theirs> delivered`; its rows are unchanged.
pl_restart_mark_delivered() {
  local rr="$GD/ai-dlc-pull/report-restarted" h
  h="ai-dlc-report-restarted 1 $(pl_theirs_sha)"
  [ -f "$rr" ] && [ "$(sed -n 1p "$rr")" = "$h" ] || return 0
  { printf '%s delivered\n' "$h"; sed -n '2,$p' "$rr"; } > "$rr.$$" && mv -f "$rr.$$" "$rr" \
    || { rm -f "$rr.$$"; echo "pull: $rr could not be marked delivered; a retry of this theirs may relay its report-restarted rows" >&2; }
}
# pl_render_adjudications -- the layer-adjudication register line is the ONE record of a verdict: one decisions row per
# register line whose `subject_digest` `layer-drift.sh --list-adjudications` prints for THIS pull. Row: kind
# `layer-adjudication`, the entry, the digest, decider `model` (the verdict is the model's), the verdict, and an evidence
# cell built from the line's own fields (no clock); a tab or newline in any cell is a space. The rows join the tracked
# file (pl_flush_decisions), and a model-appended row whose digest equals a rendered row's digest and whose line is not
# itself a rendered row is dropped. A row of any other kind, a row with digest `-` and a row whose digest equals no rendered row's is never dropped. Called by pl_deliver
# only, as its first write (after every refusal, before pl_bmad_probe): the rows are in the file before the real
# pl_deliver_select that reads the file's column 2 for staging. pl_deliver_select is also reached from pl_writes_unrecorded,
# so nothing here is called from it.
# pl_adj_fallback -- a failed render keeps its stderr line and adds the instruction the model followed before the render existed.
pl_adj_fallback() {
  echo "pull: FALLBACK: the layer-adjudication decisions rows were NOT rendered; append each layer or extension verdict's row to _bmad-output/ai-dlc-update/pull-decisions.tsv yourself (six tab-separated columns, decider model) before this deliver is re-run" >&2
}
pl_render_adjudications() {
  local reg="$CONSUMER/$PK_REGISTER_REL" t="$CONSUMER/$DECISIONS_REL" rc
  [ -s "$reg" ] || return 0
  command -v jq >/dev/null 2>&1 || { echo "pull: jq is not on PATH, so the layer-adjudication register's decisions rows were not rendered" >&2; pl_adj_fallback; return 0; }
  ( bash "$R/layer-drift.sh" --list-adjudications "$DIST" "$BASE" "$THEIRS" "$CONSUMER" > "$RUN/adj-list.out" 2> "$RUN/adj-list.err" < /dev/null )
  rc=$?
  if [ "$rc" -ne 0 ]; then echo "pull: layer-drift.sh --list-adjudications exited $rc, so the layer-adjudication register's decisions rows were not rendered (see $RUN/adj-list.err)" >&2; pl_adj_fallback; return 0; fi
  awk -F'\t' '$1 == "ADJUDICABLE" && length($4) == 40 && $4 !~ /[^0-9a-f]/ { print $4 }' "$RUN/adj-list.out" > "$RUN/adj-list.digests" || return 0
  [ -s "$RUN/adj-list.digests" ] || return 0
  jq -R -r 'fromjson? | select(type == "object" and (.subject_digest | type) == "string")
      | [.subject_digest, (.entry // ""), (.verdict // ""), (.clause // ""), (.reason // ""), (.read.entry_line // ""), (.read.core_line // ""), (.owed.id // "")]
      | map(tostring | gsub("[\t\n\r]"; " ")) | join("\t")' "$reg" > "$RUN/adj-reg.rows" 2> "$RUN/adj-reg.err" || { echo "pull: the layer-adjudication register could not be read (see $RUN/adj-reg.err), so its decisions rows were not rendered" >&2; pl_adj_fallback; return 0; }
  awk -F'\t' -v OFS='\t' 'FNR == NR { want[$1] = 1; next }
    ($1 in want) { ev = "register " $4 ": " $5 " [read entry_line: " $6 " | core_line: " $7 "]"; if ($8 != "") ev = ev " [owed " $8 "]"
      print "layer-adjudication", $2, $1, "model", $3, ev }' "$RUN/adj-list.digests" "$RUN/adj-reg.rows" > "$RUN/adj-rendered.tsv" || return 0
  [ -s "$RUN/adj-rendered.tsv" ] || return 0
  cat "$RUN/adj-rendered.tsv" >> "$RUN/decisions.tsv"
  pl_flush_decisions || refuse "decisions-write" 2
  awk -F'\t' 'FNR == NR { rend[$0] = 1; dg[$3] = 1; next }
    FNR > 1 && $1 == "layer-adjudication" && $4 == "model" && ($3 in dg) && !($0 in rend) { next } { print }' "$RUN/adj-rendered.tsv" "$t" > "$RUN/decisions.dedup" \
    && cat "$RUN/decisions.dedup" > "$t" || refuse "decisions-write" 2
}
# --- merge-approval: did the operator pre-approve the merge of this pull's update PR ------------------------------
# pl_merge_approval <consumer> <theirs sha or empty> -- one line, exit 0 or 1 (header, STDOUT). The one source is the
# operator-requests history ai-dlc-pause.sh writes, one entry per typed message; a Skill call writes none. An entry counts by its
# command and its WHOLE trimmed body, never by a phrase inside it. It writes nothing; deliver binds and records (pl_record_approval).
#   standing  the newest entry, any session, that is one of the two fixed texts: `merges pre-approved` holds, `merges not pre-approved` ends it.
#   pull      this session's newest `/ai-dlc-update` entry is `[<ref>] [apply] merges-approved`, no withdrawal is newer, and
#             `<git-dir>/ai-dlc-pull/merge-approvals` (`<entry heading><TAB><theirs>` rows) does not bind it to another theirs.
# Untangle is never covered. Any input that cannot be read is an answer of NOT, never a refusal.
pl_merge_approval() {
  local h="$1/$REQUESTS_REL" td="$1/scripts/ai-dlc/timed-decision.sh" gd br out st sh ph pw bt
  gd="$(gitdir_of "$1")" && [ -n "$gd" ] || { echo "MERGE-NOT-PREAPPROVED the consumer is not a git repository"; return 1; }
  br="$(git -C "$1" symbolic-ref -q --short HEAD 2>/dev/null)" || { echo "MERGE-NOT-PREAPPROVED the checkout is on no branch"; return 1; }
  case "$br" in ai-dlc-update/untangle-*) echo "MERGE-NOT-PREAPPROVED an untangle branch is never covered"; return 1 ;; esac
  [ -f "$h" ] && [ -r "$h" ] || { echo "MERGE-NOT-PREAPPROVED $REQUESTS_REL cannot be read"; return 1; }
  # Four lines: the standing state (on, off, none, or malformed), its heading, the session entry's heading, and what that entry says.
  # The consumer's timed-decision.sh reads the file: its `entries` mode holds the entry format. At an entry it reports malformed (`X`; one
  # with no `- Bytes:` line is) a withdrawal may be lost, so the whole answer is NOT, whatever stands before or after it. Output without
  # the closing `Z` is a reader that is absent, or older than the mode.
  out="$(AI_DLC_PROJECT_ROOT="$1" bash "$td" entries "$h" < /dev/null 2>/dev/null | PL_SID="${CLAUDE_CODE_SESSION_ID:-}" LC_ALL=C awk '
    function keep(   i, b, p, t, n, a) {
      if (hd != "" && (cmd == "(typed)" || cmd == "/ai-dlc-update")) {
        b = ""; for (i = 1; i <= m; i++) b = b "\n" l[i]
        gsub(/^[ \t\r\n]+|[ \t\r\n]+$/, "", b)
        t = substr(ts, 1, 19); seq++; p = (cmd == "(typed)" ? "ai-dlc-update " : "")
        if ((b == p "merges pre-approved" || b == p "merges not pre-approved") && t >= st) {
          st = t; sn = seq; sh = hd; state = (b == p "merges pre-approved" ? "on" : "off") }
        if (cmd == "/ai-dlc-update" && ENVIRON["PL_SID"] != "" && ses == ENVIRON["PL_SID"] && t >= pt) {
          pt = t; pn = seq; ph = hd; word = "none"
          n = split(b, a, /[ \t\r\n]+/)
          for (i = 1; i <= n; i++) if (a[i] == "untangle") word = "untangle"
          if (word == "none" && b !~ /\n/ && a[n] == "merges-approved" && (n == 1 || n == 2 || (n == 3 && a[2] == "apply")) \
              && (n == 1 || (a[1] !~ /^-/ && a[1] != "dry-run" && a[1] != "not"))) word = "approved" }
      }
    }
    /^H/ { keep(); hd = substr($0, 3); ts = $2; cmd = ($3 == "--" && NF == 4 ? $4 : ""); ses = ""; m = 0; next }
    /^X/ { if (mal == "") mal = substr($0, 3); next }
    /^F - Session: / { if (ses == "") ses = $4; next }
    /^B/ { l[++m] = substr($0, 3); next }
    /^Z/ { whole = 1 }
    END { if (!whole) exit 1; if (mal != "") { print "malformed"; print mal; exit }
      keep()
      if (word == "approved" && state == "off" && (st > pt || (st == pt && sn > pn))) word = "withdrawn"
      print (state == "" ? "none" : state); print sh; print ph; print word }' 2>/dev/null)" \
    || { echo "MERGE-NOT-PREAPPROVED scripts/ai-dlc/timed-decision.sh is missing or cannot list the entries of $REQUESTS_REL"; return 1; }
  { IFS= read -r st; IFS= read -r sh; IFS= read -r ph; IFS= read -r pw; } <<< "$out"
  [ "$st" != malformed ] || { echo "MERGE-NOT-PREAPPROVED $REQUESTS_REL holds a malformed entry ($sh)"; return 1; }
  [ "$pw" != untangle ] || { echo "MERGE-NOT-PREAPPROVED an untangle run is never covered ($ph)"; return 1; }
  [ "$st" != on ] || { echo "MERGE-PREAPPROVED form=standing source=$sh"; return 0; }
  if [ "$pw" = approved ]; then
    bt=""; [ ! -e "$gd/ai-dlc-pull/merge-approvals" ] || bt="$( ( awk -F'\t' -v h="$ph" '$1 == h { t = $2 } END { print t }' "$gd/ai-dlc-pull/merge-approvals" 2>/dev/null ) )" || bt=unreadable
    [ -z "$bt" ] || [ "$bt" = "$2" ] || { echo "MERGE-NOT-PREAPPROVED the entry approved another pull ($ph, theirs $bt)"; return 1; }
    echo "MERGE-PREAPPROVED form=pull source=$ph"; return 0
  fi
  if [ "$st" = off ]; then echo "MERGE-NOT-PREAPPROVED the operator withdrew it ($sh)"
  elif [ -z "${CLAUDE_CODE_SESSION_ID:-}" ]; then echo "MERGE-NOT-PREAPPROVED no standing approval, and no session id to find this pull's entry by"
  elif [ -n "$ph" ]; then echo "MERGE-NOT-PREAPPROVED no standing approval, and this session's newest entry does not approve ($ph)"
  else echo "MERGE-NOT-PREAPPROVED no standing approval, and this session typed no /ai-dlc-update entry"; fi
  return 1
}
# pl_record_approval -- deliver's half: the decisions file holds one `merge-preapproved` row when the merge is pre-approved at this
# deliver and none otherwise, and a `pull` entry is bound to this theirs at its first use. Column 2 is `-` (staging reads it),
# the decider `script` (`operator` rows are counted as conflict adjudications). Called beside pl_render_adjudications, for the same reasons.
pl_record_approval() {
  local t="$CONSUMER/$DECISIONS_REL" b="$GD/ai-dlc-pull/merge-approvals" th out form src
  th="$(pl_theirs_sha)"
  out="$(pl_merge_approval "$CONSUMER" "$th")" || out=""
  if [ -f "$t" ]; then
    ( awk -F'\t' '$1 != "merge-preapproved"' "$t" ) > "$RUN/decisions.noappr" || refuse "decisions-write" 2
    cmp -s "$RUN/decisions.noappr" "$t" || cat "$RUN/decisions.noappr" > "$t" || refuse "decisions-write" 2
  fi
  [ -n "$out" ] || return 0
  form="${out#MERGE-PREAPPROVED form=}"; src="${form#* source=}"; form="${form%% *}"
  if [ "$form" = pull ] && ! grep -qxF -- "$src$TAB$th" "$b" 2>/dev/null; then
    printf '%s\t%s\n' "$src" "$th" >> "$b" || { echo "pull: $b could not be written, so the operator's approval of this pull is not recorded" >&2; return 0; }
  fi
  printf 'merge-preapproved\t-\t-\tscript\t%s\t%s\n' "$form" "$src" >> "$RUN/decisions.tsv"
  pl_flush_decisions || refuse "decisions-write" 2
}
pl_deliver() {
  local br cut bv tv subj body p s n_notes rc url xy ix wt pair n dm nl prl npr prn pru hd rw
  nl="$(printf '\n_')"; nl="${nl%_}"
  pl_setup "$@"
  pl_lock_take
  br="$(git -C "$CONSUMER" symbolic-ref -q --short HEAD 2>/dev/null)" || br=""
  case "$br" in ai-dlc-update/*) ;; *) refuse "deliver-not-on-update-branch" 2 ;; esac
  [ ! -e "$CONSUMER/.claude/.ai-dlc-applying" ] || refuse "deliver-pull-unfinished" 2
  # EVERY REFUSAL BEFORE ANY WRITE: the pull-writes record, then a dry pass of the selection and the
  # dirty merge (they write under $RUN only), before pl_bmad_probe writes its digest. The pass is
  # repeated for real after the probe, because the digest it writes is an always-stage path the
  # selection must see; the merge set excludes always-stage paths, so the second pass merges the same.
  pl_writes_check deliver
  ( pl_deliver_prepare ) > "$RUN/deliver.pre.out" 2> "$RUN/deliver.pre.err"
  rc=$?
  if [ "$rc" -ne 0 ]; then cat "$RUN/deliver.pre.out"; cat "$RUN/deliver.pre.err" >&2; exit "$rc"; fi
  # The open-PR lookup, before any write: an open PR for this branch is updated after the push, never created
  # twice; with none, the cut-from base is computed here so a skill-branch cut refuses before the commit.
  # `gh pr view` is never used: it resolves a closed or merged PR.
  prl=""
  if git -C "$CONSUMER" remote get-url origin >/dev/null 2>&1; then
  prl="$(gh pr list --head "$br" --state open --json number,url,baseRefName --jq '.[] | "\(.number)\t\(.url)"' 2>"$RUN/pr.err")" || { echo "pull: the open-PR lookup failed (gh pr list; see $RUN/pr.err) and nothing was written: origin must be a GitHub remote gh can resolve and authenticate against; fix that and re-run deliver." >&2; refuse "deliver-gh-pr-lookup" 2; }
  fi
  npr="$(printf '%s\n' "$prl" | awk 'NF' | wc -l | tr -d ' ')"
  prn=""; pru=""; cut=""
  case "$npr" in
    0) cut="$(pl_cut_from "$CONSUMER" "$br")"
       if [ -n "$cut" ] && [[ "$cut" =~ $SKILL_BRANCH_RE ]]; then refuse "deliver-cut-from-skill-branch" 2; fi ;;
    1) IFS="$TAB" read -r prn pru <<< "$prl" ;;
    *) refuse "deliver-gh-pr-multiple" 2 ;;
  esac
  # The first write of deliver: the decisions rows join the tracked file before the real selection's staging read.
  pl_render_adjudications
  pl_record_approval
  pl_bmad_probe
  # Step 8's drain reader: its rows are DECIDE rows for the model, which drains PUSH-CANDIDATE rows.
  ( bash "$R/push-drain.sh" "$DIST" "$THEIRS" "$CONSUMER" > "$RUN/push-drain.out" 2> "$RUN/push-drain.err" )
  rc=$?
  [ "$rc" -eq 0 ] || echo "REFUSED push-drain rc=$rc"
  [ "$rc" -ne 0 ] || awk -F'\t' 'NF >= 2 {print "DECIDE " $1 " " $2 " drain"}' "$RUN/push-drain.out"
  # Commit: only the pull's own writes (pl_deliver_select), each by its own pathspec.
  pl_deliver_prepare
  # A hard-remedies record the key rule read as invalid (pl_hr_note_dropped) is disclosed per path.
  hd="$GD/ai-dlc-pull/hard-remedies.dropped"
  if [ -f "$hd" ] && [ "$(sed -n 1p "$hd")" = "ai-dlc-hard-remedies-dropped 1 $(pl_theirs_sha)" ]; then
    sed -n '2,$p' "$hd" > "$RUN/deliver.hrdropped"
    while IFS= read -r p; do
      [ -n "$p" ] || continue
      pl_dnote "NOTE hard-remedies-dropped $p"
    done < "$RUN/deliver.hrdropped"
  fi
  pl_note_overrides
  pl_note_asked
  dm="$nl$(cat "$RUN/deliver.dm")$nl"
  while IFS="$TAB" read -r xy ix wt p pair; do
    [ -n "$p" ] || continue
    case "$dm" in *"$nl$p$nl"*) continue ;; esac
    # Index-current (worktree column blank, or a rename's original path): already staged as it must be.
    case "$pair" in *o) continue ;; esac
    case "$xy" in ?" ") continue ;; esac
    git -C "$CONSUMER" add -A -- ":(literal)$p" 2>>"$RUN/deliver.err" || refuse "deliver-stage" 2
  done < "$RUN/deliver.sel"
  # Each path `pull.sh record -- <path>` re-recorded, or apply, finish or merge absorbed (pl_writes_absorbed), for this theirs is
  # disclosed. After the staging above, so each NOTE says what this commit takes: `$RUN/deliver.dmsame` holds only merged and held paths,
  # and a path with no change (a missing file restored to its committed content) is in neither it nor the selection.
  if [ -f "$(pl_writes_file).rerecorded" ] && [ "$(sed -n 1p "$(pl_writes_file).rerecorded")" = "ai-dlc-pull-rerecorded 1 $(pl_theirs_sha)" ]; then
    sed -n '2,$p' "$(pl_writes_file).rerecorded" > "$RUN/deliver.rerecorded"
    awk -F'\t' '{print $4}' "$RUN/deliver.rows" > "$RUN/deliver.rowp"
    awk -F'\t' '{print $4}' "$RUN/deliver.sel" > "$RUN/deliver.selp"
    while IFS="$TAB" read -r p s; do
      [ -n "$p" ] || continue
      # in: the commit takes a change of it; left: it has a change and the commit takes none; same: it has no change.
      rw=in
      if grep -qxF -- "$p" "$RUN/deliver.dmsame" 2>/dev/null; then rw=left
      elif ! grep -qxF -- "$p" "$RUN/deliver.selp"; then
        rw=same; ! grep -qxF -- "$p" "$RUN/deliver.rowp" || rw=left
      elif ! grep -qxF -- "$p" "$RUN/deliver.dm" && ( git -C "$CONSUMER" diff --cached --quiet HEAD -- ":(literal)$p" 2>>"$RUN/deliver.err" ); then rw=same
      fi
      case "$rw:${s:-record}" in
        left:*) pl_dnote "NOTE pull-writes-rerecorded $p re-recorded by pull.sh ${s:-record}; nothing of it is in this commit" ;;
        same:*) pl_dnote "NOTE pull-writes-rerecorded $p re-recorded by pull.sh ${s:-record}; nothing of it is in this commit, because git shows no change to it (an edit that an earlier deliver of this pull committed is named in that commit's message)" ;;
        in:record) pl_dnote "NOTE pull-writes-rerecorded $p re-recorded by pull.sh record at the operator's request; edits made in it after the pull's last step are in this commit" ;;
        *) pl_dnote "NOTE pull-writes-rerecorded $p absorbed by pull.sh $s, which re-recorded it as the pull's own; changed between driver steps (a WORKLIST or step-7 edit, or yours); now in this commit" ;;
      esac
    done < "$RUN/deliver.rerecorded"
  fi
  bv="$(git -C "$DIST" show "${BASE}:VERSION" 2>/dev/null | tr -d '[:space:]')"
  tv="$(git -C "$DIST" show "${THEIRS}:VERSION" 2>/dev/null | tr -d '[:space:]')"
  subj="chore(ai-dlc-update): reconcile distribution ${bv:-$BASE} → ${tv:-$THEIRS}"
  n_notes="$(pl_note_rows "$CONSUMER")"
  [ ! -s "$RUN/deliver.notes" ] || n_notes="$(printf '%s\n%s\n' "$n_notes" "$(cat "$RUN/deliver.notes")" | sed '/^$/d')"
  { printf '%s\n\n' "$subj"
    printf 'Buckets applied: %s. Conflicts adjudicated (hook-recorded answers): %s.\n' \
      "$(pl_run_outs "$GD" | awk -F'\t' '$1 == "RESOLVED"' | sort -u | wc -l | tr -d ' ')" \
      "$(awk -F'\t' 'NR > 1 && $4 == "operator"' "$CONSUMER/$DECISIONS_REL" 2>/dev/null | wc -l | tr -d ' ')"
    printf 'Overrides resolved before the first apply: %s.\n' "$(cat "$RUN/deliver.ovrn")"
    printf 'Log: %s\n' "$REPORT_REL"
    [ -z "$n_notes" ] || { printf '\nNOTE rows:\n'; printf '%s\n' "$n_notes" | tr '\t' ' '; }
  } > "$RUN/commit.msg"
  pl_deliver_commit
  # The pull's writes are committed: `<pull-writes>.delivered` names this theirs, so the next theirs's
  # unfinished check (pl_writes_unfinished) does not read an operator edit kept in those files as this pull.
  printf '%s\n' "$(pl_theirs_sha)" > "$(pl_writes_file).delivered" \
    || echo "pull: $(pl_writes_file).delivered could not be written; the next pull may read this delivered pull as unfinished" >&2
  rm -f "$(pl_hr_file)"
  # The report-restarted record is marked delivered: still read by this pull's PR body (a re-deliver too), replaced by the next restart.
  pl_restart_mark_delivered
  # The PR body is rendered and bounded BEFORE the push: an oversize body never leaves a pushed branch with no PR.
  pl_pr_body "$CONSUMER" > "$RUN/pr-body.md" || refuse "deliver-pr-body" 2
  n="$(wc -c < "$RUN/pr-body.md" | tr -d ' ')"
  if [ "$n" -gt 60000 ]; then
    echo "pull: the PR body is $n bytes after bounding, over 60000; nothing was pushed. The commit is made, and a deliver re-run skips it: shorten the long rows of $DECISIONS_REL (or the report's region) and re-run deliver." >&2
    refuse "deliver-pr-body-oversize" 2
  fi
  # Push: the consumer's own pre-push runs. A red push is the model's to diagnose.
  git -C "$CONSUMER" remote get-url origin >/dev/null 2>&1 || refuse "deliver-no-remote" 2
  git -C "$CONSUMER" push -u origin "$br" > "$RUN/push.log" 2>&1
  rc=$?
  [ "$rc" -eq 0 ] || { echo "DECIDE push-red $RUN/push.log"; exit 3; }
  # An open PR is edited by NUMBER (its base stands); a failed edit or create is the push-red class: the branch is pushed,
  # fix gh and re-run deliver, which finds the PR through the lookup above.
  if [ -n "$prn" ]; then
    ( gh pr edit "$prn" --body-file "$RUN/pr-body.md" > "$RUN/pr.out" 2>"$RUN/pr.err" ) || { echo "DECIDE pr-failed $RUN/pr.err"; exit 3; }
    echo "DECIDE pr $pru updated"
    exit 0
  fi
  [ -n "$cut" ] || { echo "ASK base-confirm $br - No reflog line names the branch this one was cut from: which branch should the PR merge into? (premise: $(git -C "$CONSUMER" rev-parse --git-path logs/HEAD 2>/dev/null || echo .git/logs/HEAD):1)"; exit 3; }
  url="$( ( gh pr create --base "$cut" --head "$br" --title "$subj" --body-file "$RUN/pr-body.md" 2>"$RUN/pr.err" ) )" || { echo "DECIDE pr-failed $RUN/pr.err"; exit 3; }
  echo "DECIDE pr $url opened"
  exit 0
}

# --- pr-body ------------------------------------------------------------------------------------
# pl_pr_table <decisions file> -- the decisions table's rows, BYTE-bounded: a cell over 400 bytes is
# cut (never inside a UTF-8 sequence) and ends `…`; rows stop once they would pass the byte budget in $2 (default 30000), and
# one line counts the rest and points at the decisions file in the PR's diff.
pl_pr_table() {
  LC_ALL=C awk -F'\t' -v rel="$DECISIONS_REL" -v q="'" -v budget="${2:-30000}" '
    function cell(s,   c) {
      if (length(s) <= 400) return s
      s = substr(s, 1, 400)
      while (s != "") { c = substr(s, length(s), 1); if (c < "\200" || c > "\277") break; s = substr(s, 1, length(s) - 1) }
      if (s != "" && substr(s, length(s), 1) >= "\300") s = substr(s, 1, length(s) - 1)
      return s "…"
    }
    NR > 1 && NF && !s[$0]++ {
      gsub(/\|/, "\\|")
      r = sprintf("| %s | `%s` | %s | %s | %s |", cell($1), cell($2), cell($4), cell($5), cell($6))
      if (over || acc + length(r) + 1 > budget) { over = 1; n++; next }
      acc += length(r) + 1; print r
    }
    END { if (n) printf "… %d more decision rows omitted — see `%s` in this PR%ss diff\n", n, rel, q }' "$1"
}
# The decisions file holds this pull's rows only (pl_decisions_epoch); each renders once. The body
# stays under 60000 bytes where it can: when the whole is larger, each region section is one line
# pointing at the report in the PR's diff. deliver refuses, before its push, a body still over.
pl_pr_body() {
  local c="${1:-}" t tp="${TMPDIR:-/tmp}/pull-pr" n nb nk dn fixed budget
  [ -n "$c" ] || usage
  t="$c/$DECISIONS_REL"
  # NOTE rows: the act-bearing kinds whole (never budgeted, never shrunk); every other kind once, with its
  # row count and its paths byte-bounded. The decisions table gets the room they leave.
  pl_note_rows "$c" > "$tp-a.$$"
  LC_ALL=C awk -F'\t' -v set="$PL_NOTE_FULL" 'index(set, " " $2 " ")' "$tp-a.$$" | tr '\t' ' ' > "$tp-n.$$"
  LC_ALL=C awk -F'\t' -v set="$PL_NOTE_FULL" '
    index(set, " " $2 " ") { next }
    # The open derivation-info-<scope> set is ONE line, at the place of its first kind: its scopes in input
    # (sorted) order with their row counts, byte-bounded, so no number of scopes pushes a closed kind out.
    index($2, "derivation-info-") == 1 { k = $2; if (!dm) ord[++m] = "derivation-info-*"
      if (!(k in dn)) dk[++dm] = k; dn[k]++; drows++; next }
    { k = $2; if (!(k in n)) ord[++m] = k; n[k]++
      if (!((k SUBSEP $3) in seen)) { seen[k SUBSEP $3] = 1; dp[k]++
        if (len[k] + length($3) + 2 <= 400) { pl[k] = pl[k] (pl[k] == "" ? "" : ", ") $3; len[k] += length($3) + 2; sh[k]++ } } }
    END { for (i = 1; i <= m; i++) { k = ord[i]
            if (k == "derivation-info-*" && dm) {
              l = sprintf("- `%s`: %d row(s) in %d scopes: ", k, drows, dm)
              for (j = 1; j <= dm; j++) { it = sprintf("%s%s (%d)", (j > 1 ? ", " : ""), dk[j], dn[dk[j]])
                if (length(l) + length(it) > 400) break
                l = l it }
              if (j <= dm) l = l " +" (dm - j + 1) " more scopes"
            } else
            l = sprintf("- `%s`: %d row(s); paths: %s%s", k, n[k], pl[k], (dp[k] > sh[k] ? " +" dp[k] - sh[k] " more" : ""))
            if (over || acc + length(l) + 1 > 8000) { over = 1; rk++; rn += (k == "derivation-info-*" && dm ? drows : n[k]); continue }
            acc += length(l) + 1; print l }
          if (rk) printf "… %d more NOTE kinds (%d rows) — see the commit message and the apply.out files under the consumer git dir\n", rk, rn }' "$tp-a.$$" > "$tp-k.$$"
  rm -f "$tp-a.$$"
  # Every byte the body adds for the NOTE rows is counted: each row's "- " prefix, the per-kind section
  # (capped at 8000 bytes above), the deliver notes, and 1500 for the section headings and their prose.
  nb="$(wc -c < "$tp-n.$$" | tr -d ' ')"; nb=$((nb + 2 * $(wc -l < "$tp-n.$$" | tr -d ' ')))
  nk="$(wc -c < "$tp-k.$$" | tr -d ' ')"
  dn=0; [ ! -s "${RUN:-/nonexistent}/deliver.notes" ] || dn=$(( $(wc -c < "$RUN/deliver.notes" | tr -d ' ') + 2 * $(wc -l < "$RUN/deliver.notes" | tr -d ' ') ))
  if [ $((nb + dn + 1500)) -gt 40000 ]; then
    rm -f "$tp-n.$$" "$tp-k.$$"
    echo "pull: the NOTE rows this pull must relay whole ($PL_NOTE_FULL) and the deliver notes are $((nb + dn)) bytes with their list prefixes, over the 38500 the body can carry; nothing was dropped and nothing was pushed. A 60000-byte PR body cannot carry them whole: stop and report to the operator the kinds and row counts (apply.out under the consumer git dir holds the rows), and ask which to relay before deliver is re-run." >&2
    return 1
  fi
  fixed=$((nb + nk + dn + 1500))
  budget=$((56000 - fixed)); [ "$budget" -le 30000 ] || budget=30000; [ "$budget" -ge 0 ] || budget=0
  {
    echo "### Decisions this pull took without asking"
    echo
    echo "Each row is a MODEL or SCRIPT decision; merging this PR approves them. Operator answers are recorded in \`${HIST_REL}\`."
    echo
    pl_pr_table "$t" "$budget" > "$tp-d.$$" 2>/dev/null
    if [ ! -s "$tp-d.$$" ]; then echo "none"; else
      echo "| kind | path | decider | verdict | evidence |"
      echo "|---|---|---|---|---|"
      cat "$tp-d.$$"
    fi
    if [ -s "$tp-k.$$" ]; then
      echo
      echo "### NOTE kinds of this pull's apply runs"
      echo
      echo "Each kind once, with its row count and paths; the rows themselves are in the pull's \`apply.out\` files under the consumer's git dir."
      echo
      cat "$tp-k.$$"
    fi
    if [ -s "$tp-n.$$" ]; then
      echo
      echo "### NOTE rows relayed whole"
      echo
      echo "Each row below is one the update skill has the model act on or adjudicate by hand (for example a \`derivation-unassessable\` row, a derivation the validator refused); none is cut."
      echo
      sed 's/^/- /' "$tp-n.$$"
    fi
    if [ -s "${RUN:-/nonexistent}/deliver.notes" ]; then
      echo
      echo "### Deliver notes"
      echo
      sed 's/^/- /' "$RUN/deliver.notes"
    fi
  } > "$tp-h.$$"
  rm -f "$tp-d.$$" "$tp-n.$$" "$tp-k.$$"
  # The report's region as the pull leaves it, and the region the first --verify of this pull
  # recorded (the dry-run view this PR's review replaces), when the two differ.
  local rep="$c/$REPORT_REL" gd rec
  : > "$tp-b.$$"; : > "$tp-r.$$"
  [ ! -f "$rep" ] || awk '/BEGIN GENERATED: reconcile-mechanical/{f=1} f{print} /END GENERATED: reconcile-mechanical/{f=0}' "$rep" > "$tp-b.$$"
  gd="$(gitdir_of "$c")" || gd=""
  rec="$gd/ai-dlc-approved-region"
  if [ -n "$gd" ] && [ -f "$rec" ] && [ "$(sed -n 1p "$rec")" = "ai-dlc-approved-region 1" ]; then
    sed -n '3,$p' "$rec" > "$tp-r.$$"
    ! cmp -s "$tp-r.$$" "$tp-b.$$" || : > "$tp-r.$$"
  fi
  n="$(cat "$tp-h.$$" "$tp-b.$$" "$tp-r.$$" | wc -c | tr -d ' ')"
  cat "$tp-h.$$"
  echo
  echo "### Reconcile region"
  echo
  if [ ! -f "$rep" ]; then echo "none (no report at \`$REPORT_REL\`)"
  elif [ ! -s "$tp-b.$$" ]; then echo "none (the report carries no region)"
  elif [ "$n" -gt 59000 ]; then echo "omitted ($(wc -c < "$tp-b.$$" | tr -d ' ') bytes): see \`$REPORT_REL\` in this PR's diff"
  else cat "$tp-b.$$"
  fi
  if [ -s "$tp-r.$$" ]; then
    echo
    echo "### Dry-run region (first verified for this pull)"
    echo
    if [ "$n" -gt 59000 ]; then echo "omitted ($(wc -c < "$tp-r.$$" | tr -d ' ') bytes): see \`$REPORT_REL\` in this PR's diff"
    else cat "$tp-r.$$"
    fi
  fi
  rm -f "$tp-h.$$" "$tp-b.$$" "$tp-r.$$"
}

cmd="${1:-}"; [ $# -gt 0 ] && shift
case "$cmd" in
  resolve) [ $# -ge 1 ] && [ $# -le 2 ] || usage; pl_resolve "$@" ;;
  gate)    [ $# -eq 4 ] || usage; pl_gate "$@" ;;
  dry-run) [ $# -eq 4 ] || usage; pl_dry_run "$@" ;;
  apply)   pl_apply "$@" ;;
  finish)  pl_finish "$@" ;;
  merge)   [ $# -eq 5 ] || usage; pl_merge "$@" ;;
  register-drift) [ $# -eq 5 ] || usage; pl_register_drift "$@" ;;
  deliver)
    while [ "${1:-}" = --whole ]; do
      [ -n "${2:-}" ] || usage
      PL_WHOLE="$PL_WHOLE${PL_WHOLE:+
}$2"; shift 2
    done
    [ $# -eq 4 ] || usage; pl_deliver "$@" ;;
  record)
    [ $# -eq 4 ] || { [ $# -ge 6 ] && [ "$5" = -- ]; } || usage
    pl_record "$@" ;;
  pr-body) [ $# -eq 1 ] || usage; pl_pr_body "$@" ;;
  cut-from) [ $# -eq 2 ] || usage; pl_cut_from "$@" ;;
  merge-approval) [ $# -eq 1 ] || usage
    pl_merge_approval "$1" "$(sed -n 1p "$(gitdir_of "$1")/ai-dlc-pull/dirty-snapshot" 2>/dev/null | awk '{print $3}')" ;;
  *) usage ;;
esac
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
pl_main "$@"
