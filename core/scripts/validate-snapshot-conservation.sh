#!/bin/bash
#
# AI/DLC Snapshot Eviction-Conservation Validator  (Check 35)
#
# WHAT IT ASKS. Rule 25(a) says superseded content MOVES to a history file and is
# never deleted. Every mechanism around that rule verifies the file's SIZE. Nothing
# verified the MOVE. This asks the one question the byte budget cannot: of the lines
# that left pipeline-snapshot.md since the last gate, how many now exist nowhere in
# the repository at all?
#
# WHY A SIZE CHECK CANNOT ANSWER IT. validate-artifact-budget.sh passes a snapshot
# that got smaller. Getting smaller is exactly what destruction and conservation
# have in common; the budget is satisfied identically either way. The remedy that
# shrinks the file and the remedy that preserves its content are the same remedy
# only if someone checks.
#
# WHY THE PREDICATE IS SURVIVAL AND NOT COVERAGE. The obvious join -- "deletions
# from the snapshot must be matched by additions to the history file" -- was
# measured against the reference consumer and does not work. Over one sprint, SIX of
# the seven largest evictions DID write to the history file in the same commit, and
# FOUR of those six still destroyed 75% or more of what they removed. The clearest
# case deleted 244 substantive lines, moved 61, and left a note behind saying the
# cycles had been moved to the history file and could be read there. A line-count
# join scores that as a partial pass. Asking whether the text still exists scores it
# correctly, because that is the actual question Rule 25(a) asks.
#
# The history file is not where this goes wrong. Across the same corpus, 17 commits
# touch it and NOT ONE deletes a line from it: append-only holds. What fails is
# coverage, and coverage is invisible to anything that counts lines on both sides.
#
# THE MEASURED HARM. In the reference consumer's sprint 300: of 2,524 substantive
# lines removed from the snapshot, 2,141 -- 84% -- are absent from the repository
# entirely. Gate dispositions, operator override citations, adversarial pass
# verdicts. 69 of the 70 commits touching the file destroyed at least one line.
#
# WHY THE THRESHOLD IS NOT 1. That 69-of-70 is the whole design problem. A check
# firing on any destroyed line fires on essentially every snapshot commit, and an
# unmeasured lint is one the operator turns off -- which is worse than no check.
# The per-commit distribution is bimodal with a real gap: the destroyed-line counts
# run 1..35, then jump to 62, 68, 76, 100, 121, 165, 202, 231, 244, 327. Any
# threshold in 36..62 selects the SAME ten commits and covers 75% of all destroyed
# lines. 40 sits inside that gap, so the number is read off the distribution rather
# than chosen. Override AI_DLC_SNAPSHOT_CONSERVATION_FLOOR.
#
# WHAT IT DELIBERATELY DOES NOT CATCH. A line that was reworded rather than removed
# reads as destroyed here, because its old form genuinely is gone. That is the
# check's false-positive class and the threshold is what bounds it: ordinary
# rewording lands in the 1..35 band the gap excludes. It is stated here rather than
# suppressed, because a filter clever enough to tell a reworded line from a deleted
# one is also clever enough to drop a real one.
#
# USAGE
#   validate-snapshot-conservation.sh [options]
#
#   --root <dir>           project root. Default: resolved by walking up from this
#                          script, then CLAUDE_PROJECT_DIR, then the cwd.
#   --base <sha>           compare against this commit instead of the newest
#                          resolvable gate sha. The fixture drives the check this
#                          way, and it is how a gate replays an earlier interval.
#   --gate-metrics <path>  gate-metrics.jsonl to read the base sha from. Default:
#                          the first of the known artifact locations that exists.
#   --snapshot <path>      snapshot to measure, repo-relative. Default:
#                          _bmad-output/pipeline-snapshot.md, then the docs/ variant.
#   --floor <n>            destroyed-line count at which the check FAILS. Default 40,
#                          read off the measured distribution above. Env override:
#                          AI_DLC_SNAPSHOT_CONSERVATION_FLOOR.
#   --warn-only            report the breach and exit 0. For a sprint-end posture
#                          where blocking helps nobody; never at a gate.
#   --quiet                suppress the per-run measurement lines. The FAIL block
#                          still goes to stderr.
#   --candidate <file>     judge a snapshot BEFORE it is written (snapshot-update.sh's
#                          pre-write refusal): the lines of the base snapshot that the
#                          candidate lacks, against the same survival test, over the
#                          tracked markdown EXCLUDING the snapshot's working copy, plus
#                          the candidate and --extra. Exit 1 only when the candidate's
#                          destroyed count reaches the floor AND exceeds the working
#                          copy's own, so a snapshot already red is never wedged and an
#                          op that conserves is never refused.
#   --extra <file>         with --candidate: lines the write will also append to the
#                          history file, counted as surviving.
#   -h, --help             print this header.
#
# Also honoured: AI_DLC_SNAPSHOT_CONSERVATION_MIN_LEN, the length, as awk counts it, below
# which a removed line is not treated as a record. Default 20.
#
# EXIT CODES
#   0  conserved, or not applicable (no usable base -- first sprint, no gate yet)
#   1  destruction at or above the floor
#   2  cannot evaluate (not a git repo, unparseable gate metrics, bad arguments,
#      a stage of the comparison that failed)
#
# A zero is never printed bare. Every run emits base_sha, lines_removed and
# lines_destroyed, so "nothing was destroyed" and "nothing was examined" can be told
# apart afterwards -- they are the same clean line otherwise, which is this repo's
# recurring defect.

vsc_main() {
set -uo pipefail

# --- AI_DLC_ROOT ------------------------------------------------------------
# Inline on purpose, in every script that needs it: a shared lib cannot fix this,
# because locating the lib is the same unsolved problem. install.sh splits what
# shares a parent in core/, so no fixed hop count from $0 reaches the root in both
# layouts. core/fixtures/validator-path-resolution asserts both agree.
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
  echo "ERROR: cannot resolve the project root from ${AI_DLC_SELF_DIR} (no .git or" >&2
  echo "  .claude/ marker in any parent). Set AI_DLC_PROJECT_ROOT to the repo root." >&2
  exit 2
}
# --- end AI_DLC_ROOT --------------------------------------------------------

ROOT="$AI_DLC_ROOT"
BASE=""
GATE_METRICS=""
SNAPSHOT=""
WARN_ONLY=0
QUIET=0
FLOOR="${AI_DLC_SNAPSHOT_CONSERVATION_FLOOR:-40}"
# A line shorter than this is a heading fragment, a bullet marker or a table rule.
# Matching those produces noise in both directions and none of them is a record.
MIN_LEN="${AI_DLC_SNAPSHOT_CONSERVATION_MIN_LEN:-20}"
SHOW=12
CANDIDATE=""
EXTRA=""

while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --root)          ROOT="${2:-}"; shift 2 ;;
    --base)          BASE="${2:-}"; shift 2 ;;
    --gate-metrics)  GATE_METRICS="${2:-}"; shift 2 ;;
    --snapshot)      SNAPSHOT="${2:-}"; shift 2 ;;
    --floor)         FLOOR="${2:-}"; shift 2 ;;
    --warn-only)     WARN_ONLY=1; shift ;;
    --quiet)         QUIET=1; shift ;;
    --candidate)     CANDIDATE="${2:-}"; shift 2 ;;
    --extra)         EXTRA="${2:-}"; shift 2 ;;
    -h|--help)
      sed -n '2,85p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
      exit 0 ;;
    *)
      echo "ERROR: unknown argument: $1" >&2
      exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "ERROR: $1 needs a value" >&2; exit 2; }
done

case "$FLOOR" in
  ''|*[!0-9]*) echo "ERROR: --floor must be a non-negative integer, got: $FLOOR" >&2; exit 2 ;;
esac

say() { [ "$QUIET" -eq 1 ] || printf '%s\n' "$*"; }

[ -d "$ROOT" ] || { echo "ERROR: --root is not a directory: $ROOT" >&2; exit 2; }

git -C "$ROOT" rev-parse --git-dir >/dev/null 2>&1 || {
  echo "ERROR: not a git repository: $ROOT" >&2
  echo "  This check is a git-derived join. Without history there is no BEFORE to" >&2
  echo "  compare against, and reporting conservation from one snapshot alone would" >&2
  echo "  be reporting a verdict it never computed." >&2
  exit 2
}

# ---------------------------------------------------------------------------
# The snapshot.
# ---------------------------------------------------------------------------
if [ -z "$SNAPSHOT" ]; then
  for cand in "_bmad-output/pipeline-snapshot.md" "docs/_bmad-output/pipeline-snapshot.md"; do
    [ -f "$ROOT/$cand" ] && { SNAPSHOT="$cand"; break; }
  done
fi
SNAPSHOT="${SNAPSHOT#"$ROOT"/}"

if [ -z "$SNAPSHOT" ] || [ ! -f "$ROOT/$SNAPSHOT" ]; then
  say "snapshot            : (absent)"
  say "verdict             : NOT-APPLICABLE -- EXAMINED NOTHING -- no pipeline-snapshot.md to evaluate."
  say "                      A pipeline before route.md Step 0 has not written one."
  exit 0
fi

# ---------------------------------------------------------------------------
# The base: the most recent gate sha that this repository can actually resolve.
#
# It walks BACKWARDS rather than taking the last record. Measured in the reference
# consumer, only 10 of 34 distinct recorded gate shas are resolvable -- the rest
# were written from worktrees or were rewritten afterwards. Taking the newest and
# exiting on failure would make the check unrunnable for the majority of gates
# while printing an error that looks like a repository problem.
# ---------------------------------------------------------------------------
if [ -z "$GATE_METRICS" ]; then
  for cand in "_bmad-output/implementation-artifacts/gate-metrics.jsonl" \
              "docs/_bmad-output/implementation-artifacts/gate-metrics.jsonl" \
              "_bmad-output/gate-metrics.jsonl"; do
    [ -f "$ROOT/$cand" ] && { GATE_METRICS="$cand"; break; }
  done
fi
GATE_METRICS="${GATE_METRICS#"$ROOT"/}"

BASE_SOURCE="--base"
if [ -z "$BASE" ]; then
  if [ -z "$GATE_METRICS" ] || [ ! -f "$ROOT/$GATE_METRICS" ]; then
    say "snapshot            : $SNAPSHOT"
    say "base_sha            : none"
    say "lines_removed       : 0"
    say "lines_destroyed     : 0"
    say "verdict             : NOT-APPLICABLE -- EXAMINED NOTHING -- no gate-metrics.jsonl, so no gate has"
    say "                      closed yet in this repository. There is no prior gate to"
    say "                      measure from. The first gate of the first sprint creates"
    say "                      the base this check reads on every gate after it."
    exit 0
  fi

  SHAS="$(grep -o '"sha"[[:space:]]*:[[:space:]]*"[0-9a-f]\{7,40\}"' "$ROOT/$GATE_METRICS" 2>/dev/null \
          | sed 's/.*"\([0-9a-f]\{7,40\}\)".*/\1/')"
  if [ -z "$SHAS" ]; then
    echo "ERROR: $GATE_METRICS exists but carries no parseable \"sha\" field." >&2
    echo "  The file is present, so this is not a first-sprint absence -- it is a" >&2
    echo "  metrics file this check cannot read, and treating that as 'nothing to" >&2
    echo "  compare' would report a clean line from a broken input." >&2
    exit 2
  fi

  # Newest-first, stopping at the first sha this repository can resolve. A gate writes one
  # row per check, so a sha repeats; each is asked once, at its NEWEST position. Deduplicating
  # before the reversal would keep the oldest position and could choose a different base.
  WALK="$(printf '%s\n' "$SHAS" | awk '{a[NR]=$0} END{for(i=NR;i>0;i--) if (!seen[a[i]]++) print a[i]}')" || {
    echo "ERROR: cannot evaluate -- the recorded gate shas could not be put in newest-first order, so no base was chosen." >&2
    exit 2
  }
  while read -r s; do
    [ -n "$s" ] || continue
    git -C "$ROOT" cat-file -e "${s}^{commit}" 2>/dev/null || continue
    ( git -C "$ROOT" merge-base --is-ancestor "$s" HEAD ) 2>/dev/null || continue
    BASE="$s"; break
  done <<< "$WALK"

  BASE_SOURCE="$GATE_METRICS"

  if [ -z "$BASE" ]; then
    say "snapshot            : $SNAPSHOT"
    say "base_sha            : none"
    say "gate_shas_recorded  : $(printf '%s\n' "$SHAS" | LC_ALL=C sort -u | wc -l | tr -d ' ')"
    say "lines_removed       : 0"
    say "lines_destroyed     : 0"
    say "verdict             : NOT-APPLICABLE -- EXAMINED NOTHING -- none of the recorded gate shas resolves"
    say "                      to a commit reachable from HEAD. Shas written from a"
    say "                      worktree, or rewritten by a rebase, are not defects here."
    exit 0
  fi
else
  ( git -C "$ROOT" cat-file -e "${BASE}^{commit}" ) 2>/dev/null || {
    echo "ERROR: --base is not a commit in this repository: $BASE" >&2
    exit 2
  }
fi

# ---------------------------------------------------------------------------
# The lines that left, and whether they still exist anywhere.
#
# Two lines are the same line only when their bytes are the same. Every sort, comm, sed and cut below that
# carries snapshot or corpus text runs under LC_ALL=C: a locale's collation can call two different lines equal,
# and a sed or cut can stop at a byte its locale cannot read, which would cut the text short. Blanks are
# therefore trimmed as ASCII blanks only. The awk length tests keep the caller's locale: an awk that reads
# multibyte text counts characters there, and one that does not counts bytes.
# ---------------------------------------------------------------------------
TMPROOT="$(mktemp -d "${TMPDIR:-/tmp}/aidlc-conserve.XXXXXX")" || {
  echo "ERROR: cannot create a temporary directory." >&2; exit 2; }
trap 'rm -rf "$TMPROOT"' EXIT

CAND="$TMPROOT/candidates"
CORPUS="$TMPROOT/corpus"
DESTROYED="$TMPROOT/destroyed"

# A line list cut short by a failed stage reads as fewer lines removed or destroyed, so a failure exits 2.
# Call these from vsc_main itself, never inside a pipeline or $( ), where the exit would end only the subshell.
vsc_unjudged() { echo "ERROR: $1, so nothing was judged." >&2; exit 2; }
# vsc_minus <a> <b> <out>: the lines of sorted <a> that sorted <b> lacks.
vsc_minus() { LC_ALL=C comm -23 "$1" "$2" > "$3" || vsc_unjudged "two line lists could not be compared (comm exit $?)"; }

# vsc_lookup <key file>: of the corpus lines on stdin, pass the ones that are byte for byte a key, so the
# sort below orders those and not the whole corpus.
# END writes the count of lines SCANNED to $TMPROOT/scanned. An empty corpus is judged on that count:
# lines passed is 0 when everything was destroyed, which is a verdict and not an empty corpus.
vsc_lookup() {
  VSC_SCANNED="$TMPROOT/scanned" LC_ALL=C awk '
    FILENAME == ARGV[1] { key[$0] = 1; next }
    { n++; if ($0 in key) print }
    END { print n + 0 > ENVIRON["VSC_SCANNED"] }' "$1" -
}
# The count above, or 0 when the filter died before writing one.
vsc_scanned() {
  local n; n="$(cat "$TMPROOT/scanned" 2>/dev/null)"
  case "$n" in ''|*[!0-9]*) n=0 ;; esac
  printf '%s\n' "$n"
}
# vsc_built <lookup status> <sort status>: exit 2 when either stage failed, since a corpus cut short reads
# as destruction. The stages before them are not judged: the reader fails on a tracked file missing from
# disk, and the rest of the corpus still stands.
#
# THE READER is `grep -ah -e ''`, never cat: it prints every line and ends each file's last line, so a file with no
# final newline is not joined to what is read after it. An empty file is exit 1 there, which nothing judges.
vsc_built() {
  [ "$1" -eq 0 ] && [ "$2" -eq 0 ] && return 0
  echo "ERROR: the conservation corpus could not be built (lookup exit $1, sort exit $2), so nothing was judged." >&2
  exit 2
}

if [ -n "$CANDIDATE" ]; then
  [ -f "$CANDIDATE" ] || { echo "ERROR: --candidate is not a file: $CANDIDATE" >&2; exit 2; }
  git -C "$ROOT" cat-file -e "${BASE}:${SNAPSHOT}" 2>/dev/null || {
    say "verdict             : NOT-APPLICABLE -- the snapshot is not in the base commit."; exit 0; }
  vsc_norm() { # <file> <out> <what it is>; a file that is gone or cannot be opened reads as empty
    local in="$1"; [ -r "$in" ] || in=/dev/null
    LC_ALL=C sed 's/^[[:space:]]*//; s/[[:space:]]*$//' < "$in" | awk -v m="$MIN_LEN" 'length($0) >= m' | LC_ALL=C sort -u > "$2" \
      || vsc_unjudged "the lines of $3 could not be read"
  }
  git -C "$ROOT" show "${BASE}:${SNAPSHOT}" > "$TMPROOT/base.raw" 2>/dev/null || vsc_unjudged "the base snapshot could not be read"
  vsc_norm "$TMPROOT/base.raw" "$TMPROOT/base" "the base snapshot"
  vsc_norm "$CANDIDATE" "$TMPROOT/cand" "the candidate"
  # A working copy that is gone or cannot be opened counts as having removed nothing, so the write is still judged.
  VSC_CUR="$ROOT/$SNAPSHOT"; [ -r "$VSC_CUR" ] || VSC_CUR="$TMPROOT/base.raw"
  vsc_norm "$VSC_CUR" "$TMPROOT/cur" "the working copy"
  vsc_minus "$TMPROOT/base" "$TMPROOT/cand" "$TMPROOT/rc"
  vsc_minus "$TMPROOT/base" "$TMPROOT/cur" "$TMPROOT/rs"
  RC_N="$(wc -l < "$TMPROOT/rc" | tr -d ' ')"
  vsc_minus "$TMPROOT/rc" "$TMPROOT/rs" "$TMPROOT/newly"
  NEWLY="$(wc -l < "$TMPROOT/newly" | tr -d ' ')"
  say "candidate           : $RC_N line(s) of the base missing from it, $NEWLY of them removed by this write"
  if [ "$RC_N" -lt "$FLOOR" ] || [ "$NEWLY" -eq 0 ]; then
    say "verdict             : PASS -- below the floor of $FLOOR, or nothing newly removed."
    exit 0
  fi
  # Keyed on every line of the base, not on the candidate's removals alone: the working copy's
  # removals are looked up in this corpus too.
  ( cd "$ROOT" && git ls-files -z -- '*.md' ":(exclude)$SNAPSHOT" 2>/dev/null | LC_ALL=C xargs -0 grep -ah -e '' -- 2>/dev/null
    LC_ALL=C grep -ah -e '' -- "$CANDIDATE" ${EXTRA:+"$EXTRA"} ) \
    | LC_ALL=C sed 's/^[[:space:]]*//; s/[[:space:]]*$//' | vsc_lookup "$TMPROOT/base" | LC_ALL=C sort -u > "$CORPUS"
  VSC_ST=("${PIPESTATUS[@]}"); vsc_built "${VSC_ST[2]}" "${VSC_ST[3]}"
  [ "$(vsc_scanned)" -gt 0 ] || { echo "ERROR: the conservation corpus is empty." >&2; exit 2; }
  vsc_minus "$TMPROOT/rc" "$CORPUS" "$DESTROYED"
  GONE="$(wc -l < "$DESTROYED" | tr -d ' ')"
  vsc_minus "$TMPROOT/rs" "$CORPUS" "$TMPROOT/gone-cur"
  GONE_CUR="$(wc -l < "$TMPROOT/gone-cur" | tr -d ' ')"
  say "lines_destroyed     : $GONE in the candidate, $GONE_CUR in the working copy (floor $FLOOR)"
  if [ "$GONE" -lt "$FLOOR" ] || [ "$GONE" -le "$GONE_CUR" ]; then
    say "verdict             : PASS -- this write does not take destruction to the floor."
    exit 0
  fi
  {
    echo "FAIL: this write leaves $GONE line(s) removed from $SNAPSHOT since ${BASE:0:9} in no tracked markdown file (floor $FLOOR; $GONE_CUR before it)."
    head -n "$SHOW" "$DESTROYED" | LC_ALL=C sed 's/^/        /' | LC_ALL=C cut -c1-118
    echo "      Rule 25(a): superseded content is MOVED, never deleted. Use --move-to-history <section> <match>"
    echo "      (appends the line to pipeline-snapshot-history.md first) instead of --line-delete, --close-item,"
    echo "      --row-delete or --line-replace on lines that carry a record."
  } >&2
  exit 1
fi

# Both sides are normalised the same way -- leading and trailing whitespace
# stripped -- so that content re-indented on its way into the history file still
# reads as conserved. Normalising only one side would manufacture destruction out
# of a bullet that changed nesting depth. The diff is asked for as plain text whatever the
# repository's settings, and its header is dropped by position, since a removed line can look like one.
git -C "$ROOT" diff --text --no-color --no-ext-diff --no-textconv "$BASE" -- "$SNAPSHOT" 2>/dev/null \
  | LC_ALL=C sed -n '1,/^@@/d; s/^-//p' \
  | LC_ALL=C sed 's/^[[:space:]]*//; s/[[:space:]]*$//' \
  | awk -v m="$MIN_LEN" 'length($0) >= m' \
  | LC_ALL=C sort -u > "$CAND" || vsc_unjudged "the removed lines could not be read"

REMOVED="$(wc -l < "$CAND" | tr -d ' ')"

say "snapshot            : $SNAPSHOT"
say "base_sha            : ${BASE:0:9}  (from ${BASE_SOURCE})"
say "floor               : $FLOOR destroyed line(s)"
say "lines_removed       : $REMOVED  (substantive, >= ${MIN_LEN} chars, deduplicated)"

if [ "$REMOVED" -eq 0 ]; then
  say "lines_destroyed     : 0"
  say "verdict             : PASS -- nothing substantive left the snapshot since the base."
  exit 0
fi

# The conservation corpus is every tracked markdown file in the WORKING TREE, which
# is what makes an uncommitted move count as a move. It includes the snapshot
# itself: content relocated within the file was never evicted. Every line is read; only
# those that could match a removed line are sorted.
( cd "$ROOT" && git ls-files -z -- '*.md' 2>/dev/null | LC_ALL=C xargs -0 grep -ah -e '' -- 2>/dev/null ) \
  | LC_ALL=C sed 's/^[[:space:]]*//; s/[[:space:]]*$//' \
  | vsc_lookup "$CAND" | LC_ALL=C sort -u > "$CORPUS"
VSC_ST=("${PIPESTATUS[@]}"); vsc_built "${VSC_ST[2]}" "${VSC_ST[3]}"

CORPUS_LINES="$(vsc_scanned)"
if [ "$CORPUS_LINES" -eq 0 ]; then
  echo "ERROR: the conservation corpus is empty -- no tracked *.md files under $ROOT." >&2
  echo "  Every removed line would score as destroyed against an empty corpus, so this" >&2
  echo "  is reported as unevaluable rather than as total destruction." >&2
  exit 2
fi
say "corpus_lines        : $CORPUS_LINES  (lines scanned, tracked *.md, working tree)"

# Set membership, not pattern matching. Both sides are sorted, normalised line sets,
# so a candidate is conserved exactly when it appears in the corpus set and the
# whole verdict is one comm. A line that moved and was re-indented is conserved,
# which a raw substring search of the corpus would miss.
vsc_minus "$CAND" "$CORPUS" "$DESTROYED"

GONE="$(wc -l < "$DESTROYED" | tr -d ' ')"
say "lines_destroyed     : $GONE  (present in NO tracked markdown file)"

if [ "$GONE" -lt "$FLOOR" ]; then
  say "verdict             : PASS -- $((REMOVED - GONE)) of $REMOVED removed line(s) still exist; $GONE below the floor of $FLOOR."
  exit 0
fi

if [ "$WARN_ONLY" -eq 1 ]; then
  echo "WARN: $GONE line(s) removed from $SNAPSHOT exist nowhere in the repository."
else
  echo "FAIL: $GONE line(s) removed from $SNAPSHOT exist nowhere in the repository." >&2
fi

{
  echo ""
  echo "      Rule 25(a): superseded snapshot content is MOVED to"
  echo "      pipeline-snapshot-history.md, never deleted. These lines were removed"
  echo "      from the snapshot since ${BASE:0:9} and are not present in any tracked"
  echo "      markdown file -- not in the history file, not in an archive, not"
  echo "      elsewhere in the snapshot:"
  echo ""
  head -n "$SHOW" "$DESTROYED" | LC_ALL=C sed 's/^/        /' | LC_ALL=C cut -c1-118
  if [ "$GONE" -gt "$SHOW" ]; then
    echo "        ... and $((GONE - SHOW)) more."
  fi
  cat <<'EOF'

      REMEDY. Recover them from git and append them verbatim to
      pipeline-snapshot-history.md, then re-run:

        git show "${base}:<snapshot path>" > /tmp/snapshot-before.md

      and take the missing entries from it. The history file is append-only, so
      adding to it cannot break anything a later gate reads.

      This is not a size complaint. The byte budget is a separate check and it
      passes on a snapshot that got smaller either way -- getting smaller is what
      destruction and conservation have in common. What this reports is that the
      content did not go anywhere.
EOF
} >&2

[ "$WARN_ONLY" -eq 1 ] && exit 0
exit 1
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vsc_main "$@"
