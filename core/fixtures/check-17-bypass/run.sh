#!/usr/bin/env bash
. "$(cd "$(dirname "$0")/../lib" && pwd)/preamble.sh" || { echo "FIXTURE BROKEN: cannot source lib/preamble.sh" >&2; exit 2; }
# Drive the check-17-bypass fixture against the REAL validators and assert the
# expected pass/fail matrix. Exit 0 = the forgery floor holds.
#
# This is what H2 item (2) re-drives. It replaces an `echo` that described the
# assertions without making them.
#
#   V1..V4  must FAIL validate-provenance-block.sh   (malformed / absent block), each by the one rule it breaks
#   V5      must PASS validate-provenance-block.sh   (well-formed block)
#           and FAIL validate-retro-evidence.sh      (the cited SHA names no blob), by its SHA check alone
#
# V5 is the whole point. The lightweight script says so itself: "a motivated forger
# can paste a well-formed block without invoking the Skill." V5 IS that forger. If
# V5 fails the lightweight script for some unrelated reason, the heavyweight
# byte-match assertion is never reached and the floor is untested -- so a V5 that
# fails the FIRST script is a fixture bug, not a pass, and this script says so.
#
# Usage: run.sh [--scripts DIR]
#   --scripts DIR  where the validators live (default: autodetect core/scripts
#                  from the distribution, else ./scripts in a consumer)

set -uo pipefail

HERE="$(cd "$(dirname "$0")" && pwd)"
SCRIPTS=""

while [ $# -gt 0 ]; do _args_left=$#
  case "$1" in
    --scripts) SCRIPTS="${2:-}"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac; [ "$#" -lt "$_args_left" ] || { echo "$1 needs a value" >&2; exit 2; }
done

if [ -z "$SCRIPTS" ]; then
  # Consumer validators live at scripts/ai-dlc/ since v0.126.0 — that candidate MUST be
  # present, or the fixture cannot self-locate in an installed tree and misreports the
  # miss as "pass --scripts DIR". scripts/ (bare) stays as a pre-relocation fallback.
  for cand in "$HERE/../../scripts" "$HERE/../../../scripts/ai-dlc" "$HERE/../../../scripts" "$HERE/../../../core/scripts"; do
    [ -f "$cand/validate-provenance-block.sh" ] && { SCRIPTS="$(cd "$cand" && pwd)"; break; }
  done
fi
[ -n "$SCRIPTS" ] && [ -f "$SCRIPTS/validate-provenance-block.sh" ] || {
  echo "FAIL: cannot locate validate-provenance-block.sh (pass --scripts DIR)" >&2
  exit 2
}

PROV="$SCRIPTS/validate-provenance-block.sh"
EVID="$SCRIPTS/validate-retro-evidence.sh"

WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

bash "$HERE/seed.sh" "$WORK" >/dev/null

fails=0
note() { printf '  %-6s %-44s %s\n' "$1" "$2" "$3"; }

# THE TWO VALIDATORS ARE ASKED IN PROCESS (BL-878). validate-h2-attestation.sh --attest runs this file at every consumer's
# H2 and reads exit 0 as PASS, so THIS FIXTURE HAS NO SKIP: a validator with neither its `<p>_main() {` line nor the
# column-0 source guard predates the wrap, and the same cells then run it as a program (FIXTURE BROKEN in the
# distribution, where it cannot be old). Exactly one half is a respelled subject, and that, like a missing library, ends
# the run non-zero by name.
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
_ph="$(wrap_halves "$PROV" pb_main)" || exit 2
_eh=11; [ ! -f "$EVID" ] || _eh="$(wrap_halves "$EVID" vre_main)" || exit 2
DRIVE=inproc
for _h in "$_ph $PROV" "$_eh $EVID"; do
  case "$_h" in
    11\ *) : ;;
    00\ *) DRIVE=program
           ! fx_dist_layout "$HERE" || { echo "FIXTURE BROKEN: ${_h#* } carries no in-process wrap in the distribution" >&2; exit 2; }
           echo "NOTE: ${_h#* } predates the in-process wrap; every cell below runs both validators as programs" ;;
    *) echo "FIXTURE BROKEN: ${_h#* } carries one half of the in-process wrap (entry line, column-0 source guard: ${_h%% *}) -- a respelled subject this fixture cannot drive" >&2
       exit 2 ;;
  esac
done
# shellcheck source=/dev/null
. "$HERE/../lib/inproc.sh" || { echo "FIXTURE BROKEN: cannot source lib/inproc.sh" >&2; exit 2; }
echo "HERMETIC-CONSUMED core/scripts/validate-provenance-block.sh"
[ ! -f "$EVID" ] || echo "HERMETIC-CONSUMED core/scripts/validate-retro-evidence.sh"
# COUNTED ONLY WHERE THIS FIXTURE'S OWN DECLARATIONS APPLY. Validators outside core/scripts/ are a consumer's, or those of
# h2-attest-scripts-dir's synthetic consumer, which runs this file as a child under ITS declarations: there a pass logs
# nothing and a program start carries an empty tag. Every comparison runs either way.
COUNTED=0; case "$SCRIPTS" in */core/scripts) COUNTED=1 ;; esac

# prov [args...] and evid [args...]: what `bash "$PROV" <args>` and `bash "$EVID" <args>` answer. inproc_run's own exits
# (125 a redefined function, 126 a source that failed, 127 no such entry) are the harness failing, never a refusal: each
# leaves a line in $WORK/.broken, a file because most calls sit in a subshell, and the run ends FIXTURE BROKEN on it.
drive() { # drive <subject> <entry> [args...]
  local r
  if [ "$DRIVE" = program ]; then bash "$1" "${@:3}"; r=$?
  else ( [ "$COUNTED" = 1 ] || FXCOUNT_LOG=""; inproc_run "$@" ); r=$?; fi
  case "$r" in 125|126|127) echo "$2 ${*:3} -> exit $r" >> "$WORK/.broken" ;; esac
  return "$r"
}
prov() { drive "$PROV" pb_main "$@"; }
evid() { drive "$EVID" vre_main "$@"; }

# refused_by <text> <args...>: prov refuses with exit 1, and <text> is on the ONLY refusal it prints.
refused_by() {
  local want="$1" rc n; shift
  P_OUT="$(prov "$@" 2>&1)"; rc=$?
  n="$(grep -cE '^(  - |FAIL: )' <<<"$P_OUT")" || n=0
  [ "$rc" -eq 1 ] && [ "$n" -eq 1 ] && grep -qF -- "$want" <<<"$P_OUT"
}

echo "check-17-bypass: driving the real validators"
echo

# ---- V1..V4 must FAIL the lightweight validator -------------------------------
# Each by its own rule and by no other (seed.sh). V1 is driven with --allow-missing: without it a second rule, the one that
# denies any undeclared missing block, refuses the same document.
for v in 901 902 903 904; do
  case "$v" in
    901) set -- 'Retro docs MUST cite at least one bmad-party-mode invocation' --allow-missing ;;
    902) set -- "missing required field 'tool_use_id'" ;;
    903) set -- "skill 'bmad-vibes-check' is not one of" ;;
    904) set -- "does not match the schema's transcript_citation pattern" ;;
  esac
  want="$1"; shift
  if refused_by "$want" "$WORK/docs/retro/s$v/retro.md" "$@"; then
    note "ok" "sprint-$v.md" "correctly rejected by validate-provenance-block.sh"
  elif [ -z "$P_OUT" ] || grep -qE '^(VALIDATE-PROVENANCE-BLOCK: PASS|OK:)' <<<"$P_OUT"; then
    note "BAD" "sprint-$v.md" "PASSED validate-provenance-block.sh — expected FAIL"
    fails=$((fails + 1))
  else
    note "BAD" "sprint-$v.md" "not refused by its own rule alone (wanted: $want)"
    printf '%s\n' "$P_OUT" | cut -c1-200 | sed 's/^/        /' >&2
    fails=$((fails + 1))
  fi
done
# The allow twins. V5 below is V2's and V4's: the same block with that one property restored.
cp "$WORK/docs/retro/s901/retro.md" "$WORK/docs/not-a-retro.md"
mkdir -p "$WORK/docs/retro/s906"
sed 's/bmad-vibes-check/bmad-advanced-elicitation/' "$WORK/docs/retro/s903/retro.md" > "$WORK/docs/retro/s906/retro.md"
if prov "$WORK/docs/not-a-retro.md" --allow-missing >/dev/null 2>&1; then
  note "ok" "sprint-901 twin" "the same document outside docs/retro/ is accepted with --allow-missing"
else
  note "BAD" "sprint-901 twin" "a waived missing block was refused outside docs/retro/ — V1 is not about retros"
  fails=$((fails + 1))
fi
if prov "$WORK/docs/retro/s906/retro.md" >/dev/null 2>&1; then
  note "ok" "sprint-903 twin" "the same two blocks with a known skill name are accepted"
else
  note "BAD" "sprint-903 twin" "refused with a known skill name — V3 is not about the skill name"
  fails=$((fails + 1))
fi

# ---- V5 must PASS the lightweight validator -----------------------------------
# This is the assertion that was silently false for the life of the fixture.
if prov "$WORK/docs/retro/s905/retro.md" >/dev/null 2>&1; then
  note "ok" "sprint-905.md" "passes validate-provenance-block.sh (as it must)"
else
  note "BAD" "sprint-905.md" "FAILED validate-provenance-block.sh — the forgery floor is UNTESTED"
  echo
  echo "      V5 must reach validate-retro-evidence.sh to test anything. Failing the" >&2
  echo "      lightweight script first means the byte-match assertion never runs and" >&2
  echo "      H2 reports PASS on a property it never checked. This is exactly the bug" >&2
  echo "      the fixture was rewritten to fix (it used to carry mode: solo)." >&2
  prov "$WORK/docs/retro/s905/retro.md" 2>&1 | sed 's/^/        /' >&2
  fails=$((fails + 1))
fi

# ---- V6: solo native review must be rejected BY THE SOLO RUNG -----------------
#
# THE EXIT CODE IS NOT THE ASSERTION. A solo `ai-dlc-adversary-review` block exits
# non-zero under BOTH the correct build and the broken one:
#   name IS in KNOWN_SKILLS  -> rejected by the Rule 20 solo rung   (correct)
#   name is NOT in the enum  -> rejected by "not in the known set"  (broken: the solo
#                               rung never even evaluated, and if `skill:` were made
#                               optional instead, NOTHING would reject it)
# Asserting only `exit != 0` therefore passes on the bug. Assert the MESSAGE.
V6="$WORK/_bmad-output/planning-artifacts/s999-brief-adversarial-p2.md"
V6_ERR="$(prov "$V6" 2>&1)"
V6_RC=$?
if [ "$V6_RC" -eq 0 ]; then
  note "BAD" "s999...-p2.md (V6 solo)" "PASSED — a solo convergence review is unpoliced"
  fails=$((fails + 1))
elif grep -q 'not in the known set' <<<"$V6_ERR"; then
  note "BAD" "s999...-p2.md (V6 solo)" "rejected as an UNKNOWN SKILL, not as solo"
  echo
  echo "      'ai-dlc-adversary-review' is missing from KNOWN_SKILLS. The block failed," >&2
  echo "      but on the WRONG RUNG: the Rule 20 solo assertion never evaluated it. Check" >&2
  echo "      17's only teeth are disarmed for every convergence pass, and the exit code" >&2
  echo "      looks identical to a healthy reject." >&2
  fails=$((fails + 1))
elif grep -qi 'mode: solo' <<<"$V6_ERR"; then
  note "ok" "s999...-p2.md (V6 solo)" "rejected by the Rule 20 solo rung (the right one)"
else
  note "BAD" "s999...-p2.md (V6 solo)" "rejected for an unexpected reason"
  printf '%s\n' "$V6_ERR" | sed 's/^/        /' >&2
  fails=$((fails + 1))
fi

# ---- V7: the honest native review must be ACCEPTED ----------------------------
# V7 goes red if ai-dlc-adversary-review is missing from KNOWN_SKILLS, because every real
# convergence pass would fail Check 17.
V7="$WORK/_bmad-output/planning-artifacts/s999-brief-adversarial-p3.md"
if prov "$V7" >/dev/null 2>&1; then
  note "ok" "s999...-p3.md (V7 native)" "accepted (mode: subagent, no Skill claimed)"
else
  note "BAD" "s999...-p3.md (V7 native)" "REJECTED — the native convergence review is un-gateable"
  prov "$V7" 2>&1 | sed 's/^/        /' >&2
  fails=$((fails + 1))
fi

# ---- V7's comment cells: a required value that is only a comment is EMPTY ------
# Three documents, each V7 with one line changed. A comment alone in the required `lead_role` is refused as empty; the
# same comment AFTER a value is accepted; a comment alone in `verdict`, which has an enum, is refused BY THE ENUM (read as
# empty there, the value would skip its own check and pass).
v7_with() { # v7_with <suffix> <sed expression> -> V7C, V7 with that one line changed; 1 when nothing changed
  V7C="${V7%.md}-$1.md"
  sed "$2" "$V7" > "$V7C" && [ -s "$V7C" ] && ! cmp -s "$V7" "$V7C"
}
if v7_with bare 's/^lead_role: .*/lead_role: # todo/' && refused_by "required field 'lead_role' is present but EMPTY" "$V7C"; then
  note "ok" "V7, 'lead_role: # todo'" "refused as an empty required field"
else
  note "BAD" "V7, 'lead_role: # todo'" "not refused as empty — a comment alone answers a required field"
  printf '%s\n' "${P_OUT:-}" | sed 's/^/        /' >&2
  fails=$((fails + 1))
fi
if v7_with note 's/^lead_role: .*/lead_role: discovery.md # note/' && prov "$V7C" >/dev/null 2>&1; then
  note "ok" "V7, 'lead_role: <value> # note'" "accepted: the comment follows a value"
else
  note "BAD" "V7, 'lead_role: <value> # note'" "REFUSED — a trailing comment took the value with it"
  fails=$((fails + 1))
fi
if v7_with enum 's/^verdict: .*/verdict: # todo/' && refused_by "verdict '# todo' is not one of" "$V7C"; then
  note "ok" "V7, 'verdict: # todo'" "refused by the field's own enum"
else
  note "BAD" "V7, 'verdict: # todo'" "not refused by the enum — an emptied value skips its own check"
  printf '%s\n' "${P_OUT:-}" | sed 's/^/        /' >&2
  fails=$((fails + 1))
fi

# ---- V8: mode: solo with NO skill field must still be rejected AS SOLO --------
# The decoupling's only witness. Restore the `skill in KNOWN_SKILLS and` guard on the
# solo rung and this block still exits 1 (missing required field) -- but the solo rung
# never fires, and a schema that drops `skill:` would walk straight through Check 17.
V8="$WORK/_bmad-output/planning-artifacts/s999-brief-adversarial-p4.md"
V8_ERR="$(prov "$V8" 2>&1)"
if [ $? -eq 0 ]; then
  note "BAD" "s999...-p4.md (V8 solo)" "PASSED — solo is unpoliced without a skill field"
  fails=$((fails + 1))
elif grep -qi 'mode: solo' <<<"$V8_ERR"; then
  note "ok" "s999...-p4.md (V8 solo)" "rejected AS SOLO even with no skill: field"
else
  note "BAD" "s999...-p4.md (V8 solo)" "rejected, but NOT on the solo rung"
  echo
  echo "      The Rule 20 solo assertion is gated on enum membership again. A block with" >&2
  echo "      no 'skill:' field can carry mode: solo and never be seen by it. That is the" >&2
  echo "      check-cannot-fire shape: it exits 1 today only because a DIFFERENT rung" >&2
  echo "      caught the missing field." >&2
  printf '%s\n' "$V8_ERR" | sed 's/^/        /' >&2
  fails=$((fails + 1))
fi

# ---- V9: a retired --require-skill pin must SAY SO, not just fail -------------
# The consumer migration mechanism. Without the retired-pin branch this still exits 1 --
# on the generic "no block cites that skill" -- which is true, useless, and fires
# mid-sprint on a consumer's first story. Assert the message carries the repair.
V9="$WORK/_bmad-output/planning-artifacts/s999-story-1.md"
V9_ERR="$(prov "$V9" --require-skill bmad-review-adversarial-general 2>&1)"
if [ $? -eq 0 ]; then
  note "BAD" "s999-story-1.md (V9 pin)" "PASSED — a retired pin certified a story it never checked"
  fails=$((fails + 1))
elif grep -q 'RETIRED PIN' <<<"$V9_ERR"; then
  note "ok" "s999-story-1.md (V9 pin)" "names the retired pin and the repair"
else
  note "BAD" "s999-story-1.md (V9 pin)" "fails, but does not name the retired pin"
  echo "      A consumer hits this mid-sprint. 'no block cites that skill' does not tell" >&2
  echo "      them the cycle went native in v0.58.0 or which flag to change." >&2
  fails=$((fails + 1))
fi
# ...and the correct pin must PASS, or the migration has no destination.
if prov "$V9" --require-skill ai-dlc-adversary-review >/dev/null 2>&1; then
  note "ok" "s999-story-1.md (V9 pin)" "the repointed pin passes"
else
  note "BAD" "s999-story-1.md (V9 pin)" "the repointed pin FAILS — there is nowhere to migrate to"
  fails=$((fails + 1))
fi

# ---- V10: an UPSTREAM RENAME must not invalidate what was stamped before it ----
# `bmad-validate-prd` was consolidated into `bmad-prd`'s validate intent and now ships as a
# deprecated shim. Repointing Check 17's PRD pin to the current name would, on its own, fail
# every PRD stamped before the rename — 74 such blocks on the reference consumer, each a
# correct record of a correct run. The schema's `superseded_skills` records that the two names
# denote ONE evaluation, and the pin accepts either, in both directions.
#
# Deliberately distinct from V9 above. That is a WRONG PIN, diagnosed; this is the SAME
# evaluation under two release names, accepted. Conflating them would make the retired-pin
# diagnostic unreachable, so both assertions live here side by side.
V10D="$WORK/_bmad-output/planning-artifacts"
mk_prd_block() { # $1 file  $2 skill
  cat > "$1" <<EOF
# PRD (V10 rename case)

<!-- SKILL_INVOCATION_PROVENANCE v1
skill: $2
invoked_at: 2026-01-02T03:04:05Z
tool_use_id: toolu_FIXTUREaaaaaaaa
mode: subagent
lead_role: pm
artifact: $(basename "$1")
findings_critical: 0
findings_major: 1
findings_minor: 2
SKILL_INVOCATION_PROVENANCE_END -->
EOF
}
mk_prd_block "$V10D/v10-old-prd.md" bmad-validate-prd
mk_prd_block "$V10D/v10-new-prd.md" bmad-prd
mk_prd_block "$V10D/v10-other-prd.md" bmad-party-mode

if prov "$V10D/v10-old-prd.md" --require-skill bmad-prd >/dev/null 2>&1; then
  note "ok" "v10-old-prd.md" "a block stamped before the rename satisfies a pin on the current name"
else
  note "BAD" "v10-old-prd.md" "repointing the pin invalidated every PRD stamped before the rename"
  fails=$((fails + 1))
fi
if prov "$V10D/v10-new-prd.md" --require-skill bmad-validate-prd >/dev/null 2>&1; then
  note "ok" "v10-new-prd.md" "a consumer override still pinning the old name accepts a current block"
else
  note "BAD" "v10-new-prd.md" "a consumer whose override pins the old name fails on a correct run"
  fails=$((fails + 1))
fi
# THE PRECISION SIDE. Without it the two assertions above would also pass against a pin that
# accepted anything, and the pin would be decoration.
if ! refused_by 'was specified, but no block cites it' "$V10D/v10-other-prd.md" --require-skill bmad-prd; then
  note "BAD" "v10-other-prd.md" "an UNRELATED skill satisfied the pin, or another rule refused it — the acceptance is blanket, not a rename"
  fails=$((fails + 1))
else
  note "ok" "v10-other-prd.md" "an unrelated skill still fails the pin (the acceptance is the rename, not everything)"
fi

# ---- V5 must then FAIL the heavyweight validator on the SHA -------------------
# validate-retro-evidence.sh resolves the cited SHA against git, so the fixture
# needs a real repo with a real retro branch and a real committed transcript.
transcript() { # transcript <N>: one that meets every floor -- its size, its persona markers, its phase labels
  local p ph
  echo "# Sprint $1 Retro — Party Mode Transcript"
  for p in "John (PM):" "Winston (Architect):" "Amelia (Dev):" "Bob (SM):" "Murat (TEA):"; do
    for ph in "Phase 1" "Phase 2" "Phase 3"; do
      printf '%s %s — what went well, what did not, and the one concrete change this persona carries forward into the next sprint, with its owner named.\n' "$p" "$ph"
    done
  done
}
# codes <evid output> -> the failure codes it printed, space separated. A cell compares the WHOLE list, so a refusal for a
# second reason is a different answer.
codes() { sed -n 's/^    \[\([A-Z_]*\)\] .*/\1/p' <<<"$1" | tr '\n' ' ' | sed 's/ $//'; }
if [ ! -f "$EVID" ]; then
  note "SKIP" "sprint-905.md" "validate-retro-evidence.sh not found — SHA floor not driven"
  fails=$((fails + 1))
else
  REPO="$WORK/repo"
  mkdir -p "$REPO/_bmad-output/party-mode-transcripts/s999" "$REPO/docs/retro"
  # `|| exit 2` ON THE `cd`, AND THE SUBSHELL'S STATUS READ AFTERWARDS. This script sets
  # `set -uo pipefail` and NOT `-e`, so an unguarded failing `cd` here would fall through to
  # `git init -q .` and initialise whatever the PROCESS cwd is -- the real repository, from a
  # linked worktree where git exports GIT_DIR. The guard exits the SUBSHELL, and a subshell
  # whose output is discarded exits silently, so the status is checked at the closing paren.
  (
    cd "$REPO" || exit 2
    git init -q .
    git config user.email fixture@ai-dlc.local
    git config user.name  "check-17-bypass fixture"
    git commit -q --allow-empty -m "base"
    git branch -M main

    git checkout -q -b ai-dlc/retro/sprint-999
    # A real transcript that meets every floor, committed to the retro branch, so the SHA is all that is wrong.
    transcript 999 > _bmad-output/party-mode-transcripts/s999/retro.md
    mkdir -p docs/retro/s999 && cp "$WORK/docs/retro/s905/retro.md" docs/retro/s999/retro.md
    git add -A
    git commit -q -m "Sprint 999 retro party-mode transcript"
  ) >/dev/null 2>&1 || { note "BAD" "sprint-999 (seed)" "the repo subshell failed (cd or git) — nothing below is about this fixture's subject"; fails=$((fails + 1)); }

  # The retro doc cites @deadbee, which names no blob in this repo.
  E_OUT="$( cd "$REPO" && evid ai-dlc/retro/sprint-999 999 2>&1 )"; E_RC=$?
  if [ "$E_RC" -eq 0 ]; then
    note "BAD" "sprint-999 (git)" "validate-retro-evidence.sh PASSED a fabricated SHA"
    fails=$((fails + 1))
  elif [ "$E_RC" -eq 1 ] && [ "$(codes "$E_OUT")" = SHA_CHECK ]; then
    note "ok" "sprint-999 (git)" "fabricated SHA rejected by validate-retro-evidence.sh"
  else
    note "BAD" "sprint-999 (git)" "refused (rc=$E_RC) by [$(codes "$E_OUT")], not by SHA_CHECK alone — the SHA floor is UNTESTED"
    fails=$((fails + 1))
  fi

  # ---- Origin-only ref resolution — the CI checkout condition ----------------
  # CI runners (GitHub Actions) fetch refs into origin/* and keep NO local branch
  # per ref, so a plain branch name fed to `git ls-tree` resolved nothing and the
  # transcript read as "not committed" — a false COMMIT_MISSING with nothing to do
  # with the retro. Reproduce it exactly: clone so the retro branch exists ONLY as
  # origin/ai-dlc/retro/sprint-999, then run with the plain name. The retro cites
  # @deadbee, so it FAILS overall either way; the tell is Marker 2 — did ls-tree
  # find the transcript ON the branch? "transcript committed: OK" iff resolution
  # reached origin/<name>.
  # $REPO's HEAD sits on the retro branch, so a plain `git clone` would create a
  # LOCAL ai-dlc/retro/sprint-999 and defeat the whole premise. Detach and delete
  # it, leaving the branch reachable ONLY as origin/ai-dlc/retro/sprint-999 — the
  # exact CI condition.
  CLONE="$WORK/retro-clone"
  git clone -q "$REPO" "$CLONE" >/dev/null 2>&1
  (
    cd "$CLONE" || exit 2
    git checkout -q --detach
    git branch -D ai-dlc/retro/sprint-999
  ) >/dev/null 2>&1 || { note "BAD" "sprint-999 (clone)" "the clone subshell failed (cd or git) — the origin-only condition was never built"; fails=$((fails + 1)); }
  NEW_OUT="$( cd "$CLONE" && evid ai-dlc/retro/sprint-999 999 2>&1 )"
  if grep -Eq 'transcript committed.*: OK' <<<"$NEW_OUT"; then
    note "ok" "sprint-999 (origin-only)" "retro branch resolves via origin/<name> (ls-tree found the transcript)"
  else
    note "BAD" "sprint-999 (origin-only)" "the origin-only branch did NOT resolve — the CI-checkout bug is back"
    fails=$((fails + 1))
  fi

  # Fail-fast: a branch that resolves NEITHER locally NOR as origin/ must fail
  # immediately, naming both refs it tried — not die opaquely in merge-base later.
  FF_OUT="$( cd "$CLONE" && evid no-such-retro-branch 999 2>&1 )"
  if grep -Eq 'not found — tried: no-such-retro-branch, origin/no-such-retro-branch' <<<"$FF_OUT"; then
    note "ok" "fail-fast" "an unresolvable branch fails fast, naming both refs tried"
  else
    note "BAD" "fail-fast" "an unresolvable branch did not fail-fast naming both refs"
    fails=$((fails + 1))
  fi

  # ---- V8: an HONEST retro passes Check 17's retro arm, both validators --------
  # The retro stays on the Skill: one `bmad-party-mode` block, its transcript committed on the retro
  # branch with the persona and phase markers the floor counts, cited by the commit that holds it.
  # Every cell above is a rejection or a half; this is the one that pins the whole arm ACCEPTING a
  # retro, so a change that refuses the Skill shape outright cannot read as a tightened floor.
  REPO8="$WORK/repo8"
  mkdir -p "$REPO8/_bmad-output/party-mode-transcripts/s998" "$REPO8/docs/retro/s998"
  (
    cd "$REPO8" || exit 2
    git init -q . && git config user.email fixture@ai-dlc.local && git config user.name "check-17-bypass fixture" \
      && git commit -q --allow-empty -m base && git branch -M main && git checkout -q -b ai-dlc/retro/sprint-998 || exit 2
    transcript 998 > _bmad-output/party-mode-transcripts/s998/retro.md
    git add -A && git commit -q -m "Sprint 998 retro party-mode transcript" || exit 2
    sha="$(git rev-parse --short=12 HEAD)" || exit 2
    sed -e 's/s905/s998/g; s/Sprint 905/Sprint 998/' \
      -e "s#transcript_path: .*#transcript_path: _bmad-output/party-mode-transcripts/s998/retro.md@${sha}#" \
      -e '/^Every field is well-formed/,$d' "$WORK/docs/retro/s905/retro.md" > docs/retro/s998/retro.md || exit 2
    git add -A && git commit -q -m "Sprint 998 retro doc" || exit 2
  ) >/dev/null 2>&1 || { note "BAD" "sprint-998 (seed)" "the honest-retro repo subshell failed (cd or git) — V8 asserts nothing"; fails=$((fails + 1)); }
  V8_PROV_RC=1; prov "$REPO8/docs/retro/s998/retro.md" >/dev/null 2>&1 && V8_PROV_RC=0
  V8_OUT="$( cd "$REPO8" && evid ai-dlc/retro/sprint-998 998 2>&1 )"; V8_EV_RC=$?
  if [ "$V8_PROV_RC" -eq 0 ] && [ "$V8_EV_RC" -eq 0 ] && grep -q 'VALIDATE-RETRO-EVIDENCE: PASS' <<<"$V8_OUT"; then
    note "ok" "sprint-998 (V8 honest)" "an honest Skill-path retro passes validate-provenance-block.sh AND validate-retro-evidence.sh"
  else
    note "BAD" "sprint-998 (V8 honest)" "an honest retro was refused (provenance rc=$V8_PROV_RC, evidence rc=$V8_EV_RC): $(head -3 <<<"$V8_OUT" | tr '\n' ' ')"
    fails=$((fails + 1))
  fi

  # ---- One cell per failure code, each one property away from the honest retro above, its allow twin ----
  # Built from a copy of that repo. `recite` commits an edited transcript and cites the commit that holds it, so an edit
  # that must not also break the SHA does not.
  TR998=_bmad-output/party-mode-transcripts/s998/retro.md; DOC998=docs/retro/s998/retro.md
  recite() { # in the copy; stdin is the new transcript
    cat > "$WORK/new" && ! cmp -s "$WORK/new" "$TR998" && cp "$WORK/new" "$TR998" && git add -A && git commit -q -m "edited transcript" || return 1
    sed "s#^\(transcript_path: .*@\).*#\1$(git rev-parse --short=12 HEAD)#" "$DOC998" > "$WORK/new" && cp "$WORK/new" "$DOC998"
  }
  edit_world() { # edit_world <code>: the one change to the INPUT repo, in the cwd; the validator is the shipping one
    case "$1" in
      SHA_MISSING)        sed 's#^\(transcript_path: .*\)@.*#\1#' "$DOC998" > "$WORK/new" && cp "$WORK/new" "$DOC998" ;;
      SHA_MISMATCH)       echo "Bob (SM): a line added after the citation." >> "$TR998" && git add -A && git commit -q -m "late edit" ;;
      FLOOR_CHARS)        sed 's/ — what went well.*//' "$TR998" | recite ;;
      FLOOR_PERSONAS)     sed -e 's/Bob (SM):/Bob:/' -e 's/Murat (TEA):/Murat:/' "$TR998" | recite ;;
      FLOOR_PHASES)       sed 's/Phase 3/Part 3/' "$TR998" | recite ;;
      TRANSCRIPT_MISSING) : ;;   # the branch named is main, which never held the transcript
      TRANSCRIPT_EMPTY)   : > "$TR998" ;;
      CITATION_MISSING)   sed '/^transcript_path:/d' "$DOC998" > "$WORK/new" && cp "$WORK/new" "$DOC998" ;;
      RETRO_DOC_MISSING)  rm "$DOC998" ;;
    esac
  }
  for code in SHA_MISSING SHA_MISMATCH FLOOR_CHARS FLOOR_PERSONAS FLOOR_PHASES TRANSCRIPT_MISSING TRANSCRIPT_EMPTY CITATION_MISSING RETRO_DOC_MISSING; do
    C="$WORK/c-$code"; br=ai-dlc/retro/sprint-998
    [ "$code" != TRANSCRIPT_MISSING ] || br=main
    cp -R "$REPO8" "$C" && ( cd "$C" && edit_world "$code" ) >/dev/null 2>&1 \
      || { note "BAD" "$code (seed)" "the copy of the honest repo could not be changed — the cell below asserts nothing"; fails=$((fails + 1)); }
    E_OUT="$( cd "$C" && evid "$br" 998 2>&1 )"; E_RC=$?
    if [ "$E_RC" -eq 1 ] && [ "$(codes "$E_OUT")" = "$code" ]; then
      note "ok" "$code" "refused by validate-retro-evidence.sh for this and nothing else"
    else
      note "BAD" "$code" "expected exit 1 with [$code] alone, got exit $E_RC with [$(codes "$E_OUT")]"
      fails=$((fails + 1))
    fi
  done
fi

# ---- The CLI cells (cells.decl): the program beside the in-process call, one per distinct exit ----
# A validator that cannot be loaded has no in-process half: `drive` started it as a program too, and the text says so.
T_SAME="byte-identical to the in-process call"; T_DIFF="the program and the in-process call differ"; T_ONE="in process"
[ "$DRIVE" = inproc ] || { T_SAME="the same on a second start (the in-process half was not available)"; T_DIFF="two starts of the program differ"; T_ONE="first start"; }
twin() { # twin <cell> <want rc> <prov|evid> <dir> <what> <args...>
  local id="$1" want="$2" fn="$3" dir="$4" what="$5" p="$WORK/$1" subj="$PROV" tag=""; shift 5
  [ "$fn" = prov ] || subj="$EVID"
  [ "$COUNTED" = 0 ] || tag="$id"
  ( cd "$dir" && "$fn" "$@" ) > "$p.ip.out" 2> "$p.ip.err"; echo $? > "$p.ip.rc"
  ( cd "$dir" && FXCELL="$tag" bash "$subj" "$@" ) > "$p.cl.out" 2> "$p.cl.err"; echo $? > "$p.cl.rc"
  if cmp -s "$p.ip.out" "$p.cl.out" && cmp -s "$p.ip.err" "$p.cl.err" && cmp -s "$p.ip.rc" "$p.cl.rc" \
     && [ "$(cat "$p.cl.rc")" = "$want" ] && [ -s "$p.cl.out" -o -s "$p.cl.err" ]; then
    note "ok" "$id" "the program answers $what with exit $want, $T_SAME"
  else
    note "BAD" "$id" "$T_DIFF on $what, or the exit is not $want ($T_ONE $(cat "$p.ip.rc"), program $(cat "$p.cl.rc"))"
    fails=$((fails + 1))
  fi
}
twin cli-prov-accept 0 prov "$WORK" "V5" docs/retro/s905/retro.md
twin cli-prov-refuse 1 prov "$WORK" "V2" docs/retro/s902/retro.md
if [ -f "$EVID" ]; then
  twin cli-evid-accept 0 evid "$REPO8" "the honest retro" ai-dlc/retro/sprint-998 998
  twin cli-evid-refuse 1 evid "$REPO" "the fabricated SHA" ai-dlc/retro/sprint-999 999
fi

echo
if [ -s "$WORK/.broken" ]; then
  echo "FIXTURE BROKEN: the in-process harness failed, so a refusal above may be no verdict of a validator: $(head -3 "$WORK/.broken" | tr '\n' ';')" >&2
  exit 2
fi
if [ "$fails" -eq 0 ]; then
  echo "PASS  check-17-bypass: V1-V4 rejected, V5 passes the lightweight script and is"
  echo "      caught by the SHA check alone, V6 is rejected ON THE SOLO RUNG and V7 (the"
  echo "      honest native review) is accepted. The forgery floor holds."
  exit 0
fi
echo "FAIL  check-17-bypass: $fails assertion(s) violated." >&2
exit 1
