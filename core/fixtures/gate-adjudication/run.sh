#!/usr/bin/env bash
# gate-adjudication/run.sh — the 3-step proof of validate-gate-adjudication.sh's fail-closed
# contract, plus the DERIVATION assertion.
#
# THE DEFECT THIS EXISTS TO CATCH. The gate-adjudication verdict is the ONE deliverable through
# which the lead adopts the read-and-compare judgment checks. If the validator that
# reads it can be fooled — a missing check that reads as covered, a stale verdict that reads as
# fresh, a bad map value that silently empties the escalated set, an absent file that reads as a
# pass — then a judgment check is adjudicated by no one, which reads EXACTLY like a check that
# passed. This proves each of those blocks.
#
# Structure mirrors the fixture discipline used across this suite:
#   (a) a COMPLETE, all-PASS verdict passes (exit 0) — the sanity baseline;
#   (b) each corruption fails with the RIGHT code (1 = defect, 2 = derivation/absent);
#   (c) restoring passes again (exit 0);
#   and --expected prints EXACTLY the derived set (no hand-list can drift from the map).
set -uo pipefail
# Clear every inherited AI_DLC_* tunable and CLAUDE_PROJECT_DIR so a bare run judges the code, not the caller environment.
for _v in $(env | sed -n 's/^\(AI_DLC_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$_v"; done
unset CLAUDE_PROJECT_DIR

HERE="$(cd "$(dirname "$0")" && pwd)"

# shellcheck source=/dev/null
. "$HERE/../lib/layout.sh" || { echo "FIXTURE ERROR: lib/layout.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/report.sh" || { echo "FIXTURE BROKEN: cannot source lib/report.sh" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/mutant.sh" || { echo "FIXTURE ERROR: lib/mutant.sh not found" >&2; exit 2; }
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE ERROR: lib/inproc.sh not found" >&2; exit 2; }
. "$HERE/../lib/timed-stub.sh" || { echo "FIXTURE BROKEN: cannot source lib/timed-stub.sh" >&2; exit 2; }
# seed.sh carries the pre-wrap consumer gate (the subject's `vga_main() {` line and its column-0 source guard, checked
# BEFORE its own in-process --expected): it exits 3 when the subject predates the wrap (a SKIP on a consumer, FIXTURE
# BROKEN in the distribution), 4 when it carries exactly one half (a respelled subject this fixture cannot drive).
WORK="$(bash "$HERE/seed.sh")"; _seed_rc=$?
case "$_seed_rc" in
  0) : ;;
  3) echo "SKIP: gate-adjudication: validate-gate-adjudication.sh predates the in-process wrap"; fx_skip_exit "$HERE" ;;
  4) bad "validate-gate-adjudication.sh carries one half of the in-process wrap (vga_main line, column-0 source guard) -- a respelled subject this fixture cannot drive"
     report_end gate-adjudication ;;
  *) echo "FIXTURE ERROR: seed failed" >&2; exit 2 ;;
esac
trap 'rm -rf "$WORK"' EXIT
# shellcheck source=/dev/null
. "$WORK/env.sh"
# The pre-wrap gate ran in seed.sh (exit 3/4 above); restate it on the resolved subject before the first load below.
grep -qxF 'vga_main() {' "$VALIDATOR" && grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$VALIDATOR" \
  || { echo "FIXTURE ERROR: $VALIDATOR lost a wrap half after seed.sh checked it" >&2; exit 2; }
# The REQUIRED input of inputs.decl: every assertion below drives this validator, and seed.sh
# has already run it (--expected) to derive the escalated set, so this is the point of first use.
echo "HERMETIC-CONSUMED $VALIDATOR"
[ -f "$(dirname "$VALIDATOR")/gate_adjudication.py" ] && echo "HERMETIC-CONSUMED $(dirname "$VALIDATOR")/gate_adjudication.py"
# The sibling the validator starts for --in-force and --waivers, which FW0 asks in process itself (vlt_main). Its own pre-wrap gate:
# neither half is a sibling that predates the wrap: FW0_PRE is set, FW0 prints its SKIP (FIXTURE BROKEN in the distribution) and every
# other arm still runs. One half FAILS.
SL_V="$(dirname "$VALIDATOR")/validate-suppression-lifetime.sh"
[ -r "$SL_V" ] || { echo "FIXTURE ERROR: cannot read $SL_V" >&2; exit 2; }
echo "HERMETIC-CONSUMED $SL_V"
FW0_PRE=0; _sl_d=0; _sl_g=0
grep -qxF 'vlt_main() {' "$SL_V" && _sl_d=1
grep -qxF '[ "${BASH_SOURCE[0]}" = "$0" ] || return 0' "$SL_V" && _sl_g=1
case "$_sl_d$_sl_g" in
  11) : ;;
  00) FW0_PRE=1 ;;
  *) bad "validate-suppression-lifetime.sh carries one half of the in-process wrap (vlt_main line, column-0 source guard: $_sl_d$_sl_g) -- a respelled subject this fixture cannot drive"
     report_end gate-adjudication ;;
esac

# IN PROCESS (BL-878). The validator is asked through vga_f / vga, which hand the file to lib/inproc.sh's inproc_run:
# nothing is loaded into this shell, inproc_run sources the file inside its own fresh-bash subshell and calls vga_main
# there, logged under the subject's path (its `inproc:` row). The operand is a literal tail, "${_f%/*}/validate-gate-adjudication.sh",
# so arm P2 of scripts/validate-fixture-invocations.sh resolves it; the case refuses (125) any other basename.
# The programs run end to end only in the cells of cells.decl (cli-pass, cli-defect, cli-refuse).
# vga_mark <subject path>: in the pass's own subshell, the #inproc parent marker (scripts/validate-fixture-invocations.sh, "AN IN-PROCESS
# PARENT"): validate-suppression-lifetime.sh, which the validator starts as a program, is logged under it and covered by cells.decl's
# nested row. EVERY pass of the validator carries one, this fixture's here and seed.sh's one there (the judge's marker-row
# equality). The id comes from a counter FILE, since a pass may run in a $( ).
GA_MKF="$WORK/.vga-marks"; : > "$GA_MKF"
vga_mark() {
  local _n
  [ -n "${FXCOUNT_LOG:-}" ] || return 0
  _n="$(wc -l < "$GA_MKF" | tr -d ' ')"; echo x >> "$GA_MKF"
  printf '#inproc\t%s\t\t%s\t%s\n' "i$$.$_n" "${FXCOUNT_PARENT:-}" "$1" 2> /dev/null >> "$FXCOUNT_LOG" || :
  export FXCOUNT_PARENT="i$$.$_n"
}
vga_f() { # vga_f <file> [args...] -> vga_main's stdout, stderr and exit, logged as a pass of $VALIDATOR
  local _f="$1"; shift
  case "$_f" in */validate-gate-adjudication.sh) ;; *) echo "FIXTURE BROKEN: vga_f was handed $_f, not a validate-gate-adjudication.sh" >&2; return 125 ;; esac
  ( [ "$_f" = "$VALIDATOR" ] || INPROC_LOADED="$VALIDATOR"; vga_mark "$VALIDATOR"; inproc_run "${_f%/*}/validate-gate-adjudication.sh" vga_main "$@" )
}
vga() { vga_f "$VALIDATOR" "$@"; }

run() { # run <verdict_path> -> sets RC to the validator's exit code
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
    vga "$GATE_TYPE" "$1" >/dev/null 2>&1
  RC=$?
}

# Rebuild the pristine verdict from the seed's canonical copy before each mutation, so the
# assertions are independent.
PRISTINE="$WORK/pristine.verdict.json"
cp "$VERDICT" "$PRISTINE"
restore() { cp "$PRISTINE" "$VERDICT"; }

py_edit() { # py_edit <code> — mutate $VERDICT in place with a python snippet over `doc`
  python3 - "$VERDICT" "$1" <<'PY'
import json, sys
path, code = sys.argv[1], sys.argv[2]
doc = json.load(open(path))
exec(code)
open(path, "w").write(json.dumps(doc, indent=2) + "\n")
PY
}

echo "gate-adjudication:"

# --- Assertion 0: SANITY (step a) --------------------------------------------
# A complete, all-PASS verdict must PASS. If it does not, every negative below is a false pass.
run "$VERDICT"
if [ "$RC" -eq 0 ]; then
  ok "complete all-PASS verdict → exit 0 (the negatives below mean something)"
else
  bad "FIXTURE BROKEN — pristine all-PASS verdict did not pass (rc=$RC). Every assertion below would be a false pass."
  echo; echo "gate-adjudication: FIXTURE BROKEN" >&2; exit 2
fi

# --- Assertion 1: DERIVATION --------------------------------------------------
# --expected must print EXACTLY the verdict's covered set. A hand-maintained escalation list is
# the exact bug this design removes; assert the two derivations agree.
EXP="$(AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga --expected "$GATE_TYPE" | sort)"
COV="$(python3 -c 'import json,sys; print("\n".join(sorted(v["check_id"] for v in json.load(open(sys.argv[1]))["verdicts"])))' "$VERDICT")"
if [ "$EXP" = "$COV" ]; then
  ok "--expected $GATE_TYPE prints exactly the covered set ($(printf '%s' "$EXP" | tr '\n' ' '))"
else
  bad "--expected does NOT match the verdict's covered set — derivation drift"
fi

# --- Assertion 2: MISSING ESCALATED ID (step b) → exit 1 ---------------------
restore
py_edit 'doc["verdicts"] = doc["verdicts"][:-1]'   # drop one escalated check
run "$VERDICT"
[ "$RC" -eq 1 ] && ok "deleting an escalated entry → exit 1" || bad "a missing escalated check did NOT fail with exit 1 (rc=$RC) — an unadjudicated check reads as clean"

# --- Assertion 3: EMPTY EVIDENCE (step b) → exit 1 ---------------------------
restore
py_edit 'doc["verdicts"][0]["evidence"] = ""'
run "$VERDICT"
[ "$RC" -eq 1 ] && ok "blanking an evidence → exit 1" || bad "empty evidence did NOT fail with exit 1 (rc=$RC) — an unjustified PASS survived"

# --- Assertion 4: BAD VERDICT ENUM (step b) → exit 1 -------------------------
restore
py_edit 'doc["verdicts"][0]["verdict"] = "MAYBE"'
run "$VERDICT"
[ "$RC" -eq 1 ] && ok "verdict:MAYBE → exit 1" || bad "a third verdict value did NOT fail with exit 1 (rc=$RC)"

# --- Assertion 5: MAP ADJUDICATION TYPO (step b) → exit 2 --------------------
# A typo like 'lmm' is a hole in the derivation, not a fourth class. The honest failure is at the
# derivation layer (exit 2), BEFORE any verdict is trusted — else the escalated set silently
# shrinks and a real judgment check is escalated to no one.
restore
BADMAP="$WORK/enforcement-map.bad.yaml"
awk 'BEGIN{d=0} /^    adjudication: llm$/ && !d {sub(/llm/,"lmm"); d=1} {print}' "$MAP" > "$BADMAP"
if ! grep -q 'adjudication: lmm' "$BADMAP"; then
  bad "FIXTURE STALE: no 'adjudication: llm' line to corrupt in the map"
else
  AI_DLC_ENFORCEMENT_MAP="$BADMAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga "$GATE_TYPE" "$VERDICT" >/dev/null 2>&1
  RC=$?
  [ "$RC" -eq 2 ] && ok "an unknown map adjudication value ('lmm') → exit 2 (derivation layer)" || bad "a map typo did NOT fail with exit 2 (rc=$RC) — the escalated set could silently empty"
fi

# --- Assertion 6: ABSENT VERDICT → exit 2 ------------------------------------
restore
run "$WORK/gate-adjudication/does-not-exist.verdict.json"
[ "$RC" -eq 2 ] && ok "an absent verdict → exit 2 (non-delivery, not a clean gate)" || bad "an absent verdict did NOT fail with exit 2 (rc=$RC) — the stale/absent-reads-as-pass hole"

# --- Assertion 7: STALE VERDICT (nonce mismatch) → exit 1 --------------------
# A verdict whose gate_nonce does not match its path stem is a stale or foreign artifact.
restore
py_edit 'doc["gate_nonce"] = "implementation-20260101T000000Z"'
run "$VERDICT"
[ "$RC" -eq 1 ] && ok "a nonce that mismatches the path stem → exit 1 (freshness anchor)" || bad "a stale nonce did NOT fail with exit 1 (rc=$RC)"

# --- Assertion 8: ABSENT gate_series_id → exit 1 -----------------------------
# Without this arm the new required field is asserted by nothing here: it sits in the pristine
# dict, the restore arm passes, and a reader that never looked at it would score identically.
# The series id is what --series groups on; a verdict that omits it is invisible to the stall
# rung, and the rung's own legacy path would count it as a retained prior series rather than a
# missing pass. The per-pass gate is where that has to be caught.
restore
py_edit 'del doc["gate_series_id"]'
run "$VERDICT"
[ "$RC" -eq 1 ] && ok "deleting gate_series_id → exit 1 (the pass would be invisible to --series)" || bad "a verdict with no gate_series_id did NOT fail with exit 1 (rc=$RC) — it would drop out of the stall rung's count"

# --- SF0–SF11: THE PRESCRIBED SERIES-ID FORM ----------------------------------
# A pass minted at or after the validator's SERIES_FORM_FROM carries gate_series_id as
# <gate_type>-s<N>-<TS> with <TS> no later than the nonce. Every case below sits at its OWN
# post-cutoff nonce path (the pristine verdict is pre-cutoff and old-form, and its exit-0 above
# is the control that written history is not re-judged). Each offender is PRESENCE-shaped: it
# must exit 1 AND print the sentence only its own property emits, so a validator refusing for
# another reason does not score. Two near-misses carry every property the offenders lack: the
# series entered AT the nonce (pass 1, which a strict-less-than regression would refuse) and
# entered BEFORE it (a reused series on a later pass).
SF_NONCE="implementation-20261101T120000Z"
SF_PATH="$WORK/gate-adjudication/$SF_NONCE.verdict.json"
sf_case() { # sf_case <series-id> -> RC, and $SF_ERR carries stderr
  python3 - "$PRISTINE" "$SF_PATH" "$SF_NONCE" "$1" <<'PY'
import json, sys
src, out, nonce, sid = sys.argv[1:5]
doc = json.load(open(src))
doc["gate_nonce"] = nonce
doc["gate_series_id"] = sid
open(out, "w").write(json.dumps(doc, indent=2) + "\n")
PY
  SF_ERR="$(AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
    vga "$GATE_TYPE" "$SF_PATH" 2>&1 >/dev/null)"
  RC=$?
}
sf_says() { local n; n="$(grep -cF -- "$1" <<<"$SF_ERR")" || n=0; [ "$n" -gt 0 ]; }
sf_case "implementation-s318-20261101T120000Z"
[ "$RC" -eq 0 ] && ok "SF0: a post-cutoff pass whose series was entered AT its nonce (pass 1) → exit 0" \
  || bad "SF0: a well-formed pass-1 series id was refused (rc=$RC) — the arm cannot tell the prescribed form from a defect: $SF_ERR"
sf_case "implementation-s318-20261101T090000Z"
[ "$RC" -eq 0 ] && ok "SF0b: a post-cutoff pass reusing a series entered BEFORE its nonce → exit 0" \
  || bad "SF0b: a reused series id was refused (rc=$RC): $SF_ERR"
sf_case "implementation-20261101T120000Z"
{ [ "$RC" -eq 1 ] && sf_says "carries no -s<N>- sprint field"; } \
  && ok "SF1: the adjudicator-invented <gate>-<TS> id on a post-cutoff pass → exit 1, named" \
  || bad "SF1: a series id with no -s<N>- field was not refused by the series-form arm (rc=$RC): $SF_ERR"
sf_case "implementation-s318-20261101T120001Z"
{ [ "$RC" -eq 1 ] && sf_says "LATER than this pass's nonce time"; } \
  && ok "SF2: a series-entry time one second after the nonce → exit 1, named" \
  || bad "SF2: a series id minted after its own pass was not refused by the timestamp check (rc=$RC): $SF_ERR"
sf_case "story-s318-20261101T120000Z"
{ [ "$RC" -eq 1 ] && sf_says "does not start with this verdict's gate_type"; } \
  && ok "SF3: a series id prefixed with another gate_type → exit 1, named" \
  || bad "SF3: a foreign gate_type prefix was not refused by the prefix check (rc=$RC): $SF_ERR"
sf_case "implementation-s318-20261101T1200Z"
{ [ "$RC" -eq 1 ] && sf_says "does not end in a <YYYYMMDDTHHMMSSZ>"; } \
  && ok "SF4: a trailing time with four digits, not six → exit 1, named" \
  || bad "SF4: a series id with no trailing timestamp after -s<N>- was not refused (rc=$RC): $SF_ERR"
# SF5–SF11: the optional story slug, which sits BEFORE -s<N>-, and the sprint field's form. The
# accepted slugs are the ones the reference consumer's real story indices produce (4.2a, B6,
# B-1), each entered before its nonce so that only SF0 owns the at-the-nonce boundary. Each
# offender breaks one property and must print the sentence only that property emits.
sf_case "implementation-story4x2a-s318-20261101T090000Z"
[ "$RC" -eq 0 ] && ok "SF5: the slug of story-index 4.2a (story4x2a) before -s<N>- → exit 0" \
  || bad "SF5: a well-formed slug from index 4.2a was refused (rc=$RC): $SF_ERR"
sf_case "implementation-storyb6-s318-20261101T090000Z"
[ "$RC" -eq 0 ] && ok "SF5b: the slug of story-index B6 (storyb6, ends in a letter after lowercasing) → exit 0" \
  || bad "SF5b: a well-formed slug from index B6 was refused (rc=$RC): $SF_ERR"
sf_case "implementation-storybx1-s318-20261101T090000Z"
[ "$RC" -eq 0 ] && ok "SF5c: the slug of story-index B-1 (storybx1) → exit 0" \
  || bad "SF5c: a well-formed slug from index B-1 was refused (rc=$RC): $SF_ERR"
sf_case "implementation-story-4-s318-20261101T120000Z"
{ [ "$RC" -eq 1 ] && sf_says "carries story slug"; } \
  && ok "SF6: a slug holding a hyphen → exit 1, named" \
  || bad "SF6: a hyphenated slug was not refused by the slug form (rc=$RC): $SF_ERR"
sf_case "implementation-storyB6-s318-20261101T120000Z"
{ [ "$RC" -eq 1 ] && sf_says "carries story slug"; } \
  && ok "SF7: a slug carrying an uppercase letter → exit 1, named" \
  || bad "SF7: an uppercase slug was not refused by the slug form (rc=$RC): $SF_ERR"
sf_case "implementation-s318-story4-20261101T120000Z"
{ [ "$RC" -eq 1 ] && sf_says "does not end in a <YYYYMMDDTHHMMSSZ>"; } \
  && ok "SF8: a slug placed AFTER -s<N>- (the dispatch guard's nonce regex can match there) → exit 1, named" \
  || bad "SF8: a slug after the sprint field was not refused (rc=$RC): $SF_ERR"
sf_case "implementation-318-20261101T120000Z"
{ [ "$RC" -eq 1 ] && sf_says "carries no -s<N>- sprint field"; } \
  && ok "SF9: a bare-digit sprint field with no s → exit 1, named" \
  || bad "SF9: a sprint field without its s was not refused (rc=$RC): $SF_ERR"
sf_case "implementation-s0318-20261101T120000Z"
{ [ "$RC" -eq 1 ] && sf_says "a positive integer with no leading zero"; } \
  && ok "SF10: a zero-padded sprint field → exit 1, named" \
  || bad "SF10: a zero-padded sprint was not refused (rc=$RC): $SF_ERR"
sf_case $'implementation-s318-20261101T120000Z\n'
{ [ "$RC" -eq 1 ] && sf_says "does not end in a <YYYYMMDDTHHMMSSZ>"; } \
  && ok "SF11: a series id with a trailing newline → exit 1, named" \
  || bad "SF11: a trailing newline was not refused by the anchored timestamp check (rc=$RC): $SF_ERR"
rm -f "$SF_PATH"

# --- Assertion 9: RESTORE (step c) → exit 0 ----------------------------------
restore
run "$VERDICT"
[ "$RC" -eq 0 ] && ok "restored verdict → exit 0" || bad "the restored pristine verdict did not pass again (rc=$RC)"

# =============================================================================
# S1–S11: the SUPPRESSED carve-out.
#
# THE DEFECT THESE EXIST TO CATCH, IN BOTH DIRECTIONS. A FAIL on an escalated check used to
# block unconditionally, so an operator's in-force suppression could cover a lead-evaluated
# check and never an escalated one. The carve-out closes that — and every way of writing it
# too widely reopens something worse: a suppression that is expired, malformed, filed under
# another catalog, written for a different check, or simply unreadable must still block.
#
# EVERY CASE SETS AI_DLC_ESCALATIONS AND AI_DLC_GATE_METRICS EXPLICITLY. Both channels
# default to the tree the validator resolves — `<root>/docs/escalations/pending.md`, and for
# the metrics the sibling's own locate-from-cwd. On a consumer those are REAL files holding
# REAL in-force suppressions (measured on the reference consumer: one in-force `[core] 16`),
# so a case that leaves either unset is adjudicated against whatever that consumer happens to
# have suppressed this week. The negative cases would go green there for a reason no output
# names, which is this whole fixture's failure mode one level up.
#
# EVERY CASE IS PRESENCE-SHAPED. An exit code alone cannot tell a carve-out that fired for the
# right reason from a validator that never looked: `exit 1` is also what a program that never
# ran produces. Each arm names a token that only its own path emits.
SOUT="$WORK/carveout.out"

# EVERY CASE NAMES A TRANSCRIPT CORPUS TOO. The validator verifies each in-force entry's
# operator citation against `--transcript-dir` before the entry can cover anything, and with no
# corpus it fails closed (S19, S21). The seed's $TDIR carries the quote every seeded entry
# cites, said by the operator, so S1–S17 exercise the join and the lifetime with the citation
# already verified; the third argument overrides the corpus for the cases that are ABOUT it.
runx() { # runx <escalations> <gate-metrics> [<transcript-dir>] — RC and $SOUT from the pristine-plus-mutation verdict
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
  AI_DLC_ESCALATIONS="$1" AI_DLC_GATE_METRICS="$2" \
    vga "$GATE_TYPE" "$VERDICT" --transcript-dir "${3:-$TDIR}" > "$SOUT" 2>&1
  RC=$?
}

# `grep -c` PRINTS ITS ZERO AND EXITS 1, so `n=$(grep -c … || echo 0)` is two lines and the
# arithmetic below would abort the arm with no verdict. Capture first, default on failure.
has() { local n; n="$(grep -cF -- "$1" "$SOUT")" || n=0; [ "$n" -gt 0 ]; }

fail_on() { # fail_on <check_id>… — flip exactly these checks to FAIL in $VERDICT
  python3 - "$VERDICT" "$@" <<'PY'
import json, sys
path, want = sys.argv[1], set(sys.argv[2:])
doc = json.load(open(path))
hit = {v["check_id"] for v in doc["verdicts"] if v["check_id"] in want}
if hit != want:
    sys.stderr.write("FIXTURE STALE: %s not in the verdict\n" % sorted(want - hit))
    sys.exit(2)
for v in doc["verdicts"]:
    if v["check_id"] in want:
        v["verdict"] = "FAIL"
        v["evidence"] = "fixture: seeded FAIL on check %s" % v["check_id"]
open(path, "w").write(json.dumps(doc, indent=2) + "\n")
PY
}

# The tokens each arm demands. Written once here rather than inline, because a token typed
# twice is a token that can drift in one place only.
SUPP_LINE="VALIDATE-GATE-ADJUDICATION: SUPPRESSED — check '$X' FAIL is covered"
BLOCK_X="gate check(s) FAILED per the adjudicator: ['$X']"
BLOCK_Y="gate check(s) FAILED per the adjudicator: ['$Y']"
UNVERIFIED_LINE="VALIDATE-GATE-ADJUDICATION: UNVERIFIED"

# --- S1: an in-force entry naming X, and X FAILs → exit 0 --------------------
restore; fail_on "$X"
runx "$ESC_INFORCE" "$GM_BEFORE"
if [ "$RC" -eq 0 ] && has "$SUPP_LINE" && has "1 FAIL under an in-force"; then
  ok "S1: FAIL on '$X' under an in-force SUPPRESSED entry naming it → exit 0, and the PASS line says 1 FAIL under an in-force entry"
else
  bad "S1: a FAIL covered by a well-formed, in-force suppression did NOT pass (rc=$RC) or printed no SUPPRESSED line — the carve-out this fixture guards is not reachable"
fi

# --- S2: the same entry, a FAIL on a DIFFERENT check → exit 1 ---------------
# X PASSes here, so the block carries no "other FAIL(s)" clause. A suppression is about the
# check it names; anything that reads it as an authorization to proceed past THE GATE would
# pass this, and that is the widest possible wrong fix.
restore; fail_on "$Y"
runx "$ESC_INFORCE" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_Y" && ! has "VALIDATE-GATE-ADJUDICATION: SUPPRESSED" \
   && ! has "other FAIL(s) are under"; then
  ok "S2: an entry naming '$X' does NOT cover a FAIL on '$Y' → exit 1, block names '$Y', nothing suppressed"
else
  bad "S2: a suppression naming '$X' covered a FAIL on '$Y' (rc=$RC) — the carve-out is keyed on the gate, not on the check"
fi

# --- S2b: BOTH fail, one covered → exit 1 with the "other FAIL(s)" clause ----
# The ALLOW twin of S2, one property apart: the same entry, the same two checks, and X now
# failing too. Without it, "no other-FAIL clause" in S2 is satisfied by a validator that never
# writes the clause at all, and the partial-coverage path is asserted by nothing.
restore; fail_on "$X" "$Y"
runx "$ESC_INFORCE" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_Y" && has "$SUPP_LINE" && has "1 other FAIL(s) are under"; then
  ok "S2b: '$X' covered and '$Y' not → exit 1, block names only '$Y', and says 1 other FAIL is under a suppression"
else
  bad "S2b: partial coverage was not reported (rc=$RC) — either the covered FAIL blocked anyway or the block text does not say which FAILs were suppressed"
fi

# --- S3: the entry is EXPIRED → exit 1 --------------------------------------
# Two distinct gate events recorded after the authorization, against `**Expires after:** 1`.
# The token is the sibling's own `in_force=0`: it proves the query RAN and returned nothing,
# which is a different claim from the gate having blocked.
#
# S3 is the ONLY exclusion case keyed on that summary line, and deliberately: its entry is the
# only one that produces no diagnostic, so the summary is all it has. S4, S5 and S8 each key on
# the diagnostic their own exclusion emits instead. Keying all four on the summary would tie
# them to WHEN that line is printed rather than to WHY each entry was excluded, and one change
# to the sibling's exit discipline would then move four cases at once.
restore; fail_on "$X"
runx "$ESC_EXPIRED" "$GM_AFTER"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "in_force=0"; then
  ok "S3: an entry past its 1-gate lifetime (2 gates recorded since authorization) covers nothing → exit 1"
else
  bad "S3: an EXPIRED suppression still covered the FAIL (rc=$RC) — a suppression with no expiry is an override with a new name"
fi

# --- S4: the entry is MALFORMED — no operator citation → exit 1 -------------
# AND IT IS EXCLUDED BY THE SIBLING, not by the citation verifier one screen down. An entry
# with no `**Operator authorization:**` line has no quote, so the verifier would drop it too
# and print its UNVERIFIED line — which would make the sibling's shape exclusion invisible
# from here and let a sibling that lists malformed entries pass this case on the verifier's
# back. The absence of that line is what says the row never reached the verifier.
restore; fail_on "$X"
runx "$ESC_MALFORMED" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "malformed SUPPRESSED entry" && ! has "$UNVERIFIED_LINE"; then
  ok "S4: a SUPPRESSED entry with no **Operator authorization:** covers nothing → exit 1, the sibling says why, and the row never reached the citation verifier"
else
  bad "S4: a malformed suppression covered the FAIL (rc=$RC), or it was excluded only downstream by the citation verifier — an unauthorized entry became an authorization, or the sibling stopped owning the shape"
fi

# --- S5: the CONSUMER'S ORIGINAL SHAPE — fields under DECIDED_AUTONOMOUSLY --
# The status token is the first [A-Z_] run after the label, so this entry classifies as
# DECIDED_AUTONOMOUSLY and its three suppression fields are adjudicated for nothing. It is the
# shape the corpus actually contains; a carve-out that reads the FIELDS rather than the STATUS
# would let a lead's own disposition wave a gate through.
restore; fail_on "$X"
runx "$ESC_DECIDED" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "does not classify as SUPPRESSED"; then
  ok "S5: **Suppresses:**/**Expires after:** under a DECIDED_AUTONOMOUSLY status cover nothing → exit 1"
else
  bad "S5: a non-SUPPRESSED entry carrying suppression fields covered the FAIL (rc=$RC) — the carve-out reads fields, not status"
fi

# --- S6: catalog MISMATCH → exit 1, and the id-only twin → exit 0 -----------
# `in_force=1` in the same output is the load-bearing half: the row IS in force, and the JOIN
# is what rejected it. Without that token this arm passes against a sibling that listed
# nothing, for a reason that has nothing to do with catalogs.
restore; fail_on "$X"
runx "$ESC_OTHERCAT" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "in_force=1"; then
  ok "S6-mismatch: an in-force entry for [extension:foo] '$X' does not cover core's '$X' → exit 1"
else
  bad "S6-mismatch: a suppression in a FOREIGN catalog covered this verdict's check (rc=$RC) — ids collide across catalogs and this join is what separates them"
fi

restore; fail_on "$X"
runx "$ESC_NOCAT" "$GM_BEFORE"
if [ "$RC" -eq 0 ] && has "$SUPP_LINE"; then
  ok "S6-idonly: an entry written **Suppresses:** '$X' with no [catalog] prefix matches on the id alone → exit 0"
else
  bad "S6-idonly: the lenient no-prefix form the lifetime parser accepts was NOT honoured (rc=$RC) — the catalog compare rejects the form the corpus is allowed to write"
fi

# --- S7: no escalations file at all → exit 1, fail-closed and named --------
restore; fail_on "$X"
runx "$ESC_MISSING" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "no-escalations-file"; then
  ok "S7: an unreadable escalations path → exit 1 and the block says 'no-escalations-file'"
else
  bad "S7: a missing escalations file did not fail closed (rc=$RC) — a suppression that cannot be read must cover nothing, and the block must say which absence it was"
fi

# --- S8: a terminal entry whose PROSE names the check → exit 1 -------------
# Kills a carve-out written as a grep for `Check <id>` over pending.md. The prose citation is
# how a RESOLVED entry describes what it closed; reading it as an authorization means every
# discussion of a check becomes a licence to fail it.
restore; fail_on "$X"
runx "$ESC_RESOLVED" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "entry names check(s)"; then
  ok "S8: a RESOLVED entry mentioning 'Check $X' in prose, with no **Suppresses:** field, covers nothing → exit 1"
else
  bad "S8: prose naming the check covered the FAIL (rc=$RC) — the carve-out is a text search, not a field join"
fi

# --- S9: the verdict's OWN catalog is foreign → exit 1 ---------------------
# The near-miss that SUPPORTS the fix, and the mirror of S6-mismatch: the entry is core's, the
# VERDICT is an extension's. One entry, two directions; a join tested from one side only reads
# as working while comparing nothing.
restore; fail_on "$X"
py_edit 'doc["catalog"] = "extension:foo"'
runx "$ESC_INFORCE" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "in_force=1"; then
  ok "S9: an in-force [core] entry does not cover a verdict whose own catalog is 'extension:foo' → exit 1"
else
  bad "S9: a core suppression covered an extension's verdict (rc=$RC) — the join ignores the verdict's catalog field"
fi

# --- S10: all PASS with an in-force entry present → the OLD line, unchanged -
# The carve-out must be invisible when it carves nothing. If the summary line changes shape on
# every gate that happens to have a live suppression, every downstream reader of that line has
# been rewritten by a change that was supposed to be conditional.
restore
runx "$ESC_INFORCE" "$GM_BEFORE"
if [ "$RC" -eq 0 ] && has "all PASS)" && ! has "VALIDATE-GATE-ADJUDICATION: SUPPRESSED"; then
  ok "S10: an all-PASS verdict with an in-force entry present → exit 0 and the unchanged 'all PASS)' line"
else
  bad "S10: the all-PASS summary line changed, or something was reported as SUPPRESSED with no FAIL to suppress (rc=$RC)"
fi

# --- S11: an entry naming a PREFIX of the failing id → exit 1 -------------
# '$XPFX' is an escalated check in its own right and the first character of '$X'. A join
# written with startswith/`in`/a substring test covers X from this entry and cannot be told
# from a correct one by any case above.
restore; fail_on "$X"
runx "$ESC_PREFIX" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "in_force=1"; then
  ok "S11: an in-force entry naming '$XPFX' does not cover a FAIL on '$X' → exit 1 (no prefix or substring match)"
else
  bad "S11: an entry naming '$XPFX' covered a FAIL on '$X' (rc=$RC) — the check id is matched by prefix or substring, so a short id suppresses every longer one"
fi

# --- S12: the bare-id entry against a FOREIGN verdict catalog → exit 1 -----
# The other half of S6-idonly, and the one that says what a missing bracket MEANS. A row with
# no `[catalog]` counts as core and nothing else, because the sibling resolves ids against the
# core catalog alone — so an author error that drops the required field must not buy WIDER
# coverage than writing it correctly would. Without this case, reading the empty catalog as a
# wildcard passes S6-idonly, S6-mismatch and S9 alike.
restore; fail_on "$X"
py_edit 'doc["catalog"] = "ext:gate-validation-domain"'
runx "$ESC_NOCAT" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "in_force=1" \
   && ! has "VALIDATE-GATE-ADJUDICATION: SUPPRESSED"; then
  ok "S12: a bare-id entry (no [catalog]) does NOT cover '$X' in a verdict whose catalog is 'ext:gate-validation-domain' → exit 1"
else
  bad "S12: an entry that named no catalog covered an extension's verdict (rc=$RC) — a dropped bracket is being read as EVERY catalog, which is wider coverage than writing it correctly"
fi

# --- S13: one malformed entry beside one good one → the good one still holds -
# Every other case's file holds a single entry, so none of them can tell "this ENTRY was
# excluded" from "this FILE was refused". Two implementations fail here and pass everything
# else: one that treats any malformed entry as poisoning the file, and one that folds the
# sibling's stderr into the rows it parses. The malformed entry names a different check, so the
# coverage of '$X' can only have come from the well-formed one.
restore; fail_on "$X"
runx "$ESC_MIXED" "$GM_BEFORE"
if [ "$RC" -eq 0 ] && has "$SUPP_LINE" && has "malformed SUPPRESSED entry"; then
  ok "S13: a malformed entry beside a well-formed in-force one is diagnosed and does NOT withdraw the carve-out → exit 0"
else
  bad "S13: a malformed entry elsewhere in the file cost the well-formed entry its carve-out (rc=$RC) — a diagnostic is being read as a refusal, or the sibling's stderr is being parsed as rows"
fi

# --- S14: the lifetime cannot be COUNTED → exit 1 --------------------------
# The same expired entry as S3, with the timeline pointed at a file that is not there. Both
# states arrive at the sibling as GATES_N=0, and reading that as "nothing has elapsed" made an
# expired suppression in force from any cwd where the metrics did not resolve — a fail-OPEN
# reachable by a typo in one environment variable. The rows become gate passage, so the query
# must decline exactly where the lifetime arm declines.
restore; fail_on "$X"
runx "$ESC_EXPIRED" "$GM_MISSING"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "NOT listed in force" && has "gates_recorded=NONE"; then
  ok "S14: an entry whose lifetime cannot be counted (no metrics file found) is NOT in force → exit 1, and the sibling says why"
else
  bad "S14: an unmeasurable lifetime was read as a licence (rc=$RC) — an expired suppression is in force from any cwd where the timeline does not resolve"
fi

# --- S15: the FRESH CONSUMER control → exit 0 ------------------------------
# The ALLOW twin of S14, one property apart: the metrics file EXISTS and records no gate. That
# is a consumer that has genuinely run none yet, and its fresh suppression is in force at 0
# elapsed. Without this case S14 is satisfied by a guard that simply refuses every suppression
# whenever GATES_N is 0, which would wedge every new consumer's first gate.
restore; fail_on "$X"
runx "$ESC_INFORCE" "$GM_EMPTY"
if [ "$RC" -eq 0 ] && has "$SUPP_LINE"; then
  ok "S15: an EXISTING but empty gate timeline is a consumer with no gate yet, not an unreadable one → exit 0"
else
  bad "S15: a fresh consumer's first suppression was refused because its timeline is empty (rc=$RC) — 'no gate recorded' and 'no timeline found' are being treated as one state"
fi

# --- S16: an all-PASS verdict does not ASK the sibling ---------------------
# The parse is hundreds of KB on a real consumer and a verdict with no FAIL has nothing to
# cover. The absence of the sibling's summary line is the only observable that says the query
# was skipped rather than asked and answered empty; S10 already holds the exit and the summary
# line, so this arm owns the skip alone.
restore
runx "$ESC_INFORCE" "$GM_BEFORE"
if [ "$RC" -eq 0 ] && has "all PASS)" && ! has "IN-FORCE:"; then
  ok "S16: an all-PASS verdict skips the in-force query entirely → exit 0 and no IN-FORCE: line"
else
  bad "S16: the sibling was asked on a verdict with no FAIL to cover (rc=$RC) — every all-PASS gate pays a parse of the whole escalations file"
fi

# --- S17: THE TIMELINE IS FOUND FROM THE PROJECT ROOT, NOT FROM THE CWD -----
# Every case above sets AI_DLC_GATE_METRICS, so none of them exercises the resolution this
# script actually performs on a live gate: the sibling is invoked with no `--gate-metrics` and
# LOCATES the timeline itself. It did that from the process CWD before the project root, and
# `verdict.sh` runs wherever the lead's session happens to be. So a suppression's lifetime was
# counted against whatever project the cwd belonged to.
#
# THE WORLD IS A PAIR: a root carrying a timeline that leaves the entry in force, and a decoy
# cwd carrying one that expires it. The two are asserted to DIFFER before the arm is read.
GA_CWD_ROOT="$WORK/cwd-root"
GA_CWD_DECOY="$WORK/cwd-decoy"
mkdir -p "$GA_CWD_ROOT/_bmad-output/implementation-artifacts" \
         "$GA_CWD_DECOY/_bmad-output/implementation-artifacts"
cp "$GM_BEFORE" "$GA_CWD_ROOT/_bmad-output/implementation-artifacts/gate-metrics.jsonl"
cp "$GM_AFTER"  "$GA_CWD_DECOY/_bmad-output/implementation-artifacts/gate-metrics.jsonl"
if cmp -s "$GA_CWD_ROOT/_bmad-output/implementation-artifacts/gate-metrics.jsonl" \
          "$GA_CWD_DECOY/_bmad-output/implementation-artifacts/gate-metrics.jsonl"; then
  bad "S17-pre: FIXTURE BROKEN — the root and decoy timelines are identical, so the arm below agrees for free"
else
  ok "S17-pre: the seeded root timeline and the decoy cwd's timeline DIFFER (in force vs expired)"
fi

# The differential's other side, established first: driven with the decoy's timeline handed in
# explicitly, this same verdict BLOCKS. So an exit 0 below can only mean the root's file was read.
restore; fail_on "$X"
runx "$ESC_INFORCE" "$GA_CWD_DECOY/_bmad-output/implementation-artifacts/gate-metrics.jsonl"
if [ "$RC" -eq 1 ] && has "$BLOCK_X"; then
  ok "S17-pre: handed the decoy's timeline explicitly, the same entry is EXPIRED and the gate blocks"
else
  bad "S17-pre: FIXTURE BROKEN — the decoy timeline does not expire the entry (rc=$RC), so S17 cannot tell which file was read"
fi

restore; fail_on "$X"
GA_S17_OUT="$WORK/s17.out"
( cd "$GA_CWD_DECOY" && AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
    AI_DLC_ESCALATIONS="$ESC_INFORCE" AI_DLC_PROJECT_ROOT="$GA_CWD_ROOT" \
    vga "$GATE_TYPE" "$VERDICT" --transcript-dir "$TDIR" ) > "$GA_S17_OUT" 2>&1
GA_S17_RC=$?
GA_S17_N="$(grep -cF -- "$SUPP_LINE" "$GA_S17_OUT")" || GA_S17_N=0
if [ "$GA_S17_RC" -eq 0 ] && [ "$GA_S17_N" -gt 0 ]; then
  ok "S17: with no AI_DLC_GATE_METRICS, run from a cwd whose own timeline expires the entry, the carve-out still fires — the sibling was pointed at the gate's project root"
else
  bad "S17: the carve-out did not fire (rc=$GA_S17_RC) — the sibling counted the cwd project's gates, or was never told which root this gate belongs to"
fi

# =============================================================================
# S18–S22: THE CITATION IS VERIFIED, and an entry whose quote no operator said covers nothing.
#
# THE DEFECT. The sibling checks that `**Operator authorization:**` carries a timestamp and a
# quote; nothing here compared the quote to anything, so a lead could write its own gate
# passage into pending.md and this validator adopted it — measured on this very seed: a
# well-formed in-force entry with no transcript corpus anywhere exited 0 with the SUPPRESSED
# line. The remediation guard already verifies the same rows with the same predicate
# (`validate-steering-budget.sh --cite`); these cases hold the gate to it too.
#
# THE TWO WRONG FIXES THESE ARE SHAPED AGAINST. (1) A verifier that greps the corpus for the
# words: it accepts $TDIR_FORGED, where the words sit only in an assistant turn and a
# tool_result, and S18 is the case that kills it. (2) A verifier that treats "no corpus given"
# as "nothing to verify" and keeps the rows: S19 and S21 kill it, and S20 holds the single-file
# fallback so the fix cannot simply demand a directory. S22 holds that rows are NARROWED, not
# discarded as a set, when one of two entries fails to verify.
# =============================================================================

# --- S18: the words are in the corpus, and no operator said them → exit 1 --
restore; fail_on "$X"
runx "$ESC_INFORCE" "$GM_BEFORE" "$TDIR_FORGED"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "$UNVERIFIED_LINE" \
   && has "unverified-citation: 1 in-force" && ! has "$SUPP_LINE"; then
  ok "S18: an in-force entry whose quote appears only in an assistant turn and a tool_result covers nothing → exit 1, and the block says unverified-citation: 1"
else
  bad "S18: a FORGED citation covered the FAIL (rc=$RC) — the verifier is a text search over the corpus rather than the genuine-operator predicate, or the block does not say the citation failed to verify"
fi

# --- S19: NO corpus named at all → exit 1, fail-closed and named ------------
restore; fail_on "$X"
AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
AI_DLC_ESCALATIONS="$ESC_INFORCE" AI_DLC_GATE_METRICS="$GM_BEFORE" \
  vga "$GATE_TYPE" "$VERDICT" > "$SOUT" 2>&1
RC=$?
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "no-transcript" && ! has "$SUPP_LINE"; then
  ok "S19: run with neither --transcript nor --transcript-dir, an in-force entry covers nothing → exit 1 and the block says 'no-transcript'"
else
  bad "S19: with no corpus to verify against, the entry still covered the FAIL (rc=$RC) — 'nothing to verify against' is being read as 'verified'"
fi

# --- S20: --transcript is WIDENED to its directory → exit 0 ----------------
# $TFILE does NOT carry the quote; its sibling in the same directory does. The remediation
# guard widens the session transcript it is handed to that directory, and the gate must read
# the same rows against the same corpus or the two disagree about one entry (measured: gate
# NOMATCH, guard MATCH, on this shape). A single-file scan fails this case.
restore; fail_on "$X"
if grep -qF 'proceed past this one' "$TFILE"; then
  bad "S20-pre: FIXTURE BROKEN — the --transcript file itself carries the quote, so this arm cannot tell a widened scan from a single-file one"
else
  ok "S20-pre: the --transcript file does NOT carry the quote; only its sibling does"
fi
AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
AI_DLC_ESCALATIONS="$ESC_INFORCE" AI_DLC_GATE_METRICS="$GM_BEFORE" \
  vga "$GATE_TYPE" "$VERDICT" --transcript "$TFILE" > "$SOUT" 2>&1
RC=$?
if [ "$RC" -eq 0 ] && has "$SUPP_LINE"; then
  ok "S20: --transcript naming a file whose SIBLING carries the operator's words verifies the entry → exit 0 (the file is widened to its corpus, as the guard does)"
else
  bad "S20: --transcript was scanned as a single file (rc=$RC) — the gate reads a narrower corpus than the guard reads for the same rows, and the two disagree about the same entry"
fi

# --- S23: the verifier FAILS (node off PATH) → exit 1, reported as tooling ---
# A verifier that cannot run is not a finding that the operator's words were invented. The
# entry still covers nothing (fail closed) but the line and the block reason must say the
# verifier failed, not that no operator said it. The control asserts node is genuinely absent
# under the stripped PATH before the arm is read.
restore; fail_on "$X"
# Under hermetic-run.sh node's dir IS the tool farm and the whole of PATH, so dropping that dir would empty PATH
# and take bash with it. The dir is replaced by a dir of links to every entry but `node` instead: links, not a
# cp -R, because outside the sandbox node's dir can hold the node binary itself (nvm), which a copy would duplicate.
GA_NODE_DIR="$(dirname "$(command -v node 2>/dev/null || echo /nonexistent/node)")"
GA_NN="$GA_NODE_DIR"
if [ -d "$GA_NODE_DIR" ]; then
  GA_NN="$(mktemp -d "$WORK/nonode.XXXXXX")" || { echo "FIXTURE ERROR: mktemp for the node-less PATH dir failed" >&2; exit 2; }
  for ga_e in "$GA_NODE_DIR"/*; do
    [ "${ga_e##*/}" = node ] || [ ! -e "$ga_e" ] || ln -s "$ga_e" "$GA_NN/${ga_e##*/}" \
      || { echo "FIXTURE ERROR: could not link $ga_e into $GA_NN" >&2; exit 2; }
  done
fi
GA_P2="$(printf '%s' "$PATH" | tr ':' '\n' | GA_D="$GA_NODE_DIR" GA_N="$GA_NN" awk '$0 == ENVIRON["GA_D"] { print ENVIRON["GA_N"]; next } { print }' | paste -sd: -)"
# Under hermetic-run.sh the undeclared-tool trap dir (marked .hr-trap-farm) follows the farm and holds a stub named
# node, so it is dropped as well.
GA_P2="$(printf '%s' "$GA_P2" | tr ':' '\n' | while IFS= read -r ga_d; do [ -f "$ga_d/.hr-trap-farm" ] || printf '%s\n' "$ga_d"; done | paste -sd: -)"
if [ -n "$(PATH="$GA_P2" command -v node 2>/dev/null)" ]; then
  bad "S23-pre: FIXTURE BROKEN — node is still on PATH after stripping $GA_NODE_DIR, so the verifier-failure arm cannot be built"
else
  ok "S23-pre: node is absent under the stripped PATH (control), so the verifier below cannot run"
  PATH="$GA_P2" AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
  AI_DLC_ESCALATIONS="$ESC_INFORCE" AI_DLC_GATE_METRICS="$GM_BEFORE" \
    vga "$GATE_TYPE" "$VERDICT" --transcript-dir "$TDIR" > "$SOUT" 2>&1
  RC=$?
  if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "VALIDATE-GATE-ADJUDICATION: UNVERIFIABLE" \
     && has "verifier-error: 1 in-force" && ! has "no genuine operator turn" && ! has "$SUPP_LINE"; then
    ok "S23: with the verifier unable to run, the entry covers nothing → exit 1, and the line and the block say the VERIFIER failed rather than that the citation is forged"
  else
    bad "S23: a verifier that could not run was read as a verdict (rc=$RC) — either the entry still covered the FAIL, or a tooling failure was printed as an accusation of forgery"
  fi
fi

# --- S21: a directory with NO *.jsonl is not a corpus → exit 1 -------------
restore; fail_on "$X"
runx "$ESC_INFORCE" "$GM_BEFORE" "$TDIR_EMPTY"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "no-transcript" && ! has "$SUPP_LINE"; then
  ok "S21: --transcript-dir naming a directory that holds no *.jsonl is no corpus → exit 1 and the block says 'no-transcript'"
else
  bad "S21: an EXISTING directory with nothing in it was accepted as a corpus (rc=$RC) — '-d' answers whether the path exists, never whether it holds ground truth"
fi

# --- S22: two entries, one genuine and one forged → rows NARROWED ----------
# X's quote is in the corpus and Y's is not; both FAIL. The verified row must still cover X
# while the forged one covers nothing about Y, and the block must say both things.
restore; fail_on "$X" "$Y"
runx "$ESC_TWOQUOTES" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_Y" && ! has "$BLOCK_X" && has "$SUPP_LINE" \
   && has "$UNVERIFIED_LINE" && has "unverified-citation: 1 in-force" && has "1 other FAIL(s) are under"; then
  ok "S22: a genuine entry beside a forged one: '$X' stays covered, '$Y' blocks, and the block says unverified-citation: 1 and 1 other FAIL under a suppression"
else
  bad "S22: rows were not narrowed by the citation check (rc=$RC) — either the forged entry poisoned the genuine one, or the forged one covered '$Y' anyway"
fi

# --- S24: the words are in the corpus, and the HARNESS said them → exit 1 --
# The near-miss S18 cannot reach. S18's forgery is structural -- an assistant turn and a
# tool_result, shapes the predicate already rejects by TYPE. This corpus holds a `type:"user"`
# record whose content is a plain string, the exact shape a typed turn has, differing from one
# only by the `isMeta:true` flag Claude Code sets on records IT injected. Measured on the
# reference consumer: 90 of the 984 records the predicate accepted as operator text carried it.
# A lead cannot make the harness inject arbitrary text, so this is not a forgery surface; it is
# a record class that is not an operator turn being counted as one.
restore; fail_on "$X"
runx "$ESC_INFORCE" "$GM_BEFORE" "$TDIR_META"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "$UNVERIFIED_LINE" && ! has "$SUPP_LINE"; then
  ok "S24: an in-force entry whose quote appears only in an isMeta harness injection covers nothing → exit 1"
else
  bad "S24: a harness-injected record verified the citation (rc=$RC) — the predicate reads the bytes of a user record and not the flag saying who wrote it"
fi

# --- S25: the quote is GENUINE and the TIMESTAMP is not → exit 1 -----------
# ONE PROPERTY from S1: same catalog, same check, same lifetime, same words, same corpus, and
# only the authorization timestamp moved -- to a day before the operator said them. Every arm
# keyed on the words alone passes this entry, which is what made it invisible: unbounded, the
# corpus is the project's whole session history and any phrase the operator ever typed verifies
# a citation filed at any time.
restore; fail_on "$X"
runx "$ESC_STALE_TS" "$GM_BEFORE"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "$UNVERIFIED_LINE" && ! has "$SUPP_LINE"; then
  ok "S25: an in-force entry citing real operator words from a DIFFERENT day covers nothing → exit 1"
else
  bad "S25: a citation whose words were said a day after its own authorization timestamp still covered the FAIL (rc=$RC) — the citation verifier is not bounded to the moment the entry claims"
fi

# --- S26: the stamp is three weeks AFTER the operator spoke → exit 1 -------
# THE MIRROR OF S25, and the direction a lead actually forges: nobody writes an entry and then
# waits for the operator to say something, they write today's entry and reach back for a phrase
# that already exists. S25 puts the words after the stamp; every out-of-window seed in every
# channel did, and a window refusing only that side passed all of them while accepting this.
restore; fail_on "$X"
runx "$ESC_FUTURE_TS" "$GM_BEFORE" "$TDIR"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "$UNVERIFIED_LINE" && ! has "$SUPP_LINE"; then
  ok "S26: an in-force entry whose stamp is three weeks AFTER the operator spoke covers nothing → exit 1"
else
  bad "S26: a citation reaching three weeks BACKWARD for its words still covered the FAIL (rc=$RC) — the window has no lower side, so the only forgery direction anyone uses is unrefused"
fi

# --- S27: the PASS line says whether the rows were verified with a bound ----
# `cite_ts` requires `T` between the date and the time, so a space, a lowercase `t` or a
# date-only stamp yields no bound and a row is verified against the whole corpus -- a pass that
# read byte-identically to a bounded one. On THIS path the count is held at zero by the SIBLING,
# which refuses a non-canonical stamp as malformed before the row is ever listed in force (S4 is
# that arm). The count is printed anyway: the zero belongs to the sibling's shape guard, not to
# this validator, and if that guard widens this number is what moves.
restore; fail_on "$X"
runx "$ESC_INFORCE" "$GM_BEFORE" "$TDIR"
if [ "$RC" -eq 0 ] && has "$SUPP_LINE" && has "unbounded-citation: 0"; then
  ok "S27: the carve-out PASS line reports unbounded-citation: 0 — a gate log can tell a bounded pass from an unbounded one"
else
  bad "S27: the PASS line does not report the unbounded-verify count (rc=$RC) — an unbounded pass and a bounded one are the same bytes"
fi

# --- S28/S29: the citation FLOOR is measured on the NORMALISED quote --------
# ONE PROPERTY from S1: same catalog, check, lifetime and timestamp, and only the quote moves. The
# caller compared bash `${#ga_quote}` against 12 while `--cite` collapses whitespace and trims, so
# a padded `"          yes"` and twelve spaces verified against ANY in-window operator turn, and
# TDIR_YES holds one (the consumer's typed `1. Yes.\n2. Yes.`, in its second member). S28-twin is
# the ALLOW: the whole incident quote over the same corpus covers the FAIL.
GA_FL_FIRST="$(node -e 'const fs=require("fs");console.log(fs.readdirSync(process.argv[1]).filter(f=>f.endsWith(".jsonl"))[0]||"")' "$TDIR_YES" 2>/dev/null)"
if [ -n "$GA_FL_FIRST" ] && [ "$GA_FL_FIRST" != "b-incident.jsonl" ]; then
  ok "S28-pre: the reader opens $GA_FL_FIRST first in TDIR_YES; the operator's turn is in the second member"
else
  bad "S28-pre: FIXTURE BROKEN — the reader's first member is '$GA_FL_FIRST', so a first-member-only scan could not be told apart"
fi
restore; fail_on "$X"
runx "$ESC_PADDED" "$GM_BEFORE" "$TDIR_YES"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "$UNVERIFIED_LINE" \
   && has "under 12 characters once whitespace is collapsed: 'yes'" && ! has "$SUPP_LINE"; then
  ok "S28: an in-force entry quoting '          yes' covers nothing → exit 1, and the line names the 3-character normalised quote"
else
  bad "S28: a padded quote covered the FAIL or was not named as too short once collapsed (rc=$RC) — the floor is measured on raw bytes"
fi
restore; fail_on "$X"
runx "$ESC_BLANKQ" "$GM_BEFORE" "$TDIR_YES"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "$UNVERIFIED_LINE" \
   && has "under 12 characters once whitespace is collapsed: ''" && ! has "$SUPP_LINE"; then
  ok "S29: an in-force entry quoting twelve spaces covers nothing → exit 1, and the line names the empty normalised quote"
else
  bad "S29: a blank quote covered the FAIL or was not named as too short once collapsed (rc=$RC) — includes(\"\") matches every operator turn"
fi
restore; fail_on "$X"
runx "$ESC_WHOLE" "$GM_BEFORE" "$TDIR_YES"
if [ "$RC" -eq 0 ] && has "$SUPP_LINE"; then
  ok "S28-twin: the whole incident quote '1. Yes. 2. Yes.' over the same corpus covers the FAIL → exit 0"
else
  bad "S28-twin: the operator's whole short answer did not verify (rc=$RC) — S28/S29 cannot tell a floor from a verifier that refuses this corpus"
fi

# ============================================================================
# FW0-FW5: FAIL_WAIVED — a waived FAIL is NOT a pass, and passes the GATE only through a
# waiver that resolves and verifies. Each predicate takes a validator path.
# Every one is PRESENCE-shaped: it demands a line only its path prints.
# ============================================================================
fw_set() { # fw_set <verdict> [<waiver_id>] — check X only; an absent second arg writes no field
  python3 - "$VERDICT" "$X" "$@" <<'PY'
import json, sys
p, x, vd = sys.argv[1], sys.argv[2], sys.argv[3]
d = json.load(open(p))
for v in d["verdicts"]:
    if v["check_id"] == x:
        v["verdict"] = vd
        v["evidence"] = "fixture: check %s failed; seeded %s" % (x, vd)
        d["gate_series_id"] = "implementation-s401-20260715T140322Z"
        if len(sys.argv) > 4:
            v["waiver_id"] = sys.argv[4]
open(p, "w").write(json.dumps(d, indent=2) + "\n")
PY
}
fw_run() { # fw_run <validator> <escalations> <gate-metrics> <transcript-dir> -> RC, $SOUT
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
  AI_DLC_ESCALATIONS="$2" AI_DLC_GATE_METRICS="$3" \
    vga_f "$1" "$GATE_TYPE" "$VERDICT" --transcript-dir "$4" > "$SOUT" 2>&1
  RC=$?
}
W_ID="$(sed -n 's/^## //p' "$ESC_WAIVER" | head -1)"
FW_WAIVED_LINE="VALIDATE-GATE-ADJUDICATION: WAIVED — check '$X' FAIL_WAIVED is covered by its OVERRIDDEN waiver"
# FW1: a FAIL_WAIVED whose waiver_id names the OVERRIDDEN entry, citation genuine -> exit 0, and
# the PASS line counts it as FAIL_WAIVED, never as all-PASS.
fw_p1() { restore; fw_set FAIL_WAIVED "$W_ID"; fw_run "$1" "$ESC_WAIVER" "$GM_WAIVED" "$TDIR"
  [ "$RC" -eq 0 ] && has "$FW_WAIVED_LINE" && has "1 FAIL_WAIVED under a verified waiver" && ! has "all PASS)"; }
# FW2: the same verdict, waiver_id naming no entry -> exit 1, UNWAIVED, X blocks.
fw_p2() { restore; fw_set FAIL_WAIVED "[S401 gate — no such entry] [lead] - 2026-07-02T00:00:00Z"
  fw_run "$1" "$ESC_WAIVER" "$GM_WAIVED" "$TDIR"
  [ "$RC" -eq 1 ] && has "UNWAIVED — check '$X'" && has "$BLOCK_X"; }
# FW3: a waiver_id on a PASS is refused by rules.waiver_id.
fw_p3() { restore; fw_set PASS "$W_ID"; fw_run "$1" "$ESC_WAIVER" "$GM_WAIVED" "$TDIR"
  [ "$RC" -eq 1 ] && has "has verdict 'PASS' and carries a waiver_id"; }
# FW4: a FAIL_WAIVED with no waiver_id at all is refused by rules.waiver_id.
fw_p4() { restore; fw_set FAIL_WAIVED; fw_run "$1" "$ESC_WAIVER" "$GM_WAIVED" "$TDIR"
  [ "$RC" -eq 1 ] && has "has verdict 'FAIL_WAIVED' and no non-empty waiver_id"; }
# FW5: the waiver resolves and its quote is carried only where no operator said it -> exit 1.
fw_p5() { restore; fw_set FAIL_WAIVED "$W_ID"; fw_run "$1" "$ESC_WAIVER" "$GM_WAIVED" "$TDIR_FORGED"
  [ "$RC" -eq 1 ] && has "UNVERIFIED — a waiving escalation entry cites" && has "$BLOCK_X"; }
# FW6-FW8: the waiver is SPRINT-SCOPED (FW1 is case (a), the right sprint's token). The same valid
# OVERRIDDEN entry, citation genuine, with its header's sprint token changed; verdict sprint 401.
fw_hdr() { # fw_hdr <file> <sed s-expression body on line 1> -> prints the new header id
  sed "1s/$2/" "$ESC_WAIVER" > "$1"; sed -n 's/^## //p' "$1" | head -1; }
FW_E6="$WORK/esc/waiver-no-token.md";     FW_I6="$(fw_hdr "$FW_E6" 'S401 gate/gate')"
FW_E7="$WORK/esc/waiver-other-sprint.md"; FW_I7="$(fw_hdr "$FW_E7" 'S401/S402')"
FW_E8="$WORK/esc/waiver-prefix-sprint.md"; FW_I8="$(fw_hdr "$FW_E8" 'S401/S40')"
fw_sp() { # fw_sp <validator> <esc> <id> -> RC, $SOUT
  restore; fw_set FAIL_WAIVED "$3"; fw_run "$1" "$2" "$GM_WAIVED" "$TDIR"; }
# FW6: header carries no sprint token -> UNWAIVED, message names "none" and the verdict's 401.
fw_p6() { fw_sp "$1" "$FW_E6" "$FW_I6"
  [ "$RC" -eq 1 ] && has "UNWAIVED — check '$X'" && has "carries sprint none" && has "verdict's sprint is 401" && has "$BLOCK_X"; }
# FW7: header names a different sprint -> UNWAIVED, message names both.
fw_p7() { fw_sp "$1" "$FW_E7" "$FW_I7"
  [ "$RC" -eq 1 ] && has "UNWAIVED — check '$X'" && has "carries sprint S402" && has "verdict's sprint is 401" && has "$BLOCK_X"; }
# FW8: header token S40 is a prefix of 401 -> UNWAIVED.
fw_p8() { fw_sp "$1" "$FW_E8" "$FW_I8"
  [ "$RC" -eq 1 ] && has "UNWAIVED — check '$X'" && has "carries sprint S40 " && has "$BLOCK_X"; }
FW_PREDS="1 2 3 4 5 6 7 8 9 10"
fw_score() { # <label> <validator>
  local p dead=""
  for p in $FW_PREDS; do "fw_p$p" "$2" || dead="$dead $p"; done
  dead="${dead# }"
  if [ -z "$dead" ]; then ok "$1: FW1-FW10 all hold"; else bad "$1: FW predicate(s) [$dead] failed"; fi
}
# FW9/FW10: a waiver header carrying U+2028 mid-line. The sibling's rows are split on "\n" only, as
# the remediation guard splits them; splitlines() would cut the header at the U+2028. FW9: waiver_id is
# the full header -> WAIVED. FW10 (twin): waiver_id is the fragment before the U+2028 -> UNWAIVED.
# The U+2028 is written by python escape, never pasted.
FW_E9="$WORK/esc/waiver-u2028.md"
python3 - "$ESC_WAIVER" "$FW_E9" <<'PYU'
import sys
L = open(sys.argv[1], encoding="utf-8").read().split("\n")
assert "the operator waived" in L[0]
L[0] = L[0].replace("the operator waived", "the operator\u2028waived")
open(sys.argv[2], "w", encoding="utf-8").write("\n".join(L))
PYU
FW_I9="$(sed -n 's/^## //p' "$FW_E9" | head -1)"
FW_I10="$(python3 -c 'import sys; print(sys.argv[1].split("\u2028")[0])' "$FW_I9")"
[ "$FW_I9" != "$FW_I10" ] || echo "FIXTURE BROKEN: FW9/FW10 header carries no U+2028" >&2
fw_p9() { fw_sp "$1" "$FW_E9" "$FW_I9"
  [ "$RC" -eq 0 ] && has "$FW_WAIVED_LINE" && has "1 FAIL_WAIVED under a verified waiver"; }
fw_p10() { fw_sp "$1" "$FW_E9" "$FW_I10"
  [ "$RC" -eq 1 ] && has "UNWAIVED — check '$X'" && has "$BLOCK_X"; }
fw_score "FW1-FW10 (the shipped validator)" "$VALIDATOR"

# FW0: the consumer-shaped rows. Check 12 writes the adopted FAIL_WAIVED into gate-metrics in
# BOTH spacings; the sibling reads them. A RESOLVED entry naming X FIRES over them (a waived
# FAIL is failing), and is silent over the PASS twin, so the two differ by the verdict alone.
# Both spacings carry the latest row in turn: the full file ends spaced, its first gate unspaced.
if [ "$FW0_PRE" = 1 ]; then
  echo "SKIP FW0: $SL_V predates the in-process wrap; its three cells were not checked"
  fx_dist_layout "$HERE" && fx_skip_exit "$HERE"
else
  GM_WAIVED_U="$WORK/gm-waived-unspaced-latest.jsonl"
  head -2 "$GM_WAIVED" > "$GM_WAIVED_U"
  # A failed load is exit 125, 126 or 127, never the 1 or 0 the arm below requires.
  fw0() { ( INPROC_LOADED=""; inproc_run "${SL_V%/*}/validate-suppression-lifetime.sh" vlt_main --escalations "$ESC_FW0_RESOLVED" --gate-metrics "$1" --enforcement-map "$MAP" ) > "$SOUT" 2>&1; RC=$?; }
  fw0 "$GM_WAIVED";      fw0a="$RC"; fw0a_m=0; has "recorded FAILING" && fw0a_m=1
  fw0 "$GM_WAIVED_U";    fw0b="$RC"; fw0b_m=0; has "recorded FAILING" && fw0b_m=1
  fw0 "$GM_WAIVED_PASS"; fw0c="$RC"
  [ "$fw0c" -eq 0 ] || sed 's/^/        FW0-pass-twin: /' "$SOUT" | head -6
  if [ "$fw0a" -eq 1 ] && [ "$fw0a_m" -eq 1 ] && [ "$fw0b" -eq 1 ] && [ "$fw0b_m" -eq 1 ] && [ "$fw0c" -eq 0 ]; then
    ok "FW0: consumer-shaped FAIL_WAIVED rows (latest spaced, and latest unspaced) are read as FAILING, never PASS; the PASS twin is clean"
  else
    bad "FW0: a FAIL_WAIVED gate-metrics row read as PASS (spaced rc=$fw0a/$fw0a_m unspaced rc=$fw0b/$fw0b_m pass-twin rc=$fw0c)"
  fi
fi

# --- restore, once more, after the carve-out arms ---------------------------
restore
run "$VERDICT"
[ "$RC" -eq 0 ] && ok "restored verdict after the carve-out arms → exit 0" || bad "the pristine verdict did not pass after the carve-out arms (rc=$RC)"

# ============================================================================
# THE DISPATCH BINDING — a nonce with no dispatch at or after it is not a pass.
# ============================================================================
# Every field the arms above read is written by whoever wrote the file, the nonce and the
# stem both, so the freshness anchor anchors the file to itself. The reference consumer holds
# a verdict that satisfies all of them and that no gate entry ever minted:
# `gate-adjudication/planning-20260902T160000Z.verdict.json`, a 16:00:00Z nonce whose
# adjudicator was dispatched at 13:57:46Z. What separates it from a real pass is ORDER, in
# records written by hooks off a clock, and these arms are the pair that shows the validator
# reads them.
#
# THE ARMS BELOW MUST COME IN PAIRS. A binding arm that refuses everything passes every
# negative here; a binding arm that refuses nothing passes every positive. Each negative
# therefore sits beside the near-miss it must NOT catch.
GA_LEDGER="$WORK/spawn-ledger.jsonl"
GA_WRITES="$WORK/gate-adjudication/.verdict-writes.jsonl"
ga_clean_ledgers() { rm -f "$GA_LEDGER" "$GA_WRITES"; }
# TWO ROWS, AND THE FIRST ONE IS THE EPOCH. A ledger holding only the dispatch under test
# makes that dispatch the EARLIEST row, so a nonce before it is EXEMPT and every "binds"
# arm below passes by exemption rather than by binding — measured: the 20s-after arm and a
# 901s-after arm both read exit 0 with a one-row ledger. A remediator row two weeks before
# the nonce pins the epoch, so the only way to exit 0 is to bind.
ga_ledger() { # <dispatch-ts>
  printf '{"v":1,"ts":"2026-07-01T00:00:00Z","sprint":1,"name":"remediator-seed","role":"remediator"}\n{"v":1,"ts":"%s","sprint":1,"name":"gate-adjudicator-seed","role":"gate-adjudicator"}\n' "$1" > "$GA_LEDGER"
}
ga_ledger_only() { # <dispatch-ts> -- ONE row, so the dispatch IS the epoch; the pre-migration arm's shape
  printf '{"v":1,"ts":"%s","sprint":1,"name":"gate-adjudicator-seed","role":"gate-adjudicator"}\n' "$1" > "$GA_LEDGER"
}
ga_writerow() { # <ts> <stem> <agent_id>
  printf '{"v":1,"ts":"%s","stem":"%s","agent_id":"%s","session":"t","tool":"Write"}\n' "$1" "$2" "$3" > "$GA_WRITES"
}
ga_run() { # -> RC, and GA_OUT carries the message
  GA_OUT="$(AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
              vga "$GATE_TYPE" "$VERDICT" 2>&1)"
  RC=$?
}
ga_unbound() { case "$GA_OUT" in *"bound to NO dispatch"*) return 0 ;; esac; return 1; }

ga_clean_ledgers
ga_run
if [ "$RC" -eq 0 ] && ! ga_unbound; then
  ok "BINDING: with NO ledger of any kind the arm reports nocorpus and blocks nothing — a consumer that has never run the dispatch guard is not wedged"
else
  bad "BINDING: an absent ledger blocked the gate (rc=$RC) — the arm errors on correct data"
fi

# The nonce is minted at gate ENTRY and the adjudicator dispatched after it.
ga_ledger "2026-07-15T14:03:42Z"
ga_run
if [ "$RC" -eq 0 ] && ! ga_unbound; then
  ok "BINDING: a gate-adjudicator dispatched 20s AFTER the nonce binds the pass → exit 0"
else
  bad "BINDING: an honestly ordered pass was refused (rc=$RC) — the arm denies real gates"
fi

# One field moves: the same dispatch, 20s BEFORE the nonce. That is the whole difference
# between a nonce minted at gate entry and one invented afterwards.
ga_ledger "2026-07-15T14:03:02Z"
ga_run
if [ "$RC" -eq 1 ] && ga_unbound; then
  ok "BINDING: the SAME dispatch 20s BEFORE the nonce does not bind it → exit 1 (order is the discriminator)"
else
  bad "BINDING: a nonce minted after its own dispatch passed (rc=$RC) — the arm is not reading the order"
fi

# THE WINDOW'S UPPER BOUND, from both sides one property apart. The nonce is 14:03:22Z; a
# dispatch 899s after it binds and one 901s after it does not. Without this pair the window's
# size is asserted by nothing here, and a window widened to 10^9 passed every arm.
ga_ledger "2026-07-15T14:18:21Z"
ga_run
if [ "$RC" -eq 0 ] && ! ga_unbound; then
  ok "BINDING: a gate-adjudicator dispatched 899s AFTER the nonce binds the pass → exit 0"
else
  bad "BINDING: a dispatch inside the 900s window did not bind (rc=$RC) — the window is narrower than stated"
fi
ga_ledger "2026-07-15T14:18:23Z"
ga_run
if [ "$RC" -eq 1 ] && ga_unbound; then
  ok "BINDING: the SAME dispatch 901s AFTER the nonce does not bind it → exit 1 (the window has an upper bound)"
else
  bad "BINDING: a dispatch outside the window bound the pass (rc=$RC) — the window is unbounded above"
fi
# The wrong-fix arms below start from the UNBOUND state, explicitly.
ga_ledger "2026-07-15T14:03:02Z"

# WRONG FIX #1, killed here: the id in the verdict is now the ledger's exact dispatch name.
# A join on `adjudicator_agent_id` reports BOUND; measured on the reference consumer that join
# accepts 92 of 193 verdicts and accepts the forged one.
py_edit 'doc["adjudicator_agent_id"] = "gate-adjudicator-seed"'
ga_run
if [ "$RC" -eq 1 ] && ga_unbound; then
  ok "BINDING: naming the ledger's REAL dispatch in adjudicator_agent_id still does not bind — a name join is not this arm"
else
  bad "BINDING: a name join lifted it (rc=$RC) — the binding is keyed on a field whoever writes the file writes"
fi
restore

# WRONG FIX #2, killed here: gate_nonce, generated_at and the stem are all made mutually
# consistent. They already were; a binding keyed on any of them is a tautology, because one
# writer writes all three.
py_edit 'doc["generated_at"] = "2026-07-15T14:03:22Z"'
ga_run
if [ "$RC" -eq 1 ] && ga_unbound; then
  ok "BINDING: making generated_at agree with the nonce does not bind it — a join over lead-written fields is a tautology"
else
  bad "BINDING: an envelope-internal agreement satisfied the binding (rc=$RC)"
fi
restore

# The acquitting direction for B1: a dispatched agent's own write of THIS stem, after the nonce.
ga_writerow "2026-07-15T14:06:00Z" "$NONCE" "aseed-0123456789abcdef"
ga_run
if [ "$RC" -eq 0 ] && ! ga_unbound; then
  ok "BINDING: a write row for this stem, carrying the harness's agent_id and clocked AFTER the nonce, binds it → exit 0"
else
  bad "BINDING: a legitimately recorded write did not bind the pass (rc=$RC) — B1 cannot acquit, so every refusal above is unearned"
fi

# ...and the two ways that row stops being evidence.
ga_writerow "2026-07-15T14:06:00Z" "$NONCE" ""
ga_run
if [ "$RC" -eq 1 ] && ga_unbound; then
  ok "BINDING: the same row with an EMPTY agent_id does not bind — a lead's own write is not a dispatch"
else
  bad "BINDING: a write row with no harness attribution bound the pass (rc=$RC)"
fi
ga_writerow "2026-07-15T14:02:00Z" "$NONCE" "aseed-0123456789abcdef"
ga_run
if [ "$RC" -eq 1 ] && ga_unbound; then
  ok "BINDING: the same row clocked BEFORE the nonce does not bind — B1 carries the order arm too"
else
  bad "BINDING: a write predating its own nonce bound the pass (rc=$RC)"
fi
ga_writerow "2026-07-15T14:06:00Z" "implementation-20260715T140321Z" "aseed-0123456789abcdef"
ga_run
if [ "$RC" -eq 1 ] && ga_unbound; then
  ok "BINDING: a row for a DIFFERENT stem does not bind this one — B1 is keyed on the stem"
else
  bad "BINDING: a write row for another verdict bound this one (rc=$RC)"
fi
rm -f "$GA_WRITES"

# PRE-MIGRATION. Every row in both ledgers postdates the nonce, so nothing could have recorded
# this pass and the arm must report PENDING rather than a defect. Without this, installing the
# binding turns every verdict already on disk into a gate failure.
ga_ledger_only "2027-01-01T00:00:00Z"
ga_run
if [ "$RC" -eq 0 ] && ! ga_unbound; then
  ok "BINDING: a nonce predating every row in the ledger is EXEMPT → exit 0 (pre-migration is not a defect)"
else
  bad "BINDING: a pre-migration verdict was scored as a defect (rc=$RC) — installing this would fail every gate already on disk"
fi
ga_clean_ledgers
restore
run "$VERDICT"
[ "$RC" -eq 0 ] && ok "restored verdict after the binding arms → exit 0" || bad "the pristine verdict did not pass after the binding arms (rc=$RC)"

# ============================================================================
# C1–C8: THE --coverage MODE — the adjudicator's self-check on the file it just wrote.
# ============================================================================
# WHAT THIS MODE IS AND WHY IT NEEDS ITS OWN ARMS. The gate-adjudicator returns a verdict path
# and nothing between the write and the return looks at the file, so a coverage gap — a dropped
# escalated check id — is found by the LEAD's full run, where the only remedy is a whole new
# dispatch. `--coverage` runs the envelope arms and the coverage join and stops, so the gap
# costs a same-dispatch fix.
#
# THE DANGER IS THAT THIS MODE IS A SECOND PROGRAM. It shares `coverage_arms()` with the full
# mode so the derivation and every block() text are one body with two callers, and the arms
# below are what holds that: C3 asserts the two modes print the SAME sentence for the same
# file, byte for byte, rather than two sentences that happen to agree today.
#
# EVERY ARM THAT ASSERTS AN EXIT 0 IS PRESENCE-SHAPED. `--coverage` exiting 0 is also what a
# mode that never ran, or a flag silently ignored, produces; each exit-0 arm therefore demands
# the `COVERAGE-OK` line, which only this mode's own print statement emits.
#
# THE ARMS ARE WRITTEN AS PREDICATES OVER A VALIDATOR PATH, not as inline bodies.
CV_OUT="$WORK/coverage.out"
CV_ERR="$WORK/coverage.err"

cov_run() { # cov_run <validator> <verdict_path> -> RC, $CV_OUT (stdout), $CV_ERR (stderr)
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
    vga_f "$1" --coverage "$GATE_TYPE" "$2" > "$CV_OUT" 2> "$CV_ERR"
  RC=$?
}
# EVERY FULL-MODE DRIVE IN THIS SECTION NAMES ALL THREE CHANNELS, for the reason the carve-out
# block above gives: unset, they resolve to the tree the validator walks up to, which on a
# consumer holds real in-force suppressions. $ESC_EMPTY is an EXISTING file with no entry —
# not the absent one — so these arms are not coupled to the fail-closed default that the
# carve-out's own cases own.
cov_full() { # cov_full <verdict_path> -> RC, $CV_OUT, $CV_ERR
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
  AI_DLC_ESCALATIONS="$ESC_EMPTY" AI_DLC_GATE_METRICS="$GM_BEFORE" \
    vga "$GATE_TYPE" "$1" --transcript-dir "$TDIR" > "$CV_OUT" 2> "$CV_ERR"
  RC=$?
}
cv_has() { # cv_has <file> <token>
  local n; n="$(grep -cF -- "$2" "$1")" || n=0; [ "$n" -gt 0 ]
}
CV_OKLINE="VALIDATE-GATE-ADJUDICATION: COVERAGE-OK"
# THE BLOCK'S OWN EMISSION, extracted from the stream it shares. `block()` writes its header
# and its sentence and exits immediately, so everything it emits is the tail of stderr from
# that header on — and anything the carve-out's sibling wrote sits ABOVE it. C3-bind compares
# the two modes' TEXT for one defect, and comparing whole streams couples it to whether the
# sibling was asked at all: measured, the retired gate-adjudication battery's m13 (the caller asks the
# sibling on a verdict with no FAIL) put a diagnostic on the full mode's stderr and only the
# full mode's, and C3-bind joined m13's kill set for a reason that has nothing to do with the
# coverage join. Keyed on the emitter, the two modes are compared and the sibling is not.
cv_block_of() { # cv_block_of <stderr-file> <dest> — the block() emission, or empty
  awk '/^VALIDATE-GATE-ADJUDICATION: FAIL/{f=1} f' "$1" > "$2"
}
CV_MISSING_SENT="escalated check(s) NOT adjudicated:"
CV_NONCE_SENT="does not match the verdict filename stem"
CV_UNBOUND_SENT="bound to NO dispatch"

# THE THREE WORLDS THE PREDICATES BELOW ARE DRIVEN OVER, built once as files and copied into
# place, so an arm cannot leave a half-mutated verdict behind for the next one.
CV_COMPLETE="$WORK/cv-complete.json"     # the pristine, complete, all-PASS verdict
CV_SHORT="$WORK/cv-short.json"           # one escalated id dropped
CV_NONCESTEM="$WORK/cv-noncestem.json"   # CV_SHORT with the nonce moved off its own stem
cp "$PRISTINE" "$CV_COMPLETE"
restore
py_edit 'doc["verdicts"] = doc["verdicts"][:-1]'
cp "$VERDICT" "$CV_SHORT"
py_edit 'doc["gate_nonce"] = "implementation-20260101T000000Z"'
cp "$VERDICT" "$CV_NONCESTEM"
restore
cv_place() { cp "$1" "$VERDICT"; }

# A world that is byte-identical to another discriminates nothing, and reads exactly like one
# that does. Asserted before any predicate is read.
cv_worlds_ok=1
for _p in "$CV_COMPLETE:$CV_SHORT" "$CV_SHORT:$CV_NONCESTEM" "$CV_COMPLETE:$CV_NONCESTEM"; do
  if cmp -s "${_p%%:*}" "${_p##*:}"; then
    bad "C0: FIXTURE BROKEN — the coverage worlds ${_p%%:*} and ${_p##*:} are byte-identical, so every predicate below agrees for free"
    cv_worlds_ok=0
  fi
done
[ "$cv_worlds_ok" -eq 1 ] && ok "C0: the three coverage worlds (complete / short / nonce-off-stem) all differ from one another"

# --- THE THREE PREDICATES ---------------------------------------------------
# Each owns exactly one property of the mode, and each is driven with NO ledger present except
# the binding one, which builds its own. The ledger state matters: with no ledger the binding
# arm returns `nocorpus` and acquits, so the missing- and nonce-predicates below cannot be
# satisfied or defeated by the binding arm's behaviour.
cv_p_missing() { # <validator> — a verdict short one escalated id is refused, and NAMED
  ga_clean_ledgers; cv_place "$CV_SHORT"
  cov_run "$1" "$VERDICT"
  [ "$RC" -eq 1 ] && cv_has "$CV_ERR" "$CV_MISSING_SENT"
}
cv_p_nonce() { # <validator> — a nonce off its own stem is refused BY THE NONCE ARM, which
               # runs before the coverage join: the nonce sentence and NOT the coverage one,
               # on a file that is ALSO short. Both sentences are reachable for this input, so
               # the arm is the discriminator, never the exit code.
  ga_clean_ledgers; cv_place "$CV_NONCESTEM"
  cov_run "$1" "$VERDICT"
  [ "$RC" -eq 1 ] && cv_has "$CV_ERR" "$CV_NONCE_SENT" && ! cv_has "$CV_ERR" "$CV_MISSING_SENT"
}
cv_p_binding() { # <validator> — the mode does NOT run the dispatch binding: a complete
                 # all-PASS verdict whose nonce nothing binds passes, PRESENCE-asserted.
  ga_clean_ledgers; cv_place "$CV_COMPLETE"
  ga_ledger "2026-07-15T14:03:02Z"        # the dispatch 20s BEFORE the nonce → unbound
  ga_writerow "2026-07-15T14:02:00Z" "$NONCE" "aseed-0123456789abcdef"
  cov_run "$1" "$VERDICT"
  local r=$RC
  ga_clean_ledgers
  [ "$r" -eq 0 ] && cv_has "$CV_OUT" "$CV_OKLINE"
}

# --- C1: a complete all-PASS verdict → exit 0, and the mode SAYS so ----------
ga_clean_ledgers; cv_place "$CV_COMPLETE"
cov_run "$VALIDATOR" "$VERDICT"
if [ "$RC" -eq 0 ] && cv_has "$CV_OUT" "$CV_OKLINE"; then
  ok "C1: a complete all-PASS verdict → --coverage exit 0 with the COVERAGE-OK line (the negatives below mean something)"
else
  bad "C1: the sanity baseline for --coverage did not pass (rc=$RC) or printed no COVERAGE-OK line — every C-arm below would be a false pass"
fi

# --- C2: ONE check FAILing → coverage 0 AND full 1, in the SAME arm ----------
# THE DISCRIMINATING SEED. The mode's whole claim is that it answers a NARROWER question than
# the gate: a legitimate FAIL verdict is a correct deliverable and the adjudicator must not be
# sent back to edit it. A coverage mode that simply re-ran the gate would pass every other arm
# in this section, so the two sides are asserted together and REQUIRED to differ — an arm
# reading one side alone cannot tell a narrower question from the same one.
ga_clean_ledgers; cv_place "$CV_COMPLETE"
fail_on "$X"
cov_run "$VALIDATOR" "$VERDICT"
CV_C2_COV=$RC
cv_c2_ok=0
cv_has "$CV_OUT" "$CV_OKLINE" && cv_c2_ok=1
cov_full "$VERDICT"
CV_C2_FULL=$RC
if [ "$CV_C2_COV" -eq 0 ] && [ "$cv_c2_ok" -eq 1 ] && [ "$CV_C2_FULL" -eq 1 ] \
   && cv_has "$CV_ERR" "$BLOCK_X" && [ "$CV_C2_COV" -ne "$CV_C2_FULL" ]; then
  ok "C2: a complete verdict with '$X' FAIL and non-empty evidence → --coverage 0 with COVERAGE-OK, full mode 1 naming '$X'; the two sides differ, so the mode asks the narrower question"
else
  bad "C2: the two modes did not split on a legitimate FAIL (coverage=$CV_C2_COV, full=$CV_C2_FULL) — either --coverage re-runs the gate and sends the adjudicator back to edit a correct verdict, or the full mode stopped blocking on a FAIL"
fi

# --- C3: an escalated id dropped → coverage 1, and the SAME sentence ---------
# ONE BODY, TWO CALLERS, asserted as bytes. If the two modes ever print different text for the
# same defect the adjudicator is self-checking against a rule the lead does not apply, and
# nothing else in this suite would notice: both would still exit 1.
if cv_p_missing "$VALIDATOR"; then
  ok "C3: a verdict short one escalated id → --coverage exit 1, and the block names the missing check"
else
  bad "C3: a verdict missing an escalated check passed --coverage (rc=$RC) or did not say which — the gap this mode exists to find is invisible to it"
fi
cv_block_of "$CV_ERR" "$WORK/cv-c3-coverage.err"
cov_full "$VERDICT"
cv_block_of "$CV_ERR" "$WORK/cv-c3-full.err"
if [ "$RC" -ne 1 ]; then
  bad "C3-pre: FIXTURE BROKEN — the full mode did not refuse the same short verdict (rc=$RC), so there is no second sentence to compare against"
elif [ ! -s "$WORK/cv-c3-coverage.err" ] || [ ! -s "$WORK/cv-c3-full.err" ]; then
  bad "C3-bind: FIXTURE BROKEN — one of the two modes emitted no block() text at all, so the comparison below would be of two empty files, which compare equal"
elif cmp -s "$WORK/cv-c3-coverage.err" "$WORK/cv-c3-full.err"; then
  # THE CONTROL FOR A STRING EQUALITY. Two equal strings prove the comparison found them
  # equal, never that the comparison can tell them apart. A token neither file carries must
  # NOT compare equal in the same invocation.
  printf 'nonsense-no-mode-prints-this\n' > "$WORK/cv-c3-control.err"
  if cmp -s "$WORK/cv-c3-coverage.err" "$WORK/cv-c3-control.err"; then
    bad "C3-bind: FIXTURE BROKEN — the coverage stderr compared EQUAL to a nonsense control, so the equality below says nothing"
  else
    ok "C3-bind: the coverage mode's block and the full mode's block for the same short verdict are byte-identical (control: a nonsense string does not compare equal) — one body, two callers"
  fi
else
  bad "C3-bind: the two modes print DIFFERENT text for the same missing check — the coverage join has been duplicated rather than shared, and the adjudicator now self-checks against a rule the lead does not apply"
fi

# --- C4: an id that is NOT in the escalated set → exit 1 --------------------
# The other direction of the same join. A mode that only asked "is every expected id present"
# passes C3 and lets the adjudicator invent a check, which is a verdict about a worklist the
# gate never derived.
ga_clean_ledgers; cv_place "$CV_COMPLETE"
py_edit 'doc["verdicts"].append({"check_id": "cv-not-escalated", "verdict": "PASS", "evidence": "fixture: an id outside the derived set"})'
cov_run "$VALIDATOR" "$VERDICT"
if [ "$RC" -eq 1 ] && cv_has "$CV_ERR" "cv-not-escalated"; then
  ok "C4: a verdict naming an id outside the escalated set → --coverage exit 1, and the block names the extra id"
else
  bad "C4: an id the gate never derived was accepted (rc=$RC) — the join is one-sided and an invented check reads as adjudicated"
fi

# --- C5: a path that is not a verdict file → exit 2, both shapes ------------
# 2 and not 1: non-delivery is a different claim from a defective verdict, and the adjudicator
# must not "fix" a file it never wrote. The control is the SAME invocation shape against the
# real path, so a 2 here cannot be a mode that refuses everything.
ga_clean_ledgers; cv_place "$CV_COMPLETE"
cov_run "$VALIDATOR" "$WORK/gate-adjudication/cv-does-not-exist.verdict.json"
CV_ABSENT=$RC
cov_run "$VALIDATOR" "$WORK/gate-adjudication"
CV_DIR=$RC
cov_run "$VALIDATOR" "$VERDICT"
CV_REAL=$RC
if [ "$CV_ABSENT" -eq 2 ] && [ "$CV_DIR" -eq 2 ] && [ "$CV_REAL" -eq 0 ]; then
  ok "C5: an absent path → --coverage exit 2 and a DIRECTORY → exit 2, while the real verdict in the same shape → exit 0 (the 2s are about the path, not a mode that refuses everything)"
else
  bad "C5: absent=$CV_ABSENT directory=$CV_DIR real=$CV_REAL — a non-delivery is being reported as a defective verdict, or the control could not pass and the 2s say nothing"
fi

# --- C6: the nonce off its own stem → the NONCE sentence, not the coverage one
# THE WRONG-PATH BINDING. The mode is handed a path and cannot know which file its caller
# wrote, so an adjudicator that self-checks a NEIGHBOUR gets an answer about the neighbour.
# What it can establish is that the file it read carries the nonce its own filename claims.
# The world is ALSO short one id, so BOTH sentences are reachable for this input and the arm
# is discriminating on WHICH arm fired — an exit code alone cannot separate them.
if cv_p_nonce "$VALIDATOR"; then
  ok "C6: a verdict whose gate_nonce is not its filename stem → --coverage exit 1 with the nonce/stem sentence and NOT the coverage sentence (the nonce arm runs first)"
else
  bad "C6: the nonce/stem arm did not own this file (rc=$RC) — either --coverage skipped the freshness anchor, or it reported the coverage gap of a file that is not the one its caller wrote"
fi

# --- C7: the mode does NOT run the dispatch binding → 0 where full is 1 -----
# THE SECOND DISCRIMINATING PAIR, and the one with a measured false start: a sandbox carrying
# NO ledger of any kind returns `nocorpus`, which the binding arm ACQUITS, so the full side
# read 0 and the pair proved nothing. The world below carries a spawn ledger whose rows all
# predate the nonce and a .verdict-writes row clocked before it, which is what makes the full
# mode block; the two sides are asserted to differ before the arm is read.
if cv_p_binding "$VALIDATOR"; then
  CV_C7_COV=0
else
  CV_C7_COV=1
fi
ga_clean_ledgers; cv_place "$CV_COMPLETE"
ga_ledger "2026-07-15T14:03:02Z"
ga_writerow "2026-07-15T14:02:00Z" "$NONCE" "aseed-0123456789abcdef"
cov_full "$VERDICT"
CV_C7_FULL=$RC
if [ "$CV_C7_COV" -eq 0 ] && [ "$CV_C7_FULL" -eq 1 ] && cv_has "$CV_ERR" "$CV_UNBOUND_SENT" \
   && [ "$CV_C7_COV" -ne "$CV_C7_FULL" ]; then
  ok "C7: a fully-covered all-PASS verdict whose nonce nothing binds → --coverage 0 with COVERAGE-OK, full mode 1 saying 'bound to NO dispatch'; the two sides differ"
else
  bad "C7: the binding arm was not excluded from --coverage (coverage=$CV_C7_COV, full=$CV_C7_FULL) — an adjudicator holding a correct file is told to keep editing it, and the exit it is given is one no edit can clear"
fi

# --- C8: the coverage join is STILL reached in that same unbound world ------
# The near-miss C7 requires. Without it, "coverage exits 0 on an unbound verdict" is satisfied
# by a mode that exits 0 on everything the binding arm would have refused — including a short
# one, which is the defect the fix hand measured masked underneath that arm on four real
# consumer verdicts.
ga_clean_ledgers; cv_place "$CV_SHORT"
ga_ledger "2026-07-15T14:03:02Z"
ga_writerow "2026-07-15T14:02:00Z" "$NONCE" "aseed-0123456789abcdef"
cov_run "$VALIDATOR" "$VERDICT"
CV_C8=$RC
ga_clean_ledgers
if [ "$CV_C8" -eq 1 ] && cv_has "$CV_ERR" "$CV_MISSING_SENT"; then
  ok "C8: the SAME unbound world, one id short → --coverage exit 1 naming the missing check — the coverage gap the binding arm masks is still reported"
else
  bad "C8: an unbound verdict that is ALSO short passed --coverage (rc=$CV_C8) — the mode is exiting 0 for whatever the binding arm would have refused, which is exactly the masking this mode exists to lift"
fi

CV_SRCDIR="$(cd "$(dirname "$VALIDATOR")" && pwd)"
ga_clean_ledgers
restore
run "$VERDICT"
[ "$RC" -eq 0 ] && ok "restored verdict after the --coverage arms → exit 0" || bad "the pristine verdict did not pass after the --coverage arms (rc=$RC)"

# ============================================================================
# B-artifact-row: THE VERDICT READER IGNORES A PLANNING-ARTIFACT WRITE ROW.
# ============================================================================
# The remediation guard now records dispatched planning-artifact writes as `kind:
# "artifact-write"` rows with a `path` and NO `stem`, in a ledger of their own. If one ever
# reaches `.verdict-writes.jsonl` by any route, the binding must not read it as a write of this
# verdict. The pair is one property apart: the same row, ts after the nonce, harness agent_id --
# without a stem it binds nothing (unbound), with `stem: <nonce>` it binds (the near-miss that
# proves the reader reads rows at all).
GA_ART_ROW='{"v":1,"kind":"artifact-write","ts":"2026-07-15T14:05:00Z","path":"_bmad-output/planning-artifacts/s305/stories/story-2.1-positions-on-demand.md","agent_id":"a16fddf14ea289491","session":"t","tool":"Edit"'
ga_clean_ledgers; restore
ga_ledger "2026-07-15T14:03:02Z"
printf '%s}\n' "$GA_ART_ROW" > "$GA_WRITES"
ga_run; GA_ART_RC=$RC; GA_ART_UNB=0; ga_unbound && GA_ART_UNB=1
printf '%s,"stem":"%s"}\n' "$GA_ART_ROW" "$NONCE" > "$GA_WRITES"
ga_run; GA_ART_TWIN=$RC
ga_clean_ledgers
if [ "$GA_ART_RC" -eq 1 ] && [ "$GA_ART_UNB" -eq 1 ] && [ "$GA_ART_TWIN" -eq 0 ]; then
  ok "B-artifact-row: an artifact-write row (no stem) in .verdict-writes.jsonl binds nothing -- 'bound to NO dispatch' -- while the same row carrying this stem binds (exit 0)"
else
  bad "B-artifact-row: artifact row rc=$GA_ART_RC unbound-named=$GA_ART_UNB, stem twin rc=$GA_ART_TWIN -- expected 1/1/0; a planning-artifact write is binding a verdict, or the reader reads no rows at all"
fi

# ============================================================================
# D4: SHARDED ADJUDICATION -- `--expected --shard i/N` and `--merge`.
# ============================================================================
# One adjudicator per slice of the escalated worklist, each deriving its own slice, and one
# deterministic merge into the v1 verdict every reader already reads. The part lines carry the
# REAL evidence strings of a reference-consumer implementation verdict (`seed.consumer-evidence.tsv`,
# whitespace-folded and cut at 200 chars), whose check ids were exactly this derived set when it
# was taken. A seed id the map no longer escalates simply goes unused, and an escalated id with no
# seeded evidence gets a placeholder -- the arms key on the SET, which is derived, never on the seed.
D4_EV="$HERE/seed.consumer-evidence.tsv"
D4_OK=1
[ -s "$D4_EV" ] || { bad "D4-pre: FIXTURE BROKEN -- $D4_EV is missing; the parts would carry no real evidence"; D4_OK=0; }
d4_expect() { AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga_f "$1" --expected "$GATE_TYPE" "${@:2}"; }
D4_N=3
D4_OUT="$WORK/d4.out"
# Parts are built from the REAL program's slices, so the arms test the merge against what the
# shards would actually have been told to judge.
d4_parts() { # <dir> -> writes <nonce>.part-<i>of3.jsonl for i=1..3
  local dir="$1" i
  mkdir -p "$dir"
  for i in 1 2 3; do
    d4_expect "$VALIDATOR" --shard "$i/$D4_N" | python3 -c '
import json, sys
ev = {}
for line in open(sys.argv[1], encoding="utf-8"):
    cid, _, text = line.rstrip("\n").partition("\t")
    ev[cid] = text
for cid in sys.stdin.read().split():
    print(json.dumps({"gate_nonce": sys.argv[2], "gate_series_id": sys.argv[2], "catalog": "core",
                      "adjudicator_agent_id": sys.argv[3], "check_id": cid, "verdict": "PASS",
                      "evidence": ev.get(cid) or "fixture: no consumer evidence seeded for " + cid}))
' "$D4_EV" "$NONCE" "a16fddf14ea28949$i" > "$dir/$NONCE.part-${i}of$D4_N.jsonl"
  done
}
d4_merge() { # <validator> <dir> <part>... -> RC, $D4_OUT
  local v="$1" dir="$2"; shift 2
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
    vga_f "$v" --merge "$GATE_TYPE" "$dir/$NONCE.verdict.json" "$@" > "$D4_OUT" 2>&1
  RC=$?
}
d4_refused() { # <dir> <token> -- exit 2, the token, and NO verdict written
  local n; n="$(grep -cF -- "$2" "$D4_OUT")" || n=0
  [ "$RC" -eq 2 ] && [ "$n" -gt 0 ] && [ ! -e "$1/$NONCE.verdict.json" ]
}
d4_dir() { mktemp -d "$WORK/d4.XXXXXX"; }
P1() { printf '%s' "$1/$NONCE.part-1of$D4_N.jsonl"; }
P2() { printf '%s' "$1/$NONCE.part-2of$D4_N.jsonl"; }
P3() { printf '%s' "$1/$NONCE.part-3of$D4_N.jsonl"; }

# The merge predicates, over a validator path.
d4_p_merge() {
  local d; d="$(d4_dir)"; d4_parts "$d"
  d4_merge "$1" "$d" "$(P1 "$d")" "$(P2 "$d")" "$(P3 "$d")"
  [ "$RC" -eq 0 ] && grep -q "MERGED ($d/$NONCE.verdict.json, 3 part(s)" "$D4_OUT" \
    && grep -q 'COVERAGE-OK' "$D4_OUT" && [ -f "$d/$NONCE.verdict.json" ]
}
d4_p_missing() {
  local d; d="$(d4_dir)"; d4_parts "$d"
  d4_merge "$1" "$d" "$(P1 "$d")" "$(P3 "$d")"
  d4_refused "$d" "are not exactly 1..3"
}
d4_p_dup() { # part 2 also carries part 1's first check: the union is still exact
  local d; d="$(d4_dir)"; d4_parts "$d"
  head -1 "$(P1 "$d")" >> "$(P2 "$d")"
  d4_merge "$1" "$d" "$(P1 "$d")" "$(P2 "$d")" "$(P3 "$d")"
  d4_refused "$d" "appear more than once across the parts"
}
d4_p_nonce() { # a correctly NAMED part whose line carries another pass's nonce
  local d; d="$(d4_dir)"; d4_parts "$d"
  sed 's/"gate_nonce": "[^"]*"/"gate_nonce": "implementation-20260716T090000Z"/' "$(P2 "$d")" > "$d/p2" && mv "$d/p2" "$(P2 "$d")"
  d4_merge "$1" "$d" "$(P1 "$d")" "$(P2 "$d")" "$(P3 "$d")"
  d4_refused "$d" "it is another gate pass's work"
}
d4_p_union() { # indices complete, part 3 one check short: only the union join sees it
  local d; d="$(d4_dir)"; d4_parts "$d"
  sed '$d' "$(P3 "$d")" > "$d/p3" && mv "$d/p3" "$(P3 "$d")"
  d4_merge "$1" "$d" "$(P1 "$d")" "$(P2 "$d")" "$(P3 "$d")"
  d4_refused "$d" "union is not --expected"
}

if [ "$D4_OK" -eq 1 ]; then
  # D4-shard: the N slices concatenate to the bare list, and each is non-empty.
  D4_BARE="$(d4_expect "$VALIDATOR")"
  D4_CAT="$(for i in 1 2 3; do d4_expect "$VALIDATOR" --shard "$i/$D4_N"; done)"
  D4_EMPTY=0; for i in 1 2 3; do [ -n "$(d4_expect "$VALIDATOR" --shard "$i/$D4_N")" ] || D4_EMPTY=1; done
  if [ -n "$D4_BARE" ] && [ "$D4_CAT" = "$D4_BARE" ] && [ "$D4_EMPTY" -eq 0 ]; then
    ok "D4-shard: --shard 1/3..3/3 are each non-empty and concatenate, in order, to the bare --expected list"
  else
    bad "D4-shard: the three slices do not concatenate to --expected (or one is empty) -- a shard would judge a list nobody derived"
  fi
  d4_expect "$VALIDATOR" --shard "1/99" > "$D4_OUT" 2>&1; D4_RC=$?
  if [ "$D4_RC" -eq 2 ] && grep -q 'REFUSED:' "$D4_OUT"; then
    ok "D4-shard-over: N above the escalated count is REFUSED (exit 2), never an empty slice that reads as a non-delivered part"
  else
    bad "D4-shard-over: --shard 1/99 did not refuse (rc=$D4_RC)"
  fi
  d4_p_merge "$VALIDATOR"   && ok "D4-merge: three parts (real consumer evidence) merge into the v1 verdict and the --coverage arms pass on it (MERGED + COVERAGE-OK)" \
    || bad "D4-merge: a complete 3-part split did not merge and pass coverage (rc=$RC): $(cat "$D4_OUT")"
  d4_p_missing "$VALIDATOR" && ok "D4-missing: parts 1 and 3 of 3 -> REFUSED 'not exactly 1..3', exit 2, no verdict written" \
    || bad "D4-missing: a missing slice was not refused cleanly (rc=$RC): $(cat "$D4_OUT")"
  d4_p_dup "$VALIDATOR"     && ok "D4-dup: one check in two parts -> REFUSED 'appear more than once', exit 2, no verdict written" \
    || bad "D4-dup: a duplicated check_id was not refused cleanly (rc=$RC): $(cat "$D4_OUT")"
  d4_p_nonce "$VALIDATOR"   && ok "D4-nonce: a line carrying another pass's gate_nonce -> REFUSED 'another gate pass's work', exit 2, no verdict written" \
    || bad "D4-nonce: a foreign nonce was not refused cleanly (rc=$RC): $(cat "$D4_OUT")"
  d4_p_union "$VALIDATOR"   && ok "D4-union: indices 1..3 complete, one check short -> REFUSED 'union is not --expected', exit 2, no verdict written" \
    || bad "D4-union: a short union was not refused cleanly (rc=$RC): $(cat "$D4_OUT")"

  # D4-series: the stall rung reads a tree holding parts exactly as it reads one without them.
  # The two trees are asserted to differ, and a stray non-verdict .json is the control that a
  # difference in the tree IS visible to --series.
  D4_SA="$(d4_dir)"; D4_SB="$(d4_dir)"
  cp "$PRISTINE" "$D4_SA/$NONCE.verdict.json"; cp "$PRISTINE" "$D4_SB/$NONCE.verdict.json"
  d4_parts "$D4_SB"
  d4_series() { AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga --series "$1" 2>&1 | sed "s#$1#<TREE>#g"; }
  D4_OA="$(d4_series "$D4_SA")"; D4_RA=$?
  D4_OB="$(d4_series "$D4_SB")"
  D4_NPART="$(find "$D4_SB" -name '*.part-*.jsonl' | grep -c .)" || D4_NPART=0
  printf '{"x": 1}\n' > "$D4_SB/stray.json"
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga --series "$D4_SB" > "$D4_OUT" 2>&1; D4_RC=$?
  if [ "$D4_NPART" -eq 3 ] && [ -n "$D4_OA" ] && [ "$D4_OA" = "$D4_OB" ] && [ "$D4_RC" -eq 2 ]; then
    ok "D4-series: --series over a tree holding 3 .part-*.jsonl reads byte-identical to the tree without them, while a stray .json in the same tree exits 2 (the control sees a difference)"
  else
    bad "D4-series: parts=$D4_NPART, outputs equal=$([ "$D4_OA" = "$D4_OB" ] && echo yes || echo no), stray-json rc=$D4_RC -- the parts disturb the stall rung, or the comparison cannot see a difference"
  fi

  # --------------------------------------------------------------------------
  # D5: `--check-part <part>` -- THE SHARD'S SELF-CHECK AGAINST THE MERGE'S OWN PER-ROW CONTRACT
  # (BL-743). On graph a shard wrote 10 keys per row (envelope fields added to the 7-key line)
  # and only the lead's --merge found out, so the nonce was abandoned. --check-part runs the
  # SAME per-row functions --merge calls. Every world is built by d4_parts, so the --merge side
  # sees the same no-ledger seal state the D4 worlds merge under, and the refusal BODY (the
  # text after `REFUSED: --<mode>: `) is compared byte-for-byte between the two modes on the
  # SAME file: a check-part with its own key list prints a different expected-keys list.
  d5_check() { # <validator> <part> -> RC, $D4_OUT
    AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" \
      vga_f "$1" --check-part "$2" > "$D4_OUT" 2>&1
    RC=$?
  }
  d5_body() { # the first REFUSED line of $D4_OUT, mode label stripped
    grep '^REFUSED: ' "$D4_OUT" | head -1 | sed 's/^REFUSED: --[a-z-]*: //'
  }
  d5_agree() { # <validator> <dir> <token>: --check-part on part 2 and --merge on all three
    #           both refuse (exit 2), with one non-empty body carrying <token>
    local v="$1" d="$2" cb mb
    d5_check "$v" "$(P2 "$d")"; [ "$RC" -eq 2 ] || return 1
    cb="$(d5_body)"
    d4_merge "$v" "$d" "$(P1 "$d")" "$(P2 "$d")" "$(P3 "$d")"; d4_refused "$d" "$3" || return 1
    mb="$(d5_body)"
    [ -n "$cb" ] && [ "$cb" = "$mb" ] && [ "$(grep -cF -- "$3" <<<"$cb")" -gt 0 ]
  }
  d4_p_cpok() { # a conforming 7-key part: PART-OK, exit 0
    local d; d="$(d4_dir)"; d4_parts "$d"
    d5_check "$1" "$(P2 "$d")"
    [ "$RC" -eq 0 ] && grep -qF "PART-OK ($(P2 "$d")," "$D4_OUT"
  }
  d4_p_cp10() { # the graph incident: envelope fields added, 10 keys per row
    local d; d="$(d4_dir)"; d4_parts "$d"
    python3 -c '
import json, sys
p = sys.argv[1]
rows = [json.loads(l) for l in open(p, encoding="utf-8") if l.strip()]
for r in rows:
    r.update({"schema_id": "GATE_ADJUDICATION_VERDICT v1", "gate_type": "implementation",
              "generated_at": "2026-07-15T14:05:07Z"})
open(p, "w", encoding="utf-8").write("".join(json.dumps(r) + "\n" for r in rows))
' "$(P2 "$d")"
    d5_agree "$1" "$d" "carries fields"
  }
  d4_p_cpenum() { # 7 keys, one verdict outside the schema enum
    local d; d="$(d4_dir)"; d4_parts "$d"
    sed '1s/"verdict": "PASS"/"verdict": "MAYBE"/' "$(P2 "$d")" > "$d/p2" && mv "$d/p2" "$(P2 "$d")"
    d5_agree "$1" "$d" "has verdict 'MAYBE', not one of"
  }
  d4_p_cpok "$VALIDATOR" && ok "D5-ok: a conforming 7-key part -> --check-part PART-OK, exit 0" \
    || bad "D5-ok: a conforming part was not PART-OK (rc=$RC): $(cat "$D4_OUT")"
  d4_p_cp10 "$VALIDATOR" && ok "D5-10key: envelope fields added (10 keys per row, the graph incident) -> --check-part AND --merge both REFUSED 'carries fields', exit 2, one refusal body" \
    || bad "D5-10key: a 10-key part was not refused by both modes with one body (rc=$RC): $(cat "$D4_OUT")"
  d4_p_cpenum "$VALIDATOR" && ok "D5-enum: a 7-key part with verdict MAYBE -> --check-part AND --merge both REFUSED 'not one of', exit 2, one refusal body" \
    || bad "D5-enum: a bad-enum part was not refused by both modes with one body (rc=$RC): $(cat "$D4_OUT")"

fi

# D5-one-site: the part line's key set is ASSIGNED once in the validator, so --merge and
# --check-part cannot each carry their own copy. A count of exactly 1, so an absent one fails too.
d5_sites() { local n; n="$(grep -cE '^[[:space:]]*PART_LINE_KEYS[[:space:]]*=' "$1")" || n=0; printf '%s' "$n"; }
D5_SITES="$(d5_sites "$CV_SRCDIR/gate_adjudication.py")"
[ "$D5_SITES" -eq 1 ] \
  && ok "D5-one-site: PART_LINE_KEYS is assigned at exactly one site in the validator" \
  || bad "D5-one-site: PART_LINE_KEYS assigned $D5_SITES time(s) (expected 1) -- the key set has a second copy or none"

# D5-role: the shard branch of gate-adjudicator.md names `--check-part`, and says the check is
# per-row only. Both layouts, first existing candidate; absent is BROKEN, never skipped.
D5_ROLE=""
for c in "$HERE/../../team-roles/gate-adjudicator.md" "$HERE/../../../.claude/team-roles/gate-adjudicator.md"; do
  [ -f "$c" ] && { D5_ROLE="$c"; break; }
done
if [ -z "$D5_ROLE" ]; then
  bad "D5-role: FIXTURE BROKEN -- gate-adjudicator.md not found in either layout from $HERE"
else
  D5_SHARD="$(awk '/\*\*As a shard\*\*/{f=1} f&&/^2\. /{exit} f' "$D5_ROLE")"
  D5_N1="$(grep -cF -- 'validate-gate-adjudication.sh --check-part <the part path you wrote>' <<<"$D5_SHARD")" || D5_N1=0
  D5_N2="$(grep -cF -- 'cross-part checks happen at merge' <<<"$D5_SHARD")" || D5_N2=0
  D5_N0="$(grep -cF -- '--expected <gate_type> --shard' <<<"$D5_SHARD")" || D5_N0=0
  if [ "$D5_N0" -gt 0 ] && [ "$D5_N1" -gt 0 ] && [ "$D5_N2" -gt 0 ]; then
    ok "D5-role: gate-adjudicator.md's shard branch runs '--check-part' on the written part and says cross-part checks happen at merge"
  else
    bad "D5-role: shard branch control=$D5_N0 check-part=$D5_N1 per-row-only=$D5_N2 -- the shard is not told to check its part before returning it (or the branch was not found)"
  fi
fi

# ============================================================================
# SCRIPT ARMS BEFORE THE ADJUDICATOR — the escalation preamble and the Gate
# Failure re-run rule, asserted in the two step files that carry them.
# ============================================================================
# THE DEFECT THIS ARM EXISTS FOR. `gate-validation.md`'s Gate Failure step 2 told the
# lead to re-run the failed check AND every check "whose inputs the remediation
# touched", and — when that set was not derivable from the repair record — to re-run
# the FULL escalated set. On a script FAIL found AFTER the gate-adjudicator had already
# been dispatched, the second sentence is the only reachable one, so the consumer ran
# the full escalated set twice for a script FAIL found after dispatch. The repair is in
# two halves and BOTH must be present or the defect is back: the escalation preamble
# orders the script arms BEFORE the adjudicator so a script FAIL is found before the
# dispatch, and step 2 re-derives the escalated set at a fresh nonce instead of
# re-running the old one wholesale.
#
# TWO FILES CARRY THE PREAMBLE, and a copy that drifts is the failure class this whole
# suite exists for: `gate-validation.md` states it in the escalation preamble, and
# `_gate-procedures.md` states it in the dispatch section the gate references. Both are
# asserted, so an edit to either cannot silently leave the other behind.
#
# THE DELETED-CLAUSE ASSERTION IS FILE-WIDE, DELIBERATELY. The old clause must survive
# NOWHERE in `gate-validation.md`, not merely outside the Gate Failure block: the
# sentence is the instruction, and a copy of it anywhere in the gate's own step file is
# an instruction the lead can read and follow. The near-miss probe below plants it
# outside the block and REQUIRES the assertion to fail on it — a later reader who
# narrows this grep to the block will make that probe red.
# Both layouts, first existing candidate wins. A fixture that hard-codes one layout is
# green here and asserts nothing on a consumer, where the same files sit under
# `.claude/skills/`; an absent file is reported as BROKEN below and never skipped.
ga_pick() { for c in "$@"; do [ -n "$c" ] && [ -f "$c" ] && { printf '%s' "$c"; return; }; done; }
GA_STEPS_GV="$(ga_pick "$HERE/../../skills/ai-dlc/steps/gate-validation.md" \
                       "$HERE/../../../core/skills/ai-dlc/steps/gate-validation.md" \
                       "$HERE/../../../.claude/skills/ai-dlc/steps/gate-validation.md")"
GA_STEPS_GP="$(ga_pick "$HERE/../../skills/ai-dlc/steps/_gate-procedures.md" \
                       "$HERE/../../../core/skills/ai-dlc/steps/_gate-procedures.md" \
                       "$HERE/../../../.claude/skills/ai-dlc/steps/_gate-procedures.md")"
if [ -z "$GA_STEPS_GV" ] || [ -z "$GA_STEPS_GP" ]; then
  bad "FIXTURE BROKEN — could not locate gate-validation.md and/or _gate-procedures.md in either layout from $HERE; the script-arms-first arm asserted nothing"
else
  # The Gate Failure block: from the CHECK_LOADED marker to the line before `## Gate Reset`.
  ga_block() { awk '/CHECK_LOADED: failure/{f=1} f&&/^## Gate Reset/{exit} f' "$1"; }

  # The four assertions, written ONCE so the probes below and the corpus checks further
  # down cannot diverge. A probe that exercises a second copy of the predicate proves
  # only that the copy discriminates.
  ga_hasf() { # ga_hasf <file> <token> — token present in the file
    local n; n="$(grep -cF -- "$2" "$1")" || n=0; [ "$n" -gt 0 ]
  }
  ga_hast() { # ga_hast <text> <token> — token present in the captured text
    local n; n="$(grep -cF -- "$2" <<<"$1")" || n=0; [ "$n" -gt 0 ]
  }
  ga_a_preamble()  { ga_hasf "$1" 'Script arms before the adjudicator'; }
  ga_a_noold()     { ! ga_hasf "$1" 'whose inputs the remediation touched'; }
  ga_a_replaced()  { ga_hast "$(ga_block "$1")" 're-derives the full escalated set at a fresh'; }
  ga_a_exemption() { ga_hast "$(ga_block "$1")" 'pipeline-snapshot-history.md'; }
  # THE POSITIVE CONTROL FOR THE ABSENCE. `ga_a_noold` answers with a zero, and a zero
  # from an empty, truncated or mis-resolved file is the same zero. This demands the
  # block marker be there, exactly once, in the same file in the same invocation.
  ga_a_live() { local n; n="$(grep -cF -- 'CHECK_LOADED: failure' "$1")" || n=0; [ "$n" -eq 1 ]; }

  # --- THE PROBE WORLD ------------------------------------------------------
  # Built as COPIES under $WORK, never in place. The CONTROL copy carries every
  # property; each decoy is that same copy with exactly ONE property removed, so a
  # decoy that fails names the property it lost rather than "something is different".
  # The control is SYNTHESISED rather than a plain `cp`, because this fixture must be
  # able to prove its assertions discriminate whether or not the tree already carries
  # the repair — a probe world that borrows the corpus's shape is a probe that stops
  # working the moment the corpus is wrong, which is the moment it is needed.
  GA_GV_OK="$WORK/sa-gv-ok.md"
  GA_GV_NOPRE="$WORK/sa-gv-nopreamble.md"
  GA_GV_OLD="$WORK/sa-gv-oldstep2.md"
  GA_GV_NEAR="$WORK/sa-gv-nearmiss.md"
  GA_GP_OK="$WORK/sa-gp-ok.md"
  GA_GP_NOPRE="$WORK/sa-gp-nopreamble.md"

  # The post-repair shape: the preamble clause present, the old step-2 paragraph gone
  # file-wide, and the block carrying the replacement token and the lead-repair
  # exemption. Idempotent over both the pre- and post-repair corpus.
  awk '
    BEGIN { print "<!-- fixture probe: Script arms before the adjudicator -->" }
    /Script arms before the adjudicator/ { next }
    /whose inputs the remediation touched/ { skip = 1; next }
    skip && /^3\. / { skip = 0 }
    skip { next }
    /re-derives the full escalated set at a fresh/ { next }
    { print }
    /CHECK_LOADED: failure/ {
      print "2. Re-run the failed check. The gate-adjudicator re-derives the full escalated set at a fresh"
      print "   nonce; a lead repair is exempt only where `pipeline-snapshot-history.md` records it."
    }
  ' "$GA_STEPS_GV" > "$GA_GV_OK"
  awk '
    BEGIN { print "<!-- fixture probe: Script arms before the adjudicator -->" }
    /Script arms before the adjudicator/ { next }
    { print }
  ' "$GA_STEPS_GP" > "$GA_GP_OK"

  # DECOY 1: the preamble clause deleted from gate-validation.md.
  grep -vF 'Script arms before the adjudicator' "$GA_GV_OK" > "$GA_GV_NOPRE"
  # DECOY 2: the block reverted to the OLD step-2 wording, and the replacement token
  # removed. It must fail TWO assertions — the clause is back and the replacement is
  # gone — because a repair that restores the old sentence beside the new one, or
  # deletes the new one and leaves the old absent, is a half-repair either way.
  awk '
    /re-derives the full escalated set at a fresh/ { next }
    { print }
    /CHECK_LOADED: failure/ {
      print "2. Re-run the failed check AND every check whose inputs the remediation touched."
      print "   When that set is not derivable from the repair record, re-run the full"
      print "   escalated set. The verdict schema'"'"'s `coverage_exact` rule binds the pass to"
      print "   that same set."
    }
  ' "$GA_GV_OK" > "$GA_GV_OLD"
  # DECOY 3 (NEAR-MISS): the deleted clause planted OUTSIDE the Gate Failure block,
  # after `## Gate Reset`. IT MUST FAIL. The assertion is file-wide on purpose; if this
  # probe ever goes green, the grep has been narrowed to the block and the clause can
  # live one heading away from the step that used to carry it.
  awk '
    { print }
    /^## Gate Reset/ {
      print ""
      print "A reset does not re-run every check whose inputs the remediation touched."
    }
  ' "$GA_GV_OK" > "$GA_GV_NEAR"
  # DECOY 4: the preamble clause deleted from _gate-procedures.md — the drifted copy.
  grep -vF 'Script arms before the adjudicator' "$GA_GP_OK" > "$GA_GP_NOPRE"

  # A rewrite that changed no bytes discriminates nothing, and reads exactly like one
  # that worked. Guarded against the copy each decoy was DERIVED from, which is the
  # comparison that says the property was actually removed.
  ga_stale=0
  for _pair in "$GA_GV_OK:$GA_GV_NOPRE" "$GA_GV_OK:$GA_GV_OLD" \
               "$GA_GV_OK:$GA_GV_NEAR" "$GA_GP_OK:$GA_GP_NOPRE"; do
    if cmp -s "${_pair%%:*}" "${_pair##*:}"; then
      bad "FIXTURE STALE: the decoy ${_pair##*:} is byte-identical to the control it was built from — that probe discriminates nothing"
      ga_stale=1
    fi
  done
  [ "$ga_stale" -eq 0 ] && ok "script-arms probes: all four decoys differ from the control they were built from"

  # --- THE CONTROL, run BEFORE any decoy ------------------------------------
  # Without it the four red probes below establish that the assertions fire, never that
  # they discriminate: a predicate that refuses everything fails every decoy too.
  if ga_a_live "$GA_GV_OK" && ga_a_preamble "$GA_GV_OK" && ga_a_noold "$GA_GV_OK" \
     && ga_a_replaced "$GA_GV_OK" && ga_a_exemption "$GA_GV_OK" && ga_a_preamble "$GA_GP_OK"; then
    ok "script-arms control: a copy carrying every property PASSES all five assertions in both files — the probes below discriminate rather than refuse"
  else
    bad "SELF-PROBE BROKEN — the synthesised post-repair control does not satisfy its own assertions, so every probe below fails for a reason that has nothing to do with the property it names"
  fi

  # --- THE PROBES -----------------------------------------------------------
  if ga_a_preamble "$GA_GV_NOPRE"; then
    bad "SELF-PROBE FAILED: gate-validation.md with every 'Script arms before the adjudicator' line deleted still PASSED the preamble assertion — it cannot fire"
  else
    ok "script-arms probe 1: gate-validation.md with the preamble clause deleted FAILS the preamble assertion"
  fi
  if ga_a_noold "$GA_GV_OLD"; then
    bad "SELF-PROBE FAILED: a decoy carrying the OLD step-2 wording still PASSED the deleted-clause assertion — the clause could come back unnoticed"
  elif ga_a_replaced "$GA_GV_OLD"; then
    bad "SELF-PROBE FAILED: a decoy with 're-derives the full escalated set at a fresh' removed from the Gate Failure block still PASSED the replacement assertion — it cannot fire"
  else
    ok "script-arms probe 2: a decoy reverted to the OLD step-2 wording FAILS both the deleted-clause and the replacement-token assertions"
  fi
  if ga_a_noold "$GA_GV_NEAR"; then
    bad "SELF-PROBE FAILED: the NEAR-MISS decoy carrying 'whose inputs the remediation touched' AFTER '## Gate Reset' passed the deleted-clause assertion. That assertion is FILE-WIDE by design — the clause is an instruction and must survive nowhere in the file. Do not narrow this grep to the Gate Failure block; narrowing it is what makes this probe green."
  else
    ok "script-arms probe 3: the NEAR-MISS decoy with the clause planted OUTSIDE the Gate Failure block also FAILS — the deleted-clause assertion is file-wide, and it must stay that way"
  fi
  if ga_a_preamble "$GA_GP_NOPRE"; then
    bad "SELF-PROBE FAILED: _gate-procedures.md with its 'Script arms before the adjudicator' line deleted still PASSED — the second copy is asserted by nothing"
  else
    ok "script-arms probe 4: _gate-procedures.md with the preamble clause deleted FAILS the preamble assertion — the drifted-copy case is reachable"
  fi

  # --- THE CORPUS, only now -------------------------------------------------
  ga_a_live "$GA_STEPS_GV" \
    && ok "script-arms corpus control: gate-validation.md carries exactly one '<!-- CHECK_LOADED: failure -->' marker, so the zero the next row demands is a real absence and not an empty or mis-resolved file" \
    || bad "script-arms corpus control: gate-validation.md does not carry exactly one '<!-- CHECK_LOADED: failure -->' marker — the deleted-clause zero below would be unreadable"
  ga_a_preamble "$GA_STEPS_GV" \
    && ok "corpus: gate-validation.md's escalation preamble says 'Script arms before the adjudicator'" \
    || bad "corpus: gate-validation.md does not say 'Script arms before the adjudicator' — a script FAIL is found AFTER the gate-adjudicator is dispatched, and the consumer ran the full escalated set twice for a script FAIL found after dispatch"
  ga_a_preamble "$GA_STEPS_GP" \
    && ok "corpus: _gate-procedures.md's gate-adjudication dispatch section says 'Script arms before the adjudicator'" \
    || bad "corpus: _gate-procedures.md does not say 'Script arms before the adjudicator' — the dispatch procedure the gate references has drifted from the gate's own preamble, so the ordering holds in one file and not in the other"
  ga_a_noold "$GA_STEPS_GV" \
    && ok "corpus: 'whose inputs the remediation touched' survives NOWHERE in gate-validation.md" \
    || bad "corpus: 'whose inputs the remediation touched' is still in gate-validation.md — the clause whose undecidable set sent the lead to the full escalated set is back, and the consumer ran the full escalated set twice for a script FAIL found after dispatch"
  ga_a_replaced "$GA_STEPS_GV" \
    && ok "corpus: the Gate Failure block says the escalated set is 're-derive[d] ... at a fresh' nonce" \
    || bad "corpus: the Gate Failure block does not carry 're-derives the full escalated set at a fresh' — the deleted clause was removed and nothing replaced it, so step 2 prescribes no re-run set at all"
  ga_a_exemption "$GA_STEPS_GV" \
    && ok "corpus: the Gate Failure block names 'pipeline-snapshot-history.md' — the lead-repair exemption is stated where the re-run rule is" \
    || bad "corpus: the Gate Failure block does not name 'pipeline-snapshot-history.md' — the lead-repair exemption is missing from the step that decides the re-run set"

  # --- STEP 4's STALL RUNG IS SPRINT-SCOPED ---------------------------------
  # Unscoped, `--series` reads every verdict on disk, and the reference consumer's closed sprints
  # (s302-s307) made step 4's exit 0 unreachable in every later sprint. The pin is keyed on the
  # step-4 COMMAND LINE inside the Gate Failure block, never a file-wide grep: the series-id
  # minting rule elsewhere in the file also names `sprint_id` and `pipeline-snapshot.md`.
  # ga_step4 <file>: step 4's lines, from `4. If still failing` to the next numbered step.
  ga_step4() { ga_block "$1" | awk '/^4\. If still failing/{f=1} f&&/^5\. /{exit} f'; }
  ga_a_step4() {
    local b n l
    b="$(ga_step4 "$1")"
    n="$(grep -c 'validate-gate-adjudication\.sh --series' <<<"$b")" || n=0
    l="$(grep 'validate-gate-adjudication\.sh --series' <<<"$b")"
    [ "$n" -eq 1 ] && ga_hast "$l" '--series --sprint <N> ' \
      && ga_hast "$b" '`sprint_id` line of `_bmad-output/pipeline-snapshot.md`'
  }
  GA_GV_S4="$WORK/sa-gv-step4-unscoped.md"
  # The decoy: the corpus with `--sprint <N> ` stripped from step 4's command line ONLY.
  awk '/CHECK_LOADED: failure/{blk=1} blk&&/^## Gate Reset/{blk=0}
       blk&&/^4\. If still failing/{s4=1} s4&&/^5\. /{s4=0}
       s4&&/validate-gate-adjudication\.sh --series --sprint <N> /{sub(/--sprint <N> /, "")} {print}' \
    "$GA_STEPS_GV" > "$GA_GV_S4"
  if cmp -s "$GA_STEPS_GV" "$GA_GV_S4"; then
    bad "FIXTURE STALE: stripping '--sprint <N>' from step 4's command line changed no byte, so the step-4 pin's probe discriminates nothing"
  elif ga_a_step4 "$GA_GV_S4"; then
    bad "SELF-PROBE FAILED: step 4 with '--sprint <N>' stripped from its --series line still PASSED the step-4 pin — it cannot fire"
  else
    ok "step-4 probe: gate-validation.md with '--sprint <N>' stripped from step 4's --series line FAILS the step-4 pin"
  fi
  ga_a_step4 "$GA_STEPS_GV" \
    && ok "corpus: Gate Failure step 4 carries exactly one --series line, it passes '--sprint <N>', and the step names the sprint_id line of pipeline-snapshot.md as <N>" \
    || bad "corpus: Gate Failure step 4's stall rung is not '--series --sprint <N>' on exactly one line with <N> named as the sprint_id line of _bmad-output/pipeline-snapshot.md — an unscoped rung fails on every closed sprint's stall and its exit 0 is unreachable"
fi

ga_clean_ledgers
restore

# --- CLI CELLS: the validator started as a program, one per distinct outcome (exit 0, exit 1, exit 2), each compared
# with the in-process call on the same input: stdout, stderr and exit, byte for byte (cells.decl). Each cell also
# asserts its own exit code and that the program wrote something, so two runs that both printed nothing cannot read equal.
EQ="$WORK/eq"; mkdir -p "$EQ" || { echo "FIXTURE ERROR: mkdir eq" >&2; exit 2; }
eqv() { # eqv <cell-id> <verdict> -> $EQ/<id>.{ip,cl}.{out,err,rc}; 0 when all three agree
  local id="$1" v="$2"
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga "$GATE_TYPE" "$v" > "$EQ/$id.ip.out" 2> "$EQ/$id.ip.err"; echo "$?" > "$EQ/$id.ip.rc"
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" FXCELL="$id" bash "$VALIDATOR" "$GATE_TYPE" "$v" > "$EQ/$id.cl.out" 2> "$EQ/$id.cl.err"; echo "$?" > "$EQ/$id.cl.rc"
  cmp -s "$EQ/$id.ip.out" "$EQ/$id.cl.out" && cmp -s "$EQ/$id.ip.err" "$EQ/$id.cl.err" && cmp -s "$EQ/$id.ip.rc" "$EQ/$id.cl.rc"
}
eq_twin() { printf 'in-process rc=%s out=[%s] err=[%s] / program rc=%s out=[%s] err=[%s]' "$(cat "$EQ/$1.ip.rc")" \
  "$(head -1 "$EQ/$1.ip.out")" "$(head -1 "$EQ/$1.ip.err")" "$(cat "$EQ/$1.cl.rc")" "$(head -1 "$EQ/$1.cl.out")" "$(head -1 "$EQ/$1.cl.err")"; }
restore
if eqv cli-pass "$VERDICT" && [ "$(cat "$EQ/cli-pass.cl.rc")" = 0 ] && [ -s "$EQ/cli-pass.cl.out" ]; then
  ok "cli-pass: the program accepts the complete all-PASS verdict, exit 0 with its summary, exactly as the in-process call does"
else bad "cli-pass: the program and the in-process call differ, or the outcome is not exit 0 with output ($(eq_twin cli-pass))"; fi
py_edit 'doc["verdicts"][0]["evidence"] = ""'
if eqv cli-defect "$VERDICT" && [ "$(cat "$EQ/cli-defect.cl.rc")" = 1 ] && [ -s "$EQ/cli-defect.cl.err" ]; then
  ok "cli-defect: the program refuses an empty evidence on stderr, exit 1, exactly as the in-process call does"
else bad "cli-defect: the program and the in-process call differ, or the outcome is not exit 1 on stderr ($(eq_twin cli-defect))"; fi
restore
if eqv cli-refuse "$WORK/gate-adjudication/does-not-exist.verdict.json" && [ "$(cat "$EQ/cli-refuse.cl.rc")" = 2 ] && [ -s "$EQ/cli-refuse.cl.err" ]; then
  ok "cli-refuse: the program refuses an absent verdict on stderr, exit 2, exactly as the in-process call does"
else bad "cli-refuse: the program and the in-process call differ, or the outcome is not exit 2 on stderr ($(eq_twin cli-refuse))"; fi
restore

# ============================================================================
# CARRY: a non-implementation gate re-adjudication carries a PASS forward when its subject files are unchanged.
# ============================================================================
# One world, built once: a prior pass P1 (subjects record, one sealed part, merge) and a current pass P2 whose
# plan, shard, merge and close are driven in order. Every DENY sits beside its ALLOW twin in the same world: the
# plan over an unchanged subject carries (CARRY ... P1); the same plan over a tampered prior record, a late
# record, a moved subject or an unsealed verdict names the refusal for the check. Nothing here reads the real
# map's subject declarations: CMAP is the real map with a subject root of this world's own added to every llm
# check except check 3, and CMAP_ALL is CMAP with the checks that cannot carry made script-class so every
# escalated check is carryable. Records are restored by copy, never by reverse edit.
CMW="$(mktemp -d "$WORK/carry-maps.XXXXXX")" || { echo "FIXTURE ERROR: carry maps dir" >&2; exit 2; }
CMAP="$CMW/map.yaml"; CMAP_ALL="$CMW/map-all.yaml"
# The planning roots and carry_exclude are this world's own, never the real map's: one root holds the subject and a
# run-written file (excluded from the hash), and another file sits outside every root. The carry declarations are the
# real map's (checks 1, 20, 27 and 29 at planning). CMAP_NONE is the real map with no roots block at all.
CMAP_NONE="$CMW/none/map.yaml"; mkdir -p "$CMW/none" || { echo "FIXTURE ERROR: carry maps dir" >&2; exit 2; }
awk '/^read_roots:/ { skip = 1; next } skip && /^  / { next } { skip = 0 } /^carry_exclude:/ { next } { print }' "$MAP" > "$CMAP_NONE"
awk '/^checks:/ { print "read_roots:"; print "  planning: [fxsubj/s{sprint}/**]"; print "  story: [fxstory/s{sprint}/**]"; print "carry_exclude: [fxsubj/s{sprint}/run-log.md, fxsubj/s{sprint}/.tmp.*, fxsubj/s{sprint}/.run/**]"; print "" } { print }' "$CMAP_NONE" > "$CMAP"
awk 'function keep(i) { return i == "1" || i == "20" || i == "27" || i == "29" }
     NR == FNR { if ($0 ~ /^  - id: /) { id = $3; gsub(/"/, "", id) } if ($0 ~ /^    adjudication_by_gate: /) has[id] = 1; next }
     /^  - id: /{id=$3; gsub(/"/,"",id)}
     /^    adjudication_by_gate: \{implementation: script\}$/ && !keep(id) { print "    adjudication_by_gate: {implementation: script, planning: script}"; next }
     {print} /^    adjudication: llm( |$)/ && !keep(id) && !has[id] {print "    adjudication_by_gate: {planning: script}"}' "$CMAP" "$CMAP" > "$CMAP_ALL"
c_setw() { # c_setw -> a fresh world: the project root CW and its state directory CS
  CW="$(mktemp -d "$WORK/carry.XXXXXX")" && CW="$(cd "$CW" && pwd -P)" || { echo "FIXTURE ERROR: carry world" >&2; exit 2; }
  CS="$CW/_bmad-output"; CG="$CS/gate-adjudication"; CSUB="$CW/fxsubj/s1/a.md"; CLED="$CS/planning-artifacts/.artifact-writes.jsonl"
  mkdir -p "$CS/gate-run" "$CG" "$CS/planning-artifacts" "$CW/fxsubj/s1" "$CW/fxout" "$CW/t/subagents" "$CW/save" || { echo "FIXTURE ERROR: carry world dirs" >&2; exit 2; }
  echo alpha > "$CSUB"; echo log > "$CW/fxsubj/s1/run-log.md"; echo outside > "$CW/fxout/b.md"; : > "$CLED"
  echo '{"toolUseId":"tu1"}' > "$CW/t/subagents/agent-a0123456789abcdef.meta.json"
}
cts() { python3 -c 'import sys,datetime as d; print((d.datetime.now(d.timezone.utc)+d.timedelta(seconds=int(sys.argv[1]))).strftime(sys.argv[2]))' "$1" "$2"; }
cv() { # cv <map> <args...> -> CVO (stdout and stderr), CVRC
  CVO="$(AI_DLC_PROJECT_ROOT="$CW" AI_DLC_ENFORCEMENT_MAP="$1" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga "${@:2}" 2>&1)"; CVRC=$?
}
cvhas() { grep -qF -- "$1" <<<"$CVO"; }
c_arms() { printf '{"gate":"planning","gate_type":"planning","sprint":"1","stories":[],"nonce":"%s"}\n' "$1" > "$CS/gate-run/$1.json"; }
c_spawn() { printf '{"ts":"%s","role":"gate-adjudicator","tool_use_id":"tu1"}\n' "$1" >> "$CS/spawn-ledger.jsonl"; }
c_part() { # c_part <nonce> <fail-id|-> <waived-id|-> <ids...> -> the sealed part, as a dispatched agent's Write
  local n="$1" f="$2" w="$3"; shift 3
  python3 - "$CG/$n.part-1of1.jsonl" "$n" "$f" "$w" "$CW" "$CLED" "$@" <<'PY'
import sys, json, hashlib, os, datetime
path, nonce, fail, waived, root, led = sys.argv[1:7]
with open(path, "w") as fh:
    for c in sys.argv[7:]:
        row = {"gate_nonce": nonce, "gate_series_id": os.environ.get("C_SERIES", "planning-s1-20261101T000000Z"),
               "catalog": os.environ.get("C_CATALOG", "core"),
               "adjudicator_agent_id": "a0123456789abcdef", "check_id": c, "verdict": "PASS", "evidence": "judged " + c}
        if c == fail:
            row["verdict"] = "FAIL"
        if c == waived:
            row["verdict"] = "FAIL_WAIVED"; row["waiver_id"] = "W-1"
        fh.write(json.dumps(row) + "\n")
seal = {"v": 1, "kind": "content-seal", "ts": datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
        "path": "_bmad-output/gate-adjudication/" + os.path.basename(path), "actor": "agent", "agent_id": "a0123456789abcdef",
        "session": "s", "tool": "Write", "tool_use_id": "w1", "transcript_path": root + "/t.jsonl", "root": root,
        "sha256": hashlib.sha256(open(path, "rb").read()).hexdigest()}
with open(led, "a") as fh:
    fh.write(json.dumps(seal, separators=(",", ":")) + "\n")
PY
}
c_venv() { # c_venv <verdict> -> "<carried-1-origin>|<row 1 evidence>" read from the merged envelope
  python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print(str((d.get("carried") or {}).get("1"))+"|"+[e for e in d["verdicts"] if e["check_id"]=="1"][0]["evidence"])' "$1"
}
CP1="planning-$(cts -120 %Y%m%dT%H%M%SZ)"; CP2="planning-$(cts -60 %Y%m%dT%H%M%SZ)"; CP3="planning-$(cts -30 %Y%m%dT%H%M%SZ)"
c_prior() { # c_prior <map> <fail-id|-> <waived-id|-> -- the prior pass P1 in the current world: arms, subjects record,
  # the dispatch, one sealed part (a FAIL and a FAIL_WAIVED row where named), merge. Sets CE and CARRY_OK.
  CE="$(AI_DLC_ENFORCEMENT_MAP="$1" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga --expected planning)"
  CE_N="$(printf '%s\n' "$CE" | wc -l | tr -d ' ')"
  c_arms "$CP1"
  cv "$1" --subjects planning "$CP1"
  if [ "$CVRC" -eq 0 ] && cvhas "SUBJECTS ($CG/$CP1.subjects.tsv"; then
    ok "CARRY-subjects${4:-}: --subjects writes the prior pass's subjects record (SUBJECTS, rc 0)"
  else bad "CARRY-subjects${4:-}: --subjects did not write the record (rc=$CVRC): $CVO"; fi
  c_spawn "$(cts 600 %Y-%m-%dT%H:%M:%SZ)"
  c_part "$CP1" "$2" "$3" $CE
  cv "$1" --merge planning "$CG/$CP1.verdict.json" "$CG/$CP1.part-1of1.jsonl"
  if [ "$CVRC" -eq 0 ] && cvhas "MERGED ($CG/$CP1.verdict.json" && [ -f "$CG/$CP1.merge-subjects.tsv" ]; then
    CARRY_OK=1; ok "CARRY-world${4:-}: the prior pass merges (MERGED, rc 0) and leaves its merge-subjects record beside the verdict"
  else CARRY_OK=0; bad "CARRY-world${4:-}: the prior pass did not merge (rc=$CVRC), so no carry arm below ran: $CVO"; fi
}
c_setw
c_prior "$CMAP" 20 27
if [ "$CARRY_OK" -eq 1 ]; then
  c_arms "$CP2"
  # --- MISSING SIBLINGS (BL-1268 item 6). The subject finds content-seal.sh and validate-artifact-derivations.sh beside
  # its own file, so each refusal runs the subject from a copy of its directory: every file the fixture declares it
  # reads but the one under test. CXF holds them all and is the near-miss twin of each; the project root is CW
  # through AI_DLC_PROJECT_ROOT, as for every cv. Each refusal writes nothing, so CP2's record is written after them.
  GA_SD="$(cd "$(dirname "$VALIDATOR")" && pwd)"
  c_copy() { # c_copy <omitted file|-> -> a fresh dir holding the subject and every sibling it reads but <omitted file>
    local d f
    d="$(mktemp -d "$WORK/sib.XXXXXX")" || return 1
    for f in validate-gate-adjudication.sh gate_adjudication.py content-seal.sh validate-artifact-derivations.sh \
             validate-adversarial-convergence.sh validate-steering-budget.sh validate-suppression-lifetime.sh era-token.sh resolve-record.sh; do
      [ "$f" = "$1" ] || cp "$GA_SD/$f" "$d/$f" || return 1
    done
    printf '%s\n' "$d"
  }
  cvf() { # cvf <subject dir> <map> <args...> -> CVO, CVRC from the copy of the subject in that dir
    CVO="$(AI_DLC_PROJECT_ROOT="$CW" AI_DLC_ENFORCEMENT_MAP="$2" AI_DLC_VERDICT_SCHEMA="$SCHEMA" vga_f "$1/validate-gate-adjudication.sh" "${@:3}" 2>&1)"; CVRC=$?
  }
  CXF="$(c_copy -)" && CXS="$(c_copy content-seal.sh)" && CXD="$(c_copy validate-artifact-derivations.sh)" && CXL="$(c_copy -)" \
    || { echo "FIXTURE ERROR: could not copy the subject's directory" >&2; exit 2; }
  printf '#!/usr/bin/env bash\nexit 3\n' > "$CXL/validate-artifact-derivations.sh" || { echo "FIXTURE ERROR: derivation stub" >&2; exit 2; }
  csib() { # csib <label> <rc> <token> <why> -- the last cvf refused with that rc and token, naming no file of the real tree
    if [ "$CVRC" -eq "$2" ] && cvhas "$3" && ! cvhas "$GA_SD/"; then ok "CARRY-sibling-$1: $4 (rc $2, $3)"
    else bad "CARRY-sibling-$1: $4 did not read rc $2 with [$3] from the copy (rc=$CVRC): $CVO"; fi
  }
  cvf "$CXS" "$CMAP" --subjects planning "$CP2"
  csib subjects-no-seal 2 "REFUSED: SUBJECTS-NO-SEAL: content-seal.sh is not beside this script" "--subjects run from a copy with no content-seal.sh beside it is refused"
  cvf "$CXD" "$CMAP" --subjects planning "$CP2"
  csib no-derivation-validator 2 "REFUSED: CARRY-NO-DERIVATION-VALIDATOR: validate-artifact-derivations.sh is not beside this script" "--subjects run from a copy with no validate-artifact-derivations.sh beside it is refused"
  cvf "$CXL" "$CMAP" --subjects planning "$CP2"
  csib derivation-list 2 "REFUSED: CARRY-DERIVATION-LIST: validate-artifact-derivations.sh --list exited 3" "--subjects run from a copy whose validate-artifact-derivations.sh --list exits 3 is refused"
  # ALLOW twin of the three: the full copy writes CP2's subjects record.
  cvf "$CXF" "$CMAP" --subjects planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "SUBJECTS ($CG/$CP2.subjects.tsv" && ! cvhas "SUBJECTS-NO-SEAL" && ! cvhas "CARRY-NO-DERIVATION-VALIDATOR" && ! cvhas "CARRY-DERIVATION-LIST"; then
    ok "CARRY-sibling-subjects-allow: the same --subjects from a copy holding every sibling writes the record (rc 0, SUBJECTS), naming none of the three refusals"
  else bad "CARRY-sibling-subjects-allow: --subjects from the full copy did not write the record (rc=$CVRC): $CVO"; fi
  cp "$CG/$CP1.subjects.tsv" "$CW/save/subjects.tsv"; cp "$CG/$CP1.verdict.json" "$CW/save/verdict.json"
  cp "$CS/spawn-ledger.jsonl" "$CW/save/spawn-ledger.jsonl"; cp "$CSUB" "$CW/save/a.md"
  # DENY: a hand-edited prior subjects record is not the file --subjects wrote.
  echo "@	fxsubj/s1/a.md	0000000000000000000000000000000000000000000000000000000000000000" >> "$CG/$CP1.subjects.tsv"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 1 CARRY-SUBJECTS-UNATTESTED" && ! cvhas "CARRY 1 "; then
    ok "CARRY-tsv-edited: a hand-edited subjects record is refused by the seal -- check 1 reads ADJUDICATE CARRY-SUBJECTS-UNATTESTED, none carried"
  else bad "CARRY-tsv-edited: an edited subjects record did not read CARRY-SUBJECTS-UNATTESTED (rc=$CVRC): $CVO"; fi
  cp "$CW/save/subjects.tsv" "$CG/$CP1.subjects.tsv"
  # DENY: a subjects record stamped after the first adjudicator spawn is late. The spawn is CP1's own time plus one second,
  # inside the dispatch window; the record was written after CP1 was minted 120 s in the past, so it is always the later.
  c_spawn "$(python3 -c 'import sys,datetime as d; print((d.datetime.strptime(sys.argv[1][-16:],"%Y%m%dT%H%M%SZ")+d.timedelta(seconds=1)).strftime("%Y-%m-%dT%H:%M:%SZ"))' "$CP1")"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 1 CARRY-SUBJECTS-LATE" && ! cvhas "CARRY 1 "; then
    ok "CARRY-tsv-late: a subjects record stamped after the first adjudicator spawn reads CARRY-SUBJECTS-LATE, none carried"
  else bad "CARRY-tsv-late: a late subjects record did not read CARRY-SUBJECTS-LATE (rc=$CVRC): $CVO"; fi
  cp "$CW/save/spawn-ledger.jsonl" "$CS/spawn-ledger.jsonl"
  # DENY: an edited prior verdict (the FAIL row of check 20 rewritten to PASS) is not attested, so nothing carries from it.
  python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); [e.__setitem__("verdict","PASS") for e in d["verdicts"] if e["check_id"]=="20"]; json.dump(d,open(p,"w"),indent=2)' "$CG/$CP1.verdict.json"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 20 CARRY-PRIOR-UNATTESTED" && cvhas "ADJUDICATE 1 CARRY-PRIOR-UNATTESTED" && ! cvhas "CARRY 20 "; then
    ok "CARRY-verdict-edited: an edited prior verdict (FAIL rewritten to PASS) is unattested -- check 20 does not carry as a PASS, check 1 reads CARRY-PRIOR-UNATTESTED"
  else bad "CARRY-verdict-edited: an edited prior verdict was not refused (rc=$CVRC): $CVO"; fi
  cp "$CW/save/verdict.json" "$CG/$CP1.verdict.json"
  # DENY: a moved subject is not carried.
  echo beta >> "$CSUB"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 1 CARRY-SUBJECT-MOVED" && ! cvhas "CARRY 1 "; then
    ok "CARRY-moved-plan: a subject file edited after the prior pass reads ADJUDICATE CARRY-SUBJECT-MOVED, none carried"
  else bad "CARRY-moved-plan: a moved subject did not read CARRY-SUBJECT-MOVED (rc=$CVRC): $CVO"; fi
  cp "$CW/save/a.md" "$CSUB"
  # DENY: the plan run from a copy with no content-seal.sh beside it degrades to carrying nothing and writes no record.
  cvf "$CXS" "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "NOTE: CARRY-NO-SEAL: content-seal.sh is not beside this script" && cvhas "CARRY none" && ! cvhas "CARRY 1 " && [ ! -e "$CG/$CP2.carry.tsv" ] && ! cvhas "$GA_SD/"; then
    ok "CARRY-sibling-no-seal: --carry-plan from a copy with no content-seal.sh beside it notes CARRY-NO-SEAL and carries nothing (CARRY none, rc 0), no record written"
  else bad "CARRY-sibling-no-seal: --carry-plan from a seal-less copy did not degrade with CARRY-NO-SEAL (rc=$CVRC): $CVO"; fi
  # --- PLAN REFUSALS (BL-1268 item 6): each arm moves one file of the prior pass or of this one, and crst puts every file
  # back by copy. CP2 holds no carry record here, so each plan judges rather than re-prints. ALLOW twin of them all:
  # CARRY-allow below, the same plan over the restored files.
  cp "$CG/$CP1.part-1of1.jsonl" "$CW/save/part.jsonl"; cp "$CG/$CP1.merge-subjects.tsv" "$CW/save/merge-subjects.tsv"
  cp "$CLED" "$CW/save/ledger.jsonl"
  crst() { # crst -> the prior pass, the subject and both ledgers as saved, and no part, verdict or carry record at CP2
    cp "$CW/save/verdict.json" "$CG/$CP1.verdict.json"; cp "$CW/save/part.jsonl" "$CG/$CP1.part-1of1.jsonl"
    cp "$CW/save/merge-subjects.tsv" "$CG/$CP1.merge-subjects.tsv"; cp "$CW/save/spawn-ledger.jsonl" "$CS/spawn-ledger.jsonl"
    cp "$CW/save/a.md" "$CSUB"; cp "$CW/save/ledger.jsonl" "$CLED"
    rm -f "$CG/$CP2.carry.tsv" "$CG/$CP2.part-1of1.jsonl" "$CG/$CP2.verdict.json"
  }
  cpd() { # cpd <label> <code> <why> -- plan CP2: checks 1 and 29 read <code>, nothing carries, no record; then crst
    cv "$CMAP" --carry-plan planning "$CP2"
    if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 1 $2" && cvhas "ADJUDICATE 29 $2" && ! grep -q '^CARRY ' <<<"$CVO" && [ ! -e "$CG/$CP2.carry.tsv" ]; then
      ok "CARRY-plan-$1: $3 -- ADJUDICATE 1 and 29 $2, none carried, no record written"
    else bad "CARRY-plan-$1: $3 did not read $2 with nothing carried (rc=$CVRC): $CVO"; fi
    crst
  }
  cpn() { # cpn <label> <nonce> <note> <why> -- the last cv noted <note>, printed CARRY none and wrote no record at <nonce>
    if [ "$CVRC" -eq 0 ] && cvhas "NOTE: $3" && cvhas "CARRY none" && [ ! -e "$CG/$2.carry.tsv" ]; then
      ok "CARRY-plan-$1: $4 carries nothing (NOTE $3, CARRY none, rc 0), no record written"
    else bad "CARRY-plan-$1: $4 did not read [NOTE: $3] with CARRY none (rc=$CVRC): $CVO"; fi
  }
  python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); d["gate_nonce"]="planning-20200101T000000Z"; json.dump(d,open(p,"w"),indent=2)' "$CG/$CP1.verdict.json"
  cpd prior-mismatch CARRY-PRIOR-MISMATCH "a prior verdict naming another gate_nonce"
  # A damaged prior verdict still leaves a plan: the two files below are not a verdict object at all.
  printf '{bad' > "$CG/$CP1.verdict.json"
  cpd prior-not-json CARRY-PRIOR-NO-VERDICT "a prior verdict that is not valid JSON"
  printf '[]\n' > "$CG/$CP1.verdict.json"
  cpd prior-not-object CARRY-PRIOR-MISMATCH "a prior verdict that is valid JSON and not an object"
  rm -f "$CG/$CP1.part-1of1.jsonl"
  cpd prior-unsharded CARRY-PRIOR-UNSHARDED "a prior pass whose part file is absent"
  echo >> "$CG/$CP1.part-1of1.jsonl"
  cpd part-unsealed CARRY-PART-UNSEALED "a prior part one byte longer than its seal"
  C_SERIES=planning-s1-20261102T000000Z c_part "$CP1" 20 27 $CE
  cpd series-moved CARRY-SERIES-MOVED "a prior part resealed under another series than its verdict's"
  rm -f "$CG/$CP1.merge-subjects.tsv"
  cpd merge-record CARRY-MERGE-RECORD-UNATTESTED "a prior pass with no merge-subjects record"
  # The added row is a file row, so check 1's combined hash still agrees and only the seal can refuse.
  echo "@	fxsubj/s1/a.md	0000000000000000000000000000000000000000000000000000000000000000" >> "$CG/$CP1.merge-subjects.tsv"
  cpd merge-record-edited CARRY-MERGE-RECORD-UNATTESTED "a prior merge-subjects record with a hand-added row"
  : > "$CS/spawn-ledger.jsonl"
  cpd no-dispatch CARRY-NO-DISPATCH-WINDOW "a prior pass with no adjudicator spawn on the ledger"
  printf '```derived\n$ cat fxout/b.md\nwrong\n```\n' >> "$CSUB"
  cpd derivations-fail CARRY-DERIVATIONS-FAIL "a subject whose derived block records output its command does not print"
  # Its near-miss: the same block recording what the command does print is only an edit to the subject.
  printf '```derived\n$ cat fxout/b.md\noutside\n```\n' >> "$CSUB"
  cpd derivations-true CARRY-SUBJECT-MOVED "a subject that gained a derived block whose recorded output is right"
  # A check the prior part never judged is refused alone: check 1 of the same part is the ALLOW twin in the same output.
  c_part "$CP1" 20 27 $(printf '%s\n' "$CE" | grep -vx 29)
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 29 CARRY-NOT-IN-PRIOR" && cvhas "CARRY 1 $CP1" && [ "$(cut -f1 "$CG/$CP2.carry.tsv")" = 1 ]; then
    ok "CARRY-plan-not-in-prior: a check with no row in the prior's sealed part reads ADJUDICATE 29 CARRY-NOT-IN-PRIOR; check 1 of the same part carries and is the record's only row"
  else bad "CARRY-plan-not-in-prior: a check absent from the prior part did not read CARRY-NOT-IN-PRIOR beside CARRY 1 (rc=$CVRC): $CVO"; fi
  crst
  cv "$CMAP" --carry-plan implementation "implementation-${CP2#planning-}"
  cpn gate "implementation-${CP2#planning-}" "CARRY-GATE: implementation is not one of" "a plan on an implementation gate"
  cv "$CMAP" --carry-plan planning "story-${CP2#planning-}"
  cpn nonce "story-${CP2#planning-}" "CARRY-NONCE: 'story-${CP2#planning-}' is not a planning gate_nonce" "a planning plan with a story nonce"
  cv "$CMAP" --carry-plan planning "$CP3"   # CP3 has no arms record until the third pass below
  cpn no-arms "$CP3" "CARRY-NO-ARMS: gate-run/$CP3.json is absent" "a plan for a pass with no arms record"
  printf '{"gate":"planning","gate_type":"story","sprint":"1","stories":[],"nonce":"%s"}\n' "$CP2" > "$CS/gate-run/$CP2.json"
  cv "$CMAP" --carry-plan planning "$CP2"
  cpn no-arms-other-gate "$CP2" "CARRY-NO-ARMS: gate-run/$CP2.json is absent or names another gate type" "a plan for a pass whose arms record names another gate type"
  c_arms "$CP2"; crst
  c_part "$CP2" - - $CE
  cv "$CMAP" --carry-plan planning "$CP2"
  cpn late "$CP2" "CARRY-LATE: pass $CP2 already has a verdict or a part and no carry record" "a plan run after a part of the pass exists"
  crst
  cp "$CG/$CP1.verdict.json" "$CG/$CP2.verdict.json"
  cv "$CMAP" --carry-plan planning "$CP2"
  cpn late-verdict "$CP2" "CARRY-LATE: pass $CP2 already has a verdict or a part and no carry record" "a plan run after a verdict of the pass exists, with no part"
  crst
  # A LEAD ROW IN THE WINDOW (BL-1293): a lead write to a subject file is a sanctioned lead re-render, recorded by the
  # remediation guard as an artifact-write row with agent_id "" (an intent, written before any deny). Such a row on the
  # subject, stamped inside [prior nonce, prior generated_at], does not refuse the carry; the same row with a dispatched
  # agent_id still reads CARRY-WRITTEN-IN-WINDOW. The rows take the guard's shape. A plan re-run re-prints the record the
  # first run wrote, so each plan here starts with no record (CNOREC: none before the first) and the record and the
  # ledger are put back as they were (no record; the ledger by copy) before CARRY-allow writes the real one.
  [ ! -e "$CG/$CP2.carry.tsv" ] && CNOREC=1 || CNOREC=0
  cp "$CLED" "$CW/save/ledger.jsonl"
  CGA="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["generated_at"])' "$CG/$CP1.verdict.json")"
  c_awrow() { # c_awrow <agent_id> -> one guard-shaped artifact-write row on the subject, ts the prior verdict's generated_at
    python3 -c 'import json,sys; print(json.dumps({"v": 1, "kind": "artifact-write", "ts": sys.argv[1], "path": "fxsubj/s1/a.md", "agent_id": sys.argv[2], "session": "s", "tool": "Edit", "tool_use_id": "", "transcript_path": "", "agent_transcript": False, "root": sys.argv[3]}, separators=(",", ":")))' "$CGA" "$1" "$CW" >> "$CLED"
  }
  c_awrow ""
  CLR="$(grep -c '"kind":"artifact-write","ts":"'"$CGA"'","path":"fxsubj/s1/a.md","agent_id":""' "$CLED")" || CLR=0
  cvf "$CXF" "$CMAP" --carry-plan planning "$CP2"
  if [ "$CNOREC" -eq 1 ] && [ -n "$CGA" ] && [ "$CLR" -eq 1 ] && [ "$CVRC" -eq 0 ] && cvhas "CARRY 1 $CP1" && [ -s "$CG/$CP2.carry.tsv" ] && ! cvhas "CARRY-WRITTEN-IN-WINDOW"; then
    ok "CARRY-lead-row: a lead row (agent_id \"\") on the subject inside the prior pass's window does not refuse the carry -- CARRY 1 from $CP1, the record written"
  else bad "CARRY-lead-row: a lead re-render row refused the carry (no record before: $CNOREC, lead rows $CLR at ts [$CGA], rc=$CVRC): $CVO"; fi
  rm -f "$CG/$CP2.carry.tsv"
  c_awrow a0123456789abcdef
  cvf "$CXF" "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 1 CARRY-WRITTEN-IN-WINDOW" && ! cvhas "CARRY 1 " && ! cvhas "CARRY-RECORDED"; then
    ok "CARRY-agent-row: the same row with a dispatched agent_id beside it reads ADJUDICATE 1 CARRY-WRITTEN-IN-WINDOW, none carried"
  else bad "CARRY-agent-row: a dispatched write in the window did not refuse the carry (rc=$CVRC): $CVO"; fi
  rm -f "$CG/$CP2.carry.tsv"; cp "$CW/save/ledger.jsonl" "$CLED"
  # ALLOW twin of the moved-subject and no-seal arms, and of CARRY-empty-subject in the empty world below: the same plan, from the copy holding every sibling,
  # carries when the edits are to a run-written file inside the root that carry_exclude names (fxsubj/s1/run-log.md) and
  # to a file outside every root (fxout/b.md).
  echo changed >> "$CW/fxout/b.md"; echo changed >> "$CW/fxsubj/s1/run-log.md"
  cvf "$CXF" "$CMAP" --carry-plan planning "$CP2"
  CUNC="$(printf '%s\n' "$CVO" | awk '/^ADJUDICATE /{print $2}')"
  if [ "$CVRC" -eq 0 ] && cvhas "CARRY 1 $CP1" && cvhas "CARRY 29 $CP1" && [ -s "$CG/$CP2.carry.tsv" ] && grep -qx changed "$CW/fxout/b.md" && grep -qx changed "$CW/fxsubj/s1/run-log.md" && ! cvhas "CARRY-NO-SEAL"; then
    ok "CARRY-allow: with a carry_exclude file and a file outside every root edited, the plan from the full copy still carries -- CARRY 1 and CARRY 29 from $CP1, and the carry record is written"
  else bad "CARRY-allow: the unchanged world did not carry (rc=$CVRC): $CVO"; fi
  if cvhas "ADJUDICATE 3 CARRY-REFUSED-CHECK"; then ok "CARRY-check3: check 3 is never carried -- ADJUDICATE 3 CARRY-REFUSED-CHECK"
  else bad "CARRY-check3: check 3 was not named CARRY-REFUSED-CHECK: $CVO"; fi
  if cvhas "ADJUDICATE 20 CARRY-NOT-PASS" && ! cvhas "CARRY 20 "; then ok "CARRY-fail: a prior FAIL row is not carried -- ADJUDICATE 20 CARRY-NOT-PASS"
  else bad "CARRY-fail: the prior FAIL row of check 20 was not refused as CARRY-NOT-PASS: $CVO"; fi
  if cvhas "ADJUDICATE 27 CARRY-PRIOR-ROW-MISMATCH" && ! cvhas "CARRY 27 "; then ok "CARRY-waived: a prior FAIL_WAIVED row (it carries a waiver_id) is not carried -- ADJUDICATE 27 CARRY-PRIOR-ROW-MISMATCH"
  else bad "CARRY-waived: the prior FAIL_WAIVED row of check 27 was not refused: $CVO"; fi
  # --- shard: the slice is the uncarried set, 3 20 27.
  cv "$CMAP" --expected planning --shard 1/1 --nonce "$CP2"
  if [ "$CVRC" -eq 0 ] && [ -n "$CUNC" ] && [ "$CVO" = "$CUNC" ]; then
    ok "CARRY-shard: --shard 1/1 --nonce slices exactly the checks the plan left to adjudicate ($(printf "%s" "$CUNC" | tr "\n" " ")), not the whole escalated set of $CE_N"
  else bad "CARRY-shard: the shard slice is not the uncarried set (rc=$CVRC): $CVO"; fi
  c_spawn "$(cts 700 %Y-%m-%dT%H:%M:%SZ)"
  c_part "$CP2" - - $CVO
  # DENY: a carry whose subject moved between the plan and the merge is refused at the merge.
  echo beta >> "$CSUB"
  cv "$CMAP" --merge planning "$CG/$CP2.verdict.json" "$CG/$CP2.part-1of1.jsonl"
  if [ "$CVRC" -ne 0 ] && cvhas "when the carry was planned" && [ ! -e "$CG/$CP2.verdict.json" ]; then
    ok "CARRY-moved-merge: a subject edited between the plan and the merge refuses the merge (CARRY-SUBJECT-MOVED ... when the carry was planned), no verdict written"
  else bad "CARRY-moved-merge: the merge over a moved subject was not refused (rc=$CVRC): $CVO"; fi
  # DENY, the plan-time guard on its own subject: the origin is re-merged over the moved subject, so its merge-time record
  # agrees with the moved subject and only the plan's own hash tells the carry's subject from the current one.
  echo beta >> "$CSUB"
  rm -f "$CG/$CP1.merge-subjects.tsv" "$CG/$CP1.verdict.json"
  cv "$CMAP" --merge planning "$CG/$CP1.verdict.json" "$CG/$CP1.part-1of1.jsonl"; CREM=$CVRC
  cv "$CMAP" --merge planning "$CG/$CP2.verdict.json" "$CG/$CP2.part-1of1.jsonl"
  if [ "$CREM" -eq 0 ] && [ "$CVRC" -eq 2 ] && cvhas "REFUSED: --merge: CARRY-SUBJECT-MOVED" && cvhas "when the carry was planned" && [ ! -e "$CG/$CP2.verdict.json" ]; then
    ok "CARRY-moved-plan-hash: a carry planned over a subject that moved, with the origin re-merged over the moved subject, is refused by the plan's own hash (rc 2, REFUSED: --merge: CARRY-SUBJECT-MOVED ... when the carry was planned), no verdict written"
  else bad "CARRY-moved-plan-hash: the merge over a re-merged origin was not refused by the plan's hash (origin re-merge rc=$CREM, rc=$CVRC): $CVO"; fi
  cp "$CW/save/a.md" "$CSUB"
  rm -f "$CG/$CP1.merge-subjects.tsv" "$CG/$CP1.verdict.json"
  cv "$CMAP" --merge planning "$CG/$CP1.verdict.json" "$CG/$CP1.part-1of1.jsonl"
  if [ "$CVRC" -ne 0 ]; then bad "CARRY-moved-plan-hash: the origin did not re-merge over the restored subject (rc=$CVRC): $CVO"; fi
  # DENY: the origin's verdict gone between the plan and the merge. ALLOW twin: CARRY-merge, the same merge with it back.
  mv "$CG/$CP1.verdict.json" "$CW/save/v1.json"
  cv "$CMAP" --merge planning "$CG/$CP2.verdict.json" "$CG/$CP2.part-1of1.jsonl"
  if [ "$CVRC" -eq 2 ] && cvhas "REFUSED: --merge: CARRY-PRIOR-NO-VERDICT: check 1 cannot be carried from $CP1" && [ ! -e "$CG/$CP2.verdict.json" ]; then
    ok "CARRY-merge-no-verdict: a merge whose origin verdict is absent is refused (rc 2, REFUSED: --merge: CARRY-PRIOR-NO-VERDICT), no verdict written"
  else bad "CARRY-merge-no-verdict: the merge over an absent origin verdict was not refused by name (rc=$CVRC): $CVO"; fi
  mv "$CW/save/v1.json" "$CG/$CP1.verdict.json"
  cv "$CMAP" --merge planning "$CG/$CP2.verdict.json" "$CG/$CP2.part-1of1.jsonl"
  CENV="$(c_venv "$CG/$CP2.verdict.json" 2>&1)"
  if [ "$CVRC" -eq 0 ] && cvhas "MERGED ($CG/$CP2.verdict.json" && [ "$CENV" = "$CP1|carried from $CP1, subjects unchanged: judged 1" ]; then
    ok "CARRY-merge: the unchanged merge writes the envelope carried:{1:$CP1} and check 1's row from the sealed origin part, evidence 'carried from <origin>, subjects unchanged: judged 1'"
  else bad "CARRY-merge: the unchanged merge did not carry the origin part's row (rc=$CVRC, envelope [$CENV]): $CVO"; fi
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  if [ "$CVRC" -eq 0 ] && cvhas "PASS"; then ok "CARRY-adjudicate: adjudicating the carried verdict passes (rc 0, PASS)"
  else bad "CARRY-adjudicate: the carried verdict did not adjudicate (rc=$CVRC): $CVO"; fi
  # DENY: the close re-hashes the carried subjects.
  echo beta >> "$CSUB"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  if [ "$CVRC" -ne 0 ] && cvhas "when the carry was planned"; then
    ok "CARRY-moved-close: adjudicating the carried verdict after a subject moved is refused (CARRY-SUBJECT-MOVED)"
  else bad "CARRY-moved-close: a carried verdict over a moved subject still adjudicated (rc=$CVRC): $CVO"; fi
  cp "$CW/save/a.md" "$CSUB"
  # DENY: a hand-edited carry record is not the file --carry-plan wrote.
  cp "$CG/$CP2.carry.tsv" "$CW/save/carry.tsv"
  echo "7	$CP1	0000000000000000000000000000000000000000000000000000000000000000" >> "$CG/$CP2.carry.tsv"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  if [ "$CVRC" -ne 0 ] && cvhas "CARRY-UNATTESTED"; then ok "CARRY-record-edited: a hand-edited carry record is refused (CARRY-UNATTESTED) at the close"
  else bad "CARRY-record-edited: an edited carry record was not refused (rc=$CVRC): $CVO"; fi
  cp "$CW/save/carry.tsv" "$CG/$CP2.carry.tsv"
  # --- a third pass: what P2 carried is not carried again; what P2 judged is.
  c_arms "$CP3"
  cv "$CMAP" --carry-plan planning "$CP3"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 1 CARRY-CHAINED" && cvhas "CARRY 20 $CP2"; then
    ok "CARRY-chained: a check P2 carried is refused again (ADJUDICATE 1 CARRY-CHAINED); the twin P2 judged itself carries (CARRY 20 $CP2)"
  else bad "CARRY-chained: a chained carry was not refused beside its judged twin (rc=$CVRC): $CVO"; fi
  # ALLOW twin of CARRY-merge: the lead dispatched every check after a refusal, so the parts hold the whole escalated
  # set at a nonce that has a carry record. The merge ignores the record and writes no `carried` envelope.
  c_spawn "$(cts 800 %Y-%m-%dT%H:%M:%SZ)"
  c_part "$CP3" - - $CE
  cv "$CMAP" --merge planning "$CG/$CP3.verdict.json" "$CG/$CP3.part-1of1.jsonl"
  CENV3="$(python3 -c 'import json,sys; print("carried" in json.load(open(sys.argv[1])))' "$CG/$CP3.verdict.json" 2>&1)"
  if [ "$CVRC" -eq 0 ] && cvhas "MERGED ($CG/$CP3.verdict.json" && [ -s "$CG/$CP3.carry.tsv" ] && [ "$CENV3" = "False" ]; then
    ok "CARRY-merge-full: whole-set parts at a nonce that holds a carry record merge (rc 0) and the verdict carries nothing -- the carry record is left unused"
  else bad "CARRY-merge-full: whole-set parts at a carried nonce did not merge plainly (rc=$CVRC, carried-in-verdict [$CENV3]): $CVO"; fi
  # The roots: the map's list is what --read-roots prints; an override file beside the map REPLACES that one gate's list.
  cv "$CMAP" --read-roots planning --sprint 1
  if [ "$CVRC" -eq 0 ] && [ "$CVO" = "fxsubj/s1/**" ]; then ok "CARRY-roots-core: with no override file, --read-roots planning prints the map's list with {sprint} filled (fxsubj/s1/**)"
  else bad "CARRY-roots-core: --read-roots planning did not print the map's list (rc=$CVRC): $CVO"; fi
  CSTORY0="fxstory/s1/**"
  mkdir -p "$CMW/extensions" && printf '{"planning": ["fxout/**"]}\n' > "$CMW/extensions/gate-read-roots.json"
  cv "$CMAP" --read-roots planning --sprint 1
  if [ "$CVRC" -eq 0 ] && [ "$CVO" = "fxout/**" ]; then ok "CARRY-roots-override: extensions/gate-read-roots.json beside the map replaces planning's list (fxout/** only)"
  else bad "CARRY-roots-override: the override did not replace planning's list (rc=$CVRC): $CVO"; fi
  cv "$CMAP" --read-roots story --sprint 1
  if [ "$CVRC" -eq 0 ] && [ -n "$CSTORY0" ] && [ "$CVO" = "$CSTORY0" ]; then ok "CARRY-roots-other: the override names planning only -- story keeps the map's list"
  else bad "CARRY-roots-other: the planning override leaked into story (rc=$CVRC): $CVO"; fi
  rm -f "$CMW/extensions/gate-read-roots.json"
  # --- REFUSALS (BL-1268 item 6): each refusal the carry code can reach, seeded and read by its own message and exit. The
  # records a refusal needs (a carry record, an origin's merge-subjects record) are written by hand and sealed by the
  # program's own seal helper (c_seal), so the refusal under test is the only thing wrong with them; CARRY-refuse-control
  # is the same forged-and-sealed record with nothing wrong, and it merges.
  cer() { # cer <label> <rc> <message-fragment> <why> -- the last cv refused with that rc and fragment
    if [ "$CVRC" -eq "$2" ] && cvhas "$3" && { [ -z "${5:-}" ] || ! cvhas "$5"; }; then ok "CARRY-refuse-$1: $4 (rc $2, $3)"
    else bad "CARRY-refuse-$1: $4 did not read rc $2 with [$3] (rc=$CVRC): $CVO"; fi
  }
  c_seal() { # c_seal <file> <actor> -> the program row for the file's current bytes
    ( . "$(dirname "$VALIDATOR")/content-seal.sh" && seal_record_expect "$CS" "program:$2" "$(shasum -a 256 "$1" | awk '{print $1}')" "$1" ) >/dev/null 2>&1
  }
  CH="$(awk -F'\t' '$1 == "1" { print $3 }' "$CW/save/carry.tsv")"
  CK="$(printf '%s\n' "$CE" | awk '$0 != "3" && $0 != "3a" && $0 != "1" && $0 != "20" && $0 != "27" && $0 != "29" { print; exit }')"
  cm_merge() { # cm_merge <n> <carry-record-text> <carried ids> -> --merge over parts for every other escalated check
    local n="planning-$(cts -$((3000 + 100 * $1)) %Y%m%dT%H%M%SZ)" tu
    CMN="$n"
    tu="$(printf '%s\n' "$CE" | awk -v s=" $3 " 'index(s, " " $0 " ") == 0')"
    c_arms "$n"; c_part "$n" - - $tu
    printf '%s' "$2" > "$CG/$n.carry.tsv"; c_seal "$CG/$n.carry.tsv" gate-adjudication-carry
    cv "$CMAP" --merge planning "$CG/$n.verdict.json" "$CG/$n.part-1of1.jsonl"
  }
  TAB="$(printf '\t')"
  cm_merge 1 "3${TAB}$CP1${TAB}$CH
" "3"
  cer merge-not-expected 2 "carry record names check(s) outside the escalated set" "a carry record naming check 3, which is never carried, is refused at the merge"
  # The same record at the shard slice. ALLOW twin: CARRY-shard.
  cv "$CMAP" --expected planning --shard 1/1 --nonce "$CMN"
  cer shard-not-expected 2 "REFUSED: CARRY-NOT-EXPECTED: $CMN.carry.tsv names check(s) outside the escalated set or never carried" "a carry record naming check 3 is refused by --expected --shard --nonce"
  # A part never records a carry. The part is a copy of CP2's with the key on its LAST row; ALLOW twin: CARRY-merge, which
  # read the unedited part through the same row contract.
  CPF="$CW/save/$CP2.part-1of1.jsonl"
  python3 -c 'import json,sys; L=[json.loads(x) for x in open(sys.argv[1])]; L[-1]["carried"]=sys.argv[3]; open(sys.argv[2],"w").write("".join(json.dumps(r)+"\n" for r in L)); print(len(L))' "$CG/$CP2.part-1of1.jsonl" "$CPF" "$CP1" > "$CW/save/part-n"
  cv "$CMAP" --check-part "$CPF"
  cer part-field 2 "$CPF:$(cat "$CW/save/part-n") carries a \`carried\` field. CARRY-PART-FIELD" "a part whose last row carries a \`carried\` key is refused by --check-part" "PART-OK"
  cm_merge 5 "20${TAB}$CP1${TAB}$CH
" "20"
  cer merge-origin-row 2 "--merge: CARRY-NOT-PASS: check 20 cannot be carried from $CP1" "a carry record over an origin row that is a FAIL is refused at the merge"
  C_SERIES=planning-s1-20261102T000000Z cm_merge 6 "1${TAB}$CP1${TAB}$CH
" "1"
  cer series-moved 2 "CARRY-SERIES-MOVED: check 1 was judged in series" "parts of another series than the origin's are refused at the merge"
  C_CATALOG=ext:gate-validation-domain cm_merge 7 "1${TAB}$CP1${TAB}$CH
" "1"
  cer catalog-moved 2 "CARRY-CATALOG-MOVED: check 1 was judged against catalog" "parts of another catalog than the origin's are refused at the merge"
  # --- the close: CP2's verdict carries check 1; each edit below is restored by copy.
  cc_close() { # cc_close <carry record text> <carried map: id origin ...> -> the close of CP2's verdict over a forged, sealed record
    printf '%s' "$1" > "$CG/$CP2.carry.tsv"; c_seal "$CG/$CP2.carry.tsv" gate-adjudication-carry
    python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); d["carried"]=dict(zip(sys.argv[2::2], sys.argv[3::2])); json.dump(d,open(p,"w"),indent=2)' "$CG/$CP2.verdict.json" "${@:2}"
    cv "$CMAP" planning "$CG/$CP2.verdict.json"
    cp "$CW/save/v2.json" "$CG/$CP2.verdict.json"
  }
  cp "$CG/$CP2.verdict.json" "$CW/save/v2.json"
  cc_close "1${TAB}$CP1${TAB}$CH
29${TAB}$CP1${TAB}$CH
" 1 "$CP1" 29 "$CP1"
  if [ "$CVRC" -eq 0 ] && cvhas "PASS"; then
    ok "CARRY-refuse-control: a carry record written by hand and sealed by the program's own helper, with the verdict's carried map to match, closes (rc 0, PASS), so the refusals below are each about their one altered field"
  else bad "CARRY-refuse-control: the hand-written sealed carry record did not close (rc=$CVRC), so the refusal arms below prove nothing: $CVO"; fi
  cc_close "1${TAB}$CP1${TAB}$CH
$CK${TAB}$CP1${TAB}$CH
" 1 "$CP1" "$CK" "$CP1"
  cer not-declared 1 "CARRY-NOT-DECLARED: check $CK declares no subject" "a carry record naming check $CK, which declares no planning subject, is refused at the close"
  cc_close "1${TAB}planning-20200101T000000Z${TAB}$CH
" 1 planning-20200101T000000Z
  cer merge-record-absent 1 "CARRY-MERGE-RECORD-UNATTESTED" "a carry record whose origin has no merge-subjects record is refused at the close"
  CO5="planning-$(cts -2500 %Y%m%dT%H%M%SZ)"
  awk -F'\t' -v OFS='\t' '$1 == "1" && $2 == "*" { $3 = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff" } { print }' "$CG/$CP1.merge-subjects.tsv" > "$CG/$CO5.merge-subjects.tsv"
  c_seal "$CG/$CO5.merge-subjects.tsv" gate-adjudication-merge-subjects
  cc_close "1${TAB}$CO5${TAB}$CH
" 1 "$CO5"
  cer merge-origin-moved 1 "do not hash as they did at origin $CO5" "an attested origin merge record whose combined hash differs from the carried one is refused at the close"
  cp "$CW/save/carry.tsv" "$CG/$CP2.carry.tsv"; c_seal "$CG/$CP2.carry.tsv" gate-adjudication-carry
  python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); d["carried"]={}; json.dump(d,open(p,"w"),indent=2)' "$CG/$CP2.verdict.json"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer close-empty-carried 1 "CARRY-ENVELOPE-MISMATCH: \`carried\` is not a non-empty object" "a verdict whose carried object is empty is refused at the close"
  cp "$CW/save/v2.json" "$CG/$CP2.verdict.json"
  python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); d["carried"]={"1":"planning-20200101T000000Z"}; json.dump(d,open(p,"w"),indent=2)' "$CG/$CP2.verdict.json"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer close-envelope 1 "CARRY-ENVELOPE-MISMATCH: the verdict's" "a verdict whose carried map is not the carry record's is refused at the close"
  cp "$CW/save/v2.json" "$CG/$CP2.verdict.json"
  python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); [e.__setitem__("evidence","judged 1") for e in d["verdicts"] if e["check_id"]=="1"]; json.dump(d,open(p,"w"),indent=2)' "$CG/$CP2.verdict.json"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer close-row 1 "CARRY-ROW: check '1' is named carried" "a carried check whose evidence does not open with its origin is refused at the close"
  cp "$CW/save/v2.json" "$CG/$CP2.verdict.json"
  cp "$CS/gate-run/$CP2.json" "$CW/save/arms2.json"; rm -f "$CS/gate-run/$CP2.json"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer close-no-arms 1 "CARRY-NO-ARMS: gate-run/$CP2.json is absent" "a carried verdict whose pass has no arms record is refused at the close"
  cp "$CW/save/arms2.json" "$CS/gate-run/$CP2.json"
  rm -f "$CG/$CP2.carry.tsv"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer close-no-record 1 "CARRY-UNATTESTED: the verdict names carried checks and $CP2.carry.tsv is absent" "a carried verdict whose carry record is absent is refused at the close"
  cp "$CW/save/carry.tsv" "$CG/$CP2.carry.tsv"
  # The origin's merge record edited, not absent: the added row is a file row, so only the seal can refuse.
  cp "$CG/$CP1.merge-subjects.tsv" "$CW/save/origin-merge.tsv"
  echo "@	fxsubj/s1/a.md	0000000000000000000000000000000000000000000000000000000000000000" >> "$CG/$CP1.merge-subjects.tsv"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer merge-record-edited 1 "CARRY-MERGE-RECORD-UNATTESTED: $CG/$CP1.merge-subjects.tsv is absent or not the file the origin's merge wrote" "a carried verdict whose origin merge-subjects record has a hand-added row is refused at the close"
  cp "$CW/save/origin-merge.tsv" "$CG/$CP1.merge-subjects.tsv"
  printf '3\t%s\t%s\n' "$CP1" "$CH" > "$CG/$CP2.carry.tsv"; c_seal "$CG/$CP2.carry.tsv" gate-adjudication-carry
  python3 -c 'import json,sys; p=sys.argv[1]; d=json.load(open(p)); d["carried"]={"3":sys.argv[2]}; json.dump(d,open(p,"w"),indent=2)' "$CG/$CP2.verdict.json" "$CP1"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer close-not-expected 1 "are not escalated here, or are never carried" "a carry record naming check 3, which is never carried, is refused at the close"
  cp "$CW/save/v2.json" "$CG/$CP2.verdict.json"; cp "$CW/save/carry.tsv" "$CG/$CP2.carry.tsv"; c_seal "$CG/$CP2.carry.tsv" gate-adjudication-carry
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  if [ "$CVRC" -eq 0 ] && cvhas "PASS"; then ok "CARRY-refuse-close-allow: with the verdict, the arms record and the carry record restored the close passes again, so each close refusal above came from its own edit"
  else bad "CARRY-refuse-close-allow: the restored carried verdict did not pass (rc=$CVRC): $CVO"; fi
  # the plan re-run: an unedited record is re-printed (CARRY-RECORDED beside the carry lines); an edited one is refused.
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "CARRY 1 $CP1" && cvhas "ADJUDICATE 20 CARRY-RECORDED"; then ok "CARRY-replan: a re-run of --carry-plan re-prints the recorded plan (CARRY 1 $CP1, ADJUDICATE 20 CARRY-RECORDED), rc 0"
  else bad "CARRY-replan: a re-run over an unedited carry record did not re-print it (rc=$CVRC): $CVO"; fi
  echo "7	$CP1	0000000000000000000000000000000000000000000000000000000000000000" >> "$CG/$CP2.carry.tsv"
  cv "$CMAP" --carry-plan planning "$CP2"
  cer replan-edited 2 "REFUSED: CARRY-UNATTESTED" "a re-run of --carry-plan over a hand-edited carry record is refused"
  cp "$CW/save/carry.tsv" "$CG/$CP2.carry.tsv"
  # --- --subjects: the three nonce refusals, an unreadable subject (a dangling link) beside its twin without the link.
  cv "$CMAP" --subjects implementation "implementation-$(cts -2600 %Y%m%dT%H%M%SZ)"
  cer subjects-implementation 2 "SUBJECTS-IMPLEMENTATION" "--subjects on an implementation gate is refused"
  cv "$CMAP" --subjects planning "story-$(cts -2700 %Y%m%dT%H%M%SZ)"
  cer subjects-nonce 2 "SUBJECTS-NONCE" "--subjects with another gate type's nonce is refused"
  CSN="planning-$(cts -2800 %Y%m%dT%H%M%SZ)"
  cv "$CMAP" --subjects planning "$CSN"
  cer subjects-no-arms 2 "SUBJECTS-NO-ARMS" "--subjects for a pass with no arms record is refused"
  c_arms "$CSN"; ln -s "$CW/fxsubj/s1/does-not-exist" "$CW/fxsubj/s1/dangling"
  cv "$CMAP" --subjects planning "$CSN"
  cer subjects-unreadable 2 "CARRY-UNREADABLE: subject fxsubj/s1/dangling" "a subject that cannot be read (a dangling link under a read root) is refused"
  rm -f "$CW/fxsubj/s1/dangling"
  # The program finds no bash to start the derivation validator with: a python3 first on PATH hands the real interpreter a
  # PATH of one empty directory, so the shell half keeps its tools. ALLOW twin: the same --subjects with the normal PATH, next.
  python3 - "$CW/nobash" <<'PY' || { echo "FIXTURE ERROR: python3 shim" >&2; exit 2; }
import os, sys
d = sys.argv[1]
os.makedirs(os.path.join(d, "empty"))
with open(os.path.join(d, "python3"), "w") as fh:
    fh.write('#!/bin/bash\nPATH="%s/empty" exec "%s" "$@"\n' % (d, sys.executable))
os.chmod(os.path.join(d, "python3"), 0o755)
PY
  PATH="$CW/nobash:$PATH" cv "$CMAP" --subjects planning "$CSN"
  if [ "$CVRC" -eq 2 ] && cvhas "REFUSED: DERIVATION-START: validate-artifact-derivations.sh could not be started over" && [ ! -e "$CG/$CSN.subjects.tsv" ]; then
    ok "CARRY-refuse-derivation-start: --subjects that cannot start validate-artifact-derivations.sh is refused (rc 2, DERIVATION-START), no subjects record written"
  else bad "CARRY-refuse-derivation-start: --subjects with no bash to start did not read DERIVATION-START (rc=$CVRC): $CVO"; fi
  # The link is now at two names carry_exclude holds, one by a glob (`.tmp.*`) and one by a directory (`.run/**`): listed
  # under the root and no file on disk, as a run-state file deleted while the pass reads the tree is. Each is excluded by
  # its path, so the pass writes its record without them; the refusal names the one that was not.
  mkdir "$CW/fxsubj/s1/.run" && ln -s "$CW/fxsubj/s1/does-not-exist" "$CW/fxsubj/s1/.run/x" \
    && ln -s "$CW/fxsubj/s1/does-not-exist" "$CW/fxsubj/s1/.tmp.7" || { echo "FIXTURE ERROR: excluded links" >&2; exit 2; }
  cv "$CMAP" --subjects planning "$CSN"
  if [ "$CVRC" -eq 0 ] && cvhas "SUBJECTS ($CG/$CSN.subjects.tsv" && grep -q '^@	fxsubj/s1/a\.md	' "$CG/$CSN.subjects.tsv" && ! grep -qF '.tmp.7' "$CG/$CSN.subjects.tsv" \
     && ! grep -qF '.run/x' "$CG/$CSN.subjects.tsv"; then
    ok "CARRY-subjects-unreadable-allow: the same pass with a dangling link at a name a carry_exclude glob holds and one under a carry_exclude \`/**\` directory writes its subjects record (rc 0), the subject a row and neither link one"
  else bad "CARRY-subjects-unreadable-allow: a dangling link at an excluded name refused the pass or is a row (rc=$CVRC): $CVO"; fi
  rm -f "$CW/fxsubj/s1/.tmp.7" "$CW/fxsubj/s1/.run/x"
  # --- a template the read refuses: carry_exclude with a mid-path `**` or a `..`, and a read root with a `..`.
  awk '/^carry_exclude:/ { print "carry_exclude: [fxsubj/s{sprint}/**/run-log.md]"; next } { print }' "$CMAP" > "$CMW/map-glob.yaml"
  awk '/^carry_exclude:/ { print "carry_exclude: [../x/run-log.md]"; next } { print }' "$CMAP" > "$CMW/map-dots.yaml"
  CSN2="planning-$(cts -2900 %Y%m%dT%H%M%SZ)"; c_arms "$CSN2"
  cv "$CMW/map-glob.yaml" --subjects planning "$CSN2"
  cer template-glob 2 "CARRY-BAD-TEMPLATE: subject template 'fxsubj/s{sprint}/**/run-log.md' uses \`**\`" "a carry_exclude with a mid-path \`**\` is refused by --subjects"
  cv "$CMW/map-dots.yaml" --subjects planning "$CSN2"
  cer template-dots 2 "CARRY-BAD-TEMPLATE: subject template '../x/run-log.md' must be project-root-relative" "a carry_exclude with a '..' is refused by --subjects"
  mkdir -p "$CMW/extensions" && printf '{"planning": ["../x/**"]}\n' > "$CMW/extensions/gate-read-roots.json"
  cv "$CMAP" --read-roots planning --sprint 1
  cer roots-dots 2 "CARRY-BAD-TEMPLATE: subject template '../x/**' must be project-root-relative" "a read root with a '..' is refused by --read-roots"
  # --- a malformed roots override: named and read as no roots where the mode only plans, refused where it judges.
  printf '{"planning": []}\n' > "$CMW/extensions/gate-read-roots.json"
  cv "$CMAP" --read-roots planning --sprint 1
  if [ "$CVRC" -eq 0 ] && cvhas "NOTE: READ-ROOTS-EXTENSION:" && cvhas "NONE: planning declares no read_roots"; then ok "CARRY-roots-ext-soft: --read-roots over a malformed override names READ-ROOTS-EXTENSION and reads as no roots (rc 0, NONE)"
  else bad "CARRY-roots-ext-soft: a malformed override did not degrade to no roots with a NOTE (rc=$CVRC): $CVO"; fi
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer roots-ext 1 "READ-ROOTS-EXTENSION:" "a malformed roots override is refused at the close of a carried verdict" "NOTE: READ-ROOTS"
  printf '{"planning": ["fxsubj/**/s1"]}\n' > "$CMW/extensions/gate-read-roots.json"
  cv "$CMAP" planning "$CG/$CP2.verdict.json"
  cer roots-glob 1 "READ-ROOTS-GLOB: root 'fxsubj/**/s1' for planning" "a read root with a mid-path \`**\` is refused at the close of a carried verdict" "NOTE: READ-ROOTS"
  rm -f "$CMW/extensions/gate-read-roots.json"
fi

# DENY: a plan that would carry every escalated check degrades to carrying nothing. Check 3 is never carryable, so CMAP_ALL takes it (and
# the two that cannot carry here) out of the planning escalated set, and a second world is built under that map -- the
# map is a hashed input, so the prior has to be judged under it. Its ALLOW twin is CARRY-allow above, where the escalated
# set holds checks that cannot carry and the same plan writes a record.
# Each world takes fresh nonces: c_prior stamps its dispatch at now+600 s and the plan reads it only within 900 s of
# the prior nonce, so a nonce taken when an earlier world started would make the window depend on how long it ran.
CP1="planning-$(cts -120 %Y%m%dT%H%M%SZ)"; CP2="planning-$(cts -60 %Y%m%dT%H%M%SZ)"
c_setw
c_prior "$CMAP_ALL" - - " (all-carryable world)"
if [ "$CARRY_OK" -eq 1 ]; then
  c_arms "$CP2"
  # ALLOW/DENY twins on the roots: a map with no roots block carries nothing and --read-roots says NONE; the same map with
  # an override file beside it prints the override (the roots come from the override file or the map, never from the core).
  cv "$CMAP_NONE" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "NOTE: CARRY-NO-ROOTS" && cvhas "CARRY none" && [ ! -e "$CG/$CP2.carry.tsv" ]; then ok "CARRY-no-roots: a map with no read_roots carries nothing (NOTE: CARRY-NO-ROOTS, CARRY none, rc 0) and writes no carry record"
  else bad "CARRY-no-roots: a map with no read_roots did not read CARRY-NO-ROOTS with CARRY none (rc=$CVRC): $CVO"; fi
  cv "$CMAP_NONE" --read-roots planning --sprint 1
  if [ "$CVRC" -eq 0 ] && [ "${CVO%%:*}" = "NONE" ]; then ok "CARRY-no-roots-print: --read-roots planning over a map with no roots prints NONE, rc 0"
  else bad "CARRY-no-roots-print: --read-roots over a map with no roots did not print NONE (rc=$CVRC): $CVO"; fi
  mkdir -p "$CMW/none/extensions" && printf '{"planning": ["fxout/**"]}\n' > "$CMW/none/extensions/gate-read-roots.json"
  cv "$CMAP_NONE" --read-roots planning --sprint 1
  if [ "$CVRC" -eq 0 ] && [ "$CVO" = "fxout/**" ]; then ok "CARRY-override-roots: the override file beside the same roots-less map supplies planning's roots (fxout/**)"
  else bad "CARRY-override-roots: the override file did not supply the roots (rc=$CVRC): $CVO"; fi
  rm -f "$CMW/none/extensions/gate-read-roots.json"
  cv "$CMAP_ALL" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "CARRY-ALL" && cvhas "CARRY none" && [ ! -e "$CG/$CP2.carry.tsv" ]; then
    ok "CARRY-all: a plan that would carry every escalated check degrades (CARRY-ALL noted, CARRY none, rc 0) and writes no carry record"
  else bad "CARRY-all: carrying every escalated check did not degrade to CARRY none (rc=$CVRC): $CVO"; fi
  # The same state forged: a record naming every escalated check, refused by the merge and by the close of a verdict that carries them all.
  CALL="$(printf '%s\n' "$CE" | awk -v t="$(printf '\t')" -v o="$CP1" '{ print $0 t o t "0000000000000000000000000000000000000000000000000000000000000000" }')"
  printf '%s\n' "$CALL" > "$CG/$CP2.carry.tsv"; c_seal "$CG/$CP2.carry.tsv" gate-adjudication-carry
  cv "$CMAP_ALL" --merge planning "$CG/$CP2.verdict.json" "$CG/$CP1.part-1of1.jsonl"
  cer merge-all 2 "--merge: CARRY-ALL: the carry record covers every escalated check" "a carry record naming every escalated check is refused at the merge"
  # The same record at the shard slice. ALLOW twin: CARRY-shard.
  cv "$CMAP_ALL" --expected planning --shard 1/1 --nonce "$CP2"
  cer shard-all 2 "REFUSED: CARRY-ALL: the carry record leaves nothing to adjudicate" "a carry record naming every escalated check is refused by --expected --shard --nonce"
  python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); d["gate_nonce"]=sys.argv[2]; d["carried"]={c:sys.argv[3] for c in sys.argv[5:]}; json.dump(d,open(sys.argv[4],"w"),indent=2)' "$CG/$CP1.verdict.json" "$CP2" "$CP1" "$CG/$CP2.verdict.json" $CE
  cv "$CMAP_ALL" planning "$CG/$CP2.verdict.json"
  cer close-all 1 "CARRY-ALL: every check of this pass is carried; nothing was adjudicated" "a verdict whose carry record covers every escalated check is refused at the close"
fi

# DENY: an empty subject is never carried. A third world whose planning root holds only the excluded run-log, so the
# prior pass's own records hash check 1 as EMPTY and the current hash agrees with them: CARRY-EMPTY-SUBJECT is the
# only refusal left (an empty subject in a world whose prior was not empty reads CARRY-SUBJECT-MOVED instead). Its
# ALLOW twin is CARRY-allow above, the same plan over a subject that holds a file.
CP1="planning-$(cts -120 %Y%m%dT%H%M%SZ)"; CP2="planning-$(cts -60 %Y%m%dT%H%M%SZ)"
c_setw
rm -f "$CSUB"
c_prior "$CMAP" - - " (empty-subject world)"
if [ "$CARRY_OK" -eq 1 ]; then
  c_arms "$CP2"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && grep -qxF "1	*	EMPTY" "$CG/$CP1.subjects.tsv" && grep -qxF "1	*	EMPTY" "$CG/$CP1.merge-subjects.tsv" \
     && cvhas "ADJUDICATE 1 CARRY-EMPTY-SUBJECT" && cvhas "ADJUDICATE 29 CARRY-EMPTY-SUBJECT" && ! cvhas "CARRY 1 " && [ ! -e "$CG/$CP2.carry.tsv" ]; then
    ok "CARRY-empty-subject: with the prior's subjects and merge records both reading check 1 as EMPTY, the plan reads ADJUDICATE 1 and 29 CARRY-EMPTY-SUBJECT, none carried, no record written"
  else bad "CARRY-empty-subject: an empty subject over an empty prior did not read CARRY-EMPTY-SUBJECT (rc=$CVRC): $CVO"; fi
  # DENY twin of CARRY-world (empty-subject world) (BL-1330): the same merge from the copy whose
  # validate-artifact-derivations.sh --list exits 3 cannot derive its merge-subjects record, so it is refused before the
  # verdict is written: no MERGED, no verdict, no record. run-log.md is the .md under the root that --list is asked about.
  CPM="planning-$(cts -90 %Y%m%dT%H%M%SZ)"
  c_arms "$CPM"; c_part "$CPM" - - $CE
  cvf "$CXL" "$CMAP" --merge planning "$CG/$CPM.verdict.json" "$CG/$CPM.part-1of1.jsonl"
  if [ "$CVRC" -eq 2 ] && cvhas "REFUSED: --merge: MERGE-SUBJECTS-UNWRITTEN" && cvhas "CARRY-DERIVATION-LIST: validate-artifact-derivations.sh --list exited 3" \
     && ! cvhas "MERGED (" && [ ! -e "$CG/$CPM.verdict.json" ] && [ ! -e "$CG/$CPM.merge-subjects.tsv" ]; then
    ok "CARRY-merge-no-record: a merge whose merge-subjects record cannot be derived is refused (rc 2, MERGE-SUBJECTS-UNWRITTEN naming CARRY-DERIVATION-LIST), no MERGED, no verdict"
  else bad "CARRY-merge-no-record: a merge with no derivable merge-subjects record was not refused before its verdict (rc=$CVRC): $CVO"; fi
fi

# WALK world (BL-1365): what a `derived` command's operands add to the subject. The project root holds a stray file, `save/`,
# `t/`, and `.git/` and `node_modules/` trees, none under a read root. Two states, each read once: the prior pass, whose
# subject's one command is `grep -c . fxout/b.md` (`.` is the pattern, and also the root's own name), and a later --subjects
# over a subject that names every other operand shape, each arm reading rows no other operand of that state can write.
CP1="planning-$(cts -120 %Y%m%dT%H%M%SZ)"; CP2="planning-$(cts -60 %Y%m%dT%H%M%SZ)"; CP3="planning-$(cts -30 %Y%m%dT%H%M%SZ)"
c_setw
mkdir -p "$CW/.git" "$CW/node_modules/pkg" "$CW/fxdir/sub" "$CW/fxdir/.git" "$CW/fxdir/sub/node_modules" "$CW/fxsubj/s1/node_modules/dep" \
  && ln -s "$CW" "$CW/selflink" && mkdir -p "$CW/Fxcase" "$CW/FXCASE" "$CW/fxcase" "$CW/NODE_MODULES/pkg" "$CW/Fxroot" "$CW/fxroot" "$CW/Fxglob" "$CW/fxglob" || { echo "FIXTURE ERROR: walk world" >&2; exit 2; }
for f in stray.txt save/s.txt .git/g.txt node_modules/pkg/named.js node_modules/pkg/other.js fxdir/sub/plain.txt fxdir/.git/g.txt \
         fxdir/sub/node_modules/m.js fxsubj/s1/node_modules/dep/d.md fxsubj/s1/keep.md Fxcase/b.md FXCASE/b.md fxcase/b.md NODE_MODULES/pkg/other.js \
         Fxroot/r.md fxroot/r.md Fxroot/run-log.md fxroot/run-log.md Fxglob/g.md fxglob/g.md; do echo "$f" > "$CW/$f"; done
printf 'alpha\n```derived\n$ grep -c . fxout/b.md\n1\n```\n' > "$CSUB"
c_rows() { awk -F'\t' '$2 != "*" { print $2 }' "$1" 2>/dev/null; } # c_rows <record> -> the path of every file row, under any row key
c_has() { local r="$1" f; shift; for f in "$@"; do grep -qxF -- "$f" <<<"$r" || return 1; done; }     # every path is a row
c_hasnt() { local r="$1" f; shift; for f in "$@"; do ! grep -qxF -- "$f" <<<"$r" || return 1; done; } # no path is a row
c_prior "$CMAP" - - " (walk world)"
# One file row a file, whatever the number of declared checks: no path twice, and one combined row for each of the four.
CDUP="$(c_rows "$CG/$CP1.merge-subjects.tsv" | awk 'n[$0]++ == 1' | grep -c .)" || CDUP=0
CAT="$(awk -F'\t' '$1 == "@" && $2 != "*"' "$CG/$CP1.merge-subjects.tsv" 2>/dev/null | grep -c .)" || CAT=0
CSTAR="$(awk -F'\t' '$2 == "*" { print $1 " " $3 }' "$CG/$CP1.merge-subjects.tsv" 2>/dev/null)"
if [ "$CDUP" -eq 0 ] && [ "$CAT" -ge 2 ] && [ "$(cut -d' ' -f1 <<<"$CSTAR" | tr '\n' ' ')" = "1 20 27 29 " ] && [ "$(cut -d' ' -f2 <<<"$CSTAR" | sort -u | grep -c .)" -eq 1 ]; then
  ok "CARRY-once: with four declared checks the merge record holds each file once, under \`@\` ($CAT rows), and one combined row for each of 1 20 27 29, all four equal"
else bad "CARRY-once: the merge record repeats a file or lost a combined row ($CDUP paths twice, $CAT rows under @): $CSTAR"; fi
CR1="$(c_rows "$CG/$CP1.subjects.tsv")"; CR2="$(c_rows "$CG/$CP1.merge-subjects.tsv")"
if c_has "$CR1" fxsubj/s1/a.md fxout/b.md && c_has "$CR2" fxsubj/s1/a.md fxout/b.md && [ "$CR1" = "$CR2" ] \
   && c_hasnt "$CR1" stray.txt save/s.txt t/subagents/agent-a0123456789abcdef.meta.json .git/g.txt node_modules/pkg/other.js; then
  ok "CARRY-walk-dot: a subject whose command is \`grep -c . fxout/b.md\` records itself and fxout/b.md in both the subjects and the merge-subjects record, and no stray, save/, t/, .git/ or node_modules/ file"
else bad "CARRY-walk-dot: the \`.\` token did not leave exactly the named operand ($(grep -c . <<<"$CR1") and $(grep -c . <<<"$CR2") rows): $(head -12 <<<"$CR1" | tr '\n' ' ')"; fi
if [ "$CARRY_OK" -eq 1 ]; then
  c_arms "$CP2"; echo changed >> "$CW/stray.txt"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "CARRY 1 $CP1" && [ -s "$CG/$CP2.carry.tsv" ] && grep -qx changed "$CW/stray.txt"; then
    ok "CARRY-walk-carries: with a file outside every root edited since, a subject carrying \`grep -c . fxout/b.md\` still carries (CARRY 1 $CP1)"
  else bad "CARRY-walk-carries: an unrelated edit refused the carry of a subject whose command holds a \`.\` token (rc=$CVRC): $CVO"; fi
  # The record of an engine that writes the file rows once per check, sealed as its own: both of the prior's records are
  # rewritten to that shape. It plans what its twin above planned; CARRY-walk-moved below reads it too, and refuses.
  CTWIN="$CVO"; rm -f "$CG/$CP2.carry.tsv"
  for f in subjects merge-subjects; do
    cp "$CG/$CP1.$f.tsv" "$CW/save/new.tsv"
    awk -F'\t' -v OFS='\t' '$1 == "@" { n++; p[n] = $2; h[n] = $3; next } { c[++m] = $1; s[m] = $0 }
      END { for (j = 1; j <= m; j++) for (i = 1; i <= n; i++) print c[j], p[i], h[i]; for (j = 1; j <= m; j++) print s[j] }' "$CW/save/new.tsv" > "$CG/$CP1.$f.tsv"
    c_seal "$CG/$CP1.$f.tsv" "gate-adjudication-$f"
  done
  COLD="$(grep -c '^1	fxout/b\.md	' "$CG/$CP1.subjects.tsv")" || COLD=0
  CNEWK="$(grep -c '^@' "$CG/$CP1.subjects.tsv" "$CG/$CP1.merge-subjects.tsv" | awk -F: '{ n += $NF } END { print n + 0 }')"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$COLD" -eq 1 ] && [ "$CNEWK" -eq 0 ] && [ "$CVRC" -eq 0 ] && cvhas "CARRY 1 $CP1" && [ "$CVO" = "$CTWIN" ] && [ -s "$CG/$CP2.carry.tsv" ]; then
    ok "CARRY-old-shape: the prior's two records with their file rows under each check id and no \`@\` row plan exactly as the new-shape twin did (CARRY 1 $CP1), the record written"
  else bad "CARRY-old-shape: an old-shape prior record did not plan as its new-shape twin (check-1 rows $COLD, @ rows $CNEWK, rc=$CVRC): $CVO"; fi
  rm -f "$CG/$CP2.carry.tsv"
  # VANISH (BL-1365): a file deleted between two reads of one pass. --list is asked through a copy of the subject's directory whose
  # validate-artifact-derivations.sh deletes a subject and then runs the real one, so the file is always listed and always gone.
  CXV="$(c_copy -)" && mv "$CXV/validate-artifact-derivations.sh" "$CXV/real-derivations.sh" || { echo "FIXTURE ERROR: vanish copy" >&2; exit 2; }
  printf '#!/usr/bin/env bash\nrm -f "$AI_DLC_PROJECT_ROOT/fxsubj/s1/gone.md"\nexec bash "%s" "$@"\n' "$CXV/real-derivations.sh" > "$CXV/validate-artifact-derivations.sh"
  echo temp > "$CW/fxsubj/s1/gone.md"
  cvf "$CXV" "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && [ ! -e "$CW/fxsubj/s1/gone.md" ] && cvhas "CARRY 1 $CP1" && [ -s "$CG/$CP2.carry.tsv" ]; then
    ok "CARRY-vanish-plan: a .md deleted while the plan asks --list does not fail the plan's own run of the derivations -- the unchanged subject carries (CARRY 1 $CP1)"
  else bad "CARRY-vanish-plan: a vanished .md stopped the carry of an unchanged subject (rc=$CVRC): $CVO"; fi
  rm -f "$CG/$CP2.carry.tsv"; echo beta >> "$CSUB"
  cv "$CMAP" --carry-plan planning "$CP2"
  if [ "$CVRC" -eq 0 ] && cvhas "ADJUDICATE 1 CARRY-SUBJECT-MOVED" && ! cvhas "CARRY 1 "; then
    ok "CARRY-walk-moved: the same plan over the old-shape records with the subject itself edited reads ADJUDICATE 1 CARRY-SUBJECT-MOVED, none carried"
  else bad "CARRY-walk-moved: an edited subject did not read CARRY-SUBJECT-MOVED (rc=$CVRC): $CVO"; fi
fi
printf '```derived\n$ grep -c '"''"' fxout/b.md\n1\n$ ls selflink\nx\n$ ls fxdir\nsub\n$ ls node_modules\npkg\n$ cat node_modules/pkg/named.js\nx\n$ grep -c x Fxcase/b.md fxcase/B.MD FXCASE fxcase\n1\n$ ls NODE_MODULES\npkg\n$ cat Fxroot/r.md Fxglob/g.md\nx\n```\n' > "$CSUB"
# The case arms' map adds two read roots and an exclude, each in another case than the directory first made.
CMAP_CASE="$CMW/map-case.yaml"
awk '/^  planning: / { print "  planning: [fxsubj/s{sprint}/**, fxroot/**, fxglob/*.md]"; next } /^carry_exclude: / { sub(/\]$/, ", fxroot/run-log.md]") } { print }' "$CMAP" > "$CMAP_CASE"
c_arms "$CP3"
cv "$CMAP_CASE" --subjects planning "$CP3"
CR1="$(c_rows "$CG/$CP3.subjects.tsv")"
if [ "$CVRC" -eq 0 ] && c_has "$CR1" fxsubj/s1/a.md fxout/b.md && c_hasnt "$CR1" stray.txt save/s.txt t/subagents/agent-a0123456789abcdef.meta.json .git/g.txt; then
  ok "CARRY-walk-empty: the empty pattern of \`grep -c '' fxout/b.md\` is no operand -- fxout/b.md is a row, no stray, save/, t/ or .git/ file is"
else bad "CARRY-walk-empty: the empty token walked the project root, or the named file is no row (rc=$CVRC): $(head -12 <<<"$CR1" | tr '\n' ' ')"; fi
if c_has "$CR1" fxout/b.md && c_hasnt "$CR1" selflink/stray.txt selflink/save/s.txt; then
  ok "CARRY-walk-link: a link to the project root is no operand -- none of the root's files is a row under selflink/"
else bad "CARRY-walk-link: \`ls selflink\` walked the project root through the link: $(head -12 <<<"$CR1" | tr '\n' ' ')"; fi
if c_has "$CR1" fxdir/sub/plain.txt && c_hasnt "$CR1" fxdir/.git/g.txt fxdir/sub/node_modules/m.js; then
  ok "CARRY-walk-prune: \`ls fxdir\` records the directory's plain file and nothing under its .git/ or its nested node_modules/"
else bad "CARRY-walk-prune: the walk of an operand directory lost its plain file or entered .git/ or node_modules/: $(head -12 <<<"$CR1" | tr '\n' ' ')"; fi
if c_has "$CR1" node_modules/pkg/named.js && c_hasnt "$CR1" node_modules/pkg/other.js; then
  ok "CARRY-walk-named: a file a command names inside node_modules/ is a row, and \`ls node_modules\` adds none of its siblings"
else bad "CARRY-walk-named: the named file is no row, or \`ls node_modules\` was walked: $(head -12 <<<"$CR1" | tr '\n' ' ')"; fi
if c_has "$CR1" fxsubj/s1/keep.md && c_hasnt "$CR1" fxsubj/s1/node_modules/dep/d.md; then
  ok "CARRY-walk-root: a \`/**\` read root records its files and none under a node_modules/ inside it"
else bad "CARRY-walk-root: the read root lost its own file or entered node_modules/: $(head -12 <<<"$CR1" | tr '\n' ' ')"; fi
# CASE: what the disk does with a name spelled in another case decides which half is asserted; each half asserts counts. The
# world makes every spelling: on a disk that ignores case they are one directory under the first one's name, else two or three.
c_ci() { awk -v p="$1" 'index(tolower($0), p) == 1' <<<"$CR1" | sort | tr '\n' ' '; } # c_ci <lower-case prefix> -> the rows under it in any case
: > "$CW/CaseProbe"
if [ -e "$CW/caseprobe" ]; then
  CDISK="ignores case"; CW1="Fxcase/b.md "; CW2="node_modules/pkg/named.js "; CW3="Fxroot/r.md "; CW4="Fxglob/g.md "
else
  CDISK="keeps case"; CW1="FXCASE/b.md Fxcase/b.md fxcase/b.md "; CW2="NODE_MODULES/pkg/other.js node_modules/pkg/named.js "
  CW3="Fxroot/r.md fxroot/r.md "; CW4="Fxglob/g.md fxglob/g.md "
fi
c_case() { # c_case <label> <prefix> <wanted rows> <why>
  local got; got="$(LC_ALL=C; export LC_ALL; c_ci "$2")"
  if [ "$CVRC" -eq 0 ] && [ "$got" = "$3" ]; then ok "CARRY-case-$1: on a disk that $CDISK, $4: $(wc -w <<<"$got" | tr -d ' ') row(s), $got"
  else bad "CARRY-case-$1: on a disk that $CDISK, $4 recorded [$got], not [$3] (rc=$CVRC)"; fi
}
c_case word fxcase/ "$CW1" "\`grep -c x Fxcase/b.md fxcase/B.MD FXCASE fxcase\` records one row for each file the disk holds"
c_case prune node_modules/ "$CW2" "\`ls NODE_MODULES\` is pruned where it is node_modules/ and walked where it is another directory"
c_case root fxroot/ "$CW3" "the read root \`fxroot/**\` beside a command naming Fxroot/r.md, with the exclude \`fxroot/run-log.md\`"
c_case glob fxglob/ "$CW4" "the read root \`fxglob/*.md\` beside a command naming Fxglob/g.md"

# VANISH: the copy is the one the walk world's plan ran from.
if [ "$CARRY_OK" -eq 1 ]; then
  printf '```derived\n$ cat fxout/b.md\noutside\n```\n' > "$CSUB"
  CPV="planning-$(cts -20 %Y%m%dT%H%M%SZ)"; c_arms "$CPV"; echo temp > "$CW/fxsubj/s1/gone.md"
  cvf "$CXV" "$CMAP" --subjects planning "$CPV"
  CR1="$(c_rows "$CG/$CPV.subjects.tsv")"
  if [ "$CVRC" -eq 0 ] && [ ! -e "$CW/fxsubj/s1/gone.md" ] && c_has "$CR1" fxsubj/s1/a.md fxout/b.md && c_hasnt "$CR1" fxsubj/s1/gone.md; then
    ok "CARRY-vanish-list: a .md deleted between the listing and --list does not refuse the pass -- its record (rc 0) holds the subject and the file the subject's command names, not the deleted one"
  else bad "CARRY-vanish-list: a vanished .md refused the pass or lost another file's operands (rc=$CVRC): $CVO"; fi
fi
# The rest asks the module's own functions in one process: `_sha_file` and `run_derivations` are wrapped to delete the named
# files just before the real one runs, which puts the deletion between the listing and the read every time.
CVAN="$(PYTHONDONTWRITEBYTECODE=1 python3 - "$(dirname "$VALIDATOR")" "$CW/vanish" 2>&1 <<'PY'
import os, sys, unicodedata
sys.path.insert(0, sys.argv[1])
import gate_adjudication as G
base = os.path.realpath(os.path.dirname(sys.argv[2])) + "/vanish"
G.READ_ROOTS = {"planning": ["fx/**"]}
real_sha, real_run = G._sha_file, G.run_derivations
class Refused(Exception): pass
def fail(m): raise Refused(m.split(":")[0])
def world(name, files):
    root = os.path.join(base, name)
    for f in files + ["spec/schema", "spec/map"]:
        os.makedirs(os.path.dirname(os.path.join(root, f)), exist_ok=True)
        with open(os.path.join(root, f), "w") as fh: fh.write(f)
    return root
def say(label, fn):
    try: print(label, fn())
    except Refused as e: print(label, "REFUSED", e)
def subjects(root, gone=()):
    def sha(p):
        for g in gone:
            if os.path.lexists(os.path.join(root, g)): os.unlink(os.path.join(root, g))
        return real_sha(p)
    G._sha_file = sha
    rows, comb = G._check_subjects(root, "planning", "1", "1", root + "/spec/schema", root + "/spec/map", {}, fail)
    return " ".join([p for p, _ in rows] + ["EMPTY" if comb == "EMPTY" else "HASH"])
say("hash-gone", lambda: subjects(world("a", ["fx/a", "fx/b"]), ["fx/b"]))
say("hash-all-gone", lambda: subjects(world("b", ["fx/a", "fx/b"]), ["fx/a", "fx/b"]))
say("hash-spec-gone", lambda: subjects(world("c", ["fx/a"]), ["spec/schema"]))
r = world("d", ["fx/a"]); os.symlink("nowhere", r + "/fx/dangling")
say("hash-dangling", lambda: subjects(r))
r = world("e", ["fx/a", "fx/shut/b"]); os.chmod(r + "/fx/shut", 0o444)
say("hash-shut-dir", lambda: subjects(r)); os.chmod(r + "/fx/shut", 0o755)
def listed(root, md, gone=(), rc=None):
    asks = []
    def run(rt, sc, lead, paths, f):
        asks.append(len(paths))
        for g in gone:
            if os.path.lexists(os.path.join(root, g)): os.unlink(os.path.join(root, g))
        return (rc, "") if rc is not None else real_run(rt, sc, lead, paths, f)
    G.run_derivations = run
    try: return "asks %s ops %d" % (asks, len(G._derived_operands(root, set(md), fail)))
    except Refused as e: return "asks %s REFUSED %s" % (asks, e)
r = world("f", ["fx/a.md"]); os.symlink("nowhere", r + "/fx/link.md")
say("list-dangling", lambda: listed(r, ["fx/a.md", "fx/link.md"]))
say("list-other-cause", lambda: listed(world("g", ["fx/a.md", "fx/b.md"]), ["fx/a.md", "fx/b.md"], ["fx/b.md"], 3))
say("list-all-gone", lambda: listed(world("h", ["fx/a.md"]), ["fx/a.md"], ["fx/a.md"]))
r = world("i", ["fx/in/a"]); os.chmod(r + "/fx", 0o311)
say("spell-unlistable", lambda: G.disk_spelling(r, "fx/in/a")); os.chmod(r + "/fx", 0o755)
nfc = unicodedata.normalize("NFC", "fx/\u00e9"); world("j", [unicodedata.normalize("NFD", nfc)])
say("spell-nfc", lambda: G.disk_spelling(base + "/j", nfc) == nfc)
PY
)"
cvan() { # cvan <label> <wanted line> <why>
  if grep -qxF -- "$1 $2" <<<"$CVAN"; then ok "CARRY-vanish-$1: $3 ($2)"
  else bad "CARRY-vanish-$1: $3 did not read [$2]: $CVAN"; fi
}
cvan hash-gone "fx/a spec/map spec/schema HASH" "a listed file deleted before its hash is no row, and the rest are hashed"
cvan hash-all-gone "EMPTY" "a pass whose every listed file is deleted before its hash has an empty subject, the spec inputs notwithstanding"
cvan hash-spec-gone "REFUSED CARRY-UNREADABLE" "a spec input deleted before its hash still refuses"
cvan hash-dangling "REFUSED CARRY-UNREADABLE" "a dangling link under a root still refuses"
cvan hash-shut-dir "REFUSED CARRY-UNREADABLE" "a file under a directory that lists it and denies the read still refuses"
cvan list-dangling "asks [2] REFUSED CARRY-DERIVATION-LIST" "a dangling .md link fails --list, is not vanished and is not asked again"
cvan list-other-cause "asks [2, 1] REFUSED CARRY-DERIVATION-LIST" "a --list that fails with nothing left to drop refuses after one more ask"
cvan list-all-gone "asks [1, 0] ops 0" "a set whose every .md vanished has no operands"
cvan spell-unlistable "fx/in/a" "a path through a directory that opens and cannot be listed keeps its spelling"
cvan spell-nfc "True" "a name the disk may match by another rule than case keeps its spelling"

# ARGV world (BL-1330): the planning root holds more .md paths than one argv can carry (1600 paths of ~770 bytes, over
# the 1 MiB ARG_MAX by bytes alone, so the overflow does not depend on the environment's size). --subjects and --merge
# ask validate-artifact-derivations.sh --list over them; one start over the whole list is E2BIG. The file that sorts
# LAST carries a `derived` block naming fxout/b.md and the file that sorts FIRST one naming fxout/c.md, both outside
# every root, so their rows in both records can only come from the first and final chunks' --list outputs, unioned.
CP1="planning-$(cts -120 %Y%m%dT%H%M%SZ)"
c_setw
python3 - "$CW/fxsubj/s1" <<'PY' || { echo "FIXTURE ERROR: argv world" >&2; exit 2; }
import os, sys
base = sys.argv[1]
d = os.path.join(base, "d" * 200, "e" * 200, "f" * 200)
os.makedirs(d)
for i in range(1600):
    with open(os.path.join(d, "%04d-" % i + "g" * 140 + ".md"), "w") as fh:
        fh.write("n%d\n" % i)
with open(os.path.join(base, "zz-last.md"), "w") as fh:
    fh.write("```derived\n$ cat fxout/b.md\noutside\n```\n")
with open(os.path.join(base, "0first.md"), "w") as fh:
    fh.write("```derived\n$ cat fxout/c.md\nfirst\n```\n")
with open(os.path.join(base, "..", "..", "fxout", "c.md"), "w") as fh:
    fh.write("first\n")
PY
c_prior "$CMAP" - - " (argv world)"
CAN="$(awk -F'\t' '$2 ~ /^fxsubj\/s1\/d/' "$CG/$CP1.merge-subjects.tsv" 2>/dev/null | wc -l | tr -d ' ')"
if [ "$CARRY_OK" -eq 1 ] && [ "$CAN" -eq 1600 ] && grep -q "^@	fxout/b\.md	" "$CG/$CP1.subjects.tsv" \
   && grep -q "^@	fxout/b\.md	" "$CG/$CP1.merge-subjects.tsv" && grep -q "^@	fxout/c\.md	" "$CG/$CP1.subjects.tsv" \
   && grep -q "^@	fxout/c\.md	" "$CG/$CP1.merge-subjects.tsv"; then
  ok "CARRY-argv: 1600 subject paths past ARG_MAX -- --subjects and --merge both write their records, the merge record holds each of the 1600 files once, and fxout/c.md and fxout/b.md (named only by the first and last files' derived blocks) are in both"
else bad "CARRY-argv: the over-ARG_MAX world did not record every subject (merge ok $CARRY_OK, $CAN of 1600 rows): $CVO"; fi

# --- TD: a SUPPRESSED entry naming a timed decision. The validator runs from a copy of its directory beside a stub
# timed-decision.sh, so each cell is what the validator does with that program's answer.
TDW="$WORK/td"; mkdir -p "$TDW"; cp "$(dirname "$VALIDATOR")"/* "$TDW/" 2>/dev/null
rm -f "$TDW/timed-decision.sh"; timed_answer "$TDW"
awk '/^\*\*Operator authorization:/ { print "**Timed decision:** DP-401-1"; next } { print } END { print "\n## [note DP-401-1] [lead] - x\n**Status:** DECIDED_AUTONOMOUSLY\n**Veto window:** open \342\200\224 DP-401-1\n**Proceeds at:** '"$(sed -n 's/^\*\*Operator authorization:\*\* \([^ ]*\) .*/\1/p' "$ESC_INFORCE" | head -1)"'" }' "$ESC_INFORCE" > "$WORK/esc/timed.md"
TDH="$(sed -n 's/^## //p' "$ESC_INFORCE" | head -1)"
tdx() { # <what the stub releases>
  AI_DLC_ENFORCEMENT_MAP="$MAP" AI_DLC_VERDICT_SCHEMA="$SCHEMA" AI_DLC_ESCALATIONS="$WORK/esc/timed.md" AI_DLC_GATE_METRICS="$GM_BEFORE" \
    STUB_RELEASES="$1" vga_f "$TDW/validate-gate-adjudication.sh" "$GATE_TYPE" "$VERDICT" --transcript-dir "$TDIR" > "$SOUT" 2>&1
  RC=$?
}
restore; fail_on "$X"
tdx "DP-401-1 --release ENTRY ## $TDH"
if [ "$RC" -eq 0 ] && has "$SUPP_LINE"; then ok "TD1: a decision released for this entry's own header covers the FAIL on '$X' → exit 0"
else bad "TD1: rc=$RC $(cat "$SOUT")"; fi
tdx "DP-401-1 --release ENTRY ## another entry"
if [ "$RC" -eq 1 ] && has "$BLOCK_X" && has "names DP-401-1, which does not release it"; then ok "TD2: the same entry with the decision refused covers nothing → exit 1, the decision named"
else bad "TD2: rc=$RC $(cat "$SOUT")"; fi


echo
report_end gate-adjudication
