#!/usr/bin/env bash
# predicate-differential.sh — does the INCOMING release reclassify artifacts the consumer has
# already STORED?
#
# THE DEFECT THIS EXISTS FOR. A release that moves an adjudication predicate re-renders every
# verdict that predicate has already given. The artifacts do not change, the incoming script is
# correct, no file in the pull's diff is wrong — and the consumer's stored history silently
# means something different afterwards. Nothing in the pull path looks, because every detector
# in `reconcile/` compares TEXT: core against core, or core against a consumer layer file. This
# is not a text difference. Only the VERDICT the one renders on the other has moved, and
# measuring that needs an EXECUTION over the consumer's own artifacts.
#
# Observed on the reference consumer at `0.438.0 -> 0.443.0` and filed as
# `PC-S307-PULL-CANNOT-SEE-WHAT-A-PREDICATE-CHANGE-RECLASSIFIES`. 0.442.0 changed arm B of
# validate-adversarial-convergence.sh from an equality on zero to a comparison against a new
# ceiling; that turned 33 of 105 stored adversarial series from pass to fail, three of them in a
# sprint that had been PAUSED. The pull reported nothing: 15 UPSTREAM-ONLY pure applies, zero
# conflicts, zero semantic merges, every bucket clean. It was caught by hand.
#
# THE DISTRIBUTION STRUCTURALLY CANNOT RUN THIS CHECK ITSELF, which is why it is sited in the
# pull. `consumer-boundary.md` is unconditional: no gate upstream reaches a consumer tree. And
# the failure is not hypothetical — the distribution DID run the same differential over its own
# check-24 fixture seeds before shipping 0.442.0, got two rows, and could not tell them apart,
# because the same session had authored both the predicate and the seed declaring the second row
# correct. A green fixture, a green mutant battery and a green gate were all consistent with the
# regression. The pull is the one process that runs on both sides of the boundary: it holds
# `base`, `theirs` and the consumer root at once, which is exactly the three inputs a
# differential needs.
#
# THE COMPARABLE VERDICT IS THE NAMED ARM, NEVER THE EXIT CODE, AND THAT IS MEASURED. The first
# cut of this script compared exit codes across the regression range over the reference
# consumer's real corpus and reported ZERO reclassifications. Sixteen series, sixteen identical
# 1 -> 1 pairs: this predicate fails CLOSED when `--transcript` is absent, the probe cannot
# supply one, so every series failed for the same unrelated reason on both sides. That null is
# two runs of a question neither side could answer, and it reads exactly like agreement — the
# precise shape `self-update-gate.sh`'s header warns about, arriving through a fail-closed flag
# instead of a usage error. Comparing the arm each side NAMES, same corpus, same refs, reports 1
# series gaining `B -- CONSISTENCY`, which is the arm the consumer's own filing named.
#
# IT REPORTS, IT NEVER BLOCKS. A consumer may legitimately accept a reclassification — the
# criteria genuinely moved and the new verdict is genuinely the right one. What is not
# acceptable is that it happen unremarked. So every row is advisory, and no row changes the exit.
#
# THE RECORDS OF A CLOSED SPRINT ARE HISTORICAL AND ARE NOT JUDGED. No later step acts on their
# verdicts. A record belongs to a closed sprint when the FIRST `s<digits>` directory of its path
# below the site's corpus root is lower than the current sprint, which `sprint-status.sh sprint-id`
# prints. A paused sprint is still the current one, so its records are judged; so are a higher
# number's and a path with no such directory, save where a site's sprint form leaves other sprints out. When the current sprint cannot be read, every record
# is judged and the row says why. Each row whose corpus was read carries `historical=<records set
# aside>`.
#
# Output: TSV — STATUS<TAB>SUBJECT<TAB>DETAIL, the same grammar as self-update-gate.sh.
#   PREDICATE-RECLASSIFIES  the incoming predicate renders a DIFFERENT verdict on stored
#                           artifacts. Carries a FLOOR, not a count — see below.
#   PREDICATE-STABLE        the predicate moved and no judged artifact changes verdict, or every
#                           stored artifact belongs to a closed sprint and nothing was compared.
#   PREDICATE-UNDECIDABLE   the differential could not attribute an answer. Reported, never
#                           silently folded into STABLE: a detector that cannot read its own
#                           subject must not return clean.
# Exit: 0 whenever it classified, UNDECIDABLE included; 1 on a missing argument; 2 when consumer-read.sh
#       cannot be sourced. A classifier, not a gate — the CALLER decides, same posture as self-update-gate.sh.
#       (layer-drift.sh shares the posture; its exit 2 means a row could not be written.)
pd_main() {
set -uo pipefail
# Globbing off for the whole run. The member list, the ls-files output and `$inv` are SPLIT on
# whitespace and never pathname-expanded: a member is a git pathspec matched by `ls-files`, and an
# `invoke:` word is an argument handed to the predicate, which resolves it itself.
set -f

DIST="${1:?usage: predicate-differential.sh <dist-repo> <base-sha> <theirs-ref> <consumer-root>}"
BASE="${2:?}"
THEIRS="${3:?}"
CONSUMER="${4:?}"

emit() { printf '%s\t%s\t%s\n' "$1" "$2" "$3"; }

# `${BASH_SOURCE[0]%/*}`, not `dirname`: no fork. A slashless path (`bash x.sh` from this directory) is `.` and
# `/x.sh` is `/`, which is what `dirname` answered -- and MANIFEST keeps that unresolved spelling.
case "${BASH_SOURCE[0]}" in */*) _pd_d0="${BASH_SOURCE[0]%/*}"; _pd_d0="${_pd_d0:-/}" ;; *) _pd_d0=. ;; esac
SELF="$(cd "$_pd_d0" && pwd)"
. "$SELF/consumer-read.sh" || { echo "predicate-differential: cannot source $SELF/consumer-read.sh" >&2; exit 2; }

MANIFEST="$_pd_d0/predicate-sites.md"

if [ ! -f "$MANIFEST" ]; then
  emit PREDICATE-UNDECIDABLE "predicate-sites.md" "the site manifest is absent beside this script, so the set of adjudication predicates is unknown. A detector that cannot read its own population must not report clean."
  exit 0
fi

TMP="$(mktemp -d "${TMPDIR:-/tmp}/predicate-differential-XXXXXX")"
trap 'rm -rf "$TMP"' EXIT

# pd_records <out> -- the site's JUDGED corpus, `find <consumer>/<corpus-root> -type f -name <corpus>` less the
# records of closed sprints, sorted, ABSOLUTE, in <out>; the number set aside is in <out>.aside. Walked through cr_walk,
# consumer-read.sh's door. Returns 2 when consumer-read.sh refuses the root; a failed find (an absent
# root) is otherwise ignored, exactly as the `find … 2>/dev/null | sort` it replaces ignored it.
# The slot is looked for BELOW the corpus root only, so an `s<digits>` directory above the consumer never counts, and
# the basename is not a directory. PD_SPRINT empty or 1 sets nothing aside: 1 is also what an absent status file reads as.
pd_records() {
  local _rc=0
  cr_walk "$CONSUMER" "$P_ROOT" -type f -name "$P_CORPUS" > "$1.walk" 2>/dev/null || _rc=$?
  [ "$_rc" -ne 2 ] || return 2
  PD__C="$CONSUMER/" PD__R="$P_ROOT" PD__N="$PD_SPRINT" PD__A="$1.aside" LC_ALL=C awk '
    BEGIN { c = ENVIRON["PD__C"]; r = length(ENVIRON["PD__R"]); n = ENVIRON["PD__N"] + 0; h = 0 }
    n > 1 { m = split(substr($0, r + 1), d, "/")
            for (i = 1; i < m; i++) if (d[i] ~ /^s[0-9]+$/) { if (substr(d[i], 2) + 0 < n) { h++; next } break } }
    { print c $0 }
    END { print h > ENVIRON["PD__A"] }' "$1.walk" | sort > "$1"
  return 0
}

# pd_sprint -- the consumer's CURRENT SPRINT in PD_SPRINT, or PD_SPRINT empty and the reason in PD_WHY. Run at most once,
# by the first site that reaches its corpus. The program and its schema come from <dist> at <theirs>, else from the
# consumer's installed pair, as apply.sh's vd_join picks its classifier. `--root` names the consumer because the program
# otherwise answers for the caller's directory; AI_DLC_PROJECT_ROOT because it refuses to start where no root resolves.
# PD_WHY is one line with no scratch path in it: a row carrying it is byte-compared by `emit-report.sh --verify`.
pd_sprint() {
  local d="$TMP/sprint" p="" j="" rc=0
  PD_SPRINT=""; PD_WHY=""; PD_ASKED=1
  mkdir -p "$d/scripts" "$d/schemas"
  if git -C "$DIST" show "${THEIRS}:core/scripts/sprint-status.sh" > "$d/scripts/sprint-status.sh" 2>/dev/null \
     && git -C "$DIST" show "${THEIRS}:core/schemas/sprint-status.json" > "$d/schemas/sprint-status.json" 2>/dev/null; then
    p="$d/scripts/sprint-status.sh"; j="$d/schemas/sprint-status.json"
  elif cr_test "$CONSUMER" -f scripts/ai-dlc/sprint-status.sh && cr_test "$CONSUMER" -f .claude/schemas/sprint-status.json; then
    p="$CONSUMER/scripts/ai-dlc/sprint-status.sh"; j="$CONSUMER/.claude/schemas/sprint-status.json"
  else
    PD_WHY="neither the distribution at ${THEIRS} nor this consumer carries sprint-status.sh and its schema"
    return 0
  fi
  AI_DLC_PROJECT_ROOT="$CONSUMER" AI_DLC_SPRINT_STATUS_SCHEMA="$j" bash "$p" sprint-id --root "$CONSUMER" \
    > "$d/out" 2> "$d/err" < /dev/null || rc=$?
  PD_SPRINT="$(cat "$d/out")"
  if [ "$rc" -ne 0 ]; then
    PD_SPRINT=""
    PD_WHY="sprint-status.sh sprint-id exited ${rc}: $(awk '/FAIL/ && f == "" { f = $0 } NF { l = $0 } END { print (f != "" ? f : l) }' "$d/err" \
      | tr '\t' ' ' | sed 's#[^ ]*predicate-differential-[^ /]*#<scratch>#g')"
  else
    case "$PD_SPRINT" in ''|*[!0-9]*) PD_SPRINT=""; PD_WHY="sprint-status.sh sprint-id printed no sprint number" ;; esac
  fi
}

# pd_counts <records> <series> <compared> <passed> -- the counts of one row in p_counts. A site with no `pass:` cannot split
# its tokenless series, so it prints `unclassified=n/a`; `pass: in-verdict` declares that the verdict grammar already
# extracts the PASS verdict as a token, so a pass is counted in `compared` and every tokenless series is unclassified.
pd_counts() {
  p_counts="records=$1 series=$2 compared=$3"
  if [ "$P_PASS" = - ]; then
    p_counts="$p_counts unclassified=n/a (grammar spells failures only)"
  elif [ "$P_PASS" = in-verdict ]; then
    p_counts="$p_counts unclassified=$(($2 - $3)) (passes are verdict tokens)"
  else
    p_counts="$p_counts passed=$4 unclassified=$(($2 - $3 - $4))"
  fi
}

# The manifest's site blocks. Field-per-line, one block per predicate; a block is complete when
# `verdict:` closes it. `verdict:` is REQUIRED and a site missing it is refused rather than
# scored zero -- a site with no comparable verdict cannot produce a meaningful null.
#
# `corpus-root:` is OPTIONAL and defaults to `_bmad-output`, the root every site used before the
# field existed. The default is emitted HERE, never left empty: tab is IFS whitespace to `read`,
# so an empty column collapses and every later field shifts one place left.
#
# A `corpus-root:` that could leave the consumer tree or split the TSV is refused here and the
# refusal is carried to the site's row as `!bad:<reason>`: a `..` component, a leading `/`, or
# any whitespace. The value is taken by stripping the key, never by `index($0,$2)`, which finds
# a value like `root` inside the key itself.
#
# `pass:` is OPTIONAL: a `sed -nE` expression matching the line the predicate prints when it
# PASSES. With it, a series yielding no verdict token on either side is counted as passed when
# both sides print that line and unclassified otherwise. Without it, a grammar that spells only
# failures cannot tell those two apart, and the row says so instead of printing a number. It is
# emitted as `-` when absent, for the same collapsing-tab reason as the root default.
#
# `invoke-sprint:` and `sprint-var:` are OPTIONAL and `-` when absent: the argument form that limits
# the predicate to one sprint, and the variable the predicate's own parser stores that sprint in.
awk '
  /^reads:[[:space:]]/       { r=substr($0, index($0,$2)); e=""; c=""; s=""; i=""; v=""; k=""; p=""; q=""; w=""; next }
  /^entry:[[:space:]]/       { e=$2; next }
  /^corpus-root:[[:space:]]/ { k=$0; sub(/^corpus-root:[[:space:]]*/, "", k); sub(/[[:space:]]+$/, "", k);
                               if (k ~ /[[:space:]]/)                 k="!bad:whitespace";
                               else if (k ~ /^\//)                    k="!bad:absolute";
                               else if (k ~ /(^|\/)\.\.(\/|$)/)       k="!bad:parent";
                               next }
  /^corpus:[[:space:]]/      { c=substr($0, index($0,$2)); next }
  /^series:[[:space:]]/      { s=substr($0, index($0,$2)); next }
  /^invoke:[[:space:]]/      { i=substr($0, index($0,$2)); next }
  /^invoke-sprint:[[:space:]]/ { q=substr($0, index($0,$2)); next }
  /^sprint-var:[[:space:]]/  { w=$2; next }
  /^pass:[[:space:]]/        { p=$0; sub(/^pass:[[:space:]]*/, "", p); next }
  /^verdict:[[:space:]]/     { v=substr($0, index($0,$2));
                               if (k=="") k="_bmad-output";
                               if (p=="") p="-";
                               if (q=="") q="-";
                               if (w !~ /^[A-Za-z_][A-Za-z0-9_]*$/) w="-";
                               if (r!="" && e!="" && c!="" && s!="" && i!="" && v!="")
                                 printf "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r, e, c, s, i, v, k, p, q, w;
                               r=""; next }
' "$MANIFEST" > "$TMP/sites.tsv"

# THE CONSUMER'S KNOWN-SKILLS EXTENSION, RESOLVED ONCE, THE WAY A VALIDATOR ROOTED AT THE CONSUMER
# WOULD. Each side below runs with its project root pinned to its own probe root, so a predicate
# that searches for this file under that root finds nothing on EITHER side -- an identical empty
# input that parses as agreement. It is consumer DATA, not distribution data, so both sides get
# the consumer's copy, by path. A caller that set the variable explicitly keeps its value. An
# absent file is passed as an empty value, which the validator reads as "no extension".
if [ -n "${AI_DLC_KNOWN_SKILLS_EXT+x}" ]; then
  PD_EXT="$AI_DLC_KNOWN_SKILLS_EXT"
else
  PD_EXT=""
  # Tested root-relative through consumer-read.sh; PD_EXT keeps the ABSOLUTE path it always held,
  # because it is handed to a foreign program as a path.
  for cand in .claude/skills/ai-dlc/extensions/known-skills.json \
              skills/ai-dlc/extensions/known-skills.json; do
    cr_test "$CONSUMER" -f "$cand" && { PD_EXT="$CONSUMER/$cand"; break; }
  done
fi

# THE CONSUMER'S ESCALATIONS FILE, RESOLVED ONCE, THE SAME WAY. validate-gate-adjudication.sh reads
# it in `--series` mode whenever a series carries a FAIL_WAIVED verdict, defaulting to
# `$AI_DLC_PROJECT_ROOT/docs/escalations/pending.md` -- the probe root on each side, which holds no
# such file, so both sides read the same absent input and agree: a release that changes how waivers
# are read was unobservable. It is consumer DATA, so both sides get the consumer's copy, by path. A
# caller that set the variable explicitly keeps its value. An absent file (or one the consumer reader
# refuses) is passed as a path that does NOT exist, never as an empty value: the predicate reads an
# empty value as "default to the probe root", which would silently pick up distribution data the
# day a docs/ path entered a read-set. No other site's entry reads AI_DLC_ESCALATIONS.
if [ -n "${AI_DLC_ESCALATIONS+x}" ]; then
  PD_ESC="$AI_DLC_ESCALATIONS"
elif cr_test "$CONSUMER" -f docs/escalations/pending.md; then
  PD_ESC="$CONSUMER/docs/escalations/pending.md"
else
  PD_ESC="$TMP/no-escalations/pending.md"
fi

if [ ! -s "$TMP/sites.tsv" ]; then
  emit PREDICATE-UNDECIDABLE "predicate-sites.md" "the manifest parsed to ZERO complete sites. An empty site set produces no rows and reads exactly like a clean differential, so it is reported instead."
  exit 0
fi

PD_SPRINT=""; PD_WHY=""; PD_ASKED=0
while IFS="$(printf '\t')" read -r P_READS P_ENTRY P_CORPUS P_SERIES P_INVOKE P_VERDICT P_ROOT P_PASS P_SFORM P_SVAR; do
  [ -n "${P_READS:-}" ] || continue
  p_name="${P_ENTRY##*/}"
  case "$P_ROOT" in
    '!bad:'*)
      emit PREDICATE-UNDECIDABLE "$p_name" "the site's corpus-root: value is refused (${P_ROOT#!bad:}). It must be a directory relative to the consumer root, with no '..' component, no leading '/', and no whitespace; anything else could read outside the consumer or split this row. Nothing was compared."
      continue ;;
  esac
  # THE POPULATION DEFINITION, ON EVERY ROW THAT GOT PAST THE MANIFEST. A count a second party
  # cannot re-derive is not a measurement, and the definition is where every past disagreement
  # over these figures lived -- never in the arithmetic. One fixed spelling so one grep finds it,
  # each value backticked so a glob reaches a markdown report as code rather than as emphasis.
  # It is STATIC -- built from the manifest alone -- so `emit-report.sh` can carry it into the
  # byte-compared region without a corpus that grew between approve and verify failing the check.
  p_pop="population: root=\`${P_ROOT}\` corpus=\`${P_CORPUS}\` series=\`${P_SERIES}\`"

  # ---- MATERIALIZE THE WHOLE READ-SET PER SIDE, INTO A PROBE ROOT -------------------
  # Not the script alone. A predicate that resolves a SCHEMA at runtime moves when the schema
  # moves and the script does not -- measured at v0.382.0 (`d71d981e`), where
  # provenance-block.json changed and validate-provenance-block.sh was byte-identical on both
  # sides. Comparing scripts there returns 0 BY CONSTRUCTION, which is the failure this whole
  # detector exists to catch. The probe root preserves dist-relative paths so the incoming
  # script resolves the incoming schema by its own walk-up, exactly as it will on the consumer.
  side_missing=0; side_absent_at_base=0
  for side in base theirs; do
    [ "$side" = base ] && ref="$BASE" || ref="$THEIRS"
    # THE rm STAYS PER SITE: the two roots are reused by every site, and `diff -r` below compares
    # them WHOLE, so a previous site's materialized files left in place would read as this site's
    # read-set moving.
    rm -rf "$TMP/root-$side"; mkdir -p "$TMP/root-$side"
    # Both lists are split under the run's `set -f`: a member is a git pathspec `ls-files` matches,
    # and the listing is dist paths, so neither is ever pathname-expanded by the shell.
    # ONE `ls-files` PER SIDE over every member, not one per member: the listing is the union of the
    # per-member listings, and each file is written to its own path, so the order is immaterial.
    # quotePath=false: a non-ASCII member is otherwise listed C-quoted, `git show` is handed a
    # path that names nothing, and the side reads as unmaterializable.
    # THE LISTING IS THE REF'S TREE ALONE. `--with-tree` UNIONS the index into the listing, so on a
    # NON-BARE dist a member staged but absent from the ref is listed, `git show` of it fails, and
    # the side reads as unmaterializable. An index path that does not exist is an empty index: it
    # still globs, creates no file, and works on a bare dist. Not `ls-tree`, which does not glob.
    # shellcheck disable=SC2086 -- P_READS is a member LIST, deliberately split.
    pd_files="$(GIT_INDEX_FILE="$TMP/no-index" git -C "$DIST" -c core.quotePath=false ls-files --with-tree="$ref" -- $P_READS 2>/dev/null)"
    # Every directory the files need below the root, made by ONE `mkdir -p`. `${f%/*}` stands in
    # for `dirname`; a slashless path lives in the root, which is what `dirname`'s `.` named.
    pd_dirs=""
    for f in $pd_files; do
      case "$f" in */*) pd_dirs="$pd_dirs
$TMP/root-$side/${f%/*}" ;; esac
    done
    [ -z "$pd_dirs" ] || ( IFS='
'; mkdir -p $pd_dirs )
    for f in $pd_files; do
      git -C "$DIST" show "${ref}:${f}" > "$TMP/root-$side/$f" 2>/dev/null || side_missing=1
    done
    [ -f "$TMP/root-$side/$P_ENTRY" ] || { [ "$side" = base ] && side_absent_at_base=1 || side_missing=1; }
  done

  if [ "$side_absent_at_base" -eq 1 ]; then
    emit PREDICATE-STABLE "$p_name" "the predicate does not exist at ${BASE}, so this pull ADDS it. There is no prior verdict for a stored artifact to be reclassified AGAINST, and a first-time verdict is not a reclassification. ${p_pop}; nothing compared."
    continue
  fi
  if [ "$side_missing" -eq 1 ]; then
    emit PREDICATE-UNDECIDABLE "$p_name" "could not materialize the declared read-set [$P_READS] at ${THEIRS}, so the differential has no incoming side. This is not the same as the predicate being unchanged. ${p_pop}; nothing compared."
    continue
  fi

  # THE TWO SIDES MUST DIFFER, AND THE SUBJECT OF THAT TEST IS THE READ-SET. Two runs of one
  # program produce a perfect null that reads exactly like agreement -- `verification-discipline.md`,
  # "a differential must prove its two sides differ". Unchanged is a real and common answer; it
  # is just not a measured one.
  if diff -r -q "$TMP/root-base" "$TMP/root-theirs" >/dev/null 2>&1; then
    emit PREDICATE-STABLE "$p_name" "the whole declared read-set [$P_READS] is byte-identical at ${BASE} and ${THEIRS} — this pull moves neither the predicate nor any schema it reads, so no stored verdict can change. Reported rather than skipped: a null taken over two runs of the SAME program is not evidence about anything. ${p_pop}; nothing compared."
    continue
  fi

  # ---- the consumer's stored corpus --------------------------------------------------
  # READ THE LIVE TREE, and FINGERPRINT IT EITHER SIDE OF THE RUN. The subject is the current
  # sprint's in-flight records, and a frozen or committed-only corpus silently drops them; the
  # records of closed sprints are set aside before anything runs. The fingerprint covers the
  # judged records on both walks. But a consumer's `_bmad-output/` is written by its own
  # running pipeline -- measured moving twice during a single upstream session -- so a figure
  # taken across a moving corpus is a snapshot of a file somebody else is holding open. The
  # honest handling is to take it live and refuse the answer if it moved underneath.
  #
  # THE ROOT IS THE SITE'S `corpus-root:`, consumer-relative. A predicate whose stored subject
  # lives outside `_bmad-output/` -- `docs/escalations/pending.md` -- was otherwise unreachable,
  # and its site reported UNDECIDABLE on every consumer that had the file.
  #
  # WALKED THROUGH consumer-read.sh, root-relative, then made absolute again so `$TMP/records`, its
  # order and its byte count are what the absolute `find` produced. A walk refused as a path the
  # reader may not resolve (2) is UNDECIDABLE, never an empty corpus.
  [ "$PD_ASKED" -eq 1 ] || pd_sprint
  _pdw=0; pd_records "$TMP/records" || _pdw=$?
  if [ "$_pdw" -eq 2 ]; then
    emit PREDICATE-UNDECIDABLE "$p_name" "the corpus root [${P_ROOT}] is not a path the consumer reader may resolve (a '..' component, a leading '/' or a leading '-'), so no corpus was walked. ${p_pop}; nothing compared."
    continue
  fi
  fp_before="$(wc -c < "$TMP/records" | tr -d ' ')"
  n_aside=0; read -r n_aside < "$TMP/records.aside" || n_aside=0
  # PRINTED ON EVERY ROW WHOSE CORPUS WAS READ, 0 INCLUDED: `emit-report.sh` keys its fixed phrase on the
  # field being there, never on its value, so a sprint closing between approve and verify moves nothing.
  if [ -z "$PD_SPRINT" ]; then
    p_hist="historical=0 (every record judged: ${PD_WHY})"
  elif [ "$PD_SPRINT" -le 1 ]; then
    p_hist="historical=0 (every record judged: the current sprint reads as s${PD_SPRINT}, so none is earlier)"
  else
    p_hist="historical=${n_aside} (records of sprints before s${PD_SPRINT}, set aside)"
  fi

  # THE COUNTS OF THE TWO ROWS BELOW, whose judged corpus is empty.
  pd_counts 0 0 0 0

  # EVERY RECORD BELONGS TO A CLOSED SPRINT. Its own answer, decided before anything runs: not the
  # no-artifact row below (the pattern matched) and not the no-token row (no grammar was tried).
  if [ ! -s "$TMP/records" ] && [ "$n_aside" -gt 0 ]; then
    emit PREDICATE-STABLE "$p_name" "the read-set moved and every stored artifact belongs to a closed sprint, so all of them are historical and none is judged again. ${p_pop}; nothing compared; ${p_counts}; ${p_hist}."
    continue
  fi

  if [ ! -s "$TMP/records" ]; then
    emit PREDICATE-UNDECIDABLE "$p_name" "the corpus pattern [$P_CORPUS] matched NO stored artifact under ${CONSUMER}/${P_ROOT}. A pattern that matches nothing reports zero reclassifications and reads exactly like a clean tree; those are different answers and this is the second one. ${p_pop}; ${p_counts}; ${p_hist}."
    continue
  fi

  sed -E "$P_SERIES" "$TMP/records" | sort -u > "$TMP/series"
  n_series="$(grep -c . < "$TMP/series")"

  # THE FORM BOTH SIDES RUN. A directory series can hold several sprints' records in one directory, which no
  # path filter can split; a site declaring `invoke-sprint:` has the predicate itself limit the run. Only when
  # BOTH sides' own parser takes it: a side that does not reads the flag as a path and fails, a false
  # reclassification. Keyed on an ASSIGNMENT of the parser's variable, which a comment or usage line is not.
  p_form="$P_INVOKE"
  if [ "$P_SFORM" != - ]; then
    pd_no=""
    if [ -z "$PD_SPRINT" ]; then pd_no="the current sprint is not known"
    elif [ "$PD_SPRINT" -le 1 ]; then pd_no="the current sprint reads as s${PD_SPRINT}"
    elif [ "$P_SVAR" = - ]; then pd_no="the site declares no usable sprint-var:"
    else
      for side in base theirs; do
        [ "$side" = base ] && ref="$BASE" || ref="$THEIRS"
        grep -Eq "^[[:space:]]*${P_SVAR}=" "$TMP/root-$side/$P_ENTRY" || pd_no="${pd_no:+$pd_no and }the predicate at ${ref} does not take the sprint form"
      done
    fi
    if [ -z "$pd_no" ]; then
      p_form="$P_SFORM"; p_hist="${p_hist}; form=scoped to s${PD_SPRINT}; verdicts of other sprints in a judged directory are in records= and are not judged"
    else
      p_hist="${p_hist}; form=unscoped on both sides (${pd_no})"
    fi
  fi

  : > "$TMP/pairs"
  n_parsed=0; n_passed=0
  while IFS= read -r s; do
    [ -n "$s" ] || continue
    rel="${s#"$CONSUMER"/}"
    # shellcheck disable=SC2086 -- p_form is a declared argument FORM, deliberately split.
    inv="$(printf '%s' "$p_form" | sed "s|{sprint}|$PD_SPRINT|; s|{series}|$rel|")"
    # EACH SIDE IS ROOTED AT ITS OWN PROBE ROOT. A predicate that resolves a schema under its
    # project root otherwise falls through to the consumer's INSTALLED schema on both sides --
    # the cwd is the consumer, and `CLAUDE_PROJECT_DIR` or an inherited `AI_DLC_PROJECT_ROOT`
    # point there too -- so a schema-only change compares one schema with itself and reads
    # STABLE. A walk-up marker alone does not fix that: an inherited AI_DLC_PROJECT_ROOT wins
    # over the walk. Consumer data the probe root cannot hold is passed by path (PD_EXT and PD_ESC above).
    # The predicate runs AT the consumer root (cr_run), as the `( cd … )` it replaces did. `$inv`
    # is split into words under the run's `set -f` and never pathname-expanded: an argument such
    # as `--root .` or a gate-metrics path is the predicate's to resolve.
    # PREFIX ASSIGNMENTS, NEVER `env`: bash exports them to cr_run's command, and an `env` binary is
    # a fork of a tool the hermetic farm does not declare (it exited 127 in ledger-reverify).
    AI_DLC_PROJECT_ROOT="$TMP/root-base" AI_DLC_KNOWN_SKILLS_EXT="$PD_EXT" AI_DLC_ESCALATIONS="$PD_ESC" cr_run "$CONSUMER" bash "$TMP/root-base/$P_ENTRY"   $inv > "$TMP/out-base" 2>&1
    AI_DLC_PROJECT_ROOT="$TMP/root-theirs" AI_DLC_KNOWN_SKILLS_EXT="$PD_EXT" AI_DLC_ESCALATIONS="$PD_ESC" cr_run "$CONSUMER" bash "$TMP/root-theirs/$P_ENTRY" $inv > "$TMP/out-theirs" 2>&1
    a_base="$(sed -nE "$P_VERDICT" "$TMP/out-base" | sort -u | tr '\n' ',')"
    a_theirs="$(sed -nE "$P_VERDICT" "$TMP/out-theirs" | sort -u | tr '\n' ',')"
    # WHETHER EACH SIDE SPOKE ON THIS SERIES, recorded per side in columns 4 and 5 of the pairs
    # file for the one-sided-silence arm below. A side spoke if it yielded a verdict token, or, on
    # a site whose `pass:` is a sed expression, printed its pass line. The pass line is looked for
    # only on a side with no token, so a series is never read twice for the same answer.
    sp_b=0; sp_t=0
    [ -z "$a_base" ] || sp_b=1
    [ -z "$a_theirs" ] || sp_t=1
    if [ "$P_PASS" != - ] && [ "$P_PASS" != in-verdict ]; then
      [ "$sp_b" -eq 1 ] || [ -z "$(sed -nE "$P_PASS" "$TMP/out-base")" ] || sp_b=2
      [ "$sp_t" -eq 1 ] || [ -z "$(sed -nE "$P_PASS" "$TMP/out-theirs")" ] || sp_t=2
    fi
    if [ -n "$a_base" ] || [ -n "$a_theirs" ]; then
      n_parsed=$((n_parsed + 1))
    elif [ "$sp_b" -eq 2 ] && [ "$sp_t" -eq 2 ]; then
      n_passed=$((n_passed + 1))
    fi
    printf '%s\t%s\t%s\t%s\t%s\n' "$a_base" "$a_theirs" "$rel" "$sp_b" "$sp_t" >> "$TMP/pairs"
  done < "$TMP/series"

  _pdw=0; pd_records "$TMP/records2" || _pdw=$?
  if [ "$_pdw" -eq 2 ]; then
    emit PREDICATE-UNDECIDABLE "$p_name" "the corpus root [${P_ROOT}] is not a path the consumer reader may resolve (a '..' component, a leading '/' or a leading '-'), so the corpus could not be re-walked. ${p_pop}; nothing compared."
    continue
  fi
  fp_after="$(wc -c < "$TMP/records2" | tr -d ' ')"
  # THE COUNTS EVERY COMPARED ROW CARRIES. `compared` is the series yielding a verdict token on
  # at least one side. Of the rest, a site declaring `pass:` splits them: `passed` printed the
  # pass line on BOTH sides, and `unclassified` did neither -- the series this run could not
  # classify. A site with no `pass:` cannot make that split, so it prints `unclassified=n/a`
  # rather than a number that would read as one: there, a tokenless series is either a pass or
  # unparseable, and nothing in the output says which.
  n_records="$(grep -c . < "$TMP/records")" || n_records=0
  pd_counts "$n_records" "$n_series" "$n_parsed" "$n_passed"
  p_counts="${p_counts}; ${p_hist}"
  if [ "$fp_before" != "$fp_after" ]; then
    emit PREDICATE-UNDECIDABLE "$p_name" "the consumer's artifact corpus CHANGED while the differential was running (${fp_before} -> ${fp_after} bytes of path list) — its own pipeline is live. Any count taken across a moving corpus is a snapshot of a file another party is holding open. Re-run against a quiescent tree. ${p_pop}; ${p_counts}."
    continue
  fi

  # A CORPUS THAT PARSED TO NOTHING CANNOT DISCRIMINATE. If the verdict grammar extracted no
  # token from EITHER side of any series, the grammar is wrong or the predicate never ran, and
  # both of those report zero reclassifications. `verification-discipline.md`: point a search
  # grammar at its own subject before trusting its zero.
  # EVERY SERIES PASSING ON BOTH SIDES IS NOT THAT STATE: the pass line is a grammar that matched, on each
  # side of each series. One series silent on either side is not counted as passed and keeps the row here.
  if [ "$n_parsed" -eq 0 ] && { [ "$n_passed" -eq 0 ] || [ "$n_passed" -ne "$n_series" ]; }; then
    emit PREDICATE-UNDECIDABLE "$p_name" "the verdict grammar extracted NO token from either side across all ${n_series} series, so nothing was compared. A grammar that cannot spell its own subject scores every series as unchanged. This is a floor of unknown depth, not a clean result. ${p_pop}; ${p_counts}."
    continue
  fi

  # ONE SIDE SPOKE AND THE OTHER NEVER DID. A side that yields no verdict on ANY series did not
  # render a verdict that differs; it rendered none, and scoring every series changed on that
  # reads a broken probe as a mass reclassification. Measured: when gate_adjudication.py was
  # missing from the gate-adjudication site's read-set, the incoming side printed a NOTE line and
  # exited 2 on every series, and the row read "AT LEAST 14 of 14" RECLASSIFIES.
  # Keyed on the per-side `spoke` columns (verdict token, or a sed `pass:` line), never on an exit
  # code (a predicate may exit 0 having printed nothing) and never on empty output (the defect
  # printed a line). Fires only when one side spoke on ZERO series and the other on at least one;
  # a side silent on SOME series is ordinary per-series data and stays with the comparison below.
  # Either side may be the silent one: a base side whose grammar or read-set no longer reaches its
  # output is named "base", never folded into the incoming direction.
  # A `pass: -` site ABSTAINS: its grammar spells failures only, so a side that passes every
  # series and a side that crashed on every series both yield nothing, and a real mixed->all-pass
  # reclassification would read as silence here.
  if [ "$P_PASS" != - ]; then
    pd_silent="$(awk -F'\t' '$4!=0 {b=1} $5!=0 {t=1} END { if (b && !t) print "incoming"; else if (t && !b) print "base" }' "$TMP/pairs")"
    if [ -n "$pd_silent" ]; then
      [ "$pd_silent" = incoming ] && pd_ref="$THEIRS" || pd_ref="$BASE"
      emit PREDICATE-UNDECIDABLE "$p_name" "the ${pd_silent} side yielded no verdict on any series (no verdict token and no pass line at ${pd_ref}) while the other side yielded one on at least one series. A side that renders nothing has not rendered a different verdict: it did not run to a verdict at all. Either its read-set or invocation is broken at that ref, or the site's verdict or pass grammar no longer matches what that side prints (one way to get there is a DEFERred pull running the old manifest against the new predicate). Scoring every series changed would report a broken probe as a reclassification. ${p_pop}; ${p_counts}."
      continue
    fi
  fi

  n_changed="$(awk -F'\t' '$1!=$2' "$TMP/pairs" | grep -c . || true)"

  if [ "$n_parsed" -eq 0 ]; then
    emit PREDICATE-STABLE "$p_name" "the read-set moved and NO judged artifact changes verdict between ${BASE} and ${THEIRS}: all ${n_series} series print the predicate's pass line on both sides. THIS IS AN ENDPOINT COMPARISON AND SAYS NOTHING ABOUT THE INTERIOR of the range: a release that reclassifies and a later one in the same range that corrects it net to zero here. ${p_pop}; ${p_counts}."
    continue
  fi

  if [ "$n_changed" -eq 0 ]; then
    emit PREDICATE-STABLE "$p_name" "the read-set moved and NO judged artifact changes verdict between ${BASE} and ${THEIRS}: ${n_series} series compared, ${n_parsed} of them yielding a verdict token on at least one side. THIS IS AN ENDPOINT COMPARISON AND SAYS NOTHING ABOUT THE INTERIOR of the range — a release that reclassifies and a later one in the same range that corrects it net to zero here, correctly, and that is not this detector failing. Measured: 0.441.0 -> 0.442.0 reclassifies, 0.442.0 -> 0.443.0 repairs, 0.441.0 -> 0.443.0 is silent. If you need per-release visibility, walk the release commits as \`self-update-gate.sh --safe-stop\` does. The ${n_parsed} is the discriminating subset and it is a FLOOR over the judged records: those of closed sprints are historical and in no count but \`historical=\`. ${p_pop}; ${p_counts}."
    continue
  fi

  # THE COUNT IS A FLOOR AND THE ROW SAYS SO IN ITS OWN TEXT. It is a floor over the JUDGED records, the
  # ones no closed sprint owns. Artifacts written UNDER the incoming predicate agree with it by
  # construction, so they cannot discriminate, and which those are is not derivable here. A
  # detector that printed a bare count would reproduce the vacuous-clean failure one level up.
  emit PREDICATE-RECLASSIFIES "$p_name" "AT LEAST ${n_changed} of ${n_series} judged series change verdict between ${BASE} and ${THEIRS} (${n_parsed} yielded a comparable verdict at all). This is a FLOOR, not a count: a series written under the incoming predicate agrees with it by construction and cannot discriminate, and one whose verdict is unparseable on both sides is scored unchanged; records of closed sprints are historical and are not judged. Nothing in the pull's own diff is wrong — the artifacts did not move, the verdict on them did. Review the changed series before accepting this pull, and note that accepting it is a legitimate choice: this row does not block. AND THIS IS AN ENDPOINT COMPARISON: a release INSIDE the range that reclassifies and a later one that corrects it cancel here, so this count can be far smaller than the disruption any single interior release would have caused. Measured on the reference consumer: 0.441.0 -> 0.442.0 moves 48 of 119 series, while 0.438.0 -> 0.443.0 across the same corpus moves 1, because 0.443.0 repaired 0.442.0. Both are correct answers to different questions. For per-release visibility, walk the release commits as \`self-update-gate.sh --safe-stop\` does. ${p_pop}; ${p_counts}."

  awk -F'\t' '$1!=$2 {print $3"\t["$1"] -> ["$2"]"}' "$TMP/pairs" \
  | while IFS="$(printf '\t')" read -r c_path c_delta; do
      emit PREDICATE-RECLASSIFIES "$c_path" "verdict tokens $c_delta under $p_name."
    done
done < "$TMP/sites.tsv"

exit 0
}
[ "${BASH_SOURCE[0]}" = "$0" ] || return 0
pd_main "$@"
