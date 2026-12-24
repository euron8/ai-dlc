#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# predicate-reclassification — assert the pull reports when an incoming release re-renders the
# verdicts it has already given on the consumer's STORED artifacts.
#
# THE DEFECT. A release that moves an adjudication predicate reclassifies artifacts nobody
# touched. Every reconcile bucket is clean because every other detector compares TEXT, and this
# is not a text difference. Filed by the reference consumer as
# `PC-S307-PULL-CANNOT-SEE-WHAT-A-PREDICATE-CHANGE-RECLASSIFIES` after ai-dlc 0.442.0 flipped 33
# of its 105 stored adversarial series from pass to fail with the pull reporting nothing.
#
# THE ASSERTION THAT CARRIES THIS FILE IS PART 2, AND IT IS ABOUT *WHICH* SERIES. The offender
# and a near-miss sit in ONE corpus in ONE run, so the fixture can ask whether the row fires on
# the right series rather than merely whether it fires. A near-miss in a separate run cannot ask
# that question: in the run where the arm fires there is nothing present it should have stayed
# quiet about.
#
# PARTS 4-7 ARE THE FALSE-CLEAN GUARDS AND THEY ARE THE REASON THIS IS NOT A ONE-ARM FIXTURE.
# Every one of them is a state in which the detector produces NO reclassification row while
# having measured nothing at all — a corpus pattern that matches no file, a verdict grammar that
# matches no output, an unparsable manifest, an absent manifest. Each must report UNDECIDABLE.
# A detector that answered STABLE in any of them would be a check that cannot fire, reading
# exactly like one that passed. That is this repo's most-repeated defect and the exit-code
# spelling of this very detector shipped it once already: comparing exit codes over the real
# consumer corpus returned a clean, plausible ZERO because the probe cannot pass the predicate's
# mandatory `--transcript` and both sides therefore failed closed and identically.
#
# THE SUBJECT IS ASKED IN PROCESS. It is loadable (pd_main), so every case is one inproc_run pass of that case's copy.
# Three program starts remain, one per distinct exit and input (the twin cells at the end), each compared byte for byte
# (stdout, stderr, exit) with an in-process pass on the same input.
#
# Exit: 0 = every assertion holds, 1 = something regressed, 2 = the harness could not run.
set -uo pipefail

# HERMETIC (I87): the subject passes AI_DLC_KNOWN_SKILLS_EXT through when the caller set it, so an
# operator's tuning would otherwise decide part 11's extension cell.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }

pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
SUBJ="$(pick "${1:-}" \
  "$HERE/../../skills/ai-dlc-update/reconcile/predicate-differential.sh" \
  "$HERE/../../../core/skills/ai-dlc-update/reconcile/predicate-differential.sh" \
  "$HERE/../../../.claude/skills/ai-dlc-update/reconcile/predicate-differential.sh")"

# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT, OR OF THE SUBJECT'S IN-PROCESS WRAP (the pre-wrap gate
# below). The fixture can arrive before the code it guards, so an absent subject must SKIP LOUDLY
# rather than pass — a green run over a missing subject is the shape `consumer-boundary.md` names
# explicitly.
if [ -z "$SUBJ" ]; then
  echo "SKIP: predicate-differential.sh is not present in this tree yet (a core fixture ships ahead of its subject). Nothing was asserted."
  fx_skip_exit "$HERE"
fi
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/predicate-differential.sh"

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }

# THE PRE-WRAP GATE. A subject with neither half of the wrap (`pd_main() {`, the column-0 source guard) predates it and
# SKIPs; exactly one half is a respelled subject this fixture cannot drive, and FAILs before anything is loaded.
pd_halves() { # pd_halves <file> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF 'pd_main() {' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE BROKEN: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_ph="$(pd_halves "$SUBJ")" || exit 2
case "$_ph" in
  11) : ;;
  00) echo "SKIP: predicate-reclassification: $SUBJ predates the in-process wrap. Nothing was asserted."; fx_skip_exit "$HERE" ;;
  *) bad "$SUBJ carries one half of the in-process wrap (pd_main line, column-0 source guard: $_ph) -- a respelled subject this fixture cannot drive"
     report_end predicate-reclassification ;;
esac
# The load sources the subject in THIS shell: a top-level `exit 0` in it would end the fixture green with nothing asserted.
trap 'echo "FIXTURE BROKEN: loading $SUBJ ended the run" >&2; exit 2' EXIT
inproc_load "$SUBJ" || { echo "FIXTURE BROKEN: inproc_load of $SUBJ failed" >&2; exit 2; }
trap - EXIT

# The real current-sprint program and its schema, for part 19's dist. In the distribution, then in an installed tree.
SS="$(pick "$HERE/../../scripts/sprint-status.sh" "$HERE/../../../scripts/ai-dlc/sprint-status.sh")"
SJ="$(pick "$HERE/../../schemas/sprint-status.json" "$HERE/../../../.claude/schemas/sprint-status.json")"
[ -n "$SS" ] && [ -n "$SJ" ] || { echo "FIXTURE BROKEN: sprint-status.sh or its schema is not in this tree" >&2; exit 2; }
ROOT="$(bash "$HERE/seed.sh" "$SS" "$SJ")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$ROOT"' EXIT
DIST="$ROOT/dist"; CONS="$ROOT/consumer"

BASE="$(git -C "$DIST" rev-list --max-parents=0 HEAD)"
MID="$(git -C "$DIST" rev-parse HEAD~2)"
SCHEMA_ONLY="$(git -C "$DIST" rev-parse HEAD~1)"
THEIRS="$(git -C "$DIST" rev-parse HEAD)"
[ -n "$BASE" ] && [ -n "$MID" ] && [ -n "$SCHEMA_ONLY" ] && [ -n "$THEIRS" ] || { echo "FIXTURE ERROR: seeded refs unresolvable" >&2; exit 2; }

# HERE-STRINGS, NEVER `printf | grep -q`. Under pipefail the pipeline reports the WRITER's
# status, so once the value exceeds the pipe buffer the test answers "not found" on input that
# contains the pattern -- permanently, and with no symptom. I54/I54b fail the push on the pipe
# form and caught all three of these on this file's first push.
ck() { # $1 label, $2 expected-substring, $3 actual
  if grep -qF "$2" <<<"$3"; then
    ok "$1"
  else
    bad "$1"; printf '  expected to find: %s\n  in: %s\n' "$2" "$3"
  fi
}
nk() { # negative: $2 must NOT appear
  if grep -qF "$2" <<<"$3"; then
    bad "$1"; printf '  must NOT contain: %s\n  in: %s\n' "$2" "$3"
  else
    ok "$1"
  fi
}
# row_of <series> <out>: the first row naming the series that is not a site's summary row.
row_of() { grep -F "$1" <<<"$2" | grep -v '^PREDICATE-[A-Z]*	toy' | head -1; }

# The detector reads its manifest from beside itself, so each case gets its own copy of the
# script with its own manifest.
mkrecon() { # $1 = manifest body (empty string = write no manifest at all)
  # Every pass of a copy is counted on the `inproc:` row of the loaded subject. The copy sits at the subject's own repo path,
  # so the invocation judge counts the twin cells' program starts on the subject's row.
  # mktemp, not a counter: this runs in $( ), where a counter never advances.
  d="$(mktemp -d "$ROOT/recon.XXXXXX")" || { echo "FIXTURE ERROR: mkrecon could not make a directory" >&2; exit 2; }
  d="$d/core/skills/ai-dlc-update/reconcile"; mkdir -p "$d"
  cp "$SUBJ" "$d/predicate-differential.sh"
  # The detector SOURCES consumer-read.sh from beside itself; a copy without it exits 2 at that line.
  cp "$(dirname "$SUBJ")/consumer-read.sh" "$d/consumer-read.sh"
  [ -n "$1" ] && printf '%s\n' "$1" > "$d/predicate-sites.md"
  printf '%s' "$d"
}

# pd_ip <cell> <copy> [args...]: one in-process pass, kept in $ROOT/t-<cell>.{out,err,rc} for the twin of that name.
pd_ip() {
  local c="$1" s="$2"; shift 2
  inproc_run "$s" pd_main "$@" > "$ROOT/t-$c.out" 2> "$ROOT/t-$c.err"; echo $? > "$ROOT/t-$c.rc"
}

GOOD='reads: core/scripts/toy-predicate.sh
entry: core/scripts/toy-predicate.sh
corpus: *pass[0-9]*
series: s/pass[0-9]+.*$/pass/
invoke: --series {series}
verdict: s/^FAIL \(([A-Z]+) --.*/\1/p'

# The schema-backed site: the script is byte-identical across the schema-only commit, so this
# site is the one that separates a read-set differential from a script differential.
SCHEMA_SITE='reads: core/scripts/toy-schema-predicate.sh core/schemas/toy-schema.yaml
entry: core/scripts/toy-schema-predicate.sh
corpus: *pass[0-9]*
series: s/pass[0-9]+.*$/pass/
invoke: --series {series}
verdict: s/^FAIL \(([A-Z]+) --.*/\1/p'

# ---- PART 1: the run itself is well-formed --------------------------------------------------
R="$(mkrecon "$GOOD")"
# stdout and stderr are kept apart: twin cli-rows compares this pass with the program, and `out` is the two together.
pd_ip rows "$R/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS"; rc="$(cat "$ROOT/t-rows.rc")"
out="$(cat "$ROOT/t-rows.out" "$ROOT/t-rows.err")"
if [ "$rc" -eq 0 ]; then
  ok "1a exit is 0 (a classifier, never a gate)"
else
  bad "1a exit was $rc, expected 0"
fi
if [ -n "$out" ]; then
  ok "1b the run produced rows (an empty run asserts nothing)"
else
  bad "1b the run produced NO output at all"
fi

# ---- PART 2: THE LOAD-BEARING ARM — it fires, and on the RIGHT series ------------------------
ck "2a reports a reclassification when the predicate moves"      "PREDICATE-RECLASSIFIES" "$out"
ck "2b names the series that CROSSES the moved threshold"        "crossing-adversarial-pass" "$out"
nk "2c stays quiet about the near-miss BESIDE it in the same run" "steady-adversarial-pass" "$out"
# On the crossing series' OWN row: a bare letter would also match a temp path or the summary's prose.
ck "2d names the arm token that changed"                          "verdict tokens [] -> [B,] under toy-predicate.sh" "$(row_of crossing-adversarial-pass "$out")"
ck "2e states the count is a FLOOR, not a count"                  "FLOOR" "$out"
nk "2f does NOT emit a blocking HARD- status"                     "HARD-" "$out"

# ---- PART 3: the two nulls are DIFFERENT answers and must not collapse -----------------------
# A range in which the predicate never moved, and a range in which it moved and nothing crossed.
# Both are STABLE; they are stable for different reasons and the row has to say which.
out_same="$(inproc_run "$R/predicate-differential.sh" pd_main "$DIST" "$BASE" "$MID" "$CONS" 2>&1)"
ck "3a predicate untouched in range -> STABLE"        "PREDICATE-STABLE" "$out_same"
ck "3b and it says the sides were byte-identical"     "byte-identical" "$out_same"
nk "3c an unmoved predicate reports no reclassification" "PREDICATE-RECLASSIFIES" "$out_same"

# ---- PART 4: a corpus pattern that matches NOTHING is UNDECIDABLE, never clean ---------------
R4="$(mkrecon "$(printf '%s' "$GOOD" | sed 's|^corpus: .*|corpus: *zzznever[0-9]*|')")"
out4="$(inproc_run "$R4/predicate-differential.sh" pd_main "$DIST" "$BASE" "$THEIRS" "$CONS" 2>&1)"
ck "4a corpus matching no file -> UNDECIDABLE" "PREDICATE-UNDECIDABLE" "$out4"
nk "4b and NOT stable"                          "PREDICATE-STABLE" "$out4"
# ASSERT THE DIAGNOSIS, NOT ONLY THE STATUS. A mutant deleting this guard still reports
# UNDECIDABLE, because the empty-grammar guard downstream catches the same input — two guards
# covering each other, where the verdict is right and the operator's remedy names the wrong
# subject. The status alone cannot tell them apart; the DETAIL can.
ck "4c and the row blames the CORPUS PATTERN, not the grammar" "matched NO stored artifact" "$out4"

# ---- PART 5: a verdict grammar that matches NOTHING is UNDECIDABLE ---------------------------
# The sharpest false clean: the predicate runs, the corpus is real, and the grammar cannot spell
# what it hunts — so every series scores as unchanged and the detector reports a confident zero.
R5="$(mkrecon "$(printf '%s' "$GOOD" | sed 's|^verdict: .*|verdict: s/^ZZZNEVER \\(([A-Z]+)\\).*/\\1/p|')")"
out5="$(inproc_run "$R5/predicate-differential.sh" pd_main "$DIST" "$BASE" "$THEIRS" "$CONS" 2>&1)"
ck "5a verdict grammar matching nothing -> UNDECIDABLE" "PREDICATE-UNDECIDABLE" "$out5"
nk "5b and NOT stable"                                   "PREDICATE-STABLE" "$out5"

# ---- PART 6: an unparsable manifest is UNDECIDABLE ------------------------------------------
# A site missing its `verdict:` field cannot be compared. Scoring it zero would be a site that
# silently opts out of the check while the run still reads green.
R6="$(mkrecon "$(printf '%s' "$GOOD" | grep -v '^verdict:')")"
out6="$(inproc_run "$R6/predicate-differential.sh" pd_main "$DIST" "$BASE" "$THEIRS" "$CONS" 2>&1)"
ck "6a a site with no verdict: field -> UNDECIDABLE" "PREDICATE-UNDECIDABLE" "$out6"
nk "6b and NOT stable"                               "PREDICATE-STABLE" "$out6"

# ---- PART 7: an ABSENT manifest is UNDECIDABLE ----------------------------------------------
R7="$(mkrecon "")"
out7="$(inproc_run "$R7/predicate-differential.sh" pd_main "$DIST" "$BASE" "$THEIRS" "$CONS" 2>&1)"
ck "7a absent manifest -> UNDECIDABLE" "PREDICATE-UNDECIDABLE" "$out7"
nk "7b and NOT stable"                  "PREDICATE-STABLE" "$out7"
# Same two-guards-covering-each-other shape as 4c: with this guard deleted the empty-site-set
# guard below it still returns UNDECIDABLE, so only the diagnosis separates them.
ck "7c and the row blames the ABSENT manifest"    "manifest is absent" "$out7"

# ---- PART 8: a predicate ADDED by this pull is STABLE, not UNDECIDABLE -----------------------
# There is no prior verdict for a stored artifact to be reclassified against, so a first-time
# verdict is not a reclassification. Distinguishing this from an unreadable incoming side is the
# difference between a real answer and a harness artifact.
R8="$(mkrecon "$(printf '%s' "$GOOD" | sed 's|^reads: .*|reads: core/scripts/added-later.sh|; s|^entry: .*|entry: core/scripts/added-later.sh|')")"
out8="$(inproc_run "$R8/predicate-differential.sh" pd_main "$DIST" "$BASE" "$THEIRS" "$CONS" 2>&1)"
ck "8a a predicate absent at BASE -> STABLE"    "PREDICATE-STABLE" "$out8"
ck "8b and it says the pull ADDS it"            "ADDS it" "$out8"
nk "8c not reported as a reclassification"      "PREDICATE-RECLASSIFIES" "$out8"

# ---- PART 9: the detector never blocks -------------------------------------------------------
for o in "$out" "$out4" "$out5" "$out6" "$out7" "$out8"; do
  grep -qF "HARD-" <<<"$o" && { bad "9 a run emitted a blocking HARD- status"; p9_hard=1; }
done
[ -n "${p9_hard:-}" ] || ok "9 no run emits a blocking status"

# ---- PART 10: A SCHEMA-ONLY CHANGE IS A PREDICATE CHANGE ------------------------------------
# THE ARM THAT SEPARATES A READ-SET DIFFERENTIAL FROM A SCRIPT DIFFERENTIAL. Across
# BASE..SCHEMA_ONLY the toy schema predicate's SCRIPT is byte-identical and only its schema
# moved -- the v0.382.0 shape, where provenance-block.json changed and
# validate-provenance-block.sh did not. A detector comparing scripts reports STABLE here by
# construction, never by measurement, which is the exact false clean this whole file exists for.
R10="$(mkrecon "$SCHEMA_SITE")"
out10="$(inproc_run "$R10/predicate-differential.sh" pd_main "$DIST" "$BASE" "$SCHEMA_ONLY" "$CONS" 2>&1)"
# The control that makes the row readable: the ENTRY script really is byte-identical, so a
# STABLE verdict here could only have come from comparing the wrong subject.
sb="$(git -C "$DIST" show "${BASE}:core/scripts/toy-schema-predicate.sh" | md5 -q)"
st="$(git -C "$DIST" show "${SCHEMA_ONLY}:core/scripts/toy-schema-predicate.sh" | md5 -q)"
if [ "$sb" = "$st" ]; then
  ok "10a control -- the entry script IS byte-identical across the schema-only commit"
else
  bad "10a the seed did not hold the script identical; part 10 asserts nothing"
fi
ck "10b a SCHEMA-only change is reported as a reclassification" "PREDICATE-RECLASSIFIES" "$out10"
nk "10c and NOT as byte-identical/stable"                       "PREDICATE-STABLE" "$out10"
ck "10d the crossing series is named"                           "crossing-adversarial-pass" "$out10"

# ---- PART 11: A PREDICATE THAT FINDS ITS SCHEMA UNDER ITS PROJECT ROOT ------------------------
# The real schema-backed validators resolve the schema under a PROJECT ROOT, never beside
# themselves, and the probe root carries no marker. With the cwd at the consumer, an unpinned
# side walks up from the cwd and reads the consumer's INSTALLED schema (seeded at the base
# ceiling) on BOTH sides, so a schema-only change compares one schema with itself and reads
# STABLE. Every run here clears the two inherited roots first, so the cell measures the engine.
ROOT_SITE='reads: core/scripts/toy-root-predicate.sh core/schemas/toy-schema.yaml
entry: core/scripts/toy-root-predicate.sh
corpus: *pass[0-9]*
series: s/pass[0-9]+.*$/pass/
invoke: --series {series}
verdict: s/^FAIL \(([A-Z]+) --.*/\1/p'
# pd <copy> [args...]: one in-process pass, stdout and stderr together, with the three variables unset in its subshell only.
pd() { ( unset CLAUDE_PROJECT_DIR AI_DLC_PROJECT_ROOT AI_DLC_KNOWN_SKILLS_EXT; s="$1"; shift; inproc_run "$s" pd_main "$@" 2>&1 ); }
R11="$(mkrecon "$ROOT_SITE")"
out11="$(pd "$R11/predicate-differential.sh" "$DIST" "$BASE" "$SCHEMA_ONLY" "$CONS")"
grep -qF "PREDICATE-RECLASSIFIES	toy-root-predicate.sh" <<<"$out11"; RC_11a=$?
if [ "$RC_11a" -eq 0 ]; then
  ok "11a a schema-only change to a ROOT-resolving predicate is a reclassification"
else
  bad "11a a schema-only change to a ROOT-resolving predicate is a reclassification"
  printf '  expected to find: %s\n  in: %s\n' "PREDICATE-RECLASSIFIES	toy-root-predicate.sh" "$out11"
fi
ck "11b and the crossing series moves [] -> [B]" "verdict tokens [] -> [B,] under toy-root-predicate.sh" "$(row_of crossing-adversarial-pass "$out11")"
# THE EXTENSION CELL. The series names a skill only the CONSUMER's known-skills file lists. A side
# whose root is pinned to its probe root and is not handed that file searches the probe root, finds
# nothing, and fails it as unknown on BOTH sides -- [U] -> [B,U]. Only an explicit per-side value
# keeps it [] -> [B]. A walk-up marker alone cannot pass this cell.
grep -qF "verdict tokens [] -> [B,] under toy-root-predicate.sh" <<<"$(row_of ext-adversarial-pass "$out11")"; RC_11c=$?
if [ "$RC_11c" -eq 0 ]; then
  ok "11c the consumer's known-skills extension reaches both sides ([] -> [B], no U)"
else
  bad "11c the consumer's known-skills extension reaches both sides ([] -> [B], no U)"
  printf '  expected to find: %s\n  in: %s\n' "verdict tokens [] -> [B,] under toy-root-predicate.sh" "$(row_of ext-adversarial-pass "$out11")"
fi
# AN INHERITED ROOT MUST NOT WIN. The pull may run with AI_DLC_PROJECT_ROOT naming the consumer;
# a root found by a walk-up marker loses to that variable, so only a per-side pin survives it.
out11i="$(unset CLAUDE_PROJECT_DIR; export AI_DLC_PROJECT_ROOT="$CONS"; inproc_run "$R11/predicate-differential.sh" pd_main "$DIST" "$BASE" "$SCHEMA_ONLY" "$CONS" 2>&1)"
ck "11d an inherited AI_DLC_PROJECT_ROOT naming the consumer does not pin both sides" "PREDICATE-RECLASSIFIES	toy-root-predicate.sh" "$out11i"
# Control: the root toy really is byte-identical across the schema-only commit.
rb="$(git -C "$DIST" show "${BASE}:core/scripts/toy-root-predicate.sh" | md5 -q)"
rt="$(git -C "$DIST" show "${SCHEMA_ONLY}:core/scripts/toy-root-predicate.sh" | md5 -q)"
[ "$rb" = "$rt" ] && ok "11e control -- toy-root-predicate.sh IS byte-identical across the schema-only commit" \
  || bad "11e the root toy moved across the schema-only commit; part 11 asserts nothing"

# Cells over the part-16 drive (cell16) and the gate-adjudication drives (cellga): 0 RED, 1 GREEN, 2 unknown.
srow() { awk -F'\t' -v n="$1" '$2 == n { print; exit }' <<<"$2"; } # a site's SUMMARY row
cell16() { # cell16 <cell> <out>: 0 RED, 1 GREEN, 2 unknown
  local r t
  case "$1" in
    UNDEC|SILENT0|BSILENT)
      # GREEN: the site's row is UNDECIDABLE naming the silent side (incoming, or base for BSILENT), AND
      # no RECLASSIFIES row (summary or per-series, which names the site in its detail) mentions the site.
      local sd=incoming rf=$T16
      case "$1" in UNDEC) t=toy-undec.sh ;; SILENT0) t=toy-silent0.sh ;; BSILENT) t=toy-bsilent.sh; sd=base; rf=$B16 ;; esac
      r="$(srow "$t" "$2")"
      case "$r" in "PREDICATE-UNDECIDABLE	"*"the $sd side yielded no verdict on any series"*"no pass line at $rf)"*) ;; *) return 0 ;; esac
      awk -F'\t' -v t="$t" '$1 == "PREDICATE-RECLASSIFIES" && index($0, t) { f = 1 } END { exit !f }' <<<"$2" && return 0
      return 1 ;;
    RECL)     case "$(srow toy-recl.sh "$2")" in PREDICATE-RECLASSIFIES*) return 1 ;; esac; return 0 ;;
    PASSONLY) case "$(srow toy-passonly.sh "$2")" in PREDICATE-RECLASSIFIES*) return 1 ;; esac; return 0 ;;
    DASH)     case "$(srow toy-dash.sh "$2")" in PREDICATE-RECLASSIFIES*) return 1 ;; esac; return 0 ;;
    PARTIAL)  case "$(srow toy-partial.sh "$2")" in PREDICATE-RECLASSIFIES*) return 1 ;; esac; return 0 ;;
    NONBARE)  case "$(srow toy-nb.sh "$2")" in "PREDICATE-STABLE	"*"read-set moved"*) return 1 ;; esac; return 0 ;;
    NOTETOK)  case "$(srow toy-notetok.sh "$2")" in PREDICATE-RECLASSIFIES*) return 1 ;; esac; return 0 ;;
    *) return 2 ;;
  esac
}
cellga() { # cellga <cell> <out>: the shipped gate-adjudication site's summary row
  local r; r="$(srow validate-gate-adjudication.sh "$2")"
  case "$1" in
    GA)    case "$r" in "") return 0 ;; PREDICATE-STABLE*) return 0 ;; esac; return 1 ;;
    GAU)   case "$r" in "PREDICATE-UNDECIDABLE	"*"the incoming side"*) return 1 ;; esac; return 0 ;;
    WV)    case "$r" in PREDICATE-RECLASSIFIES*) return 1 ;; esac; return 0 ;;
    WVC)   case "$r" in "PREDICATE-STABLE	"*"read-set moved"*) return 1 ;; esac; return 0 ;;
    *) return 2 ;;
  esac
}
# ---- PART 12: A STORED SUBJECT OUTSIDE _bmad-output/ IS REACHABLE BY `corpus-root:` -----------
# The suppression-lifetime site's subject is docs/escalations/pending.md. Without the field the
# site cannot see it and reports UNDECIDABLE on every consumer that has the file.
ESC_SITE='reads: core/scripts/toy-predicate.sh
entry: core/scripts/toy-predicate.sh
corpus-root: docs/escalations
corpus: pending-pass[0-9]*
series: s/pass[0-9]+.*$/pass/
invoke: --series {series}
verdict: s/^FAIL \(([A-Z]+) --.*/\1/p'
R12="$(mkrecon "$ESC_SITE")"
out12="$(pd "$R12/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS")"
ck "12a a corpus-root outside _bmad-output is compared, not UNDECIDABLE" "PREDICATE-RECLASSIFIES	toy-predicate.sh" "$out12"
ck "12b and the series under docs/escalations is named"                  "docs/escalations/pending-pass" "$out12"
R12n="$(mkrecon "$(grep -v '^corpus-root:' <<<"$ESC_SITE")")"
out12n="$(pd "$R12n/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS")"
ck "12c the same site WITHOUT the field still searches _bmad-output (the default is unchanged)" "matched NO stored artifact under $CONS/_bmad-output." "$out12n"

# ---- PART 13: EVERY ROW CARRIES ITS POPULATION AND ITS COUNTS ---------------------------------
# A figure a second party cannot re-derive is not a measurement. The counts are exact for the
# seed: five records and five series; crossing, always and ext yield a token on some side; steady
# prints the PASS line on both sides; garbled prints neither. Values are backticked so a glob is
# code in a markdown report, so the expected strings are single-quoted.
ck "13a a RECLASSIFIES summary names its population" 'population: root=`_bmad-output` corpus=`*pass[0-9]*` series=`s/pass[0-9]+.*$/pass/`' "$out"
# A SITE WITH NO `pass:` CANNOT TELL A PASS FROM AN UNPARSEABLE OUTPUT, AND SAYS SO.
ck "13b a fail-only grammar prints unclassified as n/a, not a number" "records=5 series=5 compared=3 unclassified=n/a (grammar spells failures only)" "$out"
ck "13c a byte-identical STABLE row names its population" 'population: root=`_bmad-output` corpus=`*pass[0-9]*`' "$out_same"
ck "13d an UNDECIDABLE-for-no-corpus row says records=0 and carries historical="  "records=0 series=0 compared=0 unclassified=n/a (grammar spells failures only); historical=0 (" "$out4"
# A SITE DECLARING `pass:` SPLITS THE TOKENLESS SERIES: steady passed, garbled unclassified.
R13="$(mkrecon "$(sed 's|^verdict: |pass: s/^PASS: .*/PASS/p\
verdict: |' <<<"$GOOD")")"
out13="$(inproc_run "$R13/predicate-differential.sh" pd_main "$DIST" "$BASE" "$THEIRS" "$CONS" 2>&1)"
ck "13e a site with pass: counts passed and unclassified separately" "records=5 series=5 compared=3 passed=1 unclassified=1" "$out13"
nk "13f and does not print n/a"                                       "unclassified=n/a" "$out13"
# `pass: in-verdict`: the verdict grammar captures the PASS line as a token, so steady is COMPARED
# and only garbled is unclassified.
R13v="$(mkrecon "$(sed -e 's|^verdict: .*|pass: in-verdict\
verdict: s/^FAIL \\(([A-Z]+) --.*/\\1/p; s/^(PASS): .*/\\1/p|' <<<"$GOOD")")"
out13v="$(inproc_run "$R13v/predicate-differential.sh" pd_main "$DIST" "$BASE" "$THEIRS" "$CONS" 2>&1)"
ck "13g a site whose verdict grammar spells PASS counts only the tokenless as unclassified" "records=5 series=5 compared=4 unclassified=1 (passes are verdict tokens)" "$out13v"

# ---- PART 14: A NON-ASCII READ-SET MEMBER MATERIALIZES -----------------------------------------
# Listed under the default core.quotePath, `core/schemas/café.yaml` arrives C-quoted, `git show`
# is handed a path that names nothing, and the whole site reads as unmaterializable.
CAFE_SITE="$(sed 's|^reads: .*|reads: core/scripts/toy-predicate.sh core/schemas/café.yaml|' <<<"$GOOD")"
R14="$(mkrecon "$CAFE_SITE")"
out14="$(pd "$R14/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS")"
[ -n "$(git -C "$DIST" -c core.quotePath=false ls-files -- 'core/schemas/caf*' | grep -F 'café')" ] \
  && ok "14a control -- the seed tracks core/schemas/café.yaml under its raw name" \
  || bad "14a the seed does not track café.yaml; part 14 asserts nothing"
nk "14b a non-ASCII member does not make the side unmaterializable" "could not materialize" "$out14"
ck "14c the site is compared"                                       "PREDICATE-RECLASSIFIES	toy-predicate.sh" "$out14"

# ---- PART 15: A corpus-root THAT COULD LEAVE THE CONSUMER OR SPLIT THE ROW IS REFUSED ------------
# Each refused shape reports UNDECIDABLE naming the field. The near-miss `docs/..x` holds two dots
# that are not a parent component, so it is NOT refused: it reaches the corpus search and fails
# there, for the ordinary reason.
for c15 in 'a:../outside' 'b:/etc' 'c:docs/esc alations'; do
  R15="$(mkrecon "$(sed "s|^corpus-root: .*|corpus-root: ${c15#*:}|" <<<"$ESC_SITE")")"
  o15="$(pd "$R15/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS")"
  ck "15${c15%%:*} corpus-root '${c15#*:}' is refused, naming the field" "PREDICATE-UNDECIDABLE	toy-predicate.sh	the site's corpus-root: value is refused" "$o15"
done
R15n="$(mkrecon "$(sed 's|^corpus-root: .*|corpus-root: docs/..x|' <<<"$ESC_SITE")")"
o15n="$(pd "$R15n/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS")"
nk "15d near-miss 'docs/..x' is not refused"                 "corpus-root: value is refused" "$o15n"
ck "15e and it reaches the corpus search"                    "matched NO stored artifact under $CONS/docs/..x." "$o15n"

# ---- PART 16: A SIDE THAT NEVER SPOKE HAS NOT RENDERED A DIFFERENT VERDICT --------------------
# Measured on the reference consumer: gate_adjudication.py was missing from the gate-adjudication
# site's read-set, so the incoming side printed a NOTE and exited 2 on every series, and the row
# read "AT LEAST 14 of 14" RECLASSIFIES. Nine sites over seed.sh's dist16, scored off ONE drive:
#   UNDEC     mixed -> NOTE+exit 2 every series            UNDECIDABLE naming the incoming side
#   RECL      mixed -> FAIL every series                   RECLASSIFIES (a real one, not swallowed)
#   PASSONLY  FAIL every series -> PASS line every series  RECLASSIFIES (the pass line is speech)
#   SILENT0   mixed -> nothing, exit 0, every series       UNDECIDABLE (an exit 0 is not a verdict)
#   DASH      a `pass: -` site, mixed -> PASS every series RECLASSIFIES (the arm abstains there)
#   PARTIAL   mixed -> silent on alpha and beta, FAIL on gamma   RECLASSIFIES (silent on SOME series)
#   NONBARE   the read-set gains helper.py, absent from BASE's tree but in the non-bare dist's index
#             STABLE having run, never "could not materialize"
#   BSILENT   NOTE+exit 2 every series -> mixed           UNDECIDABLE naming the BASE side (the mirror of UNDEC)
#   NOTETOK   mixed -> a NOTE line AND a FAIL token every series   RECLASSIFIES (a warning is not silence)
# Every site but DASH declares a sed `pass:`, the shape whose pass line counts as a side speaking.
D16="$ROOT/dist16"; C16="$ROOT/consumer16"
B16="$(git -C "$D16" rev-list --max-parents=0 HEAD)"; T16="$(git -C "$D16" rev-parse HEAD)"
[ -n "$B16" ] && [ -n "$T16" ] && [ "$B16" != "$T16" ] || { echo "FIXTURE ERROR: dist16 refs unresolvable" >&2; exit 2; }
site16() { # site16 <toy file> <pass line, or empty for a fail-only site> [<extra read-set member>]
  printf 'reads: core/scripts/%s%s\nentry: core/scripts/%s\ncorpus: *pass[0-9]*\nseries: s/pass[0-9]+.*$/pass/\ninvoke: --series {series}\n' "$1" "${3:+ $3}" "$1"
  [ -z "$2" ] || printf 'pass: %s\n' "$2"
  printf 'verdict: s/^FAIL \\(([A-Z]+) --.*/\\1/p\n\n'
}
PL='s/^PASS: .*/PASS/p'
toy_of() { case "$1" in NONBARE) echo toy-nb.sh ;; *) printf 'toy-%s.sh\n' "$(tr 'A-Z' 'a-z' <<<"$1")" ;; esac; }
site_of() { # site_of <cell>... -> the manifest blocks for those cells' sites
  local c
  for c in "$@"; do
    case "$c" in
      DASH)    site16 toy-dash.sh "" ;;
      NONBARE) site16 toy-nb.sh "$PL" core/scripts/helper.py ;;
      *)       site16 "$(toy_of "$c")" "$PL" ;;
    esac
  done
}
C16_ALL='UNDEC RECL PASSONLY SILENT0 DASH PARTIAL NONBARE BSILENT NOTETOK'
# shellcheck disable=SC2086 -- a cell LIST
M16="$(site_of $C16_ALL)"
R16="$(mkrecon "$M16")"
out16="$(pd "$R16/predicate-differential.sh" "$D16" "$B16" "$T16" "$C16")"
# Controls: the dist is non-bare and its index holds the member BASE's tree lacks.
[ -d "$D16/.git" ] && [ -n "$(git -C "$D16" ls-files -- core/scripts/helper.py)" ] && [ -z "$(git -C "$D16" ls-tree --name-only "$B16" -- core/scripts/helper.py)" ] \
  && ok "16a control -- dist16 is non-bare, its index holds helper.py and BASE does not" \
  || bad "16a the seed does not hold helper.py in the index only; NONBARE asserts nothing"
if cell16 UNDEC "$out16"; then bad "16-UNDEC a side silent on every series is not UNDECIDABLE: $out16"; else ok "16-UNDEC"; fi
if cell16 RECL "$out16"; then bad "16-RECL a real reclassification was not reported: $out16"; else ok "16-RECL"; fi
if cell16 PASSONLY "$out16"; then bad "16-PASSONLY a side printing only pass lines was read as silent: $out16"; else ok "16-PASSONLY"; fi
if cell16 SILENT0 "$out16"; then bad "16-SILENT0 a side silent with exit 0 is not UNDECIDABLE: $out16"; else ok "16-SILENT0"; fi
if cell16 DASH "$out16"; then bad "16-DASH the arm fired on a pass: - site: $out16"; else ok "16-DASH"; fi
if cell16 PARTIAL "$out16"; then bad "16-PARTIAL a side silent on SOME series was read as silent: $out16"; else ok "16-PARTIAL"; fi
if cell16 NONBARE "$out16"; then bad "16-NONBARE the index of a non-bare dist leaked into the listing: $out16"; else ok "16-NONBARE"; fi
if cell16 BSILENT "$out16"; then bad "16-BSILENT a base side silent on every series is not UNDECIDABLE naming the base side: $out16"; else ok "16-BSILENT"; fi
if cell16 NOTETOK "$out16"; then bad "16-NOTETOK a side printing a NOTE line beside its verdict token was read as silent: $out16"; else ok "16-NOTETOK"; fi

# ---- PART 17: THE SHIPPED MANIFEST'S GATE-ADJUDICATION SITE READS ITS MODULE -------------------
# Driven with the SHIPPED differential and the SHIPPED predicate-sites.md, found beside the subject
# (the consumer layout puts both under .claude/skills/ai-dlc-update/reconcile/), over seed.sh's
# distga, where only core/scripts/gate_adjudication.py moves. A manifest that leaves the module
# out of `reads:` materializes byte-identical sides and reads STABLE by construction.
#   GA   BASE -> MID, the module PASS -> FAIL      not STABLE (a reclassification)
#   GAU  BASE -> HEAD, the module no longer imports  UNDECIDABLE naming the incoming side
MAN="$(dirname "$SUBJ")/predicate-sites.md"
[ -f "$MAN" ] || { echo "predicate-reclassification: FIXTURE BROKEN: no predicate-sites.md beside $SUBJ" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/predicate-sites.md"
DG="$ROOT/distga"; CG="$ROOT/consga"
BG="$(git -C "$DG" rev-list --max-parents=0 HEAD)"; MG="$(git -C "$DG" rev-parse HEAD~1)"; TG="$(git -C "$DG" rev-parse HEAD)"
[ -n "$BG" ] && [ -n "$MG" ] && [ -n "$TG" ] || { echo "FIXTURE ERROR: distga refs unresolvable" >&2; exit 2; }
mkga() { d="$(mkrecon "")"; cp "$1" "$d/predicate-sites.md"; printf '%s' "$d"; }
RG="$(mkga "$MAN")"
outga="$(pd "$RG/predicate-differential.sh" "$DG" "$BG" "$MG" "$CG")"
outgu="$(pd "$RG/predicate-differential.sh" "$DG" "$BG" "$TG" "$CG")"
# Control: the entry is byte-identical across BASE..MID, so only the module can move the verdict.
[ "$(git -C "$DG" rev-parse "${BG}:core/scripts/validate-gate-adjudication.sh")" = "$(git -C "$DG" rev-parse "${MG}:core/scripts/validate-gate-adjudication.sh")" ] \
  && ok "17a control -- the entry is byte-identical across BASE..MID" \
  || bad "17a the seed moved the entry; GA asserts nothing"
if cellga GA "$outga"; then bad "17-GA the module moving PASS -> FAIL is not compared"; printf '  in: %s\n' "$(srow validate-gate-adjudication.sh "$outga")"
else ok "17-GA a gate_adjudication.py-only change is compared, not STABLE"; fi
if cellga GAU "$outgu"; then bad "17-GAU a module that no longer imports is not UNDECIDABLE"; printf '  in: %s\n' "$(srow validate-gate-adjudication.sh "$outgu")"
else ok "17-GAU a module that no longer imports is UNDECIDABLE naming the incoming side"; fi

# ---- PART 18: A CHANGE TO HOW WAIVERS ARE READ IS OBSERVED (BL-896) ---------------------------
# The shipped manifest over seed.sh's distw: a FAIL_WAIVED verdict whose waiver resolves only through
# the CONSUMER's docs/escalations/pending.md and the validate-suppression-lifetime.sh sibling. Under
# the pinned probe root neither side holds that file; only the differential handing both sides the
# consumer's copy by path (AI_DLC_ESCALATIONS) and a read-set carrying the sibling let a side resolve it.
#   WV    BASE -> HEAD, the row stops being honoured      RECLASSIFIES (PASS -> FAIL)
#   WVC   BASE -> HEAD~1, an UNRELATED change (not byte-identical, so it is compared)  STABLE, read-set moved
DW="$ROOT/distw"; CW="$ROOT/consw"
BW="$(git -C "$DW" rev-list --max-parents=0 HEAD)"; MW="$(git -C "$DW" rev-parse HEAD~1)"; TW="$(git -C "$DW" rev-parse HEAD)"
[ -n "$BW" ] && [ -n "$MW" ] && [ -n "$TW" ] || { echo "FIXTURE ERROR: distw refs unresolvable" >&2; exit 2; }
outwv="$(pd "$RG/predicate-differential.sh" "$DW" "$BW" "$TW" "$CW")"
outwc="$(pd "$RG/predicate-differential.sh" "$DW" "$BW" "$MW" "$CW")"
# Controls: the consumer file exists, the verdict carries the token, and the control ref MOVED the entry.
[ -f "$CW/docs/escalations/pending.md" ] && grep -q '"FAIL_WAIVED"' "$CW/_bmad-output/gate-adjudication/s1/p1.verdict.json" \
  && [ "$(git -C "$DW" rev-parse "${BW}:core/scripts/validate-gate-adjudication.sh")" != "$(git -C "$DW" rev-parse "${MW}:core/scripts/validate-gate-adjudication.sh")" ] \
  && ok "18a control -- consw holds the waiving row and a FAIL_WAIVED verdict; the control ref moves the entry" \
  || bad "18a the FAIL_WAIVED world is not seeded as declared; WV and WVC assert nothing"
if cellga WV "$outwv"; then bad "18-WV a change to how waivers are read is not a reclassification"; printf '  in: %s\n' "$(srow validate-gate-adjudication.sh "$outwv")"
else ok "18-WV a change to how waivers are read reclassifies the FAIL_WAIVED series"; fi
if cellga WVC "$outwc"; then bad "18-WVC an unrelated change to the entry is not STABLE having compared"; printf '  in: %s\n' "$(srow validate-gate-adjudication.sh "$outwc")"
else ok "18-WVC an unrelated change to the entry is STABLE, compared"; fi

# ---- PART 19: THE RECORDS OF CLOSED SPRINTS ARE HISTORICAL -----------------------------------------
# seed.sh's distps and consps, current sprint s327. One drive scores arms 1, 2 and 5 to 12, from a directory whose own
# status file names another sprint; one drive each for no status file (3), an unreadable one (4) and a base validator
# with no sprint form (13). Every arm asks for text only a run that placed the records prints.
DP="$ROOT/distps"; CP="$ROOT/s12/consps"
OP="$(git -C "$DP" rev-parse HEAD~2)"; BP="$(git -C "$DP" rev-parse HEAD~1)"; TP="$(git -C "$DP" rev-parse HEAD)"
[ -n "$OP" ] && [ -n "$BP" ] && [ -n "$TP" ] || { echo "FIXTURE ERROR: distps refs unresolvable" >&2; exit 2; }
SITE_CLOSED="$(site16 toy-closed.sh "$PL" | sed 's|^corpus: .*|corpus: old-rec[0-9]*|; s|^series: .*|series: s/$//|')"
SITE_GATE="$(awk 'BEGIN { RS = "" } /\nentry: core\/scripts\/validate-gate-adjudication\.sh\n/' "$MAN")"
[ -n "$SITE_GATE" ] || { echo "FIXTURE BROKEN: no gate-adjudication site in $MAN" >&2; exit 2; }
MOVE_ALLPASS="$(site16 toy-move.sh "$PL"; echo; site16 toy-allpass.sh "$PL")"
R19="$(mkrecon "$MOVE_ALLPASS

$(site16 toy-quiet.sh "$PL")

$SITE_CLOSED

$SITE_GATE")"
R19s="$(mkrecon "$MOVE_ALLPASS")"
R19g="$(mkrecon "$SITE_GATE")"
pde() { ( cd "$ROOT/elsewhere" && pd "$@" ); } # pd, started from the unrelated directory
out19="$(pde "$R19/predicate-differential.sh" "$DP" "$BP" "$TP" "$CP")"
out19n="$(pde "$R19s/predicate-differential.sh" "$DP" "$BP" "$TP" "$ROOT/s12/consps-nostatus")"
out19b="$(pde "$R19s/predicate-differential.sh" "$DP" "$BP" "$TP" "$ROOT/s12/predicate-differential-badstatus")"
out19o="$(pde "$R19g/predicate-differential.sh" "$DP" "$OP" "$BP" "$CP")"
mv19="$(srow toy-move.sh "$out19")"; ap19="$(srow toy-allpass.sh "$out19")"; ga19="$(srow validate-gate-adjudication.sh "$out19")"
ASIDE='historical=2 (records of sprints before s327, set aside)'
# named <series> <out>: the per-series row names it, its verdict moved, under toy-move.sh.
named() { grep -qF "_bmad-output/a/$1-pass	verdict tokens [] -> [B,] under toy-move.sh" <<<"$2"; }
has() { grep -qF -- "$1" <<<"$2"; }
arm() { # arm <label> <status> [<text to print on a failure>]
  if [ "$2" -eq 0 ]; then ok "$1"; else bad "$1"; printf '  in: %s\n' "${3:-$out19}"; fi
}
has "$ASIDE" "$mv19" && ! named s326/closed "$out19" && ! named s9/nine "$out19"
arm "19-1 a closed sprint's series that would reclassify is set aside and counted" $?
has "$ASIDE" "$mv19" && named s327/live "$out19"
arm "19-2 the same shape in the current sprint reports" $?
has "historical=0 (every record judged: the current sprint reads as s1, so none is earlier)" "$(srow toy-move.sh "$out19n")" \
  && has "AT LEAST 6 of 6 judged series" "$(srow toy-move.sh "$out19n")" && named s326/closed "$out19n"
arm "19-3 with no status file every record is judged" $? "$out19n"
has "historical=0 (every record judged: sprint-status.sh sprint-id exited 1: sprint-status: FAIL" "$(srow toy-move.sh "$out19b")" \
  && has "AT LEAST 6 of 6 judged series" "$(srow toy-move.sh "$out19b")" && named s326/closed "$out19b" \
  && has "<scratch>/_bmad-output/implementation-artifacts/sprint-status.yaml" "$(srow toy-move.sh "$out19b")" && ! has "predicate-differential-" "$out19b"
arm "19-4 with an unreadable status file every record is judged and the row says why, with the scratch path stripped" $? "$out19b"
has "$ASIDE" "$mv19" && named s328/next "$out19"
arm "19-5 a higher sprint's series is judged" $?
has "$ASIDE" "$mv19" && named s327/rounds/s3/deep "$out19"
arm "19-6 s327/rounds/s3/ is judged: the first sprint directory decides" $?
has "AT LEAST 4 of 4 judged series" "$mv19" && has "$ASIDE" "$mv19" && named flat "$out19"
arm "19-7 an s12 directory above the consumer root is ignored" $?
has "before s327, set aside" "$mv19" && ! has "s5" "$mv19"
arm "19-8 a run started from an unrelated directory reads the consumer's own sprint" $?
case "$ap19" in "PREDICATE-STABLE	"*"all 4 series print the predicate's pass line on both sides"*"compared=0 passed=4 unclassified=0"*) a=0 ;; *) a=1 ;; esac
arm "19-9 every judged series passing on both sides is STABLE" $a
case "$(srow toy-quiet.sh "$out19")" in "PREDICATE-UNDECIDABLE	"*"compared=0 passed=3 unclassified=1; $ASIDE"*) a=0 ;; *) a=1 ;; esac
arm "19-10 one series silent on one side keeps the site UNDECIDABLE" $a
case "$(srow toy-closed.sh "$out19")" in "PREDICATE-STABLE	"*"every stored artifact belongs to a closed sprint"*"nothing compared; records=0 series=0 compared=0 passed=0 unclassified=0; $ASIDE"*) a=0 ;; *) a=1 ;; esac
arm "19-11 a site whose records all belong to closed sprints is STABLE, nothing compared" $a
has "form=scoped to s327; verdicts of other sprints in a judged directory are in records= and are not judged" "$ga19" && has "[PASS,] -> [FAIL,STALLED g3-s327-1 7,] under validate-gate-adjudication.sh" "$out19"
arm "19-12 a live gate directory holding two sprints is judged for the current one only" $?
case "$(srow validate-gate-adjudication.sh "$out19o")" in
  "PREDICATE-STABLE	"*"form=unscoped on both sides (the predicate at $OP does not take the sprint form)"*) a=0 ;; *) a=1 ;; esac
arm "19-13 a base validator without the sprint form runs both sides unscoped, with no false row" $a "$out19o"
# 19-14 runs emit-report.sh's own projection over two real rows of one site whose historical= values differ. The program
# that renders it is driven in emit-report-refusal (A8, A9).
a0_pd=""; EMR="$(dirname "$SUBJ")/emit-report.sh"
eval "$(sed -n '/^# PREDICATE_PROJECTION_BEGIN$/,/^# PREDICATE_PROJECTION_END$/p' "$EMR")"
apn="$(srow toy-allpass.sh "$out19n")"
rend() { awk -F'\t' "$a0_pd" <<<"$1"; }
[ -n "$a0_pd" ] && has "historical=2 " "$ap19" && has "historical=0 " "$apn" && [ "$(rend "$ap19")" = "$(rend "$apn")" ] \
  && [ "$(rend "$ap19")" = 'PREDICATE-STABLE  toy-allpass.sh  population: root=`_bmad-output` corpus=`*pass[0-9]*` series=`s/pass[0-9]+.*$/pass/`; records of closed sprints are set aside as historical, count in the row of the detector' ]
arm "19-14 a STABLE row renders the fixed phrase and neither the count nor the sprint" $? "$(rend "$ap19") // $(rend "$apn")"

# ---- PART 20: THE SHIPPED MANIFEST CARRIES THE PYTHON PACKAGE AND THE CONVERGENCE VALIDATOR'S SIBLINGS -----------
# Over seed.sh's distpk, whose toys turn the files beside them into verdict tokens. The base side lacks the package.
DK="$ROOT/distpk"; CK="$ROOT/conspk"
BK="$(git -C "$DK" rev-parse HEAD~1)"; TK="$(git -C "$DK" rev-parse HEAD)"
[ -n "$BK" ] && [ -n "$TK" ] || { echo "FIXTURE ERROR: distpk refs unresolvable" >&2; exit 2; }
outpk="$(pd "$RG/predicate-differential.sh" "$DK" "$BK" "$TK" "$CK")"
ck "20a the convergence validator runs beside its six shell siblings, and beside the package once a release has it" \
  "verdict tokens [ERA,MERGE,PARTDOC,PARTSUB,RECORD,SEAL,] -> [ERA,MERGE,PARTDOC,PARTSUB,PKG,PKGSUB,PYEXEC,RECORD,SEAL,] under validate-adversarial-convergence.sh" "$outpk"
ck "20b the gate-adjudication validator is given the package too" \
  "verdict tokens [FAIL,] -> [PASS,] under validate-gate-adjudication.sh" "$outpk"
# Where neither side has the package, naming it changes nothing: distga answered through a manifest without the names.
PKW=' core/scripts/py-exec.sh core/scripts/ai_dlc/'
nopk="$(sed "s|$PKW\$||" "$MAN")"
outgn="$(pd "$(mkrecon "$nopk")/predicate-differential.sh" "$DG" "$BG" "$MG" "$CG")"
if [ "$(grep -c "^reads: .*$PKW\$" "$MAN")" -eq 2 ] && ! grep -qF "$PKW" <<<"$nopk" \
   && has "PREDICATE-RECLASSIFIES	validate-gate-adjudication.sh" "$outga" && [ "$outga" = "$outgn" ]; then
  ok "20c with no package on either side the two sites answer as they do without its names"
else
  bad "20c with no package on either side the two sites answer as they do without its names"; diff <(printf '%s\n' "$outgn") <(printf '%s\n' "$outga")
fi

# ---- THE PROGRAM STARTS, EACH AGAINST ITS IN-PROCESS PASS ----------------------------------------
# twin <cell> <exit> <out|err> <text> <copy> [args...]: the subject as a program under FXCELL=cli-<cell>, against the pass
# pd_ip kept under the same name. Holds when stdout, stderr and exit are byte-identical, the exit is <exit>, and the
# program's named stream carries <text>, so two runs that both said nothing cannot agree.
twin() {
  local c="$1" want="$2" st="$3" text="$4" p="$ROOT/t-$1" k r=""; shift 4
  FXCELL="cli-$c" bash "$@" > "$p.cli.out" 2> "$p.cli.err"; echo $? > "$p.cli.rc"
  for k in out err rc; do cmp -s "$p.$k" "$p.cli.$k" || r="$r $k-differs"; done
  [ "$(cat "$p.cli.rc")" = "$want" ] || r="$r exit-$(cat "$p.cli.rc")-not-$want"
  grep -qF -- "$text" "$p.cli.$st" || r="$r $st-lacks-the-text"
  if [ -z "$r" ]; then
    ok "cli-$c the subject started as a program exits $want, says '$text', and is byte-identical to its in-process pass"
  else
    bad "cli-$c the subject started as a program and its in-process pass:$r"
    for k in out err rc; do diff "$p.$k" "$p.cli.$k" | sed 's/^/        /'; done
  fi
}
twin rows 0 out "PREDICATE-RECLASSIFIES" "$R/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS"
pd_ip usage "$R/predicate-differential.sh"
twin usage 1 err "usage: predicate-differential.sh" "$R/predicate-differential.sh"
RN="$(mkrecon "$GOOD")"; rm -f "$RN/consumer-read.sh"
pd_ip nolib "$RN/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS"
twin nolib 2 err "predicate-differential: cannot source" "$RN/predicate-differential.sh" "$DIST" "$BASE" "$THEIRS" "$CONS"

echo
report_end predicate-reclassification
