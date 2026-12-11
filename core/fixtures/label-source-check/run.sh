#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# label-source-check -- assert which backlog lines label-source-check.sh reads as held/deferred/operator labels.
#
# Usage: run.sh
# Exit:  0 = every assertion holds, 1 = the check regressed, 2 = fixture broken.
#
# CELLS, each an offender and a near-miss in one world:
#   MIDLINE   a `**Status:**` after other text on its line is the item's Status; its text starts at `**Status:**`.
#   BODY      an operator line of the item labels it and its locators resolve; a `**Filed:**` operator directive and
#             a plain `deferred` line do not label it; a line carrying `operator source:` is kept.
#   SUBHEAD   a deeper heading with no CO- token stays inside its item; a `### [CO-Y]` heading starts a new item.
#   NOCHANGE  a world with Status-line labels and a snapshot row prints its whole output literally.
#   SNAPOL    every snapshot row the selector selects (`operator-directive`, `operator labelled`, `operator labeled`) is
#             counted labelled; a line the selector does not select is no row.
#   SRGRAMMAR the DECISION header is a forbidden standing-rulings match: `grammar` finds its anchor, and `check`
#             refuses a row matching it but not a row whose match only starts with it.
#   SREXPIRY  `lookup` finds a sourced active row only while its `expires: S<n>` is the current sprint or later: an
#             unexpired row is found, an expired row and a row with no `expires:` are not.
set -uo pipefail
# Clear every inherited AI_DLC_* tunable and CLAUDE_PROJECT_DIR so a bare run judges the code, not the caller environment.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR

HERE="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE BROKEN: cannot source lib/mutant.sh" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# Both layouts: core/scripts in the distribution, scripts/ai-dlc in a consumer. Never by hop count from another resolver.
if [ -f "$HERE/../../scripts/label-source-check.sh" ]; then
  L="$HERE/../../scripts/label-source-check.sh"
elif [ -f "$HERE/../../../scripts/ai-dlc/label-source-check.sh" ]; then
  L="$HERE/../../../scripts/ai-dlc/label-source-check.sh"
else
  echo "SKIP: label-source-check.sh is absent in both layouts"; fx_skip_exit "$HERE"
fi
L="$(cd "$(dirname "$L")" && pwd)/label-source-check.sh"
echo "HERMETIC-CONSUMED $L"

# IN PROCESS (BL-878). The subject is loaded once (inproc_load: its column-0 guard returns after defining lsc_main) and
# asked through inproc_run. The one command-line run is the cli cell (cells.decl), compared byte for byte with the
# in-process call on the same world. A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: a subject with neither its
# `lsc_main() {` line nor the column-0 source guard predates the wrap and reads SKIP through fx_skip_exit (exit 0 on a
# consumer, FIXTURE BROKEN in the distribution); exactly one half FAILs; an unreadable one is FIXTURE ERROR.
grep -q '^lsc_main() {$' "$L"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$L"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then
  echo "FIXTURE ERROR: cannot read $L (grep exit $_wd/$_wg), so the in-process wrap cannot be judged; nothing was asserted" >&2; exit 2
fi
case "$_wd$_wg" in
  00) ;;
  11) echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  01) echo "  FAIL $L defines \`lsc_main() {\` but carries no column-0 source guard -- a respelled subject"; echo "label-source-check: FAIL (1 assertion(s))"; exit 1 ;;
  *) echo "  FAIL $L carries the column-0 source guard but no \`lsc_main() {\` line -- a respelled subject this fixture cannot drive"; echo "label-source-check: FAIL (1 assertion(s))"; exit 1 ;;
esac
# standing-rulings.sh, the second subject, beside $L in both layouts: the same wrap gate on `srul_main() {`.
SR="$(dirname "$L")/standing-rulings.sh"
[ -f "$SR" ] || { echo "FIXTURE ERROR: standing-rulings.sh is not beside $L" >&2; exit 2; }
grep -q '^srul_main() {$' "$SR"; _wd=$?
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SR"; _wg=$?
if [ "$_wd" -gt 1 ] || [ "$_wg" -gt 1 ]; then
  echo "FIXTURE ERROR: cannot read $SR (grep exit $_wd/$_wg), so the in-process wrap cannot be judged; nothing was asserted" >&2; exit 2
fi
case "$_wd$_wg" in
  00) ;;
  11) echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  01) echo "  FAIL $SR defines \`srul_main() {\` but carries no column-0 source guard -- a respelled subject"; echo "label-source-check: FAIL (1 assertion(s))"; exit 1 ;;
  *) echo "  FAIL $SR carries the column-0 source guard but no \`srul_main() {\` line -- a respelled subject this fixture cannot drive"; echo "label-source-check: FAIL (1 assertion(s))"; exit 1 ;;
esac
inproc_load "$L" || { echo "FIXTURE BROKEN: sourcing $L defined nothing" >&2; exit 2; }

WORK="$(mktemp -d)" || exit 2
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

# One history file serves every world: line 3 carries the quote, line 4 does not.
mkhist() { # <world>
  mkdir -p "$1/_bmad-output/planning-artifacts" || exit 2
  printf '%s\n' '# Operator answers history' '' 'keep the widget frozen until s9 -- operator' 'an unrelated reply' \
    > "$1/_bmad-output/operator-answers-history.md" || exit 2
}

# WORLD A: the new sites. The discriminating members are not first.
A="$WORK/a"; mkhist "$A"
cat > "$A/_bmad-output/planning-artifacts/carry-over-backlog.md" <<'EOF'
# Carry-over backlog

## [CO-M2] filing provenance carries deferred, Status does not
**Filed:** deferred-unfiled **Status:** OPEN

## [CO-M1] mid-line Status labelled
**Filed:** s1 **Status:** DEFERRED until s9

## [CO-P5] filing provenance before a mid-line Status names an operator directive
**Filed:** s3, operator directive after a live trip **Status:** OPEN

## [CO-P4] operator label before a mid-line Status
**Filed:** s3, operator labelled for s9 **Status:** OPEN

## [CO-B1] operator line with no source
**Status:** OPEN
Kept operator-held per the s4 review.

## [CO-B2] operator line with a resolving source
**Status:** OPEN
operator-held: operator-answers-history.md:3 "keep the widget frozen until s9"

## [CO-B3] filing provenance names an operator directive
**Status:** OPEN
**Filed:** s3, operator directive after a live trip

## [CO-B6] filing line carrying an operator hold
**Status:** OPEN
**Filed:** s3, operator-held until s9

## [CO-B4] deferred with no operator
**Status:** OPEN
deferred to s5

## [CO-B5] operator line whose recorded source does not resolve
**Status:** OPEN
operator-held; operator source: operator-answers-history.md:4 "keep the widget frozen until s9"

## [CO-B7] no Status line
Operator deferred to s6.

## [CO-X] parent item
**Status:** OPEN

### Plain sub-heading
held by operator until s7

### [CO-Y] child item
**Status:** DEFERRED
EOF

lsc_run() { # <world> <args...> -> lsc_main's stdout and stderr
  local w="$1"; shift
  AI_DLC_PROJECT_ROOT="$w" inproc_run "$L" lsc_main --backlog "$w/_bmad-output/planning-artifacts/carry-over-backlog.md" \
    --snapshot "$w/_bmad-output/pipeline-snapshot.md" --history-dir "$w/_bmad-output" "$@" 2>&1
}

echo "label-source-check:"
OA="$(lsc_run "$A" --all -v)"
has() { grep -qxF -- "$1" <<<"$OA"; }
row() { grep -E "^  (backed|stale|unbacked) +$1( |\$)" <<<"$OA"; }

if has "LABEL-SOURCE: checked=13 labelled=9 backed=1 stale=1 unbacked=7 unlabelled=4 notfound=0"; then
  ok "world A summary: 13 items, 9 labelled (1 backed, 1 stale, 7 unbacked), 4 unlabelled"
else
  bad "world A summary differs: $(head -1 <<<"$OA")"
fi
# MIDLINE
has "  unbacked  CO-M1  (no operator locator on the Status line or an operator line)" \
  && ok "MIDLINE: \`**Filed:** s1 **Status:** DEFERRED until s9\` is a labelled Status, unbacked" \
  || bad "MIDLINE: CO-M1 is not reported unbacked: [$(row CO-M1)]"
[ -z "$(row CO-M2)" ] && has "  unbacked  CO-M1  (no operator locator on the Status line or an operator line)" \
  && ok "MIDLINE near-miss: \`**Filed:** deferred-unfiled **Status:** OPEN\` reads its Status from \`**Status:**\` on, unlabelled" \
  || bad "MIDLINE near-miss: CO-M2 is reported: [$(row CO-M2)]"
has "  unbacked  CO-P4  (no operator locator on the Status line or an operator line)" \
  && ok "MIDLINE: \`operator labelled\` (no held, hold or deferred word) BEFORE a mid-line \`**Status:** OPEN\` labels the item, unbacked" \
  || bad "MIDLINE: CO-P4 is not reported unbacked: [$(row CO-P4)]"
[ -z "$(row CO-P5)" ] && has "  unbacked  CO-P4  (no operator locator on the Status line or an operator line)" \
  && ok "MIDLINE near-miss: a \`**Filed:**\` operator directive before a mid-line \`**Status:** OPEN\` does not label" \
  || bad "MIDLINE near-miss: CO-P5 is reported: [$(row CO-P5)]"
# BODY
has "  unbacked  CO-B1  (no operator locator on the Status line or an operator line)" \
  && ok "BODY: an operator-held line under an unlabelled Status labels the item, unbacked" \
  || bad "BODY: CO-B1 is not reported unbacked: [$(row CO-B1)]"
has "  backed    CO-B2" \
  && ok "BODY: the operator line's own locator and quote resolve, backed" \
  || bad "BODY: CO-B2 is not reported backed: [$(row CO-B2)]"
[ -z "$(row CO-B3)" ] && has "  unbacked  CO-B6  (no operator locator on the Status line or an operator line)" \
  && ok "BODY near-miss: a \`**Filed:**\` operator directive does not label; a \`**Filed:**\` operator-held line does (CO-B6 unbacked)" \
  || bad "BODY near-miss: CO-B3 [$(row CO-B3)] / CO-B6 [$(row CO-B6)]"
[ -z "$(row CO-B4)" ] && has "  backed    CO-B2" \
  && ok "BODY near-miss: \`deferred to s5\` with no operator is no label" \
  || bad "BODY near-miss: CO-B4 is reported: [$(row CO-B4)]"
has "  stale     CO-B5  (does not resolve: operator-answers-history.md:4)" \
  && ok "BODY: an operator line carrying \`operator source:\` is kept, and its non-resolving locator reads stale" \
  || bad "BODY: CO-B5 is not reported stale: [$(row CO-B5)]"
has "  unbacked  CO-B7  (no operator locator on the Status line or an operator line)" \
  && ok "BODY: an item with no Status line and an operator line is a row, unbacked" \
  || bad "BODY: CO-B7 is not reported unbacked: [$(row CO-B7)]"
# SUBHEAD
[ -z "$(row Plain)" ] && has "  unbacked  CO-X  (no operator locator on the Status line or an operator line)" \
  && ok "SUBHEAD (--all): the operator line under \`### Plain sub-heading\` labels CO-X; no item named Plain" \
  || bad "SUBHEAD (--all): CO-X [$(row CO-X)] / Plain [$(row Plain)]"
OX="$(lsc_run "$A" --items CO-X,CO-Y)"
EX="LABEL-SOURCE: checked=2 labelled=2 backed=0 stale=0 unbacked=2 unlabelled=0 notfound=0
  unbacked  CO-X  (no operator locator on the Status line or an operator line)
  unbacked  CO-Y  (no operator locator on the Status line or an operator line)"
if [ "$(head -3 <<<"$OX")" = "$EX" ]; then
  ok "SUBHEAD (--items CO-X,CO-Y): CO-X is selected with its sub-heading's label; \`### [CO-Y]\` starts its own item"
else
  bad "SUBHEAD (--items CO-X,CO-Y): got [$(head -3 <<<"$OX")]"
fi

# WORLD B, NOCHANGE: Status-line labels at the start of their lines and one snapshot row.
B="$WORK/b"; mkhist "$B"
cat > "$B/_bmad-output/planning-artifacts/carry-over-backlog.md" <<'EOF'
# Carry-over backlog

## [CO-N3] open item
**Status:** OPEN
Notes: deferred work lives elsewhere.

## [CO-N1] backed by a history line
**Status:** DEFERRED (operator-held) operator source: operator-answers-history.md:3 "keep the widget frozen until s9"

## [CO-N2] held with no source
**Status:** HELD pending review

### [CO-N4] stale locator
**Status:** deferred; operator source: operator-answers-history.md:4 "keep the widget frozen until s9"
EOF
printf '%s\n' '# Pipeline snapshot' '' '- CO-N5 is operator-held until the s9 review.' > "$B/_bmad-output/pipeline-snapshot.md" || exit 2
EB="$WORK/b.expected"
cat > "$EB" <<'EOF'
LABEL-SOURCE: checked=5 labelled=4 backed=1 stale=1 unbacked=2 unlabelled=1 notfound=0
  backed    CO-N1
  unbacked  CO-N2  (no operator locator on the Status line or an operator line)
  stale     CO-N4  (does not resolve: operator-answers-history.md:4)
  unbacked  pipeline-snapshot:3  (no operator locator on the Status line or an operator line)
LABEL-SOURCE: DECISION to surface -- 1 stale and 2 unbacked label(s) listed above. This never blocks.
  1. Put them as ONE operator decision with the recommendation "keep it as labelled" (SKILL.md Rule 11(a): a
     DP-7-<n> pending decision, work dispatched under the recommendation; work under a kept hold is nothing).
     Header: "Operator source for held/deferred labels".
  2. When the operator answers and the window closes, write onto each listed backlog item (its Status line, or the line carrying its operator label when it has none) its
     DP-7-<n> id, or: operator source: <history file>:<line of the reply's entry> "<verbatim quote>"
     (or its SHA256 locator). A listed pipeline-snapshot:<line> row has no Status line: write ONE record once,
     snapshot-update.sh --activity 'operator source: for "<verbatim text of the row, 12+ chars>" <history file>:<line> "<verbatim quote>"'
     (or its DP-7-<n> id in place of the locator and quote); the row then reads backed. This program then
     reports the item backed, and it is never asked again.
  3. A label the operator corrects or drops is edited on the item before the work is planned.
EOF
BARGS="--backlog $B/_bmad-output/planning-artifacts/carry-over-backlog.md --snapshot $B/_bmad-output/pipeline-snapshot.md --history-dir $B/_bmad-output --all -v --sprint 7"
# shellcheck disable=SC2086 # BARGS carries no whitespace inside a word (mktemp path)
AI_DLC_PROJECT_ROOT="$B" inproc_run "$L" lsc_main $BARGS > "$WORK/b.ip.out" 2> "$WORK/b.ip.err"; echo "$?" > "$WORK/b.ip.rc"
# shellcheck disable=SC2086
AI_DLC_PROJECT_ROOT="$B" FXCELL=cli-nochange bash "$L" $BARGS > "$WORK/b.cl.out" 2> "$WORK/b.cl.err"; echo "$?" > "$WORK/b.cl.rc"
if cmp -s "$WORK/b.ip.out" "$EB" && [ ! -s "$WORK/b.ip.err" ] && [ "$(cat "$WORK/b.ip.rc")" = 0 ]; then
  ok "NOCHANGE: the whole output on Status-line labels and a snapshot row is the literal expected (exit 0, no stderr)"
else
  bad "NOCHANGE: output differs from the literal (rc $(cat "$WORK/b.ip.rc")): $(diff "$EB" "$WORK/b.ip.out" | head -8 | tr '\n' '|')"
fi
if cmp -s "$WORK/b.ip.out" "$WORK/b.cl.out" && cmp -s "$WORK/b.ip.err" "$WORK/b.cl.err" && cmp -s "$WORK/b.ip.rc" "$WORK/b.cl.rc"; then
  ok "cli-nochange: the program and the in-process call agree byte for byte (stdout, stderr, exit $(cat "$WORK/b.cl.rc"))"
else
  bad "cli-nochange: the program and the in-process call differ (rc ip=$(cat "$WORK/b.ip.rc") cl=$(cat "$WORK/b.cl.rc"))"
fi

# SRGRAMMAR: the DECISION header is a forbidden standing-rulings match, so no row can decide it. standing-rulings.sh
# is asked in process (sr_ip: srul_main through inproc_run, a pass of $SR); each of its two outcomes (grammar exit 0,
# check exit 1) keeps one program start, a cli cell of cells.decl compared byte for byte with the in-process call. Its
# root is world G, which holds a byte copy of the resolved subject at core/scripts/, so `grammar` reads the same
# emitter in both layouts and every other emitter reads SKIP.
echo "HERMETIC-CONSUMED $SR"
G="$WORK/g"; mkdir -p "$G/core/scripts" || exit 2
cp "$L" "$G/core/scripts/label-source-check.sh" || exit 2
sr_ip() { ( INPROC_LOADED=""; AI_DLC_PROJECT_ROOT="$G" inproc_run "$SR" srul_main "$@" ); }
sr_eqv() { # sr_eqv <cell-id> [args...] -> $WORK/<id>.{ip,cl}.{out,err,rc}; 0 when stdout, stderr and exit all agree
  local id="$1"; shift
  sr_ip "$@" > "$WORK/$id.ip.out" 2> "$WORK/$id.ip.err"; echo "$?" > "$WORK/$id.ip.rc"
  AI_DLC_PROJECT_ROOT="$G" FXCELL="$id" bash "$SR" "$@" > "$WORK/$id.cl.out" 2> "$WORK/$id.cl.err"; echo "$?" > "$WORK/$id.cl.rc"
  cmp -s "$WORK/$id.ip.out" "$WORK/$id.cl.out" && cmp -s "$WORK/$id.ip.err" "$WORK/$id.cl.err" && cmp -s "$WORK/$id.ip.rc" "$WORK/$id.cl.rc"
}
sr_eqv cli-sr-grammar grammar \
  && ok "cli-sr-grammar: the program and srul_main agree byte for byte (stdout, stderr, exit $(cat "$WORK/cli-sr-grammar.cl.rc"))" \
  || bad "cli-sr-grammar: the program and srul_main differ (rc ip=$(cat "$WORK/cli-sr-grammar.ip.rc") cl=$(cat "$WORK/cli-sr-grammar.cl.rc"))"
OG="$(cat "$WORK/cli-sr-grammar.ip.out" "$WORK/cli-sr-grammar.ip.err")"; RG="$(cat "$WORK/cli-sr-grammar.ip.rc")"
if [ "$RG" = 0 ] && grep -qxF 'ok   label-source-decision' <<<"$OG"; then
  ok "SRGRAMMAR grammar: the label-source-decision anchor is found in label-source-check.sh (exit 0)"
else
  bad "SRGRAMMAR grammar: rc $RG, output [$(tr '\n' '|' <<<"$OG")]"
fi
# One record, two rows: SR-1's match is the DECISION header (offender); SR-2's is the header with a suffix (near-miss).
cat > "$G/rec.md" <<'EOF'
# Operator standing rulings

### SR-1
- match: Operator source for held/deferred labels
- ruling: keep every label
- source: _bmad-output/operator-answers-history.md:3
- scope: pipeline
- status: active

### SR-2
- match: Operator source for held/deferred labels, sprint 5
- ruling: keep every label
- source: _bmad-output/operator-answers-history.md:3
- scope: pipeline
- status: active
EOF
sr_eqv cli-sr-check check "$G/rec.md" \
  && ok "cli-sr-check: the program and srul_main agree byte for byte (stdout, stderr, exit $(cat "$WORK/cli-sr-check.cl.rc"))" \
  || bad "cli-sr-check: the program and srul_main differ (rc ip=$(cat "$WORK/cli-sr-check.ip.rc") cl=$(cat "$WORK/cli-sr-check.cl.rc"))"
OC="$(cat "$WORK/cli-sr-check.ip.out" "$WORK/cli-sr-check.ip.err")"; RC="$(cat "$WORK/cli-sr-check.ip.rc")"
if [ "$RC" = 1 ] && grep -qxF "SR-1: match 'Operator source for held/deferred labels' is a header a program reads back (label-source-decision); a row may not decide it" <<<"$OC"; then
  ok "SRGRAMMAR check: a row whose match is the DECISION header is refused (header a program reads back (label-source-decision), exit 1)"
else
  bad "SRGRAMMAR check: rc $RC, output [$(tr '\n' '|' <<<"$OC")]"
fi
if grep -q '^SR-2: ' <<<"$OC" && ! grep -q '^SR-2: .*header a program reads back' <<<"$OC"; then
  ok "SRGRAMMAR near-miss: a match with a suffix is judged (SR-2 has findings) but is not a forbidden header"
else
  bad "SRGRAMMAR near-miss: SR-2 lines [$(grep '^SR-2: ' <<<"$OC" | tr '\n' '|')]"
fi

# SREXPIRY: `lookup` finds a sourced active row only while its `expires: S<n>` names the current sprint or a later
# one. World X: current sprint 9 (sprint-status.yaml in flight), three sourced rows. SR-1 carries no `expires:`, SR-2
# expires S8, SR-3 expires S9 (the inclusive boundary, not first). The real reader is asked in process, and it derives
# the sprint through the real sprint-status.sh beside it.
X="$WORK/x"; mkdir -p "$X/_bmad-output/implementation-artifacts" || exit 2
printf '%s\n' 'sprint: 9' 'status: in-progress' > "$X/_bmad-output/implementation-artifacts/sprint-status.yaml" || exit 2
cat > "$X/_bmad-output/operator-answers-history.md" <<'EOF'
# Operator answers history

## 2026-12-01T10:00:00Z -- AskUserQuestion
- Question (lead-authored, NOT covered by the hash): Standing ruling proposal: match=Widget list; class=pipeline-family
- SHA256: e86d3e70178b9192e84a6d060eb9896b64c57b5fe9cfe9d4285a71ca21d24adf

## 2026-12-01T10:05:00Z -- AskUserQuestion
- Question (lead-authored, NOT covered by the hash): Standing ruling proposal: match=Release notes; class=pipeline-family; expires=S8
- SHA256: e4af9f4f456482a587275ba690c56197de834f11e767bb828fa8738b11b6144f

## 2026-12-01T10:10:00Z -- AskUserQuestion
- Question (lead-authored, NOT covered by the hash): Standing ruling proposal: match=Flaky upload; class=pipeline-family; expires=S9
- SHA256: 8a457d6bba67e8bdc56903fd3d8391c13bfdfb31abfed43786cf9f08f1533127
EOF
cat > "$X/_bmad-output/operator-standing-rulings.md" <<'EOF'
# Operator standing rulings

### SR-1
- match: Widget list
- ruling: freeze the widget list
- source: _bmad-output/operator-answers-history.md:3
- scope: pipeline
- status: active

### SR-2
- match: Release notes
- ruling: keep the release notes short
- source: _bmad-output/operator-answers-history.md:7
- scope: pipeline
- expires: S8
- status: active

### SR-3
- match: Flaky upload
- ruling: retry the flaky upload once
- source: _bmad-output/operator-answers-history.md:11
- scope: pipeline
- expires: S9
- status: active
EOF
sx_ip() { ( INPROC_LOADED=""; AI_DLC_PROJECT_ROOT="$X" inproc_run "$SR" srul_main lookup "$1" ) > "$WORK/x.$2.out" 2> "$WORK/x.$2.err"; echo "$?" > "$WORK/x.$2.rc"; }
sx_ip 'Flaky upload' live
sx_ip 'Release notes' expired
sx_ip 'Widget list' none
if [ "$(cat "$WORK/x.live.rc")" = 0 ] && grep -qxF '### SR-3' "$WORK/x.live.out" && grep -qxF -- '- expires: S9' "$WORK/x.live.out" \
   && [ ! -s "$WORK/x.live.err" ]; then
  ok "SREXPIRY live: a row expiring in the current sprint (S9, sprint 9) is found (exit 0, SR-3 with its expires line)"
else
  bad "SREXPIRY live: rc $(cat "$WORK/x.live.rc"), out [$(tr '\n' '|' < "$WORK/x.live.out")] err [$(tr '\n' '|' < "$WORK/x.live.err")]"
fi
if [ "$(cat "$WORK/x.expired.rc")" = 1 ] && [ ! -s "$WORK/x.expired.out" ] && [ ! -s "$WORK/x.expired.err" ]; then
  ok "SREXPIRY expired: a row expiring before the current sprint (S8, sprint 9) is not found (exit 1, no output)"
else
  bad "SREXPIRY expired: rc $(cat "$WORK/x.expired.rc"), out [$(tr '\n' '|' < "$WORK/x.expired.out")] err [$(tr '\n' '|' < "$WORK/x.expired.err")]"
fi
if [ "$(cat "$WORK/x.none.rc")" = 1 ] && [ ! -s "$WORK/x.none.out" ] && [ ! -s "$WORK/x.none.err" ]; then
  ok "SREXPIRY none: a sourced active row with no expires: is not found (exit 1, no output)"
else
  bad "SREXPIRY none: rc $(cat "$WORK/x.none.rc"), out [$(tr '\n' '|' < "$WORK/x.none.out")] err [$(tr '\n' '|' < "$WORK/x.none.err")]"
fi

# SNAPOL: every snapshot row the selector selects is counted labelled, whatever its spelling (the selector's own
# vocabulary); a line the selector does not select is no row.
H="$WORK/h"; mkhist "$H"
printf '%s\n' '# Pipeline snapshot' '' '- operator-directive: freeze the widget until s9.' '- operator labelled the gadget for s9.' \
  '- operator labeled the gizmo for s9.' '- an operator directs the thing; nothing is held.' > "$H/_bmad-output/pipeline-snapshot.md" || exit 2
HARGS="--backlog $H/none.md --snapshot $H/_bmad-output/pipeline-snapshot.md --history-dir $H/_bmad-output --all --sprint 7"
# shellcheck disable=SC2086
AI_DLC_PROJECT_ROOT="$H" inproc_run "$L" lsc_main $HARGS > "$WORK/h.out" 2> "$WORK/h.err"; echo "$?" > "$WORK/h.rc"
if [ "$(cat "$WORK/h.rc")" = 0 ] && grep -qxF 'LABEL-SOURCE: checked=3 labelled=3 backed=0 stale=0 unbacked=3 unlabelled=0 notfound=0' "$WORK/h.out" \
   && grep -qF '  unbacked  pipeline-snapshot:3 ' "$WORK/h.out" && grep -qF '  unbacked  pipeline-snapshot:4 ' "$WORK/h.out" \
   && grep -qF '  unbacked  pipeline-snapshot:5 ' "$WORK/h.out" && ! grep -qF 'pipeline-snapshot:6' "$WORK/h.out"; then
  ok "SNAPOL: operator-directive, operator labelled and operator labeled snapshot rows are counted labelled (3 of 3); the unselected near-miss is no row"
else
  bad "SNAPOL: rc $(cat "$WORK/h.rc"), output [$(head -6 "$WORK/h.out" | tr '\n' '|')]"
fi

echo
report_end label-source-check
