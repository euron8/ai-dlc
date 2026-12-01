#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# layer-title-join — assert the absorption question is asked of PROSE headings, and that
# the two exclusions that make it bearable are real rather than aspirational.
#
# THE DEFECT THIS EXISTS FOR. `layer-drift.sh`'s absorption pass is gated on
# `anchors_of_file` returning something, and both of that function's arms require a leading
# integer or a short uppercase id. An entry whose headings are ordinary prose yields nothing,
# so the ENTIRE catalog reconciliation is skipped for it — silently, and indistinguishably
# from a clean result. Measured with the shipping functions against the reference consumer:
# 11 of 38 entries yield an anchor, 27 yield none, and the blind 27 include every role entry
# and every SKILL entry. Two absorptions core had already landed were sitting unreported
# behind it.
#
# WHAT THE NEW STATUS MAY AND MAY NOT CLAIM. A numbered anchor is an identity claim
# (`### 921.` asserts "this IS check 921"), so agreeing on number and title is duplication
# and RESTATES-CORE's "retire it" follows. A prose heading asserts nothing of the kind:
# `## Block: Step 1 Read Project State` NAMES the core step the entry augments. So
# EXTENSION-TITLE-MATCHES-CORE reports the match and prescribes no delete, and Part 5 asserts
# it never degrades into the stronger status — a fixture that only checked "something fired"
# would score a data-loss suggestion as a pass.
#
# Usage: run.sh [path-to-layer-drift.sh]
# Exit:  0 = every assertion holds, 1 = an arm regressed, 2 = the fixture could not run.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"

pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
DRIFT="$(pick "${1:-}" "$HERE/../../skills/ai-dlc-update/reconcile/layer-drift.sh" \
                       "$HERE/../../../core/skills/ai-dlc-update/reconcile/layer-drift.sh" \
                       "$HERE/../../../.claude/skills/ai-dlc-update/reconcile/layer-drift.sh")"
# A MISSING SUBJECT IS NOT A PASS. Every assertion below is "did this row appear", so a run
# that cannot invoke the classifier at all produces no rows and would score green on the
# negative arms. Exit 2, loudly.
[ -n "$DRIFT" ] || { echo "FIXTURE ERROR: cannot locate layer-drift.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/layer-drift.sh"

ROOT="$(mktemp -d "${TMPDIR:-/tmp}/layer-title-join.XXXXXX")"
trap 'rm -rf "$ROOT"' EXIT
DIST="$ROOT/dist"; CONS="$ROOT/consumer"

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
[ -f "$HERE/../lib/mutant.sh" ] || { echo "FIXTURE ERROR: lib/mutant.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: sourcing lib/mutant.sh failed" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/mutant.sh"
[ -f "$HERE/../lib/layout.sh" ] || { echo "FIXTURE ERROR: lib/layout.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE ERROR: sourcing lib/layout.sh failed" >&2; exit 2; }

echo "layer-title-join:"

# IN PROCESS (BL-878). layer-drift.sh is SOURCED ONCE (inproc_load: its column-0 guard returns after defining ld_main) and
# every drive calls ld_main through ld_run, which is core/fixtures/lib/inproc.sh's inproc_run: a subshell made to look like a
# fresh `bash layer-drift.sh`, so its `exit`, `set -uo pipefail`, `set -f` and EXIT trap stay there. Each inproc_run is one
# fx_inproc pass (the inproc: row). lib.sh builds its own memo only at BASH_SUBSHELL 0,
# which no subshell is, so ld_ip hands each run a FRESH private memo, exactly as private as the program's, unless the
# caller exported one (Part 9's cells hand theirs explicitly, as they did to the program). The only command-line runs
# left are the five cli cells (cells.decl), one per distinct CLI outcome, each compared byte for byte with ld_ip;
# apply.sh's own starts of layer-drift (Part 6e) are its nested row.
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT: neither the `ld_main() {` line nor the column-0 source guard is a subject
# that predates the wrap, which reads SKIP (exit 0, never an ok); exactly one half is a respelled subject and FAILs; a
# subject grep cannot READ is FIXTURE ERROR.
wrap_gate() { # wrap_gate <file> <entry> -> 0 wrapped, 3 predates the wrap, 1 one half only (FAIL printed), 2 unreadable
  local d g
  case "$2" in apl_main) grep -q "^$2() {" "$1"; d=$? ;; *) grep -q "^$2() {\$" "$1"; d=$? ;; esac
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; g=$?
  if [ "$d" -gt 1 ] || [ "$g" -gt 1 ]; then
    echo "FIXTURE ERROR: cannot read $1 (grep exit $d/$g), so the in-process wrap cannot be judged; nothing was asserted" >&2
    return 2
  fi
  [ "$d$g" = 00 ] && return 0
  [ "$d$g" = 11 ] && return 3
  if [ "$d" = 1 ]; then echo "  FAIL  $1 carries the column-0 source guard but no \`$2() {\` line -- a respelled subject this fixture cannot drive"
  else echo "  FAIL  $1 defines \`$2() {\` but carries no column-0 source guard -- a respelled subject; sourcing it would run $2 in this shell"; fi
  return 1
}
wrap_gate "$DRIFT" ld_main; g_ld=$?
[ "$g_ld" != 2 ] || exit 2
if [ "$g_ld" = 1 ]; then echo "layer-title-join: 1 FAILED"; exit 1; fi
if [ "$g_ld" = 3 ]; then echo "SKIP: subject predates the in-process wrap"; fx_skip_exit "$HERE"; fi
APPLY="$(dirname "$DRIFT")/apply.sh"
if [ -f "$APPLY" ]; then
  wrap_gate "$APPLY" apl_main; g_ap=$?
  [ "$g_ap" != 2 ] || exit 2
  if [ "$g_ap" = 1 ]; then echo "layer-title-join: 1 FAILED"; exit 1; fi
  if [ "$g_ap" = 3 ]; then echo "SKIP: apply.sh predates the in-process wrap"; fx_skip_exit "$HERE"; fi
fi
LDDIR="$(cd "$(dirname "$DRIFT")" && pwd)" || { echo "FIXTURE BROKEN: cannot resolve the directory of $DRIFT" >&2; exit 2; }
DRIFT="$LDDIR/layer-drift.sh"
[ -f "$HERE/../lib/inproc.sh" ] || { echo "FIXTURE ERROR: lib/inproc.sh not found beside $HERE" >&2; exit 2; }
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: sourcing lib/inproc.sh failed" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/fixtures/lib/inproc.sh"
inproc_load "$LDDIR/layer-drift.sh" || { echo "FIXTURE BROKEN: sourcing $DRIFT defined nothing" >&2; exit 2; }
declare -F ld_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $DRIFT defined no ld_main" >&2; exit 2; }
ld_run() { inproc_run "$LDDIR/layer-drift.sh" ld_main "$@"; } # ld_main's stdout, stderr and exit: one in-process pass
ld_ip() { # what `bash "$DRIFT" "$@"` gives, in process
  local _m _rc
  case "$(declare -p AI_DLC_RECONCILE_MEMO 2>/dev/null)" in "declare -x"*) ld_run "$@"; return ;; esac
  _m="$(mktemp -d "${TMPDIR:-/tmp}/reconcile-memo.XXXXXX")" || return 125
  AI_DLC_RECONCILE_MEMO="$_m" ld_run "$@"; _rc=$?
  rm -rf "$_m"; return "$_rc"
}
# eqv <cell-id> <subject args...> -> $EQ/<id>.{ip,cl}.{out,err,rc}: the in-process call, then the program once, tagged
# FXCELL=<id>; 0 when stdout, stderr and exit are each byte-identical.
EQ="$ROOT/eq"; mkdir -p "$EQ" || { echo "FIXTURE ERROR: mkdir $EQ" >&2; exit 2; }
eqv() {
  local id="$1"; shift
  ld_ip "$@" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  FXCELL="$id" bash "$DRIFT" "$@" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
eq_twin() { printf 'in-process rc=%s rows=%s err=[%s] / program rc=%s rows=%s err=[%s]' "$(cat "$EQ/$1.ip.rc")" "$(grep -c . "$EQ/$1.ip.out")" \
  "$(head -1 "$EQ/$1.ip.err")" "$(cat "$EQ/$1.cl.rc")" "$(grep -c . "$EQ/$1.cl.out")" "$(head -1 "$EQ/$1.cl.err")"; }

# ---------------------------------------------------------------------------------------
# The distribution at BASE.
#
# `## Shared Skeleton` is deliberately in BOTH role files and in nothing else's business:
# that is what makes it skeletal, and the exclusion is DERIVED from that recurrence rather
# than from a list, so the seed has to actually produce the recurrence for Part 3 to mean
# anything. `## Widget Handling` appears in exactly one file, so it stays a section.
# ---------------------------------------------------------------------------------------
mkdir -p "$DIST/core/skills/ai-dlc/steps" "$DIST/core/team-roles" "$CONS/.claude/skills/ai-dlc/extensions"
git -C "$DIST" init -q 2>/dev/null || { echo "FIXTURE ERROR: git init failed" >&2; exit 2; }

# THE ADJUDICATION VOCABULARY IS READ FROM THE SCHEMA AT THEIRS, so a synthetic dist that
# omits it yields an EMPTY verdict set — and an empty set makes every register lookup miss,
# which reads exactly like "no verdict was recorded". Part 6 below could not tell those apart.
# Copy the REAL schema in rather than restating an enum here; a second copy of the vocabulary
# is the thing the reader was written to avoid.
# BOTH LAYOUTS, VIA THE `pick` HELPER ALREADY DEFINED ABOVE FOR layer-drift.sh. The first
# cut of this seed was `$HERE/../../schemas/...`, which resolves to core/schemas only in the
# DISTRIBUTION; from a consumer's tests/fixtures/<name>/ the same walk lands on tests/schemas,
# which does not exist, and the fixture died in the seed. That is invariant I33's rule -- never
# locate one core file by walking up from another -- broken three lines under a helper written
# for exactly this, and it turned a green machinery pull into a red covering fixture on the
# reference consumer.
mkdir -p "$DIST/core/schemas"
ADJ_SRC="$(pick "$HERE/../../schemas/layer-adjudication-register.json" \
                "$HERE/../../../core/schemas/layer-adjudication-register.json" \
                "$HERE/../../../.claude/schemas/layer-adjudication-register.json")"
[ -n "$ADJ_SRC" ] || { echo "FIXTURE ERROR: layer-adjudication-register.json not found in either layout" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/schemas/layer-adjudication-register.json"
cp "$ADJ_SRC" "$DIST/core/schemas/" || { echo "FIXTURE ERROR: cannot seed the adjudication schema" >&2; exit 2; }

cat > "$DIST/core/skills/ai-dlc/core-manifest.md" <<'MD'
<!-- CORE_MANIFEST v1 -->
machinery:
  - core-manifest.md
rulebook:
  - steps/*.md
  - team-roles/*.md
MD

cat > "$DIST/core/skills/ai-dlc/steps/widget.md" <<'MD'
# Widget

## Widget Handling

Core text for widget handling.

### 3. Numbered Widget Section.

Core numbered text.
MD

for r in alpha beta; do
  cat > "$DIST/core/team-roles/${r}.md" <<'MD'
# Role

## Shared Skeleton

Every role file carries this heading.
MD
done
# Part 3's control lives HERE, in the file the SKELETON entry hooks. An extension is
# compared against its OWN hooked file and nothing else, so a heading borrowed from
# widget.md would go unmatched for a reason that has nothing to do with the exclusion under
# test — the first cut of this fixture did exactly that and reported a defect that was not
# one. It appears in one rulebook file, so it is a section, not a skeleton.
cat >> "$DIST/core/team-roles/alpha.md" <<'MD'

## Role Specific Section

Only alpha defines this.
MD

cat > "$DIST/core/skills/ai-dlc/layer-contract.yaml" <<'YML'
contract_version: 15
YML

git -C "$DIST" add -A >/dev/null 2>&1
git -C "$DIST" -c user.email=f@x -c user.name=f commit -qm base >/dev/null 2>&1
BASE="$(git -C "$DIST" rev-parse --short HEAD)"

# THEIRS adds a section that did NOT exist at base, so Part 6 can tell the two tags apart.
cat >> "$DIST/core/skills/ai-dlc/steps/widget.md" <<'MD'

## Freshly Absorbed Widget Rule

Core adopted this on this pull.
MD
git -C "$DIST" add -A >/dev/null 2>&1
git -C "$DIST" -c user.email=f@x -c user.name=f commit -qm theirs >/dev/null 2>&1
THEIRS="$(git -C "$DIST" rev-parse --short HEAD)"

# ---------------------------------------------------------------------------------------
# The consumer layer.
# ---------------------------------------------------------------------------------------
mkext() { # mkext <name> <hooks> <body-file-content-on-stdin>
  cat > "$CONS/.claude/skills/ai-dlc/extensions/$1.md" <<EOF
---
kind: step-domain
hooks: $2
id: $1
push_candidate: false
conforms_to: 15
---

$(cat)
EOF
}

mkext MATCH steps/widget.md <<'MD'
## Widget Handling

Consumer text under a heading that names core's section.
MD

mkext CONTROL steps/widget.md <<'MD'
## Entirely Unrelated Consumer Concern

Nothing in core names this.
MD

mkext SKELETON team-roles/alpha.md <<'MD'
## Shared Skeleton

Consumer additions to its own role file.

## Role Specific Section

A second heading in the same entry, which the hooked core file DOES define as a section.
MD

mkext CONTAINER steps/widget.md <<'MD'
## 3 (numbered widget section)

### 3. [ext:CONTAINER] Numbered Widget Section.

The inner heading is the anchor; the outer one merely wraps it.
MD

mkext FRESH steps/widget.md <<'MD'
## Freshly Absorbed Widget Rule

Consumer text core adopted between base and theirs.
MD

# --- LC-E20's three seeds. See Part 8 for what separates them. -------------------------
#
# THE NAIVE GUARD AND THE SHIPPED ONE AGREE ON `NOHEAD` AND DISAGREE ON `NUMONLY`, and that
# is the only pair that can tell them apart. `ext_titles` is this file's headings MINUS the
# ones the numbered arm owns, so an entry built entirely out of NUMBERED headings harvests
# empty there while being fully checked by the numbered arm forty lines up. A row keyed on
# the empty `ext_titles` accuses it of being unreachable while the join is reading it. Seed
# them together or Part 8's positive arm passes against the false-positive guard too.
mkext NOHEAD steps/widget.md <<'MD'
This entry is frontmatter plus prose and carries no markdown heading of any kind, so
neither absorption join can harvest anything from it and neither can ever report it as
absorbed — whatever core has since adopted.
MD

mkext NUMONLY steps/widget.md <<'MD'
### 3. [ext:NUMONLY] Numbered Widget Section.

Every heading in this entry is NUMBERED, so `unnumbered_titles_of_file` harvests EMPTY —
exactly like NOHEAD — while the numbered arm reads it fully. This is the naive guard's
false-positive set, and it must stay silent.
MD

# THE PREDICATE IS `#{2,6}`, WIDER THAN EITHER JOIN'S `#{2,4}`, AND THIS IS THE SEED THAT
# HOLDS IT THERE. An h5 heading is invisible to both joins (their grammar stops at `####`)
# AND invisible to `heading_titles_of_stream`, so `ext_titles` is empty here too. The row's
# claim is "no heading of any kind is present", which is FALSE of this entry — an h5 body is
# a different gap and is not this row's to state. Narrow the predicate to `#{2,4}` and this
# entry starts being accused.
mkext H5ONLY steps/widget.md <<'MD'
##### Deep Consumer Heading

This entry's only heading is an h5, which is below both joins' `#{2,4}` grammar. It has a
heading, so LC-E20's claim does not hold of it.
MD

# cli-rows: this classify run IS the in-process answer every Part below reads, and its program twin is the cli cell.
if eqv cli-rows "$DIST" "$BASE" "$THEIRS" "$CONS" && [ "$(cat "$EQ/cli-rows.cl.rc")" = 0 ] \
   && grep -q '^EXTENSION-TITLE-MATCHES-CORE' "$EQ/cli-rows.cl.out"; then
  ok "cli-rows: the program classifies the layer exactly as the in-process call does (stdout, stderr, exit 0, title rows present)"
else bad "cli-rows: the program and the in-process call differ, or the outcome is not exit 0 with title-match rows ($(eq_twin cli-rows))"; fi
OUT="$(cat "$EQ/cli-rows.ip.out")"; cp "$EQ/cli-rows.ip.err" "$ROOT/err"
st() { printf '%s\n' "$OUT" | awk -F'\t' -v e="$1" '$2 ~ e {print $1}'; }
detail() { printf '%s\n' "$OUT" | awk -F'\t' -v e="$1" -v s="$2" '$1==s && $2 ~ e {print $4}'; }

# --- Part 1: a prose heading naming a core section is reported -------------------------
if grep -qx EXTENSION-TITLE-MATCHES-CORE <<<"$(st 'MATCH\.md$')"; then
  ok "an unnumbered heading that names a core section is reported"
else
  bad "an unnumbered heading matching core was NOT reported — 27 of 38 real entries are this shape, and the absorption pass never looked at any of them"
fi

# --- Part 2: the control, and its non-vacuity ------------------------------------------
if grep -qx EXTENSION-TITLE-MATCHES-CORE <<<"$(st 'CONTROL\.md$')"; then
  bad "CONTROL: an entry whose heading names NOTHING in core was reported — the arm matches any unnumbered heading, not a matching one"
else
  ok "  an entry naming nothing in core stays silent"
fi
# Its silence is only evidence if the entry reached the classifier at all.
if [ "$(printf '%s\n' "$OUT" | grep -c 'CONTROL\.md')" -ge 1 ]; then
  ok "  CONTROL appears under some other status, so its silence above is a real zero"
else
  bad "the control entry produced NO row at all — its silence proves nothing about the arm"
fi

# --- Part 3: skeleton headings are excluded, and the exclusion is not a blanket mute ----
# `## Shared Skeleton` recurs across two rulebook files, so it is the SHAPE of a role file
# and not a section a consumer could be duplicating. `identity` vs `identity` scores a
# perfect match and means nothing; on the reference consumer this class was 6 of the 20
# rows first contact produced.
sk_details="$(detail 'SKELETON\.md$' EXTENSION-TITLE-MATCHES-CORE)"
if grep -q 'shared skeleton' <<<"$sk_details"; then
  bad "a heading shared by two core rulebook files was reported — that is a document skeleton, and retiring the entry would delete the consumer's only copy of its own text"
else
  ok "  a heading recurring across rulebook files is excluded as skeletal"
fi
# THE LOAD-BEARING CONTROL. The same entry also carries `## Widget Handling`, which core
# defines once. If the exclusion were implemented as "skip this entry" — or if the rulebook
# derivation silently returned everything — this assertion goes red while the one above
# stays green, which is the only way to tell an exclusion from an outage.
if grep -q 'role specific section' <<<"$sk_details"; then
  ok "  and the SAME entry's non-skeletal heading is still reported (the exclusion is per heading, not per entry)"
else
  bad "the skeleton exclusion silenced a non-skeletal heading in the same entry — it is muting entries, not headings"
fi

# --- Part 4: a container for a numbered heading belongs to the numbered arm -------------
# `## 3 (numbered widget section)` wrapping `### 3. [ext:CONTAINER] …` is one section
# written at two levels. Reporting the outer one puts a row on an entry that has ALREADY
# done the one thing core asks for — labelling its catalog at the point of use — and a
# detector that cannot be silenced by following its own advice stops being read.
if grep -qx EXTENSION-TITLE-MATCHES-CORE <<<"$(st 'CONTAINER\.md$')"; then
  bad "the unnumbered CONTAINER of an already-labelled numbered heading was reported — the resolved state is being flagged as a defect"
else
  ok "  a heading opening with an anchor the entry declares is left to the numbered arm"
fi
# POSITIVE CONTROL for Part 4: the numbered arm must still see that entry. Without this,
# deleting the numbered pass outright would make Part 4 pass.
if [ "$(printf '%s\n' "$OUT" | grep -c 'CONTAINER\.md')" -ge 1 ]; then
  ok "  and the CONTAINER entry is still classified by the numbered arm"
else
  bad "the CONTAINER entry produced no row at all — Part 4's silence would pass against a detector that had stopped looking"
fi

# --- Part 5: the prose arm must not degrade into the status that prescribes deletion ----
#
# ASSERTED AS AN EXACT SET, not as three named absences. A named-absence list only forbids
# the statuses whoever wrote it thought of, and it goes stale the moment a status is added;
# an exact set forbids everything that is not expected, including codes that do not exist
# yet. It also means this file names no contract code it cannot make FIRE — naming one it
# only ever asserts the absence of would bind the clause to a fixture that never proves it.
want="EXTENSION-HOOK-DRIFT
EXTENSION-TITLE-MATCHES-CORE"
got="$(st 'MATCH\.md$' | sort -u)"
if [ "$got" = "$want" ]; then
  ok "  a prose title match yields EXACTLY the title status (plus the file-grain drift row)"
else
  bad "a prose title match yielded an unexpected status set — a stronger status here tells the operator to retire an entry that may be naming the section it AUGMENTS. want=[$(tr '\n' ' ' <<<"$want")] got=[$(tr '\n' ' ' <<<"$got")]"
fi

# THE POSITIVE HALF, and the reason Part 5 can be trusted. If the numbered arm were simply
# dead, the exact-set assertion above would pass for the wrong reason — nothing else could
# ever appear. CONTAINER's `### 3.` matches core's `### 3.` at the same number AND title, so
# the numbered arm must still say so.
if grep -qx EXTENSION-RESTATES-CORE <<<"$(st 'CONTAINER\.md$')"; then
  ok "  and the numbered arm still emits EXTENSION-RESTATES-CORE on a same-number same-title duplicate"
else
  bad "the numbered arm emitted no EXTENSION-RESTATES-CORE — Part 5's exact-set assertion would then pass against a classifier that had stopped classifying"
fi

# --- Part 6: NEW-THIS-PULL and PRE-EXISTING are told apart ------------------------------
# The tag is what dates the duplication. Collapsing them would report every long-carried
# duplicate as landing on this pull, hiding how long it has been rotting.
case "$(detail 'FRESH\.md$' EXTENSION-TITLE-MATCHES-CORE)" in
  NEW-THIS-PULL*) ok "  a section core added base..theirs is tagged NEW-THIS-PULL" ;;
  *)              bad "a section absorbed on THIS pull was not tagged NEW-THIS-PULL: $(detail 'FRESH\.md$' EXTENSION-TITLE-MATCHES-CORE | cut -c1-40)" ;;
esac
case "$(detail 'MATCH\.md$' EXTENSION-TITLE-MATCHES-CORE)" in
  PRE-EXISTING*) ok "  a section core carried at base is tagged PRE-EXISTING" ;;
  *)             bad "a long-standing duplicate was not tagged PRE-EXISTING: $(detail 'MATCH\.md$' EXTENSION-TITLE-MATCHES-CORE | cut -c1-40)" ;;
esac

# --- Part 7: a rulebook glob that resolves to nothing is LOUD --------------------------
# A partial rulebook set and a complete one are both non-empty, so "did we get any files"
# cannot tell them apart. The first cut of the derivation listed a single subtree and lost
# every `team-roles/*.md` file — 24 files came back and the skeleton exclusion was quietly
# running on two thirds of the rulebook. This asserts the per-glob zero is reported.
cat > "$DIST/core/skills/ai-dlc/core-manifest.md" <<'MD'
<!-- CORE_MANIFEST v1 -->
machinery:
  - core-manifest.md
rulebook:
  - steps/*.md
  - team-roles/*.md
  - nowhere/*.md
MD
git -C "$DIST" add -A >/dev/null 2>&1
git -C "$DIST" -c user.email=f@x -c user.name=f commit -qm "a glob that matches nothing" >/dev/null 2>&1
THEIRS3="$(git -C "$DIST" rev-parse --short HEAD)"
ld_ip "$DIST" "$BASE" "$THEIRS3" "$CONS" >/dev/null 2>"$ROOT/err3"
if grep -q "nowhere/\*\.md" "$ROOT/err3"; then
  ok "  a rulebook glob matching no file is reported per glob, not swallowed by a non-empty total"
else
  bad "a rulebook glob matching nothing produced no warning — the skeleton exclusion can run on a partial set that reads exactly like a complete one"
fi
# CONTROL: the healthy manifest must NOT produce that warning, or the assertion above is
# satisfied by a script that warns unconditionally.
if grep -q "matches NO file" "$ROOT/err"; then
  bad "CONTROL: the healthy manifest also warned — the guard fires unconditionally and proves nothing"
else
  ok "  and a manifest whose globs all resolve stays quiet"
fi

# =======================================================================================
# Part 8: LC-E20 — AN ENTRY NO ABSORPTION JOIN CAN SEE SAYS SO, AND THE GUARD IS
#         "NO HEADING AT ALL" RATHER THAN "ext_titles IS EMPTY".
#
# THE DEFECT. Both absorption arms key on a markdown HEADING — the numbered one on
# `anchors_of_file`, the unnumbered one on `unnumbered_titles_of_file`. An entry whose body
# carries no heading anywhere harvests EMPTY from both, `cand` is never populated, the
# absorption block never runs and there is no `else`. The only row such an entry can produce
# is the drift arm's `EXTENSION-OK`, which `emit-report.sh` filters out of the
# operator-facing section — so an entry that no duplication join has ever been able to read
# arrives as silence indistinguishable from a clean check.
#
# THE ARM THAT MATTERS IS THE NEGATIVE ONE, and it is why `NUMONLY` is seeded. A guard keyed
# on the empty `ext_titles` reports BOTH entries and looks correct against a fixture that
# only asserts the positive: `ext_titles` is the file's headings MINUS the ones the numbered
# arm owns, so an entry built entirely out of numbered headings harvests empty there while
# being read in full by the numbered arm. On the reference consumer that naive guard scores
# 14 of 40 registered entries where the shipped one scores 4 — a ten-entry false-positive
# set, and every one of them a true accusation of unreachability against a join that was
# reading it.
#
# THIS SECTION NAMES `EXTENSION-NO-HEADINGS` IN ITS ASSERTIONS, NOT ONLY IN THIS COMMENT.
# I65 joins a clause to the fixture that proves its code fires, and it refuses a fixture
# whose only mention of the code is prose: a header sentence listing what a fixture covers
# is a statement ABOUT the proof, never the proof. LC-E20's `fixture:` is updated from
# `none` to this directory in the same change, and I65's reverse arm would fail the push if
# it were not.
# =======================================================================================
echo ""

# 8a. THE POSITIVE. An entry with no heading at all is reported.
if grep -qx EXTENSION-NO-HEADINGS <<<"$(st 'NOHEAD\.md$')"; then
  ok "an entry carrying NO markdown heading is reported as EXTENSION-NO-HEADINGS"
else
  bad "an entry with no heading of any kind produced no EXTENSION-NO-HEADINGS row — both absorption joins harvest empty from it, so its only other row is the filtered EXTENSION-OK and its unreachability reads to the operator as a clean check"
fi

# 8b. THE DISCRIMINATING NEGATIVE, and the whole reason 8a is not satisfied by the naive
#     guard. NUMONLY has an EMPTY `ext_titles` — identical to NOHEAD at that grain — and IS
#     fully checked, by the numbered arm.
if grep -qx EXTENSION-NO-HEADINGS <<<"$(st 'NUMONLY\.md$')"; then
  bad "an entry built entirely out of NUMBERED headings was reported as having no heading — the guard is keyed on the empty ext_titles rather than on the absence of a heading, which accuses 10 of the reference consumer's 40 entries of being unreachable while the numbered join is reading them"
else
  ok "  an entry whose every heading is NUMBERED is NOT reported (its ext_titles is empty too, and the numbered arm reads it)"
fi
# THE NON-VACUITY CONJUNCT for 8b. Its silence on this status is evidence only if the entry
# reached the classifier at all; an entry that produced no row whatsoever would satisfy 8b
# against a pass that had simply stopped looking at it.
if [ "$(printf '%s\n' "$OUT" | grep -c 'NUMONLY\.md')" -ge 1 ]; then
  ok "  and NUMONLY does appear under some other status, so its silence above is a real zero"
else
  bad "the NUMONLY entry produced NO row at all — 8b's silence proves nothing, because an entry the classifier never reached is silent on every status"
fi

# 8c. THE PREDICATE'S WIDTH, asserted as its own case. `#{2,6}` is wider than either join's
#     `#{2,4}` on purpose: an h5-only entry is invisible to both joins AND has an empty
#     `ext_titles`, but it HAS a heading, so this row's claim is false of it.
if grep -qx EXTENSION-NO-HEADINGS <<<"$(st 'H5ONLY\.md$')"; then
  bad "an entry whose only heading is an h5 was reported as having NO heading — the predicate has narrowed to the joins' own #{2,4} and the row now makes a claim that is false of its subject"
else
  ok "  an entry whose only heading is an h5 is NOT reported (it has a heading; its invisibility to the joins is a different gap)"
fi

# 8d. THE ROW IS ADDITIVE, NOT A REPLACEMENT. A heading-less entry still gets its drift row;
#     if this status displaced EXTENSION-OK the operator would lose the drift signal for
#     exactly the entries nothing else can see. Asserted as an exact set so a code that does
#     not exist yet cannot creep in unnoticed.
e20_want="EXTENSION-HOOK-DRIFT
EXTENSION-NO-HEADINGS"
e20_got="$(st 'NOHEAD\.md$' | sort -u)"
if [ "$e20_got" = "$e20_want" ]; then
  ok "  a heading-less entry yields EXACTLY the new status plus its file-grain drift row"
else
  bad "a heading-less entry yielded an unexpected status set — want=[$(tr '\n' ' ' <<<"$e20_want")] got=[$(tr '\n' ' ' <<<"$e20_got")]. A stronger status here would prescribe a remedy for an entry about which nothing has been read"
fi

# 8e. THE LEVEL. LC-E20 is WARN and deliberately NOT ADJUDICATED: the ADJUDICATED level
#     demands a recorded verdict keyed on a subject digest before apply proceeds, and this
#     row's entire content is that no mechanism looked at the entry — there is no reading for
#     a verdict to be a record of. Read from the reader's OWN `--adjudicated-codes` mode
#     rather than from a restatement here. The seeded contract is a stub with no clauses, so
#     the control asserted in Part 7 (nothing at ADJUDICATED in this tree) is what makes this
#     a real zero; re-derived here against the DISTRIBUTION's contract, which does have some.
e20_adj="$(ld_ip --adjudicated-codes "$HERE/../../.." HEAD 2>/dev/null)"
if [ -z "$e20_adj" ]; then
  ok "  (LC-E20 level: the distribution contract is unreadable from here, so this arm stands down rather than asserting against an empty set)"
elif grep -qxF 'EXTENSION-NO-HEADINGS' <<<"$e20_adj"; then
  bad "EXTENSION-NO-HEADINGS is at level ADJUDICATED. That level creates a register duty — a verdict keyed on a subject digest, recorded before apply proceeds — and this row states only that nothing looked at the entry. There is no reading for a verdict to be a record of, and promoting it also moves the ADJUDICATED set that I58 binds against layer-contract.yaml"
else
  ok "  EXTENSION-NO-HEADINGS is NOT in the reader's own ADJUDICATED set (control: that set is non-empty, $(printf '%s\n' "$e20_adj" | grep -c .) code(s))"
fi

# =======================================================================================
# Part 6: THE ROW IS KEYABLE, AND A RECORDED READING SILENCES IT UNTIL EITHER SIDE MOVES.
#
# v0.290.0 corrected this row's remedy to say a register verdict clears it and left the
# mechanism inert: the code is not in ADJ_CODES, so no digest was published and no conforming
# record could be written. A corrected sentence in front of an inert mechanism reads as
# actionable, which is worse than the wrong sentence was.
#
# The suppression asserted here is NOT the one this arm deleted years ago. That one keyed on a
# declared `extends:`, which says nothing about whether core carries the body, and it removed
# true findings. This one keys on (entry blob + core target blob at theirs), which is a human
# having read the body, and it expires when either side moves. Arm 6c is that expiry, and
# without it 6b would be an exemption for the path rather than a record of a reading.
# =======================================================================================
REG="$CONS/_bmad-output/ai-dlc-update/layer-adjudication-register.jsonl"
mkdir -p "$(dirname "$REG")"
rerun() { ld_ip "$DIST" "$BASE" "$THEIRS" "$CONS" 2>/dev/null; }
tm_rows() { printf '%s\n' "$1" | awk -F'\t' '$1=="EXTENSION-TITLE-MATCHES-CORE"' | grep -c . ; }

CTL_OUT=""
BASE_ROWS="$(tm_rows "$OUT")"
DIG="$(detail 'MATCH\.md$' EXTENSION-TITLE-MATCHES-CORE | grep -oE 'subject_digest [0-9a-f]{40}' | awk '{print $2}' | head -1)"

# 6a. the row publishes a digest the operator can copy verbatim
if [ -n "$DIG" ]; then
  ok "the row publishes a subject_digest, so a conforming register record can be written at all"
else
  bad "the row publishes NO subject_digest — the remedy it prescribes is unwritable (the v0.290.0 defect)"
fi

if [ -z "$DIG" ] || [ "$BASE_ROWS" -lt 1 ]; then
  bad "FIXTURE BROKEN: no keyed title-match row to record against (rows=$BASE_ROWS)"
else
  # 6b. a recorded verdict silences THAT row and no other
  # `read` is the evidence a verdict clears on: a line of MATCH.md and a line of core's matched
  # `## Widget Handling` section at theirs, both the literal text this file seeded.
  READ_MATCH='"read":{"entry_line":"Consumer text under a heading that names core'"'"'s section.","core_line":"Core text for widget handling."}'
  printf '{"clause":"LC-E19","entry":"x","subject_digest":"%s","verdict":"still-additive","recorded_utc":"2026-08-07T00:00:00Z","reason":"read the body; augments",%s}\n' "$DIG" "$READ_MATCH" > "$REG"
  AFTER="$(rerun)"; A_ROWS="$(tm_rows "$AFTER")"
  if [ "$A_ROWS" -eq $((BASE_ROWS - 1)) ]; then
    ok "a recorded still-additive verdict silences exactly that row ($BASE_ROWS -> $A_ROWS), leaving the others"
  else
    bad "recording one verdict took the count $BASE_ROWS -> $A_ROWS; expected $((BASE_ROWS - 1))"
  fi

  # 6c. THE EXPIRY, and without it 6b is an exemption rather than a record. Move the entry;
  #     the digest changes and the row must come back with the SAME register in place.
  printf '\n<!-- entry edited after the verdict was recorded -->\n' >> "$CONS/.claude/skills/ai-dlc/extensions/MATCH.md"
  MOVED="$(rerun)"; M_ROWS="$(tm_rows "$MOVED")"
  if [ "$M_ROWS" -eq "$BASE_ROWS" ]; then
    ok "editing the entry re-arms the row with the verdict still on file — the digest is spent, not an exemption for the path"
  else
    bad "after editing the entry the count is $M_ROWS, expected $BASE_ROWS — a stale verdict is silencing a changed body"
  fi

  # 6d. CONTROL: a register holding a verdict for a DIFFERENT digest silences nothing.
  printf '{"clause":"LC-E19","entry":"x","subject_digest":"%s","verdict":"still-additive","recorded_utc":"2026-08-07T00:00:00Z","reason":"unrelated"}\n' \
    "0000000000000000000000000000000000000000" > "$REG"
  CTL="$(rerun)"; C_ROWS="$(tm_rows "$CTL")"; CTL_OUT="$CTL"
  if [ "$C_ROWS" -eq "$BASE_ROWS" ]; then
    ok "CONTROL: a verdict for an unrelated digest silences nothing — the match is on the digest, not on the register being non-empty"
  else
    bad "CONTROL: an unrelated verdict changed the count to $C_ROWS; the lookup is not keying on the digest"
  fi

  # 6e. THE SAME SUPPRESSION AT THE APPLY LEVEL (BL-714). apply.sh reads only layer-drift's
  #     output, so 6b-6d prove the lookup at the classifier and nothing proved the WORKLIST row
  #     the consumer actually sees. Control: another entry's row survives the same verdict.
  APPLY="$(dirname "$DRIFT")/apply.sh"
  if [ ! -f "$APPLY" ]; then
    bad "FIXTURE BROKEN: apply.sh is not beside layer-drift.sh, so the apply-level arm has no subject"
  else
    : > "$REG"
    # 6d's rerun is this exact state (entry edited at 6c, register not matching): reused, not re-driven.
    DIG3="$(printf '%s\n' "$CTL_OUT" | awk -F'\t' '$1=="EXTENSION-TITLE-MATCHES-CORE" && $2 ~ /MATCH\.md$/' | grep -oE 'subject_digest [0-9a-f]{40}' | awk '{print $2}' | head -1)"
    ap_n=0
    AP_OUT=/dev/null
    echo "HERMETIC-CONSUMED core/skills/ai-dlc-update/reconcile/apply.sh"
    # apply.sh runs IN PROCESS here: ap_ip is inproc_run of apl_main with nothing loaded (INPROC_LOADED empty, so the pass is
    # logged under apply.sh's own path and layer-drift's loaded set is stripped in the subshell), after an #inproc parent
    # marker naming apply.sh, so the layer-drift child apply.sh starts is covered by the nested row of cells.decl. The only
    # program starts are the two cli cells (cli-apply-pass, cli-apply-refuse), each compared byte for byte with the in-process answer.
    APN=0
    apl_mark() {
      [ -n "${FXCOUNT_LOG:-}" ] || return 0
      local p="$APPLY"; case "$p" in /*) ;; *) p="$PWD/$p" ;; esac
      printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$APN" "${FXCOUNT_PARENT:-}" "$p" 2>/dev/null >> "$FXCOUNT_LOG" || :
      export FXCOUNT_PARENT="i$$.$APN"
    }
    ap_ip() { APN=$((APN + 1)); ( INPROC_LOADED=""; apl_mark && inproc_run "$APPLY" apl_main "$@" ); }
    ap_prep() { # <dir> -> a fresh consumer copy there
      rm -rf "$1"; mkdir -p "$1" && cp -R "$CONS/." "$1/" || return 1
      mkdir -p "$1/.claude" && printf 'version: 1.0.0\ncommit: %s\n' "$BASE" > "$1/.claude/.ai-dlc-version"
    }
    ap_run() { # <apply.sh> <cell-id> -> sets AP_OUT; ONE apply run serves every count taken of that state
      # A FRESH DIRECTORY PER CALL: `cp -R` into an existing directory nests the tree and leaves the
      # stale register behind.
      local c; c="$(mktemp -d "$ROOT/ap.XXXXXX")" || { bad "FIXTURE BROKEN: cannot make an apply scratch dir"; return 2; }
      ap_prep "$c" || { bad "FIXTURE BROKEN: cannot copy the consumer for apply"; return 2; }
      ap_ip "$DIST" "$BASE" "$c" "$THEIRS" > "$c.out" 2>/dev/null
      AP_OUT="$c.out"
    }
    ap_count() { # <entry-regex> -> count of WORKLIST extension-title-match rows in AP_OUT
      awk -F'\t' -v e="$1" '$1=="WORKLIST" && $2=="extension-title-match" && $3 ~ e' "$AP_OUT" | grep -c . || true
    }
    verdict() { # <digest>
      printf '{"clause":"LC-E19","entry":"x","subject_digest":"%s","verdict":"still-additive","recorded_utc":"2026-08-07T00:00:00Z","reason":"read the body; augments",%s}\n' "$1" "$READ_MATCH" > "$REG"
    }
    if [ -z "$DIG3" ]; then
      bad "FIXTURE BROKEN: no keyed title-match row to record the apply-level verdict against"
    else
      : > "$REG"
      ap_run "$APPLY" ap-empty; E0="$(ap_count 'MATCH\.md$')"; F0="$(ap_count 'FRESH\.md$')"
      if [ "$E0" -eq 1 ] && [ "$F0" -ge 1 ]; then
        ok "apply-level PRECONDITION: with an empty register apply.sh emits the WORKLIST row for MATCH ($E0) and for the control FRESH ($F0)"
      else
        bad "apply-level PRECONDITION: empty register gave MATCH=$E0 FRESH=$F0 WORKLIST extension-title-match row(s), expected 1 and >=1"
      fi
      verdict "$DIG3"
      ap_run "$APPLY" ap-verdict; E1="$(ap_count 'MATCH\.md$')"; F1="$(ap_count 'FRESH\.md$')"
      if [ "$E1" -eq 0 ] && [ "$F1" -eq "$F0" ]; then
        ok "apply-level: a TITLE-clause verdict removes the WORKLIST extension-title-match row for MATCH (1 -> 0) and leaves the undisposed control FRESH ($F1)"
      else
        bad "apply-level: with MATCH's verdict recorded apply.sh emitted MATCH=$E1 FRESH=$F1 row(s), expected 0 and $F0"
      fi
      verdict "0000000000000000000000000000000000000000"
      ap_run "$APPLY" ap-spent; E2="$(ap_count 'MATCH\.md$')"
      if [ "$E2" -eq 1 ]; then
        ok "apply-level CONTROL: a verdict whose digest does not match (a spent verdict) re-emits the row"
      else
        bad "apply-level CONTROL: a mismatched-digest verdict left $E2 row(s), expected 1"
      fi
      # The CLI twins: one program start per distinct CLI outcome of apply.sh (a passing pull, a usage refusal), each on a
      # fresh copy at the SAME path as its in-process twin, compared on stdout, stderr and exit.
      ap_eq() { # <id> <args-kind: pull|usage>
        local id="$1" kind="$2" m d="$ROOT/ap-eq.$1"
        for m in ip cl; do
          if [ "$kind" = pull ]; then ap_prep "$d" || return 2; set -- "$DIST" "$BASE" "$d" "$THEIRS"; else set -- --bogus; fi
          if [ "$m" = ip ]; then ap_ip "$@" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
          else FXCELL="cli-apply-$id" bash "$APPLY" "$@" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"; fi
        done
        cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
      }
      : > "$REG"
      if ap_eq pass pull && [ "$(cat "$EQ/pass.ip.rc")" = 0 ] && grep -q '^WORKLIST' "$EQ/pass.ip.out"; then
        ok "apply-level cli-pass: the program's stdout, stderr and exit equal the in-process answer on a passing pull (rc 0, WORKLIST rows)"
      else
        bad "apply-level cli-pass: program and in-process apply.sh differ, or the pull carried no WORKLIST row ($(cat "$EQ/pass.ip.rc" 2>/dev/null) / $(cat "$EQ/pass.cl.rc" 2>/dev/null))"
      fi
      if ap_eq refuse usage && [ "$(cat "$EQ/refuse.ip.rc")" = 2 ] && [ -s "$EQ/refuse.ip.err" ]; then
        ok "apply-level cli-refuse: the program's stdout, stderr and exit equal the in-process answer on a usage refusal (rc 2, a message)"
      else
        bad "apply-level cli-refuse: program and in-process apply.sh differ, or the refusal is not rc 2 with a message ($(cat "$EQ/refuse.ip.rc" 2>/dev/null) / $(cat "$EQ/refuse.cl.rc" 2>/dev/null))"
      fi
    fi
  fi
fi


# =======================================================================================
# Part 7: `--list-adjudications` COVERS THIS ROW, WHICH IS NOT AT LEVEL ADJUDICATED.
#
# THE MEASUREMENT THIS ARM EXISTS FOR. On the reference consumer, 12 keyed subjects and only
# ONE of them is an `adj_check` row; the other eleven are this clause. LC-E19 keys on a digest
# while sitting at WARN, so a listing derived from the ADJUDICATED code set would have reported
# 1 of 12 and read like a complete answer. That is why the listing is sited on `adj_digest` —
# the one function every keyed row asks for its key — and this arm is what fails if anyone
# re-sites it on ADJ_CODES.
#
# AND THIS SITE HIDES ITS KEY HARDER THAN adj_check DOES. A recorded verdict there leaves the
# candidate row printing and only drops the blocking message; here the whole row is suppressed
# by the `continue` above, so the digest goes with it. Both register states are asserted.
# =======================================================================================
echo ""

# CONTROL FIRST, and this seed gives the sharpest form of it: the seeded contract is a stub
# carrying no clauses, so NOTHING is at level ADJUDICATED and the whole tier is inactive in this
# tree. A listing derived from the adjudicated code set could not name a single subject here.
# The reader's empty answer is corroborated against the contract's own text, because an empty
# answer from a broken reader would otherwise read the same.
# cli-codes: the --adjudicated-codes mode's outcome (exit 0, no stderr), its in-process answer the one this control reads.
if eqv cli-codes --adjudicated-codes "$DIST" "$THEIRS" && [ "$(cat "$EQ/cli-codes.cl.rc")" = 0 ] && [ ! -s "$EQ/cli-codes.cl.err" ]; then
  ok "cli-codes: the program answers --adjudicated-codes exactly as the in-process call does (stdout, stderr, exit 0)"
else bad "cli-codes: the program and the in-process call differ, or the outcome is not exit 0 with an empty stderr ($(eq_twin cli-codes))"; fi
adj_n="$(grep -c . "$EQ/cli-codes.ip.out")" || adj_n=0
lvl_adj="$(git -C "$DIST" show "$THEIRS:core/skills/ai-dlc/layer-contract.yaml" 2>/dev/null | grep -c 'level: ADJUDICATED')"
if [ "$lvl_adj" -ne 0 ]; then
  bad "CONTROL: the seeded contract now puts $lvl_adj clause(s) at ADJUDICATED. Part 7 was written against a stub contract with none, and the sharpest version of its assertion depends on that. Re-derive this arm against the new seed"
elif [ "$adj_n" -ne 0 ]; then
  bad "CONTROL: the seeded contract declares no ADJUDICATED clause and --adjudicated-codes answered with $adj_n code(s). The two disagree, so neither can be used as the control for what follows"
else
  ok "CONTROL: the seeded contract puts nothing at ADJUDICATED and --adjudicated-codes agrees — the adjudication tier is inactive in this tree, so a listing derived from it could name no subject at all"
fi

: > "$REG"
FRESH="$CTL_OUT"   # same dist/consumer state as 6d, register not matching: rows identical, so no fresh run
[ -n "$FRESH" ] || FRESH="$(rerun)"
DIG2="$(printf '%s\n' "$FRESH" | awk -F'\t' '$1=="EXTENSION-TITLE-MATCHES-CORE" && $2 ~ /MATCH\.md$/' \
        | grep -oE 'subject_digest [0-9a-f]{40}' | awk '{print $2}' | head -1)"
listing() { ld_ip --list-adjudications "$DIST" "$BASE" "$THEIRS" "$CONS" 2>/dev/null \
            | awk -F'\t' '$1=="ADJUDICABLE"{print $4}'; }

if [ -z "$DIG2" ]; then
  bad "FIXTURE BROKEN: no keyed title-match row to read a digest from, so Part 7 would assert against an empty key"
else
  # Every match below is a here-string against a variable, never a pipe into `grep -q`: under
  # pipefail the reader leaves at its first match and the pipeline answers with the writer's
  # EPIPE, so a MATCH reports as not-found once the upstream's remaining output clears the pipe
  # buffer. I54b holds the whole tree to that shape.
  # cli-list: the --list-adjudications outcome (exit 0, ADJUDICABLE rows, the summary line on stderr); its in-process
  # answer is LIST_OPEN, so the open listing costs no extra run.
  if eqv cli-list --list-adjudications "$DIST" "$BASE" "$THEIRS" "$CONS" && [ "$(cat "$EQ/cli-list.cl.rc")" = 0 ] \
     && grep -q '^ADJUDICABLE' "$EQ/cli-list.cl.out" && grep -q 'keyed subject(s)' "$EQ/cli-list.cl.err"; then
    ok "cli-list: the program lists the keyed subjects exactly as the in-process call does (stdout, stderr, exit 0)"
  else bad "cli-list: the program and the in-process call differ, or the outcome is not exit 0 with ADJUDICABLE rows and the summary line ($(eq_twin cli-list))"; fi
  LIST_OPEN="$(awk -F'\t' '$1=="ADJUDICABLE"{print $4}' "$EQ/cli-list.ip.out")"
  if grep -qxF -- "$DIG2" <<<"$LIST_OPEN"; then
    ok "the listing names this WARN-level row's subject — a listing derived from the ADJUDICATED code set would miss it, and on the reference consumer that is 11 of 12 subjects"
  else
    bad "the listing does not name this row's digest, so it is derived from the adjudicated code set rather than from adj_digest. Every clause that keys on a digest without sitting at ADJUDICATED is then invisible to the one reader built to show keys"
  fi

  printf '{"clause":"LC-E19","entry":"x","subject_digest":"%s","verdict":"still-additive","recorded_utc":"2026-08-07T00:00:00Z","reason":"read the body; augments","read":{"entry_line":"Consumer text under a heading that names core'"'"'s section.","core_line":"Core text for widget handling."}}\n' "$DIG2" > "$REG"
  TM_AFTER="$(printf '%s\n' "$(rerun)" | awk -F'\t' '$1=="EXTENSION-TITLE-MATCHES-CORE" && $2 ~ /MATCH\.md$/' | grep -c .)"
  if [ "$TM_AFTER" -ne 0 ]; then
    bad "PRECONDITION FAILED: the recorded verdict left $TM_AFTER such row(s), so the next assertion is not measuring the state in which this site's key disappears. Read arm 6b first"
  else
    ok "PRECONDITION: the recorded verdict suppresses the whole row here, taking the published digest with it"
  fi
  LIST_CLOSED="$(listing)"
  if grep -qxF -- "$DIG2" <<<"$LIST_CLOSED"; then
    ok "the listing still names that subject with the verdict recorded — the key survives the suppression that used to delete it"
  else
    bad "recording a verdict removed this subject from the listing. The key is again reachable only while the row prints, which for this clause means only while it is unadjudicated"
  fi
fi

# =======================================================================================
# Part 9: A MEMO THAT CANNOT SERVE ONE KEY REFUSES; IT NEVER MOVES THE SKELETON SET
#
# lib.sh's memo returns 125 when a cached listing, blob or status cannot be served. The skeleton
# derivation discarded it at the tree listing (`| grep '^core/' || true`), at the manifest read and
# at every rulebook blob, so ONE unreadable cached object changed which headings count as skeletal
# and the title arm moved at rc 0: measured on this world, the listing, the manifest or beta.md lost
# each added a FALSE row on `## Shared Skeleton`. The verdict schema lost emptied the vocabulary the
# same way. Each cell warms a memo, damages ONE key, and demands exit 1 with the memo named.
# =======================================================================================
LM0="$(mktemp -d "$ROOT/ltj-memo.XXXXXX")" || { echo "FIXTURE ERROR: cannot make the memo dir" >&2; exit 2; }
AI_DLC_RECONCILE_MEMO="$LM0" ld_ip "$DIST" "$BASE" "$THEIRS" "$CONS" > "$LM0.ctl" 2>/dev/null   # the ONE fill
# each damaged-key cell starts from a copy of the warm memo (cp -Rp keeps modes), not a fresh fill
ltj_memo_copy() { local m; m="$(mktemp -d "$ROOT/ltj-memo.XXXXXX")" || return 1; cp -Rp "$LM0/." "$m/" || return 1; printf '%s' "$m"; }
LM="$LM0"
AI_DLC_RECONCILE_MEMO="$LM" ld_ip "$DIST" "$BASE" "$THEIRS" "$CONS" > "$ROOT/lm.out" 2>/dev/null; lm_rc=$?
if [ "$lm_rc" = 0 ] && [ -s "$ROOT/lm.out" ] && cmp -s "$ROOT/lm.out" "$LM0.ctl"; then
  ok "Part 9 control: a warm memo HIT with nothing damaged reproduces the fill's rows at rc 0"
else
  bad "FIXTURE BROKEN — Part 9's warm memo hit did not reproduce its fill (rc=$lm_rc), so the damaged-key cells compare against nothing"
fi
for lm_cell in \
  "listing:t:${THEIRS}:-:c0:the tree listing at theirs" \
  "manifest:s:${THEIRS}:core%2Fskills%2Fai-dlc%2Fcore-manifest.md:cs:core-manifest.md at theirs" \
  "role-blob:s:${THEIRS}:core%2Fteam-roles%2Fbeta.md:c0:a rulebook role file at theirs" \
  "verdicts:s:${THEIRS}:core%2Fschemas%2Flayer-adjudication-register.json:c0:the verdict schema at theirs"; do
  IFS=: read -r lm_id lm_cls lm_ref lm_path lm_mode lm_what <<EOF
$lm_cell
EOF
  LM="$(ltj_memo_copy)" || { bad "FIXTURE BROKEN — Part 9 cell $lm_id could not copy the warm memo"; continue; }
  lm_n=0
  if [ "$lm_cls" = t ]; then set -- "$LM"/"t "*" ${lm_ref}"*.s; else set -- "$LM"/"s "*" ${lm_ref}"*":${lm_path}.s"; fi
  for lm_f in "$@"; do
    [ -f "$lm_f" ] || continue
    lm_k="${lm_f%.s}"; lm_n=$((lm_n + 1))
    case "$lm_mode" in c0) chmod 000 "$lm_k.c" ;; cs) : > "$lm_k.s"; : > "$lm_k.c" ;; esac
  done
  if [ "$lm_n" -ne 1 ]; then
    bad "FIXTURE BROKEN — Part 9 cell $lm_id found $lm_n memo key(s), not 1; the memo key grammar moved"
    continue
  fi
  AI_DLC_RECONCILE_MEMO="$LM" ld_ip "$DIST" "$BASE" "$THEIRS" "$CONS" > "$ROOT/lm.out" 2> "$ROOT/lm.err"; lm_rc=$?
  chmod -R u+rw "$LM" 2>/dev/null
  if [ "$lm_rc" = 1 ] && grep -qF 'could not be served by the reconcile memo' "$ROOT/lm.err" \
     && ! grep -q 'shared skeleton' "$ROOT/lm.out"; then
    ok "Part 9 $lm_id: $lm_what the memo cannot serve REFUSES rc 1, the memo named, no skeleton row"
  else
    bad "Part 9 $lm_id: $lm_what the memo cannot serve gave rc=$lm_rc, $(grep -c . "$ROOT/lm.out") row(s), $(grep -c 'shared skeleton' "$ROOT/lm.out") skeleton row(s) — a lost cached object moved the rows"
  fi
done

# --- the two refusing cli cells, and the discrimination over all five --------------------------------------------
if eqv cli-refuse "$DIST" "$BASE" no-such-ref-ltj "$CONS" && [ "$(cat "$EQ/cli-refuse.cl.rc")" = 1 ] && [ ! -s "$EQ/cli-refuse.cl.out" ] \
   && grep -q "^layer-drift: REFUSED — theirs ref 'no-such-ref-ltj'" "$EQ/cli-refuse.cl.err"; then
  ok "cli-refuse: the program refuses an unresolvable theirs ref exactly as the in-process call does (stdout, stderr, exit 1)"
else bad "cli-refuse: the program and the in-process call differ, or the outcome is not exit 1 with the REFUSED line ($(eq_twin cli-refuse))"; fi
if eqv cli-usage "$DIST" && [ "$(cat "$EQ/cli-usage.cl.rc")" = 2 ] && [ ! -s "$EQ/cli-usage.cl.out" ] \
   && grep -q '^usage: layer-drift.sh ' "$EQ/cli-usage.cl.err"; then
  ok "cli-usage: the program refuses a wrong argument count exactly as the in-process call does (stdout, stderr, exit 2)"
else bad "cli-usage: the program and the in-process call differ, or the outcome is not exit 2 with the usage line ($(eq_twin cli-usage))"; fi
if [ "$(for c in rows codes list refuse usage; do printf '%s %s\n' "$(cat "$EQ/cli-$c.cl.rc" 2>/dev/null)" "$(cat "$EQ/cli-$c.cl.out" "$EQ/cli-$c.cl.err" 2>/dev/null | cksum)"; done | sort -u | grep -c .)" = 5 ]; then
  ok "cli cells discriminate: the five outcomes give five different (exit, output) pairs"
else bad "cli cells do not discriminate: two of the five cli outcomes gave the same exit and output"; fi

echo ""
report_end layer-title-join
