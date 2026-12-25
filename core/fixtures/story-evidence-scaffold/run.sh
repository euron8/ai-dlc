#!/usr/bin/env bash
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
# Pin the Strategy Test IDs table, and Check 21's reading of it.
#
# SUBJECT. Five shipped files, one contract:
#   - stories-test-strategy.md, the Strategy Test IDs Table section: every story file's
#     `## Strategy Test IDs` table has a closed `Kind` vocabulary; Step 5 item 3 writes one row per
#     lettered strategy case.
#   - gate-validation.md Check 21: the citation set IS that table; a case letter with no row
#     fails; a strategy with no id table is a SKIP that says so, never a PASS.
#   - dev.md `## QA Handoff Evidence`: every table row resolved, every capture carrying its
#     command and head.
#   - validate-handoff-evidence.sh handoff mode at gate 1 is the one enforcer of that evidence;
#     qa.md carries no precondition of its own.
#   - implementation.md's pre-gate commit-presence paragraph and sprint-review.md §4: both
#     run validate-handoff-evidence.sh (handoff mode before gate 1, --strategy before the
#     sprint-review gate's Seam B).
# Most of this is prose the executing agents read, so the prose is the mechanism and this
# fixture pins it on the section that carries it. The mechanical part —
# validate-handoff-evidence.sh, which refuses a capture with no command line, an
# uncommitted mutation-RED capture, a glob cited as a capture, an empty Strategy Test IDs
# cell and a `test` cell whose node does not resolve — is driven below against seeded git
# worlds, each offender one property away from a clean world that carries the near-misses.
#
# WHY THE DEV AND QA ARMS SHADOW BEFORE THEY READ. The reference consumer shadows
# `team-roles/dev.md#Workflow Per Task` and `team-roles/qa.md#Validation Checklist` with
# override bodies of its own, so text placed in either section never reaches that consumer's
# dev or QA. Each arm therefore replaces those two sections with a stub first, the way the
# loader does, and only then looks. Text moved into a shadowed section still sits in the
# file, which a whole-file grep would accept; these arms must not.
#
# IN PROCESS. validate-handoff-evidence.sh, record-only-diff.sh and sprint-status.sh are loadable (each ends in a
# BASH_SOURCE guard before its one main call), and every cell asks them through he-inproc.sh's he_run: the
# validator's he_main in a subshell, its record-only-diff.sh and sprint-status.sh calls answered by THOSE FILES'
# own ro_main / ss_main in further subshells, so no bash is started per verdict. The receipts in this directory
# (receipt-bl809/815/843/845.sh) are NOT driven here: their control calls and BL-979's RAN SET run in
# story-evidence-receipts (shipped), so the pool runs them beside this fixture. They stay in this
# directory because their verify: lines name these paths. EQUIV is the one
# end-to-end run per distinct CLI outcome and holds the in-process answer
# byte-identical to `bash <subject>`; INPROC asserts no subject call fell back to a process.
#
# Exit 0 iff every arm holds; 1 on a finding; 2 (FIXTURE BROKEN) when a subject file cannot
# be located. An absent subject is never green.
set -u
DIR="$(cd "$(dirname "$0")" && pwd)"
. "$DIR/world.sh"

# THE GROUP DEAL. One fixture family, one table. The shipped run (no argument, group a) drives the arms whose verdict
# can depend on PLACEMENT: the located subjects, the capability guard, the prose sections as installed, the installed
# validator in place and the --list-captures read through it. Every other arm drives a COPY of the validator
# (world.sh's mk_tree), whose bytes are the same in both layouts, so it runs once, in the distribution, in the dist-only
# siblings story-evidence-scaffold-<g>, each of which execs this file with --group <g>. `--group all` runs every block
# (the authoring run). GDEAL is the one table, `<block> <group>`, one row per block. A row and its gsel call site
# must pair, and a group and its driver directory must pair:
# gjoin, run below in every dist-only group, fails on a block nobody runs, on one dealt twice and on a group
# with no driver.
GROUP=a
if [ "${1:-}" = "--group" ]; then
  [ "$#" -ge 2 ] || { echo "story-evidence-scaffold: --group needs a value" >&2; exit 2; }
  GROUP="$2"; shift 2
fi
GDEAL='
cap a
prose a
inplace a
listcaps a
era a
rbriefs a
b3 a
gjoin-probe a
handoff b
equiv b
gate2 b
dar-missing b
dar-grammar b
run-filter b
dar-n g
range c
replay c
abs-sym c
sibling c
redline c
waiver g
'
gsel() { # <block> -> 0 when this run drives it
  case "$GROUP" in all) return 0 ;; esac
  case "$GDEAL" in *"
$1 $GROUP
"*) return 0 ;; esac
  return 1
}
# gjoin <deal text> <run.sh> <fixtures dir>: one finding per line; exit 0 when there is none.
gjoin() {
  local deal="$1" runsh="$2" fxd="$3" g d n=0 f gw
  gw="$(mktemp -d "${TMPDIR:-/tmp}/gjoin.XXXXXX")" || { echo "gjoin: could not make a work directory"; return 1; }
  awk '/^[[:space:]]*#/ { next }
    $1 == "if" && $2 == "gsel" { s = $3; sub(/;$/, "", s); print s; next }
    $1 == "gsel" && $2 ~ /^[a-z]/ { print $2 }' "$runsh" | sort -u > "$gw/sites"
  awk 'NF == 2 { print $1 }' <<<"$deal" | sort > "$gw/names"
  uniq "$gw/names" > "$gw/namesu"
  if [ ! -s "$gw/sites" ] || [ ! -s "$gw/names" ]; then echo "gjoin: no call sites or no deal rows were read"; rm -rf "$gw"; return 1; fi
  for f in $(awk 'NR == FNR { k[$0] = 1; next } !($0 in k)' "$gw/namesu" "$gw/sites"); do echo "undealt: block $f has a call site and no row in GDEAL"; n=$((n + 1)); done
  for f in $(awk 'NR == FNR { k[$0] = 1; next } !($0 in k)' "$gw/sites" "$gw/namesu"); do echo "dangling: GDEAL row $f has no call site"; n=$((n + 1)); done
  for f in $(uniq -d "$gw/names"); do echo "dealt twice: block $f has more than one row"; n=$((n + 1)); done
  for g in $(awk 'NF == 2 && $2 != "a" { print $2 }' <<<"$deal" | sort -u); do
    d="$fxd/story-evidence-scaffold-$g"
    if ! grep -q -- "--group $g" "$d/run.sh" 2>/dev/null; then echo "no driver: group $g has no $d/run.sh running --group $g"; n=$((n + 1))
    elif [ ! -s "$d/.dist-only" ]; then echo "no marker: group $g's $d/.dist-only is absent or empty"; n=$((n + 1)); fi
  done
  for d in "$fxd"/story-evidence-scaffold-*; do
    [ -d "$d" ] || continue
    g="${d##*-}"
    awk -v g="$g" 'NF == 2 && $2 == g { f = 1 } END { exit f ? 0 : 1 }' <<<"$deal" || { echo "orphan: $d is dealt no block"; n=$((n + 1)); }
  done
  rm -rf "$gw"
  [ "$n" -eq 0 ]
}

STS="$(locate skills/ai-dlc/steps/stories-test-strategy.md)" || STS=""
GV="$(locate skills/ai-dlc/steps/gate-validation.md)" || GV=""
DEV="$(locate team-roles/dev.md)" || DEV=""
QA="$(locate team-roles/qa.md)" || QA=""
IMP="$(locate skills/ai-dlc/steps/implementation.md)" || IMP=""
SR="$(locate skills/ai-dlc/steps/sprint-review.md)" || SR=""
# HE, SCHEMA and SSH are located by world.sh.
# The prose subjects are read by the prose arms (and B3) only; a group without them neither requires nor reports them.
SUBJ="HE SCHEMA SSH"; gsel prose && SUBJ="STS GV DEV QA IMP SR HE SCHEMA SSH"
for v in $SUBJ; do
  eval "p=\${$v}"
  if [ -z "$p" ]; then
    echo "story-evidence-scaffold: FIXTURE BROKEN -- could not locate subject $v in either layout (core/ or .claude/). An absent subject is not a passing one." >&2
    exit 2
  fi
done

# The validator reads record-only-diff.sh beside it (its LABEL grammar; absent: exit 2, UNEVALUABLE),
# so it is a subject the fixture cannot pass without.
[ -f "$(dirname "$HE")/record-only-diff.sh" ] || { echo "story-evidence-scaffold: FIXTURE BROKEN -- record-only-diff.sh is not beside $HE" >&2; exit 2; }

# CAPGUARD-BEGIN
# THE HOST CAPABILITY, decided by LAYOUT (BL-942). The distribution needs an awk that ABORTS on a non-UTF-8
# byte under a UTF-8 locale (world.sh's UTF8_LOCALE probe; BSD awk does, gawk and mawk do not). On a consumer
# the host is not ours to assume, so it stands down. In the distribution that stand-down would move the
# counted start total with the box, so the distribution refuses, FIXTURE BROKEN, exit 2, before the first arm
# (a refused run carries 1 counted row, run.sh itself; hermetic-run.sh applies no J3 to an rc-2 run).
# The layout is this directory's POSITION, never a walk-up for marker directories.
# derive_layout <fixture dir> -> sets LAYOUT to dist, consumer or NEITHER
derive_layout() {
  local fname="${1##*/}" d
  LAYOUT=NEITHER
  d="$(dirname "$1")"
  while [ -n "$d" ] && [ "$d" != "/" ]; do
    if [ "$d/core/fixtures/$fname" = "$1" ]; then LAYOUT=dist; return 0; fi
    if [ "$d/tests/fixtures/$fname" = "$1" ]; then LAYOUT=consumer; return 0; fi
    d="$(dirname "$d")"
  done
  return 0
}
# cap_awk_where -> the awk this run resolves, with the file a farm symlink points at
cap_awk_where() {
  local a; a="$(command -v awk)" || { printf 'no awk on PATH'; return 0; }
  if [ -L "$a" ]; then printf '%s -> %s' "$a" "$(readlink "$a")"; else printf '%s' "$a"; fi
}
# cap_guard -> 0, or the refusal on stdout and 2. Reads LAYOUT and UTF8_LOCALE.
cap_guard() {
  [ "$LAYOUT" = dist ] || return 0
  [ -n "$UTF8_LOCALE" ] && return 0
  printf 'story-evidence-scaffold: FIXTURE BROKEN -- capability absent: no UTF-8 locale makes this awk abort on a non-UTF-8 byte (%s). Either that awk does not abort on a Latin-1 byte under en_US.UTF-8 or C.UTF-8 (gawk and mawk do not; BSD awk does), or neither locale exists. In the distribution a missing capability is a broken fixture, not a skip: its arms would not run, and the counted start total would move with the box. Remedy: put an awk that aborts on an invalid byte under a UTF-8 locale (the macOS /usr/bin/awk) first on the tool path, and install or enable en_US.UTF-8 so `locale -a` lists it.\n' "$(cap_awk_where)"
  return 2
}
# CAPGUARD-END
# THE CALL REGION, from the line after CAPGUARD-END through CAPCALL-END. The cap_call cells below evaluate exactly
# these lines, so a call that is deleted, disabled, hidden in a heredoc, preceded by an override or moved past the
# marker is seen by its BEHAVIOUR, not its text. UTF8_LOCALE is world.sh's probe, set before this region.
derive_layout "$DIR"
if [ "$LAYOUT" = NEITHER ]; then
  echo "story-evidence-scaffold: FIXTURE BROKEN -- layout: $DIR is neither <root>/core/fixtures/story-evidence-scaffold (distribution) nor <root>/tests/fixtures/story-evidence-scaffold (consumer), so whether a missing capability refuses or skips is undecidable" >&2
  exit 2
fi
echo "layout: $LAYOUT (position form)"
cap_guard >&2 || exit 2
# CAPCALL-END

WORK="$(mktemp -d "${TMPDIR:-/tmp}/story-evidence.XXXXXX")"
trap 'rm -rf "$WORK"' EXIT
# he-inproc.sh appends every subject call it could NOT answer in process here; the INPROC arm reads it.
export UT_FALLBACK_LOG="$WORK/.fallback"; : > "$UT_FALLBACK_LOG"
# shellcheck source=/dev/null
. "$DIR/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }
. "$DIR/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }

# PRE-WRAP CONSUMER GATE (BL-878): the validator is sourced below (he_ro_label) and a pre-wrap file would run its body.
# Neither half is SKIP (FIXTURE BROKEN in the distribution, exit 0 on a consumer); exactly one half FAILS. It reads the
# files mk_tree copies, and comes before any subject's consumed line.
ses_gate() { # ses_gate <subject> <entry-fn>: neither half SKIP, exactly one half FAIL, unreadable FIXTURE ERROR
  grep -qxF "$2() {" "$1"; _wg1=$?
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; _wg2=$?
  [ "$_wg1" -le 1 ] && [ "$_wg2" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $_wg1/$_wg2)" >&2; exit 2; }
  case "$_wg1$_wg2" in
    00) : ;;
    11) echo "SKIP: story-evidence-scaffold: $1 predates the in-process wrap"; fx_skip_exit "$DIR" ;;
    *) bad "$1 carries one half of the in-process wrap ($2 line: rc $_wg1, column-0 source guard: rc $_wg2) -- a respelled subject this fixture cannot drive"
       report_end story-evidence-scaffold ;;
  esac
}
ses_gate "$HE" he_main
ses_gate "$(dirname "$HE")/record-only-diff.sh" ro_main
ses_gate "$(dirname "$HE")/sprint-status.sh" ss_main

SUBJP="schemas/sprint-status.json scripts/validate-handoff-evidence.sh scripts/sprint-status.sh"
gsel prose && SUBJP="skills/ai-dlc/steps/stories-test-strategy.md skills/ai-dlc/steps/gate-validation.md team-roles/dev.md team-roles/qa.md skills/ai-dlc/steps/implementation.md skills/ai-dlc/steps/sprint-review.md $SUBJP"
for p in $SUBJP; do
  echo "HERMETIC-CONSUMED core/$p"
done
echo "HERMETIC-CONSUMED core/scripts/record-only-diff.sh"

# THE GROUP JOIN, in every dist-only group (b-g, and `all`), whose inputs.decl declares the sibling drivers. Group a
# ships, and a consumer carries no sibling directory, so a declares none and does not run it.
if [ "$GROUP" != a ]; then
  if gj="$(gjoin "$GDEAL" "$DIR/run.sh" "$DIR/..")"; then
    ok "GROUP JOIN: every block has one GDEAL row and one call site, and every group but a has its dist-only driver directory"
  else
    while IFS= read -r l; do bad "GROUP JOIN: $l"; done <<<"$gj"
  fi
fi
# The join's own probe: a clean seed reads no finding and each offender, one property away, reads exactly its own
# (a gjoin that prints nothing fails every offender cell). A commented call site must not count.
if gsel gjoin-probe; then
  GJ="$WORK/gj"; gjn=0
  mkdir -p "$GJ/fx/story-evidence-scaffold-b" "$GJ/fx2/story-evidence-scaffold-b" || { echo "FIXTURE ERROR: gjoin probe could not build its tree" >&2; exit 2; }
  printf 'if gsel aa; then\nfi\nif gsel bb; then\nfi\nif gsel cc; then\nfi\n# if gsel commented; then\n' > "$GJ/run.sh"
  for gd in fx fx2; do printf '#!/bin/bash\nexec bash "$IMPL" --group b "$@"\n' > "$GJ/$gd/story-evidence-scaffold-b/run.sh"; done
  printf 'a reason\n' > "$GJ/fx/story-evidence-scaffold-b/.dist-only"; : > "$GJ/fx2/story-evidence-scaffold-b/.dist-only"
  GJD='
aa a
bb b
cc b
'
  gj_ctl="$(gjoin "$GJD" "$GJ/run.sh" "$GJ/fx")"; gj_rc=$?
  gj_want() { # <label> <deal> <fixtures dir> <token>
    local o r
    o="$(gjoin "$2" "$GJ/run.sh" "$3")"; r=$?
    if [ "$r" = 1 ] && [ "$(grep -c . <<<"$o")" = 1 ] && grep -qF -- "$4" <<<"$o"; then gjn=$((gjn + 1))
    else bad "GROUP JOIN PROBE $1: want exactly one finding naming [$4], got rc $r [$o]"; fi
  }
  gj_want undealt "$(grep -v '^bb ' <<<"$GJD")" "$GJ/fx" 'undealt: block bb'
  gj_want dangling "$GJD
dd b" "$GJ/fx" 'dangling: GDEAL row dd'
  gj_want twice "$GJD
aa b" "$GJ/fx" 'dealt twice: block aa'
  gj_want nodriver "$(sed 's/^bb b$/bb c/' <<<"$GJD")" "$GJ/fx" 'no driver: group c'
  gj_want nomarker "$GJD" "$GJ/fx2" "no marker: group b's"
  gj_want orphan "$(sed 's/ b$/ a/' <<<"$GJD")" "$GJ/fx" 'orphan:'
  if [ "$gj_rc" = 0 ] && [ -z "$gj_ctl" ] && [ "$gjn" = 6 ]; then
    ok "GROUP JOIN PROBE: a clean seed reads no finding; an undealt block, a dangling row, a block dealt twice, a group with no driver, a driver with no marker and a driver dealt nothing each read exactly their own; a commented call site is not read"
  else bad "GROUP JOIN PROBE: the clean seed read rc $gj_rc [$gj_ctl] and $gjn of 6 offenders fired"; fi
fi

if gsel cap; then
# THE GUARD'S OWN CELLS. The CAPGUARD span is extracted and evaluated in a subshell with the probe overridden,
# so the refusal is seen to fire on a box whose awk DOES abort; no cell starts a counted process.
cap_span() { awk '/^# CAPGUARD-BEGIN$/ { f = 1; next } /^# CAPGUARD-END$/ { f = 0 } f' "$DIR/run.sh"; }
capcell() { # <span> <layout> <utf8 locale> -> "<rc>|<output>"
  ( eval "$1" || exit 9
    cap_awk_where() { printf 'PROBE-AWK'; }
    LAYOUT="$2"; UTF8_LOCALE="$3"
    o="$(cap_guard 2>&1)"; printf '%s|%s' "$?" "$o" )
}
laycell() { ( eval "$1" || exit 9; derive_layout "$2"; printf '%s' "$LAYOUT" ); }
CAP_SPAN="$(cap_span)"
case "$CAP_SPAN" in *"cap_guard()"*"derive_layout()"*|*"derive_layout()"*"cap_guard()"*) ;;
  *) echo "story-evidence-scaffold: FIXTURE BROKEN -- the CAPGUARD span is empty or lost cap_guard/derive_layout" >&2; exit 2 ;; esac
r="$(capcell "$CAP_SPAN" dist "")"
if [ "${r%%|*}" = 2 ] && grep -qF 'capability absent: no UTF-8 locale makes this awk abort on a non-UTF-8 byte (PROBE-AWK)' <<<"$r" \
   && grep -qF 'or neither locale exists' <<<"$r"; then
  ok "cap_dist_awk -- in the distribution, an awk that never aborts refuses (exit 2) naming both causes, the awk and the remedy"
else bad "cap_dist_awk -- in the distribution, a non-aborting awk did not refuse with the named causes (got ${r%%|*}: ${r#*|})"; fi
r="$(capcell "$CAP_SPAN" consumer "")"
if [ "$r" = "0|" ]; then ok "cap_consumer -- on a consumer, a non-aborting awk passes the guard silently (the guard stands down)"
else bad "cap_consumer -- on a consumer the guard did not stand down (got ${r%%|*}: ${r#*|})"; fi
r="$(capcell "$CAP_SPAN" dist en_US.UTF-8)"
if [ "$r" = "0|" ]; then ok "cap_dist_present -- in the distribution, an aborting awk passes the guard"
else bad "cap_dist_present -- the guard refused an awk that aborts (got ${r%%|*}: ${r#*|})"; fi
# THE CALL SITE, BY BEHAVIOUR. cap_region <file text> prints the lines after CAPGUARD-END through CAPCALL-END. callcell
# evaluates the span and then that region in a subshell, with the awk report overridden, UTF8_LOCALE forced and DIR
# set to a distribution path, so the region's own derive_layout derives dist. No bash is started.
# callcell <file text> <utf8 locale> -> "<rc>|<output>"
cap_region() { awk '/^# CAPGUARD-END$/ { f = 1; next } f { print } f && /^# CAPCALL-END$/ { exit }' <<<"$1"; }
callcell() {
  ( local_span="$(awk '/^# CAPGUARD-BEGIN$/ { f = 1; next } /^# CAPGUARD-END$/ { f = 0 } f' <<<"$1")"
    local_reg="$(cap_region "$1")"
    case "$local_reg" in *"# CAPCALL-END") ;; *) printf '9|no CAPCALL-END after CAPGUARD-END'; exit 0 ;; esac
    eval "$local_span" || { printf '9|span did not evaluate'; exit 0; }
    cap_awk_where() { printf 'PROBE-AWK'; }
    UTF8_LOCALE="$2"; DIR=/x/r/core/fixtures/story-evidence-scaffold
    o="$(eval "$local_reg" 2>&1)"; printf '%s|%s' "$?" "$o" )
}
CC_SELF="$(cat "$DIR/run.sh")"
r="$(callcell "$CC_SELF" "")"
if [ "${r%%|*}" = 2 ] && grep -qF 'capability absent: no UTF-8 locale makes this awk abort on a non-UTF-8 byte (PROBE-AWK)' <<<"$r" && grep -qF 'layout: dist' <<<"$r"; then
  ok "cap_called -- the shipped call region, evaluated with a non-aborting awk in the distribution, refuses (exit 2) naming it"
else bad "cap_called -- the shipped call region did not refuse a non-aborting awk in the distribution (got ${r%%|*}: ${r#*|})"; fi
r="$(callcell "$CC_SELF" en_US.UTF-8)"
if [ "$r" = "0|layout: dist (position form)" ]; then ok "cap_called_present -- the shipped call region with an aborting awk runs through (exit 0)"
else bad "cap_called_present -- the shipped call region refused an aborting awk (got ${r%%|*}: ${r#*|})"; fi
if [ "$(laycell "$CAP_SPAN" /x/r/core/fixtures/story-evidence-scaffold)" = dist ]; then ok "lay_dist -- <root>/core/fixtures/<name> derives dist"
else bad "lay_dist -- <root>/core/fixtures/<name> did not derive dist"; fi
if [ "$(laycell "$CAP_SPAN" /x/r/tests/fixtures/story-evidence-scaffold)" = consumer ]; then ok "lay_consumer -- <root>/tests/fixtures/<name> derives consumer"
else bad "lay_consumer -- <root>/tests/fixtures/<name> did not derive consumer"; fi
if [ "$(laycell "$CAP_SPAN" /x/r/fixtures/story-evidence-scaffold)" = NEITHER ]; then ok "lay_neither -- a path in neither layout derives NEITHER, never a default"
else bad "lay_neither -- a path in neither layout did not derive NEITHER"; fi
fi

echo "story-evidence-scaffold: subjects $STS $GV $DEV $QA $IMP $SR"

h3() { # <file> <heading regex> -> body of that ### section, heading excluded
  awk -v h="$2" '$0 ~ h {on=1; next} on && /^### /{exit} on{print}' "$1"
}
h2() { # <file> <exact ## heading text> -> body of that ## section, heading excluded
  awk -v h="$2" '$0 == h {on=1; next} on && /^## /{exit} on{print}' "$1"
}
shadow() { # <file> <exact ## heading text> -> the file with that section body replaced
  awk -v h="$2" '$0 == h {print; print "(shadowed by a consumer override)"; on=1; next}
                 on && /^## /{on=0} !on{print}' "$1"
}
flat() { tr '\n' ' ' | sed -e 's/\*\*//g' -e 's/[[:space:]][[:space:]]*/ /g'; }
has() { case "$1" in *"$2"*) return 0 ;; esac; return 1; }

REBIND='re-binds every `## Strategy Test IDs` cell naming the old node, across all story files'
CAPHDR='opens with `$ <the exact command>` on its first line and a line carrying `head: <full sha>`'

# check <sts> <gv> <dev> <qa> <imp> <sr> -> one line per failing arm; nothing when every
# arm holds. Presence-shaped throughout: every arm demands a string APPEAR in its own section.
check() {
  local sts="$1" gv="$2" dev="$3" qa="$4" imp="$5" sr="$6" b fl hd
  b="$(h3 "$sts" '^### Strategy Test IDs Table$')"
  if [ -z "$b" ]; then echo "SECTION strategy-table: could not be isolated"; else
    fl="$(flat <<<"$b")"
    has "$fl" '`Kind` is exactly one of `test`, `predicate`, `deploy-time`' \
      || echo "SCAFFOLD: the closed Kind vocabulary is absent from the Strategy Test IDs Table section"
  fi
  b="$(h3 "$sts" '^### Rename Verification$')"
  if [ -z "$b" ]; then echo "SECTION rename: could not be isolated"; else
    fl="$(flat <<<"$b")"
    has "$fl" "$REBIND" \
      || echo "REBIND-STS: the Rename Verification section does not re-bind every cell naming a renamed node"
  fi
  b="$(h3 "$sts" '^### 5\. Test Strategy$')"
  if [ -z "$b" ]; then echo "SECTION step 5: could not be isolated"; else
    fl="$(flat <<<"$b")"
    has "$fl" 'one row per lettered case' || echo "BIND: Step 5 does not write one table row per lettered strategy case"
  fi
  b="$(h3 "$gv" '^### 21\. ')"
  if [ -z "$b" ]; then echo "SECTION check 21: could not be isolated"; else
    fl="$(flat <<<"$b")"
    { has "$fl" 'The citation set is each story file'"'"'s `## Strategy Test IDs` table' \
      && has "$fl" "A Dev Agent Record's prose mention of a test is not a citation"; } \
      || echo "C21SET: Check 21 does not name the Strategy Test IDs table as its citation set"
    has "$fl" 'A case letter with no row' || echo "C21LETTER: Check 21 does not fail a case letter with no row"
    { has "$fl" 'SKIP, saying so:' && has "$fl" 'it is never a PASS'; } \
      || echo "C21SKIP: Check 21 lets a strategy with no id table read as other than a stated SKIP"
  fi
  shadow "$dev" '## Workflow Per Task' > "$WORK/.dev.shadowed"
  b="$(h2 "$WORK/.dev.shadowed" '## QA Handoff Evidence')"
  fl="$(flat <<<"$b")"
  { has "$fl" 'A story reaches QA only when its file carries all of the following' && has "$fl" 'Every `## Strategy Test IDs` row resolved'; } \
    || echo "DEV: after the consumer's Workflow Per Task shadow, dev.md carries no handoff requirement that every Strategy Test IDs row is resolved"
  has "$fl" "$REBIND" \
    || echo "DEV: rebind -- dev.md's handoff evidence does not re-bind every Strategy Test IDs cell a rename touches"
  { has "$fl" "$CAPHDR" && has "$fl" 'Every mutation-RED capture you cite is committed'; } \
    || echo "DEV: capture -- dev.md's handoff evidence prescribes no capture header or no committed RED capture"
  b="$(awk '/^\*\*Pre-gate commit-presence check\.\*\*/{on=1} on && /^$/{exit} on{print}' "$imp")"
  fl="$(flat <<<"$b")"
  { has "$fl" 'program also runs the handoff-evidence validator and its `--strategy` arm'; } \
    || echo "WIRE-IMP: implementation.md's pre-gate check does not run validate-handoff-evidence.sh in both modes"
  { has "$fl" '`status-not-review`' && has "$fl" '`status-yaml-mismatch`' \
    && has "$fl" 'A `SKIP STATUS (<reason>)` line' \
    && has "$fl" '`dar-missing` for a story whose `## Dev Agent Record` is absent' \
    && has "$fl" 'a one-line DAR carrying `lead (self-executed`'; } \
    || echo "WIRE-BK: implementation.md's pre-gate paragraph does not name the status, row and dar-missing refusals, the dar-missing remedy and the SKIP STATUS line"
  # BL-845: the smoke surface is defined once, in Check 11's bold paragraph, and the gate-2 go-signal
  # runs --smoke before QA is dispatched.
  b="$(h3 "$gv" '^### 11\. ')"
  fl="$(flat <<<"$b")"
  { grep -q '^\*\*Smoke surface\.\*\* ' <<<"$b" && has "$fl" 'tracked `docs/smoke-surface.txt`, one git pathspec per line' \
    && has "$fl" 'a lone `none` declaring' && has "$fl" "It is read at the story's base"; } \
    || echo "C11SURF: Check 11 does not define the smoke surface in its **Smoke surface.** paragraph"
  has "$fl" 'are enforced by `validate-handoff-evidence.sh` at every gate-1 handoff and at the gate-2 go-signal (`--smoke`)' \
    || echo "C11MECH: Check 11 does not say its two mechanical sub-clauses are enforced by validate-handoff-evidence.sh"
  b="$(awk '/^\*\*Gate-2 dispatch: the validation partitions/{on=1} on && /^$/{exit} on{print}' "$imp")"
  fl="$(flat <<<"$b")"
  { has "$fl" 'before any QA is dispatched, `gate-transition.sh <story> 2 <flags>` runs the `--smoke` arm of the handoff-evidence validator' \
    && has "$fl" 'Exit 1 refuses the go-signal'; } \
    || echo "WIRE-SMOKE: implementation.md's gate-2 dispatch does not run --smoke before QA is dispatched"
  b="$(h3 "$sr" '^### 4\. Gate Validation and Proceed$')"
  fl="$(flat <<<"$b")"
  has "$fl" 'validate-handoff-evidence.sh --strategy HEAD <every story file of this sprint>' \
    || echo "WIRE-SR: sprint-review §4 does not run validate-handoff-evidence.sh --strategy before the gate"
}

if gsel prose; then
# --- the subject -------------------------------------------------------------
out="$(check "$STS" "$GV" "$DEV" "$QA" "$IMP" "$SR")"
if [ -z "$out" ]; then
  ok "scaffold, table vocabulary, Step 5 binding, Check 21 citation set / letter / SKIP, dev handoff evidence past the consumer shadows, rename re-bind, capture header, pre-gate and sprint-review wiring"
else
  while IFS= read -r l; do bad "$l"; done <<<"$out"
fi

[ "${1:-}" = "--probe-only" ] && { [ "$fails" -eq 0 ] && exit 0; exit 1; }
if ( cd / && bash "$DIR/run.sh" --probe-only ) >/dev/null 2>&1; then
  ok "CWD: the fixture resolves its subjects from / as well as from the repo root"
else
  bad "CWD: run from / the fixture could not resolve or pass its subjects"
fi

fi

# --- validate-handoff-evidence.sh, driven ---------------------------------------
# The worlds, the case table, the verdict function and the vector live in world.sh. The
# BATTERY over this validator has been retired; this fixture keeps the control vector, the IN PLACE arm, the range and sibling-exit arms.
WORLDS_OK=1
if [ "$WORLDS_OK" -eq 1 ] && ! HECTL="$(mk_tree control)"; then
  WORLDS_OK=0; bad "FIXTURE BROKEN: could not build the control tree (scripts dir + schema), or sprint-status.sh is not beside the validator in it"
fi
if [ "$WORLDS_OK" -eq 1 ]; then
if gsel handoff; then
  se_need $(for c in $CASES; do printf '%s ' "${c%%:*}"; done)
  got="$(vector "$HECTL")"
  if [ "$got" = "$WANT" ]; then
    ok "HANDOFF/STRATEGY: each offender refused by its own arm only (no-command, red-untracked, glob-cited, empty-cell, node-missing, status-not-review, status-yaml-mismatch); the rename fails then passes after the re-bind; every near-miss quiet, the no-yaml world prints SKIP STATUS; the head WARN exits 0"
  else
    bad "HANDOFF/STRATEGY: verdict vector differs -- want [$WANT] got [$got] for [$CASES]"
  fi
fi
if gsel equiv; then
  se_need clean nocmd yamlmis empty fccode untracked
  # EQUIV: every cell below asks the subjects IN PROCESS (he-inproc.sh). This arm is the seam's proof and the
  # fixture's one END-TO-END run per distinct CLI outcome: each row runs
  # `bash <subject> <args>` and he_run/ro_run/ss_run on the SAME input, and stdout+stderr and the exit code
  # must be byte-identical. Rows: the validator's handoff refusal (1), pass (0) and UNEVALUABLE (2), strategy
  # 1/0, --gate2, --list-captures, --render-dar and its --check refusal, --smoke; record-only-diff.sh's paths
  # 1/0 and none-reason 0/1/2; sprint-status.sh's story-status over a mismatching and an untracked story.
  # Each refusing row's output must differ from its passing twin's, so the comparison cannot pass on two
  # identical answers.
  RO_SH="$(dirname "$HECTL")/record-only-diff.sh"; SS_SH="$(dirname "$HECTL")/sprint-status.sh"
  eq_row() { # <label> <fn> <subject> <args...>  -> appends "<label> <rc>" or "<label> DIFF" to $WORK/eq.rows
    local l="$1" fn="$2" urc crc
    shift 2
    "$fn" "$@" > "$WORK/eq.$l.u" 2> "$WORK/eq.$l.ue"; urc=$?
    FXCELL="cli-$l" bash "$@" > "$WORK/eq.$l.c" 2> "$WORK/eq.$l.ce"; crc=$?
    if cmp -s "$WORK/eq.$l.u" "$WORK/eq.$l.c" && cmp -s "$WORK/eq.$l.ue" "$WORK/eq.$l.ce" && [ "$urc" = "$crc" ]; then echo "$l $urc" >> "$WORK/eq.rows"
    else echo "$l DIFF($urc/$crc)" >> "$WORK/eq.rows"; fi
  }
  : > "$WORK/eq.rows"
  wc_="$WORK/world-clean"; wn_="$WORK/world-nocmd"; wy_="$WORK/world-yamlmis"; we_="$WORK/world-empty"; wf_="$WORK/world-fccode"
  eq_row h-refuse he_run "$HECTL" -C "$wn_" "$STORY" "$(cat "$wn_/.B")" "$(cat "$wn_/.T")"
  eq_row h-pass he_run "$HECTL" -C "$wc_" "$STORY" "$(cat "$wc_/.B")" "$(cat "$wc_/.T")"
  eq_row h-uneval he_run "$HECTL" -C "$wc_" "$STORY" "$(cat "$wc_/.B")" no-such-ref
  eq_row s-refuse he_run "$HECTL" -C "$we_" --strategy "$(cat "$we_/.T")" "$STORY"
  eq_row s-pass he_run "$HECTL" -C "$wc_" --strategy "$(cat "$wc_/.T")" "$STORY"
  eq_row g2 he_run "$HECTL" -C "$wy_" --gate2 "$STORY" "$(cat "$wy_/.B")" "$(cat "$wy_/.T")"
  eq_row lc he_run "$HECTL" -C "$wc_" --list-captures "$STORY" "$(cat "$wc_/.T")"
  eq_row rd he_run "$HECTL" -C "$wc_" --render-dar "$STORY" "$(cat "$wc_/.T")"
  eq_row rdc-refuse he_run "$HECTL" -C "$wc_" --render-dar "$STORY" "$(cat "$wc_/.T")" --check
  eq_row sm he_run "$HECTL" -C "$wc_" --smoke "$STORY" "$(cat "$wc_/.B")" "$(cat "$wc_/.T")"
  eq_row ro-paths-refuse ro_run "$RO_SH" paths -C "$wf_" "$STORY" "$(cat "$wf_/.B")" "$(cat "$wf_/.T")"
  eq_row ro-paths-pass ro_run "$RO_SH" paths -C "$wf_" "$STORY" "$(cat "$wf_/.T")" "$(cat "$wf_/.T")"
  eq_row ro-none-reason ro_run "$RO_SH" none-reason 'none, a record-only rework'
  eq_row ro-none-bare ro_run "$RO_SH" none-reason 'none'
  eq_row ro-none-not ro_run "$RO_SH" none-reason 'see dev report'
  eq_row ss-mismatch ss_run "$SS_SH" story-status --ref "$(cat "$wy_/.T")" --root "$wy_" "$STORY"
  eq_row ss-untracked ss_run "$SS_SH" story-status --ref "$(cat "$WORK/world-untracked/.T")" --root "$WORK/world-untracked" "$STORY"
  # rl-hit / rl-miss: render_dar's Full-collection label read is he_ro_label (the validator sources
  # record-only-diff.sh and calls ro_main, no bash start); it must answer as `bash record-only-diff.sh label` does on
  # a document whose label matches and on one where it does not (one cli cell per input).
  printf '%s\n' '## QA Handoff Evidence' '' '- Full-collection run: `pytest -q` (12 passed)' > "$WORK/rl.hit"
  printf '%s\n' '## QA Handoff Evidence' '' '- Smoke run: none, no runnable surface' > "$WORK/rl.miss"
  for rl_k in hit miss; do
    ( _UT_HE="$HECTL"; _UT_RO="$RO_SH"; _ut_fresh; fx_inproc "$_UT_HE" && . "$_UT_HE" || exit 2
      he_ro_label "$_UT_RO" 'Full-collection run:' ) < "$WORK/rl.$rl_k" > "$WORK/eq.rl-$rl_k.u" 2> "$WORK/eq.rl-$rl_k.ue"; urc=$?
    FXCELL="cli-ro-label-$rl_k" bash "$RO_SH" label 'Full-collection run:' < "$WORK/rl.$rl_k" > "$WORK/eq.rl-$rl_k.c" 2> "$WORK/eq.rl-$rl_k.ce"; crc=$?
    if cmp -s "$WORK/eq.rl-$rl_k.u" "$WORK/eq.rl-$rl_k.c" && cmp -s "$WORK/eq.rl-$rl_k.ue" "$WORK/eq.rl-$rl_k.ce" && [ "$urc" = "$crc" ]; then echo "rl-$rl_k $urc" >> "$WORK/eq.rows"
    else echo "rl-$rl_k DIFF($urc/$crc)" >> "$WORK/eq.rows"; fi
  done
  # ro-<mode>-<n>: record-only-diff.sh's ro_main, asked `( ro_main <mode> ... )` in process (no bash start) with the
  # validator sourced beside it, must answer as `bash record-only-diff.sh <mode>` does for each mode QA's
  # merge-review-shards.sh asks beyond the rows above (one cli cell per mode and outcome).
  printf '# Conventions\n\nThe canonical full-collection run is `pytest`.\n' > "$WORK/ro.conv"
  ro_eq() { # <label> <mode> <args...>  -> appends "<label> <rc>" or "<label> DIFF" to $WORK/eq.rows
    local l="$1" urc crc
    shift
    ( _UT_HE="$HECTL"; _UT_RO="$RO_SH"; _ut_fresh; fx_inproc "$_UT_HE" && . "$_UT_HE" || exit 2
      fx_inproc "$_UT_RO" && . "$_UT_RO" ro-source || exit 2
      ( ro_main "$@" ) ) < /dev/null > "$WORK/eq.$l.u" 2> "$WORK/eq.$l.ue"; urc=$?
    FXCELL="cli-$l" bash "$RO_SH" "$@" < /dev/null > "$WORK/eq.$l.c" 2> "$WORK/eq.$l.ce"; crc=$?
    if cmp -s "$WORK/eq.$l.u" "$WORK/eq.$l.c" && cmp -s "$WORK/eq.$l.ue" "$WORK/eq.$l.ce" && [ "$urc" = "$crc" ]; then echo "$l $urc" >> "$WORK/eq.rows"
    else echo "$l DIFF($urc/$crc)" >> "$WORK/eq.rows"; fi
  }
  ro_eq ro-waiver-1 waiver -C "$wc_" "$STORY" "$(cat "$wc_/.B")" 'none, AC1 waives it'
  ro_eq ro-waiver-2 waiver -C "$wc_" "$STORY" no-such-ref 'none, AC1 waives it'
  ro_eq ro-run-filter-0 run-filter '$ pytest' "$WORK/ro.conv"
  ro_eq ro-run-filter-1 run-filter '$ pytest -k smoke' "$WORK/ro.conv"
  ro_eq ro-run-span-0 run-span '`pytest` (12 passed), working directory `backend/app`'
  ro_eq ro-run-shape-see run-shape 'see `pytest -q` from the root, 1 passed' "$WORK/ro.conv"
  ro_eq ro-run-shape-0 run-shape '`pytest -q` from the root, see the log, 1 passed' "$WORK/ro.conv"
  EQWANT='h-refuse 1 h-pass 0 h-uneval 2 s-refuse 1 s-pass 0 g2 0 lc 0 rd 0 rdc-refuse 1 sm 0 ro-paths-refuse 1 ro-paths-pass 0 ro-none-reason 0 ro-none-bare 1 ro-none-not 2 ss-mismatch 0 ss-untracked 0 rl-hit 0 rl-miss 1 ro-waiver-1 1 ro-waiver-2 2 ro-run-filter-0 0 ro-run-filter-1 1 ro-run-span-0 0 ro-run-shape-see 1 ro-run-shape-0 0'
  got="$(tr '\n' ' ' < "$WORK/eq.rows")"; got="${got% }"
  if [ "$got" = "$EQWANT" ] && ! cmp -s "$WORK/eq.h-refuse.c" "$WORK/eq.h-pass.c" && ! cmp -s "$WORK/eq.s-refuse.c" "$WORK/eq.s-pass.c" \
     && ! cmp -s "$WORK/eq.ro-paths-refuse.c" "$WORK/eq.ro-paths-pass.c" && ! cmp -s "$WORK/eq.ss-mismatch.c" "$WORK/eq.ss-untracked.c" \
     && grep -qxF '`pytest -q` (12 passed)' "$WORK/eq.rl-hit.c" \
     && grep -q '^NOT-WAIVED: ' "$WORK/eq.ro-waiver-1.c" && grep -q 'UNEVALUABLE' "$WORK/eq.ro-waiver-2.ce" \
     && [ -s "$WORK/eq.ro-run-filter-1.c" ] && grep -qxF 'pytest' "$WORK/eq.ro-run-span-0.c" \
     && grep -q '^REFUSED no-command ' "$WORK/eq.h-refuse.c" && grep -q '^row	ready-for-dev	' "$WORK/eq.ss-mismatch.c"; then
    ok "EQUIV: in process and by CLI, byte-identical output and exit on every row, each refusal differing from its pass (handoff 1/0/2, strategy 1/0, --gate2, --list-captures, --render-dar and its --check refusal, --smoke; record-only-diff.sh paths 1/0 and none-reason 0/1/2; sprint-status.sh story-status twice; the validator's in-process record-only-diff.sh label read 0/1; record-only-diff.sh in process beside it, waiver 1/2, run-filter 0/1, run-span, run-shape pointer 1/0)"
  else
    bad "EQUIV: want [$EQWANT] with each refusal differing from its pass, got [$got]"
  fi
  # RENDER-DAR SIBLING: the validator beside a record-only-diff.sh that defines no ro_main (one line, `return 0`), asked the
  # `rd` row's question. A render without the sibling's reader would drop the full-collection count and say nothing, so it
  # is refused as handoff mode refuses it. The `rd` row above, exit 0 on this world with the real sibling, is the allow twin.
  if NOMAIN="$(mk_tree dar-nomain)" && printf 'return 0\n' > "$(dirname "$NOMAIN")/record-only-diff.sh"; then
    got="$(he_run "$NOMAIN" -C "$wc_" --render-dar "$STORY" "$(cat "$wc_/.T")" 2>&1)"; rc=$?
    if [ "$rc" -eq 2 ] && grep -qF 'defines no ro_main when sourced' <<<"$got" && ! grep -qF 'capture-heads' <<<"$got" \
       && grep -qF 'capture-heads' "$WORK/eq.rd.u"; then
      ok "RENDER-DAR SIBLING: beside a record-only-diff.sh that defines no ro_main, --render-dar exits 2 (UNEVALUABLE) and prints no block; beside the real one it renders"
    else
      bad "RENDER-DAR SIBLING: want exit 2 naming the missing ro_main and no block, got rc=$rc [$got]"
    fi
  else
    bad "FIXTURE BROKEN: could not build the tree whose record-only-diff.sh defines no ro_main"
  fi
fi
if gsel inplace; then
  se_need yamlmis noyaml
  # The SHIPPED validator, in place, beside its real sibling: the control tree above is a copy.
  got="$(verdict "$HE" "$WORK/world-yamlmis" h) $(verdict "$HE" "$WORK/world-noyaml" h)"
  if [ "$got" = "1:status-yaml-mismatch,:W 0::W:S" ]; then
    ok "IN PLACE: the shipped validator reaches its own sprint-status.sh (a row mismatch refuses, a missing yaml prints SKIP STATUS)"
  else
    bad "IN PLACE: the shipped validator did not reach its sibling -- want [1:status-yaml-mismatch,:W 0::W:S] got [$got]"
  fi
fi
if gsel gate2; then
  se_need yamlmis
  # --gate2 (arm h skipped at a gate-2 go-signal sha). The seeded offender is world-yamlmis, which arm (h)
  # refuses. g2_vec prints, for a script: the flagged run's "<rc>:<refusals>:<SKIP STATUS (--gate2 line seen y/n)>"
  # then the unflagged control's.
  g2_vec() { # <script> [unflagged] -> the flagged run's "<rc>:<refusals>:<SKIP STATUS (--gate2 line seen y/n)>"; with a 2nd arg, the unflagged control's
    local s="$1" w="$WORK/world-yamlmis" o rc
    if [ -n "${2:-}" ]; then o="$(he_run "$s" -C "$w" "$STORY" "$(cat "$w/.B")" "$(cat "$w/.T")" 2>/dev/null)"; rc=$?
    else o="$(he_run "$s" -C "$w" --gate2 "$STORY" "$(cat "$w/.B")" "$(cat "$w/.T")" 2>/dev/null)"; rc=$?; fi
    printf '%s:%s:%s' "$rc" "$(awk '/^REFUSED /{print $2}' <<<"$o" | tr '\n' ',')" "$(grep -qF 'SKIP STATUS (--gate2' <<<"$o" && echo y || echo n)"
  }
  # The unflagged control is read once, on the control validator.
  G2WANT='0::y'; G2CTL='1:status-yaml-mismatch,:n'
  got="$(g2_vec "$HECTL") $(g2_vec "$HECTL" unflagged)"
  if [ "$got" = "$G2WANT $G2CTL" ]; then ok "GATE2: with --gate2 the row-mismatch story prints SKIP STATUS (--gate2 ...) and is not refused for (h); without it the same story is still refused status-yaml-mismatch"
  else bad "GATE2: want [$G2WANT $G2CTL] got [$got]"; fi
fi
# The DAR arms share one vector reader and its wants (DAR-GRAMMAR and DAR-N read them in whichever group drives them).
DAR_WORLDS='daroff darfence darph darphok darself darmix clean'
DARWANT='1:R:absent 1:R:absent 1:R:empty 0:- 0:- 0:- 0:-'
dar_vec() { # <script>
  local s="$1" v o="" k
  for v in $DAR_WORLDS; do
    verdict "$s" "$WORK/world-$v" h > /dev/null
    k="$(awk '/^(REFUSED|WARN) dar-missing / { t = (/^REFUSED/) ? "R" : "W"; if (/ is absent at /) print t ":absent"; else if (/ is empty at /) print t ":empty"; else print t ":?" }' <<<"$VERDICT_OUT" | tr '\n' ',')"
    k="${k%,}"
    o="$o $VERDICT_RC:${k:--}"
  done
  printf '%s' "${o# }"
}
DARG_WORLDS='darfill darsub darmus dartbd dartodo dartodob darlbl'
DARGWANT='0:- 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty'
if gsel dar-missing; then
  se_need clean
  # (p) DAR-MISSING, a REFUSAL (exit 1). dar_vec reads, per world, "<rc>:<R|W>:<absent|empty>" off the
  # `REFUSED dar-missing` / `WARN dar-missing` line, or "<rc>:-" when neither prints. Refused: daroff
  # (heading deleted) and darfence (heading only inside a fence) absent; darph (graph's placeholder,
  # comment and blank-table template) empty. Passing twins, exit 0: darphok (the same plus one real
  # line), darself (the same plus ONLY the lead's one-line `lead (self-executed` DAR, the remedy the
  # refusal names), darmix (a ~~~ fence holding a ``` line, closed by ~~~, then the filled heading outside every fence) and clean (a filled DAR).
  if build_world "$WORK/world-daroff" daroff && build_world "$WORK/world-darfence" darfence \
     && build_world "$WORK/world-darph" darph && build_world "$WORK/world-darphok" darphok \
     && build_world "$WORK/world-darself" darself && build_world "$WORK/world-darmix" darmix; then
    got="$(dar_vec "$HECTL")"
    if [ "$got" = "$DARWANT" ]; then ok "DAR-MISSING: a deleted and a fenced-only Dev Agent Record heading are REFUSED absent and a section of template placeholders REFUSED empty, all exit 1; the same section with one real line, with only the lead's one-line 'lead (self-executed' DAR, and the filled DAR pass with exit 0"
    else bad "DAR-MISSING: want [$DARWANT] got [$got] for [$DAR_WORLDS]"; fi
  else
    bad "FIXTURE BROKEN: could not seed the dar-missing worlds"
  fi
fi
if gsel dar-grammar; then
  # (p) the fence and skeleton grammar. darfill (a DAR filled only inside a fence) passes; darsub, darmus, dartbd,
  # dartodo, dartodob and darlbl (a section holding only subheadings, a {{...}} token, TBD, TODO, [TODO], or labels
  # with nothing after the colon) are REFUSED empty.
  if build_world "$WORK/world-darfill" darfill && build_world "$WORK/world-darsub" darsub \
     && build_world "$WORK/world-darmus" darmus && build_world "$WORK/world-dartbd" dartbd \
     && build_world "$WORK/world-dartodo" dartodo && build_world "$WORK/world-dartodob" dartodob \
     && build_world "$WORK/world-darlbl" darlbl; then
    got="$(DAR_WORLDS="$DARG_WORLDS" dar_vec "$HECTL")"
    if [ "$got" = "$DARGWANT" ]; then ok "DAR-GRAMMAR: a Dev Agent Record filled only inside a code fence passes with exit 0; one holding only subheadings, a {{...}} token, TBD, TODO, [TODO] or labels with no value is REFUSED empty, exit 1"
    else bad "DAR-GRAMMAR: want [$DARGWANT] got [$got] for [$DARG_WORLDS]"; fi
  else
    bad "FIXTURE BROKEN: could not seed the dar grammar worlds"
  fi
fi
if gsel dar-n; then
  # (p) BL-510 N1-N3. N1: darn1c / darn1d (a `###` line valued after a colon / a spaced dash) pass; darn1ph /
  # darn1tbd (valued with a {{...}} token / TBD) stay REFUSED empty. N2: darn2b `- TBD`, darn2k `- {{...}}`,
  # darn2n `1. TODO` and darn2s `* {{...}}` REFUSED empty; darn2r `- Model: <value>` passes. N3: daropen (```) and
  # dartopen (~~~) over a token with the rest of the story inside the open fence, and daropenr (a real line in a
  # fence open to EOF) REFUSED empty; darclosed (a real line in a closed fence) passes. N4, `###` values only:
  # darn4dash `: -`, darn4em `: —`, darn4see `- see above`, darn4below `- see below`, darn4hnone `- none`,
  # darn4en `– none`, darn4dot `: None.` and darn4pfx `: – N/A`, darn4enbare `: –`, darn4emnone `: — none` and darn4hynone `: - none` REFUSED empty, one per branch of the rule;
  # darn4nm (`- none of ...`) and darn4seenm (`- wired X; see above`, the `^` anchor) pass, and so do the two
  # base-behaviour regressions darn4pl (a plain `- none` line) and darn4fence (`none` in a closed fence).
  DARN_WORLDS='darn1c darn1d darn1ph darn1tbd darn2b darn2k darn2n darn2r darn2s darn4dash darn4em darn4see darn4below darn4hnone darn4en darn4dot darn4pfx darn4enbare darn4emnone darn4hynone darn4nm darn4seenm darn4pl darn4fence daropen dartopen daropenr darclosed'
  DARNWANT='0:- 0:- 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 0:- 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 1:R:empty 0:- 0:- 0:- 0:- 1:R:empty 1:R:empty 1:R:empty 0:-'
  darn_ok=1
  for v in $DARN_WORLDS; do build_world "$WORK/world-$v" "$v" || darn_ok=0; done
  if [ "$darn_ok" -eq 1 ]; then
    got="$(DAR_WORLDS="$DARN_WORLDS" dar_vec "$HECTL")"
    if [ "$got" = "$DARNWANT" ]; then ok "DAR-N: a ### line valued after a colon or a spaced dash, a ### value opening none or carrying see above later, a bulleted real value, a plain - none line, none in a closed fence and a real line in a closed fence pass; a ### value that is a {{...}} token, TBD, a bare dash, N/A, none or see above / below, a bulleted - TBD / - {{...}} / * {{...}} / 1. TODO, and a fence left open (backtick or tilde, mid-file or to EOF) are REFUSED empty"
    else bad "DAR-N: want [$DARNWANT] got [$got] for [$DARN_WORLDS]"; fi
  else
    bad "FIXTURE BROKEN: could not seed the BL-510 dar worlds"
  fi
fi
if gsel range; then
  se_need clean
  # The range warning: base == frozen and a base that is not an ancestor of frozen each WARN
  # (exit 0, never a refusal); the normal range carries neither.
  range_vec() { # <script> -> "<eq rc>:<eq kinds> <rev rc>:<rev kinds> <normal kinds>"
    local s="$1" w="$WORK/world-clean" o rc a b n
    o="$(he_run "$s" -C "$w" "$STORY" "$(cat "$w/.T")" "$(cat "$w/.T")" 2>/dev/null)"; rc=$?
    a="$rc:$(awk '/^WARN range-/{print $2}' <<<"$o" | tr '\n' ',')"
    o="$(he_run "$s" -C "$w" "$STORY" "$(cat "$w/.T")" "$(cat "$w/.B")" 2>/dev/null)"; rc=$?
    b="$rc:$(awk '/^WARN range-/{print $2}' <<<"$o" | tr '\n' ',')"
    o="$(he_run "$s" -C "$w" "$STORY" "$(cat "$w/.B")" "$(cat "$w/.T")" 2>/dev/null)"
    n="n:$(awk '/^WARN range-/{print $2}' <<<"$o" | tr '\n' ',')"
    printf '%s %s %s' "$a" "$b" "$n"
  }
  RWANT='0:range-empty:, 0:range-base:, n:'
  got="$(range_vec "$HECTL")"
  if [ "$got" = "$RWANT" ]; then ok "RANGE: base == frozen and a non-ancestor base each WARN and exit 0; the story's own range warns nothing"
  else bad "RANGE: want [$RWANT] got [$got]"; fi
fi

if gsel replay; then
  se_need rpfirst rps319 rpok rphead rpu8
  # (j) replay-preamble and the replay block's head:. rp_vec reads the four (j) worlds and, from
  # rphead, which head WARN each capture gets: rp-red-head's first `head:` (above the block) is the
  # commit frozen only adds captures to, so a reader of THAT sha warns nothing, and the block's own
  # `head:` is the base, which warns head-tree. rp-red-fallback's block carries no `head:`, so the
  # one above it is read (head-tree), never head-missing.
  rp_vec() { # <script>
    local s="$1" o w="$WORK/world-rphead" hh hf
    o="$(he_run "$s" -C "$w" "$STORY" "$(cat "$w/.B")" "$(cat "$w/.T")" 2>/dev/null)"
    hh="$(awk '$1=="WARN" && $3=="test-results/rp-red-head.txt:"{print $2}' <<<"$o" | tr '\n' ',')"
    hf="$(awk '$1=="WARN" && $3=="test-results/rp-red-fallback.txt:"{print $2}' <<<"$o" | tr '\n' ',')"
    printf '%s %s %s %s head=%s fallback=%s u8=%s' "$(verdict "$s" "$WORK/world-rpfirst" h)" "$(verdict "$s" "$WORK/world-rps319" h)" \
      "$(verdict "$s" "$WORK/world-rpok" h)" "$(verdict "$s" "$WORK/world-rphead" h)" "${hh%,}" "${hf%,}" "$(verdict "$s" "$WORK/world-rpu8" h)"
  }
  RPWANT='1:replay-preamble,:W 1:replay-preamble,:W 0::W 0::W head=head-tree fallback=head-tree u8=1:replay-preamble,:W'
  got="$(rp_vec "$HECTL")"
  if [ "$got" = "$RPWANT" ]; then ok "REPLAY-PREAMBLE: a hand '\$ ' above the script's own refuses (with and without a second '\$ '), a replay at line 1 and the script's '\$ ' right above the replay are accepted, and head: is read from the replay block, falling back to the first head: when the block has none"
  else bad "REPLAY-PREAMBLE: want [$RPWANT] got [$got]"; fi
fi

if gsel abs-sym; then
  se_need clean empty
  # ABSOLUTE STORY PATH (BL-770). norm_story turns every story argument into one toplevel-relative
  # path in both modes. Cells, in order: handoff on the clean world with the story absolute and
  # physical; the same through a symlinked alias of the world (a second spelling of one directory,
  # which a textual `${STORY#$REPO/}` strip leaves absolute); a linked worktree of that world given
  # its own absolute story path (0); the same worktree given the MAIN world's absolute path, which
  # is outside its toplevel (2, where a textual strip reads it); a relative path climbing out of the
  # tree; `<world>/lnk/../x.md` with `lnk` an untracked symlink out of the tree, whose PHYSICAL
  # parent holds a readable x.md (0.909.0's escape: it must exit 2, never read that file); strategy
  # mode, absolute, with an empty cell only in the WORKING TREE (the committed story is clean, so
  # 0); strategy mode, absolute, with the empty cell committed (world-empty, 1). Before the fix the
  # first two refused story-untracked, the two escapes ran, and the working-tree cell read 1.
  ABSW="$WORK/world-absdirty"
  if build_world "$ABSW" clean && mkdir -p "$WORK/abs-out" && ln -s "$WORK/abs-out" "$ABSW/lnk" \
     && ln -s "$WORK/world-clean" "$WORK/alias-clean" && cp "$WORK/world-clean/$STORY" "$WORK/x.md" \
     && printf '| TX | z | test |  |\n' >> "$ABSW/$STORY" \
     && gitw "$WORK/world-clean" worktree add -q --detach "$WORK/wt-clean" "$(cat "$WORK/world-clean/.T")"; then
    abs_vec() { # <script>
      local s="$1" c="$WORK/world-clean" pc pe pw a o rc out=""
      pc="$(cd -P "$c" && pwd -P)"; pe="$(cd -P "$WORK/world-empty" && pwd -P)"
      pw="$(cd -P "$WORK/wt-clean" && pwd -P)"
      # <repo> <story>: the main world physical and aliased, the linked worktree's own absolute path,
      # and the main world's absolute path handed to the linked worktree (outside its toplevel).
      for a in "$c|$pc/$STORY" "$c|$WORK/alias-clean/$STORY" "$WORK/wt-clean|$pw/$STORY" "$WORK/wt-clean|$pc/$STORY"; do
        o="$(he_run "$s" -C "${a%%|*}" "${a#*|}" "$(cat "$c/.B")" "$(cat "$c/.T")" 2>/dev/null)"; rc=$?
        out="$out $rc:$(awk '/^REFUSED /{print $2}' <<<"$o" | tr '\n' ',')"
      done
      he_run "$s" -C "$c" "stories/../../x.md" "$(cat "$c/.B")" "$(cat "$c/.T")" >/dev/null 2>&1; out="$out climb=$?"
      he_run "$s" -C "$ABSW" "$ABSW/lnk/../x.md" "$(cat "$ABSW/.B")" "$(cat "$ABSW/.T")" >/dev/null 2>&1; out="$out lnk=$?"
      he_run "$s" -C "$ABSW" --strategy "$(cat "$ABSW/.T")" "$(cd -P "$ABSW" && pwd -P)/$STORY" >/dev/null 2>&1; out="$out sdirty=$?"
      he_run "$s" -C "$WORK/world-empty" --strategy "$(cat "$WORK/world-empty/.T")" "$pe/$STORY" >/dev/null 2>&1; out="$out scommit=$?"
      printf '%s' "${out# }"
    }
    ABSWANT='0: 0: 0: 2: climb=2 lnk=2 sdirty=0 scommit=1'
    got="$(abs_vec "$HECTL")"
    if [ "$got" = "$ABSWANT" ]; then ok "ABSOLUTE STORY: an absolute story path, physical or through a symlinked alias, reads as the relative one; a relative climb and a lnk/.. hop out of the tree exit 2 (UNEVALUABLE, no read); strategy mode reads the ref, not the working tree"
    else bad "ABSOLUTE STORY: want [$ABSWANT] got [$got]"; fi
    # STORY SYMLINK (BL-770). norm_story contains the story's DIRECTORY and keeps the link name, so
    # an untracked story that is itself a symlink is held to the same containment by story_text.
    # Cells, strategy mode at HEAD: an untracked symlink to a file OUTSIDE the tree whose bytes
    # carry an empty cell (2, never read; the read would give 1); an untracked symlink to an
    # in-tree clean copy (0, still readable); a TRACKED symlink blob to that same outside file (0:
    # `git show` emits the link string, nothing outside is read).
    if cp "$ABSW/$STORY" "$WORK/abs-out/evil.md" && cp "$WORK/world-clean/$STORY" "$ABSW/stories/clean-copy.md" \
       && ln -s "$WORK/abs-out/evil.md" "$ABSW/stories/untrk.md" && ln -s clean-copy.md "$ABSW/stories/inlink.md" \
       && ln -s "$WORK/abs-out/evil.md" "$ABSW/stories/tlink.md" \
       && { cat "$ABSW/$STORY"; echo 'the story whose git object is made unreadable below'; } > "$ABSW/stories/dmg.md" \
       && gitw "$ABSW" add stories/tlink.md stories/dmg.md \
       && gitw "$ABSW" commit -qm tlink; then
      sym_vec() { # <script>
        local s="$1" pa out=""
        pa="$(cd -P "$ABSW" && pwd -P)"
        he_run "$s" -C "$ABSW" --strategy HEAD stories/untrk.md >/dev/null 2>&1; out="$out out=$?"
        he_run "$s" -C "$ABSW" --strategy HEAD "$pa/stories/untrk.md" >/dev/null 2>&1; out="$out outabs=$?"
        he_run "$s" -C "$ABSW" --strategy HEAD stories/inlink.md >/dev/null 2>&1; out="$out in=$?"
        he_run "$s" -C "$ABSW" --strategy HEAD stories/tlink.md >/dev/null 2>&1; out="$out tracked=$?"
        printf '%s' "${out# }"
      }
      SYMWANT='out=2 outabs=2 in=0 tracked=0'
      got="$(sym_vec "$HECTL")"
      if [ "$got" = "$SYMWANT" ]; then ok "STORY SYMLINK: an untracked story symlinked out of the tree exits 2 (relative and absolute), one symlinked to an in-tree file is read, and a tracked symlink blob reads as its link string"
      else bad "STORY SYMLINK: want [$SYMWANT] got [$got]"; fi
      # STORY UNREADABLE. Two stories that are there and cannot be read, each carrying an empty cell a read would refuse
      # (1): an untracked file at mode 0, and a tracked one whose git object is at mode 0. Read as empty, either would
      # pass (0). The allow twins are the `in` and `tracked` cells above.
      DMGO="$(gitw "$ABSW" rev-parse HEAD:stories/dmg.md)"; DMGO="$ABSW/.git/objects/${DMGO%"${DMGO#??}"}/${DMGO#??}"
      if cp "$ABSW/$STORY" "$ABSW/stories/unread.md" && chmod 000 "$ABSW/stories/unread.md" && [ -f "$DMGO" ] && chmod 000 "$DMGO" \
         && [ ! -r "$ABSW/stories/unread.md" ] && [ ! -r "$DMGO" ]; then
        got=""
        for a in unread dmg; do
          o="$(he_run "$HECTL" -C "$ABSW" --strategy HEAD "stories/$a.md" 2>&1)"; rc=$?
          got="$got $a=$rc"; grep -qF "UNEVALUABLE — cannot read stories/$a.md" <<<"$o" && got="$got:named"
        done
        if [ "$got" = " unread=2:named dmg=2:named" ]; then ok "STORY UNREADABLE: an untracked story at mode 0 and a tracked one whose git object cannot be read each exit 2 naming the story, never a pass over an empty text"
        else bad "STORY UNREADABLE: want [ unread=2:named dmg=2:named] got [$got]"; fi
      else
        bad "FIXTURE BROKEN: could not seed two stories this user cannot read"
      fi
    else
      bad "FIXTURE BROKEN: could not seed the story-symlink cells"
    fi
  else
    bad "FIXTURE BROKEN: could not seed the absolute-story world"
  fi
fi
if gsel sibling; then
  se_need notreview
  # The story line is parsed WHATEVER sprint-status.sh exits. No yaml makes the shipped
  # story-status exit non-zero portably after its story line, so the sibling's exit is
  # synthesised: two trees whose sprint-status.sh is a wrapper that runs the real one, writes one
  # stderr line, and exits 3 in one tree and 0 in the other. Only the exit differs, so a SKIP in
  # the rc-3 tree is the exit's and not the wrapper's. Driven over notreview (story and row
  # in-progress): (g) must refuse in both, and the rc-3 tree adds a SKIP STATUS for the row.
  rc_tree() { # <name> <exit> -> path of the validator in a tree whose sibling exits <exit>
    local v d
    v="$(mk_tree "$1")" || return 1
    d="$(dirname "$v")"
    mv "$d/sprint-status.sh" "$d/sprint-status.real.sh" || return 1
    # The wrapper is LOADABLE as the real one is (an ss_main, then the source guard), so the validator's
    # `bash <dir>/sprint-status.sh` reaches it in process (he-inproc.sh); run by bash it answers the same.
    printf '#!/usr/bin/env bash\nss_main() {\n  ( . "${BASH_SOURCE[0]%%/*}/sprint-status.real.sh" || exit 2; ss_main "$@" )\n  echo "sprint-status: synthetic failure after the story line" >&2\n  exit %s\n}\n%s\nss_main "$@"\n' \
      "$2" '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' > "$d/sprint-status.sh" || return 1
    printf '%s\n' "$v"
  }
  if RC3="$(rc_tree ssrc3 3)" && RC0="$(rc_tree ssrc0 0)"; then
    RCWANT='1:status-not-review,:W:S 1:status-not-review,:W'
    rc_vec() { printf '%s %s' "$(verdict "$1" "$WORK/world-notreview" k)" "$(verdict "$2" "$WORK/world-notreview" k)"; }
    got="$(rc_vec "$RC3" "$RC0")"
    skip_line="$(he_run "$RC3" -C "$WORK/world-notreview" "$STORY" "$(cat "$WORK/world-notreview/.B")" "$(cat "$WORK/world-notreview/.T")" 2>/dev/null | grep -c '^SKIP STATUS (implementation-view row .*exited 3: sprint-status: synthetic failure')" || skip_line=0
    if [ "$got" = "$RCWANT" ] && [ "$skip_line" -eq 1 ]; then
      ok "SIBLING EXIT: a sprint-status.sh exiting 3 after its story line still lets (g) refuse status-not-review, and the row half prints one SKIP STATUS naming the exit; the same wrapper at exit 0 prints none"
    else
      bad "SIBLING EXIT: want [$RCWANT] and one SKIP STATUS naming exit 3, got [$got] and $skip_line"
    fi
  else
    bad "FIXTURE BROKEN: could not build the wrapped sprint-status.sh trees"
  fi
fi

if gsel redline; then
  # --- BL-833 RED LINE (rv_*) -----------------------------------------------------------------------
  # One world, one validator call per program, read per cell by token: rv_block in world.sh, whose header
  # carries the cells and the BL-834 invocation count.
  rv_block
  # --- end BL-833 RED LINE --------------------------------------------------------------------------
fi

if gsel waiver; then
  # --- BL-957 THE CANONICAL-RUN WAIVER (wv957-*) ----------------------------------------------------------
  # record-only-diff.sh WAIVER, which QA's merge-review-shards.sh asks of a `Canonical run:` value, over world.sh's
  # wv957wvbase world: the story at its base (.B) carries the `## Canonical-run waivers` entry.
  if build_world "$WORK/world-wv957wvbase" wv957wvbase; then
    # The waiver test itself, asked directly over wv957wvbase's story at its base,
    # which carries AC3 and AC1x2: AC3 waived, AC4 not (an id mismatch), AC1.2 not (a regex would match AC1x2),
    # AC1x2 waived (the fixed-string twin), and a value that is not the spelling.
    wv_dir() { # <script dir> -> "<rc>[<first stdout line>]" per cell, space-separated
      local wb out="" val o rc w="$WORK/world-wv957wvbase"
      wb="$(cat "$w/.B")"
      for val in 'none, AC3 waives it' 'none, AC4 waives it' 'none, AC1.2 waives it' 'none, AC1x2 waives it; the signer' 'none, the diff is record-only'; do
        o="$(ro_run "$1/record-only-diff.sh" waiver -C "$w" "$STORY" "$wb" "$val" 2>/dev/null)"; rc=$?
        out="$out $rc[${o%%:*}]"
      done
      printf '%s' "${out# }"
    }
    WVDWANT='0[WAIVED] 1[NOT-WAIVED] 1[NOT-WAIVED] 0[WAIVED] 1[NOT-WAIVED]'
    got="$(wv_dir "$(dirname "$HE")")"
    if [ "$got" = "$WVDWANT" ]; then ok "WAIVER (BL-957): record-only-diff.sh waiver matches the entry's AC id as a fixed string (AC3 and AC1x2 waived; AC4 and AC1.2 not), and a value that is not the spelling is NOT-WAIVED"
    else bad "WAIVER (BL-957): record-only-diff.sh waiver want [$WVDWANT] got [$got]"; fi
  else bad "FIXTURE BROKEN: could not seed git world 'wv957wvbase'"; fi
  # --- end BL-957 ---------------------------------------------------------------------------------------
fi
fi

if gsel run-filter; then
  # --- RUN-FILTER PARSER (rfp-*) ------------------------------------------------------------------------------------
  # record-only-diff.sh RUN-FILTER, which merge-review-shards.sh asks of QA's canonical-run line (ro_main run-filter),
  # asked DIRECTLY of one value per cell, in process: the file sourced once, ro_main run-filter called in its own
  # subshell per cell (one fx_inproc per source and per call), no bash start and no git world. Each cell reads <exit>, and `1+r` when an exit 1
  # prints its reason on stdout (an exit 1 with no reason reads `1`, never a refusal). Each refused cell sits beside its
  # accepted near-miss, one property apart. Values are the producer's text: rfs1 is graph s322 story 1.3's record line,
  # rfs2/rfs2n story 1.8's. The conventions files (rfp_conv, written under $WORK) are graph's own lines: decl is the
  # watchdog declaration, decl-docker the same with `--prelude <prelude-file> --docker` before its `--`, unit the root
  # `-m unit` run, server `pytest -n 8 server/tests` with no marker. Cells by property: a file-and-marker run (rfs1); a
  # declared wrapper run inside and outside its declaration (rfs2, rfs2n); a declared marker, a declared path and an
  # undeclared marker (rfs3, rfs5, rfs4); a <placeholder> before -k (rfph, rfphnm); a CHAIN cut at `;` and `&&` (rfch,
  # rfchnm, rfchnm2, rfch2, rfch2nm, rfa3, rfa3n, rfgr, rfdc, rfdcnm); prose before a backtick (rfd1, rfd1nm); a
  # mid-command redirection (rfrd); a quoted `;` (rfa1); an option's value and a file after it (rfa2, rfa2n, rfbt,
  # rfbtnm); a pytest span after a non-pytest one (rfsp, rfspnm); a QUOTED command, escaped quotes and nesting included
  # (rfbl, rfblnm, rfbe, rfjx, rfss, rfssnm, rfde, rfdenm); -o addopts (rfao, rfaonm); an unbalanced quote (rfqk); a
  # PREFIX program carrying its own options (rfto, rftonm, rfsu, rfsunm, rfto2, rfto2nm, rfdx, rfdxnm); npm's bare --
  # (rfnpm). A chained or quoted `cd` is `cd .`, so a refused cell and its near-miss differ only in what narrows.
  # rfp_conv <decl|decl-docker|unit|server> -> a conventions file on stdout
rfp_conv() {
  printf '# Coding Conventions\n\n'
  case "$1" in
    decl|decl-docker)
      cat <<'EOC' | if [ "$1" = decl-docker ]; then awk '{ i = index($0, " -- <pytest args>`"); if (i) $0 = substr($0, 1, i - 1) " --prelude <prelude-file> --docker" substr($0, i); print }'; else cat; fi
## Suite-Launch Admission and Watchdog (pytest)

Every dev and QA launch of a pytest or xdist suite MUST pass the admission check; a launch outside it is a QA reject.

- **Canonical watchdog form.** A proof run, and any honest-green run cited as gate evidence, MUST be wrapped by
  `scripts/pytest-footprint-watchdog.py`:
  `python3 scripts/pytest-footprint-watchdog.py --cwd <repo-root> --python <venv>/bin/python --artifact test-results/<name>.txt -- <pytest args>`.
  The two honest-green invocations take these pytest args: `rebalancer/tests -q -n 8` (rebalancer suite) and
  `-n 8 server/tests` (server suite). The wrapper changes neither selection nor collection count, so the
EOC
      ;;
    unit) cat <<'EOC'
- **Root `-m unit` honest-green (`S284`).** "Honest-green" for the repo-root
  `-m unit` marker selection is the canonical invocation
  `<venv>/bin/python -m pytest -m unit` run from the repository root, full
  collection, `tee`'d to a `test-results/` artifact. The pass/skip/fail counts
  MUST describe the WHOLE collected unit set; a collection error is a RED suite,
  not a footnote. Clean collection (0 collection errors) is the standing
  expectation: the canonical `-m unit` run collects the full tree with 0
  collection errors WITHOUT `--continue-on-collection-errors`.
EOC
      ;;
    server) cat <<'EOC'
- **Server-suite honest-green canonical invocation (`S320-3.3`, declared at gate 2).** "Honest-green" for the `server/tests` suite is the canonical invocation `pytest -n 8 server/tests` run from the repository root, full collection, with NO `-k`, NO `-m`, and NO `--deselect`, `tee`'d to a `test-results/` artifact. The integration-marker guard still drops unguarded integration-marked tests from that run; a reduced `-m` run is diagnostic-only and MUST NOT be cited as evidence.
EOC
      ;;
    *) return 1 ;;
  esac
}
  # The cells: <cell> TAB <conventions file or -> TAB <want> TAB <value>.
  cat > "$WORK/rfp.tab" <<'EOT'
rfs1	-	1+r	`.venv/bin/python -m pytest --tb=short -m "not integration" server/tests/test_s317_4_3b_fixture_predicate_twin.py server/tests/test_s315_4_base_binding.py server/tests/test_s322_1_3_nav_count_derivation_twin.py -q` from the repo root (the ci-local lane 15a invocation; .venv = the dependency setup below): 25 passed, 0 failed, 0 deselected, 0 skipped, 0 xfailed (capture test-results/s322-1-3/twin-lane-15a-run.txt). The repo-wide suite was not run: the story changes only lane 15a files.
rfs2	decl-docker	0	FINAL proof (head 5fdcb390c, certifies the tree to merge); `python3 -u scripts/pytest-footprint-watchdog.py --cwd <worktree> --python <worktree>/.venv-ci/bin/python --artifact test-results/s322-1-8-proof-n8.txt --docker -- -n 8 -q --tb=short` (repo root, full suite, no selection flags). Guard ADMITTED (`version ok: pytest 9.1.1`; `8 x 1.25 + 16 = 26.00 GiB <= headroom 57.44 GiB`; limit 28.720 GiB); `workers-observed: 8 distinct worker pids` (82128 82176 82237 82289 82325 82354 82378 82426); `peak-tree-rss-gib: 4.955`, `peak-single-rss-gib: 1.341`; `aborted-by-watchdog: false`; no sampler errors; 537.7 s; counts: 2 failed, 9234 passed, 534 skipped, 469 xfailed, 309 subtests passed; `pytest-exit-code: 1`. The run is NOT green solely because of the two PRE-EXISTING failures named in the classification block. Artifacts: `test-results/s322-1-8-proof-n8.txt` (+ `.txt.log`, `.stdout`).
rfs2n	decl	1+r	FINAL proof (head 5fdcb390c, certifies the tree to merge); `python3 -u scripts/pytest-footprint-watchdog.py --cwd <worktree> --python <worktree>/.venv-ci/bin/python --artifact test-results/s322-1-8-proof-n8.txt --docker -- -n 8 -q --tb=short` (repo root, full suite, no selection flags). Guard ADMITTED (`version ok: pytest 9.1.1`; `8 x 1.25 + 16 = 26.00 GiB <= headroom 57.44 GiB`; limit 28.720 GiB); `workers-observed: 8 distinct worker pids` (82128 82176 82237 82289 82325 82354 82378 82426); `peak-tree-rss-gib: 4.955`, `peak-single-rss-gib: 1.341`; `aborted-by-watchdog: false`; no sampler errors; 537.7 s; counts: 2 failed, 9234 passed, 534 skipped, 469 xfailed, 309 subtests passed; `pytest-exit-code: 1`. The run is NOT green solely because of the two PRE-EXISTING failures named in the classification block. Artifacts: `test-results/s322-1-8-proof-n8.txt` (+ `.txt.log`, `.stdout`).
rfs3	unit	0	`.venv/bin/python -m pytest -m unit` from the repo root: 3 passed
rfs4	server	1+r	`.venv/bin/python -m pytest -m unit` from the repo root: 3 passed
rfs5	server	0	`.venv/bin/python -m pytest -n 8 server/tests` from the repo root: 3 passed
rfph	-	1+r	`.venv/bin/python -m pytest --rootdir <repo> -k foo` 3 passed
rfphnm	-	0	`pytest -q --rootdir <repo>` 3 passed
rfch	-	1+r	`pytest -q > out.txt; pytest -k foo` 3 passed
rfchnm	-	0	`pytest -q > out.txt` 3 passed
rfchnm2	-	0	`pytest -q; pytest -q` 3 passed
rfd1	-	1+r	pytest -q -k foo, working directory `./`, 12 passed
rfd1nm	-	0	pytest -q, working directory `./`
rfrd	-	1+r	`pytest -q 1>out.txt -k foo` 3 passed
rfa1	-	0	`pytest -q --junitxml "a; b.xml"` 3 passed
rfa2	-	0	`pytest -q --reruns 1` 3 passed
rfa2n	-	1+r	`pytest -q --reruns 1 tests/test_x.py` 3 passed
rfa3	-	0	`uv pip install pytest pytest-xdist && pytest -n 8` 3 passed
rfa3n	-	1+r	`uv pip install pytest && pytest -k foo` 3 passed
rfsp	-	1+r	`cd /repo` then `pytest -k foo` 3 passed
rfspnm	-	0	`cd /repo` then `pytest -q` 3 passed
rfbl	-	1+r	`bash -lc "cd . && pytest -k x"` 3 passed
rfblnm	-	0	`bash -lc "cd . && pytest -q"` 3 passed
rfao	-	1+r	`pytest -o "addopts=-k foo"` 3 passed
rfaonm	-	0	`pytest -o "addopts=-q; x"` 3 passed
rfqk	-	1+r	`pytest -q -v' -k foo` 3 passed
rfto	-	1+r	`timeout 600 pytest -k foo`, then `pytest -q` 3 passed
rftonm	-	0	`timeout 600 pytest -q` 3 passed
rfnpm	-	0	`npm test -- -n 8 -q` 3 passed
rfch2	-	1+r	`pytest -q && cd . && pytest -k foo` 3 passed
rfch2nm	-	0	`pytest -q && cd . && pytest -q` 3 passed
rfbe	-	1+r	`bash -lc "cd . && pytest -k \"not slow\" -q"` 3 passed
rfsu	-	1+r	`sudo -u app pytest -k foo` then `pytest -q` 3 passed
rfsunm	-	0	`sudo -u app pytest -q` 3 passed
rfto2	-	1+r	`timeout -s KILL 600 pytest -k foo` then `pytest -q` 3 passed
rfto2nm	-	0	`timeout -s KILL 600 pytest -q` 3 passed
rfjx	-	0	`bash -lc "cd . && pytest -q --junitxml \"a b.xml\""` 3 passed
rfss	-	1+r	`bash -c "ssh h 'pytest -k x'"`, capture `test-results/full.txt`, counts: capture-heads block
rfssnm	-	0	`bash -c "pytest -q"`, capture `test-results/full.txt`, counts: capture-heads block
rfde	-	1+r	`ssh host "cd . && direnv exec . pytest -k x"` 3 passed
rfdenm	-	0	`ssh host "cd . && direnv exec . pytest -q"` 3 passed
rfdc	-	1+r	`pytest -q && direnv exec . pytest -k x` 3 passed
rfdcnm	-	0	`pytest -q && direnv exec . pytest -q` 3 passed
rfdx	-	1+r	`direnv exec . pytest -k x` then `pytest -q` 3 passed
rfdxnm	-	0	`direnv exec . pytest -q` then `pytest -q` 3 passed
rfgr	-	0	`pytest -q; grep pytest out.txt -c` 3 passed
rfbt	-	1+r	`pytest -q --basetemp <tmp> tests/test_x.py` 3 passed
rfbtnm	-	0	`pytest -q --basetemp <tmp>` 3 passed
EOT
  for rfp_k in decl decl-docker unit server; do rfp_conv "$rfp_k" > "$WORK/rfp.conv.$rfp_k" || bad "FIXTURE BROKEN: could not write the $rfp_k conventions file"; done
  # One subshell: the subject sourced once in a fresh environment, every cell one `( ro_main run-filter ... )` call.
  # Prints `<cell> <want> <got>` per row of the table.
  ( _UT_RO="$(dirname "$HECTL")/record-only-diff.sh"; _UT_W="$WORK"; _ut_fresh
    fx_inproc "$_UT_RO" && . "$_UT_RO" ro-source || exit 2
    while IFS=$'\t' read -r _UT_id _UT_cv _UT_want _UT_val; do
      _UT_a=(run-filter "$_UT_val"); [ "$_UT_cv" = - ] || _UT_a+=("$_UT_W/rfp.conv.$_UT_cv")
      fx_inproc "$_UT_RO"
      ( ro_main "${_UT_a[@]}" ) < /dev/null > "$_UT_W/rfp.o" 2> "$_UT_W/rfp.e"; _UT_rc=$?
      _UT_c="$_UT_rc"; [ "$_UT_rc" = 1 ] && [ -s "$_UT_W/rfp.o" ] && _UT_c="1+r"
      printf '%s %s %s\n' "$_UT_id" "$_UT_want" "$_UT_c"
    done < "$_UT_W/rfp.tab"
  ) > "$WORK/rfp.vec"; rfp_rc=$?
  rfp_n="$(awk 'END { print NR }' "$WORK/rfp.vec")"
  rfp_bad="$(awk '$2 != $3 { printf "%s want %s got %s; ", $1, $2, $3 }' "$WORK/rfp.vec")"
  rfp_r="$(awk '$3 == "1+r" { n++ } END { print n + 0 }' "$WORK/rfp.vec")"
  if [ "$rfp_rc" = 0 ] && [ "$rfp_n" = 48 ] && [ "$rfp_r" = 23 ] && [ -z "$rfp_bad" ]; then
    ok "RUN-FILTER PARSER: 48 values asked of record-only-diff.sh run-filter directly, 23 refused with a reason and 25 accepted, each as recorded (chains, quoted and nested commands, prefix options, redirections, placeholders, addopts, declared and undeclared markers, paths and wrapper options)"
  else bad "RUN-FILTER PARSER: subshell exit $rfp_rc, $rfp_n of 48 cells read, $rfp_r of 23 refused with a reason; mismatches: ${rfp_bad:-none}"; fi
  # --- end RUN-FILTER PARSER -------------------------------------------------------------------------------------------
fi

# --- B3: the gate-2 handoff preflight is wired -----------------------------------------------------
# implementation.md must carry, on some line, the EXACT go-signal invocation of handoff mode, which
# Rule A's GATE1-SKIP sentence and the preflight before every gate-2 dispatch run. Substring match on
# the line (the prose backticks it). The gate-1 line `... <base> <frozen-sha>` is a near-miss that must
# NOT satisfy it: asserted present and distinct. Absent, this arm FAILS (never green on absence).
if gsel b3; then
B3_LINE='the program runs the `--gate2` arm of the'
B3_NEAR='program also runs the handoff-evidence validator and its `--strategy` arm'
b3_has() { grep -qF -- "$B3_LINE" "$1"; }
if ! grep -qF -- "$B3_NEAR" "$IMP"; then
  bad "B3: FIXTURE BROKEN -- the gate-1 near-miss line is absent from implementation.md, so the arm cannot show it discriminates"
elif b3_has "$IMP"; then
  ok "B3: implementation.md runs handoff mode at the go-signal sha before gate 2 ($B3_LINE); the gate-1 <frozen-sha> line alone does not satisfy it"
else
  bad "B3: implementation.md carries no line naming '$B3_LINE' (the GATE1-SKIP and gate-2 preflight handoff call); the gate-1 <frozen-sha> line does not count"
fi
fi

# --- BL-808: --list-captures ------------------------------------------------------
# One world, three commits. L1's story cites: cap1 on a RED line AND on a plain line (one row),
# cap2 as `./`, the bare basename cap3.txt (a capture dir's file), and -- each of which must print
# NOTHING although its target is TRACKED -- `../x/y.txt` (a leading `../` climbs above the toplevel), an
# absolute x/y.txt under a directory OUTSIDE the world (an absolute path under the toplevel is BL-815's
# and lists its toplevel spelling, receipt-bl815.sh cell lc), a glob over
# cap4, an elided path to cap6, the bare y.txt (tracked, but x/ is not a capture dir at L1), and the
# untracked evidence/s1/untracked.txt (on disk only). L2 adds a full-path x/y.txt citation (the
# control that x/y.txt is printable at all); the working tree then cites cap5 on disk only, so the
# read at L2 must not print it, and L3 commits that line (the control that cap5 is printable).
# The vector is every cell's exact output.
if gsel listcaps && [ "$WORLDS_OK" -eq 1 ]; then
  LC_W="$WORK/world-listcaps"
  lc_ok=1
  mkdir -p "$LC_W/evidence/s1" "$LC_W/x" "$LC_W/docs/stories" && gitw "$LC_W" init -q || lc_ok=0
  if [ "$lc_ok" -eq 1 ]; then
    for i in 1 2 3 4 5 6; do printf '$ pytest\nline %s\n' "$i" > "$LC_W/evidence/s1/cap$i.txt"; done
    printf 'y\n' > "$LC_W/x/y.txt"
    {
      printf '# Story\n'
      printf 'Evidence: `evidence/s1/cap1.txt` is the RED capture, and ./evidence/s1/cap2.txt the green one.\n'
      printf 'Again, for the record: evidence/s1/cap1.txt\n'
      printf 'Relative: ../x/y.txt\n'
      printf 'Absolute: %s/x/y.txt and /etc/hosts.txt\n' "$WORK/world-listcaps-outside"
      printf 'Bare: cap3.txt and y.txt and nosuch.txt\n'
      printf 'Glob: evidence/s1/cap*.txt\n'
      printf 'Elided: evidence/.../cap6.txt\n'
      printf 'Untracked: evidence/s1/untracked.txt\n'
    } > "$LC_W/docs/stories/s.md"
    gitw "$LC_W" add -A && gitw "$LC_W" commit -qm l1 || lc_ok=0
    printf 'untracked\n' > "$LC_W/evidence/s1/untracked.txt"
    printf 'Tracked: x/y.txt\n' >> "$LC_W/docs/stories/s.md"
    gitw "$LC_W" add docs/stories/s.md && gitw "$LC_W" commit -qm l2 || lc_ok=0
    printf 'Later: evidence/s1/cap5.txt\n' >> "$LC_W/docs/stories/s.md"
    LC1="$(gitw "$LC_W" rev-parse HEAD~1)"; LC2="$(gitw "$LC_W" rev-parse HEAD)"
  fi
  # Seed controls: every must-not-print target is tracked at L1, and untracked.txt is not.
  lc_seed=""
  for p in x/y.txt evidence/s1/cap4.txt evidence/s1/cap5.txt evidence/s1/cap6.txt; do
    gitw "$LC_W" cat-file -e "${LC1:-x}:$p" 2>/dev/null || lc_seed="$lc_seed $p"
  done
  gitw "$LC_W" cat-file -e "${LC1:-x}:evidence/s1/untracked.txt" 2>/dev/null && lc_seed="$lc_seed untracked-is-tracked"
  [ -f "$LC_W/evidence/s1/untracked.txt" ] || lc_seed="$lc_seed untracked-absent"
  if [ "$lc_ok" -ne 1 ] || [ -n "$lc_seed" ]; then
    bad "LIST-CAPTURES: FIXTURE BROKEN -- the world could not be built or cannot express its cases [${lc_seed# }]"
  else
    lc_cell() { # <script> <frozen> -> "rc:<line>,<line>,..."
      local o rc
      o="$(he_run "$1" -C "$LC_W" --list-captures docs/stories/s.md "$2" 2>/dev/null)"; rc=$?
      printf '%s:%s' "$rc" "$(printf '%s\n' "$o" | grep . | tr '\n' ',')"
    }
    lc_vec() { # <script> -> L1 | L2 (disk carries cap5) | L3 (cap5 committed)
      local a b c
      a="$(lc_cell "$1" "$LC1")"; b="$(lc_cell "$1" "$LC2")"
      c="$(lc_cell "$1" "$LC3")"
      printf '%s | %s | %s' "$a" "$b" "$c"
    }
    gitw "$LC_W" add docs/stories/s.md && gitw "$LC_W" commit -qm l3 && LC3="$(gitw "$LC_W" rev-parse HEAD)"
    # After L3 the on-disk story still cites cap5, so the L2 cell reads a disk that names it: only a
    # read AT the ref keeps cap5 out of that cell.
    E='evidence/s1/'
    LCWANT="0:${E}cap1.txt,${E}cap2.txt,${E}cap3.txt, | 0:${E}cap1.txt,${E}cap2.txt,${E}cap3.txt,x/y.txt, | 0:${E}cap1.txt,${E}cap2.txt,${E}cap3.txt,${E}cap5.txt,x/y.txt,"
    got="$(lc_vec "$HE")"
    if [ "$got" = "$LCWANT" ]; then
      ok "LIST-CAPTURES: the story read AT the ref prints cap1 once (RED and plain citations), cap2 from './', the bare cap3.txt from its capture dir; '../', an outside absolute, glob, elided, untracked and the bare y.txt outside a capture dir print nothing; x/y.txt prints once cited by full path; cap5 cited on disk only is not printed at L2 and is at L3"
    else
      bad "LIST-CAPTURES: want [$LCWANT] got [$got]"
    fi
  fi
fi

# se_in <cwd> <script> <entry> <args...>: one in-process pass of a guarded subject's entry in a subshell (fx_inproc logs it); its
# stdout and stderr merged, its status the entry's. se_twin runs the SAME args in process and as `bash <script>` (the cell <cell>)
# from one starting state and compares stdout, stderr, exit status and every directory named in TW_STATE (written files included);
# it appends "<tag> <rc> OK|DIFF" to $WORK/tw.rows and leaves the CLI's output in TW_OUT and its status in TW_RC.
se_in() {
  ( cd "$1" || exit 1
    _se_s="$2"
    fx_inproc "$_se_s"
    . "$2" || exit 1
    shift 2
    fx_inproc "$_se_s"; "$@" ) 2>&1
}
TW_STATE=""
se_twin() { # <tag> <cwd> <script> <entry> <cell> <args...>
  local tag="$1" cwd="$2" scr="$3" ent="$4" cell="$5" irc crc d had="" st=OK
  shift 5
  for d in $TW_STATE; do if [ -e "$d" ]; then cp -R "$d" "$d.$tag.pre" && had="$had $d"; fi; done
  ( cd "$cwd" || exit 1
    fx_inproc "$scr"
    . "$scr" || exit 1
    fx_inproc "$scr"; "$ent" "$@" ) > "$WORK/tw.$tag.io" 2> "$WORK/tw.$tag.ie"; irc=$?
  for d in $TW_STATE; do
    [ ! -e "$d" ] || mv "$d" "$d.$tag.inproc"
    case " $had " in *" $d "*) mv "$d.$tag.pre" "$d" ;; esac
  done
  ( cd "$cwd" && FXCELL="$cell" bash "$scr" "$@" ) > "$WORK/tw.$tag.co" 2> "$WORK/tw.$tag.ce"; crc=$?
  cmp -s "$WORK/tw.$tag.io" "$WORK/tw.$tag.co" || st="${st%OK}DIFF-stdout"
  cmp -s "$WORK/tw.$tag.ie" "$WORK/tw.$tag.ce" || st="${st%OK}DIFF-stderr"
  [ "$irc" = "$crc" ] || st="${st%OK}DIFF-rc"
  for d in $TW_STATE; do
    if [ -e "$d" ] && [ -e "$d.$tag.inproc" ]; then diff -r "$d" "$d.$tag.inproc" > /dev/null 2>&1 || st="DIFF-dir-${d##*/}"
    elif [ -e "$d" ] || [ -e "$d.$tag.inproc" ]; then st="DIFF-presence-${d##*/}"; fi
  done
  echo "$tag $crc $st" >> "$WORK/tw.rows"
  TW_RC=$crc; TW_OUT="$(cat "$WORK/tw.$tag.co" "$WORK/tw.$tag.ce")"
}
: > "$WORK/tw.rows"

# --- E4 era token: the producer stamps, the judge reads --------------------------------------------------------------
# strategy-rows.sh --bind writes the token line into the Strategy Test IDs section it binds, and strategy-self-check.sh
# --handoff judges the Kind vocabulary only in a section carrying it. Drive the PRODUCER, then the JUDGE on what it wrote:
# a producer that stops writing the token turns the FAIL cell into a SKIP and the presence cell red. The ALLOW twin
# (Kind test) is in the same run, one property apart. Both scripts are loadable: every cell is an in-process pass, and one CLI cell
# per distinct outcome (bind written, --rows refused, --handoff FAIL, --handoff PASS) is compared with its in-process twin (se_twin).
if gsel era; then
  ER_D=""
  for cand in "$SE_WDIR/../../scripts" "$SE_WDIR/../../../scripts/ai-dlc"; do
    if [ -f "$cand/strategy-rows.sh" ] && [ -f "$cand/strategy-self-check.sh" ] && [ -f "$cand/era-token.sh" ]; then ER_D="$cand"; break; fi
  done
  if [ -z "$ER_D" ]; then
    echo "SKIP ERA: strategy-rows.sh, strategy-self-check.sh or era-token.sh is not in this tree; nothing was checked"
    fx_dist_layout "$DIR" && fx_skip_exit "$DIR"
  else
    ses_gate "$ER_D/strategy-rows.sh" sr_main
    ses_gate "$ER_D/strategy-self-check.sh" ss_main
    for f in strategy-rows.sh strategy-self-check.sh; do echo "HERMETIC-CONSUMED core/scripts/$f"; done
    ER_W="$WORK/world-era"
    mkdir -p "$ER_W/stories" || bad "ERA: FIXTURE BROKEN -- cannot make the world"
    # story-1-1 is the one the self-check judges, and that check FAILs a story with no LOCKED_REQUIREMENTS block, which
    # exits before INCOMPLETE can print: it carries the §2a block, a requires_context pointer to an anchor seeded here.
    printf -- '# Locked requirements\n\n## LR-1\n\n- one\n' > "$ER_W/locked-requirements.md"
    printf -- '---\nid: S9-1.1\nstatus: draft\n---\n# Story\n\n<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->\n<!-- Source: user input -->\nrequires_context: ../locked-requirements.md#LR-1\n- one\n<!-- END LOCKED_REQUIREMENTS -->\n\n## Acceptance Criteria\n\n- **AC1 (EXISTENTIAL).** one\n- **AC2 (UNIVERSAL).** two\n\n## Deferred ACs\n\n- **AC2** (live_ops). restated\n\n## Acceptance Criteria Evidence\n\n- **AC1 (U).** restated\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n' > "$ER_W/stories/story-1-1.md"
    # LETTER: the same --bind run letters a second story. AC1 cites another enumeration through a hyphenated id, AC2 through
    # the word answer; AC3 is the near-miss, its own (a)/(b) right after an id token ended by a colon.
    printf -- '---\nid: S9-1.2\nstatus: draft\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (EXISTENTIAL).** the venue holds FR-S9-2 (a) and FR-S9-2 (b) as read\n\n### Group\n\n- **AC2 (EXISTENTIAL).** each path follows the operator answer (a) or answer (b)\n- **AC3 (UNIVERSAL).** FR-S9-2: (a) refuses and (b) logs\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n' > "$ER_W/stories/story-1-2.md"
    # LIST-HEADED: AC1 owns five list items (a)-(e); AC2's opening sentence cites AC1's cells (a) to (d) and (e) in prose and
    # owns three list items (a)-(c), so it letters a-c; AC3 is the near-miss, an inline-only "(a) X, (b) Y", lettered a, b;
    # AC4's hard-wrapped prose line opens with (a) alone, which does not run to (b), so its prose letters it a, b, c;
    # AC5 cites AC3 (a) and AC6 (b) and enumerates nothing of its own, so it is one row with Case -;
    # AC6's (a) follows "enumeration", a word ending in "on" but not the word on, so it is lettered a, b.
    printf -- '---\nid: S9-1.5\nstatus: draft\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (UNIVERSAL).** each cell reds alone:\n  - (a) one\n  - (b) two\n  - (c) three\n  - (d) four\n  - (e) five\n- **AC2 (UNIVERSAL).** reds exactly the cell named among cells (a) to (d), and the two-approve cell (e), when:\n  - (a) the first\n  - (b) the second\n  - (c) the third\n- **AC3 (EXISTENTIAL).** (a) refuses, (b) logs\n- **AC4 (UNIVERSAL).** the gate reds on\n  (a) a missing file, (b) an empty file and (c) a bad one\n- **AC5 (UNIVERSAL).** the row keeps the pool_id of AC3 (a) and the tally that AC6 (b) sums\n- **AC6 (UNIVERSAL).** Inline enumeration (a) one, (b) two\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n' > "$ER_W/stories/story-1-5.md"
    printf -- '---\nid: S9-1.3\nstatus: draft\n---\n# Story\n\n#### acceptance criteria\n\n- **AC1 (U).** one\n\n##### Notes\n\n- **AC2 (U).** under a deeper child\n\n#### Dev Notes\n\n- **AC3 (U).** restated in a sibling\n\n## Acceptance Criteria (cont.)\n\n- **AC4 (U).** restated\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n' > "$ER_W/stories/story-1-3.md"
    printf -- '---\nid: S9-1.4\nstatus: draft\n---\n# Story\n\n### Scope\n\n**Acceptance criteria**:\n\n- **AC1 (U).** label one\n\n#### Detail\n\n- **AC2 (U).** under a deeper child\n- **AC2a (U).** a suffixed label\n\n### Next\n\n**Acceptance Criteria Evidence:**\n\n- **AC3 (U).** restated after the same-level heading\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n' > "$ER_W/stories/story-1-4.md"
    TW_STATE="$ER_W/stories"
    se_twin era-bind "$ER_W" "$ER_D/strategy-rows.sh" sr_main cli-era-bind --sprint 9 --stories-dir "$ER_W/stories" --bind
    er_out="$TW_OUT"; er_rc=$TW_RC; TW_STATE=""
    er_n="$(grep -cx 'ai-dlc-era: e4-forward-1' "$ER_W/stories/story-1-1.md")"
    if [ "$er_rc" -eq 0 ] && [ "$er_n" = 1 ] && grep -qxF '| ST9-1.1-AC1 | - |  |  |' "$ER_W/stories/story-1-1.md" && grep -qxF '| ST9-1.1-AC2 | - |  |  |' "$ER_W/stories/story-1-1.md"; then
      ok "ERA: strategy-rows.sh --bind wrote the ai-dlc-era: e4-forward-1 line once, as its own line, and one empty row per AC"
    else
      bad "ERA: --bind rc=$er_rc, token lines=$er_n [$er_out]"
    fi
    er_l="$(grep -E '^\| ST9-' "$ER_W/stories/story-1-2.md" | tr '\n' ' ')"
    if [ "$er_l" = "| ST9-1.2-AC1 | - |  |  | | ST9-1.2-AC2 | - |  |  | | ST9-1.2-AC3 | a |  |  | | ST9-1.2-AC3 | b |  |  | " ]; then
      ok "LETTER: a (a)/(b) after FR-S9-2 or after answer is a citation (one row, Case -); an AC's own (a)/(b) after 'FR-S9-2:' is lettered a, b"
    else
      bad "LETTER: bound rows [$er_l]"
    fi
    er_l5="$(grep -E '^\| ST9-' "$ER_W/stories/story-1-5.md" | sed 's/ |  |  |$//' | tr '\n' ' ')"
    if [ "$er_l5" = "| ST9-1.5-AC1 | a | ST9-1.5-AC1 | b | ST9-1.5-AC1 | c | ST9-1.5-AC1 | d | ST9-1.5-AC1 | e | ST9-1.5-AC2 | a | ST9-1.5-AC2 | b | ST9-1.5-AC2 | c | ST9-1.5-AC3 | a | ST9-1.5-AC3 | b | ST9-1.5-AC4 | a | ST9-1.5-AC4 | b | ST9-1.5-AC4 | c | ST9-1.5-AC5 | - | ST9-1.5-AC6 | a | ST9-1.5-AC6 | b " ]; then
      ok "LETTER list-headed: an AC with list items (a)-(c) letters only those (3 rows) though its prose cites another AC's cells (a) to (d) and (e); its sibling owns (a)-(e) (5 rows); an inline-only (a) X, (b) Y AC letters a, b; a hard-wrapped prose line opening (a) letters a, b, c from its prose; AC3 (a) and AC6 (b) in prose are citations (one row, Case -); (a) after a word ending in 'on' is lettered a, b"
    else
      bad "LETTER list-headed: story-1-5 rows [$er_l5]"
    fi
    er_set() { awk -v k="$1" '{ if ($0 == "| ST9-1.1-AC1 | - |  |  |") print "| ST9-1.1-AC1 | - | " k " | x.py::t |"; else if ($0 == "| ST9-1.1-AC2 | - |  |  |") print "| ST9-1.1-AC2 | - | test | y.py::t |"; else print }' "$ER_W/stories/story-1-1.md" > "$2"; }
    for er_k in unit test; do
      mkdir -p "$ER_W/$er_k" && er_set "$er_k" "$ER_W/$er_k/story-1-1.md"
      se_twin "era-$er_k" "$ER_W" "$ER_D/strategy-self-check.sh" ss_main "cli-era-$er_k" --sprint 9 --stories-dir "$ER_W/$er_k" --handoff
      printf '%s\n' "$TW_OUT" > "$ER_W/$er_k.out"
    done
    if grep -q 'FAILED  kind-vocabulary' "$ER_W/unit.out" && grep -q 'Kind "unit" is not one of' "$ER_W/unit.out"; then
      ok "ERA: strategy-self-check.sh --handoff FAILs Kind unit in the table the producer stamped"
    else
      bad "ERA: Kind unit in a stamped table was not refused: $(grep kind-vocabulary "$ER_W/unit.out" | head -1)"
    fi
    # D5: a dev's handoff judges its OWN story. A second stamped story in the same dir still has empty cells; the dir-wide run
    # (control) refuses it, and --story on the first does not, with no --sprint and never INCOMPLETE.
    cp "$ER_W/stories/story-1-1.md" "$ER_W/test/story-2-1.md"
    se_in "$ER_W" "$ER_D/strategy-self-check.sh" ss_main --handoff --story "$ER_W/test/story-1-1.md" > "$ER_W/own.out"
    se_in "$ER_W" "$ER_D/strategy-self-check.sh" ss_main --handoff --stories-dir "$ER_W/test" > "$ER_W/dir.out"
    if grep -q 'ok      kind-vocabulary (1 judged, 0 SKIP pre-era)' "$ER_W/own.out" && ! grep -q 'INCOMPLETE' "$ER_W/own.out" \
       && grep -q '^STRATEGY-SELF-CHECK: PASS' "$ER_W/own.out" \
       && grep -q 'FAILED  kind-vocabulary' "$ER_W/dir.out" && grep -q 'story-2-1.md' "$ER_W/dir.out"; then
      ok "ERA: --handoff --story judges that story alone (a second stamped story with empty cells does not fail it; the dir-wide run does)"
    else
      bad "ERA: --story scoping: own=[$(grep -e kind-vocabulary -e '^STRATEGY-SELF-CHECK' "$ER_W/own.out" | tr '\n' ' ')] dir=[$(grep kind-vocabulary "$ER_W/dir.out" | head -1)]"
    fi
    if grep -q 'ok      kind-vocabulary (1 judged, 0 SKIP pre-era)' "$ER_W/test.out" && grep -q '^STRATEGY-SELF-CHECK: PASS' "$ER_W/test.out"; then
      ok "ERA: the same stamped table with Kind test is judged, passes the Kind arm and the whole --handoff run PASSes"
    else
      bad "ERA: Kind test in a stamped table: $(grep -e kind-vocabulary -e '^STRATEGY-SELF-CHECK' "$ER_W/test.out" | tr '\n' ' ')"
    fi
    # --- BL-1259: acceptance criteria are read only under the story's one Acceptance Criteria section heading ---------
    # RESTATEMENT / NEAR MISS: story-1-1 carries '## Deferred ACs' (AC2) and '## Acceptance Criteria Evidence' (AC1) beside
    # its two section ACs; only the two section ACs mint rows, so its table has exactly ST9-1.1-AC1 and ST9-1.1-AC2.
    # SUBHEADING: story-1-2 carries a '### Group' line inside the section, before AC2; its rows still derive in full.
    er_f11="$ER_W/stories/story-1-1.md"
    er_n11="$(grep -c '^| ST9-' "$er_f11")"
    if [ "$er_n11" = 2 ] && grep -qxF '## Deferred ACs' "$er_f11" && grep -qxF '| ST9-1.1-AC1 | - |  |  |' "$er_f11" && grep -qxF '| ST9-1.1-AC2 | - |  |  |' "$er_f11"; then
      ok "BL-1259 restatement: an AC line under '## Deferred ACs' mints no row (story 1-1 binds exactly ST9-1.1-AC1 and ST9-1.1-AC2)"
    else
      bad "BL-1259 restatement: story-1-1 bound $er_n11 rows (want 2): $(grep '^| ST9-' "$er_f11" | tr '\n' ' ')"
    fi
    if grep -qxF '### Group' "$ER_W/stories/story-1-2.md" && [ "$er_l" = "| ST9-1.2-AC1 | - |  |  | | ST9-1.2-AC2 | - |  |  | | ST9-1.2-AC3 | a |  |  | | ST9-1.2-AC3 | b |  |  | " ]; then
      ok "BL-1259 subheading: a '### Group' line inside the section keeps the ACs after it (story 1-2 binds ST9-1.2-AC1 to ST9-1.2-AC3)"
    else
      bad "BL-1259 subheading: story-1-2 rows [$er_l]"
    fi
    if [ "$er_rc" -eq 0 ] && grep -qxF '## Acceptance Criteria Evidence' "$er_f11" && grep -qxF -e '- **AC1 (U).** restated' "$er_f11" && [ "$er_n11" = 2 ]; then
      ok "BL-1259 near-miss: an AC line under '## Acceptance Criteria Evidence', right after the exact section, adds no row (bind rc 0, two rows)"
    else
      bad "BL-1259 near-miss: bind rc=$er_rc rows=$er_n11"
    fi
    # LABEL (story-1-4): '**Acceptance criteria**:' under '### Scope' opens the section at level 3; '#### Detail' stays in it, '### Next' closes it, so
    # the AC after '**Acceptance Criteria Evidence:**' (a bold label with trailing text) mints nothing.
    # HEADING TOLERANCE: story-1-3 carries '#### acceptance criteria' (level 4, lower case) with an AC under a '#####' child, then a
    # '#### Dev Notes' sibling and '## Acceptance Criteria (cont.)' restating ACs; only the two in-section ACs mint rows (AC1, AC2).
    # SUFFIX: story-1-4's AC2a mints its own id, ST9-1.4-AC2a, beside AC2's.
    er_l3="$(grep -E '^\| ST9-' "$ER_W/stories/story-1-3.md" | tr '\n' ' ')"
    er_l4="$(grep -E '^\| ST9-' "$ER_W/stories/story-1-4.md" | tr '\n' ' ')"
    if [ "$er_rc" -eq 0 ] && [ "$er_l3" = "| ST9-1.3-AC1 | - |  |  | | ST9-1.3-AC2 | - |  |  | " ] && [ "$er_l4" = "| ST9-1.4-AC1 | - |  |  | | ST9-1.4-AC2 | - |  |  | | ST9-1.4-AC2a | - |  |  | " ]; then
      ok "BL-1259 heading-tolerance: '#### acceptance criteria' is the section, a '#####' child stays in it, a '#### Dev Notes' sibling and '(cont.)' close it (story 1-3 binds ST9-1.3-AC1, ST9-1.3-AC2); a bold label under '### Scope' opens one that a '### Next' closes (story 1-4 binds AC1, AC2 and the suffixed ST9-1.4-AC2a)"
    else
      bad "BL-1259 heading-tolerance: story-1-3 rows [$er_l3] story-1-4 rows [$er_l4]"
    fi
    # REFUSAL: a story with no heading, one with two, one with the heading and no AC under it: rc 2 and one line each.
    ER_R="$ER_W/refuse"; mkdir -p "$ER_R"
    printf -- '---\nid: S9-2.1\n---\n# Story\n\n- **AC1 (U).** no heading and no label\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n| ST9-2.1-AC1 | - | test | x.py::t |\n' > "$ER_R/story-2-1.md"
    printf -- '---\nid: S9-2.2\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (U).** one\n\n## More\n\n**Acceptance Criteria:**\n\n- **AC2 (U).** two\n' > "$ER_R/story-2-2.md"
    printf -- '---\nid: S9-2.3\n---\n# Story\n\n## Acceptance Criteria\n\nprose only\n' > "$ER_R/story-2-3.md"
    # DUPLICATE LABEL: AC1 twice under the section is refused naming AC1 alone; AC1a beside it is a distinct label (near miss).
    printf -- '---\nid: S9-2.4\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (U).** one\n- **AC1a (U).** suffixed\n- **AC1 (U).** one again\n' > "$ER_R/story-2-4.md"
    TW_STATE="$ER_R"
    se_twin era-refuse "$ER_W" "$ER_D/strategy-rows.sh" sr_main cli-era-refuse --sprint 9 --stories-dir "$ER_R" --rows
    er_ro="$TW_OUT"; er_rr=$TW_RC; TW_STATE=""
    if [ "$er_rr" -eq 2 ] \
       && grep -qxF "strategy-rows: $ER_R/story-2-1.md: no Acceptance Criteria section heading or bold label; add a '## Acceptance Criteria' heading or the bold label '**Acceptance Criteria:**' over the story's AC lines" <<<"$er_ro" \
       && grep -qxF "strategy-rows: $ER_R/story-2-2.md: 2 Acceptance Criteria sections; a story carries exactly one" <<<"$er_ro" \
       && grep -qxF "strategy-rows: $ER_R/story-2-3.md: no '- **AC<n>' line under its Acceptance Criteria section" <<<"$er_ro" \
       && grep -qxF "strategy-rows: $ER_R/story-2-4.md: AC label(s) AC1 appear more than once under its Acceptance Criteria section; each AC label names one strategy id, so a story carries each label once" <<<"$er_ro"; then
      ok "BL-1259 cli-era-refuse: --rows exits 2 listing the story with no heading, the one with two, the one with no AC under its heading, and the one repeating label AC1 (AC1a beside it not named)"
    else
      bad "BL-1259 cli-era-refuse: refusal world rc=$er_rr [$er_ro]"
    fi
    # PENDING BEFORE REFUSAL: the same world under --check-strategy, where story 2-1 (no marker) carries a filled Kind cell, reads PENDING rc 0
    # ahead of the section refusal (the strategy document need not be read); the --rows run above is its control (the same story is refused there).
    er_po="$(se_in "$PWD" "$ER_D/strategy-rows.sh" sr_main --sprint 9 --stories-dir "$ER_R" --check-strategy "$ER_W/pending-strategy.md")"; er_pr=$?
    if [ "$er_pr" -eq 0 ] && [ "$er_rr" -eq 2 ] && grep -qF 'strategy-rows: PENDING -- a Strategy Test IDs table already carries a filled Kind' <<<"$er_po"; then
      ok "BL-1259 pending-before-refuse: --check-strategy reads PENDING (rc 0) on a story with no marker and a filled Strategy Test IDs table, where --rows refuses it"
    else
      bad "BL-1259 pending-before-refuse: --check-strategy rc=$er_pr [$er_po]"
    fi
    # ERA-EQUIV: each CLI cell (bind written, --rows refused, --handoff FAIL on Kind unit, --handoff PASS on Kind test) answered as its in-process
    # twin did: stdout, stderr, status and the written files byte-identical; the FAIL and the PASS differ.
    er_tw="$(grep -E '^era-' "$WORK/tw.rows" | tr '\n' ' ')"
    if [ "$er_tw" = "era-bind 0 OK era-unit 1 OK era-test 0 OK era-refuse 2 OK " ] && ! cmp -s "$WORK/tw.era-unit.co" "$WORK/tw.era-test.co"; then
      ok "ERA-EQUIV: the CLI --bind, --rows refusal (2), --handoff FAIL (1) and --handoff PASS (0) match their in-process passes byte for byte, written files included"
    else
      bad "ERA-EQUIV: twin rows [$er_tw]"
    fi
    # --- BL-1298: a fenced line is never a heading, a label, an AC opener or a Strategy Test IDs heading or row ----------
    # story-3-1 carries a ``` fence after AC1 holding a line-initial '## Strategy Test IDs', a bare '# ' comment, a '- **AC9'
    # line and a table row with a FILLED Kind and Resolves-to (so a scanner reading it as a row reads the table filled: --bind
    # REFUSED, --check-strategy PENDING), then AC2 and AC3. NEAR MISS: story-3-2's UNFENCED '## Notes' still ends the section
    # (its AC2 mints nothing).
    FE_W="$ER_W/fence"; mkdir -p "$FE_W/stories" "$FE_W/pre" "$FE_W/strat" "$FE_W/s31" "$FE_W/open" || bad "BL-1298: FIXTURE BROKEN -- cannot make the fence world"
    printf -- '---\nid: S9-3.1\nstatus: draft\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (U).** one, with an example:\n\n```text\n## Strategy Test IDs\n# a bare shell comment\n- **AC9 (U).** a fenced example\n| ST9-3.1-AC9 | - | test | tests/x.py::t |\n```\n\n- **AC2 (U).** two\n- **AC3 (U).** three\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n' > "$FE_W/stories/story-3-1.md"
    printf -- '---\nid: S9-3.2\nstatus: draft\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (U).** one\n\n## Notes\n\n- **AC2 (U).** after an unfenced heading\n\n## Strategy Test IDs\n\n| Strategy id | Case | Kind | Resolves to |\n|---|---|---|---|\n' > "$FE_W/stories/story-3-2.md"
    # story-3-3 (fence-letter): AC1 letters (a)-(c) in its own prose and holds a fence whose lines open with (a) and (b); AC2
    # owns list items (a) and (b) and holds a fence whose line opens with (c); AC3 letters nothing and holds a fenced output
    # block "(a) 3 passed" / "(b) 0 failed". A fenced line is never read for lettering, as prose or as a list item.
    printf -- '---\nid: S9-3.3\nstatus: draft\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (U).** reds when (a) x, (b) y and (c) z\n  ```\n  (a) example\n  (b) example\n  ```\n- **AC2 (U).** two cells:\n  - (a) one\n  - (b) two\n  ```text\n  (c) example\n  ```\n- **AC3 (U).** the report prints its summary:\n  ```\n  (a) 3 passed\n  (b) 0 failed\n  ```\n\n## Strategy Test IDs\n' > "$FE_W/stories/story-3-3.md"
    cp "$FE_W/stories/story-3-1.md" "$FE_W/stories/story-3-2.md" "$FE_W/pre/"
    cp "$FE_W/stories/story-3-2.md" "$FE_W/strat/"
    cp "$FE_W/stories/story-3-1.md" "$FE_W/s31/"
    fe_ro="$(se_in "$PWD" "$ER_D/strategy-rows.sh" sr_main --sprint 9 --stories-dir "$FE_W/stories" --rows)"; fe_rr=$?
    fe_r12="$(grep -vF '| S9-3.3 |' <<<"$fe_ro")"
    fe_r33="$(grep -F '| S9-3.3 |' <<<"$fe_ro" | tr '\n' ' ')"
    if [ "$fe_rr" -eq 0 ] && [ "$fe_r33" = "| ST9-3.3-AC1 | a | S9-3.3 | | ST9-3.3-AC1 | b | S9-3.3 | | ST9-3.3-AC1 | c | S9-3.3 | | ST9-3.3-AC2 | a | S9-3.3 | | ST9-3.3-AC2 | b | S9-3.3 | | ST9-3.3-AC3 | - | S9-3.3 | " ]; then
      ok "BL-1298 fence-letter: a fenced line is never read for lettering (AC1 keeps its own prose a, b, c; AC2 its own items a, b; AC3, a fenced (a) 3 passed / (b) 0 failed under an unlettered sentence, is one row with Case -)"
    else
      bad "BL-1298 fence-letter: --rows rc=$fe_rr [$fe_r33]"
    fi
    if [ "$fe_rr" -eq 0 ] && [ "$fe_r12" = "$(printf '| ST9-3.1-AC1 | - | S9-3.1 |\n| ST9-3.1-AC2 | - | S9-3.1 |\n| ST9-3.1-AC3 | - | S9-3.1 |\n| ST9-3.2-AC1 | - | S9-3.2 |')" ]; then
      ok "BL-1298 fence-rows: --rows emits AC1, AC2 and AC3 across a fence holding '## ', a bare '# ' and '- **AC9', and no AC9"
    else
      bad "BL-1298 fence-rows: --rows rc=$fe_rr [$fe_ro]"
    fi
    if [ "$fe_rr" -eq 0 ] && grep -qxF '| ST9-3.2-AC1 | - | S9-3.2 |' <<<"$fe_ro" && ! grep -qF 'ST9-3.2-AC2' <<<"$fe_ro"; then
      ok "BL-1298 near-miss: an UNFENCED '## Notes' still ends the section (story 3-2 mints AC1, not the AC2 after it)"
    else
      bad "BL-1298 near-miss: --rows rc=$fe_rr [$fe_ro]"
    fi
    fe_bo="$(se_in "$PWD" "$ER_D/strategy-rows.sh" sr_main --sprint 9 --stories-dir "$FE_W/stories" --bind)"; fe_br=$?
    # Strip the real table: every line from the LAST '## Strategy Test IDs' on (the fenced one comes first and is kept).
    fe_pre() { awk 'NR == FNR { if ($0 == "## Strategy Test IDs") n = FNR; next } FNR < n' "$1" "$1"; }
    fe_tab="$(awk 'NR == FNR { if ($0 == "## Strategy Test IDs") n = FNR; next } FNR > n && /^\| ST9-/' "$FE_W/stories/story-3-1.md" "$FE_W/stories/story-3-1.md" | tr '\n' ' ')"
    if [ "$fe_br" -eq 0 ] && ! grep -qF 'REFUSED' <<<"$fe_bo" && [ "$(fe_pre "$FE_W/pre/story-3-1.md")" = "$(fe_pre "$FE_W/stories/story-3-1.md")" ] \
       && [ -n "$(fe_pre "$FE_W/stories/story-3-1.md")" ] && grep -qxF '| ST9-3.1-AC9 | - | test | tests/x.py::t |' "$FE_W/stories/story-3-1.md" \
       && [ "$fe_tab" = "| ST9-3.1-AC1 | - |  |  | | ST9-3.1-AC2 | - |  |  | | ST9-3.1-AC3 | - |  |  | " ]; then
      ok "BL-1298 fence-bind: --bind (rc 0, not REFUSED by the fenced filled row) writes AC1-AC3 into the real table and leaves every line before it, the fenced heading and row included, byte-identical"
    else
      bad "BL-1298 fence-bind: --bind rc=$fe_br table [$fe_tab] [$fe_bo]"
    fi
    printf -- '# Strategy\n\n| ST9-3.2-AC1 | - | S9-3.2 |\n\n```text\n| ST9-3.2-AC2 | - | S9-3.2 |\n```\n' > "$FE_W/strategy.md"
    fe_so="$(se_in "$PWD" "$ER_D/strategy-rows.sh" sr_main --sprint 9 --stories-dir "$FE_W/strat" --check-strategy "$FE_W/strategy.md")"; fe_sr=$?
    if [ "$fe_sr" -eq 0 ] && grep -qxF "strategy-rows: ok -- 1 mapping row(s) in $FE_W/strategy.md equal the derived rows" <<<"$fe_so"; then
      ok "BL-1298 fence-strategy: a fenced example mapping row does not make --check-strategy read DIFFERENT (the one unfenced row is read and equal)"
    else
      bad "BL-1298 fence-strategy: --check-strategy rc=$fe_sr [$fe_so]"
    fi
    # The filled-scan reads only unfenced rows: story-3-1 alone (its fenced row filled, its real table empty) is judged, not PENDING.
    printf -- '# Strategy\n\n| ST9-3.1-AC1 | - | S9-3.1 |\n| ST9-3.1-AC2 | - | S9-3.1 |\n| ST9-3.1-AC3 | - | S9-3.1 |\n' > "$FE_W/strategy-31.md"
    fe_qo="$(se_in "$PWD" "$ER_D/strategy-rows.sh" sr_main --sprint 9 --stories-dir "$FE_W/s31" --check-strategy "$FE_W/strategy-31.md")"; fe_qr=$?
    if [ "$fe_qr" -eq 0 ] && grep -qxF "strategy-rows: ok -- 3 mapping row(s) in $FE_W/strategy-31.md equal the derived rows" <<<"$fe_qo"; then
      ok "BL-1298 fence-filled: a fenced row with a filled Kind does not make --check-strategy read PENDING (story 3-1 alone reads ok, 3 rows)"
    else
      bad "BL-1298 fence-filled: --check-strategy rc=$fe_qr [$fe_qo]"
    fi
    # A fence still open at end of file is refused (exit 2, naming the line it opened on), never a story whose later ACs vanish.
    # Its closed twin is story-3-1 above (fence-rows: AC2 and AC3 after a closed fence are read).
    printf -- '---\nid: S9-4.1\nstatus: draft\n---\n# Story\n\n## Acceptance Criteria\n\n- **AC1 (U).** one\n\n```bash\necho x\n\n- **AC2 (U).** two\n- **AC3 (U).** three\n\n## Strategy Test IDs\n' > "$FE_W/open/story-4-1.md"
    fe_oo="$(se_in "$PWD" "$ER_D/strategy-rows.sh" sr_main --sprint 9 --stories-dir "$FE_W/open" --rows)"; fe_or=$?
    if [ "$fe_or" -eq 2 ] && grep -qxF "strategy-rows: $FE_W/open/story-4-1.md: a fence opened at line 11 is never closed" <<<"$fe_oo" && ! grep -qF '| ST9-' <<<"$fe_oo"; then
      ok "BL-1298 fence-open: a fence open to end of file is refused, exit 2, naming line 11, and no row is emitted"
    else
      bad "BL-1298 fence-open: --rows rc=$fe_or [$fe_oo]"
    fi
    # --- BL-1298 Kind arm: strategy-self-check.sh reads the Strategy Test IDs section, its era token and its rows unfenced ----
    # Each story is the stamped Kind-test story-1-1 (locked anchor seeded above) plus a tail. ok world: kf-1 carries a fenced
    # '| … | bogus | … |' row (K1, not a row); kf-3 is the NEAR MISS, an UNFENCED '## Notes' before a bogus row (still ends the
    # section); kf-4's only era token line is fenced (not stamped: SKIP pre-era though a bogus row follows). FAIL world: kf-2
    # carries a fenced '## Notes' and then a real row with Kind bogus (K2, still in the section); kf-5 opens a ``` fence above
    # '## Strategy Test IDs' and never closes it, then a bogus row (OPEN: refused naming the opener line, not the row).
    KF_W="$ER_W/kfence"; mkdir -p "$KF_W/ok" "$KF_W/fail" || bad "BL-1298 kind-fence: FIXTURE BROKEN -- cannot make the world"
    kf_bogus='| ST9-1.1-AC2 | b | bogus | z.py::t |'
    { cat "$ER_W/test/story-1-1.md"; printf '\n```text\n| ST9-1.1-AC9 | - | bogus | z.py::t |\n```\n'; } > "$KF_W/ok/story-kf-1.md"
    { cat "$ER_W/test/story-1-1.md"; printf '\n## Notes\n\n%s\n' "$kf_bogus"; } > "$KF_W/ok/story-kf-3.md"
    { awk '$0 == "ai-dlc-era: e4-forward-1" { next } { print } $0 == "## Strategy Test IDs" { print ""; print "```text"; print "ai-dlc-era: e4-forward-1"; print "```" }' "$ER_W/test/story-1-1.md"; printf '%s\n' "$kf_bogus"; } > "$KF_W/ok/story-kf-4.md"
    { cat "$ER_W/test/story-1-1.md"; printf '\n```text\n## Notes\n```\n\n%s\n' "$kf_bogus"; } > "$KF_W/fail/story-kf-2.md"
    { awk '$0 == "## Strategy Test IDs" { print "```text"; print "" } { print }' "$ER_W/test/story-1-1.md"; printf '%s\n' "$kf_bogus"; } > "$KF_W/fail/story-kf-5.md"
    kf_fo="$(grep -n '^```text$' "$KF_W/fail/story-kf-5.md" | cut -d: -f1)"
    kf_ok="$(se_in "$ER_W" "$ER_D/strategy-self-check.sh" ss_main --handoff --stories-dir "$KF_W/ok")"
    kf_fail="$(se_in "$ER_W" "$ER_D/strategy-self-check.sh" ss_main --handoff --stories-dir "$KF_W/fail")"
    if grep -qxF '  ok      kind-vocabulary (2 judged, 1 SKIP pre-era)' <<<"$kf_ok" && [ "$(grep -c '^```text$' "$KF_W/ok/story-kf-4.md")" = 1 ]; then
      ok "BL-1298 kind-fence-ok: a fenced bogus row is not a row, an UNFENCED '## Notes' still closes the section (near miss), and a fenced era token line stamps nothing (2 judged, 1 SKIP pre-era)"
    else
      bad "BL-1298 kind-fence-ok: [$(grep -e kind-vocabulary -e 'Kind "' <<<"$kf_ok" | tr '\n' ' ')]"
    fi
    if grep -qxF '  FAILED  kind-vocabulary' <<<"$kf_fail" && grep -qF 'story-kf-2.md: ST9-1.1-AC2 case b: Kind "bogus" is not one of test, predicate, deploy-time' <<<"$kf_fail"; then
      ok "BL-1298 kind-fence-fail: a fenced '## Notes' does not close the Strategy Test IDs section, so the real row with Kind bogus after it is refused"
    else
      bad "BL-1298 kind-fence-fail: [$(grep -e kind-vocabulary -e 'Kind "' <<<"$kf_fail" | tr '\n' ' ')]"
    fi
    if [ -n "$kf_fo" ] && grep -qxF "            story-kf-5.md: a fence opened at line $kf_fo is never closed" <<<"$kf_fail" && ! grep -qF 'story-kf-5.md: ST9-' <<<"$kf_fail"; then
      ok "BL-1298 kind-fence-open: a fence still open at the end of story-kf-5 FAILs kind-vocabulary naming its opener line ($kf_fo), not the row it hides"
    else
      bad "BL-1298 kind-fence-open: opener line [$kf_fo] [$(grep -e kind-vocabulary -e 'story-kf-5' <<<"$kf_fail" | tr '\n' ' ')]"
    fi
  fi
fi

# --- BL-1175 repair-round cross shard: briefed for the SERIAL lane round, never the parallel join --------------------
# gen-round-briefs.sh --round repair writes the part briefs and the parallel join.cmd; the cross shard's findings wait for
# the parallel join's PLAN-FILE, and the --plan-file run briefs cross as text for the lane round's fan-in remediator (no cross.md deliverable, no lane.cmd)
# (graph s323 stories-serial-repair-p1/p2). The plan is graph's real round-one shape at pass 2, so a hard-coded -p1 fails.
# The ALLOW twin is a lane round's own plan (no LANE-ARTIFACT line), which refuses with exit 3 and writes no brief.
if gsel rbriefs; then
  RB_D=""
  for cand in "$SE_WDIR/../../scripts" "$SE_WDIR/../../../scripts/ai-dlc"; do
    if [ -f "$cand/gen-round-briefs.sh" ]; then RB_D="$cand"; break; fi
  done
  if [ -z "$RB_D" ]; then
    echo "SKIP RBRIEFS: gen-round-briefs.sh is not in this tree; nothing was checked"
    fx_dist_layout "$DIR" && fx_skip_exit "$DIR"
  else
    ses_gate "$RB_D/gen-round-briefs.sh" grb_main
    echo "HERMETIC-CONSUMED core/scripts/gen-round-briefs.sh"
    # rb_in <cwd> <gen-round-briefs args...>: one in-process pass of grb_main; prints stdout and stderr merged, returns its status.
    # The cwd matters: a default-role run asks the sibling renderer about "$PWD".
    rb_in() { se_in "$1" "$RB_D/gen-round-briefs.sh" grb_main "${@:2}"; }
    RB_W="$WORK/world-rbriefs"; RB_SH="$RB_W/_bmad-output/planning-artifacts/s9/shards"; RB_S="$RB_SH/stories-repair-p2"
    mkdir -p "$RB_W/stories" "$RB_W/find" "$RB_S" "$RB_W/lane/shards/stories-serial-repair-p2" || bad "RBRIEFS: FIXTURE BROKEN -- cannot make the world"
    printf '1\tstory-1-1.md\n2\tstory-1-2.md\n3\tstory-2-1.md\n' > "$RB_W/map"
    printf 'stories-p2/1.md#F-1 (MAJOR)\n' > "$RB_W/find/1.txt"
    printf 'stories-p2/3.md#F-2 (MINOR)\n' > "$RB_W/find/3.txt"
    printf 'stories-p2/cross.md#F-1 (MAJOR)\n' > "$RB_W/find/cross.txt"
    # The default-role repair cells run with cwd = the world: gen-round-briefs.sh starts the sibling renderer with
    # --root "$PWD", which would otherwise read the runner's own .claude/settings.json, a file no inputs.decl can key.
    rb_args() { printf '%s\n' --round repair --axis files --sprint 9 --artifact stories --pass 2 --map "$RB_W/map" --subject-dir "$RB_W/stories" --findings-dir "$RB_W/find"; }
    TW_STATE="$RB_S $RB_W/par"
    se_twin rbriefs-par "$RB_W" "$RB_D/gen-round-briefs.sh" grb_main cli-rbriefs-par $(rb_args) --shard-dir "$RB_S" --out-dir "$RB_W/par"
    rb_out="$TW_OUT"; rb_rc=$TW_RC; TW_STATE=""
    rb_join="$(cat "$RB_W/par/join.cmd" 2>/dev/null)"
    if [ "$rb_rc" -eq 0 ] && [ "$rb_join" = "scripts/ai-dlc/wait-for-deliverable.sh --complete $RB_S/1.md $RB_S/3.md" ] && [ ! -e "$RB_W/par/cross.brief" ] \
       && grep -qF "cross: $RB_W/find/cross.txt is routed through $RB_S/.findings-partition (1 row(s) added, files -); after this join prints PLAN-FILE, run again with --plan-file $RB_S/.join-plan" <<< "$rb_out" \
       && [ "$(cat "$RB_S/.findings-partition")" = "$(printf '# findings-partition v1\nserial\tstories-p2/cross.md#F-1\t-')" ]; then
      ok "RBRIEFS: the parallel repair join.cmd names parts 1 and 3 and no cross deliverable; cross.txt becomes one serial route row (files -), the --plan-file run is named"
    else
      bad "RBRIEFS: parallel rc=$rb_rc join=[$rb_join] cross.brief=$([ -e "$RB_W/par/cross.brief" ] && echo present || echo absent) out=[$rb_out]"
    fi
    printf 'JOINED: %s (2 parts, 2 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: stories-serial --pass 2\nLANE-ARTIFACT-PATH: _bmad-output/planning-artifacts/s9\nLANE-EDGES: files, by edit set\nLANE: 1 files: a.md parts: 1.md\nLANE-COUNT: 1\nFANIN-COUNT: 1\nFANIN: CROSS: stories-p2/cross.md#F-1 files: - (lanes out)\n' "$RB_W/stories-repair-p2.md" > "$RB_S/.join-plan"
    rb_lout="$(rb_in "$RB_W" $(rb_args) --shard-dir "$RB_S" --out-dir "$RB_W/lane-out" --plan-file "$RB_S/.join-plan")"; rb_lrc=$?
    if [ "$rb_lrc" -eq 0 ] && grep -qxF 'stories-p2/cross.md#F-1 (MAJOR)' "$RB_W/lane-out/cross.brief" \
       && grep -qF 'one round of edits stale' "$RB_W/lane-out/cross.brief" && ! grep -qF 'two rounds of edits stale' "$RB_W/lane-out/cross.brief" \
       && ! grep -qE '^(Deliverable|shard):' "$RB_W/lane-out/cross.brief" && [ ! -e "$RB_W/lane-out/lane.cmd" ] \
       && grep -qF 'fan-in briefs of the round stories-serial --pass 2)' <<< "$rb_lout" && ! grep -qF 'lane join:' <<< "$rb_lout"; then
      ok "RBRIEFS: --plan-file on a plan whose one LANE: line carries no LANE-ITEM: briefs cross as fan-in text for the round stories-serial --pass 2: the token line, the one-round staleness note, no deliverable, no lane.cmd and no lane join line"
    else
      bad "RBRIEFS: lane rc=$rb_lrc brief=[$(head -n 3 "$RB_W/lane-out/cross.brief" 2>/dev/null | cut -c1-120 | tr '\n' ' ')] lane.cmd=$([ -e "$RB_W/lane-out/lane.cmd" ] && echo present || echo absent) out=[$rb_lout]"
    fi
    sed '/^FANIN: CROSS: /d' "$RB_S/.join-plan" > "$RB_W/plan-zero"
    { cat "$RB_S/.join-plan"; printf 'LANE-ITEM: 1 CROSS: cross.md#F-1 files: a.md\n'; } > "$RB_W/plan-two"
    # The twin of the lane cell above: the same cross item owned by a LANE-ITEM: line, so a lane round exists and is joined.
    { cat "$RB_W/plan-zero"; printf 'LANE-ITEM: 1 CROSS: cross.md#F-1 files: a.md\n'; } > "$RB_W/plan-item"
    rb_iout="$(rb_in "$RB_W" $(rb_args) --shard-dir "$RB_S" --out-dir "$RB_W/item-out" --plan-file "$RB_W/plan-item")"; rb_irc=$?
    if [ "$rb_irc" -eq 0 ] && grep -qxF 'stories-p2/cross.md#F-1 (MAJOR)' "$RB_W/item-out/cross.brief" \
       && grep -qF 'two rounds of edits stale' "$RB_W/item-out/cross.brief" && ! grep -qF 'one round of edits stale' "$RB_W/item-out/cross.brief" \
       && grep -qxF 'lane join: scripts/ai-dlc/round-run.sh join -- --sprint 9 --artifact stories-serial --pass 2 --artifact-path _bmad-output/planning-artifacts/s9 --since <ISO> --until <ISO>' <<< "$rb_iout"; then
      ok "RBRIEFS: --plan-file on a plan whose lane carries a LANE-ITEM: line prints the lane join of stories-serial --pass 2 and briefs cross with the two-rounds staleness note"
    else
      bad "RBRIEFS: lane-item plan rc=$rb_irc out=[$rb_iout] stale=[$(grep -oE '(one round|two rounds) of edits stale' "$RB_W/item-out/cross.brief" 2>/dev/null)]"
    fi
    TW_STATE="$RB_S $RB_W/zero-out"
    se_twin rbriefs-zero "$RB_W" "$RB_D/gen-round-briefs.sh" grb_main cli-rbriefs-zero $(rb_args) --shard-dir "$RB_S" --out-dir "$RB_W/zero-out" --plan-file "$RB_W/plan-zero"
    rb_z="$TW_OUT"; rb_zrc=$TW_RC; TW_STATE=""
    rb_t="$(rb_in "$RB_W" $(rb_args) --shard-dir "$RB_S" --out-dir "$RB_W/two-out" --plan-file "$RB_W/plan-two")"; rb_trc=$?
    if [ "$rb_zrc" -eq 3 ] && grep -qF 'stories-p2/cross.md#F-1 has 0 owner line(s)' <<< "$rb_z" && [ ! -e "$RB_W/zero-out/cross.brief" ] \
       && [ "$rb_trc" -eq 3 ] && grep -qF 'stories-p2/cross.md#F-1 has 2 owner line(s)' <<< "$rb_t" && [ ! -e "$RB_W/two-out/cross.brief" ]; then
      ok "RBRIEFS: a cross token with no CROSS item in the plan (the one-lane, no-fan-in shape) and one with two items (a route file plus a derived row) each refuse with exit 3 and write no note"
    else
      bad "RBRIEFS: owner check zero rc=$rb_zrc [$rb_z] two rc=$rb_trc [$rb_t]"
    fi
    # RBRIEFS-EQUIV: the two CLI cells (briefs written, a refusal) answered as their in-process passes did: stdout, stderr, status and every
    # written file byte-identical; the refusal (exit 3, nothing written) differs from the write (exit 0).
    rb_tw="$(grep -E '^rbriefs-(par|zero) ' "$WORK/tw.rows" | tr '\n' ' ')"
    if [ "$rb_tw" = "rbriefs-par 0 OK rbriefs-zero 3 OK " ] && ! cmp -s "$WORK/tw.rbriefs-par.co" "$WORK/tw.rbriefs-zero.co" && [ -s "$WORK/tw.rbriefs-par.co" ] && grep -q 'has 0 owner line' "$WORK/tw.rbriefs-zero.co" "$WORK/tw.rbriefs-zero.ce"; then
      ok "RBRIEFS-EQUIV: the CLI parallel repair run (briefs written) and the CLI cross-token refusal (exit 3) match their in-process passes byte for byte, stdout, stderr, status and written files"
    else
      bad "RBRIEFS-EQUIV: twin rows [$rb_tw]"
    fi
    printf 'JOINED: %s (1 parts, 1 writers)\nESCALATED-COUNT: 0\n' "$RB_W/stories-serial-repair-p2.md" > "$RB_W/lane/shards/stories-serial-repair-p2/.join-plan"
    rb_rout="$(rb_in "$RB_W" $(rb_args) --shard-dir "$RB_S" --out-dir "$RB_W/ref-out" --plan-file "$RB_W/lane/shards/stories-serial-repair-p2/.join-plan")"; rb_rrc=$?
    if [ "$rb_rrc" -eq 3 ] && [ ! -e "$RB_W/ref-out/cross.brief" ] && grep -qF "has no 'LANE-ARTIFACT: <name> --pass <M>' line" <<< "$rb_rout"; then
      ok "RBRIEFS: a lane round's own plan (no LANE-ARTIFACT line) refuses with exit 3 and writes no cross brief"
    else
      bad "RBRIEFS: lane-join plan rc=$rb_rrc cross.brief=$([ -e "$RB_W/ref-out/cross.brief" ] && echo present || echo absent) out=[$rb_rout]"
    fi
    # --round repair-single renders the ONE serial remediator's brief through render-brief.sh: it closes with --mark-repair,
    # and a SPEC.md subject with a .memlog.md beside it adds the render-before-mark clause. Twins: a subject with no SPEC
    # carries no render clause; the parallel part brief above names neither.
    mkdir -p "$RB_W/spec/feat" "$RB_W/pa" || bad "RBRIEFS-SINGLE: FIXTURE BROKEN -- cannot make the spec world"
    printf 'spec\n' > "$RB_W/spec/feat/SPEC.md"; printf -- '- (decision) d1\n' > "$RB_W/spec/feat/.memlog.md"
    printf 'requirements-p2/2.md#F-3 (MAJOR)\n' > "$RB_W/find/single.txt"
    rb_so="_bmad-output/planning-artifacts/s9/rounds"
    rb_g="$(rb_in "$RB_W" --round repair-single --sprint 9 --artifact requirements --pass 2 --deliverable "$RB_W/pa/requirements-repair-p2.md" --findings "$RB_W/find/single.txt" --subject "$RB_W/spec/feat/SPEC.md" --subject "$RB_W/pa/prd.md" --out-dir "$rb_so/single-out")"; rb_grc=$?
    rb_gn="$(rb_in "$RB_W" --round repair-single --sprint 9 --artifact prd --pass 2 --deliverable "$RB_W/pa/prd-repair-p2.md" --findings "$RB_W/find/single.txt" --subject "$RB_W/pa/prd.md" --out-dir "$rb_so/single-nospec")"; rb_gnrc=$?
    rb_gr="$(sed -n 's/^Brief: //p' <<< "$rb_g")"; rb_gb="$RB_W/$rb_gr"; rb_gnb="$RB_W/$(sed -n 's/^Brief: //p' <<< "$rb_gn")"
    rb_rcl="Render before you mark: a finding whose fix lies in \`$RB_W/spec/feat/SPEC.md\` is repaired by appending a \`(decision)\` entry to \`$RB_W/spec/feat/.memlog.md\`"
    if [ "$rb_grc" -eq 0 ] && [ -f "$rb_gb" ] && grep -qF -- "--mark-repair $RB_W/pa/requirements-repair-p2.md 2\` as your last act." "$rb_gb" \
       && ! grep -qF -- '--mark ' "$rb_gb" && grep -qF -- "$rb_rcl" "$rb_gb" && grep -qF -- '- (event) Render 2: re-derived from memlog through <last decision>' "$rb_gb" \
       && grep -qxF 'shard: none (serial-document)' "$rb_gb" \
       && [ "$rb_gnrc" -eq 0 ] && [ -f "$rb_gnb" ] && grep -qF -- "--mark-repair $RB_W/pa/prd-repair-p2.md 2\`" "$rb_gnb" && ! grep -qF 'Render before you mark' "$rb_gnb" \
       && [ -f "$RB_W/par/1.brief" ] && ! grep -qF -- '--mark-repair' "$RB_W/par/1.brief" && ! grep -qF 'Render before you mark' "$RB_W/par/1.brief"; then
      ok "RBRIEFS-SINGLE: the single remediator brief closes with --mark-repair and carries the render-before-mark clause for its SPEC subject; the no-SPEC brief carries no render clause and the part brief neither"
    else
      bad "RBRIEFS-SINGLE: spec rc=$rb_grc out=[$rb_g] nospec rc=$rb_gnrc out=[$rb_gn] brief=[$(tail -n 4 "$rb_gb" 2>/dev/null | cut -c1-160 | tr '\n' ' ')]"
    fi
    # The dispatch prompts: rb_cl <role> is the Rule 19(b) line, rb_blk <contract line or empty> <role> <brief> one block.
    rb_cl() { printf 'Your operating contract is `.claude/team-roles/%s.md`. Read it and follow it as your FIRST action before any other work, reading it with native Read in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`.' "$1"; }
    rb_blk() { [ -z "$1" ] || printf '%s\n' "$1"; printf 'role: %s\nBrief: %s\nRead that brief file whole and follow it.\n\n' "$2" "$3"; }
    # The world holds no rendered definition, so the single remediator's prompt carries the line; its whole output is the prompt.
    if [ "$rb_grc" -eq 0 ] && [ -f "$rb_gb" ] && [ "$rb_g" = "$(rb_blk "$(rb_cl remediator)" remediator "$rb_gr")" ]; then
      ok "RBRIEFS-PROMPT: repair-single prints one dispatch prompt: the role-contract line, role: remediator, Brief: <the file it wrote>, the read instruction"
    else
      bad "RBRIEFS-PROMPT: repair-single rc=$rb_grc printed [$rb_g]"
    fi
    # An --out-dir outside the guard's brief area: the parallel run above printed one reason line per brief and no prompt, exit 0.
    rb_np="no prompt for $RB_W/par/%s.brief: it is outside _bmad-output/planning-artifacts/, where the dispatch guard reads no brief; re-run from the project root with an --out-dir under _bmad-output/planning-artifacts/"
    if [ "$rb_rc" -eq 0 ] && [ "$(grep '^no prompt for ' <<< "$rb_out")" = "$(printf "$rb_np\n$rb_np" 1 3)" ] && ! grep -q '^Brief:' <<< "$rb_out"; then
      ok "RBRIEFS-PROMPT: briefs written outside _bmad-output/planning-artifacts/ print one reason line each naming the brief and the remedy, no prompt, exit 0"
    else
      bad "RBRIEFS-PROMPT: out-of-area run rc=$rb_rc out=[$rb_out]"
    fi
    # The same render clause defines a Render as a whole-file write with the Write tool and carries the repair of a false Render line.
    rb_rdef="A Render is one whole-file write of \`$RB_W/spec/feat/SPEC.md\` with the Write tool, by the writer that appends the Render line, made after walking every \`(decision)\` since the last true Render against the whole file; reading \`$RB_W/spec/feat/SPEC.md\` is allowed, a Render line whose writer made no Write of \`$RB_W/spec/feat/SPEC.md\` is a Hand-edit, a Bash write onto \`$RB_W/spec/feat/SPEC.md\` (redirect, \`cp\`, a script) is a Hand-edit, and when a finding, or a \`SPEC-RENDER: DEFERRED\` line, names a Render line, whether or not a \`(decision)\` follows it, you append \`- (event) Correction 2: line <n> \"<false Render line>\" was a Hand-edit\` to \`$RB_W/spec/feat/.memlog.md\` (\`<n>\` is the memlog's whole-file line number, frontmatter included), walk every \`(decision)\` since the last true Render, Write \`$RB_W/spec/feat/SPEC.md\` whole, and append \`- (event) Render 2-render: re-derived from memlog through <last decision>\`, a pass label not already in \`$RB_W/spec/feat/.memlog.md\`, all before your --mark-repair."
    if [ "$rb_grc" -eq 0 ] && [ -f "$rb_gb" ] && grep -qF -- "$rb_rdef" "$rb_gb"; then
      ok "RBRIEFS-RENDER-DEF: the single remediator brief defines a Render as one whole-file write of SPEC.md with the Write tool, counts a Bash write onto it as a Hand-edit, and carries the Correction path for a finding that names a Render line"
    else
      bad "RBRIEFS-RENDER-DEF: spec rc=$rb_grc brief=[$(grep -F 'A Render is one' "$rb_gb" 2>/dev/null | cut -c1-200)]"
    fi
    # The files-axis repair parts close with the part's --mark (step word = the shard dir's name without -repair-p<M>).
    # Read on part 3, not the first.
    rb_fmc="\`scripts/ai-dlc/wait-for-deliverable.sh --mark $RB_S/3.md stories remediator 3 findings=<n>\`"
    if grep -qF -- "$rb_fmc" "$RB_W/par/3.brief" 2>/dev/null && grep -qxF "shard: 3/3 story-2-1.md" "$RB_W/par/3.brief" \
       && grep -qF "Subject: ONE story file, $RB_W/stories/story-2-1.md." "$RB_W/par/3.brief"; then
      ok "RBRIEFS-D8: a files-axis repair part brief keeps its story subject and closes with --mark <shard dir>/3.md stories remediator 3"
    else
      bad "RBRIEFS-D8: files-axis part 3 brief lacks [$rb_fmc] or its shard/subject line: [$(tail -n 2 "$RB_W/par/3.brief" 2>/dev/null | cut -c1-200 | tr '\n' ' ')]"
    fi
    # --round repair --axis subject briefs the requirements subject's parts from the `.subject` record partition-subject.sh
    # --split wrote. Two worlds from the real producer: a sectioned prd beside a SPEC + memlog, and a SERIAL prd. The section
    # copy is .subject column 7, named by the stem's LOCAL ordinal, so global part 3 (## Beta) is prd/sections/2.md and a
    # path computed from the global ordinal is wrong. One CLI run per world; the --plan-file run, the D8 sections run and each
    # exit-3 refusal (one property apart from a run that writes briefs) in process.
    RB_PSU="$RB_D/partition-subject.sh"; RB_PDO="$RB_D/partition-document.sh"
    if [ ! -f "$RB_PSU" ] || [ ! -f "$RB_PDO" ]; then
      echo "SKIP RBRIEFS-SUBJ: partition-subject.sh or partition-document.sh is not in this tree; nothing was checked"
      fx_dist_layout "$DIR" && fx_skip_exit "$DIR"
    else
      rs_doc() { # <tag> sect|serial: a prd of four ## sections, or one with no section heading
        awk -v t="$1" -v k="$2" 'BEGIN {
          if (k == "sect") { print "# PRD"; print ""; print "preamble line"; print ""; n = split("Alpha Beta Gamma Delta", h, " ")
            for (s = 1; s <= n; s++) { print "## " h[s]; print ""; for (i = 1; i <= 15; i++) print t " " h[s] " line " i "."; print "" } }
          else { print "# PRD"; print ""; for (i = 1; i <= 30; i++) print t " plain line " i "." } }'
      }
      rs_world() { # <root> sect|serial <split dir>: base commit, then a changed SPEC and prd; <root>/map and the split
        mkdir -p "$1/_bmad-output/specs/s900/feat" "$1/_bmad-output/planning-artifacts/s900" || return 1
        printf '# SPEC\n\nbase spec\n' > "$1/_bmad-output/specs/s900/feat/SPEC.md"
        printf -- '- (decision) d1\n' > "$1/_bmad-output/specs/s900/feat/.memlog.md"
        rs_doc base "$2" > "$1/_bmad-output/planning-artifacts/prd.md"
        world_git init -q "$1" && world_commit "$1" base || return 1
        printf '# SPEC\n\nchanged spec\n' > "$1/_bmad-output/specs/s900/feat/SPEC.md"
        rs_doc new "$2" > "$1/_bmad-output/planning-artifacts/prd.md"
        ( cd "$1" && AI_DLC_PROJECT_ROOT="$1" AI_DLC_TRUNK=main bash "$RB_PSU" --map 900 > map \
          && AI_DLC_PROJECT_ROOT="$1" AI_DLC_TRUNK=main bash "$RB_PSU" --split 900 "$3" > /dev/null ) 2>/dev/null
      }
      RS1="$RB_W/subj-sect"; RS2="$RB_W/subj-serial"; RB_PR="_bmad-output/planning-artifacts"
      RD1="$RB_PR/s900/shards/requirements-repair-p1"; RD2="$RB_PR/s900/shards/requirements-party-repair"
      RO1="$RB_PR/s900/rounds/requirements-repair-p1"; RO2="$RB_PR/s900/rounds/requirements-party-repair"
      RPRD="$RB_PR/prd.md"; RSPEC="_bmad-output/specs/s900/feat"
      rs_w1=0; rs_world "$RS1" sect "$RD1" || rs_w1=$?
      rs_w2=0; rs_world "$RS2" serial "$RD2" || rs_w2=$?
      # The worlds must carry the discriminating shape: part 3 is prd's LOCAL section 2; the serial prd is one whole-file part.
      rs_s3="$(printf 'part\t3\tprd\t%s\t23\t40\t%s/prd/sections/2.md\t## Beta' "$RPRD" "$RD1")"
      rs_s2="$(printf 'part\t2\tprd\t%s\t1\t32\t-\t(whole file)' "$RPRD")"
      if [ "$rs_w1" -ne 0 ] || [ "$rs_w2" -ne 0 ] || ! grep -qxF "$rs_s3" "$RS1/$RD1/.subject" || [ ! -f "$RS1/$RD1/prd/sections/2.md" ] \
         || [ "$(grep -c '^part' "$RS1/$RD1/.subject")" != 5 ] || ! grep -qxF "$rs_s2" "$RS2/$RD2/.subject" || [ "$(grep -c . "$RS2/map")" != 2 ]; then
        bad "RBRIEFS-SUBJ: FIXTURE BROKEN -- partition-subject.sh did not write the two worlds (rc $rs_w1/$rs_w2; sect=[$(grep '^part' "$RS1/$RD1/.subject" 2>/dev/null | tr '\t\n' ' |')] serial=[$(grep '^part' "$RS2/$RD2/.subject" 2>/dev/null | tr '\t\n' ' |')])"
      else
        mkdir -p "$RS1/find" "$RS2/find" || bad "RBRIEFS-SUBJ: FIXTURE BROKEN -- cannot make the findings dirs"
        printf 'requirements-p1/1.md#F-1 (MAJOR)\n' > "$RS1/find/1.txt"
        printf 'requirements-p1/3.md#F-2 (MINOR)\n' > "$RS1/find/3.txt"
        printf 'requirements-p1/cross.md#F-9 (MAJOR)\n' > "$RS1/find/cross.txt"
        printf 'requirements-party/2.md#F-3 (MAJOR)\n' > "$RS2/find/2.txt"
        rs_args() { printf '%s\n' --round repair --axis subject --sprint 900 --artifact requirements --role-file "$RB_W/remediator.md" --map map --findings-dir find; }
        rs_o1="$(rb_in "$RS1" $(rs_args) --pass 1 --shard-dir "$RD1" --out-dir "$RO1")"; rs_rc1=$?
        rs_o2="$(rb_in "$RS2" $(rs_args) --pass party --shard-dir "$RD2" --out-dir "$RO2")"; rs_rc2=$?
        rs_in() { # <world root> <gen-round-briefs args...>: one in-process pass; prints the output, returns grb_main's rc
          ( rs_wr="$1"; shift; cd "$rs_wr" && fx_inproc "$RB_D/gen-round-briefs.sh" && . "$RB_D/gen-round-briefs.sh" && grb_main "$@" ) 2>&1
        }
        rs_none() { # <out dir>: 0 when it holds no brief and no join.cmd
          [ ! -e "$1/join.cmd" ] && ! ls "$1"/*.brief > /dev/null 2>&1
        }
        rs_b1="$RS1/$RO1/1.brief"; rs_b3="$RS1/$RO1/3.brief"
        rs_mc3="\`scripts/ai-dlc/wait-for-deliverable.sh --mark $RD1/3.md requirements remediator 3 findings=<n>\`"
        if [ "$rs_rc1" -eq 0 ] && grep -qxF "Deliverable: $RD1/3.md" "$rs_b3" && grep -qxF "shard: 3/5 prd ## Beta" "$rs_b3" && grep -qxF "role: remediator" "$rs_b3" \
           && grep -qF "Your part: lines 23-40 of $RPRD, split into your section file $RD1/prd/sections/2.md. Edit ONLY that section file, never $RPRD." "$rs_b3" \
           && grep -qF "A finding's document line L is line L-23+1 of your section file." "$rs_b3" \
           && grep -qF "cites $RD1/prd/sections/2.md by that full path; a \`derivation:\` fence names $RPRD, never the section file." "$rs_b3" \
           && ! grep -qF "$RD1/prd/sections/3.md" "$rs_b3" && grep -qxF 'requirements-p1/3.md#F-2 (MINOR)' "$rs_b3" && grep -qF -- "$rs_mc3" "$rs_b3"; then
          ok "RBRIEFS-SUBJ: a sectioned prd part (global 3) is briefed on its .subject column-7 copy prd/sections/2.md with the first-line offset L-23+1, its finding, and the --mark close"
        else
          bad "RBRIEFS-SUBJ: section part rc=$rs_rc1 out=[$rs_o1] brief=[$(head -n 8 "$rs_b3" 2>/dev/null | cut -c1-200 | tr '\n' '|')] tail=[$(tail -n 2 "$rs_b3" 2>/dev/null | cut -c1-200 | tr '\n' '|')]"
        fi
        rs_mc1="\`scripts/ai-dlc/wait-for-deliverable.sh --mark $RD1/1.md requirements remediator 1 findings=<n>\`"
        if [ "$rs_rc1" -eq 0 ] && grep -qxF "shard: 1/5 SPEC (whole file)" "$rs_b1" \
           && grep -qF "Render before you mark: a finding whose fix lies in \`$RSPEC/SPEC.md\` is repaired by appending a \`(decision)\` entry to \`$RSPEC/.memlog.md\`" "$rs_b1" \
           && grep -qF -- "- (event) Render 1: re-derived from memlog through <last decision>\` to \`$RSPEC/.memlog.md\`, both BEFORE your --mark; the lead dispatches no render agent" "$rs_b1" \
           && grep -qF "Every \`edit:\` line for a SPEC fix cites \`$RSPEC/.memlog.md\`." "$rs_b1" \
           && grep -qF "Append to \`.memlog.md\` with Edit and write \`SPEC.md\` with Write, never through Bash or a script." "$rs_b1" \
           && grep -qxF 'requirements-p1/1.md#F-1 (MAJOR)' "$rs_b1" && grep -qF -- "$rs_mc1" "$rs_b1" && ! grep -qF -- '--mark-repair' "$rs_b1"; then
          ok "RBRIEFS-SUBJ: the SPEC part is briefed whole with the render clause closing before --mark, the memlog edit-cite and Edit/Write rules, and the --mark close"
        else
          bad "RBRIEFS-SUBJ: SPEC part rc=$rs_rc1 brief=[$(sed -n '3,8p' "$rs_b1" 2>/dev/null | cut -c1-240 | tr '\n' '|')]"
        fi
        if [ "$rs_rc1" -eq 0 ] && [ "$(cd "$RS1/$RO1" && ls *.brief 2>/dev/null | tr '\n' ' ')" = "1.brief 3.brief " ] \
           && [ "$(cat "$RS1/$RO1/join.cmd" 2>/dev/null)" = "scripts/ai-dlc/wait-for-deliverable.sh --complete $RD1/1.md $RD1/3.md" ] \
           && grep -qF "cross: find/cross.txt is routed through $RD1/.findings-partition (1 row(s) added, files -)" <<< "$rs_o1"; then
          ok "RBRIEFS-SUBJ: of 5 parts only the 2 with findings are briefed (parts 2, 4, 5 get none); join.cmd is --complete over them with no header flag; cross.txt is routed, not refused"
        else
          bad "RBRIEFS-SUBJ: sectioned set rc=$rs_rc1 briefs=[$(cd "$RS1/$RO1" 2>/dev/null && ls *.brief 2>/dev/null | tr '\n' ' ')] join=[$(cat "$RS1/$RO1/join.cmd" 2>/dev/null)] out=[$rs_o1]"
        fi
        rs_b2="$RS2/$RO2/2.brief"
        if [ "$rs_rc2" -eq 0 ] && [ "$(cd "$RS2/$RO2" && ls *.brief 2>/dev/null | tr '\n' ' ')" = "2.brief " ] \
           && grep -qF "(sprint 900, subject axis, pass party)." "$rs_b2" && grep -qxF "shard: 2/2 prd (whole file)" "$rs_b2" \
           && grep -qF "Your part: the WHOLE file $RPRD, edited in place (a whole-file part: no section copy)." "$rs_b2" && ! grep -qF 'section file' "$rs_b2" \
           && grep -qF -- "\`scripts/ai-dlc/wait-for-deliverable.sh --mark $RD2/2.md requirements-party remediator 2 findings=<n>\`" "$rs_b2" \
           && [ "$(cat "$RS2/$RO2/join.cmd" 2>/dev/null)" = "scripts/ai-dlc/wait-for-deliverable.sh --complete $RD2/2.md" ]; then
          ok "RBRIEFS-SUBJ: a SERIAL prd under --pass party is one whole-file part edited in place, closing with --mark requirements-party; the SPEC part with no findings gets no brief"
        else
          bad "RBRIEFS-SUBJ: serial world rc=$rs_rc2 out=[$rs_o2] brief=[$(cut -c1-200 "$rs_b2" 2>/dev/null | tr '\n' '|')]"
        fi
        # The --plan-file second run on the subject axis writes the CROSS NOTE, as on the files and sections axes.
        printf 'JOINED: x (2 parts, 2 writers)\nESCALATED-COUNT: 0\nLANE-ARTIFACT: requirements-serial --pass 1\nLANE-ARTIFACT-PATH: %s/s900\nLANE-COUNT: 0\nFANIN-COUNT: 1\nFANIN: CROSS: requirements-p1/cross.md#F-9 files: - (lanes out)\n' "$RB_PR" > "$RS1/$RD1/.join-plan"
        rs_ol="$(rs_in "$RS1" $(rs_args) --pass 1 --shard-dir "$RD1" --out-dir "$RO1-lane" --plan-file "$RD1/.join-plan")"; rs_rcl=$?
        if [ "$rs_rcl" -eq 0 ] && grep -qxF 'requirements-p1/cross.md#F-9 (MAJOR)' "$RS1/$RO1-lane/cross.brief" \
           && grep -qF '(sprint 900, subject axis, pass 1)' "$RS1/$RO1-lane/cross.brief" && grep -qF 'one round of edits stale' "$RS1/$RO1-lane/cross.brief" \
           && ! grep -qE '^(Deliverable|shard):' "$RS1/$RO1-lane/cross.brief" && grep -qF 'wrote cross.brief (the CROSS NOTE for the lane and fan-in briefs of the round requirements-serial --pass 1)' <<< "$rs_ol"; then
          ok "RBRIEFS-SUBJ: the subject-axis --plan-file run writes cross.brief with the cross token, no deliverable or shard line"
        else
          bad "RBRIEFS-SUBJ: --plan-file rc=$rs_rcl out=[$rs_ol] brief=[$(head -n 3 "$RS1/$RO1-lane/cross.brief" 2>/dev/null | cut -c1-160 | tr '\n' '|')]"
        fi
        # Refusals, each one property apart from the sectioned first run above (which wrote briefs): exit 3, no brief, no join.cmd.
        mkdir -p "$RS1/$RB_PR/s900/shards/requirements-nosub-repair-p1" "$RS1/find-pad" || bad "RBRIEFS-SUBJ: FIXTURE BROKEN -- cannot make the refusal inputs"
        cp "$RS1/find/"*.txt "$RS1/find-pad/" && printf 'requirements-p1/3.md#F-5 (MINOR)\n' > "$RS1/find-pad/03.txt"
        cp -R "$RS1" "$RB_W/subj-nomem" && rm -f "$RB_W/subj-nomem/$RSPEC/.memlog.md"
        rs_r1="$(rs_in "$RS1" $(rs_args) --pass 1 --shard-dir "$RB_PR/s900/shards/requirements-nosub-repair-p1" --out-dir "$RO1-nosub")"; rs_rr1=$?
        rs_r2="$(rs_in "$RB_W/subj-nomem" $(rs_args) --pass 1 --shard-dir "$RD1" --out-dir "$RO1-nomem")"; rs_rr2=$?
        rs_r3="$(cd "$RS1" && fx_inproc "$RB_D/gen-round-briefs.sh" && . "$RB_D/gen-round-briefs.sh" && grb_main --round repair --axis subject --sprint 900 --artifact requirements --role-file "$RB_W/remediator.md" --map map --findings-dir find-pad --pass 1 --shard-dir "$RD1" --out-dir "$RO1-pad" 2>&1)"; rs_rr3=$?
        if [ "$rs_rr1" -eq 3 ] && grep -qF "no subject split record at $RB_PR/s900/shards/requirements-nosub-repair-p1/.subject" <<< "$rs_r1" && rs_none "$RS1/$RO1-nosub"; then
          ok "RBRIEFS-SUBJ: a shard dir with no .subject refuses with exit 3 and writes no brief and no join.cmd"
        else
          bad "RBRIEFS-SUBJ: no-.subject refusal rc=$rs_rr1 [$rs_r1]"
        fi
        if [ "$rs_rr2" -eq 3 ] && grep -qF "the SPEC part 1 ($RSPEC/SPEC.md) has no $RSPEC/.memlog.md beside it" <<< "$rs_r2" && rs_none "$RB_W/subj-nomem/$RO1-nomem"; then
          ok "RBRIEFS-SUBJ: a SPEC part with no .memlog.md beside SPEC.md refuses with exit 3 and writes no brief and no join.cmd"
        else
          bad "RBRIEFS-SUBJ: no-memlog refusal rc=$rs_rr2 [$rs_r2]"
        fi
        if [ "$rs_rr3" -eq 3 ] && grep -qF "holds 03.txt, named by no map ordinal" <<< "$rs_r3" && rs_none "$RS1/$RO1-pad"; then
          ok "RBRIEFS-SUBJ: a findings file 03.txt (a stray padding of ordinal 3, beside the accepted 3.txt and cross.txt) refuses with exit 3 and writes no brief and no join.cmd"
        else
          bad "RBRIEFS-SUBJ: stray-ordinal refusal rc=$rs_rr3 [$rs_r3]"
        fi
        # D8 sections axis: the part names its section file from partition-document.sh --split's sections/.manifest, the
        # offset from the manifest's first line, and closes with --mark. Refusals: no manifest; a map first line that differs.
        RDS="$RB_PR/s900/shards/prd-repair-p2"; RDSN="$RB_PR/s900/shards/prd-nomf-repair-p2"
        ( cd "$RS1" && bash "$RB_PDO" --map "$RPRD" > map-sec && bash "$RB_PDO" --split "$RPRD" "$RDS" > /dev/null ) 2>/dev/null; rs_pdrc=$?
        mkdir -p "$RS1/find-sec" "$RS1/$RDSN/sections" && printf 'prd-p2/3.md#F-4 (MAJOR)\n' > "$RS1/find-sec/3.txt"
        cp "$RS1/$RDS/sections/"*.md "$RS1/$RDSN/sections/" 2>/dev/null
        awk -F'\t' 'BEGIN { OFS = "\t" } $1 == "3" { $2 = $2 + 1 } { print }' "$RS1/map-sec" > "$RS1/map-shift"
        rs_sargs() { printf '%s\n' --round repair --axis sections --sprint 900 --artifact prd --pass 2 --doc "$RPRD" --findings-dir find-sec --role-file "$RB_W/remediator.md"; }
        if [ "$rs_pdrc" -ne 0 ] || ! grep -qxF "$(printf 'part\t3\t41\t58\t## Gamma')" "$RS1/$RDS/sections/.manifest" || [ ! -f "$RS1/$RDSN/sections/3.md" ]; then
          bad "RBRIEFS-D8: FIXTURE BROKEN -- partition-document.sh did not split the sectioned prd (rc $rs_pdrc)"
        else
          # Passed with a trailing slash: --shard-dir is normalised once at parse, so no path written carries `//`.
          rs_os="$(rs_in "$RS1" $(rs_sargs) --map map-sec --shard-dir "$RDS/" --out-dir "$RB_W/sec-rep")"; rs_rcs=$?
          rs_on="$(rs_in "$RS1" $(rs_sargs) --map map-sec --shard-dir "$RDSN" --out-dir "$RB_W/sec-nomf")"; rs_rcn=$?
          rs_om="$(rs_in "$RS1" $(rs_sargs) --map map-shift --shard-dir "$RDS" --out-dir "$RB_W/sec-shift")"; rs_rcm=$?
          if [ "$rs_rcs" -eq 0 ] && [ "$(cd "$RB_W/sec-rep" && ls *.brief 2>/dev/null | tr '\n' ' ')" = "3.brief " ] \
             && grep -qF "Your part: lines 41-58 of $RPRD, split into your section file $RDS/sections/3.md. Edit ONLY that section file, never $RPRD." "$RB_W/sec-rep/3.brief" \
             && grep -qF "A finding's document line L is line L-41+1 of your section file." "$RB_W/sec-rep/3.brief" && ! grep -qF 'REAL document' "$RB_W/sec-rep/3.brief" \
             && grep -qF -- "\`scripts/ai-dlc/wait-for-deliverable.sh --mark $RDS/3.md prd remediator 3 findings=<n>\`" "$RB_W/sec-rep/3.brief"; then
            ok "RBRIEFS-D8: a sections-axis repair part names its section file sections/3.md from the split's manifest, the offset L-41+1, and closes with --mark prd remediator 3; parts with no findings get no brief"
          else
            bad "RBRIEFS-D8: sections part rc=$rs_rcs out=[$rs_os] brief=[$(cut -c1-200 "$RB_W/sec-rep/3.brief" 2>/dev/null | tr '\n' '|')]"
          fi
          if [ "$rs_rcs" -eq 0 ] && [ "$(cat "$RB_W/sec-rep/join.cmd" 2>/dev/null)" = "scripts/ai-dlc/wait-for-deliverable.sh --complete $RDS/3.md" ] \
             && grep -qxF "Deliverable: $RDS/3.md" "$RB_W/sec-rep/3.brief" && grep -qF "$RDS/sections/3.md" "$RB_W/sec-rep/3.brief" \
             && ! grep -qF "$RDS//" "$RB_W/sec-rep/3.brief" "$RB_W/sec-rep/join.cmd"; then
            ok "RBRIEFS-SLASH: a --shard-dir passed as <dir>/ writes Deliverable, section file, --mark and join.cmd paths with no <dir>//"
          else
            bad "RBRIEFS-SLASH: trailing-slash shard dir rc=$rs_rcs join=[$(cat "$RB_W/sec-rep/join.cmd" 2>/dev/null)] doubled=[$(grep -hcF "$RDS//" "$RB_W/sec-rep/3.brief" 2>/dev/null)]"
          fi
          # Every repair part brief, on all three axes, tells its part to write early and grow (the beat's progress reader).
          rs_we="Write your part record EARLY and grow it as you work: its header first, then each entry as soon as that finding is applied;"
          if grep -qF "$rs_we" "$RB_W/par/3.brief" && grep -qF "$rs_we" "$RB_W/sec-rep/3.brief" && grep -qF "$rs_we" "$rs_b3"; then
            ok "RBRIEFS-EARLY: the files, sections and subject repair part briefs each carry the write-early sentence"
          else
            bad "RBRIEFS-EARLY: write-early sentence files=$(grep -cF "$rs_we" "$RB_W/par/3.brief" 2>/dev/null) sections=$(grep -cF "$rs_we" "$RB_W/sec-rep/3.brief" 2>/dev/null) subject=$(grep -cF "$rs_we" "$rs_b3" 2>/dev/null)"
          fi
          if [ "$rs_rcn" -eq 3 ] && grep -qF "no section split at $RDSN/sections/.manifest" <<< "$rs_on" && grep -qF 'partition-document.sh --split' <<< "$rs_on" && rs_none "$RB_W/sec-nomf"; then
            ok "RBRIEFS-D8: a sections split with no .manifest refuses with exit 3, names partition-document.sh --split, and writes no brief and no join.cmd"
          else
            bad "RBRIEFS-D8: no-manifest refusal rc=$rs_rcn [$rs_on]"
          fi
          if [ "$rs_rcm" -eq 3 ] && grep -qF "map ordinal 3 spans lines 42-58 but $RDS/sections/.manifest records 41-58" <<< "$rs_om" && rs_none "$RB_W/sec-shift"; then
            ok "RBRIEFS-D8: a map whose first line differs from the manifest's (42 against 41) refuses with exit 3 and writes no brief and no join.cmd"
          else
            bad "RBRIEFS-D8: first/last mismatch refusal rc=$rs_rcm [$rs_om]"
          fi
        fi
      fi
    fi
    # --round party writes a SHARDED party round's seat briefs: <seat>-<ordinal>.brief and <seat>-cross.brief, each with ONE
    # shard: line the dispatch guard parses, its Deliverable under party-mode/s<N>/, and the --mark line the join accepts;
    # members.tsv lists every cross member first; join.cmd is the --complete --since beat. One CLI run (2 seats x 3 ordinals),
    # then each rc-3 refusal one property apart from it, in process: over-size brief, --out-dir outside planning-artifacts/,
    # an ordinal gap. Each refusal writes no brief.
    RB_PO="_bmad-output/planning-artifacts/s9/rounds/party"
    printf 'cited-paths: 2 cited\nSUFFIX a.md docs/a.md\n' > "$RB_W/cited"; printf 'party focus\n' > "$RB_W/focus-p"
    rb_pargs() { printf '%s\n' --round party --axis files --sprint 9 --step architecture --subject-dir "$RB_W/stories" --cited-paths "$RB_W/cited" --since 1700000000; }
    rb_p="$(rb_in "$RB_W" $(rb_pargs) --seats "dev tea" --map "$RB_W/map" --focus "$RB_W/focus-p" --out-dir "$RB_PO")"; rb_prc=$?
    rb_pd="$RB_W/$RB_PO"; rb_pv="_bmad-output/party-mode/s9/architecture"
    # The guard's shard grammar (ai-dlc-dispatch-guard.sh, THE SHARD LINE): per brief, the count of key lines outside a fence
    # and the count that parse as <i>/<N> <key> (1 <= i <= N) or cross/<N> <key>; each brief must read `<file> 1 1 <value>`.
    rb_psh="$(awk '
      FNR == 1 { if (fn != "") print fn, keys, good, out; fn = FILENAME; sub(/.*\//, "", fn); keys = 0; good = 0; out = "-"; fence = 0 }
      /^[ \t]*(```|~~~)/ { fence = !fence; next }
      fence { next }
      { line = $0; sub(/^[ \t]*([-*][ \t]+)?/, "", line)
        if (match(tolower(line), /^[*_`]*shard[*_`]*:/)) line = "shard:" substr(line, RLENGTH + 1)
        if (line !~ /^[*_`]*shard[*_`]*:/) next
        keys++; sub(/^[*_`]*shard[*_`]*:[*_`]*[ \t]*/, "", line); sub(/[ \t]+$/, "", line); gsub(/[ \t]+/, " ", line)
        if (line ~ /^[0-9]+\/[0-9]+ [^ ]/) { split(line, w, /[\/ ]/); if (w[1] + 0 >= 1 && w[1] + 0 <= w[2] + 0) { good++; out = line } }
        else if (line ~ /^cross\/[0-9]+ [^ ]/) { good++; out = line } }
      END { if (fn != "") print fn, keys, good, out }' "$rb_pd"/*.brief 2>/dev/null)"
    rb_pshx="dev-1.brief 1 1 1/3 story-1-1.md
dev-2.brief 1 1 2/3 story-1-2.md
dev-3.brief 1 1 3/3 story-2-1.md
dev-cross.brief 1 1 cross/3 g1/1 1,2,3
tea-1.brief 1 1 1/3 story-1-1.md
tea-2.brief 1 1 2/3 story-1-2.md
tea-3.brief 1 1 3/3 story-2-1.md
tea-cross.brief 1 1 cross/3 g1/1 1,2,3"
    rb_pmx="$(printf 'dev\t%s/dev-cross.brief\t%s-dev-cross.md\ntea\t%s/tea-cross.brief\t%s-tea-cross.md\n' "$RB_PO" "$rb_pv" "$RB_PO" "$rb_pv"
      for s in dev tea; do for o in 1 2 3; do printf '%s\t%s/%s-%s.brief\t%s-%s-%s.md\n' "$s" "$RB_PO" "$s" "$o" "$rb_pv" "$s" "$o"; done; done)"
    rb_pjx="scripts/ai-dlc/wait-for-deliverable.sh --complete --since 1700000000 $rb_pv-dev-cross.md $rb_pv-tea-cross.md $rb_pv-dev-1.md $rb_pv-dev-2.md $rb_pv-dev-3.md $rb_pv-tea-1.md $rb_pv-tea-2.md $rb_pv-tea-3.md"
    if [ "$rb_prc" -eq 0 ] && [ "$rb_psh" = "$rb_pshx" ] && [ "$(cat "$rb_pd/members.tsv" 2>/dev/null)" = "$rb_pmx" ] && [ "$(cat "$rb_pd/join.cmd" 2>/dev/null)" = "$rb_pjx" ] \
       && grep -qxF "Deliverable: $rb_pv-tea-2.md" "$rb_pd/tea-2.brief" && grep -qxF "Deliverable: $rb_pv-dev-cross.md" "$rb_pd/dev-cross.brief" \
       && grep -qxF 'role: tea' "$rb_pd/tea-2.brief" && grep -qxF 'SUFFIX a.md docs/a.md' "$rb_pd/tea-2.brief" && grep -qxF 'party focus' "$rb_pd/dev-cross.brief" \
       && grep -qF -- "\`scripts/ai-dlc/wait-for-deliverable.sh --mark $rb_pv-tea-2.md architecture tea 2 findings=<n>\`" "$rb_pd/tea-2.brief" \
       && grep -qF -- "\`scripts/ai-dlc/wait-for-deliverable.sh --mark $rb_pv-dev-cross.md architecture dev cross findings=<n>\`" "$rb_pd/dev-cross.brief" \
       && [ "$(grep -c -- '--mark ' "$rb_pd/tea-2.brief")" -eq 1 ] && grep -qF 'opens a `##` heading whose first token is the finding' "$rb_pd/tea-2.brief" \
       && grep -qxF "Brief: $RB_PO/tea-cross.brief" <<< "$rb_p"; then
      ok "RBRIEFS-PARTY: 2 seats x 3 ordinals give 8 briefs, each with ONE shard: line the guard's grammar parses (i/3 and cross/3 g1/1 1,2,3), its party-mode Deliverable and one --mark the join accepts; members.tsv cross first; join.cmd --complete --since"
    else
      bad "RBRIEFS-PARTY: rc=$rb_prc shards=[$rb_psh] members=[$(head -n 2 "$rb_pd/members.tsv" 2>/dev/null | tr '\t\n' '  ')] join=[$(cat "$rb_pd/join.cmd" 2>/dev/null)] out=[$(printf '%s' "$rb_p" | head -n 3)]"
    fi
    # The seats have no rendered definition here, so every printed prompt opens with its own seat's role-contract line. The bound
    # twin is RBRIEFS-ROLE's current world below.
    rb_ppx="$(while IFS="$(printf '\t')" read -r r b _; do printf '%s\nrole: %s\nBrief: %s\n\n' "$(rb_cl "$r")" "$r" "$b"; done <<< "$rb_pmx")"
    if [ "$rb_prc" -eq 0 ] && [ "$(sed '1,/^dispatch prompts, one per member in members.tsv order:$/d' <<< "$rb_p")" = "$rb_ppx" ]; then
      ok "RBRIEFS-PARTY-PROMPT: a seat with no rendered definition gets the role-contract line above its role: and Brief: lines, 8 prompts in members.tsv order"
    else
      bad "RBRIEFS-PARTY-PROMPT: unbound seats printed [$rb_p]"
    fi
    awk 'BEGIN { for (i = 0; i < 1100; i++) print "focus line padding the brief past the guard limit" }' > "$RB_W/focus-big"
    printf '1\tstory-1-1.md\n3\tstory-2-1.md\n' > "$RB_W/map-gap"
    rb_pref() { # <out-dir> <map> <focus> -> the refusal's rc and text, in process
      ( cd "$RB_W" && fx_inproc "$RB_D/gen-round-briefs.sh" && . "$RB_D/gen-round-briefs.sh" && grb_main $(rb_pargs) --seats dev --map "$2" --focus "$3" --out-dir "$1" ) 2>&1
    }
    rb_ps="$(rb_pref "$RB_PO-size" "$RB_W/map" "$RB_W/focus-big")"; rb_psrc=$?
    rb_po="$(rb_pref "$RB_W/elsewhere/party" "$RB_W/map" "$RB_W/focus-p")"; rb_porc=$?
    rb_pg="$(rb_pref "$RB_PO-gap" "$RB_W/map-gap" "$RB_W/focus-p")"; rb_pgrc=$?
    if [ "$rb_psrc" -eq 3 ] && grep -qF 'bytes, over the 16384' <<< "$rb_ps" && [ ! -e "$RB_W/$RB_PO-size" ]; then
      ok "RBRIEFS-PARTY: a brief over 16384 bytes refuses with exit 3 and writes no brief"
    else
      bad "RBRIEFS-PARTY: over-size refusal rc=$rb_psrc [$rb_ps]"
    fi
    if [ "$rb_porc" -eq 3 ] && grep -qF 'is outside _bmad-output/planning-artifacts/' <<< "$rb_po" && [ ! -e "$RB_W/elsewhere" ]; then
      ok "RBRIEFS-PARTY: an --out-dir outside _bmad-output/planning-artifacts/ refuses with exit 3 and creates nothing"
    else
      bad "RBRIEFS-PARTY: out-dir refusal rc=$rb_porc [$rb_po]"
    fi
    if [ "$rb_pgrc" -eq 3 ] && grep -qF 'has an ordinal gap: 2 rows but no ordinal 2' <<< "$rb_pg" && [ ! -e "$RB_W/$RB_PO-gap" ]; then
      ok "RBRIEFS-PARTY: a map with an ordinal gap (1, 3) refuses with exit 3 and writes no brief"
    else
      bad "RBRIEFS-PARTY: ordinal-gap refusal rc=$rb_pgrc [$rb_pg]"
    fi
    # An elicitation brief carries the procedures file's provenance-block/elicitation region (the sub-skill's skill:, no
    # verdict:) and names that skill as the shard's method; the adversary-pass region would be refused by the merge.
    RB_PROC="$(locate skills/ai-dlc/steps/_gate-procedures.md)" || RB_PROC=""
    RB_ROLE="$(locate team-roles/adversary.md)" || RB_ROLE=""
    if [ -z "$RB_PROC" ] || [ -z "$RB_ROLE" ]; then
      bad "RBRIEFS: FIXTURE BROKEN -- _gate-procedures.md or adversary.md not found beside gen-round-briefs.sh (proc=[$RB_PROC] role=[$RB_ROLE])"
    else
      echo "HERMETIC-CONSUMED core/skills/ai-dlc/steps/_gate-procedures.md"
      echo "HERMETIC-CONSUMED core/team-roles/adversary.md"
      printf 'focus\n' > "$RB_W/focus"
      printf '2\tstory-1-2.md\n3\tstory-2-1.md\n' > "$RB_W/map-derived"
      # The skill file is looked up under the cwd, so this run's world seeds it. The absent twin is RBRIEFS-SUBJ-ELIC's world.
      rb_kf='.claude/skills/bmad-advanced-elicitation/SKILL.md'
      mkdir -p "$RB_W/${rb_kf%/*}" && printf '# elicitation\n' > "$RB_W/$rb_kf" || bad "RBRIEFS: FIXTURE BROKEN -- cannot seed $rb_kf"
      rb_e="$(rb_in "$RB_W" --round elicitation --axis files --sprint 9 --artifact stories --pass 1 --map "$RB_W/map-derived" --subject-dir "$RB_W/stories" --focus "$RB_W/focus" --role-file "$RB_ROLE" --procedures-file "$RB_PROC" --shard-dir "$RB_SH/stories-elicitation" --out-dir "$RB_W/elic-out")"; rb_erc=$?
      rb_m0='Method: Read `.claude/skills/bmad-advanced-elicitation/SKILL.md` whole (consecutive `offset`/`limit` chunks of at most 16 KB), treat `.claude/skills/bmad-advanced-elicitation/` as the skill root for the bare paths it names, and follow it, scoped to your part; it supplies the method.'
      rb_m="$rb_m0 Record findings and edit nothing."
      rb_mm="$rb_m That file was missing when this brief was written: if it does not exist when you Read it, write in your deliverable that the skill file \`$rb_kf\` is missing, record no findings, keep the provenance block below with zero counts (the join needs it; with that sentence in the deliverable it is not a forged block), close the deliverable as this brief says, and stop."
      rb_mw="gen-round-briefs: WARNING: $rb_kf is missing, so this elicitation round's members have no method to follow; install the bmad-advanced-elicitation skill before dispatching them"
      rb_sk="$(grep -c '^skill: bmad-advanced-elicitation ' "$RB_W/elic-out/2.brief" 2>/dev/null)" || rb_sk=0
      rb_xs="$(grep -c '^skill: bmad-advanced-elicitation ' "$RB_W/elic-out/cross.brief" 2>/dev/null)" || rb_xs=0
      rb_v="$(cat "$RB_W/elic-out/2.brief" "$RB_W/elic-out/cross.brief" 2>/dev/null | grep -c '^verdict:')" || rb_v=0
      if [ "$rb_erc" -eq 0 ] && [ "$rb_sk" -eq 1 ] && [ "$rb_xs" -eq 1 ] && [ "$rb_v" -eq 0 ] \
         && grep -qxF "$rb_m" "$RB_W/elic-out/2.brief" && grep -qxF "$rb_m" "$RB_W/elic-out/cross.brief" \
         && ! grep -qF 'Skill tool' "$RB_W/elic-out/2.brief" "$RB_W/elic-out/cross.brief" && ! grep -qF 'WARNING' <<< "$rb_e"; then
        ok "RBRIEFS: an elicitation round's part and cross briefs carry skill: bmad-advanced-elicitation once, no verdict: line, and a method line that Reads the skill's SKILL.md and never names the Skill tool; with that file present no warning is printed"
      else
        bad "RBRIEFS: elicitation rc=$rb_erc skill=$rb_sk cross-skill=$rb_xs verdict=$rb_v method=$(grep -cxF "$rb_m" "$RB_W/elic-out/2.brief" 2>/dev/null) out=[$rb_e]"
      fi
      # A DERIVED map (ordinals 2,3, not starting at 1): the one cross shard line is the POSITIONAL cover 1..K that the dispatch
      # guard's cover deny and Check 22 arm S4 read (rule-28 <ordinals>), never the map's own ordinals; the part briefs keep the
      # document ordinals. The predicate itself is not extracted from the guard here: that would add the guard to this fixture's
      # inputs and a read-set trace for one string compare; the guard and S4 bind it byte-identically and own that fixture.
      if grep -qxF 'shard: cross/2 g1/1 1, 2' "$RB_W/elic-out/cross.brief" 2>/dev/null \
         && grep -qxF 'shard: 2/2 story-1-2.md' "$RB_W/elic-out/2.brief" 2>/dev/null && grep -qxF 'shard: 3/2 story-2-1.md' "$RB_W/elic-out/3.brief" 2>/dev/null; then
        ok "RBRIEFS: a derived map (ordinals 2,3) briefs the cross shard as 'cross/2 g1/1 1, 2' (positional cover 1..K) and the parts as 2/2 and 3/2"
      else
        bad "RBRIEFS: derived-map shard lines cross=[$(grep -m1 '^shard:' "$RB_W/elic-out/cross.brief" 2>/dev/null)] 2=[$(grep -m1 '^shard:' "$RB_W/elic-out/2.brief" 2>/dev/null)] 3=[$(grep -m1 '^shard:' "$RB_W/elic-out/3.brief" 2>/dev/null)]"
      fi
      # --- WHOLE-STORY block: a later review pass on the files axis tells each PART shard how to decide that its story is
      # unchanged and then review it whole, naming the previous pass record verbatim: the --prior path whose basename is
      # *-adversarial-p<k>.md with the highest k below --pass. The cross brief, a pass with no pass record among its priors,
      # and a sections-axis part brief carry the prior records line and not that sentence.
      rb_ws='Your story is reviewed WHOLE, not only the repair, when it is unchanged since the previous pass.'
      rb_pl='Pass 2 reviews the REPAIR, not the document again. Read these prior records first:'
      rb_bq='`'
      rb_n1="read the previous pass record $rb_bq$RB_W/stories-adversarial-p1.md$rb_bq"
      rb_n2="read the previous pass record $rb_bq$RB_W/stories-adversarial-p2.md$rb_bq"
      printf '# stories adversarial pass 1\n' > "$RB_W/stories-adversarial-p1.md"
      printf '# stories adversarial pass 2\n' > "$RB_W/stories-adversarial-p2.md"
      printf '# stories repair pass 1\n' > "$RB_W/stories-repair-p1.md"
      rb_w="$(rb_in "$PWD" --round review --axis files --sprint 9 --artifact stories --pass 2 --map "$RB_W/map" --subject-dir "$RB_W/stories" --focus "$RB_W/focus" --role-file "$RB_ROLE" --prior "$RB_W/stories-adversarial-p1.md" --shard-dir "$RB_SH/stories-p2" --out-dir "$RB_W/whole-out")"; rb_wrc=$?
      rb_wn=0
      for rb_o in 1 2 3; do
        rb_c="$(grep -cF "$rb_ws" "$RB_W/whole-out/$rb_o.brief" 2>/dev/null)" || rb_c=0
        rb_wn=$((rb_wn + rb_c))
      done
      rb_wx="$(grep -cF "$rb_ws" "$RB_W/whole-out/cross.brief" 2>/dev/null)" || rb_wx=0
      rb_w1="$(grep -cF "$rb_n1" "$RB_W/whole-out/2.brief" 2>/dev/null)" || rb_w1=0
      if [ "$rb_wrc" -eq 0 ] && [ "$rb_wn" -eq 3 ] && [ "$rb_wx" -eq 0 ] && grep -qF "$rb_pl" "$RB_W/whole-out/cross.brief" 2>/dev/null \
         && [ "$rb_w1" -eq 1 ] && grep -qF '`shasum -a 256 <your story file>`' "$RB_W/whole-out/2.brief"; then
        ok "RBRIEFS: a files-axis pass 2 with --prior p1 briefs each of the 3 part shards with the whole-story procedure (the p1 prior path verbatim, shasum) and the cross shard with the prior records line only"
      else
        bad "RBRIEFS: whole-story files rc=$rb_wrc part-sentences=$rb_wn/3 cross-sentence=$rb_wx cross-prior=$(grep -cF "$rb_pl" "$RB_W/whole-out/cross.brief" 2>/dev/null) p1-named=$rb_w1 out=[$rb_w]"
      fi
      # One run, three properties: graph's artifact name (--artifact stories-adversarial), a gap (--pass 4 with no p3 among
      # the priors) and a decoy (p1 beside p2) -> the p2 prior path verbatim: the highest k below M, never literal M-1.
      rb_3="$(rb_in "$PWD" --round review --axis files --sprint 9 --artifact stories-adversarial --pass 4 --map "$RB_W/map" --subject-dir "$RB_W/stories" --focus "$RB_W/focus" --role-file "$RB_ROLE" --prior "$RB_W/stories-adversarial-p1.md" --prior "$RB_W/stories-adversarial-p2.md" --shard-dir "$RB_SH/stories-p4" --out-dir "$RB_W/whole3-out")"; rb_3rc=$?
      rb_3p2="$(grep -cF "$rb_n2" "$RB_W/whole3-out/1.brief" 2>/dev/null)" || rb_3p2=0
      rb_3p1="$(grep -cF "$rb_n1" "$RB_W/whole3-out/1.brief" 2>/dev/null)" || rb_3p1=0
      if [ "$rb_3rc" -eq 0 ] && [ "$rb_3p2" -eq 1 ] && [ "$rb_3p1" -eq 0 ]; then
        ok "RBRIEFS: --artifact stories-adversarial --pass 4 with p1 and p2 among the priors (no p3) names the p2 prior path verbatim, not p1"
      else
        bad "RBRIEFS: whole-story pass 4 gap rc=$rb_3rc p2-named=$rb_3p2 p1-named=$rb_3p1 out=[$rb_3]"
      fi
      # No pass record among the priors (a repair record only): the prior records line, no whole-story sentence.
      rb_z="$(rb_in "$PWD" --round review --axis files --sprint 9 --artifact stories --pass 2 --map "$RB_W/map" --subject-dir "$RB_W/stories" --focus "$RB_W/focus" --role-file "$RB_ROLE" --prior "$RB_W/stories-repair-p1.md" --shard-dir "$RB_SH/stories-none-p2" --out-dir "$RB_W/wholenone-out")"; rb_zrc=$?
      rb_zx="$(cat "$RB_W/wholenone-out/1.brief" "$RB_W/wholenone-out/2.brief" "$RB_W/wholenone-out/3.brief" 2>/dev/null | grep -cF "$rb_ws")" || rb_zx=0
      if [ "$rb_zrc" -eq 0 ] && [ "$rb_zx" -eq 0 ] && grep -qF "$rb_pl" "$RB_W/wholenone-out/1.brief" 2>/dev/null; then
        ok "RBRIEFS: a files-axis pass 2 whose only prior is a repair record briefs its part shards with the prior records line and no whole-story sentence"
      else
        bad "RBRIEFS: whole-story no pass record rc=$rb_zrc sentences=$rb_zx part-prior=$(grep -cF "$rb_pl" "$RB_W/wholenone-out/1.brief" 2>/dev/null) out=[$rb_z]"
      fi
      # The sections and subject axes check --map against the REAL full map, so both cells read the sectioned subject world RS1
      # that partition-subject.sh and partition-document.sh built above: the prd of four ## sections (map-sec) and the
      # five-part subject (map: SPEC whole, then prd's four sections). Nothing above edited its SPEC.md or prd.md.
      if [ ! -f "$RB_D/partition-subject.sh" ] || [ ! -f "$RB_D/partition-document.sh" ] || [ ! -f "$RB_D/merge-adversarial-shards.sh" ]; then
        echo "SKIP RBRIEFS-REVIEW: partition-subject.sh, partition-document.sh or merge-adversarial-shards.sh is not in this tree; nothing was checked"
        fx_dist_layout "$DIR" && fx_skip_exit "$DIR"
      elif [ "$(grep -c . "$RS1/map-sec" 2>/dev/null)" != 4 ] || [ "$(grep -c . "$RS1/map" 2>/dev/null)" != 5 ]; then
        bad "RBRIEFS-REVIEW: FIXTURE BROKEN -- the sectioned subject world holds no 4-row section map and 5-row subject map"
      else
        # The sections run takes a derived map, rows 2 and 4 of the real four-row one, so K (4) differs from its row count (2).
        sed -n '2p;4p' "$RS1/map-sec" > "$RS1/map-sec-der"
        rb_s="$(rb_in "$RS1" --round review --axis sections --sprint 900 --artifact prd --pass 2 --map map-sec-der --doc "$RPRD" --focus "$RB_W/focus" --role-file "$RB_ROLE" --prior "$RB_W/stories-adversarial-p1.md" --shard-dir "$RB_PR/s900/shards/prd-p2" --out-dir "$RB_W/whole-sec")"; rb_src=$?
        rb_sx="$(cat "$RB_W/whole-sec/2.brief" "$RB_W/whole-sec/4.brief" "$RB_W/whole-sec/cross.brief" 2>/dev/null | grep -cF "$rb_ws")" || rb_sx=0
        if [ "$rb_src" -eq 0 ] && [ "$rb_sx" -eq 0 ] && grep -qF "$rb_pl" "$RB_W/whole-sec/4.brief" 2>/dev/null; then
          ok "RBRIEFS: a sections-axis pass 2 with --prior briefs its part shard with the prior records line and no whole-story sentence"
        else
          bad "RBRIEFS: whole-story sections control rc=$rb_src sentences=$rb_sx part-prior=$(grep -cF "$rb_pl" "$RB_W/whole-sec/4.brief" 2>/dev/null) out=[$rb_s]"
        fi
        if [ "$(cd "$RB_W/whole-sec" 2>/dev/null && ls *.brief 2>/dev/null | tr '\n' ' ')" = "2.brief 4.brief cross.brief " ] \
           && grep -qxF 'shard: 2/4 ## Beta' "$RB_W/whole-sec/2.brief" && grep -qxF 'shard: 4/4 ## Delta' "$RB_W/whole-sec/4.brief" \
           && grep -qxF 'shard: cross/4 g1/1 1, 2, 3, 4' "$RB_W/whole-sec/cross.brief" \
           && grep -qF 'citing two or more of the map ordinals (1, 2, 3, 4).' "$RB_W/whole-sec/cross.brief"; then
          ok "RBRIEFS-SEC-DERIVED: a derived sections map (ordinals 2, 4) briefs those two parts and cross with K = 4, the full map's count: 2/4, 4/4 and cross/4 covering 1..4, any of which the cross brief may cite"
        else
          bad "RBRIEFS-SEC-DERIVED: rc=$rb_src shards=[$(cat "$RB_W/whole-sec/"*.brief 2>/dev/null | grep '^shard:' | tr '\n' '|')] cite=[$(grep -oE 'map ordinals \([0-9, ]*\)' "$RB_W/whole-sec/cross.brief" 2>/dev/null)]"
        fi
        # --mark KEY: every heading of this map opens with `## `, which bash reads as a comment in the closing command. The command
        # carries the shard's key alone; the shard: line keeps the heading.
        rb_mk="scripts/ai-dlc/wait-for-deliverable.sh --mark $RB_PR/s900/shards/prd-p2"
        if grep -qE '^shard: 4/[0-9]+ ## Delta$' "$RB_W/whole-sec/4.brief" && grep -qF "$rb_bq$rb_mk/4.md convergence adversary 4 findings=<n>$rb_bq" "$RB_W/whole-sec/4.brief" \
           && grep -qF "$rb_bq$rb_mk/cross.md convergence adversary cross findings=<n>$rb_bq" "$RB_W/whole-sec/cross.brief"; then
          ok "RBRIEFS-MARK: an adversary brief whose heading starts with '## ' closes with --mark <dir>/4.md convergence adversary 4 findings=<n>, and the cross brief with cross; the shard: line keeps the heading"
        else
          bad "RBRIEFS-MARK: part 4 shard=[$(grep -m1 '^shard:' "$RB_W/whole-sec/4.brief" 2>/dev/null)] mark=[$(grep -oE 'adversary [^`]*findings=<n>' "$RB_W/whole-sec/4.brief" 2>/dev/null)] cross mark=[$(grep -oE 'adversary [^`]*findings=<n>' "$RB_W/whole-sec/cross.brief" 2>/dev/null)]"
        fi
        # SUBJECT AXIS, one run per round kind. Elicitation is briefed from the full map; review pass 2 from a derived one, the
        # full map's own rows 3 and 5 under a comment line, so K and the cross cover (5) differ from its row count (2).
        rb_sub() { # <round> <pass> <map> <shard dir> <out dir>: one in-process pass in RS1
          rb_in "$RS1" --round "$1" --axis subject --sprint 900 --artifact requirements --pass "$2" --map "$3" --shard-dir "$4" --out-dir "$5" --focus "$RB_W/focus" --role-file "$RB_ROLE" --procedures-file "$RB_PROC"
        }
        { echo '# derived from requirements-p1'; sed -n '3p;5p' "$RS1/map"; } > "$RS1/map-der"
        rb_sr="$RB_PR/s900/rounds"; rb_ss="$RB_PR/s900/shards"
        rb_na="artifact: $RB_PR/s900/requirements-subject.md"
        rb_ns="$(cd "$RS1" && shasum -a 256 "$RSPEC/SPEC.md" "$RPRD" | awk '{ s = s (NR == 1 ? " SPEC@" : " prd@") $1 } END { print "artifact_sha:" s }')"
        # RS1 holds no skill file: the round is still written, exit 0, each brief says what to do, and stderr (kept apart from
        # stdout here, so not through rb_sub) carries the one warning. Two fx_inproc units, as se_in counts a pass.
        ( cd "$RS1" && fx_inproc "$RB_D/gen-round-briefs.sh" && . "$RB_D/gen-round-briefs.sh" && fx_inproc "$RB_D/gen-round-briefs.sh" \
          && grb_main --round elicitation --axis subject --sprint 900 --artifact requirements --pass elicitation --map map --shard-dir "$rb_ss/requirements-elicitation" --out-dir "$rb_sr/elic" --focus "$RB_W/focus" --role-file "$RB_ROLE" --procedures-file "$RB_PROC" ) > "$RB_W/elic.out" 2> "$RB_W/elic.err"; rb_serc=$?
        rb_se="$(cat "$RB_W/elic.out" "$RB_W/elic.err")"
        rb_ed="$RS1/$rb_sr/elic"; rb_nn=0
        for rb_o in 1 2 3 4 5 cross; do
          if grep -qxF "$rb_na" "$rb_ed/$rb_o.brief" 2>/dev/null && grep -qxF "$rb_ns" "$rb_ed/$rb_o.brief"; then rb_nn=$((rb_nn + 1)); fi
        done
        if [ "$rb_serc" -eq 0 ] && [ "$rb_nn" -eq 6 ] && [ "${#rb_ns}" -eq 152 ] \
           && grep -qxF 'shard: 1/5 SPEC (whole file)' "$rb_ed/1.brief" && grep -qF "Your part: the WHOLE file $RSPEC/SPEC.md, lines 1-3, part 1 of" "$rb_ed/1.brief" \
           && grep -qxF 'shard: 3/5 prd ## Beta' "$rb_ed/3.brief" && grep -qF "Your span: lines 23-40 of the REAL file $RPRD, part 3 of" "$rb_ed/3.brief" \
           && grep -qxF 'shard: cross/5 g1/1 1, 2, 3, 4, 5' "$rb_ed/cross.brief" \
           && grep -qF '`lead_role: requirements.md`' "$rb_ed/3.brief" && grep -qF '`lead_role: requirements.md`' "$rb_ed/cross.brief" \
           && [ "$(cat "$rb_ed/join.cmd")" = "scripts/ai-dlc/wait-for-deliverable.sh --complete --shard-header elicitation $rb_ss/requirements-elicitation/1.md $rb_ss/requirements-elicitation/2.md $rb_ss/requirements-elicitation/3.md $rb_ss/requirements-elicitation/4.md $rb_ss/requirements-elicitation/5.md $rb_ss/requirements-elicitation/cross.md" ]; then
          ok "RBRIEFS-SUBJ-ELIC: a subject elicitation round briefs the 5 parts and cross: shard lines 1/5 SPEC (whole file), 3/5 prd ## Beta and cross/5 g1/1 1..5, each part's real file and lines, the manifest and both stems' shas in all 6 briefs, lead_role: requirements.md, join flag elicitation"
        else
          bad "RBRIEFS-SUBJ-ELIC: rc=$rb_serc notarized=$rb_nn/6 want=[$rb_ns] lead_role=[$(grep -oE 'lead_role: [a-z.-]+' "$rb_ed/3.brief" 2>/dev/null | head -n 1)] shards=[$(cat "$rb_ed/1.brief" "$rb_ed/3.brief" "$rb_ed/cross.brief" 2>/dev/null | grep '^shard:' | tr '\n' '|')] join=[$(cat "$rb_ed/join.cmd" 2>/dev/null)] out=[$rb_se]"
        fi
        if [ "$rb_serc" -eq 0 ] && [ ! -e "$RS1/$rb_kf" ] && [ "$(cat "$RB_W/elic.err")" = "$rb_mw" ] \
           && grep -qxF "$rb_mm" "$rb_ed/3.brief" && grep -qxF "$rb_mm" "$rb_ed/cross.brief"; then
          ok "RBRIEFS-SKILL-ABSENT: with no SKILL.md the elicitation round exits 0 and writes its briefs, the part and cross method lines say to report the missing file and stop, and stderr is one warning naming the file and the remedy"
        else
          bad "RBRIEFS-SKILL-ABSENT: rc=$rb_serc stderr=[$(cat "$RB_W/elic.err" 2>/dev/null)] method=[$(grep -m1 '^Method:' "$rb_ed/3.brief" 2>/dev/null)]"
        fi
        rb_sd="$(rb_sub review 2 map-der "$rb_ss/requirements-p2" "$rb_sr/rev")"; rb_sdrc=$?
        rb_rd="$RS1/$rb_sr/rev"
        if [ "$rb_sdrc" -eq 0 ] && [ "$(cd "$rb_rd" && ls *.brief 2>/dev/null | tr '\n' ' ')" = "3.brief 5.brief cross.brief " ] \
           && grep -qxF 'shard: 3/5 prd ## Beta' "$rb_rd/3.brief" && grep -qxF 'shard: 5/5 prd ## Delta' "$rb_rd/5.brief" \
           && grep -qxF 'shard: cross/5 g1/1 1, 2, 3, 4, 5' "$rb_rd/cross.brief" && grep -qF 'citing two or more of the map ordinals (1, 2, 3, 4, 5).' "$rb_rd/cross.brief" \
           && grep -qxF "$(sed -n 2p "$RS1/map")" "$rb_rd/cross.brief" && grep -qxF "$rb_na" "$rb_rd/5.brief" && grep -qxF "$rb_ns" "$rb_rd/5.brief" \
           && [ "$(cat "$rb_rd/join.cmd")" = "scripts/ai-dlc/wait-for-deliverable.sh --complete --shard-header convergence $rb_ss/requirements-p2/3.md $rb_ss/requirements-p2/5.md $rb_ss/requirements-p2/cross.md" ]; then
          ok "RBRIEFS-SUBJ-REVIEW: a derived subject map (ordinals 3, 5) briefs those two parts and cross with K = 5, the full map's count: 3/5, 5/5 and cross/5 covering 1..5 with the full map's rows; join flag convergence"
        else
          bad "RBRIEFS-SUBJ-REVIEW: rc=$rb_sdrc shards=[$(cat "$rb_rd"/*.brief 2>/dev/null | grep '^shard:' | tr '\n' '|')] join=[$(cat "$rb_rd/join.cmd" 2>/dev/null)] out=[$rb_sd]"
        fi
        # Refusals, each one property apart from the review run above, which wrote briefs: nothing is written, not even --out-dir.
        # The foreign row is row 5 one line short, a row the full map does not print.
        awk -F'\t' 'BEGIN { OFS = "\t" } $1 == "5" { $4 = $4 - 1 } { print }' "$RS1/map-der" > "$RS1/map-foreign"
        rb_f1="$(rb_sub review 2 map-der "$rb_sr/rev/shards/requirements-p2" "$rb_sr/no-rounds")"; rb_f1rc=$?
        rb_f2="$(rb_sub review 2 map-der "$rb_ss/requirements-p3" "$rb_sr/no-name")"; rb_f2rc=$?
        rb_f3="$(rb_sub review 2 map-foreign "$rb_ss/requirements-p2" "$rb_sr/no-row")"; rb_f3rc=$?
        if [ "$rb_f1rc" -eq 2 ] && [ ! -e "$RS1/$rb_sr/no-rounds" ] && [ ! -e "$RS1/$rb_sr/rev/shards" ] \
           && grep -qF -- "--shard-dir '$rb_sr/rev/shards/requirements-p2' is not [<project root>/]_bmad-output/planning-artifacts/s900/shards/<name>" <<< "$rb_f1"; then
          ok "RBRIEFS-REFUSE-DIR: a --shard-dir under rounds/ refuses with exit 2 naming the shape, and writes nothing"
        else
          bad "RBRIEFS-REFUSE-DIR: rc=$rb_f1rc [$rb_f1]"
        fi
        if [ "$rb_f2rc" -eq 3 ] && [ ! -e "$RS1/$rb_sr/no-name" ] && grep -qF "is not named requirements-p2;" <<< "$rb_f2"; then
          ok "RBRIEFS-REFUSE-NAME: a subject review of pass 2 into requirements-p3 refuses with exit 3 naming requirements-p2, and writes nothing"
        else
          bad "RBRIEFS-REFUSE-NAME: rc=$rb_f2rc [$rb_f2]"
        fi
        if [ "$rb_f3rc" -eq 3 ] && [ ! -e "$RS1/$rb_sr/no-row" ] && grep -qF "row '$(tail -n 1 "$RS1/map-foreign")' is not a row of the full map partition-subject.sh --map prints" <<< "$rb_f3"; then
          ok "RBRIEFS-REFUSE-ROW: a --map whose second row is not in the full map refuses with exit 3 naming that row, and writes nothing"
        else
          bad "RBRIEFS-REFUSE-ROW: rc=$rb_f3rc [$rb_f3]"
        fi
      fi
    fi
    # BL-1187 ROLE LINE and the bound-definition omission. A part brief names its role on a `role: <r>` line and omits the
    # sentence telling the member to Read .claude/team-roles/<r>.md only when that definition is bound AND current: the sibling
    # renderer's `--check --role <r> --root "$PWD"` exits 0, so gen-round-briefs.sh runs with cwd = the world root. One consumer-
    # layout world is built once, its definitions rendered by the REAL renderer (never hand-written), and copied per variant;
    # each variant is one property apart from the current one and is run as a review round (adversary) and a repair round
    # (remediator). Scored `sent=<role-file sentence present> role=<role line present> deliv=<Deliverable: line> shard=<shard: line>`.
    RB_REND="$RB_D/render-agent-definitions.sh"
    RB_REM="$(locate team-roles/remediator.md)" || RB_REM=""
    if [ ! -f "$RB_REND" ]; then
      echo "SKIP RBRIEFS-ROLE: render-agent-definitions.sh is not beside gen-round-briefs.sh in this tree; nothing was checked"
      fx_dist_layout "$DIR" && fx_skip_exit "$DIR"
    elif [ -z "$RB_ROLE" ] || [ -z "$RB_REM" ]; then
      bad "RBRIEFS-ROLE: FIXTURE BROKEN -- adversary.md or remediator.md not found (adv=[$RB_ROLE] rem=[$RB_REM])"
    else
      RV_B="$WORK/world-rbrole"
      mkdir -p "$RV_B/.claude/team-roles" "$RV_B/.claude/agents" || bad "RBRIEFS-ROLE: FIXTURE BROKEN -- cannot make the world"
      cp "$RB_ROLE" "$RV_B/.claude/team-roles/adversary.md"; cp "$RB_REM" "$RV_B/.claude/team-roles/remediator.md"
      printf '%s\n' '{"aiDlcModels":{"opus":"claude-opus-5[1m]"},"aiDlcRoles":{"adversary":{"model":"opus","effort":"high"},"remediator":{"model":"opus","effort":"high"}}}' > "$RV_B/.claude/settings.json"
      ses_gate "$RB_REND" rad_main
      echo "HERMETIC-CONSUMED core/scripts/render-agent-definitions.sh"
      echo "HERMETIC-CONSUMED core/team-roles/adversary.md"
      echo "HERMETIC-CONSUMED core/team-roles/remediator.md"
      TW_STATE="$RV_B/.claude/agents"
      se_twin rbriefs-render "$RB_W" "$RB_REND" rad_main cli-rbriefs-render --root "$RV_B"; rv_wrc=$TW_RC; TW_STATE=""
      if [ "$(grep -E '^rbriefs-render ' "$WORK/tw.rows")" != "rbriefs-render 0 OK" ]; then
        bad "RBRIEFS-ROLE: the CLI --root render differs from its in-process pass: [$(grep -E '^rbriefs-render ' "$WORK/tw.rows")]"
      fi
      if [ "$rv_wrc" -eq 0 ] && [ -s "$RV_B/.claude/agents/adversary.md" ] && [ -s "$RV_B/.claude/agents/remediator.md" ]; then
        for rv in cur edit nodef drift focus; do cp -R "$RV_B" "$WORK/rv-$rv"; done
        # focus: the bound, current world whose lead-written focus text names ANOTHER role's file (dev.md)
        { cat "$RB_W/focus"; printf '\nSee .claude/team-roles/dev.md for the lead notes.\n'; } > "$WORK/focus-role"
        printf 'A clause added after the render.\n' >> "$WORK/rv-edit/.claude/team-roles/adversary.md"
        printf 'A clause added after the render.\n' >> "$WORK/rv-edit/.claude/team-roles/remediator.md"
        rm -f "$WORK/rv-nodef/.claude/agents/adversary.md" "$WORK/rv-nodef/.claude/agents/remediator.md"
        jq '.aiDlcRoles.adversary.effort = "low" | .aiDlcRoles.remediator.effort = "low"' "$RV_B/.claude/settings.json" > "$WORK/rv-drift/.claude/settings.json"
        # rv_score <variant> <round> -> the score of the variant's brief 1 for that round
        # Every variant is one in-process pass of grb_main (fixture-mutants.md clause 6), which asks the renderer in process too.
        # Called inside the caller's `cd <world>` subshell.
        rv_gen() { # <variant> <round> <gen-round-briefs args...>
          local v="$1" rd="$2"; shift 2
          case "$v" in
            *) fx_inproc "$RB_D/gen-round-briefs.sh" && . "$RB_D/gen-round-briefs.sh" && grb_main "$@" ;; # the pass asks the sibling renderer in process
          esac
        }
        rv_score() {
          local w="$WORK/rv-$1" r adv ro="_bmad-output/planning-artifacts/s9/rounds/$2" rv_foc="$RB_W/focus"
          local o="$w/$ro"
          [ "$1" != focus ] || rv_foc="$WORK/focus-role"
          if [ "$2" = review ]; then
            r=adversary
            ( cd "$w" && rv_gen "$1" "$2" --round review --axis files --sprint 9 --artifact stories --pass 1 --map "$RB_W/map" --subject-dir "$RB_W/stories" --focus "$rv_foc" --shard-dir "$w/_bmad-output/planning-artifacts/s9/shards/rev" --out-dir "$ro" > "$w/$2.stdout" 2>&1 )
          else
            r=remediator
            ( cd "$w" && rv_gen "$1" "$2" --round repair --axis files --sprint 9 --artifact stories --pass 2 --map "$RB_W/map" --subject-dir "$RB_W/stories" --findings-dir "$RB_W/find" --shard-dir "$w/_bmad-output/planning-artifacts/s9/shards/rep" --out-dir "$ro" > "$w/$2.stdout" 2>&1 )
          fi
          printf 'sent=%s role=%s deliv=%s shard=%s' "$(grep -cF ".claude/team-roles/$r.md (whole file" "$o/1.brief" 2>/dev/null)" "$(grep -cxF "role: $r" "$o/1.brief" 2>/dev/null)" \
            "$(grep -c '^Deliverable: ' "$o/1.brief" 2>/dev/null)" "$(grep -c '^shard: ' "$o/1.brief" 2>/dev/null)"
        }
        rv_ok="sent=0 role=1 deliv=1 shard=1"; rv_sent="sent=1 role=1 deliv=1 shard=1"
        for rv_rnd in review repair; do
          rv_c="$(rv_score cur "$rv_rnd")"; rv_e="$(rv_score edit "$rv_rnd")"; rv_n="$(rv_score nodef "$rv_rnd")"; rv_d="$(rv_score drift "$rv_rnd")"
          if [ "$rv_c" = "$rv_ok" ] && [ "$rv_e" = "$rv_sent" ] && [ "$rv_n" = "$rv_sent" ] && [ "$rv_d" = "$rv_sent" ]; then
            ok "RBRIEFS-ROLE: $rv_rnd round: a bound, current definition omits the role-file sentence (role: line, Deliverable: and shard: kept); the role file edited after the render, the definition absent, and frontmatter drift each keep it"
          else
            bad "RBRIEFS-ROLE: $rv_rnd round: current=[$rv_c] edited=[$rv_e] absent=[$rv_n] drift=[$rv_d]; expected [$rv_ok] then [$rv_sent] x3"
          fi
        done
        # The prompts those runs printed: a review round of 3 parts plus cross prints 4 blocks, each Brief: a file on disk; the bound,
        # current world carries no role-contract line and the world with no definition one per block. The repair round briefs parts 1 and 3.
        rv_pr() { sed '1,/^dispatch prompts, one per brief:$/d' "$WORK/rv-$1/$2.stdout"; }
        rv_px() { # <variant> <round> <contract line or empty> <role> <brief names...> -> the expected blocks, empty when a brief is missing
          local v="$1" rd="$2" cl="$3" r="$4" b; shift 4
          for b in "$@"; do b="_bmad-output/planning-artifacts/s9/rounds/$rd/$b.brief"; [ -f "$WORK/rv-$v/$b" ] || return 1; rb_blk "$cl" "$r" "$b"; done
        }
        rv_w1="$(rv_px cur review "" adversary 1 2 3 cross)" && rv_w2="$(rv_px nodef review "$(rb_cl adversary)" adversary 1 2 3 cross)" \
          && rv_w3="$(rv_px cur repair "" remediator 1 3)" && rv_w4="$(rv_px nodef repair "$(rb_cl remediator)" remediator 1 3)"; rv_wx=$?
        if [ "$rv_wx" -eq 0 ] && [ "$(rv_pr cur review)" = "$rv_w1" ] && [ "$(rv_pr nodef review)" = "$rv_w2" ] \
           && [ "$(rv_pr cur repair)" = "$rv_w3" ] && [ "$(rv_pr nodef repair)" = "$rv_w4" ]; then
          ok "RBRIEFS-PROMPT: a review round prints 4 prompts for its 4 briefs and a repair round 2 for its 2, each Brief: on disk; the role-contract line is printed only where the definition is absent"
        else
          bad "RBRIEFS-PROMPT: missing-brief=$rv_wx cur review=[$(rv_pr cur review)] nodef review=[$(rv_pr nodef review)] cur repair=[$(rv_pr cur repair)] nodef repair=[$(rv_pr nodef repair)]"
        fi
        # An oversize brief: the focus padded past 16384 bytes; every brief embeds it, so no prompt is printed and the exit stays 0. The
        # --out-dir is absolute and spelled with `//`: it is inside the brief area, so the reason is the size and never the area.
        rv_bo="$WORK/rv-cur//_bmad-output///planning-artifacts/s9/rounds/big"
        rv_bg="$(cd "$WORK/rv-cur" && rv_gen cur review --round review --axis files --sprint 9 --artifact stories --pass 1 --map "$RB_W/map" --subject-dir "$RB_W/stories" --focus "$RB_W/focus-big" --shard-dir "_bmad-output/planning-artifacts/s9/shards/rev" --out-dir "$rv_bo" 2>&1)"; rv_bgrc=$?
        rv_bx="$(for b in 1 2 3 cross; do printf 'no prompt for %s/%s.brief: it is %s bytes, over the 16384 the dispatch guard reads from a Brief: line; send the bytes of that file as the prompt\n' "$rv_bo" "$b" "$(wc -c < "$rv_bo/$b.brief" | tr -d ' ')"; done)"
        if [ "$rv_bgrc" -eq 0 ] && [ "$(grep '^no prompt for ' <<< "$rv_bg")" = "$rv_bx" ] && ! grep -q '^Brief:' <<< "$rv_bg"; then
          ok "RBRIEFS-PROMPT: a brief over 16384 bytes, its --out-dir absolute and spelled with //, prints one reason line with its real byte count and the bytes-as-prompt remedy, no prompt, exit 0"
        else
          bad "RBRIEFS-PROMPT: oversize review rc=$rv_bgrc lines=[$(grep '^no prompt for ' <<< "$rv_bg")] expected [$rv_bx]"
        fi
        # The party twin: a bound, current seat's prompt is the two lines and nothing else.
        rv_pp="$(cd "$WORK/rv-cur" && rv_gen cur party $(rb_pargs) --seats adversary --map "$RB_W/map" --focus "$RB_W/focus-p" --out-dir "$RB_PO" 2>&1)"; rv_pprc=$?
        rv_ppx="$(for b in cross 1 2 3; do printf 'role: adversary\nBrief: %s/adversary-%s.brief\n\n' "$RB_PO" "$b"; done)"
        if [ "$rv_pprc" -eq 0 ] && [ "$(sed '1,/^dispatch prompts, one per member in members.tsv order:$/d' <<< "$rv_pp")" = "$rv_ppx" ]; then
          ok "RBRIEFS-PARTY-PROMPT: a seat whose rendered definition is current gets role: and Brief: only"
        else
          bad "RBRIEFS-PARTY-PROMPT: bound seat rc=$rv_pprc printed [$rv_pp]"
        fi
        # a brief whose embedded focus names a team-roles/ path keeps its own sentence (first in the prompt), and still names its role
        rv_f="$(rv_score focus review)"
        if [ "$rv_f" = "$rv_sent" ]; then
          ok "RBRIEFS-ROLE: review round: a bound, current world whose focus text names .claude/team-roles/dev.md keeps the role-file sentence and the role: line"
        else
          bad "RBRIEFS-ROLE: review round: focus naming a role file gave [$rv_f]; expected [$rv_sent]"
        fi
      else
        bad "RBRIEFS-ROLE: FIXTURE BROKEN -- the renderer did not write both definitions (rc=$rv_wrc)"
      fi
    fi
  fi
fi

# INPROC: every subject call the cells above made through he-inproc.sh was answered in process. A subject file the
# runner had to hand to the real bash (no source guard) is logged; only the EQUIV arm's CLI rows run bash by design,
# and they do not pass through the runner. Positive conjunct: the log exists, so an unset variable cannot pass.
if [ -f "$UT_FALLBACK_LOG" ] && [ ! -s "$UT_FALLBACK_LOG" ]; then
  ok "INPROC: every validator, record-only-diff.sh and sprint-status.sh call the cells made was answered in process"
else
  bad "INPROC: subject calls ran as processes: $(sort "$UT_FALLBACK_LOG" 2>/dev/null | uniq -c | tr '\n' ' ')"
fi

echo
report_end story-evidence-scaffold
