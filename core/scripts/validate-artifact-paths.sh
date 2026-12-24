#!/usr/bin/env bash
# validate-artifact-paths.sh — hold a CONSUMER's real filenames to the declared path grammar.
#
#   validate-artifact-paths.sh [--root <dir>] [--grammar <file>] [--report]
#
# WHAT IT IS FOR, and what it is NOT. `validate-enforcement-map.sh` I82 holds core's own
# PRESCRIPTIONS to `artifact-path-grammar.md`; `migrate-artifact-paths.sh` moves a consumer's
# tree onto it once. Neither of them stops the tree drifting back off it the next sprint, and a
# convention with a one-time migration behind it is a convention with a half-life. This is the
# standing arm: it reads REAL tracked filenames, every push.
#
# THE GRAMMAR ITSELF SAYS THIS READER IS THE ONE THAT CAN SEE WHAT I82 CANNOT. A prescription
# is written with placeholders, so `story-<id>-<slug>.md` conforms syntactically while every
# expansion of it carries a sprint number inside `<id>`. Only a reader looking at expanded
# filenames can tell.
#
# ---------------------------------------------------------------------------------------------
# WHAT BLOCKS A PUSH, AND WHY IT IS NOT "EVERY NON-CONFORMING PATH". Measured on the reference
# consumer the day this shipped, immediately after the migration ran for real:
#
#     paths the migration would still MOVE            0     <- what this arm blocks on
#     REFUSED by the migration, still non-conforming  48     45 ambiguous, 3 with no area
#     under a stories/ directory, DEFERRED             1024
#
# Blocking on all 1072 would wedge first contact on a tree whose operator has already done
# everything core asked of them. A gate that fires on a tree nobody can clean is a gate the
# operator turns off, and then nothing is enforced at all.
#
# THE STORY DEFERRAL IS GONE as of the release that moved the corpus under `s<N>/`; what remains
# of it is `STORY-NO-SPRINT`, the individual files the migration can place nowhere. Same principle,
# one grain finer: the class is no longer "this directory is hard", it is "this file cannot be
# placed", and it leaves the moment the file names a sprint the migration can read. The migration
# RECOVERS one from the file's own `**Sprint:** <N>` header, then from a leading number in the
# basename, before refusing -- so this class is what survives BOTH readings, not merely what the
# name fails to spell. A rename is one remedy and adding that header is the other.
#
# So the blocking set is exactly THE SET THE MIGRATION WOULD MOVE: non-conforming, unambiguous,
# with a derivable area and a derivable sprint. That set is empty on a migrated tree and grows the
# moment a sprint writes `s302-foo.md` at an area root -- which is the regrowth this exists to
# stop. Its remedy is one command.
#
# NOTHING IS EXEMPTED BY A LIST. Every non-blocking class is COMPUTED from the path itself, so
# it cannot go stale, cannot be added to by hand, and leaves the class the instant the
# obstruction is removed -- an ambiguous name the operator renames blocks the next push if they
# rename it wrong. A declared exemption ledger is the shape this repo keeps finding defects in;
# there is no list here to fall out of date.
#
# EVERY NON-BLOCKING CLASS IS STILL PRINTED, with its count and its reason. Silence about 1072
# non-conforming files would be this repo's own named defect one layer out.
# ---------------------------------------------------------------------------------------------
#
# --report adds the census -- per-class counts by area, and the story-corpus spelling split that
# the deferral turns on. It does NOT change the verdict or the exit code, deliberately: a
# reporting flag that also relaxes the gate is a gate with an off switch in its own usage line.
#
# Exit codes:
#   0  -- no blocking finding (including NOT-APPLICABLE: nothing tracked under any scan root)
#   1  -- at least one blocking finding
#   2  -- usage error, or the grammar/areas/scan-roots could not be resolved
#
# The whole program is vap_main, so a fixture can SOURCE this file and call it in process; nothing above
# the guard at the end runs in the sourcing shell except that definition. --help reads this file through
# BASH_SOURCE[0], never $0, which in a sourcing shell names the caller.
vap_main() {
set -uo pipefail

PROG="validate-artifact-paths.sh"
ROOT="."
GRAMMAR_ARG=""
REPORT=0

while [ $# -gt 0 ]; do
  case "$1" in
    --report) REPORT=1; shift ;;
    --root)   ROOT="${2:-}"; [ -n "$ROOT" ] || { echo "$PROG: --root needs a directory" >&2; exit 2; }; shift 2 ;;
    --grammar) GRAMMAR_ARG="${2:-}"; [ -n "$GRAMMAR_ARG" ] || { echo "$PROG: --grammar needs a file" >&2; exit 2; }; shift 2 ;;
    -h|--help) sed -n '2,50p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "$PROG: unknown option '$1'" >&2
       echo "usage: $PROG [--root <dir>] [--grammar <file>] [--report]" >&2
       exit 2 ;;
  esac
done

# BESIDE THIS SCRIPT, never located by walking up from it. install.sh splits what shares a
# parent in this repo (`core/scripts/<x>` -> `scripts/ai-dlc/<x>`), and I33 fails the build on a
# core file reached by walking up from another.
SELF_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CONFIG="$SELF_DIR/artifact-path-config.sh"
[ -f "$CONFIG" ] || { echo "$PROG: no artifact-path-config.sh beside this script at '$CONFIG'." >&2
                      echo "  It is the single home of the scan roots, the areas and the sprint-token" >&2
                      echo "  expression. Without it this would have to guess all three, and a guessed" >&2
                      echo "  empty root set reports a fully-conforming tree without reading a file." >&2
                      exit 2; }

# Resolve --grammar before the cd, for the reason migrate-artifact-paths.sh states: it is the
# caller's path, relative to where they are standing.
if [ -n "$GRAMMAR_ARG" ]; then
  case "$GRAMMAR_ARG" in /*) : ;; *) GRAMMAR_ARG="$(pwd)/$GRAMMAR_ARG" ;; esac
fi

[ -d "$ROOT" ] || { echo "$PROG: not a directory: $ROOT" >&2; exit 2; }
cd "$ROOT" || exit 2
ROOT_ABS="$(pwd)"

git rev-parse --is-inside-work-tree >/dev/null 2>&1 \
  || { echo "$PROG: $ROOT_ABS is not a git work tree. The subject is the TRACKED artifact set;" >&2
       echo "  scanning the filesystem instead would judge build output and scratch files the" >&2
       echo "  grammar never governed." >&2; exit 2; }

# `--root "$ROOT_ABS"` IS SAID, NOT INHERITED. This used to hand the resolver the cwd by
# omission, which was correct only while the resolver's default WAS the cwd. It resolves its own
# root now, and a distribution copy of it pointed at a consumer would answer about the
# distribution -- so the tree this run is about is named, once, by the one program that knows it.
cfg() { # <mode> -> the resolver's answer, or die with its own message
  local out rc
  if [ -n "$GRAMMAR_ARG" ]; then out="$(exec bash "$CONFIG" "$1" --root "$ROOT_ABS" --grammar "$GRAMMAR_ARG" 2>&1)"; rc=$?
  else                           out="$(exec bash "$CONFIG" "$1" --root "$ROOT_ABS" 2>&1)"; rc=$?; fi
  if [ "$rc" -ne 0 ]; then
    echo "$PROG: artifact-path-config.sh $1 failed (rc=$rc):" >&2
    printf '%s\n' "$out" >&2
    exit 2
  fi
  printf '%s\n' "$out"
}

GRAMMAR="$(cfg --grammar-file)"
SCAN_ROOTS="$(cfg --scan-roots)" || exit 2
AREAS="$(cfg --areas)" || exit 2
TOKEN_RE="$(cfg --token-re)"
SLOT_RE="$(cfg --slot-re)"

N_AREAS="$(printf '%s\n' "$AREAS" | grep -c .)"
N_ROOTS="$(printf '%s\n' "$SCAN_ROOTS" | grep -c .)"

TMP="$(mktemp -d "${TMPDIR:-/tmp}/apval-XXXXXX")" || exit 2
trap 'rm -rf "$TMP"' EXIT
printf '%s\n' "$AREAS" > "$TMP/areas"
# THE CONSUMER'S not-sprint-ids, read by the one resolver and handed to the classifier as a FILE.
# An empty file is no declaration: the mask is then the identity and every row is what it was.
cfg --not-sprint-ids > "$TMP/nsi"
: > "$TMP/nsi.none"
SYNTAX="$(cfg --consumer-syntax)"

# THE SUBJECT IS TRACKED FILES UNDER THE SCAN ROOTS. `git ls-files` with a pathspec per root, so
# a root that matches nothing contributes nothing rather than erroring the whole read.
#
# NUL-DELIMITED, RAW PATHS. A plain `ls-files` prints a path holding a non-ASCII byte, a quote or a
# backslash C-QUOTED (`"docs/retro/s322/caf\303\251.md"`), and the classifier then judges a string
# that names no file: its leading `"` moves every component, so a conforming path is BLOCKED.
# `-z` prints every path as its bytes whatever `core.quotePath` says. Both count lines below count
# NUL records, so they count the same paths.
#
# A TAB OR A NEWLINE IN THE PATH cannot travel through the classifier's tab-separated rows, and the
# migrator never moves one (`UNSAFE-NAME` there), so it is never BLOCKING here: it is listed
# shell-quoted under REPORTED as UNSAFE-NAME and is not classified.
: > "$TMP/paths.z"
: > "$TMP/paths"
: > "$TMP/unsafe"
git ls-files -z 2>/dev/null > "$TMP/all.z"
SCANNED_ALL=0
while IFS= read -r -d '' p; do SCANNED_ALL=$((SCANNED_ALL + 1)); done < "$TMP/all.z"
while IFS= read -r r; do
  [ -n "$r" ] || continue
  git ls-files -z -- "$r" 2>/dev/null >> "$TMP/paths.z"
done <<EOF
$SCAN_ROOTS
EOF
_NL=$'\n'; _TAB=$'\t'
while IFS= read -r -d '' p; do
  [ -n "$p" ] || continue
  case "$p" in
    *"$_NL"*|*"$_TAB"*) printf '%q\n' "$p" >> "$TMP/unsafe" ;;
    *)                  printf '%s\n' "$p" >> "$TMP/paths" ;;
  esac
done < "$TMP/paths.z"
LC_ALL=C sort -u -o "$TMP/paths" "$TMP/paths"
LC_ALL=C sort -u -o "$TMP/unsafe" "$TMP/unsafe"
N_UNSAFE="$(grep -c . "$TMP/unsafe" || true)"
N_SUBJECT=$(( $(grep -c . "$TMP/paths" || true) + N_UNSAFE ))

# --- the classification -------------------------------------------------------
#
# ONE PASS, NO SUBPROCESS PER FILE. The migration spawns several per component and takes
# minutes on a 5000-file consumer; that is fine for a thing the operator runs once and
# disqualifying for a thing that runs on every push.
#
# TOKEN DETECTION USES THE RESOLVER'S EXPRESSION VERBATIM. Enumerating the sprint NUMBERS a
# component names needs a second reading of the same component, and the two are asserted to
# agree on every component this reads -- a component the expression flags but the enumeration
# finds no number in would silently become "unambiguous" and get queued for a move.
#
# ONE CLASSIFIER, USED BY THE PROBE BELOW AND BY THE REAL RUN. A probe that exercises a COPY of
# the predicate proves the copy.
classify() { # <paths-file> <not-sprint-ids file> -> CLASS<TAB>path<TAB>detail, one row per path
awk -v areas_file="$TMP/areas" -v nsi_file="$2" -v tokenre="$TOKEN_RE" -v slotre="$SLOT_RE" -v roots="$(printf '%s ' $SCAN_ROOTS)" '
# A LEGACY STORY PATH IS NON-CONFORMING BY POSITION, WHATEVER IT IS CALLED. The grammar places
# `stories/` only under `s<N>/`, so a `stories/` directory with no `s<N>/` component above it
# cannot hold a conforming file. That is what replaced the whole-corpus deferral: the ambiguity
# that forced it -- `story-297-1-slug.md` reads equally as sprint 297 story 1 and as story INDEX
# 297 -- lives in the NAME, and position never had it.
#
# THIS MIRRORS migrate-artifact-paths.sh AND MUST, in both directions: the blocking set here is
# asserted EQUAL to that script`s move set, so a path one of them normalises and the other does
# not is a disagreement about a file, not a difference of opinion about a rule.
function legacy_story(p,   head, f, m, k) {
  if (p !~ /(^|\/)stories\//) return 0
  head = p; sub(/\/stories\/.*$/, "", head)
  m = split(head, f, "/")
  for (k = 1; k <= m; k++) if (f[k] ~ /^s[0-9]+$/) return 0
  return 1
}
# `story-297-1-…` -> `story-s297-1-…`, so the ONE token expression below reads it. Both numbers
# must be numeric: `story-168-process-A.md` and a basename already in the `story-<M>-<slug>` form
# are left alone rather than having an index read as a sprint.
function story_norm(b) {
  if (b !~ /^story-[0-9]+-[0-9]+/) return b
  return "story-s" substr(b, 7)
}
function comp_numbers(comp,   norm, f, m, j, out) {
  # `sprint-247` and `s247` are one token in two spellings; normalising collapses them so the
  # split below sees one form. `sprint-status` normalises to `sstatus` and matches nothing,
  # which is the answer: a token needs digits.
  norm = comp; gsub(/sprint-/, "s", norm)
  m = split(norm, f, /[-.]/)
  out = ""
  for (j = 1; j <= m; j++) if (f[j] ~ /^[sS][0-9]+$/) out = out " " (substr(f[j], 2) + 0)
  return out
}
# THE DECLARED NOT-SPRINT IDS, MASKED OUT OF A COPY OF THE COMPONENT before any token is read.
# An occurrence bounded on the left by the component start or `-` and on the right by the end, `-`
# or `.` becomes `_`, which no token can contain; the bounding `-` stays and every occurrence goes.
# Literal and case-insensitive (`index` over `tolower`), never a regex. A component that is wholly
# a sprint token is never masked, so a declaration cannot hide the slot. The mask feeds every
# enumeration below; what is PRINTED is always the original component.
function mask(comp,   k, id, L, pos, off, left, right) {
  if (nn == 0 || comp ~ /^([sS]|[sS][pP][rR][iI][nN][tT]-)[0-9]+$/) return comp
  for (k = 1; k <= nn; k++) {
    id = nsi[k]; L = length(id); off = 0
    while ((pos = index(substr(tolower(comp), off + 1), id)) > 0) {
      pos += off
      left = (pos == 1) ? "-" : substr(comp, pos - 1, 1)
      right = substr(comp, pos + L, 1)
      if (left == "-" && (right == "" || right == "-" || right == "."))
        comp = substr(comp, 1, pos - 1) "_" substr(comp, pos + L)
      off = pos
    }
  }
  return comp
}
BEGIN {
  while ((getline a < areas_file) > 0) if (a != "") areas[++na] = a
  nn = 0
  while ((getline a < nsi_file) > 0) if (a != "") nsi[++nn] = a
  nr = split(roots, rootv, " ")
}
{
  p = $0
  if (p == "") next
  # Every row prints `orig`. `p` may carry a normalised story basename, and reporting that back to
  # the operator would name a file that is not on disk.
  orig = p
  if (legacy_story(p)) {
    b = p; sub(/.*\//, "", b)
    nb = story_norm(b)
    if (nb != b) p = substr(orig, 1, length(orig) - length(b)) nb
  }
  n = split(p, c, "/")

  # THE ANCHOR IS THE AREA, DECLARED OR INFERRED, AND INFERRED COUNTS. Resolving the slot against
  # DECLARED areas alone reported 92 false positives on the reference consumer -- every
  # already-conforming `_bmad-output/brainstorming/s166/…` read as a violation, against a
  # migration that planned zero moves on the same tree. An area nobody has declared yet is still
  # the area the migration anchors the slot to, so it is the area this must anchor to as well.
  # Undeclared is a paperwork gap the migration reports; it is not a path defect.
  area = ""
  for (k = 1; k <= na; k++)
    if (index(p, areas[k] "/") == 1 && length(areas[k]) > length(area)) area = areas[k]

  noarea = ""
  if (area == "") {
    # The migration derives one from the scan root -- unless the first component under a
    # CONTAINER root is purely a sprint token, in which case there is nothing to anchor the slot
    # to and it refuses rather than composing `_bmad-output//s177/…`.
    for (k = 1; k <= nr; k++) {
      r = rootv[k]
      if (r == "" || index(p, r "/") != 1) continue
      rest = substr(p, length(r) + 2)
      if (index(rest, "/") == 0) { area = r; break }       # sits directly in the scan root
      if (index(r, "/") > 0)     { area = r; break }       # `docs/retro` IS an area
      first = rest; sub(/\/.*$/, "", first)
      if (mask(first) ~ /^(s|S|sprint-)[0-9]+$/) { noarea = r "/" first; break }
      area = r "/" first                                    # the UNSTRIPPED prefix, so the slot
      break                                                 # index counts real components
    }
  }
  slotidx = 0
  if (area != "") { split(area, ac, "/"); slotidx = length(ac) + 1 }

  bad = ""; nbad = 0; nums = ""; delete seen; ndistinct = 0; mismatch = 0
  for (i = 1; i <= n; i++) {
    mc = mask(c[i])
    if (mc !~ tokenre) continue
    got = comp_numbers(mc)
    if (got == "") mismatch = 1
    m = split(got, gv, " ")
    for (j = 1; j <= m; j++) if (!(gv[j] in seen)) { seen[gv[j]] = 1; ndistinct++; nums = nums " " gv[j] }
    # THE ONE LEGAL SLOT, CORRECTLY SPELT. The expression is RESOLVED, not written here: the
    # prose-side checker hand-listed its own copy of this exemption and the list went stale,
    # flagging `docs/retro/s294/retro.md` -- the slot itself -- on 7 of 7 rows at one consumer.
    # Two spellings, one home: this side reads real filenames so it takes the digits form.
    if (i == slotidx && c[i] ~ slotre) continue
    nbad++
    if (bad == "") bad = c[i]
  }
  if (nbad == 0 && noarea == "") {
    # Nothing in the NAME is wrong, but a legacy story path is wrong by POSITION. The migration
    # cannot derive a sprint for it either, so it is reported rather than blocked -- blocking a
    # path no command can clean is what makes an operator turn a gate off.
    if (legacy_story(orig)) {
      print "STORY-NO-SPRINT\t" orig "\tsits in a stories/ directory with no `s<N>/` above it, and neither its name nor its own **Sprint:** header gives a sprint number to move it to (a header that is PRESENT but unreadable refuses here rather than falling back to the name)"
      next
    }
    print "CONFORMING\t" orig "\t"; next
  }

  if (mismatch) { print "SELF-CHECK\t" orig "\tcomponent carries a sprint token the number enumeration could not read"; next }

  # THE ORDER MIRRORS migrate-artifact-paths.sh AND MUST, so that a path the two would classify
  # differently cannot exist. Ambiguity is read before the area, there and here.
  if (ndistinct > 1) { print "AMBIGUOUS\t" orig "\tnames" nums; next }
  if (noarea != "")  { print "NO-AREA\t" orig "\t" noarea " is a sprint directory directly under a scan root that is not an area"; next }
  print "NONCONFORMING\t" orig "\tcomponent " bad
}
' "$1"
}

# --- PROVE THE PREDICATE CAN FIRE, EVERY RUN ----------------------------------
#
# This reports an ABSENCE, and its whole answer rides on one expression resolved at runtime from
# a file on disk. An expression that matched nothing would return the same empty blocking set as
# a fully-migrated tree, and the operator cannot tell those apart from the output. So the
# classifier is asked, every run, about six paths whose answers are known -- composed under the
# FIRST DECLARED AREA, so the probe exercises the real areas rather than an invented one.
PA="$(printf '%s\n' "$AREAS" | head -1)"
{ printf '%s/s7/kind.md\tCONFORMING\n'     "$PA"
  printf '%s/prd.md\tCONFORMING\n'         "$PA"
  printf '%s/s7-kind.md\tNONCONFORMING\n'  "$PA"
  printf '%s/sprint-7-kind.md\tNONCONFORMING\n' "$PA"
  printf '%s/s7/s7-kind.md\tNONCONFORMING\n'    "$PA"
  printf '%s/s7/kind-s8.md\tAMBIGUOUS\n'   "$PA"; } > "$TMP/probe.expect"
cut -f1 "$TMP/probe.expect" > "$TMP/probe.paths"
classify "$TMP/probe.paths" "$TMP/nsi.none" | cut -f1,2 > "$TMP/probe.got"

probe_bad=""
while IFS=$'\t' read -r pp pexp; do
  pgot="$(awk -F'\t' -v P="$pp" '$2==P{print $1}' "$TMP/probe.got")"
  [ "$pgot" = "$pexp" ] || probe_bad="${probe_bad}
    $pp   expected $pexp, got ${pgot:-<no row>}"
done < "$TMP/probe.expect"
if [ -n "$probe_bad" ]; then
  echo "$PROG: the classifier failed its OWN probe, so nothing it says about the tree can be" >&2
  echo "  believed. A predicate that matches nothing reports a fully-conforming tree:$probe_bad" >&2
  exit 2
fi

classify "$TMP/paths" "$TMP/nsi" > "$TMP/rows"

cls() { awk -F'\t' -v C="$1" '$1==C' "$TMP/rows"; }
n_of() { cls "$1" | grep -c . || true; }

N_BLOCK="$(n_of NONCONFORMING)"
N_AMBIG="$(n_of AMBIGUOUS)"
N_NOAREA="$(n_of NO-AREA)"
N_STORY="$(n_of STORY-NO-SPRINT)"
N_CONF="$(n_of CONFORMING)"
N_SELF="$(n_of SELF-CHECK)"
# The whole story corpus, conforming rows included. It is the denominator the refusal count is
# stated against, and printing the flagged count alone would read as the corpus size.
N_STORY_CORPUS="$(awk -F'\t' '$2 ~ /(^|\/)stories\//' "$TMP/rows" | grep -c . || true)"

echo "$PROG: root $ROOT_ABS"
echo "  grammar:                $GRAMMAR"
echo "  scan roots:             $(printf '%s ' $SCAN_ROOTS) ($N_ROOTS)"
echo "  areas (core+consumer):  $N_AREAS"
echo "  tracked files:          $SCANNED_ALL"
echo "  under the scan roots:   $N_SUBJECT   <- the subject. A zero here with a green verdict"
echo "                                          would mean the roots resolved to nothing."
echo ""

# A TREE WITH NOTHING TO JUDGE IS NOT A TREE THAT PASSED, and it must not be spelled like one.
# A greenfield consumer has no artifacts on its first push; failing it would make the grammar
# unadoptable, and printing PASS would be the zero-verification pass this repo keeps finding.
if [ "$N_SUBJECT" -eq 0 ]; then
  echo "NOT-APPLICABLE: EXAMINED NOTHING — no tracked file sits under any scan root, so no path was judged."
  echo "  This is not a pass. It is the correct answer for a consumer that has produced no"
  echo "  artifact yet, and it becomes a real verdict as soon as one exists."
  exit 0
fi

# The self-check fires on this script's OWN reading, not on the tree, so it is a defect in the
# validator rather than a finding about the consumer. It is fatal for that reason: the number
# enumeration is what decides AMBIGUOUS, and a component it cannot read becomes "unambiguous"
# and is queued for a move under whichever sprint it happened to see.
if [ "$N_SELF" -ne 0 ]; then
  echo "$PROG: SELF-CHECK FAILED on $N_SELF path(s). The sprint-token expression and the number" >&2
  echo "  enumeration disagree, so this run cannot tell an ambiguous path from a movable one:" >&2
  cls SELF-CHECK | awk -F'\t' '{printf "    %s\n      %s\n", $2, $3}' >&2
  exit 2
fi

# AN UNREADABLE CONSUMER DECLARATION, named and never blocking: the resolver's own diagnosis.
if [ -n "$SYNTAX" ]; then
  echo "DECLARATION — not blocking; part of the consumer's declaration is not being read:"
  printf '%s\n' "$SYNTAX" | sed 's/^/  /'
  echo ""
fi

if [ "$N_AMBIG" -gt 0 ] || [ "$N_NOAREA" -gt 0 ] || [ "$N_STORY" -gt 0 ] || [ "$N_UNSAFE" -gt 0 ]; then
  echo "REPORTED — non-conforming, and NOT blocking this push. Each class is computed from the"
  echo "path, never from a list, so an entry leaves it the moment the obstruction is removed:"
  [ "$N_AMBIG" -gt 0 ] && {
    echo "  AMBIGUOUS         $N_AMBIG  path names more than one sprint; which owns it is not derivable."
    echo "                        Rename the basename to name one sprint, then the next push judges it."
    echo "                        If a component is a domain id and not a sprint (\`s93-2\`, \`adr-s162\`),"
    echo "                        declare it under the \`not-sprint-ids:\` block of"
    echo "                        $(bash "$CONFIG" --consumer-file --root "$ROOT_ABS" 2>/dev/null || echo 'your artifact-paths file') instead."
  }
  [ "$N_NOAREA" -gt 0 ] && {
    echo "  NO-AREA           $N_NOAREA  a sprint directory sits directly under a scan root that is not"
    echo "                        an area. Declare the area in $(bash "$CONFIG" --consumer-file --root "$ROOT_ABS" 2>/dev/null || echo 'your artifact-paths file'), or move it under one."
  }
  [ "$N_STORY" -gt 0 ] && {
    echo "  STORY-NO-SPRINT   $N_STORY  of $N_STORY_CORPUS file(s) under a stories/ directory sit outside the"
    echo "                        reserved \`s<N>/\` slot AND give no sprint in their name, so the migration"
    echo "                        has nowhere to put them. The corpus itself is no longer deferred — these"
    echo "                        are the individual leftovers, named rather than counted as a class."
    echo "                        The migration RECOVERS a sprint from a \`**Sprint:** <N>\` header (an \`S\`"
    echo "                        prefix is fine) or a leading number before refusing, so these are the"
    echo "                        files where both came back empty. A header that is PRESENT but not a"
    echo "                        sprint number -- \`TBD\`, a range, an unfilled placeholder -- refuses"
    echo "                        rather than falling back to the name, because for a carry-over story"
    echo "                        that leading number is the ITEM. Fix the header, or rename to"
    echo "                        story-<sprint>-<index>-<slug>.md, and the next push judges it."
  }
  [ "$N_UNSAFE" -gt 0 ] && {
    echo "  UNSAFE-NAME       $N_UNSAFE  path holds a tab or a newline, so it was not judged and the"
    echo "                        migration will not move it. Rename it without them and the next push judges it:"
    sed 's/^/                          /' "$TMP/unsafe" | head -30
  }
  echo ""
fi

if [ "$REPORT" -eq 1 ]; then
  echo "REPORT — census by area (the before/after the migration is measured on):"
  awk -F'\t' '$1!="CONFORMING" { p=$2; sub("/[^/]*$", "", p); print $1 "\t" p }' "$TMP/rows" \
    | sort | uniq -c | sort -rn | head -25 | sed 's/^/    /'
  echo ""
  echo "  Story-corpus spelling split (the shapes the migration has to read):"
  awk -F'\t' '$2 ~ /(^|\/)stories\// { b=$2; sub(/.*\//, "", b)
        if (b ~ /^story-[sS][0-9]+-/)      k="story-S<N>-… (explicit token)"
        else if (b ~ /^story-[0-9]+-[0-9]+-/) k="story-<N>-<M>-… (bare leading number)"
        else if (b ~ /^[sS][0-9]+-/)        k="s<N>-… (no story- prefix)"
        else                                k="other"
        n[k]++ } END { for (k in n) printf "    %6d  %s\n", n[k], k }' "$TMP/rows" | sort -rn
  echo ""
  echo "  A bare leading number cannot be read from the NAME alone — story-297-1-slug.md and"
  echo "  story-<index>-<slug>.md are the same shape. It is read from POSITION: a stories/"
  echo "  directory with no s<N>/ above it predates the grammar, so its files are legacy by"
  echo "  construction and the leading number is the sprint."
  echo ""
fi

if [ "$N_BLOCK" -eq 0 ]; then
  echo "VERDICT: PASS — no MIGRATABLE non-conforming path under the scan roots."
  echo "  $N_CONF conforming, $N_AMBIG ambiguous, $N_NOAREA with no area, $N_STORY story file(s) with no derivable sprint, $N_UNSAFE unsafe name(s),"
  echo "  out of $N_SUBJECT tracked file(s) read. The zero above is a zero over that corpus, not"
  echo "  over an empty one."
  exit 0
fi

echo "BLOCKING — $N_BLOCK path(s) carry a sprint token outside the reserved \`s<N>/\` slot, and"
echo "every one of them is migratable today:"
cls NONCONFORMING | awk -F'\t' '{printf "  %s\n      (%s)\n", $2, $3}' | head -60
[ "$N_BLOCK" -gt 30 ] && echo "  … first 30 of $N_BLOCK shown."
echo ""
echo "The directory is the only sprint slot. A basename that carries one makes the reader search,"
echo "and search means mtime — which is how both hooks came to pick the live adversarial series"
echo "across 56 sprints in one directory."
echo ""
echo "  scripts/ai-dlc/migrate-artifact-paths.sh              # plan, writes nothing"
echo "  scripts/ai-dlc/migrate-artifact-paths.sh --apply      # staged renames, verified per file"
echo ""
echo "VERDICT: FAIL — $N_BLOCK blocking, $N_AMBIG ambiguous, $N_NOAREA with no area, $N_STORY story file(s) with no derivable sprint."
exit 1
}
# Executed, it runs; sourced, it has defined vap_main and returns.
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
vap_main "$@"
