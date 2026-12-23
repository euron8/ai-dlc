#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# check5-anchor-base — the prior-sprint audit anchor: its ONE resolver, and both its callers.
#
# ORIGINALLY: prove mandatory-rules Check 5 FIRES at retro time by diffing from the prior-sprint
# audit-anchor SHA, not main..HEAD (which is empty on a retro branch cut from main after the
# sprint merged — the CANNOT-FIRE bug), and that removing the anchor base reintroduces the SKIP.
#
# THE DEFECT THAT EXISTS TO CATCH. Check 5 diffed main..HEAD. At retro time the sprint's web/**
# changes are ancestors of main, so main..HEAD is empty and Check 5 SKIPped every sprint — a check
# that cannot fire reads exactly like one that passed. The fix resolves the base from
# audit-anchors.md's prior-sprint SHA so [anchor..HEAD] is the sprint's real change set. The
# scenario below has the web change ALREADY merged to main (main..HEAD empty), so only the anchor
# base can see it.
#
# NOW ALSO: the resolution itself. gate-validation Check 18 stated the same predicate in prose —
# "resolve <prior_sprint_sha> from the most recent prior sprint entry (current sprint number minus
# one); if absent the gate FAILS CLOSED" — and shipped no program, so an agent performed it by
# reading a paragraph at every sprint-review gate while an awk in validate-mandatory-rules.sh did
# the same job in a copy no gate could reach. `validate-audit-anchors.sh --prior-sprint-sha` is now
# the single home. Assertions 4+ drive it directly; assertions 1-3 are unchanged and now pass
# THROUGH it, which is what makes the two callers one behaviour rather than two.
#
# EVERY ARM IS ASSERTED ON ITS OWN WORDING. The four failure causes — no entries, no entry for the
# prior sprint, a PENDING placeholder, a sha that does not resolve — all exit 1 and would all match
# a grep for "FAIL". A resolver that collapses two of them into one is exactly what this catches.
#
# AND SINCE close_reason: a sprint can now close without a retro-PR merge, anchored at the commit it
# stopped at. Two questions follow, and the second is the one worth the arms: does the resolver
# resolve through such a record and SAY it is not a merge base, and did giving a closed sprint an
# anchor give any sprint a way past one. The C token answers the first; X and PC answer the second
# by asserting the gate stays shut AND no sha reaches stdout — the thing the caller consumes.
set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$HERE/../../.." 2>/dev/null && pwd || true)"

# Both layouts, never by hop count: core/scripts + core/schemas upstream, scripts/ai-dlc +
# .claude/schemas in a consumer.
if   [ -n "$ROOT" ] && [ -f "$ROOT/core/scripts/validate-mandatory-rules.sh" ]; then
  VMR="$ROOT/core/scripts/validate-mandatory-rules.sh"
  VAA="$ROOT/core/scripts/validate-audit-anchors.sh"
  SCHEMA="$ROOT/core/schemas/audit-anchors.json"
elif [ -n "$ROOT" ] && [ -f "$ROOT/scripts/ai-dlc/validate-mandatory-rules.sh" ]; then
  VMR="$ROOT/scripts/ai-dlc/validate-mandatory-rules.sh"
  VAA="$ROOT/scripts/ai-dlc/validate-audit-anchors.sh"
  SCHEMA="$ROOT/.claude/schemas/audit-anchors.json"
else
  echo "FIXTURE ERROR: validate-mandatory-rules.sh not found in either layout" >&2
  exit 2
fi
[ -f "$VAA" ]    || { echo "FIXTURE ERROR: validate-audit-anchors.sh not found beside it" >&2; exit 2; }
[ -f "$SCHEMA" ] || { echo "FIXTURE ERROR: audit-anchors.json not found at $SCHEMA" >&2; exit 2; }
command -v git >/dev/null 2>&1 || { echo "FIXTURE ERROR: git not on PATH" >&2; exit 2; }
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

WORK="$(mktemp -d)" || { echo "FIXTURE ERROR: mktemp failed" >&2; exit 2; }
WORK="$(cd "$WORK" && pwd)"
trap 'rm -rf "$WORK"' EXIT

# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE ERROR: lib/report.sh not found" >&2; exit 2; }

# THE SUBJECTS ARE DRIVEN IN PROCESS (BL-878). A present subject with neither its `<p>_main() {` line nor the column-0 source
# guard predates the wrap, and sourcing it would run its whole body: SKIP on a consumer, FIXTURE BROKEN in the
# distribution (fx_skip_exit). Exactly one half is a respelled subject this fixture cannot drive, which FAILS.
# shellcheck source=/dev/null
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }
wrap_halves() { # wrap_halves <file> <entry> -> "<def><guard>" (1 present, 0 absent); exit 2 on an unreadable file
  local d=0 g=0 x
  grep -qxF "$2() {" "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || d=1
  grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$1"; x=$?
  [ "$x" -le 1 ] || { echo "FIXTURE ERROR: cannot read $1 (grep exit $x) -- an unreadable subject is not one that predates the wrap" >&2; exit 2; }
  [ "$x" -ne 0 ] || g=1
  printf '%s%s' "$d" "$g"
}
_mh="$(wrap_halves "$VMR" vmr_main)" || exit 2
_ah="$(wrap_halves "$VAA" vaa_main)" || exit 2
for _h in "$_mh $VMR" "$_ah $VAA"; do
  case "$_h" in
    01\ *|10\ *) bad "${_h#* } carries one half of the in-process wrap (entry line, column-0 source guard: ${_h%% *}) -- a respelled subject this fixture cannot drive"
                 report_end check5-anchor-base ;;
  esac
done
for _h in "$_mh $VMR" "$_ah $VAA"; do
  case "$_h" in
    11\ *) : ;;
    *) echo "SKIP: check5-anchor-base: ${_h#* } predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  esac
done
# Consumed only past the gate: a SKIP above prints no consumed line, so the runner records PENDING, never a pass.
echo "HERMETIC-CONSUMED core/scripts/validate-mandatory-rules.sh"
echo "HERMETIC-CONSUMED core/scripts/validate-audit-anchors.sh"
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }

# Isolated toolchain dir, laid out as the install it stands for: the real validators + no-op sibling stubs so Checks 1/2 do
# not interfere with the Check 5 line we read. Check 5 reads audit-anchors/gate-log/git from CWD. The schema sits where
# validate-audit-anchors.sh finds it from its own directory in that layout.
if [ "$VMR" = "$ROOT/core/scripts/validate-mandatory-rules.sh" ]; then
  BIN="$WORK/core/scripts"
  SCH="$WORK/core/schemas"
  NODELEG="$WORK/nodeleg/core/scripts"
else
  BIN="$WORK/scripts/ai-dlc"
  SCH="$WORK/.claude/schemas"
  NODELEG="$WORK/nodeleg/scripts/ai-dlc"
fi
mkdir -p "$BIN" "$SCH"
cp "$VMR" "$BIN/validate-mandatory-rules.sh"
cp "$VAA" "$BIN/validate-audit-anchors.sh"
cp "$SCHEMA" "$SCH/audit-anchors.json"
printf '#!/bin/bash\nexit 0\n' > "$BIN/validate-retro-evidence.sh"
printf '#!/bin/bash\nexit 0\n' > "$BIN/validate-cycle-commits.sh"
chmod +x "$BIN/validate-retro-evidence.sh" "$BIN/validate-cycle-commits.sh"

# vmr <pass id> <copy> [args...] and vaa <copy> [args...]: the answer `bash <copy> <args>` gives, in process, logged under
# the installed program. A mandatory-rules pass starts validate-audit-anchors.sh as a child, so under a counted run each
# pass first logs one `#inproc` row and exports its id as FXCOUNT_PARENT, inside the pass's own subshell: the nested row in
# cells.decl covers the child through it. Every pass takes a DIFFERENT id, spelled at its call site, because a counter
# would be lost in the `$( )` the callers sit in. inproc_run's own exits (125, 126, 127) are the harness failing, never a
# refusal: each leaves a line in $WORK/.broken and the fixture ends FIXTURE BROKEN on it.
vmr() {
  local id="$1" copy="$2" r; shift 2
  ( [ -z "${FXCOUNT_LOG:-}" ] || {
      printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$id" "${FXCOUNT_PARENT:-}" "$VMR" 2>/dev/null >> "$FXCOUNT_LOG" || :
      export FXCOUNT_PARENT="i$$.$id"; }
    INPROC_LOADED="$VMR"; inproc_run "$copy" vmr_main "$@" ); r=$?
  case "$r" in 125|126|127) echo "vmr $id $* -> exit $r" >> "$WORK/.broken" ;; esac
  return "$r"
}
vaa() {
  local copy="$1" r; shift
  ( INPROC_LOADED="$VAA"; inproc_run "$copy" vaa_main "$@" ); r=$?
  case "$r" in 125|126|127) echo "vaa $* -> exit $r" >> "$WORK/.broken" ;; esac
  return "$r"
}

cd "$WORK" || exit 2
git -c init.defaultBranch=main init -q . 2>/dev/null || { echo "FIXTURE ERROR: git init failed" >&2; exit 2; }
git config user.email f@example.com; git config user.name Fixture; git config commit.gpgsign false
mkdir -p _bmad-output/implementation-artifacts

echo "seed" > seed.txt; git add -A && git commit -q -m "prior sprint boundary"; git branch -M main
PRIOR_SHA="$(git rev-parse HEAD)"

# The sprint's web change, merged to main (so main..HEAD will be empty on the retro branch).
mkdir -p web/src; echo "console.log('ui')" > web/src/app.js
git add -A && git commit -q -m "Sprint 900 web change"

# audit-anchors.md: prior sprint 899 -> the boundary SHA (mandatory-rules reads PRIOR_SPRINT = 899).
printf -- '- sprint: 899\n  sha: %s\n- sprint: 900\n  sha: <PENDING-S900-RETRO>\n' "$PRIOR_SHA" \
  > _bmad-output/audit-anchors.md

# Retro branch == main tip: main..HEAD is empty; PRIOR_SHA..HEAD carries the web change.
git checkout -q -b ai-dlc/retro/sprint-900

GATE_LOG="_bmad-output/implementation-artifacts/gate-log.md"
write_gatelog() {  # <notes-cell>
  printf '## Gate Log: Sprint 900\n\n| Gate | Result | Notes |\n|------|--------|-------|\n| Deploy Status Report | PASS | %s |\n' "$1" > "$GATE_LOG"
}
check5_line() { ( cd "$WORK" && vmr "$2" "$1" 900 2>/dev/null ) | grep -i 'CHECK 5:' | head -1; }  # <script> <pass id>

echo "check5-anchor-base"

# --- 1. web changed (anchor base) + NO visual evidence -> Check 5 FIRES and FAILs ---
write_gatelog "deploy completed"
L="$(check5_line "$BIN/validate-mandatory-rules.sh" fires)"
if grep -qi 'CHECK 5: FAIL' <<<"$L"; then
  ok "fires and FAILs on a web/** change with no visual evidence (main..HEAD would have SKIPped)"
else
  bad "Check 5 did not fire+FAIL — got: ${L:-<no CHECK 5 line>}"
fi

# --- 2. web changed + USER-CONFIRMED -> Check 5 PASS --------------------------
write_gatelog "USER-CONFIRMED visual verification captured"
L="$(check5_line "$BIN/validate-mandatory-rules.sh" confirmed)"
if grep -qi 'CHECK 5: PASS' <<<"$L"; then
  ok "PASSes with USER-CONFIRMED evidence in the sprint gate-log section"
else
  bad "Check 5 did not PASS with evidence — got: ${L:-<no CHECK 5 line>}"
fi

# --- 3b. the caller DELEGATES: with the resolver removed, Check 5 says so by name ---
# The awk this replaced lived inside validate-mandatory-rules.sh, so a "delegation" that quietly
# kept a local copy would pass assertions 1-3 unchanged. This is the arm that distinguishes them.
mkdir -p "$NODELEG"
cp "$BIN/validate-mandatory-rules.sh" "$BIN/validate-retro-evidence.sh" \
   "$BIN/validate-cycle-commits.sh" "$NODELEG/"
write_gatelog "deploy completed"
L="$(check5_line "$NODELEG/validate-mandatory-rules.sh" nodeleg)"
if grep -qi 'CHECK 5: SKIP' <<<"$L" && grep -qi 'validate-audit-anchors.sh not found' <<<"$L"; then
  ok "Check 5 resolves the base THROUGH validate-audit-anchors.sh — removing it SKIPs by name, no local fallback"
else
  bad "Check 5 still resolved a base with validate-audit-anchors.sh absent — the awk was not retired. Got: ${L:-<no CHECK 5 line>}"
fi

# ============================================================================
# The resolver itself. Five arms, four causes plus the usage/absence separation.
#
# EACH ARM GETS ITS OWN SCENARIO FILE, chosen so that the minus-one is NOT the thing that
# distinguishes it. Reusing one file made the off-by-one fail three arms at once, which is
# entanglement: two failures mean one of the assertions is vacuous.
# ============================================================================
printf -- '- sprint: 899\n  sha: %s\n- sprint: 900\n  sha: <PENDING-S900-RETRO>\n' "$PRIOR_SHA" > "$WORK/good.md"
printf -- '- sprint: 900\n  sha: PENDING\n- sprint: 901\n  sha: <PENDING-S901-RETRO>\n'          > "$WORK/pending.md"
printf -- '- sprint: 500\n  sha: %s\n' "$PRIOR_SHA"                                             > "$WORK/noentry.md"
printf -- '- sprint: 899\n  sha: deadbeefdeadbeefdeadbeefdeadbeefdeadbeef\n- sprint: 900\n  sha: deadbeefdeadbeefdeadbeefdeadbeefdeadbeef\n' > "$WORK/unresolved.md"

# --- CLOSE RECORDS ------------------------------------------------------------------------
# A sprint reset or abandoned after consuming its number reaches no retro and no merge SHA, so it
# used to leave a HOLE and the next sprint's Check 18 failed closed on it. `close_reason` gives that
# sprint a real anchor — the commit it stopped at. The resolver has to resolve through one AND say
# so, because an operator reading an audit window cannot otherwise tell a merge base from a
# stopped-at base.
#
# BOTH close files carry the SAME reason and the SAME sha at sprint N-1 and N, deliberately: the
# minus-one is arm 4's R token to own, and a close arm that also moved under the off-by-one
# would make one of the two vacuous. Two files with DIFFERENT reasons, because a NOTE that named a
# hardcoded word would satisfy a single one.
printf -- '- sprint: 949\n  sha: %s\n  close_reason: reset\n- sprint: 950\n  sha: %s\n  close_reason: reset\n' \
  "$PRIOR_SHA" "$PRIOR_SHA" > "$WORK/close-reset.md"
printf -- '- sprint: 959\n  sha: %s\n  close_reason: abandoned\n- sprint: 960\n  sha: %s\n  close_reason: abandoned\n' \
  "$PRIOR_SHA" "$PRIOR_SHA" > "$WORK/close-abandoned.md"

# --- THE ANTI-EXEMPTION FILES -------------------------------------------------------------
# The whole risk in this change is that a way to anchor a closed sprint becomes a way PAST the
# anchor. Both files are shaped so that the only difference from a resolvable one is the thing that
# must NOT be waived, and both are asserted on stdout being EMPTY as well as a non-zero exit: the
# gate consumes the printed sha, so "it complained and printed one anyway" is the failure that
# matters. Asserting emptiness rather than the message is also what keeps these two out of the
# no-entry and placeholder arms' territory — those own the WORDING; these own the fail-closed.
printf -- '- sprint: 800\n  sha: %s\n  close_reason: reset\n- sprint: 801\n  sha: %s\n  close_reason: abandoned\n' \
  "$PRIOR_SHA" "$PRIOR_SHA" > "$WORK/close-noentry.md"
printf -- '- sprint: 979\n  sha: <PENDING-S979-RETRO>\n  close_reason: reset\n- sprint: 980\n  sha: <PENDING-S980-RETRO>\n  close_reason: reset\n' \
  > "$WORK/close-pending.md"

# battery <script> -> five space-separated tokens, one per arm. Each token is asserted on its own.
battery() {
  local S="$1" out rc t
  t=""

  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha good.md 900 ) 2>/dev/null )"; rc=$?
  if [ "$rc" -eq 0 ] && [ "$out" = "$PRIOR_SHA" ]; then t="R:sha"; else t="R:no"; fi

  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha noentry.md 902 ) 2>&1 >/dev/null )"; rc=$?
  if [ "$rc" -ne 0 ] && grep -q 'no entry for sprint' <<<"$out"; then t="$t N:named"; else t="$t N:no"; fi

  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha pending.md 901 ) 2>&1 >/dev/null )"; rc=$?
  if [ "$rc" -ne 0 ] && grep -q 'placeholder' <<<"$out"; then t="$t P:named"; else t="$t P:no"; fi

  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha unresolved.md 900 ) 2>&1 >/dev/null )"; rc=$?
  if [ "$rc" -ne 0 ] && grep -q 'does not resolve to a commit' <<<"$out"; then t="$t U:named"; else t="$t U:no"; fi

  ( cd "$WORK" && vaa "$S" --prior-sprint-sha good.md not-a-number ) >/dev/null 2>&1; rc=$?
  if [ "$rc" -eq 2 ]; then t="$t A:usage"; else t="$t A:$rc"; fi

  # C — resolves THROUGH a close record and NAMES the reason on stderr. Both reasons, from two
  # files, so the NOTE is proven to be read from the entry rather than printed from one spelling.
  local c1 c2
  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha close-reset.md 950 ) 2>"$WORK/cr.err" )"; rc=$?
  c1=no; if [ "$rc" -eq 0 ] && [ "$out" = "$PRIOR_SHA" ] && grep -q 'close_reason: reset' "$WORK/cr.err"; then c1=yes; fi
  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha close-abandoned.md 960 ) 2>"$WORK/ca.err" )"; rc=$?
  c2=no; if [ "$rc" -eq 0 ] && [ "$out" = "$PRIOR_SHA" ] && grep -q 'close_reason: abandoned' "$WORK/ca.err"; then c2=yes; fi
  if [ "$c1$c2" = "yesyes" ]; then t="$t C:noted"; else t="$t C:$c1$c2"; fi

  # X — THE ANTI-EXEMPTION ARM. Close records are present in the file; the PRIOR sprint still has
  # none. The gate must stay closed and no sha may reach stdout. A fix that let a nearby close
  # record stand in for a missing one would pass every other arm here.
  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha close-noentry.md 803 ) 2>/dev/null )"; rc=$?
  if [ "$rc" -ne 0 ] && [ -z "$out" ]; then t="$t X:closed"; else t="$t X:open"; fi

  # PC — the same question for the OTHER half of the fail-closed rule: an entry that carries a
  # close_reason and a PENDING sha is still a hole. `close_reason` says why the anchor is not a
  # merge SHA; it never says the anchor may be absent.
  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha close-pending.md 980 ) 2>/dev/null )"; rc=$?
  if [ "$rc" -ne 0 ] && [ -z "$out" ]; then t="$t PC:closed"; else t="$t PC:open"; fi

  printf '%s' "$t"
}

EXPECTED="R:sha N:named P:named U:named A:usage C:noted X:closed PC:closed"

# --- 4. the shipping resolver answers all five arms --------------------------
GOT="$(battery "$BIN/validate-audit-anchors.sh")"
if [ "$GOT" = "$EXPECTED" ]; then
  ok "--prior-sprint-sha: resolves sprint N-1 (through a close record too, naming its reason), names each of no-entry / placeholder / unresolvable separately, keeps a wrong argument at exit 2, and stays CLOSED with no sha on stdout when the prior sprint has no entry or only a PENDING one"
else
  bad "--prior-sprint-sha battery: expected [$EXPECTED], got [$GOT]"
fi

# --- 5. it reports what it scanned -------------------------------------------
# A resolution that found its answer in an empty file would otherwise print what a real one prints.
CNT="$( ( cd "$WORK" && vaa "$BIN/validate-audit-anchors.sh" --prior-sprint-sha good.md 900 ) 2>&1 >/dev/null )"
if grep -q 'scanned 2 entries' <<<"$CNT" && grep -q 'sprint 899' <<<"$CNT"; then
  ok "--prior-sprint-sha reports its counts: how many entries it scanned and which sprint it matched"
else
  bad "--prior-sprint-sha resolved without saying what it looked at — got: ${CNT:-<nothing on stderr>}"
fi

# ============================================================================
# CONTIGUITY BELOW THE PRIOR SPRINT (BL-007). The resolution is a 1-deep link, so a hole at N-2 or
# older used to be invisible. It is now a `PENDING — contiguity` line on stderr and NOTHING ELSE:
# the anchor resolved, both callers read non-zero as "did not resolve", and consumer chains already
# carry historical holes. So every arm asserts exit 0 AND the sha on stdout as well as the line.
#
# THREE WORLDS, one token each:
#   g  sprints 10 and 12, asking for 13. The motivating case: 12 resolves, 11 is missing.
#   q  THE NEAR-MISS: 10, 12, 11 in that ORDER, asking for 13. No hole, but out of order, which
#      is the property an adjacency scan would key on — real chains append 267 before 266.
#   s  THE SEAM: live 12, 13 and a sibling -archive.md holding 7, 9, 10, asking for 14. Sprint 11
#      was pruned out of the live file's range, so a floor taken from the live file alone misses
#      it; sprint 8 is a hole INSIDE the archive, which is a write-only sink and must not be named.
# ============================================================================
printf -- '- sprint: 10\n  sha: %s\n- sprint: 12\n  sha: %s\n' "$PRIOR_SHA" "$PRIOR_SHA" > "$WORK/gap.md"
printf -- '- sprint: 10\n  sha: %s\n- sprint: 12\n  sha: %s\n- sprint: 11\n  sha: %s\n' \
  "$PRIOR_SHA" "$PRIOR_SHA" "$PRIOR_SHA" > "$WORK/nogap.md"
printf -- '- sprint: 12\n  sha: %s\n- sprint: 13\n  sha: %s\n' "$PRIOR_SHA" "$PRIOR_SHA" > "$WORK/seam.md"
printf -- '# Audit Anchors — Archive\n\n```yaml\n- sprint: 7\n  sha: %s\n- sprint: 9\n  sha: %s\n- sprint: 10\n  sha: %s\n```\n' \
  "$PRIOR_SHA" "$PRIOR_SHA" "$PRIOR_SHA" > "$WORK/seam-archive.md"

contig_battery() {  # <script> -> "G:<g><q><s>", each y or n
  local S="$1" out rc g=n q=n s=n
  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha gap.md 13 ) 2>"$WORK/cg.err" )"; rc=$?
  if [ "$rc" -eq 0 ] && [ "$out" = "$PRIOR_SHA" ] \
     && grep -q 'PENDING — contiguity: no entry for 1 sprint(s) between 10 and prior 12: 11\.' "$WORK/cg.err"; then g=y; fi
  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha nogap.md 13 ) 2>"$WORK/cq.err" )"; rc=$?
  if [ "$rc" -eq 0 ] && [ "$out" = "$PRIOR_SHA" ] && grep -q 'prior-sprint-sha OK' "$WORK/cq.err" \
     && ! grep -q 'contiguity' "$WORK/cq.err"; then q=y; fi
  out="$( ( cd "$WORK" && vaa "$S" --prior-sprint-sha seam.md 14 ) 2>"$WORK/cs.err" )"; rc=$?
  if [ "$rc" -eq 0 ] && [ "$out" = "$PRIOR_SHA" ] \
     && grep -q 'PENDING — contiguity: no entry for 1 sprint(s) between 11 and prior 13: 11\.' "$WORK/cs.err"; then s=y; fi
  printf 'G:%s%s%s' "$g" "$q" "$s"
}
CONTIG_EXPECTED="G:yyy"

CG="$(contig_battery "$BIN/validate-audit-anchors.sh")"
if [ "$CG" = "$CONTIG_EXPECTED" ]; then
  ok "--prior-sprint-sha names a hole older than the prior sprint as PENDING on stderr, keeps exit 0 and the sha on stdout, stays quiet on an out-of-order chain with no hole, and sees a hole at the live/archive seam without indicting the archive's own history"
else
  bad "--prior-sprint-sha contiguity battery: expected [$CONTIG_EXPECTED], got [$CG]"
fi

# ============================================================================
# THE TEST-ONLY CARVE-OUT. Check 5 fires on ANY web/** member of the diff, so a sprint whose
# entire web/** change is one test file — no source, no rendering — FAILed for want of visual
# evidence of a rendering that did not change. The consumer that filed it had exactly one changed
# file, a `.test.jsx` beside its component.
#
# SIX WORLDS, and the three that matter are the ones a WRONG fix passes:
#
#   H  a helper under a tests dir with NO suffix. A directory-keyed rule acquits it; it is source,
#      and Check 5 must still fire. This is the seed that catches the directory rule, and the
#      consumer corpus has exactly one such file.
#   E  an e2e `.spec.` under `web/tests/e2e/`. THE ACQUITTAL PROBE, and it is asserted as a SKIP:
#      the suffix rule DOES acquit an all-e2e diff. That is stated as a decision, not hidden —
#      what a directory rule would additionally acquit is every source file that happens to live
#      under such a directory, which is strictly worse. See the report below.
#   B  twenty-one test files and ONE source file, sorted so the source falls past position 20.
#      The emptiness test the carve-out was grafted onto carried a `| head -20`, which answers
#      the "is it empty" question correctly and the "is EVERY member a test" question WRONGLY.
#
# M is the ALL-not-ANY arm and it is the one this whole change turns on: one test file beside one
# source file must still FIRE. N is the pre-existing no-web/** skip, asserted on its own wording so
# a collapse of the two skip reasons into one is visible.
# ============================================================================
c5_world() {  # <branch-suffix> <file>...  — a tree whose PRIOR_SHA..HEAD is exactly these files
  local tag="$1"; shift
  ( cd "$WORK" && git checkout -q -B "c5w-$tag" "$PRIOR_SHA" ) || return 1
  local f
  for f in "$@"; do
    ( cd "$WORK" && mkdir -p "$(dirname "$f")" && printf 'x\n' > "$f" )
  done
  # `git add -- "$@"`, NEVER `git add -A`. Measured while building this: an `-A` swept the
  # UNTRACKED audit-anchors.md and gate-log.md into the world's commit, and the next world's
  # `checkout PRIOR_SHA` then DELETED both — every later world reported
  # "cannot resolve diff base", which reads as the carve-out having broken the anchor resolution
  # rather than as the harness eating its own inputs.
  if [ "$#" -gt 0 ]; then
    ( cd "$WORK" && git add -- "$@" && git commit -q -m "world $tag" ) || return 1
  fi
  # Recreated per world rather than assumed: the directory is empty in PRIOR_SHA's tree, so git
  # does not carry it, and a world that inherited a previous world's gate-log asserts nothing.
  mkdir -p "$WORK/_bmad-output/implementation-artifacts"
  printf -- '- sprint: 899\n  sha: %s\n- sprint: 900\n  sha: <PENDING-S900-RETRO>\n' "$PRIOR_SHA" \
    > "$WORK/_bmad-output/audit-anchors.md"
  write_gatelog "deploy completed"   # no visual evidence: a firing Check 5 FAILs
}

# battery5 <script> -> six tokens. Each token is asserted on its own.
battery5() {
  local S="$1" L t=""

  c5_world testonly web/src/components/PositionRangeGauge.test.jsx
  L="$(check5_line "$S" testonly)"
  case "$L" in
    *"SKIP (test-only"*) t="T:skip-named" ;;
    *SKIP*)              t="T:skip-unnamed" ;;
    *FAIL*)              t="T:FAIL" ;;
    *)                   t="T:none" ;;
  esac

  c5_world mixed web/src/components/PositionRangeGauge.test.jsx web/src/components/PositionRangeGauge.jsx
  L="$(check5_line "$S" mixed)"
  case "$L" in *FAIL*) t="$t M:fires" ;; *SKIP*) t="$t M:SKIPPED" ;; *) t="$t M:none" ;; esac

  c5_world e2e web/tests/e2e/navigation.spec.js
  L="$(check5_line "$S" e2e)"
  case "$L" in
    *"SKIP (test-only"*) t="$t E:skip" ;;
    *SKIP*)              t="$t E:skip-other" ;;
    *FAIL*)              t="$t E:fires" ;;
    *)                   t="$t E:none" ;;
  esac

  c5_world noweb docs/notes.md
  L="$(check5_line "$S" noweb)"
  case "$L" in
    *"no web/** file changes"*) t="$t N:noweb" ;;
    *SKIP*)                     t="$t N:skip-other" ;;
    *)                          t="$t N:none" ;;
  esac

  c5_world helper web/src/tests/contract/helpers.js
  L="$(check5_line "$S" helper)"
  case "$L" in *FAIL*) t="$t H:fires" ;; *SKIP*) t="$t H:SKIPPED" ;; *) t="$t H:none" ;; esac

  # P — a web file at the TOP LEVEL of web/, under neither src/ nor tests/. Every other world's
  # files sit under one of those two, so the bare `web/**` glob in the pathspec is asserted by
  # nothing without this: narrowing the pathspec to two globs returns an EMPTY diff, and Check 5
  # then reports "no web/** file changes" — a SKIP that reads exactly like a sprint with no web
  # work. Asserted on the FAIL, because the narrowed form's answer is a skip.
  c5_world toplevel web/index.html
  L="$(check5_line "$S" toplevel)"
  case "$L" in *FAIL*) t="$t P:fires" ;; *SKIP*) t="$t P:SKIPPED" ;; *) t="$t P:none" ;; esac

  # R — a source file RENAMED to a test-suffixed name. git detects renames by default and
  # enumerates the pair as ONE line, the test path, so a diff that DELETED a rendered component
  # reads as test-only. `--no-renames` is what makes both paths appear and the check fire.
  #
  # THE SOURCE FILE MUST EXIST AT THE DIFF BASE, which is what makes this world's anchor its own.
  # Seeded and renamed inside one range, the base never held the source, the range is a bare ADD
  # of the test path, and the world asserts nothing — it would be green under both spellings. So
  # the anchor is REWRITTEN to the commit that added the source, and the rename is the only thing
  # in the range.
  c5_world renamesrc web/src/components/Gauge.jsx
  local rbase
  rbase="$( cd "$WORK" && git rev-parse HEAD )"
  ( cd "$WORK" && git mv web/src/components/Gauge.jsx web/src/components/Gauge.test.jsx \
      && git commit -q -m "rename a source file to a test name" ) >/dev/null 2>&1
  printf -- '- sprint: 899\n  sha: %s\n- sprint: 900\n  sha: <PENDING-S900-RETRO>\n' "$rbase" \
    > "$WORK/_bmad-output/audit-anchors.md"
  L="$(check5_line "$S" renamed)"
  case "$L" in *FAIL*) t="$t R:fires" ;; *SKIP*) t="$t R:SKIPPED" ;; *) t="$t R:none" ;; esac

  # Sorted, the lone source file lands at position 22 of 22.
  c5_world big web/src/c/a1.test.jsx web/src/c/a2.test.jsx web/src/c/a3.test.jsx \
    web/src/c/a4.test.jsx web/src/c/a5.test.jsx web/src/c/a6.test.jsx web/src/c/a7.test.jsx \
    web/src/c/a8.test.jsx web/src/c/a9.test.jsx web/src/c/a10.test.jsx web/src/c/a11.test.jsx \
    web/src/c/a12.test.jsx web/src/c/a13.test.jsx web/src/c/a14.test.jsx web/src/c/a15.test.jsx \
    web/src/c/a16.test.jsx web/src/c/a17.test.jsx web/src/c/a18.test.jsx web/src/c/a19.test.jsx \
    web/src/c/a20.test.jsx web/src/c/a21.test.jsx web/src/c/zsource.jsx
  L="$(check5_line "$S" big)"
  case "$L" in *FAIL*) t="$t B:fires" ;; *SKIP*) t="$t B:SKIPPED" ;; *) t="$t B:none" ;; esac

  printf '%s' "$t"
}

EXPECTED5="T:skip-named M:fires E:skip N:noweb H:fires P:fires R:fires B:fires"

# --- 6. the shipping validator answers every world -----------------------------
GOT5="$(battery5 "$BIN/validate-mandatory-rules.sh")"
if [ "$GOT5" = "$EXPECTED5" ]; then
  ok "test-only carve-out: an all-test web/** diff SKIPs and SAYS test-only, a test file BESIDE a source file still FIREs, a no-suffix helper under a tests dir still FIREs, the pre-existing no-web/** skip keeps its own wording, and a 22-file diff whose only source sits past position 20 still FIREs"
else
  bad "test-only battery: expected [$EXPECTED5], got [$GOT5]"
fi

# --- 7. THE ACQUITTED SUFFIX SET IS PINNED, not merely its two members exercised ---
# A BATTERY OF WORLDS CANNOT SEE A WIDENING IT DOES NOT SPELL. Every world above names a
# `.test.` or a `.spec.` file, so adding a THIRD member to the acquittal list — `.stories.`, say,
# which is a rendering artifact and exactly the acquittal this change argues against for e2e
# specs — moves no world and passes every arm. The gap is in the SEED and cannot be closed by
# another world: a fourth suffix has the same problem, and so would a fifth.
#
# So the SET is read off the line that EMITS it and compared to the whole declared value.
# Extracted from `$NF !~ /\.(...)\./` on the CHECK5_WEB_NONTEST assignment — the emission site,
# not a comment that mentions the members and not a grep for either name, both of which a
# widening leaves satisfied. The control is the extraction itself: a sed that matched nothing
# yields an empty string, which would compare equal to nothing and pass silently, so an empty
# extraction is a FIXTURE ERROR rather than a finding.
c5_suffix_set() {  # <script> -> the alternation inside the acquittal regex, verbatim
  sed -n 's/^CHECK5_WEB_NONTEST=.*\$NF !~ \/\\\.(\([^)]*\))\\\.\/.*/\1/p' "$1" | head -1
}
SUFFIX_SET="$(c5_suffix_set "$BIN/validate-mandatory-rules.sh")"
if [ -z "$SUFFIX_SET" ]; then
  echo "FIXTURE ERROR: could not extract the acquitted suffix set from the CHECK5_WEB_NONTEST assignment — the emitting line was reshaped, so the set-lock arm below would compare two empty strings and pass." >&2
  exit 2
fi
# The control the extraction needs: the same sed against a line that is NOT the emission site
# must yield nothing, or the extractor is matching on something other than what it claims.
SUFFIX_CTL="$(printf '%s\n' 'CHECK5_WEB_N="$(printf ... )"' | sed -n 's/^CHECK5_WEB_NONTEST=.*\$NF !~ \/\\\.(\([^)]*\))\\\.\/.*/\1/p')"
if [ "$SUFFIX_SET" = "test|spec" ] && [ -z "$SUFFIX_CTL" ]; then
  ok "the acquitted suffix SET is exactly [test|spec] at the emission site (control: the same extraction against a non-emitting line yields nothing) — a THIRD suffix cannot be added without failing here, which no battery of worlds can see"
else
  bad "acquitted suffix set is [$SUFFIX_SET], expected [test|spec] — a member was added or removed. If this widening is intended, the change belongs in a release that argues for it, and this arm is where it is argued. (extraction control returned [$SUFFIX_CTL], expected empty)"
fi

# ============================================================================
# THE SECTION IS READ WHOLE. The isolation line used to end in `| head -200`, so a sprint whose
# gate-log section ran past 200 lines FAILed Check 5 with its evidence sitting further down the
# same section — and the deploy-validate entry is among the LAST things written to it. The awk
# already stops at the next `## Gate Log: Sprint` header, so nothing needed truncating.
#
# TWO WORLDS AND ONE STRUCTURAL ARM, and each exists for one wrong fix the others pass:
#
#   L  a ~700-line Sprint 900 section whose only evidence sits at section line ~350 — outside the
#      first 200 AND outside the last 200. The filing's own section read 2 evidence tokens in its
#      last 200 lines and 0 in its first, so a `tail -200` "fix" passes that section and fails
#      this one. It is the world that tells the truncation from the whole-section read.
#   X  a Sprint 900 section with NO evidence followed by a Sprint 901 section WITH it, asked for
#      900. Must FAIL. The wrong fix it catches reads the whole FILE rather than the section, which
#      passes L as well as the correct fix does.
#   S  the isolation line carries no `head`. A `head -2000` passes both worlds — no world short
#      of 2000 lines can see it, and the next consumer section that grows past it is this defect
#      again — so, as with the suffix set above, the property is read off the emitting line.
# ============================================================================
C5_SEC_FILL() {  # <from> <to> -> filler rows that carry no evidence token
  awk -v a="$1" -v b="$2" 'BEGIN{for(i=a;i<=b;i++) printf "- note %d: remediation pass recorded, adjudicator PASS\n", i}'
}
write_long_gatelog() {
  {
    printf '## Gate Log: Sprint 900\n\n'
    C5_SEC_FILL 3 349
    printf '| Deploy Status Report | PASS | USER-CONFIRMED visual verification captured |\n'
    C5_SEC_FILL 351 700
  } > "$GATE_LOG"
}
write_cross_gatelog() {
  {
    printf '## Gate Log: Sprint 900\n\n| Gate | Result | Notes |\n|------|--------|-------|\n| Deploy Status Report | PASS | deploy completed |\n\n'
    printf '## Gate Log: Sprint 901\n\n| Gate | Result | Notes |\n|------|--------|-------|\n| Deploy Status Report | PASS | USER-CONFIRMED visual verification captured |\n'
  } > "$GATE_LOG"
}

battery_sec() {  # <script> -> "L:<pass|FAIL|none> X:<fails|PASSED|none>"
  local S="$1" L t=""
  c5_world longsec web/src/components/LongSection.jsx
  write_long_gatelog
  L="$(check5_line "$S" longsec)"
  case "$L" in *PASS*) t="L:pass" ;; *FAIL*) t="L:FAIL" ;; *) t="L:none" ;; esac
  c5_world crosssec web/src/components/CrossSection.jsx
  write_cross_gatelog
  L="$(check5_line "$S" crosssec)"
  case "$L" in *FAIL*) t="$t X:fails" ;; *PASS*) t="$t X:PASSED" ;; *) t="$t X:none" ;; esac
  printf '%s' "$t"
}
EXPECTED_SEC="L:pass X:fails"

# S — read off the ONE line that assigns SPRINT_SECTION. Exactly one such line, or the arm refuses:
# zero means the assignment was reshaped and the arm would read nothing; two means the extraction
# is not keyed on what it claims.
sec_line_token() {  # <script> -> S:clean | S:head | S:lost
  local n l
  n="$(grep -c '^    SPRINT_SECTION=\$(' "$1")" || n=0
  [ "$n" -eq 1 ] || { printf 'S:lost'; return; }
  l="$(grep '^    SPRINT_SECTION=\$(' "$1")"
  case "$l" in *'|'*head*) printf 'S:head' ;; *) printf 'S:clean' ;; esac
}
# The extractor's self-probe, both directions, on lines built here: a piped head must read S:head,
# and the same line without it S:clean. Without this a case pattern that could never match would
# read S:clean on a bounded line as well as on the fix.
SEC_PROBE="$WORK/sec-probe.sh"
printf '    SPRINT_SECTION=$(awk "{print}" "$GATE_LOG" 2>/dev/null | head -2000)\n' > "$SEC_PROBE"
SEC_P1="$(sec_line_token "$SEC_PROBE")"
printf '    SPRINT_SECTION=$(awk "{print}" "$GATE_LOG" 2>/dev/null)\n' > "$SEC_PROBE"
SEC_P2="$(sec_line_token "$SEC_PROBE")"
if [ "$SEC_P1" != "S:head" ] || [ "$SEC_P2" != "S:clean" ]; then
  echo "FIXTURE ERROR: the SPRINT_SECTION line extractor does not discriminate (piped probe read [$SEC_P1], unpiped read [$SEC_P2])" >&2
  exit 2
fi

# --- 9. the shipping validator reads the whole section, and only this sprint's ---
GOTSEC="$(battery_sec "$BIN/validate-mandatory-rules.sh")"
if [ "$GOTSEC" = "$EXPECTED_SEC" ]; then
  ok "long-section: evidence at line ~350 of a ~700-line sprint section PASSes (outside both the first and the last 200), and a later sprint's evidence does not acquit this one"
else
  bad "long-section battery: expected [$EXPECTED_SEC], got [$GOTSEC]"
fi

# --- 10. the isolation line carries no head -------------------------------------
GOTS="$(sec_line_token "$BIN/validate-mandatory-rules.sh")"
if [ "$GOTS" = "S:clean" ]; then
  ok "the SPRINT_SECTION isolation line carries no head (extractor self-probed both ways) — a bounded prefix of the section cannot come back without failing here"
else
  bad "the SPRINT_SECTION isolation line reads [$GOTS], expected [S:clean] — a head truncates the sprint's own later lines, and the deploy-validate entry is among the last written"
fi

# ============================================================================
# THE PLAYWRIGHT ARM READS A RUN, NOT A MENTION. deploy-validate.md §4 writes the automated row as
# `playwright` with the trace path, and the trace is Playwright's `.zip`. A bare `grep -qi
# playwright` accepted a could-not-run row as visual evidence. Six cases, one web/** world:
#   i   could-not-run row only                                   FAIL
#   ii  could-not-run row + USER-CONFIRMED                       PASS (the operator arm is untouched)
#   iii a real run row with its .zip trace                       PASS
#   iv  no playwright at all                                     FAIL
#   v   NEAR-MISS: "could not run, no trace captured" — carries `trace`, so a fix keyed on `trace`
#       instead of `.zip` passes it                              FAIL
#   vi  NEAR-MISS: a playwright line with `xzip` and no `.zip` — an unescaped dot matches it   FAIL
# ============================================================================
battery_pw() {  # <script> -> "i:<v> ii:<v> iii:<v> iv:<v> v:<v> vi:<v>", each PASS|FAIL|none
  local S="$1" L t="" tag notes
  c5_world playwright web/src/components/Pw.jsx
  for tag in i ii iii iv v vi; do
    case "$tag" in
      i)   notes='playwright: could not run (no webServer)' ;;
      ii)  notes='playwright: could not run (no webServer); USER-CONFIRMED visual verification captured' ;;
      iii) notes='playwright: npx playwright test --trace on, trace test-results/x-trace.zip, 3 passed' ;;
      iv)  notes='deploy completed' ;;
      v)   notes='playwright: could not run, no trace captured' ;;
      vi)  notes='playwright: run recorded, trace at test-results/x-xzip' ;;
    esac
    write_gatelog "$notes"
    L="$(check5_line "$S" "pw-$tag")"
    case "$L" in *PASS*) t="$t $tag:PASS" ;; *FAIL*) t="$t $tag:FAIL" ;; *) t="$t $tag:none" ;; esac
  done
  printf '%s' "${t# }"
}
EXPECTED_PW="i:FAIL ii:PASS iii:PASS iv:FAIL v:FAIL vi:FAIL"

# --- 12. the shipping validator reads a run, not a mention -----------------------
GOTPW="$(battery_pw "$BIN/validate-mandatory-rules.sh")"
if [ "$GOTPW" = "$EXPECTED_PW" ]; then
  ok "playwright evidence: a could-not-run row FAILs alone and PASSes beside USER-CONFIRMED, a run row with its .zip trace PASSes, no playwright FAILs, and both near-misses (a 'no trace captured' row, an xzip with no .zip) FAIL"
else
  bad "playwright battery: expected [$EXPECTED_PW], got [$GOTPW]"
fi

# --- the CLI cells (cells.decl): the program beside the in-process call, one per distinct exit -------------------
twin_arm() { # twin_arm <cell> <want rc> <vaa|vmr> <what> <args...>
  local id="$1" want="$2" p="$WORK/$1" fn="$3" what="$4" c; shift 4
  if [ "$fn" = vmr ]; then
    c="$BIN/validate-mandatory-rules.sh"
    ( cd "$WORK" && vmr "$id" "$c" "$@" ) > "$p.ip.out" 2> "$p.ip.err"; echo $? > "$p.ip.rc"
  else
    c="$BIN/validate-audit-anchors.sh"
    ( cd "$WORK" && vaa "$c" "$@" ) > "$p.ip.out" 2> "$p.ip.err"; echo $? > "$p.ip.rc"
  fi
  ( cd "$WORK" && FXCELL="$id" bash "$c" "$@" ) > "$p.cl.out" 2> "$p.cl.err"; echo $? > "$p.cl.rc"
  if cmp -s "$p.ip.out" "$p.cl.out" && cmp -s "$p.ip.err" "$p.cl.err" && cmp -s "$p.ip.rc" "$p.cl.rc" \
     && [ "$(cat "$p.cl.rc")" = "$want" ] && [ -s "$p.cl.out" -o -s "$p.cl.err" ]; then
    ok "[$id] the program answers $what with exit $want, byte-identical to the in-process call"
  else
    bad "[$id] the program and the in-process call differ on $what, or the exit is not $want (in process $(cat "$p.ip.rc"), program $(cat "$p.cl.rc"))"
  fi
}
twin_arm cli-anchor-resolve 0 vaa "a resolvable prior sprint" --prior-sprint-sha good.md 900
twin_arm cli-anchor-noentry 1 vaa "a prior sprint with no entry" --prior-sprint-sha noentry.md 902
twin_arm cli-anchor-usage 2 vaa "a sprint that is no number" --prior-sprint-sha good.md not-a-number
twin_arm cli-rules-refuse 1 vmr "a sprint whose rules do not all hold" 900

echo
if [ -s "$WORK/.broken" ]; then
  echo "FIXTURE BROKEN: the in-process harness failed, so a refusal above may be no verdict of a validator: $(head -3 "$WORK/.broken" | tr '\n' ';')" >&2
  exit 2
fi
# Liveness: a harness that silently stopped running assertions reads exactly like a clean pass.
report_end check5-anchor-base 15
