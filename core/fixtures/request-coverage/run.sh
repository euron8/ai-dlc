#!/usr/bin/env bash
# request-coverage/run.sh — prove Check 33 catches a sprint that dropped its own topic, and
# that it cannot be satisfied by the PREVIOUS sprint's block saying the same words.
#
# THE DEFECT. Every byte-level guarantee in the pipeline terminates at product-brief.md:
# Check 3b anchors stories to it, Check 30 joins capabilities through it. The brief is the
# LEAD's restatement of an ask it received across a hop with no mechanical join at all. So a
# plan can be perfectly self-consistent from the brief forward while sharing nothing with what
# was asked, and every downstream check reads green. Measured on the reference consumer: a
# request naming six identifiers, a LOCKED block containing none of them, three unrelated
# stories, four consecutive green gates.
#
# THE ASSERTION THAT MATTERS MOST is 2. Briefs accumulate one LOCKED block per sprint and
# blocks cite each other constantly. The first draft of this check read the whole block, scored
# the previous sprint's mentions as coverage, and reported the dropped work as covered — the
# same confusion between REFERRING to work and COMMITTING to it that produced the failure.
# covered/ and dropped/ differ only in sprint 42's bullets; the S41 block is byte-identical,
# and it names every identifier sprint 42 dropped.
set -uo pipefail

for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done

HERE="$(cd "$(dirname "$0")" && pwd)"
WORK="$(bash "$HERE/seed.sh")" || { echo "FIXTURE ERROR: seed failed" >&2; exit 2; }
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$WORK/env.sh"

. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
. "$HERE/../lib/layout.sh" || { echo "FIXTURE BROKEN: cannot source lib/layout.sh" >&2; exit 2; }

# IN PROCESS (BL-878). The validator is loaded ONCE with lib/inproc.sh's inproc_load (its source guard returns after
# defining vrc_main) and every assertion asks vrc_main through inproc_run, in a subshell made to look like a fresh
# `bash validate-request-coverage.sh`; the BL-327 copies are sourced inside their own subshell, so each locates its
# sibling grammar and its root from its own file. The program runs only in the cli cells (cells.decl).
# A CORE FIXTURE SHIPS AHEAD OF ITS SUBJECT. A consumer can receive this file one pull before the wrapped validator, and
# sourcing a pre-wrap validator would run its whole body. So the shape is checked first, on its two halves: neither the
# `vrc_main() {` line nor the column-0 source guard is a validator that predates the wrap, which prints SKIP and exits 0
# (FIXTURE BROKEN in the distribution) -- never an ok. Exactly one half is a respelled validator this fixture cannot
# drive, which FAILS. An unreadable validator is FIXTURE ERROR.
vrc_def=0; vrc_guard=0
grep -qxF 'vrc_main() {' "$VALIDATOR"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $VALIDATOR (grep exit $_gx) -- an unreadable validator is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || vrc_def=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$VALIDATOR"; _gx=$?
[ "$_gx" -le 1 ] || { echo "FIXTURE ERROR: cannot read $VALIDATOR (grep exit $_gx) -- an unreadable validator is not one that predates the wrap" >&2; exit 2; }
[ "$_gx" -ne 0 ] || vrc_guard=1
if [ "$vrc_def$vrc_guard" = 00 ]; then echo "SKIP: $VALIDATOR predates the in-process wrap"; fx_skip_exit "$HERE"; fi
if [ "$vrc_def$vrc_guard" != 11 ]; then
  bad "$VALIDATOR carries one half of the in-process wrap (vrc_main line: $vrc_def, column-0 source guard: $vrc_guard) -- a respelled validator this fixture cannot drive"
  report_end request-coverage
fi
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
inproc_load "$VALIDATOR" || { echo "FIXTURE BROKEN: sourcing $VALIDATOR defined nothing" >&2; exit 2; }
declare -F vrc_main >/dev/null || { echo "FIXTURE BROKEN: sourcing $VALIDATOR defined no vrc_main" >&2; exit 2; }

# Capture output AND exit code without a pipeline: the validator's exit code is the verdict,
# and `run | grep` would replace it with grep's.
OUT=""; RC=0
run() { OUT="$(inproc_run "$1" vrc_main --requests "$2" --brief "$3" --sprint "${4:-42}" 2>&1)"; RC=$?; }

echo "request-coverage:"

# The REQUIRED input of inputs.decl: every assertion below drives this validator.
echo "HERMETIC-CONSUMED $VALIDATOR"

# --- Assertion 1: THE FIX — a dropped epic FAILS ------------------------------
run "$VALIDATOR" "$REQ" "$DROPPED"
if [ "$RC" = "1" ]; then
  ok "a sprint that dropped the identifiers its operator named FAILS (exit 1)"
else
  bad "the dropped epic did not FAIL (exit $RC) — the reference failure passes this check"
fi

# --- Assertion 2: THE TRAP — the PREVIOUS sprint's block cannot satisfy it -----
# Every dropped identifier appears, in this same brief, inside the S41 block.
if grep -q 'CAP-1\.\.6' <<<"$OUT" \
   && grep -q 'Epic-WGS' <<<"$OUT" \
   && grep -q 'LR-S41-0\.\.7' <<<"$OUT"; then
  ok "the prior sprint's block does not satisfy this one — mentions are not commitments"
else
  bad "identifiers present in the PREVIOUS sprint's block were scored as covered. This is the failure the check exists for, reproduced inside the check: $(tr '\n' ' ' <<<"$OUT" | head -c 160)"
fi

# --- Assertion 3: a mention INSIDE a committed bullet is not laundering --------
# dropped/'s LR-S42-0 body mentions LR-S41-2 as background. That is a reference in a committed
# bullet, and it must not cover the whole LR-S41-0..7 span the operator named.
if grep -q 'LR-S41-0\.\.7' <<<"$OUT"; then
  ok "a background mention of LR-S41-2 inside a committed bullet does not cover LR-S41-0..7"
else
  bad "one incidental id reference inside a committed bullet covered the operator's whole span — the series match is too loose to distinguish scope from citation"
fi

# --- Assertion 4: the honest case PASSES --------------------------------------
run "$VALIDATOR" "$REQ" "$COVERED"
if [ "$RC" = "0" ] && grep -q '^PASS:' <<<"$OUT"; then
  ok "a sprint that took the epic and dispositioned the stretch item PASSES"
else
  bad "the faithful brief did not PASS (exit $RC) — a check that cannot go green blocks every sprint: $(tr '\n' ' ' <<<"$OUT" | head -c 160)"
fi

# --- Assertion 5: declining work is allowed; SILENCE is not -------------------
run "$VALIDATOR" "$REQ" "$DISPOSITIONED"
if [ "$RC" = "0" ]; then
  ok "a sprint may decline named work by dispositioning it — the check demands an answer, not a yes"
else
  bad "an explicitly dispositioned identifier still FAILED (exit $RC) — the check would force sprints to take work the operator made optional"
fi

# --- Assertion 6: the ZERO-CONTROL is printed on every path -------------------
# A regex that matched nothing prints the same clean line as full coverage. This is the repo's
# recurring defect, and this check's own report is where it would land.
run "$VALIDATOR" "$REQ_NOIDS" "$COVERED"
if [ "$RC" = "0" ] \
   && grep -q '^identifiers_scanned: 0' <<<"$OUT" \
   && grep -q 'NOT-APPLICABLE' <<<"$OUT"; then
  ok "an ask naming no identifiers reports identifiers_scanned: 0 and NOT-APPLICABLE, not a clean pass"
else
  bad "a request with no identifiers was indistinguishable from full coverage (exit $RC) — 5 of 23 measured asks are this shape"
fi

# --- Assertion 7: absent evidence is a FAIL, not a pass -----------------------
run "$VALIDATOR" "$WORK/nonexistent-requests.md" "$COVERED"
if [ "$RC" = "2" ]; then
  ok "a missing capture file exits 2 — no evidence must never render as no problem"
else
  bad "a missing operator-requests file did not fail closed (exit $RC) — every consumer without the hook would read green"
fi

# --- Assertion 8: no declared scope for the sprint is a FAIL ------------------
run "$VALIDATOR" "$REQ" "$NOSCOPE"
if [ "$RC" = "2" ]; then
  ok "a brief declaring no LR bullet for this sprint exits 2 — an unanswerable question, not a clean one"
else
  bad "a brief with no scope for this sprint returned $RC — the check answered a question it could not evaluate"
fi

# --- Assertion 9: --cite-sha pins the entry ----------------------------------
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha "$SHA" 2>&1)"; RC=$?
if [ "$RC" = "0" ]; then ok "--cite-sha resolves the routing record's hash to the captured entry"
else bad "--cite-sha failed to resolve a hash that is present in the capture file (exit $RC)"; fi
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha deadbeef 2>&1)"; RC=$?
if [ "$RC" = "2" ]; then ok "a hash resolving to no captured request exits 2 — a fabricated citation cannot pass"
else bad "a fabricated --cite-sha did not fail closed (exit $RC) — the routing record could cite anything"; fi

# --- Assertion 9b: a cite copied WITH its `SHA256:` label ----------------------
# The capture line is `- SHA256: <hex>`, and a routing record copied off it can carry the label.
# Exactly one literal `SHA256:` is stripped; every other shape stays refused. The dropped-brief
# cell proves the labelled pin still reaches the coverage verdict rather than short-circuiting it,
# and `SHA256:` alone must not fall through to the unpinned newest-entry path.
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha "SHA256:$SHA" 2>&1)"; RC=$?
if [ "$RC" = "0" ]; then ok "--cite-sha SHA256:<hex> resolves as the bare hex does"
else bad "--cite-sha SHA256:<hex> did not resolve (exit $RC) — a cite copied with its label is refused though its hex is captured"; fi
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha "SHA256:deadbeef" 2>&1)"; RC=$?
if [ "$RC" = "2" ]; then ok "--cite-sha SHA256:<fabricated> still resolves to nothing and exits 2"
else bad "a labelled fabricated --cite-sha exited $RC instead of 2"; fi
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha "foo:$SHA" 2>&1)"; RC=$?
if [ "$RC" = "2" ]; then ok "--cite-sha foo:<hex> exits 2 — only the literal SHA256: label is stripped"
else bad "--cite-sha foo:<hex> exited $RC instead of 2 — the strip is wider than one literal label"; fi
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha "SHA256:" 2>&1)"; RC=$?
if [ "$RC" = "2" ]; then ok "--cite-sha SHA256: with no digest exits 2 — it does not fall through to the newest entry"
else bad "--cite-sha SHA256: alone exited $RC instead of 2 — an empty pin fell through to the unpinned path"; fi
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$DROPPED" --sprint 42 --cite-sha "SHA256:$SHA" 2>&1)"; RC=$?
if [ "$RC" = "1" ]; then ok "--cite-sha SHA256:<hex> against the dropped brief still FAILS (exit 1) — the labelled pin reaches the coverage verdict"
else bad "--cite-sha SHA256:<hex> against the dropped brief exited $RC instead of 1"; fi
# Exactly ONE label, and only the uppercase literal: a `while` strip and a case-folded strip both
# resolve these two, and each passed every cell above.
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha "SHA256:SHA256:$SHA" 2>&1)"; RC=$?
if [ "$RC" = "2" ]; then ok "--cite-sha SHA256:SHA256:<hex> exits 2 — the label is stripped once, not repeatedly"
else bad "--cite-sha SHA256:SHA256:<hex> exited $RC instead of 2 — the strip repeats"; fi
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --cite-sha "sha256:$SHA" 2>&1)"; RC=$?
if [ "$RC" = "2" ]; then ok "--cite-sha sha256:<hex> exits 2 — the label match does not fold case"
else bad "--cite-sha sha256:<hex> exited $RC instead of 2 — the strip folds case"; fi

# --- A HARNESS-RAISED ENTRY IS NOT THE ASK (v0.265.0) ----------------------------------
# THIS IS THE ONE THAT TURNED THE CHECK OFF. Entry selection took the newest record, and the
# capture hook recorded the events the harness raises when a backgrounded task completes —
# same `(typed)` command, same SHA, same shape. A machine event names no identifier, so the
# check answered NOT-APPLICABLE and exited 0 on a sprint whose real ask named 22 of them.
# Measured against a seeded brief before the fix: newest entry `NOT-APPLICABLE ... rc=0`;
# pinned to the operator's own ask, `rc=1` naming an uncovered CAP-.
#
# The hook no longer writes such entries, and this is STILL not redundant: the file is
# append-only, so every consumer that ran an older hook carries them at the end of its
# history, where they stay newest until the operator happens to type again.
HREQ="$WORK/requests-with-harness-tail.md"
cp "$REQ" "$HREQ"
cat >> "$HREQ" <<'HEOF'

## 2026-08-05T23:59:59Z -- (typed)
- Session: sess-h
- Bytes: 159
- SHA256: dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd

```text
<task-notification>
<task-id>zzz</task-id>
<status>completed</status>
<summary>Background command "beat" completed (exit code 0)</summary>
</task-notification>
```
HEOF

run "$VALIDATOR" "$HREQ" "$DROPPED"
if [ "$RC" = "1" ]; then
  ok "a harness-raised NEWEST entry does not become the ask — the dropped epic still FAILS"
else
  bad "a background event appended after the ask changed the verdict to exit $RC. A task finishing before the gate ran turns this check off, in the quiet direction"
fi

# The pinned path is deliberate, so pointing it AT a machine event must be loud rather than
# silently re-picked: the routing record asserts the operator asked for this.
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$HREQ" --brief "$DROPPED" --sprint 42         --cite-sha dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd 2>&1)"; RC=$?
if [ "$RC" = "2" ] && grep -q 'HARNESS-RAISED' <<<"$OUT"; then
  ok "a routing record pinned to a harness-raised entry ERRORS by name, rather than being quietly re-picked"
else
  bad "pinning the routing record to a background event exited $RC without naming the cause"
fi

# CONTROL: the same file, pinned to the OPERATOR's entry, behaves exactly as before. Without
# it, an implementation that rejected every --cite-sha would satisfy the assertion above.
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$HREQ" --brief "$COVERED" --sprint 42 2>&1)"; RC=$?
if [ "$RC" = "0" ]; then
  ok "CONTROL: a covered brief still passes with the harness entry present — the filter selects, it does not reject"
else
  bad "CONTROL: the covered brief now fails (exit $RC); the harness filter is rejecting entries it should only skip"
fi

# A capture whose entries are ALL harness-raised must not read as NOT-APPLICABLE.
# That is the same zero the defect produced, reached from the other side.
AHREQ="$WORK/requests-all-harness.md"
{ printf '# Operator Requests\n'; sed -n '/^## 2026-08-05T23:59:59Z/,$p' "$HREQ"; } > "$AHREQ"
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$AHREQ" --brief "$DROPPED" --sprint 42 2>&1)"; RC=$?
if [ "$RC" = "2" ] && grep -q 'no operator in it' <<<"$OUT"; then
  ok "a capture holding ONLY harness-raised entries exits 2 — 'nothing was asked' and 'nothing was recorded' are different answers"
else
  bad "a capture with no operator entry exited $RC; an empty ask reading as NOT-APPLICABLE is the defect this release closes"
fi

# --- ZERO CAPTURED REQUESTS FOR A SESSION (BL-261) ---------------------------------------
# The seeded capture carries `- Session: sess-1` and `- Session: sess-2`, so a THIRD id is a
# session the capture genuinely does not hold. That is the measured state: one consumer
# session's opening message never reached the history while other sessions active in the same
# window were captured in full.
#
# THE OFFENDER AND ITS ALLOW TWIN ARE ONE PROPERTY APART AND RUN IN THE SAME INVOCATION. An
# arm asserting only that a missing session ERRORS passes identically against a build that
# refuses every `--session` it is handed, which is the deny-without-its-allow shape.
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --session sess-absent 2>&1)"; RC=$?
if [ "$RC" = "2" ] && grep -q 'no captured request for session sess-absent' <<<"$OUT"; then
  ok "a session with ZERO captured requests exits 2 NAMING that session, on a brief that otherwise passes — the miss is reported here rather than surfacing as an unresolvable SHA several steps later"
else
  bad "a session absent from the capture exited $RC without naming it; a silent zero-capture session is BL-261's whole subject"
fi

OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 --session sess-1 2>&1)"; RC=$?
if [ "$RC" = "0" ]; then
  ok "ALLOW TWIN: a session the capture DOES hold passes the same command line — the arm reads its key rather than refusing every --session, and one property separates this run from the one above"
else
  bad "a session PRESENT in the capture exited $RC on a covered brief; the arm is refusing unconditionally, so the assertion above establishes nothing"
fi

# ...and the arm must stay silent for every caller that passes no --session at all. Check 33's
# published invocation is one of them, so a fail-closed default here would wedge live work.
OUT="$(inproc_run "$VALIDATOR" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 2>&1)"; RC=$?
if [ "$RC" = "0" ] && ! grep -q 'no captured request for session' <<<"$OUT"; then
  ok "a caller passing no --session is unaffected — the arm is opt-in, so no existing invocation changes behaviour"
else
  bad "omitting --session exited $RC and/or reached the session arm; every caller that passes three arguments must be untouched"
fi

# --- BL-327: the harness-origin schema is found by WALKING UP, from either consumer layout ------
# The lookup used to climb `$SELF_DIR/../..`, which is the consumer root only from scripts/ai-dlc/X.
# From the pre-relocation scripts/X it lands one level ABOVE the project, HARNESS_ORIGIN came back
# empty, and every run refused with exit 2. A consumer-shaped tree is built here holding the schema
# ONLY at .claude/schemas/ (the install mapping) and a copy of the validator plus the siblings it
# shells to in BOTH layouts; each is driven from a SUBDIRECTORY so no cwd-relative path can rescue
# it. The scripts/ai-dlc/ copy is the near-miss: the hop count was right there, so it must agree
# with the original on the covered brief (exit 0) under the old code and the new.
ANCHOR_SRC="$(dirname "$VALIDATOR")/validate-locked-anchor.sh"
TD_SRC="$(dirname "$VALIDATOR")/timed-decision.sh"
# The schema is located from THIS fixture's own location, naming both layouts (I33): the fixture
# sits three levels below the project root as core/fixtures/<x>/ upstream and tests/fixtures/<x>/
# in a consumer, where install.sh puts core/schemas/ at .claude/schemas/.
FX_ROOT="$(cd "$HERE/../../.." && pwd)"
HO_SRC=""
for _c in "$FX_ROOT/core/schemas/harness-origin.json" "$FX_ROOT/.claude/schemas/harness-origin.json"; do
  [ -f "$_c" ] && { HO_SRC="$_c"; break; }
done
CT="$WORK/consumer-tree"
if [ -z "$HO_SRC" ] || [ ! -f "$ANCHOR_SRC" ] || [ ! -f "$TD_SRC" ]; then
  bad "FIXTURE BROKEN: BL-327 arm cannot find harness-origin.json, or validate-locked-anchor.sh and timed-decision.sh beside $VALIDATOR"
else
  mkdir -p "$CT/.git" "$CT/.claude/schemas" "$CT/scripts/ai-dlc" "$CT/docs/sub"
  cp "$HO_SRC" "$CT/.claude/schemas/harness-origin.json"
  for _l in scripts scripts/ai-dlc; do
    cp "$VALIDATOR" "$CT/$_l/validate-request-coverage.sh"; cp "$ANCHOR_SRC" "$CT/$_l/validate-locked-anchor.sh"
    cp "$TD_SRC" "$CT/$_l/timed-decision.sh"
  done
  cons_rc() { ( cd "$CT/docs/sub" && inproc_run "$CT/$1/validate-request-coverage.sh" vrc_main --requests "$REQ" --brief "$COVERED" --sprint 42 ) >/dev/null 2>&1; echo $?; }
  NM="$(cons_rc scripts/ai-dlc)"; LG="$(cons_rc scripts)"
  [ "$NM" = 0 ] && ok "BL-327 near-miss: the scripts/ai-dlc/ copy in a consumer-shaped tree covers the brief (exit 0) from a subdirectory" \
                || bad "BL-327 near-miss: the scripts/ai-dlc/ copy exited $NM — the consumer tree is not one the validator can run in, so the legacy arm below proves nothing"
  [ "$LG" = 0 ] && ok "BL-327: the pre-relocation scripts/ copy finds harness-origin.json by walking up and covers the brief (exit 0)" \
                || bad "BL-327: the pre-relocation scripts/ copy exited $LG — its harness-origin lookup counts hops and lands above the project"
fi

# --- NOT-YET-AUTHORED at an opening planning gate (--gate-step) -------------------------------------------------------
# One property apart from each other, all with the brief ABSENT:
#   GS1 carry-over-evaluation.md + an operator entry: exit 3, the NOT-YET-AUTHORED line first on stdout, stderr empty.
#   GS2 codebase-inventory.md (a brownfield opening step): exit 3.
#   GS3 doc-repair-backfill.md (a pre-discovery planning gate that is not a route's First Step): exit 3.
#   GS3b discovery.md (the brief-authoring step itself, pre-discovery in no route): exit 2.
#   GS4 no --gate-step: exit 2.
#   GS5 carry-over-evaluation.md, a requests file with no operator entry: exit 2.
#   GS6 carry-over-evaluation.md, brief PRESENT: the coverage verdict (exit 0 PASS), never the clause.
#   GS7 the derived opening set over the real route table equals the five opening steps.
#   GS8 consumer layout, gate_run.py beside the copy: a skill directory with gates/ and no route table is exit 2; the
#       table under .claude/skills/ai-dlc/steps/ is exit 3.
NOBRIEF="$WORK/absent-locked-requirements.md"
REQ_NOENTRY="$WORK/requests-noentry.md"
printf '# Operator Requests\n\n---\n' > "$REQ_NOENTRY"
gs_run() { # <requests> <brief> [--gate-step <s>] -> OUT (stdout), ERR (stderr), RC
  inproc_run "$VALIDATOR" vrc_main --requests "$1" --brief "$2" --sprint 42 "${@:3}" > "$WORK/gs.out" 2> "$WORK/gs.err"; RC=$?
  OUT="$(cat "$WORK/gs.out")"; ERR="$(cat "$WORK/gs.err")"
}
gs_run "$REQ" "$NOBRIEF" --gate-step carry-over-evaluation.md
if [ "$RC" = 3 ] && [ "$(head -1 <<<"$OUT")" = "NOT-YET-AUTHORED: $NOBRIEF is not owed at the opening planning gate (carry-over-evaluation.md)" ] && [ -z "$ERR" ]; then
  ok "GS1 carry-over opening gate, brief absent, one operator entry: exit 3, NOT-YET-AUTHORED first on stdout, stderr empty"
else bad "GS1 rc=$RC out=[$(head -1 <<<"$OUT")] err=[$(head -1 <<<"$ERR")]"; fi
gs_run "$REQ" "$NOBRIEF" --gate-step codebase-inventory.md
if [ "$RC" = 3 ] && grep -q '^NOT-YET-AUTHORED: .*(codebase-inventory.md)$' <<<"$OUT"; then
  ok "GS2 brownfield opening gate codebase-inventory.md, brief absent: exit 3 NOT-YET-AUTHORED"
else bad "GS2 rc=$RC out=[$(head -1 <<<"$OUT")] err=[$(head -1 <<<"$ERR")]"; fi
gs_run "$REQ" "$NOBRIEF" --gate-step doc-repair-backfill.md
if [ "$RC" = 3 ] && grep -q '^NOT-YET-AUTHORED: .*(doc-repair-backfill.md)$' <<<"$OUT"; then
  ok "GS3 doc-repair-backfill.md (pre-discovery, not a First Step), brief absent: exit 3 NOT-YET-AUTHORED"
else bad "GS3 rc=$RC out=[$(head -1 <<<"$OUT")] err=[$(head -1 <<<"$ERR")]"; fi
gs_run "$REQ" "$NOBRIEF" --gate-step discovery.md
if [ "$RC" = 2 ] && grep -q '^ERROR: brief not readable: ' <<<"$ERR" && ! grep -q 'NOT-YET-AUTHORED' <<<"$OUT"; then
  ok "GS3b discovery.md (the brief-authoring step, opening in no route), brief absent: exit 2 ERROR"
else bad "GS3b rc=$RC out=[$(head -1 <<<"$OUT")] err=[$(head -1 <<<"$ERR")]"; fi
gs_run "$REQ" "$NOBRIEF"
if [ "$RC" = 2 ] && grep -q '^ERROR: brief not readable: ' <<<"$ERR" && [ -z "$OUT" ]; then
  ok "GS4 no --gate-step, brief absent: exit 2 ERROR"
else bad "GS4 rc=$RC out=[$(head -1 <<<"$OUT")] err=[$(head -1 <<<"$ERR")]"; fi
gs_run "$REQ_NOENTRY" "$NOBRIEF" --gate-step carry-over-evaluation.md
if [ "$RC" = 2 ] && grep -q '^ERROR: brief not readable: ' <<<"$ERR" && ! grep -q 'NOT-YET-AUTHORED' <<<"$OUT"; then
  ok "GS5 opening gate with a requests file holding no operator entry: exit 2 ERROR"
else bad "GS5 rc=$RC out=[$(head -1 <<<"$OUT")] err=[$(head -1 <<<"$ERR")]"; fi
gs_run "$REQ" "$COVERED" --gate-step carry-over-evaluation.md
if [ "$RC" = 0 ] && grep -q '^PASS:' <<<"$OUT" && ! grep -q 'NOT-YET-AUTHORED' <<<"$OUT"; then
  ok "GS6 opening gate with the brief present: the coverage verdict (exit 0 PASS)"
else bad "GS6 rc=$RC out=[$(tail -1 <<<"$OUT")] err=[$(head -1 <<<"$ERR")]"; fi
RT_SRC=""
for _c in "$FX_ROOT/core/skills/ai-dlc/steps/route-fresh-start.md" "$FX_ROOT/.claude/skills/ai-dlc/steps/route-fresh-start.md"; do
  [ -f "$_c" ] && { RT_SRC="$_c"; break; }
done
GS_SET=""; [ -n "$RT_SRC" ] && GS_SET="$(inproc_run "$VALIDATOR" vrc_opening_steps "$RT_SRC" | LC_ALL=C sort | tr '\n' ' ')"
if [ -n "$RT_SRC" ] && [ "$GS_SET" = "carry-over-evaluation.md codebase-inventory.md deep-codebase-analysis.md doc-reconciliation.md doc-repair-backfill.md " ]; then
  ok "GS7 the opening set derived from $RT_SRC is the five opening steps ($GS_SET)"
else bad "GS7 route table [$RT_SRC] derived [$GS_SET]"; fi
if [ -n "$RT_SRC" ] && [ -f "$CT/scripts/ai-dlc/validate-request-coverage.sh" ]; then
  cons_gs() { ( cd "$CT/docs/sub" && inproc_run "$CT/scripts/ai-dlc/validate-request-coverage.sh" vrc_main --requests "$REQ" --brief "$NOBRIEF" --sprint 42 --gate-step carry-over-evaluation.md ) >/dev/null 2>&1; echo $?; }
  cp "$(dirname "$VALIDATOR")/gate_run.py" "$CT/scripts/ai-dlc/gate_run.py"
  mkdir -p "$CT/.claude/skills/ai-dlc/gates" "$CT/.claude/skills/ai-dlc/steps"
  GSA="$(cons_gs)"
  cp "$RT_SRC" "$CT/.claude/skills/ai-dlc/steps/route-fresh-start.md"
  GSB="$(cons_gs)"
  if [ "$GSA" = 2 ] && [ "$GSB" = 3 ]; then
    ok "GS8 consumer layout: a skill directory with gates/ and no route table is exit 2, the table under .claude/skills/ai-dlc/steps/ is exit 3"
  else bad "GS8 consumer layout: without the table exit $GSA (want 2), with it exit $GSB (want 3)"; fi
else bad "FIXTURE BROKEN: GS7/GS8 found no route table or no consumer-tree copy"; fi

# --- the capture is read through timed-decision.sh's records: text QUOTED in a message is never the file's structure ------
# Seeds follow the hook's own entry shape, `- Bytes:` counted over the body. The arms assert which identifiers of the
# operator's OWN words are missing, never what becomes of identifiers inside a quoted entry.
#   QR1 the newest message quotes a whole older entry between two of its identifiers: both are missing, the entry is its own.
#   QR2 the newest message holds an ordinary code block before its last identifier, cited by hash: that identifier is missing.
#   QR3 a session id that only the quoted entry carries is not captured, and the count is the two real entries.
#   QR4 the newest entry's count is false and it quotes an older entry: refused, naming it. QR5 is its twin: the same
#       false count on an entry OLDER than a whole newest one changes nothing.
#   QR6 no reader beside the validator, and a reader that stops before its closing record: refused, never "no entries".
q_entry() { # <stamp> <session> <body> [<false byte count>]
  printf '## %s -- (typed)\n- Session: %s\n- Bytes: %s\n- SHA256: %s\n\n```text\n%s\n```\n\n' "$1" "$2" "${4:-${#3}}" \
    "$(printf '%s' "$3" | shasum -a 256 | cut -d' ' -f1)" "$3"
}
q_brief() { # <file> <id>...
  printf '<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->\n### LOCKED block: S42\n' > "$1"
  printf -- '- **LR-S42-0 (`%s`):** do it.\n' "${@:2}" >> "$1"
  printf '<!-- END LOCKED_REQUIREMENTS -->\n' >> "$1"
}
q_miss() { grep -E '^        (CO|LR|CAP|Epic)-' "$WORK/q.out" | tr -d ' ' | tr '\n' ' '; }
q_run() { # <validator> <requests> <brief> [args...] -> $WORK/q.out, $WORK/q.err, RC
  inproc_run "$1" vrc_main --requests "$2" --brief "$3" --sprint 42 "${@:4}" > "$WORK/q.out" 2> "$WORK/q.err"; RC=$?
}
Q_OLD="$(q_entry 2026-08-01T08:00:00Z sess-quoted 'Ship CO-S41-ALPHA first.')"
Q_SAID="Also take CO-S41-BETA. My earlier message was:
$Q_OLD
Besides that, CO-S41-GAMMA is in scope too."
Q_CODE='Also take CO-S41-BETA. The log said:
```
some log line
```
Besides that, CO-S41-GAMMA is in scope too.'
q_file() { printf '# Operator Requests\n\n---\n\n'; q_entry 2026-08-02T08:00:00Z sess-a 'Ship CO-S41-ALPHA first.'; }
{ q_file; q_entry 2026-08-03T08:00:00Z sess-b "$Q_SAID"; } > "$WORK/q-quoted.md"
{ q_file; q_entry 2026-08-03T08:00:00Z sess-b "$Q_CODE"; } > "$WORK/q-code.md"
{ q_file; q_entry 2026-08-03T08:00:00Z sess-b "$Q_SAID" 7; } > "$WORK/q-false-new.md"
{ cat "$WORK/q-false-new.md"; q_entry 2026-08-04T08:00:00Z sess-c 'Take CO-S41-ALPHA and CO-S41-DELTA.'; } > "$WORK/q-false-old.md"
q_brief "$WORK/q-alpha.md" CO-S41-ALPHA
q_brief "$WORK/q-alphabeta.md" CO-S41-ALPHA CO-S41-BETA
q_run "$VALIDATOR" "$WORK/q-quoted.md" "$WORK/q-alpha.md"
if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-BETA CO-S41-GAMMA " ] && grep -qxF 'request: 2026-08-03T08:00:00Z ((typed))' "$WORK/q.out"; then
  ok "QR1 a message that quotes an older entry whole is one request: its own two identifiers are missing (exit 1)"
else bad "QR1 a quoted entry stood in for the request: rc=$RC missing=[$(q_miss)] $(grep '^request:' "$WORK/q.out") err=[$(head -1 "$WORK/q.err")]"; fi
q_run "$VALIDATOR" "$WORK/q-code.md" "$WORK/q-alphabeta.md" --cite-sha "$(printf '%s' "$Q_CODE" | shasum -a 256 | cut -d' ' -f1)"
if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-GAMMA " ]; then
  ok "QR2 a code block inside the cited message does not end it: the identifier after the block is missing (exit 1)"
else bad "QR2 the body ended at the message's own code block: rc=$RC missing=[$(q_miss)] err=[$(head -1 "$WORK/q.err")]"; fi
q_run "$VALIDATOR" "$WORK/q-quoted.md" "$WORK/q-alpha.md" --session sess-quoted
if [ "$RC" = 2 ] && grep -q 'no captured request for session sess-quoted' "$WORK/q.err" && grep -q 'holds 2 entr' "$WORK/q.err"; then
  ok "QR3 a session id that only a quoted entry carries has no captured request, and the file holds 2 entries"
else bad "QR3 a quoted session line was counted: rc=$RC err=[$(head -2 "$WORK/q.err" | tr '\n' ' ')]"; fi
q_run "$VALIDATOR" "$WORK/q-false-new.md" "$WORK/q-alpha.md"
if [ "$RC" = 2 ] && grep -qF 'holds a malformed entry (2026-08-03T08:00:00Z -- (typed))' "$WORK/q.err"; then
  ok "QR4 a newest entry whose count is false is refused by name (exit 2); the older entry it quotes is not picked"
else bad "QR4 rc=$RC $(grep '^request:' "$WORK/q.out") err=[$(head -1 "$WORK/q.err")]"; fi
q_run "$VALIDATOR" "$WORK/q-false-old.md" "$WORK/q-alpha.md"
if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-DELTA " ]; then
  ok "QR5 the same false count on an older entry leaves a whole newest one to be compared (exit 1, its identifier missing)"
else bad "QR5 rc=$RC missing=[$(q_miss)] err=[$(head -1 "$WORK/q.err")]"; fi
QN="$WORK/q-noreader"; QS="$WORK/q-shortreader"
mkdir -p "$QN/.git" "$QS/.git" && cp "$VALIDATOR" "$QN/validate-request-coverage.sh" && cp "$VALIDATOR" "$QS/validate-request-coverage.sh" \
  || { echo "FIXTURE ERROR: cannot build the reader worlds" >&2; exit 2; }
printf '#!/bin/bash\ntd_entries() { printf "H 2026-08-02T08:00:00Z -- (typed)\\nB Ship CO-S41-ALPHA first.\\n"; }\n' > "$QS/timed-decision.sh"
q_run "$QN/validate-request-coverage.sh" "$WORK/q-quoted.md" "$WORK/q-alpha.md"; QRC="$RC"; QER="$(cat "$WORK/q.err")"
q_run "$QS/validate-request-coverage.sh" "$WORK/q-quoted.md" "$WORK/q-alpha.md"
if [ "$QRC$RC" = 22 ] && grep -q 'could not list the entries of' <<<"$QER" && grep -q 'could not list the entries of' "$WORK/q.err"; then
  ok "QR6 a missing reader and one that stops before its closing record are both refused (exit 2)"
else bad "QR6 missing reader rc=$QRC err=[$QER]; short reader rc=$RC err=[$(head -1 "$WORK/q.err")]"; fi

# --- An entry that only QUOTES an earlier one is not an ask ----------------------------------------------------------------
# A STAND-IN READER beside a copy of the validator prints its records verbatim from the file it is given: these cells pin
# the record contract (`Q` = a body line of a quoted entry), not the reader that finds the quote.
#   QS1 the newest entry is quote-only: the older request is judged, its uncovered identifier missing.  QS2 the quote-only
#   entry pinned: refused.  QS3 a quote beside the operator's own words: only the identifier in those words is demanded.
QW="$WORK/q-standin"
mkdir -p "$QW/.git" "$QW/.claude/schemas" "$QW/scripts/ai-dlc" && cp "$HO_SRC" "$QW/.claude/schemas/harness-origin.json" \
  && cp "$VALIDATOR" "$QW/scripts/ai-dlc/validate-request-coverage.sh" && cp "$ANCHOR_SRC" "$QW/scripts/ai-dlc/validate-locked-anchor.sh" \
  || { echo "FIXTURE ERROR: cannot build the stand-in reader's world" >&2; exit 2; }
printf '#!/bin/bash\n# Stand-in for the record contract of td_entries: the file IS the records.\ntd_entries() { cat "$1"; }\n' \
  > "$QW/scripts/ai-dlc/timed-decision.sh"
QW_ASK='H 2026-08-02T08:00:00Z -- (typed)
F - Session: sess-a
F - SHA256: aaaa
B Ship CO-S41-ALPHA and CO-S41-GAMMA.'
QW_QUOTE='H 2026-08-03T08:00:00Z -- (typed)
F - Session: sess-a
F - SHA256: bbbb
Q ## 2026-08-01T08:00:00Z -- (typed)
Q - SHA256: cccc
Q Ship CO-S41-ALPHA and CO-S41-OMEGA.
B '
printf '%s\n' "$QW_ASK" "$QW_QUOTE" Z > "$WORK/q-only.rec"
printf '%s\n' "$QW_ASK" "$QW_QUOTE" 'B Now take CO-S41-DELTA.' Z > "$WORK/q-own.rec"
q_run "$QW/scripts/ai-dlc/validate-request-coverage.sh" "$WORK/q-only.rec" "$WORK/q-alpha.md"
if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-GAMMA " ] && grep -q '^request: 2026-08-02T08:00:00Z ' "$WORK/q.out"; then
  ok "QS1 a newest entry that only quotes is passed over: the older request is judged (exit 1, its identifier missing)"
else bad "QS1 rc=$RC $(grep '^request:' "$WORK/q.out") missing=[$(q_miss)] err=[$(head -1 "$WORK/q.err")]"; fi
q_run "$QW/scripts/ai-dlc/validate-request-coverage.sh" "$WORK/q-only.rec" "$WORK/q-alpha.md" --cite-sha bbbb
if [ "$RC" = 2 ] && grep -q 'SHA256 bbbb resolves to an entry that only quotes an earlier one' "$WORK/q.err"; then
  ok "QS2 a pinned entry that only quotes is refused by name (exit 2)"
else bad "QS2 rc=$RC $(grep '^request:' "$WORK/q.out") missing=[$(q_miss)] err=[$(head -1 "$WORK/q.err")]"; fi
q_run "$QW/scripts/ai-dlc/validate-request-coverage.sh" "$WORK/q-own.rec" "$WORK/q-alpha.md"
if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-DELTA " ] && grep -q '^request: 2026-08-03T08:00:00Z ' "$WORK/q.out"; then
  ok "QS3 a quote beside own words: only the identifier in the operator's own words is demanded"
else bad "QS3 rc=$RC $(grep '^request:' "$WORK/q.out") missing=[$(q_miss)] err=[$(head -1 "$WORK/q.err")]"; fi

# The same state through the REAL reader: the newest message is a byte-identical copy of the entry before it and nothing else.
# Both requests name the same identifiers, so the `request:` line is what tells which one was judged.
Q_COPY="$(q_entry 2026-08-02T08:00:00Z sess-a 'Ship CO-S41-ALPHA and CO-S41-GAMMA.')"
{ printf '# Operator Requests\n\n---\n\n%s\n\n' "$Q_COPY"; q_entry 2026-08-03T08:00:00Z sess-b "$Q_COPY"; } > "$WORK/q-copy.md"
q_run "$VALIDATOR" "$WORK/q-copy.md" "$WORK/q-alpha.md"
if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-GAMMA " ] && grep -q '^request: 2026-08-02T08:00:00Z ' "$WORK/q.out"; then
  ok "QS4 the real reader: a newest message that is only a copy of the entry before it is passed over, the older request is judged"
else bad "QS4 rc=$RC $(grep '^request:' "$WORK/q.out") missing=[$(q_miss)] err=[$(head -1 "$WORK/q.err")]"; fi
q_run "$VALIDATOR" "$WORK/q-copy.md" "$WORK/q-alpha.md" --cite-sha "$(printf '%s' "$Q_COPY" | shasum -a 256 | cut -d' ' -f1)"
if [ "$RC" = 2 ] && grep -q 'resolves to an entry that only quotes an earlier one (2026-08-03T08:00:00Z ' "$WORK/q.err"; then
  ok "QS5 the real reader: that copying message pinned by its hash is refused by name (exit 2)"
else bad "QS5 rc=$RC $(grep '^request:' "$WORK/q.out") missing=[$(q_miss)] err=[$(head -1 "$WORK/q.err")]"; fi

# --- Check 33's own gate row judges the CITED request ----------------------------------------------------------------------
# The row is read from gates/planning.arms and expanded by the runner's own load_arms and build_argv, then run in a world of
# two requests whose brief covers the OLDER one only. One property apart:
#   CS1 the snapshot cites the older request: PASS on it.  CS2 `user_request_cite: none`, CS3 no snapshot: the newest one is
#   judged and its identifier is missing.  CS4 a cite no entry carries: exit 2.  CS5 --cite-sha wins over the snapshot.
CSW="$WORK/cited"; CSN="$CSW/_bmad-output/pipeline-snapshot.md"
mkdir -p "$CSW/_bmad-output/planning-artifacts/s42" || { echo "FIXTURE ERROR: cannot build the cited world" >&2; exit 2; }
CS_OLD='Ship CO-S41-ALPHA first.'; CS_NEW='Thanks. Also look at CO-S41-DELTA some day.'
cs_sha() { printf '%s' "$1" | shasum -a 256 | cut -d' ' -f1; }
{ printf '# Operator Requests\n\n---\n\n'; q_entry 2026-08-02T08:00:00Z sess-a "$CS_OLD"; q_entry 2026-08-03T08:00:00Z sess-a "$CS_NEW"; } \
  > "$CSW/_bmad-output/operator-requests-history.md"
q_brief "$CSW/_bmad-output/planning-artifacts/s42/locked-requirements.md" CO-S41-ALPHA
CS_ARGV=()
while IFS= read -r _a; do CS_ARGV+=("$_a"); done <<<"$(python3 -B -c '
import sys
sys.path.insert(0, sys.argv[1])
import gate_run
row = [r for r in gate_run.load_arms(sys.argv[2], "planning")["rows"] if r["id"] == "33"][0]
print("\n".join(gate_run.build_argv(row, {"ROOT": sys.argv[3], "SPRINT": "42", "STEP": "requirements.md"})))' \
  "$(dirname "$VALIDATOR")" "$FX_ROOT" "$CSW")"
cs_snap() { printf '# Pipeline Snapshot\n\n## Pipeline Position\n- sprint_id: 42\n- user_request_verbatim: %s\n- user_request_cite: %s\n' "$CS_OLD" "$1" > "$CSN"; }
cs_run() { # [args...] -> the row's command from the world's root; $WORK/q.out, $WORK/q.err, RC
  ( cd "$CSW" && inproc_run "$VALIDATOR" vrc_main "${CS_ARGV[@]:1}" "$@" ) > "$WORK/q.out" 2> "$WORK/q.err"; RC=$?
}
cs_said() { printf 'rc=%s %s missing=[%s] err=[%s]' "$RC" "$(grep '^request:' "$WORK/q.out")" "$(q_miss)" "$(head -1 "$WORK/q.err")"; }
if [ "${CS_ARGV[0]}" != validate-request-coverage.sh ]; then
  bad "FIXTURE BROKEN: Check 33's row did not expand to the validator (got '${CS_ARGV[0]}')"
else
  cs_snap "$(cs_sha "$CS_OLD")"; cs_run
  if [ "$RC" = 0 ] && grep -q '^PASS:' "$WORK/q.out" && grep -q '^request: 2026-08-02T08:00:00Z ' "$WORK/q.out"; then
    ok "CS1 the gate row judges the request the snapshot cites, not the newer message (exit 0)"
  else bad "CS1 $(cs_said)"; fi
  cs_run --cite-sha "$(cs_sha "$CS_NEW")"
  if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-DELTA " ]; then ok "CS5 an explicit --cite-sha wins over the snapshot's cite"
  else bad "CS5 $(cs_said)"; fi
  cs_snap none; cs_run
  if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-DELTA " ]; then ok "CS2 a snapshot whose cite is none: the newest request is judged"
  else bad "CS2 $(cs_said)"; fi
  cs_snap "$(cs_sha 'never sent')"; cs_run
  if [ "$RC" = 2 ] && grep -q "no captured request carries SHA256 $(cs_sha 'never sent')" "$WORK/q.err"; then ok "CS4 a snapshot cite no entry carries is refused by name (exit 2)"
  else bad "CS4 $(cs_said)"; fi
  rm -f "$CSN"; cs_run
  if [ "$RC" = 1 ] && [ "$(q_miss)" = "CO-S41-DELTA " ]; then ok "CS3 no snapshot: the newest request is judged"
  else bad "CS3 $(cs_said)"; fi
fi

# --- The cli cells (cells.decl): the validator run as a PROGRAM once per distinct CLI outcome --------------------------
# Each `FXCELL=<id> bash` start is compared with the in-process call on the same input: stdout, stderr and exit
# separately, byte for byte. Outcomes: exit 0 PASS (cli-pass), exit 1 dropped identifiers (cli-fail), exit 2 on a
# missing capture file (cli-error). Each cell also asserts its own exit code and a line of output, so two runs that
# both printed nothing cannot read as equivalent.
EQ="$WORK/eq"; mkdir -p "$EQ" || { echo "FIXTURE ERROR: mkdir eq" >&2; exit 2; }
eqv() { # <cell-id> <requests> <brief> -> $EQ/<id>.{ip,cl}.{out,err,rc}
  inproc_run "$VALIDATOR" vrc_main --requests "$2" --brief "$3" --sprint 42 > "$EQ/$1.ip.out" 2> "$EQ/$1.ip.err"; echo "$?" > "$EQ/$1.ip.rc"
  FXCELL="$1" bash "$VALIDATOR" --requests "$2" --brief "$3" --sprint 42 > "$EQ/$1.cl.out" 2> "$EQ/$1.cl.err"; echo "$?" > "$EQ/$1.cl.rc"
  cmp -s "$EQ/$1.ip.out" "$EQ/$1.cl.out" && cmp -s "$EQ/$1.ip.err" "$EQ/$1.cl.err" && cmp -s "$EQ/$1.ip.rc" "$EQ/$1.cl.rc"
}
eq_twin() { printf 'in-process rc=%s out=[%s] err=[%s] / program rc=%s out=[%s] err=[%s]' "$(cat "$EQ/$1.ip.rc")" \
  "$(head -1 "$EQ/$1.ip.out")" "$(head -1 "$EQ/$1.ip.err")" "$(cat "$EQ/$1.cl.rc")" "$(head -1 "$EQ/$1.cl.out")" "$(head -1 "$EQ/$1.cl.err")"; }
eq_cell() { # <cell-id> <want rc> <requests> <brief>
  if eqv "$1" "$3" "$4" && [ "$(cat "$EQ/$1.cl.rc")" = "$2" ] && { [ -s "$EQ/$1.cl.out" ] || [ -s "$EQ/$1.cl.err" ]; }; then
    ok "$1: the program answers exactly as the in-process call does (stdout, stderr, exit $2)"
  else bad "$1: the program and the in-process call differ, or the exit is not $2 ($(eq_twin "$1"))"; fi
}
eq_cell cli-pass 0 "$REQ" "$COVERED"
eq_cell cli-fail 1 "$REQ" "$DROPPED"
eq_cell cli-error 2 "$WORK/nonexistent-requests.md" "$COVERED"

echo
report_end request-coverage
